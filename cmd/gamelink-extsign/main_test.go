package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/extmanifest"
)

// 测试全部使用合成固定种子/合成 zip，不含任何生产密钥。
func testSeed() []byte { return bytes.Repeat([]byte{0x5a}, 32) }

func testPrivateKey() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(testSeed()) }

func testPublicHex() string {
	return hex.EncodeToString(testPrivateKey().Public().(ed25519.PublicKey))
}

func otherPublicHex() string {
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x3c}, 32))
	return hex.EncodeToString(priv.Public().(ed25519.PublicKey))
}

func noEnv(string) string { return "" }

func envWith(name, value string) func(string) string {
	return func(k string) string {
		if k == name {
			return value
		}
		return ""
	}
}

func writeKeyFile(t *testing.T, path string) (string, string) {
	t.Helper()
	b64 := base64.StdEncoding.EncodeToString(testSeed())
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b64+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, b64
}

// buildValidVLANZip 构造符合 docs/extensions.md §9 的合成扩展包（仅测试用）。
func buildValidVLANZip(t *testing.T) []byte {
	t.Helper()
	meta := extmanifest.PackageMetadata{
		Schema:           extmanifest.PackageMetadataSchema,
		ID:               extmanifest.ExtensionIDVirtualLAN,
		Version:          extmanifest.ExtensionVersionVirtualLAN,
		Name:             "虚拟局域网",
		Description:      "通过 Game Link 组起 IPv4 虚拟局域网",
		Platforms:        []string{extmanifest.PlatformWindows},
		MinClientVersion: "0.2.5",
		MinServerVersion: "0.2.5",
		HelperExecutable: extmanifest.VLANHelperExecutable,
		ServiceName:      extmanifest.VLANServiceName,
		WintunDLL:        extmanifest.VLANWintunDLL,
	}
	metaRaw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	entries := []struct {
		name string
		data []byte
	}{
		{"extension.json", metaRaw},
		{extmanifest.VLANHelperExecutable, []byte("synthetic helper exe")},
		{extmanifest.VLANWintunDLL, []byte("synthetic wintun dll")},
		{"LICENSE", []byte("synthetic license")},
		{"THIRD_PARTY_NOTICES.txt", []byte("synthetic notices")},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		fh := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		fh.SetMode(0o644)
		w, err := zw.CreateHeader(fh)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func runCLI(t *testing.T, args []string, getenv func(string) string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, getenv, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestKeygenAndUsage(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "keys", "test-key.b64")
	code, out, errOut := runCLI(t, []string{"keygen", "-private-out", keyPath}, noEnv)
	if code != 0 {
		t.Fatalf("keygen exit=%d stderr=%s", code, errOut)
	}
	var pubHex string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(line, "public_key_hex: ") {
			pubHex = strings.TrimPrefix(line, "public_key_hex: ")
		}
	}
	if len(pubHex) != 64 {
		t.Fatalf("keygen did not print a 64-hex public key: %q", out)
	}
	pub, err := extmanifest.ParsePublicKeyHex(pubHex)
	if err != nil {
		t.Fatalf("printed public key invalid: %v", err)
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := extmanifest.ParseSigningSeedBase64(string(raw))
	if err != nil {
		t.Fatalf("generated private key file invalid: %v", err)
	}
	if !bytes.Equal(priv.Public().(ed25519.PublicKey), pub) {
		t.Fatal("printed public key does not match generated private key")
	}
	// 输出绝不含私钥 base64 文本。
	secretText := strings.TrimSpace(string(raw))
	if strings.Contains(out, secretText) || strings.Contains(errOut, secretText) {
		t.Fatal("keygen output leaked private key material")
	}
	// 默认拒绝覆盖；-force 覆盖生成新密钥。
	code, _, errOut = runCLI(t, []string{"keygen", "-private-out", keyPath}, noEnv)
	if code == 0 || !strings.Contains(errOut, "already exists") {
		t.Fatalf("keygen overwrite without -force: exit=%d stderr=%s", code, errOut)
	}
	before := append([]byte(nil), raw...)
	code, out2, errOut := runCLI(t, []string{"keygen", "-private-out", keyPath, "-force", "-json"}, noEnv)
	if code != 0 {
		t.Fatalf("keygen -force exit=%d stderr=%s", code, errOut)
	}
	var res keygenResult
	if err := json.Unmarshal([]byte(out2), &res); err != nil || len(res.PublicKeyHex) != 64 || res.PrivateKeyFile != keyPath {
		t.Fatalf("keygen -json result: %+v err=%v", res, err)
	}
	after, _ := os.ReadFile(keyPath)
	if bytes.Equal(before, after) {
		t.Fatal("keygen -force should regenerate key material")
	}
	if strings.Contains(out2, strings.TrimSpace(string(after))) {
		t.Fatal("keygen -json leaked private key material")
	}
	// 用法错误。
	if code, _, errOut := runCLI(t, []string{"keygen"}, noEnv); code != 2 || !strings.Contains(errOut, "-private-out") {
		t.Errorf("keygen missing -private-out: exit=%d stderr=%s", code, errOut)
	}
	if code, _, _ := runCLI(t, []string{"bogus"}, noEnv); code != 2 {
		t.Errorf("unknown command exit=%d, want 2", code)
	}
	if code, out, _ := runCLI(t, []string{"help"}, noEnv); code != 0 || !strings.Contains(out, "gamelink-extsign") {
		t.Errorf("help exit=%d", code)
	}
}

func TestSignCreateVerifyUpdate(t *testing.T) {
	dir := t.TempDir()
	keyPath, seedB64 := writeKeyFile(t, filepath.Join(dir, "keys", "test-key.b64"))
	zipBytes := buildValidVLANZip(t)
	zipPath := filepath.Join(dir, "gamelink-ext-virtual-lan-1.0.0.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "extensions", "manifest.json")

	// 1) 首次创建（-in 不存在 + -create），私钥从文件读取。
	args := []string{
		"sign", "-in", manifestPath, "-out", manifestPath, "-create", "-key-file", keyPath,
		"-id", "virtual-lan", "-version", "1.0.0", "-release-tag", "ext-vlan-v1.0.0",
		"-asset-name", "gamelink-ext-virtual-lan-1.0.0.zip", "-min-client-version", "0.2.5",
		"-min-server-version", "0.2.5", "-platforms", "windows", "-asset", zipPath,
		"-generated-at", "1800000000", "-json",
	}
	code, out, errOut := runCLI(t, args, noEnv)
	if code != 0 {
		t.Fatalf("sign create exit=%d stderr=%s", code, errOut)
	}
	if strings.Contains(out, seedB64) || strings.Contains(errOut, seedB64) {
		t.Fatal("sign output leaked private key material")
	}
	var sr signResult
	if err := json.Unmarshal([]byte(out), &sr); err != nil {
		t.Fatalf("sign JSON output invalid: %v\n%s", err, out)
	}
	sum := sha256.Sum256(zipBytes)
	wantSHA := hex.EncodeToString(sum[:])
	wantURL := "https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip"
	if !sr.AssetVerified || sr.Version != "1.0.0" || sr.Size != int64(len(zipBytes)) || sr.SHA256 != wantSHA ||
		sr.DownloadURL != wantURL || sr.ReleaseTag != "ext-vlan-v1.0.0" || sr.AssetName != "gamelink-ext-virtual-lan-1.0.0.zip" ||
		sr.GeneratedAt != 1800000000 || sr.ExtensionID != "virtual-lan" {
		t.Fatalf("sign result mismatch: %+v", sr)
	}
	if !strings.HasPrefix(sr.KeySource, "file:") {
		t.Fatalf("key source = %q", sr.KeySource)
	}
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := extmanifest.Verify(testPrivateKey().Public().(ed25519.PublicKey), rawManifest)
	if err != nil {
		t.Fatalf("signed manifest does not verify with test key: %v", err)
	}
	entry, ok := verified.Extension("virtual-lan")
	if !ok || entry.Size != int64(len(zipBytes)) || entry.SHA256 != wantSHA || entry.DownloadURL != wantURL {
		t.Fatalf("verified entry mismatch: %+v", entry)
	}
	if verified.Manifest.GeneratedAt != 1800000000 {
		t.Fatalf("generated_at = %d", verified.Manifest.GeneratedAt)
	}
	// 用错误公钥验签失败。
	if _, err := extmanifest.Verify(ed25519.PublicKey(bytes.Repeat([]byte{0x11}, 32)), rawManifest); err == nil {
		t.Fatal("manifest verified with wrong public key")
	}

	// 2) verify 命令（-pubkey-hex 测试公钥 + -asset）。
	code, out, errOut = runCLI(t, []string{"verify", "-in", manifestPath, "-pubkey-hex", testPublicHex(), "-asset", zipPath, "-json"}, noEnv)
	if code != 0 {
		t.Fatalf("verify exit=%d stderr=%s", code, errOut)
	}
	var vr verifyResult
	if err := json.Unmarshal([]byte(out), &vr); err != nil {
		t.Fatalf("verify JSON invalid: %v\n%s", err, out)
	}
	if !vr.ManifestOK || !vr.AssetVerified || !vr.PackageLayoutChecked || vr.Size != int64(len(zipBytes)) || vr.SHA256 != wantSHA ||
		vr.MinClientVersion != "0.2.5" || vr.MinServerVersion != "0.2.5" || vr.ExtensionID != "virtual-lan" {
		t.Fatalf("verify result mismatch: %+v", vr)
	}
	code, out, _ = runCLI(t, []string{"verify", "-in", manifestPath, "-pubkey-hex", testPublicHex(), "-asset", zipPath}, noEnv)
	if code != 0 || !strings.Contains(out, "manifest_ok: true") || !strings.Contains(out, "asset_verified: true") || !strings.Contains(out, "package_layout_checked: true") {
		t.Fatalf("verify text output exit=%d out=%s", code, out)
	}
	// 未指定 -pubkey-hex 时使用内嵌官方公钥（生产公钥与测试密钥不同）→ 必须失败。
	if code, _, errOut := runCLI(t, []string{"verify", "-in", manifestPath}, noEnv); code == 0 {
		t.Fatal("test-signed manifest must not verify with embedded official production key")
	} else if !strings.Contains(errOut, "signature") && !strings.Contains(errOut, "official public key") {
		t.Fatalf("unexpected verify failure message: %s", errOut)
	}
	// 错误公钥 -pubkey-hex → 失败。
	if code, _, _ := runCLI(t, []string{"verify", "-in", manifestPath, "-pubkey-hex", otherPublicHex()}, noEnv); code == 0 {
		t.Fatal("verify with wrong -pubkey-hex must fail")
	}
	// 篡改资产同长度 → 哈希不符必须失败。
	tamperedZip := append([]byte(nil), zipBytes...)
	tamperedZip[len(tamperedZip)/2] ^= 0xff
	tamperedPath := filepath.Join(dir, "tampered.zip")
	if err := os.WriteFile(tamperedPath, tamperedZip, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, []string{"verify", "-in", manifestPath, "-pubkey-hex", testPublicHex(), "-asset", tamperedPath}, noEnv); code == 0 || !strings.Contains(errOut, "SHA-256") {
		t.Fatalf("verify tampered asset should fail on hash: exit=%d stderr=%s", code, errOut)
	}
	if code, _, _ := runCLI(t, []string{"verify", "-in", manifestPath, "-pubkey-hex", testPublicHex(), "-asset", zipPath, "-id", "missing"}, noEnv); code == 0 {
		t.Fatal("verify missing extension id must fail")
	}

	// 3) 基于已有已签名信封重签（通过环境变量提供私钥；刷新 generated_at、更新文案，保持 size/sha）。
	manifest2 := filepath.Join(dir, "extensions", "manifest-updated.json")
	env := envWith("EXT_VLAN_SIGNING_KEY", seedB64)
	code, out, errOut = runCLI(t, []string{"sign", "-in", manifestPath, "-out", manifest2, "-asset", zipPath, "-description", "更新后的简介", "-generated-at", "1800000100", "-json"}, env)
	if code != 0 {
		t.Fatalf("re-sign exit=%d stderr=%s", code, errOut)
	}
	if strings.Contains(out, seedB64) || strings.Contains(errOut, seedB64) {
		t.Fatal("re-sign output leaked private key material")
	}
	var sr2 signResult
	if err := json.Unmarshal([]byte(out), &sr2); err != nil {
		t.Fatal(err)
	}
	if sr2.KeySource != "env:EXT_VLAN_SIGNING_KEY" || sr2.GeneratedAt != 1800000100 || sr2.SHA256 != wantSHA {
		t.Fatalf("re-sign result mismatch: %+v", sr2)
	}
	raw2, _ := os.ReadFile(manifest2)
	verified2, err := extmanifest.Verify(testPrivateKey().Public().(ed25519.PublicKey), raw2)
	if err != nil {
		t.Fatalf("re-signed manifest verify: %v", err)
	}
	e2, _ := verified2.Extension("virtual-lan")
	if e2.Description != "更新后的简介" || e2.Name != "虚拟局域网" || e2.Size != int64(len(zipBytes)) || e2.SHA256 != wantSHA {
		t.Fatalf("re-signed entry mismatch: %+v", e2)
	}
	// 不带 -generated-at 重签信封时刷新为当前时间（非 1800000100）。
	manifest3 := filepath.Join(dir, "extensions", "manifest-updated2.json")
	code, out, errOut = runCLI(t, []string{"sign", "-in", manifest2, "-out", manifest3, "-key-file", keyPath, "-json"}, noEnv)
	if code != 0 {
		t.Fatalf("re-sign refresh exit=%d stderr=%s", code, errOut)
	}
	var sr3 signResult
	if err := json.Unmarshal([]byte(out), &sr3); err != nil {
		t.Fatal(err)
	}
	if sr3.GeneratedAt == 1800000100 || sr3.GeneratedAt <= 0 {
		t.Fatalf("re-sign should refresh generated_at, got %d", sr3.GeneratedAt)
	}

	// 4) 缺少 secret 环境变量 → 失败且不写输出，不回显任何密钥。
	noOut := filepath.Join(dir, "extensions", "never.json")
	code, out, errOut = runCLI(t, []string{"sign", "-in", manifestPath, "-out", noOut}, envWith("EXT_VLAN_SIGNING_KEY", ""))
	if code != 1 || !strings.Contains(errOut, "EXT_VLAN_SIGNING_KEY") {
		t.Fatalf("missing secret exit=%d stderr=%s", code, errOut)
	}
	if _, err := os.Stat(noOut); !os.IsNotExist(err) {
		t.Fatal("missing secret must not write output")
	}
	// 非法 base64 secret → 失败，错误不包含 secret 原文。
	badSecret := "!!!not-a-key!!!"
	code, out, errOut = runCLI(t, []string{"sign", "-in", manifestPath, "-out", noOut}, envWith("EXT_VLAN_SIGNING_KEY", badSecret))
	if code != 1 || strings.Contains(out+errOut, badSecret) {
		t.Fatalf("bad secret exit=%d out=%s err=%s", code, out, errOut)
	}

	// 5) 错误密钥重签已有信封 → 失败（现有签名不能用该密钥验证）。
	otherKeyPath, _ := writeKeyFile(t, filepath.Join(dir, "keys", "other.b64"))
	// 用另一固定种子覆盖 other key 文件。
	otherSeed := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x3c}, 32)) + "\n"
	if err := os.WriteFile(otherKeyPath, []byte(otherSeed), 0o600); err != nil {
		t.Fatal(err)
	}
	wrongOut := filepath.Join(dir, "extensions", "wrong-key.json")
	code, _, errOut = runCLI(t, []string{"sign", "-in", manifestPath, "-out", wrongOut, "-key-file", otherKeyPath, "-asset", zipPath}, noEnv)
	if code != 1 || !strings.Contains(errOut, "failed verification") {
		t.Fatalf("wrong key re-sign exit=%d stderr=%s", code, errOut)
	}
	if _, err := os.Stat(wrongOut); !os.IsNotExist(err) {
		t.Fatal("wrong key re-sign must not write output")
	}

	// 6) 篡改已签名信封 → verify 与重签均拒绝。
	var envObj extmanifest.Envelope
	if err := json.Unmarshal(rawManifest, &envObj); err != nil {
		t.Fatal(err)
	}
	flip := byte('0')
	if envObj.Signature[0] == '0' {
		flip = '1'
	}
	envObj.Signature = string(flip) + envObj.Signature[1:]
	tamperedManifestRaw, _ := json.Marshal(envObj)
	tamperedManifestPath := filepath.Join(dir, "extensions", "tampered-manifest.json")
	if err := os.WriteFile(tamperedManifestPath, tamperedManifestRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, []string{"verify", "-in", tamperedManifestPath, "-pubkey-hex", testPublicHex()}, noEnv); code == 0 || !strings.Contains(errOut, "signature") {
		t.Fatalf("verify tampered manifest: exit=%d stderr=%s", code, errOut)
	}
	tamperedOut := filepath.Join(dir, "extensions", "from-tampered.json")
	if code, _, _ := runCLI(t, []string{"sign", "-in", tamperedManifestPath, "-out", tamperedOut, "-key-file", keyPath}, noEnv); code != 1 {
		t.Fatalf("sign from tampered manifest should fail, exit=%d", code)
	}
	if _, err := os.Stat(tamperedOut); !os.IsNotExist(err) {
		t.Fatal("sign from tampered manifest must not write output")
	}

	// 7) 纯 payload JSON 输入：保留其 generated_at，签名输出可验证。
	plain := extmanifest.Manifest{
		Schema: extmanifest.PayloadSchema, GeneratedAt: 1800000200,
		Extensions: []extmanifest.Extension{entry},
	}
	plainRaw, _ := json.Marshal(plain)
	plainPath := filepath.Join(dir, "extensions", "payload.json")
	if err := os.WriteFile(plainPath, plainRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	plainSigned := filepath.Join(dir, "extensions", "payload-signed.json")
	code, out, errOut = runCLI(t, []string{"sign", "-in", plainPath, "-out", plainSigned, "-key-file", keyPath, "-asset", zipPath, "-json"}, noEnv)
	if code != 0 {
		t.Fatalf("sign plain payload exit=%d stderr=%s", code, errOut)
	}
	var sr4 signResult
	if err := json.Unmarshal([]byte(out), &sr4); err != nil {
		t.Fatal(err)
	}
	plainVerified, err := extmanifest.Verify(testPrivateKey().Public().(ed25519.PublicKey), mustReadFile(t, plainSigned))
	if err != nil || plainVerified.Manifest.GeneratedAt != 1800000200 || sr4.GeneratedAt != 1800000200 {
		t.Fatalf("plain payload roundtrip: gen=%d sr=%d err=%v", plainVerified.Manifest.GeneratedAt, sr4.GeneratedAt, err)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSignAndVerifyErrorPaths(t *testing.T) {
	dir := t.TempDir()
	keyPath, _ := writeKeyFile(t, filepath.Join(dir, "test-key.b64"))
	out := filepath.Join(dir, "out.json")
	// 用法错误。
	if code, _, _ := runCLI(t, []string{"sign", "-in", filepath.Join(dir, "missing.json")}, noEnv); code != 2 {
		t.Errorf("sign missing -out exit=%d, want 2", code)
	}
	if code, _, _ := runCLI(t, []string{"sign", "-out", out, "-key-file", keyPath}, noEnv); code != 2 {
		t.Errorf("sign missing -in without -create exit=%d, want 2", code)
	}
	if code, _, _ := runCLI(t, []string{"sign", "-out", out, "-key-file", keyPath, "-in", filepath.Join(dir, "missing.json")}, noEnv); code != 1 {
		t.Errorf("sign missing -in file without -create exit=%d, want 1", code)
	}
	if code, _, _ := runCLI(t, []string{"verify"}, noEnv); code != 2 {
		t.Errorf("verify missing -in exit=%d, want 2", code)
	}

	zipBytes := buildValidVLANZip(t)
	zipPath := filepath.Join(dir, "valid.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	baseArgs := func() []string {
		return []string{
			"sign", "-out", out, "-create", "-key-file", keyPath, "-id", "virtual-lan",
			"-version", "1.0.0", "-release-tag", "ext-vlan-v1.0.0",
			"-asset-name", "gamelink-ext-virtual-lan-1.0.0.zip", "-min-client-version", "0.2.5",
			"-min-server-version", "0.2.5", "-platforms", "windows", "-generated-at", "1800000000",
		}
	}
	// 非法版本 → 失败、无输出。
	args := append(baseArgs(), "-asset", zipPath, "-version", "1.0")
	if code, _, errOut := runCLI(t, args, noEnv); code != 1 || !strings.Contains(errOut, "semantic version") {
		t.Errorf("bad version exit=%d stderr=%s", code, errOut)
	}
	// 非 zip 资产 → 包结构校验失败、无输出。
	badZip := filepath.Join(dir, "notzip.bin")
	if err := os.WriteFile(badZip, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, append(baseArgs(), "-asset", badZip), noEnv); code != 1 || !strings.Contains(errOut, "package") {
		t.Errorf("invalid asset exit=%d stderr=%s", code, errOut)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("failed sign must not leave output file")
	}
	// 不存在的资产。
	if code, _, _ := runCLI(t, append(baseArgs(), "-asset", filepath.Join(dir, "missing.zip")), noEnv); code != 1 {
		t.Errorf("missing asset exit=%d, want 1", code)
	}
	// 未提供 -create 且输入不存在/无扩展 id。
	payload := extmanifest.Manifest{Schema: extmanifest.PayloadSchema, GeneratedAt: 1800000000, Extensions: []extmanifest.Extension{}}
	payloadRaw, _ := json.Marshal(payload)
	payloadPath := filepath.Join(dir, "empty-payload.json")
	if err := os.WriteFile(payloadPath, payloadRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, []string{"sign", "-in", payloadPath, "-out", out, "-key-file", keyPath, "-asset", zipPath}, noEnv); code != 1 || !strings.Contains(errOut, "not found") {
		t.Errorf("missing extension id without -create exit=%d stderr=%s", code, errOut)
	}
	// verify 不存在的扩展 id / 非法公钥 / 非法清单。
	if code, _, _ := runCLI(t, []string{"sign", "-in", payloadPath, "-out", out, "-create", "-key-file", keyPath, "-asset", zipPath,
		"-version", "1.0.0", "-release-tag", "ext-vlan-v1.0.0", "-asset-name", "gamelink-ext-virtual-lan-1.0.0.zip",
		"-min-client-version", "0.2.5", "-min-server-version", "0.2.5", "-generated-at", "1800000000"}, noEnv); code != 0 {
		t.Fatalf("create from empty payload exit=%d", code)
	}
	if code, _, _ := runCLI(t, []string{"verify", "-in", out, "-pubkey-hex", "zz"}, noEnv); code != 1 {
		t.Error("verify invalid pubkey should exit 1")
	}
	if code, _, _ := runCLI(t, []string{"verify", "-in", filepath.Join(dir, "missing.json")}, noEnv); code != 1 {
		t.Error("verify missing manifest should exit 1")
	}
	badManifest := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badManifest, []byte(`{"schema":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(t, []string{"verify", "-in", badManifest, "-pubkey-hex", testPublicHex()}, noEnv); code != 1 {
		t.Error("verify malformed manifest should exit 1")
	}
}
