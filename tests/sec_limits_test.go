package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// withRates / withLimits 在保持其余放宽值不变的前提下收紧某一组配置。
func withRates(mut func(*config.RateLimits)) func(*config.ServerConfig) {
	return func(c *config.ServerConfig) {
		r := c.RateLimits
		mut(&r)
		c.RateLimits = r
	}
}

func withLimits(mut func(*protocol.Limits)) func(*config.ServerConfig) {
	return func(c *config.ServerConfig) {
		l := c.Limits
		mut(&l)
		c.Limits = l
	}
}

func chainMutations(muts ...func(*config.ServerConfig)) func(*config.ServerConfig) {
	return func(c *config.ServerConfig) {
		for _, m := range muts {
			m(c)
		}
	}
}

// probeAdmission 尝试建立一条完整可用的连接（TLS 握手 → 打开控制流 → HELLO 成功）。
// 返回是否被准入；被拒绝时返回服务端 CONNECTION_CLOSE 的应用错误码（若能获取）。
func probeAdmission(t *testing.T, env *relayEnv) (admitted bool, closeCode quic.ApplicationErrorCode, detail string) {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(env.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, env.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		var ae *quic.ApplicationError
		if errors.As(err, &ae) {
			return false, ae.ErrorCode, ae.ErrorMessage
		}
		return false, 0, "dial error: " + err.Error()
	}
	defer func() { _ = conn.CloseWithError(0, "probe done") }()
	type res struct {
		ok     bool
		detail string
	}
	done := make(chan res, 1)
	go func() {
		st, oerr := conn.OpenStreamSync(ctx)
		if oerr != nil {
			done <- res{false, "open control stream: " + oerr.Error()}
			return
		}
		f, ferr := protocol.RequestFrame(protocol.TypeHello, &protocol.HelloRequest{RequestHeader: protocol.RequestHeader{ID: 1}, ClientName: "qa-probe"})
		if ferr != nil {
			done <- res{false, ferr.Error()}
			return
		}
		if werr := protocol.WriteFrame(st, f); werr != nil {
			done <- res{false, "write HELLO: " + werr.Error()}
			return
		}
		_ = st.SetReadDeadline(time.Now().Add(2 * time.Second))
		rf, rerr := protocol.ReadFrame(st, protocol.MaxPreAuthPayload)
		if rerr != nil {
			done <- res{false, "read HELLO response: " + rerr.Error()}
			return
		}
		resp, perr := protocol.ParseResponse(rf)
		if perr != nil || !resp.OK {
			done <- res{false, fmt.Sprintf("HELLO rejected: %v %+v", perr, resp)}
			return
		}
		done <- res{true, ""}
	}()
	select {
	case r := <-done:
		if r.ok {
			return true, 0, ""
		}
		select {
		case <-conn.Context().Done():
		default:
			// 给 CONNECTION_CLOSE 一点时间到达。
			select {
			case <-conn.Context().Done():
			case <-time.After(300 * time.Millisecond):
			}
		}
		cause := context.Cause(conn.Context())
		var ae *quic.ApplicationError
		if errors.As(cause, &ae) {
			return false, ae.ErrorCode, ae.ErrorMessage
		}
		return false, 0, r.detail
	case <-conn.Context().Done():
	case <-time.After(3500 * time.Millisecond):
	}
	cause := context.Cause(conn.Context())
	var ae *quic.ApplicationError
	if errors.As(cause, &ae) {
		return false, ae.ErrorCode, ae.ErrorMessage
	}
	return false, 0, "timeout waiting for admission outcome"
}

