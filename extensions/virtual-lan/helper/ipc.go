package vlanhelper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// Named-pipe IPC server (transport-neutral core).
//
// One connection is the active control session at a time. A new connection
// that completes HELLO first closes the old session and cleans its adapter
// configuration, firewall rules and forwarding, then receives HELLO_ACK with a
// clean "disabled" status. Disconnect (desktop exit/crash) performs the same
// cleanup immediately and leaves the service running for the next connection.
// Every outbound frame passes through one writer goroutine per session, so
// responses/events and data frames are serialized on the byte pipe.

type outFrame struct {
	typ     protocol.IPCFrameType
	payload []byte
}

type ipcSession struct {
	engine *Engine
	conn   Conn
	id     uint64

	ctrl       chan outFrame
	dataCh     chan []byte
	done       chan struct{}
	writerDone chan struct{}
	closeOnce  sync.Once
	closed     atomic.Bool
	helloDone  atomic.Bool
}

func (s *ipcSession) isClosed() bool { return s.closed.Load() }

func (s *ipcSession) close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.done)
		_ = s.conn.Close()
	})
}

// trySend queues a control frame/event without blocking. Events that cannot
// be queued (slow/dead client) are dropped so the data path never blocks.
func (s *ipcSession) trySend(typ protocol.IPCFrameType, payload []byte) bool {
	if s.isClosed() {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.ctrl <- outFrame{typ: typ, payload: payload}:
		return true
	case <-s.done:
		return false
	default:
		return false
	}
}

// sendCtrl queues a control frame/response, waiting for buffer space until the
// session closes. This gives control responses backpressure without ever
// letting data packets block them.
func (s *ipcSession) sendCtrl(typ protocol.IPCFrameType, payload []byte) bool {
	if s.isClosed() {
		return false
	}
	select {
	case s.ctrl <- outFrame{typ: typ, payload: payload}:
		return true
	case <-s.done:
		return false
	}
}

// trySendData queues one packet for the writer goroutine without blocking.
func (s *ipcSession) trySendData(pkt []byte) bool {
	if s.isClosed() {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.dataCh <- pkt:
		return true
	case <-s.done:
		return false
	default:
		return false
	}
}

func (e *Engine) forwardingAllowsData(s *ipcSession) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state == protocol.IPCStateEnabled && e.session == s && !s.isClosed()
}

// writeLoop is the only goroutine writing to s.conn after the handshake ack.
func (s *ipcSession) writeLoop() {
	defer close(s.writerDone)
	for {
		select {
		case <-s.done:
			return
		case f := <-s.ctrl:
			if err := protocol.WriteIPCFrame(s.conn, f.typ, f.payload); err != nil {
				s.close()
				return
			}
		case pkt := <-s.dataCh:
			// Never deliver stale queued packets once forwarding is off.
			if !s.engine.forwardingAllowsData(s) {
				continue
			}
			if err := protocol.WriteIPCFrame(s.conn, protocol.IPCFrameData, pkt); err != nil {
				s.close()
				return
			}
		}
	}
}

// attachSession makes s the active session after HELLO validation. It closes
// the previous session, tears down any adapter/firewall/forwarding state and
// returns the clean disabled status for HELLO_ACK.
func (e *Engine) attachSession(s *ipcSession) protocol.IPCStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	old := e.session
	e.session = nil
	if old != nil {
		old.close()
	}
	cleanupErr := e.teardownLocked(context.Background())
	// A new control session always starts from a clean disabled state with
	// default run options; packet counters remain cumulative for diagnostics.
	e.state = protocol.IPCStateDisabled
	e.cfg = nil
	e.lastErr = nil
	e.firewallRules = 0
	e.fwApplied = false
	e.ipApplied = false
	e.discoveryFW = true
	e.updatedAt = e.nowUnix()
	e.nextSessionID++
	s.id = e.nextSessionID
	e.session = s
	if cleanupErr != nil {
		e.logf("cleanup before new session: %s", cleanupErr.Message)
	}
	return e.statusLocked()
}

