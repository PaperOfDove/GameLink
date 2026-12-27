package client

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是客户端 VLAN/扩展的状态与同步核心（v0.2.5）：
//   - 服务端能力（SERVER_HELLO.capabilities/vlan 与 CAPABILITY_QUERY）的解析、校验与运行态缓存；
//   - VLANState（VLAN_ROOM_LIST 响应 / VLAN 变更响应 / EVENT_VLAN_STATE）按控制流到达顺序全量替换；
//   - 自身租约推导、活动数据面代次（绑定连接 epoch 与租约身份）、连接断开/重连/角色变化时的清理与恢复；
//   - 房间/租约同步（VLAN_ROOM_LIST）与暂时性失败的后台重试。

// serverCapabilities 是解析并校验后的服务端可选能力（来自 SERVER_HELLO 或 CAPABILITY_QUERY）。
type serverCapabilities struct {
	capabilities  []string
	vlanSupported bool
	vlan          *protocol.VLANCapability
}

// normalizeCapabilityList 去重并丢弃空名（保持服务端通告顺序）；返回非 nil 切片。
func normalizeCapabilityList(caps []string) []string {
	out := make([]string, 0, len(caps))
	seen := make(map[string]struct{}, len(caps))
	for _, c := range caps {
		if c == "" {
			continue
		}
		if _, dup := seen[c]; dup {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}

func removeCapability(caps []string, name string) []string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		if c == name {
			continue
		}
		out = append(out, c)
	}
	return out
}

// parseServerCapabilities 按契约判定 VLAN 支持：能力列表含 "vlan" 且 VLAN 结构存在并通过 Validate。
// 含 "vlan" 但缺少结构时按契约视为“不支持”（不崩溃、不发送 VLAN 请求）；结构存在但字段越界返回错误
// （调用方按协议违规处理：服务端通告了非法资源上限）。
func parseServerCapabilities(caps []string, vlan *protocol.VLANCapability) (*serverCapabilities, error) {
	out := &serverCapabilities{capabilities: normalizeCapabilityList(caps)}
	if protocol.HasCapability(out.capabilities, protocol.CapabilityVLAN) && vlan != nil {
		if err := vlan.Validate(); err != nil {
			return nil, err
		}
		cp := *vlan
		out.vlanSupported = true
		out.vlan = &cp
	}
	return out, nil
}

func serverCapabilitiesFromHello(data protocol.ServerHelloData) (*serverCapabilities, error) {
	return parseServerCapabilities(data.Capabilities, data.VLAN)
}

func serverCapabilitiesFromQuery(data protocol.CapabilityData) (*serverCapabilities, error) {
	return parseServerCapabilities(data.Capabilities, data.VLAN)
}

// serverCapabilities 返回 HELLO 阶段解析出的服务端能力（连接建立后只读；未建立/未解析返回 nil）。
func (cc *controlConn) serverCapabilities() *serverCapabilities {
	if cc == nil {
		return nil
	}
	return cc.caps.Load()
}

