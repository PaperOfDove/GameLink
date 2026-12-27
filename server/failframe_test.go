package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// 本文件是 LN-R025-02（失败错误帧交付）的确定性回归。
//
// 根因：旧实现把失败响应写进控制流后只等待固定 FlushDelay（测试夹具 5ms）就调用
// qc.CloseWithError；quic-go 关闭连接时 sendQueue 尚未发出的 STREAM 帧被丢弃且不再重传，
// 客户端只收到 CONNECTION_CLOSE(0x1002 "auth failed")，classifyMemberJoinError 回退为通用
// UNAUTHORIZED（外部复测期望 INVITE_INVALID/DEVICE_BANNED 实得 UNAUTHORIZED）。
//
// 修复后的语义：
//  1. 权威失败响应帧写出后保持连接，等待对端确认（对端读到失败响应后主动关闭连接）或
//     FailCloseGrace（默认 1s）到期；等待期间 QUIC 正常重传未确认的失败帧；
//  2. 关闭原因追加 `; code=<API错误码>` 作为兜底；关闭码、消息与既有错误码语义不变；
//  3. 事件 + 权威关闭码路径（KICKED/NETWORK_DELETED/GOING_AWAY）仍按 FlushDelay 冲刷，
//     且不追加 `; code=`。

// dropOutboundPacketConn 包装真实 UDP 套接字，可在 armed 后丢弃服务端出站数据报：
//   - armDrop(n)：丢弃接下来的 n 个出站数据报（模拟失败响应/关闭包丢失或高延迟重传）；
//   - armDropLarge(n, minLen)：只丢弃接下来的 n 个长度 ≥ minLen 的出站数据报，小于 minLen 的
//     ACK-only 等小数据报照常放行且不消耗配额（用于“失败响应 STREAM 帧必须丢失”的确定性断言：
//     QUIC 可能先单独发送 24–26 B 的 ACK-only 小包，无差别的 armDrop(1) 会误丢 ACK 而放行失败帧）；
//   - armEvery(n)：armed 期间每第 n 个出站数据报丢弃（并发压力下持续丢包）。
//   - armBlackout(d)：armed 后 d 内丢弃全部出站数据报（模拟服务端写出失败帧/关闭前后链路中断）。
//
// 被丢弃的数据报向 quic-go 返回“已发送”，从而触发真实的 PTO 重传路径。
type dropOutboundPacketConn struct {
	net.PacketConn
	mu           sync.Mutex
	armed        bool
	remaining    int
	minDropLen   int // >0 时只丢弃长度 ≥ minDropLen 的数据报（armDropLarge）；0 表示不限长度
	everyN       int
	seen         int
	blackoutTill time.Time
	armedAt      time.Time
	dropped      int
	trace        []string
}

func (c *dropOutboundPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	c.mu.Lock()
	drop := false
	now := time.Now()
	if c.armed {
		switch {
		case c.remaining > 0:
			if c.minDropLen > 0 && len(p) < c.minDropLen {
				// 小数据报（例如 QUIC 的 ACK-only 包）不是失败响应帧：照常发送且不消耗丢弃配额。
				break
			}
			c.remaining--
			drop = true
		case c.everyN > 0:
			c.seen++
			drop = c.seen%c.everyN == 0
		case !c.blackoutTill.IsZero():
			drop = now.Before(c.blackoutTill)
		}
	}
	if drop {
		c.dropped++
		if !c.armedAt.IsZero() && len(c.trace) < 64 {
			c.trace = append(c.trace, fmt.Sprintf("%dms drop len=%d", now.Sub(c.armedAt).Milliseconds(), len(p)))
		}
		c.mu.Unlock()
		return len(p), nil
	}
	if !c.armedAt.IsZero() && len(c.trace) < 64 {
		c.trace = append(c.trace, fmt.Sprintf("%dms send len=%d", now.Sub(c.armedAt).Milliseconds(), len(p)))
	}
	c.mu.Unlock()
	return c.PacketConn.WriteTo(p, addr)
}

func (c *dropOutboundPacketConn) armDrop(n int) {
	c.mu.Lock()
	c.armed, c.remaining, c.minDropLen, c.everyN, c.seen, c.dropped = true, n, 0, 0, 0, 0
	c.blackoutTill = time.Time{}
	c.armedAt = time.Now()
	c.trace = nil
	c.mu.Unlock()
}

// armDropLarge 与 armDrop 相同，但只把长度 ≥ minLen 的出站数据报计入/消耗丢弃配额；长度小于 minLen
// 的数据报正常发送、不消耗配额，并在 trace 中记为 send。
func (c *dropOutboundPacketConn) armDropLarge(n, minLen int) {
	c.mu.Lock()
	c.armed, c.remaining, c.minDropLen, c.everyN, c.seen, c.dropped = true, n, minLen, 0, 0, 0
	c.blackoutTill = time.Time{}
	c.armedAt = time.Now()
	c.trace = nil
	c.mu.Unlock()
}

func (c *dropOutboundPacketConn) armEvery(n int) {
	c.mu.Lock()
	c.armed, c.remaining, c.minDropLen, c.everyN, c.seen, c.dropped = true, 0, 0, n, 0, 0
	c.blackoutTill = time.Time{}
	c.armedAt = time.Now()
	c.trace = nil
	c.mu.Unlock()
}

