package server

import (
	"bytes"
	"sort"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// memberRec 是房间内的成员记录（不含房主）。由 Server.mu 保护。
type memberRec struct {
	id         protocol.MemberID
	pub        protocol.PublicKey // 设备公钥（Ed25519）
	name       string
	online     bool
	joinedAt   int64
	lastSeenAt int64
	conn       *conn // 在线会话；offline 时为 nil
}

// room 是内存中的房间状态。由 Server.mu 保护。
type room struct {
	id        protocol.NetworkID
	name      string
	createdAt int64
	updatedAt int64
	revision  uint64

	services map[protocol.ServiceID]protocol.Service
	members  map[protocol.MemberID]*memberRec
	revoked  map[protocol.MemberID]protocol.PublicKey // 吊销墓碑：member_id -> 设备公钥

	inviteConfigured bool
	inviteHash       protocol.InviteKeyHash
	inviteExpiresAt  int64
	inviteUpdatedAt  int64

	host    *conn // 当前绑定的在线房主会话；nil 表示房主离线
	deleted bool

	streams map[*relayStream]struct{}
	routes  map[*route]struct{}

	dgramBucket *tokenBucket // 房间数据报速率
	bytesBucket *tokenBucket // 房间中继字节速率（TCP+UDP）
}

// relayTerm 描述终止中继资源时分别发给成员侧与房主流的中继错误码。
type relayTerm struct {
	memberCode protocol.RelayErrorCode
	hostCode   protocol.RelayErrorCode
}

// ---- 排序辅助（快照/持久化的确定性顺序） ----

func compareIDs(a, b []byte) int { return bytes.Compare(a, b) }

func sortServices(svcs []protocol.Service) {
	sort.Slice(svcs, func(i, j int) bool {
		return compareIDs(svcs[i].ServiceID[:], svcs[j].ServiceID[:]) < 0
	})
}

func sortMembers(members []protocol.Member) {
	sort.Slice(members, func(i, j int) bool {
		if members[i].JoinedAt != members[j].JoinedAt {
			return members[i].JoinedAt < members[j].JoinedAt
		}
		return compareIDs(members[i].MemberID[:], members[j].MemberID[:]) < 0
	})
}

func sortPersistedMembers(members []persistedMember) {
	sort.Slice(members, func(i, j int) bool {
		if members[i].JoinedAt != members[j].JoinedAt {
			return members[i].JoinedAt < members[j].JoinedAt
		}
		return compareIDs(members[i].MemberID[:], members[j].MemberID[:]) < 0
	})
}

func sortTombstones(ts []persistedTombstone) {
	sort.Slice(ts, func(i, j int) bool {
		return compareIDs(ts[i].MemberID[:], ts[j].MemberID[:]) < 0
	})
}

func sortPersistedRooms(rooms []persistedRoom) {
	sort.Slice(rooms, func(i, j int) bool { return rooms[i].NetworkID < rooms[j].NetworkID })
}

// shortID 返回标识的截断形式（前 8 个十六进制字符），仅用于日志。
func shortID(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func windowRetryMS(d time.Duration) int {
	ms := int((d + time.Millisecond - 1) / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	return ms
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---- 房间创建/快照/广播 ----

func (s *Server) initRoomBucketsLocked(r *room) {
	dg := float64(s.rates.DatagramsPerSecondPerRoom)
	r.dgramBucket = newTokenBucket(dg, dg)
	r.bytesBucket = newTokenBucket(float64(s.rates.RelayBytesPerSecondPerRoom), float64(s.rates.RelayBytesPerSecondPerRoom))
}

func (s *Server) newRoomLocked(id protocol.NetworkID, name string, now int64) *room {
	r := &room{
		id:        id,
		name:      name,
		createdAt: now,
		updatedAt: now,
		revision:  1,
		services:  make(map[protocol.ServiceID]protocol.Service),
		members:   make(map[protocol.MemberID]*memberRec),
		revoked:   make(map[protocol.MemberID]protocol.PublicKey),
		streams:   make(map[*relayStream]struct{}),
		routes:    make(map[*route]struct{}),
	}
	s.initRoomBucketsLocked(r)
	return r
}

// touchRoomLocked 记录一次可见状态变化：revision 严格递增并刷新 updated_at。
func touchRoomLocked(r *room, now int64) {
	r.revision++
	r.updatedAt = now
}

// roomStateLocked 构造房间快照：服务按 service_id 升序、成员按 (joined_at, member_id) 升序，
// 空列表为 []；forHost 为 false 时绝不包含 invite 字段。
func (s *Server) roomStateLocked(r *room, forHost bool) protocol.RoomState {
	st := protocol.RoomState{
		NetworkID:  r.id,
		Name:       r.name,
		HostOnline: r.host != nil,
		Revision:   r.revision,
		Services:   make([]protocol.Service, 0, len(r.services)),
		Members:    make([]protocol.Member, 0, len(r.members)),
		CreatedAt:  r.createdAt,
		UpdatedAt:  r.updatedAt,
	}
	for _, svc := range r.services {
		st.Services = append(st.Services, svc)
	}
	sortServices(st.Services)
	for _, m := range r.members {
		st.Members = append(st.Members, protocol.Member{
			MemberID:   m.id,
			DeviceName: m.name,
			Online:     m.online,
			JoinedAt:   m.joinedAt,
			LastSeenAt: m.lastSeenAt,
		})
	}
	sortMembers(st.Members)
	if forHost {
		st.Invite = &protocol.InviteInfo{
			Configured: r.inviteConfigured,
			ExpiresAt:  r.inviteExpiresAt,
			UpdatedAt:  r.inviteUpdatedAt,
		}
	}
	return st
}

// broadcastRoomLocked 向房间内所有在线会话广播 EVENT_ROOM_STATE（exclude 为触发变更的会话，可为 nil）。
// 房主收到含 invite 的版本；成员收到绝不含 invite 的版本。非阻塞入队，慢客户端会被断开。
func (s *Server) broadcastRoomLocked(r *room, exclude *conn) {
	if r.deleted {
		return
	}
	if r.host != nil && r.host != exclude {
		if f, err := encodeEvent(protocol.TypeEventRoomState, protocol.RoomStateEvent{Room: s.roomStateLocked(r, true)}); err == nil {
			r.host.enqueue(f)
		}
	}
	if len(r.members) == 0 {
		return
	}
	memberFrame, err := encodeEvent(protocol.TypeEventRoomState, protocol.RoomStateEvent{Room: s.roomStateLocked(r, false)})
	if err != nil {
		return
	}
	for _, m := range r.members {
		if m.online && m.conn != nil && m.conn != exclude {
			m.conn.enqueue(memberFrame)
		}
	}
}

// hostRoomLocked 校验房主管理请求的角色与房间绑定，返回错误码（空串表示通过）。
// 顺序：未认证 → NOT_AUTHENTICATED；成员 → FORBIDDEN；零 network_id → BAD_REQUEST；
// 房间未在本连接打开 → ROOM_NOT_FOUND。
func (s *Server) hostRoomLocked(c *conn, networkID protocol.NetworkID) (*room, string) {
	if !c.authenticated {
		return nil, protocol.CodeNotAuthenticated
	}
	if c.role != protocol.RoleHost {
		return nil, protocol.CodeForbidden
	}
	if networkID.IsZero() {
		return nil, protocol.CodeBadRequest
	}
	r := c.rooms[networkID]
	if r == nil || r.deleted || r.host != c {
		return nil, protocol.CodeRoomNotFound
	}
	return r, ""
}

// recordAuthFailureLocked 在按 IP 的认证失败滑动窗口中记录一次失败。
func (s *Server) recordAuthFailureLocked(c *conn, wall time.Time) {
	s.ipStateLocked(c.ip).authFails.add(wall)
}

// ---- 基础请求处理 ----

func (s *Server) handleHello(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.HelloRequest](c, f)
	if !ok {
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
	s.mu.Unlock()
	c.sendOK(protocol.TypeHello, req.ID, protocol.ServerHelloData{
		Protocol:   protocol.ProtocolVersion,
		Nonce:      nonce,
		ServerTime: s.now().Unix(),
		ServerName: s.cfg.ServerName,
		Limits:     s.limits,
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
	c.role = protocol.RoleHost
	c.stopAuthTimerLocked()
	s.mu.Unlock()
	s.logger.Info("host authenticated", "conn", c.seq, "host_key_id", s.hostKeyID)
	c.sendOK(protocol.TypeHostAuth, req.ID, protocol.HostAuthData{ServerTime: s.now().Unix(), HostKeyID: s.hostKeyID})
}

// ---- 认证：成员 ----

// authJoinRateLimitedLocked 检查按 IP 的认证失败窗口与加入尝试窗口；受限时返回 retry_after_ms。
func (s *Server) authJoinRateLimitedLocked(c *conn, st *ipState, wall time.Time) int {
	if st.authFails.count(wall) >= s.rates.AuthFailuresPerMinutePerIP {
		return windowRetryMS(st.authFails.retryAfter(wall))
	}
	if !st.joins.allow(wall) {
		return windowRetryMS(st.joins.retryAfter(wall))
	}
	return 0
}

// uniqueMemberIDLocked 生成在房间内（活跃成员与墓碑中）唯一的成员标识。
func (s *Server) uniqueMemberIDLocked(r *room) (protocol.MemberID, error) {
	for i := 0; i < 16; i++ {
		id, err := protocol.NewMemberID()
		if err != nil {
			return protocol.MemberID{}, err
		}
		if id.IsZero() {
			continue
		}
		if _, ok := r.members[id]; ok {
			continue
		}
		if _, ok := r.revoked[id]; ok {
			continue
		}
		return id, nil
	}
	return protocol.MemberID{}, protocol.ErrInvalidID
}

func (s *Server) handleMemberJoin(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberJoinRequest](c, f)
	if !ok {
		return
	}
	wall := time.Now()
	now := s.now().Unix()
	s.mu.Lock()
	if c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberJoin, req.ID, protocol.CodeAlreadyAuthenticated, "already authenticated")
		return
	}
	st := s.ipStateLocked(c.ip)
	if retry := s.authJoinRateLimitedLocked(c, st, wall); retry > 0 {
		s.mu.Unlock()
		c.sendFailCloseRetry(protocol.TypeMemberJoin, req.ID, protocol.CodeRateLimited, "too many join attempts", retry, protocol.ConnErrAuthFailed, "auth rate limited")
		return
	}
	// 字段校验失败 → BAD_REQUEST，不关闭连接、不计入认证失败。
	if req.NetworkID.IsZero() || req.InviteKey.IsZero() || req.DevicePublicKey.IsZero() || !protocol.ValidName(req.DeviceName) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberJoin, req.ID, protocol.CodeBadRequest, "invalid join request")
		return
	}
	fail := func(code, msg string) {
		st.authFails.add(wall)
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberJoin, req.ID, code, msg, protocol.ConnErrAuthFailed, "auth failed")
	}
	r := s.rooms[req.NetworkID]
	if r == nil || r.deleted {
		fail(protocol.CodeRoomNotFound, "room not found")
		return
	}
	if !r.inviteConfigured || !r.inviteHash.Equal(req.InviteKey.Hash()) {
		fail(protocol.CodeInviteInvalid, "invalid invite")
		return
	}
	if r.inviteExpiresAt != 0 && now >= r.inviteExpiresAt {
		fail(protocol.CodeInviteExpired, "invite expired")
		return
	}
	for _, pub := range r.revoked {
		if pub == req.DevicePublicKey {
			fail(protocol.CodeDeviceRevoked, "device revoked")
			return
		}
	}
	if len(r.members) >= s.limits.MaxMembersPerRoom {
		fail(protocol.CodeMemberLimit, "member limit reached")
		return
	}
	if c.detached || c.closing.Load() || c.authExpired {
		// 正在关闭/已超时的连接不再建立会话（不发送响应）。
		s.mu.Unlock()
		return
	}
	mid, err := s.uniqueMemberIDLocked(r)
	if err != nil {
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberJoin, req.ID, protocol.CodeInternal, "internal error", protocol.ConnErrAuthFailed, "auth failed")
		return
	}
	rec := &memberRec{
		id:         mid,
		pub:        req.DevicePublicKey,
		name:       req.DeviceName,
		online:     true,
		joinedAt:   now,
		lastSeenAt: now,
		conn:       c,
	}
	r.members[mid] = rec
	c.memberRoom = r
	c.memberID = mid
	c.role = protocol.RoleMember
	c.authenticated = true
	c.stopAuthTimerLocked()
	touchRoomLocked(r, now)
	auth := protocol.MemberAuthData{MemberID: mid, Room: s.roomStateLocked(r, false)}
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	memberCount := len(r.members)
	roomID := r.id
	s.mu.Unlock()
	s.logger.Info("member joined", "network", shortID(roomID.String()), "member", shortID(mid.String()), "members", memberCount)
	c.sendOK(protocol.TypeMemberJoin, req.ID, auth)
}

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
	if retry := s.authJoinRateLimitedLocked(c, st, wall); retry > 0 {
		s.mu.Unlock()
		c.sendFailCloseRetry(protocol.TypeMemberResume, req.ID, protocol.CodeRateLimited, "too many join attempts", retry, protocol.ConnErrAuthFailed, "auth rate limited")
		return
	}
	if req.NetworkID.IsZero() || req.MemberID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberResume, req.ID, protocol.CodeBadRequest, "invalid resume request")
		return
	}
	fail := func(code, msg string) {
		st.authFails.add(wall)
		s.mu.Unlock()
		c.sendFailClose(protocol.TypeMemberResume, req.ID, code, msg, protocol.ConnErrAuthFailed, "auth failed")
	}
	r := s.rooms[req.NetworkID]
	if r == nil || r.deleted {
		fail(protocol.CodeRoomNotFound, "room not found")
		return
	}
	rec, exists := r.members[req.MemberID]
	if !exists {
		if _, revoked := r.revoked[req.MemberID]; revoked {
			fail(protocol.CodeDeviceRevoked, "device revoked")
			return
		}
		fail(protocol.CodeMemberNotFound, "member not found")
		return
	}
	if !protocol.VerifyMemberResume(rec.pub.Ed25519(), c.nonce, req.NetworkID, req.MemberID, req.Signature) {
		fail(protocol.CodeUnauthorized, "member authentication failed")
		return
	}
	if c.detached || c.closing.Load() || c.authExpired {
		s.mu.Unlock()
		return
	}
	wasOnline := rec.online
	old := rec.conn
	if old != nil && old != c {
		// 同一成员的新连接接管旧连接：旧连接以 ConnErrGoingAway 关闭并回收全部中继资源。
		s.evictMemberConnLocked(old)
		old.enqueueClose(nil, protocol.ConnErrGoingAway, "replaced")
	}
	rec.conn = c
	rec.online = true
	rec.lastSeenAt = now
	c.memberRoom = r
	c.memberID = req.MemberID
	c.role = protocol.RoleMember
	c.authenticated = true
	c.stopAuthTimerLocked()
	var auth protocol.MemberAuthData
	if !wasOnline || old != c {
		// 由离线转为在线，或发生会话接管（旧会话消失）时，通知房间其他在线会话。
		touchRoomLocked(r, now)
		auth = protocol.MemberAuthData{MemberID: rec.id, Room: s.roomStateLocked(r, false)}
		s.broadcastRoomLocked(r, c)
		s.persistLocked()
	} else {
		auth = protocol.MemberAuthData{MemberID: rec.id, Room: s.roomStateLocked(r, false)}
		s.persistLocked()
	}
	s.mu.Unlock()
	s.logger.Info("member resumed", "network", shortID(r.id.String()), "member", shortID(rec.id.String()), "takeover", old != nil && old != c)
	c.sendOK(protocol.TypeMemberResume, req.ID, auth)
}

