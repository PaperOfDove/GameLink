package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestDeployExampleConfigIsUsableAfterRealKey 校验 deploy/server.example.json：
// 占位符本身不是合法的 host_public_key（防止直接拿示例配置上线），替换为真实公钥后可通过严格校验。
func TestDeployExampleConfigIsValidAfterReplacingHostKey(t *testing.T) {
	path := filepath.Join("..", "deploy", "server.example.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read example config: %v", err)
	}
	// 原始示例必须无法直接加载为合法配置（占位 host_public_key 不是 64 位 hex）。
	var cfg config.ServerConfig
	if err := json.Unmarshal(data, &cfg); err == nil {
		if aerr := cfg.ApplyDefaults(); aerr == nil {
			if verr := cfg.Validate(); verr == nil {
				t.Fatal("example config with placeholder host_public_key must not be directly runnable")
			}
		}
	}
	// 仅替换 host_public_key 为 init 生成的真实公钥后，其余字段应完全合法且等于默认值。
	raw, err := protocol.ParseHostKey(mustHostKeyForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("example config is not a JSON object: %v", err)
	}
	fields["host_public_key"], _ = json.Marshal(protocol.PublicKeyFromEd25519(pub))
	patched, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	cfg = config.ServerConfig{}
	if err := json.Unmarshal(patched, &cfg); err != nil {
		t.Fatalf("example config invalid after replacing host_public_key: %v", err)
	}
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("ApplyDefaults: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("example config invalid after replacing host_public_key: %v", err)
	}
	if cfg.Listen != "0.0.0.0:443" || cfg.MaxConnections != 256 || cfg.LogLevel != "info" {
		t.Fatalf("example config top-level values unexpected: listen=%q max=%d level=%q", cfg.Listen, cfg.MaxConnections, cfg.LogLevel)
	}
	if cfg.CertFile != "/etc/gamelink/certs/server.crt.pem" || cfg.KeyFile != "/etc/gamelink/certs/server.key.pem" || cfg.StateFile != "/var/lib/gamelink/state.json" {
		t.Fatalf("example config paths unexpected: %q %q %q", cfg.CertFile, cfg.KeyFile, cfg.StateFile)
	}
	if cfg.Limits != protocol.DefaultLimits() || cfg.RateLimits != config.DefaultRateLimits() {
		t.Fatalf("example config limits/rates differ from defaults")
	}
	if strings.Contains(string(data), "glhost_") {
		t.Fatal("example config must never contain a host key")
	}
}

func mustHostKeyForTest(t *testing.T) string {
	t.Helper()
	k, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// TestDeployArtifactsContainHardeningDirectives 对 Dockerfile / compose / systemd unit 的关键加固项做静态核对
// （本仓库开发环境无 Docker/systemd，无法真实构建运行；这些断言防止后续编辑意外移除加固项）。
func TestDeployArtifactsContainHardeningDirectives(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "deploy", name))
		if err != nil {
			t.Fatalf("read deploy/%s: %v", name, err)
		}
		return string(b)
	}
	df := read("Dockerfile")
	for _, want := range []string{
		"FROM golang:1.27.5-alpine AS build",
		"CGO_ENABLED=0",
		"FROM gcr.io/distroless/static-debian12:nonroot",
		"USER 65532:65532",
		"WORKDIR /var/lib/gamelink",
		"ARG VERSION=0.1.1",
		"EXPOSE 8443/udp",
		`ENTRYPOINT ["/usr/local/bin/gamelink-server"]`,
		`CMD ["run"]`,
		"HEALTHCHECK",
		`CMD ["/usr/local/bin/gamelink-server", "healthcheck"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile missing %q", want)
		}
	}
	if strings.Contains(df, "USER root") || strings.Contains(df, "USER 0") {
		t.Error("Dockerfile must not run as root")
	}
	di := read("Dockerfile.dockerignore")
	for _, want := range []string{".tools", ".git", "deploy/data", "**/*.pem", "**/*.key"} {
		if !strings.Contains(di, want) {
			t.Errorf("Dockerfile.dockerignore missing %q", want)
		}
	}

	compose := read("docker-compose.yml")
	for _, want := range []string{
		"network_mode: host",
		"read_only: true",
		`user: "65532:65532"`,
		"cap_drop:",
		"- ALL",
		"no-new-privileges:true",
		"- ./data:/var/lib/gamelink",
		`command: ["run"]`,
		`test: ["CMD", "/usr/local/bin/gamelink-server", "healthcheck"]`,
		"dockerfile: deploy/Dockerfile",
		"context: ..",
	} {
		if !strings.Contains(compose, want) {
			t.Errorf("docker-compose.yml missing %q", want)
		}
	}
	// D1：host 网络 + 非 root 65532 下 Docker 不会把额外 capability 授予有效/ambient 集合，
	// 因此 compose 不得再声明任何额外能力（cap_add / NET_BIND_SERVICE）；Docker 默认改用高位
	// UDP 8443，由 init --listen 写入配置，run 与 healthcheck 均读取该配置，无需任何 capability。
	if strings.Contains(compose, "cap_add") || strings.Contains(compose, "NET_BIND_SERVICE") {
		t.Error("docker-compose.yml must not request extra capabilities; Docker default is UDP 8443 with none")
	}
	if !strings.Contains(compose, "init --listen 0.0.0.0:8443") {
		t.Error("docker-compose.yml must document init --listen 0.0.0.0:8443 so the Docker default config uses UDP 8443")
	}
	if strings.Contains(compose, "\n    ports:") || strings.Contains(compose, "\n    privileged:") {
		t.Error("compose must not publish ports with host networking or run privileged")
	}

	unit := read("gamelink-server.service")
	for _, want := range []string{
		"Type=exec",
		"User=gamelink",
		"Group=gamelink",
		"ExecStart=/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json",
		"Restart=on-failure",
		"KillSignal=SIGTERM",
		"AmbientCapabilities=CAP_NET_BIND_SERVICE",
		"CapabilityBoundingSet=CAP_NET_BIND_SERVICE",
		"NoNewPrivileges=true",
		"StateDirectory=gamelink",
		"StateDirectoryMode=0700",
		"ReadWritePaths=/var/lib/gamelink",
		"ProtectSystem=strict",
		"ProtectHome=true",
		"PrivateTmp=true",
		"RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK",
		"MemoryDenyWriteExecute=true",
		"UMask=0077",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("gamelink-server.service missing %q", want)
		}
	}
	// 数据卷目录的 .gitignore 必须忽略其中生成的一切密钥/状态文件。
	dataIgnore := read(filepath.Join("data", ".gitignore"))
	if !strings.Contains(dataIgnore, "*") || !strings.Contains(dataIgnore, "!.gitignore") {
		t.Errorf("deploy/data/.gitignore does not isolate generated data: %q", dataIgnore)
	}
}
