package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/extmanifest"
	"github.com/game-link/game-link/pkg/protocol"
)

const (
	testManifestNetID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testManifestRoom  = "1111111111111111"
)

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

func extTestDir(t *testing.T, mgr *extManager) []string {
	t.Helper()
	entries, err := os.ReadDir(mgr.vlanRoot())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read vlan root: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func assertNoLeftoverTemp(t *testing.T, mgr *extManager) {
	t.Helper()
	for _, name := range extTestDir(t, mgr) {
		if strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".backup-") {
			t.Fatalf("临时目录未清理：%s", name)
		}
	}
}

func TestExtensionRefreshManifestVerifiesOfficialSignature(t *testing.T) {
	privA, pubA := testKeyPair("gamelink-test-official-key-A")
	privB, _ := testKeyPair("gamelink-test-official-key-B")
	zipBytes := testVLANZip(t, "helper-v1.0.0", nil, nil)
	entry := testEntryForZip(zipBytes)
	goodManifest := testSignedManifest(t, privA, entry)

	valid := true
	var requests []string
	var mu sync.Mutex
	handler := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		requests = append(requests, r.URL.String())
		mu.Unlock()
		switch r.URL.String() {
		case extmanifest.OfficialManifestURL:
			if !valid {
				return &http.Response{StatusCode: 302, Status: "302 Found", Header: http.Header{"Location": []string{"https://evil.example.invalid/manifest.json"}}, Body: http.NoBody, ContentLength: -1, Request: r}, nil
			}
			return serveBytes(200, goodManifest, "application/json")(r)
		case entry.DownloadURL:
			return serveBytes(200, zipBytes, "application/zip")(r)
		default:
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: http.Header{}, Body: http.NoBody, ContentLength: 0, Request: r}, nil
		}
	})
	rt := newFakeHelperRuntime()
	mgr := newExtManager(ExtManagerOptions{
		DataDir: t.TempDir(), ClientVersion: "0.2.7", HTTPClient: testHTTPClient(handler),
		Verify: testVerifyWith(pubA), manifestURL: extmanifest.OfficialManifestURL,
	}, rt)
	ctx := context.Background()

	// 1) 合法已签清单
	if err := mgr.RefreshExtensions(ctx); err != nil {
		t.Fatalf("RefreshExtensions(valid): %v", err)
	}
	c := mgr.Center()
	if c.ManifestStatus != "ok" || c.Extension == nil || c.Extension.ID != "virtual-lan" || c.Extension.Version != "1.0.0" {
		t.Fatalf("center after valid manifest = %+v", c)
	}
	if c.Extension.Name != "虚拟局域网" || c.Extension.Size != entry.Size || c.Extension.SHA256 != entry.SHA256 || c.Extension.MinClientVersion != "0.2.5" {
		t.Fatalf("extension info mismatch: %+v", c.Extension)
	}
	if c.InstalledVersion != "" || c.UpdateAvailable || c.Enabled || c.ManifestError != "" {
		t.Fatalf("fresh center unexpected: %+v", c)
	}
	if runtime.GOOS == "windows" && !c.PlatformSupported {
		t.Fatalf("platform should be supported on windows with fake runtime")
	}
	if len(requests) == 0 || requests[0] != extmanifest.OfficialManifestURL {
		t.Fatalf("manifest request URL not fixed official: %v", requests)
	}

	// 2) 篡改 payload（签名不再匹配）→ 拒绝并清除可安装状态
	tampered := strings.Replace(string(goodManifest), `\"generated_at\":1800000000`, `\"generated_at\":1800000001`, 1)
	if tampered == string(goodManifest) {
		// 规范 payload 中的引号未转义：直接替换原始 payload 内文本
		tampered = strings.Replace(string(goodManifest), `generated_at\":1800000000`, `generated_at\":1800000001`, 1)
	}
	if tampered == string(goodManifest) {
		t.Fatalf("failed to tamper manifest payload")
	}
	goodManifest = []byte(tampered)
	if err := mgr.RefreshExtensions(ctx); err == nil || !strings.Contains(err.Error(), "官方扩展清单校验失败") {
		t.Fatalf("tampered manifest should fail verification, got %v", err)
	}
	c = mgr.Center()
	if c.ManifestStatus != "error" || c.Extension != nil || c.ManifestError == "" || !strings.Contains(c.LastError, "校验失败") {
		t.Fatalf("after tampered manifest center should clear installable state: %+v", c)
	}

	// 3) 错误密钥签名 → 拒绝
	goodManifest = testSignedManifest(t, privB, entry)
	if err := mgr.RefreshExtensions(ctx); err == nil || !strings.Contains(err.Error(), "invalid manifest signature") {
		t.Fatalf("wrong-key manifest should fail, got %v", err)
	}
	if mgr.Center().Extension != nil {
		t.Fatalf("wrong-key manifest must not expose extension")
	}

	// 4) 恢复到合法清单后，HTTP 重定向到非官方主机 → 拒绝
	goodManifest = testSignedManifest(t, privA, entry)
	if err := mgr.RefreshExtensions(ctx); err != nil {
		t.Fatalf("restore valid manifest: %v", err)
	}
	valid = false
	if err := mgr.RefreshExtensions(ctx); err == nil || !strings.Contains(err.Error(), "非官方来源") {
		t.Fatalf("redirect to non-official host should be rejected, got %v", err)
	}
	if mgr.Center().Extension != nil {
		t.Fatalf("rejected redirect must clear installable state")
	}
	valid = true

	// 5) HTTP 错误 → 只提示错误
	hErr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return serveBytes(503, []byte("unavailable"), "text/plain")(r)
	})
	mgr2 := newExtManager(ExtManagerOptions{DataDir: t.TempDir(), ClientVersion: "0.2.7", HTTPClient: testHTTPClient(hErr), Verify: testVerifyWith(pubA), manifestURL: extmanifest.OfficialManifestURL}, rt)
	if err := mgr2.RefreshExtensions(ctx); err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("HTTP 503 should be reported, got %v", err)
	}
	if c2 := mgr2.Center(); c2.Extension != nil || c2.ManifestStatus != "error" || c2.LastError == "" {
		t.Fatalf("HTTP error center unexpected: %+v", c2)
	}
	if mgr2.Center().Logs[len(mgr2.Center().Logs)-1].Level != "error" {
		t.Fatalf("expected error log for failed manifest fetch")
	}
}

