package server

import (
	"sort"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// ---- 基础请求：HELLO / PING ----

func (s *Server) handleHello(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.HelloRequest](c, f)
	if !ok {
		return
	}
	// HELLO.protocol 非 0 且不等于 2 → UNSUPPORTED_VERSION 后以 ConnErrProtocolError 关闭。
	// 失败帧按权威交付路径写出（等待对端确认，有界），关闭 reason 追加 `; code=UNSUPPORTED_VERSION`。
	if req.Protocol != 0 && req.Protocol != protocol.ProtocolVersion {
		frame := protocol.ErrorFrame(protocol.TypeHello, req.ID, protocol.CodeUnsupportedVersion, "unsupported protocol version")
		c.enqueueFailClose(&frame, protocol.CodeUnsupportedVersion, protocol.ConnErrProtocolError, "unsupported protocol version")
		return
	}
	nonce, err := protocol.NewNonce()
	if err != nil || nonce.IsZero() {
		c.sendFail(protocol.TypeHello, req.ID, protocol.CodeInternal, "internal error")
		return
	}
	s.mu.Lock()
	if c.detached || c.helloDone || c.closing.Load() {
		s.mu.Unlock()
		c.closeImmediate(protocol.ConnErrProtocolError, "unexpected HELLO")
		return
	}
	c.helloDone = true
	c.nonce = nonce
	// v0.2.5：记录对端 HELLO.capabilities 是否含 "vlan"（仅此类已绑定在线会话接收 EVENT_VLAN_STATE）。
	// 旧客户端不携带 capabilities → 保持 false，行为完全不变。
	c.vlanAnnounced = protocol.HasCapability(req.Capabilities, protocol.CapabilityVLAN)
	s.mu.Unlock()
	caps := s.capabilityData()
	c.sendOK(protocol.TypeHello, req.ID, protocol.ServerHelloData{
		Protocol:     protocol.ProtocolVersion,
		Nonce:        nonce,
		ServerTime:   s.now().Unix(),
		ServerName:   s.cfg.ServerName,
		Limits:       s.limits,
		Capabilities: caps.Capabilities,
		VLAN:         caps.VLAN,
	})
}

func (s *Server) handlePing(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.PingRequest](c, f)
	if !ok {
		return
	}
	c.sendOK(protocol.TypePing, req.ID, protocol.PingData{ServerTime: s.now().Unix()})
}

// ---- 认证：房主 ----

func (s *Server) handleHostAuth(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.HostAuthRequest](c, f)
	if !ok {
		return
	}
	wall := time.Now()
	s.mu.Lock()
	if c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeHostAuth, req.ID, protocol.CodeAlreadyAuthenticated, "already authenticated")
		return
	}
	st := s.ipStateLocked(c.ip)
	if st.authFails.count(wall) >= s.rates.AuthFailuresPerMinutePerIP {
		retry := windowRetryMS(st.authFails.retryAfter(wall))
		s.mu.Unlock()
		c.sendFailCloseRetry(protocol.TypeHostAuth, req.ID, protocol.CodeRateLimited, "too many authentication failures", retry, protocol.ConnErrAuthFailed, "auth rate limited")
		return
	}
	nonce := c.nonce
	s.mu.Unlock()

	if req.Signature.IsZero() || !protocol.VerifyHostAuth(s.hostPub, nonce, req.Signature) {
		s.mu.Lock()
		s.recordAuthFailureLocked(c, wall)
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeHostAuth, req.ID, protocol.CodeUnauthorized, "host authentication failed", protocol.ConnErrAuthFailed, "auth failed")
		return
	}

	s.mu.Lock()
	if c.detached || c.closing.Load() || c.authExpired {
		s.mu.Unlock()
		return
	}
	c.authenticated = true
	c.kind = sessHost
	if c.hostNets == nil {
		c.hostNets = make(map[protocol.NetworkID]*network)
	}
	c.stopAuthTimerLocked()
	s.mu.Unlock()
	s.logger.Info("host authenticated", "conn", c.seq, "host_key_id", s.hostKeyID)
	c.sendOK(protocol.TypeHostAuth, req.ID, protocol.HostAuthData{ServerTime: s.now().Unix(), HostKeyID: s.hostKeyID})
}

