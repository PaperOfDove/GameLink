package client

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// errNoActiveNets 表示当前房主连接上已没有任何需要托管的网络，循环应退出并停止连接。
var errNoActiveNets = errors.New("client: no active host networks")

// hostNet 是 hostSession 中单个被托管房间的运行态。
type hostNet struct {
	nid     protocol.NetworkID
	online  bool // 本连接内房间已打开并完成对账
	errCode string
	errMsg  string
}

// hostSession 管理与单个服务器地址之间的房主 QUIC 连接：认证、房间对账、重连，
// 以及该连接上服务端发起的中继流与数据报。同一服务器的多个房主网络共享一条连接。
type hostSession struct {
	m          *Manager
	serverAddr string

	mu         sync.Mutex
	stopping   bool
	running    bool
	loopCancel context.CancelFunc
	wakeCh     chan struct{}
	cc         *controlConn
	connected  bool
	serverTime int64
	limits     protocol.Limits
	nets       map[protocol.NetworkID]*hostNet
	udp        *hostUDP
	localConns map[*net.TCPConn]struct{}
	retryAfter time.Duration
}

func newHostSession(m *Manager, addr string) *hostSession {
	return &hostSession{
		m:          m,
		serverAddr: addr,
		wakeCh:     make(chan struct{}, 1),
		nets:       make(map[protocol.NetworkID]*hostNet),
		localConns: make(map[*net.TCPConn]struct{}),
	}
}

func (s *hostSession) handlers() controlHandlers {
	return controlHandlers{
		onRoomState: s.onRoomState,
		onGoingAway: s.onGoingAway,
	}
}

// addNetwork 把（重新）启动某个房主网络；若会话已在线则唤醒循环立即对账。
func (s *hostSession) addNetwork(nid protocol.NetworkID) {
	s.mu.Lock()
	n := s.nets[nid]
	if n != nil && n.online && s.connected {
		s.mu.Unlock()
		return
	}
	if n == nil {
		n = &hostNet{nid: nid}
		s.nets[nid] = n
	}
	n.online = false
	n.errCode = ""
	n.errMsg = ""
	// 在启动/唤醒连接循环之前，同步把该网络的运行态重置为“连接中”并清空上次失败残留的
	// 终态错误与 errCause（F1：更正建房密钥后重连时，避免 WaitReady 立即读到过期的 UNAUTHORIZED）。
	// 已在线且已连接的幂等路径已在上面提前返回，不会破坏现有会话。
	s.m.resetRuntimeForConnect(nid)
	s.ensureLoopLocked()
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
	s.mu.Unlock()
}

// removeNetwork 从本会话移除一个网络；若已无网络，循环会关闭连接并退出。
func (s *hostSession) removeNetwork(nid protocol.NetworkID) {
	s.mu.Lock()
	delete(s.nets, nid)
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
	s.mu.Unlock()
}

// ensureLoopLocked 在需要时启动连接循环（调用方持有 s.mu）。
func (s *hostSession) ensureLoopLocked() {
	if s.running || s.stopping || s.m.closedForSessions() {
		return
	}
	s.running = true
	ctx, cancel := context.WithCancel(context.Background())
	s.loopCancel = cancel
	s.m.wg.Add(1)
	go s.runLoop(ctx)
}

// shutdown 停止会话循环并关闭当前连接（Manager.Close 调用）。
func (s *hostSession) shutdown() {
	s.mu.Lock()
	s.stopping = true
	cancel := s.loopCancel
	cc := s.cc
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cc != nil {
		cc.closeQuietly("client closing")
	}
}

func (s *hostSession) hasNets() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.nets) > 0
}

func (s *hostSession) netList() []protocol.NetworkID {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]protocol.NetworkID, 0, len(s.nets))
	for nid := range s.nets {
		out = append(out, nid)
	}
	return out
}

func (s *hostSession) takeRetryAfter() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.retryAfter
	s.retryAfter = 0
	return d
}

// onlineConn 返回可用于该房间操作的控制连接（仅当本连接上该房间已就绪）。
func (s *hostSession) onlineConn(nid protocol.NetworkID) (*controlConn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cc == nil || !s.connected {
		return nil, false
	}
	n := s.nets[nid]
	if n == nil || !n.online {
		return nil, false
	}
	return s.cc, true
}

