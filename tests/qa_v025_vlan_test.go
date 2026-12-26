package tests

// v0.2.5 虚拟局域网（VLAN）独立 QA：仅经 client.Manager / server 公开行为与 pkg/protocol 公开常量验证：
//   - 能力查询与默认限额；房主/管理员建改删房间，玩家/访客越权拒绝；房间字段/子网/池/静态范围本地与服务端冲突校验；
//   - 自动租约固定池最低空闲、静态租约/冲突/越界、租约变更、全局单房间（含同一房主跨网络）、切换房间与离开释放；
//   - 覆盖层数据面：单播（含分片重组）、子网广播/受限广播/mDNS+SSDP 组播仅本房间其他在线租约者扇出、
//     不回发送者、跨房间隔离、无出口网关（公网/网络地址/保留地址丢弃）、客户端源地址伪造拒绝、访客不可发送；
//   - 服务端重启持久化与转发恢复、成员真实退出重开租约保留、admin↔player 保留、降级访客/踢出/删网络清理。
// 真实 Wintun/双机/系统防火墙/休眠/UAC/服务运行不在此文件范围（NOT RUN，见 QA 报告边界）。

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

func qaVLANBrief(vs client.VLANStatus, ok bool) string {
	if !ok {
		return "VLANStatus unavailable"
	}
	return "connected=" + boolText(vs.Connected) + " capKnown=" + boolText(vs.CapabilityKnown) + " supported=" + boolText(vs.Supported) +
		" synced=" + boolText(vs.Synced) + " stateKnown=" + boolText(vs.StateKnown) + " active=" + boolText(vs.Active) +
		" canManage=" + boolText(vs.CanManageRooms) + " canJoin=" + boolText(vs.CanJoin) + " rooms=" + itoaInt(len(vs.Rooms)) +
		" leases=" + itoaInt(len(vs.Leases)) + " reason=" + vs.UnsupportedReason
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func qaWaitVLAN(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string, cond func(client.VLANStatus) bool) client.VLANStatus {
	t.Helper()
	var last client.VLANStatus
	var ok bool
	deadline := time.Now().Add(timeout)
	for {
		last, ok = m.VLANStatus(nid)
		if ok && cond(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s: %s", what, qaVLANBrief(last, ok))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func qaWaitVLANReady(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string) client.VLANStatus {
	t.Helper()
	return qaWaitVLAN(t, m, nid, timeout, what+" (VLAN capability known/supported/synced)", func(vs client.VLANStatus) bool {
		return vs.Connected && vs.CapabilityKnown && vs.Supported && vs.Capability != nil && vs.Synced && vs.StateKnown
	})
}

func qaWaitVLANActive(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string) client.VLANStatus {
	t.Helper()
	return qaWaitVLAN(t, m, nid, timeout, what+" (VLAN active with lease)", func(vs client.VLANStatus) bool {
		return vs.Connected && vs.CapabilityKnown && vs.Supported && vs.Synced && vs.Active && vs.MyLease != nil && vs.MyRoom != nil
	})
}

func qaVLANFindRoomByName(vs client.VLANStatus, name string) (protocol.VLANRoom, bool) {
	for _, r := range vs.Rooms {
		if r.Name == name {
			return r, true
		}
	}
	return protocol.VLANRoom{}, false
}

func qaVLANFromStatus(t *testing.T, m *client.Manager, nid string) client.VLANStatus {
	t.Helper()
	st := qaStatus(t, m, nid)
	if st.VLAN == nil {
		t.Fatalf("NetworkStatus.VLAN missing for network %s", qaShort(nid))
	}
	return *st.VLAN
}

func qaVLANLeaseOf(vs client.VLANStatus, ownerType, ownerID string) (protocol.VLANLease, bool) {
	for _, l := range vs.Leases {
		if l.OwnerType != ownerType {
			continue
		}
		if ownerType == protocol.OwnerTypeHost || l.OwnerID.String() == ownerID {
			return l, true
		}
	}
	return protocol.VLANLease{}, false
}

// qaVLANInbox 通过公开 SetVLANPacketHandler 收集交付给本客户端的完整 IPv4 包（回调串行 FIFO）。
type qaVLANInbox struct {
	mu     sync.Mutex
	notify chan struct{}
	pkts   []client.VLANPacket
}

func qaVLANNewInbox(t *testing.T, m *client.Manager) *qaVLANInbox {
	t.Helper()
	in := &qaVLANInbox{notify: make(chan struct{}, 1)}
	if err := m.SetVLANPacketHandler(func(vp client.VLANPacket) {
		cp := vp
		cp.Packet = append([]byte(nil), vp.Packet...)
		in.mu.Lock()
		in.pkts = append(in.pkts, cp)
		in.mu.Unlock()
		select {
		case in.notify <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatalf("SetVLANPacketHandler: %v", err)
	}
	return in
}

func (in *qaVLANInbox) findExact(want []byte) (client.VLANPacket, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, vp := range in.pkts {
		if bytes.Equal(vp.Packet, want) {
			return vp, true
		}
	}
	return client.VLANPacket{}, false
}

func (in *qaVLANInbox) waitExact(t *testing.T, timeout time.Duration, what string, want []byte) client.VLANPacket {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if vp, ok := in.findExact(want); ok {
			return vp
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			in.mu.Lock()
			n := len(in.pkts)
			in.mu.Unlock()
			t.Fatalf("timed out waiting for %s (payload_len=%d, inbox_packets=%d)", what, len(want), n)
		}
		select {
		case <-in.notify:
		case <-time.After(rem):
		}
	}
}

func (in *qaVLANInbox) expectNone(t *testing.T, window time.Duration, what string, unwanted []byte) {
	t.Helper()
	deadline := time.Now().Add(window)
	for {
		if vp, ok := in.findExact(unwanted); ok {
			t.Fatalf("%s: packet unexpectedly delivered src=%s dst=%s room=%s", what, vp.SrcIP, vp.DstIP, qaShort(vp.RoomID))
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return
		}
		select {
		case <-in.notify:
		case <-time.After(rem):
			return
		}
	}
}

// qaVLANPacket 构造带正确 IPv4 首部校验和的完整 IPv4 包（20 字节首部 + payload，总长 ≤1500）。
func qaVLANPacket(t *testing.T, src, dst string, payload []byte) []byte {
	t.Helper()
	s, err := netip.ParseAddr(src)
	if err != nil || !s.Is4() {
		t.Fatalf("bad source IPv4 %q", src)
	}
	d, err := netip.ParseAddr(dst)
	if err != nil || !d.Is4() {
		t.Fatalf("bad destination IPv4 %q", dst)
	}
	total := 20 + len(payload)
	if total > protocol.MaxVLANIPv4PacketSize {
		t.Fatalf("test packet length %d exceeds %d", total, protocol.MaxVLANIPv4PacketSize)
	}
	p := make([]byte, total)
	p[0] = 0x45 // version 4, IHL 5
	binary.BigEndian.PutUint16(p[2:4], uint16(total))
	p[8] = 64 // TTL
	p[9] = 17 // UDP
	sb := s.As4()
	db := d.As4()
	copy(p[12:16], sb[:])
	copy(p[16:20], db[:])
	binary.BigEndian.PutUint16(p[10:12], protocol.IPv4HeaderChecksum(p[:20]))
	copy(p[20:], payload)
	if _, perr := protocol.ParseIPv4Packet(p); perr != nil {
		t.Fatalf("qaVLANPacket produced invalid IPv4: %v", perr)
	}
	return p
}

func qaVLANPayload(seed byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((int(seed) + i*13) & 0xff)
	}
	return b
}

// TestQA12_VLANCapabilitiesRoomsPermissionsAndLeases 独立验证 VLAN 控制面：能力/权限/校验/自动与静态租约/全局单房间。
func TestQA12_VLANCapabilitiesRoomsPermissionsAndLeases(t *testing.T) {
	c := newQACluster(t, "QA v0.2.5 VLAN 控制面")
	nid := c.nid
	admin, _ := c.joinAs(t, "VLANAdminPC", newQAFP("qa/v025", "vlan-admin"), protocol.RoleAdmin)
	player, _ := c.joinAs(t, "VLANPlayerPC", newQAFP("qa/v025", "vlan-player"), protocol.RolePlayer)
	guest, _ := c.joinAs(t, "VLANGuestPC", newQAFP("qa/v025", "vlan-guest"), protocol.RoleGuest)
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLANReady(t, m, nid, 8*time.Second, name+" VLAN initial sync")
	}

	// 1) 能力查询：新服务端经 CAPABILITY_QUERY 返回默认 VLAN 能力/限额。
	caps, err := c.host.mgr.QueryCapabilities(qaOpCtx(t), nid)
	if err != nil {
		t.Fatalf("QueryCapabilities(host): %v", err)
	}
	def := protocol.DefaultVLANCapability()
	if !caps.VLANSupported || caps.Source != "query" || caps.VLAN == nil || *caps.VLAN != def || !protocol.HasCapability(caps.Capabilities, protocol.CapabilityVLAN) {
		t.Fatalf("QueryCapabilities = %+v, want supported/query/default %+v", caps, def)
	}
	gvs := qaWaitVLANReady(t, guest.mgr, nid, 8*time.Second, "guest read-only VLAN state")
	if gvs.CanManageRooms || gvs.CanJoin || gvs.Active || gvs.MyLease != nil {
		t.Fatalf("guest should be read-only supported without lease: %s", qaVLANBrief(gvs, true))
	}
	gst, ok := guest.mgr.Status(nid)
	if !ok || gst.Permissions.CanManageVLANRooms || gst.Permissions.CanJoinVLAN {
		t.Fatalf("guest VLAN Permissions flags wrong: %+v", gst.Permissions)
	}
	hst, _ := c.host.mgr.Status(nid)
	if hst.VLAN == nil || !hst.VLAN.Supported || !hst.Permissions.CanManageVLANRooms || !hst.Permissions.CanJoinVLAN {
		t.Fatalf("host NetworkStatus.VLAN/Permissions wrong: vlan=%+v perms=%+v", hst.VLAN, hst.Permissions)
	}

	// 2) 房主创建 R1；管理员创建 R2；成员/访客（含只读）看到全量房间。
	inputA := client.VLANRoomInput{Name: "主房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.12", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110"}
	inputB := client.VLANRoomInput{Name: "第二房间", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.12"}
	vs, err := c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, inputA)
	if err != nil {
		t.Fatalf("host CreateVLANRoom R1: %v", err)
	}
	roomA, ok := qaVLANFindRoomByName(vs, "主房间")
	if !ok || roomA.RoomID.IsZero() || roomA.NetworkID.String() != nid || roomA.Subnet != inputA.Subnet ||
		roomA.PoolStart != inputA.PoolStart || roomA.PoolEnd != inputA.PoolEnd || roomA.StaticStart != inputA.StaticStart || roomA.StaticEnd != inputA.StaticEnd ||
		roomA.CreatedAt <= 0 || roomA.UpdatedAt < roomA.CreatedAt {
		t.Fatalf("created R1 fields wrong: %+v", roomA)
	}
	roomAID := roomA.RoomID.String()
	vs, err = admin.mgr.CreateVLANRoom(qaOpCtx(t), nid, inputB)
	if err != nil {
		t.Fatalf("admin CreateVLANRoom R2: %v", err)
	}
	roomB, ok := qaVLANFindRoomByName(vs, "第二房间")
	if !ok || roomB.Subnet != inputB.Subnet || roomB.StaticStart != "" || roomB.StaticEnd != "" {
		t.Fatalf("created R2 fields wrong: %+v", roomB)
	}
	roomBID := roomB.RoomID.String()
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLAN(t, m, nid, 6*time.Second, name+" sees both rooms", func(vs client.VLANStatus) bool {
			_, okA := vs.FindRoom(roomAID)
			_, okB := vs.FindRoom(roomBID)
			return okA && okB && len(vs.Rooms) == 2
		})
	}

	// 3) 玩家/访客不能创建/更新/删除房间（客户端拒绝，房间状态不变）。
	for _, cl := range []*qaClient{player, guest} {
		_, err = cl.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "越权", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
		qaExpectErrCode(t, err, protocol.CodeForbidden)
		_, err = cl.mgr.UpdateVLANRoom(qaOpCtx(t), nid, roomAID, inputA)
		qaExpectErrCode(t, err, protocol.CodeForbidden)
		_, err = cl.mgr.DeleteVLANRoom(qaOpCtx(t), nid, roomAID)
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}
	if got := qaWaitVLAN(t, c.host.mgr, nid, 4*time.Second, "rooms unchanged after denied ops", func(vs client.VLANStatus) bool { return len(vs.Rooms) == 2 }); len(got.Leases) != 0 {
		t.Fatalf("new rooms should have no leases: %+v", got.Leases)
	}

	// 4) 房间参数本地校验与服务端冲突。
	badInputs := []struct {
		name string
		in   client.VLANRoomInput
		code string
	}{
		{"host-bits subnet", client.VLANRoomInput{Name: "坏子网主机位", Subnet: "10.42.2.1/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"}, protocol.CodeVLANInvalidSubnet},
		{"public subnet", client.VLANRoomInput{Name: "公网子网", Subnet: "203.0.113.0/24", PoolStart: "203.0.113.10", PoolEnd: "203.0.113.20"}, protocol.CodeVLANInvalidSubnet},
		{"prefix /30", client.VLANRoomInput{Name: "前缀过短池", Subnet: "10.42.2.0/30", PoolStart: "10.42.2.1", PoolEnd: "10.42.2.2"}, protocol.CodeVLANInvalidSubnet},
		{"static only start", client.VLANRoomInput{Name: "静态半截", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20", StaticStart: "10.42.2.100"}, protocol.CodeVLANInvalidRange},
		{"static overlaps pool", client.VLANRoomInput{Name: "范围重叠", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20", StaticStart: "10.42.2.15", StaticEnd: "10.42.2.30"}, protocol.CodeVLANInvalidRange},
		{"pool includes network", client.VLANRoomInput{Name: "池含网络地址", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.0", PoolEnd: "10.42.2.20"}, protocol.CodeVLANInvalidRange},
		{"invalid name", client.VLANRoomInput{Name: "  ", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"}, protocol.CodeBadRequest},
	}
	for _, tc := range badInputs {
		if verr := tc.in.Validate(); verr == nil {
			t.Fatalf("%s: Validate() accepted invalid input", tc.name)
		}
		_, err = c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, tc.in)
		if err == nil {
			t.Fatalf("%s: CreateVLANRoom unexpectedly succeeded", tc.name)
		}
		qaExpectErrCode(t, err, tc.code)
	}
	_, err = c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "主房间", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
	qaExpectErrCode(t, err, protocol.CodeVLANRoomNameConflict)
	_, err = c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "重叠子网", Subnet: "10.42.0.0/25", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	qaExpectErrCode(t, err, protocol.CodeVLANSubnetConflict)
	_, err = c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "公网文档边界", Subnet: "198.51.100.0/24", PoolStart: "198.51.100.10", PoolEnd: "198.51.100.20"})
	qaExpectErrCode(t, err, protocol.CodeVLANInvalidSubnet)
	if len(qaStatus(t, c.host.mgr, nid).VLAN.Rooms) != 2 {
		t.Fatal("invalid room requests changed room list")
	}

	// 5) 自动租约固定池最低空闲；静态租约/冲突/越界；租约变更；访客拒绝。
	hvs, err := c.host.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomAID)
	if err != nil || hvs.MyLease == nil || hvs.MyLease.IP != "10.42.0.10" || hvs.MyLease.OwnerType != protocol.OwnerTypeHost || !hvs.MyLease.OwnerID.IsZero() || hvs.MyLease.RoomID.String() != roomAID || hvs.MyLease.Mode != protocol.VLANModeAuto {
		t.Fatalf("host JoinVLANAuto: lease=%+v err=%v", hvs.MyLease, err)
	}
	// 同一成员幂等自动加入：同一 IP/房间/assigned_at，不占新地址。
	again, err := c.host.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomAID)
	if err != nil || again.MyLease == nil || again.MyLease.IP != "10.42.0.10" || again.MyLease.AssignedAt != hvs.MyLease.AssignedAt {
		t.Fatalf("idempotent host JoinVLANAuto changed lease: before=%+v after=%+v err=%v", hvs.MyLease, again.MyLease, err)
	}
	pvs, err := player.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomAID)
	if err != nil || pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.11" || pvs.MyLease.Mode != protocol.VLANModeAuto || pvs.MyLease.OwnerID.String() == "" {
		t.Fatalf("player JoinVLANAuto: lease=%+v err=%v", pvs.MyLease, err)
	}
	playerMID := pvs.MyLease.OwnerID.String()
	_, err = guest.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomAID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	_, err = guest.mgr.RequestVLANLeaseAuto(qaOpCtx(t), nid, roomAID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	avs, err := admin.mgr.JoinVLANStatic(qaOpCtx(t), nid, roomAID, "10.42.0.100")
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.0.100" || avs.MyLease.Mode != protocol.VLANModeStatic {
		t.Fatalf("admin JoinVLANStatic .100: lease=%+v err=%v", avs.MyLease, err)
	}
	adminMID := avs.MyLease.OwnerID.String()
	// 静态冲突（房主当前持有 .10，请求已被管理员占用的 .100）。
	_, err = c.host.mgr.RequestVLANLeaseStatic(qaOpCtx(t), nid, roomAID, "10.42.0.100")
	qaExpectErrCode(t, err, protocol.CodeVLANIPConflict)
	// 静态范围外/保留地址拒绝。
	for _, ip := range []string{"10.42.0.50", "10.42.0.99", "10.42.0.111", "10.42.0.0", "10.42.0.255"} {
		_, err = c.host.mgr.RequestVLANLeaseStatic(qaOpCtx(t), nid, roomAID, ip)
		qaExpectErrCode(t, err, protocol.CodeVLANIPNotAllowed)
	}
	// 玩家在自己的房间内把自动租约变更为静态 .103；管理员再请求 .103 冲突。
	pvs2, err := player.mgr.RequestVLANLeaseStatic(qaOpCtx(t), nid, roomAID, "10.42.0.103")
	if err != nil || pvs2.MyLease == nil || pvs2.MyLease.IP != "10.42.0.103" || pvs2.MyLease.Mode != protocol.VLANModeStatic {
		t.Fatalf("player RequestVLANLeaseStatic .103: lease=%+v err=%v", pvs2.MyLease, err)
	}
	_, err = admin.mgr.RequestVLANLeaseStatic(qaOpCtx(t), nid, roomAID, "10.42.0.103")
	qaExpectErrCode(t, err, protocol.CodeVLANIPConflict)
	// 成员看到最新租约集合（host .10、player .103、admin .100）。
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLAN(t, m, nid, 6*time.Second, name+" sees 3 latest leases", func(vs client.VLANStatus) bool {
			lp, okP := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, adminMID)
			lm, okM := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
			_, okH := qaVLANLeaseOf(vs, protocol.OwnerTypeHost, "")
			return len(vs.Leases) == 3 && okH && okP && okM && lp.IP == "10.42.0.100" && lm.IP == "10.42.0.103"
		})
	}

	// 6) 全局单房间：玩家已持有 R1 → 加入 R2 VLAN_ALREADY_JOINED；离开 R1 后可加入 R2 并获池首 .10。
	_, err = player.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomBID)
	qaExpectErrCode(t, err, protocol.CodeVLANAlreadyJoined)
	lvs, err := player.mgr.LeaveVLAN(qaOpCtx(t), nid, roomAID)
	if err != nil || lvs.MyLease != nil || lvs.MyRoom != nil || lvs.Active {
		t.Fatalf("player LeaveVLAN R1: status=%s err=%v", qaVLANBrief(lvs, true), err)
	}
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host sees player R1 lease removed", func(vs client.VLANStatus) bool {
		_, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		return !ok && len(vs.Leases) == 2
	})
	bvs, err := player.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomBID)
	if err != nil || bvs.MyLease == nil || bvs.MyLease.IP != "10.42.1.10" || bvs.MyLease.RoomID.String() != roomBID || bvs.MyLease.Mode != protocol.VLANModeAuto {
		t.Fatalf("player JoinVLANAuto R2 after leaving R1: lease=%+v err=%v", bvs.MyLease, err)
	}
	qaWaitVLAN(t, admin.mgr, nid, 6*time.Second, "admin sees player in R2", func(vs client.VLANStatus) bool {
		l, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		return ok && l.RoomID.String() == roomBID && l.IP == "10.42.1.10"
	})
	// 管理员离开 R1 后重新自动加入：固定池最低空闲 .11（玩家原 .11 已释放；房主占 .10）。
	if _, err = admin.mgr.LeaveVLAN(qaOpCtx(t), nid, roomAID); err != nil {
		t.Fatalf("admin LeaveVLAN R1: %v", err)
	}
	aq, err := admin.mgr.JoinVLANAuto(qaOpCtx(t), nid, roomAID)
	if err != nil || aq.MyLease == nil || aq.MyLease.IP != "10.42.0.11" || aq.MyLease.Mode != protocol.VLANModeAuto {
		t.Fatalf("admin rejoin R1 auto should take lowest free .11: lease=%+v err=%v", aq.MyLease, err)
	}
	// 房主在第二网络建房并尝试加入 → 仍因已持有 R1 租约被拒（全局单房间）；原租约不变。
	net2 := c.host.createNetwork("QA VLAN 第二网络")
	nid2 := net2.NetworkID
	qaWaitVLANReady(t, c.host.mgr, nid2, 8*time.Second, "host VLAN ready on second network")
	vs2, err := c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid2, client.VLANRoomInput{Name: "跨网络房间", Subnet: "10.43.0.0/24", PoolStart: "10.43.0.10", PoolEnd: "10.43.0.12"})
	if err != nil {
		t.Fatalf("host create room on second network: %v", err)
	}
	r2n, ok := qaVLANFindRoomByName(vs2, "跨网络房间")
	if !ok {
		t.Fatalf("second-network room missing: %+v", vs2.Rooms)
	}
	_, err = c.host.mgr.JoinVLANAuto(qaOpCtx(t), nid2, r2n.RoomID.String())
	qaExpectErrCode(t, err, protocol.CodeVLANAlreadyJoined)
	h2, _ := c.host.mgr.VLANStatus(nid2)
	if h2.MyLease != nil || h2.Active {
		t.Fatalf("host must not hold second-network lease after rejected join: %s", qaVLANBrief(h2, true))
	}
	hl, _ := c.host.mgr.VLANStatus(nid)
	if hl.MyLease == nil || hl.MyLease.IP != "10.42.0.10" || hl.MyLease.RoomID.String() != roomAID {
		t.Fatalf("host R1 lease changed by rejected cross-network join: %+v", hl.MyLease)
	}
}