func TestExtensionInstallRejectsBadPackages(t *testing.T) {
	privA, pubA := testKeyPair("gamelink-test-official-key-A")
	privB, _ := testKeyPair("gamelink-test-official-key-B")
	goodZip := testVLANZip(t, "helper-v1.0.0", nil, nil)
	goodEntry := testEntryForZip(goodZip)
	goodManifest := testSignedManifest(t, privA, goodEntry)

	type tc struct {
		name        string
		manifest    []byte
		download    []byte
		downloadErr bool
		wantErr     string
	}
	tamperedZip := append([]byte(nil), goodZip...)
	tamperedZip[len(tamperedZip)/2] ^= 0xff
	extraZip := testVLANZip(t, "helper-v1.0.0", map[string]string{"../evil.txt": "bad"}, nil)
	extraEntry := testEntryForZip(extraZip)
	missingZip := testVLANZip(t, "helper-v1.0.0", nil, []string{"LICENSE"})
	missingEntry := testEntryForZip(missingZip)
	cases := []tc{
		{name: "hash-mismatch", manifest: goodManifest, download: tamperedZip, wantErr: "校验失败"},
		{name: "size-mismatch", manifest: goodManifest, download: append(append([]byte(nil), goodZip...), 0x00), wantErr: "校验失败"},
		{name: "wrong-key", manifest: testSignedManifest(t, privB, goodEntry), download: goodZip, wantErr: "校验失败"},
		{name: "path-traversal-entry", manifest: testSignedManifest(t, privA, extraEntry), download: extraZip, wantErr: "校验失败"},
		{name: "missing-required-file", manifest: testSignedManifest(t, privA, missingEntry), download: missingZip, wantErr: "校验失败"},
		{name: "download-http-error", manifest: goodManifest, downloadErr: true, wantErr: "下载扩展包失败"},
	}
	// 篡改已签清单 payload 的安装路径
	envRaw := strings.Replace(string(goodManifest), `generated_at\":1800000000`, `generated_at\":1800000001`, 1)
	cases = append(cases, tc{name: "tampered-manifest", manifest: []byte(envRaw), download: goodZip, wantErr: "官方扩展清单校验失败"})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rt := newFakeHelperRuntime()
			h := startFakeHelper(t, rt)
			handler := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() == extmanifest.OfficialManifestURL {
					return serveBytes(200, c.manifest, "application/json")(r)
				}
				if r.URL.String() == goodEntry.DownloadURL {
					if c.downloadErr {
						return serveBytes(500, []byte("boom"), "text/plain")(r)
					}
					return serveBytes(200, c.download, "application/zip")(r)
				}
				return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: http.Header{}, Body: http.NoBody, Request: r}, nil
			})
			dir := t.TempDir()
			mgr := newExtManager(ExtManagerOptions{DataDir: dir, ClientVersion: "0.2.7", HTTPClient: testHTTPClient(handler), Verify: testVerifyWith(pubA), manifestURL: extmanifest.OfficialManifestURL}, rt)
			err := mgr.installOrUpdate(context.Background(), false)
			if err == nil {
				t.Fatalf("expected install failure")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, c.wantErr)
			}
			center := mgr.Center()
			if center.InstalledVersion != "" || center.Enabled || center.Busy || center.Stage != "error" || center.LastError == "" {
				t.Fatalf("failed install must keep clean state: %+v", center)
			}
			if _, statErr := os.Stat(mgr.installDir("1.0.0")); !os.IsNotExist(statErr) {
				t.Fatalf("failed install must not leave version directory (err=%v)", statErr)
			}
			assertNoLeftoverTemp(t, mgr)
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "evil.txt")); !os.IsNotExist(statErr) {
				t.Fatalf("path traversal entry escaped staging directory")
			}
			if len(rt.installCallsCopy()) != 0 || len(rt.uninstallCallsCopy()) != 0 {
				t.Fatalf("failed install must not run elevated helper: %v", rt.installCallsCopy())
			}
			if h.hellos != 0 {
				t.Fatalf("failed install must not connect to helper")
			}
			logs := mgr.Center().Logs
			if len(logs) == 0 || logs[len(logs)-1].Level != "error" || !strings.Contains(logs[len(logs)-1].Message, "安装失败") {
				t.Fatalf("expected error log, got %+v", logs)
			}
		})
	}
}