// disconnectSession performs cleanup when the active session ends for any
// reason (EOF, protocol violation, write error, new session, shutdown).
func (e *Engine) disconnectSession(s *ipcSession) {
	s.close()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != s {
		return
	}
	e.session = nil
	cleanupErr := e.teardownLocked(context.Background())
	e.state = protocol.IPCStateDisabled
	e.cfg = nil
	e.lastErr = nil
	e.firewallRules = 0
	e.updatedAt = e.nowUnix()
	e.logf("ipc session %d closed; overlay disabled", s.id)
	if cleanupErr != nil {
		e.logf("cleanup after session close: %s", cleanupErr.Message)
	}
}

// Shutdown closes the active session and cleans up all adapter/firewall state.
func (e *Engine) Shutdown(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != nil {
		e.session.close()
		e.session = nil
	}
	if cleanupErr := e.teardownLocked(ctx); cleanupErr != nil {
		e.logf("cleanup on shutdown: %s", cleanupErr.Message)
	}
	e.state = protocol.IPCStateDisabled
	e.cfg = nil
	e.lastErr = nil
	e.firewallRules = 0
	e.updatedAt = e.nowUnix()
}

// Serve accepts connections from ln until ctx is cancelled or the listener
// fails, then shuts down and cleans up before returning.
func (e *Engine) Serve(ctx context.Context, ln Listener) error {
	serveCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		<-serveCtx.Done()
		_ = ln.Close()
	}()
	var acceptErr error
	for {
		conn, err := ln.Accept()
		if err != nil {
			if serveCtx.Err() == nil {
				acceptErr = err
			}
			break
		}
		e.serveWG.Add(1)
		go func(c Conn) {
			defer e.serveWG.Done()
			e.serveConn(serveCtx, c)
		}(conn)
	}
	cancel()
	<-watcherDone
	e.Shutdown(context.Background())
	e.serveWG.Wait()
	return acceptErr
}

func (e *Engine) serveConn(ctx context.Context, conn Conn) {
	s := &ipcSession{
		engine:     e,
		conn:       conn,
		ctrl:       make(chan outFrame, 64),
		dataCh:     make(chan []byte, e.opts.DataQueueSize),
		done:       make(chan struct{}),
		writerDone: make(chan struct{}),
	}
	stopCtx := context.AfterFunc(ctx, func() { s.close() })
	defer stopCtx()

	// Handshake deadline: a client that does not present a valid HELLO within
	// VLANIPCHandshakeTimeout gets its pipe closed. The CAS pairs with the
	// validation path so a timeout racing with a valid HELLO cannot leave a
	// half-attached session.
	timer := time.AfterFunc(e.opts.HandshakeTimeout, func() {
		if s.helloDone.CompareAndSwap(false, true) {
			s.close()
		}
	})
	first, err := protocol.ReadIPCFrame(conn)
	if err != nil {
		timer.Stop()
		s.close()
		return
	}
	if first.Type != protocol.IPCFrameHello {
		timer.Stop()
		e.logf("ipc handshake rejected: first frame %s is not IPC_HELLO", first.Type)
		s.close()
		return
	}
	hello, err := protocol.ParseIPCHello(first.Payload)
	if err != nil {
		timer.Stop()
		e.logf("ipc handshake rejected: %v", err)
		s.close()
		return
	}
	// Claim the handshake before stopping the timer. If the timer already
	// fired, the connection is being closed and must not be attached.
	if !s.helloDone.CompareAndSwap(false, true) || s.isClosed() {
		timer.Stop()
		s.close()
		return
	}
	timer.Stop()

	ackStatus := e.attachSession(s)
	ack := protocol.IPCHelloAck{
		Version:       protocol.VLANIPCVersion,
		HelperVersion: e.opts.HelperVersion,
		ServiceName:   protocol.VLANServiceName,
		Status:        ackStatus,
	}
	ackPayload, err := json.Marshal(ack)
	if err != nil {
		e.disconnectSession(s)
		return
	}
	if err := protocol.WriteIPCFrame(conn, protocol.IPCFrameHelloAck, ackPayload); err != nil {
		e.disconnectSession(s)
		return
	}
	e.logf("ipc session %d established (client_version=%s pid=%d)", s.id, hello.ClientVersion, hello.ClientPID)
	go s.writeLoop()

readLoop:
	for {
		f, err := protocol.ReadIPCFrame(conn)
		if err != nil {
			break
		}
		switch f.Type {
		case protocol.IPCFrameRequest:
			e.handleRequest(ctx, s, f.Payload)
		case protocol.IPCFrameData:
			e.handleClientData(s, f.Payload)
		default:
			e.logf("ipc session %d protocol violation: unexpected frame %s from client", s.id, f.Type)
			break readLoop
		}
	}
	e.disconnectSession(s)
	<-s.writerDone
}

