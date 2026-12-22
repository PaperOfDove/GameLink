package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// ---- UDP 测试辅助 ----

func sendMemberUDP(t *testing.T, c *testClient, h protocol.DatagramHeader, payload []byte, maxSize int) {
	t.Helper()
	pkts, err := protocol.FragmentUDP(h, payload, maxSize)
	if err != nil {
		t.Fatalf("FragmentUDP: %v", err)
	}
	for _, p := range pkts {
		if err := c.conn.SendDatagram(p); err != nil {
			t.Fatalf("member SendDatagram: %v", err)
		}
	}
}

func sendHostUDP(t *testing.T, host *testClient, h protocol.DatagramHeader, payload []byte, maxSize int) {
	t.Helper()
	pkts, err := protocol.FragmentUDP(h, payload, maxSize)
	if err != nil {
		t.Fatalf("FragmentUDP: %v", err)
	}
	for _, p := range pkts {
		if err := host.conn.SendDatagram(p); err != nil {
			t.Fatalf("host SendDatagram: %v", err)
		}
	}
}

func recvUDP(t *testing.T, c *testClient, timeout time.Duration) (protocol.DatagramHeader, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	pkt, err := c.conn.ReceiveDatagram(ctx)
	if err != nil {
		t.Fatalf("ReceiveDatagram: %v", err)
	}
	h, chunk, err := protocol.DecodeDatagram(pkt)
	if err != nil {
		t.Fatalf("DecodeDatagram: %v", err)
	}
	return h, append([]byte(nil), chunk...)
}

func expectNoUDP(t *testing.T, c *testClient, wait time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	pkt, err := c.conn.ReceiveDatagram(ctx)
	if err == nil {
		h, chunk, derr := protocol.DecodeDatagram(pkt)
		t.Fatalf("unexpected datagram received: flow=%d msg=%d frag=%d/%d chunk=%d err=%v", h.FlowID, h.MsgID, h.FragIndex, h.FragCount, len(chunk), derr)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ReceiveDatagram unexpected error while expecting none: %v", err)
	}
}

func udpHdr(rf *relayFixture, flowID, msgID uint32) protocol.DatagramHeader {
	return protocol.DatagramHeader{
		FlowID:    flowID,
		MsgID:     msgID,
		FragIndex: 0,
		FragCount: 1,
		ServiceID: rf.udpSvc.ServiceID,
		NetworkID: rf.fx.networkID,
	}
}

// rawDatagram 构造一个 40 字节头 + chunk 的原始中继数据报（用于构造非法输入）。
func rawDatagram(flow, msg uint32, fragIdx, fragCount uint16, svc protocol.ServiceID, net protocol.NetworkID, chunk []byte) []byte {
	b := make([]byte, 40+len(chunk))
	b[0] = protocol.DatagramVersion
	b[1] = protocol.DatagramKindUDP
	binary.BigEndian.PutUint32(b[4:8], flow)
	binary.BigEndian.PutUint32(b[8:12], msg)
	binary.BigEndian.PutUint16(b[12:14], fragIdx)
	binary.BigEndian.PutUint16(b[14:16], fragCount)
	copy(b[16:24], svc[:])
	copy(b[24:40], net[:])
	copy(b[40:], chunk)
	return b
}

// hostReply 让房主用给定 route_id 回复成员：msg_id 固定 9000，单分片。
func hostReply(t *testing.T, host *testClient, rf *relayFixture, routeID uint32, payload []byte) {
	t.Helper()
	h := protocol.DatagramHeader{
		FlowID: routeID, MsgID: 9000, FragIndex: 0, FragCount: 1,
		ServiceID: rf.udpSvc.ServiceID, NetworkID: rf.fx.networkID,
	}
	sendHostUDP(t, host, h, payload, 1200)
}

// setupTwoMembers 在 relayFixture 基础上再加入第二名成员。
func setupTwoMembers(t *testing.T, env *testEnv) (rf *relayFixture, bob *testClient, bobID *memberIdentity) {
	t.Helper()
	rf = setupRelay(t, env)
	bobID = newMemberIdentity(t, "bob", rf.fx.inviteKey)
	bob = env.dial(t)
	bob.join(rf.fx.networkID, bobID)
	rf.fx.host.waitRoomEvent(2 * time.Second)
	rf.member.waitRoomEvent(2 * time.Second)
	return rf, bob, bobID
}

