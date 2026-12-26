package server

import (
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件实现 VLAN 覆盖层数据面（QUIC DATAGRAM kind=2）：
//
//	客户端分片 → [DecodeVLANDatagram] → 会话绑定/房间/租约/外层 src_ip 校验 → 每连接有界重组器
//	→ [ParseIPv4Packet + 内层 src_ip == 租约 + 长度 ≤ max_packet_size] → 每连接/每房间令牌桶
//	→ 房间内转发分类（单播按目的租约；子网/受限广播与 224/4 组播仅同房间其他在线持租约者）
//	→ 按服务端通告 max_datagram_size 为每个目标重新分片 → 每目标有界出站队列（非阻塞，队列满仅丢该目标）。
//
// 任何违规/越界/伪造/未加入/跨房间/子网外单播都静默丢弃（不关闭连接、不记录负载）。
// 转发保持 TTL/首部/负载字节原样；绝不把包交给服务端主机网络栈或转发到其他房间/网络/互联网。

// vlanLeaseConnLocked 返回该租约持有者当前绑定在本网络的在线会话；离线、已解绑、角色不允许、
// 正在关闭或就是发送者自身时返回 nil。调用方持有 Server.mu。
func (s *Server) vlanLeaseConnLocked(n *network, lease *protocol.VLANLease, sender *conn) *conn {
	if lease == nil {
		return nil
	}
	var target *conn
	switch lease.OwnerType {
	case protocol.OwnerTypeHost:
		t := n.host
		if t == nil || t == sender || t.detached || !t.authenticated || t.isClosing() {
			return nil
		}
		if t.kind != sessHost || t.hostNets[n.id] != n {
			return nil
		}
		target = t
	case protocol.OwnerTypeMember:
		rec := n.members[lease.OwnerID]
		if rec == nil || rec.conn == nil || rec.conn == sender || !protocol.CanJoinVLAN(rec.role) {
			return nil
		}
		t := rec.conn
		if t.detached || !t.authenticated || t.isClosing() {
			return nil
		}
		if t.kind != sessMember || t.memberNet != n || t.memberID != rec.id {
			return nil
		}
		target = t
	default:
		return nil
	}
	return target
}

// handleVLANDatagram 处理一个 kind=2 的 QUIC DATAGRAM 应用载荷（VLAN 覆盖层分片）。
// 解析/校验/重组/转发决策在 Server.mu 内串行完成；实际入队每个目标的出站队列在锁外进行。
func (s *Server) handleVLANDatagram(c *conn, pkt []byte) {
	vlan := s.vlan
	if len(pkt) < protocol.VLANHeaderSize || len(pkt) > vlan.MaxDatagramSize || len(pkt) > s.limits.MaxDatagramSize {
		return
	}
	h, _, err := protocol.DecodeVLANDatagram(pkt)
	if err != nil {
		return
	}
	if int(h.FragCount) > vlan.MaxFragments {
		return
	}
	targets, frags := s.routeVLANDatagram(c, pkt, h, time.Now())
	if len(targets) == 0 || len(frags) == 0 {
		return
	}
	for _, t := range targets {
		// 非阻塞入队：仅丢弃该目标的本次包；不影响发送者、其他目标或控制流。
		select {
		case t.vlanOut <- frags:
		default:
		}
	}
}

// routeVLANDatagram 在 Server.mu 内完成发送方的全部校验、重组、IPv4 校验、限速与转发目标选择；
// 返回目标连接列表与对每个目标相同的重分片数据报（保留 msg_id/src_ip/room_id/network_id）。
func (s *Server) routeVLANDatagram(c *conn, pkt []byte, h protocol.VLANHeader, now time.Time) ([]*conn, [][]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vlan := s.vlan
	if c.detached || c.isClosing() || !c.authenticated || c.kind == sessNone {
		return nil, nil
	}
	// 会话绑定 + 发送者身份（房主 → host/零 owner_id；成员 → member/member_id）。
	var n *network
	var role protocol.Role
	ownerType := protocol.OwnerTypeHost
	var ownerID protocol.MemberID
	switch c.kind {
	case sessHost:
		n = c.hostNets[h.NetworkID]
		if n == nil || n.deleted || n.host != c {
			return nil, nil
		}
		role = protocol.RoleHost
	case sessMember:
		n = c.memberNet
		if n == nil || n.deleted || n.id != h.NetworkID {
			return nil, nil
		}
		rec := n.members[c.memberID]
		if rec == nil || rec.conn != c {
			return nil, nil
		}
		role = rec.role
		ownerType = protocol.OwnerTypeMember
		ownerID = c.memberID
	default:
		return nil, nil
	}
	if !protocol.CanJoinVLAN(role) {
		return nil, nil // 访客不得收发 VLAN 数据
	}
	rs := n.vlanRooms[h.RoomID]
	if rs == nil {
		return nil, nil
	}
	ownerKey := vlanOwnerKey(ownerType, ownerID)
	lease := rs.owners[ownerKey]
	if lease == nil {
		return nil, nil // 发送者当前未持有该房间租约
	}
	leaseIP, ok := protocol.ParseVLANIPv4(lease.IP)
	if !ok || leaseIP.As4() != h.SrcIP {
		return nil, nil // 外层 src_ip 必须等于发送者租约 IP
	}
	if c.vlanReasm == nil {
		return nil, nil
	}
	// 每连接有界重组：键 (network_id, room_id, src_ip, msg_id)；单个发送者无法占满其他成员的容量。
	packet, complete, rerr := c.vlanReasm.Add(pkt, now)
	if rerr != nil || !complete {
		return nil, nil
	}
	info, perr := protocol.ParseIPv4Packet(packet)
	if perr != nil {
		return nil, nil
	}
	if info.TotalLength > vlan.MaxPacketSize {
		return nil, nil
	}
	if info.Src.As4() != h.SrcIP {
		return nil, nil // 内层 IPv4 源必须等于外层 src_ip（防伪造源）
	}
	// 重组期间租约可能被释放/变更：导出前再次确认同一租约仍为发送者当前租约且 IP 未变。
	cur := rs.owners[ownerKey]
	if cur == nil || cur.IP != leaseIP.String() || cur != lease {
		return nil, nil
	}
	// 速率限制：按完整 IPv4 包计（包数与字节数；连接级 + 房间级；burst = rate；超限静默丢弃）。
	if !c.vlanPktBucket.allow() || !rs.pktBucket.allow() {
		return nil, nil
	}
	size := float64(len(packet))
	if !c.vlanByteBucket.allowN(size) || !rs.byteBucket.allowN(size) {
		return nil, nil
	}
	// 目的分类与转发目标（仅本房间；目标必须在当前在线且仍持该租约）。
	var targets []*conn
	switch rs.plan.ClassifyDestination(info.Dst) {
	case protocol.VLANDestUnicast:
		dst := rs.leases[info.Dst.String()]
		if dst == nil || dst == cur {
			return nil, nil // 无该 IP 租约 / 离线 / 发送者自己 → 丢弃（无出口网关）
		}
		t := s.vlanLeaseConnLocked(n, dst, c)
		if t == nil {
			return nil, nil
		}
		targets = append(targets, t)
	case protocol.VLANDestSubnetBroadcast, protocol.VLANDestLimitedBroadcast, protocol.VLANDestMulticast:
		for _, l := range rs.leases {
			if l == cur {
				continue // 不回发送者
			}
			if t := s.vlanLeaseConnLocked(n, l, c); t != nil {
				targets = append(targets, t)
			}
		}
	default:
		return nil, nil // 子网外单播/网络地址/保留地址等：丢弃（无网关/NAT/ICMP 代答）
	}
	if len(targets) == 0 {
		return nil, nil
	}
	outHeader := protocol.VLANHeader{
		MsgID:     h.MsgID,
		SrcIP:     h.SrcIP,
		RoomID:    h.RoomID,
		NetworkID: h.NetworkID,
	}
	frags, ferr := protocol.FragmentVLAN(outHeader, packet, vlan.MaxDatagramSize)
	if ferr != nil {
		return nil, nil
	}
	return targets, frags
}

// vlanDatagramLoop 是每连接的 VLAN 出站发送协程：串行消费本连接的出站批次队列并把每个重分片
// 交给 quic-go（SendDatagram 在内部队列满时阻塞；此处独立于接收/控制协程，单个慢目标不会阻塞
// 发送者的 datagram 接收循环或其他目标）。连接关闭后立即退出。
func (c *conn) vlanDatagramLoop() {
	defer close(c.vlanDone)
	ctx := c.qc.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case batch := <-c.vlanOut:
			for _, frag := range batch {
				if err := c.qc.SendDatagram(frag); err != nil {
					break // 本目标本次包剩余分片丢弃；接收端因缺片不完整而整包丢弃
				}
			}
		}
	}
}
