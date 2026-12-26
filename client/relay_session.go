package client

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// listenerKey 标识一个回环映射监听（协议 + 对外端口；地址固定为本网络 LoopbackIP）。
type listenerKey struct {
	Protocol     string
	ExternalPort int
}

// ownTunnelReg 是所有者侧本地登记的隧道转发目标（local_port 来自本地登记，绝不信任服务端下发的端口）。
type ownTunnelReg struct {
	Protocol  string
	LocalPort int
}

// relayView 是 Manager 在应用快照/对账后给出的、建立/同步中继映射所需的权威视图。
type relayView struct {
	NID         protocol.NetworkID
	Loopback    netip.Addr
	Role        protocol.Role
	HasSnapshot bool
	Snapshot    protocol.NetworkState
	OwnRegs     map[protocol.ServiceID]ownTunnelReg
}

// mappingSpec 描述一个非自有在线隧道需要的回环映射。
type mappingSpec struct {
	ServiceID protocol.ServiceID
}

// relayNet 是单条连接上单个网络的映射/中继状态（受 relayConn.mu 保护）。
type relayNet struct {
	nid      protocol.NetworkID
	loopback netip.Addr

	desiredTCP map[listenerKey]mappingSpec
	desiredUDP map[listenerKey]mappingSpec

	tcpListeners map[listenerKey]*tcpMapping
	udpListeners map[listenerKey]*udpMapping
	listenErrs   map[listenerKey]ListenError

	// remoteByID 仅包含快照中非自有隧道（用于按 service_id 定位 UDP 回环监听）。
	remoteByID map[protocol.ServiceID]protocol.Tunnel
	// own 是本地登记的自有隧道（所有者路径的目标端口来源）。
	own map[protocol.ServiceID]ownTunnelReg
}

type tcpMapping struct {
	relay     *relayConn
	net       *relayNet
	key       listenerKey
	serviceID protocol.ServiceID
	addr      string
	ln        *net.TCPListener
	closed    atomic.Bool
}

func (m *tcpMapping) close() {
	if m.closed.Swap(true) {
		return
	}
	_ = m.ln.Close()
}

type udpMapping struct {
	relay     *relayConn
	net       *relayNet
	key       listenerKey
	serviceID protocol.ServiceID
	addr      string
	conn      *net.UDPConn
	closed    atomic.Bool
}

func (m *udpMapping) close() {
	if m.closed.Swap(true) {
		return
	}
	_ = m.conn.Close()
}

type requesterFlowKey struct {
	nid protocol.NetworkID
	sid protocol.ServiceID
	src netip.AddrPort
}

type flowIDKey struct {
	nid    protocol.NetworkID
	sid    protocol.ServiceID
	flowID uint32
}

type requesterFlow struct {
	flowID       uint32
	key          requesterFlowKey
	msgID        uint32
	lastActivity time.Time
}

type ownerUDPKey struct {
	nid     protocol.NetworkID
	sid     protocol.ServiceID
	routeID uint32
}

type ownerUDPFlow struct {
	key          ownerUDPKey
	conn         *net.UDPConn
	localPort    int
	msgID        atomic.Uint32
	lastActivity atomic.Int64
	relay        *relayConn
	closeOnce    sync.Once
}

func (f *ownerUDPFlow) touch(now time.Time) { f.lastActivity.Store(now.UnixNano()) }
func (f *ownerUDPFlow) lastSeen() time.Time { return time.Unix(0, f.lastActivity.Load()) }
func (f *ownerUDPFlow) close() {
	f.closeOnce.Do(func() { _ = f.conn.Close() })
}

type localTCPEntry struct {
	conn    *net.TCPConn
	mapping *tcpMapping // 非 nil：请求者侧由该回环监听接受；nil：所有者侧入站流拨号的本机连接
}

// relayConn 管理一条已认证连接上的全部中继资源（TCP 流、UDP flow/路由、回环监听与本地转发）。
// 每条 QUIC 连接创建独立实例；连接断开/会话停止时 close() 释放全部监听/本地连接/goroutine。
type relayConn struct {
	s        *session
	cc       *controlConn
	limits   protocol.Limits
	isHost   bool
	memberID protocol.MemberID

	maxDatagramSize int
	maxFlows        int
	maxOwnerRoutes  int
	idleTimeout     time.Duration

	mu          sync.Mutex
	nets        map[protocol.NetworkID]*relayNet
	flows       map[requesterFlowKey]*requesterFlow
	flowByID    map[flowIDKey]*requesterFlow
	flowIDs     map[uint32]struct{}
	ownerUDP    map[ownerUDPKey]*ownerUDPFlow
	localTCP    map[*net.TCPConn]localTCPEntry
	reassembler *protocol.Reassembler
	// VLAN 覆盖层数据面状态（v0.2.5，受 r.mu 保护）：当前活动租约代次、按连接隔离的重组器、
	// 本连接发送 msg_id 计数器。租约变化/连接关闭时整体清空（旧连接/旧租约的缓冲不会带入新会话）。
	vlanActive *vlanActiveLease
	vlanReasm  *protocol.VLANReassembler
	vlanMsgID  uint32
	// droppedNets 记录已被 dropNetwork 显式移除的网络：其 rn==nil 属于“已移除”，迟到数据报/流应立即丢弃，
	// 不得再等待视图同步（避免阻塞同一连接上其他网络的交付）。受 r.mu 保护。
	droppedNets map[protocol.NetworkID]struct{}

	closed bool
	stopCh chan struct{}
	// syncCh 在每次 syncNetwork 成功应用网络视图后关闭并替换，用于唤醒“所有者侧交付早于首个视图登记”
	// 而短暂等待的 DATAGRAM/入站流处理；受 r.mu 保护。
	syncCh chan struct{}
	wg     sync.WaitGroup
}

