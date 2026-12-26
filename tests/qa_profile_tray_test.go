package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

func qaDisplay(nickname, deviceName string) (primary, secondary string) {
	if nickname != "" {
		return nickname, deviceName
	}
	return deviceName, ""
}

// TestQA07_NicknameRules 验证协议昵称规则（trim、宽度 16 列、CJK/全角/emoji=2、组合/ZWJ/VS16/国旗、字节上限、控制/格式字符）。
func TestQA07_NicknameRules(t *testing.T) {
	// trim
	if got := protocol.NormalizeNickname(" \t\u3000小明\u00a0\n "); got != "小明" {
		t.Fatalf("NormalizeNickname trim = %q, want 小明", got)
	}
	if protocol.NormalizeNickname("   ") != "" {
		t.Fatal("whitespace-only nickname should normalize to empty")
	}
	// 宽度计数
	widthCases := []struct {
		name string
		s    string
		want int
	}{
		{"ascii", "abc", 3},
		{"cjk", "汉字", 4},
		{"fullwidth", "ＡＢ", 4},
		{"emoji", "😀😀", 4},
		{"family_zwj", "👨‍👩‍👧‍👦", 2},
		{"technologist_zwj", "👩‍💻", 2},
		{"heart_vs16", "❤️", 2},
		{"keycap_1", "1️⃣", 2},
		{"flag_cn", "🇨🇳", 2},
		{"flag_pair", "🇨🇳🇺🇸", 4},
		{"combining", "e\u0301", 1},
		{"mixed", "AB汉字😀😀", 2 + 4 + 4},
	}
	for _, tc := range widthCases {
		w, ok := protocol.NicknameWidth(tc.s)
		if !ok || w != tc.want {
			t.Fatalf("NicknameWidth(%s %q) = %d (ok=%v), want %d", tc.name, tc.s, w, ok, tc.want)
		}
	}
	// 合法/非法边界
	validCases := []string{
		"", strings.Repeat("a", 16), strings.Repeat("汉", 8), strings.Repeat("Ａ", 8), strings.Repeat("😀", 8),
		"AB汉字😀😀😀😀", "ABCD汉字😀😀😀😀", "小明", "player-nick",
		"a" + strings.Repeat("\u0301", 63), // 1 列、127 字节（Mn 宽 0）
		"👨‍👩‍👧‍👦👨‍👩‍👧‍👦", "-_-!!", "©️", "1️⃣2️⃣",
	}
	for _, s := range validCases {
		if err := protocol.ValidateNickname(protocol.NormalizeNickname(s)); err != nil {
			t.Fatalf("nickname %q should be valid: %v", s, err)
		}
	}
	invalidCases := []struct {
		name string
		s    string
	}{
		{"17_ascii", strings.Repeat("a", 17)},
		{"9_cjk", strings.Repeat("汉", 9)},
		{"9_fullwidth", strings.Repeat("Ａ", 9)},
		{"9_emoji", strings.Repeat("😀", 9)},
		{"mixed_17", "AB汉字😀😀😀😀CDE"},
		{"control_nul", "a\x00b"},
		{"control_bell", "ab\u0007"},
		{"newline", "a\nb"},
		{"zero_width_space_format", "a\u200bb"},
		{"bom_format", "\ufeffab"},
		{"bytes_over_128", "a" + strings.Repeat("\u0301", 64)}, // 129 字节，宽度仍 1
		{"invalid_utf8", string([]byte{0xff, 0xfe, 'a'})},
	}
	for _, tc := range invalidCases {
		if err := protocol.ValidateNickname(tc.s); err == nil {
			t.Fatalf("nickname %s (%q) should be invalid", tc.name, tc.s)
		}
	}
}

