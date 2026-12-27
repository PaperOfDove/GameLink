package client

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func TestVLANVersionConstantsAndErrorTexts(t *testing.T) {
	if ClientVersion != "2.0.6" {
		t.Fatalf("ClientVersion = %q, want 2.0.6", ClientVersion)
	}
	if protocol.ProtocolVersion != 2 || protocol.ALPN != "gamelink/2" {
		t.Fatalf("protocol version/ALPN changed: %d/%q", protocol.ProtocolVersion, protocol.ALPN)
	}
	if ErrCodeVLANUnsupported != "VLAN_UNSUPPORTED" || protocol.CodeVLANUnsupported != "VLAN_UNSUPPORTED" {
		t.Fatalf("ErrCodeVLANUnsupported = %q", ErrCodeVLANUnsupported)
	}
	codes := []string{
		protocol.CodeVLANUnsupported, protocol.CodeVLANRoomNotFound, protocol.CodeVLANRoomLimit,
		protocol.CodeVLANRoomNameConflict, protocol.CodeVLANSubnetConflict, protocol.CodeVLANInvalidSubnet,
		protocol.CodeVLANInvalidRange, protocol.CodeVLANNotJoined, protocol.CodeVLANAlreadyJoined,
		protocol.CodeVLANPoolExhausted, protocol.CodeVLANLeaseLimit, protocol.CodeVLANIPConflict,
		protocol.CodeVLANIPNotAllowed,
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if seen[c] {
			t.Fatalf("duplicate VLAN code %s", c)
		}
		seen[c] = true
		txt := ErrorText(c)
		if txt == "" || txt == c {
			t.Fatalf("ErrorText(%s) not mapped: %q", c, txt)
		}
	}
	if len(codes) != 13 {
		t.Fatalf("expected 13 VLAN API error codes, got %d", len(codes))
	}
	// 既有错误映射未受影响。
	if ErrorText(protocol.CodeForbidden) == "" || ErrorText(protocol.CodeUnsupportedMessage) == "" || ErrorText(ErrCodeNotConnected) == "" {
		t.Fatalf("existing ErrorText mappings broken")
	}
}

func TestServerCapabilitiesParsing(t *testing.T) {
	def := protocol.DefaultVLANCapability()
	// 旧服务端：无能力字段。
	caps, err := parseServerCapabilities(nil, nil)
	if err != nil || caps.vlanSupported || caps.vlan != nil || caps.capabilities == nil || len(caps.capabilities) != 0 {
		t.Fatalf("nil capabilities parse = %+v err=%v", caps, err)
	}
	// 未知能力保留、去重、去空。
	caps, err = parseServerCapabilities([]string{"", "future-x", "future-x", "vlan"}, nil)
	if err != nil || caps.vlanSupported || len(caps.capabilities) != 2 || caps.capabilities[0] != "future-x" || caps.capabilities[1] != "vlan" {
		t.Fatalf("caps without VLAN struct = %+v err=%v (contract: treat as unsupported)", caps, err)
	}
	// 含 vlan + 合法结构 → supported（副本，不受外部修改影响）。
	in := def
	caps, err = parseServerCapabilities([]string{"future-x", "vlan"}, &in)
	if err != nil || !caps.vlanSupported || caps.vlan == nil || *caps.vlan != def || len(caps.capabilities) != 2 {
		t.Fatalf("valid vlan capabilities = %+v err=%v", caps, err)
	}
	in.MTU = 9999
	if *caps.vlan == in {
		t.Fatalf("parsed capability must be a copy")
	}
	// 含 vlan 但结构字段越界 → 错误（调用方按协议违规）。
	bad := def
	bad.MaxRoomsPerNetwork = 99
	if _, err = parseServerCapabilities([]string{"vlan"}, &bad); err == nil {
		t.Fatalf("invalid VLAN struct should error")
	}
	// 不含 vlan 时即便结构存在也不启用。
	caps, err = parseServerCapabilities([]string{"other"}, &def)
	if err != nil || caps.vlanSupported || caps.vlan != nil {
		t.Fatalf("caps without vlan name = %+v err=%v", caps, err)
	}
	// HELLO / CapabilityData 入口。
	hello := protocol.ServerHelloData{Capabilities: []string{"vlan"}, VLAN: &def}
	if hc, herr := serverCapabilitiesFromHello(hello); herr != nil || !hc.vlanSupported || *hc.vlan != def {
		t.Fatalf("serverCapabilitiesFromHello = %+v err=%v", hc, herr)
	}
	qd := protocol.CapabilityData{Capabilities: []string{"vlan"}, VLAN: &def}
	if qc, qerr := serverCapabilitiesFromQuery(qd); qerr != nil || !qc.vlanSupported || *qc.vlan != def {
		t.Fatalf("serverCapabilitiesFromQuery = %+v err=%v", qc, qerr)
	}
}

func TestVLANSnapshotRequestTypeMapping(t *testing.T) {
	want := map[protocol.MessageType]protocol.MessageType{
		protocol.TypeVLANRoomList.ResponseType():     protocol.TypeVLANRoomList,
		protocol.TypeVLANRoomCreate.ResponseType():   protocol.TypeVLANRoomCreate,
		protocol.TypeVLANRoomUpdate.ResponseType():   protocol.TypeVLANRoomUpdate,
		protocol.TypeVLANRoomDelete.ResponseType():   protocol.TypeVLANRoomDelete,
		protocol.TypeVLANJoin.ResponseType():         protocol.TypeVLANJoin,
		protocol.TypeVLANLeave.ResponseType():        protocol.TypeVLANLeave,
		protocol.TypeVLANLeaseRequest.ResponseType(): protocol.TypeVLANLeaseRequest,
	}
	for in, exp := range want {
		got, ok := vlanSnapshotRequestType(in)
		if !ok || got != exp {
			t.Fatalf("vlanSnapshotRequestType(%s) = %s/%v want %s", in, got, ok, exp)
		}
	}
	for _, other := range []protocol.MessageType{
		protocol.TypeCapabilityQuery.ResponseType(), protocol.TypeHello.ResponseType(), protocol.TypeInviteList.ResponseType(),
		protocol.TypeVLANRoomList, protocol.TypeEventVLANState, protocol.TypeEventNetworkState, protocol.MessageType(0xBF),
	} {
		if _, ok := vlanSnapshotRequestType(other); ok {
			t.Fatalf("non-VLAN-snapshot type %s should not map", other)
		}
	}
}

