package client

import (
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestOwnInviteExpiryClearsLocalMaterial 验证自己的邀请码过期后本地明文/摘要被清除并持久化（不再可分享）。
func TestOwnInviteExpiryClearsLocalMaterial(t *testing.T) {
	dir := t.TempDir()
	fp := mustFP(t, "test/own-invite-expiry")
	m, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "ExpPC" }})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	nid, _ := protocol.NewNetworkID()
	iid, _ := protocol.NewInviteID()
	var fpNonZero protocol.Fingerprint
	fpNonZero[0] = 0xAB
	var key protocol.InviteKey
	key[0] = 0x42
	now := m.nowUnix()
	m.mu.Lock()
	m.cfg.Hosts = append(m.cfg.Hosts, config.HostProfile{ServerAddress: "relay.example.com:443", ServerFingerprint: fpNonZero, CreatedAt: now})
	m.cfg.Networks = append(m.cfg.Networks, config.NetworkProfile{
		NetworkID: nid, Name: "过期邀请测试", Role: config.RoleHost, ServerAddress: "relay.example.com:443", ServerFingerprint: fpNonZero,
		LoopbackIP: "127.77.0.1", Enabled: false, DeviceName: "ExpPC",
		OwnInvite: &config.InviteProfile{InviteID: iid, TTLSeconds: protocol.InviteTTL1DaySeconds, ExpiresAt: now + 100, CreatedAt: now},
		CreatedAt: now,
	})
	m.secrets.InviteKeys = map[string]protocol.InviteKey{nid.String(): key}
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.mu.Unlock()
		t.Fatalf("save config: %v", err)
	}
	if err := m.store.saveSecrets(m.secrets); err != nil {
		m.mu.Unlock()
		t.Fatalf("save secrets: %v", err)
	}
	// 服务端时钟领先 → 记录已过期。
	m.serverOffset = 1000
	m.mu.Unlock()

	m.maintenanceTick()
	m.mu.Lock()
	p := m.cfg.Networks[0]
	_, keyExists := m.secrets.InviteKeys[nid.String()]
	m.mu.Unlock()
	if p.OwnInvite != nil || keyExists {
		t.Fatalf("expired own invite material not cleared: own=%v keyExists=%v", p.OwnInvite != nil, keyExists)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	// 重新打开（读盘）：清除结果已持久化，配置仍合法。
	m2, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "ExpPC" }})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer m2.Close()
	m2.mu.Lock()
	defer m2.mu.Unlock()
	if len(m2.cfg.Networks) != 1 || m2.cfg.Networks[0].OwnInvite != nil {
		t.Fatalf("expired own invite not cleared on disk: %+v", m2.cfg.Networks)
	}
	if _, ok := m2.secrets.InviteKeys[nid.String()]; ok {
		t.Fatalf("expired invite key still in secret store")
	}
}

func mustFP(t *testing.T, parts ...string) *fpBox {
	t.Helper()
	return newFP(parts...)
}

func TestKnownProtocolVectors(t *testing.T) {
	// 文档固化向量：HashDeviceFingerprint("gamelink-test/machine-guid", "00112233-4455-6677-8899-aabbccddeeff")。
	got := protocol.HashDeviceFingerprint("gamelink-test/machine-guid", "00112233-4455-6677-8899-aabbccddeeff").String()
	if got != "1751e6f2e5229e3c77600d9231b81f1b44375bd3bf9cec78519d47396ebff5db" {
		t.Fatalf("known fingerprint vector mismatch: %s", got)
	}
}

