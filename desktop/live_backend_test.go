package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

/* ------------------------------ 真实服务端 / 本机回显 测试夹具 ------------------------------ */

type testRelay struct {
	srv     *server.Server
	dir     string
	addr    string
	hostKey string
	fp      string
}

// startTestRelay 在 127.0.0.1 的临时 UDP 端口启动真实 Game Link 服务端（server 包，与生产同一实现）。
func startTestRelay(t *testing.T) *testRelay {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-desktop-test-relay", time.Now(), 24*time.Hour)
	if err != nil {
		t.Fatalf("generate cert: %v", err)
	}
	certPath := filepath.Join(dir, "server.crt.pem")
	keyPath := filepath.Join(dir, "server.key.pem")
	if err := os.WriteFile(certPath, cert.CertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, cert.KeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	pub := protocol.PublicKeyFromEd25519(protocol.HostPublicKeyFromRaw(raw))

	cfg := config.DefaultServerConfig()
	cfg.Listen = "127.0.0.1:0"
	cfg.ServerName = "Game Link Desktop Test Relay"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.HostPublicKey = pub
	// 放宽限速，避免测试里短时间多次连接/操作触发限流。
	rl := cfg.RateLimits
	rl.MaxConnectionsPerIP = 512
	rl.ConnectionAttemptsPerSecondPerIP = 2000
	rl.AuthFailuresPerMinutePerIP = 10000
	rl.JoinAttemptsPerMinutePerIP = 10000
	rl.ControlRequestsPerSecondPerConn = 2000
	rl.RelayOpensPerSecondPerConn = 2000
	rl.DatagramsPerSecondPerConn = 200000
	rl.DatagramsPerSecondPerRoom = 200000
	rl.RelayBytesPerSecondPerRoom = 1 << 30
	cfg.RateLimits = rl
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults: %v", err)
	}
	srv, err := server.New(&cfg, server.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("server.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return &testRelay{srv: srv, dir: dir, addr: strings.ToLower(addr.String()), hostKey: hostKey, fp: srv.Fingerprint().String()}
}

// startTCPEcho 在 127.0.0.1 随机端口启动回显服务，返回端口与命中计数。
func startTCPEcho(t *testing.T) (int, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	var hits atomic.Int64
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				hits.Add(1)
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &hits
}

func newTestLive(t *testing.T, dataDir string) *LiveBackend {
	t.Helper()
	b, err := NewLiveBackend(LiveOptions{
		DataDir:        dataDir,
		connectTimeout: 5 * time.Second,
		requestTimeout: 5 * time.Second,
		reconnectMin:   40 * time.Millisecond,
		reconnectMax:   250 * time.Millisecond,
		inviteWait:     4 * time.Second,
		createTimeout:  10 * time.Second,
		importTimeout:  15 * time.Second,
		probeTimeout:   5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLiveBackend: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func newTestApp(t *testing.T, dataDir string) *App {
	t.Helper()
	b := newTestLive(t, dataDir)
	app := NewAppWithBackend(b)
	app.startup(context.Background())
	t.Cleanup(func() { app.shutdown(context.Background()) })
	return app
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时：%s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func mustBootstrap(t *testing.T, app *App) Bootstrap {
	t.Helper()
	boot, err := app.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap: %v", err)
	}
	return boot
}

func findNet(boot Bootstrap, id string) *Network {
	for i := range boot.Networks {
		if boot.Networks[i].ID == id {
			return &boot.Networks[i]
		}
	}
	return nil
}

func findServer(boot Bootstrap, id string) *ServerProfile {
	for i := range boot.Servers {
		if boot.Servers[i].ID == id {
			return &boot.Servers[i]
		}
	}
	return nil
}

func networkNames(boot Bootstrap) []string {
	out := make([]string, 0, len(boot.Networks))
	for _, n := range boot.Networks {
		out = append(out, n.Name+"/"+n.Role+"/"+n.Status)
	}
	return out
}

func anyLogContains(logs []LogEntry, sub string) bool {
	for _, l := range logs {
		if strings.Contains(l.Message, sub) {
			return true
		}
	}
	return false
}

func flipHexChar(fp string) string {
	if fp[len(fp)-1] == '0' {
		return fp[:len(fp)-1] + "1"
	}
	return fp[:len(fp)-1] + "0"
}

/* ------------------------------ 测试 1：真实房主/成员完整流程（经由 App 绑定方法） ------------------------------ */

func TestLiveBackendHostMemberFlowViaBindings(t *testing.T) {
	relay := startTestRelay(t)
	echoPort, echoHits := startTCPEcho(t)
	hostDir := filepath.Join(t.TempDir(), "host-data")
	hostApp := newTestApp(t, hostDir)

	// 1) 首次启动：真实模式、空网络、无演示数据；启动日志可读。
	boot := mustBootstrap(t, hostApp)
	if boot.Mode != "live" || boot.Demo != nil {
		t.Fatalf("bootstrap mode/demo 异常：mode=%s demo=%+v", boot.Mode, boot.Demo)
	}
	if boot.About.Runtime != "wails" || boot.About.Channel != liveChannel || boot.About.Version != appVersion || boot.About.GoVersion == "" {
		t.Fatalf("about 异常：%+v", boot.About)
	}
	if len(boot.Networks) != 0 || len(boot.Servers) != 0 {
		t.Fatalf("首次启动应为空：networks=%v servers=%d", networkNames(boot), len(boot.Servers))
	}
	if len(boot.Logs) < 2 || boot.Logs[0].Level != "info" || boot.Logs[0].NetworkName != "系统" {
		t.Fatalf("启动日志缺失：%+v", boot.Logs)
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(boot.About.Storage, "DPAPI") || !strings.Contains(boot.About.Storage, "secrets.dat") {
			t.Fatalf("Windows 下 Storage 应说明 DPAPI/secrets.dat：%s", boot.About.Storage)
		}
	}
	if boot.Preferences.DeviceName != "我的电脑" || !boot.Preferences.AutoConnect {
		t.Fatalf("默认偏好异常：%+v", boot.Preferences)
	}

	// 2) 服务器设置校验（不触发网络）。
	cases := []struct {
		name string
		in   SaveServerInput
		want string
	}{
		{"空地址空密钥", SaveServerInput{Address: " ", HostKey: " "}, "请输入服务器地址。"},
		{"带协议前缀", SaveServerInput{Address: "https://relay.example.com", HostKey: "x"}, "无需填写 https:// 等前缀"},
		{"非法端口", SaveServerInput{Address: "relay.example.com:99999", HostKey: "x"}, "服务器地址格式不正确"},
		{"空密钥", SaveServerInput{Address: "new.example.com"}, "请输入建房密钥。"},
		{"密钥缺前缀", SaveServerInput{Address: "new.example.com", HostKey: "abc"}, "应以 glhost_ 开头"},
		{"密钥长度错误", SaveServerInput{Address: "new.example.com", HostKey: "glhost_abc"}, "建房密钥长度不正确"},
		{"密钥非法字符", SaveServerInput{Address: "new.example.com", HostKey: "glhost_" + strings.Repeat("n", 51) + "0"}, "包含无效字符"},
		{"全零密钥", SaveServerInput{Address: "new.example.com", HostKey: "glhost_" + strings.Repeat("y", 52)}, "不能使用全零密钥"},
		{"备注过长", SaveServerInput{Address: "new.example.com", HostKey: "x", Name: strings.Repeat("鸽", 33)}, "服务器备注过长"},
	}
	for _, tc := range cases {
		if _, err := hostApp.SaveServer(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want contains %q", tc.name, err, tc.want)
		}
	}

	// 3) 添加中继服务器：地址规范化、密钥只显示掩码、DPAPI 落盘且密文不含明文。
	hostKey1 := relay.hostKey // 仅测试使用：与服务端 init 匹配的建房密钥；保存时故意改写大小写并加空白验证规范化。
	added, err := hostApp.SaveServer(SaveServerInput{Address: "  " + relay.addr + "  ", Name: "  测试中继  ", HostKey: "  " + strings.ToUpper(hostKey1) + " "})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if added.ID != relay.addr || added.Address != relay.addr || added.Name != "测试中继" || !added.HasHostKey || added.HostKeyHint != "glhost_••••"+hostKey1[len(hostKey1)-4:] {
		t.Fatalf("新增服务器 DTO 异常：%+v", added)
	}
	if added.FingerprintPinned || added.Fingerprint != "" || added.Pending {
		t.Fatalf("新服务器不应已固定或已有待确认指纹：%+v", added)
	}
	rawProfile, _ := json.Marshal(added)
	if strings.Contains(string(rawProfile), hostKey1) || strings.Contains(string(rawProfile), `"hostKey"`) {
		t.Fatalf("服务器 DTO 不应包含明文建房密钥")
	}
	secretsPath := filepath.Join(hostDir, "secrets.dat")
	secretsBlob, readErr := os.ReadFile(secretsPath)
	if readErr != nil {
		t.Fatalf("未找到 DPAPI 密钥文件 %s：%v", secretsPath, readErr)
	}
	if bytes.Contains(secretsBlob, []byte(hostKey1)) || bytes.Contains(secretsBlob, []byte("glhost_")) {
		t.Fatalf("secrets.dat 中出现了明文建房密钥")
	}
	configBlob, _ := os.ReadFile(filepath.Join(hostDir, "config.json"))
	if bytes.Contains(configBlob, []byte(hostKey1)) || bytes.Contains(configBlob, []byte("glhost_")) {
		t.Fatalf("config.json 中出现了明文建房密钥")
	}
	if runtime.GOOS == "windows" && !bytes.HasPrefix(secretsBlob, []byte("GLDPAPI1")) {
		t.Fatalf("Windows 下 secrets.dat 应为 GLDPAPI1 DPAPI 密文，实际前缀：% x", secretsBlob[:min(8, len(secretsBlob))])
	}
	if runtime.GOOS != "windows" {
		t.Logf("非 Windows 测试环境使用 client 的文件回退密钥存储")
	}
	prefsBlob, _ := os.ReadFile(filepath.Join(hostDir, desktopPrefsFileName))
	if bytes.Contains(prefsBlob, []byte(hostKey1)) {
		t.Fatalf("desktop.json 不应包含密钥")
	}

	// 重复地址（大小写不同）应被拒绝。
	hostKeyDup, _ := protocol.GenerateHostKey()
	if _, err := hostApp.SaveServer(SaveServerInput{Address: strings.ToUpper(relay.addr), HostKey: hostKeyDup}); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("重复地址错误 = %v", err)
	}

	// 4) 未固定指纹前不能创建网络。
	if _, err := hostApp.CreateNetwork(CreateNetworkInput{Name: "真实联动房间", ServerID: added.ID, InviteTTL: "7d"}); err == nil || !strings.Contains(err.Error(), "证书指纹尚未确认") {
		t.Fatalf("未固定指纹创建网络错误 = %v", err)
	}
	if _, err := hostApp.CreateNetwork(CreateNetworkInput{Name: "  ", ServerID: added.ID, InviteTTL: "7d"}); err == nil || err.Error() != "请输入网络名称。" {
		t.Fatalf("空网络名错误 = %v", err)
	}
	if _, err := hostApp.CreateNetwork(CreateNetworkInput{Name: "x", ServerID: "no-such-server", InviteTTL: "7d"}); err == nil || !strings.Contains(err.Error(), "中继服务器不存在") {
		t.Fatalf("未知服务器错误 = %v", err)
	}

	// 5) TOFU：探测 → 展示待确认指纹 → 错误确认被拒 → 正确确认后固定。
	probe, err := hostApp.ProbeServerFingerprint(ProbeServerFingerprintInput{ServerID: added.ID})
	if err != nil {
		t.Fatalf("ProbeServerFingerprint: %v", err)
	}
	if probe.ServerID != relay.addr || probe.Address != relay.addr || probe.Fingerprint != relay.fp {
		t.Fatalf("探测结果异常：%+v（期望指纹 %s）", probe, relay.fp)
	}
	boot = mustBootstrap(t, hostApp)
	srvDTO := findServer(boot, relay.addr)
	if srvDTO == nil || srvDTO.FingerprintPinned || !srvDTO.Pending || srvDTO.Fingerprint != relay.fp {
		t.Fatalf("待确认指纹状态异常：%+v", srvDTO)
	}
	if _, err := hostApp.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: added.ID, Fingerprint: flipHexChar(relay.fp)}); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("错误指纹确认应被拒绝：%v", err)
	}
	if _, err := hostApp.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: added.ID, Fingerprint: "not-hex"}); err == nil || !strings.Contains(err.Error(), "指纹格式不正确") {
		t.Fatalf("非法指纹错误 = %v", err)
	}
	confirmed, err := hostApp.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: added.ID, Fingerprint: strings.ToUpper(relay.fp)})
	if err != nil {
		t.Fatalf("ConfirmServerFingerprint: %v", err)
	}
	if !confirmed.FingerprintPinned || confirmed.Pending || confirmed.Fingerprint != relay.fp || confirmed.ID != relay.addr || confirmed.Name != "测试中继" {
		t.Fatalf("确认后服务器 DTO 异常：%+v", confirmed)
	}
	if _, err := hostApp.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: "missing", Fingerprint: relay.fp}); err == nil || !strings.Contains(err.Error(), "服务器不存在") {
		t.Fatalf("未知服务器确认错误 = %v", err)
	}

	// 6) 创建网络：真实连接中继、生成 7 日邀请码、可解码且与服务器指纹/网络 ID 一致。
	net1, err := hostApp.CreateNetwork(CreateNetworkInput{Name: "真实联动房间", ServerID: added.ID, InviteTTL: "7d"})
	if err != nil {
		t.Fatalf("CreateNetwork: %v", err)
	}
	if net1.Role != "host" || net1.Status != "running" || !net1.Enabled || !net1.HostOnline || net1.ServerID != relay.addr || net1.ServerAddress != relay.addr || net1.ServerName != "测试中继" {
		t.Fatalf("创建的网络状态异常：%+v", net1)
	}
	if !protocol.IsMappingIPString(net1.LoopbackIP) || len(net1.ID) != 32 {
		t.Fatalf("回环地址/网络 ID 异常：%s %s", net1.LoopbackIP, net1.ID)
	}
	if net1.LatencyMs != nil || net1.Services == nil || len(net1.Services) != 0 || net1.Members == nil || len(net1.Members) != 0 {
		t.Fatalf("新网络字段异常：%+v", net1)
	}
	if net1.Invite == nil || net1.Invite.TTL != "7d" || net1.Invite.Version != 1 || net1.Invite.Code == "" {
		t.Fatalf("初始邀请码异常：%+v", net1.Invite)
	}
	dec1, err := invite.Decode(net1.Invite.Code)
	if err != nil {
		t.Fatalf("邀请码解码失败：%v", err)
	}
	if dec1.ServerAddress != relay.addr || dec1.NetworkID.String() != net1.ID || dec1.CertFingerprint.String() != relay.fp {
		t.Fatalf("邀请码内容不符：%+v", dec1)
	}
	nowSec := time.Now().Unix()
	if dec1.ExpiresAt != net1.Invite.ExpiresAt || dec1.ExpiresAt <= nowSec+6*86400 || dec1.ExpiresAt > nowSec+7*86400+5 {
		t.Fatalf("7 日邀请码有效期异常：%d (now=%d)", dec1.ExpiresAt, nowSec)
	}
	if delta := net1.Invite.ExpiresAt - net1.Invite.UpdatedAt; delta <= 0 || delta > 7*86400 || delta < 7*86400-120 {
		t.Fatalf("UpdatedAt/ExpiresAt 关系异常：delta=%d", delta)
	}
	boot = mustBootstrap(t, hostApp)
	if len(boot.Networks) != 1 || findNet(boot, net1.ID) == nil {
		t.Fatalf("创建后 bootstrap 网络异常：%v", networkNames(boot))
	}
	if !anyLogContains(boot.Logs, "真实联动房间") || !anyLogContains(boot.Logs, "已连接中继并在线") {
		t.Fatalf("创建网络后缺少运行日志：%+v", boot.Logs)
	}

	// 7) 端口映射：新增（在线下发）、重名校验、删除、离线保存。
	echoSvc, err := hostApp.AddService(AddServiceInput{NetworkID: net1.ID, Name: "Echo 测试服", Protocol: "tcp", LocalPort: echoPort, ExternalPort: echoPort})
	if err != nil {
		t.Fatalf("AddService(echo): %v", err)
	}
	if echoSvc.ID == "" || echoSvc.Name != "Echo 测试服" || echoSvc.Protocol != "tcp" || echoSvc.LocalPort != echoPort || echoSvc.ExternalPort != echoPort {
		t.Fatalf("AddService 结果异常：%+v", echoSvc)
	}
	if _, err := hostApp.AddService(AddServiceInput{NetworkID: net1.ID, Name: "UDP 联机大厅", Protocol: "udp", LocalPort: 19132, ExternalPort: 19132}); err != nil {
		t.Fatalf("AddService(udp): %v", err)
	}
	tempSvc, err := hostApp.AddService(AddServiceInput{NetworkID: net1.ID, Name: "临时映射", Protocol: "tcp", LocalPort: 9000, ExternalPort: 19000})
	if err != nil {
		t.Fatalf("AddService(temp): %v", err)
	}
	if _, err := hostApp.AddService(AddServiceInput{NetworkID: net1.ID, Name: "冲突映射", Protocol: "tcp", LocalPort: 9001, ExternalPort: echoPort}); err == nil || !strings.Contains(err.Error(), "已被「Echo 测试服」占用") {
		t.Fatalf("重复对外端口错误 = %v", err)
	}
	badCases := []struct {
		in   AddServiceInput
		want string
	}{
		{AddServiceInput{NetworkID: net1.ID, Name: " ", Protocol: "tcp", LocalPort: 1, ExternalPort: 1}, "请输入服务名称。"},
		{AddServiceInput{NetworkID: net1.ID, Name: "x", Protocol: "sctp", LocalPort: 1, ExternalPort: 1}, "协议仅支持 TCP 或 UDP。"},
		{AddServiceInput{NetworkID: net1.ID, Name: "x", Protocol: "tcp", LocalPort: 0, ExternalPort: 1}, "本地目标端口必须是 1–65535"},
		{AddServiceInput{NetworkID: net1.ID, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 70000}, "对外端口必须是 1–65535"},
		{AddServiceInput{NetworkID: "missing", Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 2}, "网络不存在"},
	}
	for _, tc := range badCases {
		if _, err := hostApp.AddService(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("AddService bad case err = %v, want contains %q", err, tc.want)
		}
	}
	if err := hostApp.RemoveService(RemoveServiceInput{NetworkID: net1.ID, ServiceID: tempSvc.ID}); err != nil {
		t.Fatalf("RemoveService: %v", err)
	}
	if err := hostApp.RemoveService(RemoveServiceInput{NetworkID: net1.ID, ServiceID: tempSvc.ID}); err == nil || strings.Contains(err.Error(), "SERVICE_NOT_FOUND:") {
		t.Fatalf("重复删除应返回本地化错误：%v", err)
	}
	boot = mustBootstrap(t, hostApp)
	hostSnap := findNet(boot, net1.ID)
	if len(hostSnap.Services) != 2 {
		t.Fatalf("删除后服务数量 = %d, want 2：%+v", len(hostSnap.Services), hostSnap.Services)
	}
	svcNames := []string{hostSnap.Services[0].Name, hostSnap.Services[1].Name}
	if !(contains(svcNames, "Echo 测试服") && contains(svcNames, "UDP 联机大厅")) || contains(svcNames, "临时映射") {
		t.Fatalf("服务列表异常：%v", svcNames)
	}
	if !anyLogContains(boot.Logs, "已添加端口映射并下发到中继") || !anyLogContains(boot.Logs, "已删除端口映射「临时映射」") {
		t.Fatalf("服务操作日志缺失：%+v", boot.Logs)
	}

	// 8) 邀请码有效期切换（1 日）/ 更换（3 日）：新密钥、旧码失效、版本递增、档位正确。
	rotated, err := hostApp.GenerateInvite(GenerateInviteInput{NetworkID: net1.ID, TTL: "1d"})
	if err != nil {
		t.Fatalf("GenerateInvite(1d): %v", err)
	}
	if rotated.Invite.Version != 2 || rotated.Invite.TTL != "1d" || rotated.Invite.Code == net1.Invite.Code {
		t.Fatalf("轮换后邀请码异常：%+v", rotated.Invite)
	}
	dec1d, err := invite.Decode(rotated.Invite.Code)
	if err != nil {
		t.Fatalf("新邀请码解码失败：%v", err)
	}
	if dec1d.InviteKey == dec1.InviteKey {
		t.Fatalf("更换邀请码必须生成新密钥")
	}
	if delta := rotated.Invite.ExpiresAt - rotated.Invite.UpdatedAt; delta <= 86400-120 || delta > 86400 {
		t.Fatalf("1 日邀请码 delta=%d 异常", delta)
	}
	rotated3d, err := hostApp.GenerateInvite(GenerateInviteInput{NetworkID: net1.ID, TTL: "3d"})
	if err != nil {
		t.Fatalf("GenerateInvite(3d): %v", err)
	}
	if rotated3d.Invite.Version != 3 || rotated3d.Invite.TTL != "3d" {
		t.Fatalf("第二次轮换异常：%+v", rotated3d.Invite)
	}
	if delta := rotated3d.Invite.ExpiresAt - rotated3d.Invite.UpdatedAt; delta <= 3*86400-120 || delta > 3*86400 {
		t.Fatalf("3 日邀请码 delta=%d 异常", delta)
	}
	if _, err := hostApp.GenerateInvite(GenerateInviteInput{NetworkID: net1.ID, TTL: "2d"}); err == nil || err.Error() != "邀请码有效期无效。" {
		t.Fatalf("非法有效期错误 = %v", err)
	}

	// 9) 停止网络：状态/开关/成员离线；离线时仍可取回当前邀请码，但不能更换；重新开启恢复在线。
	stopped, err := hostApp.SetNetworkEnabled(SetNetworkEnabledInput{NetworkID: net1.ID, Enabled: false})
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if stopped.Status != "stopped" || stopped.Enabled || stopped.HostOnline || stopped.Invite == nil || stopped.Invite.Code != rotated3d.Invite.Code {
		t.Fatalf("停止后网络状态异常：%+v", stopped)
	}
	if _, err := hostApp.GenerateInvite(GenerateInviteInput{NetworkID: net1.ID, TTL: "7d"}); err == nil || !strings.Contains(err.Error(), "未连接中继服务器") {
		t.Fatalf("离线更换邀请码应被拒绝：%v", err)
	}
	waitFor(t, 4*time.Second, "停止事件写入日志", func() bool {
		return anyLogContains(mustBootstrap(t, hostApp).Logs, "网络「真实联动房间」已停止")
	})
	restarted, err := hostApp.SetNetworkEnabled(SetNetworkEnabledInput{NetworkID: net1.ID, Enabled: true})
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if restarted.Status != "running" || !restarted.Enabled || !restarted.HostOnline || restarted.Invite == nil || restarted.Invite.Code != rotated3d.Invite.Code {
		t.Fatalf("重新开启后网络状态异常：%+v", restarted)
	}

	// 10) 第二个客户端（成员）导入同一枚邀请码。
	memberDir := filepath.Join(t.TempDir(), "member-data")
	memberApp := newTestApp(t, memberDir)
	prefs, err := memberApp.UpdatePreferences(UpdatePreferencesInput{DeviceName: strPtr("  小樱的测试机  ")})
	if err != nil || prefs.DeviceName != "小樱的测试机" {
		t.Fatalf("UpdatePreferences: %v %+v", err, prefs)
	}
	if _, err := memberApp.ImportInvite(ImportInviteInput{Code: "   "}); err == nil || err.Error() != "请粘贴邀请码。" {
		t.Fatalf("空邀请码错误 = %v", err)
	}
	if _, err := memberApp.ImportInvite(ImportInviteInput{Code: "not-an-invite"}); err == nil || !strings.Contains(err.Error(), "邀请码格式不正确") || strings.Contains(err.Error(), "INVITE_MALFORMED:") {
		t.Fatalf("格式错误应本地化 = %v", err)
	}
	tampered := rotated3d.Invite.Code
	if tampered[24] == 'y' {
		tampered = tampered[:24] + "b" + tampered[25:]
	} else {
		tampered = tampered[:24] + "y" + tampered[25:]
	}
	if _, err := memberApp.ImportInvite(ImportInviteInput{Code: tampered}); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("校验和错误 = %v", err)
	}
	if _, err := memberApp.ImportInvite(ImportInviteInput{Code: rotated3d.Invite.Code}); err != nil {
		t.Fatalf("ImportInvite: %v", err)
	}
	// 导入自己的房主网络邀请码（在成员端自己的数据目录里没有该网络，服务端会以房主身份认证失败/无效邀请码）。
	// 这里补充验证房主 App 自己导入自己的邀请码被明确拒绝：
	if _, err := hostApp.ImportInvite(ImportInviteInput{Code: rotated3d.Invite.Code}); err == nil || !strings.Contains(err.Error(), "房主网络") {
		t.Fatalf("房主端导入自己的邀请码错误 = %v", err)
	}
	boot = mustBootstrap(t, memberApp)
	if len(boot.Networks) != 1 {
		t.Fatalf("成员端网络数量 = %d：%v", len(boot.Networks), networkNames(boot))
	}
	memberNet := boot.Networks[0]
	if memberNet.Role != "member" || memberNet.Status != "running" || !memberNet.Enabled || memberNet.Name == "" || !strings.HasPrefix(memberNet.Name, "网络 ") {
		t.Fatalf("成员网络状态异常：%+v", memberNet)
	}
	if memberNet.ID != net1.ID || memberNet.ServerAddress != relay.addr || memberNet.DeviceName != "小樱的测试机" || memberNet.Invite != nil || memberNet.HostOnline != true {
		t.Fatalf("成员网络字段异常：%+v", memberNet)
	}
	if !protocol.IsMappingIPString(memberNet.LoopbackIP) {
		t.Fatalf("成员回环地址异常：%s", memberNet.LoopbackIP)
	}
	if len(memberNet.Services) != 2 {
		t.Fatalf("成员端服务数量 = %d，want 2：%+v", len(memberNet.Services), memberNet.Services)
	}
	exts := map[int]string{}
	for _, s := range memberNet.Services {
		exts[s.ExternalPort] = s.Name
	}
	if exts[echoPort] != "Echo 测试服" || exts[19132] != "UDP 联机大厅" {
		t.Fatalf("成员端自动配置的服务异常：%v", exts)
	}
	if !anyLogContains(boot.Logs, "已导入邀请码并加入网络") || !anyLogContains(boot.Logs, "回环转发已就绪") {
		t.Fatalf("成员端导入日志缺失：%+v", boot.Logs)
	}

	// 11) 房主端轮询可见在线成员；踢人后成员列表移除且成员端进入异常提示。
	waitFor(t, 5*time.Second, "房主端成员列表显示在线成员", func() bool {
		b := mustBootstrap(t, hostApp)
		n := findNet(b, net1.ID)
		if n == nil || len(n.Members) != 1 {
			return false
		}
		m := n.Members[0]
		return m.Online && m.DeviceName == "小樱的测试机" && len(m.ID) == 32 && m.JoinedAt > 0 && m.LastSeenAt > 0
	})
	// 成员端在线且已监听：通过真实中继验证回环 TCP 端到端转发（127.77.x.y:回显端口 → 房主 127.0.0.1:回显端口）。
	loopAddr := net.JoinHostPort(memberNet.LoopbackIP, strconv.Itoa(echoPort))
	conn, err := net.DialTimeout("tcp", loopAddr, 4*time.Second)
	if err != nil {
		t.Fatalf("连接成员回环地址 %s 失败：%v", loopAddr, err)
	}
	msg := bytes.Repeat([]byte("game-link-live-echo-"), 1100) // ≈24KB 往返，覆盖多分片/流控
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if _, err := conn.Write(msg); err != nil {
		t.Fatalf("回环写入失败：%v", err)
	}
	got := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("回环读取失败：%v", err)
	}
	_ = conn.Close()
	if !bytes.Equal(got, msg) {
		t.Fatalf("真实中继回显内容不一致：got %d bytes", len(got))
	}
	if echoHits.Load() == 0 {
		t.Fatalf("房主本机回显服务未被真实中继访问")
	}

	hostBeforeKick := mustBootstrap(t, hostApp)
	hostNetSnap := findNet(hostBeforeKick, net1.ID)
	memberID := hostNetSnap.Members[0].ID
	if err := hostApp.KickMember(KickMemberInput{NetworkID: net1.ID, MemberID: memberID}); err != nil {
		t.Fatalf("KickMember: %v", err)
	}
	waitFor(t, 4*time.Second, "踢人后房主成员列表移除", func() bool {
		n := findNet(mustBootstrap(t, hostApp), net1.ID)
		return n != nil && len(n.Members) == 0
	})
	hostAfterKick := mustBootstrap(t, hostApp)
	if !anyLogContains(hostAfterKick.Logs, "已将成员「小樱的测试机」移出网络（仅吊销该设备，邀请码仍然有效）") {
		t.Fatalf("踢人日志缺失")
	}
	if findNet(hostAfterKick, net1.ID).Invite.Code != rotated3d.Invite.Code {
		t.Fatalf("踢人不应改变邀请码")
	}
	waitFor(t, 5*time.Second, "被踢成员端进入异常并给出提示", func() bool {
		n := findNet(mustBootstrap(t, memberApp), net1.ID)
		return n != nil && n.Status == "error" && strings.Contains(n.StatusMessage, "被房主移出")
	})
	waitFor(t, 3*time.Second, "被踢事件写入成员端日志", func() bool {
		return anyLogContains(mustBootstrap(t, memberApp).Logs, "你已被房主移出网络")
	})
	if err := hostApp.KickMember(KickMemberInput{NetworkID: net1.ID, MemberID: memberID}); err == nil || strings.Contains(err.Error(), ":") && strings.HasPrefix(err.Error(), "MEMBER_NOT_FOUND") {
		t.Fatalf("重复踢人应返回本地化错误：%v", err)
	}

	// 12) 持久化 + DPAPI 往返 + 自动启动：关闭房主应用后在同一数据目录重开。
	latest := mustBootstrap(t, hostApp)
	latestCode := findNet(latest, net1.ID).Invite.Code
	hostApp.shutdown(context.Background())

	reopened := newTestApp(t, hostDir)
	waitFor(t, 6*time.Second, "重启后自动连接网络在线", func() bool {
		n := findNet(mustBootstrap(t, reopened), net1.ID)
		return n != nil && n.Status == "running" && n.HostOnline
	})
	bootAgain := mustBootstrap(t, reopened)
	againNet := findNet(bootAgain, net1.ID)
	if againNet == nil || againNet.Name != "真实联动房间" || againNet.Invite == nil || againNet.Invite.Code != latestCode {
		t.Fatalf("重启后网络/邀请码（DPAPI 解密）未恢复：%+v invite=%+v", againNet, againNet.Invite)
	}
	if againNet.Invite.TTL != "3d" || againNet.Invite.Version != 3 {
		t.Fatalf("重启后邀请码档位/版次应持久化：%+v", againNet.Invite)
	}
	if len(againNet.Services) != 2 {
		t.Fatalf("重启后服务声明未恢复：%+v", againNet.Services)
	}
	againServer := findServer(bootAgain, relay.addr)
	if againServer == nil || !againServer.FingerprintPinned || againServer.Fingerprint != relay.fp || againServer.Name != "测试中继" {
		t.Fatalf("重启后服务器档案未恢复：%+v", againServer)
	}
	if !anyLogContains(bootAgain.Logs, "客户端已启动") || !anyLogContains(bootAgain.Logs, "已连接中继并在线") {
		t.Fatalf("重启自动连接日志缺失：%+v", bootAgain.Logs)
	}

	// 13) 设置补充：偏好、删除未引用服务器、被引用服务器保护、地址迁移。
	if _, err := reopened.UpdatePreferences(UpdatePreferencesInput{DeviceName: strPtr("   ")}); err == nil || err.Error() != "请输入设备名称。" {
		t.Fatalf("空设备名错误 = %v", err)
	}
	if prefs, err := reopened.UpdatePreferences(UpdatePreferencesInput{AutoConnect: boolPtr(false)}); err != nil || prefs.AutoConnect {
		t.Fatalf("更新自动连接偏好失败：%v %+v", err, prefs)
	}
	if err := reopened.DeleteServer(DeleteServerInput{ID: relay.addr}); err == nil || !strings.Contains(err.Error(), "无法删除") && !strings.Contains(err.Error(), "引用") {
		t.Fatalf("被引用服务器删除应被拒绝并本地化：%v", err)
	}
	if _, err := reopened.SaveServer(SaveServerInput{ID: relay.addr, Address: "other.example.com:443", Name: "测试中继"}); err == nil || !strings.Contains(err.Error(), "无法修改") && !strings.Contains(err.Error(), "引用") {
		t.Fatalf("被引用服务器改址应被拒绝并本地化：%v", err)
	}
	// 编辑被引用服务器：可改备注与建房密钥（地址不变）。
	hostKey2, _ := protocol.GenerateHostKey()
	edited, err := reopened.SaveServer(SaveServerInput{ID: relay.addr, Address: relay.addr, Name: "  生产测试中继  ", HostKey: hostKey2})
	if err != nil {
		t.Fatalf("编辑被引用服务器失败：%v", err)
	}
	if edited.Name != "生产测试中继" || edited.HostKeyHint != "glhost_••••"+hostKey2[len(hostKey2)-4:] || !edited.FingerprintPinned || edited.Fingerprint != relay.fp {
		t.Fatalf("编辑被引用服务器结果异常：%+v", edited)
	}
	if n := findNet(mustBootstrap(t, reopened), net1.ID); n == nil || n.ServerName != "生产测试中继" {
		t.Fatalf("服务器备注未同步到网络 DTO：%+v", n)
	}

	// 未引用服务器：探测得待确认指纹 → 修改地址（pending 作废、备注/密钥随迁）→ 删除。
	extraKey, _ := protocol.GenerateHostKey()
	extra, err := reopened.SaveServer(SaveServerInput{Address: "relay-extra.example.com", Name: "备用节点", HostKey: extraKey})
	if err != nil {
		t.Fatalf("保存额外服务器失败：%v", err)
	}
	if _, err := reopened.ProbeServerFingerprint(ProbeServerFingerprintInput{ServerID: extra.ID}); err == nil {
		t.Fatalf("对不可达的示例服务器探测指纹应失败")
	}
	if _, err := reopened.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: extra.ID, Fingerprint: relay.fp}); err == nil || !strings.Contains(err.Error(), "尚未探测") && !strings.Contains(err.Error(), "探测") {
		t.Fatalf("无 pending 时确认应失败：%v", err)
	}
	moved, err := reopened.SaveServer(SaveServerInput{ID: extra.ID, Address: "relay-moved.example.com", Name: "迁移后的节点", HostKey: ""})
	if err != nil {
		t.Fatalf("修改未引用服务器地址失败：%v", err)
	}
	if moved.ID != "relay-moved.example.com:443" || moved.Address != "relay-moved.example.com:443" || moved.Name != "迁移后的节点" || moved.HostKeyHint != "glhost_••••"+extraKey[len(extraKey)-4:] || moved.FingerprintPinned || moved.Fingerprint != "" {
		t.Fatalf("迁移后服务器状态异常：%+v", moved)
	}
	allServers := mustBootstrap(t, reopened).Servers
	if findServer(mustBootstrap(t, reopened), extra.ID) != nil || len(allServers) != 2 {
		t.Fatalf("旧地址档案应被迁移：%+v", allServers)
	}
	if err := reopened.DeleteServer(DeleteServerInput{ID: moved.ID}); err != nil {
		t.Fatalf("删除未引用服务器失败：%v", err)
	}
	if err := reopened.DeleteServer(DeleteServerInput{ID: moved.ID}); err == nil || !strings.Contains(err.Error(), "服务器不存在") {
		t.Fatalf("重复删除错误 = %v", err)
	}
	if _, err := reopened.ResetDemoData(); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Fatalf("真实模式 ResetDemoData 应返回不支持：%v", err)
	}
	if err := reopened.ClearLogs(); err != nil {
		t.Fatalf("ClearLogs: %v", err)
	}
	if b := mustBootstrap(t, reopened); b.Logs == nil || len(b.Logs) != 0 {
		t.Fatalf("清空日志后应为空非 nil：%#v", b.Logs)
	} else if raw, _ := json.Marshal(b); !strings.Contains(string(raw), `"logs":[]`) {
		t.Fatalf("空日志应序列化为 []")
	}
}

