package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func testNetworkID() NetworkID {
	return NetworkID{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
}

func testMemberID() MemberID {
	return MemberID{0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40}
}

func testServiceID() ServiceID { return ServiceID{1, 2, 3, 4, 5, 6, 7, 8} }

func testInviteID() InviteID {
	return InviteID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2a, 0x2b, 0x2c, 0x2d, 0x2e, 0x2f, 0x30}
}

func TestMessageTypeAllocation(t *testing.T) {
	requests := []MessageType{
		TypeHello, TypeHostAuth, TypeMemberJoin, TypeMemberResume,
		TypeNetworkCreate, TypeNetworkOpen, TypeNetworkDelete, TypeNetworkGet,
		TypeProfileUpdate, TypeMemberSetRole, TypeMemberKick,
		TypeInviteCreate, TypeInviteRevoke, TypeInviteList,
		TypeTunnelCreate, TypeTunnelUpdate, TypeTunnelSetEnabled, TypeTunnelDelete, TypeTunnelLock, TypeTunnelUnlock,
		TypePing,
	}
	events := []MessageType{
		TypeEventNetworkState, TypeEventKicked, TypeEventGoingAway, TypeEventNetworkDeleted, TypeEventHostPresence, TypeEventInviteState,
	}
	seen := map[MessageType]string{}
	for _, mt := range requests {
		if !mt.IsRequest() || mt.IsEvent() || mt.IsResponse() || mt.IsRelayFrame() {
			t.Errorf("%s (0x%02X) has wrong type class", mt, uint8(mt))
		}
		if prev, dup := seen[mt]; dup {
			t.Errorf("type 0x%02X used by both %s and %s", uint8(mt), prev, mt)
		}
		seen[mt] = mt.String()
		if mt.ResponseType() != MessageType(uint8(mt)|0x80) {
			t.Errorf("%s response type mismatch", mt)
		}
	}
	for _, mt := range events {
		if !mt.IsEvent() || mt.IsRequest() || mt.IsResponse() {
			t.Errorf("event %s (0x%02X) has wrong type class", mt, uint8(mt))
		}
		if prev, dup := seen[mt]; dup {
			t.Errorf("type 0x%02X used by both %s and %s", uint8(mt), prev, mt)
		}
		seen[mt] = mt.String()
		if mt.ResponseType() != 0 {
			t.Errorf("event %s must not have response type", mt)
		}
	}
	if !TypeStreamHello.IsRelayFrame() || TypeStreamHello != 0xC0 || TypeStreamHello.IsRequest() || TypeStreamHello.IsEvent() {
		t.Errorf("STREAM_HELLO allocation wrong")
	}

	// 冻结的线上编号（gamelink/2）。
	wantNumbers := map[MessageType]uint8{
		TypeHello: 0x01, TypeHostAuth: 0x02, TypeMemberJoin: 0x03, TypeMemberResume: 0x04,
		TypeNetworkCreate: 0x05, TypeNetworkOpen: 0x06, TypeNetworkDelete: 0x07, TypeNetworkGet: 0x08,
		TypeProfileUpdate: 0x09, TypeMemberSetRole: 0x0A, TypeMemberKick: 0x0B,
		TypeInviteCreate: 0x0C, TypeInviteRevoke: 0x0D, TypeInviteList: 0x0E,
		TypeTunnelCreate: 0x0F, TypeTunnelUpdate: 0x10, TypeTunnelSetEnabled: 0x11, TypeTunnelDelete: 0x12, TypeTunnelLock: 0x13, TypeTunnelUnlock: 0x14,
		TypePing:              0x1F,
		TypeEventNetworkState: 0x41, TypeEventKicked: 0x42, TypeEventGoingAway: 0x44, TypeEventNetworkDeleted: 0x45, TypeEventHostPresence: 0x46, TypeEventInviteState: 0x47,
		TypeStreamHello: 0xC0,
	}
	for mt, want := range wantNumbers {
		if uint8(mt) != want {
			t.Errorf("type %s = 0x%02X, want 0x%02X", mt, uint8(mt), want)
		}
	}
	// 名称。
	names := map[MessageType]string{
		TypeHello: "HELLO", TypeHostAuth: "HOST_AUTH", TypeMemberJoin: "MEMBER_JOIN", TypeMemberResume: "MEMBER_RESUME",
		TypeNetworkCreate: "NETWORK_CREATE", TypeNetworkOpen: "NETWORK_OPEN", TypeNetworkDelete: "NETWORK_DELETE", TypeNetworkGet: "NETWORK_GET",
		TypeProfileUpdate: "PROFILE_UPDATE", TypeMemberSetRole: "MEMBER_SET_ROLE", TypeMemberKick: "MEMBER_KICK",
		TypeInviteCreate: "INVITE_CREATE", TypeInviteRevoke: "INVITE_REVOKE", TypeInviteList: "INVITE_LIST",
		TypeTunnelCreate: "TUNNEL_CREATE", TypeTunnelUpdate: "TUNNEL_UPDATE", TypeTunnelSetEnabled: "TUNNEL_SET_ENABLED", TypeTunnelDelete: "TUNNEL_DELETE",
		TypeTunnelLock: "TUNNEL_LOCK", TypeTunnelUnlock: "TUNNEL_UNLOCK", TypePing: "PING",
		TypeEventNetworkState: "EVENT_NETWORK_STATE", TypeEventKicked: "EVENT_KICKED", TypeEventGoingAway: "EVENT_GOING_AWAY",
		TypeEventNetworkDeleted: "EVENT_NETWORK_DELETED", TypeEventHostPresence: "EVENT_HOST_PRESENCE", TypeEventInviteState: "EVENT_INVITE_STATE",
		TypeStreamHello: "STREAM_HELLO", TypeNetworkCreate.ResponseType(): "RESPONSE_NETWORK_CREATE", TypeHello.ResponseType(): "RESPONSE_HELLO",
	}
	for mt, want := range names {
		if got := mt.String(); got != want {
			t.Errorf("MessageType(0x%02X).String() = %q, want %q", uint8(mt), got, want)
		}
	}
	if got := MessageType(0x7E).String(); got != "0x7E" {
		t.Errorf("unknown type String = %q", got)
	}
	if MessageType(0x40).ResponseType() != 0 || MessageType(0x80).ResponseType() != 0 {
		t.Errorf("non-request types must not have response type")
	}
}