// relayOwnerSyncWait 是所有者侧中继等待本连接网络视图首次同步（applySnapshot→syncNetwork）的兜底上限。
//
// 服务端在 MEMBER_RESUME / NETWORK_OPEN 绑定会话的瞬间即可把隧道标记 online，并立即把请求者发出的
// DATAGRAM 或新中继流转发到本连接；而本端要等认证响应处理完、应用快照后才由 syncNetwork 登记
// relayConn.nets（含 own 登记）。此前先到的所有者侧交付若直接丢弃，会让请求者的一次发送（或 TCP
// 建连）在重连窗口内无谓失败。正常路径同步在毫秒级完成；该上限只兜底异常情况，超时后仍按未登记处理。
const relayOwnerSyncWait = 2 * time.Second

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func newRelayConn(s *session, cc *controlConn, limits protocol.Limits, isHost bool, memberID protocol.MemberID) *relayConn {
	maxD := clampInt(limits.MaxDatagramSize, protocol.HardMinDatagramSize, protocol.MaxRelayDatagramSize)
	idle := time.Duration(clampInt(limits.UDPFlowIdleSeconds, protocol.HardMinUDPFlowIdleSeconds, protocol.HardMaxUDPFlowIdleSeconds)) * time.Second
	r := &relayConn{
		s:               s,
		cc:              cc,
		limits:          limits,
		isHost:          isHost,
		memberID:        memberID,
		maxDatagramSize: maxD,
		maxFlows:        clampInt(limits.MaxUDPFlowsPerConn, 1, protocol.HardMaxUDPFlowsPerConn),
		maxOwnerRoutes:  clampInt(limits.MaxUDPRoutesPerOwner, 1, protocol.HardMaxUDPRoutesPerOwner),
		idleTimeout:     idle + s.m.opts.UDPIdleGrace,
		nets:            make(map[protocol.NetworkID]*relayNet),
		flows:           make(map[requesterFlowKey]*requesterFlow),
		flowByID:        make(map[flowIDKey]*requesterFlow),
		flowIDs:         make(map[uint32]struct{}),
		ownerUDP:        make(map[ownerUDPKey]*ownerUDPFlow),
		localTCP:        make(map[*net.TCPConn]localTCPEntry),
		reassembler:     protocol.NewReassembler(protocol.ReassemblerOptions{MaxInFlight: 128, Timeout: protocol.DefaultReassemblyTimeout}),
		droppedNets:     make(map[protocol.NetworkID]struct{}),
		stopCh:          make(chan struct{}),
		syncCh:          make(chan struct{}),
	}
	r.wg.Add(3)
	go func() { defer r.wg.Done(); r.acceptInboundStreams() }()
	go func() { defer r.wg.Done(); r.receiveDatagrams() }()
	go func() { defer r.wg.Done(); r.sweepLoop() }()
	return r
}

func (r *relayConn) isOwnTunnel(t protocol.Tunnel) bool {
	if r.isHost {
		return t.OwnerType == protocol.OwnerTypeHost
	}
	return t.OwnerType == protocol.OwnerTypeMember && t.OwnerID == r.memberID
}

func (r *relayConn) loopbackFor(nid protocol.NetworkID) netip.Addr {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rn := r.nets[nid]; rn != nil {
		return rn.loopback
	}
	return netip.Addr{}
}

