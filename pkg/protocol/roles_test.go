package protocol

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRoleBasics(t *testing.T) {
	cases := []struct {
		role Role
		name string
	}{
		{RoleHost, "host"},
		{RoleAdmin, "admin"},
		{RolePlayer, "player"},
		{RoleGuest, "guest"},
	}
	for _, tc := range cases {
		if !tc.role.Valid() {
			t.Errorf("role %d should be valid", tc.role)
		}
		if got := tc.role.String(); got != tc.name {
			t.Errorf("Role(%d).String() = %q, want %q", tc.role, got, tc.name)
		}
		// JSON 必须是数字枚举 1..4，而不是字符串。
		raw, err := json.Marshal(tc.role)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != string(rune('0'+int(tc.role))) {
			t.Errorf("Role(%d) JSON = %s, want numeric", tc.role, raw)
		}
		var back Role
		if err := json.Unmarshal(raw, &back); err != nil || back != tc.role {
			t.Errorf("Role JSON round trip = %v, %v", back, err)
		}
	}
	if Role(0).Valid() || Role(5).Valid() || Role(255).Valid() {
		t.Errorf("invalid roles reported Valid")
	}
	if Role(0).String() != "role(0)" {
		t.Errorf("unknown Role String = %q", Role(0).String())
	}
	if RoleHost.IsMember() || !RoleAdmin.IsMember() || !RolePlayer.IsMember() || !RoleGuest.IsMember() {
		t.Errorf("IsMember wrong")
	}
}

func TestInviteTTLAllowed(t *testing.T) {
	cases := []struct {
		role Role
		ttl  int64
		want bool
	}{
		{RoleHost, 86400, true}, {RoleHost, 259200, true}, {RoleHost, 604800, true}, {RoleHost, 0, true},
		{RoleHost, 600, false}, {RoleHost, 3600, false}, {RoleHost, -1, false}, {RoleHost, 86401, false},
		{RoleAdmin, 86400, true}, {RoleAdmin, 259200, true}, {RoleAdmin, 604800, true}, {RoleAdmin, 0, true},
		{RoleAdmin, 600, false}, {RoleAdmin, 172800, false},
		{RolePlayer, 600, true},
		{RolePlayer, 0, false}, {RolePlayer, 1, false}, {RolePlayer, 86400, false}, {RolePlayer, 604800, false},
		{RoleGuest, 0, false}, {RoleGuest, 600, false}, {RoleGuest, 86400, false},
		{Role(0), 600, false}, {Role(9), 0, false},
	}
	for _, tc := range cases {
		if got := InviteTTLAllowed(tc.role, tc.ttl); got != tc.want {
			t.Errorf("InviteTTLAllowed(%s, %d) = %v, want %v", tc.role, tc.ttl, got, tc.want)
		}
	}
	// 常量与预设一致。
	if InviteTTL1DaySeconds != 86400 || InviteTTL3DaysSeconds != 259200 || InviteTTL7DaysSeconds != 604800 ||
		InviteTTLPlayerSeconds != 600 || InviteTTLNeverSeconds != 0 {
		t.Fatalf("invite TTL constants wrong")
	}
}

func TestInviteCreateAndTunnelCreatePermissions(t *testing.T) {
	wantInvite := map[Role]bool{RoleHost: true, RoleAdmin: true, RolePlayer: true, RoleGuest: false, Role(0): false, Role(5): false}
	wantTunnel := map[Role]bool{RoleHost: true, RoleAdmin: true, RolePlayer: true, RoleGuest: false, Role(0): false, Role(5): false}
	for r := Role(0); r <= 5; r++ {
		if got := CanCreateInvite(r); got != wantInvite[r] {
			t.Errorf("CanCreateInvite(%s) = %v, want %v", r, got, wantInvite[r])
		}
		if got := CanCreateTunnel(r); got != wantTunnel[r] {
			t.Errorf("CanCreateTunnel(%s) = %v, want %v", r, got, wantTunnel[r])
		}
	}
	if !CanCreateNetwork(RoleHost) || CanCreateNetwork(RoleAdmin) || CanCreateNetwork(RolePlayer) || CanCreateNetwork(RoleGuest) {
		t.Errorf("CanCreateNetwork must be host-only")
	}
}

