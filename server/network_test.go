package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func TestNetworkCreateOpenGetProfile(t *testing.T) {
	env := newTestEnv(t, nil)
	host := newHostClient(t, env)
	netID := newNetworkID(t)
	now := env.clock.Now().Unix()

	// NETWORK_CREATE：revision=1、宿主资料规范化、空集合为 []。
	data := callOK[protocol.NetworkData](t, host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{
		NetworkID: netID, Name: "樱花联机", DeviceName: "HostPC", Nickname: "  房主  ",
	})
	st := data.Network
	if st.NetworkID != netID || st.Name != "樱花联机" || st.Revision != 1 {
		t.Fatalf("created snapshot unexpected: %+v", st)
	}
	if !st.Host.Online || st.Host.DeviceName != "HostPC" || st.Host.Nickname != "房主" || st.Host.LastSeenAt != now {
		t.Fatalf("host state unexpected: %+v", st.Host)
	}
	if st.Members == nil || len(st.Members) != 0 || st.Tunnels == nil || len(st.Tunnels) != 0 {
		t.Fatalf("empty collections must be []: members=%v tunnels=%v", st.Members, st.Tunnels)
	}
	if st.CreatedAt != now || st.UpdatedAt != now {
		t.Fatalf("timestamps unexpected: %+v", st)
	}
	// 原始 JSON 中空集合为 [] 而非 null。
	resp, err := host.call(protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID})
	if err != nil || !resp.OK {
		t.Fatalf("NETWORK_GET: %v %+v", err, resp)
	}
	if !strings.Contains(string(resp.Data), `"members":[]`) || !strings.Contains(string(resp.Data), `"tunnels":[]`) {
		t.Fatalf("empty collections must encode as [] in JSON: %s", resp.Data)
	}
	// NETWORK_CREATE 已存在 → NETWORK_EXISTS（另开一条房主连接也不行）。
	other := newHostClient(t, env)
	callErr(t, other, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: netID, Name: "dup", DeviceName: "Host2"}, protocol.CodeNetworkExists)

	// 房主已绑定：NETWORK_GET 返回同一快照。
	if got := callOK[protocol.NetworkData](t, host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network; got.Revision != 1 || got.Name != st.Name {
		t.Fatalf("NETWORK_GET mismatch: %+v", got)
	}

	// 同一连接重复 OPEN：资料相同且时钟未变 → 无可见变化，不递增 revision。
	again := openNetwork(t, host, netID, "HostPC", "房主", "")
	if again.Revision != 1 || again.Host.LastSeenAt != now {
		t.Fatalf("idempotent OPEN changed revision/last_seen: %+v", again)
	}
	// 时钟推进后重复 OPEN：host.last_seen_at 变化 → 可见变化 revision++ 并广播。
	env.clock.Advance(5 * time.Second)
	rev2 := openNetwork(t, host, netID, "HostPC", "房主", "")
	if rev2.Revision != 2 || rev2.Host.LastSeenAt != now+5 {
		t.Fatalf("OPEN after clock advance: %+v", rev2)
	}
	ev := host.waitNetworkEvent(2 * time.Second)
	if ev.Revision < 2 {
		t.Fatalf("expected network state event with revision >= 2, got %d", ev.Revision)
	}

	// OPEN 覆盖宿主资料与名称；资料变化 → revision++。
	env.clock.Advance(time.Second)
	rev3 := openNetwork(t, host, netID, "NewHostPC", "  新房主  ", "新名字")
	if rev3.Host.DeviceName != "NewHostPC" || rev3.Host.Nickname != "新房主" || rev3.Name != "新名字" {
		t.Fatalf("OPEN did not overwrite profile/name: %+v", rev3)
	}
	if rev3.Revision != rev2.Revision+1 {
		t.Fatalf("revision after visible OPEN change = %d, want %d", rev3.Revision, rev2.Revision+1)
	}
	// 空 nickname 清空宿主昵称（同时 name 空=不改名）。
	env.clock.Advance(time.Second)
	rev4 := openNetwork(t, host, netID, "NewHostPC", "", "")
	if rev4.Host.Nickname != "" || rev4.Name != "新名字" || rev4.Revision != rev3.Revision+1 {
		t.Fatalf("OPEN empty nickname did not clear only nickname: %+v", rev4)
	}

	// PROFILE_UPDATE：房主更新昵称/设备名；有变化 revision++ 并广播；无变化不递增。
	env.clock.Advance(time.Second)
	p1 := callOK[protocol.NetworkData](t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "  昵称A  "}).Network
	if p1.Host.Nickname != "昵称A" || p1.Host.DeviceName != "NewHostPC" || p1.Revision != rev4.Revision+1 {
		t.Fatalf("host profile update (nickname only): %+v", p1)
	}
	// 设备名空=保持，昵称相同 → 无变化。
	p2 := callOK[protocol.NetworkData](t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "昵称A"}).Network
	if p2.Revision != p1.Revision {
		t.Fatalf("no-op profile update incremented revision: %d -> %d", p1.Revision, p2.Revision)
	}
	// 设备名更新、昵称清空。
	p3 := callOK[protocol.NetworkData](t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "   ", DeviceName: "HostB"}).Network
	if p3.Host.Nickname != "" || p3.Host.DeviceName != "HostB" || p3.Revision != p1.Revision+1 {
		t.Fatalf("host profile update (device+nil nickname): %+v", p3)
	}
	// 非法昵称/设备名 → BAD_REQUEST 且不产生部分变化。
	callErr(t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: strings.Repeat("a", 17), DeviceName: "OKPC"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "ok", DeviceName: " bad"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "bad\x01name"}, protocol.CodeBadRequest)
	got := callOK[protocol.NetworkData](t, host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	if got.Host.DeviceName != "HostB" || got.Host.Nickname != "" || got.Revision != p3.Revision {
		t.Fatalf("invalid profile update changed state: %+v", got)
	}

	// OPEN 的 name 非空但非法 / device_name 非法 → BAD_REQUEST。
	callErr(t, host, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: netID, DeviceName: "HostPC", Name: " "}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: netID, DeviceName: "", Name: "x"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: netID, DeviceName: "HostPC", Nickname: strings.Repeat("汉", 9)}, protocol.CodeBadRequest)

	// 成员加入后收到资料更新事件（实时广播）。
	fx2 := &networkFixture{env: env, host: host, networkID: netID, hostKey: newInviteKey(t)}
	inviteCreate(t, host, netID, fx2.hostKey, 0)
	mc, _, _ := fx2.joinMember(t, "profile-member", "成员PC", "成员昵称")
	_ = mc.waitNetworkEventAtLeast(p3.Revision+1, 2*time.Second) // 成员加入事件
	env.clock.Advance(time.Second)
	p4 := callOK[protocol.NetworkData](t, host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: netID, Nickname: "新的", DeviceName: "HostC"}).Network
	mev := mc.waitNetworkEventAtLeast(p4.Revision, 2*time.Second)
	if mev.Host.Nickname != "新的" || mev.Host.DeviceName != "HostC" || mev.Revision != p4.Revision {
		t.Fatalf("member did not receive host profile event: %+v", mev)
	}
}

