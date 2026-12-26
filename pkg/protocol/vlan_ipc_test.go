package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func ipcTestLeaseConfig() IPCLeaseConfig {
	return IPCLeaseConfig{
		NetworkID: vlanTestNetworkID(),
		RoomID:    vlanTestRoomID(1),
		IP:        "10.42.0.150",
		PrefixLen: 24,
		Subnet:    "10.42.0.0/24",
		MTU:       VLANDefaultMTU,
	}
}

func ipcTestEnabledStatus(t *testing.T, cfg IPCLeaseConfig) IPCStatus {
	t.Helper()
	st := IPCStatus{
		State:             IPCStateEnabled,
		Enabled:           true,
		AdapterName:       VLANAdapterName,
		NetworkID:         cfg.NetworkID.String(),
		RoomID:            cfg.RoomID.String(),
		IP:                cfg.IP,
		PrefixLen:         cfg.PrefixLen,
		Subnet:            cfg.Subnet,
		MTU:               cfg.MTU,
		DiscoveryFirewall: true,
		FirewallRules:     4,
		PacketStats:       IPCPacketStats{FromTunPackets: 10, FromTunBytes: 600, ToTunPackets: 9, ToTunBytes: 540, DroppedPackets: 1},
		UpdatedAt:         1800000000,
	}
	if err := st.Validate(); err != nil {
		t.Fatalf("test enabled status invalid: %v", err)
	}
	return st
}

func ipcTestDisabledStatus() IPCStatus {
	return IPCStatus{State: IPCStateDisabled, Enabled: false, DiscoveryFirewall: true, FirewallRules: 0}
}

func ipcMustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return raw
}

func TestIPCFrameWireLayoutAndStream(t *testing.T) {
	if VLANIPCPipeName != `\\.\pipe\GameLinkVlanHelper` || VLANServiceName != "GameLinkVlanHelper" ||
		VLANAdapterName != "GameLink VLAN" || VLANHelperExecutable != "gamelink-vlan-helper.exe" {
		t.Fatalf("IPC/服务常量被改动: pipe=%q service=%q adapter=%q helper=%q", VLANIPCPipeName, VLANServiceName, VLANAdapterName, VLANHelperExecutable)
	}
	hello := IPCHello{Version: VLANIPCVersion, ClientVersion: "0.2.5", ClientPID: 4242}
	payload := ipcMustJSON(t, hello)
	frame, err := EncodeIPCFrame(IPCFrameHello, payload)
	if err != nil {
		t.Fatalf("EncodeIPCFrame(hello): %v", err)
	}
	if len(frame) != VLANIPCHeaderSize+len(payload) || VLANIPCHeaderSize != 8 {
		t.Fatalf("frame len=%d header=%d payload=%d", len(frame), VLANIPCHeaderSize, len(payload))
	}
	if frame[0] != 0x01 || frame[1] != 0x01 || frame[2] != 0 || frame[3] != 0 {
		t.Fatalf("frame header prefix = % x", frame[:4])
	}
	if got := binary.BigEndian.Uint32(frame[4:8]); int(got) != len(payload) {
		t.Fatalf("length field = %d, want %d", got, len(payload))
	}
	decoded, err := DecodeIPCFrame(frame)
	if err != nil || decoded.Type != IPCFrameHello || !bytes.Equal(decoded.Payload, payload) {
		t.Fatalf("DecodeIPCFrame = %+v, %v", decoded, err)
	}
	if IPCFrameHello.String() != "IPC_HELLO" || IPCFrameData.String() != "IPC_DATA" || IPCFrameType(0x99).String() == "" {
		t.Fatal("IPCFrameType.String mismatch")
	}
	for typ, name := range map[IPCFrameType]string{
		IPCFrameHello: "IPC_HELLO", IPCFrameHelloAck: "IPC_HELLO_ACK", IPCFrameRequest: "IPC_REQUEST",
		IPCFrameResponse: "IPC_RESPONSE", IPCFrameEvent: "IPC_EVENT", IPCFrameData: "IPC_DATA",
	} {
		if typ.String() != name {
			t.Errorf("%s String = %q, want %q", name, typ.String(), name)
		}
	}

	// 双向流读写多帧（HELLO → HELLO_ACK → REQUEST → DATA → RESPONSE → EVENT）。
	var stream bytes.Buffer
	cfg := ipcTestLeaseConfig()
	ack := IPCHelloAck{Version: 1, HelperVersion: "1.0.0", ServiceName: VLANServiceName, Status: ipcTestDisabledStatus()}
	req := IPCRequest{ID: 7, Op: IPCOpEnable, Config: &cfg}
	status := ipcTestEnabledStatus(t, cfg)
	resp := IPCResponse{ID: 7, OK: true, Data: ipcMustJSON(t, status)}
	ev := IPCEvent{Kind: IPCEventKindLog, Level: IPCLogLevelInfo, Code: "ENABLED", Message: "vlan adapter enabled"}
	ipv4 := vlanBuildIPv4Packet("10.42.0.150", "10.42.0.255", []byte("broadcast"))
	frames := []struct {
		typ IPCFrameType
		v   any
	}{
		{IPCFrameHello, hello},
		{IPCFrameHelloAck, ack},
		{IPCFrameRequest, req},
		{IPCFrameResponse, resp},
		{IPCFrameEvent, ev},
	}
	for _, f := range frames {
		if err := WriteIPCFrame(&stream, f.typ, ipcMustJSON(t, f.v)); err != nil {
			t.Fatalf("WriteIPCFrame(%s): %v", f.typ, err)
		}
	}
	if err := WriteIPCFrame(&stream, IPCFrameData, ipv4); err != nil {
		t.Fatalf("WriteIPCFrame(data): %v", err)
	}
	rd := bytes.NewReader(stream.Bytes())
	for _, f := range frames {
		got, err := ReadIPCFrame(rd)
		if err != nil {
			t.Fatalf("ReadIPCFrame(%s): %v", f.typ, err)
		}
		if got.Type != f.typ || !bytes.Equal(got.Payload, ipcMustJSON(t, f.v)) {
			t.Fatalf("stream frame %s mismatch: %+v", f.typ, got)
		}
	}
	gotData, err := ReadIPCFrame(rd)
	if err != nil || gotData.Type != IPCFrameData || !bytes.Equal(gotData.Payload, ipv4) {
		t.Fatalf("stream data frame mismatch: %v %v", gotData.Type, err)
	}
	if _, err := ReadIPCFrame(rd); !errors.Is(err, io.EOF) {
		t.Fatalf("clean stream end err = %v, want io.EOF", err)
	}
}

