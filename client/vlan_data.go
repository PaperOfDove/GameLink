package client

import (
	"fmt"
	"net/netip"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是 VLAN 覆盖层 IPv4 数据通道（v0.2.5）：复用现有已认证 GameLink QUIC 连接的 DATAGRAM 帧
// （应用层载荷第 1 字节 kind=2 与 UDP 中继 kind=1 分用），不新建连接/流/端口，不改变既有 TCP/UDP
// 端口映射数据面、加密、认证或限流语义。
//
// 发送：SendVLANPacket(networkID, completeIPv4Packet) → 校验（ParseIPv4Packet、源地址 == 当前租约 IP、
// 长度 ≤ 服务端通告 max_packet_size）→ 以当前租约/房间/网络构造 VLANHeader → protocol.FragmentVLAN
// 按 min(1200, 服务端通告 max_datagram_size, limits.max_datagram_size) 分片 → 逐片 SendDatagram（非阻塞、
// UDP 语义不重传）。无有效租约/未同步/不支持/已断开时拒绝发送且不排队到重连后。
//
// 接收：relayConn.handleDatagram 按 kind 分用 → kind=2 交 handleVLANDatagram：仅当前连接的活动租约代次、
// 仅本网络/房间、源必须在房间子网内且不是本机、不能是网络/广播地址 → VLANReassembler（按连接隔离、有界）
// 重组 → ParseIPv4Packet + 源 == 外层 src_ip + 目的只能为本机单播/子网广播/受限广播/224/4 组播 →
// 以代次标记入队（有界 FIFO，非阻塞）；独立 dispatcher goroutine 串行调用 SetVLANPacketHandler 回调，
// 交付前再次确认代次仍活动（旧连接/旧租约排队的包不会写入新会话）。

// VLANPacket 是交付给回调的完整 IPv4 覆盖层包（已被重组/校验/过滤）。
// Packet 为本回调独占的完整 IPv4 包字节（可直接交给 helper/写入 TUN）；回调在 dispatcher goroutine 中串行执行，
// 不得在回调内同步调用 Manager.Close（会等待自身退出）——应异步关闭或仅处理数据。
type VLANPacket struct {
	NetworkID string `json:"network_id"`
	RoomID    string `json:"room_id"`
	SrcIP     string `json:"src_ip"` // 内层 IPv4 源地址（房间内其他成员）
	DstIP     string `json:"dst_ip"` // 本机租约单播 / 子网广播 / 255.255.255.255 / 224/4 组播
	Packet    []byte `json:"packet"` // 完整 IPv4 包（长度 20..1500）

	networkID protocol.NetworkID
	gen       uint64
}

// VLANDataStats 是单个网络自运行以来的覆盖层数据通道计数（诊断用；Close 后仍可读）。
type VLANDataStats struct {
	PacketsSent     uint64 `json:"packets_sent"`     // 通过校验并进入分片发送流程的完整 IPv4 包
	DatagramsSent   uint64 `json:"datagrams_sent"`   // SendDatagram 成功的分片数
	SendDropped     uint64 `json:"send_dropped"`     // 发送时连接关闭/QUIC DATAGRAM 入队失败而被丢弃的分片数
	SendRejected    uint64 `json:"send_rejected"`    // SendVLANPacket 被拒绝次数（未连接/未同步/无租约/非 IPv4/源不符/超限等）
	PacketsReceived uint64 `json:"packets_received"` // 通过全部校验并成功入队交付回调的完整 IPv4 包
	ReceiveDropped  uint64 `json:"receive_dropped"`  // 无效数据报/重组失败/来源或目的过滤/旧代次被丢弃的计数（按数据报或完整包）
	QueueDropped    uint64 `json:"queue_dropped"`    // 回调队列满或未注册回调而丢弃的完整 IPv4 包（非阻塞背压）
}

type vlanStatKind int

const (
	vlanStatPacketsSent vlanStatKind = iota
	vlanStatDatagramsSent
	vlanStatSendDropped
	vlanStatSendRejected
	vlanStatPacketsReceived
	vlanStatReceiveDropped
	vlanStatQueueDropped
)

// addVLANStat 累加某网络的 VLAN 数据面计数（不分配/不改快照）。
func (m *Manager) addVLANStat(nid protocol.NetworkID, kind vlanStatKind, n uint64) {
	if n == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	rt := m.runtime[nid]
	if rt == nil {
		return
	}
	switch kind {
	case vlanStatPacketsSent:
		rt.vlanStats.PacketsSent += n
	case vlanStatDatagramsSent:
		rt.vlanStats.DatagramsSent += n
	case vlanStatSendDropped:
		rt.vlanStats.SendDropped += n
	case vlanStatSendRejected:
		rt.vlanStats.SendRejected += n
	case vlanStatPacketsReceived:
		rt.vlanStats.PacketsReceived += n
	case vlanStatReceiveDropped:
		rt.vlanStats.ReceiveDropped += n
	case vlanStatQueueDropped:
		rt.vlanStats.QueueDropped += n
	}
}

// VLANDataStats 返回指定网络的 VLAN 覆盖层数据通道计数（只读；Close 后仍可调用）。
// 第二项为 false 表示网络 ID 非法或不存在。
func (m *Manager) VLANDataStats(networkID string) (VLANDataStats, bool) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return VLANDataStats{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.networkIndexLocked(nid) < 0 {
		return VLANDataStats{}, false
	}
	rt := m.runtime[nid]
	if rt == nil {
		return VLANDataStats{}, true
	}
	return rt.vlanStats, true
}

// SetVLANPacketHandler 注册（或清除，传 nil）VLAN 覆盖层接收回调：
//   - 回调在 Manager 内部的独立 dispatcher goroutine 中**串行 FIFO** 调用（一次只执行一个回调），
//     因此同一连接/租约代次内交付顺序与重组完成顺序一致；
//   - QUIC 接收循环只做非阻塞入队（容量 Options.VLANReceiveQueue，默认 256 个完整 IPv4 包）：队列满时丢弃
//     新包并计入 QueueDropped（Drop-New 背压，已入队包顺序不变）；未注册回调时同样丢弃并计数；
//   - 断线/重连/租约变化/降为访客后，旧连接或旧租约代次已入队的包在交付前被跳过（不会混入新会话）；
//   - Close 后不再调用回调（正在执行的回调无法中断），返回 CLOSED。
func (m *Manager) SetVLANPacketHandler(h func(VLANPacket)) error {
	if m.isClosed() {
		return m.closedErr()
	}
	m.vlanHandlerMu.Lock()
	m.vlanHandler = h
	m.vlanHandlerMu.Unlock()
	return nil
}

// enqueueVLANPacket 非阻塞入队一个已通过校验的完整 IPv4 包（绝不阻塞 QUIC 接收循环）。
func (m *Manager) enqueueVLANPacket(vp VLANPacket) {
	m.vlanHandlerMu.RLock()
	h := m.vlanHandler
	m.vlanHandlerMu.RUnlock()
	if h == nil {
		m.addVLANStat(vp.networkID, vlanStatQueueDropped, 1)
		return
	}
	select {
	case <-m.vlanStopCh:
		m.addVLANStat(vp.networkID, vlanStatQueueDropped, 1)
		return
	default:
	}
	select {
	case m.vlanQueue <- vp:
		m.addVLANStat(vp.networkID, vlanStatPacketsReceived, 1)
	case <-m.vlanStopCh:
		m.addVLANStat(vp.networkID, vlanStatQueueDropped, 1)
	default:
		// 队列满：丢弃新包（Drop-New），保留已入队包的 FIFO 顺序。
		m.addVLANStat(vp.networkID, vlanStatQueueDropped, 1)
	}
}

// vlanPacketStillActive 报告入队包的活动代次是否仍与当前状态一致（旧连接/旧租约/已停止/已关闭 → false）。
func (m *Manager) vlanPacketStillActive(vp VLANPacket) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	rt := m.runtime[vp.networkID]
	if rt == nil {
		return false
	}
	return rt.vlanActiveGen != 0 && rt.vlanActiveGen == vp.gen
}

