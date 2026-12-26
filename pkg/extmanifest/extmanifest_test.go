package extmanifest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// 本文件所有密钥/摘要/版本均为合成测试数据（固定种子派生），不是生产密钥。
func testSeed() []byte { return bytes.Repeat([]byte{0x42}, 32) }

func testPrivateKey() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(testSeed()) }

func testPublicKey() ed25519.PublicKey { return testPrivateKey().Public().(ed25519.PublicKey) }

func otherPrivateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x24}, 32))
}

func ed25519BadKey() ed25519.PrivateKey { return ed25519.PrivateKey([]byte{1, 2, 3}) }

func testExtension() Extension {
	return Extension{
		ID:               ExtensionIDVirtualLAN,
		Name:             "虚拟局域网",
		Description:      "通过 Game Link 组起 IPv4 虚拟局域网",
		Version:          ExtensionVersionVirtualLAN,
		ReleaseTag:       VLANReleaseTag,
		AssetName:        VLANAssetName,
		DownloadURL:      DownloadURLFor(VLANReleaseTag, VLANAssetName),
		Size:             12345678,
		SHA256:           strings.Repeat("ab", 32),
		MinClientVersion: "0.2.5",
		MinServerVersion: "0.2.5",
		Platforms:        []string{PlatformWindows},
	}
}

func testManifest() Manifest {
	return Manifest{Schema: PayloadSchema, GeneratedAt: 1800000000, Extensions: []Extension{testExtension()}}
}

func signedTestManifest(t *testing.T, m Manifest) []byte {
	t.Helper()
	raw, err := BuildSignedEnvelope(testPrivateKey(), &m)
	if err != nil {
		t.Fatalf("BuildSignedEnvelope: %v", err)
	}
	return raw
}

func signedEnvelopeRaw(t *testing.T, priv ed25519.PrivateKey, payload string) []byte {
	t.Helper()
	sig := ed25519.Sign(priv, SigningInput([]byte(payload)))
	env := Envelope{Schema: EnvelopeSchema, Algorithm: AlgorithmEd25519, Payload: payload, Signature: hex.EncodeToString(sig)}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func envelopeFromRaw(t *testing.T, raw []byte) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	return env
}

func marshalEnvelope(t *testing.T, env Envelope) []byte {
	t.Helper()
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestManifestValidate(t *testing.T) {
	m := testManifest()
	if err := m.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if _, ok := (&m).Extension(ExtensionIDVirtualLAN); !ok {
		t.Fatal("Extension lookup failed")
	}
	if _, ok := (&m).Extension("missing"); ok {
		t.Fatal("unknown extension should not be found")
	}
	var nilManifest *Manifest
	if _, ok := nilManifest.Extension("x"); ok {
		t.Fatal("nil manifest lookup should be false")
	}

	bad := map[string]Manifest{
		"schema_zero":   func() Manifest { m := testManifest(); m.Schema = 0; return m }(),
		"schema_two":    func() Manifest { m := testManifest(); m.Schema = 2; return m }(),
		"generated_at":  func() Manifest { m := testManifest(); m.GeneratedAt = 0; return m }(),
		"nil_exts":      {Schema: PayloadSchema, GeneratedAt: 1800000000},
		"empty_exts_ok": {Schema: PayloadSchema, GeneratedAt: 1800000000, Extensions: []Extension{}},
	}
	for name, mm := range bad {
		err := mm.Validate()
		if name == "empty_exts_ok" {
			if err != nil {
				t.Errorf("empty extension list should be schema-valid: %v", err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: expected error", name)
			continue
		}
		if name == "schema_zero" || name == "schema_two" {
			if !errors.Is(err, ErrUnsupportedSchema) {
				t.Errorf("%s: err = %v, want ErrUnsupportedSchema", name, err)
			}
		} else if !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("%s: err = %v, want ErrInvalidPayload", name, err)
		}
	}
	tooMany := testManifest()
	for i := 0; i < MaxExtensions; i++ {
		tooMany.Extensions = append(tooMany.Extensions, testExtension())
	}
	if err := tooMany.Validate(); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("too many extensions err = %v", err)
	}
	dup := testManifest()
	e2 := testExtension()
	e2.Version = "1.0.1"
	e2.AssetName = "gamelink-ext-virtual-lan-1.0.1.zip"
	e2.DownloadURL = DownloadURLFor(VLANReleaseTag, e2.AssetName)
	dup.Extensions = append(dup.Extensions, e2)
	if err := dup.Validate(); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("duplicate extension id err = %v", err)
	}
	// 第二个不同 id 的扩展合法。
	two := testManifest()
	e3 := testExtension()
	e3.ID, e3.ReleaseTag, e3.AssetName = "voice-chat", "ext-voice-v1.0.0", "gamelink-ext-voice-chat-1.0.0.zip"
	e3.DownloadURL = DownloadURLFor(e3.ReleaseTag, e3.AssetName)
	two.Extensions = append(two.Extensions, e3)
	if err := two.Validate(); err != nil {
		t.Errorf("second extension with distinct id should be valid: %v", err)
	}
	if got, ok := two.Extension("voice-chat"); !ok || got.ReleaseTag != "ext-voice-v1.0.0" {
		t.Errorf("Extension(voice-chat) = %+v, %v", got, ok)
	}
}

