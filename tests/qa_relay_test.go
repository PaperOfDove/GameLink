package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func qaPattern(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((int(seed) + i*31 + i/251) & 0xff)
	}
	return b
}

// TestQA05_MultiOwnerTCP 端到端 TCP 中继：host/admin/player 的自有隧道都能被访客与其他成员（含房主）访问；
// 大包/多包/半关闭；自有隧道不建回环映射；本机目标缺失传播 LOCAL_CONNECT_FAILED；停用/所有者离线失败并恢复。
func TestQA05_MultiOwnerTCP(t *testing.T) {
	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA 多所有者 TCP")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	hostEcho := startQATCPEcho(t, "HOST")
	adminEcho := startQATCPEcho(t, "ADMIN")
	playerEcho := startQATCPEcho(t, "PLAYER")
	extH, extA, extP := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)
	hostSID := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-tcp", Protocol: "tcp", LocalPort: hostEcho.port, ExternalPort: extH})
	admin, _ := c.joinAs(t, "AdminTCPPC", newQAFP("qa/dev", "admin-tcp"), protocol.RoleAdmin)
	adminSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-tcp", Protocol: "tcp", LocalPort: adminEcho.port, ExternalPort: extA})
	player, _ := c.joinAs(t, "PlayerTCPPC", newQAFP("qa/dev", "player-tcp"), protocol.RolePlayer)
	playerSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-tcp", Protocol: "tcp", LocalPort: playerEcho.port, ExternalPort: extP})
	guest, _ := c.joinAs(t, "GuestTCPPC", newQAFP("qa/dev", "guest-tcp"), protocol.RoleGuest)
	for _, sid := range []string{hostSID, adminSID, playerSID} {
		qaWaitTunnelOnline(t, guest.mgr, c.nid, sid, 8*time.Second)
	}

	// 访客访问三位所有者的隧道（小包）。
	for _, tc := range []struct {
		ext    int
		banner string
	}{{extH, "HOST"}, {extA, "ADMIN"}, {extP, "PLAYER"}} {
		tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, tc.ext), tc.banner, []byte("small-via-guest-"+tc.banner))
	}
	// 其他成员/房主作为请求者访问非自有隧道。
	tcpEchoTaggedVia(t, loopbackAddr(t, admin.mgr, c.nid, extH), "HOST", []byte("admin→host"))
	tcpEchoTaggedVia(t, loopbackAddr(t, admin.mgr, c.nid, extP), "PLAYER", []byte("admin→player"))
	tcpEchoTaggedVia(t, loopbackAddr(t, player.mgr, c.nid, extH), "HOST", []byte("player→host"))
	tcpEchoTaggedVia(t, loopbackAddr(t, player.mgr, c.nid, extA), "ADMIN", []byte("player→admin"))
	tcpEchoTaggedVia(t, loopbackAddr(t, c.host.mgr, c.nid, extA), "ADMIN", []byte("host→admin"))
	tcpEchoTaggedVia(t, loopbackAddr(t, c.host.mgr, c.nid, extP), "PLAYER", []byte("host→player"))

	// 自有隧道不建立回环映射（所有者不得请求自己的隧道）。
	tcpExpectNoListener(t, loopbackAddr(t, c.host.mgr, c.nid, extH), 2*time.Second)
	tcpExpectNoListener(t, loopbackAddr(t, admin.mgr, c.nid, extA), 2*time.Second)
	tcpExpectNoListener(t, loopbackAddr(t, player.mgr, c.nid, extP), 2*time.Second)

	// 大包与多包：同一连接多轮往返 + 64 KiB + 200 KiB 载荷（逐字节校验）。
	bigAddr := loopbackAddr(t, guest.mgr, c.nid, extA)
	var conn net.Conn
	qaWaitFor(t, 6*time.Second, "dial admin tunnel", func() bool {
		cx, err := net.DialTimeout("tcp4", bigAddr, 250*time.Millisecond)
		if err != nil {
			return false
		}
		conn = cx
		return true
	})
	// banner
	{
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		br := make([]byte, 0, 8)
		one := make([]byte, 1)
		for {
			n, err := conn.Read(one)
			if n > 0 {
				if one[0] == '\n' {
					break
				}
				br = append(br, one[0])
			}
			if err != nil {
				t.Fatalf("read admin banner: %v", err)
			}
		}
		if string(br) != "ADMIN" {
			t.Fatalf("admin banner = %q", string(br))
		}
	}
	for i := 0; i < 4; i++ {
		msg := []byte("multi-round-" + string(rune('0'+i)))
		got := tcpRoundTrip(t, conn, msg, 5*time.Second)
		if !bytes.Equal(got, msg) {
			t.Fatalf("multi-round #%d mismatch", i)
		}
	}
	for _, n := range []int{64 * 1024, 200 * 1024} {
		payload := qaPattern(n, byte(n%251+1))
		got := tcpRoundTrip(t, conn, payload, 15*time.Second)
		if !bytes.Equal(got, payload) {
			t.Fatalf("large payload %d bytes echo mismatch", n)
		}
	}
	// 半关闭：客户端 FIN → 所有者本地目标收到 EOF → 回显后端关闭 → 请求者读到 EOF（不会挂起）。
	if tc, ok := conn.(*net.TCPConn); ok {
		if err := tc.CloseWrite(); err != nil {
			t.Fatalf("CloseWrite: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 16)
		for {
			_, rerr := conn.Read(buf)
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				t.Fatalf("half-close read on requester: %v (want EOF)", rerr)
			}
		}
	} else {
		t.Fatal("loopback connection is not *net.TCPConn")
	}
	_ = conn.Close()

	// 所有者本机目标缺失：请求者连接被关闭/失败，RelayErrors 记录 LOCAL_CONNECT_FAILED；不会挂起。
	missingLocal := freeTCPPort(t) // 没有监听
	extMissing := freeTCPPort(t)
	missingSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-missing-local", Protocol: "tcp", LocalPort: missingLocal, ExternalPort: extMissing})
	// 数据面同步屏障（v0.2.5 / LN-R024-01 同类）：先等访客公开快照看到 missingSID Online 且无 ListenErrors，
	// 再等其回环映射真正可拨号。快照 Online 先于 relay.syncNetwork 绑定监听可见；若单次 Dial 撞上尚未绑定的
	// 端口而失败，旧代码会静默跳过整个“写入/读取不得回显”检查，随后永远等不到从未发起的 LOCAL_CONNECT_FAILED。
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 6*time.Second, "guest snapshot sees missing-local tunnel online/no ListenErrors", missingSID)
	missConn := qaDialTCPReady(t, 6*time.Second, loopbackAddr(t, guest.mgr, c.nid, extMissing))
	_ = missConn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, werr := missConn.Write([]byte("into-the-void")); werr == nil {
		buf := make([]byte, 16)
		_, rerr := missConn.Read(buf)
		if rerr == nil {
			t.Fatal("tunnel with missing local target unexpectedly echoed data")
		}
	}
	_ = missConn.Close()
	qaWaitStatus(t, guest.mgr, c.nid, 6*time.Second, "guest records LOCAL_CONNECT_FAILED relay error", func(s client.NetworkStatus) bool {
		for _, re := range s.RelayErrors {
			if re.ServiceID == missingSID && re.Protocol == "tcp" && re.Code == uint64(protocol.RelayErrLocalConnectFailed) {
				return true
			}
		}
		return false
	})
	// 清理该隧道（管理员自有，可删）；删除后映射撤销。
	if _, err := admin.mgr.DeleteTunnel(qaOpCtx(t), c.nid, missingSID); err != nil {
		t.Fatalf("admin DeleteTunnel(missing-local): %v", err)
	}
	qaWaitTunnelGone(t, guest.mgr, c.nid, missingSID, 6*time.Second)
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, extMissing), 3*time.Second)

	// 所有者停用：监听撤销、连接失败；重新启用恢复。
	if _, err := admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, false); err != nil {
		t.Fatalf("admin disable own tunnel: %v", err)
	}
	qaWaitTunnel(t, guest.mgr, c.nid, adminSID, 6*time.Second, "admin tunnel offline (disabled)", func(tt protocol.Tunnel) bool { return !tt.Online && !tt.Enabled })
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, extA), 4*time.Second)
	if _, err := admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, true); err != nil {
		t.Fatalf("admin re-enable own tunnel: %v", err)
	}
	qaWaitTunnelOnline(t, guest.mgr, c.nid, adminSID, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extA), "ADMIN", []byte("after-admin-reenable"))

	// 所有者离线（真实退出）：其隧道映射撤销；其他所有者隧道（房主/玩家）不受影响；重启恢复。
	adminVisAddr := loopbackAddr(t, guest.mgr, c.nid, extA)
	admin.close()
	qaWaitTunnel(t, guest.mgr, c.nid, adminSID, 6*time.Second, "admin tunnel offline (owner offline)", func(tt protocol.Tunnel) bool { return !tt.Online && tt.Enabled })
	tcpExpectNoListener(t, adminVisAddr, 4*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extH), "HOST", []byte("host tunnel while admin offline"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extP), "PLAYER", []byte("player tunnel while admin offline"))
	admin.reopen("")
	if err := admin.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("admin StartNetwork after reopen: %v", err)
	}
	qaWaitStatus(t, admin.mgr, c.nid, 10*time.Second, "admin online after reopen", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && s.MyRole == protocol.RoleAdmin
	})
	qaWaitTunnelOnline(t, guest.mgr, c.nid, adminSID, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, admin.mgr, c.nid, extP), "PLAYER", []byte("admin back → player"))
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, extA), "ADMIN", []byte("admin back → guest"))
}

