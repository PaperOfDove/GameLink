package server

import (
	"reflect"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// ---- VLAN 测试辅助 ----

var zeroVLANOwner protocol.MemberID

// helloVLAN 以 v0.2.5 能力通告客户端发送 HELLO（capabilities=["vlan"]）。
func helloVLAN(t *testing.T, c *testClient) protocol.ServerHelloData {
	t.Helper()
	return callOK[protocol.ServerHelloData](t, c, protocol.TypeHello, &protocol.HelloRequest{
		ClientName: "vlan-test", ClientVersion: "0.2.5", Platform: "test",
		Capabilities: []string{protocol.CapabilityVLAN},
	})
}

// newVLANHostClient 返回已完成 HELLO（通告 "vlan"）+ HOST_AUTH 的房主连接。
func newVLANHostClient(t *testing.T, env *testEnv) *testClient {
	t.Helper()
	c := env.dial(t)
	sh := helloVLAN(t, c)
	loginAfterHello(t, c, env, sh.Nonce)
	return c
}

// vlanFixture 是标准 VLAN 测试场景：支持 VLAN 的房主连接 + 已创建的持久化网络 + 房主邀请码。
type vlanFixture struct {
	env     *testEnv
	host    *testClient
	netID   protocol.NetworkID
	hostKey protocol.InviteKey
}

func setupVLANFixture(t *testing.T, env *testEnv, name string) *vlanFixture {
	t.Helper()
	host := newVLANHostClient(t, env)
	netID := newNetworkID(t)
	createNetwork(t, host, netID, name, "HostPC", "房主")
	hostKey := newInviteKey(t)
	inviteCreate(t, host, netID, hostKey, 86400)
	return &vlanFixture{env: env, host: host, netID: netID, hostKey: hostKey}
}

// addMember 以 VLAN 能力客户端加入网络（初始访客），按 role 设置角色（guest 不提升）。
func (vf *vlanFixture) addMember(t *testing.T, fpSeed, deviceName, nickname string, role protocol.Role) (*testClient, *memberIdentity, protocol.MemberID) {
	t.Helper()
	id := newMemberIdentity(t, deviceName, fpSeed)
	id.nickname = nickname
	c := vf.env.dial(t)
	helloVLAN(t, c)
	resp, err := c.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: vf.netID, InviteKey: vf.hostKey, DevicePublicKey: id.pub,
		FingerprintHash: id.fingerprint, DeviceName: id.name, Nickname: id.nickname,
	})
	if err != nil {
		t.Fatalf("MEMBER_JOIN call failed: %v", err)
	}
	if !resp.OK {
		t.Fatalf("MEMBER_JOIN returned error: %+v", resp.Error)
	}
	var auth protocol.MemberAuthData
	if err := resp.DecodeData(&auth); err != nil {
		t.Fatalf("decode MemberAuthData: %v", err)
	}
	if role != protocol.RoleGuest {
		setRole(t, vf.host, vf.netID, auth.MemberID, role)
	}
	return c, id, auth.MemberID
}

// resumeVLAN 以 VLAN 能力客户端重连并完成 MEMBER_RESUME。
func resumeVLAN(t *testing.T, env *testEnv, netID protocol.NetworkID, memberID protocol.MemberID, id *memberIdentity) (*testClient, protocol.MemberAuthData) {
	t.Helper()
	c := env.dial(t)
	sh := helloVLAN(t, c)
	resp, err := c.call(protocol.TypeMemberResume, resumeReq(netID, memberID, id.seed, id.fingerprint, sh.Nonce))
	if err != nil {
		t.Fatalf("MEMBER_RESUME call failed: %v", err)
	}
	if !resp.OK {
		t.Fatalf("MEMBER_RESUME returned error: %+v", resp.Error)
	}
	var auth protocol.MemberAuthData
	if err := resp.DecodeData(&auth); err != nil {
		t.Fatalf("decode MemberAuthData: %v", err)
	}
	return c, auth
}

func mustVLANRoom(t *testing.T, c *testClient, netID protocol.NetworkID, name, subnet, poolStart, poolEnd, staticStart, staticEnd string) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
		NetworkID: netID, Name: name, Subnet: subnet, PoolStart: poolStart, PoolEnd: poolEnd,
		StaticStart: staticStart, StaticEnd: staticEnd,
	})
}

func mustVLANUpdate(t *testing.T, c *testClient, netID protocol.NetworkID, roomID protocol.VLANRoomID, name, subnet, poolStart, poolEnd, staticStart, staticEnd string) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: netID, RoomID: roomID, Name: name, Subnet: subnet, PoolStart: poolStart, PoolEnd: poolEnd,
		StaticStart: staticStart, StaticEnd: staticEnd,
	})
}

func mustVLANJoin(t *testing.T, c *testClient, netID protocol.NetworkID, roomID protocol.VLANRoomID, mode, requestedIP string) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{
		NetworkID: netID, RoomID: roomID, Mode: mode, RequestedIP: requestedIP,
	})
}

func mustVLANLeave(t *testing.T, c *testClient, netID protocol.NetworkID, roomID protocol.VLANRoomID) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANLeave, &protocol.VLANLeaveRequest{NetworkID: netID, RoomID: roomID})
}

func mustVLANLeaseRequest(t *testing.T, c *testClient, netID protocol.NetworkID, roomID protocol.VLANRoomID, mode, requestedIP string) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{
		NetworkID: netID, RoomID: roomID, Mode: mode, RequestedIP: requestedIP,
	})
}

func mustVLANList(t *testing.T, c *testClient, netID protocol.NetworkID) protocol.VLANState {
	t.Helper()
	return callOK[protocol.VLANState](t, c, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: netID})
}

func vlanRoomByID(st protocol.VLANState, id protocol.VLANRoomID) *protocol.VLANRoom {
	for i := range st.Rooms {
		if st.Rooms[i].RoomID == id {
			return &st.Rooms[i]
		}
	}
	return nil
}

func vlanLeaseOf(st protocol.VLANState, ownerType string, ownerID protocol.MemberID) *protocol.VLANLease {
	for i := range st.Leases {
		if st.Leases[i].OwnerType == ownerType && st.Leases[i].OwnerID == ownerID {
			return &st.Leases[i]
		}
	}
	return nil
}

func vlanLeasesInRoom(st protocol.VLANState, roomID protocol.VLANRoomID) []protocol.VLANLease {
	out := make([]protocol.VLANLease, 0)
	for _, l := range st.Leases {
		if l.RoomID == roomID {
			out = append(out, l)
		}
	}
	return out
}

// waitVLANEvent 读取下一个 EVENT_VLAN_STATE（跳过不满足 pred 的较早事件；pred 为 nil 时取第一个）。
func waitVLANEvent(t *testing.T, c *testClient, timeout time.Duration, pred func(protocol.VLANState) bool) protocol.VLANState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			t.Fatalf("timeout waiting for matching EVENT_VLAN_STATE")
		}
		f := c.waitEvent(protocol.TypeEventVLANState, rem)
		var st protocol.VLANState
		if err := protocol.DecodePayload(f, &st); err != nil {
			t.Fatalf("decode EVENT_VLAN_STATE: %v", err)
		}
		if pred == nil || pred(st) {
			return st
		}
	}
}

// drainVLANEvents 丢弃当前已入队的全部 EVENT_VLAN_STATE（用于随后的“无事件”断言）。
// 控制流 FIFO：先前请求的响应已返回时，其对应事件必然已进入本地事件通道/积压。
func drainVLANEvents(c *testClient) {
	for {
		select {
		case f := <-c.events:
			if f.Type != protocol.TypeEventVLANState {
				c.backlog = append(c.backlog, f)
			}
		default:
			goto filterBacklog
		}
	}
filterBacklog:
	kept := c.backlog[:0]
	for _, f := range c.backlog {
		if f.Type != protocol.TypeEventVLANState {
			kept = append(kept, f)
		}
	}
	c.backlog = kept
}

func reserveVLANRoom(t *testing.T, c *testClient, netID protocol.NetworkID, name, subnet, poolStart, poolEnd, staticStart, staticEnd string) protocol.VLANRoom {
	t.Helper()
	st := mustVLANRoom(t, c, netID, name, subnet, poolStart, poolEnd, staticStart, staticEnd)
	for _, r := range st.Rooms {
		if r.Name == name && r.Subnet == subnet {
			return r
		}
	}
	t.Fatalf("created room %q (%s) not found in returned state (%d rooms)", name, subnet, len(st.Rooms))
	return protocol.VLANRoom{}
}

// ---- 能力通告与旧版本兼容 ----