// ---- 认证：成员 ----

// recordAuthFailureLocked 在按 IP 的认证失败滑动窗口中记录一次失败。
func (s *Server) recordAuthFailureLocked(c *conn, wall time.Time) {
	s.ipStateLocked(c.ip).authFails.add(wall)
}

// authJoinRateLimitedLocked 检查按 IP 的认证失败窗口与加入尝试窗口；受限时返回 retry_after_ms。
// 允许时会把本次尝试计入加入尝试窗口。
func (s *Server) authJoinRateLimitedLocked(st *ipState, wall time.Time) int {
	if st.authFails.count(wall) >= s.rates.AuthFailuresPerMinutePerIP {
		return windowRetryMS(st.authFails.retryAfter(wall))
	}
	if !st.joins.allow(wall) {
		return windowRetryMS(st.joins.retryAfter(wall))
	}
	return 0
}

// uniqueMemberIDLocked 生成在网络上唯一（不与现存成员或封禁记录的前成员 ID 冲突）的成员标识。
func (s *Server) uniqueMemberIDLocked(n *network) (protocol.MemberID, error) {
	for i := 0; i < 32; i++ {
		id, err := protocol.NewMemberID()
		if err != nil {
			return protocol.MemberID{}, err
		}
		if id.IsZero() {
			continue
		}
		if _, ok := n.members[id]; ok {
			continue
		}
		clash := false
		for _, b := range n.banned {
			if b.FormerMemberID == id {
				clash = true
				break
			}
		}
		if clash {
			continue
		}
		return id, nil
	}
	return protocol.MemberID{}, protocol.ErrInvalidID
}

// isFingerprintBannedLocked 以常量时间比较检查设备指纹哈希是否在该网络永久拉黑集合中。
func (s *Server) isFingerprintBannedLocked(n *network, fp protocol.DeviceFingerprintHash) bool {
	banned := 0
	for _, b := range n.banned {
		if b.FingerprintHash.Equal(fp) {
			banned = 1
		}
	}
	return banned == 1
}

// findActiveInviteByHashLocked 在网络的邀请记录中按 key_hash 常量时间比较查找存储状态为 active 的记录。
// 对全部记录都执行比较（不提前退出）；只有 active 记录可被用于加入。
func (s *Server) findActiveInviteByHashLocked(n *network, hash protocol.InviteKeyHash) (config.PersistedInviteRecord, bool) {
	var found config.PersistedInviteRecord
	ok := false
	for i := range n.invites {
		r := n.invites[i]
		if r.KeyHash.Equal(hash) && r.Status == protocol.InviteStatusActive {
			found = r
			ok = true
		}
	}
	return found, ok
}

// inviteRecordConsistentLocked 是 MEMBER_JOIN 的纵深校验：邀请者当前有效 + TTL/到期字段一致。
func (s *Server) inviteRecordConsistentLocked(n *network, rec config.PersistedInviteRecord) bool {
	if !protocol.InviteTTLAllowed(rec.InviterRole, rec.TTLSeconds) {
		return false
	}
	if rec.TTLSeconds == 0 {
		if rec.ExpiresAt != 0 {
			return false
		}
	} else if rec.ExpiresAt != rec.CreatedAt+rec.TTLSeconds {
		return false
	}
	switch rec.InviterType {
	case protocol.OwnerTypeHost:
		return rec.InviterRole == protocol.RoleHost && rec.InviterID.IsZero()
	case protocol.OwnerTypeMember:
		m := n.members[rec.InviterID]
		return m != nil && m.role == rec.InviterRole && (rec.InviterRole == protocol.RoleAdmin || rec.InviterRole == protocol.RolePlayer)
	default:
		return false
	}
}

