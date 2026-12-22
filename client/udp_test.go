package client

import (
	"bytes"
	"context"
	"math/rand/v2"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
)

func dialUDPTo(t *testing.T, ip string, port int) *net.UDPConn {
	t.Helper()
	dst := &net.UDPAddr{IP: net.ParseIP(ip).To4(), Port: port}
	c, err := net.DialUDP("udp4", nil, dst)
	if err != nil {
		t.Fatalf("dial udp %s:%d: %v", ip, port, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func udpExchange(t *testing.T, c *net.UDPConn, payload []byte, timeout time.Duration) ([]byte, bool) {
	t.Helper()
	if _, err := c.Write(payload); err != nil {
		t.Fatalf("udp write: %v", err)
	}
	_ = c.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 65536)
	n, err := c.Read(buf)
	if err != nil {
		return nil, false
	}
	return buf[:n], true
}

// TestUDPRelaySmallLargeAndMultiSource 验证 UDP 数据报经真实服务端在成员与房主间转发：
// 小包（单分片）、大包（多分片+重组）、多个本地源各自独立 flow 互不串扰。
func TestUDPRelaySmallLargeAndMultiSource(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, received := startUDPEcho(t)
	host, np := newTestHost(t, env, "UDP测试网络")
	nid := np.NetworkID.String()
	extPort := freeUDPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "UDPEcho", Protocol: "udp", LocalPort: echoPort, ExternalPort: extPort}, invite.TTLNever)

	member, mp := newTestMember(t, inv.Code, "UDP成员")
	st, _ := member.Status(mp.NetworkID.String())
	if len(st.Services) != 1 || !st.Services[0].Listening || st.Services[0].Protocol != "udp" {
		t.Fatalf("member UDP listener not ready: %+v", st)
	}

	// 1) 小包单分片
	c1 := dialUDPTo(t, mp.LoopbackIP, extPort)
	small := []byte("hello-game-link-udp")
	rep, ok := udpExchange(t, c1, small, 4*time.Second)
	if !ok || !bytes.Equal(rep, small) {
		t.Fatalf("small UDP echo failed: ok=%v got=%q", ok, rep)
	}

	// 2) 大包（> 1160+40，需要多分片并在房主侧重组成完整 UDP 数据报后再回程分片）
	big := make([]byte, 5000)
	for i := range big {
		big[i] = byte(i*31 + 7)
	}
	rep, ok = udpExchange(t, c1, big, 5*time.Second)
	if !ok || !bytes.Equal(rep, big) {
		t.Fatalf("large UDP echo failed: ok=%v got %d bytes", ok, len(rep))
	}

	// 3) 多个本地源地址：各自 flow 独立，回复回到各自套接字。
	c2 := dialUDPTo(t, mp.LoopbackIP, extPort)
	c3 := dialUDPTo(t, mp.LoopbackIP, extPort)
	for i, c := range []*net.UDPConn{c1, c2, c3} {
		msg := []byte("source-" + strconv.Itoa(i) + "-" + strconv.Itoa(1000+i))
		rep, ok := udpExchange(t, c, msg, 4*time.Second)
		if !ok || !bytes.Equal(rep, msg) {
			t.Fatalf("flow %d echo failed: ok=%v got=%q", i, ok, rep)
		}
	}
	// 同一个源连续多条消息（msg_id 递增）。
	for i := 0; i < 20; i++ {
		msg := []byte("seq-" + strconv.Itoa(i))
		rep, ok := udpExchange(t, c2, msg, 4*time.Second)
		if !ok || !bytes.Equal(rep, msg) {
			t.Fatalf("seq %d echo failed: ok=%v got=%q", i, ok, rep)
		}
	}
	if received.Load() < 4 {
		t.Fatalf("host local UDP echo server received too few datagrams: %d", received.Load())
	}

	// 4) 随机负载（0 字节与接近 65507 的大包也走同一条路径）。
	randPayload := make([]byte, 65507)
	for i := range randPayload {
		randPayload[i] = byte(rand.IntN(256))
	}
	rep, ok = udpExchange(t, c3, randPayload, 8*time.Second)
	if !ok || !bytes.Equal(rep, randPayload) {
		t.Fatalf("max-size UDP echo failed: ok=%v got %d bytes", ok, len(rep))
	}
	zero := []byte{}
	rep, ok = udpExchange(t, c3, zero, 4*time.Second)
	if !ok || len(rep) != 0 {
		t.Fatalf("zero-length UDP echo failed: ok=%v got=%q", ok, rep)
	}
}

