package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func testNetworkID() NetworkID {
	return NetworkID{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
}

func testServiceID() ServiceID { return ServiceID{1, 2, 3, 4, 5, 6, 7, 8} }

func testMemberID() MemberID {
	var id MemberID
	for i := range id {
		id[i] = byte(i + 1)
	}
	return id
}

func TestMessageTypeRanges(t *testing.T) {
	requests := []MessageType{
		TypeHello, TypeHostAuth, TypeMemberJoin, TypeMemberResume, TypeRoomOpen, TypeRoomClose,
		TypeRoomGet, TypeServiceSet, TypeServiceDelete, TypeInviteSet, TypeMemberKick, TypePing,
	}
	for _, mt := range requests {
		if !mt.IsRequest() {
			t.Errorf("%s should be a request", mt)
		}
		rt := mt.ResponseType()
		if !rt.IsResponse() || uint8(rt) != uint8(mt)|0x80 {
			t.Errorf("ResponseType(%s) = %#x", mt, uint8(rt))
		}
		if rt == mt {
			t.Errorf("response type equals request type for %s", mt)
		}
	}
	events := []MessageType{TypeEventRoomState, TypeEventKicked, TypeEventGoingAway, TypeEventRoomClosed}
	for _, mt := range events {
		if !mt.IsEvent() || mt.IsRequest() || mt.IsResponse() {
			t.Errorf("%s should be an event only", mt)
		}
		if mt.ResponseType() != 0 {
			t.Errorf("ResponseType(%s) on event should be 0", mt)
		}
	}
	if !TypeStreamHello.IsRelayFrame() || TypeStreamHello.IsRequest() || TypeStreamHello.IsResponse() {
		t.Errorf("TypeStreamHello classification wrong")
	}
	if TypeHello.ResponseType() != 0x81 || TypePing.ResponseType() != 0x9F || TypeMemberKick.ResponseType() != 0x8B {
		t.Errorf("response type mapping wrong")
	}
	if got := TypeEventRoomState.String(); got != "EVENT_ROOM_STATE" {
		t.Errorf("String() = %q", got)
	}
	if got := TypeRoomOpen.ResponseType().String(); got != "RESPONSE_ROOM_OPEN" {
		t.Errorf("response String() = %q", got)
	}
	if got := MessageType(0xEE).String(); got != "0xEE" {
		t.Errorf("unknown String() = %q", got)
	}
	// 所有类型常量编码唯一。
	seen := map[MessageType]bool{}
	for _, mt := range append(requests, append(events, TypeStreamHello)...) {
		if seen[mt] {
			t.Errorf("duplicate message type %#x", uint8(mt))
		}
		seen[mt] = true
	}
}

func TestRequestJSONGolden(t *testing.T) {
	netID := testNetworkID()
	svcID := testServiceID()
	memberID := testMemberID()
	key, _ := ParseInviteKey(strings.Repeat("ab", 32))
	hash, _ := ParseInviteKeyHash(strings.Repeat("cd", 32))
	pub := PublicKey{0x10, 0x20, 0x30}

	cases := []struct {
		name string
		v    any
		want string
	}{
		{
			"HelloRequest",
			HelloRequest{RequestHeader{ID: 1}, "cli", "1.0.0", "windows", "host"},
			`{"id":1,"client_name":"cli","client_version":"1.0.0","platform":"windows","role":"host"}`,
		},
		{
			"MemberJoinRequest",
			MemberJoinRequest{RequestHeader{ID: 2}, netID, key, pub, "小明的电脑"},
			fmt.Sprintf(`{"id":2,"network_id":%q,"invite_key":%q,"device_public_key":%q,"device_name":"小明的电脑"}`, netID.String(), key.String(), pub.String()),
		},
		{
			"MemberResumeRequest",
			MemberResumeRequest{RequestHeader{ID: 3}, netID, memberID, Signature{}},
			fmt.Sprintf(`{"id":3,"network_id":%q,"member_id":%q,"signature":%q}`, netID.String(), memberID.String(), strings.Repeat("00", 64)),
		},
		{
			"RoomOpenRequest",
			RoomOpenRequest{RequestHeader{ID: 4}, netID, "樱花联机"},
			fmt.Sprintf(`{"id":4,"network_id":%q,"name":"樱花联机"}`, netID.String()),
		},
		{
			"RoomCloseRequest",
			RoomCloseRequest{RequestHeader{ID: 5}, netID},
			fmt.Sprintf(`{"id":5,"network_id":%q}`, netID.String()),
		},
		{
			"RoomGetRequest",
			RoomGetRequest{RequestHeader{ID: 6}, netID},
			fmt.Sprintf(`{"id":6,"network_id":%q}`, netID.String()),
		},
		{
			"ServiceSetRequest",
			ServiceSetRequest{RequestHeader{ID: 7}, netID, Service{svcID, "Minecraft", "tcp", 25565, 25566}},
			fmt.Sprintf(`{"id":7,"network_id":%q,"service":{"service_id":%q,"name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25566}}`, netID.String(), svcID.String()),
		},
		{
			"ServiceDeleteRequest",
			ServiceDeleteRequest{RequestHeader{ID: 8}, netID, svcID},
			fmt.Sprintf(`{"id":8,"network_id":%q,"service_id":%q}`, netID.String(), svcID.String()),
		},
		{
			"InviteSetRequest",
			InviteSetRequest{RequestHeader{ID: 9}, netID, hash, 1700000000},
			fmt.Sprintf(`{"id":9,"network_id":%q,"key_hash":%q,"expires_at":1700000000}`, netID.String(), hash.String()),
		},
		{
			"MemberKickRequest",
			MemberKickRequest{RequestHeader{ID: 10}, netID, memberID},
			fmt.Sprintf(`{"id":10,"network_id":%q,"member_id":%q}`, netID.String(), memberID.String()),
		},
		{
			"PingRequest",
			PingRequest{RequestHeader{ID: 11}, 12345},
			`{"id":11,"client_time":12345}`,
		},
		{
			"StreamHello",
			StreamHello{netID, svcID, "tcp"},
			fmt.Sprintf(`{"network_id":%q,"service_id":%q,"protocol":"tcp"}`, netID.String(), svcID.String()),
		},
		{
			"KickedEvent",
			KickedEvent{netID, "kicked by host"},
			fmt.Sprintf(`{"network_id":%q,"reason":"kicked by host"}`, netID.String()),
		},
		{
			"RoomClosedEvent",
			RoomClosedEvent{netID, ""},
			fmt.Sprintf(`{"network_id":%q}`, netID.String()),
		},
		{
			"GoingAwayEvent",
			GoingAwayEvent{"restart", 1500},
			`{"reason":"restart","reconnect_after_ms":1500}`,
		},
	}
	for _, tc := range cases {
		raw, err := json.Marshal(tc.v)
		if err != nil {
			t.Fatalf("%s marshal: %v", tc.name, err)
		}
		if string(raw) != tc.want {
			t.Errorf("%s JSON:\n got %s\nwant %s", tc.name, raw, tc.want)
		}
	}
}

func TestServerHelloAndRoomStateJSONGolden(t *testing.T) {
	nonce, _ := ParseNonce("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	lim := DefaultLimits()
	sh := ServerHelloData{Protocol: ProtocolVersion, Nonce: nonce, ServerTime: 1700000000, ServerName: "relay", Limits: lim}
	raw, err := json.Marshal(sh)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{"protocol":1,"nonce":%q,"server_time":1700000000,"server_name":"relay","limits":{"max_rooms":16,"max_services_per_room":32,"max_members_per_room":32,"max_relay_streams_per_conn":128,"max_relay_streams_per_host":1024,"max_udp_flows_per_conn":64,"max_udp_routes_per_host":2048,"max_control_payload":65536,"max_datagram_size":1200,"udp_flow_idle_seconds":60}}`, nonce.String())
	if string(raw) != want {
		t.Errorf("ServerHelloData JSON:\n got %s\nwant %s", raw, want)
	}

	// 成员快照：Invite 为 nil 时不得出现 invite 字段；空切片为 []。
	room := RoomState{
		NetworkID:  testNetworkID(),
		Name:       "联机",
		HostOnline: true,
		Revision:   3,
		Services:   []Service{{testServiceID(), "Game", "udp", 7777, 7778}},
		Members:    []Member{{testMemberID(), "设备A", true, 100, 200}},
		CreatedAt:  100,
		UpdatedAt:  200,
	}
	raw, err = json.Marshal(room)
	if err != nil {
		t.Fatal(err)
	}
	wantRoom := fmt.Sprintf(`{"network_id":%q,"name":"联机","host_online":true,"revision":3,"services":[{"service_id":%q,"name":"Game","protocol":"udp","local_port":7777,"external_port":7778}],"members":[{"member_id":%q,"device_name":"设备A","online":true,"joined_at":100,"last_seen_at":200}],"created_at":100,"updated_at":200}`, testNetworkID().String(), testServiceID().String(), testMemberID().String())
	if string(raw) != wantRoom {
		t.Errorf("RoomState JSON:\n got %s\nwant %s", raw, wantRoom)
	}
	// 零值切片序列化为 null 是 JSON 默认行为；服务端约定始终传非 nil 空切片以输出 []。
	room.Services = []Service{}
	room.Members = []Member{}
	room.Invite = &InviteInfo{Configured: true, ExpiresAt: 0}
	raw, _ = json.Marshal(room)
	var generic map[string]json.RawMessage
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	if string(generic["services"]) != "[]" || string(generic["members"]) != "[]" {
		t.Errorf("empty slices not serialized as []: %s %s", generic["services"], generic["members"])
	}
	if string(generic["invite"]) != `{"configured":true,"expires_at":0}` {
		t.Errorf("invite JSON = %s", generic["invite"])
	}
}

func TestOKFrameRoundTripAllRequestTypes(t *testing.T) {
	lim := DefaultLimits()
	nonce, _ := NewNonce()
	cases := []struct {
		typ  MessageType
		data any
		dst  func() any
	}{
		{TypeHello, ServerHelloData{Protocol: 1, Nonce: nonce, ServerTime: 123, Limits: lim}, func() any { return &ServerHelloData{} }},
		{TypeHostAuth, HostAuthData{ServerTime: 124, HostKeyID: "0011223344556677"}, func() any { return &HostAuthData{} }},
		{TypeMemberJoin, MemberAuthData{MemberID: testMemberID(), Room: RoomState{NetworkID: testNetworkID(), Services: []Service{}, Members: []Member{}}}, func() any { return &MemberAuthData{} }},
		{TypeMemberResume, MemberAuthData{MemberID: testMemberID(), Room: RoomState{NetworkID: testNetworkID(), Services: []Service{}, Members: []Member{}}}, func() any { return &MemberAuthData{} }},
		{TypeRoomOpen, RoomData{Room: RoomState{NetworkID: testNetworkID(), Revision: 1, Services: []Service{}, Members: []Member{}}}, func() any { return &RoomData{} }},
		{TypeRoomClose, RoomCloseData{NetworkID: testNetworkID()}, func() any { return &RoomCloseData{} }},
		{TypeRoomGet, RoomData{Room: RoomState{NetworkID: testNetworkID()}}, func() any { return &RoomData{} }},
		{TypeServiceSet, RoomData{Room: RoomState{NetworkID: testNetworkID()}}, func() any { return &RoomData{} }},
		{TypeServiceDelete, RoomData{Room: RoomState{NetworkID: testNetworkID()}}, func() any { return &RoomData{} }},
		{TypeInviteSet, RoomData{Room: RoomState{NetworkID: testNetworkID()}}, func() any { return &RoomData{} }},
		{TypeMemberKick, RoomData{Room: RoomState{NetworkID: testNetworkID()}}, func() any { return &RoomData{} }},
		{TypePing, PingData{ServerTime: 999}, func() any { return &PingData{} }},
	}
	for _, tc := range cases {
		f, err := OKFrame(tc.typ, 42, tc.data)
		if err != nil {
			t.Fatalf("%s OKFrame: %v", tc.typ, err)
		}
		if f.Type != tc.typ.ResponseType() {
			t.Errorf("%s response frame type = %#x, want %#x", tc.typ, uint8(f.Type), uint8(tc.typ.ResponseType()))
		}
		if len(f.Payload) > MaxControlPayload {
			t.Errorf("%s response exceeds payload limit", tc.typ)
		}
		resp, err := ParseResponse(f)
		if err != nil {
			t.Fatalf("%s ParseResponse: %v", tc.typ, err)
		}
		if !resp.OK || resp.ID != 42 || resp.Error != nil {
			t.Errorf("%s response envelope wrong: %+v", tc.typ, resp)
		}
		// 通过 DataAs 解码到原始类型并重新序列化比较。
		got, err := DataAs[map[string]any](resp)
		if err != nil {
			t.Fatalf("%s DataAs: %v", tc.typ, err)
		}
		wantRaw, _ := json.Marshal(tc.data)
		var wantMap map[string]any
		_ = json.Unmarshal(wantRaw, &wantMap)
		gotRaw, _ := json.Marshal(got)
		wantNorm, _ := json.Marshal(wantMap)
		if string(gotRaw) != string(wantNorm) {
			t.Errorf("%s data mismatch:\n got %s\nwant %s", tc.typ, gotRaw, wantNorm)
		}
		if err := resp.DecodeData(tc.dst()); err != nil {
			t.Errorf("%s typed DecodeData: %v", tc.typ, err)
		}
	}
	// 便捷路径：RequestFrame + ParseResponse。
	f, err := RequestFrame(TypePing, PingRequest{RequestHeader{ID: 77}, 5})
	if err != nil {
		t.Fatalf("RequestFrame: %v", err)
	}
	if f.Type != TypePing || string(f.Payload) != `{"id":77,"client_time":5}` {
		t.Fatalf("RequestFrame payload = %s", f.Payload)
	}
	var ping PingRequest
	if err := DecodePayload(f, &ping); err != nil || ping.ID != 77 || ping.ClientTime != 5 {
		t.Fatalf("DecodePayload: %+v %v", ping, err)
	}
}

func TestErrorFrame(t *testing.T) {
	f := ErrorFrame(TypeMemberJoin, 9, CodeInviteExpired, "邀请码已过期")
	if f.Type != TypeMemberJoin.ResponseType() {
		t.Fatalf("error frame type = %#x", uint8(f.Type))
	}
	want := `{"id":9,"ok":false,"error":{"code":"INVITE_EXPIRED","message":"邀请码已过期"}}`
	if string(f.Payload) != want {
		t.Fatalf("error frame payload:\n got %s\nwant %s", f.Payload, want)
	}
	resp, err := ParseResponse(f)
	if err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error == nil {
		t.Fatalf("error response parsed as success")
	}
	var out MemberAuthData
	err = resp.DecodeData(&out)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("DecodeData error = %v, want *APIError", err)
	}
	if apiErr.Code != CodeInviteExpired || apiErr.Message != "邀请码已过期" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	if apiErr.Error() != "INVITE_EXPIRED: 邀请码已过期" {
		t.Fatalf("APIError.Error() = %q", apiErr.Error())
	}
	if (&APIError{Code: CodeForbidden}).Error() != "FORBIDDEN" {
		t.Fatalf("APIError.Error() without message wrong")
	}
	var nilErr *APIError
	if nilErr.Error() != "<nil>" {
		t.Fatalf("nil APIError.Error() = %q", nilErr.Error())
	}

	f2 := ErrorResponseFrame(TypeRoomOpen, 10, &APIError{Code: CodeRateLimited, Message: "slow down", RetryAfterMS: 1500})
	if !strings.Contains(string(f2.Payload), `"retry_after_ms":1500`) {
		t.Fatalf("retry_after_ms missing: %s", f2.Payload)
	}
	resp2, err := ParseResponse(f2)
	if err != nil {
		t.Fatal(err)
	}
	var v RoomData
	err = resp2.DecodeData(&v)
	if !errors.As(err, &apiErr) || apiErr.RetryAfterMS != 1500 || apiErr.Code != CodeRateLimited {
		t.Fatalf("rate limit error decode: %v", err)
	}

	// 非请求类型产生零值帧。
	if z := ErrorFrame(TypeEventRoomState, 1, CodeInternal, ""); z.Type != 0 || z.Payload != nil {
		t.Fatalf("ErrorFrame on non-request should return zero Frame")
	}
	if _, err := OKFrame(TypeEventRoomState, 1, nil); err == nil {
		t.Fatalf("OKFrame on non-request should fail")
	}
	if _, err := RequestFrame(TypeEventKicked, nil); err == nil {
		t.Fatalf("RequestFrame on event should fail")
	}
}

func TestParseResponseErrors(t *testing.T) {
	// 非响应帧类型。
	if _, err := ParseResponse(Frame{Type: TypeHello, Payload: []byte(`{}`)}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("non-response frame error = %v", err)
	}
	// 失败响应缺少 error 对象。
	bad := Frame{Type: TypeHello.ResponseType(), Payload: []byte(`{"id":1,"ok":false}`)}
	if _, err := ParseResponse(bad); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("missing error object error = %v", err)
	}
	// JSON 非法。
	badJSON := Frame{Type: TypeHello.ResponseType(), Payload: []byte(`{not json`)}
	if _, err := ParseResponse(badJSON); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("bad JSON error = %v", err)
	}
	// 成功响应缺少 data。
	noData := Frame{Type: TypeHello.ResponseType(), Payload: []byte(`{"id":1,"ok":true}`)}
	resp, err := ParseResponse(noData)
	if err != nil {
		t.Fatal(err)
	}
	var dst HelloRequest
	if err := resp.DecodeData(&dst); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("missing data error = %v", err)
	}
	var nilResp *Response
	if err := nilResp.DecodeData(&dst); err == nil {
		t.Errorf("nil response DecodeData should fail")
	}
	// 成功但 data 无法解码到目标类型。
	badData := Frame{Type: TypeHello.ResponseType(), Payload: []byte(`{"id":1,"ok":true,"data":{"id":"not-a-number"}}`)}
	resp2, _ := ParseResponse(badData)
	if err := resp2.DecodeData(&dst); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("bad data error = %v", err)
	}
	// 错误响应的兜底 APIError。
	fallback := &Response{ID: 1, OK: false}
	var apiErr *APIError
	if err := fallback.DecodeData(&dst); !errors.As(err, &apiErr) || apiErr.Code != CodeInternal {
		t.Errorf("fallback error = %v", err)
	}
}

func TestDecodePayloadIgnoresUnknownFields(t *testing.T) {
	f := Frame{Type: TypeRoomOpen, Payload: []byte(`{"id":5,"network_id":"00112233445566778899aabbccddeeff","name":"n","future_field":{"x":1}}`)}
	var req RoomOpenRequest
	if err := DecodePayload(f, &req); err != nil {
		t.Fatalf("DecodePayload with unknown field: %v", err)
	}
	if req.ID != 5 || req.Name != "n" || req.NetworkID != testNetworkID() {
		t.Fatalf("decoded request wrong: %+v", req)
	}
	// 类型错误（端口为字符串）应返回 ErrMalformedFrame。
	bad := Frame{Type: TypeServiceSet, Payload: []byte(`{"id":1,"network_id":"00112233445566778899aabbccddeeff","service":{"service_id":"0102030405060708","name":"x","protocol":"tcp","local_port":"25565","external_port":25565}}`)}
	if err := DecodePayload(bad, &ServiceSetRequest{}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("type mismatch error = %v", err)
	}
}
