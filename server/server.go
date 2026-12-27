// Package server 是 Game Link（鸽链）v0.2 中继服务端（gamelink/2）的实现。
//
// 它实现了 docs/protocol.md 中定义的服务端行为：QUIC/TLS 1.3 单 UDP 端口接入、
// 房主 Ed25519 认证、持久化网络（重启恢复、房主离线不关闭）、四级角色与权限、
// 每成员独立邀请码（只存哈希）、设备指纹绑定/永久拉黑、多所有者 TCP/UDP 中继、
// 管理员锁定与玩家配额降级、实时事件广播、资源上限与限流。
//
// 安全边界：服务端不访问玩家网络、不解析或记录中继负载，日志只包含时间、连接/网络/成员计数、
// 错误码、host_key_id、截断的网络/成员标识等非敏感元数据；绝不记录邀请密钥/哈希、设备指纹原文、
// 签名或 payload。
package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

const (
	// DefaultFlushDelay 是关闭连接前等待已排队事件（EVENT_KICKED/EVENT_NETWORK_DELETED/
	// EVENT_GOING_AWAY 等）被写出并送达的默认时间。
	DefaultFlushDelay = 75 * time.Millisecond
	// DefaultFailCloseGrace 是权威失败响应帧（如 MEMBER_JOIN 的 INVITE_INVALID/DEVICE_BANNED、
	// HOST_AUTH/MEMBER_RESUME 的认证失败）写出后等待对端确认的默认宽限上限。
	// 等待期间连接保持存活，QUIC 会重传未被确认的失败帧；对端读取失败响应后主动关闭连接
	// （或服务端停机）会提前结束等待。到期后仍以携带 `; code=<API错误码>` 的 reason 关闭。
	DefaultFailCloseGrace = 1 * time.Second
	// controlQueueSize 是每连接控制流出站队列容量；队列满视为慢客户端并断开。
	controlQueueSize = 256
	// controlWriteTimeout 是控制流单帧写入期限。
	controlWriteTimeout = 5 * time.Second
	// preambleReadTimeout 是请求者打开中继流后必须送达 STREAM_HELLO 的期限。
	preambleReadTimeout = 10 * time.Second
	// ownerOpenTimeout 是服务端向隧道所有者连接打开中继流的期限。
	ownerOpenTimeout = 10 * time.Second
	// relayPreambleWriteTimeout 是向所有者连接写入 STREAM_HELLO 前导帧的期限。
	relayPreambleWriteTimeout = 10 * time.Second
	// relayBufferSize 是 TCP 中继泵的默认转发缓冲区大小（可按网络字节桶容量缩小）。
	relayBufferSize = 32 * 1024
	// maxRateLimitedStreak 是单连接连续收到控制请求限流后仍未恢复时，判定为持续滥用并
	// 以 ConnErrRateLimited 断开的阈值。
	maxRateLimitedStreak = 16
	// maxMalformedRequests 是同一连接累计畸形请求（JSON 非法或 id==0）后允许断开的阈值。
	maxMalformedRequests = 3
	// goingAwayReconnectAfterMS 是 EVENT_GOING_AWAY 建议的重连等待毫秒数。
	goingAwayReconnectAfterMS = 1500
)

// Options 是 New 的可选参数；零值表示使用默认行为。
type Options struct {
	// Logger 为 nil 时丢弃日志。日志不得包含密钥、签名、指纹或中继负载。
	Logger *slog.Logger
	// Now 为协议时间戳（server_time、过期判断、revision 时间、UDP 空闲回收）的时钟；
	// nil 时使用 time.Now。限速桶与滑动窗口始终使用真实时钟。
	Now func() time.Time
	// AuthTimeout 是连接建立后必须完成认证的时限；<=0 时使用 transport.AuthTimeout（15s）。
	AuthTimeout time.Duration
	// FlushDelay 是“写出事件后关闭连接”（EVENT_KICKED/EVENT_NETWORK_DELETED/EVENT_GOING_AWAY
	// 等，权威信号为关闭码）前冲刷事件的等待时间；0 使用 DefaultFlushDelay；负值表示不等待。
	// 权威失败响应帧的交付不依赖该值（不再固定 sleep 后立即关闭），见 FailCloseGrace。
	FlushDelay time.Duration
	// FailCloseGrace 是权威失败响应帧写出后等待对端确认的宽限上限；0 使用
	// DefaultFailCloseGrace（1s）；负值表示不等待确认、写出后立即关闭。
	// 无论是否在宽限内获得确认，关闭 reason 都携带 `; code=<API错误码>` 兜底。
	FailCloseGrace time.Duration
	// VLANCapability 可选地覆盖服务端通告并执行的 VLAN 能力/限额（v0.2.5）。
	// nil 时使用 protocol.DefaultVLANCapability()，并把 max_datagram_size 收缩为
	// min(1200, limits.max_datagram_size)；非 nil 时必须通过 Validate 且
	// max_datagram_size 不得超过 limits.max_datagram_size（否则 New 返回错误）。
	VLANCapability *protocol.VLANCapability
}

