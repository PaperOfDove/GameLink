package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// ---- VLAN 数据面测试辅助 ----

func mustTestIPv4(t *testing.T, s string) netip.Addr {
	t.Helper()
	a, ok := protocol.ParseVLANIPv4(s)
	if !ok {
		t.Fatalf("invalid canonical IPv4 %q", s)
	}
	return a
}

func vlanTestPayload(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte((i*31)%251)
	}
	return b
}

// buildIPv4Ex 构造合法 IPv4 包：IHL 可为 20（无选项）或 24..60（options 长度 4..40，4 字节对齐）；
// flagsFrag 为标志位 + 分片偏移（0x2000=MF，0x8000=保留位，低 13 位为偏移）。
func buildIPv4Ex(t *testing.T, src, dst string, payload []byte, ttl, protoNum uint8, flagsFrag uint16, options []byte) []byte {
	t.Helper()
	if len(options)%4 != 0 || len(options) > 40 {
		t.Fatalf("invalid IPv4 options length %d", len(options))
	}
	s := mustTestIPv4(t, src).As4()
	d := mustTestIPv4(t, dst).As4()
	ihl := 20 + len(options)
	total := ihl + len(payload)
	if total < 20 || total > 1500 {
		t.Fatalf("IPv4 packet size %d out of range", total)
	}
	pkt := make([]byte, total)
	pkt[0] = byte(0x40 | ihl/4)
	pkt[1] = 0x12
	binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
	binary.BigEndian.PutUint16(pkt[4:6], 0x1234)
	binary.BigEndian.PutUint16(pkt[6:8], flagsFrag)
	pkt[8] = ttl
	pkt[9] = protoNum
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	copy(pkt[20:20+len(options)], options)
	copy(pkt[ihl:], payload)
	binary.BigEndian.PutUint16(pkt[10:12], protocol.IPv4HeaderChecksum(pkt[:ihl]))
	return pkt
}

// buildIPv4Size 构造总长 totalSize 的合法 IPv4 包（标准 20 字节头、无选项）。
func buildIPv4Size(t *testing.T, src, dst string, totalSize int, ttl, protoNum uint8) []byte {
	t.Helper()
	return buildIPv4Ex(t, src, dst, vlanTestPayload(totalSize-20, byte(totalSize)), ttl, protoNum, 0, nil)
}

func testVLANHeader(t *testing.T, netID protocol.NetworkID, roomID protocol.VLANRoomID, srcIP string, msgID uint32) protocol.VLANHeader {
	t.Helper()
	return protocol.VLANHeader{
		Version: protocol.VLANDatagramVersion, Kind: protocol.VLANDatagramKind,
		MsgID: msgID, FragIndex: 0, FragCount: 1,
		SrcIP: mustTestIPv4(t, srcIP).As4(), RoomID: roomID, NetworkID: netID,
	}
}

func encodeTestVLANDatagram(t *testing.T, h protocol.VLANHeader, chunk []byte) []byte {
	t.Helper()
	pkt, err := protocol.EncodeVLANDatagram(h, chunk)
	if err != nil {
		t.Fatalf("EncodeVLANDatagram: %v", err)
	}
	return pkt
}

func sendTestVLANPacket(t *testing.T, c *testClient, h protocol.VLANHeader, packet []byte, maxDatagram int) [][]byte {
	t.Helper()
	frags, err := protocol.FragmentVLAN(h, packet, maxDatagram)
	if err != nil {
		t.Fatalf("FragmentVLAN: %v", err)
	}
	for _, f := range frags {
		if err := c.conn.SendDatagram(f); err != nil {
			t.Fatalf("SendDatagram(VLAN fragment %d bytes): %v", len(f), err)
		}
	}
	return frags
}

func sendTestVLANDatagram(t *testing.T, c *testClient, pkt []byte) {
	t.Helper()
	if err := c.conn.SendDatagram(pkt); err != nil {
		t.Fatalf("SendDatagram(%d bytes): %v", len(pkt), err)
	}
}

// recvTestVLANFragment 接收一个 VLAN 数据报并返回头与分片副本（用于检查重分片边界/头部字段）。
func recvTestVLANFragment(t *testing.T, c *testClient, timeout time.Duration) (protocol.VLANHeader, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	pkt, err := c.conn.ReceiveDatagram(ctx)
	if err != nil {
		t.Fatalf("ReceiveDatagram(VLAN fragment): %v", err)
	}
	h, chunk, derr := protocol.DecodeVLANDatagram(pkt)
	if derr != nil {
		t.Fatalf("DecodeVLANDatagram(received): %v", derr)
	}
	return h, append([]byte(nil), chunk...)
}

// recvTestVLANPacket 接收并（按协议重组器）重组一个完整 IPv4 包；返回首个分片的头与完整包字节。
func recvTestVLANPacket(t *testing.T, c *testClient, timeout time.Duration) (protocol.VLANHeader, []byte) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	reasm := protocol.NewVLANReassembler(protocol.VLANReassemblerOptions{})
	var first protocol.VLANHeader
	haveFirst := false
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			t.Fatalf("timeout waiting for complete VLAN packet")
		}
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		pkt, err := c.conn.ReceiveDatagram(ctx)
		cancel()
		if err != nil {
			t.Fatalf("ReceiveDatagram while waiting for VLAN packet: %v", err)
		}
		h, _, derr := protocol.DecodeVLANDatagram(pkt)
		if derr != nil {
			t.Fatalf("received non-VLAN datagram: %v", derr)
		}
		if !haveFirst {
			first, haveFirst = h, true
		}
		full, complete, rerr := reasm.Add(pkt, time.Now())
		if rerr != nil {
			t.Fatalf("client reassembly error: %v", rerr)
		}
		if complete {
			return first, full
		}
	}
}

func expectNoVLANData(t *testing.T, c *testClient, wait time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	pkt, err := c.conn.ReceiveDatagram(ctx)
	if err == nil {
		h, chunk, derr := protocol.DecodeVLANDatagram(pkt)
		t.Fatalf("unexpected VLAN datagram received: header=%+v chunk=%d decodeErr=%v", h, len(chunk), derr)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ReceiveDatagram unexpected error while expecting none: %v", err)
	}
}

// countTestVLANDatagrams 在 wait 窗口内持续接收并统计收到的 VLAN 数据报数量（非致命；用于限速断言）。
func countTestVLANDatagrams(c *testClient, wait time.Duration) int {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	n := 0
	for {
		pkt, err := c.conn.ReceiveDatagram(ctx)
		if err != nil {
			return n
		}
		if _, _, derr := protocol.DecodeVLANDatagram(pkt); derr == nil {
			n++
		}
	}
}

type testVLANSink struct {
	mu      sync.Mutex
	packets [][]byte
	err     error
	cancel  context.CancelFunc
	done    chan struct{}
}

func startTestVLANSink(c *testClient) *testVLANSink {
	ctx, cancel := context.WithCancel(context.Background())
	s := &testVLANSink{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		reasm := protocol.NewVLANReassembler(protocol.VLANReassemblerOptions{})
		for {
			pkt, err := c.conn.ReceiveDatagram(ctx)
			if err != nil {
				return
			}
			full, complete, rerr := reasm.Add(pkt, time.Now())
			if rerr != nil {
				s.mu.Lock()
				if s.err == nil {
					s.err = rerr
				}
				s.mu.Unlock()
				continue
			}
			if !complete {
				continue
			}
			s.mu.Lock()
			s.packets = append(s.packets, full)
			s.mu.Unlock()
		}
	}()
	return s
}

func (s *testVLANSink) stop() {
	s.cancel()
	<-s.done
}

func (s *testVLANSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.packets)
}

func (s *testVLANSink) has(want []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.packets {
		if bytes.Equal(p, want) {
			return true
		}
	}
	return false
}

func (s *testVLANSink) errValue() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// vlanDataRoom 是数据面标准场景：房主(auto .10)、管理员(auto .11)、玩家(static .150)、访客(无租约)。
type vlanDataRoom struct {
	env       *testEnv
	vf        *vlanFixture
	netID     protocol.NetworkID
	room      protocol.VLANRoom
	roomID    protocol.VLANRoomID
	host      *testClient
	admin     *testClient
	player    *testClient
	guest     *testClient
	adminID   protocol.MemberID
	playerID  protocol.MemberID
	guestID   protocol.MemberID
	adminID2  *memberIdentity
	playerID2 *memberIdentity
}

