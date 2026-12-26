package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// StateVersion 是 state_file v2 的格式版本。v0.1.x 的 version=1 状态不兼容、不迁移：
// LoadServerState / ParseServerState 明确返回 ErrUnsupportedStateVersion，由服务端拒绝启动或要求管理员清空后重新初始化。
const StateVersion = 2

var (
	// ErrUnsupportedStateVersion 表示 state_file 版本不是 2（含旧 v1 状态）。
	ErrUnsupportedStateVersion = errors.New("config: unsupported server state version")
	// ErrInvalidState 表示 state_file 内容违反 v2 结构/一致性约束。
	ErrInvalidState = errors.New("config: invalid server state")
)

// ServerState 是 state_file v2 的根对象（JSON）。
//
// 持久化内容：全部持久化网络（名称、revision、宿主资料、成员身份/角色/公钥/设备指纹哈希/设备名/昵称、
// 邀请记录含 key_hash 与状态、隧道声明/启停/锁/配额/访客保留标记、永久封禁指纹）。
// 绝不持久化：建房密钥明文或私钥、邀请密钥明文、设备种子/私钥、TLS 私钥、中继负载。
// 运行时易失状态（宿主在线、成员在线、隧道 Online、活动流/路由/会话）不写入状态文件，加载时统一复位。
type ServerState struct {
	Version  int                `json:"version"` // 必须为 2
	SavedAt  int64              `json:"saved_at,omitempty"`
	Networks []PersistedNetwork `json:"networks"` // 按 network_id 升序规范化
}

// PersistedNetwork 是单个持久化网络的完整状态。
type PersistedNetwork struct {
	NetworkID          protocol.NetworkID           `json:"network_id"`
	Name               string                       `json:"name"`
	Revision           uint64                       `json:"revision"`
	HostProfile        PersistedHostProfile         `json:"host_profile"`
	Members            []PersistedMember            `json:"members"`             // 按 (joined_at, member_id) 升序规范化
	Tunnels            []protocol.Tunnel            `json:"tunnels"`             // Online 字段不持久化（写出 false）；按 service_id 升序规范化
	Invites            []PersistedInviteRecord      `json:"invites"`             // 按 (created_at, invite_id) 升序规范化
	BannedFingerprints []PersistedBannedFingerprint `json:"banned_fingerprints"` // 按 fingerprint_hash 升序规范化
	CreatedAt          int64                        `json:"created_at"`
	UpdatedAt          int64                        `json:"updated_at"`
	// VLAN 是 v0.2.5 新增的可选字段：该网络的虚拟局域网房间与租约（见 PersistedVLAN）。
	// 旧状态文件缺省该字段（或为 null）→ 无房间/租约；新状态在无房间且无租约时省略该字段（omitempty），
	// 因此无 VLAN 数据的 state_file 形状与 v0.2.4 完全一致。注意：v0.2.4 旧服务端读取含 vlan 的新状态时
	// 会忽略未知字段并在下次保存时丢弃 VLAN 数据——不支持降级运行，回退前须备份并接受 VLAN 房间/租约丢失。
	VLAN *PersistedVLAN `json:"vlan,omitempty"`
}

// PersistedHostProfile 是房主（宿主）的持久资料；在线状态不入档。
type PersistedHostProfile struct {
	DeviceName string `json:"device_name"`
	Nickname   string `json:"nickname,omitempty"`
	LastSeenAt int64  `json:"last_seen_at,omitempty"`
}

// PersistedMember 是成员身份记录（含认证与绑定信息）。被踢出后记录删除、指纹进入封禁集合；
// 离线成员记录保留，直到被踢出或网络删除。
type PersistedMember struct {
	MemberID        protocol.MemberID              `json:"member_id"`
	Role            protocol.Role                  `json:"role"` // 2 管理员 / 3 玩家 / 4 访客
	DevicePublicKey protocol.PublicKey             `json:"device_public_key"`
	FingerprintHash protocol.DeviceFingerprintHash `json:"fingerprint_hash"`
	DeviceName      string                         `json:"device_name"`
	Nickname        string                         `json:"nickname,omitempty"`
	JoinedAt        int64                          `json:"joined_at"`
	LastSeenAt      int64                          `json:"last_seen_at"`
}

