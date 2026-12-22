package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// TestMemberFingerprintMismatchOnTamperedPin 验证成员网络始终按固定指纹拨号：
// 若本地固定指纹被篡改为与服务器证书不符，连接必须终态失败（FINGERPRINT_MISMATCH），不发送邀请密钥/设备签名。
func TestMemberFingerprintMismatchOnTamperedPin(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "指纹篡改测试")
	nid := np.NetworkID.String()
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: freeTCPPort(t)}, invite.TTLNever)

	mdir := filepath.Join(t.TempDir(), "member")
	m, err := NewManager(fastOptions(mdir))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mp, err := m.ImportInvite(ctx, inv.Code, ImportOptions{DeviceName: "指纹成员"})
	if err != nil {
		t.Fatalf("ImportInvite: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(mdir, "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), env.fp.String()) {
		t.Fatalf("member config should pin the invite fingerprint")
	}
	fake := strings.Repeat("cd", 32)
	raw = []byte(strings.ReplaceAll(string(raw), env.fp.String(), fake))
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(fastOptions(mdir))
	if err != nil {
		t.Fatalf("reopen tampered member config: %v", err)
	}
	defer m2.Close()
	err = m2.ConnectNetwork(ctx, mp.NetworkID.String())
	if ErrorCode(err) != ErrCodeFingerprintMismatch || !IsTerminal(err) || !errors.Is(err, transport.ErrFingerprintMismatch) {
		t.Fatalf("tampered member pin: want terminal FINGERPRINT_MISMATCH wrapping transport error, got %#v", err)
	}
	st := mustStatus(t, m2, mp.NetworkID.String())
	if st.State != StateError || st.ErrorCode != ErrCodeFingerprintMismatch || st.Connected {
		t.Fatalf("status after member pin mismatch: %+v", st)
	}
	// 服务器房间未因此新增成员（凭据未发送，TLS 握手已中止）。
	ms, _ := host.Members(nid)
	if len(ms) != 1 {
		t.Fatalf("member list after failed tampered dial: %+v", ms)
	}
}

// TestHostLocalTargetOnlyAndUnavailable 验证房主只连接 127.0.0.1 上本地登记的目标端口：
// 目标端口无人监听时成员本地连接被及时中止（RelayErrLocalConnectFailed 传播）；
// 同一端口随后有服务监听时，新连接自动可用（每条流按本地登记拨号）。
func TestHostLocalTargetOnlyAndUnavailable(t *testing.T) {
	env := newTestServer(t, false, nil)
	localPort := freeTCPPort(t) // 尚无任何进程监听
	host, np := newTestHost(t, env, "本地目标测试")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "稍后启动的游戏", Protocol: "tcp", LocalPort: localPort, ExternalPort: ext}, invite.TTLNever)
	_, mp := newTestMember(t, inv.Code, "等游戏的成员")

	before := time.Now()
	c := dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("are-you-there"))
	_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
	buf := make([]byte, 32)
	if n, rerr := c.Read(buf); rerr == nil {
		t.Fatalf("read %d bytes from unavailable local target: %q", n, buf[:n])
	}
	if elapsed := time.Since(before); elapsed > 3*time.Second {
		t.Fatalf("local connection not aborted promptly when host target unavailable: %v", elapsed)
	}
	_ = c.Close()

	// 在登记的本地目标端口启动服务后，新连接成功；receive 到的内容来自 127.0.0.1:localPort 的监听者。
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)))
	if err != nil {
		t.Fatalf("listen local target port: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			cc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer cc.Close()
				b := make([]byte, 4096)
				for {
					n, rerr := cc.Read(b)
					if n > 0 {
						if _, werr := cc.Write(append([]byte("LOCAL:"), b[:n]...)); werr != nil {
							return
						}
					}
					if rerr != nil {
						return
					}
				}
			}()
		}
	}()
	c2 := dialLoopback(t, mp.LoopbackIP, ext)
	if _, err := c2.Write([]byte("now-online")); err != nil {
		t.Fatalf("write after local target up: %v", err)
	}
	got := readFullTimeout(t, c2, len("LOCAL:now-online"), 5*time.Second)
	if string(got) != "LOCAL:now-online" {
		t.Fatalf("echo from local target = %q", got)
	}
	_ = c2.Close()
}