// TestUDPFlowLimitAndIdleExpiry 验证成员连接的活动 flow 上限（超限丢弃新流）与空闲回收后自动新建 flow。
func TestUDPFlowLimitAndIdleExpiry(t *testing.T) {
	env := newTestServerWith(t, false, nil, func(c *config.ServerConfig) {
		c.Limits.MaxUDPFlowsPerConn = 2
		c.Limits.UDPFlowIdleSeconds = 5
	})
	echoPort, _ := startUDPEcho(t)
	host, np := newTestHost(t, env, "UDP限额网络")
	nid := np.NetworkID.String()
	extPort := freeUDPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "UDPEcho", Protocol: "udp", LocalPort: echoPort, ExternalPort: extPort}, invite.TTLNever)
	// 客户端本地 flow 空闲超时 = 服务端 udp_flow_idle_seconds(5s) + UDPIdleGrace。
	// 服务端回收周期为 idle/4 = 1.25s（第 6.25s 回收），这里用 1.6s 宽限使本地回收（约第 7s）晚于服务端回收，
	// 同时比默认 15s 宽限更快完成测试。
	member, mp := newTestMemberWith(t, inv.Code, "限额成员", func(o *Options) { o.UDPIdleGrace = 1600 * time.Millisecond })

	st := mustStatus(t, member, mp.NetworkID.String())
	if !st.Services[0].Listening {
		t.Fatalf("listener not ready")
	}
	c1 := dialUDPTo(t, mp.LoopbackIP, extPort)
	c2 := dialUDPTo(t, mp.LoopbackIP, extPort)
	c3 := dialUDPTo(t, mp.LoopbackIP, extPort)
	for _, c := range []*net.UDPConn{c1, c2} {
		if rep, ok := udpExchange(t, c, []byte("ok"), 4*time.Second); !ok || string(rep) != "ok" {
			t.Fatalf("first two flows should be echoed: ok=%v rep=%q", ok, rep)
		}
	}
	// 第 3 个源超过 MaxUDPFlowsPerConn=2：成员客户端丢弃新 flow 的数据报（无回复）。
	if _, ok := udpExchange(t, c3, []byte("should-drop"), 700*time.Millisecond); ok {
		t.Fatal("third flow unexpectedly received a reply beyond max_udp_flows_per_conn")
	}
	// 成员侧应只有 2 条活动 flow。
	ms := member.memberSessionFor(mp.NetworkID)
	ms.mu.Lock()
	nFlows := len(ms.flows)
	ms.mu.Unlock()
	if nFlows != 2 {
		t.Fatalf("active member flows = %d, want 2", nFlows)
	}
	// 服务端 udp_flow_idle_seconds=5；客户端空闲超时 = 5s + 宽限（本测试 1.6s，且不早于服务端值）。
	// 等待成员本地回收后，c3 再发可新建 flow 并收到回复，c1/c2 旧 flow 已被回收后重新发送同样自动重建。
	waitFor(t, 12*time.Second, "member idle flow expiry", func() bool {
		ms.mu.Lock()
		defer ms.mu.Unlock()
		return len(ms.flows) == 0
	})
	rep, ok := udpExchange(t, c3, []byte("after-expiry"), 5*time.Second)
	if !ok || string(rep) != "after-expiry" {
		t.Fatalf("flow after idle expiry should be recreated: ok=%v rep=%q", ok, rep)
	}
	if rep, ok := udpExchange(t, c1, []byte("again-c1"), 5*time.Second); !ok || string(rep) != "again-c1" {
		t.Fatalf("recreated flow for c1 failed: ok=%v rep=%q", ok, rep)
	}
}

