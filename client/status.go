package client

import (
	"sort"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// NetworkState 是网络的运行状态。
type NetworkState string

const (
	// StateStopped：未启动/已停止（用户停止、已禁用或尚未启动）。
	StateStopped NetworkState = "stopped"
	// StateConnecting：正在建立首次连接（含认证/打开网络/对账）。
	StateConnecting NetworkState = "connecting"
	// StateOnline：已连接并完成认证（房主：网络已打开/对账；成员：已恢复会话、回环监听已就绪）。
	// 成员网络在房主离线期间仍为 online，此时 HostOnline=false。
	StateOnline NetworkState = "online"
	// StateReconnecting：连接断开或首次连接失败，正按退避策略自动重连。
	StateReconnecting NetworkState = "reconnecting"
	// StateError：终态错误，已停止自动重连，需要用户处理（ErrorCode/ErrorMessage 说明原因）。
	StateError NetworkState = "error"
)

// EventType 是 Manager 推送给订阅者的事件类型。
type EventType string

const (
	// EventStatus：网络状态变化（连接/重连/在线/错误、监听失败、中继流被重置等）。
	EventStatus EventType = "status"
	// EventNetwork：网络快照更新（成员/角色/资料/隧道/锁/配额/访问者在线状态等）。
	EventNetwork EventType = "network"
	// EventInvite：可见邀请记录缓存或自己的邀请码（生成/替换/撤销/失效/过期）变化；Status.Invites 为全量。
	EventInvite EventType = "invite"
	// EventProfile：全局昵称或自动设备名变化。
	EventProfile EventType = "profile"
	// EventTray：托盘批量开关状态（TunnelSwitchState）变化。
	EventTray EventType = "tray"
	// EventKicked：当前成员被踢出（终态；对应网络进入 Error/KICKED）。
	EventKicked EventType = "kicked"
	// EventNetworkDeleted：当前成员所在网络被房主删除（终态），或房主显式删除成功（本地网络已移除）。
	EventNetworkDeleted EventType = "network_deleted"
	// EventNetworkRemoved：本地移除了一个网络档案（未请求服务端删除）。
	EventNetworkRemoved EventType = "network_removed"
	// EventHostPresence：房主在线状态翻转（提示/日志用；界面以快照为准）。
	EventHostPresence EventType = "host_presence"
	// EventNotice：一般提示（例如房主对账时无法恢复的本地隧道登记）。
	EventNotice EventType = "notice"
	// EventVLAN：某网络的 VLAN/扩展状态变化（v0.2.5）：服务端 VLAN 能力获知/失效、房间/租约全量快照
	// （含 EVENT_VLAN_STATE 与 VLAN 请求响应）、自身租约出现/变更/消失、连接断开/重连导致数据面启用/停用。
	// Event.VLAN 与 Status.VLAN 为同一份最新 VLANStatus 全量快照（非增量）。
	EventVLAN EventType = "vlan"
)

// Event 是推送给订阅者（GUI/CLI）的变更通知。
// Status（若网络仍存在）是事件发生时对应网络的最新状态快照；Invites 在 EventInvite 时也是全量。
type Event struct {
	Type      EventType               `json:"type"`
	NetworkID string                  `json:"network_id,omitempty"`
	At        int64                   `json:"at"`
	Message   string                  `json:"message,omitempty"`
	Status    *NetworkStatus          `json:"status,omitempty"`
	Invites   []protocol.InviteRecord `json:"invites,omitempty"`
	Tray      *TunnelSwitchInfo       `json:"tray,omitempty"`
	VLAN      *VLANStatus             `json:"vlan,omitempty"` // EventVLAN 时非 nil：该网络最新 VLAN 全量状态
}

// ListenError 描述为某个非自有在线隧道建立回环映射监听失败（例如端口被其他程序占用）；后台会重试。
type ListenError struct {
	Protocol     string `json:"protocol"`
	ExternalPort int    `json:"external_port"`
	Address      string `json:"address"`
	Error        string `json:"error"`
}

// RelayErrorInfo 记录最近一次中继流被重置/本地拨号失败的原因（用于界面提示；不参与控制逻辑）。
type RelayErrorInfo struct {
	ServiceID string `json:"service_id"`
	Protocol  string `json:"protocol"`
	Code      uint64 `json:"code"`
	Text      string `json:"text"`
	Message   string `json:"message,omitempty"`
	At        int64  `json:"at"`
}

// OwnInviteInfo 是当前可分享的自己邀请码（含本地生成的 GLI2 完整文本；绝不包含他人密钥）。
// 只有当本机持有自己的 active 邀请密钥、且服务端当前确认记录仍 active 且未过期时才返回；否则 NetworkStatus.OwnInvite 为 nil。
type OwnInviteInfo struct {
	InviteID     string `json:"invite_id"`
	Code         string `json:"code"` // 完整 GLI2 邀请码文本（敏感：仅展示给创建者本人）
	TTLSeconds   int64  `json:"ttl_seconds"`
	ExpiresAt    int64  `json:"expires_at"` // Unix 秒；0 = 长期有效（仅房主/管理员）
	CreatedAt    int64  `json:"created_at"`
	NeverExpires bool   `json:"never_expires"`
	Expired      bool   `json:"expired"`
}

// Permissions 是按当前协议角色/身份/快照预计算的能力快照（服务端仍是最终权威）。
// 细粒度（针对某成员/某隧道）的判断可用 NetworkStatus 上的 CanXxx 方法。
type Permissions struct {
	Role              protocol.Role `json:"role"`
	CanCreateInvite   bool          `json:"can_create_invite"`
	AllowedTTLSeconds []int64       `json:"allowed_ttl_seconds,omitempty"`
	CanManageRoles    bool          `json:"can_manage_roles"`
	CanKickMembers    bool          `json:"can_kick_members"`
	CanCreateTunnel   bool          `json:"can_create_tunnel"`
	CanLockTunnels    bool          `json:"can_lock_tunnels"`
	CanUnlockTunnels  bool          `json:"can_unlock_tunnels"`
	CanDeleteNetwork  bool          `json:"can_delete_network"`
	CanShareInvite    bool          `json:"can_share_invite"`
	CanToggleTunnels  bool          `json:"can_toggle_tunnels"`
	// VLAN（v0.2.5，按当前协议角色预检；服务端仍为最终权威，且要求当前连接已连接且服务端支持 VLAN）。
	CanManageVLANRooms bool `json:"can_manage_vlan_rooms"` // 房主/管理员：创建/更新/删除房间
	CanJoinVLAN        bool `json:"can_join_vlan"`         // 房主/管理员/玩家：加入房间/变更租约（访客拒绝）
}

// NetworkStatus 是单个网络（房主网络或成员网络）的完整运行状态快照。
type NetworkStatus struct {
	NetworkID         string                  `json:"network_id"`
	Name              string                  `json:"name"`
	Role              string                  `json:"role"`    // 本地身份类型 "host" | "member"
	MyRole            protocol.Role           `json:"my_role"` // 当前协议角色：1 房主 / 2 管理员 / 3 玩家 / 4 访客；0=无有效成员身份
	MyMemberID        string                  `json:"my_member_id,omitempty"`
	ServerID          string                  `json:"server_id,omitempty"` // 服务器规范化地址（与 HostInfo.ServerAddress 一致）
	ServerAddress     string                  `json:"server_address"`
	ServerName        string                  `json:"server_name,omitempty"`        // 房主视角服务器备注名
	ServerFingerprint string                  `json:"server_fingerprint,omitempty"` // 已固定时 64 位 hex（非敏感）
	FingerprintPinned bool                    `json:"fingerprint_pinned"`
	LoopbackIP        string                  `json:"loopback_ip"`
	Enabled           bool                    `json:"enabled"`
	State             NetworkState            `json:"state"`
	Connected         bool                    `json:"connected"`
	HostOnline        bool                    `json:"host_online"` // 成员网络：房主在线（快照 host.online 且本连接在线）
	Terminal          bool                    `json:"terminal"`    // 终态：不会自动重连，需要用户处理
	ErrorCode         string                  `json:"error_code,omitempty"`
	ErrorMessage      string                  `json:"error_message,omitempty"`
	StatusMessage     string                  `json:"status_message,omitempty"` // 人类可读状态/错误说明（与 ErrorMessage 同步）
	DeviceName        string                  `json:"device_name"`              // 下方自动采集的只读设备名（非用户可编辑）
	HasSnapshot       bool                    `json:"has_snapshot"`
	Snapshot          protocol.NetworkState   `json:"snapshot"`
	Revision          uint64                  `json:"revision"`
	Invites           []protocol.InviteRecord `json:"invites"` // 按当前角色过滤的可见邀请元数据全量（永不含密钥/哈希）
	OwnInvite         *OwnInviteInfo          `json:"own_invite,omitempty"`
	Permissions       Permissions             `json:"permissions"`
	LastConnectedAt   int64                   `json:"last_connected_at,omitempty"`
	UpdatedAt         int64                   `json:"updated_at,omitempty"`
	ListenErrors      []ListenError           `json:"listen_errors,omitempty"`
	RelayErrors       []RelayErrorInfo        `json:"relay_errors,omitempty"`
	// VLAN 是 v0.2.5 可选 VLAN 扩展在该网络上的完整状态（能力/同步/房间与租约/自身租约/数据面是否可收发）；
	// 旧服务端/未连接时仍返回非 nil 的明确状态（Supported=false）。见 docs/client-v2-api.md §20。
	VLAN *VLANStatus `json:"vlan,omitempty"`
}

// IsHost 报告本地身份是否房主网络。
func (s NetworkStatus) IsHost() bool { return s.Role == string(config.RoleHost) }

// HostOnline 状态是否可用于提示。
func (s NetworkStatus) Online() bool { return s.State == StateOnline }

// ActorRole 返回当前协议角色（房主 1 / 成员 2..4；0=无有效成员身份）。
func (s NetworkStatus) ActorRole() protocol.Role { return s.MyRole }

// ActorMemberID 返回当前成员 ID（房主/无身份时为零值）。
func (s NetworkStatus) ActorMemberID() protocol.MemberID {
	if s.MyMemberID == "" {
		return protocol.MemberID{}
	}
	id, err := protocol.ParseMemberID(s.MyMemberID)
	if err != nil {
		return protocol.MemberID{}
	}
	return id
}

// MemberByID 在快照成员列表中查找成员。
func (s NetworkStatus) MemberByID(id protocol.MemberID) (protocol.Member, bool) {
	for _, m := range s.Snapshot.Members {
		if m.MemberID == id {
			return m, true
		}
	}
	return protocol.Member{}, false
}

// FindMember 按字符串 member_id 查找成员。
func (s NetworkStatus) FindMember(raw string) (protocol.Member, bool) {
	id, err := protocol.ParseMemberID(raw)
	if err != nil || id.IsZero() {
		return protocol.Member{}, false
	}
	return s.MemberByID(id)
}

// FindTunnel 按字符串 service_id 在快照中查找隧道。
func (s NetworkStatus) FindTunnel(raw string) (protocol.Tunnel, bool) {
	id, err := protocol.ParseServiceID(raw)
	if err != nil || id.IsZero() {
		return protocol.Tunnel{}, false
	}
	for _, t := range s.Snapshot.Tunnels {
		if t.ServiceID == id {
			return t, true
		}
	}
	return protocol.Tunnel{}, false
}

// OwnsTunnel 报告该隧道是否属于当前本机身份（房主网络：owner_type=="host"；成员网络：owner_type=="member" 且 owner_id==自己）。
func (s NetworkStatus) OwnsTunnel(t protocol.Tunnel) bool {
	if s.IsHost() {
		return t.OwnerType == protocol.OwnerTypeHost
	}
	return s.MyMemberID != "" && t.OwnerType == protocol.OwnerTypeMember && t.OwnerID.String() == s.MyMemberID
}

// TunnelOwnerRole 返回隧道所有者的当前角色（房主隧道为 RoleHost；成员隧道取快照成员当前角色，找不到返回 0）。
func (s NetworkStatus) TunnelOwnerRole(t protocol.Tunnel) protocol.Role {
	if t.OwnerType == protocol.OwnerTypeHost {
		return protocol.RoleHost
	}
	if m, ok := s.MemberByID(t.OwnerID); ok {
		return m.Role
	}
	return 0
}

// InviterExistsRole 返回邀请记录邀请者的当前存在性与角色（用于 CanRevokeInvite 与展示）。
func (s NetworkStatus) InviterExistsRole(rec protocol.InviteRecord) (exists bool, role protocol.Role) {
	if rec.InviterType == protocol.OwnerTypeHost {
		return s.IsHost() || s.HasSnapshot, protocol.RoleHost
	}
	if m, ok := s.MemberByID(rec.InviterID); ok {
		return true, m.Role
	}
	return false, 0
}

// InviterProfile 返回邀请者当前资料（用于界面按 inviter_id 关联展示）；房主用快照 Host。
// exists=false 表示邀请者已不在当前成员表（仅房主可见的历史记录）。
func (s NetworkStatus) InviterProfile(rec protocol.InviteRecord) (deviceName, nickname string, exists bool) {
	if rec.InviterType == protocol.OwnerTypeHost {
		return s.Snapshot.Host.DeviceName, s.Snapshot.Host.Nickname, true
	}
	if m, ok := s.MemberByID(rec.InviterID); ok {
		return m.DeviceName, m.Nickname, true
	}
	return "", "", false
}

// CanManageMember 报告当前身份是否可将 target 的当前角色改为 newRole（2/3/4）。
func (s NetworkStatus) CanManageMember(target protocol.Member, newRole protocol.Role) bool {
	return protocol.CanManageRole(s.MyRole, target.Role, newRole)
}

// CanKickMember 报告当前身份是否可踢出 target。
func (s NetworkStatus) CanKickMember(target protocol.Member) bool {
	return protocol.CanKickMember(s.MyRole, target.Role)
}

// CanEditTunnel 报告当前身份是否可修改该隧道参数（仅所有者、且非访客保留）。
func (s NetworkStatus) CanEditTunnel(t protocol.Tunnel) bool {
	return protocol.CanEditTunnel(s.MyRole, s.OwnsTunnel(t)) && !t.GuestRetained
}

// CanDeleteTunnel 报告当前身份是否可删除该隧道。
func (s NetworkStatus) CanDeleteTunnel(t protocol.Tunnel) bool {
	return protocol.CanDeleteTunnel(s.MyRole, s.OwnsTunnel(t), s.TunnelOwnerRole(t))
}

// CanLockTunnel 报告当前身份是否可对该隧道施加禁用锁定。
func (s NetworkStatus) CanLockTunnel(t protocol.Tunnel) bool {
	if !protocol.CanLockTunnel(s.MyRole, s.TunnelOwnerRole(t)) {
		return false
	}
	if t.Lock != nil && s.MyRole == protocol.RoleAdmin && t.Lock.Level != protocol.LockLevelAdmin {
		return false // 管理员不能覆盖/升级房主锁
	}
	return true
}

// CanUnlockTunnel 报告当前身份是否可解除该隧道的锁。
func (s NetworkStatus) CanUnlockTunnel(t protocol.Tunnel) bool {
	if t.Lock == nil {
		return false
	}
	return protocol.CanUnlockLevel(s.MyRole, t.Lock.Level)
}

// CanSetTunnelEnabled 报告当前身份/状态是否可把该隧道 owner enabled 设为 enabled。
// 停用：仅所有者本人且非访客保留（被锁/配额禁用也允许停用）。启用：所有者本人、非访客保留、无锁、非配额禁用，且当前角色允许。
func (s NetworkStatus) CanSetTunnelEnabled(t protocol.Tunnel, enabled bool) bool {
	if !s.OwnsTunnel(t) || t.GuestRetained || !protocol.CanCreateTunnel(s.MyRole) {
		return false
	}
	if !enabled {
		return true
	}
	return t.Lock == nil && !t.QuotaDisabled
}

// CanRevokeInvite 报告当前身份是否可撤销该邀请记录（可见范围且记录为 active）。
func (s NetworkStatus) CanRevokeInvite(rec protocol.InviteRecord) bool {
	if rec.Status != protocol.InviteStatusActive {
		return false
	}
	exists, role := s.InviterExistsRole(rec)
	return protocol.CanSeeInvite(s.MyRole, s.ActorMemberID(), rec, exists, role)
}

// TunnelSwitchInfo 是托盘“切换所有自建隧道”的当前状态（跨所有已连接网络，仅基于最新快照中的自有隧道）。
type TunnelSwitchInfo struct {
	Action         string `json:"action"`           // 下一次切换会执行的动作："disable" | "enable" | "none"
	WillDisable    bool   `json:"will_disable"`     // true=存在已启用的自有非保留隧道（切换会全部停用）；false=否则
	CanToggle      bool   `json:"can_toggle"`       // 是否存在可操作的隧道（否则托盘菜单应置灰）
	Label          string `json:"label"`            // "关闭所有隧道" / "开启所有隧道" / ""（不可操作）
	EnabledCount   int    `json:"enabled_count"`    // 自有、非访客保留且 enabled==true 的隧道数（停用目标数）
	EligibleCount  int    `json:"eligible_count"`   // 全部自有可启停隧道已停用时，可被启用（无锁/非配额禁用/角色允许）的隧道数
	OwnTunnelCount int    `json:"own_tunnel_count"` // 已连接网络快照中自有隧道总数（含访客保留/被锁/配额禁用）
}

// ToggleItem 是批量切换中单条隧道的处理结果。
type ToggleItem struct {
	NetworkID string `json:"network_id"`
	ServiceID string `json:"service_id"`
	Name      string `json:"name,omitempty"`
	Action    string `json:"action"`  // "enabled" | "disabled"（本次请求的目标状态）
	Outcome   string `json:"outcome"` // "ok" | "skipped" | "failed"
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
}

// ToggleResult 是 ToggleAllTunnels 的结构化结果：逐隧道结果以服务端响应/事件为准，部分失败不伪造成全部成功。
type ToggleResult struct {
	Action         string           `json:"action"` // 实际执行的动作："disabled" | "enabled" | "none"
	Items          []ToggleItem     `json:"items"`
	SucceededCount int              `json:"succeeded_count"`
	FailedCount    int              `json:"failed_count"`
	SkippedCount   int              `json:"skipped_count"`
	Tray           TunnelSwitchInfo `json:"tray"` // 结果后的 TunnelSwitchState()
}

// Subscribe 订阅事件。返回的通道在 Close 时关闭；缓冲满时丢弃事件（可随时调用 Status 取最新状态）。
func (m *Manager) Subscribe() <-chan Event {
	buf := m.opts.EventBuffer
	ch := make(chan Event, buf)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		close(ch)
		return ch
	}
	m.subs[ch] = struct{}{}
	m.mu.Unlock()
	return ch
}

