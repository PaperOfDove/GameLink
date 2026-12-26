package tests

import (
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestQA06_AdminAndHostLockRulesClient 用 client.Manager 公共 API 与真实数据面验证：
// 管理员仅能锁玩家隧道（admin 级，任意管理员可解）；房主锁管理员/玩家（host 级；管理员不可覆盖/解锁）；
// 锁不改 enabled、立即离线且映射撤销；所有者启用被 TUNNEL_LOCKED 拒绝；访客保留仅可删除；管理员可删访客保留隧道。
func TestQA06_AdminAndHostLockRulesClient(t *testing.T) {
	c := newQACluster(t, "QA 锁规则")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	hostEcho, adminEcho, admin2Echo, playerEcho := startQATCPEcho(t, "HOST"), startQATCPEcho(t, "ADMIN"), startQATCPEcho(t, "ADMIN2"), startQATCPEcho(t, "PLAYER")
	extH, extA, extB, extP := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)
	hostSID := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-tun", Protocol: "tcp", LocalPort: hostEcho.port, ExternalPort: extH})
	admin, adminMID := c.joinAs(t, "AdminLockPC", newQAFP("qa/dev", "admin-lock"), protocol.RoleAdmin)
	adminSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-tun", Protocol: "tcp", LocalPort: adminEcho.port, ExternalPort: extA})
	admin2, _ := c.joinAs(t, "Admin2LockPC", newQAFP("qa/dev", "admin2-lock"), protocol.RoleAdmin)
	admin2SID := mustCreateTunnel(t, admin2.mgr, c.nid, client.TunnelInput{Name: "admin2-tun", Protocol: "tcp", LocalPort: admin2Echo.port, ExternalPort: extB})
	player, _ := c.joinAs(t, "PlayerLockPC", newQAFP("qa/dev", "player-lock"), protocol.RolePlayer)
	playerSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-tun", Protocol: "tcp", LocalPort: playerEcho.port, ExternalPort: extP})
	guest, _ := c.joinAs(t, "GuestLockPC", newQAFP("qa/dev", "guest-lock"), protocol.RoleGuest)
	for _, sid := range []string{hostSID, adminSID, admin2SID, playerSID} {
		qaWaitTunnelOnline(t, guest.mgr, c.nid, sid, 8*time.Second)
	}
	// 跨客户端预检屏障：LockTunnel 会按调用者自己的本地快照预检目标存在性与所有者角色。admin 的 LockTunnel(playerSID)
	// 不能只靠 guest 看到在线来推断 admin 自己的快照已应用 player 新建的隧道（否则可能本地 TUNNEL_NOT_FOUND）。
	qaWaitTunnelOnline(t, admin.mgr, c.nid, playerSID, 6*time.Second)
	guestAddrP := loopbackAddr(t, guest.mgr, c.nid, extP)
	guestAddrA := loopbackAddr(t, guest.mgr, c.nid, extA)
	tcpEchoTaggedVia(t, guestAddrP, "PLAYER", []byte("before-admin-lock"))
	tcpEchoTaggedVia(t, guestAddrA, "ADMIN", []byte("before-host-lock"))

	// ---- 管理员锁玩家隧道（admin 级）----
	st, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, playerSID)
	if err != nil {
		t.Fatalf("admin LockTunnel(player): %v", err)
	}
	pt := mustTunnel(t, st, playerSID)
	if pt.Lock == nil || pt.Lock.Level != protocol.LockLevelAdmin || pt.Lock.ActorRole != protocol.RoleAdmin || pt.Lock.ActorID.String() != adminMID || !pt.Enabled || pt.Online {
		t.Fatalf("admin lock state wrong: %+v lock=%+v", pt, pt.Lock)
	}
	qaWaitTunnelAdminLock(t, player.mgr, c.nid, playerSID, 6*time.Second, "player sees admin lock", adminMID)
	// 请求者映射撤销：访客不能连接被锁隧道。
	tcpExpectNoListener(t, guestAddrP, 4*time.Second)
	// 所有者不能启用被锁隧道（客户端预检/服务端强制 TUNNEL_LOCKED）；可停用（enabled=false）但仍离线。
	_, err = player.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, true)
	qaExpectErrCode(t, err, protocol.CodeTunnelLocked)
	// 幂等：再次 enable 仍 TUNNEL_LOCKED。
	_, err = player.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, true)
	qaExpectErrCode(t, err, protocol.CodeTunnelLocked)
	st, err = player.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, false)
	if err != nil {
		t.Fatalf("owner disable while locked should be allowed: %v", err)
	}
	pt = mustTunnel(t, st, playerSID)
	if pt.Enabled || pt.Online || pt.Lock == nil || pt.Lock.Level != protocol.LockLevelAdmin {
		t.Fatalf("owner disable while locked state wrong: %+v", pt)
	}
	// 管理员不能直接启停他人隧道；其他管理员可解 admin 级锁；锁清除后 enabled 仍为 false（不自动恢复）。
	_, err = admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, true)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	// 跨客户端预检屏障：admin2 的 UnlockTunnel 按自己的快照判断“是否有锁/锁级别”。若 admin2 尚未应用 admin 施加的
	// admin 级锁，会本地返回 TUNNEL_NOT_LOCKED（而不是服务端成功解锁）；先等其公开快照看到该锁（此时玩家已停用，故只核对锁元数据）。
	qaWaitTunnel(t, admin2.mgr, c.nid, playerSID, 6*time.Second, "admin2 snapshot sees admin lock before unlock", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin && tt.Lock.ActorRole == protocol.RoleAdmin && tt.Lock.ActorID.String() == adminMID
	})
	st, err = admin2.mgr.UnlockTunnel(qaOpCtx(t), c.nid, playerSID)
	if err != nil {
		t.Fatalf("admin2 UnlockTunnel(admin-level lock): %v", err)
	}
	pt = mustTunnel(t, st, playerSID)
	if pt.Lock != nil || pt.Enabled || pt.Online {
		t.Fatalf("after admin unlock: lock must clear but enabled stays false/offline: %+v", pt)
	}
	// 跨客户端预检屏障：解锁是 admin2 的操作；player 自己的快照可能仍带旧 admin 锁（且 enabled=false），此时直接
	// SetTunnelEnabled(true) 会被本地预检以 TUNNEL_LOCKED 拒绝。等 player 公开快照 Lock=nil、enabled=false、离线后再启用。
	qaWaitTunnelUnlockedDisabled(t, player.mgr, c.nid, playerSID, 6*time.Second, "player snapshot sees admin2 unlock (lock=nil, enabled=false) before re-enable")
	// 所有者重新启用 → 在线、映射重建、可回显。
	if _, err = player.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, true); err != nil {
		t.Fatalf("owner re-enable after unlock: %v", err)
	}
	qaWaitTunnelOnline(t, guest.mgr, c.nid, playerSID, 6*time.Second)
	tcpEchoTaggedVia(t, guestAddrP, "PLAYER", []byte("after-admin-unlock"))

	// ---- 管理员不能锁管理员/房主/自己的隧道 ----
	// 跨客户端预检屏障：admin 的 LockTunnel(admin2SID) 按自己的快照先查隧道存在性/所有者角色；admin2 的隧道由另一客户端新建，
	// 必须等 admin 自己看到它在线（Enabled && Online 蕴含无锁、非配额禁用、非访客保留），否则可能本地 TUNNEL_NOT_FOUND。
	qaWaitTunnelOnline(t, admin.mgr, c.nid, admin2SID, 6*time.Second)
	if _, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, admin2SID); err == nil {
		t.Fatal("admin locked another admin's tunnel")
	} else {
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}
	if _, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, hostSID); err == nil {
		t.Fatal("admin locked host tunnel")
	} else {
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}
	if _, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, adminSID); err == nil {
		t.Fatal("admin locked own tunnel")
	} else {
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}

	// ---- 房主锁管理员隧道（host 级）----
	// 跨客户端预检屏障：host 的 LockTunnel(adminSID) 按自己的快照预检目标存在、所有者角色（admin）与锁状态；
	// 等 host 自己看到 admin 的隧道 Enabled&&Online&&无锁（admin 已被提升并建隧道）。
	qaWaitTunnelOnline(t, c.host.mgr, c.nid, adminSID, 6*time.Second)
	st, err = c.host.mgr.LockTunnel(qaOpCtx(t), c.nid, adminSID)
	if err != nil {
		t.Fatalf("host LockTunnel(admin): %v", err)
	}
	at := mustTunnel(t, st, adminSID)
	if at.Lock == nil || at.Lock.Level != protocol.LockLevelHost || at.Lock.ActorRole != protocol.RoleHost || !at.Lock.ActorID.IsZero() || !at.Enabled || at.Online {
		t.Fatalf("host lock state wrong: %+v lock=%+v", at, at.Lock)
	}
	tcpExpectNoListener(t, guestAddrA, 4*time.Second)
	// 管理员所有者不能启用；管理员不能解锁/覆盖房主锁；管理员仍可停用自己的被锁隧道。
	// 跨客户端预检屏障（LN-R024-01 根因）：房主锁由另一客户端施加；必须等 admin 自己的公开快照应用 host 级锁
	// （level=host、actor_role=host、actor_id 零值、enabled=true、offline）后再执行依赖快照的断言。否则旧快照
	// （无锁且 enabled=true）会让 SetTunnelEnabled(true) 走幂等 no-op 返回 nil；UnlockTunnel/LockTunnel 也会按旧锁状态误判。
	ql := qaWaitTunnelHostLock(t, admin.mgr, c.nid, adminSID, 6*time.Second, "admin snapshot sees host lock before owner/admin assertions")
	if ql.Lock.Level != protocol.LockLevelHost || ql.Lock.ActorRole != protocol.RoleHost || !ql.Lock.ActorID.IsZero() || !ql.Enabled || ql.Online {
		t.Fatalf("admin snapshot host lock metadata wrong: %+v lock=%+v", ql, ql.Lock)
	}
	_, err = admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, true)
	qaExpectErrCode(t, err, protocol.CodeTunnelLocked)
	_, err = admin.mgr.UnlockTunnel(qaOpCtx(t), c.nid, adminSID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	_, err = admin.mgr.LockTunnel(qaOpCtx(t), c.nid, adminSID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	// 另一管理员也不能解锁房主锁/覆盖。
	// 跨客户端预检屏障：admin2 的 UnlockTunnel 按自己的快照判断锁是否存在/级别；等它应用 host 级锁后再断言 FORBIDDEN，
	// 避免旧快照无锁时本地返回 TUNNEL_NOT_LOCKED（或旧 admin 锁时请求到服务端）造成与预期不同的错误码。
	qaWaitTunnelHostLock(t, admin2.mgr, c.nid, adminSID, 6*time.Second, "admin2 snapshot sees host lock before unlock/relock assertions")
	_, err = admin2.mgr.UnlockTunnel(qaOpCtx(t), c.nid, adminSID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	_, err = admin2.mgr.LockTunnel(qaOpCtx(t), c.nid, adminSID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	// 管理员可在被房主锁定时停用自己的隧道（enabled 变 false）。
	st, err = admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, false)
	if err != nil {
		t.Fatalf("owner disable under host lock: %v", err)
	}
	if at = mustTunnel(t, st, adminSID); at.Enabled || at.Online || at.Lock == nil || at.Lock.Level != protocol.LockLevelHost {
		t.Fatalf("owner disable under host lock state wrong: %+v", at)
	}
	// 房主解锁；不自动恢复（enabled=false）；所有者启用后在线。
	st, err = c.host.mgr.UnlockTunnel(qaOpCtx(t), c.nid, adminSID)
	if err != nil {
		t.Fatalf("host UnlockTunnel: %v", err)
	}
	if at = mustTunnel(t, st, adminSID); at.Lock != nil || at.Enabled || at.Online {
		t.Fatalf("after host unlock state wrong: %+v", at)
	}
	// 跨客户端预检屏障：解锁是房主的操作；admin 自己的快照仍可能是“host 锁 + enabled=false”，直接启用会被本地
	// 预检以 TUNNEL_LOCKED 拒绝。等 admin 公开快照 Lock=nil、enabled=false、离线后再由所有者重新启用。
	qaWaitTunnelUnlockedDisabled(t, admin.mgr, c.nid, adminSID, 6*time.Second, "admin snapshot sees host unlock (lock=nil, enabled=false) before re-enable")
	if _, err = admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, true); err != nil {
		t.Fatalf("admin re-enable after host unlock: %v", err)
	}
	qaWaitTunnelOnline(t, guest.mgr, c.nid, adminSID, 6*time.Second)
	tcpEchoTaggedVia(t, guestAddrA, "ADMIN", []byte("after-host-unlock"))

	// ---- 访客保留：仅可删除；房主/管理员不能锁；管理员可删除访客保留隧道 ----
	// 把访客提升为玩家创建 2 条隧道，再降回访客。
	c.setRole(t, c.host, guest, qaStatus(t, guest.mgr, c.nid).MyMemberID, protocol.RolePlayer)
	gEcho := startQATCPEcho(t, "GUEST")
	extG := freeTCPPort(t)
	gSID := mustCreateTunnel(t, guest.mgr, c.nid, client.TunnelInput{Name: "guest-retained-tun", Protocol: "tcp", LocalPort: gEcho.port, ExternalPort: extG})
	qaWaitTunnelOnline(t, admin2.mgr, c.nid, gSID, 6*time.Second)
	// 提升前 admin2 作为请求者访问访客的玩家隧道（非自有在线映射）。
	tcpEchoTaggedVia(t, loopbackAddr(t, admin2.mgr, c.nid, extG), "GUEST", []byte("guest-was-player"))
	c.setRole(t, c.host, guest, qaStatus(t, guest.mgr, c.nid).MyMemberID, protocol.RoleGuest)
	gt := qaWaitTunnel(t, guest.mgr, c.nid, gSID, 6*time.Second, "guest retained flags", func(tt protocol.Tunnel) bool {
		return tt.GuestRetained && !tt.Enabled && !tt.Online && !tt.QuotaDisabled
	})
	if gt.Enabled || gt.Online {
		t.Fatalf("guest retained tunnel still enabled/online: %+v", gt)
	}
	// 请求者映射撤销。
	tcpExpectNoListener(t, loopbackAddr(t, admin2.mgr, c.nid, extG), 4*time.Second)
	// 访客：启停/改参数恒 TUNNEL_RETAINED（true/false 都一样）；可删除自有保留隧道。
	for _, wantEnabled := range []bool{true, false} {
		_, err = guest.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, gSID, wantEnabled)
		qaExpectErrCode(t, err, protocol.CodeTunnelRetained)
	}
	_, err = guest.mgr.UpdateTunnel(qaOpCtx(t), c.nid, gSID, client.TunnelInput{Name: "renamed", Protocol: "tcp", LocalPort: gEcho.port, ExternalPort: extG})
	qaExpectErrCode(t, err, protocol.CodeTunnelRetained)
	// 托盘：访客无可启停隧道 → 不可切换、Toggle 为 no-op，不绕过保留。
	tsi := guest.mgr.TunnelSwitchState()
	if tsi.CanToggle || tsi.WillDisable || tsi.Action != "none" || tsi.EnabledCount != 0 || tsi.EligibleCount != 0 || tsi.OwnTunnelCount != 1 || tsi.Label != "" {
		t.Fatalf("guest tray state wrong for retained-only tunnels: %+v", tsi)
	}
	tres, err := guest.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("guest ToggleAllTunnels: %v", err)
	}
	if tres.Action != "none" || len(tres.Items) != 0 || tres.SucceededCount != 0 || tres.FailedCount != 0 || tres.SkippedCount != 0 {
		t.Fatalf("guest toggle on retained-only tunnels must be no-op: %+v", tres)
	}
	// 跨客户端预检屏障：gSID 由 guest 创建并随后被房主降为访客保留；admin 的 LockTunnel/DeleteTunnel 按自己的快照
	// 预检目标存在性、所有者角色与 GuestRetained。等 admin 自己看到 gSID 进入访客保留状态（!Enabled&&!Online&&
	// GuestRetained，且非配额禁用）后再断言 FORBIDDEN/删除成功，避免旧快照尚无该隧道时本地 TUNNEL_NOT_FOUND。
	qaWaitTunnel(t, admin.mgr, c.nid, gSID, 6*time.Second, "admin snapshot sees gSID guest-retained before lock/delete assertions", func(tt protocol.Tunnel) bool {
		return tt.GuestRetained && !tt.Enabled && !tt.Online && !tt.QuotaDisabled
	})
	// 房主/管理员不能锁访客保留隧道。
	if _, err := c.host.mgr.LockTunnel(qaOpCtx(t), c.nid, gSID); err == nil {
		t.Fatal("host locked guest-retained tunnel")
	} else {
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}
	if _, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, gSID); err == nil {
		t.Fatal("admin locked guest-retained tunnel")
	} else {
		qaExpectErrCode(t, err, protocol.CodeForbidden)
	}
	// 管理员可删除访客保留隧道；删除后从快照消失。
	if _, err := admin.mgr.DeleteTunnel(qaOpCtx(t), c.nid, gSID); err != nil {
		t.Fatalf("admin DeleteTunnel(guest-retained): %v", err)
	}
	qaWaitTunnelGone(t, guest.mgr, c.nid, gSID, 6*time.Second)
	qaWaitTunnelGone(t, c.host.mgr, c.nid, gSID, 6*time.Second)

	// 访客保留隧道所有者自行删除也可（新建一条再删）。
	c.setRole(t, c.host, guest, qaStatus(t, guest.mgr, c.nid).MyMemberID, protocol.RolePlayer)
	gSID2 := mustCreateTunnel(t, guest.mgr, c.nid, client.TunnelInput{Name: "guest-own-delete", Protocol: "tcp", LocalPort: gEcho.port, ExternalPort: freeTCPPort(t)})
	c.setRole(t, c.host, guest, qaStatus(t, guest.mgr, c.nid).MyMemberID, protocol.RoleGuest)
	qaWaitTunnel(t, guest.mgr, c.nid, gSID2, 6*time.Second, "second guest tunnel retained", func(tt protocol.Tunnel) bool { return tt.GuestRetained && !tt.Enabled })
	if _, err := guest.mgr.DeleteTunnel(qaOpCtx(t), c.nid, gSID2); err != nil {
		t.Fatalf("guest delete own retained tunnel: %v", err)
	}
	qaWaitTunnelGone(t, guest.mgr, c.nid, gSID2, 6*time.Second)
}

