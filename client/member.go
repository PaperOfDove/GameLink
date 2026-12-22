package client

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

type tcpLocalListener struct {
	key listenerKey
	ln  *net.TCPListener
}

type udpLocalListener struct {
	key  listenerKey
	conn *net.UDPConn
}

// memberSession 是单个成员网络（一张邀请码对应的房间）的客户端会话：
// 先 MEMBER_RESUME（已登记成员）或 MEMBER_JOIN（首次/回退），认证成功后按房间快照
// 在本网络独占的 127.77.x.y 上建立 TCP/UDP 回环监听并转发，断线后按退避重连。
type memberSession struct {
	m        *Manager
	nid      protocol.NetworkID
	loopback netip.Addr // 本网络独占的 127.77.x.y

	preEstablished *memberAuthOutcome // ImportInvite 已完成的首次认证，交给 run 直接使用

	mu              sync.Mutex
	ctx             context.Context
	cancel          context.CancelFunc
	done            chan struct{}
	cc              *controlConn
	connected       bool
	limits          protocol.Limits
	maxDatagramSize int
	idleTimeout     time.Duration
	snapshot        protocol.RoomState
	hasSnapshot     bool
	appliedRevision uint64
	reassembler     *protocol.Reassembler
	closeHint       *Error
	flowIDs         map[uint32]struct{}
	flows           map[memberFlowKey]*memberUDPFlow
	flowByID        map[flowLookup]*memberUDPFlow

	listenMu     sync.Mutex
	tcpListeners map[listenerKey]*tcpLocalListener
	udpListeners map[listenerKey]*udpLocalListener
	listenErrs   map[listenerKey]string
	localConns   map[*net.TCPConn]struct{}
}

func newMemberSession(m *Manager, nid protocol.NetworkID, loopback netip.Addr, est *memberAuthOutcome) *memberSession {
	return &memberSession{
		m:              m,
		nid:            nid,
		loopback:       loopback,
		preEstablished: est,
		done:           make(chan struct{}),
		flowIDs:        make(map[uint32]struct{}),
		flows:          make(map[memberFlowKey]*memberUDPFlow),
		flowByID:       make(map[flowLookup]*memberUDPFlow),
		tcpListeners:   make(map[listenerKey]*tcpLocalListener),
		udpListeners:   make(map[listenerKey]*udpLocalListener),
		listenErrs:     make(map[listenerKey]string),
		localConns:     make(map[*net.TCPConn]struct{}),
	}
}

// start 启动会话循环（调用方：Manager，须持有 m.mu 以串行化启动/关闭）。
func (s *memberSession) start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	s.cancel = cancel
	s.m.wg.Add(1)
	go s.run(ctx)
}

// stop 请求会话停止（取消循环上下文）。调用方随后等待 <-s.done。
func (s *memberSession) stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// onlineConn 返回当前已认证连接（未连接时 ok=false）。
func (s *memberSession) onlineConn() (*controlConn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cc == nil || !s.connected {
		return nil, false
	}
	return s.cc, true
}

func (s *memberSession) handlers() controlHandlers {
	return controlHandlers{
		onRoomState:  s.onRoomState,
		onKicked:     s.onKicked,
		onRoomClosed: s.onRoomClosed,
		onGoingAway:  s.onGoingAway,
	}
}

func (s *memberSession) loopExit() {
	s.mu.Lock()
	s.cc = nil
	s.connected = false
	s.mu.Unlock()
	m := s.m
	m.mu.Lock()
	if m.memberSessions[s.nid] == s {
		delete(m.memberSessions, s.nid)
	}
	m.mu.Unlock()
	close(s.done)
	s.m.wg.Done()
}

