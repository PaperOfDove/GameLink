package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是 LN-R022-01 服务端独立审计的定向测试：
//   - 路由表不变式：全局/网络/所有者连接/请求者连接四份索引必须完全一致，且路由只指向当前
//     在线绑定、可路由的隧道所有者与请求者；
//   - 成员所有者断线→重连、在线接管、并发关闭/恢复、服务端重启后，请求者复用同一 flow_id
//     必须得到新所有者连接上的新路由，并且回程能改写回请求者原始 flow_id；
//   - 服务端在所有者重新绑定后即广播 online，而所有者应用层尚未开始读取 QUIC DATAGRAM 时，
//     已转发到新所有者连接的数据报由 quic-go 接收队列暂存而不会丢失。

// udpAuditInvariantErr 校验服务端 UDP 路由生命周期不变式；调用方必须持有 s.mu。
func udpAuditInvariantErr(s *Server) error {
	counted := make(map[*route]struct{}, len(s.routes))
	for rt := range s.routes {
		if rt == nil {
			return errors.New("nil route in s.routes")
		}
		counted[rt] = struct{}{}
		if rt.owner == nil || rt.requester == nil || rt.net == nil {
			return fmt.Errorf("route %p has nil owner/requester/network", rt)
		}
		if rt.owner == rt.requester {
			return fmt.Errorf("route %p connects a connection to itself", rt)
		}
		if rt.routeID == 0 || rt.requesterFlowID == 0 {
			return fmt.Errorf("route %p has zero route_id/requester flow_id", rt)
		}
		if rt.networkID.IsZero() || rt.serviceID.IsZero() {
			return fmt.Errorf("route %p has zero network/service id", rt)
		}
		if rt.lastActivity.IsZero() {
			return fmt.Errorf("route %p has zero lastActivity", rt)
		}
		if got := rt.owner.ownerRoutes[rt.routeID]; got != rt {
			return fmt.Errorf("route %p not indexed by owner connection at route_id %d", rt, rt.routeID)
		}
		if got := rt.requester.requesterRoutes[rt.requesterKey]; got != rt {
			return fmt.Errorf("route %p not indexed by requester connection at its requester key", rt)
		}
		if rt.requesterKey.networkID != rt.networkID || rt.requesterKey.serviceID != rt.serviceID || rt.requesterKey.flowID != rt.requesterFlowID {
			return fmt.Errorf("route %p requester key %+v does not match route fields", rt, rt.requesterKey)
		}
		if _, ok := rt.net.routes[rt]; !ok {
			return fmt.Errorf("route %p missing from network route set", rt)
		}
		if rt.net.deleted || s.networks[rt.net.id] != rt.net {
			return fmt.Errorf("route %p still references a deleted/removed network", rt)
		}
		if !s.connBoundLocked(rt.owner, rt.net) {
			return fmt.Errorf("route %p owner connection is not currently bound to its network", rt)
		}
		if !s.connBoundLocked(rt.requester, rt.net) {
			return fmt.Errorf("route %p requester connection is not currently bound to its network", rt)
		}
		tun := rt.net.tunnels[rt.serviceID]
		if tun == nil || tun.Protocol != protocol.ProtocolUDP {
			return fmt.Errorf("route %p references a missing/non-UDP tunnel", rt)
		}
		if !rt.owner.ownsTunnelLocked(rt.net, tun) {
			return fmt.Errorf("route %p owner no longer owns tunnel", rt)
		}
		if !s.ownerBindingConsistentLocked(rt.net, tun, rt.owner) || s.ownerConnLocked(rt.net, tun) != rt.owner {
			return fmt.Errorf("route %p owner connection is stale", rt)
		}
		if !tun.Routable(s.ownerOnlineLocked(rt.net, tun)) {
			return fmt.Errorf("route %p survives on a non-routable tunnel", rt)
		}
	}
	ownerEntries, requesterEntries := 0, 0
	for c := range s.conns {
		for rid, rt := range c.ownerRoutes {
			ownerEntries++
			if rt == nil || rt.owner != c || rt.routeID != rid {
				return fmt.Errorf("connection %d has corrupt owner route entry %d", c.seq, rid)
			}
			if _, ok := s.routes[rt]; !ok {
				return fmt.Errorf("connection %d owner route %p missing from global routes", c.seq, rt)
			}
		}
		for key, rt := range c.requesterRoutes {
			requesterEntries++
			if rt == nil || rt.requester != c || rt.requesterKey != key {
				return fmt.Errorf("connection %d has corrupt requester route entry %+v", c.seq, key)
			}
			if _, ok := s.routes[rt]; !ok {
				return fmt.Errorf("connection %d requester route %p missing from global routes", c.seq, rt)
			}
		}
	}
	if ownerEntries != len(s.routes) {
		return fmt.Errorf("owner-connection route entries=%d, global routes=%d", ownerEntries, len(s.routes))
	}
	if requesterEntries != len(s.routes) {
		return fmt.Errorf("requester-connection route entries=%d, global routes=%d", requesterEntries, len(s.routes))
	}
	for _, n := range s.networks {
		for rt := range n.routes {
			if _, ok := s.routes[rt]; !ok {
				return fmt.Errorf("network route %p missing from global routes", rt)
			}
			if rt.net != n {
				return fmt.Errorf("network route %p points to a different network", rt)
			}
		}
		if n.deleted && len(n.routes) != 0 {
			return fmt.Errorf("deleted network still owns %d routes", len(n.routes))
		}
	}
	return nil
}

