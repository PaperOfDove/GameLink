package client

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestHostCorrectedKeyReconnectAfterUnauthorized 是 QA F1 的常规回归：
// 房主以错误建房密钥连接得到终态 UNAUTHORIZED 后，在同一服务器档案上更正为正确密钥：
//   - StartNetwork 在启动/重连前同步把运行态重置为连接中并清空旧终态（errCode/errMsg/errCause，
//     connected/online/hostOnline），不会把上一次的 UNAUTHORIZED 泄漏给 WaitReady/ConnectNetwork；
//   - ConnectNetwork 返回 nil 且网络在线；
//   - 已在线时会话保持幂等（再次 StartNetwork/WaitReady 不打断在线状态）。
func TestHostCorrectedKeyReconnectAfterUnauthorized(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	dir := filepath.Join(t.TempDir(), "host")
	m, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 1) 错误（格式合法）的建房密钥走完整 TOFU 流程并连接 → 终态 UNAUTHORIZED。
	wrongKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddHostServer(env.addr, wrongKey); err != nil {
		t.Fatalf("AddHostServer(wrong): %v", err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil || fp != env.fp {
		t.Fatalf("ProbeHostFingerprint: fp=%s err=%v", fp, err)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	np, err := m.CreateHostNetwork(env.addr, "F1-改密钥重连")
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	nid := np.NetworkID.String()

	firstErr := m.ConnectNetwork(ctx, nid)
	if ErrorCode(firstErr) != protocol.CodeUnauthorized || !IsTerminal(firstErr) {
		t.Fatalf("wrong host key: want terminal UNAUTHORIZED, got %v", firstErr)
	}
	if st := mustStatus(t, m, nid); st.State != StateError || st.ErrorCode != protocol.CodeUnauthorized || st.Connected || st.HostOnline {
		t.Fatalf("status after wrong key: %+v", st)
	}

	// 2) 更正建房密钥（同一服务器档案，不重建网络）。
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("AddHostServer(correct): %v", err)
	}
	// 3) StartNetwork 必须同步清除旧终态；返回后立即读取状态不得仍是 error/带旧错误码或旧错误链。
	if err := m.StartNetwork(nid); err != nil {
		t.Fatalf("StartNetwork after key fix: %v", err)
	}
	st := mustStatus(t, m, nid)
	if st.State == StateError || st.ErrorCode != "" || st.ErrorMessage != "" || st.Removed || st.NeedsInvite || st.RoomClosed {
		t.Fatalf("stale terminal state leaked immediately after StartNetwork: %+v", st)
	}
	// 白盒确认运行态里的旧错误链（errCause）也已被清空，而不只是状态字符串。
	m.mu.Lock()
	rt := m.runtime[np.NetworkID]
	var leakedCause error
	var rtState NetworkState
	if rt != nil {
		leakedCause = rt.errCause
		rtState = rt.state
	}
	m.mu.Unlock()
	if leakedCause != nil || rtState == StateError {
		t.Fatalf("runtime retains stale error after key fix: state=%s errCause=%v", rtState, leakedCause)
	}
	// WaitReady/ConnectNetwork 不应返回过期的 UNAUTHORIZED，而应等待并返回成功。
	if err := m.WaitReady(ctx, nid); err != nil {
		t.Fatalf("WaitReady after correcting host key returned stale error: %v", err)
	}
	st = mustStatus(t, m, nid)
	if st.State != StateOnline || !st.HostOnline || !st.Connected || st.ErrorCode != "" || st.ErrorMessage != "" {
		t.Fatalf("host not online after key fix: %+v", st)
	}

	// 4) 已在线时会话幂等：再次 StartNetwork / ConnectNetwork 不破坏在线状态。
	if err := m.StartNetwork(nid); err != nil {
		t.Fatalf("idempotent StartNetwork while online: %v", err)
	}
	if err := m.WaitReady(ctx, nid); err != nil {
		t.Fatalf("WaitReady after idempotent StartNetwork: %v", err)
	}
	if st := mustStatus(t, m, nid); st.State != StateOnline || !st.HostOnline || !st.Connected {
		t.Fatalf("online session disturbed by idempotent StartNetwork: %+v", st)
	}
	// 在线会话功能正常（服务登记 + 生成邀请码）。
	if _, err := m.SetService(nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: freeTCPPort(t)}); err != nil {
		t.Fatalf("SetService after recovery: %v", err)
	}
	if inv, err := m.GenerateInvite(nid, invite.TTL1Day); err != nil || inv.Code == "" {
		t.Fatalf("GenerateInvite after recovery: inv=%+v err=%v", inv, err)
	}

	// 5) 直接走 ConnectNetwork 的原始 F1 路径（再次错密钥 → 更正 → ConnectNetwork 必须返回 nil）。
	if err := m.StopNetwork(nid); err != nil {
		t.Fatalf("StopNetwork: %v", err)
	}
	wrong2, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddHostServer(env.addr, wrong2); err != nil {
		t.Fatalf("AddHostServer(wrong2): %v", err)
	}
	if err := m.ConnectNetwork(ctx, nid); ErrorCode(err) != protocol.CodeUnauthorized || !IsTerminal(err) {
		t.Fatalf("second wrong key: want terminal UNAUTHORIZED, got %v", err)
	}
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("AddHostServer(correct again): %v", err)
	}
	reconnectErr := m.ConnectNetwork(ctx, nid)
	if reconnectErr != nil {
		t.Fatalf("ConnectNetwork after correcting host key returned stale error %v", reconnectErr)
	}
	if st := mustStatus(t, m, nid); st.State != StateOnline || !st.HostOnline || !st.Connected {
		t.Fatalf("host not online after ConnectNetwork key fix: %+v", st)
	}
}