func setupVLANDataRoom(t *testing.T, env *testEnv, name string) *vlanDataRoom {
	t.Helper()
	vf := setupVLANFixture(t, env, name)
	d := &vlanDataRoom{env: env, vf: vf, netID: vf.netID, host: vf.host}
	var adminIdent, playerIdent *memberIdentity
	d.admin, adminIdent, d.adminID = vf.addMember(t, name+"-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	d.player, playerIdent, d.playerID = vf.addMember(t, name+"-player", "PlayerPC", "玩家", protocol.RolePlayer)
	d.guest, _, d.guestID = vf.addMember(t, name+"-guest", "GuestPC", "访客", protocol.RoleGuest)
	d.adminID2, d.playerID2 = adminIdent, playerIdent
	room := reserveVLANRoom(t, vf.host, vf.netID, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "10.42.0.100", "10.42.0.150")
	d.room, d.roomID = room, room.RoomID
	mustVLANJoin(t, d.host, d.netID, d.roomID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, d.admin, d.netID, d.roomID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, d.player, d.netID, d.roomID, protocol.VLANModeStatic, "10.42.0.150")
	return d
}

func addVLANMemberTo(t *testing.T, env *testEnv, host *testClient, netID protocol.NetworkID, invite protocol.InviteKey, fpSeed, deviceName, nickname string, role protocol.Role) (*testClient, *memberIdentity, protocol.MemberID) {
	t.Helper()
	id := newMemberIdentity(t, deviceName, fpSeed)
	id.nickname = nickname
	c := env.dial(t)
	helloVLAN(t, c)
	resp, err := c.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: netID, InviteKey: invite, DevicePublicKey: id.pub,
		FingerprintHash: id.fingerprint, DeviceName: id.name, Nickname: id.nickname,
	})
	if err != nil {
		t.Fatalf("MEMBER_JOIN call failed: %v", err)
	}
	if !resp.OK {
		t.Fatalf("MEMBER_JOIN returned error: %+v", resp.Error)
	}
	var auth protocol.MemberAuthData
	if err := resp.DecodeData(&auth); err != nil {
		t.Fatalf("decode MemberAuthData: %v", err)
	}
	if role != protocol.RoleGuest {
		setRole(t, host, netID, auth.MemberID, role)
	}
	return c, id, auth.MemberID
}

// ---- 单播转发与字节原样保留 ----

func TestVLANDatapathUnicastAndPreservation(t *testing.T) {
	env := newTestEnv(t, nil)
	d := setupVLANDataRoom(t, env, "dp-unicast")
	const (
		hostIP   = "10.42.0.10"
		adminIP  = "10.42.0.11"
		playerIP = "10.42.0.150"
	)

	// 房主 → 管理员（自动租约单播）：收包字节、TTL、校验和、负载原样；只有目标收到。
	pkt := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(60, 0x31), 64, 17, 0, nil)
	hdr := testVLANHeader(t, d.netID, d.roomID, hostIP, 7)
	if frags := sendTestVLANPacket(t, d.host, hdr, pkt, 1200); len(frags) != 1 {
		t.Fatalf("small packet should be single fragment, got %d", len(frags))
	}
	gotH, got := recvTestVLANPacket(t, d.admin, 2*time.Second)
	if !bytes.Equal(got, pkt) {
		t.Fatalf("forwarded packet bytes altered:\n got % x\nwant % x", got, pkt)
	}
	if gotH.Version != protocol.VLANDatagramVersion || gotH.Kind != protocol.VLANDatagramKind || gotH.Flags != 0 ||
		gotH.MsgID != 7 || gotH.FragIndex != 0 || gotH.FragCount != 1 || gotH.SrcIP != hdr.SrcIP ||
		gotH.RoomID != d.roomID || gotH.NetworkID != d.netID {
		t.Fatalf("forwarded VLAN header wrong: %+v", gotH)
	}
	info, err := protocol.ParseIPv4Packet(got)
	if err != nil || info.TTL != 64 || info.Protocol != 17 || info.Src.String() != hostIP || info.Dst.String() != adminIP {
		t.Fatalf("forwarded IPv4 packet info wrong: %+v err=%v", info, err)
	}
	expectNoVLANData(t, d.host, 120*time.Millisecond)   // 不回发送者
	expectNoVLANData(t, d.player, 120*time.Millisecond) // 同房间其他成员不收到单播
	expectNoVLANData(t, d.guest, 120*time.Millisecond)

	// 管理员 → 房主 回复；静态租约玩家 → 管理员。
	reply := buildIPv4Ex(t, adminIP, hostIP, vlanTestPayload(80, 0x52), 63, 6, 0, nil)
	sendTestVLANPacket(t, d.admin, testVLANHeader(t, d.netID, d.roomID, adminIP, 8), reply, 1200)
	gotH, got = recvTestVLANPacket(t, d.host, 2*time.Second)
	if !bytes.Equal(got, reply) || gotH.SrcIP != mustTestIPv4(t, adminIP).As4() || gotH.MsgID != 8 {
		t.Fatalf("admin->host reply altered: header=%+v", gotH)
	}
	expectNoVLANData(t, d.admin, 100*time.Millisecond)
	pktP := buildIPv4Ex(t, playerIP, adminIP, vlanTestPayload(33, 0x73), 128, 1, 0, nil)
	sendTestVLANPacket(t, d.player, testVLANHeader(t, d.netID, d.roomID, playerIP, 9), pktP, 1200)
	_, got = recvTestVLANPacket(t, d.admin, 2*time.Second)
	if !bytes.Equal(got, pktP) {
		t.Fatal("player->admin packet altered")
	}

	// IP 选项（IHL=24）原样保留；首部校验覆盖选项。
	pktOpts := buildIPv4Ex(t, playerIP, hostIP, vlanTestPayload(40, 0x44), 64, 17, 0, []byte{1, 1, 1, 1})
	sendTestVLANPacket(t, d.player, testVLANHeader(t, d.netID, d.roomID, playerIP, 10), pktOpts, 1200)
	_, got = recvTestVLANPacket(t, d.host, 2*time.Second)
	if !bytes.Equal(got, pktOpts) {
		t.Fatal("IPv4 options packet altered")
	}
	if info, err := protocol.ParseIPv4Packet(got); err != nil || info.IHL != 24 {
		t.Fatalf("forwarded options packet info wrong: %+v err=%v", info, err)
	}

	// IP 层分片（MF / offset）作为不透明 IPv4 包原样透传，不重组/不改写。
	pktMF := buildIPv4Ex(t, adminIP, playerIP, vlanTestPayload(64, 0x61), 64, 17, 0x2000, nil)
	sendTestVLANPacket(t, d.admin, testVLANHeader(t, d.netID, d.roomID, adminIP, 11), pktMF, 1200)
	_, got = recvTestVLANPacket(t, d.player, 2*time.Second)
	if !bytes.Equal(got, pktMF) {
		t.Fatal("MF IPv4 fragment altered")
	}
	if info, err := protocol.ParseIPv4Packet(got); err != nil || !info.MoreFragments || info.FragmentOffset != 0 {
		t.Fatalf("MF fragment info wrong: %+v err=%v", info, err)
	}
	pktOff := buildIPv4Ex(t, adminIP, playerIP, vlanTestPayload(48, 0x62), 64, 17, 0x0008, nil) // offset 8*8=64 bytes
	sendTestVLANPacket(t, d.admin, testVLANHeader(t, d.netID, d.roomID, adminIP, 12), pktOff, 1200)
	_, got = recvTestVLANPacket(t, d.player, 2*time.Second)
	if !bytes.Equal(got, pktOff) {
		t.Fatal("offset IPv4 fragment altered")
	}
	if info, err := protocol.ParseIPv4Packet(got); err != nil || info.MoreFragments || info.FragmentOffset != 8 {
		t.Fatalf("offset fragment info wrong: %+v err=%v", info, err)
	}
}

// ---- 服务端重组与按目标重分片 ----