// udpAuditInvariantErrLocked 是供测试调用的加锁包装。
func udpAuditInvariants(env *testEnv) error {
	env.srv.mu.Lock()
	defer env.srv.mu.Unlock()
	return udpAuditInvariantErr(env.srv)
}

func udpAuditCheckInvariants(t *testing.T, env *testEnv, when string) {
	t.Helper()
	if err := udpAuditInvariants(env); err != nil {
		t.Fatalf("%s: UDP route invariant violated: %v", when, err)
	}
}

// udpAuditOwner 返回网络内指定隧道当前的服务器侧所有者连接（离线为 nil）。
func udpAuditOwner(env *testEnv, netID protocol.NetworkID, sid protocol.ServiceID) *conn {
	env.srv.mu.Lock()
	defer env.srv.mu.Unlock()
	n := env.srv.networks[netID]
	if n == nil || n.deleted {
		return nil
	}
	tun := n.tunnels[sid]
	if tun == nil {
		return nil
	}
	return env.srv.ownerConnLocked(n, tun)
}

// udpAuditRecvPayload 持续读取数据报直到收到指定载荷（忽略并发压测期间合法转发的其它数据报）。
func udpAuditRecvPayload(t *testing.T, c *testClient, timeout time.Duration, want []byte) (protocol.DatagramHeader, []byte) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("timed out waiting for UDP payload %q", want)
		}
		ctx, cancel := context.WithTimeout(context.Background(), remaining)
		pkt, err := c.conn.ReceiveDatagram(ctx)
		cancel()
		if err != nil {
			t.Fatalf("ReceiveDatagram while waiting for %q: %v", want, err)
		}
		h, chunk, derr := protocol.DecodeDatagram(pkt)
		if derr != nil {
			t.Fatalf("DecodeDatagram while waiting for %q: %v", want, derr)
		}
		if bytes.Equal(chunk, want) {
			return h, append([]byte(nil), chunk...)
		}
	}
}

// udpAuditResume 发送 HELLO + MEMBER_RESUME；不调用 t.Fatal，可在辅助 goroutine 中使用。
func udpAuditResume(c *testClient, networkID protocol.NetworkID, memberID protocol.MemberID, seed protocol.DeviceSeed, fp protocol.DeviceFingerprintHash) error {
	resp, err := c.call(protocol.TypeHello, &protocol.HelloRequest{ClientName: "udp-audit", ClientVersion: "0.2.3", Platform: "test"})
	if err != nil {
		return fmt.Errorf("hello call: %w", err)
	}
	if !resp.OK {
		return fmt.Errorf("hello failed: %+v", resp.Error)
	}
	var sh protocol.ServerHelloData
	if err := resp.DecodeData(&sh); err != nil {
		return fmt.Errorf("decode ServerHelloData: %w", err)
	}
	res, err := c.call(protocol.TypeMemberResume, resumeReq(networkID, memberID, seed, fp, sh.Nonce))
	if err != nil {
		return fmt.Errorf("resume call: %w", err)
	}
	if !res.OK {
		return fmt.Errorf("resume failed: %+v", res.Error)
	}
	var out protocol.MemberAuthData
	if err := res.DecodeData(&out); err != nil {
		return fmt.Errorf("decode MemberAuthData: %w", err)
	}
	if out.MemberID != memberID {
		return fmt.Errorf("resumed member_id=%s, want %s", out.MemberID, memberID)
	}
	return nil
}

