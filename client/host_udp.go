package client

import (
	"math/rand/v2"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// hostUDPKey 标识房主连接上的一条 UDP 路由：服务端分配的 route_id 出现在数据报头 flow_id 字段。
type hostUDPKey struct {
	networkID protocol.NetworkID
	serviceID protocol.ServiceID
	routeID   uint32
}

// hostUDPFlow 是房主侧一条到 127.0.0.1:local_port 的 UDP 套接字及其消息计数。
type hostUDPFlow struct {
	key          hostUDPKey
	conn         *net.UDPConn
	msgID        atomic.Uint32
	lastActivity atomic.Int64 // UnixNano
}

func (f *hostUDPFlow) touch(now time.Time) { f.lastActivity.Store(now.UnixNano()) }
func (f *hostUDPFlow) lastSeen() time.Time { return time.Unix(0, f.lastActivity.Load()) }
func (f *hostUDPFlow) nextMsgID() uint32   { return f.msgID.Add(1) }

// hostUDP 管理房主连接上的全部 UDP 路由（跨该连接托管的多个房间）。
// 职责（§7.4）：接收服务端数据报 → 重组 → 按 (network_id, service_id, route_id) 写入本机 UDP 套接字；
// 读取本地回复 → 分片 → 以同一 route_id 发回服务端；空闲或服务变更/断线时回收。
type hostUDP struct {
	s               *hostSession
	cc              *controlConn
	maxDatagramSize int
	idleTimeout     time.Duration
	maxFlows        int
	reassembler     *protocol.Reassembler

	mu     sync.Mutex
	flows  map[hostUDPKey]*hostUDPFlow
	closed bool
	stopCh chan struct{}
}

func newHostUDP(s *hostSession, cc *controlConn, limits protocol.Limits) *hostUDP {
	maxD := limits.MaxDatagramSize
	if maxD < protocol.HardMinDatagramSize || maxD > protocol.MaxRelayDatagramSize {
		maxD = protocol.MaxRelayDatagramSize
	}
	maxFlows := limits.MaxUDPRoutesPerHost
	if maxFlows <= 0 || maxFlows > protocol.HardMaxUDPRoutesPerHost {
		maxFlows = protocol.HardMaxUDPRoutesPerHost
	}
	u := &hostUDP{
		s:               s,
		cc:              cc,
		maxDatagramSize: maxD,
		idleTimeout:     time.Duration(limits.UDPFlowIdleSeconds)*time.Second + s.m.opts.UDPIdleGrace,
		maxFlows:        maxFlows,
		reassembler:     protocol.NewReassembler(protocol.ReassemblerOptions{MaxInFlight: 128, Timeout: protocol.DefaultReassemblyTimeout}),
		flows:           make(map[hostUDPKey]*hostUDPFlow),
		stopCh:          make(chan struct{}),
	}
	go u.sweepLoop()
	return u
}

func (u *hostUDP) sweepLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-u.stopCh:
			return
		case now := <-t.C:
			u.expireIdle(now)
		}
	}
}

func (u *hostUDP) expireIdle(now time.Time) {
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	var expired []*hostUDPFlow
	for k, f := range u.flows {
		if now.Sub(f.lastSeen()) > u.idleTimeout {
			delete(u.flows, k)
			expired = append(expired, f)
		}
	}
	u.mu.Unlock()
	for _, f := range expired {
		_ = f.conn.Close()
	}
}

func (u *hostUDP) removeFlow(f *hostUDPFlow) {
	u.mu.Lock()
	if u.flows[f.key] == f {
		delete(u.flows, f.key)
	}
	u.mu.Unlock()
	_ = f.conn.Close()
}

// dropService 回收某服务（服务被修改/删除）的全部分组。
func (u *hostUDP) dropService(nid protocol.NetworkID, sid protocol.ServiceID) {
	u.mu.Lock()
	var dropped []*hostUDPFlow
	for k, f := range u.flows {
		if k.networkID == nid && k.serviceID == sid {
			delete(u.flows, k)
			dropped = append(dropped, f)
		}
	}
	u.mu.Unlock()
	for _, f := range dropped {
		_ = f.conn.Close()
	}
}