// TestQA05_MultiOwnerUDP 端到端 UDP 中继：host/admin/player 的 UDP 隧道被访客与其他成员访问；
// 小包/多包/同一 flow 多消息/分片重组（3000 与 5000 字节）；停用/所有者离线无回复；跨网络隔离。
func TestQA05_MultiOwnerUDP(t *testing.T) {
	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA 多所有者 UDP")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	hostEcho := startQAUDPEcho(t, "HOSTUDP:")
	adminEcho := startQAUDPEcho(t, "ADMINUDP:")
	playerEcho := startQAUDPEcho(t, "PLAYERUDP:")
	extH, extA, extP := freeUDPPort(t), freeUDPPort(t), freeUDPPort(t)
	hostSID := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-udp", Protocol: "udp", LocalPort: hostEcho.port, ExternalPort: extH})
	admin, _ := c.joinAs(t, "AdminUDPPC", newQAFP("qa/dev", "admin-udp"), protocol.RoleAdmin)
	adminSID := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-udp", Protocol: "udp", LocalPort: adminEcho.port, ExternalPort: extA})
	player, _ := c.joinAs(t, "PlayerUDPPC", newQAFP("qa/dev", "player-udp"), protocol.RolePlayer)
	playerSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-udp", Protocol: "udp", LocalPort: playerEcho.port, ExternalPort: extP})
	guest, _ := c.joinAs(t, "GuestUDPPC", newQAFP("qa/dev", "guest-udp"), protocol.RoleGuest)
	// 数据面同步屏障（v0.2.4）：每位请求者在自己的公开快照中同时看到全部 3 条 UDP 隧道 Enabled&&Online 且无
	// ListenErrors 后再发回显（快照状态可见可能先于 relay.syncNetwork 的监听对账完成；只等某一条隧道 online
	// 不足以保证请求者自己的回环监听已就绪）。回显超时预算仍为 8s/350ms/60ms，未放宽。
	udpAll := []string{hostSID, adminSID, playerSID}
	diagGuestUDP := qaTunnelDiag(guest.mgr, c.nid, udpAll...)
	diagAdminUDP := qaTunnelDiag(admin.mgr, c.nid, udpAll...)
	diagPlayerUDP := qaTunnelDiag(player.mgr, c.nid, udpAll...)
	diagHostUDP := qaTunnelDiag(c.host.mgr, c.nid, udpAll...)
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 8*time.Second, "guest snapshot sees all 3 UDP tunnels online/no ListenErrors before baseline echoes", udpAll...)
	qaWaitTunnelsReady(t, admin.mgr, c.nid, 8*time.Second, "admin snapshot sees all 3 UDP tunnels online/no ListenErrors before baseline echoes", udpAll...)
	qaWaitTunnelsReady(t, player.mgr, c.nid, 8*time.Second, "player snapshot sees all 3 UDP tunnels online/no ListenErrors before baseline echoes", udpAll...)
	qaWaitTunnelsReady(t, c.host.mgr, c.nid, 8*time.Second, "host snapshot sees all 3 UDP tunnels online/no ListenErrors before baseline echoes", udpAll...)

	// 访客访问三位所有者的 UDP 隧道；其它成员/房主作为请求者。
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extH), []byte("g→h"), []byte("HOSTUDP:g→h"), diagGuestUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extA), []byte("g→a"), []byte("ADMINUDP:g→a"), diagGuestUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extP), []byte("g→p"), []byte("PLAYERUDP:g→p"), diagGuestUDP)
	udpEchoVia(t, loopbackAddr(t, admin.mgr, c.nid, extH), []byte("a→h"), []byte("HOSTUDP:a→h"), diagAdminUDP)
	udpEchoVia(t, loopbackAddr(t, admin.mgr, c.nid, extP), []byte("a→p"), []byte("PLAYERUDP:a→p"), diagAdminUDP)
	udpEchoVia(t, loopbackAddr(t, player.mgr, c.nid, extH), []byte("p→h"), []byte("HOSTUDP:p→h"), diagPlayerUDP)
	udpEchoVia(t, loopbackAddr(t, player.mgr, c.nid, extA), []byte("p→a"), []byte("ADMINUDP:p→a"), diagPlayerUDP)
	udpEchoVia(t, loopbackAddr(t, c.host.mgr, c.nid, extA), []byte("h→a"), []byte("ADMINUDP:h→a"), diagHostUDP)
	udpEchoVia(t, loopbackAddr(t, c.host.mgr, c.nid, extP), []byte("h→p"), []byte("PLAYERUDP:h→p"), diagHostUDP)

	// 同一 UDP flow（同一本地套接字）连续多条消息、两个并发 flow。
	raddr, err := net.ResolveUDPAddr("udp4", loopbackAddr(t, guest.mgr, c.nid, extA))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	flow1, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer flow1.Close()
	flow2, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		t.Fatalf("dial udp 2: %v", err)
	}
	defer flow2.Close()
	buf := make([]byte, 65535)
	readReply := func(f *net.UDPConn, want []byte) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			_ = f.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
			n, rerr := f.Read(buf)
			if rerr == nil {
				if bytes.Equal(buf[:n], want) {
					return
				}
				t.Fatalf("udp reply = %q, want %q", buf[:n], want)
			}
		}
		t.Fatalf("udp flow timeout waiting reply for %q", want)
	}
	for i := 0; i < 3; i++ {
		msg := []byte("flow1-message-" + string(rune('A'+i)))
		if _, err := flow1.Write(msg); err != nil {
			t.Fatalf("flow1 write: %v", err)
		}
		readReply(flow1, append([]byte("ADMINUDP:"), msg...))
	}
	// 两个 flow 交错发送。
	for i := 0; i < 2; i++ {
		m1 := []byte("interleave-1-" + string(rune('0'+i)))
		m2 := []byte("interleave-2-" + string(rune('0'+i)))
		if _, err := flow1.Write(m1); err != nil {
			t.Fatalf("flow1 write: %v", err)
		}
		if _, err := flow2.Write(m2); err != nil {
			t.Fatalf("flow2 write: %v", err)
		}
		readReply(flow1, append([]byte("ADMINUDP:"), m1...))
		readReply(flow2, append([]byte("ADMINUDP:"), m2...))
	}

	// 分片/重组：3000 字节（约 3 片）与 5000 字节（约 5 片）载荷，双向都要重组。
	for _, n := range []int{3000, 5000} {
		payload := qaPattern(n, byte(n%200+3))
		want := append([]byte("PLAYERUDP:"), payload...)
		udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extP), payload, want, diagGuestUDP)
	}
	// 同时经房主隧道的大载荷（另一所有者连接），校验隔离。
	big := qaPattern(4000, 77)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extH), big, append([]byte("HOSTUDP:"), big...), diagGuestUDP)

	// 所有者停用 UDP 隧道：请求者侧映射撤销、无回复、本机回显后端不再被触达；启用后恢复。
	adminEchoHits := adminEcho.hits.Load()
	if _, err := admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, false); err != nil {
		t.Fatalf("admin disable udp tunnel: %v", err)
	}
	qaWaitTunnel(t, guest.mgr, c.nid, adminSID, 6*time.Second, "admin udp offline (disabled)", func(tt protocol.Tunnel) bool { return !tt.Online && !tt.Enabled })
	// 负向断言由 udpExpectNoReply 的完整观察循环（1.3s 内反复发送均不得有回复）+ 后端命中计数不变共同保证；
	// 不再在等待快照离线后追加固定 sleep（它既不构成同步点，也只增加耗时）。
	udpExpectNoReply(t, loopbackAddr(t, guest.mgr, c.nid, extA), []byte("must-not-arrive"), 1300*time.Millisecond)
	if adminEcho.hits.Load() != adminEchoHits {
		t.Fatal("disabled UDP tunnel still delivered datagrams to owner backend")
	}
	if _, err := admin.mgr.SetTunnelEnabled(qaOpCtx(t), c.nid, adminSID, true); err != nil {
		t.Fatalf("admin re-enable udp tunnel: %v", err)
	}
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 6*time.Second, "guest snapshot sees admin UDP tunnel online/no ListenErrors after re-enable", adminSID)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extA), []byte("udp-back"), []byte("ADMINUDP:udp-back"), diagGuestUDP)

	// 所有者离线（真实退出）：管理员/房主 UDP 隧道不可用；玩家隧道仍可用；重启恢复。
	admin.close()
	qaWaitTunnel(t, guest.mgr, c.nid, adminSID, 6*time.Second, "admin udp offline (owner offline)", func(tt protocol.Tunnel) bool { return !tt.Online && tt.Enabled })
	// 在确认离线后立即采样后端命中数，再在完整负向观察循环结束核对未增加（原固定 sleep 反而可能掩盖采样前到达的包）。
	hitsBefore := adminEcho.hits.Load()
	udpExpectNoReply(t, loopbackAddr(t, guest.mgr, c.nid, extA), []byte("admin-offline-udp"), 1300*time.Millisecond)
	if adminEcho.hits.Load() != hitsBefore {
		t.Fatal("offline admin's UDP tunnel still delivered datagrams")
	}
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 6*time.Second, "guest snapshot sees host/player UDP tunnels online/no ListenErrors while admin offline", hostSID, playerSID)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extP), []byte("player-while-admin-off"), []byte("PLAYERUDP:player-while-admin-off"), diagGuestUDP)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extH), []byte("host-while-admin-off"), []byte("HOSTUDP:host-while-admin-off"), diagGuestUDP)
	admin.reopen("")
	if err := admin.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("admin StartNetwork after reopen: %v", err)
	}
	qaWaitStatus(t, admin.mgr, c.nid, 10*time.Second, "admin online after reopen (udp)", func(s client.NetworkStatus) bool {
		return s.State == client.StateOnline && s.Connected && s.MyRole == protocol.RoleAdmin
	})
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 8*time.Second, "guest snapshot sees admin UDP tunnel online/no ListenErrors after admin reopen", adminSID)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, c.nid, extA), []byte("udp-after-admin-back"), []byte("ADMINUDP:udp-after-admin-back"), diagGuestUDP)

	// 跨网络隔离：第二个网络（同一服务端/同一房主客户端）的 UDP 隧道对第一网络的访客不可见/不可达。
	net2 := c.host.createNetwork("QA UDP 第二网络")
	nid2 := net2.NetworkID
	echo2 := startQAUDPEcho(t, "NET2UDP:")
	ext2 := freeUDPPortNotIn(t, extH, extA, extP)
	mustCreateTunnel(t, c.host.mgr, nid2, client.TunnelInput{Name: "host2-udp", Protocol: "udp", LocalPort: echo2.port, ExternalPort: ext2})
	host2SID := hostSIDFor(t, c.host.mgr, nid2)
	qaWaitTunnelOnline(t, c.host.mgr, nid2, host2SID, 6*time.Second)
	gst := qaStatus(t, guest.mgr, c.nid)
	if len(gst.Snapshot.Tunnels) != 3 {
		t.Fatalf("guest net1 snapshot has %d tunnels, want 3 (net2 tunnels must not leak)", len(gst.Snapshot.Tunnels))
	}
	if _, has := qaTunnel(gst, host2SID); has {
		t.Fatal("net2 tunnel leaked into net1 member snapshot")
	}
	hits2 := echo2.hits.Load()
	udpExpectNoReply(t, net.JoinHostPort(gst.LoopbackIP, itoaInt(ext2)), []byte("cross-network"), 1200*time.Millisecond)
	if echo2.hits.Load() != hits2 {
		t.Fatal("cross-network UDP datagram reached net2 backend via net1 client")
	}
	// 让同一访客客户端加入第二网络（成为其成员）后经第二网络的回环地址访问该 UDP 隧道，证明隧道本身可用。
	inv2u := qaInvite(t, c.host.mgr, nid2, client.TTL1DaySeconds)
	st2u := guest.importInvite(inv2u.Code)
	if st2u.MyRole != protocol.RoleGuest || st2u.NetworkID != nid2 {
		t.Fatalf("guest join net2 wrong: %+v", st2u)
	}
	qaWaitTunnelsReady(t, guest.mgr, nid2, 6*time.Second, "guest snapshot sees net2 UDP tunnel online/no ListenErrors before echo", host2SID)
	udpEchoVia(t, loopbackAddr(t, guest.mgr, nid2, ext2), []byte("net2-own"), []byte("NET2UDP:net2-own"), qaTunnelDiag(guest.mgr, nid2, host2SID))
}

