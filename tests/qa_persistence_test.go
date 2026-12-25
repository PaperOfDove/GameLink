package tests

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

func rawOpenHost(t *testing.T, env *qaEnv, nid protocol.NetworkID, deviceName, nickname string) (*rawClient, protocol.NetworkState) {
	t.Helper()
	c := env.dialRaw(t)
	c.hostLogin(env)
	st := callOK[protocol.NetworkData](t, c, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: nid, DeviceName: deviceName, Nickname: nickname}).Network
	return c, st
}

func rawResumeWith(t *testing.T, env *qaEnv, nid protocol.NetworkID, mid protocol.MemberID, fp protocol.DeviceFingerprintHash, seed protocol.DeviceSeed) *rawClient {
	t.Helper()
	c := env.dialRawHello(t)
	sig := protocol.SignMemberResume(seed.PrivateKey(), c.lastNonce, nid, mid)
	callOK[protocol.MemberAuthData](t, c, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: nid, MemberID: mid, FingerprintHash: fp, Signature: sig})
	return c
}

// TestQA04_PersistenceServer 验证服务端 state_file v2 全量持久化与重启恢复（网络/成员/角色/资料/邀请哈希与状态/
// 隧道参数与锁/配额/访客保留/封禁指纹），以及仅显式 NETWORK_DELETE 才销毁。
func TestQA04_PersistenceServer(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 持久化网络")
	cur := callOK[protocol.NetworkData](t, f.host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "房主昵称"}).Network
	cur = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "host-tcp", Protocol: "tcp", LocalPort: 25001, ExternalPort: 45001}).Network
	hostTun := cur.Tunnels[0].ServiceID

	admin := f.join(t, "admin-persist", protocol.RoleAdmin)
	adminTcp := qaNewServiceID(t)
	rawCreateTunnel(t, admin.c, f.nid, adminTcp, "admin-tcp", "tcp", 25002, 45002)
	adminUdp := qaNewServiceID(t)
	rawCreateTunnel(t, admin.c, f.nid, adminUdp, "admin-udp", "udp", 25003, 45003)

	// 玩家 P：先为管理员（可建 3 条），再降玩家 → 最新 2 条免配额在线，较早超额者 quota_disabled。
	p := f.join(t, "player-persist", protocol.RoleAdmin)
	pTuns := []protocol.ServiceID{qaNewServiceID(t), qaNewServiceID(t), qaNewServiceID(t)}
	for i, sid := range pTuns {
		rawCreateTunnel(t, p.c, f.nid, sid, "player-tun-"+string(rune('A'+i)), "tcp", 25010+i, 45010+i)
	}
	time.Sleep(1100 * time.Millisecond) // 使创建时间可分（也可按 (created_at DESC, service_id DESC) 决胜）
	f.setRole(t, p, protocol.RolePlayer)
	cur = rawGet(t, f.host, f.nid)
	// 独立计算排序与期望配额标记。
	type pc struct {
		sid protocol.ServiceID
		ts  int64
	}
	var order []pc
	for _, tt := range cur.Tunnels {
		if tt.OwnerType == "member" && tt.OwnerID == p.mid {
			order = append(order, pc{tt.ServiceID, tt.CreatedAt})
		}
	}
	if len(order) != 3 {
		t.Fatalf("player tunnels = %d, want 3", len(order))
	}
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if order[j].ts > order[i].ts || (order[j].ts == order[i].ts && order[j].sid.String() > order[i].sid.String()) {
				order[i], order[j] = order[j], order[i]
			}
		}
	}
	overQuota := order[2].sid
	for rank, o := range order {
		tt := rawTunnelMust(t, cur, o.sid)
		if rank < 2 {
			if tt.QuotaDisabled || !tt.Enabled || !tt.Online {
				t.Fatalf("player tunnel rank %d should be quota-free online: %+v", rank, tt)
			}
		} else {
			if !tt.QuotaDisabled || !tt.Enabled || tt.Online {
				t.Fatalf("player tunnel rank %d should be quota-disabled (enabled kept, offline): %+v", rank, tt)
			}
		}
	}
	// 房主锁定玩家的其中一条（host 级锁）。
	lockedSid := order[0].sid
	cur = callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: lockedSid}).Network
	if lt := rawTunnelMust(t, cur, lockedSid); lt.Lock == nil || lt.Lock.Level != protocol.LockLevelHost || lt.Online || !lt.Enabled {
		t.Fatalf("host lock state wrong: %+v", lt)
	}

	// 访客 G：先为玩家建 1 条隧道，再降访客 → 访客保留（enabled=false、offline、锁保留）。
	g := f.join(t, "guest-persist", protocol.RolePlayer)
	gt := qaNewServiceID(t)
	rawCreateTunnel(t, g.c, f.nid, gt, "guest-tun", "tcp", 25020, 45020)
	f.setRole(t, g, protocol.RoleGuest)
	cur = rawGet(t, f.host, f.nid)
	if t1 := rawTunnelMust(t, cur, gt); !t1.GuestRetained || t1.Enabled || t1.Online || t1.QuotaDisabled {
		t.Fatalf("guest retained tunnel flags wrong: %+v", t1)
	}

	// 邀请：房主 active；管理员 替换1→active2；玩家 active(600)；被踢成员 k 的 active → invalid/inviter_removed。
	k := f.join(t, "kicked-persist", protocol.RolePlayer)
	kKey, kRec := f.createInviteBy(t, k.c, 600)
	_ = kKey
	callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: k.mid})
	hKey, hRec := f.createInvite(t, 0)
	aKey1, aRec1 := f.createInviteBy(t, admin.c, 86400)
	aKey2, aRec2 := f.createInviteBy(t, admin.c, protocol.InviteTTL3DaysSeconds)
	_ = aKey1
	pKey, pRec := f.createInviteBy(t, p.c, 600)

	pre := rawGet(t, f.host, f.nid)
	if pre.Host.Nickname != "房主昵称" || pre.Host.DeviceName != "RawHostPC" || !pre.Host.Online {
		t.Fatalf("host profile before restart wrong: %+v", pre.Host)
	}
	if len(pre.Members) != 3 {
		t.Fatalf("members before restart = %d, want 3 (admin, player, guest)", len(pre.Members))
	}
	wantRoles := map[protocol.MemberID]protocol.Role{admin.mid: protocol.RoleAdmin, p.mid: protocol.RolePlayer, g.mid: protocol.RoleGuest}
	for _, m := range pre.Members {
		if wantRoles[m.MemberID] != m.Role {
			t.Fatalf("member %s role = %v, want %v", qaShort(m.MemberID.String()), m.Role, wantRoles[m.MemberID])
		}
	}

	// ---- 状态文件内容 ----
	saved := qaServerState(t, env)
	sn := qaSavedNetwork(t, saved, f.nid)
	if saved.Version != configStateVersion() || sn.Revision != pre.Revision {
		t.Fatalf("saved version/revision wrong: version=%d rev=%d (want 2/%d)", saved.Version, sn.Revision, pre.Revision)
	}
	if sn.HostProfile.DeviceName != "RawHostPC" || sn.HostProfile.Nickname != "房主昵称" || len(sn.Members) != 3 {
		t.Fatalf("saved host/members wrong: %+v / %d", sn.HostProfile, len(sn.Members))
	}
	for _, st := range sn.Tunnels {
		if st.Online {
			t.Fatalf("persisted tunnel %s has online=true", st.Name)
		}
	}
	bySID := map[protocol.ServiceID]protocol.Tunnel{}
	for _, tt := range sn.Tunnels {
		bySID[tt.ServiceID] = tt
	}
	if !bySID[overQuota].QuotaDisabled || bySID[overQuota].Lock != nil || bySID[lockedSid].Lock == nil || bySID[lockedSid].Lock.Level != protocol.LockLevelHost || !bySID[gt].GuestRetained || bySID[gt].Enabled {
		t.Fatalf("persisted tunnel flags wrong: overQuota=%+v locked=%+v guest=%+v", bySID[overQuota], bySID[lockedSid], bySID[gt])
	}
	if len(sn.BannedFingerprints) != 1 || sn.BannedFingerprints[0].FingerprintHash != k.fp || sn.BannedFingerprints[0].FormerMemberID != k.mid {
		t.Fatalf("persisted bans wrong: %+v", sn.BannedFingerprints)
	}
	invByID := map[protocol.InviteID]bool{}
	for _, r := range sn.Invites {
		invByID[r.InviteID] = true
	}
	for _, id := range []protocol.InviteID{hRec.InviteID, aRec1.InviteID, aRec2.InviteID, pRec.InviteID, kRec.InviteID} {
		if !invByID[id] {
			t.Fatalf("persisted invites missing %s", qaShort(id.String()))
		}
	}
	rawState, err := os.ReadFile(env.stateFilePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var js map[string]any
	if err := json.Unmarshal(rawState, &js); err != nil {
		t.Fatalf("state file is not JSON: %v", err)
	}
	text := string(rawState)
	for _, secret := range []string{hKey.String(), aKey2.String(), pKey.String(), "qa/synthetic-device"} {
		if strings.Contains(text, secret) {
			t.Fatal("state file contains plaintext invite key or raw fingerprint component")
		}
	}
	if !strings.Contains(text, hKey.Hash().String()) || !strings.Contains(text, aKey2.Hash().String()) || !strings.Contains(text, pKey.Hash().String()) {
		t.Fatal("state file missing invite key hash material")
	}

	// ---- 服务端停机重启（同一 state_file/端口）----
	// LN-003 审计：本用例仅使用原始协议客户端（不自动重连）；env.restart() 同步停机后旧连接均已关闭，
	// 下面全部使用停机后新建的连接/会话，不存在“旧 online 状态满足等待后继续拨号”的窗口。
	env.restart()

	// 重启后：房主需重新 HOST_AUTH + NETWORK_OPEN；打开后宿主在线、房主隧道恢复在线，成员全部离线。
	hostNew, afterOpen := rawOpenHost(t, env, f.nid, "RawHostPC", "房主昵称")
	f.host = hostNew
	if afterOpen.Revision < sn.Revision {
		t.Fatalf("revision after restart = %d, want >= persisted %d", afterOpen.Revision, sn.Revision)
	}
	if afterOpen.Host.Nickname != "房主昵称" || !afterOpen.Host.Online {
		t.Fatalf("host profile not restored: %+v", afterOpen.Host)
	}
	if len(afterOpen.Members) != 3 {
		t.Fatalf("members after restart = %d, want 3", len(afterOpen.Members))
	}
	for _, m := range afterOpen.Members {
		if m.Role != wantRoles[m.MemberID] {
			t.Fatalf("member %s role not restored: %v", qaShort(m.MemberID.String()), m.Role)
		}
		if m.Online {
			t.Fatalf("member %s should be offline right after restart", m.DeviceName)
		}
	}
	if t1 := rawTunnelMust(t, afterOpen, hostTun); !t1.Online {
		t.Fatalf("host tunnel should be online after host reopen: %+v", t1)
	}
	if t1 := rawTunnelMust(t, afterOpen, adminTcp); t1.Online {
		t.Fatalf("admin tunnel should be offline before admin resumes: %+v", t1)
	}
	if t1 := rawTunnelMust(t, afterOpen, lockedSid); t1.Lock == nil || t1.Lock.Level != protocol.LockLevelHost || t1.Online || !t1.Enabled {
		t.Fatalf("lock/flags not restored for locked player tunnel: %+v", t1)
	}
	if t1 := rawTunnelMust(t, afterOpen, overQuota); !t1.QuotaDisabled || t1.Online || !t1.Enabled {
		t.Fatalf("quota_disabled not restored: %+v", t1)
	}
	if t1 := rawTunnelMust(t, afterOpen, gt); !t1.GuestRetained || t1.Enabled || t1.Online {
		t.Fatalf("guest_retained not restored: %+v", t1)
	}

	// 成员凭原种子/指纹恢复会话 → 角色/隧道可路由状态恢复。
	admin.c = rawResumeWith(t, env, f.nid, admin.mid, admin.fp, admin.seed)
	p.c = rawResumeWith(t, env, f.nid, p.mid, p.fp, p.seed)
	g.c = rawResumeWith(t, env, f.nid, g.mid, g.fp, g.seed)
	afterResume := rawGet(t, f.host, f.nid)
	for _, m := range afterResume.Members {
		if !m.Online {
			t.Fatalf("member %s not online after resume", m.DeviceName)
		}
	}
	if t1 := rawTunnelMust(t, afterResume, adminTcp); !t1.Online {
		t.Fatalf("admin tcp tunnel not online after resume: %+v", t1)
	}
	if t1 := rawTunnelMust(t, afterResume, adminUdp); !t1.Online {
		t.Fatalf("admin udp tunnel not online after resume: %+v", t1)
	}
	for rank, o := range order {
		tt := rawTunnelMust(t, afterResume, o.sid)
		switch {
		case o.sid == lockedSid:
			if tt.Lock == nil || tt.Online {
				t.Fatalf("locked tunnel came back online after resume: %+v", tt)
			}
		case rank < 2:
			if !tt.Online {
				t.Fatalf("quota-free player tunnel rank %d not online after resume: %+v", rank, tt)
			}
		default:
			if !tt.QuotaDisabled || tt.Online {
				t.Fatalf("quota-disabled tunnel came back online after resume: %+v", tt)
			}
		}
	}
	if t1 := rawTunnelMust(t, afterResume, gt); !t1.GuestRetained || t1.Enabled || t1.Online {
		t.Fatalf("guest retained tunnel came online after guest resume: %+v", t1)
	}

	// ---- 邀请记录（含 key_hash/状态）跨重启恢复 ----
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: aKey1, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("post-replaced"), DeviceName: "PostReplacedPC"}, protocol.CodeInviteInvalid)
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: kKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("post-kickedkey"), DeviceName: "PostKickedKeyPC"}, protocol.CodeInviteInvalid)
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: hKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: k.fp, DeviceName: "PostBannedPC"}, protocol.CodeDeviceBanned)
	for name, key := range map[string]protocol.InviteKey{"host": hKey, "admin": aKey2, "player": pKey} {
		c := env.dialRawHello(t)
		auth := callOK[protocol.MemberAuthData](t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("post-" + name), DeviceName: "Post" + strings.ToUpper(name[:1]) + name[1:] + "PC"})
		if auth.Role != protocol.RoleGuest {
			t.Fatalf("%s invite after restart joined as %v, want guest", name, auth.Role)
		}
	}

	// 重启后仍只有房主显式删除才会销毁；删除后同一 network_id 可新建全新网络（旧成员/邀请/隧道/封禁清空）。
	del := callOK[protocol.NetworkDeleteData](t, f.host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: f.nid})
	if del.NetworkID != f.nid {
		t.Fatalf("NETWORK_DELETE data network_id = %s, want %s", qaShort(del.NetworkID.String()), qaShort(f.nid.String()))
	}
	savedAfter := qaServerState(t, env)
	for _, n := range savedAfter.Networks {
		if n.NetworkID == f.nid {
			t.Fatal("deleted network still present in persisted state")
		}
	}
	fresh := callOK[protocol.NetworkData](t, f.host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: f.nid, Name: "QA 全新网络", DeviceName: "RawHostPC"}).Network
	if fresh.Revision != 1 || len(fresh.Members) != 0 || len(fresh.Tunnels) != 0 || fresh.CreatedAt == 0 {
		t.Fatalf("recreated network not fresh: %+v", fresh)
	}
	fKey, _ := f.createInvite(t, 0)
	newJoiner := env.dialRawHello(t)
	authNew := callOK[protocol.MemberAuthData](t, newJoiner, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: fKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: k.fp, DeviceName: "FormerlyBannedPC"})
	if authNew.Role != protocol.RoleGuest {
		t.Fatalf("formerly banned fingerprint should join fresh network as guest, got %v", authNew.Role)
	}
}

