package transport

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

func TestGenerateAndLoadCertificate(t *testing.T) {
	now := time.Unix(1700000000, 0)
	validity := 365 * 24 * time.Hour
	sc, err := GenerateSelfSignedCert("", now, validity)
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}
	if sc.Fingerprint.IsZero() {
		t.Fatal("zero fingerprint")
	}
	if sc.Fingerprint != protocol.FingerprintFromCertDER(sc.DER) {
		t.Fatal("fingerprint is not SHA-256(cert DER)")
	}
	leaf := sc.Certificate.Leaf
	if leaf == nil {
		t.Fatal("leaf not set")
	}
	if leaf.Subject.CommonName != DefaultCertCommonName {
		t.Errorf("default CN = %q", leaf.Subject.CommonName)
	}
	if _, ok := leaf.PublicKey.(ed25519.PublicKey); !ok {
		t.Errorf("certificate public key is not Ed25519")
	}
	if leaf.NotBefore.After(now) || !leaf.NotAfter.Equal(now.Add(validity)) {
		t.Errorf("validity window wrong: %v .. %v", leaf.NotBefore, leaf.NotAfter)
	}
	pemCert, _ := pemDecodeOne(sc.CertPEM)
	if pemCert == nil || pemCert.Type != "CERTIFICATE" || !bytes.Equal(pemCert.Bytes, sc.DER) {
		t.Errorf("CertPEM does not contain leaf DER")
	}
	pemKey, _ := pemDecodeOne(sc.KeyPEM)
	if pemKey == nil || pemKey.Type != "PRIVATE KEY" {
		t.Errorf("KeyPEM is not PKCS#8 PRIVATE KEY")
	}

	// 加载往返：证书与私钥匹配，指纹一致。
	cert, fp, err := LoadServerCertificate(sc.CertPEM, sc.KeyPEM)
	if err != nil {
		t.Fatalf("LoadServerCertificate: %v", err)
	}
	if fp != sc.Fingerprint {
		t.Errorf("loaded fingerprint = %s, want %s", fp, sc.Fingerprint)
	}
	if len(cert.Certificate) != 1 || !bytes.Equal(cert.Certificate[0], sc.DER) {
		t.Errorf("loaded certificate DER mismatch")
	}
	if cert.PrivateKey.(ed25519.PrivateKey).Public().(ed25519.PublicKey).Equal(leaf.PublicKey) == false {
		t.Errorf("loaded private key does not match certificate")
	}

	// 两次生成的证书/密钥不同。
	sc2, err := GenerateSelfSignedCert("custom", now, validity)
	if err != nil {
		t.Fatal(err)
	}
	if sc2.Fingerprint == sc.Fingerprint || bytes.Equal(sc2.DER, sc.DER) {
		t.Errorf("two generated certificates are identical")
	}
	if sc2.Certificate.Leaf.Subject.CommonName != "custom" {
		t.Errorf("custom CN not applied")
	}

	// 错误路径。
	if _, _, err := LoadServerCertificate(nil, sc.KeyPEM); err == nil {
		t.Errorf("nil cert PEM accepted")
	}
	if _, _, err := LoadServerCertificate([]byte("not pem"), sc.KeyPEM); err == nil {
		t.Errorf("garbage cert PEM accepted")
	}
	if _, _, err := LoadServerCertificate(sc.CertPEM, nil); err == nil {
		t.Errorf("nil key PEM accepted")
	}
	if _, _, err := LoadServerCertificate(sc.CertPEM, sc2.KeyPEM); err == nil {
		t.Errorf("mismatched certificate/private key accepted")
	}
	badKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("AAAA")})
	if _, _, err := LoadServerCertificate(sc.CertPEM, badKeyPEM); err == nil {
		t.Errorf("non-PKCS#8 key accepted")
	}
}

func pemDecodeOne(data []byte) (*pem.Block, []byte) {
	return pem.Decode(data)
}

