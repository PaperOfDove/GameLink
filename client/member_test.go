package client

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestMultiNetworkIsolationSamePort 验证同一台电脑（同一 Manager/配置）多个网络的隔离：
// 各自独立 127.77.x.y 回环地址、独立会话，相同对外端口并行监听，流量互不串扰；
// 只有房主能声明服务，成员客户端只监听回环映射地址。
func TestMultiNetworkIsolationSamePort(t *testing.T) {
	env := newTestServer(t, false, nil)
	portA := startTCPTaggedEcho(t, "A:")
	portB := startTCPTaggedEcho(t, "B:")
	ext := freeTCPPort(t)

	// 同一房主 Manager 管理同一服务器上的两个房间（共享一条房主连接）。
	host, npA := newTestHost(t, env, "网络A")
	nidA := npA.NetworkID.String()
	npB, err := host.CreateHostNetwork(env.addr, "网络B")
	if err != nil {
		t.Fatalf("CreateHostNetwork B: %v", err)
	}
	nidB := npB.NetworkID.String()
	if npB.LoopbackIP == npA.LoopbackIP {
		t.Fatalf("two host networks on same computer share loopback %s", npB.LoopbackIP)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := host.ConnectNetwork(ctx, nidB); err != nil {
		t.Fatalf("ConnectNetwork B: %v", err)
	}
	if _, err := host.SetService(nidA, ServiceInput{Name: "共同端口A", Protocol: "tcp", LocalPort: portA, ExternalPort: ext}); err != nil {
		t.Fatalf("SetService A: %v", err)
	}
	invA, err := host.GenerateInvite(nidA, invite.TTLNever)
	if err != nil {
		t.Fatalf("GenerateInvite A: %v", err)
	}
	if _, err := host.SetService(nidB, ServiceInput{Name: "共同端口B", Protocol: "tcp", LocalPort: portB, ExternalPort: ext}); err != nil {
		t.Fatalf("SetService B (same external port in another room): %v", err)
	}
	invB, err := host.GenerateInvite(nidB, invite.TTLNever)
	if err != nil {
		t.Fatalf("GenerateInvite B: %v", err)
	}

	// 同一成员 Manager（同一台电脑）导入两个网络的邀请码。
	member, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = member.Close() })
	mpA, err := member.ImportInvite(ctx, invA.Code, ImportOptions{DeviceName: "同机成员", NetworkName: "A网"})
	if err != nil {
		t.Fatalf("ImportInvite A: %v", err)
	}
	mpB, err := member.ImportInvite(ctx, invB.Code, ImportOptions{DeviceName: "同机成员", NetworkName: "B网"})
	if err != nil {
		t.Fatalf("ImportInvite B: %v", err)
	}
	if mpA.LoopbackIP == mpB.LoopbackIP {
		t.Fatalf("two member networks on same computer share loopback %s", mpA.LoopbackIP)
	}
	if !protocol.IsMappingIPString(mpA.LoopbackIP) || !protocol.IsMappingIPString(mpB.LoopbackIP) {
		t.Fatalf("loopbacks not in 127.77.0.0/16: %s %s", mpA.LoopbackIP, mpB.LoopbackIP)
	}
	// 两个网络都把同一对外端口映射在各自回环地址上且均已就绪。
	stA := mustStatus(t, member, nidA)
	stB := mustStatus(t, member, nidB)
	if stA.State != StateOnline || stB.State != StateOnline {
		t.Fatalf("member networks not both online: A=%s B=%s", stA.State, stB.State)
	}
	if len(stA.Services) != 1 || len(stB.Services) != 1 || !stA.Services[0].Listening || !stB.Services[0].Listening {
		t.Fatalf("services not listening: A=%+v B=%+v", stA.Services, stB.Services)
	}
	if stA.Services[0].ListenAddress != net.JoinHostPort(mpA.LoopbackIP, strconv.Itoa(ext)) || stB.Services[0].ListenAddress != net.JoinHostPort(mpB.LoopbackIP, strconv.Itoa(ext)) {
		t.Fatalf("listen addresses wrong: A=%s B=%s", stA.Services[0].ListenAddress, stB.Services[0].ListenAddress)
	}

	// 实际绑定的套接字地址必须是各自 127.77.x.y:ext（绝非 0.0.0.0 或其它回环地址）。
	for _, pair := range []struct {
		nid  protocol.NetworkID
		loop string
	}{{mpA.NetworkID, mpA.LoopbackIP}, {mpB.NetworkID, mpB.LoopbackIP}} {
		ms := member.memberSessionFor(pair.nid)
		if ms == nil {
			t.Fatalf("member session %s not found", pair.nid)
		}
		ms.mu.Lock()
		var addrs []string
		for _, ln := range ms.tcpListeners {
			addrs = append(addrs, ln.ln.Addr().String())
		}
		ms.mu.Unlock()
		if len(addrs) != 1 {
			t.Fatalf("session %s has %d tcp listeners, want 1", pair.nid, len(addrs))
		}
		want := net.JoinHostPort(pair.loop, strconv.Itoa(ext))
		if addrs[0] != want {
			t.Fatalf("session %s bound %s, want %s", pair.nid, addrs[0], want)
		}
	}

	// 同一端口在不同回环地址并行工作，且各自到达正确的房间/本地目标。
	for _, tc := range []struct {
		ip, want string
	}{{mpA.LoopbackIP, "A:hello"}, {mpB.LoopbackIP, "B:hello"}} {
		c := dialLoopback(t, tc.ip, ext)
		if _, err := c.Write([]byte("hello")); err != nil {
			t.Fatalf("write via %s: %v", tc.ip, err)
		}
		got := readFullTimeout(t, c, len(tc.want), 5*time.Second)
		if string(got) != tc.want {
			t.Fatalf("via %s got %q, want %q", tc.ip, got, tc.want)
		}
		_ = c.Close()
	}
	// 每个房间的成员列表只包含自己的成员记录（同机成员在两个房间是两个独立成员）。
	msA, _ := host.Members(nidA)
	msB, _ := host.Members(nidB)
	if len(msA) != 1 || len(msB) != 1 || msA[0].MemberID == msB[0].MemberID {
		t.Fatalf("rooms should have separate member records: A=%+v B=%+v", msA, msB)
	}

	// 删除其中一个网络：释放其回环地址与监听；另一个网络不受影响。
	if err := member.RemoveNetwork(nidA); err != nil {
		t.Fatalf("RemoveNetwork A: %v", err)
	}
	if _, ok := member.Status(nidA); ok {
		t.Fatal("removed network still in statuses")
	}
	if _, err := net.DialTimeout("tcp4", net.JoinHostPort(mpA.LoopbackIP, strconv.Itoa(ext)), 400*time.Millisecond); err == nil {
		t.Fatal("removed network loopback listener still accepting")
	}
	c := dialLoopback(t, mpB.LoopbackIP, ext)
	if _, err := c.Write([]byte("still")); err != nil {
		t.Fatalf("write B after removing A: %v", err)
	}
	if got := readFullTimeout(t, c, len("B:still"), 5*time.Second); string(got) != "B:still" {
		t.Fatalf("network B broken after removing A: %q", got)
	}
	_ = c.Close()
	// 新导入的网络获得释放出的地址（仍保证唯一），并可同端口再次工作。
	mpC, err := member.ImportInvite(ctx, invA.Code, ImportOptions{DeviceName: "同机成员", NetworkName: "新A网"})
	if err != nil {
		t.Fatalf("re-import A after removal: %v", err)
	}
	if mpC.LoopbackIP != mpA.LoopbackIP || mpC.LoopbackIP == mpB.LoopbackIP {
		t.Fatalf("new network loopback %s should reuse freed %s and differ from %s", mpC.LoopbackIP, mpA.LoopbackIP, mpB.LoopbackIP)
	}
	// host 的列表：房间 A 的旧成员记录仍在（离线，直到被踢/房间关闭），新导入以新成员记录加入。
	waitFor(t, 3*time.Second, "room A has 2 member records", func() bool {
		ms, err := host.Members(nidA)
		return err == nil && len(ms) == 2
	})
}