func configStateVersion() int { return 2 }

// TestQA04_HostDisconnectKeepsNetworkServer 验证房主断线不删除网络：host.online=false、房主隧道离线、
// 成员与成员隧道保持，房主重连 NETWORK_OPEN 后恢复；状态文件仍有该网络。
func TestQA04_HostDisconnectKeepsNetworkServer(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 房主离线网络")
	hostTun := qaNewServiceID(t)
	rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 26001, 46001)
	admin := f.join(t, "admin-off", protocol.RoleAdmin)
	adminTun := qaNewServiceID(t)
	rawCreateTunnel(t, admin.c, f.nid, adminTun, "admin-tcp", "tcp", 26002, 46002)
	player := f.join(t, "player-off", protocol.RolePlayer)
	playerTun := qaNewServiceID(t)
	rawCreateTunnel(t, player.c, f.nid, playerTun, "player-tcp", "tcp", 26003, 46003)
	revBefore := rawGet(t, f.host, f.nid).Revision

	// 房主连接断开（模拟房主退出/网络故障）。
	_ = f.host.conn.CloseWithError(0, "qa: host client exit")
	// 成员视角：host 离线，房主隧道离线，自己的隧道仍在线。
	qaWaitFor(t, 5*time.Second, "member sees host offline and own tunnel still online", func() bool {
		st := rawGet(t, admin.c, f.nid)
		m, ok := rawFindMember(st, admin.mid)
		return ok && m.Online && !st.Host.Online && st.Revision > revBefore && !rawTunnelMust(t, st, hostTun).Online && rawTunnelMust(t, st, adminTun).Online
	})
	pst := rawGet(t, player.c, f.nid)
	if pst.Host.Online || rawTunnelMust(t, pst, hostTun).Online || !rawTunnelMust(t, pst, playerTun).Online {
		t.Fatalf("player view of host offline wrong: host.online=%v hostTun=%+v playerTun=%+v", pst.Host.Online, rawTunnelMust(t, pst, hostTun), rawTunnelMust(t, pst, playerTun))
	}
	// 状态文件仍含网络；host_profile 保留、成员/隧道保留；所有隧道 online 不持久化（加载时复位）。
	saved := qaSavedNetwork(t, qaServerState(t, env), f.nid)
	if saved.HostProfile.DeviceName != "RawHostPC" || len(saved.Members) != 2 || len(saved.Tunnels) != 3 {
		t.Fatalf("persisted network after host disconnect wrong: members=%d tunnels=%d host=%+v", len(saved.Members), len(saved.Tunnels), saved.HostProfile)
	}
	// 房主离线期间仍可凭有效邀请加入（加入为访客），看到 host.online=false；成员可恢复会话。
	// 成员创建的邀请码在房主离线期间仍可加入（凭邀请记录，不要求房主在线）。
	adminInvKey, _ := f.createInviteBy(t, admin.c, 86400)
	lateJoiner := env.dialRawHello(t)
	authLate := callOK[protocol.MemberAuthData](t, lateJoiner, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: adminInvKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("late-hostoffline"), DeviceName: "LateHostOfflinePC"})
	if authLate.Role != protocol.RoleGuest || authLate.Network.Host.Online {
		t.Fatalf("join while host offline wrong: role=%v host.online=%v", authLate.Role, authLate.Network.Host.Online)
	}
	// 房主重连（新连接 HOST_AUTH + NETWORK_OPEN）→ 房主在线、房主隧道恢复、成员保持在线。
	revBeforeOpen := rawGet(t, admin.c, f.nid).Revision
	host2, reopened := rawOpenHost(t, env, f.nid, "RawHostPC", "")
	f.host = host2
	if !reopened.Host.Online || !rawTunnelMust(t, reopened, hostTun).Online {
		t.Fatalf("host reopen did not restore online state: host=%+v hostTun=%+v", reopened.Host, rawTunnelMust(t, reopened, hostTun))
	}
	if len(reopened.Members) != 3 {
		t.Fatalf("members after host reopen = %d, want 3 (admin, player, late joiner)", len(reopened.Members))
	}
	for _, tt := range reopened.Tunnels {
		if tt.ServiceID == hostTun || tt.ServiceID == adminTun || tt.ServiceID == playerTun {
			if !tt.Online {
				t.Fatalf("tunnel %s not online after host reopen: %+v", tt.Name, tt)
			}
		}
	}
	if reopened.Revision <= revBeforeOpen {
		t.Fatalf("host reopen should bump revision: %d <= %d", reopened.Revision, revBeforeOpen)
	}
	// 成员无需重新加入/恢复：admin 连接仍有效。
	if m, ok := rawFindMember(rawGet(t, admin.c, f.nid), admin.mid); !ok || !m.Online {
		t.Fatalf("admin lost online after host reopen: %+v (ok=%v)", m, ok)
	}
	// 新网络事件：房主重开后的快照中成员在线状态已刷新。
	if m, ok := rawFindMember(rawGet(t, host2, f.nid), player.mid); !ok || !m.Online {
		t.Fatalf("player not online in host's reopened snapshot: %+v (ok=%v)", m, ok)
	}
}