// TestQA08_ControlRequestFloodIsRateLimited 对应验收项 (8)：单连接控制请求洪水被 RATE_LIMITED
// （附 retry_after_ms）并在持续滥用后以 ConnErrRateLimited 断开；服务端保持健康。
func TestQA08_ControlRequestFloodIsRateLimited(t *testing.T) {
	env := newRelayEnv(t, relayOptions{mutate: withRates(func(r *config.RateLimits) {
		r.ControlRequestsPerSecondPerConn = 5
	})})
	c := env.dialRaw(t)
	c.hostLogin(env) // HELLO + HOST_AUTH 消耗 2 个令牌

	okCount, rlCount := 0, 0
	for i := 0; i < 80; i++ {
		resp, err := c.call(protocol.TypePing, &protocol.PingRequest{})
		if err != nil {
			break
		}
		if resp.OK {
			okCount++
			continue
		}
		if resp.Error == nil || resp.Error.Code != protocol.CodeRateLimited {
			t.Fatalf("unexpected response during flood: %+v", resp)
		}
		rlCount++
		if resp.Error.RetryAfterMS <= 0 {
			t.Fatalf("RATE_LIMITED response missing retry_after_ms: %+v", resp.Error)
		}
	}
	if okCount < 3 {
		t.Fatalf("initial burst unexpectedly small: ok=%d rate_limited=%d", okCount, rlCount)
	}
	if okCount > 8 {
		t.Fatalf("rate limiter did not cap requests (ok=%d at burst 5); limit ineffective", okCount)
	}
	if rlCount < 10 {
		t.Fatalf("too few RATE_LIMITED responses before close: %d (ok=%d)", rlCount, okCount)
	}
	c.expectClosed(protocol.ConnErrRateLimited, 4*time.Second)
	t.Logf("control flood: ok=%d rate_limited=%d -> closed 0x1008 (RATE_LIMITED)", okCount, rlCount)

	// 服务端仍健康：新连接（新的令牌桶）可正常认证与 PING。
	healthy := env.dialRaw(t)
	healthy.hostLogin(env)
	if resp, err := healthy.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
		t.Fatalf("server unhealthy after control flood: %v %+v", err, resp)
	}
}

// TestQA08_AuthAndJoinAttemptRateLimits 对应验收项 (8)：按 IP 的认证失败窗口与加入尝试窗口。
func TestQA08_AuthAndJoinAttemptRateLimits(t *testing.T) {
	t.Run("auth_failures_window", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withRates(func(r *config.RateLimits) {
			r.AuthFailuresPerMinutePerIP = 3
			r.JoinAttemptsPerMinutePerIP = 100
		})})
		fx := setupRawRoom(t, env, "auth-window-room")
		wrongSeed := newDeviceSeed(t)
		for i := 0; i < 3; i++ {
			c := env.dialRaw(t)
			sh := c.hello()
			if i == 0 {
				// 第 1 次用 zero 签名，其余用错误密钥签名。
				callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
			} else {
				callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(wrongSeed.PrivateKey(), sh.Nonce)}, protocol.CodeUnauthorized)
			}
			c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		}
		// 第 4 次即使携带正确签名，也被按 IP 认证失败窗口拦截并关闭。
		c4 := env.dialRaw(t)
		sh4 := c4.hello()
		apiErr := callErrAPI(t, c4, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, sh4.Nonce)}, protocol.CodeRateLimited)
		if apiErr.RetryAfterMS <= 0 {
			t.Fatalf("auth rate limit response missing retry_after_ms: %+v", apiErr)
		}
		c4.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		// 同一 IP 的 MEMBER_JOIN 也被同一窗口拦截。
		c5 := env.dialRaw(t)
		c5.hello()
		apiErr = callErrAPI(t, c5, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "blocked-by-auth-window",
		}, protocol.CodeRateLimited)
		if apiErr.RetryAfterMS <= 0 {
			t.Fatalf("join blocked by auth window missing retry_after_ms: %+v", apiErr)
		}
		c5.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		// 已认证的房主连接不受影响。
		if resp, err := fx.host.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("existing authenticated session broken by IP rate limit: %v %+v", err, resp)
		}
	})

	t.Run("join_attempts_window", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withRates(func(r *config.RateLimits) {
			r.JoinAttemptsPerMinutePerIP = 3
			r.AuthFailuresPerMinutePerIP = 100
		})})
		fx := setupRawRoom(t, env, "join-window-room")
		for i := 0; i < 3; i++ {
			c := env.dialRaw(t)
			c.hello()
			callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
				NetworkID: fx.networkID, InviteKey: newInviteKey(t), DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "guesser",
			}, protocol.CodeInviteInvalid)
			c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		}
		// 第 4 次即使使用正确的邀请密钥也被加入尝试窗口拦截（防止暴力猜测邀请码）。
		c4 := env.dialRaw(t)
		c4.hello()
		apiErr := callErrAPI(t, c4, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "legit-but-limited",
		}, protocol.CodeRateLimited)
		if apiErr.RetryAfterMS <= 0 {
			t.Fatalf("join rate limit response missing retry_after_ms: %+v", apiErr)
		}
		c4.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		// 服务端状态未被无效尝试污染：成员数为 0。
		rd := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
		if len(rd.Room.Members) != 0 {
			t.Fatalf("guess attempts created member records: %+v", rd.Room.Members)
		}
	})
}