func strPtr(s string) *string { return &s }
func boolPtr(v bool) *bool    { return &v }

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

/* ------------------------------ 测试 2：偏好持久化、autoConnect=false、初始化错误 ------------------------------ */

func TestLiveBackendPreferencesAndStartupModes(t *testing.T) {
	relay := startTestRelay(t)
	dir := filepath.Join(t.TempDir(), "app-data")
	app := newTestApp(t, dir)

	srv, err := app.SaveServer(SaveServerInput{Address: relay.addr, Name: "启动测试", HostKey: relay.hostKey})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	fp, err := app.ProbeServerFingerprint(ProbeServerFingerprintInput{ServerID: srv.ID})
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if fp.Fingerprint != relay.fp {
		t.Fatalf("指纹不一致：%s != %s", fp.Fingerprint, relay.fp)
	}
	if _, err := app.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: srv.ID, Fingerprint: fp.Fingerprint}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	net1, err := app.CreateNetwork(CreateNetworkInput{Name: "自动启动测试", ServerID: srv.ID, InviteTTL: "7d"})
	if err != nil {
		t.Fatalf("CreateNetwork: %v", err)
	}
	if _, err := app.UpdatePreferences(UpdatePreferencesInput{DeviceName: strPtr("启动测试机"), AutoConnect: boolPtr(false)}); err != nil {
		t.Fatalf("UpdatePreferences: %v", err)
	}
	app.shutdown(context.Background())

	// 重开：autoConnect=false → 不自动连接；网络显示已停止/禁用（即使档案 Enabled 为 true）。
	app2 := newTestApp(t, dir)
	boot := mustBootstrap(t, app2)
	bootNet := findNet(boot, net1.ID)
	if bootNet == nil {
		t.Fatalf("重启后网络丢失")
	}
	if bootNet.Status != "stopped" || bootNet.Enabled {
		t.Fatalf("autoConnect=false 时重启不应自动连接：status=%s enabled=%v", bootNet.Status, bootNet.Enabled)
	}
	if boot.Preferences.DeviceName != "启动测试机" || boot.Preferences.AutoConnect {
		t.Fatalf("偏好未持久化：%+v", boot.Preferences)
	}
	// 手动开启仍可工作。
	started, err := app2.SetNetworkEnabled(SetNetworkEnabledInput{NetworkID: net1.ID, Enabled: true})
	if err != nil || started.Status != "running" || !started.Enabled {
		t.Fatalf("手动开启失败：%v %+v", err, started)
	}
	app2.shutdown(context.Background())

	// 重新打开 autoConnect 并重启 → 自动连接。
	app3 := newTestApp(t, dir)
	if _, err := app3.UpdatePreferences(UpdatePreferencesInput{AutoConnect: boolPtr(true)}); err != nil {
		t.Fatalf("enable autoConnect: %v", err)
	}
	app3.shutdown(context.Background())
	app4 := newTestApp(t, dir)
	waitFor(t, 6*time.Second, "autoConnect=true 自动上线", func() bool {
		n := findNet(mustBootstrap(t, app4), net1.ID)
		return n != nil && n.Status == "running" && n.Enabled
	})
}