func TestCanManageRole(t *testing.T) {
	type key struct{ actor, target, new Role }
	allowed := map[key]bool{
		// 房主：任意成员 → 2/3/4。
		{RoleHost, RoleAdmin, RoleAdmin}: true, {RoleHost, RoleAdmin, RolePlayer}: true, {RoleHost, RoleAdmin, RoleGuest}: true,
		{RoleHost, RolePlayer, RoleAdmin}: true, {RoleHost, RolePlayer, RolePlayer}: true, {RoleHost, RolePlayer, RoleGuest}: true,
		{RoleHost, RoleGuest, RoleAdmin}: true, {RoleHost, RoleGuest, RolePlayer}: true, {RoleHost, RoleGuest, RoleGuest}: true,
		// 管理员：仅玩家↔访客。
		{RoleAdmin, RolePlayer, RolePlayer}: true, {RoleAdmin, RolePlayer, RoleGuest}: true,
		{RoleAdmin, RoleGuest, RoleGuest}: true, {RoleAdmin, RoleGuest, RolePlayer}: true,
	}
	for actor := RoleHost; actor <= RoleGuest; actor++ {
		for target := RoleHost; target <= RoleGuest; target++ {
			for newRole := RoleHost; newRole <= RoleGuest; newRole++ {
				got := CanManageRole(actor, target, newRole)
				want := allowed[key{actor, target, newRole}]
				if got != want {
					t.Errorf("CanManageRole(actor=%s, target=%s, new=%s) = %v, want %v", actor, target, newRole, got, want)
				}
			}
		}
	}
	// 管理员不能授予管理员、不能动管理员/房主；玩家/访客不能管理任何人；不能设为房主。
	deny := []key{
		{RoleAdmin, RolePlayer, RoleAdmin}, {RoleAdmin, RoleGuest, RoleAdmin},
		{RoleAdmin, RoleAdmin, RolePlayer}, {RoleAdmin, RoleAdmin, RoleGuest}, {RoleAdmin, RoleAdmin, RoleAdmin},
		{RoleAdmin, RoleHost, RoleAdmin}, {RoleHost, RoleHost, RoleAdmin},
		{RolePlayer, RoleGuest, RolePlayer}, {RoleGuest, RoleGuest, RolePlayer},
		{RoleHost, RoleAdmin, RoleHost}, {RoleHost, RolePlayer, RoleHost}, {RoleHost, RoleGuest, RoleHost},
		{RoleAdmin, RolePlayer, RoleHost}, {RoleHost, RoleHost, RoleHost},
		{Role(0), RoleGuest, RolePlayer}, {RoleHost, Role(0), RolePlayer}, {RoleHost, RolePlayer, Role(9)},
	}
	for _, k := range deny {
		if CanManageRole(k.actor, k.target, k.new) {
			t.Errorf("CanManageRole(%s,%s,%s) = true, want false", k.actor, k.target, k.new)
		}
	}
}

func TestCanKickMember(t *testing.T) {
	allowed := map[[2]Role]bool{
		{RoleHost, RoleAdmin}: true, {RoleHost, RolePlayer}: true, {RoleHost, RoleGuest}: true,
		{RoleAdmin, RolePlayer}: true, {RoleAdmin, RoleGuest}: true,
	}
	for actor := RoleHost; actor <= RoleGuest; actor++ {
		for target := RoleHost; target <= RoleGuest; target++ {
			got := CanKickMember(actor, target)
			want := allowed[[2]Role{actor, target}]
			if got != want {
				t.Errorf("CanKickMember(%s, %s) = %v, want %v", actor, target, got, want)
			}
		}
	}
	if CanKickMember(Role(0), RolePlayer) || CanKickMember(RoleHost, Role(0)) {
		t.Errorf("invalid roles accepted")
	}
}

func TestCanEditTunnel(t *testing.T) {
	cases := []struct {
		actor Role
		owner bool
		want  bool
	}{
		{RoleHost, true, true}, {RoleHost, false, false},
		{RoleAdmin, true, true}, {RoleAdmin, false, false},
		{RolePlayer, true, true}, {RolePlayer, false, false},
		{RoleGuest, true, false}, {RoleGuest, false, false}, // 访客保留隧道仅可删除
		{Role(0), true, false}, {Role(7), false, false},
	}
	for _, tc := range cases {
		if got := CanEditTunnel(tc.actor, tc.owner); got != tc.want {
			t.Errorf("CanEditTunnel(%s, owner=%v) = %v, want %v", tc.actor, tc.owner, got, tc.want)
		}
	}
}

