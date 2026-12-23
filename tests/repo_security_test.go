package tests

import (
	"bytes"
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
	"github.com/game-link/game-link/pkg/protocol"
)

// qaScannerSelfFiles 是扫描器自身/扫描报告文件：它们必然包含用于检测的模式字面量或脱敏摘录，不参与文本扫描。
var qaScannerSelfFiles = map[string]bool{
	"tests/repo_security_test.go": true,
	"tests/QA-REPORT.md":          true,
	"tests/scan-repo.ps1":         true,
}

// syntheticInviteVector 是 docs/protocol.md「已知答案向量」与 pkg/invite、桌面 Mock 共用的合成邀请码：
// 其 invite_key 为 0x40..0x5f、network_id 为 0xa0..、server_address 为 RFC 示例域名，仅用于格式核对，
// 不是任何真实服务器的凭据。扫描时只放行这一个精确字面量，其它任何 GLI1 邀请码都视为疑似真实凭据。
const syntheticInviteVector = "GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1ydb4-agc44-c"

// desktopMockInviteVector 是桌面前端 Mock 编解码测试（desktop/frontend/src/api/mock/invite-codec.test.ts）
// 的合成标准答案向量：server_address=relay.example.com:443、fingerprint=00..1f、network_id=0x20..、invite_key=0x30..，
// 同样是构造出来的格式核对数据（不参与真实连接），允许出现在仓库中。
const desktopMockInviteVector = "GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyyb-yeboe-begyh-ry1no-mbogo-hdaon-rjbgf-yinam-toge4-dcqb4-8o9ry-o1re3-rrwun-qkbjf-ei1am-jqfha-dnctu-go4uc-p3a8r-7dsxb-78a9w-yokne-pnrkt-18jbr-ww14c-ji8r6-yyyyy-ygsmd-hwbco-hxqto-a"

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
func qaCandidateFiles(t *testing.T, root string) []string {
	t.Helper()
	if git, err := exec.LookPath("git"); err == nil {
		out, gerr := exec.Command(git, "-C", root, "ls-files", "-co", "--exclude-standard", "-z").Output()
		if gerr == nil {
			parts := strings.Split(string(out), "\x00")
			var files []string
			for _, p := range parts {
				if p != "" {
					files = append(files, filepath.ToSlash(p))
				}
			}
			sort.Strings(files)
			return files
		}
	}
	// 回退：无 git 时手工遍历并跳过已知忽略目录。
	skipDirs := map[string]bool{".git": true, ".tools": true, ".agent-teams": true, "node_modules": true, "dist": true, "bin": true, ".gocache": true, ".gopath": true}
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
	// UTF-16LE（Windows 资源中常见）。
	u := utf16.Encode([]rune(needle))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return bytes.Contains(hay, b)
}

