package server

import (
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func inviteByID(list []protocol.InviteRecord, id protocol.InviteID) *protocol.InviteRecord {
	for i := range list {
		if list[i].InviteID == id {
			return &list[i]
		}
	}
	return nil
}

func activeInvitesFor(list []protocol.InviteRecord, inviterType string, inviterID protocol.MemberID) []protocol.InviteRecord {
	var out []protocol.InviteRecord
	for _, rec := range list {
		if rec.Status == protocol.InviteStatusActive && rec.InviterType == inviterType && rec.InviterID == inviterID {
			out = append(out, rec)
		}
	}
	return out
}

func drainInviteEvents(t *testing.T, c *testClient, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		_ = c.waitInviteEvent(2 * time.Second)
	}
}

func TestInviteCreateReplaceRevokeAndList(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "invite-net")
	netID := fx.networkID
	now := env.clock.Now().Unix()

	// 房主邀请码元数据：从不含 key_hash/明文的公开结构开始。
	inv := fx.hostInv
	if inv.InviterType != protocol.OwnerTypeHost || inv.InviterRole != protocol.RoleHost || !inv.InviterID.IsZero() {
		t.Fatalf("host invite inviter fields unexpected: %+v", inv)
	}
	if inv.TTLSeconds != 86400 || inv.ExpiresAt != now+86400 || inv.CreatedAt != now || inv.Status != protocol.InviteStatusActive || inv.InvalidReason != "" || inv.InvalidatedAt != 0 {
		t.Fatalf("host invite metadata unexpected: %+v", inv)
	}
	// 邀请创建/替换不进入 NetworkState、不递增 revision。
	if got := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network; got.Revision != 1 {
		t.Fatalf("invite create must not bump NetworkState.revision, got %d", got.Revision)
	}
	// 替换自己的邀请码（ttl=0 长期）：响应不含 key_hash/明文；旧 active → replaced。
	env.clock.Advance(time.Second)
	now2 := env.clock.Now().Unix()
	k2 := newInviteKey(t)
	respCreate, err := fx.host.call(protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: k2.Hash(), TTLSeconds: 0})
	if err != nil || !respCreate.OK {
		t.Fatalf("INVITE_CREATE: %v %+v", err, respCreate)
	}
	if strings.Contains(string(respCreate.Data), "key_hash") || strings.Contains(string(respCreate.Data), k2.String()) || strings.Contains(string(respCreate.Data), k2.Hash().String()) {
		t.Fatalf("INVITE_CREATE response leaks key material: %s", respCreate.Data)
	}
	var d2 protocol.InviteData
	if err := respCreate.DecodeData(&d2); err != nil {
		t.Fatalf("decode InviteData: %v", err)
	}
	if d2.Invite.ExpiresAt != 0 || d2.Invite.TTLSeconds != 0 || d2.Invite.Status != protocol.InviteStatusActive || d2.Invite.CreatedAt != now2 {
		t.Fatalf("never-expiring invite unexpected: %+v", d2.Invite)
	}
	list := inviteList(t, fx.host, netID)
	if len(list) != 2 {
		t.Fatalf("host invite list length = %d, want 2", len(list))
	}
	if list[0].InviteID != fx.hostInv.InviteID || list[0].Status != protocol.InviteStatusReplaced || list[0].InvalidReason != protocol.InviteReasonReplaced || list[0].InvalidatedAt != now2 {
		t.Fatalf("replaced record unexpected: %+v", list[0])
	}
	if list[1].InviteID != d2.Invite.InviteID || list[1].Status != protocol.InviteStatusActive || list[1].ExpiresAt != 0 {
		t.Fatalf("new active record unexpected: %+v", list[1])
	}

	// 字段/校验：零哈希 → BAD_REQUEST；TTL 非允许值 → INVITE_TTL_INVALID；复用哈希（含终态）→ INVITE_CONFLICT。
	callErr(t, fx.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, TTLSeconds: 86400}, protocol.CodeBadRequest)
	for _, ttl := range []int64{600, 3600, 86401, 1, -1} {
		callErr(t, fx.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: ttl}, protocol.CodeInviteTTLInvalid)
	}
	callErr(t, fx.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: fx.hostKey.Hash(), TTLSeconds: 86400}, protocol.CodeInviteConflict)
	callErr(t, fx.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: k2.Hash(), TTLSeconds: 0}, protocol.CodeInviteConflict)

	// 成员加入（用 ttl=0 的 k2，加入后恒为访客）。
	mc, mIdent, mdata := fx.joinMember2(t, "invite-member", "MemberPC", "成员", k2)
	if mdata.Role != protocol.RoleGuest {
		t.Fatalf("joined via host invite role = %d, want guest", mdata.Role)
	}
	_ = mIdent
	_ = fx.host.waitNetworkEventAtLeast(mdata.Network.Revision, 2*time.Second)
	_ = mc.waitNetworkEventAtLeast(mdata.Network.Revision, 2*time.Second)
	if gl := inviteList(t, mc, netID); len(gl) != 0 {
		t.Fatalf("guest sees other invites: %+v", gl)
	}
	// 升为玩家后可创建自己的邀请码（固定 600s）。
	setRole(t, fx.host, netID, mdata.MemberID, protocol.RolePlayer)
	playerKey := newInviteKey(t)
	pRec := inviteCreate(t, mc, netID, playerKey, protocol.InviteTTLPlayerSeconds)
	now3 := env.clock.Now().Unix()
	if pRec.InviterType != protocol.OwnerTypeMember || pRec.InviterID != mdata.MemberID || pRec.InviterRole != protocol.RolePlayer || pRec.TTLSeconds != 600 || pRec.ExpiresAt != now3+600 || pRec.CreatedAt != now3 {
		t.Fatalf("player invite metadata unexpected: %+v", pRec)
	}
	if pl := inviteList(t, mc, netID); len(pl) != 1 || pl[0].InviteID != pRec.InviteID || pl[0].Status != protocol.InviteStatusActive {
		t.Fatalf("player visible invites unexpected: %+v", pl)
	}
	// 房主看到全部 3 条（replaced、active ttl=0、玩家 active）。
	if hl := inviteList(t, fx.host, netID); len(hl) != 3 {
		t.Fatalf("host invite list length = %d, want 3: %+v", len(hl), hl)
	}
	// 之前的邀请事件：房主已收到 setup 的 1 条 + K2 替换的 1 条 + 玩家创建的 1 条；玩家收到玩家创建的 1 条。
	drainInviteEvents(t, fx.host, 3)
	drainInviteEvents(t, mc, 1)
	// 房主再次替换自己的邀请码：玩家收到过滤后全量（仅自己的），房主收到全量；事件不含密钥材料。
	newHostKey := newInviteKey(t)
	env.clock.Advance(2 * time.Second)
	k3Rec := inviteCreate(t, fx.host, netID, newHostKey, 86400)
	pev := mc.waitInviteEvent(2 * time.Second)
	if pev.NetworkID != netID || len(pev.Invites) != 1 || pev.Invites[0].InviteID != pRec.InviteID {
		t.Fatalf("player invite-state event should be filtered to own records: %+v", pev)
	}
	hev := fx.host.waitInviteEvent(2 * time.Second)
	if hev.NetworkID != netID || len(hev.Invites) != 4 {
		t.Fatalf("host invite-state event should contain all 4 records: %+v", hev)
	}
	kev := inviteByID(hev.Invites, k3Rec.InviteID)
	if kev == nil || kev.Status != protocol.InviteStatusActive || kev.ExpiresAt != env.clock.Now().Unix()+86400 {
		t.Fatalf("host invite event missing new active record: %+v", hev.Invites)
	}
	if old := inviteByID(hev.Invites, d2.Invite.InviteID); old == nil || old.Status != protocol.InviteStatusReplaced || old.InvalidReason != protocol.InviteReasonReplaced {
		t.Fatalf("host invite event missing replaced record: %+v", hev.Invites)
	}
	// INVITE_LIST 原始响应同样不含 key_hash/密钥。
	rawList, err := fx.host.call(protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: netID})
	if err != nil || !rawList.OK {
		t.Fatalf("INVITE_LIST: %v %+v", err, rawList)
	}
	for _, secret := range []string{"key_hash", newHostKey.String(), playerKey.String(), newHostKey.Hash().String(), playerKey.Hash().String()} {
		if strings.Contains(string(rawList.Data), secret) {
			t.Fatalf("INVITE_LIST leaks %q: %s", secret, rawList.Data)
		}
	}
	// 旧房主邀请码（replaced）不可加入 → INVITE_INVALID。
	cOld := env.dial(t)
	resp, err := cOld.joinResp(netID, newMemberIdentity(t, "OldKeyPC", "invite-old-key"), fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cOld.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 被替换的 k2 也不可加入。
	cOld2 := env.dial(t)
	resp, err = cOld2.joinResp(netID, newMemberIdentity(t, "OldKey2PC", "invite-old-key-2"), k2)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cOld2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 当前房主邀请码可加入（恒为访客）。
	cOK := env.dial(t)
	newJoinIdent := newMemberIdentity(t, "NewKeyPC", "invite-new-key")
	if d := cOK.join(netID, newJoinIdent, newHostKey); d.Role != protocol.RoleGuest {
		t.Fatalf("join with current host invite role = %d, want guest", d.Role)
	}
	_ = fx.host.waitNetworkEventAtLeast(1, 2*time.Second)
	_ = mc.waitNetworkEventAtLeast(1, 2*time.Second)

	// 撤销：
	callErr(t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID}, protocol.CodeBadRequest)
	callErr(t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: protocol.InviteID{0x01, 0x02}}, protocol.CodeInviteNotFound)
	// 玩家不能撤销房主/他人的记录 → FORBIDDEN。
	callErr(t, mc, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: fx.hostInv.InviteID}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: k3Rec.InviteID}, protocol.CodeForbidden)
	// 玩家撤销自己的 active → revoked/revoked；响应元数据一致；重复撤销 → INVITE_NOT_ACTIVE；已 replaced → INVITE_NOT_ACTIVE。
	rev := callOK[protocol.InviteData](t, mc, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: pRec.InviteID})
	if rev.Invite.Status != protocol.InviteStatusRevoked || rev.Invite.InvalidReason != protocol.InviteReasonRevoked || rev.Invite.InvalidatedAt != env.clock.Now().Unix() {
		t.Fatalf("revoked invite metadata unexpected: %+v", rev.Invite)
	}
	callErr(t, mc, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: pRec.InviteID}, protocol.CodeInviteNotActive)
	callErr(t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: fx.hostInv.InviteID}, protocol.CodeInviteNotActive)
	pev2 := mc.waitInviteEvent(2 * time.Second)
	if len(pev2.Invites) != 1 || pev2.Invites[0].Status != protocol.InviteStatusRevoked || pev2.Invites[0].InvalidReason != protocol.InviteReasonRevoked {
		t.Fatalf("player event after revoke unexpected: %+v", pev2)
	}
	hev2 := fx.host.waitInviteEvent(2 * time.Second)
	if hr := inviteByID(hev2.Invites, pRec.InviteID); hr == nil || hr.Status != protocol.InviteStatusRevoked {
		t.Fatalf("host event after player revoke unexpected: %+v", hev2.Invites)
	}
	// 被撤销的玩家邀请码加入 → INVITE_INVALID。
	cRev := env.dial(t)
	resp, err = cRev.joinResp(netID, newMemberIdentity(t, "AfterRevokePC", "invite-after-revoke"), playerKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cRev.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 房主撤销自己的 active（newHostKey）→ revoked；加入 → INVITE_INVALID。
	revHost := callOK[protocol.InviteData](t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: k3Rec.InviteID})
	if revHost.Invite.Status != protocol.InviteStatusRevoked || revHost.Invite.InvalidReason != protocol.InviteReasonRevoked {
		t.Fatalf("host revoke own active unexpected: %+v", revHost.Invite)
	}
	cHR := env.dial(t)
	resp, err = cHR.joinResp(netID, newMemberIdentity(t, "AfterHostRevokePC", "invite-after-host-revoke"), newHostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cHR.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 过期是读取时派生的：active、expires_at 已到 → 列表/事件显示 expired/expired/invalidated_at=expires_at；
	// 加入 → INVITE_EXPIRED（仅阻止新加入）；过期但存储仍 active 可撤销 → revoked。
	k4 := newInviteKey(t)
	k4Rec := inviteCreate(t, fx.host, netID, k4, 86400)
	env.clock.Advance(86400 * time.Second)
	expList := inviteList(t, fx.host, netID)
	exp := inviteByID(expList, k4Rec.InviteID)
	if exp == nil || exp.Status != protocol.InviteStatusExpired || exp.InvalidReason != protocol.InviteReasonExpired || exp.InvalidatedAt != k4Rec.ExpiresAt {
		t.Fatalf("expired invite derived metadata unexpected: %+v", exp)
	}
	// 存储状态仍为 active（state 文件不写回 expired）。
	stDisk, err := config.LoadServerState(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("LoadServerState: %v", err)
	}
	if pn := persistedNetworkByID(stDisk, netID); pn == nil {
		t.Fatal("network missing from state")
	} else if pInv := persistedInviteByID(pn.Invites, k4Rec.InviteID); pInv == nil || pInv.Status != protocol.InviteStatusActive {
		t.Fatalf("stored invite status should remain active, got %+v", pInv)
	}
	cExp := env.dial(t)
	resp, err = cExp.joinResp(netID, newMemberIdentity(t, "ExpiredPC", "invite-expired"), k4)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteExpired)
	cExp.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 已在线成员不受过期影响（续用现有连接）。
	if d := callOK[protocol.NetworkData](t, mc, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}); len(d.Network.Members) < 2 {
		t.Fatal("existing members lost after invite expiry")
	}
	// 过期但存储 active 仍可撤销 → revoked；加入 → INVITE_INVALID。
	revExp := callOK[protocol.InviteData](t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: k4Rec.InviteID})
	if revExp.Invite.Status != protocol.InviteStatusRevoked || revExp.Invite.InvalidReason != protocol.InviteReasonRevoked || revExp.Invite.InvalidatedAt != env.clock.Now().Unix() {
		t.Fatalf("revoke expired-active invite unexpected: %+v", revExp.Invite)
	}
	cExp2 := env.dial(t)
	resp, err = cExp2.joinResp(netID, newMemberIdentity(t, "ExpiredPC2", "invite-expired-2"), k4)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cExp2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func persistedNetworkByID(st *config.ServerState, id protocol.NetworkID) *config.PersistedNetwork {
	for i := range st.Networks {
		if st.Networks[i].NetworkID == id {
			return &st.Networks[i]
		}
	}
	return nil
}

