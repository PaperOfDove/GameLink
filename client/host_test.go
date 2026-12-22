package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

func addrPortOf(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	n, _ := strconv.Atoi(p)
	return n
}

func sameNetworkID(t *testing.T, a, b string) bool {
	t.Helper()
	id, err := protocol.ParseNetworkID(a)
	return err == nil && id.String() == b
}

// TestHostSetupTOFUAndFingerprintPin 覆盖：地址/建房密钥校验与脱敏提示、密钥只进加密存储、
// 首次 TOFU 探测不固定指纹、用户确认后才固定、指纹不可静默更换、重开数据目录后仍可解密并连接。
func TestHostSetupTOFUAndFingerprintPin(t *testing.T) {
	env := newTestServer(t, false, nil)
	dir := filepath.Join(t.TempDir(), "hostdata")
	m, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// 参数校验
	if _, err := m.AddHostServer("bad host:abc", env.hostKey); ErrorCode(err) != ErrCodeInvalidArgument {
		t.Fatalf("bad address: want INVALID_ARGUMENT, got %v", err)
	}
	if _, err := m.AddHostServer(env.addr, "not-a-host-key"); ErrorCode(err) != ErrCodeInvalidHostKey {
		t.Fatalf("bad host key: want INVALID_HOST_KEY, got %v", err)
	}
	if _, err := m.AddHostServer(env.addr, "glhost_"+strings.Repeat("y", 52)); ErrorCode(err) != ErrCodeInvalidHostKey {
		t.Fatalf("zero/all-y host key must be rejected: %v", err)
	}
	// 未添加服务器/指纹未确认时不可建房
	if _, err := m.CreateHostNetwork(env.addr, "测试"); ErrorCode(err) != ErrCodeHostNotFound {
		t.Fatalf("network before server add: want HOST_NOT_FOUND, got %v", err)
	}

	// 地址规范化（省略端口补 443）可在同一管理器内并存（不触网）
	if hi, err := m.AddHostServer("relay.example.com", env.hostKey); err != nil || hi.ServerAddress != "relay.example.com:443" {
		t.Fatalf("normalize address: hi=%+v err=%v", hi, err)
	}

	hi, err := m.AddHostServer("  "+env.addr+"  ", env.hostKey)
	if err != nil {
		t.Fatalf("AddHostServer: %v", err)
	}
	if hi.ServerAddress != env.addr || hi.FingerprintPinned || !hi.HasHostKey || hi.ServerFingerprint != "" {
		t.Fatalf("unexpected initial HostInfo: %+v", hi)
	}
	if !strings.HasPrefix(hi.HostKeyHint, "glhost_••••") || len(hi.HostKeyHint) != len("glhost_••••")+4 {
		t.Fatalf("host key hint not masked: %q", hi.HostKeyHint)
	}
	if strings.Contains(hi.HostKeyHint, env.hostKey[len("glhost_"):len("glhost_")+8]) {
		t.Fatalf("host key hint leaks key material: %q", hi.HostKeyHint)
	}
	raw, _ := protocol.ParseHostKey(env.hostKey)
	if hi.HostKeyID != protocol.HostKeyID(protocol.HostPublicKeyFromRaw(raw)) || hi.HostKeyID == "" {
		t.Fatalf("HostKeyID mismatch: %q", hi.HostKeyID)
	}
	if len(hi.NetworkIDs) != 0 {
		t.Fatalf("new host server should have no networks: %+v", hi.NetworkIDs)
	}

	// 非敏感配置不得含密钥明文；敏感文件不得含明文（Windows DPAPI；非 Windows 为测试回退明文文件）。
	cfgRaw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	if bytes.Contains(cfgRaw, []byte(env.hostKey)) || bytes.Contains(cfgRaw, []byte("glhost_")) {
		t.Fatal("config.json must not contain the host key")
	}
	var onDisk config.ClientConfig
	if err := json.Unmarshal(cfgRaw, &onDisk); err != nil {
		t.Fatalf("config.json invalid: %v", err)
	}
	if err := onDisk.Validate(); err != nil {
		t.Fatalf("on-disk config fails Validate: %v", err)
	}
	if got := m.SecretStoreName(); runtime.GOOS == "windows" {
		if got != "dpapi" {
			t.Fatalf("Windows secret store = %q, want dpapi", got)
		}
		secRaw, err := os.ReadFile(filepath.Join(dir, "secrets.dat"))
		if err != nil {
			t.Fatalf("read secrets.dat: %v", err)
		}
		if !bytes.HasPrefix(secRaw, []byte("GLDPAPI1")) {
			t.Fatalf("secrets.dat lacks DPAPI magic header")
		}
		if bytes.Contains(secRaw, []byte("glhost_")) || bytes.Contains(secRaw, []byte(env.hostKey[len("glhost_"):])) {
			t.Fatal("DPAPI ciphertext must not contain host key plaintext")
		}
	} else if got != "file-test-fallback" {
		t.Fatalf("non-Windows secret store = %q", got)
	}

	// 指纹未确认：不能建房，也不能启动
	if _, err := m.CreateHostNetwork(env.addr, "测试网络"); ErrorCode(err) != ErrCodeFingerprintNotConfirmed {
		t.Fatalf("create before confirm: want FINGERPRINT_NOT_CONFIRMED, got %v", err)
	}

	// 未探测直接确认 → 拒绝
	wrong := env.fp
	wrong[0] ^= 0xff
	if err := m.ConfirmHostFingerprint(env.addr, wrong); ErrorCode(err) != ErrCodeFingerprintUnavailable {
		t.Fatalf("confirm without probe: want FINGERPRINT_UNAVAILABLE, got %v", err)
	}

	// TOFU 探测：仅握手取指纹，不发送凭据
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	observed, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if observed != env.fp {
		t.Fatalf("observed fingerprint %s != server cert fingerprint %s", observed, env.fp)
	}
	if pending, ok := m.PendingHostFingerprint(env.addr); !ok || pending != env.fp {
		t.Fatalf("pending fingerprint not recorded")
	}
	hi, _ = m.HostInfo(env.addr)
	if hi.FingerprintPinned || !hi.Pending || hi.PendingFingerprint != env.fp.String() {
		t.Fatalf("after probe HostInfo wrong: %+v", hi)
	}
	// 用户确认了与探测结果不一致的指纹 → 拒绝
	if err := m.ConfirmHostFingerprint(env.addr, wrong); ErrorCode(err) != ErrCodeFingerprintMismatch {
		t.Fatalf("confirm mismatched fingerprint: want FINGERPRINT_MISMATCH, got %v", err)
	}
	hi, _ = m.HostInfo(env.addr)
	if hi.FingerprintPinned {
		t.Fatal("fingerprint must stay unpinned after mismatched confirmation")
	}
	// 正确确认 → 固定
	if err := m.ConfirmHostFingerprint(env.addr, observed); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	hi, _ = m.HostInfo(env.addr)
	if !hi.FingerprintPinned || hi.ServerFingerprint != env.fp.String() || hi.Pending {
		t.Fatalf("after confirm HostInfo wrong: %+v", hi)
	}
	// 已固定后不能改成别的指纹
	other := env.fp
	other[1] ^= 0x55
	_, _ = m.ProbeHostFingerprint(ctx, env.addr) // 重新探测（仍是 env.fp）
	if err := m.ConfirmHostFingerprint(env.addr, other); ErrorCode(err) != ErrCodeFingerprintMismatch {
		t.Fatalf("confirm different value after pin: want FINGERPRINT_MISMATCH, got %v", err)
	}

	// 建房：名称校验与字段
	if _, err := m.CreateHostNetwork(env.addr, " 前后空白 "); ErrorCode(err) != ErrCodeInvalidArgument {
		t.Fatalf("invalid network name not rejected: %v", err)
	}
	np, err := m.CreateHostNetwork(env.addr, "樱花联机")
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	if np.Role != config.RoleHost || np.NetworkID.IsZero() || !protocol.IsMappingIPString(np.LoopbackIP) || np.ServerFingerprint != env.fp || !np.Enabled || !np.MemberID.IsZero() || np.DeviceName != "" || len(np.Services) != 0 || np.Invite != nil {
		t.Fatalf("unexpected host network profile: %+v", np)
	}
	hi, _ = m.HostInfo(env.addr)
	if len(hi.NetworkIDs) != 1 || hi.NetworkIDs[0] != np.NetworkID.String() {
		t.Fatalf("HostInfo network ids: %+v", hi.NetworkIDs)
	}
	// 关闭并重新打开同一数据目录：配置与 DPAPI 密文仍可读取，并可成功连接（证明建房密钥已安全持久化）。
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	m2, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatalf("reopen manager: %v", err)
	}
	defer m2.Close()
	hi2, ok := m2.HostInfo(env.addr)
	if !ok || !hi2.FingerprintPinned || hi2.ServerFingerprint != env.fp.String() || !hi2.HasHostKey || hi2.HostKeyID != hi.HostKeyID {
		t.Fatalf("reopened HostInfo wrong: %+v", hi2)
	}
	cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer ccancel()
	if err := m2.ConnectNetwork(cctx, np.NetworkID.String()); err != nil {
		t.Fatalf("ConnectNetwork after reopen: %v", err)
	}
	st, _ := m2.Status(np.NetworkID.String())
	if st.State != StateOnline || !st.HostOnline || st.Invite == nil || st.Invite.Configured || st.Invite.Available {
		t.Fatalf("unexpected reopened host status: %+v", st)
	}
}

