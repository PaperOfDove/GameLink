package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

func initPaths(dir string) (cfg, cert, key, state string) {
	return filepath.Join(dir, "server.json"),
		filepath.Join(dir, "certs", "server.crt.pem"),
		filepath.Join(dir, "certs", "server.key.pem"),
		filepath.Join(dir, "data", "state.json")
}

func TestInitGeneratesIdentityConfigAndSealedFiles(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, statePath := initPaths(dir)
	res, err := Init(InitOptions{
		ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath,
		Listen: "127.0.0.1:4443", ServerName: "My Relay",
	})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if res.Rotated {
		t.Fatal("fresh init must not be marked rotated")
	}
	// 建房密钥格式与派生关系。
	if !strings.HasPrefix(res.HostKey, protocol.HostKeyPrefix) {
		t.Fatalf("host key missing prefix: %q", res.HostKey)
	}
	raw, err := protocol.ParseHostKey(res.HostKey)
	if err != nil {
		t.Fatalf("generated host key does not parse: %v", err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	if !bytes.Equal(pub, res.HostPublicKey[:]) {
		t.Fatal("result host public key is not derived from host key")
	}
	if res.HostKeyID != protocol.HostKeyID(pub) || len(res.HostKeyID) != 16 {
		t.Fatalf("host_key_id = %q", res.HostKeyID)
	}
	if res.Fingerprint.IsZero() {
		t.Fatal("zero fingerprint")
	}

	// 配置文件：严格可加载，只含公钥与路径；无明文建房密钥/原始材料。
	cfg, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer on init output: %v", err)
	}
	if cfg.Listen != "127.0.0.1:4443" || cfg.ServerName != "My Relay" || cfg.CertFile != certPath || cfg.KeyFile != keyPath || cfg.StateFile != statePath {
		t.Fatalf("config fields wrong: %+v", cfg)
	}
	if cfg.HostPublicKey != res.HostPublicKey {
		t.Fatal("config host_public_key mismatch")
	}
	if cfg.Version != config.ConfigVersion || cfg.MaxConnections != 256 || cfg.Limits != protocol.DefaultLimits() || cfg.RateLimits != config.DefaultRateLimits() {
		t.Fatalf("config defaults wrong: %+v", cfg)
	}
	cfgBytes, _ := os.ReadFile(cfgPath)
	rawHex := hex.EncodeToString(raw[:])
	for _, p := range []string{cfgPath, certPath, keyPath} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if bytes.Contains(b, []byte(res.HostKey)) || bytes.Contains(b, []byte(rawHex)) || bytes.Contains(b, []byte("glhost_")) {
			t.Fatalf("file %s leaks host key plaintext", p)
		}
	}
	if !bytes.Contains(cfgBytes, []byte(res.HostPublicKey.String())) {
		t.Fatal("config does not contain derived host public key")
	}

	// 证书/私钥：可加载，指纹与返回一致，PEM 类型正确。
	certPEM, _ := os.ReadFile(certPath)
	keyPEM, _ := os.ReadFile(keyPath)
	cert, fp, err := transport.LoadServerCertificate(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("LoadServerCertificate: %v", err)
	}
	if fp != res.Fingerprint {
		t.Fatalf("fingerprint mismatch: %s vs %s", fp, res.Fingerprint)
	}
	if cert.Leaf == nil || cert.Leaf.NotAfter.Sub(cert.Leaf.NotBefore) < transport.DefaultCertValidity-2*time.Hour {
		t.Fatalf("certificate validity shorter than expected: %v", cert.Leaf.NotAfter.Sub(cert.Leaf.NotBefore))
	}
	mustMode(t, keyPath, 0o600)
	if !isWindows() {
		mustMode(t, certPath, 0o644)
		mustMode(t, cfgPath, 0o644)
	}
	// 初始化的服务端可被 New 加载并 Start（临时端口）。
	cfg.Listen = "127.0.0.1:0"
	srv, err := New(cfg, Options{Logger: testLogger()})
	if err != nil {
		t.Fatalf("New with init-generated config: %v", err)
	}
	if srv.Fingerprint() != res.Fingerprint {
		t.Fatal("server fingerprint differs from init output")
	}
	if _, err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestInitRefusesOverwriteAndForceRotatesEverything(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, statePath := initPaths(dir)
	opts := InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath, Listen: "127.0.0.1:4443", ServerName: "First"}
	first, err := Init(opts)
	if err != nil {
		t.Fatalf("first Init: %v", err)
	}
	// 写入一个状态文件，确认 init --force 不触碰它。
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	stateContent := []byte(`{"version":1,"rooms":[],"marker":"keep-me"}`)
	if err := os.WriteFile(statePath, stateContent, 0o600); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, p := range []string{cfgPath, certPath, keyPath, statePath} {
		b, _ := os.ReadFile(p)
		before[p] = b
	}

	// 无 --force：任一目标存在即报错，不覆盖任何文件。
	if _, err := Init(opts); err == nil {
		t.Fatal("second Init without Force should fail")
	}
	for p, want := range before {
		got, _ := os.ReadFile(p)
		if !bytes.Equal(got, want) {
			t.Fatalf("file %s changed after refused Init", p)
		}
	}
	// 只存在 state 文件不应阻止 init（state 不是 init 目标）。
	if _, err := os.Stat(statePath); err != nil {
		t.Fatal(err)
	}
	// 管理员收紧过配置权限（如 0640）：--force 覆盖写时应保留原权限位。
	if !isWindows() {
		if err := os.Chmod(cfgPath, 0o640); err != nil {
			t.Fatalf("chmod config: %v", err)
		}
	}

	// --force：全量轮换 config/cert/key（新 key、新证书、新配置字段），不动 state 文件。
	opts.Force = true
	opts.Listen = "127.0.0.1:5555"
	opts.ServerName = "Second"
	second, err := Init(opts)
	if err != nil {
		t.Fatalf("Init --force: %v", err)
	}
	if second.HostKey == first.HostKey || second.Fingerprint == first.Fingerprint || second.HostKeyID == first.HostKeyID {
		t.Fatal("force init did not rotate host key and certificate")
	}
	cfg, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer after force: %v", err)
	}
	if cfg.Listen != "127.0.0.1:5555" || cfg.ServerName != "Second" || cfg.HostPublicKey != second.HostPublicKey {
		t.Fatalf("config after force wrong: %+v", cfg)
	}
	mustMode(t, cfgPath, 0o640) // 非 Windows 上断言保留收紧后的权限；Windows 上为空操作
	gotState, _ := os.ReadFile(statePath)
	if !bytes.Equal(gotState, stateContent) {
		t.Fatal("init --force touched state_file")
	}
	certPEM, _ := os.ReadFile(certPath)
	keyPEM, _ := os.ReadFile(keyPath)
	_, fp, err := transport.LoadServerCertificate(certPEM, keyPEM)
	if err != nil || fp != second.Fingerprint {
		t.Fatalf("cert/key after force wrong: fp=%s err=%v", fp, err)
	}
}

