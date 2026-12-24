package server

import (
	"github.com/game-link/game-link/pkg/protocol"
)

// 隧道（Tunnel）服务端实现（多所有者）：
//   - 所有权创建时确定（房主会话 → owner_type="host"；成员会话 → owner_type="member", owner_id=成员 ID）且永不变更；
//   - 仅所有者可改参数/启停（访客保留隧道仅可删除）；房主/管理员只能按权限锁定/解锁/删除他人隧道，不能改他人参数；
//   - 玩家配额：自有声明按 (created_at DESC, service_id DESC) 最新 2 条免配额，其余 quota_disabled=true（仍占配额）；
//   - 访客保留：所有者当前为访客 → guest_retained=true、enabled=false、quota_disabled=false，锁保留，仅可删除；
//   - 锁定：管理员仅可锁玩家隧道（admin 级，管理员/房主可解）；房主可锁管理员/玩家隧道（host 级，仅房主可解）；
//     已有 admin 锁可被房主升级为 host 锁；任何使隧道由可路由变为不可路由的变化立即回收其 TCP 流/UDP 路由。

// tunnelOwnerRoleLocked 返回隧道所有者的当前角色（房主隧道 → RoleHost；成员隧道 → 成员当前角色）。
func (s *Server) tunnelOwnerRoleLocked(n *network, t *protocol.Tunnel) protocol.Role {
	if t.OwnerType == protocol.OwnerTypeHost {
		return protocol.RoleHost
	}
	if m := n.members[t.OwnerID]; m != nil {
		return m.role
	}
	return 0
}

// tunnelExternalPortConflictLocked 检查同网络内 (protocol, external_port) 是否已被其他隧道占用（可排除自身）。
func (s *Server) tunnelExternalPortConflictLocked(n *network, protocolName string, externalPort int, exclude protocol.ServiceID) bool {
	for sid, other := range n.tunnels {
		if sid == exclude {
			continue
		}
		if other.Protocol == protocolName && other.ExternalPort == externalPort {
			return true
		}
	}
	return false
}

// handleTunnelCreate（0x0F）房主/管理员/玩家创建自有隧道（访客 FORBIDDEN）。
func (s *Server) handleTunnelCreate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelCreateRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, actorID, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if !protocol.CanCreateTunnel(actorRole) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeForbidden, "guests cannot create tunnels")
		return
	}
	if err := protocol.ValidateTunnelParams(req.ServiceID, req.Name, req.Protocol, req.LocalPort, req.ExternalPort); err != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeBadRequest, "invalid tunnel parameters")
		return
	}
	if _, exists := n.tunnels[req.ServiceID]; exists {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeTunnelExists, "tunnel already exists")
		return
	}
	if len(n.tunnels) >= s.limits.MaxTunnelsPerNetwork {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeTunnelLimit, "tunnel limit reached")
		return
	}
	if actorRole == protocol.RolePlayer {
		own := 0
		for _, t := range n.tunnels {
			if t.OwnerType == protocol.OwnerTypeMember && t.OwnerID == actorID {
				own++
			}
		}
		if own >= protocol.PlayerTunnelQuota {
			s.mu.Unlock()
			c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodeQuotaExceeded, "player tunnel quota exceeded")
			return
		}
	}
	if s.tunnelExternalPortConflictLocked(n, req.Protocol, req.ExternalPort, protocol.ServiceID{}) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelCreate, req.ID, protocol.CodePortConflict, "external port already in use")
		return
	}
	ownerType := protocol.OwnerTypeHost
	ownerID := protocol.MemberID{}
	if actorRole != protocol.RoleHost {
		ownerType = protocol.OwnerTypeMember
		ownerID = actorID
	}
	oldRev, oldUpd := n.revision, n.updatedAt
	tun := &protocol.Tunnel{
		ServiceID:    req.ServiceID,
		Name:         req.Name,
		Protocol:     req.Protocol,
		LocalPort:    req.LocalPort,
		ExternalPort: req.ExternalPort,
		OwnerType:    ownerType,
		OwnerID:      ownerID,
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	n.tunnels[tun.ServiceID] = tun
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		delete(n.tunnels, tun.ServiceID)
		n.revision, n.updatedAt = oldRev, oldUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelCreate, req.ID)
		return
	}
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := tun.ServiceID
	count := len(n.tunnels)
	s.mu.Unlock()
	s.logger.Info("tunnel created", "network", shortID(netID.String()), "service", shortID(serviceID.String()), "tunnels", count)
	c.sendOK(protocol.TypeTunnelCreate, req.ID, protocol.NetworkData{Network: snap})
}

