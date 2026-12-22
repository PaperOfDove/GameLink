package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// NetworkRole 是网络档案在本机的角色。
type NetworkRole string

const (
	// RoleHost：本机是房主（持有建房密钥，声明服务、生成邀请码）。
	RoleHost NetworkRole = NetworkRole(protocol.RoleHost)
	// RoleMember：本机是成员（导入邀请码加入，只访问房主声明的服务）。
	RoleMember NetworkRole = NetworkRole(protocol.RoleMember)
)

// ClientConfig 是客户端非敏感配置模型（JSON）。
// 敏感字段（建房密钥、邀请密钥、设备种子）不得写入本结构，见 ClientSecrets。
type ClientConfig struct {
	Version int `json:"version"`
	// Hosts 是房主可管理的服务器列表（服务器地址 + 首次连接后固定的证书指纹）。
	Hosts []HostProfile `json:"hosts,omitempty"`
	// Networks 是本机保存的全部网络档案（房主创建的与成员导入的）。
	Networks []NetworkProfile `json:"networks"`
}

// HostProfile 是房主视角的服务器条目。ServerFingerprint 为零表示尚未首次连接确认。
type HostProfile struct {
	ServerAddress     string               `json:"server_address"`
	ServerFingerprint protocol.Fingerprint `json:"server_fingerprint"`
	ServerName        string               `json:"server_name,omitempty"`
	CreatedAt         int64                `json:"created_at,omitempty"`
}

// NetworkProfile 是单个网络在本机的档案。
//
//	房主网络：持有 Services（服务声明）与 Invite（当前邀请码有效期摘要）；
//	成员网络：记录 MemberID 与 DeviceName，设备种子在 ClientSecrets 中。
//
// LoopbackIP 必须是 127.77.0.0/16 内的独立地址，本机每个网络一个，保证同机多网络可使用相同端口。
type NetworkProfile struct {
	NetworkID         protocol.NetworkID   `json:"network_id"`
	Name              string               `json:"name"`
	Role              NetworkRole          `json:"role"`
	ServerAddress     string               `json:"server_address"`
	ServerFingerprint protocol.Fingerprint `json:"server_fingerprint"`
	LoopbackIP        string               `json:"loopback_ip"`
	Enabled           bool                 `json:"enabled"`
	Services          []ServiceProfile     `json:"services,omitempty"`    // 仅房主网络
	Invite            *InviteProfile       `json:"invite,omitempty"`      // 仅房主网络
	MemberID          protocol.MemberID    `json:"member_id"`             // 仅成员网络；零值表示尚未加入成功
	DeviceName        string               `json:"device_name,omitempty"` // 仅成员网络
	CreatedAt         int64                `json:"created_at,omitempty"`
}

// ServiceProfile 是房主本机保存的服务声明（与 protocol.Service 一一对应）。
type ServiceProfile struct {
	ServiceID    protocol.ServiceID `json:"service_id"`
	Name         string             `json:"name"`
	Protocol     string             `json:"protocol"`
	LocalPort    int                `json:"local_port"`
	ExternalPort int                `json:"external_port"`
}