func TestIPCFrameEncodingErrors(t *testing.T) {
	hello := ipcMustJSON(t, IPCHello{Version: 1, ClientVersion: "0.2.5"})
	good, err := EncodeIPCFrame(IPCFrameHello, hello)
	if err != nil {
		t.Fatal(err)
	}
	ipv4 := vlanBuildIPv4Packet("10.42.0.150", "224.0.0.251", []byte("mdns"))
	dataFrame, err := EncodeIPCFrame(IPCFrameData, ipv4)
	if err != nil {
		t.Fatal(err)
	}
	badEncode := map[string]struct {
		typ IPCFrameType
		p   []byte
	}{
		"unknown_type":    {IPCFrameType(0x7f), []byte(`{}`)},
		"zero_type":       {0, []byte(`{}`)},
		"empty_control":   {IPCFrameHello, nil},
		"invalid_json":    {IPCFrameRequest, []byte(`{"id":`)},
		"control_too_big": {IPCFrameEvent, []byte(`{"x":"` + strings.Repeat("a", VLANIPCMaxControlPayload) + `"}`)},
		"data_short":      {IPCFrameData, []byte{0x45}},
		"data_ipv6":       {IPCFrameData, append([]byte{0x60}, make([]byte, 39)...)},
		"data_garbage":    {IPCFrameData, make([]byte, 40)},
		"data_too_big":    {IPCFrameData, make([]byte, MaxVLANIPv4PacketSize+1)},
	}
	for name, tc := range badEncode {
		if _, err := EncodeIPCFrame(tc.typ, tc.p); !errors.Is(err, ErrInvalidIPCFrame) {
			t.Errorf("EncodeIPCFrame(%s) err = %v, want ErrInvalidIPCFrame", name, err)
		}
	}
	// 恰好 65536 字节的合法 JSON 控制载荷可编码；再多 1 字节失败。
	prefix, suffix := `{"x":"`, `"}`
	maxJSON := []byte(prefix + strings.Repeat("a", VLANIPCMaxControlPayload-len(prefix)-len(suffix)) + suffix)
	if len(maxJSON) != VLANIPCMaxControlPayload || !json.Valid(maxJSON) {
		t.Fatalf("test setup max JSON bad: len=%d", len(maxJSON))
	}
	if _, err := EncodeIPCFrame(IPCFrameEvent, maxJSON); err != nil {
		t.Fatalf("max control frame should encode: %v", err)
	}
	if _, err := EncodeIPCFrame(IPCFrameEvent, append([]byte(`{"x":"`), append(bytes.Repeat([]byte("a"), VLANIPCMaxControlPayload), []byte(`"}`)...)...)); !errors.Is(err, ErrInvalidIPCFrame) {
		t.Errorf("oversize control frame err = %v", err)
	}

	mut := func(src []byte, f func(p []byte)) []byte { c := append([]byte(nil), src...); f(c); return c }
	badDecode := map[string][]byte{
		"short":             good[:7],
		"version":           mut(good, func(p []byte) { p[0] = 2 }),
		"reserved_hi":       mut(good, func(p []byte) { p[2] = 1 }),
		"reserved_lo":       mut(good, func(p []byte) { p[3] = 1 }),
		"unknown_type":      mut(good, func(p []byte) { p[1] = 0x7f }),
		"length_mismatch":   mut(good, func(p []byte) { p[7]++ }),
		"trailing_byte":     append(append([]byte(nil), good...), 0x00),
		"invalid_json":      mut(good, func(p []byte) { p[9] = 'x' }),
		"zero_length":       good[:8],
		"data_invalid_ipv4": mut(dataFrame, func(p []byte) { p[8+10] ^= 0xff }),
	}
	for name, pkt := range badDecode {
		if _, err := DecodeIPCFrame(pkt); !errors.Is(err, ErrInvalidIPCFrame) {
			t.Errorf("DecodeIPCFrame(%s) err = %v, want ErrInvalidIPCFrame", name, err)
		}
	}
	// 流读取：中途截断 → io.ErrUnexpectedEOF；头部声明的长度超限在分配前拒绝。
	if _, err := ReadIPCFrame(bytes.NewReader(good[:len(good)-1])); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("truncated payload err = %v, want io.ErrUnexpectedEOF", err)
	}
	if _, err := ReadIPCFrame(bytes.NewReader(good[:3])); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("truncated header err = %v, want io.ErrUnexpectedEOF", err)
	}
	hugeHeader := make([]byte, 8)
	hugeHeader[0], hugeHeader[1] = VLANIPCVersion, byte(IPCFrameHello)
	binary.BigEndian.PutUint32(hugeHeader[4:8], 0xffffffff)
	if _, err := ReadIPCFrame(bytes.NewReader(hugeHeader)); !errors.Is(err, ErrInvalidIPCFrame) {
		t.Errorf("oversize declared header err = %v, want ErrInvalidIPCFrame", err)
	}
	dataHuge := make([]byte, 8)
	dataHuge[0], dataHuge[1] = VLANIPCVersion, byte(IPCFrameData)
	binary.BigEndian.PutUint32(dataHuge[4:8], 1501)
	if _, err := ReadIPCFrame(bytes.NewReader(dataHuge)); !errors.Is(err, ErrInvalidIPCFrame) {
		t.Errorf("oversize data frame err = %v, want ErrInvalidIPCFrame", err)
	}
	// 数据帧载荷校验和非法（遥控）：Decode 也拒绝。
	badIP := append([]byte(nil), ipv4...)
	badIP[10] ^= 0xff
	if _, err := EncodeIPCFrame(IPCFrameData, badIP); !errors.Is(err, ErrInvalidIPCFrame) {
		t.Errorf("data frame bad IPv4 checksum err = %v", err)
	}
}

