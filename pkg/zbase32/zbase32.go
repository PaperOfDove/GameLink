// Package zbase32 实现 z-base-32 编码：面向人工抄写/粘贴的 Base32 变体。
//
// 规范：
//   - 字母表固定为 "ybndrfg8ejkmcpqxot1uwisza345h769"（小写输出）；
//   - 每字节 8 bit 按大端位序切成 5 bit 组，不足 5 bit 的末组右侧补 0；
//   - 解码大小写不敏感（A-Z 视同 a-z），但拒绝非规范编码（多余字符、非零填充位）。
//
// 该编码不提供加密或完整性保护；完整性由上层校验和/认证负责。
package zbase32

import (
	"errors"
	"fmt"
)

// Alphabet 是 z-base-32 的 32 个字符（索引即 5 bit 值）。
const Alphabet = "ybndrfg8ejkmcpqxot1uwisza345h769"

var (
	// ErrInvalidCharacter 表示输入包含字母表之外的字节。
	ErrInvalidCharacter = errors.New("zbase32: invalid character")
	// ErrNonCanonical 表示填充位非零或长度不是规范编码。
	ErrNonCanonical = errors.New("zbase32: non-canonical encoding")
)

var decodeTable [256]int8

func init() {
	for i := range decodeTable {
		decodeTable[i] = -1
	}
	for i := 0; i < len(Alphabet); i++ {
		c := Alphabet[i]
		decodeTable[c] = int8(i)
		if c >= 'a' && c <= 'z' {
			decodeTable[c-'a'+'A'] = int8(i)
		}
	}
}

// Encode 将任意字节编码为规范的 z-base-32 字符串（小写、无分组）。
func Encode(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	n := (len(src)*8 + 4) / 5
	out := make([]byte, 0, n)
	var buf uint32
	var bits uint
	for _, b := range src {
		buf = (buf << 8) | uint32(b)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out = append(out, Alphabet[(buf>>bits)&0x1f])
		}
	}
	if bits > 0 {
		out = append(out, Alphabet[(buf<<(5-bits))&0x1f])
	}
	return string(out)
}

// Decode 解码 z-base-32 字符串（大小写不敏感）。
// 仅接受 Encode 能产生的规范形式：长度必须对应完整字节，末组填充位必须为 0。
func Decode(s string) ([]byte, error) {
	if s == "" {
		return []byte{}, nil
	}
	out := make([]byte, 0, len(s)*5/8)
	var buf uint32
	var bits uint
	for i := 0; i < len(s); i++ {
		v := decodeTable[s[i]]
		if v < 0 {
			return nil, fmt.Errorf("%w at offset %d (%q)", ErrInvalidCharacter, i, s[i])
		}
		buf = (buf << 5) | uint32(v)
		bits += 5
		if bits >= 8 {
			bits -= 8
			out = append(out, byte((buf>>bits)&0xff))
		}
	}
	if bits >= 5 {
		return nil, fmt.Errorf("%w: trailing character carries no complete byte", ErrNonCanonical)
	}
	if bits > 0 && buf&((uint32(1)<<bits)-1) != 0 {
		return nil, fmt.Errorf("%w: non-zero padding bits", ErrNonCanonical)
	}
	return out, nil
}