func itoaInt(n int) string {
	return strconv.Itoa(n)
}

func hostSIDFor(t *testing.T, m *client.Manager, nid string) string {
	t.Helper()
	st := qaStatus(t, m, nid)
	for _, tt := range st.Snapshot.Tunnels {
		if tt.OwnerType == "host" {
			return tt.ServiceID.String()
		}
	}
	t.Fatalf("no host tunnel in network %s", qaShort(nid))
	return ""
}

// ---- 原始协议中继拒绝/错误码测试 ----

func rawStreamExchange(t *testing.T, requester, owner *rawClient, nid protocol.NetworkID, sid protocol.ServiceID, reqPayload, respPayload []byte) {
	t.Helper()
	st := requester.openRelayStream(t, nid, sid, "tcp")
	hst, hello := owner.acceptRelayStream(t, 5*time.Second)
	if hello.NetworkID != nid || hello.ServiceID != sid || hello.Protocol != "tcp" {
		t.Fatalf("STREAM_HELLO delivered to owner wrong: %+v", hello)
	}
	if _, err := st.Write(reqPayload); err != nil {
		t.Fatalf("requester stream write: %v", err)
	}
	got := make([]byte, len(reqPayload))
	_ = hst.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(hst, got); err != nil {
		t.Fatalf("owner stream read: %v", err)
	}
	if !bytes.Equal(got, reqPayload) {
		t.Fatalf("owner received %q, want %q", got, reqPayload)
	}
	if _, err := hst.Write(respPayload); err != nil {
		t.Fatalf("owner stream write: %v", err)
	}
	back := make([]byte, len(respPayload))
	_ = st.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(st, back); err != nil {
		t.Fatalf("requester stream read: %v", err)
	}
	if !bytes.Equal(back, respPayload) {
		t.Fatalf("requester received %q, want %q", back, respPayload)
	}
	_ = st.Close()
	_ = hst.Close()
}