// TestQA07_NicknameSyncAndDisplay 用真实 client.Manager 验证全局昵称：规范化、持久化/清空、重复允许、
// 实时同步到房主/成员快照、成员多网络全局同步、离线改名重连同步；设备名只读、空昵称回退设备名显示；
// 成员/邀请者/隧道所有者展示规则所需数据正确。
func TestQA07_NicknameSyncAndDisplay(t *testing.T) {
	c := newQACluster(t, "QA 昵称网络")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	// 初始：无昵称；设备名为注入的只读设备名。
	if c.host.mgr.Nickname() != "" {
		t.Fatalf("initial host nickname = %q, want empty", c.host.mgr.Nickname())
	}
	if c.host.mgr.DeviceName() != "HostPC-QA" {
		t.Fatalf("host DeviceName = %q, want HostPC-QA", c.host.mgr.DeviceName())
	}
	if got := qaStatus(t, c.host.mgr, c.nid).Snapshot.Host.DeviceName; got != "HostPC-QA" {
		t.Fatalf("host snapshot device_name = %q", got)
	}
	// 创建一条房主隧道与一条玩家隧道（验证所有者展示数据）。
	hostEcho, playerEcho := startQATCPEcho(t, "H"), startQATCPEcho(t, "P")
	hostSID := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-own", Protocol: "tcp", LocalPort: hostEcho.port, ExternalPort: freeTCPPort(t)})
	admin, _ := c.joinAs(t, "AdminDevPC", newQAFP("qa/dev", "admin-nick"), protocol.RoleAdmin)
	player, playerMID := c.joinAs(t, "PlayerDevPC", newQAFP("qa/dev", "player-nick"), protocol.RolePlayer)
	playerSID := mustCreateTunnel(t, player.mgr, c.nid, client.TunnelInput{Name: "player-own", Protocol: "tcp", LocalPort: playerEcho.port, ExternalPort: freeTCPPort(t)})
	guest, _ := c.joinAs(t, "GuestDevPC", newQAFP("qa/dev", "guest-nick"), protocol.RoleGuest)
	qaWaitFor(t, 5*time.Second, "host sees member device names", func() bool {
		st := qaStatus(t, c.host.mgr, c.nid)
		return len(st.Snapshot.Members) == 3
	})

	// ---- 房主昵称：规范化 + 全局/实时同步 + 设备名只读 ----
	norm, err := c.host.mgr.SetNickname("  房主大大  ")
	if err != nil || norm != "房主大大" || c.host.mgr.Nickname() != "房主大大" {
		t.Fatalf("host SetNickname = %q, %v (stored %q)", norm, err, c.host.mgr.Nickname())
	}
	if c.host.mgr.DeviceName() != "HostPC-QA" {
		t.Fatal("SetNickname changed read-only device name")
	}
	qaWaitFor(t, 5*time.Second, "host nickname synced to host snapshot and members", func() bool {
		st := qaStatus(t, c.host.mgr, c.nid)
		if st.Snapshot.Host.Nickname != "房主大大" {
			return false
		}
		for _, cl := range []*client.Manager{admin.mgr, player.mgr, guest.mgr} {
			gs := qaStatus(t, cl, c.nid)
			if gs.Snapshot.Host.Nickname != "房主大大" || gs.Snapshot.Host.DeviceName != "HostPC-QA" {
				return false
			}
		}
		return true
	})
	// 无效昵称：INVALID_NICKNAME，旧值不变、快照不变化。
	revBefore := qaStatus(t, c.host.mgr, c.nid).Revision
	for _, bad := range []string{strings.Repeat("a", 17), strings.Repeat("汉", 9), "bad\u0007nick", strings.Repeat("😀", 9), "a" + strings.Repeat("\u0301", 64)} {
		_, err = c.host.mgr.SetNickname(bad)
		ce := qaExpectErrCode(t, err, client.ErrCodeInvalidNickname)
		if ce.Message == "" {
			t.Fatalf("INVALID_NICKNAME without message for %q", bad)
		}
	}
	if c.host.mgr.Nickname() != "房主大大" {
		t.Fatal("invalid SetNickname overwrote stored nickname")
	}
	time.Sleep(150 * time.Millisecond)
	if st := qaStatus(t, c.host.mgr, c.nid); st.Revision != revBefore || st.Snapshot.Host.Nickname != "房主大大" {
		t.Fatalf("invalid SetNickname changed snapshot/revision: rev %d -> %d", revBefore, st.Revision)
	}
	// 8 个 emoji 合法（宽度 16）。
	if emojiNick, err := admin.mgr.SetNickname("😀😀😀😀😀😀😀😀"); err != nil || emojiNick != "😀😀😀😀😀😀😀😀" {
		t.Fatalf("8 emoji nickname should be valid: %q %v", emojiNick, err)
	}

	// ---- 重复昵称允许：管理员使用与房主相同的昵称 ----
	if dup, err := admin.mgr.SetNickname("房主大大"); err != nil || dup != "房主大大" {
		t.Fatalf("duplicate nickname should be allowed: %q %v", dup, err)
	}
	qaWaitFor(t, 5*time.Second, "duplicate nickname synced", func() bool {
		st := qaStatus(t, c.host.mgr, c.nid)
		m, ok := qaMember(st, qaStatus(t, admin.mgr, c.nid).MyMemberID)
		return ok && m.Nickname == "房主大大" && st.Snapshot.Host.Nickname == "房主大大"
	})

	// ---- 玩家：8 emoji 合法已由管理员覆盖；玩家设置 CJK、清空回退设备名 ----
	if _, err := player.mgr.SetNickname("  小明  "); err != nil {
		t.Fatalf("player SetNickname: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "player nickname synced", func() bool {
		m, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), playerMID)
		return ok && m.Nickname == "小明" && m.DeviceName == "PlayerDevPC"
	})
	if _, err := player.mgr.SetNickname("   "); err != nil {
		t.Fatalf("player clear nickname: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "player nickname cleared", func() bool {
		m, ok := qaMember(qaStatus(t, guest.mgr, c.nid), playerMID)
		return ok && m.Nickname == "" && m.DeviceName == "PlayerDevPC"
	})
	m, _ := qaMember(qaStatus(t, guest.mgr, c.nid), playerMID)
	primary, secondary := qaDisplay(m.Nickname, m.DeviceName)
	if primary != "PlayerDevPC" || secondary != "" {
		t.Fatalf("empty nickname display fallback wrong: primary=%q secondary=%q", primary, secondary)
	}
	// 房主昵称为主 + 设备名下方小字。
	hst := qaStatus(t, guest.mgr, c.nid)
	primary, secondary = qaDisplay(hst.Snapshot.Host.Nickname, hst.Snapshot.Host.DeviceName)
	if primary != "房主大大" || secondary != "HostPC-QA" {
		t.Fatalf("host display rule wrong: primary=%q secondary=%q", primary, secondary)
	}

	// ---- 清空房主昵称 → 回退设备名显示 ----
	if clr, err := c.host.mgr.SetNickname(""); err != nil || clr != "" {
		t.Fatalf("host clear nickname: %q %v", clr, err)
	}
	qaWaitFor(t, 5*time.Second, "host nickname cleared everywhere", func() bool {
		return qaStatus(t, c.host.mgr, c.nid).Snapshot.Host.Nickname == "" && qaStatus(t, guest.mgr, c.nid).Snapshot.Host.Nickname == ""
	})
	primary, secondary = qaDisplay(qaStatus(t, guest.mgr, c.nid).Snapshot.Host.Nickname, qaStatus(t, guest.mgr, c.nid).Snapshot.Host.DeviceName)
	if primary != "HostPC-QA" || secondary != "" {
		t.Fatalf("host cleared nickname display fallback wrong: primary=%q secondary=%q", primary, secondary)
	}
	// 再设置回来（供邀请者展示断言）。
	if _, err := c.host.mgr.SetNickname("房主大大"); err != nil {
		t.Fatalf("host re-set nickname: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "host nickname re-synced", func() bool {
		return qaStatus(t, admin.mgr, c.nid).Snapshot.Host.Nickname == "房主大大"
	})

	// ---- 成员全局昵称：多网络同步（同一客户端加入第二网络，一次 SetNickname 同步两个网络身份）----
	net2 := c.host.createNetwork("QA 昵称第二网络")
	nid2 := net2.NetworkID
	inv2 := qaInvite(t, c.host.mgr, nid2, client.TTL1DaySeconds)
	st2 := guest.importInvite(inv2.Code)
	if st2.MyRole != protocol.RoleGuest || len(guest.mgr.Statuses()) != 2 {
		t.Fatalf("guest second network join wrong: %+v statuses=%d", st2, len(guest.mgr.Statuses()))
	}
	if _, err := guest.mgr.SetNickname("访客昵称"); err != nil {
		t.Fatalf("guest SetNickname: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "guest nickname synced across both networks", func() bool {
		s1 := qaStatus(t, c.host.mgr, c.nid)
		s2 := qaStatus(t, c.host.mgr, nid2)
		m1, ok1 := qaMember(s1, qaStatus(t, guest.mgr, c.nid).MyMemberID)
		m2, ok2 := qaMember(s2, qaStatus(t, guest.mgr, nid2).MyMemberID)
		return ok1 && m1.Nickname == "访客昵称" && ok2 && m2.Nickname == "访客昵称" && m1.MemberID != m2.MemberID
	})

	// ---- 离线改名：重连后自动同步 ----
	if err := admin.mgr.StopNetwork(c.nid); err != nil {
		t.Fatalf("admin StopNetwork: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "admin offline", func() bool {
		m, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), qaStatus(t, admin.mgr, c.nid).MyMemberID)
		return ok && !m.Online
	})
	if _, err := admin.mgr.SetNickname("离线改名"); err != nil {
		t.Fatalf("admin SetNickname while offline: %v", err)
	}
	if admin.mgr.Nickname() != "离线改名" {
		t.Fatalf("offline nickname not stored: %q", admin.mgr.Nickname())
	}
	time.Sleep(150 * time.Millisecond)
	adminMID := qaStatus(t, admin.mgr, c.nid).MyMemberID
	if m, _ := qaMember(qaStatus(t, c.host.mgr, c.nid), adminMID); m.Nickname == "离线改名" {
		t.Fatal("offline SetNickname unexpectedly reached server while admin stopped")
	}
	if err := admin.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("admin StartNetwork: %v", err)
	}
	qaWaitStatus(t, admin.mgr, c.nid, 10*time.Second, "admin reconnected", func(s client.NetworkStatus) bool { return s.State == client.StateOnline && s.Connected })
	qaWaitMember(t, c.host.mgr, c.nid, adminMID, 6*time.Second, "offline nickname synced on reconnect", func(m protocol.Member) bool {
		return m.Nickname == "离线改名" && m.Online
	})

	// ---- 邀请者展示：按 inviter 关联当前资料（用可见全部记录的房主视角）；被踢后不存在 ----
	aInv := qaInvite(t, admin.mgr, c.nid, client.TTL1DaySeconds)
	qaWaitFor(t, 5*time.Second, "host sees admin invite record", func() bool {
		invites, _ := c.host.mgr.Invites(c.nid)
		for _, r := range invites {
			if r.InviteID.String() == aInv.InviteID {
				return true
			}
		}
		return false
	})
	hst = qaStatus(t, c.host.mgr, c.nid)
	var adminRec protocol.InviteRecord
	for _, r := range hst.Invites {
		if r.InviteID.String() == aInv.InviteID {
			adminRec = r
		}
	}
	if adminRec.InviterType != "member" {
		t.Fatalf("admin invite record inviter_type = %q", adminRec.InviterType)
	}
	dev, nick, exists := hst.InviterProfile(adminRec)
	if !exists || dev != "AdminDevPC" || nick != "离线改名" {
		t.Fatalf("InviterProfile(admin invite) = (%q,%q,%v), want (AdminDevPC, 离线改名, true)", dev, nick, exists)
	}
	dp, ds := qaDisplay(nick, dev)
	if dp != "离线改名" || ds != "AdminDevPC" {
		t.Fatalf("inviter display rule wrong: %q/%q", dp, ds)
	}
	// 房主邀请记录 → 当前 host 资料。
	hInv := c.hostInvite(0)
	qaWaitFor(t, 5*time.Second, "host sees its new invite record", func() bool {
		invites, _ := c.host.mgr.Invites(c.nid)
		for _, r := range invites {
			if r.InviteID.String() == hInv.InviteID {
				return true
			}
		}
		return false
	})
	hst = qaStatus(t, c.host.mgr, c.nid)
	for _, r := range hst.Invites {
		if r.InviteID.String() == hInv.InviteID {
			dev, nick, exists := hst.InviterProfile(r)
			if !exists || dev != "HostPC-QA" || nick != "房主大大" {
				t.Fatalf("InviterProfile(host invite) = (%q,%q,%v)", dev, nick, exists)
			}
		}
	}
	// 作用域：访客只能看到自己的记录（当前为空）——看不到房主/管理员的邀请元数据。
	guestInvites, _ := guest.mgr.Invites(c.nid)
	for _, r := range guestInvites {
		if r.InviteID.String() == aInv.InviteID || r.InviteID.String() == hInv.InviteID {
			t.Fatalf("guest invite cache leaked another inviter's record: %+v", r)
		}
	}
	gst := qaStatus(t, guest.mgr, c.nid)
	// 隧道所有者展示数据：房主自有 / 玩家自有。
	hostT := mustTunnel(t, gst, hostSID)
	if got := gst.TunnelOwnerRole(hostT); got != protocol.RoleHost {
		t.Fatalf("host tunnel owner role = %v, want host", got)
	}
	if dp, _ := qaDisplay(gst.Snapshot.Host.Nickname, gst.Snapshot.Host.DeviceName); dp != "房主大大" {
		t.Fatalf("host tunnel owner display = %q", dp)
	}
	playerT := mustTunnel(t, gst, playerSID)
	if got := gst.TunnelOwnerRole(playerT); got != protocol.RolePlayer {
		t.Fatalf("player tunnel owner role = %v, want player", got)
	}
	pm, ok := gst.MemberByID(playerT.OwnerID)
	if !ok || pm.MemberID.String() != playerMID {
		t.Fatalf("player tunnel owner member not found: %+v (ok=%v)", pm, ok)
	}
	dp, ds = qaDisplay(pm.Nickname, pm.DeviceName)
	if dp != "PlayerDevPC" || ds != "" {
		t.Fatalf("player tunnel owner display (empty nickname) = %q/%q", dp, ds)
	}
	// 踢出管理员：其邀请记录（仍对房主可见）的 InviterProfile 变为不存在。
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), c.nid, adminMID); err != nil {
		t.Fatalf("host kick admin: %v", err)
	}
	qaWaitFor(t, 5*time.Second, "admin removed from snapshot", func() bool {
		_, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), adminMID)
		return !ok
	})
	hst = qaStatus(t, c.host.mgr, c.nid)
	found := false
	for _, r := range hst.Invites {
		if r.InviteID.String() == aInv.InviteID {
			found = true
			dev, nick, exists := hst.InviterProfile(r)
			if exists || dev != "" || nick != "" {
				t.Fatalf("kicked inviter InviterProfile = (%q,%q,%v), want exists=false", dev, nick, exists)
			}
		}
	}
	if !found {
		t.Fatal("host should still see kicked member's invite history")
	}

	// ---- 重启持久化：全局昵称保存在 config.json；重启后自动同步 ----
	playerBefore := qaStatus(t, player.mgr, c.nid).MyMemberID
	_ = playerBefore
	cfgRaw, err := os.ReadFile(filepath.Join(c.host.dir, "config.json"))
	if err != nil {
		t.Fatalf("read host config.json: %v", err)
	}
	if !strings.Contains(string(cfgRaw), "房主大大") {
		t.Fatal("host config.json missing persisted global nickname")
	}
	// 房主重启：昵称恢复，并作为宿主资料重新同步到成员快照。
	c.host.reopen("")
	if c.host.mgr.Nickname() != "房主大大" || c.host.mgr.DeviceName() != "HostPC-QA" {
		t.Fatalf("nickname/device name not restored after host reopen: %q / %q", c.host.mgr.Nickname(), c.host.mgr.DeviceName())
	}
	if err := c.host.mgr.StartNetwork(c.nid); err != nil {
		t.Fatalf("host StartNetwork: %v", err)
	}
	qaWaitOnline(t, c.host.mgr, c.nid, 10*time.Second)
	qaWaitFor(t, 8*time.Second, "host nickname restored in member snapshot after reopen", func() bool {
		st := qaStatus(t, guest.mgr, c.nid)
		return st.Snapshot.Host.Nickname == "房主大大" && st.HostOnline
	})
}

