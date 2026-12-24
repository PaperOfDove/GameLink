package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/desktop/shell"
	"github.com/game-link/game-link/pkg/protocol"
)

// fakeBackend 嵌入骨架 LiveBackend 以复用其余方法；只覆盖托盘测试需要的快照/开关/关闭。
type fakeBackend struct {
	LiveBackend
	boot         Bootstrap
	toggled      int
	toggleResult TrayToggleResult
	toggleErr    error
	closed       bool
}

func (f *fakeBackend) GetBootstrap() (Bootstrap, error) { return f.boot, nil }

func (f *fakeBackend) ToggleAllTunnels() (TrayToggleResult, error) {
	f.toggled++
	if f.toggleErr != nil {
		return TrayToggleResult{}, f.toggleErr
	}
	return f.toggleResult, nil
}

func (f *fakeBackend) Close() error {
	f.closed = true
	return nil
}

func newFakeBackend(t *testing.T, networks []Network) *fakeBackend {
	t.Helper()
	b := &fakeBackend{
		boot: Bootstrap{
			Mode:   "live",
			About:  AboutInfo{Version: appVersion},
			Limits: defaultLimits(),
			Preferences: Preferences{
				Nickname:    "小明",
				DeviceName:  "TEST-PC",
				AutoConnect: true,
			},
			Servers:  []ServerProfile{},
			Networks: networks,
		},
		toggleResult: TrayToggleResult{Action: "disabled", Changed: 1, Skipped: 0, Failed: 0, Message: "已关闭所有隧道：停用 1 条自有隧道。"},
	}
	b.dataDir = t.TempDir()
	return b
}

