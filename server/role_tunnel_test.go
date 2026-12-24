package server

import (
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func mustTunnel(t *testing.T, st protocol.NetworkState, sid protocol.ServiceID) *protocol.Tunnel {
	t.Helper()
	tun := findTunnel(st, sid)
	if tun == nil {
		t.Fatalf("tunnel %s not found in snapshot", sid)
	}
	return tun
}

func TestRolePermissionMatrix(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "role-matrix")
	netID := fx.networkID
	adminC, _, adminID := fx.addMember(t, "matrix-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	admin2C, _, admin2ID := fx.addMember(t, "matrix-admin2", "Admin2PC", "管理员2", protocol.RoleAdmin)
	playerC, _, playerID := fx.addMember(t, "matrix-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guestC, _, guestID := fx.addMember(t, "matrix-guest", "GuestPC", "访客", protocol.RoleGuest)

	// ---- MEMBER_SET_ROLE 权限 ----
	// 玩家/访客一律 FORBIDDEN（含对自己的操作）。
	callErr(t, playerC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: guestID, Role: protocol.RolePlayer}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: playerID, Role: protocol.RoleAdmin}, protocol.CodeForbidden)
	callErr(t, guestC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: guestID, Role: protocol.RoleAdmin}, protocol.CodeForbidden)
	// 管理员不能管理管理员/自己；不能授予管理员；仅玩家↔访客。
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: admin2ID, Role: protocol.RolePlayer}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: admin2ID, Role: protocol.RoleGuest}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: adminID, Role: protocol.RoleGuest}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: guestID, Role: protocol.RoleAdmin}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: playerID, Role: protocol.RoleAdmin}, protocol.CodeForbidden)
	// 管理员：访客→玩家、玩家→访客允许；同角色幂等。
	st := setRole(t, adminC, netID, guestID, protocol.RolePlayer)
	if m := findMember(st, guestID); m == nil || m.Role != protocol.RolePlayer {
		t.Fatalf("admin promote guest→player failed: %+v", m)
	}
	revBefore := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network.Revision
	noop := setRole(t, adminC, netID, guestID, protocol.RolePlayer)
	if noop.Revision != revBefore {
		t.Fatalf("same-role no-op incremented revision: %d -> %d", revBefore, noop.Revision)
	}
	st = setRole(t, adminC, netID, guestID, protocol.RoleGuest)
	if m := findMember(st, guestID); m == nil || m.Role != protocol.RoleGuest {
		t.Fatalf("admin demote player→guest failed: %+v", m)
	}
	// 管理员把玩家降访客后，该玩家立即失去玩家能力（按当前角色实时判定）。
	callErr(t, guestC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "g", Protocol: "tcp", LocalPort: 1, ExternalPort: 2}, protocol.CodeForbidden)
	// 房主：可把任意成员设为 2/3/4；不能设为 1/0/5；目标不存在 → MEMBER_NOT_FOUND。
	st = setRole(t, fx.host, netID, admin2ID, protocol.RolePlayer)
	if m := findMember(st, admin2ID); m == nil || m.Role != protocol.RolePlayer {
		t.Fatalf("host admin→player failed: %+v", m)
	}
	st = setRole(t, fx.host, netID, admin2ID, protocol.RoleAdmin)
	if m := findMember(st, admin2ID); m == nil || m.Role != protocol.RoleAdmin {
		t.Fatalf("host player→admin failed: %+v", m)
	}
	for _, badRole := range []protocol.Role{0, 1, 5, 255} {
		callErr(t, fx.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: admin2ID, Role: badRole}, protocol.CodeBadRequest)
	}
	callErr(t, fx.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: protocol.MemberID{0x01}, Role: protocol.RolePlayer}, protocol.CodeMemberNotFound)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: protocol.MemberID{0x01}, Role: protocol.RolePlayer}, protocol.CodeMemberNotFound)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: protocol.MemberID{}, Role: protocol.RolePlayer}, protocol.CodeBadRequest)

	// ---- 成员跨网络绑定：其它 network_id → FORBIDDEN；零 network_id → BAD_REQUEST ----
	otherNet := newNetworkID(t)
	callErr(t, playerC, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: otherNet}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: otherNet, Nickname: "x"}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: otherNet, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 600}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: otherNet}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: otherNet, ServiceID: newServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 1}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: otherNet, ServiceID: newServiceID(t)}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: otherNet, MemberID: playerID}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: otherNet, MemberID: playerID, Role: protocol.RoleGuest}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{}, protocol.CodeBadRequest)
	callErr(t, playerC, protocol.TypeInviteList, &protocol.InviteListRequest{}, protocol.CodeBadRequest)

	// ---- 隧道所有权与删除权限 ----
	// 玩家降回玩家（前面被管理员降为访客），管理员2保留管理员。
	setRole(t, adminC, netID, guestID, protocol.RolePlayer)
	hostSvc := newServiceID(t)
	adminSvc := newServiceID(t)
	admin2Svc := newServiceID(t)
	playerSvc := newServiceID(t)
	tunnelCreate(t, fx.host, netID, hostSvc, "host-svc", "tcp", 2001, 3001)
	tunnelCreate(t, adminC, netID, adminSvc, "admin-svc", "tcp", 2002, 3002)
	tunnelCreate(t, admin2C, netID, admin2Svc, "admin2-svc", "tcp", 2003, 3003)
	tunnelCreate(t, playerC, netID, playerSvc, "player-svc", "tcp", 2004, 3004)

	// 房主/管理员不能修改他人隧道参数或启停他人 enabled。
	callErr(t, fx.host, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: playerSvc, Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: 3999}, protocol.CodeForbidden)
	callErr(t, fx.host, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: playerSvc, Enabled: false}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: playerSvc, Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: 3999}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: playerSvc, Enabled: false}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: hostSvc, Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: 3999}, protocol.CodeForbidden)
	callErr(t, admin2C, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: adminSvc, Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: 3999}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: hostSvc, Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: 3999}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: adminSvc, Enabled: false}, protocol.CodeForbidden)
	// 所有者本人可编辑自己的（管理员 A 编辑自己的隧道正常）。
	env.clock.Advance(time.Second)
	aUpd := callOK[protocol.NetworkData](t, adminC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: adminSvc, Name: "admin-svc-renamed", Protocol: "tcp", LocalPort: 2012, ExternalPort: 3012})
	if tun := mustTunnel(t, aUpd.Network, adminSvc); tun.Name != "admin-svc-renamed" || tun.LocalPort != 2012 || tun.ExternalPort != 3012 {
		t.Fatalf("admin own tunnel update failed: %+v", tun)
	}

	// 删除权限：管理员只能删自己的 + 玩家/访客拥有的。
	callErr(t, adminC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: hostSvc}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: admin2Svc}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: admin2Svc}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: adminSvc}, protocol.CodeForbidden)
	callErr(t, fx.host, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: newServiceID(t)}, protocol.CodeTunnelNotFound)
	callErr(t, playerC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: protocol.ServiceID{}}, protocol.CodeBadRequest)
	// 管理员 A 删除玩家隧道 → 允许。
	stAfter := tunnelDelete(t, adminC, netID, playerSvc)
	if findTunnel(stAfter, playerSvc) != nil {
		t.Fatal("admin delete player tunnel failed")
	}
	// 房主删除管理员2的隧道 → 允许（房主可删任意）。
	stAfter = tunnelDelete(t, fx.host, netID, admin2Svc)
	if findTunnel(stAfter, admin2Svc) != nil {
		t.Fatal("host delete admin tunnel failed")
	}
	// 玩家自建隧道后可自删任意状态（含被锁/配额禁用）；此处验证配额禁用仅可删。
	p2C, _, p2ID := fx.addMember(t, "matrix-player2", "P2PC", "玩家2", protocol.RolePlayer)
	s1, s2, s3 := newServiceID(t), newServiceID(t), newServiceID(t)
	tunnelCreate(t, admin2C, netID, newServiceID(t), "a2-extra", "udp", 2100, 3100) // 管理员不受配额限制
	_ = p2ID
	tunnelCreate(t, p2C, netID, s1, "p2-1", "tcp", 2201, 3201)
	tunnelCreate(t, p2C, netID, s2, "p2-2", "tcp", 2202, 3202)
	callErr(t, p2C, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: s3, Name: "p2-3", Protocol: "tcp", LocalPort: 2203, ExternalPort: 3203}, protocol.CodeQuotaExceeded)
	// 管理员不能删除管理员自己的？管理员 A 可删自己的；此处验证管理员不能删管理员2的仍成立（重复确认）。
	callErr(t, adminC, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: admin2Svc}, protocol.CodeTunnelNotFound) // 已被房主删除
	// 玩家降访客后保留隧道：管理员可删除访客保留隧道（按当前角色=guest）。
	setRole(t, fx.host, netID, p2ID, protocol.RoleGuest)
	// 房主删除管理员 A 的隧道（房主任意）。
	stAfter = tunnelDelete(t, fx.host, netID, adminSvc)
	if findTunnel(stAfter, adminSvc) != nil {
		t.Fatal("host delete admin own tunnel failed")
	}
	// 管理员 A 删除访客保留隧道 → 允许。
	stAfter = tunnelDelete(t, adminC, netID, s1)
	if findTunnel(stAfter, s1) != nil {
		t.Fatal("admin delete guest-retained tunnel failed")
	}
	// 访客删除自有保留隧道 → 允许；访客不能删他人。
	callErr(t, p2C, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: netID, ServiceID: hostSvc}, protocol.CodeForbidden)
	tunnelDelete(t, p2C, netID, s2)
}