// handleMemberJoin 处理 MEMBER_JOIN：校验顺序严格按 docs/protocol.md §4.5.1。
// 任何邀请码加入的成员初始角色恒为访客（4）。
func (s *Server) handleMemberJoin(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberJoinRequest](c, f)
	if !ok {
		return
	}
	wall := time.Now()
	now := s.now().Unix()
	nickname := protocol.NormalizeNickname(req.Nickname)
	s.mu.Lock()
	if c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberJoin, req.ID, protocol.CodeAlreadyAuthenticated, "already authenticated")
		return
	}
	st := s.ipStateLocked(c.ip)
	if retry := s.authJoinRateLimitedLocked(st, wall); retry > 0 {
		s.mu.Unlock()
		c.sendFailCloseRetry(protocol.TypeMemberJoin, req.ID, protocol.CodeRateLimited, "too many join attempts", retry, protocol.ConnErrAuthFailed, "auth rate limited")
		return
	}
	// 字段校验失败 → BAD_REQUEST（不关闭连接、不计入认证失败）。
	if req.NetworkID.IsZero() || req.InviteKey.IsZero() || req.DevicePublicKey.IsZero() || req.FingerprintHash.IsZero() ||
		!protocol.ValidName(req.DeviceName) || protocol.ValidateNickname(nickname) != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberJoin, req.ID, protocol.CodeBadRequest, "invalid join request")
		return
	}
	fail := func(code, msg string) {
		st.authFails.add(wall)
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberJoin, req.ID, code, msg, protocol.ConnErrAuthFailed, "auth failed")
	}
	n := s.networks[req.NetworkID]
	if n == nil || n.deleted {
		fail(protocol.CodeNetworkNotFound, "network not found")
		return
	}
	// 永久拉黑集合优先于邀请校验（即使持有新邀请码也拒绝）。
	if s.isFingerprintBannedLocked(n, req.FingerprintHash) {
		fail(protocol.CodeDeviceBanned, "device banned")
		return
	}
	inv, ok := s.findActiveInviteByHashLocked(n, req.InviteKey.Hash())
	if !ok || !s.inviteRecordConsistentLocked(n, inv) {
		fail(protocol.CodeInviteInvalid, "invalid invite")
		return
	}
	if inv.ExpiresAt != 0 && now >= inv.ExpiresAt {
		fail(protocol.CodeInviteExpired, "invite expired")
		return
	}
	// 同网络相同指纹只能绑定一个成员（在线或离线均计）。
	dup := 0
	for _, m := range n.members {
		if m.fingerprint.Equal(req.FingerprintHash) {
			dup = 1
		}
	}
	if dup == 1 {
		fail(protocol.CodeFingerprintInUse, "device fingerprint already bound")
		return
	}
	if len(n.members) >= s.limits.MaxMembersPerNetwork {
		fail(protocol.CodeMemberLimit, "member limit reached")
		return
	}
	if c.detached || c.closing.Load() || c.authExpired {
		// 正在关闭/已超时的连接不再建立会话（不发送响应）。
		s.mu.Unlock()
		return
	}
	mid, err := s.uniqueMemberIDLocked(n)
	if err != nil {
		fail(protocol.CodeInternal, "internal error")
		return
	}
	oldRev, oldUpd := n.revision, n.updatedAt
	rec := &memberRec{
		id:          mid,
		role:        protocol.RoleGuest,
		pub:         req.DevicePublicKey,
		fingerprint: req.FingerprintHash,
		deviceName:  req.DeviceName,
		nickname:    nickname,
		joinedAt:    now,
		lastSeenAt:  now,
		conn:        c,
	}
	n.members[mid] = rec
	c.kind = sessMember
	c.memberNet = n
	c.memberID = mid
	c.authenticated = true
	c.stopAuthTimerLocked()
	touchNetworkLocked(n, now)
	auth := protocol.MemberAuthData{MemberID: mid, Role: protocol.RoleGuest, Network: s.networkStateLocked(n)}
	if err := s.persistLocked(); err != nil {
		// 回滚内存成员记录与会话绑定（state_file 仍为上一成功版本）。
		delete(n.members, mid)
		n.revision, n.updatedAt = oldRev, oldUpd
		c.kind = sessNone
		c.memberNet = nil
		c.memberID = protocol.MemberID{}
		c.authenticated = false
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberJoin, req.ID, protocol.CodeInternal, "internal error", protocol.ConnErrAuthFailed, "internal error")
		return
	}
	s.broadcastNetworkStateLocked(n)
	memberCount := len(n.members)
	netID := n.id
	s.mu.Unlock()
	s.logger.Info("member joined", "network", shortID(netID.String()), "member", shortID(mid.String()), "members", memberCount)
	c.sendOK(protocol.TypeMemberJoin, req.ID, auth)
}