func TestVLANDatapathReassemblyAndRefragmentation(t *testing.T) {
	t.Run("default_1200_refrag", func(t *testing.T) {
		env := newTestEnv(t, nil)
		d := setupVLANDataRoom(t, env, "dp-frag")
		const hostIP, adminIP = "10.42.0.10", "10.42.0.11"

		// 1500 字节（max_packet_size）包：客户端 2 片（1160+340）→ 服务端重组后对目标重分片为 2 个 ≤1200 的 VLAN 数据报。
		pkt := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1500-20, 0x41), 64, 17, 0, nil)
		hdr := testVLANHeader(t, d.netID, d.roomID, hostIP, 101)
		if frags := sendTestVLANPacket(t, d.host, hdr, pkt, 1200); len(frags) != 2 {
			t.Fatalf("client fragments = %d, want 2", len(frags))
		}
		var collected []byte
		for i := 0; i < 2; i++ {
			fh, chunk := recvTestVLANFragment(t, d.admin, 2*time.Second)
			if fh.Version != 2 || fh.Kind != 2 || fh.Flags != 0 || fh.MsgID != 101 || fh.SrcIP != hdr.SrcIP ||
				fh.RoomID != d.roomID || fh.NetworkID != d.netID || fh.FragCount != 2 || int(fh.FragIndex) != i {
				t.Fatalf("forwarded fragment %d header wrong: %+v", i, fh)
			}
			if protocol.VLANHeaderSize+len(chunk) > 1200 {
				t.Fatalf("forwarded datagram exceeds 1200: %d", protocol.VLANHeaderSize+len(chunk))
			}
			collected = append(collected, chunk...)
		}
		if !bytes.Equal(collected, pkt) {
			t.Fatalf("reassembled forwarded packet differs from original")
		}
		expectNoVLANData(t, d.admin, 120*time.Millisecond)

		// 1400 字节（默认 MTU）包：2 片（1160+240）。
		pkt1400 := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1400-20, 0x42), 64, 17, 0, nil)
		hdr14 := testVLANHeader(t, d.netID, d.roomID, hostIP, 102)
		sendTestVLANPacket(t, d.host, hdr14, pkt1400, 1200)
		_, got := recvTestVLANPacket(t, d.admin, 2*time.Second)
		if !bytes.Equal(got, pkt1400) {
			t.Fatal("1400-byte packet altered")
		}

		// 乱序到达（先第 2 片后第 1 片）仍正确重组并转发。
		pkt900 := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(900-20, 0x43), 64, 17, 0, nil)
		hdr900 := testVLANHeader(t, d.netID, d.roomID, hostIP, 103)
		frags900, err := protocol.FragmentVLAN(hdr900, pkt900, 1200)
		if err != nil || len(frags900) != 1 {
			t.Fatalf("FragmentVLAN 900: %d %v", len(frags900), err)
		}
		pkt1350 := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1350-20, 0x44), 64, 17, 0, nil)
		hdr1350 := testVLANHeader(t, d.netID, d.roomID, hostIP, 104)
		frags1350, err := protocol.FragmentVLAN(hdr1350, pkt1350, 1200)
		if err != nil || len(frags1350) != 2 {
			t.Fatalf("FragmentVLAN 1350: %d %v", len(frags1350), err)
		}
		sendTestVLANDatagram(t, d.host, frags1350[1])
		time.Sleep(15 * time.Millisecond)
		sendTestVLANDatagram(t, d.host, frags1350[0])
		_, got = recvTestVLANPacket(t, d.admin, 2*time.Second)
		if !bytes.Equal(got, pkt1350) {
			t.Fatal("out-of-order reassembled packet altered")
		}

		// 重复分片被忽略：只交付一次完整包（frag0 发送两次 + frag1 一次）。
		pktDup := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1300-20, 0x45), 64, 17, 0, nil)
		fragsDup, err := protocol.FragmentVLAN(testVLANHeader(t, d.netID, d.roomID, hostIP, 106), pktDup, 1200)
		if err != nil || len(fragsDup) != 2 {
			t.Fatalf("FragmentVLAN dup: %d %v", len(fragsDup), err)
		}
		sendTestVLANDatagram(t, d.host, fragsDup[0])
		sendTestVLANDatagram(t, d.host, fragsDup[0])
		sendTestVLANDatagram(t, d.host, fragsDup[1])
		_, got = recvTestVLANPacket(t, d.admin, 2*time.Second)
		if !bytes.Equal(got, pktDup) {
			t.Fatal("duplicate-fragment packet altered")
		}
		expectNoVLANData(t, d.admin, 150*time.Millisecond) // 重复分片不得产生第二个完整包

		// 分片缺失：只发 frag0（无 frag1）→ 不转发不完整包；随后新完整包正常送达。
		pktMiss := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1320-20, 0x46), 64, 17, 0, nil)
		fragsMiss, err := protocol.FragmentVLAN(testVLANHeader(t, d.netID, d.roomID, hostIP, 107), pktMiss, 1200)
		if err != nil || len(fragsMiss) != 2 {
			t.Fatalf("FragmentVLAN miss: %d %v", len(fragsMiss), err)
		}
		sendTestVLANDatagram(t, d.host, fragsMiss[0])
		expectNoVLANData(t, d.admin, 150*time.Millisecond)
		pktAfterMiss := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(70, 0x47), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 108), pktAfterMiss, 1200)
		_, got = recvTestVLANPacket(t, d.admin, 2*time.Second)
		if !bytes.Equal(got, pktAfterMiss) {
			t.Fatal("packet after missing-fragment drop altered")
		}

		// 同一 msg_id 分片数不一致 → 丢弃条目并报错（不转发）；新消息正常。
		raw := encodeTestVLANDatagram(t, func() protocol.VLANHeader {
			h := testVLANHeader(t, d.netID, d.roomID, hostIP, 109)
			h.FragCount = 2
			h.FragIndex = 0
			return h
		}(), make([]byte, 100))
		sendTestVLANDatagram(t, d.host, raw)
		bad := encodeTestVLANDatagram(t, func() protocol.VLANHeader {
			h := testVLANHeader(t, d.netID, d.roomID, hostIP, 109)
			h.FragCount = 1
			h.FragIndex = 0
			return h
		}(), make([]byte, 100))
		sendTestVLANDatagram(t, d.host, bad)
		expectNoVLANData(t, d.admin, 150*time.Millisecond)

		// 重组后累计 >1500 字节（2 片共 1501）→ 丢弃；不转发。
		hOver := testVLANHeader(t, d.netID, d.roomID, hostIP, 110)
		hOver.FragCount, hOver.FragIndex = 2, 0
		sendTestVLANDatagram(t, d.host, encodeTestVLANDatagram(t, hOver, make([]byte, 1160)))
		hOver.FragIndex = 1
		sendTestVLANDatagram(t, d.host, encodeTestVLANDatagram(t, hOver, make([]byte, 341)))
		expectNoVLANData(t, d.admin, 150*time.Millisecond)

		// 之后仍能正常转发并保持控制流可用。
		pktFinal := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(50, 0x48), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 111), pktFinal, 1200)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, pktFinal) {
			t.Fatal("packet after malformed reassembly altered")
		}
		callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
		callOK[protocol.PingData](t, d.admin, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("small_datagram_576_three_fragments", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxDatagramSize = 576 })
		d := setupVLANDataRoom(t, env, "dp-frag-576")
		const hostIP, adminIP = "10.42.0.10", "10.42.0.11"
		// 服务端通告 max_datagram_size=576（随 limits 收缩）；1500 字节包需 3 片（536×3）。
		pkt := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1500-20, 0x51), 64, 17, 0, nil)
		hdr := testVLANHeader(t, d.netID, d.roomID, hostIP, 201)
		clientFrags := sendTestVLANPacket(t, d.host, hdr, pkt, 576)
		if len(clientFrags) != 3 {
			t.Fatalf("client fragments at 576 = %d, want 3", len(clientFrags))
		}
		var collected []byte
		for i := 0; i < 3; i++ {
			fh, chunk := recvTestVLANFragment(t, d.admin, 2*time.Second)
			if fh.FragCount != 3 || int(fh.FragIndex) != i || fh.MsgID != 201 || fh.SrcIP != hdr.SrcIP ||
				fh.RoomID != d.roomID || fh.NetworkID != d.netID {
				t.Fatalf("fragment %d at 576 header wrong: %+v", i, fh)
			}
			if protocol.VLANHeaderSize+len(chunk) > 576 {
				t.Fatalf("forwarded datagram at 576 exceeds advertised max: %d", protocol.VLANHeaderSize+len(chunk))
			}
			collected = append(collected, chunk...)
		}
		if !bytes.Equal(collected, pkt) {
			t.Fatal("reassembled 1500-byte packet at 576 differs")
		}
		expectNoVLANData(t, d.admin, 120*time.Millisecond)
	})

	t.Run("max_packet_size_override_drops_oversize", func(t *testing.T) {
		capCustom := protocol.DefaultVLANCapability()
		capCustom.MaxPacketSize = 1000
		capCustom.MTU = 1000
		capCustom.MaxDatagramSize = 1000
		env := newTestEnvOpts(t, nil, func(o *Options) { o.VLANCapability = &capCustom })
		d := setupVLANDataRoom(t, env, "dp-frag-cap")
		const hostIP, adminIP = "10.42.0.10", "10.42.0.11"
		// 1000 字节（= 通告 max_packet_size）在 max_datagram_size=1000 下为 2 片（960+40），接受。
		pkt1000 := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1000-20, 0x61), 64, 17, 0, nil)
		frags := sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 301), pkt1000, 1000)
		if len(frags) != 2 {
			t.Fatalf("1000-byte packet at 1000 datagram = %d fragments, want 2", len(frags))
		}
		_, got := recvTestVLANPacket(t, d.admin, 2*time.Second)
		if !bytes.Equal(got, pkt1000) {
			t.Fatal("max_packet_size boundary packet altered")
		}
		// 1200 字节 > 通告 max_packet_size=1000：服务端重组成功但超限 → 静默丢弃。
		pkt1200 := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(1200-20, 0x62), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 302), pkt1200, 1000)
		expectNoVLANData(t, d.admin, 200*time.Millisecond)
		// 随后合法包仍可转发。
		pktOK := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(60, 0x63), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 303), pktOK, 1000)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, pktOK) {
			t.Fatal("packet after oversize drop altered")
		}
	})
}

