package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// eventually 轮询条件直到为真或超时。
func eventually(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not satisfied within %v", timeout)
}

// relayCounts 返回 (房间流总数, 成员连接流总数, 房主连接流总数, 全局路由数)。
func (e *testEnv) relayCounts() (roomStreams, memberStreams, hostStreams, routes int) {
	e.srv.mu.Lock()
	defer e.srv.mu.Unlock()
	for _, r := range e.srv.rooms {
		roomStreams += len(r.streams)
	}
	for c := range e.srv.conns {
		if c.role == protocol.RoleMember {
			memberStreams += len(c.relayStreams)
		}
		if c.role == protocol.RoleHost {
			hostStreams += len(c.relayStreams)
		}
	}
	routes = len(e.srv.routes)
	return
}

func (e *testEnv) waitNoRelays(t *testing.T) {
	t.Helper()
	eventually(t, 3*time.Second, func() bool {
		rs, ms, hs, routes := e.relayCounts()
		return rs == 0 && ms == 0 && hs == 0 && routes == 0
	})
}

// acceptHostStream 在房主测试客户端上接受服务端发起的中继流并校验 STREAM_HELLO 前导帧。
// 仅在测试主 goroutine 中调用。
func (c *testClient) acceptHostStream(timeout time.Duration) (*quic.Stream, protocol.StreamHello) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err != nil {
		c.t.Fatalf("host AcceptStream: %v", err)
	}
	_ = st.SetReadDeadline(time.Now().Add(timeout))
	f, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if err != nil {
		c.t.Fatalf("host read STREAM_HELLO: %v", err)
	}
	_ = st.SetReadDeadline(time.Time{})
	if f.Type != protocol.TypeStreamHello {
		c.t.Fatalf("host stream preamble type = %s, want STREAM_HELLO", f.Type)
	}
	var h protocol.StreamHello
	if err := json.Unmarshal(f.Payload, &h); err != nil {
		c.t.Fatalf("host decode STREAM_HELLO: %v", err)
	}
	return st, h
}

// expectNoHostStream 断言在给定时间内房主连接没有收到任何新的服务端发起流。
func (c *testClient) expectNoHostStream(wait time.Duration) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err == nil {
		_ = st.Close()
		c.t.Fatalf("host unexpectedly received a relay stream")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		c.t.Fatalf("host AcceptStream unexpected error: %v", err)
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

// openRelayStream 打开成员侧中继流并写入合法的 STREAM_HELLO 前导帧。
func (c *testClient) openRelayStream(h protocol.StreamHello) *quic.Stream {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		c.t.Fatalf("member OpenStreamSync: %v", err)
	}
	if err := protocol.WriteFrame(st, streamHelloFrame(c.t, h)); err != nil {
		c.t.Fatalf("member write STREAM_HELLO: %v", err)
	}
	return st
}

// openRawStream 打开成员侧中继流但不写前导帧（由调用方写入原始内容）。
func (c *testClient) openRawStream() *quic.Stream {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		c.t.Fatalf("member OpenStreamSync: %v", err)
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
		if n == 0 {
			continue
		}
		// 对端可能在前导帧被拒前已发送数据：继续读到错误。
	}
}

// relayFixture 是带 TCP/UDP 服务声明的房间场景。
type relayFixture struct {
	env       *testEnv
	fx        *roomFixture
	member    *testClient
	memberID  *memberIdentity
	memberIDv protocol.MemberID
	tcpSvc    protocol.Service
	udpSvc    protocol.Service
}

func setupRelay(t *testing.T, env *testEnv) *relayFixture {
	t.Helper()
	fx := setupRoom(t, env, "relay-room")
	tcpSvc := newService(t, "game-tcp", "tcp", 25565, 30001)
	udpSvc := newService(t, "game-udp", "udp", 25565, 30001)
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: tcpSvc})
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: udpSvc})
	id := newMemberIdentity(t, "member", fx.inviteKey)
	mc := env.dial(t)
	data := mc.join(fx.networkID, id)
	fx.host.waitRoomEvent(2 * time.Second)
	return &relayFixture{env: env, fx: fx, member: mc, memberID: id, memberIDv: data.MemberID, tcpSvc: tcpSvc, udpSvc: udpSvc}
}