// TestQA06_PlayerQuotaDemotionDeletionRecoveryClient 验证管理员→玩家降级配额重算：
// 最新 2 条免配额在线（按 created_at DESC, service_id DESC）；较早超额 quota_disabled 保留 enabled、强制离线、仍占配额；
// 被锁的免配额隧道保持离线；删除至 ≤2 恢复 quota_disabled 与在线；托盘启用跳过 quota_disabled（QUOTA_EXCEEDED）且不绕过。
func TestQA06_PlayerQuotaDemotionDeletionRecoveryClient(t *testing.T) {
	c := newQACluster(t, "QA 玩家配额")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	e1, e2, e3 := startQATCPEcho(t, "P1"), startQATCPEcho(t, "P2"), startQATCPEcho(t, "P3")
	x1, x2, x3 := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)
	member, mid := c.joinAs(t, "QuotaPlayerPC", newQAFP("qa/dev", "quota-player"), protocol.RoleAdmin)

	// 依次创建（跨秒）确保 created_at 严格递增：pt1 最旧、pt3 最新。
	pt1 := mustCreateTunnel(t, member.mgr, c.nid, client.TunnelInput{Name: "quota-1", Protocol: "tcp", LocalPort: e1.port, ExternalPort: x1})
	time.Sleep(1050 * time.Millisecond)
	pt2 := mustCreateTunnel(t, member.mgr, c.nid, client.TunnelInput{Name: "quota-2", Protocol: "tcp", LocalPort: e2.port, ExternalPort: x2})
	time.Sleep(1050 * time.Millisecond)
	pt3 := mustCreateTunnel(t, member.mgr, c.nid, client.TunnelInput{Name: "quota-3", Protocol: "tcp", LocalPort: e3.port, ExternalPort: x3})
	// 管理员阶段不受玩家 2 条配额限制（3 条均可在线）。房主快照由服务端广播异步更新：带超时等待三条均在线且免配额，
	// 而不是在成员侧操作返回后立即读取房主快照（避免慢机/高负载下快照尚未送达的假失败）。
	st := qaWaitStatus(t, c.host.mgr, c.nid, 6*time.Second, "host snapshot sees admin's 3 tunnels online/quota-free", func(s client.NetworkStatus) bool {
		for _, sid := range []string{pt1, pt2, pt3} {
			tt, ok := qaTunnel(s, sid)
			if !ok || !tt.Online || tt.QuotaDisabled {
				return false
			}
		}
		return true
	})
	for _, sid := range []string{pt1, pt2, pt3} {
		if tt := mustTunnel(t, st, sid); !tt.Online || tt.QuotaDisabled {
			t.Fatalf("admin's 3 tunnels should all be online/quota-free: %+v", tt)
		}
	}
	guest, _ := c.joinAs(t, "QuotaGuestPC", newQAFP("qa/dev", "quota-guest"), protocol.RoleGuest)
	qaWaitTunnelOnline(t, guest.mgr, c.nid, pt1, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x1), "P1", []byte("all-online-as-admin"))

	// ---- 管理员 → 玩家：最新 2 条（pt3、pt2）保持在线；最旧 pt1 quota_disabled、enabled 保留、离线 ----
	c.setRole(t, c.host, member, mid, protocol.RolePlayer)
	t1 := qaWaitTunnel(t, member.mgr, c.nid, pt1, 6*time.Second, "pt1 quota disabled offline", func(tt protocol.Tunnel) bool {
		return tt.QuotaDisabled && tt.Enabled && !tt.Online && tt.Lock == nil && !tt.GuestRetained
	})
	for _, sid := range []string{pt2, pt3} {
		tt := qaWaitTunnelOnline(t, member.mgr, c.nid, sid, 6*time.Second)
		if tt.QuotaDisabled {
			t.Fatalf("newest tunnel %s marked quota_disabled: %+v", tt.Name, tt)
		}
	}
	_ = t1
	// 访客侧：pt1 映射撤销；pt2/pt3 仍可访问。
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, x1), 4*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x2), "P2", []byte("quota-2-online"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x3), "P3", []byte("quota-3-online"))

	// 玩家启用 quota_disabled 隧道 → QUOTA_EXCEEDED（客户端预检/服务端拒绝）；创建第 4 条也被拒。
	_, err := member.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, pt1, true)
	qaExpectErrCode(t, err, protocol.CodeQuotaExceeded)
	_, err = member.mgr.CreateTunnel(qaOpCtx(t), c.nid, client.TunnelInput{Name: "quota-4", Protocol: "tcp", LocalPort: e1.port, ExternalPort: freeTCPPort(t)})
	qaExpectErrCode(t, err, protocol.CodeQuotaExceeded)

	// ---- 托盘：存在启用项 → 对全部 enabled=true 的非保留自有隧道发停用（被配额禁用但 enabled=true 的 pt1 也可停用）；
	//      全部停用后再切换 → 仅启用有资格者（pt2/pt3），pt1 被跳过 QUOTA_EXCEEDED（绝不绕过配额）----
	tsi := member.mgr.TunnelSwitchState()
	if !tsi.CanToggle || !tsi.WillDisable || tsi.Action != "disable" || tsi.EnabledCount != 3 || tsi.OwnTunnelCount != 3 || tsi.Label != "关闭所有隧道" {
		t.Fatalf("player tray state before disable wrong: %+v", tsi)
	}
	res, err := member.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("player ToggleAllTunnels(disable): %v", err)
	}
	if res.Action != "disabled" || res.SucceededCount != 3 || res.FailedCount != 0 || res.SkippedCount != 0 || len(res.Items) != 3 {
		t.Fatalf("player disable-all result wrong: %+v", res)
	}
	bySID := map[string]client.ToggleItem{}
	for _, it := range res.Items {
		bySID[it.ServiceID] = it
	}
	for _, sid := range []string{pt1, pt2, pt3} {
		if it := bySID[sid]; it.Outcome != "ok" || it.Action != "disabled" {
			t.Fatalf("disable item %s wrong: %+v", qaShort(sid), it)
		}
	}
	qaWaitTunnel(t, member.mgr, c.nid, pt1, 4*time.Second, "pt1 stays quota-disabled", func(tt protocol.Tunnel) bool {
		return tt.QuotaDisabled && !tt.Enabled && !tt.Online
	})
	qaWaitTunnel(t, member.mgr, c.nid, pt2, 4*time.Second, "pt2 disabled", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	qaWaitTunnel(t, member.mgr, c.nid, pt3, 4*time.Second, "pt3 disabled", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	// 全部停用后：有资格启用者仅 pt2/pt3（pt1 配额禁用）。
	tsi = member.mgr.TunnelSwitchState()
	if !tsi.CanToggle || tsi.WillDisable || tsi.Action != "enable" || tsi.EnabledCount != 0 || tsi.EligibleCount != 2 || tsi.Label != "开启所有隧道" {
		t.Fatalf("player tray state before enable wrong: %+v", tsi)
	}
	res, err = member.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("player ToggleAllTunnels(enable): %v", err)
	}
	if res.Action != "enabled" || res.SucceededCount != 2 || res.FailedCount != 0 || res.SkippedCount != 1 || len(res.Items) != 3 {
		t.Fatalf("player enable-all result wrong: %+v", res)
	}
	bySID = map[string]client.ToggleItem{}
	for _, it := range res.Items {
		bySID[it.ServiceID] = it
	}
	for _, sid := range []string{pt2, pt3} {
		if it := bySID[sid]; it.Outcome != "ok" || it.Action != "enabled" {
			t.Fatalf("enable item %s wrong: %+v", qaShort(sid), it)
		}
	}
	if it := bySID[pt1]; it.Outcome != "skipped" || it.Action != "enabled" || it.Code != protocol.CodeQuotaExceeded {
		t.Fatalf("pt1 enable item must be skipped QUOTA_EXCEEDED (no bypass): %+v", it)
	}
	qaWaitTunnelOnline(t, member.mgr, c.nid, pt2, 6*time.Second)
	qaWaitTunnelOnline(t, member.mgr, c.nid, pt3, 6*time.Second)
	// 事件驱动屏障：pt2/pt3 已在线且访客经 pt2 的真实 TCP 回显成功后再核对 pt1 未被任何切换绕过
	//（仍 quota_disabled、离线、enabled 保持 false），取代原来固定的 150ms sleep 观察窗口。
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x2), "P2", []byte("pt2-back-online"))
	if tt := mustTunnel(t, qaStatus(t, member.mgr, c.nid), pt1); !tt.QuotaDisabled || tt.Online || tt.Enabled {
		t.Fatalf("pt1 was bypassed by tray toggle: %+v", tt)
	}

	// ---- 管理员锁定免配额隧道 pt2：保持离线但仍免配额；pt1 仍 quota_disabled ----
	admin, adminMID := c.joinAs(t, "QuotaAdminPC", newQAFP("qa/dev", "quota-admin"), protocol.RoleAdmin)
	// 跨客户端预检屏障：新加入的管理员按自己的快照预检 LockTunnel(pt2) 的目标存在性/所有者角色/无 host 锁；
	// 等 admin 自己看到 pt2 Enabled&&Online&&无锁（属于当前玩家成员）后再锁定。
	qaWaitTunnel(t, admin.mgr, c.nid, pt2, 6*time.Second, "quota admin snapshot sees pt2 enabled/online/unlocked before lock", func(tt protocol.Tunnel) bool {
		return tt.Enabled && tt.Online && tt.Lock == nil && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == mid
	})
	if _, err := admin.mgr.LockTunnel(qaOpCtx(t), c.nid, pt2); err != nil {
		t.Fatalf("admin lock pt2: %v", err)
	}
	t2 := qaWaitTunnelAdminLock(t, member.mgr, c.nid, pt2, 6*time.Second, "member snapshot sees pt2 admin-locked offline", adminMID)
	if t2.QuotaDisabled {
		t.Fatalf("locked newest tunnel should stay quota-free: %+v", t2)
	}
	if t1 := mustTunnel(t, qaStatus(t, member.mgr, c.nid), pt1); !t1.QuotaDisabled {
		t.Fatalf("pt1 should still be quota_disabled while 3 tunnels exist: %+v", t1)
	}
	// 托盘此时：pt3 已启用、pt2 已启用（被锁也允许停用）→ 关闭所有；再次启用时 pt3 成功、pt2 被跳过 TUNNEL_LOCKED（若管理员已复原 enabled）。
	// 先直接让所有者重新启用 pt1 → 仍 QUOTA_EXCEEDED（因为 pt2 仍占配额名额，总数 3）。
	_, err = member.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, pt1, true)
	qaExpectErrCode(t, err, protocol.CodeQuotaExceeded)

	// ---- 删除 pt3（免配额、启用中）：剩余 pt1、pt2 共 2 条 → pt1 清除 quota_disabled 并自动在线（enabled 仍为 true 才有资格；此处 pt1 当前 enabled=false）----
	// 先把 pt1 置为 enabled=true？在 3 条时被 QUOTA_EXCEEDED 拒绝；规范中降级时旧超额隧道 enabled 可保留原值。
	// 本场景 pt1 的 enabled 已在托盘关闭所有时被置 false，所以删除后仍需所有者自行启用：
	// 但按规范“删除至 ≤2 恢复 quota_disabled 与在线”的前提是 enabled=true。为覆盖该路径，再建一个 3 条且 enabled 保留的场景见下。
	if _, err := member.mgr.DeleteTunnel(qaOpCtx(t), c.nid, pt3); err != nil {
		t.Fatalf("player delete pt3: %v", err)
	}
	qaWaitTunnelGone(t, member.mgr, c.nid, pt3, 6*time.Second)
	t1 = qaWaitTunnel(t, member.mgr, c.nid, pt1, 6*time.Second, "pt1 quota cleared after delete to <=2", func(tt protocol.Tunnel) bool {
		return !tt.QuotaDisabled && tt.Lock == nil
	})
	if t1.Enabled || t1.Online {
		t.Fatalf("pt1 was disabled by tray before delete, so should stay disabled (quota-free, not auto-enabled): %+v", t1)
	}
	// 所有者可重新启用 pt1（现在配额已恢复）→ 在线。
	if _, err := member.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, pt1, true); err != nil {
		t.Fatalf("player re-enable pt1 after quota recovery: %v", err)
	}
	qaWaitTunnel(t, member.mgr, c.nid, pt1, 6*time.Second, "pt1 online after re-enable", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online && !tt.QuotaDisabled })
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x1), "P1", []byte("pt1-recovered"))

	// pt2 被管理员锁定：所有者尝试启用 → TUNNEL_LOCKED（锁优先于配额/其它）。
	if _, err := member.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, pt2, true); err == nil {
		t.Fatal("enable of admin-locked pt2 unexpectedly succeeded")
	} else {
		// 当前 enabled 仍为 true 且被锁：SetTunnelEnabled(true) 应报 TUNNEL_LOCKED。
		qaExpectErrCode(t, err, protocol.CodeTunnelLocked)
	}
	// 管理员解锁 pt2：enabled 仍为 true → 自动恢复在线（未超配额）。
	if _, err := admin.mgr.UnlockTunnel(qaOpCtx(t), c.nid, pt2); err != nil {
		t.Fatalf("admin unlock pt2: %v", err)
	}
	qaWaitTunnelOnline(t, member.mgr, c.nid, pt2, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x2), "P2", []byte("pt2-recovered"))

	// ---- 删除恢复在线路径：再建第 3 条并降级？当前玩家只有 2 条；把成员升管理员 → 建第 3 条并保持 enabled → 降玩家 → 最旧超额 quota_disabled 且 enabled=true；删除最新一条 → 自动恢复在线 ----
	c.setRole(t, c.host, member, mid, protocol.RoleAdmin)
	time.Sleep(1050 * time.Millisecond)
	e4 := startQATCPEcho(t, "P4")
	x4 := freeTCPPort(t)
	pt4 := mustCreateTunnel(t, member.mgr, c.nid, client.TunnelInput{Name: "quota-4", Protocol: "tcp", LocalPort: e4.port, ExternalPort: x4})
	// 管理员阶段 3 条全部 enabled/online；降玩家：最新 3 条（pt4 最新，pt2、pt1 次之）中 pt4、pt2 免配额在线，pt1 超额（enabled 保持 true）离线。
	c.setRole(t, c.host, member, mid, protocol.RolePlayer)
	qaWaitTunnel(t, member.mgr, c.nid, pt1, 6*time.Second, "pt1 quota disabled again (enabled kept true)", func(tt protocol.Tunnel) bool {
		return tt.QuotaDisabled && tt.Enabled && !tt.Online
	})
	for _, sid := range []string{pt2, pt4} {
		tt := qaWaitTunnelOnline(t, member.mgr, c.nid, sid, 6*time.Second)
		if tt.QuotaDisabled {
			t.Fatalf("newest tunnel %s should be quota-free: %+v", tt.Name, tt)
		}
	}
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, x1), 4*time.Second)
	// 删除最新一条 pt4 → 剩余 pt1、pt2 共 2 条 → pt1 清除 quota_disabled 且 enabled=true/无锁/所有者在线 → 自动恢复在线。
	if _, err := member.mgr.DeleteTunnel(qaOpCtx(t), c.nid, pt4); err != nil {
		t.Fatalf("player delete pt4: %v", err)
	}
	qaWaitTunnel(t, member.mgr, c.nid, pt1, 6*time.Second, "pt1 auto-recovers online after deleting newest", func(tt protocol.Tunnel) bool {
		return !tt.QuotaDisabled && tt.Enabled && tt.Online
	})
	qaWaitTunnelOnline(t, guest.mgr, c.nid, pt1, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x1), "P1", []byte("pt1-auto-online"))
	if tt := mustTunnel(t, qaStatus(t, c.host.mgr, c.nid), pt1); tt.OwnerType != "member" || tt.OwnerID.String() != mid {
		t.Fatalf("pt1 ownership changed unexpectedly: %+v", tt)
	}
}