// evictMemberConnLocked 剥夺旧成员连接的会话资格并回收其全部中继资源。
// 不修改成员记录的在线标记（由调用方决定接管或离线语义）。
func (s *Server) evictMemberConnLocked(old *conn) {
	s.dropConnRelaysLocked(old, relayTerm{memberCode: protocol.RelayErrForbidden, hostCode: protocol.RelayErrForbidden})
	old.memberRoom = nil
	old.memberID = protocol.MemberID{}
	old.role = ""
}

// ---- 房主房间管理 ----

func (s *Server) handleRoomOpen(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.RoomOpenRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	if !c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	if c.role != protocol.RoleHost {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeForbidden, "host role required")
		return
	}
	if req.NetworkID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeBadRequest, "invalid network_id")
		return
	}
	r := s.rooms[req.NetworkID]
	if r == nil {
		if !protocol.ValidName(req.Name) {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeBadRequest, "invalid room name")
			return
		}
		if len(s.rooms) >= s.limits.MaxRooms {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeRoomLimit, "room limit reached")
			return
		}
		r = s.newRoomLocked(req.NetworkID, req.Name, now)
		s.rooms[r.id] = r
		r.host = c
		c.rooms[r.id] = r
		snap := s.roomStateLocked(r, true)
		s.persistLocked()
		s.mu.Unlock()
		s.logger.Info("room created", "network", shortID(r.id.String()), "revision", snap.Revision)
		c.sendOK(protocol.TypeRoomOpen, req.ID, protocol.RoomData{Room: snap})
		return
	}
	if req.Name != "" && !protocol.ValidName(req.Name) {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomOpen, req.ID, protocol.CodeBadRequest, "invalid room name")
		return
	}
	if r.host == c {
		// 同一连接幂等恢复；仅名称变化时计入状态变更。
		if req.Name != "" && req.Name != r.name {
			r.name = req.Name
			touchRoomLocked(r, now)
			s.broadcastRoomLocked(r, c)
			s.persistLocked()
		}
		snap := s.roomStateLocked(r, true)
		s.mu.Unlock()
		c.sendOK(protocol.TypeRoomOpen, req.ID, protocol.RoomData{Room: snap})
		return
	}
	// 房主离线恢复，或另一条房主连接接管。
	old := r.host
	if old != nil {
		delete(old.rooms, r.id)
		s.dropRoomRelaysLocked(r, relayTerm{memberCode: protocol.RelayErrHostOffline, hostCode: protocol.RelayErrHostOffline})
	}
	if req.Name != "" {
		r.name = req.Name
	}
	r.host = c
	c.rooms[r.id] = r
	touchRoomLocked(r, now)
	if old != nil && len(old.rooms) == 0 {
		if ev, err := encodeEvent(protocol.TypeEventGoingAway, protocol.GoingAwayEvent{Reason: "replaced"}); err == nil {
			old.enqueueClose(&ev, protocol.ConnErrGoingAway, "replaced")
		} else {
			old.closeImmediate(protocol.ConnErrGoingAway, "replaced")
		}
	}
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	snap := s.roomStateLocked(r, true)
	s.mu.Unlock()
	s.logger.Info("room opened", "network", shortID(r.id.String()), "revision", snap.Revision, "takeover", old != nil)
	c.sendOK(protocol.TypeRoomOpen, req.ID, protocol.RoomData{Room: snap})
}

