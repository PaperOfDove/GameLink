package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

var qaHex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// TestQA03_FingerprintHashFormat 验证设备指纹哈希的格式/已知向量/不可逆性（输出为 64 位小写 hex，不含原始分量）。
func TestQA03_FingerprintHashFormat(t *testing.T) {
	const want = "1751e6f2e5229e3c77600d9231b81f1b44375bd3bf9cec78519d47396ebff5db"
	h := protocol.HashDeviceFingerprint("gamelink-test/machine-guid", "00112233-4455-6677-8899-aabbccddeeff")
	if h.String() != want {
		t.Fatalf("HashDeviceFingerprint known vector = %s, want %s", h, want)
	}
	if !qaHex64.MatchString(h.String()) {
		t.Fatalf("fingerprint hash not 64 lowercase hex: %q", h.String())
	}
	if strings.Contains(h.String(), "00112233") || strings.Contains(h.String(), "machine-guid") {
		t.Fatal("fingerprint hash embeds raw component")
	}
	// 分量顺序/数量敏感：任何变化产生不同哈希。
	h2 := protocol.HashDeviceFingerprint("gamelink-test/machine-guid", "00112233-4455-6677-8899-aabbccddeefe")
	h3 := protocol.HashDeviceFingerprint("gamelink-test/machine-guid")
	h4 := protocol.HashDeviceFingerprint("00112233-4455-6677-8899-aabbccddeeff", "gamelink-test/machine-guid")
	if h2 == h || h3 == h || h4 == h || h2 == h3 || h2 == h4 || h3 == h4 {
		t.Fatal("distinct fingerprint inputs produced identical hashes")
	}
	if protocol.HashDeviceFingerprint() != protocol.HashDeviceFingerprint("") {
		// 空列表与单个空串分量不同（长度前缀域分离）——这是实现定义的；这里只断言不会 panic。
	}
	for _, s := range []string{h.String(), h2.String(), h3.String(), h4.String()} {
		if !qaHex64.MatchString(s) || s == strings.Repeat("0", 64) {
			t.Fatalf("fingerprint hash malformed: %q", s)
		}
	}
	// 客户端外部 API 只暴露哈希：注入的原始分量不出现在返回值中。
	fp := newQAFP("qa/secret-machine-guid", "00112233-4455-6677-8899-aabbccddeeff")
	cl := newQAClient(t, newQAEnv(t, nil), fp, "FPHashPC")
	got, err := cl.mgr.FingerprintHash()
	if err != nil {
		t.Fatalf("FingerprintHash: %v", err)
	}
	if !qaHex64.MatchString(got) || strings.Contains(got, "00112233") {
		t.Fatalf("client FingerprintHash() = %q, want 64 hex without raw parts", got)
	}
	if got != protocol.HashDeviceFingerprint("qa/secret-machine-guid", "00112233-4455-6677-8899-aabbccddeeff").String() {
		t.Fatalf("client FingerprintHash() differs from protocol hash")
	}
	rawCfg, err := os.ReadFile(filepath.Join(cl.dir, "config.json"))
	if err == nil && (strings.Contains(string(rawCfg), "00112233") || strings.Contains(string(rawCfg), "qa/secret-machine-guid")) {
		t.Fatal("client config file contains raw fingerprint components")
	}
}

