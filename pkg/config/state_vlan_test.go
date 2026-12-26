package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/protocol"
)

func vlanRoomID(seed byte) protocol.VLANRoomID {
	return protocol.VLANRoomID{seed, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
}

func testVLANRoomANet() protocol.VLANRoom {
	return protocol.VLANRoom{
		RoomID:      vlanRoomID(0x01),
		NetworkID:   netID(0x00),
		Name:        "主房间",
		Subnet:      "10.42.0.0/24",
		PoolStart:   "10.42.0.10",
		PoolEnd:     "10.42.0.99",
		StaticStart: "10.42.0.100",
		StaticEnd:   "10.42.0.200",
		CreatedAt:   1800000300,
		UpdatedAt:   1800000300,
	}
}

func testVLANRoomBNetA() protocol.VLANRoom {
	return protocol.VLANRoom{
		RoomID:    vlanRoomID(0x02),
		NetworkID: netID(0x00),
		Name:      "次房间",
		Subnet:    "10.43.0.0/24",
		PoolStart: "10.43.0.10",
		PoolEnd:   "10.43.0.99",
		CreatedAt: 1800000400,
		UpdatedAt: 1800000400,
	}
}

// testPersistedVLANA 返回 netA（含 admin A1、player B1、guest C1）的合法 VLAN 状态；
// rooms/leases 故意以非规范顺序给出，用于验证保存规范化。
func testPersistedVLANA() *PersistedVLAN {
	return &PersistedVLAN{
		Rooms: []protocol.VLANRoom{testVLANRoomBNetA(), testVLANRoomANet()},
		Leases: []protocol.VLANLease{
			{NetworkID: netID(0x00), RoomID: vlanRoomID(0x02), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xB1), IP: "10.43.0.10", Mode: protocol.VLANModeAuto, AssignedAt: 1800000500, UpdatedAt: 1800000500},
			{NetworkID: netID(0x00), RoomID: vlanRoomID(0x01), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xA1), IP: "10.42.0.150", Mode: protocol.VLANModeStatic, AssignedAt: 1800000510, UpdatedAt: 1800000520},
			{NetworkID: netID(0x00), RoomID: vlanRoomID(0x01), OwnerType: protocol.OwnerTypeHost, IP: "10.42.0.10", Mode: protocol.VLANModeAuto, AssignedAt: 1800000530, UpdatedAt: 1800000530},
		},
	}
}

func stateWithVLANA(t *testing.T) (*ServerState, *PersistedNetwork) {
	t.Helper()
	st := validState()
	pn := stateNetwork(st, netID(0x00))
	if pn == nil {
		t.Fatal("fixture missing netA")
	}
	pn.VLAN = testPersistedVLANA()
	return st, pn
}

func stateNetwork(st *ServerState, id protocol.NetworkID) *PersistedNetwork {
	for i := range st.Networks {
		if st.Networks[i].NetworkID == id {
			return &st.Networks[i]
		}
	}
	return nil
}

