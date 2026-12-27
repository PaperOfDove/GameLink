package client

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// 真实服务端生命周期/重连/清理集成：持久化重启恢复、成员离线保留与恢复、角色降级/踢出租约清理、
// 房间更新/删除使租约失效、并发变更快照收敛、并发关闭与回调背压/关闭安全。
func TestVLANPersistenceServerRestartAndMemberReconnect(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player := vc.host, vc.admin, vc.player
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "持久房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	room := vs.Rooms[0]
	rid := room.RoomID.String()
	hvs, err := h.mgr.JoinVLANStatic(ctx, nid, rid, "10.42.0.100")
	if err != nil {
		t.Fatalf("host static join: %v", err)
	}
	avs, err := admin.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil {
		t.Fatalf("admin auto join: %v", err)
	}
	pvs, err := player.mgr.JoinVLANStatic(ctx, nid, rid, "10.42.0.105")
	if err != nil {
		t.Fatalf("player static join: %v", err)
	}
	if hvs.MyLease == nil || avs.MyLease == nil || pvs.MyLease == nil {
		t.Fatalf("join results missing leases")
	}
	hLease, aLease, pLease := *hvs.MyLease, *avs.MyLease, *pvs.MyLease
	if hLease.IP != "10.42.0.100" || hLease.Mode != protocol.VLANModeStatic || hLease.OwnerType != protocol.OwnerTypeHost {
		t.Fatalf("host lease wrong: %+v", hLease)
	}
	if aLease.IP != "10.42.0.10" || aLease.Mode != protocol.VLANModeAuto || aLease.OwnerID.String() != vc.adminM {
		t.Fatalf("admin lease wrong: %+v", aLease)
	}
	if pLease.IP != "10.42.0.105" || pLease.Mode != protocol.VLANModeStatic || pLease.OwnerID.String() != vc.playM {
		t.Fatalf("player lease wrong: %+v", pLease)
	}
	waitVLANActive(t, h.mgr, nid)
	waitVLANActive(t, admin.mgr, nid)
	waitVLANActive(t, player.mgr, nid)

	hc := newVLANCollector(t, h.mgr)
	ac := newVLANCollector(t, admin.mgr)
	pc := newVLANCollector(t, player.mgr)
	_ = hc

	before := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("before-restart"))
	sendVLANPacketUntilDelivered(t, h.mgr, nid, ac, before, "admin receives data before restart")

	// 服务端 state_file 持久化了 VLAN 房间/租约（json "vlan" 字段、IP/mode、无损）。
	raw, rerr := os.ReadFile(vc.env.cfg.StateFile)
	if rerr != nil {
		t.Fatalf("read server state file: %v", rerr)
	}
	state := string(raw)
	for _, want := range []string{`"vlan"`, `"rooms"`, `"leases"`, rid, `"10.42.0.100"`, `"10.42.0.10"`, `"10.42.0.105"`, `"static"`, `"auto"`} {
		if !strings.Contains(state, want) {
			t.Fatalf("server state file missing %s (vlan persistence)", want)
		}
	}

	// 重启服务端（同一 state_file/监听地址/证书）：全部客户端自动重连并恢复同一租约/房间，数据面恢复。
	//
	// LN-R025-03 确定性就绪屏障：先记录重启前各客户端当前连接的代次；restart 后必须等到每个客户端都完成
	// “旧连接断开 → 新 QUIC 连接认证成功”（session.connEpoch 前进）且该新连接已 StateOnline/Connected、
	// VLAN Active（v0.2.6 起 Active 与 relay 收发数据面武装在同一 Manager 锁临界区发布，见 armVLANDataPlane），
	// 才认为重启后的数据面就绪。仅轮询 StateOnline/Connected/VLANStatus 可能命中旧连接尚未收到服务端
	// 关闭通知时的残留 online/Active，此时随后的单包会发往正在关闭的旧连接而被 QUIC DATAGRAM 丢弃（不重传）。
	epochBeforeRestart := make(map[*testClient]uint64, 3)
	for _, c := range []*testClient{h, admin, player} {
		ep := clientConnEpoch(c.mgr, nid)
		if ep == 0 {
			t.Fatalf("%s has no active connection generation before server restart", c.name)
		}
		epochBeforeRestart[c] = ep
	}
	vc.env.restart()
	for _, c := range []*testClient{h, admin, player} {
		beforeEpoch := epochBeforeRestart[c]
		waitFor(t, 12*time.Second, c.name+" reconnects on a new connection generation after server restart", func() bool {
			return clientConnEpoch(c.mgr, nid) > beforeEpoch
		})
		waitStatus(t, c.mgr, nid, 12*time.Second, c.name+" online after server restart", func(st NetworkStatus) bool {
			return st.State == StateOnline && st.Connected
		})
		waitVLANActive(t, c.mgr, nid)
	}
	// 重启后各端租约逐字段一致（持久化恢复，不重新分配、时间戳不变）。
	for _, tc := range []struct {
		name  string
		c     *testClient
		lease protocol.VLANLease
	}{{"host", h, hLease}, {"admin", admin, aLease}, {"player", player, pLease}} {
		got, _ := tc.c.mgr.VLANStatus(nid)
		if got.MyLease == nil {
			t.Fatalf("%s lease missing after restart", tc.name)
		}
		if *got.MyLease != tc.lease {
			t.Fatalf("%s lease changed across restart: before=%+v after=%+v", tc.name, tc.lease, *got.MyLease)
		}
		if len(got.Rooms) != 1 || got.Rooms[0].RoomID != room.RoomID || got.Rooms[0].Name != room.Name || got.Rooms[0].Subnet != room.Subnet || got.Rooms[0].CreatedAt != room.CreatedAt || got.Rooms[0].UpdatedAt != room.UpdatedAt {
			t.Fatalf("%s room changed across restart: %+v", tc.name, got.Rooms)
		}
		if len(got.Leases) != 3 || !got.Active || !got.Synced || got.MyRoom == nil || got.MyRoom.RoomID != room.RoomID {
			t.Fatalf("%s VLAN status wrong after restart: active=%v synced=%v leases=%d myRoom=%+v", tc.name, got.Active, got.Synced, len(got.Leases), got.MyRoom)
		}
	}
	waitVLANActive(t, h.mgr, nid)
	after := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("after-restart"))
	sendVLANPacketUntilDelivered(t, h.mgr, nid, ac, after, "admin receives data after restart")
	// 房主 ↔ 玩家（静态 .100 → .105）同样恢复。
	hp := makeTestIPv4(t, "10.42.0.100", "10.42.0.105", []byte("host-to-player-after-restart"))
	sendVLANPacketUntilDelivered(t, h.mgr, nid, pc, hp, "player receives data after restart")

	// 成员离线（StopNetwork）：本地数据面停用但保留最近已知租约用于展示/对账；服务端保留租约且不转发。
	acBefore := ac.count()
	if err := admin.mgr.StopNetwork(nid); err != nil {
		t.Fatalf("admin StopNetwork: %v", err)
	}
	stopped := waitVLANStatus(t, admin.mgr, nid, 4*time.Second, "admin offline VLAN inactive", func(vs VLANStatus) bool {
		return !vs.Connected && !vs.Synced && !vs.Active
	})
	if stopped.MyLease == nil || stopped.MyLease.IP != "10.42.0.10" || stopped.MyLease.RoomID != room.RoomID {
		t.Fatalf("offline cached last-known lease should remain for reconciliation: %+v", stopped.MyLease)
	}
	if err := admin.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.100", []byte("offline-send"))); err == nil {
		t.Fatalf("send while offline must fail")
	} else if code := ErrorCode(err); code != ErrCodeNotConnected && code != protocol.CodeVLANNotJoined {
		t.Fatalf("send while offline code = %s (%v)", code, err)
	}
	// 服务端仍保留离线成员租约（含 IP/mode/assigned_at）。
	hostSeen := waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees admin lease retained while offline", func(vs VLANStatus) bool {
		for _, l := range vs.Leases {
			if l.OwnerID.String() == vc.adminM && l.RoomID == room.RoomID {
				return true
			}
		}
		return false
	})
	if len(hostSeen.Leases) != 3 {
		t.Fatalf("offline member lease must be retained; leases=%d", len(hostSeen.Leases))
	}
	// 离线租约不接收转发：host 单播到 admin .10，然后用 host→packet 单播哨兵确认服务端已处理后续包。
	offlinePkt := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("to-offline-admin"))
	if err := h.mgr.SendVLANPacket(nid, offlinePkt); err != nil {
		t.Fatalf("host send to offline retained lease: %v", err)
	}
	sentinel := makeTestIPv4(t, "10.42.0.100", "10.42.0.105", []byte("sentinel-while-admin-offline"))
	sendVLANPacketUntilDelivered(t, h.mgr, nid, pc, sentinel, "player receives sentinel while admin offline")
	time.Sleep(80 * time.Millisecond)
	if ac.count() != acBefore {
		t.Fatalf("offline admin received packets: count %d -> %d", acBefore, ac.count())
	}

	// 成员重连（ConnectNetwork → MEMBER_RESUME → 重新 VLAN_ROOM_LIST）：恢复同一租约与数据面。
	rectx, rcancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer rcancel()
	if err := admin.mgr.ConnectNetwork(rectx, nid); err != nil {
		t.Fatalf("admin ConnectNetwork after offline: %v", err)
	}
	restored := waitVLANActive(t, admin.mgr, nid)
	if restored.MyLease == nil || *restored.MyLease != aLease {
		t.Fatalf("admin lease after resume changed: want %+v got %+v", aLease, restored.MyLease)
	}
	// 数据面恢复且旧离线期间的包不补发（不排队旧包）。
	resumed := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("resumed-after-member-reconnect"))
	gotResumed := sendVLANPacketUntilDelivered(t, h.mgr, nid, ac, resumed, "admin receives data after resume")
	if ac.hasExact(offlinePkt) {
		t.Fatalf("packet sent while admin offline must not be delivered later")
	}
	if gotResumed.SrcIP != "10.42.0.100" || gotResumed.DstIP != "10.42.0.10" || gotResumed.RoomID != rid {
		t.Fatalf("resumed packet metadata wrong: %+v", gotResumed)
	}

	// 客户端自身重启（Close + 重新打开 Manager，同一数据目录/身份）：重新连接并恢复租约。
	player.reopen()
	prctx, prcancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer prcancel()
	if err := player.mgr.ConnectNetwork(prctx, nid); err != nil {
		t.Fatalf("player ConnectNetwork after client reopen: %v", err)
	}
	playerRestored := waitVLANActive(t, player.mgr, nid)
	if playerRestored.MyLease == nil || *playerRestored.MyLease != pLease {
		t.Fatalf("player lease after client reopen changed: want %+v got %+v", pLease, playerRestored.MyLease)
	}
}

