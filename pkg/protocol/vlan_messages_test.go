package protocol

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestVLANMessageTypeAllocation(t *testing.T) {
	wantNumbers := map[MessageType]uint8{
		TypeCapabilityQuery:  0x20,
		TypeVLANRoomList:     0x21,
		TypeVLANRoomCreate:   0x22,
		TypeVLANRoomUpdate:   0x23,
		TypeVLANRoomDelete:   0x24,
		TypeVLANJoin:         0x25,
		TypeVLANLeave:        0x26,
		TypeVLANLeaseRequest: 0x27,
		TypeEventVLANState:   0x48,
	}
	wantNames := map[MessageType]string{
		TypeCapabilityQuery:  "CAPABILITY_QUERY",
		TypeVLANRoomList:     "VLAN_ROOM_LIST",
		TypeVLANRoomCreate:   "VLAN_ROOM_CREATE",
		TypeVLANRoomUpdate:   "VLAN_ROOM_UPDATE",
		TypeVLANRoomDelete:   "VLAN_ROOM_DELETE",
		TypeVLANJoin:         "VLAN_JOIN",
		TypeVLANLeave:        "VLAN_LEAVE",
		TypeVLANLeaseRequest: "VLAN_LEASE_REQUEST",
		TypeEventVLANState:   "EVENT_VLAN_STATE",
	}
	seen := map[uint8]string{}
	for mt, num := range wantNumbers {
		if uint8(mt) != num {
			t.Errorf("%s = 0x%02X, want 0x%02X", mt, uint8(mt), num)
		}
		if prev, dup := seen[uint8(mt)]; dup {
			t.Errorf("type 0x%02X reused by %s and %s", uint8(mt), prev, mt)
		}
		seen[uint8(mt)] = mt.String()
		if got := mt.String(); got != wantNames[mt] {
			t.Errorf("%s.String() = %q, want %q", mt, got, wantNames[mt])
		}
		if mt == TypeEventVLANState {
			if !mt.IsEvent() || mt.IsRequest() || mt.ResponseType() != 0 {
				t.Errorf("EVENT_VLAN_STATE must be an event without response type")
			}
			continue
		}
		if !mt.IsRequest() || mt.IsEvent() || mt.IsResponse() {
			t.Errorf("%s must be a request type", mt)
		}
		if mt.ResponseType() != MessageType(uint8(mt)|0x80) {
			t.Errorf("%s response type mismatch", mt)
		}
		if got, want := mt.ResponseType().String(), "RESPONSE_"+wantNames[mt]; got != want {
			t.Errorf("%s response name = %q, want %q", mt, got, want)
		}
	}
	// 冻结的既有类型编号未被挤压（抽查）。
	if TypePing != 0x1F || TypeEventInviteState != 0x47 || TypeStreamHello != 0xC0 {
		t.Fatal("existing frozen message type numbers changed")
	}
	if TypeVLANJoin.ResponseType() != 0xA5 {
		t.Fatalf("VLAN_JOIN response type = 0x%02X, want 0xA5", uint8(TypeVLANJoin.ResponseType()))
	}
}

