package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func TestStatePersistenceAcrossRestart(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "persist-net")
	netID := fx.networkID
	adminC, adminIdent, adminID := fx.addMember(t, "p-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	playerC, playerIdent, playerID := fx.addMember(t, "p-player", "PlayerPC", "玩家", protocol.RolePlayer)
	_, guestIdent, guestID := fx.addMember(t, "p-guest", "GuestPC", "访客", protocol.RoleGuest)
	dgC, dgIdent, dgID := fx.addMember(t, "p-demoted", "DemotedPC", "降级者", protocol.RolePlayer)

	// 房主替换邀请码：旧码终端（replaced），新码 active（604800s）。
	oldHostInviteKey := fx.hostKey
	newHostKey := newInviteKey(t)
	inviteCreate(t, fx.host, netID, newHostKey, 604800)
	fx.hostKey = newHostKey
	// 管理员/玩家各自 active 邀请。
	adminKey := newInviteKey(t)
	inviteCreate(t, adminC, netID, adminKey, 86400)
	playerKey := newInviteKey(t)
	playerInv := inviteCreate(t, playerC, netID, playerKey, 600)

	// 隧道：房主、管理员、玩家（2 条）。
	hostSvc, adminSvc, playerSvc1, playerSvc2 := newServiceID(t), newServiceID(t), newServiceID(t), newServiceID(t)
	tunnelCreate(t, fx.host, netID, hostSvc, "host-svc", "tcp", 25565, 30001)
	tunnelCreate(t, adminC, netID, adminSvc, "admin-svc", "tcp", 25566, 30002)
	env.clock.Advance(time.Second)
	tunnelCreate(t, playerC, netID, playerSvc1, "player-tcp", "tcp", 25567, 30003)
	env.clock.Advance(time.Second)
	tunnelCreate(t, playerC, netID, playerSvc2, "player-udp", "udp", 25568, 30004)
	// 房主锁定管理员隧道（host 级锁）。
	env.clock.Advance(time.Second)
	hostLock := tunnelLock(t, fx.host, netID, adminSvc)
	hostLockAt := mustTunnel(t, hostLock, adminSvc).Lock.LockedAt

	// 降级者作为玩家创建 2 条隧道；管理员锁定其中 TCP 隧道后房主将其降为访客 → 保留 + 历史 admin 锁。
	dgSvc1, dgSvc2 := newServiceID(t), newServiceID(t)
	tunnelCreate(t, dgC, netID, dgSvc1, "dg-tcp", "tcp", 25570, 30006)
	tunnelCreate(t, dgC, netID, dgSvc2, "dg-udp", "udp", 25571, 30007)
	env.clock.Advance(time.Second)
	adminLock := tunnelLock(t, adminC, netID, dgSvc1)
	adminLockAt := mustTunnel(t, adminLock, dgSvc1).Lock.LockedAt
	setRole(t, fx.host, netID, dgID, protocol.RoleGuest)

	// 配额：新管理员建 3 条 TCP 隧道后降为玩家 → 最旧一条 quota_disabled。
	qC, qIdent, qID := fx.addMember(t, "p-quota", "QuotaAdminPC", "配额管理员", protocol.RoleAdmin)
	q1, q2, q3 := newServiceID(t), newServiceID(t), newServiceID(t)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q1, "q-old", "tcp", 25601, 31001)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q2, "q-mid", "tcp", 25602, 31002)
	env.clock.Advance(time.Second)
	tunnelCreate(t, qC, netID, q3, "q-new", "tcp", 25603, 31003)
	setRole(t, fx.host, netID, qID, protocol.RolePlayer)

	// 离线成员被踢：产生永久封禁指纹。
	offC, offIdent, offData := fx.joinMember(t, "p-kicked", "KickedPC", "被踢")
	_ = offC
	callOK[protocol.NetworkData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: offData.MemberID})

	// 捕获重启前的权威快照与可见邀请列表。
	before := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	invitesBefore := inviteList(t, fx.host, netID)
	if len(before.Members) != 5 || len(before.Tunnels) != 9 || len(invitesBefore) != 4 {
		t.Fatalf("pre-restart fixture unexpected: members=%d tunnels=%d invites=%d", len(before.Members), len(before.Tunnels), len(invitesBefore))
	}

	// 磁盘状态文件：v2、0600、仅含元数据/哈希，绝不含密钥明文/种子/私钥。
	rawState, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	mustMode(t, env.cfg.StateFile, 0o600)
	stDisk, err := config.ParseServerState(rawState)
	if err != nil {
		t.Fatalf("ParseServerState: %v", err)
	}
	if stDisk.Version != 2 || len(stDisk.Networks) != 1 {
		t.Fatalf("persisted state header unexpected: version=%d networks=%d", stDisk.Version, len(stDisk.Networks))
	}
	for _, secret := range []string{
		env.hostKey, "glhost_", newHostKey.String(), adminKey.String(), playerKey.String(),
		adminIdent.seed.String(), playerIdent.seed.String(), guestIdent.seed.String(), dgIdent.seed.String(), qIdent.seed.String(), offIdent.seed.String(),
		"machine-guid", "device_seed", "private_key", "invite_key\"",
	} {
		if strings.Contains(string(rawState), secret) {
			t.Fatalf("state file leaks sensitive material %q", secret)
		}
	}
	// 状态文件保存了封禁指纹与邀请 key_hash（内部比对/去重用哈希，属允许元数据）。
	pn := persistedNetworkByID(stDisk, netID)
	if pn == nil {
		t.Fatal("network missing from persisted state")
	}
	if len(pn.BannedFingerprints) != 1 || pn.BannedFingerprints[0].FingerprintHash != offIdent.fingerprint {
		t.Fatalf("persisted banned fingerprints unexpected: %+v", pn.BannedFingerprints)
	}
	if pn.Tunnels[0].Online {
		t.Fatal("persisted tunnels must have online=false")
	}

	// ---- 重启（同一配置/同一 state_file） ----
	env = env.restart(t)
	// env.restart 已关闭旧服务端；旧客户端连接均已失效。

	// 新房主连接 HOST_AUTH + NETWORK_OPEN：恢复网络与宿主资料，revision 继续递增（host.online false→true）。
	host2 := newHostClient(t, env)
	opened := openNetwork(t, host2, netID, "HostPC", "房主", "")
	if !opened.Host.Online || opened.Name != before.Name || opened.Revision != before.Revision+1 {
		t.Fatalf("recovered snapshot header unexpected: name=%q online=%v rev=%d (before %d)", opened.Name, opened.Host.Online, opened.Revision, before.Revision)
	}
	// OPEN 总是用请求资料覆盖宿主资料并刷新 host.last_seen_at=now。
	if opened.Host.DeviceName != before.Host.DeviceName || opened.Host.Nickname != before.Host.Nickname || opened.Host.LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("host profile not restored: %+v vs %+v", opened.Host, before.Host)
	}
	// 全部成员恢复为离线，但角色/资料/时间戳完全恢复。
	if len(opened.Members) != len(before.Members) {
		t.Fatalf("members count after restart = %d, want %d", len(opened.Members), len(before.Members))
	}
	for _, bm := range before.Members {
		am := findMember(opened, bm.MemberID)
		if am == nil {
			t.Fatalf("member %s missing after restart", bm.MemberID)
		}
		if am.Online || am.Role != bm.Role || am.DeviceName != bm.DeviceName || am.Nickname != bm.Nickname || am.JoinedAt != bm.JoinedAt || am.LastSeenAt != bm.LastSeenAt {
			t.Fatalf("member %s not restored correctly: got %+v want %+v (online must be false)", bm.MemberID, *am, bm)
		}
	}
	// 全部隧道恢复（参数/所有者/启停/锁/配额/保留标记/时间戳）；在线状态按当前在线所有者重算：
	// 房主隧道在线；成员隧道全部离线（所有者尚离线）。
	for _, bt := range before.Tunnels {
		at := findTunnel(opened, bt.ServiceID)
		if at == nil {
			t.Fatalf("tunnel %s missing after restart", bt.ServiceID)
		}
		wantOnline := bt.OwnerType == protocol.OwnerTypeHost && bt.Enabled && bt.Lock == nil && !bt.QuotaDisabled && !bt.GuestRetained
		if at.Online != wantOnline || at.Name != bt.Name || at.Protocol != bt.Protocol || at.LocalPort != bt.LocalPort || at.ExternalPort != bt.ExternalPort ||
			at.OwnerType != bt.OwnerType || at.OwnerID != bt.OwnerID || at.Enabled != bt.Enabled || at.QuotaDisabled != bt.QuotaDisabled || at.GuestRetained != bt.GuestRetained ||
			at.CreatedAt != bt.CreatedAt || at.UpdatedAt != bt.UpdatedAt {
			t.Fatalf("tunnel %s not restored correctly: got %+v want %+v (wantOnline=%v)", bt.ServiceID, *at, bt, wantOnline)
		}
		if (bt.Lock == nil) != (at.Lock == nil) {
			t.Fatalf("tunnel %s lock presence mismatch: got %+v want %+v", bt.ServiceID, at.Lock, bt.Lock)
		}
		if bt.Lock != nil && (*at.Lock != *bt.Lock) {
			t.Fatalf("tunnel %s lock mismatch: got %+v want %+v", bt.ServiceID, *at.Lock, *bt.Lock)
		}
	}
	// 邀请记录（元数据、状态、时间戳）完全恢复；过期派生按同一时钟一致。
	invitesAfterOpen := inviteList(t, host2, netID)
	if len(invitesAfterOpen) != len(invitesBefore) {
		t.Fatalf("invites count after restart = %d, want %d", len(invitesAfterOpen), len(invitesBefore))
	}
	for i := range invitesBefore {
		if invitesAfterOpen[i] != invitesBefore[i] {
			t.Fatalf("invite[%d] not restored: got %+v want %+v", i, invitesAfterOpen[i], invitesBefore[i])
		}
	}
	// 具体关键状态：host 级锁、admin 级锁、guest_retained、quota_disabled。
	if tun := mustTunnel(t, opened, adminSvc); tun.Lock == nil || tun.Lock.Level != protocol.LockLevelHost || tun.Lock.LockedAt != hostLockAt {
		t.Fatalf("host-level lock not restored: %+v", tun.Lock)
	}
	if tun := mustTunnel(t, opened, dgSvc1); !tun.GuestRetained || tun.Enabled || tun.QuotaDisabled || tun.Lock == nil || tun.Lock.Level != protocol.LockLevelAdmin || tun.Lock.ActorID != adminID || tun.Lock.LockedAt != adminLockAt {
		t.Fatalf("guest-retained tunnel with historical admin lock not restored: %+v", *tun)
	}
	if tun := mustTunnel(t, opened, dgSvc2); !tun.GuestRetained || tun.Enabled || tun.QuotaDisabled || tun.Lock != nil {
		t.Fatalf("guest-retained tunnel not restored: %+v", *tun)
	}
	if tun := mustTunnel(t, opened, q1); !tun.QuotaDisabled || !tun.Enabled || tun.Online {
		t.Fatalf("quota-disabled tunnel not restored: %+v", *tun)
	}
	if tun := mustTunnel(t, opened, q2); tun.QuotaDisabled || !tun.Enabled || tun.Online {
		t.Fatalf("exempt-but-owner-offline tunnel unexpected: %+v", *tun)
	}
	if tun := mustTunnel(t, opened, hostSvc); !tun.Online || !tun.Enabled {
		t.Fatalf("host tunnel should be online after host OPEN: %+v", *tun)
	}

	// ---- 成员 MEMBER_RESUME 恢复在线与角色；其隧道恢复可路由 ----
	resumeAs := func(ident *memberIdentity, memberID protocol.MemberID, wantRole protocol.Role) *testClient {
		t.Helper()
		c := env.dial(t)
		d := c.resume(netID, memberID, ident.seed, ident.fingerprint)
		if d.MemberID != memberID || d.Role != wantRole {
			t.Fatalf("resume %s: got member=%s role=%v, want role=%v", memberID, d.MemberID, d.Role, wantRole)
		}
		return c
	}
	admin2 := resumeAs(adminIdent, adminID, protocol.RoleAdmin)
	player2 := resumeAs(playerIdent, playerID, protocol.RolePlayer)
	guest2 := resumeAs(guestIdent, guestID, protocol.RoleGuest)
	dg2 := resumeAs(dgIdent, dgID, protocol.RoleGuest)
	q2C := resumeAs(qIdent, qID, protocol.RolePlayer)
	_, _, _ = admin2, guest2, dg2

	// 被踢成员的指纹已持久拉黑：重启后 MEMBER_RESUME 与 MEMBER_JOIN 均 DEVICE_BANNED。
	cBanned := env.dial(t)
	resp, err := cBanned.resumeResp(netID, offData.MemberID, offIdent.seed, offIdent.fingerprint)
	if err != nil {
		t.Fatalf("resume call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	cBanned.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	cBannedJoin := env.dial(t)
	resp, err = cBannedJoin.joinResp(netID, offIdent, newHostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeDeviceBanned)
	cBannedJoin.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 恢复后最终快照：所有成员在线；按公式重算在线状态。
	final := callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	for _, bm := range before.Members {
		fm := findMember(final, bm.MemberID)
		if fm == nil || !fm.Online || fm.Role != bm.Role {
			t.Fatalf("member %s should be online with restored role: %+v", bm.MemberID, fm)
		}
	}
	if !final.Host.Online {
		t.Fatal("host should stay online")
	}
	if tun := mustTunnel(t, final, adminSvc); tun.Online || tun.Lock == nil || tun.Lock.Level != protocol.LockLevelHost {
		t.Fatalf("host-locked admin tunnel should remain locked offline after resume: %+v", *tun)
	}
	for _, sid := range []protocol.ServiceID{playerSvc1, playerSvc2} {
		if tun := mustTunnel(t, final, sid); !tun.Enabled || !tun.Online || tun.QuotaDisabled || tun.GuestRetained {
			t.Fatalf("player tunnel %s should be online after resume: %+v", sid, *tun)
		}
	}
	for _, sid := range []protocol.ServiceID{dgSvc1, dgSvc2} {
		if tun := mustTunnel(t, final, sid); tun.Online || tun.Enabled || !tun.GuestRetained {
			t.Fatalf("guest-retained tunnel %s must stay offline after owner resume: %+v", sid, *tun)
		}
	}
	if tun := mustTunnel(t, final, q1); tun.Online || !tun.QuotaDisabled || !tun.Enabled {
		t.Fatalf("quota-disabled tunnel q1 must stay offline after resume: %+v", *tun)
	}
	if tun := mustTunnel(t, final, q2); !tun.Online || tun.QuotaDisabled {
		t.Fatalf("exempt q2 should be online after owner resume: %+v", *tun)
	}
	if tun := mustTunnel(t, final, q3); !tun.Online || tun.QuotaDisabled {
		t.Fatalf("exempt q3 should be online after owner resume: %+v", *tun)
	}
	_ = player2
	_ = q2C

	// 持久化的 active 邀请码重启后仍有效：房主新码与玩家 600s 码均可加入为访客；被替换旧码仍 INVITE_INVALID。
	joinC := env.dial(t)
	jd := joinC.join(netID, newMemberIdentity(t, "PostRestartHostInvited", "post-host-invited"), newHostKey)
	if jd.Role != protocol.RoleGuest {
		t.Fatalf("host active invite after restart produced role %d", jd.Role)
	}
	joinC2 := env.dial(t)
	jd2 := joinC2.join(netID, newMemberIdentity(t, "PostRestartPlayerInvited", "post-player-invited"), playerKey)
	if jd2.Role != protocol.RoleGuest {
		t.Fatalf("player active invite after restart produced role %d", jd2.Role)
	}
	cOldKey := env.dial(t)
	resp, err = cOldKey.joinResp(netID, newMemberIdentity(t, "OldHostKeyPostRestart", "post-old-host-key"), oldHostInviteKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInviteInvalid)
	cOldKey.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 管理员邀请仍 active（虽被 host 级锁不影响邀请）；用管理员邀请加入为访客。
	joinC3 := env.dial(t)
	jd3 := joinC3.join(netID, newMemberIdentity(t, "PostRestartAdminInvited", "post-admin-invited"), adminKey)
	if jd3.Role != protocol.RoleGuest {
		t.Fatalf("admin active invite after restart produced role %d", jd3.Role)
	}
	_ = playerInv
}

func TestMemoryModeRestartLosesState(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.StateFile = "" })
	fx := setupNetwork(t, env, "memory-net")
	_, _, _ = fx.joinMember(t, "mem-member", "MemPC", "")
	env = env.restart(t)
	// 内存模式重启后没有任何持久网络：旧 network_id 既不能 OPEN，旧邀请码也不能加入。
	host2 := newHostClient(t, env)
	callErr(t, host2, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: fx.networkID, DeviceName: "HostPC"}, protocol.CodeNetworkNotFound)
	c := env.dial(t)
	resp, err := c.joinResp(fx.networkID, newMemberIdentity(t, "mem-late", "mem-late"), fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeNetworkNotFound)
	if _, err := os.Stat(filepath.Join(env.dir, "data", "state.json")); !os.IsNotExist(err) {
		t.Fatalf("memory-only mode must not write state file (err=%v)", err)
	}
}