// InviteProfile 是房主当前邀请码的非敏感摘要；邀请密钥明文在 ClientSecrets.InviteKeys。
type InviteProfile struct {
	ExpiresAt int64 `json:"expires_at"` // Unix 秒；0 = 长期有效
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

// ToService 转换为协议服务声明。
func (s ServiceProfile) ToService() protocol.Service {
	return protocol.Service{
		ServiceID:    s.ServiceID,
		Name:         s.Name,
		Protocol:     s.Protocol,
		LocalPort:    s.LocalPort,
		ExternalPort: s.ExternalPort,
	}
}

// ServiceProfileFromService 由协议服务声明构造本机档案。
func ServiceProfileFromService(s protocol.Service) ServiceProfile {
	return ServiceProfile{
		ServiceID:    s.ServiceID,
		Name:         s.Name,
		Protocol:     s.Protocol,
		LocalPort:    s.LocalPort,
		ExternalPort: s.ExternalPort,
	}
}

// Validate 校验服务档案并返回包装 protocol.ErrInvalidService 的错误。
func (s ServiceProfile) Validate() error {
	return s.ToService().Validate()
}

// ClientSecrets 是客户端敏感字段集合（JSON 序列化后交给 DPAPI 加密保存；
// 非 Windows 仅测试可回退内存或仅测试用受限文件）。映射键均为对应标识的规范文本：
//   - HostKeys：ServerAddress → "glhost_..." 建房密钥
//   - InviteKeys：NetworkID.String() → 当前邀请密钥（房主网络）
//   - DeviceSeeds：NetworkID.String() → 设备身份种子（成员网络）
type ClientSecrets struct {
	HostKeys    map[string]string              `json:"host_keys,omitempty"`
	InviteKeys  map[string]protocol.InviteKey  `json:"invite_keys,omitempty"`
	DeviceSeeds map[string]protocol.DeviceSeed `json:"device_seeds,omitempty"`
}

// DefaultClientConfig 返回空的客户端配置骨架。
func DefaultClientConfig() ClientConfig {
	return ClientConfig{Version: ConfigVersion, Networks: []NetworkProfile{}}
}

// ApplyDefaults 填充零值版本并保证 Networks 非 nil。
func (c *ClientConfig) ApplyDefaults() {
	if c.Version == 0 {
		c.Version = ConfigVersion
	}
	if c.Networks == nil {
		c.Networks = []NetworkProfile{}
	}
}

// Validate 对客户端配置做结构、引用与安全边界校验。
func (c *ClientConfig) Validate() error {
	if c.Version != ConfigVersion {
		return fmt.Errorf("config: unsupported client config version %d", c.Version)
	}
	hostAddrs := make(map[string]struct{}, len(c.Hosts))
	for i, h := range c.Hosts {
		if err := protocol.ValidateServerAddress(h.ServerAddress); err != nil {
			return fmt.Errorf("config: hosts[%d].server_address: %w", i, err)
		}
		if h.ServerName != "" && !protocol.ValidName(h.ServerName) {
			return fmt.Errorf("config: hosts[%d].server_name is invalid", i)
		}
		if _, dup := hostAddrs[h.ServerAddress]; dup {
			return fmt.Errorf("config: duplicate host server_address %q", h.ServerAddress)
		}
		hostAddrs[h.ServerAddress] = struct{}{}
	}
	networkIDs := make(map[protocol.NetworkID]struct{}, len(c.Networks))
	loopbacks := make(map[string]struct{}, len(c.Networks))
	for i := range c.Networks {
		n := &c.Networks[i]
		if err := n.Validate(); err != nil {
			return fmt.Errorf("config: networks[%d]: %w", i, err)
		}
		if _, dup := networkIDs[n.NetworkID]; dup {
			return fmt.Errorf("config: duplicate network_id %s", n.NetworkID)
		}
		networkIDs[n.NetworkID] = struct{}{}
		if _, dup := loopbacks[n.LoopbackIP]; dup {
			return fmt.Errorf("config: duplicate loopback_ip %s", n.LoopbackIP)
		}
		loopbacks[n.LoopbackIP] = struct{}{}
		if n.Role == RoleHost {
			if _, ok := hostAddrs[n.ServerAddress]; !ok {
				return fmt.Errorf("config: host network %s references unknown host profile %q", n.NetworkID, n.ServerAddress)
			}
		}
	}
	return nil
}

// Validate 校验单个网络档案。
func (n *NetworkProfile) Validate() error {
	if n.NetworkID.IsZero() {
		return fmt.Errorf("network_id is zero")
	}
	if !protocol.ValidName(n.Name) {
		return fmt.Errorf("invalid network name")
	}
	if err := protocol.ValidateServerAddress(n.ServerAddress); err != nil {
		return fmt.Errorf("server_address: %w", err)
	}
	if !protocol.IsMappingIPString(n.LoopbackIP) {
		return fmt.Errorf("loopback_ip %q is not in mapping range 127.77.0.0/16", n.LoopbackIP)
	}
	switch n.Role {
	case RoleHost:
		if !n.MemberID.IsZero() || n.DeviceName != "" {
			return fmt.Errorf("host network must not carry member_id/device_name")
		}
		if n.Invite != nil && n.Invite.ExpiresAt < 0 {
			return fmt.Errorf("invite.expires_at must not be negative")
		}
		if len(n.Services) > protocol.HardMaxServicesPerRoom {
			return fmt.Errorf("too many services (%d > %d)", len(n.Services), protocol.HardMaxServicesPerRoom)
		}
		seenIDs := make(map[protocol.ServiceID]struct{}, len(n.Services))
		seenPorts := make(map[string]struct{}, len(n.Services))
		for i := range n.Services {
			s := &n.Services[i]
			if err := s.Validate(); err != nil {
				return fmt.Errorf("services[%d]: %w", i, err)
			}
			if _, dup := seenIDs[s.ServiceID]; dup {
				return fmt.Errorf("duplicate service_id %s", s.ServiceID)
			}
			seenIDs[s.ServiceID] = struct{}{}
			portKey := s.Protocol + "/" + fmt.Sprint(s.ExternalPort)
			if _, dup := seenPorts[portKey]; dup {
				return fmt.Errorf("duplicate external port %s/%d", s.Protocol, s.ExternalPort)
			}
			seenPorts[portKey] = struct{}{}
		}
	case RoleMember:
		if len(n.Services) > 0 || n.Invite != nil {
			return fmt.Errorf("member network must not carry services or invite")
		}
		if n.ServerFingerprint.IsZero() {
			return fmt.Errorf("member network requires a pinned server_fingerprint from the invite code")
		}
		if n.DeviceName != "" && !protocol.ValidName(n.DeviceName) {
			return fmt.Errorf("invalid device_name")
		}
	default:
		return fmt.Errorf("role must be %q or %q", RoleHost, RoleMember)
	}
	return nil
}

// LoadClient 读取并校验客户端非敏感配置文件。未知 JSON 字段被忽略。
func LoadClient(path string) (*ClientConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read client config: %w", err)
	}
	var cfg ClientConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse client config: %w", err)
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// HostKeyFor 返回指定服务器地址对应的建房密钥（未配置返回空串）。
func (s *ClientSecrets) HostKeyFor(serverAddress string) string {
	if s == nil || s.HostKeys == nil {
		return ""
	}
	return strings.TrimSpace(s.HostKeys[serverAddress])
}
