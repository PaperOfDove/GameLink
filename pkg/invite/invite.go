// Package invite 实现 Game Link 邀请码的编码、解码与校验。
//
// 邀请码是面向复制粘贴的长文本，规范形式：
//
//	GLI1-XXXXX-XXXXX-...-XXXXX
//
// 其中 "GLI1" 为版本前缀，后续为 z-base-32（小写字母表）编码的二进制载荷，
// 每 5 个字符用 '-' 分组。解码时忽略 ASCII/Unicode 空白与 '-'，大小写不敏感。
//
// 二进制载荷（网络字节序，编码前）：
//
//	偏移  大小        字段
//	0     1           version = 0x01
//	1     1           addr_len（1..255）
//	2     addr_len    server_address（UTF-8/ASCII 的 "host:port"）
//	...   32          cert_fingerprint = SHA-256(服务端 TLS 叶子证书 DER)
//	...   16          network_id
//	...   32          invite_key（256 位随机邀请密钥）
//	...   8           expires_at（uint64 Unix 秒；0 = 长期有效）
//	末尾  5           checksum = SHA-256("gamelink/v1/invite-checksum" || 之前全部字节) 的前 5 字节
//
// 邀请密钥明文只出现在邀请码中；房主向服务端登记的是 key.Hash()（域分离 SHA-256）。
package invite

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/zbase32"
)

const (
	// FormatVersion 是当前邀请码载荷版本（与文本前缀 GLI1 对应）。
	FormatVersion = 1
	// CodePrefix 是规范邀请码前缀（后接 '-'）。
	CodePrefix = "GLI1"
	// ChecksumSize 是校验和字节数（40 bit 截断 SHA-256，用于检测抄写/截断错误）。
	ChecksumSize = 5
	// groupSize 是规范输出中每组的字符数。
	groupSize = 5

	checksumDomain = "gamelink/v1/invite-checksum"

	// 固定字段长度。
	fingerprintSize = 32
	networkIDSize   = 16
	inviteKeySize   = 32
	expirySize      = 8
	// minPayloadLen 是地址至少 1 字节时（不含校验和）的载荷长度。
	minPayloadLen = 1 + 1 + 1 + fingerprintSize + networkIDSize + inviteKeySize + expirySize
)

// 有效期预设（房主生成邀请码时选择）。
const (
	// TTLNever 表示长期有效（直到房主更换邀请码或关闭房间）。
	TTLNever time.Duration = 0
	// TTL1Day / TTL3Days / TTL7Days 是界面提供的 1/3/7 日有效期。
	TTL1Day  = 24 * time.Hour
	TTL3Days = 3 * 24 * time.Hour
	TTL7Days = 7 * 24 * time.Hour
)

// 解码错误分类；可用 errors.Is 判定。
var (
	// ErrMalformed 表示文本结构非法（前缀缺失、字符非法、长度/字段不完整）。
	ErrMalformed = errors.New("invite: malformed code")
	// ErrChecksum 表示校验和不匹配（抄写错误、截断或被篡改）。
	ErrChecksum = errors.New("invite: checksum mismatch")
	// ErrUnsupportedVersion 表示版本前缀或载荷版本不受支持。
	ErrUnsupportedVersion = errors.New("invite: unsupported version")
	// ErrInvalidAddress 表示邀请码中的服务器地址不是合法 host:port。
	ErrInvalidAddress = errors.New("invite: invalid server address")
)

// Invite 是邀请码解码后的内容。
type Invite struct {
	ServerAddress   string               // 服务端 QUIC 地址 "host:port"
	CertFingerprint protocol.Fingerprint // 服务端 TLS 叶子证书 DER 的 SHA-256 指纹（客户端固定信任）
	NetworkID       protocol.NetworkID   // 网络标识
	InviteKey       protocol.InviteKey   // 256 位邀请密钥（敏感）
	ExpiresAt       int64                // Unix 秒；0 表示长期有效
}

// IsExpired 报告邀请码在 now 时刻是否已过期（ExpiresAt 非 0 且 now >= ExpiresAt）。
// 仅用于客户端预检与界面展示；服务端始终以自身时钟为准。
func (inv Invite) IsExpired(now time.Time) bool {
	return inv.ExpiresAt != 0 && now.Unix() >= inv.ExpiresAt
}

// ExpiryFromTTL 由当前时间与有效期计算 ExpiresAt。ttl <= 0 返回 0（长期有效）。
func ExpiryFromTTL(now time.Time, ttl time.Duration) int64 {
	if ttl <= 0 {
		return 0
	}
	return now.Add(ttl).Unix()
}

