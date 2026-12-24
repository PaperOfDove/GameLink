package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/game-link/game-link/desktop/shell"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是 Wails 绑定的暴露对象：window.go.main.App.<Method> 与下面的导出方法一一对应。
//
// 职责划分：
//   - 数据与业务动作：每个方法做参数透传、互斥保护与错误归一，实际行为由 Backend（LiveBackend → client.Manager）提供；
//   - 桌面壳层：Windows 托盘（图标/菜单/批量开关回调）、关闭主窗口行为状态机（每次询问 / 最小化到托盘 / 直接退出）、
//     关闭偏好持久化（desktop.json）与 OS 关机放行。
//
// Wails v2 关闭机制：OnBeforeClose(ctx) 返回 true 表示“阻止关闭”。X / Alt+F4 / 任务栏关闭以及 runtime.Quit
// 都会进入 OnBeforeClose；因此真实退出必须先由状态机放行（返回 false）后 Wails 才会销毁窗口并调用 OnShutdown。
type App struct {
	mu      sync.Mutex
	backend Backend
	initErr error
	dataDir string

	ctxMu sync.RWMutex
	ctx   context.Context

	closeCtl    *shell.CloseController
	tray        *trayController
	osGuard     *osShutdownGuard
	autoConnect atomic.Bool
}

// 后端可选能力（由真实 LiveBackend 实现；骨架/测试夹具可只实现 Backend 基本接口）：
//   - eventSinkSetter：后端事件循环把状态/提示事件推送给前端；
//   - trayMenuStateProvider：托盘菜单直接采用客户端核心的 TunnelSwitchState（仅统计已连接网络的自有隧道）；
//   - autoStarter：启动时按 autoConnect 偏好开始已启用且非终态的网络（客户端 Options.AutoStart=false）。
type eventSinkSetter interface {
	SetEventSink(func(DesktopEvent))
}

type trayMenuStateProvider interface {
	TrayMenuState() (shell.TrayMenuState, bool)
}

type autoStarter interface {
	StartAutoConnect()
}

// overlayPreferences 叠加桌面壳层自己的偏好（关闭行为、启动自动连接）。
// 客户端核心只负责昵称/设备名等自身字段。
func (a *App) overlayPreferences(prefs Preferences) Preferences {
	prefs.CloseBehavior = string(a.closeCtl.Behavior())
	prefs.AutoConnect = a.autoConnect.Load()
	return prefs
}

// NewApp 创建桌面应用对象并打开客户端核心（真实模式，无 Mock）。
// 数据目录默认 %APPDATA%\GameLink（由客户端核心决定），可用 GAMELINK_DATA_DIR 覆盖。
func NewApp() *App {
	backend, err := NewLiveBackend(LiveOptions{DataDir: strings.TrimSpace(os.Getenv(dataDirEnvVar))})
	return newApp(backend, err)
}

// NewAppWithBackend 使用指定后端创建应用对象（t5 集成时注入真实 LiveBackend；测试可注入假后端）。
func NewAppWithBackend(backend Backend) *App {
	return newApp(backend, nil)
}

func newApp(backend Backend, initErr error) *App {
	dataDir := ""
	if backend != nil {
		dataDir = backend.DataDir()
	}
	prefs := shell.LoadDesktopPrefs(dataDir)
	a := &App{
		backend:  backend,
		initErr:  initErr,
		dataDir:  dataDir,
		closeCtl: shell.NewCloseController(prefs.CloseBehavior),
	}
	a.autoConnect.Store(prefs.AutoConnectEnabled())
	a.tray = newTrayController(
		trayCallbacks{OnShow: a.handleTrayShow, OnToggle: a.handleTrayToggle, OnExit: a.handleTrayExit},
		shell.EmptyTrayMenu(),
	)
	if backend != nil {
		if setter, ok := backend.(eventSinkSetter); ok {
			setter.SetEventSink(a.handleBackendEvent)
		}
	}
	return a
}

