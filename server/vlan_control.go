package server

import (
	"net/netip"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件实现 gamelink/2 v0.2.5 可选 VLAN 能力的控制面：
//   - CAPABILITY_QUERY（0x20）：任意已认证会话查询能力与限额；
//   - VLAN_ROOM_LIST / CREATE / UPDATE / DELETE（0x21..0x24）：查看（任意已绑定角色）/管理（房主、管理员）；
//   - VLAN_JOIN（0x25）、VLAN_LEAVE（0x26）、VLAN_LEASE_REQUEST（0x27）：自动/静态 IPv4 租约生命周期。
//
// 所有带 network_id 的请求先沿用 resolveNetworkLocked 的绑定检查；所有变更在 Server.mu 内串行执行，
// 先原子落盘（persistLocked）再在控制流上入队 EVENT_VLAN_STATE 与成功响应（失败回滚并返回 INTERNAL）。
// 响应/事件入队均在本锁内完成，保证同一网络的状态变更顺序与每个会话收到的快照顺序一致。

// vlanRequestContext 是已通过绑定检查的 VLAN 请求调用者上下文。
type vlanRequestContext struct {
	net       *network
	role      protocol.Role
	ownerType string
	ownerID   protocol.MemberID
	ownerKey  string
}

// capabilityData 返回本服务端通告的扩展能力（HELLO 与 CAPABILITY_QUERY 共用同一来源）。
func (s *Server) capabilityData() protocol.CapabilityData {
	vc := s.vlan
	return protocol.CapabilityData{
		Capabilities: append([]string{}, protocol.DefaultCapabilities()...),
		VLAN:         &vc,
	}
}

// resolveVLANRequestLocked 执行 VLAN 请求的会话绑定检查并返回调用者身份（房主 → host/零成员 ID，
// 成员 → member/成员 ID；角色实时取自服务端当前记录）。
func (s *Server) resolveVLANRequestLocked(c *conn, networkID protocol.NetworkID) (vlanRequestContext, string) {
	n, code := s.resolveNetworkLocked(c, networkID)
	if code != "" {
		return vlanRequestContext{}, code
	}
	role, memberID, ok := s.sessionActorLocked(c, n)
	if !ok {
		return vlanRequestContext{}, protocol.CodeForbidden
	}
	ctx := vlanRequestContext{net: n, role: role, ownerType: protocol.OwnerTypeHost}
	if c.kind == sessMember {
		ctx.ownerType = protocol.OwnerTypeMember
		ctx.ownerID = memberID
	}
	ctx.ownerKey = vlanOwnerKey(ctx.ownerType, ctx.ownerID)
	return ctx, ""
}

// failLocked 在持有 Server.mu 时入队一个失败响应。
func (s *Server) vlanFailLocked(c *conn, reqType protocol.MessageType, id uint64, code string) {
	c.sendFail(reqType, id, code, vlanErrorText(code))
}

// vlanReplyStateLocked 入队 EVENT_VLAN_STATE（broadcast=true 且网络仍在时，先于响应）与成功响应；
// 调用方必须已在本锁内完成落盘与内存提交。
func (s *Server) vlanReplyStateLocked(c *conn, reqType protocol.MessageType, id uint64, n *network, state protocol.VLANState, broadcast bool) {
	if broadcast {
		s.broadcastVLANStateLocked(n, state)
	}
	c.sendOK(reqType, id, state)
}

// handleCapabilityQuery 处理 CAPABILITY_QUERY（0x20）：已认证会话（不要求已绑定网络）查询能力；
// 未认证返回 NOT_AUTHENTICATED（不关闭连接）。
func (s *Server) handleCapabilityQuery(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.CapabilityQueryRequest](c, f)
	if !ok {
		return
	}
	s.mu.Lock()
	authed := !c.detached && c.authenticated && c.kind != sessNone
	s.mu.Unlock()
	if !authed {
		c.sendFail(protocol.TypeCapabilityQuery, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	c.sendOK(protocol.TypeCapabilityQuery, req.ID, s.capabilityData())
}

// handleVLANRoomList 处理 VLAN_ROOM_LIST（0x21）：任意已绑定角色（含访客只读）返回当前 VLANState。
func (s *Server) handleVLANRoomList(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANRoomListRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANRoomList
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	c.sendOK(typ, req.ID, s.vlanStateLocked(ctx.net))
}

// handleVLANRoomCreate 处理 VLAN_ROOM_CREATE（0x22）：房主/管理员创建房间；room_id 随机生成。
func (s *Server) handleVLANRoomCreate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANRoomCreateRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANRoomCreate
	now := s.now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	if !protocol.CanManageVLANRooms(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	plan, err := protocol.ParseVLANRoomPlan(req.Config())
	if err != nil {
		s.vlanFailLocked(c, typ, req.ID, vlanRoomConfigErrorCode(err))
		return
	}
	n := ctx.net
	if s.vlanRoomNameTakenLocked(n, req.Name, protocol.VLANRoomID{}) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomNameConflict)
		return
	}
	if s.vlanRoomSubnetOverlapsLocked(n, plan, protocol.VLANRoomID{}) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANSubnetConflict)
		return
	}
	if len(n.vlanRooms) >= s.vlan.MaxRoomsPerNetwork {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomLimit)
		return
	}
	roomID, err := s.newUniqueVLANRoomIDLocked(n)
	if err != nil {
		c.sendFailInternal(typ, req.ID)
		return
	}
	room := protocol.VLANRoom{
		RoomID:      roomID,
		NetworkID:   n.id,
		Name:        req.Name,
		Subnet:      req.Subnet,
		PoolStart:   req.PoolStart,
		PoolEnd:     req.PoolEnd,
		StaticStart: req.StaticStart,
		StaticEnd:   req.StaticEnd,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	rs := s.newVLANRoomStateLocked(room, plan)
	n.vlanRooms[roomID] = rs
	if err := s.persistLocked(); err != nil {
		delete(n.vlanRooms, roomID)
		c.sendFailInternal(typ, req.ID)
		return
	}
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}

