package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// ---- 多所有者 TCP 中继测试辅助 ----

// relayCounts 返回 (网络流总数, 连接流总数, 全局路由数)。
func (e *testEnv) relayCounts() (netStreams, connStreams, routes int) {
	e.srv.mu.Lock()
	defer e.srv.mu.Unlock()
	for _, n := range e.srv.networks {
		netStreams += len(n.streams)
	}
	for c := range e.srv.conns {
		connStreams += len(c.relayStreams)
	}
	routes = len(e.srv.routes)
	return
}

func (e *testEnv) waitNoRelays(t *testing.T) {
	t.Helper()
	eventually(t, 3*time.Second, func() bool {
		ns, cs, routes := e.relayCounts()
		return ns == 0 && cs == 0 && routes == 0
	})
}

// acceptRelayStream 在所有者测试客户端上接受服务端发起的中继流并校验 STREAM_HELLO 前导帧。
func (c *testClient) acceptRelayStream(timeout time.Duration) (*quic.Stream, protocol.StreamHello) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err != nil {
		c.t.Fatalf("owner AcceptStream: %v", err)
	}
	_ = st.SetReadDeadline(time.Now().Add(timeout))
	f, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if err != nil {
		c.t.Fatalf("owner read STREAM_HELLO: %v", err)
	}
	_ = st.SetReadDeadline(time.Time{})
	if f.Type != protocol.TypeStreamHello {
		c.t.Fatalf("owner stream preamble type = %s, want STREAM_HELLO", f.Type)
	}
	var h protocol.StreamHello
	if err := json.Unmarshal(f.Payload, &h); err != nil {
		c.t.Fatalf("owner decode STREAM_HELLO: %v", err)
	}
	return st, h
}

// expectNoServerStream 断言在给定时间内该连接没有收到任何新的服务端发起流。
func (c *testClient) expectNoServerStream(wait time.Duration) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err == nil {
		_ = st.Close()
		c.t.Fatalf("connection unexpectedly received a relay stream")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		c.t.Fatalf("AcceptStream unexpected error: %v", err)
	}
}

func streamHelloFrame(t *testing.T, h protocol.StreamHello) protocol.Frame {
	t.Helper()
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("marshal StreamHello: %v", err)
	}
	return protocol.Frame{Type: protocol.TypeStreamHello, Payload: b}
}

// openRelayStream 打开请求者侧中继流并写入合法的 STREAM_HELLO 前导帧。
func (c *testClient) openRelayStream(h protocol.StreamHello) *quic.Stream {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		c.t.Fatalf("requester OpenStreamSync: %v", err)
	}
	if err := protocol.WriteFrame(st, streamHelloFrame(c.t, h)); err != nil {
		c.t.Fatalf("requester write STREAM_HELLO: %v", err)
	}
	return st
}

// openRawStream 打开请求者侧中继流但不写前导帧（由调用方写入原始内容）。
func (c *testClient) openRawStream() *quic.Stream {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		c.t.Fatalf("requester OpenStreamSync: %v", err)
	}
	return st
}

// readExpectReset 持续读取流直到收到指定中继错误码的 RESET_STREAM/STOP_SENDING。
func readExpectReset(t *testing.T, st *quic.Stream, want protocol.RelayErrorCode) {
	t.Helper()
	_ = st.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 256)
	for {
		n, err := st.Read(buf)
		if err != nil {
			var se *quic.StreamError
			if !errors.As(err, &se) {
				t.Fatalf("want stream error 0x%X (%s), got %v", uint64(want), protocol.RelayErrorText(want), err)
			}
			if se.ErrorCode != quic.StreamErrorCode(want) {
				t.Fatalf("stream reset code = 0x%X (%s), want 0x%X (%s)", uint64(se.ErrorCode), protocol.RelayErrorText(protocol.RelayErrorCode(se.ErrorCode)), uint64(want), protocol.RelayErrorText(want))
			}
			return
		}
		_ = n // 对端可能在前导/重置前已发送数据：继续读到错误。
	}
}

// relayFixture 是多所有者中继测试场景：房主 + 管理员 + 玩家 + 访客 + 被降级访客（保留隧道）。
type relayFixture struct {
	env   *testEnv
	fx    *networkFixture
	host  *testClient
	admin *testClient
	play  *testClient
	guest *testClient
	dg    *testClient

	adminIdent  *memberIdentity
	playerIdent *memberIdentity
	guestIdent  *memberIdentity
	dgIdent     *memberIdentity

	adminID  protocol.MemberID
	playerID protocol.MemberID
	guestID  protocol.MemberID
	dgID     protocol.MemberID

	hostTCP       protocol.ServiceID // 房主所有
	adminTCP      protocol.ServiceID // 管理员所有
	adminUDP      protocol.ServiceID // 管理员所有（UDP）
	playerTCP     protocol.ServiceID // 玩家所有
	playerUDP     protocol.ServiceID // 玩家所有（UDP）
	dgLockedTCP   protocol.ServiceID // 管理员锁定后所有者降为访客：guest_retained + admin 锁
	dgRetainedUDP protocol.ServiceID // 所有者降为访客的 UDP 保留隧道
}