func TestUDPRelayBasic(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelay(t, env)

	// 成员 → 房主：flow_id 被改写为服务端分配的 route_id；其余头字段与分片内容不变。
	sendMemberUDP(t, rf.member, udpHdr(rf, 111, 5), []byte("ping-udp"), 1200)
	h1, chunk1 := recvUDP(t, rf.fx.host, 2*time.Second)
	if h1.FlowID == 0 || h1.FlowID == 111 {
		t.Fatalf("host received flow_id=%d, want server-assigned route_id != 111", h1.FlowID)
	}
	routeID := h1.FlowID
	if h1.Version != protocol.DatagramVersion || h1.Kind != protocol.DatagramKindUDP || h1.Flags != 0 || h1.MsgID != 5 || h1.FragIndex != 0 || h1.FragCount != 1 {
		t.Fatalf("forwarded header altered: %+v", h1)
	}
	if h1.ServiceID != rf.udpSvc.ServiceID || h1.NetworkID != rf.fx.networkID || string(chunk1) != "ping-udp" {
		t.Fatalf("forwarded payload/ids wrong: %+v chunk=%q", h1, chunk1)
	}

	// 房主 → 成员：原样回显 route_id，服务端改回成员原始 flow_id。
	hostReply(t, rf.fx.host, rf, routeID, []byte("pong-udp"))
	hm, chunkM := recvUDP(t, rf.member, 2*time.Second)
	if hm.FlowID != 111 || hm.MsgID != 9000 || hm.FragIndex != 0 || hm.FragCount != 1 {
		t.Fatalf("member reply header wrong: %+v", hm)
	}
	if hm.ServiceID != rf.udpSvc.ServiceID || hm.NetworkID != rf.fx.networkID || string(chunkM) != "pong-udp" {
		t.Fatalf("member reply payload/ids wrong: %+v chunk=%q", hm, chunkM)
	}

	// 同一 (flow_id, service_id) 的下一条消息复用同一 route_id（msg_id 不同）。
	sendMemberUDP(t, rf.member, udpHdr(rf, 111, 6), []byte("second-msg"), 1200)
	h2, chunk2 := recvUDP(t, rf.fx.host, 2*time.Second)
	if h2.FlowID != routeID || h2.MsgID != 6 || string(chunk2) != "second-msg" {
		t.Fatalf("same flow reuse wrong: %+v chunk=%q", h2, chunk2)
	}

	// 同一成员的另一个 flow_id → 分配不同的 route_id。
	sendMemberUDP(t, rf.member, udpHdr(rf, 222, 0), []byte("flow-222"), 1200)
	h3, _ := recvUDP(t, rf.fx.host, 2*time.Second)
	if h3.FlowID == routeID || h3.FlowID == 0 || h3.FlowID == 222 {
		t.Fatalf("new member flow got route_id=%d (old=%d)", h3.FlowID, routeID)
	}
	route222 := h3.FlowID
	hostReply(t, rf.fx.host, rf, route222, []byte("reply-222"))
	hm2, c2 := recvUDP(t, rf.member, 2*time.Second)
	if hm2.FlowID != 222 || string(c2) != "reply-222" {
		t.Fatalf("reply for flow 222 mapped to flow %d chunk=%q", hm2.FlowID, c2)
	}

	// 多分片消息：每个分片被逐跳改写 flow_id，msg_id/分片序号/数据保持不变（服务端不重组）。
	big := make([]byte, 3000)
	for i := range big {
		big[i] = byte(i % 251)
	}
	pkts, err := protocol.FragmentUDP(udpHdr(rf, 111, 7), big, 1200)
	if err != nil {
		t.Fatalf("FragmentUDP big: %v", err)
	}
	if len(pkts) != 3 {
		t.Fatalf("3000-byte payload should produce 3 fragments, got %d", len(pkts))
	}
	for _, p := range pkts {
		if err := rf.member.conn.SendDatagram(p); err != nil {
			t.Fatalf("send big fragment: %v", err)
		}
	}
	reassembled := make([]byte, len(big))
	for i := 0; i < len(pkts); i++ {
		fh, fc := recvUDP(t, rf.fx.host, 2*time.Second)
		if fh.FlowID != routeID || fh.MsgID != 7 || int(fh.FragCount) != 3 || int(fh.FragIndex) != i {
			t.Fatalf("fragment %d header wrong: %+v", i, fh)
		}
		off := int(fh.FragIndex) * protocol.MaxUDPChunkSize
		copy(reassembled[off:], fc)
	}
	if !bytes.Equal(reassembled, big) {
		t.Fatal("reassembled multi-fragment payload differs")
	}

	// 零长度载荷：单分片、仅 40 字节头，合法并正常转发（双向）。
	sendMemberUDP(t, rf.member, udpHdr(rf, 111, 8), []byte{}, 1200)
	h0, c0 := recvUDP(t, rf.fx.host, 2*time.Second)
	if h0.FlowID != routeID || h0.FragCount != 1 || len(c0) != 0 {
		t.Fatalf("zero-length forward wrong: %+v chunk=%d", h0, len(c0))
	}
	hostReply(t, rf.fx.host, rf, routeID, []byte{})
	hm0, cm0 := recvUDP(t, rf.member, 2*time.Second)
	if hm0.FlowID != 111 || len(cm0) != 0 {
		t.Fatalf("zero-length reply wrong: %+v len=%d", hm0, len(cm0))
	}

	// 最大单包：载荷 1160 字节 → 数据报恰好 1200 字节。
	maxPayload := bytes.Repeat([]byte{0xAB}, protocol.MaxUDPChunkSize)
	sendMemberUDP(t, rf.member, udpHdr(rf, 333, 1), maxPayload, 1200)
	hMax, cMax := recvUDP(t, rf.fx.host, 2*time.Second)
	if hMax.FlowID == 0 || len(cMax) != protocol.MaxUDPChunkSize {
		t.Fatalf("max datagram wrong: flow=%d chunk=%d", hMax.FlowID, len(cMax))
	}
	hostReply(t, rf.fx.host, rf, hMax.FlowID, maxPayload)
	hmMax, cmMax := recvUDP(t, rf.member, 2*time.Second)
	if hmMax.FlowID != 333 || !bytes.Equal(cmMax, maxPayload) {
		t.Fatalf("max datagram reply wrong: flow=%d len=%d", hmMax.FlowID, len(cmMax))
	}
}