func (c *dropOutboundPacketConn) armBlackout(d time.Duration) {
	c.mu.Lock()
	c.armed, c.remaining, c.minDropLen, c.everyN, c.seen, c.dropped = true, 0, 0, 0, 0, 0
	c.armedAt = time.Now()
	c.blackoutTill = c.armedAt.Add(d)
	c.trace = nil
	c.mu.Unlock()
}

func (c *dropOutboundPacketConn) disarm() {
	c.mu.Lock()
	c.armed = false
	c.mu.Unlock()
}

func (c *dropOutboundPacketConn) droppedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dropped
}

func (c *dropOutboundPacketConn) traceString() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.trace, "; ")
}

// withFailFrameLimits 放宽限速/连接上限，避免多轮失败帧回归被认证失败/加入尝试窗口限流
// （限流路径本身已由 limits_test.go 覆盖）。
func withFailFrameLimits(cfg *config.ServerConfig) {
	cfg.MaxConnections = 512
	cfg.RateLimits.MaxConnectionsPerIP = 256
	cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 1000
	cfg.RateLimits.AuthFailuresPerMinutePerIP = 1000
	cfg.RateLimits.JoinAttemptsPerMinutePerIP = 1000
}

func newDropFailFrameEnv(t *testing.T, extra func(*config.ServerConfig), optMutate func(*Options)) (*testEnv, *dropOutboundPacketConn) {
	t.Helper()
	var drop *dropOutboundPacketConn
	env := newTestEnvWrapped(t, func(cfg *config.ServerConfig) {
		withFailFrameLimits(cfg)
		if extra != nil {
			extra(cfg)
		}
	}, optMutate, func(pc net.PacketConn) net.PacketConn {
		drop = &dropOutboundPacketConn{PacketConn: pc}
		return drop
	})
	if drop == nil {
		t.Fatal("drop packet conn wrapper was not installed")
	}
	return env, drop
}

func serverConnCount(s *Server) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// waitClosedAppError 等待服务端发起的连接关闭，并精确核对应用关闭码与 reason 短语。
func waitClosedAppError(t *testing.T, c *testClient, wantCode protocol.ConnErrorCode, wantReason string, timeout time.Duration) *quic.ApplicationError {
	t.Helper()
	select {
	case <-c.conn.Context().Done():
	case <-time.After(timeout):
		t.Fatalf("timeout waiting for connection close (want 0x%X %q)", uint64(wantCode), wantReason)
	}
	cause := context.Cause(c.conn.Context())
	var ae *quic.ApplicationError
	if !errors.As(cause, &ae) {
		t.Fatalf("connection closed without application error (want 0x%X %q): %v", uint64(wantCode), wantReason, cause)
	}
	if quic.ApplicationErrorCode(wantCode) != ae.ErrorCode || ae.ErrorMessage != wantReason {
		t.Fatalf("connection close = 0x%X %q, want 0x%X %q", uint64(ae.ErrorCode), ae.ErrorMessage, uint64(wantCode), wantReason)
	}
	if !ae.Remote {
		t.Fatalf("connection close is not remote (want server close 0x%X %q): %+v", uint64(wantCode), wantReason, ae)
	}
	return ae
}

// callExpectAPIError 断言请求收到指定的失败响应帧（而不是传输层关闭错误）。
func callExpectAPIError(t *testing.T, c *testClient, typ protocol.MessageType, req any, wantCode string) *protocol.APIError {
	t.Helper()
	resp, err := c.call(typ, req)
	if err != nil {
		t.Fatalf("%s: want APIError frame %s, got transport error: %v", typ, wantCode, err)
	}
	if resp == nil || resp.OK || resp.Error == nil {
		t.Fatalf("%s: want APIError frame %s, got response %+v", typ, wantCode, resp)
	}
	if resp.Error.Code != wantCode {
		t.Fatalf("%s: API error code = %q, want %q (full=%+v)", typ, resp.Error.Code, wantCode, resp.Error)
	}
	return resp.Error
}

func joinRequestFor(networkID protocol.NetworkID, id *memberIdentity, key protocol.InviteKey) *protocol.MemberJoinRequest {
	return &protocol.MemberJoinRequest{
		NetworkID:       networkID,
		InviteKey:       key,
		DevicePublicKey: id.pub,
		FingerprintHash: id.fingerprint,
		DeviceName:      id.name,
		Nickname:        id.nickname,
	}
}