// handleBackendEvent 由真实后端的客户端事件循环调用（后台 goroutine）：
// 同步托盘菜单状态（TunnelSwitchState）、叠加本机关闭/自动连接偏好，再把事件推送给前端。
func (a *App) handleBackendEvent(ev DesktopEvent) {
	if ev.Type == eventTypeState {
		if st, ok := a.trayMenuState(); ok {
			a.tray.Update(st)
		}
		if ev.Boot != nil {
			ev.Boot.Preferences = a.overlayPreferences(ev.Boot.Preferences)
		}
	}
	a.emitDesktopEvent(ev)
}

// trayMenuState 优先采用客户端核心的 TunnelSwitchState（驱动文案/置灰）；不可用时回退到快照推导。
func (a *App) trayMenuState() (shell.TrayMenuState, bool) {
	if p, ok := a.backend.(trayMenuStateProvider); ok {
		return p.TrayMenuState()
	}
	return shell.TrayMenuState{}, false
}

func (a *App) context() context.Context {
	a.ctxMu.RLock()
	defer a.ctxMu.RUnlock()
	return a.ctx
}

func (a *App) ready() error {
	if a.initErr != nil {
		return fmt.Errorf("客户端初始化失败：%v", a.initErr)
	}
	if a.backend == nil {
		return errors.New("客户端后端未初始化")
	}
	return nil
}

// startup 在 Wails 启动时被调用：保存运行时上下文、启动 OS 关机监听、初始化托盘并应用首份菜单状态。
func (a *App) startup(ctx context.Context) {
	a.ctxMu.Lock()
	a.ctx = ctx
	a.ctxMu.Unlock()

	a.osGuard = startOSShutdownGuard(a.closeCtl.OnOSShutdown)

	// 启动自动连接：AutoConnect 偏好为 true 时调用客户端核心 StartEnabled（只启动已启用且非终态的网络；
	// 被踢、指纹变化、网络被删除等终态网络不会自动重连）。
	if a.autoConnect.Load() {
		if starter, ok := a.backend.(autoStarter); ok {
			starter.StartAutoConnect()
		}
	}

	a.mu.Lock()
	a.syncTrayLocked()
	a.mu.Unlock()

	// 启动原生托盘（左键单击/双击显示窗口；右键菜单：显示主窗口 / 开启或关闭所有隧道 / 退出 Game Link）。
	a.tray.Start()
}

// autoConnectEnabled 返回当前启动自动连接偏好（测试/诊断）。
func (a *App) autoConnectEnabled() bool { return a.autoConnect.Load() }

// shutdown 在应用真正退出时被调用：移除托盘图标、停止关机监听，并调用 Manager.Close 释放连接与监听。
// 仅隐藏到托盘不会触发 OnShutdown。
func (a *App) shutdown(_ context.Context) {
	if a.tray != nil {
		a.tray.Stop()
	}
	if a.osGuard != nil {
		a.osGuard.Stop()
	}
	a.mu.Lock()
	backend := a.backend
	a.mu.Unlock()
	if backend != nil {
		_ = backend.Close()
	}
}

// OnBeforeClose 是 Wails 的关闭拦截钩子（返回 true 阻止关闭）：
//   - 偏好“每次询问”：阻止本次关闭并通知前端弹询问框（默认焦点“最小化到托盘”、可勾选“不再询问”）；
//   - 偏好“最小化到托盘”：隐藏主窗口并阻止关闭，进程、连接与隧道继续运行；
//   - 偏好“直接退出” / 弹窗选择“关闭客户端” / 托盘“退出 Game Link”：放行真实退出；
//   - 操作系统关机/注销通知：一律放行，不弹窗、不隐藏。
func (a *App) OnBeforeClose(ctx context.Context) bool {
	a.ctxMu.Lock()
	if a.ctx == nil {
		a.ctx = ctx
	}
	c := a.ctx
	a.ctxMu.Unlock()

	switch a.closeCtl.HandleWindowClose() {
	case shell.DecisionAsk:
		runtime.EventsEmit(c, desktopEventName, DesktopEvent{Type: eventTypeClose})
		return true
	case shell.DecisionHideTray:
		runtime.WindowHide(c)
		return true
	default:
		return false
	}
}

