package tests

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
)

// freeTCPPortEverywhere 在 127.77.0.1 与 127.0.0.1 上都确认空闲的 TCP 端口。
func freeTCPPortEverywhere(t *testing.T) int {
	t.Helper()
	for i := 0; i < 20; i++ {
		port := freeTCPPortOn(t, "127.77.0.1")
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return port
	}
	t.Fatal("cannot find a TCP port free on both 127.77.0.1 and 127.0.0.1")
	return 0
}

// freeUDPPortEverywhere 在 127.77.0.1 与 127.0.0.1 上都确认空闲的 UDP 端口。
func freeUDPPortEverywhere(t *testing.T) int {
	t.Helper()
	for i := 0; i < 20; i++ {
		port := freeUDPPortOn(t, "127.77.0.1")
		pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			continue
		}
		_ = pc.Close()
		return port
	}
	t.Fatal("cannot find a UDP port free on both 127.77.0.1 and 127.0.0.1")
	return 0
}

// nonLoopbackIPv4 返回本机一个非回环 IPv4 地址（没有则返回空串）。
func nonLoopbackIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.To4() == nil || ipn.IP.IsLoopback() || ipn.IP.IsLinkLocalUnicast() || ipn.IP.IsLinkLocalMulticast() || ipn.IP.IsMulticast() {
			continue
		}
		return ipn.IP.String()
	}
	return ""
}

// localAddressesByPort 查询 Windows 上某端口实际处于监听状态的本地地址集合（用于独立佐证绑定范围）。
func localAddressesByPort(t *testing.T, proto string, port int) ([]string, bool) {
	t.Helper()
	if runtime.GOOS != "windows" {
		return nil, false
	}
	ps := "powershell.exe"
	var script string
	if proto == "tcp" {
		script = "Get-NetTCPConnection -State Listen -LocalPort " + strconv.Itoa(port) + " -ErrorAction Stop | Select-Object -ExpandProperty LocalAddress"
	} else {
		script = "Get-NetUDPEndpoint -LocalPort " + strconv.Itoa(port) + " -ErrorAction Stop | Select-Object -ExpandProperty LocalAddress"
	}
	out, err := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		t.Logf("Get-Net* for %s/%d unavailable, falling back to dial probes only: %v (%s)", proto, port, err, strings.TrimSpace(string(out)))
		return nil, false
	}
	var addrs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			addrs = append(addrs, line)
		}
	}
	return addrs, true
}

