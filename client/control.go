package client

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// controlHandlers 是控制连接读循环的事件/关闭回调。from 参数是事件来源连接，
// 会话据此忽略来自已被替换的旧连接的回调。回调在读循环协程内同步调用，必须快速返回。
type controlHandlers struct {
	onNetworkState   func(from *controlConn, ev protocol.NetworkStateEvent)
	onInviteState    func(from *controlConn, ev protocol.InviteStateEvent)
	onKicked         func(from *controlConn, ev protocol.KickedEvent)
	onNetworkDeleted func(from *controlConn, ev protocol.NetworkDeletedEvent)
	onGoingAway      func(from *controlConn, ev protocol.GoingAwayEvent)
	onHostPresence   func(from *controlConn, ev protocol.HostPresenceEvent)
	// onVLANState 处理 EVENT_VLAN_STATE（0x48，全量房间/租约快照）；仅通告了 "vlan" 能力的服务端会推送。
	onVLANState func(from *controlConn, ev protocol.VLANStateEvent)
	// onVLANResponse 在读循环收到成功的 VLAN 快照响应（ROOM_LIST/CREATE/UPDATE/DELETE/JOIN/LEAVE/LEASE_REQUEST）
	// 时、交付给请求协程之前同步调用：按控制流到达顺序应用全量快照，避免响应协程唤醒乱序导致旧响应覆盖新事件。
	onVLANResponse func(from *controlConn, reqType protocol.MessageType, resp *protocol.Response)
	onClosed       func(from *controlConn, err error)
}

type controlCallResult struct {
	resp *protocol.Response
	err  error
}

// controlConn 封装一条 QUIC 连接及其控制流：请求/响应按 id 关联、事件分发到回调、
// 协议违规时以 ConnErrProtocolError 关闭连接。所有导出方法可并发调用。
type controlConn struct {
	conn *quic.Conn
	ctrl *quic.Stream
	fw   *protocol.FrameWriter

	maxPayload atomic.Int64 // 当前允许的最大控制帧载荷

	mu         sync.Mutex
	nextID     uint64
	pending    map[uint64]chan controlCallResult
	closeErr   error
	closed     chan struct{}
	finishOnce sync.Once
	closeOnce  sync.Once

	handlersMu   sync.RWMutex
	handlers     controlHandlers
	queuedEvents []protocol.Frame // 尚未设置回调时暂存的事件帧（有界）
	eventMu      sync.Mutex       // 串行化事件分发，保证同一连接上的事件按到达顺序应用
	limits       protocol.Limits
	// caps 是 HELLO 中解析出的服务端可选能力（VLAN）；连接建立时写入，之后只读。
	caps atomic.Pointer[serverCapabilities]
}

func newControlConn(qconn *quic.Conn, ctrl *quic.Stream, preAuthMax int, handlers controlHandlers) *controlConn {
	cc := &controlConn{
		conn:     qconn,
		ctrl:     ctrl,
		fw:       protocol.NewFrameWriter(ctrl),
		pending:  make(map[uint64]chan controlCallResult),
		closed:   make(chan struct{}),
		handlers: handlers,
	}
	cc.maxPayload.Store(int64(preAuthMax))
	go cc.readLoop()
	return cc
}

// setHandlers 设置（或替换）事件回调，并回放设置之前到达、被暂存的事件。
func (cc *controlConn) setHandlers(h controlHandlers) {
	cc.handlersMu.Lock()
	cc.handlers = h
	queued := cc.queuedEvents
	cc.queuedEvents = nil
	cc.handlersMu.Unlock()
	for _, f := range queued {
		if !cc.dispatchEventWith(h, f) {
			cc.protocolViolation()
			return
		}
	}
}

func (cc *controlConn) currentHandlers() controlHandlers {
	cc.handlersMu.RLock()
	h := cc.handlers
	cc.handlersMu.RUnlock()
	return h
}

func handlersEmpty(h controlHandlers) bool {
	return h.onNetworkState == nil && h.onInviteState == nil && h.onKicked == nil &&
		h.onNetworkDeleted == nil && h.onGoingAway == nil && h.onHostPresence == nil &&
		h.onVLANState == nil && h.onVLANResponse == nil
}

