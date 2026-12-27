package server

import (
	"context"
	"crypto/ed25519"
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

// mustMode 断言文件权限位（Windows 上权限位语义有限，跳过）。
func mustMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if isWindows() {
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if st.Mode().Perm() != want {
		t.Fatalf("mode of %s = %o, want %o", path, st.Mode().Perm(), want)
	}
}

// newTestEnv 创建并启动一个真实的进程内服务端（QUIC 监听 127.0.0.1:0）。
func newTestEnv(t *testing.T, mutate func(cfg *config.ServerConfig)) *testEnv {
	return newTestEnvOpts(t, mutate, nil)
}

// newTestEnvOpts 与 newTestEnv 相同，但允许调整 Server Options（如 AuthTimeout）。
func newTestEnvOpts(t *testing.T, mutate func(cfg *config.ServerConfig), optMutate func(*Options)) *testEnv {
	t.Helper()
	return newTestEnvWrapped(t, mutate, optMutate, nil)
}

// newTestEnvWrapped 与 newTestEnvOpts 相同，但允许包装服务端绑定的 UDP PacketConn
// （例如在测试中模拟失败响应首包丢失/高延迟；wrap 为 nil 时等价于 srv.Start()）。
func newTestEnvWrapped(t *testing.T, mutate func(cfg *config.ServerConfig), optMutate func(*Options), wrap func(net.PacketConn) net.PacketConn) *testEnv {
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
	// 既有回归用例的测试客户端读取失败响应后不会主动关闭连接；为保持既有套件速度，
	// 夹具把失败帧确认宽限设为 10ms（仍走“写出→等待确认→带 ; code= 兜底关闭”路径）。
	// 专门的失败帧回归测试通过 optMutate 覆盖为生产默认 1s 或指定值。
	opts := Options{Logger: testLogger(), Now: clock.Now, FlushDelay: 5 * time.Millisecond, FailCloseGrace: 10 * time.Millisecond}
	if optMutate != nil {
		optMutate(&opts)
	}
	srv, err := New(&cfg, opts)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	var addr net.Addr
	if wrap == nil {
		addr, err = srv.Start()
		if err != nil {
			t.Fatalf("server.Start: %v", err)
		}
	} else {
		udpAddr, rerr := net.ResolveUDPAddr("udp", cfg.Listen)
		if rerr != nil {
			t.Fatalf("server resolve listen address: %v", rerr)
		}
		pc, lerr := net.ListenUDP("udp", udpAddr)
		if lerr != nil {
			t.Fatalf("server listen udp %s: %v", cfg.Listen, lerr)
		}
		srv.startMu.Lock()
		err = srv.serve(wrap(pc))
		if err == nil {
			srv.started = true
		}
		srv.startMu.Unlock()
		if err != nil {
			_ = pc.Close()
			t.Fatalf("server serve: %v", err)
		}
		addr = srv.Addr()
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

// restart 关闭当前服务端并用同一配置（同一 state_file、同一证书与房主密钥）启动新实例。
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
		events:  make(chan protocol.Frame, 1024),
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
	if len(c.backlog) > 0 {
		f := c.backlog[0]
		c.backlog = c.backlog[1:]
		return f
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

// waitNetworkEvent 等待 EVENT_NETWORK_STATE 并解析网络快照。
func (c *testClient) waitNetworkEvent(timeout time.Duration) protocol.NetworkState {
	c.t.Helper()
	f := c.waitEvent(protocol.TypeEventNetworkState, timeout)
	var ev protocol.NetworkStateEvent
	if err := protocol.DecodePayload(f, &ev); err != nil {
		c.t.Fatalf("decode network state event: %v", err)
	}
	return ev.Network
}

// waitNetworkEventAtLeast 等待 revision >= min 的 EVENT_NETWORK_STATE；更低 revision 的事件被丢弃。
func (c *testClient) waitNetworkEventAtLeast(min uint64, timeout time.Duration) protocol.NetworkState {
	c.t.Helper()
	for {
		st := c.waitNetworkEvent(timeout)
		if st.Revision >= min {
			return st
		}
	}
}

// waitInviteEvent 等待 EVENT_INVITE_STATE 并解析（按接收者过滤后的全量邀请元数据）。
func (c *testClient) waitInviteEvent(timeout time.Duration) protocol.InviteStateEvent {
	c.t.Helper()
	f := c.waitEvent(protocol.TypeEventInviteState, timeout)
	var ev protocol.InviteStateEvent
	if err := protocol.DecodePayload(f, &ev); err != nil {
		c.t.Fatalf("decode invite state event: %v", err)
	}
	return ev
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

// expectNoEvent 断言在给定时间内没有指定类型的事件到达。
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

// callErrAfterHello 先发送 HELLO，再断言请求返回指定错误码。
func callErrAfterHello(t *testing.T, c *testClient, typ protocol.MessageType, req any, wantCode string) *protocol.APIError {
	t.Helper()
	c.hello()
	return callErr(t, c, typ, req, wantCode)
}

// mustRespError 断言已取得的响应为指定错误码。
func mustRespError(t *testing.T, resp *protocol.Response, wantCode string) *protocol.APIError {
	t.Helper()
	if resp == nil {
		t.Fatalf("nil response, want error %s", wantCode)
	}
	if resp.OK {
		t.Fatalf("request unexpectedly succeeded (want error %s)", wantCode)
	}
	if resp.Error == nil || resp.Error.Code != wantCode {
		t.Fatalf("error = %+v, want code %s", resp.Error, wantCode)
	}
	return resp.Error
}

// ---- 流程辅助 ----

// hello 完成 HELLO 并返回 SERVER_HELLO 数据。
func (c *testClient) hello() protocol.ServerHelloData {
	c.t.Helper()
	return callOK[protocol.ServerHelloData](c.t, c, protocol.TypeHello, &protocol.HelloRequest{
		ClientName: "test-client", ClientVersion: "0.2.0", Platform: "test",
	})
}

// hostLogin 完成 HELLO + HOST_AUTH，返回为已认证房主会话。
func (c *testClient) hostLogin(env *testEnv) protocol.HostAuthData {
	c.t.Helper()
	sh := c.hello()
	return loginAfterHello(c.t, c, env, sh.Nonce)
}

// loginAfterHello 在已发送 HELLO 的连接上用给定 nonce 完成 HOST_AUTH。
func loginAfterHello(t *testing.T, c *testClient, env *testEnv, nonce protocol.Nonce) protocol.HostAuthData {
	t.Helper()
	return callOK[protocol.HostAuthData](t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{
		Signature: protocol.SignHostAuth(env.hostPriv, nonce),
	})
}

// newHostClient 返回一条已完成 HELLO + HOST_AUTH 的房主连接。
func newHostClient(t *testing.T, env *testEnv) *testClient {
	t.Helper()
	c := env.dial(t)
	c.hostLogin(env)
	return c
}

// newFingerprint 生成测试用设备指纹哈希（合成稳定分量，仅测试）。
func newFingerprint(t *testing.T, seed string) protocol.DeviceFingerprintHash {
	t.Helper()
	return protocol.HashDeviceFingerprint("gamelink-test/machine-guid", seed)
}

type memberIdentity struct {
	seed        protocol.DeviceSeed
	pub         protocol.PublicKey
	fingerprint protocol.DeviceFingerprintHash
	name        string
	nickname    string
}

// newMemberIdentity 生成测试用设备身份：设备种子、公钥与（合成）指纹哈希。
func newMemberIdentity(t *testing.T, name, fpSeed string) *memberIdentity {
	t.Helper()
	seed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatalf("GenerateDeviceSeed: %v", err)
	}
	return &memberIdentity{seed: seed, pub: seed.PublicKey(), fingerprint: newFingerprint(t, fpSeed), name: name}
}

// joinResp 以给定设备身份与邀请密钥发送 HELLO + MEMBER_JOIN，返回原始响应。
func (c *testClient) joinResp(networkID protocol.NetworkID, id *memberIdentity, inviteKey protocol.InviteKey) (*protocol.Response, error) {
	c.t.Helper()
	c.hello()
	return c.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID:       networkID,
		InviteKey:       inviteKey,
		DevicePublicKey: id.pub,
		FingerprintHash: id.fingerprint,
		DeviceName:      id.name,
		Nickname:        id.nickname,
	})
}

// join 以给定设备身份与邀请密钥发送 HELLO + MEMBER_JOIN 并断言成功。
func (c *testClient) join(networkID protocol.NetworkID, id *memberIdentity, inviteKey protocol.InviteKey) protocol.MemberAuthData {
	c.t.Helper()
	resp, err := c.joinResp(networkID, id, inviteKey)
	if err != nil {
		c.t.Fatalf("MEMBER_JOIN call failed: %v", err)
	}
	if !resp.OK {
		c.t.Fatalf("MEMBER_JOIN returned error: %+v", resp.Error)
	}
	var out protocol.MemberAuthData
	if err := resp.DecodeData(&out); err != nil {
		c.t.Fatalf("decode MemberAuthData: %v", err)
	}
	return out
}

// resumeReq 构造 MEMBER_RESUME 请求（签名基于给定 nonce）。
func resumeReq(networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed, fp protocol.DeviceFingerprintHash, nonce protocol.Nonce) *protocol.MemberResumeRequest {
	return &protocol.MemberResumeRequest{
		NetworkID:       networkID,
		MemberID:        memberID,
		FingerprintHash: fp,
		Signature:       protocol.SignMemberResume(seed.PrivateKey(), nonce, networkID, memberID),
	}
}

// resumeResp 发送 HELLO + MEMBER_RESUME，返回原始响应。
func (c *testClient) resumeResp(networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed, fp protocol.DeviceFingerprintHash) (*protocol.Response, error) {
	c.t.Helper()
	sh := c.hello()
	return c.call(protocol.TypeMemberResume, resumeReq(networkID, memberID, seed, fp, sh.Nonce))
}

// resume 使用设备私钥签名 + 绑定指纹发送 MEMBER_RESUME 并断言成功。
func (c *testClient) resume(networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed, fp protocol.DeviceFingerprintHash) protocol.MemberAuthData {
	c.t.Helper()
	resp, err := c.resumeResp(networkID, memberID, seed, fp)
	if err != nil {
		c.t.Fatalf("MEMBER_RESUME call failed: %v", err)
	}
	if !resp.OK {
		c.t.Fatalf("MEMBER_RESUME returned error: %+v", resp.Error)
	}
	var out protocol.MemberAuthData
	if err := resp.DecodeData(&out); err != nil {
		c.t.Fatalf("decode MemberAuthData: %v", err)
	}
	return out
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

// newInviteKey 生成测试用邀请密钥。
func newInviteKey(t *testing.T) protocol.InviteKey {
	t.Helper()
	k, err := protocol.NewInviteKey()
	if err != nil {
		t.Fatalf("NewInviteKey: %v", err)
	}
	return k
}

// newServiceID 生成测试用隧道服务标识。
func newServiceID(t *testing.T) protocol.ServiceID {
	t.Helper()
	id, err := protocol.NewServiceID()
	if err != nil {
		t.Fatalf("NewServiceID: %v", err)
	}
	return id
}

// createNetwork 在已认证房主连接上创建网络。
func createNetwork(t *testing.T, c *testClient, networkID protocol.NetworkID, name, deviceName, nickname string) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{
		NetworkID: networkID, Name: name, DeviceName: deviceName, Nickname: nickname,
	})
	return data.Network
}

// openNetwork 在已认证房主连接上打开/恢复网络。
func openNetwork(t *testing.T, c *testClient, networkID protocol.NetworkID, deviceName, nickname, name string) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{
		NetworkID: networkID, DeviceName: deviceName, Nickname: nickname, Name: name,
	})
	return data.Network
}