func (rf *relayFixture) tcpHello() protocol.StreamHello {
	return protocol.StreamHello{NetworkID: rf.fx.networkID, ServiceID: rf.tcpSvc.ServiceID, Protocol: protocol.ProtocolTCP}
}

// hostEchoOne 在房主侧接受一条中继流：读取成员写入的全部数据（直到 FIN），校验后把数据写回并关闭写方向。
func hostEchoOne(t *testing.T, host *testClient, expectHello protocol.StreamHello) []byte {
	t.Helper()
	st, hello := host.acceptHostStream(3 * time.Second)
	if hello != expectHello {
		t.Fatalf("host STREAM_HELLO = %+v, want %+v", hello, expectHello)
	}
	_ = st.SetReadDeadline(time.Now().Add(5 * time.Second))
	data, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("host read relay data: %v", err)
	}
	if _, err := st.Write(data); err != nil {
		t.Fatalf("host echo write: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("host echo close: %v", err)
	}
	return data
}

func TestTCPRelayEndToEnd(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelay(t, env)

	// 成员：写前导帧 + 负载，半关闭写方向（FIN）。
	st := rf.member.openRelayStream(rf.tcpHello())
	payload := []byte("hello game link relay over tcp")
	if _, err := st.Write(payload); err != nil {
		t.Fatalf("member write payload: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("member half-close: %v", err)
	}

	// 房主：接受服务端发起的中继流，校验前导帧，读到成员 FIN 后回显并关闭写方向。
	got := hostEchoOne(t, rf.fx.host, rf.tcpHello())
	if !bytes.Equal(got, payload) {
		t.Fatalf("host received %q, want %q", got, payload)
	}

	// 成员：读取回显直到房主 FIN（EOF）。
	_ = st.SetReadDeadline(time.Now().Add(3 * time.Second))
	echo, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("member read echo: %v", err)
	}
	if !bytes.Equal(echo, payload) {
		t.Fatalf("echo = %q, want %q", echo, payload)
	}
	env.waitNoRelays(t)
}

func TestTCPRelayConcurrentStreams(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelay(t, env)
	const n = 4
	msgs := make([][]byte, n)
	streams := make([]*quic.Stream, n)
	for i := 0; i < n; i++ {
		msgs[i] = []byte(fmt.Sprintf("stream-%d-payload-%s", i, bytes.Repeat([]byte("x"), 2000)))
		streams[i] = rf.member.openRelayStream(rf.tcpHello())
		if _, err := streams[i].Write(msgs[i]); err != nil {
			t.Fatalf("member write stream %d: %v", i, err)
		}
		if err := streams[i].Close(); err != nil {
			t.Fatalf("member close write %d: %v", i, err)
		}
	}
	// 房主依次接受 n 条独立流，逐条回显。
	for i := 0; i < n; i++ {
		got := hostEchoOne(t, rf.fx.host, rf.tcpHello())
		if len(got) != len(msgs[0]) {
			t.Fatalf("host received %d bytes, want %d", len(got), len(msgs[0]))
		}
	}
	// 每条成员流都收到自己的完整回显（不会串流）。
	seen := make(map[string]bool)
	for i := 0; i < n; i++ {
		_ = streams[i].SetReadDeadline(time.Now().Add(5 * time.Second))
		echo, err := io.ReadAll(streams[i])
		if err != nil {
			t.Fatalf("member read stream %d: %v", i, err)
		}
		seen[string(echo)] = true
	}
	for i := 0; i < n; i++ {
		if !seen[string(msgs[i])] {
			t.Fatalf("stream %d echo missing or mismatched", i)
		}
	}
	env.waitNoRelays(t)
}