func TestNicknameAndDeviceNameOnJoinAndMemberUpdate(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "nick-network")

	// 昵称规范化后保存；设备名保持只读上报值。
	m1, id1, d1 := fx.joinMember(t, "nick-1", "小明的电脑", "  小明  ")
	if d1.Role != protocol.RoleGuest {
		t.Fatalf("join role = %d, want guest", d1.Role)
	}
	member := findMember(d1.Network, d1.MemberID)
	if member == nil || member.Nickname != "小明" || member.DeviceName != "小明的电脑" || !member.Online || member.LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("joined member snapshot unexpected: %+v", member)
	}
	_ = id1
	// 昵称允许重复（不要求唯一）。
	m2, _, d2 := fx.joinMember(t, "nick-2", "另一台电脑", "小明")
	if mm := findMember(d2.Network, d2.MemberID); mm == nil || mm.Nickname != "小明" {
		t.Fatalf("duplicate nickname should be allowed: %+v", mm)
	}
	// 空昵称（仅空白）合法 = 未设置。
	_, _, d3 := fx.joinMember(t, "nick-3", "三号PC", "   ")
	if mm := findMember(d3.Network, d3.MemberID); mm == nil || mm.Nickname != "" {
		t.Fatalf("blank nickname should normalize to empty: %+v", mm)
	}

	rev := d3.Network.Revision
	// 成员更新自己的昵称：广播给所有在线会话（含房主、其他成员）。
	env.clock.Advance(time.Second)
	u1 := callOK[protocol.NetworkData](t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: "  新昵称  "}).Network
	if mm := findMember(u1, d1.MemberID); mm == nil || mm.Nickname != "新昵称" || mm.DeviceName != "小明的电脑" || u1.Revision != rev+1 {
		t.Fatalf("member profile update: %+v", mm)
	}
	hev := fx.host.waitNetworkEventAtLeast(u1.Revision, 2*time.Second)
	if mm := findMember(hev, d1.MemberID); mm == nil || mm.Nickname != "新昵称" {
		t.Fatalf("host did not receive member profile event: %+v", hev.Members)
	}
	mev := m2.waitNetworkEventAtLeast(u1.Revision, 2*time.Second)
	if mm := findMember(mev, d1.MemberID); mm == nil || mm.Nickname != "新昵称" {
		t.Fatalf("other member did not receive profile event: %+v", mev.Members)
	}
	// 无变化 → 幂等 no-op。
	u2 := callOK[protocol.NetworkData](t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: "新昵称"}).Network
	if u2.Revision != u1.Revision {
		t.Fatalf("no-op member profile update incremented revision")
	}
	// 成员只更新设备名（昵称保持）。
	u3 := callOK[protocol.NetworkData](t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: "新昵称", DeviceName: "改名PC"}).Network
	if mm := findMember(u3, d1.MemberID); mm == nil || mm.DeviceName != "改名PC" || mm.Nickname != "新昵称" || u3.Revision != u1.Revision+1 {
		t.Fatalf("member device_name update: %+v", mm)
	}
	// 清空昵称：快照中省略（空串），回退展示设备名由客户端处理。
	u4 := callOK[protocol.NetworkData](t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: ""}).Network
	if mm := findMember(u4, d1.MemberID); mm == nil || mm.Nickname != "" || mm.DeviceName != "改名PC" {
		t.Fatalf("member nickname clear: %+v", mm)
	}
	resp, _ := fx.host.call(protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID})
	if strings.Contains(string(resp.Data), `"nickname":""`) {
		t.Fatalf("empty nickname must be omitted from snapshot JSON: %s", resp.Data)
	}
	// 非法昵称/设备名 → BAD_REQUEST，无部分变化。
	callErr(t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: strings.Repeat("汉", 9), DeviceName: "BAD"}, protocol.CodeBadRequest)
	callErr(t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: "ok", DeviceName: "bad\nname"}, protocol.CodeBadRequest)
	callErr(t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: "ok\u200bhidden"}, protocol.CodeBadRequest)
	// emoji ZWJ 簇与 VS16 合法且宽度 ≤16。
	okNick := "👨‍👩‍👧‍👦❤️我家"
	u5 := callOK[protocol.NetworkData](t, m1, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: fx.networkID, Nickname: okNick}).Network
	if mm := findMember(u5, d1.MemberID); mm == nil || mm.Nickname != okNick {
		t.Fatalf("emoji nickname not accepted: %+v", mm)
	}

	// 快照永不包含设备公钥/指纹哈希/邀请密钥或哈希。
	st := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network
	raw, _ := json.Marshal(st)
	for _, forbidden := range []string{"fingerprint", "public_key", "key_hash", "invite_key", "signature", "device_seed"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("snapshot leaks private material %q: %s", forbidden, raw)
		}
	}

	// JOIN 时非法昵称/设备名 → BAD_REQUEST（不创建成员）。
	before := len(st.Members)
	bad := newMemberIdentity(t, "bad", "nick-bad")
	bad.nickname = strings.Repeat("a", 17)
	c := env.dial(t)
	resp, err := c.joinResp(fx.networkID, bad, fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeBadRequest)
	bad2 := newMemberIdentity(t, " bad device", "nick-bad-2") // 首尾空白非法名称
	c2 := env.dial(t)
	resp, err = c2.joinResp(fx.networkID, bad2, fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeBadRequest)
	after := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network
	if len(after.Members) != before {
		t.Fatalf("invalid join added a member: %d -> %d", before, len(after.Members))
	}
}

