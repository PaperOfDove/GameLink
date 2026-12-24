package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// testServer 是客户端集成测试用的真实进程内 gamelink/2 服务端（合成证书/密钥，仅 127.0.0.1）。
type testServer struct {
	t       *testing.T
	dir     string
	cfg     config.ServerConfig
	srv     *server.Server
	addr    string
	fp      protocol.Fingerprint
	hostKey string
}

func newTestServer(t *testing.T, mutate func(cfg *config.ServerConfig)) *testServer {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-client-test", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("generate cert: %v", err)
	}
	certPath := filepath.Join(dir, "certs", "server.crt.pem")
	keyPath := filepath.Join(dir, "certs", "server.key.pem")
	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil {
		t.Fatalf("mkdir certs: %v", err)
	}
	if err := os.WriteFile(certPath, cert.CertPEM, 0o644); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, cert.KeyPEM, 0o600); err != nil {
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
	_, pub := protocol.DeriveHostKeyPair(raw)
	cfg := config.DefaultServerConfig()
	// 固定一个临时 UDP 端口，使 restart 后监听地址不变（客户端自动重连到同一地址）。
	pc, perr := net.ListenPacket("udp4", "127.0.0.1:0")
	if perr != nil {
		t.Fatalf("reserve udp port: %v", perr)
	}
	udpPort := pc.LocalAddr().(*net.UDPAddr).Port
	_ = pc.Close()
	cfg.Listen = fmt.Sprintf("127.0.0.1:%d", udpPort)
	cfg.ServerName = "game-link-client-test"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.StateFile = filepath.Join(dir, "data", "state.json")
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if mutate != nil {
		mutate(&cfg)
	}
	e := &testServer{t: t, dir: dir, cfg: cfg, fp: cert.Fingerprint, hostKey: hostKey}
	e.start()
	t.Cleanup(func() {
		if e.srv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = e.srv.Shutdown(ctx)
			e.srv = nil
		}
	})
	return e
}