// TestQA08_ConnectionLimits 对应验收项 (8)：全局/单 IP 连接上限与握手尝试速率限制（专项环境）。
func TestQA08_ConnectionLimits(t *testing.T) {
	t.Run("global_max_connections", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: chainMutations(
			func(c *config.ServerConfig) { c.MaxConnections = 3 },
			withRates(func(r *config.RateLimits) {
				r.MaxConnectionsPerIP = 50
				r.ConnectionAttemptsPerSecondPerIP = 1000
			}),
		)})
		holders := make([]*rawClient, 3)
		for i := range holders {
			c := env.dialRaw(t)
			c.hello()
			if resp, err := c.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
				t.Fatalf("holder %d not usable: %v %+v", i, err, resp)
			}
			holders[i] = c
		}
		admitted, code, detail := probeAdmission(t, env)
		if admitted {
			t.Fatal("4th connection admitted despite max_connections=3")
		}
		if code != quic.ApplicationErrorCode(protocol.ConnErrServerBusy) {
			t.Fatalf("4th connection close code = 0x%X (%s), want ConnErrServerBusy 0x%X", uint64(code), detail, uint64(protocol.ConnErrServerBusy))
		}
		// 释放一条已占用连接后，新连接可被接纳。
		_ = holders[0].conn.CloseWithError(0, "release slot")
		var last *rawClient
		waitFor(t, 4*time.Second, "new connection admitted after a slot is freed", func() bool {
			c := env.tryDialRaw(t)
			if c == nil {
				return false
			}
			last = c
			return true
		})
		last.hello()
		if resp, err := last.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("connection admitted after slot release not usable: %v %+v", err, resp)
		}
	})

	t.Run("per_ip_max_connections", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: chainMutations(
			func(c *config.ServerConfig) { c.MaxConnections = 50 },
			withRates(func(r *config.RateLimits) {
				r.MaxConnectionsPerIP = 2
				r.ConnectionAttemptsPerSecondPerIP = 1000
			}),
		)})
		a := env.dialRaw(t)
		a.hello()
		b := env.dialRaw(t)
		b.hello()
		if resp, err := a.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("conn a unusable: %v", err)
		}
		admitted, code, detail := probeAdmission(t, env)
		if admitted {
			t.Fatal("3rd connection from same IP admitted despite max_connections_per_ip=2")
		}
		if code != quic.ApplicationErrorCode(protocol.ConnErrServerBusy) {
			t.Fatalf("3rd same-IP connection close code = 0x%X (%s), want ConnErrServerBusy 0x%X", uint64(code), detail, uint64(protocol.ConnErrServerBusy))
		}
		_ = b.conn.CloseWithError(0, "release ip slot")
		var last *rawClient
		waitFor(t, 4*time.Second, "new connection admitted after per-IP slot is freed", func() bool {
			c := env.tryDialRaw(t)
			if c == nil {
				return false
			}
			last = c
			return true
		})
		last.hello()
		_ = last
	})

	t.Run("handshake_attempts_rate", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: chainMutations(
			func(c *config.ServerConfig) { c.MaxConnections = 200 },
			withRates(func(r *config.RateLimits) {
				r.MaxConnectionsPerIP = 200
				r.ConnectionAttemptsPerSecondPerIP = 2
			}),
		)})
		admitted, rateLimited := 0, 0
		for i := 0; i < 8; i++ {
			ok, code, _ := probeAdmission(t, env)
			if ok {
				admitted++
				continue
			}
			if code == quic.ApplicationErrorCode(protocol.ConnErrRateLimited) {
				rateLimited++
			}
		}
		if admitted < 2 || admitted > 4 {
			t.Fatalf("burst of 8 dials admitted %d, want ~2 (burst of connection_attempts_per_second_per_ip=2)", admitted)
		}
		if rateLimited < 4 {
			t.Fatalf("only %d of 8 dials were rate-limited with 0x1008; attempt limiter ineffective", rateLimited)
		}
		t.Logf("handshake burst: admitted=%d rate_limited=%d", admitted, rateLimited)
	})

	t.Run("auth_timeout_closes_unauthenticated", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{authTimeout: 350 * time.Millisecond})
		c := env.dialRaw(t)
		c.hello() // 完成 HELLO 但迟迟不认证
		start := time.Now()
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("auth timeout took too long: %v", elapsed)
		}
		// 认证超时的连接不能随后再认证成功（已关闭）。
		if _, err := c.call(protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, c.lastNonce)}); err == nil {
			t.Fatal("connection accepted HOST_AUTH after auth timeout")
		}
	})
}