// TestQA12_VLANDataPlaneFanoutIsolationAndFiltering 独立验证覆盖层单播/广播/组播扇出、隔离、无出口与源地址过滤。
func TestQA12_VLANDataPlaneFanoutIsolationAndFiltering(t *testing.T) {
	c := newQACluster(t, "QA v0.2.5 VLAN 数据面")
	nid := c.nid
	admin, _ := c.joinAs(t, "DLAdminPC", newQAFP("qa/v025", "dl-admin"), protocol.RoleAdmin)
	player, _ := c.joinAs(t, "DLPlayerPC", newQAFP("qa/v025", "dl-player"), protocol.RolePlayer)
	other, _ := c.joinAs(t, "DLOtherRoomPC", newQAFP("qa/v025", "dl-other"), protocol.RolePlayer)
	guest, _ := c.joinAs(t, "DLGuestPC", newQAFP("qa/v025", "dl-guest"), protocol.RoleGuest)
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "other": other.mgr, "guest": guest.mgr} {
		qaWaitVLANReady(t, m, nid, 8*time.Second, name+" VLAN readiness")
	}
	vs, err := c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "R1", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110"})
	if err != nil {
		t.Fatalf("create R1: %v", err)
	}
	roomR1, _ := qaVLANFindRoomByName(vs, "R1")
	vs, err = c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "R2", Subnet: "10.43.0.0/24", PoolStart: "10.43.0.10", PoolEnd: "10.43.0.20"})
	if err != nil {
		t.Fatalf("create R2: %v", err)
	}
	roomR2, _ := qaVLANFindRoomByName(vs, "R2")
	r1, r2 := roomR1.RoomID.String(), roomR2.RoomID.String()
	for name, m := range map[string]*client.Manager{"admin": admin.mgr, "player": player.mgr, "other": other.mgr, "guest": guest.mgr} {
		qaWaitVLAN(t, m, nid, 6*time.Second, name+" sees R1/R2", func(vs client.VLANStatus) bool {
			_, a := vs.FindRoom(r1)
			_, b := vs.FindRoom(r2)
			return a && b
		})
	}
	// R1：host .10、admin .11、player .12；R2：other .10；guest 无租约。
	joinAuto := func(name string, m *client.Manager, rid, wantIP string) {
		t.Helper()
		got, err := m.JoinVLANAuto(qaOpCtx(t), nid, rid)
		if err != nil || got.MyLease == nil || got.MyLease.IP != wantIP || !got.Active {
			t.Fatalf("%s JoinVLANAuto %s: lease=%+v active=%v err=%v", name, qaShort(rid), got.MyLease, got.Active, err)
		}
		qaWaitVLANActive(t, m, nid, 6*time.Second, name+" active")
	}
	joinAuto("host", c.host.mgr, r1, "10.42.0.10")
	joinAuto("admin", admin.mgr, r1, "10.42.0.11")
	joinAuto("player", player.mgr, r1, "10.42.0.12")
	joinAuto("other", other.mgr, r2, "10.43.0.10")
	// 等待所有在线租约者互相看到租约（确保服务端房间转发目标表已完整）。
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host sees 4 leases across rooms", func(vs client.VLANStatus) bool { return len(vs.Leases) == 4 })

	hin := qaVLANNewInbox(t, c.host.mgr)
	ain := qaVLANNewInbox(t, admin.mgr)
	pin := qaVLANNewInbox(t, player.mgr)
	oin := qaVLANNewInbox(t, other.mgr)
	gin := qaVLANNewInbox(t, guest.mgr)

	// 1) 单播 host(.10)→admin(.11)：仅 admin 收到，元数据与字节完全一致；大包 1400B 两片重组。
	uni := qaVLANPacket(t, "10.42.0.10", "10.42.0.11", []byte("qa-v025-unicast"))
	if err := c.host.mgr.SendVLANPacket(nid, uni); err != nil {
		t.Fatalf("host SendVLANPacket unicast: %v", err)
	}
	got := ain.waitExact(t, 8*time.Second, "admin receives unicast", uni)
	if got.NetworkID != nid || got.RoomID != r1 || got.SrcIP != "10.42.0.10" || got.DstIP != "10.42.0.11" || !bytes.Equal(got.Packet, uni) {
		t.Fatalf("unicast metadata/content mismatch: %+v", got)
	}
	pin.expectNone(t, 80*time.Millisecond, "player in same room must not get unicast to admin", uni)
	oin.expectNone(t, 50*time.Millisecond, "other room must not get R1 unicast", uni)
	hin.expectNone(t, 40*time.Millisecond, "sender must not receive own unicast", uni)
	gin.expectNone(t, 40*time.Millisecond, "guest without lease must not receive unicast", uni)
	big := qaVLANPacket(t, "10.42.0.10", "10.42.0.11", qaVLANPayload(0x31, 1380))
	if len(big) != 1400 {
		t.Fatalf("large test packet len=%d, want 1400", len(big))
	}
	if err := c.host.mgr.SendVLANPacket(nid, big); err != nil {
		t.Fatalf("host SendVLANPacket 1400B: %v", err)
	}
	ain.waitExact(t, 8*time.Second, "admin receives reassembled 1400B unicast", big)
	pin.expectNone(t, 60*time.Millisecond, "player must not get large unicast", big)

	// 2) 子网定向广播 10.42.0.255：R1 其他两人收到，发送者/R2/访客不收到。
	bcast := qaVLANPacket(t, "10.42.0.10", "10.42.0.255", []byte("qa-subnet-broadcast"))
	if err := c.host.mgr.SendVLANPacket(nid, bcast); err != nil {
		t.Fatalf("host SendVLANPacket subnet broadcast: %v", err)
	}
	ain.waitExact(t, 8*time.Second, "admin receives subnet broadcast", bcast)
	pin.waitExact(t, 8*time.Second, "player receives subnet broadcast", bcast)
	hin.expectNone(t, 80*time.Millisecond, "sender must not receive own subnet broadcast", bcast)
	oin.expectNone(t, 60*time.Millisecond, "other room must not receive R1 subnet broadcast", bcast)
	gin.expectNone(t, 40*time.Millisecond, "guest must not receive subnet broadcast", bcast)

	// 3) 受限广播 255.255.255.255（admin .11 发送）：R1 其他两人收到，发送者/R2 不收到。
	limited := qaVLANPacket(t, "10.42.0.11", "255.255.255.255", []byte("qa-limited-broadcast"))
	if err := admin.mgr.SendVLANPacket(nid, limited); err != nil {
		t.Fatalf("admin SendVLANPacket limited broadcast: %v", err)
	}
	hin.waitExact(t, 8*time.Second, "host receives limited broadcast", limited)
	pin.waitExact(t, 8*time.Second, "player receives limited broadcast", limited)
	ain.expectNone(t, 80*time.Millisecond, "sender must not receive own limited broadcast", limited)
	oin.expectNone(t, 50*time.Millisecond, "other room must not receive limited broadcast", limited)
	gin.expectNone(t, 40*time.Millisecond, "guest must not receive limited broadcast", limited)

	// 4) IPv4 组播 mDNS 224.0.0.251 / SSDP 239.255.255.250（player .12 发送）：R1 其他两人收到，发送者/R2 不收到。
	for _, dst := range []string{"224.0.0.251", "239.255.255.250"} {
		mc := qaVLANPacket(t, "10.42.0.12", dst, []byte("qa-multicast-"+dst))
		if err := player.mgr.SendVLANPacket(nid, mc); err != nil {
			t.Fatalf("player SendVLANPacket multicast %s: %v", dst, err)
		}
		hv := hin.waitExact(t, 8*time.Second, "host receives multicast "+dst, mc)
		av := ain.waitExact(t, 8*time.Second, "admin receives multicast "+dst, mc)
		if hv.DstIP != dst || av.DstIP != dst || hv.SrcIP != "10.42.0.12" {
			t.Fatalf("multicast metadata wrong: host=%+v admin=%+v", hv, av)
		}
		pin.expectNone(t, 80*time.Millisecond, "sender must not receive own multicast "+dst, mc)
		oin.expectNone(t, 50*time.Millisecond, "other room must not receive multicast "+dst, mc)
		gin.expectNone(t, 40*time.Millisecond, "guest must not receive multicast "+dst, mc)
	}

	// 5) 无出口网关：发往公网/网络地址的包服务端丢弃；合法单播作哨兵确定性确认未交付。
	for _, dst := range []string{"203.0.113.10", "10.42.0.0", "10.42.0.254", "240.0.0.1", "169.254.1.1"} {
		bad := qaVLANPacket(t, "10.42.0.10", dst, []byte("qa-no-exit-"+dst))
		if err := c.host.mgr.SendVLANPacket(nid, bad); err != nil {
			t.Fatalf("client should hand valid IPv4 dst %s to server for drop: %v", dst, err)
		}
		sentinel := qaVLANPacket(t, "10.42.0.10", "10.42.0.11", []byte("qa-sentinel-"+dst))
		if err := c.host.mgr.SendVLANPacket(nid, sentinel); err != nil {
			t.Fatalf("host sentinel after %s: %v", dst, err)
		}
		ain.waitExact(t, 8*time.Second, "admin sentinel after invalid dst "+dst, sentinel)
		ain.expectNone(t, 80*time.Millisecond, "admin must not receive packet to "+dst, bad)
		pin.expectNone(t, 80*time.Millisecond, "player must not receive packet to "+dst, bad)
		oin.expectNone(t, 60*time.Millisecond, "other room must not receive packet to "+dst, bad)
		hin.expectNone(t, 40*time.Millisecond, "sender must not receive packet to "+dst, bad)
		gin.expectNone(t, 40*time.Millisecond, "guest must not receive packet to "+dst, bad)
	}

	// 6) 客户端源地址校验：源必须等于当前租约 IP；拒绝且不发送；访客无资格发送。
	stBefore, _ := c.host.mgr.VLANDataStats(nid)
	spoof := qaVLANPacket(t, "10.42.0.11", "10.42.0.12", []byte("qa-spoofed-source"))
	err = c.host.mgr.SendVLANPacket(nid, spoof)
	qaExpectErrCode(t, err, client.ErrCodeInvalidArgument)
	stAfter, _ := c.host.mgr.VLANDataStats(nid)
	if stAfter.SendRejected <= stBefore.SendRejected {
		t.Fatalf("spoofed-source send must increment SendRejected: before=%+v after=%+v", stBefore, stAfter)
	}
	ain.expectNone(t, 60*time.Millisecond, "spoofed-source packet must not reach admin", spoof)
	pin.expectNone(t, 60*time.Millisecond, "spoofed-source packet must not reach player", spoof)
	badChecksum := append([]byte(nil), uni...)
	badChecksum[10] ^= 0xff
	err = c.host.mgr.SendVLANPacket(nid, badChecksum)
	qaExpectErrCode(t, err, client.ErrCodeInvalidArgument)
	guestPkt := qaVLANPacket(t, "10.42.0.10", "10.42.0.255", []byte("qa-guest-send"))
	err = guest.mgr.SendVLANPacket(nid, guestPkt)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	// 统计：发送方有成功计数且有拒绝计数；R2 成员未收到 R1 的任何包。
	if hs, ok := c.host.mgr.VLANDataStats(nid); !ok || hs.PacketsSent == 0 || hs.SendRejected == 0 {
		t.Fatalf("host VLAN data stats unexpected: ok=%v stats=%+v", ok, hs)
	}
	if os, ok := other.mgr.VLANDataStats(nid); !ok || os.PacketsReceived != 0 {
		t.Fatalf("other-room member received R1 traffic? ok=%v stats=%+v", ok, os)
	}
}