func TestUDPRelayIsolation(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, bob, _ := setupTwoMembers(t, env)

	// 第二名成员共享同一房间的 UDP 服务；再加一个 UDP 服务用于验证 (flow_id, service_id) 隔离。
	udp2 := newService(t, "game-udp-2", "udp", 25565, 30002)
	callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: rf.fx.networkID, Service: udp2})
	rf.member.waitRoomEvent(2 * time.Second)
	bob.waitRoomEvent(2 * time.Second)

	// 两名成员使用相同的 flow_id=111：房主看到的 route_id 必须不同（不串流）。
	sendMemberUDP(t, rf.member, udpHdr(rf, 111, 1), []byte("from-alice"), 1200)
	sendMemberUDP(t, bob, udpHdr(rf, 111, 1), []byte("from-bob"), 1200)
	ha, ca := recvUDP(t, rf.fx.host, 2*time.Second)
	hb, cb := recvUDP(t, rf.fx.host, 2*time.Second)
	if ha.FlowID == hb.FlowID || ha.FlowID == 0 || hb.FlowID == 0 {
		t.Fatalf("route ids collide: alice=%d bob=%d", ha.FlowID, hb.FlowID)
	}
	routeByPayload := map[string]uint32{string(ca): ha.FlowID, string(cb): hb.FlowID}
	routeAlice, okA := routeByPayload["from-alice"]
	routeBob, okB := routeByPayload["from-bob"]
	if !okA || !okB {
		t.Fatalf("unexpected payloads: %q %q", ca, cb)
	}

	// 回程按 route_id 查表：各自只回到对应成员，flow_id 改回 111。
	hostReply(t, rf.fx.host, rf, routeAlice, []byte("to-alice"))
	hmA, cmA := recvUDP(t, rf.member, 2*time.Second)
	if hmA.FlowID != 111 || string(cmA) != "to-alice" {
		t.Fatalf("alice reply wrong: flow=%d chunk=%q", hmA.FlowID, cmA)
	}
	expectNoUDP(t, bob, 150*time.Millisecond)
	hostReply(t, rf.fx.host, rf, routeBob, []byte("to-bob"))
	hmB, cmB := recvUDP(t, bob, 2*time.Second)
	if hmB.FlowID != 111 || string(cmB) != "to-bob" {
		t.Fatalf("bob reply wrong: flow=%d chunk=%q", hmB.FlowID, cmB)
	}
	expectNoUDP(t, rf.member, 150*time.Millisecond)

	// 同一成员、相同 flow_id=111、不同 service_id → 独立路由；回程可区分 service_id。
	h := udpHdr(rf, 111, 2)
	h.ServiceID = udp2.ServiceID
	sendMemberUDP(t, rf.member, h, []byte("alice-udp2"), 1200)
	hd, cd := recvUDP(t, rf.fx.host, 2*time.Second)
	if hd.FlowID == 0 || hd.FlowID == 111 || hd.FlowID == routeAlice || hd.ServiceID != udp2.ServiceID || string(cd) != "alice-udp2" {
		t.Fatalf("second service route wrong: %+v chunk=%q", hd, cd)
	}
	hostReply(t, rf.fx.host, rf, hd.FlowID, []byte("reply-udp2")) // 注意：hostReply 使用 rf.udpSvc.ServiceID → 不匹配，应丢弃
	expectNoUDP(t, rf.member, 150*time.Millisecond)
	// 用正确的 service_id 回复才会送达成员，且 flow_id 改回 111。
	reply := protocol.DatagramHeader{FlowID: hd.FlowID, MsgID: 9001, FragIndex: 0, FragCount: 1, ServiceID: udp2.ServiceID, NetworkID: rf.fx.networkID}
	sendHostUDP(t, rf.fx.host, reply, []byte("reply-udp2-ok"), 1200)
	hmD, cmD := recvUDP(t, rf.member, 2*time.Second)
	if hmD.FlowID != 111 || hmD.ServiceID != udp2.ServiceID || string(cmD) != "reply-udp2-ok" {
		t.Fatalf("udp2 reply wrong: %+v chunk=%q", hmD, cmD)
	}

	// 房主回程头部不匹配（错误 service/network/未知 route_id）→ 静默丢弃。
	hostReply(t, rf.fx.host, rf, routeAlice, []byte("bad-svc")) // 发到 alice 的 route 但 service 是 udpSvc —— 对 alice 的 route(udpSvc) 这是匹配的
	// 先消费掉上面这条合法回复，再构造真正不匹配的。
	hmOK, cmOK := recvUDP(t, rf.member, 2*time.Second)
	if hmOK.FlowID != 111 || string(cmOK) != "bad-svc" {
		t.Fatalf("baseline reply wrong: %+v %q", hmOK, cmOK)
	}
	// 错误 service_id（routeAlice 属于 udpSvc，却标成 udp2）。
	bad := protocol.DatagramHeader{FlowID: routeAlice, MsgID: 1, FragIndex: 0, FragCount: 1, ServiceID: udp2.ServiceID, NetworkID: rf.fx.networkID}
	sendHostUDP(t, rf.fx.host, bad, []byte("wrong-service"), 1200)
	// 错误 network_id。
	bad = protocol.DatagramHeader{FlowID: routeAlice, MsgID: 2, FragIndex: 0, FragCount: 1, ServiceID: rf.udpSvc.ServiceID, NetworkID: newNetworkID(t)}
	sendHostUDP(t, rf.fx.host, bad, []byte("wrong-network"), 1200)
	// 未知 route_id。
	bad = protocol.DatagramHeader{FlowID: routeAlice + 99991, MsgID: 3, FragIndex: 0, FragCount: 1, ServiceID: rf.udpSvc.ServiceID, NetworkID: rf.fx.networkID}
	if bad.FlowID == routeBob || bad.FlowID == 0 || bad.FlowID == hd.FlowID {
		bad.FlowID++
	}
	sendHostUDP(t, rf.fx.host, bad, []byte("unknown-route"), 1200)
	expectNoUDP(t, rf.member, 200*time.Millisecond)
	expectNoUDP(t, bob, 150*time.Millisecond)
}