// loopExit 在连接循环退出时调用（ctx 为循环上下文）。
func (s *hostSession) loopExit(ctx context.Context) {
	s.mu.Lock()
	s.running = false
	s.loopCancel = nil
	s.cc = nil
	s.connected = false
	restart := len(s.nets) > 0 && !s.stopping && ctx.Err() == nil && !s.m.closedForSessions()
	if restart {
		s.ensureLoopLocked()
	}
	s.mu.Unlock()
	s.m.wg.Done()
}

// setSessionState 把本会话全部网络的状态设为 state（connected=false）。
func (s *hostSession) setSessionState(state NetworkState, code, msg string) {
	nids := s.netList()
	now := s.m.nowUnix()
	for _, nid := range nids {
		s.m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
			rt.state = state
			rt.connected = false
			rt.online = false
			rt.hostOnline = false
			rt.errCode = code
			rt.errMsg = msg
			rt.errCause = nil // 连接/重连阶段重新开始：不保留旧终态的错误链
			rt.updatedAt = now
		})
	}
}

// failAll 把全部网络标记为终态错误并清空托管列表，循环随后退出。
func (s *hostSession) failAll(ce *Error) {
	nids := s.netList()
	now := s.m.nowUnix()
	s.mu.Lock()
	s.nets = make(map[protocol.NetworkID]*hostNet)
	s.connected = false
	s.mu.Unlock()
	for _, nid := range nids {
		s.m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
			rt.state = StateError
			rt.connected = false
			rt.online = false
			rt.hostOnline = false
			rt.errCode = ce.Code
			rt.errMsg = ce.Message
			rt.errCause = ce
			rt.updatedAt = now
		})
	}
}

func (s *hostSession) sleep(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return ctx.Err() == nil
		case <-ctx.Done():
			return false
		case <-s.wakeCh:
			if !s.hasNets() {
				return false
			}
			// 被新网络唤醒但退避计时未到：继续等待剩余时间。
		}
	}
}

func (s *hostSession) runLoop(ctx context.Context) {
	defer s.loopExit(ctx)
	attempt := 0
	failedOnce := false
	for {
		if ctx.Err() != nil || !s.hasNets() {
			return
		}
		if !failedOnce {
			s.setSessionState(StateConnecting, "", "")
		}
		cc, sh, cerr := s.connect(ctx)
		if cerr != nil {
			if ctx.Err() != nil || !s.hasNets() {
				return
			}
			if cerr.Terminal {
				s.failAll(cerr)
				return
			}
			failedOnce = true
			delay := s.m.backoffDelay(attempt)
			attempt++
			if cerr.RetryAfterMS > 0 {
				if d := time.Duration(cerr.RetryAfterMS) * time.Millisecond; d > delay {
					delay = d
				}
			}
			s.setSessionState(StateReconnecting, cerr.Code, cerr.Message)
			if !s.sleep(ctx, delay) {
				return
			}
			continue
		}
		attempt = 0
		failedOnce = true
		s.attach(cc, sh)
		s.reconcileAll(ctx, cc, sh)
		if ctx.Err() != nil {
			cc.closeQuietly("client stopping")
			s.afterDisconnect(cc)
			return
		}
		if !s.hasNets() {
			cc.closeQuietly("no networks")
			s.afterDisconnect(cc)
			return
		}
		go s.acceptRelays(cc)
		go s.receiveHostDatagrams(cc)

		ticker := time.NewTicker(2 * time.Second)
		err := s.waitOnline(ctx, cc, sh, ticker)
		ticker.Stop()
		s.afterDisconnect(cc)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errNoActiveNets) || !s.hasNets() {
			return
		}
		// 连接断开：区分终态（协议错误/认证失败）与可重连的普通断开。
		if term := classifyHostClose(err); term != nil && term.Terminal {
			s.failAll(term)
			return
		}
		delay := s.m.backoffDelay(attempt)
		attempt++
		if hint := s.takeRetryAfter(); hint > delay {
			delay = hint
		}
		code, msg := "", ""
		if ce := classifyHostClose(err); ce != nil {
			code, msg = ce.Code, ce.Message
		}
		s.setSessionState(StateReconnecting, code, msg)
		if !s.sleep(ctx, delay) {
			return
		}
	}
}

