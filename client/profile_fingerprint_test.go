package client

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestNicknameAndDeviceNameSync 覆盖全局昵称（trim/宽度/可重复/可清空）、只读设备名、房主与成员资料实时同步、
// 离线期间变更在重连后同步，以及快照/事件驱动的本地缓存更新。
func TestNicknameAndDeviceNameSync(t *testing.T) {
	c := newCluster(t, "nick")
	nid := c.nid
	host := c.host

	// 房主设置全局昵称（含首尾空白 → 规范化），在线后 PROFILE_UPDATE 立即更新快照。
	if norm, err := host.mgr.SetNickname("  房主大人  "); err != nil || norm != "房主大人" {
		t.Fatalf("host SetNickname: %q %v", norm, err)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "host snapshot nickname", func(s NetworkStatus) bool {
		return s.Snapshot.Host.Nickname == "房主大人" && s.Snapshot.Host.DeviceName == "HostPC-Test"
	})

	// Alice 加入：快照带房主昵称/设备名；Alice 的昵称先为空（展示回退设备名）。
	alice, ast := c.join(t, "AlicePC", newFP("test/nick-alice"))
	aliceID := ast.MyMemberID
	if ast.Snapshot.Host.Nickname != "房主大人" || ast.Snapshot.Host.DeviceName != "HostPC-Test" {
		t.Fatalf("alice snapshot host profile wrong: %+v", ast.Snapshot.Host)
	}
	if mem, _ := ast.FindMember(aliceID); mem.Nickname != "" || mem.DeviceName != "AlicePC" {
		t.Fatalf("alice member profile wrong: %+v", mem)
	}
	// 成员设置全局昵称 → 房主实时收到（成员快照/事件）。
	if norm, err := alice.mgr.SetNickname(" 小爱 "); err != nil || norm != "小爱" {
		t.Fatalf("alice SetNickname: %q %v", norm, err)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "host sees alice nickname", func(s NetworkStatus) bool {
		m, ok := s.FindMember(aliceID)
		return ok && m.Nickname == "小爱" && m.DeviceName == "AlicePC"
	})
	if mem, _ := alice.mgr.Statuses()[0].FindMember(aliceID); mem.Nickname != "小爱" {
		t.Fatalf("alice own snapshot nickname not updated: %+v", mem)
	}

	// 昵称全局可重复：Bob 在加入前设置同名昵称，加入时携带 → 两个成员同名。
	bobFP := newFP("test/nick-bob")
	bob := newTestClient(t, c.env, bobFP, "BobPC")
	if norm, err := bob.mgr.SetNickname("小爱"); err != nil || norm != "小爱" {
		t.Fatalf("bob offline SetNickname: %q %v", norm, err)
	}
	inv := c.newInvite(t, TTL1DaySeconds)
	bst := bob.importInvite(inv.Code)
	bobID := bst.MyMemberID
	if mem, _ := bst.FindMember(bobID); mem.Nickname != "小爱" || mem.DeviceName != "BobPC" {
		t.Fatalf("join must carry global nickname: %+v", mem)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "host sees duplicate nicknames", func(s NetworkStatus) bool {
		a, _ := s.FindMember(aliceID)
		b, _ := s.FindMember(bobID)
		return a.Nickname == "小爱" && b.Nickname == "小爱" && a.DeviceName == "AlicePC" && b.DeviceName == "BobPC"
	})

	// 清空昵称：成员清空后展示回退只读设备名（昵称省略）；房主看到 nickname 为空而 device_name 保留。
	if norm, err := alice.mgr.SetNickname("   "); err != nil || norm != "" {
		t.Fatalf("alice clear nickname: %q %v", norm, err)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "host sees alice nickname cleared", func(s NetworkStatus) bool {
		m, ok := s.FindMember(aliceID)
		return ok && m.Nickname == "" && m.DeviceName == "AlicePC"
	})
	if norm, err := host.mgr.SetNickname(""); err != nil || norm != "" {
		t.Fatalf("host clear nickname: %q %v", norm, err)
	}
	waitStatus(t, bob.mgr, nid, 3*time.Second, "bob sees host nickname cleared", func(s NetworkStatus) bool {
		return s.Snapshot.Host.Nickname == "" && s.Snapshot.Host.DeviceName == "HostPC-Test"
	})
	// 非法昵称不改变已有昵称与快照。
	if _, err := host.mgr.SetNickname("一二三四五六七八九"); ErrorCode(err) != ErrCodeInvalidNickname {
		t.Fatalf("host invalid nickname: %v", err)
	}
	if mem, _ := bob.mgr.Statuses()[0].FindMember(bobID); mem.Nickname != "小爱" {
		t.Fatalf("bob nickname changed unexpectedly: %+v", mem)
	}

	// 离线期间：Alice 关闭客户端后在本地修改全局昵称；房主也修改昵称（Bob 在线收到）。
	if err := alice.mgr.Close(); err != nil {
		t.Fatalf("alice close: %v", err)
	}
	alice.mgr = alice.openManager()
	if norm, err := alice.mgr.SetNickname("离线新昵称"); err != nil || norm != "离线新昵称" {
		t.Fatalf("alice offline SetNickname: %q %v", norm, err)
	}
	if norm, err := host.mgr.SetNickname("新房主名"); err != nil || norm != "新房主名" {
		t.Fatalf("host SetNickname while alice offline: %q %v", norm, err)
	}
	waitStatus(t, bob.mgr, nid, 3*time.Second, "bob sees host new nickname", func(s NetworkStatus) bool {
		return s.Snapshot.Host.Nickname == "新房主名"
	})
	// 重连：成员恢复后自动 PROFILE_UPDATE 同步离线期间的全局昵称；同时收到房主新昵称与新快照。
	alice.mgr.StartEnabled()
	waitOnline(t, alice.mgr, nid)
	waitStatus(t, host.mgr, nid, 4*time.Second, "host sees alice offline nickname after reconnect", func(s NetworkStatus) bool {
		m, ok := s.FindMember(aliceID)
		return ok && m.Nickname == "离线新昵称"
	})
	if st, _ := alice.mgr.Status(nid); st.Snapshot.Host.Nickname != "新房主名" {
		t.Fatalf("alice snapshot host nickname after reconnect = %q, want 新房主名", st.Snapshot.Host.Nickname)
	}

	// 房主重连（关闭→重开）时 NETWORK_OPEN 携带当前全局昵称，成员看到的最新房主资料保持一致。
	if err := host.mgr.Close(); err != nil {
		t.Fatalf("host close: %v", err)
	}
	host.mgr = host.openManager()
	host.mgr.StartEnabled()
	waitOnline(t, host.mgr, nid)
	waitStatus(t, alice.mgr, nid, 5*time.Second, "alice sees host online with nickname", func(s NetworkStatus) bool {
		return s.HostOnline && s.Snapshot.Host.Nickname == "新房主名" && s.Snapshot.Host.DeviceName == "HostPC-Test"
	})
	// 房主重开后成员缓存与资料仍在（成员未重新加入）。
	if st, _ := host.mgr.Status(nid); len(st.Snapshot.Members) != 2 {
		t.Fatalf("members lost after host reconnect: %d", len(st.Snapshot.Members))
	}
}

