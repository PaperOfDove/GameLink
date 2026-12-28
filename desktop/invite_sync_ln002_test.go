package main

// invite_sync_ln002_test.go：v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4/v0.2.5/v0.2.6/v0.2.7 沿用的桌面端 LN-002 回归（真实 gamelink-server 0.2.6 + 真实 client.Manager v2.0.6；v0.2.7 仅桌面客户端版本升级，服务端与客户端核心版本不变）。
//
// LN-002 根因：成员会话在初始可见邀请列表 INVITE_LIST 同步并应用之前就置为 online 并唤醒 WaitReady，
// 一次性读取可能得到空/过期邀请记录。修复后成员在 online/WaitReady 返回前完成同步并应用（旧顺序的
// 确定性复现由 client 包 invite_sync_ln002_test.go 借助未导出的测试钩子完成）。桌面端 LiveBackend
// 不另行拉取邀请：GetBootstrap/Status 直接映射 Manager.Statuses()/Status() 的 Invites，邀请面板只渲染
// network.invites。桌面 0.2.1 起通过 go.mod 的本地 replace 编入修复后的 client（0.2.2/v0.2.3/v0.2.4/v0.2.5/v0.2.6/v0.2.7 携带该修复），无需也无法在桌面侧显式等待。
//
// 本测试从桌面绑定层（App.GetBootstrap + LiveBackend 事件推送载荷）验证：
//  1. 成员（管理员）生成并替换邀请码后，GetBootstrap 快照立即含自己的完整历史（replaced + active），且不含房主记录；
//  2. 真实退出（App.shutdown → Manager.Close）后以同一数据目录重启，StartAutoConnect（与 App.startup 等价）
//     并等 WaitReady 返回，立即读取 GetBootstrap（不 sleep、不轮询）即为 online + 完整邀请历史 + 当前邀请明文；
//  3. 后端推给前端的首份 status=online 的 state-changed 快照已携带完整历史，无需后续事件补齐；
//  4. 管理员降为玩家后，桌面快照立即只保留自己的历史（replaced + invalid/role_changed）并清除当前邀请明文。

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type desktopInviteWant struct {
	status        string
	invalidReason string
}

// inviteHistoryIssue 校验桌面 DTO 中的可见邀请记录恰为 memberID 自己的完整历史；返回空串表示通过。
func inviteHistoryIssue(view Network, memberID string, want map[string]desktopInviteWant) string {
	if len(view.Invites) != len(want) {
		return fmt.Sprintf("邀请记录数量=%d，期望 %d", len(view.Invites), len(want))
	}
	seen := make(map[string]bool, len(want))
	for _, rec := range view.Invites {
		if rec.InviterType != "member" || rec.InviterID != memberID {
			return fmt.Sprintf("不应看到房主或他人创建的邀请记录：inviter=%s/%s id=%s", rec.InviterType, rec.InviterID, rec.InviteID)
		}
		w, ok := want[rec.InviteID]
		if !ok {
			return fmt.Sprintf("出现未知邀请记录 %s（status=%s reason=%q）", rec.InviteID, rec.Status, rec.InvalidReason)
		}
		if seen[rec.InviteID] {
			return fmt.Sprintf("邀请记录 %s 重复", rec.InviteID)
		}
		seen[rec.InviteID] = true
		if rec.Status != w.status || rec.InvalidReason != w.invalidReason {
			return fmt.Sprintf("邀请记录 %s status/reason=%s/%q，期望 %s/%q", rec.InviteID, rec.Status, rec.InvalidReason, w.status, w.invalidReason)
		}
	}
	for id := range want {
		if !seen[id] {
			return fmt.Sprintf("缺少邀请记录 %s", id)
		}
	}
	return ""
}

