package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// tcpRoundTripNoT 是可在任意 goroutine 中使用的 TCP 回显校验：连接 → 读 banner → 回显 payload → 比对。
func tcpRoundTripNoT(addr, wantBanner string, payload []byte, d time.Duration) error {
	c, err := net.DialTimeout("tcp4", addr, 3*time.Second)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(d))
	r := make([]byte, len(wantBanner)+1)
	if _, err := io.ReadFull(c, r); err != nil {
		return fmt.Errorf("read banner from %s: %w", addr, err)
	}
	if string(r) != wantBanner+"\n" {
		return fmt.Errorf("banner from %s = %q, want %q", addr, string(r), wantBanner+"\n")
	}
	if _, err := c.Write(payload); err != nil {
		return fmt.Errorf("write %s: %w", addr, err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(c, got); err != nil {
		return fmt.Errorf("read echo from %s: %w", addr, err)
	}
	if !bytes.Equal(got, payload) {
		return fmt.Errorf("echo mismatch from %s: got %d bytes, want %d bytes", addr, len(got), len(payload))
	}
	return nil
}

// udpRoundTripNoT 是可在任意 goroutine 中使用的 UDP 回显校验。
func udpRoundTripNoT(srcIP, dst string, payload []byte, wantReply []byte, d time.Duration) error {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(srcIP), Port: 0})
	if err != nil {
		return fmt.Errorf("listen udp src %s: %w", srcIP, err)
	}
	defer pc.Close()
	raddr, err := net.ResolveUDPAddr("udp4", dst)
	if err != nil {
		return err
	}
	if _, err := pc.WriteToUDP(payload, raddr); err != nil {
		return err
	}
	_ = pc.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 65536)
	n, _, err := pc.ReadFromUDP(buf)
	if err != nil {
		return fmt.Errorf("udp read from %s: %w", dst, err)
	}
	if !bytes.Equal(buf[:n], wantReply) {
		return fmt.Errorf("udp reply from %s mismatch: got %q..., want %q...", dst, buf[:minInt(n, 24)], wantReply[:minInt(len(wantReply), 24)])
	}
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestQA06_SameMachineTwoNetworksSamePortIsolated 对应验收项 (6)：
// 同一台电脑上的一个成员客户端同时加入两个网络（房主侧也是同一房主客户端的两个网络），
// 两个网络声明完全相同的对外端口（TCP 与 UDP），并行收发时各自只到达本网络的服务、互不串扰。
func TestQA06_SameMachineTwoNetworksSamePortIsolated(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	tcp1 := startTCPTaggedEcho(t, "NET-ONE")
	tcp2 := startTCPTaggedEcho(t, "NET-TWO")
	udp1 := startUDPTaggedEcho(t, "ONE:")
	udp2 := startUDPTaggedEcho(t, "TWO:")
	// 两个网络使用完全相同的对外端口。
	extTCP := freeTCPPortEverywhere(t)
	extUDP := freeUDPPortEverywhere(t)

	// 同一房主客户端（同一台电脑）托管两个网络，共享一条到中继的房主连接。
	host := newHost(t, env, "qa6-net-one")
	ctx := ctxQA(t, 20*time.Second)
	net2, err := host.m.CreateHostNetwork(env.addr, "qa6-net-two")
	if err != nil {
		t.Fatalf("CreateHostNetwork(net2): %v", err)
	}
	host.m.SetService(host.nid, client.ServiceInput{Name: "one-tcp", Protocol: "tcp", LocalPort: tcp1.port, ExternalPort: extTCP})
	host.m.SetService(host.nid, client.ServiceInput{Name: "one-udp", Protocol: "udp", LocalPort: udp1.port, ExternalPort: extUDP})
	nid2 := net2.NetworkID.String()
	if err := host.m.ConnectNetwork(ctx, nid2); err != nil {
		t.Fatalf("ConnectNetwork(net2): %v", err)
	}
	waitOnline(t, host.m, host.nid, 8*time.Second)
	waitOnline(t, host.m, nid2, 8*time.Second)
	if _, err := host.m.SetService(nid2, client.ServiceInput{Name: "two-tcp", Protocol: "tcp", LocalPort: tcp2.port, ExternalPort: extTCP}); err != nil {
		t.Fatalf("SetService(net2 tcp, same external port): %v", err)
	}
	if _, err := host.m.SetService(nid2, client.ServiceInput{Name: "two-udp", Protocol: "udp", LocalPort: udp2.port, ExternalPort: extUDP}); err != nil {
		t.Fatalf("SetService(net2 udp, same external port): %v", err)
	}
	inv1, err := host.m.GenerateInvite(host.nid, 0)
	if err != nil {
		t.Fatalf("GenerateInvite(net1): %v", err)
	}
	inv2, err := host.m.GenerateInvite(nid2, 0)
	if err != nil {
		t.Fatalf("GenerateInvite(net2): %v", err)
	}

	// 同一成员客户端（同一台电脑）导入两张邀请码 → 两个成员网络各自独占一个 127.77.x.y。
	mm := newMemberManager(t)
	np1 := importMember(t, mm, inv1.Code, "qa6-device")
	np2 := importMember(t, mm, inv2.Code, "qa6-device")
	if np1.LoopbackIP == np2.LoopbackIP {
		t.Fatalf("two member networks on the same machine share loopback %s", np1.LoopbackIP)
	}
	if !protocol.IsMappingIPString(np1.LoopbackIP) || !protocol.IsMappingIPString(np2.LoopbackIP) {
		t.Fatalf("loopbacks not in 127.77.0.0/16: %s %s", np1.LoopbackIP, np2.LoopbackIP)
	}
	id1, id2 := np1.NetworkID.String(), np2.NetworkID.String()
	s1 := waitOnline(t, mm, id1, 8*time.Second)
	s2 := waitOnline(t, mm, id2, 8*time.Second)
	if !s1.HostOnline || !s2.HostOnline {
		t.Fatalf("member networks not both online with host: %+v / %+v", s1, s2)
	}
	waitListening(t, mm, id1, "tcp", extTCP, 6*time.Second)
	waitListening(t, mm, id2, "tcp", extTCP, 6*time.Second)
	waitListening(t, mm, id1, "udp", extUDP, 6*time.Second)
	waitListening(t, mm, id2, "udp", extUDP, 6*time.Second)

	// 状态层：两个网络在相同对外端口上各自 Listening，地址分别是自己的 127.77.x.y。
	for _, tc := range []struct {
		nid, lb string
	}{{id1, np1.LoopbackIP}, {id2, np2.LoopbackIP}} {
		st := mustStatus(t, mm, tc.nid)
		for _, proto := range []string{"tcp", "udp"} {
			ext := extTCP
			if proto == "udp" {
				ext = extUDP
			}
			svc, ok := findService(st, proto, ext)
			if !ok || !svc.Listening {
				t.Fatalf("network %s service %s/%d not listening: %+v", tc.nid[:8], proto, ext, st.Services)
			}
			wantAddr := net.JoinHostPort(tc.lb, strconv.Itoa(ext))
			if svc.ListenAddress != wantAddr {
				t.Fatalf("network %s %s listen address = %q, want %q", tc.nid[:8], proto, svc.ListenAddress, wantAddr)
			}
		}
	}

	addr1TCP := net.JoinHostPort(np1.LoopbackIP, strconv.Itoa(extTCP))
	addr2TCP := net.JoinHostPort(np2.LoopbackIP, strconv.Itoa(extTCP))
	addr1UDP := net.JoinHostPort(np1.LoopbackIP, strconv.Itoa(extUDP))
	addr2UDP := net.JoinHostPort(np2.LoopbackIP, strconv.Itoa(extUDP))

	// 串行基线：四个端点各自命中正确的本地目标（不同 banner/前缀）。
	for i, tc := range []struct {
		addr, banner, payload string
	}{
		{addr1TCP, "NET-ONE", "serial-net1-tcp"},
		{addr2TCP, "NET-TWO", "serial-net2-tcp"},
	} {
		if err := tcpRoundTripNoT(tc.addr, tc.banner, []byte(tc.payload), 5*time.Second); err != nil {
			t.Fatalf("serial tcp case %d: %v", i, err)
		}
	}
	for i, tc := range []struct {
		dst, prefix, payload string
	}{
		{addr1UDP, "ONE:", "serial-net1-udp"},
		{addr2UDP, "TWO:", "serial-net2-udp"},
	} {
		if err := udpRoundTripNoT(np1.LoopbackIP, tc.dst, []byte(tc.payload), []byte(tc.prefix+tc.payload), 4*time.Second); err != nil {
			t.Fatalf("serial udp case %d: %v", i, err)
		}
	}

	// 并行压力：两个网络 × TCP/UDP 同时收发，每条消息带唯一标记，校验无串扰、无丢失。
	const iters = 25
	start := make(chan struct{})
	errCh := make(chan error, 4)
	var wg sync.WaitGroup
	run := func(name string, fn func(i int) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < iters; i++ {
				if err := fn(i); err != nil {
					errCh <- fmt.Errorf("%s iter %d: %w", name, i, err)
					return
				}
			}
		}()
	}
	run("net1-tcp", func(i int) error {
		p := []byte(fmt.Sprintf("NET1-TCP-%04d-%s", i, strings.Repeat("a", 1500)))
		return tcpRoundTripNoT(addr1TCP, "NET-ONE", p, 10*time.Second)
	})
	run("net2-tcp", func(i int) error {
		p := []byte(fmt.Sprintf("NET2-TCP-%04d-%s", i, strings.Repeat("b", 1500)))
		return tcpRoundTripNoT(addr2TCP, "NET-TWO", p, 10*time.Second)
	})
	run("net1-udp", func(i int) error {
		p := []byte(fmt.Sprintf("NET1-UDP-%04d-%s", i, strings.Repeat("c", 2500)))
		return udpRoundTripNoT(np1.LoopbackIP, addr1UDP, p, append([]byte("ONE:"), p...), 10*time.Second)
	})
	run("net2-udp", func(i int) error {
		p := []byte(fmt.Sprintf("NET2-UDP-%04d-%s", i, strings.Repeat("d", 2500)))
		return udpRoundTripNoT(np2.LoopbackIP, addr2UDP, p, append([]byte("TWO:"), p...), 10*time.Second)
	})
	close(start)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("parallel isolation failure: %v", err)
	}

	// 计数核对：每个本地目标恰好收到对应网络的流量（TCP 基线 1 次 + 25 次；UDP 基线 1 次 + 25 次）。
	if got := tcp1.hits.Load(); got != iters+1 {
		t.Fatalf("echo NET-ONE tcp hits = %d, want %d (traffic leaked or missing)", got, iters+1)
	}
	if got := tcp2.hits.Load(); got != iters+1 {
		t.Fatalf("echo NET-TWO tcp hits = %d, want %d", got, iters+1)
	}
	if got := udp1.hits.Load(); got != iters+1 {
		t.Fatalf("echo ONE udp hits = %d, want %d", got, iters+1)
	}
	if got := udp2.hits.Load(); got != iters+1 {
		t.Fatalf("echo TWO udp hits = %d, want %d", got, iters+1)
	}

	// 同端口的 127.0.0.1 不属于任何网络，必须不可达（TCP 拒绝连接）。
	if c, derr := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(extTCP)), 300*time.Millisecond); derr == nil {
		_ = c.Close()
		t.Fatalf("plain 127.0.0.1:%d accepted a connection; listener not scoped to 127.77.x.y", extTCP)
	}

	// 房主侧快照：两个房间各自只有自己的服务与成员，互不串联。
	r1, err := host.m.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("RefreshRoom(net1): %v", err)
	}
	r2, err := host.m.RefreshRoom(nid2)
	if err != nil {
		t.Fatalf("RefreshRoom(net2): %v", err)
	}
	if len(r1.Services) != 2 || len(r2.Services) != 2 || len(r1.Members) != 1 || len(r2.Members) != 1 {
		t.Fatalf("room snapshots cross-contaminated: net1=%+v net2=%+v", r1, r2)
	}
	if r1.NetworkID == r2.NetworkID || r1.Name != "qa6-net-one" || r2.Name != "qa6-net-two" {
		t.Fatalf("room identity mismatch: %s/%s vs %s/%s", r1.NetworkID, r1.Name, r2.NetworkID, r2.Name)
	}
	// 两个成员网络的本地配置都只属于各自网络。
	cfgText := readHostConfigFile(t, mm)
	var doc config.ClientConfig
	if err := json.Unmarshal([]byte(cfgText), &doc); err != nil {
		t.Fatalf("parse member config.json: %v", err)
	}
	if len(doc.Networks) != 2 {
		t.Fatalf("member config networks = %d, want 2", len(doc.Networks))
	}
	for _, n := range doc.Networks {
		if n.Role != config.RoleMember || n.LoopbackIP != np1.LoopbackIP && n.LoopbackIP != np2.LoopbackIP {
			t.Fatalf("unexpected member profile: %+v", n)
		}
		if len(n.Services) != 0 || n.Invite != nil {
			t.Fatalf("member profile carries host-only fields: %+v", n)
		}
	}

	// 删除网络 1 的服务不影响网络 2 的同端口监听与转发。
	svc1TCP := serviceIDByProtoPort(t, host, "tcp", extTCP)
	if err := host.m.DeleteService(host.nid, svc1TCP); err != nil {
		t.Fatalf("DeleteService(net1): %v", err)
	}
	waitFor(t, 5*time.Second, "net1 TCP listener closed", func() bool {
		c, derr := net.DialTimeout("tcp4", addr1TCP, 250*time.Millisecond)
		if derr != nil {
			return true
		}
		_ = c.Close()
		return false
	})
	if err := tcpRoundTripNoT(addr2TCP, "NET-TWO", []byte("net2-after-net1-service-delete"), 5*time.Second); err != nil {
		t.Fatalf("net2 same-port relay broken after net1 service deletion: %v", err)
	}
}
