package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestStreamHelloFrameShapeAndRead 验证成员/房主中继流前导：类型 0xC0、仅含协议规定的三个字段
// （不含任何目标主机/地址/端口字段），并可被对端正确读回。
func TestStreamHelloFrameShapeAndRead(t *testing.T) {
	nid := protocol.NetworkID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	sid := protocol.ServiceID{9, 8, 7, 6, 5, 4, 3, 2}
	frame, err := streamHelloFrame(protocol.StreamHello{NetworkID: nid, ServiceID: sid, Protocol: "tcp"})
	if err != nil {
		t.Fatalf("streamHelloFrame: %v", err)
	}
	if frame.Type != protocol.TypeStreamHello || frame.Flags != 0 {
		t.Fatalf("unexpected frame header: type=%#x flags=%d", frame.Type, frame.Flags)
	}
	if len(frame.Payload) > protocol.MaxStreamPreamblePayload {
		t.Fatalf("preamble too large: %d", len(frame.Payload))
	}
	var raw map[string]any
	if err := json.Unmarshal(frame.Payload, &raw); err != nil {
		t.Fatalf("preamble not JSON: %v", err)
	}
	if len(raw) != 3 {
		t.Fatalf("STREAM_HELLO must contain exactly 3 fields, got %v", raw)
	}
	for _, k := range []string{"network_id", "service_id", "protocol"} {
		if _, ok := raw[k]; !ok {
			t.Fatalf("STREAM_HELLO missing %q: %v", k, raw)
		}
	}
	for _, forbidden := range []string{"host", "hostname", "address", "addr", "port", "local_port", "external_port", "target"} {
		if strings.Contains(strings.ToLower(string(frame.Payload)), forbidden) {
			t.Fatalf("STREAM_HELLO must not carry target addressing (found %q): %s", forbidden, frame.Payload)
		}
	}
	if raw["protocol"] != "tcp" {
		t.Fatalf("protocol = %v", raw["protocol"])
	}
	wire, err := protocol.EncodeFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := readStreamHello(bytes.NewReader(wire))
	if err != nil {
		t.Fatalf("readStreamHello: %v", err)
	}
	if sh.NetworkID != nid || sh.ServiceID != sid || sh.Protocol != "tcp" {
		t.Fatalf("round-trip mismatch: %+v", sh)
	}
}

