package client

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是 LN-002 的确定性回归测试（真实进程内 server v2 + 真实 client.Manager 会话）：
//   - 修复前 serveMemberConn 先 onNetworkOnline 唤醒 WaitReady、再 INVITE_LIST 并在响应后应用；
//     一次性 CLI 在同步完成前读取 Status().Invites 得到空/过期列表。
//   - 修复后初始 INVITE_LIST 在 onNetworkOnline 之前同步并应用；角色变化时主动重拉；
//     Status().Invites 读取时按当前角色过滤；RefreshNetwork/CLI invite list 同步刷新；
//     同一连接上的 CONN INVITE_LIST 响应不会覆盖期间已分发的新 EVENT_INVITE_STATE。

func summarizeInvites(recs []protocol.InviteRecord) []string {
	out := make([]string, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.InviterType+":"+shortID(r.InviterID.String())+":"+shortID(r.InviteID.String())+":"+r.Status+"/"+r.InvalidReason)
	}
	return out
}

// newLN002Cluster 建网并放宽测试服务端的按 IP 加入/连接速率窗口：本文件的回归刻意在数秒内反复模拟
// “一次性 CLI 重连（MEMBER_RESUME）”，默认 JoinAttemptsPerMinutePerIP=20 会先触发限流，掩盖被测时序。
// 放宽仅针对测试服务器夹具，不改变产品默认限流，也不弱化任何邀请同步/可见范围断言。
func newLN002Cluster(t *testing.T, name string) *cluster {
	t.Helper()
	env := newTestServer(t, func(cfg *config.ServerConfig) {
		cfg.RateLimits.JoinAttemptsPerMinutePerIP = 2000
		cfg.RateLimits.ConnectionAttemptsPerSecondPerIP = 500
	})
	host := newTestClient(t, env, newFP("test/host-"+name), "HostPC-Test")
	host.setupHost()
	hst := host.createHostNetwork("测试网络")
	return &cluster{env: env, host: host, nid: hst.NetworkID, hst: hst}
}

// requireInviteRecord 断言 recs 中存在 inviteID 且状态/失效原因精确匹配（存在返回 true）。
func requireInviteRecord(t *testing.T, recs []protocol.InviteRecord, inviteID, status, reason string) bool {
	t.Helper()
	for _, r := range recs {
		if r.InviteID.String() == inviteID {
			if r.Status != status || r.InvalidReason != reason {
				t.Errorf("invite %s status/reason = %s/%q, want %s/%q (all=%v)", shortID(inviteID), r.Status, r.InvalidReason, status, reason, summarizeInvites(recs))
				return true
			}
			return true
		}
	}
	t.Errorf("invite %s (%s/%s) missing from visible list: %v", shortID(inviteID), status, reason, summarizeInvites(recs))
	return false
}

// assertOnlyOwnInvites 断言 recs 全部由 actorMID 创建（member 记录），且不含房主记录。
func assertOnlyOwnInvites(t *testing.T, recs []protocol.InviteRecord, actorMID string) {
	t.Helper()
	for _, r := range recs {
		if r.InviterType != protocol.OwnerTypeMember || r.InviterID.String() != actorMID {
			t.Fatalf("saw non-own invite record: %s (all=%v)", summarizeInvites([]protocol.InviteRecord{r}), summarizeInvites(recs))
		}
	}
}

// inviteRespGate 是 beforeInviteListResponse 测试钩子：arm 后下一次成功的 INVITE_LIST 响应会在
// “响应已收到、尚未应用”处阻塞，直到 release（或 ctx 取消）。用于确定性复现同步时序。
type inviteRespGate struct {
	mu      sync.Mutex
	armed   bool
	entered chan struct{}
	release chan struct{}
}

func newInviteRespGate() *inviteRespGate { return &inviteRespGate{} }

func (g *inviteRespGate) arm() (entered <-chan struct{}, release chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.armed = true
	g.entered = make(chan struct{})
	g.release = make(chan struct{})
	return g.entered, g.release
}