func TestTCPRelayRejections(t *testing.T) {
	t.Run("preamble_and_mapping_errors", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		netID := rf.fx.networkID

		// a) 前导帧类型不是 STREAM_HELLO。
		st := rf.member.openRawStream()
		f, _ := protocol.RequestFrame(protocol.TypePing, &protocol.PingRequest{RequestHeader: protocol.RequestHeader{ID: 1}})
		if err := protocol.WriteFrame(st, f); err != nil {
			t.Fatalf("write wrong frame: %v", err)
		}
		readExpectReset(t, st, protocol.RelayErrProtocolError)

		// b) JSON 非法。
		st = rf.member.openRawStream()
		_ = protocol.WriteFrame(st, protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte("{broken")})
		readExpectReset(t, st, protocol.RelayErrProtocolError)

		// c) protocol 字段不是 tcp。
		st = rf.member.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: rf.tcpSvc.ServiceID, Protocol: protocol.ProtocolUDP})
		readExpectReset(t, st, protocol.RelayErrProtocolError)

		// d) network_id 与会话房间不一致。
		st = rf.member.openRelayStream(protocol.StreamHello{NetworkID: newNetworkID(t), ServiceID: rf.tcpSvc.ServiceID, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrForbidden)

		// e) 未知服务。
		unknownSvc, _ := protocol.NewServiceID()
		st = rf.member.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: unknownSvc, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrServiceNotFound)

		// f) 用 TCP 流请求 UDP 服务。
		st = rf.member.openRelayStream(protocol.StreamHello{NetworkID: netID, ServiceID: rf.udpSvc.ServiceID, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, st, protocol.RelayErrServiceNotFound)

		// g) 前导帧载荷超限（>1024 字节）。
		st = rf.member.openRawStream()
		raw := make([]byte, 8)
		raw[0] = byte(protocol.TypeStreamHello)
		binary.BigEndian.PutUint32(raw[4:8], protocol.MaxStreamPreamblePayload+1)
		if _, err := st.Write(raw); err != nil {
			t.Fatalf("write oversized preamble: %v", err)
		}
		readExpectReset(t, st, protocol.RelayErrProtocolError)

		// 房主连接上不得出现任何服务端发起的中继流。
		rf.fx.host.expectNoHostStream(200 * time.Millisecond)
		// 被拒绝的流不占用并发额度。
		eventually(t, 2*time.Second, func() bool {
			rs, ms, hs, _ := env.relayCounts()
			return rs == 0 && ms == 0 && hs == 0
		})
		// 成员连接仍可正常打开合法流。
		good := rf.member.openRelayStream(rf.tcpHello())
		if _, err := good.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		_ = good.Close()
		got := hostEchoOne(t, rf.fx.host, rf.tcpHello())
		if string(got) != "ok" {
			t.Fatalf("good stream payload = %q", got)
		}
		_ = good.SetReadDeadline(time.Now().Add(3 * time.Second))
		if echo, err := io.ReadAll(good); err != nil || string(echo) != "ok" {
			t.Fatalf("good stream echo=%q err=%v", echo, err)
		}
		env.waitNoRelays(t)
	})

	t.Run("unauthenticated_and_host_role_forbidden", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)

		// 未认证连接打开额外流 → RelayErrForbidden。
		u := env.dial(t)
		u.hello()
		uStream := u.openRawStream()
		if err := protocol.WriteFrame(uStream, streamHelloFrame(t, rf.tcpHello())); err != nil {
			t.Fatalf("write preamble on unauthenticated stream: %v", err)
		}
		readExpectReset(t, uStream, protocol.RelayErrForbidden)

		// 房主连接打开额外流 → RelayErrForbidden。
		hStream := rf.fx.host.openRawStream()
		if err := protocol.WriteFrame(hStream, streamHelloFrame(t, rf.tcpHello())); err != nil {
			t.Fatalf("write preamble on host stream: %v", err)
		}
		readExpectReset(t, hStream, protocol.RelayErrForbidden)
		rf.fx.host.expectNoHostStream(150 * time.Millisecond)
	})

	t.Run("host_offline", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		_ = rf.fx.host.conn.CloseWithError(0, "host gone")
		rf.member.waitRoomEvent(2 * time.Second)
		st := rf.member.openRelayStream(rf.tcpHello())
		readExpectReset(t, st, protocol.RelayErrHostOffline)
	})

	t.Run("member_stream_limit", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxRelayStreamsPerConn = 2 })
		rf := setupRelay(t, env)

		s1 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s1.Write([]byte("a")); err != nil {
			t.Fatal(err)
		}
		s2 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s2.Write([]byte("b")); err != nil {
			t.Fatal(err)
		}
		h1, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		h2, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		// 两条成员流由并发协程处理，房主接受顺序不保证与成员打开顺序一致：按收到的字节核对集合。
		// （每条流总是一字节，且都位于房主连接的前两条服务端发起流。）
		got := map[byte]bool{}
		var hostForA *quic.Stream
		for _, hs := range []*quic.Stream{h1, h2} {
			var one [1]byte
			_ = hs.SetReadDeadline(time.Now().Add(3 * time.Second))
			if _, err := io.ReadFull(hs, one[:]); err != nil {
				t.Fatalf("active host stream read: %v", err)
			}
			got[one[0]] = true
			if one[0] == 'a' {
				hostForA = hs
			}
		}
		if !got['a'] || !got['b'] {
			t.Fatalf("active host streams carried %v, want a and b", got)
		}
		hostForB := h1
		if hostForA == h1 {
			hostForB = h2
		}
		var one [1]byte

		// 第 3 条并发流 → TooManyStreams（且不会向房主开流）。
		s3 := rf.member.openRelayStream(rf.tcpHello())
		readExpectReset(t, s3, protocol.RelayErrTooManyStreams)
		rf.fx.host.expectNoHostStream(150 * time.Millisecond)

		// 结束一条流并等待计数释放，再开新流成功。
		s1.CancelWrite(0)
		s1.CancelRead(0)
		hostForA.CancelWrite(0)
		hostForA.CancelRead(0)
		eventually(t, 3*time.Second, func() bool {
			_, ms, _, _ := env.relayCounts()
			return ms == 1
		})
		s4 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s4.Write([]byte("c")); err != nil {
			t.Fatal(err)
		}
		h4, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		_ = h4.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(h4, one[:]); err != nil || one[0] != 'c' {
			t.Fatalf("h4 read %q err=%v", one, err)
		}

		// 清理剩余流。
		s2.CancelWrite(0)
		s2.CancelRead(0)
		s4.CancelWrite(0)
		s4.CancelRead(0)
		hostForB.CancelWrite(0)
		h4.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("host_stream_limit_across_rooms", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxRelayStreamsPerHost = 1 })
		rf := setupRelay(t, env)
		// 同一房主连接再开一个房间并声明 TCP 服务，第二名成员加入第二个房间。
		net2 := newNetworkID(t)
		svc2 := newService(t, "svc2", "tcp", 25565, 30002)
		openRoom(t, rf.fx.host, net2, "relay-room-2")
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: net2, Service: svc2})
		key2, _ := protocol.NewInviteKey()
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: net2, KeyHash: key2.Hash(), ExpiresAt: env.clock.Now().Unix() + 3600})
		id2 := newMemberIdentity(t, "member2", key2)
		m2 := env.dial(t)
		m2.join(net2, id2)

		s1 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s1.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		h1, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		_ = h1.SetReadDeadline(time.Now().Add(3 * time.Second))
		var one [1]byte
		if _, err := io.ReadFull(h1, one[:]); err != nil || one[0] != 'x' {
			t.Fatalf("h1 read %q err=%v", one, err)
		}
		// 另一房间的成员打开流：房主连接活动流总数已达 1 → TooManyStreams。
		s2 := m2.openRelayStream(protocol.StreamHello{NetworkID: net2, ServiceID: svc2.ServiceID, Protocol: protocol.ProtocolTCP})
		readExpectReset(t, s2, protocol.RelayErrTooManyStreams)
		s1.CancelWrite(0)
		h1.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("relay_open_rate_limit", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.RateLimits.RelayOpensPerSecondPerConn = 1 })
		rf := setupRelay(t, env)

		// 第 1 条：消耗唯一令牌，正常完成。
		s1 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s1.Write([]byte("a")); err != nil {
			t.Fatal(err)
		}
		_ = s1.Close()
		if got := hostEchoOne(t, rf.fx.host, rf.tcpHello()); string(got) != "a" {
			t.Fatalf("stream1 host got %q", got)
		}
		_ = s1.SetReadDeadline(time.Now().Add(3 * time.Second))
		if got, err := io.ReadAll(s1); err != nil || string(got) != "a" {
			t.Fatalf("stream1 echo=%q err=%v", got, err)
		}
		// 令牌桶容量 1、速率 1/s：紧接着的第二条流被限速。
		s2 := rf.member.openRelayStream(rf.tcpHello())
		readExpectReset(t, s2, protocol.RelayErrRateLimited)
		rf.fx.host.expectNoHostStream(150 * time.Millisecond)

		// 等待令牌补充后可再开流。
		time.Sleep(1100 * time.Millisecond)
		s3 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := s3.Write([]byte("b")); err != nil {
			t.Fatal(err)
		}
		_ = s3.Close()
		if got := hostEchoOne(t, rf.fx.host, rf.tcpHello()); string(got) != "b" {
			t.Fatalf("stream3 host got %q", got)
		}
		_ = s3.SetReadDeadline(time.Now().Add(3 * time.Second))
		if got, err := io.ReadAll(s3); err != nil || string(got) != "b" {
			t.Fatalf("stream3 echo=%q err=%v", got, err)
		}
		env.waitNoRelays(t)
	})
}