func TestTrayStateFromBootstrap(t *testing.T) {
	networks := []Network{
		{
			ID: "host-net", Role: roleHost, MyMemberID: "",
			Tunnels: []Tunnel{
				{ServiceID: "h1", Name: "主机自建-开", OwnerType: "host", OwnerID: "", Enabled: true},
				{ServiceID: "h2", Name: "主机自建-关", OwnerType: "host", OwnerID: "", Enabled: false},
				{ServiceID: "h3", Name: "主机自建-锁", OwnerType: "host", OwnerID: "", Enabled: false, Lock: &TunnelLock{Level: "host", ActorRole: 1}},
				{ServiceID: "h-retained", Name: "主机不可能保留", OwnerType: "host", OwnerID: "", GuestRetained: true},
			},
		},
		{
			ID: "admin-net", Role: roleAdmin, MyMemberID: "me-admin",
			Tunnels: []Tunnel{
				{ServiceID: "a-other", Name: "其他管理员", OwnerType: "member", OwnerID: "other-admin", Enabled: true},
				{ServiceID: "a-own", Name: "我的管理员隧道", OwnerType: "member", OwnerID: "me-admin", Enabled: false},
			},
		},
		{
			ID: "player-net", Role: rolePlayer, MyMemberID: "me-player",
			Tunnels: []Tunnel{
				{ServiceID: "p-retained", Name: "访客保留", OwnerType: "member", OwnerID: "me-player", Enabled: false, GuestRetained: true},
				{ServiceID: "p-locked", Name: "被房主锁", OwnerType: "member", OwnerID: "me-player", Enabled: false, Lock: &TunnelLock{Level: "host", ActorRole: 1}},
				{ServiceID: "p-quota", Name: "配额禁用", OwnerType: "member", OwnerID: "me-player", Enabled: false, QuotaDisabled: true},
			},
		},
		{
			ID: "guest-net", Role: roleGuest, MyMemberID: "me-guest",
			Tunnels: []Tunnel{
				// 访客当前角色：即便服务端字段异常 enabled=true，也按访客保留排除。
				{ServiceID: "g-own", Name: "访客的旧隧道", OwnerType: "member", OwnerID: "me-guest", Enabled: true},
				{ServiceID: "g-other", Name: "别人的", OwnerType: "member", OwnerID: "someone", Enabled: true},
			},
		},
	}
	boot := Bootstrap{Networks: networks}

	t.Run("任一自有非保留隧道启用 → 关闭所有隧道，仅目标为已启用的自有隧道", func(t *testing.T) {
		state := trayStateFromBootstrap(boot)
		if !state.WillDisable || !state.ToggleEnabled || state.ToggleLabel != shell.TrayLabelDisableAll || state.ID != shell.TrayIDDisableAll {
			t.Fatalf("state = %+v", state)
		}
		got := map[string]bool{}
		for _, ref := range state.Targets {
			got[ref.NetworkID+"/"+ref.ServiceID] = true
		}
		// h1 为唯一启用的自有非保留隧道；h-retained 与 g-own 虽 enabled 但为保留 → 排除；a-other/g-other 非自有 → 排除。
		if len(got) != 1 || !got["host-net/h1"] {
			t.Fatalf("targets = %+v, want only host-net/h1", state.Targets)
		}
	})

	t.Run("全部停用 → 开启所有隧道，仅目标为有资格且非保留的自有隧道", func(t *testing.T) {
		for i := range networks {
			for j := range networks[i].Tunnels {
				networks[i].Tunnels[j].Enabled = false
			}
		}
		state := trayStateFromBootstrap(boot)
		if state.WillDisable || !state.ToggleEnabled || state.ToggleLabel != shell.TrayLabelEnableAll || state.ID != shell.TrayIDEnableAll {
			t.Fatalf("state = %+v", state)
		}
		// 全部停用后：h1/h2（房主自有无锁）、a-own（管理员自有）均有资格被开启。
		want := map[string]bool{"host-net/h1": true, "host-net/h2": true, "admin-net/a-own": true}
		if len(state.Targets) != len(want) {
			t.Fatalf("targets = %+v, want %v", state.Targets, want)
		}
		for _, ref := range state.Targets {
			key := ref.NetworkID + "/" + ref.ServiceID
			if !want[key] {
				t.Fatalf("unexpected target %s in %+v", key, state.Targets)
			}
		}
		// 访客保留、被锁、配额禁用均被跳过
		for _, ref := range state.Targets {
			switch ref.ServiceID {
			case "h-retained", "p-retained", "h3", "p-locked", "p-quota", "g-own", "g-other", "a-other":
				t.Fatalf("blocked/non-own tunnel %s must not be a target", ref.ServiceID)
			}
		}
		if state.EligibleCount != 3 || state.EnabledCount != 0 {
			t.Fatalf("counts = enabled %d eligible %d, want 0/3", state.EnabledCount, state.EligibleCount)
		}
	})

	t.Run("没有可切换目标时菜单置灰", func(t *testing.T) {
		onlyGuest := Bootstrap{Networks: []Network{networks[3]}}
		state := trayStateFromBootstrap(onlyGuest)
		if state.ToggleEnabled || state.ID != shell.TrayIDNone || state.ToggleLabel != shell.TrayLabelEnableAll {
			t.Fatalf("guest-only state = %+v", state)
		}
		if state.ShowWindowLabel != "显示主窗口" || state.ExitLabel != "退出 Game Link" {
			t.Fatalf("fixed menu labels wrong: %+v", state)
		}
	})
}

