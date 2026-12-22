package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
)

// ---------------------------------------------------------------------------
// 客户端核心（client.Manager）测试驱动：仅使用导出 API
// ---------------------------------------------------------------------------

// qaClientOptions 返回测试用客户端选项（短超时、短重连退避、独立数据目录）。
func qaClientOptions(dataDir string) client.Options {
	return client.Options{
		DataDir:           dataDir,
		ConnectTimeout:    5 * time.Second,
		RequestTimeout:    5 * time.Second,
		ReconnectMinDelay: 40 * time.Millisecond,
		ReconnectMaxDelay: 300 * time.Millisecond,
		UDPIdleGrace:      4 * time.Second,
		EventBuffer:       512,
	}
}

// openManager 在 dataDir 上打开客户端核心（t.Cleanup 自动关闭）。
func openManager(t *testing.T, dataDir string) *client.Manager {
	t.Helper()
	m, err := client.NewManager(qaClientOptions(dataDir))
	if err != nil {
		t.Fatalf("client.NewManager(%s): %v", dataDir, err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

// newHostManager 为单个测试创建独立数据目录的房主 Manager。
func newHostManager(t *testing.T) *client.Manager {
	t.Helper()
	return openManager(t, filepath.Join(t.TempDir(), "host"))
}

// newMemberManager 为单个测试创建独立数据目录的成员 Manager。
func newMemberManager(t *testing.T) *client.Manager {
	t.Helper()
	return openManager(t, filepath.Join(t.TempDir(), "member"))
}

// ctxQA 返回带超时的 context。
func ctxQA(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

// connectHost 在已创建的 Manager 上登记服务器、完成 TOFU 指纹确认、创建并连接房主网络。
func connectHost(t *testing.T, m *client.Manager, addr, hostKey, networkName string) config.NetworkProfile {
	t.Helper()
	ctx := ctxQA(t, 20*time.Second)
	if _, err := m.AddHostServer(addr, hostKey); err != nil {
		t.Fatalf("AddHostServer: %v", err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, addr)
	if err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if err := m.ConfirmHostFingerprint(addr, fp); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	np, err := m.CreateHostNetwork(addr, networkName)
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	if err := m.ConnectNetwork(ctx, np.NetworkID.String()); err != nil {
		t.Fatalf("ConnectNetwork(host): %v", err)
	}
	return np
}

// hostActor 是一个已连接的真实房主客户端。
type hostActor struct {
	t    *testing.T
	m    *client.Manager
	net  config.NetworkProfile
	nid  string
	dir  string
	addr string
	key  string
}

// newHost 在独立数据目录创建并连接房主客户端。
func newHost(t *testing.T, env *relayEnv, name string) *hostActor {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "host")
	m := openManager(t, dir)
	np := connectHost(t, m, env.addr, env.hostKey, name)
	return &hostActor{t: t, m: m, net: np, nid: np.NetworkID.String(), dir: dir, addr: env.addr, key: env.hostKey}
}

// setService 在房主网络登记一个服务声明。
func (h *hostActor) setService(svc client.ServiceInput) config.ServiceProfile {
	h.t.Helper()
	sp, err := h.m.SetService(h.nid, svc)
	if err != nil {
		h.t.Fatalf("SetService(%+v): %v", svc, err)
	}
	return sp
}

// invite 生成新邀请码（ttl<=0 表示长期有效）。
func (h *hostActor) invite(ttl time.Duration) client.InviteResult {
	h.t.Helper()
	inv, err := h.m.GenerateInvite(h.nid, ttl)
	if err != nil {
		h.t.Fatalf("GenerateInvite(%v): %v", ttl, err)
	}
	return inv
}

// memberActor 是一个已导入邀请码并加入的真实成员客户端。
type memberActor struct {
	t   *testing.T
	m   *client.Manager
	net config.NetworkProfile
	nid string
}

// importMember 在已创建的成员 Manager 上导入邀请码。
func importMember(t *testing.T, m *client.Manager, code, deviceName string) config.NetworkProfile {
	t.Helper()
	ctx := ctxQA(t, 20*time.Second)
	np, err := m.ImportInvite(ctx, code, client.ImportOptions{DeviceName: deviceName})
	if err != nil {
		t.Fatalf("ImportInvite(%s): %v", deviceName, err)
	}
	return np
}

// newMember 在独立数据目录（模拟另一台设备）创建成员客户端并导入邀请码（分配 127.77.0.1）。
func newMember(t *testing.T, code, deviceName string) *memberActor {
	t.Helper()
	m := newMemberManager(t)
	np := importMember(t, m, code, deviceName)
	return &memberActor{t: t, m: m, net: np, nid: np.NetworkID.String()}
}

// newMemberAtSlot 在同一台测试机上模拟“第 slot 台成员设备”：先用 slot-1 个离线的占位房主网络
// 占用 127.77.0.1..0.(slot-1)，使该成员网络分配到 127.77.0.<slot>，从而多个成员 Manager 可以在
// 同机同时监听相同的对外端口而互不冲突（真实环境中各设备各自拥有独立的 127.77.0.1）。
func newMemberAtSlot(t *testing.T, env *relayEnv, slot int, code, deviceName string) *memberActor {
	t.Helper()
	if slot < 1 || slot > 254 {
		t.Fatalf("invalid simulated device slot %d", slot)
	}
	m := newMemberManager(t)
	ctx := ctxQA(t, 20*time.Second)
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("slot %d: AddHostServer: %v", slot, err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil {
		t.Fatalf("slot %d: ProbeHostFingerprint: %v", slot, err)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatalf("slot %d: ConfirmHostFingerprint: %v", slot, err)
	}
	for i := 1; i < slot; i++ {
		// 仅创建本地离线档案（不启动会话、不监听任何端口），用于占用回环地址。
		if _, err := m.CreateHostNetwork(env.addr, fmt.Sprintf("reserved-loopback-%d", i)); err != nil {
			t.Fatalf("slot %d: CreateHostNetwork placeholder %d: %v", slot, i, err)
		}
	}
	np := importMember(t, m, code, deviceName)
	want := fmt.Sprintf("127.77.0.%d", slot)
	if np.LoopbackIP != want {
		t.Fatalf("slot %d: allocated loopback %q, want %q", slot, np.LoopbackIP, want)
	}
	return &memberActor{t: t, m: m, net: np, nid: np.NetworkID.String()}
}

// mustStatus 返回网络当前状态（不存在则失败）。
func mustStatus(t *testing.T, m *client.Manager, nid string) client.NetworkStatus {
	t.Helper()
	st, ok := m.Status(nid)
	if !ok {
		t.Fatalf("status not found for network %s", nid)
	}
	return st
}

// waitState 等待指定网络进入期望状态（返回最终状态）。
func waitState(t *testing.T, m *client.Manager, nid string, want client.NetworkState, d time.Duration) client.NetworkStatus {
	t.Helper()
	var last client.NetworkStatus
	waitFor(t, d, fmt.Sprintf("network %s state %s", nid[:8], want), func() bool {
		st, ok := m.Status(nid)
		if !ok {
			return false
		}
		last = st
		return st.State == want
	})
	return last
}

// waitOnline 等待网络进入 online 且已连接。
func waitOnline(t *testing.T, m *client.Manager, nid string, d time.Duration) client.NetworkStatus {
	t.Helper()
	waitFor(t, d, fmt.Sprintf("network %s online", nid[:8]), func() bool {
		st, ok := m.Status(nid)
		return ok && st.State == client.StateOnline && st.Connected
	})
	return mustStatus(t, m, nid)
}

// findService 在状态中按协议与对外端口查找服务状态。
func findService(st client.NetworkStatus, proto string, externalPort int) (client.ServiceStatus, bool) {
	for _, s := range st.Services {
		if s.Protocol == proto && s.ExternalPort == externalPort {
			return s, true
		}
	}
	return client.ServiceStatus{}, false
}

// waitListening 等待成员侧指定对外端口监听就绪。
func waitListening(t *testing.T, m *client.Manager, nid, proto string, externalPort int, d time.Duration) client.ServiceStatus {
	t.Helper()
	var found client.ServiceStatus
	waitFor(t, d, fmt.Sprintf("member listener %s/%d ready", proto, externalPort), func() bool {
		st, ok := m.Status(nid)
		if !ok {
			return false
		}
		s, ok := findService(st, proto, externalPort)
		if ok && s.Listening {
			found = s
			return true
		}
		return false
	})
	return found
}

// ---------------------------------------------------------------------------
// 本机回环/真实网络数据面辅助
// ---------------------------------------------------------------------------

// dialTCP 连接 TCP 地址并返回带超时的连接。
func dialTCP(t *testing.T, addr string, d time.Duration) (*net.TCPConn, error) {
	t.Helper()
	c, err := net.DialTimeout("tcp4", addr, d)
	if err != nil {
		return nil, err
	}
	return c.(*net.TCPConn), nil
}

// readLine 从连接读取一行（banner）。
func readLine(t *testing.T, c net.Conn, d time.Duration) string {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 0, 64)
	one := make([]byte, 1)
	for {
		n, err := c.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				return strings.TrimRight(string(buf), "\r")
			}
			buf = append(buf, one[0])
		}
		if err != nil {
			t.Fatalf("readLine: %v (got %q)", err, string(buf))
		}
	}
}

// readExactly 在期限内读取恰好 n 字节。
func readExactly(t *testing.T, c net.Conn, n int, d time.Duration) []byte {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("readExactly(%d): %v", n, err)
	}
	return buf
}

// tcpEchoRoundTrip 经已建立的 TCP 连接写入 payload 并读回等长回显。
func tcpEchoRoundTrip(t *testing.T, c *net.TCPConn, payload []byte, d time.Duration) []byte {
	t.Helper()
	if _, err := c.Write(payload); err != nil {
		t.Fatalf("tcp echo write: %v", err)
	}
	return readExactly(t, c, len(payload), d)
}

// memberTCPAddr 返回成员网络回环监听地址 "127.77.x.y:external_port"。
func memberTCPAddr(t *testing.T, np config.NetworkProfile, externalPort int) string {
	t.Helper()
	return net.JoinHostPort(np.LoopbackIP, strconv.Itoa(externalPort))
}

// udpExchange 从本机 srcIP 的临时端口向 dst 发送一个 UDP 数据报并等待一个回复。
func udpExchange(t *testing.T, srcIP, dst string, payload []byte, d time.Duration) (reply []byte, from *net.UDPAddr, err error) {
	t.Helper()
	pc, lerr := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(srcIP), Port: 0})
	if lerr != nil {
		return nil, nil, fmt.Errorf("listen udp src %s: %w", srcIP, lerr)
	}
	defer pc.Close()
	raddr, rerr := net.ResolveUDPAddr("udp4", dst)
	if rerr != nil {
		return nil, nil, rerr
	}
	if _, werr := pc.WriteToUDP(payload, raddr); werr != nil {
		return nil, nil, werr
	}
	_ = pc.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 65536)
	n, frm, rder := pc.ReadFromUDP(buf)
	if rder != nil {
		return nil, nil, rder
	}
	return append([]byte(nil), buf[:n]...), frm, nil
}