func TestInitRotateHostKeyKeepsCertificateAndState(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, statePath := initPaths(dir)
	first, err := Init(InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	stateContent := []byte(`{"version":1,"rooms":[{"marker":"keep"}]}`)
	if err := os.WriteFile(statePath, stateContent, 0o600); err != nil {
		t.Fatal(err)
	}
	// 管理员收紧过配置权限（如 0600）：轮换只更新 host_public_key，并保留原权限位。
	if !isWindows() {
		if err := os.Chmod(cfgPath, 0o600); err != nil {
			t.Fatalf("chmod config: %v", err)
		}
	}
	certBefore, _ := os.ReadFile(certPath)
	keyBefore, _ := os.ReadFile(keyPath)

	rot, err := Init(InitOptions{ConfigPath: cfgPath, RotateHostKey: true})
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if !rot.Rotated {
		t.Fatal("Rotated flag not set")
	}
	if rot.HostKey == first.HostKey || rot.HostKeyID == first.HostKeyID || rot.HostPublicKey == first.HostPublicKey {
		t.Fatal("host key was not rotated")
	}
	if rot.Fingerprint != (protocol.Fingerprint{}) {
		t.Fatal("rotate result should not claim a new certificate fingerprint")
	}
	raw, err := protocol.ParseHostKey(rot.HostKey)
	if err != nil {
		t.Fatalf("rotated host key does not parse: %v", err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	if !bytes.Equal(pub, rot.HostPublicKey[:]) {
		t.Fatal("rotated public key not derived from new host key")
	}
	cfg, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer after rotate: %v", err)
	}
	if cfg.HostPublicKey != rot.HostPublicKey {
		t.Fatal("config host_public_key not updated")
	}
	mustMode(t, cfgPath, 0o600)
	// 其余配置字段保持不变。
	if cfg.Listen != "0.0.0.0:443" || cfg.CertFile != certPath || cfg.KeyFile != keyPath || cfg.StateFile != statePath || cfg.Limits != protocol.DefaultLimits() {
		t.Fatalf("rotate changed unrelated config fields: %+v", cfg)
	}
	// 证书、私钥、状态文件逐字节不变；证书指纹不变。
	certAfter, _ := os.ReadFile(certPath)
	keyAfter, _ := os.ReadFile(keyPath)
	if !bytes.Equal(certAfter, certBefore) || !bytes.Equal(keyAfter, keyBefore) {
		t.Fatal("rotate touched certificate or key files")
	}
	stateAfter, _ := os.ReadFile(statePath)
	if !bytes.Equal(stateAfter, stateContent) {
		t.Fatal("rotate touched state file")
	}
	_, fp, err := transport.LoadServerCertificate(certAfter, keyAfter)
	if err != nil || fp != first.Fingerprint {
		t.Fatalf("certificate fingerprint changed after rotate: %s vs %s err=%v", fp, first.Fingerprint, err)
	}
	// 房主认证：旧建房密钥签名应失败，新建房密钥签名成功（配置公钥已更新）。
	oldRaw, _ := protocol.ParseHostKey(first.HostKey)
	oldPriv, _ := protocol.DeriveHostKeyPair(oldRaw)
	newPriv, _ := protocol.DeriveHostKeyPair(raw)
	env := newTestEnvWithConfig(t, cfg)
	if env.fp != first.Fingerprint {
		t.Fatalf("server fingerprint after rotate = %s, want %s", env.fp, first.Fingerprint)
	}
	cOld := env.dial(t)
	shOld := cOld.hello()
	callErr(t, cOld, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(oldPriv, shOld.Nonce)}, protocol.CodeUnauthorized)
	cOld.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	cNew := env.dial(t)
	shNew := cNew.hello()
	callOK[protocol.HostAuthData](t, cNew, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(newPriv, shNew.Nonce)})
}