// TestFailCloseReasonFormat 锁定关闭 reason 的精确格式与“仅权威失败响应追加、事件路径不追加”规则。
func TestFailCloseReasonFormat(t *testing.T) {
	cases := []struct {
		name    string
		base    string
		apiCode string
		want    string
	}{
		{"invite_invalid", "auth failed", protocol.CodeInviteInvalid, "auth failed; code=INVITE_INVALID"},
		{"device_banned", "auth failed", protocol.CodeDeviceBanned, "auth failed; code=DEVICE_BANNED"},
		{"unauthorized", "auth failed", protocol.CodeUnauthorized, "auth failed; code=UNAUTHORIZED"},
		{"fingerprint_mismatch", "auth failed", protocol.CodeFingerprintMismatch, "auth failed; code=FINGERPRINT_MISMATCH"},
		{"member_limit", "auth failed", protocol.CodeMemberLimit, "auth failed; code=MEMBER_LIMIT"},
		{"auth_rate_limited", "auth rate limited", protocol.CodeRateLimited, "auth rate limited; code=RATE_LIMITED"},
		{"internal", "internal error", protocol.CodeInternal, "internal error; code=INTERNAL"},
		{"unsupported_version", "unsupported protocol version", protocol.CodeUnsupportedVersion, "unsupported protocol version; code=UNSUPPORTED_VERSION"},
		{"rate_limit_streak", "control rate limit exceeded", protocol.CodeRateLimited, "control rate limit exceeded; code=RATE_LIMITED"},
		{"malformed_threshold", "too many malformed requests", protocol.CodeBadRequest, "too many malformed requests; code=BAD_REQUEST"},
		// 事件 + 权威关闭码路径 / 无失败帧的立即关闭：apiCode 为空，原样保留、不追加。
		{"event_kicked", "kicked", "", "kicked"},
		{"event_network_deleted", "network deleted", "", "network deleted"},
		{"event_replaced", "replaced", "", "replaced"},
		{"event_server_shutdown", "server shutdown", "", "server shutdown"},
		{"immediate_auth_timeout", "authentication timeout", "", "authentication timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := failCloseReason(tc.base, tc.apiCode)
			if got != tc.want {
				t.Fatalf("failCloseReason(%q, %q) = %q, want %q", tc.base, tc.apiCode, got, tc.want)
			}
			if tc.apiCode == "" && strings.Contains(got, "; code=") {
				t.Fatalf("non-failure close reason unexpectedly carries code token: %q", got)
			}
			if tc.apiCode != "" {
				if !strings.HasSuffix(got, "; code="+tc.apiCode) || !strings.HasPrefix(got, tc.base+"; code=") {
					t.Fatalf("failure close reason format unexpected: %q", got)
				}
				// reason 仅短 ASCII（协议 §8.2），只含原说明与公开 API 错误码。
				for i := 0; i < len(got); i++ {
					if got[i] < 0x20 || got[i] > 0x7e {
						t.Fatalf("close reason contains non-printable-ASCII byte at %d: %q", i, got)
					}
				}
			}
		})
	}
}

// TestFailCloseGraceOptions 验证 DefaultFailCloseGrace=1s、Options.FailCloseGrace 的零/正/负语义，
// 以及 FlushDelay 对事件冲刷的既有语义未变。
func TestFailCloseGraceOptions(t *testing.T) {
	if DefaultFailCloseGrace != time.Second {
		t.Fatalf("DefaultFailCloseGrace = %v, want 1s", DefaultFailCloseGrace)
	}
	if DefaultFlushDelay != 75*time.Millisecond {
		t.Fatalf("DefaultFlushDelay = %v, want 75ms (event flush semantics unchanged)", DefaultFlushDelay)
	}
	t.Run("fail_close_grace_zero_uses_default_1s", func(t *testing.T) {
		env := newTestEnvOpts(t, nil, func(o *Options) { o.FailCloseGrace = 0 })
		if got := env.srv.failCloseGrace; got != time.Second {
			t.Fatalf("failCloseGrace = %v, want default 1s", got)
		}
	})
	t.Run("fail_close_grace_positive_override", func(t *testing.T) {
		env := newTestEnvOpts(t, nil, func(o *Options) { o.FailCloseGrace = 250 * time.Millisecond })
		if got := env.srv.failCloseGrace; got != 250*time.Millisecond {
			t.Fatalf("failCloseGrace = %v, want 250ms", got)
		}
	})
	t.Run("fail_close_grace_negative_disables_wait", func(t *testing.T) {
		env := newTestEnvOpts(t, nil, func(o *Options) { o.FailCloseGrace = -1 })
		if got := env.srv.failCloseGrace; got != 0 {
			t.Fatalf("failCloseGrace = %v, want 0 (no wait)", got)
		}
	})
	t.Run("flush_delay_zero_uses_default_75ms", func(t *testing.T) {
		env := newTestEnvOpts(t, nil, func(o *Options) { o.FlushDelay = 0 })
		if got := env.srv.flushDelay; got != DefaultFlushDelay {
			t.Fatalf("flushDelay = %v, want default 75ms", got)
		}
	})
	t.Run("flush_delay_negative_means_no_wait", func(t *testing.T) {
		env := newTestEnvOpts(t, nil, func(o *Options) { o.FlushDelay = -1 })
		if got := env.srv.flushDelay; got != 0 {
			t.Fatalf("flushDelay = %v, want 0", got)
		}
	})
}

