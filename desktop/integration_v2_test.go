package main

// integration_v2_test.go：真实集成测试（t5）。
//
// 使用真实 gamelink-server v2 子进程（cmd/gamelink-server，合成证书/建房密钥，仅监听 127.0.0.1 临时 UDP 端口）
// 与真实 client.Manager v2（通过 LiveBackend → App 绑定层调用，与前端走同一组 App 方法）。
// 所有客户端均注入合成设备指纹、测试设备名与独立 127.77.<n>.0/24 回环段；不读写任何真实硬件标识/服务器/个人路径。
// 不创建任何 WebView2 窗口或系统托盘（仅验证后端/绑定/托盘状态机逻辑）。

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

/* ------------------------------ 真实 server v2 子进程 ------------------------------ */

type itServer struct {
	t          *testing.T
	bin        string
	configPath string
	addr       string
	hostKey    string
	logPath    string
}

var itServerBin struct {
	once sync.Once
	dir  string
	bin  string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	// itServerBin.dir 由 buildServerBinary 确保为绝对路径；这里清理真实构建目录，避免残留。
	if itServerBin.dir != "" {
		_ = os.RemoveAll(itServerBin.dir)
	}
	os.Exit(code)
}

func buildServerBinary(t *testing.T) string {
	t.Helper()
	itServerBin.once.Do(func() {
		// 路径约定：go test 启动的测试进程 cwd 是包目录（desktop/），而 go build 子进程的 cwd 被设为仓库根
		// （cmd.Dir）。因此 -o 产物路径、构建临时目录和 cmd.Dir 一律使用绝对路径，避免同一相对路径在
		// 测试进程与 go build 子进程中被解析到不同位置。GitHub Actions 直接运行 go test（未设置 GOTMPDIR）
		// 时曾因 base="." 把产物写到仓库根、测试却在 desktop/ 下找不到 exe，并残留仓库根目录。
		goBin := filepath.Join(runtime.GOROOT(), "bin", "go.exe")
		if _, err := os.Stat(goBin); err != nil {
			if p, lookErr := exec.LookPath("go"); lookErr == nil {
				goBin = p
			} else {
				itServerBin.err = fmt.Errorf("未找到 Go 工具链（GOROOT=%s）：%v", runtime.GOROOT(), err)
				return
			}
		}
		goBin, err := filepath.Abs(goBin)
		if err != nil {
			itServerBin.err = fmt.Errorf("解析 Go 工具链绝对路径失败：%v", err)
			return
		}
		// 仓库根模块（desktop 的父目录）绝对路径，用作 go build 的 cwd（解析 ./cmd/gamelink-server 与根 go.mod）。
		repoRoot, err := filepath.Abs("..")
		if err != nil {
			itServerBin.err = fmt.Errorf("解析仓库根绝对路径失败：%v", err)
			return
		}
		// 构建目录优先放在工具链临时目录（scripts/go.ps1 设置绝对 GOTMPDIR）；未设置时（GitHub Actions 的普通
		// go test）使用系统临时目录 os.TempDir()，绝不使用相对路径 "."。TestMain 结束时按绝对目录清理。
		base := strings.TrimSpace(os.Getenv("GOTMPDIR"))
		if base == "" {
			base = os.TempDir()
		}
		base, err = filepath.Abs(base)
		if err != nil {
			itServerBin.err = fmt.Errorf("解析临时构建根目录绝对路径失败（GOTMPDIR=%q，base=%s）：%v", os.Getenv("GOTMPDIR"), base, err)
			return
		}
		dir, err := os.MkdirTemp(base, "gamelink-desktop-it-server-*")
		if err != nil {
			itServerBin.err = fmt.Errorf("创建临时构建目录失败（base=%s）：%v", base, err)
			return
		}
		// MkdirTemp 在绝对 base 下已返回绝对路径；这里再规范化一次，确保登记给 TestMain 的清理目标始终是绝对目录。
		dir, err = filepath.Abs(dir)
		if err != nil {
			_ = os.RemoveAll(dir)
			itServerBin.err = fmt.Errorf("解析临时构建目录绝对路径失败：%v", err)
			return
		}
		itServerBin.dir = dir
		bin := filepath.Join(dir, "gamelink-server.exe")
		cmd := exec.Command(goBin, "build", "-o", bin, "./cmd/gamelink-server")
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			_ = os.RemoveAll(dir)
			itServerBin.dir = ""
			itServerBin.err = fmt.Errorf("构建真实 gamelink-server 失败（repoRoot=%s，out=%s）：%v\n%s", repoRoot, bin, err, out)
			return
		}
		// 构建命令成功不等于产物落在预期位置：显式确认绝对路径 bin 真实存在且为普通文件，失败则返回清晰错误并清理。
		info, statErr := os.Stat(bin)
		if statErr != nil {
			_ = os.RemoveAll(dir)
			itServerBin.dir = ""
			itServerBin.err = fmt.Errorf("go build 已返回但未找到真实 gamelink-server 产物（repoRoot=%s，out=%s）：%v", repoRoot, bin, statErr)
			return
		}
		if info.IsDir() {
			_ = os.RemoveAll(dir)
			itServerBin.dir = ""
			itServerBin.err = fmt.Errorf("gamelink-server 产物路径是目录而不是可执行文件：%s", bin)
			return
		}
		itServerBin.bin = bin
	})
	if itServerBin.err != nil {
		t.Fatalf("%v", itServerBin.err)
	}
	return itServerBin.bin
}

var itHostKeyPattern = regexp.MustCompile(`glhost_[a-z0-9]{52}`)

// startITServer 启动真实 gamelink-server v2 子进程：init 生成合成证书/建房密钥 → run → healthcheck 就绪探测。
func startITServer(t *testing.T) *itServer {
	t.Helper()
	bin := buildServerBinary(t)
	dir := t.TempDir()

	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve udp port: %v", err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	_ = pc.Close()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	cfgPath := filepath.Join(dir, "server.json")

	initCmd := exec.Command(bin, "init",
		"--config", cfgPath,
		"--cert", filepath.Join(dir, "certs", "server.crt.pem"),
		"--key", filepath.Join(dir, "certs", "server.key.pem"),
		"--state", filepath.Join(dir, "data", "state.json"),
		"--listen", addr,
		"--server-name", "GameLink Desktop IT",
	)
	initOut, err := initCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gamelink-server init failed: %v\n%s", err, initOut)
	}
	hostKey := itHostKeyPattern.FindString(string(initOut))
	if hostKey == "" {
		t.Fatalf("未从 gamelink-server init 输出解析到建房密钥：\n%s", initOut)
	}

	logPath := filepath.Join(dir, "server.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("create server log: %v", err)
	}
	runCmd := exec.Command(bin, "run", "--config", cfgPath, "--log-level", "info")
	runCmd.Stdout = logFile
	runCmd.Stderr = logFile
	if err := runCmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatalf("gamelink-server run failed to start: %v", err)
	}
	srv := &itServer{t: t, bin: bin, configPath: cfgPath, addr: addr, hostKey: hostKey, logPath: logPath}
	t.Cleanup(func() {
		if runCmd.Process != nil {
			_ = runCmd.Process.Kill()
			_, _ = runCmd.Process.Wait()
		}
		_ = logFile.Close()
		if t.Failed() {
			if data, rerr := os.ReadFile(logPath); rerr == nil {
				tail := string(data)
				if len(tail) > 4000 {
					tail = tail[len(tail)-4000:]
				}
				t.Logf("gamelink-server log tail:\n%s", tail)
			}
		}
	})

	// 等待服务就绪：healthcheck 仅用配置中的证书指纹固定连接并 HELLO+PING。
	deadline := time.Now().Add(25 * time.Second)
	var lastOut string
	for {
		checkCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		hc := exec.CommandContext(checkCtx, bin, "healthcheck", "--config", cfgPath, "--addr", addr, "--timeout", "1s")
		out, herr := hc.CombinedOutput()
		cancel()
		if herr == nil {
			break
		}
		lastOut = string(out)
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(logPath)
			t.Fatalf("gamelink-server 未就绪：healthcheck=%v out=%s\nserver log:\n%s", herr, lastOut, data)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return srv
}

/* ------------------------------ 真实 client v2 测试夹具 ------------------------------ */

var itLoopbackSeq atomic.Int32

