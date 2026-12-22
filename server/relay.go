package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// relayStream 是一对桥接的 TCP 中继流：成员连接上的一条 QUIC 流与房主连接上的一条 QUIC 流。
// 全部字段由 Server.mu 保护（memberStream/hostStream 指针本身在登记/挂接时设置）。
type relayStream struct {
	room         *room
	serviceID    protocol.ServiceID
	member       *conn
	host         *conn
	memberStream *quic.Stream
	hostStream   *quic.Stream // 打开房主流期间可能短暂为 nil
	ctx          context.Context
	cancel       context.CancelFunc

	dead       bool
	termMember protocol.RelayErrorCode
	termHost   protocol.RelayErrorCode
}

// resetQuicStream 以中继错误码重置一条双向 QUIC 流（RESET_STREAM + STOP_SENDING）。
func resetQuicStream(st *quic.Stream, code protocol.RelayErrorCode) {
	if st == nil {
		return
	}
	c := quic.StreamErrorCode(code)
	st.CancelWrite(c)
	st.CancelRead(c)
}

// registerRelayStreamLocked 把中继流登记到房间与双方连接的计数集合中（计数立即生效）。
func (s *Server) registerRelayStreamLocked(rs *relayStream) {
	rs.room.streams[rs] = struct{}{}
	rs.member.relayStreams[rs] = struct{}{}
	rs.host.relayStreams[rs] = struct{}{}
}

// terminateRelayStreamLocked 终止一条中继流：从全部计数集合移除，并以指定错误码重置两端流。
// 幂等：已终止的流直接返回。
func (s *Server) terminateRelayStreamLocked(rs *relayStream, memberCode, hostCode protocol.RelayErrorCode) {
	if rs.dead {
		return
	}
	rs.dead = true
	rs.termMember = memberCode
	rs.termHost = hostCode
	delete(rs.room.streams, rs)
	delete(rs.member.relayStreams, rs)
	delete(rs.host.relayStreams, rs)
	if rs.cancel != nil {
		rs.cancel()
	}
	resetQuicStream(rs.memberStream, memberCode)
	resetQuicStream(rs.hostStream, hostCode)
}

// abortRelayStream 在锁内终止一条仍在建立中的中继流。
func (s *Server) abortRelayStream(rs *relayStream, memberCode, hostCode protocol.RelayErrorCode) {
	s.mu.Lock()
	s.terminateRelayStreamLocked(rs, memberCode, hostCode)
	s.mu.Unlock()
}

// finishRelayStream 在两个方向都结束后释放未终止流的登记与计数。
func (s *Server) finishRelayStream(rs *relayStream) {
	s.mu.Lock()
	if !rs.dead {
		rs.dead = true
		delete(rs.room.streams, rs)
		delete(rs.member.relayStreams, rs)
		delete(rs.host.relayStreams, rs)
	}
	if rs.cancel != nil {
		rs.cancel()
	}
	rs.memberStream = nil
	rs.hostStream = nil
	s.mu.Unlock()
}

// dropConnRelaysLocked 终止与连接 c 相关的全部中继流与 UDP 路由（c 可以是成员或房主）。
func (s *Server) dropConnRelaysLocked(c *conn, t relayTerm) {
	for rs := range c.relayStreams {
		s.terminateRelayStreamLocked(rs, t.memberCode, t.hostCode)
	}
	for _, rt := range c.memberRoutes {
		s.removeRouteLocked(rt)
	}
	for _, rt := range c.hostRoutes {
		s.removeRouteLocked(rt)
	}
}

// dropRoomRelaysLocked 终止房间内全部中继流与 UDP 路由。
func (s *Server) dropRoomRelaysLocked(r *room, t relayTerm) {
	for rs := range r.streams {
		s.terminateRelayStreamLocked(rs, t.memberCode, t.hostCode)
	}
	for rt := range r.routes {
		s.removeRouteLocked(rt)
	}
}