// closeAll 关闭全部 UDP 套接字（连接断开/会话停止时）。
func (u *hostUDP) closeAll() {
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	u.closed = true
	flows := u.flows
	u.flows = make(map[hostUDPKey]*hostUDPFlow)
	close(u.stopCh)
	u.mu.Unlock()
	for _, f := range flows {
		_ = f.conn.Close()
	}
}

func (u *hostUDP) flowCount() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.flows)
}

// getOrCreateFlow 查找或建立 (network_id, service_id, route_id) → 127.0.0.1:local_port 的 UDP 套接字。
func (u *hostUDP) getOrCreateFlow(nid protocol.NetworkID, sid protocol.ServiceID, routeID uint32, localPort int, now time.Time) *hostUDPFlow {
	key := hostUDPKey{networkID: nid, serviceID: sid, routeID: routeID}
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return nil
	}
	if f := u.flows[key]; f != nil {
		u.mu.Unlock()
		return f
	}
	if len(u.flows) >= u.maxFlows {
		// 先回收空闲 flow；仍满则丢弃新 flow（拒绝新数据报）。
		for k, f := range u.flows {
			if now.Sub(f.lastSeen()) > u.idleTimeout {
				delete(u.flows, k)
				_ = f.conn.Close()
			}
		}
		if len(u.flows) >= u.maxFlows {
			u.mu.Unlock()
			return nil
		}
	}
	// 目标严格为 IPv4 127.0.0.1 + 本地登记的 local_port。
	peer := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: localPort}
	conn, err := net.DialUDP("udp4", nil, peer)
	if err != nil {
		u.mu.Unlock()
		return nil
	}
	f := &hostUDPFlow{key: key, conn: conn}
	f.msgID.Store(rand.Uint32())
	f.touch(now)
	u.flows[key] = f
	go u.readFlow(f)
	u.mu.Unlock()
	return f
}

// readFlow 读取本地目标（127.0.0.1:local_port）的回复，分片后以 route_id 发回服务端。
func (u *hostUDP) readFlow(f *hostUDPFlow) {
	defer u.removeFlow(f)
	buf := make([]byte, 65536)
	for {
		n, err := f.conn.Read(buf)
		if err != nil {
			return
		}
		now := time.Now()
		f.touch(now)
		msgID := f.nextMsgID()
		pkts, ferr := protocol.FragmentUDP(protocol.DatagramHeader{
			FlowID:    f.key.routeID,
			MsgID:     msgID,
			ServiceID: f.key.serviceID,
			NetworkID: f.key.networkID,
		}, buf[:n], u.maxDatagramSize)
		if ferr != nil || len(pkts) == 0 {
			continue
		}
		for _, pkt := range pkts {
			if serr := u.cc.conn.SendDatagram(pkt); serr != nil {
				// 发送失败（过大/连接关闭）丢弃该消息余下分片（UDP 语义，不重传、不阻塞）。
				break
			}
			select {
			case <-u.cc.closed:
				return
			default:
			}
		}
	}
}

// receiveLoop 读取房主连接上的 QUIC DATAGRAM 并转发到本机 UDP 服务。
func (u *hostUDP) receiveLoop() {
	for {
		data, err := u.cc.conn.ReceiveDatagram(u.cc.ctx())
		if err != nil {
			return
		}
		if len(data) > u.maxDatagramSize {
			continue
		}
		h, _, derr := protocol.DecodeDatagram(data)
		if derr != nil {
			continue
		}
		// 只接受本机当前托管的房间与本地登记的 UDP 服务；local_port 取自本地登记。
		localPort, ok := u.s.lookupHostUDPServicePort(h.NetworkID, h.ServiceID)
		if !ok {
			continue
		}
		now := time.Now()
		payload, complete, rerr := u.reassembler.Add(data, now)
		if rerr != nil || !complete {
			continue
		}
		f := u.getOrCreateFlow(h.NetworkID, h.ServiceID, h.FlowID, localPort, now)
		if f == nil {
			continue
		}
		f.touch(now)
		// 把完整 UDP 载荷作为单个数据报写入本地目标；写失败忽略（UDP）。
		_, _ = f.conn.Write(payload)
	}
}
