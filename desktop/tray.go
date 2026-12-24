package main

import (
	"sync"

	"github.com/game-link/game-link/desktop/shell"
)

// trayCallbacks 是托盘动作回调。它们由后台 goroutine 调用：
//   - OnShow：左键单击/双击图标或菜单“显示主窗口” → 恢复并显示主窗口；
//   - OnToggle：菜单“开启所有隧道/关闭所有隧道” → 仅操作自己创建的非访客保留隧道（shell.BuildTrayMenu 的 Targets 语义）；
//   - OnExit：菜单“退出 Game Link” → 直接真实退出，不二次确认。
type trayCallbacks struct {
	OnShow   func()
	OnToggle func()
	OnExit   func()
}

// trayController 是平台无关的托盘控制层：保存最新菜单状态，并在平台托盘就绪后应用。
// 平台相关实现位于 tray_windows.go（energye/systray，纯 Go Win32 通知区图标）与 tray_other.go（空实现）。
type trayController struct {
	mu      sync.Mutex
	cbs     trayCallbacks
	state   shell.TrayMenuState
	apply   func(shell.TrayMenuState)
	ready   bool
	started sync.Once
	stopped sync.Once
}

func newTrayController(cbs trayCallbacks, initial shell.TrayMenuState) *trayController {
	return &trayController{cbs: cbs, state: initial}
}

func (t *trayController) callbacks() trayCallbacks {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cbs
}

// Start 启动原生托盘图标与消息循环（只启动一次）。
func (t *trayController) Start() {
	t.started.Do(func() { startPlatformTray(t) })
}

// Stop 移除托盘图标并退出托盘消息循环（只执行一次；应用退出时调用）。
func (t *trayController) Stop() {
	t.stopped.Do(func() { stopPlatformTray(t) })
}

// Update 更新菜单状态：文案（开启/关闭所有隧道）与启用/置灰；平台托盘尚未就绪时只缓存。
func (t *trayController) Update(state shell.TrayMenuState) {
	t.mu.Lock()
	t.state = state
	apply := t.apply
	ready := t.ready
	t.mu.Unlock()
	if ready && apply != nil {
		apply(state)
	}
}

// State 返回最近一次设置的菜单状态（用于诊断与测试）。
func (t *trayController) State() shell.TrayMenuState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// markReady 由平台托盘在图标与菜单创建完成后调用：记录应用函数并立即应用缓存的最新状态。
func (t *trayController) markReady(apply func(shell.TrayMenuState)) {
	t.mu.Lock()
	t.apply = apply
	t.ready = true
	state := t.state
	t.mu.Unlock()
	if apply != nil {
		apply(state)
	}
}

// trayStateFromBootstrap 把后端快照映射为托盘菜单状态：
// 对每个网络，按“我在本网络的角色”判断隧道是否为自己创建；访客（或 guest_retained）不参与启停。
func trayStateFromBootstrap(boot Bootstrap) shell.TrayMenuState {
	tunnels := make([]shell.TrayTunnel, 0)
	for _, network := range boot.Networks {
		for _, tunnel := range network.Tunnels {
			own := false
			if network.Role == roleHost {
				own = tunnel.OwnerType == ownerTypeHost
			} else {
				own = tunnel.OwnerType == ownerTypeMember && network.MyMemberID != "" && tunnel.OwnerID == network.MyMemberID
			}
			tunnels = append(tunnels, shell.TrayTunnel{
				NetworkID:     network.ID,
				ServiceID:     tunnel.ServiceID,
				Name:          tunnel.Name,
				Own:           own,
				GuestRetained: tunnel.GuestRetained || network.Role == roleGuest,
				Enabled:       tunnel.Enabled,
				Locked:        tunnel.Lock != nil,
				QuotaDisabled: tunnel.QuotaDisabled,
			})
		}
	}
	return shell.BuildTrayMenu(tunnels)
}

// 与 pkg/protocol 的角色/所有者常量保持一致（避免桌面壳阶段依赖尚未迁移的包）。
const (
	roleHost         = 1
	roleAdmin        = 2
	rolePlayer       = 3
	roleGuest        = 4
	ownerTypeHost    = "host"
	ownerTypeMember  = "member"
	closeActionTray  = "tray"
	closeActionQuit  = "quit"
	eventTypeState   = "state-changed"
	eventTypeClose   = "close-requested"
	eventTypeToast   = "toast"
	eventLevelError  = "error"
	eventLevelInfo   = "info"
	trayNameGameLink = "Game Link · 鸽链"
)