// ---- 身份/绑定/源伪造/头部/IPv4 非法输入：一律静默丢弃且连接可用 ----

func TestVLANDatapathValidationDropsSpoofAndMalformed(t *testing.T) {
	env := newTestEnv(t, nil)
	d := setupVLANDataRoom(t, env, "dp-valid")
	const hostIP, adminIP, playerIP, guestIP = "10.42.0.10", "10.42.0.11", "10.42.0.150", "10.42.0.151"
	toAdmin := func(src string, payloadSeed byte) []byte {
		return buildIPv4Ex(t, src, adminIP, vlanTestPayload(48, payloadSeed), 64, 17, 0, nil)
	}
	sendBad := func(c *testClient, h protocol.VLANHeader, chunk []byte) {
		t.Helper()
		sendTestVLANDatagram(t, c, encodeTestVLANDatagram(t, h, chunk))
	}

	// 基线正常包。
	baseline := toAdmin(hostIP, 0x01)
	sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1), baseline, 1200)
	if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, baseline) {
		t.Fatal("baseline unicast altered")
	}

	// 1) 外层 src_ip 伪造：房主连接声称管理员/他人租约 IP。
	sendBad(d.host, testVLANHeader(t, d.netID, d.roomID, adminIP, 2), toAdmin(adminIP, 0x02))
	sendBad(d.host, testVLANHeader(t, d.netID, d.roomID, playerIP, 3), toAdmin(playerIP, 0x03))
	// 2) 外层 src_ip 合法（=房主租约 .10）但内层 IPv4 源为管理员 .11 → 丢弃。
	sendBad(d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 4), buildIPv4Ex(t, adminIP, adminIP, vlanTestPayload(48, 0x04), 64, 17, 0, nil))
	// 3) 玩家连接声称房主源 .10（外层与内层均为 .10）→ 发送者租约 .150 不匹配外层 → 丢弃。
	sendTestVLANPacket(t, d.player, testVLANHeader(t, d.netID, d.roomID, hostIP, 5), toAdmin(hostIP, 0x05), 1200)
	// 4) 访客（无租约、角色 guest）与未加入的玩家发送看似合法的包 → 丢弃。
	sendBad(d.guest, testVLANHeader(t, d.netID, d.roomID, guestIP, 6), toAdmin(guestIP, 0x06))
	sendBad(d.guest, testVLANHeader(t, d.netID, d.roomID, hostIP, 7), toAdmin(hostIP, 0x07))
	noLease, _, _ := d.vf.addMember(t, "dp-valid-nolease", "NoLeasePC", "未加入玩家", protocol.RolePlayer)
	sendBad(noLease, testVLANHeader(t, d.netID, d.roomID, hostIP, 8), toAdmin(hostIP, 0x08))
	// 5) 未认证连接 / 已认证但未绑定该网络的房主发送合法 VLAN 数据报 → 丢弃。
	unauth := env.dial(t)
	unauth.hello()
	sendBad(unauth, testVLANHeader(t, d.netID, d.roomID, hostIP, 9), toAdmin(hostIP, 0x09))
	unboundHost := newHostClient(t, env)
	sendBad(unboundHost, testVLANHeader(t, d.netID, d.roomID, hostIP, 10), toAdmin(hostIP, 0x0A))
	// 6) 错误 room_id / 错误 network_id（含房主连接上另一网络 ID）→ 丢弃。
	randRoom := protocol.VLANRoomID{0xBA, 0xAD, 0xF0, 0x0D, 1, 2, 3, 4}
	sendBad(d.host, testVLANHeader(t, d.netID, randRoom, hostIP, 11), toAdmin(hostIP, 0x0B))
	randNet := newNetworkID(t)
	sendBad(d.host, testVLANHeader(t, randNet, d.roomID, hostIP, 12), toAdmin(hostIP, 0x0C))
	// 成员在错误 network_id 上发送（绑定网络为 netID）→ 丢弃。
	sendBad(d.admin, testVLANHeader(t, randNet, d.roomID, adminIP, 13), buildIPv4Ex(t, adminIP, hostIP, vlanTestPayload(40, 0x0D), 64, 17, 0, nil))

	// 7) VLAN 头/分片非法（编码后字节改写或非规范数据报）→ 静默丢弃。
	goodH := testVLANHeader(t, d.netID, d.roomID, hostIP, 20)
	goodChunk := toAdmin(hostIP, 0x20)
	good := encodeTestVLANDatagram(t, goodH, goodChunk)
	mutate := func(edit func(b []byte) []byte) []byte {
		cp := append([]byte(nil), good...)
		return edit(cp)
	}
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[0] = 1; return b }))                                   // version != 2
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[1] = 3; return b }))                                   // 未知 kind
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[2] = 1; return b }))                                   // flags != 0
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[3] = 1; return b }))                                   // reserved != 0
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[11] = 0; return b }))                                  // frag_count = 0
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[11] = 5; return b }))                                  // frag_count > 4
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { b[9] = 1; return b }))                                   // frag_index >= frag_count
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { copy(b[12:16], []byte{0, 0, 0, 0}); return b }))         // src 0.0.0.0
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { copy(b[12:16], []byte{127, 0, 0, 1}); return b }))       // 回环源
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { copy(b[12:16], []byte{224, 0, 0, 1}); return b }))       // 组播源
	sendTestVLANDatagram(t, d.host, mutate(func(b []byte) []byte { copy(b[12:16], []byte{255, 255, 255, 255}); return b })) // 广播源
	sendTestVLANDatagram(t, d.host, good[:40])                                                                              // 空分片（仅头）
	sendTestVLANDatagram(t, d.host, good[:39])                                                                              // 短于 40 字节头
	sendTestVLANDatagram(t, d.host, []byte{0x02})                                                                           // 过短（1 字节）
	sendTestVLANDatagram(t, d.host, []byte{0x02, 0x00, 0x00})                                                               // 未知 kind 0

	// 8) 内层 IPv4 非法：IPv6/错误版本、校验和错误、总长不符/尾随字节、保留标志、IHL 非法、短包。
	rawFromHost := func(msgID uint32, inner []byte) {
		t.Helper()
		h := testVLANHeader(t, d.netID, d.roomID, hostIP, msgID)
		sendBad(d.host, h, inner)
	}
	v6 := make([]byte, 40)
	v6[0] = 0x60
	rawFromHost(30, v6) // version 6
	badSum := append([]byte(nil), toAdmin(hostIP, 0x31)...)
	badSum[10] ^= 0xFF
	rawFromHost(31, badSum)
	trunc := append([]byte(nil), toAdmin(hostIP, 0x32)...)
	trunc = trunc[:len(trunc)-4]
	rawFromHost(32, trunc) // 总长字段 > 实际长度
	trailing := append(append([]byte(nil), toAdmin(hostIP, 0x33)...), 0xDE, 0xAD, 0xBE, 0xEF)
	rawFromHost(33, trailing) // 尾随字节导致总长不符
	reserved := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(48, 0x34), 64, 17, 0x8000, nil)
	rawFromHost(34, reserved) // 保留标志位
	badIHL := append([]byte(nil), toAdmin(hostIP, 0x35)...)
	badIHL[0] = 0x44 // IHL=16 (<20)
	rawFromHost(35, badIHL)
	shortInner := make([]byte, 10)
	rawFromHost(36, shortInner) // 重组结果 <20 字节

	// 以上全部应被静默丢弃：管理员收不到任何数据报；所有连接保持可用（PING）。
	expectNoVLANData(t, d.admin, 250*time.Millisecond)
	callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
	callOK[protocol.PingData](t, d.admin, protocol.TypePing, &protocol.PingRequest{})
	callOK[protocol.PingData](t, d.player, protocol.TypePing, &protocol.PingRequest{})
	callOK[protocol.PingData](t, d.guest, protocol.TypePing, &protocol.PingRequest{})
	callOK[protocol.PingData](t, noLease, protocol.TypePing, &protocol.PingRequest{})

	// 非法输入后合法包仍正常转发。
	after := toAdmin(hostIP, 0x40)
	sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 40), after, 1200)
	if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, after) {
		t.Fatal("valid packet after malformed drops altered")
	}
}

// ---- 广播/组播扇出与跨房间、跨网络隔离 ----

