package tests

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// ---------------------------------------------------------------------------
// 测试时钟
// ---------------------------------------------------------------------------

// fakeClock 是可注入 server.Options.Now 的测试时钟（仅用于服务端协议时间戳/过期判断）。
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(at time.Time) *fakeClock { return &fakeClock{now: at} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// ---------------------------------------------------------------------------
// 线程安全的日志缓冲（用于断言服务端日志不泄漏密钥/载荷）
// ---------------------------------------------------------------------------

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// ---------------------------------------------------------------------------
// 真实中继服务端测试环境（进程内，QUIC 监听 127.0.0.1）
// ---------------------------------------------------------------------------

// relayEnv 是一个运行中的真实 Game Link 服务端实例及其测试参数。
type relayEnv struct {
	t        *testing.T
	dir      string
	cfg      config.ServerConfig
	opts     server.Options
	srv      *server.Server
	addr     string
	fp       protocol.Fingerprint
	hostKey  string
	hostPub  protocol.PublicKey
	hostPriv ed25519.PrivateKey
	clock    *fakeClock
	logBuf   *syncBuffer
}

type relayOptions struct {
	fixed       bool // 预先保留一个固定 UDP 端口（重启后地址不变）
	noState     bool // 纯内存模式（不写 state_file）
	mutate      func(*config.ServerConfig)
	optMutate   func(*server.Options)
	clock       *fakeClock
	authTimeout time.Duration
	logLevel    slog.Level
	logBuf      *syncBuffer
}

// relaxRates 放宽按 IP/连接限速，避免端到端测试里频繁重连被误限流；限流专项测试会再收紧。
func relaxRates(cfg *config.ServerConfig) {
	rl := cfg.RateLimits
	rl.MaxConnectionsPerIP = 512
	rl.ConnectionAttemptsPerSecondPerIP = 2000
	rl.AuthFailuresPerMinutePerIP = 10000
	rl.JoinAttemptsPerMinutePerIP = 10000
	rl.ControlRequestsPerSecondPerConn = 2000
	rl.RelayOpensPerSecondPerConn = 2000
	rl.DatagramsPerSecondPerConn = 200000
	rl.DatagramsPerSecondPerRoom = 200000
	rl.RelayBytesPerSecondPerRoom = 1 << 30
	cfg.RateLimits = rl
}

// reserveUDPAddr 保留一个当前空闲的 127.0.0.1 UDP 端口并返回 "127.0.0.1:<port>"。
func reserveUDPAddr(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("reserve udp address: %v", err)
	}
	addr := pc.LocalAddr().String()
	_ = pc.Close()
	return addr
}

func newRelayEnv(t *testing.T, ro relayOptions) *relayEnv {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-qa-relay", time.Now(), 24*time.Hour)
	if err != nil {
		t.Fatalf("generate cert: %v", err)
	}
	certPath := filepath.Join(dir, "server.crt.pem")
	keyPath := filepath.Join(dir, "server.key.pem")
	if err := os.WriteFile(certPath, cert.CertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, cert.KeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		t.Fatalf("parse host key: %v", err)
	}
	priv, pub := protocol.DeriveHostKeyPair(raw)

	cfg := config.DefaultServerConfig()
	cfg.Listen = "127.0.0.1:0"
	if ro.fixed {
		cfg.Listen = reserveUDPAddr(t)
	}
	cfg.ServerName = "Game Link QA Relay"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if !ro.noState {
		cfg.StateFile = filepath.Join(dir, "data", "state.json")
	}
	relaxRates(&cfg)
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults: %v", err)
	}
	if ro.mutate != nil {
		ro.mutate(&cfg)
	}
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults after mutate: %v", err)
	}

	env := &relayEnv{t: t, dir: dir, cfg: cfg, hostKey: hostKey, hostPub: protocol.PublicKeyFromEd25519(pub), hostPriv: priv, clock: ro.clock}
	if ro.logBuf != nil {
		env.logBuf = ro.logBuf
		env.opts.Logger = slog.New(slog.NewTextHandler(ro.logBuf, &slog.HandlerOptions{Level: ro.logLevel}))
	} else {
		env.opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if ro.clock != nil {
		env.opts.Now = ro.clock.Now
	}
	env.opts.FlushDelay = 5 * time.Millisecond
	if ro.authTimeout > 0 {
		env.opts.AuthTimeout = ro.authTimeout
	}
	if ro.optMutate != nil {
		ro.optMutate(&env.opts)
	}
	if err := env.startServer(); err != nil {
		t.Fatalf("start relay: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = env.srv.Shutdown(ctx)
	})
	return env
}

