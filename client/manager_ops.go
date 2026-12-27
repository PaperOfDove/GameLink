package client

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// networkRequest 在当前已认证连接上发送请求，返回所用会话与原始响应。
func (m *Manager) networkRequest(ctx context.Context, nid protocol.NetworkID, reqType protocol.MessageType, req any) (*session, *protocol.Response, error) {
	if m.isClosed() {
		return nil, nil, m.closedErr()
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return nil, nil, ce
	}
	cc := s.currentConn()
	if cc == nil {
		return nil, nil, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cctx, cancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	defer cancel()
	resp, err := cc.call(cctx, reqType, req)
	if err != nil {
		return s, nil, toClientError(err)
	}
	return s, resp, nil
}

// decodeNetworkData 解码 NetworkData 成功响应；失败转为 *Error（API 错误码映射）。
func decodeNetworkData(resp *protocol.Response) (protocol.NetworkData, error) {
	var data protocol.NetworkData
	if err := resp.DecodeData(&data); err != nil {
		var apiErr *protocol.APIError
		if errors.As(err, &apiErr) {
			return data, mapAPIError(apiErr)
		}
		return data, newError(ErrCodeProtocolError, "服务端响应格式非法："+shortDetail(err.Error()), false)
	}
	return data, nil
}

// ---- 全局昵称与资料 ----

func nicknameErrorText(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "display width"):
		return "昵称过长：最多 16 列（中文/全角/emoji 记 2 列，ASCII 记 1 列）"
	case strings.Contains(s, "control or forbidden"):
		return "昵称包含控制字符或不允许的不可见字符"
	case strings.Contains(s, "UTF-8 bytes"):
		return "昵称过长（UTF-8 超过 128 字节）"
	case strings.Contains(s, "valid UTF-8"):
		return "昵称不是合法的 UTF-8 文本"
	default:
		return "昵称不合法：" + s
	}
}

// SetNickname 设置全局昵称：先 NormalizeNickname（trim）+ ValidateNickname（宽度 ≤16 列、可清空、允许重复），
// 保存到本地配置，并向所有当前在线网络身份发送 PROFILE_UPDATE（房主更新宿主资料、成员更新成员资料）。
// 离线网络将在下次连接时自动同步（房主 NETWORK_OPEN 携带；成员连接后发送 PROFILE_UPDATE）。
// 返回规范化后的昵称；离线/暂时失败的网络同步不阻塞（随后由快照确认）。
func (m *Manager) SetNickname(raw string) (string, error) {
	norm := protocol.NormalizeNickname(raw)
	if err := protocol.ValidateNickname(norm); err != nil {
		return "", &Error{Code: ErrCodeInvalidNickname, Message: nicknameErrorText(err), Terminal: false, Err: err}
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", m.closedErr()
	}
	old := m.cfg.Nickname
	m.cfg.Nickname = norm
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.cfg.Nickname = old
		m.mu.Unlock()
		return "", wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	// 收集当前在线网络（已认证连接）；离线网络在重连时自动同步。
	type target struct {
		nid protocol.NetworkID
	}
	var targets []target
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		rt := m.runtime[p.NetworkID]
		if p.Role == config.RoleHost {
			s := m.hostSessions[p.ServerAddress]
			if s != nil && rt != nil && rt.connected && s.isAttached(p.NetworkID) {
				targets = append(targets, target{nid: p.NetworkID})
			}
		} else {
			s := m.memberSessions[p.NetworkID]
			if s != nil && rt != nil && rt.connected {
				targets = append(targets, target{nid: p.NetworkID})
			}
		}
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventProfile, Message: norm})
	m.mu.Unlock()

	// 逐网络发送 PROFILE_UPDATE（best-effort；失败的网络会在重连时重新同步）。
	for _, t := range targets {
		s, ce := m.sessionForNetwork(t.nid)
		if ce != nil {
			continue
		}
		cc := s.currentConn()
		if cc == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
		resp, err := cc.call(ctx, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{
			NetworkID:  t.nid,
			Nickname:   norm,
			DeviceName: m.deviceNameString(),
		})
		cancel()
		if err != nil {
			continue
		}
		if data, derr := decodeNetworkData(resp); derr == nil {
			s.applySnapshot(t.nid, data.Network)
		}
	}
	return norm, nil
}

// ---- 邀请码 ----

// InviteResult 是生成/查询自己邀请码的结果。Code 含 256 位邀请密钥明文，仅应展示给创建者本人。
type InviteResult struct {
	Code         string        `json:"code"`
	NetworkID    string        `json:"network_id"`
	InviteID     string        `json:"invite_id"`
	InviterType  string        `json:"inviter_type"`
	InviterRole  protocol.Role `json:"inviter_role"`
	TTLSeconds   int64         `json:"ttl_seconds"`
	ExpiresAt    int64         `json:"expires_at"`
	NeverExpires bool          `json:"never_expires"`
	Expired      bool          `json:"expired"`
	CreatedAt    int64         `json:"created_at"`
	Status       string        `json:"status"`
}

func (m *Manager) inviteResultLocked(p config.NetworkProfile, info *OwnInviteInfo) InviteResult {
	res := InviteResult{
		Code:         info.Code,
		NetworkID:    p.NetworkID.String(),
		InviteID:     info.InviteID,
		TTLSeconds:   info.TTLSeconds,
		ExpiresAt:    info.ExpiresAt,
		NeverExpires: info.NeverExpires,
		Expired:      info.Expired,
		CreatedAt:    info.CreatedAt,
		Status:       protocol.InviteStatusActive,
	}
	if p.Role == config.RoleHost {
		res.InviterType = protocol.OwnerTypeHost
		res.InviterRole = protocol.RoleHost
	} else {
		res.InviterType = protocol.OwnerTypeMember
		res.InviterRole = p.MemberRole
	}
	return res
}