// dropServiceRelaysLocked 终止房间内某个 service_id 下的全部中继流与 UDP 路由。
func (s *Server) dropServiceRelaysLocked(r *room, sid protocol.ServiceID, t relayTerm) {
	for rs := range r.streams {
		if rs.serviceID == sid {
			s.terminateRelayStreamLocked(rs, t.memberCode, t.hostCode)
		}
	}
	for rt := range r.routes {
		if rt.serviceID == sid {
			s.removeRouteLocked(rt)
		}
	}
}

// serveRelayStream 处理一条由客户端打开的额外双向流（仅成员可发起 TCP 中继）。
// 任何拒绝都通过重置该成员流的中继错误码表达；不会向房主打开流。
func (s *Server) serveRelayStream(c *conn, st *quic.Stream) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("relay stream handler panic recovered", "conn", c.seq)
			resetQuicStream(st, protocol.RelayErrProtocolError)
		}
	}()

	// 1. 角色检查：只有已认证成员可以打开额外双向流。
	s.mu.Lock()
	role := ""
	if !c.detached && c.authenticated {
		role = c.role
	}
	s.mu.Unlock()
	if role != protocol.RoleMember {
		resetQuicStream(st, protocol.RelayErrForbidden)
		return
	}

	// 2. 读取并校验 STREAM_HELLO 前导帧（≤ MaxStreamPreamblePayload）。
	_ = st.SetReadDeadline(time.Now().Add(preambleReadTimeout))
	frame, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if err != nil {
		resetQuicStream(st, protocol.RelayErrProtocolError)
		return
	}
	_ = st.SetReadDeadline(time.Time{})
	if frame.Type != protocol.TypeStreamHello {
		resetQuicStream(st, protocol.RelayErrProtocolError)
		return
	}
	var hello protocol.StreamHello
	if err := json.Unmarshal(frame.Payload, &hello); err != nil {
		resetQuicStream(st, protocol.RelayErrProtocolError)
		return
	}
	if hello.Protocol != protocol.ProtocolTCP {
		resetQuicStream(st, protocol.RelayErrProtocolError)
		return
	}

	// 3. 会话/房间/服务/房主在线/并发/速率校验，并原子登记。
	rs, reject := s.acceptRelayStream(c, st, hello)
	if reject != 0 {
		resetQuicStream(st, reject)
		return
	}
	s.bridgeRelayStream(rs)
}

// acceptRelayStream 在 Server.mu 下完成中继流的全部准入校验；成功时登记并返回 rs。
func (s *Server) acceptRelayStream(c *conn, st *quic.Stream, hello protocol.StreamHello) (*relayStream, protocol.RelayErrorCode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.detached || c.role != protocol.RoleMember || c.memberRoom == nil {
		return nil, protocol.RelayErrForbidden
	}
	r := c.memberRoom
	if r.deleted {
		return nil, protocol.RelayErrRoomClosed
	}
	if hello.NetworkID != r.id {
		return nil, protocol.RelayErrForbidden
	}
	svc, ok := r.services[hello.ServiceID]
	if !ok || svc.Protocol != protocol.ProtocolTCP {
		return nil, protocol.RelayErrServiceNotFound
	}
	host := r.host
	if host == nil || host.detached || host.closing.Load() {
		return nil, protocol.RelayErrHostOffline
	}
	if len(c.relayStreams) >= s.limits.MaxRelayStreamsPerConn {
		return nil, protocol.RelayErrTooManyStreams
	}
	if len(host.relayStreams) >= s.limits.MaxRelayStreamsPerHost {
		return nil, protocol.RelayErrTooManyStreams
	}
	if !c.openBucket.allow() {
		return nil, protocol.RelayErrRateLimited
	}
	ctx, cancel := context.WithCancel(context.Background())
	rs := &relayStream{
		room:         r,
		serviceID:    hello.ServiceID,
		member:       c,
		host:         host,
		memberStream: st,
		ctx:          ctx,
		cancel:       cancel,
	}
	s.registerRelayStreamLocked(rs)
	return rs, 0
}