// vlanSnapshotRequestType 把 VLAN 全量快照类响应的帧类型映射回对应请求类型。
// 仅 VLAN_ROOM_LIST/CREATE/UPDATE/DELETE/JOIN/LEAVE/LEASE_REQUEST 的成功 data 是 VLANState。
func vlanSnapshotRequestType(respType protocol.MessageType) (protocol.MessageType, bool) {
	if !respType.IsResponse() {
		return 0, false
	}
	req := protocol.MessageType(uint8(respType) & 0x7f)
	switch req {
	case protocol.TypeVLANRoomList, protocol.TypeVLANRoomCreate, protocol.TypeVLANRoomUpdate,
		protocol.TypeVLANRoomDelete, protocol.TypeVLANJoin, protocol.TypeVLANLeave, protocol.TypeVLANLeaseRequest:
		return req, true
	}
	return 0, false
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func vlanCapabilityEqual(a, b *protocol.VLANCapability) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// vlanActiveLease 是数据面发送/接收使用的活动租约上下文（Manager 计算，relayConn 持有并按连接隔离）。
// 仅在 rt.connected && 服务端支持 VLAN && rt.vlanSynced && 自身持有有效租约 && 当前角色非访客时存在。
type vlanActiveLease struct {
	NetworkID       protocol.NetworkID
	RoomID          protocol.VLANRoomID
	LeaseIP         [4]byte
	Subnet          netip.Prefix
	NetworkAddr     netip.Addr
	BroadcastAddr   netip.Addr
	MaxDatagramSize int // min(1200, 服务端通告 max_datagram_size, limits.max_datagram_size)
	MaxFragments    int // 1..4
	MaxPacketSize   int // IPv4 完整包上限（≤1500）
	Gen             uint64
}

func (a *vlanActiveLease) sameIdentity(o *vlanActiveLease) bool {
	if a == nil || o == nil {
		return a == nil && o == nil
	}
	return a.Gen == o.Gen && a.NetworkID == o.NetworkID && a.RoomID == o.RoomID && a.LeaseIP == o.LeaseIP
}

// setNetworkCapabilities 记录某网络当前连接的服务端能力（来自 SERVER_HELLO 或 CAPABILITY_QUERY 成功响应）。
// 返回是否有变化；无变化时不触碰同步/租约状态/数据面代次。调用方在返回 true 时应随后刷新 relay 并广播 EventVLAN。
// 服务端不支持 VLAN 时清除该网络的 VLAN 快照与租约（旧服务端无 VLAN 数据；重连降级时不得沿用旧租约发送）。
func (m *Manager) setNetworkCapabilities(nid protocol.NetworkID, caps *serverCapabilities) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return false
	}
	rt := m.ensureRuntimeLocked(nid)
	list := []string{}
	supported := false
	var capCopy *protocol.VLANCapability
	reason := ""
	if caps != nil {
		if len(caps.capabilities) > 0 {
			list = append([]string{}, caps.capabilities...)
		}
		if caps.vlanSupported && caps.vlan != nil {
			supported = true
			c := *caps.vlan
			capCopy = &c
		}
	}
	if !supported && caps != nil {
		reason = apiErrorText(ErrCodeVLANUnsupported)
	}
	if rt.vlanCapKnown && rt.vlanSupported == supported && stringSlicesEqual(rt.vlanCaps, list) &&
		vlanCapabilityEqual(rt.vlanCap, capCopy) && rt.vlanUnsupported == reason {
		return false
	}
	rt.vlanCapKnown = true
	rt.vlanCaps = list
	rt.vlanSupported = supported
	rt.vlanCap = capCopy
	rt.vlanUnsupported = reason
	rt.vlanUpdatedAt = m.nowUnix()
	if !supported {
		rt.vlanSynced = false
		rt.vlanStateKnown = false
		rt.vlanState = protocol.VLANState{}
		rt.vlanMyLease = nil
		rt.vlanMyRoom = nil
		rt.vlanActiveGen = 0
		rt.vlanActiveConn = 0
		rt.vlanActiveKey = ""
	}
	m.notifyLocked()
	return true
}

// markVLANUnsupported 在服务端以 UNSUPPORTED_MESSAGE / VLAN_UNSUPPORTED 拒绝 VLAN 能力/请求时，把该网络标记为
// “服务端不支持/未启用 VLAN”，清除快照与租约并停用数据面。返回是否发生变化。
func (m *Manager) markVLANUnsupported(nid protocol.NetworkID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return false
	}
	rt := m.ensureRuntimeLocked(nid)
	if rt.vlanCapKnown && !rt.vlanSupported && !rt.vlanSynced && rt.vlanMyLease == nil && rt.vlanStateKnown == false && rt.vlanActiveGen == 0 {
		return false
	}
	rt.vlanCapKnown = true
	rt.vlanSupported = false
	rt.vlanCap = nil
	rt.vlanCaps = removeCapability(rt.vlanCaps, protocol.CapabilityVLAN)
	if rt.vlanCaps == nil {
		rt.vlanCaps = []string{}
	}
	rt.vlanUnsupported = apiErrorText(ErrCodeVLANUnsupported)
	rt.vlanSynced = false
	rt.vlanStateKnown = false
	rt.vlanState = protocol.VLANState{}
	rt.vlanMyLease = nil
	rt.vlanMyRoom = nil
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	rt.vlanUpdatedAt = m.nowUnix()
	m.notifyLocked()
	return true
}