func TestExtensionValidateRejections(t *testing.T) {
	base := testExtension()
	cases := map[string]func(e *Extension){
		"id_uppercase":       func(e *Extension) { e.ID = "Virtual-LAN" },
		"id_underscore":      func(e *Extension) { e.ID = "virtual_lan" },
		"id_leading_dash":    func(e *Extension) { e.ID = "-vlan" },
		"id_trailing_dash":   func(e *Extension) { e.ID = "vlan-" },
		"id_double_dash":     func(e *Extension) { e.ID = "virtual--lan" },
		"id_too_short":       func(e *Extension) { e.ID = "v" },
		"id_too_long":        func(e *Extension) { e.ID = "a" + strings.Repeat("b", MaxExtensionIDLen) },
		"id_digit_first":     func(e *Extension) { e.ID = "1vlan" },
		"name_empty":         func(e *Extension) { e.Name = "" },
		"name_padded":        func(e *Extension) { e.Name = " 虚拟局域网" },
		"name_control":       func(e *Extension) { e.Name = "虚拟\x01局域网" },
		"name_newline":       func(e *Extension) { e.Name = "虚拟\n局域网" },
		"name_too_long":      func(e *Extension) { e.Name = strings.Repeat("a", MaxExtensionNameBytes+1) },
		"name_invalid_utf8":  func(e *Extension) { e.Name = string([]byte{0xff, 0xfe}) },
		"desc_empty":         func(e *Extension) { e.Description = "" },
		"desc_padded":        func(e *Extension) { e.Description = "简介 " },
		"desc_control":       func(e *Extension) { e.Description = "a\tb" },
		"desc_too_long":      func(e *Extension) { e.Description = strings.Repeat("a", MaxExtensionDescriptionBytes+1) },
		"version_two_parts":  func(e *Extension) { e.Version = "1.0" },
		"version_prefix":     func(e *Extension) { e.Version = "v1.0.0" },
		"version_leading0":   func(e *Extension) { e.Version = "01.0.0" },
		"version_prerelease": func(e *Extension) { e.Version = "1.0.0-rc1" },
		"version_build":      func(e *Extension) { e.Version = "1.0.0+build" },
		"version_empty":      func(e *Extension) { e.Version = "" },
		"tag_empty":          func(e *Extension) { e.ReleaseTag = "" },
		"tag_leading_dash":   func(e *Extension) { e.ReleaseTag = "-ext" },
		"tag_space":          func(e *Extension) { e.ReleaseTag = "ext tag" },
		"tag_slash":          func(e *Extension) { e.ReleaseTag = "ext/tag" },
		"tag_dotdot":         func(e *Extension) { e.ReleaseTag = "a..b" },
		"tag_colon":          func(e *Extension) { e.ReleaseTag = "ext:tag" },
		"tag_too_long":       func(e *Extension) { e.ReleaseTag = strings.Repeat("a", MaxReleaseTagLen+1) },
		"asset_not_zip":      func(e *Extension) { e.AssetName = "pkg.tar.gz" },
		"asset_just_ext":     func(e *Extension) { e.AssetName = ".zip" },
		"asset_slash":        func(e *Extension) { e.AssetName = "a/b.zip" },
		"asset_backslash":    func(e *Extension) { e.AssetName = `a\b.zip` },
		"asset_dotdot":       func(e *Extension) { e.AssetName = "a..b.zip" },
		"asset_uppercase":    func(e *Extension) { e.AssetName = "pkg.ZIP" },
		"asset_too_long":     func(e *Extension) { e.AssetName = strings.Repeat("a", MaxAssetNameLen-3) + ".zip" },
		"url_http":           func(e *Extension) { e.DownloadURL = strings.Replace(e.DownloadURL, "https://", "http://", 1) },
		"url_other_repo": func(e *Extension) {
			e.DownloadURL = strings.Replace(e.DownloadURL, "PaperOfDove/GameLink", "attacker/GameLink", 1)
		},
		"url_other_host": func(e *Extension) {
			e.DownloadURL = strings.Replace(e.DownloadURL, "github.com", "github.com.evil.example", 1)
		},
		"url_query":          func(e *Extension) { e.DownloadURL += "?download=1" },
		"url_fragment":       func(e *Extension) { e.DownloadURL += "#x" },
		"url_trailing_slash": func(e *Extension) { e.DownloadURL += "/" },
		"url_wrong_tag":      func(e *Extension) { e.DownloadURL = DownloadURLFor("ext-vlan-v9.9.9", e.AssetName) },
		"url_wrong_asset":    func(e *Extension) { e.DownloadURL = DownloadURLFor(e.ReleaseTag, "other.zip") },
		"url_empty":          func(e *Extension) { e.DownloadURL = "" },
		"url_path_traversal": func(e *Extension) {
			e.DownloadURL = OfficialReleaseDownloadBase + e.ReleaseTag + "/../evil.zip"
		},
		"size_zero":        func(e *Extension) { e.Size = 0 },
		"size_negative":    func(e *Extension) { e.Size = -1 },
		"size_too_large":   func(e *Extension) { e.Size = MaxExtensionPackageSize + 1 },
		"sha_uppercase":    func(e *Extension) { e.SHA256 = strings.ToUpper(e.SHA256) },
		"sha_short":        func(e *Extension) { e.SHA256 = e.SHA256[:63] },
		"sha_long":         func(e *Extension) { e.SHA256 += "a" },
		"sha_nonhex":       func(e *Extension) { e.SHA256 = strings.Repeat("zz", 32) },
		"min_client_bad":   func(e *Extension) { e.MinClientVersion = "0.2" },
		"min_client_empty": func(e *Extension) { e.MinClientVersion = "" },
		"min_server_bad":   func(e *Extension) { e.MinServerVersion = "v0.2.5" },
		"min_server_empty": func(e *Extension) { e.MinServerVersion = "" },
		"platforms_nil":    func(e *Extension) { e.Platforms = nil },
		"platforms_empty":  func(e *Extension) { e.Platforms = []string{} },
		"platform_linux":   func(e *Extension) { e.Platforms = []string{"linux"} },
		"platform_dup":     func(e *Extension) { e.Platforms = []string{"windows", "windows"} },
		"platform_mixed":   func(e *Extension) { e.Platforms = []string{"windows", "linux"} },
	}
	for name, mod := range cases {
		e := base
		e.Platforms = append([]string(nil), base.Platforms...)
		mod(&e)
		err := e.Validate()
		if err == nil {
			t.Errorf("%s: expected validation error", name)
			continue
		}
		if !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("%s: err = %v, want ErrInvalidPayload", name, err)
		}
	}
	// 上界恰好合法。
	ok := base
	ok.Size = MaxExtensionPackageSize
	ok.Name = strings.Repeat("a", MaxExtensionNameBytes)
	ok.Description = strings.Repeat("b", MaxExtensionDescriptionBytes)
	if err := ok.Validate(); err != nil {
		t.Errorf("boundary values should be valid: %v", err)
	}
	if !base.SupportsPlatform("windows") || base.SupportsPlatform("linux") || base.SupportsPlatform("") {
		t.Error("SupportsPlatform mismatch")
	}
}