func (e *relayEnv) startServer() error {
	cfg := e.cfg // 值拷贝：server.New 接受指针并自行拷贝，不会改写 e.cfg
	srv, err := server.New(&cfg, e.opts)
	if err != nil {
		return err
	}
	addr, err := srv.Start()
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
		return err
	}
	e.srv = srv
	e.addr = addr.String()
	e.fp = srv.Fingerprint()
	return nil
}

// restart 以同一配置/同一 state_file/同一监听地址重启真实服务端（模拟服务器重启或升级）。
func (e *relayEnv) restart() {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if err := e.srv.Shutdown(ctx); err != nil {
		cancel()
		e.t.Fatalf("shutdown before restart: %v", err)
	}
	cancel()
	deadline := time.Now().Add(4 * time.Second)
	for {
		if err := e.startServer(); err == nil {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("relay did not restart on %s", e.cfg.Listen)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// stateFilePath 返回 state_file 路径。
func (e *relayEnv) stateFilePath() string { return e.cfg.StateFile }

// ---------------------------------------------------------------------------
// 原始协议客户端（独立实现，仅使用 pkg/protocol 公开 API）
// ---------------------------------------------------------------------------

// rawClient 是测试用的 QUIC 控制流客户端：后台读循环按请求 id 分发响应，事件进入通道。
type rawClient struct {
	t       *testing.T
	env     *relayEnv
	conn    *quic.Conn
	ctrl    *quic.Stream
	fw      *protocol.FrameWriter
	writeMu sync.Mutex
	nextID  atomic.Uint64

	mu        sync.Mutex
	pending   map[uint64]chan *protocol.Response
	unmatched chan *protocol.Response // 无等待者的响应（如畸形请求的 id 回显），供原始场景断言
	events    chan protocol.Frame
	done      chan struct{}
	readErr   error
	lastNonce protocol.Nonce // 最近一次 HELLO 返回的服务端 nonce（测试辅助）
}

// dialRaw 以服务端固定指纹拨号并打开控制流（尚未发送 HELLO）。
func (e *relayEnv) dialRaw(t *testing.T) *rawClient {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(e.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, e.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		t.Fatalf("dial relay %s: %v", e.addr, err)
	}
	ctrl, err := conn.OpenStreamSync(ctx)
	if err != nil {
		_ = conn.CloseWithError(0, "qa: open control stream failed")
		t.Fatalf("open control stream: %v", err)
	}
	return e.newRawClient(t, conn, ctrl)
}

// newRawClient 在已建立的连接/控制流上启动读循环并注册清理。
func (e *relayEnv) newRawClient(t *testing.T, conn *quic.Conn, ctrl *quic.Stream) *rawClient {
	t.Helper()
	c := &rawClient{
		t: t, env: e, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl),
		pending:   make(map[uint64]chan *protocol.Response),
		unmatched: make(chan *protocol.Response, 64),
		events:    make(chan protocol.Frame, 512),
		done:      make(chan struct{}),
	}
	go c.readLoop()
	t.Cleanup(func() { _ = conn.CloseWithError(0, "qa test finished") })
	return c
}

// tryDialRaw 尝试拨号并打开控制流；连接在建立阶段即被服务端拒绝时返回 nil（不使测试失败）。
func (e *relayEnv) tryDialRaw(t *testing.T) *rawClient {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(e.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, e.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		return nil
	}
	st, err := conn.OpenStreamSync(ctx)
	if err != nil {
		_ = conn.CloseWithError(0, "qa: rejected during handshake")
		return nil
	}
	return e.newRawClient(t, conn, st)
}

func (c *rawClient) readLoop() {
	defer close(c.done)
	for {
		f, err := protocol.ReadFrame(c.ctrl, protocol.MaxControlPayload)
		if err != nil {
			c.mu.Lock()
			c.readErr = err
			c.mu.Unlock()
			return
		}
		switch {
		case f.Type.IsResponse():
			resp, perr := protocol.ParseResponse(f)
			if perr != nil {
				continue
			}
			c.mu.Lock()
			ch := c.pending[resp.ID]
			delete(c.pending, resp.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- resp
			} else {
				select {
				case c.unmatched <- resp:
				default:
				}
			}
		case f.Type.IsEvent():
			select {
			case c.events <- f:
			default:
			}
		}
	}
}

func (c *rawClient) nextReqID() uint64 {
	for {
		id := c.nextID.Add(1)
		if id != 0 {
			return id
		}
	}
}

// call 发送请求（自动填写结构体的 ID 字段）并等待同 id 的响应。
func (c *rawClient) call(reqType protocol.MessageType, req any) (*protocol.Response, error) {
	c.t.Helper()
	id := c.nextReqID()
	if req != nil {
		v := reflect.ValueOf(req)
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return nil, errors.New("rawClient.call: req must be a non-nil pointer")
		}
		f := v.Elem().FieldByName("ID")
		if !f.IsValid() || !f.CanSet() {
			return nil, errors.New("rawClient.call: req has no settable ID field")
		}
		f.SetUint(id)
	}
	frame, err := protocol.RequestFrame(reqType, req)
	if err != nil {
		return nil, err
	}
	return c.callFrameWithID(reqType, id, frame)
}

func (c *rawClient) callFrameWithID(reqType protocol.MessageType, id uint64, frame protocol.Frame) (*protocol.Response, error) {
	ch := make(chan *protocol.Response, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()
	if err := c.sendFrame(frame); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case resp := <-ch:
		return resp, nil
	case <-c.done:
		c.mu.Lock()
		rerr := c.readErr
		c.mu.Unlock()
		return nil, fmt.Errorf("connection closed while waiting for %s response id=%d: %w", reqType, id, rerr)
	case <-time.After(6 * time.Second):
		return nil, fmt.Errorf("timeout waiting for %s response id=%d", reqType, id)
	}
}

// sendFrame 串行写入一帧（用于构造畸形/越权/原始场景）。
func (c *rawClient) sendFrame(f protocol.Frame) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.fw.WriteFrame(f)
}