// handleMemberResume 处理 MEMBER_RESUME：设备签名 + 绑定指纹一致 + 未封禁；同成员新连接接管旧连接。
func (s *Server) handleMemberResume(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberResumeRequest](c, f)
	if !ok {
		return
	}
	wall := time.Now()
	now := s.now().Unix()
	s.mu.Lock()
	if c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberResume, req.ID, protocol.CodeAlreadyAuthenticated, "already authenticated")
		return
	}
	st := s.ipStateLocked(c.ip)
	if retry := s.authJoinRateLimitedLocked(st, wall); retry > 0 {
		s.mu.Unlock()
		c.sendFailCloseRetry(protocol.TypeMemberResume, req.ID, protocol.CodeRateLimited, "too many join attempts", retry, protocol.ConnErrAuthFailed, "auth rate limited")
		return
	}
	if req.NetworkID.IsZero() || req.MemberID.IsZero() || req.FingerprintHash.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberResume, req.ID, protocol.CodeBadRequest, "invalid resume request")
		return
	}
	fail := func(code, msg string) {
		st.authFails.add(wall)
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberResume, req.ID, code, msg, protocol.ConnErrAuthFailed, "auth failed")
	}
	n := s.networks[req.NetworkID]
	if n == nil || n.deleted {
		fail(protocol.CodeNetworkNotFound, "network not found")
		return
	}
	if s.isFingerprintBannedLocked(n, req.FingerprintHash) {
		fail(protocol.CodeDeviceBanned, "device banned")
		return
	}
	rec := n.members[req.MemberID]
	if rec == nil {
		fail(protocol.CodeMemberNotFound, "member not found")
		return
	}
	if !rec.fingerprint.Equal(req.FingerprintHash) {
		fail(protocol.CodeFingerprintMismatch, "device fingerprint mismatch")
		return
	}
	if req.Signature.IsZero() || !protocol.VerifyMemberResume(rec.pub.Ed25519(), c.nonce, req.NetworkID, req.MemberID, req.Signature) {
		fail(protocol.CodeUnauthorized, "member authentication failed")
		return
	}
	if c.detached || c.closing.Load() || c.authExpired {
		s.mu.Unlock()
		return
	}
	old := rec.conn
	oldRev, oldUpd := n.revision, n.updatedAt
	oldLastSeen := rec.lastSeenAt
	wasOnline := old != nil
	takeover := false
	if old != nil && old != c {
		// 同一成员的新连接接管：旧连接移除绑定并回收全部中继资源，随后 EVENT_GOING_AWAY 并关闭。
		takeover = true
		old.kind = sessNone
		old.memberNet = nil
		old.memberID = protocol.MemberID{}
		s.dropConnRelaysLocked(old, relayTerm{requesterCode: protocol.RelayErrForbidden, ownerCode: protocol.RelayErrOwnerOffline})
		if ev, err := encodeEvent(protocol.TypeEventGoingAway, protocol.GoingAwayEvent{Reason: "replaced"}); err == nil {
			old.enqueueClose(&ev, protocol.ConnErrGoingAway, "replaced")
		} else {
			old.closeImmediate(protocol.ConnErrGoingAway, "replaced")
		}
	}
	rec.conn = c
	rec.lastSeenAt = now
	c.kind = sessMember
	c.memberNet = n
	c.memberID = rec.id
	c.authenticated = true
	c.stopAuthTimerLocked()
	// 可见字段实际变化：在线状态翻转（离线→在线）或 last_seen_at 变化。
	changed := !wasOnline || now != oldLastSeen
	if changed {
		touchNetworkLocked(n, now)
	}
	auth := protocol.MemberAuthData{MemberID: rec.id, Role: rec.role, Network: s.networkStateLocked(n)}
	role := rec.role
	memberID := rec.id
	netID := n.id
	if err := s.persistLocked(); err != nil {
		// 尽力回滚成员记录（旧连接可能已被接管关闭）；state_file 保持上一成功版本。
		rec.conn = old
		rec.lastSeenAt = oldLastSeen
		n.revision, n.updatedAt = oldRev, oldUpd
		c.kind = sessNone
		c.memberNet = nil
		c.memberID = protocol.MemberID{}
		c.authenticated = false
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberResume, req.ID, protocol.CodeInternal, "internal error", protocol.ConnErrAuthFailed, "internal error")
		return
	}
	if changed {
		s.broadcastNetworkStateLocked(n)
	}
	s.mu.Unlock()
	s.logger.Info("member resumed", "network", shortID(netID.String()), "member", shortID(memberID.String()), "takeover", takeover, "role", role.String())
	c.sendOK(protocol.TypeMemberResume, req.ID, auth)
}

