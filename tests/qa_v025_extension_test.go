package tests

// v0.2.5 官方扩展发布物独立 QA：
//   - 仓库内 extensions/manifest.json 用内嵌生产公钥验签、字段/URL 白名单与签名域；
//   - 篡改 payload、篡改 signature、额外未签名字段、错误公钥/合成密钥签名均必须拒绝；
//   - 本地候选 zip（dist/extensions/...，可用 GAMELINK_TEST_EXT_ZIP 覆盖）与签名清单 size/SHA-256/
//     extension.json/白名单结构一致；同长度翻转字节、截断、错误大小/摘要、缺必选文件、路径穿越、
//     多余文件、重复条目、符号链接等恶意包均必须拒绝（验证函数为纯函数，不写入/不执行任何内容）；
//   - 发布流水线静态审计：仅手动触发、build 只读 / release 写权限分离、签名密钥仅经 Secret 环境变量、
//     不打印/不上传私钥、发布后须用内嵌公钥验签再发布独立 Release。
// 真实 GitHub Actions 运行 / 实际 Release 下载由 captain 发布阶段验证，本文件只做离线/本地验证。

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/extmanifest"
)

func qaExtSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func qaExtReadOfficial(t *testing.T) (raw []byte, verified *extmanifest.VerifiedManifest, entry extmanifest.Extension) {
	t.Helper()
	root := qaRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "extensions", "manifest.json"))
	if err != nil {
		t.Fatalf("read official manifest: %v", err)
	}
	verified, err = extmanifest.VerifyOfficial(raw)
	if err != nil {
		t.Fatalf("VerifyOfficial repository manifest: %v", err)
	}
	entry, ok := verified.Extension(extmanifest.ExtensionIDVirtualLAN)
	if !ok {
		t.Fatalf("official manifest missing %s", extmanifest.ExtensionIDVirtualLAN)
	}
	return raw, verified, entry
}

func qaExtEntryForZip(entry extmanifest.Extension, data []byte) extmanifest.Extension {
	e := entry
	e.Platforms = append([]string(nil), entry.Platforms...)
	e.Size = int64(len(data))
	e.SHA256 = qaExtSHA256Hex(data)
	return e
}

type qaExtZipEntry struct {
	name    string
	body    []byte
	symlink bool
}