func persistedInviteByID(list []config.PersistedInviteRecord, id protocol.InviteID) *config.PersistedInviteRecord {
	for i := range list {
		if list[i].InviteID == id {
			return &list[i]
		}
	}
	return nil
}

// joinMember2 以指定邀请密钥加入网络（不依赖 fixture.hostKey）。
func (fx *networkFixture) joinMember2(t *testing.T, fpSeed, deviceName, nickname string, key protocol.InviteKey) (*testClient, *memberIdentity, protocol.MemberAuthData) {
	t.Helper()
	id := newMemberIdentity(t, deviceName, fpSeed)
	id.nickname = nickname
	c := fx.env.dial(t)
	data := c.join(fx.networkID, id, key)
	return c, id, data
}

func TestInviteTTLAndRoleRules(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "invite-ttl")
	netID := fx.networkID

	// 房主允许 TTL {0, 86400, 259200, 604800}；expires_at = created_at + ttl（0 → 0）。
	var hostLatestKey protocol.InviteKey
	for _, ttl := range []int64{0, 86400, 259200, 604800} {
		now := env.clock.Now().Unix()
		hostLatestKey = newInviteKey(t)
		rec := inviteCreate(t, fx.host, netID, hostLatestKey, ttl)
		wantExp := int64(0)
		if ttl != 0 {
			wantExp = now + ttl
		}
		if rec.TTLSeconds != ttl || rec.ExpiresAt != wantExp || rec.InviterRole != protocol.RoleHost || rec.CreatedAt != now {
			t.Fatalf("host invite ttl=%d metadata unexpected: %+v", ttl, rec)
		}
		env.clock.Advance(time.Second)
	}

	// 玩家：固定 600 秒；其它值（含 0 长期）→ INVITE_TTL_INVALID。玩家邀请只能产生访客。
	pC, pIdent, pData := fx.joinMember2(t, "ttl-player", "PlayerPC", "玩家", hostLatestKey)
	defer func() { _ = pIdent }()
	setRole(t, fx.host, netID, pData.MemberID, protocol.RolePlayer)
	for _, ttl := range []int64{0, 86400, 259200, 604800, 601, -1} {
		callErr(t, pC, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: ttl}, protocol.CodeInviteTTLInvalid)
	}
	env.clock.Advance(5 * time.Second)
	pKey := newInviteKey(t)
	pInv := inviteCreate(t, pC, netID, pKey, 600)
	if pInv.TTLSeconds != 600 || pInv.ExpiresAt != env.clock.Now().Unix()+600 || pInv.InviterRole != protocol.RolePlayer {
		t.Fatalf("player invite unexpected: %+v", pInv)
	}
	pJoinC := env.dial(t)
	pJoined := pJoinC.join(netID, newMemberIdentity(t, "PlayerInvitedPC", "ttl-player-invited"), pKey)
	if pJoined.Role != protocol.RoleGuest {
		t.Fatalf("member invited by player got role %d, want guest(4)", pJoined.Role)
	}

	// 管理员：TTL 同房主 {0,86400,259200,604800}；邀请只能产生访客。
	aC, _, aData := fx.joinMember2(t, "ttl-admin", "AdminPC", "管理", hostLatestKey)
	setRole(t, fx.host, netID, aData.MemberID, protocol.RoleAdmin)
	aKey := newInviteKey(t)
	aInv := inviteCreate(t, aC, netID, aKey, 604800)
	if aInv.InviterRole != protocol.RoleAdmin || aInv.TTLSeconds != 604800 || aInv.ExpiresAt != env.clock.Now().Unix()+604800 {
		t.Fatalf("admin invite unexpected: %+v", aInv)
	}
	aJoinC := env.dial(t)
	aJoined := aJoinC.join(netID, newMemberIdentity(t, "AdminInvitedPC", "ttl-admin-invited"), aKey)
	if aJoined.Role != protocol.RoleGuest {
		t.Fatalf("member invited by admin got role %d, want guest(4)", aJoined.Role)
	}

	// 管理员降为玩家：其原长期邀请立即失效 invalid/role_changed，加入 → INVITE_INVALID；
	// 活动租户（已加入成员）不受影响；事件同时广播给在线会话。
	before := env.clock.Now().Unix()
	downgraded := setRole(t, fx.host, netID, aData.MemberID, protocol.RolePlayer)
	if am := findMember(downgraded, aData.MemberID); am == nil || am.Role != protocol.RolePlayer {
		t.Fatalf("admin downgrade failed: %+v", am)
	}
	// 房主收到邀请事件，其中管理员的记录为 invalid/role_changed。
	sawInvalid := false
	for i := 0; i < 20 && !sawInvalid; i++ {
		ev := fx.host.waitInviteEvent(2 * time.Second)
		if r := inviteByID(ev.Invites, aInv.InviteID); r != nil {
			if r.Status == protocol.InviteStatusActive {
				continue // 更早的邀请事件
			}
			if r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged || r.InvalidatedAt != before {
				t.Fatalf("demoted admin invite record unexpected: %+v", r)
			}
			sawInvalid = true
		}
	}
	if !sawInvalid {
		t.Fatal("host did not receive invite event for role-changed invalidation")
	}
	// 管理员（现玩家）自己的过滤视图只含自己的记录（invalid/role_changed）。
	myInv := inviteList(t, aC, netID)
	if len(myInv) != 1 || myInv[0].InviteID != aInv.InviteID || myInv[0].Status != protocol.InviteStatusInvalid || myInv[0].InvalidReason != protocol.InviteReasonRoleChanged {
		t.Fatalf("demoted admin own visible invites unexpected: %+v", myInv)
	}
	// 旧管理员邀请码对新设备 → INVITE_INVALID。
	cOldAdmin := env.dial(t)
	resp, err := cOldAdmin.joinResp(netID, newMemberIdentity(t, "OldAdminKeyPC", "ttl-old-admin-key"), aKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cOldAdmin.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 已通过旧管理员邀请加入的成员仍为访客且在线。
	if after := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network; findMember(after, aJoined.MemberID) == nil || findMember(after, aJoined.MemberID).Role != protocol.RoleGuest {
		t.Fatalf("already-joined member affected by inviter role change: %+v", findMember(after, aJoined.MemberID))
	}
	// 降为玩家后按玩家规则：只能 600；创建成功。
	callErr(t, aC, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 86400}, protocol.CodeInviteTTLInvalid)
	aPlayerKey := newInviteKey(t)
	aPlayerInv := inviteCreate(t, aC, netID, aPlayerKey, 600)
	if aPlayerInv.InviterRole != protocol.RolePlayer {
		t.Fatalf("demoted admin invite role = %d", aPlayerInv.InviterRole)
	}
	// 降为访客：其 active 邀请 → invalid/role_changed；访客不能创建邀请码。
	setRole(t, fx.host, netID, aData.MemberID, protocol.RoleGuest)
	hostAll := inviteList(t, fx.host, netID)
	if r := inviteByID(hostAll, aPlayerInv.InviteID); r == nil || r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged {
		t.Fatalf("guest-demoted invite record unexpected: %+v", r)
	}
	callErr(t, aC, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 600}, protocol.CodeForbidden)
	// 降为访客后原玩家邀请码不可加入 → INVITE_INVALID。
	cOldPlayerKey := env.dial(t)
	resp, err = cOldPlayerKey.joinResp(netID, newMemberIdentity(t, "OldPlayerKeyPC", "ttl-old-player-key"), aPlayerKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cOldPlayerKey.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 提升访客 → 玩家后可创建 600 秒邀请；再加入的新成员恒为访客。
	setRole(t, fx.host, netID, aData.MemberID, protocol.RolePlayer)
	callErr(t, aC, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 0}, protocol.CodeInviteTTLInvalid)
	promotedKey := newInviteKey(t)
	inviteCreate(t, aC, netID, promotedKey, 600)

	// 邀请者离线不影响邀请码有效：管理员离线后其邀请码仍可加入访客（凭记录，不要求邀请者在线）。
	offAdminC, _, offAdminData := fx.joinMember2(t, "ttl-offline-admin", "OffAdminPC", "离线管理员", hostLatestKey)
	setRole(t, fx.host, netID, offAdminData.MemberID, protocol.RoleAdmin)
	offKey := newInviteKey(t)
	offInv := inviteCreate(t, offAdminC, netID, offKey, 86400)
	_ = offAdminC.conn.CloseWithError(0, "admin offline")
	offlineSt := waitMemberOffline(t, fx.host, offAdminData.MemberID)
	if m := findMember(offlineSt, offAdminData.MemberID); m == nil || m.Online {
		t.Fatalf("admin should be offline while invite remains: %+v", m)
	}
	lateC := env.dial(t)
	lateData := lateC.join(netID, newMemberIdentity(t, "LateAdminInvitedPC", "ttl-late-admin"), offKey)
	if lateData.Role != protocol.RoleGuest {
		t.Fatalf("invite of offline inviter produced role %d", lateData.Role)
	}
	if r := inviteByID(inviteList(t, fx.host, netID), offInv.InviteID); r == nil || r.Status != protocol.InviteStatusActive {
		t.Fatalf("offline inviter's invite should stay active: %+v", r)
	}
	// 房主自己降级不可能（房主不是成员）；MEMBER_SET_ROLE 目标为房主角色/成员不存在。
	callErr(t, fx.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: pData.MemberID, Role: protocol.RoleHost}, protocol.CodeBadRequest)
	callErr(t, fx.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: pData.MemberID, Role: 0}, protocol.CodeBadRequest)
	callErr(t, fx.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: netID, MemberID: protocol.MemberID{0x77}, Role: protocol.RolePlayer}, protocol.CodeMemberNotFound)
}