func (e *Engine) sendResponse(s *ipcSession, resp protocol.IPCResponse) {
	payload, err := json.Marshal(resp)
	if err != nil {
		// Marshalling IPCResponse/IPCStatus cannot fail in practice; keep a
		// minimal INTERNAL response instead of closing the connection.
		payload, _ = json.Marshal(protocol.IPCResponse{ID: resp.ID, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeInternal, Message: "encode response"}})
	}
	s.sendCtrl(protocol.IPCFrameResponse, payload)
}

func (e *Engine) sendErrorResponse(s *ipcSession, id uint64, code, message string) {
	e.sendResponse(s, protocol.IPCResponse{
		ID:    id,
		OK:    false,
		Error: &protocol.IPCError{Code: code, Message: boundMessage(message)},
	})
}

// handleRequest executes one control request in arrival order. Responses echo
// the request id; unsupported operations are rejected before field validation.
func (e *Engine) handleRequest(ctx context.Context, s *ipcSession, payload []byte) {
	req, err := protocol.ParseIPCRequest(payload)
	if err != nil {
		e.sendErrorResponse(s, 0, protocol.IPCCodeBadRequest, err.Error())
		return
	}
	if !protocol.ValidIPCOp(req.Op) {
		e.sendErrorResponse(s, req.ID, protocol.IPCCodeUnsupportedOp, fmt.Sprintf("unsupported op %q", req.Op))
		return
	}
	if req.ID == 0 {
		e.sendErrorResponse(s, 0, protocol.IPCCodeBadRequest, "request id must be non-zero")
		return
	}
	if err := req.Validate(); err != nil {
		code := protocol.IPCCodeBadRequest
		if errors.Is(err, protocol.ErrInvalidIPCConfig) {
			code = protocol.IPCCodeInvalidConfig
		}
		e.sendErrorResponse(s, req.ID, code, err.Error())
		return
	}

	var st protocol.IPCStatus
	var ipcErr *protocol.IPCError
	switch req.Op {
	case protocol.IPCOpEnable:
		st, ipcErr = e.Enable(ctx, *req.Config, req.Options)
	case protocol.IPCOpDisable:
		st, ipcErr = e.Disable(ctx)
	case protocol.IPCOpUpdateLease:
		st, ipcErr = e.UpdateLease(ctx, *req.Config, req.Options)
	case protocol.IPCOpConfigure:
		st, ipcErr = e.Configure(ctx, req.Options)
	case protocol.IPCOpStatus, protocol.IPCOpPing:
		st = e.Status()
	default:
		e.sendErrorResponse(s, req.ID, protocol.IPCCodeUnsupportedOp, fmt.Sprintf("unsupported op %q", req.Op))
		return
	}
	if ipcErr != nil {
		e.sendResponse(s, protocol.IPCResponse{ID: req.ID, OK: false, Error: ipcErr})
		return
	}
	data, err := json.Marshal(st)
	if err != nil {
		e.sendErrorResponse(s, req.ID, protocol.IPCCodeInternal, "encode status")
		return
	}
	e.sendResponse(s, protocol.IPCResponse{ID: req.ID, OK: true, Data: data})
}
