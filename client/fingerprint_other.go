//go:build !windows

package client

import (
	"os"
	"runtime"

	"github.com/game-link/game-link/pkg/protocol"
)

// 非 Windows 平台没有 MachineGuid/SMBIOS 采集：提供**仅测试用**的确定性合成回退。
// 它不是硬件指纹：由运行平台 + 主机名合成后调用同一 protocol.HashDeviceFingerprint 函数，
// 仅用于在 Linux/macOS 自动化测试中走通指纹绑定/指纹变化失效流程；生产客户端只支持 Windows。
func collectDeviceFingerprint() (protocol.DeviceFingerprintHash, error) {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown-host"
	}
	h := protocol.HashDeviceFingerprint(fpLabelNonWindows+runtime.GOOS+":", sanitizeDeviceName(host))
	return h, nil
}

// collectDeviceName 返回主机名；Manager 清洗失败时回退持久化的 Windows-PC-xxxx。
func collectDeviceName() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}