func (s *Server) handleRoomClose(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.RoomCloseRequest](c, f)
	if !ok {
		return
	}
	s.mu.Lock()
	r, code := s.hostRoomLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomClose, req.ID, code, roomErrorText(code))
		return
	}
	r.deleted = true
	delete(s.rooms, r.id)
	delete(c.rooms, r.id)
	r.host = nil
	s.dropRoomRelaysLocked(r, relayTerm{memberCode: protocol.RelayErrRoomClosed, hostCode: protocol.RelayErrRoomClosed})
	var ev protocol.Frame
	evOK := false
	if frame, err := encodeEvent(protocol.TypeEventRoomClosed, protocol.RoomClosedEvent{NetworkID: r.id, Reason: "room closed"}); err == nil {
		ev, evOK = frame, true
	}
	for _, m := range r.members {
		if m.conn == nil {
			continue
		}
		mc := m.conn
		m.conn = nil
		m.online = false
		mc.memberRoom = nil
		mc.memberID = protocol.MemberID{}
		mc.role = ""
		if evOK {
			frame := ev
			mc.enqueueClose(&frame, protocol.ConnErrRoomClosed, "room closed")
		} else {
			mc.closeImmediate(protocol.ConnErrRoomClosed, "room closed")
		}
	}
	r.services = make(map[protocol.ServiceID]protocol.Service)
	r.members = make(map[protocol.MemberID]*memberRec)
	r.revoked = make(map[protocol.MemberID]protocol.PublicKey)
	s.persistLocked()
	s.mu.Unlock()
	s.logger.Info("room closed", "network", shortID(r.id.String()))
	c.sendOK(protocol.TypeRoomClose, req.ID, protocol.RoomCloseData{NetworkID: r.id})
}

