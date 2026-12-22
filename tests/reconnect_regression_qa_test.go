package tests

// 本文件是 QA 独立审查中发现缺陷 F1/F2（均由 t11 client-qa-fixes 修复）的常规回归测试：
//   - F1（TestFindingF1_*）：房主用错误建房密钥连接失败后更正密钥，再次 ConnectNetwork 必须立即成功并 online，
//     而不是返回上一次失败残留的过期 UNAUTHORIZED；
//   - F2（TestFindingF2_*）：无状态（--no-state）服务端重启后，房主对账窗口（ROOM_OPEN+服务已登记、INVITE_SET 尚未发出）
//     内成员自动重连遇到 INVITE_INVALID 时，在 Options.InviteInvalidGrace 内按瞬态重试；房主登记同一邀请码后
//     自动恢复 online 并可中继；首次导入/首次加入的 INVITE_INVALID 仍立即终态；
//   - F2b（TestFindingF2b_*）：宽限耗尽仍无邀请码时进入终态 StateError+NeedsInvite 并停止重连，显式重导后可恢复。
//
// 运行：pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run TestFinding -count=1 -v

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestFindingF1_HostConnectAfterFixingKeySucceeds 回归 F1：
// 房主用错误建房密钥连接失败（终态 UNAUTHORIZED）后，在设置中更正为正确密钥并再次
// ConnectNetwork：应立即返回成功并进入 online（不得返回上一次失败残留的过期 UNAUTHORIZED）。
func TestFindingF1_HostConnectAfterFixingKeySucceeds(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	m := newHostManager(t)
	ctx := ctxQA(t, 20*time.Second)

	// 1) 先用错误（格式合法）的建房密钥走完整 TOFU 流程并连接。
	wrongKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddHostServer(env.addr, wrongKey); err != nil {
		t.Fatalf("AddHostServer(wrong): %v", err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	np, err := m.CreateHostNetwork(env.addr, "key-fix-net")
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	nid := np.NetworkID.String()
	if err := m.ConnectNetwork(ctx, nid); err == nil {
		t.Fatal("connected with wrong host key")
	} else {
		t.Logf("F1 step1: wrong key rejected as expected: %v", err)
	}

	// 2) 更正为真实建房密钥。
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("AddHostServer(correct): %v", err)
	}

	// 3) 重新连接：期望成功返回并进入 online。
	reconnectErr := m.ConnectNetwork(ctx, nid)
	st := mustStatus(t, m, nid)
	t.Logf("F1 step3: ConnectNetwork err=%v; status state=%s code=%s online=%v connected=%v", reconnectErr, st.State, st.ErrorCode, st.HostOnline, st.Connected)
	if reconnectErr != nil {
		t.Fatalf("F1 NOT FIXED: ConnectNetwork after correcting host key returned stale error %v (background status: state=%s code=%s)", reconnectErr, st.State, st.ErrorCode)
	}
	onlineSt := waitOnline(t, m, nid, 5*time.Second)
	if !onlineSt.HostOnline || onlineSt.ErrorCode != "" {
		t.Fatalf("host not cleanly online after key fix: %+v", onlineSt)
	}
	// 房间确实已在服务端建立（用原始房主连接查询同一 network_id 的快照）。
	rawHost := env.dialRaw(t)
	rawHost.hostLogin(env)
	nidParsed, perr := protocol.ParseNetworkID(nid)
	if perr != nil {
		t.Fatal(perr)
	}
	rd := callOK[protocol.RoomData](t, rawHost, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nidParsed, Name: ""})
	if rd.Room.Name != "key-fix-net" {
		t.Fatalf("room not created by fixed-key host: %+v", rd.Room)
	}
}

