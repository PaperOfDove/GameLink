package tests

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

func rawInviteList(t *testing.T, c *rawClient, nid protocol.NetworkID) []protocol.InviteRecord {
	t.Helper()
	return callOK[protocol.InviteListData](t, c, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: nid}).Invites
}

func rawFindInvite(recs []protocol.InviteRecord, id protocol.InviteID) (protocol.InviteRecord, bool) {
	for _, r := range recs {
		if r.InviteID == id {
			return r, true
		}
	}
	return protocol.InviteRecord{}, false
}

func inviteIDSet(recs []protocol.InviteRecord) map[protocol.InviteID]bool {
	m := map[protocol.InviteID]bool{}
	for _, r := range recs {
		m[r.InviteID] = true
	}
	return m
}

// TestQA02_InviteLifecycleServer 用原始协议验证邀请码 v2 语义（每身份一张 active、替换、TTL 策略、全部加入访客、
// 角色变更/踢出失效、列表与撤销作用域、响应/事件/状态不泄漏密钥）。
func TestQA02_InviteLifecycleServer(t *testing.T) {
	t.Run("replace_join_guest_ttl_and_conflict", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 邀请网络")

		// 房主任期邀请码。
		key1, rec1 := f.createInvite(t, protocol.InviteTTLNeverSeconds)
		if rec1.Status != protocol.InviteStatusActive || rec1.InviterType != "host" || !rec1.InviterID.IsZero() || rec1.InviterRole != protocol.RoleHost || rec1.TTLSeconds != 0 || rec1.ExpiresAt != 0 || rec1.CreatedAt == 0 {
			t.Fatalf("host invite record wrong: %+v", rec1)
		}
		// 再次创建 → 旧记录 replaced，旧密钥立即失效。
		key2, rec2 := f.createInvite(t, protocol.InviteTTL1DaySeconds)
		if rec2.Status != protocol.InviteStatusActive || rec2.TTLSeconds != 86400 || rec2.ExpiresAt != rec2.CreatedAt+86400 || rec2.ExpiresAt == 0 {
			t.Fatalf("replacement invite record wrong: %+v", rec2)
		}
		list := rawInviteList(t, f.host, f.nid)
		old, ok := rawFindInvite(list, rec1.InviteID)
		if !ok || old.Status != protocol.InviteStatusReplaced || old.InvalidReason != protocol.InviteReasonReplaced || old.InvalidatedAt == 0 {
			t.Fatalf("old invite not marked replaced: %+v", old)
		}
		if cur, _ := rawFindInvite(list, rec2.InviteID); cur.Status != protocol.InviteStatusActive {
			t.Fatalf("new invite not active: %+v", cur)
		}
		activeCount := 0
		for _, r := range list {
			if r.InviterType == "host" && r.Status == protocol.InviteStatusActive {
				activeCount++
			}
		}
		if activeCount != 1 {
			t.Fatalf("host active invites = %d, want exactly 1", activeCount)
		}
		// 旧密钥加入 → INVITE_INVALID；新密钥加入 → 访客。
		seed := qaNewDeviceSeed(t)
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key1, DevicePublicKey: seed.PublicKey(), FingerprintHash: qaFPHash("joiner-1"), DeviceName: "JoinerPC"}, protocol.CodeInviteInvalid)
		joiner := env.dialRawHello(t)
		auth := callOK[protocol.MemberAuthData](t, joiner, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key2, DevicePublicKey: seed.PublicKey(), FingerprintHash: qaFPHash("joiner-1"), DeviceName: "JoinerPC"})
		if auth.Role != protocol.RoleGuest {
			t.Fatalf("fresh join role = %v, want guest", auth.Role)
		}

		// TTL 策略：房主仅 {0,86400,259200,604800}。
		for _, ttl := range []int64{600, 1, 3600, 86399, 172800, -1} {
			k := qaNewInviteKey(t)
			callErrAPI(t, f.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: k.Hash(), TTLSeconds: ttl}, protocol.CodeInviteTTLInvalid)
		}
		// 零哈希 → BAD_REQUEST。
		callErrAPI(t, f.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, TTLSeconds: 86400}, protocol.CodeBadRequest)
		// 同密钥哈希复用（即使由不同邀请者）→ INVITE_CONFLICT（含已终态记录 key2）。
		callErrAPI(t, f.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: key2.Hash(), TTLSeconds: 0}, protocol.CodeInviteConflict)

		// 管理员：允许 0/86400/259200/604800，600 非法；其邀请码加入仍是访客。
		admin := f.join(t, "admin-inv", protocol.RoleAdmin)
		for _, ttl := range []int64{protocol.InviteTTLNeverSeconds, protocol.InviteTTL1DaySeconds, protocol.InviteTTL3DaysSeconds, protocol.InviteTTL7DaysSeconds} {
			k, rec := f.createInviteBy(t, admin.c, ttl)
			_ = k
			if rec.Status != protocol.InviteStatusActive || rec.InviterRole != protocol.RoleAdmin || rec.InviterType != "member" || rec.InviterID != admin.mid || rec.TTLSeconds != ttl {
				t.Fatalf("admin invite ttl=%d wrong: %+v", ttl, rec)
			}
			if ttl != 0 && rec.ExpiresAt != rec.CreatedAt+ttl {
				t.Fatalf("admin invite expires_at wrong: %+v", rec)
			}
			if ttl == 0 && rec.ExpiresAt != 0 {
				t.Fatalf("never invite expires_at = %d, want 0", rec.ExpiresAt)
			}
		}
		badKey := qaNewInviteKey(t)
		callErrAPI(t, admin.c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: badKey.Hash(), TTLSeconds: 600}, protocol.CodeInviteTTLInvalid)
		adminKey, adminRec := f.createInviteBy(t, admin.c, 86400)
		if adminRec.InviterRole != protocol.RoleAdmin {
			t.Fatalf("admin record role = %v", adminRec.InviterRole)
		}
		viaAdmin := f.joinRaw(t, adminKey, "via-admin", "ViaAdminPC", "")
		if viaAdmin.role != protocol.RoleGuest {
			t.Fatalf("join via admin invite role = %v, want guest", viaAdmin.role)
		}

		// 玩家：固定 600；其它值全部 INVITE_TTL_INVALID；其邀请码加入仍是访客。
		player := f.join(t, "player-inv", protocol.RolePlayer)
		for _, ttl := range []int64{0, 1, 601, 86400, 259200, 604800, -5} {
			k := qaNewInviteKey(t)
			callErrAPI(t, player.c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: k.Hash(), TTLSeconds: ttl}, protocol.CodeInviteTTLInvalid)
		}
		playerKey, playerRec := f.createInviteBy(t, player.c, protocol.InviteTTLPlayerSeconds)
		if playerRec.Status != protocol.InviteStatusActive || playerRec.InviterRole != protocol.RolePlayer || playerRec.TTLSeconds != 600 || playerRec.ExpiresAt != playerRec.CreatedAt+600 || playerRec.InviterType != "member" || playerRec.InviterID != player.mid {
			t.Fatalf("player invite record wrong: %+v", playerRec)
		}
		viaPlayer := f.joinRaw(t, playerKey, "via-player", "ViaPlayerPC", "")
		if viaPlayer.role != protocol.RoleGuest {
			t.Fatalf("join via player invite role = %v, want guest", viaPlayer.role)
		}

		// 访客：无邀请权限（缺失字段并不影响：权限先判 → FORBIDDEN）。
		guest := f.join(t, "guest-inv", protocol.RoleGuest)
		callErrAPI(t, guest.c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, TTLSeconds: 0}, protocol.CodeForbidden)
	})

	t.Run("role_change_and_kick_invalidate_own_invite", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 邀请失效网络")
		admin := f.join(t, "admin-r", protocol.RoleAdmin)
		adminKey, adminRec := f.createInviteBy(t, admin.c, protocol.InviteTTL7DaysSeconds)

		// 管理员降玩家：原长期码立即 invalid/role_changed；旧码加入 → INVITE_INVALID。
		f.setRole(t, admin, protocol.RolePlayer)
		list := rawInviteList(t, f.host, f.nid)
		rec, _ := rawFindInvite(list, adminRec.InviteID)
		if rec.Status != protocol.InviteStatusInvalid || rec.InvalidReason != protocol.InviteReasonRoleChanged || rec.InvalidatedAt == 0 {
			t.Fatalf("demoted admin invite record = %+v, want invalid/role_changed", rec)
		}
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: adminKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("late-1"), DeviceName: "Late1PC"}, protocol.CodeInviteInvalid)
		// 其新角色（玩家）可创建 600 秒邀请码（inviter_role=3）；再升管理员 → 再失效。
		playerKey, playerRec := f.createInviteBy(t, admin.c, 600)
		_ = playerKey
		if playerRec.InviterRole != protocol.RolePlayer || playerRec.TTLSeconds != 600 {
			t.Fatalf("demoted admin new player invite wrong: %+v", playerRec)
		}
		f.setRole(t, admin, protocol.RoleAdmin)
		rec2, _ := rawFindInvite(rawInviteList(t, f.host, f.nid), playerRec.InviteID)
		if rec2.Status != protocol.InviteStatusInvalid || rec2.InvalidReason != protocol.InviteReasonRoleChanged {
			t.Fatalf("promoted player invite record = %+v, want invalid/role_changed", rec2)
		}
		// 同角色 no-op 不失效邀请。
		adminKey2, adminRec2 := f.createInviteBy(t, admin.c, 86400)
		f.setRole(t, admin, protocol.RoleAdmin)
		rec3, _ := rawFindInvite(rawInviteList(t, f.host, f.nid), adminRec2.InviteID)
		if rec3.Status != protocol.InviteStatusActive {
			t.Fatalf("same-role no-op invalidated invite: %+v", rec3)
		}

		// 玩家降访客：自己的 active 邀请 invalid/role_changed。
		player := f.join(t, "player-r", protocol.RolePlayer)
		pKey, pRec := f.createInviteBy(t, player.c, 600)
		f.setRole(t, player, protocol.RoleGuest)
		rec4, _ := rawFindInvite(rawInviteList(t, f.host, f.nid), pRec.InviteID)
		if rec4.Status != protocol.InviteStatusInvalid || rec4.InvalidReason != protocol.InviteReasonRoleChanged {
			t.Fatalf("player→guest invite record = %+v", rec4)
		}
		// 降为访客后创建邀请 → FORBIDDEN。
		callErrAPI(t, player.c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: qaNewInviteKey(t).Hash(), TTLSeconds: 600}, protocol.CodeForbidden)

		// 踢出：邀请者全部 active → invalid/inviter_removed；旧码失效；用它加入的成员不受影响。
		kicker := f.join(t, "kicker-r", protocol.RolePlayer)
		kkKey, kkRec := f.createInviteBy(t, kicker.c, 600)
		invitee := f.joinRaw(t, kkKey, "invitee-r", "InviteePC", "")
		callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: kicker.mid})
		st := rawGet(t, f.host, f.nid)
		if _, ok := rawFindMember(st, kicker.mid); ok {
			t.Fatal("kicked member still in snapshot")
		}
		if m, ok := rawFindMember(st, invitee.mid); !ok || m.Role != protocol.RoleGuest {
			t.Fatalf("member joined via kicked inviter's code was affected: %+v (ok=%v)", m, ok)
		}
		rec5, _ := rawFindInvite(rawInviteList(t, f.host, f.nid), kkRec.InviteID)
		if rec5.Status != protocol.InviteStatusInvalid || rec5.InvalidReason != protocol.InviteReasonInviterRemoved {
			t.Fatalf("kicked inviter record = %+v, want invalid/inviter_removed", rec5)
		}
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: kkKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("late-2"), DeviceName: "Late2PC"}, protocol.CodeInviteInvalid)
		_ = adminKey2
		_ = pKey
	})

	t.Run("list_scope_and_revoke_permissions", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 邀请作用域")
		adminA := f.join(t, "admin-a", protocol.RoleAdmin)
		adminB := f.join(t, "admin-b", protocol.RoleAdmin)
		playerP := f.join(t, "player-p", protocol.RolePlayer)
		guestG := f.join(t, "guest-g", protocol.RoleGuest)
		kicker := f.join(t, "kicker-x", protocol.RolePlayer)

		hostKey, hostRec := f.createInvite(t, 0)
		adminAKey, aRec := f.createInviteBy(t, adminA.c, 86400)
		adminBKey, bRec := f.createInviteBy(t, adminB.c, 259200)
		_ = adminBKey
		playerKey, pRec := f.createInviteBy(t, playerP.c, 600)
		kickerKey, kRec := f.createInviteBy(t, kicker.c, 600)
		_, inviteeRec := f.createInviteBy(t, adminA.c, 86400) // adminA 再次创建替换 aRec
		_ = inviteeRec
		// adminA 的最新 active 记录为 inviteeRec；aRec 为 replaced 终态（仍属于自己，应可见）。
		callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: kicker.mid})

		hostList := rawInviteList(t, f.host, f.nid)
		hostIDs := inviteIDSet(hostList)
		for _, id := range []protocol.InviteID{hostRec.InviteID, aRec.InviteID, inviteeRec.InviteID, bRec.InviteID, pRec.InviteID, kRec.InviteID} {
			if !hostIDs[id] {
				t.Fatalf("host list missing record %s (has %d records)", qaShort(id.String()), len(hostList))
			}
		}
		// 排序：(created_at ASC, invite_id ASC)。
		for i := 1; i < len(hostList); i++ {
			a, b := hostList[i-1], hostList[i]
			if a.CreatedAt > b.CreatedAt || (a.CreatedAt == b.CreatedAt && strings.Compare(a.InviteID.String(), b.InviteID.String()) > 0) {
				t.Fatalf("invite list not sorted at %d: %+v then %+v", i, a, b)
			}
		}

		adminAList := rawInviteList(t, adminA.c, f.nid)
		wantA := map[protocol.InviteID]bool{aRec.InviteID: true, inviteeRec.InviteID: true, pRec.InviteID: true}
		if got := inviteIDSet(adminAList); len(got) != len(wantA) || !got[aRec.InviteID] || !got[inviteeRec.InviteID] || !got[pRec.InviteID] {
			t.Fatalf("adminA list = %v, want own records + current player/guest's records only", got)
		}
		adminBList := rawInviteList(t, adminB.c, f.nid)
		if got := inviteIDSet(adminBList); len(got) != 2 || !got[bRec.InviteID] || !got[pRec.InviteID] {
			t.Fatalf("adminB list = %v, want own + player records only", got)
		}
		playerList := rawInviteList(t, playerP.c, f.nid)
		if got := inviteIDSet(playerList); len(got) != 1 || !got[pRec.InviteID] {
			t.Fatalf("player list = %v, want only own record", got)
		}
		guestList := rawInviteList(t, guestG.c, f.nid)
		if len(guestList) != 0 {
			t.Fatalf("guest list = %d records, want 0", len(guestList))
		}

		// ---- 撤销权限 ----
		// 管理员：不能撤销房主/其他管理员/被踢成员历史。
		callErrAPI(t, adminA.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: hostRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, adminA.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: bRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, adminA.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: kRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, adminB.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: inviteeRec.InviteID}, protocol.CodeForbidden)
		// 玩家/访客：不能撤销他人记录。
		callErrAPI(t, playerP.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: inviteeRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, playerP.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: hostRec.InviteID}, protocol.CodeForbidden)
		callErrAPI(t, guestG.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: pRec.InviteID}, protocol.CodeForbidden)
		// 玩家可撤自己的 active；再撤 → INVITE_NOT_ACTIVE；旧码立即失效。
		rv := callOK[protocol.InviteData](t, playerP.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: pRec.InviteID}).Invite
		if rv.Status != protocol.InviteStatusRevoked || rv.InvalidReason != protocol.InviteReasonRevoked || rv.InvalidatedAt == 0 {
			t.Fatalf("revoke result wrong: %+v", rv)
		}
		callErrAPI(t, playerP.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: pRec.InviteID}, protocol.CodeInviteNotActive)
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: playerKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("late-p"), DeviceName: "LatePPC"}, protocol.CodeInviteInvalid)
		// 管理员可撤当前玩家/访客成员的记录：先让 adminA 撤销 adminB 的 replaced 历史？不属于可撤销范围（adminB 是管理员）。
		// adminA 可撤自己的 active（inviteeRec）。
		rv2 := callOK[protocol.InviteData](t, adminA.c, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: inviteeRec.InviteID}).Invite
		if rv2.Status != protocol.InviteStatusRevoked {
			t.Fatalf("adminA revoke own invite wrong: %+v", rv2)
		}
		// 房主可撤任意 active（adminB 的记录）。
		rv3 := callOK[protocol.InviteData](t, f.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: bRec.InviteID}).Invite
		if rv3.Status != protocol.InviteStatusRevoked || rv3.InvalidReason != protocol.InviteReasonRevoked {
			t.Fatalf("host revoke adminB invite wrong: %+v", rv3)
		}
		callErrAPI(t, f.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: qaFakeInviteID(t)}, protocol.CodeInviteNotFound)
		callErrAPI(t, f.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid}, protocol.CodeBadRequest)

		// 玩家降访客后，其历史记录仍对管理员可见；被踢出后管理员不可见、房主仍可见。
		f.setRole(t, playerP, protocol.RoleGuest)
		if _, ok := rawFindInvite(rawInviteList(t, adminB.c, f.nid), pRec.InviteID); !ok {
			t.Fatal("adminB should still see (now guest) former player's record history")
		}
		callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: playerP.mid})
		if _, ok := rawFindInvite(rawInviteList(t, adminB.c, f.nid), pRec.InviteID); ok {
			t.Fatal("adminB should no longer see kicked member's invite history")
		}
		if _, ok := rawFindInvite(rawInviteList(t, f.host, f.nid), pRec.InviteID); !ok {
			t.Fatal("host should still see kicked member's invite history")
		}

		// ---- 无密钥泄漏：所有服务端→客户端控制帧（响应+事件+历史）不含任何邀请密钥明文或 key_hash ----
		secrets := []struct {
			name string
			val  string
		}{
			{"hostKey", strings.ToLower(hostKey.String())}, {"hostKeyUpper", strings.ToUpper(hostKey.String())},
			{"adminAKey", strings.ToLower(adminAKey.String())}, {"adminBKey", strings.ToLower(adminBKey.String())},
			{"playerKey", strings.ToLower(playerKey.String())}, {"kickerKey", strings.ToLower(kickerKey.String())},
			{"hostHash", hostKey.Hash().String()}, {"adminAHash", adminAKey.Hash().String()}, {"adminBHash", adminBKey.Hash().String()},
			{"playerHash", playerKey.Hash().String()}, {"kickerHash", kickerKey.Hash().String()},
		}
		// 注：adminAKey 的 hard hash 与 inviteeRec 的 key（第二次 INVITE_CREATE 使用的新密钥）均不在明文/哈希列表外泄。
		for name, c := range map[string]*rawClient{"host": f.host, "adminA": adminA.c, "adminB": adminB.c, "guestG": guestG.c} {
			rawIn := c.inboundRaw()
			if len(rawIn) < 100 {
				t.Fatalf("%s inbound raw capture suspiciously small (%d bytes)", name, len(rawIn))
			}
			for _, s := range secrets {
				if strings.Contains(rawIn, s.val) {
					t.Fatalf("server→client frames to %s leaked %s", name, s.name)
				}
			}
		}
		// 持久化状态：含 key_hash（仅哈希）但不含任何密钥明文。
		rawState, err := os.ReadFile(env.stateFilePath())
		if err != nil {
			t.Fatalf("read state file: %v", err)
		}
		stateText := strings.ToLower(string(rawState))
		if !strings.Contains(stateText, hostKey.Hash().String()) {
			t.Fatal("state file missing host invite key hash")
		}
		if !strings.Contains(stateText, adminAKey.Hash().String()) {
			t.Fatal("state file missing adminA invite key hash")
		}
		for _, s := range []struct{ name, val string }{{"hostKey", strings.ToLower(hostKey.String())}, {"adminAKey", strings.ToLower(adminAKey.String())}, {"adminBKey", strings.ToLower(adminBKey.String())}, {"playerKey", strings.ToLower(playerKey.String())}, {"kickerKey", strings.ToLower(kickerKey.String())}} {
			if strings.Contains(stateText, s.val) {
				t.Fatalf("state file contains plaintext invite key (%s)", s.name)
			}
		}
	})

	t.Run("expiry_derived_and_revoke_or_replace", func(t *testing.T) {
		clock := newQAClock(t)
		env := newQAEnvOpts(t, qaEnvOpts{clock: clock})
		f := newRawFixture(t, env, "QA 邀请过期网络")
		key1, rec1 := f.createInvite(t, 86400)
		if rec1.ExpiresAt != clock.Unix()+86400 {
			t.Fatalf("expires_at = %d, want now+86400 (%d)", rec1.ExpiresAt, clock.Unix()+86400)
		}
		clock.Advance(86401 * time.Second)
		list := rawInviteList(t, f.host, f.nid)
		r, _ := rawFindInvite(list, rec1.InviteID)
		if r.Status != protocol.InviteStatusExpired || r.InvalidReason != protocol.InviteReasonExpired || r.InvalidatedAt != rec1.ExpiresAt {
			t.Fatalf("expired active record derived wrong: %+v (expires_at=%d)", r, rec1.ExpiresAt)
		}
		// 过期仅阻止新加入：INVITE_EXPIRED。
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key1, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("expired-1"), DeviceName: "Expired1PC"}, protocol.CodeInviteExpired)
		// 新建替换“存储仍 active 的过期记录” → replaced（不是 expired）。
		key2, rec2 := f.createInvite(t, protocol.InviteTTL3DaysSeconds)
		r, _ = rawFindInvite(rawInviteList(t, f.host, f.nid), rec1.InviteID)
		if r.Status != protocol.InviteStatusReplaced || r.InvalidReason != protocol.InviteReasonReplaced {
			t.Fatalf("expired stored-active record after replacement = %+v, want replaced", r)
		}
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key1, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("expired-2"), DeviceName: "Expired2PC"}, protocol.CodeInviteInvalid)

		// 已过期但存储 active 的记录可撤销 → revoked；再撤销 → INVITE_NOT_ACTIVE。
		clock.Advance(259201 * time.Second)
		r, _ = rawFindInvite(rawInviteList(t, f.host, f.nid), rec2.InviteID)
		if r.Status != protocol.InviteStatusExpired {
			t.Fatalf("rec2 should be expired: %+v", r)
		}
		rv := callOK[protocol.InviteData](t, f.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: rec2.InviteID}).Invite
		if rv.Status != protocol.InviteStatusRevoked || rv.InvalidReason != protocol.InviteReasonRevoked {
			t.Fatalf("revoke expired stored-active record = %+v, want revoked", rv)
		}
		callErrAPI(t, f.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: f.nid, InviteID: rec2.InviteID}, protocol.CodeInviteNotActive)
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key2, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("expired-3"), DeviceName: "Expired3PC"}, protocol.CodeInviteInvalid)

		// 玩家固定 600 秒：到期后派生 expired，加入 → INVITE_EXPIRED。
		key3, _ := f.createInvite(t, 86400)
		pm := f.joinRaw(t, key3, "player-exp", "PlayerExpPC", "")
		f.setRole(t, pm, protocol.RolePlayer)
		pKey, pRec := f.createInviteBy(t, pm.c, 600)
		clock.Advance(601 * time.Second)
		r, _ = rawFindInvite(rawInviteList(t, f.host, f.nid), pRec.InviteID)
		if r.Status != protocol.InviteStatusExpired || r.InvalidatedAt != pRec.ExpiresAt {
			t.Fatalf("player invite expiry derived wrong: %+v", r)
		}
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: pKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("expired-4"), DeviceName: "Expired4PC"}, protocol.CodeInviteExpired)
	})

	t.Run("history_cap_128_never_evicts_active", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 邀请历史上限")
		const total = 133
		recs := make([]protocol.InviteRecord, 0, total)
		for i := 0; i < total; i++ {
			_, rec := f.createInvite(t, 86400)
			recs = append(recs, rec)
		}
		list := rawInviteList(t, f.host, f.nid)
		if len(list) != protocol.MaxInviteRecordsPerNetwork {
			t.Fatalf("invite history length = %d, want %d", len(list), protocol.MaxInviteRecordsPerNetwork)
		}
		ids := inviteIDSet(list)
		if len(ids) != len(list) {
			t.Fatalf("duplicate invite ids in list")
		}
		active := 0
		for _, r := range list {
			if r.Status == protocol.InviteStatusActive {
				active++
			}
		}
		if active != 1 {
			t.Fatalf("active records = %d, want 1", active)
		}
		if _, ok := ids[recs[total-1].InviteID]; !ok {
			t.Fatal("newest active invite record missing")
		}
		// 超出上限的终态记录被淘汰（数量 = total-128），且绝不淘汰 active（最新一条仍在）。
		// 注：同一秒内创建的记录以 invite_id 升序决胜，不保证恰好是最早创建的 5 条。
		evicted := 0
		for i, rec := range recs {
			if ids[rec.InviteID] {
				continue
			}
			evicted++
			if i == total-1 {
				t.Fatalf("active/newest invite record was evicted")
			}
		}
		if evicted != total-protocol.MaxInviteRecordsPerNetwork {
			t.Fatalf("evicted terminal records = %d, want %d", evicted, total-protocol.MaxInviteRecordsPerNetwork)
		}
		// 持久化状态同样 ≤128，且只有一条 active。
		saved := qaSavedNetwork(t, qaServerState(t, env), f.nid)
		if len(saved.Invites) != protocol.MaxInviteRecordsPerNetwork {
			t.Fatalf("persisted invites = %d, want %d", len(saved.Invites), protocol.MaxInviteRecordsPerNetwork)
		}
		// 再创建一次仍成功且保持上限。
		_, rec := f.createInvite(t, 0)
		list = rawInviteList(t, f.host, f.nid)
		if len(list) != protocol.MaxInviteRecordsPerNetwork {
			t.Fatalf("invite history after another create = %d, want %d", len(list), protocol.MaxInviteRecordsPerNetwork)
		}
		if r, ok := rawFindInvite(list, rec.InviteID); !ok || r.Status != protocol.InviteStatusActive {
			t.Fatalf("latest active invite missing after cap: %+v (ok=%v)", r, ok)
		}

		// 混合邀请者 active：管理员/玩家各持一张 active，再让房主连续创建 → 只淘汰终态，3 张 active 全部保留。
		capAdmin := f.join(t, "cap-admin", protocol.RoleAdmin)
		capPlayer := f.join(t, "cap-player", protocol.RolePlayer)
		_, capAdminRec := f.createInviteBy(t, capAdmin.c, protocol.InviteTTLNeverSeconds)
		_, capPlayerRec := f.createInviteBy(t, capPlayer.c, protocol.InviteTTLPlayerSeconds)
		var lastHostRec protocol.InviteRecord
		for i := 0; i < 6; i++ {
			_, lastHostRec = f.createInvite(t, 86400)
		}
		list = rawInviteList(t, f.host, f.nid)
		if len(list) != protocol.MaxInviteRecordsPerNetwork {
			t.Fatalf("mixed active invite history length = %d, want %d", len(list), protocol.MaxInviteRecordsPerNetwork)
		}
		activeIDs := map[protocol.InviteID]protocol.Role{}
		for _, r := range list {
			if r.Status == protocol.InviteStatusActive {
				activeIDs[r.InviteID] = r.InviterRole
			}
		}
		if len(activeIDs) != 3 {
			t.Fatalf("mixed active invites = %d, want 3 (host + admin + player): %v", len(activeIDs), activeIDs)
		}
		if activeIDs[lastHostRec.InviteID] != protocol.RoleHost || activeIDs[capAdminRec.InviteID] != protocol.RoleAdmin || activeIDs[capPlayerRec.InviteID] != protocol.RolePlayer {
			t.Fatalf("mixed active set wrong: %v", activeIDs)
		}
	})
}