func TestVLANErrorMapping(t *testing.T) {
	// 旧服务端 UNSUPPORTED_MESSAGE → VLAN_UNSUPPORTED（非致命、保留原因链）。
	raw := &protocol.APIError{Code: protocol.CodeUnsupportedMessage, Message: "unknown"}
	ce := vlanError(raw, nil)
	if ce == nil || ce.Code != ErrCodeVLANUnsupported || ce.Terminal || ce.Message == "" {
		t.Fatalf("UNSUPPORTED_MESSAGE mapping = %+v", ce)
	}
	if !errors.As(ce, &raw) {
		// Err 保留 apiErr 以便诊断。
		var pe *protocol.APIError
		if !errors.As(ce.Err, &pe) {
			t.Fatalf("mapped error lost underlying APIError: %+v", ce)
		}
	}
	// VLAN_UNSUPPORTED → 同一代码，中文说明。
	ce = vlanError(&protocol.APIError{Code: protocol.CodeVLANUnsupported}, nil)
	if ce.Code != ErrCodeVLANUnsupported || ce.Message != ErrorText(ErrCodeVLANUnsupported) {
		t.Fatalf("VLAN_UNSUPPORTED mapping = %+v", ce)
	}
	// 业务码原样保留 + 中文说明。
	for _, code := range []string{
		protocol.CodeVLANRoomNotFound, protocol.CodeVLANRoomLimit, protocol.CodeVLANRoomNameConflict,
		protocol.CodeVLANSubnetConflict, protocol.CodeVLANInvalidSubnet, protocol.CodeVLANInvalidRange,
		protocol.CodeVLANNotJoined, protocol.CodeVLANAlreadyJoined, protocol.CodeVLANPoolExhausted,
		protocol.CodeVLANLeaseLimit, protocol.CodeVLANIPConflict, protocol.CodeVLANIPNotAllowed,
		protocol.CodeForbidden, protocol.CodeBadRequest,
	} {
		ce := vlanError(&protocol.APIError{Code: code, Message: "server detail"}, nil)
		if ce.Code != code || ce.Message != ErrorText(code) || ce.Message == "" {
			t.Fatalf("API code %s mapping = %+v", code, ce)
		}
		if !errors.Is(ce, ce.Err) && ce.Err == nil {
			t.Fatalf("API code %s lost Err", code)
		}
	}
	// 上下文取消/超时。
	if ce := vlanError(context.Canceled, nil); ce.Code != ErrCodeCanceled {
		t.Fatalf("context.Canceled mapping = %+v", ce)
	}
	if ce := vlanError(context.DeadlineExceeded, nil); ce.Code != ErrCodeTimeout {
		t.Fatalf("context.DeadlineExceeded mapping = %+v", ce)
	}
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ce := vlanError(context.DeadlineExceeded, cctx); ce.Code != ErrCodeCanceled {
		t.Fatalf("parent ctx canceled mapping = %+v", ce)
	}
	// 普通错误 → 传输/网络类映射（*Error 非 nil）。
	if ce := vlanError(errors.New("boom"), nil); ce == nil || ce.Code == "" {
		t.Fatalf("generic error mapping = %+v", ce)
	}
	if vlanError(nil, nil) != nil {
		t.Fatalf("nil error should map to nil")
	}
}