// syncNetwork 按最新快照与本地登记同步某网络的回环监听、自有隧道目标与 UDP flow 清理。
func (r *relayConn) syncNetwork(view relayView) {
	if !view.Loopback.IsValid() {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	rn := r.nets[view.NID]
	if rn == nil {
		rn = &relayNet{
			nid:          view.NID,
			desiredTCP:   make(map[listenerKey]mappingSpec),
			desiredUDP:   make(map[listenerKey]mappingSpec),
			tcpListeners: make(map[listenerKey]*tcpMapping),
			udpListeners: make(map[listenerKey]*udpMapping),
			listenErrs:   make(map[listenerKey]ListenError),
			remoteByID:   make(map[protocol.ServiceID]protocol.Tunnel),
			own:          make(map[protocol.ServiceID]ownTunnelReg),
		}
		r.nets[view.NID] = rn
	}
	delete(r.droppedNets, view.NID)
	oldLoopback := rn.loopback
	rn.loopback = view.Loopback

	newDesiredTCP := make(map[listenerKey]mappingSpec)
	newDesiredUDP := make(map[listenerKey]mappingSpec)
	newRemote := make(map[protocol.ServiceID]protocol.Tunnel)
	if view.HasSnapshot {
		for _, t := range view.Snapshot.Tunnels {
			if r.isOwnTunnel(t) {
				continue
			}
			if !t.Online {
				continue
			}
			if !protocol.ValidPort(t.ExternalPort) || t.ServiceID.IsZero() {
				continue
			}
			if !protocol.ValidProtocol(t.Protocol) {
				continue
			}
			key := listenerKey{Protocol: t.Protocol, ExternalPort: t.ExternalPort}
			if t.Protocol == protocol.ProtocolTCP {
				if _, exists := newDesiredTCP[key]; !exists {
					newDesiredTCP[key] = mappingSpec{ServiceID: t.ServiceID}
				}
			} else {
				if _, exists := newDesiredUDP[key]; !exists {
					newDesiredUDP[key] = mappingSpec{ServiceID: t.ServiceID}
				}
			}
			newRemote[t.ServiceID] = t
		}
	}
	newOwn := make(map[protocol.ServiceID]ownTunnelReg)
	if view.HasSnapshot {
		for sid, reg := range view.OwnRegs {
			if sid.IsZero() || !protocol.ValidProtocol(reg.Protocol) || !protocol.ValidPort(reg.LocalPort) {
				continue
			}
			newOwn[sid] = reg
		}
	}
	rn.desiredTCP = newDesiredTCP
	rn.desiredUDP = newDesiredUDP
	rn.remoteByID = newRemote
	rn.own = newOwn

	// 1) 关闭不再需要/参数变化的请求者侧监听。
	for key, m := range rn.tcpListeners {
		spec, ok := newDesiredTCP[key]
		if !ok || spec.ServiceID != m.serviceID || oldLoopback != view.Loopback {
			m.close()
			delete(rn.tcpListeners, key)
			delete(rn.listenErrs, key)
		}
	}
	var closedUDP []*udpMapping
	for key, m := range rn.udpListeners {
		spec, ok := newDesiredUDP[key]
		if !ok || spec.ServiceID != m.serviceID || oldLoopback != view.Loopback {
			m.close()
			delete(rn.udpListeners, key)
			delete(rn.listenErrs, key)
			closedUDP = append(closedUDP, m)
		}
	}
	// 2) 清理已失效的请求者 UDP flow（所属隧道已下线/删除/改自有/换监听键）。
	for fk, f := range r.flows {
		if fk.nid != view.NID {
			continue
		}
		t, ok := newRemote[fk.sid]
		if !ok || t.Protocol != protocol.ProtocolUDP || !t.Online {
			r.removeRequesterFlowLocked(f)
			continue
		}
		if _, ok := newDesiredUDP[listenerKey{Protocol: protocol.ProtocolUDP, ExternalPort: t.ExternalPort}]; !ok {
			r.removeRequesterFlowLocked(f)
		}
	}
	_ = closedUDP
	// 3) 清理不再有效/目标端口变化的自有侧 UDP 路由。
	for k, f := range r.ownerUDP {
		if k.nid != view.NID {
			continue
		}
		reg, ok := newOwn[k.sid]
		if !ok || reg.Protocol != protocol.ProtocolUDP || reg.LocalPort != f.localPort {
			delete(r.ownerUDP, k)
			f.close()
		}
	}
	// 4) 建立缺失的监听（失败记录 listenErr，由 sweepLoop 周期重试）。
	changed := r.reconcileListenersLocked(rn)
	var push map[listenerKey]ListenError
	if changed {
		push = copyListenErrs(rn.listenErrs)
	}
	// 视图（desired/own/监听）已整体生效：唤醒等待首个网络视图的所有者侧交付。
	r.signalSyncedLocked()
	r.mu.Unlock()
	if changed {
		r.s.m.setListenErrors(view.NID, push)
	}
}

// signalSyncedLocked 通知等待者本连接又完成了一次网络视图同步（调用方持有 r.mu）。
func (r *relayConn) signalSyncedLocked() {
	close(r.syncCh)
	r.syncCh = make(chan struct{})
}

func copyListenErrs(in map[listenerKey]ListenError) map[listenerKey]ListenError {
	out := make(map[listenerKey]ListenError, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// reconcileListenersLocked 为 desired 中尚无有效监听的键尝试绑定回环地址；返回监听错误集合是否变化。
func (r *relayConn) reconcileListenersLocked(rn *relayNet) bool {
	changed := false
	for key, spec := range rn.desiredTCP {
		if _, ok := rn.tcpListeners[key]; ok {
			continue
		}
		if err := r.listenTCPLocked(rn, key, spec); err != nil {
			le := ListenError{
				Protocol:     key.Protocol,
				ExternalPort: key.ExternalPort,
				Address:      net.JoinHostPort(rn.loopback.String(), strconv.Itoa(key.ExternalPort)),
				Error:        shortDetail(err.Error()),
			}
			if prev, ok := rn.listenErrs[key]; !ok || prev.Error != le.Error {
				rn.listenErrs[key] = le
				changed = true
			}
		} else if _, had := rn.listenErrs[key]; had {
			delete(rn.listenErrs, key)
			changed = true
		}
	}
	for key, spec := range rn.desiredUDP {
		if _, ok := rn.udpListeners[key]; ok {
			continue
		}
		if err := r.listenUDPLocked(rn, key, spec); err != nil {
			le := ListenError{
				Protocol:     key.Protocol,
				ExternalPort: key.ExternalPort,
				Address:      net.JoinHostPort(rn.loopback.String(), strconv.Itoa(key.ExternalPort)),
				Error:        shortDetail(err.Error()),
			}
			if prev, ok := rn.listenErrs[key]; !ok || prev.Error != le.Error {
				rn.listenErrs[key] = le
				changed = true
			}
		} else if _, had := rn.listenErrs[key]; had {
			delete(rn.listenErrs, key)
			changed = true
		}
	}
	return changed
}

// listenTCPLocked 仅在 127.77.x.y:external_port 上监听 TCP（IPv4 回环独占地址）。
func (r *relayConn) listenTCPLocked(rn *relayNet, key listenerKey, spec mappingSpec) error {
	addr := net.JoinHostPort(rn.loopback.String(), strconv.Itoa(key.ExternalPort))
	tcpAddr := &net.TCPAddr{IP: net.IP(append([]byte(nil), rn.loopback.AsSlice()...)), Port: key.ExternalPort}
	ln, err := net.ListenTCP("tcp4", tcpAddr)
	if err != nil {
		return err
	}
	m := &tcpMapping{relay: r, net: rn, key: key, serviceID: spec.ServiceID, addr: addr, ln: ln}
	rn.tcpListeners[key] = m
	r.wg.Add(1)
	go func() { defer r.wg.Done(); r.tcpAcceptLoop(m) }()
	return nil
}

// listenUDPLocked 仅在 127.77.x.y:external_port 上绑定 UDP。
func (r *relayConn) listenUDPLocked(rn *relayNet, key listenerKey, spec mappingSpec) error {
	addr := net.JoinHostPort(rn.loopback.String(), strconv.Itoa(key.ExternalPort))
	udpAddr := &net.UDPAddr{IP: net.IP(append([]byte(nil), rn.loopback.AsSlice()...)), Port: key.ExternalPort}
	conn, err := net.ListenUDP("udp4", udpAddr)
	if err != nil {
		return err
	}
	m := &udpMapping{relay: r, net: rn, key: key, serviceID: spec.ServiceID, addr: addr, conn: conn}
	rn.udpListeners[key] = m
	r.wg.Add(1)
	go func() { defer r.wg.Done(); r.udpReadLoop(m) }()
	return nil
}

func (r *relayConn) tcpAcceptLoop(m *tcpMapping) {
	for {
		conn, err := m.ln.AcceptTCP()
		if err != nil {
			if m.closed.Load() {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			select {
			case <-r.stopCh:
				return
			case <-time.After(50 * time.Millisecond):
				continue
			}
		}
		if m.closed.Load() {
			_ = conn.Close()
			return
		}
		r.trackLocalTCP(conn, m)
		r.wg.Add(1)
		go func(c *net.TCPConn) {
			defer r.wg.Done()
			defer r.untrackLocalTCP(c)
			r.handleRequesterTCP(m, c)
		}(conn)
	}
}

func (r *relayConn) trackLocalTCP(conn *net.TCPConn, mapping *tcpMapping) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	r.localTCP[conn] = localTCPEntry{conn: conn, mapping: mapping}
	r.mu.Unlock()
}

func (r *relayConn) untrackLocalTCP(conn *net.TCPConn) {
	r.mu.Lock()
	delete(r.localTCP, conn)
	r.mu.Unlock()
}

// handleRequesterTCP 处理本地游戏连到本网络回环映射（非自有在线 TCP 隧道）的连接：
// 打开中继流 → 写 STREAM_HELLO 前导 → 与本地 TCP 双向桥接。
func (r *relayConn) handleRequesterTCP(m *tcpMapping, conn *net.TCPConn) {
	if r.isClosed() || m.closed.Load() {
		_ = conn.Close()
		return
	}
	frame, err := streamHelloFrame(protocol.StreamHello{NetworkID: m.net.nid, ServiceID: m.serviceID, Protocol: protocol.ProtocolTCP})
	if err != nil {
		_ = conn.Close()
		return
	}
	payload, err := protocol.EncodeFrame(frame)
	if err != nil {
		_ = conn.Close()
		return
	}
	ctx, cancel := context.WithTimeout(r.cc.ctx(), relayStreamOpenTimeout)
	stream, err := r.cc.conn.OpenStreamSync(ctx)
	cancel()
	if err != nil {
		_ = conn.Close()
		return
	}
	if _, err := stream.Write(payload); err != nil {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		_ = conn.Close()
		return
	}
	res := bridgeStreamTCP(stream, conn)
	r.recordBridgeResult(m.net.nid, m.serviceID, protocol.ProtocolTCP, res)
}

func (r *relayConn) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// acceptInboundStreams 接受服务端向本连接（作为隧道所有者）发起的中继流。
func (r *relayConn) acceptInboundStreams() {
	for {
		stream, err := r.cc.conn.AcceptStream(r.cc.ctx())
		if err != nil {
			return
		}
		r.wg.Add(1)
		go func(st *quic.Stream) {
			defer r.wg.Done()
			r.handleOwnerTCPStream(st)
		}(stream)
	}
}

// handleOwnerTCPStream 校验服务端下发流的 STREAM_HELLO，并只拨号 127.0.0.1:<本地登记 local_port>。
func (r *relayConn) handleOwnerTCPStream(stream *quic.Stream) {
	_ = stream.SetReadDeadline(time.Now().Add(relayPreambleReadTimeout))
	sh, err := readStreamHello(stream)
	_ = stream.SetReadDeadline(time.Time{})
	if err != nil {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		return
	}
	if sh.Protocol != protocol.ProtocolTCP {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		return
	}
	// 所有者侧就绪窗口：服务端可能在本端应用认证快照（syncNetwork 登记 nets/own）之前就打开中继流并
	// 写入前导。此时短暂等待首个网络视图同步完成再查 own 登记，而不是立即以 SERVICE_NOT_FOUND 重置。
	deadline := time.Now().Add(relayOwnerSyncWait)
	var localPort int
	for {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			resetRelayStream(stream, protocol.RelayErrOwnerOffline)
			return
		}
		rn := r.nets[sh.NetworkID]
		if rn == nil {
			if _, dropped := r.droppedNets[sh.NetworkID]; dropped {
				r.mu.Unlock()
				resetRelayStream(stream, protocol.RelayErrServiceNotFound)
				return
			}
			ch := r.syncCh
			remaining := time.Until(deadline)
			r.mu.Unlock()
			if remaining <= 0 {
				resetRelayStream(stream, protocol.RelayErrServiceNotFound)
				return
			}
			timer := time.NewTimer(remaining)
			select {
			case <-ch:
				timer.Stop()
				continue
			case <-timer.C:
				resetRelayStream(stream, protocol.RelayErrServiceNotFound)
				return
			case <-r.stopCh:
				timer.Stop()
				return
			}
		}
		reg, ok := rn.own[sh.ServiceID]
		if !ok || reg.Protocol != protocol.ProtocolTCP || !protocol.ValidPort(reg.LocalPort) {
			r.mu.Unlock()
			resetRelayStream(stream, protocol.RelayErrServiceNotFound)
			return
		}
		localPort = reg.LocalPort
		r.mu.Unlock()
		break
	}

	// 目标严格为 IPv4 127.0.0.1 + 本地登记端口。
	dialAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort))
	tcpConn, derr := net.DialTimeout("tcp4", dialAddr, relayDialTimeout)
	if derr != nil {
		r.recordRelayError(sh.NetworkID, sh.ServiceID, protocol.ProtocolTCP, protocol.RelayErrLocalConnectFailed)
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	tc, ok := tcpConn.(*net.TCPConn)
	if !ok {
		_ = tcpConn.Close()
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	r.trackLocalTCP(tc, nil)
	defer r.untrackLocalTCP(tc)
	res := bridgeStreamTCP(stream, tc)
	r.recordBridgeResult(sh.NetworkID, sh.ServiceID, protocol.ProtocolTCP, res)
}

// recordBridgeResult 记录桥接结束时观察到的流重置码（界面提示用）。
func (r *relayConn) recordBridgeResult(nid protocol.NetworkID, sid protocol.ServiceID, proto string, res bridgeResult) {
	if !res.HasReset {
		return
	}
	code := protocol.RelayErrorCode(res.ResetCode)
	if code < protocol.RelayErrProtocolError || code > protocol.RelayErrGuestRetained {
		return
	}
	r.recordRelayError(nid, sid, proto, code)
}

func (r *relayConn) recordRelayError(nid protocol.NetworkID, sid protocol.ServiceID, proto string, code protocol.RelayErrorCode) {
	r.s.m.recordRelayError(nid, sid, proto, code)
}

// sweepLoop 周期回收空闲 UDP flow/路由并重试失败的回环监听。
func (r *relayConn) sweepLoop() {
	interval := time.Second
	if r.s.m.opts.ListenerRetryInterval < interval {
		interval = r.s.m.opts.ListenerRetryInterval
	}
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-r.stopCh:
			return
		case now := <-t.C:
			r.sweep(now)
		}
	}
}