// Server 是 Game Link 中继服务端实例。可安全地被多个 goroutine 使用。
type Server struct {
	cfg       config.ServerConfig
	limits    protocol.Limits
	rates     config.RateLimits
	logger    *slog.Logger
	hostPub   ed25519.PublicKey
	hostKeyID string
	tlsConfig *tls.Config
	quicConf  *quic.Config

	fingerprint protocol.Fingerprint

	now             func() time.Time
	authTimeout     time.Duration
	flushDelay      time.Duration
	failCloseGrace  time.Duration
	statePath       string
	goingAwayReconn int
	maxFragments    int
	// vlan 是本服务端通告并执行的 VLAN 能力/限额（New 之后只读；Options.VLANCapability 可选覆盖）。
	vlan protocol.VLANCapability

	ctx    context.Context
	cancel context.CancelFunc

	// startMu 保护 Start 与 socket/transport 生命周期。
	startMu   sync.Mutex
	started   bool
	listener  *quic.Listener
	transport *quic.Transport
	udpConn   net.PacketConn
	addr      atomic.Value // net.Addr

	closeOnce sync.Once
	closeErr  error

	// wg 跟踪 accept 循环、维护循环、每连接处理协程与中继流处理协程。
	wg sync.WaitGroup

	// mu 保护下列全部会话/持久化网络/中继/限流状态。持锁期间不做阻塞网络 I/O
	// （状态落盘为本地小文件同步写，可接受）。
	mu           sync.Mutex
	networks     map[protocol.NetworkID]*network
	routes       map[*route]struct{}
	conns        map[*conn]struct{}
	ips          map[string]*ipState
	nextConnSeq  uint64
	shuttingDown bool
}