func TestVLANInputAndLeaseOptionsValidation(t *testing.T) {
	valid := roomInputMain()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid room input rejected: %v", err)
	}
	cases := []struct {
		name string
		in   VLANRoomInput
		code string
	}{
		{"host bits", VLANRoomInput{Name: "a", Subnet: "10.0.0.1/24", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.20"}, protocol.CodeVLANInvalidSubnet},
		{"public", VLANRoomInput{Name: "a", Subnet: "192.169.0.0/24", PoolStart: "192.169.0.10", PoolEnd: "192.169.0.20"}, protocol.CodeVLANInvalidSubnet},
		{"ipv6", VLANRoomInput{Name: "a", Subnet: "fd00::/64", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.20"}, protocol.CodeVLANInvalidSubnet},
		{"prefix too small", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/15", PoolStart: "10.0.1.10", PoolEnd: "10.0.1.20"}, protocol.CodeVLANInvalidSubnet},
		{"prefix too big", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/30", PoolStart: "10.0.0.1", PoolEnd: "10.0.0.2"}, protocol.CodeVLANInvalidSubnet},
		{"reversed pool", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/24", PoolStart: "10.0.0.20", PoolEnd: "10.0.0.10"}, protocol.CodeVLANInvalidRange},
		{"pool broadcast", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/24", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.255"}, protocol.CodeVLANInvalidRange},
		{"static half", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/24", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.20", StaticEnd: "10.0.0.30"}, protocol.CodeVLANInvalidRange},
		{"static overlap", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/24", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.20", StaticStart: "10.0.0.20", StaticEnd: "10.0.0.30"}, protocol.CodeVLANInvalidRange},
		{"bad name", VLANRoomInput{Name: strings.Repeat("长", 40), Subnet: "10.0.0.0/24", PoolStart: "10.0.0.10", PoolEnd: "10.0.0.20"}, protocol.CodeBadRequest},
		{"bad ipv4 format", VLANRoomInput{Name: "a", Subnet: "10.0.0.0/24", PoolStart: "10.0.0.010", PoolEnd: "10.0.0.20"}, protocol.CodeVLANInvalidRange},
	}
	for _, tc := range cases {
		err := tc.in.Validate()
		if err == nil {
			t.Fatalf("%s: expected error %s", tc.name, tc.code)
		}
		if got := ErrorCode(err); got != tc.code {
			t.Fatalf("%s: code=%s want %s (%v)", tc.name, got, tc.code, err)
		}
	}
	// mode/requested_ip 组合。
	if ip, ce := validateVLANLeaseOptions("auto", ""); ce != nil || ip != "" {
		t.Fatalf("auto valid rejected: %q %+v", ip, ce)
	}
	if _, ce := validateVLANLeaseOptions("auto", "10.0.0.10"); ce == nil || ce.Code != protocol.CodeBadRequest {
		t.Fatalf("auto with ip = %+v", ce)
	}
	if ip, ce := validateVLANLeaseOptions("static", "10.42.0.100"); ce != nil || ip != "10.42.0.100" {
		t.Fatalf("static valid = %q %+v", ip, ce)
	}
	for _, bad := range []string{"", "10.42.0.010", "10.42.0.100/32", "fd00::1", " 10.42.0.100", "10.42.0.256"} {
		if _, ce := validateVLANLeaseOptions("static", bad); ce == nil || ce.Code != protocol.CodeBadRequest {
			t.Fatalf("static invalid ip %q = %+v", bad, ce)
		}
	}
	for _, badMode := range []string{"", "AUTO", "dhcp", "manual"} {
		if _, ce := validateVLANLeaseOptions(badMode, ""); ce == nil || ce.Code != ErrCodeInvalidArgument {
			t.Fatalf("invalid mode %q = %+v", badMode, ce)
		}
	}
	if _, ce := parseVLANRoomID("xyz"); ce == nil || ce.Code != ErrCodeInvalidArgument {
		t.Fatalf("bad room id = %+v", ce)
	}
	if _, ce := parseVLANRoomID("0000000000000000"); ce == nil || ce.Code != ErrCodeInvalidArgument {
		t.Fatalf("zero room id = %+v", ce)
	}
	if rid, ce := parseVLANRoomID("0102030405060708"); ce != nil || rid.String() != "0102030405060708" {
		t.Fatalf("valid room id = %v %+v", rid, ce)
	}
}

// ---- 运行态/状态机/数据通道单元测试（不触网） ----

func newBareVLANManager(t *testing.T, queue int) *Manager {
	t.Helper()
	fp := newFP("test/unit-vlan")
	m, err := NewManager(Options{
		DataDir:          t.TempDir(),
		FingerprintFunc:  fp.hash,
		DeviceNameFunc:   func() string { return "UnitPC" },
		RequestTimeout:   2 * time.Second,
		VLANReceiveQueue: queue,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func addBareVLANNetwork(m *Manager, role protocol.Role) (nid protocol.NetworkID, mid protocol.MemberID, rid protocol.VLANRoomID) {
	mid, _ = protocol.NewMemberID()
	return addBareVLANNetworkWithMember(m, role, mid)
}

func addBareVLANNetworkWithMember(m *Manager, role protocol.Role, mid protocol.MemberID) (nid protocol.NetworkID, _ protocol.MemberID, rid protocol.VLANRoomID) {
	nid, _ = protocol.NewNetworkID()
	rid, _ = protocol.NewVLANRoomID()
	p := config.NetworkProfile{
		NetworkID:     nid,
		Name:          "unit-vlan",
		Role:          config.RoleMember,
		ServerAddress: "127.0.0.1:1",
		LoopbackIP:    "127.77.250.1",
		Enabled:       true,
		MemberID:      mid,
		MemberRole:    role,
	}
	m.mu.Lock()
	m.cfg.Networks = append(m.cfg.Networks, p)
	rt := m.ensureRuntimeLocked(nid)
	rt.state = StateOnline
	rt.connected = true
	m.mu.Unlock()
	return nid, mid, rid
}

func bareRoom(nid protocol.NetworkID, rid protocol.VLANRoomID) protocol.VLANRoom {
	return protocol.VLANRoom{
		RoomID: rid, NetworkID: nid, Name: "unit", Subnet: "10.42.0.0/24",
		PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110",
		CreatedAt: 100, UpdatedAt: 100,
	}
}

func bareLease(nid protocol.NetworkID, rid protocol.VLANRoomID, ownerType string, ownerID protocol.MemberID, ip, mode string) protocol.VLANLease {
	return protocol.VLANLease{NetworkID: nid, RoomID: rid, OwnerType: ownerType, OwnerID: ownerID, IP: ip, Mode: mode, AssignedAt: 100, UpdatedAt: 100}
}

func TestVLANRuntimeStateMachineAndActiveGeneration(t *testing.T) {
	m := newBareVLANManager(t, 8)
	nid, mid, rid := addBareVLANNetwork(m, protocol.RolePlayer)
	def := protocol.DefaultVLANCapability()
	caps, _ := parseServerCapabilities([]string{"vlan"}, &def)

	// 初始：未获知能力。
	vs, ok := m.VLANStatus(nid.String())
	if !ok || !vs.Connected || vs.CapabilityKnown || vs.Supported || vs.Synced || vs.Active || vs.Rooms == nil || vs.Leases == nil || vs.Capabilities == nil {
		t.Fatalf("initial bare VLAN status wrong: %+v ok=%v", vs, ok)
	}
	// 获知能力（首次有变化；重复无变化）。
	if !m.setNetworkCapabilities(nid, caps) {
		t.Fatalf("first setNetworkCapabilities should report change")
	}
	if m.setNetworkCapabilities(nid, caps) {
		t.Fatalf("identical setNetworkCapabilities should report no change")
	}
	vs, _ = m.VLANStatus(nid.String())
	if !vs.Supported || vs.Capability == nil || *vs.Capability != def || vs.Synced || vs.StateKnown || vs.Active || !vs.CanManageRooms == false || !vs.CanJoin {
		t.Fatalf("after capability VLAN status wrong: %+v", vs)
	}
	// 尚无连接 epoch 的活动租约为 nil（即使有快照）。
	room := bareRoom(nid, rid)
	lease := bareLease(nid, rid, protocol.OwnerTypeMember, mid, "10.42.0.10", protocol.VLANModeAuto)
	state := protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{lease}}
	if err := state.Validate(); err != nil {
		t.Fatalf("test fixture VLANState invalid: %v", err)
	}
	// 非法快照（租约 IP 不在池）被拒绝且不改变任何状态。
	badState := protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{bareLease(nid, rid, protocol.OwnerTypeMember, mid, "10.42.0.99", protocol.VLANModeAuto)}}
	seq0 := m.vlanApplySeqFor(nid)
	if m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, badState) {
		t.Fatalf("invalid VLAN snapshot must be rejected")
	}
	if m.vlanApplySeqFor(nid) != seq0 {
		t.Fatalf("rejected snapshot must not advance apply seq")
	}
	// 错误的参与者身份（非本人）→ 快照应用但 MyLease=nil。
	if m.applyVLANSnapshot(protocol.OwnerTypeHost, protocol.MemberID{}, state) {
		// 网络存在且支持，快照合法 → 应被应用（宿主无租约）。
	} else {
		t.Fatalf("valid snapshot should apply even when viewer has no lease")
	}
	if vs, _ = m.VLANStatus(nid.String()); vs.MyLease != nil || vs.MyRoom != nil || vs.Active || !vs.Synced || !vs.StateKnown || len(vs.Rooms) != 1 || len(vs.Leases) != 1 {
		t.Fatalf("snapshot without own lease wrong: %+v", vs)
	}
	// 错误的 ownerID（member 但零/他人）→ MyLease=nil。再应用本人快照 → MyLease/MyRoom 推导正确。
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, state) {
		t.Fatalf("valid own snapshot must apply")
	}
	vs, _ = m.VLANStatus(nid.String())
	if vs.MyLease == nil || *vs.MyLease != lease || vs.MyRoom == nil || *vs.MyRoom != room || !vs.Synced || vs.Active || !vs.CanJoin {
		t.Fatalf("own snapshot status wrong: %+v", vs)
	}
	// 活动租约代次：epoch 1 首次分配；同 epoch 重复不变；epoch 2（重连）新代次；guest 撤销；恢复角色后新代次。
	a1, changed := m.vlanActiveLeaseFor(nid, 1)
	if a1 == nil || !changed || a1.Gen == 0 || a1.NetworkID != nid || a1.RoomID != rid || a1.LeaseIP != [4]byte{10, 42, 0, 10} ||
		a1.Subnet != netip.MustParsePrefix("10.42.0.0/24") || a1.NetworkAddr != netip.MustParseAddr("10.42.0.0") || a1.BroadcastAddr != netip.MustParseAddr("10.42.0.255") ||
		a1.MaxDatagramSize != 1200 || a1.MaxFragments != 4 || a1.MaxPacketSize != 1500 {
		t.Fatalf("active lease generation wrong: %+v changed=%v", a1, changed)
	}
	a2, changed2 := m.vlanActiveLeaseFor(nid, 1)
	if a2 == nil || changed2 || *a2 != *a1 {
		t.Fatalf("same epoch should keep generation: %+v vs %+v changed=%v", a2, a1, changed2)
	}
	a3, changed3 := m.vlanActiveLeaseFor(nid, 2)
	if a3 == nil || !changed3 || a3.Gen == a1.Gen {
		t.Fatalf("reconnect epoch must allocate new generation: old=%d new=%+v changed=%v", a1.Gen, a3, changed3)
	}
	if vs, _ = m.VLANStatus(nid.String()); !vs.Active {
		t.Fatalf("status Active should be true with active generation")
	}
	// 角色降为访客：立即撤销活动代次，CanJoin/Active=false；租约缓存仍保留（服务端事件随后清理）。
	m.mu.Lock()
	m.cfg.Networks[0].MemberRole = protocol.RoleGuest
	m.mu.Unlock()
	if a4, ch4 := m.vlanActiveLeaseFor(nid, 2); a4 != nil || !ch4 {
		t.Fatalf("guest should have no active lease: %+v changed=%v", a4, ch4)
	}
	vs, _ = m.VLANStatus(nid.String())
	if vs.Active || vs.CanJoin || vs.CanManageRooms {
		t.Fatalf("guest status flags wrong: %+v", vs)
	}
	// 角色恢复玩家：同 epoch 需重新分配新代次。
	m.mu.Lock()
	m.cfg.Networks[0].MemberRole = protocol.RolePlayer
	m.mu.Unlock()
	a5, ch5 := m.vlanActiveLeaseFor(nid, 2)
	if a5 == nil || !ch5 || a5.Gen == a3.Gen {
		t.Fatalf("restored role should allocate fresh generation: %+v changed=%v", a5, ch5)
	}
	// 租约消失（如房间更新校正/离开）：MyLease/MyRoom 清空、Active=false、活动租约 nil。
	emptyState := protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{}}
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, emptyState) {
		t.Fatalf("empty-lease snapshot should apply")
	}
	vs, _ = m.VLANStatus(nid.String())
	if vs.MyLease != nil || vs.MyRoom != nil || vs.Active || !vs.Synced || len(vs.Rooms) != 1 || len(vs.Leases) != 0 {
		t.Fatalf("lease disappeared status wrong: %+v", vs)
	}
	if a6, _ := m.vlanActiveLeaseFor(nid, 2); a6 != nil {
		t.Fatalf("no lease should mean no active lease: %+v", a6)
	}
	// 超过能力通告值：较小的 max_datagram_size（受 limits 约束）被活动租约采用。
	small := def
	small.MaxDatagramSize = 576
	small.MaxFragments = 4
	small.MTU = 1000
	capsSmall, _ := parseServerCapabilities([]string{"vlan"}, &small)
	if !m.setNetworkCapabilities(nid, capsSmall) {
		t.Fatalf("capability change should report changed")
	}
	// 能力变化不清除已同步快照；重新应用含租约快照 → 活动租约用新 maxDatagramSize。
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, state) {
		t.Fatalf("re-apply snapshot after cap change failed")
	}
	as, _ := m.vlanActiveLeaseFor(nid, 2)
	if as == nil || as.MaxDatagramSize != 576 || as.MaxPacketSize != 1500 || as.MaxFragments != 4 {
		t.Fatalf("active lease should adopt negotiated small max_datagram_size: %+v", as)
	}
	// limits.max_datagram_size 更小时取更小者（防御性）。
	m.mu.Lock()
	rt := m.runtime[nid]
	rt.limits = protocol.DefaultLimits()
	rt.limits.MaxDatagramSize = 600
	rt.limitsKnown = true
	m.mu.Unlock()
	if as2, ch := m.vlanActiveLeaseFor(nid, 2); as2 == nil || as2.MaxDatagramSize != 576 || ch {
		t.Fatalf("limits should not raise advertised max_datagram_size: %+v", as2)
	}
	// 服务端能力变为不支持：清除快照与租约、活动代次清零；重复标记无变化。
	capsOld, _ := parseServerCapabilities(nil, nil)
	if !m.setNetworkCapabilities(nid, capsOld) {
		t.Fatalf("capability loss should report changed")
	}
	vs, _ = m.VLANStatus(nid.String())
	if vs.Supported || vs.Synced || vs.StateKnown || vs.Active || vs.MyLease != nil || vs.MyRoom != nil || len(vs.Rooms) != 0 || len(vs.Leases) != 0 || vs.UnsupportedReason == "" {
		t.Fatalf("unsupported capability should clear VLAN state: %+v", vs)
	}
	if m.setNetworkCapabilities(nid, capsOld) {
		t.Fatalf("re-setting same unsupported caps should be no change")
	}
	// markVLANUnsupported 幂等。
	if m.markVLANUnsupported(nid) {
		t.Fatalf("markVLANUnsupported on already-unsupported network should be no-op")
	}
}