func TestVLANCapabilityAdvertisementAndLegacyHello(t *testing.T) {
	want := protocol.DefaultVLANCapability()
	env := newTestEnv(t, nil)

	// 旧客户端（HELLO 不带 capabilities）仍成功连接并收到新增的可选字段（未知 JSON 字段被旧客户端忽略）。
	legacy := env.dial(t)
	sh := legacy.hello()
	if !reflect.DeepEqual(sh.Capabilities, []string{"vlan"}) {
		t.Fatalf("SERVER_HELLO capabilities = %v, want [vlan]", sh.Capabilities)
	}
	if sh.VLAN == nil || *sh.VLAN != want {
		t.Fatalf("SERVER_HELLO vlan = %+v, want %+v", sh.VLAN, want)
	}
	if err := sh.VLAN.Validate(); err != nil {
		t.Fatalf("advertised vlan capability invalid: %v", err)
	}
	if sh.VLAN.MaxDatagramSize != sh.Limits.MaxDatagramSize {
		t.Fatalf("vlan max_datagram_size=%d != limits.max_datagram_size=%d", sh.VLAN.MaxDatagramSize, sh.Limits.MaxDatagramSize)
	}
	if sh.Protocol != protocol.ProtocolVersion || protocol.ProtocolVersion != 2 {
		t.Fatalf("protocol changed: %d", sh.Protocol)
	}

	// 仅 HELLO、未认证：CAPABILITY_QUERY → NOT_AUTHENTICATED，连接保持可用。
	callErr(t, legacy, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{}, protocol.CodeNotAuthenticated)
	callOK[protocol.PingData](t, legacy, protocol.TypePing, &protocol.PingRequest{})

	// 新客户端（capabilities=["vlan"]）与已认证房主/成员查询能力。
	host := newVLANHostClient(t, env)
	cd := callOK[protocol.CapabilityData](t, host, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{})
	if !reflect.DeepEqual(cd.Capabilities, []string{"vlan"}) || cd.VLAN == nil || *cd.VLAN != want {
		t.Fatalf("CAPABILITY_QUERY host data = %+v", cd)
	}

	fx := setupVLANFixture(t, env, "cap-net")
	admin, _, _ := fx.addMember(t, "cap-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	cdm := callOK[protocol.CapabilityData](t, admin, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{})
	if cdm.VLAN == nil || *cdm.VLAN != want {
		t.Fatalf("CAPABILITY_QUERY member data = %+v", cdm)
	}

	// 小 limits.max_datagram_size：通告值随 limits 收缩，其余为默认。
	envSmall := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.Limits.MaxDatagramSize = 700 })
	hSmall := newVLANHostClient(t, envSmall)
	capsSmall := callOK[protocol.CapabilityData](t, hSmall, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{})
	wantSmall := want
	wantSmall.MaxDatagramSize = 700
	if capsSmall.VLAN == nil || *capsSmall.VLAN != wantSmall {
		t.Fatalf("small limits vlan capability = %+v, want %+v", capsSmall.VLAN, wantSmall)
	}
	shSmall := envSmall.dial(t)
	if sh := shSmall.hello(); sh.VLAN == nil || sh.VLAN.MaxDatagramSize != 700 {
		t.Fatalf("small limits SERVER_HELLO vlan = %+v", sh.VLAN)
	}
}

func TestVLANCapabilityOverrideAndValidation(t *testing.T) {
	custom := protocol.DefaultVLANCapability()
	custom.MaxRoomsPerNetwork = 1
	custom.MaxLeasesPerRoom = 1
	custom.PacketsPerSecondPerConn = 3
	env := newTestEnvOpts(t, nil, func(o *Options) { o.VLANCapability = &custom })
	host := newVLANHostClient(t, env)
	cd := callOK[protocol.CapabilityData](t, host, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{})
	if cd.VLAN == nil || *cd.VLAN != custom {
		t.Fatalf("override capability = %+v, want %+v", cd.VLAN, custom)
	}

	// 非法覆盖：New 返回明确错误（不静默截断）。
	base := newTestEnv(t, nil)
	badVer := protocol.DefaultVLANCapability()
	badVer.Version = 2
	cfg1 := *base.cfg
	if _, err := New(&cfg1, Options{VLANCapability: &badVer}); err == nil {
		t.Fatal("New accepted invalid vlan capability version")
	}
	tooLarge := protocol.DefaultVLANCapability()
	cfg2 := *base.cfg
	cfg2.Limits.MaxDatagramSize = 800
	if _, err := New(&cfg2, Options{VLANCapability: &tooLarge}); err == nil {
		t.Fatal("New accepted vlan max_datagram_size > limits.max_datagram_size")
	}
	badRates := protocol.DefaultVLANCapability()
	badRates.PacketsPerSecondPerConn = protocol.HardMaxVLANPacketsPerSecondPerConn + 1
	cfg3 := *base.cfg
	if _, err := New(&cfg3, Options{VLANCapability: &badRates}); err == nil {
		t.Fatal("New accepted out-of-range vlan rate")
	}
}

// ---- 绑定检查与访客只读 ----

func TestVLANBindingAndLegacyClientNoEvents(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupNetwork(t, env, "legacy-net") // fx.host 为旧式客户端（未通告 "vlan"）
	netID := fx.networkID
	guestC, _, _ := fx.joinMember(t, "legacy-guest", "GuestPC", "访客")
	listC := env.dial(t)
	callErrAfterHello(t, listC, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: netID}, protocol.CodeNotAuthenticated)

	// 未认证（仅 HELLO）的 VLAN 请求 → NOT_AUTHENTICATED，连接保持可用。
	unauth := env.dial(t)
	unauth.hello()
	callErr(t, unauth, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: netID}, protocol.CodeNotAuthenticated)
	callErr(t, unauth, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{NetworkID: netID, Name: "x", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"}, protocol.CodeNotAuthenticated)
	callOK[protocol.PingData](t, unauth, protocol.TypePing, &protocol.PingRequest{})

	// 房主已认证但未在本连接 CREATE/OPEN 该网络 → NETWORK_NOT_FOUND；零 network_id → BAD_REQUEST。
	freshHost := newHostClient(t, env)
	callErr(t, freshHost, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: netID}, protocol.CodeNetworkNotFound)
	callErr(t, freshHost, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{}, protocol.CodeBadRequest)

	// 成员 network_id 非其绑定网络 → FORBIDDEN。
	otherNet := newNetworkID(t)
	callErr(t, guestC, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: otherNet}, protocol.CodeForbidden)
	callErr(t, guestC, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: otherNet, RoomID: protocol.VLANRoomID{1}, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)

	// 旧式客户端仍可只读调用 VLAN_ROOM_LIST（拿到空快照：rooms/leases 为 [] 而非 null）。
	resp, err := fx.host.call(protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: netID})
	if err != nil || !resp.OK {
		t.Fatalf("legacy host VLAN_ROOM_LIST failed: resp=%+v err=%v", resp, err)
	}
	if !containsAll(string(resp.Data), `"network_id"`, `"rooms":[]`, `"leases":[]`) {
		t.Fatalf("empty VLAN state JSON must use [] arrays: %s", resp.Data)
	}
	var empty protocol.VLANState
	if err := resp.DecodeData(&empty); err != nil || empty.Rooms == nil || empty.Leases == nil || len(empty.Rooms) != 0 || len(empty.Leases) != 0 {
		t.Fatalf("empty VLAN snapshot decode = %+v err=%v", empty, err)
	}

	// 创建房间：只有通告 "vlan" 的已绑定会话收到 EVENT_VLAN_STATE；旧式客户端（fx.host、旧式访客）不会收到。
	room := reserveVLANRoom(t, fx.host, netID, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.99", "", "")
	_ = room
	fx.host.expectNoEvent(protocol.TypeEventVLANState, 200*time.Millisecond)
	guestC.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)

	vlanHost := newVLANHostClient(t, env)
	openNetwork(t, vlanHost, netID, "HostPC", "房主", "") // 接管房主绑定（旧连接不再绑定该网络）
	st := mustVLANList(t, vlanHost, netID)
	if len(st.Rooms) != 1 || st.Rooms[0].Name != "主房间" {
		t.Fatalf("vlan host list = %+v", st)
	}
	// 新 VLAN 房主创建第二个房间 → 自己收到 EVENT_VLAN_STATE（含 2 个房间）。
	_ = mustVLANRoom(t, vlanHost, netID, "次房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.20", "", "")
	ev := waitVLANEvent(t, vlanHost, 2*time.Second, func(s protocol.VLANState) bool { return len(s.Rooms) == 2 })
	if ev.NetworkID != netID {
		t.Fatalf("event network_id = %s", ev.NetworkID)
	}
	// 旧式访客连接（未通告能力）仍不会收到任何 VLAN 事件。
	guestC.expectNoEvent(protocol.TypeEventVLANState, 200*time.Millisecond)
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// ---- 房间校验、CRUD ----

func TestVLANRoomCreateValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "room-validation")
	host := vf.host
	nid := vf.netID

	base := func() *protocol.VLANRoomCreateRequest {
		return &protocol.VLANRoomCreateRequest{
			NetworkID: nid, Name: "主房间", Subnet: "10.42.0.0/24",
			PoolStart: "10.42.0.10", PoolEnd: "10.42.0.99",
			StaticStart: "10.42.0.100", StaticEnd: "10.42.0.200",
		}
	}
	cases := []struct {
		name   string
		mutate func(r *protocol.VLANRoomCreateRequest)
		code   string
	}{
		{"empty_name", func(r *protocol.VLANRoomCreateRequest) { r.Name = "" }, protocol.CodeBadRequest},
		{"control_char_name", func(r *protocol.VLANRoomCreateRequest) { r.Name = "bad\nname" }, protocol.CodeBadRequest},
		{"host_bits_subnet", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "10.42.0.1/24" }, protocol.CodeVLANInvalidSubnet},
		{"prefix_too_short", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "10.42.0.0/15" }, protocol.CodeVLANInvalidSubnet},
		{"prefix_too_long", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "10.42.0.0/30" }, protocol.CodeVLANInvalidSubnet},
		{"public_subnet", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "8.8.8.0/24" }, protocol.CodeVLANInvalidSubnet},
		{"outside_rfc1918_172", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "172.32.0.0/24" }, protocol.CodeVLANInvalidSubnet},
		{"outside_rfc1918_192", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "192.169.0.0/24" }, protocol.CodeVLANInvalidSubnet},
		{"ipv6_subnet", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "fd00::/64" }, protocol.CodeVLANInvalidSubnet},
		{"padded_subnet", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = " 10.42.0.0/24" }, protocol.CodeVLANInvalidSubnet},
		{"empty_subnet", func(r *protocol.VLANRoomCreateRequest) { r.Subnet = "" }, protocol.CodeVLANInvalidSubnet},
		{"pool_start_network_addr", func(r *protocol.VLANRoomCreateRequest) { r.PoolStart = "10.42.0.0" }, protocol.CodeVLANInvalidRange},
		{"pool_end_broadcast", func(r *protocol.VLANRoomCreateRequest) { r.PoolEnd = "10.42.0.255" }, protocol.CodeVLANInvalidRange},
		{"pool_outside_subnet", func(r *protocol.VLANRoomCreateRequest) { r.PoolEnd = "10.43.0.5" }, protocol.CodeVLANInvalidRange},
		{"pool_reversed", func(r *protocol.VLANRoomCreateRequest) { r.PoolStart, r.PoolEnd = "10.42.0.99", "10.42.0.10" }, protocol.CodeVLANInvalidRange},
		{"pool_noncanonical", func(r *protocol.VLANRoomCreateRequest) { r.PoolStart = "10.42.0.010" }, protocol.CodeVLANInvalidRange},
		{"pool_ipv6", func(r *protocol.VLANRoomCreateRequest) { r.PoolStart = "fd00::1" }, protocol.CodeVLANInvalidRange},
		{"static_only_start", func(r *protocol.VLANRoomCreateRequest) { r.StaticEnd = "" }, protocol.CodeVLANInvalidRange},
		{"static_only_end", func(r *protocol.VLANRoomCreateRequest) { r.StaticStart = "" }, protocol.CodeVLANInvalidRange},
		{"static_overlaps_pool", func(r *protocol.VLANRoomCreateRequest) { r.StaticStart = "10.42.0.99" }, protocol.CodeVLANInvalidRange},
		{"static_reversed", func(r *protocol.VLANRoomCreateRequest) { r.StaticStart, r.StaticEnd = "10.42.0.200", "10.42.0.100" }, protocol.CodeVLANInvalidRange},
		{"static_broadcast", func(r *protocol.VLANRoomCreateRequest) { r.StaticStart, r.StaticEnd = "10.42.0.255", "10.42.0.255" }, protocol.CodeVLANInvalidRange},
		{"static_outside_subnet", func(r *protocol.VLANRoomCreateRequest) { r.StaticStart, r.StaticEnd = "10.43.0.100", "10.43.0.120" }, protocol.CodeVLANInvalidRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.mutate(req)
			callErr(t, host, protocol.TypeVLANRoomCreate, req, tc.code)
		})
	}
	if st := mustVLANList(t, host, nid); len(st.Rooms) != 0 || len(st.Leases) != 0 {
		t.Fatalf("rejected room creates changed state: %+v", st)
	}

	// 首个合法房间：字段/时间戳/空租约。
	t0 := env.clock.Now().Unix()
	st := mustVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.99", "10.42.0.100", "10.42.0.200")
	if len(st.Rooms) != 1 || len(st.Leases) != 0 || st.NetworkID != nid {
		t.Fatalf("create room state = %+v", st)
	}
	room := st.Rooms[0]
	if room.RoomID.IsZero() || room.NetworkID != nid || room.Name != "主房间" || room.Subnet != "10.42.0.0/24" ||
		room.PoolStart != "10.42.0.10" || room.PoolEnd != "10.42.0.99" || room.StaticStart != "10.42.0.100" || room.StaticEnd != "10.42.0.200" {
		t.Fatalf("created room fields wrong: %+v", room)
	}
	if room.CreatedAt != t0 || room.UpdatedAt != t0 {
		t.Fatalf("room timestamps = %d/%d, want %d", room.CreatedAt, room.UpdatedAt, t0)
	}

	// 同名（不同子网）→ NAME_CONFLICT。
	callErr(t, host, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
		NetworkID: nid, Name: "主房间", Subnet: "10.43.0.0/24", PoolStart: "10.43.0.10", PoolEnd: "10.43.0.99",
	}, protocol.CodeVLANRoomNameConflict)
	// 子网重叠（相等 / 包含 / 被包含）→ SUBNET_CONFLICT。
	for _, tc := range []struct{ name, subnet, p1, p2 string }{
		{"equal", "10.42.0.0/24", "10.42.0.10", "10.42.0.20"},
		{"contained", "10.42.0.0/25", "10.42.0.10", "10.42.0.20"},
		{"contains", "10.42.0.0/16", "10.42.10.1", "10.42.10.20"},
	} {
		t.Run("overlap_"+tc.name, func(t *testing.T) {
			callErr(t, host, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
				NetworkID: nid, Name: "重叠-" + tc.name, Subnet: tc.subnet, PoolStart: tc.p1, PoolEnd: tc.p2,
			}, protocol.CodeVLANSubnetConflict)
		})
	}
	// 同网络最多 4 个房间（子网互不重叠）。
	extra := []struct{ name, subnet, p1, p2 string }{
		{"次房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.20"},
		{"小房间", "10.44.0.0/29", "10.44.0.1", "10.44.0.6"},
		{"私网房间", "192.168.10.0/24", "192.168.10.10", "192.168.10.20"},
	}
	for i, r := range extra {
		env.clock.Advance(time.Second)
		create := mustVLANRoom(t, host, nid, r.name, r.subnet, r.p1, r.p2, "", "")
		if len(create.Rooms) != 2+i {
			t.Fatalf("room %d count = %d, want %d", i, len(create.Rooms), 2+i)
		}
	}
	// 已 4 个：第 5 个合法房间 → VLAN_ROOM_LIMIT。
	callErr(t, host, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
		NetworkID: nid, Name: "第五个", Subnet: "172.16.0.0/24", PoolStart: "172.16.0.1", PoolEnd: "172.16.0.20",
	}, protocol.CodeVLANRoomLimit)

	// 排序：(created_at ASC, room_id ASC)；最新创建的最后。
	st = mustVLANList(t, host, nid)
	if len(st.Rooms) != 4 {
		t.Fatalf("rooms=%d, want 4", len(st.Rooms))
	}
	for i := 1; i < len(st.Rooms); i++ {
		a, b := st.Rooms[i-1], st.Rooms[i]
		if a.CreatedAt > b.CreatedAt || (a.CreatedAt == b.CreatedAt && a.RoomID.String() > b.RoomID.String()) {
			t.Fatalf("rooms not sorted: %v then %v", a.RoomID, b.RoomID)
		}
	}
	if st.Rooms[0].RoomID != room.RoomID || st.Rooms[0].Name != "主房间" {
		t.Fatalf("first room changed: %+v", st.Rooms[0])
	}

	// 不同网络可复用同名/同子网（网络间严格隔离）。
	net2 := newNetworkID(t)
	createNetwork(t, host, net2, "second-net", "HostPC", "房主")
	st2 := mustVLANRoom(t, host, net2, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.99", "10.42.0.100", "10.42.0.200")
	if len(st2.Rooms) != 1 || st2.NetworkID != net2 || st2.Rooms[0].RoomID == room.RoomID {
		t.Fatalf("second network room state = %+v", st2)
	}
	if st1 := mustVLANList(t, host, nid); len(st1.Rooms) != 4 {
		t.Fatalf("first network rooms affected by second network: %d", len(st1.Rooms))
	}
}

