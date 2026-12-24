//go:build windows

package main

import (
	"log"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// osShutdownGuard 监听 Windows 关机/注销通知（WM_QUERYENDSESSION / WM_ENDSESSION）。
//
// 为什么需要它：Wails v2 的 OnBeforeClose 对所有 WM_CLOSE 一视同仁；当偏好为“每次询问”或
// “最小化到托盘”时，如果系统关机/注销也去弹询问框或隐藏窗口，会阻断注销。这里用一个不可见的
// 顶层窗口接收关机广播，置位后 OnBeforeClose 直接放行（见 App.OnBeforeClose）。
type osShutdownGuard struct {
	mu       sync.Mutex
	hwnd     windows.Handle
	ending   func()
	stopOnce sync.Once
	done     chan struct{}
}

var (
	user32DLL              = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassExW   = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32DLL.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32DLL.NewProc("DefWindowProcW")
	procGetMessageW        = user32DLL.NewProc("GetMessageW")
	procTranslateMessage   = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW   = user32DLL.NewProc("DispatchMessageW")
	procPostMessageW       = user32DLL.NewProc("PostMessageW")
	procDestroyWindow      = user32DLL.NewProc("DestroyWindow")
	procUnregisterClassExW = user32DLL.NewProc("UnregisterClassExW")
	procGetModuleHandleW   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")

	shutdownGuardOnce sync.Once
	shutdownGuardCur  *osShutdownGuard
	shutdownWndProc   = windows.NewCallback(shutdownGuardWindowProc)
)

const (
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wsPopup           = 0x80000000
)

type wndClassExW struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       windows.Handle
	cursor     windows.Handle
	background windows.Handle
	menuName   *uint16
	className  *uint16
	iconSm     windows.Handle
}

type winMsg struct {
	hwnd    windows.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

func shutdownGuardWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	_ = lParam
	switch msg {
	case wmQueryEndSession:
		// 返回 TRUE(1)：同意本次关机/注销；同时通知关闭行为状态机放行窗口关闭。
		if g := shutdownGuardCur; g != nil && g.ending != nil {
			g.ending()
		}
		return 1
	case wmEndSession:
		if wParam != 0 && shutdownGuardCur != nil && shutdownGuardCur.ending != nil {
			shutdownGuardCur.ending()
		}
		return 0
	case wmClose:
		// 仅由 Stop() 主动触发的内部关闭：销毁隐藏窗口，结束消息循环。
		procDestroyWindow.Call(hwnd)
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}
}

// startOSShutdownGuard 创建不可见顶层窗口并在专用 OS 线程上处理关机广播。失败仅记录日志（不阻断启动）。
func startOSShutdownGuard(onEnding func()) *osShutdownGuard {
	g := &osShutdownGuard{ending: onEnding, done: make(chan struct{})}
	shutdownGuardOnce.Do(func() {
		shutdownGuardCur = g
		go g.run()
	})
	return g
}

func (g *osShutdownGuard) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(g.done)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	if hInstance == 0 {
		log.Printf("gamelink shutdown guard: GetModuleHandleW returned NULL")
		return
	}
	instance := windows.Handle(hInstance)
	className, err := windows.UTF16PtrFromString("GameLinkShutdownGuardV2")
	if err != nil {
		return
	}
	wc := wndClassExW{
		size:      uint32(unsafe.Sizeof(wndClassExW{})),
		wndProc:   shutdownWndProc,
		instance:  instance,
		className: className,
	}
	if r, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		log.Printf("gamelink shutdown guard: RegisterClassExW: %v", callErr)
		return
	}
	defer procUnregisterClassExW.Call(uintptr(unsafe.Pointer(className)), uintptr(instance))

	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		wsPopup, // 无 WS_VISIBLE：不可见的顶层窗口，仍可接收 WM_QUERYENDSESSION 广播
		0, 0, 0, 0,
		0, 0, uintptr(instance), 0,
	)
	if hwnd == 0 {
		log.Printf("gamelink shutdown guard: CreateWindowExW: %v", callErr)
		return
	}
	g.mu.Lock()
	g.hwnd = windows.Handle(hwnd)
	g.mu.Unlock()

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Stop 结束隐藏窗口的消息循环（进程退出时调用；可重复调用）。
func (g *osShutdownGuard) Stop() {
	if g == nil {
		return
	}
	g.stopOnce.Do(func() {
		g.mu.Lock()
		hwnd := g.hwnd
		g.mu.Unlock()
		if hwnd != 0 {
			procPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
		}
	})
}