func TestVLANDatapathBroadcastMulticastIsolation(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "dp-iso-net")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "dp-iso-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "dp-iso-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guest, _, guestID := vf.addMember(t, "dp-iso-guest", "GuestPC", "访客", protocol.RoleGuest)
	p3, p3Ident, p3ID := vf.addMember(t, "dp-iso-offline", "OfflinePC", "离线成员", protocol.RolePlayer)
	p2, _, p2ID := vf.addMember(t, "dp-iso-roomB1", "RoomB1PC", "B房间成员一", protocol.RolePlayer)
	p4, _, p4ID := vf.addMember(t, "dp-iso-roomB2", "RoomB2PC", "B房间成员二", protocol.RolePlayer)
	_, _, _, _, _ = adminID, playerID, guestID, p2ID, p4ID

	roomA := reserveVLANRoom(t, host, nid, "A房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "10.42.0.100", "10.42.0.150")
	roomB := reserveVLANRoom(t, host, nid, "B房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.20", "", "")
	roomAID, roomBID := roomA.RoomID, roomB.RoomID

	const (
		hostAIP  = "10.42.0.10"
		adminAIP = "10.42.0.11"
		playAIP  = "10.42.0.150"
		p3AIP    = "10.42.0.12"
		p2BIP    = "10.43.0.10"
		p4BIP    = "10.43.0.11"
	)
	mustVLANJoin(t, host, nid, roomAID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, admin, nid, roomAID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, player, nid, roomAID, protocol.VLANModeStatic, playAIP)
	mustVLANJoin(t, p3, nid, roomAID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, p2, nid, roomBID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, p4, nid, roomBID, protocol.VLANModeAuto, "")
	// 确认分配结果符合预期。
	st := mustVLANList(t, host, nid)
	if l := vlanLeaseOf(st, protocol.OwnerTypeMember, p3ID); l == nil || l.IP != p3AIP {
		t.Fatalf("offline member lease = %+v, want %s", l, p3AIP)
	}
	if l := vlanLeaseOf(st, protocol.OwnerTypeMember, p2ID); l == nil || l.IP != p2BIP {
		t.Fatalf("roomB member1 lease = %+v, want %s", l, p2BIP)
	}
	if l := vlanLeaseOf(st, protocol.OwnerTypeMember, p4ID); l == nil || l.IP != p4BIP {
		t.Fatalf("roomB member2 lease = %+v, want %s", l, p4BIP)
	}
	// p3 离线（租约保留，不参与转发）。
	_ = p3.conn.CloseWithError(0, "p3 offline")
	waitVLANMemberOffline(t, env, nid, p3ID)

	// 阶段 1：A 房间房主发送 子网广播 / 受限广播 / mDNS 组播 / SSDP 组播 → 仅 A 房间其他在线持租约者（admin、player）收到。
	type fanoutCase struct {
		name string
		dst  string
		seed byte
	}
	cases := []fanoutCase{
		{"subnet_broadcast", "10.42.0.255", 0x81},
		{"limited_broadcast", "255.255.255.255", 0x82},
		{"mdns_multicast", "224.0.0.251", 0x83},
		{"ssdp_multicast", "239.255.255.250", 0x84},
	}
	sent := make(map[string][]byte)
	for i, fc := range cases {
		pkt := buildIPv4Ex(t, hostAIP, fc.dst, vlanTestPayload(48, fc.seed), 64, 17, 0, nil)
		sent[fc.name] = pkt
		sendTestVLANPacket(t, host, testVLANHeader(t, nid, roomAID, hostAIP, uint32(400+i)), pkt, 1200)
	}
	for _, recv := range []*testClient{admin, player} {
		gotSet := make(map[string]bool, len(cases))
		for i := 0; i < len(cases); i++ {
			_, p := recvTestVLANPacket(t, recv, 2*time.Second)
			gotSet[string(p)] = true
		}
		for _, fc := range cases {
			if !gotSet[string(sent[fc.name])] {
				t.Fatalf("fanout recipient did not receive %s packet byte-exact", fc.name)
			}
		}
	}
	// 不回发送者；访客、离线租约持有者、B 房间成员均不收到。
	for name, c := range map[string]*testClient{"sender_host": host, "guest": guest, "roomB_p2": p2, "roomB_p4": p4} {
		expectNoVLANData(t, c, 150*time.Millisecond)
		_ = name
	}

	// 阶段 2：组播由 admin 发起 → 仅同房间其他在线者（host、player）收到，不回 admin，不跨房间。
	mc := buildIPv4Ex(t, adminAIP, "224.0.0.251", vlanTestPayload(36, 0x85), 64, 17, 0, nil)
	sendTestVLANPacket(t, admin, testVLANHeader(t, nid, roomAID, adminAIP, 410), mc, 1200)
	for _, recv := range []*testClient{host, player} {
		if _, p := recvTestVLANPacket(t, recv, 2*time.Second); !bytes.Equal(p, mc) {
			t.Fatal("admin multicast fanout altered")
		}
	}
	for _, c := range []*testClient{admin, guest, p2, p4} {
		expectNoVLANData(t, c, 130*time.Millisecond)
	}

	// 阶段 3：无出口网关/无跨房间转发：以下目的全部丢弃，任何会话都收不到。
	invalidDsts := []string{
		"8.8.8.8",         // 公网单播
		"10.43.0.255",     // 其他房间（B）子网广播
		"10.43.0.10",      // 其他房间（B）成员 p2
		p2BIP,             // 同上（重复确认）
		"10.42.0.0",       // 本房间网络地址
		"10.42.0.254",     // 本子网未分配地址
		p3AIP,             // 离线保留租约（不缓存/不排队）
		"10.42.0.10",      // 发送者自己
		"10.42.0.11",      // 合法单播（将在末尾验证仍正常）
		"127.0.0.1",       // 回环
		"0.0.0.0",         // 0/8
		"240.0.0.1",       // 240/4 保留
		"169.254.1.1",     // link-local
		"100.64.0.1",      // CGNAT（非 RFC1918 房间子网）
		"192.168.1.1",     // 其他私网
		"172.16.0.1",      // 其他私网
		"10.44.0.1",       // 其他私网
		"255.255.255.256", // 非法地址不会进入此列表（占位，下面过滤）
	}
	msgID := uint32(500)
	for i, dst := range invalidDsts {
		if dst == "255.255.255.256" {
			continue
		}
		if dst == "10.42.0.11" {
			continue // 合法单播，稍后单独验证可达
		}
		pkt := buildIPv4Ex(t, hostAIP, dst, vlanTestPayload(40, byte(0x90+i)), 64, 17, 0, nil)
		sendTestVLANPacket(t, host, testVLANHeader(t, nid, roomAID, hostAIP, msgID), pkt, 1200)
		msgID++
	}
	for _, c := range []*testClient{admin, player, host, guest, p2, p4} {
		expectNoVLANData(t, c, 160*time.Millisecond)
	}

	// 阶段 4：p3 重连（MEMBER_RESUME）后，离线期间没有缓存任何包；其租约恢复可用：
	// 先确认无旧包，再由 host 单播 p3AIP（此前被丢弃的离线租约地址现在可达）。
	p3new, _ := resumeVLAN(t, env, nid, p3ID, p3Ident)
	expectNoVLANData(t, p3new, 150*time.Millisecond)
	toOffline := buildIPv4Ex(t, hostAIP, p3AIP, vlanTestPayload(52, 0x99), 64, 17, 0, nil)
	sendTestVLANPacket(t, host, testVLANHeader(t, nid, roomAID, hostAIP, 600), toOffline, 1200)
	if _, p := recvTestVLANPacket(t, p3new, 2*time.Second); !bytes.Equal(p, toOffline) {
		t.Fatal("resumed offline member did not receive unicast to restored lease")
	}
	expectNoVLANData(t, admin, 120*time.Millisecond)
	// 合法单播 host→admin 仍正常（阶段 3 未破坏）。
	uni := buildIPv4Ex(t, hostAIP, adminAIP, vlanTestPayload(44, 0x9A), 64, 17, 0, nil)
	sendTestVLANPacket(t, host, testVLANHeader(t, nid, roomAID, hostAIP, 601), uni, 1200)
	if _, p := recvTestVLANPacket(t, admin, 2*time.Second); !bytes.Equal(p, uni) {
		t.Fatal("valid unicast broken after invalid destination drops")
	}

	// 阶段 5：跨网络严格隔离（两个网络使用完全重叠的子网与相同 IP 值）。
	net2 := newNetworkID(t)
	createNetwork(t, host, net2, "dp-iso-net2", "HostPC", "房主")
	key2 := newInviteKey(t)
	inviteCreate(t, host, net2, key2, 86400)
	roomC := reserveVLANRoom(t, host, net2, "C房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "", "")
	m2a, _, m2aID := addVLANMemberTo(t, env, host, net2, key2, "dp-iso-net2-a", "Net2APC", "网络二成员A", protocol.RolePlayer)
	m2b, _, m2bID := addVLANMemberTo(t, env, host, net2, key2, "dp-iso-net2-b", "Net2BPC", "网络二成员B", protocol.RolePlayer)
	mustVLANJoin(t, m2a, net2, roomC.RoomID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, m2b, net2, roomC.RoomID, protocol.VLANModeAuto, "")
	st2 := mustVLANList(t, m2a, net2)
	if l := vlanLeaseOf(st2, protocol.OwnerTypeMember, m2aID); l == nil || l.IP != "10.42.0.10" {
		t.Fatalf("net2 member A lease = %+v, want 10.42.0.10 (same value as net1 host)", l)
	}
	if l := vlanLeaseOf(st2, protocol.OwnerTypeMember, m2bID); l == nil || l.IP != "10.42.0.11" {
		t.Fatalf("net2 member B lease = %+v, want 10.42.0.11 (same value as net1 admin)", l)
	}
	// net2 m2a → 10.42.0.11：只送达 net2 的 m2b，不送达 net1 同 IP 的 admin/player/host。
	crossUni := buildIPv4Ex(t, "10.42.0.10", "10.42.0.11", vlanTestPayload(40, 0xA1), 64, 17, 0, nil)
	sendTestVLANPacket(t, m2a, testVLANHeader(t, net2, roomC.RoomID, "10.42.0.10", 700), crossUni, 1200)
	if _, p := recvTestVLANPacket(t, m2b, 2*time.Second); !bytes.Equal(p, crossUni) {
		t.Fatal("net2 unicast altered")
	}
	for _, c := range []*testClient{admin, player, host} {
		expectNoVLANData(t, c, 130*time.Millisecond)
	}
	// net2 m2a 广播 10.42.0.255 → 只送达 net2 的 m2b，不泄漏到 net1。
	crossBcast := buildIPv4Ex(t, "10.42.0.10", "10.42.0.255", vlanTestPayload(40, 0xA2), 64, 17, 0, nil)
	sendTestVLANPacket(t, m2a, testVLANHeader(t, net2, roomC.RoomID, "10.42.0.10", 701), crossBcast, 1200)
	if _, p := recvTestVLANPacket(t, m2b, 2*time.Second); !bytes.Equal(p, crossBcast) {
		t.Fatal("net2 broadcast altered")
	}
	for _, c := range []*testClient{admin, player, host} {
		expectNoVLANData(t, c, 130*time.Millisecond)
	}
	// net1 host 单播 10.42.0.11 → 只送达 net1 admin，不送达 net2 的 m2b（相同目的 IP 值）。
	net1Uni := buildIPv4Ex(t, hostAIP, adminAIP, vlanTestPayload(40, 0xA3), 64, 17, 0, nil)
	sendTestVLANPacket(t, host, testVLANHeader(t, nid, roomAID, hostAIP, 702), net1Uni, 1200)
	if _, p := recvTestVLANPacket(t, admin, 2*time.Second); !bytes.Equal(p, net1Uni) {
		t.Fatal("net1 unicast altered")
	}
	expectNoVLANData(t, m2b, 130*time.Millisecond)

	// 阶段 6：同网络跨房间隔离（房间 B 内单播/广播只在 B 内；A 房间成员收不到，B 也不收到 A 的）。
	roomBUni := buildIPv4Ex(t, p2BIP, p4BIP, vlanTestPayload(40, 0xB1), 64, 17, 0, nil)
	sendTestVLANPacket(t, p2, testVLANHeader(t, nid, roomBID, p2BIP, 800), roomBUni, 1200)
	if _, p := recvTestVLANPacket(t, p4, 2*time.Second); !bytes.Equal(p, roomBUni) {
		t.Fatal("roomB unicast altered")
	}
	for _, c := range []*testClient{host, admin, player, m2b} {
		expectNoVLANData(t, c, 120*time.Millisecond)
	}
	roomBBcast := buildIPv4Ex(t, p2BIP, "10.43.0.255", vlanTestPayload(40, 0xB2), 64, 17, 0, nil)
	sendTestVLANPacket(t, p2, testVLANHeader(t, nid, roomBID, p2BIP, 801), roomBBcast, 1200)
	if _, p := recvTestVLANPacket(t, p4, 2*time.Second); !bytes.Equal(p, roomBBcast) {
		t.Fatal("roomB broadcast altered")
	}
	for _, c := range []*testClient{host, admin, player, m2b} {
		expectNoVLANData(t, c, 120*time.Millisecond)
	}
	// B 房间发送者不回显；B 房间未分配地址丢弃；B 房间成员发往 A 房间子网地址（房间外单播）丢弃。
	expectNoVLANData(t, p2, 120*time.Millisecond)
	sendTestVLANPacket(t, p2, testVLANHeader(t, nid, roomBID, p2BIP, 802), buildIPv4Ex(t, p2BIP, "10.43.0.99", vlanTestPayload(30, 0xB3), 64, 17, 0, nil), 1200)
	expectNoVLANData(t, p4, 120*time.Millisecond)
	sendTestVLANPacket(t, p4, testVLANHeader(t, nid, roomBID, p4BIP, 803), buildIPv4Ex(t, p4BIP, adminAIP, vlanTestPayload(30, 0xB4), 64, 17, 0, nil), 1200)
	expectNoVLANData(t, admin, 130*time.Millisecond)
	callOK[protocol.PingData](t, host, protocol.TypePing, &protocol.PingRequest{})
}

// ---- 每连接/每房间包与字节限速（按完整 IPv4 包计） ----

func newVLANRateEnv(t *testing.T, mutate func(cap *protocol.VLANCapability)) *testEnv {
	t.Helper()
	return newTestEnvOpts(t, nil, func(o *Options) {
		cap := protocol.DefaultVLANCapability()
		mutate(&cap)
		o.VLANCapability = &cap
	})
}

func TestVLANDatapathRateLimits(t *testing.T) {
	const hostIP, adminIP = "10.42.0.10", "10.42.0.11"

	t.Run("per_conn_packets_per_second", func(t *testing.T) {
		env := newVLANRateEnv(t, func(cap *protocol.VLANCapability) {
			cap.PacketsPerSecondPerConn = 1
			cap.PacketsPerSecondPerRoom = 1000
			cap.BytesPerSecondPerConn = 1 << 20
			cap.BytesPerSecondPerRoom = 1 << 24
		})
		d := setupVLANDataRoom(t, env, "dp-rate-pps")
		var first []byte
		for i := 0; i < 6; i++ {
			pkt := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(32, byte(0xC0+i)), byte(i)), 64, 17, 0, nil)
			if i == 0 {
				first = pkt
			}
			sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, uint32(900+i)), pkt, 1200)
		}
		_, got := recvTestVLANPacket(t, d.admin, 1*time.Second)
		if !bytes.Equal(got, first) {
			t.Fatal("first packet should pass the full token bucket")
		}
		expectNoVLANData(t, d.admin, 200*time.Millisecond) // 其余 5 个超限被丢弃
		// 令牌按真实时间以 1/s 补充：等待 >1s 后可再通过 1 个。
		time.Sleep(900 * time.Millisecond)
		next := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(32, 0xD1), 0xD1), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 910), next, 1200)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, next) {
			t.Fatal("packet after token refill not forwarded")
		}
		callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("per_conn_bytes_per_second", func(t *testing.T) {
		env := newVLANRateEnv(t, func(cap *protocol.VLANCapability) {
			cap.PacketsPerSecondPerConn = 1000
			cap.PacketsPerSecondPerRoom = 5000
			cap.BytesPerSecondPerConn = 1500 // burst=rate=1500；rate=1500 B/s
			cap.BytesPerSecondPerRoom = 1 << 24
		})
		d := setupVLANDataRoom(t, env, "dp-rate-bytes")
		first := buildIPv4Size(t, hostIP, adminIP, 1000, 64, 17)
		second := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(1000-20-1, 0xD2), 0xD2), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1001), first, 1200)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1002), second, 1200)
		_, got := recvTestVLANPacket(t, d.admin, 1*time.Second)
		if !bytes.Equal(got, first) {
			t.Fatal("first 1000-byte packet should pass byte bucket (1500 burst)")
		}
		expectNoVLANData(t, d.admin, 180*time.Millisecond) // 第二个 1000 字节超限（余 500 令牌）
		// 等待令牌补充（1500 B/s）：约 0.7s 后余量 ≥1000。
		time.Sleep(550 * time.Millisecond)
		third := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(1000-20-1, 0xD3), 0xD3), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1003), third, 1200)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, third) {
			t.Fatal("packet after byte token refill not forwarded")
		}
		callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("per_room_packets_per_second", func(t *testing.T) {
		env := newVLANRateEnv(t, func(cap *protocol.VLANCapability) {
			cap.PacketsPerSecondPerConn = 1000
			cap.PacketsPerSecondPerRoom = 1
			cap.BytesPerSecondPerConn = 1 << 20
			cap.BytesPerSecondPerRoom = 1 << 24
		})
		d := setupVLANDataRoom(t, env, "dp-rate-roompps")
		for i := 0; i < 3; i++ {
			sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, uint32(1100+i)),
				buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(28, byte(0xE0+i)), byte(i)), 64, 17, 0, nil), 1200)
			sendTestVLANPacket(t, d.admin, testVLANHeader(t, d.netID, d.roomID, adminIP, uint32(1200+i)),
				buildIPv4Ex(t, adminIP, hostIP, append(vlanTestPayload(28, byte(0xF0+i)), byte(i)), 64, 17, 0, nil), 1200)
		}
		// 两个方向共 6 个完整包竞争房间桶（burst=1）：只应转发 1 个；每连接桶（1000）不限制。
		gotAdmin := countTestVLANDatagrams(d.admin, 280*time.Millisecond)
		gotHost := countTestVLANDatagrams(d.host, 80*time.Millisecond)
		if gotAdmin+gotHost != 1 {
			t.Fatalf("room pps limit forwarded %d packets (admin=%d host=%d), want 1", gotAdmin+gotHost, gotAdmin, gotHost)
		}
		time.Sleep(950 * time.Millisecond)
		next := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(28, 0xF9), 0xF9), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1300), next, 1200)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, next) {
			t.Fatal("packet after room pps token refill not forwarded")
		}
		callOK[protocol.PingData](t, d.admin, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("per_room_bytes_per_second", func(t *testing.T) {
		env := newVLANRateEnv(t, func(cap *protocol.VLANCapability) {
			cap.PacketsPerSecondPerConn = 1000
			cap.PacketsPerSecondPerRoom = 5000
			cap.BytesPerSecondPerConn = 1 << 20
			cap.BytesPerSecondPerRoom = 1500
		})
		d := setupVLANDataRoom(t, env, "dp-rate-roombytes")
		// 两个方向各 1000 字节竞争房间字节桶（burst=1500）：只放行 1 个。
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1401), buildIPv4Size(t, hostIP, adminIP, 1000, 64, 17), 1200)
		sendTestVLANPacket(t, d.admin, testVLANHeader(t, d.netID, d.roomID, adminIP, 1402), buildIPv4Size(t, adminIP, hostIP, 1000, 64, 17), 1200)
		gotAdmin := countTestVLANDatagrams(d.admin, 280*time.Millisecond)
		gotHost := countTestVLANDatagrams(d.host, 80*time.Millisecond)
		if gotAdmin+gotHost != 1 {
			t.Fatalf("room byte limit forwarded %d packets (admin=%d host=%d), want 1", gotAdmin+gotHost, gotAdmin, gotHost)
		}
		time.Sleep(550 * time.Millisecond)
		// 用不同内容避免与先前丢弃的包混淆。
		next := buildIPv4Ex(t, hostIP, adminIP, append(vlanTestPayload(1000-20-1, 0xAB), 0xAB), 64, 17, 0, nil)
		sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1403), next, 1200)
		if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, next) {
			t.Fatal("packet after room byte token refill not forwarded")
		}
		callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
	})
}

