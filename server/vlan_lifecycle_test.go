package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func waitVLANMemberOffline(t *testing.T, env *testEnv, netID protocol.NetworkID, memberID protocol.MemberID) {
	t.Helper()
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		n := env.srv.networks[netID]
		if n == nil {
			return false
		}
		rec := n.members[memberID]
		return rec != nil && rec.conn == nil
	})
}

func waitHostOffline(t *testing.T, env *testEnv, netID protocol.NetworkID) {
	t.Helper()
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		n := env.srv.networks[netID]
		return n != nil && n.host == nil
	})
}

func persistedNetwork(t *testing.T, path string, netID protocol.NetworkID) *config.PersistedNetwork {
	t.Helper()
	st, err := config.LoadServerState(path)
	if err != nil {
		t.Fatalf("LoadServerState(%s): %v", path, err)
	}
	for i := range st.Networks {
		if st.Networks[i].NetworkID == netID {
			return &st.Networks[i]
		}
	}
	return nil
}

// ---- 生命周期：断线保留/重连恢复、角色变化、踢出、删除网络 ----

func TestVLANLifecycleDisconnectResumeRoleKickDelete(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "life-net")
	nid := vf.netID
	host := vf.host
	admin, adminIdent, adminID := vf.addMember(t, "life-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, playerIdent, playerID := vf.addMember(t, "life-player", "PlayerPC", "玩家", protocol.RolePlayer)

	room := reserveVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.13", "10.42.0.100", "10.42.0.102")
	roomID := room.RoomID
	env.clock.Advance(time.Second)
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, player, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	before := mustVLANList(t, host, nid)
	if len(before.Rooms) != 1 || len(before.Leases) != 3 {
		t.Fatalf("initial VLAN state = %+v", before)
	}
	hostLease := *vlanLeaseOf(before, protocol.OwnerTypeHost, zeroVLANOwner)
	adminLease := *vlanLeaseOf(before, protocol.OwnerTypeMember, adminID)
	playerLease := *vlanLeaseOf(before, protocol.OwnerTypeMember, playerID)

	// 1) 房主断线：房间与全部租约保留（不清理、不广播 VLAN 事件）；成员仍可读取/操作。
	drainVLANEvents(admin)
	_ = host.conn.CloseWithError(0, "host offline")
	waitHostOffline(t, env, nid)
	admin.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)
	afterHostOffline := mustVLANList(t, admin, nid)
	if !reflect.DeepEqual(afterHostOffline, before) {
		t.Fatalf("host offline changed VLAN state: %+v", afterHostOffline)
	}
	// 房主重连（NETWORK_OPEN）后原租约恢复，可幂等 JOIN（不重新分配）。
	host2 := newVLANHostClient(t, env)
	openNetwork(t, host2, nid, "HostPC", "房主", "")
	if got := mustVLANList(t, host2, nid); !reflect.DeepEqual(got, before) {
		t.Fatalf("after host reconnect VLAN state changed: %+v", got)
	}
	env.clock.Advance(time.Second)
	if got := vlanLeaseOf(mustVLANJoin(t, host2, nid, roomID, protocol.VLANModeAuto, ""), protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != hostLease {
		t.Fatalf("host reconnect lease not restored: %+v", got)
	}

	// 2) 成员断线：租约保留（含离线）；MEMBER_RESUME 重连后同一租约恢复（不重新分配/时间戳不变）。
	drainVLANEvents(host2)
	_ = admin.conn.CloseWithError(0, "admin offline")
	waitVLANMemberOffline(t, env, nid, adminID)
	host2.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)
	if got := mustVLANList(t, host2, nid); !reflect.DeepEqual(got, before) {
		t.Fatalf("admin offline changed VLAN state: %+v", got)
	}
	admin2, auth := resumeVLAN(t, env, nid, adminID, adminIdent)
	if auth.Role != protocol.RoleAdmin || auth.MemberID != adminID {
		t.Fatalf("admin resume auth = %+v", auth)
	}
	if got := mustVLANList(t, admin2, nid); !reflect.DeepEqual(got, before) {
		t.Fatalf("after admin resume VLAN state changed: %+v", got)
	}
	env.clock.Advance(time.Second)
	if got := vlanLeaseOf(mustVLANJoin(t, admin2, nid, roomID, protocol.VLANModeAuto, ""), protocol.OwnerTypeMember, adminID); got == nil || *got != adminLease {
		t.Fatalf("admin resumed lease changed: %+v", got)
	}

	// 3) admin↔player 角色变化保留租约（含时间戳/IP/mode）。
	env.clock.Advance(time.Second)
	setRole(t, host2, nid, adminID, protocol.RolePlayer)
	if got := vlanLeaseOf(mustVLANList(t, host2, nid), protocol.OwnerTypeMember, adminID); got == nil || *got != adminLease {
		t.Fatalf("admin->player role change affected lease: %+v", got)
	}
	setRole(t, host2, nid, adminID, protocol.RoleAdmin)
	if got := vlanLeaseOf(mustVLANList(t, host2, nid), protocol.OwnerTypeMember, adminID); got == nil || *got != adminLease {
		t.Fatalf("player->admin role change affected lease: %+v", got)
	}

	// 4) 降级为访客：删除其租约（非访客角色变化保留；访客不得持有租约），广播 EVENT_VLAN_STATE（含本人）。
	drainVLANEvents(host2)
	drainVLANEvents(admin2)
	drainVLANEvents(player)
	setRole(t, host2, nid, adminID, protocol.RoleGuest)
	afterDemote := mustVLANList(t, host2, nid)
	if vlanLeaseOf(afterDemote, protocol.OwnerTypeMember, adminID) != nil {
		t.Fatalf("guest demotion did not remove lease: %+v", afterDemote.Leases)
	}
	if len(afterDemote.Leases) != 2 {
		t.Fatalf("after demotion leases=%d, want 2", len(afterDemote.Leases))
	}
	if got := vlanLeaseOf(afterDemote, protocol.OwnerTypeMember, playerID); got == nil || *got != playerLease {
		t.Fatalf("demotion affected other lease: %+v", got)
	}
	if got := vlanLeaseOf(afterDemote, protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != hostLease {
		t.Fatalf("demotion affected host lease: %+v", got)
	}
	for name, c := range map[string]*testClient{"host": host2, "demoted": admin2, "player": player} {
		ev := waitVLANEvent(t, c, 2*time.Second, func(s protocol.VLANState) bool {
			return vlanLeaseOf(s, protocol.OwnerTypeMember, adminID) == nil && len(s.Leases) == 2
		})
		if ev.NetworkID != nid {
			t.Fatalf("%s VLAN event network_id = %s", name, ev.NetworkID)
		}
	}
	// 访客：只读列表仍可；JOIN / LEASE_REQUEST 一律 FORBIDDEN。
	if st := mustVLANList(t, admin2, nid); len(st.Rooms) != 1 {
		t.Fatalf("demoted guest read-only list failed: %+v", st)
	}
	callErr(t, admin2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	callErr(t, admin2, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	callErr(t, admin2, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.101"}, protocol.CodeForbidden)
	// 访客被提升回管理员：不自动获得租约；可重新加入并获得最小空闲地址 .11（被释放的地址）。
	setRole(t, host2, nid, adminID, protocol.RoleAdmin)
	if got := vlanLeaseOf(mustVLANList(t, host2, nid), protocol.OwnerTypeMember, adminID); got != nil {
		t.Fatalf("role promotion unexpectedly granted lease: %+v", got)
	}
	env.clock.Advance(time.Second)
	rejoinAt := env.clock.Now().Unix()
	st := mustVLANJoin(t, admin2, nid, roomID, protocol.VLANModeAuto, "")
	readmin := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID)
	if readmin == nil || readmin.IP != "10.42.0.11" || readmin.AssignedAt != rejoinAt || readmin.UpdatedAt != rejoinAt || readmin.Mode != protocol.VLANModeAuto {
		t.Fatalf("re-administered member rejoin lease wrong: %+v", readmin)
	}

	// 5) 踢出：删除该成员全部租约；其他 VLAN 会话收到新快照；被踢连接以 ConnErrKicked 关闭。
	drainVLANEvents(host2)
	drainVLANEvents(admin2)
	callOK[protocol.NetworkData](t, host2, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: nid, MemberID: playerID})
	player.waitClosed(protocol.ConnErrKicked, 3*time.Second)
	afterKick := mustVLANList(t, host2, nid)
	if vlanLeaseOf(afterKick, protocol.OwnerTypeMember, playerID) != nil {
		t.Fatalf("kick did not remove lease: %+v", afterKick.Leases)
	}
	if len(afterKick.Leases) != 2 {
		t.Fatalf("after kick leases=%d, want 2", len(afterKick.Leases))
	}
	for name, c := range map[string]*testClient{"host": host2, "admin": admin2} {
		ev := waitVLANEvent(t, c, 2*time.Second, func(s protocol.VLANState) bool {
			return vlanLeaseOf(s, protocol.OwnerTypeMember, playerID) == nil && len(s.Leases) == 2
		})
		if ev.NetworkID != nid {
			t.Fatalf("%s kick VLAN event network_id = %s", name, ev.NetworkID)
		}
	}

	// 6) 删除网络：清除该网络全部房间/租约；成员连接以 ConnErrNetworkDeleted 关闭；持久化不再含 vlan。
	pnBefore := persistedNetwork(t, env.cfg.StateFile, nid)
	if pnBefore == nil || pnBefore.VLAN == nil || len(pnBefore.VLAN.Rooms) != 1 || len(pnBefore.VLAN.Leases) != 2 {
		t.Fatalf("persisted VLAN before network delete = %+v", pnBefore)
	}
	callOK[protocol.NetworkDeleteData](t, host2, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: nid})
	admin2.waitClosed(protocol.ConnErrNetworkDeleted, 3*time.Second)
	raw, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state after network delete: %v", err)
	}
	if strings.Contains(string(raw), `"vlan"`) {
		t.Fatalf("state after network delete still contains vlan: %s", raw)
	}
	if pn := persistedNetwork(t, env.cfg.StateFile, nid); pn != nil {
		t.Fatalf("network still persisted after delete: %+v", pn)
	}
	// 以同一 network_id 重新建房：VLAN 列表为空（rooms/leases 为 []）。
	createNetwork(t, host2, nid, "reborn-net", "HostPC", "房主")
	resp, err := host2.call(protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: nid})
	if err != nil || !resp.OK || !containsAll(string(resp.Data), `"rooms":[]`, `"leases":[]`) {
		t.Fatalf("reborn network VLAN list: resp=%+v err=%v", resp, err)
	}
	if pn := persistedNetwork(t, env.cfg.StateFile, nid); pn == nil || pn.VLAN != nil {
		t.Fatalf("reborn network persisted with unexpected VLAN data: %+v", pn)
	}
	// 旧被踢成员 player 无法在新网络复用（指纹永久拉黑），这里仅确认旧连接保持关闭。
	_, _ = playerIdent, roomID
}