// handleVLANRoomUpdate 处理 VLAN_ROOM_UPDATE（0x23）：房主/管理员全量替换可编辑字段，
// 并按新规划校正既有租约（不再合法者移除；合法者原样保留 IP/模式/时间戳）。
func (s *Server) handleVLANRoomUpdate(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANRoomUpdateRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANRoomUpdate
	now := s.now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	if !protocol.CanManageVLANRooms(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	n := ctx.net
	rs := n.vlanRooms[req.RoomID]
	if rs == nil {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomNotFound)
		return
	}
	plan, err := protocol.ParseVLANRoomPlan(req.Config())
	if err != nil {
		s.vlanFailLocked(c, typ, req.ID, vlanRoomConfigErrorCode(err))
		return
	}
	if s.vlanRoomNameTakenLocked(n, req.Name, req.RoomID) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomNameConflict)
		return
	}
	if s.vlanRoomSubnetOverlapsLocked(n, plan, req.RoomID) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANSubnetConflict)
		return
	}
	newRoom := rs.room
	newRoom.Name = req.Name
	newRoom.Subnet = req.Subnet
	newRoom.PoolStart = req.PoolStart
	newRoom.PoolEnd = req.PoolEnd
	newRoom.StaticStart = req.StaticStart
	newRoom.StaticEnd = req.StaticEnd
	if now < newRoom.CreatedAt {
		now = newRoom.CreatedAt // 保证 updated_at >= created_at（时钟回拨防御）
	}
	newRoom.UpdatedAt = now
	// 在副本上应用新规划并筛选租约；成功落盘后才替换原状态，失败可完整回滚。
	candidate := &vlanRoomState{
		room:       newRoom,
		plan:       plan,
		leases:     make(map[string]*protocol.VLANLease, len(rs.leases)),
		owners:     make(map[string]*protocol.VLANLease, len(rs.owners)),
		pktBucket:  rs.pktBucket,
		byteBucket: rs.byteBucket,
	}
	var removed []vlanLeaseRemoval
	for _, l := range rs.leases {
		ip, ok := protocol.ParseVLANIPv4(l.IP)
		if ok && plan.LeaseIPAllowed(l.Mode, ip) {
			cp := *l
			candidate.leases[cp.IP] = &cp
			candidate.owners[vlanLeaseOwnerKey(&cp)] = &cp
		} else {
			removed = append(removed, vlanLeaseRemoval{rs: rs, lease: l})
		}
	}
	oldState := *rs
	*rs = *candidate
	if err := s.persistLocked(); err != nil {
		*rs = oldState
		c.sendFailInternal(typ, req.ID)
		return
	}
	for _, r := range removed {
		s.resetVLANReassemblyForOwnerLocked(n, r.lease.OwnerType, r.lease.OwnerID)
	}
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}