// writeBytes 直接向控制流写入原始字节（伪造帧头、垃圾数据）。
func (c *rawClient) writeBytes(b []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.ctrl.Write(b)
	return err
}

// expectClosed 等待连接被服务端关闭并断言应用层关闭码。
func (c *rawClient) expectClosed(want protocol.ConnErrorCode, timeout time.Duration) {
	c.t.Helper()
	expectQuicConnClosed(c.t, c.conn, want, timeout)
}

// expectQuicConnClosed 等待任意 QUIC 连接被服务端以指定应用错误码关闭。
func expectQuicConnClosed(t *testing.T, conn *quic.Conn, want protocol.ConnErrorCode, timeout time.Duration) {
	t.Helper()
	select {
	case <-conn.Context().Done():
	case <-time.After(timeout):
		t.Fatalf("timeout waiting for connection close (want 0x%X %s)", uint64(want), protocol.ConnErrorText(want))
	}
	cause := context.Cause(conn.Context())
	var ae *quic.ApplicationError
	if !errors.As(cause, &ae) {
		t.Fatalf("connection closed without application error (want 0x%X %s): %v", uint64(want), protocol.ConnErrorText(want), cause)
	}
	if quic.ApplicationErrorCode(want) != ae.ErrorCode {
		t.Fatalf("connection close code = 0x%X (%s: %s), want 0x%X (%s)", uint64(ae.ErrorCode), protocol.ConnErrorText(protocol.ConnErrorCode(ae.ErrorCode)), ae.ErrorMessage, uint64(want), protocol.ConnErrorText(want))
	}
}

// dialRawConn 只完成 QUIC/TLS 握手并返回连接（不打开控制流）。用于连接准入/限流拒绝场景
// （服务端可能在控制流建立前就以应用错误码关闭连接）。
func (e *relayEnv) dialRawConn(t *testing.T) *quic.Conn {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(e.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, e.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		t.Fatalf("dial relay %s: %v", e.addr, err)
	}
	t.Cleanup(func() { _ = conn.CloseWithError(0, "qa test finished") })
	return conn
}