// ---- 背压/扇出稳定性 与 与旧 UDP 中继数据面隔离共存 ----

func TestVLANDatapathBackpressureSlowTargetDoesNotBlockOthers(t *testing.T) {
	env := newTestEnv(t, nil)
	d := setupVLANDataRoom(t, env, "dp-backpressure")
	const hostIP = "10.42.0.10"

	// admin 故意不读取 DATAGRAM（模拟慢/停滞目标）；player 正常持续读取。
	sink := startTestVLANSink(d.player)
	defer sink.stop()

	for i := 0; i < 200; i++ {
		pkt := buildIPv4Ex(t, hostIP, "10.42.0.255", append(vlanTestPayload(24, byte(i)), byte(i)), 64, 17, 0, nil)
		hdr := testVLANHeader(t, d.netID, d.roomID, hostIP, uint32(2000+i))
		frags, err := protocol.FragmentVLAN(hdr, pkt, 1200)
		if err != nil {
			t.Fatalf("FragmentVLAN broadcast %d: %v", i, err)
		}
		for _, f := range frags {
			if err := d.host.conn.SendDatagram(f); err != nil {
				t.Fatalf("SendDatagram broadcast %d: %v", i, err)
			}
		}
	}

	// player（正常读取者）应在有限时间内收到若干广播（即使 admin 停滞/队列满被丢弃）。
	eventually(t, 3*time.Second, func() bool { return sink.count() >= 1 })
	// 控制流未被数据面背压阻塞：所有连接 PING 正常（含未读取 DATAGRAM 的 admin）。
	for _, c := range []*testClient{d.host, d.admin, d.player} {
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{})
	}
	// 停止洪水后，带标记的广播仍能送达 player（发送者/其他目标不受停滞 admin 影响）。
	marker := buildIPv4Ex(t, hostIP, "10.42.0.255", []byte("FINAL-BROADCAST-MARKER-payload"), 64, 17, 0, nil)
	delivered := false
	deadline := time.Now().Add(4 * time.Second)
	for attempt := 0; time.Now().Before(deadline) && !delivered; attempt++ {
		if err := d.host.conn.SendDatagram(func() []byte {
			p, _ := protocol.EncodeVLANDatagram(testVLANHeader(t, d.netID, d.roomID, hostIP, uint32(5000+attempt)), marker)
			return p
		}()); err != nil {
			t.Fatalf("send marker broadcast: %v", err)
		}
		time.Sleep(80 * time.Millisecond)
		delivered = sink.has(marker)
	}
	if !delivered {
		t.Fatalf("normal reader did not receive final broadcast marker while slow target was stalled (received=%d)", sink.count())
	}
	if err := sink.errValue(); err != nil {
		t.Fatalf("reader reassembly error: %v", err)
	}
	callOK[protocol.PingData](t, d.admin, protocol.TypePing, &protocol.PingRequest{})
}

