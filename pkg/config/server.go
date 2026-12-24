// Package config 定义 Game Link v0.2（gamelink/2）服务端与客户端的共享配置模型、默认值与校验规则。
//
//   - ServerConfig：服务端持久化配置（gamelink-server init 生成，服务端进程加载）。
//   - ClientConfig：客户端非敏感配置（网络档案、固定指纹、回环映射地址、自建隧道登记等）。
//   - ClientSecrets：客户端敏感字段（建房密钥、自己的邀请密钥、设备种子），必须交给密钥存储
//     （Windows DPAPI；非 Windows 仅测试可回退内存/受限文件），不得写入普通配置文件。
//   - RateLimits：服务端按 IP / 连接 / 网络限速的配置项。
//   - ServerState（state.go）：state_file v2 持久化模型（网络/成员/角色/邀请记录/隧道/封禁指纹）。
//
// 配置版本号当前均为 2；v0.1.x（version=1）配置/状态不兼容，加载时明确拒绝，不迁移。
// 新增可选字段属于向后兼容变更。
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// ConfigVersion 是配置文件格式版本（ServerConfig.Version / ClientConfig.Version）。
// gamelink/2 对应版本 2；v1 配置被 Validate 拒绝。
const ConfigVersion = 2

// RateLimits 是服务端限速参数。服务端应将其实现为令牌桶/滑动窗口；
// 具体算法由服务端决定，但不得低于配置允许的速率。
type RateLimits struct {
	// MaxConnectionsPerIP 是单个源 IP 的并发 QUIC 连接数上限。
	MaxConnectionsPerIP int `json:"max_connections_per_ip"`
	// ConnectionAttemptsPerSecondPerIP 是单 IP 每秒接受的新连接/握手尝试上限。
	ConnectionAttemptsPerSecondPerIP int `json:"connection_attempts_per_second_per_ip"`
	// AuthFailuresPerMinutePerIP 是单 IP 每分钟允许的认证失败（HOST_AUTH/MEMBER_JOIN/MEMBER_RESUME）次数。
	AuthFailuresPerMinutePerIP int `json:"auth_failures_per_minute_per_ip"`
	// JoinAttemptsPerMinutePerIP 是单 IP 每分钟允许的 MEMBER_JOIN/MEMBER_RESUME 尝试次数。
	JoinAttemptsPerMinutePerIP int `json:"join_attempts_per_minute_per_ip"`
	// ControlRequestsPerSecondPerConn 是单连接每秒控制请求上限。
	ControlRequestsPerSecondPerConn int `json:"control_requests_per_second_per_conn"`
	// RelayOpensPerSecondPerConn 是单连接每秒新建 TCP 中继流上限（房主/成员作为请求者同一规则）。
	RelayOpensPerSecondPerConn int `json:"relay_opens_per_second_per_conn"`
	// DatagramsPerSecondPerConn 是单连接每秒中继数据报上限（双向合并计算）。
	DatagramsPerSecondPerConn int `json:"datagrams_per_second_per_conn"`
	// DatagramsPerSecondPerNetwork 是单网络每秒中继数据报上限（所有请求者/所有者合计）。
	DatagramsPerSecondPerNetwork int `json:"datagrams_per_second_per_network"`
	// RelayBytesPerSecondPerNetwork 是单网络每秒中继字节数上限（TCP 与 UDP 合计）。
	RelayBytesPerSecondPerNetwork int64 `json:"relay_bytes_per_second_per_network"`
}

// DefaultRateLimits 返回默认限速配置（数值沿用 v0.1 默认；room→network 范围语义）。
func DefaultRateLimits() RateLimits {
	return RateLimits{
		MaxConnectionsPerIP:              32,
		ConnectionAttemptsPerSecondPerIP: 20,
		AuthFailuresPerMinutePerIP:       10,
		JoinAttemptsPerMinutePerIP:       20,
		ControlRequestsPerSecondPerConn:  50,
		RelayOpensPerSecondPerConn:       50,
		DatagramsPerSecondPerConn:        1000,
		DatagramsPerSecondPerNetwork:     5000,
		RelayBytesPerSecondPerNetwork:    32 << 20, // 32 MiB/s
	}
}

