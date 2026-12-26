//go:build windows

package main

// vlan_runtime_windows.go：Windows 真实 helper 运行时（注册表登记读取、当前用户 SID、UAC runas 提权调用、
// overlapped 命名管道客户端）。真实 UAC/SCM/Wintun 行为在本机自动化中未实跑（NOT RUN），测试通过 fake runtime 覆盖编排。

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/game-link/game-link/pkg/extmanifest"
	"github.com/game-link/game-link/pkg/protocol"
)

const helperRegPath = `SOFTWARE\GameLink\VlanHelper`

type windowsHelperRuntime struct{}

func newPlatformHelperRuntime() helperRuntime { return windowsHelperRuntime{} }

func (windowsHelperRuntime) Supported() bool { return true }

func (windowsHelperRuntime) InstallInfo() (helperInstallInfo, error) {
	var info helperInstallInfo
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, helperRegPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return info, nil
		}
		return info, err
	}
	defer key.Close()
	ver, _, verr := key.GetStringValue("InstalledVersion")
	dir, _, _ := key.GetStringValue("InstallDir")
	if verr != nil {
		if errors.Is(verr, registry.ErrNotExist) {
			return info, nil
		}
		return info, verr
	}
	if strings.TrimSpace(ver) == "" {
		return info, nil
	}
	info.ServiceInstalled = true
	info.InstalledVersion = ver
	info.InstallDir = dir
	return info, nil
}

func (windowsHelperRuntime) CurrentUserSID() (string, error) {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer tok.Close()
	user, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	if user.User.Sid == nil {
		return "", errors.New("无法读取当前用户 SID")
	}
	return user.User.Sid.String(), nil
}

// ShellExecuteExW 所需的参数结构（与 Windows SDK SHELLEXECUTEINFOW 布局一致，amd64）。
type shellExecuteInfoW struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     uintptr
}

var (
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swHide                = 0
)

// runElevated 以 UAC（runas）提权启动 helper 子命令并等待退出，返回退出码；用户取消 UAC 返回明确错误。
func runElevated(ctx context.Context, helperExe, args string) (uint32, error) {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(helperExe)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return 0, err
	}
	var sei shellExecuteInfoW
	sei.cbSize = uint32(unsafe.Sizeof(sei))
	sei.fMask = seeMaskNoCloseProcess | seeMaskNoAsync
	sei.lpVerb = verb
	sei.lpFile = file
	sei.lpParameters = params
	sei.nShow = swHide
	r1, _, e1 := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if errors.Is(e1, windows.ERROR_CANCELLED) || e1 == windows.Errno(1223) {
			return 0, errors.New("用户取消了管理员授权（UAC）")
		}
		if e1 == nil || e1 == windows.Errno(0) {
			return 0, errors.New("无法启动管理员授权（UAC）")
		}
		return 0, fmt.Errorf("无法启动管理员授权（UAC）：%v", e1)
	}
	if sei.hProcess == 0 {
		return 0, errors.New("管理员授权进程未返回句柄，无法确认执行结果")
	}
	procHandle := windows.Handle(sei.hProcess)
	defer windows.CloseHandle(procHandle)
	for {
		ev, werr := windows.WaitForSingleObject(procHandle, 200)
		if werr != nil {
			return 0, fmt.Errorf("等待提权进程失败：%v", werr)
		}
		if ev == windows.WAIT_OBJECT_0 {
			break
		}
		if ev == windows.WAIT_FAILED {
			return 0, errors.New("等待提权进程失败")
		}
		select {
		case <-ctx.Done():
			return 0, fmt.Errorf("等待管理员授权或 helper 执行超时：%v", ctx.Err())
		default:
		}
	}
	var code uint32
	if err := windows.GetExitCodeProcess(procHandle, &code); err != nil {
		return 0, fmt.Errorf("读取提权进程退出码失败：%v", err)
	}
	return code, nil
}

func (windowsHelperRuntime) ElevateInstall(ctx context.Context, helperExePath, userSID string) error {
	if strings.TrimSpace(userSID) == "" || !strings.HasPrefix(userSID, "S-1-") {
		return errors.New("当前用户 SID 非法，拒绝安装服务")
	}
	args := "install --user-sid " + userSID
	code, err := runElevated(ctx, helperExePath, args)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("虚拟局域网服务安装/更新未完成（helper install 退出码 %d）", code)
	}
	return nil
}

func (windowsHelperRuntime) ElevateUninstall(ctx context.Context, helperExePath string) error {
	code, err := runElevated(ctx, helperExePath, "uninstall")
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("虚拟局域网服务卸载未完成（helper uninstall 退出码 %d）", code)
	}
	return nil
}

func (windowsHelperRuntime) Dial(ctx context.Context) (io.ReadWriteCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := windows.UTF16PtrFromString(protocol.VLANIPCPipeName)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(path,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		switch {
		case errors.Is(err, windows.ERROR_FILE_NOT_FOUND):
			return nil, fmt.Errorf("虚拟局域网服务未运行（找不到命名管道 %s）", protocol.VLANIPCPipeName)
		case errors.Is(err, windows.ERROR_PIPE_BUSY):
			return nil, errors.New("虚拟局域网服务忙，请稍后重试")
		case errors.Is(err, windows.ERROR_ACCESS_DENIED):
			return nil, errors.New("访问虚拟局域网服务被拒绝（当前用户未获授权，请启用或修复服务）")
		default:
			return nil, err
		}
	}
	return &winPipeStream{handle: h}, nil
}

// winPipeStream 是 overlapped 命名管道字节流（并发读/写各由独立 goroutine 调用，Close 可取消阻塞 I/O）。
type winPipeStream struct {
	handle    windows.Handle
	closeOnce sync.Once
	closeErr  error
}

func (p *winPipeStream) Close() error {
	p.closeOnce.Do(func() {
		_ = windows.CancelIoEx(p.handle, nil)
		p.closeErr = windows.CloseHandle(p.handle)
	})
	return p.closeErr
}

func isPipeClosedErr(err error) bool {
	return errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED) ||
		errors.Is(err, windows.ERROR_OPERATION_ABORTED) || errors.Is(err, windows.ERROR_INVALID_HANDLE) ||
		errors.Is(err, windows.ERROR_NO_DATA)
}

func (p *winPipeStream) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	var ov windows.Overlapped
	ov.HEvent = ev
	var n uint32
	err = windows.ReadFile(p.handle, b, &n, &ov)
	if err == windows.ERROR_IO_PENDING {
		if _, werr := windows.WaitForSingleObject(ev, windows.INFINITE); werr != nil {
			return 0, werr
		}
		err = windows.GetOverlappedResult(p.handle, &ov, &n, false)
	}
	if err != nil {
		if isPipeClosedErr(err) {
			return 0, io.EOF
		}
		return 0, err
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

func (p *winPipeStream) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	var ov windows.Overlapped
	ov.HEvent = ev
	var n uint32
	err = windows.WriteFile(p.handle, b, &n, &ov)
	if err == windows.ERROR_IO_PENDING {
		if _, werr := windows.WaitForSingleObject(ev, windows.INFINITE); werr != nil {
			return 0, werr
		}
		err = windows.GetOverlappedResult(p.handle, &ov, &n, false)
	}
	if err != nil {
		if isPipeClosedErr(err) {
			return int(n), io.ErrClosedPipe
		}
		return int(n), err
	}
	if int(n) < len(b) {
		return int(n), io.ErrShortWrite
	}
	return int(n), nil
}

// 编译期确保常量来自共享契约。
var _ = extmanifest.VLANServiceName