func TestHostOfflineKeepsNetworkAndMembersOnline(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "persist-net")
	// 一名玩家（带成员隧道）与一名访客。
	playerClient, _, playerID := fx.addMember(t, "offline-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guestClient, guestIdent, guestID := fx.addMember(t, "offline-guest", "GuestPC", "访客", protocol.RoleGuest)
	hostSvc := newServiceID(t)
	memberSvc := newServiceID(t)
	tunnelCreate(t, fx.host, fx.networkID, hostSvc, "host-game", "tcp", 25565, 30001)
	tunnelCreate(t, playerClient, fx.networkID, memberSvc, "player-game", "udp", 25566, 30002)

	// 房主连接断开（关闭客户端/断网）：不发送 NETWORK_DELETE。
	_ = fx.host.conn.CloseWithError(0, "host went offline")

	// 在线成员收到 host.online=false 的快照与 EVENT_HOST_PRESENCE(false)。
	ev := guestClient.waitNetworkEventAtLeast(1, 3*time.Second)
	for ev.Host.Online {
		ev = guestClient.waitNetworkEventAtLeast(ev.Revision+1, 3*time.Second)
	}
	if ev.Host.DeviceName != "HostPC" || ev.Host.Nickname != "房主" || ev.Host.LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("offline host profile unexpected: %+v", ev.Host)
	}
	hostTun := findTunnel(ev, hostSvc)
	if hostTun == nil || hostTun.Online || !hostTun.Enabled {
		t.Fatalf("host tunnel should be offline but enabled=true: %+v", hostTun)
	}
	memTun := findTunnel(ev, memberSvc)
	if memTun == nil || !memTun.Online || !memTun.Enabled {
		t.Fatalf("member tunnel must stay online while host offline: %+v", memTun)
	}
	if m := findMember(ev, playerID); m == nil || !m.Online {
		t.Fatalf("player must stay online while host offline: %+v", m)
	}
	if m := findMember(ev, guestID); m == nil || !m.Online {
		t.Fatalf("guest must stay online while host offline: %+v", m)
	}
	// 房主离线期间成员请求仍可用。
	playerView := callOK[protocol.NetworkData](t, playerClient, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network
	if playerView.Host.Online || !findTunnel(playerView, memberSvc).Online {
		t.Fatalf("member view while host offline unexpected: %+v", playerView)
	}
	// 房主离线期间新成员仍可凭有效邀请码加入为访客。
	lateClient, _, lateData := fx.joinMember(t, "offline-late", "LatePC", "迟到者")
	if lateData.Role != protocol.RoleGuest || lateData.Network.Host.Online {
		t.Fatalf("late join during host offline unexpected: %+v", lateData)
	}
	_ = lateClient
	// 房主离线期间访客不能创建邀请码/隧道。
	callErr(t, lateClient, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: fx.networkID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 600}, protocol.CodeForbidden)

	// 房主重连（新 HOST_AUTH + NETWORK_OPEN）：host.online 恢复，房主隧道自动恢复在线。
	host2 := newHostClient(t, env)
	env.clock.Advance(3 * time.Second)
	recovered := openNetwork(t, host2, fx.networkID, "HostPC", "房主", "")
	if !recovered.Host.Online || recovered.Host.LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("recovered host state unexpected: %+v", recovered.Host)
	}
	if tun := findTunnel(recovered, hostSvc); tun == nil || !tun.Online || !tun.Enabled {
		t.Fatalf("host tunnel did not recover online: %+v", tun)
	}
	if tun := findTunnel(recovered, memberSvc); tun == nil || !tun.Online {
		t.Fatalf("member tunnel must remain online after host recovery: %+v", tun)
	}
	if len(recovered.Members) != 3 || !findMember(recovered, playerID).Online || !findMember(recovered, guestID).Online {
		t.Fatalf("members must stay online across host reconnect: %+v", recovered.Members)
	}
	// 成员收到 EVENT_HOST_PRESENCE(true)。
	sawPresence := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !sawPresence {
		select {
		case f := <-guestClient.events:
			if f.Type == protocol.TypeEventHostPresence {
				var hp protocol.HostPresenceEvent
				if err := protocol.DecodePayload(f, &hp); err != nil {
					t.Fatalf("decode host presence: %v", err)
				}
				if hp.NetworkID == fx.networkID && hp.HostOnline && hp.Revision == recovered.Revision {
					sawPresence = true
				}
			}
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !sawPresence {
		t.Fatal("member did not receive EVENT_HOST_PRESENCE(host_online=true) on recovery")
	}
	// 旧成员连接仍有效，无需重新加入/恢复。
	if got := callOK[protocol.NetworkData](t, playerClient, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: fx.networkID}).Network; !got.Host.Online {
		t.Fatalf("player connection lost after host recovery")
	}
	// 房主离线期间成员隧道仍在线（快照已确认）；成员仍可恢复。
	oldConn := guestClient
	_ = oldConn.conn.CloseWithError(0, "reconnect guest")
	guest2 := env.dial(t)
	resumed := guest2.resume(fx.networkID, guestID, guestIdent.seed, guestIdent.fingerprint)
	if resumed.Role != protocol.RoleGuest {
		t.Fatalf("guest resume role = %v", resumed.Role)
	}
}