func (r *relayConn) sweep(now time.Time) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	for _, f := range r.flows {
		if now.Sub(f.lastActivity) > r.idleTimeout {
			r.removeRequesterFlowLocked(f)
		}
	}
	var expiredOwn []*ownerUDPFlow
	for k, f := range r.ownerUDP {
		if now.Sub(f.lastSeen()) > r.idleTimeout {
			delete(r.ownerUDP, k)
			expiredOwn = append(expiredOwn, f)
		}
	}
	type pushErr struct {
		nid  protocol.NetworkID
		errs map[listenerKey]ListenError
	}
	var pushes []pushErr
	for nid, rn := range r.nets {
		if r.reconcileListenersLocked(rn) {
			pushes = append(pushes, pushErr{nid: nid, errs: copyListenErrs(rn.listenErrs)})
		}
	}
	r.mu.Unlock()
	for _, f := range expiredOwn {
		f.close()
	}
	for _, p := range pushes {
		r.s.m.setListenErrors(p.nid, p.errs)
	}
}

// removeRequesterFlowLocked 移除一条请求者 flow 并释放 flow_id（调用方持有 r.mu）。
func (r *relayConn) removeRequesterFlowLocked(f *requesterFlow) {
	delete(r.flows, f.key)
	delete(r.flowByID, flowIDKey{nid: f.key.nid, sid: f.key.sid, flowID: f.flowID})
	delete(r.flowIDs, f.flowID)
}