// Unsubscribe 取消订阅并关闭通道。重复调用安全。
func (m *Manager) Unsubscribe(ch <-chan Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for c := range m.subs {
		if c == ch {
			delete(m.subs, c)
			close(c)
			return
		}
	}
}

// notifyLocked 唤醒 WaitReady/ConnectNetwork 等待者并产生一个变更序号（调用方须持有 m.mu）。
func (m *Manager) notifyLocked() {
	close(m.changeCh)
	m.changeCh = make(chan struct{})
}

// emitLocked 向订阅者非阻塞广播事件；自动填充 At/Status/Invites/Tray（调用方须持有 m.mu）。
func (m *Manager) emitLocked(ev Event) {
	if len(m.subs) == 0 {
		return
	}
	if ev.At == 0 {
		ev.At = m.nowUnix()
	}
	if ev.NetworkID != "" {
		if nid, err := protocol.ParseNetworkID(ev.NetworkID); err == nil {
			if st, ok := m.statusLocked(nid); ok {
				st.UpdatedAt = ev.At
				ev.Status = &st
				if ev.Type == EventInvite && ev.Invites == nil {
					ev.Invites = append([]protocol.InviteRecord{}, st.Invites...)
				}
				if ev.Type == EventVLAN && ev.VLAN == nil && st.VLAN != nil {
					v := *st.VLAN
					ev.VLAN = &v
				}
			}
		}
	}
	for ch := range m.subs {
		select {
		case ch <- ev:
		default:
			// 缓冲满：丢弃最旧事件后投递最新事件（保证托盘/终态等关键变化不被饿死）。
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
	}
}

// emitTrayIfChangedLocked 在托盘批量开关状态变化时广播 EventTray（调用方须持有 m.mu）。
func (m *Manager) emitTrayIfChangedLocked() {
	info := m.tunnelSwitchInfoLocked()
	if info == m.lastTray {
		return
	}
	m.lastTray = info
	cp := info
	m.emitLocked(Event{Type: EventTray, Tray: &cp})
}

func (m *Manager) nowUnix() int64 { return m.opts.Now().Unix() }

// serverNowUnix 返回估计的服务端当前时间（本地时钟 + 最近一次 SERVER_HELLO/响应中的偏移）。
func (m *Manager) serverNowUnix() int64 { return m.nowUnix() + m.serverOffset }

func hostKeyHint(canonical string) string {
	const prefix = "glhost_"
	if len(canonical) <= len(prefix)+4 {
		return "glhost_••••"
	}
	return prefix + "••••" + canonical[len(canonical)-4:]
}

// allowedInviteTTLs 返回某角色可选的邀请有效期（秒）；访客/非法角色返回 nil。
func allowedInviteTTLs(role protocol.Role) []int64 {
	switch role {
	case protocol.RoleHost, protocol.RoleAdmin:
		return []int64{protocol.InviteTTLNeverSeconds, protocol.InviteTTL1DaySeconds, protocol.InviteTTL3DaysSeconds, protocol.InviteTTL7DaysSeconds}
	case protocol.RolePlayer:
		return []int64{protocol.InviteTTLPlayerSeconds}
	default:
		return nil
	}
}

func permissionsForStatus(st NetworkStatus) Permissions {
	role := st.MyRole
	vlanSupported := st.VLAN != nil && st.VLAN.Supported && st.VLAN.Connected
	p := Permissions{
		Role:               role,
		CanCreateInvite:    protocol.CanCreateInvite(role),
		AllowedTTLSeconds:  allowedInviteTTLs(role),
		CanManageRoles:     role == protocol.RoleHost || role == protocol.RoleAdmin,
		CanKickMembers:     role == protocol.RoleHost || role == protocol.RoleAdmin,
		CanCreateTunnel:    protocol.CanCreateTunnel(role),
		CanLockTunnels:     role == protocol.RoleHost || role == protocol.RoleAdmin,
		CanUnlockTunnels:   role == protocol.RoleHost || role == protocol.RoleAdmin,
		CanDeleteNetwork:   st.IsHost(),
		CanShareInvite:     protocol.CanCreateInvite(role),
		CanManageVLANRooms: vlanSupported && protocol.CanManageVLANRooms(role),
		CanJoinVLAN:        vlanSupported && protocol.CanJoinVLAN(role),
	}
	if st.HasSnapshot && st.Connected {
		info := tunnelSwitchForStatus(st)
		p.CanToggleTunnels = info.CanToggle
	}
	return p
}

// tunnelSwitchForStatus 计算单个网络对托盘批量开关的贡献（仅自有非保留隧道）。
func tunnelSwitchForStatus(st NetworkStatus) (info TunnelSwitchInfo) {
	if !st.HasSnapshot {
		return info
	}
	for _, t := range st.Snapshot.Tunnels {
		if !st.OwnsTunnel(t) {
			continue
		}
		info.OwnTunnelCount++
		if t.GuestRetained {
			continue
		}
		if t.Enabled {
			info.EnabledCount++
			continue
		}
		if st.MyRole != protocol.RoleGuest && t.Lock == nil && !t.QuotaDisabled {
			info.EligibleCount++
		}
	}
	return info
}

// statusMessageFor 生成人类可读的状态说明（无错误时的提示）。
func statusMessageFor(st NetworkStatus) string {
	switch {
	case st.ErrorMessage != "":
		return st.ErrorMessage
	case st.State == StateOnline && st.IsHost():
		return "在线：网络已打开"
	case st.State == StateOnline && !st.IsHost():
		if st.Snapshot.Host.Online {
			return "在线：已连接中继"
		}
		return "在线：房主离线（成员自有隧道仍可使用）"
	case st.State == StateConnecting:
		return "正在连接…"
	case st.State == StateReconnecting:
		return "连接已断开，正在自动重连…"
	case st.State == StateStopped:
		if !st.Enabled {
			return "已停止"
		}
		return "未启动"
	case st.State == StateError:
		if st.ErrorCode != "" {
			if t := apiErrorText(st.ErrorCode); t != "" {
				return t
			}
		}
		return "发生错误"
	}
	return ""
}

// sortedListenErrors 把监听错误映射转为排序切片。
func sortedListenErrors(m map[listenerKey]ListenError) []ListenError {
	if len(m) == 0 {
		return nil
	}
	out := make([]ListenError, 0, len(m))
	for _, le := range m {
		out = append(out, le)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Protocol != out[j].Protocol {
			return out[i].Protocol < out[j].Protocol
		}
		return out[i].ExternalPort < out[j].ExternalPort
	})
	return out
}
