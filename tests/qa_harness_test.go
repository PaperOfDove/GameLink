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
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// ---------------------------------------------------------------------------
// 测试时钟 / 日志缓冲
// ---------------------------------------------------------------------------

type qaClock struct {
	mu  sync.Mutex
	now time.Time
}

func newQAClock(t *testing.T) *qaClock {
	t.Helper()
	return &qaClock{now: time.Now().Truncate(time.Second)}
}

func (c *qaClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *qaClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func (c *qaClock) Unix() int64 { return c.Now().Unix() }

type qaLogBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *qaLogBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *qaLogBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// ---------------------------------------------------------------------------
// 真实服务端环境（进程内 gamelink/2，QUIC 监听 127.0.0.1）
// ---------------------------------------------------------------------------

type qaEnv struct {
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
	clock    *qaClock
	logs     *qaLogBuf
}

type qaEnvOpts struct {
	noState   bool
	ephemeral bool
	mutate    func(*config.ServerConfig)
	clock     *qaClock
	logs      *qaLogBuf
	logLevel  slog.Level
	// serverOpts 仅用于显式构造短/慢环境的专项回归（例如 QA14 短事件冲刷窗口下失败帧仍交付）；
	// 共享夹具 newQAEnv/newQACluster 不设置它，始终使用服务端生产默认时序（FlushDelay=75ms、
	// FailCloseGrace=1s），不得为缩短测试时间而覆盖成 5ms 等短 flush（LN-R025-02 / v0.2.6）。
	serverOpts func(*server.Options)
}

// relaxRates 放宽按 IP/连接限速，避免端到端测试中频繁重连被误限流；限流/上限专项测试单独收紧。
func relaxRates(cfg *config.ServerConfig) {
	rl := cfg.RateLimits
	rl.MaxConnectionsPerIP = 512
	rl.ConnectionAttemptsPerSecondPerIP = 2000
	rl.AuthFailuresPerMinutePerIP = 10000
	rl.JoinAttemptsPerMinutePerIP = 10000
	rl.ControlRequestsPerSecondPerConn = 2000
	rl.RelayOpensPerSecondPerConn = 2000
	rl.DatagramsPerSecondPerConn = 200000
	rl.DatagramsPerSecondPerNetwork = 200000
	rl.RelayBytesPerSecondPerNetwork = 1 << 30
	cfg.RateLimits = rl
}

// reserveUDPAddr 为进程内服务端选取一个 127.0.0.1 上的 UDP 监听地址（127.0.0.1:<port>）。
// 端口经 qaTestPorts（见 qa_port_allocator_test.go）按测试作用域分配并登记：探测套接字立即关闭，
// 同一测试后续的 freeTCPPort/freeUDPPort/freeUDPPortNotIn 不会再返回这个监听端口号。
func reserveUDPAddr(t *testing.T) string {
	t.Helper()
	p, err := qaTestPorts.alloc(t, qaPortUDP, nil, "reserveUDPAddr(relay listen)")
	if err != nil {
		t.Fatalf("reserve udp address: %v", err)
	}
	return net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", p))
}

func newQAEnv(t *testing.T, mutate func(*config.ServerConfig)) *qaEnv {
	t.Helper()
	return newQAEnvOpts(t, qaEnvOpts{mutate: mutate})
}

func newQAEnvOpts(t *testing.T, o qaEnvOpts) *qaEnv {
	t.Helper()
	dir := t.TempDir()
	cert, err := transport.GenerateSelfSignedCert("game-link-qa-relay", time.Now(), 24*time.Hour)
	if err != nil {
		t.Fatalf("generate cert: %v", err)
	}
	certPath := filepath.Join(dir, "certs", "server.crt.pem")
	keyPath := filepath.Join(dir, "certs", "server.key.pem")
	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil {
		t.Fatal(err)
	}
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
	if o.ephemeral {
		cfg.Listen = "127.0.0.1:0"
	} else {
		cfg.Listen = reserveUDPAddr(t)
	}
	cfg.ServerName = "Game Link QA Relay"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if !o.noState {
		cfg.StateFile = filepath.Join(dir, "data", "state.json")
	}
	relaxRates(&cfg)
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults: %v", err)
	}
	if o.mutate != nil {
		o.mutate(&cfg)
	}
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("server config defaults after mutate: %v", err)
	}
	env := &qaEnv{t: t, dir: dir, cfg: cfg, hostKey: hostKey, hostPub: protocol.PublicKeyFromEd25519(pub), hostPriv: priv, clock: o.clock, logs: o.logs}
	if o.logs != nil {
		env.opts.Logger = slog.New(slog.NewTextHandler(o.logs, &slog.HandlerOptions{Level: o.logLevel}))
	} else {
		env.opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.clock != nil {
		env.opts.Now = o.clock.Now
	}
	// LN-R025-02 / v0.2.6：QA 夹具不再覆盖服务端时序选项，使用生产默认值：
	//   - 事件关闭路径（EVENT_KICKED/EVENT_NETWORK_DELETED/EVENT_GOING_AWAY 等）沿用 DefaultFlushDelay=75ms；
	//   - 权威失败响应帧（INVITE_INVALID/DEVICE_BANNED/UNAUTHORIZED/...）写出后服务端保持连接等待对端确认
	//     （真实 client 读完失败响应即关闭）或有界 DefaultFailCloseGrace=1s，不再依赖固定短 flush 后立即关闭。
	// 旧夹具曾把 FlushDelay 压到 5ms，既偏离生产语义，也掩盖了旧实现在高负载下丢弃失败帧的缺陷。
	// 保留零值检查：共享路径任何非零覆盖都视为夹具回归，必须走显式 serverOpts 的专项测试。
	if o.serverOpts != nil {
		o.serverOpts(&env.opts)
	} else if env.opts.FlushDelay != 0 || env.opts.FailCloseGrace != 0 {
		t.Fatalf("QA 共享夹具不得覆盖服务端 FlushDelay/FailCloseGrace（got FlushDelay=%v FailCloseGrace=%v），应使用生产默认值", env.opts.FlushDelay, env.opts.FailCloseGrace)
	}
	if err := env.startServer(); err != nil {
		t.Fatalf("start relay: %v", err)
	}
	t.Cleanup(func() {
		if env.srv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			_ = env.srv.Shutdown(ctx)
		}
	})
	return env
}

