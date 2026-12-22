package client

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// testNonce 返回固定的非零 32 字节挑战（仅测试用）。
func testNonce() protocol.Nonce {
	return protocol.Nonce{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f,
		0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2a, 0x2b, 0x2c, 0x2d, 0x2e, 0x2f}
}

// TestProbeSendsOnlyHandshake 验证 TOFU 指纹探测只完成 TLS/QUIC 握手：
// 不打开任何流、不发送任何数据报/帧、不发送凭据，随后立即关闭连接。
func TestProbeSendsOnlyHandshake(t *testing.T) {
	cert, err := transport.GenerateSelfSignedCert("probe-target", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	ln, err := quic.Listen(udp, transport.ServerTLSConfig(cert.Certificate), transport.ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan *quic.Conn, 8)
	go func() {
		for {
			conn, err := ln.Accept(context.Background())
			if err != nil {
				return
			}
			accepted <- conn
		}
	}()
	addr := udp.LocalAddr().String()
	// 探测在握手完成后立即关闭连接；高负载下服务端可能先处理 CONNECTION_CLOSE 而不再把该连接交给 Accept。
	// 这属于服务端调度竞态而非探测行为问题：多探测几次，只要有一个连接被服务端 Accept 到即可检查
	// “无流、无数据报、无凭据”的性质（每次探测行为完全一致）。
	var conn *quic.Conn
	for attempt := 0; attempt < 8 && conn == nil; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		fp, perr := probeTLSFingerprint(ctx, addr)
		cancel()
		if perr != nil {
			t.Fatalf("probeTLSFingerprint(attempt %d): %v", attempt, perr)
		}
		if fp != cert.Fingerprint {
			t.Fatalf("probe fingerprint %s != cert fingerprint %s", fp, cert.Fingerprint)
		}
		select {
		case conn = <-accepted:
		case <-time.After(400 * time.Millisecond):
		}
	}
	if conn == nil {
		t.Fatal("probe did not complete QUIC handshake (no connection delivered to server Accept)")
	}
	// 不应打开任何流
	sctx, scancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	_, serr := conn.AcceptStream(sctx)
	scancel()
	if serr == nil {
		t.Fatal("probe opened a client stream")
	}
	// 不应发送任何数据报
	dctx, dcancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	_, derr := conn.ReceiveDatagram(dctx)
	dcancel()
	if derr == nil {
		t.Fatal("probe sent a datagram")
	}
	// 探测完成后连接被立即关闭（无任何应用层帧/凭据）。
	select {
	case <-conn.Context().Done():
	case <-time.After(2 * time.Second):
		t.Fatal("probe did not close its connection")
	}
}

// TestDialFingerprintMismatchRejected 验证固定指纹不符时 TLS 握手即被中止，客户端得到
// 包装 transport.ErrFingerprintMismatch 的终态错误，不会打开控制流或发送 HELLO/凭据。
func TestDialFingerprintMismatchRejected(t *testing.T) {
	relay := startFakeRelay(t, func(sc *fakeServerConn) {
		sc.waitClosed(2 * time.Second)
	})
	wrong := relay.fp
	wrong[0] ^= 0xff
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cc, _, err := dialControl(ctx, relay.addr, wrong, protocol.RoleHost, controlHandlers{})
	if cc != nil || err == nil {
		t.Fatalf("dial with wrong pin should fail, cc=%v err=%v", cc, err)
	}
	if ErrorCode(err) != ErrCodeFingerprintMismatch || !IsTerminal(err) || !errors.Is(err, transport.ErrFingerprintMismatch) {
		t.Fatalf("unexpected error: %#v (is mismatch=%v)", err, errors.Is(err, transport.ErrFingerprintMismatch))
	}
	// 零指纹禁止拨号（不发任何东西）。
	if _, _, err := dialControl(ctx, relay.addr, protocol.Fingerprint{}, protocol.RoleHost, controlHandlers{}); ErrorCode(err) != ErrCodeFingerprintNotConfirmed {
		t.Fatalf("dial with zero pin: want FINGERPRINT_NOT_CONFIRMED, got %v", err)
	}
}

// runAfterHelloViolation 启动一个假中继：成功回复 HELLO 后执行 violate，然后等待客户端关闭并回报其关闭码。
func runAfterHelloViolation(t *testing.T, violate func(sc *fakeServerConn)) (*controlConn, <-chan protocol.ConnErrorCode) {
	t.Helper()
	serverClosed := make(chan protocol.ConnErrorCode, 1)
	relay := startFakeRelay(t, func(sc *fakeServerConn) {
		if _, err := sc.replyHello(protocol.ProtocolVersion, testNonce(), protocol.DefaultLimits()); err != nil {
			serverClosed <- 0
			return
		}
		violate(sc)
		code, _ := sc.waitRemoteCloseCode(3 * time.Second)
		serverClosed <- code
	})
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	t.Cleanup(cancel)
	cc, _, err := dialControl(ctx, relay.addr, relay.fp, protocol.RoleHost, controlHandlers{})
	if err != nil {
		t.Fatalf("dialControl: %v", err)
	}
	return cc, serverClosed
}