func (s *Server) handleRoomGet(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.RoomGetRequest](c, f)
	if !ok {
		return
	}
	s.mu.Lock()
	if !c.authenticated {
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeNotAuthenticated, "not authenticated")
		return
	}
	switch c.role {
	case protocol.RoleHost:
		if req.NetworkID.IsZero() {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeBadRequest, "invalid network_id")
			return
		}
		r := c.rooms[req.NetworkID]
		if r == nil || r.deleted || r.host != c {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeRoomNotFound, "room not found")
			return
		}
		snap := s.roomStateLocked(r, true)
		s.mu.Unlock()
		c.sendOK(protocol.TypeRoomGet, req.ID, protocol.RoomData{Room: snap})
	case protocol.RoleMember:
		r := c.memberRoom
		if r == nil || r.deleted {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeRoomNotFound, "room not found")
			return
		}
		if req.NetworkID != r.id {
			s.mu.Unlock()
			c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeForbidden, "room mismatch")
			return
		}
		snap := s.roomStateLocked(r, false)
		s.mu.Unlock()
		c.sendOK(protocol.TypeRoomGet, req.ID, protocol.RoomData{Room: snap})
	default:
		s.mu.Unlock()
		c.sendFail(protocol.TypeRoomGet, req.ID, protocol.CodeForbidden, "forbidden")
	}
}