func (r *relayConn) allocFlowIDLocked() uint32 {
	for i := 0; i < 64; i++ {
		id := randUint32NonZero(nil)
		if _, used := r.flowIDs[id]; !used {
			r.flowIDs[id] = struct{}{}
			return id
		}
	}
	for id := uint32(1); ; id++ {
		if _, used := r.flowIDs[id]; !used {
			r.flowIDs[id] = struct{}{}
			return id
		}
	}
}

// close 释放本连接全部回环监听、本地 TCP 连接、所有者 UDP 套接字并等待 goroutine 退出。
// 调用前应先关闭/已丢失底层 QUIC 连接，使流读写与数据报接收及时返回。
func (r *relayConn) close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	close(r.stopCh)
	r.vlanActive = nil
	r.vlanReasm = nil
	r.vlanMsgID = 0
	var tcpLs []*tcpMapping
	var udpLs []*udpMapping
	for _, rn := range r.nets {
		for k, m := range rn.tcpListeners {
			tcpLs = append(tcpLs, m)
			delete(rn.tcpListeners, k)
		}
		for k, m := range rn.udpListeners {
			udpLs = append(udpLs, m)
			delete(rn.udpListeners, k)
		}
		rn.desiredTCP = map[listenerKey]mappingSpec{}
		rn.desiredUDP = map[listenerKey]mappingSpec{}
		rn.own = map[protocol.ServiceID]ownTunnelReg{}
		rn.remoteByID = map[protocol.ServiceID]protocol.Tunnel{}
	}
	ownerFlows := make([]*ownerUDPFlow, 0, len(r.ownerUDP))
	for k, f := range r.ownerUDP {
		ownerFlows = append(ownerFlows, f)
		delete(r.ownerUDP, k)
	}
	localConns := make([]*net.TCPConn, 0, len(r.localTCP))
	for c := range r.localTCP {
		localConns = append(localConns, c)
		delete(r.localTCP, c)
	}
	r.flows = make(map[requesterFlowKey]*requesterFlow)
	r.flowByID = make(map[flowIDKey]*requesterFlow)
	r.flowIDs = make(map[uint32]struct{})
	r.mu.Unlock()

	for _, m := range tcpLs {
		m.close()
	}
	for _, m := range udpLs {
		m.close()
	}
	for _, c := range localConns {
		_ = c.Close()
	}
	for _, f := range ownerFlows {
		f.close()
	}
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// dropNetwork 释放某网络在本连接上的全部回环监听与 UDP flow/路由（网络被移除/解绑时）。
func (r *relayConn) dropNetwork(nid protocol.NetworkID) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.droppedNets[nid] = struct{}{}
	// 唤醒可能正在等待该网络视图的交付，使其立即按“已移除”丢弃。
	r.signalSyncedLocked()
	rn := r.nets[nid]
	if rn == nil {
		r.mu.Unlock()
		return
	}
	var tcpLs []*tcpMapping
	var udpLs []*udpMapping
	var ownerFlows []*ownerUDPFlow
	for k, m := range rn.tcpListeners {
		tcpLs = append(tcpLs, m)
		delete(rn.tcpListeners, k)
	}
	for k, m := range rn.udpListeners {
		udpLs = append(udpLs, m)
		delete(rn.udpListeners, k)
	}
	for k, f := range r.flows {
		if k.nid == nid {
			r.removeRequesterFlowLocked(f)
		}
	}
	for k, f := range r.ownerUDP {
		if k.nid == nid {
			ownerFlows = append(ownerFlows, f)
			delete(r.ownerUDP, k)
		}
	}
	var localReqs []*net.TCPConn
	for c, entry := range r.localTCP {
		if entry.mapping != nil && entry.mapping.net.nid == nid {
			localReqs = append(localReqs, c)
			delete(r.localTCP, c)
		}
	}
	rn.desiredTCP = map[listenerKey]mappingSpec{}
	rn.desiredUDP = map[listenerKey]mappingSpec{}
	rn.own = map[protocol.ServiceID]ownTunnelReg{}
	rn.remoteByID = map[protocol.ServiceID]protocol.Tunnel{}
	delete(r.nets, nid)
	r.mu.Unlock()

	for _, m := range tcpLs {
		m.close()
	}
	for _, m := range udpLs {
		m.close()
	}
	for _, f := range ownerFlows {
		f.close()
	}
	for _, c := range localReqs {
		_ = c.Close()
	}
}

