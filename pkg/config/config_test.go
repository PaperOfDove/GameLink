package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/protocol"
)

func validServerConfig(t *testing.T) ServerConfig {
	t.Helper()
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	cfg := DefaultServerConfig()
	cfg.CertFile = "certs/server.crt.pem"
	cfg.KeyFile = "certs/server.key.pem"
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	cfg.ServerName = "Game Link Relay"
	if err := cfg.ApplyDefaults(); err != nil {
		t.Fatalf("ApplyDefaults: %v", err)
	}
	return cfg
}

func TestServerConfigValid(t *testing.T) {
	cfg := validServerConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid server config rejected: %v", err)
	}
	if cfg.Version != ConfigVersion || cfg.Listen != "0.0.0.0:443" || cfg.LogLevel != "info" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.Limits != protocol.DefaultLimits() || cfg.RateLimits != DefaultRateLimits() {
		t.Errorf("limits/rate limits not defaulted")
	}
	// 合法监听地址变体。
	for _, listen := range []string{":443", "[::]:443", "127.0.0.1:8443", "0.0.0.0:1", "relay.example.com:443"} {
		c := cfg
		c.Listen = listen
		if err := c.Validate(); err != nil {
			t.Errorf("listen %q rejected: %v", listen, err)
		}
	}
	// 可选 state_file 不影响校验。
	c := cfg
	c.StateFile = "data/state.json"
	if err := c.Validate(); err != nil {
		t.Errorf("state_file rejected: %v", err)
	}
}

func TestServerConfigInvalid(t *testing.T) {
	base := validServerConfig(t)
	cases := []struct {
		name string
		mut  func(*ServerConfig)
	}{
		{"bad version", func(c *ServerConfig) { c.Version = 2 }},
		{"empty listen", func(c *ServerConfig) { c.Listen = "" }},
		{"listen no port", func(c *ServerConfig) { c.Listen = "0.0.0.0" }},
		{"listen port zero", func(c *ServerConfig) { c.Listen = "0.0.0.0:0" }},
		{"listen bad port", func(c *ServerConfig) { c.Listen = "0.0.0.0:udp" }},
		{"listen bad host", func(c *ServerConfig) { c.Listen = "bad host:443" }},
		{"missing cert", func(c *ServerConfig) { c.CertFile = "" }},
		{"missing key", func(c *ServerConfig) { c.KeyFile = "   " }},
		{"zero host public key", func(c *ServerConfig) { c.HostPublicKey = protocol.PublicKey{} }},
		{"bad server name", func(c *ServerConfig) { c.ServerName = " bad" }},
		{"bad log level", func(c *ServerConfig) { c.LogLevel = "verbose" }},
		{"limits zero", func(c *ServerConfig) { c.Limits = protocol.Limits{} }},
		{"limits too high", func(c *ServerConfig) { c.Limits.MaxRooms = protocol.HardMaxRooms + 1 }},
		{"rate limit zero", func(c *ServerConfig) { c.RateLimits = RateLimits{} }},
		{"rate limit negative", func(c *ServerConfig) { c.RateLimits.MaxConnectionsPerIP = -1 }},
	}
	for _, tc := range cases {
		cfg := base
		tc.mut(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: Validate() = nil, want error", tc.name)
		}
	}
	// ApplyDefaults 对负值/越界 Limits 报错。
	cfg := base
	cfg.Limits.MaxRooms = -3
	if err := cfg.ApplyDefaults(); err == nil {
		t.Errorf("ApplyDefaults should reject negative limits")
	}
	cfg = base
	cfg.RateLimits.RelayBytesPerSecondPerRoom = -1
	cfg.Limits = protocol.Limits{}
	if err := cfg.ApplyDefaults(); err == nil {
		t.Errorf("ApplyDefaults should reject negative rate limit")
	}
}

func TestRateLimits(t *testing.T) {
	d := DefaultRateLimits()
	if err := d.Validate(); err != nil {
		t.Fatalf("DefaultRateLimits invalid: %v", err)
	}
	norm, err := (RateLimits{}).Normalize()
	if err != nil || norm != d {
		t.Fatalf("zero Normalize = %+v, %v", norm, err)
	}
	if err := (RateLimits{}).Validate(); err == nil {
		t.Errorf("zero RateLimits.Validate should fail")
	}
	neg := d
	neg.DatagramsPerSecondPerRoom = -5
	if _, err := neg.Normalize(); err == nil {
		t.Errorf("negative rate limit accepted")
	}
	zero := d
	zero.ControlRequestsPerSecondPerConn = 0
	if err := zero.Validate(); err == nil {
		t.Errorf("zero field accepted by strict Validate")
	}
}