// ---- 成员管理：角色变更 / 踢出 ----

type tunnelDrop struct {
	serviceID protocol.ServiceID
	code      protocol.RelayErrorCode
}

// recomputeMemberTunnelFlagsLocked 按成员当前角色重算其全部自有隧道的 quota_disabled / guest_retained /
// 强制 enabled，并在可变标记实际变化时刷新 updated_at。返回由可路由变为不可路由、需要回收中继资源的隧道
// 及应使用的重置错误码（调用方在持久化成功后执行回收）。
func (s *Server) recomputeMemberTunnelFlagsLocked(n *network, rec *memberRec, now int64) []tunnelDrop {
	own := make([]*protocol.Tunnel, 0, len(n.tunnels))
	for _, t := range n.tunnels {
		if t.OwnerType == protocol.OwnerTypeMember && t.OwnerID == rec.id {
			own = append(own, t)
		}
	}
	if len(own) == 0 {
		return nil
	}
	ownerOnline := rec.conn != nil
	oldRoutable := make(map[protocol.ServiceID]bool, len(own))
	for _, t := range own {
		oldRoutable[t.ServiceID] = t.Routable(ownerOnline)
	}
	switch rec.role {
	case protocol.RoleGuest:
		// 访客保留：全部强制 enabled=false、guest_retained=true、quota_disabled=false；锁原样保留。
		for _, t := range own {
			if t.GuestRetained && !t.QuotaDisabled && !t.Enabled {
				continue
			}
			t.GuestRetained = true
			t.QuotaDisabled = false
			t.Enabled = false
			t.UpdatedAt = now
		}
	case protocol.RolePlayer:
		// 玩家配额：按 (created_at DESC, service_id DESC) 最新 2 条免配额，其余 quota_disabled=true；
		// 不改变 enabled 与 lock。
		order := append([]*protocol.Tunnel(nil), own...)
		sort.Slice(order, func(i, j int) bool {
			if order[i].CreatedAt != order[j].CreatedAt {
				return order[i].CreatedAt > order[j].CreatedAt
			}
			return compareIDs(order[i].ServiceID[:], order[j].ServiceID[:]) > 0
		})
		rank := make(map[protocol.ServiceID]int, len(order))
		for i, t := range order {
			rank[t.ServiceID] = i
		}
		for _, t := range own {
			wantQuota := rank[t.ServiceID] >= protocol.PlayerTunnelQuota
			if t.GuestRetained || t.QuotaDisabled != wantQuota {
				t.GuestRetained = false
				t.QuotaDisabled = wantQuota
				t.UpdatedAt = now
			}
		}
	case protocol.RoleAdmin:
		for _, t := range own {
			if t.GuestRetained || t.QuotaDisabled {
				t.GuestRetained = false
				t.QuotaDisabled = false
				t.UpdatedAt = now
			}
		}
	}
	var drops []tunnelDrop
	for _, t := range own {
		if oldRoutable[t.ServiceID] && !t.Routable(ownerOnline) {
			code := protocol.RelayErrServiceNotFound
			switch {
			case t.GuestRetained:
				code = protocol.RelayErrGuestRetained
			case t.Lock != nil:
				code = protocol.RelayErrTunnelLocked
			case t.QuotaDisabled:
				code = protocol.RelayErrQuotaDisabled
			case !t.Enabled:
				code = protocol.RelayErrTunnelDisabled
			}
			drops = append(drops, tunnelDrop{serviceID: t.ServiceID, code: code})
		}
	}
	return drops
}