// inviteCreate 以当前会话身份创建/替换自己的邀请码。
func inviteCreate(t *testing.T, c *testClient, networkID protocol.NetworkID, key protocol.InviteKey, ttl int64) protocol.InviteRecord {
	t.Helper()
	data := callOK[protocol.InviteData](t, c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{
		NetworkID: networkID, KeyHash: key.Hash(), TTLSeconds: ttl,
	})
	return data.Invite
}

// setRole 修改成员角色并返回最新快照。
func setRole(t *testing.T, actor *testClient, networkID protocol.NetworkID, memberID protocol.MemberID, role protocol.Role) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, actor, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{
		NetworkID: networkID, MemberID: memberID, Role: role,
	})
	return data.Network
}

// inviteList 返回当前会话可见的邀请记录。
func inviteList(t *testing.T, c *testClient, networkID protocol.NetworkID) []protocol.InviteRecord {
	t.Helper()
	data := callOK[protocol.InviteListData](t, c, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: networkID})
	return data.Invites
}

// tunnelCreate 以当前会话身份创建自有隧道并返回最新快照。
func tunnelCreate(t *testing.T, c *testClient, networkID protocol.NetworkID, serviceID protocol.ServiceID, name, protocolName string, localPort, externalPort int) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{
		NetworkID: networkID, ServiceID: serviceID, Name: name, Protocol: protocolName,
		LocalPort: localPort, ExternalPort: externalPort,
	})
	return data.Network
}