func TestTrayControllerAppliesLatestStateWhenReady(t *testing.T) {
	cbs := trayCallbacks{OnShow: func() {}, OnToggle: func() {}, OnExit: func() {}}
	ctrl := newTrayController(cbs, shell.EmptyTrayMenu())

	enableState := shell.TrayMenuState{
		ShowWindowLabel: shell.TrayLabelShow, ToggleLabel: shell.TrayLabelEnableAll, ExitLabel: shell.TrayLabelExit,
		ToggleEnabled: true, ID: shell.TrayIDEnableAll,
	}
	disableState := shell.TrayMenuState{
		ShowWindowLabel: shell.TrayLabelShow, ToggleLabel: shell.TrayLabelDisableAll, ExitLabel: shell.TrayLabelExit,
		ToggleEnabled: true, WillDisable: true, ID: shell.TrayIDDisableAll, EnabledCount: 2,
	}
	disabledState := shell.EmptyTrayMenu()

	// 托盘尚未就绪：Update 只缓存，不调用 apply。
	ctrl.Update(enableState)
	ctrl.Update(disableState)
	var applied []shell.TrayMenuState
	ctrl.markReady(func(s shell.TrayMenuState) { applied = append(applied, s) })
	if len(applied) != 1 || applied[0].ToggleLabel != shell.TrayLabelDisableAll || applied[0].ID != shell.TrayIDDisableAll {
		t.Fatalf("markReady must apply latest cached state, got %+v", applied)
	}
	// 就绪后每次 Update 立即应用。
	ctrl.Update(enableState)
	ctrl.Update(disabledState)
	if len(applied) != 3 {
		t.Fatalf("applied count = %d, want 3", len(applied))
	}
	last := applied[len(applied)-1]
	if last.ToggleEnabled || last.ID != shell.TrayIDNone || last.ToggleLabel != shell.TrayLabelEnableAll {
		t.Fatalf("last applied state = %+v, want disabled enable-all", last)
	}
	if got := ctrl.State(); got.ToggleEnabled != disabledState.ToggleEnabled || got.ID != disabledState.ID ||
		got.ToggleLabel != disabledState.ToggleLabel || got.WillDisable != disabledState.WillDisable || len(got.Targets) != 0 {
		t.Fatalf("State() = %+v, want %+v", got, disabledState)
	}
	// 回调读取
	got := ctrl.callbacks()
	if got.OnShow == nil || got.OnToggle == nil || got.OnExit == nil {
		t.Fatalf("callbacks incomplete: %+v", got)
	}
}

func TestAppTrayToggleBridge(t *testing.T) {
	b := newFakeBackend(t, []Network{
		{ID: "n1", Role: roleHost, Tunnels: []Tunnel{
			{ServiceID: "s1", Name: "A", OwnerType: "host", Enabled: true},
			{ServiceID: "s2", Name: "B", OwnerType: "host", Enabled: false},
		}},
	})
	app := NewAppWithBackend(b)

	// 前端绑定路径：调用后端 ToggleAllTunnels 并同步托盘菜单（快照仍显示 s1 启用 → 关闭所有隧道）。
	res, err := app.ToggleAllTunnels()
	if err != nil {
		t.Fatalf("ToggleAllTunnels: %v", err)
	}
	if b.toggled != 1 || res.Changed != 1 || res.Action != "disabled" {
		t.Fatalf("toggled=%d res=%+v", b.toggled, res)
	}
	state := app.tray.State()
	if !state.ToggleEnabled || state.ToggleLabel != shell.TrayLabelDisableAll || state.ID != shell.TrayIDDisableAll {
		t.Fatalf("tray state after toggle = %+v", state)
	}
	// 快照变化后（全部停用）托盘菜单应变为“开启所有隧道”。
	b.boot.Networks[0].Tunnels[0].Enabled = false
	app.mu.Lock()
	app.syncTrayLocked()
	app.mu.Unlock()
	state = app.tray.State()
	if !state.ToggleEnabled || state.WillDisable || state.ToggleLabel != shell.TrayLabelEnableAll || state.ID != shell.TrayIDEnableAll {
		t.Fatalf("tray state after snapshot change = %+v", state)
	}

	// 托盘回调路径（ctx 未初始化时事件发送为安全空操作）：同样调用后端；错误不 panic。
	b.toggleResult = TrayToggleResult{Action: "enabled", Changed: 2, Message: ""}
	b.boot.Networks[0].Tunnels[0].Enabled = true
	app.handleTrayToggle()
	if b.toggled != 2 {
		t.Fatalf("tray toggle must call backend, toggled=%d", b.toggled)
	}
	b.toggleErr = errors.New("部分隧道失败")
	app.handleTrayToggle()
	if b.toggled != 3 {
		t.Fatalf("tray toggle error path must still call backend once, toggled=%d", b.toggled)
	}
}