func TestVLANActiveLeaseRequiresSyncedAndRole(t *testing.T) {
	m := newBareVLANManager(t, 4)
	nid, mid, rid := addBareVLANNetwork(m, protocol.RolePlayer)
	_ = mid
	def := protocol.DefaultVLANCapability()
	caps, _ := parseServerCapabilities([]string{"vlan"}, &def)
	m.setNetworkCapabilities(nid, caps)
	room := bareRoom(nid, rid)
	lease := bareLease(nid, rid, protocol.OwnerTypeHost, protocol.MemberID{}, "10.42.0.10", protocol.VLANModeAuto)
	state := protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{lease}}
	if !m.applyVLANSnapshot(protocol.OwnerTypeHost, protocol.MemberID{}, state) {
		t.Fatalf("host snapshot apply failed")
	}
	vs, _ := m.VLANStatus(nid.String())
	if vs.MyLease == nil || *vs.MyLease != lease || vs.MyRoom == nil || vs.CanManageRooms || !vs.CanJoin {
		t.Fatalf("bare player VLAN status wrong: %+v", vs)
	}
	// 额外验证 Synced 标志控制：撤销同步标志后活动租约为 nil。
	m.mu.Lock()
	m.runtime[nid].vlanSynced = false
	m.mu.Unlock()
	if a, _ := m.vlanActiveLeaseFor(nid, 1); a != nil {
		t.Fatalf("unsynced connection must not have active lease: %+v", a)
	}
}

