package protocol

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// ErrInvalidID 表示十六进制标识/密钥字段格式非法（长度错误或非十六进制）。
// errors.Is(err, ErrInvalidID) 可用于归类所有 Parse* / UnmarshalText 错误。
var ErrInvalidID = errors.New("protocol: invalid identifier")

// 约定：所有定长二进制字段在 JSON 中编码为小写十六进制字符串。
// 对应的 Go 类型实现 encoding.TextMarshaler / TextUnmarshaler 与 fmt.Stringer。

func encodeHex(b []byte) string { return hex.EncodeToString(b) }

func decodeHexExact(name, s string, dst []byte) error {
	want := hex.EncodedLen(len(dst))
	if len(s) != want {
		return fmt.Errorf("%w: %s must be exactly %d hex characters, got %d", ErrInvalidID, name, want, len(s))
	}
	if _, err := hex.Decode(dst, []byte(s)); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrInvalidID, name, err)
	}
	return nil
}

func randFill(b []byte) error {
	_, err := io.ReadFull(rand.Reader, b)
	return err
}

func isZeroBytes(b []byte) bool {
	var v byte
	for _, x := range b {
		v |= x
	}
	return v == 0
}

// NetworkID 是 128 位持久化网络标识，由房主客户端随机生成。文本形式为 32 位小写 hex。
type NetworkID [16]byte

// NewNetworkID 生成随机网络标识。
func NewNetworkID() (NetworkID, error) {
	var id NetworkID
	err := randFill(id[:])
	return id, err
}

// ParseNetworkID 解析 32 位十六进制网络标识（大小写均可，输出规范化小写）。
func ParseNetworkID(s string) (NetworkID, error) {
	var id NetworkID
	err := decodeHexExact("network_id", s, id[:])
	return id, err
}

func (id NetworkID) String() string               { return encodeHex(id[:]) }
func (id NetworkID) IsZero() bool                 { return id == NetworkID{} }
func (id NetworkID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }
func (id *NetworkID) UnmarshalText(text []byte) error {
	return decodeHexExact("network_id", string(text), id[:])
}

// MemberID 是 128 位成员身份标识，由服务端在成员首次成功加入时分配（网络内唯一、终身不变）。
type MemberID [16]byte

// NewMemberID 生成随机成员标识（服务端使用）。
func NewMemberID() (MemberID, error) {
	var id MemberID
	err := randFill(id[:])
	return id, err
}

// ParseMemberID 解析 32 位十六进制成员标识。
func ParseMemberID(s string) (MemberID, error) {
	var id MemberID
	err := decodeHexExact("member_id", s, id[:])
	return id, err
}

func (id MemberID) String() string               { return encodeHex(id[:]) }
func (id MemberID) IsZero() bool                 { return id == MemberID{} }
func (id MemberID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }
func (id *MemberID) UnmarshalText(text []byte) error {
	return decodeHexExact("member_id", string(text), id[:])
}

// InviteID 是 128 位邀请记录标识，由服务端在每次 INVITE_CREATE 时分配（网络内唯一）。
// 用于 INVITE_REVOKE 定位记录；与邀请密钥/密钥哈希无关，可安全作为元数据下发。
type InviteID [16]byte

// NewInviteID 生成随机邀请记录标识（服务端使用）。
func NewInviteID() (InviteID, error) {
	var id InviteID
	err := randFill(id[:])
	return id, err
}

// ParseInviteID 解析 32 位十六进制邀请记录标识。
func ParseInviteID(s string) (InviteID, error) {
	var id InviteID
	err := decodeHexExact("invite_id", s, id[:])
	return id, err
}

func (id InviteID) String() string               { return encodeHex(id[:]) }
func (id InviteID) IsZero() bool                 { return id == InviteID{} }
func (id InviteID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }
func (id *InviteID) UnmarshalText(text []byte) error {
	return decodeHexExact("invite_id", string(text), id[:])
}

// ServiceID 是 64 位隧道（服务）标识，由所有者客户端随机生成，在网络内唯一。
// 控制面称“隧道”，中继前导帧/UDP 头沿用 service_id 字段名。
type ServiceID [8]byte

// NewServiceID 生成随机隧道（服务）标识。
func NewServiceID() (ServiceID, error) {
	var id ServiceID
	err := randFill(id[:])
	return id, err
}