func setupRelayFixture(t *testing.T, env *testEnv) *relayFixture {
	t.Helper()
	fx := setupNetwork(t, env, "relay-net")
	rf := &relayFixture{env: env, fx: fx, host: fx.host}
	rf.admin, rf.adminIdent, rf.adminID = fx.addMember(t, "relay-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	rf.play, rf.playerIdent, rf.playerID = fx.addMember(t, "relay-player", "PlayerPC", "玩家", protocol.RolePlayer)
	rf.guest, rf.guestIdent, rf.guestID = fx.addMember(t, "relay-guest", "GuestPC", "访客", protocol.RoleGuest)
	rf.dg, rf.dgIdent, rf.dgID = fx.addMember(t, "relay-demoted", "DemotedPC", "降级者", protocol.RolePlayer)
	netID := fx.networkID
	rf.hostTCP = newServiceID(t)
	rf.adminTCP = newServiceID(t)
	rf.adminUDP = newServiceID(t)
	rf.playerTCP = newServiceID(t)
	rf.playerUDP = newServiceID(t)
	rf.dgLockedTCP = newServiceID(t)
	rf.dgRetainedUDP = newServiceID(t)
	tunnelCreate(t, rf.host, netID, rf.hostTCP, "host-tcp", "tcp", 25565, 30001)
	tunnelCreate(t, rf.admin, netID, rf.adminTCP, "admin-tcp", "tcp", 25566, 30002)
	tunnelCreate(t, rf.admin, netID, rf.adminUDP, "admin-udp", "udp", 25567, 30005)
	tunnelCreate(t, rf.play, netID, rf.playerTCP, "player-tcp", "tcp", 25568, 30003)
	tunnelCreate(t, rf.play, netID, rf.playerUDP, "player-udp", "udp", 25569, 30004)
	tunnelCreate(t, rf.dg, netID, rf.dgLockedTCP, "demoted-tcp", "tcp", 25570, 30006)
	tunnelCreate(t, rf.dg, netID, rf.dgRetainedUDP, "demoted-udp", "udp", 25571, 30007)
	// 管理员锁定 dg 的 TCP 隧道（admin 级）；随后房主把 dg 降为访客 → 历史锁保留、guest_retained=true。
	tunnelLock(t, rf.admin, netID, rf.dgLockedTCP)
	setRole(t, rf.host, netID, rf.dgID, protocol.RoleGuest)
	return rf
}

func (rf *relayFixture) hello(sid protocol.ServiceID) protocol.StreamHello {
	return protocol.StreamHello{NetworkID: rf.fx.networkID, ServiceID: sid, Protocol: protocol.ProtocolTCP}
}

// ownerEchoOnce 在所有者侧接受一条中继流：校验前导、读到 FIN、把数据回显并关闭写方向。
func ownerEchoOnce(t *testing.T, owner *testClient, expect protocol.StreamHello) []byte {
	t.Helper()
	st, hello := owner.acceptRelayStream(3 * time.Second)
	if hello != expect {
		t.Fatalf("owner STREAM_HELLO = %+v, want %+v", hello, expect)
	}
	_ = st.SetReadDeadline(time.Now().Add(5 * time.Second))
	data, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("owner read relay data: %v", err)
	}
	if _, err := st.Write(data); err != nil {
		t.Fatalf("owner echo write: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("owner echo close: %v", err)
	}
	return data
}

// requesterEcho 完成一次请求者→所有者→请求者的往返：写前导+负载并半关闭、读回显直到 EOF。
func requesterEcho(t *testing.T, requester, owner *testClient, h protocol.StreamHello, payload []byte) []byte {
	t.Helper()
	st := requester.openRelayStream(h)
	if _, err := st.Write(payload); err != nil {
		t.Fatalf("requester write payload: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("requester half-close: %v", err)
	}
	got := ownerEchoOnce(t, owner, h)
	if !bytes.Equal(got, payload) {
		t.Fatalf("owner received %q, want %q", got, payload)
	}
	_ = st.SetReadDeadline(time.Now().Add(3 * time.Second))
	echo, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("requester read echo: %v", err)
	}
	if !bytes.Equal(echo, payload) {
		t.Fatalf("echo = %q, want %q", echo, payload)
	}
	return echo
}

// startActiveStream 建立一条活动 TCP 中继流：请求者写一个字节，所有者已接受并读到该字节。
func startActiveStream(t *testing.T, requester, owner *testClient, h protocol.StreamHello) (rs, os *quic.Stream) {
	t.Helper()
	rs = requester.openRelayStream(h)
	if _, err := rs.Write([]byte("Z")); err != nil {
		t.Fatalf("requester write: %v", err)
	}
	os, hello := owner.acceptRelayStream(3 * time.Second)
	if hello != h {
		t.Fatalf("owner STREAM_HELLO = %+v, want %+v", hello, h)
	}
	_ = os.SetReadDeadline(time.Now().Add(3 * time.Second))
	var buf [1]byte
	if _, err := io.ReadFull(os, buf[:]); err != nil || buf[0] != 'Z' {
		t.Fatalf("owner read active stream: %q err=%v", buf, err)
	}
	_ = os.SetReadDeadline(time.Time{})
	return rs, os
}

// cancelBoth 取消一条流的两端（测试清理用）。
func cancelBoth(st *quic.Stream) {
	if st != nil {
		st.CancelWrite(0)
		st.CancelRead(0)
	}
}

func TestTCPRelayMultiOwnerEndToEnd(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelayFixture(t, env)

	// 玩家(成员) → 管理员隧道。
	requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("player-to-admin"))
	// 玩家(成员) → 房主隧道。
	requesterEcho(t, rf.play, rf.host, rf.hello(rf.hostTCP), []byte("player-to-host"))
	// 房主 → 玩家隧道（房主作为请求者）。
	requesterEcho(t, rf.host, rf.play, rf.hello(rf.playerTCP), []byte("host-to-player"))
	// 访客 → 玩家隧道（访客可作为请求者访问任意非自有在线隧道）。
	requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("guest-to-player"))
	// 管理员 → 房主隧道。
	requesterEcho(t, rf.admin, rf.host, rf.hello(rf.hostTCP), []byte("admin-to-host"))
	// 访客 → 房主隧道。
	requesterEcho(t, rf.guest, rf.host, rf.hello(rf.hostTCP), []byte("guest-to-host"))

	// 并发：同一连接既作请求者又作所有者；多条流互不串流。
	const nAdmin = 3
	type job struct {
		requester *testClient
		payload   []byte
		st        *quic.Stream
	}
	var adminJobs []job
	var hostJobs []job
	mk := func(rq *testClient, payload string, ownerIsHost bool) {
		st := rq.openRelayStream(rf.hello(map[bool]protocol.ServiceID{true: rf.hostTCP, false: rf.adminTCP}[ownerIsHost]))
		if _, err := st.Write([]byte(payload)); err != nil {
			t.Fatalf("concurrent requester write: %v", err)
		}
		if err := st.Close(); err != nil { // 半关闭：所有者读到 FIN 后回显
			t.Fatalf("concurrent requester close: %v", err)
		}
		j := job{requester: rq, payload: []byte(payload), st: st}
		if ownerIsHost {
			hostJobs = append(hostJobs, j)
		} else {
			adminJobs = append(adminJobs, j)
		}
	}
	mk(rf.play, "c-player-admin", false)
	mk(rf.guest, "c-guest-admin", false)
	mk(rf.host, "c-host-admin", false)
	mk(rf.play, "c-player-host", true)
	mk(rf.guest, "c-guest-host", true)
	if len(adminJobs)+len(hostJobs) != 5 {
		t.Fatalf("unexpected job count")
	}
	// 管理员连接作为所有者接受 3 条入站流（来源各异），逐条回显；房主连接接受 2 条。
	for i := 0; i < nAdmin; i++ {
		_ = ownerEchoOnce(t, rf.admin, rf.hello(rf.adminTCP))
	}
	for i := 0; i < len(hostJobs); i++ {
		_ = ownerEchoOnce(t, rf.host, rf.hello(rf.hostTCP))
	}
	// 每个请求者流只收到自己的回显（不串流）。
	for _, j := range append(append([]job{}, adminJobs...), hostJobs...) {
		_ = j.st.SetReadDeadline(time.Now().Add(4 * time.Second))
		echo, err := io.ReadAll(j.st)
		if err != nil {
			t.Fatalf("concurrent requester read echo %q: %v", j.payload, err)
		}
		if !bytes.Equal(echo, j.payload) {
			t.Fatalf("stream echo mismatch: got %q want %q", echo, j.payload)
		}
	}
	env.waitNoRelays(t)
}