// applyVLANSnapshot 按到达顺序应用一份完整的 VLAN 房间/租约快照（校验失败/网络不存在/当前不支持 VLAN 时忽略）。
// 调用方（会话读循环）随后负责刷新 relay 活动租约并广播 EventVLAN。
// ownerType/ownerID 是当前会话参与者身份（房主 host/零；成员 member/memberID），用于推导自身租约。
func (m *Manager) applyVLANSnapshot(ownerType string, ownerID protocol.MemberID, state protocol.VLANState) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	nid := state.NetworkID
	if m.networkIndexLocked(nid) < 0 {
		return false
	}
	rt := m.runtime[nid]
	if rt == nil || !rt.vlanCapKnown || !rt.vlanSupported || rt.vlanCap == nil {
		return false
	}
	if err := state.Validate(); err != nil {
		return false
	}
	rooms := make([]protocol.VLANRoom, len(state.Rooms))
	copy(rooms, state.Rooms)
	leases := make([]protocol.VLANLease, len(state.Leases))
	copy(leases, state.Leases)
	rt.vlanState = protocol.VLANState{NetworkID: nid, Rooms: rooms, Leases: leases}
	rt.vlanStateKnown = true
	rt.vlanSynced = true
	rt.vlanApplySeq++
	rt.vlanUpdatedAt = m.nowUnix()

	var my *protocol.VLANLease
	validOwner := (ownerType == protocol.OwnerTypeHost && ownerID.IsZero()) ||
		(ownerType == protocol.OwnerTypeMember && !ownerID.IsZero())
	if validOwner {
		for i := range leases {
			if leases[i].OwnerType == ownerType && leases[i].OwnerID == ownerID {
				l := leases[i]
				my = &l
				break
			}
		}
	}
	if my != nil {
		var room *protocol.VLANRoom
		for i := range rooms {
			if rooms[i].RoomID == my.RoomID {
				r := rooms[i]
				room = &r
				break
			}
		}
		if room == nil {
			my = nil
		}
		rt.vlanMyLease = my
		rt.vlanMyRoom = room
	} else {
		rt.vlanMyLease = nil
		rt.vlanMyRoom = nil
	}
	m.notifyLocked()
	return true
}

// emitVLAN 广播某网络的 EventVLAN（携带最新 VLANStatus 全量快照；非阻塞）。
func (m *Manager) emitVLAN(nid protocol.NetworkID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return
	}
	m.emitLocked(Event{Type: EventVLAN, NetworkID: nid.String()})
}

// vlanApplySeqFor 返回某网络已应用 VLAN 快照的序号（用于确认响应已被读循环按到达顺序应用）。
func (m *Manager) vlanApplySeqFor(nid protocol.NetworkID) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt := m.runtime[nid]; rt != nil {
		return rt.vlanApplySeq
	}
	return 0
}