func TestVLANRoomUpdateCorrectionAndDelete(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "room-update")
	host := vf.host
	nid := vf.netID
	admin, _, adminID := vf.addMember(t, "upd-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "upd-player", "PlayerPC", "玩家", protocol.RolePlayer)

	created := mustVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.13", "10.42.0.100", "10.42.0.101")
	roomID := created.Rooms[0].RoomID
	roomCreatedAt := created.Rooms[0].CreatedAt

	env.clock.Advance(time.Second)
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, player, nid, roomID, protocol.VLANModeAuto, "")
	orig := mustVLANList(t, host, nid)
	hostLease := vlanLeaseOf(orig, protocol.OwnerTypeHost, zeroVLANOwner)
	adminLease := vlanLeaseOf(orig, protocol.OwnerTypeMember, adminID)
	playerLease := vlanLeaseOf(orig, protocol.OwnerTypeMember, playerID)
	if hostLease == nil || hostLease.IP != "10.42.0.10" || adminLease == nil || adminLease.IP != "10.42.0.100" || playerLease == nil || playerLease.IP != "10.42.0.11" {
		t.Fatalf("initial leases wrong: %+v", orig.Leases)
	}
	if len(orig.Leases) != 3 {
		t.Fatalf("initial lease count = %d, want 3", len(orig.Leases))
	}

	// 添加第二个房间（用于冲突与删除断言）。
	room2 := reserveVLANRoom(t, host, nid, "次房间", "10.45.0.0/24", "10.45.0.10", "10.45.0.20", "", "")
	room2ID := room2.RoomID

	// 更新 #1：同一子网内改名称/池/静态范围（租约 IP 不变，重新按新规划判定合法性）。
	//  - host 的 auto 10.42.0.10 不在新池 .11-.15 → 删除；
	//  - player 的 auto 10.42.0.11 在新池 → 保留（IP/模式/时间戳不变）；
	//  - admin 的 static 10.42.0.100 在新静态范围 .100-.110 → 保留（时间戳不变）。
	env.clock.Advance(time.Second)
	updAt := env.clock.Now().Unix()
	upd := mustVLANUpdate(t, admin, nid, roomID, "改名房间", "10.42.0.0/24", "10.42.0.11", "10.42.0.15", "10.42.0.100", "10.42.0.110")
	if len(upd.Rooms) != 2 {
		t.Fatalf("after update rooms=%d", len(upd.Rooms))
	}
	r1 := vlanRoomByID(upd, roomID)
	if r1 == nil || r1.Name != "改名房间" || r1.Subnet != "10.42.0.0/24" || r1.PoolStart != "10.42.0.11" || r1.PoolEnd != "10.42.0.15" ||
		r1.StaticStart != "10.42.0.100" || r1.StaticEnd != "10.42.0.110" || r1.CreatedAt != roomCreatedAt || r1.UpdatedAt != updAt {
		t.Fatalf("updated room fields wrong: %+v", r1)
	}
	if vlanLeaseOf(upd, protocol.OwnerTypeHost, zeroVLANOwner) != nil {
		t.Fatalf("host auto lease not removed by room update: %+v", upd.Leases)
	}
	gotAdmin := vlanLeaseOf(upd, protocol.OwnerTypeMember, adminID)
	gotPlayer := vlanLeaseOf(upd, protocol.OwnerTypeMember, playerID)
	if gotAdmin == nil || *gotAdmin != *adminLease || gotPlayer == nil || *gotPlayer != *playerLease {
		t.Fatalf("valid leases changed by room update: admin=%+v player=%+v", gotAdmin, gotPlayer)
	}
	if len(upd.Leases) != 2 {
		t.Fatalf("after update leases=%d, want 2", len(upd.Leases))
	}
	// 事件广播：保留原有顺序，最终快照含 2 条租约。
	ev := waitVLANEvent(t, host, 2*time.Second, func(s protocol.VLANState) bool {
		r := vlanRoomByID(s, roomID)
		return len(s.Leases) == 2 && r != nil && r.Name == "改名房间"
	})
	if vlanRoomByID(ev, roomID) == nil {
		t.Fatalf("event snapshot missing updated room: %+v", ev)
	}
	// 被移除租约的 host 现在 LEASE_REQUEST → VLAN_NOT_JOINED。
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)

	// 失败更新（子网与 room2 重叠 / 名称与 room2 冲突 / 非法范围 / 非法名称）不改变任何状态（含租约与 updated_at）。
	beforeFail := mustVLANList(t, host, nid)
	env.clock.Advance(time.Second)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "改名房间", Subnet: "10.45.0.0/25", PoolStart: "10.45.0.11", PoolEnd: "10.45.0.15",
	}, protocol.CodeVLANSubnetConflict)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "次房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.11", PoolEnd: "10.42.0.15",
	}, protocol.CodeVLANRoomNameConflict)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "改名房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.15", PoolEnd: "10.42.0.11",
	}, protocol.CodeVLANInvalidRange)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "改名房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.0", PoolEnd: "10.42.0.15",
	}, protocol.CodeVLANInvalidRange)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "改名房间", Subnet: "10.42.0.1/24", PoolStart: "10.42.0.11", PoolEnd: "10.42.0.15",
	}, protocol.CodeVLANInvalidSubnet)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: roomID, Name: "", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.11", PoolEnd: "10.42.0.15",
	}, protocol.CodeBadRequest)
	if afterFail := mustVLANList(t, host, nid); !reflect.DeepEqual(afterFail, beforeFail) {
		t.Fatalf("failed room updates changed state:\nbefore=%+v\nafter=%+v", beforeFail, afterFail)
	}
	// 更新不存在的 room_id → VLAN_ROOM_NOT_FOUND（零 room_id 同样按不存在处理）。
	missingRoom := protocol.VLANRoomID{0xAA, 1, 2, 3, 4, 5, 6, 7}
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: missingRoom, Name: "x", Subnet: "10.46.0.0/24", PoolStart: "10.46.0.10", PoolEnd: "10.46.0.20",
	}, protocol.CodeVLANRoomNotFound)
	callErr(t, host, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{
		NetworkID: nid, RoomID: protocol.VLANRoomID{}, Name: "x", Subnet: "10.46.0.0/24", PoolStart: "10.46.0.10", PoolEnd: "10.46.0.20",
	}, protocol.CodeVLANRoomNotFound)

	// 更新 #2：移除静态范围（StaticStart/StaticEnd 空），自动池保持 .11-.15。
	// 未配置静态范围时静态允许 = 可用主机范围 − 自动池；admin 的 .100 不在自动池内 → 仍允许，保留。
	env.clock.Advance(time.Second)
	upd2At := env.clock.Now().Unix()
	upd2 := mustVLANUpdate(t, host, nid, roomID, "改名房间", "10.42.0.0/24", "10.42.0.11", "10.42.0.15", "", "")
	if gotA2 := vlanLeaseOf(upd2, protocol.OwnerTypeMember, adminID); gotA2 == nil || *gotA2 != *adminLease {
		t.Fatalf("static lease should remain allowed without explicit static range: %+v", upd2.Leases)
	}
	if got := vlanRoomByID(upd2, roomID); got == nil || got.UpdatedAt != upd2At || got.CreatedAt != roomCreatedAt || got.StaticStart != "" || got.StaticEnd != "" {
		t.Fatalf("second update room wrong: %+v", got)
	}
	// 更新 #3：把自动池扩为整个可用主机范围 .1-.254，静态允许集合为空 → admin 的 static .100 落入自动池 → 删除；
	// player 的 auto .11 仍在新池 → 保留。
	env.clock.Advance(time.Second)
	upd3 := mustVLANUpdate(t, host, nid, roomID, "改名房间", "10.42.0.0/24", "10.42.0.1", "10.42.0.254", "", "")
	if vlanLeaseOf(upd3, protocol.OwnerTypeMember, adminID) != nil {
		t.Fatalf("static lease should be removed when static allowed set is empty: %+v", upd3.Leases)
	}
	if lp := vlanLeaseOf(upd3, protocol.OwnerTypeMember, playerID); lp == nil || *lp != *playerLease {
		t.Fatalf("auto lease .11 should remain valid: %+v", lp)
	}
	if len(upd3.Leases) != 1 {
		t.Fatalf("after third update leases=%d, want 1", len(upd3.Leases))
	}
	// 更新 #4：更换子网为 10.44.0.0/24（池 10.44.0.11-.15）→ 旧 IP 10.42.0.11 不在新子网/新池 → 全部租约被校正删除。
	env.clock.Advance(time.Second)
	upd4At := env.clock.Now().Unix()
	upd4 := mustVLANUpdate(t, host, nid, roomID, "改网段房间", "10.44.0.0/24", "10.44.0.11", "10.44.0.15", "10.44.0.100", "10.44.0.105")
	if len(upd4.Leases) != 0 {
		t.Fatalf("subnet change should remove leases with old-subnet IPs: %+v", upd4.Leases)
	}
	if got := vlanRoomByID(upd4, roomID); got == nil || got.Subnet != "10.44.0.0/24" || got.CreatedAt != roomCreatedAt || got.UpdatedAt != upd4At {
		t.Fatalf("fourth update room wrong: %+v", got)
	}

	// 删除 room1：房间与其全部租约消失；room2 保留；再次删除 → VLAN_ROOM_NOT_FOUND。
	del := callOK[protocol.VLANState](t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID})
	if vlanRoomByID(del, roomID) != nil || len(vlanLeasesInRoom(del, roomID)) != 0 {
		t.Fatalf("room delete left data behind: %+v", del)
	}
	if len(del.Rooms) != 1 || del.Rooms[0].RoomID != room2ID {
		t.Fatalf("room delete affected other room: %+v", del.Rooms)
	}
	callErr(t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID}, protocol.CodeVLANRoomNotFound)
	callErr(t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: missingRoom}, protocol.CodeVLANRoomNotFound)
	callErr(t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid}, protocol.CodeVLANRoomNotFound)
	// 被删房间的租约持有者：LEASE_REQUEST → VLAN_NOT_JOINED；LEAVE → 幂等成功 no-op。
	callErr(t, player, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)
	if st := mustVLANLeave(t, player, nid, roomID); len(st.Rooms) != 1 || len(st.Leases) != 0 {
		t.Fatalf("leave after room delete = %+v", st)
	}
	// 删除最后一个房间后 rooms/leases 仍为 []。
	callOK[protocol.VLANState](t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: room2ID})
	resp, err := host.call(protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: nid})
	if err != nil || !resp.OK || !containsAll(string(resp.Data), `"rooms":[]`, `"leases":[]`) {
		t.Fatalf("empty after deleting all rooms: resp=%+v err=%v", resp, err)
	}
}