// ---- 请求者侧 UDP ----

// udpReadLoop 读取本地游戏发往 127.77.x.y:external_port 的 UDP 数据报并转发为中继数据报。
func (r *relayConn) udpReadLoop(m *udpMapping) {
	buf := make([]byte, 65536)
	for {
		n, src, err := m.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if m.closed.Load() || r.isClosed() {
				return
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if n > protocol.MaxUDPPayloadSize {
			continue
		}
		r.sendRequesterUDP(m, src, buf[:n])
	}
}

// sendRequesterUDP 对应 §7.2：按 (nid, service_id, 本地源地址) 查/建 flow，msg_id 每条新消息递增一次，
// 按 max_datagram_size 分片后逐片 SendDatagram；发送失败丢弃（UDP 语义，不阻塞）。
func (r *relayConn) sendRequesterUDP(m *udpMapping, src netip.AddrPort, payload []byte) {
	src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
	now := time.Now()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	rn := r.nets[m.net.nid]
	if rn == nil || rn.udpListeners[m.key] != m || m.closed.Load() {
		r.mu.Unlock()
		return
	}
	spec, ok := rn.desiredUDP[m.key]
	if !ok || spec.ServiceID != m.serviceID {
		r.mu.Unlock()
		return
	}
	fk := requesterFlowKey{nid: m.net.nid, sid: m.serviceID, src: src}
	flow := r.flows[fk]
	if flow == nil {
		if len(r.flows) >= r.maxFlows {
			r.mu.Unlock()
			return // 活动 flow 达上限：丢弃新流数据报
		}
		fid := r.allocFlowIDLocked()
		flow = &requesterFlow{
			flowID:       fid,
			key:          fk,
			msgID:        randUint32NonZero(nil), // 随机起点，每条新消息 +1（回绕自然处理）
			lastActivity: now,
		}
		r.flows[fk] = flow
		r.flowByID[flowIDKey{nid: m.net.nid, sid: m.serviceID, flowID: fid}] = flow
	}
	flow.lastActivity = now
	msgID := flow.msgID
	flow.msgID++
	flowID := flow.flowID
	maxD := r.maxDatagramSize
	nid := m.net.nid
	sid := m.serviceID
	r.mu.Unlock()

	pkts, err := protocol.FragmentUDP(protocol.DatagramHeader{
		FlowID:    flowID,
		MsgID:     msgID,
		ServiceID: sid,
		NetworkID: nid,
	}, payload, maxD)
	if err != nil || len(pkts) == 0 {
		return
	}
	r.sendDatagrams(pkts)
}

func (r *relayConn) sendDatagrams(pkts [][]byte) {
	for _, pkt := range pkts {
		if r.isClosed() {
			return
		}
		if err := r.cc.conn.SendDatagram(pkt); err != nil {
			// 过大/连接关闭：丢弃本条消息余下分片（UDP 语义，不重传、不阻塞控制流）。
			return
		}
		select {
		case <-r.cc.closed:
			return
		default:
		}
	}
}

// receiveDatagrams 统一接收本连接上的 QUIC DATAGRAM（请求者回程与所有者入站共用）。
func (r *relayConn) receiveDatagrams() {
	for {
		data, err := r.cc.conn.ReceiveDatagram(r.cc.ctx())
		if err != nil {
			return
		}
		r.handleDatagram(data)
	}
}

func (r *relayConn) handleDatagram(data []byte) {
	if len(data) > r.maxDatagramSize {
		return
	}
	// 同一 QUIC DATAGRAM 帧按第 1 字节 kind 分用（§9.1）：1=UDP 中继（既有逻辑不变），2=VLAN 覆盖层。
	switch protocol.PeekDatagramKind(data) {
	case protocol.DatagramKindVLAN:
		r.handleVLANDatagram(data)
		return
	case protocol.DatagramKindUDP:
		// 落到下方既有 UDP 中继处理。
	default:
		return
	}
	h, _, err := protocol.DecodeDatagram(data)
	if err != nil {
		return
	}
	now := time.Now()
	// 所有者侧就绪窗口：服务端在绑定会话后可能早于本端应用认证快照（syncNetwork 登记 nets/own）就把
	// 请求者数据报转发到本连接。此时先短暂等待网络视图同步完成再查 own/flow 映射，而不是丢弃首包。
	deadline := now.Add(relayOwnerSyncWait)
	for {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return
		}
		rn := r.nets[h.NetworkID]
		if rn == nil {
			if _, dropped := r.droppedNets[h.NetworkID]; dropped {
				r.mu.Unlock()
				return
			}
			ch := r.syncCh
			remaining := time.Until(deadline)
			r.mu.Unlock()
			if remaining <= 0 {
				return
			}
			// 仅测试钩子（生产为 nil）：通知测试“所有者侧数据报正在等待网络视图登记”，用于确定性回归。
			if hook := r.s.m.opts.testHooks; hook != nil && hook.onOwnerDatagramAwaitingSync != nil {
				hook.onOwnerDatagramAwaitingSync(h.NetworkID, h.ServiceID)
			}
			timer := time.NewTimer(remaining)
			select {
			case <-ch:
				timer.Stop()
				continue
			case <-timer.C:
				return
			case <-r.stopCh:
				timer.Stop()
				return
			}
		}
		// 若刚等待过视图同步，以实际可处理时刻计时（flow lastActivity / 重组超时）。
		now = time.Now()
		if reg, own := rn.own[h.ServiceID]; own {
			if reg.Protocol != protocol.ProtocolUDP || !protocol.ValidPort(reg.LocalPort) {
				r.mu.Unlock()
				return
			}
			localPort := reg.LocalPort
			r.mu.Unlock()
			r.handleOwnerDatagram(h, localPort, data, now)
			return
		}
		// 请求者回程：flow_id 已被服务端改回本连接分配的原始值。
		flow := r.flowByID[flowIDKey{nid: h.NetworkID, sid: h.ServiceID, flowID: h.FlowID}]
		if flow == nil {
			r.mu.Unlock()
			return
		}
		flow.lastActivity = now
		src := flow.key.src
		var listener *udpMapping
		if t, ok := rn.remoteByID[h.ServiceID]; ok && t.Protocol == protocol.ProtocolUDP && t.Online {
			listener = rn.udpListeners[listenerKey{Protocol: protocol.ProtocolUDP, ExternalPort: t.ExternalPort}]
			if listener != nil && listener.serviceID != h.ServiceID {
				listener = nil
			}
		}
		r.mu.Unlock()
		if listener == nil || listener.closed.Load() {
			return
		}
		payload, complete, rerr := r.reassembler.Add(data, now)
		if rerr != nil || !complete {
			return
		}
		// 回程只经本网络独占的 127.77.x.y 上、该隧道的 UDP 监听套接字发出，
		// 因此本地游戏看到的源地址是 127.77.x.y:external_port。
		_, _ = listener.conn.WriteToUDPAddrPort(payload, src)
		return
	}
}