func TestVLANDatapathCoexistsWithUDPRelayOnSameConnections(t *testing.T) {
	env := newTestEnv(t, nil)
	d := setupVLANDataRoom(t, env, "dp-coexist")
	const hostIP, adminIP, playerIP = "10.42.0.10", "10.42.0.11", "10.42.0.150"

	// 管理员在 VLAN 网络内声明一个 UDP 中继隧道；房主/玩家同时使用 VLAN 与既有 UDP 中继。
	udpSvc := newServiceID(t)
	tunnelCreate(t, d.admin, d.netID, udpSvc, "admin-udp", "udp", 25572, 30010)

	// 1) UDP 中继（kind=1）在同时通告了 "vlan" 的连接上照常工作。
	sendUDP(t, d.host, udpHdr(d.netID, udpSvc, 111, 5), []byte("ping-udp"), 1200)
	hUDP, chunk := recvUDP(t, d.admin, 2*time.Second)
	if hUDP.Version != protocol.DatagramVersion || hUDP.Kind != protocol.DatagramKindUDP || hUDP.MsgID != 5 || hUDP.NetworkID != d.netID || hUDP.ServiceID != udpSvc || string(chunk) != "ping-udp" {
		t.Fatalf("UDP relay datagram altered: %+v chunk=%q", hUDP, chunk)
	}
	routeID := hUDP.FlowID
	ownerReply(t, d.admin, d.netID, udpSvc, routeID, []byte("pong-udp"))
	hBack, chunk := recvUDP(t, d.host, 2*time.Second)
	if hBack.FlowID != 111 || hBack.Kind != protocol.DatagramKindUDP || string(chunk) != "pong-udp" {
		t.Fatalf("UDP relay reply altered: %+v chunk=%q", hBack, chunk)
	}

	// 2) 同一对连接上发送 VLAN（kind=2）单播 → 管理员按 kind 分用后正常重组。
	vlanPkt := buildIPv4Ex(t, hostIP, adminIP, vlanTestPayload(64, 0x77), 64, 17, 0, nil)
	sendTestVLANPacket(t, d.host, testVLANHeader(t, d.netID, d.roomID, hostIP, 1), vlanPkt, 1200)
	if _, got := recvTestVLANPacket(t, d.admin, 2*time.Second); !bytes.Equal(got, vlanPkt) {
		t.Fatal("VLAN unicast on mixed connection altered")
	}

	// 3) 再交错 UDP（同 flow 复用 route_id）→ 仍由既有链路处理，不被 VLAN 干扰。
	sendUDP(t, d.host, udpHdr(d.netID, udpSvc, 111, 6), []byte("udp-after-vlan"), 1200)
	hUDP2, chunk2 := recvUDP(t, d.admin, 2*time.Second)
	if hUDP2.FlowID != routeID || hUDP2.MsgID != 6 || hUDP2.Kind != protocol.DatagramKindUDP || string(chunk2) != "udp-after-vlan" {
		t.Fatalf("UDP relay after VLAN altered: %+v chunk=%q", hUDP2, chunk2)
	}
	ownerReply(t, d.admin, d.netID, udpSvc, routeID, []byte("pong-after-vlan"))
	if hb, cb := recvUDP(t, d.host, 2*time.Second); hb.FlowID != 111 || string(cb) != "pong-after-vlan" {
		t.Fatalf("UDP reply after VLAN altered: %+v chunk=%q", hb, cb)
	}

	// 4) 畸形/未知 kind 数据报与非法 VLAN 数据报不影响 UDP 中继：玩家仍能通过 UDP 隧道访问管理员。
	sendTestVLANDatagram(t, d.host, []byte{0x02, 0x02, 0x01, 0x00})          // 截断的 VLAN 数据报
	sendTestVLANDatagram(t, d.host, []byte{0x02, 0x7F, 0x00, 0x00})          // 未知 kind
	sendTestVLANDatagram(t, d.host, []byte{0x02, 0x01, 0x00, 0x00, 1, 2, 3}) // 非法 UDP 头
	sendUDP(t, d.player, udpHdr(d.netID, udpSvc, 222, 9), []byte("player-udp"), 1200)
	hP, cP := recvUDP(t, d.admin, 2*time.Second)
	if hP.Kind != protocol.DatagramKindUDP || string(cP) != "player-udp" || hP.FlowID == 0 || hP.FlowID == 222 {
		t.Fatalf("player UDP relay after malformed VLAN datagrams failed: %+v chunk=%q", hP, cP)
	}
	ownerReply(t, d.admin, d.netID, udpSvc, hP.FlowID, []byte("player-reply"))
	if hp, cp := recvUDP(t, d.player, 2*time.Second); hp.FlowID != 222 || string(cp) != "player-reply" {
		t.Fatalf("player UDP reply failed: %+v chunk=%q", hp, cp)
	}
	// 5) 交叉验证 VLAN 仍然正常（玩家 → 房主单播），且控制流（PING）保持正常。
	playerToHost := buildIPv4Ex(t, playerIP, hostIP, vlanTestPayload(40, 0x78), 64, 17, 0, nil)
	sendTestVLANPacket(t, d.player, testVLANHeader(t, d.netID, d.roomID, playerIP, 2), playerToHost, 1200)
	if _, got := recvTestVLANPacket(t, d.host, 2*time.Second); !bytes.Equal(got, playerToHost) {
		t.Fatal("VLAN after UDP interleave altered")
	}
	callOK[protocol.PingData](t, d.host, protocol.TypePing, &protocol.PingRequest{})
}