// TestMemberInviteErrorsAndRotation 覆盖：邀请码解码错误分类、错误邀请密钥、更换邀请码后旧码
// 对新加入立即失效、已加入成员不受影响并可凭设备身份恢复。
func TestMemberInviteErrorsAndRotation(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "轮换邀请码网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv1 := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTL1Day)

	// 解码错误：校验和、前缀版本、格式
	corrupted := []byte(inv1.Code)
	mid := len(corrupted) / 2
	for corrupted[mid] == '-' {
		mid++
	}
	if corrupted[mid] == 'y' {
		corrupted[mid] = 'b'
	} else {
		corrupted[mid] = 'y'
	}
	if _, err := host.PreviewInvite(string(corrupted)); ErrorCode(err) != ErrCodeInviteChecksum {
		t.Fatalf("corrupted payload: want INVITE_CHECKSUM, got %v", err)
	}
	badVersion := "GLI2" + inv1.Code[len("GLI1"):]
	if _, err := host.PreviewInvite(badVersion); ErrorCode(err) != ErrCodeInviteVersion {
		t.Fatalf("GLI2 prefix: want INVITE_VERSION_UNSUPPORTED, got %v", err)
	}
	if _, err := host.PreviewInvite("hello world"); ErrorCode(err) != ErrCodeInviteMalformed {
		t.Fatalf("garbage: want INVITE_MALFORMED, got %v", err)
	}
	if _, err := host.PreviewInvite(strings.ReplaceAll(strings.ToUpper(inv1.Code), "-", " \n ")); err != nil {
		t.Fatalf("uppercase/whitespace invite should decode: %v", err)
	}

	// 邀请码结构正确但邀请密钥未在服务端登记 → INVITE_INVALID，且不产生本地档案。
	inv, _ := invite.Decode(inv1.Code)
	wrongKey, _ := protocol.NewInviteKey()
	inv.InviteKey = wrongKey
	badCode, err := invite.Encode(inv)
	if err != nil {
		t.Fatal(err)
	}
	mProbe, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mProbe.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, badErr := mProbe.ImportInvite(ctx, badCode, ImportOptions{DeviceName: "错误密钥设备"})
	if ErrorCode(badErr) != protocol.CodeInviteInvalid {
		t.Fatalf("wrong invite key: want INVITE_INVALID, got %v", badErr)
	}
	if !IsTerminal(badErr) {
		t.Fatalf("INVITE_INVALID should be terminal: %v", badErr)
	}
	if len(mProbe.Statuses()) != 0 {
		t.Fatalf("failed import must not persist a network: %+v", mProbe.Statuses())
	}

	// 合法成员加入；检查落盘：密钥在加密存储、非敏感配置不含邀请密钥/设备种子。
	member, mp := newTestMember(t, inv1.Code, "成员甲")
	mnid := mp.NetworkID.String()
	hLog := collectEvents(host)

	// 成员连接回环 TCP 正常。
	c := dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("one"))
	if got := readFullTimeout(t, c, 3, 5*time.Second); string(got) != "one" {
		t.Fatalf("echo before rotation: %q", got)
	}
	_ = c.Close()

	// 房主更换邀请码（新 key）。
	oldCode := inv1.Code
	inv2, err := host.GenerateInvite(nid, invite.TTL3Days)
	if err != nil {
		t.Fatalf("GenerateInvite rotate: %v", err)
	}
	if inv2.Code == oldCode {
		t.Fatalf("rotated invite should have a new key/code")
	}
	if inv2.ExpiresAt < inv1.ExpiresAt+2*24*60*60 || inv2.ExpiresAt > inv1.ExpiresAt+3*24*60*60+5 {
		t.Fatalf("rotated 3-day invite expiry %d not ~3d after 1-day expiry %d", inv2.ExpiresAt, inv1.ExpiresAt)
	}
	// CurrentInvite 重新编码出与刚生成一致的邀请码。
	cur, err := host.CurrentInvite(nid)
	if err != nil || cur.Code != inv2.Code || cur.Expired || cur.ExpiresAt != inv2.ExpiresAt {
		t.Fatalf("CurrentInvite mismatch: cur=%+v err=%v", cur, err)
	}
	waitFor(t, 2*time.Second, "host EventInvite", func() bool { return hLog.has(EventInvite, nid) })

	// 已加入成员不受更换影响：仍在线、仍可中继、可凭设备身份恢复。
	st := mustStatus(t, member, mnid)
	if st.State != StateOnline || !st.HostOnline || st.MemberID != mp.MemberID.String() {
		t.Fatalf("member status after rotation: %+v", st)
	}
	c = dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("two"))
	if got := readFullTimeout(t, c, 3, 5*time.Second); string(got) != "two" {
		t.Fatalf("echo after rotation: %q", got)
	}
	_ = c.Close()
	if err := member.StopNetwork(mnid); err != nil {
		t.Fatalf("StopNetwork member: %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	if err := member.ConnectNetwork(ctx2, mnid); err != nil {
		t.Fatalf("member resume after rotation: %v", err)
	}
	st = mustStatus(t, member, mnid)
	if st.State != StateOnline || st.MemberID != mp.MemberID.String() {
		t.Fatalf("member should resume with same member_id: %+v", st)
	}

	// 旧邀请码对新加入立即失效（INVITE_INVALID），新邀请码可加入。
	mNew, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mNew.Close() })
	if _, err := mNew.ImportInvite(ctx2, oldCode, ImportOptions{DeviceName: "旧码设备"}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("old invite for new device: want INVITE_INVALID, got %v", err)
	}
	// 新码可加入（本机回环端口被成员甲占用时监听会失败，但加入/在线不受影响）。
	if _, err := mNew.ImportInvite(ctx2, inv2.Code, ImportOptions{DeviceName: "新码设备"}); err != nil {
		t.Fatalf("new invite for new device: %v", err)
	}
	waitFor(t, 3*time.Second, "host sees both members", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 2
	})
}