// connect 拨号（固定指纹）→ HELLO → HOST_AUTH。返回 *Error 表示已分类失败。
func (s *hostSession) connect(ctx context.Context) (*controlConn, protocol.ServerHelloData, *Error) {
	var sh protocol.ServerHelloData
	fp, hostKey, ok := s.m.hostCredentials(s.serverAddr)
	if !ok || fp.IsZero() {
		return nil, sh, newError(ErrCodeFingerprintNotConfirmed, "尚未完成服务器指纹确认，请先核对并固定服务器指纹", true)
	}
	raw, perr := protocol.ParseHostKey(hostKey)
	if perr != nil {
		return nil, sh, newError(ErrCodeInvalidHostKey, "建房密钥格式不正确或未配置", true)
	}
	priv, _ := protocol.DeriveHostKeyPair(raw)

	attemptCtx, cancel := context.WithTimeout(ctx, s.m.opts.ConnectTimeout)
	defer cancel()
	cc, hello, err := dialControl(attemptCtx, s.serverAddr, fp, protocol.RoleHost, s.handlers())
	sh = hello
	if err != nil {
		return nil, sh, asClientError(err, ctx)
	}
	// 只把签名发给服务端，不发送建房密钥明文。
	sig := protocol.SignHostAuth(priv, sh.Nonce)
	authCtx, acancel := context.WithTimeout(attemptCtx, s.m.opts.RequestTimeout)
	_, aerr := callData[protocol.HostAuthData](cc, authCtx, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: sig})
	acancel()
	if aerr != nil {
		cc.closeQuietly("host auth failed")
		ce := asClientError(aerr, ctx)
		if ce.Code == protocol.CodeAlreadyAuthenticated || ce.Code == protocol.CodeUnauthorized {
			ce.Terminal = true
			if ce.Code == protocol.CodeUnauthorized {
				ce.Message = "房主认证失败：建房密钥与该服务器不匹配"
			}
		}
		return nil, sh, ce
	}
	return cc, sh, nil
}

// attach 记录新建立的连接并为每个网络重置运行态（随后由 reconcileAll 逐个就绪）。
func (s *hostSession) attach(cc *controlConn, sh protocol.ServerHelloData) {
	now := s.m.nowUnix()
	s.mu.Lock()
	s.cc = cc
	s.connected = true
	s.serverTime = sh.ServerTime
	s.limits = sh.Limits
	s.udp = newHostUDP(s, cc, sh.Limits)
	s.retryAfter = 0
	nids := make([]protocol.NetworkID, 0, len(s.nets))
	for nid, n := range s.nets {
		n.online = false
		n.errCode = ""
		n.errMsg = ""
		nids = append(nids, nid)
	}
	s.mu.Unlock()
	for _, nid := range nids {
		s.m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
			rt.state = StateConnecting
			rt.connected = true
			rt.online = false
			rt.hostOnline = false
			rt.errCode = ""
			rt.errMsg = ""
			rt.errCause = nil
			rt.lastConnectedAt = now
			rt.updatedAt = now
		})
	}
}

// afterDisconnect 清理连接相关的本机资源（UDP 套接字、到本地目标的 TCP 连接）。
func (s *hostSession) afterDisconnect(cc *controlConn) {
	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		return
	}
	s.cc = nil
	s.connected = false
	udp := s.udp
	s.udp = nil
	conns := s.localConns
	s.localConns = make(map[*net.TCPConn]struct{})
	for _, n := range s.nets {
		n.online = false
		n.errCode = ""
		n.errMsg = ""
	}
	s.mu.Unlock()
	if udp != nil {
		udp.closeAll()
	}
	for c := range conns {
		_ = c.Close()
	}
}

// reconcileAll 对所有尚未就绪的网络执行 ROOM_OPEN + 服务/邀请码对账。
func (s *hostSession) reconcileAll(ctx context.Context, cc *controlConn, sh protocol.ServerHelloData) {
	for _, nid := range s.netList() {
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		n := s.nets[nid]
		need := n != nil && !n.online
		s.mu.Unlock()
		if need {
			s.reconcileNet(ctx, cc, sh, nid)
		}
	}
}

// retryPending 重试处于可重试错误（限流、房间暂时不存在等）的网络。
func (s *hostSession) retryPending(ctx context.Context, cc *controlConn, sh protocol.ServerHelloData) {
	for _, nid := range s.netList() {
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		n := s.nets[nid]
		need := n != nil && !n.online && (n.errCode == "" || isRetryableHostCode(n.errCode))
		s.mu.Unlock()
		if need {
			s.reconcileNet(ctx, cc, sh, nid)
		}
	}
}

