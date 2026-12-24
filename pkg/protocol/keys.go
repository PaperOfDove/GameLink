package protocol

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/game-link/game-link/pkg/zbase32"
)

// 密钥、签名与指纹的规范定义。域分离标签是协议的一部分，改动即破坏兼容性。
// gamelink/2 的全部域分离标签升级为 "gamelink/v2/..."（与 v1 不兼容、不可重放）。
const (
	// HostKeyPrefix 是建房密钥（房主凭据）的文本前缀。
	HostKeyPrefix = "glhost_"
	// HostKeyRawSize 是建房密钥原始随机材料长度（256 bit）。
	HostKeyRawSize = 32

	// HostKeyDeriveLabel：Ed25519 种子 = SHA-256(label || raw32)。
	HostKeyDeriveLabel = "gamelink/v2/host-key-derive"
	// HostKeyIDLabel：HostKeyID = hex(SHA-256(label || pub32)[:8])。
	HostKeyIDLabel = "gamelink/v2/host-key-id"
	// HostKeyIDSize 是 HostKeyID 截取的字节数（输出 16 位 hex）。
	HostKeyIDSize = 8
	// InviteKeyHashLabel：邀请密钥哈希 = SHA-256(label || key32)。
	InviteKeyHashLabel = "gamelink/v2/invite-key"
	// DeviceFingerprintLabel：设备指纹哈希域分离前缀（含换行）。
	DeviceFingerprintLabel = "gamelink/v2/device-fingerprint\n"

	// HostAuthDomain 是 HOST_AUTH 签名输入的 ASCII 前缀（含换行）。
	HostAuthDomain = "gamelink/v2/host-auth\n"
	// MemberResumeDomain 是 MEMBER_RESUME 签名输入的 ASCII 前缀（含换行）。
	MemberResumeDomain = "gamelink/v2/member-resume\n"
)

// ErrInvalidHostKey 表示建房密钥文本格式非法。
var ErrInvalidHostKey = errors.New("protocol: invalid host key")

// GenerateHostKey 生成 256 位随机建房密钥，返回规范文本 "glhost_<zbase32>"。
// 明文只应展示一次；服务端配置只保存由其派生的公钥。
func GenerateHostKey() (string, error) {
	var raw [HostKeyRawSize]byte
	if err := randFill(raw[:]); err != nil {
		return "", err
	}
	return FormatHostKey(raw), nil
}

// FormatHostKey 将原始建房密钥材料编码为规范文本。
func FormatHostKey(raw [HostKeyRawSize]byte) string {
	return HostKeyPrefix + zbase32.Encode(raw[:])
}

// ParseHostKey 解析建房密钥文本。大小写不敏感，忽略首尾/中间空白与 '-' 分组符号。
func ParseHostKey(s string) ([HostKeyRawSize]byte, error) {
	var raw [HostKeyRawSize]byte
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || r == '-' {
			continue
		}
		if r > unicode.MaxASCII {
			return raw, fmt.Errorf("%w: unexpected character %q", ErrInvalidHostKey, r)
		}
		b.WriteByte(byte(unicode.ToLower(r)))
	}
	filtered := b.String()
	if !strings.HasPrefix(filtered, HostKeyPrefix) {
		return raw, fmt.Errorf("%w: missing %q prefix", ErrInvalidHostKey, HostKeyPrefix)
	}
	decoded, err := zbase32.Decode(filtered[len(HostKeyPrefix):])
	if err != nil {
		return raw, fmt.Errorf("%w: %v", ErrInvalidHostKey, err)
	}
	if len(decoded) != HostKeyRawSize {
		return raw, fmt.Errorf("%w: wrong key length", ErrInvalidHostKey)
	}
	copy(raw[:], decoded)
	if isZeroBytes(raw[:]) {
		return raw, fmt.Errorf("%w: zero key", ErrInvalidHostKey)
	}
	return raw, nil
}

// DeriveHostKeyPair 由建房密钥原始材料确定性派生 Ed25519 密钥对：
// seed = SHA-256("gamelink/v2/host-key-derive" || raw32)。
// 服务端 init 时由明文密钥派生并只保存公钥；客户端每次由明文密钥重新派生私钥。
func DeriveHostKeyPair(raw [HostKeyRawSize]byte) (ed25519.PrivateKey, ed25519.PublicKey) {
	h := sha256.New()
	h.Write([]byte(HostKeyDeriveLabel))
	h.Write(raw[:])
	seed := h.Sum(nil)
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return priv, pub
}

// HostPublicKeyFromRaw 仅返回由建房密钥派生的公钥。
func HostPublicKeyFromRaw(raw [HostKeyRawSize]byte) ed25519.PublicKey {
	_, pub := DeriveHostKeyPair(raw)
	return pub
}

