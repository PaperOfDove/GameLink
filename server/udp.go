package server

import (
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// memberFlowKey 是成员侧路由键：(成员连接内唯一的) flow_id + service_id。
type memberFlowKey struct {
	flowID    uint32
	serviceID protocol.ServiceID
}

// route 是一条 UDP 中继路由：把某个成员 flow 映射到房主连接内唯一的 route_id。
// 全部字段由 Server.mu 保护；lastActivity 使用服务端时钟（Options.Now）判断空闲。
type route struct {
	host         *conn
	member       *conn
	routeID      uint32 // 服务端分配，写入发往房主的数据报 flow_id 字段
	memberFlowID uint32 // 成员原始 flow_id，回程改写回该值
	serviceID    protocol.ServiceID
	networkID    protocol.NetworkID
	room         *room
	memberKey    memberFlowKey
	lastActivity time.Time
}

// removeRouteLocked 从全局、房间与双方连接的索引中删除一条路由（幂等）。
func (s *Server) removeRouteLocked(rt *route) {
	if rt == nil {
		return
	}
	delete(s.routes, rt)
	if rt.room != nil {
		delete(rt.room.routes, rt)
	}
	if rt.host != nil {
		if cur := rt.host.hostRoutes[rt.routeID]; cur == rt {
			delete(rt.host.hostRoutes, rt.routeID)
		}
	}
	if rt.member != nil {
		if cur := rt.member.memberRoutes[rt.memberKey]; cur == rt {
			delete(rt.member.memberRoutes, rt.memberKey)
		}
	}
}

// allocRouteIDLocked 为房主连接分配一个在该连接内唯一且非零的 route_id。
func (s *Server) allocRouteIDLocked(host *conn) (uint32, bool) {
	for i := 0; i < 1<<20; i++ {
		host.nextRouteID++
		if host.nextRouteID == 0 {
			host.nextRouteID++
		}
		if _, used := host.hostRoutes[host.nextRouteID]; !used {
			return host.nextRouteID, true
		}
	}
	return 0, false
}

// datagramLoop 是每连接的 QUIC DATAGRAM 接收循环；未认证/无角色连接收到的一律丢弃。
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

// handleDatagram 处理一个 QUIC DATAGRAM 应用载荷（一个完整的 UDP 分片数据报）。
//
// 服务端不重组、不缓存分片内容：只校验 40 字节头与长度/分片计数上限，按 (房间, 服务, flow)
// 查找或建立路由，改写 flow_id 后转发给对端连接。任何非法/超限/限速/房主离线一律静默丢弃。
func (s *Server) handleDatagram(c *conn, pkt []byte) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("datagram handler panic recovered", "conn", c.seq)
		}
	}()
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
	if c.detached || c.role == "" {
		s.mu.Unlock()
		return
	}
	switch c.role {
	case protocol.RoleMember:
		r := c.memberRoom
		if r == nil || r.deleted || h.NetworkID != r.id {
			s.mu.Unlock()
			return
		}
		svc, ok := r.services[h.ServiceID]
		if !ok || svc.Protocol != protocol.ProtocolUDP {
			s.mu.Unlock()
			return
		}
		host := r.host
		if host == nil || host.detached || host.closing.Load() {
			s.mu.Unlock()
			return
		}
		key := memberFlowKey{flowID: h.FlowID, serviceID: h.ServiceID}
		rt := c.memberRoutes[key]
		if rt != nil {
			if rt.host != host || rt.member != c || rt.room != r || now.Sub(rt.lastActivity) > idle {
				// 陈旧/已过期路由：惰性回收，随后按新路由处理。
				s.removeRouteLocked(rt)
				rt = nil
			}
		}
		// 限速：发送方与接收方连接的数据报速率（单连接双向合并计算）、单房间数据报速率、
		// 单房间中继字节速率（含 40 字节头）。
		if !c.dgramBucket.allow() || !host.dgramBucket.allow() || !r.dgramBucket.allow() || !r.bytesBucket.allowN(float64(len(pkt))) {
			s.mu.Unlock()
			return
		}
		if rt == nil {
			if len(c.memberRoutes) >= s.limits.MaxUDPFlowsPerConn {
				s.mu.Unlock()
				return
			}
			if len(host.hostRoutes) >= s.limits.MaxUDPRoutesPerHost {
				s.mu.Unlock()
				return
			}
			rid, ok := s.allocRouteIDLocked(host)
			if !ok {
				s.mu.Unlock()
				return
			}
			rt = &route{
				host:         host,
				member:       c,
				routeID:      rid,
				memberFlowID: h.FlowID,
				serviceID:    h.ServiceID,
				networkID:    h.NetworkID,
				room:         r,
				memberKey:    key,
				lastActivity: now,
			}
			host.hostRoutes[rid] = rt
			c.memberRoutes[key] = rt
			r.routes[rt] = struct{}{}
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
		target = rt.host
	case protocol.RoleHost:
		rt := c.hostRoutes[h.FlowID]
		if rt == nil || rt.host != c || rt.member == nil || rt.serviceID != h.ServiceID || rt.networkID != h.NetworkID || rt.room == nil || rt.room.deleted || rt.room.host != c {
			s.mu.Unlock()
			return
		}
		if now.Sub(rt.lastActivity) > idle {
			s.removeRouteLocked(rt)
			s.mu.Unlock()
			return
		}
		r := rt.room
		if !c.dgramBucket.allow() || !rt.member.dgramBucket.allow() || !r.dgramBucket.allow() || !r.bytesBucket.allowN(float64(len(pkt))) {
			s.mu.Unlock()
			return
		}
		rt.lastActivity = now
		h2 := h
		h2.FlowID = rt.memberFlowID
		encoded, eerr := protocol.EncodeDatagram(h2, chunk)
		if eerr != nil {
			s.mu.Unlock()
			return
		}
		out = encoded
		target = rt.member
	default:
		s.mu.Unlock()
		return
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