func TestSemverComparisons(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.5", "0.2.5", 0},
		{"0.2.5", "0.2.4", 1},
		{"0.2.4", "0.2.5", -1},
		{"0.10.0", "0.9.9", 1},
		{"1.0.0", "0.99.99", 1},
		{"2.0.0", "1.999.999", 1},
		{"0.2.10", "0.2.9", 1},
	}
	for _, tc := range cases {
		got, err := CompareSemver(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Errorf("CompareSemver(%s,%s) = %d, %v; want %d", tc.a, tc.b, got, err, tc.want)
		}
	}
	if ok, err := VersionAtLeast("0.2.5", "0.2.5"); err != nil || !ok {
		t.Errorf("VersionAtLeast(0.2.5,0.2.5) = %v, %v", ok, err)
	}
	if ok, err := VersionAtLeast("0.2.4", "0.2.5"); err != nil || ok {
		t.Errorf("VersionAtLeast(0.2.4,0.2.5) = %v, %v", ok, err)
	}
	if ok, err := VersionAtLeast("1.0.0", "0.2.5"); err != nil || !ok {
		t.Errorf("VersionAtLeast(1.0.0,0.2.5) = %v, %v", ok, err)
	}
	for _, bad := range []string{"", "1", "1.2", "1.2.3.4", "01.2.3", "1.02.3", "1.2.03", "v1.2.3", "1.2.x", "1..3", "1.2.3-rc1", " 1.2.3", "1.2.3 "} {
		if _, err := ParseSemver(bad); !errors.Is(err, ErrInvalidSemver) {
			t.Errorf("ParseSemver(%q) err = %v, want ErrInvalidSemver", bad, err)
		}
		if _, err := CompareSemver(bad, "0.2.5"); !errors.Is(err, ErrInvalidSemver) {
			t.Errorf("CompareSemver(%q,..) err = %v, want ErrInvalidSemver", bad, err)
		}
	}
	if _, err := CompareSemver("0.2.5", "bad"); !errors.Is(err, ErrInvalidSemver) {
		t.Errorf("CompareSemver(0.2.5,bad) err = %v", err)
	}
}