// ---- 租约变更/清空时丢弃未完成重组条目（旧租约分片不得被重组转发） ----

func TestVLANDatapathLeaseChangesDiscardPartialReassembly(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "dp-partial")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "dp-partial-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	_ = adminID
	room := reserveVLANRoom(t, host, nid, "半包房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.12", "10.42.0.100", "10.42.0.105")
	roomID := room.RoomID
	const hostIP, adminIP = "10.42.0.10", "10.42.0.11"
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeAuto, "")

	// 1) 管理员发出 2 片大包的第 0 片（未完成）→ 服务端保留但不转发。
	pktOld := buildIPv4Ex(t, adminIP, hostIP, vlanTestPayload(1360, 0x21), 64, 17, 0, nil)
	oldFrags, err := protocol.FragmentVLAN(testVLANHeader(t, nid, roomID, adminIP, 77), pktOld, 1200)
	if err != nil || len(oldFrags) != 2 {
		t.Fatalf("old packet fragment: %d %v", len(oldFrags), err)
	}
	sendTestVLANDatagram(t, admin, oldFrags[0])
	expectNoVLANData(t, host, 120*time.Millisecond)

	// 2) 管理员 LEASE_REQUEST 切换到静态 .105：租约变更丢弃其未完成重组条目；旧租约分片 1 到达也被外层源校验丢弃。
	mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.105")
	sendTestVLANDatagram(t, admin, oldFrags[1])
	expectNoVLANData(t, host, 150*time.Millisecond)
	// 新租约 IP 的完整 2 片包正常转发。
	pktNew := buildIPv4Ex(t, "10.42.0.105", hostIP, vlanTestPayload(1360, 0x22), 64, 17, 0, nil)
	newFrags, err := protocol.FragmentVLAN(testVLANHeader(t, nid, roomID, "10.42.0.105", 78), pktNew, 1200)
	if err != nil || len(newFrags) != 2 {
		t.Fatalf("new packet fragment: %d %v", len(newFrags), err)
	}
	sendTestVLANDatagram(t, admin, newFrags[0])
	sendTestVLANDatagram(t, admin, newFrags[1])
	if _, got := recvTestVLANPacket(t, host, 2*time.Second); !bytes.Equal(got, pktNew) {
		t.Fatal("packet from new lease altered")
	}

	// 3) 离开并重新加入同一静态 IP .105：每次租约变化都丢弃未完成条目，跨离开前后拼包不得成功。
	pktStale := buildIPv4Ex(t, "10.42.0.105", hostIP, vlanTestPayload(1340, 0x23), 64, 17, 0, nil)
	staleFrags, err := protocol.FragmentVLAN(testVLANHeader(t, nid, roomID, "10.42.0.105", 88), pktStale, 1200)
	if err != nil || len(staleFrags) != 2 {
		t.Fatalf("stale packet fragment: %d %v", len(staleFrags), err)
	}
	sendTestVLANDatagram(t, admin, staleFrags[0])
	expectNoVLANData(t, host, 100*time.Millisecond)
	mustVLANLeave(t, admin, nid, roomID)
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.105") // 同一 IP，新的租约
	sendTestVLANDatagram(t, admin, staleFrags[1])                               // 旧租约期间的第 1 片：不得与离开前缓存的第 0 片重组
	expectNoVLANData(t, host, 150*time.Millisecond)
	// 再离开/重新加入：上一步缓存的 frag1 也被清掉；本次仅发 frag0 → 仍不完整，不转发。
	mustVLANLeave(t, admin, nid, roomID)
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.105")
	sendTestVLANDatagram(t, admin, staleFrags[0])
	expectNoVLANData(t, host, 150*time.Millisecond)
	// 新消息完整 2 片正常送达。
	pktFresh := buildIPv4Ex(t, "10.42.0.105", hostIP, vlanTestPayload(1340, 0x24), 64, 17, 0, nil)
	freshFrags, err := protocol.FragmentVLAN(testVLANHeader(t, nid, roomID, "10.42.0.105", 89), pktFresh, 1200)
	if err != nil || len(freshFrags) != 2 {
		t.Fatalf("fresh packet fragment: %d %v", len(freshFrags), err)
	}
	sendTestVLANDatagram(t, admin, freshFrags[0])
	sendTestVLANDatagram(t, admin, freshFrags[1])
	if _, got := recvTestVLANPacket(t, host, 2*time.Second); !bytes.Equal(got, pktFresh) {
		t.Fatal("fresh packet after leave/rejoin reassembly altered")
	}

	// 4) 房间更新移除房主（auto .10）的租约：其未完成重组条目被清理，剩余分片不得转发；之后 LEASE_REQUEST → NOT_JOINED。
	pktHostOld := buildIPv4Ex(t, hostIP, "10.42.0.105", vlanTestPayload(1320, 0x25), 64, 17, 0, nil)
	hostOldFrags, err := protocol.FragmentVLAN(testVLANHeader(t, nid, roomID, hostIP, 90), pktHostOld, 1200)
	if err != nil || len(hostOldFrags) != 2 {
		t.Fatalf("host old packet fragment: %d %v", len(hostOldFrags), err)
	}
	sendTestVLANDatagram(t, host, hostOldFrags[0])
	expectNoVLANData(t, admin, 100*time.Millisecond)
	// 新自动池 .11-.12 不再包含 host 的 .10 → 更新校正删除 host 租约（admin 的 static .105 保留）。
	upd := mustVLANUpdate(t, admin, nid, roomID, "半包房间", "10.42.0.0/24", "10.42.0.11", "10.42.0.12", "10.42.0.100", "10.42.0.105")
	if vlanLeaseOf(upd, protocol.OwnerTypeHost, zeroVLANOwner) != nil || vlanLeaseOf(upd, protocol.OwnerTypeMember, adminID) == nil {
		t.Fatalf("room update lease correction wrong: %+v", upd.Leases)
	}
	sendTestVLANDatagram(t, host, hostOldFrags[1])
	expectNoVLANData(t, admin, 150*time.Millisecond)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)
	// 控制流保持可用，admin 仍能正常发送。
	callOK[protocol.PingData](t, host, protocol.TypePing, &protocol.PingRequest{})
}
