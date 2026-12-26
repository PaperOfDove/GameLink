package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
)

func vlanTestNetworkID() NetworkID { return testNetworkID() }

func vlanTestMemberID(b byte) MemberID {
	var id MemberID
	for i := range id {
		id[i] = b + byte(i)
	}
	return id
}

func vlanTestRoomID(seed byte) VLANRoomID {
	return VLANRoomID{seed, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
}

func vlanValidRoomConfig() VLANRoomConfig {
	return VLANRoomConfig{
		Name:        "游戏房间",
		Subnet:      "10.42.0.0/24",
		PoolStart:   "10.42.0.10",
		PoolEnd:     "10.42.0.99",
		StaticStart: "10.42.0.100",
		StaticEnd:   "10.42.0.200",
	}
}

func vlanTestRoom(seed byte) VLANRoom {
	cfg := vlanValidRoomConfig()
	return VLANRoom{
		RoomID:      vlanTestRoomID(seed),
		NetworkID:   vlanTestNetworkID(),
		Name:        cfg.Name,
		Subnet:      cfg.Subnet,
		PoolStart:   cfg.PoolStart,
		PoolEnd:     cfg.PoolEnd,
		StaticStart: cfg.StaticStart,
		StaticEnd:   cfg.StaticEnd,
		CreatedAt:   1800000000,
		UpdatedAt:   1800000000,
	}
}

func TestVLANRoomIDTextAndJSON(t *testing.T) {
	var id VLANRoomID
	for i := range id {
		id[i] = byte(i + 1)
	}
	if got, want := id.String(), "0102030405060708"; got != want {
		t.Fatalf("VLANRoomID.String() = %q, want %q", got, want)
	}
	parsed, err := ParseVLANRoomID("0102030405060708")
	if err != nil || parsed != id {
		t.Fatalf("ParseVLANRoomID = %v, %v", parsed, err)
	}
	if parsed, err := ParseVLANRoomID("A1B2C3D4E5F60708"); err != nil || parsed.String() != "a1b2c3d4e5f60708" {
		t.Fatalf("uppercase parse = %v, %v", parsed, err)
	}
	for _, bad := range []string{"", "0102", "01020304050607080", "zzzzzzzzzzzzzzzz", "0x01020304050607"} {
		if _, err := ParseVLANRoomID(bad); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseVLANRoomID(%q) err = %v, want ErrInvalidID", bad, err)
		}
	}
	if !(VLANRoomID{}).IsZero() || id.IsZero() {
		t.Fatal("VLANRoomID.IsZero mismatch")
	}
	if _, err := NewVLANRoomID(); err != nil {
		t.Fatalf("NewVLANRoomID: %v", err)
	}
	raw, err := json.Marshal(struct {
		RoomID VLANRoomID `json:"room_id"`
	}{id})
	if err != nil || string(raw) != `{"room_id":"0102030405060708"}` {
		t.Fatalf("JSON marshal = %s, %v", raw, err)
	}
	var back struct {
		RoomID VLANRoomID `json:"room_id"`
	}
	if err := json.Unmarshal([]byte(`{"room_id":"A1B2C3D4E5F60708"}`), &back); err != nil || back.RoomID.String() != "a1b2c3d4e5f60708" {
		t.Fatalf("JSON unmarshal = %v, %v", back.RoomID, err)
	}
	if err := json.Unmarshal([]byte(`{"room_id":"xyz"}`), &back); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("JSON bad room_id err = %v, want ErrInvalidID", err)
	}
}

