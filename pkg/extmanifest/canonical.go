package extmanifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"unicode/utf8"
)

// CanonicalizeJSON 把 JSON 文本规范化为官方扩展清单载荷的规范字节（规范正文见 docs/extensions.md）：
//   - 对象键按 Unicode 码点（等价 UTF-8 字节序）升序排列；数组顺序保持；不输出任何非必要空白；
//   - 字符串输出为 UTF-8 原文：仅 `"` → `\"`、`\` → `\\`、U+0000..U+001F 控制字符 → 小写 `\u00xx`；
//     不转义 `/`、`<`、`>`、`&`、非 ASCII 字符、U+2028/U+2029；
//   - 数字仅允许十进制整数（int64 范围，无小数/指数、无前导零、拒绝 -0）；布尔/null 按标准小写输出；
//   - 拒绝非法 UTF-8、BOM、重复对象键、尾随数据、超过 32 层嵌套、超过 MaxPayloadBytes 字节。
//
// 失败包装 ErrInvalidPayload。若输入已是规范形式，输出与输入逐字节相同。
func CanonicalizeJSON(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty JSON", ErrInvalidPayload)
	}
	if len(data) > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload %d exceeds %d bytes", ErrInvalidPayload, len(data), MaxPayloadBytes)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: invalid UTF-8", ErrInvalidPayload)
	}
	if len(data) >= 3 && data[0] == 0xef && data[1] == 0xbb && data[2] == 0xbf {
		return nil, fmt.Errorf("%w: UTF-8 BOM is not allowed", ErrInvalidPayload)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out bytes.Buffer
	if err := canonicalizeValue(dec, 0, &out); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: trailing data after JSON value", ErrInvalidPayload)
	}
	return out.Bytes(), nil
}

const maxCanonicalDepth = 32

func canonicalizeValue(dec *json.Decoder, depth int, out *bytes.Buffer) error {
	if depth > maxCanonicalDepth {
		return fmt.Errorf("%w: JSON nesting exceeds %d levels", ErrInvalidPayload, maxCanonicalDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			members := make(map[string][]byte)
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
				}
				key, ok := keyTok.(string)
				if !ok {
					return fmt.Errorf("%w: object key is not a string", ErrInvalidPayload)
				}
				if _, dup := members[key]; dup {
					return fmt.Errorf("%w: duplicate object key %q", ErrInvalidPayload, key)
				}
				var val bytes.Buffer
				if err := canonicalizeValue(dec, depth+1, &val); err != nil {
					return err
				}
				members[key] = val.Bytes()
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim('}') {
				return fmt.Errorf("%w: unterminated object", ErrInvalidPayload)
			}
			keys := make([]string, 0, len(members))
			for k := range members {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			out.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					out.WriteByte(',')
				}
				appendCanonicalString(out, k)
				out.WriteByte(':')
				out.Write(members[k])
			}
			out.WriteByte('}')
			return nil
		case '[':
			out.WriteByte('[')
			first := true
			for dec.More() {
				if !first {
					out.WriteByte(',')
				}
				first = false
				if err := canonicalizeValue(dec, depth+1, out); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim(']') {
				return fmt.Errorf("%w: unterminated array", ErrInvalidPayload)
			}
			out.WriteByte(']')
			return nil
		default:
			return fmt.Errorf("%w: unexpected delimiter %q", ErrInvalidPayload, v)
		}
	case string:
		appendCanonicalString(out, v)
		return nil
	case json.Number:
		s := v.String()
		digits := s
		neg := false
		if len(digits) > 0 && digits[0] == '-' {
			neg = true
			digits = digits[1:]
		}
		if len(digits) == 0 {
			return fmt.Errorf("%w: invalid number %q", ErrInvalidPayload, s)
		}
		for i := 0; i < len(digits); i++ {
			if digits[i] < '0' || digits[i] > '9' {
				return fmt.Errorf("%w: only integer numbers are allowed (got %q)", ErrInvalidPayload, s)
			}
		}
		if len(digits) > 1 && digits[0] == '0' {
			return fmt.Errorf("%w: non-canonical number %q", ErrInvalidPayload, s)
		}
		if neg && digits == "0" {
			return fmt.Errorf("%w: -0 is not a canonical integer", ErrInvalidPayload)
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return fmt.Errorf("%w: integer %q out of int64 range", ErrInvalidPayload, s)
		}
		out.WriteString(strconv.FormatInt(n, 10))
		return nil
	case bool:
		if v {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
		return nil
	case nil:
		out.WriteString("null")
		return nil
	default:
		return fmt.Errorf("%w: unsupported JSON token %T", ErrInvalidPayload, tok)
	}
}

func appendCanonicalString(out *bytes.Buffer, s string) {
	out.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			out.WriteString(`\"`)
		case r == '\\':
			out.WriteString(`\\`)
		case r < 0x20:
			fmt.Fprintf(out, `\u%04x`, r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
}

// ErrNotCanonical 表示签名所覆盖的 payload 字节不是规范 JSON（必须逐字节等于 CanonicalizeJSON 的输出）。
var ErrNotCanonical = errors.New("extmanifest: payload is not canonical JSON")

// ErrInvalidPayload 表示清单/载荷 JSON 结构非法或包含不受支持的 JSON 值。
var ErrInvalidPayload = errors.New("extmanifest: invalid payload")