// requireInviteHistory 断言桌面 DTO 的可见邀请记录完整且仅属于该成员。失败信息不含任何邀请明文/密钥。
func requireInviteHistory(t *testing.T, what string, view Network, memberID string, want map[string]desktopInviteWant) {
	t.Helper()
	if issue := inviteHistoryIssue(view, memberID, want); issue != "" {
		t.Fatalf("%s：%s（role=%d invites=%+v）", what, issue, view.Role, view.Invites)
	}
}

// requireOwnInviteState 断言当前邀请码的 invite_id/时长及（可选）明文一致；失败信息不打印明文。
func requireOwnInviteState(t *testing.T, what string, view Network, inviteID string, ttlSeconds int64, code string) {
	t.Helper()
	if view.OwnInvite == nil {
		t.Fatalf("%s：当前邀请码明文缺失（期望 invite_id=%s）", what, inviteID)
	}
	if view.OwnInvite.InviteID != inviteID || view.OwnInvite.TTLSeconds != ttlSeconds {
		t.Fatalf("%s：当前邀请码异常（invite_id=%s ttl=%d，期望 %s/%d）", what, view.OwnInvite.InviteID, view.OwnInvite.TTLSeconds, inviteID, ttlSeconds)
	}
	if code != "" && view.OwnInvite.Code != code {
		t.Fatalf("%s：当前邀请码明文与预期不一致（invite_id=%s）", what, inviteID)
	}
}