func isRetryableHostCode(code string) bool {
	switch code {
	case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy, protocol.CodeRoomNotFound, ErrCodeTimeout, ErrCodeNetwork, ErrCodeConnectionLost:
		return true
	}
	return false
}

func (s *hostSession) waitOnline(ctx context.Context, cc *controlConn, sh protocol.ServerHelloData, ticker *time.Ticker) error {
	for {
		select {
		case <-ctx.Done():
			cc.closeQuietly("client stopping")
			return ctx.Err()
		case <-cc.closed:
			return cc.closedError()
		case <-s.wakeCh:
			if !s.hasNets() {
				cc.closeQuietly("no networks")
				return errNoActiveNets
			}
			s.reconcileAll(ctx, cc, sh)
			if !s.hasNets() {
				cc.closeQuietly("no networks")
				return errNoActiveNets
			}
		case <-ticker.C:
			s.retryPending(ctx, cc, sh)
		}
	}
}

// reconcileFail 处理对账过程中的失败：协议/API 终态错误 → 网络进入 error 状态；
// 限流等可重试错误 → 留待 retryPending；传输层错误 → 保持未在线，等连接关闭后统一重连。
func (s *hostSession) reconcileFail(nid protocol.NetworkID, err error) {
	var ce *Error
	var apiErr *protocol.APIError
	switch {
	case errors.As(err, &ce):
		// 已是分类错误
	case errors.As(err, &apiErr):
		ce = mapAPIError(apiErr)
		if !ce.Terminal {
			// 可重试
		}
	default:
		s.mu.Lock()
		if n := s.nets[nid]; n != nil {
			n.online = false
		}
		s.mu.Unlock()
		return
	}
	if isRetryableHostCode(ce.Code) {
		ce.Terminal = false
	}
	now := s.m.nowUnix()
	s.mu.Lock()
	if n := s.nets[nid]; n != nil {
		n.online = false
		n.errCode = ce.Code
		n.errMsg = ce.Message
	}
	s.mu.Unlock()
	s.m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.online = false
		rt.hostOnline = false
		rt.errCode = ce.Code
		rt.errMsg = ce.Message
		rt.errCause = ce
		rt.updatedAt = now
		if ce.Terminal {
			rt.state = StateError
		}
	})
}