func TestTCPRelayRejectionsAndPriority(t *testing.T) {
	t.Run("unauthenticated_forbidden", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		// 未认证连接（已 HELLO、未认证）打开额外流 → Forbidden（服务端不读取前导即重置）。
		u := env.dial(t)
		u.hello()
		us := u.openRawStream()
		_ = protocol.WriteFrame(us, streamHelloFrame(t, rf.hello(rf.adminTCP)))
		readExpectReset(t, us, protocol.RelayErrForbidden)
		// 已 HELLO 但未认证 → 同样 Forbidden（即使写了合法前导）。
		u2 := env.dial(t)
		u2.hello()
		us2 := u2.openRawStream()
		_ = protocol.WriteFrame(us2, streamHelloFrame(t, rf.hello(rf.adminTCP)))
		readExpectReset(t, us2, protocol.RelayErrForbidden)
		rf.admin.expectNoServerStream(150 * time.Millisecond)
		env.waitNoRelays(t)
	})

	t.Run("preamble_errors", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		netID := rf.fx.networkID

		// a) 前导帧类型不是 STREAM_HELLO → ProtocolError。
		st := rf.play.openRawStream()
		f, _ := protocol.RequestFrame(protocol.TypePing, &protocol.PingRequest{RequestHeader: protocol.RequestHeader{ID: 1}})
		if err := protocol.WriteFrame(st, f); err != nil {
			t.Fatalf("write wrong frame: %v", err)
		}
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		// b) JSON 非法 → ProtocolError。
		st = rf.play.openRawStream()
		_ = protocol.WriteFrame(st, protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte("{broken")})
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		// c) JSON 字段类型错误 → ProtocolError。
		st = rf.play.openRawStream()
		_ = protocol.WriteFrame(st, protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte(`{"network_id":123,"service_id":"0000000000000000","protocol":"tcp"}`)})
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		// d) protocol 字段不是 tcp（绑定网络正确）→ ProtocolError。
		st = rf.play.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: rf.adminTCP, Protocol: protocol.ProtocolUDP})
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		st = rf.play.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: rf.adminTCP, Protocol: ""})
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		// e) 前导帧载荷超限（>1024 字节）→ ProtocolError。
		st = rf.play.openRawStream()
		raw := make([]byte, 8)
		raw[0] = byte(protocol.TypeStreamHello)
		binary.BigEndian.PutUint32(raw[4:8], protocol.MaxStreamPreamblePayload+1)
		_ = raw
		if _, err := st.Write(raw); err != nil {
			// 服务端可能已重置；仍以读取结果为准。
		}
		readExpectReset(t, st, protocol.RelayErrProtocolError)

		rf.admin.expectNoServerStream(200 * time.Millisecond)
		rf.host.expectNoServerStream(100 * time.Millisecond)
		env.waitNoRelays(t)
		// 非法流不消耗额度也不破坏连接：随后合法请求正常。
		requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("ok-after-errors"))
		env.waitNoRelays(t)
	})

	t.Run("binding_and_mapping", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		netID := rf.fx.networkID

		// 成员请求未绑定网络（其它 network_id）→ Forbidden。
		st := rf.play.openRelayStream(protocol.StreamHello{NetworkID: newNetworkID(t), ServiceID: rf.adminTCP, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrForbidden)
		// 房主请求未在本连接 OPEN 的其它网络 → Forbidden（不是 ServiceNotFound）。
		st = rf.host.openRelayStream(protocol.StreamHello{NetworkID: newNetworkID(t), ServiceID: rf.adminTCP, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrForbidden)
		// 未知服务 → ServiceNotFound。
		st = rf.play.openRelayStream(rf.hello(newServiceID(t)))
		readExpectReset(t, st, protocol.RelayErrServiceNotFound)
		// 用 TCP 流请求 UDP 隧道 → ServiceNotFound。
		st = rf.play.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: rf.playerUDP, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrServiceNotFound)
		// 请求者就是隧道所有者 → Forbidden（成员、房主、管理员各自的自有隧道）。
		st = rf.play.openRelayStream(rf.hello(rf.playerTCP))
		readExpectReset(t, st, protocol.RelayErrForbidden)
		st = rf.host.openRelayStream(rf.hello(rf.hostTCP))
		readExpectReset(t, st, protocol.RelayErrForbidden)
		st = rf.admin.openRelayStream(rf.hello(rf.adminTCP))
		readExpectReset(t, st, protocol.RelayErrForbidden)
		// 访客请求自己拥有的保留隧道 → Forbidden（优先于 GuestRetained；自请求优先于状态检查）。
		st = rf.dg.openRelayStream(rf.hello(rf.dgLockedTCP))
		readExpectReset(t, st, protocol.RelayErrForbidden)

		rf.admin.expectNoServerStream(150 * time.Millisecond)
		rf.host.expectNoServerStream(100 * time.Millisecond)
		rf.play.expectNoServerStream(100 * time.Millisecond)
		env.waitNoRelays(t)
	})

	t.Run("state_priority", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		netID := rf.fx.networkID

		// 5) guest_retained 优先于锁：dgLockedTCP 同时有 admin 锁且所有者已降为访客 → GuestRetained。
		st := rf.guest.openRelayStream(rf.hello(rf.dgLockedTCP))
		readExpectReset(t, st, protocol.RelayErrGuestRetained)
		st = rf.play.openRelayStream(rf.hello(rf.dgLockedTCP))
		readExpectReset(t, st, protocol.RelayErrGuestRetained)

		// 6) 管理员锁定玩家隧道 → TunnelLocked。
		tunnelLock(t, rf.admin, netID, rf.playerTCP)
		st = rf.guest.openRelayStream(rf.hello(rf.playerTCP))
		readExpectReset(t, st, protocol.RelayErrTunnelLocked)
		rf.play.expectNoServerStream(100 * time.Millisecond)

		// 8) 所有者停用（管理员停用自己的 adminTCP）→ TunnelDisabled。
		tunnelSetEnabled(t, rf.admin, netID, rf.adminTCP, false)
		st = rf.guest.openRelayStream(rf.hello(rf.adminTCP))
		readExpectReset(t, st, protocol.RelayErrTunnelDisabled)

		// 7) 玩家配额禁用：新管理员创建 3 条 TCP 隧道后降为玩家 → 最旧一条 quota_disabled → QuotaDisabled；
		//    最新 2 条仍可被请求（多所有者）。
		qC, _, qID := rf.fx.addMember(t, "relay-quota-admin", "QuotaAdminPC", "配额管理员", protocol.RoleAdmin)
		q1, q2, q3 := newServiceID(t), newServiceID(t), newServiceID(t)
		env.clock.Advance(time.Second)
		tunnelCreate(t, qC, netID, q1, "q-old", "tcp", 26001, 31001)
		env.clock.Advance(time.Second)
		tunnelCreate(t, qC, netID, q2, "q-mid", "tcp", 26002, 31002)
		env.clock.Advance(time.Second)
		tunnelCreate(t, qC, netID, q3, "q-new", "tcp", 26003, 31003)
		qSt := setRole(t, rf.host, netID, qID, protocol.RolePlayer)
		if tun := mustTunnel(t, qSt, q1); !tun.QuotaDisabled {
			t.Fatalf("q1 should be quota-disabled: %+v", *tun)
		}
		st = rf.guest.openRelayStream(rf.hello(q1))
		readExpectReset(t, st, protocol.RelayErrQuotaDisabled)
		qC.expectNoServerStream(100 * time.Millisecond)
		requesterEcho(t, rf.guest, qC, rf.hello(q2), []byte("exempt-q2"))

		// 9) 所有者离线：成员所有者断开 → OwnerOffline（使用未被锁/配额的 q3 由 qC 拥有）。
		//    qC 仍在线；先验证关闭 qC 后 q3 → OwnerOffline。
		_ = qC.conn.CloseWithError(0, "quota owner offline")
		waitMemberOffline(t, rf.host, qID)
		st = rf.guest.openRelayStream(rf.hello(q3))
		readExpectReset(t, st, protocol.RelayErrOwnerOffline)

		// 所有者离线不删除隧道：快照中仍存在且 enabled=true、online=false。
		snap := callOK[protocol.NetworkData](t, rf.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
		if tun := mustTunnel(t, snap, q3); !tun.Enabled || tun.Online || tun.QuotaDisabled {
			t.Fatalf("offline owner's exempt tunnel state unexpected: %+v", *tun)
		}
		env.waitNoRelays(t)
	})

}

