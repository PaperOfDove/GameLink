package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// NetworkRole 是网络档案在本机的身份类型（本地视角；与协议中成员角色 protocol.Role 不同）。
type NetworkRole string

const (
	// RoleHost：本机是房主（持有建房密钥，可创建/打开/删除持久化网络、管理成员/邀请/隧道）。
	RoleHost NetworkRole = "host"
	// RoleMember：本机是成员（导入 v2 邀请码加入；当前协议角色见 MemberRole）。
	RoleMember NetworkRole = "member"
)

// ClientConfig 是客户端非敏感配置模型（JSON，version=2）。
// 敏感字段（建房密钥、自己的邀请密钥、设备种子）不得写入本结构，见 ClientSecrets。
type ClientConfig struct {
	Version int `json:"version"`
	// Nickname 是用户的全局昵称（已 NormalizeNickname；空串=未设置，展示时回退设备名）。
	// 客户端把这个值同步到自己在所有网络中的资料（PROFILE_UPDATE）；服务端按网络分别存储，允许重复。
	Nickname string `json:"nickname,omitempty"`
	// Hosts 是房主可管理的服务器列表（服务器地址 + 首次连接后固定的证书指纹）。
	Hosts []HostProfile `json:"hosts,omitempty"`
	// Networks 是本机保存的全部网络档案（房主创建/打开的与成员加入的）。
	Networks []NetworkProfile `json:"networks"`
}

// HostProfile 是房主视角的服务器条目。ServerFingerprint 为零表示尚未首次连接确认（TOFU）。
type HostProfile struct {
	ServerAddress     string               `json:"server_address"`
	ServerFingerprint protocol.Fingerprint `json:"server_fingerprint"`
	ServerName        string               `json:"server_name,omitempty"`
	CreatedAt         int64                `json:"created_at,omitempty"`
}

// NetworkProfile 是单个网络在本机的档案。
//
//   - 房主网络（Role=host）：持有自建隧道登记 Tunnels 与自己的邀请码摘要 OwnInvite；MemberID 等成员字段必须为零。
//   - 成员网络（Role=member）：持有成员身份 MemberID/MemberRole、加入时绑定的设备指纹哈希 FingerprintHash、
//     自建隧道登记 Tunnels 与自己的邀请码摘要 OwnInvite（角色为管理员/玩家时）。
//     加入后的成员角色以服务端快照为准（实时更新 MemberRole）；MemberID 零值表示尚无有效成员身份
//     （未加入成功、被踢出、网络被删除、或本机设备指纹变化导致凭据作废），此时必须同时清空 MemberRole/FingerprintHash。
//
// LoopbackIP 必须是 127.77.0.0/16 内的独立地址，本机每个网络一个，保证同机多网络可使用相同端口。
type NetworkProfile struct {
	NetworkID         protocol.NetworkID   `json:"network_id"`
	Name              string               `json:"name"`
	Role              NetworkRole          `json:"role"` // 本地身份类型："host" | "member"
	ServerAddress     string               `json:"server_address"`
	ServerFingerprint protocol.Fingerprint `json:"server_fingerprint"`
	LoopbackIP        string               `json:"loopback_ip"`
	Enabled           bool                 `json:"enabled"`
	// DeviceName 是本机上报的设备名（只读；自动取计算机名或回退名，ValidName）。
	DeviceName string `json:"device_name,omitempty"`
	// MemberID 仅成员网络使用：当前有效的成员身份 ID（零值 = 无有效成员身份）。
	MemberID protocol.MemberID `json:"member_id"`
	// MemberRole 仅成员网络有效身份使用：当前协议角色（2 管理员 / 3 玩家 / 4 访客）；0 表示无有效身份。
	MemberRole protocol.Role `json:"member_role,omitempty"`
	// FingerprintHash 仅成员网络有效身份使用：加入时上报并绑定的设备指纹哈希（用于检测本机指纹变化）。
	FingerprintHash protocol.DeviceFingerprintHash `json:"fingerprint_hash,omitempty"`
	// Tunnels 是本机在该网络中声明/登记的自有隧道（房主网络为房主自有，成员网络为成员自有）。
	Tunnels []TunnelProfile `json:"tunnels,omitempty"`
	// OwnInvite 是本机自己当前 active 邀请码的元数据摘要；邀请密钥明文在 ClientSecrets.InviteKeys[NetworkID]。
	OwnInvite *InviteProfile `json:"own_invite,omitempty"`
	CreatedAt int64          `json:"created_at,omitempty"`
}

// TunnelProfile 是本机登记的自有隧道参数（与 protocol.Tunnel 的 owner 可编辑部分一一对应）。
// 运行时的锁/配额/访客保留/在线状态以服务端快照为准，不持久化在本结构中。
type TunnelProfile struct {
	ServiceID    protocol.ServiceID `json:"service_id"`
	Name         string             `json:"name"`
	Protocol     string             `json:"protocol"`
	LocalPort    int                `json:"local_port"`
	ExternalPort int                `json:"external_port"`
	Enabled      bool               `json:"enabled"` // 所有者最近一次确认的期望状态（server 快照为准）
}

// Validate 校验隧道参数并返回包装 protocol.ErrInvalidTunnel 的错误。
func (t TunnelProfile) Validate() error {
	return protocol.ValidateTunnelParams(t.ServiceID, t.Name, t.Protocol, t.LocalPort, t.ExternalPort)
}

// TunnelProfileFromTunnel 由服务端快照中的自有隧道构造本机档案。
func TunnelProfileFromTunnel(t protocol.Tunnel) TunnelProfile {
	return TunnelProfile{
		ServiceID:    t.ServiceID,
		Name:         t.Name,
		Protocol:     t.Protocol,
		LocalPort:    t.LocalPort,
		ExternalPort: t.ExternalPort,
		Enabled:      t.Enabled,
	}
}