// handleTunnelUpdate（0x10）所有者修改自有隧道参数（全量替换 name/protocol/local_port/external_port）。
func (s *Server) handleTunnelUpdate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelUpdateRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	tun := n.tunnels[req.ServiceID]
	if tun == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeTunnelNotFound, "tunnel not found")
		return
	}
	// 所有权：只有该隧道的所有者可修改参数（房主/管理员不能改他人隧道）。
	if !c.ownsTunnelLocked(n, tun) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeForbidden, "not the tunnel owner")
		return
	}
	// 访客保留隧道仅可删除：一律 TUNNEL_RETAINED。
	if !protocol.CanEditTunnel(actorRole, true) || tun.GuestRetained {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeTunnelRetained, "guest-retained tunnel can only be deleted")
		return
	}
	if err := protocol.ValidateTunnelParams(req.ServiceID, req.Name, req.Protocol, req.LocalPort, req.ExternalPort); err != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodeBadRequest, "invalid tunnel parameters")
		return
	}
	if s.tunnelExternalPortConflictLocked(n, req.Protocol, req.ExternalPort, req.ServiceID) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUpdate, req.ID, protocol.CodePortConflict, "external port already in use")
		return
	}
	if tun.Name == req.Name && tun.Protocol == req.Protocol && tun.LocalPort == req.LocalPort && tun.ExternalPort == req.ExternalPort {
		// 幂等 no-op：不递增 revision、不重置流。
		snap := s.networkStateLocked(n)
		s.mu.Unlock()
		c.sendOK(protocol.TypeTunnelUpdate, req.ID, protocol.NetworkData{Network: snap})
		return
	}
	old := *tun
	oldLock := tun.Lock
	oldRev, oldUpd := n.revision, n.updatedAt
	tun.Name, tun.Protocol, tun.LocalPort, tun.ExternalPort = req.Name, req.Protocol, req.LocalPort, req.ExternalPort
	tun.UpdatedAt = now
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		old.Lock = oldLock
		*tun = old
		n.revision, n.updatedAt = oldRev, oldUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelUpdate, req.ID)
		return
	}
	// 参数实际变化：旧映射下全部活动 TCP 流/UDP 路由以 RelayErrServiceNotFound 回收。
	s.dropServiceRelaysLocked(n, tun.ServiceID, relayTerm{requesterCode: protocol.RelayErrServiceNotFound, ownerCode: protocol.RelayErrServiceNotFound})
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := tun.ServiceID
	s.mu.Unlock()
	s.logger.Info("tunnel updated", "network", shortID(netID.String()), "service", shortID(serviceID.String()))
	c.sendOK(protocol.TypeTunnelUpdate, req.ID, protocol.NetworkData{Network: snap})
}