func TestWindowsFingerprintPartsAndNormalization(t *testing.T) {
	// MachineGuid 大小写/空白规范化 → 作为首要分量。
	parts, err := windowsFingerprintParts("  00112233-4455-6677-8899-AABBCCDDEEFF  ", "", "")
	if err != nil {
		t.Fatalf("parts: %v", err)
	}
	if len(parts) != 1 || parts[0] != "windows/machine-guid:00112233-4455-6677-8899-aabbccddeeff" {
		t.Fatalf("unexpected parts: %v", parts)
	}

	// MachineGuid + SMBIOS UUID 同时可得 → 两者共同参与。
	uuidRaw := []byte{0x33, 0x22, 0x11, 0x00, 0x55, 0x44, 0x77, 0x66, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	uuidText := formatSMBIOSUUID(uuidRaw)
	if uuidText != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Fatalf("formatSMBIOSUUID = %q", uuidText)
	}
	parts, err = windowsFingerprintParts("guid-a", uuidText, "deadbeef")
	if err != nil {
		t.Fatalf("parts: %v", err)
	}
	if len(parts) != 2 || parts[0] != "windows/machine-guid:guid-a" || parts[1] != "windows/smbios-uuid:"+uuidText {
		t.Fatalf("unexpected parts: %v", parts)
	}
	h1, err := windowsFingerprintHash("guid-a", uuidText, "deadbeef")
	if err != nil || h1.IsZero() {
		t.Fatalf("hash: %v", err)
	}
	if h1 != protocol.HashDeviceFingerprint(parts...) {
		t.Fatalf("hash must equal HashDeviceFingerprint(normalized parts)")
	}
	// 卷序列号仅在两者都不可得时参与：可读 MachineGuid 时不因卷序列号变化而改变指纹。
	h2, err := windowsFingerprintHash("guid-a", uuidText, "00000001")
	if err != nil || h2 != h1 {
		t.Fatalf("volume serial must not affect fingerprint when MachineGuid+SMBIOS available")
	}

	// 占位 SMBIOS UUID（全零/全 FF/常见占位文本）被忽略，回落卷序列号。
	for _, placeholder := range []string{"", "00000000-0000-0000-0000-000000000000", "ffffffff-ffff-ffff-ffff-ffffffffffff", "Not Settable", "Not Present", "Default string", "To be filled by O.E.M."} {
		if v := normalizeSMBIOSUUID(placeholder); v != "" {
			t.Fatalf("placeholder %q not rejected: %q", placeholder, v)
		}
	}
	for _, placeholder := range []string{"", "0", "00000000", "00000000-0000", "\x01\x02"} {
		if v := normalizeMachineGUID(placeholder); v != "" {
			t.Fatalf("machine guid placeholder %q not rejected: %q", placeholder, v)
		}
	}
	parts, err = windowsFingerprintParts("", "Not Settable", " 1A2B3C4D ")
	if err != nil {
		t.Fatalf("volume fallback: %v", err)
	}
	if len(parts) != 1 || parts[0] != "windows/system-volume-serial:1a2b3c4d" {
		t.Fatalf("unexpected fallback parts: %v", parts)
	}
	hVS, err := windowsFingerprintHash("", "", "1a2b3c4d")
	if err != nil || hVS.IsZero() || hVS == h1 {
		t.Fatalf("volume fallback hash invalid")
	}
	// 全部不可得 → 明确错误（不生成易变指纹）。
	if _, err := windowsFingerprintParts("", "", "00000000"); err == nil {
		t.Fatalf("expected error when no stable identifiers available")
	}

	// 文本形式 UUID（去分隔/花括号）规范化。
	for _, in := range []string{"{00112233-4455-6677-8899-AABBCCDDEEFF}", "00112233445566778899aabbccddeeff", "00112233:4455:6677:8899:aabbccddeeff"} {
		if v := normalizeSMBIOSUUID(in); v != "00112233-4455-6677-8899-aabbccddeeff" {
			t.Fatalf("normalizeSMBIOSUUID(%q) = %q", in, v)
		}
	}
	if v := normalizeSMBIOSUUID("not-a-uuid"); v != "" {
		t.Fatalf("invalid uuid accepted: %q", v)
	}
}

// buildSyntheticSMBIOS 构造含 BIOS(type0) + System Information(type1, UUID) 的合成 SMBIOS 原始表缓冲区。
func buildSyntheticSMBIOS(uuidRaw []byte) []byte {
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header[4:8], 0) // 先占位
	var table []byte
	// type 0：BIOS Information，长度 4 字节 + 两个 NUL 结束空字符串集。
	type0 := []byte{0, 4, 0x00, 0x00}
	type0 = append(type0, 0x00, 0x00)
	table = append(table, type0...)
	// type 1：System Information，长度 0x19；UUID 位于结构起始 +8..+24。
	type1 := make([]byte, 0x19)
	type1[0] = 1
	type1[1] = 0x19
	binary.LittleEndian.PutUint16(type1[2:4], 0x0001)
	copy(type1[8:24], uuidRaw)
	type1 = append(type1, 0x00, 0x00)
	table = append(table, type1...)
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(table)))
	return append(header, table...)
}

func TestParseSMBIOSUUIDFromRawTable(t *testing.T) {
	uuidRaw := []byte{0x33, 0x22, 0x11, 0x00, 0x55, 0x44, 0x77, 0x66, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	buf := buildSyntheticSMBIOS(uuidRaw)
	if got := parseSMBIOSUUID(buf); got != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Fatalf("parseSMBIOSUUID = %q", got)
	}
	// 全零/全 FF UUID → 空串（视为不可用）。
	zeros := make([]byte, 16)
	if got := parseSMBIOSUUID(buildSyntheticSMBIOS(zeros)); got != "" {
		t.Fatalf("all-zero uuid accepted: %q", got)
	}
	ffs := make([]byte, 16)
	for i := range ffs {
		ffs[i] = 0xff
	}
	if got := parseSMBIOSUUID(buildSyntheticSMBIOS(ffs)); got != "" {
		t.Fatalf("all-ff uuid accepted: %q", got)
	}
	// 过短/畸形缓冲区不得 panic。
	for _, bad := range [][]byte{nil, {}, make([]byte, 8), {1, 2, 3}, {0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 1, 0x19}} {
		_ = parseSMBIOSUUID(bad)
	}
}