func TestServerConfigLoad(t *testing.T) {
	cfg := validServerConfig(t)
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "server.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadServer(path)
	if err != nil {
		t.Fatalf("LoadServer: %v", err)
	}
	if !reflect.DeepEqual(*loaded, cfg) {
		t.Errorf("LoadServer round trip mismatch:\n got %+v\nwant %+v", *loaded, cfg)
	}

	// 省略 limits/rate_limits/log_level/version/listen → 自动补默认值，且容忍未知字段。
	minimal := `{"cert_file":"c.pem","key_file":"k.pem","host_public_key":"` + cfg.HostPublicKey.String() + `","future_option":123}`
	if err := os.WriteFile(path, []byte(minimal), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadServer(path)
	if err != nil {
		t.Fatalf("LoadServer minimal: %v", err)
	}
	if loaded.Version != ConfigVersion || loaded.Listen != "0.0.0.0:443" || loaded.LogLevel != "info" ||
		loaded.Limits != protocol.DefaultLimits() || loaded.RateLimits != DefaultRateLimits() {
		t.Errorf("minimal config defaults wrong: %+v", loaded)
	}

	// 错误路径。
	if _, err := LoadServer(filepath.Join(dir, "missing.json")); err == nil {
		t.Errorf("missing file accepted")
	}
	if err := os.WriteFile(path, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadServer(path); err == nil {
		t.Errorf("broken JSON accepted")
	}
	if err := os.WriteFile(path, []byte(`{"cert_file":"c","key_file":"k"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadServer(path); err == nil {
		t.Errorf("config without host_public_key accepted")
	}
}

func validClientConfig(t *testing.T) ClientConfig {
	t.Helper()
	fpHost := protocol.FingerprintFromCertDER([]byte("synthetic-host-server-cert"))
	fpMember := protocol.FingerprintFromCertDER([]byte("synthetic-member-server-cert"))
	hostNetID := protocol.NetworkID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}
	memberNetID := protocol.NetworkID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2a, 0x2b, 0x2c, 0x2d, 0x2e, 0x2f, 0x30}
	memberID := protocol.MemberID{0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40}
	svcTCP := protocol.ServiceID{1, 2, 3, 4, 5, 6, 7, 8}
	svcUDP := protocol.ServiceID{8, 7, 6, 5, 4, 3, 2, 1}
	cfg := DefaultClientConfig()
	cfg.Hosts = []HostProfile{
		{ServerAddress: "relay.example.com:443", ServerFingerprint: fpHost, ServerName: "樱花中继", CreatedAt: 1700000000},
		// 房主尚未首次连接：指纹为零，允许保存，但在固定前禁止拨号（transport 层拒绝零指纹）。
		{ServerAddress: "relay2.example.com:8443", CreatedAt: 1700000001},
	}
	cfg.Networks = []NetworkProfile{
		{
			NetworkID:         hostNetID,
			Name:              "樱花联机",
			Role:              RoleHost,
			ServerAddress:     "relay.example.com:443",
			ServerFingerprint: fpHost,
			LoopbackIP:        "127.77.0.1",
			Enabled:           true,
			Services: []ServiceProfile{
				{ServiceID: svcTCP, Name: "Minecraft", Protocol: protocol.ProtocolTCP, LocalPort: 25565, ExternalPort: 25565},
				{ServiceID: svcUDP, Name: "Minecraft UDP", Protocol: protocol.ProtocolUDP, LocalPort: 25565, ExternalPort: 25565},
			},
			Invite:    &InviteProfile{ExpiresAt: 1800000000, UpdatedAt: 1700000000},
			CreatedAt: 1700000000,
		},
		{
			NetworkID:         memberNetID,
			Name:              "好友联机",
			Role:              RoleMember,
			ServerAddress:     "relay.example.com:443",
			ServerFingerprint: fpMember,
			LoopbackIP:        "127.77.1.1",
			Enabled:           true,
			MemberID:          memberID,
			DeviceName:        "书房电脑",
			CreatedAt:         1700000002,
		},
	}
	cfg.ApplyDefaults()
	return cfg
}

func TestClientConfigValidAndJSONRoundTrip(t *testing.T) {
	cfg := validClientConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid client config rejected: %v", err)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// 关键 JSON 字段名。
	for _, key := range []string{
		`"version":1`, `"hosts":[`, `"networks":[`, `"server_address":"relay.example.com:443"`,
		`"server_fingerprint":"`, `"loopback_ip":"127.77.0.1"`, `"services":[`, `"invite":{"expires_at":1800000000`,
		`"member_id":"3132333435363738393a3b3c3d3e3f40"`, `"role":"host"`, `"role":"member"`,
	} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("client config JSON missing %s", key)
		}
	}
	var back ClientConfig
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back.ApplyDefaults()
	if err := back.Validate(); err != nil {
		t.Fatalf("round-tripped client config invalid: %v", err)
	}
	if !reflect.DeepEqual(back, cfg) {
		t.Errorf("client config JSON round trip mismatch")
	}

	// 空配置合法。
	empty := DefaultClientConfig()
	if err := empty.Validate(); err != nil {
		t.Errorf("empty client config rejected: %v", err)
	}
	var zero ClientConfig
	zero.ApplyDefaults()
	if zero.Version != ConfigVersion || zero.Networks == nil {
		t.Errorf("ApplyDefaults on zero value failed: %+v", zero)
	}
	if err := zero.Validate(); err != nil {
		t.Errorf("defaulted zero config rejected: %v", err)
	}
}

func TestClientConfigViolations(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*ClientConfig)
	}{
		{"bad version", func(c *ClientConfig) { c.Version = 2 }},
		{"host bad address", func(c *ClientConfig) { c.Hosts[0].ServerAddress = "relay.example.com" }},
		{"host duplicate", func(c *ClientConfig) { c.Hosts[1].ServerAddress = c.Hosts[0].ServerAddress }},
		{"host bad name", func(c *ClientConfig) { c.Hosts[0].ServerName = " bad" }},
		{"zero network id", func(c *ClientConfig) { c.Networks[0].NetworkID = protocol.NetworkID{} }},
		{"duplicate network id", func(c *ClientConfig) { c.Networks[1].NetworkID = c.Networks[0].NetworkID }},
		{"bad network name", func(c *ClientConfig) { c.Networks[0].Name = "" }},
		{"bad role", func(c *ClientConfig) { c.Networks[0].Role = "admin" }},
		{"bad server address", func(c *ClientConfig) { c.Networks[0].ServerAddress = "localhost" }},
		{"loopback 127.0.0.1", func(c *ClientConfig) { c.Networks[0].LoopbackIP = "127.0.0.1" }},
		{"loopback 127.78.x", func(c *ClientConfig) { c.Networks[0].LoopbackIP = "127.78.0.1" }},
		{"loopback with port", func(c *ClientConfig) { c.Networks[0].LoopbackIP = "127.77.0.1:25565" }},
		{"loopback ipv6", func(c *ClientConfig) { c.Networks[0].LoopbackIP = "::ffff:127.77.0.1" }},
		{"duplicate loopback", func(c *ClientConfig) { c.Networks[1].LoopbackIP = c.Networks[0].LoopbackIP }},
		{"host without host profile", func(c *ClientConfig) { c.Networks[0].ServerAddress = "relay9.example.com:443" }},
		{"host carries member id", func(c *ClientConfig) { c.Networks[0].MemberID = c.Networks[1].MemberID }},
		{"host carries device name", func(c *ClientConfig) { c.Networks[0].DeviceName = "x" }},
		{"host invite negative", func(c *ClientConfig) { c.Networks[0].Invite.ExpiresAt = -1 }},
		{"host service zero id", func(c *ClientConfig) { c.Networks[0].Services[0].ServiceID = protocol.ServiceID{} }},
		{"host service bad protocol", func(c *ClientConfig) { c.Networks[0].Services[0].Protocol = "icmp" }},
		{"host service bad local port", func(c *ClientConfig) { c.Networks[0].Services[0].LocalPort = 0 }},
		{"host service bad external port", func(c *ClientConfig) { c.Networks[0].Services[0].ExternalPort = 65536 }},
		{"host service bad name", func(c *ClientConfig) { c.Networks[0].Services[0].Name = " x" }},
		{"duplicate service id", func(c *ClientConfig) { c.Networks[0].Services[1].ServiceID = c.Networks[0].Services[0].ServiceID }},
		{"duplicate tcp external port", func(c *ClientConfig) {
			c.Networks[0].Services[1].Protocol = protocol.ProtocolTCP
			c.Networks[0].Services[1].ExternalPort = 25565
		}},
		{"member with services", func(c *ClientConfig) {
			c.Networks[1].Services = []ServiceProfile{{ServiceID: protocol.ServiceID{1}, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 2}}
		}},
		{"member with invite", func(c *ClientConfig) { c.Networks[1].Invite = &InviteProfile{} }},
		{"member without pinned fingerprint", func(c *ClientConfig) { c.Networks[1].ServerFingerprint = protocol.Fingerprint{} }},
		{"member bad device name", func(c *ClientConfig) { c.Networks[1].DeviceName = "bad\nname" }},
	}
	for _, tc := range cases {
		cfg := validClientConfig(t)
		tc.mut(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: Validate() = nil, want error", tc.name)
		}
	}
	// 反向确认：不同协议的相同对外端口是允许的（TCP/UDP 并存）。
	cfg := validClientConfig(t)
	if cfg.Networks[0].Services[0].ExternalPort != cfg.Networks[0].Services[1].ExternalPort ||
		cfg.Networks[0].Services[0].Protocol == cfg.Networks[0].Services[1].Protocol {
		t.Fatalf("test fixture should have TCP+UDP on same external port")
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("TCP/UDP same port should be valid: %v", err)
	}
}

func TestServiceProfileConversions(t *testing.T) {
	p := ServiceProfile{ServiceID: protocol.ServiceID{1, 2, 3, 4, 5, 6, 7, 8}, Name: "游戏", Protocol: protocol.ProtocolUDP, LocalPort: 7777, ExternalPort: 7778}
	if err := p.Validate(); err != nil {
		t.Fatalf("valid ServiceProfile rejected: %v", err)
	}
	s := p.ToService()
	if err := s.Validate(); err != nil {
		t.Fatalf("ToService result invalid: %v", err)
	}
	if back := ServiceProfileFromService(s); back != p {
		t.Errorf("conversion round trip mismatch: %+v", back)
	}
	bad := p
	bad.Protocol = "quic"
	if err := bad.Validate(); !errors.Is(err, protocol.ErrInvalidService) {
		t.Errorf("bad ServiceProfile error = %v, want protocol.ErrInvalidService", err)
	}
}

func TestClientSecrets(t *testing.T) {
	hostStr, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	inviteKey, _ := protocol.NewInviteKey()
	seed, _ := protocol.GenerateDeviceSeed()
	secrets := ClientSecrets{
		HostKeys:    map[string]string{"relay.example.com:443": hostStr},
		InviteKeys:  map[string]protocol.InviteKey{"0102030405060708090a0b0c0d0e0f10": inviteKey},
		DeviceSeeds: map[string]protocol.DeviceSeed{"2122232425262728292a2b2c2d2e2f30": seed},
	}
	raw, err := json.Marshal(secrets)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"host_keys":{`, `"invite_keys":{`, `"device_seeds":{`, `"relay.example.com:443":"glhost_`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("secrets JSON missing %s", key)
		}
	}
	var back ClientSecrets
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal secrets: %v", err)
	}
	if !reflect.DeepEqual(back, secrets) {
		t.Errorf("secrets JSON round trip mismatch")
	}
	if got := secrets.HostKeyFor("relay.example.com:443"); got != hostStr {
		t.Errorf("HostKeyFor = %q", got)
	}
	if got := secrets.HostKeyFor("unknown:443"); got != "" {
		t.Errorf("HostKeyFor unknown = %q, want empty", got)
	}
	var nilSecrets *ClientSecrets
	if got := nilSecrets.HostKeyFor("relay.example.com:443"); got != "" {
		t.Errorf("nil HostKeyFor = %q, want empty", got)
	}
	// 空密钥集合序列化后再解析不应产生错误。
	var empty ClientSecrets
	raw, _ = json.Marshal(empty)
	if string(raw) != "{}" {
		t.Errorf("empty secrets JSON = %s, want {}", raw)
	}
}

func TestLoadClient(t *testing.T) {
	cfg := validClientConfig(t)
	raw, _ := json.Marshal(cfg)
	dir := t.TempDir()
	path := filepath.Join(dir, "client.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadClient(path)
	if err != nil {
		t.Fatalf("LoadClient: %v", err)
	}
	if !reflect.DeepEqual(*loaded, cfg) {
		t.Errorf("LoadClient round trip mismatch")
	}
	// 未知字段忽略 + 版本缺省补全。
	minimal := `{"future_field":true,"hosts":[{"server_address":"relay.example.com:443","server_fingerprint":"0000000000000000000000000000000000000000000000000000000000000000"}]}`
	if err := os.WriteFile(path, []byte(minimal), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadClient(path)
	if err != nil {
		t.Fatalf("LoadClient minimal: %v", err)
	}
	if loaded.Version != ConfigVersion || loaded.Networks == nil || len(loaded.Networks) != 0 {
		t.Errorf("minimal client config wrong: %+v", loaded)
	}
	if _, err := LoadClient(filepath.Join(dir, "nope.json")); err == nil {
		t.Errorf("missing client config accepted")
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"networks":[{"network_id":"zz"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadClient(path); err == nil {
		t.Errorf("invalid client config accepted")
	}
}