// TestQA12_VLANPersistenceCleanupAndReconnect 独立验证重启持久化/转发恢复、成员重连、角色保留/降级/踢出/删网络清理。
func TestQA12_VLANPersistenceCleanupAndReconnect(t *testing.T) {
	c := newQACluster(t, "QA v0.2.5 VLAN 生命周期")
	env := c.env
	nid := c.nid
	admin, adminMID := c.joinAs(t, "LifeAdminPC", newQAFP("qa/v025", "life-admin"), protocol.RoleAdmin)
	player, playerMID := c.joinAs(t, "LifePlayerPC", newQAFP("qa/v025", "life-player"), protocol.RolePlayer)
	guest, _ := c.joinAs(t, "LifeGuestPC", newQAFP("qa/v025", "life-guest"), protocol.RoleGuest)
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLANReady(t, m, nid, 8*time.Second, name+" VLAN readiness")
	}
	vs, err := c.host.mgr.CreateVLANRoom(qaOpCtx(t), nid, client.VLANRoomInput{Name: "持久房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110"})
	if err != nil {
		t.Fatalf("host CreateVLANRoom: %v", err)
	}
	room, ok := qaVLANFindRoomByName(vs, "持久房间")
	if !ok {
		t.Fatalf("room missing after create: %+v", vs.Rooms)
	}
	rid := room.RoomID.String()
	for name, m := range map[string]*client.Manager{"admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLAN(t, m, nid, 6*time.Second, name+" sees room", func(vs client.VLANStatus) bool { _, ok := vs.FindRoom(rid); return ok })
	}
	pj, err := player.mgr.JoinVLANAuto(qaOpCtx(t), nid, rid)
	if err != nil || pj.MyLease == nil || pj.MyLease.IP != "10.42.0.10" {
		t.Fatalf("player JoinVLANAuto: lease=%+v err=%v", pj.MyLease, err)
	}
	aj, err := admin.mgr.JoinVLANStatic(qaOpCtx(t), nid, rid, "10.42.0.100")
	if err != nil || aj.MyLease == nil || aj.MyLease.IP != "10.42.0.100" {
		t.Fatalf("admin JoinVLANStatic: lease=%+v err=%v", aj.MyLease, err)
	}
	for name, m := range map[string]*client.Manager{"player": player.mgr, "admin": admin.mgr} {
		qaWaitVLANActive(t, m, nid, 6*time.Second, name+" active before restart")
	}
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host sees both leases", func(vs client.VLANStatus) bool {
		lp, okP := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		la, okA := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, adminMID)
		return len(vs.Leases) == 2 && okP && okA && lp.IP == "10.42.0.10" && la.IP == "10.42.0.100"
	})

	// 1) 服务端优雅重启：四个客户端自动重连+新快照；房间/租约/转发恢复。
	targets := []qaReconnectClient{
		{name: "host", mgr: c.host.mgr, nid: nid},
		{name: "admin", mgr: admin.mgr, nid: nid},
		{name: "player", mgr: player.mgr, nid: nid},
		{name: "guest", mgr: guest.mgr, nid: nid},
	}
	revBefore := map[string]uint64{}
	for _, tgt := range targets {
		st, ok := tgt.mgr.Status(tgt.nid)
		if !ok || st.State != client.StateOnline || !st.Connected || !st.HasSnapshot || !st.Snapshot.Host.Online {
			t.Fatalf("%s not online/full snapshot before server restart", tgt.name)
		}
		revBefore[tgt.name] = st.Revision
	}
	env.restartWithClients(targets...)
	for _, tgt := range targets {
		name, minRev := tgt.name, revBefore[tgt.name]+1
		qaWaitStatus(t, tgt.mgr, tgt.nid, 20*time.Second, name+" auto-reconnect after server restart with new revision", func(s client.NetworkStatus) bool {
			return s.State == client.StateOnline && s.Connected && s.HasSnapshot && s.Snapshot.Host.Online && s.Revision >= minRev
		})
	}
	for name, m := range map[string]*client.Manager{"host": c.host.mgr, "admin": admin.mgr, "player": player.mgr, "guest": guest.mgr} {
		qaWaitVLANReady(t, m, nid, 10*time.Second, name+" VLAN resynced after server restart")
	}
	hVLAN := qaVLANFromStatus(t, c.host.mgr, nid)
	hp, ok := qaVLANLeaseOf(hVLAN, protocol.OwnerTypeMember, playerMID)
	ha, okA := qaVLANLeaseOf(hVLAN, protocol.OwnerTypeMember, adminMID)
	if !ok || !okA || hp.IP != "10.42.0.10" || ha.IP != "10.42.0.100" || hp.RoomID.String() != rid || len(hVLAN.Rooms) != 1 {
		t.Fatalf("VLAN state not restored after server restart: player=%+v(%v) admin=%+v(%v)", hp, ok, ha, okA)
	}
	pjAfter := qaWaitVLANActive(t, player.mgr, nid, 10*time.Second, "player lease restored/active after restart")
	ajAfter := qaWaitVLANActive(t, admin.mgr, nid, 10*time.Second, "admin lease restored/active after restart")
	if pjAfter.MyLease.IP != "10.42.0.10" || ajAfter.MyLease.IP != "10.42.0.100" {
		t.Fatalf("lease IP changed across restart: player=%+v admin=%+v", pjAfter.MyLease, ajAfter.MyLease)
	}
	ain := qaVLANNewInbox(t, admin.mgr)
	afterRestart := qaVLANPacket(t, "10.42.0.10", "10.42.0.100", []byte("qa-after-server-restart"))
	if err := player.mgr.SendVLANPacket(nid, afterRestart); err != nil {
		t.Fatalf("player send after server restart: %v", err)
	}
	ain.waitExact(t, 8*time.Second, "admin receives VLAN unicast after server restart", afterRestart)

	// 2) admin↔player 角色变更保留租约；admin→player 仍 Active。
	c.setRole(t, c.host, admin, adminMID, protocol.RolePlayer)
	qaWaitVLANActive(t, admin.mgr, nid, 6*time.Second, "admin demoted to player retains active lease")
	if got := qaStatus(t, admin.mgr, nid).VLAN.MyLease; got == nil || got.IP != "10.42.0.100" || got.RoomID.String() != rid {
		t.Fatalf("admin→player changed lease: %+v", got)
	}
	c.setRole(t, c.host, admin, adminMID, protocol.RoleAdmin)
	qaWaitVLANActive(t, admin.mgr, nid, 6*time.Second, "player promoted back to admin retains active lease")
	if got := qaStatus(t, admin.mgr, nid).VLAN.MyLease; got == nil || got.IP != "10.42.0.100" {
		t.Fatalf("player→admin changed lease: %+v", got)
	}

	// 3) 成员真实退出（Manager.Close）后同一数据目录重开：租约保留（离线保留），重连恢复转发。
	player.close()
	// 离线期间租约仍保留在服务端快照。
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host retains offline player lease", func(vs client.VLANStatus) bool {
		l, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		return ok && l.IP == "10.42.0.10"
	})
	player.reopen("")
	if err := player.mgr.StartNetwork(nid); err != nil {
		t.Fatalf("player StartNetwork after reopen: %v", err)
	}
	presumed := qaWaitVLANActive(t, player.mgr, nid, 10*time.Second, "player lease active after reopen/StartNetwork")
	if presumed.MyLease.IP != "10.42.0.10" || presumed.MyLease.RoomID.String() != rid {
		t.Fatalf("player lease changed after reopen: %+v", presumed.MyLease)
	}
	qaWaitVLANActive(t, admin.mgr, nid, 6*time.Second, "admin still active after player reconnect")
	afterReconnect := qaVLANPacket(t, "10.42.0.10", "10.42.0.100", []byte("qa-after-player-reopen"))
	if err := player.mgr.SendVLANPacket(nid, afterReconnect); err != nil {
		t.Fatalf("player send after reopen: %v", err)
	}
	ain.waitExact(t, 8*time.Second, "admin receives VLAN unicast after player reopen", afterReconnect)

	// 4) 降级为访客：租约删除并广播、Active=false、发送被拒；其他租约不受影响。
	c.setRole(t, c.host, player, playerMID, protocol.RoleGuest)
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host removes demoted player lease", func(vs client.VLANStatus) bool {
		_, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		return !ok && len(vs.Leases) == 1
	})
	qaWaitVLAN(t, admin.mgr, nid, 6*time.Second, "admin sees demoted player lease removed", func(vs client.VLANStatus) bool {
		_, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, playerMID)
		return !ok
	})
	dvs := qaWaitVLAN(t, player.mgr, nid, 6*time.Second, "demoted player VLAN no lease/inactive", func(vs client.VLANStatus) bool {
		return vs.MyLease == nil && !vs.Active && !vs.CanJoin
	})
	_ = dvs
	oldLeasePkt := qaVLANPacket(t, "10.42.0.10", "10.42.0.100", []byte("qa-demoted-player-send"))
	err = player.mgr.SendVLANPacket(nid, oldLeasePkt)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	ain.expectNone(t, 80*time.Millisecond, "demoted guest's packet must not reach admin", oldLeasePkt)
	if al, ok := qaVLANLeaseOf(qaVLANFromStatus(t, c.host.mgr, nid), protocol.OwnerTypeMember, adminMID); !ok || al.IP != "10.42.0.100" {
		t.Fatalf("demoting player disturbed admin lease: %+v ok=%v", al, ok)
	}
	// 重新提升为玩家：可再次加入并获最低空闲 .10。
	c.setRole(t, c.host, player, playerMID, protocol.RolePlayer)
	qaWaitVLAN(t, player.mgr, nid, 6*time.Second, "promoted player CanJoin again", func(vs client.VLANStatus) bool { return vs.Connected && vs.CanJoin && vs.MyLease == nil })
	req, err := player.mgr.JoinVLANAuto(qaOpCtx(t), nid, rid)
	if err != nil || req.MyLease == nil || req.MyLease.IP != "10.42.0.10" || !req.Active {
		t.Fatalf("re-promoted player JoinVLANAuto: lease=%+v active=%v err=%v", req.MyLease, req.Active, err)
	}
	qaWaitVLANActive(t, player.mgr, nid, 6*time.Second, "re-promoted player active")

	// 5) 踢出成员：其租约删除、房间仍在、其余租约不变。
	victim, victimMID := c.joinAs(t, "LifeVictimPC", newQAFP("qa/v025", "life-victim"), protocol.RolePlayer)
	qaWaitVLANReady(t, victim.mgr, nid, 6*time.Second, "victim VLAN ready")
	vv, err := victim.mgr.JoinVLANAuto(qaOpCtx(t), nid, rid)
	if err != nil || vv.MyLease == nil || vv.MyLease.IP != "10.42.0.11" {
		t.Fatalf("victim JoinVLANAuto should take lowest free .11: lease=%+v err=%v", vv.MyLease, err)
	}
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host sees victim lease .11", func(vs client.VLANStatus) bool {
		l, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, victimMID)
		return ok && l.IP == "10.42.0.11" && len(vs.Leases) == 3
	})
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), nid, victimMID); err != nil {
		t.Fatalf("host KickMember(victim): %v", err)
	}
	qaWaitStatus(t, victim.mgr, nid, 8*time.Second, "victim terminal KICKED", func(s client.NetworkStatus) bool {
		return s.Terminal && s.State == client.StateError && s.ErrorCode == client.ErrCodeKicked
	})
	qaWaitVLAN(t, c.host.mgr, nid, 6*time.Second, "host removes kicked victim lease and keeps room", func(vs client.VLANStatus) bool {
		_, okV := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, victimMID)
		_, okRoom := vs.FindRoom(rid)
		return !okV && okRoom && len(vs.Leases) == 2
	})
	qaWaitVLAN(t, admin.mgr, nid, 6*time.Second, "admin sees kicked victim lease removed", func(vs client.VLANStatus) bool {
		_, ok := qaVLANLeaseOf(vs, protocol.OwnerTypeMember, victimMID)
		return !ok
	})

	// 6) 只有房主显式 DeleteHostNetwork 才销毁网络：成员终态 NETWORK_DELETED、状态清理。
	statePath := env.stateFilePath()
	if err := c.host.mgr.DeleteHostNetwork(qaOpCtx(t), nid); err != nil {
		t.Fatalf("host DeleteHostNetwork: %v", err)
	}
	for name, cl := range map[string]*qaClient{"admin": admin, "player": player, "guest": guest} {
		qaWaitStatus(t, cl.mgr, nid, 10*time.Second, name+" terminal NETWORK_DELETED", func(s client.NetworkStatus) bool {
			return s.State == client.StateError && s.Terminal && s.ErrorCode == client.ErrCodeNetworkDeleted
		})
	}
	if _, ok := c.host.mgr.VLANStatus(nid); ok {
		t.Fatal("host VLAN status still present after network delete")
	}
	if _, ok := c.host.mgr.Status(nid); ok {
		t.Fatal("host network status still present after delete")
	}
	stateRawBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state file after delete: %v", err)
	}
	stateRaw := string(stateRawBytes)
	if strings.Contains(stateRaw, nid) || strings.Contains(strings.ToLower(stateRaw), rid) {
		t.Fatal("deleted network/room ids still present in persisted state")
	}
}