// handleTunnelSetEnabled（0x11）所有者启停自有隧道；启用受访客保留/锁定/配额限制，停用总是允许（非访客）。
func (s *Server) handleTunnelSetEnabled(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelSetEnabledRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	tun := n.tunnels[req.ServiceID]
	if tun == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeTunnelNotFound, "tunnel not found")
		return
	}
	if !c.ownsTunnelLocked(n, tun) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeForbidden, "not the tunnel owner")
		return
	}
	// 访客保留：无论请求 true/false 一律 TUNNEL_RETAINED（仅可删除）。
	if actorRole == protocol.RoleGuest || tun.GuestRetained {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeTunnelRetained, "guest-retained tunnel can only be deleted")
		return
	}
	if req.Enabled {
		// 启用优先级：TUNNEL_LOCKED > QUOTA_EXCEEDED；同值 no-op。
		if tun.Lock != nil {
			s.mu.Unlock()
			c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeTunnelLocked, "tunnel is locked")
			return
		}
		if tun.QuotaDisabled {
			s.mu.Unlock()
			c.sendFail(protocol.TypeTunnelSetEnabled, req.ID, protocol.CodeQuotaExceeded, "tunnel is quota-disabled")
			return
		}
		if tun.Enabled {
			snap := s.networkStateLocked(n)
			s.mu.Unlock()
			c.sendOK(protocol.TypeTunnelSetEnabled, req.ID, protocol.NetworkData{Network: snap})
			return
		}
	} else if !tun.Enabled {
		snap := s.networkStateLocked(n)
		s.mu.Unlock()
		c.sendOK(protocol.TypeTunnelSetEnabled, req.ID, protocol.NetworkData{Network: snap})
		return
	}
	oldRev, oldUpd := n.revision, n.updatedAt
	oldTunUpd := tun.UpdatedAt
	tun.Enabled = req.Enabled
	tun.UpdatedAt = now
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		tun.Enabled = !req.Enabled
		tun.UpdatedAt = oldTunUpd
		n.revision, n.updatedAt = oldRev, oldUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelSetEnabled, req.ID)
		return
	}
	if !req.Enabled {
		// 停用：既有请求者流以 RelayErrTunnelDisabled 重置，UDP 路由删除。
		s.dropServiceRelaysLocked(n, tun.ServiceID, relayTerm{requesterCode: protocol.RelayErrTunnelDisabled, ownerCode: protocol.RelayErrTunnelDisabled})
	}
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := tun.ServiceID
	enabled := tun.Enabled
	s.mu.Unlock()
	s.logger.Info("tunnel enabled changed", "network", shortID(netID.String()), "service", shortID(serviceID.String()), "enabled", enabled)
	c.sendOK(protocol.TypeTunnelSetEnabled, req.ID, protocol.NetworkData{Network: snap})
}

// handleTunnelDelete（0x12）所有者/房主/管理员按权限删除隧道。
func (s *Server) handleTunnelDelete(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelDeleteRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelDelete, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelDelete, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelDelete, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	tun := n.tunnels[req.ServiceID]
	if tun == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelDelete, req.ID, protocol.CodeTunnelNotFound, "tunnel not found")
		return
	}
	isOwner := c.ownsTunnelLocked(n, tun)
	targetRole := s.tunnelOwnerRoleLocked(n, tun)
	if !protocol.CanDeleteTunnel(actorRole, isOwner, targetRole) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelDelete, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	old := *tun
	oldLock := tun.Lock
	oldRev, oldUpd := n.revision, n.updatedAt
	delete(n.tunnels, tun.ServiceID)
	s.dropServiceRelaysLocked(n, tun.ServiceID, relayTerm{requesterCode: protocol.RelayErrServiceNotFound, ownerCode: protocol.RelayErrServiceNotFound})
	// 若所有者成员当前为玩家：删除后按规则重算剩余自有隧道配额（总数 ≤2 时全部恢复免配额）。
	if tun.OwnerType == protocol.OwnerTypeMember && targetRole == protocol.RolePlayer {
		if rec := n.members[tun.OwnerID]; rec != nil {
			s.recomputeMemberTunnelFlagsLocked(n, rec, now)
		}
	}
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		old.Lock = oldLock
		n.tunnels[old.ServiceID] = &old
		n.revision, n.updatedAt = oldRev, oldUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelDelete, req.ID)
		return
	}
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := req.ServiceID
	s.mu.Unlock()
	s.logger.Info("tunnel deleted", "network", shortID(netID.String()), "service", shortID(serviceID.String()))
	c.sendOK(protocol.TypeTunnelDelete, req.ID, protocol.NetworkData{Network: snap})
}