// ctx 返回底层 QUIC 连接的上下文（连接关闭时取消）。
func (cc *controlConn) ctx() context.Context { return cc.conn.Context() }

// isClosed 报告控制连接是否已结束（非阻塞；用于同步循环快速判断是否还值得重试）。
func (cc *controlConn) isClosed() bool {
	select {
	case <-cc.closed:
		return true
	default:
		return false
	}
}

func (cc *controlConn) allocID() uint64 {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if cc.nextID == 0 {
		cc.nextID = 1
	}
	id := cc.nextID
	cc.nextID++
	return id
}

// Close 主动关闭 QUIC 连接（带应用错误码）。可重复调用。
func (cc *controlConn) Close(code protocol.ConnErrorCode, desc string) {
	cc.closeOnce.Do(func() {
		_ = cc.conn.CloseWithError(quic.ApplicationErrorCode(code), desc)
	})
}

// closeQuietly 以 NO_ERROR 主动关闭连接（正常结束，不触发重连）。
func (cc *controlConn) closeQuietly(desc string) {
	cc.Close(0, desc)
}

// connCloseCause 返回 QUIC 连接关闭的真实原因（quic-go 以 context.WithCancelCause 取消连接上下文：
// ctx.Err() 只是 context.Canceled，context.Cause 才是 *quic.ApplicationError / 传输错误）。
func connCloseCause(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return context.Cause(ctx)
}

// closedError 返回连接关闭原因：优先取 QUIC 连接上下文的取消原因（远程 CONNECTION_CLOSE 的
// *quic.ApplicationError 或本地主动关闭原因），其次取读循环记录的错误。
func (cc *controlConn) closedError() error {
	if cause := connCloseCause(cc.conn.Context()); cause != nil {
		return cause
	}
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if cc.closeErr != nil {
		return cc.closeErr
	}
	return errors.New("client: connection closed")
}

// finalize 只执行一次：记录关闭原因、唤醒等待者、通知所有未完成的请求并回调 onClosed。
func (cc *controlConn) finalize(cause error) {
	cc.finishOnce.Do(func() {
		if connCause := connCloseCause(cc.conn.Context()); connCause != nil {
			cause = connCause
		} else if cause == nil {
			cause = errors.New("client: control connection closed")
		}
		cc.mu.Lock()
		cc.closeErr = cause
		close(cc.closed)
		for id, ch := range cc.pending {
			delete(cc.pending, id)
			select {
			case ch <- controlCallResult{err: cause}:
			default:
			}
		}
		cc.mu.Unlock()
		if h := cc.currentHandlers().onClosed; h != nil {
			h(cc, cause)
		}
	})
}

func (cc *controlConn) readLoop() {
	// 无论因读错误还是协议违规（本地主动 Close）退出，都必须 finalize 以唤醒等待者并投递关闭原因。
	defer cc.finalize(nil)
	for {
		f, err := protocol.ReadFrame(cc.ctrl, int(cc.maxPayload.Load()))
		if err != nil {
			cc.finalize(err)
			return
		}
		switch {
		case f.Type.IsResponse():
			resp, perr := protocol.ParseResponse(f)
			if perr != nil {
				cc.protocolViolation()
				return
			}
			cc.mu.Lock()
			ch, ok := cc.pending[resp.ID]
			cc.mu.Unlock()
			if resp.OK {
				// VLAN 全量快照响应：在交付请求协程之前按到达顺序应用（同一读循环内与事件严格有序）。
				if reqType, isVLAN := vlanSnapshotRequestType(f.Type); isVLAN {
					if h := cc.currentHandlers().onVLANResponse; h != nil {
						h(cc, reqType, resp)
					}
				}
			}
			if ok {
				// 通道缓冲为 1，且每个 id 只投递一次，不会阻塞读循环。
				ch <- controlCallResult{resp: resp}
			}
			// 未知 id 的响应（例如请求超时后到达）忽略。
		case f.Type.IsEvent():
			if !cc.dispatchEvent(f) {
				cc.protocolViolation()
				return
			}
		default:
			// 服务端不得在控制流发送请求类型、中继前导或未知类型帧。
			cc.protocolViolation()
			return
		}
	}
}

// protocolViolation 以 ConnErrProtocolError 关闭连接（§3.1/§4.1）。
func (cc *controlConn) protocolViolation() {
	cc.Close(protocol.ConnErrProtocolError, "protocol error")
}