func TestTCPRelayErrorPropagation(t *testing.T) {
	t.Run("host_local_connect_failed", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		st := rf.member.openRelayStream(rf.tcpHello())
		hs, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		// 模拟房主连接 127.0.0.1:local_port 失败：按 §6.2 对房主流 CancelWrite(RelayErrLocalConnectFailed)。
		hs.CancelWrite(quic.StreamErrorCode(protocol.RelayErrLocalConnectFailed))
		readExpectReset(t, st, protocol.RelayErrLocalConnectFailed)
		// 成员客户端收到重置后中止本地连接（关闭/重置自己的流）：对向泵随之结束。
		st.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("host_reset_protocol_error_propagates", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		st := rf.member.openRelayStream(rf.tcpHello())
		hs, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		hs.CancelWrite(quic.StreamErrorCode(protocol.RelayErrProtocolError))
		readExpectReset(t, st, protocol.RelayErrProtocolError)
		st.CancelWrite(0)
		env.waitNoRelays(t)
	})
}

// startActiveStream 建立一条活动的 TCP 中继流：成员写入一个字节，房主已接受并读到该字节。
func startActiveStream(t *testing.T, rf *relayFixture) (ms, hs *quic.Stream) {
	t.Helper()
	ms = rf.member.openRelayStream(rf.tcpHello())
	if _, err := ms.Write([]byte("Z")); err != nil {
		t.Fatalf("member write: %v", err)
	}
	hs, _ = rf.fx.host.acceptHostStream(3 * time.Second)
	_ = hs.SetReadDeadline(time.Now().Add(3 * time.Second))
	var buf [1]byte
	if _, err := io.ReadFull(hs, buf[:]); err != nil || buf[0] != 'Z' {
		t.Fatalf("host read active stream: %q err=%v", buf, err)
	}
	_ = hs.SetReadDeadline(time.Time{})
	return ms, hs
}