// TestFailCloseDefaultGraceBoundsWaitAndReleasesResources：
// 对端读到失败响应后不主动关闭时，服务端在默认 1s 宽限内保持连接让帧送达（APIError 帧在关闭前
// 已收到），宽限到期后自行以 `auth failed; code=INVITE_INVALID` 关闭；等待有界、不泄漏连接/协程，
// 且清理在测试 Shutdown(5s) 前完成（清理钩子若超时会报错）。
func TestFailCloseDefaultGraceBoundsWaitAndReleasesResources(t *testing.T) {
	env := newTestEnvOpts(t, withFailFrameLimits, func(o *Options) {
		o.FlushDelay = -1 // 失败帧交付不依赖 FlushDelay
		o.FailCloseGrace = 0
	})
	if env.srv.failCloseGrace != DefaultFailCloseGrace {
		t.Fatalf("failCloseGrace = %v, want default %v", env.srv.failCloseGrace, DefaultFailCloseGrace)
	}
	fx := setupNetwork(t, env, "grace-bounds")
	baselineConns := serverConnCount(env.srv)
	if baselineConns != 1 {
		t.Fatalf("baseline server conns = %d, want 1 (host)", baselineConns)
	}
	baselineGoroutines := runtime.NumGoroutine()

	wrongKey, _ := protocol.NewInviteKey()
	id := newMemberIdentity(t, "grace-member", "grace-bounds-fp")
	c := env.dial(t)
	c.hello()
	start := time.Now()
	callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
	frameElapsed := time.Since(start)
	if frameElapsed >= DefaultFailCloseGrace {
		t.Fatalf("failure response took %v, expected well before %v grace", frameElapsed, DefaultFailCloseGrace)
	}
	ae := waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=INVITE_INVALID", 4*time.Second)
	if ae == nil {
		t.Fatal("expected remote application error")
	}
	total := time.Since(start)
	if total < DefaultFailCloseGrace-50*time.Millisecond {
		t.Fatalf("server closed after %v without waiting the %v grace; peer did not close first", total, DefaultFailCloseGrace)
	}
	if total > DefaultFailCloseGrace+2*time.Second {
		t.Fatalf("server waited %v for peer confirmation; want bounded by %v", total, DefaultFailCloseGrace)
	}
	eventually(t, 3*time.Second, func() bool { return serverConnCount(env.srv) == baselineConns })
	eventually(t, 3*time.Second, func() bool { return runtime.NumGoroutine() <= baselineGoroutines+8 })
}

// TestFailClosePeerConfirmationEndsGraceEarly：生产客户端读到失败响应后立即 closeQuietly（应用层确认）。
// 即使宽限设为 5s，服务端也应在收到对端关闭后立刻结束等待并完成清理，而不是等满宽限。
func TestFailClosePeerConfirmationEndsGraceEarly(t *testing.T) {
	const grace = 5 * time.Second
	env := newTestEnvOpts(t, withFailFrameLimits, func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = grace
	})
	fx := setupNetwork(t, env, "peer-confirm")
	baselineConns := serverConnCount(env.srv)
	wrongKey, _ := protocol.NewInviteKey()
	id := newMemberIdentity(t, "confirm-member", "peer-confirm-fp")
	c := env.dial(t)
	c.hello()
	start := time.Now()
	callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
	// 与生产客户端 classifyMemberJoinError 路径一致：读到失败响应后主动关闭连接。
	if err := c.conn.CloseWithError(0, "member join failed"); err != nil {
		t.Fatalf("client CloseWithError: %v", err)
	}
	// 服务端 writer 在 qc.Context().Done() 后返回，控制循环退出并 cleanupConn。
	eventually(t, 2*time.Second, func() bool { return serverConnCount(env.srv) == baselineConns })
	elapsed := time.Since(start)
	if elapsed >= grace {
		t.Fatalf("server did not finish on peer confirmation early: elapsed=%v grace=%v", elapsed, grace)
	}
}

// TestFailCloseWaitWakesOnServerShutdown：对端不关闭、服务端 writer 正在宽限等待时调用 Shutdown，
// 必须由 srv.ctx 取消立即唤醒（不等满 5s 宽限、不挂起），以携带权威错误码的关闭原因结束连接，
// 并在 2s 的 Shutdown ctx 内完成全部协程清理。
func TestFailCloseWaitWakesOnServerShutdown(t *testing.T) {
	const grace = 5 * time.Second
	env := newTestEnvOpts(t, withFailFrameLimits, func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = grace
	})
	fx := setupNetwork(t, env, "shutdown-wake")
	baselineConns := serverConnCount(env.srv)
	wrongKey, _ := protocol.NewInviteKey()
	id := newMemberIdentity(t, "shutdown-member", "shutdown-wake-fp")
	c := env.dial(t)
	c.hello()
	callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
	// 服务端已停止处理该连接（cleanupConn 将其移出 conns），writer 正在宽限等待对端关闭。
	eventually(t, 2*time.Second, func() bool { return serverConnCount(env.srv) == baselineConns })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	if err := env.srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown during fail-close grace: %v (elapsed=%v)", err, time.Since(start))
	}
	elapsed := time.Since(start)
	if elapsed >= 2*time.Second {
		t.Fatalf("Shutdown waited %v; writer did not wake on srv.ctx cancellation", elapsed)
	}
	waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=INVITE_INVALID", 2*time.Second)
}