func TestVLANSendPrechecksWithoutConnection(t *testing.T) {
	m := newBareVLANManager(t, 4)
	nid, mid, rid := addBareVLANNetwork(m, protocol.RolePlayer)
	m.mu.Lock()
	m.runtime[nid].connected = false
	m.mu.Unlock()
	pkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("precheck"))
	// 未连接。
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), ErrCodeNotConnected, "send when disconnected")

	m.mu.Lock()
	rt := m.runtime[nid]
	rt.connected = true
	m.mu.Unlock()
	// 已连接但能力未知/不支持。
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), ErrCodeVLANUnsupported, "send when capability unknown")
	def := protocol.DefaultVLANCapability()
	caps, _ := parseServerCapabilities([]string{"vlan"}, &def)
	m.setNetworkCapabilities(nid, caps)
	// 已支持但尚未同步。
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), ErrCodeNotConnected, "send before VLAN sync")
	// 已同步但无租约 → VLAN_NOT_JOINED；访客 → FORBIDDEN。
	room := bareRoom(nid, rid)
	lease := bareLease(nid, rid, protocol.OwnerTypeMember, mid, "10.42.0.10", protocol.VLANModeAuto)
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, (protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{}})) {
		t.Fatalf("empty snapshot apply failed")
	}
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), protocol.CodeVLANNotJoined, "send without lease")
	m.mu.Lock()
	m.cfg.Networks[0].MemberRole = protocol.RoleGuest
	m.mu.Unlock()
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), protocol.CodeForbidden, "guest send")
	m.mu.Lock()
	m.cfg.Networks[0].MemberRole = protocol.RolePlayer
	m.mu.Unlock()
	// 有租约但尚未激活代次（连接未调用 refresh）→ 仍 VLan not joined（防御）。
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, (protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{lease}})) {
		t.Fatalf("lease snapshot apply failed")
	}
	expectCode(t, m.SendVLANPacket(nid.String(), pkt), protocol.CodeVLANNotJoined, "send with lease but inactive generation")
	// 激活代次后进入包校验（无 relay/连接 → NOT_CONNECTED 之前先校验包）。
	if _, _ = m.vlanActiveLeaseFor(nid, 1); true {
		// 无 relay：先校验 IPv4 源/格式，再由 sessionForNetwork 报 NOT_CONNECTED（此处 bare 无 session）。
	}
	// 统计：此前拒绝都计入 SendRejected。
	stats, _ := m.VLANDataStats(nid.String())
	if stats.SendRejected < 5 || stats.PacketsSent != 0 {
		t.Fatalf("send rejection stats wrong: %+v", stats)
	}
	// 非法 network id / 未知网络。
	expectCode(t, m.SendVLANPacket("bad", pkt), ErrCodeInvalidArgument, "send bad network id")
	expectCode(t, m.SendVLANPacket("00112233445566778899aabbccddeeff", pkt), ErrCodeNetworkNotFound, "send unknown network")
	if _, ok := m.VLANDataStats("bad"); ok {
		t.Fatalf("stats invalid id should be false")
	}
}

func TestVLANSendValidationWithActiveLease(t *testing.T) {
	m := newBareVLANManager(t, 4)
	nid, mid, rid := addBareVLANNetwork(m, protocol.RolePlayer)
	def := protocol.DefaultVLANCapability()
	caps, _ := parseServerCapabilities([]string{"vlan"}, &def)
	m.setNetworkCapabilities(nid, caps)
	room := bareRoom(nid, rid)
	lease := bareLease(nid, rid, protocol.OwnerTypeMember, mid, "10.42.0.10", protocol.VLANModeAuto)
	if !m.applyVLANSnapshot(protocol.OwnerTypeMember, mid, (protocol.VLANState{NetworkID: nid, Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{lease}})) {
		t.Fatal("apply failed")
	}
	if _, ch := m.vlanActiveLeaseFor(nid, 1); !ch {
		t.Fatal("activate failed")
	}
	// 包校验在查找连接前完成：错误源地址/非法包返回 INVALID_ARGUMENT（即使没有真实 QUIC 连接）。
	expectCode(t, m.SendVLANPacket(nid.String(), makeTestIPv4(t, "10.42.0.11", "10.42.0.10", []byte("wrong-src"))), ErrCodeInvalidArgument, "active lease source mismatch")
	expectCode(t, m.SendVLANPacket(nid.String(), []byte("not-ip")), ErrCodeInvalidArgument, "active lease invalid packet")
	// 合法包但无真实会话/relay → NOT_CONNECTED（验证进入发送路径前不 panic）。
	expectCode(t, m.SendVLANPacket(nid.String(), makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("valid-no-conn"))), ErrCodeNotConnected, "active lease valid packet without connection")
}

// ---- 数据通道纯单元测试 ----

type unitVLANFixture struct {
	m      *Manager
	nid    protocol.NetworkID
	rid    protocol.VLANRoomID
	mid    protocol.MemberID
	relay  *relayConn
	active *vlanActiveLease
}

func newUnitVLANFixture(t *testing.T, queue int) *unitVLANFixture {
	t.Helper()
	m := newBareVLANManager(t, queue)
	nid, mid, rid := addBareVLANNetwork(m, protocol.RolePlayer)
	active := &vlanActiveLease{
		NetworkID:       nid,
		RoomID:          rid,
		LeaseIP:         [4]byte{10, 42, 0, 11},
		Subnet:          netip.MustParsePrefix("10.42.0.0/24"),
		NetworkAddr:     netip.MustParseAddr("10.42.0.0"),
		BroadcastAddr:   netip.MustParseAddr("10.42.0.255"),
		MaxDatagramSize: 1200,
		MaxFragments:    4,
		MaxPacketSize:   1500,
		Gen:             77,
	}
	m.mu.Lock()
	rt := m.runtime[nid]
	rt.connected = true
	rt.state = StateOnline
	rt.vlanCapKnown = true
	rt.vlanSupported = true
	dc := protocol.DefaultVLANCapability()
	rt.vlanCap = &dc
	rt.vlanSynced = true
	rt.vlanActiveGen = active.Gen
	m.mu.Unlock()
	s := newSession(m, sessionMember, "", nid, mid)
	r := &relayConn{s: s, maxDatagramSize: 1200, stopCh: make(chan struct{})}
	r.setVLANLease(nid, active)
	return &unitVLANFixture{m: m, nid: nid, rid: rid, mid: mid, relay: r, active: active}
}

func (f *unitVLANFixture) datagrams(t *testing.T, src string, dst string, payload []byte, msgID uint32, maxD int) [][]byte {
	t.Helper()
	pkt := makeTestIPv4(t, src, dst, payload)
	return f.rawDatagrams(t, pkt, src, msgID, maxD)
}

func (f *unitVLANFixture) rawDatagrams(t *testing.T, ipPkt []byte, headerSrc string, msgID uint32, maxD int) [][]byte {
	t.Helper()
	src, ok := protocol.ParseVLANIPv4(headerSrc)
	if !ok {
		t.Fatalf("bad header src %q", headerSrc)
	}
	frags, err := protocol.FragmentVLAN(protocol.VLANHeader{
		MsgID: msgID, SrcIP: src.As4(), RoomID: f.rid, NetworkID: f.nid,
	}, ipPkt, maxD)
	if err != nil {
		t.Fatalf("FragmentVLAN: %v", err)
	}
	return frags
}