// vlanStatusLocked 由配置档案 + 运行态构造 VLANStatus（调用方须持有 m.mu）。
func (m *Manager) vlanStatusLocked(p config.NetworkProfile, rt *netRuntime) VLANStatus {
	vs := VLANStatus{
		NetworkID:    p.NetworkID.String(),
		Capabilities: []string{},
		Rooms:        []protocol.VLANRoom{},
		Leases:       []protocol.VLANLease{},
	}
	if rt == nil {
		return vs
	}
	vs.Connected = rt.connected && !rt.terminal
	vs.CapabilityKnown = rt.vlanCapKnown
	vs.Supported = rt.vlanSupported && rt.vlanCap != nil
	if len(rt.vlanCaps) > 0 {
		vs.Capabilities = append([]string{}, rt.vlanCaps...)
	}
	if vs.Supported {
		c := *rt.vlanCap
		vs.Capability = &c
	} else if rt.vlanCapKnown {
		vs.UnsupportedReason = rt.vlanUnsupported
	}
	vs.Synced = rt.connected && rt.vlanSynced
	vs.StateKnown = rt.vlanStateKnown
	if rt.vlanStateKnown {
		if len(rt.vlanState.Rooms) > 0 {
			vs.Rooms = append([]protocol.VLANRoom{}, rt.vlanState.Rooms...)
		}
		if len(rt.vlanState.Leases) > 0 {
			vs.Leases = append([]protocol.VLANLease{}, rt.vlanState.Leases...)
		}
	}
	if rt.vlanMyLease != nil {
		l := *rt.vlanMyLease
		vs.MyLease = &l
	}
	if rt.vlanMyRoom != nil {
		r := *rt.vlanMyRoom
		vs.MyRoom = &r
	}
	role := m.actorRoleLocked(&p)
	vs.CanManageRooms = vs.Connected && vs.Supported && protocol.CanManageVLANRooms(role)
	vs.CanJoin = vs.Connected && vs.Supported && protocol.CanJoinVLAN(role)
	vs.Active = rt.vlanActiveGen != 0 && vs.Connected && vs.Supported && vs.Synced && rt.vlanMyLease != nil
	vs.UpdatedAt = rt.vlanUpdatedAt
	return vs
}

// VLANStatus 返回指定网络当前的 VLAN/扩展状态全量快照（只读缓存；Close 后仍可调用）。
// 返回值第二项为 false 表示网络不存在/ID 非法。旧服务端/未连接时仍返回明确状态（Supported=false 等）。
func (m *Manager) VLANStatus(networkID string) (VLANStatus, bool) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return VLANStatus{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return VLANStatus{}, false
	}
	return m.vlanStatusLocked(m.cfg.Networks[idx], m.runtime[nid]), true
}

// vlanActiveLeaseFor 计算某网络在当前会话连接（epoch）下是否允许收发覆盖层包；需要时分配新的活动代次。
// 仅在连接已认证、服务端支持 VLAN、当前连接已完成快照同步、自身持有租约且角色允许（非访客）时返回非 nil。
// 返回的 bool 表示活动代次是否变化（用于调用方决定是否广播状态）。调用方须传 epoch=0 表示无连接。
//
// 注意：本方法只更新 Manager 侧权威状态（vlanActiveGen，即 VLANStatus.Active / SendVLANPacket 的可见依据），
// 不直接武装 relay 数据面。会话路径必须经 armVLANDataPlane 在同一个 Manager 锁临界区内完成“发布活动代次 +
// relay.setVLANLease 武装收发”，保证公开 Active=true 时数据面已真正可收发（LN-R025-03，v0.2.6）。
// 本函数保留给单元测试与无当前连接的清理路径（epoch=0）。
func (m *Manager) vlanActiveLeaseFor(nid protocol.NetworkID, epoch uint64) (*vlanActiveLease, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vlanActiveLeaseForLocked(nid, epoch)
}