func (s *memberSession) setState(state NetworkState, ce *Error) {
	code, msg := "", ""
	var cause error
	if ce != nil {
		code, msg, cause = ce.Code, ce.Message, ce
	}
	now := s.m.nowUnix()
	s.m.rtUpdate(s.nid, EventStatus, func(rt *netRuntime) {
		rt.state = state
		rt.errCode = code
		rt.errMsg = msg
		rt.errCause = cause
		if state != StateOnline {
			rt.connected = false
			rt.hostOnline = false
		}
		rt.updatedAt = now
	})
}

func (s *memberSession) takeHint() *Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.closeHint
	s.closeHint = nil
	return h
}

func (s *memberSession) run(ctx context.Context) {
	defer s.loopExit()
	first := true
	attempt := 0
	// inviteGraceDeadline 是 F2 的有界恢复宽限截止时间（仅在一次认证尝试成功前有效）：
	// 已有历史成员身份、RESUME 未找到后回退 MEMBER_JOIN 却得到 INVITE_INVALID 时启动；
	// 宽限内把它当作可重试瞬态，宽限耗尽后的下一次 INVITE_INVALID 才按原始终态处理。
	var inviteGraceDeadline time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		var est *memberAuthOutcome
		var cerr *Error
		if first && s.preEstablished != nil {
			est = s.preEstablished
			s.preEstablished = nil
			first = false
		} else {
			if first || attempt == 0 {
				s.setState(StateConnecting, nil)
			} else {
				s.setState(StateReconnecting, nil)
			}
			first = false
			est, cerr = s.establish(ctx)
		}
		if cerr != nil {
			if ctx.Err() != nil {
				return
			}
			// F2：自动恢复路径（历史成员 RESUME 未找到 → 回退 JOIN）上的 INVITE_INVALID，
			// 在有限宽限内视为可重试（房主可能正在完成无状态重启后的 INVITE_SET 对账）。
			if cerr.Terminal && cerr.fromResumeFallback && s.m.opts.InviteInvalidGrace > 0 {
				now := s.m.opts.Now()
				if inviteGraceDeadline.IsZero() {
					inviteGraceDeadline = now.Add(s.m.opts.InviteInvalidGrace)
					attempt = 0 // 宽限窗口内从最小退避重新开始，尽快抓住房主完成登记的时机
				}
				if now.Before(inviteGraceDeadline) {
					soft := &Error{
						Code:     protocol.CodeInviteInvalid,
						Message:  "邀请码尚未由房主重新登记（可能正在等待房主重连恢复），将自动重试",
						Terminal: false,
						Err:      cerr.Err,
					}
					s.setState(StateReconnecting, soft)
					delay := s.m.backoffDelay(attempt)
					attempt++
					if !sleepCtx(ctx, delay) {
						return
					}
					continue
				}
				// 宽限耗尽仍未恢复：走下面的终态分支（handleTerminal 置 NeedsInvite 并停止重连）。
			}
			if cerr.Terminal {
				s.handleTerminal(cerr)
				return
			}
			delay := s.m.backoffDelay(attempt)
			attempt++
			if cerr.RetryAfterMS > 0 {
				if d := time.Duration(cerr.RetryAfterMS) * time.Millisecond; d > delay {
					delay = d
				}
			}
			s.setState(StateReconnecting, cerr)
			if !sleepCtx(ctx, delay) {
				return
			}
			continue
		}
		// 认证成功：结束本轮恢复宽限并回到正常在线/重连流程。
		inviteGraceDeadline = time.Time{}
		attempt = 0
		serveErr := s.serve(ctx, est)
		if ctx.Err() != nil {
			return
		}
		ce := s.takeHint()
		if ce == nil {
			ce = classifyMemberClose(serveErr)
		}
		if ce != nil && ce.Terminal {
			s.handleTerminal(ce)
			return
		}
		delay := s.m.backoffDelay(attempt)
		attempt++
		if ce != nil && ce.RetryAfterMS > 0 {
			if d := time.Duration(ce.RetryAfterMS) * time.Millisecond; d > delay {
				delay = d
			}
		}
		s.setState(StateReconnecting, ce)
		if !sleepCtx(ctx, delay) {
			return
		}
	}
}