func TestLegacyV1AndCorruptStateRefused(t *testing.T) {
	base := newTestEnv(t, nil)
	// 关闭基础服务端，释放 state 文件路径（Shutdown 会写空 v2 状态）。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := base.srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	statePath := base.cfg.StateFile
	attempt := func(name, content string, wantIs error) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(statePath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg := *base.cfg
		cfg.Listen = "127.0.0.1:0"
		srv, err := New(&cfg, Options{Logger: testLogger(), Now: base.clock.Now})
		if err == nil {
			_ = srv.Shutdown(context.Background())
			t.Fatalf("%s: New unexpectedly succeeded", name)
		}
		if wantIs != nil && !errors.Is(err, wantIs) {
			t.Fatalf("%s: error %v is not %v", name, err, wantIs)
		}
		// 旧/损坏文件绝不被覆盖或修复。
		got, rerr := os.ReadFile(statePath)
		if rerr != nil {
			t.Fatalf("%s: read state after refused startup: %v", name, rerr)
		}
		if string(got) != content {
			t.Fatalf("%s: refused startup modified the state file", name)
		}
	}
	attempt("v1_state", `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"legacy"}],"saved_at":1800000000}`, config.ErrUnsupportedStateVersion)
	attempt("v1_like_rooms_without_version", `{"rooms":[]}`, config.ErrUnsupportedStateVersion)
	attempt("future_version", `{"version":3,"networks":[]}`, config.ErrUnsupportedStateVersion)
	attempt("corrupt_json", `{"version":2,"networks":[`, config.ErrInvalidState)
	attempt("invalid_v2_invariant", `{"version":2,"networks":[{"network_id":"00000000000000000000000000000000","name":"x","revision":1,"host_profile":{"device_name":"Host"},"members":[],"tunnels":[],"invites":[],"banned_fingerprints":[],"created_at":1,"updated_at":1}]}`, config.ErrInvalidState)

	// state_file 路径是目录/不可读 → 明确报错（不当作空状态，不覆盖）。
	dirState := filepath.Join(base.dir, "state-dir")
	if err := os.MkdirAll(dirState, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := *base.cfg
	cfg.StateFile = dirState
	cfg.Listen = "127.0.0.1:0"
	if srv, err := New(&cfg, Options{Logger: testLogger(), Now: base.clock.Now}); err == nil {
		_ = srv.Shutdown(context.Background())
		t.Fatal("New with directory as state_file unexpectedly succeeded")
	}
	// 有效的空 v2 状态可正常启动；不存在的 state_file 视为空状态。
	cfg.StateFile = filepath.Join(base.dir, "data", "fresh.json")
	srv, err := New(&cfg, Options{Logger: testLogger(), Now: base.clock.Now})
	if err != nil {
		t.Fatalf("New with absent state file: %v", err)
	}
	_ = srv.Shutdown(context.Background())

	// 旧版 v1 配置被明确拒绝（LoadServer/Validate）。
	v1Cfg := filepath.Join(base.dir, "server-v1.json")
	if err := os.WriteFile(v1Cfg, []byte(`{"version":1,"listen":"0.0.0.0:443","cert_file":"c","key_file":"k","host_public_key":"`+base.cfg.HostPublicKey.String()+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadServer(v1Cfg); err == nil || !strings.Contains(err.Error(), "unsupported server config version") {
		t.Fatalf("v1 config error unexpected: %v", err)
	}
}

func TestPersistFailureReturnsInternal(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "persist-fail")
	netID := fx.networkID
	// 破坏 state_file 路径：把文件替换为非空目录（原子 rename 必然失败）。
	if err := os.Remove(env.cfg.StateFile); err != nil {
		t.Fatalf("remove state file: %v", err)
	}
	if err := os.Mkdir(env.cfg.StateFile, 0o700); err != nil {
		t.Fatalf("mkdir state blocker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.cfg.StateFile, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	// 1) 创建网络：落盘失败 → INTERNAL；内存回滚，NETWORK_GET 不可见。
	newNet := newNetworkID(t)
	callErr(t, fx.host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: newNet, Name: "fail-net", DeviceName: "HostPC"}, protocol.CodeInternal)
	callErr(t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: newNet}, protocol.CodeNetworkNotFound)

	// 2) 邀请创建：INTERNAL；邀请列表不变（无新记录）。
	beforeInv := inviteList(t, fx.host, netID)
	callErr(t, fx.host, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: netID, KeyHash: newInviteKey(t).Hash(), TTLSeconds: 0}, protocol.CodeInternal)
	if after := inviteList(t, fx.host, netID); len(after) != len(beforeInv) {
		t.Fatalf("failed invite create changed visible list: %d -> %d", len(beforeInv), len(after))
	}

	// 3) 隧道创建：INTERNAL；网络快照回滚（revision 与隧道集合不变）。
	beforeSnap := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	badSvc := newServiceID(t)
	callErr(t, fx.host, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: netID, ServiceID: badSvc, Name: "fail-svc", Protocol: "tcp", LocalPort: 1, ExternalPort: 30091}, protocol.CodeInternal)
	afterSnap := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network
	if afterSnap.Revision != beforeSnap.Revision || findTunnel(afterSnap, badSvc) != nil {
		t.Fatalf("failed tunnel create not rolled back: rev %d->%d tunnel=%+v", beforeSnap.Revision, afterSnap.Revision, findTunnel(afterSnap, badSvc))
	}

	// 4) 成员加入：INTERNAL 并以 ConnErrAuthFailed 关闭；成员记录/会话未建立。
	joinC := env.dial(t)
	resp, err := joinC.joinResp(netID, newMemberIdentity(t, "FailJoinPC", "persist-fail-join"), fx.hostKey)
	if err != nil {
		t.Fatalf("join call: %v", err)
	}
	mustRespError(t, resp, protocol.CodeInternal)
	joinC.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	if snap := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network; len(snap.Members) != 0 {
		t.Fatalf("failed join left member in memory: %+v", snap.Members)
	}
	// 5) 房主连接断开等离线处理落盘失败只记录日志，不 panic、不影响进程。
	_ = fx.host.conn.CloseWithError(0, "host offline after failure")
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		for _, n := range env.srv.networks {
			if n.host != nil {
				return false
			}
		}
		return true
	})
	// 连接关闭后的服务端仍能响应 PING（其它连接）。
	cPing := env.dial(t)
	cPing.hello()
	callOK[protocol.PingData](t, cPing, protocol.TypePing, &protocol.PingRequest{})
}

