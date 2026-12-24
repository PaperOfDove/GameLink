package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestNicknameWidth(t *testing.T) {
	cases := []struct {
		name string
		s    string
		want int
	}{
		{"empty", "", 0},
		{"ascii", "Player01", 8},
		{"ascii symbols", "a b-_!", 6},
		{"latin1", "café", 4},
		{"cyrillic", "Привет", 6},
		{"chinese", "小明", 4},
		{"chinese full", "樱花联机", 8},
		{"mixed", "A中B", 4}, // 1 + 2 + 1
		{"hiragana", "ひらがな", 8},
		{"hangul", "한글", 4},
		{"fullwidth latin", "ＡＢ", 4},
		{"fullwidth digits", "１２３４５６７８", 16},
		{"fullwidth punctuation", "！？", 4},
		{"cjk punctuation", "，。", 4},
		{"emoji grinning", "😀", 2},
		{"emoji with ascii", "a😀中", 5},
		{"emoji 8", strings.Repeat("😀", 8), 16},
		{"emoji 9", strings.Repeat("😀", 9), 18},
		{"heart emoji", "❤️", 2},     // U+2764 + VS16
		{"copyright emoji", "©️", 2}, // 窄字符 + VS16 提升
		{"skin tone", "👍🏽", 2},
		{"zwj family", "👨‍👩‍👧‍👦", 2},
		{"zwj technologist", "👩‍💻", 2},
		{"flag china", "🇨🇳", 2},
		{"two flags", "🇨🇳🇺🇸", 4},
		{"keycap 1", "1️⃣", 2},
		{"combining accent", "e\u0301", 1},
		{"variation text", "❤︎", 2},
	}
	for _, tc := range cases {
		got, ok := NicknameWidth(tc.s)
		if !ok {
			t.Errorf("%s: NicknameWidth(%q) invalid", tc.name, tc.s)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: NicknameWidth(%q) = %d, want %d", tc.name, tc.s, got, tc.want)
		}
	}
}

func TestNicknameWidthRejectsControls(t *testing.T) {
	bad := []string{
		"a\x00b", "a\nb", "a\tb", "a\x7fb", "ok\u0085x",
		"zero\u200bwidth", // ZWSP Cf
		"bidi\u202eoverride",
		"feff\ufeffbom",
		string([]byte{0xff, 0xfe}),
	}
	for _, s := range bad {
		if _, ok := NicknameWidth(s); ok {
			t.Errorf("NicknameWidth(%q) accepted invalid characters", s)
		}
	}
}

func TestNormalizeAndValidateNickname(t *testing.T) {
	if got := NormalizeNickname("  小明\u3000\n"); got != "小明" {
		t.Errorf("NormalizeNickname = %q, want 小明", got)
	}
	if got := NormalizeNickname(" \t\r\n "); got != "" {
		t.Errorf("whitespace-only normalize = %q, want empty", got)
	}
	if err := ValidateNickname(""); err != nil {
		t.Errorf("empty nickname (clear) rejected: %v", err)
	}
	if err := ValidateNickname(NormalizeNickname("  小明  ")); err != nil {
		t.Errorf("normalized nickname rejected: %v", err)
	}
	// 最大宽度 16：16 ASCII / 8 汉字 / 8 全角 / 8 emoji 合法；再多 1 列即拒绝。
	valid := []string{
		strings.Repeat("a", 16),
		strings.Repeat("中", 8),
		strings.Repeat("Ａ", 8),
		strings.Repeat("😀", 8),
		"玩家01",
		"小 明",       // 内部空格合法
		"👨‍👩‍👧‍👦家庭", // 2 + 4 = 6
	}
	for _, s := range valid {
		if err := ValidateNickname(s); err != nil {
			t.Errorf("ValidateNickname(%q) = %v, want nil", s, err)
		}
	}
	invalid := []string{
		strings.Repeat("a", 17),
		strings.Repeat("中", 9),
		strings.Repeat("Ａ", 9),
		strings.Repeat("😀", 9),
		"a" + strings.Repeat("中", 8), // 1+16=17
		" 小明",
		"小明 ",
		"\t",
		"a\nb",
		"a\x00b",
		"zero\u200bwidth",
		string([]byte{0xff}),
		strings.Repeat("a", MaxNicknameBytes+1),
		// 超长 ZWJ 链：宽度合法但 UTF-8 字节数超过 MaxNicknameBytes。
		strings.Repeat("👨‍👩‍", 20),
	}
	for _, s := range invalid {
		err := ValidateNickname(s)
		if err == nil {
			t.Errorf("ValidateNickname(%q) = nil, want error", s)
			continue
		}
		if !errors.Is(err, ErrInvalidNickname) {
			t.Errorf("ValidateNickname(%q) error = %v, want ErrInvalidNickname", s, err)
		}
		if ValidNickname(s) {
			t.Errorf("ValidNickname(%q) = true, want false", s)
		}
	}
	// 重复昵称是允许的（无唯一性检查）：两个相同昵称都合法。
	if !ValidNickname("同名玩家") || !ValidNickname("同名玩家") {
		t.Errorf("duplicate nicknames must be allowed")
	}
	// 合法昵称编码后 UTF-8 字节数不超过上限。
	if len(strings.Repeat("😀", 8)) != 32 || MaxNicknameBytes < 32 {
		t.Fatalf("MaxNicknameBytes too small for 8 emoji")
	}
}