func TestVLANRoleDowngradeKickAndRejoinCleanup(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player := vc.host, vc.admin, vc.player
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	rid := vs.Rooms[0].RoomID.String()
	avs, err := admin.mgr.JoinVLANStatic(ctx, nid, rid, "10.42.0.100")
	if err != nil {
		t.Fatalf("admin join static: %v", err)
	}
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil {
		t.Fatalf("player join auto: %v", err)
	}
	adminLease := *avs.MyLease
	playerLease := *pvs.MyLease
	if adminLease.IP != "10.42.0.100" || playerLease.IP != "10.42.0.10" {
		t.Fatalf("leases wrong: admin=%+v player=%+v", adminLease, playerLease)
	}
	waitVLANActive(t, admin.mgr, nid)
	waitVLANActive(t, player.mgr, nid)

	// 1) 非访客角色之间变更（admin→player→admin）保留租约、不改变 IP/模式/时间戳；数据面保持可用。
	for _, role := range []protocol.Role{protocol.RolePlayer, protocol.RoleAdmin} {
		vc.cluster.setRole(t, admin, vc.adminM, role)
		waitFor(t, vlanTestTimeout, "admin lease retained across role "+role.String(), func() bool {
			cur, _ := admin.mgr.VLANStatus(nid)
			return cur.MyLease != nil && *cur.MyLease == adminLease && cur.Active && cur.Supported && cur.Synced
		})
	}

	// 2) 玩家被降级为访客：服务端立即删除其租约并广播；客户端停用数据面、清理自身租约。
	player.mgr.SetVLANPacketHandler(nil)
	vc.cluster.setRole(t, player, vc.playM, protocol.RoleGuest)
	cleared := waitVLANStatus(t, player.mgr, nid, vlanTestTimeout, "player lease cleared after downgrade to guest", func(vs VLANStatus) bool {
		return vs.MyLease == nil && !vs.Active && len(vs.Rooms) == 1 && len(vs.Leases) == 1 && vs.Supported && vs.Synced
	})
	if cleared.MyRoom != nil {
		t.Fatalf("MyRoom should clear with lease: %+v", cleared.MyRoom)
	}
	if len(cleared.Leases) != 1 || cleared.Leases[0].IP != "10.42.0.100" {
		t.Fatalf("only admin static lease should remain: %+v", cleared.Leases)
	}
	// 房主快照同步移除玩家租约。
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees player lease removed after downgrade", func(vs VLANStatus) bool {
		if len(vs.Leases) != 1 {
			return false
		}
		for _, l := range vs.Leases {
			if l.OwnerID.String() == vc.playM {
				return false
			}
		}
		return true
	})
	// 访客无发送/加入/变更租约权限（即时，不依赖旧缓存）。
	expectCode(t, player.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.100", []byte("guest-send"))), protocol.CodeForbidden, "guest SendVLANPacket")
	_, err = player.mgr.JoinVLANAuto(ctx, nid, rid)
	expectCode(t, err, protocol.CodeForbidden, "guest JoinVLANAuto after downgrade")
	_, err = player.mgr.RequestVLANLeaseAuto(ctx, nid, rid)
	expectCode(t, err, protocol.CodeForbidden, "guest RequestVLANLease after downgrade")
	// 访客仍可只读刷新。
	if gv, rerr := player.mgr.RefreshVLAN(ctx, nid); rerr != nil || gv.MyLease != nil || len(gv.Leases) != 1 {
		t.Fatalf("guest RefreshVLAN wrong: %+v err=%v", gv, rerr)
	}

	// 3) 重新晋升为玩家：租约不自动恢复；重新 JOIN auto 取得空闲最小地址 .10，数据面恢复。
	vc.cluster.setRole(t, player, vc.playM, protocol.RolePlayer)
	afterPromote, _ := player.mgr.VLANStatus(nid)
	if afterPromote.MyLease != nil || afterPromote.Active {
		t.Fatalf("promotion alone must not restore lease: %+v", afterPromote)
	}
	rejoined, err := player.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil {
		t.Fatalf("player rejoin after re-promotion: %v", err)
	}
	if rejoined.MyLease == nil || rejoined.MyLease.IP != "10.42.0.10" || rejoined.MyLease.Mode != protocol.VLANModeAuto || !rejoined.Active {
		t.Fatalf("rejoined lease wrong: %+v active=%v", rejoined.MyLease, rejoined.Active)
	}
	pc := newVLANCollector(t, player.mgr)
	pkt := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("after-rejoin"))
	if err := admin.mgr.SendVLANPacket(nid, pkt); err != nil {
		t.Fatalf("admin send to rejoined player: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, pkt, "player receives data after rejoin")

	// 4) 踢出持有租约的管理员：终态 KICKED，本地 VLAN 状态/租约清理、数据面停用；房主快照移除其租约。
	waitForMemberInSnapshot(t, h.mgr, nid, vc.adminM, 4*time.Second, "host snapshot has admin before kick", nil)
	_, kerr := h.mgr.KickMember(ctx, nid, vc.adminM)
	if kerr != nil {
		t.Fatalf("host KickMember(admin): %v", kerr)
	}
	tst := waitStatus(t, admin.mgr, nid, vlanTestTimeout, "admin terminal KICKED", func(st NetworkStatus) bool {
		return st.Terminal && st.ErrorCode == ErrCodeKicked
	})
	if tst.State != StateError || tst.Connected {
		t.Fatalf("kicked admin status wrong: state=%s connected=%v", tst.State, tst.Connected)
	}
	kicked := waitVLANStatus(t, admin.mgr, nid, vlanTestTimeout, "kicked admin VLAN cleared", func(vs VLANStatus) bool {
		return !vs.Connected && !vs.Active && vs.MyLease == nil && len(vs.Rooms) == 0 && len(vs.Leases) == 0
	})
	if kicked.CanManageRooms || kicked.CanJoin || kicked.Synced || kicked.Active || kicked.MyLease != nil {
		t.Fatalf("kicked admin VLAN permissions/data-plane should be inactive: %+v", kicked)
	}
	expectCode(t, admin.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("kicked-send"))), ErrCodeNotConnected, "kicked admin SendVLANPacket")
	waitVLANStatus(t, h.mgr, nid, vlanTestTimeout, "host sees kicked admin lease removed", func(vs VLANStatus) bool {
		if len(vs.Leases) != 1 {
			return false
		}
		return vs.Leases[0].OwnerID.String() == vc.playM && vs.Leases[0].IP == "10.42.0.10"
	})
}

