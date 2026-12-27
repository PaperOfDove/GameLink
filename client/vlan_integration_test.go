package client

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/server"
)

// 本文件是客户端 VLAN/扩展核心对**真实 gamelink/2 服务端**（server.New 进程内，仅 127.0.0.1）的集成测试：
// 能力查询/旧服务端不支持（fake 旧服务端）、房间 CRUD 权限/校验/冲突、加入离开/全局单房间/访客拒绝、
// 自动池/静态租约/冲突/幂等/上限、持久化与断线/重启重连、角色降级/踢出清理、覆盖层数据面
// （单播/子网广播/受限广播/组播/房间隔离/无出口/离线保留/重连恢复）、并发与关闭安全。

const vlanTestTimeout = 8 * time.Second

func waitVLANStatus(t *testing.T, m *Manager, nid string, timeout time.Duration, what string, cond func(VLANStatus) bool) VLANStatus {
	t.Helper()
	var last VLANStatus
	var ok bool
	deadline := time.Now().Add(timeout)
	for {
		last, ok = m.VLANStatus(nid)
		if ok && cond(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (ok=%v connected=%v capKnown=%v supported=%v synced=%v stateKnown=%v active=%v rooms=%d leases=%d myLease=%v reason=%q updated=%d)",
				what, ok, last.Connected, last.CapabilityKnown, last.Supported, last.Synced, last.StateKnown, last.Active, len(last.Rooms), len(last.Leases), last.MyLease, last.UnsupportedReason, last.UpdatedAt)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitVLANReady(t *testing.T, m *Manager, nid string) VLANStatus {
	t.Helper()
	return waitVLANStatus(t, m, nid, vlanTestTimeout, "VLAN synced/ready", func(vs VLANStatus) bool {
		return vs.Connected && vs.CapabilityKnown && vs.Supported && vs.Capability != nil && vs.Synced && vs.StateKnown
	})
}

func waitVLANActive(t *testing.T, m *Manager, nid string) VLANStatus {
	t.Helper()
	return waitVLANStatus(t, m, nid, vlanTestTimeout, "VLAN active with lease", func(vs VLANStatus) bool {
		return vs.Active && vs.MyLease != nil && vs.MyRoom != nil && vs.Connected && vs.Synced
	})
}

func expectCode(t *testing.T, err error, wantCode string, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected error %s, got nil", what, wantCode)
	}
	if got := ErrorCode(err); got != wantCode {
		t.Fatalf("%s: error code = %s (%v), want %s", what, got, err, wantCode)
	}
}

func vlanCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func roomInputMain() VLANRoomInput {
	return VLANRoomInput{Name: "主房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110"}
}

// clusterWithRoles 建好房主网络并加入三名成员：admin（管理员）、player（玩家）、guest（访客），均已完成 VLAN 同步。
type vlanCluster struct {
	*cluster
	admin  *testClient
	player *testClient
	guest  *testClient
	adminM string
	playM  string
	guestM string
}

func newVLANCluster(t *testing.T, withMembers bool) *vlanCluster {
	t.Helper()
	c := newCluster(t, "vlan")
	vc := &vlanCluster{cluster: c}
	waitVLANReady(t, c.host.mgr, c.nid)
	if !withMembers {
		return vc
	}
	vc.admin, _ = c.join(t, "AdminPC", newFP("test/vlan-admin"))
	vc.adminM = vlanMyMemberID(t, vc.admin, c.nid)
	c.setRole(t, vc.admin, vc.adminM, protocol.RoleAdmin)
	vc.player, _ = c.join(t, "PlayerPC", newFP("test/vlan-player"))
	vc.playM = vlanMyMemberID(t, vc.player, c.nid)
	c.setRole(t, vc.player, vc.playM, protocol.RolePlayer)
	vc.guest, _ = c.join(t, "GuestPC", newFP("test/vlan-guest"))
	vc.guestM = vlanMyMemberID(t, vc.guest, c.nid)
	for _, m := range []*Manager{vc.admin.mgr, vc.player.mgr, vc.guest.mgr} {
		waitVLANReady(t, m, c.nid)
	}
	return vc
}

func vlanMyMemberID(t *testing.T, c *testClient, nid string) string {
	t.Helper()
	st, ok := c.mgr.Status(nid)
	if !ok || st.MyMemberID == "" {
		t.Fatalf("member id missing for %s (ok=%v)", c.name, ok)
	}
	return st.MyMemberID
}

func waitEventMatching(t *testing.T, ch <-chan Event, timeout time.Duration, what string, cond func(Event) bool) Event {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatalf("event channel closed while waiting for %s", what)
			}
			if cond(ev) {
				return ev
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for event: %s", what)
		}
	}
}