func (e *qaEnv) startServer() error {
	cfg := e.cfg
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

// qaReconnectClient 标识一个跨服务端重启仍期望自动重连的真实 client.Manager 网络（重启屏障用）。
type qaReconnectClient struct {
	name string
	mgr  *client.Manager
	nid  string
}

// qaLeftOldOnlineSession 报告客户端是否已明确离开停机前的在线会话并进入自动重连流程：
// 连接断开后 Manager 必须同时满足处于重连中（非 online）、Connected=false、HostOnline=false。
// 停机前遗留的 StateOnline/Connected/HostOnline 旧快照不可能满足该谓词。
func qaLeftOldOnlineSession(st client.NetworkStatus) bool {
	return !st.Connected && !st.HostOnline && (st.State == client.StateReconnecting || st.State == client.StateConnecting)
}

// shutdownServer 优雅停机并等待全部连接处理协程退出（state_file 已落盘、监听已关闭、旧连接已以 GOING_AWAY 关闭）。
func (e *qaEnv) shutdownServer() {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.srv.Shutdown(ctx); err != nil {
		e.t.Fatalf("shutdown before restart: %v", err)
	}
	e.srv = nil
}

// startServerAfterRestart 用同一配置/同一 state_file/同一监听地址启动新服务端（端口释放/重绑短暂重试）。
func (e *qaEnv) startServerAfterRestart() {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := e.startServer()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("relay did not restart on %s: %v", e.cfg.Listen, err)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// restart 用同一配置/同一 state_file/同一监听地址重启真实服务端。
//
// 仅适用于“原始协议客户端”（不自动重连）的用例：Shutdown 返回时旧连接均已关闭，调用方随后必须新建连接。
// 若用例中有真实 client.Manager 在后台自动重连，必须改用 restartWithClients —— 否则停机后立即启动新服务端时，
// 测试可能先读到停机前遗留的 StateOnline/Connected/HostOnline（尚未感知断开的旧会话），
// 随即在旧连接拆除/重连过渡期拨号而偶发 EOF（LN-003 / QA04 重启竞态）。
func (e *qaEnv) restart() {
	e.t.Helper()
	e.shutdownServer()
	e.startServerAfterRestart()
}

// restartWithClients 是真实 client.Manager 自动重连场景的确定性服务端重启屏障（LN-003）：
//
//  1. 优雅停机：Shutdown 返回后监听已关闭、全部旧连接已以 GOING_AWAY 关闭并等待处理协程退出；
//  2. 在启动新服务端之前，轮询直到所有 targets 都明确观察到旧会话断开（online → reconnecting，
//     Connected=false、HostOnline=false）——证明各自的事件/读循环已处理关闭，旧在线状态已作废；
//  3. 此时才启动新服务端。因为新监听在全部客户端离开旧在线会话之后才存在，此后任一 target 再次进入
//     StateOnline 只可能来自与新服务端建立的新会话（新认证/新快照/新 revision），不可能由停机前遗留的旧状态满足。
//
// 不使用固定 sleep 掩盖时序；等待条件是客户端公开状态的可判定谓词，超时即失败并列出仍停留在旧状态的 target。
// 调用方在返回后仍应等待每个客户端重新 online（建议同时断言 Revision > 重启前值）并验证数据面恢复。
func (e *qaEnv) restartWithClients(targets ...qaReconnectClient) {
	e.t.Helper()
	if len(targets) == 0 {
		e.t.Fatal("restartWithClients requires at least one client target")
	}
	for _, tgt := range targets {
		if tgt.name == "" || tgt.mgr == nil || tgt.nid == "" {
			e.t.Fatalf("invalid reconnect target: %+v", tgt)
		}
	}
	e.shutdownServer()
	e.waitClientsObservedDisconnect(targets...)
	e.startServerAfterRestart()
}

// waitClientsObservedDisconnect 等待全部 target 明确离开旧在线会话（进入自动重连）。超时失败并给出最后状态。
func (e *qaEnv) waitClientsObservedDisconnect(targets ...qaReconnectClient) {
	e.t.Helper()
	const timeout = 8 * time.Second
	deadline := time.Now().Add(timeout)
	left := make(map[string]bool, len(targets))
	last := make(map[string]client.NetworkStatus, len(targets))
	for {
		pending := make([]string, 0, len(targets))
		for _, tgt := range targets {
			if left[tgt.name] {
				continue
			}
			st, ok := tgt.mgr.Status(tgt.nid)
			if ok {
				last[tgt.name] = st
				if qaLeftOldOnlineSession(st) {
					left[tgt.name] = true
					continue
				}
			}
			pending = append(pending, tgt.name)
		}
		if len(pending) == 0 {
			return
		}
		if time.Now().After(deadline) {
			detail := make([]string, 0, len(pending))
			for _, name := range pending {
				st := last[name]
				detail = append(detail, fmt.Sprintf("%s(state=%s connected=%v hostOnline=%v terminal=%v code=%s rev=%d)", name, st.State, st.Connected, st.HostOnline, st.Terminal, st.ErrorCode, st.Revision))
			}
			e.t.Fatalf("timed out waiting for clients to observe server shutdown and leave old online session (still stale/not reconnecting): %s", strings.Join(detail, "; "))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (e *qaEnv) stateFilePath() string { return e.cfg.StateFile }

// ---------------------------------------------------------------------------
// 公开 API 客户端驱动（client.Manager；仅测试注入合成指纹/设备名/回环段）
// ---------------------------------------------------------------------------

type qaFP struct {
	mu    sync.Mutex
	parts []string
}

func newQAFP(parts ...string) *qaFP { return &qaFP{parts: append([]string(nil), parts...)} }

func (b *qaFP) set(parts ...string) {
	b.mu.Lock()
	b.parts = append([]string(nil), parts...)
	b.mu.Unlock()
}

func (b *qaFP) hash() (protocol.DeviceFingerprintHash, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := protocol.HashDeviceFingerprint(b.parts...)
	if h.IsZero() {
		return h, errors.New("zero synthetic fingerprint")
	}
	return h, nil
}

var qaClientSeq atomic.Int32

type qaClient struct {
	t    *testing.T
	env  *qaEnv
	mgr  *client.Manager
	fp   *qaFP
	name string
	dir  string
	base int
}

// newQAClient 创建独立数据目录/独立回环段的客户端实例（模拟一台设备上的一个客户端）。
func newQAClient(t *testing.T, env *qaEnv, fp *qaFP, name string) *qaClient {
	t.Helper()
	if fp == nil {
		fp = newQAFP("qa/synthetic-device", name)
	}
	base := int(qaClientSeq.Add(1)-1)%240 + 1
	c := &qaClient{t: t, env: env, fp: fp, name: name, dir: filepath.Join(t.TempDir(), "client"), base: base}
	c.mgr = c.openManager(name)
	return c
}

func (c *qaClient) openManager(deviceName string) *client.Manager {
	c.t.Helper()
	m, err := client.NewManager(client.Options{
		DataDir:               c.dir,
		FingerprintFunc:       c.fp.hash,
		DeviceNameFunc:        func() string { return deviceName },
		ConnectTimeout:        6 * time.Second,
		RequestTimeout:        6 * time.Second,
		ReconnectMinDelay:     40 * time.Millisecond,
		ReconnectMaxDelay:     250 * time.Millisecond,
		UDPIdleGrace:          1 * time.Second,
		ListenerRetryInterval: 80 * time.Millisecond,
		EventBuffer:           512,
		LoopbackBase:          c.base,
	})
	if err != nil {
		c.t.Fatalf("client.NewManager: %v", err)
	}
	c.t.Cleanup(func() { _ = m.Close() })
	return m
}

// reopen 关闭当前 Manager（真实退出）并重新打开同一数据目录（模拟客户端重启）。
// deviceName 传空表示沿用 c.name。
func (c *qaClient) reopen(deviceName string) {
	c.t.Helper()
	if err := c.mgr.Close(); err != nil {
		c.t.Fatalf("Manager.Close before reopen: %v", err)
	}
	if deviceName == "" {
		deviceName = c.name
	}
	c.mgr = c.openManager(deviceName)
}

func (c *qaClient) setupHost() {
	c.t.Helper()
	if _, err := c.mgr.AddHostServer(c.env.addr, c.env.hostKey); err != nil {
		c.t.Fatalf("AddHostServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	fp, err := c.mgr.ProbeHostFingerprint(ctx, c.env.addr)
	if err != nil {
		c.t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if fp != c.env.fp {
		c.t.Fatalf("probed fingerprint %s != env fingerprint %s", fp, c.env.fp)
	}
	if err := c.mgr.ConfirmHostFingerprint(c.env.addr, fp); err != nil {
		c.t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
}

func (c *qaClient) createNetwork(name string) client.NetworkStatus {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	st, err := c.mgr.CreateHostNetwork(ctx, c.env.addr, name)
	if err != nil {
		c.t.Fatalf("CreateHostNetwork(%q): %v", name, err)
	}
	return qaWaitOnline(c.t, c.mgr, st.NetworkID, 10*time.Second)
}

func (c *qaClient) importInvite(code string) client.NetworkStatus {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	st, err := c.mgr.ImportInvite(ctx, code, client.ImportOptions{})
	if err != nil {
		c.t.Fatalf("ImportInvite: %v", err)
	}
	return qaWaitOnline(c.t, c.mgr, st.NetworkID, 10*time.Second)
}

func (c *qaClient) close() {
	c.t.Helper()
	if err := c.mgr.Close(); err != nil {
		c.t.Fatalf("Manager.Close: %v", err)
	}
}

// qaCluster 是“房主已建好一个网络”的标准客户端场景。
type qaCluster struct {
	env  *qaEnv
	host *qaClient
	nid  string
}

func newQACluster(t *testing.T, name string) *qaCluster {
	t.Helper()
	env := newQAEnv(t, nil)
	return newQAClusterOnEnv(t, env, name)
}

func newQAClusterOnEnv(t *testing.T, env *qaEnv, name string) *qaCluster {
	t.Helper()
	host := newQAClient(t, env, newQAFP("qa/device", "host-"+name), "HostPC-QA")
	host.setupHost()
	hs := host.createNetwork(name)
	return &qaCluster{env: env, host: host, nid: hs.NetworkID}
}

func (c *qaCluster) hostInvite(ttl int64) client.InviteResult {
	c.host.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	inv, err := c.host.mgr.GenerateInvite(ctx, c.nid, ttl)
	if err != nil {
		c.host.t.Fatalf("GenerateInvite(%d): %v", ttl, err)
	}
	return inv
}

func (c *qaCluster) joinWith(t *testing.T, code, name string, fp *qaFP) (*qaClient, client.NetworkStatus) {
	t.Helper()
	cl := newQAClient(t, c.env, fp, name)
	st := cl.importInvite(code)
	qaWaitOnline(t, c.host.mgr, c.nid, 6*time.Second)
	// 跨客户端快照屏障：新成员由另一客户端加入；等房主自己的公开快照看到其在线后再返回。后续房主侧
	// SetMemberRole/KickMember 等 API 会按房主本地快照预检目标成员是否存在/当前角色，不能只靠新成员自己的状态。
	qaWaitMember(t, c.host.mgr, c.nid, st.MyMemberID, 6*time.Second, "host snapshot sees joined member online", func(m protocol.Member) bool {
		return m.Online
	})
	return cl, st
}

func (c *qaCluster) join(t *testing.T, name string, fp *qaFP) (*qaClient, client.NetworkStatus) {
	t.Helper()
	inv := c.hostInvite(client.TTL1DaySeconds)
	return c.joinWith(t, inv.Code, name, fp)
}

func (c *qaCluster) hostStatus() client.NetworkStatus {
	c.host.t.Helper()
	return qaStatus(c.host.t, c.host.mgr, c.nid)
}

// setRole 由 actor 修改成员角色；等待目标客户端与房主快照反映新角色。
func (c *qaCluster) setRole(t *testing.T, actor *qaClient, target *qaClient, mid string, role protocol.Role) {
	t.Helper()
	// 跨客户端预检屏障：SetMemberRole 按 actor 自己的快照预检目标成员存在性与当前角色（CanManageRole）。
	// actor 尚未应用目标成员加入/上次角色变更时，会本地 MEMBER_NOT_FOUND 或按旧角色误判；先等 actor 快照看到目标成员。
	qaWaitStatus(t, actor.mgr, c.nid, 5*time.Second, "actor snapshot sees target member before SetMemberRole", func(s client.NetworkStatus) bool {
		_, ok := qaMember(s, mid)
		return ok
	})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := actor.mgr.SetMemberRole(ctx, c.nid, mid, role); err != nil {
		t.Fatalf("SetMemberRole(%s -> %s by actor): %v", qaShort(mid), role, err)
	}
	if target != nil {
		qaWaitStatus(t, target.mgr, c.nid, 5*time.Second, "target role "+role.String(), func(s client.NetworkStatus) bool {
			return s.MyRole == role
		})
	}
	qaWaitStatus(t, c.host.mgr, c.nid, 5*time.Second, "host snapshot sees role "+role.String(), func(s client.NetworkStatus) bool {
		m, ok := s.FindMember(mid)
		return ok && m.Role == role
	})
}

// joinAs 让新成员加入并直接设置角色。
func (c *qaCluster) joinAs(t *testing.T, name string, fp *qaFP, role protocol.Role) (*qaClient, string) {
	t.Helper()
	cl, st := c.join(t, name, fp)
	mid := st.MyMemberID
	if role != protocol.RoleGuest {
		c.setRole(t, c.host, cl, mid, role)
	}
	return cl, mid
}

// ---------------------------------------------------------------------------
// 等待/查询辅助
// ---------------------------------------------------------------------------

func qaShort(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:8] + "…"
}

func qaWaitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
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

func qaWaitStatus(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string, cond func(client.NetworkStatus) bool) client.NetworkStatus {
	t.Helper()
	var last client.NetworkStatus
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok {
			last = st
			if cond(st) {
				return st
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (nid=%s state=%s role=%v terminal=%v code=%s msg=%q rev=%d)", what, qaShort(nid), last.State, last.MyRole, last.Terminal, last.ErrorCode, last.StatusMessage, last.Revision)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func qaWaitOnline(t *testing.T, m *client.Manager, nid string, timeout time.Duration) client.NetworkStatus {
	t.Helper()
	return qaWaitStatus(t, m, nid, timeout, "network online", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && s.HasSnapshot
	})
}

func qaStatus(t *testing.T, m *client.Manager, nid string) client.NetworkStatus {
	t.Helper()
	st, ok := m.Status(nid)
	if !ok {
		t.Fatalf("status not found for network %s", qaShort(nid))
	}
	return st
}

func qaMember(st client.NetworkStatus, mid string) (protocol.Member, bool) {
	for _, m := range st.Snapshot.Members {
		if m.MemberID.String() == mid {
			return m, true
		}
	}
	return protocol.Member{}, false
}

func qaTunnel(st client.NetworkStatus, sid string) (protocol.Tunnel, bool) {
	for _, tt := range st.Snapshot.Tunnels {
		if tt.ServiceID.String() == sid {
			return tt, true
		}
	}
	return protocol.Tunnel{}, false
}

// qaTunnelBrief 生成单条隧道的公开快照诊断（所有者、启停/在线、完整锁元数据、配额/访客保留），
// 仅供 qaWait* 超时失败信息使用，不参与任何通过/失败判定。
func qaTunnelBrief(tt protocol.Tunnel) string {
	lock := "nil"
	if tt.Lock != nil {
		actor := tt.Lock.ActorID.String()
		if tt.Lock.ActorID.IsZero() {
			actor = "zero"
		}
		lock = fmt.Sprintf("{level=%q actor_role=%v actor_id=%s}", tt.Lock.Level, tt.Lock.ActorRole, actor)
	}
	owner := tt.OwnerType
	if tt.OwnerType == protocol.OwnerTypeMember {
		owner += "/" + qaShort(tt.OwnerID.String())
	}
	return fmt.Sprintf("name=%q owner=%s enabled=%v online=%v lock=%s quota_disabled=%v guest_retained=%v", tt.Name, owner, tt.Enabled, tt.Online, lock, tt.QuotaDisabled, tt.GuestRetained)
}

func qaWaitMember(t *testing.T, m *client.Manager, nid, mid string, timeout time.Duration, what string, cond func(protocol.Member) bool) protocol.Member {
	t.Helper()
	var last protocol.Member
	var found bool
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok && st.HasSnapshot {
			if mm, ok := qaMember(st, mid); ok {
				last, found = mm, true
				if cond(mm) {
					return mm
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for member %s %s (found=%v role=%v online=%v nickname=%q device=%q)", qaShort(mid), what, found, last.Role, last.Online, last.Nickname, last.DeviceName)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func qaWaitTunnel(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration, what string, cond func(protocol.Tunnel) bool) protocol.Tunnel {
	t.Helper()
	var last protocol.Tunnel
	var found bool
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok && st.HasSnapshot {
			if tt, ok := qaTunnel(st, sid); ok {
				last, found = tt, true
				if cond(tt) {
					return tt
				}
			}
		}
		if time.Now().After(deadline) {
			detail := "not present in snapshot"
			if found {
				detail = qaTunnelBrief(last)
			}
			t.Fatalf("timed out waiting for tunnel %s %s (found=%v enabled=%v online=%v lock=%v quota=%v retained=%v; %s)", qaShort(sid), what, found, last.Enabled, last.Online, last.Lock != nil, last.QuotaDisabled, last.GuestRetained, detail)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func qaWaitTunnelOnline(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration) protocol.Tunnel {
	t.Helper()
	return qaWaitTunnel(t, m, nid, sid, timeout, "online", func(tt protocol.Tunnel) bool { return tt.Online })
}

// qaWaitTunnelAdminLock 等待 m 的公开快照中隧道 sid 已应用“管理员级锁”：Lock.Level=admin、ActorRole=admin、
// ActorID=actorMID，且锁不改 enabled（Enabled=true）、强制离线（Online=false）。
// 用作跨客户端锁断言前的同步屏障：若 actor 自己的快照尚未应用锁，SetTunnelEnabled(true) 会按旧快照
// t.Enabled==true 幂等返回 nil，UnlockTunnel 会按旧快照 t.Lock==nil 本地返回 TUNNEL_NOT_LOCKED，均不是服务端裁决。
func qaWaitTunnelAdminLock(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration, what, actorMID string) protocol.Tunnel {
	t.Helper()
	return qaWaitTunnel(t, m, nid, sid, timeout, what+" (want admin lock level=admin actor_role=admin actor_id="+qaShort(actorMID)+" enabled=true online=false)", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin && tt.Lock.ActorRole == protocol.RoleAdmin &&
			tt.Lock.ActorID.String() == actorMID && tt.Enabled && !tt.Online
	})
}

// qaWaitTunnelHostLock 等待 m 的公开快照中隧道 sid 已应用“房主级锁”：Lock.Level=host、ActorRole=host、
// ActorID 为零值（房主锁不记录成员 ID），且 Enabled=true、Online=false。用作所有者/其他管理员据此断言前的同步屏障。
func qaWaitTunnelHostLock(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration, what string) protocol.Tunnel {
	t.Helper()
	return qaWaitTunnel(t, m, nid, sid, timeout, what+" (want host lock level=host actor_role=host actor_id=zero enabled=true online=false)", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && tt.Lock.ActorRole == protocol.RoleHost &&
			tt.Lock.ActorID.IsZero() && tt.Enabled && !tt.Online
	})
}

// qaWaitTunnelUnlockedDisabled 等待 m 的公开快照中隧道 sid 已应用解锁且保持停用离线：Lock=nil、Enabled=false、
// Online=false。用于管理员/房主解锁后、所有者重新启用前的同步屏障：若快照仍是旧锁，SetTunnelEnabled(true)
// 会被本地预检以 TUNNEL_LOCKED 拒绝而到不了服务端（解锁不自动恢复 enabled）。
func qaWaitTunnelUnlockedDisabled(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration, what string) protocol.Tunnel {
	t.Helper()
	return qaWaitTunnel(t, m, nid, sid, timeout, what+" (want lock=nil enabled=false online=false)", func(tt protocol.Tunnel) bool {
		return tt.Lock == nil && !tt.Enabled && !tt.Online
	})
}

// qaWaitSnapshotView 等待客户端 m 自己的公开快照同时满足：在线/已连接/有快照；memberRoles 中每个成员均已出现且当前
// 角色符合（成员 ID → 期望角色）；tunnels 中每条隧道均已出现且满足 cond（cond 为 nil 仅要求存在）。
//
// 用作跨客户端操作前的同步屏障：LockTunnel/UnlockTunnel/SetTunnelEnabled/DeleteTunnel/UpdateTunnel/SetMemberRole/
// KickMember/GenerateInvite/ToggleAllTunnels 等公开 API 会按调用者自己的本地快照预检或幂等返回；其他客户端刚完成的
// 状态（隧道出现、角色变化、锁变化）若尚未经服务端广播应用到调用者快照，调用者会本地返回 TUNNEL_NOT_FOUND/
// MEMBER_NOT_FOUND/TUNNEL_NOT_LOCKED 等与预期不同的错误码，或把本应被拒绝的操作当作幂等 no-op。10ms 采样间隔，
// 超时输出该客户端公开状态与成员/隧道差异诊断；不改变任何断言或产品等待上限。
func qaWaitSnapshotView(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string, memberRoles map[string]protocol.Role, tunnels map[string]func(protocol.Tunnel) bool) client.NetworkStatus {
	t.Helper()
	var last client.NetworkStatus
	sawStatus := false
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok {
			last, sawStatus = st, true
			if st.State == client.StateOnline && st.Connected && st.HasSnapshot {
				ready := true
				for mid, role := range memberRoles {
					mm, ok := qaMember(st, mid)
					if !ok || mm.Role != role {
						ready = false
					}
				}
				if ready {
					for sid, cond := range tunnels {
						tt, ok := qaTunnel(st, sid)
						if !ok || (cond != nil && !cond(tt)) {
							ready = false
						}
					}
				}
				if ready {
					return st
				}
			}
		}
		if time.Now().After(deadline) {
			parts := make([]string, 0, 2+len(memberRoles)+len(tunnels))
			if !sawStatus {
				parts = append(parts, "status missing")
			} else {
				parts = append(parts, fmt.Sprintf("state=%s connected=%v hasSnapshot=%v hostOnline=%v rev=%d", last.State, last.Connected, last.HasSnapshot, last.HostOnline, last.Revision))
			}
			mids := make([]string, 0, len(memberRoles))
			for mid := range memberRoles {
				mids = append(mids, mid)
			}
			sort.Strings(mids)
			for _, mid := range mids {
				mm, ok := qaMember(last, mid)
				parts = append(parts, fmt.Sprintf("member[%s] found=%v role=%v want_role=%v", qaShort(mid), ok, mm.Role, memberRoles[mid]))
			}
			sids := make([]string, 0, len(tunnels))
			for sid := range tunnels {
				sids = append(sids, sid)
			}
			sort.Strings(sids)
			for _, sid := range sids {
				tt, ok := qaTunnel(last, sid)
				if !ok {
					parts = append(parts, fmt.Sprintf("tunnel[%s] missing", qaShort(sid)))
					continue
				}
				parts = append(parts, "tunnel["+qaShort(sid)+"] "+qaTunnelBrief(tt))
			}
			t.Fatalf("timed out waiting for %s (nid=%s): %s", what, qaShort(nid), strings.Join(parts, "; "))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// qaWaitTunnelsReady 是 UDP/重启回显前的数据面就绪屏障（v0.2.4 与 client 包 waitTunnelsReady 同步点对齐）：
// 等待 m 的公开快照同时满足：在线/已连接/有快照、当前无回环监听失败（ListenErrors 为空），且 sids 指定的
// 全部隧道都存在、Enabled 且 Online。只等某一条（或仅 TCP）隧道 online 不足以证明请求者所需的所有隧道
// （尤其同一所有者的 UDP 隧道）都已进入快照并完成 relay.syncNetwork 的监听对账；监听绑定失败只体现在
// ListenErrors 并由 sweepLoop 周期重试。本函数不改变任何回显超时（udpEchoVia 仍为 8s/350ms/60ms），
// 超时 t.Fatalf 并输出完整公开状态诊断（不固定 sleep，10ms 仅为采样间隔）。
func qaWaitTunnelsReady(t *testing.T, m *client.Manager, nid string, timeout time.Duration, what string, sids ...string) client.NetworkStatus {
	t.Helper()
	var last client.NetworkStatus
	sawStatus := false
	deadline := time.Now().Add(timeout)
	for {
		if st, ok := m.Status(nid); ok {
			last, sawStatus = st, true
			if st.State == client.StateOnline && st.Connected && st.HasSnapshot && len(st.ListenErrors) == 0 {
				allReady := len(sids) > 0
				for _, sid := range sids {
					if tt, ok := qaTunnel(st, sid); !ok || !tt.Enabled || !tt.Online {
						allReady = false
					}
				}
				if allReady {
					return st
				}
			}
		}
		if time.Now().After(deadline) {
			if !sawStatus {
				t.Fatalf("timed out waiting for %s: network %s has no public status", what, qaShort(nid))
			}
			t.Fatalf("timed out waiting for %s: %s", what, qaTunnelStatusText(last, sids))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// qaTunnelStatusText 生成只读公开状态诊断（不改变任何判断）。
func qaTunnelStatusText(st client.NetworkStatus, sids []string) string {
	flags := make([]string, 0, len(sids))
	for _, sid := range sids {
		tt, ok := qaTunnel(st, sid)
		flags = append(flags, fmt.Sprintf("[%s found=%v name=%q enabled=%v online=%v lock=%v quotaDisabled=%v retained=%v]",
			qaShort(sid), ok, tt.Name, tt.Enabled, tt.Online, tt.Lock != nil, tt.QuotaDisabled, tt.GuestRetained))
	}
	return fmt.Sprintf("state=%s connected=%v hasSnapshot=%v hostOnline=%v rev=%d listen_errors=%v relay_errors=%v tunnels=%v",
		st.State, st.Connected, st.HasSnapshot, st.HostOnline, st.Revision, st.ListenErrors, st.RelayErrors, flags)
}

// qaTunnelDiag 返回供 udpEchoVia 等超时失败时追加诊断的闭包（只在最终失败路径采样，成功路径零开销）。
func qaTunnelDiag(m *client.Manager, nid string, sids ...string) func() string {
	return func() string {
		st, ok := m.Status(nid)
		if !ok {
			return fmt.Sprintf("network %s has no public status", qaShort(nid))
		}
		return qaTunnelStatusText(st, sids)
	}
}

func qaWaitTunnelGone(t *testing.T, m *client.Manager, nid, sid string, timeout time.Duration) {
	t.Helper()
	qaWaitFor(t, timeout, "tunnel "+qaShort(sid)+" removed from snapshot", func() bool {
		st, ok := m.Status(nid)
		if !ok {
			return false
		}
		_, found := qaTunnel(st, sid)
		return !found
	})
}

func qaClientErr(t *testing.T, err error) *client.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("want error, got nil")
	}
	var ce *client.Error
	if !errors.As(err, &ce) {
		t.Fatalf("want *client.Error, got %T: %v", err, err)
	}
	return ce
}

func qaExpectErrCode(t *testing.T, err error, wantCode string) *client.Error {
	t.Helper()
	ce := qaClientErr(t, err)
	if ce.Code != wantCode {
		t.Fatalf("error code = %q (%s), want %q", ce.Code, ce.Message, wantCode)
	}
	return ce
}

func qaCtx(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

// qaOpCtx 为单次公开 API 操作返回一个“从此调用时刻开始计时”的新鲜超时上下文（单一操作上限 10s）。
// 长测试不应在测试开头创建一个共享 deadline 并沿用到末尾：那样在 -race/高负载慢机上，末尾操作可能仅因
// 测试总耗时逼近该 deadline 而以 context deadline exceeded 假失败（与产品行为无关）。每次操作独立计时，
// 单次操作超时仍是 10s，不放大产品等待上限。
func qaOpCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// qaNextEvent 从事件通道等待满足条件的事件（超时失败）。
func qaNextEvent(t *testing.T, ch <-chan client.Event, d time.Duration, what string, cond func(client.Event) bool) client.Event {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case ev := <-ch:
			if cond(ev) {
				return ev
			}
		case <-deadline:
			t.Fatalf("timed out waiting for event: %s", what)
		}
	}
}

// qaSync 串行化快照/邀请视图应用与操作发起（避免旧测试中同秒竞争导致的抖动）。
var qaOpMu sync.Mutex

func qaWithOp[T any](fn func() (T, error)) (T, error) {
	qaOpMu.Lock()
	defer qaOpMu.Unlock()
	return fn()
}

// ---------------------------------------------------------------------------
// 原始协议客户端（独立实现，仅使用 pkg/protocol 公开 API；绕过 client 的预检）
// ---------------------------------------------------------------------------

type rawClient struct {
	t       *testing.T
	env     *qaEnv
	conn    *quic.Conn
	ctrl    *quic.Stream
	fw      *protocol.FrameWriter
	writeMu sync.Mutex
	nextID  atomic.Uint64

	mu        sync.Mutex
	pending   map[uint64]chan *protocol.Response
	events    chan protocol.Frame
	rawFrames []byte
	done      chan struct{}
	readErr   error
	lastNonce protocol.Nonce
}

func (e *qaEnv) dialRaw(t *testing.T) *rawClient {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(e.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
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

func (e *qaEnv) newRawClient(t *testing.T, conn *quic.Conn, ctrl *quic.Stream) *rawClient {
	t.Helper()
	c := &rawClient{
		t: t, env: e, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl),
		pending: make(map[uint64]chan *protocol.Response),
		events:  make(chan protocol.Frame, 1024),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	t.Cleanup(func() { _ = conn.CloseWithError(0, "qa test finished") })
	return c
}

// dialRawHello 拨号并发送 HELLO（尚未认证）。
func (e *qaEnv) dialRawHello(t *testing.T) *rawClient {
	t.Helper()
	c := e.dialRaw(t)
	c.hello()
	return c
}

// expectJoinErr 用独立的新连接（HELLO → MEMBER_JOIN）断言加入失败的错误码。
func expectJoinErr(t *testing.T, env *qaEnv, req *protocol.MemberJoinRequest, want string) *protocol.APIError {
	t.Helper()
	c := env.dialRawHello(t)
	return callErrAPI(t, c, protocol.TypeMemberJoin, req, want)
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
		c.mu.Lock()
		if len(c.rawFrames) < 8<<20 {
			c.rawFrames = append(c.rawFrames, f.Payload...)
			c.rawFrames = append(c.rawFrames, '\n')
		}
		c.mu.Unlock()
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

// inboundRaw 返回服务端发来的全部控制帧原始载荷（用于断言响应/事件不含明文密钥等）。
func (c *rawClient) inboundRaw() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.rawFrames)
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
	case <-time.After(8 * time.Second):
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

func (c *rawClient) expectClosed(want protocol.ConnErrorCode, timeout time.Duration) {
	c.t.Helper()
	expectQuicConnClosed(c.t, c.conn, want, timeout)
}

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

// waitEvent 等待指定类型的事件（其它事件丢弃）。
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

// drainEvents 丢弃已排队事件（避免旧事件干扰后续断言）。
func (c *rawClient) drainEvents() {
	for {
		select {
		case <-c.events:
		default:
			return
		}
	}
}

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
	// 原始协议驱动独立于 client 包，自报当前 CLI/客户端核心版本（v0.2.6/v0.2.7：2.0.6；协议仍 gamelink/2）。
	sh := callOK[protocol.ServerHelloData](c.t, c, protocol.TypeHello, &protocol.HelloRequest{Protocol: protocol.ProtocolVersion, ClientName: "gamelink-qa-raw", ClientVersion: "2.0.6", Platform: "test"})
	if sh.Protocol != protocol.ProtocolVersion {
		c.t.Fatalf("SERVER_HELLO.protocol = %d, want %d", sh.Protocol, protocol.ProtocolVersion)
	}
	c.lastNonce = sh.Nonce
	return sh
}

func (c *rawClient) hostLogin(env *qaEnv) protocol.HostAuthData {
	c.t.Helper()
	sh := c.hello()
	return callOK[protocol.HostAuthData](c.t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, sh.Nonce)})
}

func qaNewNetworkID(t *testing.T) protocol.NetworkID {
	t.Helper()
	id, err := protocol.NewNetworkID()
	if err != nil {
		t.Fatalf("NewNetworkID: %v", err)
	}
	return id
}

func qaNewInviteKey(t *testing.T) protocol.InviteKey {
	t.Helper()
	key, err := protocol.NewInviteKey()
	if err != nil {
		t.Fatalf("NewInviteKey: %v", err)
	}
	return key
}

func qaNewDeviceSeed(t *testing.T) protocol.DeviceSeed {
	t.Helper()
	seed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatalf("GenerateDeviceSeed: %v", err)
	}
	return seed
}

func qaNewServiceID(t *testing.T) protocol.ServiceID {
	t.Helper()
	sid, err := protocol.NewServiceID()
	if err != nil {
		t.Fatalf("NewServiceID: %v", err)
	}
	return sid
}

func qaFPHash(label string) protocol.DeviceFingerprintHash {
	return protocol.HashDeviceFingerprint("qa/synthetic-device", label)
}

// rawMember 是原始协议成员（独立设备种子/合成指纹）。
type rawMember struct {
	fx    *rawFixture
	c     *rawClient
	seed  protocol.DeviceSeed
	fp    protocol.DeviceFingerprintHash
	mid   protocol.MemberID
	role  protocol.Role
	label string
	name  string
}

type rawFixture struct {
	env  *qaEnv
	host *rawClient
	nid  protocol.NetworkID
}

func newRawFixture(t *testing.T, env *qaEnv, netName string) *rawFixture {
	t.Helper()
	nid := qaNewNetworkID(t)
	host := env.dialRaw(t)
	host.hostLogin(env)
	callOK[protocol.NetworkData](t, host, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nid, Name: netName, DeviceName: "RawHostPC"})
	return &rawFixture{env: env, host: host, nid: nid}
}

// newHostConn 新建一个房主原始连接并登录（用于房主重连/接管/第二网络场景）。
func (f *rawFixture) newHostConn(t *testing.T) *rawClient {
	t.Helper()
	c := f.env.dialRaw(t)
	c.hostLogin(f.env)
	return c
}

func (f *rawFixture) hostOpen(t *testing.T, c *rawClient, deviceName, nickname string) protocol.NetworkState {
	t.Helper()
	return callOK[protocol.NetworkData](t, c, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: f.nid, DeviceName: deviceName, Nickname: nickname}).Network
}

func (f *rawFixture) hostProfile(t *testing.T, nickname string) protocol.NetworkState {
	t.Helper()
	return callOK[protocol.NetworkData](t, f.host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: nickname}).Network
}

// createInvite 由房主创建/替换自己的邀请码。
func (f *rawFixture) createInvite(t *testing.T, ttl int64) (protocol.InviteKey, protocol.InviteRecord) {
	t.Helper()
	return f.createInviteBy(t, f.host, ttl)
}

func (f *rawFixture) createInviteBy(t *testing.T, c *rawClient, ttl int64) (protocol.InviteKey, protocol.InviteRecord) {
	t.Helper()
	key := qaNewInviteKey(t)
	data := callOK[protocol.InviteData](t, c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: f.nid, KeyHash: key.Hash(), TTLSeconds: ttl})
	return key, data.Invite
}

// joinRaw 用邀请密钥加入一个原始成员（始终成为访客）。
func (f *rawFixture) joinRaw(t *testing.T, key protocol.InviteKey, label, deviceName, nickname string) *rawMember {
	t.Helper()
	c := f.env.dialRaw(t)
	seed := qaNewDeviceSeed(t)
	fp := qaFPHash(label)
	c.hello()
	data := callOK[protocol.MemberAuthData](t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: f.nid, InviteKey: key, DevicePublicKey: seed.PublicKey(), FingerprintHash: fp, DeviceName: deviceName, Nickname: nickname,
	})
	if data.Role != protocol.RoleGuest {
		t.Fatalf("MEMBER_JOIN role = %v, want guest", data.Role)
	}
	return &rawMember{fx: f, c: c, seed: seed, fp: fp, mid: data.MemberID, role: data.Role, label: label, name: deviceName}
}

// join 用新邀请密钥加入并按 role 调整角色（房主原始连接执行 MEMBER_SET_ROLE）。
func (f *rawFixture) join(t *testing.T, label string, role protocol.Role) *rawMember {
	t.Helper()
	key, _ := f.createInvite(t, 86400)
	m := f.joinRaw(t, key, label, "PC-"+label, "")
	if role != protocol.RoleGuest {
		f.setRole(t, m, role)
	}
	return m
}

// setRole 由房主连接修改成员角色（同角色为 no-op）。
func (f *rawFixture) setRole(t *testing.T, m *rawMember, role protocol.Role) {
	t.Helper()
	callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberSetRole, &protocol.MemberSetRoleRequest{NetworkID: f.nid, MemberID: m.mid, Role: role})
	m.role = role
}

// resume 用同一成员种子/指纹恢复会话（新连接）；返回原响应供断言错误。
func (m *rawMember) resume(t *testing.T) (*rawClient, *protocol.Response, error) {
	t.Helper()
	c := m.fx.env.dialRaw(t)
	sh := c.hello()
	sig := protocol.SignMemberResume(m.seed.PrivateKey(), sh.Nonce, m.fx.nid, m.mid)
	resp, err := c.call(protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: m.fx.nid, MemberID: m.mid, FingerprintHash: m.fp, Signature: sig})
	return c, resp, err
}

// memberConn 用同一成员身份恢复一个新连接（房主离线/服务端重启后恢复场景）。
func (m *rawMember) memberConn(t *testing.T) *rawClient {
	t.Helper()
	c, resp, err := m.resume(t)
	if err != nil {
		t.Fatalf("MEMBER_RESUME call: %v", err)
	}
	if !resp.OK {
		t.Fatalf("MEMBER_RESUME failed: %+v", resp.Error)
	}
	return c
}

func rawCreateTunnel(t *testing.T, c *rawClient, nid protocol.NetworkID, sid protocol.ServiceID, name, protoName string, localPort, externalPort int) protocol.NetworkState {
	t.Helper()
	return callOK[protocol.NetworkData](t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid, ServiceID: sid, Name: name, Protocol: protoName, LocalPort: localPort, ExternalPort: externalPort}).Network
}

func rawSetEnabled(t *testing.T, c *rawClient, nid protocol.NetworkID, sid protocol.ServiceID, enabled bool) protocol.NetworkState {
	t.Helper()
	return callOK[protocol.NetworkData](t, c, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: nid, ServiceID: sid, Enabled: enabled}).Network
}

func rawGet(t *testing.T, c *rawClient, nid protocol.NetworkID) protocol.NetworkState {
	t.Helper()
	return callOK[protocol.NetworkData](t, c, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid}).Network
}

func rawFindTunnel(st protocol.NetworkState, sid protocol.ServiceID) (protocol.Tunnel, bool) {
	for _, tt := range st.Tunnels {
		if tt.ServiceID == sid {
			return tt, true
		}
	}
	return protocol.Tunnel{}, false
}

func rawFindMember(st protocol.NetworkState, mid protocol.MemberID) (protocol.Member, bool) {
	for _, mm := range st.Members {
		if mm.MemberID == mid {
			return mm, true
		}
	}
	return protocol.Member{}, false
}

func rawTunnelMust(t *testing.T, st protocol.NetworkState, sid protocol.ServiceID) protocol.Tunnel {
	t.Helper()
	tt, ok := rawFindTunnel(st, sid)
	if !ok {
		t.Fatalf("tunnel %s not present in snapshot", qaShort(sid.String()))
	}
	return tt
}

// ---- 原始中继流辅助 ----

// openRelayStream 打开一条中继流并写入 STREAM_HELLO 前导帧。
func (c *rawClient) openRelayStream(t *testing.T, nid protocol.NetworkID, sid protocol.ServiceID, protoName string) *quic.Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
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
	_ = st.SetReadDeadline(time.Now().Add(5 * time.Second))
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

// acceptRelayStream 在连接上接受服务端发起的中继流并校验 STREAM_HELLO 前导。
func (c *rawClient) acceptRelayStream(t *testing.T, timeout time.Duration) (*quic.Stream, protocol.StreamHello) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream: %v", err)
	}
	_ = st.SetReadDeadline(time.Now().Add(3 * time.Second))
	f, err := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if err != nil {
		t.Fatalf("read STREAM_HELLO: %v", err)
	}
	_ = st.SetReadDeadline(time.Time{})
	if f.Type != protocol.TypeStreamHello {
		t.Fatalf("stream preamble type = %s, want STREAM_HELLO", f.Type)
	}
	var h protocol.StreamHello
	if err := json.Unmarshal(f.Payload, &h); err != nil {
		t.Fatalf("decode STREAM_HELLO: %v", err)
	}
	return st, h
}