func TestBuildSignVerifyRoundTrip(t *testing.T) {
	m := testManifest()
	raw := signedTestManifest(t, m)
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Fatalf("signed manifest should end with newline")
	}
	var env Envelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&env); err != nil {
		t.Fatalf("envelope decode: %v", err)
	}
	if env.Schema != EnvelopeSchema || env.Algorithm != AlgorithmEd25519 || len(env.Signature) != 128 || strings.ToLower(env.Signature) != env.Signature {
		t.Fatalf("envelope fields wrong: schema=%d algorithm=%q siglen=%d", env.Schema, env.Algorithm, len(env.Signature))
	}
	canon, err := CanonicalPayload(&m)
	if err != nil {
		t.Fatal(err)
	}
	if env.Payload != string(canon) {
		t.Fatalf("envelope payload is not canonical payload bytes")
	}
	got, err := Verify(testPublicKey(), raw)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !reflect.DeepEqual(got.Manifest, m) {
		t.Fatalf("verified manifest mismatch:\n got %+v\nwant %+v", got.Manifest, m)
	}
	if !bytes.Equal(got.Payload, canon) || len(got.Signature) != ed25519.SignatureSize {
		t.Fatalf("verified payload/signature wrong: payload=%d sig=%d", len(got.Payload), len(got.Signature))
	}
	if e, ok := got.Extension(ExtensionIDVirtualLAN); !ok || e.AssetName != VLANAssetName {
		t.Fatalf("verified manifest extension lookup failed: %+v %v", e, ok)
	}
	if _, ok := got.Extension("nope"); ok {
		t.Fatal("unknown extension found")
	}
	var nilVerified *VerifiedManifest
	if _, ok := nilVerified.Extension("x"); ok {
		t.Fatal("nil VerifiedManifest lookup should be false")
	}
	// 独立用标准库验证签名输入 = 域标签 || payload。
	sig, _ := hex.DecodeString(env.Signature)
	wantInput := append([]byte("gamelink/ext-manifest/v1\n"), []byte(env.Payload)...)
	if !bytes.Equal(SigningInput([]byte(env.Payload)), wantInput) {
		t.Fatal("SigningInput domain label mismatch")
	}
	if !ed25519.Verify(testPublicKey(), wantInput, sig) {
		t.Fatal("independent Ed25519 verification failed")
	}
	if _, err := BuildSignedEnvelope(ed25519BadKey(), &m); !errors.Is(err, ErrInvalidSigningKey) {
		t.Errorf("BuildSignedEnvelope short key err = %v", err)
	}
	if _, err := BuildSignedEnvelope(nil, &m); !errors.Is(err, ErrInvalidSigningKey) {
		t.Errorf("BuildSignedEnvelope nil key err = %v", err)
	}
	if _, err := BuildSignedEnvelope(testPrivateKey(), nil); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("BuildSignedEnvelope nil manifest err = %v", err)
	}
	// 空扩展列表的合法清单也可签名/验证。
	empty := Manifest{Schema: PayloadSchema, GeneratedAt: 1800000000, Extensions: []Extension{}}
	rawEmpty := signedTestManifest(t, empty)
	gotEmpty, err := Verify(testPublicKey(), rawEmpty)
	if err != nil || len(gotEmpty.Manifest.Extensions) != 0 {
		t.Fatalf("empty manifest verify: %+v %v", gotEmpty, err)
	}
	// 含需要 JSON 转义的文本（引号/反斜杠/HTML 字符/非 ASCII）的清单同样规范化、签名并可验证。
	special := testManifest()
	special.Extensions[0].Name = `虚拟<LAN>&"测试"`
	special.Extensions[0].Description = `a\b <c> & "d" / é`
	specialRaw := signedTestManifest(t, special)
	gotSpecial, err := Verify(testPublicKey(), specialRaw)
	if err != nil {
		t.Fatalf("special-character manifest verify: %v", err)
	}
	if gotSpecial.Manifest.Extensions[0].Name != special.Extensions[0].Name || gotSpecial.Manifest.Extensions[0].Description != special.Extensions[0].Description {
		t.Fatalf("special-character manifest roundtrip mismatch: %+v", gotSpecial.Manifest.Extensions[0])
	}
	if !strings.Contains(string(gotSpecial.Payload), `虚拟<LAN>&`) || strings.Contains(string(gotSpecial.Payload), `\u003c`) {
		t.Fatalf("canonical payload should keep <, >, & unescaped: %s", gotSpecial.Payload)
	}
}