// New 校验配置、加载 TLS 证书/私钥与 state_file（若存在），返回尚未开始监听的 Server。
//
// 为便于测试与进程内集成，cfg.Listen 允许使用端口 0（由系统分配临时 UDP 端口）；
// 其余字段按 config.ServerConfig 的默认值与严格校验处理。cfg 不会被修改。
//
// state_file 处理：为空=纯内存；文件不存在=空状态；存在=严格按 v2 加载。
// 旧版 v1 状态、损坏或非法状态会返回明确错误并拒绝启动（绝不覆盖旧文件）。
func New(cfg *config.ServerConfig, opts Options) (*Server, error) {
	if cfg == nil {
		return nil, errors.New("server: nil config")
	}
	c := *cfg
	if err := c.ApplyDefaults(); err != nil {
		return nil, fmt.Errorf("server: invalid config: %w", err)
	}
	finalListen := c.Listen
	if host, port, err := net.SplitHostPort(c.Listen); err == nil && port == "0" {
		c.Listen = net.JoinHostPort(host, "1")
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("server: invalid config: %w", err)
	}
	c.Listen = finalListen

	certPEM, err := readFileLimited(c.CertFile, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("server: read cert_file: %w", err)
	}
	keyPEM, err := readFileLimited(c.KeyFile, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("server: read key_file: %w", err)
	}
	cert, fp, err := transport.LoadServerCertificate(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("server: load server certificate: %w", err)
	}

	s := &Server{
		cfg:         c,
		limits:      c.Limits,
		rates:       c.RateLimits,
		hostPub:     ed25519.PublicKey(c.HostPublicKey[:]),
		hostKeyID:   protocol.HostKeyID(ed25519.PublicKey(c.HostPublicKey[:])),
		tlsConfig:   transport.ServerTLSConfig(cert),
		fingerprint: fp,
		statePath:   c.StateFile,
		networks:    make(map[protocol.NetworkID]*network),
		routes:      make(map[*route]struct{}),
		conns:       make(map[*conn]struct{}),
		ips:         make(map[string]*ipState),
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())

	if opts.Logger != nil {
		s.logger = opts.Logger
	} else {
		s.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if opts.Now != nil {
		s.now = opts.Now
	} else {
		s.now = time.Now
	}
	s.authTimeout = opts.AuthTimeout
	if s.authTimeout <= 0 {
		s.authTimeout = transport.AuthTimeout
	}
	switch {
	case opts.FlushDelay > 0:
		s.flushDelay = opts.FlushDelay
	case opts.FlushDelay < 0:
		s.flushDelay = 0
	default:
		s.flushDelay = DefaultFlushDelay
	}
	switch {
	case opts.FailCloseGrace > 0:
		s.failCloseGrace = opts.FailCloseGrace
	case opts.FailCloseGrace < 0:
		s.failCloseGrace = 0
	default:
		s.failCloseGrace = DefaultFailCloseGrace
	}

	s.quicConf = transport.ServerQUICConfig(c.Limits)
	// 分片计数上限：一条 UDP 消息最多 ceil(65507 / (max_datagram_size - 40)) 个分片。
	chunk := c.Limits.MaxDatagramSize - protocol.DatagramHeaderSize
	s.maxFragments = (protocol.MaxUDPPayloadSize + chunk - 1) / chunk

	// VLAN 能力（v0.2.5）：默认值；max_datagram_size 与 limits.max_datagram_size 取较小者（≤1200）。
	// 服务端严格按通告值执行房间/租约上限、包上限、分片边界与限速。
	vlanCap := protocol.DefaultVLANCapability()
	if s.limits.MaxDatagramSize < vlanCap.MaxDatagramSize {
		vlanCap.MaxDatagramSize = s.limits.MaxDatagramSize
	}
	if opts.VLANCapability != nil {
		vlanCap = *opts.VLANCapability
	}
	if err := vlanCap.Validate(); err != nil {
		return nil, fmt.Errorf("server: invalid vlan capability: %w", err)
	}
	if vlanCap.MaxDatagramSize > s.limits.MaxDatagramSize {
		return nil, fmt.Errorf("server: vlan capability max_datagram_size=%d exceeds limits.max_datagram_size=%d", vlanCap.MaxDatagramSize, s.limits.MaxDatagramSize)
	}
	s.vlan = vlanCap

	if err := s.loadState(); err != nil {
		return nil, err
	}
	return s, nil
}

// Fingerprint 返回服务端 TLS 叶子证书的 SHA-256 指纹（客户端固定信任用）。
func (s *Server) Fingerprint() protocol.Fingerprint { return s.fingerprint }

// Addr 返回实际监听地址；在 Start 成功之前为 nil。
func (s *Server) Addr() net.Addr {
	if v := s.addr.Load(); v != nil {
		return v.(net.Addr)
	}
	return nil
}

// Start 绑定 cfg.Listen 指定的 UDP 地址（支持端口 0）并开始接受 QUIC 连接。
func (s *Server) Start() (net.Addr, error) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.started {
		return s.Addr(), errors.New("server: already started")
	}
	select {
	case <-s.ctx.Done():
		return nil, errors.New("server: already shut down")
	default:
	}
	udpAddr, err := net.ResolveUDPAddr("udp", s.cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("server: resolve listen address: %w", err)
	}
	pc, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("server: listen udp %s: %w", s.cfg.Listen, err)
	}
	if err := s.serve(pc); err != nil {
		_ = pc.Close()
		return nil, err
	}
	s.started = true
	return s.Addr(), nil
}

// serve 在已绑定的 UDP 套接字上创建 QUIC transport/listener 并启动后台循环。
// 调用方持有 startMu。
func (s *Server) serve(pc net.PacketConn) error {
	tr := &quic.Transport{Conn: pc}
	ln, err := tr.Listen(s.tlsConfig, s.quicConf)
	if err != nil {
		_ = tr.Close()
		return fmt.Errorf("server: quic listen: %w", err)
	}
	s.udpConn = pc
	s.transport = tr
	s.listener = ln
	s.addr.Store(ln.Addr())

	s.wg.Add(2)
	go s.acceptLoop(ln)
	go s.maintenanceLoop()

	s.logger.Info("game link relay listening",
		"addr", ln.Addr().String(),
		"host_key_id", s.hostKeyID,
		"fingerprint", s.fingerprint.String(),
		"state_file", s.statePath != "",
	)
	return nil
}