// Normalize 将零值字段填充为默认值；负值或非法的 0 值返回错误。
func (r RateLimits) Normalize() (RateLimits, error) {
	d := DefaultRateLimits()
	out := r
	intFields := []struct {
		name string
		val  *int
		def  int
	}{
		{"max_connections_per_ip", &out.MaxConnectionsPerIP, d.MaxConnectionsPerIP},
		{"connection_attempts_per_second_per_ip", &out.ConnectionAttemptsPerSecondPerIP, d.ConnectionAttemptsPerSecondPerIP},
		{"auth_failures_per_minute_per_ip", &out.AuthFailuresPerMinutePerIP, d.AuthFailuresPerMinutePerIP},
		{"join_attempts_per_minute_per_ip", &out.JoinAttemptsPerMinutePerIP, d.JoinAttemptsPerMinutePerIP},
		{"control_requests_per_second_per_conn", &out.ControlRequestsPerSecondPerConn, d.ControlRequestsPerSecondPerConn},
		{"relay_opens_per_second_per_conn", &out.RelayOpensPerSecondPerConn, d.RelayOpensPerSecondPerConn},
		{"datagrams_per_second_per_conn", &out.DatagramsPerSecondPerConn, d.DatagramsPerSecondPerConn},
		{"datagrams_per_second_per_network", &out.DatagramsPerSecondPerNetwork, d.DatagramsPerSecondPerNetwork},
	}
	for _, f := range intFields {
		if *f.val == 0 {
			*f.val = f.def
			continue
		}
		if *f.val < 0 {
			return RateLimits{}, fmt.Errorf("config: rate_limits.%s must not be negative", f.name)
		}
	}
	if out.RelayBytesPerSecondPerNetwork == 0 {
		out.RelayBytesPerSecondPerNetwork = d.RelayBytesPerSecondPerNetwork
	}
	if err := out.Validate(); err != nil {
		return RateLimits{}, err
	}
	return out, nil
}

// Validate 严格校验全部限速字段为正数（零值不视为默认值）。
func (r RateLimits) Validate() error {
	fields := []struct {
		name string
		val  int64
	}{
		{"max_connections_per_ip", int64(r.MaxConnectionsPerIP)},
		{"connection_attempts_per_second_per_ip", int64(r.ConnectionAttemptsPerSecondPerIP)},
		{"auth_failures_per_minute_per_ip", int64(r.AuthFailuresPerMinutePerIP)},
		{"join_attempts_per_minute_per_ip", int64(r.JoinAttemptsPerMinutePerIP)},
		{"control_requests_per_second_per_conn", int64(r.ControlRequestsPerSecondPerConn)},
		{"relay_opens_per_second_per_conn", int64(r.RelayOpensPerSecondPerConn)},
		{"datagrams_per_second_per_conn", int64(r.DatagramsPerSecondPerConn)},
		{"datagrams_per_second_per_network", int64(r.DatagramsPerSecondPerNetwork)},
		{"relay_bytes_per_second_per_network", r.RelayBytesPerSecondPerNetwork},
	}
	for _, f := range fields {
		if f.val < 1 {
			return fmt.Errorf("config: rate_limits.%s must be >= 1 (got %d)", f.name, f.val)
		}
	}
	return nil
}

// ServerConfig 是服务端持久化配置模型（JSON，version=2）。
//
// init 流程由服务端命令实现：生成建房密钥（明文只打印一次）、派生房主公钥、
// 生成自签名 Ed25519 证书并写入 CertFile/KeyFile，再写出本配置。
type ServerConfig struct {
	Version int `json:"version"`
	// Listen 是 QUIC/UDP 监听地址，默认 "0.0.0.0:443"；主机部分可为空（":443" 表示全部接口）。
	Listen string `json:"listen"`
	// ServerName 是可选展示名（写入 SERVER_HELLO.server_name）。
	ServerName string `json:"server_name,omitempty"`
	// CertFile / KeyFile 是 PEM 证书（叶子证书 DER 即指纹对象）与 PKCS#8 Ed25519 私钥路径。
	// 相对路径相对于服务端进程工作目录解析。
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
	// HostPublicKey 是由建房密钥派生的 Ed25519 公钥；服务端不保存建房密钥明文。
	HostPublicKey protocol.PublicKey `json:"host_public_key"`
	// StateFile 是 v2 状态持久化文件路径（见 state.go）。生产必须设置：持久化网络、成员、角色、
	// 邀请记录哈希、隧道、锁、配额与封禁指纹，服务重启后恢复；为空表示仅内存（测试/临时，重启丢失全部网络）。
	StateFile string `json:"state_file,omitempty"`
	// MaxConnections 是服务端全局并发 QUIC 连接数上限（默认 256）；超出时以 ConnErrServerBusy 拒绝新连接。
	MaxConnections int `json:"max_connections"`
	// Limits 是资源上限（会随 SERVER_HELLO 通告给客户端）。
	Limits protocol.Limits `json:"limits"`
	// RateLimits 是限速参数（不下发客户端）。
	RateLimits RateLimits `json:"rate_limits"`
	// LogLevel 为 debug/info/warn/error，默认 info。
	LogLevel string `json:"log_level,omitempty"`
}