// emitDesktopEvent 向后端推送事件（前端 window.runtime.EventsOn("gamelink:event")）。
func (a *App) emitDesktopEvent(ev DesktopEvent) {
	ctx := a.context()
	if ctx == nil {
		return
	}
	runtime.EventsEmit(ctx, desktopEventName, ev)
}

// preferencesLocked 返回叠加了本机关闭偏好/自动连接偏好的 Preferences（调用方必须持有 a.mu）。
func (a *App) preferencesLocked() Preferences {
	prefs := Preferences{}
	if a.backend != nil && a.initErr == nil {
		if boot, err := a.backend.GetBootstrap(); err == nil {
			prefs = boot.Preferences
		}
	}
	return a.overlayPreferences(prefs)
}

// syncTrayLocked 更新托盘菜单（文案“开启所有隧道/关闭所有隧道”与启用/置灰）：
// 真实后端使用 TunnelSwitchState；否则由快照推导。调用方必须持有 a.mu；后端不可用时不改变托盘状态。
func (a *App) syncTrayLocked() {
	if a.backend == nil || a.initErr != nil {
		return
	}
	if st, ok := a.trayMenuState(); ok {
		a.tray.Update(st)
		return
	}
	boot, err := a.backend.GetBootstrap()
	if err != nil {
		return
	}
	a.tray.Update(trayStateFromBootstrap(boot))
}

/* ------------------------------ 托盘回调 ------------------------------ */

// handleTrayShow 左键单击/双击图标或菜单“显示主窗口”：恢复（必要时取消最小化）并显示主窗口。
func (a *App) handleTrayShow() {
	ctx := a.context()
	if ctx == nil {
		return
	}
	if runtime.WindowIsMinimised(ctx) {
		runtime.WindowUnminimise(ctx)
	}
	runtime.WindowShow(ctx)
}

// handleTrayToggle 菜单“开启所有隧道/关闭所有隧道”：按协议 §5.9.13 语义调用客户端核心，
// 并把结果（最新快照 + 结果摘要）推送给前端；被锁/配额禁用/访客保留的隧道不会出现在 Targets 中。
func (a *App) handleTrayToggle() {
	_, _ = a.toggleAllTunnels(true)
}

// handleTrayExit 菜单“退出 Game Link”：直接真实退出，不二次确认。
// 先置位显式退出让 OnBeforeClose 放行，再经 Wails runtime.Quit 结束消息循环并触发 OnShutdown（→ Manager.Close）。
func (a *App) handleTrayExit() {
	a.closeCtl.RequestQuit()
	ctx := a.context()
	if ctx == nil {
		return
	}
	runtime.Quit(ctx)
}

func (a *App) toggleAllTunnels(trayInitiated bool) (TrayToggleResult, error) {
	a.mu.Lock()
	if err := a.ready(); err != nil {
		a.mu.Unlock()
		if trayInitiated {
			// 托盘点击没有前端调用方接收错误：通过 toast 事件告知用户。
			a.emitDesktopEvent(DesktopEvent{Type: eventTypeToast, Level: eventLevelError, Message: err.Error()})
		}
		return TrayToggleResult{}, err
	}
	res, err := a.backend.ToggleAllTunnels()
	var boot Bootstrap
	haveBoot := false
	if b, berr := a.backend.GetBootstrap(); berr == nil {
		boot = b
		boot.Preferences = a.overlayPreferences(boot.Preferences)
		haveBoot = true
	}
	if st, ok := a.trayMenuState(); ok {
		a.tray.Update(st)
	} else if haveBoot {
		a.tray.Update(trayStateFromBootstrap(boot))
	}
	a.mu.Unlock()

	if err != nil {
		if trayInitiated {
			a.emitDesktopEvent(DesktopEvent{Type: eventTypeToast, Level: eventLevelError, Message: err.Error()})
		}
		return TrayToggleResult{}, err
	}
	if res.Message == "" {
		res.Message = "托盘批量开关已完成"
	}
	if haveBoot {
		ev := DesktopEvent{Type: eventTypeState, Boot: &boot}
		if trayInitiated {
			// 托盘发起时前端没有本地 toast，由事件携带结果摘要。
			ev.Message = res.Message
		}
		a.emitDesktopEvent(ev)
	} else if trayInitiated {
		a.emitDesktopEvent(DesktopEvent{Type: eventTypeToast, Level: eventLevelInfo, Message: res.Message})
	}
	return res, nil
}