func TestDesktopIntegrationV2MemberInviteHistoryAtOnline(t *testing.T) {
	srv := startITServer(t)
	hostB := newITBackend(t, "HOST-PC", "desktop-it/ln002-host")
	host := NewAppWithBackend(hostB)
	_ = setupHostOnServer(t, host, srv, "LN-002 邀请同步测试中继")
	netHost, err := host.CreateNetwork(CreateNetworkInput{Name: "LN002 邀请同步室", ServerID: srv.addr, InviteTTLSeconds: 86400})
	if err != nil {
		t.Fatalf("CreateNetwork: %v", err)
	}
	if netHost.OwnInvite == nil {
		t.Fatal("房主首枚邀请码缺失")
	}
	netID := netHost.ID
	inviteCode := netHost.OwnInvite.Code

	/* ---- 1. 成员以访客加入 → 房主提升为管理员 → 生成/替换自己的邀请码 ---- */
	memberDir := filepath.Join(t.TempDir(), "member-client")
	memberB := itBackendAt(t, memberDir, "MEMBER-PC", "desktop-it/ln002-member")
	member := NewAppWithBackend(memberB)
	netMember, err := member.ImportInvite(ImportInviteInput{Code: inviteCode})
	if err != nil {
		t.Fatalf("member ImportInvite: %v", err)
	}
	memberID := netMember.MyMemberID
	memberNetID := netMember.ID
	if netMember.Role != roleGuest || memberID == "" || netMember.Status != "online" {
		t.Fatalf("成员入网结果异常：role=%d status=%s memberId=%q", netMember.Role, netMember.Status, memberID)
	}
	if len(netMember.Invites) != 0 || netMember.OwnInvite != nil {
		t.Fatalf("新加入访客不应有可见邀请记录/邀请明文：invites=%d own=%v", len(netMember.Invites), netMember.OwnInvite != nil)
	}
	if _, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: memberID, Role: roleAdmin}); err != nil {
		t.Fatalf("host SetMemberRole(admin): %v", err)
	}
	waitNetCond(t, member, memberNetID, "成员看到角色变为管理员", func(n Network) bool { return n.Role == roleAdmin })

	invA, err := member.CreateInvite(CreateInviteInput{NetworkID: memberNetID, TTLSeconds: 86400})
	if err != nil {
		t.Fatalf("管理员 CreateInvite(1d): %v", err)
	}
	if invA.OwnInvite == nil || !strings.HasPrefix(invA.OwnInvite.Code, "GLI2-") {
		t.Fatalf("管理员首枚邀请码异常：own=%v", invA.OwnInvite != nil)
	}
	aID, aCode := invA.OwnInvite.InviteID, invA.OwnInvite.Code
	wantAdminA := map[string]desktopInviteWant{aID: {status: "active"}}
	requireInviteHistory(t, "管理员生成首枚邀请码后的快照", invA, memberID, wantAdminA)
	requireOwnInviteState(t, "管理员生成首枚邀请码后的快照", invA, aID, 86400, aCode)

	invB, err := member.CreateInvite(CreateInviteInput{NetworkID: memberNetID, TTLSeconds: 259200})
	if err != nil {
		t.Fatalf("管理员替换邀请码 CreateInvite(3d): %v", err)
	}
	if invB.OwnInvite == nil || !strings.HasPrefix(invB.OwnInvite.Code, "GLI2-") {
		t.Fatalf("管理员替换后的邀请码异常：own=%v", invB.OwnInvite != nil)
	}
	bID, bCode := invB.OwnInvite.InviteID, invB.OwnInvite.Code
	if bID == aID || bCode == aCode {
		t.Fatal("替换邀请码后应产生新的 invite_id 与新的明文")
	}
	wantAdmin := map[string]desktopInviteWant{
		aID: {status: "replaced", invalidReason: "replaced"},
		bID: {status: "active"},
	}
	requireInviteHistory(t, "管理员替换邀请码后的 CreateInvite 返回值", invB, memberID, wantAdmin)
	requireOwnInviteState(t, "管理员替换邀请码后的 CreateInvite 返回值", invB, bID, 259200, bCode)
	bootAdmin, err := member.GetBootstrap()
	if err != nil {
		t.Fatalf("管理员 GetBootstrap: %v", err)
	}
	adminSnapshot := findBootNetworkByID(bootAdmin, memberNetID)
	if adminSnapshot == nil || adminSnapshot.Status != "online" || adminSnapshot.Role != roleAdmin {
		t.Fatalf("管理员在线快照异常：%+v", adminSnapshot)
	}
	requireInviteHistory(t, "管理员生成/替换邀请码后的 GetBootstrap 快照（邀请面板数据源）", *adminSnapshot, memberID, wantAdmin)
	requireOwnInviteState(t, "管理员生成/替换邀请码后的 GetBootstrap 快照", *adminSnapshot, bID, 259200, bCode)
	t.Log("[it] LN-002 管理员生成/替换邀请码后桌面快照：replaced + active 完整、仅自己记录、GLI2 明文存在")

	/* ---- 2. 真实退出成员客户端，同一数据目录重启（等价于桌面 exe 关闭后重新打开 + 自动连接） ---- */
	member.shutdown(context.Background())
	if !memberB.isClosed() {
		t.Fatal("成员 App.shutdown 未真正关闭 LiveBackend")
	}
	memberB2 := itBackendAt(t, memberDir, "MEMBER-PC", "desktop-it/ln002-member")
	member2 := NewAppWithBackend(memberB2)

	var (
		evMu          sync.Mutex
		stateEventCnt int
		onlineEvents  []Network
	)
	// 捕获后端实际推送给前端的 state-changed 快照（等价于 runtime.EventsEmit "gamelink:event" 载荷）。
	memberB2.SetEventSink(func(ev DesktopEvent) {
		if ev.Type != eventTypeState || ev.Boot == nil {
			return
		}
		evMu.Lock()
		defer evMu.Unlock()
		stateEventCnt++
		for i := range ev.Boot.Networks {
			if ev.Boot.Networks[i].ID == memberNetID && ev.Boot.Networks[i].Status == "online" {
				onlineEvents = append(onlineEvents, ev.Boot.Networks[i])
				break
			}
		}
	})

	bootBeforeStart, err := member2.GetBootstrap()
	if err != nil {
		t.Fatalf("重启后启动前 GetBootstrap: %v", err)
	}
	before := findBootNetworkByID(bootBeforeStart, memberNetID)
	if before == nil || before.Role != roleAdmin || !before.Enabled || before.Status == "online" {
		t.Fatalf("重启后未自动连接前应恢复管理员档案且离线/已启用：%+v", before)
	}
	if len(before.Invites) != 0 || before.OwnInvite != nil {
		t.Fatalf("重启后尚未连接时不应凭旧内存缓存展示邀请：invites=%d own=%v", len(before.Invites), before.OwnInvite != nil)
	}

	// 与 App.startup 自动连接路径相同：AutoConnect=true → StartAutoConnect() → Manager.StartEnabled()（非阻塞）。
	memberB2.StartAutoConnect()
	readyCtx, cancelReady := context.WithTimeout(context.Background(), 20*time.Second)
	waitErr := memberB2.mgr.WaitReady(readyCtx, memberNetID)
	cancelReady()
	if waitErr != nil {
		t.Fatalf("重启后成员网络未就绪：%v", waitErr)
	}

	// 关键断言（LN-002）：WaitReady 返回后不做任何 sleep/轮询，立即读取桌面同一数据源 GetBootstrap。
	bootOnline, err := member2.GetBootstrap()
	if err != nil {
		t.Fatalf("重启后在线 GetBootstrap: %v", err)
	}
	onlineNow := findBootNetworkByID(bootOnline, memberNetID)
	if onlineNow == nil || onlineNow.Status != "online" || onlineNow.Role != roleAdmin || onlineNow.MyMemberID != memberID {
		t.Fatalf("重启后在线快照异常：%+v", onlineNow)
	}
	requireInviteHistory(t, "重启后 WaitReady 返回立即读取的 GetBootstrap 快照", *onlineNow, memberID, wantAdmin)
	requireOwnInviteState(t, "重启后 GetBootstrap 快照（持久化恢复的当前邀请明文）", *onlineNow, bID, 259200, bCode)

	// 同上：后端推给前端的首份 online state-changed 事件必须已包含完整邀请历史，而不是先 online 再靠后续事件补齐。
	deadline := time.Now().Add(10 * time.Second)
	for {
		evMu.Lock()
		captured := len(onlineEvents)
		total := stateEventCnt
		var first Network
		if captured > 0 {
			first = onlineEvents[0]
		}
		evMu.Unlock()
		if captured > 0 {
			requireInviteHistory(t, "重启后首份 online state-changed 推送快照", first, memberID, wantAdmin)
			requireOwnInviteState(t, "重启后首份 online state-changed 推送快照", first, bID, 259200, bCode)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待桌面后端推送 online state-changed 事件超时（已收到 %d 个 state-changed 事件）", total)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Log("[it] LN-002 重启后 WaitReady 返回立即读取与首份 online state-changed 事件：replaced + active 完整、当前 GLI2 明文恢复")

	/* ---- 3. 管理员降为玩家：只保留自己的历史（replaced + invalid/role_changed），当前邀请明文清除 ---- */
	if _, err := host.SetMemberRole(SetMemberRoleInput{NetworkID: netID, MemberID: memberID, Role: rolePlayer}); err != nil {
		t.Fatalf("host SetMemberRole(player): %v", err)
	}
	wantPlayer := map[string]desktopInviteWant{
		aID: {status: "replaced", invalidReason: "replaced"},
		bID: {status: "invalid", invalidReason: "role_changed"},
	}
	demoted := waitNetCond(t, member2, memberNetID, "降为玩家后桌面快照仅含自己的邀请历史", func(n Network) bool {
		return n.Role == rolePlayer && n.OwnInvite == nil && inviteHistoryIssue(n, memberID, wantPlayer) == ""
	})
	requireInviteHistory(t, "降为玩家后的桌面 GetBootstrap 快照", demoted, memberID, wantPlayer)
	if demoted.OwnInvite != nil {
		t.Fatalf("降为玩家后原管理员邀请明文应已清除（invite_id=%s）", demoted.OwnInvite.InviteID)
	}
	t.Log("[it] LN-002 降为玩家后：仅自己历史(replaced + invalid/role_changed)、当前邀请明文清除；桌面端 LN-002 回归通过")
}