// TestReadStreamHelloRejectsBadPreambles 验证前导校验：非 STREAM_HELLO 类型、非法 JSON、超限载荷均拒绝。
func TestReadStreamHelloRejectsBadPreambles(t *testing.T) {
	// 非 STREAM_HELLO 类型
	wire, _ := protocol.EncodeFrame(protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"network_id":"00112233445566778899aabbccddeeff"}`)})
	if _, err := readStreamHello(bytes.NewReader(wire)); err == nil {
		t.Fatal("non-STREAM_HELLO first frame accepted")
	}
	// 非法 JSON
	wire, _ = protocol.EncodeFrame(protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte(`{bad`)})
	if _, err := readStreamHello(bytes.NewReader(wire)); err == nil {
		t.Fatal("malformed STREAM_HELLO JSON accepted")
	}
	// 超限前导（> 1024）
	big := append([]byte(`{"network_id":"`), bytes.Repeat([]byte("a"), 1100)...)
	big = append(big, '"', '}')
	wire, err := protocol.EncodeFrame(protocol.Frame{Type: protocol.TypeStreamHello, Payload: big})
	if err != nil {
		t.Fatal(err)
	}
	_, rerr := readStreamHello(bytes.NewReader(wire))
	if !errors.Is(rerr, protocol.ErrFrameTooLarge) {
		t.Fatalf("oversized preamble: want ErrFrameTooLarge, got %v", rerr)
	}
	// 空流（无首帧）
	if _, err := readStreamHello(bytes.NewReader(nil)); !errors.Is(err, io.EOF) {
		t.Fatalf("empty stream: want EOF, got %v", err)
	}
}

// TestDesiredListenerServicesFiltersAndDedups 验证快照 → 回环监听计划：仅合法 tcp/udp 服务参与，
// 键为 (protocol, external_port)，重复键只保留 service_id 排序在前的服务。
func TestDesiredListenerServicesFiltersAndDedups(t *testing.T) {
	mk := func(id byte, proto string, ext int) protocol.Service {
		return protocol.Service{ServiceID: protocol.ServiceID{0, 0, 0, 0, 0, 0, 0, id}, Name: "svc", Protocol: proto, LocalPort: 25565, ExternalPort: ext}
	}
	services := []protocol.Service{
		mk(5, "tcp", 25565),
		mk(2, "tcp", 25565), // 与 id=5 同键：保留 id 较小的 id=2
		mk(3, "udp", 25565), // 不同协议同端口：允许，独立监听
		mk(4, "http", 8080), // 非法协议：忽略
		mk(6, "tcp", 0),     // 非法端口：忽略
		mk(7, "udp", 70000), // 非法端口：忽略
		mk(8, "tcp", 12345), // 合法且唯一
		mk(9, "udp", 0),     // 非法端口：忽略
	}
	got := desiredListenerServices(services)
	if len(got) != 3 {
		t.Fatalf("desired listeners = %d (%v), want 3", len(got), got)
	}
	if svc, ok := got[listenerKey{"tcp", 25565}]; !ok || svc.ServiceID[7] != 2 {
		t.Fatalf("tcp/25565 should keep lowest service id: %+v ok=%v", svc, ok)
	}
	if svc, ok := got[listenerKey{"udp", 25565}]; !ok || svc.ServiceID[7] != 3 {
		t.Fatalf("udp/25565 missing or wrong: %+v ok=%v", svc, ok)
	}
	if svc, ok := got[listenerKey{"tcp", 12345}]; !ok || svc.ServiceID[7] != 8 {
		t.Fatalf("tcp/12345 missing or wrong: %+v ok=%v", svc, ok)
	}
	for k := range got {
		if k.Protocol != "tcp" && k.Protocol != "udp" {
			t.Fatalf("unexpected protocol in listener plan: %+v", k)
		}
		if k.ExternalPort < 1 || k.ExternalPort > 65535 {
			t.Fatalf("unexpected port in listener plan: %+v", k)
		}
	}
}

// TestDiffServices 验证房主侧服务快照差异：仅被修改或删除的服务需要回收 UDP flow。
func TestDiffServices(t *testing.T) {
	s := func(id byte, name string, localPort, extPort int) protocol.Service {
		return protocol.Service{ServiceID: protocol.ServiceID{0, 0, 0, 0, 0, 0, 0, id}, Name: name, Protocol: "udp", LocalPort: localPort, ExternalPort: extPort}
	}
	old := []protocol.Service{s(1, "unchanged", 1000, 2000), s(2, "renamed", 1000, 2001), s(3, "reported", 1000, 2002), s(4, "removed", 1000, 2003)}
	new := []protocol.Service{s(1, "unchanged", 1000, 2000), s(2, "renamed2", 1000, 2001), s(3, "reported", 1001, 2002), s(5, "added", 1000, 2004)}
	got := diffServices(old, new)
	want := map[protocol.ServiceID]bool{s(2, "", 0, 0).ServiceID: true, s(3, "", 0, 0).ServiceID: true, s(4, "", 0, 0).ServiceID: true}
	if len(got) != len(want) {
		t.Fatalf("diffServices = %v, want %d ids", got, len(want))
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("unexpected dropped service id %s", id)
		}
	}
	if len(diffServices(nil, new)) != 0 {
		t.Fatal("no old snapshot should mean no drops")
	}
}

// TestBackoffDelayBounds 验证指数退避：min × 2^attempt 封顶 max，并带 ±25% 抖动。
func TestBackoffDelayBounds(t *testing.T) {
	m := &Manager{opts: Options{ReconnectMinDelay: 100 * time.Millisecond, ReconnectMaxDelay: 1600 * time.Millisecond}}
	base := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 1600 * time.Millisecond, 1600 * time.Millisecond, 1600 * time.Millisecond}
	for attempt, b := range base {
		for i := 0; i < 25; i++ {
			d := m.backoffDelay(attempt)
			lo := time.Duration(float64(b) * 0.75)
			hi := time.Duration(float64(b) * 1.25)
			if d < lo || d > hi {
				t.Fatalf("attempt %d delay %v outside [%v, %v]", attempt, d, lo, hi)
			}
		}
	}
	// 默认参数：0.5s 起、上限 10s
	def := (&Manager{opts: Options{}.withDefaults()}).backoffDelay(0)
	if def < 375*time.Millisecond || def > 625*time.Millisecond {
		t.Fatalf("default first backoff %v outside [375ms, 625ms]", def)
	}
	capd := (&Manager{opts: Options{}.withDefaults()}).backoffDelay(20)
	if capd < 7500*time.Millisecond || capd > 12500*time.Millisecond {
		t.Fatalf("default capped backoff %v outside [7.5s, 12.5s]", capd)
	}
}

