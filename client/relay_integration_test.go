package client

import (
	"bytes"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

func loopbackAddr(loopbackIP, proto string, extPort int) string {
	return net.JoinHostPort(loopbackIP, strconv.Itoa(extPort))
}

func tunnelByOwnerAndName(t *testing.T, m *Manager, nid, name string) protocol.Tunnel {
	t.Helper()
	var out protocol.Tunnel
	found := false
	waitFor(t, 5*time.Second, "tunnel "+name+" in snapshot", func() bool {
		st, ok := m.Status(nid)
		if !ok || !st.HasSnapshot {
			return false
		}
		for _, tt := range st.Snapshot.Tunnels {
			if tt.Name == name {
				out, found = tt, true
				return true
			}
		}
		return false
	})
	if !found {
		t.Fatalf("tunnel %q not found", name)
	}
	return out
}

// TestMultiOwnerTCPAndUDP 覆盖多所有者中继：成员与房主都可作为隧道所有者接受服务端发起的 TCP 流/UDP 数据报；
// 所有已绑定会话（含访客/房主）作为请求者为非自有在线隧道建立回环映射；仅拨号 127.0.0.1:<本地登记端口>；
// 自有隧道不建映射；TCP 半关闭/流重置、UDP 分片重组；所有者离线回收；房主离线时成员隧道仍可用。
func TestMultiOwnerTCPAndUDP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newCluster(t, "relay")
	nid := c.nid
	host := c.host

	bob, bst := c.join(t, "BobRelayPC", newFP("test/relay-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)
	charlie, _ := c.join(t, "CharlieRelayPC", newFP("test/relay-charlie"))
	// Charlie 保持访客：访客也可作为请求者访问任意非自有在线隧道。

	// 本机回显服务（所有者本地 127.0.0.1 目标）。
	hostTCPLocal, stopHostTCP := startTCPEcho(t)
	defer stopHostTCP()
	hostUDPLocal, stopHostUDP := startUDPEcho(t)
	defer stopHostUDP()
	bobTCPLocal, stopBobTCP := startTCPEcho(t)
	defer stopBobTCP()
	bobUDPLocal, stopBobUDP := startUDPEcho(t)
	defer stopBobUDP()

	extHostTCP := freePort(t, "tcp")
	extHostUDP := freePort(t, "udp")
	extBobTCP := freePort(t, "tcp")
	extBobUDP := freePort(t, "udp")

	// 房主创建两条隧道。
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "HostTCP", Protocol: "tcp", LocalPort: hostTCPLocal, ExternalPort: extHostTCP}); err != nil {
		t.Fatalf("host CreateTunnel tcp: %v", err)
	}
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "HostUDP", Protocol: "udp", LocalPort: hostUDPLocal, ExternalPort: extHostUDP}); err != nil {
		t.Fatalf("host CreateTunnel udp: %v", err)
	}
	// 成员 Bob（玩家）创建两条隧道。
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP", Protocol: "tcp", LocalPort: bobTCPLocal, ExternalPort: extBobTCP}); err != nil {
		t.Fatalf("bob CreateTunnel tcp: %v", err)
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobUDP", Protocol: "udp", LocalPort: bobUDPLocal, ExternalPort: extBobUDP}); err != nil {
		t.Fatalf("bob CreateTunnel udp: %v", err)
	}
	// 等待各端快照可见且在线。
	hTCP := tunnelByOwnerAndName(t, host.mgr, nid, "HostTCP")
	hUDP := tunnelByOwnerAndName(t, host.mgr, nid, "HostUDP")
	bTCP := tunnelByOwnerAndName(t, host.mgr, nid, "BobTCP")
	bUDP := tunnelByOwnerAndName(t, host.mgr, nid, "BobUDP")
	for _, pair := range []struct {
		m   *Manager
		tt  protocol.Tunnel
		who string
	}{{host.mgr, hTCP, "host"}, {host.mgr, hUDP, "host"}, {host.mgr, bTCP, "host"}, {host.mgr, bUDP, "host"},
		{bob.mgr, hTCP, "bob"}, {bob.mgr, hUDP, "bob"}, {bob.mgr, bTCP, "bob"}, {bob.mgr, bUDP, "bob"},
		{charlie.mgr, hTCP, "charlie"}, {charlie.mgr, hUDP, "charlie"}, {charlie.mgr, bTCP, "charlie"}, {charlie.mgr, bUDP, "charlie"}} {
		waitTunnel(t, pair.m, nid, pair.tt.ServiceID.String(), 5*time.Second, pair.who+" sees tunnel online", func(tt protocol.Tunnel) bool { return tt.Online })
	}
	hst, _ := host.mgr.Status(nid)
	bstNow, _ := bob.mgr.Status(nid)
	cstNow, _ := charlie.mgr.Status(nid)

	// 1) 自有隧道不建立回环映射（请求者不得请求自己拥有的隧道）。
	tcpDialExpectFailure(t, loopbackAddr(hst.LoopbackIP, "tcp", extHostTCP))
	tcpDialExpectFailure(t, loopbackAddr(bstNow.LoopbackIP, "tcp", extBobTCP))

	// 2) TCP 矩阵：访客 Charlie → 房主隧道 / 成员隧道；房主 → 成员隧道；成员 → 房主隧道。
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extHostTCP), "charlie→host-tunnel")
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), "charlie→bob-member-tunnel")
	tcpEchoThrough(t, loopbackAddr(hst.LoopbackIP, "tcp", extBobTCP), "host→bob-member-tunnel")
	tcpEchoThrough(t, loopbackAddr(bstNow.LoopbackIP, "tcp", extHostTCP), "bob→host-tunnel")
	// 大一些的 TCP 数据（多读块）双向完整。
	big := strings.Repeat("0123456789abcdef", 4096) // 64 KiB
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), big)

	// 3) UDP 矩阵：访客 → 房主/成员 UDP；房主 → 成员 UDP；成员 → 房主 UDP；含超过单个数据报的分片载荷。
	//    回显前确认请求者 Charlie 的公开快照已同时看到两条 UDP 隧道在线且无 ListenErrors（监听对账无遗留错误）。
	waitTunnelsReady(t, charlie.mgr, nid, 5*time.Second, "charlie ready for initial UDP matrix (HostUDP+BobUDP online, no listen errors)", hUDP.ServiceID.String(), bUDP.ServiceID.String())
	udpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "udp", extHostUDP), []byte("charlie→host-udp-tunnel"))
	udpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "udp", extBobUDP), []byte("charlie→bob-udp-tunnel"))
	bigUDP := bytes.Repeat([]byte("U"), 5000) // 分片（max_datagram_size 默认 1200 → 5 片）
	udpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "udp", extBobUDP), bigUDP)
	udpEchoThrough(t, loopbackAddr(hst.LoopbackIP, "udp", extBobUDP), []byte("host→bob-udp-tunnel"))
	udpEchoThrough(t, loopbackAddr(bstNow.LoopbackIP, "udp", extHostUDP), []byte("bob→host-udp-tunnel"))

	// 4) 所有者本机目标不可达 → 请求者连接失败；所有者界面记录 LOCAL_CONNECT_FAILED（0x2007）。
	deadLocal := freePort(t, "tcp")
	deadExt := freePort(t, "tcp")
	deadSt, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "HostDead", Protocol: "tcp", LocalPort: deadLocal, ExternalPort: deadExt})
	if err != nil {
		t.Fatalf("create dead tunnel: %v", err)
	}
	var deadSID string
	for _, tt := range deadSt.Snapshot.Tunnels {
		if tt.Name == "HostDead" {
			deadSID = tt.ServiceID.String()
		}
	}
	waitTunnel(t, charlie.mgr, nid, deadSID, 5*time.Second, "charlie sees dead tunnel online", func(tt protocol.Tunnel) bool { return tt.Online })
	waitFor(t, 5*time.Second, "charlie loopback listener for dead tunnel", func() bool {
		conn, derr := net.DialTimeout("tcp4", loopbackAddr(cstNow.LoopbackIP, "tcp", deadExt), 200*time.Millisecond)
		if derr != nil {
			return false
		}
		// 连接会被接受后因本地拨号失败被重置/关闭；读到 EOF/错误即符合预期。
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 1)
		_, rerr := conn.Read(buf)
		_ = conn.Close()
		return rerr != nil
	})
	waitStatus(t, host.mgr, nid, 5*time.Second, "host records local connect failure", func(s NetworkStatus) bool {
		for _, re := range s.RelayErrors {
			if re.ServiceID == deadSID && re.Code == uint64(protocol.RelayErrLocalConnectFailed) && re.Text == "LOCAL_CONNECT_FAILED" {
				return true
			}
		}
		return false
	})

	// 5) 所有者停用 → 服务端以 RelayErrTunnelDisabled 重置活动请求者 TCP 流；请求者本地连接被关闭；重新启用后恢复。
	//    先建立一条长连接（不关闭），由 Charlie 经 Bob 的 TCP 隧道回显。
	live, derr := net.DialTimeout("tcp4", loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), 2*time.Second)
	if derr != nil {
		t.Fatalf("dial live tcp via bob tunnel: %v", derr)
	}
	_ = live.SetDeadline(time.Now().Add(4 * time.Second))
	if _, werr := live.Write([]byte("live")); werr != nil {
		t.Fatalf("live write: %v", werr)
	}
	lb := make([]byte, 4)
	if _, rerr := live.Read(lb); rerr != nil || string(lb) != "live" {
		t.Fatalf("live echo before disable: %q err=%v", lb, rerr)
	}
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, bTCP.ServiceID.String(), false); err != nil {
		t.Fatalf("bob disable BobTCP: %v", err)
	}
	_ = live.SetReadDeadline(time.Now().Add(4 * time.Second))
	_, rerr := live.Read(make([]byte, 16))
	if rerr == nil {
		t.Fatalf("live tcp should be reset/closed after owner disabled tunnel")
	}
	_ = live.Close()
	// 请求者侧记录被重置的原因（TUNNEL_DISABLED = 0x2009）。
	waitStatus(t, charlie.mgr, nid, 5*time.Second, "charlie records relay reset TUNNEL_DISABLED", func(s NetworkStatus) bool {
		for _, re := range s.RelayErrors {
			if re.ServiceID == bTCP.ServiceID.String() && re.Code == uint64(protocol.RelayErrTunnelDisabled) {
				return true
			}
		}
		return false
	})
	// 停用后映射撤销：Charlie 的旧监听端口不可再连；重新启用后恢复。
	tcpDialExpectFailure(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP))
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, bTCP.ServiceID.String(), true); err != nil {
		t.Fatalf("bob re-enable BobTCP: %v", err)
	}
	waitTunnel(t, charlie.mgr, nid, bTCP.ServiceID.String(), 5*time.Second, "BobTCP online again", func(tt protocol.Tunnel) bool { return tt.Online })
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), "after-reenable")

	// 6) 成员所有者关闭客户端（普通断线）：其隧道离线、请求者映射撤销、房主流量仍可用；重新上线自动恢复。
	_ = bob.mgr.Close()
	waitTunnel(t, host.mgr, nid, bTCP.ServiceID.String(), 5*time.Second, "host sees BobTCP offline", func(tt protocol.Tunnel) bool { return !tt.Online && tt.Enabled })
	waitTunnel(t, charlie.mgr, nid, bUDP.ServiceID.String(), 5*time.Second, "charlie sees BobUDP offline", func(tt protocol.Tunnel) bool { return !tt.Online })
	tcpDialExpectFailure(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP))
	// 成员离线期间房主隧道仍可用。
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extHostTCP), "host-still-up-while-bob-offline")
	waitTunnelsReady(t, charlie.mgr, nid, 5*time.Second, "charlie ready for HostUDP while bob offline", hUDP.ServiceID.String())
	udpEchoThroughDiag(t, loopbackAddr(cstNow.LoopbackIP, "udp", extHostUDP), []byte("host-udp-still-up"), tunnelDiagnostics(charlie.mgr, nid, hUDP.ServiceID.String(), bTCP.ServiceID.String(), bUDP.ServiceID.String()))

	// Bob 重新打开客户端（同一数据目录）并启动已启用网络：成员恢复（MEMBER_RESUME）、隧道恢复在线。
	bob.mgr = bob.openManager()
	bob.mgr.StartEnabled()
	waitOnline(t, bob.mgr, nid)
	// 请求者视角：Bob 重连后必须等 Charlie 的公开快照同时看到同一所有者的 BobTCP 与 BobUDP 均在线、且
	// 监听对账无 ListenErrors（UDP 回环监听可能刚重建或处于 sweep 重试中），而不是只等 BobTCP 一条。
	waitTunnelsReady(t, bob.mgr, nid, 6*time.Second, "bob own snapshot BobTCP+BobUDP online after bob restart", bTCP.ServiceID.String(), bUDP.ServiceID.String())
	waitTunnel(t, charlie.mgr, nid, bTCP.ServiceID.String(), 6*time.Second, "BobTCP online after bob restart", func(tt protocol.Tunnel) bool { return tt.Online })
	waitTunnelsReady(t, charlie.mgr, nid, 6*time.Second, "charlie snapshot BobTCP+BobUDP online after bob restart (no listen errors)", bTCP.ServiceID.String(), bUDP.ServiceID.String())
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), "bob-back-online")
	udpEchoThroughDiag(t, loopbackAddr(cstNow.LoopbackIP, "udp", extBobUDP), []byte("bob-udp-back-online"), tunnelDiagnostics(charlie.mgr, nid, bUDP.ServiceID.String(), bTCP.ServiceID.String(), hUDP.ServiceID.String()))

	// 7) 房主关闭客户端：房主隧道离线、成员看到 HostOnline=false；成员自有隧道仍可被其他成员访问；房主重开恢复。
	_ = host.mgr.Close()
	st, _ := charlie.mgr.Status(nid)
	waitStatus(t, charlie.mgr, nid, 5*time.Second, "charlie sees host offline", func(s NetworkStatus) bool { return !s.HostOnline && s.State == StateOnline })
	_ = st
	waitTunnel(t, bob.mgr, nid, hTCP.ServiceID.String(), 5*time.Second, "bob sees HostTCP offline", func(tt protocol.Tunnel) bool { return !tt.Online && tt.Enabled })
	waitTunnel(t, bob.mgr, nid, hUDP.ServiceID.String(), 5*time.Second, "bob sees HostUDP offline", func(tt protocol.Tunnel) bool { return !tt.Online })
	// 房主离线：Bob 自有隧道在线且可被 Charlie 访问（TCP/UDP）。
	waitTunnel(t, charlie.mgr, nid, bTCP.ServiceID.String(), 5*time.Second, "BobTCP stays online with host offline", func(tt protocol.Tunnel) bool { return tt.Online })
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extBobTCP), "member-tunnel-while-host-offline")
	waitTunnelsReady(t, charlie.mgr, nid, 5*time.Second, "charlie ready for BobUDP while host offline (no listen errors)", bUDP.ServiceID.String())
	udpEchoThroughDiag(t, loopbackAddr(cstNow.LoopbackIP, "udp", extBobUDP), []byte("member-udp-while-host-offline"), tunnelDiagnostics(charlie.mgr, nid, bUDP.ServiceID.String(), bTCP.ServiceID.String()))
	// 请求者（Bob）对房主隧道（离线）的映射已撤销。
	tcpDialExpectFailure(t, loopbackAddr(bstNow.LoopbackIP, "tcp", extHostTCP))

	// 房主重新打开（同一数据目录）并启动：NETWORK_OPEN 恢复宿主资料与自有隧道在线。
	host.mgr = host.openManager()
	host.mgr.StartEnabled()
	waitOnline(t, host.mgr, nid)
	hst2, _ := host.mgr.Status(nid)
	if hst2.Name != "测试网络" || len(hst2.Snapshot.Tunnels) < 4 {
		t.Fatalf("host recovered status wrong: name=%q tunnels=%d", hst2.Name, len(hst2.Snapshot.Tunnels))
	}
	waitStatus(t, charlie.mgr, nid, 6*time.Second, "charlie sees host online again", func(s NetworkStatus) bool { return s.HostOnline })
	waitTunnel(t, charlie.mgr, nid, hTCP.ServiceID.String(), 6*time.Second, "HostTCP online after host reconnect", func(tt protocol.Tunnel) bool { return tt.Online })
	// 同为房主所有者的两条隧道：HostTCP 与 HostUDP 都须在 Charlie 的公开快照中在线且无 ListenErrors 后再回显。
	waitTunnelsReady(t, host.mgr, nid, 6*time.Second, "host own snapshot HostTCP+HostUDP online after host restart", hTCP.ServiceID.String(), hUDP.ServiceID.String())
	waitTunnelsReady(t, charlie.mgr, nid, 6*time.Second, "charlie snapshot HostTCP+HostUDP online after host restart (no listen errors)", hTCP.ServiceID.String(), hUDP.ServiceID.String())
	tcpEchoThrough(t, loopbackAddr(cstNow.LoopbackIP, "tcp", extHostTCP), "host-tunnel-back")
	udpEchoThroughDiag(t, loopbackAddr(cstNow.LoopbackIP, "udp", extHostUDP), []byte("host-udp-back"), tunnelDiagnostics(charlie.mgr, nid, hUDP.ServiceID.String(), hTCP.ServiceID.String()))
}