// readHostConfigFile 读取并返回 Manager 数据目录下的 config.json 文本。
func readHostConfigFile(t *testing.T, m *client.Manager) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.DataDir(), "config.json"))
	if err != nil {
		t.Fatalf("read config.json in %s: %v", m.DataDir(), err)
	}
	return string(b)
}

// decodeInvite 用 pkg/invite 解码邀请码（用于构造/篡改场景）。
func decodeInvite(t *testing.T, code string) invite.Invite {
	t.Helper()
	inv, err := invite.Decode(code)
	if err != nil {
		t.Fatalf("invite.Decode: %v", err)
	}
	return inv
}

// encodeInvite 用 pkg/invite 重新编码邀请码（例如篡改某个字段但保持校验和合法）。
func encodeInvite(t *testing.T, inv invite.Invite) string {
	t.Helper()
	code, err := invite.Encode(inv)
	if err != nil {
		t.Fatalf("invite.Encode: %v", err)
	}
	return code
}

// apiCode 从错误链中取稳定错误码（client.Error 或 protocol.APIError）。
func apiCode(err error) string {
	if err == nil {
		return ""
	}
	return client.ErrorCode(err)
}

// asClientErr 断言错误为 *client.Error 并返回。
func asClientErr(t *testing.T, err error) *client.Error {
	t.Helper()
	var ce *client.Error
	if !errors.As(err, &ce) {
		t.Fatalf("want *client.Error, got %T: %v", err, err)
	}
	return ce
}