// TestHostWrongKeyAndFingerprintMismatch 验证错误建房密钥 → 终态 UNAUTHORIZED 并停止重连；
// 已固定的指纹与服务器不符 → 终态 FINGERPRINT_MISMATCH（不发送凭据）。
func TestHostWrongKeyAndFingerprintMismatch(t *testing.T) {
	env := newTestServer(t, false, nil)

	// ---- 错误建房密钥 ----
	dir := filepath.Join(t.TempDir(), "wrongkey")
	m, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	wrongKey, _ := protocol.GenerateHostKey()
	if _, err := m.AddHostServer(env.addr, wrongKey); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	cancel()
	if err != nil || fp != env.fp {
		t.Fatalf("probe: %v fp=%s", err, fp)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatal(err)
	}
	np, err := m.CreateHostNetwork(env.addr, "错误密钥网络")
	if err != nil {
		t.Fatal(err)
	}
	cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer ccancel()
	err = m.ConnectNetwork(cctx, np.NetworkID.String())
	if ErrorCode(err) != protocol.CodeUnauthorized {
		t.Fatalf("wrong host key: want UNAUTHORIZED, got %v", err)
	}
	if !IsTerminal(err) {
		t.Fatalf("UNAUTHORIZED must be terminal: %+v", err)
	}
	st, _ := m.Status(np.NetworkID.String())
	if st.State != StateError || st.ErrorCode != protocol.CodeUnauthorized || st.Connected {
		t.Fatalf("status after wrong key: %+v", st)
	}
	// 等待一段时间确认没有继续自动重连（状态保持 error）。
	time.Sleep(300 * time.Millisecond)
	st2, _ := m.Status(np.NetworkID.String())
	if st2.State != StateError || st2.ErrorCode != protocol.CodeUnauthorized {
		t.Fatalf("terminal error was not sticky: %+v", st2)
	}

	// ---- 指纹不符（篡改已固定指纹） ----
	hdir := filepath.Join(t.TempDir(), "hostpin")
	hm, err := NewManager(fastOptions(hdir))
	if err != nil {
		t.Fatal(err)
	}
	hctx, hcancel := context.WithTimeout(context.Background(), 5*time.Second)
	if _, err := hm.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatal(err)
	}
	hfp, err := hm.ProbeHostFingerprint(hctx, env.addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := hm.ConfirmHostFingerprint(env.addr, hfp); err != nil {
		t.Fatal(err)
	}
	hnp, err := hm.CreateHostNetwork(env.addr, "固定指纹网络")
	if err != nil {
		t.Fatal(err)
	}
	// 先成功连接一次（固定指纹正确）
	if err := hm.ConnectNetwork(hctx, hnp.NetworkID.String()); err != nil {
		t.Fatalf("host connect with correct pin: %v", err)
	}
	hcancel()
	_ = hm.Close()
	// 篡改落盘的指纹（模拟中间人/错误固定值），重开后连接必须失败且不发建房凭据。
	cfgPath := filepath.Join(hdir, "config.json")
	raw, _ := os.ReadFile(cfgPath)
	fake := strings.Repeat("ab", 32)
	raw = bytes.ReplaceAll(raw, []byte(env.fp.String()), []byte(fake))
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	hm2, err := NewManager(fastOptions(hdir))
	if err != nil {
		t.Fatalf("reopen tampered host config: %v", err)
	}
	defer hm2.Close()
	fctx, fcancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer fcancel()
	err = hm2.ConnectNetwork(fctx, hnp.NetworkID.String())
	if ErrorCode(err) != ErrCodeFingerprintMismatch {
		t.Fatalf("tampered pin: want FINGERPRINT_MISMATCH, got %v", err)
	}
	if !errors.Is(err, transport.ErrFingerprintMismatch) {
		t.Fatalf("error should wrap transport.ErrFingerprintMismatch: %v", err)
	}
	hst, _ := hm2.Status(hnp.NetworkID.String())
	if hst.State != StateError || hst.ErrorCode != ErrCodeFingerprintMismatch {
		t.Fatalf("status after pin mismatch: %+v", hst)
	}
}