// ---- 权限矩阵 ----

func TestVLANPermissionsMatrix(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "perm-net")
	nid := vf.netID
	host := vf.host
	admin, _, _ := vf.addMember(t, "perm-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "perm-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guest, _, _ := vf.addMember(t, "perm-guest", "GuestPC", "访客", protocol.RoleGuest)

	room := reserveVLANRoom(t, host, nid, "主房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "", "")
	roomID := room.RoomID
	createReq := func(name, subnet string) *protocol.VLANRoomCreateRequest {
		return &protocol.VLANRoomCreateRequest{NetworkID: nid, Name: name, Subnet: subnet, PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"}
	}

	// 访客：只读可看；管理/加入/变更租约一律 FORBIDDEN；LEAVE 为幂等成功。
	if st := mustVLANList(t, guest, nid); len(st.Rooms) != 1 {
		t.Fatalf("guest read-only list = %+v", st)
	}
	callErr(t, guest, protocol.TypeVLANRoomCreate, createReq("g", "10.43.0.0/24"), protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{NetworkID: nid, RoomID: roomID, Name: "x", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.30"}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.30"}, protocol.CodeForbidden)
	if st := mustVLANLeave(t, guest, nid, roomID); len(st.Leases) != 0 || len(st.Rooms) != 1 {
		t.Fatalf("guest leave = %+v", st)
	}

	// 玩家：不可管理房间；可加入/变更/离开自己的租约。
	callErr(t, player, protocol.TypeVLANRoomCreate, createReq("p", "10.43.0.0/24"), protocol.CodeForbidden)
	callErr(t, player, protocol.TypeVLANRoomUpdate, &protocol.VLANRoomUpdateRequest{NetworkID: nid, RoomID: roomID, Name: "x", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20"}, protocol.CodeForbidden)
	callErr(t, player, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID}, protocol.CodeForbidden)
	if st := mustVLANList(t, player, nid); len(st.Rooms) != 1 {
		t.Fatalf("player list = %+v", st)
	}
	env.clock.Advance(time.Second)
	st := mustVLANJoin(t, player, nid, roomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); lp == nil {
		t.Fatal("player lease missing")
	}
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, player, nid, roomID, protocol.VLANModeStatic, "10.42.0.30")
	if len(st.Leases) != 1 || st.Leases[0].IP != "10.42.0.30" || st.Leases[0].Mode != protocol.VLANModeStatic {
		t.Fatalf("player lease change = %+v", st.Leases)
	}
	if st := mustVLANLeave(t, player, nid, roomID); len(st.Leases) != 0 {
		t.Fatalf("player leave = %+v", st)
	}

	// 管理员：可建/改/删房间，也可加入/变更/离开。
	adminRoomState := mustVLANRoom(t, admin, nid, "管理房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.20", "", "")
	var adminRoomID protocol.VLANRoomID
	for _, r := range adminRoomState.Rooms {
		if r.Name == "管理房间" {
			adminRoomID = r.RoomID
		}
	}
	if adminRoomID.IsZero() {
		t.Fatal("admin-created room missing")
	}
	mustVLANUpdate(t, admin, nid, adminRoomID, "管理房间改", "10.43.0.0/24", "10.43.0.10", "10.43.0.20", "", "")
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, admin, nid, adminRoomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, admin, nid, adminRoomID, protocol.VLANModeStatic, "10.43.0.30")
	if len(st.Leases) != 1 || st.Leases[0].IP != "10.43.0.30" || st.Leases[0].OwnerType != protocol.OwnerTypeMember {
		t.Fatalf("admin lease flow = %+v", st.Leases)
	}
	mustVLANLeave(t, admin, nid, adminRoomID)
	callOK[protocol.VLANState](t, admin, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: adminRoomID})

	// 房主：全部允许。
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); lp == nil || lp.OwnerID != zeroVLANOwner || lp.Mode != protocol.VLANModeAuto {
		t.Fatalf("host lease = %+v", st.Leases)
	}
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, host, nid, roomID, protocol.VLANModeStatic, "10.42.0.40")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); lp == nil || lp.IP != "10.42.0.40" {
		t.Fatalf("host lease change = %+v", st.Leases)
	}
	mustVLANLeave(t, host, nid, roomID)
	mustVLANUpdate(t, host, nid, roomID, "主房间改", "10.42.0.0/24", "10.42.0.10", "10.42.0.20", "", "")
	callOK[protocol.VLANState](t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID})
}

// ---- 加入/离开/租约语义 ----

