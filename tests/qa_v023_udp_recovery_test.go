package tests

// v0.2.3 独立 QA 回归（与 client 包 TestMultiOwnerTCPAndUDP / TestOwnerRelayDeliversDuringAuthSnapshotWindow 互补）：
// LN-R022-01：成员 Bob 的客户端真实退出（Manager.Close）后以同一数据目录重开（MEMBER_RESUME），请求者 Charlie
// 的公开快照看到 Bob 的 UDP+TCP 隧道在线且无监听错误后，经回环映射访问 Bob 的 UDP 隧道，要求回显恢复并持续可用；
// 另覆盖服务端优雅重启后成员自动重连的 UDP 恢复。只经公开 API（client.Manager / 真实 server），不引用实现内部
// 符号、不加固定 sleep：所有等待均为带超时的状态/事件谓词，失败附带公开状态诊断。

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// qaV023TunnelsReady 等待 m 的公开快照同时满足：在线/已连接/有快照、该网络无回环监听失败（ListenErrors 为空），
// 且 sids 指定的全部隧道存在、Enabled 且 Online。超时失败并打印状态/revision/监听错误/中继错误/各隧道标志诊断。
func qaV023TunnelsReady(t *testing.T, what string, m *client.Manager, nid string, timeout time.Duration, sids ...string) client.NetworkStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last client.NetworkStatus
	sawStatus := false
	for {
		if st, ok := m.Status(nid); ok {
			last, sawStatus = st, true
			if st.State == client.StateOnline && st.Connected && st.HasSnapshot && len(st.ListenErrors) == 0 {
				ready := len(sids) > 0
				for _, sid := range sids {
					tt, ok := qaTunnel(st, sid)
					if !ok || !tt.Enabled || !tt.Online {
						ready = false
					}
				}
				if ready {
					return st
				}
			}
		}
		if time.Now().After(deadline) {
			if !sawStatus {
				t.Fatalf("timed out waiting for %s: network %s has no public status", what, qaShort(nid))
			}
			flags := make([]string, 0, len(sids))
			for _, sid := range sids {
				tt, ok := qaTunnel(last, sid)
				flags = append(flags, fmt.Sprintf("[%s found=%v enabled=%v online=%v]", qaShort(sid), ok, tt.Enabled, tt.Online))
			}
			t.Fatalf("timed out waiting for %s: state=%s connected=%v hasSnapshot=%v rev=%d listen_errors=%v relay_errors=%v tunnels=%v",
				what, last.State, last.Connected, last.HasSnapshot, last.Revision, last.ListenErrors, last.RelayErrors, flags)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// qaV023UDPEcho 经请求者回环地址发送 UDP 载荷并等待期望回显；与 udpEchoVia 相同的重试语义（同一请求者在回环监听
// 对账/flow 建立窗口内重发同一载荷；总上限 8s、每次读超时 350ms、间隔 60ms 均不放宽）。返回首次回显成功前的发送
// 次数，仅用于测试日志记录重连后首包与重试情况（不改变通过条件，不把偶发首包丢失当作通过或失败依据）。
func qaV023UDPEcho(t *testing.T, addr string, payload, wantReply []byte) int {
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
			if string(buf[:n]) == string(wantReply) {
				return attempts
			}
			t.Fatalf("udp reply via %s = %q, want %q", addr, buf[:n], wantReply)
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatalf("udp echo via %s timed out after %d attempts (payload %d bytes)", addr, attempts, len(payload))
	return attempts
}

// TestQA05_V023MemberReconnectUDPRecovery 覆盖 Bob 成员重连（3 轮真实 Manager.Close→同数据目录重开→StartNetwork）
// 与一次服务端优雅重启后的 UDP 恢复：每轮都以请求者 Charlie 的公开快照（BobUDP+BobTCP 均 Enabled/Online 且无
// ListenErrors）为同步点后立刻回显，随后核对重连后同一请求者的后续 UDP 包与 TCP 回显、Bob 成员身份/角色/快照。
func TestQA05_V023MemberReconnectUDPRecovery(t *testing.T) {
	env := newQAEnv(t, nil)
	c := newQAClusterOnEnv(t, env, "QA v0.2.3 Bob UDP 恢复")

	bobEchoUDP := startQAUDPEcho(t, "BOBUDP:")
	bobEchoTCP := startQATCPEcho(t, "BOBTCP")
	extBobUDP, extBobTCP := freeUDPPort(t), freeTCPPort(t)
	bob, bobMID := c.joinAs(t, "BobReconnectUDPPC", newQAFP("qa/dev", "bob-reconnect-udp"), protocol.RolePlayer)
	charlie, charlieMID := c.joinAs(t, "CharlieReconnectUDPPC", newQAFP("qa/dev", "charlie-reconnect-udp"), protocol.RoleGuest)
	if bobMID == "" || charlieMID == "" {
		t.Fatalf("join returned empty member id: bob=%q charlie=%q", qaShort(bobMID), qaShort(charlieMID))
	}
	bobUDP := mustCreateTunnel(t, bob.mgr, c.nid, client.TunnelInput{Name: "BobUDP", Protocol: "udp", LocalPort: bobEchoUDP.port, ExternalPort: extBobUDP})
	bobTCP := mustCreateTunnel(t, bob.mgr, c.nid, client.TunnelInput{Name: "BobTCP", Protocol: "tcp", LocalPort: bobEchoTCP.port, ExternalPort: extBobTCP})

	// 基线：所有者自身与请求者都看到 Bob 的 UDP/TCP 两条隧道在线且无监听错误；两条隧道均可回显。
	qaV023TunnelsReady(t, "bob own snapshot BobUDP+BobTCP online before reconnect cycles", bob.mgr, c.nid, 8*time.Second, bobUDP, bobTCP)
	qaV023TunnelsReady(t, "charlie snapshot BobUDP+BobTCP online before reconnect cycles", charlie.mgr, c.nid, 8*time.Second, bobUDP, bobTCP)
	udpAddr := loopbackAddr(t, charlie.mgr, c.nid, extBobUDP)
	tcpAddr := loopbackAddr(t, charlie.mgr, c.nid, extBobTCP)
	baselineUDP := []byte("baseline-udp")
	baselineUDPAttempts := qaV023UDPEcho(t, udpAddr, baselineUDP, append([]byte("BOBUDP:"), baselineUDP...))
	tcpEchoTaggedVia(t, tcpAddr, "BOBTCP", []byte("baseline-tcp"))
	t.Logf("v0.2.3 baseline echo ok: udp attempts=%d; bob=%s charlie=%s", baselineUDPAttempts, qaShort(bobMID), qaShort(charlieMID))

	// 成员重连循环：Bob 真实关闭 → 请求者看到 BobUDP/BobTCP 离线 → Bob 同一数据目录重开并 StartNetwork（MEMBER_RESUME）。
	// 同步点刻意只采用请求者 Charlie 的公开快照（BobUDP+BobTCP 在线且无 ListenErrors），不先等 Bob 自己 online，
	// 以尽量贴近“请求者已看到隧道 online 即发送 UDP，而所有者客户端可能仍在认证/快照应用窗口”的真实时序。
	const cycles = 3
	for i := 1; i <= cycles; i++ {
		tag := fmt.Sprintf("cycle-%d", i)
		if err := bob.mgr.Close(); err != nil {
			t.Fatalf("%s bob Manager.Close: %v", tag, err)
		}
		qaWaitTunnel(t, charlie.mgr, c.nid, bobUDP, 8*time.Second, tag+" charlie sees BobUDP offline after bob close", func(tt protocol.Tunnel) bool { return !tt.Online })
		qaWaitTunnel(t, charlie.mgr, c.nid, bobTCP, 8*time.Second, tag+" charlie sees BobTCP offline after bob close", func(tt protocol.Tunnel) bool { return !tt.Online })

		bob.reopen("")
		if err := bob.mgr.StartNetwork(c.nid); err != nil {
			t.Fatalf("%s bob StartNetwork after reopen: %v", tag, err)
		}
		qaV023TunnelsReady(t, tag+" charlie snapshot BobUDP+BobTCP online after bob reopen (requester-side sync before echo)", charlie.mgr, c.nid, 10*time.Second, bobUDP, bobTCP)

		udpPayload := []byte("reconnect-udp-" + tag)
		udpAttempts := qaV023UDPEcho(t, udpAddr, udpPayload, append([]byte("BOBUDP:"), udpPayload...))
		tcpEchoTaggedVia(t, tcpAddr, "BOBTCP", []byte("reconnect-tcp-"+tag))
		// 重连后同一请求者的后续 UDP 包也必须持续可用（不只看重连后的第一次回显）。
		followup := []byte("reconnect-udp-followup-" + tag)
		followupAttempts := qaV023UDPEcho(t, udpAddr, followup, append([]byte("BOBUDP:"), followup...))

		// Bob 自身恢复在线、成员身份/角色保持，且公开快照确认两条隧道在线且无监听错误。
		bst := qaWaitStatus(t, bob.mgr, c.nid, 10*time.Second, tag+" bob online after reopen with preserved member identity", func(s client.NetworkStatus) bool {
			return s.State == client.StateOnline && s.Connected && s.HasSnapshot && s.MyMemberID == bobMID && s.MyRole == protocol.RolePlayer
		})
		if bst.Revision == 0 {
			t.Fatalf("%s bob snapshot revision = 0 after resume", tag)
		}
		qaV023TunnelsReady(t, tag+" bob own snapshot BobUDP+BobTCP online after reopen", bob.mgr, c.nid, 8*time.Second, bobUDP, bobTCP)
		t.Logf("v0.2.3 member reconnect %s passed: requester-snapshot-ready -> BobUDP echo attempts=%d, follow-up attempts=%d; BobTCP echo ok; bob resumed as %s role=%v rev=%d", tag, udpAttempts, followupAttempts, qaShort(bobMID), bst.MyRole, bst.Revision)
	}

	// 服务端优雅重启：全部真实客户端自动重连（新会话、revision 增长）；请求者快照看到 BobUDP+BobTCP 在线后立即回显。
	targets := []qaReconnectClient{
		{name: "host", mgr: c.host.mgr, nid: c.nid},
		{name: "bob", mgr: bob.mgr, nid: c.nid},
		{name: "charlie", mgr: charlie.mgr, nid: c.nid},
	}
	revBeforeRestart := make(map[string]uint64, len(targets))
	for _, tgt := range targets {
		st, ok := tgt.mgr.Status(tgt.nid)
		if !ok || st.State != client.StateOnline || !st.Connected || !st.HasSnapshot || st.Revision == 0 {
			t.Fatalf("%s not online with snapshot before server restart: ok=%v %+v", tgt.name, ok, st)
		}
		revBeforeRestart[tgt.name] = st.Revision
	}
	env.restartWithClients(targets...)
	for _, tgt := range targets {
		name, minRev := tgt.name, revBeforeRestart[tgt.name]+1
		qaWaitStatus(t, tgt.mgr, tgt.nid, 20*time.Second, name+" auto-reconnect after server restart (new session revision)", func(s client.NetworkStatus) bool {
			return s.State == client.StateOnline && s.Connected && s.HasSnapshot && s.Revision >= minRev
		})
	}
	qaV023TunnelsReady(t, "charlie snapshot BobUDP+BobTCP online after server restart", charlie.mgr, c.nid, 10*time.Second, bobUDP, bobTCP)
	afterRestart := []byte("after-server-restart-udp")
	afterAttempts := qaV023UDPEcho(t, udpAddr, afterRestart, append([]byte("BOBUDP:"), afterRestart...))
	tcpEchoTaggedVia(t, tcpAddr, "BOBTCP", []byte("after-server-restart-tcp"))
	qaV023TunnelsReady(t, "bob own snapshot BobUDP+BobTCP online after server restart", bob.mgr, c.nid, 10*time.Second, bobUDP, bobTCP)
	t.Logf("v0.2.3 server restart recovery passed: all clients auto-reconnected with new revision; BobUDP echo attempts=%d; BobTCP echo ok", afterAttempts)
}
