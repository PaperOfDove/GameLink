package server

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// outReq 是控制流出站队列中的一项：普通帧响应/事件，或“写出后关闭连接”。
type outReq struct {
	frame      protocol.Frame
	hasFrame   bool
	closeAfter bool
	// authoritative 表示这是“写出权威失败响应后关闭”：写出 frame 后先保持连接等待对端确认
	// （或 failCloseGrace 到期）再关闭；reason 已携带 `; code=<API错误码>` 兜底。
	// 为 false 的 closeAfter 是事件/权威关闭码路径（EVENT_KICKED 等），沿用 FlushDelay 冲刷。
	authoritative bool
	code          protocol.ConnErrorCode
	reason        string
}

// sessionKind 是认证后的连接身份。
type sessionKind uint8

const (
	sessNone   sessionKind = iota // 未认证（或绑定已被剥夺）
	sessHost                      // 房主会话：可绑定多个网络（hostNets）
	sessMember                    // 成员会话：绑定单个网络与成员身份（memberNet/memberID）
)

// conn 表示一条已建立的 QUIC 连接及其会话状态。
// 除原子字段与 out/closeOnce 外，所有字段由 Server.mu 保护。
type conn struct {
	srv       *Server
	qc        *quic.Conn
	seq       uint64
	ip        string
	out       chan outReq
	outMu     sync.Mutex
	outClosed bool        // 关闭请求入队后不再接受新帧
	closing   atomic.Bool // 已请求关闭（协议层停止处理后续请求）
	closeOnce sync.Once

	control    *quic.Stream
	fw         *protocol.FrameWriter
	writerDone chan struct{}
	dgramDone  chan struct{}
	acceptDone chan struct{}

	// 会话状态（Server.mu 保护）。
	detached      bool
	helloDone     bool
	authenticated bool
	authExpired   bool
	kind          sessionKind
	nonce         protocol.Nonce
	authTimer     *time.Timer
	hostNets      map[protocol.NetworkID]*network // 房主会话当前绑定的网络
	memberNet     *network                        // 成员会话绑定网络
	memberID      protocol.MemberID               // 成员会话身份

	// 中继状态（Server.mu 保护）。
	// relayStreams 同时包含该连接作为请求者（客户端发起）与作为所有者（服务端发起）的桥接流；
	// 终止时按 rs.requester / rs.owner 分别选择错误码。
	relayStreams    map[*relayStream]struct{}
	requesterRoutes map[requesterFlowKey]*route
	ownerRoutes     map[uint32]*route
	nextRouteID     uint32

	// 限速/畸形计数（Server.mu 保护）。
	ctrlBucket        *tokenBucket
	openBucket        *tokenBucket
	dgramBucket       *tokenBucket
	rateLimitedStreak int
	malformed         int

	// VLAN 扩展状态（Server.mu 保护，vlanOut/vlanDone 在 admitConn 创建后只读）。
	// vlanAnnounced 记录本连接 HELLO.capabilities 是否含 "vlan"：仅此类已绑定在线会话接收 EVENT_VLAN_STATE。
	// vlanReasm 为每连接独立的未完成重组器；租约释放/变更/房间校正/踢出时整体重置（丢弃旧租约分片）。
	vlanAnnounced  bool
	vlanPktBucket  *tokenBucket
	vlanByteBucket *tokenBucket
	vlanReasm      *protocol.VLANReassembler
	vlanOut        chan [][]byte // 出站批次（一个完整 IPv4 包对某目标的重分片）；满则仅丢弃该目标本次包
	vlanDone       chan struct{}
}

// run 驱动一条连接：接收控制流、启动写协程与中继流接受循环、运行控制循环，最后清理会话。
func (c *conn) run() {
	go c.datagramLoop()
	go c.vlanDatagramLoop()

	ctrl, err := c.qc.AcceptStream(c.qc.Context())
	if err != nil {
		// 连接在打开控制流前关闭（对端关闭或认证超时定时器已触发）。
		c.closeImmediate(protocol.ConnErrAuthFailed, "no control stream")
		c.srv.cleanupConn(c)
		<-c.dgramDone
		<-c.vlanDone
		return
	}
	c.control = ctrl
	c.fw = protocol.NewFrameWriter(ctrl)
	go c.writeLoop()
	go c.acceptStreamsLoop()

	c.controlLoop()
	c.srv.cleanupConn(c)
	if !c.closing.Load() {
		c.closeImmediate(protocol.ConnErrProtocolError, "control stream ended")
	}
	<-c.writerDone
	<-c.dgramDone
	<-c.acceptDone
	<-c.vlanDone
}