// rawHostPeer 用客户端内部的控制连接 API 扮演一个“只做指定步骤”的房主连接，
// 用于确定性复现无状态服务端重启后房主对账的中间窗口（ROOM_OPEN 已成功、INVITE_SET 尚未登记）。
type rawHostPeer struct {
	cc *controlConn
}

func dialRawHost(t *testing.T, env *testServerEnv) *rawHostPeer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cc, sh, err := dialControl(ctx, env.addr, env.fp, protocol.RoleHost, controlHandlers{})
	if err != nil {
		t.Fatalf("raw host dialControl: %v", err)
	}
	raw, err := protocol.ParseHostKey(env.hostKey)
	if err != nil {
		cc.closeQuietly("bad key")
		t.Fatal(err)
	}
	priv, _ := protocol.DeriveHostKeyPair(raw)
	actx, acancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, aerr := callData[protocol.HostAuthData](cc, actx, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(priv, sh.Nonce)})
	acancel()
	if aerr != nil {
		cc.closeQuietly("raw host auth failed")
		t.Fatalf("raw host HOST_AUTH: %v", aerr)
	}
	t.Cleanup(func() { cc.closeQuietly("raw host done") })
	return &rawHostPeer{cc: cc}
}

func (r *rawHostPeer) callOK(t *testing.T, reqType protocol.MessageType, req any, dst any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := r.cc.call(ctx, reqType, req)
	if err != nil {
		t.Fatalf("raw host call %s: %v", reqType, err)
	}
	if err := resp.DecodeData(dst); err != nil {
		t.Fatalf("raw host decode %s: %v", reqType, err)
	}
}

// f2Window 是无状态服务端重启后、房主仅完成 ROOM_OPEN 尚未登记邀请码的确定性窗口。
type f2Window struct {
	env      *testServerEnv
	host     *Manager
	member   *Manager
	np       config.NetworkProfile
	mp       config.NetworkProfile
	inv      InviteResult
	raw      *rawHostPeer
	logs     *eventLog
	echoPort int
	ext      int
	mnid     string
	nid      string
}

// openF2Window 搭建 F2 场景：纯内存服务端、房主+成员在线，随后房主下线、服务端停机并在同地址
// 以全新内存状态重启，rawHost 只发送 ROOM_OPEN（不登记邀请码），成员进入自动重连。
// grace 是成员 Manager 的 Options.InviteInvalidGrace。
func openF2Window(t *testing.T, grace time.Duration) *f2Window {
	t.Helper()
	env := newTestServer(t, false, nil) // state_file 为空：纯内存
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "F2无状态恢复")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	sp, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMemberWith(t, inv.Code, "F2成员", func(o *Options) { o.InviteInvalidGrace = grace })
	mnid := mp.NetworkID.String()
	logs := collectEvents(member)

	// 房主应用下线（本地保留服务器/建房密钥/邀请码档案）；成员保持在线并显示房主离线。
	if err := host.StopNetwork(nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 5*time.Second, "member sees host offline", func() bool {
		st, ok := member.Status(mnid)
		return ok && !st.HostOnline
	})
	// 无状态服务端停机并在同一地址以全新内存状态重启（房间/成员记录全部丢失）。
	if err := env.srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("server shutdown: %v", err)
	}
	restartServerAt(t, env)
	// 房主对账第 1 步：ROOM_OPEN 成功（房间重建，host_online=true），但邀请码尚未登记。
	raw := dialRawHost(t, env)
	var rd protocol.RoomData
	raw.callOK(t, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: np.NetworkID, Name: "F2无状态恢复"}, &rd)
	if rd.Room.Revision != 1 || !rd.Room.HostOnline || rd.Room.Invite == nil || rd.Room.Invite.Configured {
		t.Fatalf("unexpected room-only rebuilt state: %+v", rd.Room)
	}
	// 房主对账第 2 步：SERVICE_SET 重新登记服务（真实 reconcileNet 在 INVITE_SET 之前完成），
	// 此时邀请码仍未登记。成员恢复后将据此重新建立回环监听。
	var sd protocol.RoomData
	raw.callOK(t, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: np.NetworkID, Service: sp.ToService()}, &sd)
	if len(sd.Room.Services) != 1 || sd.Room.Services[0].ServiceID != sp.ServiceID || (sd.Room.Invite != nil && sd.Room.Invite.Configured) {
		t.Fatalf("unexpected room+service rebuilt state before invite: %+v", sd.Room)
	}
	return &f2Window{env: env, host: host, member: member, np: np, mp: mp, inv: inv, raw: raw, logs: logs, echoPort: echoPort, ext: ext, mnid: mnid, nid: nid}
}