// reconcileNet 对单个房间执行 §5.2 的房主对账：ROOM_OPEN → SERVICE_SET（本地全部）→
// SERVICE_DELETE（服务端快照中本地已不存在）→ INVITE_SET（本地持有且未过期）。
func (s *hostSession) reconcileNet(ctx context.Context, cc *controlConn, sh protocol.ServerHelloData, nid protocol.NetworkID) {
	m := s.m
	name, services, inviteKey, inviteProf, ok := m.hostDesired(nid)
	if !ok {
		return
	}
	call := func(reqType protocol.MessageType, req any) (protocol.RoomData, error) {
		c, cancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
		defer cancel()
		return callData[protocol.RoomData](cc, c, reqType, req)
	}
	var dropIDs []protocol.ServiceID
	dropAll := func() { s.dropUDPServices(nid, dropIDs) }

	// 1. ROOM_OPEN（创建或恢复/接管房间；reset 快照修订基线）。
	data, err := call(protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: name})
	if err != nil {
		s.reconcileFail(nid, err)
		return
	}
	snap := data.Room
	dropIDs = append(dropIDs, m.hostApplyRoom(nid, snap, true)...)

	// 2. SERVICE_SET：幂等 upsert 本地声明的全部服务。
	localByID := make(map[protocol.ServiceID]protocol.Service, len(services))
	for _, svc := range services {
		if ctx.Err() != nil {
			s.reconcileFail(nid, ctx.Err())
			dropAll()
			return
		}
		localByID[svc.ServiceID] = svc
		d, err := call(protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid, Service: svc})
		if err != nil {
			s.reconcileFail(nid, err)
			dropAll()
			return
		}
		snap = d.Room
		dropIDs = append(dropIDs, m.hostApplyRoom(nid, snap, false)...)
	}

	// 3. SERVICE_DELETE：服务端快照中本地已不存在的服务。
	for _, rs := range snap.Services {
		if _, exists := localByID[rs.ServiceID]; exists {
			continue
		}
		if ctx.Err() != nil {
			s.reconcileFail(nid, ctx.Err())
			dropAll()
			return
		}
		d, err := call(protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: nid, ServiceID: rs.ServiceID})
		if err != nil {
			var apiErr *protocol.APIError
			if errors.As(err, &apiErr) && apiErr.Code == protocol.CodeServiceNotFound {
				continue
			}
			s.reconcileFail(nid, err)
			dropAll()
			return
		}
		snap = d.Room
		dropIDs = append(dropIDs, m.hostApplyRoom(nid, snap, false)...)
	}

	// 4. INVITE_SET：本地持有当前邀请密钥且未过期（或长期）时按同一 key_hash 与 expires_at 重新登记；
	//    已过期则跳过（等待房主生成新邀请码）。
	if !inviteKey.IsZero() && inviteProf != nil && (inviteProf.ExpiresAt == 0 || inviteProf.ExpiresAt > sh.ServerTime) {
		if ctx.Err() != nil {
			s.reconcileFail(nid, ctx.Err())
			dropAll()
			return
		}
		d, err := call(protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nid, KeyHash: inviteKey.Hash(), ExpiresAt: inviteProf.ExpiresAt})
		if err != nil {
			s.reconcileFail(nid, err)
			dropAll()
			return
		}
		snap = d.Room
		dropIDs = append(dropIDs, m.hostApplyRoom(nid, snap, false)...)
	}

	// 5. 全部完成：标记在线。
	now := m.nowUnix()
	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		dropAll()
		return
	}
	n := s.nets[nid]
	if n == nil {
		s.mu.Unlock()
		dropAll()
		return
	}
	n.online = true
	n.errCode = ""
	n.errMsg = ""
	s.mu.Unlock()
	m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.state = StateOnline
		rt.connected = true
		rt.online = true
		rt.hostOnline = true
		rt.errCode = ""
		rt.errMsg = ""
		rt.errCause = nil
		rt.lastConnectedAt = now
		rt.updatedAt = now
		if !rt.hasSnapshot || rt.appliedRevision < snap.Revision {
			rt.hasSnapshot = true
			rt.snapshot = freshSnapshot(snap)
			rt.appliedRevision = snap.Revision
		}
	})
	dropAll()
}

// onRoomState 处理 EVENT_ROOM_STATE（房主视角：按 revision 只应用更高修订）。
func (s *hostSession) onRoomState(from *controlConn, room protocol.RoomState) {
	s.mu.Lock()
	if s.cc != from {
		s.mu.Unlock()
		return
	}
	n := s.nets[room.NetworkID]
	online := n != nil && n.online
	s.mu.Unlock()
	if !online {
		return
	}
	if dropIDs := s.m.hostApplyRoom(room.NetworkID, room, false); len(dropIDs) > 0 {
		s.dropUDPServices(room.NetworkID, dropIDs)
	}
}

func (s *hostSession) onGoingAway(from *controlConn, ev protocol.GoingAwayEvent) {
	s.mu.Lock()
	if s.cc == from && ev.ReconnectAfterMS > 0 {
		s.retryAfter = time.Duration(ev.ReconnectAfterMS) * time.Millisecond
	}
	s.mu.Unlock()
}

// classifyHostClose 分类房主连接关闭原因：返回 nil 或 Terminal=false 表示可重连。
func classifyHostClose(err error) *Error {
	if err == nil {
		return nil
	}
	code, _, remote, ok := appErrorOf(err)
	if !ok || !remote {
		return nil
	}
	switch code {
	case protocol.ConnErrGoingAway:
		return &Error{Code: ErrCodeServerRestarting, Message: "服务器正在维护或已重启，客户端将自动重连", Terminal: false, Err: err}
	case protocol.ConnErrProtocolError:
		return &Error{Code: ErrCodeProtocolError, Message: "服务端以协议错误关闭了连接", Terminal: true, Err: err}
	case protocol.ConnErrAuthFailed:
		return &Error{Code: protocol.CodeUnauthorized, Message: "房主认证失败：建房密钥与该服务器不匹配", Terminal: true, Err: err}
	case protocol.ConnErrServerBusy:
		return &Error{Code: protocol.CodeServerBusy, Message: apiErrorText(protocol.CodeServerBusy), Terminal: false, Err: err}
	case protocol.ConnErrRateLimited:
		return &Error{Code: protocol.CodeRateLimited, Message: "已被服务端限流断开，稍后自动重连", Terminal: false, Err: err}
	default:
		return &Error{Code: ErrCodeConnectionLost, Message: "与服务器的连接已断开", Terminal: false, Err: err}
	}
}

