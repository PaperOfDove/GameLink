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

// ---- 多所有者 UDP 中继测试辅助 ----

func sendUDP(t *testing.T, c *testClient, h protocol.DatagramHeader, payload []byte, maxSize int) {
	t.Helper()
	pkts, err := protocol.FragmentUDP(h, payload, maxSize)
	if err != nil {
		t.Fatalf("FragmentUDP: %v", err)
	}
	for _, p := range pkts {
		if err := c.conn.SendDatagram(p); err != nil {
			t.Fatalf("SendDatagram: %v", err)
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

func udpHdr(netID protocol.NetworkID, svc protocol.ServiceID, flowID, msgID uint32) protocol.DatagramHeader {
	return protocol.DatagramHeader{
		FlowID:    flowID,
		MsgID:     msgID,
		FragIndex: 0,
		FragCount: 1,
		ServiceID: svc,
		NetworkID: netID,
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

// ownerReply 让所有者用给定 route_id 回复：msg_id 固定 9000，单分片。
func ownerReply(t *testing.T, owner *testClient, netID protocol.NetworkID, svc protocol.ServiceID, routeID uint32, payload []byte) {
	t.Helper()
	h := protocol.DatagramHeader{FlowID: routeID, MsgID: 9000, FragIndex: 0, FragCount: 1, ServiceID: svc, NetworkID: netID}
	sendUDP(t, owner, h, payload, 1200)
}

// setupUDPFixture 在 relayFixture 基础上增加房主自有的 UDP 隧道（hostUDP）。
func setupUDPFixture(t *testing.T, env *testEnv) (rf *relayFixture, hostUDP protocol.ServiceID) {
	t.Helper()
	rf = setupRelayFixture(t, env)
	hostUDP = newServiceID(t)
	tunnelCreate(t, rf.host, rf.fx.networkID, hostUDP, "host-udp", "udp", 25572, 30010)
	return rf, hostUDP
}

func TestUDPRelayMultiOwnerBasic(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, hostUDP := setupUDPFixture(t, env)
	netID := rf.fx.networkID

	// ---- 请求者成员(玩家) → 管理员所有的 UDP 隧道 ----
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 5), []byte("ping-udp"), 1200)
	h1, chunk1 := recvUDP(t, rf.admin, 2*time.Second)
	if h1.FlowID == 0 || h1.FlowID == 111 {
		t.Fatalf("owner received flow_id=%d, want server-assigned route_id != 111", h1.FlowID)
	}
	routeID := h1.FlowID
	if h1.Version != protocol.DatagramVersion || h1.Kind != protocol.DatagramKindUDP || h1.Flags != 0 || h1.MsgID != 5 || h1.FragIndex != 0 || h1.FragCount != 1 {
		t.Fatalf("forwarded header altered: %+v", h1)
	}
	if h1.ServiceID != rf.adminUDP || h1.NetworkID != netID || string(chunk1) != "ping-udp" {
		t.Fatalf("forwarded payload/ids wrong: %+v chunk=%q", h1, chunk1)
	}
	// 管理员（所有者）用 route_id 回复：服务端改回请求者原始 flow_id，只送达该请求者。
	ownerReply(t, rf.admin, netID, rf.adminUDP, routeID, []byte("pong-udp"))
	hm, chunkM := recvUDP(t, rf.play, 2*time.Second)
	if hm.FlowID != 111 || hm.MsgID != 9000 || hm.FragIndex != 0 || hm.FragCount != 1 || hm.ServiceID != rf.adminUDP || hm.NetworkID != netID {
		t.Fatalf("requester reply header wrong: %+v", hm)
	}
	if string(chunkM) != "pong-udp" {
		t.Fatalf("requester reply payload wrong: %q", chunkM)
	}
	expectNoUDP(t, rf.guest, 150*time.Millisecond)

	// 同一 (flow_id, service_id) 的下一条消息复用同一 route_id；另一 flow_id 分配不同 route_id。
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 6), []byte("second-msg"), 1200)
	h2, chunk2 := recvUDP(t, rf.admin, 2*time.Second)
	if h2.FlowID != routeID || h2.MsgID != 6 || string(chunk2) != "second-msg" {
		t.Fatalf("same flow reuse wrong: %+v chunk=%q", h2, chunk2)
	}
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 222, 0), []byte("flow-222"), 1200)
	h3, _ := recvUDP(t, rf.admin, 2*time.Second)
	if h3.FlowID == routeID || h3.FlowID == 0 || h3.FlowID == 222 {
		t.Fatalf("new requester flow got route_id=%d (old=%d)", h3.FlowID, routeID)
	}
	route222 := h3.FlowID
	ownerReply(t, rf.admin, netID, rf.adminUDP, route222, []byte("reply-222"))
	hm2, c2 := recvUDP(t, rf.play, 2*time.Second)
	if hm2.FlowID != 222 || string(c2) != "reply-222" {
		t.Fatalf("reply for flow 222 mapped to flow %d chunk=%q", hm2.FlowID, c2)
	}

	// 多分片消息：每个分片被逐跳改写 flow_id，msg_id/分片序号/数据保持不变（服务端不重组）。
	big := make([]byte, 3000)
	for i := range big {
		big[i] = byte(i % 251)
	}
	pkts, err := protocol.FragmentUDP(udpHdr(netID, rf.adminUDP, 111, 7), big, 1200)
	if err != nil {
		t.Fatalf("FragmentUDP big: %v", err)
	}
	if len(pkts) != 3 {
		t.Fatalf("3000-byte payload should produce 3 fragments, got %d", len(pkts))
	}
	for _, p := range pkts {
		if err := rf.play.conn.SendDatagram(p); err != nil {
			t.Fatalf("send big fragment: %v", err)
		}
	}
	reassembled := make([]byte, len(big))
	for i := 0; i < len(pkts); i++ {
		fh, fc := recvUDP(t, rf.admin, 2*time.Second)
		if fh.FlowID != routeID || fh.MsgID != 7 || int(fh.FragCount) != 3 || int(fh.FragIndex) != i {
			t.Fatalf("fragment %d header wrong: %+v", i, fh)
		}
		off := int(fh.FragIndex) * protocol.MaxUDPChunkSize
		copy(reassembled[off:], fc)
	}
	if !bytes.Equal(reassembled, big) {
		t.Fatal("reassembled multi-fragment payload differs")
	}
	// 所有者侧也遵循同一分片规则回复多分片（逐跳改回请求者 flow_id）。
	ownerReply(t, rf.admin, netID, rf.adminUDP, routeID, big)
	re2 := make([]byte, len(big))
	for i := 0; i < 3; i++ {
		fh, fc := recvUDP(t, rf.play, 2*time.Second)
		if fh.FlowID != 111 || fh.MsgID != 9000 || fh.FragIndex != uint16(i) || fh.FragCount != 3 {
			t.Fatalf("owner reply fragment %d header wrong: %+v", i, fh)
		}
		copy(re2[i*protocol.MaxUDPChunkSize:], fc)
	}
	if !bytes.Equal(re2, big) {
		t.Fatal("reassembled owner reply differs")
	}

	// 零长度载荷：单分片、仅 40 字节头，合法并正常转发（双向）。
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 8), []byte{}, 1200)
	h0, c0 := recvUDP(t, rf.admin, 2*time.Second)
	if h0.FlowID != routeID || h0.FragCount != 1 || len(c0) != 0 {
		t.Fatalf("zero-length forward wrong: %+v chunk=%d", h0, len(c0))
	}
	ownerReply(t, rf.admin, netID, rf.adminUDP, routeID, []byte{})
	hm0, cm0 := recvUDP(t, rf.play, 2*time.Second)
	if hm0.FlowID != 111 || len(cm0) != 0 {
		t.Fatalf("zero-length reply wrong: %+v len=%d", hm0, len(cm0))
	}

	// 最大单包：载荷 1160 字节 → 数据报恰好 1200 字节。
	maxPayload := bytes.Repeat([]byte{0xAB}, protocol.MaxUDPChunkSize)
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 333, 1), maxPayload, 1200)
	hMax, cMax := recvUDP(t, rf.admin, 2*time.Second)
	if hMax.FlowID == 0 || len(cMax) != protocol.MaxUDPChunkSize {
		t.Fatalf("max datagram wrong: flow=%d chunk=%d", hMax.FlowID, len(cMax))
	}
	ownerReply(t, rf.admin, netID, rf.adminUDP, hMax.FlowID, maxPayload)
	hmMax, cmMax := recvUDP(t, rf.play, 2*time.Second)
	if hmMax.FlowID != 333 || !bytes.Equal(cmMax, maxPayload) {
		t.Fatalf("max datagram reply wrong: flow=%d len=%d", hmMax.FlowID, len(cmMax))
	}

	// ---- 访客(请求者) → 玩家所有的 UDP 隧道；玩家所有者用 route_id 回复 ----
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 7, 1), []byte("guest-to-player"), 1200)
	pg, cg := recvUDP(t, rf.play, 2*time.Second)
	if pg.FlowID == 0 || pg.FlowID == 7 || pg.ServiceID != rf.playerUDP || string(cg) != "guest-to-player" {
		t.Fatalf("guest→player tunnel forward wrong: %+v chunk=%q", pg, cg)
	}
	ownerReply(t, rf.play, netID, rf.playerUDP, pg.FlowID, []byte("player-to-guest"))
	gr, cgr := recvUDP(t, rf.guest, 2*time.Second)
	if gr.FlowID != 7 || string(cgr) != "player-to-guest" {
		t.Fatalf("player→guest reply wrong: %+v chunk=%q", gr, cgr)
	}

	// ---- 房主(请求者) → 玩家所有的 UDP 隧道（房主可作为成员隧道的请求者）----
	sendUDP(t, rf.host, udpHdr(netID, rf.playerUDP, 9, 1), []byte("host-to-player"), 1200)
	ph, ch := recvUDP(t, rf.play, 2*time.Second)
	if ph.FlowID == 0 || ph.FlowID == 9 || string(ch) != "host-to-player" {
		t.Fatalf("host→player tunnel forward wrong: %+v chunk=%q", ph, ch)
	}
	ownerReply(t, rf.play, netID, rf.playerUDP, ph.FlowID, []byte("player-to-host"))
	hr, chr := recvUDP(t, rf.host, 2*time.Second)
	if hr.FlowID != 9 || string(chr) != "player-to-host" {
		t.Fatalf("player→host reply wrong: %+v chunk=%q", hr, chr)
	}

	// ---- 玩家(请求者) → 房主所有的 UDP 隧道 ----
	sendUDP(t, rf.play, udpHdr(netID, hostUDP, 8, 1), []byte("player-to-hostudp"), 1200)
	p8, c8 := recvUDP(t, rf.host, 2*time.Second)
	if p8.FlowID == 0 || p8.FlowID == 8 || p8.ServiceID != hostUDP || string(c8) != "player-to-hostudp" {
		t.Fatalf("player→host-owned UDP tunnel wrong: %+v chunk=%q", p8, c8)
	}
	ownerReply(t, rf.host, netID, hostUDP, p8.FlowID, []byte("hostudp-to-player"))
	back, cback := recvUDP(t, rf.play, 2*time.Second)
	if back.FlowID != 8 || string(cback) != "hostudp-to-player" {
		t.Fatalf("host-owned UDP tunnel reply wrong: %+v chunk=%q", back, cback)
	}
}

