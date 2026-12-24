package server

import (
	"context"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func TestTokenBucketUnit(t *testing.T) {
	b := newTokenBucket(100, 2) // 100/s，桶容量 2
	if !b.allow() || !b.allow() {
		t.Fatal("initial burst of 2 should be allowed")
	}
	if b.allow() {
		t.Fatal("third immediate token should be denied")
	}
	if ms := b.retryAfterMS(); ms < 1 || ms > 100 {
		t.Fatalf("retryAfterMS = %d, want ~10ms", ms)
	}
	// 等待补充后阻塞等待成功。
	start := time.Now()
	if err := b.waitN(context.Background(), 1); err != nil {
		t.Fatalf("waitN: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 5*time.Millisecond {
		t.Fatalf("waitN returned too fast: %v", elapsed)
	}
	// 桶容量不足的请求：waitN 需等待多轮；用可取消上下文验证取消路径。
	cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	b2 := newTokenBucket(1, 1) // 1/s
	b2.allow()                 // 消耗初始令牌
	if err := b2.waitN(cancelCtx, 1); err == nil {
		t.Fatal("waitN should fail when context expires before refill")
	}
	// allowN 不足时不部分消费。
	b3 := newTokenBucket(1, 10)
	if !b3.allowN(8) {
		t.Fatal("allowN(8) should pass with 10 initial")
	}
	if b3.allowN(5) {
		t.Fatal("allowN(5) should fail with 2 tokens left")
	}
	if !b3.allowN(2) {
		t.Fatal("rejected allowN(5) must not consume tokens; allowN(2) should pass")
	}
}

func TestWindowLimiterUnit(t *testing.T) {
	base := time.Unix(1800000000, 0)
	w := newWindowLimiter(2, time.Minute)
	if !w.allow(base) || !w.allow(base.Add(10*time.Second)) {
		t.Fatal("first two events should pass")
	}
	if w.allow(base.Add(20 * time.Second)) {
		t.Fatal("third event within window should be denied")
	}
	if c := w.count(base.Add(20 * time.Second)); c != 2 {
		t.Fatalf("count = %d, want 2", c)
	}
	if ra := w.retryAfter(base.Add(20 * time.Second)); ra != 40*time.Second {
		t.Fatalf("retryAfter = %v, want 40s", ra)
	}
	// 第一条过期（恰好 60s 不算窗口内）：允许新事件。
	if !w.allow(base.Add(60 * time.Second)) {
		t.Fatal("event at exactly window boundary should pass")
	}
	// 第二条在 base+10s，base+69s 时仍在窗口内。
	if w.allow(base.Add(69 * time.Second)) {
		t.Fatal("window full at base+69s")
	}
	if !w.allow(base.Add(70 * time.Second)) {
		t.Fatal("event after second entry expired should pass")
	}
	// add 达到上限后不再增长。
	w2 := newWindowLimiter(2, time.Minute)
	for i := 0; i < 10; i++ {
		w2.add(base)
	}
	if c := w2.count(base); c != 2 {
		t.Fatalf("add grew beyond limit: %d", c)
	}
}

func TestControlRequestRateLimit(t *testing.T) {
	t.Run("rate_limited_response_with_retry_after", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.ControlRequestsPerSecondPerConn = 2
		})
		c := env.dial(t)
		c.hello()                                                                   // 消耗令牌 1
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{}) // 令牌 2
		resp, err := c.call(protocol.TypePing, &protocol.PingRequest{})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited {
			t.Fatalf("want RATE_LIMITED, got %+v", resp)
		}
		if resp.Error.RetryAfterMS <= 0 {
			t.Fatalf("RATE_LIMITED should carry retry_after_ms > 0, got %+v", resp.Error)
		}
		// 连接未被断开：等待令牌补充后恢复。
		time.Sleep(1100 * time.Millisecond)
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("sustained_abuse_closes_with_rate_limited", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.ControlRequestsPerSecondPerConn = 2
		})
		c := env.dial(t)
		c.hello()
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{}) // 令牌耗尽
		limited := 0
		sawClose := false
		for i := 0; i < maxRateLimitedStreak+5; i++ {
			resp, err := c.call(protocol.TypePing, &protocol.PingRequest{})
			if err != nil {
				sawClose = true
				break
			}
			if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited {
				t.Fatalf("request %d: want RATE_LIMITED, got %+v", i, resp)
			}
			limited++
		}
		if limited != maxRateLimitedStreak {
			t.Fatalf("served %d RATE_LIMITED responses before closing, want %d", limited, maxRateLimitedStreak)
		}
		c.waitClosed(protocol.ConnErrRateLimited, 3*time.Second)
		if !sawClose {
			t.Fatal("call after close should fail")
		}
	})
}

