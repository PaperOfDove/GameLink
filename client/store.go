package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

const (
	clientConfigFileName = "config.json"
	localStateFileName   = "state.json"
	localStateVersion    = 1
)

// ErrSecretsUnavailable 表示本机密钥存储无法读取（例如 DPAPI 解密失败或文件损坏）。
var ErrSecretsUnavailable = errors.New("client: secret store unavailable")

// secretCodec 是平台相关的敏感字段加解密后端：Windows 为 DPAPI，其他平台为仅测试用的文件回退。
type secretCodec interface {
	Name() string     // 后端名称："dpapi" | "file-test-fallback"
	FileName() string // 敏感文件在数据目录内的文件名
	Encrypt(plain []byte) ([]byte, error)
	Decrypt(blob []byte) ([]byte, error)
}

// DefaultDataDir 返回默认数据目录：
//   - Windows：%APPDATA%\GameLink
//   - 其他系统：$XDG_CONFIG_HOME/game-link（缺省 ~/.config/game-link）
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return "", fmt.Errorf("client: cannot determine user config directory: %w", err)
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(base, "GameLink"), nil
	}
	return filepath.Join(base, "game-link"), nil
}

// networkFlags 是客户端本地为单个网络保存的非敏感运行标志（持久化以跨进程生效）。
type networkFlags struct {
	// Removed 表示设备已被踢出/吊销：停止自动重连，需重新导入房主更换后的邀请码。
	Removed       bool   `json:"removed,omitempty"`
	RemovedReason string `json:"removed_reason,omitempty"` // KICKED | DEVICE_REVOKED
	// NeedsInvite 表示邀请码已过期/失效（针对尚未加入成功的设备）：需新邀请码。
	NeedsInvite       bool   `json:"needs_invite,omitempty"`
	NeedsInviteReason string `json:"needs_invite_reason,omitempty"` // INVITE_EXPIRED | INVITE_INVALID
	// RoomClosed 表示房间已被房主关闭：停止自动重连，需新邀请码。
	RoomClosed   bool   `json:"room_closed,omitempty"`
	ClosedReason string `json:"closed_reason,omitempty"`
}

type localState struct {
	Version  int                      `json:"version"`
	Networks map[string]*networkFlags `json:"networks,omitempty"`
}

func (s *localState) normalize() {
	if s.Version == 0 {
		s.Version = localStateVersion
	}
	if s.Networks == nil {
		s.Networks = map[string]*networkFlags{}
	}
}

func (s *localState) flagged(nid string) bool {
	f := s.Networks[nid]
	return f != nil && (f.Removed || f.NeedsInvite || f.RoomClosed)
}

func (s *localState) clear(nid string) {
	delete(s.Networks, nid)
}

// localStore 负责数据目录内三类文件的读写：非敏感配置、加密敏感字段、本地状态。
type localStore struct {
	dir     string
	codec   secretCodec
	mu      sync.Mutex // 串行化文件读写
	secrets string     // 敏感文件路径
}

