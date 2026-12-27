// Command gamelink-server 是 Game Link（鸽链）中继服务端可执行文件。
//
// 子命令：
//
//	gamelink-server init        首次初始化：生成建房密钥（仅 stdout 显示一次）、自签证书与配置
//	gamelink-server run         加载配置并以 QUIC/TLS 1.3 单 UDP 端口运行中继服务
//	gamelink-server healthcheck 以配置中的证书指纹固定 TLS 连接本机服务，HELLO+PING 探测健康
//	gamelink-server version     输出版本
//
// v0.2.0（gamelink/2；v0.2.1–v0.2.6 为补丁版本，协议版本仍为 gamelink/2、部署语义不变）：持久化网络（state_file v2，重启恢复；房主断线不关闭网络，仅显式删除）、
// 四级角色、每成员独立邀请码、设备指纹绑定与永久拉黑、多所有者 TCP/UDP 中继。
// v0.2.5 新增可选 VLAN（虚拟局域网）能力：房间/自动与静态 IPv4 租约（state_file v2 可选 vlan 字段）、
// CAPABILITY_QUERY/VLAN_* 控制消息与 EVENT_VLAN_STATE、同一房间内 IPv4 单播/广播/组播覆盖层转发（kind=2 数据报）。
// v0.2.6 为稳定性补丁：权威失败响应帧写出后有界等待对端确认（默认 1s，期间 QUIC 可重传未确认帧），
// 关闭 reason 追加 `; code=<API错误码>` 作为兜底，降低高负载下失败响应丢失后退化为通用 UNAUTHORIZED 的风险；
// 关闭码/消息/错误码语义、事件冲刷（FlushDelay=75ms）、端口与部署语义均不变。
// 旧 v0.1.x 的 version=1 配置/状态文件不兼容，加载时会明确报错并拒绝启动，不迁移旧数据。
package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// version 可在构建时用 -ldflags "-X main.version=..." 覆盖。
const defaultVersion = "0.2.6"