func TestTCPRelayHostOfflineKeepsMemberTunnelsRoutable(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelayFixture(t, env)
	netID := rf.fx.networkID
	// 先清空玩家积压事件。
	_ = rf.play.waitNetworkEventAtLeast(1, 2*time.Second)
	_ = rf.host.conn.CloseWithError(0, "host offline")
	// 玩家等待 host.online=false 的快照。
	deadline := time.Now().Add(3 * time.Second)
	for {
		ev := rf.play.waitNetworkEventAtLeast(1, 2*time.Second)
		if !ev.Host.Online {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("member did not observe host offline")
		}
	}
	// 房主隧道 → OwnerOffline。
	st := rf.play.openRelayStream(rf.hello(rf.hostTCP))
	readExpectReset(t, st, protocol.RelayErrOwnerOffline)
	// 成员隧道（玩家所有、管理员所有）在房主离线期间仍可被访客请求并完成回显。
	requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("member-tunnel-while-host-offline"))
	requesterEcho(t, rf.guest, rf.admin, rf.hello(rf.adminTCP), []byte("admin-tunnel-while-host-offline"))
	// 玩家作为请求者访问管理员隧道也可用。
	requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("player-requester-while-host-offline"))
	// 新访客仍可凭有效邀请码加入为访客（网络持久存在）。
	lateC := env.dial(t)
	lateID := newMemberIdentity(t, "LateGuestPC", "relay-late-guest")
	lateData := lateC.join(netID, lateID, rf.fx.hostKey)
	if lateData.Role != protocol.RoleGuest || lateData.Network.Host.Online {
		t.Fatalf("late join during host offline unexpected: %+v", lateData)
	}
	// 新房主连接 NETWORK_OPEN 恢复：房主隧道自动在线；新连接接受中继。
	host2 := newHostClient(t, env)
	openNetwork(t, host2, netID, "HostPC", "房主", "")
	requesterEcho(t, rf.guest, host2, rf.hello(rf.hostTCP), []byte("host-back-online"))
	env.waitNoRelays(t)
}

func TestTCPRelayOwnerOfflineAndResume(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelayFixture(t, env)
	// 玩家所有者断开：访客请求 playerTCP → OwnerOffline。
	_ = rf.play.conn.CloseWithError(0, "player offline")
	waitMemberOffline(t, rf.host, rf.playerID)
	st := rf.guest.openRelayStream(rf.hello(rf.playerTCP))
	readExpectReset(t, st, protocol.RelayErrOwnerOffline)
	// 其它成员的在线隧道不受影响。
	requesterEcho(t, rf.guest, rf.admin, rf.hello(rf.adminTCP), []byte("admin-unaffected"))
	// 所有者离线不删除隧道（enabled 保留、online=false）。
	if tun := mustTunnel(t, callOK[protocol.NetworkData](t, rf.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: rf.fx.networkID}).Network, rf.playerTCP); !tun.Enabled || tun.Online {
		t.Fatalf("owner-offline tunnel state unexpected: %+v", *tun)
	}
	// 玩家新连接 MEMBER_RESUME：隧道自动恢复在线，可再次作为所有者接受中继。
	env.clock.Advance(2 * time.Second)
	play2 := env.dial(t)
	resumed := play2.resume(rf.fx.networkID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
	if resumed.Role != protocol.RolePlayer {
		t.Fatalf("resumed owner role = %v", resumed.Role)
	}
	if tun := mustTunnel(t, resumed.Network, rf.playerTCP); !tun.Online || !tun.Enabled {
		t.Fatalf("member tunnel did not recover online after resume: %+v", *tun)
	}
	requesterEcho(t, rf.guest, play2, rf.hello(rf.playerTCP), []byte("after-owner-resume"))
	env.waitNoRelays(t)
}