func rawOpenStreamWithPreamble(t *testing.T, c *rawClient, f protocol.Frame) *quic.Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("OpenStreamSync: %v", err)
	}
	if err := protocol.WriteFrame(st, f); err != nil {
		t.Fatalf("write preamble frame: %v", err)
	}
	return st
}

// TestQA05_RawRelayRejections 用原始协议直接打开中继流，验证服务端按下表顺序重置：
// 未绑定/跨网络/自有 → FORBIDDEN；前导非法 → PROTOCOL_ERROR；未知/协议不符 → SERVICE_NOT_FOUND；
// 访客保留 → GUEST_RETAINED；锁 → TUNNEL_LOCKED；配额 → QUOTA_DISABLED；停用 → TUNNEL_DISABLED；所有者离线 → OWNER_OFFLINE。
func TestQA05_RawRelayRejections(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 原始中继拒绝")
	hostTcp := qaNewServiceID(t)
	rawCreateTunnel(t, f.host, f.nid, hostTcp, "host-tcp", "tcp", 27001, 47001)
	hostUdp := qaNewServiceID(t)
	rawCreateTunnel(t, f.host, f.nid, hostUdp, "host-udp", "udp", 27002, 47002)

	admin := f.join(t, "admin-relay", protocol.RoleAdmin)
	player := f.join(t, "player-relay", protocol.RolePlayer)
	playerTcp := qaNewServiceID(t)
	rawCreateTunnel(t, player.c, f.nid, playerTcp, "player-tcp", "tcp", 27003, 47003)
	playerUdp := qaNewServiceID(t)
	rawCreateTunnel(t, player.c, f.nid, playerUdp, "player-udp", "udp", 27004, 47004)
	guest := f.join(t, "guest-relay", protocol.RoleGuest)

	// ---- 允许路径：访客/玩家 → 房主隧道；管理员 → 房主隧道；房主 → 玩家隧道 ----
	rawStreamExchange(t, guest.c, f.host, f.nid, hostTcp, []byte("guest→host"), []byte("host→guest"))
	rawStreamExchange(t, player.c, f.host, f.nid, hostTcp, []byte("player→host"), []byte("host→player"))
	rawStreamExchange(t, admin.c, f.host, f.nid, hostTcp, []byte("admin→host"), []byte("host→admin"))
	// 管理员作为所有者接受玩家/访客的流。
	rawStreamExchange(t, guest.c, player.c, f.nid, playerTcp, []byte("guest→player"), []byte("player→guest"))
	rawStreamExchange(t, admin.c, player.c, f.nid, playerTcp, []byte("admin→player"), []byte("player→admin"))
	// 房主作为请求者访问玩家隧道。
	rawStreamExchange(t, f.host, player.c, f.nid, playerTcp, []byte("host→player"), []byte("player→host"))

	// ---- 自有隧道：请求者==所有者 → FORBIDDEN；对 UDP 隧道用 tcp 前导 → SERVICE_NOT_FOUND（顺序 3 先于 4）----
	st := player.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrForbidden)
	st = player.c.openRelayStream(t, f.nid, playerUdp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
	// 所有者连接不应收到被拒请求的流。
	player.c.expectNoRelayStream(t, 300*time.Millisecond)

	// ---- 前导非法/协议字段/未知服务/跨网络 ----
	st = rawOpenStreamWithPreamble(t, guest.c, protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte("{not-json")})
	readExpectStreamReset(t, st, protocol.RelayErrProtocolError)
	st = rawOpenStreamWithPreamble(t, guest.c, protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte(`{"network_id":"` + f.nid.String() + `","service_id":"` + hostTcp.String() + `","protocol":"udp"}`)})
	readExpectStreamReset(t, st, protocol.RelayErrProtocolError)
	st = rawOpenStreamWithPreamble(t, guest.c, protocol.Frame{Type: protocol.TypeEventNetworkState, Payload: []byte(`{}`)})
	readExpectStreamReset(t, st, protocol.RelayErrProtocolError)
	st = rawOpenStreamWithPreamble(t, guest.c, protocol.Frame{Type: protocol.TypeStreamHello, Payload: bytes.Repeat([]byte("A"), 1100)})
	readExpectStreamReset(t, st, protocol.RelayErrProtocolError)
	// 未知 service（合法 TCP 前导）。
	st = guest.c.openRelayStream(t, f.nid, qaNewServiceID(t), "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
	// 对 UDP 隧道的 tcp 请求 → SERVICE_NOT_FOUND。
	st = guest.c.openRelayStream(t, f.nid, hostUdp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
	// 跨网络：guest 属 net1，用另一 network_id 请求 → FORBIDDEN（即使该网络存在/不存在）。
	otherNid := qaNewNetworkID(t)
	st = guest.c.openRelayStream(t, otherNid, hostTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrForbidden)
	host2 := env.dialRaw(t)
	host2.hostLogin(env)
	callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: otherNid, Name: "QA 跨网中继网络", DeviceName: "RawHost2PC"})
	host2Tun := qaNewServiceID(t)
	rawCreateTunnel(t, host2, otherNid, host2Tun, "host2-tcp", "tcp", 27101, 47101)
	st = guest.c.openRelayStream(t, otherNid, host2Tun, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrForbidden)
	host2.expectNoRelayStream(t, 300*time.Millisecond)
	if len(rawGet(t, host2, otherNid).Tunnels) != 1 {
		t.Fatal("net2 state changed by foreign requester")
	}

	// ---- 停用 → TUNNEL_DISABLED；重新启用可路由 ----
	rawSetEnabled(t, player.c, f.nid, playerTcp, false)
	st = guest.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrTunnelDisabled)
	player.c.expectNoRelayStream(t, 250*time.Millisecond)
	rawSetEnabled(t, player.c, f.nid, playerTcp, true)

	// ---- 锁定 → TUNNEL_LOCKED（优先于停用）；锁 + 停用仍报 TUNNEL_LOCKED；解锁后停用报 TUNNEL_DISABLED ----
	callOK[protocol.NetworkData](t, admin.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: playerTcp})
	st = guest.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrTunnelLocked)
	st = guest.c.openRelayStream(t, f.nid, playerUdp, "tcp") // 协议不符仍先报 SERVICE_NOT_FOUND
	readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
	player.c.expectNoRelayStream(t, 250*time.Millisecond)
	// 被锁隧道所有者仍可停用；停用后请求者仍得到 TUNNEL_LOCKED（锁优先于 enabled）。
	rawSetEnabled(t, player.c, f.nid, playerTcp, false)
	st = guest.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrTunnelLocked)
	// 房主解锁（admin 级锁）。
	callOK[protocol.NetworkData](t, f.host, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: playerTcp})
	st = guest.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrTunnelDisabled)
	rawSetEnabled(t, player.c, f.nid, playerTcp, true)
	rawStreamExchange(t, guest.c, player.c, f.nid, playerTcp, []byte("after-unlock"), []byte("player-after-unlock"))

	// ---- 配额禁用 → QUOTA_DISABLED：提升玩家为管理员建 3 条后降玩家（最新 2 条免配额，较早者 quota_disabled）----
	q := f.join(t, "quota-relay", protocol.RoleAdmin)
	qTuns := []protocol.ServiceID{qaNewServiceID(t), qaNewServiceID(t), qaNewServiceID(t)}
	for i, sid := range qTuns {
		rawCreateTunnel(t, q.c, f.nid, sid, "q-tun-"+string(rune('A'+i)), "tcp", 27200+i, 47200+i)
	}
	time.Sleep(1100 * time.Millisecond)
	f.setRole(t, q, protocol.RolePlayer)
	qst := rawGet(t, f.host, f.nid)
	var quotaSID, freeSID protocol.ServiceID
	for _, tt := range qst.Tunnels {
		if tt.OwnerID != q.mid {
			continue
		}
		if tt.QuotaDisabled {
			quotaSID = tt.ServiceID
		} else if tt.Online {
			freeSID = tt.ServiceID
		}
	}
	if quotaSID.IsZero() || freeSID.IsZero() {
		t.Fatalf("expected one quota-disabled and one online free tunnel for q: %+v", qst.Tunnels)
	}
	st = guest.c.openRelayStream(t, f.nid, quotaSID, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrQuotaDisabled)
	q.c.expectNoRelayStream(t, 250*time.Millisecond)
	// 免配额且在线的那条可正常中继（q 作为所有者）。
	rawStreamExchange(t, guest.c, q.c, f.nid, freeSID, []byte("→free-quota"), []byte("free-quota→"))

	// ---- 访客保留 → GUEST_RETAINED ----
	g2 := f.join(t, "guestrelay-retained", protocol.RolePlayer)
	gTun := qaNewServiceID(t)
	rawCreateTunnel(t, g2.c, f.nid, gTun, "g2-tun", "tcp", 27301, 47301)
	f.setRole(t, g2, protocol.RoleGuest)
	st = guest.c.openRelayStream(t, f.nid, gTun, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrGuestRetained)
	g2.c.expectNoRelayStream(t, 250*time.Millisecond)
	// 访客保留隧道所有者自己请求 → 自有检查先于保留：FORBIDDEN。
	st = g2.c.openRelayStream(t, f.nid, gTun, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrForbidden)

	// ---- 所有者离线 → OWNER_OFFLINE ----
	_ = player.c.conn.CloseWithError(0, "qa: player owner offline")
	qaWaitFor(t, 5*time.Second, "player offline", func() bool {
		m, ok := rawFindMember(rawGet(t, f.host, f.nid), player.mid)
		return ok && !m.Online
	})
	st = guest.c.openRelayStream(t, f.nid, playerTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrOwnerOffline)

	// 房主连接断开 → 房主隧道 OWNER_OFFLINE；成员自有隧道仍可中继（由恢复的 player 所有者接受）。
	_ = f.host.conn.CloseWithError(0, "qa: raw host offline")
	qaWaitFor(t, 5*time.Second, "host offline", func() bool {
		return !rawGet(t, admin.c, f.nid).Host.Online
	})
	player.c = player.memberConn(t)
	st = guest.c.openRelayStream(t, f.nid, hostTcp, "tcp")
	readExpectStreamReset(t, st, protocol.RelayErrOwnerOffline)
	rawStreamExchange(t, guest.c, player.c, f.nid, playerTcp, []byte("host-off-guest→player"), []byte("host-off-player→guest"))
	rawStreamExchange(t, admin.c, player.c, f.nid, playerTcp, []byte("host-off-admin→player"), []byte("host-off-player→admin"))
}