// TestQA04_ClientHostOfflineRestartAndDelete 端到端（真实 client.Manager + 回显后端）：
// 房主真实退出仅其隧道离线；成员（管理员/玩家）隧道 TCP/UDP 仍可用；房主重开恢复；服务端重启全部自动重连恢复；
// Stop/Remove 仅本地语义；只有 DeleteHostNetwork 才销毁网络并让成员终态 NETWORK_DELETED。
func TestQA04_ClientHostOfflineRestartAndDelete(t *testing.T) {
	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA 持久化端到端")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	hostEcho := startQATCPEcho(t, "HOST")
	adminTCPEcho := startQATCPEcho(t, "ADMIN")
	adminUDPEcho := startQAUDPEcho(t, "ADMINUDP:")
	playerTCPEcho := startQATCPEcho(t, "PLAYER")
	playerUDPEcho := startQAUDPEcho(t, "PLAYERUDP:")
	extHost := freeTCPPort(t)
	extAdmin := freeTCPPort(t)
	extAdminUDP := freeUDPPort(t)
	extPlayer := freeTCPPort(t)
	extPlayerUDP := freeUDPPort(t)

	hostSID := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-tun", Protocol: "tcp", LocalPort: hostEcho.port, ExternalPort: extHost})
	admin, adminMID := c.joinAs(t, "AdminPC", newQAFP("qa/dev", "admin"), protocol.RoleAdmin)
	adminSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-tcp", Protocol: "tcp", LocalPort: adminTCPEcho.port, ExternalPort: extAdmin})
	adminUDPSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-udp", Protocol: "udp", LocalPort: adminUDPEcho.port, ExternalPort: extAdminUDP})
	player, playerMID := c.joinAs(t, "PlayerPC", newQAFP("qa/dev", "player"), protocol.RolePlayer)
	playerSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-tcp", Protocol: "tcp", LocalPort: playerTCPEcho.port, ExternalPort: extPlayer})
	playerUDPSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-udp", Protocol: "udp", LocalPort: playerUDPEcho.port, ExternalPort: extPlayerUDP})
	guest, _ := c.joinAs(t, "GuestPC", newQAFP("qa/dev", "guest"), protocol.RoleGuest)

	allTunnelIDs := []string{hostSID, adminSID, adminUDPSID, playerSID, playerUDPSID}
	// diagUDP 仅在 UDP 回显最终失败时采样四端公开状态（在线/快照/ListenErrors/各隧道标志），成功路径不调用。
	diagUDP := func() string {
		hostDiag := qaTunnelDiag(c.host.mgr, c.nid, allTunnelIDs...)
		adminDiag := qaTunnelDiag(admin.mgr, c.nid, allTunnelIDs...)
		playerDiag := qaTunnelDiag(player.mgr, c.nid, allTunnelIDs...)
		guestDiag := qaTunnelDiag(guest.mgr, c.nid, allTunnelIDs...)
		return "host{" + hostDiag() + "} admin{" + adminDiag() + "} player{" + playerDiag() + "} guest{" + guestDiag() + "}"
	}
	// 基线数据面同步屏障：访客公开快照同时看到全部 5 条隧道（含 admin-udp/player-udp）Enabled&&Online 且无 ListenErrors。
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 8*time.Second, "guest snapshot sees all 5 tunnels online/no ListenErrors before baseline", allTunnelIDs...)
	// 基线：访客 TCP 到三位所有者 + UDP 到管理员/玩家；房主作为请求者访问成员隧道。
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extHost), "HOST", []byte("hello-host"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdmin), "ADMIN", []byte("hello-admin"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayer), "PLAYER", []byte("hello-player"))
	tcpEchoTaggedVia(t, loopbackAddr(t, c.host.mgr, c.nid, extAdmin), "ADMIN", []byte("host-requests-admin"))
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdminUDP), []byte("ping-admin-udp"), []byte("ADMINUDP:ping-admin-udp"), diagUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayerUDP), []byte("ping-player-udp"), []byte("PLAYERUDP:ping-player-udp"), diagUDP)

	// ---- 房主真实退出（Manager.Close）：不发送 NETWORK_DELETE；成员保持在线；成员隧道 TCP/UDP 仍可用 ----
	hostVisAddr := loopbackAddr(t, guest.mgr, c.nid, extHost)
	c.host.close()
	// 访客看到房主离线（HostOnline=false）但仍 online。
	qaWaitStatus(t, guest.mgr, c.nid, 8*time.Second, "guest online with host offline", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && !s.HostOnline
	})
	qaWaitStatus(t, admin.mgr, c.nid, 8*time.Second, "admin online with host offline", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && !s.HostOnline
	})
	qaWaitStatus(t, player.mgr, c.nid, 8*time.Second, "player online with host offline", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && !s.HostOnline
	})
	// 房主隧道：访客侧映射撤销，连接失败，且不会到达房主本机回显后端。
	qaWaitTunnel(t, guest.mgr, c.nid, hostSID, 6*time.Second, "host tunnel offline", func(tt protocol.Tunnel) bool { return !tt.Online })
	hitsBefore := hostEcho.hits.Load()
	tcpExpectNoListener(t, hostVisAddr, 4*time.Second)
	if hostEcho.hits.Load() != hitsBefore {
		t.Fatal("failed dial to offline host tunnel reached host backend")
	}
	// 成员隧道就绪屏障：房主离线后访客快照仍须同时看到成员 TCP/UDP 隧道在线且无 ListenErrors，再发回显。
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 6*time.Second, "guest snapshot sees member TCP/UDP tunnels online/no ListenErrors while host offline", adminSID, adminUDPSID, playerSID, playerUDPSID)
	// 成员隧道仍可用（TCP + UDP）。
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdmin), "ADMIN", []byte("after-host-exit-admin"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayer), "PLAYER", []byte("after-host-exit-player"))
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdminUDP), []byte("after-host-exit-admin-udp"), []byte("ADMINUDP:after-host-exit-admin-udp"), diagUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayerUDP), []byte("after-host-exit-player-udp"), []byte("PLAYERUDP:after-host-exit-player-udp"), diagUDP)
	// 成员快照：房主离线、房主隧道离线、成员隧道与成员在线。
	st := qaStatus(t, guest.mgr, c.nid)
	if st.Snapshot.Host.Online || mustTunnel(t, st, hostSID).Online || !mustTunnel(t, st, adminSID).Online || !mustTunnel(t, st, playerSID).Online || !mustTunnel(t, st, adminUDPSID).Online || !mustTunnel(t, st, playerUDPSID).Online {
		t.Fatalf("member snapshot during host offline wrong")
	}
	for _, mid := range []string{adminMID, playerMID} {
		m, ok := qaMember(st, mid)
		if !ok || !m.Online {
			t.Fatalf("member %s not online/kept during host offline: %+v (ok=%v)", qaShort(mid), m, ok)
		}
	}

	// ---- 房主重启（同一数据目录）→ 自动/显式恢复：成员无需重新加入；房主隧道恢复可用 ----
	c.host.reopen("")
	if err := c.host.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("host StartNetwork after reopen: %v", err)
	}
	qaWaitOnline(t, c.host.mgr, c.nid, 12*time.Second)
	qaWaitStatus(t, guest.mgr, c.nid, 8*time.Second, "guest sees host back online", func(s client.NetworkStatus) bool {
		return s.HostOnline && s.Snapshot.Host.Online
	})
	qaWaitTunnelOnline(t, guest.mgr, c.nid, hostSID, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extHost), "HOST", []byte("host-is-back"))
	// 房主重开后的快照能看到成员与全部隧道在线。
	hst := qaWaitStatus(t, c.host.mgr, c.nid, 8*time.Second, "host sees members and tunnels online", func(s client.NetworkStatus) bool {
		if !s.HasSnapshot || !s.Snapshot.Host.Online || len(s.Snapshot.Members) < 3 {
			return false
		}
		for _, tt := range s.Snapshot.Tunnels {
			if !tt.Online {
				return false
			}
		}
		return len(s.Snapshot.Tunnels) == 5
	})
	if !hst.Snapshot.Host.Online {
		t.Fatal("host snapshot not online")
	}

	// ---- 服务端重启：客户端自动重连恢复（房主 NETWORK_OPEN，成员 MEMBER_RESUME），角色/隧道/锁保持；数据面恢复 ----
	// LN-003：不得在停机后立即启动新服务端并仅等待 online —— 停机前遗留的 StateOnline/Connected/HostOnline
	// 旧状态可能立刻满足等待，随后拨号撞上旧连接拆除/重连过渡而偶发 EOF。这里使用显式重启屏障：
	// 先优雅停机 → 等待四个客户端都明确离开旧在线会话（online→reconnecting、Connected=false、HostOnline=false）
	// → 才启动新服务端；之后的 online 必然来自新会话，并额外要求快照 revision 严格大于重启前值。
	restartTargets := []qaReconnectClient{
		{name: "host", mgr: c.host.mgr, nid: c.nid},
		{name: "admin", mgr: admin.mgr, nid: c.nid},
		{name: "player", mgr: player.mgr, nid: c.nid},
		{name: "guest", mgr: guest.mgr, nid: c.nid},
	}
	revBeforeRestart := make(map[string]uint64, len(restartTargets))
	for _, tgt := range restartTargets {
		st, ok := tgt.mgr.Status(tgt.nid)
		if !ok || st.State != client.StateOnline || !st.Connected || !st.HasSnapshot || !st.Snapshot.Host.Online {
			t.Fatalf("%s not online with full snapshot before server restart: ok=%v %+v", tgt.name, ok, st)
		}
		revBeforeRestart[tgt.name] = st.Revision
	}
	env.restartWithClients(restartTargets...)
	for _, tgt := range restartTargets {
		name := tgt.name
		minRev := revBeforeRestart[name] + 1 // 新会话打开/恢复在线必然递增服务端 revision
		qaWaitStatus(t, tgt.mgr, tgt.nid, 20*time.Second, name+" auto-reconnect after server restart (new session, fresh snapshot)", func(s client.NetworkStatus) bool {
			return s.State == client.StateOnline && s.Connected && s.HasSnapshot && s.Snapshot.Host.Online && s.Revision >= minRev
		})
	}
	if qaStatus(t, admin.mgr, c.nid).MyRole != protocol.RoleAdmin || qaStatus(t, player.mgr, c.nid).MyRole != protocol.RolePlayer || qaStatus(t, guest.mgr, c.nid).MyRole != protocol.RoleGuest {
		t.Fatalf("roles not restored after server restart: admin=%v player=%v guest=%v", qaStatus(t, admin.mgr, c.nid).MyRole, qaStatus(t, player.mgr, c.nid).MyRole, qaStatus(t, guest.mgr, c.nid).MyRole)
	}
	// 数据面同步屏障（v0.2.4）：服务端重启后只等某几条（或仅 TCP）隧道 online 不足以保证 UDP 回显就绪。
	// 先等四端公开快照都看到全部 5 条隧道（含 admin-udp/player-udp）Enabled&&Online 且无 ListenErrors，
	// 再发回显；回显超时预算仍为 8s/350ms/60ms，任何隧道离线/监听失败都会让本屏障明确失败并输出诊断。
	for _, tgt := range restartTargets {
		qaWaitTunnelsReady(t, tgt.mgr, c.nid, 12*time.Second, "after server restart "+tgt.name+" snapshot sees all 5 tunnels online/no ListenErrors", allTunnelIDs...)
	}
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extHost), "HOST", []byte("after-server-restart-host"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdmin), "ADMIN", []byte("after-server-restart-admin"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayer), "PLAYER", []byte("after-server-restart-player"))
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdminUDP), []byte("after-server-restart-admin-udp"), []byte("ADMINUDP:after-server-restart-admin-udp"), diagUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extPlayerUDP), []byte("after-server-restart-player-udp"), []byte("PLAYERUDP:after-server-restart-player-udp"), diagUDP)
	// 房主重新 NETWORK_OPEN 对账本地隧道登记：管理员/玩家隧道仍在，未被误删或重复创建。
	rst := qaWaitStatus(t, c.host.mgr, c.nid, 8*time.Second, "host reconciled snapshot after restart", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.HasSnapshot && len(s.Snapshot.Tunnels) == 5
	})
	for _, tt := range rst.Snapshot.Tunnels {
		if !tt.Online {
			t.Fatalf("tunnel %s offline after host reconciliation: %+v", tt.Name, tt)
		}
	}

	// ---- StopNetwork 仅本地：成员记录/隧道保留（离线），再次启动恢复同一成员 ----
	if err := admin.mgr.StopNetwork(c.nid); err != nil {
		t.Fatalf("admin StopNetwork: %v", err)
	}
	qaWaitMember(t, c.host.mgr, c.nid, adminMID, 6*time.Second, "admin offline after StopNetwork", func(m protocol.Member) bool { return !m.Online })
	qaWaitTunnel(t, c.host.mgr, c.nid, adminSID, 6*time.Second, "admin tunnel offline after StopNetwork", func(tt protocol.Tunnel) bool { return !tt.Online && tt.Enabled })
	qaWaitTunnel(t, guest.mgr, c.nid, adminSID, 6*time.Second, "guest mapping removed after admin StopNetwork", func(tt protocol.Tunnel) bool { return !tt.Online })
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, extAdmin), 4*time.Second)
	if err := admin.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("admin StartNetwork: %v", err)
	}
	qaWaitStatus(t, admin.mgr, c.nid, 10*time.Second, "admin online again after StartNetwork", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && s.MyMemberID == adminMID
	})
	qaWaitTunnelsReady(t, admin.mgr, c.nid, 10*time.Second, "admin snapshot sees own TCP+UDP tunnels online/no ListenErrors after StartNetwork", adminSID, adminUDPSID)
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 10*time.Second, "guest snapshot sees admin TCP+UDP tunnels online/no ListenErrors after admin StartNetwork", adminSID, adminUDPSID)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdmin), "ADMIN", []byte("after-admin-restart"))
	if last, ok, err := udpRoundTripVia(t, loopbackAddr(t, guest.mgr, c.nid, extAdminUDP), []byte("after-admin-restart-udp"), []byte("ADMINUDP:after-admin-restart-udp"), 8*time.Second); err != nil || !ok {
		t.Fatalf("admin UDP tunnel after StartNetwork: ok=%v err=%v last=%q; diagnostics: %s", ok, err, last, diagUDP())
	}

	// ---- RemoveNetwork 仅本机：远端成员记录保留（离线），不删除网络/隧道 ----
	tempInv := c.hostInvite(client.TTL1DaySeconds)
	temp, tempSt := c.joinWith(t, tempInv.Code, "TempRemovePC", newQAFP("qa/dev", "temp-remove"))
	if err := temp.mgr.RemoveNetwork(c.nid); err != nil {
		t.Fatalf("temp RemoveNetwork: %v", err)
	}
	if sts := temp.mgr.Statuses(); len(sts) != 0 {
		t.Fatalf("RemoveNetwork left local status: %+v", sts)
	}
	qaWaitMember(t, c.host.mgr, c.nid, tempSt.MyMemberID, 6*time.Second, "temp member record kept offline after RemoveNetwork", func(m protocol.Member) bool { return !m.Online })
	if _, ok := qaTunnel(qaStatus(t, c.host.mgr, c.nid), hostSID); !ok {
		t.Fatal("host tunnel missing after member RemoveNetwork")
	}
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), c.nid, tempSt.MyMemberID); err != nil {
		t.Fatalf("host kick temp: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "temp member removed", func() bool {
		_, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), tempSt.MyMemberID)
		return !ok
	})

	// ---- 只有房主显式 DeleteHostNetwork 才销毁网络：所有成员终态 NETWORK_DELETED；服务端状态清除 ----
	if err := c.host.mgr.DeleteHostNetwork(qaOpCtx(t), c.nid); err != nil {
		t.Fatalf("DeleteHostNetwork: %v", err)
	}
	for name, cl := range map[string]*qaClient{"admin": admin, "player": player, "guest": guest} {
		qaWaitStatus(t, cl.mgr, c.nid, 10*time.Second, name+" terminal NETWORK_DELETED", func(s client.NetworkStatus) bool {
			return s.State == client.StateError && s.Terminal && s.ErrorCode == client.ErrCodeNetworkDeleted
		})
	}
	if _, ok := c.host.mgr.Status(c.nid); ok {
		t.Fatal("host status still present after DeleteHostNetwork")
	}
	stateRaw, err := os.ReadFile(env.stateFilePath())
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	if strings.Contains(string(stateRaw), c.nid) {
		t.Fatal("deleted network id still in persisted state")
	}
	// 成员凭据作废：被删网络成员无法再 StartNetwork（需要新邀请）。
	if err := guest.mgr.StartNetwork(c.nid); err == nil {
		t.Fatal("StartNetwork on deleted network unexpectedly succeeded")
	} else {
		ce := qaClientErr(t, err)
		if ce.Code != client.ErrCodeNeedsInvite && ce.Code != client.ErrCodeNetworkNotFound {
			t.Fatalf("StartNetwork after network deleted error = %s, want NEEDS_INVITE/NETWORK_NOT_FOUND", ce.Code)
		}
	}
	_ = reflect.DeepEqual
}