// ToggleAllTunnels 是托盘“开启所有隧道/关闭所有隧道”的同语义绑定（界面“模拟点击”/命令行诊断也可调用）。
func (a *App) ToggleAllTunnels() (TrayToggleResult, error) {
	return a.toggleAllTunnels(false)
}

/* ------------------------------ 资料与偏好 ------------------------------ */

// GetBootstrap 返回界面启动/刷新所需的完整状态快照（并同步托盘菜单状态）。
func (a *App) GetBootstrap() (Bootstrap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Bootstrap{}, err
	}
	boot, err := a.backend.GetBootstrap()
	if err != nil {
		return Bootstrap{}, err
	}
	boot.Preferences = a.overlayPreferences(boot.Preferences)
	if st, ok := a.trayMenuState(); ok {
		a.tray.Update(st)
	} else {
		a.tray.Update(trayStateFromBootstrap(boot))
	}
	return boot, nil
}

// UpdateProfile 更新全局昵称（trim、≤16 显示宽度、可清空），由客户端核心校验并同步到所有网络身份。
func (a *App) UpdateProfile(input UpdateProfileInput) (Preferences, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Preferences{}, err
	}
	prefs, err := a.backend.UpdateProfile(input)
	if err != nil {
		return Preferences{}, err
	}
	a.syncTrayLocked()
	return a.overlayPreferences(prefs), nil
}

// UpdatePreferences 更新本机偏好（启动时自动连接已启用的网络）。
// 该偏好属于桌面壳层：与关闭偏好一起原子持久化于数据目录 desktop.json（AutoConnect 字段）。
func (a *App) UpdatePreferences(input UpdatePreferencesInput) (Preferences, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Preferences{}, err
	}
	if input.AutoConnect != nil {
		next := boolValue(input.AutoConnect)
		prefs := shell.DesktopPrefs{
			Version:       shell.DesktopPrefsVersion,
			CloseBehavior: a.closeCtl.Behavior(),
			AutoConnect:   &next,
		}
		if err := shell.SaveDesktopPrefs(a.dataDir, prefs); err != nil {
			return Preferences{}, fmt.Errorf("保存本机偏好失败：%w", err)
		}
		a.autoConnect.Store(next)
	}
	return a.preferencesLocked(), nil
}

func boolValue(v *bool) bool { return v != nil && *v }

