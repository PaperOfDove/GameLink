// Command gamelink-client 是 Game Link（鸽链）客户端核心的无 GUI 命令行/测试入口。
// 它直接调用 github.com/game-link/game-link/client 的 Manager API，可用于：
//   - 房主：登记服务器与建房密钥、首次 TOFU 指纹确认、创建/运行网络、声明服务、
//     生成/更换邀请码、查看成员列表、踢人（含提示）、关闭房间；
//   - 成员：预览/导入邀请码、运行并在 127.77.x.y 回环地址建立端口映射；
//   - 运行：前台运行所有已启用网络（或指定网络），打印状态/事件，Ctrl+C 退出。
//
// 用法：gamelink-client [--data-dir DIR] [--json] <command> [flags] [args]
// 详见 usage()。退出码：0 成功；1 失败；2 用法错误；3 指纹待用户确认。
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

const cliName = "gamelink-client"

type globalOpts struct {
	dataDir string
	jsonOut bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	g := globalOpts{}
	fs := flag.NewFlagSet(cliName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&g.dataDir, "data-dir", "", "数据目录（默认：Windows %APPDATA%\\GameLink；其他系统 ~/.config/game-link）")
	fs.BoolVar(&g.jsonOut, "json", false, "机器可读 JSON 输出")
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "参数错误: %v\n", err)
		usage()
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		usage()
		return 2
	}
	cmd := rest[0]
	sub := ""
	if len(rest) > 1 && !strings.HasPrefix(rest[1], "-") {
		switch cmd {
		case "host", "service", "invite", "members", "member", "room", "network":
			sub = rest[1]
			rest = rest[1:]
		}
	}
	switch cmd {
	case "help", "-h", "--help":
		usageTo(os.Stdout)
		return 0
	case "version":
		printJSONOr(g, map[string]any{"client_version": client.ClientVersion, "protocol_version": 1}, func() {
			fmt.Printf("%s %s (协议版本 1)\n", cliName, client.ClientVersion)
		})
		return 0
	case "status":
		return cmdStatus(g, rest[1:])
	case "host":
		switch sub {
		case "add":
			return cmdHostAdd(g, rest[1:])
		case "trust":
			return cmdHostTrust(g, rest[1:])
		case "create":
			return cmdHostCreate(g, rest[1:])
		default:
			return usageErr("未知 host 子命令: %q", sub)
		}
	case "service":
		switch sub {
		case "add":
			return cmdServiceAdd(g, rest[1:])
		case "rm", "remove", "delete":
			return cmdServiceRemove(g, rest[1:])
		default:
			return usageErr("未知 service 子命令: %q", sub)
		}
	case "invite":
		switch sub {
		case "new":
			return cmdInviteNew(g, rest[1:])
		case "show":
			return cmdInviteShow(g, rest[1:])
		default:
			return usageErr("未知 invite 子命令: %q", sub)
		}
	case "members":
		if sub == "list" || sub == "" {
			return cmdMembersList(g, rest[1:])
		}
		return usageErr("未知 members 子命令: %q", sub)
	case "member":
		switch sub {
		case "kick":
			return cmdMemberKick(g, rest[1:])
		case "import":
			return cmdMemberImport(g, rest[1:])
		default:
			return usageErr("未知 member 子命令: %q", sub)
		}
	case "room":
		if sub == "close" {
			return cmdRoomClose(g, rest[1:])
		}
		return usageErr("未知 room 子命令: %q", sub)
	case "network":
		if sub == "rm" || sub == "remove" {
			return cmdNetworkRemove(g, rest[1:])
		}
		return usageErr("未知 network 子命令: %q", sub)
	case "run":
		return cmdRun(g, rest[1:])
	default:
		return usageErr("未知命令: %q", cmd)
	}
}

func usage() {
	usageTo(os.Stderr)
}