func TestUDPRelayDropsInvalid(t *testing.T) {
	env := newTestEnv(t, nil)
	rf := setupRelay(t, env)
	svc := rf.udpSvc.ServiceID
	netID := rf.fx.networkID
	h := udpHdr(rf, 500, 1)

	sendRaw := func(c *testClient, pkt []byte) {
		t.Helper()
		if err := c.conn.SendDatagram(pkt); err != nil {
			t.Fatalf("SendDatagram invalid packet: %v", err)
		}
	}

	// 1) 未认证连接发送数据报：一律丢弃。
	unauth := env.dial(t)
	unauth.hello()
	sendMemberUDP(t, unauth, h, []byte("unauth"), 1200)

	// 2) 成员发送的各种非法/越界数据报。
	sendMemberUDP(t, rf.member, protocol.DatagramHeader{FlowID: 501, MsgID: 1, ServiceID: svc, NetworkID: newNetworkID(t)}, []byte("wrong-network"), 1200)
	unknownSvc, _ := protocol.NewServiceID()
	sendMemberUDP(t, rf.member, protocol.DatagramHeader{FlowID: 502, MsgID: 1, ServiceID: unknownSvc, NetworkID: netID}, []byte("unknown-svc"), 1200)
	sendMemberUDP(t, rf.member, protocol.DatagramHeader{FlowID: 503, MsgID: 1, ServiceID: rf.tcpSvc.ServiceID, NetworkID: netID}, []byte("tcp-svc-via-udp"), 1200)

	good := rawDatagram(504, 1, 0, 1, svc, netID, []byte("bad"))
	variants := map[string][]byte{}
	mut := func(name string, f func(b []byte)) {
		v := append([]byte(nil), good...)
		f(v)
		variants[name] = v
	}
	mut("zero-flow", func(b []byte) { binary.BigEndian.PutUint32(b[4:8], 0) })
	mut("bad-version", func(b []byte) { b[0] = 2 })
	mut("bad-kind", func(b []byte) { b[1] = 2 })
	mut("nonzero-flags", func(b []byte) { b[2] = 1 })
	mut("nonzero-reserved", func(b []byte) { b[3] = 1 })
	mut("frag-index-ge-count", func(b []byte) { binary.BigEndian.PutUint16(b[12:14], 1); binary.BigEndian.PutUint16(b[14:16], 1) })
	mut("frag-count-zero", func(b []byte) { binary.BigEndian.PutUint16(b[14:16], 0) })
	mut("frag-count-too-large", func(b []byte) { binary.BigEndian.PutUint16(b[14:16], 100) })
	mut("zero-service", func(b []byte) {
		for i := 16; i < 24; i++ {
			b[i] = 0
		}
	})
	mut("zero-network", func(b []byte) {
		for i := 24; i < 40; i++ {
			b[i] = 0
		}
	})
	for name, pkt := range variants {
		if err := rf.member.conn.SendDatagram(pkt); err != nil {
			t.Fatalf("send variant %s: %v", name, err)
		}
	}
	// 短于 40 字节头。
	sendRaw(rf.member, []byte{1, 1, 0, 0, 0, 0, 0, 1})
	// 超过协议硬上限 1200 字节（1201 字节：有效头 + 1161 字节数据，QUIC 仍可承载）。
	over := rawDatagram(505, 1, 0, 1, svc, netID, bytes.Repeat([]byte{7}, protocol.MaxUDPChunkSize+1))
	sendRaw(rf.member, over)

	// 3) 房主发送未知 route_id：丢弃。
	hostBad := protocol.DatagramHeader{FlowID: 777777, MsgID: 1, FragIndex: 0, FragCount: 1, ServiceID: svc, NetworkID: netID}
	sendHostUDP(t, rf.fx.host, hostBad, []byte("host-unknown-route"), 1200)

	// 以上全部应被静默丢弃：房主与成员都收不到任何数据报。
	expectNoUDP(t, rf.fx.host, 250*time.Millisecond)
	expectNoUDP(t, rf.member, 150*time.Millisecond)

	// 之后一条合法数据报仍正常送达（证明连接未被畸形输入破坏，且上面确实全部被丢弃）。
	sendMemberUDP(t, rf.member, h, []byte("valid-after-drops"), 1200)
	gh, gc := recvUDP(t, rf.fx.host, 2*time.Second)
	if gh.FlowID == 0 || gh.FlowID == 500 || string(gc) != "valid-after-drops" {
		t.Fatalf("valid datagram after drops wrong: %+v chunk=%q", gh, gc)
	}
}