// PersistedInviteRecord 是邀请记录（含服务端唯一的密钥哈希与完整生命周期元数据）。
// KeyHash = protocol.InviteKey.Hash()（gamelink/v2/invite-key 域分离 SHA-256）；绝不包含邀请密钥明文。
type PersistedInviteRecord struct {
	InviteID      protocol.InviteID      `json:"invite_id"`
	InviterType   string                 `json:"inviter_type"` // "host" | "member"
	InviterID     protocol.MemberID      `json:"inviter_id"`   // 房主创建时为零值
	InviterRole   protocol.Role          `json:"inviter_role"` // 创建时角色：1 房主 / 2 管理员 / 3 玩家
	KeyHash       protocol.InviteKeyHash `json:"key_hash"`
	TTLSeconds    int64                  `json:"ttl_seconds"`
	ExpiresAt     int64                  `json:"expires_at"` // 0=长期；否则 == created_at + ttl_seconds
	CreatedAt     int64                  `json:"created_at"`
	Status        string                 `json:"status"` // active / replaced / revoked / expired / invalid
	InvalidReason string                 `json:"invalid_reason,omitempty"`
	InvalidatedAt int64                  `json:"invalidated_at,omitempty"`
}

// PersistedBannedFingerprint 是永久拉黑的设备指纹哈希（踢出成员时写入；网络存在期间永不自动解除）。
type PersistedBannedFingerprint struct {
	FingerprintHash protocol.DeviceFingerprintHash `json:"fingerprint_hash"`
	BannedAt        int64                          `json:"banned_at"`
	FormerMemberID  protocol.MemberID              `json:"former_member_id"`
	Reason          string                         `json:"reason,omitempty"` // 典型为 "kicked"
}

// PersistedVLAN 是单个持久化网络的可选 VLAN 扩展状态（v0.2.5；state_file version 仍为 2）。
// 全部为服务端权威元数据：房间配置（不含任何密钥）与租约（参与者身份/IP/模式/时间戳）。
// 不持久化任何在线状态、待转发包、重组缓冲或包计数；租约无过期时间（离线保留，重连/重启恢复）。
// 规范化：rooms 按 (created_at ASC, room_id ASC)、leases 按 (room_id ASC, IPv4 数值 ASC)；空数组写 []；
// rooms 与 leases 均为空时整个 vlan 字段省略。
type PersistedVLAN struct {
	Rooms  []protocol.VLANRoom  `json:"rooms"`
	Leases []protocol.VLANLease `json:"leases"`
}

// ToRecord 把持久化邀请记录转换为下发给客户端的公开元数据（永不含 KeyHash）。
// now 为服务端当前 Unix 秒：存储状态为 active 但 expires_at 非 0 且 now >= expires_at 时，
// 返回 Status="expired"、InvalidReason="expired"、InvalidatedAt=expires_at（不修改持久化记录）。
func (r PersistedInviteRecord) ToRecord(now int64) protocol.InviteRecord {
	status, reason, invalidatedAt := r.Status, r.InvalidReason, r.InvalidatedAt
	if status == protocol.InviteStatusActive && r.ExpiresAt != 0 && now >= r.ExpiresAt {
		status = protocol.InviteStatusExpired
		reason = protocol.InviteReasonExpired
		invalidatedAt = r.ExpiresAt
	}
	return protocol.InviteRecord{
		InviteID:      r.InviteID,
		InviterType:   r.InviterType,
		InviterID:     r.InviterID,
		InviterRole:   r.InviterRole,
		TTLSeconds:    r.TTLSeconds,
		ExpiresAt:     r.ExpiresAt,
		CreatedAt:     r.CreatedAt,
		Status:        status,
		InvalidReason: reason,
		InvalidatedAt: invalidatedAt,
	}
}

// ParseServerState 解析并严格校验 state_file v2 内容，返回运行时易失字段已复位的状态。
// 版本不是 2（包括旧版 v1）时返回包装 ErrUnsupportedStateVersion 的错误，不尝试迁移或猜测字段。
func ParseServerState(data []byte) (*ServerState, error) {
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, fmt.Errorf("%w: parse header: %v", ErrInvalidState, err)
	}
	if header.Version != StateVersion {
		return nil, fmt.Errorf("%w: got %d, want %d (v0.1.x state is not compatible; remove the old state_file and re-initialize the network)", ErrUnsupportedStateVersion, header.Version, StateVersion)
	}
	var st ServerState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("%w: parse: %v", ErrInvalidState, err)
	}
	if err := st.Validate(); err != nil {
		return nil, err
	}
	st.clearRuntime()
	st.canonicalize()
	return &st, nil
}

// LoadServerState 读取并解析 state_file v2。文件不存在时返回包装 os.ErrNotExist 的错误（errors.Is 可判定）。
// 旧 v1 状态或损坏内容返回明确错误；调用方不得静默覆盖旧文件。
func LoadServerState(path string) (*ServerState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read state file: %w", err)
	}
	return ParseServerState(data)
}