// TestKickRevokesDeviceUntilInviteRotated 覆盖：踢人返回提示语、被踢成员收到终态 KICKED 并停止重连、
// 本机监听关闭；旧邀请码仍可给新设备使用（踢人不吊销邀请码）；被吊销设备用旧码重导失败；
// 房主更换邀请码（清墓碑）后被踢设备导入新码可重新加入；离线设备被踢后重连得到 DEVICE_REVOKED。
func TestKickRevokesDeviceUntilInviteRotated(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "踢人测试网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv1 := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)

	member1, mp1 := newTestMember(t, inv1.Code, "成员甲")
	mnid1 := mp1.NetworkID.String()
	log1 := collectEvents(member1)

	// 踢出成员甲
	kr, err := host.KickMember(nid, mp1.MemberID.String())
	if err != nil {
		t.Fatalf("KickMember: %v", err)
	}
	if !strings.Contains(kr.Notice, "只吊销该设备") || !strings.Contains(kr.Notice, "不会让已泄露的邀请码失效") || !strings.Contains(kr.Notice, "更换邀请码") {
		t.Fatalf("kick notice missing required warning: %q", kr.Notice)
	}
	if len(kr.Room.Members) != 0 {
		t.Fatalf("room after kick still lists member: %+v", kr.Room.Members)
	}

	// 成员甲进入终态 KICKED：停止重连、提示、监听关闭、状态带 Removed 标志。
	waitFor(t, 5*time.Second, "member1 kicked terminal state", func() bool {
		st, ok := member1.Status(mnid1)
		return ok && st.State == StateError && st.ErrorCode == ErrCodeKicked && st.Removed && !st.Connected
	})
	final := mustStatus(t, member1, mnid1)
	if !strings.Contains(final.ErrorMessage, "移出") || !strings.Contains(final.ErrorMessage, "邀请码") {
		t.Fatalf("kicked message not helpful: %q", final.ErrorMessage)
	}
	// 事件由独立收集 goroutine 写入 eventLog，状态先于收集可见是有可能的；轮询等待但设上限。
	waitFor(t, 2*time.Second, "member emitted EventKicked", func() bool {
		return log1.has(EventKicked, mnid1)
	})
	if _, err := net.DialTimeout("tcp4", net.JoinHostPort(mp1.LoopbackIP, strconv.Itoa(ext)), 400*time.Millisecond); err == nil {
		t.Fatal("kicked member loopback listener still accepting")
	}
	if err := member1.StartNetwork(mnid1); ErrorCode(err) != ErrCodeKicked {
		t.Fatalf("StartNetwork after kick: want KICKED, got %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if st := mustStatus(t, member1, mnid1); st.State != StateError || st.ErrorCode != ErrCodeKicked {
		t.Fatalf("kicked member must not auto-reconnect, got %+v", st)
	}

	// 踢人只吊销该设备，不吊销邀请码：新设备仍可用同一邀请码加入（新成员乙）。
	// （成员甲已被踢，监听已释放，同机测试不会端口冲突。）
	member2, mp2 := newTestMember(t, inv1.Code, "成员乙")
	waitFor(t, 3*time.Second, "host sees 成员乙 online", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].DeviceName == "成员乙" && ms[0].Online
	})
	// 成员乙先下线（成员记录保留）：两个“成员设备”在同机测试时会占用同一回环地址的同一端口，
	// 真实场景位于不同电脑；稍后还要验证“离线成员被踢”。
	if err := member2.StopNetwork(mp2.NetworkID.String()); err != nil {
		t.Fatalf("stop member2: %v", err)
	}
	waitFor(t, 3*time.Second, "成员乙 offline record", func() bool {
		ms, err := host.Members(nid)
		if err != nil {
			return false
		}
		for _, m := range ms {
			if m.DeviceName == "成员乙" && m.MemberID == mp2.MemberID && !m.Online {
				return true
			}
		}
		return false
	})

	// 被吊销设备导入旧邀请码 → 服务端拒绝（DEVICE_REVOKED），终态保持。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := member1.ImportInvite(ctx, inv1.Code, ImportOptions{}); ErrorCode(err) != protocol.CodeDeviceRevoked {
		t.Fatalf("revoked device re-import old invite: want DEVICE_REVOKED, got %v", err)
	}
	waitFor(t, 5*time.Second, "member1 flagged DEVICE_REVOKED", func() bool {
		st, ok := member1.Status(mnid1)
		return ok && st.State == StateError && st.ErrorCode == ErrCodeDeviceRevoked && st.Removed
	})

	// 房主更换邀请码（新哈希 ≠ 当前哈希 → 服务端清空墓碑）。
	inv2, err := host.GenerateInvite(nid, invite.TTLNever)
	if err != nil {
		t.Fatalf("GenerateInvite rotate: %v", err)
	}
	// 旧邀请码对新设备立即失效；新邀请码可加入。
	member3, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = member3.Close() })
	if _, err := member3.ImportInvite(ctx, inv1.Code, ImportOptions{DeviceName: "旧码设备"}); ErrorCode(err) != protocol.CodeInviteInvalid {
		t.Fatalf("old invite after rotation: want INVITE_INVALID, got %v", err)
	}
	// 被踢设备重新导入新邀请码 → 重新接纳，恢复在线并重新监听（仍用原设备种子，获得新 member_id）。
	oldMemberID := mp1.MemberID
	np1, err := member1.ImportInvite(ctx, inv2.Code, ImportOptions{})
	if err != nil {
		t.Fatalf("kicked device re-import rotated invite: %v", err)
	}
	if np1.LoopbackIP != mp1.LoopbackIP {
		t.Fatalf("re-import should keep the same loopback %s, got %s", mp1.LoopbackIP, np1.LoopbackIP)
	}
	if np1.MemberID == oldMemberID || np1.MemberID.IsZero() {
		t.Fatalf("re-import after tombstone clear should create a new member record: old=%s new=%s", oldMemberID, np1.MemberID)
	}
	{
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			st, ok := member1.Status(mnid1)
			if ok && st.State == StateOnline && st.HostOnline && !st.Removed && st.MemberID == np1.MemberID.String() && len(st.Services) == 1 && st.Services[0].Listening {
				break
			}
			time.Sleep(10 * time.Millisecond)
			if time.Now().After(deadline) {
				st2, _ := member1.Status(mnid1)
				t.Fatalf("member1 online after re-import: status=%+v", st2)
			}
		}
	}
	c := dialLoopback(t, mp1.LoopbackIP, ext)
	_, _ = c.Write([]byte("back"))
	if got := readFullTimeout(t, c, 4, 5*time.Second); string(got) != "back" {
		t.Fatalf("rejoined member echo: %q", got)
	}
	_ = c.Close()

	// ---- 离线设备被踢：重连时得到 DEVICE_REVOKED 并标记被移出 ----
	// 成员乙此前已下线（仍在房间成员记录中）；房主踢出离线成员乙。
	kr2, err := host.KickMember(nid, mp2.MemberID.String())
	if err != nil {
		t.Fatalf("KickMember offline member: %v", err)
	}
	for _, m := range kr2.Room.Members {
		if m.MemberID == mp2.MemberID {
			t.Fatalf("offline kicked member still present in room snapshot")
		}
	}
	// 成员3（独立 Manager）尝试用当前邀请码 inv2 加入？同机端口可能被成员甲占用；这里只做成员乙重连。
	if err := member2.StartNetwork(mp2.NetworkID.String()); err != nil {
		t.Fatalf("member2 StartNetwork should attempt resume: %v", err)
	}
	waitFor(t, 6*time.Second, "offline-kicked member gets DEVICE_REVOKED", func() bool {
		st, ok := member2.Status(mp2.NetworkID.String())
		return ok && st.State == StateError && st.ErrorCode == ErrCodeDeviceRevoked && st.Removed
	})
	// 被移出后不再自动重连；再次 StartNetwork 直接终态拒绝。
	if err := member2.StartNetwork(mp2.NetworkID.String()); ErrorCode(err) != ErrCodeDeviceRevoked {
		t.Fatalf("restart revoked member: want DEVICE_REVOKED, got %v", err)
	}
	_ = member3
}