func TestVLANCapabilityDefaultsAndValidation(t *testing.T) {
	def := DefaultVLANCapability()
	if err := def.Validate(); err != nil {
		t.Fatalf("DefaultVLANCapability().Validate: %v", err)
	}
	if def.Version != 1 || def.MaxRoomsPerNetwork != 4 || def.MaxLeasesPerRoom != 64 ||
		def.MTU != 1400 || def.MaxPacketSize != 1500 || def.MaxDatagramSize != 1200 || def.MaxFragments != 4 {
		t.Fatalf("unexpected default capability: %+v", def)
	}
	raw, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"version":1`, `"max_rooms_per_network":4`, `"max_leases_per_room":64`, `"mtu":1400`,
		`"max_packet_size":1500`, `"max_datagram_size":1200`, `"max_fragments":4`,
		`"packets_per_second_per_conn":1000`, `"packets_per_second_per_room":5000`,
		`"bytes_per_second_per_conn":4194304`, `"bytes_per_second_per_room":33554432`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("default capability JSON missing %s: %s", key, raw)
		}
	}
	var back VLANCapability
	if err := json.Unmarshal(raw, &back); err != nil || back != def {
		t.Fatalf("capability JSON roundtrip: %+v, %v", back, err)
	}
	mut := func(f func(c *VLANCapability)) VLANCapability {
		c := def
		f(&c)
		return c
	}
	bad := map[string]VLANCapability{
		"version":       mut(func(c *VLANCapability) { c.Version = 2 }),
		"rooms_zero":    mut(func(c *VLANCapability) { c.MaxRoomsPerNetwork = 0 }),
		"rooms_over":    mut(func(c *VLANCapability) { c.MaxRoomsPerNetwork = HardMaxVLANRoomsPerNetwork + 1 }),
		"leases_zero":   mut(func(c *VLANCapability) { c.MaxLeasesPerRoom = 0 }),
		"leases_over":   mut(func(c *VLANCapability) { c.MaxLeasesPerRoom = HardMaxVLANLeasesPerRoom + 1 }),
		"mtu_low":       mut(func(c *VLANCapability) { c.MTU = VLANMinMTU - 1 }),
		"mtu_high":      mut(func(c *VLANCapability) { c.MTU = VLANMaxMTU + 1 }),
		"mtu_gt_packet": mut(func(c *VLANCapability) { c.MTU = 1400; c.MaxPacketSize = 1300 }),
		"packet_low":    mut(func(c *VLANCapability) { c.MaxPacketSize = 575 }),
		"packet_high":   mut(func(c *VLANCapability) { c.MaxPacketSize = 1501 }),
		"datagram_low": mut(func(c *VLANCapability) {
			c.MaxDatagramSize = 575
			c.MaxFragments = 4
			c.MaxPacketSize = 576
			c.MTU = 576
		}),
		"datagram_high":      mut(func(c *VLANCapability) { c.MaxDatagramSize = 1201 }),
		"fragments_zero":     mut(func(c *VLANCapability) { c.MaxFragments = 0 }),
		"fragments_over":     mut(func(c *VLANCapability) { c.MaxFragments = 5 }),
		"capacity_too_small": mut(func(c *VLANCapability) { c.MaxDatagramSize = 576; c.MaxFragments = 2; c.MaxPacketSize = 1500 }),
		"pps_conn_zero":      mut(func(c *VLANCapability) { c.PacketsPerSecondPerConn = 0 }),
		"pps_conn_over":      mut(func(c *VLANCapability) { c.PacketsPerSecondPerConn = HardMaxVLANPacketsPerSecondPerConn + 1 }),
		"pps_room_over":      mut(func(c *VLANCapability) { c.PacketsPerSecondPerRoom = HardMaxVLANPacketsPerSecondPerRoom + 1 }),
		"bps_conn_over":      mut(func(c *VLANCapability) { c.BytesPerSecondPerConn = HardMaxVLANBytesPerSecondPerConn + 1 }),
		"bps_room_over":      mut(func(c *VLANCapability) { c.BytesPerSecondPerRoom = HardMaxVLANBytesPerSecondPerRoom + 1 }),
	}
	for name, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: Validate unexpectedly succeeded (%+v)", name, c)
		}
	}

	if !HasCapability(DefaultCapabilities(), CapabilityVLAN) || !HasCapability([]string{"x", "vlan"}, "vlan") {
		t.Fatal("HasCapability should find vlan")
	}
	for _, caps := range [][]string{nil, {}, {"VLAN"}, {"vlan2"}, {"vlan "}} {
		if HasCapability(caps, CapabilityVLAN) {
			t.Errorf("HasCapability(%v, vlan) = true, want false", caps)
		}
	}
}

func TestVLANRolePermissions(t *testing.T) {
	for _, r := range []Role{RoleHost, RoleAdmin} {
		if !CanManageVLANRooms(r) || !CanJoinVLAN(r) || !CanLeaveVLAN(r) {
			t.Errorf("role %s: expected manage+join+leave", r)
		}
	}
	if CanManageVLANRooms(RolePlayer) || !CanJoinVLAN(RolePlayer) || !CanLeaveVLAN(RolePlayer) {
		t.Error("player: manage=false join=true leave=true expected")
	}
	if CanManageVLANRooms(RoleGuest) || CanJoinVLAN(RoleGuest) || !CanLeaveVLAN(RoleGuest) {
		t.Error("guest: manage=false join=false leave=true(idempotent no-op) expected")
	}
	if CanManageVLANRooms(0) || CanJoinVLAN(0) || CanLeaveVLAN(0) || CanJoinVLAN(5) || CanLeaveVLAN(5) {
		t.Error("invalid roles must be denied")
	}
}

func TestParseVLANIPv4(t *testing.T) {
	for _, s := range []string{"10.42.0.150", "172.16.0.1", "192.168.1.254", "255.255.255.255", "0.0.0.0"} {
		a, ok := ParseVLANIPv4(s)
		if !ok || a.String() != s {
			t.Errorf("ParseVLANIPv4(%q) = %v, %v", s, a, ok)
		}
	}
	for _, s := range []string{"", " 10.42.0.1", "10.42.0.1 ", "10.42.0.010", "10.42.0.256", "10.42.0.0/24", "fd00::1", "::ffff:10.42.0.1", "10.42.0.1%eth0"} {
		if a, ok := ParseVLANIPv4(s); ok {
			t.Errorf("ParseVLANIPv4(%q) = %v, want invalid", s, a)
		}
	}
}

func TestParseVLANRoomPlanValid(t *testing.T) {
	cfg := vlanValidRoomConfig()
	plan, err := ParseVLANRoomPlan(cfg)
	if err != nil {
		t.Fatalf("ParseVLANRoomPlan: %v", err)
	}
	if plan.Subnet.String() != "10.42.0.0/24" || plan.NetworkAddr.String() != "10.42.0.0" || plan.BroadcastAddr.String() != "10.42.0.255" ||
		plan.FirstHost.String() != "10.42.0.1" || plan.LastHost.String() != "10.42.0.254" {
		t.Fatalf("plan bounds wrong: %+v", plan)
	}
	if !plan.HasStaticRange || plan.StaticStart.String() != "10.42.0.100" || plan.StaticEnd.String() != "10.42.0.200" {
		t.Fatalf("plan static bounds wrong: %+v", plan)
	}
	if !plan.LeaseIPAllowed(VLANModeAuto, netip.MustParseAddr("10.42.0.10")) || plan.LeaseIPAllowed(VLANModeAuto, netip.MustParseAddr("10.42.0.100")) {
		t.Fatal("auto pool boundary wrong")
	}
	if !plan.LeaseIPAllowed(VLANModeStatic, netip.MustParseAddr("10.42.0.100")) || plan.LeaseIPAllowed(VLANModeStatic, netip.MustParseAddr("10.42.0.99")) ||
		plan.LeaseIPAllowed(VLANModeStatic, netip.MustParseAddr("10.42.0.201")) {
		t.Fatal("static range boundary wrong")
	}
	if plan.LeaseIPAllowed("dhcp", netip.MustParseAddr("10.42.0.100")) || plan.LeaseIPAllowed(VLANModeStatic, netip.MustParseAddr("fd00::1")) {
		t.Fatal("invalid mode or IPv6 must not be allowed")
	}
	if err := ValidateVLANRoomConfig(cfg); err != nil {
		t.Fatalf("ValidateVLANRoomConfig: %v", err)
	}

	// 无静态范围：静态允许整个可用主机范围减去自动池。
	noStatic := VLANRoomConfig{Name: "auto+static", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.1", PoolEnd: "10.42.0.99"}
	p2, err := ParseVLANRoomPlan(noStatic)
	if err != nil {
		t.Fatalf("no-static plan: %v", err)
	}
	if p2.HasStaticRange || p2.StaticStart.IsValid() || p2.StaticEnd.IsValid() {
		t.Fatalf("no-static plan should have zero static bounds: %+v", p2)
	}
	for ip, want := range map[string]bool{
		"10.42.0.1": false, "10.42.0.50": false, "10.42.0.99": false,
		"10.42.0.100": true, "10.42.0.254": true, "10.42.0.0": false, "10.42.0.255": false,
	} {
		if got := p2.StaticAllowed(netip.MustParseAddr(ip)); got != want {
			t.Errorf("no-static StaticAllowed(%s) = %v, want %v", ip, got, want)
		}
	}
	if p2.StaticAllowed(netip.MustParseAddr("10.42.1.1")) || p2.StaticAllowed(netip.MustParseAddr("fd00::1")) {
		t.Error("static outside subnet must not be allowed")
	}

	// 自动池覆盖全部可用主机：合法但静态无可用地址。
	full := VLANRoomConfig{Name: "auto-only", Subnet: "10.0.0.0/29", PoolStart: "10.0.0.1", PoolEnd: "10.0.0.6"}
	p3, err := ParseVLANRoomPlan(full)
	if err != nil {
		t.Fatalf("full pool plan: %v", err)
	}
	if p3.BroadcastAddr.String() != "10.0.0.7" || p3.StaticAllowed(netip.MustParseAddr("10.0.0.3")) {
		t.Fatalf("/29 full-pool plan wrong: %+v", p3)
	}

	// 其他私网块与边界前缀 /16、/29（配置了静态范围）。
	valid := []VLANRoomConfig{
		{Name: "172", Subnet: "172.16.0.0/16", PoolStart: "172.16.0.1", PoolEnd: "172.16.0.254"},
		{Name: "192", Subnet: "192.168.255.0/24", PoolStart: "192.168.255.10", PoolEnd: "192.168.255.20", StaticStart: "192.168.255.21", StaticEnd: "192.168.255.254"},
		{Name: "29", Subnet: "192.168.1.0/29", PoolStart: "192.168.1.1", PoolEnd: "192.168.1.3", StaticStart: "192.168.1.4", StaticEnd: "192.168.1.6"},
		{Name: "172.31", Subnet: "172.31.0.0/16", PoolStart: "172.31.255.1", PoolEnd: "172.31.255.254"},
		{Name: "边界相邻", Subnet: "10.0.0.0/16", PoolStart: "10.0.0.1", PoolEnd: "10.0.0.254", StaticStart: "10.0.1.0", StaticEnd: "10.0.1.254"},
	}
	for _, c := range valid {
		if _, err := ParseVLANRoomPlan(c); err != nil {
			t.Errorf("valid config %q rejected: %v", c.Name, err)
		}
	}
}

func TestParseVLANRoomPlanInvalid(t *testing.T) {
	base := vlanValidRoomConfig()
	cases := []struct {
		name string
		mod  func(c *VLANRoomConfig)
		want error
	}{
		{"empty_name", func(c *VLANRoomConfig) { c.Name = "" }, ErrInvalidVLANRoom},
		{"padded_name", func(c *VLANRoomConfig) { c.Name = " room" }, ErrInvalidVLANRoom},
		{"name_too_long", func(c *VLANRoomConfig) { c.Name = strings.Repeat("a", MaxNameBytes+1) }, ErrInvalidVLANRoom},
		{"name_control", func(c *VLANRoomConfig) { c.Name = "a\x00b" }, ErrInvalidVLANRoom},
		{"empty_subnet", func(c *VLANRoomConfig) { c.Subnet = "" }, ErrVLANInvalidSubnet},
		{"subnet_no_prefix", func(c *VLANRoomConfig) { c.Subnet = "10.42.0.0" }, ErrVLANInvalidSubnet},
		{"subnet_ipv6", func(c *VLANRoomConfig) { c.Subnet = "fd00::/64" }, ErrVLANInvalidSubnet},
		{"subnet_public_doc", func(c *VLANRoomConfig) { c.Subnet = "192.0.2.0/24" }, ErrVLANInvalidSubnet},
		{"subnet_public_11", func(c *VLANRoomConfig) { c.Subnet = "11.0.0.0/16" }, ErrVLANInvalidSubnet},
		{"subnet_public_172_15", func(c *VLANRoomConfig) { c.Subnet = "172.15.0.0/16" }, ErrVLANInvalidSubnet},
		{"subnet_public_172_32", func(c *VLANRoomConfig) { c.Subnet = "172.32.0.0/16" }, ErrVLANInvalidSubnet},
		{"subnet_public_192_169", func(c *VLANRoomConfig) { c.Subnet = "192.169.0.0/16" }, ErrVLANInvalidSubnet},
		{"subnet_too_wide", func(c *VLANRoomConfig) { c.Subnet = "10.0.0.0/15" }, ErrVLANInvalidSubnet},
		{"subnet_too_narrow", func(c *VLANRoomConfig) { c.Subnet = "10.42.0.0/30" }, ErrVLANInvalidSubnet},
		{"subnet_host_bits", func(c *VLANRoomConfig) { c.Subnet = "10.42.0.1/24" }, ErrVLANInvalidSubnet},
		{"subnet_padded", func(c *VLANRoomConfig) { c.Subnet = " 10.42.0.0/24" }, ErrVLANInvalidSubnet},
		{"pool_start_outside", func(c *VLANRoomConfig) { c.PoolStart = "10.43.0.10" }, ErrVLANInvalidRange},
		{"pool_end_outside", func(c *VLANRoomConfig) { c.PoolEnd = "10.43.0.10" }, ErrVLANInvalidRange},
		{"pool_start_network", func(c *VLANRoomConfig) { c.PoolStart = "10.42.0.0" }, ErrVLANInvalidRange},
		{"pool_end_broadcast", func(c *VLANRoomConfig) { c.PoolEnd = "10.42.0.255" }, ErrVLANInvalidRange},
		{"pool_start_gt_end", func(c *VLANRoomConfig) { c.PoolStart = "10.42.0.99"; c.PoolEnd = "10.42.0.10" }, ErrVLANInvalidRange},
		{"pool_ipv6", func(c *VLANRoomConfig) { c.PoolStart = "fd00::1" }, ErrVLANInvalidRange},
		{"pool_malformed", func(c *VLANRoomConfig) { c.PoolStart = "10.42.0.300" }, ErrVLANInvalidRange},
		{"pool_padded", func(c *VLANRoomConfig) { c.PoolStart = " 10.42.0.10" }, ErrVLANInvalidRange},
		{"static_only_start", func(c *VLANRoomConfig) { c.StaticEnd = "" }, ErrVLANInvalidRange},
		{"static_only_end", func(c *VLANRoomConfig) { c.StaticStart = "" }, ErrVLANInvalidRange},
		{"static_start_outside", func(c *VLANRoomConfig) { c.StaticStart = "10.43.0.100" }, ErrVLANInvalidRange},
		{"static_end_broadcast", func(c *VLANRoomConfig) { c.StaticEnd = "10.42.0.255" }, ErrVLANInvalidRange},
		{"static_start_gt_end", func(c *VLANRoomConfig) { c.StaticStart = "10.42.0.200"; c.StaticEnd = "10.42.0.100" }, ErrVLANInvalidRange},
		{"static_overlap_pool", func(c *VLANRoomConfig) { c.StaticStart = "10.42.0.99"; c.StaticEnd = "10.42.0.200" }, ErrVLANInvalidRange},
		{"static_inside_pool", func(c *VLANRoomConfig) { c.StaticStart = "10.42.0.20"; c.StaticEnd = "10.42.0.30" }, ErrVLANInvalidRange},
		{"static_malformed", func(c *VLANRoomConfig) { c.StaticEnd = "10.42.0.200/24" }, ErrVLANInvalidRange},
	}
	for _, tc := range cases {
		cfg := base
		tc.mod(&cfg)
		_, err := ParseVLANRoomPlan(cfg)
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want errors.Is(%v)", tc.name, err, tc.want)
		}
		if !errors.Is(err, ErrInvalidVLANRoom) {
			t.Errorf("%s: err = %v must also match ErrInvalidVLANRoom", tc.name, err)
		}
	}
}

func TestVLANRoomValidateAndPlan(t *testing.T) {
	room := vlanTestRoom(1)
	if err := room.Validate(); err != nil {
		t.Fatalf("valid room: %v", err)
	}
	if room.Config() != vlanValidRoomConfig() {
		t.Fatalf("Config() = %+v", room.Config())
	}
	plan, err := room.Plan()
	if err != nil || plan.Subnet.String() != "10.42.0.0/24" {
		t.Fatalf("Plan = %+v, %v", plan, err)
	}
	raw, err := json.Marshal(room)
	if err != nil {
		t.Fatal(err)
	}
	var back VLANRoom
	if err := json.Unmarshal(raw, &back); err != nil || back != room {
		t.Fatalf("room JSON roundtrip: %+v %v", back, err)
	}
	if strings.Contains(string(raw), "static_start\":\"\"") {
		t.Errorf("empty static range should be omitted: %s", raw)
	}
	noStatic := room
	noStatic.StaticStart, noStatic.StaticEnd = "", ""
	raw, _ = json.Marshal(noStatic)
	if strings.Contains(string(raw), "static_start") || strings.Contains(string(raw), "static_end") {
		t.Errorf("absent static range must be omitted: %s", raw)
	}

	bad := []struct {
		name string
		mod  func(r *VLANRoom)
	}{
		{"zero_room_id", func(r *VLANRoom) { r.RoomID = VLANRoomID{} }},
		{"zero_network_id", func(r *VLANRoom) { r.NetworkID = NetworkID{} }},
		{"zero_created", func(r *VLANRoom) { r.CreatedAt = 0 }},
		{"updated_before_created", func(r *VLANRoom) { r.UpdatedAt = r.CreatedAt - 1 }},
		{"bad_config", func(r *VLANRoom) { r.Subnet = "192.0.2.0/24" }},
	}
	for _, tc := range bad {
		r := room
		tc.mod(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestVLANLeaseValidationAndRoomMatch(t *testing.T) {
	netID := vlanTestNetworkID()
	room := vlanTestRoom(1)
	hostLease := VLANLease{NetworkID: netID, RoomID: room.RoomID, OwnerType: OwnerTypeHost, IP: "10.42.0.10", Mode: VLANModeAuto, AssignedAt: 1800000001, UpdatedAt: 1800000001}
	memberLease := VLANLease{NetworkID: netID, RoomID: room.RoomID, OwnerType: OwnerTypeMember, OwnerID: vlanTestMemberID(0x40), IP: "10.42.0.100", Mode: VLANModeStatic, AssignedAt: 1800000002, UpdatedAt: 1800000003}
	for _, l := range []VLANLease{hostLease, memberLease} {
		if err := ValidateVLANLease(l); err != nil {
			t.Fatalf("ValidateVLANLease(%+v): %v", l, err)
		}
		if err := l.MatchesRoom(room); err != nil {
			t.Fatalf("MatchesRoom(%+v): %v", l, err)
		}
	}
	badLeases := []struct {
		name string
		mod  func(l *VLANLease)
	}{
		{"zero_network", func(l *VLANLease) { l.NetworkID = NetworkID{} }},
		{"zero_room", func(l *VLANLease) { l.RoomID = VLANRoomID{} }},
		{"bad_owner_type", func(l *VLANLease) { l.OwnerType = "guest" }},
		{"member_zero_owner", func(l *VLANLease) { l.OwnerType = OwnerTypeMember; l.OwnerID = MemberID{} }},
		{"host_nonzero_owner", func(l *VLANLease) { l.OwnerType = OwnerTypeHost; l.OwnerID = vlanTestMemberID(0x40) }},
		{"ipv6", func(l *VLANLease) { l.IP = "fd00::1" }},
		{"ip_malformed", func(l *VLANLease) { l.IP = "10.42.0.999" }},
		{"bad_mode", func(l *VLANLease) { l.Mode = "dhcp" }},
		{"zero_assigned", func(l *VLANLease) { l.AssignedAt = 0 }},
		{"updated_before_assigned", func(l *VLANLease) { l.UpdatedAt = l.AssignedAt - 1 }},
	}
	for _, tc := range badLeases {
		l := hostLease
		tc.mod(&l)
		if err := ValidateVLANLease(l); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
	// MatchesRoom: 网络/房间不匹配、IP 不符合规划与模式。
	mismatch := []struct {
		name string
		mod  func(l *VLANLease)
	}{
		{"wrong_network", func(l *VLANLease) { l.NetworkID = NetworkID{0xaa} }},
		{"wrong_room", func(l *VLANLease) { l.RoomID = vlanTestRoomID(9) }},
		{"auto_outside_pool", func(l *VLANLease) { l.IP = "10.42.0.100" }},
		{"auto_network_addr", func(l *VLANLease) { l.IP = "10.42.0.0" }},
		{"static_in_pool", func(l *VLANLease) { l.Mode = VLANModeStatic; l.IP = "10.42.0.50" }},
		{"static_outside_range", func(l *VLANLease) { l.IP = "10.42.0.201" }},
		{"static_broadcast", func(l *VLANLease) { l.IP = "10.42.0.255" }},
	}
	for _, tc := range mismatch {
		l := hostLease
		tc.mod(&l)
		if err := ValidateVLANLease(l); err != nil {
			t.Errorf("%s: lease base fields should stay valid: %v", tc.name, err)
			continue
		}
		if err := l.MatchesRoom(room); !errors.Is(err, ErrInvalidVLANLease) {
			t.Errorf("%s: MatchesRoom err = %v, want ErrInvalidVLANLease", tc.name, err)
		}
	}
	// 未配置静态范围时，静态 IP 允许自动池之外；自动池内不允许。
	noStaticRoom := room
	noStaticRoom.StaticStart, noStaticRoom.StaticEnd = "", ""
	l1 := hostLease
	l1.Mode, l1.IP = VLANModeStatic, "10.42.0.150"
	if err := l1.MatchesRoom(noStaticRoom); err != nil {
		t.Errorf("static outside pool without static range should match: %v", err)
	}
	l1.IP = "10.42.0.50"
	if err := l1.MatchesRoom(noStaticRoom); !errors.Is(err, ErrInvalidVLANLease) {
		t.Errorf("static inside pool without static range err = %v", err)
	}
}

func TestVLANStateValidateAndSort(t *testing.T) {
	netID := vlanTestNetworkID()
	room1 := vlanTestRoom(1)
	room2 := vlanTestRoom(2)
	room2.Name, room2.Subnet, room2.PoolStart, room2.PoolEnd, room2.StaticStart, room2.StaticEnd =
		"第二房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.99", "10.43.0.100", "10.43.0.200"
	room2.CreatedAt, room2.UpdatedAt = 1800000010, 1800000010
	st := VLANState{
		NetworkID: netID,
		Rooms:     []VLANRoom{room2, room1},
		Leases: []VLANLease{
			{NetworkID: netID, RoomID: room2.RoomID, OwnerType: OwnerTypeMember, OwnerID: vlanTestMemberID(0x50), IP: "10.43.0.10", Mode: VLANModeAuto, AssignedAt: 1, UpdatedAt: 1},
			{NetworkID: netID, RoomID: room1.RoomID, OwnerType: OwnerTypeHost, IP: "10.42.0.200", Mode: VLANModeStatic, AssignedAt: 1, UpdatedAt: 1},
			{NetworkID: netID, RoomID: room1.RoomID, OwnerType: OwnerTypeMember, OwnerID: vlanTestMemberID(0x40), IP: "10.42.0.10", Mode: VLANModeAuto, AssignedAt: 1, UpdatedAt: 1},
		},
	}
	if err := st.Validate(); err != nil {
		t.Fatalf("valid VLANState: %v", err)
	}
	// JSON 空数组语义。
	empty := VLANState{NetworkID: netID, Rooms: []VLANRoom{}, Leases: []VLANLease{}}
	if err := empty.Validate(); err != nil {
		t.Fatalf("empty VLANState: %v", err)
	}
	raw, _ := json.Marshal(empty)
	if !strings.Contains(string(raw), `"rooms":[]`) || !strings.Contains(string(raw), `"leases":[]`) {
		t.Fatalf("empty state JSON = %s", raw)
	}
	var back VLANState
	if err := json.Unmarshal(raw, &back); err != nil || back.NetworkID != netID || len(back.Rooms) != 0 || len(back.Leases) != 0 {
		t.Fatalf("empty state roundtrip: %+v %v", back, err)
	}

	SortVLANRooms(st.Rooms)
	if st.Rooms[0].RoomID != room1.RoomID || st.Rooms[1].RoomID != room2.RoomID {
		t.Fatalf("SortVLANRooms order wrong: %v", st.Rooms)
	}
	SortVLANLeases(st.Leases)
	if st.Leases[0].IP != "10.42.0.10" || st.Leases[1].IP != "10.42.0.200" || st.Leases[2].IP != "10.43.0.10" {
		t.Fatalf("SortVLANLeases order wrong: %+v", st.Leases)
	}

	cloneState := func() VLANState {
		c := st
		c.Rooms = append([]VLANRoom(nil), st.Rooms...)
		c.Leases = append([]VLANLease(nil), st.Leases...)
		return c
	}
	invalid := []struct {
		name string
		mod  func(s *VLANState)
	}{
		{"zero_network", func(s *VLANState) { s.NetworkID = NetworkID{} }},
		{"room_network_mismatch", func(s *VLANState) { s.Rooms[0].NetworkID = NetworkID{0xaa} }},
		{"duplicate_room_id", func(s *VLANState) { s.Rooms[1].RoomID = s.Rooms[0].RoomID }},
		{"duplicate_room_name", func(s *VLANState) { s.Rooms[1].Name = s.Rooms[0].Name }},
		{"overlapping_subnet", func(s *VLANState) {
			s.Rooms[1].Subnet, s.Rooms[1].PoolStart, s.Rooms[1].PoolEnd, s.Rooms[1].StaticStart, s.Rooms[1].StaticEnd =
				"10.42.0.128/25", "10.42.0.130", "10.42.0.140", "", ""
		}},
		{"lease_unknown_room", func(s *VLANState) { s.Leases[0].RoomID = vlanTestRoomID(0xee) }},
		{"lease_network_mismatch", func(s *VLANState) { s.Leases[0].NetworkID = NetworkID{0xaa} }},
		{"lease_ip_not_allowed", func(s *VLANState) { s.Leases[0].Mode, s.Leases[0].IP = VLANModeStatic, "10.43.0.10" }},
		{"duplicate_ip_same_room", func(s *VLANState) {
			s.Leases[1].OwnerType, s.Leases[1].OwnerID = OwnerTypeMember, vlanTestMemberID(0x70)
			s.Leases[1].IP, s.Leases[1].Mode = "10.42.0.10", VLANModeAuto
		}},
		{"same_owner_two_rooms", func(s *VLANState) {
			s.Leases[0].OwnerType, s.Leases[0].OwnerID = OwnerTypeHost, MemberID{}
			s.Leases[0].IP, s.Leases[0].Mode = "10.43.0.10", VLANModeAuto
			s.Leases[2].OwnerType, s.Leases[2].OwnerID = OwnerTypeHost, MemberID{}
			s.Leases[2].IP, s.Leases[2].Mode = "10.42.0.10", VLANModeAuto
		}},
		{"same_owner_same_room", func(s *VLANState) {
			s.Leases[1].OwnerType, s.Leases[1].OwnerID = OwnerTypeHost, MemberID{}
			s.Leases[1].IP, s.Leases[1].Mode = "10.42.0.200", VLANModeStatic
			s.Leases[2].OwnerType, s.Leases[2].OwnerID = OwnerTypeHost, MemberID{}
			s.Leases[2].IP, s.Leases[2].Mode = "10.42.0.10", VLANModeAuto
		}},
		{"invalid_lease", func(s *VLANState) { s.Leases[0].Mode = "dhcp" }},
	}
	for _, tc := range invalid {
		s := cloneState()
		tc.mod(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		} else if !errors.Is(err, ErrInvalidVLANState) {
			t.Errorf("%s: err = %v, want ErrInvalidVLANState", tc.name, err)
		}
	}

	// 房间数硬上限 / 每房间租约数硬上限。
	tooManyRooms := VLANState{NetworkID: netID, Rooms: []VLANRoom{}, Leases: []VLANLease{}}
	for i := 0; i <= HardMaxVLANRoomsPerNetwork; i++ {
		r := room1
		r.RoomID = vlanTestRoomID(byte(i + 1))
		r.Name = fmt.Sprintf("room-%d", i)
		r.Subnet = fmt.Sprintf("10.%d.0.0/24", 50+i)
		r.PoolStart, r.PoolEnd, r.StaticStart, r.StaticEnd = fmt.Sprintf("10.%d.0.10", 50+i), fmt.Sprintf("10.%d.0.99", 50+i), fmt.Sprintf("10.%d.0.100", 50+i), fmt.Sprintf("10.%d.0.200", 50+i)
		tooManyRooms.Rooms = append(tooManyRooms.Rooms, r)
	}
	if err := tooManyRooms.Validate(); !errors.Is(err, ErrInvalidVLANState) {
		t.Errorf("too many rooms err = %v", err)
	}
	tooManyLeases := VLANState{NetworkID: netID, Rooms: []VLANRoom{room1}, Leases: []VLANLease{}}
	for i := 0; i <= HardMaxVLANLeasesPerRoom; i++ {
		tooManyLeases.Leases = append(tooManyLeases.Leases, VLANLease{
			NetworkID: netID, RoomID: room1.RoomID, OwnerType: OwnerTypeMember, OwnerID: vlanTestMemberID(byte(i)),
			IP: fmt.Sprintf("10.42.0.%d", 10+i), Mode: VLANModeAuto, AssignedAt: 1, UpdatedAt: 1,
		})
	}
	if err := tooManyLeases.Validate(); !errors.Is(err, ErrInvalidVLANState) {
		t.Errorf("too many leases err = %v", err)
	}
}

// TestVLANStateMaxSnapshotFitsMinControlPayload 验证硬上限资源（4 房间 × 64 租约）的最坏 VLANState JSON
// 仍小于 max_control_payload 允许的最小值 65536，保证 EVENT_VLAN_STATE / VLAN_ROOM_LIST 不会被控制帧上限截断。
func TestVLANStateMaxSnapshotFitsMinControlPayload(t *testing.T) {
	netID := vlanTestNetworkID()
	st := VLANState{NetworkID: netID, Rooms: []VLANRoom{}, Leases: []VLANLease{}}
	for ri := 0; ri < HardMaxVLANRoomsPerNetwork; ri++ {
		second := 16 + ri
		subnet := fmt.Sprintf("172.%d.0.0/16", second)
		room := VLANRoom{
			RoomID:      vlanTestRoomID(byte(ri + 1)),
			NetworkID:   netID,
			Name:        fmt.Sprintf("r%d-", ri) + strings.Repeat("<", MaxNameBytes-3), // 唯一且最坏 JSON 转义（\u003c）
			Subnet:      subnet,
			PoolStart:   fmt.Sprintf("172.%d.0.1", second),
			PoolEnd:     fmt.Sprintf("172.%d.0.254", second),
			StaticStart: fmt.Sprintf("172.%d.1.0", second),
			StaticEnd:   fmt.Sprintf("172.%d.1.255", second),
			CreatedAt:   1893456000,
			UpdatedAt:   1893456000,
		}
		st.Rooms = append(st.Rooms, room)
		for li := 0; li < HardMaxVLANLeasesPerRoom; li++ {
			mode, ip := VLANModeAuto, fmt.Sprintf("172.%d.0.%d", second, li+1)
			if li%2 == 1 {
				mode, ip = VLANModeStatic, fmt.Sprintf("172.%d.1.%d", second, li)
			}
			owner := vlanTestMemberID(byte(li))
			owner[0], owner[1] = byte(0xf0+ri), byte(li)
			st.Leases = append(st.Leases, VLANLease{
				NetworkID: netID, RoomID: room.RoomID, OwnerType: OwnerTypeMember, OwnerID: owner,
				IP: ip, Mode: mode, AssignedAt: 1893456000, UpdatedAt: 1893456000,
			})
		}
	}
	if err := st.Validate(); err != nil {
		t.Fatalf("max snapshot state invalid: %v", err)
	}
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 65536 {
		t.Fatalf("worst-case VLANState JSON = %d bytes, exceeds minimum max_control_payload 65536", len(raw))
	}
	t.Logf("worst-case VLANState JSON = %d bytes (rooms=%d leases=%d)", len(raw), len(st.Rooms), len(st.Leases))
	if len(raw) >= 65536 {
		t.Fatal("no headroom below 65536")
	}
	// 帧编码也能容纳。
	frame, err := OKFrame(TypeVLANRoomList, 1, st)
	if err != nil {
		t.Fatalf("OKFrame max VLAN state: %v", err)
	}
	if len(frame.Payload) > MaxControlPayload {
		t.Fatalf("frame payload %d exceeds hard max", len(frame.Payload))
	}
}
