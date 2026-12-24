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
	for _, want := range []string{"profile nickname", "host trust", "host create", "invite refresh", "invite revoke", "member role", "member kick", "tunnel toggle", "tunnel lock", "network delete", "network remove", "import", "GLI2", "gamelink/2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help output missing %q", want)
		}
	}
	out, _, code = runCLI(t, "version")
	if code != 0 || !strings.Contains(out, "gamelink-client "+client.ClientVersion) || !strings.Contains(out, "gamelink/2") {
		t.Fatalf("version output wrong: code=%d out=%q", code, out)
	}
	if client.ClientVersion != "2.0.0" {
		t.Fatalf("CLI/client version = %q, want 2.0.0", client.ClientVersion)
	}
	out, _, code = runCLI(t, "--json", "version")
	if code != 0 {
		t.Fatalf("version --json exit=%d", code)
	}
	vj := decodeJSONOut[map[string]any](t, out)
	if vj["version"] != "2.0.0" || vj["alpn"] != "gamelink/2" {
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
	srv, err := server.New(&cfg, server.Options{FlushDelay: 5 * time.Millisecond})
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