// readClientConfig 读取数据目录中的非敏感配置文件。
func readClientConfig(t *testing.T, dir string) config.ClientConfig {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var cfg config.ClientConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse config.json: %v", err)
	}
	return cfg
}

// TestFingerprintBindingChangeAndMultiNetwork 覆盖：指纹哈希上报与本地绑定缓存、原始标识不落盘/不上送、
// 同网络同指纹仅一个成员（FINGERPRINT_IN_USE）、本机指纹变化自动作废旧成员凭据并进入终态且不自动重连、
// 旧服务端记录保留给管理员踢出（踢出后旧指纹永久拉黑）、新指纹凭新邀请码以新设备身份加入、
// 同一客户端加入多个网络各有独立成员身份/设备种子/回环地址。
func TestFingerprintBindingChangeAndMultiNetwork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	c := newCluster(t, "fp")
	nid := c.nid
	host := c.host

	aliceFP := newFP("test/alice-device-guid", "00112233-4455-6677-8899-aabbccddeeff")
	alice := newTestClient(t, c.env, aliceFP, "AliceFP-PC")
	inv := c.newInvite(t, TTL1DaySeconds)
	ast := alice.importInvite(inv.Code)
	oldMID := ast.MyMemberID
	if ast.MyRole != protocol.RoleGuest || oldMID == "" {
		t.Fatalf("alice join status wrong: %+v", ast)
	}
	fpAStr, err := alice.mgr.FingerprintHash()
	if err != nil || fpAStr != protocol.HashDeviceFingerprint("test/alice-device-guid", "00112233-4455-6677-8899-aabbccddeeff").String() {
		t.Fatalf("fingerprint hash mismatch: %q err=%v", fpAStr, err)
	}
	// 本地档案绑定加入时的指纹哈希（只有哈希；无原始分量）。
	cfg := readClientConfig(t, alice.dir)
	if len(cfg.Networks) != 1 || cfg.Networks[0].FingerprintHash.String() != fpAStr || cfg.Networks[0].MemberID.String() != oldMID {
		t.Fatalf("local profile binding wrong: %+v", cfg.Networks)
	}
	cfgRaw, _ := os.ReadFile(filepath.Join(alice.dir, "config.json"))
	if bytes.Contains(cfgRaw, []byte("alice-device-guid")) || bytes.Contains(cfgRaw, []byte("00112233-4455-6677-8899-aabbccddeeff")) {
		t.Fatalf("config.json must not contain raw fingerprint components")
	}
	alice.mgr.mu.Lock()
	seedHex := alice.mgr.secrets.DeviceSeeds[nid].String()
	inviteKeyHex := alice.mgr.secrets.InviteKeys[nid].String()
	alice.mgr.mu.Unlock()
	if seedHex == "" || seedHex == "0000000000000000000000000000000000000000000000000000000000000000" {
		t.Fatalf("device seed not saved for member identity")
	}
	if bytes.Contains(cfgRaw, []byte(seedHex)) || bytes.Contains(cfgRaw, []byte(inviteKeyHex)) {
		t.Fatalf("config.json must not contain device seed or invite keys")
	}
	// 敏感字段文件存在且（Windows DPAPI 下）不含明文种子/指纹分量。
	secretFile := "secrets.json"
	if runtime.GOOS == "windows" {
		secretFile = "secrets.dat"
	}
	secretPath := filepath.Join(alice.dir, secretFile)
	if runtime.GOOS == "windows" {
		if _, statErr := os.Stat(secretPath); statErr != nil {
			t.Fatalf("secret store file missing: %v", statErr)
		}
		secRaw, rerr := os.ReadFile(secretPath)
		if rerr != nil {
			t.Fatalf("read secret store: %v", rerr)
		}
		if bytes.Contains(secRaw, []byte(seedHex)) || bytes.Contains(secRaw, []byte("alice-device-guid")) || bytes.Contains(secRaw, []byte("00112233-4455-6677-8899-aabbccddeeff")) {
			t.Fatalf("DPAPI secret store must not expose plaintext seed/raw fingerprint")
		}
	}

	// 同网络同指纹第二个加入 → FINGERPRINT_IN_USE（即使不同邀请码/不同客户端数据目录）。
	same := newTestClient(t, c.env, newFP("test/alice-device-guid", "00112233-4455-6677-8899-aabbccddeeff"), "OtherAlicePC")
	inv2 := c.newInvite(t, TTL1DaySeconds)
	if _, ierr := same.mgr.ImportInvite(ctx, inv2.Code, ImportOptions{}); ErrorCode(ierr) != protocol.CodeFingerprintInUse {
		t.Fatalf("same fingerprint second join: code=%s (%v), want FINGERPRINT_IN_USE", ErrorCode(ierr), ierr)
	}
	if len(same.mgr.Statuses()) != 0 {
		t.Fatalf("failed join must not create local profile")
	}

	// 本机指纹变化：关闭→重开（启动即比对）→ 自动作废本地旧成员凭据并进入终态 FINGERPRINT_CHANGED。
	if err := alice.mgr.Close(); err != nil {
		t.Fatalf("alice close: %v", err)
	}
	aliceFP.set("test/alice-device-guid-v2", "00112233-4455-6677-8899-aabbccddeeff")
	alice.mgr = alice.openManager()
	st, _ := alice.mgr.Status(nid)
	if !st.Terminal || st.State != StateError || st.ErrorCode != ErrCodeFingerprintChanged {
		t.Fatalf("fingerprint change should immediately terminate: state=%s terminal=%v code=%s msg=%q", st.State, st.Terminal, st.ErrorCode, st.StatusMessage)
	}
	if st.MyRole != 0 || st.MyMemberID != "" || st.OwnInvite != nil {
		t.Fatalf("local identity not invalidated: role=%v member=%q", st.MyRole, st.MyMemberID)
	}
	cfg2 := readClientConfig(t, alice.dir)
	if len(cfg2.Networks) != 1 {
		t.Fatalf("profile should remain (invalidated) after fingerprint change: %+v", cfg2.Networks)
	}
	p2 := cfg2.Networks[0]
	if !p2.MemberID.IsZero() || p2.MemberRole != 0 || !p2.FingerprintHash.IsZero() || p2.OwnInvite != nil || len(p2.Tunnels) != 0 {
		t.Fatalf("invalidated profile still carries member credentials: %+v", p2)
	}
	alice.mgr.mu.Lock()
	seedAfter := alice.mgr.secrets.DeviceSeeds[nid]
	_, hadInviteKey := alice.mgr.secrets.InviteKeys[nid]
	alice.mgr.mu.Unlock()
	if !seedAfter.IsZero() || hadInviteKey {
		t.Fatalf("device seed/invite material not cleared after fingerprint change")
	}
	// 不应自动重连；显式 StartNetwork 要求新邀请码。
	if _, ok := alice.mgr.CurrentInvite(nid); ok {
		t.Fatalf("no invite should be available for invalidated identity")
	}
	shortCtx, shortCancel := context.WithTimeout(ctx, 300*time.Millisecond)
	_ = alice.mgr.WaitReady(shortCtx, nid)
	shortCancel()
	if st2, _ := alice.mgr.Status(nid); st2.State != StateError || st2.Connected {
		t.Fatalf("fingerprint-changed network must not auto reconnect: %s connected=%v", st2.State, st2.Connected)
	}
	if serr := alice.mgr.StartNetwork(nid); ErrorCode(serr) != ErrCodeNeedsInvite {
		t.Fatalf("StartNetwork after invalidation: code=%s (%v), want NEEDS_INVITE", ErrorCode(serr), serr)
	}
	// 持久化终态：再重开仍是同一终态（不会重新尝试连接）。
	if err := alice.mgr.Close(); err != nil {
		t.Fatalf("close terminal manager: %v", err)
	}
	alice.mgr = alice.openManager()
	if st3, _ := alice.mgr.Status(nid); !st3.Terminal || st3.ErrorCode != ErrCodeFingerprintChanged {
		t.Fatalf("terminal fingerprint state not persisted across restart: %+v", st3)
	}

	// 旧服务端记录保留（离线）供管理员/房主踢出；其设备指纹为旧指纹。
	waitStatus(t, host.mgr, nid, 5*time.Second, "host sees old alice offline", func(s NetworkStatus) bool {
		m, ok := s.FindMember(oldMID)
		return ok && !m.Online && len(s.Snapshot.Members) == 1
	})
	if _, err := host.mgr.KickMember(ctx, nid, oldMID); err != nil {
		t.Fatalf("host kick old member record: %v", err)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "old member removed after kick", func(s NetworkStatus) bool {
		_, ok := s.FindMember(oldMID)
		return !ok && len(s.Snapshot.Members) == 0
	})

	// 新邀请码 + 新指纹：以新设备身份加入（新 member_id、新设备种子），旧指纹被永久拉黑。
	inv3 := c.newInvite(t, TTL1DaySeconds)
	ast2 := alice.importInvite(inv3.Code)
	newMID := ast2.MyMemberID
	if ast2.Terminal || ast2.MyRole != protocol.RoleGuest || newMID == "" || newMID == oldMID {
		t.Fatalf("rejoin with new fingerprint wrong: %+v", ast2)
	}
	fpBStr, _ := alice.mgr.FingerprintHash()
	if fpBStr == fpAStr {
		t.Fatalf("fingerprint hash did not change")
	}
	cfg3 := readClientConfig(t, alice.dir)
	if cfg3.Networks[0].FingerprintHash.String() != fpBStr || cfg3.Networks[0].MemberID.String() != newMID {
		t.Fatalf("new profile binding wrong: %+v", cfg3.Networks[0])
	}
	alice.mgr.mu.Lock()
	newSeed := alice.mgr.secrets.DeviceSeeds[nid]
	alice.mgr.mu.Unlock()
	if newSeed.String() == seedHex {
		t.Fatalf("new device identity should use a fresh device seed")
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "host sees new alice identity", func(s NetworkStatus) bool {
		m, ok := s.FindMember(newMID)
		return ok && m.Online && m.Role == protocol.RoleGuest
	})
	// 旧指纹（即使新邀请码）→ DEVICE_BANNED（踢出即永久拉黑）。
	oldDevice := newTestClient(t, c.env, newFP("test/alice-device-guid", "00112233-4455-6677-8899-aabbccddeeff"), "OldAlicePC")
	inv4 := c.newInvite(t, TTL1DaySeconds)
	if _, ierr := oldDevice.mgr.ImportInvite(ctx, inv4.Code, ImportOptions{}); ErrorCode(ierr) != protocol.CodeDeviceBanned {
		t.Fatalf("banned old fingerprint join: code=%s (%v), want DEVICE_BANNED", ErrorCode(ierr), ierr)
	}

	// 同一客户端加入多个网络：第二个网络各自独立成员身份/设备种子/回环地址，使用同一设备指纹。
	ctx2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
	defer cancel2()
	net2, err := host.mgr.CreateHostNetwork(ctx2, c.env.addr, "第二网络")
	if err != nil {
		t.Fatalf("CreateHostNetwork second: %v", err)
	}
	if net2.NetworkID == nid || net2.MyRole != protocol.RoleHost || len(host.mgr.Statuses()) != 2 {
		t.Fatalf("second host network wrong: %+v", net2)
	}
	inv5, err := host.mgr.GenerateInvite(ctx2, net2.NetworkID, TTL3DaysSeconds)
	if err != nil {
		t.Fatalf("GenerateInvite net2: %v", err)
	}
	st2 := alice.importInvite(inv5.Code)
	if st2.MyRole != protocol.RoleGuest || st2.MyMemberID == "" || st2.MyMemberID == newMID || st2.NetworkID == nid {
		t.Fatalf("second network identity wrong: %+v", st2)
	}
	if st2.LoopbackIP == ast2.LoopbackIP || st2.LoopbackIP == "" {
		t.Fatalf("networks must have distinct loopback IPs: %q vs %q", st2.LoopbackIP, ast2.LoopbackIP)
	}
	alice.mgr.mu.Lock()
	seed2 := alice.mgr.secrets.DeviceSeeds[st2.NetworkID]
	seed1 := alice.mgr.secrets.DeviceSeeds[nid]
	alice.mgr.mu.Unlock()
	if seed2.IsZero() || seed2 == seed1 {
		t.Fatalf("each member network must have independent device seed")
	}
	sts := alice.mgr.Statuses()
	if len(sts) != 2 {
		t.Fatalf("alice should have 2 networks, got %d", len(sts))
	}
	for _, s := range sts {
		if s.State != StateOnline || s.MyRole != protocol.RoleGuest {
			t.Fatalf("multi-network status not online guest: %s %v", s.State, s.MyRole)
		}
	}
	if got, _ := alice.mgr.FingerprintHash(); got != fpBStr {
		t.Fatalf("fingerprint hash is machine-wide (same for all networks)")
	}
	// 同一指纹可在不同网络各自拥有成员身份（不冲突）。
	waitStatus(t, host.mgr, net2.NetworkID, 3*time.Second, "host sees alice in net2", func(s NetworkStatus) bool {
		m, ok := s.FindMember(st2.MyMemberID)
		return ok && m.Online && m.Role == protocol.RoleGuest
	})
	// 同网络重复导入（有效身份）→ 恢复既有身份，不产生新成员。
	inv6 := c.newInvite(t, TTL1DaySeconds)
	again := alice.importInvite(inv6.Code)
	if again.MyMemberID != newMID || again.State != StateOnline {
		t.Fatalf("re-import with valid identity should resume same member: %+v", again)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "net1 still has single alice", func(s NetworkStatus) bool {
		return len(s.Snapshot.Members) == 1 && s.Snapshot.Members[0].MemberID.String() == newMID
	})

	// 客户端重启（同一数据目录）：两个网络都自动恢复在线，身份/种子保持不变。
	if err := alice.mgr.Close(); err != nil {
		t.Fatalf("alice close: %v", err)
	}
	alice.mgr = alice.openManager()
	alice.mgr.StartEnabled()
	waitOnline(t, alice.mgr, nid)
	waitOnline(t, alice.mgr, net2.NetworkID)
	if st, _ := alice.mgr.Status(nid); st.MyMemberID != newMID {
		t.Fatalf("identity changed across restart: %+v", st)
	}
	if st, _ := alice.mgr.Status(net2.NetworkID); st.MyMemberID != st2.MyMemberID {
		t.Fatalf("net2 identity changed across restart")
	}
}