func TestSanitizeDeviceNameAndFallback(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  MyPC  ", "MyPC"},
		{"PC\x00Name", "PCName"},
		{"A\tB\nC", "ABC"},
		{"\x01\x02", ""},
		{"   ", ""},
		{"", ""},
		{"合法设备名-123", "合法设备名-123"},
	}
	for _, c := range cases {
		if got := sanitizeDeviceName(c.in); got != c.want {
			t.Fatalf("sanitizeDeviceName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := strings.Repeat("a", 100)
	if got := sanitizeDeviceName(long); len(got) != protocol.MaxNameBytes || !protocol.ValidName(got) {
		t.Fatalf("long name truncation: len=%d valid=%v", len(got), protocol.ValidName(got))
	}
	cjk := strings.Repeat("电", 40) // 120 bytes
	got := sanitizeDeviceName(cjk)
	if len(got) > protocol.MaxNameBytes || !protocol.ValidName(got) || len(got)%3 != 0 {
		t.Fatalf("cjk truncation invalid: len=%d %q", len(got), got)
	}
	if sanitizeDeviceName(string([]byte{0xff, 0xfe})) != "" {
		t.Fatalf("invalid utf8 should be rejected")
	}
	re := regexp.MustCompile(`^Windows-PC-[0-9a-f]{4}$`)
	for i := 0; i < 20; i++ {
		fb := fallbackDeviceName()
		if !re.MatchString(fb) || !protocol.ValidName(fb) {
			t.Fatalf("fallback name invalid: %q", fb)
		}
	}
}

func TestDeviceNameAutoReadOnlyFallbackStable(t *testing.T) {
	dir := t.TempDir()
	fp := mustFP(t, "test/device-name")
	// 采集失败（返回非法/空）→ 回退 Windows-PC-xxxx 并持久化（重开保持稳定）。
	m1, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "\x00\x01" }})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	name1 := m1.DeviceName()
	if !reDeviceFallback.MatchString(name1) {
		t.Fatalf("expected fallback Windows-PC-xxxx, got %q", name1)
	}
	_ = m1.Close()
	m2, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "" }})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := m2.DeviceName(); got != name1 {
		t.Fatalf("fallback device name not stable: %q != %q", got, name1)
	}
	_ = m2.Close()

	dir2 := t.TempDir()
	m3, err := NewManager(Options{DataDir: dir2, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "  My\x07Computer  " }})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer m3.Close()
	if got := m3.DeviceName(); got != "MyComputer" {
		t.Fatalf("sanitized device name = %q, want MyComputer", got)
	}
}

var reDeviceFallback = regexp.MustCompile(`^Windows-PC-[0-9a-f]{4}$`)