// vlanActiveLeaseForLocked 是 vlanActiveLeaseFor 的持锁实现（调用方必须持有 m.mu）。
func (m *Manager) vlanActiveLeaseForLocked(nid protocol.NetworkID, epoch uint64) (*vlanActiveLease, bool) {
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.closed {
		return nil, false
	}
	rt := m.runtime[nid]
	if rt == nil {
		return nil, false
	}
	p := &m.cfg.Networks[idx]
	prevGen := rt.vlanActiveGen
	ok := epoch != 0 && rt.connected && !rt.terminal && rt.vlanCapKnown && rt.vlanSupported &&
		rt.vlanCap != nil && rt.vlanSynced && rt.vlanMyLease != nil && rt.vlanMyRoom != nil &&
		protocol.CanJoinVLAN(m.actorRoleLocked(p))
	var out *vlanActiveLease
	if ok {
		ip, ipok := protocol.ParseVLANIPv4(rt.vlanMyLease.IP)
		plan, perr := rt.vlanMyRoom.Plan()
		if ipok && perr == nil && rt.vlanMyLease.RoomID == rt.vlanMyRoom.RoomID {
			c := rt.vlanCap
			maxD := c.MaxDatagramSize
			if rt.limitsKnown && rt.limits.MaxDatagramSize > 0 && rt.limits.MaxDatagramSize < maxD {
				maxD = rt.limits.MaxDatagramSize
			}
			if maxD > protocol.MaxVLANDatagramSize {
				maxD = protocol.MaxVLANDatagramSize
			}
			if maxD <= protocol.VLANHeaderSize {
				maxD = protocol.MaxVLANDatagramSize
			}
			maxFrag := clampInt(c.MaxFragments, 1, protocol.MaxVLANFragmentCount)
			maxPkt := clampInt(c.MaxPacketSize, protocol.MinVLANIPv4PacketSize, protocol.MaxVLANIPv4PacketSize)
			key := rt.vlanMyLease.RoomID.String() + "/" + ip.String()
			if rt.vlanActiveGen == 0 || rt.vlanActiveConn != epoch || rt.vlanActiveKey != key {
				m.vlanGenSeq++
				rt.vlanActiveGen = m.vlanGenSeq
				rt.vlanActiveConn = epoch
				rt.vlanActiveKey = key
			}
			out = &vlanActiveLease{
				NetworkID:       nid,
				RoomID:          rt.vlanMyLease.RoomID,
				LeaseIP:         ip.As4(),
				Subnet:          plan.Subnet,
				NetworkAddr:     plan.NetworkAddr,
				BroadcastAddr:   plan.BroadcastAddr,
				MaxDatagramSize: maxD,
				MaxFragments:    maxFrag,
				MaxPacketSize:   maxPkt,
				Gen:             rt.vlanActiveGen,
			}
		}
	}
	if out == nil {
		rt.vlanActiveGen = 0
		rt.vlanActiveConn = 0
		rt.vlanActiveKey = ""
	}
	return out, rt.vlanActiveGen != prevGen
}

// armVLANDataPlane（v0.2.6，LN-R025-03）在**同一个 m.mu 临界区**内完成两件事：
//  1. 按当前连接代次计算并发布活动租约代次（vlanActiveGen；VLANStatus.Active / SendVLANPacket 的可见依据）；
//  2. 调用 relay.setVLANLease 武装该连接的收发数据面（接收过滤/重组器与发送活动租约）。
//
// 修复前 refreshVLANRelay 先调用 vlanActiveLeaseFor（发布 gen → 公开 Active 立即可见），释放 m.mu 后再调用
// relay.setVLANLease：高负载下 goroutine 可在这两步之间被抢占，测试/桌面观察到 Active=true 后立即发送的
// QUIC DATAGRAM 到达对端 relay 时 vlanActive 仍为 nil，会被静默丢弃（且不计 ReceiveDropped）；DATAGRAM 不可靠
// 不重传，单包等待即超时。现在所有观察者（VLANStatus 读取者、SendVLANPacket、VLAN 回调 dispatcher 的
// vlanPacketStillActive 检查）都要获取 m.mu：要么看到发布前的旧状态（无活动租约，不发送/不获准），要么看到
// relay 已武装后的新状态；不存在“可见 Active 但 relay 尚未就绪”的中间态。
//
// 锁序：m.mu → relayConn.mu（setVLANLease 只触碰 relay 自身状态，不回调 Manager，也不获取任何 Manager 锁；
// relay 侧所有需要 Manager 锁的操作都在释放 r.mu 之后进行）。若 relay 已关闭（setVLANLease 返回 false），
// 不发布新的活动代次（恢复为 0），避免把已关闭的连接显示为可收发。
func (m *Manager) armVLANDataPlane(nid protocol.NetworkID, epoch uint64, relay *relayConn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, _ := m.vlanActiveLeaseForLocked(nid, epoch)
	// 仅测试钩子（生产为 nil）：此刻已持有 m.mu 且尚未武装 relay；用于确定性回归验证 Active/SendVLANPacket
	// 的可见性不会早于数据面就绪（见 client/vlan_ready_regression_test.go）。
	if hook := m.opts.testHooks; hook != nil && hook.beforeRelayArm != nil && a != nil {
		hook.beforeRelayArm(nid)
	}
	armed := relay.setVLANLease(nid, a)
	if a != nil && !armed {
		if rt := m.runtime[nid]; rt != nil && rt.vlanActiveGen == a.Gen {
			rt.vlanActiveGen = 0
			rt.vlanActiveConn = 0
			rt.vlanActiveKey = ""
		}
	}
}