// ---- 持久化 / 重启恢复 / 旧状态兼容 ----

func TestVLANPersistenceRestartAndOldStateCompat(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "persist-vlan-net")
	nid := vf.netID
	host := vf.host
	admin, adminIdent, adminID := vf.addMember(t, "persist-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, playerIdent, playerID := vf.addMember(t, "persist-player", "PlayerPC", "玩家", protocol.RolePlayer)

	roomA := reserveVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "10.42.0.100", "10.42.0.110")
	env.clock.Advance(time.Second)
	roomB := reserveVLANRoom(t, host, nid, "次房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.20", "", "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, host, nid, roomA.RoomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomA.RoomID, protocol.VLANModeStatic, "10.42.0.100")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, player, nid, roomB.RoomID, protocol.VLANModeAuto, "")
	before := mustVLANList(t, host, nid)
	if len(before.Rooms) != 2 || len(before.Leases) != 3 {
		t.Fatalf("pre-restart VLAN state = %+v", before)
	}
	hostLeaseBefore := *vlanLeaseOf(before, protocol.OwnerTypeHost, zeroVLANOwner)

	// 落盘内容：state_file version 2；vlan 房间/租约计数与规范排序；0600（Windows 跳过权限位）。
	raw, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	if !strings.Contains(string(raw), `"vlan"`) || !strings.Contains(string(raw), `"version": 2`) {
		t.Fatalf("state file missing vlan/version 2: %s", raw)
	}
	mustMode(t, env.cfg.StateFile, 0o600)
	pn := persistedNetwork(t, env.cfg.StateFile, nid)
	if pn == nil || pn.VLAN == nil || len(pn.VLAN.Rooms) != 2 || len(pn.VLAN.Leases) != 3 {
		t.Fatalf("persisted VLAN data = %+v", pn)
	}
	wantRooms := append([]protocol.VLANRoom(nil), pn.VLAN.Rooms...)
	protocol.SortVLANRooms(wantRooms)
	if !reflect.DeepEqual(pn.VLAN.Rooms, wantRooms) {
		t.Fatalf("persisted rooms not sorted: %+v", pn.VLAN.Rooms)
	}
	wantLeases := append([]protocol.VLANLease(nil), pn.VLAN.Leases...)
	protocol.SortVLANLeases(wantLeases)
	if !reflect.DeepEqual(pn.VLAN.Leases, wantLeases) {
		t.Fatalf("persisted leases not sorted: %+v", pn.VLAN.Leases)
	}
	if pn.VLAN.Rooms[0].Name != "主房间" || pn.VLAN.Rooms[1].Name != "次房间" {
		t.Fatalf("persisted room order wrong: %+v", pn.VLAN.Rooms)
	}

	// admin 离线后重启：租约（含离线保留）随 state_file 恢复。
	_ = admin.conn.CloseWithError(0, "admin offline before restart")
	waitVLANMemberOffline(t, env, nid, adminID)
	env2 := env.restart(t)

	host2 := newVLANHostClient(t, env2)
	openNetwork(t, host2, nid, "HostPC", "房主", "")
	gotHost := mustVLANList(t, host2, nid)
	if !reflect.DeepEqual(gotHost, before) {
		t.Fatalf("VLAN state after restart differs:\nbefore=%+v\nafter=%+v", before, gotHost)
	}
	// 成员重连（MEMBER_RESUME）后同一租约恢复：不重新分配、时间戳/IP/mode 不变。
	admin2, _ := resumeVLAN(t, env2, nid, adminID, adminIdent)
	player2, _ := resumeVLAN(t, env2, nid, playerID, playerIdent)
	if got := mustVLANList(t, admin2, nid); !reflect.DeepEqual(got, before) {
		t.Fatalf("admin resume after restart VLAN state changed: %+v", got)
	}
	if got := mustVLANList(t, player2, nid); !reflect.DeepEqual(got, before) {
		t.Fatalf("player resume after restart VLAN state changed: %+v", got)
	}
	// 恢复后的租约可直接用于幂等 JOIN / LEASE_REQUEST（服务端认租约）。
	env2.clock.Advance(time.Second)
	if got := vlanLeaseOf(mustVLANJoin(t, host2, nid, roomA.RoomID, protocol.VLANModeAuto, ""), protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != hostLeaseBefore {
		t.Fatalf("restored host lease mismatch: %+v", got)
	}
	if got := vlanLeaseOf(mustVLANJoin(t, admin2, nid, roomA.RoomID, protocol.VLANModeStatic, "10.42.0.100"), protocol.OwnerTypeMember, adminID); got == nil || got.IP != "10.42.0.100" || got.Mode != protocol.VLANModeStatic {
		t.Fatalf("restored admin lease mismatch: %+v", got)
	}
	// 重启后租约变更照常落盘。
	env2.clock.Advance(time.Second)
	st := mustVLANLeaseRequest(t, player2, nid, roomB.RoomID, protocol.VLANModeStatic, "10.43.0.150")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); got == nil || got.IP != "10.43.0.150" || got.Mode != protocol.VLANModeStatic {
		t.Fatalf("post-restart lease request wrong: %+v", got)
	}
	if pn := persistedNetwork(t, env2.cfg.StateFile, nid); pn == nil || pn.VLAN == nil || vlanLeaseOf(protocol.VLANState{Leases: pn.VLAN.Leases}, protocol.OwnerTypeMember, playerID).IP != "10.43.0.150" {
		t.Fatalf("post-restart lease not persisted: %+v", pn)
	}

	// ---- 旧状态兼容（独立环境）----
	envOld := newTestEnv(t, nil)
	vfOld := setupVLANFixture(t, envOld, "old-shape-net")
	oldNID := vfOld.netID
	// 未创建任何 VLAN 房间：状态文件不应含 vlan 字段（与 v0.2.4 形状一致）。
	rawOld, err := os.ReadFile(envOld.cfg.StateFile)
	if err != nil {
		t.Fatalf("read old state: %v", err)
	}
	if strings.Contains(string(rawOld), `"vlan"`) {
		t.Fatalf("state without VLAN rooms/leases must omit vlan: %s", rawOld)
	}
	// 把状态改写为显式 "vlan": null 的旧形状 → 加载为无 VLAN 数据。
	var doc map[string]any
	if err := json.Unmarshal(rawOld, &doc); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	for _, n := range doc["networks"].([]any) {
		n.(map[string]any)["vlan"] = nil
	}
	nullDoc, _ := json.Marshal(doc)
	if err := os.WriteFile(envOld.cfg.StateFile, nullDoc, 0o600); err != nil {
		t.Fatalf("write state with vlan:null: %v", err)
	}
	envOld = envOld.restart(t)
	hostOld := newVLANHostClient(t, envOld)
	openNetwork(t, hostOld, oldNID, "HostPC", "房主", "")
	if st := mustVLANList(t, hostOld, oldNID); len(st.Rooms) != 0 || len(st.Leases) != 0 {
		t.Fatalf("old-shape state loaded with unexpected VLAN data: %+v", st)
	}
	// 新版本可在旧状态上创建房间并写出 vlan 字段。
	oldRoom := mustVLANRoom(t, hostOld, oldNID, "旧状态新房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "", "")
	if len(oldRoom.Rooms) != 1 {
		t.Fatalf("create room on old-shape state failed: %+v", oldRoom)
	}
	if pn := persistedNetwork(t, envOld.cfg.StateFile, oldNID); pn == nil || pn.VLAN == nil || len(pn.VLAN.Rooms) != 1 {
		t.Fatalf("new VLAN room not persisted into state file: %+v", pn)
	}

	// 模拟 v0.2.4 旧服务端（忽略并在保存时丢弃 vlan）：剥离 vlan 字段后的状态仍可被新版本加载为无 VLAN 数据。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := envOld.srv.Shutdown(ctx); err != nil {
		cancel()
		t.Fatalf("shutdown envOld: %v", err)
	}
	cancel()
	rawWithVLAN, err := os.ReadFile(envOld.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state with vlan: %v", err)
	}
	var doc2 map[string]any
	if err := json.Unmarshal(rawWithVLAN, &doc2); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	for _, n := range doc2["networks"].([]any) {
		delete(n.(map[string]any), "vlan")
	}
	stripped, _ := json.Marshal(doc2)
	if strings.Contains(string(stripped), `"vlan"`) {
		t.Fatalf("stripped state still contains vlan")
	}
	if err := os.WriteFile(envOld.cfg.StateFile, stripped, 0o600); err != nil {
		t.Fatalf("write stripped state: %v", err)
	}
	envOld = envOld.restart(t)
	hostOld2 := newVLANHostClient(t, envOld)
	openNetwork(t, hostOld2, oldNID, "HostPC", "房主", "")
	if st := mustVLANList(t, hostOld2, oldNID); len(st.Rooms) != 0 || len(st.Leases) != 0 {
		t.Fatalf("state stripped of vlan (old server downgrade) loaded with VLAN data: %+v", st)
	}
	// 重新创建房间仍成功（v0.2.5 可继续使用）。
	if st := mustVLANRoom(t, hostOld2, oldNID, "恢复房间", "10.44.0.0/24", "10.44.0.10", "10.44.0.20", "", ""); len(st.Rooms) != 1 {
		t.Fatalf("create room after stripped state failed: %+v", st)
	}
}