func TestUDPRelayRouteIsolationAndOwnerRouting(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, hostUDP := setupUDPFixture(t, env)
	netID := rf.fx.networkID

	// 两名请求者使用相同的 flow_id=111 请求同一所有者(管理员)的同一 UDP 隧道：route_id 必须不同（不串流）。
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 1), []byte("from-player"), 1200)
	sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 111, 1), []byte("from-guest"), 1200)
	ha, ca := recvUDP(t, rf.admin, 2*time.Second)
	hb, cb := recvUDP(t, rf.admin, 2*time.Second)
	if ha.FlowID == hb.FlowID || ha.FlowID == 0 || hb.FlowID == 0 {
		t.Fatalf("route ids collide: player=%d guest=%d", ha.FlowID, hb.FlowID)
	}
	routeByPayload := map[string]uint32{string(ca): ha.FlowID, string(cb): hb.FlowID}
	routePlayer, okP := routeByPayload["from-player"]
	routeGuest, okG := routeByPayload["from-guest"]
	if !okP || !okG {
		t.Fatalf("unexpected forwarded payloads: %q %q", ca, cb)
	}
	// 回程按 route_id 查表：各自只回到对应请求者，flow_id 改回 111。
	ownerReply(t, rf.admin, netID, rf.adminUDP, routePlayer, []byte("to-player"))
	hmA, cmA := recvUDP(t, rf.play, 2*time.Second)
	if hmA.FlowID != 111 || string(cmA) != "to-player" {
		t.Fatalf("player reply wrong: flow=%d chunk=%q", hmA.FlowID, cmA)
	}
	expectNoUDP(t, rf.guest, 150*time.Millisecond)
	ownerReply(t, rf.admin, netID, rf.adminUDP, routeGuest, []byte("to-guest"))
	hmB, cmB := recvUDP(t, rf.guest, 2*time.Second)
	if hmB.FlowID != 111 || string(cmB) != "to-guest" {
		t.Fatalf("guest reply wrong: flow=%d chunk=%q", hmB.FlowID, cmB)
	}
	expectNoUDP(t, rf.play, 120*time.Millisecond)

	// 同一请求者、相同 flow_id=111、不同 service_id（不同所有者连接）→ 独立路由。
	sendUDP(t, rf.play, udpHdr(netID, hostUDP, 111, 2), []byte("player-to-hostudp"), 1200)
	hh, chh := recvUDP(t, rf.host, 2*time.Second)
	if hh.FlowID == 0 || hh.FlowID == 111 || hh.ServiceID != hostUDP || string(chh) != "player-to-hostudp" {
		t.Fatalf("second service route wrong: %+v chunk=%q", hh, chh)
	}
	// 所有者回程头部不匹配：错误 service_id / network_id / 未知 route_id → 静默丢弃。
	ownerReply(t, rf.admin, netID, hostUDP, routePlayer, []byte("wrong-service")) // 用 hostUDP 的 service_id 回复属于 adminUDP 的 route
	ownerReply(t, rf.host, netID, hostUDP, routeGuest, []byte("guest-route-not-on-host-conn"))
	ownerReply(t, rf.host, newNetworkID(t), hostUDP, hh.FlowID, []byte("wrong-network"))
	ownerReply(t, rf.host, netID, hostUDP, hh.FlowID+777777, []byte("unknown-route"))
	expectNoUDP(t, rf.play, 200*time.Millisecond)
	expectNoUDP(t, rf.guest, 100*time.Millisecond)
	// 正确 service_id 的回复才能送达，并改回 flow_id=111。
	ownerReply(t, rf.host, netID, hostUDP, hh.FlowID, []byte("host-reply-ok"))
	hmH, cmH := recvUDP(t, rf.play, 2*time.Second)
	if hmH.FlowID != 111 || hmH.ServiceID != hostUDP || string(cmH) != "host-reply-ok" {
		t.Fatalf("host-udp reply wrong: %+v chunk=%q", hmH, cmH)
	}

	// 自请求：所有者向自己的隧道发送数据报一律按所有者回复路径解释（flow_id 视为 route_id），无匹配路由即丢弃。
	ownerReply(t, rf.play, netID, rf.playerUDP, 111, []byte("self-request-owner-path"))
	expectNoUDP(t, rf.play, 150*time.Millisecond)
	expectNoUDP(t, rf.guest, 100*time.Millisecond)
	// 真正的所有者回复路径仍正常：访客先请求玩家隧道得到 route_id，玩家回显 route_id 才送达访客。
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 7, 1), []byte("guest-req"), 1200)
	pp, cp := recvUDP(t, rf.play, 2*time.Second)
	if pp.FlowID == 0 || pp.FlowID == 7 || string(cp) != "guest-req" {
		t.Fatalf("guest→player forward wrong: %+v %q", pp, cp)
	}
	ownerReply(t, rf.play, netID, rf.playerUDP, pp.FlowID, []byte("owner-reply"))
	gr, cgr := recvUDP(t, rf.guest, 2*time.Second)
	if gr.FlowID != 7 || string(cgr) != "owner-reply" {
		t.Fatalf("owner reply via route wrong: %+v %q", gr, cgr)
	}
}