// TestServiceValidationPortRulesAndOfflineReconcile 覆盖服务声明校验、端口冲突规则、
// 在线增删改与离线修改后的重连对账。
func TestServiceValidationPortRulesAndOfflineReconcile(t *testing.T) {
	env := newTestServer(t, false, nil)
	host, np := newTestHost(t, env, "服务规则网络")
	nid := np.NetworkID.String()
	tcpEcho, _ := startTCPEcho(t)
	udpEcho, _ := startUDPEcho(t)

	bad := []ServiceInput{
		{Name: "", Protocol: "tcp", LocalPort: 1000, ExternalPort: 2000},
		{Name: " 空白 ", Protocol: "tcp", LocalPort: 1000, ExternalPort: 2000},
		{Name: "S", Protocol: "sctp", LocalPort: 1000, ExternalPort: 2000},
		{Name: "S", Protocol: "TCP", LocalPort: 1000, ExternalPort: 2000},
		{Name: "S", Protocol: "tcp", LocalPort: 0, ExternalPort: 2000},
		{Name: "S", Protocol: "tcp", LocalPort: 1000, ExternalPort: 70000},
		{Name: "S", Protocol: "udp", LocalPort: 1000, ExternalPort: 2000, ServiceID: "zz"},
		{Name: "S", Protocol: "udp", LocalPort: 1000, ExternalPort: 2000, ServiceID: "0000000000000000"},
	}
	for i, in := range bad {
		if _, err := host.SetService(nid, in); err == nil || ErrorCode(err) != ErrCodeInvalidArgument && ErrorCode(err) != protocol.CodeBadRequest {
			t.Fatalf("bad service #%d (%+v): want INVALID_ARGUMENT, got %v", i, in, err)
		}
	}
	// 成员网络不可声明服务（客户端结构上也没有该路径）
	member, mp := func() (*Manager, config.NetworkProfile) {
		_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Base", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: freeTCPPort(t)}, invite.TTL1Day)
		return newTestMember(t, inv.Code, "成员")
	}()
	mnid := mp.NetworkID.String()
	if _, err := member.SetService(mnid, ServiceInput{Name: "X", Protocol: "tcp", LocalPort: 80, ExternalPort: 80}); ErrorCode(err) != ErrCodeNotHost {
		t.Fatalf("member SetService: want NOT_HOST, got %v", err)
	}
	if err := member.DeleteService(mnid, "0102030405060708"); ErrorCode(err) != ErrCodeNotHost {
		t.Fatalf("member DeleteService: want NOT_HOST, got %v", err)
	}
	if _, err := member.GenerateInvite(mnid, invite.TTL1Day); ErrorCode(err) != ErrCodeNotHost {
		t.Fatalf("member GenerateInvite: want NOT_HOST, got %v", err)
	}

	// 合法服务：TCP 与 UDP 可使用相同对外端口
	ext := freeTCPPort(t)
	tcpSvc, err := host.SetService(nid, ServiceInput{Name: "TCP 同端口", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: ext})
	if err != nil {
		t.Fatalf("add tcp service: %v", err)
	}
	udpSvc, err := host.SetService(nid, ServiceInput{Name: "UDP 同端口", Protocol: "udp", LocalPort: udpEcho, ExternalPort: ext})
	if err != nil {
		t.Fatalf("add udp service on same external port must be allowed: %v", err)
	}
	// 同协议同端口冲突
	_, err = host.SetService(nid, ServiceInput{Name: "冲突", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: ext})
	if ErrorCode(err) != protocol.CodePortConflict {
		t.Fatalf("tcp port conflict: want PORT_CONFLICT, got %v", err)
	}
	// 显式 ServiceID 新增
	customID := "a1b2c3d4e5f60718"
	custom, err := host.SetService(nid, ServiceInput{ServiceID: customID, Name: "显式ID", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: freeTCPPort(t)})
	if err != nil || custom.ServiceID.String() != customID {
		t.Fatalf("explicit service id: %+v err=%v", custom, err)
	}
	// 更新同一 service_id（改端口）成功；与服务冲突时失败且不改本地
	newExt := freeTCPPort(t)
	updated, err := host.SetService(nid, ServiceInput{ServiceID: customID, Name: "显式ID改", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: newExt})
	if err != nil || updated.ServiceID.String() != customID || updated.ExternalPort != newExt {
		t.Fatalf("update service: %+v err=%v", updated, err)
	}
	_, err = host.SetService(nid, ServiceInput{ServiceID: customID, Name: "显式ID改", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: ext})
	if ErrorCode(err) != protocol.CodePortConflict {
		t.Fatalf("update into conflict: want PORT_CONFLICT, got %v", err)
	}
	// Base + TCP 同端口 + UDP 同端口 + 显式ID改 = 4 个服务
	got, _ := host.Status(nid)
	if len(got.Services) != 4 {
		t.Fatalf("services after updates = %d, want 4: %+v", len(got.Services), got.Services)
	}
	// 成员视角：4 个服务、listen_address 均为本网络回环地址且全部就绪
	waitFor(t, 3*time.Second, "member sees 4 services", func() bool {
		ms, ok := member.Status(mnid)
		if !ok || len(ms.Services) != 4 {
			return false
		}
		for _, s := range ms.Services {
			if !s.Listening || s.ListenAddress == "" || !strings.HasPrefix(s.ListenAddress, mp.LoopbackIP+":") {
				return false
			}
		}
		return true
	})

	// 删除：未知 → SERVICE_NOT_FOUND；已知 → 成功并从成员侧撤销监听
	if err := host.DeleteService(nid, "ffffffffffffffff"); ErrorCode(err) != protocol.CodeServiceNotFound {
		t.Fatalf("delete unknown service: want SERVICE_NOT_FOUND, got %v", err)
	}
	if err := host.DeleteService(nid, customID); err != nil {
		t.Fatalf("DeleteService: %v", err)
	}
	waitFor(t, 3*time.Second, "member sees 3 services", func() bool {
		ms, ok := member.Status(mnid)
		return ok && len(ms.Services) == 3
	})

	// 离线修改：停止房主后修改本地声明（不触网），重连时对账到服务端。
	if err := host.StopNetwork(nid); err != nil {
		t.Fatalf("StopNetwork: %v", err)
	}
	if err := host.DeleteService(nid, udpSvc.ServiceID.String()); err != nil {
		t.Fatalf("offline DeleteService: %v", err)
	}
	offlineSvc, err := host.SetService(nid, ServiceInput{Name: "离线新增", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: freeTCPPort(t)})
	if err != nil {
		t.Fatalf("offline SetService: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := host.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("host reconnect: %v", err)
	}
	room, err := host.RefreshRoom(nid)
	if err != nil {
		t.Fatalf("RefreshRoom: %v", err)
	}
	ids := map[string]bool{}
	for _, s := range room.Services {
		ids[s.ServiceID.String()] = true
	}
	if len(room.Services) != 3 || !ids[tcpSvc.ServiceID.String()] || !ids[offlineSvc.ServiceID.String()] || ids[udpSvc.ServiceID.String()] {
		t.Fatalf("server services after reconcile mismatch: %+v", room.Services)
	}
	waitFor(t, 3*time.Second, "member converges to reconciled services", func() bool {
		ms, ok := member.Status(mnid)
		if !ok || len(ms.Services) != 3 {
			return false
		}
		for _, s := range ms.Services {
			if !s.Listening || s.Protocol == "udp" {
				return false
			}
		}
		return true
	})
}

// TestRoomCloseReopenAndInviteInvalidation 验证 ROOM_CLOSE：在线成员被停止并提示、旧邀请码作废、
// 旧成员停止重连；房主重开房间后须重新生成邀请码才能再次加入。
func TestRoomCloseReopenAndInviteInvalidation(t *testing.T) {
	env := newTestServer(t, false, nil)
	tcpEcho, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "关房测试网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv1 := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: tcpEcho, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMember(t, inv1.Code, "成员甲")
	mnid := mp.NetworkID.String()

	// 先确认中继可用
	c := dialLoopback(t, mp.LoopbackIP, ext)
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := readFullTimeout(t, c, 4, 5*time.Second); string(got) != "ping" {
		t.Fatalf("echo mismatch: %q", got)
	}
	_ = c.Close()

	// 房主关闭房间
	if err := host.CloseRoom(nid); err != nil {
		t.Fatalf("CloseRoom: %v", err)
	}
	waitFor(t, 5*time.Second, "member terminal room-closed state", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateError && st.ErrorCode == ErrCodeRoomClosed && st.RoomClosed && !st.Connected
	})
	st := mustStatus(t, member, mnid)
	if !strings.Contains(st.ErrorMessage, "关闭") {
		t.Fatalf("room closed message not helpful: %q", st.ErrorMessage)
	}
	// 成员本地监听已撤销
	if _, err := net.DialTimeout("tcp4", net.JoinHostPort(mp.LoopbackIP, strconv.Itoa(ext)), 400*time.Millisecond); err == nil {
		t.Fatal("member loopback listener still accepting after room closed")
	}
	// 成员被标记后 StartNetwork 直接终态拒绝，不会自动重连
	if err := member.StartNetwork(mnid); ErrorCode(err) != ErrCodeRoomClosed {
		t.Fatalf("member StartNetwork after room closed: want ROOM_CLOSED, got %v", err)
	}

	// 房主侧：网络停用、邀请密钥清除、房间快照清空
	hst := mustStatus(t, host, nid)
	if hst.State != StateStopped || hst.Connected || hst.Invite == nil || hst.Invite.Available || hst.Invite.Configured {
		t.Fatalf("host status after CloseRoom: %+v", hst)
	}
	if _, err := host.CurrentInvite(nid); ErrorCode(err) != ErrCodeNoInvite {
		t.Fatalf("CurrentInvite after CloseRoom: want NO_INVITE, got %v", err)
	}
	if _, err := host.GenerateInvite(nid, invite.TTL1Day); ErrorCode(err) != ErrCodeNotConnected {
		t.Fatalf("GenerateInvite while stopped: want NOT_CONNECTED, got %v", err)
	}

	// 房主重新连接：以全新房间重建，服务对账恢复，但邀请码未被登记（旧邀请码全部失效）
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := host.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("host reopen: %v", err)
	}
	room, err := host.RefreshRoom(nid)
	if err != nil {
		t.Fatalf("RefreshRoom after reopen: %v", err)
	}
	// 新房间：ROOM_OPEN 后对账重建 1 个服务（revision 1 → 2），无成员、无有效邀请码。
	if room.Revision != 2 || len(room.Services) != 1 || room.Invite == nil || room.Invite.Configured || len(room.Members) != 0 {
		t.Fatalf("reopened room should be fresh: %+v", room)
	}
	// 旧成员重新导入旧邀请码：加入失败（服务端无有效邀请码 → INVITE_INVALID），不产生新成员
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	if _, err := member.ImportInvite(ctx2, inv1.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("re-import old invite into reopened room: want INVITE_INVALID, got %v", err)
	}
	// 房主生成新邀请码后，新设备可加入；旧成员因 RoomClosed 标志仍被阻止，重新导入新邀请码后恢复
	inv2, err := host.GenerateInvite(nid, invite.TTL1Day)
	if err != nil {
		t.Fatalf("GenerateInvite after reopen: %v", err)
	}
	if inv2.Code == inv1.Code {
		t.Fatal("rotated invite code should differ")
	}
	member2, _ := newTestMember(t, inv2.Code, "成员乙")
	waitFor(t, 5*time.Second, "host sees re-joined member乙", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].DeviceName == "成员乙" && ms[0].Online
	})
	// 两个“成员设备”在同一台测试机上各自独立运行，回环地址同为 127.77.0.1、对外端口相同会互相占用；
	// 真实场景中它们位于不同电脑。这里先让成员乙离线（记录保留），再验证旧成员重新导入新邀请码。
	if err := member2.StopNetwork(nid); err != nil {
		t.Fatalf("stop member乙: %v", err)
	}
	waitFor(t, 5*time.Second, "host sees member乙 offline", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && !ms[0].Online
	})
	// 旧成员重新导入新邀请码 → 恢复在线并重新监听
	if _, err := member.ImportInvite(ctx2, inv2.Code, ImportOptions{}); err != nil {
		t.Fatalf("old member re-import new invite: %v", err)
	}
	waitFor(t, 5*time.Second, "host sees old member back online", func() bool {
		ms, err := host.Members(nid)
		if err != nil || len(ms) != 2 {
			return false
		}
		for _, m := range ms {
			if m.DeviceName == "成员甲" && m.Online {
				return true
			}
		}
		return false
	})
	mst := mustStatus(t, member, mnid)
	if mst.State != StateOnline || mst.RoomClosed || mst.Removed || mst.NeedsInvite || !mst.HostOnline || len(mst.Services) != 1 || !mst.Services[0].Listening {
		t.Fatalf("old member status after re-import: %+v", mst)
	}
	_ = member2
}
