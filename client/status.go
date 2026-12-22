package client

import (
	"net"
	"sort"
	"strconv"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// NetworkState 是网络的运行状态。
type NetworkState string

const (
	// StateStopped：未启动（用户停止或尚未启动）。
	StateStopped NetworkState = "stopped"
	// StateConnecting：正在建立首次连接。
	StateConnecting NetworkState = "connecting"
	// StateOnline：已连接并完成认证（房主：房间已打开并对账；成员：回环监听已就绪）。
	// 成员网络在房主离线期间仍为 online，此时 HostOnline=false。
	StateOnline NetworkState = "online"
	// StateReconnecting：连接断开或首次连接失败，正按退避策略自动重连。
	StateReconnecting NetworkState = "reconnecting"
	// StateError：终态错误，已停止自动重连，需要用户处理（ErrorCode/ErrorMessage 说明原因）。
	StateError NetworkState = "error"
)

// EventType 是 Manager 推送的事件类型。
type EventType string

const (
	// EventStatus：网络状态变化（连接/重连/在线/错误/房主在线状态等）。
	EventStatus EventType = "status"
	// EventRoom：房间快照更新（服务增删、成员上下线、邀请码摘要变化）。
	EventRoom EventType = "room"
	// EventInvite：房主邀请码已生成/更换。
	EventInvite EventType = "invite"
	// EventKicked：当前成员被房主踢出（终态）。
	EventKicked EventType = "kicked"
	// EventRoomClosed：成员所在房间被房主关闭（终态）。
	EventRoomClosed EventType = "room_closed"
	// EventGoingAway：服务端通知即将停机/重启（客户端随后自动重连）。
	EventGoingAway EventType = "going_away"
)

// Event 是推送给订阅者（GUI/CLI）的变更通知。Status 是事件发生时对应网络的最新状态快照。
type Event struct {
	Type          EventType      `json:"type"`
	NetworkID     string         `json:"network_id,omitempty"`
	ServerAddress string         `json:"server_address,omitempty"`
	At            int64          `json:"at"`
	Message       string         `json:"message,omitempty"`
	Status        *NetworkStatus `json:"status,omitempty"`
}

// ServiceStatus 是单个服务的展示/运行状态。
//   - 房主视角：LocalPort 是房主本机 127.0.0.1 上的目标端口，ExternalPort 是成员侧对外端口；
//   - 成员视角：LocalPort/ExternalPort 来自房间快照，ListenAddress 是成员本机回环监听地址
//     （127.77.x.y:external_port），Listening 表示该监听当前是否已就绪。
type ServiceStatus struct {
	ServiceID     string `json:"service_id"`
	Name          string `json:"name"`
	Protocol      string `json:"protocol"`
	LocalPort     int    `json:"local_port"`
	ExternalPort  int    `json:"external_port"`
	ListenAddress string `json:"listen_address,omitempty"`
	Listening     bool   `json:"listening,omitempty"`
}

// ListenError 描述成员侧某个回环监听失败（例如端口被其他程序占用）。
type ListenError struct {
	Protocol     string `json:"protocol"`
	ExternalPort int    `json:"external_port"`
	Address      string `json:"address"`
	Error        string `json:"error"`
}

// InviteStatus 是房主当前邀请码的非敏感状态（不包含邀请密钥明文）。
type InviteStatus struct {
	// Configured：本机持有当前邀请码摘要（可显示有效期）。
	Configured bool `json:"configured"`
	// Available：本机持有邀请密钥，可调用 CurrentInvite 重新得到完整邀请码。
	Available    bool  `json:"available"`
	ExpiresAt    int64 `json:"expires_at"` // Unix 秒；0 = 长期有效
	NeverExpires bool  `json:"never_expires"`
	Expired      bool  `json:"expired"` // 按本机时钟判断，仅作提示；服务端为权威
	UpdatedAt    int64 `json:"updated_at,omitempty"`
}

// NetworkStatus 是单个网络（房主网络或成员网络）的完整运行状态快照。
type NetworkStatus struct {
	NetworkID         string            `json:"network_id"`
	Name              string            `json:"name"`
	Role              string            `json:"role"` // "host" | "member"
	State             NetworkState      `json:"state"`
	Enabled           bool              `json:"enabled"`
	ServerAddress     string            `json:"server_address"`
	ServerFingerprint string            `json:"server_fingerprint,omitempty"`
	FingerprintPinned bool              `json:"fingerprint_pinned"`
	LoopbackIP        string            `json:"loopback_ip"`
	Connected         bool              `json:"connected"`
	HostOnline        bool              `json:"host_online"`
	RoomName          string            `json:"room_name,omitempty"`
	Revision          uint64            `json:"revision"`
	Services          []ServiceStatus   `json:"services"`
	Members           []protocol.Member `json:"members,omitempty"`
	Invite            *InviteStatus     `json:"invite,omitempty"`
	MemberID          string            `json:"member_id,omitempty"`
	DeviceName        string            `json:"device_name,omitempty"`
	ErrorCode         string            `json:"error_code,omitempty"`
	ErrorMessage      string            `json:"error_message,omitempty"`
	// Removed：本设备已被移出（被踢/吊销），需房主更换邀请码后重新导入。
	Removed bool `json:"removed,omitempty"`
	// NeedsInvite：当前邀请码已过期/失效（未加入成功的设备），需新邀请码。
	NeedsInvite bool `json:"needs_invite,omitempty"`
	// RoomClosed：房间已被房主关闭，需新邀请码。
	RoomClosed      bool          `json:"room_closed,omitempty"`
	LastConnectedAt int64         `json:"last_connected_at,omitempty"`
	ListenErrors    []ListenError `json:"listen_errors,omitempty"`
	UpdatedAt       int64         `json:"updated_at,omitempty"` // 本状态快照生成时间（Unix 秒）
}

// HostInfo 是房主视角某个服务器的概览。
type HostInfo struct {
	ServerAddress      string   `json:"server_address"`
	ServerName         string   `json:"server_name,omitempty"` // 备注名（用户可改）
	ServerFingerprint  string   `json:"server_fingerprint,omitempty"`
	FingerprintPinned  bool     `json:"fingerprint_pinned"`
	PendingFingerprint string   `json:"pending_fingerprint,omitempty"` // 已探测但尚未确认的指纹
	Pending            bool     `json:"pending"`
	HostKeyHint        string   `json:"host_key_hint,omitempty"` // 脱敏提示，如 "glhost_••••abcd"，绝不回显明文
	HostKeyID          string   `json:"host_key_id,omitempty"`   // 公钥短标识（16 位 hex）
	HasHostKey         bool     `json:"has_host_key"`
	NetworkIDs         []string `json:"network_ids"`
	CreatedAt          int64    `json:"created_at,omitempty"`
}

// listenerKey 标识成员侧一个回环监听（协议 + 对外端口；地址固定为本网络的 LoopbackIP）。
type listenerKey struct {
	Protocol     string
	ExternalPort int
}

// netRuntime 是 Manager 侧保存的网络运行态（由各会话更新，供 Status 汇总）。
type netRuntime struct {
	state           NetworkState
	errCode         string
	errMsg          string
	errCause        error // 终态错误的底层原因（保留错误链，如 transport.ErrFingerprintMismatch）
	connected       bool
	online          bool
	hostOnline      bool
	hasSnapshot     bool
	snapshot        protocol.RoomState
	appliedRevision uint64
	lastConnectedAt int64
	listening       map[listenerKey]bool
	listenErrs      map[listenerKey]string
	updatedAt       int64
}

// Subscribe 订阅事件。返回的通道在 Close 时关闭；缓冲满时事件会被丢弃（可随时调用 Status 取最新状态）。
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

// notifyLocked 唤醒 WaitReady 等待者并产生一个变更序号（调用方须持有 m.mu）。
func (m *Manager) notifyLocked() {
	close(m.changeCh)
	m.changeCh = make(chan struct{})
}

// emitLocked 向订阅者非阻塞广播事件；自动填充 At/Status。
func (m *Manager) emitLocked(ev Event) {
	if m.closed {
		return
	}
	if ev.At == 0 {
		ev.At = m.opts.Now().Unix()
	}
	if ev.NetworkID != "" {
		if nid, err := protocol.ParseNetworkID(ev.NetworkID); err == nil {
			if st, ok := m.statusLocked(nid); ok {
				st.UpdatedAt = ev.At
				ev.Status = &st
				if ev.ServerAddress == "" {
					ev.ServerAddress = st.ServerAddress
				}
			}
		}
	}
	for ch := range m.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (m *Manager) hostProfileLocked(addr string) *config.HostProfile {
	for i := range m.cfg.Hosts {
		if m.cfg.Hosts[i].ServerAddress == addr {
			return &m.cfg.Hosts[i]
		}
	}
	return nil
}

func (m *Manager) networkIndexLocked(nid protocol.NetworkID) int {
	for i := range m.cfg.Networks {
		if m.cfg.Networks[i].NetworkID == nid {
			return i
		}
	}
	return -1
}

func hostKeyHint(canonical string) string {
	const prefix = "glhost_"
	if len(canonical) <= len(prefix)+4 {
		return "glhost_••••"
	}
	return prefix + "••••" + canonical[len(canonical)-4:]
}

// statusLocked 汇总单个网络的状态（调用方须持有 m.mu）。
func (m *Manager) statusLocked(nid protocol.NetworkID) (NetworkStatus, bool) {
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return NetworkStatus{}, false
	}
	return m.statusForProfileLocked(m.cfg.Networks[idx]), true
}

func (m *Manager) statusForProfileLocked(p config.NetworkProfile) NetworkStatus {
	now := m.opts.Now().Unix()
	nidStr := p.NetworkID.String()
	st := NetworkStatus{
		NetworkID:     nidStr,
		Name:          p.Name,
		Role:          string(p.Role),
		State:         StateStopped,
		Enabled:       p.Enabled,
		ServerAddress: p.ServerAddress,
		LoopbackIP:    p.LoopbackIP,
		Services:      []ServiceStatus{},
		UpdatedAt:     now,
	}
	rt := m.runtime[p.NetworkID]
	flags := m.flags.Networks[nidStr]
	if flags != nil {
		st.Removed = flags.Removed
		st.NeedsInvite = flags.NeedsInvite
		st.RoomClosed = flags.RoomClosed
	}

	switch p.Role {
	case config.RoleHost:
		fp := p.ServerFingerprint
		if hp := m.hostProfileLocked(p.ServerAddress); hp != nil {
			fp = hp.ServerFingerprint
		}
		st.FingerprintPinned = !fp.IsZero()
		if !fp.IsZero() {
			st.ServerFingerprint = fp.String()
		}
		// 房主视角服务列表来自本地声明（期望状态）。
		for _, sp := range p.Services {
			st.Services = append(st.Services, ServiceStatus{
				ServiceID:    sp.ServiceID.String(),
				Name:         sp.Name,
				Protocol:     sp.Protocol,
				LocalPort:    sp.LocalPort,
				ExternalPort: sp.ExternalPort,
			})
		}
		// 邀请码状态（只读非敏感摘要）。
		inv := &InviteStatus{}
		if p.Invite != nil {
			inv.Configured = true
			inv.ExpiresAt = p.Invite.ExpiresAt
			inv.NeverExpires = p.Invite.ExpiresAt == 0
			inv.Expired = p.Invite.ExpiresAt != 0 && now >= p.Invite.ExpiresAt
			inv.UpdatedAt = p.Invite.UpdatedAt
		}
		key := m.secrets.InviteKeys[nidStr]
		inv.Available = inv.Configured && !key.IsZero()
		st.Invite = inv

		if rt != nil {
			st.State = rt.state
			st.Connected = rt.connected
			st.HostOnline = rt.connected && rt.online
			st.ErrorCode = rt.errCode
			st.ErrorMessage = rt.errMsg
			st.LastConnectedAt = rt.lastConnectedAt
			if rt.hasSnapshot {
				st.RoomName = rt.snapshot.Name
				st.Revision = rt.snapshot.Revision
				st.Members = append([]protocol.Member(nil), rt.snapshot.Members...)
			}
			if rt.updatedAt != 0 {
				st.UpdatedAt = rt.updatedAt
			}
		}

	case config.RoleMember:
		fp := p.ServerFingerprint
		st.FingerprintPinned = !fp.IsZero()
		if !fp.IsZero() {
			st.ServerFingerprint = fp.String()
		}
		st.DeviceName = p.DeviceName
		if !p.MemberID.IsZero() {
			st.MemberID = p.MemberID.String()
		}
		// 持久化的失效标志在没有运行态时同样呈现为终态错误。
		if flags != nil {
			switch {
			case flags.Removed:
				st.State = StateError
				st.ErrorCode = flags.RemovedReason
				if st.ErrorCode == "" {
					st.ErrorCode = ErrCodeDeviceRevoked
				}
				st.ErrorMessage = "你已被房主移出该网络，已停止自动重连；请联系房主获取新的邀请码后重新导入"
			case flags.RoomClosed:
				st.State = StateError
				st.ErrorCode = ErrCodeRoomClosed
				st.ErrorMessage = "房主已关闭房间，已停止自动重连；如需再次加入请联系房主获取新的邀请码"
			case flags.NeedsInvite:
				st.State = StateError
				st.ErrorCode = flags.NeedsInviteReason
				if st.ErrorCode == "" {
					st.ErrorCode = protocol.CodeInviteExpired
				}
				if st.ErrorCode == protocol.CodeInviteExpired {
					st.ErrorMessage = "邀请码已过期，无法加入；请联系房主获取新的邀请码"
				} else {
					st.ErrorMessage = "邀请码已失效（可能已被房主更换）；请联系房主获取新的邀请码"
				}
			}
		}
		if rt != nil {
			st.State = rt.state
			if st.State == "" {
				st.State = StateStopped
			}
			st.Connected = rt.connected
			st.ErrorCode = rt.errCode
			st.ErrorMessage = rt.errMsg
			st.LastConnectedAt = rt.lastConnectedAt
			if rt.hasSnapshot {
				st.RoomName = rt.snapshot.Name
				st.Revision = rt.snapshot.Revision
				st.HostOnline = rt.connected && rt.snapshot.HostOnline
				st.Members = append([]protocol.Member(nil), rt.snapshot.Members...)
				svcs := make([]protocol.Service, len(rt.snapshot.Services))
				copy(svcs, rt.snapshot.Services)
				sort.SliceStable(svcs, func(i, j int) bool { return svcs[i].ServiceID.String() < svcs[j].ServiceID.String() })
				for _, svc := range svcs {
					if err := svc.Validate(); err != nil {
						continue
					}
					key := listenerKey{Protocol: svc.Protocol, ExternalPort: svc.ExternalPort}
					addr := net.JoinHostPort(p.LoopbackIP, strconv.Itoa(svc.ExternalPort))
					st.Services = append(st.Services, ServiceStatus{
						ServiceID:     svc.ServiceID.String(),
						Name:          svc.Name,
						Protocol:      svc.Protocol,
						LocalPort:     svc.LocalPort,
						ExternalPort:  svc.ExternalPort,
						ListenAddress: addr,
						Listening:     rt.connected && rt.listening[key],
					})
				}
				if rt.connected && len(rt.listenErrs) > 0 {
					keys := make([]listenerKey, 0, len(rt.listenErrs))
					for k := range rt.listenErrs {
						keys = append(keys, k)
					}
					sort.Slice(keys, func(i, j int) bool {
						if keys[i].Protocol != keys[j].Protocol {
							return keys[i].Protocol < keys[j].Protocol
						}
						return keys[i].ExternalPort < keys[j].ExternalPort
					})
					for _, k := range keys {
						st.ListenErrors = append(st.ListenErrors, ListenError{
							Protocol:     k.Protocol,
							ExternalPort: k.ExternalPort,
							Address:      net.JoinHostPort(p.LoopbackIP, strconv.Itoa(k.ExternalPort)),
							Error:        rt.listenErrs[k],
						})
					}
				}
			}
			if rt.updatedAt != 0 {
				st.UpdatedAt = rt.updatedAt
			}
		}
	}
	return st
}

// Status 返回指定网络的当前状态快照。
func (m *Manager) Status(networkID string) (NetworkStatus, bool) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil {
		return NetworkStatus{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked(nid)
}

// Statuses 返回所有网络的状态快照（按配置顺序）。
func (m *Manager) Statuses() []NetworkStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]NetworkStatus, 0, len(m.cfg.Networks))
	for _, p := range m.cfg.Networks {
		out = append(out, m.statusForProfileLocked(p))
	}
	return out
}