// ---- 会话侧 VLAN 同步/应用辅助 ----

func (s *session) vlanOwner() (string, protocol.MemberID) {
	if s.isHost() {
		return protocol.OwnerTypeHost, protocol.MemberID{}
	}
	return protocol.OwnerTypeMember, s.memberID
}

// refreshVLANRelay 依据 Manager 权威状态刷新当前连接的 VLAN 活动租约（relay 侧负责清理旧重组缓冲/计数器）。
// 连接未就绪、未同步、租约消失或角色降为访客时停用数据面（nil），立即撤销收发能力。
// v0.2.6（LN-R025-03）：有当前连接时必须经 armVLANDataPlane 在同一 Manager 锁临界区内“发布活动代次 +
// 武装 relay”，使 Active=true 严格蕴含数据面可收发；无当前连接仅清理 Manager 侧活动代次。
func (s *session) refreshVLANRelay(nid protocol.NetworkID) {
	s.mu.Lock()
	relay := s.relay
	epoch := s.connEpoch
	s.mu.Unlock()
	if relay != nil {
		s.m.armVLANDataPlane(nid, epoch, relay)
		return
	}
	// 无当前连接：仅清理 Manager 侧活动代次（若属于该网络）。
	_, _ = s.m.vlanActiveLeaseFor(nid, 0)
}

// markVLANUnsupported 把网络标记为服务端不支持/未启用 VLAN（刷新 relay 并广播）。
func (s *session) markVLANUnsupported(nid protocol.NetworkID) {
	if s.m.markVLANUnsupported(nid) {
		s.refreshVLANRelay(nid)
		s.m.emitVLAN(nid)
	}
}

// applyServerCapabilities 在连接认证/网络绑定后把该连接 HELLO 通告的能力写入运行态（有变化则刷新数据面并广播）。
func (s *session) applyServerCapabilities(nid protocol.NetworkID, cc *controlConn) {
	s.applyServerCapabilitiesCaps(nid, cc.serverCapabilities())
}

// vlanAfterOnline 在网络刚被标记在线（rt.connected=true）后调用：若服务端支持 VLAN 且当前连接已有
// 快照/租约，则激活数据面代次（relay 活动租约）并广播 EventVLAN；否则仅刷新清理。旧服务端直接返回。
func (s *session) vlanAfterOnline(nid protocol.NetworkID) {
	st, ok := s.m.VLANStatus(nid.String())
	if !ok || !st.Supported {
		return
	}
	s.refreshVLANRelay(nid)
	s.m.emitVLAN(nid)
}

// applyServerCapabilitiesCaps 把已解析的能力结构（HELLO 或 CAPABILITY_QUERY）写入运行态（有变化则刷新数据面并广播）。
func (s *session) applyServerCapabilitiesCaps(nid protocol.NetworkID, caps *serverCapabilities) {
	if s.m.setNetworkCapabilities(nid, caps) {
		s.refreshVLANRelay(nid)
		s.m.emitVLAN(nid)
	}
}

