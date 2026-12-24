// Package transport 提供 Game Link 单连接协议（QUIC + TLS 1.3 + QUIC DATAGRAM）的共享传输辅助：
// 自签名 Ed25519 服务端证书生成/加载、按证书指纹固定信任的客户端 TLS 配置，
// 以及约定好的 QUIC 参数。server-core 与 client-core 应使用本包以保证握手参数一致。
//
// 依赖：github.com/quic-go/quic-go v0.67.0（由 go.mod 固定）。
package transport

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

// 推荐的 QUIC 参数（协议文档中的参考值；两端使用相同辅助函数即可保持一致）。
const (
	// HandshakeIdleTimeout 是 QUIC/TLS 握手空闲超时。
	HandshakeIdleTimeout = 5 * time.Second
	// MaxIdleTimeout 是连接最大空闲时间；应用层 KeepAlivePeriod 会在此之前保活。
	MaxIdleTimeout = 30 * time.Second
	// KeepAlivePeriod 是 QUIC PING 保活周期。
	KeepAlivePeriod = 10 * time.Second
	// AuthTimeout 是服务端推荐的最大认证时限：连接建立后超过该时间仍未完成认证应被关闭。
	AuthTimeout = 15 * time.Second
	// DefaultCertValidity 是 init 生成自签名证书的默认有效期。
	DefaultCertValidity = 10 * 365 * 24 * time.Hour
	// DefaultCertCommonName 是默认证书 CN（仅展示用途；客户端只信指纹）。
	DefaultCertCommonName = "Game Link Relay"

	// serverStreamHeadroom 是控制流 (1) 与少量余量，叠加到中继流额度上作为传输层 MaxIncomingStreams。
	serverStreamHeadroom = 4
)

// ErrFingerprintMismatch 表示服务端证书指纹与客户端固定值不一致。
var ErrFingerprintMismatch = errors.New("transport: server certificate fingerprint mismatch")

// SelfSignedCert 是 init 生成（或加载）的自签名服务端证书材料。
type SelfSignedCert struct {
	Certificate tls.Certificate
	DER         []byte
	Fingerprint protocol.Fingerprint // SHA-256(DER)，即邀请码与客户端固定的指纹
	CertPEM     []byte               // CERTIFICATE PEM
	KeyPEM      []byte               // PKCS#8 "PRIVATE KEY" PEM（Ed25519）
}

// GenerateSelfSignedCert 生成自签名 Ed25519 服务端证书。
// commonName 为空时使用 DefaultCertCommonName；validity <= 0 时使用 DefaultCertValidity。
// 客户端不校验系统时间与主机名，只固定比较 SHA-256(叶子证书 DER)。
func GenerateSelfSignedCert(commonName string, now time.Time, validity time.Duration) (*SelfSignedCert, error) {
	if commonName == "" {
		commonName = DefaultCertCommonName
	}
	if validity <= 0 {
		validity = DefaultCertValidity
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("transport: generate key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 127)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("transport: generate serial: %w", err)
	}
	if serial.Sign() == 0 {
		serial = big.NewInt(1)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: commonName, Organization: []string{"Game Link"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return nil, fmt.Errorf("transport: create certificate: %w", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("transport: parse generated certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("transport: marshal private key: %w", err)
	}
	return &SelfSignedCert{
		Certificate: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv, Leaf: leaf},
		DER:         der,
		Fingerprint: protocol.FingerprintFromCertDER(der),
		CertPEM:     pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:      pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}, nil
}

// LoadServerCertificate 从 PEM 证书与 PKCS#8 Ed25519 私钥加载服务端证书，并返回证书 DER 指纹。
// 证书 PEM 中的第一个 CERTIFICATE 块视为叶子证书；要求私钥与证书公钥匹配。
func LoadServerCertificate(certPEM, keyPEM []byte) (tls.Certificate, protocol.Fingerprint, error) {
	var zero protocol.Fingerprint
	var leafDER []byte
	rest := certPEM
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type == "CERTIFICATE" {
			leafDER = block.Bytes
			break
		}
	}
	if len(leafDER) == 0 {
		return tls.Certificate{}, zero, errors.New("transport: no CERTIFICATE block in cert PEM")
	}
	leaf, err := x509.ParseCertificate(leafDER)
	if err != nil {
		return tls.Certificate{}, zero, fmt.Errorf("transport: parse certificate: %w", err)
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return tls.Certificate{}, zero, errors.New("transport: no PEM block in key file")
	}
	if keyBlock.Type != "PRIVATE KEY" {
		return tls.Certificate{}, zero, fmt.Errorf("transport: key PEM must be PKCS#8 PRIVATE KEY, got %q", keyBlock.Type)
	}
	keyAny, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return tls.Certificate{}, zero, fmt.Errorf("transport: parse private key: %w", err)
	}
	key, ok := keyAny.(ed25519.PrivateKey)
	if !ok {
		return tls.Certificate{}, zero, errors.New("transport: server private key must be Ed25519")
	}
	certPub, ok := leaf.PublicKey.(ed25519.PublicKey)
	if !ok || !certPub.Equal(key.Public()) {
		return tls.Certificate{}, zero, errors.New("transport: certificate public key does not match private key")
	}
	cert := tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key, Leaf: leaf}
	return cert, protocol.FingerprintFromCertDER(leaf.Raw), nil
}