func TestRequestFrameRoundTripAllTypes(t *testing.T) {
	netID, memberID, svcID := testNetworkID(), testMemberID(), testServiceID()
	inviteID, nonce, seed := testInviteID(), Nonce{9}, DeviceSeed{7}
	invKey := InviteKey{5}
	fpHash := HashDeviceFingerprint("unit-test", "device-a")
	sig := Signature{1, 2, 3}

	cases := []struct {
		typ MessageType
		req any
		new func() any
	}{
		{TypeHello, HelloRequest{RequestHeader: RequestHeader{1}, Protocol: 2, ClientName: "desktop", ClientVersion: "0.2.0", Platform: "windows", Role: "host"}, func() any { return &HelloRequest{} }},
		{TypeHostAuth, HostAuthRequest{RequestHeader{2}, sig}, func() any { return &HostAuthRequest{} }},
		{TypeMemberJoin, MemberJoinRequest{RequestHeader{3}, netID, invKey, seed.PublicKey(), fpHash, "我的电脑", "小明"}, func() any { return &MemberJoinRequest{} }},
		{TypeMemberResume, MemberResumeRequest{RequestHeader{4}, netID, memberID, fpHash, sig}, func() any { return &MemberResumeRequest{} }},
		{TypeNetworkCreate, NetworkCreateRequest{RequestHeader{5}, netID, "樱花联机", "HostPC", "房主昵称"}, func() any { return &NetworkCreateRequest{} }},
		{TypeNetworkOpen, NetworkOpenRequest{RequestHeader{6}, netID, "HostPC", "房主昵称", "新名字"}, func() any { return &NetworkOpenRequest{} }},
		{TypeNetworkDelete, NetworkDeleteRequest{RequestHeader{7}, netID}, func() any { return &NetworkDeleteRequest{} }},
		{TypeNetworkGet, NetworkGetRequest{RequestHeader{8}, netID}, func() any { return &NetworkGetRequest{} }},
		{TypeProfileUpdate, ProfileUpdateRequest{RequestHeader{9}, netID, "新昵称", "NewPCName"}, func() any { return &ProfileUpdateRequest{} }},
		{TypeMemberSetRole, MemberSetRoleRequest{RequestHeader{10}, netID, memberID, RolePlayer}, func() any { return &MemberSetRoleRequest{} }},
		{TypeMemberKick, MemberKickRequest{RequestHeader{11}, netID, memberID}, func() any { return &MemberKickRequest{} }},
		{TypeInviteCreate, InviteCreateRequest{RequestHeader{12}, netID, invKey.Hash(), InviteTTLPlayerSeconds}, func() any { return &InviteCreateRequest{} }},
		{TypeInviteRevoke, InviteRevokeRequest{RequestHeader{13}, netID, inviteID}, func() any { return &InviteRevokeRequest{} }},
		{TypeInviteList, InviteListRequest{RequestHeader{14}, netID}, func() any { return &InviteListRequest{} }},
		{TypeTunnelCreate, TunnelCreateRequest{RequestHeader{15}, netID, svcID, "Minecraft", ProtocolTCP, 25565, 25565}, func() any { return &TunnelCreateRequest{} }},
		{TypeTunnelUpdate, TunnelUpdateRequest{RequestHeader{16}, netID, svcID, "Minecraft", ProtocolUDP, 25566, 25566}, func() any { return &TunnelUpdateRequest{} }},
		{TypeTunnelSetEnabled, TunnelSetEnabledRequest{RequestHeader{17}, netID, svcID, true}, func() any { return &TunnelSetEnabledRequest{} }},
		{TypeTunnelDelete, TunnelDeleteRequest{RequestHeader{18}, netID, svcID}, func() any { return &TunnelDeleteRequest{} }},
		{TypeTunnelLock, TunnelLockRequest{RequestHeader{19}, netID, svcID}, func() any { return &TunnelLockRequest{} }},
		{TypeTunnelUnlock, TunnelUnlockRequest{RequestHeader{20}, netID, svcID}, func() any { return &TunnelUnlockRequest{} }},
		{TypePing, PingRequest{RequestHeader{21}, 1800000000}, func() any { return &PingRequest{} }},
	}
	for _, tc := range cases {
		fr, err := RequestFrame(tc.typ, tc.req)
		if err != nil {
			t.Fatalf("RequestFrame(%s): %v", tc.typ, err)
		}
		if fr.Type != tc.typ {
			t.Errorf("RequestFrame type = %s, want %s", fr.Type, tc.typ)
		}
		raw, err := EncodeFrame(fr)
		if err != nil {
			t.Fatalf("EncodeFrame(%s): %v", tc.typ, err)
		}
		got, err := ReadFrame(bytes.NewReader(raw), MaxPreAuthPayload)
		if err != nil {
			t.Fatalf("ReadFrame(%s): %v", tc.typ, err)
		}
		dst := tc.new()
		if err := DecodePayload(got, dst); err != nil {
			t.Fatalf("DecodePayload(%s): %v", tc.typ, err)
		}
		wantPtr := reflect.New(reflect.TypeOf(tc.req))
		wantPtr.Elem().Set(reflect.ValueOf(tc.req))
		if !reflect.DeepEqual(dst, wantPtr.Interface()) {
			t.Errorf("%s payload round trip mismatch:\n got %#v\nwant %#v", tc.typ, dst, wantPtr.Interface())
		}
		// 认证前上限：全部请求载荷（含中文昵称/设备名）都必须能装入 4096 字节。
		if len(fr.Payload) > MaxPreAuthPayload {
			t.Errorf("%s request payload %d exceeds MaxPreAuthPayload %d", tc.typ, len(fr.Payload), MaxPreAuthPayload)
		}
		_ = nonce
	}
}