func (e *testServer) start() {
	e.t.Helper()
	srv, err := server.New(&e.cfg, server.Options{FlushDelay: 5 * time.Millisecond})
	if err != nil {
		e.t.Fatalf("server.New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		e.t.Fatalf("server.Start: %v", err)
	}
	e.srv = srv
	e.addr = addr.String()
}

// shutdown 停止服务端（保留 state_file/证书），之后可 restart 模拟服务端重启。
func (e *testServer) shutdown() {
	e.t.Helper()
	if e.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.srv.Shutdown(ctx); err != nil {
		e.t.Fatalf("server.Shutdown: %v", err)
	}
	e.srv = nil
}

// restart 用相同配置/state_file/证书与房主密钥重新启动服务端。
func (e *testServer) restart() {
	e.t.Helper()
	e.shutdown()
	e.start()
}

// fpBox 是可变的测试设备指纹提供器（仅合成字符串 → HashDeviceFingerprint；从不读取真实硬件标识）。
type fpBox struct {
	mu   sync.Mutex
	part []string
}

func newFP(parts ...string) *fpBox {
	return &fpBox{part: append([]string(nil), parts...)}
}

func (b *fpBox) set(parts ...string) {
	b.mu.Lock()
	b.part = append([]string(nil), parts...)
	b.mu.Unlock()
}

func (b *fpBox) hash() (protocol.DeviceFingerprintHash, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := protocol.HashDeviceFingerprint(b.part...)
	if h.IsZero() {
		return h, fmt.Errorf("zero test fingerprint")
	}
	return h, nil
}

// testClient 是一个使用独立数据目录/合成指纹的客户端核心实例。
type testClient struct {
	t            *testing.T
	env          *testServer
	dir          string
	fp           *fpBox
	name         string
	loopbackBase int
	mgr          *Manager
	// hooks 仅包内 LN-002 时序回归测试使用：在 reopen 时通过 Options.testHooks 注入新 Manager（生产为 nil）。
	hooks *testHooks
}

// testLoopbackSeq 为同一测试进程内的每个客户端分配不同的 127.77.<base>.0/24 回环段
// （模拟真实场景中每台机器一个客户端实例；避免同机多客户端共享 127.77.0.1 导致映射端口互相干扰）。
var testLoopbackSeq atomic.Int32

func newTestClient(t *testing.T, env *testServer, fp *fpBox, name string) *testClient {
	t.Helper()
	base := int(testLoopbackSeq.Add(1)-1) % 250
	c := &testClient{t: t, env: env, dir: filepath.Join(t.TempDir(), "client"), fp: fp, name: name, loopbackBase: base}
	c.mgr = c.openManager()
	return c
}

func (c *testClient) openManager() *Manager {
	c.t.Helper()
	m, err := NewManager(Options{
		DataDir:               c.dir,
		FingerprintFunc:       c.fp.hash,
		DeviceNameFunc:        func() string { return c.name },
		ConnectTimeout:        4 * time.Second,
		RequestTimeout:        4 * time.Second,
		ReconnectMinDelay:     30 * time.Millisecond,
		ReconnectMaxDelay:     150 * time.Millisecond,
		UDPIdleGrace:          1 * time.Second,
		ListenerRetryInterval: 100 * time.Millisecond,
		EventBuffer:           256,
		LoopbackBase:          c.loopbackBase,
		testHooks:             c.hooks,
	})
	if err != nil {
		c.t.Fatalf("NewManager: %v", err)
	}
	return m
}

// reopen 关闭当前 Manager（真实退出）并用同一数据目录重新打开（模拟客户端重启）。
func (c *testClient) reopen() {
	c.t.Helper()
	_ = c.mgr.Close()
	c.mgr = c.openManager()
}

// setupHost 添加服务器、TOFU 探测并确认指纹（返回 host 服务器地址）。
func (c *testClient) setupHost() {
	c.t.Helper()
	if _, err := c.mgr.AddHostServer(c.env.addr, c.env.hostKey); err != nil {
		c.t.Fatalf("AddHostServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fp, err := c.mgr.ProbeHostFingerprint(ctx, c.env.addr)
	if err != nil {
		c.t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if fp != c.env.fp {
		c.t.Fatalf("probed fingerprint mismatch: %v != %v", fp, c.env.fp)
	}
	if err := c.mgr.ConfirmHostFingerprint(c.env.addr, fp); err != nil {
		c.t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
}

// createHostNetwork 建网并等待在线。
func (c *testClient) createHostNetwork(name string) NetworkStatus {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := c.mgr.CreateHostNetwork(ctx, c.env.addr, name)
	if err != nil {
		c.t.Fatalf("CreateHostNetwork: %v", err)
	}
	return st
}

// importInvite 导入邀请码并返回状态。
func (c *testClient) importInvite(code string) NetworkStatus {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := c.mgr.ImportInvite(ctx, code, ImportOptions{})
	if err != nil {
		c.t.Fatalf("ImportInvite: %v", err)
	}
	return st
}

// waitFor 轮询等待条件成立。
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitStatus 轮询等待某网络状态满足条件。
func waitStatus(t *testing.T, m *Manager, nid string, timeout time.Duration, what string, cond func(NetworkStatus) bool) NetworkStatus {
	t.Helper()
	var last NetworkStatus
	deadline := time.Now().Add(timeout)
	for {
		st, ok := m.Status(nid)
		if ok {
			last = st
			if cond(st) {
				return st
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (nid=%s state=%s role=%v terminal=%v code=%s msg=%q rev=%d)", what, nid, last.State, last.MyRole, last.Terminal, last.ErrorCode, last.StatusMessage, last.Revision)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitOnline(t *testing.T, m *Manager, nid string) NetworkStatus {
	t.Helper()
	return waitStatus(t, m, nid, 8*time.Second, "network online", func(s NetworkStatus) bool {
		return s.State == StateOnline && s.Connected && s.HasSnapshot
	})
}

// freePort 返回一个当前空闲的本地端口（合成测试用；存在极小竞争窗口）。
func freePort(t *testing.T, network string) int {
	t.Helper()
	switch network {
	case "udp":
		pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("free udp port: %v", err)
		}
		port := pc.LocalAddr().(*net.UDPAddr).Port
		_ = pc.Close()
		return port
	default:
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("free tcp port: %v", err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		return port
	}
}

// startTCPEcho 启动 127.0.0.1 上的 TCP 回显服务（模拟所有者本机游戏/服务）。
func startTCPEcho(t *testing.T) (port int, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	done := make(chan struct{})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 4096)
				for {
					n, err := conn.Read(buf)
					if n > 0 {
						if _, werr := conn.Write(buf[:n]); werr != nil {
							return
						}
					}
					if err != nil {
						return
					}
				}
			}(c)
		}
	}()
	return port, func() { close(done); _ = ln.Close() }
}

// startUDPEcho 启动 127.0.0.1 上的 UDP 回显服务。
func startUDPEcho(t *testing.T) (port int, stop func()) {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp echo: %v", err)
	}
	port = pc.LocalAddr().(*net.UDPAddr).Port
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(buf[:n], addr)
		}
	}()
	return port, func() { _ = pc.Close() }
}

// tcpEchoThrough 通过 addr 建立 TCP 连接并回显校验 payload（带连接重试：等待回环映射就绪）。
func tcpEchoThrough(t *testing.T, addr, payload string) {
	t.Helper()
	var conn net.Conn
	waitFor(t, 5*time.Second, "tcp echo via "+addr, func() bool {
		c, err := net.DialTimeout("tcp4", addr, 150*time.Millisecond)
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("tcp echo via %s write: %v", addr, err)
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("tcp echo via %s read: %v", addr, err)
	}
	if string(buf) != payload {
		t.Fatalf("tcp echo via %s mismatch: got %q want %q", addr, buf, payload)
	}
}

// tcpDialExpectFailure 断言 addr 不可连接（用于自有隧道不建回环映射/映射已撤销）。
func tcpDialExpectFailure(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp4", addr, 150*time.Millisecond)
		if err == nil {
			_ = c.Close()
			time.Sleep(40 * time.Millisecond)
			continue
		}
		return
	}
	t.Fatalf("expected no listener at %s, but it stayed reachable", addr)
}

// udpEchoThrough 通过 addr 发送 UDP 载荷并等待回显（带重试：等待回环监听/UDP flow 建立）。
func udpEchoThrough(t *testing.T, addr string, payload []byte) {
	t.Helper()
	raddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		t.Fatalf("resolve udp %s: %v", addr, err)
	}
	conn, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		t.Fatalf("dial udp %s: %v", addr, err)
	}
	defer conn.Close()
	buf := make([]byte, 65535)
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if _, werr := conn.Write(payload); werr != nil {
			t.Fatalf("udp echo via %s write: %v", addr, werr)
		}
		_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		n, rerr := conn.Read(buf)
		if rerr == nil && n == len(payload) && string(buf[:n]) == string(payload) {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatalf("udp echo via %s timed out (payload %d bytes)", addr, len(payload))
}

