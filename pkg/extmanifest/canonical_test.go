package extmanifest

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestCanonicalizeJSONSortingAndWhitespace(t *testing.T) {
	in := []byte("{\n  \"b\": 1,\n  \"a\": [ 3, {\"z\": true, \"y\": null} ],\n  \"c\": \"hi\"\n}\n")
	got, err := CanonicalizeJSON(in)
	if err != nil {
		t.Fatalf("CanonicalizeJSON: %v", err)
	}
	want := `{"a":[3,{"y":null,"z":true}],"b":1,"c":"hi"}`
	if string(got) != want {
		t.Fatalf("canonical output:\n got %s\nwant %s", got, want)
	}
	again, err := CanonicalizeJSON(got)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("canonicalization is not idempotent: %s, %v", again, err)
	}
	// Unicode 键按码点/UTF-8 字节序排序：Z < a < é。
	got, err = CanonicalizeJSON([]byte(`{"é":1,"a":2,"Z":3}`))
	if err != nil || string(got) != `{"Z":3,"a":2,"é":1}` {
		t.Fatalf("unicode key order = %s, %v", got, err)
	}
	// 数组顺序保持；空对象/空数组规范化为 {} / []。
	got, err = CanonicalizeJSON([]byte(`[{"b":[],"a":{}}, 1, "x"]`))
	if err != nil || string(got) != `[{"a":{},"b":[]},1,"x"]` {
		t.Fatalf("array/empty containers = %s, %v", got, err)
	}
}

func TestCanonicalizeJSONStringEscaping(t *testing.T) {
	in := []byte(`{"s":"\u0041\/\n\"\\<>&é"}`)
	got, err := CanonicalizeJSON(in)
	if err != nil {
		t.Fatalf("CanonicalizeJSON: %v", err)
	}
	// 仅转义 `"`、`\` 与 U+0000..U+001F（统一 \u00xx 小写）；`/`、`<`、`>`、`&`、非 ASCII 原样输出。
	want := `{"s":"A/\u000a\"\\<>&é"}`
	if string(got) != want {
		t.Fatalf("canonical string:\n got %s\nwant %s", got, want)
	}
	// 所有控制字符统一 \u00xx（含 \t、\r、\b、\f、NUL）。
	got, err = CanonicalizeJSON([]byte(`{"c":"\u0000\u0008\u0009\u000a\u000c\u000d\u001f"}`))
	if err != nil {
		t.Fatal(err)
	}
	wantCtrl := `{"c":"\u0000\u0008\u0009\u000a\u000c\u000d\u001f"}`
	if string(got) != wantCtrl {
		t.Fatalf("control escapes:\n got %s\nwant %s", got, wantCtrl)
	}
	// 已是规范形式：空字符串、反斜杠、引号、U+2028/U+2029 原样。
	for _, s := range []string{`{"a":""}`, `{"a":"\\"}`, `{"a":"\""}`, "{\"a\":\"\u2028\u2029\"}", `{"a":"中文🎉"}`} {
		got, err := CanonicalizeJSON([]byte(s))
		if err != nil || string(got) != s {
			t.Errorf("canonical string %q changed to %q (err=%v)", s, got, err)
		}
	}
}

func TestCanonicalizeJSONNumbers(t *testing.T) {
	got, err := CanonicalizeJSON([]byte(`{"a":0,"b":-12,"c":9223372036854775807,"d":-9223372036854775808}`))
	if err != nil || string(got) != `{"a":0,"b":-12,"c":9223372036854775807,"d":-9223372036854775808}` {
		t.Fatalf("integer canonicalization = %s, %v", got, err)
	}
	bad := []string{
		`{"a":1.0}`, `{"a":1.5}`, `{"a":1e3}`, `{"a":1E3}`, `{"a":-0}`, `{"a":9223372036854775808}`,
		`{"a":-9223372036854775809}`, `{"a":+1}`, `{"a":.5}`,
	}
	for _, s := range bad {
		if _, err := CanonicalizeJSON([]byte(s)); !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("number JSON %s err = %v, want ErrInvalidPayload", s, err)
		}
	}
}

func TestCanonicalizeJSONInvalidInputs(t *testing.T) {
	deep := strings.Repeat("[", 40) + "0" + strings.Repeat("]", 40)
	oversize := `{"x":"` + strings.Repeat("a", MaxPayloadBytes) + `"}`
	cases := map[string][]byte{
		"empty":          nil,
		"whitespace":     []byte(" \n\t"),
		"bom":            append([]byte{0xef, 0xbb, 0xbf}, []byte(`{}`)...),
		"invalid_utf8":   {'{', '"', 'a', '"', ':', '"', 0xff, '"', '}'},
		"duplicate_keys": []byte(`{"a":1,"a":2}`),
		"trailing_value": []byte(`{} {}`),
		"trailing_junk":  []byte(`{} x`),
		"trailing_comma": []byte(`{"a":1,}`),
		"unclosed":       []byte(`{"a":[1,2}`),
		"bad_escape":     []byte(`{"a":"\x"}`),
		"too_deep":       []byte(deep),
		"too_large":      []byte(oversize),
	}
	for name, in := range cases {
		if _, err := CanonicalizeJSON(in); !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("%s: err = %v, want ErrInvalidPayload", name, err)
		}
	}
}

func TestCanonicalPayloadFromManifest(t *testing.T) {
	m := testManifest()
	canon, err := CanonicalPayload(&m)
	if err != nil {
		t.Fatalf("CanonicalPayload: %v", err)
	}
	// 键按字典序：顶层 extensions, generated_at, schema；扩展字段 asset_name 最先、version 最后。
	text := string(canon)
	if !strings.HasPrefix(text, `{"extensions":[{"asset_name":"gamelink-ext-virtual-lan-1.0.0.zip","description":`) {
		t.Fatalf("unexpected canonical payload prefix: %.120s", text)
	}
	if !strings.HasSuffix(text, `"version":"1.0.0"}],"generated_at":1800000000,"schema":1}`) {
		t.Fatalf("unexpected canonical payload suffix: %s", text[len(text)-80:])
	}
	again, err := CanonicalizeJSON(canon)
	if err != nil || !bytes.Equal(again, canon) {
		t.Fatalf("CanonicalPayload not canonical: %v", err)
	}
	if _, err := CanonicalPayload(nil); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("nil manifest err = %v", err)
	}
	bad := m
	bad.Schema = 2
	if _, err := CanonicalPayload(&bad); !errors.Is(err, ErrUnsupportedSchema) {
		t.Errorf("bad schema err = %v", err)
	}
	// 非规范字节不得被签名（必须经 CanonicalizeJSON/CanonicalPayload）。
	priv := testPrivateKey()
	if _, err := SignPayload(priv, []byte(`{"a": 1}`)); !errors.Is(err, ErrNotCanonical) {
		t.Errorf("SignPayload non-canonical err = %v, want ErrNotCanonical", err)
	}
	if _, err := SignPayload(ed25519BadKey(), canon); !errors.Is(err, ErrInvalidSigningKey) {
		t.Errorf("SignPayload short key err = %v", err)
	}
	if _, err := SignPayload(priv, nil); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("SignPayload empty payload err = %v", err)
	}
}
