package zbase32

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

func TestAlphabet(t *testing.T) {
	if len(Alphabet) != 32 {
		t.Fatalf("alphabet length = %d, want 32", len(Alphabet))
	}
	seen := make(map[byte]bool, 32)
	for i := 0; i < len(Alphabet); i++ {
		c := Alphabet[i]
		if seen[c] {
			t.Fatalf("duplicate alphabet character %q", c)
		}
		seen[c] = true
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			t.Fatalf("alphabet contains non-alphanumeric %q", c)
		}
	}
	// z-base-32 刻意排除易混淆字符。
	for _, c := range []byte{'0', '2', 'l', 'v'} {
		if seen[c] {
			t.Fatalf("alphabet must not contain %q", c)
		}
	}
}

func TestKnownVectors(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"f", "ca"},
		{"fo", "c3zo"},
		{"foo", "c3zs6"},
		{"foob", "c3zs6ao"},
		{"fooba", "c3zs6aub"},
		{"foobar", "c3zs6aubqe"},
	}
	for _, tc := range cases {
		if got := Encode([]byte(tc.in)); got != tc.want {
			t.Errorf("Encode(%q) = %q, want %q", tc.in, got, tc.want)
		}
		got, err := Decode(tc.want)
		if err != nil {
			t.Errorf("Decode(%q) error: %v", tc.want, err)
			continue
		}
		if string(got) != tc.in {
			t.Errorf("Decode(%q) = %q, want %q", tc.want, got, tc.in)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for n := 0; n <= 80; n++ {
		src := make([]byte, n)
		if _, err := rand.Read(src); err != nil {
			t.Fatal(err)
		}
		enc := Encode(src)
		if enc != strings.ToLower(enc) {
			t.Fatalf("encoding not lowercase: %q", enc)
		}
		dec, err := Decode(enc)
		if err != nil {
			t.Fatalf("len %d: decode error: %v", n, err)
		}
		if !bytes.Equal(dec, src) {
			t.Fatalf("len %d: round trip mismatch", n)
		}
		// 大写输入等价于小写输入。
		decUpper, err := Decode(strings.ToUpper(enc))
		if err != nil {
			t.Fatalf("len %d: uppercase decode error: %v", n, err)
		}
		if !bytes.Equal(decUpper, src) {
			t.Fatalf("len %d: uppercase round trip mismatch", n)
		}
	}
}

func TestAllSingleBytes(t *testing.T) {
	for b := 0; b < 256; b++ {
		src := []byte{byte(b)}
		enc := Encode(src)
		if len(enc) != 2 {
			t.Fatalf("Encode([%d]) length = %d, want 2 (%q)", b, len(enc), enc)
		}
		dec, err := Decode(enc)
		if err != nil || !bytes.Equal(dec, src) {
			t.Fatalf("byte %d round trip failed: %v %v", b, dec, err)
		}
	}
}

func TestDecodeInvalidCharacter(t *testing.T) {
	for _, bad := range []string{"c0", "c2", "cl", "cv", "c!", "c ", "é"} {
		_, err := Decode(bad)
		if !errors.Is(err, ErrInvalidCharacter) {
			t.Errorf("Decode(%q) error = %v, want ErrInvalidCharacter", bad, err)
		}
	}
}

func TestDecodeNonCanonical(t *testing.T) {
	cases := []string{
		"c3z", // 15 bit: 末组 7 bit，非规范长度
		"c3",  // "f" 的规范编码是 "co"；"c3" 末组填充位非零
		"c",   // 5 bit 不足以构成字节
	}
	for _, bad := range cases {
		_, err := Decode(bad)
		if !errors.Is(err, ErrNonCanonical) {
			t.Errorf("Decode(%q) error = %v, want ErrNonCanonical", bad, err)
		}
	}
}

func TestEncodeEmpty(t *testing.T) {
	if got := Encode(nil); got != "" {
		t.Fatalf("Encode(nil) = %q", got)
	}
	dec, err := Decode("")
	if err != nil || len(dec) != 0 {
		t.Fatalf("Decode(\"\") = %v, %v", dec, err)
	}
}