// HostKeyID 返回房主公钥的短标识（16 位 hex），用于日志/界面展示，不是密钥。
func HostKeyID(pub ed25519.PublicKey) string {
	if len(pub) != ed25519.PublicKeySize {
		return ""
	}
	h := sha256.New()
	h.Write([]byte(HostKeyIDLabel))
	h.Write(pub)
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:HostKeyIDSize])
}

// PublicKeyFromEd25519 将标准库 Ed25519 公钥复制为协议类型（长度非法时返回零值）。
func PublicKeyFromEd25519(pub ed25519.PublicKey) PublicKey {
	var out PublicKey
	if len(pub) == ed25519.PublicKeySize {
		copy(out[:], pub)
	}
	return out
}

// Ed25519 返回协议公钥对应的标准库类型。
func (k PublicKey) Ed25519() ed25519.PublicKey {
	return ed25519.PublicKey(k[:])
}

// PrivateKey 由设备种子派生 Ed25519 私钥。
func (s DeviceSeed) PrivateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(s[:])
}

// PublicKey 由设备种子派生设备公钥。
func (s DeviceSeed) PublicKey() PublicKey {
	priv := s.PrivateKey()
	return PublicKeyFromEd25519(priv.Public().(ed25519.PublicKey))
}

// HostAuthSigningInput 返回 HOST_AUTH 的待签名消息：
// ASCII("gamelink/v2/host-auth\n") || nonce(32 字节)。
func HostAuthSigningInput(nonce Nonce) []byte {
	out := make([]byte, 0, len(HostAuthDomain)+len(nonce))
	out = append(out, HostAuthDomain...)
	out = append(out, nonce[:]...)
	return out
}

// MemberResumeSigningInput 返回 MEMBER_RESUME 的待签名消息：
// ASCII("gamelink/v2/member-resume\n") || nonce(32) || network_id(16) || member_id(16)。
func MemberResumeSigningInput(nonce Nonce, networkID NetworkID, memberID MemberID) []byte {
	out := make([]byte, 0, len(MemberResumeDomain)+len(nonce)+len(networkID)+len(memberID))
	out = append(out, MemberResumeDomain...)
	out = append(out, nonce[:]...)
	out = append(out, networkID[:]...)
	out = append(out, memberID[:]...)
	return out
}

// SignHostAuth 用房主私钥签署服务端 nonce（私钥长度非法时返回零签名，验证必然失败）。
func SignHostAuth(priv ed25519.PrivateKey, nonce Nonce) Signature {
	var sig Signature
	if len(priv) != ed25519.PrivateKeySize {
		return sig
	}
	copy(sig[:], ed25519.Sign(priv, HostAuthSigningInput(nonce)))
	return sig
}

// VerifyHostAuth 校验房主对服务端 nonce 的签名。
func VerifyHostAuth(pub ed25519.PublicKey, nonce Nonce, sig Signature) bool {
	if len(pub) != ed25519.PublicKeySize {
		return false
	}
	return ed25519.Verify(pub, HostAuthSigningInput(nonce), sig[:])
}

// SignMemberResume 用设备私钥签署恢复会话挑战。
func SignMemberResume(priv ed25519.PrivateKey, nonce Nonce, networkID NetworkID, memberID MemberID) Signature {
	var sig Signature
	if len(priv) != ed25519.PrivateKeySize {
		return sig
	}
	copy(sig[:], ed25519.Sign(priv, MemberResumeSigningInput(nonce, networkID, memberID)))
	return sig
}

// VerifyMemberResume 用成员登记的设备公钥校验恢复会话签名。
func VerifyMemberResume(pub ed25519.PublicKey, nonce Nonce, networkID NetworkID, memberID MemberID, sig Signature) bool {
	if len(pub) != ed25519.PublicKeySize {
		return false
	}
	return ed25519.Verify(pub, MemberResumeSigningInput(nonce, networkID, memberID), sig[:])
}

// HashDeviceFingerprint 按协议规定计算设备指纹哈希（不可逆、仅客户端本地执行）：
//
//	SHA-256( ASCII("gamelink/v2/device-fingerprint\n") ||
//	         for each part: uint32_be(len(part)) || part )
//
// parts 为客户端采集并规范化后的稳定设备标识分量（例如 Windows MachineGuid、SMBIOS/主板 UUID；
// 建议带分量名标签以免歧义）。原始分量绝不通过网络发送、不写入服务端状态。
// 非 Windows 测试回退可以用任意合成不可变字符串调用本函数；服务端只校验哈希格式与唯一/拉黑规则。
func HashDeviceFingerprint(parts ...string) DeviceFingerprintHash {
	h := sha256.New()
	h.Write([]byte(DeviceFingerprintLabel))
	var lenBuf [4]byte
	for _, p := range parts {
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(p)))
		h.Write(lenBuf[:])
		h.Write([]byte(p))
	}
	var out DeviceFingerprintHash
	h.Sum(out[:0])
	return out
}