func TestUDPRelayDropsInvalidAndUnauthorized(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, hostUDP := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	svc := rf.adminUDP

	sendRaw := func(c *testClient, pkt []byte) {
		t.Helper()
		if err := c.conn.SendDatagram(pkt); err != nil {
			t.Fatalf("SendDatagram invalid packet: %v", err)
		}
	}

	// 1) 未认证连接发送数据报：一律丢弃。
	unauth := env.dial(t)
	unauth.hello()
	sendUDP(t, unauth, udpHdr(netID, svc, 500, 1), []byte("unauth"), 1200)
	// 2) 请求者发送的不可路由/未授权数据报。
	sendUDP(t, rf.play, protocol.DatagramHeader{FlowID: 501, MsgID: 1, ServiceID: svc, NetworkID: newNetworkID(t)}, []byte("wrong-network"), 1200)
	sendUDP(t, rf.play, protocol.DatagramHeader{FlowID: 502, MsgID: 1, ServiceID: newServiceID(t), NetworkID: netID}, []byte("unknown-svc"), 1200)
	sendUDP(t, rf.play, protocol.DatagramHeader{FlowID: 503, MsgID: 1, ServiceID: rf.hostTCP, NetworkID: netID}, []byte("tcp-svc-via-udp"), 1200)
	// 房主发送未绑定网络 / 非 UDP 服务同样丢弃。
	sendUDP(t, rf.host, protocol.DatagramHeader{FlowID: 504, MsgID: 1, ServiceID: svc, NetworkID: newNetworkID(t)}, []byte("host-unbound-net"), 1200)
	sendUDP(t, rf.host, protocol.DatagramHeader{FlowID: 505, MsgID: 1, ServiceID: rf.hostTCP, NetworkID: netID}, []byte("host-tcp-svc"), 1200)

	good := rawDatagram(506, 1, 0, 1, svc, netID, []byte("bad"))
	variants := map[string][]byte{}
	mut := func(name string, f func(b []byte)) {
		v := append([]byte(nil), good...)
		f(v)
		variants[name] = v
	}
	mut("zero-flow", func(b []byte) { binary.BigEndian.PutUint32(b[4:8], 0) })
	mut("old-version-1", func(b []byte) { b[0] = 1 })
	mut("new-version-3", func(b []byte) { b[0] = 3 })
	mut("bad-kind", func(b []byte) { b[1] = 2 })
	mut("nonzero-flags", func(b []byte) { b[2] = 1 })
	mut("nonzero-reserved", func(b []byte) { b[3] = 1 })
	mut("frag-index-ge-count", func(b []byte) { binary.BigEndian.PutUint16(b[12:14], 1); binary.BigEndian.PutUint16(b[14:16], 1) })
	mut("frag-count-zero", func(b []byte) { binary.BigEndian.PutUint16(b[14:16], 0) })
	mut("frag-count-too-large", func(b []byte) { binary.BigEndian.PutUint16(b[14:16], 100) })
	variants["empty-chunk-multi-frag"] = rawDatagram(508, 1, 0, 2, svc, netID, nil)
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
		if err := rf.play.conn.SendDatagram(pkt); err != nil {
			t.Fatalf("send variant %s: %v", name, err)
		}
	}
	// 短于 40 字节头。
	sendRaw(rf.play, []byte{1, 1, 0, 0, 0, 0, 0, 1})
	// 超过协议硬上限 1200 字节（1201 字节：有效头 + 1161 字节数据，QUIC 仍可承载）。
	over := rawDatagram(507, 1, 0, 1, svc, netID, bytes.Repeat([]byte{7}, protocol.MaxUDPChunkSize+1))
	sendRaw(rf.play, over)

	// 3) 所有者发送未知 route_id（含其自有 hostUDP 隧道）：丢弃。
	ownerReply(t, rf.host, netID, hostUDP, 777777, []byte("host-unknown-route"))

	// 以上全部应被静默丢弃：管理员（所有者）与房主（所有者）都收不到任何数据报。
	expectNoUDP(t, rf.admin, 300*time.Millisecond)
	expectNoUDP(t, rf.host, 120*time.Millisecond)

	// 之后一条合法数据报仍正常送达（畸形输入不破坏连接/状态）。
	sendUDP(t, rf.play, udpHdr(netID, svc, 550, 1), []byte("valid-after-drops"), 1200)
	gh, gc := recvUDP(t, rf.admin, 2*time.Second)
	if gh.FlowID == 0 || gh.FlowID == 550 || string(gc) != "valid-after-drops" {
		t.Fatalf("valid datagram after drops wrong: %+v chunk=%q", gh, gc)
	}
	ownerReply(t, rf.admin, netID, svc, gh.FlowID, []byte("ok"))
	hm, cm := recvUDP(t, rf.play, 2*time.Second)
	if hm.FlowID != 550 || string(cm) != "ok" {
		t.Fatalf("valid reply after drops wrong: %+v %q", hm, cm)
	}
}