// failFrameDropMinLen 是 armDropLarge 用来识别“承载权威失败响应 STREAM 帧的数据报”的长度阈值（字节）。
// 2026-12-27 在本机 Windows 实测（本文件 trace）：armed 后 QUIC 可能先单独发送 ACK-only 小数据报
// 24–26 B；权威失败响应帧数据报 109–117 B；宽限到期后的 CONNECTION_CLOSE 数据报 54–55 B。
// 取 80 B 作为阈值可将失败帧数据报与 ACK-only/关闭小包区分开，两侧均保留 ≥25 B 余量。
// 若将来响应 message/关闭 reason 显著增长，应按实测 trace 重新校准。
const failFrameDropMinLen = 80

// TestFailCloseFailureFrameSurvivesPacketLoss 是 LN-R025-02 的核心回归：
// 对每一种权威失败响应，在请求发出前武装丢包，确定性丢弃服务端最先发出的 2 个 ≥80 B 的数据报
// （armDropLarge：保证丢的是承载失败响应 STREAM 帧的数据报及其首次 PTO 重传；旧实现在这里等待
// 固定 FlushDelay 后立即关闭，客户端只收到 0x1002/CONNECTION_CLOSE 并按关闭码回退 UNAUTHORIZED；
// 无差别的 armDrop(2) 在 QUIC 先发 ACK-only 小包时会误丢 ACK，断言虽仍通过却不能保证失败帧真的丢过）。
// 新实现保持连接等待对端确认，由 QUIC PTO 重传失败帧，客户端必须在关闭前收到精确的 APIError 帧，
// 随后关闭 reason 仍带权威码。所有子用例均设置 FlushDelay=-1（完全不等待事件冲刷），证明交付不依赖
// 固定 flush 睡眠。
func TestFailCloseFailureFrameSurvivesPacketLoss(t *testing.T) {
	lossOpts := func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = DefaultFailCloseGrace
	}
	t.Run("invite_invalid", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		fx := setupNetwork(t, env, "loss-invite-invalid")
		wrongKey, _ := protocol.NewInviteKey()
		id := newMemberIdentity(t, "loss-member", "loss-invite-invalid-fp")
		c := env.dial(t)
		c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=INVITE_INVALID", 4*time.Second)
	})

	t.Run("device_banned_join", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		fx := setupNetwork(t, env, "loss-device-banned-join")
		victimC, victimID, victimData := fx.joinMember(t, "loss-banned-join-fp", "victim", "受害者")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: victimData.MemberID})
		// 本子用例 FlushDelay=-1（事件不等待冲刷）：以权威关闭码为准，不检查 EVENT_KICKED 必达。
		waitClosedAppError(t, victimC, protocol.ConnErrKicked, "kicked", 3*time.Second)

		c := env.dial(t)
		c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, victimID, fx.hostKey), protocol.CodeDeviceBanned)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=DEVICE_BANNED", 4*time.Second)
	})

	t.Run("device_banned_resume", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		fx := setupNetwork(t, env, "loss-device-banned-resume")
		victimC, victimID, victimData := fx.joinMember(t, "loss-banned-resume-fp", "victim", "受害者")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: victimData.MemberID})
		waitClosedAppError(t, victimC, protocol.ConnErrKicked, "kicked", 3*time.Second)

		c := env.dial(t)
		sh := c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		req := resumeReq(fx.networkID, victimData.MemberID, victimID.seed, victimID.fingerprint, sh.Nonce)
		callExpectAPIError(t, c, protocol.TypeMemberResume, req, protocol.CodeDeviceBanned)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=DEVICE_BANNED", 4*time.Second)
	})

	t.Run("fingerprint_mismatch_resume", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		fx := setupNetwork(t, env, "loss-fp-mismatch")
		_, memberID, memberData := fx.joinMember(t, "loss-fp-orig", "member", "成员")
		other := newMemberIdentity(t, "other", "loss-fp-other")

		c := env.dial(t)
		sh := c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		req := resumeReq(fx.networkID, memberData.MemberID, memberID.seed, other.fingerprint, sh.Nonce)
		callExpectAPIError(t, c, protocol.TypeMemberResume, req, protocol.CodeFingerprintMismatch)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=FINGERPRINT_MISMATCH", 4*time.Second)
	})

	t.Run("host_auth_unauthorized", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		c := env.dial(t)
		c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.Signature{1, 2, 3}}, protocol.CodeUnauthorized)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=UNAUTHORIZED", 4*time.Second)
	})

	t.Run("invite_expired", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		fx := setupNetwork(t, env, "loss-invite-expired")
		env.clock.Advance(86400*time.Second + time.Second)
		id := newMemberIdentity(t, "late-member", "loss-invite-expired-fp")
		c := env.dial(t)
		c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, fx.hostKey), protocol.CodeInviteExpired)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=INVITE_EXPIRED", 4*time.Second)
	})

	t.Run("member_limit", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxMembersPerNetwork = 1
		}, lossOpts)
		fx := setupNetwork(t, env, "loss-member-limit")
		fx.joinMember(t, "loss-limit-first", "first", "甲")
		second := newMemberIdentity(t, "second", "loss-limit-second")
		c := env.dial(t)
		c.hello()
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, second, fx.hostKey), protocol.CodeMemberLimit)
		if dropped := drop.droppedCount(); dropped < 2 {
			t.Fatalf("only %d outbound datagrams dropped; failure frame loss was not exercised", dropped)
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code=MEMBER_LIMIT", 4*time.Second)
	})

	t.Run("unsupported_version", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, lossOpts)
		c := env.dial(t)
		drop.armDropLarge(2, failFrameDropMinLen)
		callExpectAPIError(t, c, protocol.TypeHello, &protocol.HelloRequest{Protocol: 999, ClientName: "failframe-test", ClientVersion: "0.2.6", Platform: "test"}, protocol.CodeUnsupportedVersion)
		if dropped := drop.droppedCount(); dropped < 1 {
			t.Fatalf("no outbound datagram dropped; failure frame loss was not exercised")
		}
		waitClosedAppError(t, c, protocol.ConnErrProtocolError, "unsupported protocol version; code=UNSUPPORTED_VERSION", 4*time.Second)
	})
}