// TestInviteExpiryOnlyBlocksNewJoin 使用可控服务端时钟验证：过期只阻止新加入（MEMBER_JOIN →
// INVITE_EXPIRED），已加入成员凭设备身份恢复不受有效期影响；长期邀请码永不过期。
func TestInviteExpiryOnlyBlocksNewJoin(t *testing.T) {
	t0 := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	clock := newFakeClock(t0)
	env := newTestServer(t, false, clock)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "有效期测试网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	sp, err := host.SetService(nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext})
	if err != nil {
		t.Fatalf("SetService: %v", err)
	}
	_ = sp
	inv, err := host.GenerateInvite(nid, invite.TTL1Day)
	if err != nil {
		t.Fatalf("GenerateInvite: %v", err)
	}
	// 有效期 = 服务端时间 + 24h（精确到秒）。
	if inv.ExpiresAt != t0.Unix()+int64(24*time.Hour/time.Second) {
		t.Fatalf("expires_at = %d, want server_time+86400 = %d", inv.ExpiresAt, t0.Unix()+86400)
	}
	if inv.Expired || inv.NeverExpires {
		t.Fatalf("fresh 1-day invite flags wrong: %+v", inv)
	}

	memberA, mpA := newTestMember(t, inv.Code, "老成员")
	anid := mpA.NetworkID.String()

	// 服务端时钟前进 25 小时：邀请码已过期（本机真实时钟仍早于 ExpiresAt，本地提示与权威判定分离）。
	clock.Advance(25 * time.Hour)

	// 新设备加入：服务端权威判定过期 → INVITE_EXPIRED（本地不留下档案）。
	memberB, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = memberB.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pv, err := memberB.PreviewInvite(inv.Code)
	if err != nil || pv.ExpiredLocally {
		t.Fatalf("local preview should only be a hint (not expired locally): pv=%+v err=%v", pv, err)
	}
	_, ierr := memberB.ImportInvite(ctx, inv.Code, ImportOptions{DeviceName: "新成员"})
	if ErrorCode(ierr) != protocol.CodeInviteExpired {
		t.Fatalf("new member with expired invite: want INVITE_EXPIRED, got %v", ierr)
	}
	if !IsTerminal(ierr) {
		t.Fatalf("INVITE_EXPIRED should be terminal for auto retry: %v", ierr)
	}
	if len(memberB.Statuses()) != 0 {
		t.Fatalf("expired invite import must not persist profile: %+v", memberB.Statuses())
	}

	// 已加入成员：邀请码过期不影响在线状态与中继。
	if st := mustStatus(t, memberA, anid); st.State != StateOnline || !st.HostOnline {
		t.Fatalf("existing member should stay online after invite expiry: %+v", st)
	}
	c := dialLoopback(t, mpA.LoopbackIP, ext)
	_, _ = c.Write([]byte("after-expiry"))
	if got := readFullTimeout(t, c, len("after-expiry"), 5*time.Second); string(got) != "after-expiry" {
		t.Fatalf("echo after invite expiry: %q", got)
	}
	_ = c.Close()

	// 已加入成员断线重连：凭设备身份 MEMBER_RESUME 成功（无需邀请码）。
	if err := memberA.StopNetwork(anid); err != nil {
		t.Fatalf("stop memberA: %v", err)
	}
	if err := memberA.ConnectNetwork(ctx, anid); err != nil {
		t.Fatalf("memberA resume after invite expiry: %v", err)
	}
	stA := mustStatus(t, memberA, anid)
	if stA.State != StateOnline || stA.MemberID != mpA.MemberID.String() || !stA.HostOnline {
		t.Fatalf("resumed member status unexpected: %+v", stA)
	}
	c = dialLoopback(t, mpA.LoopbackIP, ext)
	_, _ = c.Write([]byte("resumed"))
	if got := readFullTimeout(t, c, len("resumed"), 5*time.Second); string(got) != "resumed" {
		t.Fatalf("echo after resume: %q", got)
	}
	_ = c.Close()

	// 房主生成新的 3 日邀请码：以当前（前进后的）服务端时间为基准；新设备可加入。
	inv3, err := host.GenerateInvite(nid, invite.TTL3Days)
	if err != nil {
		t.Fatalf("GenerateInvite 3d after expiry: %v", err)
	}
	if inv3.ExpiresAt != clock.Now().Unix()+int64(3*24*time.Hour/time.Second) || inv3.Expired {
		t.Fatalf("3-day invite expiry wrong: %+v (server now %d)", inv3, clock.Now().Unix())
	}
	// 成员B此前导入失败未留档，现在导入新码成功（并占据自己的回环地址/频道）。
	if _, err := memberB.ImportInvite(ctx, inv3.Code, ImportOptions{DeviceName: "新成员"}); err != nil {
		t.Fatalf("memberB import fresh invite: %v", err)
	}
	// 成员B与成员A在同机同端口监听会冲突（测试环境限制）：成员B在线即可，不要求其监听成功。
	stB := mustStatus(t, memberB, pv.NetworkID)
	if stB.State != StateOnline || !stB.HostOnline {
		t.Fatalf("memberB should be online after fresh invite: %+v", stB)
	}

	// 长期有效（TTLNever）：expires_at=0，时钟大幅前进后新设备仍可加入。
	invNever, err := host.GenerateInvite(nid, invite.TTLNever)
	if err != nil {
		t.Fatalf("GenerateInvite never: %v", err)
	}
	if invNever.ExpiresAt != 0 || !invNever.NeverExpires || invNever.Expired {
		t.Fatalf("never invite flags wrong: %+v", invNever)
	}
	clock.Advance(10 * 365 * 24 * time.Hour)
	// 长期邀请码本身不受时间影响（但成员A/B的在线状态与房间无关时间）；新设备需释放 A 的监听端口，先停 A。
	_ = memberA.StopNetwork(anid)
	memberC, err := NewManager(fastOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = memberC.Close() })
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	if _, err := memberC.ImportInvite(ctx2, invNever.Code, ImportOptions{DeviceName: "长期码成员"}); err != nil {
		t.Fatalf("never-expiring invite should still work far in the future: %v", err)
	}
}