func TestVLANCapabilitiesQueryAndGuestStatus(t *testing.T) {
	vc := newVLANCluster(t, false)
	h := vc.host
	nid := vc.nid
	ctx := vlanCtx(t)

	// 1) 房主 HELLO 后自动获得服务端 VLAN 能力，绑定网络后完成 VLAN_ROOM_LIST 初始同步。
	vs := waitVLANReady(t, h.mgr, nid)
	if !vs.CapabilityKnown || !vs.Supported || vs.Capability == nil {
		t.Fatalf("host VLAN capability not detected: %+v", vs)
	}
	def := protocol.DefaultVLANCapability()
	if *vs.Capability != def {
		t.Fatalf("host capability = %+v, want default %+v", *vs.Capability, def)
	}
	if !protocol.HasCapability(vs.Capabilities, protocol.CapabilityVLAN) {
		t.Fatalf("host capabilities = %v, want contain vlan", vs.Capabilities)
	}
	if vs.Active || vs.MyLease != nil || vs.MyRoom != nil {
		t.Fatalf("fresh host VLAN status should have no lease/active: %+v", vs)
	}
	if vs.Rooms == nil || vs.Leases == nil || len(vs.Rooms) != 0 || len(vs.Leases) != 0 {
		t.Fatalf("fresh VLAN snapshot must be non-nil empty arrays: rooms=%v leases=%v", vs.Rooms, vs.Leases)
	}
	if !vs.CanManageRooms || !vs.CanJoin {
		t.Fatalf("host should be able to manage/join: %+v", vs)
	}
	if vs.UnsupportedReason != "" {
		t.Fatalf("supported host should have no unsupported reason: %q", vs.UnsupportedReason)
	}

	// 2) NetworkStatus.VLAN / Permissions 同步暴露。
	st, ok := h.mgr.Status(nid)
	if !ok || st.VLAN == nil {
		t.Fatalf("NetworkStatus.VLAN missing")
	}
	if !st.VLAN.Supported || !st.VLAN.Synced || st.VLAN.Capability == nil || *st.VLAN.Capability != def {
		t.Fatalf("NetworkStatus.VLAN = %+v", *st.VLAN)
	}
	if !st.Permissions.CanManageVLANRooms || !st.Permissions.CanJoinVLAN {
		t.Fatalf("host Permissions VLAN flags wrong: %+v", st.Permissions)
	}

	// 3) CAPABILITY_QUERY 复核成功并返回能力（来源 query）。
	caps, err := h.mgr.QueryCapabilities(ctx, nid)
	if err != nil {
		t.Fatalf("QueryCapabilities(host): %v", err)
	}
	if !caps.VLANSupported || caps.Source != "query" || caps.VLAN == nil || *caps.VLAN != def || !protocol.HasCapability(caps.Capabilities, protocol.CapabilityVLAN) {
		t.Fatalf("QueryCapabilities = %+v, want supported via query with default capability", caps)
	}

	// 4) 成员加入后同样获得能力与初始同步；访客只读：可查询/查看房间但不可管理/加入/变更租约。
	vc2 := newVLANCluster(t, true)
	if vc2.adminM == "" || vc2.playM == "" || vc2.guestM == "" {
		t.Fatalf("member ids missing")
	}
	g := vc2.guest
	gvs := waitVLANReady(t, g.mgr, vc2.nid)
	if !gvs.Supported || gvs.Active || gvs.CanManageRooms || gvs.CanJoin {
		t.Fatalf("guest VLAN status should be read-only supported: %+v", gvs)
	}
	gst, _ := g.mgr.Status(vc2.nid)
	if gst.Permissions.CanManageVLANRooms || gst.Permissions.CanJoinVLAN {
		t.Fatalf("guest Permissions VLAN flags must be false: %+v", gst.Permissions)
	}
	gcaps, err := g.mgr.QueryCapabilities(ctx, vc2.nid)
	if err != nil || !gcaps.VLANSupported || gcaps.Source != "query" {
		t.Fatalf("guest QueryCapabilities = %+v err=%v", gcaps, err)
	}

	// 5) 参数/状态错误映射（不发送非法请求）。
	_, err = h.mgr.QueryCapabilities(ctx, "not-a-network-id")
	expectCode(t, err, ErrCodeInvalidArgument, "QueryCapabilities invalid network id")
	_, err = h.mgr.QueryCapabilities(ctx, "00112233445566778899aabbccddeeff")
	expectCode(t, err, ErrCodeNetworkNotFound, "QueryCapabilities unknown network")
	if _, ok := h.mgr.VLANStatus("nope"); ok {
		t.Fatalf("VLANStatus invalid id should return false")
	}
	if _, ok := h.mgr.VLANStatus("00112233445566778899aabbccddeeff"); ok {
		t.Fatalf("VLANStatus unknown network should return false")
	}
	// 已取消/超时的 ctx → CANCELED / TIMEOUT。
	cctx, ccancel := context.WithCancel(ctx)
	ccancel()
	_, err = h.mgr.QueryCapabilities(cctx, nid)
	expectCode(t, err, ErrCodeCanceled, "QueryCapabilities canceled ctx")
	_, err = h.mgr.RefreshVLAN(cctx, nid)
	expectCode(t, err, ErrCodeCanceled, "RefreshVLAN canceled ctx")
	tctx, tcancel := context.WithTimeout(ctx, time.Nanosecond)
	defer tcancel()
	time.Sleep(2 * time.Millisecond)
	_, err = h.mgr.RefreshVLAN(tctx, nid)
	expectCode(t, err, ErrCodeTimeout, "RefreshVLAN timed out ctx")
}