// SaveServerState 以 0600 权限原子写（同目录临时文件 + rename）保存 v2 状态文件；
// 写出前校验并规范化排序，且强制清理运行时易失字段（Tunnel.Online=false）。
func SaveServerState(path string, st *ServerState) error {
	if st == nil {
		return fmt.Errorf("%w: nil state", ErrInvalidState)
	}
	cp := st.clone()
	if cp.Version == 0 {
		cp.Version = StateVersion
	}
	if cp.Version != StateVersion {
		return fmt.Errorf("%w: got %d, want %d", ErrUnsupportedStateVersion, cp.Version, StateVersion)
	}
	cp.clearRuntime()
	cp.canonicalize()
	cp.SavedAt = time.Now().Unix()
	if err := cp.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(&cp, "", "  ")
	if err != nil {
		return fmt.Errorf("config: marshal state: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: create state dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".gamelink-state-*.tmp")
	if err != nil {
		return fmt.Errorf("config: create temp state: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("config: chmod temp state: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("config: write state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("config: sync state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: close state: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: replace state file: %w", err)
	}
	return nil
}

// clone 深拷贝状态切片，保证 SaveServerState 的清理/排序不会修改调用方内存。
func (s *ServerState) clone() ServerState {
	out := *s
	out.Networks = make([]PersistedNetwork, len(s.Networks))
	for i := range s.Networks {
		n := s.Networks[i]
		n.Members = append([]PersistedMember(nil), n.Members...)
		n.Tunnels = make([]protocol.Tunnel, len(s.Networks[i].Tunnels))
		copy(n.Tunnels, s.Networks[i].Tunnels)
		for j := range n.Tunnels {
			if n.Tunnels[j].Lock != nil {
				lockCopy := *n.Tunnels[j].Lock
				n.Tunnels[j].Lock = &lockCopy
			}
		}
		n.Invites = append([]PersistedInviteRecord(nil), n.Invites...)
		n.BannedFingerprints = append([]PersistedBannedFingerprint(nil), n.BannedFingerprints...)
		if s.Networks[i].VLAN != nil {
			n.VLAN = &PersistedVLAN{
				Rooms:  append(make([]protocol.VLANRoom, 0, len(s.Networks[i].VLAN.Rooms)), s.Networks[i].VLAN.Rooms...),
				Leases: append(make([]protocol.VLANLease, 0, len(s.Networks[i].VLAN.Leases)), s.Networks[i].VLAN.Leases...),
			}
		}
		out.Networks[i] = n
	}
	return out
}

// clearRuntime 复位所有仅运行时的易失字段（不持久化在线状态）。
func (s *ServerState) clearRuntime() {
	for ni := range s.Networks {
		n := &s.Networks[ni]
		for ti := range n.Tunnels {
			n.Tunnels[ti].Online = false
		}
	}
}

// canonicalize 对切片做确定性排序并保证空集合序列化为 [] 而非 null。
// 不修改调用方数据语义：在线字段应由 clearRuntime 先行清理。
func (s *ServerState) canonicalize() {
	if s.Networks == nil {
		s.Networks = []PersistedNetwork{}
	}
	sort.SliceStable(s.Networks, func(i, j int) bool {
		return s.Networks[i].NetworkID.String() < s.Networks[j].NetworkID.String()
	})
	for ni := range s.Networks {
		n := &s.Networks[ni]
		if n.Members == nil {
			n.Members = []PersistedMember{}
		}
		sort.SliceStable(n.Members, func(i, j int) bool {
			if n.Members[i].JoinedAt != n.Members[j].JoinedAt {
				return n.Members[i].JoinedAt < n.Members[j].JoinedAt
			}
			return n.Members[i].MemberID.String() < n.Members[j].MemberID.String()
		})
		if n.Tunnels == nil {
			n.Tunnels = []protocol.Tunnel{}
		}
		sort.SliceStable(n.Tunnels, func(i, j int) bool {
			return n.Tunnels[i].ServiceID.String() < n.Tunnels[j].ServiceID.String()
		})
		if n.Invites == nil {
			n.Invites = []PersistedInviteRecord{}
		}
		sort.SliceStable(n.Invites, func(i, j int) bool {
			if n.Invites[i].CreatedAt != n.Invites[j].CreatedAt {
				return n.Invites[i].CreatedAt < n.Invites[j].CreatedAt
			}
			return n.Invites[i].InviteID.String() < n.Invites[j].InviteID.String()
		})
		if n.BannedFingerprints == nil {
			n.BannedFingerprints = []PersistedBannedFingerprint{}
		}
		sort.SliceStable(n.BannedFingerprints, func(i, j int) bool {
			return n.BannedFingerprints[i].FingerprintHash.String() < n.BannedFingerprints[j].FingerprintHash.String()
		})
		if n.VLAN != nil {
			if n.VLAN.Rooms == nil {
				n.VLAN.Rooms = []protocol.VLANRoom{}
			}
			if n.VLAN.Leases == nil {
				n.VLAN.Leases = []protocol.VLANLease{}
			}
			protocol.SortVLANRooms(n.VLAN.Rooms)
			protocol.SortVLANLeases(n.VLAN.Leases)
			if len(n.VLAN.Rooms) == 0 && len(n.VLAN.Leases) == 0 {
				n.VLAN = nil
			}
		}
	}
}

func stateErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidState, fmt.Sprintf(format, args...))
}

func validStoredNickname(s string) bool {
	return s == protocol.NormalizeNickname(s) && protocol.ValidNickname(s)
}

// Validate 严格校验 v2 状态的结构与跨实体不变量（不检查在线/会话等易失状态）。
func (s *ServerState) Validate() error {
	if s == nil {
		return stateErr("nil state")
	}
	if s.Version != StateVersion {
		return fmt.Errorf("%w: got %d, want %d", ErrUnsupportedStateVersion, s.Version, StateVersion)
	}
	if s.SavedAt < 0 {
		return stateErr("saved_at must not be negative")
	}
	if len(s.Networks) > protocol.HardMaxNetworks {
		return stateErr("too many networks: %d > %d", len(s.Networks), protocol.HardMaxNetworks)
	}
	seenNetworks := make(map[protocol.NetworkID]struct{}, len(s.Networks))
	// VLAN 全局单房间约束：同一参与者（房主零 owner_id 或各成员 ID）在全部网络的全部房间中至多持有一个租约。
	seenVLANOwners := make(map[string]string)
	for ni := range s.Networks {
		n := &s.Networks[ni]
		if err := validatePersistedNetwork(n); err != nil {
			return stateErr("networks[%d] (%s): %v", ni, n.NetworkID, err)
		}
		if _, dup := seenNetworks[n.NetworkID]; dup {
			return stateErr("duplicate network_id %s", n.NetworkID)
		}
		seenNetworks[n.NetworkID] = struct{}{}
		if n.VLAN != nil {
			for li := range n.VLAN.Leases {
				l := &n.VLAN.Leases[li]
				key := l.OwnerType + ":" + l.OwnerID.String()
				roomLabel := n.NetworkID.String() + "/" + l.RoomID.String()
				if prev, dup := seenVLANOwners[key]; dup {
					return stateErr("networks[%d]: VLAN lease owner_type=%s holds leases in both %s and %s (global single-room constraint)", ni, l.OwnerType, prev, roomLabel)
				}
				seenVLANOwners[key] = roomLabel
			}
		}
	}
	return nil
}

func validatePersistedNetwork(n *PersistedNetwork) error {
	if n.NetworkID.IsZero() {
		return fmt.Errorf("network_id is zero")
	}
	if !protocol.ValidName(n.Name) {
		return fmt.Errorf("invalid network name")
	}
	if n.Revision < 1 {
		return fmt.Errorf("revision must be >= 1")
	}
	if n.CreatedAt <= 0 || n.UpdatedAt < n.CreatedAt {
		return fmt.Errorf("invalid created_at/updated_at")
	}
	if !protocol.ValidName(n.HostProfile.DeviceName) {
		return fmt.Errorf("invalid host_profile.device_name")
	}
	if !validStoredNickname(n.HostProfile.Nickname) {
		return fmt.Errorf("invalid host_profile.nickname")
	}
	if n.HostProfile.LastSeenAt < 0 {
		return fmt.Errorf("host_profile.last_seen_at must not be negative")
	}

	if len(n.Members) > protocol.HardMaxMembersPerNetwork {
		return fmt.Errorf("too many members: %d > %d", len(n.Members), protocol.HardMaxMembersPerNetwork)
	}
	members := make(map[protocol.MemberID]PersistedMember, len(n.Members))
	fingerprints := make(map[protocol.DeviceFingerprintHash]struct{}, len(n.Members))
	for i := range n.Members {
		m := &n.Members[i]
		if m.MemberID.IsZero() {
			return fmt.Errorf("members[%d].member_id is zero", i)
		}
		if _, dup := members[m.MemberID]; dup {
			return fmt.Errorf("duplicate member_id %s", m.MemberID)
		}
		if !m.Role.IsMember() {
			return fmt.Errorf("member %s has invalid role %d (must be 2/3/4)", m.MemberID, uint8(m.Role))
		}
		if m.DevicePublicKey.IsZero() {
			return fmt.Errorf("member %s has zero device_public_key", m.MemberID)
		}
		if m.FingerprintHash.IsZero() {
			return fmt.Errorf("member %s has zero fingerprint_hash", m.MemberID)
		}
		if _, dup := fingerprints[m.FingerprintHash]; dup {
			return fmt.Errorf("duplicate fingerprint_hash %s in members", m.FingerprintHash)
		}
		fingerprints[m.FingerprintHash] = struct{}{}
		if !protocol.ValidName(m.DeviceName) {
			return fmt.Errorf("member %s has invalid device_name", m.MemberID)
		}
		if !validStoredNickname(m.Nickname) {
			return fmt.Errorf("member %s has invalid nickname", m.MemberID)
		}
		if m.JoinedAt <= 0 || m.LastSeenAt < m.JoinedAt {
			return fmt.Errorf("member %s has invalid joined_at/last_seen_at", m.MemberID)
		}
		members[m.MemberID] = *m
	}

	seenBans := make(map[protocol.DeviceFingerprintHash]struct{}, len(n.BannedFingerprints))
	for i, b := range n.BannedFingerprints {
		if b.FingerprintHash.IsZero() {
			return fmt.Errorf("banned_fingerprints[%d].fingerprint_hash is zero", i)
		}
		if _, dup := seenBans[b.FingerprintHash]; dup {
			return fmt.Errorf("duplicate banned fingerprint_hash %s", b.FingerprintHash)
		}
		seenBans[b.FingerprintHash] = struct{}{}
		if _, active := fingerprints[b.FingerprintHash]; active {
			return fmt.Errorf("banned fingerprint_hash %s is still bound to an active member record", b.FingerprintHash)
		}
		if b.BannedAt <= 0 {
			return fmt.Errorf("banned_fingerprints[%d].banned_at must be positive", i)
		}
	}

	if len(n.Tunnels) > protocol.HardMaxTunnelsPerNetwork {
		return fmt.Errorf("too many tunnels: %d > %d", len(n.Tunnels), protocol.HardMaxTunnelsPerNetwork)
	}
	seenServices := make(map[protocol.ServiceID]struct{}, len(n.Tunnels))
	seenPorts := make(map[string]struct{}, len(n.Tunnels))
	for i := range n.Tunnels {
		t := &n.Tunnels[i]
		if err := t.ValidateParams(); err != nil {
			return fmt.Errorf("tunnels[%d]: %w", i, err)
		}
		if _, dup := seenServices[t.ServiceID]; dup {
			return fmt.Errorf("duplicate service_id %s", t.ServiceID)
		}
		seenServices[t.ServiceID] = struct{}{}
		portKey := t.Protocol + "/" + fmt.Sprint(t.ExternalPort)
		if _, dup := seenPorts[portKey]; dup {
			return fmt.Errorf("duplicate external port %s/%d", t.Protocol, t.ExternalPort)
		}
		seenPorts[portKey] = struct{}{}
		if t.CreatedAt <= 0 || t.UpdatedAt < t.CreatedAt {
			return fmt.Errorf("tunnel %s has invalid created_at/updated_at", t.ServiceID)
		}
		switch t.OwnerType {
		case protocol.OwnerTypeHost:
			if !t.OwnerID.IsZero() {
				return fmt.Errorf("host-owned tunnel %s must have zero owner_id", t.ServiceID)
			}
			if t.QuotaDisabled || t.GuestRetained {
				return fmt.Errorf("host-owned tunnel %s must not carry quota_disabled/guest_retained", t.ServiceID)
			}
		case protocol.OwnerTypeMember:
			if t.OwnerID.IsZero() {
				return fmt.Errorf("member-owned tunnel %s has zero owner_id", t.ServiceID)
			}
			if _, ok := members[t.OwnerID]; !ok {
				return fmt.Errorf("tunnel %s references unknown owner %s", t.ServiceID, t.OwnerID)
			}
		default:
			return fmt.Errorf("tunnel %s has invalid owner_type %q", t.ServiceID, t.OwnerType)
		}
		if t.Lock != nil {
			l := t.Lock
			if !protocol.ValidLockLevel(l.Level) {
				return fmt.Errorf("tunnel %s has invalid lock level %q", t.ServiceID, l.Level)
			}
			if l.ActorRole != protocol.RoleHost && l.ActorRole != protocol.RoleAdmin {
				return fmt.Errorf("tunnel %s lock has invalid actor_role %d", t.ServiceID, uint8(l.ActorRole))
			}
			if l.Level == protocol.LockLevelHost && (l.ActorRole != protocol.RoleHost || !l.ActorID.IsZero()) {
				return fmt.Errorf("tunnel %s host-level lock must be applied by host with zero actor_id", t.ServiceID)
			}
			if l.Level == protocol.LockLevelAdmin && (l.ActorRole != protocol.RoleAdmin || l.ActorID.IsZero()) {
				return fmt.Errorf("tunnel %s admin-level lock must be applied by an admin with non-zero actor_id", t.ServiceID)
			}
			if l.LockedAt <= 0 {
				return fmt.Errorf("tunnel %s lock has non-positive locked_at", t.ServiceID)
			}
		}
	}
	if err := validateTunnelQuotaFlags(n.Tunnels, members); err != nil {
		return err
	}

	if len(n.Invites) > 0 {
		if len(n.Invites) > protocol.MaxInviteRecordsPerNetwork {
			return fmt.Errorf("too many invite records: %d > %d", len(n.Invites), protocol.MaxInviteRecordsPerNetwork)
		}
		if err := validatePersistedInvites(n.Invites, members); err != nil {
			return err
		}
	}
	if err := validatePersistedVLAN(n, members); err != nil {
		return err
	}
	return nil
}

// validatePersistedVLAN 校验可选 VLAN 持久状态（v0.2.5）：
//   - 房间数 ≤ HardMaxVLANRoomsPerNetwork；每个房间合法、network_id 与本网络一致、room_id 唯一、名称唯一、子网两两不重叠；
//   - 每房间租约数 ≤ HardMaxVLANLeasesPerRoom；租约合法、属于本网络现有房间、IP 符合房间规划与模式；
//   - 每房间内 IPv4 唯一、参与者唯一；成员租约持有者必须存在于本网络且当前角色为管理员/玩家（访客不得持有租约）；
//   - 同一参与者在本网络内至多一个租约（跨网络全局单房间由 ServerState.Validate 统一校验）。
func validatePersistedVLAN(n *PersistedNetwork, members map[protocol.MemberID]PersistedMember) error {
	if n.VLAN == nil {
		return nil
	}
	if len(n.VLAN.Rooms) > protocol.HardMaxVLANRoomsPerNetwork {
		return fmt.Errorf("too many vlan rooms: %d > %d", len(n.VLAN.Rooms), protocol.HardMaxVLANRoomsPerNetwork)
	}
	rooms := make(map[protocol.VLANRoomID]protocol.VLANRoom, len(n.VLAN.Rooms))
	plans := make(map[protocol.VLANRoomID]protocol.VLANRoomPlan, len(n.VLAN.Rooms))
	names := make(map[string]struct{}, len(n.VLAN.Rooms))
	for i := range n.VLAN.Rooms {
		r := n.VLAN.Rooms[i]
		if err := r.Validate(); err != nil {
			return fmt.Errorf("vlan rooms[%d]: %w", i, err)
		}
		if r.NetworkID != n.NetworkID {
			return fmt.Errorf("vlan rooms[%d] network_id %s does not match network %s", i, r.NetworkID, n.NetworkID)
		}
		if _, dup := rooms[r.RoomID]; dup {
			return fmt.Errorf("duplicate vlan room_id %s", r.RoomID)
		}
		if _, dup := names[r.Name]; dup {
			return fmt.Errorf("duplicate vlan room name in network")
		}
		plan, err := r.Plan()
		if err != nil {
			return fmt.Errorf("vlan rooms[%d]: %w", i, err)
		}
		for otherID, other := range plans {
			if plan.Subnet.Overlaps(other.Subnet) {
				return fmt.Errorf("vlan room %s subnet overlaps room %s", r.RoomID, otherID)
			}
		}
		rooms[r.RoomID] = r
		plans[r.RoomID] = plan
		names[r.Name] = struct{}{}
	}
	leaseCounts := make(map[protocol.VLANRoomID]int)
	seenIP := make(map[protocol.VLANRoomID]map[string]struct{})
	seenOwnerInRoom := make(map[string]struct{})
	seenParticipant := make(map[string]protocol.VLANRoomID)
	for i := range n.VLAN.Leases {
		l := n.VLAN.Leases[i]
		if err := protocol.ValidateVLANLease(l); err != nil {
			return fmt.Errorf("vlan leases[%d]: %w", i, err)
		}
		if l.NetworkID != n.NetworkID {
			return fmt.Errorf("vlan leases[%d] network_id %s does not match network %s", i, l.NetworkID, n.NetworkID)
		}
		room, ok := rooms[l.RoomID]
		if !ok {
			return fmt.Errorf("vlan lease references unknown room %s", l.RoomID)
		}
		if err := l.MatchesRoom(room); err != nil {
			return fmt.Errorf("vlan leases[%d]: %w", i, err)
		}
		leaseCounts[l.RoomID]++
		if leaseCounts[l.RoomID] > protocol.HardMaxVLANLeasesPerRoom {
			return fmt.Errorf("vlan room %s has too many leases (> %d)", l.RoomID, protocol.HardMaxVLANLeasesPerRoom)
		}
		if seenIP[l.RoomID] == nil {
			seenIP[l.RoomID] = make(map[string]struct{})
		}
		if _, dup := seenIP[l.RoomID][l.IP]; dup {
			return fmt.Errorf("duplicate vlan lease IP %s in room %s", l.IP, l.RoomID)
		}
		seenIP[l.RoomID][l.IP] = struct{}{}
		ownerKey := l.OwnerType + ":" + l.OwnerID.String()
		if _, dup := seenOwnerInRoom[l.RoomID.String()+"/"+ownerKey]; dup {
			return fmt.Errorf("participant holds more than one vlan lease in room %s", l.RoomID)
		}
		seenOwnerInRoom[l.RoomID.String()+"/"+ownerKey] = struct{}{}
		if prev, dup := seenParticipant[ownerKey]; dup {
			return fmt.Errorf("participant holds vlan leases in both room %s and room %s (only one room is allowed)", prev, l.RoomID)
		}
		seenParticipant[ownerKey] = l.RoomID
		if l.OwnerType == protocol.OwnerTypeMember {
			m, exists := members[l.OwnerID]
			if !exists {
				return fmt.Errorf("vlan lease references unknown member %s", l.OwnerID)
			}
			if m.Role != protocol.RoleAdmin && m.Role != protocol.RolePlayer {
				return fmt.Errorf("vlan lease holder member %s has role %d (only admin/player may hold a lease)", l.OwnerID, uint8(m.Role))
			}
		}
	}
	return nil
}

// validateTunnelQuotaFlags 校验配额/访客保留标记与所有者当前角色一致（与协议动态重算规则一致）。
func validateTunnelQuotaFlags(tunnels []protocol.Tunnel, members map[protocol.MemberID]PersistedMember) error {
	// 按成员所有者分组，保留在 tunnels 中的下标。
	groups := make(map[protocol.MemberID][]int)
	for i := range tunnels {
		t := &tunnels[i]
		if t.OwnerType != protocol.OwnerTypeMember {
			continue
		}
		groups[t.OwnerID] = append(groups[t.OwnerID], i)
	}
	for ownerID, idxs := range groups {
		member := members[ownerID] // 存在性已在上方校验
		newestFirst := append([]int(nil), idxs...)
		sort.SliceStable(newestFirst, func(a, b int) bool {
			ta, tb := tunnels[newestFirst[a]], tunnels[newestFirst[b]]
			if ta.CreatedAt != tb.CreatedAt {
				return ta.CreatedAt > tb.CreatedAt
			}
			return ta.ServiceID.String() > tb.ServiceID.String()
		})
		rank := make(map[int]int, len(newestFirst))
		for r, idx := range newestFirst {
			rank[idx] = r
		}
		for _, idx := range idxs {
			t := &tunnels[idx]
			switch member.Role {
			case protocol.RoleGuest:
				if !t.GuestRetained {
					return fmt.Errorf("guest-retained tunnel %s must set guest_retained=true", t.ServiceID)
				}
				if t.QuotaDisabled {
					return fmt.Errorf("guest-retained tunnel %s must not set quota_disabled", t.ServiceID)
				}
				if t.Enabled {
					return fmt.Errorf("guest-retained tunnel %s must have enabled=false", t.ServiceID)
				}
			case protocol.RolePlayer:
				wantQuota := rank[idx] >= protocol.PlayerTunnelQuota
				if t.QuotaDisabled != wantQuota {
					return fmt.Errorf("player tunnel %s quota_disabled=%v, want %v (newest %d by created_at DESC, service_id DESC are exempt)", t.ServiceID, t.QuotaDisabled, wantQuota, protocol.PlayerTunnelQuota)
				}
				if t.GuestRetained {
					return fmt.Errorf("player-owned tunnel %s must not set guest_retained", t.ServiceID)
				}
			case protocol.RoleAdmin:
				if t.QuotaDisabled {
					return fmt.Errorf("admin-owned tunnel %s must not set quota_disabled", t.ServiceID)
				}
				if t.GuestRetained {
					return fmt.Errorf("admin-owned tunnel %s must not set guest_retained", t.ServiceID)
				}
			}
		}
	}
	return nil
}

// validatePersistedInvites 校验邀请记录的不变量。
func validatePersistedInvites(invites []PersistedInviteRecord, members map[protocol.MemberID]PersistedMember) error {
	seenIDs := make(map[protocol.InviteID]struct{}, len(invites))
	seenHashes := make(map[protocol.InviteKeyHash]struct{}, len(invites))
	activeInviter := make(map[string]struct{})
	for i := range invites {
		r := &invites[i]
		if r.InviteID.IsZero() {
			return fmt.Errorf("invites[%d].invite_id is zero", i)
		}
		if _, dup := seenIDs[r.InviteID]; dup {
			return fmt.Errorf("duplicate invite_id %s", r.InviteID)
		}
		seenIDs[r.InviteID] = struct{}{}
		if r.KeyHash.IsZero() {
			return fmt.Errorf("invites[%d].key_hash is zero", i)
		}
		if _, dup := seenHashes[r.KeyHash]; dup {
			return fmt.Errorf("duplicate invite key_hash %s (invite keys must never be reused in a network)", r.KeyHash)
		}
		seenHashes[r.KeyHash] = struct{}{}
		if r.CreatedAt <= 0 {
			return fmt.Errorf("invites[%d].created_at must be positive", i)
		}
		switch r.Status {
		case protocol.InviteStatusActive:
			if r.InvalidReason != "" || r.InvalidatedAt != 0 {
				return fmt.Errorf("active invite %s must not carry invalid_reason/invalidated_at", r.InviteID)
			}
		case protocol.InviteStatusReplaced, protocol.InviteStatusRevoked, protocol.InviteStatusExpired, protocol.InviteStatusInvalid:
			if r.InvalidatedAt <= 0 {
				return fmt.Errorf("non-active invite %s must carry positive invalidated_at", r.InviteID)
			}
		default:
			return fmt.Errorf("invites[%d] has invalid status %q", i, r.Status)
		}
		switch r.Status {
		case protocol.InviteStatusReplaced:
			if r.InvalidReason != protocol.InviteReasonReplaced {
				return fmt.Errorf("replaced invite %s has invalid_reason %q", r.InviteID, r.InvalidReason)
			}
		case protocol.InviteStatusRevoked:
			if r.InvalidReason != protocol.InviteReasonRevoked {
				return fmt.Errorf("revoked invite %s has invalid_reason %q", r.InviteID, r.InvalidReason)
			}
		case protocol.InviteStatusExpired:
			if r.InvalidReason != protocol.InviteReasonExpired {
				return fmt.Errorf("expired invite %s has invalid_reason %q", r.InviteID, r.InvalidReason)
			}
		case protocol.InviteStatusInvalid:
			if r.InvalidReason != protocol.InviteReasonRoleChanged && r.InvalidReason != protocol.InviteReasonInviterRemoved {
				return fmt.Errorf("invalid invite %s has invalid_reason %q", r.InviteID, r.InvalidReason)
			}
		}
		if !protocol.InviteTTLAllowed(r.InviterRole, r.TTLSeconds) {
			return fmt.Errorf("invite %s ttl_seconds=%d is not allowed for inviter_role %s", r.InviteID, r.TTLSeconds, r.InviterRole)
		}
		if r.TTLSeconds == 0 {
			if r.ExpiresAt != 0 {
				return fmt.Errorf("never-expiring invite %s must have expires_at=0", r.InviteID)
			}
		} else if r.ExpiresAt != r.CreatedAt+r.TTLSeconds {
			return fmt.Errorf("invite %s expires_at=%d must equal created_at+ttl_seconds=%d", r.InviteID, r.ExpiresAt, r.CreatedAt+r.TTLSeconds)
		}
		switch r.InviterType {
		case protocol.OwnerTypeHost:
			if r.InviterRole != protocol.RoleHost || !r.InviterID.IsZero() {
				return fmt.Errorf("host invite %s must have inviter_role=1 and zero inviter_id", r.InviteID)
			}
		case protocol.OwnerTypeMember:
			if r.InviterRole != protocol.RoleAdmin && r.InviterRole != protocol.RolePlayer {
				return fmt.Errorf("member invite %s must have inviter_role 2 or 3", r.InviteID)
			}
			if r.InviterID.IsZero() {
				return fmt.Errorf("member invite %s has zero inviter_id", r.InviteID)
			}
			if r.Status == protocol.InviteStatusActive {
				m, exists := members[r.InviterID]
				if !exists {
					return fmt.Errorf("active invite %s references removed inviter %s", r.InviteID, r.InviterID)
				}
				if m.Role != r.InviterRole {
					return fmt.Errorf("active invite %s inviter_role=%d does not match inviter's current role=%d", r.InviteID, uint8(r.InviterRole), uint8(m.Role))
				}
			}
		default:
			return fmt.Errorf("invite %s has invalid inviter_type %q", r.InviteID, r.InviterType)
		}
		if r.Status == protocol.InviteStatusActive {
			key := r.InviterType
			if r.InviterType == protocol.OwnerTypeMember {
				key += ":" + r.InviterID.String()
			}
			if _, dup := activeInviter[key]; dup {
				return fmt.Errorf("inviter %s has more than one active invite", key)
			}
			activeInviter[key] = struct{}{}
		}
	}
	return nil
}