// TestMemberHostOfflineAndResume 验证成员断线重连、房主离线提示与中继中止、房主恢复后自动可用，
// 以及断开后成员记录保留（online=false）与恢复（同一 member_id，不新建记录）。
func TestMemberHostOfflineAndResume(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "离线恢复网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMember(t, inv.Code, "可靠成员")
	mnid := mp.NetworkID.String()
	hlog := collectEvents(host)
	_ = hlog

	// ---- 成员断线重连：保留 member_id、不新增成员记录 ----
	if err := member.StopNetwork(mnid); err != nil {
		t.Fatalf("StopNetwork(member): %v", err)
	}
	waitFor(t, 4*time.Second, "host sees member offline", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].MemberID == mp.MemberID && !ms[0].Online
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := member.ConnectNetwork(ctx, mnid); err != nil {
		t.Fatalf("member reconnect: %v", err)
	}
	waitFor(t, 4*time.Second, "host sees member online again with same id", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].MemberID == mp.MemberID && ms[0].Online
	})

	// ---- 房主掉线：成员保持在线但 HostOnline=false，界面提示房主离线 ----
	mlog := collectEvents(member)
	if err := host.StopNetwork(nid); err != nil {
		t.Fatalf("StopNetwork(host): %v", err)
	}
	waitFor(t, 5*time.Second, "member reports host offline", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateOnline && st.Connected && !st.HostOnline
	})
	// 事件由独立收集 goroutine 写入，轮询等待（有上限），避免与状态观察的调度竞态。
	waitFor(t, 2*time.Second, "member emitted EventStatus for host offline change", func() bool {
		return mlog.has(EventStatus, mnid)
	})
	st := mustStatus(t, member, mnid)
	if st.ErrorCode != "" {
		// 成员会话本身未出错：只是房主离线。
		t.Fatalf("member status while host offline should not be an error: %+v", st)
	}
	// 房主离线期间新建本地 TCP 连接：成员会尝试开流，但服务端重置（RelayErrHostOffline），本地连接被中止。
	before := time.Now()
	c := dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("while-offline"))
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 16)
	if _, rerr := c.Read(buf); rerr == nil {
		t.Fatal("read unexpectedly succeeded while host offline")
	}
	if time.Since(before) > 2500*time.Millisecond {
		t.Fatalf("local TCP connection was not aborted promptly while host offline (took %v)", time.Since(before))
	}
	_ = c.Close()

	// ---- 房主重新连接：成员看到 HostOnline=true，中继自动恢复 ----
	if err := host.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("host reconnect: %v", err)
	}
	waitFor(t, 5*time.Second, "member reports host online again", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateOnline && st.HostOnline
	})
	c = dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("host-is-back"))
	if got := readFullTimeout(t, c, len("host-is-back"), 5*time.Second); string(got) != "host-is-back" {
		t.Fatalf("echo after host returned: %q", got)
	}
	_ = c.Close()
	// 成员记录仍是同一条（host 重连不改变成员身份）。
	ms, _ := host.Members(nid)
	if len(ms) != 1 || ms[0].MemberID != mp.MemberID || !ms[0].Online {
		t.Fatalf("host member records after reconnect: %+v", ms)
	}
}

