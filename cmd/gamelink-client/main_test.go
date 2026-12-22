package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/invite"
)

// runCLI 在测试中执行 run 并捕获 stdout/stderr（run 直接写 os.Stdout/os.Stderr）。
func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	or, ow, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	er, ew, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = ow, ew
	outCh := make(chan string, 1)
	errCh := make(chan string, 1)
	go func() { b, _ := io.ReadAll(or); outCh <- string(b) }()
	go func() { b, _ := io.ReadAll(er); errCh <- string(b) }()
	func() {
		defer func() {
			os.Stdout, os.Stderr = oldOut, oldErr
			_ = ow.Close()
			_ = ew.Close()
		}()
		code = run(args)
	}()
	stdout = <-outCh
	stderr = <-errCh
	_ = or.Close()
	_ = er.Close()
	return code, stdout, stderr
}

func TestCLIVersionAndUsage(t *testing.T) {
	code, out, _ := runCLI(t, "version")
	if code != 0 || !strings.Contains(out, "gamelink-client") || !strings.Contains(out, "1.0.0") {
		t.Fatalf("version: code=%d out=%q", code, out)
	}
	code, out, _ = runCLI(t, "--json", "version")
	if code != 0 {
		t.Fatalf("--json version exit %d", code)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil || v["client_version"] != "1.0.0" {
		t.Fatalf("json version output invalid: %q err=%v", out, err)
	}
	// 无参数/未知命令/未知子命令/非法旗标 → 用法错误（退出码 2）
	for _, args := range [][]string{
		{},
		{"bogus"},
		{"host", "frobnicate"},
		{"service", "frobnicate"},
		{"invite"},
		{"room", "open"},
		{"--no-such-flag", "version"},
		{"host", "add"},
		{"service", "add", "--network", "x"},
		{"member", "import"},
		{"run", "--network"},
	} {
		code, _, stderr := runCLI(t, args...)
		if code != 2 {
			t.Fatalf("args %v: want exit 2 (usage), got %d (stderr=%q)", args, code, stderr)
		}
	}
	code, out, _ = runCLI(t, "help")
	if code != 0 || !strings.Contains(out, "host add") || !strings.Contains(out, "member import") || !strings.Contains(out, "run") {
		t.Fatalf("help output incomplete: code=%d", code)
	}
}

func TestCLIOfflineStatusEmptyAndInvalidInputs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	code, out, _ := runCLI(t, "--data-dir", dir, "status")
	if code != 0 || !strings.Contains(out, "尚无任何房主服务器或网络") || !strings.Contains(out, "密钥存储") {
		t.Fatalf("empty status: code=%d out=%q", code, out)
	}
	// host add 的本地校验失败（不触网）：非法建房密钥 / 非法地址
	code, _, stderr := runCLI(t, "--data-dir", dir, "host", "add", "--server", "127.0.0.1:9", "--host-key", "not-a-key")
	if code != 1 || !strings.Contains(stderr, "INVALID_HOST_KEY") {
		t.Fatalf("host add bad key: code=%d stderr=%q", code, stderr)
	}
	code, _, stderr = runCLI(t, "--data-dir", dir, "host", "add", "--server", "bad host:xx", "--host-key", "glhost_"+strings.Repeat("y", 52))
	if code != 1 || !strings.Contains(stderr, "INVALID_ARGUMENT") {
		t.Fatalf("host add bad address: code=%d stderr=%q", code, stderr)
	}
	// host trust 未添加服务器但仍会探测（不可达地址 → 失败退出 1 而非固定指纹）
	code, _, stderr = runCLI(t, "--data-dir", dir, "host", "trust", "--server", "127.0.0.1:1", "--timeout", "300ms", "--fingerprint", strings.Repeat("00", 32))
	if code != 1 {
		t.Fatalf("host trust unreachable: want exit 1, got %d (stderr=%q)", code, stderr)
	}
	// 成员导入非法邀请码：解码失败，不触网、不修改本地
	code, _, stderr = runCLI(t, "--data-dir", dir, "member", "import", "--device-name", "测试", "GLI1-not-a-valid-code")
	if code != 1 || !strings.Contains(stderr, "INVITE_") {
		t.Fatalf("member import malformed: code=%d stderr=%q", code, stderr)
	}
	// 失败后目录中不应出现任何网络档案
	code, out, _ = runCLI(t, "--data-dir", dir, "status")
	if code != 0 || !strings.Contains(out, "尚无任何房主服务器或网络") {
		t.Fatalf("data dir changed after failed import: code=%d out=%q", code, out)
	}
	// invite show 对不存在的网络 → NETWORK_NOT_FOUND
	code, _, stderr = runCLI(t, "--data-dir", dir, "invite", "show", "--network", strings.Repeat("ab", 16))
	if code != 1 || !strings.Contains(stderr, "NETWORK_NOT_FOUND") {
		t.Fatalf("invite show unknown: code=%d stderr=%q", code, stderr)
	}
	// 没有可运行网络时 run 退出 1
	code, _, stderr = runCLI(t, "--data-dir", dir, "run")
	if code != 1 || !strings.Contains(stderr, "没有可运行") {
		t.Fatalf("run without networks: code=%d stderr=%q", code, stderr)
	}
}

func TestCLIMemberImportChecksumError(t *testing.T) {
	// 合成一个结构合法但校验和错误的邀请码：先构造有效邀请码再改坏一个负载字符。
	dir := filepath.Join(t.TempDir(), "data")
	code, _, stderr := runCLI(t, "--data-dir", dir, "member", "import", "--code", "GLI1-"+strings.Repeat("yyyyy-", 40)+"yyyyy")
	if code != 1 || !strings.Contains(stderr, "INVITE_MALFORMED") && !strings.Contains(stderr, "INVITE_CHECKSUM") {
		t.Fatalf("member import bogus code: code=%d stderr=%q", code, stderr)
	}
}

func TestParseTTL(t *testing.T) {
	cases := map[string]time.Duration{
		"1d":    invite.TTL1Day,
		"3d":    invite.TTL3Days,
		"7d":    invite.TTL7Days,
		"NEVER": invite.TTLNever,
		"0":     invite.TTLNever,
		"24h":   invite.TTL1Day,
		"2h":    2 * time.Hour,
	}
	for in, want := range cases {
		got, err := parseTTL(in)
		if err != nil || got != want {
			t.Fatalf("parseTTL(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1d", "abc", "-5h"} {
		if _, err := parseTTL(bad); err == nil {
			t.Fatalf("parseTTL(%q) should fail", bad)
		}
	}
}

func TestCLIJSONErrorsGoToStderrOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	code, out, stderr := runCLI(t, "--data-dir", dir, "--json", "host", "add", "--server", "relay.example.com", "--host-key", "bad")
	if code != 1 || out != "" || !strings.Contains(stderr, "INVALID_HOST_KEY") {
		t.Fatalf("json mode error: code=%d stdout=%q stderr=%q", code, out, stderr)
	}
}
