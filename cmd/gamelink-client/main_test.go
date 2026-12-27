package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	code = runWithIO(args, &out, &errb)
	return out.String(), errb.String(), code
}

func runCLIDir(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	full := append([]string{"--data-dir", dir}, args...)
	return runCLI(t, full...)
}

func decodeJSONOut[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("decode JSON output: %v\noutput: %s", err, out)
	}
	return v
}

func TestCLIHelpVersionUsage(t *testing.T) {
	out, _, code := runCLI(t, "help")
	if code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	for _, want := range []string{"profile nickname", "host trust", "host create", "invite refresh", "invite revoke", "member role", "member kick", "tunnel toggle", "tunnel lock", "network delete", "network remove", "import", "GLI2", "gamelink/2", "v0.2.6 客户端核心命令行", "虚拟局域网 VLAN 扩展", "vlan capabilities", "vlan create", "vlan join", "vlan listen"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help output missing %q", want)
		}
	}
	out, _, code = runCLI(t, "version")
	if code != 0 || !strings.Contains(out, "gamelink-client "+client.ClientVersion) || !strings.Contains(out, "gamelink/2") {
		t.Fatalf("version output wrong: code=%d out=%q", code, out)
	}
	if client.ClientVersion != "2.0.6" {
		t.Fatalf("CLI/client version = %q, want 2.0.6", client.ClientVersion)
	}
	out, _, code = runCLI(t, "--json", "version")
	if code != 0 {
		t.Fatalf("version --json exit=%d", code)
	}
	vj := decodeJSONOut[map[string]any](t, out)
	if vj["version"] != "2.0.6" || vj["alpn"] != "gamelink/2" || vj["protocol"] != float64(2) {
		t.Fatalf("version json wrong: %v", vj)
	}
	_, errOut, code := runCLI(t, "does-not-exist")
	if code != 2 || !strings.Contains(errOut, "未知命令") {
		t.Fatalf("unknown command: code=%d err=%q", code, errOut)
	}
	_, _, code = runCLI(t)
	if code != 2 {
		t.Fatalf("no args exit=%d, want 2", code)
	}
	_, errOut, code = runCLIDir(t, t.TempDir(), "profile", "nickname")
	if code != 2 || !strings.Contains(errOut, "profile nickname") {
		t.Fatalf("profile nickname without arg: code=%d err=%q", code, errOut)
	}
}