func expectProtocolViolationClose(t *testing.T, cc *controlConn, serverClosed <-chan protocol.ConnErrorCode) {
	t.Helper()
	select {
	case code := <-serverClosed:
		if code != protocol.ConnErrProtocolError {
			t.Fatalf("server observed close code %#x, want ConnErrProtocolError(0x%x)", uint64(code), uint64(protocol.ConnErrProtocolError))
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for server to observe the client's CONNECTION_CLOSE")
	}
	select {
	case <-cc.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("client controlConn not finalized after protocol violation")
	}
	if code, _, _, ok := appErrorOf(cc.closedError()); !ok || code != protocol.ConnErrProtocolError {
		t.Fatalf("client close cause = %v, want ConnErrProtocolError", cc.closedError())
	}
	// 违规关闭后不再接受新请求。
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := cc.call(ctx, protocol.TypePing, &protocol.PingRequest{}); err == nil {
		t.Fatal("call on protocol-violated connection unexpectedly succeeded")
	}
}

// TestClientClosesOnServerRequestFrame 验证 §4.1.6：客户端收到服务端发来的请求类型帧 → 以 0x1001 关闭。
func TestClientClosesOnServerRequestFrame(t *testing.T) {
	cc, closed := runAfterHelloViolation(t, func(sc *fakeServerConn) {
		_ = sc.writeFrame(protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"id":1,"client_time":1}`)})
	})
	expectProtocolViolationClose(t, cc, closed)
}

// TestClientClosesOnMalformedServerFrames 验证畸形响应/事件/控制流上的中继前导帧 → 0x1001。
func TestClientClosesOnMalformedServerFrames(t *testing.T) {
	cases := []struct {
		name  string
		frame protocol.Frame
	}{
		{"malformed response JSON", protocol.Frame{Type: protocol.TypePing.ResponseType(), Payload: []byte(`{"id":1,"ok":true,"data":`)}},
		{"error response missing error object", protocol.Frame{Type: protocol.TypePing.ResponseType(), Payload: []byte(`{"id":1,"ok":false}`)}},
		{"malformed event JSON", protocol.Frame{Type: protocol.TypeEventRoomState, Payload: []byte(`not-json`)}},
		{"malformed kicked event", protocol.Frame{Type: protocol.TypeEventKicked, Payload: []byte(`{"network_id":123}`)}},
		{"relay preamble frame on control stream", protocol.Frame{Type: protocol.TypeStreamHello, Payload: []byte(`{"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","protocol":"tcp"}`)}},
		{"unexpected unknown frame type", protocol.Frame{Type: 0xEE, Payload: []byte(`{}`)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cc, closed := runAfterHelloViolation(t, func(sc *fakeServerConn) {
				_ = sc.writeFrame(tc.frame)
			})
			expectProtocolViolationClose(t, cc, closed)
		})
	}
}

// TestClientIgnoresUnknownEventAndUnknownResponse 验证前向兼容：未知事件类型与未知 id 的响应
// 被忽略，连接继续正常处理请求/响应。
func TestClientIgnoresUnknownEventAndUnknownResponse(t *testing.T) {
	relay := startFakeRelay(t, func(sc *fakeServerConn) {
		if _, err := sc.replyHello(protocol.ProtocolVersion, testNonce(), protocol.DefaultLimits()); err != nil {
			return
		}
		// 未知事件类型（0x43 不在已定义事件中）
		if err := sc.writeFrame(protocol.Frame{Type: protocol.MessageType(0x43), Payload: []byte(`{"anything":true}`)}); err != nil {
			return
		}
		// 未知 id 的合法响应
		stray, err := protocol.OKFrame(protocol.TypePing, 987654321, protocol.PingData{ServerTime: 1})
		if err != nil {
			return
		}
		if err := sc.writeFrame(stray); err != nil {
			return
		}
		// 之后的 PING 请求正常应答
		for {
			f, id, err := sc.readRequest(3 * time.Second)
			if err != nil {
				return
			}
			if f.Type == protocol.TypePing {
				resp, _ := protocol.OKFrame(protocol.TypePing, id, protocol.PingData{ServerTime: 1800000123})
				_ = sc.writeFrame(resp)
				return
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cc, _, err := dialControl(ctx, relay.addr, relay.fp, protocol.RoleMember, controlHandlers{})
	if err != nil {
		t.Fatalf("dialControl: %v", err)
	}
	defer cc.closeQuietly("test done")
	ping, err := callData[protocol.PingData](cc, ctx, protocol.TypePing, &protocol.PingRequest{ClientTime: 5})
	if err != nil {
		t.Fatalf("PING after unknown event/response: %v", err)
	}
	if ping.ServerTime != 1800000123 {
		t.Fatalf("PING data = %+v", ping)
	}
	select {
	case <-cc.closed:
		t.Fatal("connection should remain alive after unknown event/response")
	default:
	}
}

// TestHelloValidationRejectsBadServerHello 验证客户端校验 SERVER_HELLO：协议版本不符、
// 零 nonce、非法 limits → 终态协议错误并以 0x1001 关闭；UNSUPPORTED_VERSION 错误响应 → 终态错误。
func TestHelloValidationRejectsBadServerHello(t *testing.T) {
	goodNonce := testNonce()
	goodLimits := protocol.DefaultLimits()

	t.Run("protocol version mismatch", func(t *testing.T) {
		serverClosed := make(chan protocol.ConnErrorCode, 1)
		relay := startFakeRelay(t, func(sc *fakeServerConn) {
			_, _ = sc.replyHello(2, testNonce(), goodLimits)
			code, _ := sc.waitRemoteCloseCode(3 * time.Second)
			serverClosed <- code
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _, err := dialControl(ctx, relay.addr, relay.fp, protocol.RoleHost, controlHandlers{})
		if ErrorCode(err) != ErrCodeUnsupportedVersion || !IsTerminal(err) {
			t.Fatalf("protocol 2: want terminal UNSUPPORTED_VERSION, got %v", err)
		}
		select {
		case code := <-serverClosed:
			if code != protocol.ConnErrProtocolError {
				t.Fatalf("server observed close code %#x, want 0x1001", uint64(code))
			}
		case <-time.After(3 * time.Second):
			t.Fatal("client did not close after protocol version mismatch")
		}
	})

	badHellos := []struct {
		name   string
		nonce  protocol.Nonce
		limits protocol.Limits
	}{
		{"zero challenge nonce", protocol.Nonce{}, goodLimits},
		{"zero limits", goodNonce, protocol.Limits{}},
		{"out-of-range datagram limit", goodNonce, func() protocol.Limits {
			l := goodLimits
			l.MaxDatagramSize = 100
			return l
		}()},
		{"zero rooms limit", goodNonce, func() protocol.Limits {
			l := goodLimits
			l.MaxRooms = 0
			return l
		}()},
	}
	for _, tc := range badHellos {
		t.Run(tc.name, func(t *testing.T) {
			serverClosed := make(chan protocol.ConnErrorCode, 1)
			relay := startFakeRelay(t, func(sc *fakeServerConn) {
				_, _ = sc.replyHello(protocol.ProtocolVersion, tc.nonce, tc.limits)
				code, _ := sc.waitRemoteCloseCode(3 * time.Second)
				serverClosed <- code
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, err := dialControl(ctx, relay.addr, relay.fp, protocol.RoleHost, controlHandlers{})
			if ErrorCode(err) != ErrCodeProtocolError || !IsTerminal(err) {
				t.Fatalf("bad SERVER_HELLO: want terminal PROTOCOL_ERROR, got %v", err)
			}
			select {
			case code := <-serverClosed:
				if code != protocol.ConnErrProtocolError {
					t.Fatalf("server observed close code %#x, want 0x1001", uint64(code))
				}
			case <-time.After(3 * time.Second):
				t.Fatal("client did not close after bad SERVER_HELLO")
			}
		})
	}

	t.Run("HELLO error response", func(t *testing.T) {
		relay := startFakeRelay(t, func(sc *fakeServerConn) {
			_, id, err := sc.readRequest(3 * time.Second)
			if err != nil {
				return
			}
			_ = sc.writeFrame(protocol.ErrorFrame(protocol.TypeHello, id, protocol.CodeUnsupportedVersion, "unsupported protocol"))
			sc.waitClosed(2 * time.Second)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _, err := dialControl(ctx, relay.addr, relay.fp, protocol.RoleHost, controlHandlers{})
		if ErrorCode(err) != ErrCodeUnsupportedVersion || !IsTerminal(err) {
			t.Fatalf("HELLO error response: want terminal UNSUPPORTED_VERSION, got %v", err)
		}
		var ce *Error
		var apiErr *protocol.APIError
		if !errors.As(err, &ce) || !errors.As(err, &apiErr) || apiErr.Code != protocol.CodeUnsupportedVersion {
			t.Fatalf("error should wrap *protocol.APIError: %#v", err)
		}
	})
}