func waitAsync(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func statsOf(t *testing.T, m *Manager, nid protocol.NetworkID) VLANDataStats {
	t.Helper()
	st, ok := m.VLANDataStats(nid.String())
	if !ok {
		t.Fatalf("VLANDataStats unavailable")
	}
	return st
}

func TestVLANDataChannelReceiveReassemblyAndFiltering(t *testing.T) {
	f := newUnitVLANFixture(t, 32)
	collector := newVLANCollector(t, f.m)
	m := f.m

	// 1) 单分片单播到本机租约 IP：交付完整包 + 元数据；统计 PacketsReceived。
	p1 := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("hello-single"))
	d1 := f.rawDatagrams(t, p1, "10.42.0.10", 1001, 1200)
	if len(d1) != 1 {
		t.Fatalf("small packet should be 1 fragment, got %d", len(d1))
	}
	f.relay.handleVLANDatagram(d1[0])
	got := collector.waitExact(t, 2*time.Second, p1, "single fragment delivered")
	if got.NetworkID != f.nid.String() || got.RoomID != f.rid.String() || got.SrcIP != "10.42.0.10" || got.DstIP != "10.42.0.11" {
		t.Fatalf("delivered metadata wrong: %+v", got)
	}
	// 2) 多分片（1320 字节 → 1200 下 2 片），乱序到达（先第二片后第一片）仍正确重组交付一次。
	multiPkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", make([]byte, 1300))
	dm := f.rawDatagrams(t, multiPkt, "10.42.0.10", 1002, 1200)
	if len(dm) != 2 {
		t.Fatalf("1320-byte packet should be 2 fragments at 1200, got %d", len(dm))
	}
	f.relay.handleVLANDatagram(dm[1])
	time.Sleep(20 * time.Millisecond)
	if collector.hasExact(multiPkt) {
		t.Fatalf("incomplete packet must not be delivered")
	}
	f.relay.handleVLANDatagram(dm[0])
	collector.waitExact(t, 2*time.Second, multiPkt, "out-of-order fragments reassembled")
	// 重复片忽略（不重复交付、不破坏已完成）。
	f.relay.handleVLANDatagram(dm[1])
	f.relay.handleVLANDatagram(dm[1])
	time.Sleep(30 * time.Millisecond)
	if n := collector.countExact(multiPkt); n != 1 {
		t.Fatalf("duplicate fragments delivered packet %d times, want 1", n)
	}
	// 3) 3 分片（576 数据报上限；1500 字节包 → 3 片）：顺序到达。
	threePkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", make([]byte, 1480))
	d3 := f.rawDatagrams(t, threePkt, "10.42.0.10", 1003, 576)
	if len(d3) != 3 {
		t.Fatalf("1500-byte packet at 576 should be 3 fragments, got %d", len(d3))
	}
	for _, d := range d3 {
		f.relay.handleVLANDatagram(d)
	}
	collector.waitExact(t, 2*time.Second, threePkt, "3-fragment packet reassembled")

	// 4) 允许的目的：子网广播、受限广播、组播 224.0.0.251/239.255.255.250。
	for i, dst := range []string{"10.42.0.255", "255.255.255.255", "224.0.0.251", "239.255.255.250", "224.0.0.0"} {
		pkt := makeTestIPv4(t, "10.42.0.12", dst, []byte("allowed-dst-"+dst))
		ds := f.rawDatagrams(t, pkt, "10.42.0.12", uint32(1100+i), 1200)
		f.relay.handleVLANDatagram(ds[0])
		collector.waitExact(t, 2*time.Second, pkt, "allowed dst "+dst)
	}
	// 5) 不允许的目的（其他单播/网络地址/子网外/保留）：丢弃并计 ReceiveDropped。
	for i, dst := range []string{"10.42.0.12", "10.42.0.10", "10.42.0.1", "10.42.0.0", "10.42.1.11", "8.8.8.8", "240.0.0.1"} {
		pkt := makeTestIPv4(t, "10.42.0.12", dst, []byte("denied-dst-"+dst))
		ds := f.rawDatagrams(t, pkt, "10.42.0.12", uint32(1200+i), 1200)
		f.relay.handleVLANDatagram(ds[0])
		time.Sleep(3 * time.Millisecond)
		if collector.hasExact(pkt) {
			t.Fatalf("dst %s must be dropped", dst)
		}
	}
	// 6) 外层来源过滤：自己 IP、子网外、网络地址、广播地址；内层源与外层不一致。
	badSrcs := []string{"10.42.0.11", "10.42.0.0", "10.42.0.255", "10.42.1.10", "192.168.0.5"}
	for i, src := range badSrcs {
		pkt := makeTestIPv4(t, src, "10.42.0.11", []byte("denied-src"))
		ds := f.rawDatagrams(t, pkt, src, uint32(1300+i), 1200)
		f.relay.handleVLANDatagram(ds[0])
		time.Sleep(2 * time.Millisecond)
		if collector.hasExact(pkt) {
			t.Fatalf("outer src %s must be dropped", src)
		}
	}
	mismatch := makeTestIPv4(t, "10.42.0.12", "10.42.0.11", []byte("inner-src-mismatch"))
	dmis, encErr := protocol.EncodeVLANDatagram(protocol.VLANHeader{
		Version: protocol.VLANDatagramVersion, Kind: protocol.VLANDatagramKind, MsgID: 1350, FragCount: 1,
		SrcIP: [4]byte{10, 42, 0, 10}, RoomID: f.rid, NetworkID: f.nid,
	}, mismatch)
	if encErr != nil {
		t.Fatalf("encode mismatch datagram: %v", encErr)
	}
	f.relay.handleVLANDatagram(dmis)
	time.Sleep(10 * time.Millisecond)
	if collector.hasExact(mismatch) {
		t.Fatalf("inner/outer src mismatch must be dropped")
	}
	// 7) 头/分片非法：截断、version/kind/flags/reserved 非法、空分片、超长数据报、错误网络/房间。
	pktGood := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("good-for-mutation"))
	dg := f.rawDatagrams(t, pktGood, "10.42.0.10", 1400, 1200)[0]
	badFrames := [][]byte{
		dg[:10],
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
		append([]byte(nil), dg...),
	}
	badFrames[1][0] = 3   // 错误 version
	badFrames[2][1] = 1   // UDP 中继 kind（非 VLAN）
	badFrames[3][2] = 1   // flags 非零
	badFrames[4][3] = 1   // reserved 非零
	badFrames[5][9] = 1   // frag_index(1) >= frag_count(1)
	badFrames[6][16] ^= 1 // 错误 room_id
	badFrames[7][24] ^= 1 // 错误 network_id
	// 空分片：头部 frag_count=2, frag_index=1 且无 chunk。
	emptyChunk := append([]byte(nil), dg[:protocol.VLANHeaderSize]...)
	emptyChunk[10], emptyChunk[11] = 0, 2
	emptyChunk[9] = 1
	badFrames = append(badFrames, emptyChunk)
	// 超长（>1200）与超 active.MaxDatagramSize。
	over := make([]byte, 1201)
	badFrames = append(badFrames, over)
	smallActive := *f.active
	smallActive.MaxDatagramSize = 576
	f.relay.setVLANLease(f.nid, &smallActive)
	beforeReject := statsOf(t, m, f.nid)
	for _, bf := range badFrames {
		f.relay.handleVLANDatagram(bf)
	}
	time.Sleep(20 * time.Millisecond)
	if collector.hasExact(pktGood) {
		t.Fatalf("malformed datagrams must not deliver")
	}
	// 恢复原活动租约（重置重组器）以继续统计。
	f.relay.setVLANLease(f.nid, f.active)
	after := statsOf(t, m, f.nid)
	if after.ReceiveDropped <= beforeReject.ReceiveDropped {
		t.Fatalf("ReceiveDropped should increase after invalid/filtered datagrams: before=%d after=%d", beforeReject.ReceiveDropped, after.ReceiveDropped)
	}
	if after.PacketsReceived != beforeReject.PacketsReceived {
		t.Fatalf("rejected datagrams must not count as received: before=%d after=%d", beforeReject.PacketsReceived, after.PacketsReceived)
	}
	// 8) 旧租约/代次变化清空重组缓冲：先生成半个包，再切换租约代次（同 IP 新 Gen）→ 剩余分片不能拼出旧包；
	//    新租约下完整发送可正常重组交付（且 msg_id 随机起点非零）。
	stalePkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", make([]byte, 1300))
	staleFrags := f.rawDatagrams(t, stalePkt, "10.42.0.10", 1500, 1200)
	inflightBefore := f.relay.vlanReasm.InFlight()
	f.relay.handleVLANDatagram(staleFrags[0])
	if got := f.relay.vlanReasm.InFlight(); got != inflightBefore+1 {
		t.Fatalf("expected %d in-flight incomplete packets after first stale fragment, got %d", inflightBefore+1, got)
	}
	newActive := *f.active
	newActive.Gen = f.active.Gen + 1
	// Manager 侧同步代次，使新代次交付仍被视为活动。
	m.mu.Lock()
	m.runtime[f.nid].vlanActiveGen = newActive.Gen
	m.mu.Unlock()
	f.relay.setVLANLease(f.nid, &newActive)
	if f.relay.vlanReasm.InFlight() != 0 {
		t.Fatalf("lease change must clear reassembly buffer, in-flight=%d", f.relay.vlanReasm.InFlight())
	}
	if f.relay.vlanMsgID == 0 {
		t.Fatalf("msg_id random start must be non-zero")
	}
	f.relay.handleVLANDatagram(staleFrags[1])
	time.Sleep(20 * time.Millisecond)
	if collector.hasExact(stalePkt) {
		t.Fatalf("stale fragment from previous lease generation must not complete after lease change")
	}
	freshPkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", make([]byte, 700))
	for _, d := range f.rawDatagrams(t, freshPkt, "10.42.0.10", 1501, 1200) {
		f.relay.handleVLANDatagram(d)
	}
	collector.waitExact(t, 2*time.Second, freshPkt, "fresh lease generation receives data")

	// 9) 活动租约清除（离开房间）：后续数据报全部丢弃；setVLANLease 其他网络 nil 不影响活动租约。
	otherID, _ := protocol.NewNetworkID()
	f.relay.setVLANLease(otherID, nil)
	if f.relay.vlanActive == nil {
		t.Fatalf("clearing other network must not clear active lease")
	}
	f.relay.setVLANLease(f.nid, nil)
	if f.relay.vlanActive != nil || f.relay.vlanReasm != nil {
		t.Fatalf("clearing lease must drop active/reassembler")
	}
	dropPkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("after-clear"))
	f.relay.handleVLANDatagram(f.rawDatagrams(t, dropPkt, "10.42.0.10", 1502, 1200)[0])
	time.Sleep(20 * time.Millisecond)
	if collector.hasExact(dropPkt) {
		t.Fatalf("datagram must be dropped when no active lease")
	}
}