// newTestEnvWithConfig 使用给定配置启动测试服务端（用于验证轮换后的配置）。
func newTestEnvWithConfig(t *testing.T, cfg *config.ServerConfig) *testEnv {
	t.Helper()
	c := *cfg
	c.Listen = "127.0.0.1:0"
	c.StateFile = "" // 轮换测试不加载占位的 state 文件（其内容仅为标记）
	srv, err := New(&c, Options{Logger: testLogger()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return &testEnv{t: t, srv: srv, cfg: &c, fp: srv.Fingerprint(), addr: addr.String()}
}

func TestInitValidationErrors(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, _ := initPaths(dir)
	base := InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, NoState: true}

	cases := map[string]func(o *InitOptions){
		"invalid_listen":   func(o *InitOptions) { o.Listen = "not-an-address" },
		"port_zero":        func(o *InitOptions) { o.Listen = "127.0.0.1:0" },
		"invalid_name":     func(o *InitOptions) { o.ServerName = " bad" },
		"same_cert_key":    func(o *InitOptions) { o.KeyFile = o.CertFile },
		"config_eq_cert":   func(o *InitOptions) { o.ConfigPath = o.CertFile },
		"config_eq_key":    func(o *InitOptions) { o.ConfigPath = o.KeyFile },
		"force_and_rotate": func(o *InitOptions) { o.Force = true; o.RotateHostKey = true },
	}
	for name, mut := range cases {
		o := base
		mut(&o)
		if _, err := Init(o); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
	// 校验失败不应留下任何目标文件。
	for _, p := range []string{cfgPath, certPath, keyPath} {
		if pathExists(p) {
			t.Fatalf("validation failure left file %s", p)
		}
	}

	// --no-state：配置不含 state_file（纯内存）。
	res, err := Init(base)
	if err != nil {
		t.Fatalf("Init NoState: %v", err)
	}
	if res.StateFile != "" {
		t.Fatalf("NoState result StateFile = %q", res.StateFile)
	}
	cfg, err := config.LoadServer(cfgPath)
	if err != nil {
		t.Fatalf("LoadServer: %v", err)
	}
	if cfg.StateFile != "" {
		t.Fatalf("NoState config has state_file %q", cfg.StateFile)
	}
	raw, _ := os.ReadFile(cfgPath)
	if bytes.Contains(raw, []byte("state_file")) {
		t.Fatalf("NoState config should omit state_file: %s", raw)
	}

	// 轮换需要已有合法配置。
	if _, err := Init(InitOptions{ConfigPath: filepath.Join(dir, "missing.json"), RotateHostKey: true}); err == nil {
		t.Fatal("rotate on missing config should fail")
	}
}