// tunnelSetEnabled 启停自有隧道并返回最新快照。
func tunnelSetEnabled(t *testing.T, c *testClient, networkID protocol.NetworkID, serviceID protocol.ServiceID, enabled bool) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{
		NetworkID: networkID, ServiceID: serviceID, Enabled: enabled,
	})
	return data.Network
}

// tunnelLock 锁定隧道并返回最新快照。
func tunnelLock(t *testing.T, c *testClient, networkID protocol.NetworkID, serviceID protocol.ServiceID) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: networkID, ServiceID: serviceID})
	return data.Network
}

// tunnelUnlock 解锁隧道并返回最新快照。
func tunnelUnlock(t *testing.T, c *testClient, networkID protocol.NetworkID, serviceID protocol.ServiceID) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: networkID, ServiceID: serviceID})
	return data.Network
}

// tunnelDelete 删除隧道并返回最新快照。
func tunnelDelete(t *testing.T, c *testClient, networkID protocol.NetworkID, serviceID protocol.ServiceID) protocol.NetworkState {
	t.Helper()
	data := callOK[protocol.NetworkData](t, c, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: networkID, ServiceID: serviceID})
	return data.Network
}

// findMember 在快照中按 ID 查成员。
func findMember(st protocol.NetworkState, id protocol.MemberID) *protocol.Member {
	for i := range st.Members {
		if st.Members[i].MemberID == id {
			return &st.Members[i]
		}
	}
	return nil
}