// InviteProfile 是自己当前 active 邀请码的非敏感元数据摘要（来自 INVITE_CREATE 响应或 INVITE_LIST）；
// 邀请密钥明文在 ClientSecrets.InviteKeys。
type InviteProfile struct {
	InviteID   protocol.InviteID `json:"invite_id"`
	TTLSeconds int64             `json:"ttl_seconds"`
	ExpiresAt  int64             `json:"expires_at"` // Unix 秒；0 = 长期有效
	CreatedAt  int64             `json:"created_at,omitempty"`
}

// ClientSecrets 是客户端敏感字段集合（JSON 序列化后交给 DPAPI 加密保存；
// 非 Windows 仅测试可回退内存或仅测试用受限文件）。映射键均为对应标识的规范文本：
//   - HostKeys：ServerAddress → "glhost_..." 建房密钥（v0.2 域分离派生，重新 init 后的密钥）；
//   - InviteKeys：NetworkID.String() → 自己当前 active 邀请码的邀请密钥明文（房主/管理员/玩家）；
//   - DeviceSeeds：NetworkID.String() → 该成员网络的设备身份种子（Ed25519 种子；被踢/指纹变化/网络删除后清除）。
type ClientSecrets struct {
	HostKeys    map[string]string              `json:"host_keys,omitempty"`
	InviteKeys  map[string]protocol.InviteKey  `json:"invite_keys,omitempty"`
	DeviceSeeds map[string]protocol.DeviceSeed `json:"device_seeds,omitempty"`
}

// DefaultClientConfig 返回空的客户端配置骨架。
func DefaultClientConfig() ClientConfig {
	return ClientConfig{Version: ConfigVersion, Networks: []NetworkProfile{}}
}

// ApplyDefaults 填充零值版本并保证 Networks 非 nil（不修改 Nickname；调用方应存规范化后的昵称）。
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
		return fmt.Errorf("config: unsupported client config version %d (gamelink/2 requires version %d; v0.1.x config is not compatible)", c.Version, ConfigVersion)
	}
	if c.Nickname != protocol.NormalizeNickname(c.Nickname) {
		return fmt.Errorf("config: nickname must be stored normalized (trimmed)")
	}
	if err := protocol.ValidateNickname(c.Nickname); err != nil {
		return fmt.Errorf("config: nickname: %w", err)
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
	if n.DeviceName != "" && !protocol.ValidName(n.DeviceName) {
		return fmt.Errorf("invalid device_name")
	}
	if len(n.Tunnels) > protocol.HardMaxTunnelsPerNetwork {
		return fmt.Errorf("too many tunnels (%d > %d)", len(n.Tunnels), protocol.HardMaxTunnelsPerNetwork)
	}
	seenIDs := make(map[protocol.ServiceID]struct{}, len(n.Tunnels))
	seenPorts := make(map[string]struct{}, len(n.Tunnels))
	for i := range n.Tunnels {
		s := &n.Tunnels[i]
		if err := s.Validate(); err != nil {
			return fmt.Errorf("tunnels[%d]: %w", i, err)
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
	if n.OwnInvite != nil && n.OwnInvite.ExpiresAt < 0 {
		return fmt.Errorf("own_invite.expires_at must not be negative")
	}

	switch n.Role {
	case RoleHost:
		if !n.MemberID.IsZero() || n.MemberRole != 0 || !n.FingerprintHash.IsZero() {
			return fmt.Errorf("host network must not carry member_id/member_role/fingerprint_hash")
		}
		if n.OwnInvite != nil {
			if err := validateOwnInvite(n.OwnInvite, protocol.RoleHost); err != nil {
				return err
			}
		}
	case RoleMember:
		if n.ServerFingerprint.IsZero() {
			return fmt.Errorf("member network requires a pinned server_fingerprint from the invite code")
		}
		if n.MemberID.IsZero() {
			if n.MemberRole != 0 || !n.FingerprintHash.IsZero() {
				return fmt.Errorf("member network without a valid member_id must not carry member_role/fingerprint_hash")
			}
			if n.OwnInvite != nil {
				return fmt.Errorf("member network without a valid identity must not carry own_invite")
			}
		} else {
			if !n.MemberRole.IsMember() {
				return fmt.Errorf("member_role must be 2 (admin), 3 (player) or 4 (guest) when member_id is set")
			}
			if n.FingerprintHash.IsZero() {
				return fmt.Errorf("member network with a valid member_id requires fingerprint_hash")
			}
			if n.OwnInvite != nil {
				if err := validateOwnInvite(n.OwnInvite, n.MemberRole); err != nil {
					return err
				}
			}
		}
	default:
		return fmt.Errorf("role must be %q or %q", RoleHost, RoleMember)
	}
	return nil
}

// validateOwnInvite 校验自己邀请码摘要与当前身份角色是否一致。
func validateOwnInvite(inv *InviteProfile, actor protocol.Role) error {
	if inv.InviteID.IsZero() {
		return fmt.Errorf("own_invite.invite_id is zero")
	}
	if !protocol.InviteTTLAllowed(actor, inv.TTLSeconds) {
		return fmt.Errorf("own_invite.ttl_seconds=%d is not allowed for role %s", inv.TTLSeconds, actor)
	}
	if inv.TTLSeconds == 0 {
		if inv.ExpiresAt != 0 {
			return fmt.Errorf("own_invite.expires_at must be 0 when ttl_seconds is 0")
		}
	} else if inv.ExpiresAt <= 0 {
		return fmt.Errorf("own_invite.expires_at must be positive when ttl_seconds > 0")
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
