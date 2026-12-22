package client

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// fakeRelay 是最小化的可编程 QUIC 对端，仅用于客户端控制流的协议违规/健壮性测试，
// 不实现任何房间或中继逻辑（正常路径的集成测试使用真实 server 包）。
type fakeRelay struct {
	t      *testing.T
	cert   *transport.SelfSignedCert
	ln     *quic.Listener
	udp    *net.UDPConn
	addr   string
	fp     protocol.Fingerprint
	handle func(sc *fakeServerConn)
}

type fakeServerConn struct {
	t    *testing.T
	conn *quic.Conn
	ctrl *quic.Stream
	fw   *protocol.FrameWriter
}

func startFakeRelay(t *testing.T, handle func(sc *fakeServerConn)) *fakeRelay {
	t.Helper()
	cert, err := transport.GenerateSelfSignedCert("fake-relay", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("fake cert: %v", err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("fake udp listen: %v", err)
	}
	ln, err := quic.Listen(udp, transport.ServerTLSConfig(cert.Certificate), transport.ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		_ = udp.Close()
		t.Fatalf("fake quic listen: %v", err)
	}
	r := &fakeRelay{t: t, cert: cert, ln: ln, udp: udp, addr: udp.LocalAddr().String(), fp: cert.Fingerprint, handle: handle}
	go func() {
		for {
			conn, err := ln.Accept(context.Background())
			if err != nil {
				return
			}
			go func(conn *quic.Conn) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				ctrl, err := conn.AcceptStream(ctx)
				cancel()
				if err != nil {
					_ = conn.CloseWithError(0, "no control stream")
					return
				}
				sc := &fakeServerConn{t: t, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl)}
				r.handle(sc)
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		_ = udp.Close()
	})
	return r
}

func (sc *fakeServerConn) readFrame(timeout time.Duration) (protocol.Frame, error) {
	_ = sc.ctrl.SetReadDeadline(time.Now().Add(timeout))
	return protocol.ReadFrame(sc.ctrl, protocol.MaxControlPayload)
}

func (sc *fakeServerConn) writeFrame(f protocol.Frame) error {
	return sc.fw.WriteFrame(f)
}

// readRequest 读取客户端请求帧并解析为对应结构（返回帧类型与 id）。
func (sc *fakeServerConn) readRequest(timeout time.Duration) (protocol.Frame, uint64, error) {
	f, err := sc.readFrame(timeout)
	if err != nil {
		return f, 0, err
	}
	var hdr protocol.RequestHeader
	if err := protocol.DecodePayload(f, &hdr); err != nil {
		return f, 0, err
	}
	return f, hdr.ID, nil
}

// replyHello 读取 HELLO 并回复成功的 SERVER_HELLO（可为协议/挑战/上限注入错误值）。
func (sc *fakeServerConn) replyHello(protoVer int, nonce protocol.Nonce, limits protocol.Limits) (protocol.HelloRequest, error) {
	f, id, err := sc.readRequest(3 * time.Second)
	if err != nil {
		return protocol.HelloRequest{}, err
	}
	var req protocol.HelloRequest
	_ = protocol.DecodePayload(f, &req)
	if f.Type != protocol.TypeHello {
		return req, protocol.ErrMalformedFrame
	}
	data := protocol.ServerHelloData{Protocol: protoVer, Nonce: nonce, ServerTime: 1800000000, ServerName: "fake", Limits: limits}
	frame, err := protocol.OKFrame(protocol.TypeHello, id, data)
	if err != nil {
		return req, err
	}
	return req, sc.writeFrame(frame)
}

// waitRemoteCloseCode 等待客户端关闭连接并返回其应用错误码（从服务端视角为 Remote）。
func (sc *fakeServerConn) waitRemoteCloseCode(d time.Duration) (protocol.ConnErrorCode, bool) {
	select {
	case <-sc.conn.Context().Done():
		// quic-go 以 context.WithCancelCause 取消连接上下文：真实原因在 context.Cause 中。
		code, _, remote, ok := appErrorOf(context.Cause(sc.conn.Context()))
		return code, ok && remote
	case <-time.After(d):
		return 0, false
	}
}

// waitClosed 等待连接关闭（任意原因）。
func (sc *fakeServerConn) waitClosed(d time.Duration) bool {
	select {
	case <-sc.conn.Context().Done():
		return true
	case <-time.After(d):
		return false
	}
}