func TestVLANMessageJSONRoundTrips(t *testing.T) {
	netID := vlanTestNetworkID()
	roomID := vlanTestRoomID(1)
	room := vlanTestRoom(1)
	lease := VLANLease{NetworkID: netID, RoomID: roomID, OwnerType: OwnerTypeMember, OwnerID: vlanTestMemberID(0x40),
		IP: "10.42.0.10", Mode: VLANModeAuto, AssignedAt: 1800000001, UpdatedAt: 1800000002}
	state := VLANState{NetworkID: netID, Rooms: []VLANRoom{room}, Leases: []VLANLease{lease}}

	reqCases := []struct {
		typ MessageType
		req any
	}{
		{TypeCapabilityQuery, &CapabilityQueryRequest{RequestHeader: RequestHeader{ID: 1}}},
		{TypeVLANRoomList, &VLANRoomListRequest{RequestHeader: RequestHeader{ID: 2}, NetworkID: netID}},
		{TypeVLANRoomCreate, &VLANRoomCreateRequest{RequestHeader: RequestHeader{ID: 3}, NetworkID: netID,
			Name: "游戏房间", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.10", PoolEnd: "10.42.0.99", StaticStart: "10.42.0.100", StaticEnd: "10.42.0.200"}},
		{TypeVLANRoomUpdate, &VLANRoomUpdateRequest{RequestHeader: RequestHeader{ID: 4}, NetworkID: netID, RoomID: roomID,
			Name: "游戏房间2", Subnet: "10.42.0.0/24", PoolStart: "10.42.0.20", PoolEnd: "10.42.0.99"}},
		{TypeVLANRoomDelete, &VLANRoomDeleteRequest{RequestHeader: RequestHeader{ID: 5}, NetworkID: netID, RoomID: roomID}},
		{TypeVLANJoin, &VLANJoinRequest{RequestHeader: RequestHeader{ID: 6}, NetworkID: netID, RoomID: roomID, Mode: VLANModeAuto}},
		{TypeVLANJoin, &VLANJoinRequest{RequestHeader: RequestHeader{ID: 7}, NetworkID: netID, RoomID: roomID, Mode: VLANModeStatic, RequestedIP: "10.42.0.150"}},
		{TypeVLANLeave, &VLANLeaveRequest{RequestHeader: RequestHeader{ID: 8}, NetworkID: netID, RoomID: roomID}},
		{TypeVLANLeaseRequest, &VLANLeaseRequest{RequestHeader: RequestHeader{ID: 9}, NetworkID: netID, RoomID: roomID, Mode: VLANModeStatic, RequestedIP: "10.42.0.151"}},
	}
	for _, tc := range reqCases {
		frame, err := RequestFrame(tc.typ, tc.req)
		if err != nil {
			t.Fatalf("RequestFrame(%s): %v", tc.typ, err)
		}
		if frame.Type != tc.typ {
			t.Errorf("frame type = %s, want %s", frame.Type, tc.typ)
		}
		dst := reflect.New(reflect.TypeOf(tc.req).Elem()).Interface()
		if err := DecodePayload(frame, dst); err != nil {
			t.Fatalf("DecodePayload(%s): %v", tc.typ, err)
		}
		if !reflect.DeepEqual(dst, tc.req) {
			t.Errorf("%s roundtrip mismatch:\n got %+v\nwant %+v", tc.typ, dst, tc.req)
		}
	}
	// RoomConfig 辅助与请求字段一致。
	cr := reqCases[2].req.(*VLANRoomCreateRequest)
	if got := cr.Config(); got.Name != cr.Name || got.Subnet != cr.Subnet || got.StaticEnd != cr.StaticEnd {
		t.Errorf("create.Config mismatch: %+v", got)
	}
	ur := reqCases[3].req.(*VLANRoomUpdateRequest)
	if got := ur.Config(); got.Name != ur.Name || got.PoolEnd != ur.PoolEnd || got.StaticStart != "" {
		t.Errorf("update.Config mismatch: %+v", got)
	}
	// 可选 static 字段在缺省时省略。
	raw, _ := json.Marshal(reqCases[3].req)
	if strings.Contains(string(raw), "static_start") || strings.Contains(string(raw), "static_end") {
		t.Errorf("update request with absent static range must omit fields: %s", raw)
	}

	// 成功响应 data 均为 VLANState；事件载荷为同一结构（类型别名）。
	for _, mt := range []MessageType{TypeVLANRoomList, TypeVLANRoomCreate, TypeVLANRoomUpdate, TypeVLANRoomDelete, TypeVLANJoin, TypeVLANLeave, TypeVLANLeaseRequest} {
		frame, err := OKFrame(mt, 42, state)
		if err != nil {
			t.Fatalf("OKFrame(%s): %v", mt, err)
		}
		resp, err := ParseResponse(frame)
		if err != nil {
			t.Fatalf("ParseResponse(%s): %v", mt, err)
		}
		got, err := DataAs[VLANState](resp)
		if err != nil {
			t.Fatalf("DataAs[VLANState](%s): %v", mt, err)
		}
		if !reflect.DeepEqual(got, state) {
			t.Errorf("%s response data mismatch: %+v", mt, got)
		}
	}
	eventJSON, err := json.Marshal(VLANStateEvent(state))
	if err != nil {
		t.Fatal(err)
	}
	var back VLANState
	if err := json.Unmarshal(eventJSON, &back); err != nil || !reflect.DeepEqual(back, state) {
		t.Fatalf("VLANStateEvent roundtrip: %+v %v", back, err)
	}
	for _, key := range []string{`"network_id":"00112233445566778899aabbccddeeff"`, `"room_id":"0102030405060708"`,
		`"owner_type":"member"`, `"owner_id":"404142434445464748494a4b4c4d4e4f"`, `"ip":"10.42.0.10"`, `"mode":"auto"`,
		`"assigned_at":1800000001`, `"updated_at":1800000002`} {
		if !strings.Contains(string(eventJSON), key) {
			t.Errorf("VLANState JSON missing %s: %s", key, eventJSON)
		}
	}
	// 房主租约 owner_id 输出为全零 32 hex。
	hostLease := lease
	hostLease.OwnerType, hostLease.OwnerID = OwnerTypeHost, MemberID{}
	rawLease, _ := json.Marshal(hostLease)
	if !strings.Contains(string(rawLease), `"owner_id":"00000000000000000000000000000000"`) {
		t.Errorf("host lease JSON = %s", rawLease)
	}
}

func TestCapabilityHelloCompatibility(t *testing.T) {
	// 旧服务端 SERVER_HELLO JSON（无 capabilities/vlan）→ 新客户端结构解码得到 nil，据此判定不支持。
	oldHello := `{"protocol":2,"nonce":"0000000000000000000000000000000000000000000000000000000000000001","server_time":1800000000,"server_name":"old","limits":{"max_networks":16}}`
	var sh ServerHelloData
	if err := json.Unmarshal([]byte(oldHello), &sh); err != nil {
		t.Fatal(err)
	}
	if sh.Protocol != 2 || sh.Capabilities != nil || sh.VLAN != nil || HasCapability(sh.Capabilities, CapabilityVLAN) {
		t.Fatalf("old server hello decoded unexpectedly: %+v", sh)
	}
	// 新服务端 SERVER_HELLO JSON → 能力/限额可识别。
	capDef := DefaultVLANCapability()
	newHello := map[string]any{
		"protocol": 2, "server_time": 1800000000, "limits": DefaultLimits(),
		"capabilities": DefaultCapabilities(), "vlan": capDef,
	}
	raw, err := json.Marshal(newHello)
	if err != nil {
		t.Fatal(err)
	}
	var sh2 ServerHelloData
	if err := json.Unmarshal(raw, &sh2); err != nil {
		t.Fatal(err)
	}
	if !HasCapability(sh2.Capabilities, CapabilityVLAN) || sh2.VLAN == nil || *sh2.VLAN != capDef {
		t.Fatalf("new server hello not decoded: %+v", sh2)
	}
	if err := sh2.VLAN.Validate(); err != nil {
		t.Fatalf("advertised VLAN capability invalid: %v", err)
	}
	// 新客户端 HELLO 携带 capabilities；旧服务端忽略未知字段不受影响。
	req := HelloRequest{RequestHeader: RequestHeader{ID: 1}, Protocol: 2, ClientName: "desktop", ClientVersion: "0.2.5", Platform: "windows", Role: HelloRoleMember, Capabilities: DefaultCapabilities()}
	rawReq, _ := json.Marshal(req)
	if !strings.Contains(string(rawReq), `"capabilities":["vlan"]`) {
		t.Fatalf("new client hello missing capabilities: %s", rawReq)
	}
	var oldServerDecoded map[string]any
	if err := json.Unmarshal(rawReq, &oldServerDecoded); err != nil {
		t.Fatalf("old server JSON decode of new hello: %v", err)
	}
	// 不带 capabilities 的旧客户端请求解码后 Capabilities 为 nil。
	var oldReq HelloRequest
	if err := json.Unmarshal([]byte(`{"id":1,"protocol":2,"client_name":"old","client_version":"0.2.4"}`), &oldReq); err != nil || oldReq.Capabilities != nil {
		t.Fatalf("old client hello decode: %+v %v", oldReq, err)
	}
	// CAPABILITY_QUERY 响应：能力与限额。
	data := CapabilityData{Capabilities: DefaultCapabilities(), VLAN: &capDef}
	frame, err := OKFrame(TypeCapabilityQuery, 7, data)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ParseResponse(frame)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DataAs[CapabilityData](resp)
	if err != nil || !reflect.DeepEqual(got, data) {
		t.Fatalf("CapabilityData roundtrip: %+v %v", got, err)
	}
	emptyCaps, err := json.Marshal(CapabilityData{Capabilities: []string{}})
	if err != nil || strings.Contains(string(emptyCaps), `"vlan"`) || !strings.Contains(string(emptyCaps), `"capabilities":[]`) {
		t.Fatalf("non-VLAN capability JSON = %s, %v", emptyCaps, err)
	}
}