func TestVLANJoinSemanticsAndGlobalSingleRoom(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "join-net")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "join-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "join-player", "PlayerPC", "玩家", protocol.RolePlayer)
	player2, _, player2ID := vf.addMember(t, "join-player2", "Player2PC", "玩家二", protocol.RolePlayer)
	guest, _, _ := vf.addMember(t, "join-guest", "GuestPC", "访客", protocol.RoleGuest)

	roomA := reserveVLANRoom(t, host, nid, "A房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.12", "10.42.0.100", "10.42.0.102")
	roomB := reserveVLANRoom(t, host, nid, "B房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.11", "10.43.0.100", "10.43.0.101")
	roomD := reserveVLANRoom(t, host, nid, "D房间", "10.46.0.0/24", "10.46.0.10", "10.46.0.11", "", "")
	roomAID, roomBID, roomDID := roomA.RoomID, roomB.RoomID, roomD.RoomID

	// 第二网络（同一房主连接可绑定多个网络）与房间 C。
	net2 := newNetworkID(t)
	createNetwork(t, host, net2, "join-net-2", "HostPC", "房主")
	roomC := reserveVLANRoom(t, host, net2, "C房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.12", "", "")
	roomCID := roomC.RoomID

	// 字段/格式校验（JOIN 判定顺序第 1 步）。
	randRoom := protocol.VLANRoomID{0xDE, 0xAD, 0xBE, 0xEF, 1, 2, 3, 4}
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: protocol.VLANRoomID{}, Mode: protocol.VLANModeAuto}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: "dhcp"}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: ""}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeAuto, RequestedIP: "10.42.0.100"}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeStatic}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.010"}, protocol.CodeBadRequest)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeStatic, RequestedIP: "fd00::1"}, protocol.CodeBadRequest)
	// 访客：字段合法时 FORBIDDEN（字段错误优先返回 BAD_REQUEST）。
	callErr(t, guest, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: "nope"}, protocol.CodeBadRequest)
	callErr(t, guest, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	// 房间不存在 → VLAN_ROOM_NOT_FOUND。
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: randRoom, Mode: protocol.VLANModeAuto}, protocol.CodeVLANRoomNotFound)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: randRoom, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.100"}, protocol.CodeVLANRoomNotFound)

	// 自动分配：最低空闲池地址；时间戳。
	env.clock.Advance(time.Second)
	join1At := env.clock.Now().Unix()
	st := mustVLANJoin(t, player, nid, roomAID, protocol.VLANModeAuto, "")
	lp := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID)
	if lp == nil || lp.IP != "10.42.0.10" || lp.Mode != protocol.VLANModeAuto || lp.OwnerType != protocol.OwnerTypeMember ||
		lp.RoomID != roomAID || lp.NetworkID != nid || lp.AssignedAt != join1At || lp.UpdatedAt != join1At {
		t.Fatalf("player auto lease wrong: %+v", lp)
	}

	// 幂等重复 JOIN：auto+auto 原租约/时间戳不变、不广播。
	drainVLANEvents(player)
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, player, nid, roomAID, protocol.VLANModeAuto, "")
	again := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID)
	if again == nil || *again != *lp {
		t.Fatalf("idempotent auto join changed lease: before=%+v after=%+v", lp, again)
	}
	player.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)

	// 已在本房间但以不同 mode 重复 JOIN → VLAN_ALREADY_JOINED。
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.100"}, protocol.CodeVLANAlreadyJoined)
	// 已在其他房间（同网络）→ VLAN_ALREADY_JOINED（租约不变）。
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)
	if cur := vlanLeaseOf(mustVLANList(t, player, nid), protocol.OwnerTypeMember, playerID); cur == nil || *cur != *lp {
		t.Fatalf("failed cross-room join changed lease: %+v", cur)
	}

	// 静态：显式静态范围；无效/冲突/幂等。
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeStatic, RequestedIP: "10.43.0.102"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeStatic, RequestedIP: "10.43.0.50"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeStatic, RequestedIP: "10.43.0.255"}, protocol.CodeVLANIPNotAllowed)
	env.clock.Advance(time.Second)
	staticAt := env.clock.Now().Unix()
	st = mustVLANJoin(t, player2, nid, roomBID, protocol.VLANModeStatic, "10.43.0.101")
	lp2 := vlanLeaseOf(st, protocol.OwnerTypeMember, player2ID)
	if lp2 == nil || lp2.IP != "10.43.0.101" || lp2.Mode != protocol.VLANModeStatic || lp2.AssignedAt != staticAt || lp2.UpdatedAt != staticAt {
		t.Fatalf("player2 static lease wrong: %+v", lp2)
	}
	// 静态幂等（相同 IP）与不同 IP / 不同 mode → ALREADY_JOINED。
	drainVLANEvents(player2)
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, player2, nid, roomBID, protocol.VLANModeStatic, "10.43.0.101")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, player2ID); got == nil || *got != *lp2 {
		t.Fatalf("idempotent static join changed lease: %+v", got)
	}
	player2.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeStatic, RequestedIP: "10.43.0.100"}, protocol.CodeVLANAlreadyJoined)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)

	// 静态占用冲突：另一参与者请求已被 offline/online 租约占用的 IP → VLAN_IP_CONFLICT。
	adminLeaseState := mustVLANJoin(t, admin, nid, roomDID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(adminLeaseState, protocol.OwnerTypeMember, adminID); lp == nil || lp.IP != "10.46.0.10" {
		t.Fatalf("admin auto lease in roomD wrong: %+v", lp)
	}
	// roomD 未配置静态范围：允许可用主机范围减去自动池（.10-.11）。
	callErr(t, admin, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeStatic, RequestedIP: "10.46.0.12"}, protocol.CodeVLANAlreadyJoined)
	// 释放 admin，重新用静态 .12 加入；随后 player 请求 .12 → CONFLICT。
	mustVLANLeave(t, admin, nid, roomDID)
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, admin, nid, roomDID, protocol.VLANModeStatic, "10.46.0.12")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); lp == nil || lp.IP != "10.46.0.12" || lp.Mode != protocol.VLANModeStatic {
		t.Fatalf("admin implicit-static lease wrong: %+v", lp)
	}
	callErr(t, admin, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)
	// player 仍在 roomA；先离开再测试隐含静态范围。
	mustVLANLeave(t, player, nid, roomAID)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeStatic, RequestedIP: "10.46.0.11"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeStatic, RequestedIP: "10.46.0.255"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeStatic, RequestedIP: "10.46.0.0"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomDID, Mode: protocol.VLANModeStatic, RequestedIP: "10.46.0.12"}, protocol.CodeVLANIPConflict)
	st = mustVLANJoin(t, player, nid, roomDID, protocol.VLANModeStatic, "10.46.0.254")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); lp == nil || lp.IP != "10.46.0.254" || lp.Mode != protocol.VLANModeStatic {
		t.Fatalf("player implicit-static .254 lease wrong: %+v", lp)
	}
	// 自动池地址被占用后仍按 auto 最低空闲地址分配（.10 已被 admin 旧租约释放，.11 空闲 → .10）。
	mustVLANLeave(t, admin, nid, roomDID)
	st = mustVLANJoin(t, admin, nid, roomDID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); lp == nil || lp.IP != "10.46.0.10" || lp.Mode != protocol.VLANModeAuto {
		t.Fatalf("admin rejoin auto lease wrong: %+v", lp)
	}

	// 全局单房间（跨网络，房主零 owner_id 同一主体）：host 在 net2/roomC 持有租约时不可加入 net1 任一房间。
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, host, net2, roomCID, protocol.VLANModeAuto, "")
	hostLease := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if hostLease == nil || hostLease.IP != "10.42.0.10" || hostLease.NetworkID != net2 || hostLease.RoomID != roomCID {
		t.Fatalf("host lease in net2 roomC wrong: %+v", hostLease)
	}
	callErr(t, host, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)
	callErr(t, host, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)
	callErr(t, host, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: net2, RoomID: roomCID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.101"}, protocol.CodeVLANAlreadyJoined)
	// 失败的跨房间/变更 JOIN 不改变原租约。
	if got := vlanLeaseOf(mustVLANList(t, host, net2), protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != *hostLease {
		t.Fatalf("host lease changed after failed joins: %+v", got)
	}

	// host 离开 roomC 后加入 net1 roomA：auto 跳过已占用 .10（player 已离开，实为空闲 → .10）。
	mustVLANLeave(t, host, net2, roomCID)
	st = mustVLANJoin(t, host, nid, roomAID, protocol.VLANModeAuto, "")
	hostA := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if hostA == nil || hostA.IP != "10.42.0.10" || hostA.NetworkID != nid || hostA.RoomID != roomAID {
		t.Fatalf("host lease in roomA wrong: %+v", hostA)
	}
	// 已在 roomA auto：JOIN static → ALREADY_JOINED；JOIN roomB → ALREADY_JOINED。
	callErr(t, host, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomAID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.101"}, protocol.CodeVLANAlreadyJoined)
	callErr(t, host, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomBID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANAlreadyJoined)
	mustVLANLeave(t, host, nid, roomAID)
	// 静态重复加入幂等：host 以 static .102 加入 roomA 后再次同 IP → 成功且时间戳不变。
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, host, nid, roomAID, protocol.VLANModeStatic, "10.42.0.102")
	hostStatic := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if hostStatic == nil || hostStatic.IP != "10.42.0.102" || hostStatic.Mode != protocol.VLANModeStatic {
		t.Fatalf("host static lease wrong: %+v", hostStatic)
	}
	env.clock.Advance(time.Second)
	st = mustVLANJoin(t, host, nid, roomAID, protocol.VLANModeStatic, "10.42.0.102")
	if got := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != *hostStatic {
		t.Fatalf("idempotent static join changed host lease: %+v", got)
	}
}

// ---- 自动池耗尽与容量上限 ----

func TestVLANAutoPoolExhaustionAndOfflineRetention(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "pool-net")
	nid := vf.netID
	host := vf.host
	admin, adminIdent, adminID := vf.addMember(t, "pool-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "pool-player", "PlayerPC", "玩家", protocol.RolePlayer)
	player2, _, player2ID := vf.addMember(t, "pool-player2", "Player2PC", "玩家二", protocol.RolePlayer)
	player3, _, player3ID := vf.addMember(t, "pool-player3", "Player3PC", "玩家三", protocol.RolePlayer)
	_ = adminIdent
	_ = player2ID

	// /29：可用主机 .1-.6；自动池只有 3 个地址 .1-.3。未配置静态范围 → 静态允许 .4-.6。
	room := reserveVLANRoom(t, host, nid, "小池房间", "10.50.0.0/29", "10.50.0.1", "10.50.0.3", "", "")
	roomID := room.RoomID

	env.clock.Advance(time.Second)
	if st := mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, ""); vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner).IP != "10.50.0.1" {
		t.Fatalf("host auto ip wrong: %+v", st.Leases)
	}
	env.clock.Advance(time.Second)
	if st := mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeAuto, ""); vlanLeaseOf(st, protocol.OwnerTypeMember, adminID).IP != "10.50.0.2" {
		t.Fatalf("admin auto ip wrong: %+v", st.Leases)
	}
	// 静态地址（不在自动池内）即使自动池尚未满也可分配。
	env.clock.Advance(time.Second)
	if st := mustVLANJoin(t, player, nid, roomID, protocol.VLANModeStatic, "10.50.0.4"); vlanLeaseOf(st, protocol.OwnerTypeMember, playerID).IP != "10.50.0.4" {
		t.Fatalf("player static ip wrong: %+v", st.Leases)
	}
	// /29 自动池无静态范围时：网络地址/广播地址/池内地址均不可静态分配。
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.50.0.0"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.50.0.7"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.50.0.1"}, protocol.CodeVLANIPNotAllowed)
	// 请求已被占用的静态地址 → VLAN_IP_CONFLICT。
	callErr(t, player2, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.50.0.4"}, protocol.CodeVLANIPConflict)

	// 自动池 .1-.3：.1 host、.2 admin、.3 空闲 → player2 得 .3；再请求 auto → 池耗尽。
	st := mustVLANJoin(t, player2, nid, roomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, player2ID); lp == nil || lp.IP != "10.50.0.3" {
		t.Fatalf("player2 auto ip wrong: %+v", lp)
	}
	callErr(t, player3, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANPoolExhausted)

	// 离线保留占用：admin 断线后其 .2 仍被保留，不能重新分配。
	_ = admin.conn.CloseWithError(0, "admin offline")
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		net := env.srv.networks[nid]
		return net != nil && net.members[adminID] != nil && net.members[adminID].conn == nil
	})
	callErr(t, player3, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANPoolExhausted)
	if lp := vlanLeaseOf(mustVLANList(t, host, nid), protocol.OwnerTypeMember, adminID); lp == nil || lp.IP != "10.50.0.2" {
		t.Fatalf("offline admin lease lost: %+v", lp)
	}

	// host 离开释放 .1 → 新成员自动分配得到最小空闲 .1（跳过离线保留的 .2 与已占用的 .3）。
	mustVLANLeave(t, host, nid, roomID)
	st = mustVLANJoin(t, player3, nid, roomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, player3ID); lp == nil || lp.IP != "10.50.0.1" {
		t.Fatalf("player3 auto ip after host leave wrong: %+v", lp)
	}
	// 池再次耗尽。
	player4, _, _ := vf.addMember(t, "pool-player4", "Player4PC", "玩家四", protocol.RolePlayer)
	callErr(t, player4, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANPoolExhausted)

	// 自动池覆盖全部可用主机的 /29：房间可建，但任何静态请求都 VLAN_IP_NOT_ALLOWED。
	roomF := reserveVLANRoom(t, host, nid, "全覆盖房间", "10.51.0.0/29", "10.51.0.1", "10.51.0.6", "", "")
	for _, ip := range []string{"10.51.0.1", "10.51.0.5", "10.51.0.6"} {
		callErr(t, player4, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomF.RoomID, Mode: protocol.VLANModeStatic, RequestedIP: ip}, protocol.CodeVLANIPNotAllowed)
	}
	st = mustVLANJoin(t, host, nid, roomF.RoomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); lp == nil || lp.RoomID != roomF.RoomID || lp.IP != "10.51.0.1" {
		t.Fatalf("host auto in full-coverage room wrong: %+v", lp)
	}
}