// upsertInviteRecordLocked 把新创建/撤销后的记录并入邀请缓存（同一邀请者的旧 active 记录标记 replaced）。
func upsertInviteRecordLocked(rt *netRuntime, rec protocol.InviteRecord) {
	sameInviter := func(r protocol.InviteRecord) bool {
		if r.InviterType != rec.InviterType {
			return false
		}
		if rec.InviterType == protocol.OwnerTypeHost {
			return true
		}
		return r.InviterID == rec.InviterID
	}
	out := make([]protocol.InviteRecord, 0, len(rt.invites)+1)
	for _, r := range rt.invites {
		if r.InviteID == rec.InviteID {
			continue
		}
		if rec.Status == protocol.InviteStatusActive && r.Status == protocol.InviteStatusActive && sameInviter(r) {
			old := r
			old.Status = protocol.InviteStatusReplaced
			old.InvalidReason = protocol.InviteReasonReplaced
			old.InvalidatedAt = rec.CreatedAt
			out = append(out, old)
			continue
		}
		out = append(out, r)
	}
	out = append(out, rec)
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].InviteID.String() < out[j].InviteID.String()
	})
	rt.invites = out
}

// GenerateInvite 创建（或替换）自己的邀请码：本地生成新邀请密钥，只向服务端登记 key_hash 与 TTL。
// 角色限制：房主/管理员 ttlSeconds ∈ {0 长期, 86400, 259200, 604800}；玩家固定 600（其它值返回 INVITE_TTL_INVALID，
// 不发送请求；玩家请用 RefreshInvite）；访客 FORBIDDEN。成功后本地明文保存在 DPAPI 加密存储中，
// 返回的 Code 为可直接分享的 GLI2 文本（仅本地/仅自己）。
func (m *Manager) GenerateInvite(ctx context.Context, networkID string, ttlSeconds int64) (InviteResult, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return InviteResult{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return InviteResult{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	role := m.actorRoleLocked(&p)
	if !protocol.CanCreateInvite(role) {
		m.mu.Unlock()
		msg := "当前角色不能创建邀请码（访客无邀请权限）"
		if p.Role == config.RoleMember && p.MemberID.IsZero() {
			msg = "本地成员身份已失效，无法创建邀请码；请重新加入网络"
		}
		return InviteResult{}, newError(protocol.CodeForbidden, msg, true)
	}
	if !protocol.InviteTTLAllowed(role, ttlSeconds) {
		m.mu.Unlock()
		msg := apiErrorText(protocol.CodeInviteTTLInvalid)
		if role == protocol.RolePlayer {
			msg = "玩家邀请码有效期固定为 10 分钟（600 秒），不可自选；请刷新邀请码"
		}
		return InviteResult{}, &Error{Code: protocol.CodeInviteTTLInvalid, Message: msg, Terminal: true}
	}
	rt := m.runtime[nid]
	if rt == nil || !rt.connected {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	var sess *session
	if p.Role == config.RoleHost {
		sess = m.hostSessions[p.ServerAddress]
	} else {
		sess = m.memberSessions[nid]
	}
	if sess == nil || sess.isStopped() {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	// 生成新密钥并预登记为待定（事件可能先于响应到达时据此采用）。
	key, kerr := protocol.NewInviteKey()
	if kerr != nil {
		m.mu.Unlock()
		return InviteResult{}, wrapError(ErrCodeInternal, "生成邀请密钥失败", true, kerr)
	}
	nidStr := nid.String()
	prevKey, hadPrevKey := m.secrets.InviteKeys[nidStr]
	var prevOwn *config.InviteProfile
	if p.OwnInvite != nil {
		cp := *p.OwnInvite
		prevOwn = &cp
	}
	pending := &pendingInvite{key: key, prevKey: prevKey, hadPrevKey: hadPrevKey, prevOwnInvite: prevOwn}
	m.invitePending[nidStr] = pending
	if m.secrets.InviteKeys == nil {
		m.secrets.InviteKeys = map[string]protocol.InviteKey{}
	}
	m.secrets.InviteKeys[nidStr] = key
	m.mu.Unlock()

	restore := func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.invitePending[nidStr] != pending {
			return
		}
		delete(m.invitePending, nidStr)
		if idx2 := m.networkIndexLocked(nid); idx2 >= 0 {
			p2 := &m.cfg.Networks[idx2]
			if hadPrevKey {
				m.secrets.InviteKeys[nidStr] = prevKey
			} else {
				delete(m.secrets.InviteKeys, nidStr)
			}
			if prevOwn != nil {
				cp := *prevOwn
				p2.OwnInvite = &cp
			} else {
				p2.OwnInvite = nil
			}
		}
	}

	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{
		NetworkID:  nid,
		KeyHash:    key.Hash(),
		TTLSeconds: ttlSeconds,
	})
	if rerr != nil {
		restore()
		return InviteResult{}, toClientError(rerr)
	}
	var data protocol.InviteData
	if derr := resp.DecodeData(&data); derr != nil {
		restore()
		return InviteResult{}, toClientError(derr)
	}
	rec := data.Invite
	_ = s

	m.mu.Lock()
	if m.invitePending[nidStr] == pending {
		delete(m.invitePending, nidStr)
	}
	idx2 := m.networkIndexLocked(nid)
	if idx2 < 0 {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p2 := &m.cfg.Networks[idx2]
	p2.OwnInvite = inviteProfileFromRecord(rec)
	m.secrets.InviteKeys[nidStr] = key
	cfgErr := m.store.saveConfig(m.cfg, m.opts.Now())
	secErr := m.store.saveSecrets(m.secrets)
	rt2 := m.ensureRuntimeLocked(nid)
	upsertInviteRecordLocked(rt2, rec)
	rt2.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventInvite, NetworkID: nidStr})
	info := m.ownInviteInfoLocked(*p2, rt2)
	var result InviteResult
	if info != nil {
		result = m.inviteResultLocked(*p2, info)
	} else {
		inviterType := protocol.OwnerTypeMember
		inviterRole := role
		if p2.Role == config.RoleHost {
			inviterType = protocol.OwnerTypeHost
			inviterRole = protocol.RoleHost
		}
		result = InviteResult{
			NetworkID: nidStr, InviteID: rec.InviteID.String(), InviterType: inviterType,
			InviterRole: inviterRole, TTLSeconds: rec.TTLSeconds, ExpiresAt: rec.ExpiresAt, NeverExpires: rec.ExpiresAt == 0, CreatedAt: rec.CreatedAt, Status: rec.Status,
		}
	}
	m.mu.Unlock()
	if cfgErr != nil {
		return result, wrapError(ErrCodeInternal, "保存配置失败", true, cfgErr)
	}
	if secErr != nil {
		return result, wrapError(ErrCodeInternal, "保存邀请密钥失败", true, secErr)
	}
	return result, nil
}

// RefreshInvite 刷新/更换自己的邀请码（总是生成新密钥替换旧码）：
// 玩家固定 600 秒（不可自选）；房主/管理员沿用当前邀请码 TTL（无则默认 1 日=86400）。
func (m *Manager) RefreshInvite(ctx context.Context, networkID string) (InviteResult, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return InviteResult{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	m.mu.Lock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	role := m.actorRoleLocked(&p)
	ttl := int64(protocol.InviteTTL1DaySeconds)
	switch role {
	case protocol.RolePlayer:
		ttl = protocol.InviteTTLPlayerSeconds
	case protocol.RoleHost, protocol.RoleAdmin:
		if p.OwnInvite != nil && protocol.InviteTTLAllowed(role, p.OwnInvite.TTLSeconds) {
			ttl = p.OwnInvite.TTLSeconds
		}
	}
	m.mu.Unlock()
	return m.GenerateInvite(ctx, networkID, ttl)
}

// CurrentInvite 返回当前可分享的自己邀请码（完整 GLI2 文本）；不可用（未生成/已过期/已撤销/密钥缺失）返回 false。
func (m *Manager) CurrentInvite(networkID string) (InviteResult, bool) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return InviteResult{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return InviteResult{}, false
	}
	p := m.cfg.Networks[idx]
	info := m.ownInviteInfoLocked(p, m.runtime[nid])
	if info == nil {
		return InviteResult{}, false
	}
	return m.inviteResultLocked(p, info), true
}

// Invites 返回该网络当前缓存的可见邀请记录（已按角色过滤；永不含密钥/哈希）。
func (m *Manager) Invites(networkID string) ([]protocol.InviteRecord, bool) {
	st, ok := m.Status(networkID)
	if !ok {
		return nil, false
	}
	out := make([]protocol.InviteRecord, len(st.Invites))
	copy(out, st.Invites)
	return out, true
}

// RevokeInvite 按当前角色/可见范围撤销指定邀请记录（仅 active 可撤销）；若撤销的是自己的邀请码，
// 同时清除本地明文与摘要。返回更新后的记录。
func (m *Manager) RevokeInvite(ctx context.Context, networkID, inviteID string) (protocol.InviteRecord, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return protocol.InviteRecord{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	iid, ierr := protocol.ParseInviteID(inviteID)
	if ierr != nil || iid.IsZero() {
		return protocol.InviteRecord{}, newError(ErrCodeInvalidArgument, "invite_id 格式不正确", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return protocol.InviteRecord{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return protocol.InviteRecord{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	role := m.actorRoleLocked(&p)
	actorMID := protocol.MemberID{}
	if p.Role == config.RoleMember {
		actorMID = p.MemberID
	}
	if rt := m.runtime[nid]; rt != nil {
		for _, rec := range rt.invites {
			if rec.InviteID != iid {
				continue
			}
			exists, invRole := m.inviterRoleLocked(&p, rec, rt)
			if !protocol.CanSeeInvite(role, actorMID, rec, exists, invRole) {
				m.mu.Unlock()
				return protocol.InviteRecord{}, newError(protocol.CodeForbidden, "没有权限撤销该邀请记录", true)
			}
			if rec.Status != protocol.InviteStatusActive {
				m.mu.Unlock()
				return protocol.InviteRecord{}, newError(protocol.CodeInviteNotActive, apiErrorText(protocol.CodeInviteNotActive), true)
			}
		}
	}
	m.mu.Unlock()

	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeInviteRevoke, &protocol.InviteRevokeRequest{NetworkID: nid, InviteID: iid})
	if rerr != nil {
		return protocol.InviteRecord{}, toClientError(rerr)
	}
	var data protocol.InviteData
	if derr := resp.DecodeData(&data); derr != nil {
		return protocol.InviteRecord{}, toClientError(derr)
	}
	rec := data.Invite
	_ = s
	m.mu.Lock()
	if idx2 := m.networkIndexLocked(nid); idx2 >= 0 {
		p2 := &m.cfg.Networks[idx2]
		rt2 := m.ensureRuntimeLocked(nid)
		replaced := false
		for i := range rt2.invites {
			if rt2.invites[i].InviteID == iid {
				rt2.invites[i] = rec
				replaced = true
				break
			}
		}
		if !replaced {
			rt2.invites = append(rt2.invites, rec)
			sort.Slice(rt2.invites, func(i, j int) bool {
				if rt2.invites[i].CreatedAt != rt2.invites[j].CreatedAt {
					return rt2.invites[i].CreatedAt < rt2.invites[j].CreatedAt
				}
				return rt2.invites[i].InviteID.String() < rt2.invites[j].InviteID.String()
			})
		}
		rt2.updatedAt = m.nowUnix()
		cfgChanged, secChanged := false, false
		inviteCleared := false
		if p2.OwnInvite != nil && p2.OwnInvite.InviteID == iid {
			cfgChanged, secChanged = m.clearOwnInviteLocked(p2, nid.String())
			inviteCleared = cfgChanged || secChanged
		}
		if cfgChanged {
			_ = m.store.saveConfig(m.cfg, m.opts.Now())
		}
		if secChanged {
			_ = m.store.saveSecrets(m.secrets)
		}
		m.notifyLocked()
		m.emitLocked(Event{Type: EventInvite, NetworkID: nid.String()})
		if inviteCleared {
			m.emitLocked(Event{Type: EventInvite, NetworkID: nid.String()})
		}
	}
	m.mu.Unlock()
	return rec, nil
}

// inviterRoleLocked 返回邀请记录邀请者的当前存在性与角色（房主恒存在；成员取快照成员表）。
func (m *Manager) inviterRoleLocked(p *config.NetworkProfile, rec protocol.InviteRecord, rt *netRuntime) (bool, protocol.Role) {
	if rec.InviterType == protocol.OwnerTypeHost {
		return true, protocol.RoleHost
	}
	if rt == nil || !rt.hasSnapshot {
		return false, 0
	}
	for _, mem := range rt.snapshot.Members {
		if mem.MemberID == rec.InviterID {
			return true, mem.Role
		}
	}
	return false, 0
}

// visibleInvitesForStatusLocked 按“当前本地身份 + 已应用的最新快照”对缓存的可见邀请记录做读取时过滤
// （与 protocol.CanSeeInvite 同规则，与 RevokeInvite/Status.CanRevokeInvite 的预检一致，调用方须持有 m.mu）。
//
// 服务端下发 INVITE_LIST/EVENT_INVITE_STATE 时已按其当前角色过滤并全量给出；这里在读取时再按本地当前
// 角色/成员表过滤一次：角色变更（快照先到）与随后的 EVENT_INVITE_STATE（全量替换）之间存在极短窗口，
// 降权（管理员→玩家/访客）时立即隐藏原可见的他人记录；成员身份失效（MyRole=0）后不再展示任何记录；
// 房主恒可查看全部（含已离开邀请者的历史）。自己的记录（含 replaced/revoked/invalid 历史）对
// 管理员/玩家/访客始终可见。晋升管理员时新增可见的他人记录由会话主动重拉 INVITE_LIST 补齐（见 member.go）。
func (m *Manager) visibleInvitesForStatusLocked(p config.NetworkProfile, rt *netRuntime) []protocol.InviteRecord {
	role := m.actorRoleLocked(&p)
	actorMID := protocol.MemberID{}
	if p.Role == config.RoleMember {
		actorMID = p.MemberID
	}
	out := make([]protocol.InviteRecord, 0, len(rt.invites))
	for _, rec := range rt.invites {
		exists, invRole := m.inviterRoleLocked(&p, rec, rt)
		if protocol.CanSeeInvite(role, actorMID, rec, exists, invRole) {
			out = append(out, rec)
		}
	}
	return out
}

// RefreshNetwork 主动拉取最新网络快照与可见邀请列表并应用（返回更新后的状态）。
//
// 可见邀请全量同步是确定性的：响应应用带事件代次保护（同连接上更新的 EVENT_INVITE_STATE 不会被较旧
// 响应覆盖，被抢先时重拉最多 inviteSyncAttempts 次）、暂时性失败自动重试；若最终仍失败则返回对应错误
// （快照可能已应用），不再静默返回旧/空邀请缓存。ctx 取消返回 CANCELED，超时返回 TIMEOUT。
func (m *Manager) RefreshNetwork(ctx context.Context, networkID string) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return NetworkStatus{}, ce
	}
	cc := s.currentConn()
	if cc == nil {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	gctx, gcancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	resp, gerr := cc.call(gctx, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid})
	gcancel()
	if gerr != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return NetworkStatus{}, newError(ErrCodeTimeout, "刷新网络超时", false)
			}
			return NetworkStatus{}, newError(ErrCodeCanceled, "操作已取消", false)
		}
		return NetworkStatus{}, toClientError(gerr)
	}
	var data protocol.NetworkData
	if derr := resp.DecodeData(&data); derr != nil {
		return NetworkStatus{}, toClientError(derr)
	}
	s.applySnapshot(nid, data.Network)
	if ierr := s.syncInvitesFromConn(ctx, cc, nid, inviteSyncAttempts); ierr != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return NetworkStatus{}, newError(ErrCodeTimeout, "刷新网络超时", false)
			}
			return NetworkStatus{}, newError(ErrCodeCanceled, "操作已取消", false)
		}
		return NetworkStatus{}, toClientError(ierr)
	}
	st, ok := m.Status(networkID)
	if !ok {
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	return st, nil
}