func TestNewAppUsesEnvDataDirAndReportsInitErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "env-data")
	t.Setenv(dataDirEnvVar, dir)
	app := NewApp()
	app.startup(context.Background())
	boot, err := app.GetBootstrap()
	if err != nil {
		t.Fatalf("NewApp GetBootstrap: %v", err)
	}
	if boot.Mode != "live" || len(boot.Networks) != 0 || boot.Demo != nil {
		t.Fatalf("NewApp bootstrap 异常：mode=%s networks=%v demo=%+v", boot.Mode, networkNames(boot), boot.Demo)
	}
	app.shutdown(context.Background())
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("NewApp 数据目录未初始化：%v", err)
	}

	// 数据目录指向普通文件 → 初始化失败并通过所有绑定方法返回错误（界面显示在启动页）。
	badPath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(badPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badBackend, err := NewLiveBackend(LiveOptions{DataDir: badPath})
	if err == nil || badBackend != nil {
		t.Fatalf("无效数据目录应返回初始化错误：%v", err)
	}
	badApp := &App{initErr: errors.New("数据目录无效")}
	if _, err := badApp.GetBootstrap(); err == nil || !strings.Contains(err.Error(), "客户端初始化失败") {
		t.Fatalf("初始化失败应透传错误：%v", err)
	}
	if _, err := badApp.CreateNetwork(CreateNetworkInput{Name: "x"}); err == nil || !strings.Contains(err.Error(), "客户端初始化失败") {
		t.Fatalf("初始化失败时其它方法也应报错：%v", err)
	}
	badApp.shutdown(context.Background())
}

func TestDesktopPrefsCorruptFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, desktopPrefsFileName), []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := NewLiveBackend(LiveOptions{DataDir: dir, disableEventLoop: false})
	if err != nil {
		t.Fatalf("损坏的偏好文件不应阻止启动：%v", err)
	}
	defer b.Close()
	boot, err := b.GetBootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if boot.Preferences.DeviceName != "我的电脑" || !boot.Preferences.AutoConnect {
		t.Fatalf("损坏偏好应回退默认：%+v", boot.Preferences)
	}
}

func TestHelpersTTLInferenceValidationAndErrorMapping(t *testing.T) {
	const now = int64(1798077600)
	// TTL 档位反推：ExpiresAt==0 为长期；否则按 ExpiresAt-UpdatedAt 就近归档（δ 很小时仍正确）。
	ttlCases := []struct {
		expiresAt, updatedAt int64
		want                 string
	}{
		{0, now, "never"},
		{now + 86400, now, "1d"},
		{now + 86400 - 5, now, "1d"},
		{now + 259200, now, "3d"},
		{now + 259200 - 30, now, "3d"},
		{now + 604800, now, "7d"},
		{now + 604800 - 90, now, "7d"},
		{now + 100, now, "1d"}, // 非法/极短有效期就近归到 1d（仅展示用）
		{now + 86400, now + 999999, "7d"},
	}
	for _, tc := range ttlCases {
		if got := inferTTL(tc.expiresAt, tc.updatedAt); got != tc.want {
			t.Errorf("inferTTL(%d,%d) = %q, want %q", tc.expiresAt, tc.updatedAt, got, tc.want)
		}
	}

	// 地址规范化与错误文案。
	if got, err := normalizeAddressForUI("  Relay.Example.com  "); err != nil || got != "relay.example.com:443" {
		t.Fatalf("normalizeAddressForUI = %q, %v", got, err)
	}
	if got, err := normalizeAddressForUI("203.0.113.9:8443"); err != nil || got != "203.0.113.9:8443" {
		t.Fatalf("normalizeAddressForUI ip = %q, %v", got, err)
	}
	if got, err := normalizeAddressForUI("[2001:DB8::1]:443"); err != nil || got != "[2001:db8::1]:443" {
		t.Fatalf("normalizeAddressForUI ipv6 = %q, %v", got, err)
	}
	addrBad := []struct{ in, want string }{
		{"", "请输入服务器地址。"},
		{"https://relay.example.com", "无需填写 https:// 等前缀"},
		{"relay.example.com:70000", "服务器地址格式不正确"},
		{"relay example.com", "服务器地址格式不正确"},
		{strings.Repeat("a", 300), "服务器地址过长"},
	}
	for _, tc := range addrBad {
		if _, err := normalizeAddressForUI(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("normalizeAddressForUI(%q) err = %v, want contains %q", tc.in, err, tc.want)
		}
	}

	// 建房密钥规范化：大小写/空白/连字符容错（ParseHostKey 语义），拒绝错误长度/字符/全零。
	rawKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := normalizeHostKey("  " + strings.ToUpper(rawKey) + "  "); err != nil || got != rawKey {
		t.Fatalf("normalizeHostKey canonical = %q, %v", got, err)
	}
	keyBad := []struct{ in, want string }{
		{"", "请输入建房密钥。"},
		{"abc", "应以 glhost_ 开头"},
		{"glhost_abc", "应恰好为 52 位"},
		{"glhost_" + strings.Repeat("n", 51) + "0", "包含无效字符"},
		{"glhost_" + strings.Repeat("y", 52), "不能使用全零密钥"},
	}
	for _, tc := range keyBad {
		if _, err := normalizeHostKey(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("normalizeHostKey(%q) err = %v, want contains %q", tc.in, err, tc.want)
		}
	}

	// 名称与端口校验。
	if err := validateDisplayName("正常名称", "网络名称"); err != nil {
		t.Fatalf("validateDisplayName: %v", err)
	}
	if err := validateDisplayName("  ", "网络名称"); err == nil || err.Error() != "请输入网络名称。" {
		t.Fatalf("空名称错误 = %v", err)
	}
	if err := validateDisplayName("a\x01b", "服务名称"); err == nil || !strings.Contains(err.Error(), "控制字符") {
		t.Fatalf("控制字符错误 = %v", err)
	}
	if err := validateDisplayName(strings.Repeat("鸽", 33), "网络名称"); err == nil || !strings.Contains(err.Error(), "过长") {
		t.Fatalf("超长名称错误 = %v", err)
	}
	if err := validatePort(1, "端口"); err != nil || validatePort(65535, "端口") != nil {
		t.Fatalf("合法端口被拒绝")
	}
	if err := validatePort(0, "对外端口"); err == nil || !strings.Contains(err.Error(), "对外端口必须是 1–65535") {
		t.Fatalf("端口 0 错误 = %v", err)
	}

	// TTL 解析与展示。
	for key, want := range map[string]time.Duration{"1d": 24 * time.Hour, "3d": 72 * time.Hour, "7d": 168 * time.Hour, "never": 0} {
		gotDur, gotKey, err := parseTTL(key)
		if err != nil || gotKey != key || gotDur != want {
			t.Errorf("parseTTL(%q) = %v,%q,%v", key, gotDur, gotKey, err)
		}
	}
	if _, _, err := parseTTL("2d"); err == nil || err.Error() != "邀请码有效期无效。" {
		t.Fatalf("parseTTL bogus err = %v", err)
	}
	if ttlLabel("1d") != "1 日" || ttlLabel("3d") != "3 日" || ttlLabel("7d") != "7 日" || ttlLabel("never") != "长期" {
		t.Fatalf("ttlLabel 异常")
	}

	// 指纹展示：前 8 字节冒号分隔 + 省略号。
	fp := "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	if got := formatFingerprint(fp); got != "00:01:02:03:04:05:06:07:…" {
		t.Fatalf("formatFingerprint = %q", got)
	}
	if formatFingerprint("") != "" {
		t.Fatalf("空指纹格式异常")
	}

	// 错误映射：client.Error 只取中文 Message；APIError 取 Message；普通 error 原样。
	if err := localizeError(&client.Error{Code: "INVITE_EXPIRED", Message: "邀请码已过期，请向房主索取新的邀请码", Terminal: true}); err == nil || err.Error() != "邀请码已过期，请向房主索取新的邀请码" {
		t.Fatalf("client.Error 映射异常：%v", err)
	}
	if err := localizeError(&client.Error{Code: "X", Message: "中文原因"}); err == nil || err.Error() != "中文原因" {
		t.Fatalf("localizeError 应仅返回中文 Message：%v", err)
	}
	if err := localizeError(&client.Error{Code: "ONLY_CODE"}); err == nil || err.Error() != "ONLY_CODE" {
		t.Fatalf("无 Message 的 client.Error 应回退 Code：%v", err)
	}
	if err := localizeError(&protocol.APIError{Code: "ROOM_NOT_FOUND", Message: "房间不存在"}); err == nil || err.Error() != "房间不存在" {
		t.Fatalf("APIError 映射异常：%v", err)
	}
	if err := localizeError(errors.New("普通错误")); err == nil || err.Error() != "普通错误" {
		t.Fatalf("普通错误映射异常：%v", err)
	}
	if localizeError(nil) != nil {
		t.Fatalf("nil 错误应返回 nil")
	}
}