func TestResponseEnvelopeAndDataTypes(t *testing.T) {
	netID, memberID, svcID := testNetworkID(), testMemberID(), testServiceID()
	emptyNet := NetworkState{
		NetworkID: netID, Name: "测试网络", Revision: 1,
		Host:    HostState{DeviceName: "HostPC", Online: true},
		Members: []Member{}, Tunnels: []Tunnel{},
		CreatedAt: 1800000000, UpdatedAt: 1800000000,
	}
	emptyInvites := []InviteRecord{}
	lock := &TunnelLock{Level: LockLevelAdmin, ActorID: memberID, ActorRole: RoleAdmin, LockedAt: 1800000010}
	tunnel := Tunnel{
		ServiceID: svcID, Name: "Minecraft", Protocol: ProtocolTCP, LocalPort: 25565, ExternalPort: 25565,
		OwnerType: OwnerTypeMember, OwnerID: memberID, Enabled: true, Lock: nil, Online: true,
		CreatedAt: 1800000010, UpdatedAt: 1800000010,
	}
	rec := InviteRecord{InviteID: testInviteID(), InviterType: OwnerTypeMember, InviterID: memberID, InviterRole: RolePlayer, TTLSeconds: 600, ExpiresAt: 1800000600, CreatedAt: 1800000000, Status: InviteStatusActive}

	cases := []struct {
		typ  MessageType
		data any
		new  func() any
	}{
		{TypeHello, ServerHelloData{Protocol: 2, Nonce: Nonce{1}, ServerTime: 1800000000, ServerName: "relay", Limits: DefaultLimits()}, func() any { return &ServerHelloData{} }},
		{TypeHostAuth, HostAuthData{ServerTime: 1800000000, HostKeyID: "0123456789abcdef"}, func() any { return &HostAuthData{} }},
		{TypeMemberJoin, MemberAuthData{MemberID: memberID, Role: RoleGuest, Network: emptyNet}, func() any { return &MemberAuthData{} }},
		{TypeMemberResume, MemberAuthData{MemberID: memberID, Role: RoleAdmin, Network: emptyNet}, func() any { return &MemberAuthData{} }},
		{TypeNetworkCreate, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeNetworkOpen, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeNetworkDelete, NetworkDeleteData{NetworkID: netID}, func() any { return &NetworkDeleteData{} }},
		{TypeNetworkGet, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeProfileUpdate, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeMemberSetRole, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeMemberKick, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeInviteCreate, InviteData{Invite: rec}, func() any { return &InviteData{} }},
		{TypeInviteRevoke, InviteData{Invite: rec}, func() any { return &InviteData{} }},
		{TypeInviteList, InviteListData{Invites: emptyInvites}, func() any { return &InviteListData{} }},
		{TypeTunnelCreate, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeTunnelUpdate, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeTunnelSetEnabled, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeTunnelDelete, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeTunnelLock, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypeTunnelUnlock, NetworkData{Network: emptyNet}, func() any { return &NetworkData{} }},
		{TypePing, PingData{ServerTime: 1800000001}, func() any { return &PingData{} }},
		// 配置锁/配额状态只为类型覆盖；实际使用见 JSON 测试。
		{TypeTunnelLock, NetworkData{Network: NetworkState{Members: []Member{}, Tunnels: []Tunnel{{Lock: lock, QuotaDisabled: true}}}}, func() any { return &NetworkData{} }},
		{TypeTunnelSetEnabled, NetworkData{Network: NetworkState{Members: []Member{}, Tunnels: []Tunnel{tunnel}}}, func() any { return &NetworkData{} }},
	}
	for _, tc := range cases {
		fr, err := OKFrame(tc.typ, 42, tc.data)
		if err != nil {
			t.Fatalf("OKFrame(%s): %v", tc.typ, err)
		}
		if fr.Type != tc.typ.ResponseType() {
			t.Errorf("OKFrame type = %s, want %s", fr.Type, tc.typ.ResponseType())
		}
		resp, err := ParseResponse(fr)
		if err != nil {
			t.Fatalf("ParseResponse(%s): %v", tc.typ, err)
		}
		if resp.ID != 42 || !resp.OK || resp.Error != nil {
			t.Errorf("%s response envelope wrong: %+v", tc.typ, resp)
		}
		dst := tc.new()
		if err := resp.DecodeData(dst); err != nil {
			t.Fatalf("DecodeData(%s): %v", tc.typ, err)
		}
		wantPtr := reflect.New(reflect.TypeOf(tc.data))
		wantPtr.Elem().Set(reflect.ValueOf(tc.data))
		if !reflect.DeepEqual(dst, wantPtr.Interface()) {
			t.Errorf("%s response data round trip mismatch:\n got %#v\nwant %#v", tc.typ, dst, wantPtr.Interface())
		}
	}
	// 失败响应。
	errFr := ErrorFrame(TypeTunnelLock, 7, CodeTunnelLocked, "locked")
	resp, err := ParseResponse(errFr)
	if err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != CodeTunnelLocked || resp.ID != 7 {
		t.Fatalf("error response wrong: %+v", resp)
	}
	var out NetworkData
	err = resp.DecodeData(&out)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != CodeTunnelLocked {
		t.Fatalf("DecodeData on error = %v, want APIError", err)
	}
	if _, err := DataAs[PingData](resp); err == nil {
		t.Fatalf("DataAs on error response succeeded")
	}
	// OKFrame 的 data 为 nil 时省略 data，DecodeData 报错。
	nilFr, err := OKFrame(TypePing, 8, nil)
	if err != nil || strings.Contains(string(nilFr.Payload), `"data"`) {
		t.Fatalf("nil data frame wrong: %v %s", err, nilFr.Payload)
	}
	if _, err := ParseResponse(nilFr); err != nil {
		t.Fatalf("parse nil data response: %v", err)
	}
	if r, _ := ParseResponse(nilFr); r.DecodeData(&PingData{}) == nil {
		t.Fatalf("DecodeData succeeded on missing data")
	}
	// 错误码常量覆盖（防止误删）。
	codes := []string{
		CodeBadRequest, CodeUnsupportedVersion, CodeUnauthorized, CodeForbidden, CodeNotAuthenticated, CodeAlreadyAuthenticated,
		CodeRateLimited, CodeServerBusy, CodeUnsupportedMessage, CodeInternal, CodeNetworkNotFound, CodeNetworkExists, CodeNetworkLimit,
		CodeMemberNotFound, CodeMemberLimit, CodeFingerprintInUse, CodeFingerprintMismatch, CodeDeviceBanned,
		CodeInviteInvalid, CodeInviteExpired, CodeInviteTTLInvalid, CodeInviteConflict, CodeInviteNotFound, CodeInviteNotActive,
		CodeTunnelNotFound, CodeTunnelExists, CodeTunnelLimit, CodePortConflict, CodeQuotaExceeded, CodeTunnelLocked, CodeTunnelNotLocked, CodeTunnelRetained,
	}
	seenCodes := map[string]bool{}
	for _, c := range codes {
		if c == "" || seenCodes[c] {
			t.Errorf("empty or duplicate API error code %q", c)
		}
		seenCodes[c] = true
	}
	connCodes := []ConnErrorCode{ConnErrProtocolError, ConnErrAuthFailed, ConnErrKicked, ConnErrGoingAway, ConnErrNetworkDeleted, ConnErrServerBusy, ConnErrRateLimited}
	for _, c := range connCodes {
		if !strings.HasPrefix(ConnErrorText(c), "CONN_ERROR_0x") && ConnErrorText(c) != "" {
			continue
		}
		if c == ConnErrProtocolError {
			t.Errorf("ProtocolError text = %q", ConnErrorText(c))
		}
	}
	if ConnErrorText(ConnErrKicked) != "KICKED" || ConnErrorText(ConnErrNetworkDeleted) != "NETWORK_DELETED" || ConnErrorText(ConnErrGoingAway) != "GOING_AWAY" {
		t.Errorf("ConnErrorText wrong")
	}
	relay := []RelayErrorCode{
		RelayErrProtocolError, RelayErrServiceNotFound, RelayErrOwnerOffline, RelayErrForbidden, RelayErrTooManyStreams,
		RelayErrRateLimited, RelayErrLocalConnectFailed, RelayErrNetworkDeleted, RelayErrTunnelDisabled, RelayErrTunnelLocked,
		RelayErrQuotaDisabled, RelayErrGuestRetained,
	}
	wantRelay := map[RelayErrorCode]uint64{
		RelayErrProtocolError: 0x2001, RelayErrServiceNotFound: 0x2002, RelayErrOwnerOffline: 0x2003, RelayErrForbidden: 0x2004,
		RelayErrTooManyStreams: 0x2005, RelayErrRateLimited: 0x2006, RelayErrLocalConnectFailed: 0x2007, RelayErrNetworkDeleted: 0x2008,
		RelayErrTunnelDisabled: 0x2009, RelayErrTunnelLocked: 0x200A, RelayErrQuotaDisabled: 0x200B, RelayErrGuestRetained: 0x200C,
	}
	for _, c := range relay {
		if uint64(c) != wantRelay[c] {
			t.Errorf("relay error code 0x%X, want 0x%X", uint64(c), wantRelay[c])
		}
		if txt := RelayErrorText(c); txt == "" || strings.HasPrefix(txt, "RELAY_ERROR") {
			t.Errorf("RelayErrorText(0x%X) = %q", uint64(c), txt)
		}
	}
	// 事件帧。
	eventCases := []struct {
		typ  MessageType
		data any
		new  func() any
	}{
		{TypeEventNetworkState, NetworkStateEvent{Network: emptyNet}, func() any { return &NetworkStateEvent{} }},
		{TypeEventKicked, KickedEvent{NetworkID: netID, MemberID: memberID, Reason: "kicked"}, func() any { return &KickedEvent{} }},
		{TypeEventGoingAway, GoingAwayEvent{Reason: "server shutdown", ReconnectAfterMS: 1500}, func() any { return &GoingAwayEvent{} }},
		{TypeEventNetworkDeleted, NetworkDeletedEvent{NetworkID: netID, Reason: "network deleted"}, func() any { return &NetworkDeletedEvent{} }},
		{TypeEventHostPresence, HostPresenceEvent{NetworkID: netID, HostOnline: false, Revision: 9}, func() any { return &HostPresenceEvent{} }},
		{TypeEventInviteState, InviteStateEvent{NetworkID: netID, Invites: []InviteRecord{rec}}, func() any { return &InviteStateEvent{} }},
	}
	for _, tc := range eventCases {
		raw, err := json.Marshal(tc.data)
		if err != nil {
			t.Fatalf("marshal event %s: %v", tc.typ, err)
		}
		fr := Frame{Type: tc.typ, Payload: raw}
		dst := tc.new()
		if err := DecodePayload(fr, dst); err != nil {
			t.Fatalf("DecodePayload event %s: %v", tc.typ, err)
		}
		wantPtr := reflect.New(reflect.TypeOf(tc.data))
		wantPtr.Elem().Set(reflect.ValueOf(tc.data))
		if !reflect.DeepEqual(dst, wantPtr.Interface()) {
			t.Errorf("event %s round trip mismatch", tc.typ)
		}
	}
	// 非请求类型不能构造响应。
	if _, err := OKFrame(TypeEventNetworkState, 1, nil); err == nil {
		t.Errorf("OKFrame accepted event type")
	}
	if f := ErrorFrame(TypeEventKicked, 1, CodeInternal, ""); f.Type != 0 || f.Payload != nil {
		t.Errorf("ErrorFrame accepted event type")
	}
	if _, err := RequestFrame(TypeEventKicked, &KickedEvent{}); err == nil {
		t.Errorf("RequestFrame accepted event type")
	}
	if _, err := OKFrame(TypeMemberJoin, 1, make(chan int)); err == nil {
		t.Errorf("OKFrame accepted unmarshalable data")
	}
	// 超限请求载荷被拒绝。
	if _, err := RequestFrame(TypeNetworkCreate, NetworkCreateRequest{Name: strings.Repeat("a", MaxControlPayload)}); !errors.Is(err, ErrFrameTooLarge) {
		t.Errorf("oversize request error = %v, want ErrFrameTooLarge", err)
	}
	raw := []byte(`{not-json`)
	if _, err := ParseResponse(Frame{Type: TypePing.ResponseType(), Payload: raw}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("malformed response JSON error = %v", err)
	}
	if _, err := ParseResponse(Frame{Type: TypePing, Payload: raw}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("non-response frame accepted as response")
	}
	// 无 error 对象的失败响应非法。
	if _, err := ParseResponse(Frame{Type: TypePing.ResponseType(), Payload: []byte(`{"id":1,"ok":false}`)}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("error response without error object accepted")
	}
	if _, err := ParseResponse(Frame{Type: TypePing.ResponseType(), Payload: []byte(`{"id":1,"ok":true,"data":{}}`)}); err != nil {
		t.Errorf("valid minimal response rejected: %v", err)
	}
	if got := ErrorFrame(TypePing, 3, CodeInternal, ""); got.Type != TypePing.ResponseType() || !strings.Contains(string(got.Payload), `"INTERNAL"`) {
		t.Errorf("ErrorFrame invalid: %+v", got)
	}
}