func TestTCPRelayHostTakeoverAndLimits(t *testing.T) {
	t.Run("host_takeover_reclaims_network_relays", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		// 两条活动流：访客→玩家隧道（成员所有）与访客→房主隧道。
		rsMember, osMember := startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
		rsHost, _ := startActiveStream(t, rf.guest, rf.host, rf.hello(rf.hostTCP))
		// 另一房主连接 B 接管网络：该网络全部活动流/路由立即回收，请求者流以 OwnerOffline 重置。
		hostB := newHostClient(t, env)
		openNetwork(t, hostB, rf.fx.networkID, "HostB", "B", "")
		readExpectReset(t, rsMember, protocol.RelayErrOwnerOffline)
		readExpectReset(t, osMember, protocol.RelayErrOwnerOffline)
		readExpectReset(t, rsHost, protocol.RelayErrOwnerOffline)
		// 旧房主是连接（唯一网络被接管）→ 收到 GOING_AWAY 并被替换关闭；osHost 属于旧房主连接：连接已关闭，读取会得到连接错误或流重置。
		rf.host.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		env.waitNoRelays(t)
		// 接管后：成员隧道仍由成员连接所有，可继续被请求；房主隧道由新连接 B 所有，可接受中继。
		env.clock.Advance(time.Second)
		requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("member-after-host-takeover"))
		requesterEcho(t, rf.guest, hostB, rf.hello(rf.hostTCP), []byte("hostB-accepts"))
		env.waitNoRelays(t)
	})

	t.Run("requester_and_owner_stream_limits", func(t *testing.T) {
		// 请求者并发流上限 2；所有者入站流上限 1（跨其全部自有隧道）。
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxRelayStreamsPerConn = 2
			cfg.Limits.MaxRelayStreamsPerOwner = 1
		})
		rf := setupRelayFixture(t, env)
		// 房主连接作为所有者：玩家请求 hostTCP 第 1 条成功（占用房主 1 条入站流）。
		s1 := rf.play.openRelayStream(rf.hello(rf.hostTCP))
		if _, err := s1.Write([]byte("a")); err != nil {
			t.Fatal(err)
		}
		h1, _ := rf.host.acceptRelayStream(3 * time.Second)
		_ = h1.SetReadDeadline(time.Now().Add(3 * time.Second))
		var one [1]byte
		if _, err := io.ReadFull(h1, one[:]); err != nil || one[0] != 'a' {
			t.Fatalf("h1 read %q err=%v", one, err)
		}
		// 访客请求同一房主隧道 → 房主入站流上限 1 → TooManyStreams（不向房主开新流）。
		sGuest := rf.guest.openRelayStream(rf.hello(rf.hostTCP))
		readExpectReset(t, sGuest, protocol.RelayErrTooManyStreams)
		rf.host.expectNoServerStream(150 * time.Millisecond)

		// 请求者并发上限 2（玩家已有 1 条活动流）：再开 1 条到管理员隧道成功（管理员入站上限 1 未满）。
		s2 := rf.play.openRelayStream(rf.hello(rf.adminTCP))
		if _, err := s2.Write([]byte("b")); err != nil {
			t.Fatal(err)
		}
		a1, _ := rf.admin.acceptRelayStream(3 * time.Second)
		_ = a1.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(a1, one[:]); err != nil || one[0] != 'b' {
			t.Fatalf("a1 read %q err=%v", one, err)
		}
		// 用 UDP 隧道 ID 打开 TCP 流：顺序上 service 查找/协议检查先于并发检查 → ServiceNotFound。
		s3 := rf.play.openRelayStream(rf.hello(rf.playerUDP))
		readExpectReset(t, s3, protocol.RelayErrServiceNotFound)
		// 玩家已有 2 条活动请求流：再开 TCP 流 → TooManyStreams。
		s4 := rf.play.openRelayStream(rf.hello(rf.adminTCP))
		readExpectReset(t, s4, protocol.RelayErrTooManyStreams)
		rf.admin.expectNoServerStream(150 * time.Millisecond)

		// 结束玩家两条流（两端取消）后计数释放，可再开新流。
		cancelBoth(s1)
		cancelBoth(h1)
		cancelBoth(s2)
		cancelBoth(a1)
		eventually(t, 3*time.Second, func() bool {
			_, cs, _ := env.relayCounts()
			return cs == 0
		})
		requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("after-cancel"))
		env.waitNoRelays(t)
	})

	t.Run("relay_open_rate_limit", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.RateLimits.RelayOpensPerSecondPerConn = 1 })
		rf := setupRelayFixture(t, env)
		// 第 1 条消耗唯一令牌并正常完成。
		requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("a"))
		// 令牌桶容量 1、速率 1/s：紧接着第二条被限速。
		s2 := rf.play.openRelayStream(rf.hello(rf.adminTCP))
		readExpectReset(t, s2, protocol.RelayErrRateLimited)
		rf.admin.expectNoServerStream(150 * time.Millisecond)
		// 其它连接的额度独立（访客不受玩家限速影响）。
		requesterEcho(t, rf.guest, rf.admin, rf.hello(rf.adminTCP), []byte("b"))
		// 等待补充后可再开流。
		time.Sleep(1100 * time.Millisecond)
		requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("c"))
		env.waitNoRelays(t)
	})

	t.Run("host_owner_stream_limit_cross_networks", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxRelayStreamsPerOwner = 1 })
		rf := setupRelayFixture(t, env)
		// 房主连接再开一个网络并声明 TCP 隧道；第二网络成员加入。
		net2 := newNetworkID(t)
		createNetwork(t, rf.host, net2, "relay-net-2", "HostPC", "房主")
		key2 := newInviteKey(t)
		inviteCreate(t, rf.host, net2, key2, 86400)
		svc2 := newServiceID(t)
		tunnelCreate(t, rf.host, net2, svc2, "svc2", "tcp", 26500, 32000)
		m2 := env.dial(t)
		m2.join(net2, newMemberIdentity(t, "M2PC", "relay-m2"), key2)
		// 网络 1 中玩家请求房主隧道：占用房主连接入站流 1（跨网络合计）。
		s1 := rf.play.openRelayStream(rf.hello(rf.hostTCP))
		if _, err := s1.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		h1, _ := rf.host.acceptRelayStream(3 * time.Second)
		// 网络 2 成员请求网络 2 房主隧道 → 房主入站流总数已达 1 → TooManyStreams。
		s2 := m2.openRelayStream(protocol.StreamHello{NetworkID: net2, ServiceID: svc2, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, s2, protocol.RelayErrTooManyStreams)
		rf.host.expectNoServerStream(150 * time.Millisecond)
		cancelBoth(s1)
		cancelBoth(h1)
		env.waitNoRelays(t)
	})
}