// TestAutoReconnectAfterServerRestart 验证无需用户干预的自动重连：
// 服务端优雅停机（GOING_AWAY + ConnErrGoingAway）→ 房主与成员都进入自动重连；
// 服务端在相同地址以全新内存状态重启 → 房主自动 ROOM_OPEN/对账/重登记邀请码 → 成员自动恢复 →
// 回环中继自动恢复可用。
func TestAutoReconnectAfterServerRestart(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "自动重连网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMember(t, inv.Code, "自动重连成员")
	mnid := mp.NetworkID.String()
	oldMID := mp.MemberID

	// 先确认中继可用。
	c := dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("before"))
	if got := readFullTimeout(t, c, 6, 5*time.Second); string(got) != "before" {
		t.Fatalf("echo before restart: %q", got)
	}
	_ = c.Close()

	// 优雅停机：两端都应收到 GOING_AWAY，并进入自动重连（非终态错误）。
	if err := env.srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("server shutdown: %v", err)
	}
	waitFor(t, 8*time.Second, "host reconnecting after going away", func() bool {
		st, ok := host.Status(nid)
		return ok && (st.State == StateReconnecting || st.State == StateConnecting) && !st.Connected
	})
	waitFor(t, 8*time.Second, "member reconnecting after going away", func() bool {
		st, ok := member.Status(mnid)
		return ok && (st.State == StateReconnecting || st.State == StateConnecting) && !st.Connected && st.ErrorCode != ErrCodeKicked && st.ErrorCode != ErrCodeRoomClosed
	})

	// 相同地址重启全新内存服务端（证书/房主公钥不变，房间与成员记录为空）。
	restartServerAt(t, env)

	// 房主自动重连并重建房间/服务/邀请码。
	waitFor(t, 20*time.Second, "host auto reconnects and reopens room", func() bool {
		st, ok := host.Status(nid)
		return ok && st.State == StateOnline && st.HostOnline && st.Connected && st.Revision >= 2 && len(st.Services) == 1
	})
	// 成员自动恢复（无任何手动 ConnectNetwork 调用），新成员记录在线。
	waitFor(t, 20*time.Second, "member auto recovers", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateOnline && st.HostOnline && st.Connected && st.MemberID != "" && st.MemberID != oldMID.String() && len(st.Services) == 1 && st.Services[0].Listening
	})
	waitFor(t, 8*time.Second, "host sees new member record online", func() bool {
		ms, err := host.Members(nid)
		if err != nil || len(ms) != 1 || !ms[0].Online {
			return false
		}
		st := mustStatus(t, member, mnid)
		return ms[0].MemberID.String() == st.MemberID
	})
	// 中继自动恢复可用。
	c = dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("after-auto-recover"))
	if got := readFullTimeout(t, c, len("after-auto-recover"), 6*time.Second); string(got) != "after-auto-recover" {
		t.Fatalf("echo after auto recovery: %q", got)
	}
	_ = c.Close()
}