func TestCanDeleteTunnel(t *testing.T) {
	// 所有者本人始终可删（含访客保留）；房主任意；管理员仅玩家/访客的；玩家/访客仅自己。
	for actor := Role(0); actor <= RoleGuest; actor++ {
		for _, owner := range []bool{true, false} {
			for target := Role(0); target <= RoleGuest; target++ {
				got := CanDeleteTunnel(actor, owner, target)
				want := false
				switch {
				case !actor.Valid():
					want = false
				case owner:
					want = true
				case actor == RoleHost:
					want = true
				case actor == RoleAdmin:
					want = target == RolePlayer || target == RoleGuest
				default:
					want = false
				}
				if got != want {
					t.Errorf("CanDeleteTunnel(actor=%s, isOwner=%v, targetOwner=%s) = %v, want %v", actor, owner, target, got, want)
				}
			}
		}
	}
}

func TestCanLockTunnel(t *testing.T) {
	type key struct{ actor, target Role }
	allowed := map[key]bool{
		{RoleHost, RoleAdmin}: true, {RoleHost, RolePlayer}: true,
		{RoleAdmin, RolePlayer}: true,
	}
	for actor := Role(0); actor <= RoleGuest; actor++ {
		for target := Role(0); target <= RoleGuest; target++ {
			got := CanLockTunnel(actor, target)
			want := allowed[key{actor, target}]
			if got != want {
				t.Errorf("CanLockTunnel(%s, target=%s) = %v, want %v", actor, target, got, want)
			}
		}
	}
	// 房主不能锁定房主/访客；管理员不能锁定管理员/房主/访客；玩家/访客不能锁定。
	for _, k := range []key{{RoleHost, RoleHost}, {RoleHost, RoleGuest}, {RoleAdmin, RoleAdmin}, {RoleAdmin, RoleHost}, {RoleAdmin, RoleGuest}, {RolePlayer, RolePlayer}, {RoleGuest, RolePlayer}} {
		if CanLockTunnel(k.actor, k.target) {
			t.Errorf("CanLockTunnel(%s, %s) = true, want false", k.actor, k.target)
		}
	}
}

func TestCanUnlockLevel(t *testing.T) {
	cases := []struct {
		actor Role
		level string
		want  bool
	}{
		{RoleHost, LockLevelAdmin, true}, {RoleHost, LockLevelHost, true},
		{RoleAdmin, LockLevelAdmin, true}, {RoleAdmin, LockLevelHost, false},
		{RolePlayer, LockLevelAdmin, false}, {RolePlayer, LockLevelHost, false},
		{RoleGuest, LockLevelAdmin, false}, {RoleGuest, LockLevelHost, false},
		{RoleHost, "", false}, {RoleHost, "root", false}, {RoleAdmin, "HOST", false},
	}
	for _, tc := range cases {
		if got := CanUnlockLevel(tc.actor, tc.level); got != tc.want {
			t.Errorf("CanUnlockLevel(%s, %q) = %v, want %v", tc.actor, tc.level, got, tc.want)
		}
	}
	if !ValidLockLevel("admin") || !ValidLockLevel("host") || ValidLockLevel("Admin") || ValidLockLevel("") {
		t.Errorf("ValidLockLevel wrong")
	}
}

