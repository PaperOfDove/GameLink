package server

import (
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// waitMemberOnline 等待一个成员在线状态为 online 的网络快照事件。
func waitMemberOnline(t *testing.T, c *testClient, memberID protocol.MemberID, online bool) protocol.NetworkState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := c.waitNetworkEventAtLeast(1, 2*time.Second)
		if m := findMember(st, memberID); m != nil && m.Online == online {
			return st
		}
	}
	t.Fatalf("did not observe member %s online=%v", memberID, online)
	return protocol.NetworkState{}
}

func TestMemberJoinBecomesGuestAndResume(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "member-net")
	now := env.clock.Now().Unix()

	mc, ident, data := fx.joinMember(t, "member-1", "小明的电脑", "  小明  ")
	if data.MemberID.IsZero() {
		t.Fatal("join returned zero member_id")
	}
	if data.Role != protocol.RoleGuest {
		t.Fatalf("joined role = %d, want 4 (guest) regardless of inviter", data.Role)
	}
	st := data.Network
	if st.Revision != 2 {
		t.Fatalf("revision after join = %d, want 2 (create=1, join=2)", st.Revision)
	}
	m := findMember(st, data.MemberID)
	if m == nil || m.Role != protocol.RoleGuest || !m.Online || m.Nickname != "小明" || m.DeviceName != "小明的电脑" || m.JoinedAt != now || m.LastSeenAt != now {
		t.Fatalf("joined member in snapshot unexpected: %+v", m)
	}
	// 房主收到广播事件（与响应相同 revision 的完整快照）。
	ev := fx.host.waitNetworkEventAtLeast(2, 2*time.Second)
	if ev.Revision < 2 || findMember(ev, data.MemberID) == nil {
		t.Fatalf("host event after join unexpected: %+v", ev)
	}

	// 访客默认无邀请/建隧道权限，但可读取网络与邀请列表（过滤后仅自己的，空）。
	callErr(t, mc, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: fx.networkID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 600}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: fx.networkID, ServiceID: newServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 1}, protocol.CodeForbidden)
	if list := inviteList(t, mc, fx.networkID); len(list) != 0 {
		t.Fatalf("guest should see no invites, got %+v", list)
	}
	if got := callOK[protocol.NetworkData](t, mc, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network; got.Revision < 2 {
		t.Fatalf("member NETWORK_GET revision = %d", got.Revision)
	}

	// 成员断线：记录保留 offline，last_seen 更新，revision++ 广播。
	env.clock.Advance(10 * time.Second)
	_ = mc.conn.CloseWithError(0, "member offline")
	off := waitMemberOnline(t, fx.host, data.MemberID, false)
	if om := findMember(off, data.MemberID); om == nil || om.LastSeenAt != now+10 || om.Role != protocol.RoleGuest {
		t.Fatalf("offline member record unexpected: %+v", om)
	}
	// 离线期间访客邀请码（若其曾为玩家/管理员）不影响；此处仅确认成员记录保留。
	// MEMBER_RESUME：设备签名 + 指纹一致 + 未封禁 → 角色恢复为当前角色（访客），last_seen 更新、revision++、广播。
	env.clock.Advance(5 * time.Second)
	mc2 := env.dial(t)
	resumed := mc2.resume(fx.networkID, data.MemberID, ident.seed, ident.fingerprint)
	if resumed.MemberID != data.MemberID || resumed.Role != protocol.RoleGuest {
		t.Fatalf("resume result unexpected: %+v", resumed)
	}
	if rm := findMember(resumed.Network, data.MemberID); rm == nil || !rm.Online || rm.LastSeenAt != now+15 || resumed.Network.Revision <= off.Revision {
		t.Fatalf("resume snapshot unexpected: member=%+v rev=%d (prev %d)", rm, resumed.Network.Revision, off.Revision)
	}
	if ev := fx.host.waitNetworkEventAtLeast(resumed.Network.Revision, 2*time.Second); findMember(ev, data.MemberID) == nil || !findMember(ev, data.MemberID).Online {
		t.Fatalf("host did not receive member-online snapshot: %+v", ev)
	}

	// MEMBER_RESUME 失败路径（新连接各自独立）：
	// 1) 指纹不一致（本地硬件指纹变化不会自动关联旧成员）→ FINGERPRINT_MISMATCH + AuthFailed 关闭。
	cBadFP := env.dial(t)
	resp, err := cBadFP.resumeResp(fx.networkID, data.MemberID, ident.seed, newFingerprint(t, "other-device"))
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeFingerprintMismatch)
	cBadFP.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 2) 设备私钥签名错误 → UNAUTHORIZED。
	otherSeed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	cBadSig := env.dial(t)
	resp, err = cBadSig.resumeResp(fx.networkID, data.MemberID, otherSeed, ident.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeUnauthorized)
	cBadSig.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 3) 成员不存在 → MEMBER_NOT_FOUND。
	cMissing := env.dial(t)
	resp, err = cMissing.resumeResp(fx.networkID, protocol.MemberID{0xde, 0xad}, ident.seed, ident.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeMemberNotFound)
	cMissing.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 4) 网络不存在 → NETWORK_NOT_FOUND。
	cNoNet := env.dial(t)
	resp, err = cNoNet.resumeResp(newNetworkID(t), data.MemberID, ident.seed, ident.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeNetworkNotFound)
	cNoNet.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 5) 绑定指纹不符优先于签名校验（不同签名+不同指纹 → FINGERPRINT_MISMATCH）。
	cBadBoth := env.dial(t)
	resp, err = cBadBoth.resumeResp(fx.networkID, data.MemberID, otherSeed, newFingerprint(t, "third-device"))
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeFingerprintMismatch)
	cBadBoth.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 接管：同一成员身份在另一连接 MEMBER_RESUME → 旧连接 EVENT_GOING_AWAY{replaced} + ConnErrGoingAway；
	// 新连接成为所有者绑定，成员保持在线；时钟推进使 last_seen 变化 → revision++ 并广播。
	env.clock.Advance(7 * time.Second)
	mc3 := env.dial(t)
	beforeTakeoverRev := callOK[protocol.NetworkData](t, mc2, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network.Revision
	took := mc3.resume(fx.networkID, data.MemberID, ident.seed, ident.fingerprint)
	if took.Role != protocol.RoleGuest || !findMember(took.Network, data.MemberID).Online || took.Network.Revision != beforeTakeoverRev+1 {
		t.Fatalf("takeover resume snapshot unexpected: rev=%d (prev %d), member=%+v", took.Network.Revision, beforeTakeoverRev, findMember(took.Network, data.MemberID))
	}
	f := mc2.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
	var ga protocol.GoingAwayEvent
	if err := protocol.DecodePayload(f, &ga); err != nil || ga.Reason != "replaced" {
		t.Fatalf("old connection going away event unexpected: %+v err=%v", ga, err)
	}
	mc2.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	// 旧连接关闭后不得把成员置为离线：新连接视角成员仍在线，且房主收到的是接管快照。
	time.Sleep(50 * time.Millisecond)
	after := callOK[protocol.NetworkData](t, mc3, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network
	if am := findMember(after, data.MemberID); am == nil || !am.Online || am.LastSeenAt != took.Network.UpdatedAt {
		t.Fatalf("member state after old connection closed unexpected: %+v", am)
	}
	hev := fx.host.waitNetworkEventAtLeast(took.Network.Revision, 2*time.Second)
	if hm := findMember(hev, data.MemberID); hm == nil || !hm.Online {
		t.Fatalf("host did not see member online after takeover: %+v", hev)
	}
}

func TestMemberJoinValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "join-validation")
	netID := fx.networkID

	// 字段缺失/零值 → BAD_REQUEST，不关闭连接、不创建成员；同一连接随后可成功加入。
	c := env.dial(t)
	c.hello()
	id := newMemberIdentity(t, "PC-ok", "join-ok")
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: netID, InviteKey: fx.hostKey, DevicePublicKey: id.pub, DeviceName: "PC"}, protocol.CodeBadRequest)           // 缺指纹
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: netID, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "PC"}, protocol.CodeBadRequest) // 缺邀请密钥
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: netID, InviteKey: fx.hostKey, FingerprintHash: id.fingerprint, DeviceName: "PC"}, protocol.CodeBadRequest)   // 缺设备公钥
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: protocol.NetworkID{}, InviteKey: fx.hostKey, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "PC"}, protocol.CodeBadRequest)
	ok := callOK[protocol.MemberAuthData](t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: netID, InviteKey: fx.hostKey, DevicePublicKey: id.pub, FingerprintHash: id.fingerprint, DeviceName: "PC-ok"})
	if ok.Role != protocol.RoleGuest {
		t.Fatalf("role = %d", ok.Role)
	}

	// 网络不存在 → NETWORK_NOT_FOUND，随后以 ConnErrAuthFailed 关闭。
	id2 := newMemberIdentity(t, "PC-nonet", "join-nonet")
	c2 := env.dial(t)
	resp, err := c2.joinResp(newNetworkID(t), id2, fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeNetworkNotFound)
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 错误邀请密钥（未创建）→ INVITE_INVALID + 关闭。
	id3 := newMemberIdentity(t, "PC-badkey", "join-badkey")
	c3 := env.dial(t)
	resp, err = c3.joinResp(netID, id3, newInviteKey(t))
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	c3.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 同网络相同指纹只能绑定一个成员：即使换设备种子、换新邀请码、旧成员离线也拒绝 FINGERPRINT_IN_USE。
	fxKey := newInviteKey(t)
	inviteCreate(t, fx.host, netID, fxKey, 0)
	_ = c.conn.CloseWithError(0, "offline first member")
	waitMemberOnline(t, fx.host, ok.MemberID, false)
	dup := &memberIdentity{seed: mustSeed(t), pub: protocol.PublicKey{}, fingerprint: id.fingerprint, name: "PC-dup"}
	dup.pub = dup.seed.PublicKey()
	c4 := env.dial(t)
	resp, err = c4.joinResp(netID, dup, fxKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeFingerprintInUse)
	c4.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 相同指纹可在不同网络各自拥有独立成员身份。
	host2 := newHostClient(t, env)
	net2 := newNetworkID(t)
	createNetwork(t, host2, net2, "other-net", "Host2", "")
	key2 := newInviteKey(t)
	inviteCreate(t, host2, net2, key2, 86400)
	c5 := env.dial(t)
	joined2 := c5.join(net2, dup, key2)
	if joined2.Role != protocol.RoleGuest || joined2.MemberID == ok.MemberID {
		t.Fatalf("same fingerprint in another network should be independent: %+v", joined2)
	}

	// 成员自加入起角色恒为访客：管理员/玩家的邀请码加入仍是访客（由邀请规则测试覆盖）。
}