func TestVLANRoomCRUDPermissionsValidationAndConflicts(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player, guest := vc.host, vc.admin, vc.player, vc.guest
	nid := vc.nid
	ctx := vlanCtx(t)

	// 房主订阅事件：创建成功后应收到携带全量 VLANStatus 的 EventVLAN。
	events := h.mgr.Subscribe()
	defer h.mgr.Unsubscribe(events)

	// 1) 房主创建主房间。
	vs, err := h.mgr.CreateVLANRoom(ctx, nid, roomInputMain())
	if err != nil {
		t.Fatalf("host CreateVLANRoom: %v", err)
	}
	if len(vs.Rooms) != 1 {
		t.Fatalf("rooms after create = %d, want 1", len(vs.Rooms))
	}
	roomA := vs.Rooms[0]
	if roomA.RoomID.IsZero() || roomA.NetworkID.String() != nid || roomA.Name != "主房间" || roomA.Subnet != "10.42.0.0/24" ||
		roomA.PoolStart != "10.42.0.10" || roomA.PoolEnd != "10.42.0.20" || roomA.StaticStart != "10.42.0.100" || roomA.StaticEnd != "10.42.0.110" ||
		roomA.CreatedAt <= 0 || roomA.UpdatedAt < roomA.CreatedAt {
		t.Fatalf("created room fields wrong: %+v", roomA)
	}
	if len(vs.Leases) != 0 {
		t.Fatalf("new room should have no leases, got %d", len(vs.Leases))
	}
	// EventVLAN（含 VLAN 指针副本）已在订阅通道中。
	ev := waitEventMatching(t, events, vlanTestTimeout, "EventVLAN after room create", func(ev Event) bool {
		return ev.Type == EventVLAN && ev.NetworkID == nid && ev.VLAN != nil && len(ev.VLAN.Rooms) == 1 && ev.VLAN.Rooms[0].RoomID == roomA.RoomID
	})
	if ev.Status == nil || ev.Status.VLAN == nil || ev.Status.VLAN.Rooms[0].RoomID != roomA.RoomID {
		t.Fatalf("EventVLAN should carry matching Status.VLAN: %+v", ev.Status)
	}

	// 所有成员（含访客）通过事件/同步看到房间。
	for _, c := range []*testClient{admin, player, guest} {
		waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, "member sees created room", func(vs VLANStatus) bool {
			return len(vs.Rooms) == 1 && vs.Rooms[0].RoomID == roomA.RoomID
		})
	}

	// 2) 管理员可创建第二个房间（不同子网）。
	vs, err = admin.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "第二房间", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.50"})
	if err != nil {
		t.Fatalf("admin CreateVLANRoom: %v", err)
	}
	if len(vs.Rooms) != 2 {
		t.Fatalf("rooms after admin create = %d, want 2", len(vs.Rooms))
	}
	var roomB protocol.VLANRoom
	for _, r := range vs.Rooms {
		if r.Name == "第二房间" {
			roomB = r
		}
	}
	if roomB.RoomID.IsZero() || roomB.Subnet != "10.42.1.0/24" || roomB.StaticStart != "" || roomB.StaticEnd != "" {
		t.Fatalf("admin-created room wrong: %+v", roomB)
	}
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees admin-created room", func(vs VLANStatus) bool { return len(vs.Rooms) == 2 })

	// 3) 玩家/访客无权 CRUD（FORBIDDEN，本地预检，不改变房间）。
	for _, c := range []*testClient{player, guest} {
		_, err = c.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "越权", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
		expectCode(t, err, protocol.CodeForbidden, c.name+" CreateVLANRoom forbidden")
		_, err = c.mgr.UpdateVLANRoom(ctx, nid, roomA.RoomID.String(), roomInputMain())
		expectCode(t, err, protocol.CodeForbidden, c.name+" UpdateVLANRoom forbidden")
		_, err = c.mgr.DeleteVLANRoom(ctx, nid, roomA.RoomID.String())
		expectCode(t, err, protocol.CodeForbidden, c.name+" DeleteVLANRoom forbidden")
	}
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "rooms unchanged after forbidden ops", func(vs VLANStatus) bool { return len(vs.Rooms) == 2 })

	// 4) 本地参数校验错误码与协议一致。
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "坏子网主机位", Subnet: "10.42.2.1/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
	expectCode(t, err, protocol.CodeVLANInvalidSubnet, "host-bits subnet")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "公网子网", Subnet: "8.8.8.0/24", PoolStart: "8.8.8.10", PoolEnd: "8.8.8.20"})
	expectCode(t, err, protocol.CodeVLANInvalidSubnet, "public subnet")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "前缀过长", Subnet: "10.42.2.0/30", PoolStart: "10.42.2.1", PoolEnd: "10.42.2.2"})
	expectCode(t, err, protocol.CodeVLANInvalidSubnet, "prefix /30")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "静态半截", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20", StaticStart: "10.42.2.100"})
	expectCode(t, err, protocol.CodeVLANInvalidRange, "static only start")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "范围重叠", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20", StaticStart: "10.42.2.15", StaticEnd: "10.42.2.30"})
	expectCode(t, err, protocol.CodeVLANInvalidRange, "static overlaps pool")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "池含网络地址", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.0", PoolEnd: "10.42.2.20"})
	expectCode(t, err, protocol.CodeVLANInvalidRange, "pool includes network address")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "  ", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
	expectCode(t, err, protocol.CodeBadRequest, "invalid room name")
	// 输入本地预检方法直接可用。
	if verr := (roomInputMain()).Validate(); verr != nil {
		t.Fatalf("valid room input rejected: %v", verr)
	}

	// 5) 服务端冲突/不存在错误映射。
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "主房间", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"})
	expectCode(t, err, protocol.CodeVLANRoomNameConflict, "duplicate room name")
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "重叠子网", Subnet: "10.42.0.0/25", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	expectCode(t, err, protocol.CodeVLANSubnetConflict, "overlapping subnet")
	unknownRoom := "0123456789abcdef"
	_, err = h.mgr.UpdateVLANRoom(ctx, nid, unknownRoom, roomInputMain())
	expectCode(t, err, protocol.CodeVLANRoomNotFound, "update unknown room")
	_, err = h.mgr.DeleteVLANRoom(ctx, nid, unknownRoom)
	expectCode(t, err, protocol.CodeVLANRoomNotFound, "delete unknown room")
	_, err = h.mgr.DeleteVLANRoom(ctx, nid, "not-hex")
	expectCode(t, err, ErrCodeInvalidArgument, "delete malformed room id")

	// 6) 房间数量上限（默认每网络 4）。
	// 已有 2 个（10.42.0.0/24、10.42.1.0/24）；再建 2 个达到 4。
	for i, in := range []VLANRoomInput{
		{Name: "第三房间", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"},
		{Name: "第四房间", Subnet: "10.42.3.0/24", PoolStart: "10.42.3.10", PoolEnd: "10.42.3.20"},
	} {
		if _, err = h.mgr.CreateVLANRoom(ctx, nid, in); err != nil {
			t.Fatalf("create room %d failed: %v", i+3, err)
		}
	}
	_, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "第五房间", Subnet: "10.42.4.0/24", PoolStart: "10.42.4.10", PoolEnd: "10.42.4.20"})
	expectCode(t, err, protocol.CodeVLANRoomLimit, "fifth room exceeds limit")
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "four rooms visible", func(vs VLANStatus) bool { return len(vs.Rooms) == 4 })

	// 7) 全量更新：created_at/room_id 不变、updated_at 刷新、字段替换、按 (created_at, room_id) 排序保持。
	time.Sleep(1100 * time.Millisecond) // 让服务端秒级时间戳前进，便于断言 updated_at 刷新。
	upd := VLANRoomInput{Name: "第二房间-改", Subnet: "10.42.5.0/24", PoolStart: "10.42.5.20", PoolEnd: "10.42.5.60", StaticStart: "10.42.5.100", StaticEnd: "10.42.5.120"}
	vs, err = admin.mgr.UpdateVLANRoom(ctx, nid, roomB.RoomID.String(), upd)
	if err != nil {
		t.Fatalf("admin UpdateVLANRoom: %v", err)
	}
	var gotB protocol.VLANRoom
	foundB := false
	for _, r := range vs.Rooms {
		if r.RoomID == roomB.RoomID {
			gotB, foundB = r, true
		}
	}
	if !foundB {
		t.Fatalf("updated room missing from snapshot")
	}
	if gotB.Name != upd.Name || gotB.Subnet != upd.Subnet || gotB.PoolStart != upd.PoolStart || gotB.PoolEnd != upd.PoolEnd || gotB.StaticStart != upd.StaticStart || gotB.StaticEnd != upd.StaticEnd {
		t.Fatalf("updated room fields wrong: %+v", gotB)
	}
	if gotB.CreatedAt != roomB.CreatedAt || gotB.RoomID != roomB.RoomID || gotB.UpdatedAt <= roomB.UpdatedAt {
		t.Fatalf("update must keep created_at/room_id and refresh updated_at: old=%+v new=%+v", roomB, gotB)
	}
	if gotB.UpdatedAt < gotB.CreatedAt {
		t.Fatalf("updated_at < created_at: %+v", gotB)
	}
	// 成员（玩家）看到更新后的房间。
	waitVLANStatus(t, player.mgr, nid, vlanTestTimeout, "player sees updated room", func(vs VLANStatus) bool {
		r, ok := vs.FindRoom(roomB.RoomID.String())
		return ok && r.Name == upd.Name && r.Subnet == upd.Subnet
	})

	// 8) 房间详情（只读缓存）：配置 + 租约列表 + 权限；错误映射。
	d, err := player.mgr.VLANRoomDetail(nid, roomA.RoomID.String())
	if err != nil {
		t.Fatalf("VLANRoomDetail roomA: %v", err)
	}
	if d.Room.RoomID != roomA.RoomID || d.Room.Name != "主房间" || len(d.Leases) != 0 || d.MyLease != nil || d.CanManage || !d.CanJoin {
		t.Fatalf("VLANRoomDetail(roomA) wrong for player: %+v", d)
	}
	hd, err := h.mgr.VLANRoomDetail(nid, roomA.RoomID.String())
	if err != nil || !hd.CanManage || !hd.CanJoin {
		t.Fatalf("VLANRoomDetail host wrong: %+v err=%v", hd, err)
	}
	_, err = player.mgr.VLANRoomDetail(nid, unknownRoom)
	expectCode(t, err, protocol.CodeVLANRoomNotFound, "detail unknown room")
	_, err = player.mgr.VLANRoomDetail(nid, "zz")
	expectCode(t, err, ErrCodeInvalidArgument, "detail malformed room id")
	rooms, err := player.mgr.VLANRooms(nid)
	if err != nil || len(rooms) != 4 {
		t.Fatalf("VLANRooms = %d err=%v, want 4", len(rooms), err)
	}

	// 9) 删除房间（管理员删第三房间；房主删第四房间），其余客户端同步收敛。
	var roomC, roomD protocol.VLANRoom
	for _, r := range vs.Rooms {
		switch r.Name {
		case "第三房间":
			roomC = r
		case "第四房间":
			roomD = r
		}
	}
	if _, err = admin.mgr.DeleteVLANRoom(ctx, nid, roomC.RoomID.String()); err != nil {
		t.Fatalf("admin DeleteVLANRoom: %v", err)
	}
	if _, err = h.mgr.DeleteVLANRoom(ctx, nid, roomD.RoomID.String()); err != nil {
		t.Fatalf("host DeleteVLANRoom: %v", err)
	}
	for _, c := range []*testClient{h, vc.admin, player, guest} {
		waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" converges to 2 rooms", func(vs VLANStatus) bool {
			if len(vs.Rooms) != 2 {
				return false
			}
			for _, r := range vs.Rooms {
				if r.RoomID == roomC.RoomID || r.RoomID == roomD.RoomID {
					return false
				}
			}
			return true
		})
	}
}