func TestTCPRelayReclamationOnTunnelStateChanges(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelayFixture(t, env)
	netID := rf.fx.networkID

	// a) 所有者停用 → 请求者/所有者侧流均以 TunnelDisabled 重置。
	rs, os := startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
	tunnelSetEnabled(t, rf.play, netID, rf.playerTCP, false)
	readExpectReset(t, rs, protocol.RelayErrTunnelDisabled)
	readExpectReset(t, os, protocol.RelayErrTunnelDisabled)
	env.waitNoRelays(t)

	// b) 参数变更 → ServiceNotFound（两侧）；新参数生效后新流正常。
	tunnelSetEnabled(t, rf.play, netID, rf.playerTCP, true)
	rs, os = startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
	env.clock.Advance(time.Second)
	callOK[protocol.NetworkData](t, rf.play, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: rf.playerTCP, Name: "player-tcp-v2", Protocol: "tcp", LocalPort: 25568, ExternalPort: 30033})
	readExpectReset(t, rs, protocol.RelayErrServiceNotFound)
	readExpectReset(t, os, protocol.RelayErrServiceNotFound)
	env.waitNoRelays(t)
	requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("after-param-update"))

	// c) 锁定 → TunnelLocked（两侧）；解锁后新流可用（旧流不复活）。
	rs, os = startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
	env.clock.Advance(time.Second)
	tunnelLock(t, rf.admin, netID, rf.playerTCP)
	readExpectReset(t, rs, protocol.RelayErrTunnelLocked)
	readExpectReset(t, os, protocol.RelayErrTunnelLocked)
	env.waitNoRelays(t)
	env.clock.Advance(time.Second)
	tunnelUnlock(t, rf.admin, netID, rf.playerTCP)
	requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("after-unlock"))

	// d) 降级配额：管理员（3 条 TCP 隧道）→ 玩家；q1 上的活动流以 QuotaDisabled 重置，q2 上的活动流存活。
	qC, _, qID := rf.fx.addMember(t, "relay-reclaim-quota", "RQAdminPC", "回收配额管理员", protocol.RoleAdmin)
	q1, q2, q3 := newServiceID(t), newServiceID(t), newServiceID(t)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q1, "rq-old", "tcp", 26101, 31101)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q2, "rq-mid", "tcp", 26102, 31102)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q3, "rq-new", "tcp", 26103, 31103)
	rsQ1, osQ1 := startActiveStream(t, rf.guest, qC, rf.hello(q1))
	rsQ2, osQ2 := startActiveStream(t, rf.guest, qC, rf.hello(q2))
	env.clock.Advance(time.Second)
	demoteSt := setRole(t, rf.host, netID, qID, protocol.RolePlayer)
	if tun := mustTunnel(t, demoteSt, q1); !tun.QuotaDisabled || tun.Online {
		t.Fatalf("q1 should be quota-disabled: %+v", *tun)
	}
	readExpectReset(t, rsQ1, protocol.RelayErrQuotaDisabled)
	readExpectReset(t, osQ1, protocol.RelayErrQuotaDisabled)
	// q2 上的既有流继续工作（未被回收）：请求者写入 → 所有者读到 → 所有者回显 → 请求者读到。
	if _, err := rsQ2.Write([]byte("still-alive")); err != nil {
		t.Fatalf("exempt stream write after demotion: %v", err)
	}
	_ = osQ2.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, len("still-alive"))
	if _, err := io.ReadFull(osQ2, buf); err != nil || string(buf) != "still-alive" {
		t.Fatalf("exempt stream owner read after demotion: %q err=%v", buf, err)
	}
	if _, err := osQ2.Write(buf); err != nil {
		t.Fatalf("exempt stream owner echo: %v", err)
	}
	if err := osQ2.Close(); err != nil {
		t.Fatalf("exempt stream owner close: %v", err)
	}
	_ = rsQ2.SetReadDeadline(time.Now().Add(3 * time.Second))
	echo, err := io.ReadAll(rsQ2)
	if err != nil || string(echo) != "still-alive" {
		t.Fatalf("exempt stream requester echo = %q err=%v", echo, err)
	}
	_ = rsQ2.Close() // 请求者半关闭，使该活流正常结束并释放计数
	env.waitNoRelays(t)

	// e) 降级访客：playerTCP 上的活动流以 GuestRetained 重置；管理员隧道上的活动流不受影响。
	rs1, os1 := startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
	rs2, os2 := startActiveStream(t, rf.guest, rf.admin, rf.hello(rf.adminTCP))
	env.clock.Advance(time.Second)
	setRole(t, rf.host, netID, rf.playerID, protocol.RoleGuest)
	readExpectReset(t, rs1, protocol.RelayErrGuestRetained)
	readExpectReset(t, os1, protocol.RelayErrGuestRetained)
	// 其它所有者的流不受影响。
	if _, err := rs2.Write([]byte("admin-still")); err != nil {
		t.Fatalf("admin stream write after other member demoted: %v", err)
	}
	_ = os2.SetReadDeadline(time.Now().Add(3 * time.Second))
	b2 := make([]byte, len("admin-still"))
	if _, err := io.ReadFull(os2, b2); err != nil || string(b2) != "admin-still" {
		t.Fatalf("admin stream read after other member demoted: %q err=%v", b2, err)
	}
	// 降为访客后：原玩家自己的 playerTCP 强制 enabled=false、guest_retained=true；提升回玩家后保持 enabled=false（直到显式启用）。
	guestSnap := callOK[protocol.NetworkData](t, rf.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	if tun := mustTunnel(t, guestSnap, rf.playerTCP); !tun.GuestRetained || tun.Enabled || tun.Online {
		t.Fatalf("player tunnel after demote to guest unexpected: %+v", *tun)
	}
	// 访客保留期间不能请求自有/他人的该隧道 → GuestRetained。
	stGR := rf.guest.openRelayStream(rf.hello(rf.playerTCP))
	readExpectReset(t, stGR, protocol.RelayErrGuestRetained)
	rs2.CancelRead(0)
	rs2.CancelWrite(0)
	os2.CancelRead(0)
	os2.CancelWrite(0)
	env.waitNoRelays(t)
	env.clock.Advance(time.Second)
	promSt := setRole(t, rf.host, netID, rf.playerID, protocol.RolePlayer)
	if tun := mustTunnel(t, promSt, rf.playerTCP); tun.GuestRetained || tun.Enabled || tun.Online {
		t.Fatalf("promoted guest→player tunnel should stay disabled until explicitly enabled: %+v", *tun)
	}
	tunnelSetEnabled(t, rf.play, netID, rf.playerTCP, true)
	requesterEcho(t, rf.guest, rf.play, rf.hello(rf.playerTCP), []byte("back-after-guest"))

	// f) 删除隧道（所有者删除）→ 两侧 ServiceNotFound。
	rs, os = startActiveStream(t, rf.guest, rf.admin, rf.hello(rf.adminTCP))
	env.clock.Advance(time.Second)
	tunnelDelete(t, rf.admin, netID, rf.adminTCP)
	readExpectReset(t, rs, protocol.RelayErrServiceNotFound)
	readExpectReset(t, os, protocol.RelayErrServiceNotFound)
	env.waitNoRelays(t)
}