func TestVLANInvalidPersistedStateRejectedAtStartup(t *testing.T) {
	env := newTestEnv(t, nil)
	now := env.clock.Now().Unix()
	netID := newNetworkID(t)
	memberID := protocol.MemberID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F, 0x10}
	roomID := protocol.VLANRoomID{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	room := protocol.VLANRoom{
		RoomID: roomID, NetworkID: netID, Name: "主房间", Subnet: "10.42.0.0/24",
		PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", CreatedAt: now, UpdatedAt: now,
	}
	// 成员当前角色为访客（4）却持有租约：状态文件不变量违反 → 服务端拒绝启动并保留原文件。
	st := config.ServerState{
		Version: config.StateVersion,
		Networks: []config.PersistedNetwork{{
			NetworkID: netID, Name: "bad-vlan-state", Revision: 1,
			HostProfile: config.PersistedHostProfile{DeviceName: "HostPC", LastSeenAt: now},
			Members: []config.PersistedMember{{
				MemberID: memberID, Role: protocol.RoleGuest, DevicePublicKey: protocol.PublicKey{1}, FingerprintHash: protocol.DeviceFingerprintHash{2},
				DeviceName: "GuestPC", JoinedAt: now, LastSeenAt: now,
			}},
			Tunnels: []protocol.Tunnel{}, Invites: []config.PersistedInviteRecord{}, BannedFingerprints: []config.PersistedBannedFingerprint{},
			CreatedAt: now, UpdatedAt: now,
			VLAN: &config.PersistedVLAN{
				Rooms: []protocol.VLANRoom{room},
				Leases: []protocol.VLANLease{{
					NetworkID: netID, RoomID: roomID, OwnerType: protocol.OwnerTypeMember, OwnerID: memberID,
					IP: "10.42.0.10", Mode: protocol.VLANModeAuto, AssignedAt: now, UpdatedAt: now,
				}},
			},
		}},
	}
	badPath := filepath.Join(t.TempDir(), "bad-state.json")
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal invalid state: %v", err)
	}
	if err := os.WriteFile(badPath, raw, 0o600); err != nil {
		t.Fatalf("write bad state: %v", err)
	}
	cfg := *env.cfg
	cfg.StateFile = badPath
	if _, err := New(&cfg, Options{Logger: testLogger()}); err == nil {
		t.Fatal("server.New accepted state with guest holding a VLAN lease")
	}
	after, err := os.ReadFile(badPath)
	if err != nil || !reflect.DeepEqual(after, raw) {
		t.Fatalf("invalid state file was modified/replaced on rejected startup")
	}

	// 跨网络全局单房间违反（房主零 owner_id 在两个网络同时持租约）同样拒绝启动（由 state 校验强制）。
	st2 := st
	net2 := newNetworkID(t)
	st2.Networks[0].Members[0].Role = protocol.RolePlayer // 修正角色，让角色不变量通过
	net2ID := roomID
	st2.Networks = append(st2.Networks, config.PersistedNetwork{
		NetworkID: net2, Name: "bad-vlan-state-2", Revision: 1,
		HostProfile: config.PersistedHostProfile{DeviceName: "HostPC", LastSeenAt: now},
		Members:     []config.PersistedMember{}, Tunnels: []protocol.Tunnel{}, Invites: []config.PersistedInviteRecord{}, BannedFingerprints: []config.PersistedBannedFingerprint{},
		CreatedAt: now, UpdatedAt: now,
		VLAN: &config.PersistedVLAN{
			Rooms: []protocol.VLANRoom{{RoomID: net2ID, NetworkID: net2, Name: "第二网络房间", Subnet: "10.43.0.0/24", PoolStart: "10.43.0.10", PoolEnd: "10.43.0.20", CreatedAt: now, UpdatedAt: now}},
			Leases: []protocol.VLANLease{
				{NetworkID: net2, RoomID: net2ID, OwnerType: protocol.OwnerTypeHost, IP: "10.43.0.10", Mode: protocol.VLANModeAuto, AssignedAt: now, UpdatedAt: now},
				{NetworkID: netID, RoomID: roomID, OwnerType: protocol.OwnerTypeHost, IP: "10.42.0.10", Mode: protocol.VLANModeAuto, AssignedAt: now, UpdatedAt: now},
			},
		},
	})
	badPath2 := filepath.Join(t.TempDir(), "bad-state2.json")
	raw2, err := json.Marshal(st2)
	if err != nil {
		t.Fatalf("marshal second invalid state: %v", err)
	}
	if err := os.WriteFile(badPath2, raw2, 0o600); err != nil {
		t.Fatalf("write second bad state: %v", err)
	}
	cfg2 := *env.cfg
	cfg2.StateFile = badPath2
	if _, err := New(&cfg2, Options{Logger: testLogger()}); err == nil {
		t.Fatal("server.New accepted state where host holds leases in two networks")
	}
	after2, err := os.ReadFile(badPath2)
	if err != nil || !reflect.DeepEqual(after2, raw2) {
		t.Fatalf("second invalid state file was modified/replaced on rejected startup")
	}
}