// TestQA05_RawUDPWire 用原始协议直接发送 UDP 数据报（绕过 client 的分片/flow 实现），
// 验证逐跳 flow_id/route_id 改写、回程改写回请求者 flow_id、分片透传、跨网络/自有隧道/锁定静默丢弃、防路由伪造。
// 该测试使用独立的空环境（无真实客户端监听回环端口）。
func TestQA05_RawUDPWire(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 原始 UDP 线协议")
	hostUDP := qaNewServiceID(t)
	rawCreateTunnel(t, f.host, f.nid, hostUDP, "host-udp", "udp", 28001, 48001)
	a := f.join(t, "udp-a", protocol.RoleGuest)
	b := f.join(t, "udp-b", protocol.RolePlayer)
	bUDP := qaNewServiceID(t)
	rawCreateTunnel(t, b.c, f.nid, bUDP, "b-udp", "udp", 28002, 48002)
	// 清空可能残留的事件/控制帧（UDP 走数据报通道，与控制流无关）。

	// ---- A（请求者）→ 房主隧道：host 收到 route_id（服务器分配、非零、!= A 的 flow_id），回显后 A 收到原 flow_id ----
	if err := qaDatagram(a.c.conn, f.nid, hostUDP, 101, 1, []byte("A→host")); err != nil {
		t.Fatalf("A SendDatagram: %v", err)
	}
	h1, payload1, err := qaReceiveDatagram(f.host.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("host ReceiveDatagram: %v", err)
	}
	if h1.FlowID == 0 || h1.MsgID != 1 || h1.ServiceID != hostUDP || h1.NetworkID != f.nid || string(payload1) != "A→host" {
		t.Fatalf("host received header/payload wrong: %+v %q", h1, payload1)
	}
	routeA := h1.FlowID
	// host 回复：原样回显 routeA 作为 flow_id。
	if err := qaDatagram(f.host.conn, f.nid, hostUDP, routeA, 1, []byte("host→A")); err != nil {
		t.Fatalf("host SendDatagram reply: %v", err)
	}
	ha, pa, err := qaReceiveDatagram(a.c.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("A ReceiveDatagram: %v", err)
	}
	if ha.FlowID != 101 || ha.MsgID != 1 || ha.ServiceID != hostUDP || string(pa) != "host→A" {
		t.Fatalf("A received header/payload wrong: %+v %q (want flow_id=101)", ha, pa)
	}

	// ---- B（另一请求者）→ 同一房主隧道：独立 route_id（与 A 不同）；host 回复 routeB → B 收到其原 flow_id=202/msg 5 ----
	if err := qaDatagram(b.c.conn, f.nid, hostUDP, 202, 5, []byte("B→host")); err != nil {
		t.Fatalf("B SendDatagram: %v", err)
	}
	h2, payload2, err := qaReceiveDatagram(f.host.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("host ReceiveDatagram (B): %v", err)
	}
	if h2.FlowID == 0 || h2.FlowID == routeA || h2.MsgID != 5 || string(payload2) != "B→host" {
		t.Fatalf("host received B header wrong: %+v %q (routeA=%d)", h2, payload2, routeA)
	}
	routeB := h2.FlowID
	if err := qaDatagram(f.host.conn, f.nid, hostUDP, routeB, 5, []byte("host→B")); err != nil {
		t.Fatalf("host SendDatagram reply B: %v", err)
	}
	hb, pb, err := qaReceiveDatagram(b.c.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("B ReceiveDatagram: %v", err)
	}
	if hb.FlowID != 202 || hb.MsgID != 5 || string(pb) != "host→B" {
		t.Fatalf("B received header/payload wrong: %+v %q (want flow_id=202)", hb, pb)
	}

	// ---- 防伪造：A 发送携带 routeB 的数据报 → 服务端按请求者处理并分配新 route（不能冒充 B 的路由）----
	if err := qaDatagram(a.c.conn, f.nid, hostUDP, routeB, 9, []byte("spoof-B-route")); err != nil {
		t.Fatalf("A spoof SendDatagram: %v", err)
	}
	h3, payload3, err := qaReceiveDatagram(f.host.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("host ReceiveDatagram (spoof): %v", err)
	}
	if h3.FlowID == routeB || h3.FlowID == routeA || h3.FlowID == 0 || string(payload3) != "spoof-B-route" {
		t.Fatalf("spoofed flow_id was not rewritten to a fresh route: %+v %q (routeA=%d routeB=%d)", h3, payload3, routeA, routeB)
	}
	// host 向 routeB 回复仍只到 B；A 不应收到（先读 A 应超时）。
	if err := qaDatagram(f.host.conn, f.nid, hostUDP, routeB, 10, []byte("reply-routeB-only-B")); err != nil {
		t.Fatalf("host reply routeB: %v", err)
	}
	hb2, pb2, err := qaReceiveDatagram(b.c.conn, 4*time.Second)
	if err != nil || hb2.FlowID != 202 || string(pb2) != "reply-routeB-only-B" {
		t.Fatalf("B did not receive its route reply: %+v %q err=%v", hb2, pb2, err)
	}
	if hx, px, err := qaReceiveDatagram(a.c.conn, 350*time.Millisecond); err == nil {
		t.Fatalf("A unexpectedly received B's route reply: %+v %q", hx, px)
	}

	// ---- 自有隧道：B（player，自有 bUDP）向自己的隧道发数据报 → 服务端按所有者方向查路由表不匹配 → 静默丢弃 ----
	if err := qaDatagram(b.c.conn, f.nid, bUDP, 303, 1, []byte("self-tunnel")); err != nil {
		t.Fatalf("B self SendDatagram: %v", err)
	}
	if hx, px, err := qaReceiveDatagram(b.c.conn, 400*time.Millisecond); err == nil {
		t.Fatalf("self-owned UDP tunnel datagram was routed: %+v %q", hx, px)
	}

	// ---- 跨网络：A 用另一 network_id 向 hostUDP 发数据报 → 静默丢弃（host 不应收到）----
	if err := qaDatagram(a.c.conn, qaNewNetworkID(t), hostUDP, 404, 2, []byte("foreign-network")); err != nil {
		t.Fatalf("A foreign SendDatagram: %v", err)
	}
	if hx, px, err := qaReceiveDatagram(f.host.conn, 400*time.Millisecond); err == nil {
		t.Fatalf("cross-network UDP datagram was delivered to host owner: %+v %q", hx, px)
	}

	// ---- 锁定静默丢弃：管理员锁 B 的 UDP 隧道 → A 作为请求者发送 → B 收不到；解锁后恢复 ----
	callOK[protocol.NetworkData](t, a.c, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: f.nid}) // 仅确认 A 读取正常
	// 锁需要管理员：让 A 拥有管理员角色（guest→admin 由房主提升；为不改变前面语义，此处将 A 提升为管理员）。
	f.setRole(t, a, protocol.RoleAdmin)
	callOK[protocol.NetworkData](t, a.c, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: f.nid, ServiceID: bUDP})
	if err := qaDatagram(a.c.conn, f.nid, bUDP, 606, 1, []byte("locked-udp")); err != nil {
		t.Fatalf("A SendDatagram (locked): %v", err)
	}
	if hx, px, err := qaReceiveDatagram(b.c.conn, 400*time.Millisecond); err == nil {
		t.Fatalf("locked UDP tunnel still delivered datagram: %+v %q", hx, px)
	}
	callOK[protocol.NetworkData](t, a.c, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: f.nid, ServiceID: bUDP})
	if err := qaDatagram(a.c.conn, f.nid, bUDP, 707, 1, []byte("A→B-udp")); err != nil {
		t.Fatalf("A SendDatagram (B tunnel): %v", err)
	}
	hb3, pb3, err := qaReceiveDatagram(b.c.conn, 4*time.Second)
	if err != nil {
		t.Fatalf("B ReceiveDatagram after unlock: %v", err)
	}
	if hb3.FlowID == 0 || hb3.FlowID == 707 || string(pb3) != "A→B-udp" || hb3.ServiceID != bUDP {
		t.Fatalf("B received A's requester datagram with wrong route header: %+v %q", hb3, pb3)
	}
	if err := qaDatagram(b.c.conn, f.nid, bUDP, hb3.FlowID, 1, []byte("B→A-udp")); err != nil {
		t.Fatalf("B reply SendDatagram: %v", err)
	}
	ha3, pa3, err := qaReceiveDatagram(a.c.conn, 4*time.Second)
	if err != nil || ha3.FlowID != 707 || ha3.ServiceID != bUDP || string(pa3) != "B→A-udp" {
		t.Fatalf("A did not receive rewritten reply from B tunnel: %+v %q err=%v", ha3, pa3, err)
	}

	// ---- 分片透传：A 发送 3000 字节（约 3 片）→ host 收到各分片，同 route/msg_id，重组后等于原文 ----
	big := qaPattern(3000, 9)
	chunks, err := protocol.FragmentUDP(protocol.DatagramHeader{Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP, FlowID: 505, MsgID: 7, FragIndex: 0, FragCount: 1, ServiceID: hostUDP, NetworkID: f.nid}, big, protocol.MaxRelayDatagramSize)
	if err != nil {
		t.Fatalf("FragmentUDP: %v", err)
	}
	if len(chunks) < 3 {
		t.Fatalf("3000-byte payload fragmented into %d packets, want >= 3", len(chunks))
	}
	for _, pkt := range chunks {
		if err := a.c.conn.SendDatagram(pkt); err != nil {
			t.Fatalf("A SendDatagram(chunk): %v", err)
		}
	}
	reassembled := make([]byte, len(big))
	var routeFrag uint32
	for i, pkt := range chunks {
		_ = pkt
		hf, pf, rerr := qaReceiveDatagram(f.host.conn, 4*time.Second)
		if rerr != nil {
			t.Fatalf("host ReceiveDatagram fragment %d: %v", i, rerr)
		}
		if hf.MsgID != 7 || hf.FragCount != uint16(len(chunks)) || int(hf.FragIndex) != i || hf.ServiceID != hostUDP {
			t.Fatalf("fragment %d header wrong: %+v (fragCount=%d)", i, hf, len(chunks))
		}
		if i == 0 {
			routeFrag = hf.FlowID
			if routeFrag == 0 || routeFrag == 505 {
				t.Fatalf("fragmented flow route_id = %d, want fresh non-zero route", routeFrag)
			}
		} else if hf.FlowID != routeFrag {
			t.Fatalf("fragment %d route_id = %d, want same %d", i, hf.FlowID, routeFrag)
		}
		copy(reassembled[int(hf.FragIndex)*protocol.MaxUDPChunkSize:], pf)
	}
	if !bytes.Equal(reassembled[:len(big)], big) {
		t.Fatal("fragmented UDP payload reassembly mismatch at owner side")
	}
}