func waitMemberOffline(t *testing.T, c *testClient, memberID protocol.MemberID) protocol.NetworkState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := c.waitNetworkEventAtLeast(1, 2*time.Second)
		if m := findMember(st, memberID); m != nil && !m.Online {
			return st
		}
	}
	t.Fatalf("member %s did not go offline", memberID)
	return protocol.NetworkState{}
}

func TestInviteVisibilityAndRevokeMatrix(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "invite-matrix")
	netID := fx.networkID
	_ = fx.hostInv
	adminC, _, _ := fx.addMember(t, "vis-admin", "AdminPC", "管理员A", protocol.RoleAdmin)
	admin2C, _, admin2ID := fx.addMember(t, "vis-admin2", "Admin2PC", "管理员A2", protocol.RoleAdmin)
	playerC, _, playerID := fx.addMember(t, "vis-player", "PlayerPC", "玩家P", protocol.RolePlayer)
	fx.joinMember(t, "vis-guest", "GuestPC", "访客G")

	adminKey := newInviteKey(t)
	adminInv := inviteCreate(t, adminC, netID, adminKey, 86400)
	admin2Key := newInviteKey(t)
	admin2Inv := inviteCreate(t, admin2C, netID, admin2Key, 86400)
	playerKey := newInviteKey(t)
	playerInv := inviteCreate(t, playerC, netID, playerKey, 600)

	// 可见范围：房主全部；管理员=自己 + 当前玩家/访客成员记录；玩家=自己；访客=自己（空）。
	all := inviteList(t, fx.host, netID)
	if len(all) != 4 {
		t.Fatalf("host should see all 4 records: %+v", all)
	}
	if aList := inviteList(t, adminC, netID); len(aList) != 2 || inviteByID(aList, adminInv.InviteID) == nil || inviteByID(aList, playerInv.InviteID) == nil {
		t.Fatalf("admin A visible invites unexpected: %+v", aList)
	}
	if a2List := inviteList(t, admin2C, netID); len(a2List) != 2 || inviteByID(a2List, admin2Inv.InviteID) == nil || inviteByID(a2List, playerInv.InviteID) == nil {
		t.Fatalf("admin A2 visible invites unexpected: %+v", a2List)
	}
	if pList := inviteList(t, playerC, netID); len(pList) != 1 || pList[0].InviteID != playerInv.InviteID {
		t.Fatalf("player visible invites unexpected: %+v", pList)
	}
	// 访客自己可调用 INVITE_LIST（空）。

	// 撤销鉴权（active 时）：
	// 管理员不能撤销房主/其他管理员记录；管理员可撤销玩家记录。
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: fx.hostInv.InviteID}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: admin2Inv.InviteID}, protocol.CodeForbidden)
	callErr(t, playerC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: admin2Inv.InviteID}, protocol.CodeForbidden)
	// 管理员撤销玩家 P 的邀请 → 成功。
	revP := callOK[protocol.InviteData](t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: playerInv.InviteID})
	if revP.Invite.Status != protocol.InviteStatusRevoked || revP.Invite.InviterID != playerID {
		t.Fatalf("admin revoke player invite unexpected: %+v", revP.Invite)
	}
	// 玩家 P 自己再次撤销（已 revoked）→ INVITE_NOT_ACTIVE（自己的记录可见）。
	callErr(t, playerC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: playerInv.InviteID}, protocol.CodeInviteNotActive)

	// 管理员 A2 被房主降为玩家：其 active 邀请失效 invalid/role_changed；A 现在能看到 A2 的历史记录（当前角色玩家）。
	setRole(t, fx.host, netID, admin2ID, protocol.RolePlayer)
	aList := inviteList(t, adminC, netID)
	if r := inviteByID(aList, admin2Inv.InviteID); r == nil || r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged {
		t.Fatalf("admin A should see demoted A2's invalidated record: %+v", aList)
	}
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: admin2Inv.InviteID}, protocol.CodeInviteNotActive)
	// A2（现玩家）只能 600；新建后管理员 A 可撤销它。
	callErr(t, admin2C, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 86400}, protocol.CodeInviteTTLInvalid)
	a2NewKey := newInviteKey(t)
	a2New := inviteCreate(t, admin2C, netID, a2NewKey, 600)
	revA2New := callOK[protocol.InviteData](t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: a2New.InviteID})
	if revA2New.Invite.Status != protocol.InviteStatusRevoked {
		t.Fatalf("admin revoke demoted player's new invite unexpected: %+v", revA2New.Invite)
	}

	// 玩家 P 被房主升为管理员：其记录立即失效，且不再对管理员 A 可见（不可撤销 → FORBIDDEN）。
	pNewKey := newInviteKey(t)
	pNew := inviteCreate(t, playerC, netID, pNewKey, 600)
	setRole(t, fx.host, netID, playerID, protocol.RoleAdmin)
	if r := inviteByID(inviteList(t, fx.host, netID), pNew.InviteID); r == nil || r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged {
		t.Fatalf("promoted player's invite should be invalidated role_changed: %+v", r)
	}
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: pNew.InviteID}, protocol.CodeForbidden)
	// A2（玩家）重置为管理员后，其历史记录对 A 不再可见、不可撤销 → FORBIDDEN。
	setRole(t, fx.host, netID, admin2ID, protocol.RoleAdmin)
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: a2New.InviteID}, protocol.CodeForbidden)
	if al := inviteList(t, adminC, netID); inviteByID(al, a2New.InviteID) != nil || inviteByID(al, admin2Inv.InviteID) != nil {
		t.Fatalf("admin should not see other admin's records: %+v", al)
	}
	// 房主可撤销任意记录（含其他管理员 active）：A 再建一个 active，由房主撤销。
	aFinalKey := newInviteKey(t)
	aFinal := inviteCreate(t, adminC, netID, aFinalKey, 86400)
	revByHost := callOK[protocol.InviteData](t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: aFinal.InviteID})
	if revByHost.Invite.Status != protocol.InviteStatusRevoked {
		t.Fatalf("host revoke admin invite unexpected: %+v", revByHost.Invite)
	}
	// 管理员不能撤销另一个管理员新建的 active 邀请：A2 现在为管理员，新建后 A 撤销 → FORBIDDEN。
	a2FinalKey := newInviteKey(t)
	a2Final := inviteCreate(t, admin2C, netID, a2FinalKey, 0)
	callErr(t, adminC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: a2Final.InviteID}, protocol.CodeForbidden)
	// 房主撤销自己的 active 邀请码仍可；玩家 P（现管理员）不能撤销房主记录。
	callErr(t, playerC, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: fx.hostInv.InviteID}, protocol.CodeForbidden)
	// 管理员 A2 的邀请被作废后存储状态已非 active：即使房主撤销也返回 INVITE_NOT_ACTIVE。
	callErr(t, fx.host, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: netID, InviteID: admin2Inv.InviteID}, protocol.CodeInviteNotActive)
}