func (s *Server) handleServiceSet(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.ServiceSetRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	r, code := s.hostRoomLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceSet, req.ID, code, roomErrorText(code))
		return
	}
	if err := req.Service.Validate(); err != nil {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceSet, req.ID, protocol.CodeBadRequest, "invalid service")
		return
	}
	existing, exists := r.services[req.Service.ServiceID]
	if exists && existing == req.Service {
		snap := s.roomStateLocked(r, true)
		s.mu.Unlock()
		c.sendOK(protocol.TypeServiceSet, req.ID, protocol.RoomData{Room: snap})
		return
	}
	if !exists && len(r.services) >= s.limits.MaxServicesPerRoom {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceSet, req.ID, protocol.CodeServiceLimit, "service limit reached")
		return
	}
	for sid, other := range r.services {
		if sid == req.Service.ServiceID {
			continue
		}
		if other.Protocol == req.Service.Protocol && other.ExternalPort == req.Service.ExternalPort {
			s.mu.Unlock()
			c.sendFail(protocol.TypeServiceSet, req.ID, protocol.CodePortConflict, "external port already in use")
			return
		}
	}
	if exists {
		// 声明发生实际变化：终止旧映射下的全部中继流/路由，确保旧端口不再生效。
		s.dropServiceRelaysLocked(r, req.Service.ServiceID, relayTerm{memberCode: protocol.RelayErrServiceNotFound, hostCode: protocol.RelayErrServiceNotFound})
	}
	r.services[req.Service.ServiceID] = req.Service
	touchRoomLocked(r, now)
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	snap := s.roomStateLocked(r, true)
	roomID := r.id
	serviceCount := len(r.services)
	s.mu.Unlock()
	s.logger.Info("service set", "network", shortID(roomID.String()), "service", shortID(req.Service.ServiceID.String()), "services", serviceCount)
	c.sendOK(protocol.TypeServiceSet, req.ID, protocol.RoomData{Room: snap})
}

