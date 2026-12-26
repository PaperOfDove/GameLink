package server

import (
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// requesterFlowKey 是请求者侧 flow 映射键：(请求者连接内唯一的) flow_id + service_id + network_id。
type requesterFlowKey struct {
	networkID protocol.NetworkID
	serviceID protocol.ServiceID
	flowID    uint32
}

// route 是一条 UDP 中继路由：把某个请求者 flow 映射到所有者连接内唯一的 route_id。
// 全部字段由 Server.mu 保护；lastActivity 使用服务端时钟（Options.Now）判断空闲。
// 发送连接 == 隧道所有者 → 所有者回复路径（flow_id 即 route_id）；否则为请求者路径。
type route struct {
	owner           *conn
	requester       *conn
	routeID         uint32 // 服务端分配，写入发往所有者连接的数据报 flow_id 字段
	requesterFlowID uint32 // 请求者原始 flow_id，回程改写回该值
	serviceID       protocol.ServiceID
	networkID       protocol.NetworkID
	net             *network
	requesterKey    requesterFlowKey
	lastActivity    time.Time
}

// removeRouteLocked 从全局、网络与双方连接的索引中删除一条路由（幂等）。
func (s *Server) removeRouteLocked(rt *route) {
	if rt == nil {
		return
	}
	delete(s.routes, rt)
	if rt.net != nil {
		delete(rt.net.routes, rt)
	}
	if rt.owner != nil {
		if cur := rt.owner.ownerRoutes[rt.routeID]; cur == rt {
			delete(rt.owner.ownerRoutes, rt.routeID)
		}
	}
	if rt.requester != nil {
		if cur := rt.requester.requesterRoutes[rt.requesterKey]; cur == rt {
			delete(rt.requester.requesterRoutes, rt.requesterKey)
		}
	}
}

// allocRouteIDLocked 为所有者连接分配一个在该连接内活动路由唯一且非零的 route_id。
func (s *Server) allocRouteIDLocked(owner *conn) (uint32, bool) {
	for i := 0; i < 1<<20; i++ {
		owner.nextRouteID++
		if owner.nextRouteID == 0 {
			owner.nextRouteID++
		}
		if _, used := owner.ownerRoutes[owner.nextRouteID]; !used {
			return owner.nextRouteID, true
		}
	}
	return 0, false
}

// connBoundLocked 报告连接当前是否仍绑定网络 n（成员须为当前在线绑定；房主须仍持有该网络）。
func (s *Server) connBoundLocked(c *conn, n *network) bool {
	if c == nil || c.detached || c.kind == sessNone {
		return false
	}
	switch c.kind {
	case sessHost:
		return c.hostNets[n.id] == n && n.host == c
	case sessMember:
		if c.memberNet != n {
			return false
		}
		rec := n.members[c.memberID]
		return rec != nil && rec.conn == c
	}
	return false
}

// ownerBindingConsistentLocked 报告 owner 仍是隧道 t 在当前网络 n 的所有者绑定。
func (s *Server) ownerBindingConsistentLocked(n *network, t *protocol.Tunnel, owner *conn) bool {
	if t.OwnerType == protocol.OwnerTypeHost {
		return owner.kind == sessHost && n.host == owner && owner.hostNets[n.id] == n
	}
	rec := n.members[t.OwnerID]
	return rec != nil && rec.conn == owner && owner.kind == sessMember && owner.memberNet == n && owner.memberID == t.OwnerID
}

// datagramLoop 是每连接的 QUIC DATAGRAM 接收循环；未认证/未绑定连接收到的一律丢弃。
func (c *conn) datagramLoop() {
	defer close(c.dgramDone)
	for {
		pkt, err := c.qc.ReceiveDatagram(c.qc.Context())
		if err != nil {
			return
		}
		c.srv.handleDatagram(c, pkt)
	}
}

// handleDatagram 是每连接 QUIC DATAGRAM 的统一入口（含 panic 恢复边界）：按应用层载荷第 1 字节 kind 分用——
//   - DatagramKindUDP(1)：既有 UDP 中继数据报（handleUDPRelayDatagram，语义完全不变）；
//   - DatagramKindVLAN(2)：v0.2.5 可选 VLAN 覆盖层分片（handleVLANDatagram）；
//   - 其他/过短载荷：静默丢弃（旧端/未知 kind 不影响既有中继）。
func (s *Server) handleDatagram(c *conn, pkt []byte) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("datagram handler panic recovered", "conn", c.seq)
		}
	}()
	switch protocol.PeekDatagramKind(pkt) {
	case protocol.DatagramKindVLAN:
		s.handleVLANDatagram(c, pkt)
	case protocol.DatagramKindUDP:
		s.handleUDPRelayDatagram(c, pkt)
	}
}