// TestQA08_ResourceLimitsAndFrameBounds 对应验收项 (8)：房间/服务/成员上限、端口冲突、字段校验、
// 认证后控制帧载荷上限与认证前 4096 字节上限。
func TestQA08_ResourceLimitsAndFrameBounds(t *testing.T) {
	env := newRelayEnv(t, relayOptions{mutate: chainMutations(
		withLimits(func(l *protocol.Limits) {
			l.MaxRooms = 1
			l.MaxServicesPerRoom = 2
			l.MaxMembersPerRoom = 2
			l.MaxControlPayload = 1024
		}),
	)})

	host := env.dialRaw(t)
	host.hostLogin(env)
	nid1 := newNetworkID(t)
	callOK[protocol.RoomData](t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid1, Name: "limits-room"})
	// 房间上限。
	nid2 := newNetworkID(t)
	callErrAPI(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid2, Name: "second-room"}, protocol.CodeRoomLimit)

	// 服务上限 / 端口冲突 / 幂等。
	svcA := newService(t, "tcp-a", protocol.ProtocolTCP, 1001, 5000)
	svcC := newService(t, "tcp-c", protocol.ProtocolTCP, 1003, 5000)
	svcB := newService(t, "udp-b", protocol.ProtocolUDP, 1002, 5000)
	svc3 := newService(t, "tcp-3", protocol.ProtocolTCP, 1004, 5002)
	callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svcA})
	callErrAPI(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svcC}, protocol.CodePortConflict)
	callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svcB}) // 不同协议允许同对外端口
	callErrAPI(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svc3}, protocol.CodeServiceLimit)
	// 同 ID 同内容幂等：不报错、不占新名额。
	rd := callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svcA})
	if len(rd.Room.Services) != 2 {
		t.Fatalf("idempotent SERVICE_SET changed service count: %d", len(rd.Room.Services))
	}
	// 非法服务声明 → BAD_REQUEST（连接保持，不崩溃）。
	badSvcs := []protocol.Service{
		func() protocol.Service {
			s := newService(t, "x", protocol.ProtocolTCP, 1, 1)
			s.ExternalPort = 0
			return s
		}(),
		func() protocol.Service {
			s := newService(t, "x", protocol.ProtocolTCP, 1, 1)
			s.LocalPort = 65536
			return s
		}(),
		func() protocol.Service { s := newService(t, "x", "icmp", 1, 1); return s }(),
		{Name: "zero-id", Protocol: protocol.ProtocolTCP, LocalPort: 1, ExternalPort: 6000},
		func() protocol.Service {
			s := newService(t, "x", protocol.ProtocolTCP, 1, 1)
			s.Name = strings.Repeat("n", 97)
			return s
		}(),
		func() protocol.Service {
			s := newService(t, "x", protocol.ProtocolTCP, 1, 1)
			s.Name = " bad"
			return s
		}(),
	}
	for i, bad := range badSvcs {
		callErrAPI(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: bad}, protocol.CodeBadRequest)
		_ = i
	}
	// 删除一个后可新增。
	callOK[protocol.RoomData](t, host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: nid1, ServiceID: svcA.ServiceID})
	callErrAPI(t, host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: nid1, ServiceID: svcA.ServiceID}, protocol.CodeServiceNotFound)
	svcNew := newService(t, "tcp-new", protocol.ProtocolTCP, 1005, 5000)
	rd = callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid1, Service: svcNew})
	if len(rd.Room.Services) != 2 {
		t.Fatalf("service count after delete+add = %d, want 2", len(rd.Room.Services))
	}

	// 成员上限（含离线记录）：先登记邀请码，再让 2 名成员加入，第 3 名被 MEMBER_LIMIT 拒绝。
	key := newInviteKey(t)
	callOK[protocol.RoomData](t, host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nid1, KeyHash: key.Hash(), ExpiresAt: 0})
	m1 := env.dialRaw(t)
	m1.join(nid1, key, newDeviceSeed(t), "member-1")
	m2 := env.dialRaw(t)
	m2.join(nid1, key, newDeviceSeed(t), "member-2")
	m3 := env.dialRaw(t)
	m3.hello()
	callErrAPI(t, m3, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: nid1, InviteKey: key, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "member-3"}, protocol.CodeMemberLimit)
	m3.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)

	// 认证后控制帧载荷超过 limits.max_control_payload=1024 → 协议错误关闭。
	oversizedPostAuth := []byte(`{"id":777,"pad":"` + strings.Repeat("x", 2000) + `"}`)
	if len(oversizedPostAuth) <= 1024 {
		t.Fatal("test bug: oversized payload not > 1024")
	}
	if err := host.sendFrame(protocol.Frame{Type: protocol.TypePing, Payload: oversizedPostAuth}); err != nil {
		t.Fatalf("send oversized post-auth frame: %v", err)
	}
	host.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// 认证前控制帧超过 MaxPreAuthPayload(4096) → 协议错误关闭（即使 limits.max_control_payload 更大）。
	pre := env.dialRaw(t)
	// 仅写帧头声明 5000 字节载荷：服务端必须立即因超限拒绝，而不是等待/分配 5000 字节。
	if err := pre.writeBytes([]byte{byte(protocol.TypeHello), 0, 0, 0, 0, 0, 0x13, 0x88}); err != nil {
		t.Fatalf("write oversized pre-auth header: %v", err)
	}
	pre.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// 服务端仍健康：新连接可认证并 PING / 查询（这里用新连接认证后 PING）。
	h2 := env.dialRaw(t)
	h2.hostLogin(env)
	if resp, err := h2.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
		t.Fatalf("relay unhealthy after limit tests: %v %+v", err, resp)
	}
}