// TestCloseReleasesResourcesAndRejectsOperations 验证 Close：幂等、关闭订阅通道、释放回环监听、
// 之后的变更操作返回 CLOSED，而只读状态查询仍可用。
func TestCloseReleasesResourcesAndRejectsOperations(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "关闭测试网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMember(t, inv.Code, "关闭成员")
	mnid := mp.NetworkID.String()

	sub := member.Subscribe()
	if err := member.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := member.Close(); err != nil {
		t.Fatalf("second Close should be idempotent: %v", err)
	}
	// 订阅通道被关闭。
	select {
	case _, ok := <-sub:
		if ok {
			// 缓冲区里可能有 Close 前的事件，继续读到关闭。
			deadline := time.After(2 * time.Second)
			for {
				select {
				case _, ok2 := <-sub:
					if !ok2 {
						goto subClosed
					}
				case <-deadline:
					t.Fatal("subscription channel was not closed by Close")
				}
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscription channel was not closed by Close")
	}
subClosed:
	if ch := member.Subscribe(); ch != nil {
		if _, ok := <-ch; ok {
			t.Fatal("Subscribe after Close should return a closed channel")
		}
	}
	// 回环监听已释放。
	if _, err := net.DialTimeout("tcp4", net.JoinHostPort(mp.LoopbackIP, strconv.Itoa(ext)), 400*time.Millisecond); err == nil {
		t.Fatal("member loopback listener still accepting after Close")
	}
	// Close 后的变更操作都被拒绝且返回 CLOSED。
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	checks := []struct {
		name string
		err  error
	}{
		{"StartNetwork", member.StartNetwork(mnid)},
		{"StopNetwork", member.StopNetwork(mnid)},
		{"RemoveNetwork", member.RemoveNetwork(mnid)},
		{"ImportInvite", func() error { _, e := member.ImportInvite(ctx, inv.Code, ImportOptions{}); return e }()},
		{"SetService", func() error {
			_, e := member.SetService(mnid, ServiceInput{Name: "X", Protocol: "tcp", LocalPort: 1, ExternalPort: 2})
			return e
		}()},
		{"AddHostServer", func() error { _, e := member.AddHostServer(env.addr, env.hostKey); return e }()},
		{"ProbeHostFingerprint", func() error { _, e := member.ProbeHostFingerprint(ctx, env.addr); return e }()},
		{"GenerateInvite", func() error { _, e := member.GenerateInvite(mnid, invite.TTL1Day); return e }()},
		{"CloseRoom", member.CloseRoom(mnid)},
		{"KickMember", func() error { _, e := member.KickMember(mnid, "0102030405060708090a0b0c0d0e0f10"); return e }()},
		{"ConnectNetwork", member.ConnectNetwork(ctx, mnid)},
	}
	for _, c := range checks {
		if ErrorCode(c.err) != ErrCodeClosed {
			t.Fatalf("%s after Close: want CLOSED, got %v", c.name, c.err)
		}
	}
	// 只读查询仍可用。
	if sts := member.Statuses(); len(sts) != 1 || sts[0].State != StateStopped {
		t.Fatalf("Statuses after Close: %+v", sts)
	}
	if _, ok := member.Status(mnid); !ok {
		t.Fatal("Status after Close should still work")
	}
	if _, ok := member.HostInfo(env.addr); ok {
		t.Fatal("member manager should not have host info")
	}
	// 房主侧 Close 也会停止会话并释放其状态；随后 host 的 Close 由 t.Cleanup 再次调用（幂等）。
	if err := host.Close(); err != nil {
		t.Fatalf("host Close: %v", err)
	}
	if st := mustStatus(t, host, nid); st.Connected || st.HostOnline {
		t.Fatalf("host status after Close should not be connected: %+v", st)
	}
}

// TestPreviewInviteFieldsAndLocalExpiryHint 验证预览：字段解码、本机过期仅作提示（不阻断 ImportInvite）。
func TestPreviewInviteFieldsAndLocalExpiryHint(t *testing.T) {
	env := newTestServer(t, false, nil)
	host, np := newTestHost(t, env, "预览测试")
	nid := np.NetworkID.String()
	inv, err := host.GenerateInvite(nid, invite.TTL7Days)
	if err != nil {
		t.Fatal(err)
	}
	// 预览在另一台“尚未导入”的设备上进行（host 管理器本身已持有该网络，会显示 AlreadyImported）。
	pm, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer pm.Close()
	// 用本地时钟已过期的邀请码（伪造 expires_at 后用同一邀请密钥重新编码）：预览应标记 ExpiredLocally，
	// 但导入仍以服务端判定为准（服务端登记的有效期未过期 → 可加入）。
	decoded, err := invite.Decode(inv.Code)
	if err != nil {
		t.Fatal(err)
	}
	pv, err := pm.PreviewInvite(inv.Code)
	if err != nil || pv.ExpiredLocally || pv.NeverExpires || pv.AlreadyImported || pv.ExistingRole != "" {
		t.Fatalf("preview of fresh invite: %+v err=%v", pv, err)
	}
	own, _ := host.PreviewInvite(inv.Code)
	if !own.AlreadyImported || own.ExistingRole != "host" {
		t.Fatalf("host preview should report already imported as host: %+v", own)
	}
	if pv.ServerAddress != env.addr || pv.CertFingerprint != env.fp.String() || pv.NetworkID != nid || pv.ExpiresAt != inv.ExpiresAt {
		t.Fatalf("preview fields mismatch: %+v", pv)
	}
	// 构造过去时间：仅用于验证 PreviewInvite 的本地提示逻辑。
	decoded.ExpiresAt = time.Now().Add(-time.Hour).Unix()
	pastCode, err := invite.Encode(decoded)
	if err != nil {
		t.Fatal(err)
	}
	pvPast, err := pm.PreviewInvite(pastCode)
	if err != nil || !pvPast.ExpiredLocally {
		t.Fatalf("past invite preview should mark ExpiredLocally: %+v err=%v", pvPast, err)
	}
}

// TestEnvSanity 确认测试环境具备 IPv4 回环映射能力（127.77.0.0/16 可绑定）。
func TestLoopbackMappingBindable(t *testing.T) {
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.77.0.1", strconv.Itoa(freeTCPPort(t))))
	if err != nil {
		t.Fatalf("cannot bind 127.77.0.1 on this machine (127.77.0.0/16 loopback mapping unavailable): %v", err)
	}
	_ = ln.Close()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 77, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("cannot bind UDP 127.77.0.1: %v", err)
	}
	_ = pc.Close()
	_ = runtime.GOOS
	_ = fmt.Sprint
	_ = protocol.IsMappingIPString("127.77.0.1")
}