// establish 读取当前档案与密钥并尝试认证（先 RESUME；必要时按规则回退 JOIN）。
func (s *memberSession) establish(ctx context.Context) (*memberAuthOutcome, *Error) {
	p, ok := s.m.memberParams(s.nid)
	if !ok {
		return nil, newError(ErrCodeNetworkNotFound, "网络档案不存在", true)
	}
	return s.m.establishMember(ctx, p)
}

func (s *memberSession) handleTerminal(ce *Error) {
	m := s.m
	nid := s.nid
	nidStr := nid.String()
	evType := EventType(EventStatus)
	m.mu.Lock()
	if m.flags.Networks == nil {
		m.flags.Networks = map[string]*networkFlags{}
	}
	fl := m.flags.Networks[nidStr]
	if fl == nil {
		fl = &networkFlags{}
		m.flags.Networks[nidStr] = fl
	}
	switch ce.Code {
	case ErrCodeKicked, ErrCodeDeviceRevoked:
		fl.Removed = true
		fl.RemovedReason = ce.Code
		evType = EventKicked
	case ErrCodeRoomClosed, protocol.CodeRoomNotFound:
		fl.RoomClosed = true
		fl.ClosedReason = ce.Code
		evType = EventRoomClosed
	case protocol.CodeInviteExpired, protocol.CodeInviteInvalid:
		fl.NeedsInvite = true
		fl.NeedsInviteReason = ce.Code
	}
	_ = m.store.saveState(m.flags)
	now := m.nowUnix()
	rt := m.runtime[nid]
	if rt == nil {
		rt = &netRuntime{}
		m.runtime[nid] = rt
	}
	rt.state = StateError
	rt.errCode = ce.Code
	rt.errMsg = ce.Message
	rt.errCause = ce
	rt.connected = false
	rt.online = false
	rt.hostOnline = false
	rt.listening = nil
	rt.listenErrs = nil
	rt.updatedAt = now
	m.notifyLocked()
	m.emitLocked(Event{Type: evType, NetworkID: nidStr, At: now, Message: ce.Message})
	m.mu.Unlock()
}