func TestVLANJoinLeaseSemanticsGlobalSingleRoomGuestAndStaticConflicts(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player, guest := vc.host, vc.admin, vc.player, vc.guest
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "房间A", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.12", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"})
	if err != nil {
		t.Fatalf("create roomA: %v", err)
	}
	roomA := vs.Rooms[0]
	vs, err = h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "房间B", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.11"})
	if err != nil {
		t.Fatalf("create roomB: %v", err)
	}
	var roomB protocol.VLANRoom
	for _, r := range vs.Rooms {
		if r.Name == "房间B" {
			roomB = r
		}
	}
	if roomA.RoomID.IsZero() || roomB.RoomID.IsZero() {
		t.Fatalf("room ids missing")
	}

	// 访客：加入/变更租约一律 FORBIDDEN；但可刷新只读列表（LEAVE 幂等成功）。
	_, err = guest.mgr.JoinVLANAuto(ctx, nid, roomA.RoomID.String())
	expectCode(t, err, protocol.CodeForbidden, "guest JoinVLANAuto")
	_, err = guest.mgr.JoinVLANStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.100")
	expectCode(t, err, protocol.CodeForbidden, "guest JoinVLANStatic")
	_, err = guest.mgr.RequestVLANLeaseAuto(ctx, nid, roomA.RoomID.String())
	expectCode(t, err, protocol.CodeForbidden, "guest RequestVLANLeaseAuto")
	gvs, err := guest.mgr.RefreshVLAN(ctx, nid)
	if err != nil || len(gvs.Leases) != 0 || len(gvs.Rooms) != 2 {
		t.Fatalf("guest RefreshVLAN = %+v err=%v", gvs, err)
	}
	gvs, err = guest.mgr.LeaveVLAN(ctx, nid, roomA.RoomID.String())
	if err != nil || gvs.MyLease != nil {
		t.Fatalf("guest LEAVE should be idempotent success: %+v err=%v", gvs, err)
	}

	// 参数校验（本地预检，与服务端错误码一致）。
	_, err = player.mgr.JoinVLAN(ctx, nid, roomA.RoomID.String(), VLANJoinOptions{Mode: "bogus"})
	expectCode(t, err, ErrCodeInvalidArgument, "join invalid mode")
	_, err = player.mgr.JoinVLAN(ctx, nid, roomA.RoomID.String(), VLANJoinOptions{Mode: "auto", RequestedIP: "10.42.0.10"})
	expectCode(t, err, protocol.CodeBadRequest, "join auto with requested_ip")
	_, err = player.mgr.JoinVLAN(ctx, nid, roomA.RoomID.String(), VLANJoinOptions{Mode: "static", RequestedIP: "10.42.0.010"})
	expectCode(t, err, protocol.CodeBadRequest, "join static with non-canonical ip")
	_, err = player.mgr.JoinVLAN(ctx, nid, roomA.RoomID.String(), VLANJoinOptions{Mode: "static"})
	expectCode(t, err, protocol.CodeBadRequest, "join static without requested_ip")
	_, err = player.mgr.JoinVLANAuto(ctx, nid, "not-hex")
	expectCode(t, err, ErrCodeInvalidArgument, "join malformed room id")
	_, err = player.mgr.JoinVLANAuto(ctx, nid, "0123456789abcdef")
	expectCode(t, err, protocol.CodeVLANRoomNotFound, "join unknown room")

	// 玩家加入房间A：自动分配最低空闲池地址 .10。
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, roomA.RoomID.String())
	if err != nil {
		t.Fatalf("player JoinVLANAuto: %v", err)
	}
	if pvs.MyLease == nil || pvs.MyRoom == nil || !pvs.Active || pvs.MyLease.IP != "10.42.0.10" || pvs.MyLease.Mode != protocol.VLANModeAuto ||
		pvs.MyLease.RoomID != roomA.RoomID || pvs.MyLease.OwnerType != protocol.OwnerTypeMember || pvs.MyLease.OwnerID.String() != vc.playM ||
		pvs.MyRoom.RoomID != roomA.RoomID || pvs.MyLease.AssignedAt <= 0 || pvs.MyLease.UpdatedAt < pvs.MyLease.AssignedAt {
		t.Fatalf("player lease wrong: lease=%+v room=%+v active=%v", pvs.MyLease, pvs.MyRoom, pvs.Active)
	}
	firstLease := *pvs.MyLease
	// 房主通过事件/快照看到该租约（含离线保留语义，快照只含配置+租约）。
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees player lease", func(vs VLANStatus) bool {
		for _, l := range vs.Leases {
			if l.RoomID == roomA.RoomID && l.IP == "10.42.0.10" && l.OwnerType == protocol.OwnerTypeMember && l.OwnerID.String() == vc.playM {
				return true
			}
		}
		return false
	})

	// 同房间同 mode 重复 JOIN 幂等：原租约不变（时间戳不变）。
	time.Sleep(1100 * time.Millisecond)
	again, err := player.mgr.JoinVLANAuto(ctx, nid, roomA.RoomID.String())
	if err != nil {
		t.Fatalf("player idempotent JoinVLANAuto: %v", err)
	}
	if again.MyLease == nil || *again.MyLease != firstLease {
		t.Fatalf("idempotent join changed lease: before=%+v after=%+v", firstLease, again.MyLease)
	}
	// 同房间不同 mode 的 JOIN → VLAN_ALREADY_JOINED。
	_, err = player.mgr.JoinVLANStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.100")
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "join static while holding auto in same room")
	// 全局单房间：去别的房间 JOIN → VLAN_ALREADY_JOINED，原租约不变。
	_, err = player.mgr.JoinVLANAuto(ctx, nid, roomB.RoomID.String())
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "join other room while holding lease")
	if _, rerr := h.mgr.RefreshVLAN(ctx, nid); rerr != nil {
		t.Fatalf("host RefreshVLAN: %v", rerr)
	}
	cur, _ := player.mgr.VLANStatus(nid)
	if cur.MyLease == nil || *cur.MyLease != firstLease || cur.MyLease.RoomID != roomA.RoomID {
		t.Fatalf("lease changed after rejected joins: %+v", cur.MyLease)
	}

	// 管理员加入房间A：静态 .100。
	avs, err := admin.mgr.JoinVLANStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.100")
	if err != nil {
		t.Fatalf("admin JoinVLANStatic: %v", err)
	}
	if avs.MyLease == nil || avs.MyLease.IP != "10.42.0.100" || avs.MyLease.Mode != protocol.VLANModeStatic || avs.MyLease.RoomID != roomA.RoomID || avs.MyLease.OwnerID.String() != vc.adminM {
		t.Fatalf("admin static lease wrong: %+v", avs.MyLease)
	}
	// 相同 IP 的 static 重复 JOIN 幂等。
	avs2, err := admin.mgr.JoinVLANStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.100")
	if err != nil || avs2.MyLease == nil || *avs2.MyLease != *avs.MyLease {
		t.Fatalf("admin idempotent static join wrong: err=%v lease=%+v", err, avs2.MyLease)
	}
	// 同房间已持 static .100，以其他 IP JOIN → VLAN_ALREADY_JOINED。
	_, err = admin.mgr.JoinVLANStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.101")
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "admin join different static ip")

	// 静态冲突：玩家改用 .103（成功），管理员尝试 .103 → VLAN_IP_CONFLICT。
	time.Sleep(1100 * time.Millisecond)
	pvs, err = player.mgr.RequestVLANLeaseStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.103")
	if err != nil {
		t.Fatalf("player RequestVLANLeaseStatic .103: %v", err)
	}
	if pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.103" || pvs.MyLease.Mode != protocol.VLANModeStatic || pvs.MyLease.AssignedAt != firstLease.AssignedAt || pvs.MyLease.UpdatedAt <= firstLease.UpdatedAt {
		t.Fatalf("player lease change wrong: before=%+v after=%+v", firstLease, pvs.MyLease)
	}
	if pvs.MyLease.RoomID != roomA.RoomID || !pvs.Active {
		t.Fatalf("lease change must stay in same room and active: %+v", pvs.MyLease)
	}
	_, err = admin.mgr.RequestVLANLeaseStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.103")
	expectCode(t, err, protocol.CodeVLANIPConflict, "static conflict with player's .103")
	// 不允许的静态地址：自动池内地址 / 超出静态范围 / 广播地址 / 其他房间子网。
	for _, ip := range []string{"10.42.0.10", "10.42.0.200", "10.42.0.255", "10.42.1.100"} {
		_, err = admin.mgr.RequestVLANLeaseStatic(ctx, nid, roomA.RoomID.String(), ip)
		expectCode(t, err, protocol.CodeVLANIPNotAllowed, "admin static not allowed "+ip)
	}
	// 非法 requested_ip 格式在本地被拒绝（不改变租约）。
	_, err = admin.mgr.RequestVLANLeaseStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.999")
	expectCode(t, err, protocol.CodeBadRequest, "admin static malformed ip")
	adminCur, _ := admin.mgr.VLANStatus(nid)
	if adminCur.MyLease == nil || adminCur.MyLease.IP != "10.42.0.100" || adminCur.MyLease.Mode != protocol.VLANModeStatic {
		t.Fatalf("admin lease changed after rejected requests: %+v", adminCur.MyLease)
	}

	// 相同 IP 的 static 变更幂等（不改时间戳）。
	time.Sleep(1100 * time.Millisecond)
	idle, err := admin.mgr.RequestVLANLeaseStatic(ctx, nid, roomA.RoomID.String(), "10.42.0.100")
	if err != nil || idle.MyLease == nil || *idle.MyLease != *adminCur.MyLease {
		t.Fatalf("idempotent lease request changed lease: err=%v before=%+v after=%+v", err, adminCur.MyLease, idle.MyLease)
	}

	// 玩家 RequestVLANLeaseStatic 到未加入的房间 → VLAN_NOT_JOINED；不存在的房间同样。
	_, err = player.mgr.RequestVLANLeaseStatic(ctx, nid, roomB.RoomID.String(), "10.42.1.100")
	expectCode(t, err, protocol.CodeVLANNotJoined, "lease request in room not joined")
	_, err = player.mgr.RequestVLANLeaseAuto(ctx, nid, "ffffffffffffffff")
	expectCode(t, err, protocol.CodeVLANNotJoined, "lease request unknown room")
	// 已经是 static 的玩家切回 auto → 自动池最小空闲（.10，因为自己释放 .103，管理员 .100 不在池内）。
	pvs, err = player.mgr.RequestVLANLeaseAuto(ctx, nid, roomA.RoomID.String())
	if err != nil {
		t.Fatalf("player RequestVLANLeaseAuto: %v", err)
	}
	if pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.10" || pvs.MyLease.Mode != protocol.VLANModeAuto || pvs.MyLease.AssignedAt != firstLease.AssignedAt || pvs.MyLease.UpdatedAt <= firstLease.UpdatedAt {
		t.Fatalf("player switch back to auto wrong: %+v (first=%+v)", pvs.MyLease, firstLease)
	}
	// 同房间已是 auto 再次 Request auto 幂等。
	time.Sleep(1100 * time.Millisecond)
	pauto := *pvs.MyLease
	pvs, err = player.mgr.RequestVLANLeaseAuto(ctx, nid, roomA.RoomID.String())
	if err != nil || pvs.MyLease == nil || *pvs.MyLease != pauto {
		t.Fatalf("auto->auto idempotent request changed lease: err=%v before=%+v after=%+v", err, pauto, pvs.MyLease)
	}

	// 管理员离开房间A（幂等），加入房间B auto → .10；玩家留在房间A。
	avs, err = admin.mgr.LeaveVLAN(ctx, nid, roomA.RoomID.String())
	if err != nil {
		t.Fatalf("admin LeaveVLAN: %v", err)
	}
	if avs.MyLease != nil || avs.MyRoom != nil || avs.Active {
		t.Fatalf("lease should be cleared after leave: %+v active=%v", avs.MyLease, avs.Active)
	}
	avs, err = admin.mgr.LeaveVLAN(ctx, nid, roomA.RoomID.String())
	if err != nil || avs.MyLease != nil {
		t.Fatalf("repeated leave should be idempotent success: err=%v", err)
	}
	avs, err = admin.mgr.LeaveVLAN(ctx, nid, "ffffffffffffffff")
	if err != nil {
		t.Fatalf("leave non-existent room should be idempotent success: %v", err)
	}
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees admin lease removed", func(vs VLANStatus) bool {
		for _, l := range vs.Leases {
			if l.OwnerType == protocol.OwnerTypeMember && l.OwnerID.String() == vc.adminM {
				return false
			}
		}
		return true
	})
	avs, err = admin.mgr.JoinVLANAuto(ctx, nid, roomB.RoomID.String())
	if err != nil {
		t.Fatalf("admin JoinVLANAuto roomB: %v", err)
	}
	if avs.MyLease == nil || avs.MyLease.IP != "10.42.1.10" || avs.MyLease.RoomID != roomB.RoomID || avs.MyLease.Mode != protocol.VLANModeAuto {
		t.Fatalf("admin roomB lease wrong: %+v", avs.MyLease)
	}
	// 房主加入房间B auto → .11（房间B 池 .10-.11）；房主是 host/零 owner_id。
	hvs, err := h.mgr.JoinVLANAuto(ctx, nid, roomB.RoomID.String())
	if err != nil {
		t.Fatalf("host JoinVLANAuto roomB: %v", err)
	}
	if hvs.MyLease == nil || hvs.MyLease.IP != "10.42.1.11" || hvs.MyLease.OwnerType != protocol.OwnerTypeHost || !hvs.MyLease.OwnerID.IsZero() || hvs.MyLease.RoomID != roomB.RoomID {
		t.Fatalf("host roomB lease wrong: %+v", hvs.MyLease)
	}
	// 访问者（玩家）尝试加入已满的房间B → 先看全局单房间：玩家仍在A → VLAN_ALREADY_JOINED。
	_, err = player.mgr.JoinVLANAuto(ctx, nid, roomB.RoomID.String())
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "player join full roomB while holding roomA")
	// 玩家离开A后加入已满的B → 自动池耗尽 VLAN_POOL_EXHAUSTED。
	if _, err = player.mgr.LeaveVLAN(ctx, nid, roomA.RoomID.String()); err != nil {
		t.Fatalf("player LeaveVLAN: %v", err)
	}
	_, err = player.mgr.JoinVLANAuto(ctx, nid, roomB.RoomID.String())
	expectCode(t, err, protocol.CodeVLANPoolExhausted, "player join full roomB pool exhausted")
	// 静态请求：房间B 未配置静态范围 → 允许静态的集合 = 可用主机 - 自动池；但池 .10/.11 被占，静态 .12 可用；
	// 而 .10/.11 在自动池内 → VLAN_IP_NOT_ALLOWED。玩家先在B以静态 .12 加入成功。
	pvs, err = player.mgr.JoinVLANStatic(ctx, nid, roomB.RoomID.String(), "10.42.1.12")
	if err != nil {
		t.Fatalf("player JoinVLANStatic roomB .12: %v", err)
	}
	if pvs.MyLease == nil || pvs.MyLease.IP != "10.42.1.12" || pvs.MyLease.Mode != protocol.VLANModeStatic || pvs.MyLease.RoomID != roomB.RoomID || !pvs.Active {
		t.Fatalf("player roomB static lease wrong: %+v", pvs.MyLease)
	}
	// 静态池外地址（自动池内）→ VLAN_IP_NOT_ALLOWED。
	_, err = player.mgr.RequestVLANLeaseStatic(ctx, nid, roomB.RoomID.String(), "10.42.1.10")
	expectCode(t, err, protocol.CodeVLANIPNotAllowed, "roomB static in auto pool not allowed")
	// 静态地址已被房主租用？房主在 auto .11；管理员 .10。让管理员改成静态 .13，然后玩家请求 .13 → 冲突。
	if _, err = admin.mgr.RequestVLANLeaseStatic(ctx, nid, roomB.RoomID.String(), "10.42.1.13"); err != nil {
		t.Fatalf("admin roomB switch to static .13: %v", err)
	}
	_, err = player.mgr.RequestVLANLeaseStatic(ctx, nid, roomB.RoomID.String(), "10.42.1.13")
	expectCode(t, err, protocol.CodeVLANIPConflict, "player static conflicts with admin .13")
	// 最终各客户端快照收敛：房间A无租约（玩家已离开）；房间B租约：host .11(auto)、admin .13(static)、player .12(static)。
	for _, c := range []*testClient{h, vc.admin, player} {
		waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" converges leases", func(vs VLANStatus) bool {
			if len(vs.Leases) != 3 {
				return false
			}
			got := map[string]string{}
			for _, l := range vs.Leases {
				room := "roomA"
				if l.RoomID == roomB.RoomID {
					room = "roomB"
				}
				got[l.OwnerType+":"+l.OwnerID.String()] = l.IP + "/" + l.Mode + "/" + room
			}
			return got[protocol.OwnerTypeHost+":"+protocol.MemberID{}.String()] == "10.42.1.11/auto/roomB" &&
				got[protocol.OwnerTypeMember+":"+vc.adminM] == "10.42.1.13/static/roomB" &&
				got[protocol.OwnerTypeMember+":"+vc.playM] == "10.42.1.12/static/roomB" &&
				got[protocol.OwnerTypeMember+":"+vc.guestM] == "" &&
				len(got) == 3
		})
	}
	// 玩家视角：当前租约在房间B（静态 .12），且已不在房间A。
	curP, _ := player.mgr.VLANStatus(nid)
	if curP.MyLease == nil || curP.MyLease.RoomID != roomB.RoomID || curP.MyLease.IP != "10.42.1.12" {
		t.Fatalf("player final lease wrong: %+v", curP.MyLease)
	}
	// 全局单房间：玩家当前在B，无法再 JOIN A。
	_, err = player.mgr.JoinVLANAuto(ctx, nid, roomA.RoomID.String())
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "player switch room without leaving")
}