// vlanDispatchLoop 是唯一的 VLAN 回调 dispatcher：串行 FIFO 调用用户回调；Close 后退出且不再调用。
func (m *Manager) vlanDispatchLoop() {
	for {
		select {
		case <-m.vlanStopCh:
			return
		case vp := <-m.vlanQueue:
			select {
			case <-m.vlanStopCh:
				return
			default:
			}
			if !m.vlanPacketStillActive(vp) {
				continue
			}
			m.vlanHandlerMu.RLock()
			h := m.vlanHandler
			m.vlanHandlerMu.RUnlock()
			if h == nil {
				m.addVLANStat(vp.networkID, vlanStatQueueDropped, 1)
				continue
			}
			h(vp)
		}
	}
}

// currentRelay 返回当前连接的 relay（无则 nil）。
func (s *session) currentRelay() *relayConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.relay
}

// SendVLANPacket 把完整 IPv4 覆盖层包经现有 GameLink QUIC 会话发送到当前所在 VLAN 房间（按契约分片）。
//
// 发送前置条件（任一不满足即返回 *Error 且丢弃本包，不排队到重连后）：
//   - 网络存在且当前连接已认证/已绑定（否则 NOT_CONNECTED/NETWORK_NOT_FOUND）；
//   - 服务端支持 VLAN（否则 VLAN_UNSUPPORTED）；
//   - 当前连接已完成 VLAN 同步且自身持有有效租约、角色非访客（否则 VLAN_NOT_JOINED/FORBIDDEN）；
//   - 合法 IPv4 包（ParseIPv4Packet）、长度 ≤ min(1500, 服务端通告 max_packet_size)、源地址 == 租约 IP。
//
// 分片大小 = min(1200, 服务端通告 max_datagram_size, limits.max_datagram_size)，分片数 ≤ 服务端通告 max_fragments
// 且 ≤4；每个完整 IPv4 包分配递增 msg_id，全部分片共用；SendDatagram 失败/连接关闭按 DATAGRAM 不可靠语义丢弃
// 并计入 VLANDataStats.SendDropped（不阻塞控制流、不重传）。返回 nil 表示已按序交给 QUIC DATAGRAM 发送。
func (m *Manager) SendVLANPacket(networkID string, ipPacket []byte) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if m.isClosed() {
		return m.closedErr()
	}
	reject := func(code, msg string) *Error {
		m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(code, msg, false)
	}
	m.mu.Lock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	rt := m.runtime[nid]
	var code, msg string
	maxPkt := protocol.MaxVLANIPv4PacketSize
	leaseIP := ""
	switch {
	case rt == nil || !rt.connected:
		code, msg = ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected)
	case !rt.vlanCapKnown || !rt.vlanSupported || rt.vlanCap == nil:
		code, msg = ErrCodeVLANUnsupported, apiErrorText(ErrCodeVLANUnsupported)
	case !rt.vlanSynced:
		code, msg = ErrCodeNotConnected, "VLAN 状态尚未同步完成，暂时不能发送覆盖层数据"
	case rt.vlanActiveGen == 0 || rt.vlanMyLease == nil:
		if !protocol.CanJoinVLAN(m.actorRoleLocked(&m.cfg.Networks[idx])) {
			code, msg = protocol.CodeForbidden, "当前角色无权发送 VLAN 覆盖层数据（访客仅可查看房间列表）"
		} else {
			code, msg = protocol.CodeVLANNotJoined, "当前未加入任何 VLAN 房间或没有有效租约，无法发送覆盖层数据"
		}
	default:
		maxPkt = clampInt(rt.vlanCap.MaxPacketSize, protocol.MinVLANIPv4PacketSize, protocol.MaxVLANIPv4PacketSize)
		leaseIP = rt.vlanMyLease.IP
	}
	m.mu.Unlock()
	if code != "" {
		return reject(code, msg)
	}
	if len(ipPacket) > maxPkt {
		return reject(ErrCodeInvalidArgument, fmt.Sprintf("IPv4 包长度 %d 超过可发送上限 max_packet_size=%d", len(ipPacket), maxPkt))
	}
	info, perr := protocol.ParseIPv4Packet(ipPacket)
	if perr != nil {
		return reject(ErrCodeInvalidArgument, "覆盖层只接受合法 IPv4 包："+shortDetail(perr.Error()))
	}
	if info.Src.String() != leaseIP {
		return reject(ErrCodeInvalidArgument, "覆盖层 IPv4 源地址必须等于当前租约 IP "+leaseIP)
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return reject(ce.Code, ce.Message)
	}
	relay := s.currentRelay()
	if relay == nil {
		return reject(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected))
	}
	if serr := relay.sendVLANPacket(ipPacket, info); serr != nil {
		return serr
	}
	return nil
}