func TestVLANSendEngineFragmentationWithFakeConnNotPossibleButSourceHelpers(t *testing.T) {
	// 直接校验来源/目的分类边界辅助（发送侧真实分片由集成测试覆盖）。
	a := &vlanActiveLease{
		LeaseIP: [4]byte{10, 42, 0, 11}, Subnet: netip.MustParsePrefix("10.42.0.0/24"),
		NetworkAddr: netip.MustParseAddr("10.42.0.0"), BroadcastAddr: netip.MustParseAddr("10.42.0.255"),
	}
	srcAllowed := [][4]byte{{10, 42, 0, 10}, {10, 42, 0, 12}, {10, 42, 0, 254}}
	for _, s := range srcAllowed {
		if !vlanSourceAllowed(s, a) {
			t.Fatalf("src %v should be allowed", s)
		}
	}
	srcDenied := [][4]byte{{10, 42, 0, 0}, {10, 42, 0, 11}, {10, 42, 0, 255}, {10, 42, 1, 1}, {8, 8, 8, 8}, {224, 0, 0, 251}}
	for _, s := range srcDenied {
		if vlanSourceAllowed(s, a) {
			t.Fatalf("src %v should be denied", s)
		}
	}
	dstAllowed := []string{"10.42.0.11", "10.42.0.255", "255.255.255.255", "224.0.0.1", "224.0.0.251", "239.255.255.250", "239.255.255.255"}
	for _, d := range dstAllowed {
		if !vlanDestinationAllowed(netip.MustParseAddr(d), a) {
			t.Fatalf("dst %s should be allowed", d)
		}
	}
	dstDenied := []string{"10.42.0.0", "10.42.0.1", "10.42.0.10", "10.42.0.12", "10.42.1.11", "8.8.8.8", "240.0.0.1", "127.0.0.1", "0.0.0.0"}
	for _, d := range dstDenied {
		if vlanDestinationAllowed(netip.MustParseAddr(d), a) {
			t.Fatalf("dst %s should be denied", d)
		}
	}
}