func TestClientTLSConfigPinVerification(t *testing.T) {
	if _, err := ClientTLSConfig(protocol.Fingerprint{}); err == nil {
		t.Fatal("zero pinned fingerprint must be rejected")
	}
	sc, err := GenerateSelfSignedCert("", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ClientTLSConfig(sc.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("MinVersion = %x, want TLS 1.3", cfg.MinVersion)
	}
	if len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != protocol.ALPN {
		t.Errorf("NextProtos = %v, want [%s]", cfg.NextProtos, protocol.ALPN)
	}
	if !cfg.InsecureSkipVerify {
		t.Errorf("InsecureSkipVerify should be true (replaced by pinned verification)")
	}
	if cfg.VerifyPeerCertificate == nil {
		t.Fatal("VerifyPeerCertificate not set")
	}
	if err := cfg.VerifyPeerCertificate([][]byte{sc.DER}, nil); err != nil {
		t.Errorf("pinned certificate rejected: %v", err)
	}
	if err := cfg.VerifyPeerCertificate(nil, nil); err == nil {
		t.Errorf("no certificate accepted")
	}
	other, _ := GenerateSelfSignedCert("", time.Now(), time.Hour)
	err = cfg.VerifyPeerCertificate([][]byte{other.DER}, nil)
	if !errors.Is(err, ErrFingerprintMismatch) {
		t.Errorf("other certificate error = %v, want ErrFingerprintMismatch", err)
	}
	// 即使攻击者在链中附带正确证书，只看第一张（叶子）证书。
	if err := cfg.VerifyPeerCertificate([][]byte{other.DER, sc.DER}, nil); !errors.Is(err, ErrFingerprintMismatch) {
		t.Errorf("leaf not first: error = %v, want ErrFingerprintMismatch", err)
	}
}

func TestTOFUTLSConfigCapturesFingerprint(t *testing.T) {
	if _, err := TOFUTLSConfig(nil); err == nil {
		t.Fatal("nil callback must be rejected")
	}
	sc, err := GenerateSelfSignedCert("", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var captured protocol.Fingerprint
	calls := 0
	cfg, err := TOFUTLSConfig(func(fp protocol.Fingerprint) {
		captured = fp
		calls++
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinVersion != tls.VersionTLS13 || len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != protocol.ALPN || cfg.VerifyPeerCertificate == nil {
		t.Fatalf("TOFU TLS config fields wrong")
	}
	if err := cfg.VerifyPeerCertificate([][]byte{sc.DER}, nil); err != nil {
		t.Fatalf("TOFU callback error: %v", err)
	}
	if calls != 1 || captured != sc.Fingerprint {
		t.Errorf("captured fingerprint = %s (calls=%d), want %s", captured, calls, sc.Fingerprint)
	}
	if err := cfg.VerifyPeerCertificate(nil, nil); err == nil {
		t.Errorf("TOFU config accepted empty certificate chain")
	}
}

func TestServerTLSConfig(t *testing.T) {
	sc, _ := GenerateSelfSignedCert("", time.Now(), time.Hour)
	cfg := ServerTLSConfig(sc.Certificate)
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("MinVersion = %x", cfg.MinVersion)
	}
	if len(cfg.Certificates) != 1 || len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != protocol.ALPN {
		t.Errorf("server TLS config wrong")
	}
	if cfg.ClientAuth != tls.NoClientCert {
		t.Errorf("server must not require client certificates at TLS layer")
	}
}

func TestQUICConfigs(t *testing.T) {
	lim := protocol.DefaultLimits()
	sc := ServerQUICConfig(lim)
	if !sc.EnableDatagrams {
		t.Errorf("server datagrams not enabled")
	}
	if sc.MaxIncomingStreams != int64(lim.MaxRelayStreamsPerConn)+serverStreamHeadroom {
		t.Errorf("server MaxIncomingStreams = %d", sc.MaxIncomingStreams)
	}
	if sc.MaxIncomingUniStreams >= 0 {
		t.Errorf("server should disallow uni streams")
	}
	cc := ClientQUICConfig()
	if !cc.EnableDatagrams {
		t.Errorf("client datagrams not enabled")
	}
	if cc.MaxIncomingStreams < int64(protocol.HardMaxRelayStreamsPerOwner) {
		t.Errorf("client MaxIncomingStreams too small for host relay streams: %d", cc.MaxIncomingStreams)
	}
	if cc.MaxIncomingUniStreams >= 0 {
		t.Errorf("client should disallow uni streams")
	}
	if sc.MaxIdleTimeout != MaxIdleTimeout || sc.KeepAlivePeriod != KeepAlivePeriod {
		t.Errorf("server keepalive/idle settings differ from constants")
	}
	// 零值 Limits 回退默认值而不是产生非法配置。
	z := ServerQUICConfig(protocol.Limits{})
	if z.MaxIncomingStreams != int64(protocol.DefaultLimits().MaxRelayStreamsPerConn)+serverStreamHeadroom {
		t.Errorf("zero limits fallback wrong: %d", z.MaxIncomingStreams)
	}
}

// runLoopbackServer 在测试中扮演服务端：读取控制流 HELLO 并响应，主动打开一条中继流发送
// STREAM_HELLO 前导帧，然后回显两个 QUIC 数据报。
func runLoopbackServer(ctx context.Context, ln *quic.Listener) error {
	conn, err := ln.Accept(ctx)
	if err != nil {
		return err
	}
	defer conn.CloseWithError(0, "test done")
	if !conn.ConnectionState().SupportsDatagrams.Remote {
		return errors.New("client did not negotiate QUIC datagrams")
	}
	ctrl, err := conn.AcceptStream(ctx)
	if err != nil {
		return err
	}
	f, err := protocol.ReadFrame(ctrl, protocol.MaxPreAuthPayload)
	if err != nil {
		return err
	}
	if f.Type != protocol.TypeHello {
		return errors.New("first frame is not HELLO")
	}
	var hello protocol.HelloRequest
	if err := protocol.DecodePayload(f, &hello); err != nil {
		return err
	}
	if hello.ID != 1 || hello.Role != protocol.HelloRoleHost {
		return errors.New("unexpected HELLO payload")
	}
	nonce, err := protocol.NewNonce()
	if err != nil {
		return err
	}
	resp, err := protocol.OKFrame(protocol.TypeHello, hello.ID, protocol.ServerHelloData{
		Protocol:   protocol.ProtocolVersion,
		Nonce:      nonce,
		ServerTime: time.Now().Unix(),
		ServerName: "loopback-test",
		Limits:     protocol.DefaultLimits(),
	})
	if err != nil {
		return err
	}
	if err := protocol.WriteFrame(ctrl, resp); err != nil {
		return err
	}

	// 服务端主动发起双向流（真实协议中用于向房主下发 TCP 中继）。
	relay, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return err
	}
	netID := protocol.NetworkID{0x01, 0x02, 0x03}
	svcID := protocol.ServiceID{0x04, 0x05}
	payload, _ := json.Marshal(protocol.StreamHello{NetworkID: netID, ServiceID: svcID, Protocol: protocol.ProtocolTCP})
	if err := protocol.WriteFrame(relay, protocol.Frame{Type: protocol.TypeStreamHello, Payload: payload}); err != nil {
		return err
	}
	// 回显两个数据报（第二个为 1200 字节上限的应用载荷）。
	for i := 0; i < 2; i++ {
		dg, err := conn.ReceiveDatagram(ctx)
		if err != nil {
			return err
		}
		if err := conn.SendDatagram(dg); err != nil {
			return err
		}
	}
	// 等客户端确认已收到回显（关闭控制流写方向 → 服务端读到 EOF）再关闭连接，
	// 避免 QUIC DATAGRAM 尚未被对端读取时连接就被关闭。
	if _, err := ctrl.Read(make([]byte, 1)); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func TestQUICLoopbackControlStreamsAndDatagrams(t *testing.T) {
	sc, err := GenerateSelfSignedCert("", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := quic.ListenAddr("127.0.0.1:0", ServerTLSConfig(sc.Certificate), ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatalf("ListenAddr: %v", err)
	}
	defer ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	srvErr := make(chan error, 1)
	go func() { srvErr <- runLoopbackServer(ctx, ln) }()

	tlsConf, err := ClientTLSConfig(sc.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := quic.DialAddr(ctx, ln.Addr().String(), tlsConf, ClientQUICConfig())
	if err != nil {
		t.Fatalf("DialAddr with pinned certificate: %v", err)
	}
	defer conn.CloseWithError(0, "client done")
	st := conn.ConnectionState()
	if len(st.TLS.NegotiatedProtocol) == 0 || st.TLS.NegotiatedProtocol != protocol.ALPN {
		t.Errorf("negotiated ALPN = %q, want %q", st.TLS.NegotiatedProtocol, protocol.ALPN)
	}
	if st.TLS.Version != tls.VersionTLS13 {
		t.Errorf("TLS version = %x, want TLS 1.3", st.TLS.Version)
	}
	if !st.SupportsDatagrams.Remote || !st.SupportsDatagrams.Local {
		t.Errorf("datagram support not negotiated: %+v", st.SupportsDatagrams)
	}

	// 1) 控制流（客户端发起的第一条双向流）+ 帧编解码 + 请求/响应信封。
	ctrl, err := conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("OpenStreamSync: %v", err)
	}
	req, err := protocol.RequestFrame(protocol.TypeHello, protocol.HelloRequest{
		RequestHeader: protocol.RequestHeader{ID: 1},
		ClientName:    "loopback-client",
		ClientVersion: "test",
		Platform:      "windows",
		Role:          protocol.HelloRoleHost,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.WriteFrame(ctrl, req); err != nil {
		t.Fatalf("write HELLO: %v", err)
	}
	respFrame, err := protocol.ReadFrame(ctrl, protocol.MaxPreAuthPayload)
	if err != nil {
		t.Fatalf("read SERVER_HELLO: %v", err)
	}
	if respFrame.Type != protocol.TypeHello.ResponseType() {
		t.Fatalf("response type = %s, want %s", respFrame.Type, protocol.TypeHello.ResponseType())
	}
	resp, err := protocol.ParseResponse(respFrame)
	if err != nil {
		t.Fatalf("ParseResponse: %v", err)
	}
	hello, err := protocol.DataAs[protocol.ServerHelloData](resp)
	if err != nil {
		t.Fatalf("DataAs ServerHelloData: %v", err)
	}
	if resp.ID != 1 || !resp.OK || hello.Protocol != protocol.ProtocolVersion || hello.Nonce.IsZero() || hello.ServerName != "loopback-test" {
		t.Errorf("SERVER_HELLO content wrong: %+v", hello)
	}
	if hello.Limits != protocol.DefaultLimits() {
		t.Errorf("SERVER_HELLO limits wrong: %+v", hello.Limits)
	}

	// 2) 服务端发起的双向流（房主接收中继的路径）+ STREAM_HELLO 前导帧。
	relay, err := conn.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream from server: %v", err)
	}
	pf, err := protocol.ReadFrame(relay, protocol.MaxStreamPreamblePayload)
	if err != nil {
		t.Fatalf("read STREAM_HELLO: %v", err)
	}
	if pf.Type != protocol.TypeStreamHello {
		t.Fatalf("relay preamble type = %s", pf.Type)
	}
	var sh protocol.StreamHello
	if err := protocol.DecodePayload(pf, &sh); err != nil {
		t.Fatalf("decode STREAM_HELLO: %v", err)
	}
	if sh.NetworkID != (protocol.NetworkID{0x01, 0x02, 0x03}) || sh.ServiceID != (protocol.ServiceID{0x04, 0x05}) || sh.Protocol != protocol.ProtocolTCP {
		t.Errorf("STREAM_HELLO content wrong: %+v", sh)
	}

	// 3) QUIC DATAGRAM 双向回显（含 1200 字节上限载荷）。
	for _, payload := range [][]byte{[]byte("hello-datagram"), bytes.Repeat([]byte("D"), protocol.MaxRelayDatagramSize)} {
		if err := conn.SendDatagram(payload); err != nil {
			t.Fatalf("SendDatagram(%d bytes): %v", len(payload), err)
		}
		got, err := conn.ReceiveDatagram(ctx)
		if err != nil {
			t.Fatalf("ReceiveDatagram: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Errorf("datagram echo mismatch (got %d bytes, want %d)", len(got), len(payload))
		}
	}
	// 通知服务端可以关闭连接。
	if err := ctrl.Close(); err != nil {
		t.Fatalf("close control stream: %v", err)
	}

	if err := <-srvErr; err != nil {
		t.Errorf("loopback server error: %v", err)
	}
}

func TestQUICDialRejectsWrongFingerprint(t *testing.T) {
	sc, err := GenerateSelfSignedCert("", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := quic.ListenAddr("127.0.0.1:0", ServerTLSConfig(sc.Certificate), ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go func() {
		conn, err := ln.Accept(ctx)
		if err == nil {
			// 握手成功才说明存在缺陷；立即关闭。
			_ = conn.CloseWithError(0, "unexpected")
		}
	}()

	wrong := sc.Fingerprint
	wrong[0] ^= 0xff
	tlsConf, err := ClientTLSConfig(wrong)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := quic.DialAddr(ctx, ln.Addr().String(), tlsConf, ClientQUICConfig())
	if err == nil {
		_ = conn.CloseWithError(0, "unexpected")
		t.Fatalf("dial succeeded despite wrong pinned fingerprint")
	}
	// 握手必须因证书固定校验失败而中止；不同 quic-go 版本包装方式不同，检查错误文本包含指纹失败线索。
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "fingerprint") && !strings.Contains(msg, "certificate") && !strings.Contains(msg, "crypto") && !strings.Contains(msg, "handshake") {
		t.Logf("dial error (unexpected wording, still rejected): %v", err)
	}
}

func TestQUICDialRejectsWrongALPN(t *testing.T) {
	sc, err := GenerateSelfSignedCert("", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := quic.ListenAddr("127.0.0.1:0", ServerTLSConfig(sc.Certificate), ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go func() {
		conn, err := ln.Accept(ctx)
		if err == nil {
			_ = conn.CloseWithError(0, "unexpected")
		}
	}()
	tlsConf, _ := ClientTLSConfig(sc.Fingerprint)
	tlsConf.NextProtos = []string{"something-else/9"}
	conn, err := quic.DialAddr(ctx, ln.Addr().String(), tlsConf, ClientQUICConfig())
	if err == nil {
		_ = conn.CloseWithError(0, "unexpected")
		t.Fatalf("dial succeeded with wrong ALPN")
	}
}
