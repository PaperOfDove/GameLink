package tests

// 本文件是 v0.2.1 LN-002 的独立 QA 回归（v0.2.2 沿用；v0.2.3 同步为 2.0.3，v0.2.4 同步为 2.0.4，v0.2.5 同步为 2.0.5，v0.2.6 同步 CLI/客户端版本期望为 2.0.6；v0.2.7 仅桌面客户端 UI 更新，CLI/客户端核心仍为 2.0.6；不修改实现，只经公开 API / 真实 CLI 子进程）：
//   - TestQA02_LN002MemberInviteHistoryImmediateAtReady：真实进程内 server v2 + 真实 client.Manager，
//     管理员/玩家/另一管理员/访客分别多次按“一次性客户端”语义重新打开同一数据目录 → StartNetwork →
//     WaitReady 返回后【立即】读取 Status().Invites（无 sleep、无轮询、无 RefreshNetwork），断言：
//       · 管理员 m：自己的 A(replaced/replaced) + B(invalid/role_changed) + C(invalid/role_changed) + D(active)，
//         加上当前玩家 p 的 P1(replaced)+P2(invalid)+P3(invalid)+P4(active)；不含房主记录、不含另一管理员 n 的记录；
//       · 玩家 p：仅自己的 P1(replaced)+P2(invalid/role_changed)+P3(invalid/role_changed)+P4(active)；
//       · 另一管理员 n：自己的 X(active) + 当前玩家 p 的四条；不含 m 与房主记录；
//       · 访客 g：空列表（无自己的记录、不泄漏他人记录）；
//       同时核对 Manager.Invites() 与 CurrentInvite()/Status.OwnInvite（管理员/玩家为当前 active 码，访客为空）。
//   - TestQA02_LN002OneShotCLIInviteListSubprocess：把 cmd/gamelink-client 真正编译成临时可执行文件，
//     每次命令都是独立的 OS 子进程（一次性 Manager：StartNetwork→WaitReady→读取），复现 Linux 复测报告的
//     “邀请历史已存在但一次性 CLI invite list 得到空/过期列表”场景：
//       房主建网发码 → 成员导入为访客 → 房主升管理员 → 管理员生成 A(7d)、替换为 B(1d) →
//       多轮独立子进程 `invite list --json` 立即得到 A(replaced)+B(active)，不含房主记录与任何密钥字段 →
//       房主降玩家（B→invalid/role_changed）→ 生成 C(600 active) →
//       多轮独立子进程 `invite list --json` 立即得到自己的 A(replaced)+B(invalid)+C(active) →
//       房主一次独立子进程看到全部四条（自己的 active + 成员 A/B/C）；另核对 `invite show --json` 与 CLI version 2.0.6（v0.2.7 沿用不变）。
//
// 本机只运行 Windows；Linux 上的 DPAPI/文件回退差异见 QA09（GLFILE2）。CLI 子进程使用平台真实指纹
// （同一机器只能对应一个成员身份，故 CLI 用例用同一成员的角色变化覆盖管理员与玩家两种视角；
// 多成员可见范围由进程内 Manager 用例用合成指纹覆盖）。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// qaWantedInvite 描述一条期望的可见邀请记录（状态/失效原因/邀请者身份/TTL 精确匹配）。
type qaWantedInvite struct {
	id            string
	status        string
	invalidReason string
	inviterType   string
	inviterRole   protocol.Role
	inviterID     string // 空表示房主记录（无成员邀请者）
	ttl           int64
}

