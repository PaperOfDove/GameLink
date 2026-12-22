package tests

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
)

// TestQA07_MultiMemberConcurrentRelay 对应验收项 (7) 的“多成员并发”：
// 6 个成员客户端同时在线并并发经同一房主的 TCP/UDP 服务收发数据，全部正确回显。
func TestQA07_MultiMemberConcurrentRelay(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	tcpEcho := startTCPTaggedEcho(t, "MULTI")
	udpEcho := startUDPTaggedEcho(t, "MU:")
	extTCP := freeTCPPortEverywhere(t)
	extUDP := freeUDPPortEverywhere(t)

	host := newHost(t, env, "qa7-multi")
	host.setService(client.ServiceInput{Name: "tcp-echo", Protocol: "tcp", LocalPort: tcpEcho.port, ExternalPort: extTCP})
	host.setService(client.ServiceInput{Name: "udp-echo", Protocol: "udp", LocalPort: udpEcho.port, ExternalPort: extUDP})
	inv := host.invite(0)

	const members = 6
	const iters = 8
	actors := make([]*memberActor, members)
	for i := 0; i < members; i++ {
		slot := i + 1
		ma := newMemberAtSlot(t, env, slot, inv.Code, fmt.Sprintf("device-%02d", slot))
		waitListening(t, ma.m, ma.nid, "tcp", extTCP, 8*time.Second)
		waitListening(t, ma.m, ma.nid, "udp", extUDP, 8*time.Second)
		actors[i] = ma
	}
	// 房主视角：6 名成员全部在线。
	waitFor(t, 8*time.Second, "host sees all 6 members online", func() bool {
		room, err := host.m.RefreshRoom(host.nid)
		if err != nil || len(room.Members) != members {
			return false
		}
		for _, m := range room.Members {
			if !m.Online {
				return false
			}
		}
		return true
	})

	// 6 个成员并发：每个成员同时跑 TCP 与 UDP 往返各 iters 次。
	start := make(chan struct{})
	errCh := make(chan error, members*2)
	var wg sync.WaitGroup
	for i, ma := range actors {
		ma := ma
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tcpAddr := net.JoinHostPort(ma.net.LoopbackIP, strconv.Itoa(extTCP))
			for k := 0; k < iters; k++ {
				payload := []byte(fmt.Sprintf("member-%d-tcp-%03d-%s", i+1, k, strings.Repeat(string(rune('A'+i)), 700)))
				if err := tcpRoundTripNoT(tcpAddr, "MULTI", payload, 12*time.Second); err != nil {
					errCh <- fmt.Errorf("member %d tcp iter %d: %w", i+1, k, err)
					return
				}
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			udpAddr := net.JoinHostPort(ma.net.LoopbackIP, strconv.Itoa(extUDP))
			for k := 0; k < iters; k++ {
				payload := []byte(fmt.Sprintf("member-%d-udp-%03d-%s", i+1, k, strings.Repeat(string(rune('a'+i)), 600)))
				if err := udpRoundTripNoT(ma.net.LoopbackIP, udpAddr, payload, append([]byte("MU:"), payload...), 12*time.Second); err != nil {
					errCh <- fmt.Errorf("member %d udp iter %d: %w", i+1, k, err)
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent multi-member relay failure: %v", err)
	}

	// 每个成员各自动完成了 iters 次 TCP 与 iters 次 UDP；本地目标总命中数不少于预期。
	if got := tcpEcho.hits.Load(); got < int64(members*iters) {
		t.Fatalf("host TCP echo hits = %d, want >= %d", got, members*iters)
	}
	if got := udpEcho.hits.Load(); got < int64(members*iters) {
		t.Fatalf("host UDP echo hits = %d, want >= %d", got, members*iters)
	}
	// 每个成员仍在线且各自状态正常。
	for i, ma := range actors {
		st := mustStatus(t, ma.m, ma.nid)
		if st.State != client.StateOnline || !st.Connected || !st.HostOnline {
			t.Fatalf("member %d status degraded after concurrent load: %+v", i+1, st)
		}
	}
	room, err := host.m.RefreshRoom(host.nid)
	if err != nil || len(room.Members) != members {
		t.Fatalf("host room members after load: err=%v members=%d", err, len(room.Members))
	}
	// 所有成员都使用各自独立的回环地址（同机模拟 6 台设备）。
	seen := map[string]bool{}
	for _, ma := range actors {
		if seen[ma.net.LoopbackIP] {
			t.Fatalf("duplicate loopback %s across simulated devices", ma.net.LoopbackIP)
		}
		seen[ma.net.LoopbackIP] = true
	}
}

// TestQA07_HostOfflineReconnectAppRestartAndServerRestart 对应验收项 (7)：
//   - 房主离线：成员保持连接与监听、状态显示房主离线、拨入回环立即失败（不悬挂）；
//   - 房主重新上线：自动恢复转发；
//   - 房主应用重启（同一数据目录重开 Manager，凭据经 DPAPI/密钥存储恢复）：无需重新配对即可接管房间、修订号续增、成员无需重新导入；
//   - 服务端重启（带 state_file、同一地址）：房主与成员自动重连恢复，房间/成员/邀请码/服务保持，回显恢复。
func TestQA07_HostOfflineReconnectAppRestartAndServerRestart(t *testing.T) {
	env := newRelayEnv(t, relayOptions{fixed: true})
	echo := startTCPTaggedEcho(t, "ALIVE")
	ext := freeTCPPortEverywhere(t)
	host := newHost(t, env, "qa7-resilience")
	host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: ext})
	inv := host.invite(0)
	member := newMemberAtSlot(t, env, 1, inv.Code, "qa7-device")
	waitListening(t, member.m, member.nid, "tcp", ext, 8*time.Second)

	memberAddr := memberTCPAddr(t, member.net, ext)
	mustEcho := func(payload string) {
		t.Helper()
		if err := tcpRoundTripNoT(memberAddr, "ALIVE", []byte(payload), 6*time.Second); err != nil {
			t.Fatalf("relay echo failed: %v", err)
		}
	}
	mustEcho("before-host-offline")
	memberID := member.net.MemberID.String()
	if memberID == "" {
		t.Fatal("member has empty member_id")
	}
	revBefore, err := host.m.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("initial RefreshRoom: %v", err)
	}

	// ---- 1) 房主离线 ----
	if err := host.m.StopNetwork(host.nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 6*time.Second, "member observes host offline", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && !st.HostOnline
	})
	mst := mustStatus(t, member.m, member.nid)
	if mst.State != client.StateOnline || !mst.Connected {
		t.Fatalf("member should remain connected/listening while host offline: %+v", mst)
	}
	// 房主离线期间拨入成员回环：能建立本地连接（监听仍在），但中继必须快速失败而不是挂起。
	failStart := time.Now()
	c, derr := net.DialTimeout("tcp4", memberAddr, 2*time.Second)
	if derr == nil {
		_, _ = c.Write([]byte("host-is-offline"))
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		buf := make([]byte, 16)
		_, rerr := c.Read(buf)
		_ = c.Close()
		if rerr == nil {
			t.Fatalf("relay unexpectedly delivered data while host offline: %q", buf)
		}
		if elapsed := time.Since(failStart); elapsed > 5*time.Second {
			t.Fatalf("offline relay failure took too long: %v", elapsed)
		}
	}
	if hitsBefore := echo.hits.Load(); hitsBefore != 1 {
		t.Fatalf("host local echo hits while offline = %d, want 1", hitsBefore)
	}
	hostOffSt := mustStatus(t, host.m, host.nid)
	if hostOffSt.State != client.StateStopped || hostOffSt.Connected {
		t.Fatalf("host status while stopped unexpected: %+v", hostOffSt)
	}

	// ---- 2) 房主重新上线 ----
	ctx := ctxQA(t, 20*time.Second)
	if err := host.m.ConnectNetwork(ctx, host.nid); err != nil {
		t.Fatalf("ConnectNetwork(host) after offline: %v", err)
	}
	waitOnline(t, host.m, host.nid, 8*time.Second)
	waitFor(t, 6*time.Second, "member observes host back online", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && st.HostOnline && st.State == client.StateOnline
	})
	mustEcho("after-host-back-online")
	revAfterReconnect, err := host.m.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("RefreshRoom after reconnect: %v", err)
	}
	if revAfterReconnect.Revision <= revBefore.Revision {
		t.Fatalf("revision did not advance on host reconnect: before=%d after=%d", revBefore.Revision, revAfterReconnect.Revision)
	}
	if len(revAfterReconnect.Members) != 1 || revAfterReconnect.Members[0].MemberID.String() != memberID || !revAfterReconnect.Members[0].Online {
		t.Fatalf("member identity/online lost across host reconnect: %+v", revAfterReconnect.Members)
	}

	// ---- 3) 房主应用重启（关闭 Manager 后用同一数据目录重新打开） ----
	if err := host.m.Close(); err != nil {
		t.Fatalf("Close(host): %v", err)
	}
	waitFor(t, 6*time.Second, "member observes host app closed", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && !st.HostOnline
	})
	host2 := openManager(t, host.dir)
	// 重开的 Manager 不自动连接；档案、建房密钥与指纹应已持久化恢复。
	if infos := host2.HostInfos(); len(infos) != 1 || !infos[0].HasHostKey || !infos[0].FingerprintPinned {
		t.Fatalf("host credentials not restored from data dir: %+v", infos)
	}
	invAfterReopen, err := host2.CurrentInvite(host.nid)
	if err != nil || invAfterReopen.Code != inv.Code {
		t.Fatalf("CurrentInvite after host app restart: err=%v same=%v", err, invAfterReopen.Code == inv.Code)
	}
	ctx2 := ctxQA(t, 20*time.Second)
	if err := host2.ConnectNetwork(ctx2, host.nid); err != nil {
		t.Fatalf("ConnectNetwork(reopened host): %v", err)
	}
	waitOnline(t, host2, host.nid, 8*time.Second)
	waitFor(t, 6*time.Second, "member sees reopened host online", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && st.HostOnline && st.State == client.StateOnline
	})
	mustEcho("after-host-app-restart")
	roomAfterApp, err := host2.RefreshRoom(host.nid)
	if err != nil || len(roomAfterApp.Members) != 1 || roomAfterApp.Members[0].MemberID.String() != memberID || !roomAfterApp.Members[0].Online {
		t.Fatalf("room after host app restart unexpected: err=%v members=%+v", err, roomAfterApp.Members)
	}
	if roomAfterApp.Revision <= revAfterReconnect.Revision {
		t.Fatalf("revision did not advance after host app restart: %d <= %d", roomAfterApp.Revision, revAfterReconnect.Revision)
	}
	if len(roomAfterApp.Services) != 1 || roomAfterApp.Services[0].ExternalPort != ext {
		t.Fatalf("services not restored after host app restart: %+v", roomAfterApp.Services)
	}

	// ---- 4) 服务端重启（带 state_file，同一地址） ----
	revBeforeServerRestart := roomAfterApp.Revision
	env.restart()
	// 先确认两端都确实观察到连接断开（GOING_AWAY → reconnecting），避免把重启前的 online 状态误当恢复。
	waitFor(t, 6*time.Second, "host observes server shutdown", func() bool {
		st, ok := host2.Status(host.nid)
		return ok && (st.State != client.StateOnline || !st.Connected)
	})
	waitFor(t, 6*time.Second, "member observes server shutdown", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && (st.State != client.StateOnline || !st.Connected || !st.HostOnline)
	})
	// 客户端收到 GOING_AWAY 后按建议等待约 1.5s 自动重连；服务端从 state_file 恢复房间/成员/邀请哈希。
	waitOnline(t, host2, host.nid, 20*time.Second)
	waitFor(t, 20*time.Second, "member auto-resumes and sees host online after server restart", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && st.State == client.StateOnline && st.Connected && st.HostOnline
	})
	waitListening(t, member.m, member.nid, "tcp", ext, 8*time.Second)
	mustEcho("after-server-restart")

	mstAfter := mustStatus(t, member.m, member.nid)
	if mstAfter.MemberID != memberID || mstAfter.Removed || mstAfter.NeedsInvite || mstAfter.RoomClosed {
		t.Fatalf("member identity/state not preserved across server restart: %+v", mstAfter)
	}
	roomAfterServer, err := host2.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("RefreshRoom after server restart: %v", err)
	}
	if roomAfterServer.Revision <= revBeforeServerRestart {
		t.Fatalf("revision did not continue increasing after server restart: before=%d after=%d", revBeforeServerRestart, roomAfterServer.Revision)
	}
	if len(roomAfterServer.Services) != 1 || roomAfterServer.Services[0].LocalPort != echo.port || roomAfterServer.Services[0].ExternalPort != ext {
		t.Fatalf("services not preserved across server restart: %+v", roomAfterServer.Services)
	}
	if len(roomAfterServer.Members) != 1 || roomAfterServer.Members[0].MemberID.String() != memberID || roomAfterServer.Members[0].DeviceName != "qa7-device" || !roomAfterServer.Members[0].Online {
		t.Fatalf("members not preserved across server restart: %+v", roomAfterServer.Members)
	}
	invAfterServer, err := host2.CurrentInvite(host.nid)
	if err != nil || invAfterServer.Code != inv.Code {
		t.Fatalf("invite changed across server restart: err=%v same=%v", err, invAfterServer.Code == inv.Code)
	}
	// 重启后新设备仍可凭原邀请码加入（邀请哈希随 state_file 恢复）。
	late := newMemberAtSlot(t, env, 2, inv.Code, "qa7-late-device")
	waitListening(t, late.m, late.nid, "tcp", ext, 8*time.Second)
	if err := tcpRoundTripNoT(memberTCPAddr(t, late.net, ext), "ALIVE", []byte("late-device-after-restart"), 6*time.Second); err != nil {
		t.Fatalf("new member after server restart cannot relay: %v", err)
	}

	// ---- 5) 服务器重启后，房主/成员服务端状态文件仅含元数据，不含明文密钥 ----
	statePath := env.stateFilePath()
	stateBytes, rerr := os.ReadFile(statePath)
	if rerr != nil {
		t.Fatalf("read state_file: %v", rerr)
	}
	stateText := string(stateBytes)
	decodedInv := decodeInvite(t, inv.Code)
	inviteKeyHex := strings.ToLower(decodedInv.InviteKey.String())
	if strings.Contains(stateText, env.hostKey) || strings.Contains(strings.ToLower(stateText), "glhost_") {
		t.Fatal("server state_file contains plaintext host key or prefix")
	}
	if strings.Contains(strings.ToLower(stateText), inviteKeyHex) {
		t.Fatal("server state_file contains plaintext invite key")
	}
	if !strings.Contains(stateText, decodedInv.InviteKey.Hash().String()) {
		t.Fatal("server state_file does not contain the invite key hash")
	}
	// 房主/成员静默重连后状态稳定。
	time.Sleep(300 * time.Millisecond)
	mustEcho("final-echo-after-restart")
}