// validateEventFrame 校验已知事件帧的 JSON 载荷（畸形事件属于协议违规，即使回调尚未安装也必须拒绝）。
func validateEventFrame(f protocol.Frame) bool {
	switch f.Type {
	case protocol.TypeEventNetworkState:
		var ev protocol.NetworkStateEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventInviteState:
		var ev protocol.InviteStateEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventKicked:
		var ev protocol.KickedEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventNetworkDeleted:
		var ev protocol.NetworkDeletedEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventHostPresence:
		var ev protocol.HostPresenceEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventGoingAway:
		var ev protocol.GoingAwayEvent
		return protocol.DecodePayload(f, &ev) == nil
	case protocol.TypeEventVLANState:
		var ev protocol.VLANStateEvent
		return protocol.DecodePayload(f, &ev) == nil
	default:
		// 未知事件类型：按 §3.4 忽略，保持前向兼容。
		return true
	}
}

func (cc *controlConn) dispatchEvent(f protocol.Frame) bool {
	if !validateEventFrame(f) {
		return false
	}
	h := cc.currentHandlers()
	if handlersEmpty(h) {
		// 回调尚未安装的短暂窗口：暂存有界数量的事件帧，安装后回放。
		cc.handlersMu.Lock()
		if len(cc.queuedEvents) < 64 {
			payload := append([]byte(nil), f.Payload...)
			cc.queuedEvents = append(cc.queuedEvents, protocol.Frame{Type: f.Type, Payload: payload})
		}
		cc.handlersMu.Unlock()
		return true
	}
	return cc.dispatchEventWith(h, f)
}

func (cc *controlConn) dispatchEventWith(h controlHandlers, f protocol.Frame) bool {
	cc.eventMu.Lock()
	defer cc.eventMu.Unlock()
	switch f.Type {
	case protocol.TypeEventNetworkState:
		var ev protocol.NetworkStateEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onNetworkState != nil {
			h.onNetworkState(cc, ev)
		}
	case protocol.TypeEventInviteState:
		var ev protocol.InviteStateEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onInviteState != nil {
			h.onInviteState(cc, ev)
		}
	case protocol.TypeEventKicked:
		var ev protocol.KickedEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onKicked != nil {
			h.onKicked(cc, ev)
		}
	case protocol.TypeEventNetworkDeleted:
		var ev protocol.NetworkDeletedEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onNetworkDeleted != nil {
			h.onNetworkDeleted(cc, ev)
		}
	case protocol.TypeEventGoingAway:
		var ev protocol.GoingAwayEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onGoingAway != nil {
			h.onGoingAway(cc, ev)
		}
	case protocol.TypeEventHostPresence:
		var ev protocol.HostPresenceEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onHostPresence != nil {
			h.onHostPresence(cc, ev)
		}
	case protocol.TypeEventVLANState:
		var ev protocol.VLANStateEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			return false
		}
		if h.onVLANState != nil {
			h.onVLANState(cc, ev)
		}
	default:
		// 未知事件类型：按 §3.4 忽略，保持前向兼容。
	}
	return true
}

// setRequestID 把请求结构体（须为指针，内嵌 protocol.RequestHeader）的 ID 设为 id。
func setRequestID(req any, id uint64) error {
	v := reflect.ValueOf(req)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return errors.New("client: request must be a non-nil pointer")
	}
	f := v.Elem().FieldByName("ID")
	if !f.IsValid() || !f.CanSet() || f.Kind() != reflect.Uint64 {
		return errors.New("client: request has no settable ID field")
	}
	f.SetUint(id)
	return nil
}