func TestRoleChangeTunnelFlagRecomputeAndQuota(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "quota-net")
	netID := fx.networkID
	adminC, _, adminID := fx.addMember(t, "quota-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	playerC, _, _ := fx.addMember(t, "quota-player", "PlayerPC", "玩家", protocol.RolePlayer)

	// 管理员不受 2 条玩家配额限制：依次创建 3 条隧道（created_at 递增）。
	env.clock.Advance(time.Second)
	a1, a2, a3 := newServiceID(t), newServiceID(t), newServiceID(t)
	st := tunnelCreate(t, adminC, netID, a1, "a-old", "tcp", 4001, 5001)
	env.clock.Advance(time.Second)
	tunnelCreate(t, adminC, netID, a2, "a-mid", "tcp", 4002, 5002)
	env.clock.Advance(time.Second)
	st = tunnelCreate(t, adminC, netID, a3, "a-new", "tcp", 4003, 5003)
	createdA1, createdA2, createdA3 := mustTunnel(t, st, a1).CreatedAt, mustTunnel(t, st, a2).CreatedAt, mustTunnel(t, st, a3).CreatedAt
	if !(createdA1 < createdA2 && createdA2 < createdA3) {
		t.Fatalf("test setup requires distinct increasing created_at: %d %d %d", createdA1, createdA2, createdA3)
	}
	// 玩家创建 2 条成功，第 3 条 QUOTA_EXCEEDED（含禁用/锁定仍占配额）。
	env.clock.Advance(time.Second)
	p1, p2, p3 := newServiceID(t), newServiceID(t), newServiceID(t)
	playerSt := tunnelCreate(t, playerC, netID, p1, "p-one", "tcp", 4101, 5101)
	env.clock.Advance(time.Second)
	playerSt = tunnelCreate(t, playerC, netID, p2, "p-two", "udp", 4102, 5102)
	callErr(t, playerC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: p3, Name: "p-three", Protocol: "tcp", LocalPort: 4103, ExternalPort: 5103}, protocol.CodeQuotaExceeded)
	// 玩家把自己的一条停用后仍不能新建（已停用仍占配额）。
	playerSt = tunnelSetEnabled(t, playerC, netID, p1, false)
	callErr(t, playerC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: p3, Name: "p-three", Protocol: "tcp", LocalPort: 4103, ExternalPort: 5103}, protocol.CodeQuotaExceeded)
	playerSt = tunnelSetEnabled(t, playerC, netID, p1, true)
	if tun := mustTunnel(t, playerSt, p1); !tun.Online {
		t.Fatalf("player tunnel p1 should be online after re-enable: %+v", tun)
	}

	// 管理员 A 降为玩家：立即重算其全部自有隧道，按 (created_at DESC, service_id DESC) 最新 2 条免配额。
	env.clock.Advance(10 * time.Second)
	demoteAt := env.clock.Now().Unix()
	revBefore := playerSt.Revision
	downSt := setRole(t, fx.host, netID, adminID, protocol.RolePlayer)
	if downSt.Revision != revBefore+1 {
		t.Fatalf("role change revision = %d, want %d", downSt.Revision, revBefore+1)
	}
	tA1, tA2, tA3 := mustTunnel(t, downSt, a1), mustTunnel(t, downSt, a2), mustTunnel(t, downSt, a3)
	if !tA1.QuotaDisabled || tA2.QuotaDisabled || tA3.QuotaDisabled {
		t.Fatalf("quota flags after admin→player wrong (want only oldest disabled): %+v %+v %+v", *tA1, *tA2, *tA3)
	}
	if !tA1.Enabled || !tA2.Enabled || !tA3.Enabled {
		t.Fatalf("admin→player must not change enabled: %+v %+v %+v", *tA1, *tA2, *tA3)
	}
	if tA1.Online || !tA2.Online || !tA3.Online {
		t.Fatalf("online after admin→player wrong: a1=%v a2=%v a3=%v", tA1.Online, tA2.Online, tA3.Online)
	}
	if tA1.UpdatedAt != demoteAt || tA2.UpdatedAt != createdA2 || tA3.UpdatedAt != createdA3 {
		t.Fatalf("updated_at after quota recompute wrong: a1=%d(want %d) a2=%d a3=%d", tA1.UpdatedAt, demoteAt, tA2.UpdatedAt, tA3.UpdatedAt)
	}
	if tA1.GuestRetained || tA2.GuestRetained || tA3.GuestRetained {
		t.Fatalf("player tunnels must not be guest_retained")
	}
	// 新角色立即生效：A（现玩家）已有 3 条声明 → 新建被 QUOTA_EXCEEDED；启用配额禁用隧道被拒。
	callErr(t, adminC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "a4", Protocol: "tcp", LocalPort: 4004, ExternalPort: 5004}, protocol.CodeQuotaExceeded)
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: a1, Enabled: true}, protocol.CodeQuotaExceeded)
	// 停用配额禁用隧道允许（即使已经 enabled=true，显式停用可写为 false）。
	env.clock.Advance(time.Second)
	disabled := tunnelSetEnabled(t, adminC, netID, a1, false)
	if tun := mustTunnel(t, disabled, a1); tun.Enabled || !tun.QuotaDisabled || tun.Online || tun.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("disable quota-disabled tunnel unexpected: %+v", tun)
	}
	// 已停用且配额禁用：再次启用 → QUOTA_EXCEEDED（配额优先于 enabled=false）。
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: a1, Enabled: true}, protocol.CodeQuotaExceeded)
	// 同值停用 → no-op（不递增 revision）。
	revNo := callOK[protocol.NetworkData](t, adminC, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network.Revision
	noopSt := tunnelSetEnabled(t, adminC, netID, a1, false)
	if noopSt.Revision != revNo {
		t.Fatalf("no-op disable incremented revision")
	}

	// 删除被禁用的旧项直到总声明 ≤2：剩余 2 条全部恢复免配额；a1 若 enabled=false 仍离线，启用后恢复在线。
	env.clock.Advance(time.Second)
	delAt := env.clock.Now().Unix()
	afterDel := tunnelDelete(t, adminC, netID, a2)
	tA1, tA3 = mustTunnel(t, afterDel, a1), mustTunnel(t, afterDel, a3)
	if tA1.QuotaDisabled || tA3.QuotaDisabled {
		t.Fatalf("quota flags should clear when remaining declarations <= 2: a1=%+v a3=%+v", tA1, tA3)
	}
	if tA1.UpdatedAt != delAt || tA3.UpdatedAt != createdA3 {
		t.Fatalf("updated_at on quota recovery wrong: a1=%d(want %d) a3=%d", tA1.UpdatedAt, delAt, tA3.UpdatedAt)
	}
	if tA1.Online || tA1.Enabled || !tA3.Online {
		t.Fatalf("quota recovery online state wrong: a1=%+v a3=%+v", tA1, tA3)
	}
	// 现在可重新启用（无锁、免配额、非访客）→ 在线。
	env.clock.Advance(time.Second)
	reEnabled := tunnelSetEnabled(t, adminC, netID, a1, true)
	if tun := mustTunnel(t, reEnabled, a1); !tun.Online || !tun.Enabled || tun.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("re-enable after quota recovery unexpected: %+v", tun)
	}
	// 仍占 2 条配额：再创建 → QUOTA_EXCEEDED。
	callErr(t, adminC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "a4", Protocol: "tcp", LocalPort: 4004, ExternalPort: 5004}, protocol.CodeQuotaExceeded)

	// 降为访客：全部自有隧道 guest_retained=true、enabled=false（强制）、quota_disabled=false、online=false；
	// 之后 UPDATE/SET_ENABLED(任何值) → TUNNEL_RETAINED；角色为访客时 CREATE → FORBIDDEN。
	env.clock.Advance(10 * time.Second)
	guestAt := env.clock.Now().Unix()
	guestSt := setRole(t, fx.host, netID, adminID, protocol.RoleGuest)
	g1, g3 := mustTunnel(t, guestSt, a1), mustTunnel(t, guestSt, a3)
	for _, tun := range []*protocol.Tunnel{g1, g3} {
		if !tun.GuestRetained || tun.Enabled || tun.QuotaDisabled || tun.Online || tun.UpdatedAt != guestAt {
			t.Fatalf("guest-retained flags unexpected: %+v", *tun)
		}
	}
	callErr(t, adminC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: a1, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 6001}, protocol.CodeTunnelRetained)
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: a1, Enabled: true}, protocol.CodeTunnelRetained)
	callErr(t, adminC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: a1, Enabled: false}, protocol.CodeTunnelRetained)
	callErr(t, adminC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "g", Protocol: "tcp", LocalPort: 1, ExternalPort: 6001}, protocol.CodeForbidden)
	// 所有者访客仍可删除自己的保留隧道。
	afterOwnDel := tunnelDelete(t, adminC, netID, a3)
	if findTunnel(afterOwnDel, a3) != nil {
		t.Fatal("guest owner could not delete own retained tunnel")
	}

	// 访客 → 管理员：guest_retained 清除；enabled 保持访客阶段被强制的 false（不会自动启用）；
	// 所有者需自行 TUNNEL_SET_ENABLED(true) 才会在线。
	env.clock.Advance(time.Second)
	adminAgain := setRole(t, fx.host, netID, adminID, protocol.RoleAdmin)
	ga1 := mustTunnel(t, adminAgain, a1)
	if ga1.GuestRetained || ga1.QuotaDisabled || ga1.Enabled || ga1.Online || ga1.UpdatedAt != env.clock.Now().Unix() {
		t.Fatalf("guest→admin tunnel flags unexpected: %+v", *ga1)
	}
	env.clock.Advance(time.Second)
	enabledAgain := tunnelSetEnabled(t, adminC, netID, a1, true)
	if tun := mustTunnel(t, enabledAgain, a1); !tun.Enabled || !tun.Online {
		t.Fatalf("guest→admin after explicit enable should be online: %+v", tun)
	}
	// 管理员新建 2 条（不受配额限制）后降为玩家：最新 2 条在线、最旧 quota 禁用离线。
	env.clock.Advance(time.Second)
	b1, b2 := newServiceID(t), newServiceID(t)
	tunnelCreate(t, adminC, netID, b1, "b-one", "tcp", 4201, 5201)
	env.clock.Advance(time.Second)
	tunnelCreate(t, adminC, netID, b2, "b-two", "tcp", 4202, 5202)
	env.clock.Advance(time.Second)
	playerAgain := setRole(t, fx.host, netID, adminID, protocol.RolePlayer)
	pa1, pb1, pb2 := mustTunnel(t, playerAgain, a1), mustTunnel(t, playerAgain, b1), mustTunnel(t, playerAgain, b2)
	if !pa1.QuotaDisabled || pa1.Online {
		t.Fatalf("oldest tunnel should be quota-disabled offline after admin→player with 3 enabled: %+v", *pa1)
	}
	if pb1.QuotaDisabled || pb2.QuotaDisabled || !pb1.Online || !pb2.Online {
		t.Fatalf("newest 2 tunnels should stay online after admin→player: %+v %+v", *pb1, *pb2)
	}

	// 同 created_at 的平局：按 service_id 文本降序取最新；service_id 文本升序较旧者被配额禁用。
	env.clock.Advance(5 * time.Second)
	tieAt := env.clock.Now().Unix()
	tieAdmin, _, tieAdminID := fx.addMember(t, "quota-tie-admin", "TieAdminPC", "平局管理员", protocol.RoleAdmin)
	idLow := protocol.ServiceID{0, 0, 0, 0, 0, 0, 0, 1}
	idMid := protocol.ServiceID{0, 0, 0, 0, 0, 0, 0, 2}
	idHigh := protocol.ServiceID{0, 0, 0, 0, 0, 0, 0, 3}
	tunnelCreate(t, tieAdmin, netID, idLow, "tie-low", "tcp", 4301, 5301)
	tunnelCreate(t, tieAdmin, netID, idMid, "tie-mid", "tcp", 4302, 5302)
	tunnelCreate(t, tieAdmin, netID, idHigh, "tie-high", "tcp", 4303, 5303)
	tieSt := setRole(t, fx.host, netID, tieAdminID, protocol.RolePlayer)
	tl, tm, th := mustTunnel(t, tieSt, idLow), mustTunnel(t, tieSt, idMid), mustTunnel(t, tieSt, idHigh)
	if tl.CreatedAt != tieAt || tm.CreatedAt != tieAt || th.CreatedAt != tieAt {
		t.Fatalf("tie setup created_at mismatch: %d %d %d (want %d)", tl.CreatedAt, tm.CreatedAt, th.CreatedAt, tieAt)
	}
	if !tl.QuotaDisabled || tm.QuotaDisabled || th.QuotaDisabled {
		t.Fatalf("tie-break by service_id DESC wrong: low=%v mid=%v high=%v", tl.QuotaDisabled, tm.QuotaDisabled, th.QuotaDisabled)
	}
	// 平局时删除最新的一条后，剩余 2 条全部恢复免配额。
	recSt := tunnelDelete(t, tieAdmin, netID, idHigh)
	if tl := mustTunnel(t, recSt, idLow); tl.QuotaDisabled || !tl.Online {
		t.Fatalf("quota recovery after deleting newest tie tunnel unexpected: %+v", *tl)
	}
}