// DefaultServerConfig 返回带默认值的服务端配置（证书路径与房主公钥需由 init 填写）。
func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		Version:        ConfigVersion,
		Listen:         "0.0.0.0:443",
		MaxConnections: 256,
		Limits:         protocol.DefaultLimits(),
		RateLimits:     DefaultRateLimits(),
		LogLevel:       "info",
	}
}

// ApplyDefaults 填充零值字段（Limits/RateLimits 的零字段填默认值，非法值报错）。
func (c *ServerConfig) ApplyDefaults() error {
	if c.Version == 0 {
		c.Version = ConfigVersion
	}
	if c.Listen == "" {
		c.Listen = "0.0.0.0:443"
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	if c.MaxConnections == 0 {
		c.MaxConnections = 256
	}
	lim, err := c.Limits.Normalize()
	if err != nil {
		return err
	}
	c.Limits = lim
	rl, err := c.RateLimits.Normalize()
	if err != nil {
		return err
	}
	c.RateLimits = rl
	return nil
}

// Validate 校验服务端配置的完整性与合法性（应先 ApplyDefaults）。
func (c ServerConfig) Validate() error {
	if c.Version != ConfigVersion {
		return fmt.Errorf("config: unsupported server config version %d (gamelink/2 requires version %d; v0.1.x config is not compatible, re-run init)", c.Version, ConfigVersion)
	}
	if err := validateListenAddress(c.Listen); err != nil {
		return fmt.Errorf("config: listen: %w", err)
	}
	if c.ServerName != "" && !protocol.ValidName(c.ServerName) {
		return fmt.Errorf("config: invalid server_name")
	}
	if strings.TrimSpace(c.CertFile) == "" {
		return fmt.Errorf("config: cert_file is required")
	}
	if strings.TrimSpace(c.KeyFile) == "" {
		return fmt.Errorf("config: key_file is required")
	}
	if c.HostPublicKey.IsZero() {
		return fmt.Errorf("config: host_public_key is required")
	}
	if c.MaxConnections < 1 || c.MaxConnections > 10000 {
		return fmt.Errorf("config: max_connections=%d out of range [1, 10000]", c.MaxConnections)
	}
	if err := c.Limits.Validate(); err != nil {
		return err
	}
	if err := c.RateLimits.Validate(); err != nil {
		return err
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: invalid log_level %q", c.LogLevel)
	}
	return nil
}

// validateListenAddress 校验监听地址：host 可为空、IP 或主机名；端口 1-65535 数字。
func validateListenAddress(addr string) error {
	if len(addr) == 0 || len(addr) > 255 {
		return fmt.Errorf("invalid listen address")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address: %v", err)
	}
	if host != "" {
		if len(host) > 253 {
			return fmt.Errorf("host too long")
		}
		for i := 0; i < len(host); i++ {
			c := host[i]
			if c <= 0x20 || c >= 0x7f || strings.IndexByte("/\\?#@[]%", c) >= 0 {
				return fmt.Errorf("invalid host")
			}
		}
	}
	if portStr == "" {
		return fmt.Errorf("missing port")
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return fmt.Errorf("port must be numeric")
		}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port out of range")
	}
	return nil
}

// LoadServer 读取并校验服务端配置文件（应用默认值）。未知 JSON 字段被忽略以保持前向兼容。
func LoadServer(path string) (*ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read server config: %w", err)
	}
	var cfg ServerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse server config: %w", err)
	}
	if err := cfg.ApplyDefaults(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}