// mustCreateTunnel 创建隧道并等待其出现在快照中，返回 service_id。
func mustCreateTunnel(t *testing.T, m *client.Manager, nid string, in client.TunnelInput) string {
	t.Helper()
	ctx := qaCtx(t, 10*time.Second)
	st, err := qaWithOp(func() (client.NetworkStatus, error) { return m.CreateTunnel(ctx, nid, in) })
	if err != nil {
		t.Fatalf("CreateTunnel(%s): %v", in.Name, err)
	}
	for _, tt := range st.Snapshot.Tunnels {
		if tt.Name == in.Name {
			return tt.ServiceID.String()
		}
	}
	t.Fatalf("tunnel %s not found in CreateTunnel response snapshot", in.Name)
	return ""
}

// udpRoundTripVia 发送 UDP 载荷并等待期望回复（返回是否成功与最后回复），用于需要错误信息而非立即失败的场景。
func udpRoundTripVia(t *testing.T, addr string, payload, wantReply []byte, d time.Duration) ([]byte, bool, error) {
	t.Helper()
	raddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil, false, err
	}
	conn, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()
	buf := make([]byte, 65535)
	deadline := time.Now().Add(d)
	var last []byte
	for time.Now().Before(deadline) {
		if _, werr := conn.Write(payload); werr != nil {
			return last, false, werr
		}
		_ = conn.SetReadDeadline(time.Now().Add(350 * time.Millisecond))
		n, rerr := conn.Read(buf)
		if rerr == nil {
			last = append([]byte(nil), buf[:n]...)
			if string(last) == string(wantReply) {
				return last, true, nil
			}
		}
		time.Sleep(60 * time.Millisecond)
	}
	return last, false, nil
}