// ServerTLSConfig 构造服务端 TLS 1.3 配置（单 ALPN gamelink/2，不要求客户端证书）。
func ServerTLSConfig(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{protocol.ALPN},
	}
}

// ClientTLSConfig 构造只信任固定证书指纹的客户端 TLS 1.3 配置。
// 不使用系统 CA、不校验证书有效期或主机名；VerifyPeerCertificate 以常量时间比较
// SHA-256(服务端叶子证书 DER) 与 pinned。pinned 为零值时报错（禁止“无固定指纹拨号”）。
func ClientTLSConfig(pinned protocol.Fingerprint) (*tls.Config, error) {
	if pinned.IsZero() {
		return nil, errors.New("transport: refusing to dial with zero pinned fingerprint")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{protocol.ALPN},
		// 自签名证书无系统 CA 链；真正的验证在下面的指纹固定回调中完成。
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("transport: server presented no certificate")
			}
			got := protocol.FingerprintFromCertDER(rawCerts[0])
			if subtle.ConstantTimeCompare(got[:], pinned[:]) != 1 {
				return fmt.Errorf("%w: server presented %s, pinned %s", ErrFingerprintMismatch, got, pinned)
			}
			return nil
		},
	}, nil
}

// TOFUTLSConfig 返回首次接触（尚未固定指纹）时使用的 TLS 1.3 配置。
//
// 它本身不认证服务端：仅在握手期间把服务端叶子证书 DER 的 SHA-256 指纹交给 onPresent，
// 由调用方在握手完成后向用户展示并请其确认（与服务端 init 输出的指纹比对）。
// 安全约束：调用方在用户明确确认该指纹之前，绝不得在此连接上发送建房密钥、邀请密钥
// 或任何敏感数据；确认后立即把指纹持久化到 HostProfile/NetworkProfile，之后一律使用
// ClientTLSConfig(pinned)。成员加入时指纹已由邀请码携带，应直接使用 ClientTLSConfig。
// onPresent 在握手协程内同步调用，必须快速返回（不得阻塞等待用户输入）。
func TOFUTLSConfig(onPresent func(protocol.Fingerprint)) (*tls.Config, error) {
	if onPresent == nil {
		return nil, errors.New("transport: TOFUTLSConfig requires an onPresent callback")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{protocol.ALPN},
		// 首次接触没有可固定的指纹；以安全流程（用户确认后才发送凭据）替代证书链校验。
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("transport: server presented no certificate")
			}
			onPresent(protocol.FingerprintFromCertDER(rawCerts[0]))
			return nil
		},
	}, nil
}

// ServerQUICConfig 返回服务端 QUIC 配置：
//   - 启用 QUIC DATAGRAM（UDP 中继必需）；
//   - 不允许单向流；
//   - 允许的对端（客户端作为请求者）打开的双向流数 = limits.max_relay_streams_per_conn + 4（控制流占 1 条）。
//     gamelink/2 中房主连接与成员连接同一规则：任一连接都可作为请求者访问其他所有者的隧道。
func ServerQUICConfig(limits protocol.Limits) *quic.Config {
	lim, err := limits.Normalize()
	if err != nil {
		lim = protocol.DefaultLimits()
	}
	return &quic.Config{
		HandshakeIdleTimeout:  HandshakeIdleTimeout,
		MaxIdleTimeout:        MaxIdleTimeout,
		KeepAlivePeriod:       KeepAlivePeriod,
		EnableDatagrams:       true,
		MaxIncomingStreams:    int64(lim.MaxRelayStreamsPerConn) + serverStreamHeadroom,
		MaxIncomingUniStreams: -1,
	}
}

// ClientQUICConfig 返回客户端（房主/成员通用）QUIC 配置：
//   - 启用 QUIC DATAGRAM；
//   - 不允许单向流；
//   - 允许的服务端发起双向流数 = HardMaxRelayStreamsPerOwner + 4，供任一作为隧道所有者的连接
//     （房主或成员）接收服务端发起的中继流；实际并发额度仍以服务端通告的 limits.max_relay_streams_per_owner 为准。
func ClientQUICConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout:  HandshakeIdleTimeout,
		MaxIdleTimeout:        MaxIdleTimeout,
		KeepAlivePeriod:       KeepAlivePeriod,
		EnableDatagrams:       true,
		MaxIncomingStreams:    int64(protocol.HardMaxRelayStreamsPerOwner) + serverStreamHeadroom,
		MaxIncomingUniStreams: -1,
	}
}