// ---- 持久化失败回滚 ----

func TestVLANPersistenceFailureReturnsInternalAndRollsBack(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "vlan-persist-fail")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "pf-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "pf-player", "PlayerPC", "玩家", protocol.RolePlayer)
	player2, _, _ := vf.addMember(t, "pf-player2", "Player2PC", "玩家二", protocol.RolePlayer)

	room := reserveVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.13", "10.42.0.100", "10.42.0.110")
	roomID := room.RoomID
	room2 := reserveVLANRoom(t, host, nid, "次房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.13", "", "")
	room2ID := room2.RoomID
	env.clock.Advance(time.Second)
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, player, nid, roomID, protocol.VLANModeAuto, "")
	before := mustVLANList(t, host, nid)
	if len(before.Rooms) != 2 || len(before.Leases) != 3 {
		t.Fatalf("fixture state = %+v", before)
	}

	// 破坏 state_file 路径：替换为非空目录 → 原子 rename 必然失败。
	if err := os.Remove(env.cfg.StateFile); err != nil {
		t.Fatalf("remove state file: %v", err)
	}
	if err := os.Mkdir(env.cfg.StateFile, 0o700); err != nil {
		t.Fatalf("mkdir state blocker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.cfg.StateFile, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	assertUnchanged := func(step string) {
		t.Helper()
		if got := mustVLANList(t, host, nid); !reflect.DeepEqual(got, before) {
			t.Fatalf("%s: state changed after failed persist:\nbefore=%+v\nafter=%+v", step, before, got)
		}
	}

	// 1) 房间创建失败 → INTERNAL，房间不出现。
	callErr(t, host, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
		NetworkID: nid, Name: "失败房间", Subnet: "10.44.0.0/24", PoolStart: "10.44.0.10", PoolEnd: "10.44.0.20",
	}, protocol.CodeInternal)
	assertUnchanged("room create")

	// 2) 房间更新失败 → INTERNAL，配置/租约/updated_at 全部回滚。
	env.clock.Advance(time.Second)
	callErr(t, admin, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "失败更新", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.12", PoolEnd: "10.42.0.15", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110",
	}, protocol.CodeInternal)
	assertUnchanged("room update")

	// 3) 租约变更失败 → INTERNAL，租约 IP/mode/updated_at 回滚。
	env.clock.Advance(time.Second)
	callErr(t, player, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.101"}, protocol.CodeInternal)
	assertUnchanged("lease request")

	// 4) 加入失败 → INTERNAL，不新增租约。
	env.clock.Advance(time.Second)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeInternal)
	assertUnchanged("join")

	// 5) 离开失败 → INTERNAL，租约保留。
	callErr(t, player, protocol.TypeVLANLeave, &protocol.VLANLeaveRequest{NetworkID: nid, RoomID: roomID}, protocol.CodeInternal)
	assertUnchanged("leave")

	// 6) 删除房间失败 → INTERNAL，房间与租约恢复。
	callErr(t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: room2ID}, protocol.CodeInternal)
	assertUnchanged("room delete")

	// 7) 降级访客触发租约清理但落盘失败 → INTERNAL；角色/邀请/隧道标记/VLAN 租约/revision 全部回滚
	// （不破坏“访客不得持有租约”与角色-隧道标记一致性）。
	beforeNetState := callOK[protocol.NetworkData](t, host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid}).Network
	callErr(t, host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: nid, MemberID: playerID, Role: protocol.RoleGuest}, protocol.CodeInternal)
	netState := callOK[protocol.NetworkData](t, host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid}).Network
	if m := findMember(netState, playerID); m == nil || m.Role != protocol.RolePlayer {
		t.Fatalf("role not rolled back after failed persist: %+v", m)
	}
	if !reflect.DeepEqual(netState, beforeNetState) {
		t.Fatalf("network state not fully rolled back after failed set-role persist:\nbefore=%+v\nafter=%+v", beforeNetState, netState)
	}
	assertUnchanged("set role guest")

	// 8) 删除网络触发落盘失败 → INTERNAL；网络绑定、VLAN 房间/租约全部恢复（房主仍可继续管理该网络）。
	callErr(t, host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: nid}, protocol.CodeInternal)
	assertUnchanged("network delete")
	if got := callOK[protocol.VLANState](t, admin, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: nid}); !reflect.DeepEqual(got, before) {
		t.Fatalf("network delete persist failure changed VLAN state: %+v", got)
	}

	// 9) 恢复 state_file 路径后可正常落盘，先前失败未留下内存脏状态。
	if err := os.RemoveAll(env.cfg.StateFile); err != nil {
		t.Fatalf("remove state blocker: %v", err)
	}
	env.clock.Advance(time.Second)
	st := mustVLANLeaseRequest(t, player, nid, roomID, protocol.VLANModeStatic, "10.42.0.101")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); got == nil || got.IP != "10.42.0.101" || got.Mode != protocol.VLANModeStatic {
		t.Fatalf("lease request after restoring state path failed: %+v", got)
	}
	pn := persistedNetwork(t, env.cfg.StateFile, nid)
	if pn == nil || pn.VLAN == nil || len(pn.VLAN.Leases) != 3 {
		t.Fatalf("state after recovery = %+v", pn)
	}
	if got := vlanLeaseOf(protocol.VLANState{Leases: pn.VLAN.Leases}, protocol.OwnerTypeMember, playerID); got == nil || got.IP != "10.42.0.101" {
		t.Fatalf("recovered persisted lease wrong: %+v", got)
	}
	if got := vlanLeaseOf(mustVLANList(t, host, nid), protocol.OwnerTypeMember, adminID); got == nil || got.IP != "10.42.0.100" {
		t.Fatalf("admin lease lost across failure/recovery: %+v", got)
	}
}