func TestTunnelCrudValidationAndLimits(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.Limits.MaxTunnelsPerNetwork = 3
	})
	fx := setupNetwork(t, env, "tunnel-crud")
	netID := fx.networkID
	playerC, _, playerID := fx.addMember(t, "crud-player", "PlayerPC", "玩家", protocol.RolePlayer)

	// 参数校验失败 → BAD_REQUEST。
	badReqs := []protocol.TunnelCreateRequest{
		{NetworkID: netID, Name: "n", Protocol: "tcp", LocalPort: 1, ExternalPort: 1},                                 // 零 service_id
		{NetworkID: netID, ServiceID: newServiceID(t), Name: " ", Protocol: "tcp", LocalPort: 1, ExternalPort: 1},     // 非法名称
		{NetworkID: netID, ServiceID: newServiceID(t), Name: "n", Protocol: "TCP", LocalPort: 1, ExternalPort: 1},     // 协议大写
		{NetworkID: netID, ServiceID: newServiceID(t), Name: "n", Protocol: "sctp", LocalPort: 1, ExternalPort: 1},    // 非法协议
		{NetworkID: netID, ServiceID: newServiceID(t), Name: "n", Protocol: "tcp", LocalPort: 0, ExternalPort: 1},     // 端口 0
		{NetworkID: netID, ServiceID: newServiceID(t), Name: "n", Protocol: "tcp", LocalPort: 1, ExternalPort: 70000}, // 端口超界
	}
	for i := range badReqs {
		r := badReqs[i]
		callErr(t, fx.host, protocol.TypeTunnelCreate, &r, protocol.CodeBadRequest)
	}

	// 房主创建 TCP/UDP 同 external_port 允许；同协议同端口冲突；同 service_id 冲突。
	hTCP, hUDP := newServiceID(t), newServiceID(t)
	tunnelCreate(t, fx.host, netID, hTCP, "host-tcp", "tcp", 25565, 30000)
	tunnelCreate(t, fx.host, netID, hUDP, "host-udp", "udp", 25565, 30000)
	callErr(t, fx.host, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: hTCP, Name: "dup-id", Protocol: "udp", LocalPort: 1, ExternalPort: 40000}, protocol.CodeTunnelExists)
	callErr(t, playerC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "dup-port", Protocol: "tcp", LocalPort: 1, ExternalPort: 30000}, protocol.CodePortConflict)
	hExtra := newServiceID(t)
	tunnelCreate(t, fx.host, netID, hExtra, "host-extra", "udp", 25570, 30003)
	// 达到网络隧道总数上限（3）：新 service_id → TUNNEL_LIMIT；已存在 service_id → TUNNEL_EXISTS（顺序：exists → limit）。
	pSvc := newServiceID(t)
	callErr(t, fx.host, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "over", Protocol: "tcp", LocalPort: 1, ExternalPort: 40001}, protocol.CodeTunnelLimit)
	callErr(t, playerC, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "over", Protocol: "tcp", LocalPort: 1, ExternalPort: 40001}, protocol.CodeTunnelLimit)
	// 删除一条后玩家可创建（总共 3 条）。
	env.clock.Advance(time.Second)
	tunnelDelete(t, fx.host, netID, hUDP)
	created := tunnelCreate(t, playerC, netID, pSvc, "player-svc", "tcp", 25566, 30001)
	pt := mustTunnel(t, created, pSvc)
	if pt.OwnerType != protocol.OwnerTypeMember || pt.OwnerID != playerID || !pt.Enabled || !pt.Online || pt.Lock != nil || pt.QuotaDisabled || pt.GuestRetained {
		t.Fatalf("created player tunnel unexpected: %+v", *pt)
	}
	if pt.CreatedAt != env.clock.Now().Unix() || pt.UpdatedAt != pt.CreatedAt {
		t.Fatalf("created tunnel timestamps unexpected: %+v", *pt)
	}
	// 房主隧道 owner_type host / owner_id 全零。
	if ht := mustTunnel(t, created, hTCP); ht.OwnerType != protocol.OwnerTypeHost || !ht.OwnerID.IsZero() || !ht.Online {
		t.Fatalf("host tunnel ownership unexpected: %+v", *ht)
	}

	// TUNNEL_UPDATE：
	// 零 service_id → BAD_REQUEST；不存在 → TUNNEL_NOT_FOUND；非所有者 → FORBIDDEN。
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 1}, protocol.CodeBadRequest)
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 1}, protocol.CodeTunnelNotFound)
	// 非所有者优先于参数校验：房主改玩家隧道且参数非法仍 FORBIDDEN。
	callErr(t, fx.host, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "", Protocol: "bad", LocalPort: 0, ExternalPort: 0}, protocol.CodeForbidden)
	// 参数非法 → BAD_REQUEST；端口冲突（排除自身）→ PORT_CONFLICT。
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "x", Protocol: "udp", LocalPort: 1, ExternalPort: 0}, protocol.CodeBadRequest)
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 30000}, protocol.CodePortConflict)
	// 相同参数 → 幂等 no-op（revision/updated_at 不变）。
	revBefore := created.Revision
	same := callOK[protocol.NetworkData](t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "player-svc", Protocol: "tcp", LocalPort: 25566, ExternalPort: 30001})
	if same.Network.Revision != revBefore || mustTunnel(t, same.Network, pSvc).UpdatedAt != pt.UpdatedAt {
		t.Fatalf("no-op tunnel update changed revision/updated_at")
	}
	// 实际修改参数：更新 name/protocol/local/external、updated_at，revision++；enabled/所有权不变。
	env.clock.Advance(2 * time.Second)
	upd := callOK[protocol.NetworkData](t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "player-udp", Protocol: "udp", LocalPort: 25567, ExternalPort: 30002})
	ut := mustTunnel(t, upd.Network, pSvc)
	if ut.Name != "player-udp" || ut.Protocol != "udp" || ut.LocalPort != 25567 || ut.ExternalPort != 30002 || ut.UpdatedAt != env.clock.Now().Unix() || upd.Network.Revision != revBefore+1 {
		t.Fatalf("tunnel update unexpected: %+v rev=%d(want %d)", *ut, upd.Network.Revision, revBefore+1)
	}
	if !ut.Enabled || ut.OwnerType != protocol.OwnerTypeMember || ut.OwnerID != pt.OwnerID {
		t.Fatalf("tunnel update changed ownership/enabled: %+v", *ut)
	}

	// TUNNEL_SET_ENABLED：
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, Enabled: true}, protocol.CodeBadRequest)
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: newServiceID(t), Enabled: true}, protocol.CodeTunnelNotFound)
	callErr(t, fx.host, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: pSvc, Enabled: false}, protocol.CodeForbidden)
	// 同值 no-op。
	sameEn := callOK[protocol.NetworkData](t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: pSvc, Enabled: true})
	if sameEn.Network.Revision != upd.Network.Revision {
		t.Fatalf("no-op enable incremented revision")
	}
	env.clock.Advance(time.Second)
	dis := tunnelSetEnabled(t, playerC, netID, pSvc, false)
	dt := mustTunnel(t, dis, pSvc)
	if dt.Enabled || dt.Online || dt.UpdatedAt != env.clock.Now().Unix() || dis.Revision != upd.Network.Revision+1 {
		t.Fatalf("tunnel disable unexpected: %+v rev=%d", *dt, dis.Revision)
	}
	// 所有者停用后仍可修改参数（保持离线）。
	env.clock.Advance(time.Second)
	upd2 := callOK[protocol.NetworkData](t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "player-udp-2", Protocol: "udp", LocalPort: 25568, ExternalPort: 30002})
	if tun := mustTunnel(t, upd2.Network, pSvc); tun.Name != "player-udp-2" || tun.Enabled || tun.Online {
		t.Fatalf("update disabled tunnel unexpected: %+v", *tun)
	}
	// 再启用 → 在线。
	re := tunnelSetEnabled(t, playerC, netID, pSvc, true)
	if tun := mustTunnel(t, re, pSvc); !tun.Enabled || !tun.Online {
		t.Fatalf("re-enable tunnel unexpected: %+v", *tun)
	}
	// 所有者被降访客后（保留隧道）不能 UPDATE/启停。
	snap := setRole(t, fx.host, netID, playerID, protocol.RoleGuest)
	if m := findMember(snap, playerID); m == nil || m.Role != protocol.RoleGuest {
		t.Fatalf("player should be guest now: %+v", m)
	}
	callErr(t, playerC, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: netID, ServiceID: pSvc, Enabled: true}, protocol.CodeTunnelRetained)
	callErr(t, playerC, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: netID, ServiceID: pSvc, Name: "x", Protocol: "udp", LocalPort: 1, ExternalPort: 30002}, protocol.CodeTunnelRetained)

	// 删除隧道释放 (protocol, external_port)：房主删除 hTCP 后同端口可被重新声明（此时仍为 3 条上限内，3→2→3）。
	tunnelDelete(t, fx.host, netID, hTCP)
	reuseSvc := newServiceID(t)
	reuseSt := tunnelCreate(t, fx.host, netID, reuseSvc, "reuse-port", "tcp", 25569, 30000)
	if tun := mustTunnel(t, reuseSt, reuseSvc); tun.ExternalPort != 30000 || !tun.Online {
		t.Fatalf("reuse freed external port unexpected: %+v", *tun)
	}
	callErr(t, fx.host, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: newServiceID(t), Name: "over-again", Protocol: "tcp", LocalPort: 1, ExternalPort: 30099}, protocol.CodeTunnelLimit)
	// 访客保留隧道仍占网络总数：删除它后可再创建。
	tunnelDelete(t, playerC, netID, pSvc)
}