// TestQA03_FingerprintBindingServer 用原始协议验证：同网络指纹唯一、多网络独立、恢复需指纹+签名、
// 接管不使成员离线、踢出永久拉黑并跨服务端重启保留、状态/快照不含原始分量。
func TestQA03_FingerprintBindingServer(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 指纹网络")

	// ---- 成员 A 加入（合成指纹 device-A / seedA）----
	key1, _ := f.createInvite(t, 86400)
	seedA := qaNewDeviceSeed(t)
	fpA := qaFPHash("device-A")
	cA := env.dialRawHello(t)
	authA := callOK[protocol.MemberAuthData](t, cA, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key1, DevicePublicKey: seedA.PublicKey(), FingerprintHash: fpA, DeviceName: "DeviceAPC"})
	if authA.Role != protocol.RoleGuest {
		t.Fatalf("member A join role = %v", authA.Role)
	}
	midA := authA.MemberID

	// ---- 同网络同指纹重复加入 → FINGERPRINT_IN_USE（新邀请码/新设备种子也不行）----
	key2, _ := f.createInvite(t, 86400)
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key2, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpA, DeviceName: "DeviceA2PC"}, protocol.CodeFingerprintInUse)

	// ---- 不同指纹用同一有效邀请码加入 → 成功 ----
	seedC := qaNewDeviceSeed(t)
	fpC := qaFPHash("device-C")
	cC := env.dialRawHello(t)
	authC := callOK[protocol.MemberAuthData](t, cC, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key2, DevicePublicKey: seedC.PublicKey(), FingerprintHash: fpC, DeviceName: "DeviceCPC"})
	midC := authC.MemberID

	// ---- A 断开后记录保留：仍是离线成员，同指纹仍 FINGERPRINT_IN_USE ----
	_ = cA.conn.CloseWithError(0, "qa: member A disconnect")
	qaWaitFor(t, 4*time.Second, "host sees member A offline", func() bool {
		st := rawGet(t, f.host, f.nid)
		m, ok := rawFindMember(st, midA)
		return ok && !m.Online
	})
	key3, _ := f.createInvite(t, 86400)
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key3, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpA, DeviceName: "DeviceA3PC"}, protocol.CodeFingerprintInUse)

	// ---- 多网络独立成员：同一指纹可在另一网络加入（独立成员 ID/种子/邀请）----
	nid2 := qaNewNetworkID(t)
	host2 := env.dialRaw(t)
	host2.hostLogin(env)
	callOK[protocol.NetworkData](t, host2, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nid2, Name: "QA 指纹第二网络", DeviceName: "RawHost2PC"})
	keyN2 := qaNewInviteKey(t)
	callOK[protocol.InviteData](t, host2, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nid2, KeyHash: keyN2.Hash(), TTLSeconds: 86400})
	cN2 := env.dialRawHello(t)
	authN2 := callOK[protocol.MemberAuthData](t, cN2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: nid2, InviteKey: keyN2, DevicePublicKey: seedA.PublicKey(), FingerprintHash: fpA, DeviceName: "DeviceAPC"})
	if authN2.MemberID == midA {
		t.Fatalf("same fingerprint joined second network with identical member id %s", qaShort(midA.String()))
	}
	if _, ok := rawFindMember(rawGet(t, host2, nid2), authN2.MemberID); !ok {
		t.Fatal("second network missing member joined with same fingerprint")
	}

	// ---- MEMBER_RESUME 校验：指纹不符 / 签名错误 / 成员不存在 ----
	resumeAttempt := func(nid protocol.NetworkID, mid protocol.MemberID, fp protocol.DeviceFingerprintHash, seed protocol.DeviceSeed, want string) {
		t.Helper()
		c := env.dialRawHello(t)
		sig := protocol.SignMemberResume(seed.PrivateKey(), c.lastNonce, nid, mid)
		callErrAPI(t, c, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: nid, MemberID: mid, FingerprintHash: fp, Signature: sig}, want)
	}
	resumeAttempt(f.nid, midC, fpA, seedC, protocol.CodeFingerprintMismatch)         // 指纹不符
	resumeAttempt(f.nid, midC, fpC, seedA, protocol.CodeUnauthorized)                // 签名错误（另一设备种子）
	resumeAttempt(f.nid, qaFakeMemberID(t), fpC, seedC, protocol.CodeMemberNotFound) // 成员不存在
	resumeAttempt(qaNewNetworkID(t), midC, fpC, seedC, protocol.CodeNetworkNotFound) // 网络不存在

	// ---- 接管：新连接恢复成功；旧连接收到 EVENT_GOING_AWAY{replaced} 并以 ConnErrGoingAway 关闭；成员保持在线 ----
	revBefore := rawGet(t, f.host, f.nid).Revision
	// 规范：同一秒内重连且 last_seen_at 未变可不递增 revision；跨秒后接管应 revision++。
	time.Sleep(1100 * time.Millisecond)
	cC2 := env.dialRawHello(t)
	sigC2 := protocol.SignMemberResume(seedC.PrivateKey(), cC2.lastNonce, f.nid, midC)
	resumeData := callOK[protocol.MemberAuthData](t, cC2, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: f.nid, MemberID: midC, FingerprintHash: fpC, Signature: sigC2})
	if resumeData.MemberID != midC || resumeData.Role != protocol.RoleGuest {
		t.Fatalf("resume result wrong: %+v", resumeData)
	}
	gaFrame := cC.waitEvent(protocol.TypeEventGoingAway, 5*time.Second)
	var ga protocol.GoingAwayEvent
	if err := protocol.DecodePayload(gaFrame, &ga); err != nil {
		t.Fatalf("decode GOING_AWAY: %v", err)
	}
	if ga.Reason != "replaced" {
		t.Fatalf("GOING_AWAY reason = %q, want replaced", ga.Reason)
	}
	cC.expectClosed(protocol.ConnErrGoingAway, 5*time.Second)
	// 旧连接关闭不得把成员置离线；接管后成员在线、revision 增长。
	deadline := time.Now().Add(2 * time.Second)
	for {
		st := rawGet(t, f.host, f.nid)
		m, _ := rawFindMember(st, midC)
		if m.Online && st.Revision > revBefore {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("member C not kept online after takeover: %+v rev=%d (before %d)", m, st.Revision, revBefore)
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)
	if m, ok := rawFindMember(rawGet(t, f.host, f.nid), midC); !ok || !m.Online {
		t.Fatalf("member C went offline after old connection closed: %+v (ok=%v)", m, ok)
	}

	// ---- 快照/响应隐私：成员快照不含 device_public_key/fingerprint_hash（字符串形式）----
	hostInbound := f.host.inboundRaw()
	for name, secret := range map[string]string{"fpA": fpA.String(), "fpC": fpC.String(), "seedC pub": seedC.PublicKey().String(), "seedA pub": seedA.PublicKey().String()} {
		if strings.Contains(hostInbound, secret) {
			t.Fatalf("host inbound control frames leaked member secret material %s", name)
		}
	}
	if strings.Contains(hostInbound, "fingerprint_hash") || strings.Contains(hostInbound, "device_public_key") {
		t.Fatal("host inbound control frames contain member private field names")
	}

	// ---- 踢出成员 C（在线）：EVENT_KICKED + ConnErrKicked；记录移除；指纹永久拉黑 ----
	callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: midC})
	kf := cC2.waitEvent(protocol.TypeEventKicked, 5*time.Second)
	var ke protocol.KickedEvent
	if err := protocol.DecodePayload(kf, &ke); err != nil {
		t.Fatalf("decode KICKED: %v", err)
	}
	if ke.MemberID != midC || ke.NetworkID != f.nid {
		t.Fatalf("KICKED event wrong: %+v", ke)
	}
	cC2.expectClosed(protocol.ConnErrKicked, 5*time.Second)
	st := rawGet(t, f.host, f.nid)
	if _, ok := rawFindMember(st, midC); ok {
		t.Fatal("kicked member C still in snapshot")
	}
	key4, _ := f.createInvite(t, 86400)
	// 新邀请码 + 新设备种子，但同一被拉黑指纹 → DEVICE_BANNED。
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key4, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpC, DeviceName: "DeviceC2PC"}, protocol.CodeDeviceBanned)
	// 拉黑优先于邀请校验：即使邀请密钥无效也返回 DEVICE_BANNED。
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: qaNewInviteKey(t), DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpC, DeviceName: "DeviceC2PC"}, protocol.CodeDeviceBanned)
	// 被踢成员 MEMBER_RESUME → DEVICE_BANNED（拉黑优先于成员不存在）。
	resumeAttempt(f.nid, midC, fpC, seedC, protocol.CodeDeviceBanned)
	// 另一设备指纹用同一邀请码可正常加入。
	seedD := qaNewDeviceSeed(t)
	cD := env.dialRawHello(t)
	callOK[protocol.MemberAuthData](t, cD, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key4, DevicePublicKey: seedD.PublicKey(), FingerprintHash: qaFPHash("device-D"), DeviceName: "DeviceDPC"})

	// ---- 持久化：ban 记录写入状态文件；state 不含原始分量 ----
	savedNet := qaSavedNetwork(t, qaServerState(t, env), f.nid)
	foundBan := false
	for _, b := range savedNet.BannedFingerprints {
		if b.FingerprintHash == fpC && b.FormerMemberID == midC && b.Reason == "kicked" && b.BannedAt > 0 {
			foundBan = true
		}
	}
	if !foundBan {
		t.Fatalf("persisted banned fingerprints missing kicked fpC: %+v", savedNet.BannedFingerprints)
	}
	stateRaw, err := os.ReadFile(env.stateFilePath())
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	if strings.Contains(string(stateRaw), "qa/synthetic-device") || strings.Contains(string(stateRaw), "device-C") {
		t.Fatal("state file contains raw fingerprint source components")
	}

	// ---- 服务端重启：拉黑/成员绑定保留；房主重开网络 ----
	// LN-003 审计：本用例仅使用原始协议客户端（不自动重连）；env.restart() 同步停机后旧连接均已关闭，
	// 下面重新 dialRaw/hostLogin 新建连接，不等待任何 client.Manager 的自动重连状态。
	env.restart()
	f.host = env.dialRaw(t)
	f.host.hostLogin(env)
	f.hostOpen(t, f.host, "RawHostPC", "")
	key5, _ := f.createInvite(t, 86400)
	expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: key5, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpC, DeviceName: "DeviceC3PC"}, protocol.CodeDeviceBanned)
	resumeAttempt(f.nid, midC, fpC, seedC, protocol.CodeDeviceBanned)
	// 未被拉黑的成员 D 仍可凭原指纹+签名恢复。
	seedD2 := qaNewDeviceSeed(t)
	_ = seedD2
	// 上一步的 D 使用 seedD，但 cD 连接已随停机断开；重新恢复需要 memberID：从快照取 deviceD 的成员。
	st = rawGet(t, f.host, f.nid)
	var midD protocol.MemberID
	for _, m := range st.Members {
		if m.DeviceName == "DeviceDPC" {
			midD = m.MemberID
		}
	}
	if midD.IsZero() {
		t.Fatalf("member D missing after restart: %+v", st.Members)
	}
	cD2 := env.dialRawHello(t)
	sigD := protocol.SignMemberResume(seedD.PrivateKey(), cD2.lastNonce, f.nid, midD)
	callOK[protocol.MemberAuthData](t, cD2, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: f.nid, MemberID: midD, FingerprintHash: qaFPHash("device-D"), Signature: sigD})
	// 被拉黑指纹在另一个网络（未在该网络被踢）仍可加入：拉黑按网络隔离。
	host2b := env.dialRaw(t)
	host2b.hostLogin(env)
	callOK[protocol.NetworkData](t, host2b, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{NetworkID: nid2, DeviceName: "RawHost2PC"})
	keyN2b := qaNewInviteKey(t)
	callOK[protocol.InviteData](t, host2b, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nid2, KeyHash: keyN2b.Hash(), TTLSeconds: 86400})
	cN2b := env.dialRawHello(t)
	callOK[protocol.MemberAuthData](t, cN2b, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: nid2, InviteKey: keyN2b, DevicePublicKey: seedC.PublicKey(), FingerprintHash: fpC, DeviceName: "DeviceCPC"})
}