func TestCanSeeInviteScopes(t *testing.T) {
	hostID := MemberID{}
	adminA := MemberID{1}
	adminB := MemberID{2}
	player := MemberID{3}
	guest := MemberID{4}
	kicked := MemberID{5}
	recOf := func(typ string, id MemberID) InviteRecord {
		r := InviteRecord{InviterType: typ, InviterID: id}
		if typ == OwnerTypeHost {
			r.InviterRole = RoleHost
		}
		return r
	}
	hostRec := recOf(OwnerTypeHost, hostID)
	adminARec := recOf(OwnerTypeMember, adminA)
	adminBRec := recOf(OwnerTypeMember, adminB)
	playerRec := recOf(OwnerTypeMember, player)
	guestRec := recOf(OwnerTypeMember, guest)
	kickedRec := recOf(OwnerTypeMember, kicked)

	// ok/role 即调用方按当前网络成员表提供的 inviterExists/inviterCurrentRole；host 记录视为存在且角色 host。
	cases := []struct {
		name    string
		actor   Role
		actorID MemberID
		rec     InviteRecord
		ok      bool
		role    Role
		want    bool
	}{
		// 房主：全部可见（含被踢成员的历史记录）。
		{"host sees host invite", RoleHost, hostID, hostRec, true, RoleHost, true},
		{"host sees admin invite", RoleHost, hostID, adminARec, true, RoleAdmin, true},
		{"host sees kicked invite", RoleHost, hostID, kickedRec, false, Role(0), true},
		// 管理员 A：自己 + 当前玩家/访客；不可见其他管理员、房主、被踢/已不存在邀请者。
		{"admin sees own", RoleAdmin, adminA, adminARec, true, RoleAdmin, true},
		{"admin not see other admin", RoleAdmin, adminA, adminBRec, true, RoleAdmin, false},
		{"admin not see host", RoleAdmin, adminA, hostRec, true, RoleHost, false},
		{"admin sees player", RoleAdmin, adminA, playerRec, true, RolePlayer, true},
		{"admin sees guest", RoleAdmin, adminA, guestRec, true, RoleGuest, true},
		{"admin not see kicked", RoleAdmin, adminA, kickedRec, false, Role(0), false},
		// 玩家：仅自己。
		{"player sees own", RolePlayer, player, playerRec, true, RolePlayer, true},
		{"player not see guest", RolePlayer, player, guestRec, true, RoleGuest, false},
		{"player not see admin", RolePlayer, player, adminARec, true, RoleAdmin, false},
		{"player not see host", RolePlayer, player, hostRec, true, RoleHost, false},
		// 访客：仅自己（通常为空/历史记录）。
		{"guest sees own", RoleGuest, guest, guestRec, true, RoleGuest, true},
		{"guest not see player", RoleGuest, guest, playerRec, true, RolePlayer, false},
		// 非法角色。
		{"invalid role", Role(0), player, playerRec, true, RolePlayer, false},
	}
	for _, tc := range cases {
		if got := CanSeeInvite(tc.actor, tc.actorID, tc.rec, tc.ok, tc.role); got != tc.want {
			t.Errorf("%s: CanSeeInvite = %v, want %v", tc.name, got, tc.want)
		}
	}
	// 已降为访客的邀请者：其历史记录对管理员仍可见（帮助管理员确认未撤销的旧码均已失效）。
	oldPlayerRec := recOf(OwnerTypeMember, player)
	if !CanSeeInvite(RoleAdmin, adminA, oldPlayerRec, true, RoleGuest) {
		t.Errorf("admin should see records of a current guest member")
	}
	// 同一记录：管理员自身降为玩家后按玩家范围（仅自己）。
	if CanSeeInvite(RolePlayer, adminA, playerRec, true, RolePlayer) {
		t.Errorf("demoted admin must not see other player's invite")
	}
}

// TestProtocolV2ConstantsFreeze 固定 gamelink/2 冻结常量，防止误改。
func TestProtocolV2ConstantsFreeze(t *testing.T) {
	if ProtocolVersion != 2 || ALPN != "gamelink/2" {
		t.Fatalf("protocol version/ALPN = %d/%q, want 2/gamelink/2", ProtocolVersion, ALPN)
	}
	if MaxNameBytes != 96 || MaxNicknameWidth != 16 || MaxNicknameBytes != 128 || PlayerTunnelQuota != 2 || MaxInviteRecordsPerNetwork != 128 {
		t.Fatalf("name/nickname/quota constants changed")
	}
	if DatagramVersion != 2 || DatagramHeaderSize != 40 || MaxRelayDatagramSize != 1200 {
		t.Fatalf("datagram constants changed")
	}
	if HostKeyDeriveLabel != "gamelink/v2/host-key-derive" || InviteKeyHashLabel != "gamelink/v2/invite-key" ||
		HostAuthDomain != "gamelink/v2/host-auth\n" || MemberResumeDomain != "gamelink/v2/member-resume\n" ||
		DeviceFingerprintLabel != "gamelink/v2/device-fingerprint\n" {
		t.Fatalf("domain separation labels changed")
	}
	if _, err := ParseHostKey("glhost_" + strings.Repeat("y", 52)); err != nil && !errors.Is(err, ErrInvalidHostKey) {
		t.Fatalf("unexpected error type")
	}
}