// writeLoop 是控制流唯一的写入者：串行写出响应/事件帧；遇到带 closeAfter 的请求时：
//   - authoritative（失败响应后关闭）：写出失败帧后等待对端确认（对端读取响应后主动关闭）或
//     failCloseGrace 到期，再以携带权威错误码的关闭原因关闭 QUIC 连接；
//   - 其它（事件后关闭）：等待 FlushDelay 让事件送达后以指定应用错误码关闭 QUIC 连接。
func (c *conn) writeLoop() {
	defer close(c.writerDone)
	for {
		select {
		case req := <-c.out:
			if req.hasFrame {
				_ = c.control.SetWriteDeadline(time.Now().Add(controlWriteTimeout))
				if err := c.fw.WriteFrame(req.frame); err != nil {
					c.closeImmediate(protocol.ConnErrProtocolError, "control write failed")
					return
				}
			}
			if req.closeAfter {
				if req.authoritative {
					c.awaitFailCloseConfirmation()
				} else if d := c.srv.flushDelay; d > 0 {
					t := time.NewTimer(d)
					select {
					case <-t.C:
					case <-c.qc.Context().Done():
						t.Stop()
						return
					}
				}
				c.closeImmediate(req.code, req.reason)
				return
			}
		case <-c.qc.Context().Done():
			return
		}
	}
}

// awaitFailCloseConfirmation 在权威失败响应帧写出后、关闭 QUIC 连接前等待对端确认。
//
// 生产客户端读到失败响应后会主动关闭连接（closeQuietly），其 CONNECTION_CLOSE 使
// qc.Context() 结束——这是“对端已消费失败响应帧”的应用层确认。等待期间连接保持打开，
// quic-go 会正常重传尚未被确认的 STREAM 帧（修复 LN-R025-02：此前固定 FlushDelay 后立即
// CloseWithError，sendQueue 中尚未发出的失败帧会被丢弃且不再重传，客户端只能按关闭码回退）。
//
// 有界等待：若对端读取失败帧后不主动关闭，最多等待 failCloseGrace（默认 1s）；对端关闭、
// 服务端停机（srv.ctx 取消）都会提前结束。failCloseGrace <= 0 时立即返回（不等待）。
// 返回后调用方总会执行 closeImmediate；其 reason 携带 `; code=<API错误码>` 作为最后兜底。
func (c *conn) awaitFailCloseConfirmation() {
	d := c.srv.failCloseGrace
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-c.qc.Context().Done():
	case <-c.srv.ctx.Done():
	}
}

// enqueue 非阻塞地把响应/事件帧放入出站队列；连接已关闭或队列溢出（慢客户端）时返回 false。
func (c *conn) enqueue(f protocol.Frame) bool {
	if c.closing.Load() {
		return false
	}
	c.outMu.Lock()
	if c.outClosed {
		c.outMu.Unlock()
		return false
	}
	select {
	case c.out <- outReq{frame: f, hasFrame: true}:
		c.outMu.Unlock()
		return true
	default:
		c.outClosed = true
		c.outMu.Unlock()
		c.closeImmediate(protocol.ConnErrProtocolError, "control queue overflow")
		return false
	}
}

// enqueueClose 请求在写出可选事件帧并等待 FlushDelay 冲刷后，以指定应用错误码关闭连接。
// 用于事件帧（EVENT_KICKED/EVENT_NETWORK_DELETED/EVENT_GOING_AWAY 等，权威信号是关闭码）。
// 只有第一次关闭请求生效；之后的入队全部被拒绝。
func (c *conn) enqueueClose(f *protocol.Frame, code protocol.ConnErrorCode, reason string) {
	c.enqueueCloseReq(f, code, reason, false)
}

