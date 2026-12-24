//go:build windows

package main

import (
	_ "embed"
	"log"
	"sync"

	"github.com/energye/systray"
	"github.com/game-link/game-link/desktop/shell"
)

// 使用构建时由 Wails 生成的同款应用图标作为托盘图标（.ico 内嵌进单 exe，无需额外资源文件；
// energye/systray 在 Windows 上会按图标内容哈希在系统临时目录缓存一份 .ico 供 LoadImage 使用）。
//
//go:embed build/windows/icon.ico
var trayIconICO []byte

var winTray struct {
	mu         sync.Mutex
	controller *trayController
	show       *systray.MenuItem
	toggle     *systray.MenuItem
	exit       *systray.MenuItem
	started    bool
}

// startPlatformTray 启动 Windows 原生系统托盘（energye/systray：纯 Go syscall 实现 Win32 通知区图标，
// 不依赖 cgo / GTK / 额外运行时，随 Wails 单 exe 一同编译）。
func startPlatformTray(t *trayController) {
	winTray.mu.Lock()
	winTray.controller = t
	winTray.started = true
	winTray.mu.Unlock()

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("gamelink tray: panic in tray loop: %v", r)
			}
		}()
		// systray.Run 阻塞运行通知区窗口的消息循环；onReady 在独立 goroutine 中回调。
		systray.Run(func() {
			systray.SetIcon(trayIconICO)
			systray.SetTooltip(trayNameGameLink)

			show := systray.AddMenuItem(shell.TrayLabelShow, "恢复显示 Game Link 主窗口")
			toggle := systray.AddMenuItem(shell.TrayLabelEnableAll, "开启或关闭你创建的全部自有隧道（不会绕过锁定/配额/访客保留）")
			systray.AddSeparator()
			exit := systray.AddMenuItem(shell.TrayLabelExit, "退出 Game Link（断开全部连接并停止本地转发，不二次确认）")

			winTray.mu.Lock()
			winTray.show = show
			winTray.toggle = toggle
			winTray.exit = exit
			winTray.mu.Unlock()

			show.Click(func() {
				if fn := t.callbacks().OnShow; fn != nil {
					go fn()
				}
			})
			toggle.Click(func() {
				if fn := t.callbacks().OnToggle; fn != nil {
					go fn()
				}
			})
			exit.Click(func() {
				if fn := t.callbacks().OnExit; fn != nil {
					go fn()
				}
			})
			// 左键单击 / 双击托盘图标：恢复显示主窗口。右键仍由库默认弹出原生菜单。
			systray.SetOnClick(func(systray.IMenu) {
				if fn := t.callbacks().OnShow; fn != nil {
					go fn()
				}
			})
			systray.SetOnDClick(func(systray.IMenu) {
				if fn := t.callbacks().OnShow; fn != nil {
					go fn()
				}
			})
			// 图标与菜单已创建：应用缓存的最新菜单状态（可能早于托盘就绪由启动流程设置）。
			t.markReady(applyWindowsTrayMenu)
		}, func() {
			// onExit：通知区图标已移除（应用正在退出或系统注销）。无需额外清理。
		})
	}()
}

// applyWindowsTrayMenu 把动态菜单状态应用到原生菜单项：
//   - 标题“开启所有隧道 / 关闭所有隧道”随快照实时切换；
//   - 没有可切换目标（无自有非保留隧道 / 全部被锁或配额禁用）时禁用菜单项。
func applyWindowsTrayMenu(state shell.TrayMenuState) {
	winTray.mu.Lock()
	show := winTray.show
	toggle := winTray.toggle
	exit := winTray.exit
	winTray.mu.Unlock()
	if show == nil || toggle == nil || exit == nil {
		return
	}
	if state.ShowWindowLabel != "" {
		show.SetTitle(state.ShowWindowLabel)
	}
	if state.ExitLabel != "" {
		exit.SetTitle(state.ExitLabel)
	}
	label := state.ToggleLabel
	if label == "" {
		label = shell.TrayLabelEnableAll
	}
	toggle.SetTitle(label)
	if state.ToggleEnabled {
		toggle.Enable()
	} else {
		toggle.Disable()
	}
}

// stopPlatformTray 退出通知区消息循环并移除图标（systray.Quit 内部 PostMessage WM_CLOSE 到托盘窗口）。
func stopPlatformTray(_ *trayController) {
	winTray.mu.Lock()
	started := winTray.started
	winTray.mu.Unlock()
	if !started {
		return
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("gamelink tray: panic while stopping tray: %v", r)
			}
		}()
		systray.Quit()
	}()
}