// waitEvent 等待指定类型的事件（其它事件暂存 backlog）。
func (c *rawClient) waitEvent(want protocol.MessageType, timeout time.Duration) protocol.Frame {
	c.t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case f := <-c.events:
			if f.Type == want {
				return f
			}
		case <-c.done:
			// 排空缓冲后再判定缺失
			for {
				select {
				case f := <-c.events:
					if f.Type == want {
						return f
					}
				default:
					c.t.Fatalf("connection closed while waiting for event %s", want)
				}
			}
		case <-timer.C:
			c.t.Fatalf("timeout waiting for event %s", want)
		}
	}
}

// expectNoEvent 断言在给定时间内没有指定类型的事件到达。
func (c *rawClient) expectNoEvent(want protocol.MessageType, wait time.Duration) {
	c.t.Helper()
	deadline := time.After(wait)
	for {
		select {
		case f := <-c.events:
			if f.Type == want {
				c.t.Fatalf("unexpected event %s", want)
			}
		case <-deadline:
			return
		case <-c.done:
			select {
			case f := <-c.events:
				if f.Type == want {
					c.t.Fatalf("unexpected event %s", want)
				}
				continue
			default:
				return
			}
		}
	}
}

// ---- 类型化调用辅助 ----

func callOK[T any](t *testing.T, c *rawClient, typ protocol.MessageType, req any) T {
	t.Helper()
	resp, err := c.call(typ, req)
	if err != nil {
		t.Fatalf("%s call failed: %v", typ, err)
	}
	if !resp.OK {
		t.Fatalf("%s returned error: %+v", typ, resp.Error)
	}
	var out T
	if len(resp.Data) > 0 && string(resp.Data) != "null" {
		if err := resp.DecodeData(&out); err != nil {
			t.Fatalf("%s decode data: %v", typ, err)
		}
	}
	return out
}

func callErrAPI(t *testing.T, c *rawClient, typ protocol.MessageType, req any, wantCode string) *protocol.APIError {
	t.Helper()
	resp, err := c.call(typ, req)
	if err != nil {
		t.Fatalf("%s call failed (want error %s): %v", typ, wantCode, err)
	}
	if resp.OK {
		t.Fatalf("%s unexpectedly succeeded (want error %s)", typ, wantCode)
	}
	if resp.Error == nil || resp.Error.Code != wantCode {
		t.Fatalf("%s error = %+v, want code %s", typ, resp.Error, wantCode)
	}
	return resp.Error
}

// ---- 流程辅助 ----

func (c *rawClient) hello() protocol.ServerHelloData {
	c.t.Helper()
	sh := callOK[protocol.ServerHelloData](c.t, c, protocol.TypeHello, &protocol.HelloRequest{ClientName: "qa-raw", ClientVersion: "0.0.1", Platform: "test"})
	c.lastNonce = sh.Nonce
	return sh
}

func (c *rawClient) hostLogin(env *relayEnv) protocol.HostAuthData {
	c.t.Helper()
	sh := c.hello()
	return callOK[protocol.HostAuthData](c.t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, sh.Nonce)})
}

func (c *rawClient) join(networkID protocol.NetworkID, key protocol.InviteKey, seed protocol.DeviceSeed, name string) protocol.MemberAuthData {
	c.t.Helper()
	c.hello()
	return callOK[protocol.MemberAuthData](c.t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: networkID, InviteKey: key, DevicePublicKey: seed.PublicKey(), DeviceName: name,
	})
}

func (c *rawClient) resume(networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed) (*protocol.Response, error) {
	c.t.Helper()
	sh := c.hello()
	sig := protocol.SignMemberResume(seed.PrivateKey(), sh.Nonce, networkID, memberID)
	return c.call(protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: networkID, MemberID: memberID, Signature: sig})
}

func newNetworkID(t *testing.T) protocol.NetworkID {
	t.Helper()
	id, err := protocol.NewNetworkID()
	if err != nil {
		t.Fatalf("NewNetworkID: %v", err)
	}
	return id
}

func newInviteKey(t *testing.T) protocol.InviteKey {
	t.Helper()
	key, err := protocol.NewInviteKey()
	if err != nil {
		t.Fatalf("NewInviteKey: %v", err)
	}
	return key
}

