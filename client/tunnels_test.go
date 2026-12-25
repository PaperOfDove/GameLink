package client

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestTunnelTotalCapClientPrecheck 验证同一网络隧道总数上限（按服务端通告的 limits.max_tunnels_per_network）
// 在客户端侧预检：达到上限后再创建直接返回 TUNNEL_LIMIT（不发送请求、快照不变）。
func TestTunnelTotalCapClientPrecheck(t *testing.T) {
	env := newTestServer(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxTunnelsPerNetwork = 2 })
	host := newTestClient(t, env, newFP("test/totalcap-host"), "CapHostPC")
	host.setupHost()
	hst := host.createHostNetwork("限额网络")
	nid := hst.NetworkID
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "T1", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); err != nil {
		t.Fatalf("create T1: %v", err)
	}
	st, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "T2", Protocol: "udp", LocalPort: freePort(t, "udp"), ExternalPort: freePort(t, "udp")})
	if err != nil || len(st.Snapshot.Tunnels) != 2 {
		t.Fatalf("create T2: err=%v tunnels=%d", err, len(st.Snapshot.Tunnels))
	}
	if _, err := host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "T3", Protocol: "tcp", LocalPort: freePort(t, "tcp"), ExternalPort: freePort(t, "tcp")}); ErrorCode(err) != protocol.CodeTunnelLimit {
		t.Fatalf("third tunnel over server cap: code=%s (%v), want TUNNEL_LIMIT", ErrorCode(err), err)
	}
	if st2, _ := host.mgr.Status(nid); len(st2.Snapshot.Tunnels) != 2 {
		t.Fatalf("failed create must not add tunnel: %d", len(st2.Snapshot.Tunnels))
	}
}