// TestUDPHostOfflineAndServiceDelete 验证房主离线时 UDP 静默丢弃；房主恢复后自动可用；
// 删除 UDP 服务后成员监听被撤销、数据报不再转发。
func TestUDPHostOfflineAndServiceDelete(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startUDPEcho(t)
	host, np := newTestHost(t, env, "UDP离线网络")
	nid := np.NetworkID.String()
	extPort := freeUDPPort(t)
	sp, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "UDPEcho", Protocol: "udp", LocalPort: echoPort, ExternalPort: extPort}, invite.TTLNever)
	member, mp := newTestMember(t, inv.Code, "离线成员")
	c := dialUDPTo(t, mp.LoopbackIP, extPort)
	if rep, ok := udpExchange(t, c, []byte("online"), 4*time.Second); !ok || string(rep) != "online" {
		t.Fatalf("UDP echo before host offline failed: ok=%v rep=%q", ok, rep)
	}
	// 房主停止（连接关闭）→ 成员保持在线但 HostOnline=false；UDP 数据报被静默丢弃。
	if err := host.StopNetwork(nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 5*time.Second, "member sees host offline", func() bool {
		st, ok := member.Status(mp.NetworkID.String())
		return ok && st.State == StateOnline && !st.HostOnline
	})
	if _, ok := udpExchange(t, c, []byte("host-offline"), 600*time.Millisecond); ok {
		t.Fatal("UDP unexpectedly relayed while host offline")
	}
	// 房主重新连接 → 成员 HostOnline=true，UDP 自动恢复。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := host.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("host reconnect: %v", err)
	}
	waitFor(t, 5*time.Second, "member sees host online", func() bool {
		st, ok := member.Status(mp.NetworkID.String())
		return ok && st.HostOnline
	})
	if rep, ok := udpExchange(t, c, []byte("host-back"), 4*time.Second); !ok || string(rep) != "host-back" {
		t.Fatalf("UDP echo after host came back failed: ok=%v rep=%q", ok, rep)
	}
	// 删除 UDP 服务：成员监听撤销；数据报不再有回复。
	if err := host.DeleteService(nid, sp.ServiceID.String()); err != nil {
		t.Fatalf("DeleteService: %v", err)
	}
	waitFor(t, 5*time.Second, "member removes UDP listener", func() bool {
		st, ok := member.Status(mp.NetworkID.String())
		return ok && len(st.Services) == 0
	})
	if _, ok := udpExchange(t, c, []byte("gone"), 600*time.Millisecond); ok {
		t.Fatal("UDP unexpectedly relayed after service deletion")
	}
	// 重新添加 UDP 服务：成员重新监听，UDP 恢复。
	if _, err := host.SetService(nid, ServiceInput{Name: "UDPEcho2", Protocol: "udp", LocalPort: echoPort, ExternalPort: extPort}); err != nil {
		t.Fatalf("re-add UDP service: %v", err)
	}
	waitFor(t, 5*time.Second, "member re-adds UDP listener", func() bool {
		st, ok := member.Status(mp.NetworkID.String())
		return ok && len(st.Services) == 1 && st.Services[0].Listening
	})
	if rep, ok := udpExchange(t, c, []byte("readded"), 4*time.Second); !ok || string(rep) != "readded" {
		t.Fatalf("UDP echo after re-adding service failed: ok=%v rep=%q", ok, rep)
	}
}

// freeUDPPort 在 127.77 地址之外挑一个当前空闲的 UDP 端口作为成员对外端口（服务端/成员监听在各自回环地址）。
func freeUDPPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("freeUDPPort: %v", err)
	}
	port := c.LocalAddr().(*net.UDPAddr).Port
	_ = c.Close()
	return port
}

// freeTCPPort 同上，用于 TCP 对外端口。
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freeTCPPort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}
