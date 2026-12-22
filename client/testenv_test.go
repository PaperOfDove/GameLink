package client

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// fakeClock 是可注入 server.Options.Now 的测试时钟。
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock(t time.Time) *fakeClock { return &fakeClock{t: t} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// testServerEnv 是在进程内启动的真实 Game Link 服务端（server 包）与配套测试参数。
type testServerEnv struct {
	t        *testing.T
	srv      *server.Server
	cfg      *config.ServerConfig
	addr     string
	fp       protocol.Fingerprint
	hostKey  string
	hostPub  protocol.PublicKey
	clock    *fakeClock
	stateDir string
}

// newTestServer 在 127.0.0.1 的临时 UDP 端口启动真实服务端；放宽限速以免快速测试误触发。
// stateFile 非空时启用持久化（路径位于临时目录内）。clock 为 nil 时使用真实时间。
func newTestServer(t *testing.T, stateFile bool, clock *fakeClock) *testServerEnv {
	t.Helper()
	return newTestServerWith(t, stateFile, clock, nil)
}

// newTestServerWith 与 newTestServer 相同，并允许在 ApplyDefaults 之后调整服务端配置（如资源上限）。
func newTestServerWith(t *testing.T, stateFile bool, clock *fakeClock, modify func(*config.ServerConfig)) *testServerEnv {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-test-relay", time.Now(), 24*time.Hour)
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
	pub := protocol.PublicKeyFromEd25519(protocol.HostPublicKeyFromRaw(raw))

	cfg := config.DefaultServerConfig()
	cfg.Listen = "127.0.0.1:0"
	cfg.ServerName = "Game Link Test Relay"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.HostPublicKey = pub
	if stateFile {
		cfg.StateFile = filepath.Join(dir, "state.json")
	}
	// 放宽限速：测试里高频创建/重连连接，避免触发按 IP 限流造成偶发失败。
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
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults: %v", err)
	}
	if modify != nil {
		modify(&cfg)
	}

	opts := server.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if clock != nil {
		opts.Now = clock.Now
	}
	h, err := startServerHandle(&cfg, opts)
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	env := &testServerEnv{t: t, srv: h.srv, cfg: &cfg, addr: h.addr.String(), fp: h.fp, hostKey: hostKey, hostPub: pub, clock: clock, stateDir: dir}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = env.srv.Shutdown(ctx)
	})
	return env
}

// serverHandle 是测试中启动的服务端实例。
type serverHandle struct {
	srv  *server.Server
	addr net.Addr
	fp   protocol.Fingerprint
}