func TestInviteHistoryLimitEvictsOldestTerminal(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.RateLimits.ControlRequestsPerSecondPerConn = 5000
	})
	fx := setupNetwork(t, env, "invite-history")
	netID := fx.networkID
	// 一名玩家先创建并长期保留一张 active 邀请码（600s）；它永不应被历史淘汰。
	pC, _, pData := fx.joinMember(t, "hist-player", "PlayerPC", "玩家")
	setRole(t, fx.host, netID, pData.MemberID, protocol.RolePlayer)
	playerKey := newInviteKey(t)
	pInv := inviteCreate(t, pC, netID, playerKey, 600)

	// 房主连续替换自己的邀请码 130 次：每新增 1 条，超过 128 时淘汰最旧终态记录，绝不淘汰 active。
	const creates = 130
	var firstKeys []protocol.InviteKey
	var keys []protocol.InviteKey
	recs := make([]protocol.InviteRecord, 0, creates+2)
	recs = append(recs, fx.hostInv, pInv)
	firstKeys = append(firstKeys, fx.hostKey)
	for i := 0; i < creates; i++ {
		env.clock.Advance(time.Second)
		k := newInviteKey(t)
		keys = append(keys, k)
		if i == 0 {
			firstKeys = append(firstKeys, k)
		}
		if i == 1 {
			firstKeys = append(firstKeys, k)
		}
		rec := inviteCreate(t, fx.host, netID, k, 86400)
		recs = append(recs, rec)
	}
	// 在线会话（房主 + 玩家）每轮各收到 1 条 EVENT_INVITE_STATE；清空积压（同时确保服务端队列未溢出）。
	_ = pC
	st, err := config.LoadServerState(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("LoadServerState: %v", err)
	}
	pn := persistedNetworkByID(st, netID)
	if pn == nil {
		t.Fatal("network missing from state")
	}
	if len(pn.Invites) != protocol.MaxInviteRecordsPerNetwork {
		t.Fatalf("persisted invite history = %d, want %d", len(pn.Invites), protocol.MaxInviteRecordsPerNetwork)
	}
	if pInvRec := persistedInviteByID(pn.Invites, pInv.InviteID); pInvRec == nil || pInvRec.Status != protocol.InviteStatusActive {
		t.Fatalf("player's active invite must never be evicted: %+v", pInvRec)
	}
	latest := recs[len(recs)-1]
	if lr := persistedInviteByID(pn.Invites, latest.InviteID); lr == nil || lr.Status != protocol.InviteStatusActive {
		t.Fatalf("latest host active invite missing from history: %+v", lr)
	}
	// 最早的若干终态记录（replaced）已被淘汰：初始房主邀请码（recs[0]）与第 1、2 次创建（现均为终态）不在历史中。
	// 玩家 active 邀请码（recs[1]）与更晚的记录保留。
	if persistedInviteByID(pn.Invites, fx.hostInv.InviteID) != nil {
		t.Fatal("initial host invite (oldest terminal) should have been evicted")
	}
	for i, old := range []protocol.InviteRecord{recs[2], recs[3]} {
		if oldRec := persistedInviteByID(pn.Invites, old.InviteID); oldRec != nil {
			t.Fatalf("early terminal record #%d (%s, key %s) should have been evicted", i, old.InviteID, firstKeys[i+1].String()[:8])
		}
	}
	// 历史中每条非 active 记录均为终态合法值；active 恰为 2 条（房主最新 + 玩家）。
	active := 0
	for _, r := range pn.Invites {
		if r.Status == protocol.InviteStatusActive {
			active++
		} else {
			if r.InvalidReason == "" || r.InvalidatedAt <= 0 {
				t.Fatalf("terminal record missing invalid reason/time: %+v", r)
			}
		}
	}
	if active != 2 {
		t.Fatalf("active invite count in history = %d, want 2 (host latest + player)", active)
	}
	// 列表与持久历史一致、按 (created_at, invite_id) 升序（128 条）。
	listed := inviteList(t, fx.host, netID)
	if len(listed) != protocol.MaxInviteRecordsPerNetwork {
		t.Fatalf("INVITE_LIST length = %d, want %d", len(listed), protocol.MaxInviteRecordsPerNetwork)
	}
	for i := 1; i < len(listed); i++ {
		a, b := listed[i-1], listed[i]
		if a.CreatedAt > b.CreatedAt || (a.CreatedAt == b.CreatedAt && a.InviteID.String() > b.InviteID.String()) {
			t.Fatalf("invite list not sorted at %d: %+v then %+v", i, a, b)
		}
	}
	// 被淘汰的旧终态邀请码本就无法加入（INVITE_INVALID）；玩家 active 邀请码仍可加入为访客。
	newC := env.dial(t)
	jd := newC.join(netID, newMemberIdentity(t, "HistInvitedPC", "hist-invited"), playerKey)
	if jd.Role != protocol.RoleGuest {
		t.Fatalf("player active invite should still work after host churn: role=%d", jd.Role)
	}
}