// setVLANLease 更新本连接的活动 VLAN 租约（nil=停用）；租约身份/代次变化时丢弃旧重组缓冲并重置 msg_id 起点。
// nid 用于区分“仅清除属于该网络的旧活动租约”（房主会话可绑定多网络，但同一参与者全局只有一个租约）。
// 返回是否已生效：relay 已关闭时不做任何改动并返回 false（调用方据此不发布 Active 代次，LN-R025-03）。
// 只触碰 relay 自身状态（受 r.mu 保护），不回调 Manager，可在 Manager 状态锁内调用（锁序 m.mu → r.mu）。
func (r *relayConn) setVLANLease(nid protocol.NetworkID, a *vlanActiveLease) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	cur := r.vlanActive
	if a == nil {
		if cur != nil && cur.NetworkID == nid {
			r.vlanActive = nil
			r.vlanReasm = nil
		}
		return true
	}
	if cur != nil && cur.sameIdentity(a) {
		// 同一租约身份/代次但协商限额等字段变化（例如 CAPABILITY_QUERY 刷新）：只更新上下文，不丢弃重组缓冲。
		if *cur != *a {
			r.vlanActive = a
		}
		return true
	}
	r.vlanActive = a
	r.vlanReasm = protocol.NewVLANReassembler(protocol.VLANReassemblerOptions{})
	// msg_id 随机起点：重连/租约变化后不会与对端尚未过期的同 src_ip 旧重组条目碰撞。
	r.vlanMsgID = randUint32NonZero(nil)
	return true
}