func mustSeed(t *testing.T) protocol.DeviceSeed {
	t.Helper()
	s, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatalf("GenerateDeviceSeed: %v", err)
	}
	return s
}

func TestMemberKickBansFingerprintAndCleansUp(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "kick-net")
	netID := fx.networkID
	adminC, _, adminID := fx.addMember(t, "kick-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	playerIdent := newMemberIdentity(t, "PlayerPC", "kick-player")
	playerIdent.nickname = "玩家"
	invitedByPlayer := newMemberIdentity(t, "InvitedPC", "kick-invited")
	// 玩家先作为访客加入，再由管理员升为玩家。
	invP := newInviteKey(t)
	// 访客不能创建邀请码；先升玩家。
	playerC := env.dial(t)
	pdata := playerC.join(netID, playerIdent, fx.hostKey)
	setRole(t, fx.host, netID, pdata.MemberID, protocol.RolePlayer)
	inviteCreate(t, playerC, netID, invP, protocol.InviteTTLPlayerSeconds)
	// 另一名成员通过玩家的邀请码加入（初始访客），稍后不应受玩家被踢影响。
	invitedC := env.dial(t)
	idata := invitedC.join(netID, invitedByPlayer, invP)
	if idata.Role != protocol.RoleGuest {
		t.Fatalf("invited member role = %d, want guest", idata.Role)
	}
	guestC, _, guestData := fx.joinMember(t, "kick-guest", "GuestPC", "访客")
	guestID := guestData.MemberID
	// 玩家创建两条隧道。
	pSvc1, pSvc2 := newServiceID(t), newServiceID(t)
	tunnelCreate(t, playerC, netID, pSvc1, "p-one", "tcp", 1101, 2101)
	tunnelCreate(t, playerC, netID, pSvc2, "p-two", "udp", 1102, 2102)

	// 管理员不能踢管理员/房主；玩家/访客不能踢任何人。
	adminIdent := newMemberIdentity(t, "Admin2PC", "kick-admin2")
	admin2C := env.dial(t)
	a2 := admin2C.join(netID, adminIdent, fx.hostKey)
	setRole(t, fx.host, netID, a2.MemberID, protocol.RoleAdmin)
	callErr(t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: a2.MemberID}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: adminID}, protocol.CodeForbidden) // 自己（管理员）
	callErr(t, playerC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: a2.MemberID}, protocol.CodeForbidden)
	callErr(t, guestC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: pdata.MemberID}, protocol.CodeForbidden)
	callErr(t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: protocol.MemberID{}}, protocol.CodeBadRequest)
	callErr(t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: protocol.MemberID{0xaa}}, protocol.CodeMemberNotFound)
	// 管理员可踢访客（稍后由房主再验证管理员被踢）。

	// 清空房主积压事件，然后管理员踢玩家。
	preKick := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	kickResp := callOK[protocol.NetworkData](t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: pdata.MemberID})
	kickSt := kickResp.Network
	if findMember(kickSt, pdata.MemberID) != nil {
		t.Fatalf("kicked member still present: %+v", kickSt.Members)
	}
	if findTunnel(kickSt, pSvc1) != nil || findTunnel(kickSt, pSvc2) != nil {
		t.Fatalf("kicked member's tunnels still present: %+v", kickSt.Tunnels)
	}
	if kickSt.Revision != preKick.Revision+1 {
		t.Fatalf("revision after kick = %d, want %d", kickSt.Revision, preKick.Revision+1)
	}
	if findMember(kickSt, idata.MemberID) == nil || findMember(kickSt, a2.MemberID) == nil || findMember(kickSt, guestID) == nil {
		t.Fatalf("kick removed unrelated members: %+v", kickSt.Members)
	}
	// 被踢在线连接：EVENT_KICKED{network_id, member_id, reason:"kicked"} 后以 ConnErrKicked 关闭。
	kf := playerC.waitEvent(protocol.TypeEventKicked, 3*time.Second)
	var kev protocol.KickedEvent
	if err := protocol.DecodePayload(kf, &kev); err != nil {
		t.Fatalf("decode kicked event: %v", err)
	}
	if kev.NetworkID != netID || kev.MemberID != pdata.MemberID || kev.Reason != "kicked" {
		t.Fatalf("kicked event payload = %+v", kev)
	}
	playerC.waitClosed(protocol.ConnErrKicked, 3*time.Second)
	// 其余在线会话收到更新快照；被踢成员不再收到任何事件。
	hev := fx.host.waitNetworkEventAtLeast(kickSt.Revision, 2*time.Second)
	if findMember(hev, pdata.MemberID) != nil {
		t.Fatalf("host snapshot still has kicked member")
	}
	gev := guestC.waitNetworkEventAtLeast(kickSt.Revision, 2*time.Second)
	if findMember(gev, pdata.MemberID) != nil {
		t.Fatalf("guest snapshot still has kicked member")
	}
	// 通过玩家邀请加入的成员不受影响：仍是访客且在线。
	if m := findMember(kickSt, idata.MemberID); m == nil || m.Role != protocol.RoleGuest {
		t.Fatalf("member invited by kicked player should remain guest: %+v", m)
	}

	// 邀请失效：玩家作为邀请者的 active 邀请 → invalid/inviter_removed，仅房主可见该历史记录。
	hostInvites := inviteList(t, fx.host, netID)
	var pInv *protocol.InviteRecord
	for i := range hostInvites {
		if hostInvites[i].InviterType == protocol.OwnerTypeMember && hostInvites[i].InviterID == pdata.MemberID {
			pInv = &hostInvites[i]
		}
	}
	if pInv == nil || pInv.Status != protocol.InviteStatusInvalid || pInv.InvalidReason != protocol.InviteReasonInviterRemoved || pInv.InvalidatedAt != env.clock.Now().Unix() {
		t.Fatalf("kicked player's invite record unexpected: %+v", pInv)
	}
	for _, inv := range inviteList(t, adminC, netID) {
		if inv.InviterID == pdata.MemberID {
			t.Fatalf("admin should not see kicked player's historical invite: %+v", inv)
		}
	}
	// 玩家的旧邀请码对新设备 → INVITE_INVALID；对被踢指纹 → DEVICE_BANNED（拉黑优先）。
	fresh := newMemberIdentity(t, "FreshPC", "kick-fresh")
	cNew := env.dial(t)
	resp, err := cNew.joinResp(netID, fresh, invP)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cNew.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 被踢设备的指纹即使持有新邀请码也 DEVICE_BANNED。
	newHostKey := newInviteKey(t)
	inviteCreate(t, fx.host, netID, newHostKey, 0)
	kickedJoin := env.dial(t)
	resp, err = kickedJoin.joinResp(netID, playerIdent, newHostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	kickedJoin.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 被踢设备的 MEMBER_RESUME → DEVICE_BANNED（即使成员记录已删）。
	kickedResume := env.dial(t)
	resp, err = kickedResume.resumeResp(netID, pdata.MemberID, playerIdent.seed, playerIdent.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	kickedResume.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 同一指纹换新设备种子 + 新邀请码仍被拒（指纹绑定与设备种子无关）。
	otherKicked := &memberIdentity{seed: mustSeed(t), pub: protocol.PublicKey{}, fingerprint: playerIdent.fingerprint, name: "OtherSeedPC"}
	otherKicked.pub = otherKicked.seed.PublicKey()
	kickedAgain := env.dial(t)
	resp, err = kickedAgain.joinResp(netID, otherKicked, newHostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	kickedAgain.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 状态文件已保存封禁指纹、成员删除、隧道/邀请清理；重启后封禁仍生效。
	stOnDisk, err := config.LoadServerState(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("LoadServerState: %v", err)
	}
	var pn *config.PersistedNetwork
	for i := range stOnDisk.Networks {
		if stOnDisk.Networks[i].NetworkID == netID {
			pn = &stOnDisk.Networks[i]
		}
	}
	if pn == nil {
		t.Fatal("network missing from state")
	}
	if len(pn.BannedFingerprints) != 1 || pn.BannedFingerprints[0].FingerprintHash != playerIdent.fingerprint || pn.BannedFingerprints[0].FormerMemberID != pdata.MemberID || pn.BannedFingerprints[0].Reason != "kicked" {
		t.Fatalf("persisted ban record unexpected: %+v", pn.BannedFingerprints)
	}
	if len(pn.Tunnels) != 0 {
		t.Fatalf("kicked player's tunnels persisted: %+v", pn.Tunnels)
	}
	// 踢离线成员：房主踢管理员 a2（离线），同样生效并拉黑其指纹。
	_ = admin2C.conn.CloseWithError(0, "admin2 offline")
	waitMemberOnline(t, fx.host, a2.MemberID, false)
	outs := callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: a2.MemberID}).Network
	if findMember(outs, a2.MemberID) != nil {
		t.Fatal("offline kicked admin still present")
	}
	// 管理员可踢访客；房主可踢管理员（已通过 offline 验证）。
	callOK[protocol.NetworkData](t, adminC, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: guestID})
	// 重启后封禁仍生效（新服务端加载 state v2）。
	env2 := env.restart(t)
	cAfter := env2.dial(t)
	resp, err = cAfter.joinResp(netID, playerIdent, newHostKey)
	if err != nil {
		t.Fatalf("join call after restart: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	cAfter.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}