// acceptRelays 接收服务端向房主连接发起的中继流（每个被中继的成员 TCP 连接一条）。
func (s *hostSession) acceptRelays(cc *controlConn) {
	for {
		stream, err := cc.conn.AcceptStream(cc.ctx())
		if err != nil {
			return
		}
		go s.handleRelayStream(cc, stream)
	}
}

// lookupHostTCPService 校验网络当前由本连接托管在线，且 service_id 是本机登记的 TCP 服务；
// 返回本地登记（local_port 只取自这里，绝不使用远端给的任何地址/端口）。
func (s *hostSession) lookupHostTCPService(nid protocol.NetworkID, sid protocol.ServiceID) (protocol.Service, bool) {
	s.mu.Lock()
	n := s.nets[nid]
	online := n != nil && n.online
	s.mu.Unlock()
	if !online {
		return protocol.Service{}, false
	}
	svc, ok := s.m.localServiceByID(nid, sid)
	if !ok || svc.Protocol != protocol.ProtocolTCP {
		return protocol.Service{}, false
	}
	return svc, true
}

// lookupHostUDPServicePort 返回本机登记的 UDP 服务本地目标端口（仅当网络当前托管在线）。
func (s *hostSession) lookupHostUDPServicePort(nid protocol.NetworkID, sid protocol.ServiceID) (int, bool) {
	s.mu.Lock()
	n := s.nets[nid]
	online := n != nil && n.online
	s.mu.Unlock()
	if !online {
		return 0, false
	}
	svc, ok := s.m.localServiceByID(nid, sid)
	if !ok || svc.Protocol != protocol.ProtocolUDP {
		return 0, false
	}
	return svc.LocalPort, true
}

// handleRelayStream 处理一条服务端发起的中继流：读 STREAM_HELLO → 校验本地登记 →
// 拨号 127.0.0.1:local_port → 双向转发。
func (s *hostSession) handleRelayStream(cc *controlConn, stream *quic.Stream) {
	_ = stream.SetReadDeadline(time.Now().Add(relayPreambleReadTimeout))
	sh, err := readStreamHello(stream)
	if err != nil {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		return
	}
	_ = stream.SetReadDeadline(time.Time{})
	if sh.Protocol != protocol.ProtocolTCP {
		resetRelayStream(stream, protocol.RelayErrProtocolError)
		return
	}
	svc, ok := s.lookupHostTCPService(sh.NetworkID, sh.ServiceID)
	if !ok {
		resetRelayStream(stream, protocol.RelayErrServiceNotFound)
		return
	}
	// 目标严格为 127.0.0.1 + 本地登记的 local_port。
	dialAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(svc.LocalPort))
	conn, derr := net.DialTimeout("tcp4", dialAddr, relayDialTimeout)
	if derr != nil {
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	s.mu.Lock()
	if s.cc != cc || !s.connected {
		s.mu.Unlock()
		_ = tcp.Close()
		resetRelayStream(stream, protocol.RelayErrLocalConnectFailed)
		return
	}
	s.localConns[tcp] = struct{}{}
	s.mu.Unlock()

	bridgeStreamTCP(stream, tcp)

	s.mu.Lock()
	delete(s.localConns, tcp)
	s.mu.Unlock()
}

// dropUDPServices 关闭并回收指定服务的房主侧 UDP flow（服务修改/删除/关闭时）。
func (s *hostSession) dropUDPServices(nid protocol.NetworkID, ids []protocol.ServiceID) {
	if len(ids) == 0 {
		return
	}
	s.mu.Lock()
	u := s.udp
	s.mu.Unlock()
	if u == nil {
		return
	}
	for _, id := range ids {
		u.dropService(nid, id)
	}
}

// receiveHostDatagrams 是房主连接的数据报接收循环。
func (s *hostSession) receiveHostDatagrams(cc *controlConn) {
	s.mu.Lock()
	if s.cc != cc {
		s.mu.Unlock()
		return
	}
	u := s.udp
	s.mu.Unlock()
	if u == nil {
		return
	}
	u.receiveLoop()
}