func (s *Server) handleServiceDelete(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.ServiceDeleteRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	r, code := s.hostRoomLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceDelete, req.ID, code, roomErrorText(code))
		return
	}
	if req.ServiceID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceDelete, req.ID, protocol.CodeBadRequest, "invalid service_id")
		return
	}
	if _, exists := r.services[req.ServiceID]; !exists {
		s.mu.Unlock()
		c.sendFail(protocol.TypeServiceDelete, req.ID, protocol.CodeServiceNotFound, "service not found")
		return
	}
	s.dropServiceRelaysLocked(r, req.ServiceID, relayTerm{memberCode: protocol.RelayErrServiceNotFound, hostCode: protocol.RelayErrServiceNotFound})
	delete(r.services, req.ServiceID)
	touchRoomLocked(r, now)
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	snap := s.roomStateLocked(r, true)
	s.mu.Unlock()
	c.sendOK(protocol.TypeServiceDelete, req.ID, protocol.RoomData{Room: snap})
}

func (s *Server) handleInviteSet(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.InviteSetRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	r, code := s.hostRoomLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteSet, req.ID, code, roomErrorText(code))
		return
	}
	if req.KeyHash.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteSet, req.ID, protocol.CodeBadRequest, "invalid key_hash")
		return
	}
	if req.ExpiresAt < 0 {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteSet, req.ID, protocol.CodeBadRequest, "invalid expires_at")
		return
	}
	if req.ExpiresAt > 0 && req.ExpiresAt <= now {
		s.mu.Unlock()
		c.sendFail(protocol.TypeInviteSet, req.ID, protocol.CodeInviteExpiryInvalid, "expires_at must be in the future")
		return
	}
	if r.inviteConfigured && r.inviteHash.Equal(req.KeyHash) && r.inviteExpiresAt == req.ExpiresAt {
		snap := s.roomStateLocked(r, true)
		s.mu.Unlock()
		c.sendOK(protocol.TypeInviteSet, req.ID, protocol.RoomData{Room: snap})
		return
	}
	hashChanged := !r.inviteConfigured || !r.inviteHash.Equal(req.KeyHash)
	if hashChanged {
		// 更换邀请码视为房主有意重新接纳设备：清空全部吊销墓碑。
		r.revoked = make(map[protocol.MemberID]protocol.PublicKey)
	}
	r.inviteConfigured = true
	r.inviteHash = req.KeyHash
	r.inviteExpiresAt = req.ExpiresAt
	r.inviteUpdatedAt = now
	touchRoomLocked(r, now)
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	snap := s.roomStateLocked(r, true)
	s.mu.Unlock()
	s.logger.Info("invite updated", "network", shortID(r.id.String()), "expires_at", req.ExpiresAt, "rotated", hashChanged)
	c.sendOK(protocol.TypeInviteSet, req.ID, protocol.RoomData{Room: snap})
}