// bridgeRelayStream 在房主连接上打开一条新流、写入 STREAM_HELLO 前导，然后双向转发原始字节。
func (s *Server) bridgeRelayStream(rs *relayStream) {
	host := rs.host
	openCtx, cancelOpen := context.WithTimeout(host.qc.Context(), hostOpenTimeout)
	hostStream, err := host.qc.OpenStreamSync(openCtx)
	cancelOpen()
	if err != nil {
		s.abortRelayStream(rs, protocol.RelayErrHostOffline, protocol.RelayErrHostOffline)
		return
	}
	// 挂接房主流；若打开期间已被终止（房主离线/接管/服务变化/房间关闭等），重置新流。
	s.mu.Lock()
	if rs.dead {
		code := rs.termHost
		s.mu.Unlock()
		resetQuicStream(hostStream, code)
		return
	}
	rs.hostStream = hostStream
	networkID := rs.room.id
	serviceID := rs.serviceID
	s.mu.Unlock()

	preamble, err := json.Marshal(protocol.StreamHello{NetworkID: networkID, ServiceID: serviceID, Protocol: protocol.ProtocolTCP})
	if err != nil || len(preamble) > protocol.MaxStreamPreamblePayload {
		s.abortRelayStream(rs, protocol.RelayErrProtocolError, protocol.RelayErrProtocolError)
		return
	}
	_ = hostStream.SetWriteDeadline(time.Now().Add(relayPreambleWriteTimeout))
	if err := protocol.WriteFrame(hostStream, protocol.Frame{Type: protocol.TypeStreamHello, Payload: preamble}); err != nil {
		s.abortRelayStream(rs, protocol.RelayErrHostOffline, protocol.RelayErrHostOffline)
		return
	}
	_ = hostStream.SetWriteDeadline(time.Time{})

	// 转发缓冲区不超过房间字节桶容量，保证每个分块都能被令牌桶容纳（避免大块饿死）。
	bufSize := relayBufferSize
	if burst := rs.room.bytesBucket.burstTokens(); burst < bufSize {
		bufSize = burst
	}
	if bufSize < 1 {
		bufSize = 1
	}
	var wg sync.WaitGroup
	wg.Add(2)
	// 成员 → 房主
	go func() {
		defer wg.Done()
		s.pumpRelay(rs, hostStream, rs.memberStream, bufSize)
	}()
	// 房主 → 成员
	go func() {
		defer wg.Done()
		s.pumpRelay(rs, rs.memberStream, hostStream, bufSize)
	}()
	wg.Wait()
	s.finishRelayStream(rs)
}

// pumpRelay 在一条方向上转发原始字节：
//   - 正常读到 EOF 时对 dst 调用 Close()（传播 FIN / 半关闭）；
//   - 读到对端重置错误时对 dst CancelWrite(同错误码)；
//   - 写 dst 失败且为对端流重置时对 src CancelRead(错误码)；
//   - 连接级错误（连接关闭/空闲超时等）只结束本方向泵，由连接清理逻辑决定对端流的
//     重置错误码（房主离线、成员被踢/断开、房间关闭、服务变更等），避免竞态下错误码不一致；
//   - 每个分块先经过房间字节令牌桶（不足时等待，形成背压）；流被终止时立即返回。
func (s *Server) pumpRelay(rs *relayStream, dst, src *quic.Stream, bufSize int) {
	buf := make([]byte, bufSize)
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if err := rs.room.bytesBucket.waitN(rs.ctx, float64(n)); err != nil {
				// 流已被终止（两端已由 terminateRelayStreamLocked 重置）。
				return
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				var se *quic.StreamError
				if errors.As(werr, &se) {
					src.CancelRead(se.ErrorCode)
				}
				return
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				_ = dst.Close()
			} else if rs.ctx.Err() != nil {
				return
			} else {
				var se *quic.StreamError
				if errors.As(rerr, &se) {
					dst.CancelWrite(se.ErrorCode)
				}
			}
			return
		}
	}
}
