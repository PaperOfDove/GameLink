package client

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/invite"
)

// TestAutoReconnectAfterStatefulServerRestart 覆盖带 state_file 的服务端重启（验收 t11 邻近场景）：
// 房主与已加入成员都应无需人工干预自动重连；成员凭设备身份 MEMBER_RESUME 成功（member_id 不变），
// 房间/服务/邀请码保持，回环监听与 TCP 中继恢复。
func TestAutoReconnectAfterStatefulServerRestart(t *testing.T) {
	env := newTestServer(t, true, nil) // 启用 state_file
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "有状态重启网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMemberWith(t, inv.Code, "有状态成员", nil)
	mnid := mp.NetworkID.String()
	oldMID := mp.MemberID
	logs := collectEvents(member)

	// 先确认中继可用。
	c := dialLoopback(t, mp.LoopbackIP, ext)
	if _, err := c.Write([]byte("before-restart")); err != nil {
		t.Fatalf("write before restart: %v", err)
	}
	if got := readFullTimeout(t, c, len("before-restart"), 5*time.Second); string(got) != "before-restart" {
		t.Fatalf("echo before restart: %q", got)
	}
	_ = c.Close()

	// 优雅停机（GOING_AWAY）→ 两端进入自动重连 → 同地址、同 state_file 重启。
	if err := env.srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("server shutdown: %v", err)
	}
	waitFor(t, 8*time.Second, "member reconnecting after shutdown", func() bool {
		st, ok := member.Status(mnid)
		return ok && (st.State == StateReconnecting || st.State == StateConnecting) && !st.Connected
	})
	restartServerAtKeepState(t, env)

	waitFor(t, 15*time.Second, "host auto reconnects after stateful restart", func() bool {
		st, ok := host.Status(nid)
		return ok && st.State == StateOnline && st.Connected && st.HostOnline
	})
	// 成员自动恢复：仍使用原设备身份（MEMBER_RESUME 成功，member_id 不变，不新建成员记录）。
	waitFor(t, 15*time.Second, "member auto-resumes after stateful restart", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateOnline && st.Connected && st.HostOnline && st.MemberID == oldMID.String() && len(st.Services) == 1 && st.Services[0].Listening
	})
	// 若失败，输出成员状态与事件便于定位（仅在真正失败时触发）。
	if st, ok := member.Status(mnid); !ok || st.State != StateOnline || !st.HostOnline {
		var sb strings.Builder
		for i, ev := range logs.snapshotFor(mnid) {
			code, state := "", ""
			if ev.Status != nil {
				code, state = ev.Status.ErrorCode, string(ev.Status.State)
			}
			sb.WriteString(" ev[")
			sb.WriteString(string(rune('0' + i%10)))
			sb.WriteString("]=" + string(ev.Type) + "/" + state + "/" + code + "/" + ev.Message)
		}
		t.Fatalf("member status after stateful restart: %+v events:%s", st, sb.String())
	}
	// 房主仍是同一房间、同一成员记录在线。
	waitFor(t, 5*time.Second, "host sees member online with original id", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].MemberID == oldMID && ms[0].Online
	})
	// 回环中继恢复可用。
	c = dialLoopback(t, mp.LoopbackIP, ext)
	if _, err := c.Write([]byte("after-stateful-restart")); err != nil {
		t.Fatalf("write after restart: %v", err)
	}
	if got := readFullTimeout(t, c, len("after-stateful-restart"), 6*time.Second); string(got) != "after-stateful-restart" {
		t.Fatalf("echo after restart: %q", got)
	}
	_ = c.Close()
	if logs.hasState(mnid, StateError) {
		t.Fatalf("unexpected StateError during stateful restart recovery")
	}
	// 邀请码未变（同一邀请码仍可重新编码并经新设备验证有效）。
	cur, err := host.CurrentInvite(nid)
	if err != nil || cur.Code != inv.Code {
		t.Fatalf("invite changed across stateful restart: err=%v same=%v", err, cur.Code == inv.Code)
	}
}

// TestMemberHostOnlineNotStaleAfterStatefulRestart 是成员运行态修订基线竞态的回归（QA07 场景）：
// 带 state_file 的服务端重启后，房主与成员同时自动重连；若房主的 ROOM_OPEN 广播（revision 更高、
// host_online=true）在成员认证响应之后、事件回放之前到达，运行态必须先以认证快照建立修订基线再
// 回放事件，否则会把更高的修订覆盖回认证快照的旧值，使成员永久显示“房主离线”。
// 场景复刻：成员 Manager 同时持有房主服务器档案（TOFU 已固定），房主先离线再上线，随后服务端带状态重启。
func TestMemberHostOnlineNotStaleAfterStatefulRestart(t *testing.T) {
	for round := 1; round <= 3; round++ {
		round := round
		t.Run(fmt.Sprintf("round-%d", round), func(t *testing.T) {
			env := newTestServer(t, true, nil)
			echoPort, _ := startTCPEcho(t)
			host, np := newTestHost(t, env, "qa7-like")
			nid := np.NetworkID.String()
			ext := freeTCPPort(t)
			_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)

			// 成员 Manager 像真实设备一样也保存房主服务器档案（TOFU 已固定），再导入邀请码。
			m, err := NewManager(fastOptions(filepath.Join(t.TempDir(), "member")))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = m.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
				t.Fatal(err)
			}
			fp, err := m.ProbeHostFingerprint(ctx, env.addr)
			if err != nil {
				t.Fatal(err)
			}
			if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
				t.Fatal(err)
			}
			mp, err := m.ImportInvite(ctx, inv.Code, ImportOptions{DeviceName: "qa7-device"})
			if err != nil {
				t.Fatal(err)
			}
			mnid := mp.NetworkID.String()
			oldMID := mp.MemberID
			logs := collectEvents(m)

			// 房主离线 → 重新上线：成员保持在线并观察到 host_online 变化。
			if err := host.StopNetwork(nid); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 5*time.Second, "host offline observed", func() bool {
				st, ok := m.Status(mnid)
				return ok && !st.HostOnline
			})
			if err := host.ConnectNetwork(ctx, nid); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 6*time.Second, "host back online observed", func() bool {
				st, ok := m.Status(mnid)
				return ok && st.HostOnline && st.State == StateOnline
			})

			// 带 state_file 的服务端停机 → 同地址同状态文件重启；两端均自动重连。
			if err := env.srv.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			restartServerAtKeepState(t, env)
			waitFor(t, 15*time.Second, "host auto reconnects", func() bool {
				st, ok := host.Status(nid)
				return ok && st.State == StateOnline && st.Connected
			})
			waitFor(t, 15*time.Second, "member recovers online with host_online=true and original member_id", func() bool {
				st, ok := m.Status(mnid)
				return ok && st.State == StateOnline && st.Connected && st.HostOnline && st.MemberID == oldMID.String()
			})
			// 回环中继恢复可用。
			c := dialLoopback(t, mp.LoopbackIP, ext)
			if _, err := c.Write([]byte("after-restart")); err != nil {
				t.Fatalf("write: %v", err)
			}
			if got := readFullTimeout(t, c, len("after-restart"), 6*time.Second); string(got) != "after-restart" {
				t.Fatalf("echo after restart = %q", got)
			}
			_ = c.Close()
			if logs.hasState(mnid, StateError) {
				t.Fatal("unexpected StateError during recovery")
			}
		})
	}
}