func TestAppCloseBehaviorPersistenceAndBootstrapOverlay(t *testing.T) {
	b := newFakeBackend(t, []Network{
		{ID: "n1", Role: roleHost, Tunnels: []Tunnel{{ServiceID: "s1", Name: "A", OwnerType: "host", Enabled: true}}},
	})
	app := NewAppWithBackend(b)

	// 默认每次询问；快照叠加快照偏好并同步托盘。
	boot, err := app.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap: %v", err)
	}
	if boot.Preferences.CloseBehavior != string(shell.CloseAsk) {
		t.Fatalf("default closeBehavior = %q, want ask", boot.Preferences.CloseBehavior)
	}
	if boot.Preferences.DeviceName != "TEST-PC" || boot.Preferences.Nickname != "小明" {
		t.Fatalf("preferences not passed through: %+v", boot.Preferences)
	}
	if got := app.tray.State().ID; got != shell.TrayIDDisableAll {
		t.Fatalf("GetBootstrap must sync tray, id=%q", got)
	}

	// 设置非法偏好 → 报错且不写盘。
	if _, err := app.SetCloseBehavior(SetCloseBehaviorInput{CloseBehavior: "minimize"}); err == nil {
		t.Fatal("SetCloseBehavior(invalid) must fail")
	}
	if app.closeBehavior() != shell.CloseAsk {
		t.Fatalf("invalid behavior changed controller: %q", app.closeBehavior())
	}

	// 设置为 tray：写入 desktop.json、更新状态机；返回的 Preferences 叠加 closeBehavior。
	prefs, err := app.SetCloseBehavior(SetCloseBehaviorInput{CloseBehavior: string(shell.CloseTray)})
	if err != nil {
		t.Fatalf("SetCloseBehavior(tray): %v", err)
	}
	if prefs.CloseBehavior != string(shell.CloseTray) || prefs.Nickname != "小明" {
		t.Fatalf("SetCloseBehavior prefs = %+v", prefs)
	}
	if got := shell.LoadDesktopPrefs(b.dataDir).CloseBehavior; got != shell.CloseTray {
		t.Fatalf("persisted behavior = %q, want tray", got)
	}

	// 偏好 tray 时 X 关闭 → HideTray，不退出。
	if d := app.closeCtl.HandleWindowClose(); d != shell.DecisionHideTray {
		t.Fatalf("HandleWindowClose with tray = %q", d)
	}

	// 弹窗：未勾选“不再询问”选择最小化到托盘 → 仍为 tray；ctx 为 nil 时不调用运行时。
	prefs, err = app.ResolveClose(ResolveCloseInput{Action: closeActionTray, Remember: false})
	if err != nil || prefs.CloseBehavior != string(shell.CloseTray) {
		t.Fatalf("ResolveClose(tray,false) = %+v, %v", prefs, err)
	}

	// 弹窗：勾选“不再询问”选择关闭客户端 → 记住 quit，显式退出置位（后续 OnBeforeClose 放行）。
	prefs, err = app.ResolveClose(ResolveCloseInput{Action: closeActionQuit, Remember: true})
	if err != nil || prefs.CloseBehavior != string(shell.CloseQuit) {
		t.Fatalf("ResolveClose(quit,true) = %+v, %v", prefs, err)
	}
	if !app.closeCtl.ExplicitQuit() {
		t.Fatal("ResolveClose(quit) must mark explicit quit")
	}
	if d := app.closeCtl.HandleWindowClose(); d != shell.DecisionAllowClose {
		t.Fatalf("HandleWindowClose after quit = %q, want allow-close", d)
	}
	if got := shell.LoadDesktopPrefs(b.dataDir).CloseBehavior; got != shell.CloseQuit {
		t.Fatalf("persisted behavior after remember = %q, want quit", got)
	}
	if _, err := app.ResolveClose(ResolveCloseInput{Action: "invalid"}); err == nil {
		t.Fatal("ResolveClose(invalid) must fail")
	}

	// 重新创建 App（模拟重启）：从相同数据目录的 desktop.json 恢复偏好。
	app.shutdown(context.Background())
	if !b.closed {
		t.Fatal("shutdown must call backend.Close")
	}
	b2 := newFakeBackend(t, nil)
	b2.dataDir = b.dataDir
	app2 := NewAppWithBackend(b2)
	if app2.closeBehavior() != shell.CloseQuit {
		t.Fatalf("reloaded closeBehavior = %q, want quit", app2.closeBehavior())
	}
	boot2, err := app2.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap after reload: %v", err)
	}
	if boot2.Preferences.CloseBehavior != string(shell.CloseQuit) {
		t.Fatalf("reloaded bootstrap closeBehavior = %q, want quit", boot2.Preferences.CloseBehavior)
	}
	// 没有自有隧道 → 托盘动态项置灰。
	if st := app2.tray.State(); st.ToggleEnabled || st.ID != shell.TrayIDNone {
		t.Fatalf("empty tray state = %+v", st)
	}
}