// TestTunnelLockQuotaRetained 覆盖自建隧道：创建/参数/端口/总量预检、所有者边界、管理员/房主锁定与升级/解锁、
// 玩家配额（2 条、降级后最新 2 条免配额与删除恢复）、访客保留仅可删除。
func TestTunnelLockQuotaRetained(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := newCluster(t, "tunnels")
	nid := c.nid

	alice, ast := c.join(t, "AlicePC", newFP("test/tun-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	bob, bst := c.join(t, "BobPC", newFP("test/tun-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)
	charlie, cst := c.join(t, "CharliePC", newFP("test/tun-charlie"))
	charlieID := cst.MyMemberID

	// 房主创建一条 TCP 隧道（实际回显用于后续中继测试）。
	hostLocal, stopHostEcho := startTCPEcho(t)
	defer stopHostEcho()
	hostExt := freePort(t, "tcp")
	hst, err := c.host.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "HostTCP", Protocol: "tcp", LocalPort: hostLocal, ExternalPort: hostExt})
	if err != nil {
		t.Fatalf("host CreateTunnel: %v", err)
	}
	hostTun := hst.Snapshot.Tunnels[0]
	if !hostTun.Online || !hostTun.Enabled || hostTun.OwnerType != protocol.OwnerTypeHost {
		t.Fatalf("host tunnel creation snapshot wrong: %+v", hostTun)
	}
	hid := hostTun.ServiceID.String()

	// 管理员可创建多条（无玩家 2 条限制）：UDP 与房主 TCP 同端口合法；TCP 同端口冲突；同 service_id 冲突；非法参数。
	aliceExt := freePort(t, "udp")
	aliceLocal, stopAliceUDP := startUDPEcho(t)
	defer stopAliceUDP()
	ast, err = alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "AdminUDP", Protocol: "udp", LocalPort: aliceLocal, ExternalPort: aliceExt})
	if err != nil {
		t.Fatalf("admin CreateTunnel UDP: %v", err)
	}
	if err := alice.mgr.CheckExternalPort(nid, "udp", aliceExt, ""); ErrorCode(err) != protocol.CodePortConflict {
		t.Fatalf("CheckExternalPort own udp port: code=%s, want PORT_CONFLICT", ErrorCode(err))
	}
	if err := alice.mgr.CheckExternalPort(nid, "tcp", aliceExt, ""); err != nil {
		t.Fatalf("CheckExternalPort other protocol same port should be free: %v", err)
	}
	// 管理员可创建与房主 TCP 隧道不同协议的同端口隧道。
	if ast, err = alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "AdminUDPOnHostPort", Protocol: "udp", LocalPort: aliceLocal, ExternalPort: hostExt}); err != nil {
		t.Fatalf("admin CreateTunnel UDP on host TCP port: %v", err)
	}
	// 再建 UDP 同端口 → PORT_CONFLICT（预检）。
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "Dup", Protocol: "udp", LocalPort: aliceLocal, ExternalPort: hostExt}); ErrorCode(err) != protocol.CodePortConflict {
		t.Fatalf("UDP same external port: code=%s, want PORT_CONFLICT", ErrorCode(err))
	}
	var msg string
	if err := alice.mgr.CheckExternalPort(nid, "tcp", hostExt, ""); err != nil {
		ce := new(Error)
		if !errors.As(err, &ce) || ce.Code != protocol.CodePortConflict {
			t.Fatalf("CheckExternalPort tcp hostExt: %v", err)
		}
		msg = ce.Message
		if !strings.Contains(msg, "HostTCP") || !strings.Contains(msg, "占用") {
			t.Fatalf("port conflict message should name occupying tunnel: %q", msg)
		}
	} else {
		t.Fatalf("CheckExternalPort should report conflict")
	}
	// 相同 service_id（使用已有 host 隧道 id 创建）→ TUNNEL_EXISTS。
	bobExt1 := freePort(t, "tcp")
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{ServiceID: hid, Name: "DupID", Protocol: "tcp", LocalPort: 1, ExternalPort: bobExt1}); ErrorCode(err) != protocol.CodeTunnelExists {
		t.Fatalf("duplicate service id: code=%s, want TUNNEL_EXISTS", ErrorCode(err))
	}
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "Bad", Protocol: "tcp", LocalPort: 0, ExternalPort: 1234}); ErrorCode(err) != protocol.CodeBadRequest {
		t.Fatalf("invalid local port: code=%s, want BAD_REQUEST", ErrorCode(err))
	}
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "Bad", Protocol: "sctp", LocalPort: 1234, ExternalPort: 1234}); ErrorCode(err) != protocol.CodeBadRequest {
		t.Fatalf("invalid protocol: code=%s, want BAD_REQUEST", ErrorCode(err))
	}
	if _, err := alice.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "  ", Protocol: "tcp", LocalPort: 1234, ExternalPort: 1234}); ErrorCode(err) != protocol.CodeBadRequest {
		t.Fatalf("invalid name: code=%s, want BAD_REQUEST", ErrorCode(err))
	}

	// 玩家 Bob：2 条上限（客户端预检，不发送请求），第 3 条 QUOTA_EXCEEDED。
	bobLocal1, stopBobEcho1 := startTCPEcho(t)
	defer stopBobEcho1()
	bobLocal2, stopBobEcho2 := startUDPEcho(t)
	defer stopBobEcho2()
	bst, err = bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: bobExt1})
	if err != nil {
		t.Fatalf("bob CreateTunnel #1: %v", err)
	}
	if len(bst.Snapshot.Tunnels) != 4 {
		t.Fatalf("snapshot tunnels = %d, want 4 (host H + 2 admin + bob #1)", len(bst.Snapshot.Tunnels))
	}
	bobExt2 := freePort(t, "udp")
	bst, err = bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobUDP", Protocol: "udp", LocalPort: bobLocal2, ExternalPort: bobExt2})
	if err != nil {
		t.Fatalf("bob CreateTunnel #2: %v", err)
	}
	own, _ := bob.mgr.OwnTunnels(nid)
	if len(own) != 2 {
		t.Fatalf("bob own tunnels = %d, want 2", len(own))
	}
	var b1, b2 protocol.Tunnel
	for _, tun := range own {
		if tun.Protocol == "tcp" {
			b1 = tun
		} else {
			b2 = tun
		}
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobThird", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: freePort(t, "tcp")}); ErrorCode(err) != protocol.CodeQuotaExceeded {
		t.Fatalf("bob 3rd tunnel: code=%s (%v), want QUOTA_EXCEEDED", ErrorCode(err), err)
	}
	// 玩家已满 2 条时，创建检查顺序与协议一致：配额（QUOTA_EXCEEDED）先于端口冲突（见 §5.6.2 第 6/7 步）。
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "Conflict", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: hostExt}); !asErrCode(err, protocol.CodeQuotaExceeded) {
		t.Fatalf("bob over-quota create should report QUOTA_EXCEEDED first: %v", err)
	}
	if own, _ := bob.mgr.OwnTunnels(nid); len(own) != 2 {
		t.Fatalf("failed creates must not change own tunnels: %d", len(own))
	}
	// 玩家不能修改/启停/删除他人隧道。
	if _, err := bob.mgr.UpdateTunnel(ctx, nid, hid, TunnelInput{Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: hostExt}); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player updating host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, hid, false); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player disabling host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := bob.mgr.DeleteTunnel(ctx, nid, hid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player deleting host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := bob.mgr.LockTunnel(ctx, nid, hid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player locking: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 管理员/房主也不能修改他人参数或直接启停他人隧道。
	if _, err := alice.mgr.UpdateTunnel(ctx, nid, hid, TunnelInput{Name: "hack", Protocol: "tcp", LocalPort: 1, ExternalPort: hostExt}); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin updating host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 跨客户端同步（LN-R021-01）：房主启停成员隧道会先按房主本机快照预检隧道存在性与所有权；等待房主快照已包含
	// Bob 的 TCP 隧道且 Bob 当前角色为玩家，确保 FORBIDDEN 来自所有权预检而非快照尚未同步（TUNNEL_NOT_FOUND）。
	waitForTunnelInSnapshot(t, c.host.mgr, nid, b1.ServiceID.String(), 4*time.Second, "host snapshot has bob TCP tunnel (player-owned) before SetTunnelEnabled", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == bobID && st.TunnelOwnerRole(tt) == protocol.RolePlayer
	})
	if _, err := c.host.mgr.SetTunnelEnabled(ctx, nid, b1.ServiceID.String(), false); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("host toggling member tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.DeleteTunnel(ctx, nid, hid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin deleting host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.LockTunnel(ctx, nid, hid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin locking host tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 管理员不能锁定自己的隧道。
	aliceOwn, _ := alice.mgr.OwnTunnels(nid)
	if len(aliceOwn) != 2 {
		t.Fatalf("alice own tunnels = %d, want 2", len(aliceOwn))
	}
	if _, err := alice.mgr.LockTunnel(ctx, nid, aliceOwn[0].ServiceID.String()); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin locking own tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}

	// 管理员锁定 Bob 的 TCP 隧道 → admin 级锁。
	b1id := b1.ServiceID.String()
	// 跨客户端同步（LN-R021-01）：LockTunnel 先按 Alice 自己的快照预检存在性与所有者角色（Bob 为玩家）。
	waitForTunnelInSnapshot(t, alice.mgr, nid, b1id, 3*time.Second, "alice sees bob tunnel online (player-owned) before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.Online && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == bobID && st.TunnelOwnerRole(tt) == protocol.RolePlayer
	})
	if _, err := alice.mgr.LockTunnel(ctx, nid, b1id); err != nil {
		t.Fatalf("admin LockTunnel(bob): %v", err)
	}
	bt := waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "admin lock visible on bob", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin
	})
	if bt.Lock.ActorRole != protocol.RoleAdmin || bt.Lock.ActorID.String() != aliceID || bt.Online || !bt.Enabled {
		t.Fatalf("admin lock fields wrong: lock=%+v online=%v enabled=%v", bt.Lock, bt.Online, bt.Enabled)
	}
	// 被锁隧道：所有者不能启用（幂等 true 也报 TUNNEL_LOCKED）；可停用；可修改参数（保持离线）。
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, b1id, true); ErrorCode(err) != protocol.CodeTunnelLocked {
		t.Fatalf("enable admin-locked tunnel: code=%s (%v), want TUNNEL_LOCKED", ErrorCode(err), err)
	}
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, b1id, false); err != nil {
		t.Fatalf("disable locked own tunnel should be allowed: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "tunnel disabled", func(tt protocol.Tunnel) bool { return !tt.Enabled && tt.Lock != nil })
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, b1id, true); ErrorCode(err) != protocol.CodeTunnelLocked {
		t.Fatalf("enable disabled locked tunnel: code=%s, want TUNNEL_LOCKED", ErrorCode(err))
	}
	// 修改参数（锁保留、仍离线）。
	if _, err := bob.mgr.UpdateTunnel(ctx, nid, b1id, TunnelInput{Name: "BobTCP-renamed", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: bobExt1}); err != nil {
		t.Fatalf("owner UpdateTunnel while locked: %v", err)
	}
	// 跨客户端同步：房主随后的 LockTunnel 升级依赖房主本机快照已应用 Bob 的改名与 admin 级锁，且 Bob 仍为玩家。
	waitForTunnelInSnapshot(t, c.host.mgr, nid, b1id, 3*time.Second, "renamed tunnel visible (admin-locked, player-owned) before host LockTunnel upgrade", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.Name == "BobTCP-renamed" && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == bobID && tt.Lock != nil && tt.Lock.Level == protocol.LockLevelAdmin && !tt.Online && st.TunnelOwnerRole(tt) == protocol.RolePlayer
	})
	// 修改参数与他人端口冲突 → PORT_CONFLICT（排除自身端口）。
	if _, err := bob.mgr.UpdateTunnel(ctx, nid, b1id, TunnelInput{Name: "BobTCP-renamed", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: hostExt}); !asErrCode(err, protocol.CodePortConflict) {
		t.Fatalf("owner UpdateTunnel conflict: %v", err)
	}

	// 管理员再次锁定 → 幂等 no-op；房主锁定 → 升级为 host 级锁（仅房主可解锁）。
	aliceAfter, _ := alice.mgr.LockTunnel(ctx, nid, b1id)
	if tt, _ := aliceAfter.FindTunnel(b1id); tt.Lock == nil || tt.Lock.Level != protocol.LockLevelAdmin {
		t.Fatalf("admin re-lock should be idempotent admin lock: %+v", tt.Lock)
	}
	if _, err := c.host.mgr.LockTunnel(ctx, nid, b1id); err != nil {
		t.Fatalf("host LockTunnel upgrade: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "lock upgraded to host", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && tt.Lock.ActorRole == protocol.RoleHost && tt.Lock.ActorID.IsZero()
	})
	// 跨客户端同步：等待 Alice 自己的快照也看到 host 级锁，后续管理员解锁/再锁定才会命中本地预检（FORBIDDEN），
	// 而不是凭旧的 admin 锁快照把请求发给服务端后再被拒绝。
	waitForTunnelInSnapshot(t, alice.mgr, nid, b1id, 3*time.Second, "alice sees host-level lock before admin unlock/lock attempts", func(_ NetworkStatus, tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost
	})
	if _, err := alice.mgr.UnlockTunnel(ctx, nid, b1id); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin unlocking host lock: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := alice.mgr.LockTunnel(ctx, nid, b1id); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin locking host-locked tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := bob.mgr.UnlockTunnel(ctx, nid, b1id); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("player unlocking: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := c.host.mgr.UnlockTunnel(ctx, nid, b1id); err != nil {
		t.Fatalf("host UnlockTunnel: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "unlocked remains disabled", func(tt protocol.Tunnel) bool { return tt.Lock == nil && !tt.Enabled })
	if _, err := c.host.mgr.UnlockTunnel(ctx, nid, b1id); ErrorCode(err) != protocol.CodeTunnelNotLocked {
		t.Fatalf("unlock without lock: code=%s, want TUNNEL_NOT_LOCKED", ErrorCode(err))
	}
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, b1id, true); err != nil {
		t.Fatalf("owner enable after unlock: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 3*time.Second, "re-enabled online", func(tt protocol.Tunnel) bool { return tt.Enabled && tt.Online && tt.Lock == nil })

	// 房主锁定管理员隧道：管理员不能解锁/启用，可停用；房主解锁后管理员可重新启用。
	au := aliceOwn[0]
	auid := au.ServiceID.String()
	// 跨客户端同步：LockTunnel 先按房主快照预检存在性与所有者角色（Alice 为管理员 → 可施加 host 级锁）。
	waitForTunnelInSnapshot(t, c.host.mgr, nid, auid, 3*time.Second, "host sees admin tunnel online (admin-owned, unlocked) before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.Online && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == aliceID && tt.Lock == nil && st.TunnelOwnerRole(tt) == protocol.RoleAdmin
	})
	if _, err := c.host.mgr.LockTunnel(ctx, nid, auid); err != nil {
		t.Fatalf("host LockTunnel(admin): %v", err)
	}
	at := waitTunnel(t, alice.mgr, nid, auid, 3*time.Second, "admin tunnel locked by host", func(tt protocol.Tunnel) bool {
		return tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost && !tt.Online
	})
	if !at.Enabled {
		t.Fatalf("lock must not change enabled: %+v", at)
	}
	if _, err := alice.mgr.SetTunnelEnabled(ctx, nid, auid, true); ErrorCode(err) != protocol.CodeTunnelLocked {
		t.Fatalf("admin enabling host-locked own tunnel: code=%s, want TUNNEL_LOCKED", ErrorCode(err))
	}
	if _, err := alice.mgr.SetTunnelEnabled(ctx, nid, auid, false); err != nil {
		t.Fatalf("admin disabling host-locked own tunnel should be allowed: %v", err)
	}
	if _, err := alice.mgr.UnlockTunnel(ctx, nid, auid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin unlocking own host lock: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := c.host.mgr.UnlockTunnel(ctx, nid, auid); err != nil {
		t.Fatalf("host unlock admin tunnel: %v", err)
	}
	if _, err := alice.mgr.SetTunnelEnabled(ctx, nid, auid, true); err != nil {
		t.Fatalf("admin re-enable after host unlock: %v", err)
	}
	waitTunnel(t, alice.mgr, nid, auid, 3*time.Second, "admin tunnel online again", func(tt protocol.Tunnel) bool { return tt.Online && tt.Lock == nil })

	// 访客保留：Charlie 先升玩家建 1 条隧道，再被降为访客 → guest_retained，仅可删除。
	c.setRole(t, charlie, charlieID, protocol.RolePlayer)
	clocal, stopCharlieEcho := startTCPEcho(t)
	defer stopCharlieEcho()
	cext := freePort(t, "tcp")
	cst, err = charlie.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "CharlieTCP", Protocol: "tcp", LocalPort: clocal, ExternalPort: cext})
	if err != nil {
		t.Fatalf("charlie CreateTunnel: %v", err)
	}
	var ctid string
	for _, tt := range cst.Snapshot.Tunnels {
		if cst.OwnsTunnel(tt) && tt.Name == "CharlieTCP" {
			ctid = tt.ServiceID.String()
		}
	}
	if ctid == "" {
		t.Fatalf("charlie tunnel not found in snapshot: %+v", cst.Snapshot.Tunnels)
	}
	if _, err := charlie.mgr.SetTunnelEnabled(ctx, nid, ctid, false); err != nil {
		t.Fatalf("charlie disable: %v", err)
	}
	if _, err := charlie.mgr.SetTunnelEnabled(ctx, nid, ctid, true); err != nil {
		t.Fatalf("charlie re-enable: %v", err)
	}
	c.setRole(t, charlie, charlieID, protocol.RoleGuest)
	ct := waitTunnel(t, charlie.mgr, nid, ctid, 3*time.Second, "guest retained", func(tt protocol.Tunnel) bool {
		return tt.GuestRetained && !tt.Enabled && !tt.Online
	})
	if ct.OwnerID.String() != charlieID {
		t.Fatalf("retained tunnel owner wrong")
	}
	// 降为访客后的全部启停/改参数请求一律 TUNNEL_RETAINED（true/false 均同）。
	if _, err := charlie.mgr.SetTunnelEnabled(ctx, nid, ctid, true); ErrorCode(err) != protocol.CodeTunnelRetained {
		t.Fatalf("guest enable retained: code=%s, want TUNNEL_RETAINED", ErrorCode(err))
	}
	if _, err := charlie.mgr.SetTunnelEnabled(ctx, nid, ctid, false); ErrorCode(err) != protocol.CodeTunnelRetained {
		t.Fatalf("guest disable retained: code=%s, want TUNNEL_RETAINED", ErrorCode(err))
	}
	if _, err := charlie.mgr.UpdateTunnel(ctx, nid, ctid, TunnelInput{Name: "x", Protocol: "tcp", LocalPort: clocal, ExternalPort: cext}); ErrorCode(err) != protocol.CodeTunnelRetained {
		t.Fatalf("guest update retained: code=%s, want TUNNEL_RETAINED", ErrorCode(err))
	}
	// 管理员不能锁定访客保留隧道；房主也不能锁（访客保留应删除）。
	// 跨客户端同步（LN-R021-01）：Alice 与房主都须先在自己的快照中看到 Charlie 的保留隧道且 Charlie 当前为访客
	// （guest_retained），锁定请求才会命中“管理员/房主不能锁访客保留隧道”的本地预检（FORBIDDEN）而非 TUNNEL_NOT_FOUND。
	for _, who := range []struct {
		m   *Manager
		lbl string
	}{{alice.mgr, "alice"}, {c.host.mgr, "host"}} {
		waitForTunnelInSnapshot(t, who.m, nid, ctid, 4*time.Second, who.lbl+" snapshot has charlie guest-retained tunnel before LockTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
			return tt.GuestRetained && !tt.Enabled && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == charlieID && st.TunnelOwnerRole(tt) == protocol.RoleGuest
		})
	}
	if _, err := alice.mgr.LockTunnel(ctx, nid, ctid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("admin locking guest-retained tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	if _, err := c.host.mgr.LockTunnel(ctx, nid, ctid); ErrorCode(err) != protocol.CodeForbidden {
		t.Fatalf("host locking guest-retained tunnel: code=%s, want FORBIDDEN", ErrorCode(err))
	}
	// 访客本人可删除保留隧道；房主/管理员也可按权限删除。
	if _, err := charlie.mgr.DeleteTunnel(ctx, nid, ctid); err != nil {
		t.Fatalf("guest delete own retained tunnel: %v", err)
	}
	waitStatus(t, charlie.mgr, nid, 3*time.Second, "retained tunnel deleted", func(s NetworkStatus) bool {
		_, ok := s.FindTunnel(ctid)
		return !ok
	})
	if own, _ := charlie.mgr.OwnTunnels(nid); len(own) != 0 {
		t.Fatalf("charlie own registry not pruned after delete: %d", len(own))
	}

	// 管理员删除玩家隧道（Alice 删 Bob 的 UDP 隧道）→ 释放配额；Bob 可再建。
	b2id := b2.ServiceID.String()
	// 跨客户端同步：删除前确认 Alice 自己的快照包含 Bob 的 UDP 隧道且 Bob 当前角色为玩家（管理员可删）。
	waitForTunnelInSnapshot(t, alice.mgr, nid, b2id, 3*time.Second, "alice snapshot has bob UDP tunnel (player-owned) before DeleteTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == bobID && st.TunnelOwnerRole(tt) == protocol.RolePlayer
	})
	if _, err := alice.mgr.DeleteTunnel(ctx, nid, b2id); err != nil {
		t.Fatalf("admin delete player tunnel: %v", err)
	}
	waitStatus(t, bob.mgr, nid, 3*time.Second, "bob udp tunnel deleted", func(s NetworkStatus) bool {
		_, ok := s.FindTunnel(b2id)
		return !ok
	})
	if own, _ := bob.mgr.OwnTunnels(nid); len(own) != 1 {
		t.Fatalf("bob own registry after admin delete = %d, want 1", len(own))
	}
	// 房主删除管理员隧道 → Alice 登记清理。
	// 跨客户端同步：确认房主快照包含 Alice 的管理员隧道（所有者 Alice 当前仍为管理员；房主可删任意隧道）。
	waitForTunnelInSnapshot(t, c.host.mgr, nid, auid, 3*time.Second, "host snapshot has alice admin tunnel before DeleteTunnel", func(st NetworkStatus, tt protocol.Tunnel) bool {
		return tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == aliceID && st.TunnelOwnerRole(tt) == protocol.RoleAdmin
	})
	if _, err := c.host.mgr.DeleteTunnel(ctx, nid, auid); err != nil {
		t.Fatalf("host delete admin tunnel: %v", err)
	}
	waitStatus(t, alice.mgr, nid, 3*time.Second, "alice admin tunnel deleted", func(s NetworkStatus) bool {
		_, ok := s.FindTunnel(auid)
		return !ok
	})

	// 玩家配额动态重算：Bob 先升管理员建到 3 条，再降玩家 → 最旧 1 条 quota_disabled（enabled 保留、强制离线），
	// 最新 2 条免配额仍在线；删除 1 条后总数 ≤2 → 自动恢复配额与在线。
	c.setRole(t, bob, bobID, protocol.RoleAdmin)
	// 玩家配额按 (created_at DESC, service_id DESC) 排序；等待跨秒使 b1 严格早于后两条（避免同一秒内按 service_id 决胜）。
	time.Sleep(1100 * time.Millisecond)
	b3ext := freePort(t, "tcp")
	bst, err = bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP2", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: b3ext})
	if err != nil {
		t.Fatalf("bob(admin) create #2: %v", err)
	}
	b4ext := freePort(t, "tcp")
	bst, err = bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "BobTCP3", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: b4ext})
	if err != nil {
		t.Fatalf("bob(admin) create #3: %v", err)
	}
	own, _ = bob.mgr.OwnTunnels(nid)
	if len(own) != 3 {
		t.Fatalf("bob own tunnels after admin creates = %d, want 3", len(own))
	}
	// Bob 的 3 条均启用；降为玩家后：b1 最旧 → quota_disabled。
	c.setRole(t, bob, bobID, protocol.RolePlayer)
	b1t := waitTunnel(t, bob.mgr, nid, b1id, 4*time.Second, "oldest tunnel quota disabled", func(tt protocol.Tunnel) bool {
		return tt.QuotaDisabled && !tt.Online && tt.Enabled && tt.Lock == nil
	})
	if b1t.QuotaDisabled != true {
		t.Fatalf("oldest tunnel should be quota-disabled")
	}
	own, _ = bob.mgr.OwnTunnels(nid)
	quotaDisabledCount := 0
	onlineCount := 0
	for _, tt := range own {
		if tt.QuotaDisabled {
			quotaDisabledCount++
		}
		if tt.Online {
			onlineCount++
		}
	}
	if quotaDisabledCount != 1 || onlineCount != 2 {
		t.Fatalf("quota recompute after demotion: disabled=%d online=%d own=%d", quotaDisabledCount, onlineCount, len(own))
	}
	// 启用配额禁用隧道 → QUOTA_EXCEEDED；创建第 4 条（新身份为玩家时自有数=3 ≥2）→ QUOTA_EXCEEDED。
	if _, err := bob.mgr.SetTunnelEnabled(ctx, nid, b1id, true); ErrorCode(err) != protocol.CodeQuotaExceeded {
		t.Fatalf("enabling quota-disabled tunnel: code=%s, want QUOTA_EXCEEDED", ErrorCode(err))
	}
	if _, err := bob.mgr.CreateTunnel(ctx, nid, TunnelInput{Name: "Bob4th", Protocol: "tcp", LocalPort: bobLocal1, ExternalPort: freePort(t, "tcp")}); ErrorCode(err) != protocol.CodeQuotaExceeded {
		t.Fatalf("creating while over quota: code=%s, want QUOTA_EXCEEDED", ErrorCode(err))
	}
	// 删除最新一条（b4）：剩余 2 条 → b1 自动恢复配额与在线（enabled 保留 true、无锁）。
	var newest protocol.Tunnel
	for _, tt := range own {
		if tt.ServiceID != b1.ServiceID && tt.Name == "BobTCP3" {
			newest = tt
		}
	}
	if newest.ServiceID.IsZero() {
		t.Fatalf("cannot find newest bob tunnel")
	}
	if _, err := bob.mgr.DeleteTunnel(ctx, nid, newest.ServiceID.String()); err != nil {
		t.Fatalf("bob delete newest tunnel: %v", err)
	}
	waitTunnel(t, bob.mgr, nid, b1id, 4*time.Second, "quota restored after delete", func(tt protocol.Tunnel) bool {
		return !tt.QuotaDisabled && tt.Enabled && tt.Online
	})
	own, _ = bob.mgr.OwnTunnels(nid)
	if len(own) != 2 {
		t.Fatalf("bob own tunnels after delete = %d, want 2", len(own))
	}
	// 房主删除 Bob 的剩余隧道均允许；最终网络快照里 Bob 无隧道。
	for _, tt := range own {
		// 跨客户端同步（LN-R021-01）：own 来自 Bob 自己的快照；host 逐条删除前先等房主快照也包含该隧道
		// （所有者 Bob 当前为玩家），避免房主缓存尚未应用最新隧道列表时本地预检 TUNNEL_NOT_FOUND。
		waitForTunnelInSnapshot(t, c.host.mgr, nid, tt.ServiceID.String(), 4*time.Second, "host snapshot has bob tunnel before DeleteTunnel", func(st NetworkStatus, cur protocol.Tunnel) bool {
			return cur.OwnerType == protocol.OwnerTypeMember && cur.OwnerID.String() == bobID && st.TunnelOwnerRole(cur) == protocol.RolePlayer
		})
		if _, err := c.host.mgr.DeleteTunnel(ctx, nid, tt.ServiceID.String()); err != nil {
			t.Fatalf("host delete bob tunnel: %v", err)
		}
	}
	waitStatus(t, bob.mgr, nid, 3*time.Second, "bob tunnels all deleted", func(s NetworkStatus) bool {
		o := 0
		for _, tt := range s.Snapshot.Tunnels {
			if s.OwnsTunnel(tt) {
				o++
			}
		}
		return o == 0
	})
	if own, _ := bob.mgr.OwnTunnels(nid); len(own) != 0 {
		t.Fatalf("bob own registry should be empty: %d", len(own))
	}
}

func asErrCode(err error, code string) bool {
	return ErrorCode(err) == code
}