func TestUDPRelayConfiguredMaxDatagramSize(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxDatagramSize = 576 })
	rf := setupRelay(t, env)

	// 600 字节 > 配置的 576：即使头部合法也被丢弃。
	tooBig := rawDatagram(600, 1, 0, 1, rf.udpSvc.ServiceID, rf.fx.networkID, bytes.Repeat([]byte{1}, 560))
	if err := rf.member.conn.SendDatagram(tooBig); err != nil {
		t.Fatalf("send 600-byte datagram: %v", err)
	}
	expectNoUDP(t, rf.fx.host, 200*time.Millisecond)

	// 恰好 576 字节（头 40 + 536 数据）：合法并转发。
	payload := bytes.Repeat([]byte{2}, 576-protocol.DatagramHeaderSize)
	sendMemberUDP(t, rf.member, udpHdr(rf, 601, 1), payload, 576)
	gh, gc := recvUDP(t, rf.fx.host, 2*time.Second)
	if gh.FlowID == 0 || gh.FlowID == 601 || len(gc) != len(payload) || gc[0] != 2 {
		t.Fatalf("576-byte datagram wrong: %+v len=%d", gh, len(gc))
	}
	// 分片计数上限：chunk = 536，ceil(65507/536)=123；124 片不可能 → 丢弃。
	badFrag := rawDatagram(602, 1, 0, 124, rf.udpSvc.ServiceID, rf.fx.networkID, []byte("x"))
	if err := rf.member.conn.SendDatagram(badFrag); err != nil {
		t.Fatalf("send bad frag count: %v", err)
	}
	expectNoUDP(t, rf.fx.host, 200*time.Millisecond)
}