// ---- 成员管理与角色 ----

// Members 返回网络快照中的成员列表（管理员/玩家/访客，不含房主；离线成员保留；空时为 []）。
func (m *Manager) Members(networkID string) ([]protocol.Member, error) {
	st, ok := m.Status(networkID)
	if !ok {
		return nil, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	out := make([]protocol.Member, len(st.Snapshot.Members))
	copy(out, st.Snapshot.Members)
	return out, nil
}

// SetMemberRole 修改成员角色（房主：任意成员 → 2/3/4；管理员：仅玩家↔访客；玩家/访客 FORBIDDEN）。
// 客户端按与服务端相同的权限辅助预检；成功后应用响应快照（角色变更实时生效，相关邀请失效由事件同步）。
func (m *Manager) SetMemberRole(ctx context.Context, networkID, memberID string, role protocol.Role) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	mid, merr := protocol.ParseMemberID(memberID)
	if merr != nil || mid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "member_id 格式不正确", true)
	}
	if !role.IsMember() {
		return NetworkStatus{}, newError(protocol.CodeBadRequest, "目标角色只能是 管理员(2)/玩家(3)/访客(4)，不能设为房主", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	roleActor := m.actorRoleLocked(p)
	rt := m.runtime[nid]
	var target *protocol.Member
	if rt != nil && rt.hasSnapshot {
		for i := range rt.snapshot.Members {
			if rt.snapshot.Members[i].MemberID == mid {
				cp := rt.snapshot.Members[i]
				target = &cp
				break
			}
		}
	}
	if rt == nil || !rt.connected {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	if target == nil {
		m.mu.Unlock()
		return NetworkStatus{}, newError(protocol.CodeMemberNotFound, apiErrorText(protocol.CodeMemberNotFound), true)
	}
	if !protocol.CanManageRole(roleActor, target.Role, role) {
		m.mu.Unlock()
		return NetworkStatus{}, newError(protocol.CodeForbidden, "没有权限把该成员从「"+roleCN(target.Role)+"」改为「"+roleCN(role)+"」", true)
	}
	m.mu.Unlock()

	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: nid, MemberID: mid, Role: role})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// KickMember 踢出成员（房主：任意成员；管理员：仅玩家/访客）：服务端删除其全部隧道、作废其邀请、
// 永久拉黑其设备指纹并断开其连接。成功后应用响应快照。
func (m *Manager) KickMember(ctx context.Context, networkID, memberID string) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	mid, merr := protocol.ParseMemberID(memberID)
	if merr != nil || mid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "member_id 格式不正确", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	roleActor := m.actorRoleLocked(p)
	rt := m.runtime[nid]
	var target *protocol.Member
	if rt != nil && rt.hasSnapshot {
		for i := range rt.snapshot.Members {
			if rt.snapshot.Members[i].MemberID == mid {
				cp := rt.snapshot.Members[i]
				target = &cp
				break
			}
		}
	}
	if rt == nil || !rt.connected {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	if target == nil {
		m.mu.Unlock()
		return NetworkStatus{}, newError(protocol.CodeMemberNotFound, apiErrorText(protocol.CodeMemberNotFound), true)
	}
	if !protocol.CanKickMember(roleActor, target.Role) {
		m.mu.Unlock()
		return NetworkStatus{}, newError(protocol.CodeForbidden, "没有权限踢出该成员（管理员只能踢出玩家/访客）", true)
	}
	m.mu.Unlock()

	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: nid, MemberID: mid})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

