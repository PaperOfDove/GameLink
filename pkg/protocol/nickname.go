package protocol

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidNickname 表示昵称不满足规范化/显示宽度/字符约束。
var ErrInvalidNickname = errors.New("protocol: invalid nickname")

// NormalizeNickname 裁剪首尾 Unicode 空白（strings.TrimSpace 语义），不做其它改写。
// 接收方（服务端/客户端）应先把用户输入规范化，再用 ValidateNickname 校验规范化结果。
func NormalizeNickname(raw string) string { return strings.TrimSpace(raw) }

// ValidateNickname 校验一个**已规范化**的昵称。空串合法（表示未设置/已清空）。
//
// 规则：
//   - 合法 UTF-8，UTF-8 字节数 ≤ MaxNicknameBytes（128）；
//   - 无首尾空白（必须已 Normalize）；不含控制字符（Cc）与不可见格式字符（Cf），
//     唯一例外是用于 emoji 组合的 ZWJ（U+200D）；
//   - 显示宽度（NicknameWidth）≤ MaxNicknameWidth（16）。
func ValidateNickname(normalized string) error {
	if normalized == "" {
		return nil
	}
	if !utf8.ValidString(normalized) {
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidNickname)
	}
	if len(normalized) > MaxNicknameBytes {
		return fmt.Errorf("%w: %d UTF-8 bytes exceeds %d", ErrInvalidNickname, len(normalized), MaxNicknameBytes)
	}
	if strings.TrimSpace(normalized) != normalized {
		return fmt.Errorf("%w: must not have leading or trailing whitespace", ErrInvalidNickname)
	}
	width, ok := NicknameWidth(normalized)
	if !ok {
		return fmt.Errorf("%w: contains control or forbidden format characters", ErrInvalidNickname)
	}
	if width > MaxNicknameWidth {
		return fmt.Errorf("%w: display width %d exceeds %d", ErrInvalidNickname, width, MaxNicknameWidth)
	}
	return nil
}

// ValidNickname 是 ValidateNickname(s) == nil 的便捷形式（s 必须已规范化）。
func ValidNickname(s string) bool { return ValidateNickname(s) == nil }

// NicknameWidth 计算昵称的显示宽度（列数），并报告字符是否合法。
//
// 计宽规则（确定性、零第三方依赖）：
//   - ASCII 可打印字符、拉丁/希腊/西里尔等普通字符：宽度 1；
//   - 中日韩文字、全角字符（Unicode East Asian Wide/Fullwidth 区间）：宽度 2；
//   - emoji（常见 emoji 区间）：宽度 2；变体选择符 U+FE0F 可把前面的窄字符提升为 emoji 宽度 2；
//   - 组合记号（Mn/Me）、变体选择符、emoji 肤色修饰符、ZWJ 及 ZWJ 连接的后续 emoji：同簇不再加宽；
//   - 区域指示符（国旗）成对合计宽度 2；
//   - 控制字符（Cc）、除 ZWJ 外的不可见格式字符（Cf）：非法，ok=false。
//
// 该函数不裁剪空白、不检查长度上限；调用方按 ValidateNickname 使用。
func NicknameWidth(s string) (width int, ok bool) {
	if !utf8.ValidString(s) {
		return 0, false
	}
	const zwj = '\u200D'
	const vs16 = '\uFE0F'
	inEmojiCluster := false // 当前簇以 emoji 宽字符开头或已被 VS16 提升为 emoji
	prevZWJ := false        // 上一个非组合字符是 ZWJ
	prevRI := false         // 上一个字符是尚未配对的区域指示符
	lastBaseWidth := 0      // 上一个非零宽基础字符贡献的宽度（供 VS16 升级判断）
	for _, r := range s {
		switch {
		case r == zwj:
			prevZWJ = true
			prevRI = false
			continue
		case r == vs16:
			// 变体选择符：将前面的窄基础字符（宽度 1）提升为 emoji 宽度 2。
			if lastBaseWidth == 1 && !inEmojiCluster {
				width++
				inEmojiCluster = true
				lastBaseWidth = 2
			}
			continue
		case isSkinToneModifier(r):
			// 肤色修饰符：附着在前一个 emoji 上，不加宽。
			if inEmojiCluster {
				continue
			}
			// 孤立肤色修饰符按普通 emoji 计宽。
			width += 2
			inEmojiCluster = true
			lastBaseWidth = 2
			prevRI = false
			continue
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
			// 组合记号：零宽；不破坏 emoji 簇状态。
			continue
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return 0, false
		}

		// 区域指示符（国旗）：两两配对，每对宽度 2。
		if isRegionalIndicator(r) {
			inEmojiCluster = false
			prevZWJ = false
			lastBaseWidth = 0
			if prevRI {
				prevRI = false
				// 第二个指示符不加宽。
			} else {
				prevRI = true
				width += 2
			}
			continue
		}
		prevRI = false

		if isEmojiWide(r) {
			if prevZWJ && inEmojiCluster {
				// ZWJ 连接的后续 emoji 属于同一簇，不加宽。
				prevZWJ = false
				lastBaseWidth = 0
				continue
			}
			width += 2
			inEmojiCluster = true
			prevZWJ = false
			lastBaseWidth = 2
			continue
		}
		if inEmojiCluster && prevZWJ {
			// ZWJ 后接了非 emoji 基础字符：结束旧簇并按其自身宽度计。
		}
		// 普通/全角基础字符。
		prevZWJ = false
		inEmojiCluster = false
		if isWideRune(r) {
			width += 2
			lastBaseWidth = 2
		} else {
			width++
			lastBaseWidth = 1
		}
	}
	return width, true
}