// handleMemberSetRole 处理 MEMBER_SET_ROLE：房主可设任意成员为 2/3/4；管理员仅可改玩家↔访客。
func (s *Server) handleMemberSetRole(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberSetRoleRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberSetRole, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberSetRole, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	// 字段：目标角色只能 2/3/4；member_id 非零。
	if !req.Role.IsMember() || req.MemberID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberSetRole, req.ID, protocol.CodeBadRequest, "invalid role or member_id")
		return
	}
	target := n.members[req.MemberID]
	if target == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberSetRole, req.ID, protocol.CodeMemberNotFound, "member not found")
		return
	}
	if !protocol.CanManageRole(actorRole, target.role, req.Role) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberSetRole, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if target.role == req.Role {
		// 幂等无操作：不失效邀请、不递增 revision。
		snap := s.networkStateLocked(n)
		s.mu.Unlock()
		c.sendOK(protocol.TypeMemberSetRole, req.ID, protocol.NetworkData{Network: snap})
		return
	}
	oldRole := target.role
	oldRev, oldUpd := n.revision, n.updatedAt
	oldInvites := append([]config.PersistedInviteRecord(nil), n.invites...)
	type memberTunnelSnap struct {
		sid protocol.ServiceID
		tun protocol.Tunnel
	}
	var oldOwnTunnels []memberTunnelSnap
	for sid, t := range n.tunnels {
		if t.OwnerType == protocol.OwnerTypeMember && t.OwnerID == target.id {
			cp := *t
			if cp.Lock != nil {
				lc := *cp.Lock
				cp.Lock = &lc
			}
			oldOwnTunnels = append(oldOwnTunnels, memberTunnelSnap{sid: sid, tun: cp})
		}
	}
	target.role = req.Role
	// 邀请失效：任何实际角色变更 → 目标自己的 active 邀请 → invalid/role_changed。
	invitesChanged := false
	for i := range n.invites {
		r := &n.invites[i]
		if r.Status == protocol.InviteStatusActive && r.InviterType == protocol.OwnerTypeMember && r.InviterID == target.id {
			r.Status = protocol.InviteStatusInvalid
			r.InvalidReason = protocol.InviteReasonRoleChanged
			r.InvalidatedAt = now
			invitesChanged = true
		}
	}
	drops := s.recomputeMemberTunnelFlagsLocked(n, target, now)
	// v0.2.5 VLAN：降级为访客时删除该成员在全部房间的租约（guest 不得持有租约）；admin↔player 保留租约。
	var vlanRemoved []vlanLeaseRemoval
	if req.Role == protocol.RoleGuest {
		vlanRemoved = s.removeMemberVLANLeasesLocked(n, target.id)
	}
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		// 落盘失败：完整回滚本次角色变更相关内存状态（角色、邀请记录、自有隧道标记、VLAN 租约、revision），
		// 不确认成功、不广播；已回收的中继资源由客户端重试/重连恢复（既有语义）。
		target.role = oldRole
		n.invites = oldInvites
		for _, snap := range oldOwnTunnels {
			cp := snap.tun
			if cp.Lock != nil {
				lc := *cp.Lock
				cp.Lock = &lc
			}
			n.tunnels[snap.sid] = &cp
		}
		restoreRemovedVLANLeasesLocked(vlanRemoved)
		n.revision, n.updatedAt = oldRev, oldUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeMemberSetRole, req.ID)
		return
	}
	for _, d := range drops {
		s.dropServiceRelaysLocked(n, d.serviceID, relayTerm{requesterCode: d.code, ownerCode: d.code})
	}
	s.broadcastNetworkStateLocked(n)
	if invitesChanged {
		s.broadcastInviteStateLocked(n, now)
	}
	if len(vlanRemoved) > 0 {
		resetConnVLANReassemblyLocked(target.conn)
		s.broadcastVLANStateLocked(n, s.vlanStateLocked(n))
	}
	netID := n.id
	targetID := target.id
	s.mu.Unlock()
	s.logger.Info("member role changed", "network", shortID(netID.String()), "member", shortID(targetID.String()), "from", oldRole.String(), "to", req.Role.String())
	c.sendOK(protocol.TypeMemberSetRole, req.ID, protocol.NetworkData{Network: snap})
}

