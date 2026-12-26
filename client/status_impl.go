package client

import (
	"sort"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// statusLocked 汇总单个网络的状态（调用方须持有 m.mu）。
func (m *Manager) statusLocked(nid protocol.NetworkID) (NetworkStatus, bool) {
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return NetworkStatus{}, false
	}
	return m.statusForProfileLocked(m.cfg.Networks[idx]), true
}

// statusForProfileLocked 由配置档案 + 运行态构造完整 NetworkStatus（调用方须持有 m.mu）。
func (m *Manager) statusForProfileLocked(p config.NetworkProfile) NetworkStatus {
	now := m.nowUnix()
	nidStr := p.NetworkID.String()
	st := NetworkStatus{
		NetworkID:     nidStr,
		Name:          p.Name,
		Role:          string(p.Role),
		ServerAddress: p.ServerAddress,
		ServerID:      p.ServerAddress,
		LoopbackIP:    p.LoopbackIP,
		Enabled:       p.Enabled,
		State:         StateStopped,
		DeviceName:    m.deviceName,
		Invites:       []protocol.InviteRecord{},
		UpdatedAt:     now,
	}
	fp := p.ServerFingerprint
	if p.Role == config.RoleHost {
		st.MyRole = protocol.RoleHost
		if hp := m.hostProfileLocked(p.ServerAddress); hp != nil {
			fp = hp.ServerFingerprint
			st.ServerName = hp.ServerName
		}
	} else {
		st.MyRole = p.MemberRole
		if !p.MemberID.IsZero() {
			st.MyMemberID = p.MemberID.String()
		}
	}
	st.FingerprintPinned = !fp.IsZero()
	if !fp.IsZero() {
		st.ServerFingerprint = fp.String()
	}

	// 持久化终态（重启后无运行态时也展示）。
	if tf := m.state.terminal(nidStr); tf != nil {
		st.Terminal = true
		st.State = StateError
		st.ErrorCode = tf.Code
		st.ErrorMessage = tf.Message
		if st.ErrorMessage == "" {
			st.ErrorMessage = apiErrorText(tf.Code)
		}
	}

	if rt := m.runtime[p.NetworkID]; rt != nil {
		if rt.state != "" {
			st.State = rt.state
			st.Terminal = rt.terminal
			st.ErrorCode = rt.errCode
			st.ErrorMessage = rt.errMsg
			if st.ErrorMessage == "" && rt.errCode != "" {
				if t := apiErrorText(rt.errCode); t != "" {
					st.ErrorMessage = t
				}
			}
			if !rt.terminal && rt.state != StateError {
				st.ErrorCode = ""
				st.ErrorMessage = ""
			}
		}
		st.Connected = rt.connected
		st.HasSnapshot = rt.hasSnapshot
		if rt.hasSnapshot {
			st.Snapshot = cloneStatusSnapshot(rt.snapshot)
			st.Revision = rt.snapshot.Revision
			st.HostOnline = rt.connected && rt.snapshot.Host.Online
		}
		if len(rt.invites) > 0 {
			// 读取时按当前角色/最新快照再过滤一次（服务端已按角色过滤并全量下发；这里保证角色变更
			// 与随后的邀请全量事件之间的短暂窗口内也不会展示越权记录，见 visibleInvitesForStatusLocked）。
			st.Invites = m.visibleInvitesForStatusLocked(p, rt)
		}
		st.LastConnectedAt = rt.lastConnectedAt
		if rt.updatedAt != 0 {
			st.UpdatedAt = rt.updatedAt
		}
		st.ListenErrors = sortedListenErrors(rt.listenErrs)
		if len(rt.relayErrs) > 0 {
			list := make([]RelayErrorInfo, 0, len(rt.relayErrs))
			for _, re := range rt.relayErrs {
				list = append(list, re)
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ServiceID < list[j].ServiceID })
			st.RelayErrors = list
		}
	}
	if st.State == "" {
		st.State = StateStopped
	}
	st.OwnInvite = m.ownInviteInfoLocked(p, m.runtime[p.NetworkID])
	vlan := m.vlanStatusLocked(p, m.runtime[p.NetworkID])
	st.VLAN = &vlan
	st.Permissions = permissionsForStatus(st)
	st.StatusMessage = statusMessageFor(st)
	if st.StatusMessage == "" && st.State == StateError {
		st.StatusMessage = "发生错误"
	}
	if st.ErrorMessage == "" {
		st.ErrorMessage = ""
	}
	return st
}