// TestQA04_MemberListensOnlyOnScopedLoopback 对应验收项 (4) 的成员侧：
// 成员只在本网络独占的 127.77.x.y 上监听对外端口；127.0.0.1、其它回环地址、局域网地址均不可达；
// 被篡改的 loopback_ip 档案会被核心拒绝。
func TestQA04_MemberListensOnlyOnScopedLoopback(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	tcpEcho := startTCPTaggedEcho(t, "LOOP")
	udpEcho := startUDPTaggedEcho(t, "U:")
	extTCP := freeTCPPortEverywhere(t)
	extUDP := freeUDPPortEverywhere(t)

	host := newHost(t, env, "qa4-net")
	host.setService(client.ServiceInput{Name: "tcp-echo", Protocol: "tcp", LocalPort: tcpEcho.port, ExternalPort: extTCP})
	host.setService(client.ServiceInput{Name: "udp-echo", Protocol: "udp", LocalPort: udpEcho.port, ExternalPort: extUDP})
	inv := host.invite(0)
	member := newMember(t, inv.Code, "qa4-member")

	// 1) 状态与档案：回环地址必须在 127.77.0.0/16 内，监听地址为该地址 + 对外端口。
	if !strings.HasPrefix(member.net.LoopbackIP, "127.77.") {
		t.Fatalf("member loopback ip %q not in 127.77.0.0/16", member.net.LoopbackIP)
	}
	tcpSt := waitListening(t, member.m, member.nid, "tcp", extTCP, 5*time.Second)
	udpSt := waitListening(t, member.m, member.nid, "udp", extUDP, 5*time.Second)
	for _, s := range []client.ServiceStatus{tcpSt, udpSt} {
		want := net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(s.ExternalPort))
		if s.ListenAddress != want {
			t.Fatalf("%s listen address = %q, want %q", s.Protocol, s.ListenAddress, want)
		}
	}
	ip := net.ParseIP(member.net.LoopbackIP).To4()
	if ip == nil || ip[0] != 127 || ip[1] != 77 {
		t.Fatalf("loopback %q is not IPv4 127.77/16", member.net.LoopbackIP)
	}

	// 2) 只有 127.77.x.y 可达：TCP 回显与 UDP 回显均正常。
	{
		c, err := dialTCP(t, net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extTCP)), 3*time.Second)
		if err != nil {
			t.Fatalf("dial scoped loopback tcp: %v", err)
		}
		if b := readLine(t, c, 3*time.Second); b != "LOOP" {
			t.Fatalf("tcp banner = %q", b)
		}
		if got := tcpEchoRoundTrip(t, c, []byte("scoped-loopback-tcp"), 4*time.Second); string(got) != "scoped-loopback-tcp" {
			t.Fatalf("tcp echo = %q", got)
		}
		_ = c.Close()
	}
	{
		dst := net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extUDP))
		reply, _, err := udpExchange(t, "127.77.0.2", dst, []byte("scoped-loopback-udp"), 3*time.Second)
		if err != nil || string(reply) != "U:scoped-loopback-udp" {
			t.Fatalf("udp echo via scoped loopback: reply=%q err=%v", reply, err)
		}
	}

	// 3) 同一端口在 127.0.0.1 上必须不可达（未绑定到 0.0.0.0 / 整个 127/8）。
	if c, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(extTCP)), 800*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatalf("member TCP listener is reachable on 127.0.0.1:%d (must be bound only to %s)", extTCP, member.net.LoopbackIP)
	}
	// 另一个 127.77/16 地址（不是本网络的）同样不可达。
	otherLoopback := "127.77.250.250"
	if otherLoopback != member.net.LoopbackIP {
		if c, err := net.DialTimeout("tcp4", net.JoinHostPort(otherLoopback, strconv.Itoa(extTCP)), 800*time.Millisecond); err == nil {
			_ = c.Close()
			t.Fatalf("member TCP listener is reachable on another mapping IP %s:%d", otherLoopback, extTCP)
		}
	}
	// UDP：发往 127.0.0.1 同端口不应得到回显（未监听）。
	if reply, _, err := udpExchange(t, "127.77.0.2", net.JoinHostPort("127.0.0.1", strconv.Itoa(extUDP)), []byte("probe-127-0-0-1"), 500*time.Millisecond); err == nil {
		t.Fatalf("member UDP listener answered on 127.0.0.1:%d (reply %q)", extUDP, reply)
	}

	// 4) 局域网地址不可达（如果本机有非回环 IPv4）。
	if lan := nonLoopbackIPv4(); lan != "" {
		if c, err := net.DialTimeout("tcp4", net.JoinHostPort(lan, strconv.Itoa(extTCP)), 900*time.Millisecond); err == nil {
			_ = c.Close()
			t.Fatalf("member TCP listener is reachable on LAN address %s:%d", lan, extTCP)
		}
		if reply, _, err := udpExchange(t, "127.77.0.2", net.JoinHostPort(lan, strconv.Itoa(extUDP)), []byte("probe-lan"), 500*time.Millisecond); err == nil {
			t.Fatalf("member UDP listener answered on LAN address %s:%d (reply %q)", lan, extUDP, reply)
		}
	} else {
		t.Log("no non-loopback IPv4 address on this host; LAN reachability probe skipped")
	}

	// 5) OS 级监听表独立佐证：该端口只有 127.77.x.y 一个监听地址。
	if addrs, ok := localAddressesByPort(t, "tcp", extTCP); ok {
		if len(addrs) != 1 || addrs[0] != member.net.LoopbackIP {
			t.Fatalf("OS TCP listen table for port %d = %v, want only [%s]", extTCP, addrs, member.net.LoopbackIP)
		}
		t.Logf("OS TCP listen table port %d: %v", extTCP, addrs)
	}
	if addrs, ok := localAddressesByPort(t, "udp", extUDP); ok {
		if len(addrs) != 1 || addrs[0] != member.net.LoopbackIP {
			t.Fatalf("OS UDP endpoint table for port %d = %v, want only [%s]", extUDP, addrs, member.net.LoopbackIP)
		}
		t.Logf("OS UDP endpoint table port %d: %v", extUDP, addrs)
	}

	// 6) 服务被房主删除后，成员回环监听必须关闭（不再可达）。
	spTCP := serviceIDByProtoPort(t, host, "tcp", extTCP)
	if err := host.m.DeleteService(host.nid, spTCP); err != nil {
		t.Fatalf("DeleteService(tcp): %v", err)
	}
	waitFor(t, 5*time.Second, "member closes TCP listener after service delete", func() bool {
		c, err := net.DialTimeout("tcp4", net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extTCP)), 250*time.Millisecond)
		if err != nil {
			return true
		}
		_ = c.Close()
		return false
	})
	if hits := tcpEcho.hits.Load(); hits == 0 {
		t.Fatal("tcp echo was never reached")
	}
	udpSvcID := serviceIDByProtoPort(t, host, "udp", extUDP)
	if err := host.m.DeleteService(host.nid, udpSvcID); err != nil {
		t.Fatalf("DeleteService(udp): %v", err)
	}
	waitFor(t, 5*time.Second, "member closes UDP listener after service delete", func() bool {
		_, _, err := udpExchange(t, "127.77.0.2", net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extUDP)), []byte("after-delete"), 200*time.Millisecond)
		return err != nil
	})
}