// handleMemberKick 处理 MEMBER_KICK：原子删除成员/其全部隧道、作废其 active 邀请、永久拉黑指纹并断开。
func (s *Server) handleMemberKick(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberKickRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.MemberID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeBadRequest, "invalid member_id")
		return
	}
	target := n.members[req.MemberID]
	if target == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeMemberNotFound, "member not found")
		return
	}
	if !protocol.CanKickMember(actorRole, target.role) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	// 1) 永久拉黑设备指纹（网络存续期间永久保留；网络删除才清除）。
	n.banned[target.fingerprint] = config.PersistedBannedFingerprint{
		FingerprintHash: target.fingerprint,
		BannedAt:        now,
		FormerMemberID:  target.id,
		Reason:          "kicked",
	}
	// 2) 删除该成员的全部隧道并回收其全部中继资源（请求者流重置 ServiceNotFound）。
	for sid, t := range n.tunnels {
		if t.OwnerType == protocol.OwnerTypeMember && t.OwnerID == target.id {
			s.dropServiceRelaysLocked(n, sid, relayTerm{requesterCode: protocol.RelayErrServiceNotFound, ownerCode: protocol.RelayErrServiceNotFound})
			delete(n.tunnels, sid)
		}
	}
	// 3) 作废该成员作为邀请者的全部 active 邀请（invalid/inviter_removed）。
	invitesChanged := false
	for i := range n.invites {
		r := &n.invites[i]
		if r.Status == protocol.InviteStatusActive && r.InviterType == protocol.OwnerTypeMember && r.InviterID == target.id {
			r.Status = protocol.InviteStatusInvalid
			r.InvalidReason = protocol.InviteReasonInviterRemoved
			r.InvalidatedAt = now
			invitesChanged = true
		}
	}
	// 4) 移除成员记录；在线成员解除绑定并回收全部中继资源，发送 EVENT_KICKED 后以 ConnErrKicked 关闭。
	// v0.2.5 VLAN：同时删除该成员在全部房间的租约并丢弃其未完成重组条目。
	targetConn := target.conn
	targetID := target.id
	vlanRemoved := s.removeMemberVLANLeasesLocked(n, targetID)
	delete(n.members, targetID)
	if targetConn != nil {
		s.dropConnRelaysLocked(targetConn, relayTerm{requesterCode: protocol.RelayErrServiceNotFound, ownerCode: protocol.RelayErrServiceNotFound})
		targetConn.kind = sessNone
		targetConn.memberNet = nil
		targetConn.memberID = protocol.MemberID{}
		if ev, err := encodeEvent(protocol.TypeEventKicked, protocol.KickedEvent{NetworkID: n.id, MemberID: targetID, Reason: "kicked"}); err == nil {
			targetConn.enqueueClose(&ev, protocol.ConnErrKicked, "kicked")
		} else {
			targetConn.closeImmediate(protocol.ConnErrKicked, "kicked")
		}
	}
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeMemberKick, req.ID)
		return
	}
	s.broadcastNetworkStateLocked(n)
	if invitesChanged {
		s.broadcastInviteStateLocked(n, now)
	}
	if len(vlanRemoved) > 0 {
		resetConnVLANReassemblyLocked(targetConn)
		s.broadcastVLANStateLocked(n, s.vlanStateLocked(n))
	}
	netID := n.id
	s.mu.Unlock()
	s.logger.Info("member kicked", "network", shortID(netID.String()), "member", shortID(targetID.String()))
	c.sendOK(protocol.TypeMemberKick, req.ID, protocol.NetworkData{Network: snap})
}