// TestQA07_RawProfileUpdate 用原始协议验证 PROFILE_UPDATE 的规范化/校验/空 device_name 保持/无效值拒绝/无变化不递增 revision。
func TestQA07_RawProfileUpdate(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 资料原始协议")
	st := f.hostProfile(t, "  RawHostNick  ")
	if st.Host.Nickname != "RawHostNick" || st.Host.DeviceName != "RawHostPC" {
		t.Fatalf("host profile normalize wrong: %+v", st.Host)
	}
	// 非空 device_name 更新宿主只读展示字段；空串保持。
	st = callOK[protocol.NetworkData](t, f.host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "RawHostNick", DeviceName: "NewHostDevice"}).Network
	if st.Host.DeviceName != "NewHostDevice" || st.Host.Nickname != "RawHostNick" {
		t.Fatalf("host device_name update wrong: %+v", st.Host)
	}
	// 无变化 no-op：revision 不变。
	before := rawGet(t, f.host, f.nid).Revision
	st = callOK[protocol.NetworkData](t, f.host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "  RawHostNick  "}).Network
	if st.Revision != before || st.Host.DeviceName != "NewHostDevice" {
		t.Fatalf("no-op PROFILE_UPDATE bumped revision or changed device name: %d -> %d %+v", before, st.Revision, st.Host)
	}
	// 非法昵称/设备名 → BAD_REQUEST 且保持原值。
	for _, req := range []*protocol.ProfileUpdateRequest{
		{NetworkID: f.nid, Nickname: strings.Repeat("a", 17), DeviceName: "WouldChange"},
		{NetworkID: f.nid, Nickname: "ok", DeviceName: "bad\nname"},
		{NetworkID: f.nid, Nickname: "ok", DeviceName: " "},
		{NetworkID: f.nid, Nickname: "bad\u200bzwsp"},
	} {
		callErrAPI(t, f.host, protocol.TypeProfileUpdate, req, protocol.CodeBadRequest)
	}
	if cur := rawGet(t, f.host, f.nid); cur.Host.Nickname != "RawHostNick" || cur.Host.DeviceName != "NewHostDevice" || cur.Revision != before {
		t.Fatalf("invalid PROFILE_UPDATE changed state: %+v rev=%d (want %d)", cur.Host, cur.Revision, before)
	}
	// 清空房主昵称。
	st = callOK[protocol.NetworkData](t, f.host, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "   "}).Network
	if st.Host.Nickname != "" || st.Host.DeviceName != "NewHostDevice" {
		t.Fatalf("host nickname clear wrong: %+v", st.Host)
	}

	// 成员资料：规范化、空 device_name 保持、显式更新设备名、清空昵称。
	m := f.join(t, "raw-profile", protocol.RoleGuest)
	st = callOK[protocol.NetworkData](t, m.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "  MemberNick  "}).Network
	mm, _ := rawFindMember(st, m.mid)
	if mm.Nickname != "MemberNick" || mm.DeviceName != "PC-raw-profile" {
		t.Fatalf("member profile normalize wrong: %+v", mm)
	}
	st = callOK[protocol.NetworkData](t, m.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "MemberNick", DeviceName: "MemberNewDevice"}).Network
	mm, _ = rawFindMember(st, m.mid)
	if mm.DeviceName != "MemberNewDevice" || mm.Nickname != "MemberNick" {
		t.Fatalf("member device_name update wrong: %+v", mm)
	}
	callErrAPI(t, m.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "MemberNick", DeviceName: "bad\u0001"}, protocol.CodeBadRequest)
	callErrAPI(t, m.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: strings.Repeat("汉", 9)}, protocol.CodeBadRequest)
	st = callOK[protocol.NetworkData](t, m.c, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: ""}).Network
	mm, _ = rawFindMember(st, m.mid)
	if mm.Nickname != "" || mm.DeviceName != "MemberNewDevice" {
		t.Fatalf("member nickname clear wrong: %+v", mm)
	}
	// 成员不能改别人的资料：PROFILE_UPDATE 永远只作用于自己（同一请求只看到自己变化）。
	// 房主资料未因成员更新而变化。
	if h := rawGet(t, f.host, f.nid).Host; h.Nickname != "" || h.DeviceName != "NewHostDevice" {
		t.Fatalf("member profile update changed host profile: %+v", h)
	}
	// 未绑定网络的房主会话（仅认证未 OPEN）发 PROFILE_UPDATE → NETWORK_NOT_FOUND。
	hostBare := env.dialRaw(t)
	hostBare.hostLogin(env)
	callErrAPI(t, hostBare, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{NetworkID: f.nid, Nickname: "x"}, protocol.CodeNetworkNotFound)
}