// expectNoRelayStream 断言在给定时间内连接没有收到新的服务端发起流。
func (c *rawClient) expectNoRelayStream(t *testing.T, wait time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err == nil {
		_ = st.Close()
		t.Fatalf("unexpectedly received a relay stream")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("AcceptStream unexpected error: %v", err)
	}
}

// ---- 原始 UDP 数据报辅助 ----

func qaDatagram(conn *quic.Conn, nid protocol.NetworkID, sid protocol.ServiceID, flowID, msgID uint32, payload []byte) error {
	chunks, err := protocol.FragmentUDP(protocol.DatagramHeader{Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP, FlowID: flowID, MsgID: msgID, FragIndex: 0, FragCount: 1, ServiceID: sid, NetworkID: nid}, payload, protocol.MaxRelayDatagramSize)
	if err != nil {
		return err
	}
	for _, pkt := range chunks {
		if err := conn.SendDatagram(pkt); err != nil {
			return err
		}
	}
	return nil
}

func qaReceiveDatagram(conn *quic.Conn, timeout time.Duration) (protocol.DatagramHeader, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	pkt, err := conn.ReceiveDatagram(ctx)
	if err != nil {
		return protocol.DatagramHeader{}, nil, err
	}
	return protocol.DecodeDatagram(pkt)
}

