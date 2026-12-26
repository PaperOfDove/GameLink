package tests

import (
	"reflect"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// newRawRoleFixture 建立原始协议网络并加入 管理员A/管理员B/玩家/访客 四类成员。
func newRawRoleFixture(t *testing.T) (f *rawFixture, admin, admin2, player, guest *rawMember) {
	t.Helper()
	env := newQAEnv(t, nil)
	f = newRawFixture(t, env, "QA 权限网络")
	admin = f.join(t, "admin-a", protocol.RoleAdmin)
	admin2 = f.join(t, "admin-b", protocol.RoleAdmin)
	player = f.join(t, "player-a", protocol.RolePlayer)
	guest = f.join(t, "guest-a", protocol.RoleGuest)
	return
}

// TestQA01_PermissionMatrixServerEnforced 用原始协议客户端绕过 client 包的本地预检，
// 验证服务端按“成员记录当前角色”强制权限矩阵、管理员边界与越权无副作用。
func TestQA01_PermissionMatrixServerEnforced(t *testing.T) {
	t.Run("guest_denied_everything_privileged", func(t *testing.T) {
		f, admin, _, player, guest := newRawRoleFixture(t)
		hostTun := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 11001, 42001)
		adminTun := qaNewServiceID(t)
		rawCreateTunnel(t, admin.c, f.nid, adminTun, "admin-tcp", "tcp", 11002, 42002)
		playerTun := qaNewServiceID(t)
		rawCreateTunnel(t, player.c, f.nid, playerTun, "player-tcp", "tcp", 11003, 42003)
		hostKey, hostRec := f.createInvite(t, 0)
		_ = hostKey
		before := rawGet(t, f.host, f.nid)

		key := qaNewInviteKey(t)
		cases := []struct {
			name string
			typ  protocol.MessageType
			req  any
			want string
		}{
			{"TUNNEL_CREATE", protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "g", Protocol: "tcp", LocalPort: 12001, ExternalPort: 42011}, protocol.CodeForbidden},
			{"INVITE_CREATE", protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: key.Hash(), TTLSeconds: 600}, protocol.CodeForbidden},
			{"MEMBER_SET_ROLE", protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin.mid, Role: protocol.RolePlayer}, protocol.CodeForbidden},
			{"MEMBER_SET_ROLE_self", protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: guest.mid, Role: protocol.RolePlayer}, protocol.CodeForbidden},
			{"MEMBER_KICK", protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: player.mid}, protocol.CodeForbidden},
			{"TUNNEL_LOCK", protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: playerTun}, protocol.CodeForbidden},
			{"TUNNEL_UNLOCK", protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: playerTun}, protocol.CodeForbidden},
			{"TUNNEL_UPDATE_other", protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: f.nid, ServiceID: hostTun, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 42999}, protocol.CodeForbidden},
			{"TUNNEL_SET_ENABLED_other", protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: hostTun, Enabled: false}, protocol.CodeForbidden},
			{"TUNNEL_DELETE_other", protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: hostTun}, protocol.CodeForbidden},
			{"INVITE_REVOKE_host", protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: hostRec.InviteID}, protocol.CodeForbidden},
			{"NETWORK_CREATE", protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: qaNewNetworkID(t), Name: "gnet", DeviceName: "g"}, protocol.CodeForbidden},
			{"NETWORK_OPEN", protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "g"}, protocol.CodeForbidden},
			{"NETWORK_DELETE", protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: f.nid}, protocol.CodeForbidden},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				callErrAPI(t, guest.c, tc.typ, tc.req, tc.want)
			})
		}
		// 其它拒绝均不得改变共享快照。
		after := rawGet(t, f.host, f.nid)
		if after.Revision != before.Revision || !reflect.DeepEqual(before, after) {
			t.Fatalf("denied guest requests mutated network state: revision %d -> %d", before.Revision, after.Revision)
		}
		// 访客邀请列表只可能含自己（当前无记录 → 空，不含他人）。
		list := callOK[protocol.InviteListData](t, guest.c, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: f.nid})
		if len(list.Invites) != 0 {
			t.Fatalf("guest invite list = %d records, want 0 (own only)", len(list.Invites))
		}
	})

	t.Run("player_denied_management_and_others_tunnels", func(t *testing.T) {
		f, admin, admin2, player, guest := newRawRoleFixture(t)
		hostTun := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 13001, 43001)
		adminTun := qaNewServiceID(t)
		rawCreateTunnel(t, admin.c, f.nid, adminTun, "admin-tcp", "tcp", 13002, 43002)
		adminKey, adminRec := f.createInviteBy(t, admin.c, 86400)
		_ = adminKey
		_, hostRec := f.createInvite(t, 0)
		before := rawGet(t, f.host, f.nid)

		cases := []struct {
			name string
			typ  protocol.MessageType
			req  any
			want string
		}{
			{"SET_ROLE_guest", protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: guest.mid, Role: protocol.RolePlayer}, protocol.CodeForbidden},
			{"KICK_guest", protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: guest.mid}, protocol.CodeForbidden},
			{"LOCK_admin", protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden},
			{"UNLOCK_admin", protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden},
			{"UPDATE_admin_tunnel", protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: f.nid, ServiceID: adminTun, Name: "x", Protocol: "tcp", LocalPort: 13002, ExternalPort: 43002}, protocol.CodeForbidden},
			{"ENABLE_admin_tunnel", protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: adminTun, Enabled: false}, protocol.CodeForbidden},
			{"DELETE_admin_tunnel", protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden},
			{"DELETE_host_tunnel", protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: hostTun}, protocol.CodeForbidden},
			{"REVOKE_host", protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: hostRec.InviteID}, protocol.CodeForbidden},
			{"REVOKE_admin", protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: adminRec.InviteID}, protocol.CodeForbidden},
			{"NETWORK_CREATE", protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: qaNewNetworkID(t), Name: "pnet", DeviceName: "p"}, protocol.CodeForbidden},
			{"NETWORK_OPEN", protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "p"}, protocol.CodeForbidden},
			{"NETWORK_DELETE", protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: f.nid}, protocol.CodeForbidden},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				callErrAPI(t, player.c, tc.typ, tc.req, tc.want)
			})
		}
		after := rawGet(t, f.host, f.nid)
		if after.Revision != before.Revision || !reflect.DeepEqual(before, after) {
			t.Fatalf("denied player requests mutated network state: revision %d -> %d", before.Revision, after.Revision)
		}
		// 玩家可更新自己的资料（允许项）。
		prof := callOK[protocol.NetworkData](t, player.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "player-nick"})
		if pm, ok := rawFindMember(prof.Network, player.mid); !ok || pm.Nickname != "player-nick" {
			t.Fatalf("player self profile update not reflected: %+v", pm)
		}
		_ = admin2
	})

	t.Run("admin_boundaries", func(t *testing.T) {
		f, admin, admin2, player, guest := newRawRoleFixture(t)
		adminTun := qaNewServiceID(t)
		rawCreateTunnel(t, admin.c, f.nid, adminTun, "admin-tcp", "tcp", 14001, 44001)
		admin2Tun := qaNewServiceID(t)
		rawCreateTunnel(t, admin2.c, f.nid, admin2Tun, "admin2-tcp", "tcp", 14002, 44002)
		hostTun := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 14003, 44003)
		playerTun := qaNewServiceID(t)
		rawCreateTunnel(t, player.c, f.nid, playerTun, "player-tcp", "tcp", 14004, 44004)

		// --- 管理员不能管理管理员/自己/房主，不能授予管理员 ---
		deniedRole := []struct {
			name string
			req  *protocol.MemberSetRoleRequest
		}{
			{"target_other_admin_to_player", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin2.mid, Role: protocol.RolePlayer}},
			{"target_other_admin_to_guest", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin2.mid, Role: protocol.RoleGuest}},
			{"self_demote", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin.mid, Role: protocol.RolePlayer}},
			{"promote_player_to_admin", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: protocol.RoleAdmin}},
			{"grant_admin_to_guest", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: guest.mid, Role: protocol.RoleAdmin}},
			{"set_player_to_host", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: protocol.RoleHost}},
			{"set_player_to_zero", &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: 0}},
		}
		for _, tc := range deniedRole {
			label := tc.name
			want := protocol.CodeForbidden
			if label == "set_player_to_host" || label == "set_player_to_zero" {
				want = protocol.CodeBadRequest
			}
			t.Run("role_"+label, func(t *testing.T) {
				callErrAPI(t, admin.c, protocol.TypeMemberSetRole, tc.req, want)
				st := rawGet(t, f.host, f.nid)
				if m, _ := rawFindMember(st, admin2.mid); m.Role != protocol.RoleAdmin {
					t.Fatalf("admin2 role changed to %v after denied request", m.Role)
				}
				if m, _ := rawFindMember(st, player.mid); m.Role != protocol.RolePlayer {
					t.Fatalf("player role changed to %v after denied request", m.Role)
				}
				if m, _ := rawFindMember(st, guest.mid); m.Role != protocol.RoleGuest {
					t.Fatalf("guest role changed to %v after denied request", m.Role)
				}
			})
		}
		// 管理员可管理玩家/访客（玩家→访客、访客→玩家）。
		st := callOK[protocol.NetworkData](t, admin.c, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: protocol.RoleGuest}).Network
		if m, _ := rawFindMember(st, player.mid); m.Role != protocol.RoleGuest {
			t.Fatalf("admin could not demote player to guest: %+v", m)
		}
		st = callOK[protocol.NetworkData](t, admin.c, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: protocol.RolePlayer}).Network
		if m, _ := rawFindMember(st, player.mid); m.Role != protocol.RolePlayer {
			t.Fatalf("admin could not promote guest back to player: %+v", m)
		}
		// 玩家降访客后，其隧道变访客保留；恢复玩家后仍 enabled=false（需所有者自行启用），这里重新启用供后续使用。
		st = rawSetEnabled(t, player.c, f.nid, playerTun, true)
		if pt := rawTunnelMust(t, st, playerTun); !pt.Online {
			t.Fatalf("player tunnel not online after re-enable: %+v", pt)
		}

		// --- 管理员不能踢管理员/房主；可踢玩家/访客 ---
		callErrAPI(t, admin.c, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: admin2.mid}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: admin.mid}, protocol.CodeForbidden)
		tempKey, _ := f.createInvite(t, 86400)
		temp := f.joinRaw(t, tempKey, "temp-kick", "TempPC", "")
		callOK[protocol.NetworkData](t, admin.c, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: temp.mid})

		// --- 管理员锁定：仅玩家隧道 → admin 级锁 ---
		callErrAPI(t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: admin2Tun}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: hostTun}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden)
		st = callOK[protocol.NetworkData](t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: playerTun}).Network
		pt := rawTunnelMust(t, st, playerTun)
		if pt.Lock == nil || pt.Lock.Level != protocol.LockLevelAdmin || pt.Lock.ActorRole != protocol.RoleAdmin || pt.Lock.ActorID != admin.mid || pt.Lock.LockedAt == 0 {
			t.Fatalf("admin lock record wrong: %+v", pt.Lock)
		}
		if pt.Online || !pt.Enabled {
			t.Fatalf("admin lock must take tunnel offline without changing enabled: online=%v enabled=%v", pt.Online, pt.Enabled)
		}
		// 锁期间：所有者不能启用（TUNNEL_LOCKED）、不能更新他人隧道；管理员不能直接启停/改参数他人隧道。
		callErrAPI(t, player.c, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: playerTun, Enabled: true}, protocol.CodeTunnelLocked)
		callErrAPI(t, admin.c, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: playerTun, Enabled: false}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: f.nid, ServiceID: playerTun, Name: "hijack", Protocol: "tcp", LocalPort: 14004, ExternalPort: 44004}, protocol.CodeForbidden)
		// 任意管理员可解 admin 级锁，不要求是施加者。
		st = callOK[protocol.NetworkData](t, admin2.c, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: playerTun}).Network
		if pt := rawTunnelMust(t, st, playerTun); pt.Lock != nil || !pt.Online {
			t.Fatalf("admin2 unlock admin-level lock failed: %+v", pt)
		}
		callErrAPI(t, admin.c, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: playerTun}, protocol.CodeTunnelNotLocked)

		// --- 管理员不能覆盖/升级房主锁 ---
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: adminTun}).Network
		at := rawTunnelMust(t, st, adminTun)
		if at.Lock == nil || at.Lock.Level != protocol.LockLevelHost || at.Lock.ActorRole != protocol.RoleHost || !at.Lock.ActorID.IsZero() || at.Lock.LockedAt == 0 {
			t.Fatalf("host lock record wrong: %+v", at.Lock)
		}
		if at.Online || !at.Enabled {
			t.Fatalf("host lock must take tunnel offline without changing enabled: %+v", at)
		}
		callErrAPI(t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: adminTun}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: adminTun, Enabled: true}, protocol.CodeTunnelLocked)
		// 被房主锁定的自有隧道：管理员仍可改参数/停用/删除（所有者权利），锁定保持。
		st = callOK[protocol.NetworkData](t, admin.c, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: f.nid, ServiceID: adminTun, Name: "admin-tcp-renamed", Protocol: "tcp", LocalPort: 14011, ExternalPort: 44001}).Network
		if at := rawTunnelMust(t, st, adminTun); at.Name != "admin-tcp-renamed" || at.LocalPort != 14011 || at.Lock == nil || at.Lock.Level != protocol.LockLevelHost || at.Online {
			t.Fatalf("owner update under host lock wrong: %+v", at)
		}
		st = rawSetEnabled(t, admin.c, f.nid, adminTun, false)
		if at := rawTunnelMust(t, st, adminTun); at.Enabled || at.Lock == nil {
			t.Fatalf("owner disable under host lock wrong: %+v", at)
		}
		// 房主可解任意级别；解锁不恢复 enabled（仍为 false），再启用后恢复在线。
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: adminTun}).Network
		if at := rawTunnelMust(t, st, adminTun); at.Lock != nil || at.Enabled || at.Online {
			t.Fatalf("host unlock should keep enabled=false offline: %+v", at)
		}
		st = rawSetEnabled(t, admin.c, f.nid, adminTun, true)
		if at := rawTunnelMust(t, st, adminTun); !at.Online || at.Lock != nil {
			t.Fatalf("re-enable after unlock failed: %+v", at)
		}

		// --- 管理员可删自己的 + 玩家/访客的，但不能删其他管理员/房主的 ---
		callErrAPI(t, admin.c, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: admin2Tun}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: hostTun}, protocol.CodeForbidden)
		st = callOK[protocol.NetworkData](t, admin.c, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: playerTun}).Network
		if _, ok := rawFindTunnel(st, playerTun); ok {
			t.Fatal("admin deleting player tunnel did not remove it")
		}
		st = callOK[protocol.NetworkData](t, admin.c, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: adminTun}).Network
		if _, ok := rawFindTunnel(st, adminTun); ok {
			t.Fatal("admin deleting own tunnel did not remove it")
		}
		if _, ok := rawFindTunnel(st, admin2Tun); !ok {
			t.Fatal("admin2 tunnel was unexpectedly removed")
		}

		// --- 邀请作用域：管理员看不到/撤不掉房主与其他管理员的记录 ---
		hostKey, hostRec := f.createInvite(t, 0)
		_ = hostKey
		adminKey, adminRec := f.createInviteBy(t, admin.c, 86400)
		_ = adminKey
		admin2Key, admin2Rec := f.createInviteBy(t, admin2.c, 86400)
		_ = admin2Key
		playerKey, playerRec := f.createInviteBy(t, player.c, protocol.InviteTTLPlayerSeconds)
		_ = playerKey
		callErrAPI(t, admin.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: hostRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, admin.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: admin2Rec.InviteID}, protocol.CodeForbidden)
		list := callOK[protocol.InviteListData](t, admin.c, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: f.nid})
		ids := map[protocol.InviteID]bool{}
		for _, rec := range list.Invites {
			ids[rec.InviteID] = true
			if rec.InviterType == "host" || (rec.InviterType == "member" && rec.InviterID == admin2.mid) {
				t.Fatalf("admin invite list leaked out-of-scope record: %+v", rec)
			}
		}
		if !ids[adminRec.InviteID] || !ids[playerRec.InviteID] {
			t.Fatalf("admin invite list missing own or player record: %v", ids)
		}
		// 管理员可撤销玩家记录（当前玩家）。
		revoked := callOK[protocol.InviteData](t, admin.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: playerRec.InviteID}).Invite
		if revoked.Status != protocol.InviteStatusRevoked || revoked.InvalidReason != protocol.InviteReasonRevoked {
			t.Fatalf("admin revoke player invite wrong: %+v", revoked)
		}
	})

	t.Run("host_authority_and_roles", func(t *testing.T) {
		f, admin, admin2, player, guest := newRawRoleFixture(t)
		adminTun := qaNewServiceID(t)
		rawCreateTunnel(t, admin.c, f.nid, adminTun, "admin-tcp", "tcp", 15001, 45001)
		admin2Tun := qaNewServiceID(t)
		rawCreateTunnel(t, admin2.c, f.nid, admin2Tun, "admin2-tcp", "tcp", 15002, 45002)
		playerTun := qaNewServiceID(t)
		rawCreateTunnel(t, player.c, f.nid, playerTun, "player-tcp", "tcp", 15003, 45003)

		// 房主不能把成员设为房主；非法角色/成员 ID 校验顺序。
		callErrAPI(t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: protocol.RoleHost}, protocol.CodeBadRequest)
		callErrAPI(t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: player.mid, Role: 9}, protocol.CodeBadRequest)
		callErrAPI(t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: protocol.MemberID{}, Role: protocol.RolePlayer}, protocol.CodeBadRequest)
		callErrAPI(t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: qaFakeMemberID(t), Role: protocol.RolePlayer}, protocol.CodeMemberNotFound)
		// 房主可任意调整成员角色（管理员↔玩家↔访客）。
		for _, role := range []protocol.Role{protocol.RolePlayer, protocol.RoleGuest, protocol.RoleAdmin} {
			st := callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin2.mid, Role: role}).Network
			m, ok := rawFindMember(st, admin2.mid)
			if !ok || m.Role != role {
				t.Fatalf("host set admin2 role %v failed: %+v", role, m)
			}
		}
		// 同角色 no-op：revision 不递增。
		before := rawGet(t, f.host, f.nid)
		after := callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin2.mid, Role: protocol.RoleAdmin}).Network
		if after.Revision != before.Revision {
			t.Fatalf("same-role no-op bumped revision %d -> %d", before.Revision, after.Revision)
		}

		// 房主不是成员、不出现在 members；成员角色永不为 1。
		for _, m := range before.Members {
			if m.Role == protocol.RoleHost || m.Role == 0 || !m.Role.Valid() {
				t.Fatalf("invalid member role in snapshot: %+v", m)
			}
			if m.MemberID.IsZero() {
				t.Fatalf("zero member id in snapshot: %+v", m)
			}
		}
		// 成员不可把自己设为房主。
		callErrAPI(t, admin.c, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: admin.mid, Role: protocol.RoleHost}, protocol.CodeBadRequest)

		// 房主可锁定管理员隧道（host 级）。
		st := callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: adminTun}).Network
		if at := rawTunnelMust(t, st, adminTun); at.Lock == nil || at.Lock.Level != protocol.LockLevelHost || at.Online {
			t.Fatalf("host lock of admin tunnel wrong: %+v", at)
		}
		// 房主不能锁定访客保留隧道（应删除）：先把 guest 变访客已有隧道再试。
		guestTun := qaNewServiceID(t)
		f.setRole(t, guest, protocol.RolePlayer)
		rawCreateTunnel(t, guest.c, f.nid, guestTun, "guest-tcp", "tcp", 15004, 45004)
		f.setRole(t, guest, protocol.RoleGuest)
		callErrAPI(t, f.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: guestTun}, protocol.CodeForbidden)
		// 房主不能启停/修改他人隧道。
		callErrAPI(t, f.host, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: admin2Tun, Enabled: false}, protocol.CodeForbidden)
		callErrAPI(t, f.host, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{NetworkID: f.nid, ServiceID: admin2Tun, Name: "x", Protocol: "tcp", LocalPort: 15002, ExternalPort: 45002}, protocol.CodeForbidden)
		callErrAPI(t, f.host, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: f.nid, ServiceID: guestTun, Enabled: true}, protocol.CodeForbidden)
		// 房主可删除任意隧道（含访客保留、管理员、玩家）。
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: guestTun}).Network
		if _, ok := rawFindTunnel(st, guestTun); ok {
			t.Fatal("host could not delete guest-retained tunnel")
		}
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: playerTun}).Network
		if _, ok := rawFindTunnel(st, playerTun); ok {
			t.Fatal("host could not delete player tunnel")
		}
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: f.nid, ServiceID: admin2Tun}).Network
		if _, ok := rawFindTunnel(st, admin2Tun); ok {
			t.Fatal("host could not delete admin2 tunnel")
		}
		// 房主可解 host 级锁。
		st = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: adminTun}).Network
		if at := rawTunnelMust(t, st, adminTun); at.Lock != nil || !at.Online {
			t.Fatalf("host unlock failed: %+v", at)
		}
		_ = player
	})

	t.Run("members_cannot_touch_other_networks", func(t *testing.T) {
		f, admin, _, _, _ := newRawRoleFixture(t)
		nid2 := qaNewNetworkID(t)
		host2 := f.env.dialRaw(t)
		host2.hostLogin(f.env)
		callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nid2, Name: "QA 第二网络", DeviceName: "RawHost2PC"})
		sid2 := qaNewServiceID(t)
		rawCreateTunnel(t, host2, nid2, sid2, "net2-tcp", "tcp", 16001, 46001)

		// 第一网络的成员对第二网络的任何带 network_id 请求 → FORBIDDEN（成员会话只能绑定本网络）。
		key := qaNewInviteKey(t)
		cases := []struct {
			name string
			typ  protocol.MessageType
			req  any
		}{
			{"NETWORK_GET", protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid2}},
			{"PROFILE_UPDATE", protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: nid2, Nickname: "x"}},
			{"INVITE_LIST", protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: nid2}},
			{"INVITE_CREATE", protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nid2, KeyHash: key.Hash(), TTLSeconds: 86400}},
			{"TUNNEL_CREATE", protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid2, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 16002, ExternalPort: 46002}},
			{"TUNNEL_SET_ENABLED", protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: nid2, ServiceID: sid2, Enabled: false}},
			{"TUNNEL_DELETE", protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: nid2, ServiceID: sid2}},
			{"MEMBER_KICK", protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: nid2, MemberID: qaFakeMemberID(t)}},
		}
		for _, tc := range cases {
			t.Run("cross_"+tc.name, func(t *testing.T) {
				callErrAPI(t, admin.c, tc.typ, tc.req, protocol.CodeForbidden)
			})
		}
		// 任意随机（不存在）network_id 对成员同样是 FORBIDDEN。
		callErrAPI(t, admin.c, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: qaNewNetworkID(t)}, protocol.CodeForbidden)
		// 第二网络保持完好。
		st2 := rawGet(t, host2, nid2)
		if len(st2.Tunnels) != 1 || len(st2.Members) != 0 {
			t.Fatalf("net2 state was modified by net1 member: %+v", st2)
		}
		// 第一网络房主未绑定第二网络 → NETWORK_NOT_FOUND。
		callErrAPI(t, f.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid2}, protocol.CodeNetworkNotFound)
		callErrAPI(t, f.host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: nid2}, protocol.CodeNetworkNotFound)
		// HELLO 之后、认证之前发送业务请求 → NOT_AUTHENTICATED（不执行动作、不关连接）。
		unauth := f.env.dialRaw(t)
		unauth.hello()
		callErrAPI(t, unauth, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: f.nid}, protocol.CodeNotAuthenticated)
		callErrAPI(t, unauth, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 2}, protocol.CodeNotAuthenticated)
		// PING 在认证前可用。
		_ = callOK[protocol.PingData](t, unauth, protocol.TypePing, &protocol.PingRequest{})
	})
}