// itBackendAt 使用真实 client.Manager 创建 LiveBackend（合成设备指纹/设备名 + 独立回环段）。
func itBackendAt(t *testing.T, dataDir, deviceName string, fpParts ...string) *LiveBackend {
	t.Helper()
	base := 1 + int(itLoopbackSeq.Add(1)-1)%230
	fp := func() (protocol.DeviceFingerprintHash, error) {
		return protocol.HashDeviceFingerprint(fpParts...), nil
	}
	b, err := NewLiveBackend(LiveOptions{
		DataDir:               dataDir,
		FingerprintFunc:       fp,
		DeviceNameFunc:        func() string { return deviceName },
		LoopbackBase:          base,
		ConnectTimeout:        6 * time.Second,
		RequestTimeout:        6 * time.Second,
		ReconnectMinDelay:     40 * time.Millisecond,
		ReconnectMaxDelay:     250 * time.Millisecond,
		UDPIdleGrace:          time.Second,
		ListenerRetryInterval: 100 * time.Millisecond,
		EventBuffer:           512,
	})
	if err != nil {
		t.Fatalf("NewLiveBackend(%s): %v", deviceName, err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func newITBackend(t *testing.T, deviceName string, fpParts ...string) *LiveBackend {
	t.Helper()
	return itBackendAt(t, filepath.Join(t.TempDir(), "client"), deviceName, fpParts...)
}

func findBootNetwork(b Bootstrap, name string) *Network {
	for i := range b.Networks {
		if b.Networks[i].Name == name {
			n := b.Networks[i]
			return &n
		}
	}
	return nil
}

func findBootNetworkByID(b Bootstrap, id string) *Network {
	for i := range b.Networks {
		if b.Networks[i].ID == id {
			n := b.Networks[i]
			return &n
		}
	}
	return nil
}

func bootMember(n Network, memberID string) *Member {
	for i := range n.Members {
		if n.Members[i].MemberID == memberID {
			m := n.Members[i]
			return &m
		}
	}
	return nil
}

func bootTunnelByName(n Network, name string) *Tunnel {
	for i := range n.Tunnels {
		if n.Tunnels[i].Name == name {
			tu := n.Tunnels[i]
			return &tu
		}
	}
	return nil
}

func bootTunnelByID(n Network, serviceID string) *Tunnel {
	for i := range n.Tunnels {
		if n.Tunnels[i].ServiceID == serviceID {
			tu := n.Tunnels[i]
			return &tu
		}
	}
	return nil
}

func summarizeBootForDebug(b Bootstrap) string {
	parts := make([]string, 0, len(b.Networks))
	for _, n := range b.Networks {
		parts = append(parts, fmt.Sprintf("%s{id=%s role=%d status=%s err=%s hostOnline=%v members=%d tunnels=%d own=%v}",
			n.Name, n.ID[:minInt(8, len(n.ID))], n.Role, n.Status, n.ErrorCode, n.Host.Online, len(n.Members), len(n.Tunnels), n.OwnInvite != nil))
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// waitBootCond 通过 App.GetBootstrap 轮询等待条件（真实事件 + 轮询双保险）。
func waitBootCond(t *testing.T, app *App, what string, cond func(Bootstrap) bool) Bootstrap {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last Bootstrap
	for {
		if boot, err := app.GetBootstrap(); err == nil {
			last = boot
			if cond(boot) {
				return boot
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时：%s；最后快照=%s", what, summarizeBootForDebug(last))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// waitNetCond 等待指定网络满足条件（按网络 ID 匹配）。
func waitNetCond(t *testing.T, app *App, networkID, what string, cond func(Network) bool) Network {
	t.Helper()
	var got Network
	waitBootCond(t, app, what, func(b Bootstrap) bool {
		n := findBootNetworkByID(b, networkID)
		if n == nil || !cond(*n) {
			return false
		}
		got = *n
		return true
	})
	return got
}

func anyLogContains(boot Bootstrap, sub string) bool {
	for _, l := range boot.Logs {
		if strings.Contains(l.Message, sub) {
			return true
		}
	}
	return false
}

func requireLocalizedError(t *testing.T, what string, err error, mustContain ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s：期望返回错误，但成功", what)
	}
	msg := err.Error()
	if strings.TrimSpace(msg) == "" {
		t.Fatalf("%s：错误消息为空", what)
	}
	for _, rawCode := range []string{"FORBIDDEN:", "TUNNEL_LOCKED:", "TUNNEL_RETAINED:", "QUOTA_EXCEEDED:", "PORT_CONFLICT:", "INVITE_TTL_INVALID:", "INVITE_NOT_ACTIVE:", "DEVICE_BANNED:", "KICKED:", "CLOSED:"} {
		if strings.Contains(msg, rawCode) {
			t.Fatalf("%s：错误消息泄漏内部错误码前缀 %q：%s", what, rawCode, msg)
		}
	}
	for _, sub := range mustContain {
		if !strings.Contains(msg, sub) {
			t.Fatalf("%s：错误消息 %q 未包含 %q", what, msg, sub)
		}
	}
}

// setupHostOnServer 通过 App 绑定完成：保存服务器 → 探测证书指纹 → 核对固定。返回 ServerProfile。
func setupHostOnServer(t *testing.T, host *App, srv *itServer, remark string) ServerProfile {
	t.Helper()
	saved, err := host.SaveServer(SaveServerInput{Address: srv.addr, Name: remark, HostKey: srv.hostKey})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	probe, err := host.ProbeServerFingerprint(ProbeServerFingerprintInput{ServerID: saved.ID})
	if err != nil {
		t.Fatalf("ProbeServerFingerprint: %v", err)
	}
	if len(probe.Fingerprint) != 64 {
		t.Fatalf("探测指纹长度=%d，期望 64 hex", len(probe.Fingerprint))
	}
	confirmed, err := host.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: saved.ID, Fingerprint: probe.Fingerprint})
	if err != nil {
		t.Fatalf("ConfirmServerFingerprint: %v", err)
	}
	if !confirmed.FingerprintPinned || confirmed.Fingerprint != probe.Fingerprint {
		t.Fatalf("ConfirmServerFingerprint 结果异常：%+v", confirmed)
	}
	return confirmed
}

/* ------------------------------ 集成场景 1：全角色 / 邀请 / 隧道 / 锁 / 托盘 / 踢出 / 删网 ------------------------------ */

func TestDesktopIntegrationV2FullFlow(t *testing.T) {
	srv := startITServer(t)
	hostB := newITBackend(t, "HOST-PC", "desktop-it/host-machine", "desktop-it/host-board")
	host := NewAppWithBackend(hostB)

	/* ---- 1. 服务器配置 / TOFU 证书指纹 / 加密保存建房密钥 ---- */
	saved, err := host.SaveServer(SaveServerInput{Address: srv.addr, Name: "集成测试中继", HostKey: srv.hostKey})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if saved.ID != srv.addr || saved.Address != srv.addr || saved.Name != "集成测试中继" {
		t.Fatalf("保存服务器结果异常：%+v", saved)
	}
	if !saved.HasHostKey || saved.HostKeyHint == "" || strings.Contains(saved.HostKeyHint, srv.hostKey) || !strings.Contains(saved.HostKeyHint, "•") {
		t.Fatalf("建房密钥掩码异常（不得回显明文）：%+v", saved)
	}
	if saved.FingerprintPinned || saved.Fingerprint != "" || saved.Pending {
		t.Fatalf("新服务器不应已固定/待确认指纹：%+v", saved)
	}
	// 重复新增同地址 → 明确中文错误（不静默覆盖）。
	_, dupErr := host.SaveServer(SaveServerInput{Address: srv.addr, Name: "重复", HostKey: srv.hostKey})
	requireLocalizedError(t, "重复新增服务器", dupErr, "已存在")
	// 非法建房密钥 → 客户端核心中文错误。
	_, badKeyErr := host.SaveServer(SaveServerInput{Address: "relay.example.com:443", Name: "坏密钥", HostKey: "glhost_short"})
	requireLocalizedError(t, "非法建房密钥", badKeyErr)

	// 未固定证书指纹前创建网络：被客户端核心拒绝（不发送建房密钥）。
	_, unpinnedErr := host.CreateNetwork(CreateNetworkInput{Name: "未固定网络", ServerID: saved.ID, InviteTTLSeconds: 86400})
	requireLocalizedError(t, "未固定指纹创建网络", unpinnedErr, "指纹")

	probe, err := host.ProbeServerFingerprint(ProbeServerFingerprintInput{ServerID: saved.ID})
	if err != nil {
		t.Fatalf("ProbeServerFingerprint: %v", err)
	}
	if probe.ServerID != srv.addr || len(probe.Fingerprint) != 64 {
		t.Fatalf("探测结果异常：%+v", probe)
	}
	// 探测后呈现待确认指纹，尚未固定。
	bootProbed := waitBootCond(t, host, "服务器探测后待确认", func(b Bootstrap) bool {
		return len(b.Servers) == 1 && b.Servers[0].Pending && !b.Servers[0].FingerprintPinned && b.Servers[0].Fingerprint == probe.Fingerprint
	})
	if bootProbed.Servers[0].HostKeyHint == "" || strings.Contains(bootProbed.Servers[0].HostKeyHint, srv.hostKey) {
		t.Fatalf("服务器快照不得含明文建房密钥：%+v", bootProbed.Servers[0])
	}
	// 确认指纹与探测不一致 → 拒绝。
	_, mismatchErr := host.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: saved.ID, Fingerprint: strings.Repeat("0", 64)})
	requireLocalizedError(t, "确认不一致指纹", mismatchErr)
	// 非法指纹格式 → 拒绝。
	_, formatErr := host.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: saved.ID, Fingerprint: "not-hex"})
	requireLocalizedError(t, "非法指纹格式", formatErr, "指纹")
	confirmed, err := host.ConfirmServerFingerprint(ConfirmServerFingerprintInput{ServerID: saved.ID, Fingerprint: probe.Fingerprint})
	if err != nil {
		t.Fatalf("ConfirmServerFingerprint: %v", err)
	}
	if !confirmed.FingerprintPinned || confirmed.Pending || confirmed.Fingerprint != probe.Fingerprint {
		t.Fatalf("确认后服务器状态异常：%+v", confirmed)
	}
	// 编辑服务器（只改备注名，不提供新密钥 → 保留原建房密钥）。
	renamed, err := host.SaveServer(SaveServerInput{ID: confirmed.ID, Address: confirmed.Address, Name: "集成测试中继（改名）"})
	if err != nil || renamed.Name != "集成测试中继（改名）" || !renamed.HasHostKey || !renamed.FingerprintPinned {
		t.Fatalf("编辑服务器失败：%+v, %v", renamed, err)
	}
	t.Log("[it] 服务器 Save/Probe/Confirm/Edit 映射通过")

	/* ---- 2. 全局昵称（trim / 宽度校验 / 非法拒绝） ---- */
	if _, err := host.UpdateProfile(UpdateProfileInput{Nickname: strings.Repeat("汉", 9)}); err == nil {
		t.Fatal("超宽昵称应被拒绝")
	} else {
		requireLocalizedError(t, "超宽昵称", err)
	}
	prefs, err := host.UpdateProfile(UpdateProfileInput{Nickname: "  房主小明  "})
	if err != nil || prefs.Nickname != "房主小明" {
		t.Fatalf("UpdateProfile(valid) = %+v, %v", prefs, err)
	}
	if boot := waitBootCond(t, host, "房东昵称生效", func(b Bootstrap) bool { return b.Preferences.Nickname == "房主小明" }); boot.Preferences.DeviceName != "HOST-PC" {
		t.Fatalf("只读设备名应由客户端核心自动提供，got %q", boot.Preferences.DeviceName)
	}

	/* ---- 3. 创建持久化房主网络 + 首枚邀请码（1/3/7 日/长期） ---- */
	_, badTTLErr := host.CreateNetwork(CreateNetworkInput{Name: "坏时长网络", ServerID: saved.ID, InviteTTLSeconds: 600})
	requireLocalizedError(t, "房主非法邀请时长", badTTLErr, "有效期")
	netHost, err := host.CreateNetwork(CreateNetworkInput{Name: "集成联机室", ServerID: saved.ID, InviteTTLSeconds: 86400})
	if err != nil {
		t.Fatalf("CreateNetwork: %v", err)
	}
	netID := netHost.ID
	if netHost.Role != roleHost || netHost.Status != "online" || !netHost.Host.Online || len(netHost.Tunnels) != 0 {
		t.Fatalf("房主网络初始状态异常：%+v", netHost)
	}
	if netHost.Host.Nickname != "房主小明" || netHost.Host.DeviceName != "HOST-PC" {
		t.Fatalf("房主资料异常：%+v", netHost.Host)
	}
	if netHost.OwnInvite == nil || !strings.HasPrefix(netHost.OwnInvite.Code, "GLI2-") || netHost.OwnInvite.TTLSeconds != 86400 {
		t.Fatalf("首枚邀请码异常：%+v", netHost.OwnInvite)
	}
	if !strings.HasPrefix(netHost.LoopbackIP, "127.77.") {
		t.Fatalf("回环地址异常：%q", netHost.LoopbackIP)
	}
	firstCode := netHost.OwnInvite.Code
	firstInviteID := netHost.OwnInvite.InviteID
	bootAfterCreate := waitBootCond(t, host, "房主网络在线", func(b Bootstrap) bool {
		n := findBootNetworkByID(b, netID)
		return n != nil && n.Host.Online && n.OwnInvite != nil
	})
	if !anyLogContains(bootAfterCreate, "已创建并持久保存") && !anyLogContains(bootAfterCreate, "正在连接中继服务器") {
		t.Fatalf("创建网络日志缺失：%+v", bootAfterCreate.Logs)
	}

	// 更换邀请码：3 日 → 旧记录 replaced、新明文生效；再换长期并撤销。
	replaced, err := host.CreateInvite(CreateInviteInput{NetworkID: netID, TTLSeconds: 259200})
	if err != nil {
		t.Fatalf("CreateInvite(3d): %v", err)
	}
	if replaced.OwnInvite == nil || replaced.OwnInvite.Code == firstCode || replaced.OwnInvite.TTLSeconds != 259200 {
		t.Fatalf("更换邀请码结果异常：%+v", replaced.OwnInvite)
	}
	if oldRec := findInvite(replaced.Invites, firstInviteID); oldRec == nil || oldRec.Status != "replaced" || oldRec.InvalidReason != "replaced" {
		t.Fatalf("旧邀请码记录应为 replaced：%+v", oldRec)
	}
	if countActiveInvites(replaced, "host", "") != 1 {
		t.Fatalf("房主应只有一张 active 邀请码：%+v", replaced.Invites)
	}
	longLived, err := host.CreateInvite(CreateInviteInput{NetworkID: netID, TTLSeconds: 0})
	if err != nil || longLived.OwnInvite == nil || longLived.OwnInvite.TTLSeconds != 0 || longLived.OwnInvite.ExpiresAt != 0 {
		t.Fatalf("长期邀请码异常：%+v, %v", longLived.OwnInvite, err)
	}
	longID := longLived.OwnInvite.InviteID
	revoked, err := host.RevokeInvite(RevokeInviteInput{NetworkID: netID, InviteID: longID})
	if err != nil {
		t.Fatalf("RevokeInvite: %v", err)
	}
	if revoked.OwnInvite != nil {
		t.Fatalf("撤销自己的邀请码后不应再返回明文：%+v", revoked.OwnInvite)
	}
	if rec := findInvite(revoked.Invites, longID); rec == nil || rec.Status != "revoked" {
		t.Fatalf("撤销记录状态异常：%+v", rec)
	}
	_, revokeAgainErr := host.RevokeInvite(RevokeInviteInput{NetworkID: netID, InviteID: longID})
	requireLocalizedError(t, "重复撤销邀请码", revokeAgainErr)
	// 重新生成一张 7 日邀请码给访客加入。
	fresh, err := host.CreateInvite(CreateInviteInput{NetworkID: netID, TTLSeconds: 604800})
	if err != nil || fresh.OwnInvite == nil || fresh.OwnInvite.TTLSeconds != 604800 {
		t.Fatalf("生成 7 日邀请码失败：%+v, %v", fresh.OwnInvite, err)
	}
	inviteForGuest := fresh.OwnInvite.Code
	t.Log("[it] 建房 / 邀请替换 / 撤销 / 重新生成 通过")

	/* ---- 4. 成员导入邀请码加入（一律访客）+ 旧版/畸形邀请码拒绝 ---- */
	guestB := newITBackend(t, "GUEST-PC", "desktop-it/guest-machine", "desktop-it/guest-board")
	guest := NewAppWithBackend(guestB)
	_, oldInviteErr := guest.ImportInvite(ImportInviteInput{Code: "GLI1-abcdefghijklmnop"})
	requireLocalizedError(t, "旧版 GLI1 邀请码", oldInviteErr)
	_, malformedErr := guest.ImportInvite(ImportInviteInput{Code: "not-a-code"})
	requireLocalizedError(t, "畸形邀请码", malformedErr)
	netGuest, err := guest.ImportInvite(ImportInviteInput{Code: inviteForGuest})
	if err != nil {
		t.Fatalf("guest ImportInvite: %v", err)
	}
	guestID := netGuest.MyMemberID
	guestNetID := netGuest.ID
	if netGuest.Role != roleGuest || guestID == "" || netGuest.Host.Nickname != "房主小明" || netGuest.Host.DeviceName != "HOST-PC" {
		t.Fatalf("访客入网结果异常：%+v", netGuest)
	}
	if netGuest.OwnInvite != nil {
		t.Fatalf("新加入的访客不应有邀请码明文：%+v", netGuest.OwnInvite)
	}
	if me := bootMember(netGuest, guestID); me == nil || me.Role != roleGuest || me.DeviceName != "GUEST-PC" || !me.Online {
		t.Fatalf("访客成员记录异常：%+v", me)
	}
	if netGuest.LoopbackIP == netHost.LoopbackIP {
		t.Fatalf("不同客户端实例应使用独立回环段：%s == %s", netGuest.LoopbackIP, netHost.LoopbackIP)
	}
	// 房主视角：新人加入一律为访客并实时出现在成员列表。
	hostSeesGuest := waitNetCond(t, host, netID, "房主看到访客加入", func(n Network) bool {
		m := bootMember(n, guestID)
		return m != nil && m.Role == roleGuest && m.Online && m.DeviceName == "GUEST-PC" && m.JoinedAt > 0
	})
	if len(hostSeesGuest.Members) != 1 {
		t.Fatalf("房主成员数异常：%+v", hostSeesGuest.Members)
	}

	// 昵称双向同步：访客设置昵称 → 房主快照成员资料更新；房主改名 → 访客快照 Host 更新。
	if _, err := guest.UpdateProfile(UpdateProfileInput{Nickname: "访客昵称"}); err != nil {
		t.Fatalf("guest UpdateProfile: %v", err)
	}
	waitNetCond(t, host, netID, "访客昵称同步到房主快照", func(n Network) bool {
		m := bootMember(n, guestID)
		return m != nil && m.Nickname == "访客昵称" && m.DeviceName == "GUEST-PC"
	})
	if _, err := host.UpdateProfile(UpdateProfileInput{Nickname: "房主新昵称"}); err != nil {
		t.Fatalf("host UpdateProfile: %v", err)
	}
	waitNetCond(t, guest, guestNetID, "房主昵称同步到访客快照", func(n Network) bool {
		return n.Host.Nickname == "房主新昵称" && n.Host.DeviceName == "HOST-PC"
	})
	// 访客无权限：创建邀请码 / 创建隧道 / 管理角色 / 踢人 / 锁定 全部被拒（中文错误）。
	_, gInvErr := guest.CreateInvite(CreateInviteInput{NetworkID: guestNetID, TTLSeconds: 600})
	requireLocalizedError(t, "访客创建邀请码", gInvErr)
	_, gTunErr := guest.CreateTunnel(CreateTunnelInput{NetworkID: guestNetID, Name: "访客越权隧道", Protocol: "tcp", LocalPort: 25565, ExternalPort: 28000})
	requireLocalizedError(t, "访客创建隧道", gTunErr)
	_, gRoleErr := guest.SetMemberRole(SetMemberRoleInput{NetworkID: guestNetID, MemberID: guestID, Role: roleAdmin})
	requireLocalizedError(t, "访客改角色", gRoleErr)
	_, gKickErr := guest.KickMember(KickMemberInput{NetworkID: guestNetID, MemberID: guestID})
	requireLocalizedError(t, "访客踢人", gKickErr)

	/* ---- 5. 角色变更：访客 → 玩家（固定 600 秒邀请码、可建隧道）→ 管理员（旧邀请失效） ---- */
	promotedPlayer, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: guestID, Role: rolePlayer})
	if err != nil {
		t.Fatalf("host SetMemberRole(player): %v", err)
	}
	if m := bootMember(promotedPlayer, guestID); m == nil || m.Role != rolePlayer {
		t.Fatalf("成员未变为玩家：%+v", m)
	}
	waitNetCond(t, guest, guestNetID, "访客自己看到角色变为玩家", func(n Network) bool { return n.Role == rolePlayer })
	_, pBadTTLErr := guest.CreateInvite(CreateInviteInput{NetworkID: guestNetID, TTLSeconds: 300})
	requireLocalizedError(t, "玩家非法邀请时长", pBadTTLErr, "600")
	pInv, err := guest.CreateInvite(CreateInviteInput{NetworkID: guestNetID, TTLSeconds: 600})
	if err != nil {
		t.Fatalf("玩家 CreateInvite(600): %v", err)
	}
	if pInv.OwnInvite == nil || pInv.OwnInvite.TTLSeconds != 600 || !strings.HasPrefix(pInv.OwnInvite.Code, "GLI2-") {
		t.Fatalf("玩家邀请码应为固定 600 秒 GLI2 明文：%+v", pInv.OwnInvite)
	}
	promotedAdmin, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: guestID, Role: roleAdmin})
	if err != nil {
		t.Fatalf("host SetMemberRole(admin): %v", err)
	}
	if m := bootMember(promotedAdmin, guestID); m == nil || m.Role != roleAdmin {
		t.Fatalf("成员未变为管理员：%+v", m)
	}
	// 角色实际变更 → 目标自己的 active 邀请记录 invalid/role_changed；管理员客户端本地明文清除。
	playerInvRec := findInviteByInviter(promotedAdmin.Invites, guestID, rolePlayer)
	if playerInvRec == nil || playerInvRec.Status != "invalid" || playerInvRec.InvalidReason != "role_changed" {
		t.Fatalf("角色变更后原玩家邀请应失效(role_changed)：%+v", playerInvRec)
	}
	adminView := waitNetCond(t, guest, guestNetID, "访客看到角色变为管理员", func(n Network) bool { return n.Role == roleAdmin })
	if adminView.OwnInvite != nil {
		t.Fatalf("角色变更后管理员本地邀请明文应已清除：%+v", adminView.OwnInvite)
	}
	// 管理员可创建 1/3/7 日/长期邀请码。
	adminInv, err := guest.CreateInvite(CreateInviteInput{NetworkID: guestNetID, TTLSeconds: 86400})
	if err != nil || adminInv.OwnInvite == nil || adminInv.OwnInvite.TTLSeconds != 86400 {
		t.Fatalf("管理员创建 1 日邀请码失败：%+v, %v", adminInv.OwnInvite, err)
	}
	t.Log("[it] 入网（访客）/ 昵称双向同步 / 访客越权拒绝 / 角色 访客→玩家→管理员 通过")

	/* ---- 6. 第二个成员（玩家）与隧道 / 配额 / 管理员锁 / 房主锁升级 / 删除恢复 ---- */
	playerB := newITBackend(t, "PLAYER-PC", "desktop-it/player-machine", "desktop-it/player-board")
	player := NewAppWithBackend(playerB)
	hostInviteForPlayer, err := host.CreateInvite(CreateInviteInput{NetworkID: netID, TTLSeconds: 86400})
	if err != nil || hostInviteForPlayer.OwnInvite == nil {
		t.Fatalf("host CreateInvite for player: %v", err)
	}
	netPlayer, err := player.ImportInvite(ImportInviteInput{Code: hostInviteForPlayer.OwnInvite.Code})
	if err != nil {
		t.Fatalf("player ImportInvite: %v", err)
	}
	playerID := netPlayer.MyMemberID
	playerNetID := netPlayer.ID
	if netPlayer.Role != roleGuest {
		t.Fatalf("新成员初始角色应为访客：%d", netPlayer.Role)
	}
	if _, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: playerID, Role: rolePlayer}); err != nil {
		t.Fatalf("promote player: %v", err)
	}
	waitNetCond(t, player, playerNetID, "玩家看到角色为玩家", func(n Network) bool { return n.Role == rolePlayer })

	// 玩家创建 2 条隧道（TCP + UDP）；第 3 条被 2 条配额拒绝。
	pTun1, err := player.CreateTunnel(CreateTunnelInput{NetworkID: playerNetID, Name: "玩家一号服", Protocol: "tcp", LocalPort: 25565, ExternalPort: 25565})
	if err != nil {
		t.Fatalf("player CreateTunnel #1: %v", err)
	}
	t1 := bootTunnelByName(pTun1, "玩家一号服")
	if t1 == nil || !t1.Enabled || !t1.Online || t1.OwnerType != "member" || t1.OwnerID != playerID {
		t.Fatalf("玩家隧道 #1 状态异常：%+v", t1)
	}
	pTun2, err := player.CreateTunnel(CreateTunnelInput{NetworkID: playerNetID, Name: "玩家二号服", Protocol: "udp", LocalPort: 27015, ExternalPort: 27015})
	if err != nil {
		t.Fatalf("player CreateTunnel #2: %v", err)
	}
	t2 := bootTunnelByName(pTun2, "玩家二号服")
	if t2 == nil || t2.Protocol != "udp" || !t2.Online {
		t.Fatalf("玩家隧道 #2 状态异常：%+v", t2)
	}
	_, quotaErr := player.CreateTunnel(CreateTunnelInput{NetworkID: playerNetID, Name: "玩家三号服", Protocol: "tcp", LocalPort: 25566, ExternalPort: 25566})
	requireLocalizedError(t, "玩家第三条隧道配额", quotaErr, "2")
	// 外部端口冲突：UDP 27015 已被玩家二号服占用 → 房主再建 UDP 27015 应提示冲突。
	_, conflictErr := host.CreateTunnel(CreateTunnelInput{NetworkID: netID, Name: "冲突隧道", Protocol: "udp", LocalPort: 27016, ExternalPort: 27015})
	requireLocalizedError(t, "外部端口冲突", conflictErr, "27015")
	// 房主自己的隧道（TCP 25565 与玩家的 TCP 25565 冲突 → 换 26565）。
	hostTun, err := host.CreateTunnel(CreateTunnelInput{NetworkID: netID, Name: "房主主服", Protocol: "tcp", LocalPort: 25565, ExternalPort: 26565})
	if err != nil {
		t.Fatalf("host CreateTunnel: %v", err)
	}
	ht := bootTunnelByName(hostTun, "房主主服")
	if ht == nil || ht.OwnerType != "host" || !ht.Online || !ht.Enabled {
		t.Fatalf("房主隧道状态异常：%+v", ht)
	}
	htid := ht.ServiceID

	// 管理员（guest）对玩家隧道：锁定 admin 级；不能编辑/启停；玩家不能编辑管理员/房主隧道。
	waitNetCond(t, guest, guestNetID, "管理员看到玩家隧道", func(n Network) bool { return bootTunnelByID(n, t1.ServiceID) != nil })
	lockedByAdmin, err := guest.LockTunnel(LockTunnelInput{NetworkID: guestNetID, ServiceID: t1.ServiceID})
	if err != nil {
		t.Fatalf("admin LockTunnel(player): %v", err)
	}
	lt := bootTunnelByID(lockedByAdmin, t1.ServiceID)
	if lt == nil || lt.Lock == nil || lt.Lock.Level != "admin" || lt.Lock.ActorID != guestID || lt.Lock.ActorRole != roleAdmin {
		t.Fatalf("管理员锁结果异常：%+v", lt)
	}
	if lt.Online || !lt.Enabled {
		t.Fatalf("锁不应改变 enabled，且应立即使隧道离线：online=%v enabled=%v", lt.Online, lt.Enabled)
	}
	// 玩家视角：立即看到管理员锁；启用被拒（中文错误，不泄漏 TUNNEL_LOCKED 前缀）；仍可停用 / 改参数 / 删除。
	waitNetCond(t, player, playerNetID, "玩家看到管理员锁", func(n Network) bool {
		tu := bootTunnelByID(n, t1.ServiceID)
		return tu != nil && tu.Lock != nil && tu.Lock.Level == "admin" && !tu.Online
	})
	_, enableLockedErr := player.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: playerNetID, ServiceID: t1.ServiceID, Enabled: true})
	requireLocalizedError(t, "启用被管理员锁定的隧道", enableLockedErr)
	// 锁定/配额禁用不阻止所有者改参数（隧道保持离线、锁保留）。
	if updated, err := player.UpdateTunnel(UpdateTunnelInput{NetworkID: playerNetID, ServiceID: t1.ServiceID, Name: "玩家一号服·改", Protocol: "tcp", LocalPort: 25565, ExternalPort: 25565}); err != nil {
		t.Fatalf("player UpdateTunnel(locked own): %v", err)
	} else if tu := bootTunnelByID(updated, t1.ServiceID); tu == nil || tu.Name != "玩家一号服·改" || tu.Lock == nil || tu.Online {
		t.Fatalf("锁定状态下改参数结果异常：%+v", tu)
	}
	if dis, err := player.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: playerNetID, ServiceID: t1.ServiceID, Enabled: false}); err != nil {
		t.Fatalf("player disable locked own tunnel should be allowed: %v", err)
	} else if tu := bootTunnelByID(dis, t1.ServiceID); tu == nil || tu.Enabled || tu.Lock == nil || tu.Online {
		t.Fatalf("停用被锁隧道结果异常：%+v", tu)
	}
	// 玩家越权：改/删/启停他人隧道、锁他人、改角色、踢人 全部被拒。
	_, pEditHostErr := player.UpdateTunnel(UpdateTunnelInput{NetworkID: playerNetID, ServiceID: htid, Name: "篡改", Protocol: "tcp", LocalPort: 1, ExternalPort: 26565})
	requireLocalizedError(t, "玩家改房主隧道参数", pEditHostErr)
	_, pDeleteHostErr := player.DeleteTunnel(DeleteTunnelInput{NetworkID: playerNetID, ServiceID: htid})
	requireLocalizedError(t, "玩家删除房主隧道", pDeleteHostErr)
	_, pToggleHostErr := player.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: playerNetID, ServiceID: htid, Enabled: false})
	requireLocalizedError(t, "玩家启停房主隧道", pToggleHostErr)
	_, pLockErr := player.LockTunnel(LockTunnelInput{NetworkID: playerNetID, ServiceID: t2.ServiceID})
	requireLocalizedError(t, "玩家锁定隧道", pLockErr)
	_, pRoleErr := player.SetMemberRole(SetMemberRoleInput{NetworkID: playerNetID, MemberID: guestID, Role: roleGuest})
	requireLocalizedError(t, "玩家改角色", pRoleErr)
	_, pKickErr := player.KickMember(KickMemberInput{NetworkID: playerNetID, MemberID: guestID})
	requireLocalizedError(t, "玩家踢人", pKickErr)

	// 房主升级玩家 t1 的 admin 锁 → host 锁；管理员不能解锁 host 锁；房主可解锁。
	upgraded, err := host.LockTunnel(LockTunnelInput{NetworkID: netID, ServiceID: t1.ServiceID})
	if err != nil {
		t.Fatalf("host upgrade lock: %v", err)
	}
	if tu := bootTunnelByID(upgraded, t1.ServiceID); tu == nil || tu.Lock == nil || tu.Lock.Level != "host" || tu.Lock.ActorRole != roleHost {
		t.Fatalf("admin→host 升级结果异常：%+v", tu)
	}
	waitNetCond(t, guest, guestNetID, "管理员看到 host 级锁", func(n Network) bool {
		tu := bootTunnelByID(n, t1.ServiceID)
		return tu != nil && tu.Lock != nil && tu.Lock.Level == "host"
	})
	_, adminUnlockHostErr := guest.UnlockTunnel(UnlockTunnelInput{NetworkID: guestNetID, ServiceID: t1.ServiceID})
	requireLocalizedError(t, "管理员解锁 host 级锁", adminUnlockHostErr)
	unlocked, err := host.UnlockTunnel(UnlockTunnelInput{NetworkID: netID, ServiceID: t1.ServiceID})
	if err != nil {
		t.Fatalf("host UnlockTunnel: %v", err)
	}
	if tu := bootTunnelByID(unlocked, t1.ServiceID); tu == nil || tu.Lock != nil {
		t.Fatalf("解锁后锁应清除：%+v", tu)
	}
	// 所有者此前已停用 t1：解锁不会自动启用；所有者重新启用后恢复在线。
	waitNetCond(t, player, playerNetID, "解锁后玩家隧道仍停用", func(n Network) bool {
		tu := bootTunnelByID(n, t1.ServiceID)
		return tu != nil && tu.Lock == nil && !tu.Enabled && !tu.Online
	})
	reenabled, err := player.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: playerNetID, ServiceID: t1.ServiceID, Enabled: true})
	if err != nil {
		t.Fatalf("player re-enable t1: %v", err)
	}
	if tu := bootTunnelByID(reenabled, t1.ServiceID); tu == nil || !tu.Enabled || !tu.Online || tu.Name != "玩家一号服·改" {
		t.Fatalf("重新启用 t1 结果异常：%+v", tu)
	}
	// 房主直接锁定玩家 t2（host 级）；玩家仍可删除自己已被锁定的 t2 → 配额释放后可创建第三条。
	if lockedT2, err := host.LockTunnel(LockTunnelInput{NetworkID: netID, ServiceID: t2.ServiceID}); err != nil {
		t.Fatalf("host LockTunnel(t2): %v", err)
	} else if tu := bootTunnelByID(lockedT2, t2.ServiceID); tu == nil || tu.Lock == nil || tu.Lock.Level != "host" || tu.Online {
		t.Fatalf("房主锁 t2 异常：%+v", tu)
	}
	waitNetCond(t, player, playerNetID, "玩家看到 t2 被房主锁定", func(n Network) bool {
		tu := bootTunnelByID(n, t2.ServiceID)
		return tu != nil && tu.Lock != nil && tu.Lock.Level == "host"
	})
	afterDelT2, err := player.DeleteTunnel(DeleteTunnelInput{NetworkID: playerNetID, ServiceID: t2.ServiceID})
	if err != nil {
		t.Fatalf("player DeleteTunnel(locked own t2): %v", err)
	}
	if bootTunnelByID(afterDelT2, t2.ServiceID) != nil {
		t.Fatal("删除 t2 后不应再出现在快照中")
	}
	pTun3, err := player.CreateTunnel(CreateTunnelInput{NetworkID: playerNetID, Name: "玩家三号服", Protocol: "tcp", LocalPort: 25566, ExternalPort: 25566})
	if err != nil {
		t.Fatalf("delete frees quota; player CreateTunnel #3: %v", err)
	}
	t3 := bootTunnelByName(pTun3, "玩家三号服")
	if t3 == nil || !t3.Enabled || !t3.Online {
		t.Fatalf("玩家隧道 #3 状态异常：%+v", t3)
	}
	// 管理员（guest）锁定 t3（admin 级），稍后验证托盘批量开启时跳过被锁隧道。
	waitNetCond(t, guest, guestNetID, "管理员看到 t3", func(n Network) bool { return bootTunnelByID(n, t3.ServiceID) != nil })
	if lockedT3, err := guest.LockTunnel(LockTunnelInput{NetworkID: guestNetID, ServiceID: t3.ServiceID}); err != nil {
		t.Fatalf("admin LockTunnel(t3): %v", err)
	} else if tu := bootTunnelByID(lockedT3, t3.ServiceID); tu == nil || tu.Lock == nil || tu.Lock.Level != "admin" || tu.Online {
		t.Fatalf("管理员锁 t3 异常：%+v", tu)
	}

	// 房主自己的隧道：改参数、停用/启用、他人不可编辑/启停/锁定/删除。
	if hup, err := host.UpdateTunnel(UpdateTunnelInput{NetworkID: netID, ServiceID: htid, Name: "房主主服·改", Protocol: "tcp", LocalPort: 25565, ExternalPort: 26565}); err != nil {
		t.Fatalf("host UpdateTunnel: %v", err)
	} else if tu := bootTunnelByID(hup, htid); tu == nil || tu.Name != "房主主服·改" || !tu.Online {
		t.Fatalf("房主改参数结果异常：%+v", tu)
	}
	if hdis, err := host.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: netID, ServiceID: htid, Enabled: false}); err != nil {
		t.Fatalf("host disable own: %v", err)
	} else if tu := bootTunnelByID(hdis, htid); tu == nil || tu.Enabled || tu.Online {
		t.Fatalf("房主停用结果异常：%+v", tu)
	}
	if hen, err := host.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: netID, ServiceID: htid, Enabled: true}); err != nil {
		t.Fatalf("host enable own: %v", err)
	} else if tu := bootTunnelByID(hen, htid); tu == nil || !tu.Enabled || !tu.Online {
		t.Fatalf("房主启用结果异常：%+v", tu)
	}
	// 管理员（guest）自己的隧道：仅所有者能改参数/启停；房主可锁定管理员隧道。
	adminTun, err := guest.CreateTunnel(CreateTunnelInput{NetworkID: guestNetID, Name: "管理员专用服", Protocol: "tcp", LocalPort: 25567, ExternalPort: 28001})
	if err != nil {
		t.Fatalf("admin CreateTunnel: %v", err)
	}
	at := bootTunnelByName(adminTun, "管理员专用服")
	if at == nil || at.OwnerType != "member" || at.OwnerID != guestID || !at.Online {
		t.Fatalf("管理员隧道状态异常：%+v", at)
	}
	aid := at.ServiceID
	waitNetCond(t, host, netID, "房主看到管理员隧道", func(n Network) bool { return bootTunnelByID(n, aid) != nil })
	_, hEditAdminErr := host.UpdateTunnel(UpdateTunnelInput{NetworkID: netID, ServiceID: aid, Name: "被房主篡改", Protocol: "tcp", LocalPort: 25567, ExternalPort: 28001})
	requireLocalizedError(t, "房主改管理员隧道参数", hEditAdminErr)
	_, hToggleAdminErr := host.SetTunnelEnabled(SetTunnelEnabledInput{NetworkID: netID, ServiceID: aid, Enabled: false})
	requireLocalizedError(t, "房主启停管理员隧道", hToggleAdminErr)
	if adminLockedByHost, err := host.LockTunnel(LockTunnelInput{NetworkID: netID, ServiceID: aid}); err != nil {
		t.Fatalf("host LockTunnel(admin's tunnel): %v", err)
	} else if tu := bootTunnelByID(adminLockedByHost, aid); tu == nil || tu.Lock == nil || tu.Lock.Level != "host" || tu.Online {
		t.Fatalf("房主锁管理员隧道异常：%+v", tu)
	}
	waitNetCond(t, guest, guestNetID, "管理员看到自己的隧道被房主锁定", func(n Network) bool {
		tu := bootTunnelByID(n, aid)
		return tu != nil && tu.Lock != nil && tu.Lock.Level == "host" && !tu.Online
	})
	t.Log("[it] 隧道 CRUD / 配额 / 端口冲突 / 管理员锁 / 房主锁升级 / 越权拒绝 / 删除恢复 通过")

	/* ---- 7. 托盘批量开关：真实 client.ToggleAllTunnels + TunnelSwitchState → 托盘菜单状态 ---- */
	// 7a) 房主：自有隧道「房主主服·改」已启用 → 菜单“关闭所有隧道”；停用后 → “开启所有隧道”；再启用。
	hostTray, ok := hostB.TrayMenuState()
	if !ok || !hostTray.ToggleEnabled || !hostTray.WillDisable || hostTray.ToggleLabel != "关闭所有隧道" {
		t.Fatalf("房主托盘状态（切换前）异常：%+v ok=%v", hostTray, ok)
	}
	if st := host.tray.State(); st.ToggleLabel != "关闭所有隧道" || !st.ToggleEnabled {
		t.Fatalf("App 托盘控制器未同步房主 TunnelSwitchState：%+v", st)
	}
	resHostOff, err := host.ToggleAllTunnels()
	if err != nil {
		t.Fatalf("host ToggleAllTunnels(disable): %v", err)
	}
	if resHostOff.Action != "disabled" || resHostOff.Changed != 1 || resHostOff.Failed != 0 {
		t.Fatalf("房主托盘关闭结果异常：%+v", resHostOff)
	}
	if n := waitNetCond(t, host, netID, "房主托盘关闭后隧道离线", func(n Network) bool {
		tu := bootTunnelByID(n, htid)
		return tu != nil && !tu.Enabled && !tu.Online
	}); n.ID != netID {
		t.Fatal("unexpected network")
	}
	if st := host.tray.State(); !st.ToggleEnabled || st.WillDisable || st.ToggleLabel != "开启所有隧道" || st.ID != "tray-enable-all" {
		t.Fatalf("房主托盘状态（全部停用后）异常：%+v", st)
	}
	resHostOn, err := host.ToggleAllTunnels()
	if err != nil || resHostOn.Action != "enabled" || resHostOn.Changed != 1 || resHostOn.Failed != 0 {
		t.Fatalf("房主托盘开启结果异常：%+v, %v", resHostOn, err)
	}
	waitNetCond(t, host, netID, "房主托盘开启后隧道上线", func(n Network) bool {
		tu := bootTunnelByID(n, htid)
		return tu != nil && tu.Enabled && tu.Online
	})
	if st := host.tray.State(); !st.ToggleEnabled || !st.WillDisable || st.ToggleLabel != "关闭所有隧道" {
		t.Fatalf("房主托盘状态（重新启用后）异常：%+v", st)
	}

	// 7b) 管理员：唯一自有隧道「管理员专用服」被房主锁定但仍 enabled=true → 首次切换只停用（解除 enabled）；
	//     之后没有有资格启用的自有隧道 → 菜单置灰（CanToggle=false），再次切换为 none 不绕过锁。
	adminTray, ok := guestB.TrayMenuState()
	if !ok || !adminTray.ToggleEnabled || !adminTray.WillDisable || adminTray.ToggleLabel != "关闭所有隧道" {
		t.Fatalf("管理员托盘状态（锁定的自有隧道仍启用）异常：%+v ok=%v", adminTray, ok)
	}
	resAdminOff, err := guest.ToggleAllTunnels()
	if err != nil || resAdminOff.Action != "disabled" || resAdminOff.Changed != 1 || resAdminOff.Failed != 0 {
		t.Fatalf("管理员托盘关闭结果异常：%+v, %v", resAdminOff, err)
	}
	waitNetCond(t, guest, guestNetID, "管理员托盘关闭后锁定隧道仍停用", func(n Network) bool {
		tu := bootTunnelByID(n, aid)
		return tu != nil && !tu.Enabled && tu.Lock != nil && tu.Lock.Level == "host" && !tu.Online
	})
	adminRaw := guestB.mgr.TunnelSwitchState()
	if adminRaw.CanToggle || adminRaw.Label != "" {
		t.Fatalf("管理员无可启用隧道时客户端 TunnelSwitchState 应不可切换：%+v", adminRaw)
	}
	adminTrayAfter, ok := guestB.TrayMenuState()
	if !ok || adminTrayAfter.ToggleEnabled || adminTrayAfter.ID != "none" {
		t.Fatalf("管理员无可启用隧道时托盘菜单应置灰：%+v ok=%v", adminTrayAfter, ok)
	}
	if st := guest.tray.State(); st.ToggleEnabled || st.ID != "none" {
		t.Fatalf("管理员托盘菜单应置灰：%+v", st)
	}
	resAdminNone, err := guest.ToggleAllTunnels()
	if err != nil || resAdminNone.Changed != 0 || resAdminNone.Failed != 0 {
		t.Fatalf("管理员托盘再次切换应无可操作项：%+v, %v", resAdminNone, err)
	}
	if n := waitNetCond(t, guest, guestNetID, "管理员锁定隧道保持停用", func(n Network) bool {
		tu := bootTunnelByID(n, aid)
		return tu != nil && !tu.Enabled && tu.Lock != nil && tu.Lock.Level == "host"
	}); bootTunnelByID(n, aid).Online {
		t.Fatal("被锁定的管理员隧道不应被托盘绕过重新上线")
	}

	// 7c) 玩家：t1 启用且无锁；t3 启用但被管理员锁定 → 关闭全部（2 条，锁定的也可停用）；
	//     再开启：仅 t1 恢复（changed=1），t3 被跳过（skipped=1）且保持离线——绝不绕过管理员锁。
	playerTray, ok := playerB.TrayMenuState()
	if !ok || !playerTray.ToggleEnabled || !playerTray.WillDisable || playerTray.ToggleLabel != "关闭所有隧道" || playerTray.EnabledCount != 2 {
		t.Fatalf("玩家托盘状态（切换前）异常：%+v ok=%v", playerTray, ok)
	}
	resPlayerOff, err := player.ToggleAllTunnels()
	if err != nil || resPlayerOff.Action != "disabled" || resPlayerOff.Changed != 2 || resPlayerOff.Skipped != 0 || resPlayerOff.Failed != 0 {
		t.Fatalf("玩家托盘关闭结果异常：%+v, %v", resPlayerOff, err)
	}
	waitNetCond(t, player, playerNetID, "玩家托盘关闭后两条隧道均停用", func(n Network) bool {
		tu1, tu3 := bootTunnelByID(n, t1.ServiceID), bootTunnelByID(n, t3.ServiceID)
		return tu1 != nil && tu3 != nil && !tu1.Enabled && !tu1.Online && !tu3.Enabled && !tu3.Online && tu3.Lock != nil
	})
	playerRawMid := playerB.mgr.TunnelSwitchState()
	if !playerRawMid.CanToggle || playerRawMid.WillDisable || playerRawMid.Label != "开启所有隧道" || playerRawMid.EligibleCount != 1 {
		t.Fatalf("玩家托盘中段客户端状态异常（仅 t1 有资格启用）：%+v", playerRawMid)
	}
	playerTrayMid, ok := playerB.TrayMenuState()
	if !ok || !playerTrayMid.ToggleEnabled || playerTrayMid.WillDisable || playerTrayMid.ToggleLabel != "开启所有隧道" {
		t.Fatalf("玩家托盘中段菜单状态异常：%+v ok=%v", playerTrayMid, ok)
	}
	resPlayerOn, err := player.ToggleAllTunnels()
	if err != nil {
		t.Fatalf("player ToggleAllTunnels(enable): %v", err)
	}
	if resPlayerOn.Action != "enabled" || resPlayerOn.Changed != 1 || resPlayerOn.Skipped != 1 || resPlayerOn.Failed != 0 {
		t.Fatalf("玩家托盘开启结果异常（应启用 1 跳过 1）：%+v", resPlayerOn)
	}
	if !strings.Contains(resPlayerOn.Message, "跳过 1 条") {
		t.Fatalf("玩家托盘结果摘要未说明跳过：%q", resPlayerOn.Message)
	}
	finalPlayer := waitNetCond(t, player, playerNetID, "玩家托盘开启后 t1 上线、t3 保持离线", func(n Network) bool {
		tu1, tu3 := bootTunnelByID(n, t1.ServiceID), bootTunnelByID(n, t3.ServiceID)
		return tu1 != nil && tu1.Enabled && tu1.Online && tu3 != nil && !tu3.Enabled && !tu3.Online && tu3.Lock != nil && tu3.Lock.Level == "admin"
	})
	if finalPlayer.ID != playerNetID {
		t.Fatal("unexpected network id")
	}
	if st := player.tray.State(); !st.ToggleEnabled || !st.WillDisable || st.ToggleLabel != "关闭所有隧道" {
		t.Fatalf("玩家托盘最终状态异常：%+v", st)
	}
	if boot := waitBootCond(t, player, "托盘切换日志", func(b Bootstrap) bool {
		return anyLogContains(b, "托盘批量开关：已关闭所有隧道") && anyLogContains(b, "托盘批量开关：已开启所有隧道")
	}); boot.Mode != "live" {
		t.Fatal("unexpected mode")
	}
	t.Log("[it] 托盘批量开关（房主 / 锁定管理员 / 玩家跳过被锁）与 TunnelSwitchState 同步 通过")

	/* ---- 8. 踢出成员：删除其隧道、作废邀请、拉黑指纹；被踢者进入终态 KICKED ---- */
	kickedView, err := host.KickMember(KickMemberInput{NetworkID: netID, MemberID: playerID})
	if err != nil {
		t.Fatalf("host KickMember(player): %v", err)
	}
	if bootMember(kickedView, playerID) != nil {
		t.Fatal("被踢成员不应仍在成员列表")
	}
	if bootTunnelByID(kickedView, t1.ServiceID) != nil || bootTunnelByID(kickedView, t3.ServiceID) != nil {
		t.Fatalf("被踢成员的全部隧道应被删除：%+v", kickedView.Tunnels)
	}
	playerTerminal := waitBootCond(t, player, "被踢客户端进入终态 KICKED 并记录提示日志", func(b Bootstrap) bool {
		n := findBootNetworkByID(b, playerNetID)
		return n != nil && n.Status == "error" && n.ErrorCode == "KICKED" &&
			anyLogContains(b, "移出网络") && anyLogContains(b, "拉黑")
	})
	pt := findBootNetworkByID(playerTerminal, playerNetID)
	if pt.OwnInvite != nil {
		t.Fatalf("被踢后本地邀请明文应作废：%+v", pt.OwnInvite)
	}
	// 被踢后：显式重新开启只会得到终态错误；用新房主邀请码重新加入 → DEVICE_BANNED（中文错误）。
	if st, retryErr := player.SetNetworkEnabled(SetNetworkEnabledInput{NetworkID: playerNetID, Enabled: true}); retryErr == nil && st.Status != "error" {
		t.Fatalf("被踢网络不应能通过开启恢复：%+v", st)
	}
	hostInviteAfterKick, err := host.CreateInvite(CreateInviteInput{NetworkID: netID, TTLSeconds: 86400})
	if err != nil || hostInviteAfterKick.OwnInvite == nil {
		t.Fatalf("host CreateInvite after kick: %v", err)
	}
	_, bannedErr := player.ImportInvite(ImportInviteInput{Code: hostInviteAfterKick.OwnInvite.Code})
	requireLocalizedError(t, "被踢设备重新加入（DEVICE_BANNED）", bannedErr)
	t.Log("[it] 踢出成员：删隧道 / 终态 KICKED / 日志提示 / 指纹拉黑拒绝重新加入 通过")

	/* ---- 9. 房主永久删除网络：房主本地移除；在线管理员收到 NETWORK_DELETED 终态 ---- */
	if err := host.DeleteNetwork(DeleteNetworkInput{NetworkID: netID}); err != nil {
		t.Fatalf("host DeleteNetwork: %v", err)
	}
	hostAfterDelete := waitBootCond(t, host, "房主删除网络后本地移除", func(b Bootstrap) bool { return findBootNetworkByID(b, netID) == nil })
	if !anyLogContains(hostAfterDelete, "已永久删除网络") {
		t.Fatalf("房主删除网络日志缺失：%+v", hostAfterDelete.Logs)
	}
	guestTerminal := waitBootCond(t, guest, "管理员所在网络被删除后进入终态 NETWORK_DELETED 并记录日志", func(b Bootstrap) bool {
		n := findBootNetworkByID(b, guestNetID)
		return n != nil && n.Status == "error" && n.ErrorCode == "NETWORK_DELETED" && anyLogContains(b, "房主已永久删除网络")
	})
	gt := findBootNetworkByID(guestTerminal, guestNetID)
	if gt.OwnInvite != nil {
		t.Fatalf("网络删除终态后本地邀请明文应作废：%+v", gt.OwnInvite)
	}
	if st, retryErr := guest.SetNetworkEnabled(SetNetworkEnabledInput{NetworkID: guestNetID, Enabled: true}); retryErr == nil && st.Status != "error" {
		t.Fatalf("被删除网络不应能通过开启恢复：%+v", st)
	}
	t.Log("[it] 房主显式删除网络 / 成员侧 NETWORK_DELETED 终态与日志 通过")
}