// serve 在一条已认证连接上运行：启动数据报接收、按快照建立回环监听、等待连接关闭。
func (s *memberSession) serve(ctx context.Context, est *memberAuthOutcome) error {
	m := s.m
	cc := est.cc
	nid := s.nid
	now := m.nowUnix()
	maxD := est.limits.MaxDatagramSize
	if maxD < protocol.HardMinDatagramSize || maxD > protocol.MaxRelayDatagramSize {
		maxD = protocol.MaxRelayDatagramSize
	}
	idle := time.Duration(est.limits.UDPFlowIdleSeconds)*time.Second + m.opts.UDPIdleGrace

	fresh := freshSnapshot(est.auth.Room)
	s.mu.Lock()
	s.cc = cc
	s.connected = true
	s.limits = est.limits
	s.maxDatagramSize = maxD
	s.idleTimeout = idle
	s.reassembler = protocol.NewReassembler(protocol.ReassemblerOptions{MaxInFlight: 128, Timeout: protocol.DefaultReassemblyTimeout})
	s.closeHint = nil
	s.snapshot = fresh
	s.hasSnapshot = true
	s.appliedRevision = fresh.Revision
	s.mu.Unlock()

	// 运行态先记录连接与初始快照（重置修订基线，接受认证响应中的完整快照）。
	// 必须在安装事件回调/回放暂存事件之前完成：认证响应之后、回调安装之前到达的
	// EVENT_ROOM_STATE（例如房主随后 ROOM_OPEN 的广播，revision 更高、host_online=true）
	// 会在回放时应用；若运行态基线晚于回放写入，会把更高的修订覆盖回认证快照的旧值，
	// 导致成员一直显示“房主离线”（观察到 revision 7/HostOnline=false 覆盖 rev8/true 的竞态）。
	m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.connected = true
		rt.online = false
		rt.state = StateConnecting
		rt.errCode = ""
		rt.errMsg = ""
		rt.errCause = nil
		rt.lastConnectedAt = now
		rt.hasSnapshot = true
		rt.snapshot = freshSnapshot(fresh)
		rt.appliedRevision = fresh.Revision
		rt.hostOnline = fresh.HostOnline
		rt.listening = nil
		rt.listenErrs = nil
		rt.updatedAt = now
	})

	// 先绑定 s.cc、再写入运行态基线，最后安装事件回调并回放暂存事件：
	// 回调按 from == s.cc 判定来源，memberApplyRoom 依据运行态已建立的修订基线只接受更高修订。
	cc.setHandlers(s.handlers())

	// 认证成功：持久化 member_id，清除本地的被移出/需邀请码/房间关闭标志。
	m.onMemberAuthSuccess(nid, est.auth.MemberID)

	go s.datagramLoop(cc)
	s.reconcileListeners(cc)
	m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.state = StateOnline
		rt.connected = true
		rt.online = true
		rt.errCode = ""
		rt.errMsg = ""
		rt.errCause = nil
		rt.hostOnline = rt.hasSnapshot && rt.snapshot.HostOnline
		rt.updatedAt = m.nowUnix()
	})

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			cc.closeQuietly("client stopping")
			<-cc.closed
			s.cleanupConn(cc)
			return ctx.Err()
		case <-cc.closed:
			s.cleanupConn(cc)
			return cc.closedError()
		case t := <-ticker.C:
			s.mu.Lock()
			if s.cc == cc {
				s.expireFlowsLocked(t)
			}
			s.mu.Unlock()
			s.reconcileListeners(cc)
		}
	}
}

// cleanupConn 在连接断开/停止时释放全部本机监听与活动本地连接、UDP flow。
func (s *memberSession) cleanupConn(cc *controlConn) {
	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		return
	}
	s.cc = nil
	s.connected = false
	tcpLs := s.tcpListeners
	s.tcpListeners = make(map[listenerKey]*tcpLocalListener)
	udpLs := s.udpListeners
	s.udpListeners = make(map[listenerKey]*udpLocalListener)
	s.listenErrs = make(map[listenerKey]string)
	conns := s.localConns
	s.localConns = make(map[*net.TCPConn]struct{})
	s.flows = make(map[memberFlowKey]*memberUDPFlow)
	s.flowByID = make(map[flowLookup]*memberUDPFlow)
	s.flowIDs = make(map[uint32]struct{})
	s.reassembler = nil
	s.mu.Unlock()

	for _, ln := range tcpLs {
		_ = ln.ln.Close()
	}
	for _, ln := range udpLs {
		_ = ln.conn.Close()
	}
	for c := range conns {
		_ = c.Close()
	}
	s.m.rtUpdate(s.nid, EventStatus, func(rt *netRuntime) {
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.listening = nil
		rt.listenErrs = nil
		rt.updatedAt = s.m.nowUnix()
	})
}

// ---- 事件回调（控制连接读循环中调用；不得阻塞）----

func (s *memberSession) onRoomState(from *controlConn, room protocol.RoomState) {
	if room.NetworkID != s.nid {
		return
	}
	s.mu.Lock()
	if s.cc != from {
		s.mu.Unlock()
		return
	}
	if s.hasSnapshot && room.Revision <= s.appliedRevision {
		s.mu.Unlock()
		return
	}
	fresh := freshSnapshot(room)
	s.snapshot = fresh
	s.hasSnapshot = true
	s.appliedRevision = fresh.Revision
	s.mu.Unlock()
	if s.m.memberApplyRoom(s.nid, room) {
		go s.reconcileListeners(from)
	}
}

