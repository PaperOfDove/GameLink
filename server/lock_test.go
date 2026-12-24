package server

import (
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

func TestTunnelLockUnlockMatrix(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "lock-net")
	netID := fx.networkID
	adminA, _, adminAID := fx.addMember(t, "lock-admin-a", "AdminAPC", "管理员A", protocol.RoleAdmin)
	adminB, _, _ := fx.addMember(t, "lock-admin-b", "AdminBPC", "管理员B", protocol.RoleAdmin)
	playerC, _, _ := fx.addMember(t, "lock-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guestC, _, _ := fx.addMember(t, "lock-guest", "GuestPC", "访客", protocol.RoleGuest)
	dgC, _, _ := fx.addMember(t, "lock-demoted", "DemotedPC", "将被降级", protocol.RolePlayer)

	hostSvc, adminASvc, adminBSvc := newServiceID(t), newServiceID(t), newServiceID(t)
	playerSvc, demotedSvc := newServiceID(t), newServiceID(t)
	tunnelCreate(t, fx.host, netID, hostSvc, "host-svc", "tcp", 6001, 7001)
	tunnelCreate(t, adminA, netID, adminASvc, "admin-a-svc", "tcp", 6002, 7002)
	tunnelCreate(t, adminB, netID, adminBSvc, "admin-b-svc", "tcp", 6003, 7003)
	tunnelCreate(t, playerC, netID, playerSvc, "player-svc", "tcp", 6004, 7004)
	tunnelCreate(t, dgC, netID, demotedSvc, "demoted-svc", "tcp", 6006, 7006)

	// ---- 无权限/不合法目标的锁定 ----
	// 玩家/访客不能锁定任何隧道（含自己的）。
	callErr(t, playerC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: adminASvc}, protocol.CodeForbidden)
	callErr(t, guestC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	// 管理员仅可锁定当前角色为玩家的成员所拥有的隧道：不能锁房主/管理员/自己/访客保留的隧道。
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: hostSvc}, protocol.CodeForbidden)
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: adminBSvc}, protocol.CodeForbidden)
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: adminASvc}, protocol.CodeForbidden)
	// 房主仅可锁定管理员/玩家隧道：不能锁自己的/房主的（访客保留见 TestHostLevelLockAndGuestRetainedUnlock）。
	callErr(t, fx.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: hostSvc}, protocol.CodeForbidden)
	// 字段/查找顺序。
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID}, protocol.CodeBadRequest)
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: newServiceID(t)}, protocol.CodeTunnelNotFound)
	// 解锁：目标无锁 → TUNNEL_NOT_LOCKED；玩家/访客 → FORBIDDEN。
	callErr(t, adminA, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeTunnelNotLocked)
	callErr(t, fx.host, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeTunnelNotLocked)
	callErr(t, playerC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, guestC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, adminA, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: newServiceID(t)}, protocol.CodeTunnelNotFound)
	callErr(t, adminA, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID}, protocol.CodeBadRequest)

	// ---- 管理员锁定玩家隧道 → admin 级锁 ----
	pre := callOK[protocol.NetworkData](t, adminA, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	env.clock.Advance(time.Second)
	lockAt := env.clock.Now().Unix()
	locked := tunnelLock(t, adminA, netID, playerSvc)
	lt := mustTunnel(t, locked, playerSvc)
	if lt.Lock == nil || lt.Lock.Level != protocol.LockLevelAdmin || lt.Lock.ActorRole != protocol.RoleAdmin || lt.Lock.ActorID != adminAID || lt.Lock.LockedAt != lockAt {
		t.Fatalf("admin lock fields unexpected: %+v", lt.Lock)
	}
	if !lt.Enabled || lt.Online || lt.UpdatedAt != lockAt || locked.Revision != pre.Revision+1 {
		t.Fatalf("admin lock state unexpected: %+v rev=%d(want %d)", *lt, locked.Revision, pre.Revision+1)
	}
	// 在线成员（含所有者自身）收到锁变更快照事件。
	pev := playerC.waitNetworkEventAtLeast(locked.Revision, 2*time.Second)
	if pTun := mustTunnel(t, pev, playerSvc); pTun.Lock == nil || pTun.Lock.Level != protocol.LockLevelAdmin || pTun.Online {
		t.Fatalf("owner did not receive lock state event: %+v", pTun)
	}
	// 管理员（任一）再次锁定 → 幂等 no-op（保留原 actor/locked_at，不递增 revision）。
	env.clock.Advance(time.Second)
	relock := tunnelLock(t, adminB, netID, playerSvc)
	rt := mustTunnel(t, relock, playerSvc)
	if rt.Lock == nil || rt.Lock.ActorID != adminAID || rt.Lock.LockedAt != lockAt || relock.Revision != locked.Revision || rt.UpdatedAt != lockAt {
		t.Fatalf("admin relock should be idempotent no-op: %+v rev=%d(want %d)", rt.Lock, relock.Revision, locked.Revision)
	}
	// 所有者不能靠 TUNNEL_SET_ENABLED(true) 绕过锁 → TUNNEL_LOCKED；停用总是允许（即使被锁）。
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: playerSvc, Enabled: true}, protocol.CodeTunnelLocked)
	env.clock.Advance(time.Second)
	offWhileLocked := tunnelSetEnabled(t, playerC, netID, playerSvc, false)
	if tun := mustTunnel(t, offWhileLocked, playerSvc); tun.Enabled || tun.Lock == nil || tun.Online || tun.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("disable while locked unexpected: %+v", *tun)
	}
	// 已停用但被锁：再次启用仍 TUNNEL_LOCKED（锁优先）。
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: playerSvc, Enabled: true}, protocol.CodeTunnelLocked)
	// 锁定不阻止所有者修改参数（仍离线、锁保留）。
	env.clock.Advance(time.Second)
	updWhileLocked := callOK[protocol.NetworkData](t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: playerSvc, Name: "player-locked-renamed", Protocol: "tcp", LocalPort: 6014, ExternalPort: 7014})
	if tun := mustTunnel(t, updWhileLocked.Network, playerSvc); tun.Name != "player-locked-renamed" || tun.Lock == nil || tun.Online || tun.Enabled {
		t.Fatalf("update while locked unexpected: %+v", *tun)
	}

	// ---- 房主锁定已有 admin 锁的玩家隧道 → 升级为 host 级锁 ----
	env.clock.Advance(time.Second)
	upgradeAt := env.clock.Now().Unix()
	beforeUpgrade := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	upgraded := tunnelLock(t, fx.host, netID, playerSvc)
	ut := mustTunnel(t, upgraded, playerSvc)
	if ut.Lock == nil || ut.Lock.Level != protocol.LockLevelHost || ut.Lock.ActorRole != protocol.RoleHost || !ut.Lock.ActorID.IsZero() || ut.Lock.LockedAt != upgradeAt {
		t.Fatalf("admin→host lock upgrade fields unexpected: %+v", ut.Lock)
	}
	if ut.Enabled || ut.Online || ut.UpdatedAt != upgradeAt || upgraded.Revision != beforeUpgrade.Revision+1 {
		t.Fatalf("lock upgrade state unexpected: %+v rev=%d(want %d)", *ut, upgraded.Revision, beforeUpgrade.Revision+1)
	}
	// 已有 host 级锁：管理员锁定 → FORBIDDEN；房主再次锁定 → 幂等 no-op。
	env.clock.Advance(time.Second)
	callErr(t, adminA, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	hostRelock := tunnelLock(t, fx.host, netID, playerSvc)
	if tun := mustTunnel(t, hostRelock, playerSvc); tun.Lock.LockedAt != upgradeAt || hostRelock.Revision != upgraded.Revision {
		t.Fatalf("host relock should be no-op: %+v rev=%d(want %d)", tun.Lock, hostRelock.Revision, upgraded.Revision)
	}
	// 解锁 host 级：管理员 → FORBIDDEN；玩家/访客 → FORBIDDEN；房主 → 成功。
	callErr(t, adminA, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, adminB, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	env.clock.Advance(time.Second)
	unlockAt := env.clock.Now().Unix()
	unlocked := tunnelUnlock(t, fx.host, netID, playerSvc)
	if tun := mustTunnel(t, unlocked, playerSvc); tun.Lock != nil || tun.Enabled || tun.Online || tun.UpdatedAt != unlockAt {
		t.Fatalf("host unlock of host-level lock unexpected: %+v", *tun)
	}
	// 解锁不恢复旧 enabled；所有者需重新启用才在线。
	reEnabled := tunnelSetEnabled(t, playerC, netID, playerSvc, true)
	if tun := mustTunnel(t, reEnabled, playerSvc); !tun.Enabled || !tun.Online || tun.Lock != nil {
		t.Fatalf("re-enable after unlock unexpected: %+v", *tun)
	}

	// ---- 管理员级锁：其他管理员也可解锁（不要求施加者）----
	env.clock.Advance(time.Second)
	locked2 := tunnelLock(t, adminA, netID, playerSvc)
	if tun := mustTunnel(t, locked2, playerSvc); tun.Lock == nil || tun.Lock.ActorID != adminAID {
		t.Fatalf("second admin lock unexpected: %+v", tun.Lock)
	}
	env.clock.Advance(time.Second)
	unlockedByB := tunnelUnlock(t, adminB, netID, playerSvc)
	if tun := mustTunnel(t, unlockedByB, playerSvc); tun.Lock != nil || !tun.Enabled || !tun.Online {
		t.Fatalf("admin B unlock of admin A's lock unexpected: %+v", *tun)
	}
}

func TestHostLevelLockAndGuestRetainedUnlock(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "lock-host-level")
	netID := fx.networkID
	adminC, _, _ := fx.addMember(t, "hl-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	playerC, _, _ := fx.addMember(t, "hl-player", "PlayerPC", "玩家", protocol.RolePlayer)
	demotedC, _, demotedID := fx.addMember(t, "hl-demoted", "DemotedPC", "降级者", protocol.RolePlayer)

	adminSvc, playerSvc, demotedSvc, lockHistSvc := newServiceID(t), newServiceID(t), newServiceID(t), newServiceID(t)
	tunnelCreate(t, adminC, netID, adminSvc, "admin-svc", "tcp", 6101, 7101)
	tunnelCreate(t, playerC, netID, playerSvc, "player-svc", "tcp", 6102, 7102)
	tunnelCreate(t, demotedC, netID, demotedSvc, "demoted-svc", "tcp", 6103, 7103)
	tunnelCreate(t, demotedC, netID, lockHistSvc, "hist-svc", "tcp", 6104, 7104)

	// 房主锁定管理员隧道 → host 级锁（actor_id 全零、actor_role=1）；enabled 不变、online=false。
	env.clock.Advance(time.Second)
	lockAt := env.clock.Now().Unix()
	pre := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	st := tunnelLock(t, fx.host, netID, adminSvc)
	at := mustTunnel(t, st, adminSvc)
	if at.Lock == nil || at.Lock.Level != protocol.LockLevelHost || at.Lock.ActorRole != protocol.RoleHost || !at.Lock.ActorID.IsZero() || at.Lock.LockedAt != lockAt {
		t.Fatalf("host lock on admin tunnel fields unexpected: %+v", at.Lock)
	}
	if !at.Enabled || at.Online || at.UpdatedAt != lockAt || st.Revision != pre.Revision+1 {
		t.Fatalf("host lock on admin tunnel state unexpected: %+v", *at)
	}
	// 管理员不能启用/解锁 host 级锁；管理员可停用自己的被锁隧道；房主解锁后 enabled 保持 false → 需所有者显式启用。
	callErr(t, adminC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: adminSvc}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: adminSvc, Enabled: true}, protocol.CodeTunnelLocked)
	offSt := tunnelSetEnabled(t, adminC, netID, adminSvc, false)
	if tun := mustTunnel(t, offSt, adminSvc); tun.Enabled || tun.Online || tun.Lock == nil {
		t.Fatalf("admin disable while host-locked unexpected: %+v", *tun)
	}
	env.clock.Advance(time.Second)
	unlockSt := tunnelUnlock(t, fx.host, netID, adminSvc)
	if tun := mustTunnel(t, unlockSt, adminSvc); tun.Lock != nil || tun.Enabled || tun.Online || tun.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("host unlock admin tunnel unexpected: %+v", *tun)
	}
	env.clock.Advance(time.Second)
	onSt := tunnelSetEnabled(t, adminC, netID, adminSvc, true)
	if tun := mustTunnel(t, onSt, adminSvc); !tun.Enabled || !tun.Online {
		t.Fatalf("admin re-enable after unlock unexpected: %+v", *tun)
	}

	// 房主直接锁定玩家隧道（无既有锁）→ host 级锁；管理员之后锁同一隧道 → FORBIDDEN。
	env.clock.Advance(time.Second)
	hostLockPlayer := tunnelLock(t, fx.host, netID, playerSvc)
	if tun := mustTunnel(t, hostLockPlayer, playerSvc); tun.Lock == nil || tun.Lock.Level != protocol.LockLevelHost || !tun.Lock.ActorID.IsZero() {
		t.Fatalf("host direct lock on player tunnel unexpected: %+v", tun.Lock)
	}
	callErr(t, adminC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: playerSvc}, protocol.CodeForbidden)
	// 所有者删除被锁的自己的隧道：允许（释放锁与端口）。
	del := tunnelDelete(t, playerC, netID, playerSvc)
	if findTunnel(del, playerSvc) != nil {
		t.Fatal("owner could not delete own locked tunnel")
	}

	// 访客保留隧道上的历史锁：
	// 1) demoted 的两条隧道先被管理员锁 admin 级（其中 lockHistSvc 由管理员 A 锁定）。
	env.clock.Advance(time.Second)
	_ = tunnelLock(t, adminC, netID, lockHistSvc)
	_ = demotedID
	// 房主降级 demoted 为访客：全部自有隧道 guest_retained、enabled=false、quota_disabled=false；锁原样保留。
	env.clock.Advance(time.Second)
	dgAt := env.clock.Now().Unix()
	dgSt := setRole(t, fx.host, netID, demotedID, protocol.RoleGuest)
	histTun := mustTunnel(t, dgSt, lockHistSvc)
	if !histTun.GuestRetained || histTun.Enabled || histTun.QuotaDisabled || histTun.Online || histTun.Lock == nil || histTun.Lock.Level != protocol.LockLevelAdmin {
		t.Fatalf("guest-retained tunnel should keep lock: %+v", *histTun)
	}
	if histTun.UpdatedAt != dgAt {
		t.Fatalf("guest-retained tunnel updated_at = %d, want %d", histTun.UpdatedAt, dgAt)
	}
	// 降级后：管理员/房主不能锁定访客保留隧道（CanLockTunnel 目标角色=guest）。
	callErr(t, adminC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: demotedSvc}, protocol.CodeForbidden)
	callErr(t, fx.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: demotedSvc}, protocol.CodeForbidden)
	// 访客所有者对保留隧道一切启停/改参数 → TUNNEL_RETAINED（即使隧道上有历史锁，保留优先）。
	callErr(t, demotedC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: lockHistSvc, Enabled: true}, protocol.CodeTunnelRetained)
	callErr(t, demotedC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: lockHistSvc, Enabled: false}, protocol.CodeTunnelRetained)
	callErr(t, demotedC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: lockHistSvc, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 7104}, protocol.CodeTunnelRetained)
	callErr(t, demotedC, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: netID, ServiceID: lockHistSvc}, protocol.CodeForbidden)
	callErr(t, demotedC, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: lockHistSvc}, protocol.CodeForbidden)
	// 管理员可解锁 admin 级历史锁（按锁级别判定），但隧道保持 guest_retained、enabled=false、离线。
	env.clock.Advance(time.Second)
	histUnlocked := tunnelUnlock(t, adminC, netID, lockHistSvc)
	if tun := mustTunnel(t, histUnlocked, lockHistSvc); tun.Lock != nil || !tun.GuestRetained || tun.Enabled || tun.Online || tun.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("admin unlock of guest-retained admin lock unexpected: %+v", *tun)
	}
	// 对另一条无锁的访客保留隧道：房主解锁 → TUNNEL_NOT_LOCKED；管理员也不能解锁。
	callErr(t, fx.host, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: netID, ServiceID: demotedSvc}, protocol.CodeTunnelNotLocked)
	// 访客保留隧道仅可删除（所有者/管理员/房主）：访客所有者删除自己的另一条。
	delG := tunnelDelete(t, demotedC, netID, demotedSvc)
	if findTunnel(delG, demotedSvc) != nil {
		t.Fatal("guest owner could not delete own retained tunnel")
	}
}