// isSkinToneModifier 报告是否为 emoji 肤色修饰符（U+1F3FB..U+1F3FF）。
func isSkinToneModifier(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

// isRegionalIndicator 报告是否为区域指示符（U+1F1E6..U+1F1FF）。
func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// isEmojiWide 报告是否为按 emoji 宽度 2 计宽的码点（不含区域指示符与肤色修饰符，二者单独处理）。
func isEmojiWide(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		// 麻将/多米诺/扑克/表情/交通/补充符号/扩展 A 等 emoji 区；区域指示符与肤色已在前面处理。
		if isRegionalIndicator(r) || isSkinToneModifier(r) {
			return false
		}
		return true
	case r >= 0x2600 && r <= 0x27BF:
		// 杂项符号与装饰符号（☀❤✨✅ 等常见 emoji）。
		return true
	case r == 0x231A || r == 0x231B || r == 0x23F0 || r == 0x23F3:
		return true
	case r >= 0x23E9 && r <= 0x23EC:
		return true
	case r == 0x25FD || r == 0x25FE:
		return true
	case r >= 0x2B1B && r <= 0x2B1C:
		return true
	case r == 0x2B50 || r == 0x2B55:
		return true
	default:
		return false
	}
}

// isWideRune 报告是否为 East Asian Wide/Fullwidth 码点（不含 emoji，emoji 由 isEmojiWide 处理）。
func isWideRune(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115F: // Hangul Jamo 初声
		return true
	case r == 0x2329 || r == 0x232A:
		return true
	case r >= 0x2E80 && r <= 0x303E: // CJK 部首/符号与标点（不含 0x303F）
		return true
	case r >= 0x3041 && r <= 0x33FF: // 平假名/片假名/注音/谚文兼容/CJK 兼容
		return true
	case r >= 0x3400 && r <= 0x4DBF: // CJK 扩展 A
		return true
	case r >= 0x4E00 && r <= 0x9FFF: // CJK 统一表意文字
		return true
	case r >= 0xA000 && r <= 0xA4CF: // 彝文/彝文音节
		return true
	case r >= 0xA960 && r <= 0xA97F: // Hangul Jamo 扩展 A
		return true
	case r >= 0xAC00 && r <= 0xD7A3: // 谚文音节
		return true
	case r >= 0xF900 && r <= 0xFAFF: // CJK 兼容表意文字
		return true
	case r >= 0xFE10 && r <= 0xFE19: // 竖排标点
		return true
	case r >= 0xFE30 && r <= 0xFE6F: // CJK 兼容形式
		return true
	case r >= 0xFF00 && r <= 0xFF60: // 全角 ASCII/标点/半角片假名
		return true
	case r >= 0xFFE0 && r <= 0xFFE6: // 全角符号
		return true
	case r >= 0x1B000 && r <= 0x1B2FF: // 假名补充/假名扩展
		return true
	case r >= 0x20000 && r <= 0x3FFFD: // CJK 扩展 B 及以后
		return true
	default:
		return false
	}
}
