package server

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
)

// fakeClock 是可手动推进的测试时钟（用于协议时间戳、过期与 UDP 空闲回收）。
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1800000000, 0)}
}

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

// testEnv 是进程内真实服务端的测试环境。
type testEnv struct {
	t        *testing.T
	srv      *Server
	cfg      *config.ServerConfig
	dir      string
	clock    *fakeClock
	hostKey  string
	hostPriv ed25519.PrivateKey
	hostPub  ed25519.PublicKey
	fp       protocol.Fingerprint
	addr     string
	opts     Options
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError + 100}))
}

// newTestEnv 创建并启动一个真实的进程内服务端（QUIC 监听 127.0.0.1:0）。
func newTestEnv(t *testing.T, mutate func(cfg *config.ServerConfig)) *testEnv {
	return newTestEnvOpts(t, mutate, nil)
}

// newTestEnvOpts 与 newTestEnv 相同，但允许调整 Server Options（如 AuthTimeout）。
func newTestEnvOpts(t *testing.T, mutate func(cfg *config.ServerConfig), optMutate func(*Options)) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-test", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("generate cert: %v", err)
	}
	certPath := filepath.Join(dir, "certs", "server.crt.pem")
	keyPath := filepath.Join(dir, "certs", "server.key.pem")
	if err := writeFileAtomic(certPath, cert.CertPEM, 0o644); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := writeFileAtomic(keyPath, cert.KeyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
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
	cfg.ServerName = "game-link-test"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.StateFile = filepath.Join(dir, "data", "state.json")
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if mutate != nil {
		mutate(&cfg)
	}
	clock := newFakeClock()
	opts := Options{Logger: testLogger(), Now: clock.Now, FlushDelay: 5 * time.Millisecond}
	if optMutate != nil {
		optMutate(&opts)
	}
	srv, err := New(&cfg, opts)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("server.Start: %v", err)
	}
	env := &testEnv{
		t: t, srv: srv, cfg: &cfg, dir: dir, clock: clock,
		hostKey: hostKey, hostPriv: priv, hostPub: pub, fp: cert.Fingerprint, addr: addr.String(),
		opts: opts,
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			t.Errorf("server.Shutdown: %v", err)
		}
	})
	return env
}

// restart 关闭当前服务端并用同一配置（同一 state_file）启动新实例。
func (e *testEnv) restart(t *testing.T) *testEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown before restart: %v", err)
	}
	cfg := *e.cfg
	opts := e.opts
	opts.Now = e.clock.Now
	srv, err := New(&cfg, opts)
	if err != nil {
		t.Fatalf("server.New after restart: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("server.Start after restart: %v", err)
	}
	ne := &testEnv{
		t: t, srv: srv, cfg: &cfg, dir: e.dir, clock: e.clock,
		hostKey: e.hostKey, hostPriv: e.hostPriv, hostPub: e.hostPub, fp: e.fp, addr: addr.String(),
		opts: opts,
	}
	t.Cleanup(func() {
		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel2()
		_ = srv.Shutdown(ctx2)
	})
	return ne
}

// testClient 是测试用 QUIC 控制流客户端：后台读循环分发响应（按 id）与事件。
type testClient struct {
	t       *testing.T
	env     *testEnv
	conn    *quic.Conn
	ctrl    *quic.Stream
	fw      *protocol.FrameWriter
	writeMu sync.Mutex
	nextID  atomic.Uint64

	mu      sync.Mutex
	pending map[uint64]chan *protocol.Response

	events  chan protocol.Frame
	backlog []protocol.Frame
	done    chan struct{}
	readErr error
}

func (e *testEnv) dial(t *testing.T) *testClient {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(e.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, e.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	ctrl, err := conn.OpenStreamSync(ctx)
	if err != nil {
		_ = conn.CloseWithError(0, "test")
		t.Fatalf("open control stream: %v", err)
	}
	c := &testClient{
		t: t, env: e, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl),
		pending: make(map[uint64]chan *protocol.Response),
		events:  make(chan protocol.Frame, 512),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	t.Cleanup(func() { _ = conn.CloseWithError(0, "test finished") })
	return c
}

func (c *testClient) readLoop() {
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
			}
		case f.Type.IsEvent():
			select {
			case c.events <- f:
			default:
			}
		}
	}
}

// nextReqID 分配下一个非零请求 id。
func (c *testClient) nextReqID() uint64 {
	for {
		id := c.nextID.Add(1)
		if id != 0 {
			return id
		}
	}
}

// call 发送请求（自动设置结构体的 ID 字段）并等待同 id 的响应。
func (c *testClient) call(reqType protocol.MessageType, req any) (*protocol.Response, error) {
	c.t.Helper()
	id := c.nextReqID()
	if req != nil {
		v := reflect.ValueOf(req)
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return nil, errors.New("testClient.call: req must be a non-nil pointer")
		}
		f := v.Elem().FieldByName("ID")
		if !f.IsValid() || !f.CanSet() {
			return nil, errors.New("testClient.call: req has no settable ID field")
		}
		f.SetUint(id)
	}
	frame, err := protocol.RequestFrame(reqType, req)
	if err != nil {
		return nil, err
	}
	return c.callFrameWithID(reqType, id, frame)
}