func TestHostTakeoverAndMultiNetworkBindings(t *testing.T) {
	env := newTestEnv(t, nil)
	hostA := newHostClient(t, env)
	net1, net2 := newNetworkID(t), newNetworkID(t)
	createNetwork(t, hostA, net1, "net-one", "HostA", "A")
	createNetwork(t, hostA, net2, "net-two", "HostA", "A")
	key1 := newInviteKey(t)
	inviteCreate(t, hostA, net1, key1, 0)
	fx := &networkFixture{env: env, host: hostA, networkID: net1, hostKey: key1}
	member, _, data := fx.joinMember(t, "takeover-member", "M1", "成员")
	member.waitNetworkEventAtLeast(data.Network.Revision, 2*time.Second)

	// 另一房主连接 B OPEN net1：接管。host.online 保持 true，不触发 HOST_PRESENCE。
	hostB := newHostClient(t, env)
	env.clock.Advance(time.Second)
	took := openNetwork(t, hostB, net1, "HostB", "B", "")
	if !took.Host.Online || took.Host.DeviceName != "HostB" || took.Host.Nickname != "B" {
		t.Fatalf("takeover snapshot unexpected: %+v", took.Host)
	}
	// A 仍绑定 net2 → 不关闭；对 net1 的请求按未绑定 → NETWORK_NOT_FOUND；net2 仍可用。
	if got := callOK[protocol.NetworkData](t, hostA, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: net2}).Network; got.Name != "net-two" || !got.Host.Online {
		t.Fatalf("host A lost net2 after losing net1: %+v", got)
	}
	callErr(t, hostA, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: net1}, protocol.CodeNetworkNotFound)
	callErr(t, hostA, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: net1}, protocol.CodeNetworkNotFound)
	if got := callOK[protocol.NetworkData](t, hostB, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: net1}).Network; got.Host.DeviceName != "HostB" {
		t.Fatalf("host B snapshot unexpected: %+v", got)
	}
	// 成员收到接管后的快照，但不收到 HOST_PRESENCE（online 未翻转）。
	ev := member.waitNetworkEventAtLeast(took.Revision, 2*time.Second)
	if ev.Host.DeviceName != "HostB" {
		t.Fatalf("member snapshot after takeover: %+v", ev.Host)
	}
	member.expectNoEvent(protocol.TypeEventHostPresence, 150*time.Millisecond)

	// A 仍可管理 net2 → 用 A 把 net2 让给 B 会失去最后一个网络：B 先 OPEN net2，A 被替换关闭。
	_ = openNetwork(t, hostB, net2, "HostB", "B", "")
	f := hostA.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
	var ga protocol.GoingAwayEvent
	if err := protocol.DecodePayload(f, &ga); err != nil {
		t.Fatalf("decode going away: %v", err)
	}
	if ga.Reason != "replaced" {
		t.Fatalf("going away reason = %q, want replaced", ga.Reason)
	}
	hostA.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	// B 可管理两个网络。
	callOK[protocol.NetworkData](t, hostB, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: net1})
	callOK[protocol.NetworkData](t, hostB, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: net2})
}