// TestQA03_ClientFingerprintBindingChange 用 client.Manager 公共 API 验证：指纹绑定缓存、同网络唯一（本地不建档案）、
// 多网络独立身份/回环、踢出拉黑新码仍拒、重启恢复（resume）、指纹变化启动即作废旧凭据并终态、
// 旧服务端记录离线留待房主踢出、换新指纹后重新加入、旧指纹拉黑。
func TestQA03_ClientFingerprintBindingChange(t *testing.T) {
	c := newQACluster(t, "QA 指纹客户端")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。
	fpA := newQAFP("qa/fp", "guest-device-A")
	guest, gst := c.join(t, "GuestFPPC", fpA)
	oldMID := gst.MyMemberID
	if gst.MyRole != protocol.RoleGuest || oldMID == "" {
		t.Fatalf("guest join status wrong: %+v", gst)
	}
	hashA, err := guest.mgr.FingerprintHash()
	if err != nil || !qaHex64.MatchString(hashA) {
		t.Fatalf("guest FingerprintHash = %q, err=%v", hashA, err)
	}
	// 本地档案缓存绑定指纹哈希；config.json 只含哈希，不含原始分量。
	cfgRaw, rerr := os.ReadFile(filepath.Join(guest.dir, "config.json"))
	if rerr != nil {
		t.Fatalf("read guest config.json: %v", rerr)
	}
	if !strings.Contains(string(cfgRaw), hashA) || !strings.Contains(string(cfgRaw), oldMID) {
		t.Fatal("guest config.json missing bound fingerprint hash or member id")
	}
	if strings.Contains(string(cfgRaw), "qa/fp") || strings.Contains(string(cfgRaw), "guest-device-A") {
		t.Fatal("guest config.json contains raw fingerprint components")
	}
	// 同网络同指纹（另一客户端实例，新邀请码）→ FINGERPRINT_IN_USE，且不创建本地档案。
	invDup := c.hostInvite(86400)
	dup := newQAClient(t, c.env, newQAFP("qa/fp", "guest-device-A"), "DupFPPC")
	_, err = dup.mgr.ImportInvite(qaOpCtx(t), invDup.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeFingerprintInUse)
	if sts := dup.mgr.Statuses(); len(sts) != 0 {
		t.Fatalf("failed duplicate-fingerprint import created local profile: %+v", sts)
	}
	if _, err := os.Stat(filepath.Join(dup.dir, "config.json")); err == nil {
		raw, _ := os.ReadFile(filepath.Join(dup.dir, "config.json"))
		if strings.Contains(string(raw), c.nid) {
			t.Fatal("failed duplicate-fingerprint import persisted network profile")
		}
	}
	// 不同指纹用同一邀请码加入 → 成功。
	_, ost := c.joinWith(t, invDup.Code, "OtherFPPC", newQAFP("qa/fp", "guest-device-B"))
	if ost.MyRole != protocol.RoleGuest || ost.MyMemberID == oldMID {
		t.Fatalf("other-fingerprint join wrong: %+v", ost)
	}

	// ---- 同客户端多网络：独立成员 ID、独立回环 IP；指纹为设备级共用 ----
	net2 := c.host.createNetwork("QA 指纹第二网络")
	nid2 := net2.NetworkID
	inv2 := qaInvite(t, c.host.mgr, nid2, client.TTL1DaySeconds)
	st2 := guest.importInvite(inv2.Code)
	mid2 := st2.MyMemberID
	if st2.MyRole != protocol.RoleGuest || mid2 == "" || mid2 == oldMID {
		t.Fatalf("second network join wrong: %+v", st2)
	}
	st1 := qaStatus(t, guest.mgr, c.nid)
	if st1.LoopbackIP == "" || st2.LoopbackIP == "" || st1.LoopbackIP == st2.LoopbackIP {
		t.Fatalf("multi-network loopback IPs not independent: %q vs %q", st1.LoopbackIP, st2.LoopbackIP)
	}
	qaWaitFor(t, 5*time.Second, "host sees guest in net2", func() bool {
		st := qaStatus(t, c.host.mgr, nid2)
		_, ok := qaMember(st, mid2)
		return ok
	})
	if len(guest.mgr.Statuses()) != 2 {
		t.Fatalf("guest statuses = %d, want 2 networks", len(guest.mgr.Statuses()))
	}

	// ---- 仅从第一网络踢出：guest 第一网络终态 KICKED 且本地身份作废；第二网络不受影响 ----
	// 跨客户端预检屏障：KickMember 按房主自己的快照查目标成员是否存在/角色。oldMID 是其他客户端加入的成员，
	// 等房主公开快照看到其在线且角色为访客后再踢，避免快照尚未应用加入事件时本地 MEMBER_NOT_FOUND。
	qaWaitMember(t, c.host.mgr, c.nid, oldMID, 6*time.Second, "host snapshot sees old guest online before kick", func(m protocol.Member) bool {
		return m.Online && m.Role == protocol.RoleGuest
	})
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), c.nid, oldMID); err != nil {
		t.Fatalf("host KickMember(guest in net1): %v", err)
	}
	qaWaitStatus(t, guest.mgr, c.nid, 6*time.Second, "kicked guest terminal", func(s client.NetworkStatus) bool {
		return s.Terminal && s.State == client.StateError && s.ErrorCode == client.ErrCodeKicked
	})
	kst := qaStatus(t, guest.mgr, c.nid)
	if kst.MyRole != 0 || kst.MyMemberID != "" || kst.OwnInvite != nil {
		t.Fatalf("kicked member local identity not invalidated: role=%v mid=%q own=%v", kst.MyRole, kst.MyMemberID, kst.OwnInvite != nil)
	}
	if s2 := qaStatus(t, guest.mgr, nid2); s2.State != client.StateOnline || s2.MyMemberID != mid2 || s2.MyRole != protocol.RoleGuest {
		t.Fatalf("kick in net1 affected net2 session: %+v", s2)
	}
	// 被踢指纹在第一网络用新邀请码加入 → DEVICE_BANNED（另一客户端实例同指纹）。
	invNew := c.hostInvite(86400)
	rejoin := newQAClient(t, c.env, newQAFP("qa/fp", "guest-device-A"), "RejoinFPPC")
	_, err = rejoin.mgr.ImportInvite(qaOpCtx(t), invNew.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeDeviceBanned)
	// 不同指纹用新邀请码可加入第一网络。
	fpD := newQAFP("qa/fp", "guest-device-D")
	joined, jst := c.joinWith(t, invNew.Code, "JoinedFPPC", fpD)
	if jst.MyRole != protocol.RoleGuest {
		t.Fatalf("new-fingerprint member role = %v", jst.MyRole)
	}
	_ = joined

	// ---- 客户端重启（指纹未变）：自动恢复同一成员身份（MEMBER_RESUME）----
	guest.reopen("")
	if err := guest.mgr.StartNetwork(nid2); err != nil {
		t.Fatalf("StartNetwork(net2) after reopen: %v", err)
	}
	s2r := qaWaitOnline(t, guest.mgr, nid2, 10*time.Second)
	if s2r.MyMemberID != mid2 || s2r.MyRole != protocol.RoleGuest {
		t.Fatalf("resume after restart changed identity: mid=%q role=%v (want %q guest)", s2r.MyMemberID, s2r.MyRole, mid2)
	}
	// 第一网络被踢终态持久化：不会自动连接，显式启动需新邀请码。
	if term := qaStatus(t, guest.mgr, c.nid); !term.Terminal || term.ErrorCode != client.ErrCodeKicked {
		t.Fatalf("kicked terminal not persisted across restart: %+v", term)
	}
	err = guest.mgr.StartNetwork(c.nid)
	qaExpectErrCode(t, err, client.ErrCodeNeedsInvite)

	// ---- 指纹变化：重启（NewManager 启动即比对）→ 本地旧凭据作废 + 终态 FINGERPRINT_CHANGED ----
	oldCfgRaw := cfgRaw
	_ = oldCfgRaw
	oldCfg, err := os.ReadFile(filepath.Join(guest.dir, "config.json"))
	if err != nil {
		t.Fatalf("read config before fp change: %v", err)
	}
	_ = oldCfg
	fpA.set("qa/fp", "guest-device-A-changed")
	guest.reopen("")
	changed := qaStatus(t, guest.mgr, nid2)
	if !changed.Terminal || changed.State != client.StateError || changed.ErrorCode != client.ErrCodeFingerprintChanged {
		t.Fatalf("fingerprint change not terminal FINGERPRINT_CHANGED: state=%s terminal=%v code=%s msg=%q", changed.State, changed.Terminal, changed.ErrorCode, changed.StatusMessage)
	}
	if changed.MyRole != 0 || changed.MyMemberID != "" || changed.Connected || changed.OwnInvite != nil {
		t.Fatalf("fingerprint change did not invalidate local identity: role=%v mid=%q connected=%v", changed.MyRole, changed.MyMemberID, changed.Connected)
	}
	err = guest.mgr.StartNetwork(nid2)
	qaExpectErrCode(t, err, client.ErrCodeNeedsInvite)
	err = guest.mgr.ConnectNetwork(qaOpCtx(t), nid2)
	qaExpectErrCode(t, err, client.ErrCodeNeedsInvite)
	// 本地配置已清除旧成员 ID 与旧指纹哈希。
	cfgChanged, _ := os.ReadFile(filepath.Join(guest.dir, "config.json"))
	if strings.Contains(string(cfgChanged), mid2) {
		t.Fatal("config.json still contains old member id after fingerprint change")
	}
	if strings.Contains(string(cfgChanged), hashA) {
		t.Fatal("config.json still contains old fingerprint hash after fingerprint change")
	}
	// 旧服务端记录保留且离线，等待房主踢出。
	qaWaitFor(t, 6*time.Second, "host sees old member record offline", func() bool {
		st := qaStatus(t, c.host.mgr, nid2)
		m, ok := qaMember(st, mid2)
		return ok && !m.Online
	})
	// 房主踢出旧记录 → 旧指纹进入永久拉黑集合（不是新指纹）。
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), nid2, mid2); err != nil {
		t.Fatalf("host kick old fingerprint record: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "old member removed after kick", func() bool {
		st := qaStatus(t, c.host.mgr, nid2)
		_, ok := qaMember(st, mid2)
		return !ok
	})
	// 新指纹 + 新邀请码：同一客户端（档案仍在）重新加入同一网络 → 新成员 ID，在线。
	invN2 := qaInvite(t, c.host.mgr, nid2, client.TTL1DaySeconds)
	newSt := guest.importInvite(invN2.Code)
	if newSt.MyMemberID == "" || newSt.MyMemberID == mid2 || newSt.MyRole != protocol.RoleGuest || newSt.Terminal {
		t.Fatalf("rejoin with new fingerprint wrong: %+v", newSt)
	}
	// 旧指纹（被踢者）用同一新邀请码从另一客户端加入 → DEVICE_BANNED。
	oldfpAgain := newQAClient(t, c.env, newQAFP("qa/fp", "guest-device-A"), "OldFPAgainPC")
	_, err = oldfpAgain.mgr.ImportInvite(qaOpCtx(t), invN2.Code, client.ImportOptions{})
	qaExpectErrCode(t, err, protocol.CodeDeviceBanned)
	// 被拉黑旧指纹不会让新指纹受影响：host 快照里新成员在线。
	qaWaitFor(t, 5*time.Second, "host sees rejoined member online", func() bool {
		st := qaStatus(t, c.host.mgr, nid2)
		m, ok := qaMember(st, newSt.MyMemberID)
		return ok && m.Online
	})

	// ---- 数据目录不含原始指纹分量（任何文件）----
	entries, derr := os.ReadDir(guest.dir)
	if derr != nil {
		t.Fatalf("read guest dir: %v", derr)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(guest.dir, e.Name()))
		if rerr != nil {
			t.Fatalf("read guest/%s: %v", e.Name(), rerr)
		}
		if strings.Contains(string(raw), "guest-device-A") || strings.Contains(string(raw), "qa/fp") {
			t.Fatalf("guest data file %s contains raw fingerprint source components", e.Name())
		}
	}

	// host 数据目录也不含原始分量。
	hents, _ := os.ReadDir(c.host.dir)
	for _, e := range hents {
		if e.IsDir() {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(c.host.dir, e.Name()))
		if strings.Contains(string(raw), "qa/device") || strings.Contains(string(raw), "host-QA") {
			t.Fatalf("host data file %s contains raw fingerprint source components", e.Name())
		}
	}
	_ = config.RoleMember
}