// TestFindingF2_StatelessRestartReconnectRecoversWithinGrace 回归 F2（主场景）：
// 服务端以纯内存模式（state_file 为空 / --no-state）重启后，房主重连对账存在
// ROOM_OPEN 已完成、INVITE_SET 尚未发出的瞬时窗口。已加入成员在此窗口内自动重连：
//   - MEMBER_RESUME → MEMBER_NOT_FOUND → 回退 MEMBER_JOIN → 服务端返回 INVITE_INVALID。
//
// 修复后的期望：该 INVITE_INVALID 在有限宽限内是可重试瞬态（StateReconnecting、NeedsInvite=false），
// 房主随后用同一把邀请密钥完成 INVITE_SET 后，成员自动恢复 online 并可正常中继。
func TestFindingF2_StatelessRestartReconnectRecoversWithinGrace(t *testing.T) {
	env := newRelayEnv(t, relayOptions{fixed: true, noState: true})
	echo := startTCPTaggedEcho(t, "F2")
	host := newHost(t, env, "f2-net")
	extPort := freeTCPPortOn(t, "127.77.0.1")
	sp := host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: extPort})
	inv := host.invite(0) // 长期有效
	member := newMember(t, inv.Code, "f2-member")
	waitListening(t, member.m, member.nid, "tcp", extPort, 5*time.Second)

	// 先验证正常转发。
	{
		c, err := dialTCP(t, memberTCPAddr(t, member.net, extPort), 3*time.Second)
		if err != nil {
			t.Fatalf("dial member loopback: %v", err)
		}
		if banner := readLine(t, c, 3*time.Second); banner != "F2" {
			t.Fatalf("banner = %q", banner)
		}
		if got := tcpEchoRoundTrip(t, c, []byte("before-restart"), 5*time.Second); string(got) != "before-restart" {
			t.Fatalf("echo before restart = %q", got)
		}
		_ = c.Close()
	}

	// 房主应用离线（保留房主密钥/邀请码档案），随后无状态重启服务端。
	if err := host.m.StopNetwork(host.nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 5*time.Second, "member sees host offline", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && !st.HostOnline
	})
	env.restart()

	// 原始房主连接立刻认证并只执行 ROOM_OPEN，模拟真实房主对账中 ROOM_OPEN 与 INVITE_SET
	// 之间的瞬时状态（见 client/host.go reconcileNet 的步骤 1 与步骤 4）。
	rawHost := env.dialRaw(t)
	rawHost.hostLogin(env)
	nidParsed, err := protocol.ParseNetworkID(member.nid)
	if err != nil {
		t.Fatal(err)
	}
	sidParsed, err := protocol.ParseServiceID(sp.ServiceID.String())
	if err != nil {
		t.Fatal(err)
	}
	rd := callOK[protocol.RoomData](t, rawHost, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nidParsed, Name: "f2-net"})
	if rd.Room.Revision != 1 || rd.Room.HostOnline != true {
		t.Fatalf("unexpected rebuilt room: %+v", rd.Room)
	}
	// 真实房主对账顺序：ROOM_OPEN → SERVICE_SET（全部本地服务）→ … → INVITE_SET。
	// 这里同样先登记服务，只留下“邀请码尚未重新登记”的窗口。
	callOK[protocol.RoomData](t, rawHost, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nidParsed, Service: sp.ToService()})
	t.Logf("F2 step1: server restarted (stateless); raw host re-opened room %s + services, WITHOUT invite yet", member.nid[:8])

	// 成员自动重连应落入该窗口，并进入“宽限内可重试瞬态”而不是终态。
	var soft client.NetworkStatus
	hit := eventually(8*time.Second, func() bool {
		st, ok := member.m.Status(member.nid)
		if !ok {
			return false
		}
		soft = st
		return st.State == client.StateReconnecting && st.ErrorCode == protocol.CodeInviteInvalid && !st.NeedsInvite && !st.Removed && !st.Connected
	})
	if !hit {
		t.Fatalf("F2 NOT FIXED or window not hit: want transient StateReconnecting/INVITE_INVALID with NeedsInvite=false; member status = state=%s code=%s needsInvite=%v removed=%v msg=%q", soft.State, soft.ErrorCode, soft.NeedsInvite, soft.Removed, soft.ErrorMessage)
	}
	t.Logf("F2 step2: member hit intermediate state -> transient state=%s code=%s needsInvite=%v removed=%v msg=%q", soft.State, soft.ErrorCode, soft.NeedsInvite, soft.Removed, soft.ErrorMessage)

	// 房主完成对账的最后一步：用同一把邀请密钥、同一到期时间登记 INVITE_SET。
	decoded, err := invite.Decode(inv.Code)
	if err != nil {
		t.Fatal(err)
	}
	callOK[protocol.RoomData](t, rawHost, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nidParsed, KeyHash: decoded.InviteKey.Hash(), ExpiresAt: decoded.ExpiresAt})
	t.Logf("F2 step3: raw host registered the SAME invite (hash/expiry unchanged); invite was never actually rotated")

	// 成员应在宽限内自动恢复在线（连接 + 房主在线 + 未标记失效）。
	waitFor(t, 8*time.Second, "member auto-recovers online after host registers the same invite", func() bool {
		st, ok := member.m.Status(member.nid)
		return ok && st.State == client.StateOnline && st.Connected && st.HostOnline && !st.NeedsInvite && !st.Removed
	})
	stAfter := waitListening(t, member.m, member.nid, "tcp", extPort, 6*time.Second)
	if stAfter.ListenAddress != net.JoinHostPort(member.net.LoopbackIP, itoa(extPort)) {
		t.Fatalf("listen address after recovery = %q", stAfter.ListenAddress)
	}
	t.Logf("F2 step4: member recovered automatically -> state=online host_online=true needsInvite=false")

	// 数据面复核：成员回环 → 中继 →（替身房主 rawHost）→ 回程，证明恢复后中继真实可用。
	{
		c, derr := dialTCP(t, memberTCPAddr(t, member.net, extPort), 3*time.Second)
		if derr != nil {
			t.Fatalf("dial member loopback after recovery: %v", derr)
		}
		defer c.Close()
		msg := []byte("recovered-ping")
		if _, werr := c.Write(msg); werr != nil {
			t.Fatalf("write recovered-ping: %v", werr)
		}
		hs, hello := rawHost.acceptHostStream(4 * time.Second)
		if hello.NetworkID != nidParsed || hello.ServiceID != sidParsed || hello.Protocol != protocol.ProtocolTCP {
			t.Fatalf("relay STREAM_HELLO after recovery = %+v", hello)
		}
		got := make([]byte, len(msg))
		_ = hs.SetReadDeadline(time.Now().Add(4 * time.Second))
		if _, rerr := hs.Read(got); rerr != nil {
			t.Fatalf("raw host read relayed bytes: %v", rerr)
		}
		if string(got) != string(msg) {
			t.Fatalf("relayed bytes = %q, want %q", got, msg)
		}
		if _, werr := hs.Write([]byte("recovered-pong")); werr != nil {
			t.Fatalf("raw host write reply: %v", werr)
		}
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		reply := make([]byte, len("recovered-pong"))
		if _, rerr := c.Read(reply); rerr != nil {
			t.Fatalf("member read relay reply: %v", rerr)
		}
		if string(reply) != "recovered-pong" {
			t.Fatalf("relay reply = %q", reply)
		}
		_ = hs.Close()
	}
}

