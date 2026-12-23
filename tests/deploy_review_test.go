package tests

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// dockerfileLogicalLines 合并 Dockerfile 的续行（反斜杠结尾）并跳过注释/空行，返回每条逻辑指令。
func dockerfileLogicalLines(text string) []string {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	var cur strings.Builder
	for _, ln := range raw {
		trimmed := strings.TrimSpace(ln)
		if cur.Len() == 0 && (trimmed == "" || strings.HasPrefix(trimmed, "#")) {
			continue
		}
		if strings.HasSuffix(trimmed, "\\") {
			cur.WriteString(strings.TrimSuffix(trimmed, "\\"))
			cur.WriteString(" ")
			continue
		}
		cur.WriteString(trimmed)
		out = append(out, strings.TrimSpace(cur.String()))
		cur.Reset()
	}
	if cur.Len() > 0 {
		out = append(out, strings.TrimSpace(cur.String()))
	}
	return out
}

func jsonStringArray(t *testing.T, s string) []string {
	t.Helper()
	var arr []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(s)), &arr); err != nil {
		t.Fatalf("not a valid JSON string array: %q (%v)", s, err)
	}
	return arr
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func toStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
}

// TestQA10_DeployManifestsStaticReview 对应验收项 (10)：Dockerfile / docker-compose.yml / systemd unit /
// 示例配置的语法与安全基线静态审查（本机无 Docker，仅静态审查 + PyYAML 语法解析；未实跑容器）。
func TestQA10_DeployManifestsStaticReview(t *testing.T) {
	root := qaRepoRoot(t)

	// ---------- Dockerfile ----------
	t.Run("dockerfile", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "deploy", "Dockerfile"))
		if err != nil {
			t.Fatalf("read deploy/Dockerfile: %v", err)
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !strings.HasPrefix(text, "# syntax=docker/dockerfile:1") {
			t.Fatal("Dockerfile missing BuildKit syntax directive")
		}
		lines := dockerfileLogicalLines(text)
		known := map[string]bool{"FROM": true, "WORKDIR": true, "COPY": true, "RUN": true, "ARG": true, "ENV": true, "USER": true, "EXPOSE": true, "VOLUME": true, "ENTRYPOINT": true, "CMD": true, "HEALTHCHECK": true, "LABEL": true, "ADD": true, "SHELL": true, "STOPSIGNAL": true}
		var froms []string
		stage := -1
		final := map[string]string{}        // 最终阶段中出现的单值指令
		finalLists := map[string][]string{} // 最终阶段的 JSON 数组指令
		var finalExposes []string           // 最终阶段的所有 EXPOSE（逐条断言，避免后一条掩盖前一条）
		var buildRun strings.Builder
		var copyInstructions []string
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			kw := strings.ToUpper(fields[0])
			if !known[kw] {
				t.Fatalf("Dockerfile: unknown/unsupported instruction %q in line %q", kw, line)
			}
			rest := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			switch kw {
			case "FROM":
				froms = append(froms, rest)
				stage++
			case "RUN":
				if stage == 0 {
					buildRun.WriteString(rest)
					buildRun.WriteString("\n")
				}
			case "COPY":
				copyInstructions = append(copyInstructions, rest)
			case "USER", "WORKDIR", "STOPSIGNAL":
				if stage == len(froms)-1 || kw == "USER" && stage >= 0 {
					final[kw] = rest
					if kw == "USER" && stage >= 0 && stage != len(froms)-1 && rest == "root" {
						t.Fatalf("build stage switches to root explicitly: %q", line)
					}
				}
			case "EXPOSE":
				if stage == len(froms)-1 {
					finalExposes = append(finalExposes, rest)
				}
			case "ENTRYPOINT", "CMD":
				if stage == len(froms)-1 {
					if !strings.HasPrefix(rest, "[") {
						t.Fatalf("%s in final stage must use exec-form JSON array (no shell in distroless): %q", kw, line)
					}
					finalLists[kw] = jsonStringArray(t, rest)
				}
			case "VOLUME":
				if stage == len(froms)-1 {
					finalLists[kw] = jsonStringArray(t, rest)
				}
			case "HEALTHCHECK":
				if stage == len(froms)-1 {
					idx := strings.Index(rest, " CMD ")
					if idx < 0 {
						t.Fatalf("HEALTHCHECK missing CMD: %q", line)
					}
					opts := strings.TrimSpace(rest[:idx])
					if !strings.HasPrefix(rest[idx+5:], "[") {
						t.Fatalf("HEALTHCHECK must use exec form JSON array in distroless image: %q", line)
					}
					finalLists["HEALTHCHECK"] = jsonStringArray(t, rest[idx+5:])
					final["HEALTHCHECK_OPTS"] = opts
				}
			}
		}
		if len(froms) != 2 {
			t.Fatalf("Dockerfile must be multi-stage with exactly 2 FROM stages, got %d: %v", len(froms), froms)
		}
		if froms[0] != "golang:1.27.5-alpine AS build" {
			t.Fatalf("unexpected build stage image: %q", froms[0])
		}
		if froms[1] != "gcr.io/distroless/static-debian12:nonroot" {
			t.Fatalf("unexpected runtime stage image: %q", froms[1])
		}
		// v0.1.1：生效的 ARG VERSION 默认值必须恰好是 0.1.1（旧的 0.1.0 不再允许）。
		var versionDefaults []string
		for _, line := range lines {
			if strings.HasPrefix(strings.ToUpper(line), "ARG VERSION=") {
				versionDefaults = append(versionDefaults, strings.TrimSpace(line[len("ARG VERSION="):]))
			}
		}
		if len(versionDefaults) != 1 || versionDefaults[0] != "0.1.1" {
			t.Fatalf("Dockerfile ARG VERSION defaults = %v, want exactly [0.1.1]", versionDefaults)
		}
		runText := buildRun.String()
		for _, want := range []string{"CGO_ENABLED=0", "GOOS=linux", "-trimpath", "-s -w", "-X main.version=${VERSION}", "./cmd/gamelink-server", "-o /out/gamelink-server"} {
			if !strings.Contains(runText, want) && !strings.Contains(text, want) {
				t.Fatalf("Dockerfile build flags missing %q", want)
			}
		}
		// COPY 只允许精确的最小集合；不得 COPY 整个上下文（防止把 .env/密钥/本地数据送入构建层）。
		wantCopies := map[string]bool{
			"go.mod go.sum ./": true,
			"pkg ./pkg":        true,
			"server ./server":  true,
			"cmd/gamelink-server ./cmd/gamelink-server":                        true,
			"--from=build /out/gamelink-server /usr/local/bin/gamelink-server": true,
		}
		for _, c := range copyInstructions {
			if !wantCopies[c] {
				t.Fatalf("Dockerfile COPY instruction not in minimal allowlist: %q", c)
			}
		}
		if len(copyInstructions) != 5 {
			t.Fatalf("Dockerfile COPY count = %d, want 5: %v", len(copyInstructions), copyInstructions)
		}
		if strings.Contains(text, "\nADD ") {
			t.Fatal("Dockerfile must not use ADD")
		}
		if final["USER"] != "65532:65532" {
			t.Fatalf("final stage USER = %q, want 65532:65532 (distroless nonroot)", final["USER"])
		}
		if final["WORKDIR"] != "/var/lib/gamelink" {
			t.Fatalf("final stage WORKDIR = %q", final["WORKDIR"])
		}
		// D1（v0.1.1）：Docker 默认部署以非 root(65532:65532) 且无额外 capability 运行，
		// 使用高位 UDP 端口 8443（由 init --listen 写入 server.json，run/healthcheck 读取同一配置）。
		// 最终阶段 EXPOSE 必须恰好是 8443/udp，生效指令不得再引用低端口 443，且文档化的 init 流程必须为 8443。
		if !sameStrings(finalExposes, []string{"8443/udp"}) {
			t.Fatalf("final stage EXPOSE = %v, want exactly [8443/udp] (no 443/udp low-port default)", finalExposes)
		}
		// 低端口 443（正则要求两侧非数字，避免把高位端口 8443 误判为 443）。
		lowPort443 := regexp.MustCompile(`(^|[^0-9])443([^0-9]|$)`)
		for _, line := range lines {
			if lowPort443.MatchString(line) {
				t.Fatalf("Dockerfile active instruction still references default low port 443: %q", line)
			}
		}
		if !strings.Contains(text, "init --listen 0.0.0.0:8443") {
			t.Fatal("Dockerfile docs missing mandatory Docker init flow: init --listen 0.0.0.0:8443")
		}
		if !strings.Contains(text, "127.0.0.1:8443") {
			t.Fatal("Dockerfile docs missing healthcheck loopback probe derived from Docker default listen 8443 (127.0.0.1:8443)")
		}
		if !sameStrings(finalLists["VOLUME"], []string{"/var/lib/gamelink"}) {
			t.Fatalf("VOLUME = %v", finalLists["VOLUME"])
		}
		if !sameStrings(finalLists["ENTRYPOINT"], []string{"/usr/local/bin/gamelink-server"}) {
			t.Fatalf("ENTRYPOINT = %v", finalLists["ENTRYPOINT"])
		}
		if !sameStrings(finalLists["CMD"], []string{"run"}) {
			t.Fatalf("CMD = %v", finalLists["CMD"])
		}
		if !sameStrings(finalLists["HEALTHCHECK"], []string{"/usr/local/bin/gamelink-server", "healthcheck"}) {
			t.Fatalf("HEALTHCHECK = %v", finalLists["HEALTHCHECK"])
		}
		for _, want := range []string{"--interval=30s", "--timeout=5s", "--start-period=5s", "--retries=3"} {
			if !strings.Contains(final["HEALTHCHECK_OPTS"], want) {
				t.Fatalf("HEALTHCHECK options missing %q: %q", want, final["HEALTHCHECK_OPTS"])
			}
		}
		lower := strings.ToLower(text)
		for _, bad := range []string{"--privileged", "chmod 777", "curl | sh", "wget | sh", "user root", "user 0:0"} {
			if strings.Contains(lower, bad) {
				t.Fatalf("Dockerfile contains insecure pattern %q", bad)
			}
		}
		t.Logf("Dockerfile static review OK: 2 stages, %d instructions, nonroot 65532, ARG VERSION=0.1.1, EXPOSE 8443/udp, init --listen 0.0.0.0:8443, exec-form healthcheck", len(lines))
	})

	// ---------- dockerignore 与数据卷占位 ----------
	t.Run("dockerignore_and_data_dir", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "deploy", "Dockerfile.dockerignore"))
		if err != nil {
			t.Fatalf("read Dockerfile.dockerignore: %v", err)
		}
		di := string(raw)
		for _, want := range []string{".tools", ".git", ".agent-teams", "desktop", "client", "cmd/gamelink-client", "docs", "tests", "deploy/data", "**/*.pem", "**/*.key", "**/*.log", "**/*.exe"} {
			if !strings.Contains(di, want) {
				t.Fatalf("Dockerfile.dockerignore missing exclusion %q", want)
			}
		}
		dg, err := os.ReadFile(filepath.Join(root, "deploy", "data", ".gitignore"))
		if err != nil {
			t.Fatalf("read deploy/data/.gitignore: %v", err)
		}
		lines := []string{}
		for _, ln := range strings.Split(strings.ReplaceAll(string(dg), "\r\n", "\n"), "\n") {
			ln = strings.TrimSpace(ln)
			if ln != "" && !strings.HasPrefix(ln, "#") {
				lines = append(lines, ln)
			}
		}
		if len(lines) != 2 || lines[0] != "*" || lines[1] != "!.gitignore" {
			t.Fatalf("deploy/data/.gitignore should ignore everything except itself; got %v", lines)
		}
		// 忽略语义必须用真实 git 规则验证，但源码归档/受控导出副本没有 .git，
		// 直接对源码根执行 `git -C root check-ignore` 会以 128 (not a git repository) 误报失败（Linux 实机报告 D2）。
		// 因此主验证始终在临时 git 仓库中进行：把源码树里同一份 deploy/data/.gitignore 原样放到临时仓库的
		// 相同相对路径，再用 git check-ignore 验证忽略集合与例外；若源码根自身是 git 工作树的顶层，
		// 再额外对真实工作树复核一次（归档副本没有 .git 时只跳过这次复核，不视为失败）。
		git, gerr := exec.LookPath("git")
		if gerr != nil {
			t.Log("git CLI not installed: semantic git check-ignore verification skipped (deploy/data/.gitignore rule text was asserted above)")
			return
		}
		gitEnv := qaIsolatedGitEnv(t)
		excludesFile := filepath.Join(t.TempDir(), "no-host-excludes")
		tmpRepo := t.TempDir()
		initCmd := exec.Command(git, "init", "-q", tmpRepo)
		initCmd.Env = gitEnv
		if out, ierr := initCmd.CombinedOutput(); ierr != nil {
			t.Fatalf("git init temporary repo: %v: %s", ierr, strings.TrimSpace(string(out)))
		}
		tmpDataDir := filepath.Join(tmpRepo, "deploy", "data")
		if merr := os.MkdirAll(tmpDataDir, 0o755); merr != nil {
			t.Fatalf("prepare temporary repo deploy/data: %v", merr)
		}
		if werr := os.WriteFile(filepath.Join(tmpDataDir, ".gitignore"), dg, 0o644); werr != nil {
			t.Fatalf("copy deploy/data/.gitignore into temporary repo: %v", werr)
		}
		verifyIgnoreRules := func(label, repoTop string) {
			t.Helper()
			for _, p := range []string{"deploy/data/server.json", "deploy/data/certs/server.key.pem", "deploy/data/data/state.json", "deploy/data/anything.txt", "deploy/data/secrets.dat", "deploy/data/secrets.json"} {
				if !qaGitCheckIgnore(t, git, gitEnv, excludesFile, repoTop, p) {
					t.Fatalf("%s: deploy/data/.gitignore does not ignore %s", label, p)
				}
			}
			// 例外：.gitignore 本身必须可被跟踪（不被忽略）。
			if qaGitCheckIgnore(t, git, gitEnv, excludesFile, repoTop, "deploy/data/.gitignore") {
				t.Fatalf("%s: deploy/data/.gitignore is itself ignored", label)
			}
			// 规则位于 deploy/data/ 内，不得误伤仓库其它文件。
			if qaGitCheckIgnore(t, git, gitEnv, excludesFile, repoTop, "deploy/Dockerfile") {
				t.Fatalf("%s: deploy/data/.gitignore unexpectedly ignores deploy/Dockerfile", label)
			}
		}
		verifyIgnoreRules("temporary git repo with copied deploy/data/.gitignore", tmpRepo)

		sourceGitTree := false
		topCmd := exec.Command(git, "-C", root, "rev-parse", "--show-toplevel")
		topCmd.Env = gitEnv
		if out, terr := topCmd.Output(); terr == nil {
			topAbs, aerr := filepath.Abs(strings.TrimSpace(string(out)))
			rootAbs, rerr := filepath.Abs(root)
			if aerr == nil && rerr == nil && strings.EqualFold(filepath.Clean(topAbs), filepath.Clean(rootAbs)) {
				verifyIgnoreRules("source git work tree", root)
				sourceGitTree = true
			}
		}
		if sourceGitTree {
			t.Log("deploy/data/.gitignore verified with git check-ignore in an isolated temporary repo and in the source git work tree")
		} else {
			t.Log("deploy/data/.gitignore verified with git check-ignore in an isolated temporary repo; source tree is not its own git work tree (source archive/export without .git), real-work-tree cross-check skipped by design")
		}
	})

	// ---------- docker-compose.yml ----------
	t.Run("compose_yaml", func(t *testing.T) {
		path := filepath.Join(root, "deploy", "docker-compose.yml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read docker-compose.yml: %v", err)
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		// 文本级必备加固项（即使 YAML 解析不可用也能给出结论）。
		// v0.1.1/D1：非 root 容器不再保留任何 capability，默认使用高位 UDP 8443；初始化必须以
		// `init --listen 0.0.0.0:8443` 把监听地址写入配置。因此不得出现 cap_add / NET_BIND_SERVICE。
		for _, want := range []string{
			"services:", "  gamelink-server:", "build:", "context: ..", "dockerfile: deploy/Dockerfile",
			"image: gamelink-server:local", "restart: unless-stopped", "network_mode: host", "read_only: true",
			`user: "65532:65532"`, "cap_drop:", "      - ALL",
			`- "no-new-privileges:true"`, "tmpfs:", "- /tmp:size=1m,mode=1777", "- ./data:/var/lib/gamelink",
			`command: ["run"]`, `test: ["CMD", "/usr/local/bin/gamelink-server", "healthcheck"]`,
			"docker compose run --rm gamelink-server init --listen 0.0.0.0:8443", "127.0.0.1:8443",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("docker-compose.yml missing required directive/docs %q", want)
			}
		}
		for _, bad := range []string{"privileged: true", "network_mode: bridge", "docker.sock", "pid: host", "ipc: host", "cap_add", "NET_BIND_SERVICE"} {
			if strings.Contains(text, bad) {
				t.Fatalf("docker-compose.yml contains forbidden directive/capability %q (Docker deployment must use unprivileged UDP 8443 with cap_drop ALL only)", bad)
			}
		}
		// 去掉整行注释后的生效配置不得包含额外 capability 授权、低端口 443 或 --listen 覆盖
		// （注释里可以解释为何不能绑定 443/如何改回；实际 YAML 指令不行）。
		lowPort443 := regexp.MustCompile(`(^|[^0-9])443([^0-9]|$)`)
		for _, ln := range strings.Split(text, "\n") {
			trim := strings.TrimSpace(ln)
			if trim == "" || strings.HasPrefix(trim, "#") {
				continue
			}
			for _, bad := range []string{"cap_add", "NET_BIND_SERVICE", "--listen"} {
				if strings.Contains(ln, bad) {
					t.Fatalf("docker-compose.yml effective (non-comment) directive contains forbidden %q: %q", bad, trim)
				}
			}
			if lowPort443.MatchString(ln) {
				t.Fatalf("docker-compose.yml effective (non-comment) directive references default low port 443: %q", trim)
			}
		}
		// 有 host 网络时不应再声明 ports 映射（避免误导/重复发布）。
		if regexpLineExists(text, `^\s+ports:\s*$`) {
			t.Fatal("docker-compose.yml declares ports mapping while using network_mode: host")
		}

		// 用 PyYAML（若可用）做真正的 YAML 语法解析与结构断言。
		py, pyErr := exec.LookPath("python")
		if pyErr != nil {
			py, pyErr = exec.LookPath("python3")
		}
		if pyErr != nil {
			t.Log("python not available; compose YAML syntax verified by directive checks only (PyYAML parse skipped)")
			return
		}
		if err := exec.Command(py, "-c", "import yaml").Run(); err != nil {
			t.Log("PyYAML not installed; compose YAML syntax verified by directive checks only (PyYAML parse skipped)")
			return
		}
		const script = "import json,sys,yaml\nwith open(sys.argv[1], encoding='utf-8') as f: doc = yaml.safe_load(f)\nprint(json.dumps(doc, ensure_ascii=False))"
		out, perr := exec.Command(py, "-c", script, path).Output()
		if perr != nil {
			t.Fatalf("docker-compose.yml is not valid YAML: %v", perr)
		}
		var doc map[string]any
		if jerr := json.Unmarshal(out, &doc); jerr != nil {
			t.Fatalf("PyYAML output not decodable: %v", jerr)
		}
		services, _ := doc["services"].(map[string]any)
		if len(services) != 1 {
			t.Fatalf("compose should define exactly one service, got %v", services)
		}
		svc, _ := services["gamelink-server"].(map[string]any)
		if svc == nil {
			t.Fatal("compose service gamelink-server not found")
		}
		checks := map[string]any{
			"network_mode": "host",
			"read_only":    true,
			"user":         "65532:65532",
			"image":        "gamelink-server:local",
			"restart":      "unless-stopped",
		}
		for k, want := range checks {
			if svc[k] != want {
				t.Fatalf("compose services.gamelink-server.%s = %v, want %v", k, svc[k], want)
			}
		}
		if !sameStrings(toStrings(svc["cap_drop"]), []string{"ALL"}) {
			t.Fatalf("compose cap_drop = %v, want [ALL]", svc["cap_drop"])
		}
		if v, has := svc["cap_add"]; has {
			t.Fatalf("compose must not grant extra capabilities via cap_add (got %v); non-root container uses unprivileged UDP port 8443 with cap_drop ALL only", v)
		}
		if v, has := svc["entrypoint"]; has {
			t.Fatalf("compose must not override entrypoint (got %v); image entrypoint + command [run] reads listen from server.json", v)
		}
		if !sameStrings(toStrings(svc["tmpfs"]), []string{"/tmp:size=1m,mode=1777"}) {
			t.Fatalf("compose tmpfs = %v, want [/tmp:size=1m,mode=1777]", svc["tmpfs"])
		}
		if !sameStrings(toStrings(svc["command"]), []string{"run"}) {
			t.Fatalf("compose command = %v, want [run]", svc["command"])
		}
		if !sameStrings(toStrings(svc["volumes"]), []string{"./data:/var/lib/gamelink"}) {
			t.Fatalf("compose volumes = %v", svc["volumes"])
		}
		secOpts := toStrings(svc["security_opt"])
		foundNNP := false
		for _, o := range secOpts {
			if o == "no-new-privileges:true" {
				foundNNP = true
			}
		}
		if !foundNNP {
			t.Fatalf("compose security_opt missing no-new-privileges:true: %v", secOpts)
		}
		hc, _ := svc["healthcheck"].(map[string]any)
		if hc == nil {
			t.Fatal("compose healthcheck missing")
		}
		if !sameStrings(toStrings(hc["test"]), []string{"CMD", "/usr/local/bin/gamelink-server", "healthcheck"}) {
			t.Fatalf("compose healthcheck.test = %v", hc["test"])
		}
		if _, has := svc["ports"]; has {
			t.Fatal("compose declares ports with network_mode: host")
		}
		if v, has := svc["privileged"]; has && v != false {
			t.Fatalf("compose privileged = %v", v)
		}
		build, _ := svc["build"].(map[string]any)
		if build["context"] != ".." || build["dockerfile"] != "deploy/Dockerfile" {
			t.Fatalf("compose build section unexpected: %v", build)
		}
		// 注释已被 YAML 解析器丢弃：生效的服务定义中不得残留 443 低端口默认、cap_add 或 NET_BIND_SERVICE。
		effectiveJSON, jerr := json.Marshal(svc)
		if jerr != nil {
			t.Fatalf("marshal parsed compose service: %v", jerr)
		}
		for _, bad := range []string{"cap_add", "NET_BIND_SERVICE"} {
			if strings.Contains(string(effectiveJSON), bad) {
				t.Fatalf("parsed compose service contains forbidden effective value %q: %s", bad, effectiveJSON)
			}
		}
		if lowPort443.MatchString(string(effectiveJSON)) {
			t.Fatalf("parsed compose service still references default low port 443: %s", effectiveJSON)
		}
		t.Log("compose YAML parsed with PyYAML and structure asserted (network_mode=host, nonroot 65532, read_only, cap_drop ALL only and no cap_add, no-new-privileges, tmpfs /tmp, single bind ./data, command [run], healthcheck exec; no effective 443 low-port default; documented init flow uses --listen 0.0.0.0:8443)")
	})

	// ---------- systemd unit ----------
	t.Run("systemd_unit", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "deploy", "gamelink-server.service"))
		if err != nil {
			t.Fatalf("read gamelink-server.service: %v", err)
		}
		sections := map[string]map[string][]string{}
		cur := ""
		for _, ln := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trim := strings.TrimSpace(ln)
			if trim == "" || strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, ";") {
				continue
			}
			if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") {
				cur = trim
				if sections[cur] == nil {
					sections[cur] = map[string][]string{}
				}
				continue
			}
			if cur == "" {
				t.Fatalf("systemd unit has content outside a section: %q", trim)
			}
			eq := strings.IndexByte(trim, '=')
			if eq <= 0 {
				t.Fatalf("systemd unit has malformed directive: %q", trim)
			}
			k, v := trim[:eq], trim[eq+1:]
			sections[cur][k] = append(sections[cur][k], v)
		}
		for _, sec := range []string{"[Unit]", "[Service]", "[Install]"} {
			if _, ok := sections[sec]; !ok {
				t.Fatalf("systemd unit missing section %s", sec)
			}
		}
		svc := sections["[Service]"]
		get := func(k string) string {
			if vs := svc[k]; len(vs) > 0 {
				return vs[len(vs)-1]
			}
			return ""
		}
		wants := map[string]string{
			"Type":                   "exec",
			"User":                   "gamelink",
			"Group":                  "gamelink",
			"ExecStart":              "/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json",
			"Restart":                "on-failure",
			"AmbientCapabilities":    "CAP_NET_BIND_SERVICE",
			"CapabilityBoundingSet":  "CAP_NET_BIND_SERVICE",
			"NoNewPrivileges":        "true",
			"UMask":                  "0077",
			"StateDirectory":         "gamelink",
			"StateDirectoryMode":     "0700",
			"ReadWritePaths":         "/var/lib/gamelink",
			"ProtectSystem":          "strict",
			"ProtectHome":            "true",
			"PrivateTmp":             "true",
			"PrivateDevices":         "true",
			"ProtectKernelTunables":  "true",
			"ProtectKernelModules":   "true",
			"ProtectControlGroups":   "true",
			"RestrictNamespaces":     "true",
			"RestrictRealtime":       "true",
			"RestrictSUIDSGID":       "true",
			"LockPersonality":        "true",
			"MemoryDenyWriteExecute": "true",
		}
		for k, want := range wants {
			if got := get(k); got != want {
				t.Fatalf("systemd [Service] %s = %q, want %q", k, got, want)
			}
		}
		if raf := get("RestrictAddressFamilies"); !strings.Contains(raf, "AF_INET") || !strings.Contains(raf, "AF_INET6") {
			t.Fatalf("RestrictAddressFamilies unexpected: %q", raf)
		}
		for _, k := range []string{"User", "Group"} {
			if strings.EqualFold(get(k), "root") || get(k) == "0" {
				t.Fatalf("systemd unit runs as root for %s", k)
			}
		}
		if want := "multi-user.target"; len(sections["[Install]"]["WantedBy"]) != 1 || sections["[Install]"]["WantedBy"][0] != want {
			t.Fatalf("systemd [Install] WantedBy = %v, want [%s]", sections["[Install]"]["WantedBy"], want)
		}
		if want := "network-online.target"; len(sections["[Unit]"]["After"]) != 1 || sections["[Unit]"]["After"][0] != want {
			t.Fatalf("systemd [Unit] After = %v, want [%s]", sections["[Unit]"]["After"], want)
		}
	})

	// ---------- server.example.json ----------
	t.Run("server_example_config_is_placeholder_not_runnable", func(t *testing.T) {
		path := filepath.Join(root, "deploy", "server.example.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read server.example.json: %v", err)
		}
		text := string(raw)
		if strings.Contains(text, "glhost_") || strings.Contains(text, "private_key") {
			t.Fatal("server.example.json must not mention or contain secret host key material")
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("server.example.json invalid JSON: %v", err)
		}
		if doc["version"] != float64(1) {
			t.Fatalf("example version = %v", doc["version"])
		}
		hpk, _ := doc["host_public_key"].(string)
		if !strings.Contains(hpk, "占位") && !strings.Contains(hpk, "placeholder") && !strings.Contains(hpk, "<") {
			t.Fatalf("host_public_key is not an obvious placeholder: %q", hpk)
		}
		if _, lerr := config.LoadServer(path); lerr == nil {
			t.Fatal("config.LoadServer accepted deploy/server.example.json as runnable config (placeholder must be rejected)")
		} else {
			t.Logf("placeholder example rejected by config.LoadServer as intended: %v", lerr)
		}
		// 替换占位公钥为随机生成的合法公钥后，其余字段必须构成合法服务端配置。
		hostKey, herr := protocol.GenerateHostKey()
		if herr != nil {
			t.Fatal(herr)
		}
		rawKey, perr := protocol.ParseHostKey(hostKey)
		if perr != nil {
			t.Fatal(perr)
		}
		pub := protocol.HostPublicKeyFromRaw(rawKey)
		doc["host_public_key"] = hex.EncodeToString(pub)
		patched, merr := json.MarshalIndent(doc, "", "  ")
		if merr != nil {
			t.Fatal(merr)
		}
		tmp := filepath.Join(t.TempDir(), "server.json")
		if werr := os.WriteFile(tmp, patched, 0o600); werr != nil {
			t.Fatal(werr)
		}
		loaded, lerr := config.LoadServer(tmp)
		if lerr != nil {
			t.Fatalf("example config with valid host_public_key rejected: %v", lerr)
		}
		if loaded.Listen != "0.0.0.0:443" || loaded.MaxConnections != 256 || loaded.StateFile != "/var/lib/gamelink/state.json" {
			t.Fatalf("example config key fields unexpected: listen=%q max=%d state=%q", loaded.Listen, loaded.MaxConnections, loaded.StateFile)
		}
		if err := loaded.Validate(); err != nil {
			t.Fatalf("example config Validate failed after placeholder replacement: %v", err)
		}
	})

	// ---------- Docker 可用性（诚实标注未实跑） ----------
	t.Run("docker_runtime_availability", func(t *testing.T) {
		if docker, err := exec.LookPath("docker"); err == nil {
			out, cerr := exec.Command(docker, "compose", "-f", filepath.Join(root, "deploy", "docker-compose.yml"), "config", "--quiet").CombinedOutput()
			if cerr != nil {
				t.Logf("docker CLI present at %s but `docker compose config` failed (daemon/plugin unavailable?): %v %s", docker, cerr, strings.TrimSpace(string(out)))
			} else {
				t.Logf("docker compose config --quiet succeeded")
			}
		} else {
			t.Log("Docker CLI not installed on this host: Dockerfile/compose/systemd were NOT built or run; review above is static syntax/structure analysis plus PyYAML parse only")
		}
	})
}