// enqueueFailClose 请求在写出权威失败响应帧后等待对端确认（有界）再关闭连接。
// apiCode 是响应帧内的 API 错误码，会以 `; code=<apiCode>` 追加到关闭 reason 作为兜底；
// 关闭码与既有语义保持不变。只有第一次关闭请求生效；之后的入队全部被拒绝。
func (c *conn) enqueueFailClose(f *protocol.Frame, apiCode string, code protocol.ConnErrorCode, reason string) {
	c.enqueueCloseReq(f, code, failCloseReason(reason, apiCode), true)
}

// enqueueCloseReq 是 enqueueClose / enqueueFailClose 的共同实现。
func (c *conn) enqueueCloseReq(f *protocol.Frame, code protocol.ConnErrorCode, reason string, authoritative bool) {
	if c.closing.Load() {
		return
	}
	c.closing.Store(true)
	c.outMu.Lock()
	if c.outClosed {
		c.outMu.Unlock()
		c.closeImmediate(code, reason)
		return
	}
	req := outReq{closeAfter: true, authoritative: authoritative, code: code, reason: reason}
	if f != nil {
		req.frame = *f
		req.hasFrame = true
	}
	select {
	case c.out <- req:
		c.outClosed = true
		c.outMu.Unlock()
	default:
		c.outClosed = true
		c.outMu.Unlock()
		c.closeImmediate(code, reason)
	}
}

// failCloseReason 把权威 API 错误码附加到 CONNECTION_CLOSE 的短 ASCII reason 末尾：
// `<原 reason>; code=<API错误码>`。API 错误码与失败响应帧的 error.code 相同（公开错误码，
// 不含任何密钥/载荷/内部细节）；旧客户端忽略该后缀时仍按原关闭码回退，行为不变。
// apiCode 为空时不追加（事件关闭等不使用该函数）。
func failCloseReason(reason, apiCode string) string {
	if apiCode == "" {
		return reason
	}
	return reason + "; code=" + apiCode
}

// closeImmediate 立即以指定应用错误码关闭 QUIC 连接（幂等）。
func (c *conn) closeImmediate(code protocol.ConnErrorCode, reason string) {
	c.closing.Store(true)
	c.closeOnce.Do(func() {
		_ = c.qc.CloseWithError(quic.ApplicationErrorCode(code), reason)
	})
}

// isClosing 报告连接是否已请求关闭。
func (c *conn) isClosing() bool { return c.closing.Load() }

// controlLoop 顺序读取控制帧并分发处理；帧头/顺序违规立即以 ConnErrProtocolError 关闭。
func (c *conn) controlLoop() {
	defer func() {
		if r := recover(); r != nil {
			c.srv.logger.Error("control loop panic recovered", "conn", c.seq)
			c.closeImmediate(protocol.ConnErrProtocolError, "internal error")
		}
	}()
	for {
		if c.closing.Load() {
			return
		}
		c.srv.mu.Lock()
		authed := c.authenticated
		c.srv.mu.Unlock()
		maxPayload := protocol.MaxPreAuthPayload
		if authed {
			maxPayload = c.srv.limits.MaxControlPayload
		}
		f, err := protocol.ReadFrame(c.control, maxPayload)
		if err != nil {
			if c.closing.Load() {
				return
			}
			c.closeImmediate(protocol.ConnErrProtocolError, "invalid control frame")
			return
		}
		if c.closing.Load() {
			return
		}
		if !c.processFrame(f) {
			return
		}
	}
}