type extensionFixture struct {
	dir     string
	mgr     *extManager
	orch    *vlanOrchestrator
	rt      *fakeHelperRuntime
	helper  *fakeHelper
	entry   extmanifest.Extension
	zipData []byte
	mu      sync.Mutex
	states  []client.VLANStatus
	sent    []sentPacket
}

type sentPacket struct {
	networkID string
	packet    []byte
}

func newExtensionFixture(t *testing.T) *extensionFixture {
	t.Helper()
	priv, pub := testKeyPair("gamelink-test-official-key-fixture")
	zipBytes := testVLANZip(t, "helper-v1.0.0-test", nil, nil)
	entry := testEntryForZip(zipBytes)
	manifest := testSignedManifest(t, priv, entry)
	rt := newFakeHelperRuntime()
	h := startFakeHelper(t, rt)
	f := &extensionFixture{dir: t.TempDir(), rt: rt, helper: h, entry: entry, zipData: zipBytes}
	handler := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case extmanifest.OfficialManifestURL:
			return serveBytes(200, manifest, "application/json")(r)
		case entry.DownloadURL:
			return serveBytes(200, zipBytes, "application/zip")(r)
		}
		return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	})
	mgr := newExtManager(ExtManagerOptions{DataDir: f.dir, ClientVersion: "0.2.7", HTTPClient: testHTTPClient(handler), Verify: testVerifyWith(pub), manifestURL: extmanifest.OfficialManifestURL}, rt)
	f.mgr = mgr
	f.orch = newVLANOrchestrator(mgr, rt, f.listStates, func(networkID string, pkt []byte) error {
		f.mu.Lock()
		f.sent = append(f.sent, sentPacket{networkID: networkID, packet: append([]byte(nil), pkt...)})
		f.mu.Unlock()
		return nil
	})
	mgr.orch = f.orch
	t.Cleanup(func() {
		f.orch.Shutdown()
		h.closeConns()
	})
	return f
}

func (f *extensionFixture) listStates() []client.VLANStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]client.VLANStatus{}, f.states...)
}

func (f *extensionFixture) setStates(states ...client.VLANStatus) {
	f.mu.Lock()
	f.states = states
	f.mu.Unlock()
}

func (f *extensionFixture) sentPackets() []sentPacket {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentPacket{}, f.sent...)
}

func (f *extensionFixture) center() ExtensionCenter { return f.mgr.Center() }

