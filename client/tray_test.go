package client

import (
	"context"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestTrayToggleSemantics 覆盖托盘批量开关（跨所有已连接网络的所有自有隧道）：
//   - 任一自有非保留隧道 enabled==true → 停用全部 enabled==true 的自有非保留隧道（被锁的也可停用；访客保留不发送）；
//   - 全部停用 → 仅启用“有资格启用”的自有隧道（角色非访客、非保留、无锁、非配额禁用），被锁/配额禁用跳过且不绕过；
//   - TunnelSwitchState（CanToggle/WillDisable/Label/计数）随快照变化；无自有可启停隧道时 Action=none；
//   - 逐隧道结构化结果（ok/skipped/failed + Code），只操作自己的隧道。
func TestTrayToggleSemantics(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	c := newCluster(t, "tray")
	nid := c.nid
	host := c.host

	alice, ast := c.join(t, "AliceTrayPC", newFP("test/tray-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	bob, bst := c.join(t, "BobTrayPC", newFP("test/tray-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)

	// ---- 房主：2 条自有隧道（均启用）→ 切换为全部停用 → 再切换为全部启用 ----
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "H1", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("host CreateTunnel H1: %v", err)
	}
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "H2", Protocol: "udp", LocalPort: freePort(t, "udp"), ExternalPort: freePort(t, "udp")}); err != nil {
		t.Fatalf("host CreateTunnel H2: %v", err)
	}
	h1id := waitTunnelID(t, host.mgr, nid, "H1")
	h2id := waitTunnelID(t, host.mgr, nid, "H2")
	// 初始：两条启用 → WillDisable=true，Label=关闭所有隧道，EnabledCount=2，EligibleCount=0。
	info := host.mgr.TunnelSwitchState()
	if !info.CanToggle || !info.WillDisable || info.Action != "disable" || info.Label != "关闭所有隧道" || info.EnabledCount != 2 || info.EligibleCount != 0 || info.OwnTunnelCount != 2 {
		t.Fatalf("host initial tray state wrong: %+v", info)
	}
	res, err := host.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("host ToggleAllTunnels(disable): %v", err)
	}
	if res.Action != "disabled" || res.SucceededCount != 2 || res.FailedCount != 0 || res.SkippedCount != 0 || len(res.Items) != 2 {
		t.Fatalf("host disable result wrong: %+v", res)
	}
	for _, it := range res.Items {
		if it.Outcome != "ok" || it.Action != "disabled" || it.NetworkID != nid || it.Code != "" {
			t.Fatalf("host disable item wrong: %+v", it)
		}
	}
	if res.Tray.CanToggle != true || res.Tray.WillDisable != false || res.Tray.Action != "enable" || res.Tray.Label != "开启所有隧道" || res.Tray.EnabledCount != 0 || res.Tray.EligibleCount != 2 {
		t.Fatalf("host tray after disable wrong: %+v", res.Tray)
	}
	waitTunnel(t, host.mgr, nid, h1id, 3*time.Second, "H1 disabled offline", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	waitTunnel(t, host.mgr, nid, h2id, 3*time.Second, "H2 disabled offline", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })

	info = host.mgr.TunnelSwitchState()
	if !info.CanToggle || info.WillDisable || info.Action != "enable" || info.Label != "开启所有隧道" || info.EligibleCount != 2 || info.EnabledCount != 0 {
		t.Fatalf("host tray before enable wrong: %+v", info)
	}
	res, err = host.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("host ToggleAllTunnels(enable): %v", err)
	}
	if res.Action != "enabled" || res.SucceededCount != 2 || res.FailedCount != 0 || len(res.Items) != 2 {
		t.Fatalf("host enable result wrong: %+v", res)
	}
	for _, it := range res.Items {
		if it.Outcome != "ok" || it.Action != "enabled" {
			t.Fatalf("host enable item wrong: %+v", it)
		}
	}
	if !res.Tray.WillDisable || res.Tray.Label != "关闭所有隧道" || res.Tray.EnabledCount != 2 || res.Tray.EligibleCount != 0 {
		t.Fatalf("host tray after enable wrong: %+v", res.Tray)
	}
	waitTunnel(t, host.mgr, nid, h1id, 3*time.Second, "H1 enabled online", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })
	waitTunnel(t, host.mgr, nid, h2id, 3*time.Second, "H2 enabled online", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })

	// ---- 管理员：自有隧道被房主锁定（host 级）----
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "A1", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("alice CreateTunnel A1: %v", err)
	}
	a1id := waitTunnelID(t, alice.mgr, nid, "A1")
	// 跨客户端同步（LN-R021-01）：host 的 LockTunnel 先按房主本机快照预检；等待房主快照已包含 Alice 的 A1
	// 且权限状态就绪（所有者 Alice 为管理员 → 房主可施加 host 级锁；启用中、尚未被锁）。
	waitForTunnelInSnapshot(t, host.mgr, nid, a1id, 4*time.Second, "host snapshot has alice A1 (admin-owned, enabled, unlocked) before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		if tt.OwnerType != protocol.OwnerTypeMember || tt.OwnerID.String() != aliceID || !tt.Enabled || tt.Lock != nil {
			return false
		}
		mem, ok := st.FindMember(aliceID)
		return ok && mem.Role == protocol.RoleAdmin && st.MyRole == protocol.RoleHost
	})
	if _, err := host.mgr.LockTunnel(ctx, nid, a1id); err != nil {
		t.Fatalf("host lock alice A1: %v", err)
	}
	waitTunnel(t, alice.mgr, nid, a1id, 3*time.Second, "A1 locked host, enabled stays true", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && tt.Enabled && !tt.Online
	})
	// 被锁但 enabled==true 的非保留自有隧道仍计入 EnabledCount → 切换先全部停用（停用被锁隧道是允许的）。
	infoA := alice.mgr.TunnelSwitchState()
	if !infoA.CanToggle || !infoA.WillDisable || infoA.EnabledCount != 1 || infoA.EligibleCount != 0 || infoA.OwnTunnelCount != 1 || infoA.Label != "关闭所有隧道" {
		t.Fatalf("alice tray before disable wrong: %+v", infoA)
	}
	resA, err := alice.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("alice ToggleAllTunnels(disable locked): %v", err)
	}
	if resA.Action != "disabled" || resA.SucceededCount != 1 || resA.FailedCount != 0 || len(resA.Items) != 1 || resA.Items[0].Outcome != "ok" {
		t.Fatalf("alice disable locked result wrong: %+v", resA)
	}
	waitTunnel(t, alice.mgr, nid, a1id, 3*time.Second, "A1 disabled while still locked", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && !tt.Enabled && !tt.Online
	})
	// 全部停用后：被锁隧道不可启用 → 无可启用者 → 菜单置灰（CanToggle=false、Label 空）、切换 Action=none、不发请求。
	infoA = alice.mgr.TunnelSwitchState()
	if infoA.CanToggle || infoA.WillDisable || infoA.EligibleCount != 0 || infoA.EnabledCount != 0 || infoA.Label != "" || infoA.Action != "none" {
		t.Fatalf("alice tray should be disabled when only locked tunnel disabled: %+v", infoA)
	}
	resA, err = alice.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("alice ToggleAllTunnels(noop): %v", err)
	}
	if resA.Action != "none" || len(resA.Items) != 0 || resA.SucceededCount != 0 || resA.FailedCount != 0 || !resA.Tray.WillDisable == false && resA.Tray.CanToggle {
		t.Fatalf("alice noop toggle result wrong: %+v", resA)
	}
	// 确认未绕过锁：隧道保持停用、锁仍在、离线。
	waitTunnel(t, alice.mgr, nid, a1id, 2*time.Second, "A1 stays disabled+locked after noop", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && !tt.Enabled && !tt.Online
	})
	// 房主解锁 → 管理员菜单变为“开启所有隧道”；切换后启用并在线。
	if _, err := host.mgr.UnlockTunnel(ctx, nid, a1id); err != nil {
		t.Fatalf("host unlock A1: %v", err)
	}
	waitTunnel(t, alice.mgr, nid, a1id, 3*time.Second, "A1 unlocked still disabled", func(tt protocol.Tunnel) bool { return tt.Lock == nil && !tt.Enabled && tt.Online == false })
	infoA = alice.mgr.TunnelSwitchState()
	if !infoA.CanToggle || infoA.WillDisable || infoA.EligibleCount != 1 || infoA.Label != "开启所有隧道" {
		t.Fatalf("alice tray after unlock wrong: %+v", infoA)
	}
	resA, err = alice.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("alice ToggleAllTunnels(enable): %v", err)
	}
	if resA.Action != "enabled" || resA.SucceededCount != 1 || resA.FailedCount != 0 || len(resA.Items) != 1 || resA.Items[0].Outcome != "ok" {
		t.Fatalf("alice enable result wrong: %+v", resA)
	}
	waitTunnel(t, alice.mgr, nid, a1id, 3*time.Second, "A1 online after enable", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })

	// ---- 玩家：B1 启用 + B2 启用且被管理员锁定；切换停用两条都成功；再次切换仅启用 B1（B2 被锁跳过，不绕过）----
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "B1", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("bob CreateTunnel B1: %v", err)
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "B2", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("bob CreateTunnel B2: %v", err)
	}
	b1id := waitTunnelID(t, bob.mgr, nid, "B1")
	b2id := waitTunnelID(t, bob.mgr, nid, "B2")
	// 跨客户端同步（LN-R021-01）：alice 的 LockTunnel 先按自己的本机快照预检；等待 Alice 已看到 Bob（玩家）
	// 的 B2 且启用中、尚未被锁，同时 Alice 自己为管理员、Bob 在其快照中的当前角色为玩家（可施加 admin 级锁）。
	waitForTunnelInSnapshot(t, alice.mgr, nid, b2id, 4*time.Second, "alice snapshot has bob B2 (player-owned, enabled, unlocked) before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		if tt.OwnerType != protocol.OwnerTypeMember || tt.OwnerID.String() != bobID || !tt.Enabled || tt.Lock != nil {
			return false
		}
		mem, ok := st.FindMember(bobID)
		return ok && mem.Role == protocol.RolePlayer && st.MyRole == protocol.RoleAdmin
	})
	if _, err := alice.mgr.LockTunnel(ctx, nid, b2id); err != nil {
		t.Fatalf("admin lock bob B2: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b2id, 3*time.Second, "B2 admin-locked enabled stays true", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin && tt.Enabled && !tt.Online && tt.Lock.ActorID.String() == aliceID
	})
	infoB := bob.mgr.TunnelSwitchState()
	if !infoB.CanToggle || !infoB.WillDisable || infoB.EnabledCount != 2 || infoB.EligibleCount != 0 || infoB.OwnTunnelCount != 2 {
		t.Fatalf("bob tray initial wrong: %+v", infoB)
	}
	resB, err := bob.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("bob ToggleAllTunnels(disable): %v", err)
	}
	if resB.Action != "disabled" || resB.SucceededCount != 2 || resB.FailedCount != 0 || resB.SkippedCount != 0 {
		t.Fatalf("bob disable result wrong: %+v", resB)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "B1 disabled", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	waitTunnel(t, bob.mgr, nid, b2id, 3*time.Second, "B2 disabled (allowed while locked)", func(tt protocol.Tunnel) bool {
		return !tt.Enabled && !tt.Online && tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin
	})
	infoB = bob.mgr.TunnelSwitchState()
	if !infoB.CanToggle || infoB.WillDisable || infoB.EnabledCount != 0 || infoB.EligibleCount != 1 || infoB.Label != "开启所有隧道" {
		t.Fatalf("bob tray before enable wrong: %+v", infoB)
	}
	resB, err = bob.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("bob ToggleAllTunnels(enable): %v", err)
	}
	if resB.Action != "enabled" || resB.SucceededCount != 1 || resB.FailedCount != 0 || resB.SkippedCount != 1 || len(resB.Items) != 2 {
		t.Fatalf("bob enable result wrong: %+v", resB)
	}
	bySID := map[string]ToggleItem{}
	for _, it := range resB.Items {
		bySID[it.ServiceID] = it
	}
	if it := bySID[b1id]; it.Outcome != "ok" || it.Action != "enabled" {
		t.Fatalf("bob enable B1 item wrong: %+v", it)
	}
	if it := bySID[b2id]; it.Outcome != "skipped" || it.Code != protocol.CodeTunnelLocked || it.Message == "" || it.Action != "enabled" {
		t.Fatalf("bob enable B2 must be skipped TUNNEL_LOCKED (no bypass): %+v", it)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "B1 online", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })
	waitTunnel(t, bob.mgr, nid, b2id, 2*time.Second, "B2 remains disabled+locked", func(tt protocol.Tunnel) bool {
		return !tt.Enabled && !tt.Online && tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin
	})
	if resB.Tray.EnabledCount != 1 || resB.Tray.EligibleCount != 0 || !resB.Tray.WillDisable || resB.Tray.Label != "关闭所有隧道" {
		t.Fatalf("bob tray after partial enable wrong: %+v", resB.Tray)
	}
	// 再次切换（停用）：B1 成功；B2 已经停用 → skipped ALREADY_DISABLED；仍不解锁/不启用。
	resB, err = bob.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("bob ToggleAllTunnels(disable again): %v", err)
	}
	if resB.Action != "disabled" || resB.SucceededCount != 1 || resB.SkippedCount != 1 || resB.FailedCount != 0 {
		t.Fatalf("bob second disable result wrong: %+v", resB)
	}
	bySID = map[string]ToggleItem{}
	for _, it := range resB.Items {
		bySID[it.ServiceID] = it
	}
	if it := bySID[b2id]; it.Outcome != "skipped" || it.Code != "ALREADY_DISABLED" {
		t.Fatalf("bob second disable B2 item wrong: %+v", it)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "B1 disabled again", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })

	// ---- 玩家降为访客：全部自有隧道 guest_retained（enabled=false）；托盘不可切换（无自有可启停隧道）----
	c.setRole(t, bob, bobID, protocol.RoleGuest)
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "B1 guest retained", func(tt protocol.Tunnel) bool { return tt.GuestRetained && !tt.Enabled && !tt.Online })
	waitTunnel(t, bob.mgr, nid, b2id, 3*time.Second, "B2 guest retained", func(tt protocol.Tunnel) bool { return tt.GuestRetained && !tt.Enabled && !tt.Online })
	infoB = bob.mgr.TunnelSwitchState()
	if infoB.CanToggle || infoB.WillDisable || infoB.Action != "none" || infoB.Label != "" || infoB.EnabledCount != 0 || infoB.EligibleCount != 0 || infoB.OwnTunnelCount != 2 {
		t.Fatalf("guest tray state wrong: %+v", infoB)
	}
	resB, err = bob.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		t.Fatalf("guest ToggleAllTunnels: %v", err)
	}
	if resB.Action != "none" || len(resB.Items) != 0 || resB.SucceededCount != 0 || resB.FailedCount != 0 {
		t.Fatalf("guest toggle must be no-op: %+v", resB)
	}
	// 访客仍可删除保留隧道（托盘不绕过保留，但删除入口不受影响）。
	if _, err := bob.mgr.DeleteTunnel(ctx, nid, b1id); err != nil {
		t.Fatalf("guest delete own retained B1: %v", err)
	}
	// 房主的两条隧道不受成员/管理员切换影响（只操作自己的）。
	waitTunnel(t, host.mgr, nid, h1id, 2*time.Second, "host H1 untouched", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })
	waitTunnel(t, host.mgr, nid, h2id, 2*time.Second, "host H2 untouched", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online })
}