// handleOwnerDatagram 处理服务端转发给隧道所有者的 UDP 数据报：
// flow_id 为不透明 route_id；重组后写入 127.0.0.1:<本地登记 local_port>，回复原样回显 route_id。
func (r *relayConn) handleOwnerDatagram(h protocol.DatagramHeader, localPort int, data []byte, now time.Time) {
	payload, complete, rerr := r.reassembler.Add(data, now)
	if rerr != nil || !complete {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	rn := r.nets[h.NetworkID]
	if rn == nil {
		r.mu.Unlock()
		return
	}
	reg, own := rn.own[h.ServiceID]
	if !own || reg.Protocol != protocol.ProtocolUDP || reg.LocalPort != localPort {
		r.mu.Unlock()
		return
	}
	f := r.getOrCreateOwnerFlowLocked(ownerUDPKey{nid: h.NetworkID, sid: h.ServiceID, routeID: h.FlowID}, localPort, now)
	r.mu.Unlock()
	if f == nil {
		return
	}
	f.touch(now)
	// 把完整 UDP 载荷作为单个数据报写入本地目标；写失败忽略（UDP）。
	_, _ = f.conn.Write(payload)
}

// getOrCreateOwnerFlowLocked 查找或建立 (network, service, route_id) → 127.0.0.1:local_port 的 UDP 套接字。
func (r *relayConn) getOrCreateOwnerFlowLocked(key ownerUDPKey, localPort int, now time.Time) *ownerUDPFlow {
	if f := r.ownerUDP[key]; f != nil {
		return f
	}
	if len(r.ownerUDP) >= r.maxOwnerRoutes {
		// 先回收空闲 flow；仍满则丢弃新 flow（拒绝新数据报）。
		for k, f := range r.ownerUDP {
			if now.Sub(f.lastSeen()) > r.idleTimeout {
				delete(r.ownerUDP, k)
				f.close()
			}
		}
		if len(r.ownerUDP) >= r.maxOwnerRoutes {
			return nil
		}
	}
	// 目标严格为 IPv4 127.0.0.1 + 本地登记的 local_port。
	peer := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: localPort}
	conn, err := net.DialUDP("udp4", nil, peer)
	if err != nil {
		return nil
	}
	f := &ownerUDPFlow{key: key, conn: conn, localPort: localPort, relay: r}
	f.msgID.Store(randUint32NonZero(nil))
	f.touch(now)
	r.ownerUDP[key] = f
	r.wg.Add(1)
	go func() { defer r.wg.Done(); r.readOwnerUDP(f) }()
	return f
}

// readOwnerUDP 读取本地目标（127.0.0.1:local_port）的回复，分片后以同一 route_id 发回服务端。
func (r *relayConn) readOwnerUDP(f *ownerUDPFlow) {
	defer func() {
		r.mu.Lock()
		if r.ownerUDP[f.key] == f {
			delete(r.ownerUDP, f.key)
		}
		r.mu.Unlock()
		f.close()
	}()
	buf := make([]byte, 65536)
	for {
		n, err := f.conn.Read(buf)
		if err != nil {
			return
		}
		if n > protocol.MaxUDPPayloadSize {
			continue
		}
		now := time.Now()
		f.touch(now)
		msgID := f.msgID.Add(1)
		pkts, ferr := protocol.FragmentUDP(protocol.DatagramHeader{
			FlowID:    f.key.routeID,
			MsgID:     msgID,
			ServiceID: f.key.sid,
			NetworkID: f.key.nid,
		}, buf[:n], r.maxDatagramSize)
		if ferr != nil || len(pkts) == 0 {
			continue
		}
		r.sendDatagrams(pkts)
	}
}