func TestCLIProfileNicknameAndOfflineStatus(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runCLIDir(t, dir, "--json", "profile", "nickname", "  小明  ")
	if code != 0 {
		t.Fatalf("set nickname: code=%d stderr=%s", code, stderr)
	}
	res := decodeJSONOut[map[string]any](t, stdout)
	if res["nickname"] != "小明" {
		t.Fatalf("normalized nickname = %v", res["nickname"])
	}
	stdout, _, code = runCLIDir(t, dir, "--json", "profile", "show")
	if code != 0 {
		t.Fatalf("profile show exit=%d", code)
	}
	show := decodeJSONOut[map[string]any](t, stdout)
	if show["nickname"] != "小明" {
		t.Fatalf("profile show nickname = %v", show["nickname"])
	}
	if dn, _ := show["device_name"].(string); dn == "" {
		t.Fatalf("device_name must be auto-detected read-only value")
	}
	if ss, _ := show["secret_store"].(string); ss != "dpapi" && ss != "file-test-fallback" {
		t.Fatalf("secret_store = %q", ss)
	}
	// 非法昵称：稳定错误码 + 中文说明；不改变已有昵称。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "profile", "nickname", "一二三四五六七八九")
	if code != 1 || !strings.Contains(stderr, "INVALID_NICKNAME") {
		t.Fatalf("invalid nickname: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
	stdout, _, code = runCLIDir(t, dir, "--json", "profile", "show")
	if code != 0 || decodeJSONOut[map[string]any](t, stdout)["nickname"] != "小明" {
		t.Fatalf("invalid nickname must not overwrite saved value")
	}
	// 清空昵称（恢复默认展示：DeviceName）。
	stdout, _, code = runCLIDir(t, dir, "--json", "profile", "nickname", "--clear")
	if code != 0 || decodeJSONOut[map[string]any](t, stdout)["nickname"] != "" {
		t.Fatalf("clear nickname failed: code=%d out=%s", code, stdout)
	}
	// 空数据目录：status --json 输出空网络列表 + 托盘状态；tunnel toggle 无操作。
	dir2 := t.TempDir()
	stdout, _, code = runCLIDir(t, dir2, "--json", "status")
	if code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	st := decodeJSONOut[struct {
		DeviceName string                  `json:"device_name"`
		Nickname   string                  `json:"nickname"`
		Networks   []client.NetworkStatus  `json:"networks"`
		Tunnel     client.TunnelSwitchInfo `json:"tunnel_switch"`
	}](t, stdout)
	if st.DeviceName == "" || st.Networks == nil || len(st.Networks) != 0 || st.Tunnel.CanToggle {
		t.Fatalf("empty status wrong: %+v", st)
	}
	stdout, _, code = runCLIDir(t, dir2, "--json", "tunnel", "toggle")
	if code != 0 {
		t.Fatalf("tunnel toggle empty exit=%d", code)
	}
	tr := decodeJSONOut[client.ToggleResult](t, stdout)
	if tr.Action != "none" || len(tr.Items) != 0 || tr.Tray.CanToggle {
		t.Fatalf("empty toggle result wrong: %+v", tr)
	}
	// 旧邀请码/预览错误分类（不触网）。
	stdout, stderr, code = runCLIDir(t, dir2, "--json", "preview", "GLI1-abcde")
	if code != 1 || !strings.Contains(stderr, "INVITE_VERSION_UNSUPPORTED") || !strings.Contains(stdout, "INVITE_VERSION_UNSUPPORTED") {
		t.Fatalf("preview GLI1: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
	stdout, stderr, code = runCLIDir(t, dir2, "--json", "preview", "GLI2-not-a-valid-code")
	if code != 1 || !strings.Contains(stderr, "INVITE_MALFORMED") && !strings.Contains(stderr, "INVITE_CHECKSUM") && !strings.Contains(stderr, "INVITE_INVALID_ADDRESS") {
		t.Fatalf("preview malformed: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
}

// cliTestServer 是 CLI 端到端测试用的真实 server v2（合成证书/密钥，仅 127.0.0.1）。
type cliTestServer struct {
	srv     *server.Server
	addr    string
	hostKey string
	fp      protocol.Fingerprint
}

func startCLITestServer(t *testing.T) *cliTestServer {
	return startCLITestServerWith(t, nil)
}

// startCLITestServerWith 同 startCLITestServer，但允许测试调整服务端配置（如放宽按 IP 的加入/连接速率窗口，
// 便于在数秒内反复执行“一次性 CLI 重连”回归；不改变产品默认限流）。
func startCLITestServerWith(t *testing.T, mutate func(cfg *config.ServerConfig)) *cliTestServer {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("cli-e2e", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	certPath := filepath.Join(dir, "server.crt.pem")
	keyPath := filepath.Join(dir, "server.key.pem")
	if err := os.WriteFile(certPath, cert.CertPEM, 0o644); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, cert.KeyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("host key: %v", err)
	}
	raw, _ := protocol.ParseHostKey(hostKey)
	_, pub := protocol.DeriveHostKeyPair(raw)
	cfg := config.DefaultServerConfig()
	cfg.Listen = "127.0.0.1:0"
	cfg.ServerName = "cli-e2e"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.StateFile = filepath.Join(dir, "state.json")
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if mutate != nil {
		mutate(&cfg)
	}
	// v0.2.6（LN-R025-02）：CLI 端到端夹具使用生产默认关闭/冲刷参数（FlushDelay=75ms、FailCloseGrace=1s），
	// 不再以 5ms 短冲刷加速；权威失败响应帧的交付与生产语义一致。
	srv, err := server.New(&cfg, server.Options{})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("server.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return &cliTestServer{srv: srv, addr: addr.String(), hostKey: hostKey, fp: cert.Fingerprint}
}

func freeLocalPort(t *testing.T, network string) int {
	t.Helper()
	if network == "udp" {
		pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("free udp: %v", err)
		}
		p := pc.LocalAddr().(*net.UDPAddr).Port
		_ = pc.Close()
		return p
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free tcp: %v", err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return p
}

// TestCLIEndToEndHostFlow 用真实 server v2 串联 CLI 的完整房主流程（每次调用为独立进程语义，自动连接/退出仅释放连接）：
// host add → trust（探测/确认）→ profile nickname → host create → status --connect → invite new/show/list →
// tunnel create/check-port/list/toggle×2 → member list → network delete → 最终空列表。
func TestCLIEndToEndHostFlow(t *testing.T) {
	ts := startCLITestServer(t)
	dir := t.TempDir()

	// host add：建房密钥仅加密保存，输出只有掩码提示。
	stdout, stderr, code := runCLIDir(t, dir, "--json", "host", "add", "--server", ts.addr, "--host-key", ts.hostKey)
	if code != 0 {
		t.Fatalf("host add: code=%d stderr=%s", code, stderr)
	}
	if strings.Contains(stdout, ts.hostKey) || strings.Contains(stdout, ts.hostKey[len("glhost_"):]) {
		t.Fatalf("host add output leaked host key plaintext")
	}
	hi := decodeJSONOut[client.HostInfo](t, stdout)
	if hi.ServerAddress != ts.addr || hi.FingerprintPinned || !hi.HasHostKey || !strings.HasPrefix(hi.HostKeyHint, "glhost_••••") || hi.HostKeyID == "" {
		t.Fatalf("host add info wrong: %+v", hi)
	}

	// host trust 无 --yes：探测指纹、不发送凭据、退出码 3。
	stdout, _, code = runCLIDir(t, dir, "--json", "host", "trust", "--server", ts.addr)
	if code != 3 {
		t.Fatalf("host trust probe exit=%d, want 3", code)
	}
	probe := decodeJSONOut[map[string]any](t, stdout)
	if probe["observed_fingerprint"] != ts.fp.String() || probe["confirmed"] != false {
		t.Fatalf("trust probe output wrong: %v", probe)
	}
	stdout, stderr, code = runCLIDir(t, dir, "--json", "host", "trust", "--server", ts.addr, "--fingerprint", ts.fp.String(), "--yes")
	if code != 0 || !strings.Contains(stdout, `"confirmed": true`) {
		t.Fatalf("host trust confirm: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}

	// 全局昵称（离线时仅保存，重连/建网时携带）。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "profile", "nickname", "房主甲")
	if code != 0 || !strings.Contains(stdout, `"nickname": "房主甲"`) {
		t.Fatalf("profile nickname: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}

	// host create：NETWORK_CREATE + 上线；宿主资料携带全局昵称与只读设备名。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "host", "create", "--server", ts.addr, "--name", "测试网络")
	if code != 0 {
		t.Fatalf("host create: code=%d stderr=%s", code, stderr)
	}
	hst := decodeJSONOut[client.NetworkStatus](t, stdout)
	if len(hst.NetworkID) != 32 || hst.State != client.StateOnline || hst.MyRole != protocol.RoleHost || hst.Name != "测试网络" || hst.Snapshot.Host.Nickname != "房主甲" || hst.Snapshot.Host.DeviceName == "" {
		t.Fatalf("host create status wrong: %+v", hst)
	}
	nid := hst.NetworkID

	// status --connect：一次性 CLI 自动连接并显示在线快照。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "status", "--network", nid, "--connect")
	if code != 0 {
		t.Fatalf("status --connect: code=%d stderr=%s", code, stderr)
	}
	st := decodeJSONOut[client.NetworkStatus](t, stdout)
	if st.State != client.StateOnline || !st.Connected || !st.HasSnapshot || st.Snapshot.Host.Nickname != "房主甲" || st.Revision == 0 {
		t.Fatalf("status --connect wrong: state=%s connected=%v nickname=%q", st.State, st.Connected, st.Snapshot.Host.Nickname)
	}

	// invite new：房主 1 日邀请码（GLI2 文本仅本地）。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "invite", "new", "--network", nid, "--ttl", "1d")
	if code != 0 {
		t.Fatalf("invite new: code=%d stderr=%s", code, stderr)
	}
	inv := decodeJSONOut[client.InviteResult](t, stdout)
	if !strings.HasPrefix(inv.Code, "GLI2-") || inv.TTLSeconds != 86400 || inv.InviterRole != protocol.RoleHost || inv.ExpiresAt == 0 || len(inv.InviteID) != 32 {
		t.Fatalf("invite new result wrong: ttl=%d role=%v codePrefix=%q", inv.TTLSeconds, inv.InviterRole, inv.Code[:min(5, len(inv.Code))])
	}
	stdout, stderr, code = runCLIDir(t, dir, "--json", "invite", "show", "--network", nid)
	if code != 0 {
		t.Fatalf("invite show: code=%d stderr=%s", code, stderr)
	}
	cur := decodeJSONOut[client.InviteResult](t, stdout)
	if cur.Code != inv.Code || cur.InviteID != inv.InviteID {
		t.Fatalf("invite show differs from generated code")
	}
	stdout, stderr, code = runCLIDir(t, dir, "--json", "invite", "list", "--network", nid)
	if code != 0 {
		t.Fatalf("invite list: code=%d stderr=%s", code, stderr)
	}
	recs := decodeJSONOut[[]protocol.InviteRecord](t, stdout)
	if len(recs) != 1 || recs[0].InviteID.String() != inv.InviteID || recs[0].Status != protocol.InviteStatusActive {
		t.Fatalf("invite list wrong: %+v", recs)
	}
	// 玩家固定 600 秒：房主传 600 应报 INVITE_TTL_INVALID（不发送）。
	_, stderr, code = runCLIDir(t, dir, "--json", "invite", "new", "--network", nid, "--ttl", "600")
	if code != 1 || !strings.Contains(stderr, "INVITE_TTL_INVALID") {
		t.Fatalf("host invite with 600: code=%d stderr=%q", code, stderr)
	}

	// tunnel create：自有 TCP 隧道（本地端口仅登记，无需真实服务）。
	localPort := freeLocalPort(t, "tcp")
	extPort := freeLocalPort(t, "tcp")
	stdout, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "create", "--network", nid, "--name", "测试隧道", "--protocol", "tcp", "--local-port", itoaTest(localPort), "--external-port", itoaTest(extPort))
	if code != 0 {
		t.Fatalf("tunnel create: code=%d stderr=%s", code, stderr)
	}
	tst := decodeJSONOut[client.NetworkStatus](t, stdout)
	var tun protocol.Tunnel
	for _, tt := range tst.Snapshot.Tunnels {
		if tt.Name == "测试隧道" {
			tun = tt
		}
	}
	if tun.ServiceID.IsZero() || tun.OwnerType != protocol.OwnerTypeHost || !tun.Enabled || !tun.Online || tun.LocalPort != localPort || tun.ExternalPort != extPort {
		t.Fatalf("created tunnel wrong: %+v", tun)
	}
	sid := tun.ServiceID.String()
	// check-port：已占用 → PORT_CONFLICT；其它协议同端口可用。
	_, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "check-port", "--network", nid, "--protocol", "tcp", "--external-port", itoaTest(extPort))
	if code != 1 || !strings.Contains(stderr, "PORT_CONFLICT") {
		t.Fatalf("check-port conflict: code=%d stderr=%q", code, stderr)
	}
	stdout, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "check-port", "--network", nid, "--protocol", "udp", "--external-port", itoaTest(extPort))
	if code != 0 || !strings.Contains(stdout, `"available": true`) {
		t.Fatalf("check-port other protocol: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	// tunnel list。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "list", "--network", nid)
	if code != 0 {
		t.Fatalf("tunnel list: code=%d stderr=%s", code, stderr)
	}
	tl := decodeJSONOut[[]protocol.Tunnel](t, stdout)
	if len(tl) != 1 || tl[0].ServiceID.String() != sid || !tl[0].Online {
		t.Fatalf("tunnel list wrong: %+v", tl)
	}
	// tunnel toggle（托盘语义）：任一启用 → 全部停用；再切换 → 全部启用。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "toggle")
	if code != 0 {
		t.Fatalf("tunnel toggle disable: code=%d stderr=%s", code, stderr)
	}
	tr := decodeJSONOut[client.ToggleResult](t, stdout)
	if tr.Action != "disabled" || tr.SucceededCount != 1 || tr.FailedCount != 0 || len(tr.Items) != 1 || tr.Items[0].Outcome != "ok" || tr.Tray.WillDisable {
		t.Fatalf("toggle disable result wrong: %+v", tr)
	}
	stdout, stderr, code = runCLIDir(t, dir, "--json", "tunnel", "toggle")
	if code != 0 {
		t.Fatalf("tunnel toggle enable: code=%d stderr=%s", code, stderr)
	}
	tr = decodeJSONOut[client.ToggleResult](t, stdout)
	if tr.Action != "enabled" || tr.SucceededCount != 1 || tr.FailedCount != 0 || len(tr.Items) != 1 || !tr.Tray.WillDisable || tr.Tray.Label != "关闭所有隧道" {
		t.Fatalf("toggle enable result wrong: %+v", tr)
	}
	// member list：无成员（空数组）。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "member", "list", "--network", nid)
	if code != 0 || strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("member list: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	// 角色/成员越权预检：member role 给自己（房主不是成员）→ MEMBER_NOT_FOUND / 无效 member。
	_, stderr, code = runCLIDir(t, dir, "--json", "member", "role", "--network", nid, "--member", "00000000000000000000000000000001", "--role", "admin")
	if code != 1 || !strings.Contains(stderr, "MEMBER_NOT_FOUND") {
		t.Fatalf("member role unknown: code=%d stderr=%q", code, stderr)
	}

	// network delete：显式永久删除服务端网络（唯一会删除远端网络的 CLI 操作）。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "network", "delete", "--network", nid)
	if code != 0 || !strings.Contains(stdout, `"deleted": true`) {
		t.Fatalf("network delete: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	stdout, _, code = runCLIDir(t, dir, "--json", "network", "list")
	if code != 0 || strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("network list after delete: code=%d stdout=%q", code, stdout)
	}
	stdout, _, code = runCLIDir(t, dir, "--json", "host", "list")
	if code != 0 {
		t.Fatalf("host list exit=%d", code)
	}
	hosts := decodeJSONOut[[]client.HostInfo](t, stdout)
	if len(hosts) != 1 || len(hosts[0].NetworkIDs) != 0 || !hosts[0].FingerprintPinned || !hosts[0].HasHostKey {
		t.Fatalf("host list after delete wrong: %+v", hosts)
	}
}

// TestCLIEndToEndMemberInviteListAfterRoleChange 用真实 server v2 复现 Linux 复测 LN-002 报告场景
// （全部为独立的一次性 CLI 调用 = 每次重新打开 Manager → StartNetwork → WaitReady → 读取/打印）：
//
//	房主建网/发码 → 成员导入为访客 → `invite list --json` 为 []（访客仅自己的记录，当前为空）→
//	房主提升成员为管理员 → 成员 `invite new` 生成 7d 码 A、再替换为 1d 码 B →
//	多次独立进程 `invite list --json` 每次都立即得到 A(replaced)+B(active)（修复前报告环境为 []）→
//	`invite show --json` 立即可用（CurrentInvite 依赖同一初始邀请同步）→
//	房主降成员为玩家（B → invalid/role_changed）→ 多次独立进程 `invite list --json` 每次都得到
//	自己的全部历史 A(replaced)+B(invalid/role_changed)，不含房主/他人记录与任何密钥字段 →
//	玩家固定 600 秒：7d 拒绝（INVITE_TTL_INVALID），600 生成新码 C，列表为 A(replaced)+B(invalid)+C(active) →
//	房主 `invite list --json` 看到全部记录（自己的 + 成员的 A/B/C）。
func TestCLIEndToEndMemberInviteListAfterRoleChange(t *testing.T) {
	ts := startCLITestServerWith(t, func(cfg *config.ServerConfig) {
		// 回归刻意在数秒内反复模拟一次性 CLI 重连（每次 MEMBER_RESUME 计入加入尝试窗口）；
		// 放宽测试服务端限流以免掩盖被测同步时序（产品默认限流不变）。
		cfg.RateLimits.JoinAttemptsPerMinutePerIP = 2000
		cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 500
	})
	hostDir := filepath.Join(t.TempDir(), "host")
	memberDir := filepath.Join(t.TempDir(), "member")
	for _, dir := range []string{hostDir, memberDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	// 房主：add → trust(探测+确认) → create。
	if _, stderr, code := runCLIDir(t, hostDir, "--json", "host", "add", "--server", ts.addr, "--host-key", ts.hostKey); code != 0 {
		t.Fatalf("host add: code=%d stderr=%s", code, stderr)
	}
	if _, _, code := runCLIDir(t, hostDir, "--json", "host", "trust", "--server", ts.addr); code != 3 {
		t.Fatalf("host trust probe exit=%d, want 3", code)
	}
	if _, stderr, code := runCLIDir(t, hostDir, "--json", "host", "trust", "--server", ts.addr, "--fingerprint", ts.fp.String(), "--yes"); code != 0 {
		t.Fatalf("host trust confirm: code=%d stderr=%s", code, stderr)
	}
	stdout, stderr, code := runCLIDir(t, hostDir, "--json", "host", "create", "--server", ts.addr, "--name", "LN002 CLI")
	if code != 0 {
		t.Fatalf("host create: code=%d stderr=%s", code, stderr)
	}
	hst := decodeJSONOut[client.NetworkStatus](t, stdout)
	nid := hst.NetworkID
	if len(nid) != 32 || hst.State != client.StateOnline {
		t.Fatalf("host create wrong: nid=%q state=%s", nid, hst.State)
	}

	// 房主生成首枚邀请码并用它让成员导入（一律访客）。
	stdout, stderr, code = runCLIDir(t, hostDir, "--json", "invite", "new", "--network", nid, "--ttl", "1d")
	if code != 0 {
		t.Fatalf("host invite new: code=%d stderr=%s", code, stderr)
	}
	hostInv := decodeJSONOut[client.InviteResult](t, stdout)
	if !strings.HasPrefix(hostInv.Code, "GLI2-") || hostInv.InviterRole != protocol.RoleHost {
		t.Fatalf("host invite result wrong: role=%v prefix=%q", hostInv.InviterRole, hostInv.Code[:min(5, len(hostInv.Code))])
	}
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "import", hostInv.Code)
	if code != 0 {
		t.Fatalf("member import: code=%d stderr=%s", code, stderr)
	}
	mst := decodeJSONOut[client.NetworkStatus](t, stdout)
	mid := mst.MyMemberID
	if len(mid) != 32 || mst.MyRole != protocol.RoleGuest || mst.State != client.StateOnline || !mst.Connected {
		t.Fatalf("member import state wrong: role=%v state=%s connected=%v mid=%q", mst.MyRole, mst.State, mst.Connected, mid)
	}
	// ImportInvite 返回（WaitReady 完成）时访客的可见邀请已同步：访客无自己的记录 → 空（非缺失/非含他人记录）。
	if len(mst.Invites) != 0 {
		t.Fatalf("guest import immediate Invites = %+v, want empty", mst.Invites)
	}

	readMemberInvites := func(round int) ([]protocol.InviteRecord, string) {
		t.Helper()
		stdout, stderr, code := runCLIDir(t, memberDir, "--json", "invite", "list", "--network", nid)
		if code != 0 {
			t.Fatalf("member invite list round %d: code=%d stderr=%s", round, code, stderr)
		}
		recs := decodeJSONOut[[]protocol.InviteRecord](t, stdout)
		// 原始 JSON 中不得出现任何密钥/哈希字段（仅元数据）。
		lower := strings.ToLower(stdout)
		for _, forbidden := range []string{`"code"`, "key_hash", `"key"`} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("invite list raw JSON contains forbidden field %s: %s", forbidden, stdout)
			}
		}
		return recs, stdout
	}
	cliInvite := func(t *testing.T, recs []protocol.InviteRecord, inviteID string) protocol.InviteRecord {
		t.Helper()
		for _, r := range recs {
			if r.InviteID.String() == inviteID {
				return r
			}
		}
		t.Fatalf("invite %s missing from CLI list: %+v", inviteID, recs)
		return protocol.InviteRecord{}
	}
	assertOwnMemberInvites := func(t *testing.T, recs []protocol.InviteRecord) {
		t.Helper()
		for _, r := range recs {
			if r.InviterType != protocol.OwnerTypeMember || r.InviterID.String() != mid {
				t.Fatalf("member CLI list contains non-own/host record: %+v (all=%+v)", r, recs)
			}
		}
	}

	// ---- 访客：一次性 CLI invite list --json 为 [] ----
	guestRecs, guestRaw := readMemberInvites(0)
	if len(guestRecs) != 0 || strings.TrimSpace(guestRaw) != "[]" {
		t.Fatalf("guest one-shot invite list = %q, want []", strings.TrimSpace(guestRaw))
	}

	// ---- 提升为管理员；管理员生成 A(7d)，再替换为 B(1d) ----
	stdout, stderr, code = runCLIDir(t, hostDir, "--json", "member", "role", "--network", nid, "--member", mid, "--role", "admin")
	if code != 0 {
		t.Fatalf("host promote admin: code=%d stderr=%s", code, stderr)
	}
	promoted := decodeJSONOut[client.NetworkStatus](t, stdout)
	if mem, ok := promoted.FindMember(mid); !ok || mem.Role != protocol.RoleAdmin {
		t.Fatalf("host snapshot after promotion missing admin target: %+v", promoted.Snapshot.Members)
	}
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "new", "--network", nid, "--ttl", "7d")
	if code != 0 {
		t.Fatalf("admin invite new A(7d): code=%d stderr=%s", code, stderr)
	}
	invA := decodeJSONOut[client.InviteResult](t, stdout)
	if invA.InviterRole != protocol.RoleAdmin || invA.TTLSeconds != 604800 || invA.InviteID == hostInv.InviteID {
		t.Fatalf("admin invite A wrong: role=%v ttl=%d", invA.InviterRole, invA.TTLSeconds)
	}
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "new", "--network", nid, "--ttl", "1d")
	if code != 0 {
		t.Fatalf("admin invite new B(1d): code=%d stderr=%s", code, stderr)
	}
	invB := decodeJSONOut[client.InviteResult](t, stdout)
	if invB.InviterRole != protocol.RoleAdmin || invB.TTLSeconds != 86400 || invB.Code == invA.Code || invB.InviteID == invA.InviteID {
		t.Fatalf("admin invite B wrong: role=%v ttl=%d", invB.InviterRole, invB.TTLSeconds)
	}

	// ---- 管理员：多次独立一次性 CLI invite list --json 立即看到自己的全部历史 A(replaced)+B(active) ----
	for round := 0; round < 6; round++ {
		recs, _ := readMemberInvites(round)
		if len(recs) != 2 {
			t.Fatalf("admin one-shot invite list round %d = %+v, want A(replaced)+B(active)", round, recs)
		}
		if r := cliInvite(t, recs, invA.InviteID); r.Status != protocol.InviteStatusReplaced || r.InvalidReason != protocol.InviteReasonReplaced || r.InviterRole != protocol.RoleAdmin {
			t.Fatalf("admin round %d: A wrong: %+v", round, r)
		}
		if r := cliInvite(t, recs, invB.InviteID); r.Status != protocol.InviteStatusActive || r.InvalidReason != "" || r.TTLSeconds != 86400 {
			t.Fatalf("admin round %d: B wrong: %+v", round, r)
		}
		assertOwnMemberInvites(t, recs)
	}
	// 一次性 CLI `invite show --json` 同样依赖初始邀请同步：立即返回当前可分享的 B。
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "show", "--network", nid)
	if code != 0 {
		t.Fatalf("admin one-shot invite show: code=%d stderr=%s", code, stderr)
	}
	cur := decodeJSONOut[client.InviteResult](t, stdout)
	if cur.InviteID != invB.InviteID || cur.Code != invB.Code {
		t.Fatalf("admin one-shot invite show mismatch: got id=%s, want %s", cur.InviteID, invB.InviteID)
	}

	// ---- 降为玩家：B → invalid/role_changed；多次一次性 CLI 仍能看到自己的撤权历史 ----
	stdout, stderr, code = runCLIDir(t, hostDir, "--json", "member", "role", "--network", nid, "--member", mid, "--role", "player")
	if code != 0 {
		t.Fatalf("host demote player: code=%d stderr=%s", code, stderr)
	}
	demoted := decodeJSONOut[client.NetworkStatus](t, stdout)
	if mem, ok := demoted.FindMember(mid); !ok || mem.Role != protocol.RolePlayer {
		t.Fatalf("host snapshot after demotion missing player target: %+v", demoted.Snapshot.Members)
	}
	checkPlayerHistory := func(t *testing.T, round int, wantExtraActive string) {
		t.Helper()
		recs, _ := readMemberInvites(round)
		wantLen := 2
		if wantExtraActive != "" {
			wantLen = 3
		}
		if len(recs) != wantLen {
			t.Fatalf("player one-shot invite list round %d = %+v, want %d records (own full history)", round, recs, wantLen)
		}
		if r := cliInvite(t, recs, invA.InviteID); r.Status != protocol.InviteStatusReplaced || r.InvalidReason != protocol.InviteReasonReplaced || r.InviterRole != protocol.RoleAdmin {
			t.Fatalf("player round %d: A wrong: %+v", round, r)
		}
		if r := cliInvite(t, recs, invB.InviteID); r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged || r.InviterRole != protocol.RoleAdmin {
			t.Fatalf("player round %d: B wrong (want invalid/role_changed): %+v", round, r)
		}
		if wantExtraActive != "" {
			if r := cliInvite(t, recs, wantExtraActive); r.Status != protocol.InviteStatusActive || r.TTLSeconds != 600 || r.InviterRole != protocol.RolePlayer {
				t.Fatalf("player round %d: new player invite wrong: %+v", round, r)
			}
		}
		assertOwnMemberInvites(t, recs)
	}
	for round := 0; round < 8; round++ {
		checkPlayerHistory(t, round, "")
	}

	// 玩家固定 600 秒：7d 被拒（INVITE_TTL_INVALID，不产生记录）；600 生成新码 C。
	_, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "new", "--network", nid, "--ttl", "7d")
	if code != 1 || !strings.Contains(stderr, "INVITE_TTL_INVALID") {
		t.Fatalf("player invite 7d: code=%d stderr=%q, want INVITE_TTL_INVALID", code, stderr)
	}
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "new", "--network", nid, "--ttl", "600")
	if code != 0 {
		t.Fatalf("player invite new C(600): code=%d stderr=%s", code, stderr)
	}
	invC := decodeJSONOut[client.InviteResult](t, stdout)
	if invC.InviterRole != protocol.RolePlayer || invC.TTLSeconds != 600 || invC.InviteID == invB.InviteID {
		t.Fatalf("player invite C wrong: role=%v ttl=%d", invC.InviterRole, invC.TTLSeconds)
	}
	for round := 0; round < 4; round++ {
		checkPlayerHistory(t, round+100, invC.InviteID)
	}
	// 一次性 CLI `invite show --json`：玩家当前可分享的是新 600 秒码 C（旧管理员码 B 已 invalid 不可分享）。
	stdout, stderr, code = runCLIDir(t, memberDir, "--json", "invite", "show", "--network", nid)
	if code != 0 {
		t.Fatalf("player one-shot invite show: code=%d stderr=%s", code, stderr)
	}
	curC := decodeJSONOut[client.InviteResult](t, stdout)
	if curC.InviteID != invC.InviteID || curC.Code != invC.Code || curC.TTLSeconds != 600 {
		t.Fatalf("player invite show after 600 refresh wrong: id=%s ttl=%d", curC.InviteID, curC.TTLSeconds)
	}

	// ---- 房主视角：一次性 CLI invite list 仍看到全部记录（自己的 active + 成员的 A/B/C），且不含密钥 ----
	stdout, stderr, code = runCLIDir(t, hostDir, "--json", "invite", "list", "--network", nid)
	if code != 0 {
		t.Fatalf("host invite list: code=%d stderr=%s", code, stderr)
	}
	hostRecs := decodeJSONOut[[]protocol.InviteRecord](t, stdout)
	if len(hostRecs) != 4 {
		t.Fatalf("host invite list = %+v, want 4 records (host active + member A/B/C)", hostRecs)
	}
	if r := cliInvite(t, hostRecs, hostInv.InviteID); r.InviterType != protocol.OwnerTypeHost || r.Status != protocol.InviteStatusActive {
		t.Fatalf("host own invite record wrong: %+v", r)
	}
	if r := cliInvite(t, hostRecs, invA.InviteID); r.Status != protocol.InviteStatusReplaced {
		t.Fatalf("host view of member A wrong: %+v", r)
	}
	if r := cliInvite(t, hostRecs, invB.InviteID); r.Status != protocol.InviteStatusInvalid || r.InvalidReason != protocol.InviteReasonRoleChanged {
		t.Fatalf("host view of member B wrong: %+v", r)
	}
	if r := cliInvite(t, hostRecs, invC.InviteID); r.Status != protocol.InviteStatusActive || r.InviterRole != protocol.RolePlayer {
		t.Fatalf("host view of member C wrong: %+v", r)
	}
	hostLower := strings.ToLower(stdout)
	for _, forbidden := range []string{`"code"`, "key_hash", `"key"`} {
		if strings.Contains(hostLower, forbidden) {
			t.Fatalf("host invite list raw JSON contains forbidden field %s: %s", forbidden, stdout)
		}
	}
}

func itoaTest(n int) string {
	// 小工具：避免在测试里引入 fmt。
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestCLIVLANCommandsEndToEnd 用真实 server v0.2.5（默认支持 VLAN）验证 CLI 的 vlan 子命令：
// capabilities/status/create/rooms/room/join/lease/stats/leave/delete 与错误码/用法错误；每次调用均为独立数据目录进程语义。
func TestCLIVLANCommandsEndToEnd(t *testing.T) {
	ts := startCLITestServer(t)
	dir := t.TempDir()
	must := func(args ...string) string {
		t.Helper()
		stdout, stderr, code := runCLIDir(t, dir, append([]string{"--json"}, args...)...)
		if code != 0 {
			t.Fatalf("gamelink-client %v: code=%d stderr=%s stdout=%s", args, code, stderr, stdout)
		}
		return stdout
	}
	// 准备：host add → trust --yes → host create。
	must("host", "add", "--server", ts.addr, "--host-key", ts.hostKey)
	must("host", "trust", "--server", ts.addr, "--fingerprint", ts.fp.String(), "--yes")
	hst := decodeJSONOut[client.NetworkStatus](t, must("host", "create", "--server", ts.addr, "--name", "CLI-VLAN网络"))
	nid := hst.NetworkID
	if len(nid) != 32 || hst.State != client.StateOnline {
		t.Fatalf("host create for VLAN CLI wrong: %+v", hst)
	}

	// capabilities：新服务端默认支持 VLAN，返回实际能力与限额。
	caps := decodeJSONOut[client.ServerCapabilities](t, must("vlan", "capabilities", "--network", nid))
	def := protocol.DefaultVLANCapability()
	if !caps.VLANSupported || caps.Source != "query" || caps.VLAN == nil || *caps.VLAN != def || !protocol.HasCapability(caps.Capabilities, protocol.CapabilityVLAN) {
		t.Fatalf("vlan capabilities output wrong: %+v", caps)
	}
	// 文本输出形态（供人工/运维使用）。
	if out, _, code := runCLIDir(t, dir, "vlan", "capabilities", "--network", nid); code != 0 || !strings.Contains(out, "VLAN 支持: true") || !strings.Contains(out, "MTU=1400") {
		t.Fatalf("vlan capabilities text wrong: code=%d out=%q", code, out)
	}

	// status：初始同步、无租约、Active=false；JSON 包装 vlan + data_stats。
	type statusWrap struct {
		VLAN      client.VLANStatus    `json:"vlan"`
		DataStats client.VLANDataStats `json:"data_stats"`
	}
	sw := decodeJSONOut[statusWrap](t, must("vlan", "status", "--network", nid))
	if !sw.VLAN.Supported || !sw.VLAN.Synced || !sw.VLAN.Connected || sw.VLAN.Active || sw.VLAN.MyLease != nil || len(sw.VLAN.Rooms) != 0 || !sw.VLAN.CanManageRooms || !sw.VLAN.CanJoin {
		t.Fatalf("initial vlan status wrong: %+v", sw.VLAN)
	}
	// 文本 status 输出包含关键字段。
	if out, _, code := runCLIDir(t, dir, "vlan", "status", "--network", nid); code != 0 || !strings.Contains(out, "VLAN 支持: true") || !strings.Contains(out, "同步: true") || !strings.Contains(out, "自身租约: （无）") {
		t.Fatalf("vlan status text wrong: code=%d out=%q", code, out)
	}

	// create：房主创建房间（带静态范围）。
	vs := decodeJSONOut[client.VLANStatus](t, must("vlan", "create", "--network", nid, "--name", "主房间", "--subnet", "10.42.0.0/24", "--pool-start", "10.42.0.10", "--pool-end", "10.42.0.20", "--static-start", "10.42.0.100", "--static-end", "10.42.0.105"))
	if len(vs.Rooms) != 1 || vs.Rooms[0].Name != "主房间" || vs.Rooms[0].Subnet != "10.42.0.0/24" || vs.Rooms[0].PoolStart != "10.42.0.10" || vs.Rooms[0].PoolEnd != "10.42.0.20" || vs.Rooms[0].StaticStart != "10.42.0.100" || vs.Rooms[0].StaticEnd != "10.42.0.105" {
		t.Fatalf("vlan create output wrong: %+v", vs)
	}
	rid := vs.Rooms[0].RoomID.String()

	// rooms / room 详情。
	rooms := decodeJSONOut[[]protocol.VLANRoom](t, must("vlan", "rooms", "--network", nid))
	if len(rooms) != 1 || rooms[0].RoomID.String() != rid || rooms[0].Name != "主房间" {
		t.Fatalf("vlan rooms output wrong: %+v", rooms)
	}
	detail := decodeJSONOut[client.VLANRoomDetail](t, must("vlan", "room", "--network", nid, "--room", rid))
	if detail.Room.RoomID.String() != rid || detail.NetworkID != nid || !detail.CanManage || len(detail.Leases) != 0 || detail.MyLease != nil {
		t.Fatalf("vlan room detail wrong: %+v", detail)
	}

	// 错误映射：坏子网 → VLAN_INVALID_SUBNET（退出码 1 + 可识别 code）；缺少 --network → 用法错误（退出码 2）。
	stdout, stderr, code := runCLIDir(t, dir, "--json", "vlan", "create", "--network", nid, "--name", "坏", "--subnet", "8.8.8.0/24", "--pool-start", "8.8.8.10", "--pool-end", "8.8.8.20")
	if code != 1 || !strings.Contains(stderr, "VLAN_INVALID_SUBNET") || !strings.Contains(stdout, "VLAN_INVALID_SUBNET") {
		t.Fatalf("invalid subnet CLI error wrong: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if _, _, code := runCLIDir(t, dir, "vlan", "status"); code != 2 {
		t.Fatalf("vlan status without --network exit=%d, want 2", code)
	}
	if _, stderr, code := runCLIDir(t, dir, "--json", "vlan", "bogus", "--network", nid); code != 2 || !strings.Contains(stderr, "未知 vlan 子命令") {
		t.Fatalf("unknown vlan subcommand: code=%d stderr=%q", code, stderr)
	}

	// join auto：房主加入 → 自动池最小 .10；Active=true、MyLease/MyRoom 正确。
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "join", "--network", nid, "--room", rid, "--mode", "auto"))
	if vs.MyLease == nil || vs.MyLease.IP != "10.42.0.10" || vs.MyLease.Mode != protocol.VLANModeAuto || vs.MyLease.OwnerType != protocol.OwnerTypeHost || !vs.MyLease.OwnerID.IsZero() || vs.MyRoom == nil || vs.MyRoom.RoomID.String() != rid || !vs.Active {
		t.Fatalf("vlan join auto output wrong: lease=%+v room=%+v active=%v", vs.MyLease, vs.MyRoom, vs.Active)
	}
	// lease static：在同一房间切换到静态 .100（assigned_at 保持，mode 变 static）。
	assigned := vs.MyLease.AssignedAt
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "lease", "--network", nid, "--room", rid, "--mode", "static", "--ip", "10.42.0.100"))
	if vs.MyLease == nil || vs.MyLease.IP != "10.42.0.100" || vs.MyLease.Mode != protocol.VLANModeStatic || vs.MyLease.AssignedAt != assigned || !vs.Active {
		t.Fatalf("vlan lease static output wrong: %+v active=%v", vs.MyLease, vs.Active)
	}
	// room 详情此时含本机租约；status 显示 Active 与自身租约。
	detail = decodeJSONOut[client.VLANRoomDetail](t, must("vlan", "room", "--network", nid, "--room", rid))
	if len(detail.Leases) != 1 || detail.Leases[0].IP != "10.42.0.100" || detail.MyLease == nil || detail.MyLease.IP != "10.42.0.100" {
		t.Fatalf("vlan room detail with lease wrong: %+v", detail)
	}
	sw = decodeJSONOut[statusWrap](t, must("vlan", "status", "--network", nid))
	if !sw.VLAN.Active || sw.VLAN.MyLease == nil || sw.VLAN.MyLease.IP != "10.42.0.100" || len(sw.VLAN.Rooms) != 1 || len(sw.VLAN.Leases) != 1 {
		t.Fatalf("vlan status with lease wrong: %+v", sw.VLAN)
	}
	if out, _, code := runCLIDir(t, dir, "vlan", "status", "--network", nid); code != 0 || !strings.Contains(out, "数据面可用: true") || !strings.Contains(out, "自身租约:") || !strings.Contains(out, "10.42.0.100") {
		t.Fatalf("vlan status text with lease wrong: code=%d out=%q", code, out)
	}
	// stats：JSON 输出 VLANDataStats（尚无流量 → 全零）。
	stats := decodeJSONOut[client.VLANDataStats](t, must("vlan", "stats", "--network", nid))
	if stats.PacketsSent != 0 || stats.PacketsReceived != 0 || stats.SendRejected != 0 {
		t.Fatalf("initial vlan stats should be zero: %+v", stats)
	}
	// 错误：访客/权限不适用；重复以不同 static IP JOIN → VLAN_ALREADY_JOINED（退出码 1，可识别 code）。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "vlan", "join", "--network", nid, "--room", rid, "--mode", "static", "--ip", "10.42.0.101")
	if code != 1 || !strings.Contains(stderr, "VLAN_ALREADY_JOINED") || !strings.Contains(stdout, "VLAN_ALREADY_JOINED") {
		t.Fatalf("already joined CLI error wrong: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	// leave：幂等释放租约；再次 leave 仍成功；status 回到无租约/Active=false。
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "leave", "--network", nid, "--room", rid))
	if vs.MyLease != nil || vs.MyRoom != nil || vs.Active {
		t.Fatalf("vlan leave output wrong: %+v", vs)
	}
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "leave", "--network", nid, "--room", rid))
	if vs.MyLease != nil || vs.Active {
		t.Fatalf("vlan leave idempotent output wrong: %+v", vs)
	}
	// update：全量更新房间（改名/调整自动池），随后 delete 清空。
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "update", "--network", nid, "--room", rid, "--name", "主房间-改", "--subnet", "10.42.0.0/24", "--pool-start", "10.42.0.30", "--pool-end", "10.42.0.40"))
	if len(vs.Rooms) != 1 || vs.Rooms[0].Name != "主房间-改" || vs.Rooms[0].PoolStart != "10.42.0.30" || vs.Rooms[0].PoolEnd != "10.42.0.40" {
		t.Fatalf("vlan update output wrong: %+v", vs)
	}
	vs = decodeJSONOut[client.VLANStatus](t, must("vlan", "delete", "--network", nid, "--room", rid))
	if len(vs.Rooms) != 0 || len(vs.Leases) != 0 || vs.Active || vs.MyLease != nil {
		t.Fatalf("vlan delete output wrong: %+v", vs)
	}
	// 删除后再加入 → VLAN_ROOM_NOT_FOUND。
	stdout, stderr, code = runCLIDir(t, dir, "--json", "vlan", "join", "--network", nid, "--room", rid, "--mode", "auto")
	if code != 1 || !strings.Contains(stderr, "VLAN_ROOM_NOT_FOUND") || !strings.Contains(stdout, "VLAN_ROOM_NOT_FOUND") {
		t.Fatalf("join deleted room CLI error wrong: code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
}
