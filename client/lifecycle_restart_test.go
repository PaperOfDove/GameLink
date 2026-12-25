package client

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestNetworkLifecycleLocalVsRemote 覆盖网络生命周期语义：
// StopNetwork/Close/RemoveNetwork 都只影响本机（不删除服务端网络、成员、隧道、邀请）；仅显式 DeleteHostNetwork
// 才请求 NETWORK_DELETE；成员被删除时进入终态并停止重连；被删除网络无法再凭旧邀请码加入。
func TestNetworkLifecycleLocalVsRemote(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	c := newCluster(t, "lifecycle")
	nid := c.nid
	host := c.host

	alice, ast := c.join(t, "AliceLifePC", newFP("test/life-alice"))
	aliceID := ast.MyMemberID

	// 1) 房主 StopNetwork：仅停止本机连接/置 Enabled=false；成员会话保持在线、只看到房主离线。
	aliceRevBefore, _ := alice.mgr.Status(nid)
	if err := host.mgr.StopNetwork(nid); err != nil {
		t.Fatalf("host StopNetwork: %v", err)
	}
	hst, _ := host.mgr.Status(nid)
	if hst.State != StateStopped || hst.Connected || hst.Enabled {
		t.Fatalf("host stopped status wrong: state=%s connected=%v enabled=%v", hst.State, hst.Connected, hst.Enabled)
	}
	waitStatus(t, alice.mgr, nid, 4*time.Second, "alice sees host offline after host stop", func(s NetworkStatus) bool {
		return s.State == StateOnline && !s.HostOnline && s.Snapshot.Revision > aliceRevBefore.Revision
	})
	// StartNetwork 前，StopNetwork 后调用 DeleteHostNetwork 应返回 NOT_CONNECTED（不误删）。
	if err := host.mgr.DeleteHostNetwork(ctx, nid); ErrorCode(err) != ErrCodeNotConnected {
		t.Fatalf("DeleteHostNetwork while stopped: code=%s, want NOT_CONNECTED", ErrorCode(err))
	}

	// 2) 房主 Close（真实退出）：同样只关闭本机连接，不删除远端网络；成员保持在线并可继续恢复。
	if err := host.mgr.Close(); err != nil {
		t.Fatalf("host Close: %v", err)
	}
	if st, _ := alice.mgr.Status(nid); st.State != StateOnline || st.HostOnline {
		t.Fatalf("member should stay online with host offline: state=%s hostOnline=%v", st.State, st.HostOnline)
	}
	// 房主重新打开（同一数据目录）并显式启动该网络（StopNetwork 已将其 Enabled 置 false）：
	// NETWORK_OPEN 恢复，成员/邀请/隧道仍在，无需重新加入。
	host.mgr = host.openManager()
	if serr := host.mgr.StartNetwork(nid); serr != nil {
		t.Fatalf("host StartNetwork after reopen: %v", serr)
	}
	waitOnline(t, host.mgr, nid)
	waitStatus(t, alice.mgr, nid, 5*time.Second, "alice sees host back online", func(s NetworkStatus) bool { return s.HostOnline })
	hst, _ = host.mgr.Status(nid)
	if len(hst.Snapshot.Members) != 1 || hst.Snapshot.Members[0].MemberID.String() != aliceID || !hst.Snapshot.Members[0].Online {
		t.Fatalf("members not preserved across host close/reopen: %+v", hst.Snapshot.Members)
	}
	if inv, ok := host.mgr.CurrentInvite(nid); ok {
		_ = inv
	}

	// 3) 成员 RemoveNetwork 仅从本机移除档案（“忘记网络”），不请求服务端删除：服务端成员记录仍在（离线）。
	if err := alice.mgr.RemoveNetwork(nid); err != nil {
		t.Fatalf("alice RemoveNetwork: %v", err)
	}
	if len(alice.mgr.Statuses()) != 0 {
		t.Fatalf("alice profile should be removed locally")
	}
	if _, err := os.Stat(alice.dir); err != nil {
		t.Fatalf("alice dir: %v", err)
	}
	// 服务端仍保留 alice 成员记录，现在离线。
	waitStatus(t, host.mgr, nid, 4*time.Second, "host still has alice member offline after local remove", func(s NetworkStatus) bool {
		m, ok := s.FindMember(aliceID)
		return ok && !m.Online && len(s.Snapshot.Members) == 1
	})
	// 离线成员可被踢出（记录/隧道/邀请/指纹拉黑一并处理）。
	if _, err := host.mgr.KickMember(ctx, nid, aliceID); err != nil {
		t.Fatalf("host kick offline member: %v", err)
	}
	waitStatus(t, host.mgr, nid, 3*time.Second, "alice removed after offline kick", func(s NetworkStatus) bool {
		_, ok := s.FindMember(aliceID)
		return !ok
	})

	// 4) 同服务器第二个房主网络；成员网络只读本地，不能调用 DeleteHostNetwork。
	net2, err := host.mgr.CreateHostNetwork(ctx, c.env.addr, "第二网络")
	if err != nil {
		t.Fatalf("CreateHostNetwork second: %v", err)
	}
	bob, bst := c.join(t, "BobLifePC", newFP("test/life-bob"))
	bobID := bst.MyMemberID
	_ = bobID
	inv2, err := host.mgr.GenerateInvite(ctx, net2.NetworkID, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("GenerateInvite net2: %v", err)
	}
	// bob 已经加入 net1；为 net2 使用新客户端。
	bob2 := newTestClient(t, c.env, newFP("test/life-bob2"), "Bob2LifePC")
	b2st := bob2.importInvite(inv2.Code)
	if b2st.MyMemberID == "" || b2st.MyRole != protocol.RoleGuest {
		t.Fatalf("bob2 join net2 wrong: %+v", b2st)
	}
	if err := bob2.mgr.DeleteHostNetwork(ctx, net2.NetworkID); ErrorCode(err) != ErrCodeNotHost {
		t.Fatalf("member DeleteHostNetwork: code=%s, want NOT_HOST", ErrorCode(err))
	}

	// 5) 房主显式删除 net1：服务端永久删除（旧邀请码失效、无法再加入）；host 连接保持并继续管理 net2。
	oldInvite := c.newInvite(t, TTL1DaySeconds) // net1 当前 active 邀请
	if err := host.mgr.DeleteHostNetwork(ctx, nid); err != nil {
		t.Fatalf("DeleteHostNetwork net1: %v", err)
	}
	if _, ok := host.mgr.Status(nid); ok {
		t.Fatalf("deleted network still present in host statuses")
	}
	waitOnline(t, host.mgr, net2.NetworkID)
	waitStatus(t, bob2.mgr, net2.NetworkID, 5*time.Second, "bob2 net2 online with host after net1 delete", func(s NetworkStatus) bool {
		return s.State == StateOnline && s.HostOnline
	})
	if sts := host.mgr.Statuses(); len(sts) != 1 || sts[0].NetworkID != net2.NetworkID || sts[0].MyRole != protocol.RoleHost {
		t.Fatalf("host should keep net2 after deleting net1: %+v", sts)
	}
	// 凭旧邀请码加入已删除的 net1 → NETWORK_NOT_FOUND（网络已不存在）。
	dave := newTestClient(t, c.env, newFP("test/life-dave"), "DaveLifePC")
	if _, ierr := dave.mgr.ImportInvite(ctx, oldInvite.Code, ImportOptions{}); ErrorCode(ierr) != ErrCodeNetworkNotFound {
		t.Fatalf("join deleted network: code=%s (%v), want NETWORK_NOT_FOUND", ErrorCode(ierr), ierr)
	}
	if len(dave.mgr.Statuses()) != 0 {
		t.Fatalf("failed join on deleted network must not create profile")
	}

	// 6) 删除 net2：在线成员进入终态 NETWORK_DELETED、本地身份作废并停止重连；重启后仍为终态。
	if err := host.mgr.DeleteHostNetwork(ctx, net2.NetworkID); err != nil {
		t.Fatalf("DeleteHostNetwork net2: %v", err)
	}
	if len(host.mgr.Statuses()) != 0 {
		t.Fatalf("host should have no networks after deleting all")
	}
	b2 := waitStatus(t, bob2.mgr, net2.NetworkID, 5*time.Second, "bob2 terminal NETWORK_DELETED", func(s NetworkStatus) bool {
		return s.State == StateError && s.Terminal && s.ErrorCode == ErrCodeNetworkDeleted
	})
	if b2.MyRole != 0 || b2.MyMemberID != "" {
		t.Fatalf("deleted network member credentials not invalidated: role=%v member=%q", b2.MyRole, b2.MyMemberID)
	}
	// 不再自动重连；重开客户端仍是终态；显式 StartNetwork 需要新邀请码。
	if err := bob2.mgr.Close(); err != nil {
		t.Fatalf("bob2 close: %v", err)
	}
	bob2.mgr = bob2.openManager()
	if st, _ := bob2.mgr.Status(net2.NetworkID); !st.Terminal || st.ErrorCode != ErrCodeNetworkDeleted || st.State != StateError {
		t.Fatalf("NETWORK_DELETED terminal state not persisted: %+v", st)
	}
	if serr := bob2.mgr.StartNetwork(net2.NetworkID); ErrorCode(serr) != ErrCodeNeedsInvite {
		t.Fatalf("StartNetwork on deleted network: code=%s (%v), want NEEDS_INVITE", ErrorCode(serr), serr)
	}
	// 成员可在本机移除已删除网络档案。
	if err := bob2.mgr.RemoveNetwork(net2.NetworkID); err != nil {
		t.Fatalf("bob2 RemoveNetwork: %v", err)
	}
	if len(bob2.mgr.Statuses()) != 0 {
		t.Fatalf("bob2 profile not removed")
	}
	_ = bob.mgr.Close()
}

