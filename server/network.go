package server

import (
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// handleNetworkCreate（0x05，房主）创建持久化网络并绑定当前房主会话。
// 网络创建后归房主所有；房主断线不删除；仅显式 NETWORK_DELETE 才删除。
func (s *Server) handleNetworkCreate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.NetworkCreateRequest](c, f)
	if !ok {
		return
	}
	nickname := protocol.NormalizeNickname(req.Nickname)
	now := s.now().Unix()
	s.mu.Lock()
	if !c.authenticated || c.kind == sessNone {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkCreate, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	if c.kind != sessHost {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkCreate, req.ID, protocol.CodeForbidden, "host session required")
		return
	}
	// 字段：network_id 非零、name/device_name 合法、nickname 规范化后合法 → 否则 BAD_REQUEST。
	if req.NetworkID.IsZero() || !protocol.ValidName(req.Name) || !protocol.ValidName(req.DeviceName) || protocol.ValidateNickname(nickname) != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkCreate, req.ID, protocol.CodeBadRequest, "invalid network create request")
		return
	}
	if _, exists := s.networks[req.NetworkID]; exists {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkCreate, req.ID, protocol.CodeNetworkExists, "network already exists")
		return
	}
	if len(s.networks) >= s.limits.MaxNetworks {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkCreate, req.ID, protocol.CodeNetworkLimit, "network limit reached")
		return
	}
	n := &network{
		id:        req.NetworkID,
		name:      req.Name,
		revision:  1,
		createdAt: now,
		updatedAt: now,
		hostProfile: hostProfile{
			deviceName: req.DeviceName,
			nickname:   nickname,
			lastSeenAt: now,
		},
		host:      c,
		members:   make(map[protocol.MemberID]*memberRec),
		tunnels:   make(map[protocol.ServiceID]*protocol.Tunnel),
		invites:   make([]config.PersistedInviteRecord, 0),
		banned:    make(map[protocol.DeviceFingerprintHash]config.PersistedBannedFingerprint),
		streams:   make(map[*relayStream]struct{}),
		routes:    make(map[*route]struct{}),
		vlanRooms: make(map[protocol.VLANRoomID]*vlanRoomState),
	}
	s.initNetworkBucketsLocked(n)
	s.networks[n.id] = n
	if c.hostNets == nil {
		c.hostNets = make(map[protocol.NetworkID]*network)
	}
	c.hostNets[n.id] = n
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		delete(s.networks, n.id)
		delete(c.hostNets, n.id)
		n.deleted = true
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeNetworkCreate, req.ID)
		return
	}
	netID := n.id
	s.mu.Unlock()
	s.logger.Info("network created", "network", shortID(netID.String()), "revision", snap.Revision)
	c.sendOK(protocol.TypeNetworkCreate, req.ID, protocol.NetworkData{Network: snap})
}

