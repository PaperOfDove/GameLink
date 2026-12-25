package client

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestOwnerRelayDeliversDuringAuthSnapshotWindow 是 LN-R022-01 审计中发现的客户端真实重连窗口的确定性回归：
//
// 服务端在 MEMBER_RESUME 成功时立即把成员隧道标记 online、向所有绑定会话广播快照，并可随即把请求者的
// DATAGRAM / 新中继流转发到该成员的新 QUIC 连接；而本端客户端要等认证响应处理完、serveMemberConn 应用
// 认证快照（applySnapshot→syncNetwork 登记 relayConn.nets/own）之后才算所有者路径就绪。
//
// 修复前：该窗口内到达的 DATAGRAM 在 handleDatagram 里因 rn==nil 被直接丢弃；入站 TCP 流被以
// SERVICE_NOT_FOUND 重置。请求者的首次 UDP 发送/TCP 建连会无谓失败（游戏只看到一次丢包或断连）。
// 修复后：所有者侧交付短暂等待首个网络视图同步完成（relayOwnerSyncWait 兜底）再按 own/flow 映射处理。
//
// 测试通过包内 testHooks（生产路径恒为 nil）在 Bob 认证成功之后、applySnapshot 之前精确停住，等 Charlie
// 的公开快照看到两条隧道 online 后各发一个 UDP 数据报与一次 TCP 建连/写入；等收到 onOwnerDatagramAwaitingSync
// 证明首包确实在网络视图未登记时到达并被保留，再放行快照应用，最后要求两个回显都成功。
func TestOwnerRelayDeliversDuringAuthSnapshotWindow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newCluster(t, "owner-ready")
	nid := c.nid

	bob, bst := c.join(t, "BobOwnerReadyPC", newFP("test/ownerready-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)
	charlie, _ := c.join(t, "CharlieOwnerReadyPC", newFP("test/ownerready-charlie"))
	// Charlie 保持访客：作为请求者访问 Bob 的 UDP/TCP 隧道。

	bobUDPLocal, stopBobUDP := startUDPEcho(t)
	defer stopBobUDP()
	bobTCPLocal, stopBobTCP := startTCPEcho(t)
	defer stopBobTCP()
	extBobUDP := freePort(t, "udp")
	extBobTCP := freePort(t, "tcp")

	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobUDP", Protocol: "udp", LocalPort: bobUDPLocal, ExternalPort: extBobUDP}); err != nil {
		t.Fatalf("bob CreateTunnel udp: %v", err)
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP", Protocol: "tcp", LocalPort: bobTCPLocal, ExternalPort: extBobTCP}); err != nil {
		t.Fatalf("bob CreateTunnel tcp: %v", err)
	}
	bUDP := waitTunnel(t, charlie.mgr, nid, waitTunnelID(t, bob.mgr, nid, "BobUDP"), 5*time.Second, "charlie sees BobUDP online before close", func(tt protocol.Tunnel) bool { return tt.Online && tt.Enabled })
	bTCP := waitTunnel(t, charlie.mgr, nid, waitTunnelID(t, bob.mgr, nid, "BobTCP"), 5*time.Second, "charlie sees BobTCP online before close", func(tt protocol.Tunnel) bool { return tt.Online && tt.Enabled })
	st0 := waitTunnelsReady(t, charlie.mgr, nid, 5*time.Second, "charlie ready for baseline echoes", bUDP.ServiceID.String(), bTCP.ServiceID.String())
	cst, _ := charlie.mgr.Status(nid)
	_ = st0
	udpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "udp", extBobUDP), []byte("owner-ready-baseline-udp"))
	tcpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "tcp", extBobTCP), "owner-ready-baseline-tcp")

	// 正常退出 Bob：服务端回收旧连接的路由/流并广播其隧道离线；Charlie 侧回环映射撤销。
	if err := bob.mgr.Close(); err != nil {
		t.Fatalf("bob Close: %v", err)
	}
	waitTunnel(t, charlie.mgr, nid, bUDP.ServiceID.String(), 5*time.Second, "charlie sees BobUDP offline after bob close", func(tt protocol.Tunnel) bool { return !tt.Online })
	waitTunnel(t, charlie.mgr, nid, bTCP.ServiceID.String(), 5*time.Second, "charlie sees BobTCP offline after bob close", func(tt protocol.Tunnel) bool { return !tt.Online })

	// 注入确定性窗口：Bob 重新认证成功后、applySnapshot（syncNetwork 登记所有者路径）之前停住。
	entered := make(chan protocol.NetworkID, 1)
	awaiting := make(chan protocol.ServiceID, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock() // 即使中途 Fatal 也释放被停住的客户端协程
	bob.hooks = &testHooks{
		beforeRelaySync: func(id protocol.NetworkID) {
			select {
			case entered <- id:
			default:
			}
			<-release
		},
		onOwnerDatagramAwaitingSync: func(_ protocol.NetworkID, sid protocol.ServiceID) {
			select {
			case awaiting <- sid:
			default:
			}
		},
	}
	bob.mgr = bob.openManager()
	bob.mgr.StartEnabled()

	select {
	case id := <-entered:
		if id.String() != nid {
			t.Fatalf("beforeRelaySync got network %s, want %s", shortID(id.String()), shortID(nid))
		}
	case <-time.After(6 * time.Second):
		t.Fatalf("bob client did not reach auth snapshot sync window after restart")
	}

	// 服务端已把新连接绑定为所有者并广播 online；Charlie 的公开快照此时应同时看到两条隧道在线且无监听错误，
	// 而 Bob 客户端仍停在快照应用之前（rn 尚未登记）。
	st := waitTunnelsReady(t, charlie.mgr, nid, 5*time.Second, "charlie snapshot BobUDP+BobTCP online while bob before snapshot sync", bUDP.ServiceID.String(), bTCP.ServiceID.String())

	// 1) TCP：在 Bob 所有者路径登记之前就建立到 Charlie 回环映射的连接并写入；服务端随即向 Bob 新连接打开中继流。
	var earlyTCP net.Conn
	waitFor(t, 3*time.Second, "dial charlie loopback tcp mapping for BobTCP during bob auth window", func() bool {
		conn, derr := net.DialTimeout("tcp4", loopbackAddr(st.LoopbackIP, "tcp", extBobTCP), 200*time.Millisecond)
		if derr != nil {
			return false
		}
		earlyTCP = conn
		return true
	})
	defer earlyTCP.Close()
	_ = earlyTCP.SetDeadline(time.Now().Add(5 * time.Second))
	const earlyTCPPayload = "owner-early-tcp"
	if _, werr := earlyTCP.Write([]byte(earlyTCPPayload)); werr != nil {
		t.Fatalf("early tcp write: %v", werr)
	}

	// 2) UDP：在 Bob 所有者路径登记之前发出单个数据报（之后不重发；修复前这个首包会被直接丢弃）。
	raddr, rerr := net.ResolveUDPAddr("udp4", loopbackAddr(st.LoopbackIP, "udp", extBobUDP))
	if rerr != nil {
		t.Fatalf("resolve early udp addr: %v", rerr)
	}
	earlyUDP, derr := net.DialUDP("udp4", nil, raddr)
	if derr != nil {
		t.Fatalf("dial early udp: %v", derr)
	}
	defer earlyUDP.Close()
	const earlyUDPPayload = "owner-early-udp"
	// 请求者侧（Charlie）的 UDP 回环监听绑定与本端可见快照之间同样存在毫秒级对账窗口：在 Bob 仍被门闩
	// 停住期间按小间隔重发同一载荷，直到其中一包真正到达 Bob 并触发“等待快照同步”钩子（并非放宽 Bob 窗口）。
	gotAwaiting := false
	earlyDeadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(earlyDeadline) {
		if _, werr := earlyUDP.Write([]byte(earlyUDPPayload)); werr != nil {
			t.Fatalf("early udp write: %v", werr)
		}
		select {
		case sid := <-awaiting:
			if sid != bUDP.ServiceID {
				t.Fatalf("onOwnerDatagramAwaitingSync got service %s, want BobUDP %s", shortID(sid.String()), shortID(bUDP.ServiceID.String()))
			}
			gotAwaiting = true
		case <-time.After(25 * time.Millisecond):
		}
		if gotAwaiting {
			break
		}
	}
	if !gotAwaiting {
		t.Fatalf("early owner-side UDP datagram never reached the waiting relay path while snapshot sync was held (was it dropped before rn/own registration?)")
	}

	// 放行快照应用：syncNetwork 登记 own 后，挂起的 UDP 首包与 TCP 入站流都应被继续交付并完成回显。
	unblock()

	readTCP := make([]byte, len(earlyTCPPayload))
	if _, rerr := io.ReadFull(earlyTCP, readTCP); rerr != nil || string(readTCP) != earlyTCPPayload {
		t.Fatalf("early owner-side tcp echo after snapshot sync = %q err=%v (want %q)", readTCP, rerr, earlyTCPPayload)
	}
	_ = earlyUDP.SetReadDeadline(time.Now().Add(4 * time.Second))
	ubuf := make([]byte, 64)
	un, uerr := earlyUDP.Read(ubuf)
	if uerr != nil || string(ubuf[:un]) != earlyUDPPayload {
		t.Fatalf("early owner-side udp echo after snapshot sync = %q err=%v (want %q)", ubuf[:un], uerr, earlyUDPPayload)
	}

	// 窗口关闭后 Bob 正常进入在线，后续常规回显仍成功（证明修复没有跳过正常认证/在线流程）。
	waitOnline(t, bob.mgr, nid)
	waitTunnelsReady(t, bob.mgr, nid, 6*time.Second, "bob own snapshot BobUDP+BobTCP online after snapshot sync", bUDP.ServiceID.String(), bTCP.ServiceID.String())
	waitTunnelsReady(t, charlie.mgr, nid, 6*time.Second, "charlie snapshot BobUDP+BobTCP online after snapshot sync", bUDP.ServiceID.String(), bTCP.ServiceID.String())
	udpEchoThrough(t, loopbackAddr(st.LoopbackIP, "udp", extBobUDP), []byte("owner-ready-after-window"))
	tcpEchoThrough(t, loopbackAddr(st.LoopbackIP, "tcp", extBobTCP), "owner-ready-after-window")
}