func TestUDPRelayConfiguredMaxDatagramSize(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxDatagramSize = 576 })
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	// 600 字节 > 配置的 576：即使头部合法也被丢弃。
	tooBig := rawDatagram(600, 1, 0, 1, rf.adminUDP, netID, bytes.Repeat([]byte{1}, 560))
	if err := rf.play.conn.SendDatagram(tooBig); err != nil {
		t.Fatalf("send 600-byte datagram: %v", err)
	}
	expectNoUDP(t, rf.admin, 200*time.Millisecond)
	// 恰好 576 字节（头 40 + 536 数据）：合法并转发。
	payload := bytes.Repeat([]byte{2}, 576-protocol.DatagramHeaderSize)
	sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 601, 1), payload, 576)
	gh, gc := recvUDP(t, rf.admin, 2*time.Second)
	if gh.FlowID == 0 || gh.FlowID == 601 || len(gc) != len(payload) || gc[0] != 2 {
		t.Fatalf("576-byte datagram wrong: %+v len=%d", gh, len(gc))
	}
	// 分片计数上限：chunk = 536，ceil(65507/536)=123；124 片不可能 → 丢弃。
	badFrag := rawDatagram(602, 1, 0, 124, rf.adminUDP, netID, []byte("x"))
	if err := rf.play.conn.SendDatagram(badFrag); err != nil {
		t.Fatalf("send bad frag count: %v", err)
	}
	expectNoUDP(t, rf.admin, 200*time.Millisecond)
}