// handleVLANStateEvent 应用 EVENT_VLAN_STATE（全量快照；仅当前连接 + 已附加网络 + 服务端支持 VLAN）。
func (s *session) handleVLANStateEvent(from *controlConn, ev protocol.VLANStateEvent) {
	if from == nil || !s.isCurrentConn(from) || !s.isAttached(ev.NetworkID) {
		return
	}
	state := protocol.VLANState(ev)
	if err := state.Validate(); err != nil {
		return
	}
	ot, oid := s.vlanOwner()
	if !s.m.applyVLANSnapshot(ot, oid, state) {
		return
	}
	s.refreshVLANRelay(state.NetworkID)
	s.m.emitVLAN(state.NetworkID)
}

// handleVLANResponse 在读循环内（响应交付请求协程前）应用 VLAN 成功响应 data 的全量快照。
// 与 handleVLANStateEvent 共用同一到达顺序，因此“响应 ↔ 事件”交叉时总是最后到达者生效。
func (s *session) handleVLANResponse(from *controlConn, reqType protocol.MessageType, resp *protocol.Response) {
	_ = reqType
	if from == nil || !s.isCurrentConn(from) || resp == nil || !resp.OK {
		return
	}
	var state protocol.VLANState
	if err := resp.DecodeData(&state); err != nil {
		return
	}
	if state.NetworkID.IsZero() || !s.isAttached(state.NetworkID) {
		return
	}
	if err := state.Validate(); err != nil {
		return
	}
	ot, oid := s.vlanOwner()
	if !s.m.applyVLANSnapshot(ot, oid, state) {
		return
	}
	s.refreshVLANRelay(state.NetworkID)
	s.m.emitVLAN(state.NetworkID)
}

// syncVLANFromConn 在当前连接上发送 VLAN_ROOM_LIST 取得并应用初始/刷新快照（读循环钩子按到达顺序应用）。
//   - 服务端不支持 VLAN（HELLO 未通告）→ 不发请求，返回 nil；
//   - 响应为 UNSUPPORTED_MESSAGE/VLAN_UNSUPPORTED → 标记不支持并返回 nil（不当作致命错误）；
//   - 暂时性失败（超时/限流/内部/繁忙/传输错误且连接仍存活）按 attempts 重试；
//   - 成功但快照未被读循环应用（非法/网络未附加）→ PROTOCOL_ERROR。
func (s *session) syncVLANFromConn(ctx context.Context, cc *controlConn, nid protocol.NetworkID, attempts int) error {
	if attempts < 1 {
		attempts = 1
	}
	if ctx == nil {
		ctx = s.ctx
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if s.isStopped() {
			if lastErr != nil {
				return lastErr
			}
			return context.Canceled
		}
		if ctx.Err() != nil {
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		}
		if cc == nil || s.currentConn() != cc || cc.isClosed() {
			if lastErr != nil {
				return lastErr
			}
			return newError(ErrCodeConnectionLost, "同步 VLAN 状态时连接已关闭", false)
		}
		caps := cc.serverCapabilities()
		if caps == nil || !caps.vlanSupported {
			return nil
		}
		seqBefore := s.m.vlanApplySeqFor(nid)
		cctx, cancel := context.WithTimeout(ctx, s.m.opts.RequestTimeout)
		resp, err := cc.call(cctx, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: nid})
		cancel()
		if err == nil {
			var st protocol.VLANState
			if derr := resp.DecodeData(&st); derr != nil {
				var apiErr *protocol.APIError
				if errors.As(derr, &apiErr) {
					err = apiErr
				} else {
					return newError(ErrCodeProtocolError, "服务端 VLAN 快照响应格式非法："+shortDetail(derr.Error()), true)
				}
			}
		}
		if err != nil {
			lastErr = err
			if ce := vlanError(err, nil); ce != nil && ce.Code == ErrCodeVLANUnsupported {
				s.markVLANUnsupported(nid)
				return nil
			}
			if s.isStopped() || ctx.Err() != nil || cc.isClosed() || s.currentConn() != cc || !inviteSyncRetryable(err) {
				return err
			}
			if attempt+1 < attempts {
				if !sleepCtx(ctx, inviteSyncRetryDelay(attempt)) {
					return err
				}
				continue
			}
			return err
		}
		if s.currentConn() != cc {
			return newError(ErrCodeConnectionLost, "同步 VLAN 状态时连接已更换", false)
		}
		if s.m.vlanApplySeqFor(nid) == seqBefore {
			if st, ok := s.m.VLANStatus(nid.String()); ok && !st.Supported {
				return nil // 并发期间能力已变为不支持（QueryCapabilities/UNSUPPORTED 响应）
			}
			return newError(ErrCodeProtocolError, "服务端返回的 VLAN 快照未生效（格式非法或网络未附加）", true)
		}
		return nil
	}
	return lastErr
}