// handleVLANRoomDelete 处理 VLAN_ROOM_DELETE（0x24）：删除房间及其中全部租约。
func (s *Server) handleVLANRoomDelete(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANRoomDeleteRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANRoomDelete
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	if !protocol.CanManageVLANRooms(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	n := ctx.net
	rs := n.vlanRooms[req.RoomID]
	if rs == nil {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomNotFound)
		return
	}
	var removed []vlanLeaseRemoval
	for _, l := range rs.leases {
		removed = append(removed, vlanLeaseRemoval{rs: rs, lease: l})
	}
	delete(n.vlanRooms, req.RoomID)
	if err := s.persistLocked(); err != nil {
		n.vlanRooms[req.RoomID] = rs
		c.sendFailInternal(typ, req.ID)
		return
	}
	for _, r := range removed {
		s.resetVLANReassemblyForOwnerLocked(n, r.lease.OwnerType, r.lease.OwnerID)
	}
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}

// parseVLANLeaseFields 校验租约类请求的 mode/requested_ip 组合（字段/格式错误统一 BAD_REQUEST）：
//   - mode 必须为 auto/static；
//   - auto 时 requested_ip 必须为空；
//   - static 时 requested_ip 必须为规范点分十进制 IPv4（返回解析结果）。
func parseVLANLeaseFields(mode, requestedIP string) (netip.Addr, bool) {
	if !protocol.ValidVLANMode(mode) {
		return netip.Addr{}, false
	}
	if mode == protocol.VLANModeAuto {
		return netip.Addr{}, requestedIP == ""
	}
	ip, ok := protocol.ParseVLANIPv4(requestedIP)
	if !ok {
		return netip.Addr{}, false
	}
	return ip, true
}

// handleVLANJoin 处理 VLAN_JOIN（0x25）：按契约 §5.3 顺序判定：
// 字段/格式 → 角色（访客 FORBIDDEN）→ 房间存在 → 全局单房间/幂等 → 容量 → 分配（auto 最低空闲；static 范围/占用）。
func (s *Server) handleVLANJoin(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANJoinRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANJoin
	now := s.now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	// 1. 字段/格式校验（含 ID 非零）。
	requested, fieldsOK := parseVLANLeaseFields(req.Mode, req.RequestedIP)
	if req.RoomID.IsZero() || !fieldsOK {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeBadRequest)
		return
	}
	// 2. 角色权限（访客拒绝）。
	if !protocol.CanJoinVLAN(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	// 3. 房间必须存在。
	n := ctx.net
	rs := n.vlanRooms[req.RoomID]
	if rs == nil {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANRoomNotFound)
		return
	}
	// 4. 全局单房间：调用者是否已在某处持有租约。
	if ownerNet, ownerRoom, cur := s.findVLANLeaseByOwnerLocked(ctx.ownerType, ctx.ownerID); cur != nil {
		if ownerNet == n && ownerRoom == rs {
			// 本房间：auto+auto 或 static+相同 IP → 幂等成功（不重新分配、不改时间戳、不广播）。
			if cur.Mode == protocol.VLANModeAuto && req.Mode == protocol.VLANModeAuto {
				c.sendOK(typ, req.ID, s.vlanStateLocked(n))
				return
			}
			if cur.Mode == protocol.VLANModeStatic && req.Mode == protocol.VLANModeStatic && cur.IP == req.RequestedIP {
				c.sendOK(typ, req.ID, s.vlanStateLocked(n))
				return
			}
		}
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANAlreadyJoined)
		return
	}
	// 5. 新租约。
	if len(rs.leases) >= s.vlan.MaxLeasesPerRoom {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANLeaseLimit)
		return
	}
	var ipStr string
	if req.Mode == protocol.VLANModeAuto {
		ip, ok := rs.lowestFreeAutoIPLocked(nil)
		if !ok {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANPoolExhausted)
			return
		}
		ipStr = ip.String()
	} else {
		if !rs.plan.StaticAllowed(requested) {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANIPNotAllowed)
			return
		}
		ipStr = requested.String()
		if _, used := rs.leases[ipStr]; used {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANIPConflict)
			return
		}
	}
	if now < 1 {
		now = 1
	}
	lease := &protocol.VLANLease{
		NetworkID:  n.id,
		RoomID:     rs.room.RoomID,
		OwnerType:  ctx.ownerType,
		OwnerID:    ctx.ownerID,
		IP:         ipStr,
		Mode:       req.Mode,
		AssignedAt: now,
		UpdatedAt:  now,
	}
	rs.insertLeaseLocked(lease)
	if err := s.persistLocked(); err != nil {
		rs.removeLeaseLocked(lease)
		c.sendFailInternal(typ, req.ID)
		return
	}
	resetConnVLANReassemblyLocked(c)
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}