// SetCloseBehavior 更新“关闭主窗口时”的持久化偏好（ask / tray / quit）：先原子写入 desktop.json，再应用到状态机。
func (a *App) SetCloseBehavior(input SetCloseBehaviorInput) (Preferences, error) {
	behavior := shell.CloseBehavior(input.CloseBehavior)
	if !shell.ValidCloseBehavior(behavior) {
		return Preferences{}, errors.New("关闭行为选项无效（仅支持 ask / tray / quit）")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	auto := a.autoConnect.Load()
	if err := shell.SaveDesktopPrefs(a.dataDir, shell.DesktopPrefs{Version: shell.DesktopPrefsVersion, CloseBehavior: behavior, AutoConnect: &auto}); err != nil {
		return Preferences{}, fmt.Errorf("保存关闭偏好失败：%w", err)
	}
	if err := a.closeCtl.SetBehavior(behavior); err != nil {
		return Preferences{}, err
	}
	return a.preferencesLocked(), nil
}

// ResolveClose 应用关闭询问弹窗中的选择：
//   - remember=true：先把本次选择（tray→最小化到托盘；quit→直接退出）持久化为关闭偏好，再应用；
//   - action=tray：隐藏主窗口（runtime.WindowHide），进程、连接与隧道保持运行；
//   - action=quit：置位显式退出并调用 runtime.Quit → OnBeforeClose 放行 → OnShutdown → Manager.Close。
func (a *App) ResolveClose(input ResolveCloseInput) (Preferences, error) {
	action := shell.CloseAction(input.Action)
	if !shell.ValidCloseAction(action) {
		return Preferences{}, shell.ErrInvalidCloseAction
	}
	// 注意：不要在调用 runtime.Quit / WindowHide 时持有 a.mu。runtime.Quit 可能同步等待主线程退出，
	// 而退出流程会触发 OnShutdown → App.shutdown（需要 a.mu）；持锁调用可能与退出流程互相等待。
	a.mu.Lock()
	if input.Remember {
		next := shell.CloseTray
		if action == shell.ActionQuit {
			next = shell.CloseQuit
		}
		auto := a.autoConnect.Load()
		if err := shell.SaveDesktopPrefs(a.dataDir, shell.DesktopPrefs{Version: shell.DesktopPrefsVersion, CloseBehavior: next, AutoConnect: &auto}); err != nil {
			a.mu.Unlock()
			return Preferences{}, fmt.Errorf("保存关闭偏好失败：%w", err)
		}
	}
	decision, err := a.closeCtl.ResolveAsk(action, input.Remember)
	if err != nil {
		a.mu.Unlock()
		return Preferences{}, err
	}
	prefs := a.preferencesLocked()
	a.mu.Unlock()

	ctx := a.context()
	switch decision {
	case shell.DecisionHideTray:
		if ctx != nil {
			runtime.WindowHide(ctx)
		}
	case shell.DecisionAllowClose:
		if ctx != nil {
			runtime.Quit(ctx)
		}
	}
	return prefs, nil
}

/* ------------------------------ 网络 / 成员 / 邀请 / 隧道 ------------------------------ */

// withNetworkLocked 统一封装“加锁 → 就绪检查 → 后端动作 → 同步托盘”的 Network 返回型绑定。
func (a *App) withNetwork(fn func() (Network, error)) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	network, err := fn()
	if err != nil {
		return Network{}, err
	}
	a.syncTrayLocked()
	return network, nil
}

// CreateNetwork 使用已保存且已固定指纹的中继服务器创建持久化房主网络（并生成首枚邀请码）。
func (a *App) CreateNetwork(input CreateNetworkInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.CreateNetwork(input) })
}

// DeleteNetwork 显式永久删除房主网络（清除成员、隧道、邀请记录与指纹封禁）；仅房主可用。
func (a *App) DeleteNetwork(input DeleteNetworkInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	if err := a.backend.DeleteNetwork(input); err != nil {
		return err
	}
	a.syncTrayLocked()
	return nil
}

// SetNetworkEnabled 开启/断开一个网络连接；断开不会删除持久化网络或成员。
func (a *App) SetNetworkEnabled(input SetNetworkEnabledInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.SetNetworkEnabled(input) })
}

// ImportInvite 导入 GLI2 邀请码加入网络（新成员一律为访客）；旧版 GLI1 会被拒绝。
func (a *App) ImportInvite(input ImportInviteInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.ImportInvite(input) })
}

// SetMemberRole 按角色权限变更成员角色（房主：任意成员→2/3/4；管理员：仅玩家↔访客）。
func (a *App) SetMemberRole(input SetMemberRoleInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.SetMemberRole(input) })
}

// KickMember 移出成员：永久拉黑设备指纹、删除其全部隧道并作废其邀请。
func (a *App) KickMember(input KickMemberInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.KickMember(input) })
}