// ownInviteInfoLocked 生成当前可分享的自己邀请码（含本地密钥编码的 GLI2 文本）；不可用时返回 nil。
// 只有服务端当前确认该记录仍 active 且未过期、且本地持有对应明文密钥时才返回（绝不展示他人邀请码）。
func (m *Manager) ownInviteInfoLocked(p config.NetworkProfile, rt *netRuntime) *OwnInviteInfo {
	if rt == nil || !rt.connected || p.OwnInvite == nil {
		return nil
	}
	nidStr := p.NetworkID.String()
	key, ok := m.secrets.InviteKeys[nidStr]
	if !ok || key.IsZero() {
		return nil
	}
	var rec *protocol.InviteRecord
	for i := range rt.invites {
		if rt.invites[i].InviteID == p.OwnInvite.InviteID {
			r := rt.invites[i]
			rec = &r
			break
		}
	}
	if rec == nil || rec.Status != protocol.InviteStatusActive {
		return nil
	}
	role := m.actorRoleLocked(&p)
	if !protocol.CanCreateInvite(role) || !protocol.InviteTTLAllowed(role, rec.TTLSeconds) {
		return nil
	}
	if rec.ExpiresAt != 0 && m.serverNowUnix() >= rec.ExpiresAt {
		return nil
	}
	fp := p.ServerFingerprint
	if p.Role == config.RoleHost {
		if hp := m.hostProfileLocked(p.ServerAddress); hp != nil {
			fp = hp.ServerFingerprint
		}
	}
	code, err := invite.Encode(invite.Invite{
		ServerAddress:   p.ServerAddress,
		CertFingerprint: fp,
		NetworkID:       p.NetworkID,
		InviteKey:       key,
		ExpiresAt:       rec.ExpiresAt,
	})
	if err != nil {
		return nil
	}
	return &OwnInviteInfo{
		InviteID:     rec.InviteID.String(),
		Code:         code,
		TTLSeconds:   rec.TTLSeconds,
		ExpiresAt:    rec.ExpiresAt,
		CreatedAt:    rec.CreatedAt,
		NeverExpires: rec.ExpiresAt == 0,
		Expired:      false,
	}
}

// tunnelSwitchInfoLocked 计算托盘批量开关的当前状态（调用方须持有 m.mu）。
func (m *Manager) tunnelSwitchInfoLocked() TunnelSwitchInfo {
	info := TunnelSwitchInfo{}
	for i := range m.cfg.Networks {
		st := m.statusForProfileLocked(m.cfg.Networks[i])
		if !st.HasSnapshot || !st.Connected || st.State != StateOnline {
			continue
		}
		part := tunnelSwitchForStatus(st)
		info.EnabledCount += part.EnabledCount
		info.EligibleCount += part.EligibleCount
		info.OwnTunnelCount += part.OwnTunnelCount
	}
	info.WillDisable = info.EnabledCount > 0
	switch {
	case info.WillDisable:
		info.Action = "disable"
		info.CanToggle = true
		info.Label = "关闭所有隧道"
	case info.EligibleCount > 0:
		info.Action = "enable"
		info.CanToggle = true
		info.Label = "开启所有隧道"
	default:
		info.Action = "none"
		info.CanToggle = false
		info.Label = ""
	}
	return info
}

// TunnelSwitchState 返回托盘“切换所有自建隧道”的当前状态（CanToggle/WillDisable/Label/计数）。
// 仅统计已连接且最新快照中的自有隧道；访客保留隧道不参与启停，被锁/配额禁用的隧道不计入可启用数。
func (m *Manager) TunnelSwitchState() TunnelSwitchInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tunnelSwitchInfoLocked()
}

// Status 返回指定网络的当前状态快照。
func (m *Manager) Status(networkID string) (NetworkStatus, bool) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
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
	for i := range m.cfg.Networks {
		out = append(out, m.statusForProfileLocked(m.cfg.Networks[i]))
	}
	return out
}