func (s *memberSession) onKicked(from *controlConn, ev protocol.KickedEvent) {
	if ev.NetworkID != s.nid {
		return
	}
	s.mu.Lock()
	if s.cc == from {
		s.closeHint = &Error{Code: ErrCodeKicked, Message: "你已被房主移出该网络，已停止自动重连；请联系房主获取新的邀请码后重新导入", Terminal: true}
	}
	s.mu.Unlock()
}

func (s *memberSession) onRoomClosed(from *controlConn, ev protocol.RoomClosedEvent) {
	if ev.NetworkID != s.nid {
		return
	}
	s.mu.Lock()
	if s.cc == from {
		s.closeHint = &Error{Code: ErrCodeRoomClosed, Message: "房主已关闭房间，已停止自动重连；如需再次加入请联系房主获取新的邀请码", Terminal: true}
	}
	s.mu.Unlock()
}

func (s *memberSession) onGoingAway(from *controlConn, ev protocol.GoingAwayEvent) {
	s.mu.Lock()
	if s.cc == from {
		ms := ev.ReconnectAfterMS
		if ms < 0 {
			ms = 0
		}
		s.closeHint = &Error{Code: ErrCodeServerRestarting, Message: "服务器正在维护或已重启，客户端将自动重连", Terminal: false, RetryAfterMS: ms}
	}
	s.mu.Unlock()
}

// classifyMemberClose 分类成员连接关闭：返回 nil 或 Terminal=false 表示普通断开（可重连）。
func classifyMemberClose(err error) *Error {
	if err == nil {
		return nil
	}
	code, _, remote, ok := appErrorOf(err)
	if !ok || !remote {
		return nil
	}
	switch code {
	case protocol.ConnErrKicked:
		return &Error{Code: ErrCodeKicked, Message: "你已被房主移出该网络，已停止自动重连；请联系房主获取新的邀请码后重新导入", Terminal: true, Err: err}
	case protocol.ConnErrRoomClosed:
		return &Error{Code: ErrCodeRoomClosed, Message: "房主已关闭房间，已停止自动重连；如需再次加入请联系房主获取新的邀请码", Terminal: true, Err: err}
	case protocol.ConnErrGoingAway:
		return &Error{Code: ErrCodeServerRestarting, Message: "服务器正在维护或已重启，客户端将自动重连", Terminal: false, Err: err}
	case protocol.ConnErrProtocolError:
		return &Error{Code: ErrCodeProtocolError, Message: "服务端以协议错误关闭了连接", Terminal: true, Err: err}
	case protocol.ConnErrAuthFailed:
		return &Error{Code: protocol.CodeUnauthorized, Message: "认证失败，连接已被服务端关闭", Terminal: true, Err: err}
	case protocol.ConnErrServerBusy:
		return &Error{Code: protocol.CodeServerBusy, Message: apiErrorText(protocol.CodeServerBusy), Terminal: false, Err: err}
	case protocol.ConnErrRateLimited:
		return &Error{Code: protocol.CodeRateLimited, Message: "已被服务端限流断开，稍后自动重连", Terminal: false, Err: err}
	default:
		return nil
	}
}

// desiredListenerServices 从房间快照提取合法服务，按 (protocol, external_port) 作为监听键；
// 非法服务（例如端口越界、协议未知）被忽略，绝不据此在回环地址之外监听。
func desiredListenerServices(services []protocol.Service) map[listenerKey]protocol.Service {
	out := make(map[listenerKey]protocol.Service)
	sorted := make([]protocol.Service, len(services))
	copy(sorted, services)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ServiceID.String() < sorted[j].ServiceID.String() })
	for _, svc := range sorted {
		if err := svc.Validate(); err != nil {
			continue
		}
		key := listenerKey{Protocol: svc.Protocol, ExternalPort: svc.ExternalPort}
		if _, dup := out[key]; dup {
			continue
		}
		out[key] = svc
	}
	return out
}