// processFrame 校验帧类型/顺序并分发到对应处理函数；返回 false 表示连接正在关闭。
func (c *conn) processFrame(f protocol.Frame) bool {
	if !f.Type.IsRequest() {
		// 控制流上收到事件/响应/中继前导或未定义类型：协议违规。
		c.closeImmediate(protocol.ConnErrProtocolError, "non-request frame on control stream")
		return false
	}
	s := c.srv
	s.mu.Lock()
	helloDone := c.helloDone
	s.mu.Unlock()
	if !helloDone && f.Type != protocol.TypeHello {
		c.closeImmediate(protocol.ConnErrProtocolError, "first frame must be HELLO")
		return false
	}
	if helloDone && f.Type == protocol.TypeHello {
		c.closeImmediate(protocol.ConnErrProtocolError, "duplicate HELLO")
		return false
	}
	// 单连接控制请求速率限制：超出返回 RATE_LIMITED（附 retry_after_ms）；
	// 连续持续滥用达到阈值后以 ConnErrRateLimited 断开。
	if !c.ctrlBucket.allow() {
		s.mu.Lock()
		c.rateLimitedStreak++
		streak := c.rateLimitedStreak
		s.mu.Unlock()
		frame := protocol.ErrorResponseFrame(f.Type, peekRequestID(f.Payload), &protocol.APIError{
			Code:         protocol.CodeRateLimited,
			Message:      "too many control requests",
			RetryAfterMS: c.ctrlBucket.retryAfterMS(),
		})
		if streak >= maxRateLimitedStreak {
			c.enqueueFailClose(&frame, protocol.CodeRateLimited, protocol.ConnErrRateLimited, "control rate limit exceeded")
			return false
		}
		c.enqueue(frame)
		return true
	}
	s.mu.Lock()
	c.rateLimitedStreak = 0
	s.mu.Unlock()
	switch f.Type {
	case protocol.TypeHello:
		s.handleHello(c, f)
	case protocol.TypeCapabilityQuery:
		s.handleCapabilityQuery(c, f)
	case protocol.TypeVLANRoomList:
		s.handleVLANRoomList(c, f)
	case protocol.TypeVLANRoomCreate:
		s.handleVLANRoomCreate(c, f)
	case protocol.TypeVLANRoomUpdate:
		s.handleVLANRoomUpdate(c, f)
	case protocol.TypeVLANRoomDelete:
		s.handleVLANRoomDelete(c, f)
	case protocol.TypeVLANJoin:
		s.handleVLANJoin(c, f)
	case protocol.TypeVLANLeave:
		s.handleVLANLeave(c, f)
	case protocol.TypeVLANLeaseRequest:
		s.handleVLANLeaseRequest(c, f)
	case protocol.TypeHostAuth:
		s.handleHostAuth(c, f)
	case protocol.TypeMemberJoin:
		s.handleMemberJoin(c, f)
	case protocol.TypeMemberResume:
		s.handleMemberResume(c, f)
	case protocol.TypePing:
		s.handlePing(c, f)
	case protocol.TypeNetworkCreate:
		s.handleNetworkCreate(c, f)
	case protocol.TypeNetworkOpen:
		s.handleNetworkOpen(c, f)
	case protocol.TypeNetworkDelete:
		s.handleNetworkDelete(c, f)
	case protocol.TypeNetworkGet:
		s.handleNetworkGet(c, f)
	case protocol.TypeProfileUpdate:
		s.handleProfileUpdate(c, f)
	case protocol.TypeMemberSetRole:
		s.handleMemberSetRole(c, f)
	case protocol.TypeMemberKick:
		s.handleMemberKick(c, f)
	case protocol.TypeInviteCreate:
		s.handleInviteCreate(c, f)
	case protocol.TypeInviteRevoke:
		s.handleInviteRevoke(c, f)
	case protocol.TypeInviteList:
		s.handleInviteList(c, f)
	case protocol.TypeTunnelCreate:
		s.handleTunnelCreate(c, f)
	case protocol.TypeTunnelUpdate:
		s.handleTunnelUpdate(c, f)
	case protocol.TypeTunnelSetEnabled:
		s.handleTunnelSetEnabled(c, f)
	case protocol.TypeTunnelDelete:
		s.handleTunnelDelete(c, f)
	case protocol.TypeTunnelLock:
		s.handleTunnelLock(c, f)
	case protocol.TypeTunnelUnlock:
		s.handleTunnelUnlock(c, f)
	default:
		// 未知请求类型 0x01–0x3F：不执行任何动作，可解析 id 时原样回显。
		c.sendFail(f.Type, peekRequestID(f.Payload), protocol.CodeUnsupportedMessage, "unsupported request type")
	}
	return true
}

// peekRequestID 尽力从请求载荷中解析 id；失败返回 0。
func peekRequestID(payload []byte) uint64 {
	var hdr struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(payload, &hdr); err != nil {
		return 0
	}
	return hdr.ID
}