func qaFakeInviteID(t *testing.T) protocol.InviteID {
	t.Helper()
	id, err := protocol.NewInviteID()
	if err != nil {
		t.Fatalf("NewInviteID: %v", err)
	}
	return id
}

// TestQA02_ClientInvites 用 client.Manager 公共 API 验证邀请码生命周期、玩家固定 600、可见作用域、明文边界。
func TestQA02_ClientInvites(t *testing.T) {
	c := newQACluster(t, "QA 邀请码客户端")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	// ---- 房主：创建、替换、撤销、当前邀请 ----
	inv1 := c.hostInvite(client.TTLNeverSeconds)
	if !strings.HasPrefix(inv1.Code, "GLI2-") || inv1.TTLSeconds != 0 || !inv1.NeverExpires || inv1.ExpiresAt != 0 || inv1.InviteID == "" || inv1.InviterType != "host" || inv1.InviterRole != protocol.RoleHost || inv1.NetworkID != c.nid || inv1.Status != protocol.InviteStatusActive {
		t.Fatalf("host invite result wrong: %+v", inv1)
	}
	dec1 := decodeInvite(t, inv1.Code)
	if dec1.NetworkID.String() != c.nid || dec1.ServerAddress != c.env.addr || dec1.CertFingerprint != c.env.fp || dec1.ExpiresAt != 0 {
		t.Fatalf("decoded invite mismatch: %+v", dec1)
	}
	if cur, ok := c.host.mgr.CurrentInvite(c.nid); !ok || cur.Code != inv1.Code || cur.InviteID != inv1.InviteID {
		t.Fatalf("CurrentInvite = %+v (ok=%v), want issued invite", cur, ok)
	}
	hs := qaStatus(t, c.host.mgr, c.nid)
	if hs.OwnInvite == nil || hs.OwnInvite.Code != inv1.Code || hs.OwnInvite.InviteID != inv1.InviteID {
		t.Fatalf("host OwnInvite wrong: %+v", hs.OwnInvite)
	}

	inv2 := c.hostInvite(client.TTL1DaySeconds)
	if inv2.Code == inv1.Code || inv2.InviteID == inv1.InviteID || inv2.TTLSeconds != 86400 || inv2.ExpiresAt != inv2.CreatedAt+86400 || inv2.NeverExpires {
		t.Fatalf("replacement invite result wrong: %+v (old id=%s)", inv2, inv1.InviteID)
	}
	dec2 := decodeInvite(t, inv2.Code)
	if dec2.ExpiresAt != inv2.ExpiresAt {
		t.Fatalf("replacement code expires_at=%d, want %d", dec2.ExpiresAt, inv2.ExpiresAt)
	}
	// 旧邀请码立即失效且不创建本地档案。
	oldUser := newQAClient(t, c.env, newQAFP("qa/dev", "old-code-user"), "OldCodePC")
	_, err := oldUser.mgr.ImportInvite(qaOpCtx(t), inv1.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
	if sts := oldUser.mgr.Statuses(); len(sts) != 0 {
		t.Fatalf("importing replaced code created local profile: %+v", sts)
	}
	// 房主列表：旧 replaced、新 active；OwnInvite 为新码。
	qaWaitFor(t, 5*time.Second, "host sees replacement records", func() bool {
		invites, ok := c.host.mgr.Invites(c.nid)
		if !ok {
			return false
		}
		var oldOK, newOK bool
		for _, r := range invites {
			if r.InviteID.String() == inv1.InviteID && r.Status == protocol.InviteStatusReplaced && r.InvalidReason == protocol.InviteReasonReplaced {
				oldOK = true
			}
			if r.InviteID.String() == inv2.InviteID && r.Status == protocol.InviteStatusActive {
				newOK = true
			}
		}
		return oldOK && newOK
	})
	if cur, ok := c.host.mgr.CurrentInvite(c.nid); !ok || cur.Code != inv2.Code {
		t.Fatalf("CurrentInvite after replace wrong: %+v (ok=%v)", cur, ok)
	}

	// 新码加入 → 访客。
	guest, gst := c.joinWith(t, inv2.Code, "GuestPC", newQAFP("qa/dev", "guest"))
	if gst.MyRole != protocol.RoleGuest {
		t.Fatalf("fresh join role = %v, want guest", gst.MyRole)
	}
	if gst.OwnInvite != nil {
		t.Fatalf("fresh guest has OwnInvite: %+v", gst.OwnInvite)
	}
	guestMID := gst.MyMemberID

	// 访客不能创建邀请；CurrentInvite 为空。
	_, err = guest.mgr.GenerateInvite(qaOpCtx(t), c.nid, client.TTLPlayerSeconds)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	_, err = guest.mgr.RefreshInvite(qaOpCtx(t), c.nid)
	qaExpectErrCode(t, err, protocol.CodeForbidden)
	if _, ok := guest.mgr.CurrentInvite(c.nid); ok {
		t.Fatal("guest has CurrentInvite")
	}

	// 撤销房主自己的邀请 → revoked，本地明文清除。
	recd, err := c.host.mgr.RevokeInvite(qaOpCtx(t), c.nid, inv2.InviteID)
	if err != nil {
		t.Fatalf("RevokeInvite: %v", err)
	}
	if recd.Status != protocol.InviteStatusRevoked || recd.InvalidReason != protocol.InviteReasonRevoked {
		t.Fatalf("revoked record wrong: %+v", recd)
	}
	if _, ok := c.host.mgr.CurrentInvite(c.nid); ok {
		t.Fatal("CurrentInvite still true after revoke")
	}
	qaWaitFor(t, 5*time.Second, "host OwnInvite cleared after revoke", func() bool {
		st := qaStatus(t, c.host.mgr, c.nid)
		return st.OwnInvite == nil
	})
	late := newQAClient(t, c.env, newQAFP("qa/dev", "late-user"), "LatePC")
	_, err = late.mgr.ImportInvite(qaOpCtx(t), inv2.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
	_, err = c.host.mgr.RevokeInvite(qaOpCtx(t), c.nid, inv2.InviteID)
	qaExpectErrCode(t, err, protocol.CodeInviteNotActive)

	// ---- 管理员：TTL 1/3/7/never；全部加入访客；不能 600 ----
	admin, adminMID := c.joinAs(t, "AdminPC", newQAFP("qa/dev", "admin-inv"), protocol.RoleAdmin)
	aInv := qaInvite(t, admin.mgr, c.nid, client.TTL7DaysSeconds)
	if aInv.InviterRole != protocol.RoleAdmin || aInv.InviterType != "member" || aInv.TTLSeconds != 604800 || aInv.ExpiresAt != aInv.CreatedAt+604800 {
		t.Fatalf("admin invite result wrong: %+v", aInv)
	}
	_, err = admin.mgr.GenerateInvite(qaOpCtx(t), c.nid, 600)
	qaExpectErrCode(t, err, protocol.CodeInviteTTLInvalid)
	_, vst := c.joinWith(t, aInv.Code, "ViaAdminPC", newQAFP("qa/dev", "via-admin"))
	if vst.MyRole != protocol.RoleGuest {
		t.Fatalf("admin-invited member role = %v, want guest", vst.MyRole)
	}

	// ---- 玩家：固定 600、只能刷新 ----
	player, playerMID := c.joinAs(t, "PlayerPC", newQAFP("qa/dev", "player-inv"), protocol.RolePlayer)
	for _, ttl := range []int64{0, 86400, 259200, 604800, 601} {
		_, err = player.mgr.GenerateInvite(qaOpCtx(t), c.nid, ttl)
		qaExpectErrCode(t, err, protocol.CodeInviteTTLInvalid)
	}
	pInv := qaInvite(t, player.mgr, c.nid, 600)
	if pInv.InviterRole != protocol.RolePlayer || pInv.TTLSeconds != 600 || pInv.ExpiresAt != pInv.CreatedAt+600 || pInv.NeverExpires {
		t.Fatalf("player invite result wrong: %+v", pInv)
	}
	pRef := qaRefresh(t, player.mgr, c.nid)
	if pRef.Code == pInv.Code || pRef.InviteID == pInv.InviteID || pRef.TTLSeconds != 600 || pRef.InviterRole != protocol.RolePlayer {
		t.Fatalf("player RefreshInvite wrong: %+v (old %+v)", pRef, pInv)
	}
	if cur, ok := player.mgr.CurrentInvite(c.nid); !ok || cur.Code != pRef.Code {
		t.Fatalf("player CurrentInvite after refresh wrong: %+v (ok=%v)", cur, ok)
	}
	// 用玩家邀请码加入 → 仍是访客。
	viaPlayer, vpst := c.joinWith(t, pRef.Code, "ViaPlayerPC", newQAFP("qa/dev", "via-player"))
	if vpst.MyRole != protocol.RoleGuest {
		t.Fatalf("player-invited member role = %v, want guest", vpst.MyRole)
	}
	_ = viaPlayer

	// ---- 可见作用域（客户端状态） ----
	qaWaitFor(t, 5*time.Second, "invite caches updated", func() bool {
		hi, _ := c.host.mgr.Invites(c.nid)
		ai, _ := admin.mgr.Invites(c.nid)
		pi, _ := player.mgr.Invites(c.nid)
		gi, _ := guest.mgr.Invites(c.nid)
		// 房主应看到全部；管理员看到自己 + 当前玩家/访客的；玩家只看到自己的；访客无自己记录。
		if len(hi) < 5 || len(ai) < 3 || len(gi) != 0 || len(pi) == 0 {
			return false
		}
		hasActive := false
		for _, r := range pi {
			if r.InviterType != "member" || r.InviterID.String() != playerMID {
				return false
			}
			if r.InviteID.String() == pRef.InviteID && r.Status == protocol.InviteStatusActive {
				hasActive = true
			}
		}
		return hasActive
	})
	hi, _ := c.host.mgr.Invites(c.nid)
	ai, _ := admin.mgr.Invites(c.nid)
	for _, r := range ai {
		if r.InviterType == "host" {
			t.Fatalf("admin invite cache leaked host record: %+v", r)
		}
	}
	for _, r := range hi {
		if r.InviterID.String() == adminMID && r.InviterRole == protocol.RoleAdmin && r.InviteID.String() != aInv.InviteID {
			t.Fatalf("unexpected admin record in host cache: %+v", r)
		}
	}
	// 管理员撤销玩家记录（当前玩家）→ 成功，玩家自己的明文清除。
	if _, err := admin.mgr.RevokeInvite(qaOpCtx(t), c.nid, pRef.InviteID); err != nil {
		t.Fatalf("admin RevokeInvite(player record): %v", err)
	}
	qaWaitFor(t, 5*time.Second, "player invite cleared after admin revoke", func() bool {
		st := qaStatus(t, player.mgr, c.nid)
		_, ok := player.mgr.CurrentInvite(c.nid)
		return st.OwnInvite == nil && !ok
	})
	badNew := newQAClient(t, c.env, newQAFP("qa/dev", "revoked-code-user"), "RevokedPC")
	_, err = badNew.mgr.ImportInvite(qaOpCtx(t), pRef.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
	// 玩家不能撤管理员/房主记录（用当前管理员仍 active 的 aInv 与新房主记录）。
	_, err = player.mgr.RevokeInvite(qaOpCtx(t), c.nid, aInv.InviteID)
	qaExpectErrCode(t, err, protocol.CodeForbidden)

	// ---- 管理员降玩家：原长期码失效，本地 OwnInvite 清除 ----
	aInv2 := qaInvite(t, admin.mgr, c.nid, 0)
	if !aInv2.NeverExpires || aInv2.ExpiresAt != 0 {
		t.Fatalf("admin never invite wrong: %+v", aInv2)
	}
	c.setRole(t, c.host, admin, adminMID, protocol.RolePlayer)
	qaWaitFor(t, 5*time.Second, "demoted admin own invite cleared", func() bool {
		st := qaStatus(t, admin.mgr, c.nid)
		_, ok := admin.mgr.CurrentInvite(c.nid)
		return st.OwnInvite == nil && !ok
	})
	qaWaitFor(t, 5*time.Second, "demoted admin sees invalid/role_changed", func() bool {
		invites, _ := admin.mgr.Invites(c.nid)
		for _, r := range invites {
			if r.InviteID.String() == aInv2.InviteID && r.Status == protocol.InviteStatusInvalid && r.InvalidReason == protocol.InviteReasonRoleChanged {
				return true
			}
		}
		return false
	})
	badDemoted := newQAClient(t, c.env, newQAFP("qa/dev", "demoted-code-user"), "DemotedPC")
	_, err = badDemoted.mgr.ImportInvite(qaOpCtx(t), aInv2.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
	// 降为玩家后可创建 600 秒码；用它加入的是访客。
	p2 := qaInvite(t, admin.mgr, c.nid, 600)
	if p2.InviterRole != protocol.RolePlayer || p2.TTLSeconds != 600 {
		t.Fatalf("demoted admin new invite wrong: %+v", p2)
	}
	_, g3st := c.joinWith(t, p2.Code, "Guest3PC", newQAFP("qa/dev", "guest3"))
	if g3st.MyRole != protocol.RoleGuest {
		t.Fatalf("demoted admin's invitee role = %v, want guest", g3st.MyRole)
	}

	// ---- 踢出：被踢者邀请码失效，目标客户端终态 KICKED ----
	c.setRole(t, c.host, admin, adminMID, protocol.RoleAdmin)  // 升回管理员
	c.setRole(t, c.host, admin, adminMID, protocol.RolePlayer) // 降玩家以创建 600 码
	kickInv := qaInvite(t, admin.mgr, c.nid, 600)
	viaKick, _ := c.joinWith(t, kickInv.Code, "ViaKickPC", newQAFP("qa/dev", "via-kick"))
	_ = viaKick
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), c.nid, adminMID); err != nil {
		t.Fatalf("KickMember(player who owned invite): %v", err)
	}
	qaWaitStatus(t, admin.mgr, c.nid, 6*time.Second, "kicked client terminal KICKED", func(s client.NetworkStatus) bool {
		return s.State == client.StateError && s.Terminal && s.ErrorCode == client.ErrCodeKicked
	})
	if _, ok := admin.mgr.CurrentInvite(c.nid); ok {
		t.Fatal("kicked client still holds CurrentInvite")
	}
	afterKick := newQAClient(t, c.env, newQAFP("qa/dev", "after-kick-user"), "AfterKickPC")
	_, err = afterKick.mgr.ImportInvite(qaOpCtx(t), kickInv.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
	qaWaitFor(t, 5*time.Second, "host sees invalid/inviter_removed invite history", func() bool {
		invites, _ := c.host.mgr.Invites(c.nid)
		for _, r := range invites {
			if r.InviteID.String() == kickInv.InviteID && r.Status == protocol.InviteStatusInvalid && r.InvalidReason == protocol.InviteReasonInviterRemoved {
				return true
			}
		}
		return false
	})

	// ---- 明文边界：房主/管理员/成员的普通数据文件不含任何邀请码或邀请密钥；密钥存储仅含平台保护的本机敏感字段 ----
	secrets := []string{inv1.Code, inv2.Code, aInv.Code, aInv2.Code, pInv.Code, pRef.Code, kickInv.Code,
		strings.ToLower(dec1.InviteKey.String()), strings.ToLower(decodeInvite(t, aInv.Code).InviteKey.String()), strings.ToLower(decodeInvite(t, pInv.Code).InviteKey.String()),
		dec1.InviteKey.Hash().String(), decodeInvite(t, aInv.Code).InviteKey.Hash().String()}
	for name, cl := range map[string]*qaClient{"host": c.host, "admin": admin, "player": player, "guest": guest} {
		entries, err := os.ReadDir(cl.dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", name, err)
		}
		storeFile := "secrets.dat"
		if runtime.GOOS != "windows" {
			storeFile = "secrets.json"
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join(cl.dir, e.Name()))
			if rerr != nil {
				t.Fatalf("read %s/%s: %v", name, e.Name(), rerr)
			}
			if e.Name() == storeFile {
				if runtime.GOOS == "windows" {
					if !strings.HasPrefix(string(raw), "GLDPAPI2") {
						t.Fatalf("%s secrets.dat is not DPAPI container", name)
					}
					for _, s := range secrets {
						if strings.Contains(string(raw), s) {
							t.Fatalf("%s DPAPI secrets.dat contains plaintext secret material", name)
						}
					}
				}
				continue // 非 Windows 测试回退容器按设计含本机明文，见 client/secret_other.go 与 QA09 说明
			}
			txt := string(raw)
			for _, s := range secrets {
				if strings.Contains(txt, s) {
					t.Fatalf("%s non-secret file %s contains invite code/key/hash material", name, e.Name())
				}
			}
			if strings.Contains(txt, "invite_key") || strings.Contains(txt, "key_hash") {
				t.Fatalf("%s non-secret file %s contains invite secret field names", name, e.Name())
			}
		}
	}
	_ = guestMID
}

func qaInvite(t *testing.T, m *client.Manager, nid string, ttl int64) client.InviteResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := qaWithOp(func() (client.InviteResult, error) { return m.GenerateInvite(ctx, nid, ttl) })
	if err != nil {
		t.Fatalf("GenerateInvite(ttl=%d): %v", ttl, err)
	}
	return res
}

func qaRefresh(t *testing.T, m *client.Manager, nid string) client.InviteResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := qaWithOp(func() (client.InviteResult, error) { return m.RefreshInvite(ctx, nid) })
	if err != nil {
		t.Fatalf("RefreshInvite: %v", err)
	}
	return res
}