func (g *inviteRespGate) hook(ctx context.Context, _ protocol.NetworkID) error {
	g.mu.Lock()
	if !g.armed {
		g.mu.Unlock()
		return nil
	}
	g.armed = false
	entered, release := g.entered, g.release
	g.mu.Unlock()
	close(entered)
	select {
	case <-release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// inviteRespScript 是可按序注入 INVITE_LIST 响应错误的测试钩子（调用发生在成功响应之后、应用之前）。
// 错误码为空表示本次不注入错误；alwaysFail 非空时每次调用都注入该错误（用于验证持续失败不进入 online）。
type inviteRespScript struct {
	mu         sync.Mutex
	calls      atomic.Int64
	next       []string
	alwaysFail string
}

func (s *inviteRespScript) queue(codes ...string) {
	s.mu.Lock()
	s.next = append(s.next, codes...)
	s.mu.Unlock()
}

func (s *inviteRespScript) setAlwaysFail(code string) {
	s.mu.Lock()
	s.alwaysFail = code
	s.mu.Unlock()
}

func (s *inviteRespScript) callCount() int64 { return s.calls.Load() }

func (s *inviteRespScript) hook(_ context.Context, _ protocol.NetworkID) error {
	s.calls.Add(1)
	s.mu.Lock()
	code := s.alwaysFail
	if code == "" && len(s.next) > 0 {
		code = s.next[0]
		s.next = s.next[1:]
	}
	s.mu.Unlock()
	if code == "" {
		return nil
	}
	return &protocol.APIError{Code: code, Message: "injected by LN-002 test hook"}
}

// connectGated 以“一次性 CLI”等价路径（StartNetwork + WaitReady）连接被测试客户端，等待其初始
// INVITE_LIST 响应在钩子处被拦截，断言此时仍未 online，然后放行并返回 Connect 结果与放行后立即读取的状态。
func connectGated(t *testing.T, c *testClient, nid string, gate *inviteRespGate) (NetworkStatus, NetworkStatus) {
	t.Helper()
	entered, release := gate.arm()
	ready := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := c.mgr.StartNetwork(nid); err != nil {
			ready <- err
			return
		}
		ready <- c.mgr.WaitReady(ctx, nid)
	}()
	select {
	case <-entered:
	case err := <-ready:
		t.Fatalf("WaitReady returned (err=%v) before the gated initial INVITE_LIST response was intercepted (LN-002 regression)", err)
	case <-time.After(8 * time.Second):
		t.Fatalf("initial INVITE_LIST response was not intercepted within timeout (INVITE_LIST not requested?)")
	}
	// 关键断言：初始 INVITE_LIST 已收到但尚未应用时，网络必须尚未置为 online/Connected（WaitReady 仍在等待）。
	pending, ok := c.mgr.Status(nid)
	if !ok {
		t.Fatalf("status missing while gated")
	}
	if pending.State == StateOnline || pending.Connected {
		t.Fatalf("network became online while initial INVITE_LIST response was received but NOT yet applied: state=%s connected=%v invites=%v", pending.State, pending.Connected, summarizeInvites(pending.Invites))
	}
	select {
	case err := <-ready:
		t.Fatalf("WaitReady returned (err=%v) while initial INVITE_LIST response was still unapplied (LN-002 regression); state=%s", err, pending.State)
	default:
	}
	// 放行：同步应立即应用并唤醒 WaitReady。
	close(release)
	select {
	case err := <-ready:
		if err != nil {
			t.Fatalf("WaitReady after releasing INVITE_LIST gate: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("WaitReady did not return after initial INVITE_LIST response was released")
	}
	// 立即读取（不轮询、不 sleep）：WaitReady 返回即 Status().Invites 必须已就绪。
	st, ok := c.mgr.Status(nid)
	if !ok {
		t.Fatalf("status missing after WaitReady")
	}
	return pending, st
}

// TestLN002MemberInitialInviteListBeforeReady 确定性复现复测报告场景（无需碰运气/不加 sleep）：
//
//	建网 → 导入为访客 → 提升管理员 → 管理员生成 7d 码 A、替换为 1d 码 B →
//	模拟一次性 CLI（重新打开 Manager，StartNetwork + WaitReady），门闩卡住初始 INVITE_LIST 响应：
//	  修复前：onNetworkOnline 已先唤醒 WaitReady，网络已 online 而邀请未应用 → 断言失败；
//	  修复后：WaitReady 等待；放行后立即 Status().Invites 恰为 A(replaced)+B(active)，CurrentInvite=B；
//	随后降为玩家（服务端使 B invalid/role_changed）→ 再次一次性连接并门闩：立即读到自己的全部历史
//	A(replaced)+B(invalid/role_changed)，无房主/他人记录，且玩家不能分享已失效的旧码。
func TestLN002MemberInitialInviteListBeforeReady(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := newLN002Cluster(t, "ln002-initial")
	alice, ast := c.join(t, "AlicePC", newFP("test/ln002-alice"))
	aliceID := ast.MyMemberID
	if ast.MyRole != protocol.RoleGuest || ast.State != StateOnline || !ast.Connected {
		t.Fatalf("alice initial state wrong: role=%v state=%s connected=%v", ast.MyRole, ast.State, ast.Connected)
	}
	// 访客初始（唯一一次同步后的）可见邀请：无自己的记录；房主/他人记录不可见。
	if len(ast.Invites) != 0 {
		t.Fatalf("guest initial Invites = %v, want empty", summarizeInvites(ast.Invites))
	}

	// 提升为管理员并生成/替换自己的邀请码：A(7d) 被 B(1d) 替换。
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	invA, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds)
	if err != nil {
		t.Fatalf("admin GenerateInvite A: %v", err)
	}
	invB, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("admin GenerateInvite B: %v", err)
	}
	stNow := waitStatus(t, alice.mgr, c.nid, 3*time.Second, "admin sees own A replaced + B active", func(s NetworkStatus) bool {
		for _, r := range s.Invites {
			if r.InviteID.String() == invB.InviteID && r.Status == protocol.InviteStatusActive {
				return true
			}
		}
		return false
	})
	requireInviteRecord(t, stNow.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, stNow.Invites, invB.InviteID, protocol.InviteStatusActive, "")
	if len(stNow.Invites) != 2 {
		t.Fatalf("admin should see exactly own 2 records, got %v", summarizeInvites(stNow.Invites))
	}
	assertOnlyOwnInvites(t, stNow.Invites, aliceID)

	// ---- 一次性 CLI 复现 #1：管理员重连后 WaitReady 返回即读 Status().Invites ----
	gate := newInviteRespGate()
	alice.hooks = &testHooks{beforeInviteListResponse: gate.hook}
	alice.reopen()
	pending, st := connectGated(t, alice, c.nid, gate)
	if len(pending.Invites) != 0 {
		t.Fatalf("fresh one-shot manager must not have invites before sync: %v", summarizeInvites(pending.Invites))
	}
	if st.State != StateOnline || !st.Connected || st.MyRole != protocol.RoleAdmin {
		t.Fatalf("after WaitReady state wrong: state=%s connected=%v role=%v", st.State, st.Connected, st.MyRole)
	}
	if len(st.Invites) != 2 {
		t.Fatalf("immediate Status().Invites after WaitReady = %v, want A(replaced)+B(active)", summarizeInvites(st.Invites))
	}
	requireInviteRecord(t, st.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, st.Invites, invB.InviteID, protocol.InviteStatusActive, "")
	assertOnlyOwnInvites(t, st.Invites, aliceID)
	// Invites()/CurrentInvite 与 Status 一致：一次性 CLI `invite list`/`invite show` 立即可用。
	invList, ok := alice.mgr.Invites(c.nid)
	if !ok || len(invList) != 2 {
		t.Fatalf("Manager.Invites after WaitReady = %v (ok=%v), want 2", summarizeInvites(invList), ok)
	}
	cur, ok := alice.mgr.CurrentInvite(c.nid)
	if !ok || cur.InviteID != invB.InviteID || cur.Code != invB.Code {
		t.Fatalf("CurrentInvite after WaitReady wrong: ok=%v id=%s", ok, shortID(cur.InviteID))
	}

	// ---- 降权为玩家：服务端使 B invalid/role_changed；历史仍对本人可见 ----
	c.setRole(t, alice, aliceID, protocol.RolePlayer)
	demoted := waitStatus(t, alice.mgr, c.nid, 4*time.Second, "demoted player retains own full history (A replaced, B invalid/role_changed)", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && len(s.Invites) == 2 &&
			hasInviteStatus(s.Invites, invB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	})
	requireInviteRecord(t, demoted.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, demoted.Invites, invB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	assertOnlyOwnInvites(t, demoted.Invites, aliceID)

	// ---- 一次性 CLI 复现 #2：降为玩家后再次重连，WaitReady 返回即读 Status().Invites ----
	gate2 := newInviteRespGate()
	alice.hooks = &testHooks{beforeInviteListResponse: gate2.hook}
	alice.reopen()
	pending2, st2 := connectGated(t, alice, c.nid, gate2)
	if len(pending2.Invites) != 0 {
		t.Fatalf("fresh one-shot manager (player) must not have invites before sync: %v", summarizeInvites(pending2.Invites))
	}
	if st2.State != StateOnline || !st2.Connected || st2.MyRole != protocol.RolePlayer {
		t.Fatalf("after WaitReady (player) state wrong: state=%s connected=%v role=%v", st2.State, st2.Connected, st2.MyRole)
	}
	if len(st2.Invites) != 2 {
		t.Fatalf("immediate Status().Invites (player) after WaitReady = %v, want own A(replaced)+B(invalid/role_changed)", summarizeInvites(st2.Invites))
	}
	requireInviteRecord(t, st2.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, st2.Invites, invB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	assertOnlyOwnInvites(t, st2.Invites, aliceID)
	if cur, ok := alice.mgr.CurrentInvite(c.nid); ok {
		t.Fatalf("demoted player must not have shareable old admin invite, got %s", cur.InviteID)
	}
}

func hasInviteStatus(recs []protocol.InviteRecord, inviteID, status, reason string) bool {
	for _, r := range recs {
		if r.InviteID.String() == inviteID && r.Status == status && r.InvalidReason == reason {
			return true
		}
	}
	return false
}

// TestLN002KickDuringInitialInviteSync 验证初始邀请同步被卡住期间成员被踢出：
// 事件回调仍能正常分发（同步等待响应期间不持锁、不阻塞读循环），被踢终态立即生效并解除等待，
// ConnectNetwork 返回终态 KICKED（不是挂死/误判为可重试而重新进入在线），本地身份作废、不再重连。
func TestLN002KickDuringInitialInviteSync(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := newLN002Cluster(t, "ln002-kick")
	bob, bst := c.join(t, "BobPC", newFP("test/ln002-kick-bob"))
	bobID := bst.MyMemberID

	gate := newInviteRespGate()
	bob.hooks = &testHooks{beforeInviteListResponse: gate.hook}
	bob.reopen()
	entered, release := gate.arm()
	defer close(release)
	ready := make(chan error, 1)
	go func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer rcancel()
		ready <- bob.mgr.ConnectNetwork(rctx, c.nid)
	}()
	select {
	case <-entered:
	case err := <-ready:
		t.Fatalf("ConnectNetwork returned early (err=%v) before gated initial INVITE_LIST", err)
	case <-time.After(8 * time.Second):
		t.Fatal("initial INVITE_LIST response was not intercepted")
	}
	if st, _ := bob.mgr.Status(c.nid); st.State == StateOnline || st.Connected {
		t.Fatalf("bob became online before initial invite sync completed")
	}
	// 房主在 bob 的初始邀请同步被门闩卡住期间踢出 bob：服务端先发 EVENT_KICKED 再关闭连接。
	if _, kerr := c.host.mgr.KickMember(ctx, c.nid, bobID); kerr != nil {
		t.Fatalf("host KickMember during bob's gated initial sync: %v", kerr)
	}
	select {
	case err := <-ready:
		if ErrorCode(err) != ErrCodeKicked {
			t.Fatalf("ConnectNetwork after kick during initial sync: err=%v code=%s, want KICKED", err, ErrorCode(err))
		}
	case <-time.After(8 * time.Second):
		t.Fatal("ConnectNetwork hung after member was kicked during gated initial sync")
	}
	st, ok := bob.mgr.Status(c.nid)
	if !ok || !st.Terminal || st.State != StateError || st.ErrorCode != ErrCodeKicked || st.Connected || st.MyRole != 0 || st.MyMemberID != "" {
		t.Fatalf("kicked member state wrong: ok=%v state=%s terminal=%v code=%s connected=%v role=%v mid=%q", ok, st.State, st.Terminal, st.ErrorCode, st.Connected, st.MyRole, st.MyMemberID)
	}
	// 终态后不自动重连（等待一个重连退避周期量级观察状态保持不变；仅作“未重连”观察，不用于同步）。
	time.Sleep(150 * time.Millisecond)
	again, _ := bob.mgr.Status(c.nid)
	if again.State != StateError || !again.Terminal || again.ErrorCode != ErrCodeKicked || again.Connected {
		t.Fatalf("kicked member state changed after terminal: state=%s terminal=%v code=%s connected=%v", again.State, again.Terminal, again.ErrorCode, again.Connected)
	}
}

// TestLN002OneShotInviteListRepeated 不做门闩、纯真实时序多轮：每次重新打开 Manager（一次性 CLI 语义）→
// StartNetwork/WaitReady 或 ConnectNetwork 返回 → 立即读取 Status().Invites/Invites()/CurrentInvite。
// 管理员（A replaced + B active）与降为玩家后（A replaced + B invalid/role_changed）各 12 轮，
// 任何一轮在同步完成前就绪都会失败；修复前该竞态在报告环境中导致 invite list --json 返回 []。
func TestLN002OneShotInviteListRepeated(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := newLN002Cluster(t, "ln002-repeat")
	alice, ast := c.join(t, "AlicePC", newFP("test/ln002-repeat-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	invA, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds)
	if err != nil {
		t.Fatalf("GenerateInvite A: %v", err)
	}
	invB, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("GenerateInvite B: %v", err)
	}

	const rounds = 12
	checkAdmin := func(round int) {
		t.Helper()
		st, ok := alice.mgr.Status(c.nid)
		if !ok || st.State != StateOnline || !st.Connected || st.MyRole != protocol.RoleAdmin {
			t.Fatalf("admin round %d: not ready as expected after WaitReady: ok=%v state=%s connected=%v role=%v", round, ok, st.State, st.Connected, st.MyRole)
		}
		if len(st.Invites) != 2 {
			t.Fatalf("admin round %d: immediate Status().Invites = %v, want A(replaced)+B(active)", round, summarizeInvites(st.Invites))
		}
		requireInviteRecord(t, st.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
		requireInviteRecord(t, st.Invites, invB.InviteID, protocol.InviteStatusActive, "")
		assertOnlyOwnInvites(t, st.Invites, aliceID)
		invList, _ := alice.mgr.Invites(c.nid)
		if len(invList) != 2 {
			t.Fatalf("admin round %d: Manager.Invites = %v", round, summarizeInvites(invList))
		}
		if cur, ok := alice.mgr.CurrentInvite(c.nid); !ok || cur.InviteID != invB.InviteID {
			t.Fatalf("admin round %d: CurrentInvite missing/wrong after WaitReady: ok=%v id=%s", round, ok, shortID(cur.InviteID))
		}
	}
	for round := 0; round < rounds; round++ {
		alice.reopen()
		if round%2 == 0 {
			// 与 CLI ensureOnline 等价：StartNetwork → WaitReady，返回立即读取。
			if err := alice.mgr.StartNetwork(c.nid); err != nil {
				t.Fatalf("admin round %d StartNetwork: %v", round, err)
			}
			if err := alice.mgr.WaitReady(ctx, c.nid); err != nil {
				t.Fatalf("admin round %d WaitReady: %v", round, err)
			}
		} else {
			if err := alice.mgr.ConnectNetwork(ctx, c.nid); err != nil {
				t.Fatalf("admin round %d ConnectNetwork: %v", round, err)
			}
		}
		checkAdmin(round)
	}

	// 降为玩家：等邀请事件把 B 更新为 invalid/role_changed 后，再重复一次性连接。
	c.setRole(t, alice, aliceID, protocol.RolePlayer)
	waitStatus(t, alice.mgr, c.nid, 4*time.Second, "B invalid/role_changed after demotion", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && hasInviteStatus(s.Invites, invB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	})
	checkPlayer := func(round int) {
		t.Helper()
		st, ok := alice.mgr.Status(c.nid)
		if !ok || st.State != StateOnline || !st.Connected || st.MyRole != protocol.RolePlayer {
			t.Fatalf("player round %d: not ready as expected after WaitReady: ok=%v state=%s connected=%v role=%v", round, ok, st.State, st.Connected, st.MyRole)
		}
		if len(st.Invites) != 2 {
			t.Fatalf("player round %d: immediate Status().Invites = %v, want own A(replaced)+B(invalid/role_changed)", round, summarizeInvites(st.Invites))
		}
		requireInviteRecord(t, st.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
		requireInviteRecord(t, st.Invites, invB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
		assertOnlyOwnInvites(t, st.Invites, aliceID)
		if cur, ok := alice.mgr.CurrentInvite(c.nid); ok {
			t.Fatalf("player round %d: stale admin invite still shareable: %s", round, cur.InviteID)
		}
	}
	for round := 0; round < rounds; round++ {
		alice.reopen()
		if round%2 == 0 {
			if err := alice.mgr.StartNetwork(c.nid); err != nil {
				t.Fatalf("player round %d StartNetwork: %v", round, err)
			}
			if err := alice.mgr.WaitReady(ctx, c.nid); err != nil {
				t.Fatalf("player round %d WaitReady: %v", round, err)
			}
		} else {
			if err := alice.mgr.ConnectNetwork(ctx, c.nid); err != nil {
				t.Fatalf("player round %d ConnectNetwork: %v", round, err)
			}
		}
		checkPlayer(round)
	}
}

// TestLN002RoleVisibilityAndRoleChangeResync 覆盖管理员/玩家/访客可见范围与角色变更后的完整性：
//   - 房主看全部；管理员看自己(含历史)+当前玩家/访客的记录；玩家/访客只看自己；
//   - 访客/玩家被晋升为管理员但尚无自己 active 邀请时，服务端不会广播 EVENT_INVITE_STATE；
//     客户端在快照显示角色变化后主动重拉 INVITE_LIST，长驻会话无需重连即可看到新增可见记录；
//   - 管理员降为玩家/访客时无自身 active 邀请则服务端同样不广播邀请事件；Status().Invites 读取时按当前
//     角色立即过滤掉他人记录（不出现越权窗口），且重拉后缓存也被纠正；
//   - 降权后自己的历史（replaced/invalid role_changed）仍完整可见；再次晋升管理员后重新可见玩家记录。
func TestLN002RoleVisibilityAndRoleChangeResync(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newLN002Cluster(t, "ln002-visibility")

	alice, ast := c.join(t, "AlicePC", newFP("test/ln002-vis-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	aA, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds)
	if err != nil {
		t.Fatalf("alice GenerateInvite A: %v", err)
	}
	aB, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("alice GenerateInvite B: %v", err)
	}

	// Bob：加入为访客 → 提升玩家 → 创建自己的固定 600 秒邀请码。
	bob, bst := c.join(t, "BobPC", newFP("test/ln002-vis-bob"))
	bobID := bst.MyMemberID
	c.setRole(t, bob, bobID, protocol.RolePlayer)
	bInv, err := bob.mgr.RefreshInvite(ctx, c.nid)
	if err != nil {
		t.Fatalf("bob RefreshInvite: %v", err)
	}
	// 玩家立即可见且仅可见自己的记录（含 active）。
	bobNow, _ := bob.mgr.Status(c.nid)
	if bobNow.MyRole != protocol.RolePlayer || len(bobNow.Invites) != 1 {
		t.Fatalf("player bob Invites = %v role=%v, want only own binv", summarizeInvites(bobNow.Invites), bobNow.MyRole)
	}
	requireInviteRecord(t, bobNow.Invites, bInv.InviteID, protocol.InviteStatusActive, "")
	assertOnlyOwnInvites(t, bobNow.Invites, bobID)

	// Charlie（访客，从不晋升）与 Dave（先访客，稍后晋升管理员，自身没有任何邀请记录）。
	charlie, cst := c.join(t, "CharliePC", newFP("test/ln002-vis-charlie"))
	_ = charlie
	_ = cst
	dave, dst := c.join(t, "DavePC", newFP("test/ln002-vis-dave"))
	daveID := dst.MyMemberID
	if len(dst.Invites) != 0 {
		t.Fatalf("guest dave initial Invites = %v, want empty", summarizeInvites(dst.Invites))
	}
	if st, _ := charlie.mgr.Status(c.nid); len(st.Invites) != 0 {
		t.Fatalf("guest charlie must not see others' invite records: %v", summarizeInvites(st.Invites))
	}

	// 房主视角：全部记录 = 4 张房主邀请码（3 replaced + 1 active，用于 4 次加入）+ Alice A(replaced)+B(active) + Bob binv(active) = 7。
	hostSt := waitStatus(t, c.host.mgr, c.nid, 5*time.Second, "host sees all invite records", func(s NetworkStatus) bool {
		return len(s.Invites) == 7 && hasInviteStatus(s.Invites, bInv.InviteID, protocol.InviteStatusActive, "")
	})
	requireInviteRecord(t, hostSt.Invites, aA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, hostSt.Invites, aB.InviteID, protocol.InviteStatusActive, "")
	requireInviteRecord(t, hostSt.Invites, bInv.InviteID, protocol.InviteStatusActive, "")

	// 管理员 Alice：自己 A/B + 当前玩家 Bob 的记录；不含房主记录、不含（不存在的）他人管理员记录。
	aliceSt := waitStatus(t, alice.mgr, c.nid, 5*time.Second, "admin sees own A/B + player bob's binv", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RoleAdmin && len(s.Invites) == 3 &&
			hasInviteStatus(s.Invites, bInv.InviteID, protocol.InviteStatusActive, "")
	})
	requireInviteRecord(t, aliceSt.Invites, aA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, aliceSt.Invites, aB.InviteID, protocol.InviteStatusActive, "")
	for _, r := range aliceSt.Invites {
		if r.InviterType != protocol.OwnerTypeMember {
			t.Fatalf("admin must not see host invite records: %v", summarizeInvites(aliceSt.Invites))
		}
	}
	// ---- 晋升：Dave（访客，无自己邀请）→ 管理员（服务端不广播邀请事件；客户端须主动重拉）----
	c.setRole(t, dave, daveID, protocol.RoleAdmin)
	daveSt := waitStatus(t, dave.mgr, c.nid, 6*time.Second, "promoted admin dave resyncs visible invites (sees player bob's record)", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RoleAdmin && len(s.Invites) == 1 &&
			hasInviteStatus(s.Invites, bInv.InviteID, protocol.InviteStatusActive, "")
	})
	if daveSt.Invites[0].InviterID.String() != bobID || daveSt.Invites[0].InviterType != protocol.OwnerTypeMember {
		t.Fatalf("promoted admin dave saw wrong record: %v", summarizeInvites(daveSt.Invites))
	}
	for _, r := range daveSt.Invites {
		if r.InviteID.String() == aA.InviteID || r.InviteID.String() == aB.InviteID || r.InviterType == protocol.OwnerTypeHost {
			t.Fatalf("new admin dave must not see host/admin records: %v", summarizeInvites(daveSt.Invites))
		}
	}

	// ---- 降权：Dave 管理员 → 玩家（自身无 active 邀请 → 服务端只广播快照、不广播邀请事件）----
	// 关键断言：一旦 Status 显示 MyRole 为玩家，同一 Status 与随后立即读取的 Invites 必须已按玩家过滤掉 Bob 的记录
	// （不能等下一个邀请事件才“看不见”）；且客户端主动重拉后内部邀请缓存本身也被替换为空。
	if _, err := c.host.mgr.SetMemberRole(ctx, c.nid, daveID, protocol.RolePlayer); err != nil {
		t.Fatalf("host demote dave: %v", err)
	}
	demotedD := waitStatus(t, dave.mgr, c.nid, 4*time.Second, "dave demoted to player", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer
	})
	immediateD, _ := dave.mgr.Status(c.nid)
	for _, s := range []NetworkStatus{demotedD, immediateD} {
		if len(s.Invites) != 0 {
			t.Fatalf("demoted player dave immediately saw foreign records (role=%v): %v", s.MyRole, summarizeInvites(s.Invites))
		}
	}
	if dInv, _ := dave.mgr.Invites(c.nid); len(dInv) != 0 {
		t.Fatalf("demoted player dave Manager.Invites = %v, want empty", summarizeInvites(dInv))
	}
	daveNID, perr := protocol.ParseNetworkID(c.nid)
	if perr != nil {
		t.Fatalf("parse nid: %v", perr)
	}
	waitFor(t, 4*time.Second, "dave demotion role-change resync replaces cached invite list", func() bool {
		dave.mgr.mu.Lock()
		defer dave.mgr.mu.Unlock()
		rt := dave.mgr.runtime[daveNID]
		return rt != nil && len(rt.invites) == 0
	})

	// ---- Alice（管理员，有 active B）→ 玩家：服务端使 B invalid/role_changed 并全量广播本人可见记录 ----
	// 角色快照先到、邀请事件随后到：Status 一旦显示玩家就必须只含自己的历史，不能泄露 Bob 的记录；
	// 自己的 A(replaced)/B 历史必须保持完整可见（B 最终为 invalid/role_changed）。
	if _, err := c.host.mgr.SetMemberRole(ctx, c.nid, aliceID, protocol.RolePlayer); err != nil {
		t.Fatalf("host demote alice: %v", err)
	}
	demotedA := waitStatus(t, alice.mgr, c.nid, 4*time.Second, "alice demoted to player", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer
	})
	immediateA, _ := alice.mgr.Status(c.nid)
	for _, s := range []NetworkStatus{demotedA, immediateA} {
		if len(s.Invites) != 2 {
			t.Fatalf("demoted alice immediately lost own history or kept foreign records: %v", summarizeInvites(s.Invites))
		}
		assertOnlyOwnInvites(t, s.Invites, aliceID)
		if s.Invites[0].InviteID.String() != aA.InviteID && s.Invites[0].InviteID.String() != aB.InviteID {
			t.Fatalf("unexpected record for demoted alice: %v", summarizeInvites(s.Invites))
		}
	}
	alicePlayer := waitStatus(t, alice.mgr, c.nid, 4*time.Second, "alice sees own full history after demotion", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && len(s.Invites) == 2 &&
			hasInviteStatus(s.Invites, aB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	})
	requireInviteRecord(t, alicePlayer.Invites, aA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, alicePlayer.Invites, aB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	assertOnlyOwnInvites(t, alicePlayer.Invites, aliceID)
	if alicePlayer.OwnInvite != nil {
		t.Fatalf("demoted alice still has OwnInvite shareable after role_changed invalidation")
	}

	// ---- 再次晋升 Alice 玩家 → 管理员（B 已 invalid，无 active 邀请 → 无广播事件）：主动重拉后重新可见 Bob 的记录 ----
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	aliceAdminAgain := waitStatus(t, alice.mgr, c.nid, 6*time.Second, "re-promoted admin alice resyncs bob's visible record", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RoleAdmin && len(s.Invites) == 3 &&
			hasInviteStatus(s.Invites, bInv.InviteID, protocol.InviteStatusActive, "")
	})
	requireInviteRecord(t, aliceAdminAgain.Invites, aA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, aliceAdminAgain.Invites, aB.InviteID, protocol.InviteStatusInvalid, protocol.InviteReasonRoleChanged)
	for _, r := range aliceAdminAgain.Invites {
		if r.InviterType != protocol.OwnerTypeMember {
			t.Fatalf("admin alice saw host record after re-promotion: %v", summarizeInvites(aliceAdminAgain.Invites))
		}
	}
	// 游客 Charlie 始终只能看到自己的（空）列表。
	if st, _ := charlie.mgr.Status(c.nid); len(st.Invites) != 0 {
		t.Fatalf("guest charlie saw foreign records at end: %v", summarizeInvites(st.Invites))
	}
}

// TestLN002InviteListResponseDoesNotOverrideNewerEvent 确定性验证“同一连接上 INVITE_LIST 响应不会覆盖
// 期间已分发的新 EVENT_INVITE_STATE”，并验证 RefreshNetwork 的暂时性重试与失败透传：
//  1. 卡住 RefreshNetwork 的 INVITE_LIST 响应（内容为旧的 A active）；期间管理员生成 B 触发事件
//     [A replaced, B active] 并应用；放行旧响应后必须丢弃并重拉，RefreshNetwork 返回/缓存均为最新 2 条。
//  2. 初始同步注入一次可重试 INTERNAL 错误：自动重试后 online 且邀请完整。
//  3. RefreshNetwork 注入不可重试 FORBIDDEN：返回错误而非静默返回旧缓存；再次调用恢复正常。
//  4. 初始同步持续失败：WaitReady 超时且从未 online（不会带空邀请缓存就绪）。
func TestLN002InviteListResponseDoesNotOverrideNewerEvent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newLN002Cluster(t, "ln002-guard")
	alice, ast := c.join(t, "AlicePC", newFP("test/ln002-guard-alice"))
	aliceID := ast.MyMemberID
	c.setRole(t, alice, aliceID, protocol.RoleAdmin)
	invA, err := alice.mgr.GenerateInvite(ctx, c.nid, TTL7DaysSeconds)
	if err != nil {
		t.Fatalf("GenerateInvite A: %v", err)
	}

	// ---- 1) 旧响应 vs 新事件 ----
	gate := newInviteRespGate()
	alice.hooks = &testHooks{beforeInviteListResponse: gate.hook}
	alice.reopen()
	if err := alice.mgr.ConnectNetwork(ctx, c.nid); err != nil {
		t.Fatalf("ConnectNetwork with (unarmed) gate hook: %v", err)
	}
	base, _ := alice.mgr.Status(c.nid)
	if len(base.Invites) != 1 || base.Invites[0].InviteID.String() != invA.InviteID || base.Invites[0].Status != protocol.InviteStatusActive {
		t.Fatalf("baseline invites wrong: %v", summarizeInvites(base.Invites))
	}
	entered, release := gate.arm()
	type refreshResult struct {
		st  NetworkStatus
		err error
	}
	rch := make(chan refreshResult, 1)
	go func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer rcancel()
		st, rerr := alice.mgr.RefreshNetwork(rctx, c.nid)
		rch <- refreshResult{st: st, err: rerr}
	}()
	select {
	case <-entered:
	case <-time.After(8 * time.Second):
		close(release)
		t.Fatal("RefreshNetwork INVITE_LIST response did not reach the gate")
	}
	// 此时 RefreshNetwork 已收到旧响应 [A active] 但尚未应用；生成 B → 服务端广播新事件 [A replaced, B active]。
	invB, gerr := alice.mgr.GenerateInvite(ctx, c.nid, TTL1DaySeconds)
	if gerr != nil {
		close(release)
		t.Fatalf("GenerateInvite B while refresh response is gated: %v", gerr)
	}
	// 事件已在读循环内同步应用（读循环未被阻塞）：缓存已是 2 条新状态。
	afterEvent, _ := alice.mgr.Status(c.nid)
	if len(afterEvent.Invites) != 2 || !hasInviteStatus(afterEvent.Invites, invB.InviteID, protocol.InviteStatusActive, "") ||
		!hasInviteStatus(afterEvent.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced) {
		close(release)
		t.Fatalf("newer invite event was not applied while stale refresh response was gated: %v", summarizeInvites(afterEvent.Invites))
	}
	// 放行旧响应：事件代次保护必须丢弃它并重拉，最终返回/缓存都是 [A replaced, B active]。
	close(release)
	var rres refreshResult
	select {
	case rres = <-rch:
	case <-time.After(10 * time.Second):
		t.Fatal("RefreshNetwork did not finish after releasing stale response")
	}
	if rres.err != nil {
		t.Fatalf("RefreshNetwork after stale response: %v", rres.err)
	}
	if len(rres.st.Invites) != 2 {
		t.Fatalf("RefreshNetwork returned stale/overwritten invites: %v (want A replaced + B active)", summarizeInvites(rres.st.Invites))
	}
	requireInviteRecord(t, rres.st.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, rres.st.Invites, invB.InviteID, protocol.InviteStatusActive, "")
	finalSt, _ := alice.mgr.Status(c.nid)
	if len(finalSt.Invites) != 2 || !hasInviteStatus(finalSt.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced) ||
		!hasInviteStatus(finalSt.Invites, invB.InviteID, protocol.InviteStatusActive, "") {
		t.Fatalf("cache overwritten by stale INVITE_LIST response: %v", summarizeInvites(finalSt.Invites))
	}

	// ---- 2) 暂时性失败自动重试（初始同步）----
	script := &inviteRespScript{}
	script.queue(protocol.CodeInternal)
	alice.hooks = &testHooks{beforeInviteListResponse: script.hook}
	alice.reopen()
	if err := alice.mgr.ConnectNetwork(ctx, c.nid); err != nil {
		t.Fatalf("ConnectNetwork with one transient INTERNAL injection should retry and succeed: %v", err)
	}
	if got := script.callCount(); got != 2 {
		t.Fatalf("initial sync transient failure attempts = %d, want 2 (one failed + one successful retry)", got)
	}
	afterRetry, _ := alice.mgr.Status(c.nid)
	if afterRetry.State != StateOnline || len(afterRetry.Invites) != 2 {
		t.Fatalf("after transient retry: state=%s invites=%v", afterRetry.State, summarizeInvites(afterRetry.Invites))
	}
	requireInviteRecord(t, afterRetry.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)
	requireInviteRecord(t, afterRetry.Invites, invB.InviteID, protocol.InviteStatusActive, "")

	// ---- 3) RefreshNetwork 遇到不可重试错误 → 返回错误，不静默返回旧缓存；随后恢复 ----
	script.queue(protocol.CodeForbidden)
	if st, ferr := alice.mgr.RefreshNetwork(ctx, c.nid); ferr == nil || ErrorCode(ferr) != protocol.CodeForbidden {
		t.Fatalf("RefreshNetwork with injected FORBIDDEN = (invites=%v, err=%v), want FORBIDDEN error", summarizeInvites(st.Invites), ferr)
	}
	if got := script.callCount(); got != 3 {
		t.Fatalf("non-retryable RefreshNetwork error attempts = %d, want exactly 1 new call (total 3)", got)
	}
	// 缓存未被破坏。
	stillSt, _ := alice.mgr.Status(c.nid)
	if len(stillSt.Invites) != 2 {
		t.Fatalf("cache changed by failed RefreshNetwork: %v", summarizeInvites(stillSt.Invites))
	}
	okSt, okErr := alice.mgr.RefreshNetwork(ctx, c.nid)
	if okErr != nil || len(okSt.Invites) != 2 {
		t.Fatalf("RefreshNetwork after error cleared: err=%v invites=%v", okErr, summarizeInvites(okSt.Invites))
	}
	requireInviteRecord(t, okSt.Invites, invB.InviteID, protocol.InviteStatusActive, "")

	// ---- 4) 初始同步持续失败：不得进入 online / WaitReady 不返回成功 ----
	script.setAlwaysFail(protocol.CodeInternal)
	alice.hooks = &testHooks{beforeInviteListResponse: script.hook}
	alice.reopen()
	beforeCalls := script.callCount()
	sctx, scancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer scancel()
	if err := alice.mgr.ConnectNetwork(sctx, c.nid); ErrorCode(err) != ErrCodeTimeout {
		t.Fatalf("ConnectNetwork with persistent initial-sync failure err=%v (code=%s), want TIMEOUT", err, ErrorCode(err))
	}
	if got := script.callCount(); got <= beforeCalls {
		t.Fatalf("hook was not invoked during persistent failure test (calls=%d)", got)
	}
	failedSt, _ := alice.mgr.Status(c.nid)
	if failedSt.State == StateOnline || failedSt.Connected {
		t.Fatalf("network became online despite persistent initial INVITE_LIST failure: state=%s connected=%v", failedSt.State, failedSt.Connected)
	}
	script.setAlwaysFail("")
	// 失败后会话会自动退避重连并重新同步：清除注入后应最终 online 且邀请完整（不丢重连路径）。
	recovered := waitStatus(t, alice.mgr, c.nid, 8*time.Second, "reconnects and completes initial invite sync after injected failures cleared", func(s NetworkStatus) bool {
		return s.State == StateOnline && s.Connected && len(s.Invites) == 2 && hasInviteStatus(s.Invites, invB.InviteID, protocol.InviteStatusActive, "")
	})
	requireInviteRecord(t, recovered.Invites, invA.InviteID, protocol.InviteStatusReplaced, protocol.InviteReasonReplaced)

	// RefreshNetwork 的 ctx 取消/超时映射（v0.2.1 文档承诺）：取消→CANCELED，超时→TIMEOUT。
	canceledCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, cerr := alice.mgr.RefreshNetwork(canceledCtx, c.nid); ErrorCode(cerr) != ErrCodeCanceled {
		t.Fatalf("RefreshNetwork with canceled ctx err=%v (code=%s), want CANCELED", cerr, ErrorCode(cerr))
	}
	// 使用已过期的绝对截止时间：WithDeadline 对过去时刻会同步置为 DeadlineExceeded（WithTimeout(1ns) 依赖定时器触发，可能尚未生效）。
	tinyCtx, tinyCancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer tinyCancel()
	if _, terr := alice.mgr.RefreshNetwork(tinyCtx, c.nid); ErrorCode(terr) != ErrCodeTimeout {
		t.Fatalf("RefreshNetwork with expired ctx err=%v (code=%s), want TIMEOUT", terr, ErrorCode(terr))
	}
}