// listenerServiceLocked 返回快照中与监听键匹配的合法服务（调用方持有 s.mu）。
func listenerServiceLocked(snapshot protocol.RoomState, key listenerKey) (protocol.Service, bool) {
	for _, svc := range snapshot.Services {
		if svc.Protocol != key.Protocol || svc.ExternalPort != key.ExternalPort {
			continue
		}
		if err := svc.Validate(); err != nil {
			continue
		}
		return svc, true
	}
	return protocol.Service{}, false
}

func (s *memberSession) recordListenError(cc *controlConn, key listenerKey, err error) {
	s.mu.Lock()
	if s.cc == cc {
		s.listenErrs[key] = shortDetail(err.Error())
	}
	s.mu.Unlock()
}

// reconcileListeners 按当前房间快照增量调整回环监听：
//   - 仅绑定本网络独占的 127.77.x.y + 快照中的 external_port，协议取自快照；
//   - 服务删除/协议或端口变化时关闭旧监听并回收其 UDP flow；
//   - 同一电脑不同网络使用不同 127.77.x.y，因此相同端口可在各自地址上并行监听；
//   - 监听失败（如端口被其他程序占用）记录到 ListenErrors，并随每秒重试自动恢复。
func (s *memberSession) reconcileListeners(cc *controlConn) {
	s.listenMu.Lock()
	defer s.listenMu.Unlock()
	m := s.m

	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		return
	}
	desired := desiredListenerServices(s.snapshot.Services)

	// 回收不再存在的服务的 UDP flow（服务被删除/修改）。
	liveUDP := make(map[protocol.ServiceID]struct{})
	for _, svc := range desired {
		if svc.Protocol == protocol.ProtocolUDP {
			liveUDP[svc.ServiceID] = struct{}{}
		}
	}
	for k, f := range s.flows {
		if _, ok := liveUDP[f.serviceID]; !ok {
			delete(s.flows, k)
			delete(s.flowByID, flowLookup{ServiceID: f.serviceID, FlowID: f.flowID})
			delete(s.flowIDs, f.flowID)
		}
	}

	var closeTCP []*tcpLocalListener
	var closeUDP []*udpLocalListener
	for k, ln := range s.tcpListeners {
		if _, ok := desired[k]; !ok || k.Protocol != protocol.ProtocolTCP {
			delete(s.tcpListeners, k)
			closeTCP = append(closeTCP, ln)
		}
	}
	for k, ln := range s.udpListeners {
		if _, ok := desired[k]; !ok || k.Protocol != protocol.ProtocolUDP {
			delete(s.udpListeners, k)
			closeUDP = append(closeUDP, ln)
		}
	}
	for k := range s.listenErrs {
		if _, ok := desired[k]; !ok {
			delete(s.listenErrs, k)
		}
	}
	loopback := s.loopback
	s.mu.Unlock()

	for _, ln := range closeTCP {
		_ = ln.ln.Close()
	}
	for _, ln := range closeUDP {
		_ = ln.conn.Close()
	}

	// 建立缺失的监听（仅 127.77.0.0/16 内本网络的地址）。
	for key, svc := range desired {
		s.mu.Lock()
		if s.cc != cc {
			s.mu.Unlock()
			return
		}
		_, hasTCP := s.tcpListeners[key]
		_, hasUDP := s.udpListeners[key]
		s.mu.Unlock()
		if hasTCP || hasUDP {
			continue
		}
		addr := netip.AddrPortFrom(loopback, uint16(svc.ExternalPort))
		switch key.Protocol {
		case protocol.ProtocolTCP:
			ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(addr))
			if err != nil {
				s.recordListenError(cc, key, err)
				continue
			}
			tl := &tcpLocalListener{key: key, ln: ln}
			s.mu.Lock()
			if s.cc != cc {
				s.mu.Unlock()
				_ = ln.Close()
				return
			}
			s.tcpListeners[key] = tl
			delete(s.listenErrs, key)
			s.mu.Unlock()
			go s.tcpAcceptLoop(cc, tl)
		case protocol.ProtocolUDP:
			conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(addr))
			if err != nil {
				s.recordListenError(cc, key, err)
				continue
			}
			ul := &udpLocalListener{key: key, conn: conn}
			s.mu.Lock()
			if s.cc != cc {
				s.mu.Unlock()
				_ = conn.Close()
				return
			}
			s.udpListeners[key] = ul
			delete(s.listenErrs, key)
			s.mu.Unlock()
			go s.udpReadLoop(cc, ul)
		}
	}

	// 汇总监听状态到运行态（供状态查询/GUI 展示）。
	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		return
	}
	listening := make(map[listenerKey]bool, len(desired))
	for k := range desired {
		_, a := s.tcpListeners[k]
		_, b := s.udpListeners[k]
		listening[k] = a || b
	}
	errs := make(map[listenerKey]string, len(s.listenErrs))
	for k, e := range s.listenErrs {
		errs[k] = e
	}
	s.mu.Unlock()
	m.rtUpdate(s.nid, EventStatus, func(rt *netRuntime) {
		if !rt.connected {
			return
		}
		rt.listening = listening
		rt.listenErrs = errs
		rt.updatedAt = m.nowUnix()
	})
}