func TestShutdownGracefulGoingAwayAndRestart(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "shutdown-net")
	netID := fx.networkID
	mC, mIdent, mData := fx.joinMember(t, "shutdown-member", "MemberPC", "成员")
	svc := newServiceID(t)
	tunnelCreate(t, fx.host, netID, svc, "shutdown-svc", "tcp", 25565, 30001)
	revBefore := callOK[protocol.NetworkData](t, fx.host, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: netID}).Network.Revision

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := env.srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	// 全部已认证连接收到 EVENT_GOING_AWAY{reason:"server shutdown", reconnect_after_ms:1500} 后以 ConnErrGoingAway 关闭。
	for _, c := range []*testClient{fx.host, mC} {
		f := c.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		var ga protocol.GoingAwayEvent
		if err := protocol.DecodePayload(f, &ga); err != nil {
			t.Fatalf("decode going away: %v", err)
		}
		if ga.Reason != "server shutdown" || ga.ReconnectAfterMS != 1500 {
			t.Fatalf("going away payload = %+v", ga)
		}
		c.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	}
	// 停机前已落盘：state_file 为有效 v2，网络/成员/邀请/隧道保留，revision 不因停机递增。
	st, err := config.LoadServerState(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("LoadServerState after shutdown: %v", err)
	}
	pn := persistedNetworkByID(st, netID)
	if pn == nil || pn.Revision != revBefore || len(pn.Members) != 1 || len(pn.Tunnels) != 1 || len(pn.Invites) != 1 {
		t.Fatalf("state after graceful shutdown unexpected: %+v", pn)
	}

	// 再次启动：网络/成员/隧道/邀请全部恢复，可重新 OPEN/RESUME 并继续使用。
	env = env.restart(t)
	host2 := newHostClient(t, env)
	opened := openNetwork(t, host2, netID, "HostPC", "房主", "")
	if opened.Name != "shutdown-net" || len(opened.Members) != 1 || len(opened.Tunnels) != 1 || opened.Revision != revBefore+1 {
		t.Fatalf("recovered after shutdown unexpected: %+v", opened)
	}
	if tun := mustTunnel(t, opened, svc); !tun.Online || !tun.Enabled {
		t.Fatalf("host tunnel not online after restart/OPEN: %+v", *tun)
	}
	m2 := env.dial(t)
	resumed := m2.resume(netID, mData.MemberID, mIdent.seed, mIdent.fingerprint)
	if resumed.Role != protocol.RoleGuest || !findMember(resumed.Network, mData.MemberID).Online {
		t.Fatalf("member resume after server restart unexpected: %+v", resumed)
	}
	// 邀请码仍有效：新成员可加入为访客。
	c3 := env.dial(t)
	j := c3.join(netID, newMemberIdentity(t, "AfterShutdownGuestPC", "shutdown-late-guest"), fx.hostKey)
	if j.Role != protocol.RoleGuest {
		t.Fatalf("join after restart role = %d", j.Role)
	}
}

func TestNewConfigAndCertErrors(t *testing.T) {
	base := newTestEnv(t, nil)
	if _, err := New(nil, Options{}); err == nil {
		t.Fatal("New(nil) should fail")
	}
	// TLS 证书/私钥缺失或与配置不匹配 → 明确错误。
	cfg := *base.cfg
	cfg.CertFile = filepath.Join(base.dir, "missing.crt.pem")
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("New with missing cert should fail")
	}
	cfg = *base.cfg
	cfg.KeyFile = cfg.CertFile // 证书 PEM 当作私钥 → 加载失败
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("New with mismatched key should fail")
	}
	// 非法配置（版本/范围）→ 错误。
	cfg = *base.cfg
	cfg.Version = 1
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("New with v1 config should fail")
	}
	cfg = *base.cfg
	cfg.Limits.MaxControlPayload = 1024
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("New with out-of-range limits should fail")
	}
}
