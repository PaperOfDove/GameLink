package client

import (
	"math/rand/v2"
	"net/netip"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// memberFlowKey 标识成员侧一条 UDP flow：(service_id, 本地游戏源地址)。
type memberFlowKey struct {
	ServiceID protocol.ServiceID
	Src       netip.AddrPort
}

// flowLookup 用于按服务端回传的 (service_id, 原始 flow_id) 查找活动 flow。
type flowLookup struct {
	ServiceID protocol.ServiceID
	FlowID    uint32
}

// memberUDPFlow 是成员侧一条活动 UDP flow（字段除 lastActivity 外只读；lastActivity 在 s.mu 下更新）。
type memberUDPFlow struct {
	flowID       uint32
	serviceID    protocol.ServiceID
	src          netip.AddrPort
	msgID        uint32
	lastActivity time.Time
}

// allocFlowIDLocked 分配本连接内唯一的非零 flow_id（调用方持有 s.mu）。
func (s *memberSession) allocFlowIDLocked() uint32 {
	for i := 0; i < 64; i++ {
		id := rand.Uint32()
		if id == 0 {
			continue
		}
		if _, used := s.flowIDs[id]; used {
			continue
		}
		return id
	}
	for id := uint32(1); ; id++ {
		if _, used := s.flowIDs[id]; !used {
			return id
		}
	}
}

// expireFlowsLocked 回收空闲超过 idleTimeout 的 flow（调用方持有 s.mu）。
// 本地超时 = 服务端 udp_flow_idle_seconds + 宽限，不会早于服务端提前丢弃仍可能有回复的 flow。
func (s *memberSession) expireFlowsLocked(now time.Time) {
	if s.idleTimeout <= 0 {
		return
	}
	for k, f := range s.flows {
		if now.Sub(f.lastActivity) > s.idleTimeout {
			delete(s.flows, k)
			delete(s.flowByID, flowLookup{ServiceID: f.serviceID, FlowID: f.flowID})
			delete(s.flowIDs, f.flowID)
		}
	}
}

// udpReadLoop 读取本地游戏发往 127.77.x.y:external_port 的 UDP 数据报并转发为中继数据报。
func (s *memberSession) udpReadLoop(cc *controlConn, ul *udpLocalListener) {
	buf := make([]byte, 65536)
	for {
		n, src, err := ul.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if n > protocol.MaxUDPPayloadSize {
			continue
		}
		s.sendMemberUDP(cc, ul.key, src, buf[:n])
	}
}

// sendMemberUDP 对应 §7.2：按 (service_id, 本地源地址) 查/建 flow，msg_id 每条新消息递增一次，
// 按 max_datagram_size 分片后逐片 SendDatagram；发送失败丢弃（UDP 语义，不阻塞）。
func (s *memberSession) sendMemberUDP(cc *controlConn, key listenerKey, src netip.AddrPort, payload []byte) {
	src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
	now := time.Now()
	s.mu.Lock()
	if s.cc != cc || !s.connected {
		s.mu.Unlock()
		return
	}
	svc, ok := listenerServiceLocked(s.snapshot, key)
	if !ok || svc.Protocol != protocol.ProtocolUDP {
		s.mu.Unlock()
		return
	}
	s.expireFlowsLocked(now)
	fkey := memberFlowKey{ServiceID: svc.ServiceID, Src: src}
	flow := s.flows[fkey]
	if flow == nil {
		limit := s.limits.MaxUDPFlowsPerConn
		if limit <= 0 || limit > protocol.HardMaxUDPFlowsPerConn {
			limit = protocol.HardMaxUDPFlowsPerConn
		}
		if len(s.flows) >= limit {
			// 活动 flow 达上限：丢弃新流数据报。
			s.mu.Unlock()
			return
		}
		fid := s.allocFlowIDLocked()
		flow = &memberUDPFlow{
			flowID:       fid,
			serviceID:    svc.ServiceID,
			src:          src,
			msgID:        rand.Uint32(), // 随机起点，每条新消息 +1（回绕自然处理）
			lastActivity: now,
		}
		s.flows[fkey] = flow
		s.flowByID[flowLookup{ServiceID: svc.ServiceID, FlowID: fid}] = flow
		s.flowIDs[fid] = struct{}{}
	}
	flow.lastActivity = now
	msgID := flow.msgID
	flow.msgID++
	flowID := flow.flowID
	maxD := s.maxDatagramSize
	serviceID := svc.ServiceID
	nid := s.nid
	s.mu.Unlock()

	pkts, err := protocol.FragmentUDP(protocol.DatagramHeader{
		FlowID:    flowID,
		MsgID:     msgID,
		ServiceID: serviceID,
		NetworkID: nid,
	}, payload, maxD)
	if err != nil || len(pkts) == 0 {
		return
	}
	for _, pkt := range pkts {
		if serr := cc.conn.SendDatagram(pkt); serr != nil {
			// 过大/连接关闭：丢弃本条消息余下分片（不重传，不阻塞控制流）。
			break
		}
		select {
		case <-cc.closed:
			return
		default:
		}
	}
}

// datagramLoop 接收成员连接上的 QUIC DATAGRAM。
func (s *memberSession) datagramLoop(cc *controlConn) {
	for {
		data, err := cc.conn.ReceiveDatagram(cc.ctx())
		if err != nil {
			return
		}
		s.handleMemberDatagram(cc, data)
	}
}

// handleMemberDatagram 对应 §7.5：校验 network_id 与本地活动 flow（flow_id 已被服务端改回原值），
// 重组完整消息后通过本地监听套接字发回发起该 flow 的本地游戏源地址。
func (s *memberSession) handleMemberDatagram(cc *controlConn, data []byte) {
	h, _, err := protocol.DecodeDatagram(data)
	if err != nil {
		return
	}
	if h.NetworkID != s.nid {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if s.cc != cc || !s.connected {
		s.mu.Unlock()
		return
	}
	if len(data) > s.maxDatagramSize {
		s.mu.Unlock()
		return
	}
	flow := s.flowByID[flowLookup{ServiceID: h.ServiceID, FlowID: h.FlowID}]
	if flow == nil {
		s.mu.Unlock()
		return
	}
	flow.lastActivity = now
	src := flow.src
	re := s.reassembler
	if re == nil {
		s.mu.Unlock()
		return
	}
	// 回程同样只经本网络独占的 127.77.x.y 上、该服务的 UDP 监听套接字发出，
	// 因此本地游戏看到的源地址是 127.77.x.y:external_port。
	key := listenerKey{Protocol: protocol.ProtocolUDP}
	var listener *udpLocalListener
	svc, ok := listenerServiceByID(s.snapshot, h.ServiceID)
	if ok {
		key.ExternalPort = svc.ExternalPort
		listener = s.udpListeners[key]
	}
	s.mu.Unlock()
	if listener == nil {
		return
	}
	payload, complete, rerr := re.Add(data, now)
	if rerr != nil || !complete {
		return
	}
	_, _ = listener.conn.WriteToUDPAddrPort(payload, src)
}

// listenerServiceByID 返回快照中指定 service_id 的合法 UDP 服务。
func listenerServiceByID(snapshot protocol.RoomState, sid protocol.ServiceID) (protocol.Service, bool) {
	for _, svc := range snapshot.Services {
		if svc.ServiceID != sid || svc.Protocol != protocol.ProtocolUDP {
			continue
		}
		if err := svc.Validate(); err != nil {
			continue
		}
		return svc, true
	}
	return protocol.Service{}, false
}