// TestQA05_LocalTargetOnlyLoopback 验证所有者只拨号 127.0.0.1:<本地登记端口>：
// 本地端口若只在 127.0.0.2 上监听，经中继访问应失败且该后端不被触达（不会拨号其它地址）。
func TestQA05_LocalTargetOnlyLoopback(t *testing.T) {
	// 在 127.0.0.2 上启动 TCP 金丝雀。
	ln, err := net.Listen("tcp4", "127.0.0.2:0")
	if err != nil {
		t.Skipf("cannot bind 127.0.0.2 on this host: %v", err)
	}
	defer ln.Close()
	var hits int32
	done := make(chan struct{})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				close(done)
				return
			}
			hits++
			_ = c.Close()
		}
	}()
	defer func() { _ = ln.Close(); <-done }()
	canaryPort := ln.Addr().(*net.TCPAddr).Port

	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA 本机目标限制")
	admin, _ := c.joinAs(t, "AdminTargetPC", newQAFP("qa/dev", "admin-target"), protocol.RoleAdmin)
	ext := freeTCPPort(t)
	sid := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "canary-tunnel", Protocol: "tcp", LocalPort: canaryPort, ExternalPort: ext})
	guest, _ := c.joinAs(t, "GuestTargetPC", newQAFP("qa/dev", "guest-target"), protocol.RoleGuest)
	// 同 TestQA05_MultiOwnerTCP：快照 Online 不足以证明访客回环映射已绑定；等 data-plane 就绪并重试拨号直到映射可连接，
	// 不把瞬时连接失败当作“canary 未被触达”的通过依据，也不跳过本应发起的请求/RelayErrors 断言。
	qaWaitTunnelsReady(t, guest.mgr, c.nid, 8*time.Second, "guest snapshot sees canary tunnel online/no ListenErrors", sid)
	addr := loopbackAddr(t, guest.mgr, c.nid, ext)
	cx := qaDialTCPReady(t, 6*time.Second, addr)
	_ = cx.SetDeadline(time.Now().Add(4 * time.Second))
	_, _ = cx.Write([]byte("should-not-reach-127.0.0.2"))
	buf := make([]byte, 8)
	_, rerr := cx.Read(buf)
	if rerr == nil {
		t.Fatal("relay unexpectedly reached a service bound only to 127.0.0.2")
	}
	_ = cx.Close()
	qaWaitStatus(t, guest.mgr, c.nid, 6*time.Second, "relay error LOCAL_CONNECT_FAILED for 127.0.0.2-only target", func(s client.NetworkStatus) bool {
		for _, re := range s.RelayErrors {
			if re.ServiceID == sid && re.Code == uint64(protocol.RelayErrLocalConnectFailed) {
				return true
			}
		}
		return false
	})
	time.Sleep(150 * time.Millisecond)
	if hits != 0 {
		t.Fatalf("owner dialed non-loopback 127.0.0.2 canary (%d hits); must only dial 127.0.0.1:<local_port>", hits)
	}
}