func findInvite(invites []InviteRecord, inviteID string) *InviteRecord {
	for i := range invites {
		if invites[i].InviteID == inviteID {
			rec := invites[i]
			return &rec
		}
	}
	return nil
}

func countActiveInvites(n Network, inviterType, inviterID string) int {
	count := 0
	for _, rec := range n.Invites {
		if rec.Status != "active" || rec.InviterType != inviterType {
			continue
		}
		// 房主记录的 inviter_id 为全零值；成员记录按成员 ID 匹配。
		if inviterType == "host" || rec.InviterID == inviterID {
			count++
		}
	}
	return count
}

func findInviteByInviter(invites []InviteRecord, inviterID string, role int) *InviteRecord {
	for i := range invites {
		if invites[i].InviterType == "member" && invites[i].InviterID == inviterID && invites[i].InviterRole == role {
			rec := invites[i]
			return &rec
		}
	}
	return nil
}

/* ------------------------------ 集成场景 2：真实退出释放连接 / 持久化与重启恢复 ---- */

func TestDesktopIntegrationV2CloseReleaseAndRestart(t *testing.T) {
	srv := startITServer(t)
	hostDir := filepath.Join(t.TempDir(), "host-client")
	hostB := itBackendAt(t, hostDir, "HOST-PC", "desktop-it/restart-host")
	host := NewAppWithBackend(hostB)
	_ = setupHostOnServer(t, host, srv, "重启测试中继")
	netHost, err := host.CreateNetwork(CreateNetworkInput{Name: "持久化联机室", ServerID: srv.addr, InviteTTLSeconds: 86400})
	if err != nil {
		t.Fatalf("CreateNetwork: %v", err)
	}
	netID := netHost.ID
	if netHost.OwnInvite == nil {
		t.Fatal("首枚邀请码缺失")
	}
	inviteCode := netHost.OwnInvite.Code

	// 访客加入 → 房主提升为玩家 → 玩家创建自己的隧道（成员自有隧道）。
	guestB := newITBackend(t, "MEMBER-PC", "desktop-it/restart-member")
	guest := NewAppWithBackend(guestB)
	netGuest, err := guest.ImportInvite(ImportInviteInput{Code: inviteCode})
	if err != nil {
		t.Fatalf("member ImportInvite: %v", err)
	}
	memberID := netGuest.MyMemberID
	memberNetID := netGuest.ID
	if _, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: memberID, Role: rolePlayer}); err != nil {
		t.Fatalf("host SetMemberRole(player): %v", err)
	}
	waitNetCond(t, guest, memberNetID, "成员角色变为玩家", func(n Network) bool { return n.Role == rolePlayer })
	// 非法协议应先被客户端核心拒绝（中文错误），不创建隧道。
	_, badProtoErr := guest.CreateTunnel(CreateTunnelInput{NetworkID: memberNetID, Name: "成员自有隧道", Protocol: "tcpp", LocalPort: 25565, ExternalPort: 25565})
	requireLocalizedError(t, "非法隧道协议", badProtoErr)
	memberTun, err := guest.CreateTunnel(CreateTunnelInput{NetworkID: memberNetID, Name: "成员自有隧道", Protocol: "tcp", LocalPort: 25565, ExternalPort: 25565})
	if err != nil {
		t.Fatalf("member CreateTunnel: %v", err)
	}
	mt := bootTunnelByName(memberTun, "成员自有隧道")
	if mt == nil || !mt.Online || mt.OwnerID != memberID {
		t.Fatalf("成员隧道初始状态异常：%+v", mt)
	}
	waitNetCond(t, host, netID, "房主看到成员隧道在线", func(n Network) bool {
		tu := bootTunnelByName(n, "成员自有隧道")
		return tu != nil && tu.Online && n.Host.Online
	})

	/* ---- 真实退出房主客户端（App.shutdown → Backend.Close → Manager.Close） ---- */
	host.shutdown(context.Background())
	if !hostB.isClosed() {
		t.Fatal("App.shutdown 未真正关闭 LiveBackend")
	}
	// 房主离线但网络持久保留：成员仍在线、成员自有隧道继续在线。
	memberView := waitNetCond(t, guest, memberNetID, "房主离线：成员在线且成员隧道仍在线", func(n Network) bool {
		tu := bootTunnelByName(n, "成员自有隧道")
		return n.Status == "online" && !n.Host.Online && tu != nil && tu.Online && n.Enabled
	})
	if mv := bootMember(memberView, memberID); mv == nil || !mv.Online {
		t.Fatalf("房主离线时成员仍应在线：%+v", bootMember(memberView, memberID))
	}
	// 成员日志/状态：房主离线提示。
	waitBootCond(t, guest, "房主离线日志", func(b Bootstrap) bool {
		return anyLogContains(b, "房主已离线") || anyLogContains(b, "连接中断") || anyLogContains(b, "已连接")
	})

	// 退出后再次调用 Close 必须幂等安全（模拟 OnBeforeClose/OnShutdown 各调一次）。
	_ = hostB.Close()

	/* ---- 重启房主客户端（同一数据目录）：配置/网络/房主密钥恢复；AutoConnect → StartEnabled → 自动恢复在线 ---- */
	hostB2 := itBackendAt(t, hostDir, "HOST-PC", "desktop-it/restart-host")
	host2 := NewAppWithBackend(hostB2)
	bootBeforeStart := waitBootCond(t, host2, "重启后恢复房主网络档案", func(b Bootstrap) bool { return findBootNetworkByID(b, netID) != nil })
	nBefore := findBootNetworkByID(bootBeforeStart, netID)
	if nBefore.Role != roleHost || !nBefore.Enabled || nBefore.Status == "online" {
		t.Fatalf("重启后未启动前应为已启用但未连接（offline/connecting）：%+v", nBefore)
	}
	if len(bootBeforeStart.Servers) != 1 || !bootBeforeStart.Servers[0].FingerprintPinned || !bootBeforeStart.Servers[0].HasHostKey {
		t.Fatalf("重启后服务器配置/固定指纹/建房密钥未恢复：%+v", bootBeforeStart.Servers)
	}
	if !host2.autoConnectEnabled() {
		t.Fatal("重启后 autoConnect 默认应为 true")
	}
	// 与 App.startup 的 autoStarter 调用一致：AutoConnect=true → client.Manager.StartEnabled()。
	hostB2.StartAutoConnect()
	recovered := waitNetCond(t, host2, netID, "重启后房主网络自动恢复在线且成员仍在线", func(n Network) bool {
		m := bootMember(n, memberID)
		return n.Status == "online" && n.Host.Online && n.Role == roleHost && m != nil && m.Role == rolePlayer && m.Online
	})
	if tu := bootTunnelByName(recovered, "成员自有隧道"); tu == nil || !tu.Online {
		t.Fatalf("重启恢复后成员隧道应自动可用：%+v", tu)
	}
	// 成员侧看到房主重新上线。
	waitNetCond(t, guest, memberNetID, "成员看到房主重新上线", func(n Network) bool { return n.Host.Online && n.Status == "online" })
	// 房主重启后自己的邀请明文与邀请记录按服务端恢复（GLI2 文本可继续分享）。
	if rec := waitNetCond(t, host2, netID, "重启后房主持久化邀请恢复", func(n Network) bool { return n.OwnInvite != nil }); rec.OwnInvite == nil || !strings.HasPrefix(rec.OwnInvite.Code, "GLI2-") {
		t.Fatalf("房主重启后邀请明文未恢复：%+v", rec.OwnInvite)
	}
	t.Log("[it] 真实退出释放（房主离线成员在线/成员隧道可用）/ 幂等 Close / 重启恢复与自动上线 通过")
}

// isClosed 供测试断言（加锁读取 closed 标记）。
func (b *LiveBackend) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}