// sendVLANPacket 在 relay 的活动租约下把完整 IPv4 包分片并经 QUIC DATAGRAM 发送（非阻塞、UDP 语义）。
func (r *relayConn) sendVLANPacket(ipPacket []byte, info protocol.IPv4PacketInfo) *Error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	a := r.vlanActive
	if a == nil {
		r.mu.Unlock()
		return newError(protocol.CodeVLANNotJoined, "当前没有有效的 VLAN 租约，无法发送覆盖层数据", true)
	}
	active := *a
	nid := active.NetworkID
	if len(ipPacket) > active.MaxPacketSize {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(ErrCodeInvalidArgument, fmt.Sprintf("IPv4 包长度 %d 超过服务端通告的 max_packet_size=%d", len(ipPacket), active.MaxPacketSize), true)
	}
	if info.Src.As4() != active.LeaseIP {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(ErrCodeInvalidArgument, "覆盖层 IPv4 源地址必须等于当前租约 IP "+netip.AddrFrom4(active.LeaseIP).String(), true)
	}
	chunk := active.MaxDatagramSize - protocol.VLANHeaderSize
	if chunk <= 0 {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(ErrCodeInvalidArgument, "服务端通告的 max_datagram_size 非法，无法分片", true)
	}
	count := (len(ipPacket) + chunk - 1) / chunk
	if count > active.MaxFragments || count > protocol.MaxVLANFragmentCount {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(ErrCodeInvalidArgument, fmt.Sprintf("IPv4 包需要 %d 个分片，超过服务端通告的 max_fragments=%d", count, active.MaxFragments), true)
	}
	msgID := r.vlanMsgID
	r.vlanMsgID++
	r.mu.Unlock()

	cc := r.cc
	if cc == nil || cc.conn == nil {
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), false)
	}
	pkts, ferr := protocol.FragmentVLAN(protocol.VLANHeader{
		MsgID:     msgID,
		SrcIP:     active.LeaseIP,
		RoomID:    active.RoomID,
		NetworkID: active.NetworkID,
	}, ipPacket, active.MaxDatagramSize)
	if ferr != nil {
		r.s.m.addVLANStat(nid, vlanStatSendRejected, 1)
		return wrapError(ErrCodeInvalidArgument, "覆盖层 IPv4 包分片失败："+shortDetail(ferr.Error()), true, ferr)
	}
	r.s.m.addVLANStat(nid, vlanStatPacketsSent, 1)
	for i, pkt := range pkts {
		if r.isClosed() || cc.isClosed() {
			r.s.m.addVLANStat(nid, vlanStatSendDropped, uint64(len(pkts)-i))
			return nil
		}
		if serr := cc.conn.SendDatagram(pkt); serr != nil {
			// 过大/队列满/连接关闭：丢弃本片及余下分片（DATAGRAM 不可靠，不重传、不阻塞控制流）。
			r.s.m.addVLANStat(nid, vlanStatSendDropped, uint64(len(pkts)-i))
			return nil
		}
		r.s.m.addVLANStat(nid, vlanStatDatagramsSent, 1)
	}
	return nil
}