func TestTCPRelayReclamationOnMembershipAndNetwork(t *testing.T) {
	t.Run("kick_owner_and_requester", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		netID := rf.fx.networkID
		// 新玩家 p2 拥有自己的隧道；访客请求它 → 活动流。
		p2C, _, p2ID := rf.fx.addMember(t, "relay-kick-owner", "P2PC", "将被踢的所有者", protocol.RolePlayer)
		p2Svc := newServiceID(t)
		tunnelCreate(t, p2C, netID, p2Svc, "p2-svc", "tcp", 26501, 31501)
		rsOwn, osOwn := startActiveStream(t, rf.guest, p2C, rf.hello(p2Svc))
		// 访客作为请求者访问管理员隧道；房主踢掉访客（请求者）。
		rsReq, osReq := startActiveStream(t, rf.guest, rf.admin, rf.hello(rf.adminTCP))
		// 房主踢 p2（所有者）：其隧道删除，活动流两侧重置 ServiceNotFound；p2 连接被踢关闭。
		callOK[protocol.NetworkData](t, rf.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: p2ID})
		readExpectReset(t, rsOwn, protocol.RelayErrServiceNotFound)
		_ = osOwn // 所有者连接被踢关闭：其本地流随连接关闭，不断言流重置码。
		p2C.waitClosed(protocol.ConnErrKicked, 3*time.Second)
		// 管理员踢访客（请求者）：其活动请求流两侧以 ServiceNotFound 回收；其连接被踢关闭；管理员侧流被重置。
		callOK[protocol.NetworkData](t, rf.admin, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: rf.guestID})
		_ = rsReq // 请求者连接被踢关闭：其本地流随连接关闭。
		readExpectReset(t, osReq, protocol.RelayErrServiceNotFound)
		rf.guest.waitClosed(protocol.ConnErrKicked, 3*time.Second)
		// 其它成员的隧道/流不受影响：玩家作为请求者访问管理员隧道正常。
		env.waitNoRelays(t)
		requesterEcho(t, rf.play, rf.admin, rf.hello(rf.adminTCP), []byte("unaffected"))
		env.waitNoRelays(t)
	})

	t.Run("network_delete", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		rs1, os1 := startActiveStream(t, rf.guest, rf.admin, rf.hello(rf.adminTCP))
		rs2, os2 := startActiveStream(t, rf.play, rf.host, rf.hello(rf.hostTCP))
		del := callOK[protocol.NetworkDeleteData](t, rf.host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: rf.fx.networkID})
		if del.NetworkID != rf.fx.networkID {
			t.Fatalf("delete data unexpected: %+v", del)
		}
		// 请求者流与所有者侧流全部以 RelayErrNetworkDeleted 重置。
		readExpectReset(t, rs1, protocol.RelayErrNetworkDeleted)
		readExpectReset(t, os1, protocol.RelayErrNetworkDeleted)
		readExpectReset(t, rs2, protocol.RelayErrNetworkDeleted)
		readExpectReset(t, os2, protocol.RelayErrNetworkDeleted)
		// 成员连接收到 EVENT_NETWORK_DELETED 后关闭；房主连接保持可用。
		for _, mc := range []*testClient{rf.admin, rf.play, rf.guest, rf.dg} {
			_ = mc.waitEvent(protocol.TypeEventNetworkDeleted, 3*time.Second)
			mc.waitClosed(protocol.ConnErrNetworkDeleted, 3*time.Second)
		}
		callOK[protocol.PingData](t, rf.host, protocol.TypePing, &protocol.PingRequest{})
		env.waitNoRelays(t)
	})

	t.Run("member_disconnect_as_requester_and_owner", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		// 访客作为请求者：断开后其请求流在所有者侧以 Forbidden 回收。
		_, osReq := startActiveStream(t, rf.guest, rf.admin, rf.hello(rf.adminTCP))
		_ = rf.guest.conn.CloseWithError(0, "guest requester gone")
		readExpectReset(t, osReq, protocol.RelayErrForbidden)
		waitMemberOffline(t, rf.host, rf.guestID)
		// 另一名成员（降级访客 dg 仍可作请求者）请求玩家隧道；玩家所有者断开后请求者流以 OwnerOffline 重置。
		rsOwn, osOwn := startActiveStream(t, rf.dg, rf.play, rf.hello(rf.playerTCP))
		_ = rf.play.conn.CloseWithError(0, "player owner gone")
		readExpectReset(t, rsOwn, protocol.RelayErrOwnerOffline)
		_ = osOwn
		waitMemberOffline(t, rf.host, rf.playerID)
		// 成员记录保留（离线），其隧道保留且 online=false；连接上的中继资源全部回收。
		offSnap := callOK[protocol.NetworkData](t, rf.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: rf.fx.networkID}).Network
		if m := findMember(offSnap, rf.playerID); m == nil || m.Online {
			t.Fatalf("disconnected owner member should stay offline: %+v", m)
		}
		if tun := mustTunnel(t, offSnap, rf.playerTCP); !tun.Enabled || tun.Online {
			t.Fatalf("owner-offline tunnel state unexpected: %+v", *tun)
		}
		// 另一名请求者（dg）仍可访问其他在线所有者的隧道。
		requesterEcho(t, rf.dg, rf.admin, rf.hello(rf.adminTCP), []byte("dg-still-works"))
		env.waitNoRelays(t)
	})

	t.Run("member_resume_takeover", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		// 流 1：访客→玩家隧道（玩家为所有者，旧连接持有 owner 侧流）。
		rsAsOwner, osAsOwner := startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
		// 流 2：玩家→管理员隧道（玩家为请求者，旧连接持有 requester 侧流）。
		rsAsReq, osAsReq := startActiveStream(t, rf.play, rf.admin, rf.hello(rf.adminTCP))
		// 同一成员新连接 MEMBER_RESUME：旧连接被接管（GOING_AWAY），其活动流/路由立即回收。
		env.clock.Advance(time.Second)
		play2 := env.dial(t)
		resumed := play2.resume(rf.fx.networkID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
		// 流 1（旧连接为所有者）：请求者以 OwnerOffline 重置；旧所有者侧以 OwnerOffline 重置。
		readExpectReset(t, rsAsOwner, protocol.RelayErrOwnerOffline)
		_ = osAsOwner // 旧所有者连接被接管关闭：其本地流随连接关闭。
		// 流 2（旧连接为请求者）：请求者以 Forbidden 重置；管理员侧流以 Forbidden 重置。
		_ = rsAsReq // 旧请求者连接被接管关闭。
		readExpectReset(t, osAsReq, protocol.RelayErrForbidden)
		// 旧连接收到 GOING_AWAY{replaced} 并以 ConnErrGoingAway 关闭。
		gf := rf.play.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		var ga protocol.GoingAwayEvent
		if err := protocol.DecodePayload(gf, &ga); err != nil || ga.Reason != "replaced" {
			t.Fatalf("old member going away unexpected: %+v err=%v", ga, err)
		}
		rf.play.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		// 成员保持在线；新连接是其隧道的所有者绑定，可立即作为所有者接受中继，并可作为请求者。
		if m := findMember(resumed.Network, rf.playerID); m == nil || !m.Online {
			t.Fatalf("resumed member should be online: %+v", m)
		}
		env.waitNoRelays(t)
		requesterEcho(t, rf.guest, play2, rf.hello(rf.playerTCP), []byte("new-owner-conn"))
		requesterEcho(t, play2, rf.admin, rf.hello(rf.adminTCP), []byte("new-requester-conn"))
		env.waitNoRelays(t)
	})
}