func TestConnectionLimits(t *testing.T) {
	t.Run("global_max_connections", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.MaxConnections = 2 })
		c1 := env.dial(t)
		c1.hello()
		c2 := env.dial(t)
		c2.hello()
		c3 := env.dial(t)
		c3.waitClosed(protocol.ConnErrServerBusy, 3*time.Second)
		// 已有连接不受影响。
		callOK[protocol.PingData](t, c1, protocol.TypePing, &protocol.PingRequest{})
		callOK[protocol.PingData](t, c2, protocol.TypePing, &protocol.PingRequest{})
		// 释放一条后可再接入。
		_ = c1.conn.CloseWithError(0, "bye")
		eventually(t, 3*time.Second, func() bool {
			env.srv.mu.Lock()
			defer env.srv.mu.Unlock()
			return len(env.srv.conns) == 1
		})
		c4 := env.dial(t)
		c4.hello()
	})

	t.Run("per_ip_max_connections", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.MaxConnectionsPerIP = 1
			cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 100
		})
		c1 := env.dial(t)
		c1.hello()
		c2 := env.dial(t)
		c2.waitClosed(protocol.ConnErrServerBusy, 3*time.Second)
		_ = c1.conn.CloseWithError(0, "bye")
		eventually(t, 3*time.Second, func() bool {
			env.srv.mu.Lock()
			defer env.srv.mu.Unlock()
			st := env.srv.ips["127.0.0.1"]
			return len(env.srv.conns) == 0 && (st == nil || st.active == 0)
		})
		c3 := env.dial(t)
		c3.hello()
	})

	t.Run("connection_attempts_per_second_per_ip", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 2
		})
		c1 := env.dial(t)
		c1.hello()
		c2 := env.dial(t)
		c2.hello()
		c3 := env.dial(t)
		c3.waitClosed(protocol.ConnErrRateLimited, 3*time.Second)
		// 被限速拒绝的连接不占用并发/IP 计数，但仍可被清理。
		eventually(t, 3*time.Second, func() bool {
			env.srv.mu.Lock()
			defer env.srv.mu.Unlock()
			st := env.srv.ips["127.0.0.1"]
			return len(env.srv.conns) == 2 && st != nil && st.active == 2
		})
		time.Sleep(1100 * time.Millisecond)
		c4 := env.dial(t)
		c4.hello()
	})
}

func TestAuthFailureRateLimits(t *testing.T) {
	t.Run("host_auth_failures_per_ip", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.AuthFailuresPerMinutePerIP = 2
			cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 100
		})
		// 两次错误签名 → UNAUTHORIZED。
		for i := 0; i < 2; i++ {
			c := env.dial(t)
			c.hello()
			callErr(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.Signature{1, 2, 3}}, protocol.CodeUnauthorized)
			c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
		}
		// 第 3 次即使签名正确也被限流 → RATE_LIMITED（带 retry_after_ms）并关闭。
		c3 := env.dial(t)
		sh := c3.hello()
		resp, err := c3.call(protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, sh.Nonce)})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited || resp.Error.RetryAfterMS <= 0 {
			t.Fatalf("want RATE_LIMITED with retry_after_ms, got %+v", resp)
		}
		c3.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("join_attempts_per_ip", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.JoinAttemptsPerMinutePerIP = 3
			cfg.RateLimits.AuthFailuresPerMinutePerIP = 10
		})
		fx := setupNetwork(t, env, "rate-network")
		wrongKey, _ := protocol.NewInviteKey()
		id := newMemberIdentity(t, "m", "rate-ip-member")
		attempt := func(key protocol.InviteKey, want string, closeWant protocol.ConnErrorCode) *testClient {
			c := env.dial(t)
			c.hello()
			callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "m"}, want)
			c.waitClosed(closeWant, 3*time.Second)
			return c
		}
		// 第 1、2 次：错误邀请密钥 → INVITE_INVALID（并计入认证失败）。
		attempt(wrongKey, protocol.CodeInviteInvalid, protocol.ConnErrAuthFailed)
		attempt(wrongKey, protocol.CodeInviteInvalid, protocol.ConnErrAuthFailed)
		// 第 3 次：正确邀请密钥 → 成功加入。
		good := newMemberIdentity(t, "good", "rate-ip-good")
		ok := env.dial(t)
		ok.hello()
		data := callOK[protocol.MemberAuthData](t, ok, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.hostKey, DevicePublicKey: good.pub, FingerprintHash: good.fingerprint, DeviceName: "good"})
		if data.MemberID.IsZero() {
			t.Fatal("join should succeed on third attempt")
		}
		fx.host.waitNetworkEvent(2 * time.Second)
		// 第 4 次（同一分钟窗口）：即使凭有效邀请码也被 RATE_LIMITED。
		c4 := env.dial(t)
		c4.hello()
		resp, err := c4.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.hostKey, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "m"})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited || resp.Error.RetryAfterMS <= 0 {
			t.Fatalf("4th attempt: want RATE_LIMITED with retry_after_ms, got %+v", resp)
		}
		c4.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("auth_failures_shared_across_auth_methods", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.AuthFailuresPerMinutePerIP = 1
			cfg.RateLimits.JoinAttemptsPerMinutePerIP = 100
			cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 100
		})
		fx := setupNetwork(t, env, "shared-network")
		// 一次房主认证失败用尽该 IP 的每分钟失败额度。
		c := env.dial(t)
		c.hello()
		callErr(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.Signature{9}}, protocol.CodeUnauthorized)
		c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
		// 此后同一 IP 的成员加入（即使凭据正确）也被限流。
		id := newMemberIdentity(t, "m", "shared-ip-member")
		c2 := env.dial(t)
		c2.hello()
		resp, err := c2.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.hostKey, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "m"})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited {
			t.Fatalf("want RATE_LIMITED after shared auth failure budget exhausted, got %+v", resp)
		}
		c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})
}