func qaInviteRecordsDigest(recs []protocol.InviteRecord) string {
	parts := make([]string, 0, len(recs))
	for _, r := range recs {
		inviter := r.InviterType
		if r.InviterType == protocol.OwnerTypeMember {
			inviter += "/" + qaShort(r.InviterID.String())
		}
		parts = append(parts, fmt.Sprintf("%s:%s/%s inviter=%s role=%v ttl=%d", qaShort(r.InviteID.String()), r.Status, r.InvalidReason, inviter, r.InviterRole, r.TTLSeconds))
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

// qaAssertInviteRecordsExact 精确断言可见邀请记录集合（数量、每条记录的状态/失效原因/邀请者/TTL/失效时间戳）。
func qaAssertInviteRecordsExact(t *testing.T, label string, got []protocol.InviteRecord, want []qaWantedInvite) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d invite record(s) %s; want %d record(s)", label, len(got), qaInviteRecordsDigest(got), len(want))
	}
	byID := make(map[string]protocol.InviteRecord, len(got))
	for _, r := range got {
		byID[r.InviteID.String()] = r
	}
	for _, w := range want {
		r, ok := byID[w.id]
		if !ok {
			t.Fatalf("%s: expected invite %s missing; got %s", label, qaShort(w.id), qaInviteRecordsDigest(got))
		}
		if r.Status != w.status || r.InvalidReason != w.invalidReason {
			t.Fatalf("%s: invite %s status/reason = %q/%q, want %q/%q (record=%+v)", label, qaShort(w.id), r.Status, r.InvalidReason, w.status, w.invalidReason, r)
		}
		if r.InviterType != w.inviterType || r.InviterRole != w.inviterRole {
			t.Fatalf("%s: invite %s inviter type/role = %q/%v, want %q/%v", label, qaShort(w.id), r.InviterType, r.InviterRole, w.inviterType, w.inviterRole)
		}
		if w.inviterID != "" && r.InviterID.String() != w.inviterID {
			t.Fatalf("%s: invite %s inviter_id = %s, want %s", label, qaShort(w.id), qaShort(r.InviterID.String()), qaShort(w.inviterID))
		}
		if r.TTLSeconds != w.ttl {
			t.Fatalf("%s: invite %s ttl = %d, want %d", label, qaShort(w.id), r.TTLSeconds, w.ttl)
		}
		if r.CreatedAt <= 0 {
			t.Fatalf("%s: invite %s missing created_at: %+v", label, qaShort(w.id), r)
		}
		if w.status == protocol.InviteStatusActive {
			if r.InvalidatedAt != 0 {
				t.Fatalf("%s: active invite %s unexpectedly has invalidated_at=%d", label, qaShort(w.id), r.InvalidatedAt)
			}
		} else if r.InvalidatedAt <= 0 {
			t.Fatalf("%s: %s invite %s missing invalidated_at: %+v", label, w.status, qaShort(w.id), r)
		}
	}
}