// TestFailCloseTokenFallbackWhenFrameUndelivered：
// 把宽限压到 2ms，并用 armDropLarge(1, failFrameDropMinLen) 只丢弃服务端在失败路径上发出的
// 承载失败响应的数据报（≥80 B，实测 109–117 B）；宽限到期后发出的 CONNECTION_CLOSE 数据报
// （约 54–55 B）与 QUIC 可能先单独发送的 ACK-only 小数据报（约 24–26 B）正常送达。客户端拿不到
// APIError 帧，只能收到 CONNECTION_CLOSE；此时 reason 必须仍携带权威 API 错误码
// （"auth failed; code=INVITE_INVALID" / "auth failed; code=DEVICE_BANNED"），关闭码保持 0x1002。
// 这证明即使失败帧在链路上丢失，client 也能凭 reason 兜底精确分类而不退化为 UNAUTHORIZED。
//
// 注意（v0.2.6 集成修正）：早期版本用无差别的 armDrop(1)，当 QUIC 先单独发出 ACK-only 小包时
// 丢的是 ACK 而非失败帧，失败响应帧反而被送达，导致约 1.7%（5/300）误报
// “failure frame unexpectedly delivered despite forced loss”；产品行为正确，仅测试丢包夹具假设有误。
func TestFailCloseTokenFallbackWhenFrameUndelivered(t *testing.T) {
	fallbackOpts := func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = 2 * time.Millisecond
	}
	expectFallback := func(t *testing.T, c *testClient, drop *dropOutboundPacketConn, typ protocol.MessageType, req any, wantAPI string) {
		t.Helper()
		start := time.Now()
		resp, err := c.call(typ, req)
		if err == nil {
			t.Fatalf("failure frame unexpectedly delivered despite forced loss: resp=%+v; packet trace: %s", resp, drop.traceString())
		}
		var apiErr *protocol.APIError
		if errors.As(err, &apiErr) {
			t.Fatalf("failure frame was delivered as APIError(%s); fallback path not exercised; packet trace: %s", apiErr.Code, drop.traceString())
		}
		t.Logf("join call returned after %v: err=%v; packet trace: %s", time.Since(start), err, drop.traceString())
		select {
		case <-c.conn.Context().Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("timeout waiting for connection close (want 0x1002 %q); packet trace: %s", "auth failed; code="+wantAPI, drop.traceString())
		}
		waitClosedAppError(t, c, protocol.ConnErrAuthFailed, "auth failed; code="+wantAPI, time.Second)
	}

	t.Run("invite_invalid", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, fallbackOpts)
		fx := setupNetwork(t, env, "fallback-invite")
		wrongKey, _ := protocol.NewInviteKey()
		id := newMemberIdentity(t, "fallback-member", "fallback-invite-fp")
		c := env.dial(t)
		c.hello()
		drop.armDropLarge(1, failFrameDropMinLen)
		expectFallback(t, c, drop, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
		if dropped := drop.droppedCount(); dropped == 0 {
			t.Fatal("no outbound datagram dropped; fallback was not exercised under loss")
		}
	})

	t.Run("device_banned", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, fallbackOpts)
		fx := setupNetwork(t, env, "fallback-banned")
		victimC, victimID, victimData := fx.joinMember(t, "fallback-banned-fp", "victim", "受害者")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: victimData.MemberID})
		waitClosedAppError(t, victimC, protocol.ConnErrKicked, "kicked", 3*time.Second)

		c := env.dial(t)
		c.hello()
		drop.armDropLarge(1, failFrameDropMinLen)
		expectFallback(t, c, drop, protocol.TypeMemberJoin, joinRequestFor(fx.networkID, victimID, fx.hostKey), protocol.CodeDeviceBanned)
		if dropped := drop.droppedCount(); dropped == 0 {
			t.Fatal("no outbound datagram dropped; fallback was not exercised under loss")
		}
	})
}