func TestHostTakeoverOfSoleNetworkSendsGoingAway(t *testing.T) {
	env := newTestEnv(t, nil)
	hostA := newHostClient(t, env)
	netID := newNetworkID(t)
	createNetwork(t, hostA, netID, "solo", "HostA", "A")
	hostB := newHostClient(t, env)
	openNetwork(t, hostB, netID, "HostB", "B", "")
	// 旧房主收到 EVENT_GOING_AWAY{reason:"replaced"} 后以 ConnErrGoingAway 关闭。
	f := hostA.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
	var ga protocol.GoingAwayEvent
	if err := protocol.DecodePayload(f, &ga); err != nil {
		t.Fatalf("decode going away: %v", err)
	}
	if ga.Reason != "replaced" || ga.ReconnectAfterMS != 0 {
		t.Fatalf("going away payload = %+v, want reason=replaced", ga)
	}
	hostA.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	// 新会话继续管理网络。
	got := callOK[protocol.NetworkData](t, hostB, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	if got.Revision < 1 || got.Host.DeviceName != "HostB" {
		t.Fatalf("host B state after takeover: %+v", got)
	}
}

func TestNetworkDeleteCleansEverything(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "delete-net")
	host := fx.host
	netID := fx.networkID
	adminC, _, adminID := fx.addMember(t, "del-admin", "AdminPC", "管理", protocol.RoleAdmin)
	playerC, playerIdent, playerID := fx.addMember(t, "del-player", "PlayerPC", "玩家", protocol.RolePlayer)
	fx.addMember(t, "del-guest", "GuestPC", "访客", protocol.RoleGuest)
	_, offIdent, offData := fx.joinMember(t, "del-offline", "OfflinePC", "离线者")
	// 管理员、玩家、房主各建隧道。
	adminSvc, playerSvc, hostSvc := newServiceID(t), newServiceID(t), newServiceID(t)
	tunnelCreate(t, adminC, netID, adminSvc, "admin-svc", "tcp", 1001, 2001)
	tunnelCreate(t, playerC, netID, playerSvc, "player-svc", "udp", 1002, 2002)
	tunnelCreate(t, host, netID, hostSvc, "host-svc", "tcp", 1003, 2003)
	// 管理员创建自己的邀请码；房主邀请码为 fx.hostKey。
	adminKey := newInviteKey(t)
	inviteCreate(t, adminC, netID, adminKey, 86400)
	// 踢掉离线成员：产生永久拉黑指纹。
	callOK[protocol.NetworkData](t, host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: offData.MemberID})

	// 未绑定/不存在网络：host 的其它连接 DELETE → NETWORK_NOT_FOUND；成员调用 → FORBIDDEN。
	stranger := newHostClient(t, env)
	callErr(t, stranger, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: netID}, protocol.CodeNetworkNotFound)
	callErr(t, adminC, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: netID}, protocol.CodeForbidden)
	callErr(t, host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{}, protocol.CodeBadRequest)

	// 房主显式删除：返回 NetworkDeleteData；在线成员收到 EVENT_NETWORK_DELETED 后以 ConnErrNetworkDeleted 关闭。
	del := callOK[protocol.NetworkDeleteData](t, host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: netID})
	if del.NetworkID != netID {
		t.Fatalf("delete data network_id = %s", del.NetworkID)
	}
	for _, mc := range []*testClient{adminC, playerC} {
		f := mc.waitEvent(protocol.TypeEventNetworkDeleted, 3*time.Second)
		var ev protocol.NetworkDeletedEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			t.Fatalf("decode network deleted: %v", err)
		}
		if ev.NetworkID != netID || ev.Reason == "" {
			t.Fatalf("network deleted payload = %+v", ev)
		}
		mc.waitClosed(protocol.ConnErrNetworkDeleted, 3*time.Second)
	}
	// 房主连接保持可用，可继续管理其它网络。
	otherID := newNetworkID(t)
	createNetwork(t, host, otherID, "other", "HostPC", "房主")
	callOK[protocol.NetworkData](t, host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: otherID})
	// 删除后原 network_id 可再次 CREATE 为全新网络（revision=1，成员/邀请/隧道/封禁全部清空）。
	fresh := createNetwork(t, host, netID, "fresh", "HostPC", "房主")
	if fresh.Revision != 1 || len(fresh.Members) != 0 || len(fresh.Tunnels) != 0 {
		t.Fatalf("recreated network not fresh: %+v", fresh)
	}
	// 旧邀请码/旧成员身份立即失效：旧房主/管理员邀请码 → INVITE_INVALID。
	for i, k := range []protocol.InviteKey{fx.hostKey, adminKey} {
		id := newMemberIdentity(t, "rejoin", "rejoin-"+string(rune('a'+i)))
		c := env.dial(t)
		resp, err := c.joinResp(netID, id, k)
		if err != nil {
			t.Fatalf("join call: %v", err)
		}
		mustRespError(t, resp, protocol.CodeInviteInvalid)
	}
	// 旧成员恢复：新网络无该成员，且旧封禁已清除（不是 DEVICE_BANNED）→ MEMBER_NOT_FOUND。
	resp, err := env.dial(t).resumeResp(netID, playerID, playerIdent.seed, playerIdent.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeMemberNotFound)
	// 被踢成员的指纹也不再被封禁（新网络清空封禁）：能凭新邀请码加入新网络（但邀请码是新的）。
	newHostKey := newInviteKey(t)
	inviteCreate(t, host, netID, newHostKey, 0)
	rejoinC := env.dial(t)
	rejoined := rejoinC.join(netID, offIdent, newHostKey)
	if rejoined.Role != protocol.RoleGuest {
		t.Fatalf("previously kicked fingerprint should be able to join a fresh network: %+v", rejoined)
	}
	_ = adminID
	// 状态文件已无旧网络内容：只有 other 与新建的 netID（fresh）两个网络，且 fresh 不含旧成员/隧道/邀请/封禁。
	stOnDisk, err := config.LoadServerState(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("LoadServerState: %v", err)
	}
	if len(stOnDisk.Networks) != 2 {
		t.Fatalf("state after delete has %d networks, want 2", len(stOnDisk.Networks))
	}
	for _, pn := range stOnDisk.Networks {
		if pn.NetworkID == netID {
			if len(pn.Members) != 1 || len(pn.Tunnels) != 0 || len(pn.BannedFingerprints) != 0 || len(pn.Invites) != 1 {
				t.Fatalf("fresh network persisted unexpected state: %+v", pn)
			}
		}
	}
	// 旧网络数据（旧管理员邀请哈希等）不残留于状态文件。
	rawState, _ := json.Marshal(stOnDisk)
	if strings.Contains(string(rawState), adminKey.Hash().String()) {
		t.Fatalf("old admin invite hash leaked into fresh network state")
	}
}

func TestNetworkLimit(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxNetworks = 2 })
	host := newHostClient(t, env)
	n1, n2, n3 := newNetworkID(t), newNetworkID(t), newNetworkID(t)
	createNetwork(t, host, n1, "one", "HostPC", "")
	createNetwork(t, host, n2, "two", "HostPC", "")
	callErr(t, host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: n3, Name: "three", DeviceName: "HostPC"}, protocol.CodeNetworkLimit)
	// 删除一个后可再创建。
	callOK[protocol.NetworkDeleteData](t, host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: n1})
	createNetwork(t, host, n3, "three", "HostPC", "")
}

func TestMemberLimit(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxMembersPerNetwork = 2 })
	fx := setupNetwork(t, env, "member-limit")
	fx.addMember(t, "limit-1", "PC1", "", protocol.RoleGuest)
	fx.addMember(t, "limit-2", "PC2", "", protocol.RoleGuest)
	extra := newMemberIdentity(t, "PC3", "limit-3")
	c := env.dial(t)
	resp, err := c.joinResp(fx.networkID, extra, fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeMemberLimit)
	c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}
