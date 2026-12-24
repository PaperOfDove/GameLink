package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// QA09 敏感信息扫描使用的精确合成向量（非真实凭据）：
//   - syntheticGLI1Vector：v0.1.x 旧合成向量，仅出现在本包 qa_general_test.go 的“旧码被拒绝”断言中；
//   - syntheticGLI2Vector：pkg/invite/invite_test.go 与 docs/protocol.md 的 v0.2 已知答案向量（合成字段）；
//   - syntheticHostKeyVector：docs/protocol.md / docs/protocol-v2-notes.md 的合成 host key（raw 01..20 派生）。
//
// 扫描器只放行这些精确字面量前缀/值，其它任何真实格式的密钥/邀请码均视为疑似真实凭据。
const syntheticGLI2Vector = "GLI2-yekzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1yd54-f9c13-y"
const syntheticHostKeyVector = "glhost_yrbygbyfyadoonekbcgy4doxnyetrrawnwmbqgy3depta8e6dhoy"

// qaScannerSelfFiles 是扫描器自身与历史 QA 报告（必然含检测模式字面量或脱敏摘录，不参与文本扫描）。
var qaScannerSelfFiles = map[string]bool{
	"tests/qa_repo_review_test.go": true,
	"tests/QA-REPORT.md":           true,
	"tests/QA-REPORT-v0.1.1.md":    true,
}

func qaRepoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for i := 0; i < 6; i++ {
		if b, rerr := os.ReadFile(filepath.Join(dir, "go.mod")); rerr == nil && strings.Contains(string(b), "module github.com/game-link/game-link") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("cannot locate repository root from %s", wd)
	return ""
}

// qaCandidateFiles 返回仓库“会进入版本库”的文件清单（已跟踪 + 未忽略的新文件），路径为 POSIX 相对路径。
// 无 .git 的源码副本中（git 不可用）回退为手工遍历并跳过已知忽略目录。
func qaCandidateFiles(t *testing.T, root string) []string {
	t.Helper()
	if git, err := exec.LookPath("git"); err == nil {
		out, gerr := exec.Command(git, "-C", root, "ls-files", "-co", "--exclude-standard", "-z").Output()
		if gerr == nil && len(out) > 0 {
			parts := strings.Split(string(out), "\x00")
			var files []string
			for _, p := range parts {
				if p != "" {
					if info, serr := os.Stat(filepath.Join(root, filepath.FromSlash(p))); serr != nil || info.IsDir() {
						continue // 已从工作区删除但尚未 git add 的跟踪文件不属于当前候选集
					}
					files = append(files, filepath.ToSlash(p))
				}
			}
			sort.Strings(files)
			return files
		}
	}
	skipDirs := map[string]bool{".git": true, ".tools": true, ".agent-teams": true, "node_modules": true, "dist": true, "bin": true, ".gocache": true, ".gopath": true, "wailsjs": true}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || path == filepath.Join(root, "desktop", "frontend", "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func qaScanRawBytes(hay []byte, needle string) bool {
	if bytes.Contains(hay, []byte(needle)) {
		return true
	}
	u := utf16.Encode([]rune(needle))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return bytes.Contains(hay, b)
}

func qaIsDocRange(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	for _, p := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "198.18.0.0/15", "192.88.99.0/24"} {
		if netip.MustParsePrefix(p).Contains(a) {
			return true
		}
	}
	return false
}