// cleanupConn 在连接控制循环结束后清理会话状态：
//   - 房主：对其仍绑定的每个网络解除绑定、host.online=false、host.last_seen_at=now、revision++、
//     回收指向房主隧道的请求者流（RelayErrOwnerOffline）与 UDP 路由、广播快照 + EVENT_HOST_PRESENCE(false)、
//     持久化；网络、成员、邀请、成员在线与会话均保留（网络不关闭）；
//   - 成员：若该连接仍是成员当前绑定（非接管/踢出/删除），记录保留为离线、last_seen_at=now、revision++、
//     回收其全部中继资源、广播快照、持久化；成员记录与其邀请保持有效；
//   - 释放全局/单 IP 连接计数。优雅停机期间不修改网络状态（停机前已落盘）。
func (s *Server) cleanupConn(c *conn) {
	now := s.now().Unix()
	s.mu.Lock()
	if c.detached {
		s.mu.Unlock()
		return
	}
	c.detached = true
	c.stopAuthTimerLocked()
	shuttingDown := s.shuttingDown
	// 先回收与连接相关的全部中继流/路由：作为所有者 → 请求者流重置 OwnerOffline；作为请求者 → Forbidden。
	s.dropConnRelaysLocked(c, relayTerm{requesterCode: protocol.RelayErrForbidden, ownerCode: protocol.RelayErrOwnerOffline})
	changed := false
	switch c.kind {
	case sessHost:
		for id, n := range c.hostNets {
			delete(c.hostNets, id)
			if n == nil || n.deleted || n.host != c {
				continue
			}
			n.host = nil
			if shuttingDown {
				continue
			}
			n.hostProfile.lastSeenAt = now
			touchNetworkLocked(n, now)
			s.broadcastNetworkStateLocked(n)
			s.broadcastHostPresenceLocked(n, false)
			changed = true
		}
	case sessMember:
		if n := c.memberNet; n != nil && !n.deleted {
			if rec := n.members[c.memberID]; rec != nil && rec.conn == c {
				rec.conn = nil
				rec.lastSeenAt = now
				if !shuttingDown {
					touchNetworkLocked(n, now)
					s.broadcastNetworkStateLocked(n)
					changed = true
				}
			}
		}
	}
	c.kind = sessNone
	c.memberNet = nil
	c.memberID = protocol.MemberID{}
	delete(s.conns, c)
	if st := s.ips[c.ip]; st != nil {
		if st.active > 0 {
			st.active--
		}
		st.lastSeen = time.Now()
	}
	if changed {
		_ = s.persistLocked()
	}
	s.mu.Unlock()
}