// copyDirFiles 复制目录下全部普通文件（用于模拟“第二个客户端持有同一房主密钥/网络档案”的接管场景）。
func copyDirFiles(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", dst, err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read dir %s: %v", src, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(src, e.Name()))
		if rerr != nil {
			t.Fatalf("read %s/%s: %v", src, e.Name(), rerr)
		}
		if werr := os.WriteFile(filepath.Join(dst, e.Name()), raw, 0o600); werr != nil {
			t.Fatalf("write %s/%s: %v", dst, e.Name(), werr)
		}
	}
}

// TestQA04_ClientHostTakeoverReplaced 端到端：第二个客户端实例使用同一房主数据（建房密钥/网络档案）NETWORK_OPEN
// 同一网络 → 原房主客户端进入终态 REPLACED（不自动重连、不覆盖终态）；成员保持在线且由新宿主继续服务自有隧道；
// 新宿主停止后旧房主仍保持 REPLACED 终态（不会自动抢回）。
func TestQA04_ClientHostTakeoverReplaced(t *testing.T) {
	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA 房主接管客户端")
	echo := startQATCPEcho(t, "TAKEOVER")
	ext := freeTCPPort(t)
	sid := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-takeover", Protocol: "tcp", LocalPort: echo.port, ExternalPort: ext})
	guest, _ := c.joinAs(t, "TakeoverGuestPC", newQAFP("qa/dev", "takeover-guest"), protocol.RoleGuest)
	qaWaitTunnelOnline(t, guest.mgr, c.nid, sid, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, ext), "TAKEOVER", []byte("before-takeover"))

	// 第二个客户端实例：复制原房主数据目录（配置 + DPAPI 密钥 + 本地状态），不同设备名/回环段。
	dir2 := filepath.Join(t.TempDir(), "host2")
	copyDirFiles(t, c.host.dir, dir2)
	base := int(qaClientSeq.Add(1)-1)%240 + 1
	m2, err := client.NewManager(client.Options{
		DataDir:               dir2,
		FingerprintFunc:       newQAFP("qa/dev", "host2-takeover").hash,
		DeviceNameFunc:        func() string { return "Host2TakeoverPC" },
		ConnectTimeout:        6 * time.Second,
		RequestTimeout:        6 * time.Second,
		ReconnectMinDelay:     40 * time.Millisecond,
		ReconnectMaxDelay:     250 * time.Millisecond,
		UDPIdleGrace:          1 * time.Second,
		ListenerRetryInterval: 80 * time.Millisecond,
		EventBuffer:           256,
		LoopbackBase:          base,
	})
	if err != nil {
		t.Fatalf("second host NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m2.Close() })
	if err := m2.StartNetwork(c.nid); err != nil {
		t.Fatalf("second host StartNetwork: %v", err)
	}
	st2 := qaWaitOnline(t, m2, c.nid, 12*time.Second)
	if st2.Role != "host" || st2.MyRole != protocol.RoleHost || st2.Snapshot.Host.DeviceName != "Host2TakeoverPC" {
		t.Fatalf("second host not online as new host: role=%q myrole=%v host=%+v", st2.Role, st2.MyRole, st2.Snapshot.Host)
	}

	// 原房主客户端：EVENT_GOING_AWAY{replaced} → 终态 REPLACED；不会自动重连。
	rep := qaWaitStatus(t, c.host.mgr, c.nid, 8*time.Second, "first host terminal REPLACED", func(s client.NetworkStatus) bool {
		return s.Terminal && s.State == client.StateError && s.ErrorCode == client.ErrCodeReplaced
	})
	if rep.Connected {
		t.Fatalf("first host still Connected after REPLACED: %+v", rep)
	}
	// 成员保持在线；host.online 保持 true，宿主资料为新宿主设备名。
	qaWaitFor(t, 6*time.Second, "guest stays online and sees new host profile", func() bool {
		s := qaStatus(t, guest.mgr, c.nid)
		return s.State == client.StateOnline && s.Connected && s.Snapshot.Host.Online && s.Snapshot.Host.DeviceName == "Host2TakeoverPC"
	})
	// 新宿主接管房主自有隧道：快照在线；访客经新宿主客户端仍可回显。
	qaWaitTunnelOnline(t, m2, c.nid, sid, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, ext), "TAKEOVER", []byte("after-takeover-via-new-host"))
	// 事件驱动屏障：新宿主接管完成、访客公开快照看到新宿主资料在线/新宿主隧道在线并真实回显成功后，
	// 再核对原房主仍为 REPLACED 终态且未自动重连/抢回（取代原来固定的 700ms sleep 观察窗口）。
	if rep2 := qaStatus(t, c.host.mgr, c.nid); rep2.State != client.StateError || !rep2.Terminal || rep2.Connected || rep2.ErrorCode != client.ErrCodeReplaced {
		t.Fatalf("first host state changed after REPLACED (auto-reconnect?): %+v", rep2)
	}

	// 新宿主 StopNetwork：访客看到房主离线；旧房主仍保持 REPLACED 终态，不自动抢回。
	if err := m2.StopNetwork(c.nid); err != nil {
		t.Fatalf("second host StopNetwork: %v", err)
	}
	qaWaitStatus(t, guest.mgr, c.nid, 8*time.Second, "guest sees host offline after new host stops", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && !s.HostOnline
	})
	// 事件驱动屏障：等待访客公开快照中房主隧道离线且回环映射撤销（不可再连接），随后核对旧房主仍为 REPLACED 终态
	//（取代原来固定的 500ms sleep 观察窗口）。
	qaWaitTunnel(t, guest.mgr, c.nid, sid, 8*time.Second, "host tunnel offline after new host stops", func(tt protocol.Tunnel) bool { return !tt.Online })
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, ext), 4*time.Second)
	if s := qaStatus(t, c.host.mgr, c.nid); !s.Terminal || s.State != client.StateError || s.ErrorCode != client.ErrCodeReplaced || s.Connected {
		t.Fatalf("old host changed terminal state after new host stopped: %+v", s)
	}
	// 远端网络仍持久存在（未被停止/接管删除）：新宿主重新 Start 后恢复在线，访客隧道重新可用。
	if err := m2.StartNetwork(c.nid); err != nil {
		t.Fatalf("second host restart network: %v", err)
	}
	qaWaitOnline(t, m2, c.nid, 10*time.Second)
	qaWaitStatus(t, guest.mgr, c.nid, 8*time.Second, "guest sees host online again", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.HostOnline
	})
	qaWaitTunnelOnline(t, m2, c.nid, sid, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, ext), "TAKEOVER", []byte("after-new-host-restart"))
}