// ParseServiceID 解析 16 位十六进制隧道（服务）标识。
func ParseServiceID(s string) (ServiceID, error) {
	var id ServiceID
	err := decodeHexExact("service_id", s, id[:])
	return id, err
}

func (id ServiceID) String() string               { return encodeHex(id[:]) }
func (id ServiceID) IsZero() bool                 { return id == ServiceID{} }
func (id ServiceID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }
func (id *ServiceID) UnmarshalText(text []byte) error {
	return decodeHexExact("service_id", string(text), id[:])
}

// Fingerprint 是服务端 TLS 叶子证书 DER 编码的 SHA-256 指纹（32 字节）。
// 文本形式为 64 位小写 hex；邀请码与客户端固定信任均使用该值。
type Fingerprint [32]byte

// FingerprintFromCertDER 计算叶子证书 DER 的 SHA-256 指纹。
func FingerprintFromCertDER(der []byte) Fingerprint {
	return Fingerprint(sha256.Sum256(der))
}

// ParseFingerprint 解析 64 位十六进制证书指纹。
func ParseFingerprint(s string) (Fingerprint, error) {
	var fp Fingerprint
	err := decodeHexExact("cert_fingerprint", s, fp[:])
	return fp, err
}

func (fp Fingerprint) String() string               { return encodeHex(fp[:]) }
func (fp Fingerprint) IsZero() bool                 { return fp == Fingerprint{} }
func (fp Fingerprint) MarshalText() ([]byte, error) { return []byte(fp.String()), nil }
func (fp *Fingerprint) UnmarshalText(text []byte) error {
	return decodeHexExact("cert_fingerprint", string(text), fp[:])
}

// DeviceFingerprintHash 是客户端按协议域分离公式对稳定设备标识计算得到的 SHA-256 哈希（32 字节）。
// 文本形式为 64 位小写 hex。原始设备标识绝不离开客户端；服务端只保存/比较该哈希，
// 用于同网络唯一绑定与永久拉黑。服务端无法验证硬件真实性（见协议安全边界）。
type DeviceFingerprintHash [32]byte

// ParseDeviceFingerprintHash 解析 64 位十六进制设备指纹哈希。
func ParseDeviceFingerprintHash(s string) (DeviceFingerprintHash, error) {
	var h DeviceFingerprintHash
	err := decodeHexExact("fingerprint_hash", s, h[:])
	return h, err
}

// Equal 以常量时间比较两个设备指纹哈希。
func (h DeviceFingerprintHash) Equal(other DeviceFingerprintHash) bool {
	return subtle.ConstantTimeCompare(h[:], other[:]) == 1
}

func (h DeviceFingerprintHash) String() string               { return encodeHex(h[:]) }
func (h DeviceFingerprintHash) IsZero() bool                 { return h == DeviceFingerprintHash{} }
func (h DeviceFingerprintHash) MarshalText() ([]byte, error) { return []byte(h.String()), nil }
func (h *DeviceFingerprintHash) UnmarshalText(text []byte) error {
	return decodeHexExact("fingerprint_hash", string(text), h[:])
}

// InviteKey 是 256 位随机邀请密钥，由发出邀请的客户端（房主/管理员/玩家各自）本地生成；
// 明文只出现在邀请码与创建者本地密钥存储中，服务端永远不接触明文。
type InviteKey [32]byte

// NewInviteKey 生成随机邀请密钥。
func NewInviteKey() (InviteKey, error) {
	var k InviteKey
	err := randFill(k[:])
	return k, err
}

// ParseInviteKey 解析 64 位十六进制邀请密钥。
func ParseInviteKey(s string) (InviteKey, error) {
	var k InviteKey
	err := decodeHexExact("invite_key", s, k[:])
	return k, err
}

// Hash 返回发送给服务端登记/比对的域分离哈希：SHA-256("gamelink/v2/invite-key" || key)。
// 服务端只保存该哈希，不接触邀请密钥明文。
func (k InviteKey) Hash() InviteKeyHash {
	h := sha256.New()
	h.Write([]byte(InviteKeyHashLabel))
	h.Write(k[:])
	var out InviteKeyHash
	h.Sum(out[:0])
	return out
}

func (k InviteKey) String() string               { return encodeHex(k[:]) }
func (k InviteKey) IsZero() bool                 { return k == InviteKey{} }
func (k InviteKey) MarshalText() ([]byte, error) { return []byte(k.String()), nil }
func (k *InviteKey) UnmarshalText(text []byte) error {
	return decodeHexExact("invite_key", string(text), k[:])
}