func TestExtensionInstallEnableDisableLifecycle(t *testing.T) {
	f := newExtensionFixture(t)
	ctx := context.Background()
	if err := f.mgr.RefreshExtensions(ctx); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	// 未安装时更新：明确拒绝
	if err := f.mgr.installOrUpdate(ctx, true); err == nil || !strings.Contains(err.Error(), "尚未安装") {
		t.Fatalf("update without install should be rejected, got %v", err)
	}
	if err := f.mgr.installOrUpdate(ctx, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	c := f.center()
	if c.InstalledVersion != "1.0.0" || !c.Extension.SupportsPlatformForTest() || c.Enabled || c.Busy || c.UpdateAvailable {
		t.Fatalf("after install center = %+v", c)
	}
	if len(f.rt.installCallsCopy()) != 0 || len(f.rt.uninstallCallsCopy()) != 0 {
		t.Fatalf("install alone must not trigger UAC: %v", f.rt.installCallsCopy())
	}
	dir := f.mgr.installDir("1.0.0")
	for _, name := range extmanifest.VLANRequiredFiles() {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("installed file %s missing: %v", name, err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "gamelink-vlan-helper.exe"))
	if string(raw) != "helper-v1.0.0-test" {
		t.Fatalf("helper content mismatch: %q", raw)
	}
	// 再次安装：明确拒绝（不覆盖）
	if err := f.mgr.installOrUpdate(ctx, false); err == nil || !strings.Contains(err.Error(), "已安装") {
		t.Fatalf("second install should be rejected, got %v", err)
	}
	// 已是最新版本时更新：明确拒绝
	if err := f.mgr.installOrUpdate(ctx, true); err == nil || !strings.Contains(err.Error(), "已安装最新版本") {
		t.Fatalf("up-to-date update should be rejected, got %v", err)
	}

	// 启用：尚无活动租约 → 仍会 UAC 安装服务，但不连接 helper（待命）
	if err := f.orch.EnableUser(ctx); err != nil {
		t.Fatalf("enable (no lease): %v", err)
	}
	calls := f.rt.installCallsCopy()
	if len(calls) != 1 || !strings.HasSuffix(strings.Split(calls[0], "|")[0], filepath.Join("extensions", "virtual-lan", "1.0.0", "gamelink-vlan-helper.exe")) || !strings.HasSuffix(calls[0], "|"+f.rt.sid) {
		t.Fatalf("elevated install call unexpected: %v", calls)
	}
	if !f.center().Enabled || f.center().Helper.Connected || f.helper.hellos != 0 {
		t.Fatalf("enabled without lease should stay connected=false: %+v", f.center().Helper)
	}
	// 停用 → 无连接、无 UAC、无服务卸载
	if err := f.orch.DisableUser(ctx); err != nil {
		t.Fatalf("disable (idle): %v", err)
	}
	if f.center().Enabled || len(f.rt.uninstallCallsCopy()) != 0 {
		t.Fatalf("disable should keep service and clear enabled")
	}
	// 再次启用（服务已匹配版本，不再 UAC）
	if err := f.orch.EnableUser(ctx); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	if len(f.rt.installCallsCopy()) != 1 {
		t.Fatalf("re-enable should not run UAC again: %v", f.rt.installCallsCopy())
	}

	// 活动租约出现 → enable 下发权威配置
	status := testSupportedVLANStatus(testManifestNetID, testManifestRoom, "10.42.0.0/24", "10.42.0.10")
	f.setStates(status)
	f.orch.TriggerReconcile()
	req := f.helper.waitOp(t, "enable", 3*time.Second)
	if req.Config == nil || req.Config.IP != "10.42.0.10" || req.Config.Subnet != "10.42.0.0/24" || req.Config.PrefixLen != 24 || req.Config.MTU != 1400 {
		t.Fatalf("enable config unexpected: %+v", req.Config)
	}
	if req.Config.NetworkID.String() != testManifestNetID || req.Config.RoomID.String() != testManifestRoom {
		t.Fatalf("enable ids unexpected: %+v", req.Config)
	}
	waitFor(t, 3*time.Second, "helper enabled in center", func() bool {
		h := f.center().Helper
		return h.Connected && h.State == "enabled" && h.IP == "10.42.0.10" && h.FirewallRules == 4 && h.ServiceInstalled && h.ServiceVersion == "1.0.0"
	})
	if !f.center().Enabled {
		t.Fatalf("center should be enabled")
	}

	// 数据面：helper → 桌面 → 客户端核心（按当前网络发送）
	fromTun := testIPv4Packet(t, "10.42.0.10", "10.42.0.255")
	f.helper.emitData(t, fromTun)
	waitFor(t, 3*time.Second, "helper data forwarded to client", func() bool { return len(f.sentPackets()) == 1 })
	if got := f.sentPackets()[0]; got.networkID != testManifestNetID || string(got.packet) != string(fromTun) {
		t.Fatalf("forwarded packet mismatch: %+v", got)
	}
	// 桌面 → helper：客户端核心完整 IPv4 包写入 Wintun 方向
	toTun := testIPv4Packet(t, "10.42.0.20", "10.42.0.10")
	f.orch.HandleInboundPacket(client.VLANPacket{NetworkID: testManifestNetID, RoomID: testManifestRoom, SrcIP: "10.42.0.20", DstIP: "10.42.0.10", Packet: toTun})
	waitFor(t, 3*time.Second, "inbound packet sent to helper", func() bool {
		return len(f.helper.dataReadCopy()) == 1
	})
	if got := f.helper.dataReadCopy(); len(got) != 1 || string(got[0]) != string(toTun) {
		t.Fatalf("helper received packet mismatch")
	}
	// 非当前网络/房间的入站包不转发（源/目的语义由 helper 再次强制）
	f.orch.HandleInboundPacket(client.VLANPacket{NetworkID: "other", RoomID: testManifestRoom, SrcIP: "10.42.0.20", DstIP: "10.42.0.10", Packet: toTun})
	f.orch.HandleInboundPacket(client.VLANPacket{NetworkID: testManifestNetID, RoomID: "2222222222222222", SrcIP: "10.42.0.20", DstIP: "10.42.0.10", Packet: toTun})
	time.Sleep(80 * time.Millisecond)
	if got := f.helper.dataReadCopy(); len(got) != 1 {
		t.Fatalf("foreign network/room inbound packets must be dropped, dataRead=%d", len(got))
	}

	// helper 原始日志/错误事件原样进入扩展日志
	f.helper.emitEvent(t, protocol.IPCEvent{Kind: protocol.IPCEventKindLog, Level: protocol.IPCLogLevelWarn, Code: "TEST_WARN", Message: "helper 原始日志：租约更新前测试消息"})
	waitFor(t, 3*time.Second, "helper log preserved", func() bool {
		for _, l := range f.center().Logs {
			if l.Source == "helper" && l.Level == "warn" && l.Message == "helper 原始日志：租约更新前测试消息" {
				return true
			}
		}
		return false
	})

	// 变更静态 IP → update_lease（同一房间）
	status2 := testSupportedVLANStatus(testManifestNetID, testManifestRoom, "10.42.0.0/24", "10.42.0.100")
	f.setStates(status2)
	f.orch.TriggerReconcile()
	upd := f.helper.waitOp(t, "update_lease", 3*time.Second)
	if upd.Config == nil || upd.Config.IP != "10.42.0.100" {
		t.Fatalf("update_lease config unexpected: %+v", upd.Config)
	}
	waitFor(t, 3*time.Second, "center helper IP updated", func() bool { return f.center().Helper.IP == "10.42.0.100" })

	// 租约消失（主动离开/断线/被降级等）→ disable，但用户启用偏好保持
	f.setStates()
	f.orch.TriggerReconcile()
	f.helper.waitOp(t, "disable", 3*time.Second)
	waitFor(t, 3*time.Second, "helper disabled after lease lost", func() bool {
		h := f.center().Helper
		return h.State == "disabled" && h.IP == ""
	})
	if !f.center().Enabled {
		t.Fatalf("lease loss must not clear user's enabled preference")
	}
	// 租约恢复 → 重新 enable
	f.setStates(status2)
	f.orch.TriggerReconcile()
	waitFor(t, 3*time.Second, "helper re-enabled after lease restored", func() bool { return f.center().Helper.State == "enabled" })

	// 用户停用：disable + 断开连接，保留服务与文件，无 UAC
	beforeUninstall := len(f.rt.uninstallCallsCopy())
	if err := f.orch.DisableUser(ctx); err != nil {
		t.Fatalf("disable: %v", err)
	}
	c = f.center()
	if c.Enabled || c.Busy || c.Helper.Connected || c.Helper.State == "enabled" {
		t.Fatalf("after disable center unexpected: %+v", c)
	}
	if !c.Helper.ServiceInstalled || c.Helper.ServiceVersion != "1.0.0" {
		t.Fatalf("disable must keep installed service: %+v", c.Helper)
	}
	if len(f.rt.uninstallCallsCopy()) != beforeUninstall {
		t.Fatalf("disable must not invoke uninstall")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("disable must keep user files: %v", err)
	}

	// 用户卸载：UAC uninstall → 删除用户目录与状态
	if err := f.mgr.installOrUpdate(ctx, false); err == nil {
		t.Fatalf("already installed must reject install")
	}
	beforeInstall := len(f.rt.installCallsCopy())
	if err := f.orch.UninstallUser(ctx); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	ucalls := f.rt.uninstallCallsCopy()
	if len(ucalls) != beforeUninstall+1 || !strings.HasSuffix(ucalls[len(ucalls)-1], "gamelink-vlan-helper.exe") {
		t.Fatalf("uninstall calls unexpected: %v", ucalls)
	}
	if len(f.rt.installCallsCopy()) != beforeInstall {
		t.Fatalf("uninstall should not run install UAC")
	}
	c = f.center()
	if c.InstalledVersion != "" || c.Enabled || c.Busy || c.Helper.ServiceInstalled {
		t.Fatalf("after uninstall center unexpected: %+v", c)
	}
	if _, err := os.Stat(f.mgr.vlanRoot()); !os.IsNotExist(err) {
		t.Fatalf("user extension dir should be removed after uninstall (err=%v)", err)
	}
	rawState, _ := os.ReadFile(f.mgr.statePath())
	var st extPersistedState
	if err := json.Unmarshal(rawState, &st); err != nil || st.InstalledVersion != "" || st.Enabled {
		t.Fatalf("persisted state after uninstall = %+v (err=%v)", st, err)
	}
	foundUninstallLog := false
	for _, l := range c.Logs {
		if l.Level == "success" && strings.Contains(l.Message, "已卸载") {
			foundUninstallLog = true
		}
	}
	if !foundUninstallLog {
		t.Fatalf("expected uninstall success log")
	}
}

func seedOldInstall(t *testing.T, rt *fakeHelperRuntime, dataDir, version, helperContent string, enabled bool) (oldDir string) {
	t.Helper()
	root := filepath.Join(dataDir, "extensions", "virtual-lan", version)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("mkdir old install: %v", err)
	}
	for _, name := range extmanifest.VLANRequiredFiles() {
		content := "old-" + name
		if name == extmanifest.VLANHelperExecutable {
			content = helperContent
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write old install file: %v", err)
		}
	}
	sum := sha256.Sum256([]byte(helperContent))
	st := extPersistedState{Version: extStateVersion, Enabled: enabled, InstalledVersion: version, InstalledAt: 1700000000, HelperSHA256: hex.EncodeToString(sum[:]), PackageSHA256: strings.Repeat("0", 64)}
	raw, _ := json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, extStateFileName), raw, 0o600); err != nil {
		t.Fatalf("write old state: %v", err)
	}
	rt.mu.Lock()
	rt.info = helperInstallInfo{ServiceInstalled: true, InstalledVersion: version, InstallDir: root}
	rt.mu.Unlock()
	return root
}