// TestRoleChangeDemotionEventReachesOwnerAndObservers 验证管理员→玩家降级后的配额快照事件
// 稳定广播到目标会话、其他在线成员与房主（客户端据此更新缓存；可重复运行排查时序抖动）。
func TestRoleChangeDemotionEventReachesOwnerAndObservers(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "demote-event")
	netID := fx.networkID
	adminC, _, adminID := fx.addMember(t, "demote-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	guestC, _, _ := fx.addMember(t, "demote-guest", "GuestPC", "访客", protocol.RoleGuest)
	q1, q2, q3 := newServiceID(t), newServiceID(t), newServiceID(t)
	env.clock.Advance(time.Second)
	tunnelCreate(t, adminC, netID, q1, "q-old", "tcp", 27001, 32001)
	env.clock.Advance(time.Second)
	tunnelCreate(t, adminC, netID, q2, "q-mid", "tcp", 27002, 32002)
	env.clock.Advance(time.Second)
	tunnelCreate(t, adminC, netID, q3, "q-new", "tcp", 27003, 32003)

	st := setRole(t, fx.host, netID, adminID, protocol.RolePlayer)
	if tun := mustTunnel(t, st, q1); !tun.QuotaDisabled || tun.Online || !tun.Enabled {
		t.Fatalf("response snapshot after demotion unexpected: %+v", *tun)
	}
	for name, c := range map[string]*testClient{"target-admin": adminC, "observer-guest": guestC, "host": fx.host} {
		ev := c.waitNetworkEventAtLeast(st.Revision, 2*time.Second)
		if ev.Revision != st.Revision {
			t.Fatalf("%s: event revision = %d, want %d", name, ev.Revision, st.Revision)
		}
		got := mustTunnel(t, ev, q1)
		if !got.QuotaDisabled || got.Online || !got.Enabled {
			t.Fatalf("%s: event snapshot not demoted: %+v", name, *got)
		}
		if m := findMember(ev, adminID); m == nil || m.Role != protocol.RolePlayer {
			t.Fatalf("%s: event snapshot role not updated: %+v", name, m)
		}
		if q2t, q3t := mustTunnel(t, ev, q2), mustTunnel(t, ev, q3); !q2t.Online || !q3t.Online || q2t.QuotaDisabled || q3t.QuotaDisabled {
			t.Fatalf("%s: newest 2 tunnels should stay online: q2=%+v q3=%+v", name, *q2t, *q3t)
		}
	}
}
