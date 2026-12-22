package tests

import (
	"bytes"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestQA05_RealTCPAndUDPForwarding 对应验收项 (5)：
// 通过真实服务端 + 真实房主/成员客户端核心 + 本机模拟游戏回显服务，验证 TCP 与 UDP 的真实数据面转发。
func TestQA05_RealTCPAndUDPForwarding(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	tcpEcho := startTCPTaggedEcho(t, "TCP-ECHO")
	udpEcho := startUDPTaggedEcho(t, "UDP:")
	extTCP := freeTCPPortEverywhere(t)
	extUDP := freeUDPPortEverywhere(t)

	host := newHost(t, env, "qa5-net")
	host.setService(client.ServiceInput{Name: "tcp-echo", Protocol: "tcp", LocalPort: tcpEcho.port, ExternalPort: extTCP})
	host.setService(client.ServiceInput{Name: "udp-echo", Protocol: "udp", LocalPort: udpEcho.port, ExternalPort: extUDP})
	inv := host.invite(0)
	member := newMemberAtSlot(t, env, 1, inv.Code, "qa5-member")

	tcpSt := waitListening(t, member.m, member.nid, "tcp", extTCP, 6*time.Second)
	udpSt := waitListening(t, member.m, member.nid, "udp", extUDP, 6*time.Second)
	if tcpSt.ListenAddress != net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extTCP)) {
		t.Fatalf("tcp listen address = %q", tcpSt.ListenAddress)
	}
	if udpSt.ListenAddress != net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extUDP)) {
		t.Fatalf("udp listen address = %q", udpSt.ListenAddress)
	}
	// 房主状态反映在线及成员。
	hst := waitOnline(t, host.m, host.nid, 6*time.Second)
	if !hst.HostOnline || len(hst.Services) != 2 {
		t.Fatalf("host status unexpected: %+v", hst)
	}
	waitFor(t, 5*time.Second, "host sees member online", func() bool {
		room, err := host.m.RefreshRoom(host.nid)
		return err == nil && len(room.Members) == 1 && room.Members[0].Online && room.Members[0].DeviceName == "qa5-member"
	})

	t.Run("tcp_relay_large_payload_and_half_close", func(t *testing.T) {
		addr := net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extTCP))
		c, err := dialTCP(t, addr, 3*time.Second)
		if err != nil {
			t.Fatalf("dial member TCP loopback %s: %v", addr, err)
		}
		if banner := readLine(t, c, 3*time.Second); banner != "TCP-ECHO" {
			t.Fatalf("banner = %q, want TCP-ECHO (host local echo)", banner)
		}
		// 128 KiB 往返（跨越多次 32KiB 中继缓冲与 QUIC 流控）。
		unit := []byte("GameLink-TCP-real-payload-0123456789abcdef")
		payload := bytes.Repeat(unit, 128*1024/len(unit)+2)[:128*1024]
		got := tcpEchoRoundTrip(t, c, payload, 20*time.Second)
		if !bytes.Equal(got, payload) {
			t.Fatalf("TCP echo mismatch: sent %d bytes, got %d bytes", len(payload), len(got))
		}
		_ = c.Close()

		// 半关闭：客户端 CloseWrite（FIN）后，仍能读完房主侧回显后收到的 FIN。
		c2, err := dialTCP(t, addr, 3*time.Second)
		if err != nil {
			t.Fatalf("dial member TCP loopback (half-close): %v", err)
		}
		if banner := readLine(t, c2, 3*time.Second); banner != "TCP-ECHO" {
			t.Fatalf("banner = %q", banner)
		}
		half := []byte("half-close-payload-qa5")
		if _, werr := c2.Write(half); werr != nil {
			t.Fatalf("half-close write: %v", werr)
		}
		if cerr := c2.CloseWrite(); cerr != nil {
			t.Fatalf("CloseWrite: %v", cerr)
		}
		_ = c2.SetReadDeadline(time.Now().Add(6 * time.Second))
		rest, rerr := io.ReadAll(c2)
		if rerr != nil {
			t.Fatalf("half-close read: %v", rerr)
		}
		if !bytes.Equal(rest, half) {
			t.Fatalf("half-close echo = %q, want %q", rest, half)
		}
		_ = c2.Close()

		if tcpEcho.hits.Load() < 2 {
			t.Fatalf("host local TCP echo hits = %d, want >= 2 (both connections reached 127.0.0.1:%d)", tcpEcho.hits.Load(), tcpEcho.port)
		}
		if tcpEcho.bytes.Load() < int64(len(payload)+len(half)) {
			t.Fatalf("host local TCP echo bytes = %d, want >= %d", tcpEcho.bytes.Load(), len(payload)+len(half))
		}
	})

	t.Run("udp_relay_small_fragmented_zero_and_max_payload", func(t *testing.T) {
		dst := net.JoinHostPort(member.net.LoopbackIP, strconv.Itoa(extUDP))
		wantFrom := dst
		cases := []struct {
			name    string
			payload []byte
		}{
			{"small", []byte("ping-udp")},
			{"fragmented_5000", bytes.Repeat([]byte("F"), 5000)},
			{"zero_length", []byte{}},
			{"max_65500", bytes.Repeat([]byte("M"), 65500)},
		}
		for _, tc := range cases {
			reply, from, err := udpExchange(t, "127.77.0.2", dst, tc.payload, 6*time.Second)
			if err != nil {
				t.Fatalf("udp %s (%d bytes): %v", tc.name, len(tc.payload), err)
			}
			want := append([]byte("UDP:"), tc.payload...)
			if !bytes.Equal(reply, want) {
				t.Fatalf("udp %s reply mismatch: got %d bytes, want %d bytes", tc.name, len(reply), len(want))
			}
			if from == nil || from.String() != wantFrom {
				t.Fatalf("udp %s reply source = %v, want %s (member scoped listener)", tc.name, from, wantFrom)
			}
		}
		if hits := udpEcho.hits.Load(); hits < 4 {
			t.Fatalf("host local UDP echo hits = %d, want >= 4", hits)
		}
		// 发送方为不同本地源地址（不同 flow）时各自独立回显。
		reply, _, err := udpExchange(t, "127.0.0.1", dst, []byte("second-source"), 3*time.Second)
		if err != nil || string(reply) != "UDP:second-source" {
			t.Fatalf("second source udp echo: reply=%q err=%v", reply, err)
		}
	})
}