// TestQA09_RepositoryHygieneAndSecretScan 对应验收项 (9)：
// 仓库（已跟踪 + 未忽略的新文件）不含真实服务器地址、真实密钥/邀请码、私钥、日志、运行态数据、
// 本机绝对路径或本机用户名；截图/图标等二进制也未嵌入本机路径。
func TestQA09_RepositoryHygieneAndSecretScan(t *testing.T) {
	root := qaRepoRoot(t)
	files := qaCandidateFiles(t, root)
	if len(files) < 80 {
		t.Fatalf("suspiciously few repository candidates (%d); scan cannot be trusted", len(files))
	}
	// 自检：本文件中的合成向量常量必须与 pkg/invite/invite_test.go 的 knownVector 完全一致（防止放行列表写错）。
	if invTest, rerr := os.ReadFile(filepath.Join(root, "pkg", "invite", "invite_test.go")); rerr == nil {
		if m := regexp.MustCompile(`const knownVector = "([^"]+)"`).FindSubmatch(invTest); m != nil {
			if string(m[1]) != syntheticInviteVector {
				t.Fatalf("syntheticInviteVector constant drifted from pkg/invite knownVector (len %d vs %d)", len(syntheticInviteVector), len(m[1]))
			}
		}
	}

	// ---- 1) 文件类型卫生：不得有可执行文件、密钥/证书、日志、数据库、运行态数据或非示例 JSON ----
	forbiddenExt := map[string]bool{
		".exe": true, ".dll": true, ".so": true, ".dylib": true, ".msi": true, ".dmg": true, ".appimage": true,
		".zip": true, ".gz": true, ".7z": true, ".tar": true,
		".log": true, ".db": true, ".sqlite": true, ".sqlite3": true,
		".pem": true, ".key": true, ".crt": true, ".cer": true, ".p12": true, ".pfx": true, ".kdbx": true,
		".dat": true, ".prof": true, ".out": true, ".coverprofile": true, ".env": true,
	}
	forbiddenNames := map[string]bool{"secrets.dat": true, "secrets.json": true, "state.json": true, "server.json": true, "client.json": true, "desktop.json": true, "config.json": true, "server.key": true, "server.crt": true}
	allowedJSON := map[string]bool{
		"desktop/build/windows/info.json":    true,
		"desktop/frontend/package.json":      true,
		"desktop/frontend/package-lock.json": true,
		"desktop/frontend/tsconfig.json":     true,
		"desktop/wails.json":                 true,
		"deploy/server.example.json":         true,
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
	// 本机路径/用户名模式（正则字面量本身不会匹配自身文本）。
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
		{"DPAPI ciphertext", regexp.MustCompile(`GLDPAPI1[A-Za-z0-9+/=]{16,}`)},
		{"private key PEM", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
		{"invite code", regexp.MustCompile(`GLI1-[a-z0-9]{5}(?:-[a-z0-9]{5}){6,}`)},
	}
	ipRe := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	textScanned, binaryScanned := 0, 0
	syntheticVectorHits := 0
	distinctIPs := map[string]bool{}
	// 测试用占位地址 / Windows 版本资源固定版本号（v0.1.0 的 0.1.0.0、v0.1.1 的 0.1.1.0；后者只是版本号，不是公网 IPv4）。
	allowedSpecialIPs := map[string]bool{"1.2.3.4": true, "0.1.0.0": true, "0.1.1.0": true, "6.0.0.0": true}

	for _, rel := range files {
		if qaScannerSelfFiles[rel] {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		ext := strings.ToLower(filepath.Ext(rel))
		if ext == ".png" || ext == ".ico" {
			// 二进制图像：检查是否嵌入本机路径/用户名/密钥标记（ASCII 与 UTF-16LE）。
			raw, err := os.ReadFile(abs)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			binaryScanned++
			for _, marker := range []string{`C:\Users`, `C:/Users`, `Desktop\Work`, workMark, userDigits, `AppData\Roaming`, `AppData\Local`, "glhost_", "GLDPAPI1", "PRIVATE KEY"} {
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
				textFindings = append(textFindings, rel+":"+itoa(line)+": local path/username marker "+re.String())
			}
		}
		for _, sr := range secretRes {
			for _, loc := range sr.re.FindAllStringIndex(text, -1) {
				line := 1 + strings.Count(text[:loc[0]], "\n")
				val := text[loc[0]:loc[1]]
				// 邀请码正则只匹配到倒数第二组（末组不足 5 字符）；命中值必须是已知合成向量的前缀。
				if sr.name == "invite code" && (strings.HasPrefix(syntheticInviteVector, val) || strings.HasPrefix(desktopMockInviteVector, val)) {
					syntheticVectorHits++
					continue
				}
				textFindings = append(textFindings, rel+":"+itoa(line)+": "+sr.name+" pattern (len "+itoa(len(val))+")")
			}
		}
		for _, ipStr := range ipRe.FindAllString(text, -1) {
			distinctIPs[ipStr] = true
			addr, perr := netip.ParseAddr(ipStr)
			if perr != nil {
				continue // 例如 127.77.999.1 之类的非法测试输入，不是可路由地址
			}
			if addr.IsLoopback() || addr.IsUnspecified() || addr.IsPrivate() || allowedSpecialIPs[ipStr] || qaIsDocRange(addr) {
				continue
			}
			line := 1 + strings.Count(text[:strings.Index(text, ipStr)], "\n")
			textFindings = append(textFindings, rel+":"+itoa(line)+": non-example public IPv4 "+ipStr)
		}
	}
	if syntheticVectorHits != 3 {
		textFindings = append(textFindings, "expected exactly 3 occurrences of the documented synthetic invite vector (docs/protocol.md, pkg/invite/invite_test.go, desktop mock test); got "+itoa(syntheticVectorHits))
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
	for _, want := range []string{".tools/", ".agent-teams/", "dist/", "*.exe", "node_modules/", "*.log", "*.pem", "*.key", "*.local.json", "desktop/frontend/dist/"} {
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

	t.Logf("repo hygiene scan: candidates=%d textScanned=%d binaryScanned=%d syntheticInviteVectorHits=%d distinctIPv4Seen=%d (all loopback/RFC1918/RFC5737/doc-example/placeholder)", len(files), textScanned, binaryScanned, syntheticVectorHits, len(distinctIPs))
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

// TestQA09_RuntimeArtifactsContainNoKeys 对应验收项 (9) 的运行产物侧：
// 本测试运行期生成的真实密钥/邀请码/证书绝不出现在仓库目录内（临时目录之外），
// 服务端日志与配置文件仅含非敏感数据。
func TestQA09_RuntimeArtifactsContainNoKeys(t *testing.T) {
	root := qaRepoRoot(t)
	env := newRelayEnv(t, relayOptions{logBuf: &syncBuffer{}, logLevel: slog.LevelDebug}) // 捕获全部 debug 级日志
	echo := startTCPTaggedEcho(t, "LOGS")
	ext := freeTCPPortEverywhere(t)
	host := newHost(t, env, "qa9-logs")
	host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: ext})
	inv := host.invite(0)
	member := newMemberAtSlot(t, env, 1, inv.Code, "qa9-member")
	waitListening(t, member.m, member.nid, "tcp", ext, 6*time.Second)
	// 触发一轮真实流量（回显载荷带唯一标记）。
	marker := "qa9-relay-payload-marker-7f3c1d"
	c, err := dialTCP(t, memberTCPAddr(t, member.net, ext), 3*time.Second)
	if err != nil {
		t.Fatalf("dial member loopback: %v", err)
	}
	if b := readLine(t, c, 3*time.Second); b != "LOGS" {
		t.Fatalf("banner = %q", b)
	}
	if got := tcpEchoRoundTrip(t, c, []byte(marker), 5*time.Second); string(got) != marker {
		t.Fatalf("echo = %q", got)
	}
	_ = c.Close()

	// 1) 服务端日志（debug 级全量）不含：建房密钥、邀请密钥、设备种子、邀请码、回显载荷明文、任何证书私钥。
	logs := env.logBuf.String()
	if logs == "" {
		t.Fatal("expected captured server logs, got empty buffer")
	}
	decoded := decodeInvite(t, inv.Code)
	inviteKeyHex := strings.ToLower(decoded.InviteKey.String())
	hostKeyMaterial := strings.TrimPrefix(env.hostKey, protocol.HostKeyPrefix)
	for name, secret := range map[string]string{
		"host key":            env.hostKey,
		"host key material":   hostKeyMaterial,
		"invite key hex":      inviteKeyHex,
		"invite code":         inv.Code,
		"relay payload":       marker,
		"private key marker":  "PRIVATE KEY",
		"dpapi prefix":        "GLDPAPI1",
		"certificate PEM tag": "BEGIN CERTIFICATE",
	} {
		if secret != "" && strings.Contains(logs, secret) {
			t.Fatalf("server log leaked %s", name)
		}
	}
	t.Logf("captured server debug logs: %d bytes, no host/invite key, payload or private key markers", len(logs))

	// 2) 服务端 state_file 仅含元数据：邀请哈希/成员公钥/服务，不含任何明文密钥或载荷。
	stateBytes, rerr := os.ReadFile(env.stateFilePath())
	if rerr != nil {
		t.Fatalf("read state_file: %v", rerr)
	}
	stateText := string(stateBytes)
	for name, secret := range map[string]string{
		"host key":           env.hostKey,
		"host key material":  hostKeyMaterial,
		"invite key hex":     inviteKeyHex,
		"invite code":        inv.Code,
		"relay payload":      marker,
		"private key marker": "PRIVATE KEY",
	} {
		if strings.Contains(stateText, secret) {
			t.Fatalf("server state_file leaked %s", name)
		}
	}
	if !strings.Contains(stateText, decoded.InviteKey.Hash().String()) {
		t.Fatal("state_file missing invite hash metadata")
	}

	// 3) 客户端数据目录：密钥存储文件按平台/密钥后端语义检查；配置/日志/状态等其它文件
	//    仍不得出现任何明文密钥、邀请码或回显载荷。
	//
	// 与 client/secret_windows.go、client/secret_other.go 及 docs/development.md 对齐：
	//   - Windows（唯一面向用户的产品路径）：密钥存储后端必须是 "dpapi"，敏感文件必须是
	//     secrets.dat = "GLDPAPI1" || DPAPI 密文，长度 >= 64，不含任何明文；Windows 上不得出现
	//     测试回退文件 secrets.json（若出现即视为错误回退/明文泄漏风险，直接失败）。
	//   - 非 Windows（仅自动化测试）：核心没有 DPAPI，唯一可用的是后端名 "file-test-fallback" 的
	//     测试专用回退容器 secrets.json，权限必须为 0600，内容以 "GLFILE1\n" 魔数开头后接明文 JSON。
	//     这是 client/secret_other.go 明确声明“仅用于自动化测试、不是生产级密钥保护”的明文容器，
	//     因此这里只验证它确实是该受限测试回退（后端名、文件名、0600、魔数、非 Windows），不把其中的
	//     明文误报为产品泄漏；同一目录的 config.json/state.json 等其它文件仍逐字节禁止明文。
	secretNeedles := []string{env.hostKey, inviteKeyHex, inv.Code, marker}
	isWindows := runtime.GOOS == "windows"
	type clientDataDir struct {
		role string
		dir  string
		mgr  *client.Manager
	}
	for _, cd := range []clientDataDir{
		{role: "host", dir: host.dir, mgr: host.m},
		{role: "member", dir: member.m.DataDir(), mgr: member.m},
	} {
		backend := cd.mgr.SecretStoreName()
		wantBackend := "file-test-fallback"
		wantSecretFile := "secrets.json"
		otherSecretFile := "secrets.dat"
		if isWindows {
			wantBackend = "dpapi"
			wantSecretFile = "secrets.dat"
			otherSecretFile = "secrets.json"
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
				t.Fatalf("%s client data dir contains unexpected secret store file %s for backend %q on %s (only the platform-appropriate store is allowed: DPAPI secrets.dat on Windows; test-only secrets.json on non-Windows)", cd.role, otherSecretFile, backend, runtime.GOOS)
			}
			if e.Name() == wantSecretFile {
				foundStore = true
				if isWindows {
					// Windows 产品断言保持严格，不放宽：必须是 GLDPAPI1 前缀的真实 DPAPI 密文且不含明文。
					if !bytes.HasPrefix(raw, []byte("GLDPAPI1")) {
						t.Fatalf("%s secrets.dat does not use DPAPI container prefix (got %d bytes)", cd.role, len(raw))
					}
					if len(raw) < 64 {
						t.Fatalf("%s secrets.dat suspiciously small (%d bytes)", cd.role, len(raw))
					}
					for _, n := range secretNeedles {
						if bytes.Contains(raw, []byte(n)) {
							t.Fatalf("%s secrets.dat contains plaintext secret/payload %q", cd.role, n)
						}
					}
				} else {
					// 非 Windows：仅测试回退容器。检查 0600 权限、GLFILE1 魔数与后端语义；
					// 其中的明文是测试回退的既定行为（非产品保护），不在此误报为产品明文泄漏。
					info, ierr := os.Stat(path)
					if ierr != nil {
						t.Fatalf("%s secrets.json stat: %v", cd.role, ierr)
					}
					if perm := info.Mode().Perm(); perm != 0o600 {
						t.Fatalf("%s secrets.json (test-only file-test-fallback container) perm = %04o, want 0600", cd.role, perm)
					}
					if !bytes.HasPrefix(raw, []byte("GLFILE1\n")) {
						t.Fatalf("%s secrets.json (test-only file-test-fallback container) lacks GLFILE1 magic header", cd.role)
					}
					t.Logf("%s secrets.json: test-only file-test-fallback container on %s (backend=%s, mode=0600, GLFILE1 magic, %d bytes); plaintext inside is by design for automated tests only and is NOT reported as a product secret leak", cd.role, runtime.GOOS, backend, len(raw))
				}
				continue
			}
			// 其它任何文件（config.json、state.json 等）：仍严格禁止明文密钥/邀请码/载荷与建房密钥前缀。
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
			t.Fatalf("%s client data dir %s missing required secret store file %s for backend %q on %s", cd.role, cd.dir, wantSecretFile, backend, runtime.GOOS)
		}
		t.Logf("%s client data dir verified: backend=%s secret store=%s, %d other file(s) free of plaintext secrets/payload", cd.role, backend, wantSecretFile, checkedOthers)
	}

	// 4) 仓库根目录仍未出现运行期生成的 secrets/state 文件（本次测试的数据均在系统临时目录）。
	for _, rel := range []string{"secrets.dat", "secrets.json", "state.json", "server.json", "client.json", "certs/server.key.pem", "data/state.json"} {
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); serr == nil {
			t.Fatalf("runtime artifact %s appeared inside repository root", rel)
		}
	}
}