func (s *Server) handleMemberKick(c *conn, f protocol.Frame) {
	req, ok := decodeRequest[protocol.MemberKickRequest](c, f)
	if !ok {
		return
	}
	now := s.now().Unix()
	s.mu.Lock()
	r, code := s.hostRoomLocked(c, req.NetworkID)
	if code != "" {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, code, roomErrorText(code))
		return
	}
	if req.MemberID.IsZero() {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeBadRequest, "invalid member_id")
		return
	}
	rec, exists := r.members[req.MemberID]
	if !exists {
		s.mu.Unlock()
		c.sendFail(protocol.TypeMemberKick, req.ID, protocol.CodeMemberNotFound, "member not found")
		return
	}
	delete(r.members, req.MemberID)
	// 写入吊销墓碑：member_id + 设备公钥；直到更换邀请码或房间关闭。
	r.revoked[req.MemberID] = rec.pub
	if target := rec.conn; target != nil {
		rec.conn = nil
		rec.online = false
		s.dropConnRelaysLocked(target, relayTerm{memberCode: protocol.RelayErrForbidden, hostCode: protocol.RelayErrForbidden})
		target.memberRoom = nil
		target.memberID = protocol.MemberID{}
		target.role = ""
		if ev, err := encodeEvent(protocol.TypeEventKicked, protocol.KickedEvent{NetworkID: r.id, Reason: "kicked"}); err == nil {
			target.enqueueClose(&ev, protocol.ConnErrKicked, "kicked")
		} else {
			target.closeImmediate(protocol.ConnErrKicked, "kicked")
		}
	}
	touchRoomLocked(r, now)
	s.broadcastRoomLocked(r, c)
	s.persistLocked()
	snap := s.roomStateLocked(r, true)
	s.mu.Unlock()
	s.logger.Info("member kicked", "network", shortID(r.id.String()), "member", shortID(req.MemberID.String()))
	c.sendOK(protocol.TypeMemberKick, req.ID, protocol.RoomData{Room: snap})
}