func newUpdateFixture(t *testing.T, enabled bool) (*extensionFixture, string) {
	t.Helper()
	priv, pub := testKeyPair("gamelink-test-official-key-update")
	zipBytes := testVLANZip(t, "helper-v1.0.0-new", nil, nil)
	entry := testEntryForZip(zipBytes)
	manifest := testSignedManifest(t, priv, entry)
	rt := newFakeHelperRuntime()
	h := startFakeHelper(t, rt)
	dir := t.TempDir()
	oldDir := seedOldInstall(t, rt, dir, "0.9.0", "old-helper-0.9.0", enabled)
	f := &extensionFixture{dir: dir, rt: rt, helper: h, entry: entry, zipData: zipBytes}
	handler := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case extmanifest.OfficialManifestURL:
			return serveBytes(200, manifest, "application/json")(r)
		case entry.DownloadURL:
			return serveBytes(200, zipBytes, "application/zip")(r)
		}
		return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	})
	mgr := newExtManager(ExtManagerOptions{DataDir: dir, ClientVersion: "0.2.7", HTTPClient: testHTTPClient(handler), Verify: testVerifyWith(pub), manifestURL: extmanifest.OfficialManifestURL}, rt)
	f.mgr = mgr
	f.orch = newVLANOrchestrator(mgr, rt, f.listStates, func(string, []byte) error { return nil })
	mgr.orch = f.orch
	t.Cleanup(func() { f.orch.Shutdown(); h.closeConns() })
	return f, oldDir
}