// beginVLANInitialSync 在绑定网络后同步拉取初始 VLAN 全量快照（VLAN_ROOM_LIST）：
// 先同步尝试（通常一个 RTT，完成后再标记 onNetworkOnline），暂时性失败转后台退避重试直到成功/不支持/连接关闭。
func (s *session) beginVLANInitialSync(cc *controlConn, nid protocol.NetworkID) {
	if s.isStopped() || cc == nil || s.currentConn() != cc {
		return
	}
	caps := cc.serverCapabilities()
	if caps == nil || !caps.vlanSupported {
		return
	}
	err := s.syncVLANFromConn(s.ctx, cc, nid, 2)
	if err == nil || s.isStopped() || s.currentConn() != cc || cc.isClosed() {
		return
	}
	if !inviteSyncRetryable(err) {
		return // 不可重试（协议错误/权限/参数等）：不后台空转
	}
	go s.retryVLANSync(cc, nid)
}

// retryVLANSync 是初始 VLAN 同步暂时失败后的后台退避重试（每次重试都重新走 VLAN_ROOM_LIST 与到达顺序应用）。
func (s *session) retryVLANSync(cc *controlConn, nid protocol.NetworkID) {
	delay := 100 * time.Millisecond
	for {
		timer := time.NewTimer(delay)
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return
		case <-cc.closed:
			timer.Stop()
			return
		case <-timer.C:
		}
		if s.isStopped() || s.currentConn() != cc || cc.isClosed() || !s.isAttached(nid) {
			return
		}
		if st, ok := s.m.VLANStatus(nid.String()); !ok || st.Synced || !st.Supported {
			return
		}
		err := s.syncVLANFromConn(s.ctx, cc, nid, 1)
		if err == nil {
			return
		}
		if !inviteSyncRetryable(err) || s.isStopped() || cc.isClosed() || s.currentConn() != cc || !s.isAttached(nid) {
			return
		}
		if delay < 2*time.Second {
			delay *= 2
			if delay > 2*time.Second {
				delay = 2 * time.Second
			}
		}
	}
}

// vlanError 把 VLAN/扩展操作错误归一化为 *Error：
//   - 上下文取消/超时 → CANCELED / TIMEOUT；
//   - UNSUPPORTED_MESSAGE（旧服务端）或 VLAN_UNSUPPORTED → VLAN_UNSUPPORTED（可识别、非致命）；
//   - 其余沿用 toClientError（协议 API 错误码保持原样）。
func vlanError(err error, ctx context.Context) *Error {
	if err == nil {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return newError(ErrCodeTimeout, "操作超时", false)
		}
		return newError(ErrCodeCanceled, "操作已取消", false)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return newError(ErrCodeTimeout, "操作超时", false)
	}
	if errors.Is(err, context.Canceled) {
		return newError(ErrCodeCanceled, "操作已取消", false)
	}
	ce := toClientError(err)
	if ce == nil {
		return nil
	}
	if ce.Code == protocol.CodeUnsupportedMessage || ce.Code == protocol.CodeVLANUnsupported {
		return &Error{Code: ErrCodeVLANUnsupported, Message: apiErrorText(ErrCodeVLANUnsupported), Terminal: false, Err: ce.Err}
	}
	return ce
}