// call 发送一个请求并等待同 id 响应（不解析 data）。ctx 到期时返回 ctx.Err()，不影响连接。
func (cc *controlConn) call(ctx context.Context, reqType protocol.MessageType, req any) (*protocol.Response, error) {
	id := cc.allocID()
	if err := setRequestID(req, id); err != nil {
		return nil, err
	}
	frame, err := protocol.RequestFrame(reqType, req)
	if err != nil {
		return nil, fmt.Errorf("client: encode request %s: %w", reqType, err)
	}
	ch := make(chan controlCallResult, 1)
	cc.mu.Lock()
	select {
	case <-cc.closed:
		cc.mu.Unlock()
		return nil, cc.closedError()
	default:
	}
	cc.pending[id] = ch
	cc.mu.Unlock()
	defer func() {
		cc.mu.Lock()
		delete(cc.pending, id)
		cc.mu.Unlock()
	}()
	if err := cc.fw.WriteFrame(frame); err != nil {
		return nil, fmt.Errorf("client: send request %s: %w", reqType, err)
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return r.resp, nil
	case <-cc.closed:
		select {
		case r := <-ch:
			if r.err == nil {
				return r.resp, nil
			}
			return nil, r.err
		default:
		}
		return nil, cc.closedError()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// callData 发送请求并把成功响应的 data 解码为 T；失败响应返回 *protocol.APIError。
func callData[T any](cc *controlConn, ctx context.Context, reqType protocol.MessageType, req any) (T, error) {
	var zero T
	resp, err := cc.call(ctx, reqType, req)
	if err != nil {
		return zero, err
	}
	data, err := protocol.DataAs[T](resp)
	if err != nil {
		return zero, err
	}
	return data, nil
}

// hello 发送 HELLO 并校验 SERVER_HELLO（协议版本、nonce 非零、limits 合法）。
func (cc *controlConn) hello(ctx context.Context, role string) (protocol.ServerHelloData, error) {
	req := &protocol.HelloRequest{
		Protocol:      protocol.ProtocolVersion,
		ClientName:    "gamelink-client",
		ClientVersion: ClientVersion,
		Platform:      runtime.GOOS,
		Role:          role,
		// v0.2.5：通告可选能力 "vlan"（旧服务端忽略未知字段；新服务端据此推送 EVENT_VLAN_STATE）。
		Capabilities: protocol.DefaultCapabilities(),
	}
	data, err := callData[protocol.ServerHelloData](cc, ctx, protocol.TypeHello, req)
	if err != nil {
		var apiErr *protocol.APIError
		if errors.As(err, &apiErr) {
			return data, mapAPIError(apiErr)
		}
		// LN-R025-02（v0.2.6）：HELLO 失败响应帧（如 UNSUPPORTED_VERSION）未送达时，从 CONNECTION_CLOSE
		// reason 的 `; code=<API错误码>` 兜底后缀还原同一 API 错误码；无后缀保持原错误不变。
		if closeAPI := failCloseAPIError(cc); closeAPI != nil {
			return data, mapAPIError(closeAPI)
		}
		return data, err
	}
	if data.Protocol != protocol.ProtocolVersion {
		cc.protocolViolation()
		return data, newError(ErrCodeUnsupportedVersion, apiErrorText(ErrCodeUnsupportedVersion), true)
	}
	if data.Nonce.IsZero() {
		cc.protocolViolation()
		return data, newError(ErrCodeProtocolError, "服务端下发的认证挑战非法", true)
	}
	if err := data.Limits.Validate(); err != nil {
		cc.protocolViolation()
		return data, wrapError(ErrCodeProtocolError, "服务端通告的资源上限非法", true, err)
	}
	caps, capsErr := serverCapabilitiesFromHello(data)
	if capsErr != nil {
		cc.protocolViolation()
		return data, wrapError(ErrCodeProtocolError, "服务端通告的 VLAN 能力非法", true, capsErr)
	}
	cc.caps.Store(caps)
	cc.limits = data.Limits
	// HELLO 成功后服务端可能发送认证响应（最大到 limits.max_control_payload），
	// 读循环立即放宽到通告上限。
	cc.maxPayload.Store(int64(data.Limits.MaxControlPayload))
	return data, nil
}

// probeTLSFingerprint 仅用 TOFU TLS 配置完成一次 QUIC 握手，读取服务端证书指纹后立即关闭连接。
// 不打开任何流、不发送任何帧或凭据。指纹由调用方展示给用户核对，用户确认后才可固定。
func probeTLSFingerprint(ctx context.Context, serverAddr string) (protocol.Fingerprint, error) {
	var zero protocol.Fingerprint
	var observed protocol.Fingerprint
	var got bool
	tlsConf, err := transport.TOFUTLSConfig(func(fp protocol.Fingerprint) {
		observed = fp
		got = true
	})
	if err != nil {
		return zero, err
	}
	conn, err := quic.DialAddr(ctx, serverAddr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		return zero, err
	}
	_ = conn.CloseWithError(0, "fingerprint probe complete")
	if !got || observed.IsZero() {
		return zero, errors.New("client: server presented no certificate")
	}
	return observed, nil
}

// dialControl 按固定指纹拨号、打开控制流（必须是第一条双向流）并完成 HELLO。
// 返回 *Error 表示已分类的错误（指纹不符、协议不兼容、API 错误等）；其他为原始传输错误。
func dialControl(ctx context.Context, serverAddr string, pinned protocol.Fingerprint, role string, handlers controlHandlers) (*controlConn, protocol.ServerHelloData, error) {
	var sh protocol.ServerHelloData
	if pinned.IsZero() {
		return nil, sh, newError(ErrCodeFingerprintNotConfirmed, apiErrorText(ErrCodeFingerprintNotConfirmed), true)
	}
	tlsConf, err := transport.ClientTLSConfig(pinned)
	if err != nil {
		return nil, sh, wrapError(ErrCodeFingerprintNotConfirmed, apiErrorText(ErrCodeFingerprintNotConfirmed), true, err)
	}
	qconn, err := quic.DialAddr(ctx, serverAddr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		if errors.Is(err, transport.ErrFingerprintMismatch) {
			return nil, sh, wrapError(ErrCodeCertFingerprintMismatch, "服务器证书指纹与已固定值不一致，已中止连接（可能是中间人攻击或服务器重装），未发送任何凭据", true, err)
		}
		return nil, sh, err
	}
	// §4.1：握手成功后立即打开第一条双向流作为控制流。
	ctrl, err := qconn.OpenStreamSync(ctx)
	if err != nil {
		_ = qconn.CloseWithError(0, "open control stream failed")
		return nil, sh, err
	}
	cc := newControlConn(qconn, ctrl, protocol.MaxPreAuthPayload, handlers)
	sh, err = cc.hello(ctx, role)
	if err != nil {
		cc.closeQuietly("hello failed")
		return nil, sh, err
	}
	return cc, sh, nil
}

// asClientError 把任意传输/API/客户端错误归一化为 *Error。
func asClientError(err error, parent context.Context) *Error {
	if err == nil {
		return nil
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce
	}
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		return mapAPIError(apiErr)
	}
	if parent != nil && parent.Err() != nil {
		return &Error{Code: ErrCodeCanceled, Message: "操作已取消", Terminal: false, Err: err}
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return &Error{Code: ErrCodeTimeout, Message: "连接服务器超时", Terminal: false, Err: err}
	}
	return &Error{Code: ErrCodeNetwork, Message: "无法连接服务器：" + shortDetail(err.Error()), Terminal: false, Err: err}
}

func shortDetail(s string) string {
	const maxRunes = 160
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

// appErrorOf 从错误链中提取远程 CONNECTION_CLOSE 的应用错误码。
func appErrorOf(err error) (code protocol.ConnErrorCode, reason string, remote bool, ok bool) {
	var ae *quic.ApplicationError
	if errors.As(err, &ae) {
		return protocol.ConnErrorCode(ae.ErrorCode), ae.ErrorMessage, ae.Remote, true
	}
	return 0, "", false, false
}

// backoffDelay 计算第 attempt 次（从 0 起）重连等待：min × 2^attempt，封顶 max，加 ±25% 抖动。
func (m *Manager) backoffDelay(attempt int) time.Duration {
	min := m.opts.ReconnectMinDelay
	max := m.opts.ReconnectMaxDelay
	d := min
	for i := 0; i < attempt && d < max; i++ {
		if d > max/2 {
			d = max
			break
		}
		d *= 2
	}
	if d > max {
		d = max
	}
	jitter := 0.75 + rand.Float64()*0.5
	out := time.Duration(float64(d) * jitter)
	if out < time.Millisecond {
		out = time.Millisecond
	}
	return out
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// randUint32NonZero 返回非零随机 uint32（用于 flow_id / msg_id 随机起点）。
func randUint32NonZero(avoid func(uint32) bool) uint32 {
	for {
		v := rand.Uint32()
		if v == 0 {
			continue
		}
		if avoid != nil && avoid(v) {
			continue
		}
		return v
	}
}