// Encode 校验并编码邀请码为规范文本。任何字段非法都返回包装 ErrMalformed/ErrInvalidAddress 的错误。
func Encode(inv Invite) (string, error) {
	if len(inv.ServerAddress) == 0 || len(inv.ServerAddress) > protocol.MaxServerAddressBytes {
		return "", fmt.Errorf("%w: server address length %d", ErrInvalidAddress, len(inv.ServerAddress))
	}
	if err := protocol.ValidateServerAddress(inv.ServerAddress); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidAddress, err)
	}
	if inv.CertFingerprint.IsZero() {
		return "", fmt.Errorf("%w: zero cert fingerprint", ErrMalformed)
	}
	if inv.NetworkID.IsZero() {
		return "", fmt.Errorf("%w: zero network_id", ErrMalformed)
	}
	if inv.InviteKey.IsZero() {
		return "", fmt.Errorf("%w: zero invite_key", ErrMalformed)
	}
	if inv.ExpiresAt < 0 {
		return "", fmt.Errorf("%w: negative expires_at", ErrMalformed)
	}

	payload := make([]byte, 0, minPayloadLen+len(inv.ServerAddress))
	payload = append(payload, FormatVersion, byte(len(inv.ServerAddress)))
	payload = append(payload, inv.ServerAddress...)
	payload = append(payload, inv.CertFingerprint[:]...)
	payload = append(payload, inv.NetworkID[:]...)
	payload = append(payload, inv.InviteKey[:]...)
	var exp [expirySize]byte
	binary.BigEndian.PutUint64(exp[:], uint64(inv.ExpiresAt))
	payload = append(payload, exp[:]...)

	sum := checksum(payload)
	raw := make([]byte, 0, len(payload)+ChecksumSize)
	raw = append(raw, payload...)
	raw = append(raw, sum[:]...)

	encoded := zbase32.Encode(raw)
	var b strings.Builder
	b.Grow(len(CodePrefix) + 1 + len(encoded) + len(encoded)/groupSize)
	b.WriteString(CodePrefix)
	b.WriteByte('-')
	for i := 0; i < len(encoded); i += groupSize {
		if i > 0 {
			b.WriteByte('-')
		}
		end := i + groupSize
		if end > len(encoded) {
			end = len(encoded)
		}
		b.WriteString(encoded[i:end])
	}
	return b.String(), nil
}

// Decode 解析邀请码文本。接受任意大小写、空白/换行与 '-' 分隔（便于从聊天软件复制）。
// 不判断是否过期：调用方用 Invite.IsExpired(now) 或交给服务端判定。
func Decode(code string) (Invite, error) {
	var inv Invite
	norm, err := normalizeCode(code)
	if err != nil {
		return inv, err
	}
	if len(norm) < 4 || norm[0] != 'g' || norm[1] != 'l' || norm[2] != 'i' {
		return inv, fmt.Errorf("%w: missing %s prefix", ErrMalformed, CodePrefix)
	}
	if norm[3] != '1' {
		return inv, fmt.Errorf("%w: prefix %q", ErrUnsupportedVersion, strings.ToUpper(norm[:4]))
	}
	raw, err := zbase32.Decode(norm[4:])
	if err != nil {
		return inv, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if len(raw) < minPayloadLen+ChecksumSize {
		return inv, fmt.Errorf("%w: decoded length %d too short", ErrMalformed, len(raw))
	}
	payload := raw[:len(raw)-ChecksumSize]
	want := raw[len(raw)-ChecksumSize:]
	got := checksum(payload)
	if subtle.ConstantTimeCompare(got[:], want) != 1 {
		return inv, ErrChecksum
	}
	if payload[0] != FormatVersion {
		return inv, fmt.Errorf("%w: payload version %d", ErrUnsupportedVersion, payload[0])
	}
	addrLen := int(payload[1])
	if addrLen == 0 {
		return inv, fmt.Errorf("%w: empty server address", ErrMalformed)
	}
	expected := 2 + addrLen + fingerprintSize + networkIDSize + inviteKeySize + expirySize
	if len(payload) != expected {
		return inv, fmt.Errorf("%w: payload length %d does not match declared fields (%d)", ErrMalformed, len(payload), expected)
	}
	pos := 2
	addr := string(payload[pos : pos+addrLen])
	pos += addrLen
	if err := protocol.ValidateServerAddress(addr); err != nil {
		return Invite{}, fmt.Errorf("%w: %v", ErrInvalidAddress, err)
	}
	copy(inv.CertFingerprint[:], payload[pos:pos+fingerprintSize])
	pos += fingerprintSize
	copy(inv.NetworkID[:], payload[pos:pos+networkIDSize])
	pos += networkIDSize
	copy(inv.InviteKey[:], payload[pos:pos+inviteKeySize])
	pos += inviteKeySize
	expires := binary.BigEndian.Uint64(payload[pos : pos+expirySize])
	if expires > math.MaxInt64 {
		return Invite{}, fmt.Errorf("%w: expires_at out of range", ErrMalformed)
	}
	if inv.CertFingerprint.IsZero() || inv.NetworkID.IsZero() || inv.InviteKey.IsZero() {
		return Invite{}, fmt.Errorf("%w: zero fingerprint, network_id or invite_key", ErrMalformed)
	}
	inv.ServerAddress = addr
	inv.ExpiresAt = int64(expires)
	return inv, nil
}

// normalizeCode 去除空白与 '-'，并把 ASCII 字母转为小写。
func normalizeCode(code string) (string, error) {
	var b strings.Builder
	b.Grow(len(code))
	for _, r := range code {
		if unicode.IsSpace(r) || r == '-' {
			continue
		}
		if r > unicode.MaxASCII {
			return "", fmt.Errorf("%w: non-ASCII character %q", ErrMalformed, r)
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		b.WriteByte(byte(r))
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("%w: empty input", ErrMalformed)
	}
	return b.String(), nil
}

// checksum 计算载荷的 40 bit 截断 SHA-256 校验和。
func checksum(payload []byte) [ChecksumSize]byte {
	h := sha256.New()
	h.Write([]byte(checksumDomain))
	h.Write(payload)
	sum := h.Sum(nil)
	var out [ChecksumSize]byte
	copy(out[:], sum[:ChecksumSize])
	return out
}