func newDeviceSeed(t *testing.T) protocol.DeviceSeed {
	t.Helper()
	seed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatalf("GenerateDeviceSeed: %v", err)
	}
	return seed
}

func newService(t *testing.T, name, proto string, localPort, externalPort int) protocol.Service {
	t.Helper()
	sid, err := protocol.NewServiceID()
	if err != nil {
		t.Fatalf("NewServiceID: %v", err)
	}
	return protocol.Service{ServiceID: sid, Name: name, Protocol: proto, LocalPort: localPort, ExternalPort: externalPort}
}

// rawRoom 是“原始协议房主 + 已登记邀请码”的标准场景。
type rawRoom struct {
	env       *relayEnv
	host      *rawClient
	networkID protocol.NetworkID
	inviteKey protocol.InviteKey
	expiresAt int64
	now       int64
}

func setupRawRoom(t *testing.T, env *relayEnv, name string) *rawRoom {
	t.Helper()
	host := env.dialRaw(t)
	host.hostLogin(env)
	nid := newNetworkID(t)
	callOK[protocol.RoomData](t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: name})
	now := time.Now().Unix()
	if env.clock != nil {
		now = env.clock.Now().Unix()
	}
	exp := now + 3600
	key := newInviteKey(t)
	callOK[protocol.RoomData](t, host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nid, KeyHash: key.Hash(), ExpiresAt: exp})
	return &rawRoom{env: env, host: host, networkID: nid, inviteKey: key, expiresAt: exp, now: now}
}

func (fx *rawRoom) setInvite(t *testing.T, key protocol.InviteKey, expiresAt int64) protocol.RoomState {
	t.Helper()
	rd := callOK[protocol.RoomData](t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: key.Hash(), ExpiresAt: expiresAt})
	fx.inviteKey = key
	fx.expiresAt = expiresAt
	return rd.Room
}

func (fx *rawRoom) setService(t *testing.T, svc protocol.Service) protocol.RoomState {
	t.Helper()
	rd := callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: svc})
	return rd.Room
}

// streamHello 打开一条中继流并写入 STREAM_HELLO 前导帧。
func (c *rawClient) openRelayStream(t *testing.T, nid protocol.NetworkID, sid protocol.ServiceID, protoName string) *quic.Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("OpenStreamSync: %v", err)
	}
	payload, err := json.Marshal(protocol.StreamHello{NetworkID: nid, ServiceID: sid, Protocol: protoName})
	if err != nil {
		t.Fatalf("marshal StreamHello: %v", err)
	}
	if err := protocol.WriteFrame(st, protocol.Frame{Type: protocol.TypeStreamHello, Payload: payload}); err != nil {
		t.Fatalf("write STREAM_HELLO: %v", err)
	}
	return st
}

// readExpectStreamReset 持续读取流直到收到指定中继错误码的 RESET_STREAM/STOP_SENDING。
func readExpectStreamReset(t *testing.T, st *quic.Stream, want protocol.RelayErrorCode) {
	t.Helper()
	_ = st.SetReadDeadline(time.Now().Add(4 * time.Second))
	buf := make([]byte, 256)
	for {
		_, err := st.Read(buf)
		if err == nil {
			continue
		}
		var se *quic.StreamError
		if !errors.As(err, &se) {
			t.Fatalf("want stream reset 0x%X (%s), got %v", uint64(want), protocol.RelayErrorText(want), err)
		}
		if se.ErrorCode != quic.StreamErrorCode(want) {
			t.Fatalf("stream reset code = 0x%X (%s), want 0x%X (%s)", uint64(se.ErrorCode), protocol.RelayErrorText(protocol.RelayErrorCode(se.ErrorCode)), uint64(want), protocol.RelayErrorText(want))
		}
		return
	}
}

// acceptHostStream 在原始房主连接上接受服务端发起的中继流并校验 STREAM_HELLO 前导。
func (c *rawClient) acceptHostStream(timeout time.Duration) (*quic.Stream, protocol.StreamHello) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err != nil {
		c.t.Fatalf("host AcceptStream: %v", err)
	}
	_ = st.SetReadDeadline(time.Now().Add(timeout))
	f, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if err != nil {
		c.t.Fatalf("host read STREAM_HELLO: %v", err)
	}
	_ = st.SetReadDeadline(time.Time{})
	if f.Type != protocol.TypeStreamHello {
		c.t.Fatalf("host stream preamble type = %s, want STREAM_HELLO", f.Type)
	}
	var h protocol.StreamHello
	if err := json.Unmarshal(f.Payload, &h); err != nil {
		c.t.Fatalf("host decode STREAM_HELLO: %v", err)
	}
	return st, h
}