// ---------------------------------------------------------------------------
// 回显/标签模拟游戏服务（所有者本机 127.0.0.1 上的真实 TCP/UDP 目标）
// ---------------------------------------------------------------------------

type qaTCPEcho struct {
	port  int
	hits  atomic.Int64
	bytes atomic.Int64
}

// startQATCPEcho 在 127.0.0.1 启动回显服务：连接建立后先发送 banner+"\n"（可空），随后回显全部字节。
func startQATCPEcho(t *testing.T, banner string) *qaTCPEcho {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp echo: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	e := &qaTCPEcho{port: ln.Addr().(*net.TCPAddr).Port}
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

type qaUDPEcho struct {
	port  int
	hits  atomic.Int64
	bytes atomic.Int64
}

// startQAUDPEcho 在 127.0.0.1 启动 UDP 回显服务：回包 = prefix + 请求载荷。
func startQAUDPEcho(t *testing.T, prefix string) *qaUDPEcho {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp echo: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	e := &qaUDPEcho{port: pc.LocalAddr().(*net.UDPAddr).Port}
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			e.hits.Add(1)
			e.bytes.Add(int64(n))
			reply := append([]byte(prefix), buf[:n]...)
			_, _ = pc.WriteTo(reply, addr)
		}
	}()
	return e
}

