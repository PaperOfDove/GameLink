package server

import (
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 邀请码 v2 服务端实现：
//   - 每个邀请者身份（房主、各成员）同一时刻至多一张存储 active 邀请记录；重复 INVITE_CREATE 原子替换；
//   - 服务端只保存 key_hash（永不接触/记录明文），响应与事件仅含不含 key_hash 的公开元数据；
//   - 过期是读取时由服务器时钟派生的（ToRecord(now)），不写回存储；
//   - 可见/撤销范围由 protocol.CanSeeInvite 统一判定；列表/事件按接收者过滤后全量下发。

// uniqueInviteIDLocked 生成在网络邀请记录中唯一的邀请记录标识。
func (s *Server) uniqueInviteIDLocked(invites []config.PersistedInviteRecord) (protocol.InviteID, error) {
	for i := 0; i < 32; i++ {
		id, err := protocol.NewInviteID()
		if err != nil {
			return protocol.InviteID{}, err
		}
		if id.IsZero() {
			continue
		}
		clash := false
		for j := range invites {
			if invites[j].InviteID == id {
				clash = true
				break
			}
		}
		if clash {
			continue
		}
		return id, nil
	}
	return protocol.InviteID{}, protocol.ErrInvalidID
}

// inviterStatusLocked 返回邀请记录中邀请者的当前存在性与角色（用于 CanSeeInvite）：
// 房主记录视为存在且角色 1；成员记录取当前成员表（被踢出者不存在）。
func (s *Server) inviterStatusLocked(n *network, r config.PersistedInviteRecord) (exists bool, role protocol.Role) {
	if r.InviterType == protocol.OwnerTypeHost {
		return true, protocol.RoleHost
	}
	if m := n.members[r.InviterID]; m != nil {
		return true, m.role
	}
	return false, 0
}

// visibleInvitesLocked 返回 actor 可见的邀请记录公开元数据（ToRecord(now) 派生过期），
// 按 (created_at, invite_id) 升序（与 n.invites 的维护顺序一致）；空时为非 nil 空切片。
func (s *Server) visibleInvitesLocked(n *network, actorRole protocol.Role, actorMemberID protocol.MemberID, now int64) []protocol.InviteRecord {
	out := make([]protocol.InviteRecord, 0, len(n.invites))
	for i := range n.invites {
		r := n.invites[i]
		rec := r.ToRecord(now)
		exists, inviterRole := s.inviterStatusLocked(n, r)
		if protocol.CanSeeInvite(actorRole, actorMemberID, rec, exists, inviterRole) {
			out = append(out, rec)
		}
	}
	return out
}

// broadcastInviteStateLocked 向网络全部已绑定在线会话各发送一份按其权限过滤后的邀请记录全量事件。
// 注意：在线成员的角色/身份以成员记录为准；已解绑/被踢连接不在 boundConns 中。
func (s *Server) broadcastInviteStateLocked(n *network, now int64) {
	if n.deleted {
		return
	}
	send := func(c *conn, role protocol.Role, mid protocol.MemberID) {
		list := s.visibleInvitesLocked(n, role, mid, now)
		f, err := s.encodeEventFor(protocol.TypeEventInviteState, protocol.InviteStateEvent{NetworkID: n.id, Invites: list})
		if err != nil {
			s.logger.Error("encode invite state event failed", "network", shortID(n.id.String()), "error", err)
			return
		}
		c.enqueue(f)
	}
	if n.host != nil {
		send(n.host, protocol.RoleHost, protocol.MemberID{})
	}
	for _, m := range n.members {
		if m.conn != nil {
			send(m.conn, m.role, m.id)
		}
	}
}

// handleInviteCreate 创建或替换自己的唯一 active 邀请码（房主/管理员/玩家；访客 FORBIDDEN）。
func (s *Server) handleInviteCreate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.InviteCreateRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, actorID, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	// 权限：访客无邀请码。
	if !protocol.CanCreateInvite(actorRole) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeForbidden, "guests cannot create invites")
		return
	}
	// 字段：key_hash 非零 → BAD_REQUEST；TTL 按当前角色允许值 → INVITE_TTL_INVALID。
	if req.KeyHash.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeBadRequest, "invalid key_hash")
		return
	}
	if !protocol.InviteTTLAllowed(actorRole, req.TTLSeconds) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeInviteTTLInvalid, "ttl_seconds not allowed for role")
		return
	}
	// 去重：该网络任何已有邀请记录（含终态）的 key_hash 相同 → INVITE_CONFLICT（密钥不得复用）。
	conflict := 0
	for i := range n.invites {
		if n.invites[i].KeyHash.Equal(req.KeyHash) {
			conflict = 1
		}
	}
	if conflict == 1 {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeInviteConflict, "invite key already used")
		return
	}
	inviterType := protocol.OwnerTypeHost
	inviterID := protocol.MemberID{}
	if actorRole != protocol.RoleHost {
		inviterType = protocol.OwnerTypeMember
		inviterID = actorID
	}
	// 在副本上原子构造新邀请表，失败时不改动 n.invites。
	next := append(make([]config.PersistedInviteRecord, 0, len(n.invites)+1), n.invites...)
	for i := range next {
		r := &next[i]
		if r.Status == protocol.InviteStatusActive && r.InviterType == inviterType && r.InviterID == inviterID {
			// 旧 active（即使已过期）→ replaced。
			r.Status = protocol.InviteStatusReplaced
			r.InvalidReason = protocol.InviteReasonReplaced
			r.InvalidatedAt = now
		}
	}
	iid, err := s.uniqueInviteIDLocked(next)
	if err != nil {
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeInviteCreate, req.ID)
		return
	}
	expiresAt := int64(0)
	if req.TTLSeconds != 0 {
		expiresAt = now + req.TTLSeconds
	}
	newRec := config.PersistedInviteRecord{
		InviteID:    iid,
		InviterType: inviterType,
		InviterID:   inviterID,
		InviterRole: actorRole,
		KeyHash:     req.KeyHash,
		TTLSeconds:  req.TTLSeconds,
		ExpiresAt:   expiresAt,
		CreatedAt:   now,
		Status:      protocol.InviteStatusActive,
	}
	next = append(next, newRec)
	sortInvites(next)
	// 历史保留上限：超 MaxInviteRecordsPerNetwork 时淘汰最旧终态记录（(created_at, invite_id) 升序），永不淘汰 active。
	for len(next) > protocol.MaxInviteRecordsPerNetwork {
		idx := -1
		for i := range next {
			if next[i].Status != protocol.InviteStatusActive {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		next = append(next[:idx], next[idx+1:]...)
	}
	if len(next) > protocol.MaxInviteRecordsPerNetwork {
		// 仅当活跃邀请者身份数超过历史上限时可能发生（默认/合法上限下不会）。拒绝且不改动状态。
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteCreate, req.ID, protocol.CodeInternal, "invite history capacity exhausted")
		return
	}
	oldInvites := n.invites
	n.invites = next
	if err := s.persistLocked(); err != nil {
		n.invites = oldInvites
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeInviteCreate, req.ID)
		return
	}
	// 邀请记录变化不进入 NetworkState、不递增 revision，仅通过 EVENT_INVITE_STATE 同步。
	s.broadcastInviteStateLocked(n, now)
	out := newRec.ToRecord(now)
	netID := n.id
	inviteCount := len(n.invites)
	s.mu.Unlock()
	s.logger.Info("invite created", "network", shortID(netID.String()), "invites", inviteCount, "ttl_seconds", req.TTLSeconds)
	c.sendOK(protocol.TypeInviteCreate, req.ID, protocol.InviteData{Invite: out})
}