// expectNoHostStream 断言在给定时间内房主连接没有收到新的服务端发起流。
func (c *rawClient) expectNoHostStream(wait time.Duration) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err == nil {
		_ = st.Close()
		c.t.Fatalf("host unexpectedly received a relay stream")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		c.t.Fatalf("host AcceptStream unexpected error: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 回显/标签模拟游戏服务（房主本机 127.0.0.1 上的真实 TCP/UDP 目标）
// ---------------------------------------------------------------------------

type tcpEcho struct {
	port  int
	hits  atomic.Int64
	bytes atomic.Int64
}

// startTCPTaggedEcho 在 127.0.0.1 启动回显服务：连接建立后先发送 banner+"\n"，随后回显全部字节。
func startTCPTaggedEcho(t *testing.T, banner string) *tcpEcho {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp echo: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	e := &tcpEcho{port: ln.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				e.hits.Add(1)
				if banner != "" {
					if _, err := conn.Write([]byte(banner + "\n")); err != nil {
						return
					}
				}
				buf := make([]byte, 32*1024)
				for {
					n, rerr := conn.Read(buf)
					if n > 0 {
						e.bytes.Add(int64(n))
						if _, werr := conn.Write(buf[:n]); werr != nil {
							return
						}
					}
					if rerr != nil {
						return
					}
				}
			}(c)
		}
	}()
	return e
}

type udpEcho struct {
	port  int
	hits  atomic.Int64
	bytes atomic.Int64
}

// startUDPTaggedEcho 在 127.0.0.1 启动 UDP 回显服务：回复 prefix+原始载荷。
func startUDPTaggedEcho(t *testing.T, prefix string) *udpEcho {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp echo: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	e := &udpEcho{port: pc.LocalAddr().(*net.UDPAddr).Port}
	go func() {
		buf := make([]byte, 65536)
		for {
			n, addr, rerr := pc.ReadFromUDPAddrPort(buf)
			if rerr != nil {
				return
			}
			e.hits.Add(1)
			reply := make([]byte, 0, len(prefix)+n)
			reply = append(reply, prefix...)
			reply = append(reply, buf[:n]...)
			e.bytes.Add(int64(n))
			_, _ = pc.WriteToUDPAddrPort(reply, addr)
		}
	}()
	return e
}

// startCanaryTCP 启动一个“金丝雀”TCP 监听：任何连接都会被计数。用于证明不存在任意目标转发。
func startCanaryTCP(t *testing.T) (port int, hits *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen canary: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var n atomic.Int64
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			n.Add(1)
			_, _ = c.Write([]byte("CANARY\n"))
			_ = c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &n
}

// startCanaryUDP 启动一个“金丝雀”UDP 监听：任何数据报都会被计数。
func startCanaryUDP(t *testing.T) (port int, hits *atomic.Int64) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp canary: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	var n atomic.Int64
	go func() {
		buf := make([]byte, 2048)
		for {
			if _, _, rerr := pc.ReadFromUDPAddrPort(buf); rerr != nil {
				return
			}
			n.Add(1)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port, &n
}

// freeTCPPortOn 在指定地址上找一个当前可绑定的 TCP 端口（绑定后立即释放）。
func freeTCPPortOn(t *testing.T, host string) int {
	t.Helper()
	ln, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatalf("reserve tcp port on %s: %v", host, err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// freeUDPPortOn 在指定地址上找一个当前可绑定的 UDP 端口（绑定后立即释放）。
func freeUDPPortOn(t *testing.T, host string) int {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(host), Port: 0})
	if err != nil {
		t.Fatalf("reserve udp port on %s: %v", host, err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	_ = pc.Close()
	return port
}

// waitFor 轮询直到条件为真或超时。
func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out after %v waiting for %s", d, what)
}

// eventually 与 waitFor 相同但返回 bool（不立即 Fatal），便于组合断言。
func eventually(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