func TestExtensionUpdateSuccessAndRollback(t *testing.T) {
	ctx := context.Background()
	t.Run("success-updates-service-and-removes-old-version", func(t *testing.T) {
		f, oldDir := newUpdateFixture(t, false)
		if err := f.mgr.RefreshExtensions(ctx); err != nil {
			t.Fatalf("refresh manifest for update center: %v", err)
		}
		c := f.center()
		if c.InstalledVersion != "0.9.0" || !c.UpdateAvailable || c.Extension == nil || c.Extension.Version != "1.0.0" {
			t.Fatalf("pre-update center unexpected: %+v", c)
		}
		if err := f.mgr.installOrUpdate(ctx, true); err != nil {
			t.Fatalf("update: %v", err)
		}
		calls := f.rt.installCallsCopy()
		if len(calls) != 1 {
			t.Fatalf("update should invoke elevated install once, got %v", calls)
		}
		newExe := strings.Split(calls[0], "|")[0]
		if !strings.HasSuffix(newExe, filepath.Join("extensions", "virtual-lan", "1.0.0", "gamelink-vlan-helper.exe")) || !strings.HasSuffix(calls[0], "|"+f.rt.sid) {
			t.Fatalf("elevated install target unexpected: %v", calls)
		}
		c = f.center()
		if c.InstalledVersion != "1.0.0" || c.UpdateAvailable || c.Enabled || c.LastError != "" || c.Stage != "done" {
			t.Fatalf("post-update center unexpected: %+v", c)
		}
		if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
			t.Fatalf("old version dir should be removed after successful update (err=%v)", err)
		}
		raw, _ := os.ReadFile(filepath.Join(f.mgr.installDir("1.0.0"), "gamelink-vlan-helper.exe"))
		if string(raw) != "helper-v1.0.0-new" {
			t.Fatalf("new helper content mismatch: %q", raw)
		}
		if info, _ := f.rt.InstallInfo(); !info.ServiceInstalled || info.InstalledVersion != "1.0.0" {
			t.Fatalf("fake service not updated: %+v", info)
		}
		assertNoLeftoverTemp(t, f.mgr)
		// 已是最新版本 → 再次更新拒绝
		if err := f.mgr.installOrUpdate(ctx, true); err == nil || !strings.Contains(err.Error(), "已安装最新版本") {
			t.Fatalf("up-to-date update should be rejected, got %v", err)
		}
	})

	t.Run("uac-cancel-keeps-old-version-and-restores-old-service", func(t *testing.T) {
		f, oldDir := newUpdateFixture(t, false)
		f.rt.setInstallErr(errors.New("用户取消了管理员授权（UAC）"))
		err := f.mgr.installOrUpdate(ctx, true)
		if err == nil || !strings.Contains(err.Error(), "更新失败") || !strings.Contains(err.Error(), "用户取消") || !strings.Contains(err.Error(), "已保留原版本 v0.9.0") {
			t.Fatalf("update with UAC cancel error unexpected: %v", err)
		}
		calls := f.rt.installCallsCopy()
		if len(calls) < 1 || !strings.HasSuffix(strings.Split(calls[0], "|")[0], filepath.Join("1.0.0", "gamelink-vlan-helper.exe")) {
			t.Fatalf("first elevated install should target new version: %v", calls)
		}
		if len(calls) < 2 || !strings.HasSuffix(strings.Split(calls[len(calls)-1], "|")[0], filepath.Join("0.9.0", "gamelink-vlan-helper.exe")) {
			t.Fatalf("rollback should attempt restoring old service: %v", calls)
		}
		// 旧用户版本与状态保留；新版本目录必须被回滚清理
		if _, statErr := os.Stat(oldDir); statErr != nil {
			t.Fatalf("old version dir must be kept: %v", statErr)
		}
		raw, _ := os.ReadFile(filepath.Join(oldDir, "gamelink-vlan-helper.exe"))
		if string(raw) != "old-helper-0.9.0" {
			t.Fatalf("old helper content modified: %q", raw)
		}
		if _, statErr := os.Stat(f.mgr.installDir("1.0.0")); !os.IsNotExist(statErr) {
			t.Fatalf("new version dir must be rolled back (err=%v)", statErr)
		}
		c := f.center()
		if c.InstalledVersion != "0.9.0" || c.Enabled || c.UpdateAvailable != true || c.LastError == "" || c.Busy {
			t.Fatalf("post-failed-update center unexpected: %+v", c)
		}
		if info, _ := f.rt.InstallInfo(); info.InstalledVersion != "0.9.0" {
			t.Fatalf("fake service should remain old version: %+v", info)
		}
		assertNoLeftoverTemp(t, f.mgr)
		if len(f.rt.uninstallCallsCopy()) != 0 || f.helper.hellos != 0 {
			t.Fatalf("update rollback must not uninstall or connect helper")
		}
	})

	t.Run("enabled-extension-refuses-update", func(t *testing.T) {
		f, oldDir := newUpdateFixture(t, true)
		if err := f.mgr.installOrUpdate(ctx, true); err == nil || !strings.Contains(err.Error(), "请先停用扩展后再更新") {
			t.Fatalf("update while enabled should be refused, got %v", err)
		}
		if len(f.rt.installCallsCopy()) != 0 {
			t.Fatalf("refused update must not run UAC")
		}
		if _, statErr := os.Stat(oldDir); statErr != nil {
			t.Fatalf("old dir must remain: %v", statErr)
		}
		if c := f.center(); c.InstalledVersion != "0.9.0" || !c.Enabled {
			t.Fatalf("state changed after refused update: %+v", c)
		}
	})
}