func TestVLANSingleRoomAcrossNetworksForHost(t *testing.T) {
	// 同一房主会话可绑定同一服务器的多个网络，但作为参与者全局只能持有一个房间租约（跨网络）。
	env := newTestServer(t, nil)
	host := newTestClient(t, env, newFP("test/vlan-multinet-host"), "HostPC-Multi")
	host.setupHost()
	st1 := host.createHostNetwork("网络一")
	st2 := host.createHostNetwork("网络二")
	waitVLANReady(t, host.mgr, st1.NetworkID)
	waitVLANReady(t, host.mgr, st2.NetworkID)
	ctx := vlanCtx(t)
	vs1, err := host.mgr.CreateVLANRoom(ctx, st1.NetworkID, VLANRoomInput{Name: "N1房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	if err != nil {
		t.Fatalf("create N1 room: %v", err)
	}
	r1 := vs1.Rooms[0].RoomID
	vs2, err := host.mgr.CreateVLANRoom(ctx, st2.NetworkID, VLANRoomInput{Name: "N2房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	if err != nil {
		t.Fatalf("create N2 room (same subnet allowed across networks): %v", err)
	}
	r2 := vs2.Rooms[0].RoomID
	// 在 N1 加入并自动分配 .10。
	v1, err := host.mgr.JoinVLANAuto(ctx, st1.NetworkID, r1.String())
	if err != nil {
		t.Fatalf("host join N1: %v", err)
	}
	if v1.MyLease == nil || v1.MyLease.IP != "10.42.0.10" || v1.MyLease.OwnerType != protocol.OwnerTypeHost || !v1.MyLease.OwnerID.IsZero() || !v1.Active {
		t.Fatalf("host N1 lease wrong: %+v", v1.MyLease)
	}
	// 在 N2 加入 → 全局单房间 VLAN_ALREADY_JOINED；N1 租约不变。
	_, err = host.mgr.JoinVLANAuto(ctx, st2.NetworkID, r2.String())
	expectCode(t, err, protocol.CodeVLANAlreadyJoined, "host join second network room while holding first")
	v1b, _ := host.mgr.VLANStatus(st1.NetworkID)
	if v1b.MyLease == nil || v1b.MyLease.IP != "10.42.0.10" {
		t.Fatalf("host N1 lease changed after rejected cross-network join: %+v", v1b.MyLease)
	}
	v2, _ := host.mgr.VLANStatus(st2.NetworkID)
	if v2.MyLease != nil || v2.Active {
		t.Fatalf("host must have no lease/active in N2: %+v", v2)
	}
	// 在 N1 离开后可在 N2 加入。
	if _, err = host.mgr.LeaveVLAN(ctx, st1.NetworkID, r1.String()); err != nil {
		t.Fatalf("host leave N1: %v", err)
	}
	v2n, err := host.mgr.JoinVLANAuto(ctx, st2.NetworkID, r2.String())
	if err != nil {
		t.Fatalf("host join N2 after leave: %v", err)
	}
	if v2n.MyLease == nil || v2n.MyLease.IP != "10.42.0.10" || v2n.MyLease.RoomID != r2 || !v2n.Active {
		t.Fatalf("host N2 lease wrong: %+v", v2n.MyLease)
	}
	// SendVLANPacket 未持有租约的网络 N1 被拒绝（VLAN_NOT_JOINED）；租约在 N2。
	_, _ = host.mgr.RefreshVLAN(ctx, st1.NetworkID)
	if err := host.mgr.SendVLANPacket(st1.NetworkID, makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("x"))); err == nil {
		t.Fatalf("send on network without lease should fail")
	} else if code := ErrorCode(err); code != protocol.CodeVLANNotJoined {
		t.Fatalf("send on network without lease code = %s (%v), want VLAN_NOT_JOINED", code, err)
	}
}

func TestVLANSingleRoomIndependentHostsShareMemberIDGlobalRule(t *testing.T) {
	// 两个不同服务器的房主网络拥有相同房间子网：网络间严格隔离，各自租约/房间互不可见。
	envA := newTestServer(t, nil)
	envB := newTestServer(t, nil)
	hostA := newTestClient(t, envA, newFP("test/vlan-netA"), "HostA")
	hostA.setupHost()
	stA := hostA.createHostNetwork("网络A")
	hostB := newTestClient(t, envB, newFP("test/vlan-netB"), "HostB")
	hostB.setupHost()
	stB := hostB.createHostNetwork("网络B")
	waitVLANReady(t, hostA.mgr, stA.NetworkID)
	waitVLANReady(t, hostB.mgr, stB.NetworkID)
	ctx := vlanCtx(t)
	in := VLANRoomInput{Name: "主房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"}
	va, err := hostA.mgr.CreateVLANRoom(ctx, stA.NetworkID, in)
	if err != nil {
		t.Fatalf("hostA create: %v", err)
	}
	vb, err := hostB.mgr.CreateVLANRoom(ctx, stB.NetworkID, in)
	if err != nil {
		t.Fatalf("hostB create: %v", err)
	}
	if _, err = hostA.mgr.JoinVLANAuto(ctx, stA.NetworkID, va.Rooms[0].RoomID.String()); err != nil {
		t.Fatalf("hostA join: %v", err)
	}
	// 不同服务器上的 host 是不同服务端的全局主体，各自可加入自己的房间。
	joinedB, err := hostB.mgr.JoinVLANAuto(ctx, stB.NetworkID, vb.Rooms[0].RoomID.String())
	if err != nil {
		t.Fatalf("hostB join independent server: %v", err)
	}
	if joinedB.MyLease == nil || joinedB.MyLease.IP != "10.42.0.10" || !joinedB.Active {
		t.Fatalf("hostB lease wrong: %+v", joinedB.MyLease)
	}
	// 各自只看到自己的房间/租约。
	sa, _ := hostA.mgr.VLANStatus(stA.NetworkID)
	sb, _ := hostB.mgr.VLANStatus(stB.NetworkID)
	if len(sa.Rooms) != 1 || len(sa.Leases) != 1 || sa.Rooms[0].RoomID == sb.Rooms[0].RoomID || sa.NetworkID == sb.NetworkID {
		t.Fatalf("two servers VLAN snapshots leaked/mismatched: A=%+v B=%+v", sa, sb)
	}
}

func TestVLANCapabilityOverrideLimitsAndFragmentationNegotiation(t *testing.T) {
	capDef := protocol.DefaultVLANCapability()
	capDef.MaxRoomsPerNetwork = 1
	capDef.MaxLeasesPerRoom = 2
	capDef.MaxDatagramSize = 576 // 最小合法数据报：1300+ 字节 IPv4 包需要 3 个分片
	capDef.MaxFragments = 4
	capDef.MTU = 1000
	capDef.MaxPacketSize = 1500
	// Validate 要求 (576-40)*4=2144 >= 1500，mtu <= max_packet_size，均满足。
	// v0.2.6（LN-R025-02）：只覆盖 VLAN 能力；关闭/冲刷参数保持生产默认（FlushDelay=75ms、FailCloseGrace=1s）。
	env := newTestServerWithOptions(t, nil, server.Options{VLANCapability: &capDef})
	host := newTestClient(t, env, newFP("test/vlan-cap-override-host"), "HostCap")
	host.setupHost()
	hst := host.createHostNetwork("限额网络")
	nid := hst.NetworkID
	vs := waitVLANReady(t, host.mgr, nid)
	if vs.Capability == nil || *vs.Capability != capDef {
		t.Fatalf("client did not adopt overridden capability: got=%+v want=%+v", vs.Capability, capDef)
	}
	admin, _ := (&cluster{env: env, host: host, nid: nid, hst: hst}).join(t, "AdminCapPC", newFP("test/vlan-cap-override-admin"))
	adminM := vlanMyMemberID(t, admin, nid)
	(&cluster{env: env, host: host, nid: nid, hst: hst}).setRole(t, admin, adminM, protocol.RoleAdmin)
	player, _ := (&cluster{env: env, host: host, nid: nid, hst: hst}).join(t, "PlayerCapPC", newFP("test/vlan-cap-override-player"))
	playerM := vlanMyMemberID(t, player, nid)
	(&cluster{env: env, host: host, nid: nid, hst: hst}).setRole(t, player, playerM, protocol.RolePlayer)
	waitVLANReady(t, admin.mgr, nid)
	waitVLANReady(t, player.mgr, nid)
	ctx := vlanCtx(t)

	// 房间上限 1：第二个房间 → VLAN_ROOM_LIMIT。
	vs, err := host.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "唯一房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.12", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"})
	if err != nil {
		t.Fatalf("create unique room: %v", err)
	}
	roomID := vs.Rooms[0].RoomID.String()
	_, err = host.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "第二房间", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.20"})
	expectCode(t, err, protocol.CodeVLANRoomLimit, "max_rooms_per_network=1")

	// 租约上限 2：池有 3 个地址，但前两个加入后第三个 → VLAN_LEASE_LIMIT。
	if _, err = host.mgr.JoinVLANAuto(ctx, nid, roomID); err != nil {
		t.Fatalf("host join: %v", err)
	}
	if _, err = admin.mgr.JoinVLANAuto(ctx, nid, roomID); err != nil {
		t.Fatalf("admin join: %v", err)
	}
	_, err = player.mgr.JoinVLANAuto(ctx, nid, roomID)
	expectCode(t, err, protocol.CodeVLANLeaseLimit, "max_leases_per_room=2")
	// 已有租约者变更自身租约不增加租约数 → 允许（host auto .10 → static .100）。
	hvs, err := host.mgr.RequestVLANLeaseStatic(ctx, nid, roomID, "10.42.0.100")
	if err != nil {
		t.Fatalf("host lease change under full lease limit should succeed: %v", err)
	}
	if hvs.MyLease == nil || hvs.MyLease.IP != "10.42.0.100" || hvs.MyLease.Mode != protocol.VLANModeStatic {
		t.Fatalf("host lease after switch: %+v", hvs.MyLease)
	}
	adminCur, _ := admin.mgr.VLANStatus(nid)
	if adminCur.MyLease == nil || adminCur.MyLease.IP != "10.42.0.11" {
		t.Fatalf("admin lease should still be auto .11 (assigned before host freed .10): %+v", adminCur.MyLease)
	}
	adminIP := adminCur.MyLease.IP

	// 数据面：以通告的 max_datagram_size=576 分片，1300 字节负载（1320 总长）→ 3 片；对端重组一致。
	hc := newVLANCollector(t, host.mgr)
	ac := newVLANCollector(t, admin.mgr)
	pc := newVLANCollector(t, player.mgr)
	// 发送方 host（.100 static）→ admin（.11 auto）：1320 字节包按 576 分片 = ceil(1320/536)=3 片。
	payload := bytes.Repeat([]byte{0xA5}, 1300)
	pkt := makeTestIPv4(t, "10.42.0.100", adminIP, payload)
	if err := host.mgr.SendVLANPacket(nid, pkt); err != nil {
		t.Fatalf("host send fragmented packet: %v", err)
	}
	got := ac.waitExact(t, vlanTestTimeout, pkt, "admin receives fragmented packet reassembled")
	if got.NetworkID != nid || got.RoomID != roomID || got.SrcIP != "10.42.0.100" || got.DstIP != adminIP {
		t.Fatalf("delivered VLANPacket metadata wrong: %+v", got)
	}
	// 单播：player 与发送者 host 都不应收到。
	pc.assertNoExact(t, 150*time.Millisecond, pkt, "unicast to admin must not reach player")
	hc.assertNoExact(t, 50*time.Millisecond, pkt, "sender must not receive its own unicast")
	hs, _ := host.mgr.VLANDataStats(nid)
	if hs.PacketsSent < 1 || hs.DatagramsSent < 3 {
		t.Fatalf("host stats should show 1 packet >=3 fragments at max_datagram_size=576: %+v", hs)
	}
	as, _ := admin.mgr.VLANDataStats(nid)
	if as.PacketsReceived < 1 || as.ReceiveDropped != 0 {
		t.Fatalf("admin stats wrong: %+v", as)
	}
	// 超过 max_packet_size（1500）的 IPv4 包本地拒绝（不发送）。
	big := makeTestIPv4(t, "10.42.0.100", adminIP, bytes.Repeat([]byte{1}, 1500)) // 总长 1520 > 1500
	err = host.mgr.SendVLANPacket(nid, big)
	expectCode(t, err, ErrCodeInvalidArgument, "oversized IPv4 packet")
}