// TestQA08_MalformedFramesNeverCrashServer 对应验收项 (8)：畸形帧/非法 JSON/非法 id/未知请求类型
// 均被安全处理（BAD_REQUEST/UNSUPPORTED_MESSAGE/协议错误关闭），服务端持续可用。
func TestQA08_MalformedFramesNeverCrashServer(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})

	t.Run("frame_header_violations", func(t *testing.T) {
		cases := []struct {
			name string
			raw  []byte
			desc string
		}{
			{"flags_nonzero", []byte{0x01, 0x01, 0, 0, 0, 0, 0, 0x02, '{', '}'}, "flags 非零"},
			{"reserved_nonzero", []byte{0x01, 0, 0x01, 0, 0, 0, 0, 0x02, '{', '}'}, "reserved 非零"},
			{"huge_length", []byte{0x01, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF}, "载荷长度 uint32 极大"},
			{"random_garbage", []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}, "随机垃圾字节"},
			{"truncated_frame", []byte{0x01, 0, 0, 0, 0, 0, 0, 0x10, '{', '}'}, "声明 16 字节但只有 2 字节（截断，随后关闭写端）"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c := env.dialRaw(t)
				if err := c.writeBytes(tc.raw); err != nil {
					t.Fatalf("write raw bytes: %v", err)
				}
				if tc.name == "truncated_frame" {
					// 半关闭写端，让服务端读到 EOF 并判定截断。
					_ = c.ctrl.Close()
				}
				c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
			})
		}
	})

	t.Run("non_request_frames_on_control_stream", func(t *testing.T) {
		frames := []protocol.Frame{
			{Type: protocol.TypeEventGoingAway, Payload: []byte(`{"reason":"forged"}`)},
			{Type: protocol.TypeEventRoomState, Payload: []byte(`{"room":{}}`)},
			{Type: protocol.TypeHostAuth.ResponseType(), Payload: []byte(`{"id":1,"ok":true}`)},
			{Type: protocol.TypeStreamHello, Payload: []byte(`{"protocol":"tcp"}`)},
		}
		for _, f := range frames {
			c := env.dialRaw(t)
			c.hello()
			if err := c.sendFrame(f); err != nil {
				t.Fatalf("send non-request frame %s: %v", f.Type, err)
			}
			c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
		}
	})

	t.Run("malformed_requests_counted_then_closed", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hostLogin(env)
		// 1) 合法 id + 字段类型错误 → BAD_REQUEST（带原 id 回显），连接保持可用。
		if err := c.sendFrame(protocol.Frame{Type: protocol.TypeRoomOpen, Payload: []byte(`{"id":501,"network_id":123}`)}); err != nil {
			t.Fatal(err)
		}
		select {
		case resp := <-c.unmatched:
			if resp.ID != 501 || resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest {
				t.Fatalf("malformed #1 response = %+v, want BAD_REQUEST id=501", resp)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no BAD_REQUEST response for malformed #1")
		}
		if resp, err := c.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("connection unusable after single malformed request: %v %+v", err, resp)
		}
		// 2) 第 2 次畸形 → 再次 BAD_REQUEST。
		if err := c.sendFrame(protocol.Frame{Type: protocol.TypeRoomOpen, Payload: []byte(`{"id":502,"network_id":123}`)}); err != nil {
			t.Fatal(err)
		}
		select {
		case resp := <-c.unmatched:
			if resp.ID != 502 || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest {
				t.Fatalf("malformed #2 response = %+v", resp)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no BAD_REQUEST response for malformed #2")
		}
		// 3) 第 3 次 → BAD_REQUEST 后以协议错误关闭。
		if err := c.sendFrame(protocol.Frame{Type: protocol.TypeRoomOpen, Payload: []byte(`{"id":503,"network_id":123}`)}); err != nil {
			t.Fatal(err)
		}
		select {
		case resp := <-c.unmatched:
			if resp.ID != 503 || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest {
				t.Fatalf("malformed #3 response = %+v", resp)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no BAD_REQUEST response for malformed #3")
		}
		c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
	})

	t.Run("zero_request_id_counted_then_closed", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hostLogin(env)
		zeroPing := []byte(`{"id":0}`)
		for i := 0; i < 3; i++ {
			if err := c.sendFrame(protocol.Frame{Type: protocol.TypePing, Payload: zeroPing}); err != nil {
				// 第 3 次发送后服务端可能立即关闭，忽略写错误。
				break
			}
		}
		// 前两次应收到 id=0 的 BAD_REQUEST（进入 unmatched），随后连接关闭。
		select {
		case resp := <-c.unmatched:
			if resp.ID != 0 || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest {
				t.Fatalf("id=0 response = %+v, want BAD_REQUEST", resp)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no BAD_REQUEST for id=0 requests")
		}
		c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
	})

	t.Run("unknown_request_type_forward_compatible", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hostLogin(env)
		unknown := protocol.MessageType(0x3E)
		callErrAPI(t, c, unknown, &protocol.RequestHeader{}, protocol.CodeUnsupportedMessage)
		if resp, err := c.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("connection broken after unknown request type: %v %+v", err, resp)
		}
	})

	t.Run("server_still_healthy", func(t *testing.T) {
		h := env.dialRaw(t)
		h.hostLogin(env)
		nid := newNetworkID(t)
		rd := callOK[protocol.RoomData](t, h, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: "post-attack-room"})
		if rd.Room.Revision != 1 || !rd.Room.HostOnline {
			t.Fatalf("server state unhealthy after malformed input: %+v", rd.Room)
		}
	})
}

