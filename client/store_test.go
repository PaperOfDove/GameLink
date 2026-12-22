package client

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func sampleSecrets(t *testing.T) config.ClientSecrets {
	t.Helper()
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	invKey, err := protocol.NewInviteKey()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := protocol.GenerateDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	return config.ClientSecrets{
		HostKeys:    map[string]string{"relay.example.com:443": hostKey},
		InviteKeys:  map[string]protocol.InviteKey{"00112233445566778899aabbccddeeff": invKey},
		DeviceSeeds: map[string]protocol.DeviceSeed{"2122232425262728292a2b2c2d2e2f30": seed},
	}
}

// TestSecretStorePlatformProtection 验证敏感字段存储：Windows 上必须是 DPAPI 密文
// （GLDPAPI1 头、无明文、篡改后解密失败）；非 Windows 为仅测试的 0600 文件回退。
func TestSecretStorePlatformProtection(t *testing.T) {
	dir := t.TempDir()
	st, err := openLocalStore(dir)
	if err != nil {
		t.Fatalf("openLocalStore: %v", err)
	}
	sec := sampleSecrets(t)
	if err := st.saveSecrets(sec); err != nil {
		t.Fatalf("saveSecrets: %v", err)
	}
	got, err := st.loadSecrets()
	if err != nil {
		t.Fatalf("loadSecrets: %v", err)
	}
	if got.HostKeys["relay.example.com:443"] != sec.HostKeys["relay.example.com:443"] ||
		got.InviteKeys["00112233445566778899aabbccddeeff"] != sec.InviteKeys["00112233445566778899aabbccddeeff"] ||
		got.DeviceSeeds["2122232425262728292a2b2c2d2e2f30"] != sec.DeviceSeeds["2122232425262728292a2b2c2d2e2f30"] {
		t.Fatalf("secrets round-trip mismatch: %+v", got)
	}

	hostPlain := []byte(sec.HostKeys["relay.example.com:443"])
	invKey := sec.InviteKeys["00112233445566778899aabbccddeeff"]
	seed := sec.DeviceSeeds["2122232425262728292a2b2c2d2e2f30"]
	invHex := []byte(hex.EncodeToString(invKey[:]))
	seedHex := []byte(hex.EncodeToString(seed[:]))
	secPath := st.secrets
	raw, err := os.ReadFile(secPath)
	if err != nil {
		t.Fatalf("read secret file: %v", err)
	}

	switch st.SecretStoreName() {
	case "dpapi":
		if runtime.GOOS != "windows" {
			t.Fatal("dpapi codec selected on non-Windows")
		}
		if filepath.Base(secPath) != "secrets.dat" {
			t.Fatalf("DPAPI secret file = %s, want secrets.dat", filepath.Base(secPath))
		}
		if !bytes.HasPrefix(raw, []byte("GLDPAPI1")) {
			t.Fatal("DPAPI blob missing magic header")
		}
		for name, plain := range map[string][]byte{"host key": hostPlain, "host key material": []byte(sec.HostKeys["relay.example.com:443"][len("glhost_"):]), "invite key hex": invHex, "device seed hex": seedHex} {
			if bytes.Contains(raw, plain) {
				t.Fatalf("DPAPI ciphertext leaks %s plaintext", name)
			}
		}
		// 密文被篡改 → 解密必须失败（完整性保护），不得返回部分明文。
		tampered := append([]byte(nil), raw...)
		tampered[len(tampered)/2] ^= 0x01
		if err := os.WriteFile(secPath, tampered, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.loadSecrets(); err == nil || !errors.Is(err, ErrSecretsUnavailable) {
			t.Fatalf("tampered DPAPI blob: want ErrSecretsUnavailable, got %v", err)
		}
	case "file-test-fallback":
		if runtime.GOOS == "windows" {
			t.Fatal("Windows must not use the file fallback secret store")
		}
		if filepath.Base(secPath) != "secrets.json" {
			t.Fatalf("fallback secret file = %s, want secrets.json", filepath.Base(secPath))
		}
		info, err := os.Stat(secPath)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatalf("fallback secret file perm = %o, want 0600", info.Mode().Perm())
		}
		if !bytes.HasPrefix(raw, []byte("GLFILE1\n")) {
			t.Fatal("fallback secret file missing magic header")
		}
		// 格式标记损坏 → 解密失败。
		if err := os.WriteFile(secPath, append([]byte("XXXXXXX\n"), raw[len("GLFILE1\n"):]...), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.loadSecrets(); err == nil || !errors.Is(err, ErrSecretsUnavailable) {
			t.Fatalf("corrupted fallback secret file: want ErrSecretsUnavailable, got %v", err)
		}
	default:
		t.Fatalf("unexpected secret store name %q", st.SecretStoreName())
	}
}

// TestStoreAtomicFilesAndEmptyDefaults 验证原子写（无临时文件残留）、缺失文件的默认值、配置校验与错误。
func TestStoreAtomicFilesAndEmptyDefaults(t *testing.T) {
	dir := t.TempDir()
	st, err := openLocalStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 全新目录：空配置/空密钥/空状态。
	cfg, err := st.loadConfig()
	if err != nil {
		t.Fatalf("loadConfig on empty dir: %v", err)
	}
	if cfg.Version != config.ConfigVersion || cfg.Networks == nil || len(cfg.Networks) != 0 || len(cfg.Hosts) != 0 {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
	sec, err := st.loadSecrets()
	if err != nil {
		t.Fatalf("loadSecrets on empty dir: %v", err)
	}
	if len(sec.HostKeys)+len(sec.InviteKeys)+len(sec.DeviceSeeds) != 0 {
		t.Fatalf("expected empty secrets: %+v", sec)
	}
	flags, err := st.loadState()
	if err != nil || flags.Networks == nil {
		t.Fatalf("loadState on empty dir: %+v err=%v", flags, err)
	}
	if st.secretsFileExists() {
		t.Fatal("secrets file should not exist yet")
	}

	// 写入配置/密钥/状态后重新读取，内容一致，目录内不残留 .tmp-* 临时文件。
	now := time.Now()
	cfg = config.DefaultClientConfig()
	cfg.Hosts = []config.HostProfile{{ServerAddress: "relay.example.com:443", CreatedAt: now.Unix()}}
	cfg.Networks = []config.NetworkProfile{{
		NetworkID:     protocol.NetworkID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		Name:          "樱花联机",
		Role:          config.RoleHost,
		ServerAddress: "relay.example.com:443",
		LoopbackIP:    "127.77.0.1",
		Enabled:       true,
		Services:      []config.ServiceProfile{{ServiceID: protocol.ServiceID{1, 2, 3, 4, 5, 6, 7, 8}, Name: "Minecraft", Protocol: "tcp", LocalPort: 25565, ExternalPort: 25565}},
		Invite:        &config.InviteProfile{ExpiresAt: 0, UpdatedAt: now.Unix()},
	}}
	if err := st.saveConfig(cfg, now); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}
	sec = sampleSecrets(t)
	if err := st.saveSecrets(sec); err != nil {
		t.Fatalf("saveSecrets: %v", err)
	}
	flags = localState{Version: localStateVersion, Networks: map[string]*networkFlags{"abc": {Removed: true, RemovedReason: ErrCodeKicked}}}
	if err := st.saveState(flags); err != nil {
		t.Fatalf("saveState: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file in data dir: %s", e.Name())
		}
	}
	cfg2, err := st.loadConfig()
	if err != nil || len(cfg2.Hosts) != 1 || len(cfg2.Networks) != 1 || cfg2.Networks[0].Name != "樱花联机" || len(cfg2.Networks[0].Services) != 1 {
		t.Fatalf("config round-trip mismatch: %+v err=%v", cfg2, err)
	}
	flags2, err := st.loadState()
	if err != nil || flags2.Networks["abc"] == nil || !flags2.Networks["abc"].Removed {
		t.Fatalf("state round-trip mismatch: %+v err=%v", flags2, err)
	}

	// 配置含敏感字段或非法结构 → 拒绝保存/加载。
	cfg2.Networks[0].Services[0].ExternalPort = 0
	if err := st.saveConfig(cfg2, now); err == nil {
		t.Fatal("saveConfig accepted invalid service (port 0)")
	}
	// 手写损坏 JSON → loadConfig 返回错误
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.loadConfig(); err == nil {
		t.Fatal("loadConfig accepted malformed JSON")
	}
	if _, err := NewManager(fastOptions(dir)); err == nil {
		t.Fatal("NewManager accepted malformed config.json")
	}
	// 损坏的本地状态文件同样被拒绝
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("[1,2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.loadState(); err == nil {
		t.Fatal("loadState accepted malformed JSON")
	}
}

func TestDefaultDataDir(t *testing.T) {
	dir, err := DefaultDataDir()
	if err != nil {
		t.Skipf("no user config dir in this environment: %v", err)
	}
	if dir == "" {
		t.Fatal("empty default data dir")
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(dir, "GameLink") {
		t.Fatalf("Windows default data dir %q should end with GameLink", dir)
	}
}