func TestVLANRoomUpdateRemovesInvalidLeasesAndDeleteClears(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin, player := vc.host, vc.admin, vc.player
	nid := vc.nid
	ctx := vlanCtx(t)

	base := VLANRoomInput{Name: "房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.12", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"}
	vs, err := h.mgr.CreateVLANRoom(ctx, nid, base)
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	rid := vs.Rooms[0].RoomID.String()
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil || pvs.MyLease == nil || pvs.MyLease.IP != "10.42.0.10" {
		t.Fatalf("player join auto: lease=%+v err=%v", pvs.MyLease, err)
	}
	avs, err := admin.mgr.JoinVLANStatic(ctx, nid, rid, "10.42.0.100")
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.0.100" {
		t.Fatalf("admin join static: lease=%+v err=%v", avs.MyLease, err)
	}
	adminLease := *avs.MyLease
	waitVLANActive(t, player.mgr, nid)
	waitVLANActive(t, admin.mgr, nid)
	pc := newVLANCollector(t, player.mgr)

	// 玩家订阅事件：更新校正移除其租约时应收到 EventVLAN 且 VLAN.MyLease=nil / Active=false。
	pev := player.mgr.Subscribe()
	defer player.mgr.Unsubscribe(pev)

	// 1) 更新房间自动池 .10-.12 → .11-.12（静态 .100-.105 不变）：玩家 auto .10 不再合法被移除；
	//    管理员 static .100 仍合法保留（原租约逐字段不变）。
	upd := VLANRoomInput{Name: "房间-改", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.11", PoolEnd: "10.42.0.12", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.105"}
	uvs, err := h.mgr.UpdateVLANRoom(ctx, nid, rid, upd)
	if err != nil {
		t.Fatalf("UpdateVLANRoom: %v", err)
	}
	if len(uvs.Leases) != 1 || uvs.Leases[0].IP != "10.42.0.100" || uvs.Leases[0].OwnerID.String() != vc.adminM {
		t.Fatalf("update should retain only admin static lease, got %+v", uvs.Leases)
	}
	// 玩家：租约消失 → Active=false、MyLease=nil、仍 Synced/Supported、房间为新配置；发送被拒绝（VLAN_NOT_JOINED）。
	pvs2 := waitVLANStatus(t, player.mgr, nid, vlanTestTimeout, "player lease removed by room update", func(vs VLANStatus) bool {
		return vs.Supported && vs.Synced && vs.MyLease == nil && vs.MyRoom == nil && !vs.Active && len(vs.Rooms) == 1 && vs.Rooms[0].Name == "房间-改"
	})
	if pvs2.Rooms[0].PoolStart != "10.42.0.11" || pvs2.Rooms[0].PoolEnd != "10.42.0.12" {
		t.Fatalf("player did not receive updated room config: %+v", pvs2.Rooms[0])
	}
	// 必须收到对应 EventVLAN 全量快照（桌面据此对 helper 下发 disable）。
	ev := waitEventMatching(t, pev, vlanTestTimeout, "EventVLAN for lease invalidation", func(ev Event) bool {
		return ev.Type == EventVLAN && ev.NetworkID == nid && ev.VLAN != nil && ev.VLAN.MyLease == nil && !ev.VLAN.Active && len(ev.VLAN.Leases) == 1
	})
	if ev.Status == nil || ev.Status.VLAN == nil || ev.Status.VLAN.MyLease != nil {
		t.Fatalf("EventVLAN.Status.VLAN not in sync: %+v", ev.Status)
	}
	err = player.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.100", []byte("stale-lease-send")))
	expectCode(t, err, protocol.CodeVLANNotJoined, "player send after lease invalidated")
	// 管理员租约保留且数据面保持：管理员发送（源 .100）到玩家旧 IP .10 → 无目标；用 admin→host? host无租约；
	// 用 admin 发广播到子网广播，玩家无租约不接收；改用 admin 自身状态断言 + 对 host 的租约表。
	acur, _ := admin.mgr.VLANStatus(nid)
	if acur.MyLease == nil || *acur.MyLease != adminLease || !acur.Active {
		t.Fatalf("admin static lease should be retained unchanged and active: %+v active=%v", acur.MyLease, acur.Active)
	}
	playerOldIP := makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("to-freed-player-ip"))
	if err := admin.mgr.SendVLANPacket(nid, playerOldIP); err != nil {
		t.Fatalf("admin send to freed player IP: %v", err)
	}
	// 2) 玩家重新 JOIN auto → 新池最小空闲 .11；Active 恢复。
	rej, err := player.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil {
		t.Fatalf("player rejoin after update: %v", err)
	}
	if rej.MyLease == nil || rej.MyLease.IP != "10.42.0.11" || rej.MyLease.Mode != protocol.VLANModeAuto || rej.MyLease.AssignedAt == 0 || !rej.Active {
		t.Fatalf("player rejoined lease wrong: %+v active=%v", rej.MyLease, rej.Active)
	}
	waitVLANStatus(t, admin.mgr, nid, vlanTestTimeout, "admin sees player rejoined lease .11", func(vs VLANStatus) bool {
		for _, l := range vs.Leases {
			if l.OwnerID.String() == vc.playM && l.IP == "10.42.0.11" {
				return true
			}
		}
		return false
	})
	// 数据恢复：管理员 .100 → 玩家 .11 单播成功。
	resumed := makeTestIPv4(t, "10.42.0.100", "10.42.0.11", []byte("after-rejoin-update"))
	if err := admin.mgr.SendVLANPacket(nid, resumed); err != nil {
		t.Fatalf("admin send after player rejoin: %v", err)
	}
	pc.waitExact(t, vlanTestTimeout, resumed, "player receives data after rejoin")
	pc.assertNoExact(t, 20*time.Millisecond, playerOldIP, "unicast to freed player IP must not be delivered")

	// 3) 删除房间：全部租约消失，各端 MyLease=nil / Active=false / Rooms=[] / Leases=[]；发送 VLAN_NOT_JOINED。
	// 先取消玩家接收回调（避免后续干扰）。
	_ = player.mgr.SetVLANPacketHandler(nil)
	dvs, err := h.mgr.DeleteVLANRoom(ctx, nid, rid)
	if err != nil {
		t.Fatalf("DeleteVLANRoom: %v", err)
	}
	if len(dvs.Rooms) != 0 || len(dvs.Leases) != 0 {
		t.Fatalf("delete response should have empty snapshot: rooms=%d leases=%d", len(dvs.Rooms), len(dvs.Leases))
	}
	for _, c := range []*testClient{h, admin, player} {
		vs := waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" cleared after room delete", func(vs VLANStatus) bool {
			return vs.Supported && vs.Synced && vs.MyLease == nil && vs.MyRoom == nil && !vs.Active && len(vs.Rooms) == 0 && len(vs.Leases) == 0 && vs.Rooms != nil && vs.Leases != nil
		})
		if vs.Rooms == nil || vs.Leases == nil {
			t.Fatalf("%s rooms/leases must remain non-nil empty arrays", c.name)
		}
	}
	expectCode(t, admin.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.100", "10.42.0.10", []byte("after-room-delete"))), protocol.CodeVLANNotJoined, "admin send after room delete")
	expectCode(t, player.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.11", "10.42.0.100", []byte("after-room-delete-p"))), protocol.CodeVLANNotJoined, "player send after room delete")
	// 幂等 LEAVE 已删除房间成功（无租约）。
	if lvs, lerr := admin.mgr.LeaveVLAN(ctx, nid, rid); lerr != nil || lvs.MyLease != nil {
		t.Fatalf("LEAVE after room delete should be idempotent success: %+v err=%v", lvs, lerr)
	}
	// 删除后再次删除 → VLAN_ROOM_NOT_FOUND。
	_, err = h.mgr.DeleteVLANRoom(ctx, nid, rid)
	expectCode(t, err, protocol.CodeVLANRoomNotFound, "delete already deleted room")
}

func TestVLANMemberNetworkDeletedClearsVLAN(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, player := vc.host, vc.player
	nid := vc.nid
	ctx := vlanCtx(t)

	vs, err := h.mgr.CreateVLANRoom(ctx, nid, roomInputMain())
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	rid := vs.Rooms[0].RoomID.String()
	pvs, err := player.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil || pvs.MyLease == nil || !pvs.Active {
		t.Fatalf("player join: lease=%+v active=%v err=%v", pvs.MyLease, pvs.Active, err)
	}
	waitVLANActive(t, player.mgr, nid)
	pev := player.mgr.Subscribe()
	defer player.mgr.Unsubscribe(pev)

	// 房主永久删除网络：成员收到终态 NETWORK_DELETED（连接关闭）；本地 VLAN 快照/租约/活动代次清除并广播 EventVLAN。
	if err := h.mgr.DeleteHostNetwork(ctx, nid); err != nil {
		t.Fatalf("host DeleteHostNetwork: %v", err)
	}
	st := waitStatus(t, player.mgr, nid, vlanTestTimeout, "player terminal NETWORK_DELETED", func(st NetworkStatus) bool {
		return st.Terminal && st.ErrorCode == ErrCodeNetworkDeleted
	})
	if st.State != StateError || st.Connected {
		t.Fatalf("deleted member network status wrong: state=%s connected=%v", st.State, st.Connected)
	}
	v := waitVLANStatus(t, player.mgr, nid, vlanTestTimeout, "player VLAN cleared after network delete", func(vs VLANStatus) bool {
		return !vs.Connected && !vs.Active && vs.MyLease == nil && vs.MyRoom == nil && len(vs.Rooms) == 0 && len(vs.Leases) == 0 && !vs.CanJoin && !vs.CanManageRooms
	})
	if v.Rooms == nil || v.Leases == nil {
		t.Fatalf("cleared rooms/leases must remain non-nil arrays: %+v", v)
	}
	ev := waitEventMatching(t, pev, vlanTestTimeout, "EventVLAN after network delete", func(ev Event) bool {
		return ev.Type == EventVLAN && ev.NetworkID == nid && ev.VLAN != nil && ev.VLAN.MyLease == nil && len(ev.VLAN.Rooms) == 0 && len(ev.VLAN.Leases) == 0
	})
	if ev.Status == nil || ev.Status.VLAN == nil || ev.Status.VLAN.MyLease != nil {
		t.Fatalf("EventVLAN after network delete status mismatch")
	}
	expectCode(t, player.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("after-net-delete"))), ErrCodeNotConnected, "player send after network delete")
	_, err = player.mgr.JoinVLANAuto(ctx, nid, rid)
	// 终态下网络档案仍在（成员侧待重新导入/移除），网络操作先以 NOT_CONNECTED 拒绝（无当前连接）。
	expectCode(t, err, ErrCodeNotConnected, "player join after network delete")
	// 房主本地档案已移除：VLANStatus 不再存在；发送返回 NETWORK_NOT_FOUND。
	if _, ok := h.mgr.VLANStatus(nid); ok {
		t.Fatalf("host VLANStatus should be gone after DeleteHostNetwork")
	}
	expectCode(t, h.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("host-after-net-delete"))), ErrCodeNetworkNotFound, "host send after network deleted")
	// 其他在线成员（管理员/访客）同样收到终态与清理。
	for _, c := range []*testClient{vc.admin, vc.guest} {
		waitStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" terminal NETWORK_DELETED", func(st NetworkStatus) bool {
			return st.Terminal && st.ErrorCode == ErrCodeNetworkDeleted
		})
		cv := waitVLANStatus(t, c.mgr, nid, vlanTestTimeout, c.name+" VLAN cleared after network delete", func(vs VLANStatus) bool {
			return !vs.Connected && !vs.Active && vs.MyLease == nil && len(vs.Rooms) == 0 && len(vs.Leases) == 0
		})
		if cv.CanManageRooms || cv.CanJoin {
			t.Fatalf("%s VLAN permissions should be false after network delete: %+v", c.name, cv)
		}
	}
}

