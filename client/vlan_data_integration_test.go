package client

import (
	"bytes"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// 真实服务端 + 多客户端覆盖层数据面集成：单播/广播/组播扇出、发送者不回显、组播/广播仅同房间、
// 无出口网关与无效目的丢弃、客户端源/格式校验、限流之外的无损收发与统计。
func TestVLANDataPlaneUnicastBroadcastMulticastAndFiltering(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player, guest := vc.host, vc.admin, vc.player, vc.guest
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "R1", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110"})
	if err != nil {
		t.Fatalf("create R1: %v", err)
	}
	roomR1 := vs.Rooms[0].RoomID.String()
	waitVLANStatus(t, admin.mgr, nid, vlanTestTimeout, "admin sees R1", func(vs VLANStatus) bool { return len(vs.Rooms) == 1 })
	waitVLANStatus(t, player.mgr, nid, vlanTestTimeout, "player sees R1", func(vs VLANStatus) bool { return len(vs.Rooms) == 1 })

	// 房主/管理员/玩家加入 R1 自动池：依次 .10/.11/.12；访客不加入（只读）。
	hvs, err := h.mgr.JoinVLANAuto(ctx, nid, roomR1)
	if err != nil || hvs.MyLease == nil || hvs.MyLease.IP != "10.42.0.10" {
		t.Fatalf("host join R1: lease=%+v err=%v", hvs.MyLease, err)
	}
	avs, err := admin.mgr.JoinVLANAuto(ctx, nid, roomR1)
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.0.11" {
		t.Fatalf("admin join R1: lease=%+v err=%v", avs.MyLease, err)
	}
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, roomR1)
	if err != nil || pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.12" {
		t.Fatalf("player join R1: lease=%+v err=%v", pvs.MyLease, err)
	}
	waitVLANActive(t, h.mgr, nid)
	waitVLANActive(t, admin.mgr, nid)
	waitVLANActive(t, player.mgr, nid)

	hc := newVLANCollector(t, h.mgr)
	ac := newVLANCollector(t, admin.mgr)
	pc := newVLANCollector(t, player.mgr)
	gc := newVLANCollector(t, guest.mgr)

	// 1) 单播 H(.10) → A(.11)：仅管理员收到且字节/元数据完全一致；玩家/房主/访客不收到。
	uni := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("unicast-h-to-a"))
	if err := h.mgr.SendVLANPacket(nid, uni); err != nil {
		t.Fatalf("host send unicast: %v", err)
	}
	got := ac.waitExact(t, vlanTestTimeout, uni, "admin receives unicast")
	if got.NetworkID != nid || got.RoomID != roomR1 || got.SrcIP != "10.42.0.10" || got.DstIP != "10.42.0.11" || len(got.Packet) != len(uni) {
		t.Fatalf("unicast VLANPacket metadata wrong: %+v", got)
	}
	pc.assertNoExact(t, 120*time.Millisecond, uni, "unicast must not reach player")
	hc.assertNoExact(t, 20*time.Millisecond, uni, "sender must not receive own unicast")
	gc.assertNoExact(t, 20*time.Millisecond, uni, "guest without lease must not receive")

	// 2) 分片：1320 字节（2 片）与 1500 字节（2 片）单播均完整重组；反向 A→H 单播正常。
	large := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", bytes.Repeat([]byte{0x11}, 1300))
	if err := h.mgr.SendVLANPacket(nid, large); err != nil {
		t.Fatalf("host send 1320-byte packet: %v", err)
	}
	ac.waitExact(t, vlanTestTimeout, large, "admin receives 1320-byte reassembled packet")
	maxPkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", bytes.Repeat([]byte{0x22}, 1480))
	if len(maxPkt) != protocol.MaxVLANIPv4PacketSize {
		t.Fatalf("test max packet len = %d", len(maxPkt))
	}
	if err := h.mgr.SendVLANPacket(nid, maxPkt); err != nil {
		t.Fatalf("host send 1500-byte packet: %v", err)
	}
	ac.waitExact(t, vlanTestTimeout, maxPkt, "admin receives 1500-byte reassembled packet")
	back := makeTestIPv4(t, "10.42.0.11", "10.42.0.10", []byte("unicast-a-to-h"))
	if err := admin.mgr.SendVLANPacket(nid, back); err != nil {
		t.Fatalf("admin send unicast to host: %v", err)
	}
	hc.waitExact(t, vlanTestTimeout, back, "host receives unicast from admin")
	pc.assertNoExact(t, 20*time.Millisecond, large, "large unicast must not reach player")
	pc.assertNoExact(t, 20*time.Millisecond, maxPkt, "max packet unicast must not reach player")

	// 3) 子网定向广播 10.42.0.255：同房间其他两人都收到，发送者不回显，访客不收到。
	bcast := makeTestIPv4(t, "10.42.0.10", "10.42.0.255", []byte("subnet-broadcast"))
	if err := h.mgr.SendVLANPacket(nid, bcast); err != nil {
		t.Fatalf("host send subnet broadcast: %v", err)
	}
	ac.waitExact(t, vlanTestTimeout, bcast, "admin receives subnet broadcast")
	pc.waitExact(t, vlanTestTimeout, bcast, "player receives subnet broadcast")
	hc.assertNoExact(t, 80*time.Millisecond, bcast, "sender must not receive own subnet broadcast")
	gc.assertNoExact(t, 20*time.Millisecond, bcast, "guest must not receive subnet broadcast")
	// 定向广播 10.42.0.255 与受限广播不是同一地址；10.42.0.255 不会被当作单播。
	// 4) 受限广播 255.255.255.255。
	limited := makeTestIPv4(t, "10.42.0.11", "255.255.255.255", []byte("limited-broadcast"))
	if err := admin.mgr.SendVLANPacket(nid, limited); err != nil {
		t.Fatalf("admin send limited broadcast: %v", err)
	}
	hc.waitExact(t, vlanTestTimeout, limited, "host receives limited broadcast")
	pc.waitExact(t, vlanTestTimeout, limited, "player receives limited broadcast")
	ac.assertNoExact(t, 80*time.Millisecond, limited, "sender must not receive own limited broadcast")

	// 5) IPv4 组播 224.0.0.0/4（mDNS 224.0.0.251、SSDP 239.255.255.250）：同房间扇出，仅其他成员。
	for _, dst := range []string{"224.0.0.251", "239.255.255.250", "224.0.0.1"} {
		mcast := makeTestIPv4(t, "10.42.0.12", dst, []byte("multicast-"+dst))
		if err := player.mgr.SendVLANPacket(nid, mcast); err != nil {
			t.Fatalf("player send multicast %s: %v", dst, err)
		}
		hc.waitExact(t, vlanTestTimeout, mcast, "host receives multicast "+dst)
		ac.waitExact(t, vlanTestTimeout, mcast, "admin receives multicast "+dst)
		pc.assertNoExact(t, 60*time.Millisecond, mcast, "sender must not receive own multicast "+dst)
		gc.assertNoExact(t, 20*time.Millisecond, mcast, "guest must not receive multicast "+dst)
	}

	// 6) 无效目的地址一律丢弃（无出口网关）：子网外单播、网络地址、无租约主机、240/4 保留；用同一连接上
	//    随后的合法单播作“哨兵”，确定性确认此前无效包未被交付。
	for _, dst := range []string{"8.8.8.8", "172.16.0.1", "192.168.1.1", "10.42.0.0", "10.42.0.1", "10.42.0.254", "240.0.0.1", "127.0.0.1"} {
		bad := makeTestIPv4(t, "10.42.0.10", dst, []byte("invalid-dst-"+dst))
		if err := h.mgr.SendVLANPacket(nid, bad); err != nil {
			t.Fatalf("client should accept valid IPv4 to %s (server drops): %v", dst, err)
		}
		sentinel := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("sentinel-"+dst))
		if err := h.mgr.SendVLANPacket(nid, sentinel); err != nil {
			t.Fatalf("host send sentinel %s: %v", dst, err)
		}
		ac.waitExact(t, vlanTestTimeout, sentinel, "admin receives sentinel "+dst)
		ac.assertNoExact(t, 30*time.Millisecond, bad, "invalid dst "+dst+" must be dropped (admin)")
		pc.assertNoExact(t, 5*time.Millisecond, bad, "invalid dst "+dst+" must be dropped (player)")
		hc.assertNoExact(t, 5*time.Millisecond, bad, "invalid dst "+dst+" must be dropped (sender)")
		gc.assertNoExact(t, 5*time.Millisecond, bad, "invalid dst "+dst+" must be dropped (guest)")
	}

	// 7) 客户端发送前校验：源地址必须等于租约 IP；非法 IPv4（坏校验和/非 IPv4/截断/超长）拒绝且不发送。
	rejBefore, _ := h.mgr.VLANDataStats(nid)
	wrongSrc := makeTestIPv4(t, "10.42.0.11", "10.42.0.12", []byte("spoofed-src"))
	err = h.mgr.SendVLANPacket(nid, wrongSrc)
	expectCode(t, err, ErrCodeInvalidArgument, "send with source != lease IP")
	badChecksum := append([]byte(nil), uni...)
	badChecksum[10] ^= 0xff
	err = h.mgr.SendVLANPacket(nid, badChecksum)
	expectCode(t, err, ErrCodeInvalidArgument, "send with bad IPv4 checksum")
	truncated := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("truncate-me"))
	truncated = truncated[:len(truncated)-2]
	err = h.mgr.SendVLANPacket(nid, truncated)
	expectCode(t, err, ErrCodeInvalidArgument, "send truncated IPv4")
	v6 := make([]byte, 40)
	v6[0] = 0x60
	err = h.mgr.SendVLANPacket(nid, v6)
	expectCode(t, err, ErrCodeInvalidArgument, "send IPv6/non-IPv4 bytes")
	err = h.mgr.SendVLANPacket(nid, nil)
	expectCode(t, err, ErrCodeInvalidArgument, "send empty bytes")
	over := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", bytes.Repeat([]byte{0x33}, 1481)) // 1501 > 1500
	err = h.mgr.SendVLANPacket(nid, over)
	expectCode(t, err, ErrCodeInvalidArgument, "send oversized IPv4")
	err = h.mgr.SendVLANPacket("not-a-network", uni)
	expectCode(t, err, ErrCodeInvalidArgument, "send invalid network id")
	err = h.mgr.SendVLANPacket("00112233445566778899aabbccddeeff", uni)
	expectCode(t, err, ErrCodeNetworkNotFound, "send unknown network")
	// 上述被拒绝的包均未发送（统计 SendRejected 增加、PacketsSent 不变；对端未收到）。
	rejAfter, _ := h.mgr.VLANDataStats(nid)
	if rejAfter.SendRejected-rejBefore.SendRejected != 6 {
		t.Fatalf("SendRejected delta = %d, want 6 (wrong src, bad checksum, truncated, IPv6, empty, oversized)", rejAfter.SendRejected-rejBefore.SendRejected)
	}
	if rejAfter.PacketsSent != rejBefore.PacketsSent {
		t.Fatalf("rejected sends must not increment PacketsSent: before=%d after=%d", rejBefore.PacketsSent, rejAfter.PacketsSent)
	}
	ac.assertNoExact(t, 60*time.Millisecond, wrongSrc, "spoofed source packet must not be sent")
	pc.assertNoExact(t, 5*time.Millisecond, wrongSrc, "spoofed source packet must not be sent (player)")

	// 8) 统计与队列：各发送方有成功计数，接收方收到且无丢弃；访客全程零接收。
	hs, _ := h.mgr.VLANDataStats(nid)
	if hs.PacketsSent < 20 || hs.DatagramsSent < hs.PacketsSent || hs.SendDropped != 0 {
		t.Fatalf("host data stats unexpected: %+v", hs)
	}
	as, _ := admin.mgr.VLANDataStats(nid)
	if as.PacketsReceived == 0 || as.ReceiveDropped != 0 || as.QueueDropped != 0 || as.DatagramsSent == 0 {
		t.Fatalf("admin data stats unexpected: %+v", as)
	}
	ps, _ := player.mgr.VLANDataStats(nid)
	if ps.PacketsReceived == 0 || ps.ReceiveDropped != 0 || ps.QueueDropped != 0 || ps.DatagramsSent == 0 {
		t.Fatalf("player data stats unexpected: %+v", ps)
	}
	if gs, ok := guest.mgr.VLANDataStats(nid); !ok || gs.PacketsReceived != 0 || gs.PacketsSent != 0 || gs.SendRejected != 0 {
		t.Fatalf("guest data stats should be all zero: %+v ok=%v", gs, ok)
	}
	if gc.count() != 0 {
		t.Fatalf("guest received %d packets without a lease", gc.count())
	}
	if _, ok := h.mgr.VLANDataStats("bad-id"); ok {
		t.Fatalf("VLANDataStats invalid id should be false")
	}
}

