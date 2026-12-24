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

// relayStream 是一对桥接的 TCP 中继流：请求者连接上打开的一条 QUIC 双向流与
// 服务端向隧道所有者连接发起的一条 QUIC 双向流。请求者与所有者均可是房主会话或成员会话
// （任一已绑定网络且非该隧道所有者的会话；所有角色都可作为请求者）。
// 全部字段由 Server.mu 保护（requesterStream/ownerStream 指针本身在登记/挂接时设置）。
type relayStream struct {
	net             *network
	serviceID       protocol.ServiceID
	requester       *conn
	owner           *conn
	requesterStream *quic.Stream
	ownerStream     *quic.Stream // 服务端向所有者连接打开期间可能短暂为 nil
	ctx             context.Context
	cancel          context.CancelFunc

	dead          bool
	termRequester protocol.RelayErrorCode
	termOwner     protocol.RelayErrorCode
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

// countRequesterStreams 返回连接作为请求者的活动 TCP 中继流数（控制流不计）。
func countRequesterStreams(c *conn) int {
	n := 0
	for rs := range c.relayStreams {
		if rs.requester == c {
			n++
		}
	}
	return n
}

// countOwnerStreams 返回连接作为隧道所有者的活动入站 TCP 中继流数（跨其全部自有隧道/多网络）。
func countOwnerStreams(c *conn) int {
	n := 0
	for rs := range c.relayStreams {
		if rs.owner == c {
			n++
		}
	}
	return n
}

// registerRelayStreamLocked 把中继流登记到网络与双方连接的计数集合中（计数立即生效）。
func (s *Server) registerRelayStreamLocked(rs *relayStream) {
	rs.net.streams[rs] = struct{}{}
	rs.requester.relayStreams[rs] = struct{}{}
	rs.owner.relayStreams[rs] = struct{}{}
}

// terminateRelayStreamLocked 终止一条中继流：从全部计数集合移除，并以指定错误码重置两端流
// （请求者侧使用 requesterCode，所有者侧使用 ownerCode）。幂等：已终止的流直接返回。
func (s *Server) terminateRelayStreamLocked(rs *relayStream, requesterCode, ownerCode protocol.RelayErrorCode) {
	if rs.dead {
		return
	}
	rs.dead = true
	rs.termRequester = requesterCode
	rs.termOwner = ownerCode
	delete(rs.net.streams, rs)
	delete(rs.requester.relayStreams, rs)
	delete(rs.owner.relayStreams, rs)
	if rs.cancel != nil {
		rs.cancel()
	}
	resetQuicStream(rs.requesterStream, requesterCode)
	resetQuicStream(rs.ownerStream, ownerCode)
}

// abortRelayStream 在锁内终止一条仍在建立中的中继流。
func (s *Server) abortRelayStream(rs *relayStream, requesterCode, ownerCode protocol.RelayErrorCode) {
	s.mu.Lock()
	s.terminateRelayStreamLocked(rs, requesterCode, ownerCode)
	s.mu.Unlock()
}

// finishRelayStream 在两个方向都结束后释放未终止流的登记与计数。
func (s *Server) finishRelayStream(rs *relayStream) {
	s.mu.Lock()
	if !rs.dead {
		rs.dead = true
		delete(rs.net.streams, rs)
		delete(rs.requester.relayStreams, rs)
		delete(rs.owner.relayStreams, rs)
	}
	if rs.cancel != nil {
		rs.cancel()
	}
	rs.requesterStream = nil
	rs.ownerStream = nil
	s.mu.Unlock()
}

// dropConnRelaysLocked 终止与连接 c 相关的全部中继流与 UDP 路由（c 可以是房主或成员、请求者或所有者）。
//   - c 作为请求者打开的流：两侧以 t.requesterCode 重置；
//   - c 作为所有者的入站流：两侧以 t.ownerCode 重置（请求者流默认 OwnerOffline）；
//   - c 的请求者路由与所有者路由全部删除。
func (s *Server) dropConnRelaysLocked(c *conn, t relayTerm) {
	for rs := range c.relayStreams {
		if rs.requester == c {
			s.terminateRelayStreamLocked(rs, t.requesterCode, t.requesterCode)
		}
		if rs.owner == c {
			s.terminateRelayStreamLocked(rs, t.ownerCode, t.ownerCode)
		}
	}
	for _, rt := range c.requesterRoutes {
		s.removeRouteLocked(rt)
	}
	for _, rt := range c.ownerRoutes {
		s.removeRouteLocked(rt)
	}
}

// dropNetworkRelaysLocked 终止网络内全部中继流与 UDP 路由（网络删除、房主接管）。
func (s *Server) dropNetworkRelaysLocked(n *network, t relayTerm) {
	for rs := range n.streams {
		s.terminateRelayStreamLocked(rs, t.requesterCode, t.ownerCode)
	}
	for rt := range n.routes {
		s.removeRouteLocked(rt)
	}
}

// dropServiceRelaysLocked 终止网络内某个 service_id 下的全部中继流与 UDP 路由。
func (s *Server) dropServiceRelaysLocked(n *network, sid protocol.ServiceID, t relayTerm) {
	for rs := range n.streams {
		if rs.serviceID == sid {
			s.terminateRelayStreamLocked(rs, t.requesterCode, t.ownerCode)
		}
	}
	for rt := range n.routes {
		if rt.serviceID == sid {
			s.removeRouteLocked(rt)
		}
	}
}

// serveRelayStream 处理一条由客户端打开的额外双向流（任一已认证并绑定网络的会话都可作为请求者）。
// 任何拒绝都通过重置该请求者流的中继错误码表达；不会向所有者打开流。
func (s *Server) serveRelayStream(c *conn, st *quic.Stream) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("relay stream handler panic recovered", "conn", c.seq)
			resetQuicStream(st, protocol.RelayErrProtocolError)
		}
	}()

	// 1. 会话检查：只有已认证并绑定网络的房主/成员会话可以打开额外双向流（不读取前导）。
	s.mu.Lock()
	allowed := !c.detached && c.authenticated && (c.kind == sessHost || c.kind == sessMember)
	s.mu.Unlock()
	if !allowed {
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

	// 3. 会话/绑定/前导协议/隧道/状态优先级/所有者在线/并发/速率校验，并原子登记。
	rs, reject := s.acceptRelayStream(c, st, hello)
	if reject != 0 {
		resetQuicStream(st, reject)
		return
	}
	s.bridgeRelayStream(rs)
}