func TestIPCLeaseConfigValidation(t *testing.T) {
	base := ipcTestLeaseConfig()
	if err := base.Validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	for _, valid := range []IPCLeaseConfig{
		{NetworkID: vlanTestNetworkID(), RoomID: vlanTestRoomID(2), IP: "172.16.0.1", PrefixLen: 16, Subnet: "172.16.0.0/16", MTU: 576},
		{NetworkID: vlanTestNetworkID(), RoomID: vlanTestRoomID(2), IP: "192.168.1.6", PrefixLen: 29, Subnet: "192.168.1.0/29", MTU: 1280},
	} {
		if err := valid.Validate(); err != nil {
			t.Errorf("valid config %+v rejected: %v", valid, err)
		}
	}
	cases := []struct {
		name string
		mod  func(c *IPCLeaseConfig)
	}{
		{"zero_network", func(c *IPCLeaseConfig) { c.NetworkID = NetworkID{} }},
		{"zero_room", func(c *IPCLeaseConfig) { c.RoomID = VLANRoomID{} }},
		{"mtu_low", func(c *IPCLeaseConfig) { c.MTU = 575 }},
		{"mtu_high", func(c *IPCLeaseConfig) { c.MTU = 1401 }},
		{"mtu_zero", func(c *IPCLeaseConfig) { c.MTU = 0 }},
		{"prefix_too_small", func(c *IPCLeaseConfig) { c.PrefixLen = 15; c.Subnet = "10.0.0.0/15" }},
		{"prefix_too_large", func(c *IPCLeaseConfig) { c.PrefixLen = 30; c.Subnet = "10.42.0.0/30"; c.IP = "10.42.0.1" }},
		{"prefix_mismatch", func(c *IPCLeaseConfig) { c.PrefixLen = 16 }},
		{"subnet_host_bits", func(c *IPCLeaseConfig) { c.Subnet = "10.42.0.1/24" }},
		{"subnet_noncanonical", func(c *IPCLeaseConfig) { c.Subnet = "010.42.0.0/24" }},
		{"subnet_public", func(c *IPCLeaseConfig) { c.Subnet = "192.0.2.0/24"; c.IP = "192.0.2.1" }},
		{"subnet_ipv6", func(c *IPCLeaseConfig) { c.Subnet = "fd00::/64"; c.IP = "fd00::1" }},
		{"subnet_empty", func(c *IPCLeaseConfig) { c.Subnet = "" }},
		{"ip_outside", func(c *IPCLeaseConfig) { c.IP = "10.43.0.5" }},
		{"ip_network", func(c *IPCLeaseConfig) { c.IP = "10.42.0.0" }},
		{"ip_broadcast", func(c *IPCLeaseConfig) { c.IP = "10.42.0.255" }},
		{"ip_ipv6", func(c *IPCLeaseConfig) { c.IP = "fd00::1" }},
		{"ip_malformed", func(c *IPCLeaseConfig) { c.IP = "10.42.0.999" }},
		{"ip_leading_zero", func(c *IPCLeaseConfig) { c.IP = "10.42.0.0150" }},
	}
	for _, tc := range cases {
		cfg := base
		tc.mod(&cfg)
		if err := cfg.Validate(); !errors.Is(err, ErrInvalidIPCConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidIPCConfig", tc.name, err)
		}
	}
}