// qaOneShotReconnectReady 以一次性客户端语义重新打开同一数据目录（真实退出后新 Manager），启动网络并等待
// WaitReady 返回；随后在同一个调用栈【立即】读取一次 Status —— 不 sleep、不轮询、不调用 RefreshNetwork。
func qaOneShotReconnectReady(t *testing.T, cl *qaClient, nid string) client.NetworkStatus {
	t.Helper()
	cl.reopen("")
	if err := cl.mgr.StartNetwork(nid); err != nil {
		t.Fatalf("%s StartNetwork after reopen: %v", cl.name, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := cl.mgr.WaitReady(ctx, nid)
	cancel()
	if err != nil {
		t.Fatalf("%s WaitReady after reopen: %v", cl.name, err)
	}
	st, ok := cl.mgr.Status(nid)
	if !ok {
		t.Fatalf("%s Status immediately after WaitReady: network %s not found", cl.name, qaShort(nid))
	}
	if st.State != client.StateOnline || !st.Connected || !st.HasSnapshot || st.Revision == 0 {
		t.Fatalf("%s not online/connected/full snapshot immediately after WaitReady: state=%s connected=%v hasSnapshot=%v rev=%d", cl.name, st.State, st.Connected, st.HasSnapshot, st.Revision)
	}
	return st
}

// TestQA02_LN002MemberInviteHistoryImmediateAtReady 独立验证 LN-002：管理员/玩家在 WaitReady 返回后立即
// Status().Invites 即为当前角色可见的完整邀请历史（含 replaced / invalid(role_changed) / active），且可见范围正确。
func TestQA02_LN002MemberInviteHistoryImmediateAtReady(t *testing.T) {
	c := newQACluster(t, "QA LN-002 邀请同步")
	nid := c.nid

	// 房主唯一 active 邀请 H（后续成员均以同一有效邀请加入为访客，再由房主改角色）。
	hostInv := c.hostInvite(client.TTL1DaySeconds)
	if hostInv.Status != protocol.InviteStatusActive || hostInv.InviterRole != protocol.RoleHost {
		t.Fatalf("host initial invite wrong: %+v", hostInv)
	}

	// 成员身份不要求服务端按其角色建隧道：本用例只验证邀请同步/可见范围与角色转换。
	m, mJoin := c.joinWith(t, hostInv.Code, "AdminSyncPC", newQAFP("qa/ln002", "admin-sync"))
	mID := mJoin.MyMemberID
	c.setRole(t, c.host, m, mID, protocol.RoleAdmin)

	n, nJoin := c.joinWith(t, hostInv.Code, "OtherAdminSyncPC", newQAFP("qa/ln002", "other-admin-sync"))
	nID := nJoin.MyMemberID
	c.setRole(t, c.host, n, nID, protocol.RoleAdmin)

	p, pJoin := c.joinWith(t, hostInv.Code, "PlayerSyncPC", newQAFP("qa/ln002", "player-sync"))
	pID := pJoin.MyMemberID
	c.setRole(t, c.host, p, pID, protocol.RolePlayer)

	g, gJoin := c.joinWith(t, hostInv.Code, "GuestSyncPC", newQAFP("qa/ln002", "guest-sync"))
	if gJoin.MyRole != protocol.RoleGuest || mID == "" || nID == "" || pID == "" || gJoin.MyMemberID == "" {
		t.Fatalf("member setup wrong: m=%s n=%s p=%s g=%s role=%v", qaShort(mID), qaShort(nID), qaShort(pID), qaShort(gJoin.MyMemberID), gJoin.MyRole)
	}

	// ---- 管理员 m：A(7d) → 被 B(1d) 替换 → 降玩家使 B invalid/role_changed → 玩家建 C(600) → 升回管理员使 C invalid/role_changed → 管理员建 D(3d active) ----
	mA := qaInvite(t, m.mgr, nid, client.TTL7DaysSeconds)
	mB := qaInvite(t, m.mgr, nid, client.TTL1DaySeconds)
	if mA.InviteID == mB.InviteID || mB.TTLSeconds != client.TTL1DaySeconds || mB.InviterRole != protocol.RoleAdmin {
		t.Fatalf("admin m invite replacement wrong: A=%+v B=%+v", mA, mB)
	}
	c.setRole(t, c.host, m, mID, protocol.RolePlayer)
	mC := qaInvite(t, m.mgr, nid, client.TTLPlayerSeconds)
	if mC.InviterRole != protocol.RolePlayer || mC.TTLSeconds != 600 {
		t.Fatalf("demoted m player invite wrong: %+v", mC)
	}
	c.setRole(t, c.host, m, mID, protocol.RoleAdmin)
	mD := qaInvite(t, m.mgr, nid, client.TTL3DaysSeconds)
	if mD.InviterRole != protocol.RoleAdmin || mD.TTLSeconds != 259200 || mD.Status != protocol.InviteStatusActive {
		t.Fatalf("re-promoted m admin invite wrong: %+v", mD)
	}

	// 另一管理员 n 自己的 active 邀请 X（对 m 不可见；对 n 自己可见）。
	nX := qaInvite(t, n.mgr, nid, client.TTL7DaysSeconds)
	if nX.InviterRole != protocol.RoleAdmin || nX.TTLSeconds != client.TTL7DaysSeconds {
		t.Fatalf("other admin n invite wrong: %+v", nX)
	}

	// ---- 玩家 p：P1(600) → 被 P2(600) 替换 → 升管理员使 P2 invalid → 管理员建 P3(7d) → 降回玩家使 P3 invalid → 玩家建 P4(600 active) ----
	pP1 := qaInvite(t, p.mgr, nid, client.TTLPlayerSeconds)
	pP2 := qaInvite(t, p.mgr, nid, client.TTLPlayerSeconds)
	c.setRole(t, c.host, p, pID, protocol.RoleAdmin)
	pP3 := qaInvite(t, p.mgr, nid, client.TTL7DaysSeconds)
	c.setRole(t, c.host, p, pID, protocol.RolePlayer)
	pP4 := qaInvite(t, p.mgr, nid, client.TTLPlayerSeconds)
	if pP1.InviteID == pP2.InviteID || pP3.InviterRole != protocol.RoleAdmin || pP4.InviterRole != protocol.RolePlayer || pP4.TTLSeconds != 600 {
		t.Fatalf("player p invite history setup wrong: P1=%+v P2=%+v P3=%+v P4=%+v", pP1, pP2, pP3, pP4)
	}
	const memberType = protocol.OwnerTypeMember
	wantM := []qaWantedInvite{
		{id: mA.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 604800},
		{id: mB.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 86400},
		{id: mC.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: mID, ttl: 600},
		{id: mD.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 259200},
		// 当前角色为玩家的 p 所创建的记录：管理员可见。
		{id: pP1.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP2.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP3.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: pID, ttl: 604800},
		{id: pP4.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
	}
	wantN := []qaWantedInvite{
		{id: nX.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: nID, ttl: 604800},
		// 另一管理员 n 看不到同为管理员的 m 的任何记录，只看得到自己的 X 与当前玩家 p 的记录。
		{id: pP1.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP2.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP3.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: pID, ttl: 604800},
		{id: pP4.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
	}
	wantP := []qaWantedInvite{
		{id: pP1.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP2.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP3.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: pID, ttl: 604800},
		{id: pP4.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
	}
	wantGuest := []qaWantedInvite{}
	wantHostAll := []qaWantedInvite{
		{id: hostInv.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: protocol.OwnerTypeHost, inviterRole: protocol.RoleHost, inviterID: "", ttl: 86400},
		{id: mA.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 604800},
		{id: mB.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 86400},
		{id: mC.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: mID, ttl: 600},
		{id: mD.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: mID, ttl: 259200},
		{id: nX.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: nID, ttl: 604800},
		{id: pP1.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP2.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
		{id: pP3.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: memberType, inviterRole: protocol.RoleAdmin, inviterID: pID, ttl: 604800},
		{id: pP4.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: memberType, inviterRole: protocol.RolePlayer, inviterID: pID, ttl: 600},
	}
	// 前提校验（设置阶段，允许事件传播）：房主视角已看到全部 10 条记录；这保证后续全部期望来自服务端真实历史。
	qaWaitFor(t, 10*time.Second, "host cache sees all 10 invite records before reconnect rounds", func() bool {
		recs, ok := c.host.mgr.Invites(nid)
		return ok && len(recs) == len(wantHostAll)
	})
	hRecs, ok := c.host.mgr.Invites(nid)
	if !ok {
		t.Fatal("host Invites() missing")
	}
	qaAssertInviteRecordsExact(t, "host setup view (all records)", hRecs, wantHostAll)

	type reconnectCase struct {
		label      string
		cl         *qaClient
		rounds     int
		role       protocol.Role
		want       []qaWantedInvite
		expectOwn  bool
		activeID   string
		activeCode string
	}
	cases := []reconnectCase{
		{label: "admin m", cl: m, rounds: 12, role: protocol.RoleAdmin, want: wantM, expectOwn: true, activeID: mD.InviteID, activeCode: mD.Code},
		{label: "player p", cl: p, rounds: 12, role: protocol.RolePlayer, want: wantP, expectOwn: true, activeID: pP4.InviteID, activeCode: pP4.Code},
		{label: "other admin n", cl: n, rounds: 4, role: protocol.RoleAdmin, want: wantN, expectOwn: true, activeID: nX.InviteID, activeCode: nX.Code},
		{label: "guest g", cl: g, rounds: 4, role: protocol.RoleGuest, want: wantGuest, expectOwn: false},
	}
	totalRounds := 0
	for _, rc := range cases {
		for round := 0; round < rc.rounds; round++ {
			totalRounds++
			// 重新打开（真实退出 → 新 Manager，一次性客户端语义）；WaitReady 返回后立即读取，无 sleep/轮询/Refresh。
			st := qaOneShotReconnectReady(t, rc.cl, nid)
			where := fmt.Sprintf("%s round %d immediately after WaitReady", rc.label, round)
			if st.MyRole != rc.role {
				t.Fatalf("%s: MyRole=%v, want %v (state=%s)", where, st.MyRole, rc.role, st.State)
			}
			qaAssertInviteRecordsExact(t, where+" Status().Invites", st.Invites, rc.want)
			list, ok := rc.cl.mgr.Invites(nid)
			if !ok {
				t.Fatalf("%s: Manager.Invites() not available", where)
			}
			qaAssertInviteRecordsExact(t, where+" Manager.Invites()", list, rc.want)
			// 当前可分享邀请码（OwnInvite/CurrentInvite 依赖同一初始邀请同步）：管理员/玩家为当前 active 码；访客为空。
			cur, curOK := rc.cl.mgr.CurrentInvite(nid)
			if rc.expectOwn {
				if !curOK || cur.InviteID != rc.activeID || cur.Code != rc.activeCode {
					t.Fatalf("%s: CurrentInvite = (%+v, ok=%v), want active invite %s", where, cur, curOK, qaShort(rc.activeID))
				}
				if cur.Status != protocol.InviteStatusActive {
					t.Fatalf("%s: CurrentInvite status=%q, want active", where, cur.Status)
				}
				if st.OwnInvite == nil || st.OwnInvite.InviteID != rc.activeID || st.OwnInvite.Code != rc.activeCode {
					t.Fatalf("%s: Status.OwnInvite = %+v, want active invite %s", where, st.OwnInvite, qaShort(rc.activeID))
				}
			} else {
				if curOK {
					t.Fatalf("%s: guest unexpectedly has CurrentInvite: %+v", where, cur)
				}
				if st.OwnInvite != nil {
					t.Fatalf("%s: guest unexpectedly has Status.OwnInvite: %+v", where, st.OwnInvite)
				}
			}
			// 原始 JSON 形态不包含任何邀请密钥/哈希字段：记录只应是元数据。
			raw, jerr := json.Marshal(st.Invites)
			if jerr != nil {
				t.Fatalf("%s: marshal invites: %v", where, jerr)
			}
			lower := strings.ToLower(string(raw))
			for _, forbidden := range []string{`"code"`, "key_hash", `"key"`} {
				if strings.Contains(lower, forbidden) {
					t.Fatalf("%s: Status().Invites JSON contains forbidden secret field %s", where, forbidden)
				}
			}
		}
	}
	t.Logf("LN-002 manager regressions passed: %d one-shot reopen→StartNetwork→WaitReady→immediate Status().Invites rounds across admin(m:%d)/player(p:%d)/other-admin(n:%d)/guest(g:%d); admin m sees 8 records (own 4 + current-player p 4, no host/other-admin), player p sees own 4, other admin n sees 5 (own X + p 4, no m/host), guest sees 0", totalRounds, 12, 12, 4, 4)
}

// qaGoToolPath 定位用于构建真实 CLI 二进制临时副本的 go 工具（GOROOT → PATH → 工作区 .tools；Windows 用 go.exe）。
func qaGoToolPath(t *testing.T, root string) string {
	t.Helper()
	exe := "go"
	if runtime.GOOS == "windows" {
		exe = "go.exe"
	}
	var candidates []string
	if gr := os.Getenv("GOROOT"); gr != "" {
		candidates = append(candidates, filepath.Join(gr, "bin", exe))
	}
	if p, err := exec.LookPath(exe); err == nil {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, filepath.Join(root, ".tools", "go", "bin", exe))
	for _, cand := range candidates {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	t.Skipf("go toolchain not found (checked GOROOT, PATH and .tools/go/bin); one-shot CLI subprocess test skipped")
	return ""
}

// qaBuildClientCLI 把 cmd/gamelink-client 编译到测试临时目录（不写入仓库、不替换任何已发布二进制）。
func qaBuildClientCLI(t *testing.T) string {
	t.Helper()
	root := qaRepoRoot(t)
	goExe := qaGoToolPath(t, root)
	name := "gamelink-client"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goExe, "build", "-trimpath", "-o", bin, "./cmd/gamelink-client")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build gamelink-client for subprocess test with %s: %v\n%s", goExe, err, tailLines(string(out), 20))
	}
	if info, serr := os.Stat(bin); serr != nil || info.Size() == 0 {
		t.Fatalf("built CLI binary missing/empty at %s: %v", bin, serr)
	}
	return bin
}

// TestQA02_LN002OneShotCLIInviteListSubprocess 用真实 OS 子进程（每次命令一个一次性 CLI 进程）独立回归 LN-002。
func TestQA02_LN002OneShotCLIInviteListSubprocess(t *testing.T) {
	bin := qaBuildClientCLI(t)
	env := newQAEnv(t, nil)

	// run 启动一个全新的 CLI 进程；--json/--timeout 为全局参数（置于命令之前）。
	run := func(dir string, jsonOut bool, args ...string) (stdout, stderr string, code int) {
		t.Helper()
		full := []string{"--data-dir", dir, "--timeout", "30"}
		if jsonOut {
			full = append(full, "--json")
		}
		full = append(full, args...)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, full...)
		var out, errb bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errb
		err := cmd.Run()
		if ctx.Err() != nil {
			t.Fatalf("CLI subprocess timed out/canceled: %v args=%v ctxErr=%v stderr=%s", err, args, ctx.Err(), tailLines(errb.String(), 8))
		}
		if err == nil {
			return out.String(), errb.String(), 0
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out.String(), errb.String(), ee.ExitCode()
		}
		t.Fatalf("CLI subprocess failed to run: %v args=%v stderr=%s", err, args, tailLines(errb.String(), 8))
		return "", "", -1
	}
	must := func(what, dir string, args ...string) string {
		t.Helper()
		out, errOut, code := run(dir, true, args...)
		if code != 0 {
			t.Fatalf("CLI %s failed: args=%v exit=%d stdout=%q stderr=%q", what, args, code, tailLines(out, 8), tailLines(errOut, 8))
		}
		return out
	}
	decode := func(what, raw string, v any) {
		t.Helper()
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			t.Fatalf("decode CLI %s JSON output: %v\noutput tail:\n%s", what, err, tailLines(raw, 12))
		}
	}

	// ---- CLI 版本：真实子进程报告 client/CLI 2.0.6 且协议仍为 gamelink/2 ----
	if out, errOut, code := run("", false, "version"); code != 0 {
		t.Fatalf("CLI version (text) exit=%d stdout=%q stderr=%q", code, out, errOut)
	} else if got := strings.TrimSpace(out); got != "gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)" {
		t.Fatalf("CLI version (text) = %q, want %q", got, "gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)")
	}
	var vjson map[string]any
	decode("version --json", must("version --json", "", "version"), &vjson)
	if vjson["version"] != "2.0.6" || vjson["alpn"] != "gamelink/2" || vjson["protocol"] != float64(2) {
		t.Fatalf("CLI version --json = %v, want version=2.0.6 alpn=gamelink/2 protocol=2", vjson)
	}

	hostDir := filepath.Join(t.TempDir(), "host")
	memberDir := filepath.Join(t.TempDir(), "member")
	for _, d := range []string{hostDir, memberDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// ---- 房主：host add → trust（先探测 exit3，再确认）→ create ----
	var hi client.HostInfo
	decode("host add", must("host add", hostDir, "host", "add", "--server", env.addr, "--host-key", env.hostKey), &hi)
	if hi.ServerAddress != env.addr || !hi.HasHostKey || hi.FingerprintPinned {
		t.Fatalf("host add output wrong: %+v", hi)
	}
	if out, errOut, code := run(hostDir, true, "host", "trust", "--server", env.addr); code != 3 {
		t.Fatalf("host trust probe exit=%d want 3 stdout=%q stderr=%q", code, tailLines(out, 6), tailLines(errOut, 6))
	}
	_ = must("host trust confirm", hostDir, "host", "trust", "--server", env.addr, "--fingerprint", env.fp.String(), "--yes")
	var hst client.NetworkStatus
	decode("host create", must("host create", hostDir, "host", "create", "--server", env.addr, "--name", "QA-LN002-CLI"), &hst)
	nid := hst.NetworkID
	if len(nid) != 32 || hst.State != client.StateOnline || !hst.Connected || hst.MyRole != protocol.RoleHost {
		t.Fatalf("host create status wrong: nid=%q state=%s connected=%v role=%v", nid, hst.State, hst.Connected, hst.MyRole)
	}

	// ---- 房主首枚邀请 H；成员独立进程 import 为访客 ----
	var hostInv client.InviteResult
	decode("host invite new", must("host invite new", hostDir, "invite", "new", "--network", nid, "--ttl", "1d"), &hostInv)
	if !strings.HasPrefix(hostInv.Code, "GLI2-") || hostInv.InviterRole != protocol.RoleHost || hostInv.TTLSeconds != 86400 {
		t.Fatalf("host invite new wrong: role=%v ttl=%d", hostInv.InviterRole, hostInv.TTLSeconds)
	}
	var mst client.NetworkStatus
	decode("member import", must("member import", memberDir, "import", hostInv.Code), &mst)
	mid := mst.MyMemberID
	if len(mid) != 32 || mst.MyRole != protocol.RoleGuest || mst.State != client.StateOnline || !mst.Connected {
		t.Fatalf("member import status wrong: mid=%q role=%v state=%s connected=%v", mid, mst.MyRole, mst.State, mst.Connected)
	}
	// ImportInvite 返回（WaitReady 就绪）时访客的可见邀请已同步：访客无自己的记录 → 空列表（不泄漏房主记录）。
	if len(mst.Invites) != 0 {
		t.Fatalf("guest ImportInvite immediate Invites = %s, want empty", qaInviteRecordsDigest(mst.Invites))
	}

	// ---- 房主把成员升为管理员；成员两个独立进程生成 A(7d)、B(1d)（A 被替换）----
	var promoted client.NetworkStatus
	decode("host promote admin", must("host promote admin", hostDir, "member", "role", "--network", nid, "--member", mid, "--role", "admin"), &promoted)
	if mem, ok := promoted.FindMember(mid); !ok || mem.Role != protocol.RoleAdmin {
		t.Fatalf("host snapshot after promote missing admin responder: %+v", promoted.Snapshot.Members)
	}
	var invA, invB client.InviteResult
	decode("admin invite new A(7d)", must("admin invite new A(7d)", memberDir, "invite", "new", "--network", nid, "--ttl", "7d"), &invA)
	decode("admin invite new B(1d)", must("admin invite new B(1d)", memberDir, "invite", "new", "--network", nid, "--ttl", "1d"), &invB)
	if invA.InviterRole != protocol.RoleAdmin || invA.TTLSeconds != 604800 || invB.InviterRole != protocol.RoleAdmin || invB.TTLSeconds != 86400 || invA.InviteID == invB.InviteID || invA.Code == invB.Code {
		t.Fatalf("admin invite A/B wrong: A=%v/%d id=%s B=%v/%d id=%s", invA.InviterRole, invA.TTLSeconds, qaShort(invA.InviteID), invB.InviterRole, invB.TTLSeconds, qaShort(invB.InviteID))
	}

	// readInvites 启动一个全新的 CLI 一次性进程执行 `invite list --network nid --json` 并解析记录（含密钥字段防泄漏检查）。
	readInvites := func(who string, round int) []protocol.InviteRecord {
		t.Helper()
		raw := must(fmt.Sprintf("%s invite list round %d", who, round), memberDir, "invite", "list", "--network", nid)
		lower := strings.ToLower(raw)
		for _, forbidden := range []string{`"code"`, "key_hash", `"key"`} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s one-shot invite list round %d raw JSON contains forbidden secret field %s: %s", who, round, forbidden, tailLines(raw, 8))
			}
		}
		var recs []protocol.InviteRecord
		decode(fmt.Sprintf("%s invite list round %d", who, round), raw, &recs)
		return recs
	}

	// ---- 管理员视角：5 个全新一次性子进程均立即得到自己的 A(replaced)+B(active)，不含房主 H 或他人记录 ----
	wantAdmin := []qaWantedInvite{
		{id: invA.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 604800},
		{id: invB.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 86400},
	}
	for round := 0; round < 5; round++ {
		recs := readInvites("admin", round)
		qaAssertInviteRecordsExact(t, fmt.Sprintf("one-shot CLI subprocess admin invite list round %d", round), recs, wantAdmin)
	}
	var curAdmin client.InviteResult
	decode("admin invite show", must("admin invite show", memberDir, "invite", "show", "--network", nid), &curAdmin)
	if curAdmin.InviteID != invB.InviteID || curAdmin.Code != invB.Code {
		t.Fatalf("admin one-shot invite show = id %s, want current active B %s", qaShort(curAdmin.InviteID), qaShort(invB.InviteID))
	}

	// ---- 房主降成员为玩家：B → invalid/role_changed；成员以独立进程生成 C(600 active) ----
	var demoted client.NetworkStatus
	decode("host demote player", must("host demote player", hostDir, "member", "role", "--network", nid, "--member", mid, "--role", "player"), &demoted)
	if mem, ok := demoted.FindMember(mid); !ok || mem.Role != protocol.RolePlayer {
		t.Fatalf("host snapshot after demote missing player responder: %+v", demoted.Snapshot.Members)
	}
	var invC client.InviteResult
	decode("player invite new C(600)", must("player invite new C(600)", memberDir, "invite", "new", "--network", nid, "--ttl", "600"), &invC)
	if invC.InviterRole != protocol.RolePlayer || invC.TTLSeconds != 600 || invC.Status != protocol.InviteStatusActive || invC.InviteID == invB.InviteID {
		t.Fatalf("player invite C wrong: role=%v ttl=%d status=%q id=%s", invC.InviterRole, invC.TTLSeconds, invC.Status, qaShort(invC.InviteID))
	}

	// ---- 玩家视角：6 个全新一次性子进程均立即得到自己的 A(replaced)+B(invalid/role_changed)+C(active) ----
	wantPlayer := []qaWantedInvite{
		{id: invA.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 604800},
		{id: invB.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 86400},
		{id: invC.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RolePlayer, inviterID: mid, ttl: 600},
	}
	for round := 0; round < 6; round++ {
		recs := readInvites("player", round)
		qaAssertInviteRecordsExact(t, fmt.Sprintf("one-shot CLI subprocess player invite list round %d", round), recs, wantPlayer)
	}
	var curPlayer client.InviteResult
	decode("player invite show", must("player invite show", memberDir, "invite", "show", "--network", nid), &curPlayer)
	if curPlayer.InviteID != invC.InviteID || curPlayer.Code != invC.Code {
		t.Fatalf("player one-shot invite show = id %s, want current active C %s", qaShort(curPlayer.InviteID), qaShort(invC.InviteID))
	}

	// ---- 房主视角（独立子进程）：全部 4 条（自己的 H active + 成员 A/B/C），证明成员视角缺失的 H 确实存在且未泄漏给成员 ----
	var hostRecs []protocol.InviteRecord
	decode("host invite list", must("host invite list", hostDir, "invite", "list", "--network", nid), &hostRecs)
	wantHost := []qaWantedInvite{
		{id: hostInv.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: protocol.OwnerTypeHost, inviterRole: protocol.RoleHost, ttl: 86400},
		{id: invA.InviteID, status: protocol.InviteStatusReplaced, invalidReason: protocol.InviteReasonReplaced, inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 604800},
		{id: invB.InviteID, status: protocol.InviteStatusInvalid, invalidReason: protocol.InviteReasonRoleChanged, inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RoleAdmin, inviterID: mid, ttl: 86400},
		{id: invC.InviteID, status: protocol.InviteStatusActive, invalidReason: "", inviterType: protocol.OwnerTypeMember, inviterRole: protocol.RolePlayer, inviterID: mid, ttl: 600},
	}
	qaAssertInviteRecordsExact(t, "one-shot CLI subprocess host invite list (all records)", hostRecs, wantHost)

	t.Logf("LN-002 real CLI subprocess regressions passed: binary built to temp dir; one-shot `invite list --json` admin×5 = A(replaced)+B(active) (excludes host H), player×6 = A(replaced)+B(invalid/role_changed)+C(active), host×1 sees all 4; `invite show --json` admin/player current codes match; raw JSON has no code/key/hash fields; CLI version 2.0.6 gamelink/2")
}