// acceptRelayStream 在 Server.mu 下完成中继流的全部准入校验；成功时登记并返回 rs。
// 校验顺序严格按 docs/protocol.md §6.1 表格（1→11）。
func (s *Server) acceptRelayStream(c *conn, st *quic.Stream, hello protocol.StreamHello) (*relayStream, protocol.RelayErrorCode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 1) 会话已认证/角色/绑定网络。
	if c.detached || !c.authenticated {
		return nil, protocol.RelayErrForbidden
	}
	var n *network
	switch c.kind {
	case sessHost:
		n = c.hostNets[hello.NetworkID]
		if n == nil || n.deleted || n.host != c {
			return nil, protocol.RelayErrForbidden
		}
	case sessMember:
		n = c.memberNet
		if n == nil || n.deleted || n.id != hello.NetworkID {
			return nil, protocol.RelayErrForbidden
		}
		if rec := n.members[c.memberID]; rec == nil || rec.conn != c {
			return nil, protocol.RelayErrForbidden
		}
	default:
		return nil, protocol.RelayErrForbidden
	}
	// 2) 前导协议字段必须为 tcp。
	if hello.Protocol != protocol.ProtocolTCP {
		return nil, protocol.RelayErrProtocolError
	}
	// 3) 隧道存在且协议为 tcp。
	tun := n.tunnels[hello.ServiceID]
	if tun == nil || tun.Protocol != protocol.ProtocolTCP {
		return nil, protocol.RelayErrServiceNotFound
	}
	// 4) 请求者不得请求自己拥有的隧道。
	if c.ownsTunnelLocked(n, tun) {
		return nil, protocol.RelayErrForbidden
	}
	// 5→8) 状态优先级：guest_retained → lock → quota_disabled → !enabled。
	switch {
	case tun.GuestRetained:
		return nil, protocol.RelayErrGuestRetained
	case tun.Lock != nil:
		return nil, protocol.RelayErrTunnelLocked
	case tun.QuotaDisabled:
		return nil, protocol.RelayErrQuotaDisabled
	case !tun.Enabled:
		return nil, protocol.RelayErrTunnelDisabled
	}
	// 9) 所有者在线并绑定该网络。
	owner := s.ownerConnLocked(n, tun)
	if owner == nil || owner == c || owner.detached || owner.closing.Load() {
		return nil, protocol.RelayErrOwnerOffline
	}
	if tun.OwnerType == protocol.OwnerTypeHost {
		if owner.kind != sessHost || owner.hostNets[n.id] != n {
			return nil, protocol.RelayErrOwnerOffline
		}
	} else {
		if owner.kind != sessMember || owner.memberNet != n || owner.memberID != tun.OwnerID {
			return nil, protocol.RelayErrOwnerOffline
		}
		if rec := n.members[tun.OwnerID]; rec == nil || rec.conn != owner {
			return nil, protocol.RelayErrOwnerOffline
		}
	}
	// 10) 请求者并发请求流 / 所有者并发入站流上限。
	if countRequesterStreams(c) >= s.limits.MaxRelayStreamsPerConn || countOwnerStreams(owner) >= s.limits.MaxRelayStreamsPerOwner {
		return nil, protocol.RelayErrTooManyStreams
	}
	// 11) 打开中继流速率。
	if !c.openBucket.allow() {
		return nil, protocol.RelayErrRateLimited
	}
	ctx, cancel := context.WithCancel(context.Background())
	rs := &relayStream{
		net:             n,
		serviceID:       hello.ServiceID,
		requester:       c,
		owner:           owner,
		requesterStream: st,
		ctx:             ctx,
		cancel:          cancel,
	}
	s.registerRelayStreamLocked(rs)
	return rs, 0
}