func (m *Manager) statusOrZero(nid protocol.NetworkID) (NetworkStatus, error) {
	st, ok := m.Status(nid.String())
	if !ok {
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	return st, nil
}

func roleCN(r protocol.Role) string {
	switch r {
	case protocol.RoleHost:
		return "房主"
	case protocol.RoleAdmin:
		return "管理员"
	case protocol.RolePlayer:
		return "玩家"
	case protocol.RoleGuest:
		return "访客"
	default:
		return "未知"
	}
}

// ---- 邀请码导入（成员加入） ----

// InvitePreview 是导入前对邀请码文本的解码预览（不触网、不改本地状态）。
type InvitePreview struct {
	ServerAddress      string `json:"server_address"`
	CertFingerprint    string `json:"cert_fingerprint"`
	NetworkID          string `json:"network_id"`
	ExpiresAt          int64  `json:"expires_at"`
	NeverExpires       bool   `json:"never_expires"`
	ExpiredLocally     bool   `json:"expired_locally"` // 本机时钟预检，仅提示；服务端为权威
	AlreadyImported    bool   `json:"already_imported"`
	ExistingRole       string `json:"existing_role,omitempty"`
	HasValidIdentity   bool   `json:"has_valid_identity"`
	NeedsInvite        bool   `json:"needs_invite,omitempty"`
	TerminalCode       string `json:"terminal_code,omitempty"`
	TerminalMessage    string `json:"terminal_message,omitempty"`
	FingerprintChanged bool   `json:"fingerprint_changed,omitempty"`
}

// ImportOptions 是导入邀请码的可选项。
type ImportOptions struct {
	NetworkName string `json:"network_name,omitempty"` // 本机显示的网络名；空则默认「网络 xxxxxxxx」
}

func mapInviteDecodeError(err error) *Error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, invite.ErrUnsupportedVersion):
		return wrapError(ErrCodeInviteVersion, apiErrorText(ErrCodeInviteVersion), true, err)
	case errors.Is(err, invite.ErrChecksum):
		return wrapError(ErrCodeInviteChecksum, apiErrorText(ErrCodeInviteChecksum), true, err)
	case errors.Is(err, invite.ErrInvalidAddress):
		return wrapError(ErrCodeInviteAddress, apiErrorText(ErrCodeInviteAddress), true, err)
	case errors.Is(err, invite.ErrMalformed):
		return wrapError(ErrCodeInviteMalformed, apiErrorText(ErrCodeInviteMalformed), true, err)
	default:
		return wrapError(ErrCodeInviteMalformed, apiErrorText(ErrCodeInviteMalformed), true, err)
	}
}