func TestServerStateWithoutVLANKeepsOldShape(t *testing.T) {
	st := validState()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := SaveServerState(path, st); err != nil {
		t.Fatalf("SaveServerState: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"vlan"`)) {
		t.Fatalf("state without VLAN data must not contain vlan field:\n%s", data)
	}
	// 模拟旧 v0.2.4 状态文件（无 vlan 字段）被新版本读取：加载成功且各网络 VLAN 为 nil。
	loaded, err := ParseServerState(data)
	if err != nil {
		t.Fatalf("ParseServerState(old shape): %v", err)
	}
	for i := range loaded.Networks {
		if loaded.Networks[i].VLAN != nil {
			t.Fatalf("old state network %d decoded with non-nil VLAN: %+v", i, loaded.Networks[i].VLAN)
		}
	}
	if err := loaded.Validate(); err != nil {
		t.Fatalf("loaded old state invalid: %v", err)
	}
	// 旧 JSON 中显式 "vlan": null 同样兼容。
	var generic map[string]any
	if err := json.Unmarshal(data, &generic); err != nil {
		t.Fatal(err)
	}
	nets := generic["networks"].([]any)
	nets[0].(map[string]any)["vlan"] = nil
	withNull, _ := json.Marshal(generic)
	parsed, err := ParseServerState(withNull)
	if err != nil {
		t.Fatalf("ParseServerState(vlan:null): %v", err)
	}
	if parsed.Networks[0].VLAN != nil {
		t.Fatalf("vlan:null should decode to nil")
	}
}

func TestPersistedVLANRoundTripAndCanonicalOrder(t *testing.T) {
	st, pn := stateWithVLANA(t)
	if err := st.Validate(); err != nil {
		t.Fatalf("state with valid VLAN rejected: %v", err)
	}
	before := &PersistedVLAN{
		Rooms:  append([]protocol.VLANRoom(nil), pn.VLAN.Rooms...),
		Leases: append([]protocol.VLANLease(nil), pn.VLAN.Leases...),
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := SaveServerState(path, st); err != nil {
		t.Fatalf("SaveServerState: %v", err)
	}
	// Save 不得修改调用方内存（克隆后排序）。
	if !reflect.DeepEqual(pn.VLAN, before) {
		t.Fatalf("SaveServerState mutated caller VLAN slices/order")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 原始 JSON 结构：仅含 VLAN 数据的网络带 "vlan" 对象；空网络省略该字段。
	var raw struct {
		Version  int `json:"version"`
		Networks []struct {
			NetworkID string          `json:"network_id"`
			VLAN      json.RawMessage `json:"vlan"`
		} `json:"networks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw.Version != 2 || len(raw.Networks) != 2 {
		t.Fatalf("raw header wrong: version=%d networks=%d", raw.Version, len(raw.Networks))
	}
	for _, rn := range raw.Networks {
		if rn.NetworkID == netID(0x00).String() {
			if len(rn.VLAN) == 0 || string(rn.VLAN) == "null" {
				t.Fatalf("netA missing vlan object in saved state")
			}
			for _, key := range []string{`"rooms"`, `"leases"`, `"room_id"`, `"pool_start"`, `"assigned_at"`, `"owner_type"`} {
				if !strings.Contains(string(rn.VLAN), key) {
					t.Errorf("saved vlan JSON missing %s: %s", key, rn.VLAN)
				}
			}
		} else if rn.NetworkID == netID(0x10).String() {
			if len(rn.VLAN) != 0 {
				t.Errorf("netB without VLAN data must omit vlan field, got %s", rn.VLAN)
			}
		}
	}
	loaded, err := ParseServerState(data)
	if err != nil {
		t.Fatalf("ParseServerState: %v", err)
	}
	if loaded.Networks[0].NetworkID != netID(0x00) {
		t.Fatalf("expected canonical network order with netA first, got %s", loaded.Networks[0].NetworkID)
	}
	la := stateNetwork(loaded, netID(0x00))
	if la == nil || la.VLAN == nil {
		t.Fatal("loaded netA missing VLAN")
	}
	if len(la.VLAN.Rooms) != 2 || la.VLAN.Rooms[0].RoomID != vlanRoomID(0x01) || la.VLAN.Rooms[1].RoomID != vlanRoomID(0x02) {
		t.Fatalf("rooms not sorted by (created_at, room_id): %+v", la.VLAN.Rooms)
	}
	// 租约按 (room_id, IPv4 数值) 升序：r1 10.42.0.10 (host)、10.42.0.150 (admin)、r2 10.43.0.10 (player)。
	wantLeases := []protocol.VLANLease{
		{NetworkID: netID(0x00), RoomID: vlanRoomID(0x01), OwnerType: protocol.OwnerTypeHost, IP: "10.42.0.10", Mode: protocol.VLANModeAuto, AssignedAt: 1800000530, UpdatedAt: 1800000530},
		{NetworkID: netID(0x00), RoomID: vlanRoomID(0x01), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xA1), IP: "10.42.0.150", Mode: protocol.VLANModeStatic, AssignedAt: 1800000510, UpdatedAt: 1800000520},
		{NetworkID: netID(0x00), RoomID: vlanRoomID(0x02), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xB1), IP: "10.43.0.10", Mode: protocol.VLANModeAuto, AssignedAt: 1800000500, UpdatedAt: 1800000500},
	}
	if !reflect.DeepEqual(la.VLAN.Leases, wantLeases) {
		t.Fatalf("leases canonical order mismatch:\n got %+v\nwant %+v", la.VLAN.Leases, wantLeases)
	}
	lb := stateNetwork(loaded, netID(0x10))
	if lb == nil || lb.VLAN != nil {
		t.Fatalf("netB VLAN should stay nil after roundtrip: %+v", lb)
	}
	if err := loaded.Validate(); err != nil {
		t.Fatalf("loaded state invalid: %v", err)
	}
}

func TestPersistedVLANEmptyOmitted(t *testing.T) {
	st, pn := stateWithVLANA(t)
	pn.VLAN = &PersistedVLAN{} // 空对象/空数组 + nil 租约
	path := filepath.Join(t.TempDir(), "state.json")
	if err := SaveServerState(path, st); err != nil {
		t.Fatalf("SaveServerState: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"vlan"`)) {
		t.Fatalf("empty VLAN state should be omitted on save:\n%s", data)
	}
	loaded, err := ParseServerState(data)
	if err != nil {
		t.Fatal(err)
	}
	if stateNetwork(loaded, netID(0x00)).VLAN != nil {
		t.Fatal("empty VLAN should reload as nil")
	}
}

func TestPersistedVLANValidationInvariants(t *testing.T) {
	clone := func() (*ServerState, *PersistedNetwork) {
		st, pn := stateWithVLANA(t)
		v := &PersistedVLAN{
			Rooms:  append([]protocol.VLANRoom(nil), pn.VLAN.Rooms...),
			Leases: append([]protocol.VLANLease(nil), pn.VLAN.Leases...),
		}
		pn.VLAN = v
		return st, pn
	}
	// 对照：基准状态合法。
	base, _ := clone()
	if err := base.Validate(); err != nil {
		t.Fatalf("base VLAN state invalid: %v", err)
	}
	// 基准中 leases 顺序：[0]=r2/player/10.43.0.10、[1]=r1/admin/10.42.0.150、[2]=r1/host/10.42.0.10。
	cases := []struct {
		name string
		mod  func(v *PersistedVLAN)
	}{
		{"too_many_rooms", func(v *PersistedVLAN) {
			for i := 0; i < 3; i++ {
				v.Rooms = append(v.Rooms, protocol.VLANRoom{
					RoomID: vlanRoomID(byte(0x10 + i)), NetworkID: netID(0x00), Name: fmt.Sprintf("额外房间%d", i),
					Subnet: fmt.Sprintf("10.%d.0.0/24", 50+i), PoolStart: fmt.Sprintf("10.%d.0.10", 50+i), PoolEnd: fmt.Sprintf("10.%d.0.99", 50+i),
					CreatedAt: 1800000600, UpdatedAt: 1800000600,
				})
			}
		}},
		{"duplicate_room_id", func(v *PersistedVLAN) { v.Rooms[0].RoomID = v.Rooms[1].RoomID }},
		{"duplicate_room_name", func(v *PersistedVLAN) { v.Rooms[0].Name = v.Rooms[1].Name }},
		{"overlapping_subnet", func(v *PersistedVLAN) {
			v.Rooms[0].Subnet, v.Rooms[0].PoolStart, v.Rooms[0].PoolEnd = "10.42.0.128/25", "10.42.0.130", "10.42.0.140"
		}},
		{"room_network_mismatch", func(v *PersistedVLAN) { v.Rooms[1].NetworkID = netID(0x10) }},
		{"room_zero_id", func(v *PersistedVLAN) { v.Rooms[1].RoomID = protocol.VLANRoomID{} }},
		{"room_public_subnet", func(v *PersistedVLAN) { v.Rooms[1].Subnet = "192.0.2.0/24" }},
		{"room_pool_outside_subnet", func(v *PersistedVLAN) { v.Rooms[1].PoolEnd = "10.43.0.99" }},
		{"room_bad_timestamps", func(v *PersistedVLAN) { v.Rooms[1].CreatedAt = 0 }},
		{"room_updated_before_created", func(v *PersistedVLAN) { v.Rooms[1].UpdatedAt = v.Rooms[1].CreatedAt - 1 }},
		{"lease_unknown_room", func(v *PersistedVLAN) { v.Leases[0].RoomID = vlanRoomID(0xEE) }},
		{"lease_network_mismatch", func(v *PersistedVLAN) { v.Leases[0].NetworkID = netID(0x10) }},
		{"lease_ip_static_in_pool", func(v *PersistedVLAN) { v.Leases[1].IP = "10.42.0.50" }},
		{"lease_ip_auto_outside_pool", func(v *PersistedVLAN) { v.Leases[0].IP = "10.43.0.150" }},
		{"lease_invalid_mode", func(v *PersistedVLAN) { v.Leases[0].Mode = "dhcp" }},
		{"lease_zero_assigned_at", func(v *PersistedVLAN) { v.Leases[0].AssignedAt = 0 }},
		{"lease_duplicate_ip_same_room", func(v *PersistedVLAN) {
			// 两个同房间租约同 IP（admin 改为 auto .10 与 host 冲突；不同参与者）。
			v.Leases[1].IP, v.Leases[1].Mode = "10.42.0.10", protocol.VLANModeAuto
		}},
		{"same_owner_two_rooms", func(v *PersistedVLAN) {
			v.Leases = append(v.Leases, protocol.VLANLease{
				NetworkID: netID(0x00), RoomID: vlanRoomID(0x02), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xA1),
				IP: "10.43.0.11", Mode: protocol.VLANModeAuto, AssignedAt: 1800000540, UpdatedAt: 1800000540,
			})
		}},
		{"same_owner_same_room", func(v *PersistedVLAN) {
			v.Leases = append(v.Leases, protocol.VLANLease{
				NetworkID: netID(0x00), RoomID: vlanRoomID(0x01), OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(0xA1),
				IP: "10.42.0.151", Mode: protocol.VLANModeStatic, AssignedAt: 1800000540, UpdatedAt: 1800000540,
			})
		}},
		{"guest_cannot_hold_lease", func(v *PersistedVLAN) {
			v.Leases[1].OwnerID = memberID(0xC1) // C1 是访客
		}},
		{"unknown_member_lease", func(v *PersistedVLAN) { v.Leases[1].OwnerID = memberID(0x7F) }},
		{"host_lease_nonzero_owner", func(v *PersistedVLAN) { v.Leases[2].OwnerID = memberID(0xA1) }},
		{"member_lease_zero_owner", func(v *PersistedVLAN) { v.Leases[1].OwnerID = protocol.MemberID{} }},
		{"host_lease_bad_owner_type", func(v *PersistedVLAN) { v.Leases[2].OwnerType = "router" }},
	}
	for _, tc := range cases {
		st, pn := clone()
		tc.mod(pn.VLAN)
		err := st.Validate()
		if err == nil {
			t.Errorf("%s: expected validation error", tc.name)
			continue
		}
		if !errors.Is(err, ErrInvalidState) {
			t.Errorf("%s: err = %v, want ErrInvalidState", tc.name, err)
		}
		// 错误文本不得包含完整成员指纹/密钥等敏感字段（这里只含状态元数据）。
	}
}

func TestPersistedVLANGuestRoleChangeInvalid(t *testing.T) {
	// 访客当前持有租约（例如角色被降级但服务端忘记清理）→ 状态拒绝加载，防止违规租约被恢复。
	st, pn := stateWithVLANA(t)
	for i := range pn.Members {
		if pn.Members[i].MemberID == memberID(0xB1) {
			pn.Members[i].Role = protocol.RoleGuest
		}
	}
	// 让 player 的隧道状态仍与“访客”角色一致，否则会先触发隧道标记校验；直接清空隧道相关数据。
	pn.Tunnels = []protocol.Tunnel{}
	pn.Invites = []PersistedInviteRecord{}
	if err := st.Validate(); !errors.Is(err, ErrInvalidState) || !strings.Contains(err.Error(), "vlan") {
		t.Fatalf("guest holding lease should be rejected by VLAN validation, got %v", err)
	}
}

func TestPersistedVLANGllobalSingleRoomAcrossNetworks(t *testing.T) {
	st, pna := stateWithVLANA(t)
	// netB（id 0x10，无成员）：添加一个房间与房主租约（owner_id 全零）。房主是全局唯一主体：
	// 与 netA 的房主租约同时存在 → 违反全局单房间约束。
	pnb := stateNetwork(st, netID(0x10))
	if pnb == nil {
		t.Fatal("fixture missing netB")
	}
	pnb.VLAN = &PersistedVLAN{
		Rooms: []protocol.VLANRoom{{
			RoomID: vlanRoomID(0x21), NetworkID: netID(0x10), Name: "另一网络房间",
			Subnet: "10.44.0.0/24", PoolStart: "10.44.0.10", PoolEnd: "10.44.0.99",
			CreatedAt: 1800000300, UpdatedAt: 1800000300,
		}},
		Leases: []protocol.VLANLease{{
			NetworkID: netID(0x10), RoomID: vlanRoomID(0x21), OwnerType: protocol.OwnerTypeHost,
			IP: "10.44.0.10", Mode: protocol.VLANModeAuto, AssignedAt: 1800000600, UpdatedAt: 1800000600,
		}},
	}
	_ = pna
	err := st.Validate()
	if !errors.Is(err, ErrInvalidState) || !strings.Contains(err.Error(), "global single-room") {
		t.Fatalf("host holding leases in two networks should be rejected by global single-room rule, got %v", err)
	}
	// 去掉 netA 的房主租约后合法（同一成员身份不可能跨网络出现，因为成员记录归属网络；房主是唯一跨网络身份）。
	v := pna.VLAN
	kept := v.Leases[:0]
	for _, l := range v.Leases {
		if l.OwnerType != protocol.OwnerTypeHost {
			kept = append(kept, l)
		}
	}
	v.Leases = kept
	if err := st.Validate(); err != nil {
		t.Fatalf("state with host lease in only one network should be valid: %v", err)
	}
}

func TestPersistedVLANLeaseLimitPerRoom(t *testing.T) {
	members := make([]PersistedMember, 0, 65)
	for i := 1; i <= 65; i++ {
		b := byte(i)
		members = append(members, PersistedMember{
			MemberID: memberID(b), Role: protocol.RolePlayer, DevicePublicKey: pubKey(b), FingerprintHash: fpHash(b),
			DeviceName: fmt.Sprintf("Player%02d", i), JoinedAt: 1800000000 + int64(i), LastSeenAt: 1800000000 + int64(i),
		})
	}
	room := protocol.VLANRoom{
		RoomID: vlanRoomID(0x31), NetworkID: netID(0x00), Name: "大房间",
		Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.99", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.200",
		CreatedAt: 1800000300, UpdatedAt: 1800000300,
	}
	leases := make([]protocol.VLANLease, 0, 65)
	for i := 1; i <= 65; i++ {
		leases = append(leases, protocol.VLANLease{
			NetworkID: netID(0x00), RoomID: room.RoomID, OwnerType: protocol.OwnerTypeMember, OwnerID: memberID(byte(i)),
			IP: fmt.Sprintf("10.42.0.%d", 9+i), Mode: protocol.VLANModeAuto, AssignedAt: 1800000100, UpdatedAt: 1800000100,
		})
	}
	st := &ServerState{Version: StateVersion, Networks: []PersistedNetwork{{
		NetworkID: netID(0x00), Name: "大房间网络", Revision: 1, HostProfile: PersistedHostProfile{DeviceName: "HostPC"},
		Members: members, Tunnels: []protocol.Tunnel{}, Invites: []PersistedInviteRecord{}, BannedFingerprints: []PersistedBannedFingerprint{},
		CreatedAt: 1800000000, UpdatedAt: 1800000200,
		VLAN: &PersistedVLAN{Rooms: []protocol.VLANRoom{room}, Leases: append([]protocol.VLANLease(nil), leases[:64]...)},
	}}}
	if err := st.Validate(); err != nil {
		t.Fatalf("64 leases in a room should be valid: %v", err)
	}
	st.Networks[0].VLAN.Leases = append(st.Networks[0].VLAN.Leases, leases[64])
	if err := st.Validate(); !errors.Is(err, ErrInvalidState) || !strings.Contains(err.Error(), "too many leases") {
		t.Fatalf("65 leases in a room should be rejected by VLAN lease limit, got %v", err)
	}
}

func TestPersistedVLANDoesNotLeakRuntimeFields(t *testing.T) {
	st, pn := stateWithVLANA(t)
	// 通过 JSON 行列确认持久化租约不包含在线/载荷/密钥等运行时或敏感字段。
	raw, err := json.Marshal(pn.VLAN)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"online", "payload", "nonce", "invite_key", "device_public_key", "fingerprint_hash", "signature", "seed"} {
		if strings.Contains(string(raw), `"`+forbidden+`"`) {
			t.Errorf("persisted VLAN JSON contains forbidden field %q: %s", forbidden, raw)
		}
	}
	if err := st.Validate(); err != nil {
		t.Fatalf("valid state with VLAN invalid: %v", err)
	}
}
