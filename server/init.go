package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// InitOptions 是 gamelink-server init 的参数。
type InitOptions struct {
	ConfigPath string // 默认 "server.json"
	CertFile   string // 证书文件路径（相对进程工作目录或绝对路径，原样写入配置）；默认 "certs/server.crt.pem"
	KeyFile    string // 私钥文件路径；默认 "certs/server.key.pem"
	StateFile  string // 状态文件路径；默认 "data/state.json"（NoState=true 时不写入配置 = 纯内存）
	NoState    bool   // 纯内存模式：配置不包含 state_file
	Listen     string // 默认 "0.0.0.0:443"
	ServerName string // 默认 "Game Link Relay"
	Force      bool   // 覆盖已存在的 config/cert/key（不触碰 state_file）
	// RotateHostKey 只轮换房主公钥：读取已有 ConfigPath，生成新房建密钥并仅更新
	// host_public_key 后写回；不触碰证书/私钥/state_file。与 Force 互斥。
	RotateHostKey bool
	// Now 是证书有效期的起始时钟；nil 使用 time.Now。
	Now func() time.Time
}

// InitResult 是 init 的结果。HostKey 为建房密钥明文，只应输出到 stdout 一次，绝不落盘或写日志。
type InitResult struct {
	ConfigPath    string
	CertFile      string
	KeyFile       string
	StateFile     string
	Fingerprint   protocol.Fingerprint
	HostPublicKey protocol.PublicKey
	HostKeyID     string
	HostKey       string // 明文；RotateHostKey 时为新建房密钥
	Rotated       bool
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func marshalServerConfig(cfg *config.ServerConfig) ([]byte, error) {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Init 执行首次初始化：生成建房密钥（明文仅在返回值的 HostKey 中，一次）、由建房密钥派生公钥、
// 生成自签名 Ed25519 服务端证书，并把不含任何明文密钥的配置持久化。
// 任一目标文件已存在且未指定 Force 时拒绝执行，不覆盖任何已有文件。
func Init(opts InitOptions) (*InitResult, error) {
	if opts.RotateHostKey && opts.Force {
		return nil, errors.New("init: force and rotate-host-key are mutually exclusive")
	}
	if opts.ConfigPath == "" {
		opts.ConfigPath = "server.json"
	}
	if opts.RotateHostKey {
		return rotateHostKey(opts)
	}
	if opts.CertFile == "" {
		opts.CertFile = "certs/server.crt.pem"
	}
	if opts.KeyFile == "" {
		opts.KeyFile = "certs/server.key.pem"
	}
	if opts.Listen == "" {
		opts.Listen = "0.0.0.0:443"
	}
	if opts.ServerName == "" {
		opts.ServerName = "Game Link Relay"
	}
	if !opts.NoState && opts.StateFile == "" {
		opts.StateFile = "data/state.json"
	}
	if opts.NoState {
		opts.StateFile = ""
	}
	if filepath.Clean(opts.CertFile) == filepath.Clean(opts.KeyFile) || filepath.Clean(opts.ConfigPath) == filepath.Clean(opts.CertFile) || filepath.Clean(opts.ConfigPath) == filepath.Clean(opts.KeyFile) {
		return nil, errors.New("init: config, cert and key paths must be distinct")
	}
	if !opts.Force {
		for _, p := range []string{opts.ConfigPath, opts.CertFile, opts.KeyFile} {
			if pathExists(p) {
				return nil, fmt.Errorf("init: target %q already exists (use --force to overwrite, or --rotate-host-key to rotate only the host key)", p)
			}
		}
	}

	// 1. 生成建房密钥并派生公钥（明文只保留在返回值，不写入任何文件）。
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		return nil, fmt.Errorf("init: generate host key: %w", err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		return nil, fmt.Errorf("init: parse generated host key: %w", err)
	}
	pub := protocol.HostPublicKeyFromRaw(raw)

	// 2. 生成自签名 Ed25519 证书（默认 10 年有效期）。
	now := time.Now()
	if opts.Now != nil {
		now = opts.Now()
	}
	cn := opts.ServerName
	if cn == "" {
		cn = transport.DefaultCertCommonName
	}
	cert, err := transport.GenerateSelfSignedCert(cn, now, transport.DefaultCertValidity)
	if err != nil {
		return nil, fmt.Errorf("init: generate certificate: %w", err)
	}

	// 3. 组装并严格校验配置（不含建房密钥明文，只含派生公钥）。
	cfg := config.DefaultServerConfig()
	cfg.Listen = opts.Listen
	cfg.ServerName = opts.ServerName
	cfg.CertFile = opts.CertFile
	cfg.KeyFile = opts.KeyFile
	cfg.StateFile = opts.StateFile
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("init: invalid configuration: %w", err)
	}
	cfgBytes, err := marshalServerConfig(&cfg)
	if err != nil {
		return nil, fmt.Errorf("init: marshal config: %w", err)
	}

	// 4. 落盘：先私钥/证书，最后配置。
	if err := writeFileAtomic(opts.CertFile, cert.CertPEM, 0o644); err != nil {
		return nil, fmt.Errorf("init: write cert: %w", err)
	}
	if err := writeFileAtomic(opts.KeyFile, cert.KeyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("init: write key: %w", err)
	}
	// 配置文件默认 0644；--force 覆盖已有配置时保留其原有权限位（例如管理员已收紧为 0600）。
	if err := writeFileAtomic(opts.ConfigPath, cfgBytes, existingFilePermOr(opts.ConfigPath, 0o644)); err != nil {
		return nil, fmt.Errorf("init: write config: %w", err)
	}
	return &InitResult{
		ConfigPath:    opts.ConfigPath,
		CertFile:      opts.CertFile,
		KeyFile:       opts.KeyFile,
		StateFile:     opts.StateFile,
		Fingerprint:   cert.Fingerprint,
		HostPublicKey: cfg.HostPublicKey,
		HostKeyID:     protocol.HostKeyID(pub),
		HostKey:       hostKey,
	}, nil
}

// rotateHostKey 只轮换房主公钥：保留证书、私钥、state_file 与其余配置字段。
func rotateHostKey(opts InitOptions) (*InitResult, error) {
	cfg, err := config.LoadServer(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("init: rotate-host-key requires an existing valid config: %w", err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		return nil, fmt.Errorf("init: generate host key: %w", err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		return nil, fmt.Errorf("init: parse generated host key: %w", err)
	}
	pub := protocol.HostPublicKeyFromRaw(raw)
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("init: invalid configuration after rotation: %w", err)
	}
	cfgBytes, err := marshalServerConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("init: marshal config: %w", err)
	}
	// 写回配置时保留原文件的权限位（例如管理员把 /etc/gamelink/server.json 收紧为 0600/0640）；
	// 仅当无法读取原权限时回退为 0644。原子替换（writeFileAtomic）在 Unix 上先把临时文件
	// fchown 为原文件的属主/属组、再 Chmod、最后 rename：root 执行时可保留 root:gamelink 等
	// 属主关系；无法保留属主时中止覆盖并返回明确错误，原配置保持不变。
	if err := writeFileAtomic(opts.ConfigPath, cfgBytes, existingFilePermOr(opts.ConfigPath, 0o644)); err != nil {
		return nil, fmt.Errorf("init: rotate-host-key: update config: %w", err)
	}
	return &InitResult{
		ConfigPath:    opts.ConfigPath,
		CertFile:      cfg.CertFile,
		KeyFile:       cfg.KeyFile,
		StateFile:     cfg.StateFile,
		HostPublicKey: cfg.HostPublicKey,
		HostKeyID:     protocol.HostKeyID(pub),
		HostKey:       hostKey,
		Rotated:       true,
	}, nil
}

// existingFilePermOr 返回 path 已存在时的权限位；不存在或读取失败时返回 fallback。
// 用于覆盖写配置时保留管理员已收紧的权限（Windows 上权限位语义有限，按 Go 的 ModePerm 处理）。
func existingFilePermOr(path string, fallback os.FileMode) os.FileMode {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fallback
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		return fallback
	}
	return perm
}