var _ = errors.Is

func tryAcceptRelayStream(t *testing.T, c *rawClient, timeout time.Duration) (*quic.Stream, protocol.StreamHello, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := c.conn.AcceptStream(ctx)
	if err != nil {
		return nil, protocol.StreamHello{}, false
	}
	_ = st.SetReadDeadline(time.Now().Add(2 * time.Second))
	f, rerr := protocol.ReadFrame(st, protocol.MaxStreamPreamblePayload)
	if rerr != nil {
		_ = st.Close()
		return nil, protocol.StreamHello{}, false
	}
	_ = st.SetReadDeadline(time.Time{})
	if f.Type != protocol.TypeStreamHello {
		_ = st.Close()
		return nil, protocol.StreamHello{}, false
	}
	var h protocol.StreamHello
	if uerr := json.Unmarshal(f.Payload, &h); uerr != nil {
		_ = st.Close()
		return nil, protocol.StreamHello{}, false
	}
	return st, h, true
}

// TestQA05_RelayResourceLimits 验证服务端中继资源上限仍生效：
// 请求者每连接并发 TCP 中继流上限、所有者每连接入站流上限（按所有者连接跨隧道计数）及释放后复用；
// 请求者每连接活动 UDP flow 上限（超限静默丢弃、已有 flow 不受影响）。
func TestQA05_RelayResourceLimits(t *testing.T) {
	t.Run("tcp_streams_per_conn_and_per_owner", func(t *testing.T) {
		env := newQAEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxRelayStreamsPerConn = 2
			cfg.Limits.MaxRelayStreamsPerOwner = 3
		})
		f := newRawFixture(t, env, "QA 中继流上限")
		hostTun := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostTun, "host-tcp", "tcp", 30001, 52001)
		guest := f.join(t, "stream-guest", protocol.RoleGuest)
		player := f.join(t, "stream-player", protocol.RolePlayer)

		// 同一请求者连接并发 2 条（达上限）：两条均成功到达所有者。
		g1 := guest.c.openRelayStream(t, f.nid, hostTun, "tcp")
		h1, hello1 := f.host.acceptRelayStream(t, 5*time.Second)
		if hello1.ServiceID != hostTun || hello1.NetworkID != f.nid {
			t.Fatalf("first stream STREAM_HELLO wrong: %+v", hello1)
		}
		g2 := guest.c.openRelayStream(t, f.nid, hostTun, "tcp")
		h2, _ := f.host.acceptRelayStream(t, 5*time.Second)
		// 第 3 条（请求者连接上限 2）→ TOO_MANY_STREAMS，且不向所有者发起流。
		g3 := guest.c.openRelayStream(t, f.nid, hostTun, "tcp")
		readExpectStreamReset(t, g3, protocol.RelayErrTooManyStreams)
		f.host.expectNoRelayStream(t, 250*time.Millisecond)
		if hx, _, ok := tryAcceptRelayStream(t, f.host, 120*time.Millisecond); ok {
			_ = hx.Close()
			t.Fatal("owner received a stream for a request rejected by requester stream limit")
		}

		// 所有者连接入站流：当前 2 条；另一请求者 player 可再开 1 条（达到所有者上限 3），第 2 条被拒。
		p1 := player.c.openRelayStream(t, f.nid, hostTun, "tcp")
		hp1, _ := f.host.acceptRelayStream(t, 5*time.Second)
		p2 := player.c.openRelayStream(t, f.nid, hostTun, "tcp")
		readExpectStreamReset(t, p2, protocol.RelayErrTooManyStreams)
		if hx, _, ok := tryAcceptRelayStream(t, f.host, 200*time.Millisecond); ok {
			_ = hx.Close()
			t.Fatal("owner received a stream beyond max_relay_streams_per_owner")
		}
		// 已打开的两条流仍可正常双向传输（限额拒绝不影响既有流）。
		if _, err := g1.Write([]byte("g1-alive")); err != nil {
			t.Fatalf("g1 write: %v", err)
		}
		buf := make([]byte, len("g1-alive"))
		_ = h1.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(h1, buf); err != nil || string(buf) != "g1-alive" {
			t.Fatalf("g1 data after limit rejection: %q err=%v", buf, err)
		}

		// 释放请求者两条流（取消双向）→ 服务端计数回收后，新流可再次建立并成功传输。
		g1.CancelRead(0)
		g1.CancelWrite(0)
		g2.CancelRead(0)
		g2.CancelWrite(0)
		h1.CancelRead(0)
		h1.CancelWrite(0)
		h2.CancelRead(0)
		h2.CancelWrite(0)
		var ng *quic.Stream
		var nh *quic.Stream
		for i := 0; i < 40 && ng == nil; i++ {
			st := guest.c.openRelayStream(t, f.nid, hostTun, "tcp")
			hst, hello, ok := tryAcceptRelayStream(t, f.host, 250*time.Millisecond)
			if ok && hello.ServiceID == hostTun {
				ng, nh = st, hst
				break
			}
			if ok {
				_ = hst.Close()
			}
			st.CancelRead(0)
			st.CancelWrite(0)
			time.Sleep(80 * time.Millisecond)
		}
		if ng == nil || nh == nil {
			t.Fatal("requester stream capacity was not released after cancelling two active streams")
		}
		if _, err := ng.Write([]byte("after-release")); err != nil {
			t.Fatalf("new stream write: %v", err)
		}
		nb := make([]byte, len("after-release"))
		_ = nh.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.ReadFull(nh, nb); err != nil || string(nb) != "after-release" {
			t.Fatalf("new stream data after release: %q err=%v", nb, err)
		}
		ng.CancelRead(0)
		ng.CancelWrite(0)
		nh.CancelRead(0)
		nh.CancelWrite(0)
		p1.CancelRead(0)
		p1.CancelWrite(0)
		hp1.CancelRead(0)
		hp1.CancelWrite(0)
	})

	t.Run("udp_flows_per_conn", func(t *testing.T) {
		env := newQAEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxUDPFlowsPerConn = 1
			// 明确放宽连接数/速率，避免默认值影响观察（仅测 flow 上限）。
			relaxRates(cfg)
		})
		f := newRawFixture(t, env, "QA UDP flow 上限")
		hostUDP := qaNewServiceID(t)
		rawCreateTunnel(t, f.host, f.nid, hostUDP, "host-udp", "udp", 30010, 52010)
		guest := f.join(t, "flow-guest", protocol.RoleGuest)

		// flow 1 建立并可用（含回程）。
		if err := qaDatagram(guest.c.conn, f.nid, hostUDP, 1, 1, []byte("flow1-first")); err != nil {
			t.Fatalf("flow1 first send: %v", err)
		}
		h1, p1, err := qaReceiveDatagram(f.host.conn, 4*time.Second)
		if err != nil || string(p1) != "flow1-first" || h1.FlowID == 0 {
			t.Fatalf("flow1 first receive: %+v %q err=%v", h1, p1, err)
		}
		route1 := h1.FlowID
		if err := qaDatagram(f.host.conn, f.nid, hostUDP, route1, 1, []byte("flow1-reply")); err != nil {
			t.Fatalf("flow1 reply send: %v", err)
		}
		g1, gp1, err := qaReceiveDatagram(guest.c.conn, 4*time.Second)
		if err != nil || g1.FlowID != 1 || string(gp1) != "flow1-reply" {
			t.Fatalf("flow1 reply receive: %+v %q err=%v", g1, gp1, err)
		}
		// guest 再发第二条本地 flow（flow_id=2）→ 超过每连接活动 flow 上限 1 → 静默丢弃，不到达所有者。
		if err := qaDatagram(guest.c.conn, f.nid, hostUDP, 2, 1, []byte("flow2-over-limit")); err != nil {
			t.Fatalf("flow2 send: %v", err)
		}
		if hx, px, err := qaReceiveDatagram(f.host.conn, 400*time.Millisecond); err == nil {
			t.Fatalf("over-limit UDP flow was delivered to owner: %+v %q", hx, px)
		}
		// 已有 flow 1 继续可用（不能被超限请求影响/驱逐）。
		if err := qaDatagram(guest.c.conn, f.nid, hostUDP, 1, 2, []byte("flow1-second")); err != nil {
			t.Fatalf("flow1 second send: %v", err)
		}
		h2, p2, err := qaReceiveDatagram(f.host.conn, 4*time.Second)
		if err != nil || string(p2) != "flow1-second" || h2.FlowID != route1 || h2.MsgID != 2 {
			t.Fatalf("flow1 second receive: %+v %q err=%v (want route %d)", h2, p2, err, route1)
		}
	})
}
