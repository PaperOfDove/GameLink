package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	// DesktopPrefsVersion 是本机偏好文件（desktop.json）的版本；旧版 v1 文件（无关闭偏好字段）可兼容读取。
	DesktopPrefsVersion = 1
	// DesktopPrefsFileName 是本机偏好文件名，位于客户端数据目录（%APPDATA%\GameLink 或 GAMELINK_DATA_DIR）。
	DesktopPrefsFileName = "desktop.json"
)

// DesktopPrefs 是桌面外壳自己持久化的本机偏好（不含任何密钥/令牌/服务器地址）。
//   - CloseBehavior：关闭主窗口行为（每次询问 / 最小化到托盘 / 直接退出）；
//   - AutoConnect：启动时是否自动连接已启用的网络（nil 或缺省 = 默认 true；客户端核心本身不持久化该偏好）。
//
// 全局昵称、设备名、各网络 Enabled 状态等由客户端核心配置/密钥存储负责，不写入本文件。
type DesktopPrefs struct {
	Version       int           `json:"version"`
	CloseBehavior CloseBehavior `json:"closeBehavior"`
	AutoConnect   *bool         `json:"autoConnect,omitempty"`
}

// DefaultDesktopPrefs 返回默认偏好：每次询问、启动时自动连接已启用的网络。
func DefaultDesktopPrefs() DesktopPrefs {
	return DesktopPrefs{Version: DesktopPrefsVersion, CloseBehavior: CloseAsk}
}

// AutoConnectEnabled 报告是否在启动后自动开始已启用且非终态的网络（缺省 true）。
func (p DesktopPrefs) AutoConnectEnabled() bool {
	return p.AutoConnect == nil || *p.AutoConnect
}

// Normalize 把缺失/未知字段恢复为默认值（版本号归一、未知关闭偏好 → 每次询问）。
func (p DesktopPrefs) Normalize() DesktopPrefs {
	p.Version = DesktopPrefsVersion
	p.CloseBehavior = NormalizeCloseBehavior(p.CloseBehavior)
	return p
}

func desktopPrefsPath(dataDir string) string {
	return filepath.Join(dataDir, DesktopPrefsFileName)
}

// LoadDesktopPrefs 读取数据目录下的 desktop.json：
//   - 文件缺失、损坏、版本不符 → 返回默认偏好（每次询问），不覆盖原文件；
//   - 旧版 v1 文件缺少 closeBehavior → 以默认“每次询问”补齐；
//   - 关闭偏好值非法 → 归一为“每次询问”。
func LoadDesktopPrefs(dataDir string) DesktopPrefs {
	prefs := DefaultDesktopPrefs()
	if dataDir == "" {
		return prefs
	}
	data, err := os.ReadFile(desktopPrefsPath(dataDir))
	if err != nil {
		return prefs
	}
	var loaded DesktopPrefs
	if err := json.Unmarshal(data, &loaded); err != nil {
		return prefs
	}
	if loaded.Version != DesktopPrefsVersion {
		return prefs
	}
	return loaded.Normalize()
}

// SaveDesktopPrefs 原子写入 desktop.json（同目录临时文件 + Sync + rename，权限 0600）。
// 仅写入 version 与 closeBehavior；不保存任何敏感信息。
func SaveDesktopPrefs(dataDir string, prefs DesktopPrefs) error {
	if dataDir == "" {
		return os.ErrInvalid
	}
	normalized := prefs.Normalize()
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	target := desktopPrefsPath(dataDir)
	tmp, err := os.CreateTemp(dataDir, ".desktop-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