// PreviewInvite 解码邀请码并报告本机是否已导入/是否存在本地成员身份（不触网）。
func (m *Manager) PreviewInvite(code string) (InvitePreview, error) {
	inv, err := invite.Decode(code)
	if err != nil {
		return InvitePreview{}, mapInviteDecodeError(err)
	}
	pv := InvitePreview{
		ServerAddress:   inv.ServerAddress,
		CertFingerprint: inv.CertFingerprint.String(),
		NetworkID:       inv.NetworkID.String(),
		ExpiresAt:       inv.ExpiresAt,
		NeverExpires:    inv.ExpiresAt == 0,
		ExpiredLocally:  inv.IsExpired(m.opts.Now()),
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if idx := m.networkIndexLocked(inv.NetworkID); idx >= 0 {
		p := &m.cfg.Networks[idx]
		if p.Role == config.RoleHost {
			pv.AlreadyImported = true
			pv.ExistingRole = string(config.RoleHost)
			return pv, nil
		}
		pv.AlreadyImported = true
		pv.ExistingRole = string(config.RoleMember)
		pv.HasValidIdentity = !p.MemberID.IsZero()
		if tf := m.state.terminal(inv.NetworkID.String()); tf != nil {
			pv.TerminalCode = tf.Code
			pv.TerminalMessage = tf.Message
			pv.NeedsInvite = true
			if tf.Code == ErrCodeFingerprintChanged {
				pv.FingerprintChanged = true
			}
		}
		if p.MemberID.IsZero() {
			pv.NeedsInvite = true
		}
	}
	return pv, nil
}

// ImportInvite 导入 GLI2 邀请码加入成员网络（首次加入恒为访客；成功后启动独立成员会话并等待在线）。
//
//   - 本地已有该网络的有效成员身份：仅当邀请码的服务器地址/证书指纹与档案一致时，恢复（MEMBER_RESUME）并等待在线；
//     不会用邀请码覆盖已有成员身份。
//   - 本地无有效身份（新建档案，或旧身份已因指纹变化/被踢/网络删除/MEMBER_NOT_FOUND 失效）：以当前设备指纹与
//     新设备种子 MEMBER_JOIN；成功后保存 member_id、当前角色（恒为访客）、加入时指纹哈希与快照。
//   - GLI1 旧码返回 INVITE_VERSION_UNSUPPORTED；被拉黑设备返回 DEVICE_BANNED（终态）。
func (m *Manager) ImportInvite(ctx context.Context, code string, opts ImportOptions) (NetworkStatus, error) {
	inv, derr := invite.Decode(code)
	if derr != nil {
		return NetworkStatus{}, mapInviteDecodeError(derr)
	}
	if opts.NetworkName != "" && !protocol.ValidName(opts.NetworkName) {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "网络名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(inv.NetworkID)
	existing := idx >= 0
	if existing && m.cfg.Networks[idx].Role == config.RoleHost {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeAlreadyJoined, "该网络是本机房主网络，不能作为成员重复加入", true)
	}
	if existing {
		p := m.cfg.Networks[idx]
		if !p.MemberID.IsZero() {
			// 已有有效成员身份：按恢复流程（要求邀请码服务器信息与档案一致）。
			if p.ServerAddress != inv.ServerAddress || p.ServerFingerprint != inv.CertFingerprint {
				m.mu.Unlock()
				return NetworkStatus{}, newError(ErrCodeInvalidArgument, "邀请码对应的服务器地址或证书指纹与已保存的网络档案不一致，无法恢复成员身份", true)
			}
			nidStr := p.NetworkID.String()
			if !p.Enabled || m.state.terminal(nidStr) != nil {
				p.Enabled = true
				if m.state.terminal(nidStr) != nil {
					m.state.clear(nidStr)
					_ = m.store.saveState(m.state)
				}
				_ = m.store.saveConfig(m.cfg, m.opts.Now())
			}
			rt := m.ensureRuntimeLocked(inv.NetworkID)
			rt.terminal = false
			rt.errCode = ""
			rt.errMsg = ""
			if rt.state == "" || rt.state == StateStopped || rt.state == StateError {
				rt.state = StateConnecting
			}
			rt.updatedAt = m.nowUnix()
			m.notifyLocked()
			m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
			sessNID := inv.NetworkID
			prof := cloneNetwork(p)
			m.mu.Unlock()
			if err := m.launchMemberSession(prof, nil); err != nil {
				return NetworkStatus{}, err
			}
			if werr := m.waitImportReady(ctx, sessNID); werr != nil {
				st, _ := m.Status(sessNID.String())
				return st, werr
			}
			st, _ := m.Status(sessNID.String())
			return st, nil
		}
	}
	m.mu.Unlock()

	// 首次加入 / 无有效身份：以当前指纹 + 新设备种子 MEMBER_JOIN。
	fp, ferr := m.currentFingerprint()
	if ferr != nil {
		return NetworkStatus{}, wrapError(ErrCodeFingerprintUnavailable, apiErrorText(ErrCodeFingerprintUnavailable)+"："+shortDetail(ferr.Error()), false, ferr)
	}
	seed, serr := protocol.GenerateDeviceSeed()
	if serr != nil {
		return NetworkStatus{}, wrapError(ErrCodeInternal, "生成设备密钥失败", true, serr)
	}
	nid := inv.NetworkID
	// 停止该网络可能存在的旧会话（身份已失效的会话不应继续运行）。
	m.mu.Lock()
	old := m.memberSessions[nid]
	m.mu.Unlock()
	if old != nil {
		old.stop()
		old.waitDone()
	}
	s := newSession(m, sessionMember, "", nid, protocol.MemberID{})
	dcctx, dccancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
	cc, sh, derr2 := dialControl(dcctx, inv.ServerAddress, inv.CertFingerprint, "member", s.handlers())
	dccancel()
	if derr2 != nil {
		ce := asClientError(derr2, ctx)
		if ce.Code == ErrCodeCanceled && ctx.Err() != nil {
			return NetworkStatus{}, ce
		}
		return NetworkStatus{}, ce
	}
	m.updateServerTime(sh.ServerTime)
	jctx, jcancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	data, jerr := callData[protocol.MemberAuthData](cc, jctx, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID:       nid,
		InviteKey:       inv.InviteKey,
		DevicePublicKey: seed.PublicKey(),
		FingerprintHash: fp,
		DeviceName:      m.deviceNameString(),
		Nickname:        m.nicknameString(),
	})
	jcancel()
	if jerr != nil {
		cc.closeQuietly("member join failed")
		return NetworkStatus{}, classifyMemberJoinError(jerr, cc)
	}

	// 加入成功：保存档案/身份/设备种子（仅哈希与种子密文；明文邀请密钥不保存）。
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		cc.closeQuietly("closed")
		return NetworkStatus{}, m.closedErr()
	}
	idx = m.networkIndexLocked(nid)
	now := m.nowUnix()
	var created bool
	if idx < 0 {
		loopback, lerr := m.allocateLoopbackLocked()
		if lerr != nil {
			m.mu.Unlock()
			cc.closeQuietly("loopback exhausted")
			return NetworkStatus{}, wrapError(ErrCodeInternal, "分配回环映射地址失败", true, lerr)
		}
		name := opts.NetworkName
		if name == "" {
			name = "网络 " + nid.String()[:8]
		}
		m.cfg.Networks = append(m.cfg.Networks, config.NetworkProfile{
			NetworkID:         nid,
			Name:              name,
			Role:              config.RoleMember,
			ServerAddress:     inv.ServerAddress,
			ServerFingerprint: inv.CertFingerprint,
			LoopbackIP:        loopback,
			Enabled:           true,
			DeviceName:        m.deviceName,
			MemberID:          data.MemberID,
			MemberRole:        data.Role,
			FingerprintHash:   fp,
			CreatedAt:         now,
		})
		idx = len(m.cfg.Networks) - 1
		created = true
		m.pendingCreate[nid] = false
		delete(m.pendingCreate, nid)
	} else {
		p := &m.cfg.Networks[idx]
		if opts.NetworkName != "" {
			p.Name = opts.NetworkName
		} else if !protocol.ValidName(p.Name) || p.Name == "" {
			p.Name = "网络 " + nid.String()[:8]
		}
		p.ServerAddress = inv.ServerAddress
		p.ServerFingerprint = inv.CertFingerprint
		p.DeviceName = m.deviceName
		p.MemberID = data.MemberID
		p.MemberRole = data.Role
		p.FingerprintHash = fp
		p.OwnInvite = nil
		p.Tunnels = nil
		p.Enabled = true
		if p.CreatedAt == 0 {
			p.CreatedAt = now
		}
	}
	nidStr := nid.String()
	if m.secrets.DeviceSeeds == nil {
		m.secrets.DeviceSeeds = map[string]protocol.DeviceSeed{}
	}
	m.secrets.DeviceSeeds[nidStr] = seed // 新成员身份使用新设备种子
	delete(m.secrets.InviteKeys, nidStr)
	delete(m.invitePending, nidStr)
	m.state.clear(nidStr)
	if m.state.FallbackDeviceName == "" {
		m.state.FallbackDeviceName = ""
	}
	cfgErr := m.store.saveConfig(m.cfg, m.opts.Now())
	secErr := m.store.saveSecrets(m.secrets)
	stateErr := m.store.saveState(m.state)
	rt := m.ensureRuntimeLocked(nid)
	rt.terminal = false
	rt.connected = false
	rt.hostOnline = false
	rt.errCode = ""
	rt.errMsg = ""
	rt.state = StateConnecting
	rt.invites = nil
	rt.hasSnapshot = false
	rt.snapshot = protocol.NetworkState{}
	rt.vlanSynced = false
	rt.vlanStateKnown = false
	rt.vlanState = protocol.VLANState{}
	rt.vlanMyLease = nil
	rt.vlanMyRoom = nil
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	rt.updatedAt = now
	s.memberID = data.MemberID
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
	prof := cloneNetwork(m.cfg.Networks[idx])
	m.mu.Unlock()
	_ = created

	if cfgErr != nil || secErr != nil || stateErr != nil {
		cc.closeQuietly("persist failed")
		if cfgErr != nil {
			return NetworkStatus{}, wrapError(ErrCodeInternal, "保存配置失败", true, cfgErr)
		}
		if secErr != nil {
			return NetworkStatus{}, wrapError(ErrCodeInternal, "保存设备密钥失败", true, secErr)
		}
		return NetworkStatus{}, wrapError(ErrCodeInternal, "保存本地状态失败", true, stateErr)
	}

	relay := newRelayConn(s, cc, sh.Limits, false, data.MemberID)
	s.initial = &memberEstablished{cc: cc, relay: relay, limits: sh.Limits, role: data.Role, network: data.Network}
	// 注册会话并启动（launchMemberSession 会清掉旧的空占位；此处直接注册）。
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		cc.closeQuietly("closed")
		relay.close()
		return NetworkStatus{}, m.closedErr()
	}
	m.memberSessions[nid] = s
	m.mu.Unlock()
	go s.runMember()
	if werr := m.waitImportReady(ctx, nid); werr != nil {
		st, _ := m.Status(nid.String())
		return st, werr
	}
	st, _ := m.Status(nid.String())
	_ = prof
	return st, nil
}