func qaExtBuildZip(t *testing.T, entries []qaExtZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.symlink {
			h.SetMode(os.ModeSymlink | 0o777)
		} else {
			h.SetMode(0o644)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatalf("zip create %q: %v", e.name, err)
		}
		if _, err := w.Write(e.body); err != nil {
			t.Fatalf("zip write %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func qaExtValidEntries(t *testing.T, meta []byte) []qaExtZipEntry {
	t.Helper()
	return []qaExtZipEntry{
		{name: extmanifest.PackageMetadataFilename, body: meta},
		{name: extmanifest.VLANHelperExecutable, body: []byte("MZ-qa-synthetic-helper-not-executable")},
		{name: extmanifest.VLANWintunDLL, body: []byte("MZ-qa-synthetic-wintun-not-executable")},
		{name: "LICENSE", body: []byte("qa synthetic license")},
		{name: "THIRD_PARTY_NOTICES.txt", body: []byte("qa synthetic notices")},
	}
}

// TestQA11_OfficialManifestProductionSignatureAndTamperRejection 独立验证生产公钥信任根与清单不可篡改性。
func TestQA11_OfficialManifestProductionSignatureAndTamperRejection(t *testing.T) {
	raw, verified, entry := qaExtReadOfficial(t)

	pub, err := extmanifest.OfficialPublicKey()
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("OfficialPublicKey len=%d err=%v", len(pub), err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(extmanifest.OfficialPublicKeyHex) {
		t.Fatalf("OfficialPublicKeyHex is not 64 lowercase hex: %q", extmanifest.OfficialPublicKeyHex)
	}
	if extmanifest.OfficialPublicKeyHex == "" {
		t.Fatal("production public key is not configured")
	}
	if !ed25519.Verify(pub, extmanifest.SigningInput(verified.Payload), verified.Signature) {
		t.Fatal("production Ed25519 signature does not verify over SigningInput(canonical payload)")
	}
	canon, err := extmanifest.CanonicalPayload(&verified.Manifest)
	if err != nil || !bytes.Equal(canon, verified.Payload) {
		t.Fatalf("official payload is not canonical: err=%v equal=%v", err, bytes.Equal(canon, verified.Payload))
	}

	// 固定契约字段（virtual-lan 1.0.0；仅 GitHub Releases 官方资产 URL；仅 windows）。
	if verified.Manifest.Schema != extmanifest.PayloadSchema || verified.Manifest.GeneratedAt <= 0 {
		t.Fatalf("manifest header invalid: %+v", verified.Manifest)
	}
	if entry.ID != "virtual-lan" || entry.Version != "1.0.0" || entry.ReleaseTag != "ext-vlan-v1.0.0" || entry.AssetName != "gamelink-ext-virtual-lan-1.0.0.zip" {
		t.Fatalf("virtual-lan identity contract mismatch: %+v", entry)
	}
	if entry.MinClientVersion != "0.2.5" || entry.MinServerVersion != "0.2.5" {
		t.Fatalf("min versions = %q/%q, want 0.2.5/0.2.5", entry.MinClientVersion, entry.MinServerVersion)
	}
	if len(entry.Platforms) != 1 || entry.Platforms[0] != "windows" {
		t.Fatalf("platforms = %v, want [windows]", entry.Platforms)
	}
	wantURL := "https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip"
	if entry.DownloadURL != wantURL || entry.DownloadURL != extmanifest.DownloadURLFor(extmanifest.VLANReleaseTag, extmanifest.VLANAssetName) {
		t.Fatalf("download_url = %q, want official GitHub Releases URL %q", entry.DownloadURL, wantURL)
	}
	if entry.Size <= 0 || len(entry.SHA256) != 64 || strings.ToLower(entry.SHA256) != entry.SHA256 {
		t.Fatalf("package pin invalid: size=%d sha256=%q", entry.Size, entry.SHA256)
	}
	if err := entry.VerifyPackage(nil); !errors.Is(err, extmanifest.ErrPackageSizeMismatch) {
		t.Fatalf("nil package error = %v, want ErrPackageSizeMismatch", err)
	}
	// 清单、元数据与三份 schema 均为受跟踪只读 JSON；extension.json 必须与签名条目逐字段匹配。
	root := qaRepoRoot(t)
	metaRaw, err := os.ReadFile(filepath.Join(root, "extensions", "virtual-lan", "extension.json"))
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	meta, err := extmanifest.ParsePackageMetadata(metaRaw)
	if err != nil {
		t.Fatalf("ParsePackageMetadata: %v", err)
	}
	if err := meta.MatchesExtension(entry); err != nil {
		t.Fatalf("extension.json does not match signed manifest: %v", err)
	}
	for _, name := range []string{"manifest.schema.json", "payload.schema.json", "package-metadata.schema.json"} {
		sraw, rerr := os.ReadFile(filepath.Join(root, "extensions", "schema", name))
		if rerr != nil {
			t.Fatalf("read schema %s: %v", name, rerr)
		}
		var obj map[string]any
		if jerr := json.Unmarshal(sraw, &obj); jerr != nil || obj["$schema"] == nil || obj["type"] != "object" {
			t.Fatalf("schema %s invalid JSON schema header: err=%v obj=%v", name, jerr, obj)
		}
	}
	// 信封严格四字段。
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 4 {
		t.Fatalf("envelope fields = %d err=%v, want exactly 4", len(fields), err)
	}
	for _, k := range []string{"schema", "algorithm", "payload", "signature"} {
		if _, ok := fields[k]; !ok {
			t.Fatalf("envelope missing %q", k)
		}
	}

	var env extmanifest.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	// 1) 篡改已签名 payload（升级版本号文本，保持其余字节不变）→ 签名不再匹配，必须拒绝。
	tamperedPayload := strings.Replace(env.Payload, `"version":"1.0.0"`, `"version":"1.0.1"`, 1)
	if tamperedPayload == env.Payload {
		t.Fatal("failed to tamper payload version")
	}
	e1 := env
	e1.Payload = tamperedPayload
	b1, _ := json.Marshal(e1)
	if v, err := extmanifest.VerifyOfficial(b1); err == nil || v != nil {
		t.Fatalf("tampered payload accepted: verified=%+v err=%v", v, err)
	} else if !errors.Is(err, extmanifest.ErrInvalidSignature) && !errors.Is(err, extmanifest.ErrNotCanonical) && !errors.Is(err, extmanifest.ErrInvalidPayload) {
		t.Fatalf("tampered payload error = %v, want signature/canonical/payload rejection", err)
	}
	// 2) 篡改 signature（同长度翻转一个十六进制字符）→ 必须 ErrInvalidSignature。
	sigBytes, err := hex.DecodeString(env.Signature)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		t.Fatalf("signature hex len=%d err=%v", len(sigBytes), err)
	}
	sigBytes[0] ^= 0x01
	e2 := env
	e2.Signature = hex.EncodeToString(sigBytes)
	b2, _ := json.Marshal(e2)
	if v, err := extmanifest.VerifyOfficial(b2); !errors.Is(err, extmanifest.ErrInvalidSignature) || v != nil {
		t.Fatalf("tampered signature: verified=%v err=%v, want ErrInvalidSignature", v, err)
	}
	// 3) 额外未签名字段（尝试夹带可安装状态/行为字段）→ 严格信封解码拒绝。
	extraRaw := append([]byte(nil), raw[:len(raw)-1]...)
	extraRaw = append(extraRaw, []byte(`,"install":true}`)...)
	if v, err := extmanifest.VerifyOfficial(extraRaw); err == nil || v != nil {
		t.Fatalf("unsigned extra envelope field accepted: verified=%+v err=%v", v, err)
	}
	// 4) 错误公钥：生产签名对合成公钥必须失败；用合成私钥重签的同样载荷对生产公钥也必须失败。
	// 仅使用固定合成种子，不读取也不依赖任何真实私钥。
	synthSeed := bytes.Repeat([]byte{0x5a}, ed25519.SeedSize)
	synthPriv := ed25519.NewKeyFromSeed(synthSeed)
	synthPub := synthPriv.Public().(ed25519.PublicKey)
	if v, err := extmanifest.Verify(synthPub, raw); !errors.Is(err, extmanifest.ErrInvalidSignature) || v != nil {
		t.Fatalf("production manifest accepted under wrong synthetic public key: verified=%v err=%v", v, err)
	}
	synthEnv, err := extmanifest.BuildSignedEnvelope(synthPriv, &verified.Manifest)
	if err != nil {
		t.Fatalf("synthetic re-sign: %v", err)
	}
	if _, err := extmanifest.Verify(synthPub, synthEnv); err != nil {
		t.Fatalf("synthetic signed envelope should verify under its own synthetic key: %v", err)
	}
	if v, err := extmanifest.VerifyOfficial(synthEnv); !errors.Is(err, extmanifest.ErrInvalidSignature) || v != nil {
		t.Fatalf("synthetic-key manifest accepted by production trust root: verified=%v err=%v", v, err)
	}
	// 5) 原始合法清单在全部拒绝路径后仍应验签成功（验证为纯函数、不破坏原状态）。
	if _, err := extmanifest.VerifyOfficial(raw); err != nil {
		t.Fatalf("original valid manifest no longer verifies: %v", err)
	}
}

// TestQA11_ExtensionPackageIntegrityAndTamperRejection 独立验证候选 zip 摘要/结构与恶意包拒绝。
func TestQA11_ExtensionPackageIntegrityAndTamperRejection(t *testing.T) {
	root := qaRepoRoot(t)
	_, _, entry := qaExtReadOfficial(t)
	zipPath := os.Getenv("GAMELINK_TEST_EXT_ZIP")
	if zipPath == "" {
		zipPath = filepath.Join(root, "dist", "extensions", entry.AssetName)
	}
	data, err := os.ReadFile(zipPath)
	if err != nil {
		// 候选 zip 在 dist/（.gitignore 忽略、不入库）；无 git 的源码副本没有 dist 时仍执行下方合成恶意包拒绝检查。
		t.Logf("QA11 candidate zip unavailable at %s (dist is ignored/not in source copy): %v; real-candidate checks skipped", zipPath, err)
	} else {
		if int64(len(data)) != entry.Size {
			t.Fatalf("candidate zip size=%d, signed manifest size=%d", len(data), entry.Size)
		}
		if got := qaExtSHA256Hex(data); got != entry.SHA256 {
			t.Fatalf("candidate zip sha256=%s, signed manifest sha256=%s", got, entry.SHA256)
		}
		meta, err := extmanifest.VerifyVLANPackage(data, entry)
		if err != nil {
			t.Fatalf("candidate zip rejected by VerifyVLANPackage: %v", err)
		}
		if err := meta.MatchesExtension(entry); err != nil || meta.ID != "virtual-lan" || meta.Version != "1.0.0" {
			t.Fatalf("candidate zip metadata mismatch: meta=%+v err=%v", meta, err)
		}
		// 摘要不符：同长度翻转中间一个字节 → ErrPackageHashMismatch。
		tampered := append([]byte(nil), data...)
		tampered[len(tampered)/2] ^= 0x01
		if int64(len(tampered)) != entry.Size {
			t.Fatal("test bug: same-length tamper changed size")
		}
		if gotMeta, err := extmanifest.VerifyVLANPackage(tampered, entry); !errors.Is(err, extmanifest.ErrPackageHashMismatch) || gotMeta != nil {
			t.Fatalf("same-length tampered zip: meta=%v err=%v, want ErrPackageHashMismatch", gotMeta, err)
		}
		// 截断 → 大小不符。
		if _, err := extmanifest.VerifyVLANPackage(data[:len(data)-37], entry); !errors.Is(err, extmanifest.ErrPackageSizeMismatch) {
			t.Fatalf("truncated zip error = %v, want ErrPackageSizeMismatch", err)
		}
		// 清单摘要/大小被篡改（对应错误条目）→ 拒绝。
		wrongSize := entry
		wrongSize.Size++
		if _, err := extmanifest.VerifyVLANPackage(data, wrongSize); !errors.Is(err, extmanifest.ErrPackageSizeMismatch) {
			t.Fatalf("manifest-wrong-size error = %v", err)
		}
		wrongHash := entry
		wrongHash.SHA256 = strings.Repeat("0", 64)
		if _, err := extmanifest.VerifyVLANPackage(data, wrongHash); !errors.Is(err, extmanifest.ErrPackageHashMismatch) {
			t.Fatalf("manifest-wrong-hash error = %v", err)
		}
		// 原始合法 zip 仍通过（拒绝路径无副作用）。
		if _, err := extmanifest.VerifyVLANPackage(data, entry); err != nil {
			t.Fatalf("original candidate zip no longer verifies: %v", err)
		}
	}

	metaRaw, err := os.ReadFile(filepath.Join(root, "extensions", "virtual-lan", "extension.json"))
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	// 下列恶意包均把自身 size/SHA-256 写入（合成）条目，确保拒绝来自 zip 结构/元数据检查而不是摘要不符；
	// 且验证函数不得返回任何元数据/错误地接受。
	cases := []struct {
		name    string
		entries func() []qaExtZipEntry
		wantErr error
	}{
		{
			name: "missing_required_helper",
			entries: func() []qaExtZipEntry {
				es := qaExtValidEntries(t, metaRaw)
				out := make([]qaExtZipEntry, 0, len(es)-1)
				for _, e := range es {
					if e.name != extmanifest.VLANHelperExecutable {
						out = append(out, e)
					}
				}
				return out
			},
			wantErr: extmanifest.ErrInvalidPackage,
		},
		{
			name: "path_traversal_entry",
			entries: func() []qaExtZipEntry {
				return append(qaExtValidEntries(t, metaRaw), qaExtZipEntry{name: "../evil.exe", body: []byte("MZ")})
			},
			wantErr: extmanifest.ErrInvalidPackage,
		},
		{
			name: "unexpected_extra_file",
			entries: func() []qaExtZipEntry {
				return append(qaExtValidEntries(t, metaRaw), qaExtZipEntry{name: "notes.txt", body: []byte("extra")})
			},
			wantErr: extmanifest.ErrInvalidPackage,
		},
		{
			name: "duplicate_entry",
			entries: func() []qaExtZipEntry {
				return append(qaExtValidEntries(t, metaRaw), qaExtZipEntry{name: "LICENSE", body: []byte("duplicate")})
			},
			wantErr: extmanifest.ErrInvalidPackage,
		},
		{
			name: "symlink_entry",
			entries: func() []qaExtZipEntry {
				es := qaExtValidEntries(t, metaRaw)
				es = append(es, qaExtZipEntry{name: "README.txt", body: []byte("target"), symlink: true})
				return es
			},
			wantErr: extmanifest.ErrInvalidPackage,
		},
		{
			name: "metadata_mismatch",
			entries: func() []qaExtZipEntry {
				es := qaExtValidEntries(t, metaRaw)
				for i := range es {
					if es[i].name == extmanifest.PackageMetadataFilename {
						es[i].body = bytes.ReplaceAll(metaRaw, []byte(`"version": "1.0.0"`), []byte(`"version": "1.0.1"`))
					}
				}
				return es
			},
			wantErr: extmanifest.ErrPackageMismatch,
		},
	}
	for _, tc := range cases {
		zb := qaExtBuildZip(t, tc.entries())
		e := qaExtEntryForZip(entry, zb)
		if err := e.VerifyPackage(zb); err != nil {
			t.Fatalf("%s: synthetic entry itself invalid before structural check: %v", tc.name, err)
		}
		meta, err := extmanifest.VerifyVLANPackage(zb, e)
		if err == nil || meta != nil {
			t.Fatalf("%s: malicious zip accepted (meta=%+v)", tc.name, meta)
		}
		if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
			t.Fatalf("%s: error = %v, want errors.Is(%v)", tc.name, err, tc.wantErr)
		}
	}
	// 结构完整、元数据匹配、摘要自洽的合成包在纯验证层应通过（证明上述拒绝不是摘要/大小失败造成的假象）；
	// 它不会被执行或写入磁盘，也不具备生产签名。
	goodZip := qaExtBuildZip(t, qaExtValidEntries(t, metaRaw))
	goodEntry := qaExtEntryForZip(entry, goodZip)
	if meta, err := extmanifest.VerifyVLANPackage(goodZip, goodEntry); err != nil || meta == nil || meta.ID != "virtual-lan" {
		t.Fatalf("synthetic structurally valid package should verify: meta=%+v err=%v", meta, err)
	}
}

// TestQA11_ExtensionReleasePipelineStaticAudit 静态核对 GitHub Actions 自动签名发布流水线的权限/密钥边界。
// 真实 Actions 运行与 Release 创建/上传为 NOT RUN（发布阶段由 captain 执行）。
func TestQA11_ExtensionReleasePipelineStaticAudit(t *testing.T) {
	root := qaRepoRoot(t)
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}
	wf := read(".github/workflows/extension-release.yml")
	must := []string{
		`workflow_dispatch:`,
		`EXT_VLAN_SIGNING_KEY: ${{ secrets.EXT_VLAN_SIGNING_KEY }}`,
		`IsNullOrWhiteSpace($env:EXT_VLAN_SIGNING_KEY)`,
		`./cmd/gamelink-extsign`,
		`verify -in 'extensions/manifest.json' -asset $asset -id $env:EXT_ID -json`,
		`extensions/manifest.json`,
		`gh release create`, `gh release upload`, `--clobber`,
		`if: ${{ inputs.dry_run }}`,
		`contents: read`, `contents: write`,
	}
	for _, s := range must {
		if s == "" {
			continue
		}
		if !strings.Contains(wf, s) {
			t.Fatalf("extension-release.yml missing %q", s)
		}
	}
	// 仅手动触发：不得含 pull_request / push 触发（避免不可信代码接触签名密钥）。
	// "git push" 出现在 release job 是预期行为，因此只检查触发段而非全文。
	onBlock := wf[strings.Index(wf, `"on":`):strings.Index(wf, "permissions:")]
	if !strings.Contains(onBlock, "workflow_dispatch:") || strings.Contains(onBlock, "pull_request") || strings.Contains(onBlock, "push") {
		t.Fatalf("workflow trigger block must be workflow_dispatch-only:\n%s", onBlock)
	}
	if strings.Contains(onBlock, "workflow_call") || strings.Contains(onBlock, "repository_dispatch") {
		t.Fatal("workflow must not expose additional untrusted triggers")
	}
	// 两个 job：build 只读、release 写权限；contents: write 只出现一次。
	writePerms, readPerms := 0, 0
	for _, line := range strings.Split(wf, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "#") {
			continue
		}
		if trim == "contents: write" {
			writePerms++
		}
		if trim == "contents: read" {
			readPerms++
		}
	}
	if writePerms != 1 || readPerms < 2 {
		t.Fatalf("job permission split unexpected: write=%d read=%d", writePerms, readPerms)
	}
	// Secret 只能作为签名步骤 env 注入并被空值检查引用，绝不能被打印、写入 summary/artifact/命令参数。
	for i, line := range strings.Split(wf, "\n") {
		if !strings.Contains(line, "EXT_VLAN_SIGNING_KEY") {
			continue
		}
		trim := strings.TrimSpace(line)
		allowed := strings.HasPrefix(trim, "#") || strings.Contains(trim, ": ${{ secrets.EXT_VLAN_SIGNING_KEY }}") || strings.Contains(trim, "IsNullOrWhiteSpace($env:EXT_VLAN_SIGNING_KEY)")
		if !allowed {
			t.Fatalf("extension-release.yml:%d unexpected signing-secret reference: %s", i+1, trim)
		}
	}
	signStart := strings.Index(wf, "- name: Sign official manifest")
	signEnd := strings.Index(wf, "- name: Verify signed manifest")
	if signStart < 0 || signEnd <= signStart {
		t.Fatal("cannot locate sign/verify steps")
	}
	signStep := wf[signStart:signEnd]
	if strings.Contains(signStep, "GITHUB_STEP_SUMMARY") || strings.Contains(signStep, "upload-artifact") || strings.Contains(signStep, "Write-Host $env:EXT_VLAN_SIGNING_KEY") {
		t.Fatal("signing step may leak secret")
	}
	if strings.Contains(wf, "-key-file") || strings.Contains(wf, "-key ") || strings.Contains(wf, "--key") {
		t.Fatal("workflow must not pass private key by command-line argument/file")
	}
	if !strings.Contains(signStep, "& 'dist/extensions/gamelink-extsign.exe' @signArgs") {
		t.Fatal("signing step does not invoke built signing tool with argument array")
	}
	// 本地演练脚本：只写副本 ManifestOut（默认 dist/extensions/manifest.signed.json），不创建 Release/推送。
	local := read("scripts/extension-release-local.ps1")
	for _, s := range []string{"manifest.signed.json", "-key-file", "verify", "'extensions/manifest.json'", "official manifest untouched", "official extensions/manifest.json untouched"} {
		if !strings.Contains(local, s) {
			t.Fatalf("extension-release-local.ps1 missing %q", s)
		}
	}
	if strings.Contains(local, "gh release") || strings.Contains(local, "git push") {
		t.Fatal("local rehearsal script unexpectedly publishes")
	}
	if strings.Contains(local, "Write-Host $KeyFile") || strings.Contains(local, "Get-Content -LiteralPath $KeyFile") {
		t.Fatal("local script appears to print private key file content")
	}
	// 生产私钥只允许位于被忽略的 .tools/keys（不入库）；仓库内不得出现生产私钥文件。
	keyPath := filepath.Join(root, ".tools", "keys", "ext-vlan-signing-key.b64")
	if _, err := os.Stat(keyPath); err == nil {
		t.Log("production signing key file exists only under ignored .tools/keys; QA never reads or prints its content")
	}
	// 受跟踪文件不得包含 keys 目录/私钥扩展名。
	gi := read(".gitignore")
	if !strings.Contains(gi, ".tools/") {
		t.Fatal(".gitignore must ignore .tools/ (production signing key location)")
	}
}