// serverOptionsDiscard 返回丢弃日志的服务端选项。
func serverOptionsDiscard() server.Options {
	return server.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// startServerHandle 校验并启动一个服务端实例（cfg.Listen 可含端口 0）。
func startServerHandle(cfg *config.ServerConfig, opts server.Options) (*serverHandle, error) {
	if err := cfg.ApplyDefaults(); err != nil {
		return nil, err
	}
	srv, err := server.New(cfg, opts)
	if err != nil {
		return nil, err
	}
	addr, err := srv.Start()
	if err != nil {
		return nil, err
	}
	return &serverHandle{srv: srv, addr: addr, fp: srv.Fingerprint()}, nil
}

// restartServerAtKeepState 在同一监听地址、同一 state_file 上重启服务端（模拟带持久化的服务端重启/升级）。
func restartServerAtKeepState(t *testing.T, env *testServerEnv) *serverHandle {
	t.Helper()
	cfg := *env.cfg
	cfg.Listen = env.addr
	h, err := startServerHandle(&cfg, serverOptionsDiscard())
	if err != nil {
		t.Fatalf("restart server (keep state) at %s: %v", env.addr, err)
	}
	env.srv = h.srv
	env.addr = h.addr.String()
	env.cfg = &cfg
	return h
}

// fastOptions 返回测试用的 Manager 选项（短超时、短重连退避）。
func fastOptions(dir string) Options {
	return Options{
		DataDir:           dir,
		ConnectTimeout:    5 * time.Second,
		RequestTimeout:    5 * time.Second,
		ReconnectMinDelay: 40 * time.Millisecond,
		ReconnectMaxDelay: 250 * time.Millisecond,
		UDPIdleGrace:      4 * time.Second,
	}
}

// newTestHost 创建并连接一个房主网络（返回已 online 的 Manager 与网络档案）。
func newTestHost(t *testing.T, env *testServerEnv, networkName string) (*Manager, config.NetworkProfile) {
	t.Helper()
	m, err := NewManager(fastOptions(filepath.Join(t.TempDir(), "host")))
	if err != nil {
		t.Fatalf("NewManager(host): %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("AddHostServer: %v", err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if fp != env.fp {
		t.Fatalf("probed fingerprint %s != server fingerprint %s", fp, env.fp)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	np, err := m.CreateHostNetwork(env.addr, networkName)
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	if err := m.ConnectNetwork(ctx, np.NetworkID.String()); err != nil {
		t.Fatalf("ConnectNetwork(host): %v", err)
	}
	return m, np
}

// addServiceAndInvite 在已连接的房主网络登记服务并生成邀请码。
func addServiceAndInvite(t *testing.T, host *Manager, nid string, svc ServiceInput, ttl time.Duration) (config.ServiceProfile, InviteResult) {
	t.Helper()
	sp, err := host.SetService(nid, svc)
	if err != nil {
		t.Fatalf("SetService(%+v): %v", svc, err)
	}
	inv, err := host.GenerateInvite(nid, ttl)
	if err != nil {
		t.Fatalf("GenerateInvite: %v", err)
	}
	return sp, inv
}

// newTestMember 创建独立的成员 Manager 并导入邀请码。
func newTestMember(t *testing.T, code, deviceName string) (*Manager, config.NetworkProfile) {
	t.Helper()
	return newTestMemberWith(t, code, deviceName, nil)
}

// newTestMemberWith 同 newTestMember，允许在创建前微调 Manager 选项（如缩短 UDP 空闲宽限以加速测试）。
func newTestMemberWith(t *testing.T, code, deviceName string, mutate func(*Options)) (*Manager, config.NetworkProfile) {
	t.Helper()
	opts := fastOptions(filepath.Join(t.TempDir(), "member"))
	if mutate != nil {
		mutate(&opts)
	}
	m, err := NewManager(opts)
	if err != nil {
		t.Fatalf("NewManager(member): %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	np, err := m.ImportInvite(ctx, code, ImportOptions{DeviceName: deviceName})
	if err != nil {
		t.Fatalf("ImportInvite: %v", err)
	}
	return m, np
}

// mustStatus 返回指定网络的当前状态，不存在则测试失败。
func mustStatus(t *testing.T, m *Manager, nid string) NetworkStatus {
	t.Helper()
	st, ok := m.Status(nid)
	if !ok {
		t.Fatalf("status not found for network %s", nid)
	}
	return st
}

// waitFor 轮询直到 cond 为真或超时。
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

// startTCPEcho 启动只监听 127.0.0.1 的回显 TCP 服务（模拟房主本机游戏服务），返回其端口与收包计数。
func startTCPEcho(t *testing.T) (port int, hits *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp echo: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var count atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				count.Add(1)
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &count
}

// startUDPEcho 启动只监听 127.0.0.1 的 UDP 回显服务，返回其端口与收包计数。
func startUDPEcho(t *testing.T) (port int, received *atomic.Int32) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp echo: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	var count atomic.Int32
	go func() {
		buf := make([]byte, 65536)
		for {
			n, addr, err := pc.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			count.Add(1)
			_, _ = pc.WriteToUDPAddrPort(buf[:n], addr)
		}
	}()
	return int(pc.LocalAddr().(*net.UDPAddr).Port), &count
}

// startTCPTaggedEcho 启动一个 127.0.0.1 上的 TCP 服务：对每次读到的数据回复 prefix+数据，
// 用于区分不同房间/不同本地目标服务的流量走向。
func startTCPTaggedEcho(t *testing.T, prefix string) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tagged tcp echo: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 32*1024)
				for {
					n, rerr := c.Read(buf)
					if n > 0 {
						if _, werr := c.Write(append([]byte(prefix), buf[:n]...)); werr != nil {
							return
						}
					}
					if rerr != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// eventLog 在后台收集 Manager 推送的事件，供断言使用。
type eventLog struct {
	mu     sync.Mutex
	events []Event
}

func collectEvents(m *Manager) *eventLog {
	l := &eventLog{}
	ch := m.Subscribe()
	go func() {
		for ev := range ch {
			l.mu.Lock()
			l.events = append(l.events, ev)
			l.mu.Unlock()
		}
	}()
	return l
}

func (l *eventLog) has(et EventType, nid string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, ev := range l.events {
		if ev.Type == et && (nid == "" || ev.NetworkID == nid) {
			return true
		}
	}
	return false
}

func (l *eventLog) hasStatus(nid, code string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, ev := range l.events {
		if ev.NetworkID == nid && ev.Status != nil && ev.Status.ErrorCode == code {
			return true
		}
	}
	return false
}

// hasStatusState 报告是否出现过指定网络、指定状态与错误码的 Status 事件。
func (l *eventLog) hasStatusState(nid, code string, state NetworkState) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, ev := range l.events {
		if ev.NetworkID == nid && ev.Status != nil && ev.Status.ErrorCode == code && ev.Status.State == state {
			return true
		}
	}
	return false
}

// hasState 报告是否出现过指定网络处于指定状态的 Status 事件。
func (l *eventLog) hasState(nid string, state NetworkState) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, ev := range l.events {
		if ev.NetworkID == nid && ev.Status != nil && ev.Status.State == state {
			return true
		}
	}
	return false
}

// hasStateSince 报告指定网络从第 since 个事件（按该网络事件计数）起是否出现过 state 状态。
func (l *eventLog) hasStateSince(nid string, state NetworkState, since int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, ev := range l.events {
		if ev.NetworkID != nid {
			continue
		}
		if n >= since && ev.Status != nil && ev.Status.State == state {
			return true
		}
		n++
	}
	return false
}

// hasReconnectSince 报告指定网络从第 since 个事件起是否出现过 connecting/reconnecting 状态事件。
func (l *eventLog) hasReconnectSince(nid string, since int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, ev := range l.events {
		if ev.NetworkID != nid {
			continue
		}
		if n >= since && ev.Status != nil && (ev.Status.State == StateConnecting || ev.Status.State == StateReconnecting) {
			return true
		}
		n++
	}
	return false
}

// snapshotFor 返回指定网络当前的事件副本（调试/断言用）。
func (l *eventLog) snapshotFor(nid string) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	for _, ev := range l.events {
		if ev.NetworkID == nid {
			out = append(out, ev)
		}
	}
	return out
}

// countForNid 返回指定网络的事件总数（用于确认终态后不再有重连活动）。
func (l *eventLog) countForNid(nid string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, ev := range l.events {
		if ev.NetworkID == nid {
			n++
		}
	}
	return n
}

func (l *eventLog) count(et EventType, nid string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, ev := range l.events {
		if ev.Type == et && (nid == "" || ev.NetworkID == nid) {
			n++
		}
	}
	return n
}

// dialLoopback 连接到成员回环监听地址（127.77.x.y:external_port）。
func dialLoopback(t *testing.T, ip string, port int) *net.TCPConn {
	t.Helper()
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip, strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		t.Fatalf("dial loopback %s:%d: %v", ip, port, err)
	}
	return c.(*net.TCPConn)
}

// readFullTimeout 在超时内从连接读取恰好 n 字节。
func readFullTimeout(t *testing.T, c net.Conn, n int, d time.Duration) []byte {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("read %d bytes: %v", n, err)
	}
	return buf
}