func TestVerifyRejections(t *testing.T) {
	priv, pub := testPrivateKey(), testPublicKey()
	raw := signedTestManifest(t, testManifest())
	env := envelopeFromRaw(t, raw)

	if _, err := Verify(otherPrivateKey().Public().(ed25519.PublicKey), raw); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("wrong public key err = %v, want ErrInvalidSignature", err)
	}
	if _, err := Verify(ed25519.PublicKey{1, 2}, raw); !errors.Is(err, ErrInvalidPublicKey) {
		t.Errorf("short public key err = %v, want ErrInvalidPublicKey", err)
	}
	if _, err := Verify(pub, nil); !errors.Is(err, ErrEnvelopeTooLarge) {
		t.Errorf("empty envelope err = %v, want ErrEnvelopeTooLarge", err)
	}
	if _, err := Verify(pub, append(append([]byte(nil), raw...), bytes.Repeat([]byte(" "), MaxEnvelopeBytes)...)); !errors.Is(err, ErrEnvelopeTooLarge) {
		t.Errorf("oversize envelope err = %v, want ErrEnvelopeTooLarge", err)
	}

	// 篡改 payload（保持 JSON 合法）→ 验签失败。
	tamperedEnv := env
	tamperedEnv.Payload = string(bytes.Replace([]byte(env.Payload), []byte(`"size":12345678`), []byte(`"size":12345679`), 1))
	if tamperedEnv.Payload == env.Payload {
		t.Fatal("test tamper did not change payload")
	}
	tampered := marshalEnvelope(t, tamperedEnv)
	if _, err := Verify(pub, tampered); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("tampered payload err = %v, want ErrInvalidSignature", err)
	}
	// 篡改签名：改一个 hex 字符。
	badSig := env
	flip := byte('0')
	if env.Signature[0] == '0' {
		flip = '1'
	}
	badSig.Signature = string(flip) + env.Signature[1:]
	if _, err := Verify(pub, marshalEnvelope(t, badSig)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("tampered signature err = %v, want ErrInvalidSignature", err)
	}
	upperSig := env
	upperSig.Signature = strings.ToUpper(env.Signature)
	if _, err := Verify(pub, marshalEnvelope(t, upperSig)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("uppercase signature err = %v, want ErrInvalidSignature", err)
	}
	shortSig := env
	shortSig.Signature = env.Signature[:127]
	if _, err := Verify(pub, marshalEnvelope(t, shortSig)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("short signature err = %v, want ErrInvalidSignature", err)
	}

	// 信封字段错误/篡改。
	badSchema := env
	badSchema.Schema = 2
	if _, err := Verify(pub, marshalEnvelope(t, badSchema)); !errors.Is(err, ErrUnsupportedSchema) {
		t.Errorf("envelope schema 2 err = %v, want ErrUnsupportedSchema", err)
	}
	badAlgo := env
	badAlgo.Algorithm = "rsa"
	if _, err := Verify(pub, marshalEnvelope(t, badAlgo)); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("algorithm rsa err = %v, want ErrInvalidEnvelope", err)
	}
	emptyAlgo := env
	emptyAlgo.Algorithm = ""
	if _, err := Verify(pub, marshalEnvelope(t, emptyAlgo)); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("empty algorithm err = %v, want ErrInvalidEnvelope", err)
	}
	emptyPayload := env
	emptyPayload.Payload = ""
	if _, err := Verify(pub, marshalEnvelope(t, emptyPayload)); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("empty payload err = %v, want ErrInvalidEnvelope", err)
	}
	var gen map[string]any
	if err := json.Unmarshal(raw, &gen); err != nil {
		t.Fatal(err)
	}
	gen["unsigned_extra"] = "x"
	extraRaw, _ := json.Marshal(gen)
	if _, err := Verify(pub, extraRaw); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("unknown envelope field err = %v, want ErrInvalidEnvelope", err)
	}
	if _, err := Verify(pub, append(append([]byte(nil), raw...), []byte("{}")...)); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("trailing envelope data err = %v, want ErrInvalidEnvelope", err)
	}
	if _, err := Verify(pub, []byte(`{"schema":1,"algorithm":"ed25519","payload":123,"signature":"x"}`)); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("non-string payload err = %v, want ErrInvalidEnvelope", err)
	}

	// 有效签名但载荷不是规范 JSON → ErrNotCanonical。
	canon, _ := CanonicalPayload(func() *Manifest { m := testManifest(); return &m }())
	nonCanon := bytes.Replace(canon, []byte(`"schema":1`), []byte(`"schema": 1`), 1)
	if _, err := Verify(pub, signedEnvelopeRaw(t, priv, string(nonCanon))); !errors.Is(err, ErrNotCanonical) {
		t.Errorf("non-canonical signed payload err = %v, want ErrNotCanonical", err)
	}
	// 有效签名但载荷语义非法（规范形式）→ ErrInvalidPayload（schema 同时匹配 ErrUnsupportedSchema）。
	badSchemaManifest := testManifest()
	badSchemaManifest.Schema = 2
	badCanon, err := CanonicalizeJSON(mustJSON(t, badSchemaManifest))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(pub, signedEnvelopeRaw(t, priv, string(badCanon))); !errors.Is(err, ErrInvalidPayload) || !errors.Is(err, ErrUnsupportedSchema) {
		t.Errorf("signed schema=2 payload err = %v, want ErrInvalidPayload+ErrUnsupportedSchema", err)
	}
	sizeZero := testManifest()
	sizeZero.Extensions[0].Size = 0
	sizeZeroCanon, _ := CanonicalizeJSON(mustJSON(t, sizeZero))
	if _, err := Verify(pub, signedEnvelopeRaw(t, priv, string(sizeZeroCanon))); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("signed invalid extension payload err = %v, want ErrInvalidPayload", err)
	}
	// 规范但含未知字段的载荷：在 extensions 前插入字典序最小的未知键。
	unknownField := strings.Replace(string(canon), `{"extensions":`, `{"aaa_unsigned":"x","extensions":`, 1)
	if recanon, err := CanonicalizeJSON([]byte(unknownField)); err != nil || string(recanon) != unknownField {
		t.Fatalf("test setup unknown-field payload not canonical: %v", err)
	}
	if _, err := Verify(pub, signedEnvelopeRaw(t, priv, unknownField)); !errors.Is(err, ErrInvalidPayload) {
		t.Errorf("signed unknown payload field err = %v, want ErrInvalidPayload", err)
	}
	// 浮点/尾随数据载荷即使签名有效也被拒绝。
	for _, payload := range []string{`{"schema":1.5}`, `{"schema":1} {}`, `{"schema":1} x`} {
		if _, err := Verify(pub, signedEnvelopeRaw(t, priv, payload)); !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("signed malformed payload %q err = %v, want ErrInvalidPayload", payload, err)
		}
	}
	// 把旧签名的 payload 替换成另一份规范 payload（合法 JSON）→ 验签失败。
	other := testManifest()
	other.GeneratedAt = 1900000000
	otherRaw := signedTestManifest(t, other)
	otherEnv := envelopeFromRaw(t, otherRaw)
	swapped := env
	swapped.Payload = otherEnv.Payload
	if _, err := Verify(pub, marshalEnvelope(t, swapped)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("swapped payload err = %v, want ErrInvalidSignature", err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSigningSeedAndPublicKeyParsing(t *testing.T) {
	seedB64 := base64.StdEncoding.EncodeToString(testSeed())
	priv, err := ParseSigningSeedBase64(seedB64)
	if err != nil {
		t.Fatalf("ParseSigningSeedBase64(seed): %v", err)
	}
	if !bytes.Equal(priv, testPrivateKey()) || !bytes.Equal(priv.Public().(ed25519.PublicKey), testPublicKey()) {
		t.Fatal("parsed seed-derived key mismatch")
	}
	// 允许首尾空白/换行（GitHub secret 常见）。
	if _, err := ParseSigningSeedBase64(" \n" + seedB64 + "\r\n"); err != nil {
		t.Errorf("whitespace around secret should be accepted: %v", err)
	}
	// 64 字节 Ed25519 私钥（seed||public）也可解析。
	priv64, err := ParseSigningSeedBase64(base64.StdEncoding.EncodeToString(testPrivateKey()))
	if err != nil || !bytes.Equal(priv64, testPrivateKey()) {
		t.Errorf("64-byte private key parse: %v", err)
	}
	// 无 padding 的 raw base64 也接受。
	if _, err := ParseSigningSeedBase64(base64.RawStdEncoding.EncodeToString(testSeed())); err != nil {
		t.Errorf("raw std base64 seed rejected: %v", err)
	}
	for name, s := range map[string]string{
		"empty":       "",
		"whitespace":  "   \n",
		"not_base64":  "!!!not base64!!!",
		"short_key":   base64.StdEncoding.EncodeToString(make([]byte, 31)),
		"long_key":    base64.StdEncoding.EncodeToString(make([]byte, 33)),
		"wrong_64":    base64.StdEncoding.EncodeToString(make([]byte, 64)),
		"hex_not_b64": strings.Repeat("ab", 32),
	} {
		if _, err := ParseSigningSeedBase64(s); !errors.Is(err, ErrInvalidSigningKey) {
			t.Errorf("signing key %s: err = %v, want ErrInvalidSigningKey", name, err)
		}
	}
	// 由解析出的 key 签名可被对应公钥验证。
	canon, _ := CanonicalPayload(func() *Manifest { m := testManifest(); return &m }())
	sigHex, err := SignPayload(priv, canon)
	if err != nil || len(sigHex) != 128 {
		t.Fatalf("SignPayload(parsed key): len=%d err=%v", len(sigHex), err)
	}

	pubHex := hex.EncodeToString(testPublicKey())
	if pub, err := ParsePublicKeyHex(pubHex); err != nil || !bytes.Equal(pub, testPublicKey()) {
		t.Fatalf("ParsePublicKeyHex: %v", err)
	}
	if pub, err := ParsePublicKeyHex(strings.ToUpper(pubHex)); err != nil || !bytes.Equal(pub, testPublicKey()) {
		t.Errorf("uppercase public key hex should decode: %v", err)
	}
	for name, s := range map[string]string{
		"empty":    "",
		"short":    pubHex[:63],
		"long":     pubHex + "0",
		"nonhex":   strings.Repeat("zz", 32),
		"all_zero": strings.Repeat("0", 64),
	} {
		if _, err := ParsePublicKeyHex(s); !errors.Is(err, ErrInvalidPublicKey) {
			t.Errorf("public key %s: err = %v, want ErrInvalidPublicKey", name, err)
		}
	}
}

func TestOfficialPublicKeyConfiguration(t *testing.T) {
	if OfficialPublicKeyHex == "" {
		if _, err := OfficialPublicKey(); !errors.Is(err, ErrNoOfficialKey) {
			t.Fatalf("unconfigured official key err = %v, want ErrNoOfficialKey", err)
		}
		raw := signedTestManifest(t, testManifest())
		if _, err := VerifyOfficial(raw); !errors.Is(err, ErrNoOfficialKey) {
			t.Fatalf("VerifyOfficial with unconfigured key err = %v, want ErrNoOfficialKey", err)
		}
		return
	}
	if len(OfficialPublicKeyHex) != 64 || strings.ToLower(OfficialPublicKeyHex) != OfficialPublicKeyHex {
		t.Fatalf("OfficialPublicKeyHex must be 64 lowercase hex characters")
	}
	pub, err := OfficialPublicKey()
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("OfficialPublicKey: %v", err)
	}
	// 自签测试清单不是官方私钥签署的 → 官方公钥必须拒绝。
	raw := signedTestManifest(t, testManifest())
	if _, err := VerifyOfficial(raw); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("VerifyOfficial on test-signed manifest err = %v, want ErrInvalidSignature", err)
	}
	if _, err := VerifyOfficial([]byte("not json")); !errors.Is(err, ErrInvalidEnvelope) {
		t.Errorf("VerifyOfficial on garbage err = %v, want ErrInvalidEnvelope", err)
	}
}