// handleVLANLeave 处理 VLAN_LEAVE（0x26）：任意已绑定角色（含访客）幂等释放自己在指定房间的租约；
// 无租约/房间不存在/room_id 为零均为成功 no-op（不落盘、不广播）。
func (s *Server) handleVLANLeave(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANLeaveRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANLeave
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	if !protocol.CanLeaveVLAN(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	n := ctx.net
	rs := n.vlanRooms[req.RoomID]
	var cur *protocol.VLANLease
	if rs != nil {
		cur = rs.owners[ctx.ownerKey]
	}
	if cur == nil {
		c.sendOK(typ, req.ID, s.vlanStateLocked(n))
		return
	}
	rs.removeLeaseLocked(cur)
	if err := s.persistLocked(); err != nil {
		rs.insertLeaseLocked(cur)
		c.sendFailInternal(typ, req.ID)
		return
	}
	resetConnVLANReassemblyLocked(c)
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}

// handleVLANLeaseRequest 处理 VLAN_LEASE_REQUEST（0x27）：仅当前在该房间持有租约的非访客可调用；
// 在同房间内切换 auto/static 或更换静态 IP；assigned_at 保持不变，updated_at 刷新为变更时间。
func (s *Server) handleVLANLeaseRequest(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.VLANLeaseRequest](c, f)
	if !ok {
		return
	}
	const typ = protocol.TypeVLANLeaseRequest
	now := s.now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, code := s.resolveVLANRequestLocked(c, req.NetworkID)
	if code != "" {
		s.vlanFailLocked(c, typ, req.ID, code)
		return
	}
	requested, fieldsOK := parseVLANLeaseFields(req.Mode, req.RequestedIP)
	if !fieldsOK {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeBadRequest)
		return
	}
	if !protocol.CanJoinVLAN(ctx.role) {
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeForbidden)
		return
	}
	n := ctx.net
	rs := n.vlanRooms[req.RoomID]
	var cur *protocol.VLANLease
	if rs != nil {
		cur = rs.owners[ctx.ownerKey]
	}
	if cur == nil {
		// 房间不存在/已删除/未加入/租约已被清理：统一 VLAN_NOT_JOINED。
		s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANNotJoined)
		return
	}
	// 幂等：目标 auto 且当前 auto；或目标 static 且当前为相同 IP 的 static。
	if req.Mode == protocol.VLANModeAuto && cur.Mode == protocol.VLANModeAuto {
		c.sendOK(typ, req.ID, s.vlanStateLocked(n))
		return
	}
	if req.Mode == protocol.VLANModeStatic && cur.Mode == protocol.VLANModeStatic && cur.IP == req.RequestedIP {
		c.sendOK(typ, req.ID, s.vlanStateLocked(n))
		return
	}
	var newIP string
	if req.Mode == protocol.VLANModeAuto {
		ip, ok := rs.lowestFreeAutoIPLocked(cur)
		if !ok {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANPoolExhausted)
			return
		}
		newIP = ip.String()
	} else {
		if !rs.plan.StaticAllowed(requested) {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANIPNotAllowed)
			return
		}
		newIP = requested.String()
		if other := rs.leases[newIP]; other != nil && other != cur {
			s.vlanFailLocked(c, typ, req.ID, protocol.CodeVLANIPConflict)
			return
		}
	}
	if now < cur.AssignedAt {
		now = cur.AssignedAt // 保证 updated_at >= assigned_at（时钟回拨防御）
	}
	// 原地更新，保留失败回滚副本。
	oldLease := *cur
	oldIP := cur.IP
	delete(rs.leases, oldIP)
	cur.Mode = req.Mode
	cur.IP = newIP
	cur.UpdatedAt = now
	rs.leases[cur.IP] = cur
	rs.owners[ctx.ownerKey] = cur
	if err := s.persistLocked(); err != nil {
		delete(rs.leases, newIP)
		*cur = oldLease
		rs.leases[oldIP] = cur
		rs.owners[ctx.ownerKey] = cur
		c.sendFailInternal(typ, req.ID)
		return
	}
	resetConnVLANReassemblyLocked(c)
	s.vlanReplyStateLocked(c, typ, req.ID, n, s.vlanStateLocked(n), true)
}