// decodeRequest 解析已知请求。载荷非法（JSON 非法/类型错误/非法十六进制/id==0）时
// 发送 BAD_REQUEST 并累计畸形请求；达到阈值后以 ConnErrProtocolError 关闭连接。
func decodeRequest[T any](c *conn, f protocol.Frame) (T, bool) {
	var zero T
	var hdr struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(f.Payload, &hdr); err != nil || hdr.ID == 0 {
		c.rejectMalformed(f.Type, hdr.ID)
		return zero, false
	}
	var req T
	if err := json.Unmarshal(f.Payload, &req); err != nil {
		c.rejectMalformed(f.Type, hdr.ID)
		return zero, false
	}
	return req, true
}

// rejectMalformed 响应 BAD_REQUEST（尽量回显可解析的 id），累计畸形请求；
// 第 maxMalformedRequests 次后以 ConnErrProtocolError 关闭连接。
func (c *conn) rejectMalformed(reqType protocol.MessageType, id uint64) {
	c.srv.mu.Lock()
	c.malformed++
	n := c.malformed
	c.srv.mu.Unlock()
	frame := protocol.ErrorFrame(reqType, id, protocol.CodeBadRequest, "malformed request")
	if n >= maxMalformedRequests {
		c.enqueueFailClose(&frame, protocol.CodeBadRequest, protocol.ConnErrProtocolError, "too many malformed requests")
		return
	}
	c.enqueue(frame)
}

// stopAuthTimerLocked 停止连接的认证超时定时器（调用方持有 Server.mu）。
func (c *conn) stopAuthTimerLocked() {
	if c.authTimer != nil {
		c.authTimer.Stop()
		c.authTimer = nil
	}
}

// sendOK 发送成功响应；序列化失败或超过通告的 max_control_payload 时回退为 INTERNAL 错误响应。
// 绝不发出超过帧上限的帧（OKFrame 仅保证硬上限 1 MiB，这里再按本服务端通告值核对）。
func (c *conn) sendOK(reqType protocol.MessageType, id uint64, data any) {
	f, err := protocol.OKFrame(reqType, id, data)
	if err != nil || len(f.Payload) > c.srv.limits.MaxControlPayload {
		c.sendFail(reqType, id, protocol.CodeInternal, "internal error")
		return
	}
	c.enqueue(f)
}

// sendFail 发送失败响应。
func (c *conn) sendFail(reqType protocol.MessageType, id uint64, code, message string) {
	c.enqueue(protocol.ErrorFrame(reqType, id, code, message))
}

// sendFailClose 发送权威失败响应；写出后等待对端确认（有界），再以 closeCode 关闭连接。
// 关闭 reason 追加 `; code=<code>`（API 错误码）作为兜底。
func (c *conn) sendFailClose(reqType protocol.MessageType, id uint64, code, message string, closeCode protocol.ConnErrorCode, reason string) {
	f := protocol.ErrorFrame(reqType, id, code, message)
	c.enqueueFailClose(&f, code, closeCode, reason)
}

// sendFailCloseRetry 发送带 retry_after_ms 的权威失败响应；写出后等待对端确认（有界），
// 再以 closeCode 关闭连接。关闭 reason 追加 `; code=<code>`（API 错误码）作为兜底。
func (c *conn) sendFailCloseRetry(reqType protocol.MessageType, id uint64, code, message string, retryAfterMS int, closeCode protocol.ConnErrorCode, reason string) {
	f := protocol.ErrorResponseFrame(reqType, id, &protocol.APIError{Code: code, Message: message, RetryAfterMS: retryAfterMS})
	c.enqueueFailClose(&f, code, closeCode, reason)
}

// sendFailInternal 发送 INTERNAL 错误响应（不泄露内部细节）。
func (c *conn) sendFailInternal(reqType protocol.MessageType, id uint64) {
	c.sendFail(reqType, id, protocol.CodeInternal, "internal error")
}

// acceptStreamsLoop 接受客户端发起的全部额外双向流，并逐流启动中继处理协程。
func (c *conn) acceptStreamsLoop() {
	defer close(c.acceptDone)
	for {
		st, err := c.qc.AcceptStream(c.qc.Context())
		if err != nil {
			return
		}
		c.srv.wg.Add(1)
		go func() {
			defer c.srv.wg.Done()
			c.srv.serveRelayStream(c, st)
		}()
	}
}