// udpAuditWaitNetworkState 读取 c 的 EVENT_NETWORK_STATE 直到指定隧道 online 字段等于 wantOnline。
func udpAuditWaitNetworkState(t *testing.T, c *testClient, netID protocol.NetworkID, sid protocol.ServiceID, wantOnline bool, timeout time.Duration) protocol.NetworkState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("timed out waiting for tunnel online=%v event", wantOnline)
		}
		var ev protocol.NetworkStateEvent
		f := c.waitEvent(protocol.TypeEventNetworkState, remaining)
		if err := protocol.DecodePayload(f, &ev); err != nil {
			t.Fatalf("decode network state event: %v", err)
		}
		if ev.Network.NetworkID != netID {
			continue
		}
		if tun := findTunnel(ev.Network, sid); tun != nil && tun.Online == wantOnline {
			return ev.Network
		}
	}
}

// TestUDPRelayMemberReconnectLifecycleAudit 用真实服务端默认限速配置反复执行：
// 成员所有者正常离线→重连、在线连接被 MEMBER_RESUME 接管→旧连接关闭；请求者始终复用同一 flow_id。
// 每轮验证旧路由在发送新数据报之前已全部回收、新路由只属于新所有者连接、请求者回程 flow_id 不变。
func TestUDPRelayMemberReconnectLifecycleAudit(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	owner := rf.play
	guest := rf.guest
	svc := rf.playerUDP
	const requesterFlow = uint32(9)
	msgID := uint32(100)

	auditEcho := func(own *testClient, payload string) uint32 {
		msgID++
		sendUDP(t, guest, udpHdr(netID, svc, requesterFlow, msgID), []byte(payload), 1200)
		h, chunk := recvUDP(t, own, 2*time.Second)
		if h.FlowID == 0 || h.FlowID == requesterFlow {
			t.Fatalf("owner received invalid route_id=%d for requester flow %d", h.FlowID, requesterFlow)
		}
		if string(chunk) != payload || h.NetworkID != netID || h.ServiceID != svc || h.MsgID != msgID {
			t.Fatalf("forwarded datagram wrong: hdr=%+v payload=%q", h, chunk)
		}
		reply := "echo:" + payload
		ownerReply(t, own, netID, svc, h.FlowID, []byte(reply))
		hm, cm := recvUDP(t, guest, 2*time.Second)
		if hm.FlowID != requesterFlow || hm.NetworkID != netID || hm.ServiceID != svc || string(cm) != reply {
			t.Fatalf("requester reply wrong: hdr=%+v payload=%q, want flow=%d payload=%q", hm, cm, requesterFlow, reply)
		}
		return h.FlowID
	}

	udpAuditCheckInvariants(t, env, "initial")
	if r := auditEcho(owner, "baseline"); r == 0 {
		t.Fatal("baseline route_id is zero")
	}
	udpAuditCheckInvariants(t, env, "after baseline echo")

	const rounds = 8
	for round := 0; round < rounds; round++ {
		takeover := round%2 == 1
		mode := "offline-then-resume"
		if takeover {
			mode = "online-takeover"
		}
		oldOwner := owner
		oldServerConn := udpAuditOwner(env, netID, svc)
		if oldServerConn == nil {
			t.Fatalf("round %d (%s): owner binding missing before transition", round, mode)
		}
		// 可见 last_seen_at 变化（跨秒）以同时覆盖 online/offline 事件广播路径。
		env.clock.Advance(time.Second)

		var newOwner *testClient
		if takeover {
			newOwner = env.dial(t)
			authed := newOwner.resume(netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
			if authed.MemberID != rf.playerID || authed.Role != protocol.RolePlayer {
				t.Fatalf("round %d: resumed identity wrong: %+v", round, authed)
			}
			oldOwner.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		} else {
			_ = oldOwner.conn.CloseWithError(0, "audit owner offline")
			eventually(t, 3*time.Second, func() bool { return udpAuditOwner(env, netID, svc) == nil })
			if ns, cs, routes := env.relayCounts(); routes != 0 || ns != 0 || cs != 0 {
				t.Fatalf("round %d (%s): relays not reclaimed on owner disconnect: streams=%d/%d routes=%d", round, mode, ns, cs, routes)
			}
			newOwner = env.dial(t)
			authed := newOwner.resume(netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
			if authed.MemberID != rf.playerID || authed.Role != protocol.RolePlayer {
				t.Fatalf("round %d: resumed identity wrong: %+v", round, authed)
			}
		}
		owner = newOwner

		newServerConn := udpAuditOwner(env, netID, svc)
		if newServerConn == nil || newServerConn == oldServerConn {
			t.Fatalf("round %d (%s): owner binding not replaced (new=%p old=%p)", round, mode, newServerConn, oldServerConn)
		}
		// 新绑定建立后、请求者发送下一条数据报之前：旧连接的路由索引必须已经清空。
		// 接管路径由服务端异步关闭旧连接（EVENT_GOING_AWAY + FlushDelay 后才 cleanupConn），
		// 因此这里等待旧连接完成清理，而不是假设客户端观察到关闭时服务端已处理完。
		eventually(t, 3*time.Second, func() bool {
			env.srv.mu.Lock()
			defer env.srv.mu.Unlock()
			return oldServerConn.detached && len(oldServerConn.ownerRoutes) == 0 && len(oldServerConn.requesterRoutes) == 0
		})
		env.srv.mu.Lock()
		oldOwnerRoutes, oldRequesterRoutes := len(oldServerConn.ownerRoutes), len(oldServerConn.requesterRoutes)
		oldKind := oldServerConn.kind
		oldDetached := oldServerConn.detached
		env.srv.mu.Unlock()
		if oldOwnerRoutes != 0 || oldRequesterRoutes != 0 {
			t.Fatalf("round %d (%s): old owner connection still indexes %d owner/%d requester routes", round, mode, oldOwnerRoutes, oldRequesterRoutes)
		}
		if oldKind != sessNone || !oldDetached {
			t.Fatalf("round %d (%s): old owner connection not detached/revoked: kind=%d detached=%v", round, mode, oldKind, oldDetached)
		}
		if _, _, routes := env.relayCounts(); routes != 0 {
			t.Fatalf("round %d (%s): %d stale routes survived owner rebind before new request", round, mode, routes)
		}
		udpAuditCheckInvariants(t, env, fmt.Sprintf("round %d (%s) after rebind", round, mode))

		// 请求者复用完全相同的 flow_id；服务端必须在新所有者连接上建立新路由并正确回程。
		route := auditEcho(newOwner, fmt.Sprintf("round-%d-%s", round, mode))
		env.srv.mu.Lock()
		rt := newServerConn.ownerRoutes[route]
		rtOK := rt != nil && rt.owner == newServerConn && rt.requester != nil && rt.requesterFlowID == requesterFlow &&
			rt.networkID == netID && rt.serviceID == svc
		_, oldOwnerHas := oldServerConn.ownerRoutes[route]
		env.srv.mu.Unlock()
		if !rtOK {
			t.Fatalf("round %d (%s): route_id %d not mapped on new owner connection", round, mode, route)
		}
		if oldOwnerHas {
			t.Fatalf("round %d (%s): route_id %d leaked onto old owner connection", round, mode, route)
		}
		udpAuditCheckInvariants(t, env, fmt.Sprintf("round %d (%s) after echo", round, mode))
	}
}

// TestUDPRelayDatagramBufferedBeforeOwnerStartsReceiving 审计“服务端广播隧道 online 早于所有者
// 应用层开始读取 DATAGRAM”的窗口：服务端在 MEMBER_RESUME 绑定新连接后即广播 online；此时请求者
// 立即发出的数据报被转发到新所有者 QUIC 连接。所有者应用层尚未调用 ReceiveDatagram，quic-go
// 接收队列必须暂存该数据报；所有者随后开始读取仍能收到并用 route_id 回程。
func TestUDPRelayDatagramBufferedBeforeOwnerStartsReceiving(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	guest := rf.guest
	svc := rf.playerUDP
	oldOwner := rf.play

	// 先进入确定的离线状态（清掉加入时的旧 online 事件）。
	_ = oldOwner.conn.CloseWithError(0, "audit owner offline")
	eventually(t, 3*time.Second, func() bool { return udpAuditOwner(env, netID, svc) == nil })
	if ev := udpAuditWaitNetworkState(t, guest, netID, svc, false, 3*time.Second); findTunnel(ev, svc) == nil {
		t.Fatal("offline snapshot lost tunnel")
	}
	udpAuditCheckInvariants(t, env, "after owner offline")

	// 新所有者连接完成 MEMBER_RESUME，但测试故意不启动 ReceiveDatagram 读取。
	newOwner := env.dial(t)
	authed := newOwner.resume(netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
	if authed.MemberID != rf.playerID || authed.Role != protocol.RolePlayer {
		t.Fatalf("resumed identity wrong: %+v", authed)
	}
	// 请求者在收到 online 事件后立即发送（此刻所有者应用层尚未读取任何 DATAGRAM）。
	online := udpAuditWaitNetworkState(t, guest, netID, svc, true, 3*time.Second)
	if tun := findTunnel(online, svc); tun == nil || !tun.Online {
		t.Fatal("online snapshot does not show owner tunnel online")
	}
	const requesterFlow = uint32(4242)
	sendUDP(t, guest, udpHdr(netID, svc, requesterFlow, 1), []byte("early-after-online"), 1200)
	// 给服务端充分时间在所有者应用层读取之前完成转发；路由此时应已存在于新所有者连接。
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		return len(env.srv.routes) == 1
	})
	udpAuditCheckInvariants(t, env, "datagram routed before owner app reads")
	time.Sleep(50 * time.Millisecond)
	udpAuditCheckInvariants(t, env, "datagram still queued on owner connection")

	// 所有者现在才开始读取：被暂存的数据报必须完整到达，route_id 非零且不是请求者原始 flow_id。
	h, chunk := recvUDP(t, newOwner, 2*time.Second)
	if string(chunk) != "early-after-online" || h.FlowID == 0 || h.FlowID == requesterFlow || h.MsgID != 1 || h.NetworkID != netID || h.ServiceID != svc {
		t.Fatalf("queued datagram wrong: hdr=%+v payload=%q", h, chunk)
	}
	ownerReply(t, newOwner, netID, svc, h.FlowID, []byte("reply-after-owner-ready"))
	hm, cm := recvUDP(t, guest, 2*time.Second)
	if hm.FlowID != requesterFlow || hm.NetworkID != netID || hm.ServiceID != svc || string(cm) != "reply-after-owner-ready" {
		t.Fatalf("reply after owner became ready wrong: hdr=%+v payload=%q", hm, cm)
	}
	udpAuditCheckInvariants(t, env, "after buffered datagram round trip")
}

// udpAuditStressConfig 提高限速上限，让并发压测聚焦于所有者断线/接管的路由生命周期而非流量整形。
func udpAuditStressConfig(cfg *config.ServerConfig) {
	cfg.RateLimits.MaxConnectionsPerIP = 256
	cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 10000
	cfg.RateLimits.JoinAttemptsPerMinutePerIP = 100000
	cfg.RateLimits.DatagramsPerSecondPerConn = 100000
	cfg.RateLimits.DatagramsPerSecondPerNetwork = 500000
	cfg.RateLimits.RelayBytesPerSecondPerNetwork = 1 << 30
}

// TestUDPRelayConcurrentMemberReconnectStress 对同一服务端连续执行多轮成员所有者重连，覆盖：
// 离线后恢复、在线接管、关闭与恢复并发、先关闭后立即恢复（清理/接管竞争）；每轮过渡期间多个请求者
// 同时以相同 flow_id 发送突发数据报，过渡完成后每个请求者必须恢复回显且 route_id 在所有者连接内唯一。
// 后台不变式检查器在整个压测期间持续加锁核对四份路由索引。
func TestUDPRelayConcurrentMemberReconnectStress(t *testing.T) {
	env := newTestEnv(t, udpAuditStressConfig)
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	svc := rf.playerUDP
	requesters := []*testClient{rf.guest, rf.admin, rf.dg}
	const requesterFlow = uint32(7)
	owner := rf.play

	invCh := make(chan error, 1)
	stopInv := make(chan struct{})
	var pollerWG sync.WaitGroup
	pollerWG.Add(1)
	go func() {
		defer pollerWG.Done()
		for {
			select {
			case <-stopInv:
				return
			default:
			}
			if err := udpAuditInvariants(env); err != nil {
				select {
				case invCh <- err:
				default:
				}
				return
			}
			time.Sleep(100 * time.Microsecond)
		}
	}()
	defer func() {
		close(stopInv)
		pollerWG.Wait()
	}()

	modes := []string{"offline_then_resume", "resume_then_close", "concurrent_close_resume", "close_then_resume"}
	const rounds = 12
	msgBase := uint32(1000)
	for round := 0; round < rounds; round++ {
		mode := modes[round%len(modes)]
		oldOwner := owner
		oldServerConn := udpAuditOwner(env, netID, svc)
		if oldServerConn == nil {
			t.Fatalf("round %d (%s): owner binding missing before transition", round, mode)
		}
		env.clock.Advance(time.Second)
		newOwner := env.dial(t)

		type transitionResult struct {
			mode string
			err  error
		}
		resCh := make(chan transitionResult, 1)
		go func(round int, mode string, oldOwner, newOwner *testClient, oldServerConn *conn) {
			resume := func() error {
				return udpAuditResume(newOwner, netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
			}
			var errs []error
			switch mode {
			case "resume_then_close":
				if err := resume(); err != nil {
					errs = append(errs, err)
				}
				_ = oldOwner.conn.CloseWithError(0, "audit owner close after takeover")
			case "close_then_resume":
				_ = oldOwner.conn.CloseWithError(0, "audit owner close before resume")
				if err := resume(); err != nil {
					errs = append(errs, err)
				}
			case "concurrent_close_resume":
				var wg sync.WaitGroup
				var resumeErr error
				wg.Add(2)
				go func() { defer wg.Done(); _ = oldOwner.conn.CloseWithError(0, "audit owner close racing resume") }()
				go func() { defer wg.Done(); resumeErr = resume() }()
				wg.Wait()
				if resumeErr != nil {
					errs = append(errs, resumeErr)
				}
			case "offline_then_resume":
				_ = oldOwner.conn.CloseWithError(0, "audit owner offline")
				deadline := time.Now().Add(5 * time.Second)
				wentOffline := false
				for time.Now().Before(deadline) {
					env.srv.mu.Lock()
					var bound *conn
					if nn := env.srv.networks[netID]; nn != nil {
						if tt := nn.tunnels[svc]; tt != nil {
							bound = env.srv.ownerConnLocked(nn, tt)
						}
					}
					env.srv.mu.Unlock()
					if bound == nil {
						wentOffline = true
						break
					}
					time.Sleep(time.Millisecond)
				}
				if !wentOffline {
					errs = append(errs, errors.New("owner binding did not clear before offline resume"))
				}
				if err := resume(); err != nil {
					errs = append(errs, err)
				}
			default:
				errs = append(errs, fmt.Errorf("unknown mode %q", mode))
			}
			resCh <- transitionResult{mode: mode, err: errors.Join(errs...)}
		}(round, mode, oldOwner, newOwner, oldServerConn)

		// 过渡进行中：所有请求者用同一 flow_id 发送突发数据报，制造 handleDatagram 与清理/接管竞争。
		for qi, req := range requesters {
			for j := 0; j < 6; j++ {
				msgBase++
				payload := fmt.Sprintf("burst-r%02d-%s-q%d-%d", round, mode, qi, j)
				sendUDP(t, req, udpHdr(netID, svc, requesterFlow, msgBase), []byte(payload), 1200)
			}
		}

		var tr transitionResult
		select {
		case tr = <-resCh:
			if tr.err != nil {
				t.Fatalf("round %d (%s): reconnect transition failed: %v", round, mode, tr.err)
			}
		case <-time.After(15 * time.Second):
			t.Fatalf("round %d (%s): reconnect transition timed out", round, mode)
		}
		owner = newOwner

		// 等待新绑定生效且旧连接清理完成（旧连接不得再持有任何路由）。
		var newServerConn *conn
		deadline := time.Now().Add(5 * time.Second)
		for {
			cur := udpAuditOwner(env, netID, svc)
			if cur != nil && cur != oldServerConn {
				newServerConn = cur
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d (%s): new owner binding did not become active", round, mode)
			}
			time.Sleep(time.Millisecond)
		}
		if cur := udpAuditOwner(env, netID, svc); cur != newServerConn {
			t.Fatalf("round %d (%s): owner binding unstable after transition", round, mode)
		}
		eventually(t, 5*time.Second, func() bool {
			env.srv.mu.Lock()
			defer env.srv.mu.Unlock()
			return oldServerConn.detached && len(oldServerConn.ownerRoutes) == 0 && len(oldServerConn.requesterRoutes) == 0
		})
		udpAuditCheckInvariants(t, env, fmt.Sprintf("round %d (%s) after rebind", round, mode))

		// 过渡稳定后，每个请求者复用同一 flow_id 必须恢复回显，route_id 互不相同且挂在新的所有者连接上。
		routesSeen := make(map[uint32]int, len(requesters))
		requesterConns := make(map[*conn]int, len(requesters))
		for qi, req := range requesters {
			msgBase++
			payload := fmt.Sprintf("marker-r%02d-%s-q%d", round, mode, qi)
			sendUDP(t, req, udpHdr(netID, svc, requesterFlow, msgBase), []byte(payload), 1200)
			h, chunk := udpAuditRecvPayload(t, newOwner, 3*time.Second, []byte(payload))
			if !bytes.Equal(chunk, []byte(payload)) || h.FlowID == 0 || h.FlowID == requesterFlow ||
				h.NetworkID != netID || h.ServiceID != svc || h.MsgID != msgBase {
				t.Fatalf("round %d (%s) requester %d: forwarded marker wrong: hdr=%+v payload=%q", round, mode, qi, h, chunk)
			}
			if prev, dup := routesSeen[h.FlowID]; dup {
				t.Fatalf("round %d (%s): route_id %d shared by requesters %d and %d", round, mode, h.FlowID, prev, qi)
			}
			routesSeen[h.FlowID] = qi

			env.srv.mu.Lock()
			rt := newServerConn.ownerRoutes[h.FlowID]
			var requesterConn *conn
			rtOK := rt != nil && rt.owner == newServerConn && rt.requester != nil && rt.requesterFlowID == requesterFlow &&
				rt.networkID == netID && rt.serviceID == svc
			if rtOK {
				requesterConn = rt.requester
			}
			oldLeak := len(oldServerConn.ownerRoutes)
			env.srv.mu.Unlock()
			if !rtOK {
				t.Fatalf("round %d (%s) requester %d: route_id %d not bound to new owner connection", round, mode, qi, h.FlowID)
			}
			if oldLeak != 0 {
				t.Fatalf("round %d (%s): old owner connection indexes %d routes", round, mode, oldLeak)
			}
			if prev, dup := requesterConns[requesterConn]; dup {
				t.Fatalf("round %d (%s): distinct requesters %d and %d resolved to the same server connection", round, mode, prev, qi)
			}
			requesterConns[requesterConn] = qi

			reply := fmt.Sprintf("echo-r%02d-%s-q%d", round, mode, qi)
			ownerReply(t, newOwner, netID, svc, h.FlowID, []byte(reply))
			hm, cm := udpAuditRecvPayload(t, req, 3*time.Second, []byte(reply))
			if hm.FlowID != requesterFlow || hm.NetworkID != netID || hm.ServiceID != svc || hm.MsgID != 9000 || string(cm) != reply {
				t.Fatalf("round %d (%s) requester %d: rewritten reply wrong: hdr=%+v payload=%q", round, mode, qi, hm, cm)
			}
		}
		udpAuditCheckInvariants(t, env, fmt.Sprintf("round %d (%s) after marker echoes", round, mode))
		select {
		case err := <-invCh:
			t.Fatalf("concurrent invariant checker failed during round %d: %v", round, err)
		default:
		}
	}
}

// TestUDPRelayServerRestartAudit 审计服务端重启后的路由生命周期：停机回收全部会话/路由；新实例加载
// 持久状态后所有成员/隧道离线且路由表为空；房主 NETWORK_OPEN、成员所有者与请求者 MEMBER_RESUME 后，
// 请求者复用重启前的 flow_id 能建立新路由并完成回显。
func TestUDPRelayServerRestartAudit(t *testing.T) {
	env := newTestEnv(t, nil)
	rf, _ := setupUDPFixture(t, env)
	netID := rf.fx.networkID
	svc := rf.playerUDP
	const requesterFlow = uint32(31)

	// 重启前建立路由并完成一次回显（使用玩家所有者 rf.play 与访客请求者 rf.guest）。
	sendUDP(t, rf.guest, udpHdr(netID, svc, requesterFlow, 1), []byte("before-server-restart"), 1200)
	h0, c0 := recvUDP(t, rf.play, 2*time.Second)
	if h0.FlowID == 0 || string(c0) != "before-server-restart" {
		t.Fatalf("pre-restart forward wrong: hdr=%+v payload=%q", h0, c0)
	}
	ownerReply(t, rf.play, netID, svc, h0.FlowID, []byte("echo-before-restart"))
	if hm, cm := recvUDP(t, rf.guest, 2*time.Second); hm.FlowID != requesterFlow || string(cm) != "echo-before-restart" {
		t.Fatalf("pre-restart reply wrong: hdr=%+v payload=%q", hm, cm)
	}
	udpAuditCheckInvariants(t, env, "before server shutdown")

	oldSrv := env.srv
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := oldSrv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown old server: %v", err)
	}
	oldSrv.mu.Lock()
	oldConns, oldRoutes := len(oldSrv.conns), len(oldSrv.routes)
	oldSrv.mu.Unlock()
	if oldConns != 0 || oldRoutes != 0 {
		t.Fatalf("old server not clean after Shutdown: conns=%d routes=%d", oldConns, oldRoutes)
	}

	env = env.restart(t)
	env.srv.mu.Lock()
	n := env.srv.networks[netID]
	restartOK := n != nil && !n.deleted && n.host == nil && len(env.srv.routes) == 0 && len(env.srv.conns) == 0
	if restartOK {
		for _, m := range n.members {
			if m.conn != nil {
				restartOK = false
			}
		}
	}
	tun := (*protocol.Tunnel)(nil)
	if n != nil {
		tun = n.tunnels[svc]
	}
	tunPersisted := tun != nil && tun.Protocol == protocol.ProtocolUDP && tun.Enabled && tun.OwnerType == protocol.OwnerTypeMember
	env.srv.mu.Unlock()
	if !restartOK {
		t.Fatal("restarted server must load persisted network with all sessions offline and no routes")
	}
	if !tunPersisted {
		t.Fatal("member UDP tunnel was not preserved across restart")
	}
	udpAuditCheckInvariants(t, env, "immediately after server restart")

	// 房主重连并 NETWORK_OPEN；成员与所有者随后 MEMBER_RESUME。
	host2 := newHostClient(t, env)
	hostSnap := openNetwork(t, host2, netID, "HostPC", "房主", "")
	if !hostSnap.Host.Online {
		t.Fatal("host online after NETWORK_OPEN on restarted server")
	}
	guest2 := env.dial(t)
	guestAuth := guest2.resume(netID, rf.guestID, rf.guestIdent.seed, rf.guestIdent.fingerprint)
	if gt := findTunnel(guestAuth.Network, svc); gt == nil || gt.Online {
		t.Fatalf("before owner resume, member tunnel should be offline: %+v", gt)
	}
	owner2 := env.dial(t)
	ownerAuth := owner2.resume(netID, rf.playerID, rf.playerIdent.seed, rf.playerIdent.fingerprint)
	if ownerAuth.Role != protocol.RolePlayer {
		t.Fatalf("owner role after restart = %v, want player", ownerAuth.Role)
	}
	if ot := findTunnel(ownerAuth.Network, svc); ot == nil || !ot.Online {
		t.Fatalf("after owner resume, member tunnel should be online: %+v", ot)
	}
	udpAuditCheckInvariants(t, env, "after post-restart resumes")

	// 请求者复用重启前的 flow_id：新实例必须建立全新路由并正确回程。
	sendUDP(t, guest2, udpHdr(netID, svc, requesterFlow, 2), []byte("after-server-restart"), 1200)
	h1, c1 := recvUDP(t, owner2, 2*time.Second)
	if h1.FlowID == 0 || h1.FlowID == requesterFlow || string(c1) != "after-server-restart" || h1.MsgID != 2 {
		t.Fatalf("post-restart forward wrong: hdr=%+v payload=%q", h1, c1)
	}
	env.srv.mu.Lock()
	newServerConn := env.srv.ownerConnLocked(n, tun)
	rtOK := newServerConn != nil && newServerConn.ownerRoutes[h1.FlowID] != nil && len(env.srv.routes) == 1
	env.srv.mu.Unlock()
	if !rtOK {
		t.Fatalf("post-restart route_id %d not uniquely mapped on new owner connection", h1.FlowID)
	}
	ownerReply(t, owner2, netID, svc, h1.FlowID, []byte("echo-after-restart"))
	hm, cm := recvUDP(t, guest2, 2*time.Second)
	if hm.FlowID != requesterFlow || hm.NetworkID != netID || hm.ServiceID != svc || string(cm) != "echo-after-restart" {
		t.Fatalf("post-restart reply wrong: hdr=%+v payload=%q", hm, cm)
	}
	udpAuditCheckInvariants(t, env, "after post-restart echo")
}