var version = defaultVersion

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usageText = `Game Link（鸽链）中继服务端

用法：
  gamelink-server init [旗标]          初始化配置、自签名证书与建房密钥（明文仅显示一次）
  gamelink-server run [旗标]           运行中继服务（SIGINT/SIGTERM 优雅停机）
  gamelink-server healthcheck [旗标]   本机健康探测（HELLO + PING，校验证书指纹）
  gamelink-server version              输出版本

init 旗标：
  --config PATH        输出配置文件路径（默认 server.json；相对路径相对于当前工作目录）
  --cert PATH          证书 PEM 路径（默认 certs/server.crt.pem），原样写入配置
  --key PATH           PKCS#8 私钥 PEM 路径（默认 certs/server.key.pem），原样写入配置
  --state PATH         状态文件路径（默认 data/state.json），原样写入配置
  --no-state           纯内存模式：配置不写 state_file（重启后网络/成员/邀请/隧道丢失）
  --listen ADDR        QUIC/UDP 监听地址（默认 0.0.0.0:443）
  --server-name NAME   展示名（默认 "Game Link Relay"）
  --force              覆盖已存在的 config/cert/key（全量轮换；不触碰 state_file）
  --rotate-host-key    仅轮换房主公钥：读取已有 --config 并只更新 host_public_key（不换证书/不动 state）

run 旗标：
  --config PATH        配置文件路径（默认 server.json）
  --listen ADDR        覆盖配置中的监听地址
  --log-level LEVEL    覆盖日志级别：debug|info|warn|error

healthcheck 旗标：
  --config PATH        配置文件路径（默认 server.json）
  --addr HOST:PORT     探测地址（默认由 listen 推导：回环地址 + 同端口）
  --timeout DURATION   超时（默认 5s）
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help", "-help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "version", "-version", "--version":
		fmt.Fprintf(stdout, "gamelink-server %s (protocol v%d)\n", version, protocol.ProtocolVersion)
		return 0
	case "init":
		return cmdInit(args[1:], stdout, stderr)
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "healthcheck":
		return cmdHealthcheck(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "gamelink-server: 未知子命令 %q\n\n%s", args[0], usageText)
		return 2
	}
}

// ---- init ----

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts server.InitOptions
	fs.StringVar(&opts.ConfigPath, "config", "server.json", "config file path")
	fs.StringVar(&opts.CertFile, "cert", "certs/server.crt.pem", "certificate PEM path")
	fs.StringVar(&opts.KeyFile, "key", "certs/server.key.pem", "private key PEM path")
	fs.StringVar(&opts.StateFile, "state", "data/state.json", "state file path")
	fs.BoolVar(&opts.NoState, "no-state", false, "memory-only mode (no state_file)")
	fs.StringVar(&opts.Listen, "listen", "0.0.0.0:443", "QUIC/UDP listen address")
	fs.StringVar(&opts.ServerName, "server-name", "Game Link Relay", "server display name")
	fs.BoolVar(&opts.Force, "force", false, "overwrite existing config/cert/key (never touches state file)")
	fs.BoolVar(&opts.RotateHostKey, "rotate-host-key", false, "rotate only the host public key in an existing config")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "init: 不接受位置参数: %v\n", fs.Args())
		return 2
	}
	if opts.RotateHostKey {
		// 轮换模式只使用 --config；其他显式旗标视为用法错误，避免误解。
		var bad []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "config" && f.Name != "rotate-host-key" {
				bad = append(bad, "--"+f.Name)
			}
		})
		if len(bad) > 0 {
			fmt.Fprintf(stderr, "init --rotate-host-key 只接受 --config，不能同时指定: %s\n", strings.Join(bad, ", "))
			return 2
		}
	}

	res, err := server.Init(opts)
	if err != nil {
		fmt.Fprintf(stderr, "init 失败: %v\n", err)
		return 1
	}
	if res.Rotated {
		fmt.Fprintf(stdout, "Game Link 建房密钥已轮换（证书、私钥与状态文件保持不变）\n\n")
		fmt.Fprintf(stdout, "  配置文件    : %s\n", res.ConfigPath)
		fmt.Fprintf(stdout, "  host_key_id : %s\n", res.HostKeyID)
		fmt.Fprintf(stdout, "  证书文件    : %s（未改动，证书指纹不变）\n", res.CertFile)
		fmt.Fprintf(stdout, "  状态文件    : %s（未改动）\n\n", stateDisplay(res.StateFile))
		fmt.Fprintf(stdout, "新的建房密钥（仅本次显示，请立即妥善保存；旧建房密钥已立即失效）：\n%s\n", res.HostKey)
		return 0
	}
	fmt.Fprintf(stdout, "Game Link 服务端初始化完成\n\n")
	fmt.Fprintf(stdout, "  配置文件    : %s\n", res.ConfigPath)
	fmt.Fprintf(stdout, "  证书文件    : %s\n", res.CertFile)
	fmt.Fprintf(stdout, "  私钥文件    : %s（权限 0600，请勿泄露）\n", res.KeyFile)
	fmt.Fprintf(stdout, "  状态文件    : %s\n", stateDisplay(res.StateFile))
	fmt.Fprintf(stdout, "  证书指纹    : %s\n", res.Fingerprint.String())
	fmt.Fprintf(stdout, "  host_key_id : %s\n", res.HostKeyID)
	fmt.Fprintf(stdout, "\n建房密钥（仅本次显示；服务端配置只保存其派生公钥，磁盘上没有明文）：\n%s\n", res.HostKey)
	fmt.Fprintf(stdout, "\n下一步：\n")
	fmt.Fprintf(stdout, "  1. 妥善离线保存上面的建房密钥，并将其填入房主客户端的服务器设置。\n")
	fmt.Fprintf(stdout, "  2. 启动服务：gamelink-server run --config %s\n", res.ConfigPath)
	fmt.Fprintf(stdout, "  3. 房主首次连接时，请核对客户端显示的证书指纹与上面的“证书指纹”一致。\n")
	return 0
}

func stateDisplay(path string) string {
	if path == "" {
		return "未启用（纯内存模式；重启后网络、成员、邀请记录与隧道全部丢失）"
	}
	return path
}

// ---- run ----

func parseLogLevel(s string) (slog.Level, error) {
	switch s {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid log level %q (want debug|info|warn|error)", s)
	}
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "server.json", "config file path")
	listenOverride := fs.String("listen", "", "override listen address")
	logLevelOverride := fs.String("log-level", "", "override log level (debug|info|warn|error)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "run: 不接受位置参数: %v\n", fs.Args())
		return 2
	}
	cfg, err := config.LoadServer(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "run: 加载配置失败: %v\n", err)
		return 1
	}
	if *listenOverride != "" {
		cfg.Listen = *listenOverride
	}
	if *logLevelOverride != "" {
		cfg.LogLevel = *logLevelOverride
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stderr, "run: 配置校验失败: %v\n", err)
		return 1
	}
	level, err := parseLogLevel(cfg.LogLevel)
	if err != nil {
		fmt.Fprintf(stderr, "run: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	srv, err := server.New(cfg, server.Options{Logger: logger})
	if err != nil {
		fmt.Fprintf(stderr, "run: 启动失败: %v\n", err)
		return 1
	}
	addr, err := srv.Start()
	if err != nil {
		fmt.Fprintf(stderr, "run: 启动失败: %v\n", err)
		return 1
	}
	logger.Info("gamelink-server started", "version", version, "listen", addr.String(), "config", *configPath)

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	<-sigCh
	logger.Info("shutdown signal received, draining connections")
	go func() {
		<-sigCh
		// 第二次信号：立即强制退出（不等待优雅停机）。
		fmt.Fprintln(stderr, "run: second signal received, forcing exit")
		os.Exit(1)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		fmt.Fprintf(stderr, "run: 优雅停机超时或失败: %v\n", err)
		return 1
	}
	logger.Info("gamelink-server stopped cleanly")
	return 0
}

// ---- healthcheck ----

// certFingerprintFromPEM 从证书 PEM 中提取叶子证书 DER 并计算 SHA-256 指纹。
func certFingerprintFromPEM(certPEM []byte) (protocol.Fingerprint, error) {
	var zero protocol.Fingerprint
	rest := certPEM
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return zero, errors.New("no CERTIFICATE block in cert file")
		}
		if block.Type == "CERTIFICATE" {
			return protocol.FingerprintFromCertDER(block.Bytes), nil
		}
	}
}

// deriveProbeAddr 由服务端监听地址推导本机探测地址（通配地址替换为回环地址）。
func deriveProbeAddr(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	switch host {
	case "", "0.0.0.0", "127.0.0.1":
		host = "127.0.0.1"
	case "::", "::1":
		host = "::1"
	}
	return net.JoinHostPort(host, port), nil
}

// probe 以固定证书指纹连接本机服务，发送 HELLO 与 PING 并校验响应。
func probe(ctx context.Context, addr string, pinned protocol.Fingerprint) error {
	tlsConf, err := transport.ClientTLSConfig(pinned)
	if err != nil {
		return err
	}
	quicConf := transport.ClientQUICConfig()
	conn, err := quic.DialAddr(ctx, addr, tlsConf, quicConf)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer func() { _ = conn.CloseWithError(0, "healthcheck done") }()
	stream, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return fmt.Errorf("open control stream: %w", err)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(5 * time.Second)
	}
	_ = stream.SetDeadline(deadline)
	hello, err := protocol.RequestFrame(protocol.TypeHello, protocol.HelloRequest{
		RequestHeader: protocol.RequestHeader{ID: 1},
		ClientName:    "gamelink-server-healthcheck",
		ClientVersion: version,
	})
	if err != nil {
		return err
	}
	if err := protocol.WriteFrame(stream, hello); err != nil {
		return fmt.Errorf("send HELLO: %w", err)
	}
	respFrame, err := protocol.ReadFrame(stream, protocol.MaxPreAuthPayload)
	if err != nil {
		return fmt.Errorf("read HELLO response: %w", err)
	}
	resp, err := protocol.ParseResponse(respFrame)
	if err != nil {
		return err
	}
	if respFrame.Type != protocol.TypeHello.ResponseType() || !resp.OK {
		return fmt.Errorf("HELLO rejected: %v", resp.Error)
	}
	data, err := protocol.DataAs[protocol.ServerHelloData](resp)
	if err != nil {
		return err
	}
	if data.Protocol != protocol.ProtocolVersion {
		return fmt.Errorf("unsupported protocol version %d", data.Protocol)
	}
	ping, err := protocol.RequestFrame(protocol.TypePing, protocol.PingRequest{RequestHeader: protocol.RequestHeader{ID: 2}})
	if err != nil {
		return err
	}
	if err := protocol.WriteFrame(stream, ping); err != nil {
		return fmt.Errorf("send PING: %w", err)
	}
	pongFrame, err := protocol.ReadFrame(stream, protocol.MaxPreAuthPayload)
	if err != nil {
		return fmt.Errorf("read PING response: %w", err)
	}
	pong, err := protocol.ParseResponse(pongFrame)
	if err != nil {
		return err
	}
	if pongFrame.Type != protocol.TypePing.ResponseType() || !pong.OK {
		return fmt.Errorf("PING rejected: %v", pong.Error)
	}
	var pd protocol.PingData
	if err := json.Unmarshal(pong.Data, &pd); err != nil || pd.ServerTime <= 0 {
		return errors.New("invalid PING response")
	}
	return nil
}

func cmdHealthcheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "server.json", "config file path")
	addrFlag := fs.String("addr", "", "probe address (default derived from listen)")
	timeout := fs.Duration("timeout", 5*time.Second, "probe timeout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "healthcheck: 不接受位置参数: %v\n", fs.Args())
		return 2
	}
	cfg, err := config.LoadServer(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "healthcheck: 加载配置失败: %v\n", err)
		return 1
	}
	certPEM, err := os.ReadFile(cfg.CertFile)
	if err != nil {
		fmt.Fprintf(stderr, "healthcheck: 读取证书失败: %v\n", err)
		return 1
	}
	fp, err := certFingerprintFromPEM(certPEM)
	if err != nil {
		fmt.Fprintf(stderr, "healthcheck: %v\n", err)
		return 1
	}
	addr := *addrFlag
	if addr == "" {
		addr, err = deriveProbeAddr(cfg.Listen)
		if err != nil {
			fmt.Fprintf(stderr, "healthcheck: 推导探测地址失败: %v\n", err)
			return 1
		}
	}
	if *timeout <= 0 {
		*timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if err := probe(ctx, addr, fp); err != nil {
		fmt.Fprintf(stderr, "healthcheck: unhealthy: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "ok %s\n", addr)
	return 0
}