func TestCompatibilityAndPackageHash(t *testing.T) {
	e := testExtension()
	if err := e.CompatibleWith("0.2.5", "0.2.5"); err != nil {
		t.Fatalf("0.2.5/0.2.5 should be compatible: %v", err)
	}
	if err := e.CompatibleWith("0.2.6", "1.0.0"); err != nil {
		t.Errorf("newer client/server should be compatible: %v", err)
	}
	if err := e.CompatibleWith("0.2.4", "0.2.5"); !errors.Is(err, ErrIncompatibleClient) {
		t.Errorf("old client err = %v, want ErrIncompatibleClient", err)
	}
	if err := e.CompatibleWith("0.2.5", "0.2.4"); !errors.Is(err, ErrIncompatibleServer) {
		t.Errorf("old server err = %v, want ErrIncompatibleServer", err)
	}
	// 客户端不满足优先报告客户端；两者都不满足时仍报客户端。
	if err := e.CompatibleWith("0.2.4", "0.2.4"); !errors.Is(err, ErrIncompatibleClient) {
		t.Errorf("both old err = %v, want ErrIncompatibleClient", err)
	}
	for _, pair := range [][2]string{{"bad", "0.2.5"}, {"0.2.5", "bad"}, {"", "0.2.5"}} {
		if err := e.CompatibleWith(pair[0], pair[1]); !errors.Is(err, ErrInvalidSemver) {
			t.Errorf("CompatibleWith(%q,%q) err = %v, want ErrInvalidSemver", pair[0], pair[1], err)
		}
	}
	badEntry := e
	badEntry.MinClientVersion = "x"
	if err := badEntry.CompatibleWith("0.2.5", "0.2.5"); !errors.Is(err, ErrInvalidSemver) {
		t.Errorf("invalid min client err = %v", err)
	}
	badEntry2 := e
	badEntry2.MinServerVersion = "x"
	if err := badEntry2.CompatibleWith("0.2.5", "0.2.5"); !errors.Is(err, ErrInvalidSemver) {
		t.Errorf("invalid min server err = %v", err)
	}

	data := []byte("synthetic zip payload bytes")
	sum := sha256.Sum256(data)
	entry := e
	entry.Size = int64(len(data))
	entry.SHA256 = hex.EncodeToString(sum[:])
	if err := entry.VerifyPackage(data); err != nil {
		t.Fatalf("VerifyPackage(valid): %v", err)
	}
	if err := entry.VerifyPackage(append(data, 'x')); !errors.Is(err, ErrPackageSizeMismatch) {
		t.Errorf("size mismatch err = %v, want ErrPackageSizeMismatch", err)
	}
	tampered := append([]byte(nil), data...)
	tampered[0] ^= 0xff
	if err := entry.VerifyPackage(tampered); !errors.Is(err, ErrPackageHashMismatch) {
		t.Errorf("hash mismatch err = %v, want ErrPackageHashMismatch", err)
	}
	wrongHash := entry
	wrongHash.SHA256 = strings.Repeat("cd", 32)
	if err := wrongHash.VerifyPackage(data); !errors.Is(err, ErrPackageHashMismatch) {
		t.Errorf("wrong manifest hash err = %v, want ErrPackageHashMismatch", err)
	}
}