func TestVLANLeaseLimitAndRoomLimitOverride(t *testing.T) {
	cap2 := protocol.DefaultVLANCapability()
	cap2.MaxLeasesPerRoom = 2
	cap2.MaxRoomsPerNetwork = 1
	env := newTestEnvOpts(t, nil, func(o *Options) { o.VLANCapability = &cap2 })
	vf := setupVLANFixture(t, env, "limit-net")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "limit-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "limit-player", "PlayerPC", "玩家", protocol.RolePlayer)
	player2, _, _ := vf.addMember(t, "limit-player2", "Player2PC", "玩家二", protocol.RolePlayer)

	room := reserveVLANRoom(t, host, nid, "容量房间", "10.60.0.0/24", "10.60.0.10", "10.60.0.20", "10.60.0.100", "10.60.0.120")
	roomID := room.RoomID
	// 通告的 max_rooms_per_network=1 被强制：第 2 个房间 → VLAN_ROOM_LIMIT。
	callErr(t, host, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{
		NetworkID: nid, Name: "第二房间", Subnet: "10.61.0.0/24", PoolStart: "10.61.0.10", PoolEnd: "10.61.0.20",
	}, protocol.CodeVLANRoomLimit)

	env.clock.Advance(time.Second)
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	st := mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeAuto, "")
	if len(st.Leases) != 2 {
		t.Fatalf("leases=%d, want 2", len(st.Leases))
	}
	// 达到 max_leases_per_room=2：新参与者加入 → VLAN_LEASE_LIMIT（即使自动池仍有空闲）。
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANLeaseLimit)
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.60.0.105"}, protocol.CodeVLANLeaseLimit)
	// 已有租约的幂等重复 JOIN 不新增租约 → 仍成功（不受上限影响）。
	env.clock.Advance(time.Second)
	origHost := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if got := vlanLeaseOf(mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, ""), protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != *origHost {
		t.Fatalf("idempotent join at lease limit changed lease: %+v", got)
	}
	// admin 离线后其租约仍计数（含离线保留）。
	_ = admin.conn.CloseWithError(0, "offline admin")
	eventually(t, 2*time.Second, func() bool {
		env.srv.mu.Lock()
		defer env.srv.mu.Unlock()
		n := env.srv.networks[nid]
		return n != nil && n.members[adminID] != nil && n.members[adminID].conn == nil
	})
	callErr(t, player, protocol.TypeVLANJoin, &protocol.VLANJoinRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANLeaseLimit)
	// host 离开释放一个租约 → player 加入成功（最低空闲自动池地址 .12：.10 已释放？host .10 释放、admin .11 保留 → .10）。
	mustVLANLeave(t, host, nid, roomID)
	st = mustVLANJoin(t, player, nid, roomID, protocol.VLANModeAuto, "")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); lp == nil || lp.IP != "10.60.0.10" {
		t.Fatalf("player lease after host leave wrong: %+v", lp)
	}
	if len(st.Leases) != 2 {
		t.Fatalf("leases=%d, want 2", len(st.Leases))
	}
	// 上限不影响已有租约的 LEASE_REQUEST（租约数不变）。
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, player, nid, roomID, protocol.VLANModeStatic, "10.60.0.120")
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); lp == nil || lp.IP != "10.60.0.120" || lp.Mode != protocol.VLANModeStatic {
		t.Fatalf("lease request at limit wrong: %+v", lp)
	}
	// 新成员仍受上限限制。
	_ = player2
	callErr(t, player, protocol.TypeVLANRoomCreate, &protocol.VLANRoomCreateRequest{NetworkID: nid, Name: "x", Subnet: "10.61.0.0/24", PoolStart: "10.61.0.10", PoolEnd: "10.61.0.20"}, protocol.CodeForbidden)
}

func TestVLANLeaseRequestTransitionsAndIdempotency(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "lease-net")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "lease-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	player, _, playerID := vf.addMember(t, "lease-player", "PlayerPC", "玩家", protocol.RolePlayer)
	guest, _, _ := vf.addMember(t, "lease-guest", "GuestPC", "访客", protocol.RoleGuest)

	// 自动池仅 .10/.11；显式静态范围 .100-.110。
	room := reserveVLANRoom(t, host, nid, "租约房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.11", "10.42.0.100", "10.42.0.110")
	roomID := room.RoomID
	randRoom := protocol.VLANRoomID{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}

	env.clock.Advance(time.Second)
	t1 := env.clock.Now().Unix()
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	mustVLANJoin(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	mustVLANJoin(t, player, nid, roomID, protocol.VLANModeStatic, "10.42.0.101")
	base := mustVLANList(t, host, nid)
	hostLease := vlanLeaseOf(base, protocol.OwnerTypeHost, zeroVLANOwner)
	if hostLease == nil || hostLease.IP != "10.42.0.10" || hostLease.AssignedAt != t1 || hostLease.UpdatedAt != t1 {
		t.Fatalf("base host lease wrong: %+v", hostLease)
	}

	// 字段校验优先于角色/租约状态：mode 非法/auto 带 IP/static 缺 IP 或非规范 → BAD_REQUEST。
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: "x"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto, RequestedIP: "10.42.0.100"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.010"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "fd00::1"}, protocol.CodeBadRequest)
	// 访客 → FORBIDDEN（先于 NOT_JOINED）。
	callErr(t, guest, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeForbidden)
	callErr(t, guest, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.102"}, protocol.CodeForbidden)
	// 非访客但未持有该房间租约 → VLAN_NOT_JOINED（不存在/零 room_id 同样如此）。
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: randRoom, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: protocol.VLANRoomID{}, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)

	// auto→auto 幂等：不变更、不广播（updated_at 不刷新）。
	drainVLANEvents(host)
	env.clock.Advance(time.Second)
	st := mustVLANLeaseRequest(t, host, nid, roomID, protocol.VLANModeAuto, "")
	if got := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != *hostLease {
		t.Fatalf("auto->auto lease request not idempotent: %+v", got)
	}
	host.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)

	// 静态范围校验：池内/范围外/广播 → VLAN_IP_NOT_ALLOWED（admin 持 static .100）。
	callErr(t, admin, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.10"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, admin, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.111"}, protocol.CodeVLANIPNotAllowed)
	callErr(t, admin, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.255"}, protocol.CodeVLANIPNotAllowed)
	// 占用冲突：admin 请求 player 的 .101 → VLAN_IP_CONFLICT，租约不变。
	beforeConflict := mustVLANList(t, admin, nid)
	callErr(t, admin, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeStatic, RequestedIP: "10.42.0.101"}, protocol.CodeVLANIPConflict)
	if after := mustVLANList(t, admin, nid); !reflect.DeepEqual(after, beforeConflict) {
		t.Fatalf("conflicting lease request changed state: %+v", after)
	}

	// 静态→其他静态：admin .100 → .106，assigned_at 保持、updated_at 刷新、原 .100 释放。
	env.clock.Advance(time.Second)
	tChanged := env.clock.Now().Unix()
	origAdmin := vlanLeaseOf(base, protocol.OwnerTypeMember, adminID)
	st = mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.106")
	gotAdmin := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID)
	if gotAdmin == nil || gotAdmin.IP != "10.42.0.106" || gotAdmin.Mode != protocol.VLANModeStatic || gotAdmin.AssignedAt != origAdmin.AssignedAt || gotAdmin.UpdatedAt != tChanged {
		t.Fatalf("admin static->static lease wrong: %+v (orig %+v)", gotAdmin, origAdmin)
	}
	if l := vlanLeasesInRoom(st, roomID); len(l) != 3 {
		t.Fatalf("lease count changed on lease request: %d", len(l))
	}
	// 静态幂等（相同 IP）不刷新 updated_at、不广播。
	drainVLANEvents(admin)
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.106")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); got == nil || *got != *gotAdmin {
		t.Fatalf("static idempotent lease request changed lease: %+v", got)
	}
	admin.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)

	// auto→static：host .10 → .100（admin 已释放，合法空闲）；原自动地址 .10 释放。
	env.clock.Advance(time.Second)
	tHostStatic := env.clock.Now().Unix()
	st = mustVLANLeaseRequest(t, host, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	gotHost := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if gotHost == nil || gotHost.IP != "10.42.0.100" || gotHost.Mode != protocol.VLANModeStatic || gotHost.AssignedAt != t1 || gotHost.UpdatedAt != tHostStatic {
		t.Fatalf("host auto->static lease wrong: %+v", gotHost)
	}

	// static→auto：player .101 → 自动池最小空闲 .10；管理员仍在 static .106。
	env.clock.Advance(time.Second)
	tPlayerAuto := env.clock.Now().Unix()
	st = mustVLANLeaseRequest(t, player, nid, roomID, protocol.VLANModeAuto, "")
	gotPlayer := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID)
	origPlayer := vlanLeaseOf(base, protocol.OwnerTypeMember, playerID)
	if gotPlayer == nil || gotPlayer.IP != "10.42.0.10" || gotPlayer.Mode != protocol.VLANModeAuto || gotPlayer.AssignedAt != origPlayer.AssignedAt || gotPlayer.UpdatedAt != tPlayerAuto {
		t.Fatalf("player static->auto lease wrong: %+v", gotPlayer)
	}
	// admin static→auto：自动池仅剩 .11 → 得 .11。
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeAuto, "")
	gotAdmin = vlanLeaseOf(st, protocol.OwnerTypeMember, adminID)
	if gotAdmin == nil || gotAdmin.IP != "10.42.0.11" || gotAdmin.Mode != protocol.VLANModeAuto || gotAdmin.AssignedAt != origAdmin.AssignedAt {
		t.Fatalf("admin static->auto lease wrong: %+v", gotAdmin)
	}

	// 自动池 .10/.11 均被占用：host（static .100）切换 auto → VLAN_POOL_EXHAUSTED，租约保持 static .100。
	env.clock.Advance(time.Second)
	beforeExhaust := mustVLANList(t, host, nid)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANPoolExhausted)
	if after := mustVLANList(t, host, nid); !reflect.DeepEqual(after, beforeExhaust) {
		t.Fatalf("pool-exhausted lease request changed state: %+v", after)
	}

	// 自己当前占用的静态 IP 可复用（视为同一目标）→ 幂等；切换后旧 IP 释放可被他人占用。
	mustVLANLeave(t, host, nid, roomID)
	callErr(t, host, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)
	env.clock.Advance(time.Second)
	st = mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeStatic, "10.42.0.100")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); got == nil || got.IP != "10.42.0.100" || got.Mode != protocol.VLANModeStatic {
		t.Fatalf("admin auto->static .100 wrong: %+v", got)
	}
	// admin 释放了 .11；player 从 auto .10 → static .101（player 自己的旧静态地址，早已释放）可分配。
	st = mustVLANLeaseRequest(t, player, nid, roomID, protocol.VLANModeStatic, "10.42.0.101")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, playerID); got == nil || got.IP != "10.42.0.101" || got.Mode != protocol.VLANModeStatic {
		t.Fatalf("player auto->static .101 wrong: %+v", got)
	}
	// .10 现已空闲；另一个自动请求的参与者可得 .10（admin 改为 static 后可切回 auto 得 .10，而非 .11）。
	st = mustVLANLeaseRequest(t, admin, nid, roomID, protocol.VLANModeAuto, "")
	if got := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); got == nil || got.IP != "10.42.0.10" || got.Mode != protocol.VLANModeAuto {
		t.Fatalf("admin static->auto lowest-free wrong: %+v", got)
	}

	// 删除房间后原持有者 LEASE_REQUEST → VLAN_NOT_JOINED；LEAVE → 幂等成功。
	callOK[protocol.VLANState](t, host, protocol.TypeVLANRoomDelete, &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: roomID})
	callErr(t, admin, protocol.TypeVLANLeaseRequest, &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: roomID, Mode: protocol.VLANModeAuto}, protocol.CodeVLANNotJoined)
	if st := mustVLANLeave(t, admin, nid, roomID); len(st.Rooms) != 0 || len(st.Leases) != 0 {
		t.Fatalf("leave after room delete = %+v", st)
	}
}

