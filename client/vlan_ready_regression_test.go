package client

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestVLANActiveVisibilityNotAheadOfRelayReady 是 LN-R025-03（v0.2.6）的确定性回归：
// “公开的 VLANStatus.Active=true / SendVLANPacket 可见性”绝不早于“当前连接的 relay 数据面已武装可收发”。
//
// 修复前 refreshVLANRelay 先调用 vlanActiveLeaseFor（发布活动代次 → VLANStatus.Active 立即可见），释放
// Manager 锁后才调用 relay.setVLANLease 武装 relay 的 vlanActive/重组器。高负载下 goroutine 可在这两步
// 之间被抢占：测试/桌面观察到 Active=true 后发出的首个 QUIC DATAGRAM 到达对端 relay 时 vlanActive 仍为 nil，
// 被 handleVLANDatagram 静默丢弃且不计入 ReceiveDropped；DATAGRAM 不可靠不重传，单包等待即 8s 超时。
//
// 本测试通过包内测试钩子 Options.testHooks.beforeRelayArm 在“新活动租约已计算、relay 尚未武装”的临界点
// （修复后该钩子运行在 armVLANDataPlane 的 Manager 锁临界区内）确定性停住管理员重连，然后同时验证：
//  1. 此刻读取 admin.mgr.VLANStatus(nid) 不得返回 Active=true（允许：被同一 Manager 锁阻塞直到武装完成，
//     或返回 Active=false；两种都满足“Active 不早于就绪”，仅拒绝 Active=true）；
//  2. 此刻房主立即调用 SendVLANPacket 发出单包（不重试）：修复后该调用必须等待同一把 Manager 锁，直到
//     admin 的 relay 已武装后才真正发出；admin 的收集器必须收到该包（若 Active 提前可见且发送未被阻塞，
//     包会在 relay 武装前到达并被丢弃，随后 ac.waitExact 超时失败）。
//
// 不使用固定 sleep 作为同步：主同步点是 beforeRelayArm 发出的 entered 信号与 release 通道；对状态读取的
// 150ms 仅用于断言“不得提前返回 Active=true”（读取被阻塞时超时后继续放行，不参与成功路径同步）。
func TestVLANActiveVisibilityNotAheadOfRelayReady(t *testing.T) {
	env := newTestServer(t, nil)
	host := newTestClient(t, env, newFP("test/vlan-ready-host"), "HostReadyPC")
	host.setupHost()
	hst := host.createHostNetwork("就绪网络")
	nid := hst.NetworkID
	c := &cluster{env: env, host: host, nid: nid, hst: hst}
	waitVLANReady(t, host.mgr, nid)

	var hookArmed atomic.Bool
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var hookCalls atomic.Int32
	adminHooks := &testHooks{beforeRelayArm: func(protocol.NetworkID) {
		hookCalls.Add(1)
		// 初始加入/首次上线的租约激活直接放行；仅测试显式置位后的重连激活停住（release 关闭后立即放行）。
		if !hookArmed.Load() {
			return
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
	}}
	admin := newTestClientWithHooks(t, env, newFP("test/vlan-ready-admin"), "AdminReadyPC", adminHooks)
	admin.importInvite(c.newInvite(t, TTL1DaySeconds).Code)
	waitOnline(t, host.mgr, nid)
	adminMID := vlanMyMemberID(t, admin, nid)
	waitForMemberInSnapshot(t, host.mgr, nid, adminMID, 4*time.Second, "host sees admin before SetMemberRole", nil)
	c.setRole(t, admin, adminMID, protocol.RoleAdmin)
	waitVLANReady(t, admin.mgr, nid)

	ctx := vlanCtx(t)
	vs, err := host.mgr.CreateVLANRoom(ctx, nid, roomInputMain())
	if err != nil {
		t.Fatalf("create VLAN room: %v", err)
	}
	rid := vs.Rooms[0].RoomID.String()
	hvs, err := host.mgr.JoinVLANAuto(ctx, nid, rid)
	if err != nil || hvs.MyLease == nil || hvs.MyLease.IP != "10.42.0.10" {
		t.Fatalf("host JoinVLANAuto: lease=%+v err=%v", hvs.MyLease, err)
	}
	avs, err := admin.mgr.JoinVLANStatic(ctx, nid, rid, "10.42.0.100")
	if err != nil || avs.MyLease == nil || avs.MyLease.IP != "10.42.0.100" {
		t.Fatalf("admin JoinVLANStatic: lease=%+v err=%v", avs.MyLease, err)
	}
	waitVLANActive(t, host.mgr, nid)
	waitVLANActive(t, admin.mgr, nid)
	ac := newVLANCollector(t, admin.mgr)

	// 管理员离线（StopNetwork 同步等待旧成员会话退出并清空 VLAN 状态），随后重新上线：模拟外部复测
	// “成员重连后 admin receives data after resume”的同一就绪边界。
	if err := admin.mgr.StopNetwork(nid); err != nil {
		t.Fatalf("admin StopNetwork: %v", err)
	}
	waitVLANStatus(t, admin.mgr, nid, vlanTestTimeout, "admin VLAN inactive while offline", func(v VLANStatus) bool {
		return !v.Connected && !v.Synced && !v.Active
	})
	if ep := clientConnEpoch(admin.mgr, nid); ep != 0 {
		t.Fatalf("admin connection epoch after StopNetwork = %d, want 0 (no active session)", ep)
	}
	callsBefore := hookCalls.Load()
	hookArmed.Store(true)
	connectErr := make(chan error, 1)
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		connectErr <- admin.mgr.ConnectNetwork(cctx, nid)
	}()

	// 同步点 1：管理员重连到达“新活动租约已计算、relay 尚未武装”的临界点（修复后持有 Manager 状态锁）。
	// ConnectNetwork 在 onNetworkOnline 置 StateOnline 后即可返回，而触发 hook 的 vlanAfterOnline 紧随其后，
	// 因此收到 connectErr 不代表越界：继续等待 entered；只有在超时前始终未进入临界点才失败。
	var connectRes error
	connectDone := false
	deadline := time.After(vlanTestTimeout)
waitEntered:
	for {
		select {
		case <-entered:
			break waitEntered
		case err := <-connectErr:
			connectDone, connectRes = true, err
		case <-deadline:
			t.Fatalf("admin VLAN data-plane readiness boundary was never reached (connectDone=%v connectErr=%v hook calls before=%d after=%d)", connectDone, connectRes, callsBefore, hookCalls.Load())
		}
	}
	if calls := hookCalls.Load(); calls <= callsBefore {
		t.Fatalf("beforeRelayArm hook calls = %d, want > %d", calls, callsBefore)
	}

	// 断言 1：relay 尚未武装时，公开 VLANStatus 不得报告 Active=true。
	statusCh := make(chan VLANStatus, 1)
	go func() {
		got, _ := admin.mgr.VLANStatus(nid)
		statusCh <- got
	}()
	select {
	case got := <-statusCh:
		if got.Active {
			close(release)
			if !connectDone {
				<-connectErr
			}
			t.Fatalf("VLANStatus.Active=true observed before the reconnect relay data plane was armed (synced=%v connected=%v myLease=%v)", got.Synced, got.Connected, got.MyLease != nil)
		}
		// Active=false：实现选择在 relay 武装完成后才发布 Active，同样满足“可见性不早于就绪”。
	case <-time.After(150 * time.Millisecond):
		// 读取被 armVLANDataPlane 的同一 Manager 临界区阻塞直到 relay 武装完成：满足同锁原子发布语义。
	}

	// 断言 2：此刻房主立即发送单包（不重试）。正确实现下 SendVLANPacket 必须等待同一 Manager 锁，直到管理员
	// 的新 relay 已武装后才发出，数据报必然可被接收；修复前 Active 已可见、发送不被阻塞，包会在 relay 武装前
	// 到达并静默丢弃（QUIC DATAGRAM 不重传，ac.waitExact 将超时）。
	pkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.100", []byte("ready-before-active"))
	sendErr := make(chan error, 1)
	go func() { sendErr <- host.mgr.SendVLANPacket(nid, pkt) }()
	// 放行临界区：relay.setVLANLease 武装数据面后释放 Manager 锁，随后 ConnectNetwork/SendVLANPacket 继续。
	close(release)
	if !connectDone {
		select {
		case err := <-connectErr:
			if err != nil {
				t.Fatalf("admin ConnectNetwork after releasing relay-arm boundary: %v", err)
			}
		case <-time.After(vlanTestTimeout):
			t.Fatalf("admin ConnectNetwork did not complete after releasing relay-arm boundary")
		}
	} else if connectRes != nil {
		t.Fatalf("admin ConnectNetwork failed: %v", connectRes)
	}
	select {
	case err := <-sendErr:
		if err != nil {
			t.Fatalf("host SendVLANPacket at readiness boundary: %v", err)
		}
	case <-time.After(vlanTestTimeout):
		t.Fatalf("host SendVLANPacket did not complete after releasing relay-arm boundary")
	}
	got := ac.waitExact(t, vlanTestTimeout, pkt, "admin receives first packet sent at resume readiness boundary")
	if got.SrcIP != "10.42.0.10" || got.DstIP != "10.42.0.100" || got.RoomID != rid {
		t.Fatalf("delivered packet metadata wrong: %+v", got)
	}
	restored := waitVLANActive(t, admin.mgr, nid)
	if restored.MyLease == nil || restored.MyLease.IP != "10.42.0.100" || !restored.Synced || !restored.Connected {
		t.Fatalf("admin VLAN status after resume wrong: %+v", restored)
	}
	// 数据面已武装后不会因旧代次被丢弃：队列/统计中不应出现接收丢弃，且后续再次发送可正常交付。
	ds, _ := admin.mgr.VLANDataStats(nid)
	if ds.ReceiveDropped != 0 {
		t.Fatalf("admin VLAN receive drops = %d, want 0 after ready boundary: %+v", ds.ReceiveDropped, ds)
	}
	second := makeTestIPv4(t, "10.42.0.10", "10.42.0.100", []byte("after-ready-boundary"))
	if err := host.mgr.SendVLANPacket(nid, second); err != nil {
		t.Fatalf("host SendVLANPacket after readiness boundary: %v", err)
	}
	ac.waitExact(t, vlanTestTimeout, second, "admin receives subsequent packet after resume")
}