// acceptLoop 接受已完成的 QUIC 握手并为每个连接启动处理协程。
func (s *Server) acceptLoop(ln *quic.Listener) {
	defer s.wg.Done()
	for {
		qc, err := ln.Accept(s.ctx)
		if err != nil {
			select {
			case <-s.ctx.Done():
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			s.logger.Warn("accept failed", "error", err)
			continue
		}
		s.wg.Add(1)
		go s.handleConn(qc)
	}
}

// handleConn 是每连接的顶层入口（含 panic 恢复边界）。
func (s *Server) handleConn(qc *quic.Conn) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("connection handler panic recovered")
			_ = qc.CloseWithError(quic.ApplicationErrorCode(protocol.ConnErrProtocolError), "internal error")
		}
	}()
	c := s.admitConn(qc)
	if c == nil {
		return
	}
	c.run()
}

// admitConn 在全局/单 IP 连接数、握手接受速率限制下接纳连接；被拒绝时以对应的应用错误码关闭。
func (s *Server) admitConn(qc *quic.Conn) *conn {
	ip := remoteIPString(qc.RemoteAddr())
	now := time.Now()
	s.mu.Lock()
	if s.shuttingDown {
		s.mu.Unlock()
		_ = qc.CloseWithError(quic.ApplicationErrorCode(protocol.ConnErrGoingAway), "server shutting down")
		return nil
	}
	if len(s.conns) >= s.cfg.MaxConnections {
		s.mu.Unlock()
		_ = qc.CloseWithError(quic.ApplicationErrorCode(protocol.ConnErrServerBusy), "server busy")
		return nil
	}
	st := s.ipStateLocked(ip)
	st.lastSeen = now
	if st.active >= s.rates.MaxConnectionsPerIP {
		s.mu.Unlock()
		_ = qc.CloseWithError(quic.ApplicationErrorCode(protocol.ConnErrServerBusy), "too many connections from ip")
		return nil
	}
	if !st.attempts.allow() {
		s.mu.Unlock()
		_ = qc.CloseWithError(quic.ApplicationErrorCode(protocol.ConnErrRateLimited), "connection rate limited")
		return nil
	}
	st.active++
	s.nextConnSeq++
	ctrlRate := float64(s.rates.ControlRequestsPerSecondPerConn)
	openRate := float64(s.rates.RelayOpensPerSecondPerConn)
	dgramRate := float64(s.rates.DatagramsPerSecondPerConn)
	// VLAN 每连接入向令牌桶（burst = rate）与独立有界重组器（默认 64 未完成、5 秒超时、最旧淘汰）。
	vlanPktRate := float64(s.vlan.PacketsPerSecondPerConn)
	vlanByteRate := float64(s.vlan.BytesPerSecondPerConn)
	c := &conn{
		srv:             s,
		qc:              qc,
		seq:             s.nextConnSeq,
		ip:              ip,
		out:             make(chan outReq, controlQueueSize),
		writerDone:      make(chan struct{}),
		dgramDone:       make(chan struct{}),
		acceptDone:      make(chan struct{}),
		hostNets:        make(map[protocol.NetworkID]*network),
		relayStreams:    make(map[*relayStream]struct{}),
		requesterRoutes: make(map[requesterFlowKey]*route),
		ownerRoutes:     make(map[uint32]*route),
		nextRouteID:     randomRouteStart(),
		ctrlBucket:      newTokenBucket(ctrlRate, ctrlRate),
		openBucket:      newTokenBucket(openRate, openRate),
		dgramBucket:     newTokenBucket(dgramRate, dgramRate),
		vlanPktBucket:   newTokenBucket(vlanPktRate, vlanPktRate),
		vlanByteBucket:  newTokenBucket(vlanByteRate, vlanByteRate),
		vlanReasm:       protocol.NewVLANReassembler(protocol.VLANReassemblerOptions{}),
		vlanOut:         make(chan [][]byte, vlanOutQueueSize),
		vlanDone:        make(chan struct{}),
	}
	s.conns[c] = struct{}{}
	c.authTimer = time.AfterFunc(s.authTimeout, func() { s.onAuthTimeout(c) })
	s.mu.Unlock()
	return c
}

// onAuthTimeout 在连接建立后超过 AuthTimeout 仍未完成认证时关闭连接。
func (s *Server) onAuthTimeout(c *conn) {
	s.mu.Lock()
	if c.detached || c.authenticated {
		s.mu.Unlock()
		return
	}
	c.authExpired = true
	s.mu.Unlock()
	c.closeImmediate(protocol.ConnErrAuthFailed, "authentication timeout")
}

// maintenanceLoop 周期性回收空闲 UDP 路由并清理空闲的 IP 限流状态。
func (s *Server) maintenanceLoop() {
	defer s.wg.Done()
	interval := time.Duration(s.limits.UDPFlowIdleSeconds) * time.Second / 4
	if interval < 250*time.Millisecond {
		interval = 250 * time.Millisecond
	}
	if interval > 5*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.reaperTick()
		}
	}
}