// waitImportReady 等待 ImportInvite 建立/恢复的成员会话就绪（在线或终态错误）。
func (m *Manager) waitImportReady(ctx context.Context, nid protocol.NetworkID) error {
	waitCtx := ctx
	if _, ok := waitCtx.Deadline(); !ok {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(waitCtx, m.opts.ConnectTimeout+2*m.opts.RequestTimeout+5*time.Second)
		defer cancel()
	}
	return m.waitNetwork(waitCtx, nid.String())
}

// classifyMemberJoinError 把 MEMBER_JOIN 失败分类为可展示错误（加入失败均为本次尝试终态，重试需新连接/新码）。
func classifyMemberJoinError(err error, cc *controlConn) *Error {
	var closedErr error
	if cc != nil {
		closedErr = cc.closedError()
	}
	return classifyMemberJoinFailure(err, closedErr)
}

// classifyMemberJoinFailure 是 classifyMemberJoinError 的分类核心（err=请求错误；closedErr=连接关闭原因）。
//   - 优先使用失败响应帧（*protocol.APIError）：RATE_LIMITED/INTERNAL/SERVER_BUSY 非终态，其余终态；
//   - LN-R025-02（v0.2.6）：失败帧未送达时，从 CONNECTION_CLOSE reason 的 `; code=<API错误码>` 兜底后缀
//     还原同一 API 错误码，并走与“收到失败帧”完全相同的分类（INVITE_INVALID/DEVICE_BANNED 等仍为终态，
//     RATE_LIMITED/INTERNAL/SERVER_BUSY 仍非终态）；有帧时始终以帧为准；
//   - 无兜底后缀（旧服务端/事件关闭/无失败帧的立即关闭）：沿用既有按 QUIC 关闭码回退（AUTH_FAILED →
//     UNAUTHORIZED 等），行为不变。
func classifyMemberJoinFailure(err error, closedErr error) *Error {
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		return memberJoinAPIError(apiErr)
	}
	if apiErr = failCloseAPIErrorFrom(closedErr); apiErr != nil {
		return memberJoinAPIError(apiErr)
	}
	ce := asClientError(err, nil)
	if code, _, _, ok := appErrorOf(closedErr); ok {
		switch code {
		case protocol.ConnErrAuthFailed:
			return newError(ErrCodeUnauthorized, "加入失败：服务端拒绝了认证", true)
		case protocol.ConnErrRateLimited:
			return newError(protocol.CodeRateLimited, apiErrorText(protocol.CodeRateLimited), false)
		case protocol.ConnErrServerBusy:
			return newError(ErrCodeServerConnectionBusy, "服务端连接数已满，请稍后重试", false)
		case protocol.ConnErrProtocolError:
			return newError(ErrCodeProtocolError, "服务端以协议错误关闭连接（可能协议版本不兼容）", true)
		}
	}
	return ce
}