// regexpLineExists 返回文本中是否存在匹配给定正则的整行。
func regexpLineExists(text, pattern string) bool {
	re := regexp.MustCompile(pattern)
	for _, ln := range strings.Split(text, "\n") {
		if re.MatchString(ln) {
			return true
		}
	}
	return false
}

// qaIsolatedGitEnv 返回隔离宿主 git 配置的环境变量：禁用系统级配置，指向空的全局配置文件，
// 并使用全新的 XDG_CONFIG_HOME，避免宿主 ~/.config/git/ignore 等外部规则影响忽略语义结论。
func qaIsolatedGitEnv(t *testing.T) []string {
	t.Helper()
	iso := t.TempDir()
	globalCfg := filepath.Join(iso, "gitconfig")
	if err := os.WriteFile(globalCfg, nil, 0o600); err != nil {
		t.Fatalf("prepare isolated git config: %v", err)
	}
	// 只剔除会改变“仓库/配置来源”的变量；保留 GIT_EXEC_PATH 等 Git 运行所需变量。
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_COMMON_DIR": true, "GIT_INDEX_FILE": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_CONFIG": true, "GIT_CONFIG_PARAMETERS": true, "GIT_CONFIG_COUNT": true,
		"GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
		"XDG_CONFIG_HOME": true,
	}
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if drop[strings.ToUpper(name)] {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+globalCfg,
		"XDG_CONFIG_HOME="+filepath.Join(iso, "xdg"),
		"GIT_TERMINAL_PROMPT=0",
	)
}

// qaGitCheckIgnore 用真实 git 语义判断 relPath 是否被 repoTop 仓库的忽略规则命中：
// 返回 true 表示被忽略（退出码 0），false 表示明确不被忽略（退出码 1）。
// 其它退出码（例如 128：不是 git 仓库或配置损坏）直接判测试失败，绝不静默当作“未忽略”。
func qaGitCheckIgnore(t *testing.T, git string, env []string, excludesFile, repoTop, relPath string) bool {
	t.Helper()
	// core.excludesFile 指向不存在的隔离路径，排除宿主全局忽略文件的干扰。
	cmd := exec.Command(git, "-c", "core.excludesFile="+excludesFile, "-C", repoTop, "check-ignore", "-q", "--", relPath)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false
	}
	t.Fatalf("git check-ignore -q -- %s in %s failed unexpectedly: %v (output: %s)", relPath, repoTop, err, strings.TrimSpace(string(out)))
	return false
}