// waitRecoveredOnline 等待客户端在服务端重启后重新完成认证并拿到高于 minRev 的新快照。
func waitRecoveredOnline(t *testing.T, m *Manager, nid string, minRev uint64, extra func(NetworkStatus) bool) NetworkStatus {
	t.Helper()
	return waitStatus(t, m, nid, 12*time.Second, "recovered online after server restart", func(s NetworkStatus) bool {
		if s.State != StateOnline || !s.Connected || !s.HasSnapshot || s.Revision <= minRev {
			return false
		}
		if extra != nil && !extra(s) {
			return false
		}
		return true
	})
}

// TestServerRestartAndClientRestartRecovery 覆盖：
//   - 服务端重启（同一 state_file/证书/密钥/地址）后：host 自动重连并 NETWORK_OPEN；成员自动 MEMBER_RESUME；
//     成员角色、邀请记录（含 active 邀请码可继续使用）、隧道、锁/配额/保留状态全部恢复；中继 TCP/UDP 恢复；
//   - 客户端真实退出后重开：按 Enabled 自动恢复网络、身份与自建隧道；
//   - 房主/成员各自重启不要求重新邀请。
func TestServerRestartAndClientRestartRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newCluster(t, "restart")
	nid := c.nid
	host := c.host

	alice, ast := c.join(t, "AliceRestartPC", newFP("test/restart-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	bob, bst := c.join(t, "BobRestartPC", newFP("test/restart-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)

	// 本机回显服务与隧道：房主 TCP；成员 Bob TCP + UDP。
	hostTCPLocal, stopHostTCP := startTCPEcho(t)
	defer stopHostTCP()
	bobTCPLocal, stopBobTCP := startTCPEcho(t)
	defer stopBobTCP()
	bobUDPLocal, stopBobUDP := startUDPEcho(t)
	defer stopBobUDP()
	extHostTCP := freePort(t, "tcp")
	extBobTCP := freePort(t, "tcp")
	extBobUDP := freePort(t, "udp")
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "HostTCP", Protocol: "tcp", LocalPort: hostTCPLocal, ExternalPort: extHostTCP}); err != nil {
		t.Fatalf("host CreateTunnel: %v", err)
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP", Protocol: "tcp", LocalPort: bobTCPLocal, ExternalPort: extBobTCP}); err != nil {
		t.Fatalf("bob CreateTunnel tcp: %v", err)
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobUDP", Protocol: "udp", LocalPort: bobUDPLocal, ExternalPort: extBobUDP}); err != nil {
		t.Fatalf("bob CreateTunnel udp: %v", err)
	}
	// 跨客户端同步点：记录三条将用于重启回显的隧道 ID，并在回显前等待请求者 Charlie 的公开快照同时看到它们。
	hostTCPID := waitTunnelID(t, host.mgr, nid, "HostTCP")
	bobTCPID := waitTunnelID(t, host.mgr, nid, "BobTCP")
	bobUDPID := waitTunnelID(t, host.mgr, nid, "BobUDP")
	// 被管理员锁定的隧道状态应跨重启保留：Alice 锁定 Bob 的 UDP 隧道？（会阻止中继 UDP 验证；改用新增第 4 条暂时锁定后不用于中继）。
	// 这里锁定并升级一条额外隧道以验证锁持久化。
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "AliceLocked", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("alice CreateTunnel: %v", err)
	}
	aliceOwn, _ := alice.mgr.OwnTunnels(nid)
	lockedSID := aliceOwn[0].ServiceID.String()
	// 跨客户端同步（LN-R021-01）：LockTunnel 发请求前会先按房主本机快照预检隧道存在性、所有者角色与锁级别。
	// Alice 的 CreateTunnel 返回只代表服务端已接受且 Alice 自己已应用响应快照；服务端广播的新隧道事件在并发负载下
	// 可能尚未应用到房主缓存（此前直接 LockTunnel 会在这里得到本地 TUNNEL_NOT_FOUND，请求未到服务端）。
	// 先带超时等待房主快照确实包含 AliceLocked，且权限状态就绪（成员 Alice 为管理员 → 房主可对其施加 host 级锁；
	// 隧道启用中且尚未被锁），再发起锁定；不以固定 sleep 或弱化后续断言代替。
	waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, "host snapshot has AliceLocked (admin-owned, enabled, unlocked) before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		if tt.Name != "AliceLocked" || tt.OwnerType != protocol.OwnerTypeMember || tt.OwnerID.String() != aliceID || !tt.Enabled || tt.Lock != nil {
			return false
		}
		mem, ok := st.FindMember(aliceID)
		return ok && mem.Role == protocol.RoleAdmin && st.MyRole == protocol.RoleHost
	})
	if _, err := host.mgr.LockTunnel(ctx, nid, lockedSID); err != nil {
		t.Fatalf("host lock alice tunnel: %v", err)
	}
	// 房主 active 邀请（1 日）与 Bob 玩家邀请（600 秒）应跨重启保留并可继续使用。
	hostInv := c.newInvite(t, TTL1DaySeconds)
	bobInv, err := bob.mgr.RefreshInvite(ctx, nid)
	if err != nil {
		t.Fatalf("bob RefreshInvite: %v", err)
	}

	hBefore, _ := host.mgr.Status(nid)
	bBefore, _ := bob.mgr.Status(nid)
	aBefore, _ := alice.mgr.Status(nid)
	charlie := newTestClient(t, c.env, newFP("test/restart-charlie"), "CharlieRestartPC")
	charlie.mgr = charlie.openManager()
	// charlie 尚未加入，稍后用重启前的邀请码加入。

	// ---- 服务端重启 ----
	c.env.restart()
	// 客户端自动重连（普通断开指数退避）并恢复到新 revision。
	waitRecoveredOnline(t, host.mgr, nid, hBefore.Revision, func(s NetworkStatus) bool {
		if !s.Snapshot.Host.Online || len(s.Snapshot.Members) != 2 {
			return false
		}
		for _, m := range s.Snapshot.Members {
			if !m.Online {
				return false
			}
		}
		return true
	})
	waitRecoveredOnline(t, bob.mgr, nid, bBefore.Revision, func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && s.HostOnline && len(s.Snapshot.Members) == 2
	})
	waitRecoveredOnline(t, alice.mgr, nid, aBefore.Revision, func(s NetworkStatus) bool {
		return s.MyRole == protocol.RoleAdmin && s.HostOnline
	})
	hAfter, _ := host.mgr.Status(nid)
	// 角色保持。
	roles := map[string]protocol.Role{}
	for _, m := range hAfter.Snapshot.Members {
		roles[m.MemberID.String()] = m.Role
	}
	if roles[aliceID] != protocol.RoleAdmin || roles[bobID] != protocol.RolePlayer {
		t.Fatalf("member roles not recovered after restart: %v", roles)
	}
	// 隧道恢复在线；被房主锁定的隧道保持锁与离线（enabled 不变）。
	waitStatus(t, host.mgr, nid, 5*time.Second, "host sees all recovered tunnels online", func(s NetworkStatus) bool {
		for _, tt := range s.Snapshot.Tunnels {
			if tt.ServiceID.String() == lockedSID {
				if tt.Lock == nil || tt.Lock.Level != protocol.LockLevelHost || tt.Online {
					return false
				}
				continue
			}
			if !tt.Online {
				return false
			}
		}
		return len(s.Snapshot.Tunnels) == 4
	})
	// 邀请记录恢复：房主 active 记录不变，Bob 的玩家 active 记录（600 秒）仍可见；自己的密钥本地保留，可重建同一邀请码。
	if cur, ok := host.mgr.CurrentInvite(nid); !ok || cur.Code != hostInv.Code || cur.InviteID != hostInv.InviteID {
		t.Fatalf("host invite not restored after restart: ok=%v", ok)
	}
	if bcur, ok := bob.mgr.CurrentInvite(nid); !ok || bcur.Code != bobInv.Code || bcur.TTLSeconds != TTLPlayerSeconds {
		t.Fatalf("bob player invite not restored after restart: ok=%v", ok)
	}
	waitStatus(t, bob.mgr, nid, 5*time.Second, "bob own invite cache active after restart", func(s NetworkStatus) bool {
		if s.OwnInvite == nil || s.OwnInvite.InviteID != bobInv.InviteID {
			return false
		}
		for _, r := range s.Invites {
			if r.InviteID.String() == bobInv.InviteID && r.Status == protocol.InviteStatusActive {
				return true
			}
		}
		return false
	})
	// 重启前生成的邀请码仍可加入（邀请记录持久化）。
	charlie.mgr = charlie.openManager()
	dst := charlie.importInvite(hostInv.Code)
	if dst.MyRole != protocol.RoleGuest {
		t.Fatalf("invite created before restart should still work: role=%v", dst.MyRole)
	}
	waitStatus(t, host.mgr, nid, 4*time.Second, "host sees charlie after restart", func(s NetworkStatus) bool {
		m, ok := s.FindMember(dst.MyMemberID)
		return ok && m.Online && len(s.Snapshot.Members) == 3
	})
	// 中继在重启后恢复：Alice 经房主 TCP、Bob TCP、Bob UDP（大包分片）回显。
	cst, _ := charlie.mgr.Status(nid)
	waitTunnelsReady(t, charlie.mgr, nid, 6*time.Second, "charlie snapshot HostTCP+BobTCP+BobUDP online after server restart (no listen errors)", hostTCPID, bobTCPID, bobUDPID)
	tcpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "tcp", extHostTCP), "after-server-restart-host-tunnel")
	tcpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "tcp", extBobTCP), "after-server-restart-member-tunnel")
	udpEchoThroughDiag(t, loopbackAddr(cst.LoopbackIP, "udp", extBobUDP), bytes.Repeat([]byte("R"), 4000), tunnelDiagnostics(charlie.mgr, nid, bobUDPID, bobTCPID, hostTCPID))

	// 持久化状态文件确实写入且为 v2 schema。
	stateRaw, rerr := os.ReadFile(c.env.cfg.StateFile)
	if rerr != nil || !bytes.Contains(stateRaw, []byte(`"version": 2`)) && !bytes.Contains(stateRaw, []byte(`"version":2`)) || !bytes.Contains(stateRaw, []byte(`"networks"`)) {
		t.Fatalf("state_file v2 not found/readable: err=%v", rerr)
	}

	// ---- 成员客户端重启（真实退出 → 重开 → StartEnabled）----
	if err := bob.mgr.Close(); err != nil {
		t.Fatalf("bob close: %v", err)
	}
	waitStatus(t, host.mgr, nid, 5*time.Second, "host sees bob offline after bob exit", func(s NetworkStatus) bool {
		m, ok := s.FindMember(bobID)
		return ok && !m.Online
	})
	bob.mgr = bob.openManager()
	bob.mgr.StartEnabled()
	waitRecoveredOnline(t, bob.mgr, nid, bBefore.Revision, func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && s.HostOnline
	})
	bobTCPAfterRestart := waitTunnelID(t, bob.mgr, nid, "BobTCP")
	bobUDPAfterRestart := waitTunnelID(t, bob.mgr, nid, "BobUDP")
	waitTunnel(t, bob.mgr, nid, bobTCPAfterRestart, 6*time.Second, "BobTCP online after bob client restart", func(tt protocol.Tunnel) bool { return tt.Online })
	// 与 relay_integration 同一同步点：请求者 Charlie 的公开快照须同时看到 BobTCP 与 BobUDP 在线且无 ListenErrors 后才回显。
	waitTunnelsReady(t, bob.mgr, nid, 6*time.Second, "bob own snapshot BobTCP+BobUDP online after bob client restart", bobTCPAfterRestart, bobUDPAfterRestart)
	waitTunnelsReady(t, charlie.mgr, nid, 6*time.Second, "charlie snapshot BobTCP+BobUDP online after bob client restart (no listen errors)", bobTCPAfterRestart, bobUDPAfterRestart)
	tcpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "tcp", extBobTCP), "after-bob-client-restart")
	udpEchoThroughDiag(t, loopbackAddr(cst.LoopbackIP, "udp", extBobUDP), []byte("bob-udp-after-client-restart"), tunnelDiagnostics(charlie.mgr, nid, bobUDPAfterRestart, bobTCPAfterRestart))

	// ---- 房主客户端重启 ----
	if err := host.mgr.Close(); err != nil {
		t.Fatalf("host close: %v", err)
	}
	waitStatus(t, bob.mgr, nid, 5*time.Second, "bob sees host offline after host exit", func(s NetworkStatus) bool { return !s.HostOnline })
	host.mgr = host.openManager()
	host.mgr.StartEnabled()
	waitOnline(t, host.mgr, nid)
	waitStatus(t, bob.mgr, nid, 6*time.Second, "bob sees host back after host client restart", func(s NetworkStatus) bool { return s.HostOnline })
	hostTCPAfterRestart := waitTunnelID(t, host.mgr, nid, "HostTCP")
	waitTunnel(t, bob.mgr, nid, hostTCPAfterRestart, 6*time.Second, "HostTCP online after host client restart", func(tt protocol.Tunnel) bool { return tt.Online })
	waitTunnelsReady(t, bob.mgr, nid, 6*time.Second, "bob snapshot HostTCP online after host client restart (no listen errors)", hostTCPAfterRestart)
	tcpEchoThrough(t, loopbackAddr(cst.LoopbackIP, "tcp", extHostTCP), "after-host-client-restart")
	// 房主重开后仍能看到成员、邀请与自己锁定的隧道。
	hFinal, _ := host.mgr.Status(nid)
	if len(hFinal.Snapshot.Members) != 3 {
		t.Fatalf("host members after restart = %d, want 3", len(hFinal.Snapshot.Members))
	}
	if cur, ok := host.mgr.CurrentInvite(nid); !ok || cur.Code != hostInv.Code {
		t.Fatalf("host invite after host client restart wrong: ok=%v", ok)
	}
	waitTunnel(t, host.mgr, nid, lockedSID, 5*time.Second, "locked tunnel state persisted", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && !tt.Online
	})
}

func waitTunnelID(t *testing.T, m *Manager, nid, name string) string {
	t.Helper()
	var sid string
	waitFor(t, 5*time.Second, "find tunnel id "+name, func() bool {
		st, ok := m.Status(nid)
		if !ok || !st.HasSnapshot {
			return false
		}
		for _, tt := range st.Snapshot.Tunnels {
			if tt.Name == name {
				sid = tt.ServiceID.String()
				return true
			}
		}
		return false
	})
	return sid
}