func usageTo(w io.Writer) {
	fmt.Fprint(w, `用法: gamelink-client [--data-dir DIR] [--json] <命令> [参数]

房主：
  host add --server ADDR --host-key KEY [--fingerprint HEX | --yes]
      登记服务器与建房密钥（敏感字段进入加密密钥存储）；TOFU 握手只取指纹、不发凭据。
      给出与服务端 init 输出一致的 --fingerprint（或交互 --yes）才会固定指纹；否则退出码 3。
  host trust --server ADDR [--fingerprint HEX | --yes]
      重新探测并核对、固定首次指纹。
  host create --server ADDR --name NAME
      在已固定指纹的服务器下创建房主网络（随机 network_id、分配唯一 127.77.x.y）。
  service add --network ID --name NAME --protocol tcp|udp --local-port P --external-port P [--service-id ID]
  service rm --network ID --service-id ID
  invite new --network ID --ttl 1d|3d|7d|never    生成/更换邀请码（新 key，旧码对新加入立即失效）
  invite show --network ID                         重新编码当前邀请码并显示是否过期
  members list --network ID                        列出成员（member_id、名称、在线、时间）
  member kick --network ID --member-id ID          踢出并吊销设备（只吊销设备，不吊销邀请码）
  room close --network ID                          关闭并删除服务端房间（旧邀请码全部失效）
  network rm --network ID                          停止并删除本地网络档案与密钥

成员与运行：
  member import --device-name NAME [--network-name NAME] --code CODE | CODE
      导入邀请码：固定指纹拨号 → 成员加入/恢复 → 保存 → 在 127.77.x.y 建立回环监听。
  run [--network ID] [--network ID ...] [--timeout 15s]
      前台运行全部已启用网络（或指定网络），保持端口映射；Ctrl+C 退出并释放监听。
  status                                           离线列出本地保存的服务器、网络与失效状态
  version                                          打印版本

通用：--data-dir DIR 指定数据目录；--json 输出机器可读 JSON。
退出码：0 成功；1 失败；2 用法错误；3 指纹待确认。
`)
}

func usageErr(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "用法错误: "+format+"\n", a...)
	usage()
	return 2
}

// openManager 按全局选项创建 Manager。
func openManager(g globalOpts, extra ...func(*client.Options)) (*client.Manager, error) {
	opts := client.Options{DataDir: g.dataDir}
	for _, f := range extra {
		f(&opts)
	}
	return client.NewManager(opts)
}

func printJSONOr(g globalOpts, v any, human func()) {
	if g.jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		return
	}
	human()
}

func fail(err error) int {
	if err == nil {
		return 1
	}
	code := client.ErrorCode(err)
	if code == "" {
		code = "ERROR"
	}
	fmt.Fprintf(os.Stderr, "错误 [%s]: %s\n", code, err.Error())
	return 1
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) (int, bool) {
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "参数错误: %v\n", err)
		fs.Usage()
		return 2, false
	}
	return 0, true
}

// multiString 是可重复的字符串参数（如 run --network A --network B）。
type multiString []string

func (m *multiString) String() string     { return strings.Join(*m, ",") }
func (m *multiString) Set(v string) error { *m = append(*m, v); return nil }