func TestUDPRelayStatePriorityDrops(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID

	// 5) 访客保留（所有者降为访客）→ 丢弃：请求者发出后无回复，所有者保留隧道也收不到。
	sendUDP(t, rf.guest, udpHdr(netID, rf.dgRetainedUDP, 1, 1), []byte("to-retained"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	expectNoUDP(t, rf.dg, 100*time.Millisecond)

	// 6) 锁定 → 丢弃；解锁后恢复。
	tunnelLock(t, rf.admin, netID, rf.playerUDP)
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 2, 1), []byte("to-locked"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	expectNoUDP(t, rf.play, 100*time.Millisecond)
	env.clock.Advance(time.Second)
	tunnelUnlock(t, rf.admin, netID, rf.playerUDP)

	// 8) 所有者停用 → 丢弃；重新启用后恢复。
	tunnelSetEnabled(t, rf.play, netID, rf.playerUDP, false)
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 3, 1), []byte("to-disabled"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	expectNoUDP(t, rf.play, 100*time.Millisecond)
	env.clock.Advance(time.Second)
	tunnelSetEnabled(t, rf.play, netID, rf.playerUDP, true)
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 4, 1), []byte("back-enabled"), 1200)
	pp, cp := recvUDP(t, rf.play, 2*time.Second)
	if pp.FlowID == 0 || pp.FlowID == 4 || string(cp) != "back-enabled" {
		t.Fatalf("enabled player UDP tunnel forward wrong: %+v %q", pp, cp)
	}
	ownerReply(t, rf.play, netID, rf.playerUDP, pp.FlowID, []byte("ok"))
	if gr, cgr := recvUDP(t, rf.guest, 2*time.Second); gr.FlowID != 4 || string(cgr) != "ok" {
		t.Fatalf("enabled player UDP tunnel reply wrong: %+v %q", gr, cgr)
	}

	// 7) 玩家配额禁用：新管理员建 3 条 UDP 隧道后降为玩家 → 最旧 quota_disabled 丢弃；最新 2 条可用。
	qC, _, qID := rf.fx.addMember(t, "udp-quota-admin", "UQAdminPC", "UDP配额管理员", protocol.RoleAdmin)
	u1, u2, u3 := newServiceID(t), newServiceID(t), newServiceID(t)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, u1, "uq-old", "udp", 26601, 31601)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, u2, "uq-mid", "udp", 26602, 31602)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, u3, "uq-new", "udp", 26603, 31603)
	qSt := setRole(t, rf.host, netID, qID, protocol.RolePlayer)
	if tun := mustTunnel(t, qSt, u1); !tun.QuotaDisabled {
		t.Fatalf("u1 should be quota-disabled: %+v", *tun)
	}
	sendUDP(t, rf.guest, udpHdr(netID, u1, 5, 1), []byte("to-quota-disabled"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	expectNoUDP(t, qC, 100*time.Millisecond)
	sendUDP(t, rf.guest, udpHdr(netID, u2, 6, 1), []byte("to-exempt"), 1200)
	qu, cu := recvUDP(t, qC, 2*time.Second)
	if qu.FlowID == 0 || qu.FlowID == 6 || qu.ServiceID != u2 || string(cu) != "to-exempt" {
		t.Fatalf("exempt quota UDP tunnel forward wrong: %+v %q", qu, cu)
	}
	ownerReply(t, qC, netID, u2, qu.FlowID, []byte("exempt-reply"))
	if gr, cgr := recvUDP(t, rf.guest, 2*time.Second); gr.FlowID != 6 || string(cgr) != "exempt-reply" {
		t.Fatalf("exempt quota UDP tunnel reply wrong: %+v %q", gr, cgr)
	}

	// 9) 所有者离线：玩家所有者断开后其 UDP 隧道丢弃（在线成员的隧道仍可用）。
	_ = rf.play.conn.CloseWithError(0, "player owner offline")
	waitMemberOffline(t, rf.host, rf.playerID)
	sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 7, 1), []byte("owner-offline"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	// 管理员隧道仍可用。
	sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 8, 1), []byte("admin-still"), 1200)
	au, cu2 := recvUDP(t, rf.admin, 2*time.Second)
	if au.FlowID == 0 || au.FlowID == 8 || string(cu2) != "admin-still" {
		t.Fatalf("admin UDP tunnel while player offline wrong: %+v %q", au, cu2)
	}
	ownerReply(t, rf.admin, netID, rf.adminUDP, au.FlowID, []byte("admin-reply"))
	if gr, cgr := recvUDP(t, rf.guest, 2*time.Second); gr.FlowID != 8 || string(cgr) != "admin-reply" {
		t.Fatalf("admin UDP reply while player offline wrong: %+v %q", gr, cgr)
	}
}