// TestQA08_MemberJoinFieldValidation 对应验收项 (8)：非法设备名等字段被 BAD_REQUEST 拒绝，
// 不崩溃、不建立成员记录，且不误关闭仍可修正后重试的连接。
func TestQA08_MemberJoinFieldValidation(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	fx := setupRawRoom(t, env, "join-validation-room")
	seed := newDeviceSeed(t)
	c := env.dialRaw(t)
	c.hello()
	badNames := []string{"", strings.Repeat("a", 97), " leading-space", "trailing-space ", "bad\nname", "bad\x00name", "\t"}
	for _, name := range badNames {
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: seed.PublicKey(), DeviceName: name,
		}, protocol.CodeBadRequest)
	}
	// 同一连接上字段校验失败不计入认证失败、不关闭连接：用合法设备名即可加入。
	auth := callOK[protocol.MemberAuthData](t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: seed.PublicKey(), DeviceName: "valid-name",
	})
	if auth.MemberID.IsZero() || len(auth.Room.Members) != 1 || auth.Room.Members[0].DeviceName != "valid-name" {
		t.Fatalf("valid join after field errors unexpected: %+v", auth)
	}
	// 非法字段尝试没有建立任何成员记录（房主快照只有 1 个成员）。
	rd := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
	if len(rd.Room.Members) != 1 {
		t.Fatalf("invalid join attempts created member records: %+v", rd.Room.Members)
	}
}