func qaFakeMemberID(t *testing.T) protocol.MemberID {
	t.Helper()
	id, err := protocol.NewMemberID()
	if err != nil {
		t.Fatalf("NewMemberID: %v", err)
	}
	return id
}

// TestQA01_ClientSidePrecheckRejects 验证客户端核心（公开 API）对越权操作同样拒绝且不改状态。
func TestQA01_ClientSidePrecheckRejects(t *testing.T) {
	c := newQACluster(t, "QA 客户端权限")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。
	hostTun, err := c.host.mgr.CreateTunnel(qaOpCtx(t), c.nid, client.TunnelInput{Name: "host-echo", Protocol: "tcp", LocalPort: startQATCPEcho(t, "").port, ExternalPort: freeTCPPort(t)})
	if err != nil {
		t.Fatalf("host CreateTunnel: %v", err)
	}
	var hostSID string
	for _, tt := range hostTun.Snapshot.Tunnels {
		if tt.OwnerType == "host" {
			hostSID = tt.ServiceID.String()
		}
	}
	admin, _ := c.joinAs(t, "AdminPC", newQAFP("qa/dev", "admin"), protocol.RoleAdmin)
	admin2, _ := c.joinAs(t, "Admin2PC", newQAFP("qa/dev", "admin2"), protocol.RoleAdmin)
	player, _ := c.joinAs(t, "PlayerPC", newQAFP("qa/dev", "player"), protocol.RolePlayer)
	guest, _ := c.joinAs(t, "GuestPC", newQAFP("qa/dev", "guest"), protocol.RoleGuest)

	mkTun := func(m *client.Manager, name string) string {
		st, err := m.CreateTunnel(qaOpCtx(t), c.nid, client.TunnelInput{Name: name, Protocol: "tcp", LocalPort: startQATCPEcho(t, "").port, ExternalPort: freeTCPPort(t)})
		if err != nil {
			t.Fatalf("%s CreateTunnel: %v", name, err)
		}
		for _, tt := range st.Snapshot.Tunnels {
			if tt.Name == name {
				return tt.ServiceID.String()
			}
		}
		t.Fatalf("tunnel %s not in snapshot", name)
		return ""
	}
	adminSID := mkTun(admin.mgr, "admin-echo")
	admin2SID := mkTun(admin2.mgr, "admin2-echo")
	playerSID := mkTun(player.mgr, "player-echo")
	qaWaitTunnelOnline(t, c.host.mgr, c.nid, adminSID, 5*time.Second)
	qaWaitTunnelOnline(t, c.host.mgr, c.nid, admin2SID, 5*time.Second)
	qaWaitTunnelOnline(t, c.host.mgr, c.nid, playerSID, 5*time.Second)

	adminMID := qaStatus(t, admin.mgr, c.nid).MyMemberID
	admin2MID := qaStatus(t, admin2.mgr, c.nid).MyMemberID
	playerMID := qaStatus(t, player.mgr, c.nid).MyMemberID
	guestMID := qaStatus(t, guest.mgr, c.nid).MyMemberID

	// 跨客户端预检屏障：下面每一条 expectDenied 都是各 actor 用【自己的】公开快照做本地预检后的拒绝，且随后用
	// host 的快照/revision 断言“拒绝无副作用”。若某个 actor 的快照尚未应用其他客户端刚完成的成员加入/角色变更/
	// 新建隧道，本地会先返回 MEMBER_NOT_FOUND / TUNNEL_NOT_FOUND（甚至因旧角色/旧所有权漏过本地预检而发到服务端），
	// 既与期望的 FORBIDDEN 不符，也可能让 host 基线 revision 被并发广播抬升。这里等每个 actor 自己的快照都收敛到
	// 最终成员角色与 4 条已启用在线且无锁的隧道（按所有者 ID 核对）再开始断言；host 也在内以保证 base 是稳定基线。
	viewMembers := map[string]protocol.Role{
		adminMID: protocol.RoleAdmin, admin2MID: protocol.RoleAdmin, playerMID: protocol.RolePlayer, guestMID: protocol.RoleGuest,
	}
	onlineOwned := func(ownerType, ownerID string) func(protocol.Tunnel) bool {
		return func(tt protocol.Tunnel) bool {
			return tt.Enabled && tt.Online && tt.Lock == nil && tt.OwnerType == ownerType && (ownerID == "" || tt.OwnerID.String() == ownerID)
		}
	}
	viewTunnels := map[string]func(protocol.Tunnel) bool{
		hostSID:   onlineOwned(protocol.OwnerTypeHost, ""),
		adminSID:  onlineOwned(protocol.OwnerTypeMember, adminMID),
		admin2SID: onlineOwned(protocol.OwnerTypeMember, admin2MID),
		playerSID: onlineOwned(protocol.OwnerTypeMember, playerMID),
	}
	for _, who := range []struct {
		name string
		m    *client.Manager
	}{{"admin", admin.mgr}, {"admin2", admin2.mgr}, {"player", player.mgr}, {"guest", guest.mgr}, {"host", c.host.mgr}} {
		qaWaitSnapshotView(t, who.m, c.nid, 6*time.Second, who.name+" own snapshot converged to final member roles and 4 enabled/online/unlocked tunnels before permission assertions", viewMembers, viewTunnels)
	}

	// 能力快照（Permissions）按角色。
	perm := func(m *client.Manager) client.Permissions { return qaStatus(t, m, c.nid).Permissions }
	gh := perm(guest.mgr)
	if gh.Role != protocol.RoleGuest || gh.CanCreateInvite || gh.CanManageRoles || gh.CanKickMembers || gh.CanCreateTunnel || gh.CanLockTunnels || gh.CanUnlockTunnels || gh.CanDeleteNetwork || gh.CanShareInvite || len(gh.AllowedTTLSeconds) != 0 {
		t.Fatalf("guest permissions wrong: %+v", gh)
	}
	pl := perm(player.mgr)
	if pl.Role != protocol.RolePlayer || !pl.CanCreateInvite || !pl.CanCreateTunnel || pl.CanManageRoles || pl.CanKickMembers || pl.CanLockTunnels || pl.CanUnlockTunnels || len(pl.AllowedTTLSeconds) != 1 || pl.AllowedTTLSeconds[0] != 600 {
		t.Fatalf("player permissions wrong: %+v", pl)
	}
	ad := perm(admin.mgr)
	if ad.Role != protocol.RoleAdmin || !ad.CanCreateInvite || !ad.CanManageRoles || !ad.CanKickMembers || !ad.CanCreateTunnel || !ad.CanLockTunnels || !ad.CanUnlockTunnels || ad.CanDeleteNetwork || len(ad.AllowedTTLSeconds) != 4 {
		t.Fatalf("admin permissions wrong: %+v", ad)
	}
	ho := perm(c.host.mgr)
	if ho.Role != protocol.RoleHost || !ho.CanCreateInvite || !ho.CanManageRoles || !ho.CanKickMembers || !ho.CanCreateTunnel || !ho.CanLockTunnels || !ho.CanUnlockTunnels || !ho.CanDeleteNetwork || len(ho.AllowedTTLSeconds) != 4 {
		t.Fatalf("host permissions wrong: %+v", ho)
	}

	expectDenied := func(name string, err error, want string) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s unexpectedly succeeded (want %s)", name, want)
		}
		ce := qaClientErr(t, err)
		if ce.Code != want {
			t.Fatalf("%s error code = %s (%s), want %s", name, ce.Code, ce.Message, want)
		}
	}

	// 先停一下，记录快照/revision 作为无副作用基线。
	base := qaStatus(t, c.host.mgr, c.nid)
	roles := []struct {
		who *qaClient
		id  string
	}{
		{admin, qaStatus(t, admin.mgr, c.nid).MyMemberID},
		{admin2, qaStatus(t, admin2.mgr, c.nid).MyMemberID},
		{player, qaStatus(t, player.mgr, c.nid).MyMemberID},
		{guest, qaStatus(t, guest.mgr, c.nid).MyMemberID},
	}
	_ = roles

	// --- 访客 ---
	_, err = guest.mgr.CreateTunnel(qaOpCtx(t), c.nid, client.TunnelInput{Name: "g", Protocol: "tcp", LocalPort: 20001, ExternalPort: freeTCPPort(t)})
	expectDenied("guest CreateTunnel", err, protocol.CodeForbidden)
	_, err = guest.mgr.GenerateInvite(qaOpCtx(t), c.nid, 600)
	expectDenied("guest GenerateInvite", err, protocol.CodeForbidden)
	_, err = guest.mgr.SetMemberRole(qaOpCtx(t), c.nid, playerMID, protocol.RoleAdmin)
	expectDenied("guest SetMemberRole", err, protocol.CodeForbidden)
	_, err = guest.mgr.KickMember(qaOpCtx(t), c.nid, playerMID)
	expectDenied("guest KickMember", err, protocol.CodeForbidden)
	_, err = guest.mgr.LockTunnel(qaOpCtx(t), c.nid, playerSID)
	expectDenied("guest LockTunnel", err, protocol.CodeForbidden)
	_, err = guest.mgr.UnlockTunnel(qaOpCtx(t), c.nid, playerSID)
	expectDenied("guest UnlockTunnel", err, protocol.CodeForbidden)
	_, err = guest.mgr.UpdateTunnel(qaOpCtx(t), c.nid, hostSID, client.TunnelInput{Name: "hijack", Protocol: "tcp", LocalPort: 1, ExternalPort: 2})
	expectDenied("guest UpdateTunnel", err, protocol.CodeForbidden)
	_, err = guest.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, hostSID, false)
	expectDenied("guest SetTunnelEnabled", err, protocol.CodeForbidden)
	_, err = guest.mgr.DeleteTunnel(qaOpCtx(t), c.nid, hostSID)
	expectDenied("guest DeleteTunnel", err, protocol.CodeForbidden)
	err = guest.mgr.DeleteHostNetwork(qaOpCtx(t), c.nid)
	expectDenied("guest DeleteHostNetwork", err, client.ErrCodeNotHost)

	// --- 玩家 ---
	_, err = player.mgr.SetMemberRole(qaOpCtx(t), c.nid, guestMID, protocol.RolePlayer)
	expectDenied("player SetMemberRole", err, protocol.CodeForbidden)
	_, err = player.mgr.KickMember(qaOpCtx(t), c.nid, guestMID)
	expectDenied("player KickMember", err, protocol.CodeForbidden)
	_, err = player.mgr.LockTunnel(qaOpCtx(t), c.nid, adminSID)
	expectDenied("player LockTunnel", err, protocol.CodeForbidden)
	_, err = player.mgr.UnlockTunnel(qaOpCtx(t), c.nid, adminSID)
	expectDenied("player UnlockTunnel", err, protocol.CodeForbidden)
	_, err = player.mgr.UpdateTunnel(qaOpCtx(t), c.nid, hostSID, client.TunnelInput{Name: "hijack", Protocol: "tcp", LocalPort: 1, ExternalPort: 2})
	expectDenied("player UpdateTunnel other", err, protocol.CodeForbidden)
	_, err = player.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, false)
	expectDenied("player SetTunnelEnabled other", err, protocol.CodeForbidden)
	_, err = player.mgr.DeleteTunnel(qaOpCtx(t), c.nid, adminSID)
	expectDenied("player DeleteTunnel other", err, protocol.CodeForbidden)
	err = player.mgr.DeleteHostNetwork(qaOpCtx(t), c.nid)
	expectDenied("player DeleteHostNetwork", err, client.ErrCodeNotHost)
	// 玩家不能自选 TTL（仅 600），客户端预检拒绝。
	_, err = player.mgr.GenerateInvite(qaOpCtx(t), c.nid, 86400)
	expectDenied("player GenerateInvite ttl 86400", err, protocol.CodeInviteTTLInvalid)
	_, err = player.mgr.GenerateInvite(qaOpCtx(t), c.nid, 0)
	expectDenied("player GenerateInvite ttl 0", err, protocol.CodeInviteTTLInvalid)

	// --- 管理员 ---
	_, err = admin.mgr.SetMemberRole(qaOpCtx(t), c.nid, admin2MID, protocol.RolePlayer)
	expectDenied("admin SetMemberRole other admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.SetMemberRole(qaOpCtx(t), c.nid, adminMID, protocol.RolePlayer)
	expectDenied("admin SetMemberRole self", err, protocol.CodeForbidden)
	_, err = admin.mgr.SetMemberRole(qaOpCtx(t), c.nid, playerMID, protocol.RoleAdmin)
	expectDenied("admin promote player to admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.SetMemberRole(qaOpCtx(t), c.nid, guestMID, protocol.RoleAdmin)
	expectDenied("admin promote guest to admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.KickMember(qaOpCtx(t), c.nid, admin2MID)
	expectDenied("admin KickMember other admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.KickMember(qaOpCtx(t), c.nid, adminMID)
	expectDenied("admin KickMember self", err, protocol.CodeForbidden)
	_, err = admin.mgr.LockTunnel(qaOpCtx(t), c.nid, admin2SID)
	expectDenied("admin LockTunnel other admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.LockTunnel(qaOpCtx(t), c.nid, hostSID)
	expectDenied("admin LockTunnel host", err, protocol.CodeForbidden)
	_, err = admin.mgr.UpdateTunnel(qaOpCtx(t), c.nid, playerSID, client.TunnelInput{Name: "hijack", Protocol: "tcp", LocalPort: 1, ExternalPort: 2})
	expectDenied("admin UpdateTunnel player", err, protocol.CodeForbidden)
	_, err = admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, playerSID, false)
	expectDenied("admin SetTunnelEnabled player", err, protocol.CodeForbidden)
	_, err = admin.mgr.DeleteTunnel(qaOpCtx(t), c.nid, admin2SID)
	expectDenied("admin DeleteTunnel other admin", err, protocol.CodeForbidden)
	_, err = admin.mgr.DeleteTunnel(qaOpCtx(t), c.nid, hostSID)
	expectDenied("admin DeleteTunnel host", err, protocol.CodeForbidden)
	err = admin.mgr.DeleteHostNetwork(qaOpCtx(t), c.nid)
	expectDenied("admin DeleteHostNetwork", err, client.ErrCodeNotHost)

	// 客户端侧 NetworkStatus 细粒度判断与服务端规则一致（管理员视角）。
	ast := qaStatus(t, admin.mgr, c.nid)
	mAdmin2, _ := ast.FindMember(admin2MID)
	mPlayer, _ := ast.FindMember(playerMID)
	mGuest, _ := ast.FindMember(guestMID)
	if ast.CanManageMember(mAdmin2, protocol.RolePlayer) || ast.CanKickMember(mAdmin2) {
		t.Fatal("admin status helper claims it can manage/kick another admin")
	}
	if !ast.CanManageMember(mPlayer, protocol.RoleGuest) || !ast.CanKickMember(mPlayer) || !ast.CanManageMember(mGuest, protocol.RolePlayer) || !ast.CanKickMember(mGuest) {
		t.Fatal("admin status helper should be able to manage/kick player/guest")
	}
	if !ast.CanLockTunnel(mustTunnel(t, ast, playerSID)) || ast.CanLockTunnel(mustTunnel(t, ast, admin2SID)) || ast.CanLockTunnel(mustTunnel(t, ast, hostSID)) {
		t.Fatal("admin tunnel lock helper wrong")
	}

	// 拒绝不产生任何可见变化（快照与 revision 不变）。
	after := qaStatus(t, c.host.mgr, c.nid)
	if after.Revision != base.Revision {
		t.Fatalf("denied client operations changed revision %d -> %d", base.Revision, after.Revision)
	}
	if len(after.Snapshot.Members) != len(base.Snapshot.Members) || len(after.Snapshot.Tunnels) != len(base.Snapshot.Tunnels) {
		t.Fatal("denied client operations changed members/tunnels")
	}
	for _, tt := range after.Snapshot.Tunnels {
		old, _ := qaTunnel(base, tt.ServiceID.String())
		if !reflect.DeepEqual(old, tt) {
			t.Fatalf("denied client operations changed tunnel %s", tt.Name)
		}
	}
}

func mustTunnel(t *testing.T, st client.NetworkStatus, sid string) protocol.Tunnel {
	t.Helper()
	tt, ok := qaTunnel(st, sid)
	if !ok {
		t.Fatalf("tunnel %s not found in status", qaShort(sid))
	}
	return tt
}