// handleUDPRelayDatagram 处理一个 QUIC DATAGRAM 应用载荷（一个完整的 UDP 分片数据报），多所有者语义：
//
// 服务端不重组、不缓存分片内容：只校验 40 字节头与长度/分片计数上限，按 (network_id, service_id)
// 查找隧道并比较其所有者是否为发送连接来区分方向：
//   - 发送连接不是所有者（请求者路径）：校验会话已绑定该网络、隧道为 UDP 且按 5→8 状态优先级可路由、
//     所有者在线并绑定；为 (请求者连接, network_id, service_id, flow_id) 查找/分配本连接唯一的
//     route_id，改写 flow_id 后发往所有者连接；
//   - 发送连接是该隧道所有者（所有者回复路径）：flow_id 即 route_id，查本连接路由表且 network/service 匹配
//     （且隧道仍归此所有者），改回请求者原始 flow_id 后发往请求者连接。
//
// 任何非法/超限/限速/所有者离线/跨网络/未授权/自请求一律静默丢弃。route_id 在所有者连接内唯一，
// 与请求者 flow_id 空间隔离。
func (s *Server) handleUDPRelayDatagram(c *conn, pkt []byte) {
	limit := s.limits.MaxDatagramSize
	if len(pkt) < protocol.DatagramHeaderSize || len(pkt) > limit {
		return
	}
	h, chunk, err := protocol.DecodeDatagram(pkt)
	if err != nil {
		return
	}
	// 分片计数不得超过按 max_datagram_size 能容纳 65507 字节载荷的最大分片数。
	if int(h.FragCount) > s.maxFragments {
		return
	}
	now := s.now()
	idle := time.Duration(s.limits.UDPFlowIdleSeconds) * time.Second

	var target *conn
	var out []byte
	s.mu.Lock()
	if c.detached || !c.authenticated || c.kind == sessNone {
		s.mu.Unlock()
		return
	}
	// 会话绑定校验：成员会话的 network_id 必须等于其绑定网络；房主会话须已打开该网络。
	var n *network
	switch c.kind {
	case sessHost:
		n = c.hostNets[h.NetworkID]
		if n == nil || n.deleted || n.host != c {
			s.mu.Unlock()
			return
		}
	case sessMember:
		n = c.memberNet
		if n == nil || n.deleted || n.id != h.NetworkID {
			s.mu.Unlock()
			return
		}
		if rec := n.members[c.memberID]; rec == nil || rec.conn != c {
			s.mu.Unlock()
			return
		}
	default:
		s.mu.Unlock()
		return
	}
	tun := n.tunnels[h.ServiceID]
	if tun == nil || tun.Protocol != protocol.ProtocolUDP {
		s.mu.Unlock()
		return
	}
	if c.ownsTunnelLocked(n, tun) {
		// ---- 所有者回复路径：flow_id 即 route_id ----
		rt := c.ownerRoutes[h.FlowID]
		if rt == nil || rt.owner != c || rt.requester == nil || rt.requester == c || rt.net != n ||
			rt.networkID != h.NetworkID || rt.serviceID != h.ServiceID {
			s.mu.Unlock()
			return
		}
		if rt.lastActivity.IsZero() || now.Sub(rt.lastActivity) > idle {
			s.removeRouteLocked(rt)
			s.mu.Unlock()
			return
		}
		r := rt.requester
		if !s.connBoundLocked(r, n) {
			// 请求者已解绑/离线：回收路由并丢弃。
			s.removeRouteLocked(rt)
			s.mu.Unlock()
			return
		}
		// 限速：所有者发送方、请求者接收方连接、网络数据报与网络字节桶。
		if !c.dgramBucket.allow() || !r.dgramBucket.allow() || !n.dgramBucket.allow() || !n.bytesBucket.allowN(float64(len(pkt))) {
			s.mu.Unlock()
			return
		}
		rt.lastActivity = now
		h2 := h
		h2.FlowID = rt.requesterFlowID
		encoded, eerr := protocol.EncodeDatagram(h2, chunk)
		if eerr != nil {
			s.mu.Unlock()
			return
		}
		out = encoded
		target = r
	} else {
		// ---- 请求者路径 ----
		// 5→8 状态优先级：访客保留 → 锁定 → 配额禁用 → 所有者停用；随后才检查所有者在线。
		switch {
		case tun.GuestRetained:
			s.mu.Unlock()
			return
		case tun.Lock != nil:
			s.mu.Unlock()
			return
		case tun.QuotaDisabled:
			s.mu.Unlock()
			return
		case !tun.Enabled:
			s.mu.Unlock()
			return
		}
		owner := s.ownerConnLocked(n, tun)
		if owner == nil || owner == c || owner.detached || owner.closing.Load() {
			s.mu.Unlock()
			return
		}
		if !s.ownerBindingConsistentLocked(n, tun, owner) {
			s.mu.Unlock()
			return
		}
		key := requesterFlowKey{networkID: h.NetworkID, serviceID: h.ServiceID, flowID: h.FlowID}
		rt := c.requesterRoutes[key]
		if rt != nil {
			// 陈旧/已过期/所有者变更的路由：惰性回收，随后按新路由处理。
			if rt.owner != owner || rt.requester != c || rt.net != n || rt.requesterFlowID != h.FlowID || rt.lastActivity.IsZero() || now.Sub(rt.lastActivity) > idle {
				s.removeRouteLocked(rt)
				rt = nil
			}
		}
		// 限速：发送方与接收方连接的数据报速率、网络数据报速率、网络字节速率（含 40 字节头）。
		if !c.dgramBucket.allow() || !owner.dgramBucket.allow() || !n.dgramBucket.allow() || !n.bytesBucket.allowN(float64(len(pkt))) {
			s.mu.Unlock()
			return
		}
		if rt == nil {
			if len(c.requesterRoutes) >= s.limits.MaxUDPFlowsPerConn {
				s.mu.Unlock()
				return
			}
			if len(owner.ownerRoutes) >= s.limits.MaxUDPRoutesPerOwner {
				s.mu.Unlock()
				return
			}
			rid, ok := s.allocRouteIDLocked(owner)
			if !ok {
				s.mu.Unlock()
				return
			}
			rt = &route{
				owner:           owner,
				requester:       c,
				routeID:         rid,
				requesterFlowID: h.FlowID,
				serviceID:       h.ServiceID,
				networkID:       h.NetworkID,
				net:             n,
				requesterKey:    key,
				lastActivity:    now,
			}
			owner.ownerRoutes[rid] = rt
			c.requesterRoutes[key] = rt
			n.routes[rt] = struct{}{}
			s.routes[rt] = struct{}{}
		}
		rt.lastActivity = now
		h2 := h
		h2.FlowID = rt.routeID
		encoded, eerr := protocol.EncodeDatagram(h2, chunk)
		if eerr != nil {
			s.mu.Unlock()
			return
		}
		out = encoded
		target = rt.owner
	}
	s.mu.Unlock()

	if target == nil || out == nil {
		return
	}
	// QUIC DATAGRAM 不重传：发送失败/过大一律丢弃，不阻塞控制流或其他连接。
	_ = target.qc.SendDatagram(out)
}

// reapExpiredRoutes 回收自最后活动起超过 udp_flow_idle_seconds 无任何方向流量的全部路由。
// 返回回收的路由数量。
func (s *Server) reapExpiredRoutes() int {
	now := s.now()
	idle := time.Duration(s.limits.UDPFlowIdleSeconds) * time.Second
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for rt := range s.routes {
		if rt.lastActivity.IsZero() || now.Sub(rt.lastActivity) > idle {
			s.removeRouteLocked(rt)
			n++
		}
	}
	return n
}