func TestVLANLeaveIdempotencyAndEvents(t *testing.T) {
	env := newTestEnv(t, nil)
	vf := setupVLANFixture(t, env, "leave-net")
	nid := vf.netID
	host := vf.host
	admin, _, adminID := vf.addMember(t, "leave-admin", "AdminPC", "管理员", protocol.RoleAdmin)
	guest, _, _ := vf.addMember(t, "leave-guest", "GuestPC", "访客", protocol.RoleGuest)

	room := reserveVLANRoom(t, host, nid, "离开房间", "10.42.0.0/24", "10.42.0.10", "10.42.0.12", "", "")
	room2 := reserveVLANRoom(t, host, nid, "另一房间", "10.43.0.0/24", "10.43.0.10", "10.43.0.12", "", "")
	roomID, room2ID := room.RoomID, room2.RoomID
	randRoom := protocol.VLANRoomID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28}

	env.clock.Advance(time.Second)
	hostJoinAt := env.clock.Now().Unix()
	mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	env.clock.Advance(time.Second)
	mustVLANJoin(t, admin, nid, room2ID, protocol.VLANModeAuto, "")

	// 释放：租约删除、返回最新快照、广播给通告 "vlan" 的已绑定在线会话（含触发者与未加入的 admin/guest 视角）。
	drainVLANEvents(host)
	drainVLANEvents(admin)
	drainVLANEvents(guest)
	st := mustVLANLeave(t, host, nid, roomID)
	if vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner) != nil || len(st.Leases) != 1 {
		t.Fatalf("host leave state = %+v", st.Leases)
	}
	if lp := vlanLeaseOf(st, protocol.OwnerTypeMember, adminID); lp == nil || lp.RoomID != room2ID {
		t.Fatalf("admin's lease in another room must be untouched: %+v", lp)
	}
	for name, c := range map[string]*testClient{"host": host, "admin": admin, "guest": guest} {
		ev := waitVLANEvent(t, c, 2*time.Second, func(s protocol.VLANState) bool {
			return vlanLeaseOf(s, protocol.OwnerTypeHost, zeroVLANOwner) == nil && len(s.Leases) == 1
		})
		if ev.NetworkID != nid {
			t.Fatalf("%s event network_id = %s", name, ev.NetworkID)
		}
	}

	// 幂等 no-op：再次 LEAVE / 从未加入的房间 / 不存在的房间 / 零 room_id / 访客 LEAVE → 成功且不广播。
	for _, tc := range []struct {
		name string
		c    *testClient
		rid  protocol.VLANRoomID
	}{
		{"repeat_leave", host, roomID},
		{"never_joined_room", host, room2ID},
		{"missing_room", host, randRoom},
		{"zero_room_id", host, protocol.VLANRoomID{}},
		{"guest_leave", guest, roomID},
		{"guest_leave_missing", guest, randRoom},
		{"admin_leave_other_room", admin, roomID}, // admin 的租约在 room2，对 room 无租约 → no-op
	} {
		t.Run(tc.name, func(t *testing.T) {
			drainVLANEvents(host)
			drainVLANEvents(admin)
			before := mustVLANList(t, tc.c, nid)
			after := mustVLANLeave(t, tc.c, nid, tc.rid)
			if !reflect.DeepEqual(after, mustVLANList(t, tc.c, nid)) {
				t.Fatalf("leave no-op changed state: %+v -> %+v", before, after)
			}
			if len(after.Leases) != 1 || after.Leases[0].OwnerID != adminID {
				t.Fatalf("leave no-op state unexpected: %+v", after.Leases)
			}
			tc.c.expectNoEvent(protocol.TypeEventVLANState, 150*time.Millisecond)
		})
	}
	// admin 离开 room2 → 租约清空、广播（所有租约消失）。
	drainVLANEvents(host)
	st = mustVLANLeave(t, admin, nid, room2ID)
	if len(st.Leases) != 0 {
		t.Fatalf("admin leave left leases: %+v", st.Leases)
	}
	waitVLANEvent(t, host, 2*time.Second, func(s protocol.VLANState) bool { return len(s.Leases) == 0 })

	// 离开后可重新加入同一房间；被释放的 IP 可再次分配（时间戳为新的加入时间）。
	env.clock.Advance(5 * time.Second)
	rejoinAt := env.clock.Now().Unix()
	st = mustVLANJoin(t, host, nid, roomID, protocol.VLANModeAuto, "")
	lp := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner)
	if lp == nil || lp.IP != "10.42.0.10" || lp.AssignedAt != rejoinAt || lp.UpdatedAt != rejoinAt || rejoinAt == hostJoinAt {
		t.Fatalf("host rejoin lease wrong: %+v", lp)
	}
	st = mustVLANLeave(t, host, nid, room2ID) // 未加入 room2（room2 无自己租约）→ no-op，不影响 room 租约
	if got := vlanLeaseOf(st, protocol.OwnerTypeHost, zeroVLANOwner); got == nil || *got != *lp {
		t.Fatalf("leave of other room released own lease: %+v", got)
	}
}