func TestIPCRequestValidationAndRoundTrip(t *testing.T) {
	cfg := ipcTestLeaseConfig()
	boolPtr := func(b bool) *bool { return &b }
	valid := []IPCRequest{
		{ID: 1, Op: IPCOpEnable, Config: &cfg},
		{ID: 2, Op: IPCOpEnable, Config: &cfg, Options: &IPCOptions{DiscoveryFirewall: boolPtr(false)}},
		{ID: 3, Op: IPCOpUpdateLease, Config: &cfg},
		{ID: 4, Op: IPCOpConfigure, Options: &IPCOptions{DiscoveryFirewall: boolPtr(true)}},
		{ID: 5, Op: IPCOpDisable},
		{ID: 6, Op: IPCOpStatus},
		{ID: 7, Op: IPCOpPing},
	}
	for _, r := range valid {
		if !ValidIPCOp(r.Op) {
			t.Errorf("ValidIPCOp(%q) = false", r.Op)
		}
		if err := r.Validate(); err != nil {
			t.Errorf("valid request %+v rejected: %v", r, err)
		}
		raw := ipcMustJSON(t, r)
		back, err := ParseIPCRequest(raw)
		if err != nil {
			t.Fatalf("ParseIPCRequest: %v", err)
		}
		if err := back.Validate(); err != nil {
			t.Fatalf("roundtrip request invalid: %v (%s)", err, raw)
		}
		if !reflect.DeepEqual(*back, r) {
			t.Errorf("request roundtrip mismatch:\n got %+v\nwant %+v", *back, r)
		}
	}
	raw := ipcMustJSON(t, valid[0])
	for _, key := range []string{`"id":1`, `"op":"enable"`, `"config":{`, `"network_id":"00112233445566778899aabbccddeeff"`,
		`"room_id":"0102030405060708"`, `"ip":"10.42.0.150"`, `"prefix_len":24`, `"subnet":"10.42.0.0/24"`, `"mtu":1400`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("enable request JSON missing %s: %s", key, raw)
		}
	}
	if strings.Contains(string(raw), `"options"`) {
		t.Errorf("nil options should be omitted: %s", raw)
	}
	for _, op := range []string{"", "ENABLE", "renew", "dhcp", "enable "} {
		if ValidIPCOp(op) {
			t.Errorf("ValidIPCOp(%q) = true, want false", op)
		}
	}

	bad := map[string]IPCRequest{
		"zero_id":           {ID: 0, Op: IPCOpStatus},
		"unknown_op":        {ID: 1, Op: "renew"},
		"empty_op":          {ID: 1},
		"enable_no_config":  {ID: 1, Op: IPCOpEnable},
		"update_no_config":  {ID: 1, Op: IPCOpUpdateLease},
		"configure_no_opts": {ID: 1, Op: IPCOpConfigure},
		"configure_config":  {ID: 1, Op: IPCOpConfigure, Config: &cfg, Options: &IPCOptions{}},
		"disable_config":    {ID: 1, Op: IPCOpDisable, Config: &cfg},
		"status_options":    {ID: 1, Op: IPCOpStatus, Options: &IPCOptions{}},
		"ping_config":       {ID: 1, Op: IPCOpPing, Config: &cfg},
		"enable_bad_cfg": func() IPCRequest {
			c := cfg
			c.IP = "10.43.0.1"
			return IPCRequest{ID: 1, Op: IPCOpEnable, Config: &c}
		}(),
	}
	for name, r := range bad {
		if err := r.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		} else if !errors.Is(err, ErrInvalidIPCRequest) && !errors.Is(err, ErrInvalidIPCConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidIPCRequest or ErrInvalidIPCConfig", name, err)
		}
	}
	if _, err := ParseIPCRequest([]byte(`{"id":`)); !errors.Is(err, ErrInvalidIPCMessage) {
		t.Errorf("ParseIPCRequest invalid JSON err = %v", err)
	}
	// 未知字段被忽略（前向兼容）；缺失字段按零值校验失败。
	if back, err := ParseIPCRequest([]byte(`{"id":9,"op":"status","future_field":true}`)); err != nil || back.Validate() != nil {
		t.Fatalf("unknown field should be ignored: %+v %v", back, err)
	}
}