// TestMemberResumeWhenServerLostState 验证纯内存服务端重启（丢失房间/成员）后的恢复路径：
// 房主重连重建房间并重新登记同一邀请码后，成员在有效邀请码下自动重试 MEMBER_JOIN 恢复；
// 若房间未恢复期间成员收到 ROOM_NOT_FOUND 会持续重试而非误报“被移出”。
func TestMemberResumeWhenServerLostState(t *testing.T) {
	stateDir := t.TempDir()
	env := newTestServer(t, false, nil)
	_ = stateDir
	echoPort, _ := startTCPEcho(t)
	host, np := newTestHost(t, env, "无状态重启网络")
	nid := np.NetworkID.String()
	ext := freeTCPPort(t)
	_, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: ext}, invite.TTLNever)
	member, mp := newTestMember(t, inv.Code, "重启成员")
	mnid := mp.NetworkID.String()

	// 房主先下线（房间留在服务端内存中，host_online=false）；随后服务端“重启”（这里通过直接停机模拟，
	// 之后在相同地址与证书上重建一个全新内存服务端——为此使用固定监听端口重新启动）。
	addr := env.addr
	if err := host.StopNetwork(nid); err != nil {
		t.Fatal(err)
	}
	// 服务端停机：成员连接收到 GOING_AWAY 并以 ConnErrGoingAway 关闭 → 自动重连（退避）。
	if err := env.srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("server shutdown: %v", err)
	}
	// 成员不会进入终态错误，而是持续重连（reconnecting）。
	waitFor(t, 6*time.Second, "member enters reconnecting after server going away", func() bool {
		st, ok := member.Status(mnid)
		return ok && (st.State == StateReconnecting || st.State == StateConnecting) && !st.Connected
	})
	// 在同一地址重新启动服务端（复用 env 的证书与 host 公钥；全新内存状态，无房间/无成员）。
	env.cfg.Listen = addr
	env.cfg.StateFile = ""
	env2 := restartServerAt(t, env)
	_ = env2
	// 房间尚不存在：成员持有效邀请码会回退 JOIN，收到 ROOM_NOT_FOUND 后继续重试（不进入终态）。
	// 房主重新连接：ROOM_OPEN 重建房间、对账服务、重新登记同一邀请码。
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := host.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("host reconnect after server restart: %v", err)
	}
	// 成员自动重新加入（新 member_id、同一设备种子），恢复在线并重新监听。
	waitFor(t, 15*time.Second, "member recovers after host rebuilt room", func() bool {
		st, ok := member.Status(mnid)
		return ok && st.State == StateOnline && st.HostOnline && st.Connected && st.MemberID != "" && st.MemberID != mp.MemberID.String() && len(st.Services) == 1 && st.Services[0].Listening
	})
	// 房主看到新成员记录在线。
	waitFor(t, 5*time.Second, "host sees member re-joined with new record", func() bool {
		ms, err := host.Members(nid)
		if err != nil || len(ms) != 1 || !ms[0].Online {
			return false
		}
		st := mustStatus(t, member, mnid)
		return ms[0].MemberID.String() == st.MemberID
	})
	c := dialLoopback(t, mp.LoopbackIP, ext)
	_, _ = c.Write([]byte("after-restart"))
	if got := readFullTimeout(t, c, len("after-restart"), 6*time.Second); string(got) != "after-restart" {
		t.Fatalf("echo after restart recovery: %q", got)
	}
	_ = c.Close()
}

// restartServerAt 复用 env 的证书与房主公钥在同一监听地址上启动一个全新内存服务端，并接管 env.srv。
func restartServerAt(t *testing.T, env *testServerEnv) *serverHandle {
	t.Helper()
	cfg := *env.cfg
	cfg.Listen = env.addr
	cfg.StateFile = ""
	h, err := startServerHandle(&cfg, serverOptionsDiscard())
	if err != nil {
		t.Fatalf("restart server at %s: %v", env.addr, err)
	}
	// 替换 env.srv，使测试清理时关闭新服务端而不是旧服务端。
	env.srv = h.srv
	env.addr = h.addr.String()
	env.cfg = &cfg
	return h
}