func TestUDPRelayLimitsAndRateLimits(t *testing.T) {
	t.Run("flows_per_conn_and_routes_per_host", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxUDPFlowsPerConn = 2
			cfg.Limits.MaxUDPRoutesPerHost = 3
		})
		rf, bob, _ := setupTwoMembers(t, env)

		// 同一成员 2 条活动 flow 正常。
		sendMemberUDP(t, rf.member, udpHdr(rf, 1, 0), []byte("a1"), 1200)
		ha1, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		sendMemberUDP(t, rf.member, udpHdr(rf, 2, 0), []byte("a2"), 1200)
		ha2, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		if ha1.FlowID == ha2.FlowID {
			t.Fatal("distinct flows share a route_id")
		}
		// 已有 flow 继续可用，不新建路由。
		sendMemberUDP(t, rf.member, udpHdr(rf, 1, 1), []byte("a1-again"), 1200)
		ha1b, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		if ha1b.FlowID != ha1.FlowID {
			t.Fatal("existing flow changed route_id")
		}
		// 第 3 条 flow 超过每连接上限 2 → 丢弃。
		sendMemberUDP(t, rf.member, udpHdr(rf, 3, 0), []byte("a3-over"), 1200)
		expectNoUDP(t, rf.fx.host, 200*time.Millisecond)

		// 房主连接路由上限 3：Alice 已占 2；Bob 的新 flow 可占第 3 条。
		sendMemberUDP(t, bob, udpHdr(rf, 1, 0), []byte("b1"), 1200)
		hb1, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		// Bob 的第 2 条 flow → 房主路由数已达 3 → 丢弃。
		sendMemberUDP(t, bob, udpHdr(rf, 2, 0), []byte("b2-over"), 1200)
		expectNoUDP(t, rf.fx.host, 200*time.Millisecond)

		// 房主可分别回复 Alice 与 Bob 的 route。
		hostReply(t, rf.fx.host, rf, ha1.FlowID, []byte("ra"))
		if hm, _ := recvUDP(t, rf.member, 2*time.Second); hm.FlowID != 1 {
			t.Fatalf("reply route mapping wrong: %+v", hm)
		}
		hostReply(t, rf.fx.host, rf, hb1.FlowID, []byte("rb"))
		if hm, _ := recvUDP(t, bob, 2*time.Second); hm.FlowID != 1 {
			t.Fatalf("bob reply route mapping wrong: %+v", hm)
		}
	})

	t.Run("datagrams_per_second_per_conn", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.DatagramsPerSecondPerConn = 3
			cfg.RateLimits.DatagramsPerSecondPerRoom = 10000
		})
		rf := setupRelay(t, env)
		for i := 0; i < 10; i++ {
			sendMemberUDP(t, rf.member, udpHdr(rf, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		// 令牌桶容量 3：仅前 3 条被转发，其余丢弃。
		for i := 0; i < 3; i++ {
			gh, _ := recvUDP(t, rf.fx.host, 2*time.Second)
			if gh.FlowID == 0 {
				t.Fatalf("datagram %d missing route id", i)
			}
		}
		expectNoUDP(t, rf.fx.host, 250*time.Millisecond)
		// 补充令牌后恢复转发。
		time.Sleep(1100 * time.Millisecond)
		sendMemberUDP(t, rf.member, udpHdr(rf, 1, 100), []byte("later"), 1200)
		if gh, gc := recvUDP(t, rf.fx.host, 2*time.Second); string(gc) != "later" || gh.FlowID == 0 {
			t.Fatalf("after refill datagram wrong: %+v %q", gh, gc)
		}
	})

	t.Run("datagrams_per_second_per_room", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.DatagramsPerSecondPerRoom = 4
			cfg.RateLimits.DatagramsPerSecondPerConn = 10000
		})
		rf, bob, _ := setupTwoMembers(t, env)
		for i := 0; i < 2; i++ {
			sendMemberUDP(t, rf.member, udpHdr(rf, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		time.Sleep(20 * time.Millisecond)
		for i := 0; i < 8; i++ {
			sendMemberUDP(t, bob, udpHdr(rf, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		// 房间桶容量 4：总计只应有 4 条到达房主。
		for i := 0; i < 4; i++ {
			recvUDP(t, rf.fx.host, 2*time.Second)
		}
		expectNoUDP(t, rf.fx.host, 250*time.Millisecond)
	})

	t.Run("relay_bytes_per_second_per_room_for_udp", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.RelayBytesPerSecondPerRoom = 500
			cfg.RateLimits.DatagramsPerSecondPerConn = 10000
			cfg.RateLimits.DatagramsPerSecondPerRoom = 10000
		})
		rf := setupRelay(t, env)
		// 每个数据报 100 字节（40 头 + 60 数据）：桶容量 500 → 只允许 5 条。
		for i := 0; i < 8; i++ {
			sendMemberUDP(t, rf.member, udpHdr(rf, 1, uint32(i)), bytes.Repeat([]byte{byte(i)}, 60), 1200)
		}
		for i := 0; i < 5; i++ {
			recvUDP(t, rf.fx.host, 2*time.Second)
		}
		expectNoUDP(t, rf.fx.host, 250*time.Millisecond)
	})
}