// handleNetworkOpen（0x06，房主）打开/恢复/接管已有持久化网络并同步宿主资料。
func (s *Server) handleNetworkOpen(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.NetworkOpenRequest](c, f)
	if !ok {
		return
	}
	nickname := protocol.NormalizeNickname(req.Nickname)
	now := s.now().Unix()
	s.mu.Lock()
	if !c.authenticated || c.kind == sessNone {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkOpen, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	if c.kind != sessHost {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkOpen, req.ID, protocol.CodeForbidden, "host session required")
		return
	}
	// 字段：network_id 非零、device_name 必填合法、nickname 规范化后合法、name 非空时必须合法。
	if req.NetworkID.IsZero() || !protocol.ValidName(req.DeviceName) || protocol.ValidateNickname(nickname) != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkOpen, req.ID, protocol.CodeBadRequest, "invalid network open request")
		return
	}
	if req.Name != "" && !protocol.ValidName(req.Name) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkOpen, req.ID, protocol.CodeBadRequest, "invalid network name")
		return
	}
	n := s.networks[req.NetworkID]
	if n == nil || n.deleted {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkOpen, req.ID, protocol.CodeNetworkNotFound, "network not found")
		return
	}
	oldHost := n.host
	oldName, oldDev, oldNick, oldLastSeen := n.name, n.hostProfile.deviceName, n.hostProfile.nickname, n.hostProfile.lastSeenAt
	oldRev, oldUpd := n.revision, n.updatedAt
	wasOnline := oldHost != nil
	takeover := oldHost != nil && oldHost != c

	if req.Name != "" {
		n.name = req.Name
	}
	// 总是用请求中的 device_name 与规范化昵称覆盖宿主资料，并把 host.last_seen_at 置为 now。
	n.hostProfile.deviceName = req.DeviceName
	n.hostProfile.nickname = nickname
	n.hostProfile.lastSeenAt = now
	if takeover {
		// 接管：新会话成为唯一房主绑定；旧会话失去该网络绑定；该网络活动流/路由立即回收。
		delete(oldHost.hostNets, n.id)
		s.dropNetworkRelaysLocked(n, relayTerm{requesterCode: protocol.RelayErrOwnerOffline, ownerCode: protocol.RelayErrOwnerOffline})
	}
	n.host = c
	if c.hostNets == nil {
		c.hostNets = make(map[protocol.NetworkID]*network)
	}
	c.hostNets[n.id] = n

	// 可见字段实际变化：网络名、宿主资料（device_name/nickname/last_seen_at）、host.online。
	changed := !wasOnline || n.name != oldName || n.hostProfile.deviceName != oldDev || n.hostProfile.nickname != oldNick || now != oldLastSeen
	if changed {
		touchNetworkLocked(n, now)
	}
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		// 回滚绑定与资料（已回收的中继流不恢复，客户端重试/重连即可）。
		if changed {
			n.revision, n.updatedAt = oldRev, oldUpd
		}
		n.name, n.hostProfile.deviceName, n.hostProfile.nickname, n.hostProfile.lastSeenAt = oldName, oldDev, oldNick, oldLastSeen
		delete(c.hostNets, n.id)
		n.host = oldHost
		if takeover {
			oldHost.hostNets[n.id] = n
		}
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeNetworkOpen, req.ID)
		return
	}
	// 旧房主会话若不再绑定任何网络 → EVENT_GOING_AWAY{replaced} 后以 ConnErrGoingAway 关闭；否则继续管理其余网络。
	if takeover && len(oldHost.hostNets) == 0 {
		if ev, err := encodeEvent(protocol.TypeEventGoingAway, protocol.GoingAwayEvent{Reason: "replaced"}); err == nil {
			oldHost.enqueueClose(&ev, protocol.ConnErrGoingAway, "replaced")
		} else {
			oldHost.closeImmediate(protocol.ConnErrGoingAway, "replaced")
		}
	}
	if changed {
		s.broadcastNetworkStateLocked(n)
		if !wasOnline {
			// 房主在线状态实际翻转 false→true：附带广播 EVENT_HOST_PRESENCE。
			s.broadcastHostPresenceLocked(n, true)
		}
	}
	netID := n.id
	rev := n.revision
	s.mu.Unlock()
	s.logger.Info("network opened", "network", shortID(netID.String()), "revision", rev, "takeover", takeover, "recovered", !wasOnline)
	c.sendOK(protocol.TypeNetworkOpen, req.ID, protocol.NetworkData{Network: snap})
}

// handleNetworkDelete（0x07，房主）显式永久删除网络及其全部成员、邀请记录（含 key_hash）、隧道与封禁指纹。
func (s *Server) handleNetworkDelete(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.NetworkDeleteRequest](c, f)
	if !ok {
		return
	}
	s.mu.Lock()
	if !c.authenticated || c.kind == sessNone {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkDelete, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	if c.kind != sessHost {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkDelete, req.ID, protocol.CodeForbidden, "host session required")
		return
	}
	if req.NetworkID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkDelete, req.ID, protocol.CodeBadRequest, "invalid network_id")
		return
	}
	n := c.hostNets[req.NetworkID]
	if n == nil || n.deleted || n.host != c {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkDelete, req.ID, protocol.CodeNetworkNotFound, "network not found or not opened on this connection")
		return
	}
	// 原子清除：从全局/绑定移除，回收该网络全部活动 TCP 中继流（RelayErrNetworkDeleted）与 UDP 路由；
	// VLAN（v0.2.5）：一并清除该网络的全部房间/租约（后续持久化不再含 vlan），不广播网络已删除的 VLAN 事件。
	oldVLANRooms := n.vlanRooms
	n.vlanRooms = make(map[protocol.VLANRoomID]*vlanRoomState)
	n.deleted = true
	delete(c.hostNets, n.id)
	delete(s.networks, n.id)
	n.host = nil
	s.dropNetworkRelaysLocked(n, relayTerm{requesterCode: protocol.RelayErrNetworkDeleted, ownerCode: protocol.RelayErrNetworkDeleted})
	if err := s.persistLocked(); err != nil {
		// 落盘失败：恢复内存中的网络、VLAN 房间与房主绑定（已回收的中继流不恢复），返回 INTERNAL。
		n.vlanRooms = oldVLANRooms
		n.deleted = false
		n.host = c
		s.networks[n.id] = n
		c.hostNets[n.id] = n
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeNetworkDelete, req.ID)
		return
	}
	// 丢弃仍在线的房主/成员连接的未完成 VLAN 重组条目（旧网络分片不得再被使用）。
	resetConnVLANReassemblyLocked(c)
	for _, m := range n.members {
		if m.conn != nil {
			resetConnVLANReassemblyLocked(m.conn)
		}
	}
	// 对每个当前在线成员会话发送 EVENT_NETWORK_DELETED 后以 ConnErrNetworkDeleted 关闭；离线成员直接丢弃。
	var ev protocol.Frame
	evOK := false
	if frame, err := encodeEvent(protocol.TypeEventNetworkDeleted, protocol.NetworkDeletedEvent{NetworkID: n.id, Reason: "network deleted"}); err == nil {
		ev, evOK = frame, true
	}
	memberConns := make([]*conn, 0, len(n.members))
	for _, m := range n.members {
		if m.conn == nil {
			continue
		}
		mc := m.conn
		m.conn = nil
		mc.kind = sessNone
		mc.memberNet = nil
		mc.memberID = protocol.MemberID{}
		memberConns = append(memberConns, mc)
	}
	// 丢弃全部持久数据（成员/邀请/隧道/封禁/宿主资料）；房主连接本身保持，可继续管理其它网络。
	n.members = make(map[protocol.MemberID]*memberRec)
	n.tunnels = make(map[protocol.ServiceID]*protocol.Tunnel)
	n.invites = make([]config.PersistedInviteRecord, 0)
	n.banned = make(map[protocol.DeviceFingerprintHash]config.PersistedBannedFingerprint)
	n.hostProfile = hostProfile{}
	for _, mc := range memberConns {
		if evOK {
			frame := ev
			mc.enqueueClose(&frame, protocol.ConnErrNetworkDeleted, "network deleted")
		} else {
			mc.closeImmediate(protocol.ConnErrNetworkDeleted, "network deleted")
		}
	}
	netID := n.id
	s.mu.Unlock()
	s.logger.Info("network deleted", "network", shortID(netID.String()))
	c.sendOK(protocol.TypeNetworkDelete, req.ID, protocol.NetworkDeleteData{NetworkID: netID})
}