func TestSetNicknameValidationPersistenceAndClear(t *testing.T) {
	dir := t.TempDir()
	fp := mustFP(t, "test/nick")
	m, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "NickPC" }})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if m.Nickname() != "" {
		t.Fatalf("initial nickname should be empty")
	}
	ok := []struct{ in, want string }{
		{"  小明  ", "小明"},
		{"abcdefghijklmnop", "abcdefghijklmnop"}, // 16 ASCII
		{"一二三四五六七八", "一二三四五六七八"},                 // 8 汉字 = 16 列
		{"ＡＢＣＤＥＦＧＨ", "ＡＢＣＤＥＦＧＨ"},                 // 8 全角 = 16 列
		{"😀😀😀😀😀😀😀😀", "😀😀😀😀😀😀😀😀"},                 // 8 emoji = 16 列
		{"👨‍👩‍👧‍👦", "👨‍👩‍👧‍👦"},                   // ZWJ 簇宽 2
		{"❤️", "❤️"},                             // VS16 提升为 2
		{"  \t\n", ""},                           // 仅空白 → 清空
		{"", ""},                                 // 清空
		{"小明 同学", "小明 同学"},                       // 内部空格保留
		{"a👨‍👩‍👧‍👦中1", "a👨‍👩‍👧‍👦中1"},             // 1+2+2+1=6
	}
	for _, c := range ok {
		got, nerr := m.SetNickname(c.in)
		if nerr != nil {
			t.Fatalf("SetNickname(%q) unexpected error: %v", c.in, nerr)
		}
		if got != c.want || m.Nickname() != c.want {
			t.Fatalf("SetNickname(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	bad := []string{
		"abcdefghijklmnopq", // 17 ASCII
		"一二三四五六七八九",         // 9 汉字 = 18 列
		"ＡＢＣＤＥＦＧＨＩ",         // 9 全角
		"😀😀😀😀😀😀😀😀😀",         // 9 emoji
		"abc\x07def",        // 控制字符
		"a\u200bb",          // 零宽空格（Cf，非 ZWJ）不允许
		"a\u202eb",          // RTL override（Cf）不允许
		strings.Repeat("x", 200),
	}
	for _, b := range bad {
		if _, nerr := m.SetNickname(b); nerr == nil {
			t.Fatalf("SetNickname(%q) should fail", b)
		} else if ce := new(Error); !errors.As(nerr, &ce) || ce.Code != ErrCodeInvalidNickname {
			t.Fatalf("SetNickname(%q) code = %s, want INVALID_NICKNAME", b, ErrorCode(nerr))
		}
	}
	// 非法输入不改变已保存昵称。
	if _, err := m.SetNickname("合法昵称"); err != nil {
		t.Fatalf("set valid: %v", err)
	}
	if _, err := m.SetNickname("一二三四五六七八九"); err == nil {
		t.Fatalf("invalid nickname accepted")
	}
	if m.Nickname() != "合法昵称" {
		t.Fatalf("invalid input mutated nickname: %q", m.Nickname())
	}
	_ = m.Close()

	// 重新打开：全局昵称持久化（规范化形式）。
	m2, err := NewManager(Options{DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: func() string { return "NickPC" }})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer m2.Close()
	if m2.Nickname() != "合法昵称" {
		t.Fatalf("nickname not persisted: %q", m2.Nickname())
	}
	// 清空恢复默认（展示回退设备名；DeviceName 始终只读自动值）。
	if got, err := m2.SetNickname("   "); err != nil || got != "" || m2.Nickname() != "" {
		t.Fatalf("clear nickname failed: got=%q err=%v", got, err)
	}
	if m2.DeviceName() != "NickPC" {
		t.Fatalf("device name changed by nickname clear: %q", m2.DeviceName())
	}
}

func TestInviteTTLConstants(t *testing.T) {
	if TTL1DaySeconds != 86400 || TTL3DaysSeconds != 259200 || TTL7DaysSeconds != 604800 || TTLNeverSeconds != 0 || TTLPlayerSeconds != 600 {
		t.Fatalf("TTL seconds constants mismatch")
	}
	if !protocol.InviteTTLAllowed(protocol.RoleHost, TTLNeverSeconds) || !protocol.InviteTTLAllowed(protocol.RoleAdmin, TTL7DaysSeconds) {
		t.Fatalf("host/admin TTL presets")
	}
	if protocol.InviteTTLAllowed(protocol.RoleHost, TTLPlayerSeconds) || protocol.InviteTTLAllowed(protocol.RoleAdmin, 123) {
		t.Fatalf("host/admin must not accept 600/123")
	}
	if !protocol.InviteTTLAllowed(protocol.RolePlayer, TTLPlayerSeconds) || protocol.InviteTTLAllowed(protocol.RolePlayer, TTLNeverSeconds) || protocol.InviteTTLAllowed(protocol.RolePlayer, TTL1DaySeconds) {
		t.Fatalf("player must be fixed to 600 seconds")
	}
	if protocol.InviteTTLAllowed(protocol.RoleGuest, TTLPlayerSeconds) || protocol.InviteTTLAllowed(protocol.RoleGuest, TTLNeverSeconds) {
		t.Fatalf("guest must not have invite TTLs")
	}
	hostTTLs := allowedInviteTTLs(protocol.RoleHost)
	if len(hostTTLs) != 4 || hostTTLs[0] != 0 || hostTTLs[1] != 86400 || hostTTLs[2] != 259200 || hostTTLs[3] != 604800 {
		t.Fatalf("allowedInviteTTLs(host) = %v", hostTTLs)
	}
	playerTTLs := allowedInviteTTLs(protocol.RolePlayer)
	if len(playerTTLs) != 1 || playerTTLs[0] != 600 {
		t.Fatalf("allowedInviteTTLs(player) = %v", playerTTLs)
	}
	if allowedInviteTTLs(protocol.RoleGuest) != nil {
		t.Fatalf("guest TTL options must be nil")
	}
}

// syntheticStatus 构造用于纯函数权限/托盘测试的合成快照。
func syntheticStatus(kind string, myRole protocol.Role, myMID uint64) NetworkStatus {
	mkID := func(n uint64) protocol.MemberID {
		var id protocol.MemberID
		binary.BigEndian.PutUint64(id[8:], n)
		return id
	}
	mkSID := func(n uint64) protocol.ServiceID {
		var id protocol.ServiceID
		binary.BigEndian.PutUint64(id[:], n)
		return id
	}
	adminID, playerID, guestID, myID := mkID(2), mkID(3), mkID(4), mkID(myMID)
	members := []protocol.Member{
		{MemberID: adminID, Role: protocol.RoleAdmin, DeviceName: "AdminPC", Online: true, JoinedAt: 1, LastSeenAt: 2},
		{MemberID: playerID, Role: protocol.RolePlayer, DeviceName: "PlayerPC", Online: true, JoinedAt: 2, LastSeenAt: 3},
		{MemberID: guestID, Role: protocol.RoleGuest, DeviceName: "GuestPC", Online: true, JoinedAt: 3, LastSeenAt: 4},
	}
	if myMID != 0 && myMID != 2 && myMID != 3 && myMID != 4 {
		members = append(members, protocol.Member{MemberID: myID, Role: myRole, DeviceName: "MePC", Online: true, JoinedAt: 4, LastSeenAt: 5})
	}
	hostTun := protocol.Tunnel{ServiceID: mkSID(1), Name: "HostTun", Protocol: "tcp", LocalPort: 1001, ExternalPort: 1101, OwnerType: protocol.OwnerTypeHost, Enabled: true, Online: true}
	adminTun := protocol.Tunnel{ServiceID: mkSID(2), Name: "AdminTun", Protocol: "tcp", LocalPort: 1002, ExternalPort: 1102, OwnerType: protocol.OwnerTypeMember, OwnerID: adminID, Enabled: false, Lock: &protocol.TunnelLock{Level: protocol.LockLevelHost, ActorRole: protocol.RoleHost, LockedAt: 10}}
	playerTun := protocol.Tunnel{ServiceID: mkSID(3), Name: "PlayerTun", Protocol: "udp", LocalPort: 1003, ExternalPort: 1103, OwnerType: protocol.OwnerTypeMember, OwnerID: playerID, Enabled: false, Lock: &protocol.TunnelLock{Level: protocol.LockLevelAdmin, ActorID: adminID, ActorRole: protocol.RoleAdmin, LockedAt: 11}}
	guestTun := protocol.Tunnel{ServiceID: mkSID(4), Name: "GuestTun", Protocol: "tcp", LocalPort: 1004, ExternalPort: 1104, OwnerType: protocol.OwnerTypeMember, OwnerID: guestID, Enabled: false, GuestRetained: true}
	tunnels := []protocol.Tunnel{hostTun, adminTun, playerTun, guestTun}
	if myMID == 3 { // 玩家自己：已启用且被锁定的隧道 + 配额禁用隧道 + 可启用者
		mine := []protocol.Tunnel{
			{ServiceID: mkSID(10), Name: "P-enabled-locked", Protocol: "tcp", LocalPort: 2010, ExternalPort: 2110, OwnerType: protocol.OwnerTypeMember, OwnerID: playerID, Enabled: true, Lock: &protocol.TunnelLock{Level: protocol.LockLevelAdmin, ActorID: adminID, ActorRole: protocol.RoleAdmin, LockedAt: 12}},
			{ServiceID: mkSID(11), Name: "P-disabled-locked", Protocol: "tcp", LocalPort: 2011, ExternalPort: 2111, OwnerType: protocol.OwnerTypeMember, OwnerID: playerID, Enabled: false, Lock: &protocol.TunnelLock{Level: protocol.LockLevelAdmin, ActorID: adminID, ActorRole: protocol.RoleAdmin, LockedAt: 13}},
			{ServiceID: mkSID(12), Name: "P-quota", Protocol: "udp", LocalPort: 2012, ExternalPort: 2112, OwnerType: protocol.OwnerTypeMember, OwnerID: playerID, Enabled: false, QuotaDisabled: true},
			{ServiceID: mkSID(13), Name: "P-free", Protocol: "udp", LocalPort: 2013, ExternalPort: 2113, OwnerType: protocol.OwnerTypeMember, OwnerID: playerID, Enabled: false},
		}
		tunnels = append(tunnels, mine...)
	}
	if myMID == 4 { // 访客自己：访客保留隧道
		tunnels = append(tunnels, protocol.Tunnel{ServiceID: mkSID(14), Name: "G-retained", Protocol: "tcp", LocalPort: 2014, ExternalPort: 2114, OwnerType: protocol.OwnerTypeMember, OwnerID: guestID, Enabled: false, GuestRetained: true})
	}
	st := NetworkStatus{
		NetworkID: "00112233445566778899aabbccddeeff",
		Role:      kind,
		MyRole:    myRole,
		Snapshot: protocol.NetworkState{
			NetworkID: protocol.NetworkID{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff},
			Host:      protocol.HostState{DeviceName: "HostPC", Nickname: "房主", Online: true},
			Members:   members,
			Tunnels:   tunnels,
		},
		HasSnapshot: true,
		Connected:   true,
		State:       StateOnline,
	}
	if myMID != 0 {
		st.MyMemberID = myID.String()
	}
	return st
}

func TestPermissionHelpersByRole(t *testing.T) {
	// 使用与 syntheticStatus 相同的 ID 构造（ID 的末尾大端编码数值）。
	mkID := func(n uint64) protocol.MemberID {
		var id protocol.MemberID
		binary.BigEndian.PutUint64(id[8:], n)
		return id
	}
	adminID, playerID, guestID := mkID(2), mkID(3), mkID(4)
	_, _, _ = adminID, playerID, guestID

	host := syntheticStatus("host", protocol.RoleHost, 0)
	mk := func(sid uint64) protocol.ServiceID {
		var id protocol.ServiceID
		binary.BigEndian.PutUint64(id[:], sid)
		return id
	}
	tun := func(n uint64) protocol.Tunnel {
		tt, _ := host.FindTunnel(mk(n).String())
		return tt
	}
	adminMem, _ := host.MemberByID(mkID(2))
	playerMem, _ := host.MemberByID(mkID(3))
	guestMem, _ := host.MemberByID(mkID(4))

	// 房主
	if !host.CanManageMember(adminMem, protocol.RolePlayer) || !host.CanManageMember(adminMem, protocol.RoleAdmin) || !host.CanManageMember(playerMem, protocol.RoleGuest) {
		t.Fatalf("host should manage any member role 2/3/4")
	}
	if host.CanManageMember(adminMem, protocol.RoleHost) || host.CanManageMember(adminMem, 0) {
		t.Fatalf("host must not promote to host/invalid")
	}
	if !host.CanKickMember(adminMem) || !host.CanKickMember(playerMem) || !host.CanKickMember(guestMem) {
		t.Fatalf("host should kick any member")
	}
	if !host.OwnsTunnel(tun(1)) || host.OwnsTunnel(tun(2)) {
		t.Fatalf("host ownership")
	}
	if host.CanLockTunnel(tun(1)) {
		t.Fatalf("host must not lock own tunnel")
	}
	if !host.CanLockTunnel(tun(2)) || !host.CanLockTunnel(tun(3)) || host.CanLockTunnel(tun(4)) {
		t.Fatalf("host lock eligibility wrong: admin=%v player=%v guest=%v", host.CanLockTunnel(tun(2)), host.CanLockTunnel(tun(3)), host.CanLockTunnel(tun(4)))
	}
	if !host.CanUnlockTunnel(tun(2)) || !host.CanUnlockTunnel(tun(3)) || host.CanUnlockTunnel(tun(1)) {
		t.Fatalf("host unlock eligibility wrong")
	}
	if !host.CanDeleteTunnel(tun(1)) || !host.CanDeleteTunnel(tun(2)) || !host.CanDeleteTunnel(tun(3)) || !host.CanDeleteTunnel(tun(4)) {
		t.Fatalf("host should delete any tunnel")
	}
	if !host.CanEditTunnel(tun(1)) || host.CanEditTunnel(tun(2)) || host.CanSetTunnelEnabled(tun(2), false) {
		t.Fatalf("host edit/enable should be own-only")
	}

	// 管理员（成员 ID=2）
	admin := syntheticStatus("member", protocol.RoleAdmin, 2)
	if !admin.CanManageMember(playerMem, protocol.RoleGuest) || !admin.CanManageMember(guestMem, protocol.RolePlayer) {
		t.Fatalf("admin should manage player<->guest")
	}
	if admin.CanManageMember(playerMem, protocol.RoleAdmin) || admin.CanManageMember(guestMem, protocol.RoleHost) || admin.CanManageMember(adminMem, protocol.RolePlayer) {
		t.Fatalf("admin must not promote to admin/host or manage admins")
	}
	if !admin.CanKickMember(playerMem) || !admin.CanKickMember(guestMem) || admin.CanKickMember(adminMem) {
		t.Fatalf("admin kick eligibility wrong")
	}
	if !admin.OwnsTunnel(tun(2)) || admin.OwnsTunnel(tun(1)) || admin.OwnsTunnel(tun(3)) {
		t.Fatalf("admin ownership wrong")
	}
	if admin.CanLockTunnel(tun(1)) || admin.CanLockTunnel(tun(2)) || !admin.CanLockTunnel(tun(3)) || admin.CanLockTunnel(tun(4)) {
		t.Fatalf("admin lock eligibility wrong: host=%v own=%v player=%v guest=%v", admin.CanLockTunnel(tun(1)), admin.CanLockTunnel(tun(2)), admin.CanLockTunnel(tun(3)), admin.CanLockTunnel(tun(4)))
	}
	if !admin.CanUnlockTunnel(tun(3)) || admin.CanUnlockTunnel(tun(2)) || admin.CanUnlockTunnel(tun(1)) {
		t.Fatalf("admin unlock eligibility wrong (only admin-level locks)")
	}
	if !admin.CanDeleteTunnel(tun(2)) || !admin.CanDeleteTunnel(tun(3)) || !admin.CanDeleteTunnel(tun(4)) || admin.CanDeleteTunnel(tun(1)) {
		t.Fatalf("admin delete eligibility wrong")
	}
	if !admin.CanEditTunnel(tun(2)) || admin.CanEditTunnel(tun(1)) || admin.CanEditTunnel(tun(3)) {
		t.Fatalf("admin edit must be own-only")
	}
	// 管理员自己的隧道被房主锁定：不能启用、不因被锁而不能停用；不能再次锁定。
	if admin.CanSetTunnelEnabled(tun(2), true) || !admin.CanSetTunnelEnabled(tun(2), false) {
		t.Fatalf("admin host-locked own tunnel enable/disable precheck wrong")
	}
	// 管理员不能覆盖房主锁（对玩家隧道构造 host 级锁定场景）。
	hostLockedPlayer := syntheticStatus("member", protocol.RoleAdmin, 2)
	for i := range hostLockedPlayer.Snapshot.Tunnels {
		if hostLockedPlayer.Snapshot.Tunnels[i].ServiceID == mk(3) {
			hostLockedPlayer.Snapshot.Tunnels[i].Lock = &protocol.TunnelLock{Level: protocol.LockLevelHost, ActorRole: protocol.RoleHost, LockedAt: 15}
		}
	}
	if pt, _ := hostLockedPlayer.FindTunnel(mk(3).String()); hostLockedPlayer.CanLockTunnel(pt) || hostLockedPlayer.CanUnlockTunnel(pt) {
		t.Fatalf("admin must not lock/unlock host-level locked tunnel")
	}

	// 玩家（成员 ID=3，拥有 4 条自建：启用且被锁、停用且被锁、配额禁用、可启用）
	player := syntheticStatus("member", protocol.RolePlayer, 3)
	if player.CanManageMember(guestMem, protocol.RolePlayer) || player.CanKickMember(guestMem) || player.CanLockTunnel(tun(4)) || player.CanUnlockTunnel(tun(3)) {
		t.Fatalf("player must have no management/lock powers")
	}
	if player.CanDeleteTunnel(tun(1)) || player.CanDeleteTunnel(tun(2)) || !player.CanDeleteTunnel(tun(3)) {
		t.Fatalf("player delete must be own-only")
	}
	pTun := func(n uint64) protocol.Tunnel {
		tt, _ := player.FindTunnel(mk(n).String())
		return tt
	}
	if !player.OwnsTunnel(pTun(10)) || !player.OwnsTunnel(pTun(3)) || player.OwnsTunnel(tun(1)) || player.OwnsTunnel(tun(2)) || player.OwnsTunnel(tun(4)) {
		t.Fatalf("player ownership")
	}
	if !player.CanEditTunnel(pTun(10)) || !player.CanEditTunnel(pTun(11)) || !player.CanEditTunnel(pTun(12)) || !player.CanEditTunnel(pTun(3)) || player.CanEditTunnel(tun(1)) || player.CanEditTunnel(tun(2)) {
		t.Fatalf("player should edit own tunnels incl locked/quota-disabled (keeps offline), not others")
	}
	if player.CanSetTunnelEnabled(pTun(10), true) || !player.CanSetTunnelEnabled(pTun(10), false) {
		t.Fatalf("player locked tunnel: cannot enable, may disable")
	}
	if player.CanSetTunnelEnabled(pTun(11), true) || !player.CanSetTunnelEnabled(pTun(11), false) {
		t.Fatalf("player disabled+locked tunnel: cannot enable")
	}
	if player.CanSetTunnelEnabled(pTun(12), true) || !player.CanSetTunnelEnabled(pTun(12), false) {
		t.Fatalf("quota-disabled tunnel: cannot enable; disable is allowed (server no-op) for non-retained own tunnel")
	}
	if !player.CanSetTunnelEnabled(pTun(13), true) || !player.CanSetTunnelEnabled(pTun(13), false) {
		t.Fatalf("free own tunnel should be toggleable")
	}
	if player.CanSetTunnelEnabled(tun(1), true) || player.CanSetTunnelEnabled(tun(1), false) || player.CanSetTunnelEnabled(tun(2), true) || player.CanSetTunnelEnabled(tun(2), false) {
		t.Fatalf("player must not toggle others' tunnels")
	}

	// 访客（成员 ID=4）
	guest := syntheticStatus("member", protocol.RoleGuest, 4)
	if guest.Permissions.CanCreateInvite || guest.Permissions.CanCreateTunnel || guest.Permissions.CanManageRoles || guest.Permissions.CanKickMembers || guest.Permissions.CanLockTunnels {
		t.Fatalf("guest permissions must be false: %+v", guest.Permissions)
	}
	gTun := func(n uint64) protocol.Tunnel {
		tt, _ := guest.FindTunnel(mk(n).String())
		return tt
	}
	gt := gTun(14)
	if !gt.GuestRetained || !guest.OwnsTunnel(gt) {
		t.Fatalf("guest retained own tunnel fixture")
	}
	if guest.CanEditTunnel(gt) || guest.CanSetTunnelEnabled(gt, true) || guest.CanSetTunnelEnabled(gt, false) {
		t.Fatalf("guest retained tunnel: only delete allowed")
	}
	if !guest.CanDeleteTunnel(gt) || guest.CanDeleteTunnel(tun(1)) || guest.CanDeleteTunnel(tun(3)) {
		t.Fatalf("guest delete must be own retained-only")
	}
	// 访客访问非自有在线隧道属于请求者能力（映射由快照 online 决定，不在这些管理权限内）。
	if guest.Permissions.CanToggleTunnels {
		t.Fatalf("guest with only retained tunnels must not have toggle")
	}
}

func TestTunnelSwitchStateForStatus(t *testing.T) {
	host := syntheticStatus("host", protocol.RoleHost, 0)
	info := tunnelSwitchForStatus(host)
	if info.OwnTunnelCount != 1 || info.EnabledCount != 1 || info.EligibleCount != 0 {
		t.Fatalf("host switch counts: %+v", info)
	}
	player := syntheticStatus("member", protocol.RolePlayer, 3)
	pinfo := tunnelSwitchForStatus(player)
	if pinfo.OwnTunnelCount != 5 || pinfo.EnabledCount != 1 || pinfo.EligibleCount != 1 {
		t.Fatalf("player switch counts: %+v", pinfo)
	}
	guest := syntheticStatus("member", protocol.RoleGuest, 4)
	ginfo := tunnelSwitchForStatus(guest)
	if ginfo.OwnTunnelCount != 2 || ginfo.EnabledCount != 0 || ginfo.EligibleCount != 0 {
		t.Fatalf("guest switch counts: %+v", ginfo)
	}
	// 无快照/离线不计入。
	player.HasSnapshot = false
	if z := tunnelSwitchForStatus(player); z.OwnTunnelCount != 0 || z.EnabledCount != 0 || z.EligibleCount != 0 {
		t.Fatalf("offline/no snapshot should contribute nothing: %+v", z)
	}
}

func TestCanRevokeInviteVisibility(t *testing.T) {
	mkID := func(n uint64) protocol.MemberID {
		var id protocol.MemberID
		binary.BigEndian.PutUint64(id[8:], n)
		return id
	}
	mkInv := func(inviterType string, inviterID protocol.MemberID, inviterRole protocol.Role, status string) protocol.InviteRecord {
		return protocol.InviteRecord{InviteID: protocol.InviteID{1}, InviterType: inviterType, InviterID: inviterID, InviterRole: inviterRole, TTLSeconds: 600, ExpiresAt: 0, CreatedAt: 1, Status: status}
	}
	hostInv := mkInv(protocol.OwnerTypeHost, protocol.MemberID{}, protocol.RoleHost, protocol.InviteStatusActive)
	adminInv := mkInv(protocol.OwnerTypeMember, mkID(2), protocol.RoleAdmin, protocol.InviteStatusActive)
	playerInv := mkInv(protocol.OwnerTypeMember, mkID(3), protocol.RolePlayer, protocol.InviteStatusActive)
	guestInv := mkInv(protocol.OwnerTypeMember, mkID(4), protocol.RoleGuest, protocol.InviteStatusActive)
	removedInv := mkInv(protocol.OwnerTypeMember, mkID(99), protocol.RolePlayer, protocol.InviteStatusActive)
	playerRevoked := mkInv(protocol.OwnerTypeMember, mkID(3), protocol.RolePlayer, protocol.InviteStatusRevoked)

	host := syntheticStatus("host", protocol.RoleHost, 0)
	for _, rec := range []protocol.InviteRecord{hostInv, adminInv, playerInv, guestInv, removedInv, playerRevoked} {
		if rec.Status != protocol.InviteStatusActive {
			if host.CanRevokeInvite(rec) {
				t.Fatalf("non-active record revocable")
			}
			continue
		}
		if !host.CanRevokeInvite(rec) {
			t.Fatalf("host should revoke any active record %+v", rec)
		}
	}
	admin := syntheticStatus("member", protocol.RoleAdmin, 2)
	if !admin.CanRevokeInvite(adminInv) || !admin.CanRevokeInvite(playerInv) || !admin.CanRevokeInvite(guestInv) {
		t.Fatalf("admin should revoke own + player/guest records")
	}
	if admin.CanRevokeInvite(hostInv) || admin.CanRevokeInvite(removedInv) || admin.CanRevokeInvite(playerRevoked) {
		t.Fatalf("admin must not revoke host/removed/non-active records")
	}
	player := syntheticStatus("member", protocol.RolePlayer, 3)
	if !player.CanRevokeInvite(playerInv) || player.CanRevokeInvite(adminInv) || player.CanRevokeInvite(guestInv) || player.CanRevokeInvite(hostInv) || player.CanRevokeInvite(playerRevoked) {
		t.Fatalf("player must see/revoke own active record only")
	}
	guest := syntheticStatus("member", protocol.RoleGuest, 4)
	if !guest.CanRevokeInvite(guestInv) || guest.CanRevokeInvite(playerInv) || guest.CanRevokeInvite(adminInv) {
		t.Fatalf("guest must see/revoke own record only")
	}
	if host.CanRevokeInvite(mkInv(protocol.OwnerTypeMember, mkID(2), protocol.RoleAdmin, protocol.InviteStatusRevoked)) {
		t.Fatalf("revoked record must not be revocable")
	}
}