// CreateInvite 创建或替换自己唯一的 active 邀请码（房主/管理员可选时长；玩家固定 600 秒）。
func (a *App) CreateInvite(input CreateInviteInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.CreateInvite(input) })
}

// RevokeInvite 按可见/可撤销范围撤销一枚 active 邀请记录。
func (a *App) RevokeInvite(input RevokeInviteInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.RevokeInvite(input) })
}

// CreateTunnel 创建自己的隧道（访客禁止；玩家受每人 2 条配额与网络总上限约束；外部端口不得冲突）。
func (a *App) CreateTunnel(input CreateTunnelInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.CreateTunnel(input) })
}

// UpdateTunnel 修改自己隧道的参数（仅所有者且非访客保留；他人隧道不提供参数编辑）。
func (a *App) UpdateTunnel(input UpdateTunnelInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.UpdateTunnel(input) })
}

// SetTunnelEnabled 启用/停用自己的隧道（访客保留恒拒绝；被锁/配额禁用不可启用，仍可停用）。
func (a *App) SetTunnelEnabled(input SetTunnelEnabledInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.SetTunnelEnabled(input) })
}

// DeleteTunnel 删除隧道（所有者始终可删；房主任意；管理员仅玩家/访客隧道）。
func (a *App) DeleteTunnel(input DeleteTunnelInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.DeleteTunnel(input) })
}

// LockTunnel 对他人隧道施加禁用锁定（房主：管理员/玩家隧道→host 级；管理员：玩家隧道→admin 级）。
func (a *App) LockTunnel(input LockTunnelInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.LockTunnel(input) })
}

// UnlockTunnel 解除隧道锁定（房主可解两种级别；管理员仅可解 admin 级）。
func (a *App) UnlockTunnel(input UnlockTunnelInput) (Network, error) {
	return a.withNetwork(func() (Network, error) { return a.backend.UnlockTunnel(input) })
}

/* ------------------------------ 中继服务器 / 日志 ------------------------------ */

// SaveServer 新增或编辑中继服务器（地址、备注、建房密钥）；仅返回掩码与指纹状态。
func (a *App) SaveServer(input SaveServerInput) (ServerProfile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return ServerProfile{}, err
	}
	return a.backend.SaveServer(input)
}

// DeleteServer 删除未被任何房主网络使用的中继服务器配置。
func (a *App) DeleteServer(input DeleteServerInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.DeleteServer(input)
}

// ProbeServerFingerprint 对指定服务器执行仅握手的 TOFU 证书指纹探测（不发送任何凭据）。
func (a *App) ProbeServerFingerprint(input ProbeServerFingerprintInput) (FingerprintResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return FingerprintResult{}, err
	}
	return a.backend.ProbeServerFingerprint(input)
}

// ConfirmServerFingerprint 在用户核对后固定服务器证书指纹（之后指纹变化将被拒绝）。
func (a *App) ConfirmServerFingerprint(input ConfirmServerFingerprintInput) (ServerProfile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return ServerProfile{}, err
	}
	return a.backend.ConfirmServerFingerprint(input)
}

// ClearLogs 清空本机内存运行日志。
func (a *App) ClearLogs() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.ClearLogs()
}

// ResetDemoData 仅用于浏览器预览的 TS Mock；真实模式返回不支持错误。
func (a *App) ResetDemoData() (Bootstrap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Bootstrap{}, err
	}
	boot, err := a.backend.ResetDemoData()
	if err != nil {
		return Bootstrap{}, err
	}
	boot.Preferences = a.overlayPreferences(boot.Preferences)
	if st, ok := a.trayMenuState(); ok {
		a.tray.Update(st)
	} else {
		a.tray.Update(trayStateFromBootstrap(boot))
	}
	return boot, nil
}

// ClosePreferencesForTest 仅用于测试断言：返回当前持久化的关闭行为（不触发任何窗口行为）。
func (a *App) closeBehavior() shell.CloseBehavior { return a.closeCtl.Behavior() }