// TestMemberFlowExpiryAndFlowIDAllocation 白盒验证成员 UDP flow 的空闲回收（清理 flows/flowByID/flowIDs）
// 与 flow_id 非零且在本连接内唯一。
func TestMemberFlowExpiryAndFlowIDAllocation(t *testing.T) {
	s := newMemberSession(&Manager{}, protocol.NetworkID{1}, netip.MustParseAddr("127.77.0.1"), nil)
	s.idleTimeout = 5 * time.Second
	now := time.Now()
	old := &memberUDPFlow{flowID: 11, serviceID: protocol.ServiceID{1}, src: netip.MustParseAddrPort("127.0.0.1:40001"), lastActivity: now.Add(-6 * time.Second)}
	fresh := &memberUDPFlow{flowID: 22, serviceID: protocol.ServiceID{1}, src: netip.MustParseAddrPort("127.0.0.1:40002"), lastActivity: now.Add(-1 * time.Second)}
	s.flows = map[memberFlowKey]*memberUDPFlow{
		{old.serviceID, old.src}:     old,
		{fresh.serviceID, fresh.src}: fresh,
	}
	s.flowByID = map[flowLookup]*memberUDPFlow{
		{old.serviceID, old.flowID}:     old,
		{fresh.serviceID, fresh.flowID}: fresh,
	}
	s.flowIDs = map[uint32]struct{}{11: {}, 22: {}}
	s.expireFlowsLocked(now)
	if len(s.flows) != 1 || s.flows[memberFlowKey{fresh.serviceID, fresh.src}] != fresh {
		t.Fatalf("expected only fresh flow to survive expiry: %+v", s.flows)
	}
	if len(s.flowByID) != 1 || len(s.flowIDs) != 1 {
		t.Fatalf("expired flow not removed from lookup maps: byID=%d ids=%d", len(s.flowByID), len(s.flowIDs))
	}
	if _, ok := s.flowIDs[11]; ok {
		t.Fatal("expired flow id still reserved")
	}
	// 分配大量 flow_id：非零、互不相同、不复用已占用 ID。
	for i := 0; i < 2000; i++ {
		id := s.allocFlowIDLocked()
		if id == 0 {
			t.Fatal("allocated zero flow id")
		}
		if _, used := s.flowIDs[id]; used {
			t.Fatalf("allocated duplicate flow id %d", id)
		}
		s.flowIDs[id] = struct{}{}
	}
}

// TestClassifyCloseCodes 验证连接级应用错误码到客户端语义的映射（终态 vs 可重连）。
func TestClassifyCloseCodes(t *testing.T) {
	remote := func(code protocol.ConnErrorCode) error {
		return &quic.ApplicationError{Remote: true, ErrorCode: quic.ApplicationErrorCode(code), ErrorMessage: "remote"}
	}
	local := func(code protocol.ConnErrorCode) error {
		return &quic.ApplicationError{Remote: false, ErrorCode: quic.ApplicationErrorCode(code)}
	}
	// 成员侧
	cases := []struct {
		err      error
		wantNil  bool
		wantCode string
		terminal bool
	}{
		{remote(protocol.ConnErrKicked), false, ErrCodeKicked, true},
		{remote(protocol.ConnErrRoomClosed), false, ErrCodeRoomClosed, true},
		{remote(protocol.ConnErrGoingAway), false, ErrCodeServerRestarting, false},
		{remote(protocol.ConnErrProtocolError), false, ErrCodeProtocolError, true},
		{remote(protocol.ConnErrAuthFailed), false, protocol.CodeUnauthorized, true},
		{remote(protocol.ConnErrServerBusy), false, protocol.CodeServerBusy, false},
		{remote(protocol.ConnErrRateLimited), false, protocol.CodeRateLimited, false},
		{remote(protocol.ConnErrorCode(0x1999)), true, "", false},
		{local(protocol.ConnErrKicked), true, "", false}, // 本地主动关闭不是“被踢”
		{errors.New("transport reset"), true, "", false},
	}
	for _, tc := range cases {
		got := classifyMemberClose(tc.err)
		if tc.wantNil {
			if got != nil {
				t.Fatalf("member classify(%v) = %+v, want nil", tc.err, got)
			}
			continue
		}
		if got == nil || got.Code != tc.wantCode || got.Terminal != tc.terminal {
			t.Fatalf("member classify(%v) = %+v, want code=%s terminal=%v", tc.err, got, tc.wantCode, tc.terminal)
		}
	}
	// 房主侧：KICKED/ROOM_CLOSED 不适用于房主（按普通断开处理）；其余同理。
	if got := classifyHostClose(remote(protocol.ConnErrKicked)); got != nil && got.Terminal {
		t.Fatalf("host should not treat ConnErrKicked as terminal kick: %+v", got)
	}
	if got := classifyHostClose(remote(protocol.ConnErrGoingAway)); got == nil || got.Terminal {
		t.Fatalf("host going-away should be transient: %+v", got)
	}
	if got := classifyHostClose(remote(protocol.ConnErrProtocolError)); got == nil || !got.Terminal {
		t.Fatalf("host protocol error should be terminal: %+v", got)
	}
	if got := classifyHostClose(remote(protocol.ConnErrAuthFailed)); got == nil || !got.Terminal || got.Code != protocol.CodeUnauthorized {
		t.Fatalf("host auth-failed close should be terminal UNAUTHORIZED: %+v", got)
	}
	if got := classifyHostClose(errors.New("idle timeout")); got != nil {
		t.Fatalf("transport error should be plain transient reconnect: %+v", got)
	}
}