func (c *testClient) callFrameWithID(reqType protocol.MessageType, id uint64, frame protocol.Frame) (*protocol.Response, error) {
	ch := make(chan *protocol.Response, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()
	c.writeMu.Lock()
	err := c.fw.WriteFrame(frame)
	c.writeMu.Unlock()
	if err != nil {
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
		return nil, fmt.Errorf("connection closed while waiting for response: %w", rerr)
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("timeout waiting for %s response id=%d", reqType, id)
	}
}

// sendFrame 直接写入一帧（用于构造畸形/越权/原始场景）。
func (c *testClient) sendFrame(f protocol.Frame) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.fw.WriteFrame(f)
}

// writeBytes 直接向控制流写入原始字节（用于伪造帧头）。
func (c *testClient) writeBytes(b []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.ctrl.Write(b)
	return err
}

// nextEvent 返回下一个事件帧（先查积压），超时则 Fatal。
func (c *testClient) nextEvent(timeout time.Duration) protocol.Frame {
	c.t.Helper()
	for i, f := range c.backlog {
		if f.Type.IsEvent() {
			c.backlog = append(c.backlog[:i], c.backlog[i+1:]...)
			return f
		}
	}
	select {
	case f := <-c.events:
		return f
	case <-c.done:
		c.t.Fatalf("connection closed while waiting for event")
	case <-time.After(timeout):
		c.t.Fatalf("timeout waiting for event")
	}
	return protocol.Frame{}
}

// waitEvent 等待指定类型的事件；其它类型事件暂存到 backlog 供后续读取。
func (c *testClient) waitEvent(want protocol.MessageType, timeout time.Duration) protocol.Frame {
	c.t.Helper()
	for i, f := range c.backlog {
		if f.Type == want {
			c.backlog = append(c.backlog[:i], c.backlog[i+1:]...)
			return f
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case f := <-c.events:
			if f.Type == want {
				return f
			}
			c.backlog = append(c.backlog, f)
		case <-c.done:
			// 连接可能先于测试读取而关闭：先排空已缓冲的事件，再判定缺失。
			for {
				select {
				case f := <-c.events:
					if f.Type == want {
						return f
					}
					c.backlog = append(c.backlog, f)
				default:
					c.t.Fatalf("connection closed while waiting for event %s", want)
				}
			}
		case <-timer.C:
			c.t.Fatalf("timeout waiting for event %s", want)
		}
	}
}

// waitRoomEvent 等待 EVENT_ROOM_STATE 并解析。
func (c *testClient) waitRoomEvent(timeout time.Duration) protocol.RoomState {
	c.t.Helper()
	f := c.waitEvent(protocol.TypeEventRoomState, timeout)
	var ev protocol.RoomStateEvent
	if err := protocol.DecodePayload(f, &ev); err != nil {
		c.t.Fatalf("decode room state event: %v", err)
	}
	return ev.Room
}

// waitRoomEventAtLeast 等待 revision >= min 的 EVENT_ROOM_STATE；更低 revision 的事件被丢弃。
func (c *testClient) waitRoomEventAtLeast(min uint64, timeout time.Duration) protocol.RoomState {
	c.t.Helper()
	for {
		st := c.waitRoomEvent(timeout)
		if st.Revision >= min {
			return st
		}
	}
}

// waitClosed 等待连接被关闭并返回应用层关闭码（非应用错误返回 0 与错误）。
func (c *testClient) waitClosed(want protocol.ConnErrorCode, timeout time.Duration) {
	c.t.Helper()
	select {
	case <-c.conn.Context().Done():
	case <-time.After(timeout):
		c.t.Fatalf("timeout waiting for connection close (want code 0x%X)", uint64(want))
	}
	cause := context.Cause(c.conn.Context())
	var ae *quic.ApplicationError
	if !errors.As(cause, &ae) {
		c.t.Fatalf("connection closed without application error (want 0x%X): %v", uint64(want), cause)
	}
	if quic.ApplicationErrorCode(want) != ae.ErrorCode {
		c.t.Fatalf("connection close code = 0x%X (%s), want 0x%X (%s)", uint64(ae.ErrorCode), ae.ErrorMessage, uint64(want), protocol.ConnErrorText(want))
	}
}

// waitNoEvent 断言在给定时间内没有指定类型的事件到达。
func (c *testClient) expectNoEvent(want protocol.MessageType, wait time.Duration) {
	c.t.Helper()
	for _, f := range c.backlog {
		if f.Type == want {
			c.t.Fatalf("unexpected buffered event %s", want)
		}
	}
	deadline := time.After(wait)
	for {
		select {
		case f := <-c.events:
			if f.Type == want {
				c.t.Fatalf("unexpected event %s", want)
			}
			c.backlog = append(c.backlog, f)
		case <-deadline:
			return
		}
	}
}

