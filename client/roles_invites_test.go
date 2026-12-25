package client

import (
	"context"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestInviteAndRoleLifecycle 覆盖：每成员独立邀请码、加入恒为访客、房主/管理员/玩家/访客权限矩阵（客户端预检 +
// 服务端强制）、替换/撤销/失效（role_changed）/过期与清除明文、玩家固定 600 秒、管理员可见范围、踢出终态。
func TestInviteAndRoleLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := newCluster(t, "invites")

	// 房主先设置全局昵称；Alice（管理员候选）与 Bob（玩家候选）用 DeviceNameFunc 自动设备名。
	alice, ast := c.join(t, "AlicePC", newFP("test/alice-inv"))
	aliceID := ast.MyMemberID
	if ast.MyRole != protocol.RoleGuest {
		t.Fatalf("alice initial role = %v, want guest", ast.MyRole)
	}
	if ast.DeviceName != "AlicePC" || ast.Snapshot.Members[0].DeviceName != "AlicePC" {
		t.Fatalf("device name not reported/read-only: status=%q snapshot=%q", ast.DeviceName, ast.Snapshot.Members[0].DeviceName)
	}

	// 访客无邀请/建隧道/管理权限（客户端预检即拒绝，且不产生状态变化）。
	if _, err := alice.mgr.GenerateInvite(ctx, c.nid, TTLPlayerSeconds); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("guest GenerateInvite code = %s (%v), want FORBIDDEN", ErrorCode(err), err)
	}
	if _, err := alice.mgr.CreateTunnel(ctx, c.nid, TunnelInput{Name: "no", Protocol: "tcp", LocalPort: 1234, ExternalPort: 12345}); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("guest CreateTunnel code = %s, want FORBIDDEN", ErrorCode(err))
	}
	if _, ok := alice.mgr.CurrentInvite(c.nid); ok {
		t.Fatalf("guest must not have own invite")
	}
	if alice.mgr.Statuses()[0].Permissions.CanCreateInvite || alice.mgr.Statuses()[0].Permissions.CanCreateTunnel {
		t.Fatalf("guest permissions wrong")
	}

	// 房主替换自己的邀请码：旧码 INVITE_INVALID。
	inv1 := c.newInvite(t, TTL1DaySeconds)
	inv2 := c.newInvite(t, TTL7DaysSeconds)
	if inv1.Code == inv2.Code || inv1.InviteID == inv2.InviteID {
		t.Fatalf("replacing invite must rotate key and record")
	}
	bob := newTestClient(t, c.env, newFP("test/bob-inv"), "BobPC")
	if _, err := bob.mgr.ImportInvite(ctx, inv1.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("old invite code error = %s (%v), want INVITE_INVALID", ErrorCode(err), err)
	}
	if len(bob.mgr.Statuses()) != 0 {
		t.Fatalf("failed import must not create local profile")
	}
	// 过期/伪造校验和/旧 GLI1 的错误分类。
	if _, err := bob.mgr.ImportInvite(ctx, "GLI1-abcde", ImportOptions{}); ErrorCode(err) != ErrCodeInviteVersion {
		t.Fatalf("GLI1 error code = %s, want INVITE_VERSION_UNSUPPORTED", ErrorCode(err))
	}
	badCode := inv2.Code[:len(inv2.Code)-2] + "yy"
	if _, err := bob.mgr.ImportInvite(ctx, badCode, ImportOptions{}); ErrorCode(err) != ErrCodeInviteChecksum && ErrorCode(err) != ErrCodeInviteMalformed {
		t.Fatalf("corrupted code error = %s, want INVITE_CHECKSUM", ErrorCode(err))
	}

	// 房主视角：自己可见全部邀请记录（含 replaced 终态）；自己的码可重建。
	hst := c.host.mgr.Statuses()[0]
	if hst.MyRole != protocol.RoleHost || !hst.Permissions.CanCreateInvite || !hst.Permissions.CanDeleteNetwork {
		t.Fatalf("host permissions wrong: %+v", hst.Permissions)
	}
	if len(hst.Invites) != 3 {
		t.Fatalf("host should see 3 invite records (2 replaced + 1 active), got %d", len(hst.Invites))
	}
	statuses := map[string]int{}
	for _, r := range hst.Invites {
		statuses[r.Status]++
		if r.InviterType != protocol.OwnerTypeHost || r.InviterRole != protocol.RoleHost {
			t.Fatalf("host invite record inviter wrong: %+v", r)
		}
	}
	if statuses[protocol.InviteStatusReplaced] != 2 || statuses[protocol.InviteStatusActive] != 1 {
		t.Fatalf("invite statuses after replace: %v", statuses)
	}
	if cur, ok := c.host.mgr.CurrentInvite(c.nid); !ok || cur.Code != inv2.Code || cur.TTLSeconds != TTL7DaysSeconds {
		t.Fatalf("host CurrentInvite after replace wrong: ok=%v ttl=%d", ok, cur.TTLSeconds)
	}

	// Bob 用 inv2 加入（访客）。
	bst := bob.importInvite(inv2.Code)
	bobID := bst.MyMemberID
	if bst.MyRole != protocol.RoleGuest {
		t.Fatalf("bob initial role = %v, want guest", bst.MyRole)
	}
	waitStatus(t, c.host.mgr, c.nid, 3*time.Second, "host sees bob", func(s NetworkStatus) bool {
		m, ok := s.FindMember(bobID)
		return ok && m.Role == protocol.RoleGuest
	})

	// 房主提升 Alice 为管理员，Alice 实时获得权限。
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	ast, _ = alice.mgr.Status(c.nid)
	if ast.MyRole != protocol.RoleAdmin || !ast.Permissions.CanCreateInvite || !ast.Permissions.CanManageRoles || !ast.Permissions.CanLockTunnels || ast.Permissions.CanDeleteNetwork {
		t.Fatalf("admin permissions wrong: %+v", ast.Permissions)
	}
	if got := ast.Permissions.AllowedTTLSeconds; len(got) != 4 || got[0] != 0 || got[3] != TTL7DaysSeconds {
		t.Fatalf("admin TTL options: %v", got)
	}

	// 管理员创建自己的邀请码（7 日）；替换旧码。
	ainv1, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds)
	if err != nil {
		t.Fatalf("admin GenerateInvite: %v", err)
	}
	if ainv1.InviterType != protocol.OwnerTypeMember || ainv1.InviterRole != protocol.RoleAdmin || ainv1.TTLSeconds != TTL7DaysSeconds {
		t.Fatalf("admin invite result: %+v", ainv1)
	}
	ainv2, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("admin GenerateInvite #2: %v", err)
	}
	if ainv2.Code == ainv1.Code {
		t.Fatalf("admin refresh must rotate code")
	}
	// 旧管理员码失效。
	charlie := newTestClient(t, c.env, newFP("test/charlie-inv"), "CharliePC")
	if _, err := charlie.mgr.ImportInvite(ctx, ainv1.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("replaced admin invite error = %s, want INVITE_INVALID", ErrorCode(err))
	}
	// Charlie 用新管理员码加入（仍是访客！邀请者角色不传递）。
	cst := charlie.importInvite(ainv2.Code)
	charlieID := cst.MyMemberID
	if cst.MyRole != protocol.RoleGuest {
		t.Fatalf("invite by admin must still join as guest, got %v", cst.MyRole)
	}

	// 管理员可见范围：自己创建的（含历史）+ 当前玩家/访客成员的记录；不含房主记录、其他管理员记录。
	waitStatus(t, alice.mgr, c.nid, 3*time.Second, "admin sees own invite records", func(s NetworkStatus) bool {
		n := 0
		for _, r := range s.Invites {
			if r.InviterType == protocol.OwnerTypeHost {
				t.Fatalf("admin must not see host invite records: %+v", r)
			}
			n++
		}
		return n == 2
	})

	// 管理员只能管理玩家/访客：不能把 Bob(访客) 设为管理员；不能管理自己/房主；玩家 Bob 无管理权限。
	if _, err := alice.mgr.SetMemberRole(ctx, c.nid, bobID, protocol.RoleAdmin); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin granting admin to bob: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.SetMemberRole(ctx, c.nid, aliceID, protocol.RolePlayer); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin self-demote: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 先把 Charlie 升为管理员（只有房主能授予管理员），Alice 不能踢/降级 Charlie，也不能锁 Charlie 的隧道。
	// 传入 charlie 作为目标：c.setRole 会等待 Charlie 自己的状态已反映新角色，随后 Charlie 才能通过
	// CreateTunnel 的本机角色预检（此前 target=nil 时 Charlie 的缓存可能仍是访客 → 偶发 FORBIDDEN）。
	c.setRole(t, charlie, charlieID, protocol.RoleAdmin)
	// 跨客户端同步：Alice 自己的快照也必须先反映 Charlie 已升为管理员，随后对其降级/踢出的请求才会命中
	// “管理员不能管理/踢出管理员”的本机预检（FORBIDDEN），而不是快照尚无该成员时的 MEMBER_NOT_FOUND。
	waitForMemberInSnapshot(t, alice.mgr, c.nid, charlieID, 4*time.Second, "alice sees charlie as admin before admin-manages-admin checks", func(_ NetworkStatus, m protocol.Member) bool {
		return m.Role == protocol.RoleAdmin
	})
	if _, err := alice.mgr.SetMemberRole(ctx, c.nid, charlieID, protocol.RolePlayer); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin managing admin: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.KickMember(ctx, c.nid, charlieID); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin kicking admin: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// Charlie（管理员）创建一条隧道；Alice 不能锁定/删除/改它。
	ctun, err := charlie.mgr.CreateTunnel(ctx, c.nid, TunnelInput{Name: "AdminTun", Protocol: "tcp", LocalPort: 10001, ExternalPort: freePort(t, "tcp")})
	if err != nil {
		t.Fatalf("admin charlie CreateTunnel: %v", err)
	}
	_ = ctun
	ctid := charlie.mgr.Statuses()[0].Snapshot.Tunnels[0].ServiceID.String()
	// 跨客户端同步（LN-R021-01）：Alice 的 LockTunnel/DeleteTunnel/SetTunnelEnabled 均先按 Alice 自己的快照预检；
	// 等待 Alice 已看到 Charlie 创建的隧道且 Charlie 当前为管理员（管理员不能锁/删/启停其他管理员的隧道）。
	waitForTunnelInSnapshot(t, alice.mgr, c.nid, ctid, 4*time.Second, "alice snapshot has charlie's admin-owned tunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == charlieID && st.TunnelOwnerRole(tt) == protocol.RoleAdmin
	})
	if _, err := alice.mgr.LockTunnel(ctx, c.nid, ctid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin locking other admin tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.DeleteTunnel(ctx, c.nid, ctid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin deleting other admin tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.SetTunnelEnabled(ctx, c.nid, ctid, false); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin toggling other admin tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}

	// 管理员把 Bob(访客→玩家)；Bob 获得玩家能力，实时更新。
	waitForMemberInSnapshot(t, alice.mgr, c.nid, bobID, 4*time.Second, "alice sees bob as guest before promoting", func(_ NetworkStatus, m protocol.Member) bool {
		return m.Role == protocol.RoleGuest
	})
	if _, err := alice.mgr.SetMemberRole(ctx, c.nid, bobID, protocol.RolePlayer); err != nil {
		t.Fatalf("admin promoting guest to player: %v", err)
	}
	waitStatus(t, bob.mgr, c.nid, 3*time.Second, "bob promoted to player", func(s NetworkStatus) bool { return s.MyRole == protocol.RolePlayer })
	bo, _ := bob.mgr.Status(c.nid)
	if !bo.Permissions.CanCreateTunnel || bo.Permissions.CanManageRoles || bo.Permissions.CanLockTunnels {
		t.Fatalf("player permissions wrong: %+v", bo.Permissions)
	}
	if got := bo.Permissions.AllowedTTLSeconds; len(got) != 1 || got[0] != TTLPlayerSeconds {
		t.Fatalf("player TTL options: %v", got)
	}
	// 玩家邀请码固定 600 秒：自选其它 TTL 被客户端拒绝（不发请求）；RefreshInvite 固定 600。
	for _, badTTL := range []int64{0, 86400, 259200, 604800, 123} {
		if _, err := bob.mgr.GenerateInvite(ctx, c.nid, badTTL); ErrorCode(err) != protocol.CodeInviteTTLInvalid {
			t.Fatalf("player TTL %d: code=%s, want INVITE_TTL_INVALID", badTTL, ErrorCode(err))
		}
	}
	binv, err := bob.mgr.RefreshInvite(ctx, c.nid)
	if err != nil {
		t.Fatalf("player RefreshInvite: %v", err)
	}
	if binv.TTLSeconds != TTLPlayerSeconds || binv.ExpiresAt == 0 {
		t.Fatalf("player invite TTL must be 600: %+v", binv)
	}
	if binv.ExpiresAt-binv.CreatedAt < 590 || binv.ExpiresAt-binv.CreatedAt > 610 {
		t.Fatalf("player invite expiry not ~600s from created: created=%d expires=%d", binv.CreatedAt, binv.ExpiresAt)
	}
	// 玩家只能看到自己的记录；管理员能看到玩家记录但看不到密钥（记录结构不含密钥字段）。
	waitStatus(t, bob.mgr, c.nid, 3*time.Second, "player sees only own record", func(s NetworkStatus) bool {
		return len(s.Invites) == 1 && s.Invites[0].InviteID.String() == binv.InviteID && s.Invites[0].InviterID.String() == bobID
	})
	if bob.mgr.Statuses()[0].Invites[0].Status != protocol.InviteStatusActive {
		t.Fatalf("player own invite record should be active")
	}
	waitStatus(t, alice.mgr, c.nid, 3*time.Second, "admin sees player record", func(s NetworkStatus) bool {
		for _, r := range s.Invites {
			if r.InviteID.String() == binv.InviteID {
				return true
			}
		}
		return false
	})
	waitStatus(t, c.host.mgr, c.nid, 3*time.Second, "host sees player record", func(s NetworkStatus) bool {
		for _, r := range s.Invites {
			if r.InviteID.String() == binv.InviteID {
				return true
			}
		}
		return false
	})
	// 玩家无管理权限。
	// 跨客户端同步：先等 Bob 自己的快照看到 Charlie 仍为管理员，后续越权请求才命中本地预检（FORBIDDEN）
	// 而不是目标成员尚未出现在 Bob 快照中的 MEMBER_NOT_FOUND。
	waitForMemberInSnapshot(t, bob.mgr, c.nid, charlieID, 4*time.Second, "bob sees charlie as admin before player-manages-admin checks", func(_ NetworkStatus, m protocol.Member) bool {
		return m.Role == protocol.RoleAdmin
	})
	if _, err := bob.mgr.SetMemberRole(ctx, c.nid, charlieID, protocol.RoleGuest); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player SetMemberRole: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := bob.mgr.KickMember(ctx, c.nid, charlieID); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player KickMember: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 玩家不能撤销他人记录。
	if _, err := bob.mgr.RevokeInvite(ctx, c.nid, ainv2.InviteID); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player revoking admin record: code=%s, want FORBIDDEN", ErrorCode(err))
	}

	// 玩家 Bob 的邀请码可加入新成员（访客）。
	dave := newTestClient(t, c.env, newFP("test/dave-inv"), "DavePC")
	dst := dave.importInvite(binv.Code)
	if dst.MyRole != protocol.RoleGuest {
		t.Fatalf("player invite join role = %v, want guest", dst.MyRole)
	}

	// 玩家 Bob 撤销自己的邀请码：记录 revoked、本地明文清除、旧码不可再用。
	rec, err := bob.mgr.RevokeInvite(ctx, c.nid, binv.InviteID)
	if err != nil || rec.Status != protocol.InviteStatusRevoked {
		t.Fatalf("player RevokeInvite: rec=%+v err=%v", rec, err)
	}
	if _, ok := bob.mgr.CurrentInvite(c.nid); ok {
		t.Fatalf("revoked own invite must be unavailable")
	}
	ev := newTestClient(t, c.env, newFP("test/eve-inv"), "EvePC")
	if _, err := ev.mgr.ImportInvite(ctx, binv.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("join with revoked player invite: code=%s, want INVITE_INVALID", ErrorCode(err))
	}
	waitStatus(t, bob.mgr, c.nid, 3*time.Second, "bob invite cache revoked", func(s NetworkStatus) bool {
		return len(s.Invites) == 1 && s.Invites[0].Status == protocol.InviteStatusRevoked && s.OwnInvite == nil
	})

	// 玩家 Bob 降为访客：清空自己的邀请码（已 revoked），不能创建邀请/隧道/启停保留隧道。
	c.setRole(t, bob, bobID, protocol.RoleGuest)
	if _, err := bob.mgr.RefreshInvite(ctx, c.nid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("guest refresh invite: code=%s, want FORBIDDEN", ErrorCode(err))
	}

	// 管理员 Alice 降为玩家：她的 active 邀请码立即失效（role_changed），本地明文清除；此后只能固定 600。
	c.setRole(t, alice, aliceID, protocol.RolePlayer)
	waitStatus(t, alice.mgr, c.nid, 3*time.Second, "alice invite invalidated by role change", func(s NetworkStatus) bool {
		if s.OwnInvite != nil || s.MyRole != protocol.RolePlayer {
			return false
		}
		for _, r := range s.Invites {
			if r.InviteID.String() == ainv2.InviteID {
				return r.Status == protocol.InviteStatusInvalid && r.InvalidReason == protocol.InviteReasonRoleChanged
			}
		}
		return false
	})
	if _, ok := alice.mgr.CurrentInvite(c.nid); ok {
		t.Fatalf("admin invite must be cleared after demotion")
	}
	if _, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds); ErrorCode(err) != protocol.CodeInviteTTLInvalid {
		t.Fatalf("demoted player old TTL: code=%s, want INVITE_TTL_INVALID", ErrorCode(err))
	}
	if newInv, err := alice.mgr.RefreshInvite(ctx, c.nid); err != nil || newInv.TTLSeconds != TTLPlayerSeconds {
		t.Fatalf("demoted admin refresh: %+v err=%v", newInv, err)
	}

	// 房主踢出 Charlie（管理员）：Charlie 进入终态 KICKED，本地身份作废；新邀请码也无法再加入（DEVICE_BANNED）。
	if _, err := c.host.mgr.KickMember(ctx, c.nid, charlieID); err != nil {
		t.Fatalf("host KickMember(charlie): %v", err)
	}
	chSt := waitStatus(t, charlie.mgr, c.nid, 5*time.Second, "charlie terminal kicked", func(s NetworkStatus) bool {
		return s.State == StateError && s.Terminal && s.ErrorCode == ErrCodeKicked
	})
	if chSt.MyRole != 0 || chSt.MyMemberID != "" {
		t.Fatalf("kicked member local identity not cleared: role=%v member=%q", chSt.MyRole, chSt.MyMemberID)
	}
	waitStatus(t, c.host.mgr, c.nid, 3*time.Second, "charlie removed from snapshot", func(s NetworkStatus) bool {
		_, ok := s.FindMember(charlieID)
		return !ok
	})
	// 被踢设备即使拿到房主新码也 DEVICE_BANNED。
	fresh := c.newInvite(t, TTL1DaySeconds)
	if _, err := charlie.mgr.ImportInvite(ctx, fresh.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeDeviceBanned {
		t.Fatalf("kicked device rejoin: code=%s, want DEVICE_BANNED", ErrorCode(err))
	}
	// 被踢成员的历史邀请记录仅房主可见。
	for _, r := range c.host.mgr.Statuses()[0].Invites {
		if r.InviterID.String() == charlieID {
			t.Fatalf("kicked inviter's active record should have been invalidated/removed: %+v", r)
		}
	}
	// 管理员 Alice（现在是玩家）只能看到自己创建的历史记录（2 条旧 + 1 条新的玩家邀请），看不到他人/房主记录。
	aliceInvites, _ := alice.mgr.Invites(c.nid)
	if len(aliceInvites) != 3 {
		t.Fatalf("player alice should see her 3 own invite records, got %d", len(aliceInvites))
	}
	for _, r := range aliceInvites {
		if r.InviterType != protocol.OwnerTypeMember || r.InviterID.String() != aliceID {
			t.Fatalf("player alice saw foreign invite record: %+v", r)
		}
	}
}