// InviteKeyHash 是邀请密钥的域分离 SHA-256 哈希（服务端仅保存此值）。
type InviteKeyHash [32]byte

// ParseInviteKeyHash 解析 64 位十六进制邀请密钥哈希。
func ParseInviteKeyHash(s string) (InviteKeyHash, error) {
	var h InviteKeyHash
	err := decodeHexExact("key_hash", s, h[:])
	return h, err
}

// Equal 以常量时间比较两个邀请密钥哈希。
func (h InviteKeyHash) Equal(other InviteKeyHash) bool {
	return subtle.ConstantTimeCompare(h[:], other[:]) == 1
}

func (h InviteKeyHash) String() string               { return encodeHex(h[:]) }
func (h InviteKeyHash) IsZero() bool                 { return h == InviteKeyHash{} }
func (h InviteKeyHash) MarshalText() ([]byte, error) { return []byte(h.String()), nil }
func (h *InviteKeyHash) UnmarshalText(text []byte) error {
	return decodeHexExact("key_hash", string(text), h[:])
}

// Nonce 是服务端在每个连接 SERVER_HELLO 中下发的 256 位随机挑战。
type Nonce [32]byte

// NewNonce 生成随机挑战。
func NewNonce() (Nonce, error) {
	var n Nonce
	err := randFill(n[:])
	return n, err
}

// ParseNonce 解析 64 位十六进制挑战值。
func ParseNonce(s string) (Nonce, error) {
	var n Nonce
	err := decodeHexExact("nonce", s, n[:])
	return n, err
}

func (n Nonce) String() string                   { return encodeHex(n[:]) }
func (n Nonce) IsZero() bool                     { return n == Nonce{} }
func (n Nonce) MarshalText() ([]byte, error)     { return []byte(n.String()), nil }
func (n *Nonce) UnmarshalText(text []byte) error { return decodeHexExact("nonce", string(text), n[:]) }

// PublicKey 是 Ed25519 公钥（32 字节）：设备公钥或由建房密钥派生的房主公钥。
type PublicKey [32]byte

// ParsePublicKey 解析 64 位十六进制 Ed25519 公钥。
func ParsePublicKey(s string) (PublicKey, error) {
	var k PublicKey
	err := decodeHexExact("public_key", s, k[:])
	return k, err
}

func (k PublicKey) String() string               { return encodeHex(k[:]) }
func (k PublicKey) IsZero() bool                 { return k == PublicKey{} }
func (k PublicKey) MarshalText() ([]byte, error) { return []byte(k.String()), nil }
func (k *PublicKey) UnmarshalText(text []byte) error {
	return decodeHexExact("public_key", string(text), k[:])
}

// Signature 是 Ed25519 签名（64 字节）。
type Signature [64]byte

// ParseSignature 解析 128 位十六进制签名。
func ParseSignature(s string) (Signature, error) {
	var sig Signature
	err := decodeHexExact("signature", s, sig[:])
	return sig, err
}

func (s Signature) String() string               { return encodeHex(s[:]) }
func (s Signature) IsZero() bool                 { return s == Signature{} }
func (s Signature) MarshalText() ([]byte, error) { return []byte(s.String()), nil }
func (s *Signature) UnmarshalText(text []byte) error {
	return decodeHexExact("signature", string(text), s[:])
}

// DeviceSeed 是设备身份的 Ed25519 种子（32 字节，敏感，仅存于客户端密钥存储）。
type DeviceSeed [32]byte

// GenerateDeviceSeed 生成随机设备身份种子。
func GenerateDeviceSeed() (DeviceSeed, error) {
	var s DeviceSeed
	err := randFill(s[:])
	return s, err
}

// ParseDeviceSeed 解析 64 位十六进制设备种子。
func ParseDeviceSeed(s string) (DeviceSeed, error) {
	var s2 DeviceSeed
	err := decodeHexExact("device_seed", s, s2[:])
	return s2, err
}

func (s DeviceSeed) String() string               { return encodeHex(s[:]) }
func (s DeviceSeed) IsZero() bool                 { return isZeroBytes(s[:]) }
func (s DeviceSeed) MarshalText() ([]byte, error) { return []byte(s.String()), nil }
func (s *DeviceSeed) UnmarshalText(text []byte) error {
	return decodeHexExact("device_seed", string(text), s[:])
}