// registerInvite 让 rawHost 用与邀请码内完全相同的 key_hash/expires_at 完成 INVITE_SET（房主对账最后一步）。
func (w *f2Window) registerInvite(t *testing.T) {
	t.Helper()
	decoded, err := invite.Decode(w.inv.Code)
	if err != nil {
		t.Fatalf("invite.Decode: %v", err)
	}
	var rd protocol.RoomData
	w.raw.callOK(t, protocol.TypeInviteSet, &protocol.InviteSetRequest{
		NetworkID: w.np.NetworkID,
		KeyHash:   decoded.InviteKey.Hash(),
		ExpiresAt: decoded.ExpiresAt,
	}, &rd)
	if rd.Room.Invite == nil || !rd.Room.Invite.Configured || rd.Room.Invite.ExpiresAt != decoded.ExpiresAt {
		t.Fatalf("INVITE_SET not applied: %+v", rd.Room.Invite)
	}
}

// TestStatelessRestartInviteInvalidBoundedRetryRecovers 是 QA F2 的常规回归（宽限内恢复）：
// 纯内存服务端重启后，房主只完成 ROOM_OPEN、尚未 INVITE_SET 时，已加入成员自动重连
// RESUME→MEMBER_NOT_FOUND→回退 JOIN 收到 INVITE_INVALID：
//   - 宽松限内视为可重试瞬态（StateReconnecting / ErrorCode=INVITE_INVALID / NeedsInvite=false），
//     不进入终态、不置 NeedsInvite、不停止重连；
//   - 期间首次导入的新设备仍立即得到终态 INVITE_INVALID（宽限不适用于首次加入）；
//   - 房主用同一邀请码完成 INVITE_SET 后，成员自动重连成功并在回环地址恢复监听与 TCP 中继。
func TestStatelessRestartInviteInvalidBoundedRetryRecovers(t *testing.T) {
	w := openF2Window(t, 4*time.Second)

	// 全新设备在窗口内首次导入同一邀请码：首次加入不享宽限，必须立即终态失败（房间存在但未配置邀请码）。
	fresh, err := NewManager(fastOptions(filepath.Join(t.TempDir(), "fresh")))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	fctx, fcancel := context.WithTimeout(context.Background(), 8*time.Second)
	start := time.Now()
	_, ferr := fresh.ImportInvite(fctx, w.inv.Code, ImportOptions{DeviceName: "窗口内新设备"})
	fcancel()
	if ErrorCode(ferr) != protocol.CodeInviteInvalid || !IsTerminal(ferr) {
		t.Fatalf("fresh ImportInvite during window: want immediate terminal INVITE_INVALID, got %v", ferr)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("fresh ImportInvite took %v; INVITE_INVALID must fail fast without grace", elapsed)
	}
	if len(fresh.Statuses()) != 0 {
		t.Fatalf("failed fresh import must not persist a network: %+v", fresh.Statuses())
	}

	// 成员自动重连落入窗口：出现“有界重试中的 INVITE_INVALID”瞬态，而非 StateError/NeedsInvite。
	waitFor(t, 10*time.Second, "member enters bounded retry transient (reconnecting + INVITE_INVALID)", func() bool {
		return w.logs.hasStatusState(w.mnid, protocol.CodeInviteInvalid, StateReconnecting)
	})
	// 瞬态事件必须带“自动重试”说明且未置 NeedsInvite（事件由收集 goroutine 异步写入，故查询事件日志）。
	foundSoft := false
	for _, ev := range w.logs.snapshotFor(w.mnid) {
		if ev.Status != nil && ev.Status.State == StateReconnecting && ev.Status.ErrorCode == protocol.CodeInviteInvalid &&
			!ev.Status.NeedsInvite && strings.Contains(ev.Status.ErrorMessage, "自动重试") {
			foundSoft = true
			break
		}
	}
	if !foundSoft {
		t.Fatal("missing transient INVITE_INVALID event (reconnecting, needs_invite=false, auto-retry message)")
	}
	// 宽限内任一时刻都不应进入终态/置失效标志；重试尝试进行中 ErrorCode 可能短暂为空（每轮重试前重置），
	// 因此只允许 "" 或 INVITE_INVALID，且状态必须仍是重连中。
	checkStillReconnecting := func(when string) NetworkStatus {
		t.Helper()
		st := mustStatus(t, w.member, w.mnid)
		if st.State == StateError || st.NeedsInvite || st.Removed || st.RoomClosed ||
			(st.ErrorCode != "" && st.ErrorCode != protocol.CodeInviteInvalid) ||
			(st.State != StateReconnecting && st.State != StateConnecting) {
			t.Fatalf("%s: member must stay in bounded reconnect during grace, got %+v", when, st)
		}
		return st
	}
	checkStillReconnecting("after transient observed")
	// 在邀请码仍未登记的窗口内再观察数百毫秒（覆盖多次退避重试）：不得进入 StateError/NeedsInvite。
	time.Sleep(500 * time.Millisecond)
	checkStillReconnecting("after several retries")
	if w.logs.hasState(w.mnid, StateError) {
		// 恢复测试宽限 4s，远大于窗口；若出现 StateError 说明宽限/终态判定有误。
		t.Fatalf("unexpected StateError event during grace window")
	}

	// 房主对账最后一步：用同一邀请码（同 key_hash/expires_at）登记 INVITE_SET。
	w.registerInvite(t)

	// 成员在宽限内自动恢复：新 member_id（服务端状态已丢失重建）、在线、监听就绪。
	oldMID := w.mp.MemberID
	waitFor(t, 6*time.Second, "member auto recovers after INVITE_SET", func() bool {
		st, ok := w.member.Status(w.mnid)
		return ok && st.State == StateOnline && st.HostOnline && st.Connected && !st.NeedsInvite && !st.Removed && !st.RoomClosed &&
			st.MemberID != "" && st.MemberID != oldMID.String() && len(st.Services) == 1 && st.Services[0].Listening && st.ErrorCode == ""
	})
	// 成员已在原 127.77.x.y:ext 重新建立回环监听：本地连接可被接受。
	// （本测试的 rawHost 只扮演对账消息序列，不实现中继；TCP/UDP 中继由其它集成测试覆盖。）
	c := dialLoopback(t, w.mp.LoopbackIP, w.ext)
	_ = c.Close()
}