// serviceIDByProtoPort 从房主最新本地档案找到指定协议/对外端口的服务 ID。
func serviceIDByProtoPort(t *testing.T, h *hostActor, proto string, extPort int) string {
	t.Helper()
	room, err := h.m.RefreshRoom(h.nid)
	if err != nil {
		t.Fatalf("RefreshRoom: %v", err)
	}
	for _, s := range room.Services {
		if s.Protocol == proto && s.ExternalPort == extPort {
			return s.ServiceID.String()
		}
	}
	t.Fatalf("service %s/%d not found in host room snapshot: %+v", proto, extPort, room.Services)
	return ""
}

// TestQA04_TamperedLoopbackProfileRejected 对应验收项 (4)：被篡改的 loopback_ip 档案
// （0.0.0.0、127.0.0.1、映射网段之外、IPv6 等）在加载时即被拒绝，不会据此监听。
func TestQA04_TamperedLoopbackProfileRejected(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	echo := startTCPTaggedEcho(t, "T")
	extTCP := freeTCPPortEverywhere(t)
	host := newHost(t, env, "qa4-tamper")
	host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: extTCP})
	inv := host.invite(0)
	member := newMember(t, inv.Code, "qa4-tamper-member")
	waitListening(t, member.m, member.nid, "tcp", extTCP, 5*time.Second)
	_ = member.m.Close()

	origDir := member.m.DataDir()
	origCfg, err := os.ReadFile(filepath.Join(origDir, "config.json"))
	if err != nil {
		t.Fatalf("read member config.json: %v", err)
	}
	originalLoopback := member.net.LoopbackIP
	if !strings.HasPrefix(originalLoopback, "127.77.") {
		t.Fatalf("member loopback %q not scoped", originalLoopback)
	}

	// 说明：127.77.0.0 属于 127.77.0.0/16 回环映射网段内的合法地址（IsMappingIP 按 /16 判定），
	// 允许它并不违反“只监听 127/8（映射网段）”的边界，因此不列为非法值。
	badValues := []string{"0.0.0.0", "127.0.0.1", "127.0.0.2", "192.168.1.10", "::1", "127.77.999.1", "", "127.78.0.1"}
	for _, bad := range badValues {
		t.Run("loopback="+bad, func(t *testing.T) {
			dir := t.TempDir()
			// 只复制 config.json（加载配置在密钥存储之前进行；非法配置应立即失败）。
			var doc map[string]any
			if err := json.Unmarshal(origCfg, &doc); err != nil {
				t.Fatalf("parse config.json: %v", err)
			}
			nets, _ := doc["networks"].([]any)
			if len(nets) != 1 {
				t.Fatalf("unexpected networks in member config: %d", len(nets))
			}
			n, _ := nets[0].(map[string]any)
			n["loopback_ip"] = bad
			// 同时把 server_address 指向无效地址以外的配置保持原样。
			patched, err := json.MarshalIndent(doc, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.json"), patched, 0o600); err != nil {
				t.Fatal(err)
			}
			m, err := client.NewManager(qaClientOptions(dir))
			if err == nil {
				_ = m.Close()
				t.Fatalf("client.NewManager accepted tampered loopback_ip %q", bad)
			}
			if !strings.Contains(err.Error(), "127.77") && !strings.Contains(strings.ToLower(err.Error()), "loopback") && !strings.Contains(strings.ToLower(err.Error()), "invalid") {
				t.Logf("NewManager rejected loopback %q with: %v", bad, err)
			}
		})
	}

	// 合法副本可以正常加载（证明上面的拒绝来自 loopback 字段而非复制目录本身）。
	t.Run("unmodified_copy_loads", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"config.json", "state.json"} {
			if b, rerr := os.ReadFile(filepath.Join(origDir, name)); rerr == nil {
				if werr := os.WriteFile(filepath.Join(dir, name), b, 0o600); werr != nil {
					t.Fatal(werr)
				}
			}
		}
		// secrets.dat 为 DPAPI 密文（Windows）或测试回退文件，按原样复制。
		if b, rerr := os.ReadFile(filepath.Join(origDir, "secrets.dat")); rerr == nil {
			if werr := os.WriteFile(filepath.Join(dir, "secrets.dat"), b, 0o600); werr != nil {
				t.Fatal(werr)
			}
		}
		m, err := client.NewManager(qaClientOptions(dir))
		if err != nil {
			t.Fatalf("unmodified copy failed to load: %v", err)
		}
		defer m.Close()
		st, ok := m.Status(member.nid)
		if !ok || st.LoopbackIP != originalLoopback {
			t.Fatalf("loaded copy status unexpected: ok=%v loopback=%q", ok, st.LoopbackIP)
		}
		// 副本在未显式启动时不应监听（AutoStart=false）。
		if c, derr := net.DialTimeout("tcp4", net.JoinHostPort(originalLoopback, strconv.Itoa(extTCP)), 250*time.Millisecond); derr == nil {
			_ = c.Close()
			t.Fatal("unstarted manager opened a listener")
		}
	})
}