// TestQA04_HostTakeoverAndOpenValidationServer 验证房主接管（协议 §5.2）：另一房主会话 NETWORK_OPEN 同一网络 →
// 新会话成为唯一房主绑定、旧会话失去该网络绑定、活动中继流以 OWNER_OFFLINE 回收、host.online 保持 true、
// 成员保持在线；旧会话若无其它网络则收 EVENT_GOING_AWAY{replaced} 并 ConnErrGoingAway，若仍管理其它网络则继续；
// 同时校验 NETWORK_OPEN 的改名/资料覆盖与字段校验。
func TestQA04_HostTakeoverAndOpenValidationServer(t *testing.T) {
	t.Run("single_network_takeover", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 接管网络")
		hostTun := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 31001, 53001)
		guest := f.join(t, "takeover-guest", protocol.RoleGuest)

		// 旧房主持有来自 guest 的活动中继流。
		gst := guest.c.openRelayStream(t, f.nid, hostTun, "tcp")
		oldH, hello := f.host.acceptRelayStream(t, 5*time.Second)
		if hello.ServiceID != hostTun || hello.NetworkID != f.nid {
			t.Fatalf("old host STREAM_HELLO wrong: %+v", hello)
		}
		// 先写一段数据确认流处于活动状态。
		if _, err := gst.Write([]byte("before-takeover")); err != nil {
			t.Fatalf("requester write before takeover: %v", err)
		}
		buf := make([]byte, len("before-takeover"))
		_ = oldH.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(oldH, buf); err != nil {
			t.Fatalf("old host read before takeover: %v", err)
		}

		// 第二个房主连接（同一建房密钥认证）NETWORK_OPEN 同一网络 → 接管 + 改名/新宿主资料。
		host2 := env.dialRaw(t)
		host2.hostLogin(env)
		taken := callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "RawHost2PC", Nickname: " 新宿主 ", Name: "QA 接管后的网络"}).Network
		if taken.Name != "QA 接管后的网络" || taken.Host.DeviceName != "RawHost2PC" || taken.Host.Nickname != "新宿主" || !taken.Host.Online || len(taken.Members) != 1 || !taken.Members[0].Online {
			t.Fatalf("takeover response snapshot wrong: %+v", taken)
		}
		if tt := rawTunnelMust(t, taken, hostTun); !tt.Online || tt.OwnerType != "host" {
			t.Fatalf("host tunnel after takeover should stay online under new host binding: %+v", tt)
		}
		// 旧连接：收到 GOING_AWAY{replaced} 后 ConnErrGoingAway 关闭；活动请求者流以 OWNER_OFFLINE 重置。
		gaFrame := f.host.waitEvent(protocol.TypeEventGoingAway, 5*time.Second)
		var ga protocol.GoingAwayEvent
		if err := protocol.DecodePayload(gaFrame, &ga); err != nil || ga.Reason != "replaced" {
			t.Fatalf("old host GOING_AWAY wrong: %+v err=%v", ga, err)
		}
		f.host.expectClosed(protocol.ConnErrGoingAway, 5*time.Second)
		readExpectStreamReset(t, gst, protocol.RelayErrOwnerOffline)
		_ = oldH.Close()

		// 事件驱动屏障：旧连接关闭后立刻让成员经新宿主完成一次真实中继流收发（新宿主绑定与成员在线必须已生效，
		// 旧连接关闭不得影响成员请求）；随后再读取成员视角快照，取代原来固定的 120ms sleep 观察窗口。
		rawStreamExchange(t, guest.c, host2, f.nid, hostTun, []byte("guest→new-host"), []byte("new-host→guest"))
		// 成员保持在线；host.online 保持 true；新宿主资料/网络名生效；不会因旧连接关闭而离线。
		gview := rawGet(t, guest.c, f.nid)
		if !gview.Host.Online || gview.Host.DeviceName != "RawHost2PC" || gview.Host.Nickname != "新宿主" || gview.Name != "QA 接管后的网络" {
			t.Fatalf("member view after takeover wrong: host=%+v name=%q", gview.Host, gview.Name)
		}
		if m, ok := rawFindMember(gview, guest.mid); !ok || !m.Online {
			t.Fatalf("member went offline after host takeover: %+v (ok=%v)", m, ok)
		}

		// 旧房主会话已关闭 → 其连接不可用（新连接未 OPEN 前访问该网络 → NETWORK_NOT_FOUND）。
		host3 := env.dialRaw(t)
		host3.hostLogin(env)
		callErrAPI(t, host3, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: f.nid}, protocol.CodeNetworkNotFound)
		callErrAPI(t, host3, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "x"}, protocol.CodeNetworkNotFound)

		// NETWORK_OPEN 字段/目标校验。
		callErrAPI(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "bad\nname"}, protocol.CodeBadRequest)
		callErrAPI(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "RawHost2PC", Name: "bad name "}, protocol.CodeBadRequest)
		callErrAPI(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: "RawHost2PC", Nickname: strings.Repeat("汉", 9)}, protocol.CodeBadRequest)
		callErrAPI(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: protocol.NetworkID{}, DeviceName: "RawHost2PC"}, protocol.CodeBadRequest)
		callErrAPI(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: qaNewNetworkID(t), DeviceName: "RawHost2PC"}, protocol.CodeNetworkNotFound)
		// 失败请求不改变已有状态。
		after := rawGet(t, host2, f.nid)
		if after.Name != "QA 接管后的网络" || after.Host.Nickname != "新宿主" || after.Host.DeviceName != "RawHost2PC" {
			t.Fatalf("failed NETWORK_OPEN mutated state: %+v", after.Host)
		}
	})

	t.Run("takeover_one_of_multiple_networks_keeps_old_host_for_others", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 多网络接管 A")
		nidA := f.nid
		nidB := qaNewNetworkID(t)
		// 旧房主同一连接管理 A、B 两个网络（B 由同一房主会话 NETWORK_CREATE 绑定，与 A 共用房主连接）。
		stB := callOK[protocol.NetworkData](t, f.host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nidB, Name: "QA 多网络接管 B", DeviceName: "RawHostPC"}).Network
		if stB.Revision != 1 || stB.Name != "QA 多网络接管 B" {
			t.Fatalf("second network create wrong: %+v", stB)
		}
		tunA, tunB := qaNewServiceID(t), qaNewServiceID(t)
		rawCreateTunnel(t, f.host, nidA, tunA, "A-tcp", "tcp", 31101, 53101)
		rawCreateTunnel(t, f.host, nidB, tunB, "B-tcp", "tcp", 31102, 53102)
		guestA := f.join(t, "multi-guest", protocol.RoleGuest)
		// guest 加入 B（用 A 中房主身份创建的邀请记录？邀请属于各网络；用 B 中房主邀请）。
		guestBKey := qaNewInviteKey(t)
		callOK[protocol.InviteData](t, f.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nidB, KeyHash: guestBKey.Hash(), TTLSeconds: 86400})
		// 新连接上的另一个成员加入 B。
		gb := env.dialRawHello(t)
		authB := callOK[protocol.MemberAuthData](t, gb, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: nidB, InviteKey: guestBKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("multi-guest-b"), DeviceName: "MultiGuestBPC"})
		_ = authB

		// 第二个房主连接接管 A（不触碰 B）。
		host2 := env.dialRaw(t)
		host2.hostLogin(env)
		callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: nidA, DeviceName: "RawHost2PC", Nickname: "二号宿主"})
		// 旧房主连接仍绑定 B：先经旧连接做正向 RPC（对 B 的 rawGet 成功）并核对对 A 的请求已为 NETWORK_NOT_FOUND——
		// 这是事件驱动屏障（证明旧连接仍存活且 A 绑定已解除），随后再检查未收到 GOING_AWAY/连接未被关闭，
		// 取代原来固定的 150ms sleep 观察窗口。
		callErrAPI(t, f.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nidA}, protocol.CodeNetworkNotFound)
		callErrAPI(t, f.host, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: nidA}, protocol.CodeNetworkNotFound)
		if got := rawGet(t, f.host, nidB); got.Name != "QA 多网络接管 B" {
			t.Fatalf("old host lost network B: %+v", got)
		}
		select {
		case ev := <-f.host.events:
			if ev.Type == protocol.TypeEventGoingAway {
				t.Fatal("old host connection received GOING_AWAY although it still manages network B")
			}
		default:
		}
		if f.host.conn.Context().Err() != nil {
			t.Fatal("old host connection was closed although it still manages network B")
		}
		// 新宿主只管理 A：对 B 的请求 → NETWORK_NOT_FOUND。
		if got := rawGet(t, host2, nidA); got.Host.DeviceName != "RawHost2PC" || got.Host.Nickname != "二号宿主" || !got.Host.Online {
			t.Fatalf("new host A view wrong: %+v", got.Host)
		}
		callErrAPI(t, host2, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nidB}, protocol.CodeNetworkNotFound)
		// A 的流由新宿主接受；B 的流仍由旧宿主接受（旧连接保持可用）。
		rawStreamExchange(t, guestA.c, host2, nidA, tunA, []byte("guest→host2(A)"), []byte("host2(A)→guest"))
		rawStreamExchange(t, gb, f.host, nidB, tunB, []byte("memberB→oldhost(B)"), []byte("oldhost(B)→memberB"))
		// 成员视角：A 的 host 资料为新宿主；B 仍为旧宿主资料。
		aView := rawGet(t, guestA.c, nidA)
		if aView.Host.DeviceName != "RawHost2PC" || aView.Host.Nickname != "二号宿主" {
			t.Fatalf("network A host profile wrong after takeover: %+v", aView.Host)
		}
		if bView := rawGet(t, gb, nidB); bView.Host.DeviceName != "RawHostPC" || bView.Host.Nickname != "" {
			t.Fatalf("network B host profile unexpectedly changed by takeover of A: %+v", bView.Host)
		}
	})
}