// TestAsClientErrorAndMappings 验证错误归一化：超时/取消/网络/API 错误码与中文说明。
func TestAsClientErrorAndMappings(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ce := asClientError(context.DeadlineExceeded, context.Background()); ce.Code != ErrCodeTimeout || ce.Terminal {
		t.Fatalf("deadline exceeded → %+v", ce)
	}
	if ce := asClientError(context.Canceled, ctx); ce.Code != ErrCodeCanceled || ce.Terminal {
		t.Fatalf("canceled → %+v", ce)
	}
	if ce := asClientError(errors.New("no route to host"), nil); ce.Code != ErrCodeNetwork || ce.Terminal {
		t.Fatalf("network error → %+v", ce)
	}
	apiErr := &protocol.APIError{Code: protocol.CodeRateLimited, Message: "slow down", RetryAfterMS: 1500}
	if ce := asClientError(apiErr, nil); ce.Code != protocol.CodeRateLimited || ce.Terminal || ce.RetryAfterMS != 1500 {
		t.Fatalf("rate limited API error → %+v", ce)
	}
	if ce := asClientError(&protocol.APIError{Code: protocol.CodePortConflict}, nil); ce.Code != protocol.CodePortConflict || !ce.Terminal || ce.Message == "" {
		t.Fatalf("port conflict API error → %+v", ce)
	}
	if ErrorCode(nil) != "" || IsTerminal(nil) || ErrorCode(errors.New("x")) != ErrCodeInternal {
		t.Fatal("nil/unknown error helpers wrong")
	}
	// 所有已知 API 错误码都有中文说明
	for _, code := range []string{protocol.CodeBadRequest, protocol.CodeUnsupportedVersion, protocol.CodeUnauthorized, protocol.CodeForbidden,
		protocol.CodeNotAuthenticated, protocol.CodeAlreadyAuthenticated, protocol.CodeRateLimited, protocol.CodeServerBusy, protocol.CodeInviteInvalid,
		protocol.CodeInviteExpired, protocol.CodeInviteExpiryInvalid, protocol.CodeRoomNotFound, protocol.CodeRoomLimit, protocol.CodeServiceNotFound,
		protocol.CodeServiceLimit, protocol.CodePortConflict, protocol.CodeMemberNotFound, protocol.CodeMemberLimit, protocol.CodeDeviceRevoked,
		protocol.CodeUnsupportedMessage, protocol.CodeInternal} {
		if msg := apiErrorText(code); msg == "" || strings.Contains(msg, "服务端返回错误") {
			t.Fatalf("missing dedicated message for API code %s: %q", code, msg)
		}
	}
}

// TestHostKeyHintAndDefaultDeviceName 验证脱敏提示与默认设备名。
func TestHostKeyHintAndDefaultDeviceName(t *testing.T) {
	full := "glhost_" + strings.Repeat("a", 48) + "wxyz"
	hint := hostKeyHint(full)
	if hint != "glhost_••••wxyz" || strings.Contains(hint, strings.Repeat("a", 4)) {
		t.Fatalf("hostKeyHint = %q", hint)
	}
	if got := hostKeyHint("glhost_short"); !strings.HasPrefix(got, "glhost_••••") {
		t.Fatalf("short host key hint = %q", got)
	}
	if dn := defaultDeviceName(); dn == "" || !protocol.ValidName(dn) {
		t.Fatalf("defaultDeviceName = %q (must be a valid name)", dn)
	}
}