// HostInfo 返回房主视角某个服务器的概览；未知服务器返回 false。
func (m *Manager) HostInfo(rawAddress string) (HostInfo, bool) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return HostInfo{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hostInfoLocked(addr), m.hostProfileLocked(addr) != nil
}

func (m *Manager) hostInfoLocked(addr string) HostInfo {
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return HostInfo{}
	}
	info := HostInfo{
		ServerAddress:     hp.ServerAddress,
		ServerName:        hp.ServerName,
		FingerprintPinned: !hp.ServerFingerprint.IsZero(),
		HasHostKey:        false,
		NetworkIDs:        []string{},
		CreatedAt:         hp.CreatedAt,
	}
	if info.FingerprintPinned {
		info.ServerFingerprint = hp.ServerFingerprint.String()
	}
	if pending, ok := m.pendingTOFU[addr]; ok {
		info.Pending = true
		info.PendingFingerprint = pending.String()
	}
	if key := m.secrets.HostKeyFor(addr); key != "" {
		info.HasHostKey = true
		info.HostKeyHint = hostKeyHint(key)
		if raw, err := protocol.ParseHostKey(key); err == nil {
			info.HostKeyID = protocol.HostKeyID(protocol.HostPublicKeyFromRaw(raw))
		}
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == addr {
			info.NetworkIDs = append(info.NetworkIDs, n.NetworkID.String())
		}
	}
	return info
}

// HostInfos 返回全部房主服务器概览（按配置顺序）。
func (m *Manager) HostInfos() []HostInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]HostInfo, 0, len(m.cfg.Hosts))
	for i := range m.cfg.Hosts {
		out = append(out, m.hostInfoLocked(m.cfg.Hosts[i].ServerAddress))
	}
	return out
}

// nowUnix 返回当前 Unix 秒（测试可注入时钟）。
func (m *Manager) nowUnix() int64 { return m.opts.Now().Unix() }

// freshSnapshot 返回房间快照的深拷贝（服务/成员切片不共享底层数组）。
func freshSnapshot(r protocol.RoomState) protocol.RoomState {
	out := r
	out.Services = append([]protocol.Service(nil), r.Services...)
	out.Members = append([]protocol.Member(nil), r.Members...)
	if r.Invite != nil {
		inv := *r.Invite
		out.Invite = &inv
	}
	return out
}

// timeNow 抽象便于测试替换（仅内部使用）。
var timeNow = time.Now