func (s *Server) reaperTick() {
	s.reapExpiredRoutes()
	s.mu.Lock()
	s.pruneIPsLocked(time.Now())
	s.mu.Unlock()
}

// Shutdown 优雅停机：停止接受新连接，先落盘，向已认证会话发送 EVENT_GOING_AWAY 后以
// ConnErrGoingAway 关闭，并等待连接处理协程退出或 ctx 到期。可重复调用。
// 停机不会删除网络/成员/隧道：状态已落盘，重启后由房主 NETWORK_OPEN、成员 MEMBER_RESUME 恢复在线。
func (s *Server) Shutdown(ctx context.Context) error {
	s.closeOnce.Do(func() {
		if ctx == nil {
			ctx = context.Background()
		}
		// 1. 停止接新连接与维护循环。
		s.startMu.Lock()
		if s.listener != nil {
			_ = s.listener.Close()
		}
		s.startMu.Unlock()
		s.cancel()

		// 2. 标记停机并落盘（此时所有会话状态仍然完整）。
		s.mu.Lock()
		s.shuttingDown = true
		_ = s.persistLocked()
		conns := make([]*conn, 0, len(s.conns))
		for c := range s.conns {
			conns = append(conns, c)
		}
		authed := make([]bool, len(conns))
		for i, c := range conns {
			authed[i] = c.authenticated && c.kind != sessNone
		}
		s.mu.Unlock()

		// 3. 通知并关闭所有连接。
		for i, c := range conns {
			if authed[i] {
				ev, err := encodeEvent(protocol.TypeEventGoingAway, protocol.GoingAwayEvent{
					Reason:           "server shutdown",
					ReconnectAfterMS: goingAwayReconnectAfterMS,
				})
				if err == nil {
					c.enqueueClose(&ev, protocol.ConnErrGoingAway, "server shutdown")
					continue
				}
			}
			c.closeImmediate(protocol.ConnErrGoingAway, "server shutdown")
		}

		// 4. 等待处理协程退出（受 ctx 约束）。
		done := make(chan struct{})
		go func() {
			s.wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			s.closeErr = ctx.Err()
			// 强制关闭残余连接，帮助协程退出。
			s.mu.Lock()
			for c := range s.conns {
				c.closeImmediate(protocol.ConnErrGoingAway, "server shutdown")
			}
			s.mu.Unlock()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		}

		// 5. 释放 QUIC transport 与 UDP 套接字。
		s.startMu.Lock()
		if s.transport != nil {
			_ = s.transport.Close()
		}
		if s.udpConn != nil {
			_ = s.udpConn.Close()
		}
		s.startMu.Unlock()
		s.logger.Info("game link relay stopped")
	})
	return s.closeErr
}

// remoteIPString 返回对端 IP 的规范文本形式（IPv4-mapped IPv6 归一为 IPv4）。
func remoteIPString(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		host = addr.String()
	}
	if ip, perr := netip.ParseAddr(host); perr == nil {
		return ip.Unmap().String()
	}
	return host
}

// randomRouteStart 返回随机的非零初始 route_id 计数值。
func randomRouteStart() uint32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		v := binary.BigEndian.Uint32(b[:])
		if v != 0 {
			return v
		}
	}
	return 1
}

// encodeEvent 把一个事件载荷编码为控制流事件帧（硬上限 MaxControlPayload）。
func encodeEvent(t protocol.MessageType, payload any) (protocol.Frame, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return protocol.Frame{}, err
	}
	if len(b) > protocol.MaxControlPayload {
		return protocol.Frame{}, protocol.ErrFrameTooLarge
	}
	return protocol.Frame{Type: t, Payload: b}, nil
}

// encodeEventFor 编码事件并确保不超过本服务端通告的 max_control_payload。
func (s *Server) encodeEventFor(t protocol.MessageType, payload any) (protocol.Frame, error) {
	f, err := encodeEvent(t, payload)
	if err != nil {
		return protocol.Frame{}, err
	}
	if len(f.Payload) > s.limits.MaxControlPayload {
		return protocol.Frame{}, protocol.ErrFrameTooLarge
	}
	return f, nil
}

// readFileLimited 读取小文件（证书/私钥），限制大小避免异常输入耗尽内存。
func readFileLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file %s exceeds %d bytes", path, limit)
	}
	return data, nil
}

func isWindows() bool { return runtime.GOOS == "windows" }
