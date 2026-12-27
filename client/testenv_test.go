package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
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
	srvOpts server.Options
	srv     *server.Server
	addr    string
	fp      protocol.Fingerprint
	hostKey string
}

func newTestServer(t *testing.T, mutate func(cfg *config.ServerConfig)) *testServer {
	// v0.2.6（LN-R025-02）：恢复生产默认关闭/冲刷参数（FlushDelay=0 → DefaultFlushDelay 75ms，
	// FailCloseGrace=0 → DefaultFailCloseGrace 1s），不再用 5ms 短冲刷加速。权威失败响应帧
	// （INVITE_INVALID/DEVICE_BANNED/UNAUTHORIZED 等）的交付与测试夹具和生产的语义一致；
	// 需要特殊参数的用例显式经 newTestServerWithOptions 注入，不依赖缩短失败帧交付窗口。
	return newTestServerWithOptions(t, mutate, server.Options{})
}

// newTestServerWithOptions 与 newTestServer 相同，但允许注入服务端 Options（例如 VLANCapability 覆盖限额/分片能力）。
func newTestServerWithOptions(t *testing.T, mutate func(cfg *config.ServerConfig), opts server.Options) *testServer {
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
	// 固定一个监听 UDP 端口，使 restart 后监听地址不变（客户端自动重连到同一地址）。
	// v0.2.6（LN-R025-01）：端口经 clientTestPorts 在非临时夹具范围 [20000,29999] 按顶层测试作用域分配，
	// 与 freePort 共用已用集合（隧道外部/本地端口不会与服务端监听端口重名），并避开 OS 临时端口段
	// （重连/重启窗口内不会被新 QUIC wildcard socket 抢占）。返回后不保留占位套接字，server.Start 立即绑定。
	udpPort := reserveClientTestListenPort(t)
	cfg.Listen = fmt.Sprintf("127.0.0.1:%d", udpPort)
	cfg.ServerName = "game-link-client-test"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.StateFile = filepath.Join(dir, "data", "state.json")
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if mutate != nil {
		mutate(&cfg)
	}
	e := &testServer{t: t, dir: dir, cfg: cfg, srvOpts: opts, fp: cert.Fingerprint, hostKey: hostKey}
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
	srv, err := server.New(&e.cfg, e.srvOpts)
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
	return newTestClientWithHooks(t, env, fp, name, nil)
}

// newTestClientWithHooks 与 newTestClient 相同，但允许注入包内测试钩子（Options.testHooks；生产为 nil），
// 用于 VLAN 数据面就绪顺序的确定性回归（LN-R025-03）。
func newTestClientWithHooks(t *testing.T, env *testServer, fp *fpBox, name string, hooks *testHooks) *testClient {
	t.Helper()
	base := int(testLoopbackSeq.Add(1)-1) % 250
	c := &testClient{t: t, env: env, dir: filepath.Join(t.TempDir(), "client"), fp: fp, name: name, loopbackBase: base, hooks: hooks}
	c.mgr = c.openManager()
	return c
}