// handleNetworkGet（0x08，房主/成员）返回当前网络共享快照。
func (s *Server) handleNetworkGet(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.NetworkGetRequest](c, f)
	if !ok {
		return
	}
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeNetworkGet, req.ID, code, networkErrorText(code))
		return
	}
	snap := s.networkStateLocked(n)
	s.mu.Unlock()
	c.sendOK(protocol.TypeNetworkGet, req.ID, protocol.NetworkData{Network: snap})
}

// handleProfileUpdate（0x09，房主/成员）更新宿主资料或自己的成员资料（昵称/只读设备名）。
func (s *Server) handleProfileUpdate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.ProfileUpdateRequest](c, f)
	if !ok {
		return
	}
	nickname := protocol.NormalizeNickname(req.Nickname)
	now := s.now().Unix()
	s.mu.Lock()
	n, code := s.resolveNetworkLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeProfileUpdate, req.ID, code, networkErrorText(code))
		return
	}
	if protocol.ValidateNickname(nickname) != nil || (req.DeviceName != "" && !protocol.ValidName(req.DeviceName)) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeProfileUpdate, req.ID, protocol.CodeBadRequest, "invalid profile fields")
		return
	}
	changed := false
	switch c.kind {
	case sessHost:
		if n.hostProfile.nickname != nickname {
			n.hostProfile.nickname = nickname
			changed = true
		}
		if req.DeviceName != "" && n.hostProfile.deviceName != req.DeviceName {
			n.hostProfile.deviceName = req.DeviceName
			changed = true
		}
	case sessMember:
		rec := n.members[c.memberID]
		if rec == nil || rec.conn != c {
			s.mu.Unlock()
			c.sendFail(protocol.TypeProfileUpdate, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
			return
		}
		if rec.nickname != nickname {
			rec.nickname = nickname
			changed = true
		}
		if req.DeviceName != "" && rec.deviceName != req.DeviceName {
			rec.deviceName = req.DeviceName
			changed = true
		}
	default:
		s.mu.Unlock()
		c.sendFail(protocol.TypeProfileUpdate, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	if !changed {
		// 无变化：幂等返回当前快照，不递增 revision。
		snap := s.networkStateLocked(n)
		s.mu.Unlock()
		c.sendOK(protocol.TypeProfileUpdate, req.ID, protocol.NetworkData{Network: snap})
		return
	}
	touchNetworkLocked(n, now)
	snap := s.networkStateLocked(n)
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		c.sendFailInternal(protocol.TypeProfileUpdate, req.ID)
		return
	}
	s.broadcastNetworkStateLocked(n)
	s.mu.Unlock()
	c.sendOK(protocol.TypeProfileUpdate, req.ID, protocol.NetworkData{Network: snap})
}