// ---- 类型化调用辅助 ----

func callOK[T any](t *testing.T, c *testClient, typ protocol.MessageType, req any) T {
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

// callErr 断言请求返回指定错误码并返回 APIError。
func callErr(t *testing.T, c *testClient, typ protocol.MessageType, req any, wantCode string) *protocol.APIError {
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

// hello 完成 HELLO 并返回 SERVER_HELLO 数据。
func (c *testClient) hello() protocol.ServerHelloData {
	c.t.Helper()
	return callOK[protocol.ServerHelloData](c.t, c, protocol.TypeHello, &protocol.HelloRequest{
		ClientName: "test-client", ClientVersion: "0.0.1", Platform: "test",
	})
}

// hostLogin 完成 HELLO + HOST_AUTH，返回为已认证房主会话。
func (c *testClient) hostLogin(env *testEnv) protocol.HostAuthData {
	c.t.Helper()
	sh := c.hello()
	return callOK[protocol.HostAuthData](c.t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{
		Signature: protocol.SignHostAuth(env.hostPriv, sh.Nonce),
	})
}

type memberIdentity struct {
	seed protocol.DeviceSeed
	pub  protocol.PublicKey
	name string
	key  protocol.InviteKey
}

func newMemberIdentity(t *testing.T, name string, key protocol.InviteKey) *memberIdentity {
	t.Helper()
	seed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatalf("GenerateDeviceSeed: %v", err)
	}
	return &memberIdentity{seed: seed, pub: seed.PublicKey(), name: name, key: key}
}

// join 以给定设备身份与邀请密钥发送 MEMBER_JOIN。
func (c *testClient) join(networkID protocol.NetworkID, id *memberIdentity) protocol.MemberAuthData {
	c.t.Helper()
	c.hello()
	return callOK[protocol.MemberAuthData](c.t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID:       networkID,
		InviteKey:       id.key,
		DevicePublicKey: id.pub,
		DeviceName:      id.name,
	})
}

// resume 使用设备私钥签名发送 MEMBER_RESUME。
func (c *testClient) resume(networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed) protocol.MemberAuthData {
	c.t.Helper()
	sh := c.hello()
	sig := protocol.SignMemberResume(seed.PrivateKey(), sh.Nonce, networkID, memberID)
	return callOK[protocol.MemberAuthData](c.t, c, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: networkID,
		MemberID:  memberID,
		Signature: sig,
	})
}

// newNetworkID 生成测试用非零网络标识。
func newNetworkID(t *testing.T) protocol.NetworkID {
	t.Helper()
	id, err := protocol.NewNetworkID()
	if err != nil {
		t.Fatalf("NewNetworkID: %v", err)
	}
	return id
}

// newService 构造合法的服务声明。
func newService(t *testing.T, name, proto string, localPort, externalPort int) protocol.Service {
	t.Helper()
	sid, err := protocol.NewServiceID()
	if err != nil {
		t.Fatalf("NewServiceID: %v", err)
	}
	return protocol.Service{ServiceID: sid, Name: name, Protocol: proto, LocalPort: localPort, ExternalPort: externalPort}
}

// roomFixture 是“房主已建房并登记邀请码”的标准测试场景。
type roomFixture struct {
	env       *testEnv
	host      *testClient
	networkID protocol.NetworkID
	inviteKey protocol.InviteKey
	expiresAt int64
	serverNow int64
}

func setupRoom(t *testing.T, env *testEnv, name string) *roomFixture {
	t.Helper()
	host := env.dial(t)
	sh := host.hello()
	loginAfterHello(t, host, env, sh.Nonce)
	fx := &roomFixture{env: env, host: host, networkID: newNetworkID(t)}
	openRoom(t, host, fx.networkID, name)
	now := env.clock.Now().Unix()
	fx.expiresAt = now + 3600
	key, err := protocol.NewInviteKey()
	if err != nil {
		t.Fatalf("NewInviteKey: %v", err)
	}
	fx.inviteKey = key
	rd := callOK[protocol.RoomData](t, host, protocol.TypeInviteSet, &protocol.InviteSetRequest{
		NetworkID: fx.networkID, KeyHash: key.Hash(), ExpiresAt: fx.expiresAt,
	})
	fx.serverNow = rd.Room.UpdatedAt
	return fx
}

// loginAfterHello 在已发送 HELLO 的连接上用给定 nonce 完成 HOST_AUTH。
func loginAfterHello(t *testing.T, c *testClient, env *testEnv, nonce protocol.Nonce) protocol.HostAuthData {
	t.Helper()
	return callOK[protocol.HostAuthData](t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{
		Signature: protocol.SignHostAuth(env.hostPriv, nonce),
	})
}

// openRoom 在已认证房主连接上打开/恢复房间。
func openRoom(t *testing.T, c *testClient, networkID protocol.NetworkID, name string) protocol.RoomState {
	t.Helper()
	rd := callOK[protocol.RoomData](t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: networkID, Name: name})
	return rd.Room
}