func TestTCPRelayErrorPropagation(t *testing.T) {
	t.Run("owner_local_connect_failed", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		st := rf.play.openRelayStream(rf.hello(rf.adminTCP))
		os, _ := rf.admin.acceptRelayStream(3 * time.Second)
		// 模拟所有者连接 127.0.0.1:local_port 失败：按 §6.2 对所有者流 CancelWrite(RelayErrLocalConnectFailed)。
		os.CancelWrite(quic.StreamErrorCode(protocol.RelayErrLocalConnectFailed))
		readExpectReset(t, st, protocol.RelayErrLocalConnectFailed)
		st.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("owner_protocol_error_propagates", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		st := rf.play.openRelayStream(rf.hello(rf.hostTCP))
		os, _ := rf.host.acceptRelayStream(3 * time.Second)
		os.CancelWrite(quic.StreamErrorCode(protocol.RelayErrProtocolError))
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		st.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("requester_cancel_propagates_to_owner", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelayFixture(t, env)
		rs, os := startActiveStream(t, rf.guest, rf.play, rf.hello(rf.playerTCP))
		rs.CancelWrite(quic.StreamErrorCode(protocol.RelayErrLocalConnectFailed))
		readExpectReset(t, os, protocol.RelayErrLocalConnectFailed)
		rs.CancelRead(0)
		env.waitNoRelays(t)
	})
}

func TestTCPRelayNetworkByteRateLimit(t *testing.T) {
	// 网络中继字节速率 16 KiB/s、桶容量 16 KiB：单流发送 40 KiB 必须经历约 1.5s 的背压等待（TCP+UDP 共享网络额度）。
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.RateLimits.RelayBytesPerSecondPerNetwork = 16 * 1024
	})
	rf := setupRelayFixture(t, env)
	payload := bytes.Repeat([]byte("R"), 40*1024)
	rs := rf.play.openRelayStream(rf.hello(rf.adminTCP))
	start := time.Now()
	if _, err := rs.Write(payload); err != nil {
		t.Fatalf("requester write: %v", err)
	}
	_ = rs.Close()
	os, _ := rf.admin.acceptRelayStream(5 * time.Second)
	_ = os.SetReadDeadline(time.Now().Add(20 * time.Second))
	got, err := io.ReadAll(os)
	elapsedOneWay := time.Since(start)
	if err != nil {
		t.Fatalf("owner read: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("owner received %d bytes, want %d", len(got), len(payload))
	}
	// 初始 16 KiB 立即可发，其余 24 KiB 以 16 KiB/s 补充 ≈ 1.5s。
	if elapsedOneWay < 1*time.Second {
		t.Fatalf("40 KiB crossed a 16 KiB/s network limit in %v (too fast)", elapsedOneWay)
	}
	// 回程同样受限。
	if _, err := os.Write(got); err != nil {
		t.Fatalf("owner echo write: %v", err)
	}
	_ = os.Close()
	_ = rs.SetReadDeadline(time.Now().Add(20 * time.Second))
	echo, err := io.ReadAll(rs)
	if err != nil || len(echo) != len(payload) {
		t.Fatalf("requester echo len=%d err=%v", len(echo), err)
	}
	env.waitNoRelays(t)
}