// TestFindingF2b_InviteInvalidGraceIsBounded 回归 F2（有界性）：
// 若房主始终未重新登记邀请码，自动恢复路径上的 INVITE_INVALID 只能在有限宽限
// （Options.InviteInvalidGrace）内重试；宽限耗尽后必须进入终态 StateError + NeedsInvite=true
// 并停止自动重连，文案恢复为“邀请码无效或已被房主更换，请向房主索取新的邀请码”。
func TestFindingF2b_InviteInvalidGraceIsBounded(t *testing.T) {
	env := newRelayEnv(t, relayOptions{fixed: true, noState: true})
	echo := startTCPTaggedEcho(t, "F2B")
	host := newHost(t, env, "f2b-net")
	extPort := freeTCPPortOn(t, "127.77.0.1")
	sp := host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: extPort})
	inv := host.invite(0)

	// 成员 Manager 使用较短的宽限期（250ms）以便快速验证“有界”。
	opts := qaClientOptions(filepath.Join(t.TempDir(), "member-grace"))
	opts.InviteInvalidGrace = 250 * time.Millisecond
	m, err := client.NewManager(opts)
	if err != nil {
		t.Fatalf("NewManager(member grace): %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	np := importMember(t, m, inv.Code, "f2b-member")
	nid := np.NetworkID.String()
	waitListening(t, m, nid, "tcp", extPort, 5*time.Second)

	// 房主应用离线 + 服务端无状态重启；房主只重开房间，不登记邀请码。
	if err := host.m.StopNetwork(host.nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 5*time.Second, "member sees host offline", func() bool {
		st, ok := m.Status(nid)
		return ok && !st.HostOnline
	})
	env.restart()
	rawHost := env.dialRaw(t)
	rawHost.hostLogin(env)
	nidParsed, perr := protocol.ParseNetworkID(nid)
	if perr != nil {
		t.Fatal(perr)
	}
	callOK[protocol.RoomData](t, rawHost, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nidParsed, Name: "f2b-net"})
	// 与真实房主对账一致：服务先登记，仅邀请码尚未重新登记。
	callOK[protocol.RoomData](t, rawHost, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nidParsed, Service: sp.ToService()})

	// 宽限内允许短暂重试；最终（宽限耗尽）必须落入终态 NeedsInvite。
	start := time.Now()
	var terminal client.NetworkStatus
	hit := eventually(8*time.Second, func() bool {
		st, ok := m.Status(nid)
		if !ok {
			return false
		}
		terminal = st
		return st.State == client.StateError && st.NeedsInvite && st.ErrorCode == protocol.CodeInviteInvalid && !st.Removed && !st.Connected
	})
	if !hit {
		t.Fatalf("F2b NOT FIXED: with 250ms grace and no invite re-registration, member never reached terminal NeedsInvite; status = state=%s code=%s needsInvite=%v msg=%q", terminal.State, terminal.ErrorCode, terminal.NeedsInvite, terminal.ErrorMessage)
	}
	t.Logf("F2b step1: after bounded grace (%v), member entered terminal state=%s code=%s needsInvite=%v msg=%q", time.Since(start).Round(time.Millisecond), terminal.State, terminal.ErrorCode, terminal.NeedsInvite, terminal.ErrorMessage)
	if !strings.Contains(terminal.ErrorMessage, "已被房主更换") || !strings.Contains(terminal.ErrorMessage, "新的邀请码") {
		t.Fatalf("terminal message not the documented final wording: %q", terminal.ErrorMessage)
	}
	// 终态之前的宽限期应已经过（避免“实际上没有走宽限、直接终态”的假修复）。
	if time.Since(start) < 200*time.Millisecond {
		t.Fatalf("terminal state reached after only %v; grace period was not honored", time.Since(start))
	}

	// 房主此时才登记同一邀请码：宽限已耗尽的成员不应再自动恢复（已停止重连）。
	decoded, derr := invite.Decode(inv.Code)
	if derr != nil {
		t.Fatal(derr)
	}
	callOK[protocol.RoomData](t, rawHost, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nidParsed, KeyHash: decoded.InviteKey.Hash(), ExpiresAt: decoded.ExpiresAt})
	t.Logf("F2b step2: raw host registered the same invite after grace had expired")
	time.Sleep(1500 * time.Millisecond)
	after, _ := m.Status(nid)
	if after.State != client.StateError || !after.NeedsInvite || after.ErrorCode != protocol.CodeInviteInvalid {
		t.Fatalf("F2b: terminal state changed after grace expired (should stay terminal until user re-imports): state=%s code=%s needsInvite=%v", after.State, after.ErrorCode, after.NeedsInvite)
	}
	if after.ErrorCode == "" || after.ErrorMessage == "" {
		t.Fatalf("terminal status lost error details: %+v", after)
	}
	// 用户重新导入同一张邀请码（现在房间/邀请码已恢复有效）应可正常加入。
	np2 := importMember(t, m, inv.Code, "f2b-member")
	if np2.NetworkID.String() != nid {
		t.Fatalf("re-import network mismatch")
	}
	waitFor(t, 8*time.Second, "member online after explicit re-import", func() bool {
		st, ok := m.Status(nid)
		return ok && st.State == client.StateOnline && st.Connected && !st.NeedsInvite && !st.Removed
	})
	waitListening(t, m, nid, "tcp", extPort, 6*time.Second)
}