func TestTCPRelayTermination(t *testing.T) {
	t.Run("service_set_change", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		// 修改服务声明（external_port 变化）→ 旧映射流全部终止，成员与房主均收到 RelayErrServiceNotFound。
		changed := rf.tcpSvc
		changed.ExternalPort = 30099
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: rf.fx.networkID, Service: changed})
		readExpectReset(t, ms, protocol.RelayErrServiceNotFound)
		readExpectReset(t, hs, protocol.RelayErrServiceNotFound)
		env.waitNoRelays(t)
		// 新声明生效：新流可打开（房主收到新端口声明的 STREAM_HELLO 不含端口，仅 ID）。
		ms2 := rf.member.openRelayStream(rf.tcpHello())
		if _, err := ms2.Write([]byte("n")); err != nil {
			t.Fatal(err)
		}
		h2, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		var b [1]byte
		_ = h2.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(h2, b[:]); err != nil || b[0] != 'n' {
			t.Fatalf("new stream read %q err=%v", b, err)
		}
		ms2.CancelWrite(0)
		h2.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("service_set_idempotent_keeps_stream", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		// 相同声明幂等：不递增 revision、不中断现有流。
		before := callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: rf.fx.networkID}).Room.Revision
		after := callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: rf.fx.networkID, Service: rf.tcpSvc}).Room.Revision
		if after != before {
			t.Fatalf("idempotent SERVICE_SET bumped revision %d -> %d", before, after)
		}
		if _, err := ms.Write([]byte("Q")); err != nil {
			t.Fatalf("member write after idempotent set: %v", err)
		}
		_ = hs.SetReadDeadline(time.Now().Add(3 * time.Second))
		var buf [1]byte
		if _, err := io.ReadFull(hs, buf[:]); err != nil || buf[0] != 'Q' {
			t.Fatalf("host read after idempotent set = %q err=%v", buf, err)
		}
		ms.CancelWrite(0)
		hs.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("service_delete", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: rf.fx.networkID, ServiceID: rf.tcpSvc.ServiceID})
		readExpectReset(t, ms, protocol.RelayErrServiceNotFound)
		readExpectReset(t, hs, protocol.RelayErrServiceNotFound)
		env.waitNoRelays(t)
	})

	t.Run("room_close", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		callOK[protocol.RoomCloseData](t, rf.fx.host, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: rf.fx.networkID})
		readExpectReset(t, ms, protocol.RelayErrRoomClosed)
		readExpectReset(t, hs, protocol.RelayErrRoomClosed)
		env.waitNoRelays(t)
	})

	t.Run("member_kick", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		if _, err := rf.fx.host.call(protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: rf.fx.networkID, MemberID: rf.memberIDv}); err != nil {
			t.Fatalf("kick: %v", err)
		}
		readExpectReset(t, ms, protocol.RelayErrForbidden)
		readExpectReset(t, hs, protocol.RelayErrForbidden)
		env.waitNoRelays(t)
	})

	t.Run("member_disconnect", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		_, hs := startActiveStream(t, rf)
		_ = rf.member.conn.CloseWithError(0, "member gone")
		readExpectReset(t, hs, protocol.RelayErrForbidden)
		rf.fx.host.waitRoomEvent(2 * time.Second)
		env.waitNoRelays(t)
	})

	t.Run("host_disconnect", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, _ := startActiveStream(t, rf)
		_ = rf.fx.host.conn.CloseWithError(0, "host gone")
		readExpectReset(t, ms, protocol.RelayErrHostOffline)
		rf.member.waitRoomEvent(2 * time.Second)
		env.waitNoRelays(t)
	})

	t.Run("host_takeover", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		// 第二个房主连接接管房间 → 旧连接失去唯一房间被关闭，房间内活动流回收，成员流收到 HostOffline。
		h2 := env.dial(t)
		sh := h2.hello()
		loginAfterHello(t, h2, env, sh.Nonce)
		openRoom(t, h2, rf.fx.networkID, "")
		readExpectReset(t, ms, protocol.RelayErrHostOffline)
		readExpectReset(t, hs, protocol.RelayErrHostOffline)
		rf.member.waitRoomEvent(2 * time.Second)
		env.waitNoRelays(t)
	})

	t.Run("member_resume_takeover", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		ms, hs := startActiveStream(t, rf)
		// 同一设备用新连接恢复：旧连接被接管（ConnErrGoingAway），其活动流与路由立即回收。
		m2 := env.dial(t)
		m2.resume(rf.fx.networkID, rf.memberIDv, rf.memberID.seed)
		readExpectReset(t, ms, protocol.RelayErrForbidden)
		readExpectReset(t, hs, protocol.RelayErrForbidden)
		rf.member.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		if ev := rf.fx.host.waitRoomEvent(2 * time.Second); len(ev.Members) != 1 || !ev.Members[0].Online {
			t.Fatalf("host event after member takeover wrong: %+v", ev)
		}
		env.waitNoRelays(t)
		// 新成员连接可立即中继。
		s := m2.openRelayStream(rf.tcpHello())
		if _, err := s.Write([]byte("T")); err != nil {
			t.Fatal(err)
		}
		h, _ := rf.fx.host.acceptHostStream(3 * time.Second)
		var b [1]byte
		_ = h.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(h, b[:]); err != nil || b[0] != 'T' {
			t.Fatalf("relay on resumed connection failed: %q err=%v", b, err)
		}
		s.CancelWrite(0)
		h.CancelWrite(0)
		env.waitNoRelays(t)
	})

	t.Run("room_close_keeps_other_rooms", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		net2 := newNetworkID(t)
		openRoom(t, rf.fx.host, net2, "second-room")
		ms, hs := startActiveStream(t, rf)
		callOK[protocol.RoomCloseData](t, rf.fx.host, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: rf.fx.networkID})
		readExpectReset(t, ms, protocol.RelayErrRoomClosed)
		readExpectReset(t, hs, protocol.RelayErrRoomClosed)
		env.waitNoRelays(t)
		// 房主连接保持，仍持有第二个房间。
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: net2})
		callOK[protocol.PingData](t, rf.fx.host, protocol.TypePing, &protocol.PingRequest{})
	})
}