// tcpAcceptLoop 接受本网络回环地址上的本地 TCP 连接并启动中继。
func (s *memberSession) tcpAcceptLoop(cc *controlConn, tl *tcpLocalListener) {
	for {
		conn, err := tl.ln.AcceptTCP()
		if err != nil {
			return
		}
		ra, ok := conn.RemoteAddr().(*net.TCPAddr)
		if !ok || !ra.IP.IsLoopback() {
			_ = conn.Close()
			continue
		}
		s.mu.Lock()
		if s.cc != cc {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		svc, found := listenerServiceLocked(s.snapshot, tl.key)
		if found && svc.Protocol == protocol.ProtocolTCP {
			s.localConns[conn] = struct{}{}
		}
		s.mu.Unlock()
		if !found || svc.Protocol != protocol.ProtocolTCP {
			_ = conn.Close()
			continue
		}
		go s.handleLocalTCP(cc, conn, svc)
	}
}

// handleLocalTCP 为一条本地 TCP 连接打开一条 QUIC 双向流并转发。
// 前导帧只携带 network_id / service_id / protocol，不携带任何目标主机或端口。
func (s *memberSession) handleLocalTCP(cc *controlConn, conn *net.TCPConn, svc protocol.Service) {
	defer func() {
		s.mu.Lock()
		delete(s.localConns, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()
	openCtx, cancel := context.WithTimeout(cc.ctx(), relayStreamOpenTimeout)
	stream, err := cc.conn.OpenStreamSync(openCtx)
	cancel()
	if err != nil {
		return
	}
	frame, ferr := streamHelloFrame(protocol.StreamHello{
		NetworkID: s.nid,
		ServiceID: svc.ServiceID,
		Protocol:  protocol.ProtocolTCP,
	})
	if ferr != nil {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		return
	}
	_ = stream.SetWriteDeadline(time.Now().Add(relayStreamOpenTimeout))
	if werr := protocol.WriteFrame(stream, frame); werr != nil {
		_ = stream.SetWriteDeadline(time.Time{})
		var se *quic.StreamError
		if errors.As(werr, &se) {
			stream.CancelRead(se.ErrorCode)
		} else {
			resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		}
		return
	}
	_ = stream.SetWriteDeadline(time.Time{})
	s.mu.Lock()
	active := s.cc == cc
	s.mu.Unlock()
	if !active {
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	// 双向转发 + 半关闭传播；流被重置时根据错误码中止本地连接。
	bridgeStreamTCP(stream, conn)
}