// TestFailCloseFailureFrameRetransmittedAfterBlackout：
// 模拟高延迟/短时链路中断：FlushDelay=-1（不等待事件冲刷），失败请求发出后 150ms 内服务端
// 出站数据报全部丢弃（失败响应首包及随后的 PTO 重传都丢弃）。服务端保持连接（宽限 3s），
// 由 QUIC PTO 在链路恢复后重传失败响应；客户端必须在关闭前收到 INVITE_INVALID/DEVICE_BANNED，
// 且耗时不少于黑障时长（证明没有依赖固定 flush 睡眠提前关闭）。生产式客户端读到响应后关闭，
// 服务端立即完成清理。
func TestFailCloseFailureFrameRetransmittedAfterBlackout(t *testing.T) {
	const blackout = 150 * time.Millisecond
	highLatencyOpts := func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = 3 * time.Second
	}
	runBlackoutCase := func(t *testing.T, env *testEnv, drop *dropOutboundPacketConn, c *testClient, baselineConns int, req any, wantAPI string) {
		t.Helper()
		drop.armBlackout(blackout)
		start := time.Now()
		callExpectAPIError(t, c, protocol.TypeMemberJoin, req, wantAPI)
		elapsed := time.Since(start)
		if elapsed < blackout {
			t.Fatalf("%s delivered after %v, before the %v blackout ended; test did not exercise retransmission", wantAPI, elapsed, blackout)
		}
		if dropped := drop.droppedCount(); dropped == 0 {
			t.Fatalf("%s: no outbound datagram dropped during blackout", wantAPI)
		}
		if err := c.conn.CloseWithError(0, "member join failed"); err != nil {
			t.Fatalf("client CloseWithError: %v", err)
		}
		eventually(t, 3*time.Second, func() bool { return serverConnCount(env.srv) == baselineConns })
	}

	t.Run("invite_invalid", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, highLatencyOpts)
		fx := setupNetwork(t, env, "blackout-invite")
		baselineConns := serverConnCount(env.srv)
		wrongKey, _ := protocol.NewInviteKey()
		id := newMemberIdentity(t, "blackout-member", "blackout-invite-fp")
		c := env.dial(t)
		c.hello()
		runBlackoutCase(t, env, drop, c, baselineConns, joinRequestFor(fx.networkID, id, wrongKey), protocol.CodeInviteInvalid)
	})

	t.Run("device_banned", func(t *testing.T) {
		env, drop := newDropFailFrameEnv(t, nil, highLatencyOpts)
		fx := setupNetwork(t, env, "blackout-banned")
		victimC, victimID, victimData := fx.joinMember(t, "blackout-banned-fp", "victim", "受害者")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: victimData.MemberID})
		// FlushDelay=-1：不要求 EVENT_KICKED 必达，以权威关闭码为准。
		waitClosedAppError(t, victimC, protocol.ConnErrKicked, "kicked", 3*time.Second)
		baselineConns := serverConnCount(env.srv)
		c := env.dial(t)
		c.hello()
		runBlackoutCase(t, env, drop, c, baselineConns, joinRequestFor(fx.networkID, victimID, fx.hostKey), protocol.CodeDeviceBanned)
	})
}

// TestEventCloseReasonsRemainUnchanged 验证控制流事件 + 权威关闭码路径（踢出/网络删除/接管替换/
// 优雅停机）仍按原 FlushDelay 语义送达事件与关闭码，reason 保持原短说明、不追加 `; code=`。
func TestEventCloseReasonsRemainUnchanged(t *testing.T) {
	t.Run("kicked", func(t *testing.T) {
		env := newTestEnv(t, withFailFrameLimits)
		fx := setupNetwork(t, env, "event-kicked")
		mc, _, data := fx.joinMember(t, "event-kicked-fp", "member", "成员")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: data.MemberID})
		mc.waitEvent(protocol.TypeEventKicked, 3*time.Second)
		waitClosedAppError(t, mc, protocol.ConnErrKicked, "kicked", 3*time.Second)
	})

	t.Run("network_deleted", func(t *testing.T) {
		env := newTestEnv(t, withFailFrameLimits)
		fx := setupNetwork(t, env, "event-net-deleted")
		mc, _, _ := fx.joinMember(t, "event-net-deleted-fp", "member", "成员")
		callOK[protocol.NetworkDeleteData](t, fx.host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: fx.networkID})
		mc.waitEvent(protocol.TypeEventNetworkDeleted, 3*time.Second)
		waitClosedAppError(t, mc, protocol.ConnErrNetworkDeleted, "network deleted", 3*time.Second)
	})

	t.Run("replaced", func(t *testing.T) {
		env := newTestEnv(t, withFailFrameLimits)
		fx := setupNetwork(t, env, "event-replaced")
		oldC, id, data := fx.joinMember(t, "event-replaced-fp", "member", "成员")
		newC := env.dial(t)
		newC.resume(fx.networkID, data.MemberID, id.seed, id.fingerprint)
		oldC.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		waitClosedAppError(t, oldC, protocol.ConnErrGoingAway, "replaced", 3*time.Second)
	})

	t.Run("server_shutdown", func(t *testing.T) {
		env := newTestEnv(t, withFailFrameLimits)
		fx := setupNetwork(t, env, "event-shutdown")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := env.srv.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
		fx.host.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		waitClosedAppError(t, fx.host, protocol.ConnErrGoingAway, "server shutdown", 3*time.Second)
	})
}