// clientConnEpoch 返回测试客户端 m 上网络 nid 当前会话的连接代次（session.connEpoch：每次 setConnected
// 认证成功建立新 QUIC 连接时递增；尚无会话/网络已停止时返回 0）。仅测试用：用于在服务端重启后确定性等待
// 客户端确实完成了“旧连接断开 → 新连接认证”而不是仍停留在旧连接的残留在线/Active 状态（LN-R025-03）。
func clientConnEpoch(m *Manager, nid string) uint64 {
	n, err := protocol.ParseNetworkID(nid)
	if err != nil || n.IsZero() {
		return 0
	}
	m.mu.Lock()
	var candidate *session
	var hosts []*session
	if ms := m.memberSessions[n]; ms != nil {
		candidate = ms
	} else {
		for _, hs := range m.hostSessions {
			if hs.isHost() {
				hosts = append(hosts, hs)
			}
		}
	}
	m.mu.Unlock()
	for _, hs := range hosts {
		if hs.isAttached(n) {
			candidate = hs
			break
		}
	}
	if candidate == nil {
		return 0
	}
	candidate.mu.Lock()
	defer candidate.mu.Unlock()
	return candidate.connEpoch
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

// freePort 返回一个当前空闲且在本顶层测试作用域内未被分配过的本地端口（合成测试用）。
//
// v0.2.6（LN-R025-01）：不再用 127.0.0.1:0 bind-close 直接取 OS 临时端口（不去重，Linux 高频 -count 下
// 会立刻复用刚释放的端口导致同一网络两条隧道外部端口重名 → 服务端正确返回 PORT_CONFLICT）。改由
// clientTestPorts（client/testports_test.go）按顶层测试作用域分配：TCP/UDP 统一已用集合、非临时范围
// [20000,29999]、真实 bind 探测跳过忙/wildcard 候选、耗尽明确 t.Fatalf、不长期占位；父/子测试共享，
// t.Cleanup 引用归零释放。本地回显 startTCPEcho/startUDPEcho 的 :0 动态端口保留（监听套接字持续占位）。
func freePort(t *testing.T, network string) int {
	t.Helper()
	protocol := clientPortTCP
	if network == "udp" {
		protocol = clientPortUDP
	}
	port, err := clientTestPorts.alloc(t, protocol, nil, "freePort("+network+")")
	if err != nil {
		t.Fatalf("freePort(%s): %v", network, err)
	}
	return port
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
	udpEchoThroughDiag(t, addr, payload, nil)
}

// udpEchoThroughDiag 与 udpEchoThrough 相同（6s 上限、每轮 Write + 300ms 读超时 + 60ms 间隔均不放宽），
// 但超时失败信息附带尝试次数与可选的状态诊断（如 requester 的 ListenErrors/相关隧道 online 标志），
// 便于复测时区分“快照未同步/监听失败/传输丢包”。诊断仅在最终失败时调用，不影响成功路径。
func udpEchoThroughDiag(t *testing.T, addr string, payload []byte, diag func() string) {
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
	attempts := 0
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		attempts++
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
	msg := fmt.Sprintf("udp echo via %s timed out (payload %d bytes, attempts=%d)", addr, len(payload), attempts)
	if diag != nil {
		msg += "; diagnostics: " + diag()
	}
	t.Fatalf("%s", msg)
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
	// 跨客户端同步：importInvite 返回只代表新成员自己的会话已就绪；房主（以及后续调用 c.setRole 的预检）
	// 依赖房主本机快照已包含该成员，先等到加入事件已应用到房主缓存再返回。
	waitForMemberInSnapshot(t, c.host.mgr, c.nid, st.MyMemberID, 4*time.Second, "host snapshot contains joined member "+name, nil)
	return cl, st
}

// setRole 由 host 修改成员角色并等待目标客户端状态反映新角色。
func (c *cluster) setRole(t *testing.T, target *testClient, mid string, role protocol.Role) {
	t.Helper()
	// 跨客户端同步：SetMemberRole 在发请求前按房主本机快照预检目标成员的存在性与当前角色。
	// 不能假设新成员加入（或此前由他人触发的改动）已先应用到房主缓存，先等待目标成员出现在房主快照。
	waitForMemberInSnapshot(t, c.host.mgr, c.nid, mid, 4*time.Second, "host snapshot contains member before SetMemberRole", nil)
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

// waitTunnelsReady 等待 m 的公开快照同时满足：状态在线/已连接/有快照、当前无回环监听失败（ListenErrors 为空），
// 且 sids 指定的全部隧道均存在、Enabled 且 Online。
//
// 跨客户端 UDP/重启回显前的同步点：只等一条隧道 online 不足以保证请求者需要的全部隧道（例如同一所有者的
// TCP 与 UDP 两条隧道、或重开后房主的 HostTCP 与 HostUDP）都已出现在快照中；快照更新先于 relay.syncNetwork
// 完成（Status 可见时监听对账可能仍在进行），而监听绑定失败只体现在 ListenErrors 并由 sweepLoop 周期重试。
// 因此回显前等待公开快照满足上述条件（超时 t.Fatalf 并打印网络状态、各隧道标志、listen_errors、relay_errors），
// 不固定 sleep、不删除或弱化后续回显/离线/撤销断言；轮询的 10ms 仅为采样间隔。
func waitTunnelsReady(t *testing.T, m *Manager, nid string, timeout time.Duration, what string, sids ...string) NetworkStatus {
	t.Helper()
	var last NetworkStatus
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok {
			last = st
			if st.HasSnapshot && st.Connected && st.State == StateOnline && len(st.ListenErrors) == 0 {
				allReady := len(sids) > 0
				for _, sid := range sids {
					ready := false
					for _, tt := range st.Snapshot.Tunnels {
						if tt.ServiceID.String() == sid {
							ready = tt.Online && tt.Enabled
							break
						}
					}
					if !ready {
						allReady = false
					}
				}
				if allReady {
					return st
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s: %s", what, describeTunnelStatus(last, sids))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// describeTunnelStatus 生成 waitTunnelsReady/隧道诊断用的紧凑状态文本（不改变任何判断）。
func describeTunnelStatus(st NetworkStatus, sids []string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "state=%s connected=%v hasSnapshot=%v rev=%d listen_errors=%v relay_errors=%v tunnels:", st.State, st.Connected, st.HasSnapshot, st.Revision, st.ListenErrors, st.RelayErrors)
	for _, sid := range sids {
		found, enabled, online := false, false, false
		for _, tt := range st.Snapshot.Tunnels {
			if tt.ServiceID.String() == sid {
				found, enabled, online = true, tt.Enabled, tt.Online
				break
			}
		}
		fmt.Fprintf(&sb, " [%s found=%v enabled=%v online=%v]", shortID(sid), found, enabled, online)
	}
	return sb.String()
}

// tunnelDiagnostics 返回供 udpEchoThroughDiag 在超时失败时输出的状态诊断闭包（采样公开 Status，不阻塞）。
func tunnelDiagnostics(m *Manager, nid string, sids ...string) func() string {
	return func() string {
		st, ok := m.Status(nid)
		if !ok {
			return "status unavailable"
		}
		return describeTunnelStatus(st, sids)
	}
}

// waitForTunnelInSnapshot 等待 m 的本机网络快照已包含 service_id 对应隧道，且满足 cond（nil 表示只要出现即可）。
//
// 跨客户端同步点（LN-R021-01）：LockTunnel/UnlockTunnel/DeleteTunnel/UpdateTunnel 等操作在发请求前会先按
// 调用方本机快照预检；另一客户端创建/修改隧道后，服务端广播的快照事件在并发负载下可能尚未应用到调用方。
// 因此跨客户端操作前必须等到调用方自己的快照已包含该隧道及所需权限状态（如所有者角色、锁级别），
// 不能用固定 sleep 或缩短/弱化之后的断言代替。
func waitForTunnelInSnapshot(t *testing.T, m *Manager, nid, sid string, timeout time.Duration, what string, cond func(NetworkStatus, protocol.Tunnel) bool) protocol.Tunnel {
	t.Helper()
	var last NetworkStatus
	var tt protocol.Tunnel
	var found, hasSnapshot bool
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok && st.HasSnapshot {
			last, hasSnapshot = st, true
			if cur, ok := st.FindTunnel(sid); ok {
				tt, found = cur, true
				if cond == nil || cond(st, cur) {
					return cur
				}
			}
		}
		if time.Now().After(deadline) {
			lock := "nil"
			if tt.Lock != nil {
				lock = tt.Lock.Level
			}
			t.Fatalf("timed out waiting for tunnel %s in local snapshot: %s (snapshot=%v found=%v name=%q enabled=%v online=%v retained=%v lock=%s ownerRole=%v myRole=%v rev=%d)",
				shortID(sid), what, hasSnapshot, found, tt.Name, tt.Enabled, tt.Online, tt.GuestRetained, lock, last.TunnelOwnerRole(tt), last.MyRole, last.Revision)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForMemberInSnapshot 等待 m 的本机网络快照已包含 member_id 且满足 cond（nil 表示只要出现即可）。
// 与 waitForTunnelInSnapshot 同类：SetMemberRole/KickMember 等会先按调用方本机快照预检目标成员的存在性
// 与当前角色，跨客户端管理操作前必须等调用方自己的快照同步到位。
func waitForMemberInSnapshot(t *testing.T, m *Manager, nid, mid string, timeout time.Duration, what string, cond func(NetworkStatus, protocol.Member) bool) protocol.Member {
	t.Helper()
	var last NetworkStatus
	var mbr protocol.Member
	var found, hasSnapshot bool
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok && st.HasSnapshot {
			last, hasSnapshot = st, true
			if cur, ok := st.FindMember(mid); ok {
				mbr, found = cur, true
				if cond == nil || cond(st, cur) {
					return cur
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for member %s in local snapshot: %s (snapshot=%v found=%v role=%v online=%v members=%d myRole=%v rev=%d)",
				shortID(mid), what, hasSnapshot, found, mbr.Role, mbr.Online, len(last.Snapshot.Members), last.MyRole, last.Revision)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