func TestUDPRelayHostOfflineMemberTunnelsRemain(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, hostUDP := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	// 先确认正常转发到房主隧道与成员隧道。
	sendUDP(t, rf.guest, udpHdr(netID, hostUDP, 1, 1), []byte("before"), 1200)
	if h, c := recvUDP(t, rf.host, 2*time.Second); h.FlowID == 0 || string(c) != "before" {
		t.Fatalf("host UDP tunnel before offline wrong: %+v %q", h, c)
	}
	// 房主断开。
	_ = rf.host.conn.CloseWithError(0, "host offline")
	deadline := time.Now().Add(3 * time.Second)
	for {
		ev := rf.admin.waitNetworkEventAtLeast(1, 2*time.Second)
		if !ev.Host.Online {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("member did not observe host offline")
		}
	}
	// 房主自有 UDP 隧道不可用（丢弃）；成员自有 UDP 隧道保持可用（多所有者）。
	sendUDP(t, rf.guest, udpHdr(netID, hostUDP, 2, 1), []byte("host-offline"), 1200)
	expectNoUDP(t, rf.guest, 200*time.Millisecond)
	sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 3, 1), []byte("member-online"), 1200)
	au, cu := recvUDP(t, rf.admin, 2*time.Second)
	if au.FlowID == 0 || au.FlowID == 3 || string(cu) != "member-online" {
		t.Fatalf("member UDP tunnel while host offline wrong: %+v %q", au, cu)
	}
	ownerReply(t, rf.admin, netID, rf.adminUDP, au.FlowID, []byte("member-reply"))
	if gr, cgr := recvUDP(t, rf.guest, 2*time.Second); gr.FlowID != 3 || string(cgr) != "member-reply" {
		t.Fatalf("member UDP reply while host offline wrong: %+v %q", gr, cgr)
	}
	// 房主重连 NETWORK_OPEN：房主 UDP 隧道恢复可用（新 route_id），成员隧道不受影响。
	host2 := newHostClient(t, env)
	openNetwork(t, host2, netID, "HostPC", "房主", "")
	sendUDP(t, rf.guest, udpHdr(netID, hostUDP, 4, 1), []byte("after-reconnect"), 1200)
	hn, ch := recvUDP(t, host2, 2*time.Second)
	if hn.FlowID == 0 || hn.FlowID == 4 || string(ch) != "after-reconnect" {
		t.Fatalf("host UDP tunnel after reconnect wrong: %+v %q", hn, ch)
	}
	ownerReply(t, host2, netID, hostUDP, hn.FlowID, []byte("host2-reply"))
	if gr, cgr := recvUDP(t, rf.guest, 2*time.Second); gr.FlowID != 4 || string(cgr) != "host2-reply" {
		t.Fatalf("host UDP reply after reconnect wrong: %+v %q", gr, cgr)
	}
}

func TestUDPRelayLimitsAndRateLimits(t *testing.T) {
	t.Run("flows_per_conn_and_routes_per_owner", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxUDPFlowsPerConn = 2
			cfg.Limits.MaxUDPRoutesPerOwner = 3
		})
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 同一请求者 2 条活动 flow 正常（所有者=管理员连接）。
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, 0), []byte("a1"), 1000)
		env.clock.Advance(time.Second) // 分离 1 秒发送，避免单连接数据报速率桶（默认 1000/s）干扰
		ha1, _ := recvUDP(t, rf.admin, 2*time.Second)
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 2, 0), []byte("a2"), 1000)
		ha2, _ := recvUDP(t, rf.admin, 2*time.Second)
		if ha1.FlowID == ha2.FlowID {
			t.Fatal("distinct flows share a route_id")
		}
		// 已有 flow 继续可用，不新建路由。
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, 1), []byte("a1-again"), 1000)
		ha1b, _ := recvUDP(t, rf.admin, 2*time.Second)
		if ha1b.FlowID != ha1.FlowID {
			t.Fatal("existing flow changed route_id")
		}
		// 第 3 条 flow 超过每连接上限 2 → 丢弃。
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 3, 0), []byte("a3-over"), 1000)
		expectNoUDP(t, rf.admin, 200*time.Millisecond)
		// 所有者连接路由上限 3：玩家已占 2；访客的新 flow 占第 3 条。
		sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 1, 0), []byte("b1"), 1000)
		hb1, _ := recvUDP(t, rf.admin, 2*time.Second)
		// 访客的第 2 条 flow → 管理员路由数已达 3 → 丢弃。
		sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 2, 0), []byte("b2-over"), 1000)
		expectNoUDP(t, rf.admin, 200*time.Millisecond)
		// 分别回复玩家的 route 与访客的 route，只送达对应请求者且改回其原始 flow_id。
		ownerReply(t, rf.admin, netID, rf.adminUDP, ha1.FlowID, []byte("ra"))
		if hm, cm := recvUDP(t, rf.play, 2*time.Second); hm.FlowID != 1 || string(cm) != "ra" {
			t.Fatalf("player reply wrong: %+v %q", hm, cm)
		}
		ownerReply(t, rf.admin, netID, rf.adminUDP, hb1.FlowID, []byte("rb"))
		if hm, cm := recvUDP(t, rf.guest, 2*time.Second); hm.FlowID != 1 || string(cm) != "rb" {
			t.Fatalf("guest reply wrong: %+v %q", hm, cm)
		}
	})

	t.Run("datagrams_per_second_per_conn", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.DatagramsPerSecondPerConn = 3
			cfg.RateLimits.DatagramsPerSecondPerNetwork = 10000
		})
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		for i := 0; i < 10; i++ {
			sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		// 令牌桶容量 3：仅前 3 条被转发，其余丢弃。
		for i := 0; i < 3; i++ {
			gh, gc := recvUDP(t, rf.admin, 2*time.Second)
			if gh.FlowID == 0 || len(gc) != 1 {
				t.Fatalf("datagram %d missing route id/chunk: %+v len=%d", i, gh, len(gc))
			}
		}
		expectNoUDP(t, rf.admin, 250*time.Millisecond)
		// 补充令牌后恢复转发。
		time.Sleep(1100 * time.Millisecond)
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, 100), []byte("later"), 1200)
		if gh, gc := recvUDP(t, rf.admin, 2*time.Second); string(gc) != "later" || gh.FlowID == 0 {
			t.Fatalf("after refill datagram wrong: %+v %q", gh, gc)
		}
	})

	t.Run("datagrams_per_second_per_network", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.DatagramsPerSecondPerNetwork = 4
			cfg.RateLimits.DatagramsPerSecondPerConn = 10000
		})
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 网络数据报桶容量 4（所有请求者/所有者合计）：玩家 2 条 + 访客 8 条 → 仅 4 条到达管理员。
		for i := 0; i < 2; i++ {
			sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		time.Sleep(20 * time.Millisecond)
		for i := 0; i < 8; i++ {
			sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 1, uint32(i)), []byte{byte(i)}, 1200)
		}
		for i := 0; i < 4; i++ {
			_, _ = recvUDP(t, rf.admin, 2*time.Second)
		}
		expectNoUDP(t, rf.admin, 250*time.Millisecond)
	})

	t.Run("relay_bytes_per_second_per_network_for_udp", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.RelayBytesPerSecondPerNetwork = 500
			cfg.RateLimits.DatagramsPerSecondPerConn = 10000
			cfg.RateLimits.DatagramsPerSecondPerNetwork = 10000
		})
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 每个数据报 100 字节（40 头 + 60 数据）：网络字节桶容量 500 → 只允许 5 条（TCP+UDP 合计）。
		for i := 0; i < 8; i++ {
			sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 1, uint32(i)), bytes.Repeat([]byte{byte(i)}, 60), 1200)
		}
		for i := 0; i < 5; i++ {
			_, _ = recvUDP(t, rf.admin, 2*time.Second)
		}
		expectNoUDP(t, rf.admin, 250*time.Millisecond)
	})
}