// handleInviteRevoke 按可见范围撤销邀请记录；仅存储状态 active 可撤销（已过期但存储 active 亦可 → revoked）。
func (s *Server) handleInviteRevoke(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.InviteRevokeRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, actorID, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.InviteID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, protocol.CodeBadRequest, "invalid invite_id")
		return
	}
	idx := -1
	for i := range n.invites {
		if n.invites[i].InviteID == req.InviteID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, protocol.CodeInviteNotFound, "invite not found")
		return
	}
	rec := n.invites[idx]
	exists, inviterRole := s.inviterStatusLocked(n, rec)
	if !protocol.CanSeeInvite(actorRole, actorID, rec.ToRecord(now), exists, inviterRole) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if rec.Status != protocol.InviteStatusActive {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteRevoke, req.ID, protocol.CodeInviteNotActive, "invite is not active")
		return
	}
	old := rec
	rec.Status = protocol.InviteStatusRevoked
	rec.InvalidReason = protocol.InviteReasonRevoked
	rec.InvalidatedAt = now
	n.invites[idx] = rec
	if err := s.persistLocked(); err != nil {
		n.invites[idx] = old
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeInviteRevoke, req.ID)
		return
	}
	s.broadcastInviteStateLocked(n, now)
	out := rec.ToRecord(now)
	netID := n.id
	s.mu.Unlock()
	s.logger.Info("invite revoked", "network", shortID(netID.String()))
	c.sendOK(protocol.TypeInviteRevoke, req.ID, protocol.InviteData{Invite: out})
}

// handleInviteList 返回当前会话可见的邀请记录元数据（所有角色可调用，按权限过滤）。
func (s *Server) handleInviteList(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.InviteListRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteList, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, actorID, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteList, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	list := s.visibleInvitesLocked(n, actorRole, actorID, now)
	s.mu.Unlock()
	c.sendOK(protocol.TypeInviteList, req.ID, protocol.InviteListData{Invites: list})
}
