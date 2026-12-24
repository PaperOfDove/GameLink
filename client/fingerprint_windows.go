//go:build windows

package client

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"github.com/game-link/game-link/pkg/protocol"
)

// Windows 设备指纹采集（仅本文件读取原始标识；原始值不离开采集调用栈，只返回不可逆哈希）：
//   - MachineGuid：HKLM\SOFTWARE\Microsoft\Cryptography\MachineGuid（64 位视图，安装系统时生成、稳定）；
//   - SMBIOS/主板 UUID：GetSystemFirmwareTable('RSMB') 原始 SMBIOS Type 1 结构中的 UUID
//     （虚拟机/部分主板为全零或占位、不可读时该分量省略）；
//   - 系统卷序列号：仅当前两个分量都不可得时的兜底（GetVolumeInformationW(SystemDrive)）。
//
// 最终：protocol.HashDeviceFingerprint("windows/machine-guid:<guid>", "windows/smbios-uuid:<uuid>")。
// 任一可用分量缺失都会改变哈希（因此可能被判为“设备指纹已变化”），这是按硬件/系统标识绑定的预期语义：
// 重装系统、更换主板/系统盘会形成新设备身份，旧成员记录留给管理员/房主踢出；升级/重启不影响。
func collectDeviceFingerprint() (protocol.DeviceFingerprintHash, error) {
	mg := readMachineGUID()
	su := readSMBIOSUUID()
	vs := ""
	if mg == "" && su == "" {
		vs = readVolumeSerial()
	}
	h, err := windowsFingerprintHash(mg, su, vs)
	if err != nil {
		return protocol.DeviceFingerprintHash{}, fmt.Errorf("client: collect windows device fingerprint: %w", err)
	}
	if h.IsZero() {
		return protocol.DeviceFingerprintHash{}, errors.New("client: empty device fingerprint")
	}
	return h, nil
}

var (
	modKernel32FP         = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemFirmware = modKernel32FP.NewProc("GetSystemFirmwareTable")
	procGetVolumeInfo     = modKernel32FP.NewProc("GetVolumeInformationW")
)

// readMachineGUID 读取 MachineGuid（失败返回空串；原始值仅在局部变量中）。
func readMachineGUID() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("MachineGuid")
	if err != nil {
		return ""
	}
	return v
}

// readSMBIOSUUID 通过 GetSystemFirmwareTable('RSMB', 0) 读取原始 SMBIOS 表并解析 Type 1 UUID。
func readSMBIOSUUID() string {
	const providerRSMB = 0x52534D42 // 'RSMB' (Raw SMBIOS)
	size, _, _ := procGetSystemFirmware.Call(uintptr(providerRSMB), 0, 0, 0)
	if size == 0 {
		return ""
	}
	buf := make([]byte, int(size)+64)
	n, _, _ := procGetSystemFirmware.Call(uintptr(providerRSMB), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) > len(buf) {
		return ""
	}
	return parseSMBIOSUUID(buf[:n])
}

// readVolumeSerial 读取系统盘卷序列号（兜底分量；失败返回空串）。
func readVolumeSerial() string {
	root := os.Getenv("SystemDrive")
	if root == "" {
		root = "C:"
	}
	root += `\`
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return ""
	}
	var serial uint32
	r1, _, _ := procGetVolumeInfo.Call(uintptr(unsafe.Pointer(p)), 0, 0, 0, uintptr(unsafe.Pointer(&serial)), 0, 0, 0)
	if r1 == 0 {
		return ""
	}
	return fmt.Sprintf("%08x", serial)
}

// collectDeviceName 自动读取 Windows 计算机名（ActiveComputerName → ComputerName → os.Hostname）。
// 返回值未清洗；Manager 会调用 sanitizeDeviceName，失败时回退持久化的 Windows-PC-xxxx。
func collectDeviceName() string {
	for _, path := range []string{
		`SYSTEM\CurrentControlSet\Control\ComputerName\ActiveComputerName`,
		`SYSTEM\CurrentControlSet\Control\ComputerName\ComputerName`,
	} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, verr := k.GetStringValue("ComputerName")
		k.Close()
		if verr == nil && v != "" {
			return v
		}
	}
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}