// dialFailFrameClient 与 testEnv.dial 等价，但可在非测试主协程中安全调用（返回错误而非 t.Fatal）。
func dialFailFrameClient(env *testEnv) (*testClient, error) {
	tlsConf, err := transport.ClientTLSConfig(env.fp)
	if err != nil {
		return nil, fmt.Errorf("ClientTLSConfig: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, env.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	ctrl, err := conn.OpenStreamSync(ctx)
	if err != nil {
		_ = conn.CloseWithError(0, "dial failed")
		return nil, fmt.Errorf("open control stream: %w", err)
	}
	c := &testClient{
		t: env.t, env: env, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl),
		pending: make(map[uint64]chan *protocol.Response),
		events:  make(chan protocol.Frame, 1024),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func rawHelloForFailFrame(c *testClient) error {
	resp, err := c.call(protocol.TypeHello, &protocol.HelloRequest{ClientName: "failframe-stress", ClientVersion: "0.2.6", Platform: "test"})
	if err != nil {
		return fmt.Errorf("hello call: %w", err)
	}
	if resp == nil || !resp.OK {
		return fmt.Errorf("hello returned error: %+v", resp)
	}
	return nil
}

// TestFailCloseConcurrentStress：
// 24 个连接并发执行失败加入（12 个无效邀请码 → INVITE_INVALID，12 个被拉黑指纹 → DEVICE_BANNED），
// 全程每第 3 个服务端出站数据报被丢弃（握手/失败帧/ACK 均承压，触发多次 QUIC 重传）。
// 生产式客户端读到失败响应后立即关闭（应用层确认）；断言每个连接都拿到精确 APIError 帧、
// 无 UNAUTHORIZED 退化、无超时/传输错误，并且服务端连接全部清理（仅余房主连接）。
func TestFailCloseConcurrentStress(t *testing.T) {
	const nInvalid, nBanned = 12, 12
	env, drop := newDropFailFrameEnv(t, nil, func(o *Options) {
		o.FlushDelay = -1
		o.FailCloseGrace = 3 * time.Second
	})
	fx := setupNetwork(t, env, "stress-failframe")

	banned := make([]*memberIdentity, 0, nBanned)
	for i := 0; i < nBanned; i++ {
		mc, id, data := fx.joinMember(t, fmt.Sprintf("stress-banned-fp-%d", i), fmt.Sprintf("banned-%d", i), "")
		callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: data.MemberID})
		waitClosedAppError(t, mc, protocol.ConnErrKicked, "kicked", 3*time.Second)
		banned = append(banned, id)
	}
	wrongKey, _ := protocol.NewInviteKey()
	type stressTask struct {
		idx  int
		id   *memberIdentity
		key  protocol.InviteKey
		want string
	}
	tasks := make([]stressTask, 0, nInvalid+nBanned)
	for i := 0; i < nInvalid; i++ {
		id := newMemberIdentity(t, fmt.Sprintf("invalid-%d", i), fmt.Sprintf("stress-invalid-fp-%d", i))
		tasks = append(tasks, stressTask{idx: len(tasks), id: id, key: wrongKey, want: protocol.CodeInviteInvalid})
	}
	for _, id := range banned {
		tasks = append(tasks, stressTask{idx: len(tasks), id: id, key: fx.hostKey, want: protocol.CodeDeviceBanned})
	}

	baselineConns := serverConnCount(env.srv)
	type stressResult struct {
		idx  int
		want string
		code string
		err  error
	}
	results := make(chan stressResult, len(tasks))
	drop.armEvery(3)
	for _, tk := range tasks {
		go func(tk stressTask) {
			res := stressResult{idx: tk.idx, want: tk.want}
			c, err := dialFailFrameClient(env)
			if err != nil {
				res.err = err
				results <- res
				return
			}
			defer func() { _ = c.conn.CloseWithError(0, "stress done") }()
			if err := rawHelloForFailFrame(c); err != nil {
				res.err = err
				results <- res
				return
			}
			resp, err := c.call(protocol.TypeMemberJoin, joinRequestFor(fx.networkID, tk.id, tk.key))
			if err != nil {
				res.err = fmt.Errorf("want APIError %s, got transport error: %w", tk.want, err)
				results <- res
				return
			}
			if resp == nil || resp.OK || resp.Error == nil {
				res.err = fmt.Errorf("want APIError %s, got response %+v", tk.want, resp)
				results <- res
				return
			}
			res.code = resp.Error.Code
			results <- res
		}(tk)
	}
	for i := 0; i < len(tasks); i++ {
		res := <-results
		if res.err != nil {
			t.Errorf("stress task %d (want %s): %v", res.idx, res.want, res.err)
			continue
		}
		if res.code != res.want {
			t.Errorf("stress task %d: API error code = %q, want %q", res.idx, res.code, res.want)
		}
	}
	dropped := drop.droppedCount()
	drop.disarm()
	if dropped == 0 {
		t.Fatal("stress ran without any dropped server datagram; packet loss was not exercised")
	}
	eventually(t, 5*time.Second, func() bool { return serverConnCount(env.srv) == baselineConns })
	t.Logf("concurrent fail-close stress: tasks=%d dropped_server_datagrams=%d all answered with authoritative APIError", len(tasks), dropped)
}