func TestOfficialConstantsAndURL(t *testing.T) {
	if OfficialManifestURL != "https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json" {
		t.Fatalf("OfficialManifestURL changed: %s", OfficialManifestURL)
	}
	if OfficialRepo != "PaperOfDove/GameLink" {
		t.Fatalf("OfficialRepo changed: %s", OfficialRepo)
	}
	if got, want := DownloadURLFor(VLANReleaseTag, VLANAssetName), "https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip"; got != want {
		t.Fatalf("DownloadURLFor = %q, want %q", got, want)
	}
	if ExtensionIDVirtualLAN != "virtual-lan" || ExtensionVersionVirtualLAN != "1.0.0" || VLANReleaseTag != "ext-vlan-v1.0.0" ||
		VLANAssetName != "gamelink-ext-virtual-lan-1.0.0.zip" || VLANHelperExecutable != "gamelink-vlan-helper.exe" ||
		VLANServiceName != "GameLinkVlanHelper" || VLANWintunDLL != "wintun.dll" {
		t.Fatal("official v1 virtual-lan constants changed")
	}
	if SignatureDomain != "gamelink/ext-manifest/v1\n" || EnvelopeSchema != 1 || PayloadSchema != 1 || AlgorithmEd25519 != "ed25519" {
		t.Fatal("official manifest signing constants changed")
	}
}