// freeTCPPort 返回一个当前空闲的 127.0.0.1 TCP 端口（取自非临时夹具范围 20000–29999，LN-R023-02），
// 并保证它与同一测试作用域内此前由夹具分配（freeTCPPort/freeUDPPort/freeUDPPortNotIn/reserveUDPAddr）
// 过的任何端口都不相同。端口不长期占位：探测套接字关闭后才返回；重复与重试语义由 qaTestPorts 统一保证，
// 因此形如 `a, b, c := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)` 的连续调用也不会重名。
func freeTCPPort(t *testing.T) int {
	t.Helper()
	p, err := qaTestPorts.alloc(t, qaPortTCP, nil, "freeTCPPort")
	if err != nil {
		t.Fatalf("free tcp port: %v", err)
	}
	return p
}

// freeUDPPort 返回一个当前空闲的 127.0.0.1 UDP 端口，与同一测试作用域内此前分配过的全部端口
// （TCP 与 UDP 合并计数）互不相同；语义与 freeTCPPort 一致。
func freeUDPPort(t *testing.T) int {
	t.Helper()
	p, err := qaTestPorts.alloc(t, qaPortUDP, nil, "freeUDPPort")
	if err != nil {
		t.Fatalf("free udp port: %v", err)
	}
	return p
}