func TestUDPRelayIdleExpiryAndCleanup(t *testing.T) {
	t.Run("idle_expiry_with_clock", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)

		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 0), []byte("first"), 1200)
		h1, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		firstRoute := h1.FlowID

		// 活动刷新：30s 后再发一条（更新 lastActivity）。
		env.clock.Advance(30 * time.Second)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 1), []byte("refresh"), 1200)
		h2, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		if h2.FlowID != firstRoute {
			t.Fatalf("route changed before idle: %d vs %d", h2.FlowID, firstRoute)
		}
		// 再过 40s（累计 70s，但距上次活动仅 40s < 60s）：仍然有效，reap 不回收。
		env.clock.Advance(40 * time.Second)
		if n := env.srv.reapExpiredRoutes(); n != 0 {
			t.Fatalf("reap removed %d active routes too early", n)
		}
		hostReply(t, rf.fx.host, rf, firstRoute, []byte("still-alive"))
		if hm, cm := recvUDP(t, rf.member, 2*time.Second); hm.FlowID != 111 || string(cm) != "still-alive" {
			t.Fatalf("route expired too early: %+v %q", hm, cm)
		}

		// 再推进 61s（严格大于 60s 无流量）：路由被回收。
		env.clock.Advance(61 * time.Second)
		if n := env.srv.reapExpiredRoutes(); n != 1 {
			t.Fatalf("reap removed %d routes, want 1", n)
		}
		if rs, ms, hs, routes := env.relayCounts(); rs != 0 || ms != 0 || hs != 0 || routes != 0 {
			t.Fatalf("counts after reap not clean: %d/%d/%d/%d", rs, ms, hs, routes)
		}
		// 旧 route_id 的房主回复被丢弃。
		hostReply(t, rf.fx.host, rf, firstRoute, []byte("stale"))
		expectNoUDP(t, rf.member, 200*time.Millisecond)
		// 成员再次发送同一 flow_id：建立新路由（新 route_id）。
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 2), []byte("after-idle"), 1200)
		h3, c3 := recvUDP(t, rf.fx.host, 2*time.Second)
		if h3.FlowID == 0 || h3.FlowID == firstRoute || string(c3) != "after-idle" {
			t.Fatalf("new route after idle wrong: %+v %q", h3, c3)
		}
	})

	t.Run("host_disconnect_and_reconnect", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 0), []byte("before"), 1200)
		oldH, _ := recvUDP(t, rf.fx.host, 2*time.Second)

		// 房主断开：全部路由回收；成员发送被丢弃。
		_ = rf.fx.host.conn.CloseWithError(0, "host gone")
		rf.member.waitRoomEvent(2 * time.Second)
		eventually(t, 2*time.Second, func() bool {
			_, _, _, routes := env.relayCounts()
			return routes == 0
		})
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 1), []byte("host-offline"), 1200)
		expectNoUDP(t, rf.member, 100*time.Millisecond)

		// 新房主连接恢复房间后可立即中继；旧 route_id 不再有效。
		h2 := env.dial(t)
		sh := h2.hello()
		loginAfterHello(t, h2, env, sh.Nonce)
		openRoom(t, h2, rf.fx.networkID, "")
		rf.member.waitRoomEvent(2 * time.Second)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 2), []byte("after-reconnect"), 1200)
		newH, c := recvUDP(t, h2, 2*time.Second)
		if newH.FlowID == 0 || newH.FlowID == oldH.FlowID || string(c) != "after-reconnect" {
			t.Fatalf("route after host reconnect wrong: new=%d old=%d chunk=%q", newH.FlowID, oldH.FlowID, c)
		}
		// 新房主用旧 route_id 回复 → 丢弃；用新 route_id → 送达。
		hostReply(t, h2, rf, oldH.FlowID, []byte("old-route"))
		expectNoUDP(t, rf.member, 150*time.Millisecond)
		hostReply(t, h2, rf, newH.FlowID, []byte("new-route"))
		if hm, cm := recvUDP(t, rf.member, 2*time.Second); hm.FlowID != 111 || string(cm) != "new-route" {
			t.Fatalf("reply via new route wrong: %+v %q", hm, cm)
		}
	})

	t.Run("service_change_and_delete_reclaim_routes", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf := setupRelay(t, env)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 0), []byte("one"), 1200)
		oldH, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		hostReply(t, rf.fx.host, rf, oldH.FlowID, []byte("r1"))
		recvUDP(t, rf.member, 2*time.Second)

		// 修改 UDP 服务声明 → 旧路由回收。
		changed := rf.udpSvc
		changed.ExternalPort = 30077
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: rf.fx.networkID, Service: changed})
		rf.member.waitRoomEvent(2 * time.Second)
		eventually(t, 2*time.Second, func() bool {
			_, _, _, routes := env.relayCounts()
			return routes == 0
		})
		// 旧 route_id 的房主回复被丢弃；成员重新发送建立新路由并正常转发。
		hostReply(t, rf.fx.host, rf, oldH.FlowID, []byte("stale"))
		expectNoUDP(t, rf.member, 150*time.Millisecond)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 1), []byte("two"), 1200)
		newH, c2 := recvUDP(t, rf.fx.host, 2*time.Second)
		if newH.FlowID == 0 || newH.FlowID == oldH.FlowID || string(c2) != "two" {
			t.Fatalf("route after service change wrong: %+v %q", newH, c2)
		}

		// 删除 UDP 服务 → 路由回收，成员数据报被丢弃。
		callOK[protocol.RoomData](t, rf.fx.host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: rf.fx.networkID, ServiceID: rf.udpSvc.ServiceID})
		rf.member.waitRoomEvent(2 * time.Second)
		eventually(t, 2*time.Second, func() bool {
			_, _, _, routes := env.relayCounts()
			return routes == 0
		})
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 2), []byte("deleted"), 1200)
		expectNoUDP(t, rf.fx.host, 200*time.Millisecond)
	})

	t.Run("member_disconnect_reclaims_its_routes", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf, bob, _ := setupTwoMembers(t, env)
		sendMemberUDP(t, rf.member, udpHdr(rf, 111, 0), []byte("alice"), 1200)
		ha, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		sendMemberUDP(t, bob, udpHdr(rf, 111, 0), []byte("bob"), 1200)
		hb, _ := recvUDP(t, rf.fx.host, 2*time.Second)
		if ha.FlowID == hb.FlowID {
			t.Fatal("route ids collide")
		}
		// Bob 断开：其路由回收；房主对旧 route 的回复被丢弃；Alice 的路由不受影响。
		_ = bob.conn.CloseWithError(0, "bye")
		rf.fx.host.waitRoomEvent(2 * time.Second)
		rf.member.waitRoomEvent(2 * time.Second)
		eventually(t, 2*time.Second, func() bool {
			_, _, _, routes := env.relayCounts()
			return routes == 1
		})
		hostReply(t, rf.fx.host, rf, hb.FlowID, []byte("to-bob-stale"))
		expectNoUDP(t, rf.member, 120*time.Millisecond)
		hostReply(t, rf.fx.host, rf, ha.FlowID, []byte("to-alice"))
		if hm, cm := recvUDP(t, rf.member, 2*time.Second); hm.FlowID != 111 || string(cm) != "to-alice" {
			t.Fatalf("alice route affected by bob disconnect: %+v %q", hm, cm)
		}
	})
}