// vlanSourceAllowed 校验接收到的外层 src_ip：必须是本房间子网内的可用主机地址、不是本机租约 IP、
// 不能是网络地址或子网广播地址（组播/受限广播不在 RFC1918 子网内，自然被拒绝）。
func vlanSourceAllowed(src [4]byte, a *vlanActiveLease) bool {
	if src == a.LeaseIP {
		return false
	}
	addr := netip.AddrFrom4(src)
	if !a.Subnet.Contains(addr) {
		return false
	}
	if addr == a.NetworkAddr || addr == a.BroadcastAddr {
		return false
	}
	return true
}

// vlanDestinationAllowed 按契约 §10.5 校验内层目的地址：仅本机租约 IP（单播）、房间子网广播、
// 受限广播 255.255.255.255、IPv4 组播 224.0.0.0/4 可交付；网络地址/子网外/保留地址一律丢弃。
func vlanDestinationAllowed(dst netip.Addr, a *vlanActiveLease) bool {
	if dst == netip.AddrFrom4(a.LeaseIP) {
		return true
	}
	if dst == a.BroadcastAddr {
		return true
	}
	if dst == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return true
	}
	if dst.IsMulticast() {
		return true
	}
	return false
}

// handleVLANDatagram 处理服务端下发的 kind=2 QUIC DATAGRAM（在当前连接的活动租约代次内重组/过滤/交付）。
// 所有违规静默丢弃（计入 ReceiveDropped），不关闭连接、不阻塞接收循环。
func (r *relayConn) handleVLANDatagram(data []byte) {
	now := time.Now()
	r.mu.Lock()
	if r.closed || r.vlanActive == nil || r.vlanReasm == nil {
		r.mu.Unlock()
		return
	}
	a := *r.vlanActive
	reasm := r.vlanReasm
	nid := a.NetworkID
	if len(data) > a.MaxDatagramSize {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatReceiveDropped, 1)
		return
	}
	h, _, derr := protocol.DecodeVLANDatagram(data)
	if derr != nil || h.NetworkID != a.NetworkID || h.RoomID != a.RoomID || !vlanSourceAllowed(h.SrcIP, &a) {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatReceiveDropped, 1)
		return
	}
	pkt, complete, aerr := reasm.Add(data, now)
	if aerr != nil {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatReceiveDropped, 1)
		return
	}
	if !complete {
		r.mu.Unlock()
		return
	}
	info, perr := protocol.ParseIPv4Packet(pkt)
	if perr != nil || info.Src.As4() != h.SrcIP || !vlanDestinationAllowed(info.Dst, &a) {
		r.mu.Unlock()
		r.s.m.addVLANStat(nid, vlanStatReceiveDropped, 1)
		return
	}
	vp := VLANPacket{
		NetworkID: nid.String(),
		RoomID:    a.RoomID.String(),
		SrcIP:     info.Src.String(),
		DstIP:     info.Dst.String(),
		Packet:    pkt,
		networkID: nid,
		gen:       a.Gen,
	}
	r.mu.Unlock()
	r.s.m.enqueueVLANPacket(vp)
}