func TestOrchestratorHelperReconnectAndShutdownCleanup(t *testing.T) {
	f := newExtensionFixture(t)
	ctx := context.Background()
	if err := f.mgr.RefreshExtensions(ctx); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if err := f.mgr.installOrUpdate(ctx, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	f.setStates(testSupportedVLANStatus(testManifestNetID, testManifestRoom, "10.42.0.0/24", "10.42.0.10"))
	if err := f.orch.EnableUser(ctx); err != nil {
		t.Fatalf("enable: %v", err)
	}
	waitFor(t, 3*time.Second, "helper enabled", func() bool { return f.center().Helper.State == "enabled" })
	f.helper.waitOp(t, "enable", time.Second)
	if f.helper.hellos != 1 {
		t.Fatalf("expected one hello, got %d", f.helper.hellos)
	}

	// 模拟 helper 服务重启/管道意外断开：桌面后端必须自动重连并重新下发 enable（幂等全量配置）。
	f.helper.closeConns()
	waitFor(t, 4*time.Second, "helper reconnected and re-enabled", func() bool {
		f.helper.mu.Lock()
		hellos := f.helper.hellos
		f.helper.mu.Unlock()
		c := f.center()
		return hellos >= 2 && c.Helper.Connected && c.Helper.State == "enabled"
	})
	enables := 0
	for _, op := range f.helper.opsCopy() {
		if op.Op == "enable" {
			enables++
			if op.Config == nil || op.Config.IP != "10.42.0.10" {
				t.Fatalf("re-enable config unexpected: %+v", op.Config)
			}
		}
	}
	if enables < 2 {
		t.Fatalf("expected enable to be re-sent after reconnect, got %d", enables)
	}
	if !f.center().Enabled {
		t.Fatalf("enabled preference must survive helper reconnect")
	}

	// 主客户端退出：显式 disable 并断开 IPC（不卸载服务/不删除用户文件）。
	f.orch.Shutdown()
	haveDisable := false
	for _, op := range f.helper.opsCopy() {
		if op.Op == "disable" {
			haveDisable = true
		}
	}
	if !haveDisable {
		t.Fatalf("shutdown must send disable to helper; ops=%+v", f.helper.opsCopy())
	}
	waitFor(t, 2*time.Second, "helper disconnected on shutdown", func() bool {
		h := f.center().Helper
		return !h.Connected && h.State == "disabled"
	})
	if len(f.rt.uninstallCallsCopy()) != 0 {
		t.Fatalf("shutdown must not uninstall service")
	}
	if _, err := os.Stat(f.mgr.installDir("1.0.0")); err != nil {
		t.Fatalf("shutdown must keep installed user files: %v", err)
	}
}

func TestUninstallFailureReportsIncompleteAndKeepsFiles(t *testing.T) {
	f := newExtensionFixture(t)
	ctx := context.Background()
	if err := f.mgr.RefreshExtensions(ctx); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if err := f.mgr.installOrUpdate(ctx, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	f.setStates(testSupportedVLANStatus(testManifestNetID, testManifestRoom, "10.42.0.0/24", "10.42.0.10"))
	if err := f.orch.EnableUser(ctx); err != nil {
		t.Fatalf("enable: %v", err)
	}
	waitFor(t, 3*time.Second, "helper enabled", func() bool { return f.center().Helper.State == "enabled" })
	dir := f.mgr.installDir("1.0.0")
	f.rt.setUninstallErr(errors.New("helper uninstall 退出码 5"))
	err := f.orch.UninstallUser(ctx)
	if err == nil {
		t.Fatalf("uninstall failure must be reported")
	}
	for _, want := range []string{"卸载未完成", "系统服务卸载未完成", "helper uninstall 退出码 5", "本机扩展文件与安装状态已保留"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("uninstall error missing %q: %v", want, err)
		}
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		t.Fatalf("failed uninstall must keep user dir: %v", statErr)
	}
	c := f.center()
	if c.InstalledVersion != "1.0.0" || c.LastError == "" || c.Busy || c.Stage != "error" {
		t.Fatalf("failed uninstall must not clear installed state: %+v", c)
	}
	// 停用已生效：适配器/规则停用、连接断开，但服务仍在（fake info）
	if c.Helper.Connected || c.Helper.State == "enabled" {
		t.Fatalf("failed uninstall should still have disconnected helper: %+v", c.Helper)
	}
	f.helper.waitOp(t, "disable", time.Second)

	// 清除故障后重试成功
	f.rt.setUninstallErr(nil)
	f.setStates() // 无活动租约，避免重连
	if err := f.orch.UninstallUser(ctx); err != nil {
		t.Fatalf("uninstall retry: %v", err)
	}
	c = f.center()
	if c.InstalledVersion != "" || c.Enabled || c.Helper.ServiceInstalled || c.LastError != "" || c.Stage != "done" {
		t.Fatalf("after successful uninstall center unexpected: %+v", c)
	}
	if _, statErr := os.Stat(f.mgr.vlanRoot()); !os.IsNotExist(statErr) {
		t.Fatalf("user dir should be removed after successful uninstall")
	}
}

func (e *ExtensionInfo) SupportsPlatformForTest() bool {
	for _, p := range e.Platforms {
		if p == "windows" {
			return true
		}
	}
	return false
}