func TestTCPRelayRoomByteRateLimit(t *testing.T) {
	// 房间字节速率 16 KiB/s、桶容量 16 KiB：单流发送 40 KiB 必须经历约 1.5s 的背压等待。
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.RateLimits.RelayBytesPerSecondPerRoom = 16 * 1024
	})
	rf := setupRelay(t, env)
	payload := bytes.Repeat([]byte("R"), 40*1024)
	ms := rf.member.openRelayStream(rf.tcpHello())
	start := time.Now()
	if _, err := ms.Write(payload); err != nil {
		t.Fatalf("member write: %v", err)
	}
	_ = ms.Close()
	hs, _ := rf.fx.host.acceptHostStream(5 * time.Second)
	_ = hs.SetReadDeadline(time.Now().Add(15 * time.Second))
	got, err := io.ReadAll(hs)
	elapsedOneWay := time.Since(start)
	if err != nil {
		t.Fatalf("host read: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("host received %d bytes, want %d", len(got), len(payload))
	}
	// 初始 16 KiB 立即可发，其余 24 KiB 以 16 KiB/s 补充 ≈ 1.5s。
	if elapsedOneWay < 1*time.Second {
		t.Fatalf("40 KiB crossed a 16 KiB/s room limit in %v (too fast)", elapsedOneWay)
	}
	// 回程同样受限。
	if _, err := hs.Write(got); err != nil {
		t.Fatalf("host echo write: %v", err)
	}
	_ = hs.Close()
	_ = ms.SetReadDeadline(time.Now().Add(15 * time.Second))
	echo, err := io.ReadAll(ms)
	if err != nil || len(echo) != len(payload) {
		t.Fatalf("member echo len=%d err=%v", len(echo), err)
	}
	env.waitNoRelays(t)
}