func TestIPCStatusHelloAckAndEvents(t *testing.T) {
	cfg := ipcTestLeaseConfig()
	enabled := ipcTestEnabledStatus(t, cfg)
	disabled := ipcTestDisabledStatus()
	if err := disabled.Validate(); err != nil {
		t.Fatalf("disabled status invalid: %v", err)
	}
	errStatus := IPCStatus{State: IPCStateError, Enabled: false, LastError: &IPCError{Code: IPCCodeAdapterError, Message: "wintun open failed"}}
	if err := errStatus.Validate(); err != nil {
		t.Fatalf("error status invalid: %v", err)
	}
	badStatus := map[string]IPCStatus{
		"bad_state":           {State: "running", Enabled: false},
		"disabled_enabled":    {State: IPCStateDisabled, Enabled: true},
		"enabled_disabled":    {State: IPCStateEnabled, Enabled: false},
		"error_no_last_error": {State: IPCStateError, Enabled: false},
		"last_error_no_code":  {State: IPCStateError, Enabled: false, LastError: &IPCError{Message: "x"}},
		"negative_rules":      {State: IPCStateDisabled, Enabled: false, FirewallRules: -1},
		"enabled_bad_config":  {State: IPCStateEnabled, Enabled: true, NetworkID: "zz", RoomID: cfg.RoomID.String(), IP: cfg.IP, PrefixLen: 24, Subnet: cfg.Subnet, MTU: 1400},
	}
	for name, st := range badStatus {
		if err := st.Validate(); !errors.Is(err, ErrInvalidIPCMessage) {
			t.Errorf("%s: err = %v, want ErrInvalidIPCMessage", name, err)
		}
	}
	// 状态 JSON 往返。
	var back IPCStatus
	if err := IPCDecodeJSON(ipcMustJSON(t, enabled), &back); err != nil || !reflect.DeepEqual(back, enabled) {
		t.Fatalf("status roundtrip: %+v %v", back, err)
	}
	for _, key := range []string{`"state":"enabled"`, `"enabled":true`, `"adapter_name":"GameLink VLAN"`, `"firewall_rules":4`,
		`"packet_stats":{`, `"from_tun_packets":10`} {
		if !strings.Contains(string(ipcMustJSON(t, enabled)), key) {
			t.Errorf("status JSON missing %s", key)
		}
	}

	// HELLO / HELLO_ACK。
	hello := IPCHello{Version: 1, ClientVersion: "0.2.5", ClientPID: 1234}
	if err := hello.Validate(); err != nil {
		t.Fatalf("hello valid: %v", err)
	}
	parsedHello, err := ParseIPCHello(ipcMustJSON(t, hello))
	if err != nil || *parsedHello != hello {
		t.Fatalf("ParseIPCHello: %+v %v", parsedHello, err)
	}
	for _, h := range []IPCHello{{Version: 2, ClientVersion: "0.2.5"}, {Version: 0}, {Version: 1, ClientVersion: ""}, {Version: 1, ClientVersion: "bad version"}, {Version: 1, ClientVersion: strings.Repeat("1", 33)}} {
		if err := h.Validate(); !errors.Is(err, ErrInvalidIPCMessage) {
			t.Errorf("invalid hello %+v err = %v", h, err)
		}
	}
	if _, err := ParseIPCHello([]byte(`{"version":`)); !errors.Is(err, ErrInvalidIPCMessage) {
		t.Errorf("ParseIPCHello bad JSON err = %v", err)
	}
	ack := IPCHelloAck{Version: 1, HelperVersion: "1.0.0", ServiceName: VLANServiceName, Status: disabled}
	if err := ack.Validate(); err != nil {
		t.Fatalf("ack valid: %v", err)
	}
	parsedAck, err := ParseIPCHelloAck(ipcMustJSON(t, ack))
	if err != nil || !reflect.DeepEqual(*parsedAck, ack) {
		t.Fatalf("ParseIPCHelloAck: %+v %v", parsedAck, err)
	}
	for name, a := range map[string]IPCHelloAck{
		"version":      {Version: 2, HelperVersion: "1.0.0", ServiceName: VLANServiceName, Status: disabled},
		"bad_version":  {Version: 1, HelperVersion: "", ServiceName: VLANServiceName, Status: disabled},
		"service_name": {Version: 1, HelperVersion: "1.0.0", ServiceName: "Other", Status: disabled},
		"status":       {Version: 1, HelperVersion: "1.0.0", ServiceName: VLANServiceName, Status: IPCStatus{State: "bogus"}},
	} {
		if err := a.Validate(); !errors.Is(err, ErrInvalidIPCMessage) {
			t.Errorf("ack %s err = %v", name, err)
		}
	}

	// 响应/事件。
	okResp := IPCResponse{ID: 7, OK: true, Data: ipcMustJSON(t, enabled)}
	rawResp := ipcMustJSON(t, okResp)
	parsedResp, err := ParseIPCResponse(rawResp)
	if err != nil {
		t.Fatalf("ParseIPCResponse ok: %v", err)
	}
	gotStatus, err := parsedResp.DecodeStatus()
	if err != nil || gotStatus != enabled {
		t.Fatalf("DecodeStatus: %+v %v", gotStatus, err)
	}
	errResp := IPCResponse{ID: 8, OK: false, Error: &IPCError{Code: IPCCodeNotEnabled, Message: "not enabled"}}
	parsedErr, err := ParseIPCResponse(ipcMustJSON(t, errResp))
	if err != nil {
		t.Fatalf("ParseIPCResponse err: %v", err)
	}
	if _, err := parsedErr.DecodeStatus(); err == nil {
		t.Fatal("DecodeStatus on error response should fail")
	} else {
		var ipcErr *IPCError
		if !errors.As(err, &ipcErr) || ipcErr.Code != IPCCodeNotEnabled {
			t.Fatalf("DecodeStatus error = %v", err)
		}
		if got := ipcErr.Error(); !strings.Contains(got, IPCCodeNotEnabled) || !strings.Contains(got, "not enabled") {
			t.Errorf("IPCError.Error() = %q", got)
		}
	}
	var nilErr *IPCError
	if nilErr.Error() != "<nil>" || (&IPCError{Code: "X"}).Error() != "X" {
		t.Error("IPCError.Error formatting mismatch")
	}
	for name, raw := range map[string][]byte{
		"bad_json":        []byte(`{"id":`),
		"not_ok_no_error": []byte(`{"id":1,"ok":false}`),
		"ok_no_data":      []byte(`{"id":1,"ok":true}`),
		"ok_null_data":    []byte(`{"id":1,"ok":true,"data":null}`),
	} {
		r, err := ParseIPCResponse(raw)
		if name == "ok_null_data" {
			if err == nil {
				if _, err2 := r.DecodeStatus(); err2 == nil {
					t.Errorf("%s: DecodeStatus should fail", name)
				}
			}
			continue
		}
		if !errors.Is(err, ErrInvalidIPCMessage) {
			t.Errorf("%s: err = %v, want ErrInvalidIPCMessage", name, err)
		}
	}
	if _, err := (&IPCResponse{ID: 1, OK: false}).DecodeStatus(); err == nil {
		t.Error("DecodeStatus on missing error should fail")
	}
	var nilResp *IPCResponse
	if _, err := nilResp.DecodeStatus(); !errors.Is(err, ErrInvalidIPCMessage) {
		t.Errorf("nil response DecodeStatus err = %v", err)
	}

	events := []IPCEvent{
		{Kind: IPCEventKindState, Status: &enabled},
		{Kind: IPCEventKindState, Status: &disabled},
		{Kind: IPCEventKindLog, Level: IPCLogLevelInfo, Code: "ENABLED", Message: "已启用"},
		{Kind: IPCEventKindError, Code: IPCCodeFirewallError, Message: "rule apply failed"},
	}
	for _, ev := range events {
		if err := ev.Validate(); err != nil {
			t.Errorf("valid event %+v rejected: %v", ev, err)
		}
		parsed, err := ParseIPCEvent(ipcMustJSON(t, ev))
		if err != nil || !reflect.DeepEqual(*parsed, ev) {
			t.Errorf("ParseIPCEvent roundtrip: %+v %v", parsed, err)
		}
	}
	badEvents := map[string]IPCEvent{
		"bad_kind":        {Kind: "noise"},
		"state_no_status": {Kind: IPCEventKindState},
		"state_bad_stat":  {Kind: IPCEventKindState, Status: &IPCStatus{State: "bogus"}},
		"log_bad_level":   {Kind: IPCEventKindLog, Level: "trace", Message: "x"},
		"log_with_status": {Kind: IPCEventKindLog, Level: IPCLogLevelInfo, Status: &disabled},
		"error_no_code":   {Kind: IPCEventKindError, Message: "x"},
		"error_status":    {Kind: IPCEventKindError, Code: "X", Status: &disabled},
		"too_long":        {Kind: IPCEventKindLog, Level: IPCLogLevelInfo, Message: strings.Repeat("a", VLANIPCMaxLogMessageBytes+1)},
		"code_too_long":   {Kind: IPCEventKindError, Code: strings.Repeat("a", 65)},
	}
	for name, ev := range badEvents {
		if err := ev.Validate(); !errors.Is(err, ErrInvalidIPCMessage) {
			t.Errorf("%s: err = %v, want ErrInvalidIPCMessage", name, err)
		}
	}
	if _, err := ParseIPCEvent([]byte(`{`)); !errors.Is(err, ErrInvalidIPCMessage) {
		t.Errorf("ParseIPCEvent bad JSON err = %v", err)
	}
}