// memberJoinAPIError 按 MEMBER_JOIN 失败帧 / 兜底码的 API 错误码分类（加入失败默认终态；限流、内部错误与
// 服务端繁忙可重试）。
func memberJoinAPIError(apiErr *protocol.APIError) *Error {
	ce := mapAPIError(apiErr)
	switch apiErr.Code {
	case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
		ce.Terminal = false
	default:
		ce.Terminal = true
	}
	return ce
}

// ---- 成员终态处理与本地身份作废 ----

// invalidateOnTerminalCode 报告某终态错误是否应作废本地成员凭据（member_id/角色/指纹哈希/设备种子/邀请明文/隧道登记）。
func invalidateOnTerminalCode(code string) bool {
	switch code {
	case ErrCodeKicked, ErrCodeNetworkDeleted, protocol.CodeDeviceBanned, ErrCodeFingerprintChanged, protocol.CodeFingerprintMismatch,
		protocol.CodeMemberNotFound, protocol.CodeNetworkNotFound, protocol.CodeUnauthorized, ErrCodeNeedsInvite, protocol.CodeBadRequest:
		return true
	}
	return false
}

// invalidateMemberIdentityLocked 作废成员网络的本地旧成员凭据（调用方持有 m.mu）。
func (m *Manager) invalidateMemberIdentityLocked(p *config.NetworkProfile) (cfgChanged, secChanged, inviteCleared bool) {
	if p.Role != config.RoleMember {
		return false, false, false
	}
	if !p.MemberID.IsZero() {
		p.MemberID = protocol.MemberID{}
		cfgChanged = true
	}
	if p.MemberRole != 0 {
		p.MemberRole = 0
		cfgChanged = true
	}
	if !p.FingerprintHash.IsZero() {
		p.FingerprintHash = protocol.DeviceFingerprintHash{}
		cfgChanged = true
	}
	if p.OwnInvite != nil {
		p.OwnInvite = nil
		cfgChanged = true
		inviteCleared = true
	}
	if len(p.Tunnels) > 0 {
		p.Tunnels = nil
		cfgChanged = true
	}
	nidStr := p.NetworkID.String()
	if _, ok := m.secrets.DeviceSeeds[nidStr]; ok {
		delete(m.secrets.DeviceSeeds, nidStr)
		secChanged = true
	}
	if _, ok := m.secrets.InviteKeys[nidStr]; ok {
		delete(m.secrets.InviteKeys, nidStr)
		secChanged = true
		inviteCleared = true
	}
	delete(m.invitePending, nidStr)
	return cfgChanged, secChanged, inviteCleared
}