func TestLiveBackendRealCoreBasics(t *testing.T) {
	t.Setenv(dataDirEnvVar, t.TempDir())
	fp := func() (protocol.DeviceFingerprintHash, error) {
		return protocol.HashDeviceFingerprint("desktop-test/basic-fingerprint"), nil
	}
	b, err := NewLiveBackend(LiveOptions{
		DataDir:         t.TempDir(),
		FingerprintFunc: fp,
		DeviceNameFunc:  func() string { return "DESKTOP-IT-BASIC" },
		LoopbackBase:    240,
		ConnectTimeout:  2 * time.Second,
		RequestTimeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLiveBackend(real core): %v", err)
	}
	boot, err := b.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap: %v", err)
	}
	if boot.Mode != "live" || len(boot.Networks) != 0 || len(boot.Servers) != 0 || boot.Demo != nil {
		t.Fatalf("fresh real bootstrap unexpected: %+v", boot)
	}
	if boot.About.Version != "0.2.0" || boot.About.Runtime != "wails" {
		t.Fatalf("about = %+v", boot.About)
	}
	if boot.Preferences.DeviceName != "DESKTOP-IT-BASIC" || boot.Preferences.Nickname != "" || !boot.Preferences.AutoConnect {
		t.Fatalf("preferences = %+v", boot.Preferences)
	}
	if boot.Limits.MaxTunnelsPerNetwork != 32 || boot.Limits.PlayerTunnelQuota != 2 || boot.Limits.MaxNicknameWidth != 16 || boot.Limits.MaxNetworks != 16 {
		t.Fatalf("limits = %+v", boot.Limits)
	}
	if len(boot.Logs) == 0 || !strings.Contains(boot.Logs[0].Message, "gamelink/2") {
		t.Fatalf("expected startup log mentioning gamelink/2, got %+v", boot.Logs)
	}

	// 昵称校验来自真实客户端核心：错误为可直接展示的中文（不含内部错误码前缀）；合法值 trim 后生效并可清空。
	if _, err := b.UpdateProfile(UpdateProfileInput{Nickname: strings.Repeat("汉", 9)}); err == nil || !strings.Contains(err.Error(), "昵称") || strings.Contains(err.Error(), "INVALID_NICKNAME") {
		t.Fatalf("invalid nickname err = %v, want localized Chinese nickname error", err)
	}
	prefs, err := b.UpdateProfile(UpdateProfileInput{Nickname: "  桌面昵称  "})
	if err != nil || prefs.Nickname != "桌面昵称" {
		t.Fatalf("UpdateProfile(valid) = %+v, %v", prefs, err)
	}
	if bootMid, _ := b.GetBootstrap(); bootMid.Preferences.Nickname != "桌面昵称" {
		t.Fatalf("nickname not persisted in snapshot: %+v", bootMid.Preferences)
	}
	prefs, err = b.UpdateProfile(UpdateProfileInput{Nickname: "   "})
	if err != nil || prefs.Nickname != "" {
		t.Fatalf("UpdateProfile(clear) = %+v, %v", prefs, err)
	}

	// 创建网络的本地预检：非法时长在触网前被拒；未知服务器/无凭证返回中文错误。
	if _, err := b.CreateNetwork(CreateNetworkInput{Name: "测试网", ServerID: "relay.example.com:443", InviteTTLSeconds: 600}); err == nil || !strings.Contains(err.Error(), "有效期") {
		t.Fatalf("CreateNetwork(player ttl) err = %v, want TTL validation error", err)
	}
	if _, err := b.CreateNetwork(CreateNetworkInput{Name: "测试网", ServerID: "not a server", InviteTTLSeconds: 86400}); err == nil {
		t.Fatal("CreateNetwork with invalid server must fail")
	}
	// 真实模式不包含演示数据路径。
	if _, err := b.ResetDemoData(); err == nil {
		t.Fatal("ResetDemoData must be unsupported in live mode")
	}
	// 关闭幂等；关闭后只读查询仍可用（客户端核心契约），且不会产生任何网络。
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("second Close must be safe: %v", err)
	}
	if bootClosed, err := b.GetBootstrap(); err != nil || len(bootClosed.Networks) != 0 {
		t.Fatalf("read-only snapshot after Close = %+v, %v", bootClosed, err)
	}
	if _, err := b.ToggleAllTunnels(); err == nil {
		t.Fatal("ToggleAllTunnels after Close must fail with CLOSED")
	}
}

