package extmanifest

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestOfficialManifestFile 验证仓库内官方清单 extensions/manifest.json：
//   - 必须能用内嵌生产公钥（OfficialPublicKeyHex）通过 VerifyOfficial（生产公私钥配对自洽）；
//   - 信封严格只有 schema/algorithm/payload/signature 四个字段，签名/载荷与 VerifiedManifest 一致；
//   - virtual-lan 1.0.0 条目符合 docs/extensions.md 固定契约（tag/asset/download_url/最低版本/平台/摘要格式）；
//   - 若设置环境变量 GAMELINK_TEST_EXT_ZIP 指向本地构建的扩展 zip，则同时验证其大小/SHA-256/zip 结构/extension.json
//     与该清单条目一致（仓库不提交 zip，CI 中默认跳过；本地发布演练/QA 可设置）。
func TestOfficialManifestFile(t *testing.T) {
	if OfficialPublicKeyHex == "" {
		t.Fatal("OfficialPublicKeyHex must be configured with the production public key")
	}
	manifestPath := filepath.Join("..", "..", "extensions", "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read official manifest %s: %v", manifestPath, err)
	}
	verified, err := VerifyOfficial(raw)
	if err != nil {
		t.Fatalf("official manifest failed VerifyOfficial (embedded production public key): %v", err)
	}
	m := verified.Manifest
	if m.Schema != PayloadSchema || m.GeneratedAt <= 0 {
		t.Fatalf("manifest header invalid: schema=%d generated_at=%d", m.Schema, m.GeneratedAt)
	}
	entry, ok := verified.Extension(ExtensionIDVirtualLAN)
	if !ok {
		t.Fatal("official manifest missing virtual-lan extension")
	}
	if entry.ID != ExtensionIDVirtualLAN || entry.Version != ExtensionVersionVirtualLAN ||
		entry.ReleaseTag != VLANReleaseTag || entry.AssetName != VLANAssetName {
		t.Fatalf("virtual-lan identity fields mismatch: %+v", entry)
	}
	if entry.DownloadURL != DownloadURLFor(VLANReleaseTag, VLANAssetName) {
		t.Fatalf("download_url mismatch: %q", entry.DownloadURL)
	}
	if entry.MinClientVersion != "0.2.5" || entry.MinServerVersion != "0.2.5" {
		t.Fatalf("min versions mismatch: client=%q server=%q", entry.MinClientVersion, entry.MinServerVersion)
	}
	if len(entry.Platforms) != 1 || entry.Platforms[0] != PlatformWindows {
		t.Fatalf("platforms mismatch: %v", entry.Platforms)
	}
	if entry.Size <= 0 || len(entry.SHA256) != 64 {
		t.Fatalf("size/sha256 invalid: size=%d sha256=%q", entry.Size, entry.SHA256)
	}
	// 信封严格四字段，签名/载荷与 Verify 结果一致，且不存在任何未签名但影响行为的字段。
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("envelope JSON: %v", err)
	}
	if len(fields) != 4 {
		t.Fatalf("envelope must contain exactly schema, algorithm, payload, signature; got %d fields: %v", len(fields), fields)
	}
	for _, k := range []string{"schema", "algorithm", "payload", "signature"} {
		if _, ok := fields[k]; !ok {
			t.Fatalf("envelope missing %q", k)
		}
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("envelope decode: %v", err)
	}
	if env.Schema != EnvelopeSchema || env.Algorithm != AlgorithmEd25519 || env.Payload != string(verified.Payload) {
		t.Fatalf("envelope constants/payload mismatch")
	}
	if env.Signature != hex.EncodeToString(verified.Signature) {
		t.Fatalf("envelope signature does not match verified signature bytes")
	}
	// structural JSON schemas are present and syntactically valid.
	for _, name := range []string{"manifest.schema.json", "payload.schema.json", "package-metadata.schema.json"} {
		schemaRaw, rerr := os.ReadFile(filepath.Join("..", "..", "extensions", "schema", name))
		if rerr != nil {
			t.Fatalf("read schema %s: %v", name, rerr)
		}
		var schemaObj map[string]any
		if err := json.Unmarshal(schemaRaw, &schemaObj); err != nil {
			t.Fatalf("schema %s is not valid JSON: %v", name, err)
		}
		if schemaObj["$schema"] == nil || schemaObj["type"] != "object" {
			t.Fatalf("schema %s missing $schema/type", name)
		}
	}
	// 可选：用本地构建的 zip 验证官方清单的 size/sha256/结构/extension.json 一致性。
	if zipPath := os.Getenv("GAMELINK_TEST_EXT_ZIP"); zipPath != "" {
		zipData, rerr := os.ReadFile(zipPath)
		if rerr != nil {
			t.Fatalf("read GAMELINK_TEST_EXT_ZIP %s: %v", zipPath, rerr)
		}
		meta, err := VerifyVLANPackage(zipData, entry)
		if err != nil {
			t.Fatalf("official zip %s does not match signed manifest entry: %v", zipPath, err)
		}
		if meta.ID != ExtensionIDVirtualLAN || meta.Version != ExtensionVersionVirtualLAN {
			t.Fatalf("zip metadata mismatch: %+v", meta)
		}
	}
}