// roomErrorText 返回管理请求校验错误的简短说明（不包含任何敏感信息）。
func roomErrorText(code string) string {
	switch code {
	case protocol.CodeNotAuthenticated:
		return "not authenticated"
	case protocol.CodeForbidden:
		return "forbidden"
	case protocol.CodeBadRequest:
		return "invalid request"
	case protocol.CodeRoomNotFound:
		return "room not found"
	default:
		return "request failed"
	}
}

// cleanupConn 在连接控制循环结束后清理会话状态：
//   - 房主：其持有的每个房间进入 host_online=false、revision++、向成员广播、回收全部中继资源；
//   - 成员：记录保留为离线、last_seen_at 更新、revision++、向其余会话广播、回收其全部中继资源；
//   - 释放全局/单 IP 连接计数。优雅停机期间不修改房间状态（停机前已落盘）。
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
	changed := false
	switch c.role {
	case protocol.RoleHost:
		for id, r := range c.rooms {
			if r.deleted || r.host != c {
				continue
			}
			s.dropRoomRelaysLocked(r, relayTerm{memberCode: protocol.RelayErrHostOffline, hostCode: protocol.RelayErrHostOffline})
			r.host = nil
			delete(c.rooms, id)
			if !shuttingDown {
				touchRoomLocked(r, now)
				s.broadcastRoomLocked(r, nil)
				changed = true
			}
		}
	case protocol.RoleMember:
		if r := c.memberRoom; r != nil && !r.deleted {
			if rec := r.members[c.memberID]; rec != nil && rec.conn == c {
				rec.conn = nil
				rec.online = false
				rec.lastSeenAt = now
				c.memberRoom = nil
				s.dropConnRelaysLocked(c, relayTerm{memberCode: protocol.RelayErrForbidden, hostCode: protocol.RelayErrForbidden})
				if !shuttingDown {
					touchRoomLocked(r, now)
					s.broadcastRoomLocked(r, c)
					changed = true
				}
			}
		}
	}
	// 安全网：清理任何仍挂在连接上的中继资源。
	s.dropConnRelaysLocked(c, relayTerm{memberCode: protocol.RelayErrForbidden, hostCode: protocol.RelayErrForbidden})
	c.role = ""
	c.memberRoom = nil
	delete(s.conns, c)
	if st := s.ips[c.ip]; st != nil {
		if st.active > 0 {
			st.active--
		}
		st.lastSeen = time.Now()
	}
	if changed {
		s.persistLocked()
	}
	s.mu.Unlock()
}