func parseNetworkID(m *client.Manager, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("缺少 --network")
	}
	sts := m.Statuses()
	for _, st := range sts {
		if st.NetworkID == raw {
			return st.NetworkID, nil
		}
	}
	// 允许唯一前缀匹配（至少 4 位）。
	if len(raw) >= 4 {
		var matches []string
		for _, st := range sts {
			if strings.HasPrefix(st.NetworkID, raw) {
				matches = append(matches, st.NetworkID)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			return "", &client.Error{Code: client.ErrCodeInvalidArgument, Message: fmt.Sprintf("network 前缀 %q 不唯一", raw), Terminal: true}
		}
	}
	return "", &client.Error{Code: client.ErrCodeNetworkNotFound, Message: fmt.Sprintf("未找到网络 %q（可用 status 查看）", raw), Terminal: true}
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func roleText(role string) string {
	if role == "host" {
		return "房主"
	}
	return "成员"
}

func stateText(st client.NetworkStatus) string {
	switch st.State {
	case client.StateOnline:
		if st.Role == "member" && !st.HostOnline {
			return "在线（房主离线）"
		}
		return "在线"
	case client.StateStopped:
		return "已停止"
	case client.StateConnecting:
		return "连接中"
	case client.StateReconnecting:
		return "重连中"
	case client.StateError:
		return "错误"
	}
	return string(st.State)
}

func expiresText(ts int64) string {
	if ts == 0 {
		return "长期有效"
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// printStatusHuman 打印单个网络状态（多行）。
func printStatusHuman(w io.Writer, st client.NetworkStatus) {
	fmt.Fprintf(w, "网络 %s「%s」[%s] 状态=%s", shortID(st.NetworkID), st.Name, roleText(st.Role), stateText(st))
	if st.ErrorCode != "" {
		fmt.Fprintf(w, " 错误码=%s", st.ErrorCode)
	}
	if st.ErrorMessage != "" {
		fmt.Fprintf(w, "\n  说明: %s", st.ErrorMessage)
	}
	fmt.Fprintf(w, "\n  network_id=%s 回环地址=%s 服务器=%s", st.NetworkID, st.LoopbackIP, st.ServerAddress)
	if st.FingerprintPinned {
		fmt.Fprintf(w, "\n  服务器指纹(已固定)=%s", st.ServerFingerprint)
	} else {
		fmt.Fprintf(w, "\n  服务器指纹=尚未确认")
	}
	if st.RoomName != "" {
		fmt.Fprintf(w, " 房间名=%s revision=%d 房主在线=%v", st.RoomName, st.Revision, st.HostOnline)
	}
	if st.Role == "member" {
		if st.MemberID != "" {
			fmt.Fprintf(w, " member_id=%s 设备名=%s", st.MemberID, st.DeviceName)
		}
		if st.Removed || st.NeedsInvite || st.RoomClosed {
			fmt.Fprintf(w, " 需要新邀请码(removed=%v needs_invite=%v room_closed=%v)", st.Removed, st.NeedsInvite, st.RoomClosed)
		}
	}
	fmt.Fprintln(w)
	if st.Invite != nil {
		if st.Invite.Available {
			fmt.Fprintf(w, "  邀请码: 有效期至 %s (长期=%v 已过期=%v)\n", expiresText(st.Invite.ExpiresAt), st.Invite.NeverExpires, st.Invite.Expired)
		} else {
			fmt.Fprintln(w, "  邀请码: 尚未生成")
		}
	}
	for _, s := range st.Services {
		if st.Role == "host" {
			fmt.Fprintf(w, "  服务 %s「%s」%s 本地目标 127.0.0.1:%d → 成员对外端口 %d\n", s.ServiceID, s.Name, s.Protocol, s.LocalPort, s.ExternalPort)
		} else {
			fmt.Fprintf(w, "  服务 %s「%s」%s 本地映射 %s 监听就绪=%v\n", s.ServiceID, s.Name, s.Protocol, s.ListenAddress, s.Listening)
		}
	}
	for _, le := range st.ListenErrors {
		fmt.Fprintf(w, "  [监听失败] %s %s: %s\n", le.Protocol, le.Address, le.Error)
	}
	if st.Role == "host" && len(st.Members) > 0 {
		fmt.Fprintf(w, "  成员(%d):\n", len(st.Members))
		for _, m := range st.Members {
			fmt.Fprintf(w, "    %s「%s」在线=%v 加入=%s 最近在线=%s\n", m.MemberID, m.DeviceName, m.Online, formatUnix(m.JoinedAt), formatUnix(m.LastSeenAt))
		}
	}
}

func formatUnix(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// ---------- status ----------

// cmdStatus 离线查看本地保存的服务器、网络档案与失效标志（不发起连接）。
func cmdStatus(g globalOpts, args []string) int {
	fs := newFlagSet("status")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	statuses := m.Statuses()
	hosts := m.HostInfos()
	printJSONOr(g, map[string]any{"data_dir": m.DataDir(), "secret_store": m.SecretStoreName(), "hosts": hosts, "networks": statuses}, func() {
		fmt.Printf("数据目录: %s（密钥存储: %s）\n", m.DataDir(), m.SecretStoreName())
		if len(hosts) == 0 && len(statuses) == 0 {
			fmt.Println("尚无任何房主服务器或网络。")
			return
		}
		for _, h := range hosts {
			fmt.Printf("服务器 %s", h.ServerAddress)
			if h.ServerName != "" {
				fmt.Printf("（%s）", h.ServerName)
			}
			if h.FingerprintPinned {
				fmt.Printf(" 指纹已固定=%s", h.ServerFingerprint)
			} else if h.Pending {
				fmt.Printf(" 指纹待确认=%s", h.PendingFingerprint)
			} else {
				fmt.Printf(" 指纹尚未探测/确认")
			}
			if h.HasHostKey {
				fmt.Printf(" 建房密钥=%s host_key_id=%s", h.HostKeyHint, h.HostKeyID)
			}
			fmt.Println()
		}
		for _, st := range statuses {
			fmt.Println("---")
			printStatusHuman(os.Stdout, st)
		}
	})
	return 0
}

// ---------- host add / trust ----------

type fpConfirmFlags struct {
	server      string
	hostKey     string
	fingerprint string
	yes         bool
	timeout     time.Duration
}

func parseFingerprint(hexStr string) (protocol.Fingerprint, error) {
	return protocol.ParseFingerprint(strings.ToLower(strings.TrimSpace(hexStr)))
}

func finishFingerprint(g globalOpts, m *client.Manager, server string, observed string, fpFlag string, yes bool) int {
	fmt.Printf("服务器 %s 的证书指纹（TOFU 探测，仅握手、未发送任何凭据）:\n  %s\n", server, observed)
	if fpFlag != "" {
		fpHex := strings.ToLower(strings.TrimSpace(fpFlag))
		if fpHex != observed {
			fmt.Fprintln(os.Stderr, "错误 [FINGERPRINT_MISMATCH]: 提供的 --fingerprint 与实测服务器指纹不一致，已拒绝固定。")
			fmt.Fprintln(os.Stderr, "请将上述实测指纹与服务端 init 输出核对；若不一致，可能存在中间人攻击。")
			return 1
		}
		fp, ferr := parseFingerprint(observed)
		if ferr != nil {
			return fail(&client.Error{Code: client.ErrCodeInvalidArgument, Message: "指纹格式不正确", Terminal: true, Err: ferr})
		}
		if err := m.ConfirmHostFingerprint(server, fp); err != nil {
			return fail(err)
		}
		fmt.Println("指纹与提供值一致，已确认并固定。")
		return 0
	}
	if yes {
		fmt.Print("请确认上述指纹与服务端 init 输出完全一致 [y/N]: ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		line = strings.ToLower(strings.TrimSpace(line))
		if line != "y" && line != "yes" {
			fmt.Println("未确认指纹；尚未固定，也未发送任何凭据。")
			return 3
		}
		fp, ferr := parseFingerprint(observed)
		if ferr != nil {
			return fail(&client.Error{Code: client.ErrCodeInvalidArgument, Message: "指纹格式不正确", Terminal: true, Err: ferr})
		}
		if err := m.ConfirmHostFingerprint(server, fp); err != nil {
			return fail(err)
		}
		fmt.Println("已确认并固定指纹。")
		return 0
	}
	fmt.Println("指纹尚未确认：请核对后执行 `host trust --server ... --fingerprint <指纹>`（或交互加 --yes）。")
	return 3
}

func cmdHostAdd(g globalOpts, args []string) int {
	fs := newFlagSet("host add")
	server := fs.String("server", "", "服务器地址 host[:port]（默认端口 443）")
	hostKey := fs.String("host-key", "", "建房密钥 glhost_...")
	fp := fs.String("fingerprint", "", "已核对的服务端证书指纹（64 位 hex）；与实测一致才固定")
	yes := fs.Bool("yes", false, "交互确认实测指纹")
	timeout := fs.Duration("timeout", 10*time.Second, "指纹探测超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *server == "" || *hostKey == "" {
		return usageErr("host add 需要 --server 与 --host-key")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	hi, err := m.AddHostServer(*server, *hostKey)
	if err != nil {
		return fail(err)
	}
	if g.jsonOut {
		// JSON 模式下也输出探测结果对象。
	}
	addr := hi.ServerAddress
	if hi.FingerprintPinned && *fp == "" && !*yes {
		printJSONOr(g, map[string]any{"host": hi, "confirmed": true}, func() {
			fmt.Printf("已登记服务器 %s（建房密钥: %s，host_key_id=%s）；指纹此前已固定: %s\n", addr, hi.HostKeyHint, hi.HostKeyID, hi.ServerFingerprint)
		})
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	observed, perr := m.ProbeHostFingerprint(ctx, addr)
	cancel()
	if perr != nil {
		return fail(perr)
	}
	if g.jsonOut {
		// 先尝试按提供值确认，再输出 JSON。
		code := finishConfirmJSON(m, addr, observed.String(), *fp, *yes)
		return code
	}
	return finishFingerprint(g, m, addr, observed.String(), *fp, *yes)
}

// finishConfirmJSON 在 --json 模式下完成确认并输出 JSON（不打印人类可读指纹行）。
func finishConfirmJSON(m *client.Manager, addr, observed, fpFlag string, yes bool) int {
	if fpFlag != "" {
		if strings.ToLower(strings.TrimSpace(fpFlag)) != observed {
			return fail(&client.Error{Code: client.ErrCodeFingerprintMismatch, Message: "提供的 --fingerprint 与实测服务器指纹不一致，已拒绝固定"})
		}
		fp, ferr := parseFingerprint(observed)
		if ferr != nil {
			return fail(&client.Error{Code: client.ErrCodeInvalidArgument, Message: "指纹格式不正确", Terminal: true, Err: ferr})
		}
		if err := m.ConfirmHostFingerprint(addr, fp); err != nil {
			return fail(err)
		}
		hi, _ := m.HostInfo(addr)
		printJSONOr(globalOpts{jsonOut: true}, map[string]any{"observed_fingerprint": observed, "confirmed": true, "host": hi}, func() {})
		return 0
	}
	if yes {
		fmt.Fprintf(os.Stderr, "请确认服务器 %s 的证书指纹与服务端 init 输出一致:\n  %s\n", addr, observed)
		// 交互确认在 JSON 模式同样读取 stdin。
		fmt.Fprint(os.Stderr, "确认一致？[y/N]: ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		line = strings.ToLower(strings.TrimSpace(line))
		if line != "y" && line != "yes" {
			printJSONOr(globalOpts{jsonOut: true}, map[string]any{"observed_fingerprint": observed, "confirmed": false, "pending": true}, func() {})
			return 3
		}
		fp, ferr := parseFingerprint(observed)
		if ferr != nil {
			return fail(&client.Error{Code: client.ErrCodeInvalidArgument, Message: "指纹格式不正确", Terminal: true, Err: ferr})
		}
		if err := m.ConfirmHostFingerprint(addr, fp); err != nil {
			return fail(err)
		}
		hi, _ := m.HostInfo(addr)
		printJSONOr(globalOpts{jsonOut: true}, map[string]any{"observed_fingerprint": observed, "confirmed": true, "host": hi}, func() {})
		return 0
	}
	hi, _ := m.HostInfo(addr)
	printJSONOr(globalOpts{jsonOut: true}, map[string]any{"observed_fingerprint": observed, "confirmed": false, "pending": true, "host": hi}, func() {})
	return 3
}

func cmdHostTrust(g globalOpts, args []string) int {
	fs := newFlagSet("host trust")
	server := fs.String("server", "", "服务器地址 host[:port]")
	fp := fs.String("fingerprint", "", "已核对的服务端证书指纹（64 位 hex）；与实测一致才固定")
	yes := fs.Bool("yes", false, "交互确认实测指纹")
	timeout := fs.Duration("timeout", 10*time.Second, "指纹探测超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *server == "" {
		return usageErr("host trust 需要 --server")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	observed, perr := m.ProbeHostFingerprint(ctx, *server)
	cancel()
	if perr != nil {
		return fail(perr)
	}
	if g.jsonOut {
		return finishConfirmJSON(m, normalizedOr(m, *server), observed.String(), *fp, *yes)
	}
	addr := *server
	if hi, ok := m.HostInfo(*server); ok {
		addr = hi.ServerAddress
	}
	return finishFingerprint(g, m, addr, observed.String(), *fp, *yes)
}

func normalizedOr(m *client.Manager, raw string) string {
	if hi, ok := m.HostInfo(raw); ok {
		return hi.ServerAddress
	}
	return strings.TrimSpace(raw)
}

// ---------- host create ----------

func cmdHostCreate(g globalOpts, args []string) int {
	fs := newFlagSet("host create")
	server := fs.String("server", "", "房主服务器地址")
	name := fs.String("name", "", "网络名称（1-96 字节）")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *server == "" || *name == "" {
		return usageErr("host create 需要 --server 与 --name")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	np, err := m.CreateHostNetwork(*server, *name)
	if err != nil {
		return fail(err)
	}
	printJSONOr(g, np, func() {
		fmt.Printf("已创建房主网络「%s」\n  network_id=%s\n  回环地址=%s（本机保留；房主侧不监听成员端口）\n  服务器=%s\n", np.Name, np.NetworkID, np.LoopbackIP, np.ServerAddress)
		fmt.Println("下一步：service add 声明服务、invite new 生成邀请码、run 运行网络。")
	})
	return 0
}

// ---------- service add / rm ----------

func hostNetworkAndConnect(g globalOpts, m *client.Manager, rawNID string, timeout time.Duration) (string, error) {
	nid, err := parseNetworkID(m, rawNID)
	if err != nil {
		return "", err
	}
	st, _ := m.Status(nid)
	if st.Role != "host" {
		return "", &client.Error{Code: client.ErrCodeNotHost, Message: "该网络是成员网络；只有房主可以声明服务/管理房间", Terminal: true}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := m.ConnectNetwork(ctx, nid); err != nil {
		return "", err
	}
	return nid, nil
}

func cmdServiceAdd(g globalOpts, args []string) int {
	fs := newFlagSet("service add")
	network := fs.String("network", "", "网络 ID（或唯一前缀）")
	name := fs.String("name", "", "服务名称")
	proto := fs.String("protocol", "tcp", "协议 tcp|udp")
	localPort := fs.Int("local-port", 0, "房主本机 127.0.0.1 目标端口")
	externalPort := fs.Int("external-port", 0, "成员侧对外端口")
	serviceID := fs.String("service-id", "", "可选：更新已有服务或指定新 service_id")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" || *name == "" || *localPort == 0 || *externalPort == 0 {
		return usageErr("service add 需要 --network --name --protocol --local-port --external-port")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := hostNetworkAndConnect(g, m, *network, *timeout)
	if err != nil {
		return fail(err)
	}
	sp, err := m.SetService(nid, client.ServiceInput{ServiceID: *serviceID, Name: *name, Protocol: *proto, LocalPort: *localPort, ExternalPort: *externalPort})
	if err != nil {
		return fail(err)
	}
	printJSONOr(g, sp, func() {
		fmt.Printf("服务已登记: %s「%s」%s\n  房主本地目标: 127.0.0.1:%d\n  成员回环监听: 127.77.x.y:%d\n", sp.ServiceID, sp.Name, sp.Protocol, sp.LocalPort, sp.ExternalPort)
	})
	return 0
}

func cmdServiceRemove(g globalOpts, args []string) int {
	fs := newFlagSet("service rm")
	network := fs.String("network", "", "网络 ID")
	serviceID := fs.String("service-id", "", "要删除的 service_id")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" || *serviceID == "" {
		return usageErr("service rm 需要 --network 与 --service-id")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := parseNetworkID(m, *network)
	if err != nil {
		return fail(err)
	}
	st, _ := m.Status(nid)
	if st.Role == "host" {
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		_ = m.ConnectNetwork(ctx, nid)
		cancel()
	}
	if err := m.DeleteService(nid, *serviceID); err != nil {
		return fail(err)
	}
	printJSONOr(g, map[string]any{"deleted": *serviceID, "network_id": nid}, func() {
		fmt.Printf("已删除服务 %s（网络 %s）\n", *serviceID, shortID(nid))
	})
	return 0
}

// ---------- invite new / show ----------

func parseTTL(s string) (time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1d", "1day", "24h":
		return invite.TTL1Day, nil
	case "3d", "3days", "72h":
		return invite.TTL3Days, nil
	case "7d", "7days", "168h":
		return invite.TTL7Days, nil
	case "never", "0", "forever", "long":
		return invite.TTLNever, nil
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return d, nil
	}
	return 0, fmt.Errorf("无效有效期 %q（可选 1d、3d、7d、never）", s)
}

func printInviteResult(g globalOpts, inv client.InviteResult) {
	printJSONOr(g, inv, func() {
		fmt.Printf("邀请码（发给成员，持有即凭证；请通过可信渠道传递）:\n\n%s\n\n", inv.Code)
		fmt.Printf("网络: %s\n有效期至: %s", inv.NetworkID, expiresText(inv.ExpiresAt))
		if inv.NeverExpires {
			fmt.Print("（长期有效，直到更换邀请码或关闭房间）")
		}
		if inv.Expired {
			fmt.Print("  [已过期：仅阻止新加入；已加入成员不受影响]")
		}
		fmt.Println()
		fmt.Println("注意：再次执行 invite new 会生成新邀请码，旧邀请码对新加入立即失效；房间内已加入成员凭设备身份继续，直到被踢出。")
	})
}

func cmdInviteNew(g globalOpts, args []string) int {
	fs := newFlagSet("invite new")
	network := fs.String("network", "", "网络 ID")
	ttlStr := fs.String("ttl", "1d", "有效期 1d|3d|7d|never")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" {
		return usageErr("invite new 需要 --network 与 --ttl")
	}
	ttl, terr := parseTTL(*ttlStr)
	if terr != nil {
		return usageErr("%v", terr)
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := hostNetworkAndConnect(g, m, *network, *timeout)
	if err != nil {
		return fail(err)
	}
	inv, err := m.GenerateInvite(nid, ttl)
	if err != nil {
		return fail(err)
	}
	printInviteResult(g, inv)
	return 0
}

func cmdInviteShow(g globalOpts, args []string) int {
	fs := newFlagSet("invite show")
	network := fs.String("network", "", "网络 ID")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" {
		return usageErr("invite show 需要 --network")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := parseNetworkID(m, *network)
	if err != nil {
		return fail(err)
	}
	inv, err := m.CurrentInvite(nid)
	if err != nil {
		return fail(err)
	}
	printInviteResult(g, inv)
	return 0
}

// ---------- members list / member kick ----------

func cmdMembersList(g globalOpts, args []string) int {
	fs := newFlagSet("members list")
	network := fs.String("network", "", "网络 ID")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" {
		return usageErr("members list 需要 --network")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := hostNetworkAndConnect(g, m, *network, *timeout)
	if err != nil {
		return fail(err)
	}
	ms, err := m.Members(nid)
	if err != nil {
		return fail(err)
	}
	printJSONOr(g, ms, func() {
		if len(ms) == 0 {
			fmt.Printf("网络 %s 暂无成员。\n", shortID(nid))
			return
		}
		fmt.Printf("成员列表（网络 %s，共 %d 人）:\n", shortID(nid), len(ms))
		for _, mb := range ms {
			online := "离线"
			if mb.Online {
				online = "在线"
			}
			fmt.Printf("  %s  %-20s %s  加入=%s  最近在线=%s\n", mb.MemberID, mb.DeviceName, online, formatUnix(mb.JoinedAt), formatUnix(mb.LastSeenAt))
		}
	})
	return 0
}

func cmdMemberKick(g globalOpts, args []string) int {
	fs := newFlagSet("member kick")
	network := fs.String("network", "", "网络 ID")
	memberID := fs.String("member-id", "", "要踢出的成员 member_id")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" || *memberID == "" {
		return usageErr("member kick 需要 --network 与 --member-id")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := hostNetworkAndConnect(g, m, *network, *timeout)
	if err != nil {
		return fail(err)
	}
	kr, err := m.KickMember(nid, *memberID)
	if err != nil {
		return fail(err)
	}
	printJSONOr(g, kr, func() {
		fmt.Printf("已踢出成员 %s。\n提示: %s\n当前成员数: %d\n", *memberID, kr.Notice, len(kr.Room.Members))
	})
	return 0
}

// ---------- room close ----------

func cmdRoomClose(g globalOpts, args []string) int {
	fs := newFlagSet("room close")
	network := fs.String("network", "", "网络 ID")
	timeout := fs.Duration("timeout", 20*time.Second, "连接与操作超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" {
		return usageErr("room close 需要 --network")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := hostNetworkAndConnect(g, m, *network, *timeout)
	if err != nil {
		return fail(err)
	}
	if err := m.CloseRoom(nid); err != nil {
		return fail(err)
	}
	printJSONOr(g, map[string]any{"closed": true, "network_id": nid}, func() {
		fmt.Printf("已关闭并删除服务端房间 %s：在线成员已被移出，旧邀请码全部失效；本机已清除当前邀请密钥并停用该网络。\n", shortID(nid))
		fmt.Println("如需重新开放：run/连接该网络重建房间后，再执行 invite new 生成新的邀请码。")
	})
	return 0
}

// ---------- network rm ----------

func cmdNetworkRemove(g globalOpts, args []string) int {
	fs := newFlagSet("network rm")
	network := fs.String("network", "", "网络 ID")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *network == "" {
		return usageErr("network rm 需要 --network")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	nid, err := parseNetworkID(m, *network)
	if err != nil {
		return fail(err)
	}
	if err := m.RemoveNetwork(nid); err != nil {
		return fail(err)
	}
	printJSONOr(g, map[string]any{"removed": true, "network_id": nid}, func() {
		fmt.Printf("已删除本地网络档案 %s 及其密钥（若为在线房主网络，已尽力关闭服务端房间）。\n", shortID(nid))
	})
	return 0
}

// ---------- member import ----------

func cmdMemberImport(g globalOpts, args []string) int {
	fs := newFlagSet("member import")
	deviceName := fs.String("device-name", "", "展示给房主的设备名称（默认：系统主机名）")
	networkName := fs.String("network-name", "", "本机显示的网络名称（可选）")
	codeFlag := fs.String("code", "", "邀请码 GLI1-...（也可作为位置参数传入）")
	timeout := fs.Duration("timeout", 20*time.Second, "导入与加入超时")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "参数错误: %v\n", err)
		return 2
	}
	code := strings.TrimSpace(*codeFlag)
	if code == "" && fs.NArg() > 0 {
		code = strings.TrimSpace(strings.Join(fs.Args(), ""))
	}
	if code == "" {
		return usageErr("member import 需要邀请码（位置参数或 --code）")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(err)
	}
	defer m.Close()
	pv, err := m.PreviewInvite(code)
	if err != nil {
		return fail(err)
	}
	if !g.jsonOut {
		fmt.Printf("邀请码预览: 服务器=%s 网络=%s 有效期至=%s", pv.ServerAddress, pv.NetworkID, expiresText(pv.ExpiresAt))
		if pv.NeverExpires {
			fmt.Print("（长期有效）")
		}
		if pv.ExpiredLocally {
			fmt.Print(" [本机时钟显示已过期，服务端为准]")
		}
		if pv.AlreadyImported {
			fmt.Printf(" [本机已导入，角色=%s，将沿用设备身份/回环地址]", roleText(pv.ExistingRole))
		}
		fmt.Println()
		fmt.Println("正在验证服务器指纹并加入网络…")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	np, err := m.ImportInvite(ctx, code, client.ImportOptions{DeviceName: *deviceName, NetworkName: *networkName})
	cancel()
	if err != nil {
		return fail(err)
	}
	st, _ := m.Status(np.NetworkID.String())
	printJSONOr(g, map[string]any{"network": np, "status": st}, func() {
		fmt.Printf("已导入并加入网络「%s」\n", np.Name)
		printStatusHuman(os.Stdout, st)
		fmt.Println("提示：本命令执行完毕即退出（成员会离线但保留成员记录）；请运行 `gamelink-client run` 保持在线与端口映射。")
	})
	return 0
}

// ---------- run ----------

func cmdRun(g globalOpts, args []string) int {
	fs := newFlagSet("run")
	var networks multiString
	fs.Var(&networks, "network", "要运行的网络 ID（可重复；缺省为全部已启用网络）")
	timeout := fs.Duration("timeout", 15*time.Second, "首次就绪等待超时")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	opts := client.Options{DataDir: g.dataDir}
	m, err := client.NewManager(opts)
	if err != nil {
		return fail(err)
	}
	defer m.Close()

	var targets []string
	if len(networks) > 0 {
		for _, raw := range networks {
			nid, nerr := parseNetworkID(m, raw)
			if nerr != nil {
				return fail(nerr)
			}
			targets = append(targets, nid)
		}
	} else {
		for _, st := range m.Statuses() {
			if st.Enabled && !st.Removed && !st.NeedsInvite && !st.RoomClosed {
				targets = append(targets, st.NetworkID)
			}
		}
	}
	if len(targets) == 0 {
		fmt.Fprintln(os.Stderr, "没有可运行（已启用）的网络：请先 host create / member import，或指定 --network。")
		return 1
	}

	events := m.Subscribe()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	anyStarted := false
	for _, nid := range targets {
		if serr := m.StartNetwork(nid); serr != nil {
			fmt.Fprintf(os.Stderr, "网络 %s 启动失败 [%s]: %v\n", shortID(nid), client.ErrorCode(serr), serr)
			continue
		}
		anyStarted = true
		wctx, wcancel := context.WithTimeout(ctx, *timeout)
		werr := m.WaitReady(wctx, nid)
		wcancel()
		if werr != nil {
			if st, ok := m.Status(nid); ok {
				fmt.Fprintf(os.Stderr, "网络 %s 尚未就绪 [%s]: %s（将在后台继续重连）\n", shortID(nid), st.ErrorCode, st.ErrorMessage)
			} else {
				fmt.Fprintf(os.Stderr, "网络 %s 等待就绪失败: %v\n", shortID(nid), werr)
			}
		}
	}
	if !anyStarted {
		return 1
	}

	printJSONOr(g, map[string]any{"running": true, "data_dir": m.DataDir(), "networks": m.Statuses()}, func() {
		fmt.Printf("Game Link 客户端运行中（数据目录 %s，密钥存储 %s）。Ctrl+C 退出。\n", m.DataDir(), m.SecretStoreName())
		for _, st := range m.Statuses() {
			if containsString(targets, st.NetworkID) {
				fmt.Println("---")
				printStatusHuman(os.Stdout, st)
			}
		}
	})
	if g.jsonOut {
		// JSON 模式：逐行输出事件 JSON（NDJSON）。
		enc := json.NewEncoder(os.Stdout)
		runEventLoop(ctx, m, events, func(ev client.Event) { _ = enc.Encode(ev) })
		return 0
	}
	seen := map[string]string{}
	runEventLoop(ctx, m, events, func(ev client.Event) {
		if !containsString(targets, ev.NetworkID) {
			return
		}
		st := ev.Status
		if st == nil {
			return
		}
		line := fmt.Sprintf("状态=%s 房主在线=%v 已连接=%v 错误=%s", stateText(*st), st.HostOnline, st.Connected, st.ErrorCode)
		key := line + "|" + fmt.Sprint(servicesFingerprint(st.Services))
		if seen[st.NetworkID] == key {
			return
		}
		seen[st.NetworkID] = key
		ts := time.Unix(ev.At, 0).Format("15:04:05")
		fmt.Printf("[%s] 网络 %s「%s」[%s] %s\n", ts, shortID(st.NetworkID), st.Name, roleText(st.Role), line)
		if st.ErrorMessage != "" {
			fmt.Printf("          说明: %s\n", st.ErrorMessage)
		}
		for _, s := range st.Services {
			if st.Role == "member" {
				fmt.Printf("          映射 %s「%s」%s → %s（监听就绪=%v）\n", s.ServiceID, s.Name, s.Protocol, s.ListenAddress, s.Listening)
			} else {
				fmt.Printf("          服务 %s「%s」%s 本地 127.0.0.1:%d → 对外端口 %d\n", s.ServiceID, s.Name, s.Protocol, s.LocalPort, s.ExternalPort)
			}
		}
		for _, le := range st.ListenErrors {
			fmt.Printf("          [监听失败] %s %s: %s\n", le.Protocol, le.Address, le.Error)
		}
	})
	return 0
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func servicesFingerprint(svcs []client.ServiceStatus) string {
	parts := make([]string, 0, len(svcs))
	for _, s := range svcs {
		parts = append(parts, fmt.Sprintf("%s/%s/%s/%v", s.ServiceID, s.Protocol, s.ListenAddress, s.Listening))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func runEventLoop(ctx context.Context, m *client.Manager, events <-chan client.Event, handle func(client.Event)) {
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "\n正在退出：关闭连接与本地监听…")
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			handle(ev)
		}
	}
}