// TestQA02_ClientInviteKickLifecycle 对应验收项 (2) 的客户端全链路：
// 错误/被篡改/过期/已更换邀请码的拒绝与提示；踢人后旧成员失效并提示重新导入；换码后同一设备可重新加入；
// 既有在线成员不因换码/过期而失效。
func TestQA02_ClientInviteKickLifecycle(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	echo := startTCPTaggedEcho(t, "INV")
	ext := freeTCPPortEverywhere(t)
	host := newHost(t, env, "qa2-net")
	host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: ext})

	tryImport := func(m *client.Manager, code, devName string) error {
		ctx := ctxQA(t, 20*time.Second)
		_, err := m.ImportInvite(ctx, code, client.ImportOptions{DeviceName: devName})
		return err
	}
	checkEcho := func(ma *memberActor, payload string) {
		t.Helper()
		addr := memberTCPAddr(t, ma.net, ext)
		c, err := dialTCP(t, addr, 3*time.Second)
		if err != nil {
			t.Fatalf("dial %s: %v", addr, err)
		}
		defer c.Close()
		if b := readLine(t, c, 3*time.Second); b != "INV" {
			t.Fatalf("banner = %q", b)
		}
		if got := tcpEchoRoundTrip(t, c, []byte(payload), 6*time.Second); string(got) != payload {
			t.Fatalf("echo = %q, want %q", got, payload)
		}
	}
	expectImportRejected := func(code, devName, wantCode string, msgParts ...string) {
		t.Helper()
		m := newMemberManager(t)
		err := tryImport(m, code, devName)
		if err == nil {
			t.Fatalf("ImportInvite(%s) unexpectedly succeeded", wantCode)
		}
		ce := asClientErr(t, err)
		if ce.Code != wantCode {
			t.Fatalf("ImportInvite error code = %s (%v), want %s", ce.Code, err, wantCode)
		}
		if !ce.Terminal {
			t.Fatalf("ImportInvite(%s) error should be terminal: %+v", wantCode, ce)
		}
		for _, part := range msgParts {
			if !strings.Contains(ce.Message, part) {
				t.Fatalf("ImportInvite(%s) message %q missing %q", wantCode, ce.Message, part)
			}
		}
		if sts := m.Statuses(); len(sts) != 0 {
			t.Fatalf("failed ImportInvite left local network profile behind: %+v", sts)
		}
		// 错误信息不得回显邀请码载荷（注意不能只查 "GLI1"：格式提示语本身会包含前缀说明）。
		snippet := code
		if len(snippet) > 28 {
			snippet = snippet[len("GLI1-"):][:24]
		}
		if len(snippet) >= 16 && strings.Contains(ce.Message+ce.Error(), snippet) {
			t.Fatalf("error leaks invite code payload: %v", ce)
		}
	}

	// 1) 初始邀请码 + 成员 A（模拟设备 1，127.77.0.1）。
	inv1 := host.invite(client.TTL1Day)
	if inv1.Code == "" || inv1.Expired || inv1.NeverExpires {
		t.Fatalf("unexpected invite1: %+v", inv1)
	}
	m1 := newMemberAtSlot(t, env, 1, inv1.Code, "device-A")
	waitListening(t, m1.m, m1.nid, "tcp", ext, 6*time.Second)
	checkEcho(m1, "member-A-initial")

	// 2) 被篡改的邀请码：校验和错误（复制损坏）、有效校验和但邀请密钥错误、有效校验和但指纹被换。
	t.Run("tampered_codes_rejected", func(t *testing.T) {
		// 2a. 篡改载荷区的一个字符（仍为合法 z-base-32 字符）→ 校验和失败；本地即拒绝，不触网。
		bad := []byte(inv1.Code)
		idx := len("GLI1-") + 2 // 第一组数据区内的字符，避开末尾补位字符
		if bad[idx] == 'a' {
			bad[idx] = 'b'
		} else {
			bad[idx] = 'a'
		}
		expectImportRejected(string(bad), "tamper-checksum", client.ErrCodeInviteChecksum, "校验失败")
		// 前缀/版本错误。
		expectImportRejected("GLI2"+inv1.Code[4:], "tamper-version", client.ErrCodeInviteVersion)
		expectImportRejected("not-an-invite", "tamper-format", client.ErrCodeInviteMalformed)

		// 2b. 校验和合法但邀请密钥被换：到达服务端，必须被服务端拒绝 INVITE_INVALID。
		decoded := decodeInvite(t, inv1.Code)
		wrongKeyInv := decoded
		wrongKeyInv.InviteKey = newInviteKey(t)
		expectImportRejected(encodeInvite(t, wrongKeyInv), "tamper-wrong-key", protocol.CodeInviteInvalid, "新的邀请码")
		// 篡改后的 network_id（保持校验和合法）：ROOM_NOT_FOUND → 客户端映射为可重试的房间暂不存在，
		// 但不能成功加入，也不得残留本地档案。这里直接验证“非成功 + 无本地档案”。
		wrongNetInv := decoded
		wrongNetInv.NetworkID = newNetworkID(t)
		mWrongNet := newMemberManager(t)
		if err := tryImport(mWrongNet, encodeInvite(t, wrongNetInv), "tamper-wrong-net"); err == nil {
			t.Fatal("ImportInvite with forged network_id unexpectedly succeeded")
		}
		if len(mWrongNet.Statuses()) != 0 {
			t.Fatal("forged network_id import left local profile")
		}

		// 2c. 校验和合法但证书指纹被换：客户端在 TLS 握手阶段拒绝（FINGERPRINT_MISMATCH），
		//     不会发送邀请密钥/设备公钥，也不会有本地档案。
		badFPInv := decoded
		badFPInv.CertFingerprint[0] ^= 0xff
		if badFPInv.CertFingerprint == decoded.CertFingerprint || badFPInv.CertFingerprint.IsZero() {
			t.Fatal("test setup: fingerprint not altered")
		}
		expectImportRejected(encodeInvite(t, badFPInv), "tamper-fingerprint", client.ErrCodeFingerprintMismatch)
		// 服务端成员列表仍只有 A。
		room, err := host.m.RefreshRoom(host.nid)
		if err != nil || len(room.Members) != 1 {
			t.Fatalf("server membership changed by rejected imports: %v %+v", err, room.Members)
		}
	})

	// 3) 更换邀请码 → m2（设备 2，127.77.0.2）用新码加入；A 仍在线可用。
	inv2 := host.invite(client.TTL7Days)
	if inv2.Code == inv1.Code || inv2.ExpiresAt <= inv1.ExpiresAt {
		t.Fatalf("invite2 did not rotate/expire later: %+v vs %+v", inv2, inv1)
	}
	m2 := newMemberAtSlot(t, env, 2, inv2.Code, "device-B")
	waitListening(t, m2.m, m2.nid, "tcp", ext, 6*time.Second)
	checkEcho(m1, "member-A-after-rotation")
	checkEcho(m2, "member-B-joined")

	// 4) 旧邀请码对新加入失效，提示向房主索取新邀请码；A 的已有会话不受影响。
	expectImportRejected(inv1.Code, "stale-code-device", protocol.CodeInviteInvalid, "已被房主更换", "新的邀请码")
	checkEcho(m1, "member-A-still-ok")

	// 5) 踢人：A 被移出 → 终态提示；本地监听关闭；B 不受影响。
	t.Run("kick_revokes_and_notifies", func(t *testing.T) {
		res, err := host.m.KickMember(host.nid, m1.net.MemberID.String())
		if err != nil {
			t.Fatalf("KickMember: %v", err)
		}
		if !strings.Contains(res.Notice, "更换邀请码") {
			t.Fatalf("kick notice missing rotation advice: %q", res.Notice)
		}
		if len(res.Room.Members) != 1 || res.Room.Members[0].DeviceName != "device-B" || !res.Room.Members[0].Online {
			t.Fatalf("host snapshot after kick: %+v", res.Room.Members)
		}
		// 被踢成员进入终态 error/Removed，并给出明确中文提示。
		var sel client.NetworkStatus
		waitFor(t, 6*time.Second, "kicked member terminal state", func() bool {
			st, ok := m1.m.Status(m1.nid)
			if !ok {
				return false
			}
			sel = st
			return st.State == client.StateError && st.Removed && !st.Connected
		})
		if sel.ErrorCode != client.ErrCodeKicked && sel.ErrorCode != client.ErrCodeDeviceRevoked {
			t.Fatalf("kicked member error code = %s, want KICKED/DEVICE_REVOKED", sel.ErrorCode)
		}
		if !strings.Contains(sel.ErrorMessage, "移出") || !strings.Contains(sel.ErrorMessage, "重新导入") || !strings.Contains(sel.ErrorMessage, "新的邀请码") {
			t.Fatalf("kicked member message not actionable: %q", sel.ErrorMessage)
		}
		if sel.NeedsInvite {
			t.Fatalf("kicked member wrongly flagged NeedsInvite: %+v", sel)
		}
		// 成员回环监听已关闭：连接被拒绝（不再转发任何流量）。
		waitFor(t, 5*time.Second, "kicked member loopback listener closed", func() bool {
			c, derr := net.DialTimeout("tcp4", memberTCPAddr(t, m1.net, ext), 200*time.Millisecond)
			if derr != nil {
				return true
			}
			_ = c.Close()
			return false
		})
		// 成员的本地运行标志/状态已持久化（重开 Manager 后仍是终态提示）。
		cfgText := readHostConfigFile(t, m1.m)
		if strings.Contains(cfgText, "invite_keys") || strings.Contains(cfgText, "device_seeds") || strings.Contains(cfgText, "glhost_") || strings.Contains(cfgText, inv1.Code) {
			t.Fatalf("member config.json leaks secrets: %s", cfgText)
		}
		// B 仍在线可用。
		checkEcho(m2, "member-B-after-kick")
	})

	// 6) 被踢设备即使拿到当前有效邀请码也不能恢复/重新加入（墓碑按设备公钥生效）。
	if err := tryImport(m1.m, inv2.Code, "device-A"); err == nil {
		t.Fatal("kicked device re-imported with still-valid invite before rotation")
	} else {
		ce := asClientErr(t, err)
		if ce.Code != protocol.CodeDeviceRevoked || !ce.Terminal {
			t.Fatalf("kicked re-import error = %+v, want terminal DEVICE_REVOKED", ce)
		}
		if !strings.Contains(ce.Message, "更换邀请码") || !strings.Contains(ce.Message, "重新导入") {
			t.Fatalf("kicked re-import message missing rotation advice: %q", ce.Message)
		}
	}
	var afterReimport client.NetworkStatus
	waitFor(t, 6*time.Second, "kicked member stays terminal after failed re-import", func() bool {
		st, ok := m1.m.Status(m1.nid)
		if !ok {
			return false
		}
		afterReimport = st
		return st.State == client.StateError && st.Removed && st.ErrorCode == client.ErrCodeDeviceRevoked
	})
	if afterReimport.NeedsInvite {
		t.Fatalf("revoked device flagged NeedsInvite instead of Removed: %+v", afterReimport)
	}
	if c, derr := net.DialTimeout("tcp4", memberTCPAddr(t, m1.net, ext), 250*time.Millisecond); derr == nil {
		_ = c.Close()
		t.Fatal("kicked member loopback listener reopened after failed re-import")
	}

	// 7) 房主更换邀请码（inv3，长期）：墓碑清空，旧码 inv2 对新设备失效；同一设备 A 用 inv3 重新加入成功。
	inv3 := host.invite(client.TTLNever)
	if inv3.Code == inv2.Code || !inv3.NeverExpires || inv3.ExpiresAt != 0 {
		t.Fatalf("invite3 unexpected: %+v", inv3)
	}
	expectImportRejected(inv2.Code, "old-code-after-second-rotation", protocol.CodeInviteInvalid, "新的邀请码")
	oldMemberID := m1.net.MemberID.String()
	npRe := importMember(t, m1.m, inv3.Code, "device-A-rejoined")
	if npRe.NetworkID.String() != m1.nid {
		t.Fatalf("rejoined network id mismatch")
	}
	if npRe.MemberID.String() == oldMemberID || npRe.MemberID.IsZero() {
		t.Fatalf("rejoined member_id = %s, old = %s", npRe.MemberID, oldMemberID)
	}
	reSt := waitOnline(t, m1.m, m1.nid, 8*time.Second)
	if reSt.Removed || reSt.State != client.StateOnline || !reSt.HostOnline {
		t.Fatalf("rejoined member status unexpected: %+v", reSt)
	}
	waitListening(t, m1.m, m1.nid, "tcp", ext, 6*time.Second)
	checkEcho(m1, "member-A-rejoined-echo")
	checkEcho(m2, "member-B-still-ok")

	// 8) 邀请码过期只阻止新加入：invExp（1 秒）过期后新设备被拒（INVITE_EXPIRED，提示新的邀请码），
	//    已加入的 A（用 inv1 加入）与 B（用 inv2 加入）仍在线且回显正常。
	invExp := host.invite(1 * time.Second)
	time.Sleep(2300 * time.Millisecond)
	expectImportRejected(invExp.Code, "late-device", protocol.CodeInviteExpired, "已过期", "新的邀请码")
	checkEcho(m1, "member-A-after-invite-expiry")
	checkEcho(m2, "member-B-after-invite-expiry")
	room, err := host.m.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("host RefreshRoom: %v", err)
	}
	if len(room.Members) != 2 {
		t.Fatalf("host members = %d, want 2: %+v", len(room.Members), room.Members)
	}
	for _, mem := range room.Members {
		if !mem.Online {
			t.Fatalf("member %s offline at end: %+v", mem.DeviceName, mem)
		}
	}
	// 房主邀请码状态：仍有本地密钥可复制，且按本机时间显示已过期提示。
	hst := mustStatus(t, host.m, host.nid)
	if hst.Invite == nil || !hst.Invite.Available || !hst.Invite.Expired {
		t.Fatalf("host invite status unexpected: %+v", hst.Invite)
	}
	cur, err := host.m.CurrentInvite(host.nid)
	if err != nil || cur.Code != invExp.Code || !cur.Expired {
		t.Fatalf("CurrentInvite after expiry: err=%v expired=%v", err, cur.Expired)
	}
}