// TestStatelessRestartInviteInvalidGraceExhaustedBecomesTerminal 验证有界性：
// 宽限耗尽、房主仍未登记邀请码时，才进入终态 INVITE_INVALID + NeedsInvite（沿用原中文提示）
// 并停止自动重连；此后房主再登记同一邀请码也不会自动恢复，需用户重新导入新邀请码。
func TestStatelessRestartInviteInvalidGraceExhaustedBecomesTerminal(t *testing.T) {
	w := openF2Window(t, 250*time.Millisecond)

	// 先确认宽限内确实经过可重试瞬态，随后在宽限耗尽后进入终态。
	waitFor(t, 10*time.Second, "member terminal INVITE_INVALID after grace exhausted", func() bool {
		st, ok := w.member.Status(w.mnid)
		return ok && st.State == StateError && st.ErrorCode == protocol.CodeInviteInvalid && st.NeedsInvite
	})
	if !w.logs.hasStatusState(w.mnid, protocol.CodeInviteInvalid, StateReconnecting) {
		t.Fatal("member should pass through bounded retry transient before terminal state")
	}
	terminal := mustStatus(t, w.member, w.mnid)
	if terminal.NeedsInvite && (terminal.Removed || terminal.RoomClosed) {
		t.Fatalf("wrong persistent flags after INVITE_INVALID terminal: %+v", terminal)
	}
	if !strings.Contains(terminal.ErrorMessage, "已被房主更换") || !strings.Contains(terminal.ErrorMessage, "新的邀请码") {
		t.Fatalf("terminal INVITE_INVALID message should keep original guidance: %q", terminal.ErrorMessage)
	}
	if terminal.Connected || terminal.HostOnline {
		t.Fatalf("terminal member must not appear connected: %+v", terminal)
	}
	// 等待终态事件被订阅者收集后记录事件基线（此前只应有重试/终态事件）。
	waitFor(t, 2*time.Second, "terminal INVITE_INVALID event collected", func() bool {
		return w.logs.hasStatusState(w.mnid, protocol.CodeInviteInvalid, StateError)
	})
	evBefore := w.logs.countForNid(w.mnid)
	// 终态后已停止自动重连：事件数量不再增长。
	time.Sleep(500 * time.Millisecond)
	if st := mustStatus(t, w.member, w.mnid); st.State != StateError || !st.NeedsInvite || st.ErrorCode != protocol.CodeInviteInvalid {
		t.Fatalf("terminal state not stable: %+v", st)
	}
	if evAfter := w.logs.countForNid(w.mnid); evAfter != evBefore {
		t.Fatalf("member kept reconnecting after grace exhaustion: events %d -> %d", evBefore, evAfter)
	}

	// 房主此后才完成同一邀请码的登记：终态成员不应自动恢复（宽限有界、已停止重连）。
	w.registerInvite(t)
	time.Sleep(700 * time.Millisecond)
	if st := mustStatus(t, w.member, w.mnid); st.State != StateError || !st.NeedsInvite || st.ErrorCode != protocol.CodeInviteInvalid {
		t.Fatalf("member recovered after terminal grace exhaustion; retry must be bounded: %+v", st)
	}
	// 终态之后（按该网络第 evBefore 个事件起）不得出现任何 online/重连状态事件。
	if w.logs.hasStateSince(w.mnid, StateOnline, evBefore) {
		t.Fatal("unexpected online event after terminal grace exhaustion")
	}
	if w.logs.hasReconnectSince(w.mnid, evBefore) {
		t.Fatal("member kept reconnecting after terminal grace exhaustion")
	}
	if n := w.logs.countForNid(w.mnid); n != evBefore {
		t.Fatalf("unexpected member events after terminal: %d -> %d", evBefore, n)
	}
	// 终态标志已持久化：再次 StartNetwork 被直接拒绝并保持 INVITE_INVALID 终态（只回显状态事件，不发起重连）。
	if err := w.member.StartNetwork(w.mnid); ErrorCode(err) != protocol.CodeInviteInvalid || !IsTerminal(err) {
		t.Fatalf("StartNetwork after NeedsInvite terminal: want terminal INVITE_INVALID, got %v", err)
	}
	if st := mustStatus(t, w.member, w.mnid); st.State != StateError || !st.NeedsInvite || st.ErrorCode != protocol.CodeInviteInvalid {
		t.Fatalf("StartNetwork on NeedsInvite-flagged network changed status: %+v", st)
	}
	time.Sleep(300 * time.Millisecond)
	if w.logs.hasReconnectSince(w.mnid, evBefore) {
		t.Fatal("StartNetwork on NeedsInvite-flagged network must not start reconnecting")
	}
	// 但邀请码本身确实有效（房主已重新登记）：全新设备可立即加入，说明终态仅因宽限耗尽而非邀请码失效。
	fresh, err := NewManager(fastOptions(filepath.Join(t.TempDir(), "fresh")))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	fctx, fcancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer fcancel()
	if _, err := fresh.ImportInvite(fctx, w.inv.Code, ImportOptions{DeviceName: "宽限后新设备"}); err != nil {
		t.Fatalf("fresh device should join with the re-registered invite: %v", err)
	}
}

// TestInviteInvalidGraceOptionSemantics 白盒确认 Options.InviteInvalidGrace 的默认值/负值语义。
func TestInviteInvalidGraceOptionSemantics(t *testing.T) {
	if o := (Options{}).withDefaults(); o.InviteInvalidGrace != 15*time.Second {
		t.Fatalf("default InviteInvalidGrace = %v, want 15s", o.InviteInvalidGrace)
	}
	if o := (Options{InviteInvalidGrace: 250 * time.Millisecond}).withDefaults(); o.InviteInvalidGrace != 250*time.Millisecond {
		t.Fatalf("explicit InviteInvalidGrace overridden: %v", o.InviteInvalidGrace)
	}
	if o := (Options{InviteInvalidGrace: -1}).withDefaults(); o.InviteInvalidGrace >= 0 {
		t.Fatalf("negative InviteInvalidGrace should disable grace, got %v", o.InviteInvalidGrace)
	}
}