// applyTerminalLocked 写入成员网络终态并持久化/广播（调用方持有 m.mu）。
func (m *Manager) applyTerminalLocked(idx int, s *session, info terminalInfo) {
	p := &m.cfg.Networks[idx]
	nid := p.NetworkID
	nidStr := nid.String()
	if info.At == 0 {
		info.At = m.nowUnix()
	}
	cfgChanged, secChanged, invCleared := false, false, false
	if invalidateOnTerminalCode(info.Code) {
		cfgChanged, secChanged, invCleared = m.invalidateMemberIdentityLocked(p)
	}
	m.state.setTerminal(nidStr, &info)
	_ = m.store.saveState(m.state)
	if cfgChanged {
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if secChanged {
		_ = m.store.saveSecrets(m.secrets)
	}
	rt := m.ensureRuntimeLocked(nid)
	rt.terminal = true
	rt.state = StateError
	rt.errCode = info.Code
	rt.errMsg = info.Message
	rt.connected = false
	rt.hostOnline = false
	rt.listenErrs = nil
	rt.relayErrs = nil
	rt.vlanSynced = false
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	if invalidateOnTerminalCode(info.Code) {
		// 被踢/网络删除/身份作废等终态：服务端已清理或不再可达，清除 VLAN 快照与自身租约。
		rt.vlanStateKnown = false
		rt.vlanState = protocol.VLANState{}
		rt.vlanMyLease = nil
		rt.vlanMyRoom = nil
	}
	rt.updatedAt = info.At
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
	m.emitLocked(Event{Type: EventVLAN, NetworkID: nidStr})
	if info.Code == ErrCodeKicked {
		m.emitLocked(Event{Type: EventKicked, NetworkID: nidStr, Message: info.Message})
	}
	if info.Code == ErrCodeNetworkDeleted {
		m.emitLocked(Event{Type: EventNetworkDeleted, NetworkID: nidStr, Message: info.Message})
	}
	if invCleared {
		m.emitLocked(Event{Type: EventInvite, NetworkID: nidStr})
	}
	m.emitTrayIfChangedLocked()
	_ = s
}

// markMemberTerminalLocked 校验会话仍是该网络当前成员会话后写入终态（调用方持有 m.mu）。
// 返回是否实际写入。
func (m *Manager) markMemberTerminalLocked(nid protocol.NetworkID, s *session, info terminalInfo) bool {
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember {
		return false
	}
	if s != nil && m.memberSessions[nid] != s {
		// 旧会话/被替换会话的回调不得覆盖当前状态。
		return false
	}
	m.applyTerminalLocked(idx, s, info)
	return true
}

// markMemberTerminal 把成员网络置为终态（被踢/拉黑/指纹变化/网络删除/成员不存在/被接管等），
// 需要时作废本地旧成员凭据并持久化，之后不再自动重连。
func (m *Manager) markMemberTerminal(nid protocol.NetworkID, s *session, info terminalInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.markMemberTerminalLocked(nid, s, info)
}

// handleMemberFingerprintChanged 在本机设备指纹与本地成员档案缓存不一致时调用：
// 自动作废本地旧成员凭据（member_id/member_role/fingerprint_hash/设备种子/邀请明文/隧道登记），
// 停止重连并提示需要新邀请码以新设备身份加入；旧服务端成员记录保留给管理员/房主踢出。
func (m *Manager) handleMemberFingerprintChanged(nid protocol.NetworkID, s *session, p config.NetworkProfile, cur protocol.DeviceFingerprintHash) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember {
		return
	}
	if s != nil && m.memberSessions[nid] != s {
		return
	}
	info := terminalInfo{Code: ErrCodeFingerprintChanged, Message: apiErrorText(ErrCodeFingerprintChanged), At: m.nowUnix()}
	m.applyTerminalLocked(idx, s, info)
	_ = p
	_ = cur
}

// handleMemberKicked 处理 EVENT_KICKED：写入终态、作废本地凭据并关闭会话（随后关闭码 ConnErrKicked 亦为权威终态）。
func (m *Manager) handleMemberKicked(nid protocol.NetworkID, s *session) {
	info := terminalInfo{Code: ErrCodeKicked, Message: apiErrorText(ErrCodeKicked)}
	m.mu.Lock()
	if m.closed || !m.markMemberTerminalLocked(nid, s, info) {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	if s != nil {
		go s.stop()
	}
}

// handleMemberNetworkDeleted 处理 EVENT_NETWORK_DELETED：写入终态、作废本地凭据并关闭会话。
func (m *Manager) handleMemberNetworkDeleted(nid protocol.NetworkID, s *session) {
	info := terminalInfo{Code: ErrCodeNetworkDeleted, Message: apiErrorText(ErrCodeNetworkDeleted)}
	m.mu.Lock()
	if m.closed || !m.markMemberTerminalLocked(nid, s, info) {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	if s != nil {
		go s.stop()
	}
}