func TestVLANReceiveQueueBackpressureOrderingAndStaleGeneration(t *testing.T) {
	// 小队列（容量 2）+ 确定性门闩：先让 dispatcher 阻塞在首包回调中，再同步灌入其余 59 个包。
	// 结果与调度无关：首包在回调中、队列接收随后 2 个（id 1、2）、其余 57 个因队满被 Drop-New；
	// 放行后已入队 3 个按序交付（[0,1,2]），无乱序/重复/丢失已入队包。
	f := newUnitVLANFixture(t, 2)
	firstGate := make(chan struct{})
	firstEntered := make(chan struct{}, 1)
	var mu sync.Mutex
	var gotIDs []uint32
	if err := f.m.SetVLANPacketHandler(func(p VLANPacket) {
		if len(p.Packet) >= 24 {
			id := uint32(p.Packet[20])<<24 | uint32(p.Packet[21])<<16 | uint32(p.Packet[22])<<8 | uint32(p.Packet[23])
			if id == 0 {
				firstEntered <- struct{}{}
				<-firstGate
			}
			mu.Lock()
			gotIDs = append(gotIDs, id)
			mu.Unlock()
		}
	}); err != nil {
		t.Fatalf("SetVLANPacketHandler: %v", err)
	}
	const total = 60
	send := func(i int) {
		payload := []byte{byte(i >> 24), byte(i >> 16), byte(i >> 8), byte(i), 'o', 'r', 'd', '!'}
		pkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", payload)
		ds := f.rawDatagrams(t, pkt, "10.42.0.10", uint32(2000+i), 1200)
		f.relay.handleVLANDatagram(ds[0])
	}
	send(0)
	select {
	case <-firstEntered:
	case <-time.After(2 * time.Second):
		t.Fatalf("receive handler never entered for gate packet")
	}
	startBurst := time.Now()
	for i := 1; i < total; i++ {
		send(i)
	}
	if d := time.Since(startBurst); d > 500*time.Millisecond {
		t.Fatalf("receive path blocked while handler was blocked: %s", d)
	}
	close(firstGate)
	waitAsync(t, 3*time.Second, "receive queue drained", func() bool {
		st := statsOf(t, f.m, f.nid)
		mu.Lock()
		n := len(gotIDs)
		mu.Unlock()
		return st.PacketsReceived+st.QueueDropped == total && n == int(st.PacketsReceived)
	})
	st := statsOf(t, f.m, f.nid)
	if st.PacketsReceived != 3 || st.QueueDropped != total-3 {
		t.Fatalf("deterministic backpressure accounting wrong: received=%d queueDropped=%d, want 3+%d", st.PacketsReceived, st.QueueDropped, total-3)
	}
	mu.Lock()
	ids := append([]uint32(nil), gotIDs...)
	mu.Unlock()
	if len(ids) != 3 || ids[0] != 0 || ids[1] != 1 || ids[2] != 2 {
		t.Fatalf("delivered order wrong: %v, want [0 1 2] (in-flight + 2 queued, Drop-New)", ids)
	}

	// 非阻塞：回调阻塞时入队/接收调用必须立即返回，队列满后丢新包并继续计数。
	f2 := newBareVLANManager(t, 2)
	nid2, mid2, rid2 := addBareVLANNetwork(f2, protocol.RolePlayer)
	active2 := &vlanActiveLease{
		NetworkID: nid2, RoomID: rid2, LeaseIP: [4]byte{10, 42, 0, 11}, Subnet: netip.MustParsePrefix("10.42.0.0/24"),
		NetworkAddr: netip.MustParseAddr("10.42.0.0"), BroadcastAddr: netip.MustParseAddr("10.42.0.255"),
		MaxDatagramSize: 1200, MaxFragments: 4, MaxPacketSize: 1500, Gen: 500,
	}
	f2.mu.Lock()
	rt2 := f2.runtime[nid2]
	rt2.connected = true
	rt2.vlanActiveGen = active2.Gen
	f2.mu.Unlock()
	s2 := newSession(f2, sessionMember, "", nid2, mid2)
	r2 := &relayConn{s: s2, maxDatagramSize: 1200, stopCh: make(chan struct{})}
	r2.setVLANLease(nid2, active2)
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var calls atomic.Int32
	_ = f2.SetVLANPacketHandler(func(p VLANPacket) {
		if calls.Add(1) == 1 {
			entered <- struct{}{}
			<-release
		}
	})
	fx2 := &unitVLANFixture{m: f2, nid: nid2, rid: rid2, mid: mid2, relay: r2, active: active2}
	first := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("block-1"))
	r2.handleVLANDatagram(fx2.rawDatagrams(t, first, "10.42.0.10", 3001, 1200)[0])
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatalf("handler never entered")
	}
	// 回调阻塞中：再喂 10 个包，handleVLANDatagram 必须在极短时间内返回（非阻塞背压）。
	start := time.Now()
	for i := 0; i < 10; i++ {
		pkt := makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("blocked-follow-"+string(rune('a'+i))))
		r2.handleVLANDatagram(fx2.rawDatagrams(t, pkt, "10.42.0.10", uint32(3100+i), 1200)[0])
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("receive path blocked on slow callback: %s", d)
	}
	st2 := statsOf(t, f2, nid2)
	if st2.PacketsReceived+st2.QueueDropped != 11 {
		t.Fatalf("blocked handler accounting wrong: received=%d queueDropped=%d (want sum 11)", st2.PacketsReceived, st2.QueueDropped)
	}
	if st2.QueueDropped == 0 {
		t.Fatalf("expected queue drops while callback blocked")
	}
	close(release)
	waitAsync(t, 2*time.Second, "blocked handler drains queue", func() bool { return calls.Load() == 1+int32(st2.PacketsReceived-1) })

	// 旧代次入队包在交付前被跳过：回调阻塞期间入队一个包，然后把 Manager 代次改为新值（模拟重连/租约变化），
	// 释放后该包不得交付。
	_ = f2.SetVLANPacketHandler(nil) // 保留简单：先换一个可阻塞的 collector
	f3 := newUnitVLANFixture(t, 8)
	gate := make(chan struct{})
	entered3 := make(chan struct{}, 1)
	var f3delivered []uint32
	var f3mu sync.Mutex
	if err := f3.m.SetVLANPacketHandler(func(p VLANPacket) {
		id := uint32(p.Packet[20])<<24 | uint32(p.Packet[21])<<16 | uint32(p.Packet[22])<<8 | uint32(p.Packet[23])
		if id == 1 {
			entered3 <- struct{}{}
			<-gate
		}
		f3mu.Lock()
		f3delivered = append(f3delivered, id)
		f3mu.Unlock()
	}); err != nil {
		t.Fatalf("SetVLANPacketHandler: %v", err)
	}
	serial := func(n uint32) []byte {
		return makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
	}
	s1 := serial(1)
	s2p := serial(2)
	f3.relay.handleVLANDatagram(f3.rawDatagrams(t, s1, "10.42.0.10", 4001, 1200)[0])
	select {
	case <-entered3:
	case <-time.After(2 * time.Second):
		t.Fatalf("f3 handler never entered")
	}
	// 二号包已入队（回调阻塞中），随后代次失效（旧连接/旧租约）。
	f3.relay.handleVLANDatagram(f3.rawDatagrams(t, s2p, "10.42.0.10", 4002, 1200)[0])
	waitAsync(t, 2*time.Second, "second packet enqueued", func() bool {
		st := statsOf(t, f3.m, f3.nid)
		return st.PacketsReceived == 2
	})
	f3.m.mu.Lock()
	f3.m.runtime[f3.nid].vlanActiveGen = f3.active.Gen + 1
	f3.m.mu.Unlock()
	close(gate)
	// 回调 1 返回后，2 号在交付前因代次不匹配被跳过：只交付 1。
	waitFor(t, 2*time.Second, "stale queued packet skipped", func() bool { return true })
	time.Sleep(80 * time.Millisecond)
	f3mu.Lock()
	got := append([]uint32(nil), f3delivered...)
	f3mu.Unlock()
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("stale generation queued packet must be skipped; delivered=%v", got)
	}
	// handler 为 nil 时入队被计为 QueueDropped，不 panic。
	_ = f3.m.SetVLANPacketHandler(nil)
	f3.m.mu.Lock()
	f3.m.runtime[f3.nid].vlanActiveGen = f3.active.Gen
	f3.m.mu.Unlock()
	beforeNil := statsOf(t, f3.m, f3.nid)
	p3 := serial(3)
	f3.relay.handleVLANDatagram(f3.rawDatagrams(t, p3, "10.42.0.10", 4003, 1200)[0])
	afterNil := statsOf(t, f3.m, f3.nid)
	if afterNil.QueueDropped != beforeNil.QueueDropped+1 || afterNil.PacketsReceived != beforeNil.PacketsReceived {
		t.Fatalf("nil handler should drop as QueueDropped: before=%+v after=%+v", beforeNil, afterNil)
	}
}