// TestQA07_DeviceNameFallbackAndPersistence 验证设备名自动来源的清洗/回退（Windows-PC-xxxx）/跨重启稳定/不合法输入处理。
func TestQA07_DeviceNameFallbackAndPersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "client-devicename")
	fp := newQAFP("qa/devicename")
	open := func(fn func() string) *client.Manager {
		t.Helper()
		m, err := client.NewManager(client.Options{
			DataDir: dir, FingerprintFunc: fp.hash, DeviceNameFunc: fn,
			ConnectTimeout: 2 * time.Second, RequestTimeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		return m
	}
	// 1) 自动采集失败（仅控制字符/空白）→ 回退 Windows-PC-xxxx，合法且持久化。
	m := open(func() string { return "\x00\n\t \u0007" })
	fb := m.DeviceName()
	if !regexp.MustCompile(`^Windows-PC-[0-9a-f]{4}$`).MatchString(fb) || !protocol.ValidName(fb) {
		t.Fatalf("fallback device name = %q, want Windows-PC-xxxx valid name", fb)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// 2) 重启后采集仍失败 → 回退名保持稳定（同一值）。
	m = open(func() string { return "" })
	if got := m.DeviceName(); got != fb {
		t.Fatalf("fallback device name not persisted across restart: %q != %q", got, fb)
	}
	// 3) 再次重启，采集成功 → 使用清洗后的真实计算机名，设备名只读更新；非法字符被清洗、首尾空白 trim。
	_ = m.Close()
	m = open(func() string { return "  My\x00Game\u0007 PC  " })
	if got := m.DeviceName(); got != "MyGame PC" || !protocol.ValidName(got) {
		t.Fatalf("sanitized device name = %q, want %q", got, "MyGame PC")
	}
	_ = m.Close()
	// 4) 超长设备名 → 截断到 ≤96 字节并保持合法 UTF-8。
	longName := strings.Repeat("汉", 60) // 180 bytes
	m = open(func() string { return longName })
	got := m.DeviceName()
	if !protocol.ValidName(got) || len(got) > protocol.MaxNameBytes || !utf8.ValidString(got) {
		t.Fatalf("long device name not sanitized: len=%d valid=%v", len(got), protocol.ValidName(got))
	}
	_ = m.Close()
	// 5) 非 UTF-8 输入 → 回退合法名称。
	m = open(func() string { return string([]byte{0xff, 0xfe, 'A'}) })
	got = m.DeviceName()
	if !protocol.ValidName(got) || !regexp.MustCompile(`^Windows-PC-[0-9a-f]{4}$`).MatchString(got) {
		t.Fatalf("invalid-UTF8 device name fallback wrong: %q", got)
	}
	_ = m.Close()
}

// TestQA08_TrayToggleAndCloseBackend 验证托盘批量开关后端语义（跨网络聚合、任一开→全部关、全关→仅按权限开启、
// 锁/配额不绕过、逐项结果与 EventTray）以及 Manager.Close 的真退出/幂等/并发/只读查询与释放语义。
func TestQA08_TrayToggleAndCloseBackend(t *testing.T) {
	c := newQACluster(t, "QA 托盘网络")
	// 本测试的每个公开 API 操作都使用各自新鲜计时的 qaOpCtx(t)（单次操作 10s 上限），不在测试开头创建共享 deadline。

	// 房主两条隧道（不同回显后端）。
	e1, e2 := startQATCPEcho(t, "H1"), startQATCPEcho(t, "H2")
	x1, x2 := freeTCPPort(t), freeTCPPort(t)
	h1 := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-1", Protocol: "tcp", LocalPort: e1.port, ExternalPort: x1})
	h2 := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "host-2", Protocol: "tcp", LocalPort: e2.port, ExternalPort: x2})
	guest, _ := c.joinAs(t, "TrayGuestPC", newQAFP("qa/dev", "tray-guest"), protocol.RoleGuest)
	admin, adminMID := c.joinAs(t, "TrayAdminPC", newQAFP("qa/dev", "tray-admin"), protocol.RoleAdmin)
	qaWaitTunnelOnline(t, guest.mgr, c.nid, h1, 8*time.Second)
	qaWaitTunnelOnline(t, guest.mgr, c.nid, h2, 8*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x1), "H1", []byte("h1-before-toggle"))

	// 事件订阅：Toggle 后应收到 EventTray（新状态：不可再停用 → 下一步为开启）。
	ch := c.host.mgr.Subscribe()
	defer c.host.mgr.Unsubscribe(ch)

	// ---- 任一开 → 全部关（跨全部网络的自有非保留、enabled=true 隧道）----
	// 第二网络也建一条房主隧道，验证跨网络聚合。
	net2 := c.host.createNetwork("QA 托盘第二网络")
	nid2 := net2.NetworkID
	e3 := startQATCPEcho(t, "H3")
	x3 := freeTCPPort(t)
	h3 := mustCreateTunnel(t, c.host.mgr, nid2, client.TunnelInput{Name: "host-3-net2", Protocol: "tcp", LocalPort: e3.port, ExternalPort: x3})
	qaWaitTunnelOnline(t, c.host.mgr, nid2, h3, 8*time.Second)
	info := c.host.mgr.TunnelSwitchState()
	if !info.CanToggle || !info.WillDisable || info.Action != "disable" || info.Label != "关闭所有隧道" || info.OwnTunnelCount != 3 || info.EnabledCount != 3 || info.EligibleCount != 0 {
		t.Fatalf("host tray state before disable wrong: %+v", info)
	}
	res, err := c.host.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("host ToggleAllTunnels(disable): %v", err)
	}
	if res.Action != "disabled" || res.SucceededCount != 3 || res.FailedCount != 0 || res.SkippedCount != 0 || len(res.Items) != 3 {
		t.Fatalf("host disable-all result wrong: %+v", res)
	}
	seenNet := map[string]int{}
	for _, it := range res.Items {
		if it.Outcome != "ok" || it.Action != "disabled" || it.Code != "" {
			t.Fatalf("host disable item wrong: %+v", it)
		}
		seenNet[it.NetworkID]++
	}
	if seenNet[c.nid] != 2 || seenNet[nid2] != 1 {
		t.Fatalf("host disable items not aggregated across networks: %v", seenNet)
	}
	if res.Tray.WillDisable || res.Tray.Action != "enable" || res.Tray.EnabledCount != 0 || res.Tray.EligibleCount != 3 || res.Tray.Label != "开启所有隧道" {
		t.Fatalf("Tray after disable-all wrong: %+v", res.Tray)
	}
	ev := qaNextEvent(t, ch, 5*time.Second, "EventTray with enable-next state", func(ev client.Event) bool {
		return ev.Type == client.EventTray && ev.Tray != nil && ev.Tray.Action == "enable" && !ev.Tray.WillDisable
	})
	if ev.Tray.EnabledCount != 0 || ev.Tray.EligibleCount != 3 {
		t.Fatalf("EventTray payload wrong: %+v", ev.Tray)
	}
	// 全部停用：隧道 enabled=false/offline，访客映射撤销。
	for _, sid := range []string{h1, h2} {
		qaWaitTunnel(t, c.host.mgr, c.nid, sid, 6*time.Second, "host tunnel disabled by tray", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	}
	qaWaitTunnel(t, c.host.mgr, nid2, h3, 6*time.Second, "net2 host tunnel disabled by tray", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, x1), 4*time.Second)
	tcpExpectNoListener(t, loopbackAddr(t, guest.mgr, c.nid, x2), 4*time.Second)

	// ---- 全部关闭 → 逐项按权限开启（全部有资格 → 3 条 ok）；事件恢复“关闭所有隧道” ----
	res, err = c.host.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("host ToggleAllTunnels(enable): %v", err)
	}
	if res.Action != "enabled" || res.SucceededCount != 3 || res.FailedCount != 0 || res.SkippedCount != 0 || len(res.Items) != 3 {
		t.Fatalf("host enable-all result wrong: %+v", res)
	}
	for _, it := range res.Items {
		if it.Outcome != "ok" || it.Action != "enabled" {
			t.Fatalf("host enable item wrong: %+v", it)
		}
	}
	if !res.Tray.WillDisable || res.Tray.Action != "disable" || res.Tray.EnabledCount != 3 || res.Tray.Label != "关闭所有隧道" {
		t.Fatalf("Tray after enable-all wrong: %+v", res.Tray)
	}
	qaNextEvent(t, ch, 5*time.Second, "EventTray with disable-next state", func(ev client.Event) bool {
		return ev.Type == client.EventTray && ev.Tray != nil && ev.Tray.Action == "disable" && ev.Tray.WillDisable
	})
	qaWaitTunnelOnline(t, guest.mgr, c.nid, h1, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, x1), "H1", []byte("h1-after-enable"))
	qaWaitTunnelOnline(t, c.host.mgr, nid2, h3, 6*time.Second)

	// ---- 管理员（被房主锁定的隧道）：被锁的也可停用；启用时跳过 TUNNEL_LOCKED，不绕过 ----
	a1Echo, a2Echo := startQATCPEcho(t, "A1"), startQATCPEcho(t, "A2")
	ax1, ax2 := freeTCPPort(t), freeTCPPort(t)
	a1 := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-1", Protocol: "tcp", LocalPort: a1Echo.port, ExternalPort: ax1})
	a2 := mustCreateTunnel(t, admin.mgr, c.nid, client.TunnelInput{Name: "admin-2", Protocol: "tcp", LocalPort: a2Echo.port, ExternalPort: ax2})
	// 房主锁管理员的一条隧道（host 级）。
	// 跨客户端预检屏障：host 的 LockTunnel(a2) 按自己的快照预检目标存在性、所有者角色（admin）与锁状态；
	// a2 由 admin 刚创建，必须等 host 自己看到它 Enabled&&Online&&无锁且属于 admin，否则可能本地 TUNNEL_NOT_FOUND。
	qaWaitTunnel(t, c.host.mgr, c.nid, a2, 6*time.Second, "host snapshot sees admin's a2 enabled/online/unlocked before host lock", func(tt protocol.Tunnel) bool {
		return tt.Enabled && tt.Online && tt.Lock == nil && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == adminMID
	})
	if _, err := c.host.mgr.LockTunnel(qaOpCtx(t), c.nid, a2); err != nil {
		t.Fatalf("host LockTunnel(admin a2): %v", err)
	}
	qaWaitTunnelHostLock(t, admin.mgr, c.nid, a2, 6*time.Second, "admin sees own tunnel a2 host-locked before tray state/disable")
	ai := admin.mgr.TunnelSwitchState()
	if !ai.CanToggle || !ai.WillDisable || ai.Action != "disable" || ai.OwnTunnelCount != 2 || ai.EnabledCount != 2 || ai.Label != "关闭所有隧道" {
		t.Fatalf("admin tray state before disable wrong: %+v", ai)
	}
	ach := admin.mgr.Subscribe()
	defer admin.mgr.Unsubscribe(ach)
	ares, err := admin.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("admin ToggleAllTunnels(disable): %v", err)
	}
	if ares.Action != "disabled" || ares.SucceededCount != 2 || ares.FailedCount != 0 || ares.SkippedCount != 0 {
		t.Fatalf("admin disable-all (one locked) result wrong: %+v", ares)
	}
	qaWaitTunnel(t, admin.mgr, c.nid, a2, 6*time.Second, "a2 disabled while lock retained", func(tt protocol.Tunnel) bool {
		return !tt.Enabled && !tt.Online && tt.Lock != nil && tt.Lock.Level == protocol.LockLevelHost
	})
	qaWaitTunnel(t, admin.mgr, c.nid, a1, 6*time.Second, "a1 disabled", func(tt protocol.Tunnel) bool { return !tt.Enabled && !tt.Online })
	if after := admin.mgr.TunnelSwitchState(); !after.CanToggle || after.WillDisable || after.EligibleCount != 1 || after.EnabledCount != 0 || after.Label != "开启所有隧道" {
		t.Fatalf("admin tray state before enable wrong: %+v", after)
	}
	ares, err = admin.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("admin ToggleAllTunnels(enable): %v", err)
	}
	if ares.Action != "enabled" || ares.SucceededCount != 1 || ares.SkippedCount != 1 || ares.FailedCount != 0 || len(ares.Items) != 2 {
		t.Fatalf("admin enable-all (one locked) result wrong: %+v", ares)
	}
	bySID := map[string]client.ToggleItem{}
	for _, it := range ares.Items {
		bySID[it.ServiceID] = it
	}
	if it := bySID[a1]; it.Outcome != "ok" || it.Action != "enabled" {
		t.Fatalf("admin a1 enable item wrong: %+v", it)
	}
	if it := bySID[a2]; it.Outcome != "skipped" || it.Code != protocol.CodeTunnelLocked || it.Action != "enabled" || it.Message == "" {
		t.Fatalf("admin a2 enable must be skipped TUNNEL_LOCKED (no bypass): %+v", it)
	}
	qaWaitTunnelOnline(t, admin.mgr, c.nid, a1, 6*time.Second)
	// 事件驱动屏障：管理员自己看到 a1 在线后，再让访客经 a1 完成真实 TCP 回显，然后断言被锁的 a2 仍为
	// 未启用/离线/带锁状态（不再用固定 200ms sleep 观察；若托盘绕过锁，a2 会与 a1 一同恢复并在该屏障中暴露）。
	qaWaitTunnelOnline(t, guest.mgr, c.nid, a1, 6*time.Second)
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, ax1), "A1", []byte("a1-online-a2-stays-locked"))
	if tt := mustTunnel(t, qaStatus(t, admin.mgr, c.nid), a2); tt.Enabled || tt.Online || tt.Lock == nil {
		t.Fatalf("locked a2 was bypassed by tray: %+v", tt)
	}
	qaNextEvent(t, ach, 5*time.Second, "admin EventTray after partial enable", func(ev client.Event) bool {
		return ev.Type == client.EventTray && ev.Tray != nil && ev.Tray.WillDisable && ev.Tray.EnabledCount == 1
	})
	// 房主再锁定 a1：管理员两条均被锁且停用 → 无可启用者，菜单置灰，Toggle 为 no-op。
	// 跨客户端预检屏障：a1 由 admin 刚通过托盘重新启用（并经访客真实回显）；host 的 LockTunnel(a1) 仍按自己的快照预检，
	// 等 host 自己看到 a1 Enabled&&Online&&无锁且属于 admin 后再锁，否则可能本地 TUNNEL_NOT_FOUND。
	qaWaitTunnel(t, c.host.mgr, c.nid, a1, 6*time.Second, "host snapshot sees admin's a1 re-enabled/online/unlocked before host lock", func(tt protocol.Tunnel) bool {
		return tt.Enabled && tt.Online && tt.Lock == nil && tt.OwnerType == protocol.OwnerTypeMember && tt.OwnerID.String() == adminMID
	})
	if _, err := c.host.mgr.LockTunnel(qaOpCtx(t), c.nid, a1); err != nil {
		t.Fatalf("host LockTunnel(a1): %v", err)
	}
	qaWaitTunnelHostLock(t, admin.mgr, c.nid, a1, 6*time.Second, "admin sees a1 host-locked offline before tray disable")
	ares, err = admin.mgr.ToggleAllTunnels(qaOpCtx(t)) // 当前 a1 仍 enabled=true → disable 它
	if err != nil {
		t.Fatalf("admin ToggleAllTunnels(disable a1): %v", err)
	}
	if ares.Action != "disabled" || ares.SucceededCount != 1 || ares.SkippedCount != 1 {
		t.Fatalf("admin disable a1 (locked) result wrong: %+v", ares)
	}
	if gray := admin.mgr.TunnelSwitchState(); gray.CanToggle || gray.WillDisable || gray.Action != "none" || gray.EligibleCount != 0 || gray.Label != "" {
		t.Fatalf("admin tray should be grayed when only locked+disabled tunnels remain: %+v", gray)
	}
	noop, err := admin.mgr.ToggleAllTunnels(qaOpCtx(t))
	if err != nil {
		t.Fatalf("admin ToggleAllTunnels(noop): %v", err)
	}
	if noop.Action != "none" || len(noop.Items) != 0 || noop.SucceededCount != 0 || noop.FailedCount != 0 || noop.SkippedCount != 0 {
		t.Fatalf("grayed toggle should be no-op: %+v", noop)
	}
	// 房主/访客不受管理员托盘影响；房主 3 条仍启用在线。
	for _, sid := range []string{h1, h2} {
		if tt := mustTunnel(t, qaStatus(t, c.host.mgr, c.nid), sid); !tt.Enabled || !tt.Online {
			t.Fatalf("host tunnel %s affected by admin tray: %+v", sid, tt)
		}
	}
	// 房主自己的托盘只操作房主 3 条（管理员 2 条不计入）。
	if hi := c.host.mgr.TunnelSwitchState(); hi.OwnTunnelCount != 3 || hi.EnabledCount != 3 {
		t.Fatalf("host tray counted admin tunnels: %+v", hi)
	}

	// ---- Manager.Close：幂等/并发安全；释放本机监听；只读查询仍可调用；业务方法返回 CLOSED；远端不删除 ----
	guestMID := qaStatus(t, guest.mgr, c.nid).MyMemberID
	guestAddr1, guestAddr2 := loopbackAddr(t, guest.mgr, c.nid, x1), loopbackAddr(t, guest.mgr, c.nid, x2)
	var wg sync.WaitGroup
	closeErrs := make([]error, 3)
	for i := range closeErrs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			closeErrs[i] = guest.mgr.Close()
		}(i)
	}
	wg.Wait()
	for i, e := range closeErrs {
		if e != nil {
			t.Fatalf("concurrent Close #%d returned error: %v", i, e)
		}
	}
	if err := guest.mgr.Close(); err != nil {
		t.Fatalf("idempotent Close returned error: %v", err)
	}
	// 只读查询在 Close 后仍可调用。
	_ = guest.mgr.Statuses()
	_ = guest.mgr.TunnelSwitchState()
	_ = guest.mgr.DeviceName()
	_ = guest.mgr.Nickname()
	if sts := guest.mgr.Statuses(); len(sts) == 0 {
		t.Fatal("Statuses after Close unexpectedly empty")
	}
	// 业务方法返回 CLOSED。
	err = guest.mgr.StartNetwork(c.nid)
	qaExpectErrCode(t, err, client.ErrCodeClosed)
	_, err = guest.mgr.GenerateInvite(qaOpCtx(t), c.nid, client.TTLPlayerSeconds)
	qaExpectErrCode(t, err, client.ErrCodeClosed)
	_, err = guest.mgr.ToggleAllTunnels(qaOpCtx(t))
	qaExpectErrCode(t, err, client.ErrCodeClosed)
	_, err = guest.mgr.CreateTunnel(qaOpCtx(t), c.nid, client.TunnelInput{Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 2})
	qaExpectErrCode(t, err, client.ErrCodeClosed)
	// 访客关闭后其回环监听关闭；远端成员记录保留（离线），房主隧道仍在线。
	tcpExpectNoListener(t, guestAddr1, 4*time.Second)
	tcpExpectNoListener(t, guestAddr2, 4*time.Second)
	qaWaitMember(t, c.host.mgr, c.nid, guestMID, 6*time.Second, "closed guest member offline but kept", func(m protocol.Member) bool { return !m.Online })
	for _, sid := range []string{h1, h2} {
		if tt := mustTunnel(t, qaStatus(t, c.host.mgr, c.nid), sid); !tt.Enabled || !tt.Online {
			t.Fatalf("host tunnel %s changed after guest Close: %+v", sid, tt)
		}
	}
	// 管理员被锁的隧道保持原样（停用+锁），未被访客 Close 影响。
	if tt := mustTunnel(t, qaStatus(t, c.host.mgr, c.nid), a1); tt.Enabled || tt.Lock == nil {
		t.Fatalf("admin locked tunnel changed after guest Close: %+v", tt)
	}
}