func TestVLANDataPlaneRoomIsolationAndNoExitGateway(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player, guest := vc.host, vc.admin, vc.player, vc.guest
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "R1", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	if err != nil {
		t.Fatalf("create R1: %v", err)
	}
	roomR1 := vs.Rooms[0].RoomID.String()
	vs, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "R2", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.20"})
	if err != nil {
		t.Fatalf("create R2: %v", err)
	}
	var roomR2 string
	for _, r := range vs.Rooms {
		if r.Name == "R2" {
			roomR2 = r.RoomID.String()
		}
	}
	if roomR2 == "" {
		t.Fatalf("R2 room id missing")
	}
	for _, c := range []*testClient{admin, player, guest} {
		waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" sees both rooms", func(vs VLANStatus) bool { return len(vs.Rooms) == 2 })
	}

	// R1：host .10、admin .11、player .12。
	if _, err = h.mgr.JoinVLANAuto(ctx, nid, roomR1); err != nil {
		t.Fatalf("host join R1: %v", err)
	}
	avs, err := admin.mgr.JoinVLANAuto(ctx, nid, roomR1)
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.0.11" {
		t.Fatalf("admin join R1: %+v err=%v", avs.MyLease, err)
	}
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, roomR1)
	if err != nil || pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.12" {
		t.Fatalf("player join R1: %+v err=%v", pvs.MyLease, err)
	}
	waitVLANActive(t, h.mgr, nid)
	waitVLANActive(t, admin.mgr, nid)
	waitVLANActive(t, player.mgr, nid)
	hc := newVLANCollector(t, h.mgr)
	ac := newVLANCollector(t, admin.mgr)
	pc := newVLANCollector(t, player.mgr)
	gc := newVLANCollector(t, guest.mgr)
	_ = gc

	// 管理员离开 R1 加入 R2 → .10；离开后其 R1 租约立即消失（Active=false）。
	lvs, err := admin.mgr.LeaveVLAN(ctx, nid, roomR1)
	if err != nil || lvs.Active || lvs.MyLease != nil {
		t.Fatalf("admin leave R1: active=%v lease=%+v err=%v", lvs.Active, lvs.MyLease, err)
	}
	if err = admin.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.11", "10.42.0.10", []byte("after-leave"))); err == nil {
		t.Fatalf("send after leave should fail")
	} else if code := ErrorCode(err); code != protocol.CodeVLANNotJoined {
		t.Fatalf("send after leave code = %s (%v), want VLAN_NOT_JOINED", code, err)
	}
	avs, err = admin.mgr.JoinVLANAuto(ctx, nid, roomR2)
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.1.10" || avs.MyLease.RoomID.String() != roomR2 || !avs.Active {
		t.Fatalf("admin join R2: lease=%+v active=%v err=%v", avs.MyLease, avs.Active, err)
	}
	waitVLANActive(t, admin.mgr, nid)

	// R1 广播不得进入 R2（管理员）；旧租约 IP .11 已释放，单播到 .11 无目标。
	r1Only := makeTestIPv4(t, "10.42.0.10", "10.42.0.255", []byte("r1-broadcast-admin-moved-to-r2"))
	if err := h.mgr.SendVLANPacket(nid, r1Only); err != nil {
		t.Fatalf("host send R1 broadcast: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, r1Only, "player (still R1) receives R1 broadcast")
	ac.assertNoExact(t, 120*time.Millisecond, r1Only, "R1 broadcast must not reach admin in R2")
	hc.assertNoExact(t, 20*time.Millisecond, r1Only, "sender must not receive own R1 broadcast")
	// 单播到已释放的旧 IP .11：无目标，丢弃；用管理员→玩家 R2 单播不可能（不同房间），用 host→player 哨兵确认。
	oldIP := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("unicast-freed-old-admin-ip"))
	if err := h.mgr.SendVLANPacket(nid, oldIP); err != nil {
		t.Fatalf("host send to freed IP: %v", err)
	}
	sentinel := makeTestIPv4(t, "10.42.0.10", "10.42.0.12", []byte("sentinel-after-old-ip"))
	if err := h.mgr.SendVLANPacket(nid, sentinel); err != nil {
		t.Fatalf("host send sentinel: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, sentinel, "player receives sentinel after freed-IP unicast")
	ac.assertNoExact(t, 40*time.Millisecond, oldIP, "unicast to freed IP must not reach anyone")
	pc.assertNoExact(t, 10*time.Millisecond, oldIP, "unicast to freed IP must not reach player")

	// 玩家也离开 R1 加入 R2 → .11（R2 池 .10 被管理员占用）；R1 只剩房主，R2 有管理员/玩家。
	if _, err = player.mgr.LeaveVLAN(ctx, nid, roomR1); err != nil {
		t.Fatalf("player leave R1: %v", err)
	}
	pvs, err = player.mgr.JoinVLANAuto(ctx, nid, roomR2)
	if err != nil || pvs.MyLease == nil || pvs.MyLease.IP != "10.42.1.11" || pvs.MyLease.RoomID.String() != roomR2 || !pvs.Active {
		t.Fatalf("player join R2: lease=%+v active=%v err=%v", pvs.MyLease, pvs.Active, err)
	}
	waitVLANActive(t, player.mgr, nid)

	// R1 仅剩房主：其广播没有任何同房间其他接收者，绝不到 R2 的管理员/玩家。
	r1Alone := makeTestIPv4(t, "10.42.0.10", "10.42.0.255", []byte("r1-only-host-broadcast"))
	if err := h.mgr.SendVLANPacket(nid, r1Alone); err != nil {
		t.Fatalf("host send R1 broadcast when alone: %v", err)
	}
	// R2 内管理员广播 → 玩家收到；管理员自己/房主不收到。它同时作为“此前 R1 广播未外泄”的哨兵。
	r2b := makeTestIPv4(t, "10.42.1.10", "10.42.1.255", []byte("r2-broadcast-admin-to-player"))
	if err := admin.mgr.SendVLANPacket(nid, r2b); err != nil {
		t.Fatalf("admin send R2 broadcast: %v", err)
	}
	got := pc.waitExact(t, vlanTestTimeout, r2b, "player receives R2 broadcast from admin")
	if got.RoomID != roomR2 || got.SrcIP != "10.42.1.10" || got.DstIP != "10.42.1.255" {
		t.Fatalf("R2 broadcast metadata wrong: %+v", got)
	}
	pc.assertNoExact(t, 30*time.Millisecond, r1Alone, "R1 broadcast must never reach player in R2")
	hc.assertNoExact(t, 80*time.Millisecond, r2b, "R2 broadcast must never reach host in R1")
	ac.assertNoExact(t, 80*time.Millisecond, r2b, "sender must not receive own R2 broadcast")
	hc.assertNoExact(t, 20*time.Millisecond, r1Alone, "host sender must not receive own R1 broadcast")

	// R2 组播扇出到玩家；房主（R1）不收到。
	r2m := makeTestIPv4(t, "10.42.1.10", "239.255.255.250", []byte("r2-ssdp-multicast"))
	if err := admin.mgr.SendVLANPacket(nid, r2m); err != nil {
		t.Fatalf("admin send R2 multicast: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, r2m, "player receives R2 multicast")
	hc.assertNoExact(t, 80*time.Millisecond, r2m, "R2 multicast must not reach host in R1")

	// R2 单播 管理员→玩家 .11 成功；房主不收到。
	r2u := makeTestIPv4(t, "10.42.1.10", "10.42.1.11", []byte("r2-unicast-admin-to-player"))
	if err := admin.mgr.SendVLANPacket(nid, r2u); err != nil {
		t.Fatalf("admin send R2 unicast: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, r2u, "player receives R2 unicast")
	hc.assertNoExact(t, 60*time.Millisecond, r2u, "R2 unicast must not reach host in R1")

	// 跨房间/公网目的：R2 管理员把目的写成 R1 玩家旧 IP 10.42.0.12 或公网 8.8.8.8 → 子网外，丢弃（无出口网关）。
	for _, dst := range []string{"10.42.0.12", "10.42.0.10", "8.8.8.8", "10.42.1.0", "10.42.1.254"} {
		bad := makeTestIPv4(t, "10.42.1.10", dst, []byte("r2-invalid-dst-"+dst))
		if err := admin.mgr.SendVLANPacket(nid, bad); err != nil {
			t.Fatalf("admin send R2 packet to %s: %v", dst, err)
		}
		sn := makeTestIPv4(t, "10.42.1.10", "10.42.1.11", []byte("r2-sentinel-"+dst))
		if err := admin.mgr.SendVLANPacket(nid, sn); err != nil {
			t.Fatalf("admin send R2 sentinel %s: %v", dst, err)
		}
		pc.waitExact(t, vlanTestTimeout, sn, "player receives R2 sentinel "+dst)
		pc.assertNoExact(t, 30*time.Millisecond, bad, "R2 invalid dst "+dst+" must be dropped (player)")
		hc.assertNoExact(t, 5*time.Millisecond, bad, "R2 invalid dst "+dst+" must be dropped (host)")
	}

	// R1 房主单播到 R2 玩家 IP 10.42.1.11（子网外）→ 丢弃，绝不跨房间送达。
	cross := makeTestIPv4(t, "10.42.0.10", "10.42.1.11", []byte("r1-host-to-r2-player"))
	if err := h.mgr.SendVLANPacket(nid, cross); err != nil {
		t.Fatalf("host send cross-room unicast: %v", err)
	}
	// R2 内合法单播哨兵确认玩家仍在线可收，且未收到 R1 的跨房间包。
	sn2 := makeTestIPv4(t, "10.42.1.10", "10.42.1.11", []byte("r2-sentinel-after-cross"))
	if err := admin.mgr.SendVLANPacket(nid, sn2); err != nil {
		t.Fatalf("admin send R2 sentinel: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, sn2, "player receives R2 sentinel after cross-room attempt")
	pc.assertNoExact(t, 40*time.Millisecond, cross, "R1 host cross-room packet must not reach player in R2")
	hc.assertNoExact(t, 10*time.Millisecond, cross, "sender must not receive own cross-room packet")

	// 访客无租约：全程未收到任何数据。
	if gc.count() != 0 {
		t.Fatalf("guest without lease received %d packets", gc.count())
	}
	if ps, _ := player.mgr.VLANDataStats(nid); ps.ReceiveDropped != 0 {
		t.Fatalf("player ReceiveDropped = %d, want 0 (server must filter before forwarding)", ps.ReceiveDropped)
	}
}