func TestVLANConcurrentRoomCreatesConverge(t *testing.T) {
	vc := newVLANCluster(t, true)
	h, admin := vc.host, vc.admin
	nid := vc.nid

	inputs := []VLANRoomInput{
		{Name: "H1", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"},
		{Name: "H2", Subnet: "10.42.1.0/24", PoolStart: "10.42.1.10", PoolEnd: "10.42.1.20"},
		{Name: "A1", Subnet: "10.42.2.0/24", PoolStart: "10.42.2.10", PoolEnd: "10.42.2.20"},
		{Name: "A2", Subnet: "10.42.3.0/24", PoolStart: "10.42.3.10", PoolEnd: "10.42.3.20"},
	}
	type res struct {
		name string
		err  error
	}
	var wg sync.WaitGroup
	errs := make(chan res, len(inputs))
	for i, in := range inputs {
		wg.Add(1)
		clientMgr := h.mgr
		if i >= 2 {
			clientMgr = admin.mgr
		}
		go func(in VLANRoomInput, m *Manager) {
			defer wg.Done()
			c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, err := m.CreateVLANRoom(c, nid, in)
			errs <- res{name: in.Name, err: err}
		}(in, clientMgr)
	}
	wg.Wait()
	close(errs)
	for r := range errs {
		if r.err != nil {
			t.Fatalf("concurrent CreateVLANRoom %s failed: %v", r.name, r.err)
		}
	}
	// 四个客户端的最终快照必须收敛为相同的 4 个房间（验证响应/事件交叉到达时最后到达者生效、无旧覆盖新）。
	wantNames := map[string]bool{"H1": true, "H2": true, "A1": true, "A2": true}
	deadline := time.Now().Add(vlanTestTimeout)
	for {
		var ref string
		all := true
		for _, c := range []*testClient{h, vc.admin, vc.player, vc.guest} {
			vs, ok := c.mgr.VLANStatus(nid)
			if !ok || len(vs.Rooms) != 4 {
				all = false
				break
			}
			names := make([]string, 0, 4)
			ids := make([]string, 0, 4)
			for _, r := range vs.Rooms {
				if !wantNames[r.Name] {
					all = false
				}
				names = append(names, r.Name)
				ids = append(ids, r.RoomID.String())
			}
			// 房间排序确定（created_at ASC, room_id ASC），但创建时间同秒时同一网络内各端一致；
			// 用房间 ID 排序后的集合作为跨客户端一致性的参考。
			sig := strings.Join(sortedCopy(ids), ",")
			if ref == "" {
				ref = sig
			} else if ref != sig {
				all = false
			}
		}
		if all {
			break
		}
		if time.Now().After(deadline) {
			for _, c := range []*testClient{h, vc.admin, vc.player, vc.guest} {
				vs, _ := c.mgr.VLANStatus(nid)
				ids := make([]string, 0, len(vs.Rooms))
				for _, r := range vs.Rooms {
					ids = append(ids, r.Name+":"+r.RoomID.String())
				}
				t.Logf("%s rooms=%d %v", c.name, len(vs.Rooms), ids)
			}
			t.Fatalf("VLAN room snapshots did not converge to identical 4 rooms within %s", vlanTestTimeout)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestVLANConcurrentCloseBlockedHandlerAndSends(t *testing.T) {
	// 场景 A：回调阻塞时 Close 必须及时返回（不等待用户回调），且关闭后不再投递已排队包。
	vc := newVLANCluster(t, true)
	h, admin := vc.host, vc.admin
	nid := vc.nid
	ctx := vlanCtx(t)
	vs, err := h.mgr.CreateVLANRoom(ctx, nid, VLANRoomInput{Name: "房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	rid := vs.Rooms[0].RoomID.String()
	if _, err = h.mgr.JoinVLANAuto(ctx, nid, rid); err != nil {
		t.Fatalf("host join: %v", err)
	}
	if _, err = admin.mgr.JoinVLANAuto(ctx, nid, rid); err != nil {
		t.Fatalf("admin join: %v", err)
	}
	waitVLANActive(t, admin.mgr, nid)

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var calls atomic.Int32
	if err := admin.mgr.SetVLANPacketHandler(func(p VLANPacket) {
		if calls.Add(1) == 1 {
			entered <- struct{}{}
			<-release
		}
	}); err != nil {
		t.Fatalf("SetVLANPacketHandler: %v", err)
	}
	p1 := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("blocking-first"))
	p2 := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("queued-second"))
	if err := h.mgr.SendVLANPacket(nid, p1); err != nil {
		t.Fatalf("send p1: %v", err)
	}
	if err := h.mgr.SendVLANPacket(nid, p2); err != nil {
		t.Fatalf("send p2: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(vlanTestTimeout):
		t.Fatalf("admin handler never entered")
	}
	closeDone := make(chan struct{})
	closeStart := time.Now()
	go func() { _ = admin.mgr.Close(); close(closeDone) }()
	select {
	case <-closeDone:
		if d := time.Since(closeStart); d > 3*time.Second {
			t.Fatalf("Close took too long with blocked handler: %s", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("Close blocked on user VLAN callback (must not wait for dispatcher callback)")
	}
	// Close 已返回：回调仍在阻塞中；释放后不得再调用第二包。
	close(release)
	time.Sleep(150 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("callback invoked %d times after Close, want only the in-flight call (1)", got)
	}
	// Close 后 API 行为：发送返回 CLOSED；VLANStatus 只读仍可查询；SetVLANPacketHandler 返回 CLOSED。
	expectCode(t, admin.mgr.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.11", "10.42.0.10", []byte("after-close"))), ErrCodeClosed, "send after Close")
	if _, ok := admin.mgr.VLANStatus(nid); !ok {
		t.Fatalf("VLANStatus should remain readable after Close")
	}
	if err := admin.mgr.SetVLANPacketHandler(func(VLANPacket) {}); err == nil || ErrorCode(err) != ErrCodeClosed {
		t.Fatalf("SetVLANPacketHandler after Close = %v, want CLOSED", err)
	}

	// 场景 B：并发发送 + 并发状态读取 + 并发 Close（两端），全部 12 个包完整送达、无 panic/死锁。
	vc2 := newVLANCluster(t, true)
	h2, p2c := vc2.host, vc2.player
	nid2 := vc2.nid
	vs2, err := h2.mgr.CreateVLANRoom(ctx, nid2, VLANRoomInput{Name: "并发房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"})
	if err != nil {
		t.Fatalf("create concurrent room: %v", err)
	}
	rid2 := vs2.Rooms[0].RoomID.String()
	hv2, err := h2.mgr.JoinVLANAuto(ctx, nid2, rid2)
	if err != nil || hv2.MyLease == nil || hv2.MyLease.IP != "10.42.0.10" {
		t.Fatalf("host2 join: %+v err=%v", hv2.MyLease, err)
	}
	pv2, err := p2c.mgr.JoinVLANAuto(ctx, nid2, rid2)
	if err != nil || pv2.MyLease == nil || pv2.MyLease.IP != "10.42.0.11" {
		t.Fatalf("player2 join: %+v err=%v", pv2.MyLease, err)
	}
	waitVLANActive(t, p2c.mgr, nid2)
	pc2 := newVLANCollector(t, p2c.mgr)

	const senders, perSender = 4, 3
	sent := make([][]byte, 0, senders*perSender)
	for s := 0; s < senders; s++ {
		for i := 0; i < perSender; i++ {
			sent = append(sent, makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte{byte(s), byte(i), 'c', 'o', 'n', 'c'}))
		}
	}
	var wg sync.WaitGroup
	sendErrs := make(chan error, len(sent))
	for s := 0; s < senders; s++ {
		wg.Add(1)
		go func(s int) {
			defer wg.Done()
			for i := 0; i < perSender; i++ {
				pkt := sent[s*perSender+i]
				if err := h2.mgr.SendVLANPacket(nid2, pkt); err != nil {
					sendErrs <- err
					return
				}
				time.Sleep(2 * time.Millisecond)
				_, _ = h2.mgr.VLANStatus(nid2)
				_, _ = h2.mgr.VLANDataStats(nid2)
				_, _ = p2c.mgr.Status(nid2)
			}
		}(s)
	}
	wg.Wait()
	close(sendErrs)
	for serr := range sendErrs {
		t.Fatalf("concurrent SendVLANPacket error: %v", serr)
	}
	// 本地回环 QUIC DATAGRAM：小包低速率（4 并发、每 2ms 一发、共 12 包）应全部按序送达且不重复。
	pc2.waitCount(t, vlanTestTimeout, len(sent), "player receives all concurrent packets")
	got := pc2.snapshot()
	if len(got) != len(sent) {
		t.Fatalf("player received %d packets, want %d", len(got), len(sent))
	}
	seen := make(map[string]int, len(sent))
	for _, p := range got {
		seen[string(p.Packet)]++
	}
	for _, pkt := range sent {
		if seen[string(pkt)] != 1 {
			t.Fatalf("concurrent packet delivered %d times, want 1 (payload=%v)", seen[string(pkt)], pkt[len(pkt)-6:])
		}
	}
	// 并发读取 + 并发 Close 两端：必须快速返回、幂等、无死锁。
	var closeWG sync.WaitGroup
	closeStart = time.Now()
	for _, m := range []*Manager{h2.mgr, p2c.mgr, h2.mgr, p2c.mgr} {
		closeWG.Add(1)
		go func(m *Manager) {
			defer closeWG.Done()
			_ = m.Close()
		}(m)
	}
	for i := 0; i < 4; i++ {
		closeWG.Add(1)
		go func() {
			defer closeWG.Done()
			for j := 0; j < 20; j++ {
				_, _ = h2.mgr.VLANStatus(nid2)
				_, _ = p2c.mgr.VLANDataStats(nid2)
				_ = h2.mgr.SendVLANPacket(nid2, sent[0])
				time.Sleep(time.Millisecond)
			}
		}()
	}
	closeWG.Wait()
	if d := time.Since(closeStart); d > 5*time.Second {
		t.Fatalf("concurrent Close took too long: %s", d)
	}
	if _, ok := p2c.mgr.VLANStatus(nid2); !ok {
		t.Fatalf("VLANStatus must stay readable after concurrent Close")
	}
}