// bridgeRelayStream 在所有者连接上打开一条新流、写入 STREAM_HELLO 前导，然后双向转发原始字节。
// 请求者连接与所有者连接同一规则（无论房主或成员）。
func (s *Server) bridgeRelayStream(rs *relayStream) {
	owner := rs.owner
	openCtx, cancelOpen := context.WithTimeout(owner.qc.Context(), ownerOpenTimeout)
	ownerStream, err := owner.qc.OpenStreamSync(openCtx)
	cancelOpen()
	if err != nil {
		s.abortRelayStream(rs, protocol.RelayErrOwnerOffline, protocol.RelayErrOwnerOffline)
		return
	}
	// 挂接所有者流；若打开期间已被终止（所有者离线/接管/服务变化/网络删除等），重置新流。
	s.mu.Lock()
	if rs.dead {
		code := rs.termOwner
		s.mu.Unlock()
		resetQuicStream(ownerStream, code)
		return
	}
	rs.ownerStream = ownerStream
	networkID := rs.net.id
	serviceID := rs.serviceID
	s.mu.Unlock()

	preamble, err := json.Marshal(protocol.StreamHello{NetworkID: networkID, ServiceID: serviceID, Protocol: protocol.ProtocolTCP})
	if err != nil || len(preamble) > protocol.MaxStreamPreamblePayload {
		s.abortRelayStream(rs, protocol.RelayErrProtocolError, protocol.RelayErrProtocolError)
		return
	}
	_ = ownerStream.SetWriteDeadline(time.Now().Add(relayPreambleWriteTimeout))
	if err := protocol.WriteFrame(ownerStream, protocol.Frame{Type: protocol.TypeStreamHello, Payload: preamble}); err != nil {
		s.abortRelayStream(rs, protocol.RelayErrOwnerOffline, protocol.RelayErrOwnerOffline)
		return
	}
	_ = ownerStream.SetWriteDeadline(time.Time{})

	// 转发缓冲区不超过网络字节桶容量，保证每个分块都能被令牌桶容纳（避免大块饿死）。
	bufSize := relayBufferSize
	if burst := rs.net.bytesBucket.burstTokens(); burst < bufSize {
		bufSize = burst
	}
	if bufSize < 1 {
		bufSize = 1
	}
	requesterStream := rs.requesterStream
	var wg sync.WaitGroup
	wg.Add(2)
	// 请求者 → 所有者
	go func() {
		defer wg.Done()
		s.pumpRelay(rs, ownerStream, requesterStream, bufSize)
	}()
	// 所有者 → 请求者
	go func() {
		defer wg.Done()
		s.pumpRelay(rs, requesterStream, ownerStream, bufSize)
	}()
	wg.Wait()
	s.finishRelayStream(rs)
}

// pumpRelay 在一条方向上转发原始字节：
//   - 正常读到 EOF 时对 dst 调用 Close()（传播 FIN / 半关闭）；
//   - 读到对端重置错误时对 dst CancelWrite(同错误码)；
//   - 写 dst 失败且为对端流重置时对 src CancelRead(错误码)；
//   - 连接级错误（连接关闭/空闲超时等）只结束本方向泵，由连接清理逻辑决定对端流的
//     重置错误码（所有者离线、请求者断开、网络删除、服务变更等），避免竞态下错误码不一致；
//   - 每个分块先经过网络字节令牌桶（不足时等待，形成背压）；流被终止时立即返回。
func (s *Server) pumpRelay(rs *relayStream, dst, src *quic.Stream, bufSize int) {
	buf := make([]byte, bufSize)
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if err := rs.net.bytesBucket.waitN(rs.ctx, float64(n)); err != nil {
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
					// 以对端重置错误码中止目标流（同时发出 RESET_STREAM 与 STOP_SENDING，
					// 保证对端读取立即得到同一中继错误码）。
					dst.CancelWrite(se.ErrorCode)
					dst.CancelRead(se.ErrorCode)
				}
			}
			return
		}
	}
}