// handleTunnelLock（0x13）管理员/房主禁用他人隧道（admin/host 级锁；不可锁定自己/房主/访客保留的隧道）。
func (s *Server) handleTunnelLock(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelLockRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, actorID, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	tun := n.tunnels[req.ServiceID]
	if tun == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeTunnelNotFound, "tunnel not found")
		return
	}
	// 操作者须为房主或管理员。
	if actorRole != protocol.RoleHost && actorRole != protocol.RoleAdmin {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	targetRole := s.tunnelOwnerRoleLocked(n, tun)
	if !protocol.CanLockTunnel(actorRole, targetRole) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeForbidden, "cannot lock this tunnel")
		return
	}
	var newLock *protocol.TunnelLock
	if tun.Lock != nil {
		switch tun.Lock.Level {
		case protocol.LockLevelHost:
			if actorRole == protocol.RoleAdmin {
				s.mu.Unlock()
				c.sendFail(protocol.TypeTunnelLock, req.ID, protocol.CodeForbidden, "host-level lock cannot be overridden")
				return
			}
			// 房主再次锁定：幂等 no-op。
			snap := s.networkStateLocked(n)
			s.mu.Unlock()
			c.sendOK(protocol.TypeTunnelLock, req.ID, protocol.NetworkData{Network: snap})
			return
		case protocol.LockLevelAdmin:
			if actorRole == protocol.RoleAdmin {
				// 管理员再次锁定：幂等 no-op（保留原 actor/locked_at）。
				snap := s.networkStateLocked(n)
				s.mu.Unlock()
				c.sendOK(protocol.TypeTunnelLock, req.ID, protocol.NetworkData{Network: snap})
				return
			}
			// 房主锁定已有 admin 锁：升级为 host 级锁。
			newLock = &protocol.TunnelLock{Level: protocol.LockLevelHost, ActorID: protocol.MemberID{}, ActorRole: protocol.RoleHost, LockedAt: now}
		default:
			s.mu.Unlock()
			c.sendFailInternal(protocol.TypeTunnelLock, req.ID)
			return
		}
	} else {
		if actorRole == protocol.RoleAdmin {
			newLock = &protocol.TunnelLock{Level: protocol.LockLevelAdmin, ActorID: actorID, ActorRole: protocol.RoleAdmin, LockedAt: now}
		} else {
			newLock = &protocol.TunnelLock{Level: protocol.LockLevelHost, ActorID: protocol.MemberID{}, ActorRole: protocol.RoleHost, LockedAt: now}
		}
	}
	oldLock := tun.Lock
	oldUpd := tun.UpdatedAt
	oldRev, oldNetUpd := n.revision, n.updatedAt
	tun.Lock = newLock
	tun.UpdatedAt = now // enabled 不变
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		tun.Lock = oldLock
		tun.UpdatedAt = oldUpd
		n.revision, n.updatedAt = oldRev, oldNetUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelLock, req.ID)
		return
	}
	// 新锁或升级：既有请求者流以 RelayErrTunnelLocked 重置，UDP 路由删除。
	s.dropServiceRelaysLocked(n, tun.ServiceID, relayTerm{requesterCode: protocol.RelayErrTunnelLocked, ownerCode: protocol.RelayErrTunnelLocked})
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := tun.ServiceID
	level := newLock.Level
	s.mu.Unlock()
	s.logger.Info("tunnel locked", "network", shortID(netID.String()), "service", shortID(serviceID.String()), "level", level)
	c.sendOK(protocol.TypeTunnelLock, req.ID, protocol.NetworkData{Network: snap})
}

// handleTunnelUnlock（0x14）按锁级别解锁：房主可解 admin/host 级；管理员仅可解 admin 级。
func (s *Server) handleTunnelUnlock(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.TunnelUnlockRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, code, networkErrorText(code))
		return
	}
	actorRole, _, okActor := s.sessionActorLocked(c, n)
	if !okActor {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	tun := n.tunnels[req.ServiceID]
	if tun == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeTunnelNotFound, "tunnel not found")
		return
	}
	if actorRole != protocol.RoleHost && actorRole != protocol.RoleAdmin {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeForbidden, "forbidden")
		return
	}
	if tun.Lock == nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeTunnelNotLocked, "tunnel is not locked")
		return
	}
	if !protocol.CanUnlockLevel(actorRole, tun.Lock.Level) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeTunnelUnlock, req.ID, protocol.CodeForbidden, "cannot unlock this lock level")
		return
	}
	oldLock := tun.Lock
	oldUpd := tun.UpdatedAt
	oldRev, oldNetUpd := n.revision, n.updatedAt
	tun.Lock = nil
	tun.UpdatedAt = now // enabled 不变；online 按公式重算（不恢复旧流）
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		tun.Lock = oldLock
		tun.UpdatedAt = oldUpd
		n.revision, n.updatedAt = oldRev, oldNetUpd
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeTunnelUnlock, req.ID)
		return
	}
	s.broadcastNetworkStateLocked(n)
	netID := n.id
	serviceID := tun.ServiceID
	s.mu.Unlock()
	s.logger.Info("tunnel unlocked", "network", shortID(netID.String()), "service", shortID(serviceID.String()))
	c.sendOK(protocol.TypeTunnelUnlock, req.ID, protocol.NetworkData{Network: snap})
}