func TestNetworkStateJSONGolden(t *testing.T) {
	netID, memberID, svcID := testNetworkID(), testMemberID(), testServiceID()
	state := NetworkState{
		NetworkID: netID,
		Name:      "樱花联机",
		Revision:  7,
		Host:      HostState{DeviceName: "HostPC", Nickname: "房主", Online: true, LastSeenAt: 1800000200},
		Members: []Member{
			{MemberID: memberID, Role: RoleAdmin, DeviceName: "小明的电脑", Nickname: "小明", Online: true, JoinedAt: 1800000100, LastSeenAt: 1800000200},
		},
		Tunnels: []Tunnel{
			{ServiceID: svcID, Name: "Minecraft", Protocol: ProtocolTCP, LocalPort: 25565, ExternalPort: 25565, OwnerType: OwnerTypeMember, OwnerID: memberID, Enabled: true, Online: true, CreatedAt: 1800000100, UpdatedAt: 1800000100},
		},
		CreatedAt: 1800000000,
		UpdatedAt: 1800000200,
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"network_id":"00112233445566778899aabbccddeeff","name":"樱花联机","revision":7,"host":{"device_name":"HostPC","nickname":"房主","online":true,"last_seen_at":1800000200},"members":[{"member_id":"3132333435363738393a3b3c3d3e3f40","role":2,"device_name":"小明的电脑","nickname":"小明","online":true,"joined_at":1800000100,"last_seen_at":1800000200}],"tunnels":[{"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565,"owner_type":"member","owner_id":"3132333435363738393a3b3c3d3e3f40","enabled":true,"online":true,"created_at":1800000100,"updated_at":1800000100}],"created_at":1800000000,"updated_at":1800000200}`
	if string(raw) != want {
		t.Errorf("NetworkState JSON:\n got %s\nwant %s", raw, want)
	}
	// 不应泄漏认证/指纹材料或邀请密钥。
	for _, forbidden := range []string{"device_public_key", "fingerprint_hash", "invite_key", "key_hash", "device_seed", "signature"} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("NetworkState JSON leaks forbidden field %q", forbidden)
		}
	}

	// 空集合必须序列化为 []，省略可选字段。
	empty := NetworkState{NetworkID: netID, Name: "空网络", Revision: 1, Host: HostState{DeviceName: "HostPC"}, Members: []Member{}, Tunnels: []Tunnel{}, CreatedAt: 1800000000, UpdatedAt: 1800000000}
	rawEmpty, _ := json.Marshal(empty)
	for _, wantFrag := range []string{`"members":[]`, `"tunnels":[]`, `"host":{"device_name":"HostPC","online":false}`, `"created_at":1800000000`} {
		if !strings.Contains(string(rawEmpty), wantFrag) {
			t.Errorf("empty NetworkState JSON missing %s: %s", wantFrag, rawEmpty)
		}
	}
	if strings.Contains(string(rawEmpty), `"nickname"`) || strings.Contains(string(rawEmpty), `"lock"`) || strings.Contains(string(rawEmpty), `"quota_disabled"`) || strings.Contains(string(rawEmpty), `"guest_retained"`) {
		t.Errorf("zero optional fields must be omitted: %s", rawEmpty)
	}

	// 锁/配额/访客保留隧道 JSON。
	locked := Tunnel{
		ServiceID: svcID, Name: "Locked", Protocol: ProtocolUDP, LocalPort: 7777, ExternalPort: 7778,
		OwnerType: OwnerTypeMember, OwnerID: memberID, Enabled: true,
		Lock:          &TunnelLock{Level: LockLevelAdmin, ActorID: memberID, ActorRole: RoleAdmin, LockedAt: 1800000300},
		QuotaDisabled: true, GuestRetained: false, Online: false, CreatedAt: 1800000100, UpdatedAt: 1800000300,
	}
	rawLocked, _ := json.Marshal(locked)
	for _, wantFrag := range []string{`"enabled":true`, `"lock":{"level":"admin","actor_id":"3132333435363738393a3b3c3d3e3f40","actor_role":2,"locked_at":1800000300}`, `"quota_disabled":true`, `"online":false`} {
		if !strings.Contains(string(rawLocked), wantFrag) {
			t.Errorf("locked tunnel JSON missing %s: %s", wantFrag, rawLocked)
		}
	}
	if strings.Contains(string(rawLocked), `"guest_retained"`) {
		t.Errorf("false guest_retained must be omitted: %s", rawLocked)
	}
	if !locked.Locked() || locked.Routable(true) {
		t.Errorf("locked tunnel must not be routable")
	}
	// Routable 公式覆盖。
	base := Tunnel{Enabled: true}
	if !base.Routable(true) || base.Routable(false) {
		t.Errorf("base Routable wrong")
	}
	muts := []func(*Tunnel){
		func(t *Tunnel) { t.Enabled = false },
		func(t *Tunnel) { t.Lock = &TunnelLock{Level: LockLevelHost, ActorRole: RoleHost} },
		func(t *Tunnel) { t.QuotaDisabled = true },
		func(t *Tunnel) { t.GuestRetained = true },
	}
	for i, m := range muts {
		tun := base
		m(&tun)
		if tun.Routable(true) {
			t.Errorf("mutation %d: tunnel should not be routable", i)
		}
	}

	// 邀请记录 JSON 只含元数据：绝无 invite_key / key_hash。
	rec := InviteRecord{InviteID: testInviteID(), InviterType: OwnerTypeMember, InviterID: memberID, InviterRole: RolePlayer, TTLSeconds: 600, ExpiresAt: 1800000600, CreatedAt: 1800000000, Status: InviteStatusActive}
	rawRec, _ := json.Marshal(InviteStateEvent{NetworkID: netID, Invites: []InviteRecord{rec}})
	for _, forbidden := range []string{"invite_key", "key_hash", testInviteKeyHex} {
		if strings.Contains(string(rawRec), forbidden) {
			t.Errorf("InviteRecord JSON leaks %q: %s", forbidden, rawRec)
		}
	}
	if strings.Contains(string(rawRec), `"invalid_reason"`) || strings.Contains(string(rawRec), `"invalidated_at"`) {
		t.Errorf("active InviteRecord must omit invalid_reason/invalidated_at: %s", rawRec)
	}
	wantRecFrag := `{"invite_id":"2122232425262728292a2b2c2d2e2f30","inviter_type":"member","inviter_id":"3132333435363738393a3b3c3d3e3f40","inviter_role":3,"ttl_seconds":600,"expires_at":1800000600,"created_at":1800000000,"status":"active"}`
	if !strings.Contains(string(rawRec), wantRecFrag) {
		t.Errorf("InviteRecord JSON mismatch:\n got %s\nwant fragment %s", rawRec, wantRecFrag)
	}

	// 事件载荷字段。
	rawKick, _ := json.Marshal(KickedEvent{NetworkID: netID, MemberID: memberID, Reason: "kicked"})
	if !strings.Contains(string(rawKick), `"member_id":"3132333435363738393a3b3c3d3e3f40"`) || !strings.Contains(string(rawKick), `"reason":"kicked"`) {
		t.Errorf("KickedEvent JSON: %s", rawKick)
	}
	rawPresence, _ := json.Marshal(HostPresenceEvent{NetworkID: netID, HostOnline: true, Revision: 3})
	if string(rawPresence) != `{"network_id":"00112233445566778899aabbccddeeff","host_online":true,"revision":3}` {
		t.Errorf("HostPresenceEvent JSON: %s", rawPresence)
	}
	rawHello, _ := json.Marshal(StreamHello{NetworkID: netID, ServiceID: svcID, Protocol: ProtocolTCP})
	if string(rawHello) != `{"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","protocol":"tcp"}` {
		t.Errorf("StreamHello JSON: %s", rawHello)
	}
}

const testInviteKeyHex = "404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f"

func TestUnknownJSONFieldsIgnored(t *testing.T) {
	// 前向兼容：接收方必须忽略未知字段。
	raw := `{"id":9,"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565,"future_field":{"nested":[1,2,3]}}`
	var req TunnelCreateRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("unknown field broke decoding: %v", err)
	}
	if req.ID != 9 || req.ServiceID != testServiceID() || req.ExternalPort != 25565 {
		t.Fatalf("decoded known fields wrong: %+v", req)
	}
	// 邀请记录事件含未来字段也应可解析。
	var ev InviteStateEvent
	if err := json.Unmarshal([]byte(`{"network_id":"00112233445566778899aabbccddeeff","invites":[],"future":true}`), &ev); err != nil {
		t.Fatalf("unknown event field rejected: %v", err)
	}
	if ev.Invites == nil || len(ev.Invites) != 0 {
		t.Fatalf("empty invites should decode to empty slice")
	}
	// 已知字段类型错误必须报错（由调用方转 BAD_REQUEST）。
	if err := json.Unmarshal([]byte(`{"id":1,"network_id":123}`), &NetworkGetRequest{}); err == nil {
		t.Fatalf("type-mismatched network_id accepted")
	}
	// 非法角色值可被解析为数字但 Valid 为 false；字符串角色值直接解码失败。
	var r Role
	if err := json.Unmarshal([]byte(`7`), &r); err != nil || r.Valid() {
		t.Fatalf("role 7 = %v, %v (should decode but be invalid)", r, err)
	}
	if err := json.Unmarshal([]byte(`"admin"`), &r); err == nil {
		t.Fatalf("string role accepted; roles must be numeric enum")
	}
}