// shortID 是测试日志中的短 ID。
func shortID(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:8] + "…"
}

// cluster 是房主已建好一个网络的测试集群。
type cluster struct {
	env  *testServer
	host *testClient
	nid  string
	hst  NetworkStatus
}

func newCluster(t *testing.T, name string) *cluster {
	t.Helper()
	env := newTestServer(t, nil)
	host := newTestClient(t, env, newFP("test/host-"+name), "HostPC-Test")
	host.setupHost()
	hst := host.createHostNetwork("测试网络")
	return &cluster{env: env, host: host, nid: hst.NetworkID, hst: hst}
}

// newInvite 由房主生成/替换自己的邀请码并返回。
func (c *cluster) newInvite(t *testing.T, ttlSeconds int64) InviteResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	inv, err := c.host.mgr.GenerateInvite(ctx, c.nid, ttlSeconds)
	if err != nil {
		t.Fatalf("GenerateInvite(%d): %v", ttlSeconds, err)
	}
	return inv
}

// join 生成一张新房主邀请码并让新客户端导入；返回客户端与状态。
func (c *cluster) join(t *testing.T, name string, fp *fpBox) (*testClient, NetworkStatus) {
	t.Helper()
	inv := c.newInvite(t, TTL1DaySeconds)
	cl := newTestClient(t, c.env, fp, name)
	st := cl.importInvite(inv.Code)
	waitOnline(t, c.host.mgr, c.nid)
	return cl, st
}

// setRole 由 host 修改成员角色并等待目标客户端状态反映新角色。
func (c *cluster) setRole(t *testing.T, target *testClient, mid string, role protocol.Role) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.host.mgr.SetMemberRole(ctx, c.nid, mid, role); err != nil {
		t.Fatalf("SetMemberRole(%s -> %v): %v", shortID(mid), role, err)
	}
	if target != nil {
		waitStatus(t, target.mgr, c.nid, 4*time.Second, "target role "+role.String(), func(s NetworkStatus) bool {
			return s.MyRole == role
		})
	}
	waitStatus(t, c.host.mgr, c.nid, 4*time.Second, "host sees role "+role.String(), func(s NetworkStatus) bool {
		m, ok := s.FindMember(mid)
		return ok && m.Role == role
	})
}

// waitTunnel 等待快照中某隧道满足条件。
func waitTunnel(t *testing.T, m *Manager, nid, sid string, timeout time.Duration, what string, cond func(protocol.Tunnel) bool) protocol.Tunnel {
	t.Helper()
	var last protocol.Tunnel
	var found bool
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok && st.HasSnapshot {
			for _, tt := range st.Snapshot.Tunnels {
				if tt.ServiceID.String() == sid {
					last, found = tt, true
					break
				}
			}
			if found && cond(last) {
				return last
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for tunnel %s %s (found=%v enabled=%v online=%v lock=%v quota=%v retained=%v)", shortID(sid), what, found, last.Enabled, last.Online, last.Lock, last.QuotaDisabled, last.GuestRetained)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