// TestQA08_TCPStreamAndUDPFlowLimits 对应验收项 (8)：单连接/单房主并发 TCP 中继流上限与 UDP flow/route 上限。
func TestQA08_TCPStreamAndUDPFlowLimits(t *testing.T) {
	t.Run("tcp_streams_per_member_conn", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withLimits(func(l *protocol.Limits) {
			l.MaxRelayStreamsPerConn = 2
			l.MaxRelayStreamsPerHost = 10
		})})
		fx := setupRawRoom(t, env, "stream-limit-room")
		svc := newService(t, "tcp", protocol.ProtocolTCP, 1001, 2001)
		fx.setService(t, svc)
		member := env.dialRaw(t)
		member.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "stream-member")

		s1 := member.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
		h1, _ := fx.host.acceptHostStream(3 * time.Second)
		s2 := member.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
		h2, _ := fx.host.acceptHostStream(3 * time.Second)

		// 第 3 条并发流：被 TOO_MANY_STREAMS 拒绝，房主不会收到新流。
		s3 := member.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, s3, protocol.RelayErrTooManyStreams)
		fx.host.expectNoHostStream(300 * time.Millisecond)

		// 前两条仍可正常转发（互不影响）。
		if _, err := s1.Write([]byte("one")); err != nil {
			t.Fatalf("s1 write: %v", err)
		}
		buf := make([]byte, 3)
		_ = h1.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := h1.Read(buf); err != nil || string(buf) != "one" {
			t.Fatalf("h1 read = %q err=%v", buf, err)
		}
		if _, err := h2.Write([]byte("two")); err != nil {
			t.Fatalf("h2 write: %v", err)
		}
		_ = s2.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := s2.Read(buf); err != nil || string(buf) != "two" {
			t.Fatalf("s2 read = %q err=%v", buf, err)
		}

		// 释放一条流后（两端都结束），额度恢复，可再开新流。
		_ = s1.Close()
		_ = h1.Close()
		waitFor(t, 4*time.Second, "relay stream quota released after s1/h1 closed", func() bool {
			s4 := member.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
			ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
			defer cancel()
			_, ok := acceptHostStreamSoft(ctx, fx.host)
			if !ok {
				readExpectStreamReset(t, s4, protocol.RelayErrTooManyStreams)
				return false
			}
			// 成功：清理掉这条探测流。
			s4.CancelWrite(0)
			s4.CancelRead(0)
			return true
		})
	})

	t.Run("tcp_streams_per_host", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withLimits(func(l *protocol.Limits) {
			l.MaxRelayStreamsPerConn = 10
			l.MaxRelayStreamsPerHost = 1
		})})
		fx := setupRawRoom(t, env, "host-stream-limit-room")
		svc := newService(t, "tcp", protocol.ProtocolTCP, 1001, 2001)
		fx.setService(t, svc)
		ma := env.dialRaw(t)
		ma.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "member-A")
		mb := env.dialRaw(t)
		mb.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "member-B")

		sa := ma.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
		ha, _ := fx.host.acceptHostStream(3 * time.Second)
		// 房主并发额度 1 已被 A 占用 → B 的新流被 TOO_MANY_STREAMS 拒绝，房主无新流。
		sb := mb.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, sb, protocol.RelayErrTooManyStreams)
		fx.host.expectNoHostStream(300 * time.Millisecond)

		// A 的流仍可用；释放后 B 可建立中继。
		if _, err := sa.Write([]byte("ok")); err != nil {
			t.Fatalf("sa write: %v", err)
		}
		buf := make([]byte, 2)
		_ = ha.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := ha.Read(buf); err != nil || string(buf) != "ok" {
			t.Fatalf("ha read = %q err=%v", buf, err)
		}
		_ = sa.Close()
		_ = ha.Close()
		waitFor(t, 4*time.Second, "host relay quota released and member B admitted", func() bool {
			sb2 := mb.openRelayStream(t, fx.networkID, svc.ServiceID, protocol.ProtocolTCP)
			ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
			defer cancel()
			hb, ok := acceptHostStreamSoft(ctx, fx.host)
			if !ok {
				readExpectStreamReset(t, sb2, protocol.RelayErrTooManyStreams)
				return false
			}
			sb2.CancelWrite(0)
			sb2.CancelRead(0)
			hb.CancelWrite(0)
			hb.CancelRead(0)
			return true
		})
	})

	t.Run("udp_flows_per_member_conn", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withLimits(func(l *protocol.Limits) {
			l.MaxUDPFlowsPerConn = 2
			l.MaxUDPRoutesPerHost = 50
		})})
		fx := setupRawRoom(t, env, "udp-flow-limit-room")
		svc := newService(t, "udp", protocol.ProtocolUDP, 1001, 2001)
		fx.setService(t, svc)
		member := env.dialRaw(t)
		member.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "udp-member")
		send := func(flow uint32, msg uint32, chunk string) {
			pkt := mustEncodeDatagram(t, protocol.DatagramHeader{
				Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
				FlowID: flow, MsgID: msg, FragIndex: 0, FragCount: 1, ServiceID: svc.ServiceID, NetworkID: fx.networkID,
			}, []byte(chunk))
			mustSendDatagram(t, member, pkt)
		}
		send(41, 1, "flow-41")
		send(42, 1, "flow-42")
		send(43, 1, "flow-43") // 超限：应被静默丢弃
		got := map[string]bool{}
		for i := 0; i < 2; i++ {
			pkt := mustRecvDatagram(t, fx.host, 2*time.Second, fmt.Sprintf("allowed udp flow %d", i+1))
			h, chunk, err := protocol.DecodeDatagram(pkt)
			if err != nil || h.FlowID == 0 {
				t.Fatalf("bad forwarded datagram: %v %+v", err, h)
			}
			got[string(chunk)] = true
		}
		if !got["flow-41"] || !got["flow-42"] {
			t.Fatalf("allowed flows not both delivered: %v", got)
		}
		expectNoDatagram(t, fx.host, 350*time.Millisecond, "host after 3rd flow exceeding max_udp_flows_per_conn=2")
		// 已有 flow 仍可继续发送（上限只限制新 flow）。
		send(41, 2, "flow-41-again")
		pkt := mustRecvDatagram(t, fx.host, 2*time.Second, "existing flow 41 still allowed")
		_, chunk, err := protocol.DecodeDatagram(pkt)
		if err != nil || string(chunk) != "flow-41-again" {
			t.Fatalf("existing flow datagram unexpected: %q err=%v", chunk, err)
		}
	})

	t.Run("udp_routes_per_host", func(t *testing.T) {
		env := newRelayEnv(t, relayOptions{mutate: withLimits(func(l *protocol.Limits) {
			l.MaxUDPFlowsPerConn = 10
			l.MaxUDPRoutesPerHost = 1
		})})
		fx := setupRawRoom(t, env, "udp-route-limit-room")
		svc := newService(t, "udp", protocol.ProtocolUDP, 1001, 2001)
		fx.setService(t, svc)
		ma := env.dialRaw(t)
		ma.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "udp-member-A")
		mb := env.dialRaw(t)
		mb.join(fx.networkID, fx.inviteKey, newDeviceSeed(t), "udp-member-B")
		send := func(c *rawClient, flow uint32, msg uint32, chunk string) {
			pkt := mustEncodeDatagram(t, protocol.DatagramHeader{
				Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
				FlowID: flow, MsgID: msg, FragIndex: 0, FragCount: 1, ServiceID: svc.ServiceID, NetworkID: fx.networkID,
			}, []byte(chunk))
			mustSendDatagram(t, c, pkt)
		}
		send(ma, 51, 1, "route-51")
		pkt := mustRecvDatagram(t, fx.host, 2*time.Second, "first udp route")
		_, chunk, err := protocol.DecodeDatagram(pkt)
		if err != nil || string(chunk) != "route-51" {
			t.Fatalf("first route datagram unexpected: %q err=%v", chunk, err)
		}
		// 房主路由上限 1：A 的新 flow 与 B 的 flow 都无法建立新路由，全部静默丢弃。
		send(ma, 52, 1, "route-52")
		send(mb, 53, 1, "route-53")
		expectNoDatagram(t, fx.host, 350*time.Millisecond, "host after exceeding max_udp_routes_per_host=1")
		// 已有路由 51 仍可继续发送。
		send(ma, 51, 2, "route-51-again")
		pkt = mustRecvDatagram(t, fx.host, 2*time.Second, "existing route 51 still allowed")
		_, chunk, err = protocol.DecodeDatagram(pkt)
		if err != nil || string(chunk) != "route-51-again" {
			t.Fatalf("existing route datagram unexpected: %q err=%v", chunk, err)
		}
	})
}

// acceptHostStreamSoft 尝试在房主原始连接上接受一条流并读取 STREAM_HELLO；超时/无流时返回 false。
func acceptHostStreamSoft(ctx context.Context, host *rawClient) (*quic.Stream, bool) {
	st, err := host.conn.AcceptStream(ctx)
	if err != nil {
		return nil, false
	}
	// 读到 STREAM_HELLO 前导即视为服务端已向房主发起中继流。
	if _, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload); err != nil {
		return st, true
	}
	return st, true
}