// findTunnel 在快照中按 service_id 查隧道。
func findTunnel(st protocol.NetworkState, id protocol.ServiceID) *protocol.Tunnel {
	for i := range st.Tunnels {
		if st.Tunnels[i].ServiceID == id {
			return &st.Tunnels[i]
		}
	}
	return nil
}

// networkFixture 是“房主已建网并创建自己的邀请码”的标准测试场景。
type networkFixture struct {
	env       *testEnv
	host      *testClient
	networkID protocol.NetworkID
	hostKey   protocol.InviteKey
	hostInv   protocol.InviteRecord
}

// setupNetwork 创建并启动房主连接、创建网络、创建房主邀请码（TTL 1 天）。
func setupNetwork(t *testing.T, env *testEnv, name string) *networkFixture {
	t.Helper()
	host := newHostClient(t, env)
	fx := &networkFixture{env: env, host: host, networkID: newNetworkID(t)}
	createNetwork(t, host, fx.networkID, name, "HostPC", "房主")
	fx.hostKey = newInviteKey(t)
	fx.hostInv = inviteCreate(t, host, fx.networkID, fx.hostKey, 86400)
	return fx
}

// joinMember 以给定指纹种子加入网络（成为访客），返回新连接、设备身份与加入响应。
func (fx *networkFixture) joinMember(t *testing.T, fpSeed, deviceName, nickname string) (*testClient, *memberIdentity, protocol.MemberAuthData) {
	t.Helper()
	id := newMemberIdentity(t, deviceName, fpSeed)
	id.nickname = nickname
	c := fx.env.dial(t)
	data := c.join(fx.networkID, id, fx.hostKey)
	return c, id, data
}

// addMember 加入成员并由房主设置指定角色，返回其连接、设备身份与成员 ID。
func (fx *networkFixture) addMember(t *testing.T, fpSeed, deviceName, nickname string, role protocol.Role) (*testClient, *memberIdentity, protocol.MemberID) {
	t.Helper()
	c, id, data := fx.joinMember(t, fpSeed, deviceName, nickname)
	if data.Role != protocol.RoleGuest {
		t.Fatalf("new member role = %d, want guest(4)", data.Role)
	}
	if role != protocol.RoleGuest {
		setRole(t, fx.host, fx.networkID, data.MemberID, role)
	}
	return c, id, data.MemberID
}

// expectClosedWithin 等待直到 fn 为真或超时（用于断言异步清理/持久化完成）。
func eventually(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}