func TestAppAutoConnectPreferencePersistence(t *testing.T) {
	b := newFakeBackend(t, nil)
	app := NewAppWithBackend(b)
	if !app.autoConnectEnabled() {
		t.Fatal("default autoConnect must be true")
	}
	off := false
	prefs, err := app.UpdatePreferences(UpdatePreferencesInput{AutoConnect: &off})
	if err != nil || prefs.AutoConnect {
		t.Fatalf("UpdatePreferences(false) = %+v, %v", prefs, err)
	}
	if app.autoConnectEnabled() {
		t.Fatal("autoConnect should be false after update")
	}
	stored := shell.LoadDesktopPrefs(b.dataDir)
	if stored.AutoConnectEnabled() {
		t.Fatalf("desktop.json did not persist autoConnect=false: %+v", stored)
	}
	// 保存关闭偏好时不得丢失 autoConnect=false。
	if _, err := app.SetCloseBehavior(SetCloseBehaviorInput{CloseBehavior: string(shell.CloseTray)}); err != nil {
		t.Fatalf("SetCloseBehavior: %v", err)
	}
	stored = shell.LoadDesktopPrefs(b.dataDir)
	if stored.AutoConnectEnabled() || stored.CloseBehavior != shell.CloseTray {
		t.Fatalf("close preference overwrote autoConnect: %+v", stored)
	}
	app.shutdown(context.Background())

	// 模拟重启：同一数据目录恢复 autoConnect=false 与 closeBehavior=tray。
	b2 := newFakeBackend(t, nil)
	b2.dataDir = b.dataDir
	app2 := NewAppWithBackend(b2)
	if app2.autoConnectEnabled() {
		t.Fatal("reloaded autoConnect must remain false")
	}
	if app2.closeBehavior() != shell.CloseTray {
		t.Fatalf("reloaded closeBehavior = %q, want tray", app2.closeBehavior())
	}
	boot, err := app2.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap: %v", err)
	}
	if boot.Preferences.AutoConnect || boot.Preferences.CloseBehavior != string(shell.CloseTray) {
		t.Fatalf("bootstrap preferences = %+v", boot.Preferences)
	}
	on := true
	if prefs, err := app2.UpdatePreferences(UpdatePreferencesInput{AutoConnect: &on}); err != nil || !prefs.AutoConnect {
		t.Fatalf("UpdatePreferences(true) = %+v, %v", prefs, err)
	}
	if !shell.LoadDesktopPrefs(b.dataDir).AutoConnectEnabled() {
		t.Fatal("autoConnect=true not persisted")
	}
}