func TestUDPRelayIdleExpiryAndCleanup(t *testing.T) {
	t.Run("idle_expiry_with_clock", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 0), []byte("first"), 1200)
		h1, _ := recvUDP(t, rf.admin, 2*time.Second)
		firstRoute := h1.FlowID

		// 活动刷新：30s 后再发一条（刷新双方 lastActivity）。
		env.clock.Advance(30 * time.Second)
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 1), []byte("refresh"), 1200)
		h2, _ := recvUDP(t, rf.admin, 2*time.Second)
		if h2.FlowID != firstRoute {
			t.Fatalf("route changed before idle: %d vs %d", h2.FlowID, firstRoute)
		}
		// 再过 40s（距上次活动仅 40s < 60s）：仍然有效，reap 不回收；所有者回复成功（回程也刷新活动时间）。
		env.clock.Advance(40 * time.Second)
		if n := env.srv.reapExpiredRoutes(); n != 0 {
			t.Fatalf("reap removed %d active routes too early", n)
		}
		ownerReply(t, rf.admin, netID, rf.adminUDP, firstRoute, []byte("still-alive"))
		if hm, cm := recvUDP(t, rf.play, 2*time.Second); hm.FlowID != 111 || string(cm) != "still-alive" {
			t.Fatalf("route expired too early: %+v %q", hm, cm)
		}
		// 再推进 61s（严格大于 60s 无流量）：路由被回收。
		env.clock.Advance(61 * time.Second)
		if n := env.srv.reapExpiredRoutes(); n != 1 {
			t.Fatalf("reap removed %d routes, want 1", n)
		}
		if ns, cs, routes := env.relayCounts(); ns != 0 || cs != 0 || routes != 0 {
			t.Fatalf("counts after reap not clean: %d/%d/%d", ns, cs, routes)
		}
		// 旧 route_id 的所有者回复被丢弃。
		ownerReply(t, rf.admin, netID, rf.adminUDP, firstRoute, []byte("stale"))
		expectNoUDP(t, rf.play, 200*time.Millisecond)
		// 请求者再次发送同一 flow_id：建立新路由（新 route_id）。
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 2), []byte("after-idle"), 1200)
		h3, c3 := recvUDP(t, rf.admin, 2*time.Second)
		if h3.FlowID == 0 || h3.FlowID == firstRoute || string(c3) != "after-idle" {
			t.Fatalf("new route after idle wrong: %+v %q", h3, c3)
		}
	})

	t.Run("tunnel_changes_reclaim_routes", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 建立访客→玩家隧道(guestRetained? 否：playerUDP 属于玩家且非配额) 的活动路由。
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 0), []byte("one"), 1200)
		r0, c0 := recvUDP(t, rf.play, 2*time.Second)
		if r0.FlowID == 0 || string(c0) != "one" {
			t.Fatalf("initial route wrong: %+v %q", r0, c0)
		}
		ownerReply(t, rf.play, netID, rf.playerUDP, r0.FlowID, []byte("r1"))
		if hm, cm := recvUDP(t, rf.guest, 2*time.Second); hm.FlowID != 111 || string(cm) != "r1" {
			t.Fatalf("initial reply wrong: %+v %q", hm, cm)
		}
		// 参数变更（external_port 变）→ 旧路由回收；旧 route_id 回复被丢弃；重新发送建立新路由。
		env.clock.Advance(time.Second)
		callOK[protocol.NetworkData](t, rf.play, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: rf.playerUDP, Name: "player-udp-v2", Protocol: "udp", LocalPort: 25569, ExternalPort: 30044})
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 0 })
		ownerReply(t, rf.play, netID, rf.playerUDP, r0.FlowID, []byte("stale"))
		expectNoUDP(t, rf.guest, 150*time.Millisecond)
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 1), []byte("two"), 1200)
		r1, c1 := recvUDP(t, rf.play, 2*time.Second)
		if r1.FlowID == 0 || r1.FlowID == r0.FlowID || string(c1) != "two" {
			t.Fatalf("route after param change wrong: new=%d old=%d chunk=%q", r1.FlowID, r0.FlowID, c1)
		}
		// 所有者停用 → 路由回收，请求者发送丢弃；重新启用 → 新路由可用。
		tunnelSetEnabled(t, rf.play, netID, rf.playerUDP, false)
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 0 })
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 2), []byte("disabled"), 1200)
		expectNoUDP(t, rf.guest, 200*time.Millisecond)
		expectNoUDP(t, rf.play, 100*time.Millisecond)
		tunnelSetEnabled(t, rf.play, netID, rf.playerUDP, true)
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 3), []byte("reenabled"), 1200)
		r2, c2 := recvUDP(t, rf.play, 2*time.Second)
		if r2.FlowID == 0 || string(c2) != "reenabled" {
			t.Fatalf("route after re-enable wrong: %+v %q", r2, c2)
		}
		// 锁定 → 路由回收，发送丢弃；解锁后新路由可用。
		tunnelLock(t, rf.admin, netID, rf.playerUDP)
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 0 })
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 4), []byte("locked"), 1200)
		expectNoUDP(t, rf.guest, 200*time.Millisecond)
		expectNoUDP(t, rf.play, 100*time.Millisecond)
		tunnelUnlock(t, rf.admin, netID, rf.playerUDP)
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 5), []byte("unlocked"), 1200)
		r3, c3 := recvUDP(t, rf.play, 2*time.Second)
		if r3.FlowID == 0 || string(c3) != "unlocked" {
			t.Fatalf("route after unlock wrong: %+v %q", r3, c3)
		}
		// 删除隧道 → 路由回收，请求者发送丢弃。
		tunnelDelete(t, rf.play, netID, rf.playerUDP)
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 0 })
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 111, 6), []byte("deleted"), 1200)
		expectNoUDP(t, rf.guest, 200*time.Millisecond)
	})

	t.Run("member_disconnect_reclaims_requester_routes", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 玩家与访客各向管理员 UDP 隧道发送（各 1 条路由）。
		sendUDP(t, rf.play, udpHdr(netID, rf.adminUDP, 111, 0), []byte("player"), 1200)
		ha, _ := recvUDP(t, rf.admin, 2*time.Second)
		sendUDP(t, rf.guest, udpHdr(netID, rf.adminUDP, 111, 0), []byte("guest"), 1200)
		hb, _ := recvUDP(t, rf.admin, 2*time.Second)
		if ha.FlowID == hb.FlowID || ha.FlowID == 0 || hb.FlowID == 0 {
			t.Fatalf("route ids collide: %d %d", ha.FlowID, hb.FlowID)
		}
		// 访客断开：其路由回收；管理员对旧 route 的回复被丢弃；玩家路由不受影响。
		_ = rf.guest.conn.CloseWithError(0, "guest gone")
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 1 })
		ownerReply(t, rf.admin, netID, rf.adminUDP, hb.FlowID, []byte("to-guest-stale"))
		expectNoUDP(t, rf.play, 150*time.Millisecond)
		ownerReply(t, rf.admin, netID, rf.adminUDP, ha.FlowID, []byte("to-player"))
		if hm, cm := recvUDP(t, rf.play, 2*time.Second); hm.FlowID != 111 || string(cm) != "to-player" {
			t.Fatalf("player route affected by guest disconnect: %+v %q", hm, cm)
		}
	})

	t.Run("member_disconnect_and_resume_takeover_reclaim_owner_routes", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rf, _ := setupUDPFixture(t, env)
		netID := rf.fx.networkID
		// 访客→玩家隧道建立路由（玩家为所有者）。
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 9, 0), []byte("before-takeover"), 1200)
		r0, c0 := recvUDP(t, rf.play, 2*time.Second)
		if r0.FlowID == 0 || string(c0) != "before-takeover" {
			t.Fatalf("initial owner route wrong: %+v %q", r0, c0)
		}
		// 同一成员新连接 MEMBER_RESUME 接管：旧连接的路由表回收；新连接成为所有者绑定。
		env.clock.Advance(time.Second)
		play2 := env.dial(t)
		play2.resume(netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
		rf.play.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		eventually(t, 2*time.Second, func() bool { _, _, n := env.relayCounts(); return n == 0 })
		// 新所有者用旧 route_id 回复 → 无匹配路由 → 丢弃。
		ownerReply(t, play2, netID, rf.playerUDP, r0.FlowID, []byte("old-route"))
		expectNoUDP(t, rf.guest, 150*time.Millisecond)
		// 访客再次发送同一 flow_id → 路由到新所有者连接（新 route_id）；新所有者回复送达。
		sendUDP(t, rf.guest, udpHdr(netID, rf.playerUDP, 9, 1), []byte("after-takeover"), 1200)
		r1, c1 := recvUDP(t, play2, 2*time.Second)
		if r1.FlowID == 0 || r1.FlowID == r0.FlowID || string(c1) != "after-takeover" {
			t.Fatalf("route after owner takeover wrong: new=%d old=%d chunk=%q", r1.FlowID, r0.FlowID, c1)
		}
		ownerReply(t, play2, netID, rf.playerUDP, r1.FlowID, []byte("reply-from-new-owner"))
		if hm, cm := recvUDP(t, rf.guest, 2*time.Second); hm.FlowID != 9 || string(cm) != "reply-from-new-owner" {
			t.Fatalf("reply from new owner wrong: %+v %q", hm, cm)
		}
	})
}