func openLocalStore(dir string) (*localStore, error) {
	if dir == "" {
		return nil, fmt.Errorf("client: empty data dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("client: create data dir: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("client: stat data dir: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("client: data dir %q is not a directory", dir)
	}
	codec, err := platformSecretCodec()
	if err != nil {
		return nil, fmt.Errorf("client: init secret store: %w", err)
	}
	return &localStore{dir: dir, codec: codec, secrets: filepath.Join(dir, codec.FileName())}, nil
}

// Dir 返回数据目录。
func (s *localStore) Dir() string { return s.dir }

// SecretStoreName 返回敏感字段存储后端名称："dpapi"（Windows）或 "file-test-fallback"（非 Windows 测试回退）。
func (s *localStore) SecretStoreName() string { return s.codec.Name() }

func (s *localStore) configPath() string { return filepath.Join(s.dir, clientConfigFileName) }
func (s *localStore) statePath() string  { return filepath.Join(s.dir, localStateFileName) }

// atomicWriteFile 写入临时文件后 rename 覆盖目标，避免半写状态。
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	cleanup = false
	return nil
}

func cloneConfig(c config.ClientConfig) config.ClientConfig {
	out := config.ClientConfig{Version: c.Version, Hosts: make([]config.HostProfile, len(c.Hosts)), Networks: make([]config.NetworkProfile, len(c.Networks))}
	copy(out.Hosts, c.Hosts)
	for i := range c.Networks {
		out.Networks[i] = cloneNetwork(c.Networks[i])
	}
	return out
}

func cloneNetwork(n config.NetworkProfile) config.NetworkProfile {
	out := n
	if n.Services != nil {
		out.Services = make([]config.ServiceProfile, len(n.Services))
		copy(out.Services, n.Services)
	}
	if n.Invite != nil {
		inv := *n.Invite
		out.Invite = &inv
	}
	return out
}

func cloneSecrets(s config.ClientSecrets) config.ClientSecrets {
	out := config.ClientSecrets{}
	if s.HostKeys != nil {
		out.HostKeys = make(map[string]string, len(s.HostKeys))
		for k, v := range s.HostKeys {
			out.HostKeys[k] = v
		}
	}
	if s.InviteKeys != nil {
		out.InviteKeys = make(map[string]protocol.InviteKey, len(s.InviteKeys))
		for k, v := range s.InviteKeys {
			out.InviteKeys[k] = v
		}
	}
	if s.DeviceSeeds != nil {
		out.DeviceSeeds = make(map[string]protocol.DeviceSeed, len(s.DeviceSeeds))
		for k, v := range s.DeviceSeeds {
			out.DeviceSeeds[k] = v
		}
	}
	return out
}

func cloneFlags(f *networkFlags) *networkFlags {
	if f == nil {
		return nil
	}
	out := *f
	return &out
}

// loadConfig 读取并校验非敏感配置；文件不存在时返回默认空配置。
func (s *localStore) loadConfig() (config.ClientConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return config.DefaultClientConfig(), nil
		}
		return config.ClientConfig{}, fmt.Errorf("client: read config: %w", err)
	}
	var cfg config.ClientConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return config.ClientConfig{}, fmt.Errorf("client: parse config: %w", err)
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return config.ClientConfig{}, fmt.Errorf("client: invalid config: %w", err)
	}
	return cfg, nil
}

func (s *localStore) saveConfig(cfg config.ClientConfig, now time.Time) error {
	cfg.Version = config.ConfigVersion
	if cfg.Networks == nil {
		cfg.Networks = []config.NetworkProfile{}
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("client: refuse to save invalid config: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("client: encode config: %w", err)
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicWriteFile(s.configPath(), data, 0o600); err != nil {
		return fmt.Errorf("client: save config: %w", err)
	}
	return nil
}

// loadSecrets 读取并解密敏感字段；文件不存在时返回空集合。
func (s *localStore) loadSecrets() (config.ClientSecrets, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	blob, err := os.ReadFile(s.secrets)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return config.ClientSecrets{}, nil
		}
		return config.ClientSecrets{}, fmt.Errorf("%w: read secret store: %v", ErrSecretsUnavailable, err)
	}
	plain, err := s.codec.Decrypt(blob)
	if err != nil {
		return config.ClientSecrets{}, fmt.Errorf("%w: %v", ErrSecretsUnavailable, err)
	}
	var sec config.ClientSecrets
	if err := json.Unmarshal(plain, &sec); err != nil {
		return config.ClientSecrets{}, fmt.Errorf("%w: parse secret payload: %v", ErrSecretsUnavailable, err)
	}
	return sec, nil
}

func (s *localStore) saveSecrets(sec config.ClientSecrets) error {
	plain, err := json.Marshal(sec)
	if err != nil {
		return fmt.Errorf("client: encode secrets: %w", err)
	}
	blob, err := s.codec.Encrypt(plain)
	if err != nil {
		return fmt.Errorf("client: encrypt secrets: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicWriteFile(s.secrets, blob, 0o600); err != nil {
		return fmt.Errorf("client: save secrets: %w", err)
	}
	return nil
}

// secretsFileExists 报告敏感字段文件是否已存在（用于测试与诊断，不读取内容）。
func (s *localStore) secretsFileExists() bool {
	_, err := os.Stat(s.secrets)
	return err == nil
}

func (s *localStore) loadState() (localState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.statePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return localState{Version: localStateVersion, Networks: map[string]*networkFlags{}}, nil
		}
		return localState{}, fmt.Errorf("client: read local state: %w", err)
	}
	var st localState
	if err := json.Unmarshal(raw, &st); err != nil {
		return localState{}, fmt.Errorf("client: parse local state: %w", err)
	}
	st.normalize()
	return st, nil
}

func (s *localStore) saveState(st localState) error {
	st.normalize()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("client: encode local state: %w", err)
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicWriteFile(s.statePath(), data, 0o600); err != nil {
		return fmt.Errorf("client: save local state: %w", err)
	}
	return nil
}