// freeUDPPortNotIn 返回一个当前空闲的 127.0.0.1 UDP 端口：它既不在 used 中，也不与同一测试作用域
// 内此前分配过的任何端口重复。used 中的合法端口同时登记为已占用，后续分配不会再返回它们。
func freeUDPPortNotIn(t *testing.T, used ...int) int {
	t.Helper()
	p, err := qaTestPorts.alloc(t, qaPortUDP, used, "freeUDPPortNotIn")
	if err != nil {
		t.Fatalf("could not allocate a distinct free UDP port: %v", err)
	}
	return p
}

// tcpRoundTrip 在已建立连接上写入 payload 并读回等长字节（写/读并发，支持大载荷）。
func tcpRoundTrip(t *testing.T, c net.Conn, payload []byte, d time.Duration) []byte {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(d))
	werr := make(chan error, 1)
	go func() {
		_, err := c.Write(payload)
		werr <- err
	}()
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("tcp read %d bytes: %v", len(payload), err)
	}
	if err := <-werr; err != nil {
		t.Fatalf("tcp write %d bytes: %v", len(payload), err)
	}
	_ = c.SetDeadline(time.Time{})
	return buf
}

// tcpEchoVia 通过 addr 建立连接并回显校验 payload（重试等待回环映射就绪）。
func tcpEchoVia(t *testing.T, addr string, payload []byte) {
	t.Helper()
	var conn net.Conn
	qaWaitFor(t, 6*time.Second, "tcp dial "+addr, func() bool {
		c, err := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	defer conn.Close()
	got := tcpRoundTrip(t, conn, payload, 6*time.Second)
	if !bytes.Equal(got, payload) {
		t.Fatalf("tcp echo via %s mismatch (%d bytes back vs %d sent)", addr, len(got), len(payload))
	}
}

// tcpEchoTaggedVia 通过 addr 建立连接：校验服务端 banner（若期望），再回显 payload，并返回 banner。
func tcpEchoTaggedVia(t *testing.T, addr, wantBanner string, payload []byte) {
	t.Helper()
	var conn net.Conn
	qaWaitFor(t, 6*time.Second, "tcp dial "+addr, func() bool {
		c, err := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	defer conn.Close()
	if wantBanner != "" {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		line := make([]byte, 0, len(wantBanner))
		one := make([]byte, 1)
		for {
			n, err := conn.Read(one)
			if n > 0 {
				if one[0] == '\n' {
					break
				}
				line = append(line, one[0])
			}
			if err != nil {
				t.Fatalf("read banner via %s: %v (got %q)", addr, err, string(line))
			}
		}
		if strings.TrimRight(string(line), "\r") != wantBanner {
			t.Fatalf("banner via %s = %q, want %q", addr, string(line), wantBanner)
		}
		_ = conn.SetReadDeadline(time.Time{})
	}
	got := tcpRoundTrip(t, conn, payload, 6*time.Second)
	if !bytes.Equal(got, payload) {
		t.Fatalf("tcp echo via %s mismatch", addr)
	}
}

// qaDialTCPReady 在超时内重试拨号 addr（每次 200ms 时限、10ms 采样间隔），返回首个成功连接；失败 t.Fatalf。
// 用于请求者公开快照显示隧道 Online 之后、relay.syncNetwork 完成回环监听绑定之前的窗口：Status 快照应用先于
// syncNetwork 绑定（ListenErrors 此时仍为空），单次 Dial 可能撞上尚未绑定的端口而失败；测试不能把这次瞬时失败
// 当作“无需发起请求”而跳过后续的 RelayErrors / 负向数据面断言。本 helper 只等待映射就绪，不放宽任何后续断言或期限。
func qaDialTCPReady(t *testing.T, timeout time.Duration, addr string) net.Conn {
	t.Helper()
	var conn net.Conn
	qaWaitFor(t, timeout, "tcp dial "+addr+" (requester loopback mapping ready)", func() bool {
		c, err := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	return conn
}

// tcpExpectNoListener 断言 addr 在一段稳定观察期内不可连接（映射未建立或已撤销）。
func tcpExpectNoListener(t *testing.T, addr string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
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

// udpEchoVia 通过 addr 发送 UDP 载荷并等待期望回复（带重试：等待回环监听/UDP flow 建立）。
// 超时预算保持 8s、每轮读超时 350ms、间隔 60ms 不变；可选 diag 仅在最终超时失败时采样并追加到错误信息，
// 用于区分“快照/监听未就绪”与“传输丢包”，不影响成功路径与通过条件。
func udpEchoVia(t *testing.T, addr string, payload []byte, wantReply []byte, diag ...func() string) {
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
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		attempts++
		if _, werr := conn.Write(payload); werr != nil {
			t.Fatalf("udp echo via %s write: %v", addr, werr)
		}
		_ = conn.SetReadDeadline(time.Now().Add(350 * time.Millisecond))
		n, rerr := conn.Read(buf)
		if rerr == nil {
			if bytes.Equal(buf[:n], wantReply) {
				return
			}
			t.Fatalf("udp reply via %s = %q, want %q", addr, buf[:n], wantReply)
		}
		time.Sleep(60 * time.Millisecond)
	}
	msg := fmt.Sprintf("udp echo via %s timed out (payload %d bytes, attempts=%d)", addr, len(payload), attempts)
	for _, d := range diag {
		if d != nil {
			msg += "; diagnostics: " + d()
		}
	}
	t.Fatalf("%s", msg)
}

// udpExpectNoReply 断言 addr 不返回任何 UDP 回复（无可用路由/所有者离线/隧道不可路由）。
func udpExpectNoReply(t *testing.T, addr string, payload []byte, wait time.Duration) {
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
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		_, _ = conn.Write(payload)
		_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		buf := make([]byte, 2048)
		if n, rerr := conn.Read(buf); rerr == nil {
			t.Fatalf("unexpected udp reply via %s: %q", addr, buf[:n])
		}
	}
}

// loopbackAddr 返回客户端自己的回环映射地址 "<LoopbackIP>:<externalPort>"。
func loopbackAddr(t *testing.T, m *client.Manager, nid string, externalPort int) string {
	t.Helper()
	st := qaStatus(t, m, nid)
	if st.LoopbackIP == "" {
		t.Fatalf("network %s has empty LoopbackIP", qaShort(nid))
	}
	return net.JoinHostPort(st.LoopbackIP, fmt.Sprintf("%d", externalPort))
}

// decodeInvite 用 pkg/invite 解码邀请码。
func decodeInvite(t *testing.T, code string) invite.Invite {
	t.Helper()
	inv, err := invite.Decode(code)
	if err != nil {
		t.Fatalf("invite.Decode: %v", err)
	}
	return inv
}

// ---------------------------------------------------------------------------
// 服务端状态文件辅助
// ---------------------------------------------------------------------------

func qaServerState(t *testing.T, env *qaEnv) config.ServerState {
	t.Helper()
	st, err := config.LoadServerState(env.stateFilePath())
	if err != nil {
		t.Fatalf("LoadServerState: %v", err)
	}
	return *st
}

func qaSavedNetwork(t *testing.T, st config.ServerState, nid protocol.NetworkID) config.PersistedNetwork {
	t.Helper()
	for _, n := range st.Networks {
		if n.NetworkID == nid {
			return n
		}
	}
	t.Fatalf("network %s not found in persisted state", qaShort(nid.String()))
	return config.PersistedNetwork{}
}

// errorsIs 是 errors.Is 的薄封装，便于断言哨兵错误。
func errorsIs(err, target error) bool { return errors.Is(err, target) }
