package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/server"
)

func TestCLIUsageVersionHelp(t *testing.T) {
	if version != "0.2.0" || defaultVersion != "0.2.0" {
		t.Fatalf("server version = %q (default %q), want 0.2.0", version, defaultVersion)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("version exit code = %d", code)
	}
	if !strings.Contains(out.String(), "gamelink-server "+version) {
		t.Fatalf("version output = %q", out.String())
	}
	if !strings.Contains(out.String(), "0.2.0") || !strings.Contains(out.String(), "protocol v2") {
		t.Fatalf("version output should report 0.2.0 and protocol v2: %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "gamelink-server init") {
		t.Fatalf("help exit=%d output=%q", code, out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("no args exit code = %d, want 2", code)
	}
	if code := run([]string{"nope"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown subcommand exit code = %d, want 2", code)
	}
	if code := run([]string{"init", "--unknown-flag"}, &out, &errOut); code != 2 {
		t.Fatalf("bad init flag exit code = %d, want 2", code)
	}
}

func TestCLIInitHealthcheckAndRotate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "server.json")
	certPath := filepath.Join(dir, "certs", "server.crt.pem")
	keyPath := filepath.Join(dir, "certs", "server.key.pem")
	statePath := filepath.Join(dir, "data", "state.json")

	var out, errOut bytes.Buffer
	code := run([]string{"init", "--config", cfgPath, "--cert", certPath, "--key", keyPath, "--state", statePath, "--listen", "127.0.0.1:4443", "--server-name", "CLI Relay"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("init exit=%d stderr=%s", code, errOut.String())
	}
	initOut := out.String()
	if strings.Count(initOut, "glhost_") != 1 {
		t.Fatalf("host key must be printed exactly once, got output:\n%s", initOut)
	}
	// 从输出中提取建房密钥与指纹。
	var hostKey string
	for _, line := range strings.Split(initOut, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, protocol.HostKeyPrefix) {
			hostKey = line
		}
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		t.Fatalf("printed host key invalid: %v", err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	var fingerprint string
	for _, line := range strings.Split(initOut, "\n") {
		if strings.Contains(line, "证书指纹") {
			parts := strings.SplitN(strings.TrimSpace(line), ":", 2)
			if len(parts) == 2 {
				fingerprint = strings.TrimSpace(parts[1])
			}
		}
	}
	if len(fingerprint) != 64 || !strings.Contains(initOut, protocol.HostKeyID(pub)) {
		t.Fatalf("fingerprint/host_key_id missing from init output:\n%s", initOut)
	}
	// 明文建房密钥不得出现在任何落盘文件中。
	for _, p := range []string{cfgPath, certPath, keyPath} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if bytes.Contains(b, []byte(hostKey)) {
			t.Fatalf("file %s contains plaintext host key", p)
		}
	}
	// 再次 init（无 --force）→ 退出码 1，且不覆盖。
	out.Reset()
	errOut.Reset()
	if code := run([]string{"init", "--config", cfgPath, "--cert", certPath, "--key", keyPath, "--state", statePath}, &out, &errOut); code != 1 {
		t.Fatalf("second init exit=%d, want 1", code)
	}

	// 用 init 生成的配置启动进程内服务端（临时端口）来验证 healthcheck 子命令。
	cfg, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer: %v", err)
	}
	cfg.Listen = "127.0.0.1:0"
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError + 100}))
	srv, err := server.New(cfg, server.Options{Logger: logger})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("server.Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	out.Reset()
	errOut.Reset()
	if code := run([]string{"healthcheck", "--config", cfgPath, "--addr", addr.String(), "--timeout", "3s"}, &out, &errOut); code != 0 {
		t.Fatalf("healthcheck exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "ok ") {
		t.Fatalf("healthcheck output = %q", out.String())
	}

	// 致命探活失败：不存在的配置 / 错误地址 → 退出码 1。
	out.Reset()
	errOut.Reset()
	if code := run([]string{"healthcheck", "--config", filepath.Join(dir, "missing.json")}, &out, &errOut); code != 1 {
		t.Fatalf("healthcheck with missing config exit=%d, want 1", code)
	}

	// rotate-host-key：仅轮换房主公钥，stdout 只打印一次新密钥；显式附带其它旗标是用法错误。
	out.Reset()
	errOut.Reset()
	if code := run([]string{"init", "--config", cfgPath, "--rotate-host-key"}, &out, &errOut); code != 0 {
		t.Fatalf("rotate exit=%d stderr=%s", code, errOut.String())
	}
	rotOut := out.String()
	if strings.Count(rotOut, protocol.HostKeyPrefix) != 1 || strings.Contains(rotOut, hostKey) {
		t.Fatalf("rotate output should contain exactly one new host key:\n%s", rotOut)
	}
	cfgAfter, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer after rotate: %v", err)
	}
	if cfgAfter.HostPublicKey == cfg.HostPublicKey {
		t.Fatal("rotate did not change host_public_key")
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"init", "--config", cfgPath, "--rotate-host-key", "--force"}, &out, &errOut); code != 2 {
		t.Fatalf("rotate+force exit=%d, want 2", code)
	}

	// 关停服务端后探活必须失败（退出码 1）。
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	cancel()
	out.Reset()
	errOut.Reset()
	code = run([]string{"healthcheck", "--config", cfgPath, "--addr", addr.String(), "--timeout", "500ms"}, &out, &errOut)
	if code != 1 {
		t.Fatalf("healthcheck against stopped server exit=%d, want 1", code)
	}
	// init --no-state 不含 state_file。
	dir2 := t.TempDir()
	out.Reset()
	errOut.Reset()
	if code := run([]string{"init", "--config", filepath.Join(dir2, "c.json"), "--cert", filepath.Join(dir2, "c.pem"), "--key", filepath.Join(dir2, "k.pem"), "--no-state"}, &out, &errOut); code != 0 {
		t.Fatalf("init --no-state exit=%d stderr=%s", code, errOut.String())
	}
	if strings.Contains(out.String(), "data/state.json") {
		t.Fatalf("no-state init output should not mention state.json:\n%s", out.String())
	}
}

func TestDeriveProbeAddrAndLogLevel(t *testing.T) {
	cases := map[string]string{
		"0.0.0.0:443":    "127.0.0.1:443",
		":443":           "127.0.0.1:443",
		"127.0.0.1:443":  "127.0.0.1:443",
		"[::]:443":       "[::1]:443",
		"127.0.0.1:8443": "127.0.0.1:8443",
	}
	for in, want := range cases {
		got, err := deriveProbeAddr(in)
		if err != nil || got != want {
			t.Fatalf("deriveProbeAddr(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := deriveProbeAddr("bad"); err == nil {
		t.Fatal("deriveProbeAddr accepted invalid input")
	}
	for _, lvl := range []string{"debug", "info", "warn", "error"} {
		if _, err := parseLogLevel(lvl); err != nil {
			t.Fatalf("parseLogLevel(%q): %v", lvl, err)
		}
	}
	if _, err := parseLogLevel("verbose"); err == nil {
		t.Fatal("parseLogLevel accepted invalid level")
	}
}