// TestQA09_RepositoryHygieneAndSecretScan 对应验收项 (9)：仓库（已跟踪 + 未忽略的新文件）不含真实密钥/邀请码/
// 私钥/日志/运行态数据/可执行文件/本机绝对路径或用户名；只精确放行文档/测试中的合成向量。
func TestQA09_RepositoryHygieneAndSecretScan(t *testing.T) {
	root := qaRepoRoot(t)
	files := qaCandidateFiles(t, root)
	if len(files) < 80 {
		t.Fatalf("suspiciously few repository candidates (%d); scan cannot be trusted", len(files))
	}
	// 自检：合成向量必须与 pkg/invite/invite_test.go 的 knownVector 完全一致（防止放行列表写错）。
	invTest, rerr := os.ReadFile(filepath.Join(root, "pkg", "invite", "invite_test.go"))
	if rerr != nil {
		t.Fatalf("read pkg/invite/invite_test.go: %v", rerr)
	}
	if m := regexp.MustCompile(`const knownAnswer = "([^"]+)"`).FindSubmatch(invTest); m == nil {
		t.Fatal("pkg/invite/invite_test.go missing knownAnswer constant")
	} else if string(m[1]) != syntheticGLI2Vector {
		t.Fatalf("syntheticGLI2Vector drifted from pkg/invite knownAnswer (len %d vs %d)", len(syntheticGLI2Vector), len(m[1]))
	}
	// 旧 GLI1 向量常量必须与 qa_general_test.go 一致（同一包内直接引用）。
	if syntheticGLI1Vector == "" || !strings.HasPrefix(syntheticGLI1Vector, "GLI1-") {
		t.Fatal("syntheticGLI1Vector invalid")
	}

	// ---- 1) 文件类型卫生 ----
	forbiddenExt := map[string]bool{
		".exe": true, ".dll": true, ".so": true, ".dylib": true, ".msi": true, ".dmg": true, ".appimage": true,
		".zip": true, ".gz": true, ".7z": true, ".tar": true,
		".log": true, ".db": true, ".sqlite": true, ".sqlite3": true,
		".pem": true, ".key": true, ".crt": true, ".cer": true, ".p12": true, ".pfx": true, ".kdbx": true,
		".dat": true, ".prof": true, ".out": true, ".coverprofile": true, ".env": true,
	}
	forbiddenNames := map[string]bool{"secrets.dat": true, "secrets.json": true, "state.json": true, "server.json": true, "client.json": true, "desktop.json": true, "config.json": true, "server.key": true, "server.crt": true}
	allowedJSON := map[string]bool{
		"deploy/server.example.json":         true,
		"desktop/build/windows/info.json":    true,
		"desktop/frontend/package.json":      true,
		"desktop/frontend/package-lock.json": true,
		"desktop/frontend/tsconfig.json":     true,
		"desktop/wails.json":                 true,
	}
	var artifactFindings []string
	for _, rel := range files {
		base := strings.ToLower(filepath.Base(rel))
		ext := strings.ToLower(filepath.Ext(rel))
		if forbiddenNames[base] || forbiddenExt[ext] {
			artifactFindings = append(artifactFindings, rel+" (forbidden artifact type)")
			continue
		}
		if ext == ".json" && !allowedJSON[rel] {
			artifactFindings = append(artifactFindings, rel+" (unexpected JSON data file; verify it is not runtime state/secrets)")
		}
	}
	if len(artifactFindings) > 0 {
		t.Fatalf("repository artifact hygiene findings:\n  %s", strings.Join(artifactFindings, "\n  "))
	}

	// ---- 2) 文本扫描：本机路径/用户名、真实格式密钥、私钥 PEM、疑似真实邀请码、非示例公网 IP ----
	userDigits := "894" + "49"
	workMark := "agent" + "work"
	textFindings := []string{}
	pathRes := []*regexp.Regexp{
		regexp.MustCompile(`(?i)C:[\\/]Users[\\/]`),
		regexp.MustCompile(`(?i)Desktop[\\/]Work`),
		regexp.MustCompile(`(?i)` + workMark),
		regexp.MustCompile(userDigits),
		regexp.MustCompile(`/home/[A-Za-z0-9_-]{2,}/`),
		regexp.MustCompile(`/Users/[A-Za-z0-9_.-]{2,}/`),
	}
	secretRes := []struct {
		name string
		re   *regexp.Regexp
	}{
		{"real-format host key", regexp.MustCompile(`glhost_[a-z0-9]{16,}`)},
		{"DPAPI ciphertext", regexp.MustCompile(`GLDPAPI[0-9][A-Za-z0-9+/=]{16,}`)},
		{"private key PEM", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
		{"invite code GLI1/GLI2", regexp.MustCompile(`GLI[12]-[a-z0-9]{5}(?:-[a-z0-9]{5}){6,}`)},
		{"test-fallback secret store magic", regexp.MustCompile(`GLFILE1\n\{`)},
	}
	ipRe := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	textScanned, binaryScanned := 0, 0
	allowedHostKeyHits, allowedInviteHits := 0, 0
	distinctIPs := map[string]bool{}
	// 占位地址 / Windows 版本资源固定版本号（0.1.0.0、0.1.1.0、0.2.0.0 等只是版本号，不是公网 IPv4）。
	allowedSpecialIPs := map[string]bool{"1.2.3.4": true, "0.1.0.0": true, "0.1.1.0": true, "0.2.0.0": true, "2.0.0.0": true, "6.0.0.0": true}
	allowedInvitePrefixes := []string{syntheticGLI1Vector, syntheticGLI2Vector}

	for _, rel := range files {
		if qaScannerSelfFiles[rel] {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		ext := strings.ToLower(filepath.Ext(rel))
		if ext == ".png" || ext == ".ico" {
			raw, err := os.ReadFile(abs)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			binaryScanned++
			for _, marker := range []string{`C:\Users`, `C:/Users`, `Desktop\Work`, workMark, userDigits, `AppData\Roaming`, `AppData\Local`, "glhost_", "GLDPAPI", "PRIVATE KEY"} {
				if qaScanRawBytes(raw, marker) {
					textFindings = append(textFindings, rel+": binary embeds marker "+marker)
				}
			}
			continue
		}
		if ext == ".exe" || ext == ".dll" || ext == ".zip" || ext == ".ico" {
			textFindings = append(textFindings, rel+": unclassified binary in candidate set")
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			textFindings = append(textFindings, rel+": non-UTF8/binary content in text candidate")
			continue
		}
		textScanned++
		text := string(raw)
		for _, re := range pathRes {
			if loc := re.FindStringIndex(text); loc != nil {
				line := 1 + strings.Count(text[:loc[0]], "\n")
				textFindings = append(textFindings, rel+":"+itoaInt(line)+": local path/username marker "+re.String())
			}
		}
		for _, sr := range secretRes {
			for _, loc := range sr.re.FindAllStringIndex(text, -1) {
				line := 1 + strings.Count(text[:loc[0]], "\n")
				val := text[loc[0]:loc[1]]
				switch sr.name {
				case "real-format host key":
					if val == syntheticHostKeyVector {
						allowedHostKeyHits++
						continue
					}
				case "invite code GLI1/GLI2":
					// 正则只匹配到倒数第二组（末组不足 5 字符）；命中值必须是已知合成向量的前缀。
					ok := false
					for _, v := range allowedInvitePrefixes {
						if strings.HasPrefix(v, val) {
							ok = true
						}
					}
					if ok {
						allowedInviteHits++
						continue
					}
				}
				textFindings = append(textFindings, rel+":"+itoaInt(line)+": "+sr.name+" pattern (len "+itoaInt(len(val))+")")
			}
		}
		for _, ipStr := range ipRe.FindAllString(text, -1) {
			distinctIPs[ipStr] = true
			addr, perr := netip.ParseAddr(ipStr)
			if perr != nil {
				continue
			}
			if addr.IsLoopback() || addr.IsUnspecified() || addr.IsPrivate() || allowedSpecialIPs[ipStr] || qaIsDocRange(addr) {
				continue
			}
			line := 1 + strings.Count(text[:strings.Index(text, ipStr)], "\n")
			textFindings = append(textFindings, rel+":"+itoaInt(line)+": non-example public IPv4 "+ipStr)
		}
	}
	if allowedHostKeyHits != 2 {
		textFindings = append(textFindings, "expected exactly 2 occurrences of the documented synthetic host key vector (docs/protocol.md, docs/protocol-v2-notes.md); got "+itoaInt(allowedHostKeyHits))
	}
	if allowedHostKeyHits+allowedInviteHits < 3 {
		textFindings = append(textFindings, "expected at least 3 documented synthetic invite vector occurrences; got "+itoaInt(allowedHostKeyHits+allowedInviteHits))
	}
	if len(textFindings) > 0 {
		t.Fatalf("repository secret/privacy scan findings (%d):\n  %s", len(textFindings), strings.Join(textFindings, "\n  "))
	}

	// ---- 3) .gitignore 必须覆盖工具链、构建产物、密钥/日志与协作状态 ----
	gi, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	giText := string(gi)
	for _, want := range []string{".tools/", ".agent-teams/", "/dist/", "*.exe", "node_modules/", "*.log", "*.pem", "*.key", "*.local.json", "desktop/frontend/dist/", "secrets.dat", "state.json"} {
		if !strings.Contains(giText, want) {
			t.Fatalf(".gitignore missing protection rule %q", want)
		}
	}

	// ---- 4) 已知会被忽略的本地产物（若存在）不得被 git 跟踪 ----
	if out, gerr := exec.Command("git", "-C", root, "ls-files", "gamelink-client.exe", "dist", "desktop/build/bin", "desktop/frontend/node_modules", ".tools", ".agent-teams").Output(); gerr == nil {
		if tracked := strings.TrimSpace(string(out)); tracked != "" {
			t.Fatalf("ignored build/runtime artifacts are tracked by git:\n%s", tracked)
		}
	}

	t.Logf("repo hygiene scan: candidates=%d textScanned=%d binaryScanned=%d syntheticHostKeyHits=%d syntheticInviteVectorHits=%d distinctIPv4Seen=%d (all loopback/RFC1918/RFC5737/doc-example/version-placeholder)", len(files), textScanned, binaryScanned, allowedHostKeyHits, allowedInviteHits, len(distinctIPs))
}

// TestQA09_RuntimeArtifactsContainNoKeys 运行期产生的密钥/邀请码/证书/载荷不得出现在服务端日志、state_file、
// 客户端普通数据文件或仓库目录中；Windows 密钥存储必须为 GLDPAPI2 密文且不含明文（不放宽）。
func TestQA09_RuntimeArtifactsContainNoKeys(t *testing.T) {
	root := qaRepoRoot(t)
	logs := &qaLogBuf{}
	env := newQAEnvOpts(t, qaEnvOpts{logs: logs, logLevel: slog.LevelDebug})
	c := newQAClusterOnEnv(t, env, "QA 运行产物扫描")
	echo := startQATCPEcho(t, "LOGS")
	ext := freeTCPPort(t)
	sid := mustCreateTunnel(t, c.host.mgr, c.nid, client.TunnelInput{Name: "logs-echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: ext})
	inv := c.hostInvite(client.TTL1DaySeconds)
	guest, _ := c.joinWith(t, inv.Code, "LogsMemberPC", newQAFP("qa/dev", "logs-member"))
	qaWaitTunnelOnline(t, guest.mgr, c.nid, sid, 8*time.Second)
	marker := "qa9-relay-payload-marker-7f3c1d"
	tcpEchoTaggedVia(t, loopbackAddr(t, guest.mgr, c.nid, ext), "LOGS", []byte(marker))

	dec := decodeInvite(t, inv.Code)
	inviteKeyHex := strings.ToLower(dec.InviteKey.String())
	hostKeyMaterial := strings.TrimPrefix(env.hostKey, protocol.HostKeyPrefix)
	guestFP, gerr := guest.mgr.FingerprintHash()
	if gerr != nil {
		t.Fatalf("guest FingerprintHash: %v", gerr)
	}
	commonSecrets := map[string]string{
		"host key":           env.hostKey,
		"host key material":  hostKeyMaterial,
		"invite key hex":     inviteKeyHex,
		"invite code":        inv.Code,
		"relay payload":      marker,
		"private key marker": "PRIVATE KEY",
	}
	// 1) 服务端 debug 级日志：不含建房密钥/邀请密钥/邀请码/载荷/私钥/证书/DPAPI 标记。
	logText := logs.String()
	if len(logText) < 50 {
		t.Fatalf("captured server debug logs too small (%d bytes)", len(logText))
	}
	for name, secret := range commonSecrets {
		if strings.Contains(logText, secret) {
			t.Fatalf("server debug log leaked %s", name)
		}
	}
	for _, extra := range []string{"GLDPAPI", "BEGIN CERTIFICATE", "BEGIN PRIVATE KEY", guestFP, dec.InviteKey.Hash().String()} {
		if extra != "" && strings.Contains(logText, extra) {
			t.Fatalf("server debug log leaked sensitive marker %q", extra)
		}
	}
	t.Logf("captured server debug logs: %d bytes (no host/invite key, invite code/hash, fingerprint hash, payload, PEM or DPAPI markers)", len(logText))

	// 2) state_file：含邀请哈希元数据（key_hash），不含明文密钥/邀请码/载荷/原始指纹分量。
	stateBytes, err := os.ReadFile(env.stateFilePath())
	if err != nil {
		t.Fatalf("read state_file: %v", err)
	}
	stateText := string(stateBytes)
	for name, secret := range commonSecrets {
		if strings.Contains(stateText, secret) {
			t.Fatalf("server state_file leaked %s", name)
		}
	}
	if !strings.Contains(stateText, dec.InviteKey.Hash().String()) {
		t.Fatal("state_file missing invite hash metadata")
	}
	if strings.Contains(stateText, "qa/synthetic-device") || strings.Contains(stateText, "logs-member") {
		t.Fatal("state_file contains raw fingerprint source components/labels")
	}

	// 3) 客户端数据目录：平台密钥存储语义 + 其它文件逐字节禁止明文密钥/邀请码/载荷。
	// 注：设备指纹哈希（guestFP）按设计保存在客户端 config.json 的档案绑定字段与服务器成员记录中，
	// 是不可逆哈希且非秘密；这里只禁止明文密钥/邀请码/载荷/邀请密钥哈希出现在普通数据文件中。
	secretNeedles := []string{env.hostKey, inviteKeyHex, inv.Code, marker, dec.InviteKey.Hash().String()}
	isWindows := runtime.GOOS == "windows"
	for _, cd := range []struct {
		role string
		dir  string
		mgr  *client.Manager
	}{
		{"host", c.host.dir, c.host.mgr},
		{"guest", guest.dir, guest.mgr},
	} {
		backend := cd.mgr.SecretStoreName()
		wantBackend, wantSecretFile, otherSecretFile := "file-test-fallback", "secrets.json", "secrets.dat"
		if isWindows {
			wantBackend, wantSecretFile, otherSecretFile = "dpapi", "secrets.dat", "secrets.json"
		}
		if backend != wantBackend {
			t.Fatalf("%s client on %s uses secret store backend %q, want %q", cd.role, runtime.GOOS, backend, wantBackend)
		}
		entries, derr := os.ReadDir(cd.dir)
		if derr != nil {
			t.Fatalf("read %s client data dir: %v", cd.role, derr)
		}
		foundStore := false
		checkedOthers := 0
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			path := filepath.Join(cd.dir, e.Name())
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				t.Fatalf("read %s/%s: %v", cd.dir, e.Name(), rerr)
			}
			if e.Name() == otherSecretFile {
				t.Fatalf("%s client data dir contains unexpected secret store file %s for backend %q on %s", cd.role, otherSecretFile, backend, runtime.GOOS)
			}
			if e.Name() == wantSecretFile {
				foundStore = true
				if isWindows {
					// Windows 产品断言保持严格，不放宽：GLDPAPI2 前缀的真实 DPAPI 密文、长度 >= 64、不含明文。
					if !bytes.HasPrefix(raw, []byte("GLDPAPI2")) {
						t.Fatalf("%s secrets.dat does not use v2 DPAPI container prefix GLDPAPI2 (got %d bytes)", cd.role, len(raw))
					}
					if len(raw) < 64 {
						t.Fatalf("%s secrets.dat suspiciously small (%d bytes)", cd.role, len(raw))
					}
					for _, n := range secretNeedles {
						if bytes.Contains(raw, []byte(n)) {
							t.Fatalf("%s secrets.dat contains plaintext secret/payload %q", cd.role, n)
						}
					}
					if bytes.Contains(raw, []byte("glhost_")) || bytes.Contains(raw, []byte("GLI2-")) {
						t.Fatalf("%s secrets.dat contains plaintext host key prefix or invite code", cd.role)
					}
				} else {
					info, ierr := os.Stat(path)
					if ierr != nil {
						t.Fatalf("%s secrets.json stat: %v", cd.role, ierr)
					}
					if perm := info.Mode().Perm(); perm != 0o600 {
						t.Fatalf("%s secrets.json (test-only fallback) perm = %04o, want 0600", cd.role, perm)
					}
					if !bytes.HasPrefix(raw, []byte("GLFILE1\n")) {
						t.Fatalf("%s secrets.json (test-only fallback) lacks GLFILE1 magic header", cd.role)
					}
					t.Logf("%s secrets.json: test-only file-test-fallback container on %s (backend=%s, mode=0600, GLFILE1 magic, %d bytes); plaintext inside is by design for automated tests only and is NOT reported as a product secret leak", cd.role, runtime.GOOS, backend, len(raw))
				}
				continue
			}
			checkedOthers++
			for _, n := range secretNeedles {
				if bytes.Contains(raw, []byte(n)) {
					t.Fatalf("%s client file %s contains plaintext secret/payload %q", cd.role, e.Name(), n)
				}
			}
			if strings.Contains(string(raw), "glhost_") {
				t.Fatalf("%s client non-secret file %s contains host key prefix", cd.role, e.Name())
			}
		}
		if !foundStore {
			t.Fatalf("%s client data dir missing required secret store file %s for backend %q", cd.role, wantSecretFile, backend)
		}
		t.Logf("%s client data dir verified: backend=%s secret store=%s, %d other file(s) free of plaintext secrets/payload", cd.role, backend, wantSecretFile, checkedOthers)
	}

	// 4) 仓库根目录仍未出现运行期生成的 secrets/state 文件（本次测试的数据均在系统临时目录）。
	for _, rel := range []string{"secrets.dat", "secrets.json", "state.json", "server.json", "client.json", "desktop.json", "certs/server.key.pem", "data/state.json"} {
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); serr == nil {
			t.Fatalf("runtime artifact %s appeared inside repository root", rel)
		}
	}
}

// TestQA10_DeployStaticReview 对 Dockerfile / docker-compose.yml / systemd unit / 示例配置做静态审查（不实际构建/运行 Docker）。
func TestQA10_DeployStaticReview(t *testing.T) {
	root := qaRepoRoot(t)
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	t.Run("dockerfile", func(t *testing.T) {
		df := read("deploy/Dockerfile")
		mustContain := []string{
			"# syntax=docker/dockerfile:1",
			"FROM golang:1.27.5-alpine AS build",
			"FROM gcr.io/distroless/static-debian12:nonroot",
			"ARG VERSION=0.2.0",
			"CGO_ENABLED=0 GOOS=linux",
			"go build -trimpath -ldflags=\"-s -w -X main.version=${VERSION}\" -o /out/gamelink-server ./cmd/gamelink-server",
			"USER 65532:65532",
			"WORKDIR /var/lib/gamelink",
			"COPY --from=build /out/gamelink-server /usr/local/bin/gamelink-server",
			"EXPOSE 8443/udp",
			"VOLUME [\"/var/lib/gamelink\"]",
			"ENTRYPOINT [\"/usr/local/bin/gamelink-server\"]",
			"CMD [\"run\"]",
			"HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3",
			"CMD [\"/usr/local/bin/gamelink-server\", \"healthcheck\"]",
		}
		for _, want := range mustContain {
			if !strings.Contains(df, want) {
				t.Fatalf("Dockerfile missing %q", want)
			}
		}
		// 构建阶段仅复制所需源码；不复制 desktop/client/tests/.git/凭据/私有文件。
		for _, forbidden := range []string{"COPY . ", "COPY --from=build /out/gamelink-server /usr/local/bin/gamelink-server\nUSER root", "USER root", "USER 0", "glhost_", "GLI2-", "PRIVATE KEY", "GLDPAPI", "deploy/data", "secrets"} {
			if strings.Contains(df, forbidden) {
				t.Fatalf("Dockerfile contains forbidden pattern %q", forbidden)
			}
		}
		for _, want := range []string{"COPY go.mod go.sum ./", "COPY pkg ./pkg", "COPY server ./server", "COPY cmd/gamelink-server ./cmd/gamelink-server"} {
			if !strings.Contains(df, want) {
				t.Fatalf("Dockerfile missing scoped COPY %q", want)
			}
		}
	})

	t.Run("compose", func(t *testing.T) {
		cp := read("deploy/docker-compose.yml")
		mustContain := []string{
			"services:", "gamelink-server:", "dockerfile: deploy/Dockerfile", "context: ..",
			"network_mode: host", "read_only: true", "user: \"65532:65532\"", "cap_drop:", "- ALL",
			"no-new-privileges:true", "tmpfs:", "- /tmp:size=1m,mode=1777", "- ./data:/var/lib/gamelink",
			"command: [\"run\"]", "test: [\"CMD\", \"/usr/local/bin/gamelink-server\", \"healthcheck\"]", "restart: unless-stopped",
			"init --listen 0.0.0.0:8443",
		}
		for _, want := range mustContain {
			if !strings.Contains(cp, want) {
				t.Fatalf("docker-compose.yml missing %q", want)
			}
		}
		for _, forbidden := range []string{"privileged: true", "cap_add:", "network_mode: bridge", "\"/var/run/docker.sock\"", "PRIVATE KEY", "GLDPAPI"} {
			if strings.Contains(cp, forbidden) {
				t.Fatalf("docker-compose.yml contains forbidden pattern %q", forbidden)
			}
		}
		if regexp.MustCompile(`glhost_[a-z0-9]{16,}`).MatchString(cp) {
			t.Fatal("docker-compose.yml contains a real-format host key literal")
		}
		// 端口映射不应出现在 host 网络配置中（非注释行）。
		for _, line := range strings.Split(cp, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "ports:") {
				t.Fatal("docker-compose.yml declares ports: while network_mode is host")
			}
		}
	})

	t.Run("systemd_unit", func(t *testing.T) {
		unit := read("deploy/gamelink-server.service")
		mustContain := []string{
			"[Unit]", "Description=Game Link Relay", "After=network-online.target", "Wants=network-online.target",
			"[Service]", "Type=exec", "User=gamelink", "Group=gamelink",
			"ExecStart=/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json",
			"Restart=on-failure", "RestartSec=3", "TimeoutStopSec=15", "KillSignal=SIGTERM",
			"AmbientCapabilities=CAP_NET_BIND_SERVICE", "CapabilityBoundingSet=CAP_NET_BIND_SERVICE",
			"NoNewPrivileges=true", "UMask=0077", "StateDirectory=gamelink", "StateDirectoryMode=0700",
			"ReadWritePaths=/var/lib/gamelink", "ProtectSystem=strict", "ProtectHome=true", "PrivateTmp=true",
			"PrivateDevices=true", "ProtectKernelTunables=true", "ProtectKernelModules=true", "ProtectControlGroups=true",
			"RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK", "RestrictNamespaces=true", "RestrictRealtime=true",
			"RestrictSUIDSGID=true", "LockPersonality=true", "MemoryDenyWriteExecute=true", "LimitNOFILE=65536",
			"[Install]", "WantedBy=multi-user.target",
		}
		for _, want := range mustContain {
			if !strings.Contains(unit, want) {
				t.Fatalf("systemd unit missing %q", want)
			}
		}
		for _, forbidden := range []string{"User=root", "Group=root", "Restart=always\n", "AmbientCapabilities=CAP_SYS_ADMIN", "ProtectSystem=no", "glhost_"} {
			if strings.Contains(unit, forbidden) {
				t.Fatalf("systemd unit contains forbidden pattern %q", forbidden)
			}
		}
		// 示例 unit 的 init 命令使用 v0.2 的 --state 绝对路径。
		if !strings.Contains(unit, "--state /var/lib/gamelink/state.json") || !strings.Contains(unit, "--listen 0.0.0.0:443") {
			t.Fatal("systemd unit init example missing v2 --state/--listen paths")
		}
	})

	t.Run("server_example_config_v2", func(t *testing.T) {
		raw := read("deploy/server.example.json")
		var top map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &top); err != nil {
			t.Fatalf("server.example.json is not valid JSON: %v", err)
		}
		var ver int
		if err := json.Unmarshal(top["version"], &ver); err != nil || ver != config.ConfigVersion {
			t.Fatalf("server.example.json version = %d (err=%v), want %d", ver, err, config.ConfigVersion)
		}
		// 占位公钥不得是合法 PublicKey、不得含建房密钥明文。
		var pub string
		_ = json.Unmarshal(top["host_public_key"], &pub)
		if _, perr := protocol.ParsePublicKey(pub); perr == nil {
			t.Fatalf("server.example.json host_public_key placeholder unexpectedly parses as a real public key")
		}
		if strings.Contains(raw, "glhost_") || strings.Contains(raw, "PRIVATE KEY") {
			t.Fatal("server.example.json contains a host key literal or private key")
		}
		// 直接用示例文件加载必须失败（占位公钥非法）。
		if _, lerr := config.LoadServer(filepath.Join(root, "deploy", "server.example.json")); lerr == nil {
			t.Fatal("config.LoadServer accepted placeholder example config")
		}
		// 用 init 风格生成的真实派生公钥替换占位符后必须通过且各字段等于默认值。
		hostKey, gerr := protocol.GenerateHostKey()
		if gerr != nil {
			t.Fatalf("GenerateHostKey: %v", gerr)
		}
		hraw, perr := protocol.ParseHostKey(hostKey)
		if perr != nil {
			t.Fatalf("ParseHostKey: %v", perr)
		}
		_, hpub := protocol.DeriveHostKeyPair(hraw)
		patched := string(raw)
		patched = replaceJSONStringField(t, patched, "host_public_key", protocol.PublicKeyFromEd25519(hpub).String())
		tmp := filepath.Join(t.TempDir(), "server.json")
		if err := os.WriteFile(tmp, []byte(patched), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, lerr := config.LoadServer(tmp)
		if lerr != nil {
			t.Fatalf("LoadServer(patched example): %v", lerr)
		}
		def := config.DefaultServerConfig()
		if cfg.Listen != def.Listen || cfg.MaxConnections != def.MaxConnections {
			t.Fatalf("example listen/max_connections = %q/%d, want defaults %q/%d", cfg.Listen, cfg.MaxConnections, def.Listen, def.MaxConnections)
		}
		if cfg.Limits != def.Limits {
			t.Fatalf("example limits != defaults: %+v vs %+v", cfg.Limits, def.Limits)
		}
		if cfg.RateLimits != def.RateLimits {
			t.Fatalf("example rate_limits != defaults: %+v vs %+v", cfg.RateLimits, def.RateLimits)
		}
		if cfg.LogLevel != "info" || cfg.ServerName != "Game Link Relay" {
			t.Fatalf("example log_level/server_name = %q/%q", cfg.LogLevel, cfg.ServerName)
		}
		if cfg.CertFile != "/etc/gamelink/certs/server.crt.pem" || cfg.KeyFile != "/etc/gamelink/certs/server.key.pem" || cfg.StateFile != "/var/lib/gamelink/state.json" {
			t.Fatalf("example paths = %q / %q / %q", cfg.CertFile, cfg.KeyFile, cfg.StateFile)
		}
		for _, want := range []string{"gamelink/2", "v0.2", "version=1", "state_file", "不兼容", "init", "8443", "443"} {
			if !strings.Contains(raw, want) {
				t.Fatalf("server.example.json _comment missing %q", want)
			}
		}
	})

	t.Run("version_metadata_v020", func(t *testing.T) {
		var wails struct {
			Info struct {
				ProductVersion string `json:"productVersion"`
			} `json:"info"`
		}
		if err := json.Unmarshal([]byte(read("desktop/wails.json")), &wails); err != nil || wails.Info.ProductVersion != "0.2.0" {
			t.Fatalf("desktop/wails.json productVersion = %q err=%v, want 0.2.0", wails.Info.ProductVersion, err)
		}
		var info struct {
			Fixed struct {
				FileVersion    string `json:"file_version"`
				ProductVersion string `json:"product_version"`
			} `json:"fixed"`
			Info map[string]map[string]string `json:"info"`
		}
		if err := json.Unmarshal([]byte(read("desktop/build/windows/info.json")), &info); err != nil {
			t.Fatalf("parse desktop/build/windows/info.json: %v", err)
		}
		if info.Fixed.FileVersion != "0.2.0.0" || info.Fixed.ProductVersion != "0.2.0.0" {
			t.Fatalf("info.json fixed versions = %q/%q, want 0.2.0.0", info.Fixed.FileVersion, info.Fixed.ProductVersion)
		}
		for _, lang := range []string{"0804", "0409"} {
			if info.Info[lang]["ProductVersion"] != "0.2.0" || info.Info[lang]["FileVersion"] != "0.2.0" {
				t.Fatalf("info.json %s versions = %q/%q, want 0.2.0", lang, info.Info[lang]["ProductVersion"], info.Info[lang]["FileVersion"])
			}
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal([]byte(read("desktop/frontend/package.json")), &pkg); err != nil || pkg.Version != "0.2.0" {
			t.Fatalf("desktop/frontend/package.json version = %q err=%v, want 0.2.0", pkg.Version, err)
		}
	})

	t.Run("docker_runtime_availability", func(t *testing.T) {
		if p, err := exec.LookPath("docker"); err != nil {
			t.Logf("DOCKER-UNAVAILABLE: docker CLI not found on this host; image build/run, compose up, healthcheck and Linux runtime behavior are NOT executed here (documented verification boundary): %v", err)
			return
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, p, "version", "--format", "{{.Server.Version}}").CombinedOutput()
			if err != nil {
				t.Logf("DOCKER-DAEMON-UNAVAILABLE: docker CLI present at %s but daemon not reachable; image build/run NOT executed here (documented boundary): %v (%s)", p, err, strings.TrimSpace(string(out)))
				return
			}
			t.Logf("docker daemon reachable (server %s); building/running the image is left to the deployment verification stage on a Linux host", strings.TrimSpace(string(out)))
		}
	})
}

// replaceJSONStringField 替换 JSON 对象顶层某字符串字段的值（保持其余字节不变），用于把示例占位公钥替换为真实派生公钥。
func replaceJSONStringField(t *testing.T, raw, key, newValue string) string {
	t.Helper()
	re := regexp.MustCompile(`("` + regexp.QuoteMeta(key) + `"\s*:\s*")([^"]*)(")`)
	loc := re.FindStringSubmatchIndex(raw)
	if loc == nil {
		t.Fatalf("JSON field %q not found", key)
	}
	return raw[:loc[4]] + newValue + raw[loc[5]:]
}

var _ = transport.ErrFingerprintMismatch
var _ = invite.ErrUnsupportedVersion