// TestQA03_FingerprintChangedDetectedOnReconnect 验证运行中的成员在“每次连接前”重新计算指纹：
// 停止网络后本机指纹变化 → StartNetwork 不再拿旧 member_id 恢复，而是立即作废旧凭据并进入终态 FINGERPRINT_CHANGED；
// 旧服务端记录保留离线待房主踢出；把指纹改回去也不会自动恢复旧身份（本地凭据已作废）。
func TestQA03_FingerprintChangedDetectedOnReconnect(t *testing.T) {
	c := newQACluster(t, "QA 重连指纹变化")
	fp := newQAFP("qa/fp-reconnect", "device-original")
	guest, gst := c.join(t, "ReconnectFPPC", fp)
	oldMID := gst.MyMemberID
	if oldMID == "" || gst.MyRole != protocol.RoleGuest {
		t.Fatalf("guest join wrong: %+v", gst)
	}
	if err := guest.mgr.StopNetwork(c.nid); err != nil {
		t.Fatalf("StopNetwork: %v", err)
	}
	// 本机指纹变化（例如换主板/重装系统），进程未重启。
	fp.set("qa/fp-reconnect", "device-after-hardware-change")
	if err := guest.mgr.StartNetwork(c.nid); err != nil {
		// StartNetwork 允许返回终态错误码 FINGERPRINT_CHANGED 或 nil（状态异步/同步进入终态）；二者都接受，
		// 但必须是 FINGERPRINT_CHANGED，而不是其它错误。
		ce := qaClientErr(t, err)
		if ce.Code != client.ErrCodeFingerprintChanged {
			t.Fatalf("StartNetwork with changed fingerprint error = %s (%s), want FINGERPRINT_CHANGED", ce.Code, ce.Message)
		}
	}
	st := qaWaitStatus(t, guest.mgr, c.nid, 6*time.Second, "terminal FINGERPRINT_CHANGED on reconnect", func(s client.NetworkStatus) bool {
		return s.Terminal && s.State == client.StateError && s.ErrorCode == client.ErrCodeFingerprintChanged
	})
	if st.MyRole != 0 || st.MyMemberID != "" || st.Connected {
		t.Fatalf("reconnect fingerprint change did not invalidate identity: role=%v mid=%q connected=%v", st.MyRole, st.MyMemberID, st.Connected)
	}
	// 旧服务端记录仍在且离线（未被自动删除/修改），等待房主踢出。
	qaWaitFor(t, 6*time.Second, "host sees old member offline and retained", func() bool {
		m, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), oldMID)
		return ok && !m.Online
	})
	// 改回原指纹也不会恢复：本地成员凭据/种子已作废 → StartNetwork 仍要求新邀请。
	fp.set("qa/fp-reconnect", "device-original")
	err := guest.mgr.StartNetwork(c.nid)
	qaExpectErrCode(t, err, client.ErrCodeNeedsInvite)
	if st2 := qaStatus(t, guest.mgr, c.nid); st2.MyMemberID != "" || st2.MyRole != 0 {
		t.Fatalf("restored fingerprint resurrected invalidated identity: %+v", st2)
	}
	// 房主踢出旧记录后，新邀请码 + 新指纹（换回原指纹也可作为新设备身份）可重新加入。
	if _, err := c.host.mgr.KickMember(qaCtx(t, 6*time.Second), c.nid, oldMID); err != nil {
		t.Fatalf("host kick old record: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "old record removed", func() bool {
		_, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), oldMID)
		return !ok
	})
	inv := c.hostInvite(client.TTL1DaySeconds)
	rejoin := newQAClient(t, c.env, newQAFP("qa/fp-reconnect", "device-after-hardware-change"), "ReconnectNewFPPC")
	nst := rejoin.importInvite(inv.Code)
	if nst.MyRole != protocol.RoleGuest || nst.MyMemberID == "" || nst.MyMemberID == oldMID {
		t.Fatalf("rejoin after kick with changed fingerprint wrong: %+v", nst)
	}
}
