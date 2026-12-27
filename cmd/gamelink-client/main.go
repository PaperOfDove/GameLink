// gamelink-client 是 Game Link（鸽链）v0.2.6 客户端核心的命令行入口（无 GUI 的测试/运维工具）。
// 完整能力：服务器管理（含 TOFU 指纹确认）、房主建网/删除网络、成员导入/恢复、全局昵称与只读设备名、
// 四级角色与成员管理、每成员邀请码（玩家固定 10 分钟）、自建隧道 CRUD/启停/锁定/解锁与托盘批量开关语义、
// 可选 VLAN（虚拟局域网）扩展能力查询/房间 CRUD/自动与静态租约/覆盖层数据监听（v0.2.5）。
// 所有操作与图形客户端共用同一 client.Manager API；--json 输出机器可读结果。
// 退出码：0 成功；1 失败；2 用法错误；3 服务器指纹待用户确认（host trust 未带 --yes）。
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

const cliName = "gamelink-client"

func main() {
	os.Exit(runWithIO(os.Args[1:], os.Stdout, os.Stderr))
}

// run 供测试调用（默认 stdout/stderr）。
func run(args []string) int { return runWithIO(args, os.Stdout, os.Stderr) }

type globalOpts struct {
	dataDir string
	jsonOut bool
	timeout time.Duration
	out     io.Writer
	errOut  io.Writer
}

func runWithIO(args []string, stdout, stderr io.Writer) int {
	g := globalOpts{timeout: 20 * time.Second, out: stdout, errOut: stderr}
	// 先解析全局选项（可出现在命令前）。
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "--data-dir":
			if i+1 >= len(args) {
				return usageErr(g, "--data-dir 需要参数")
			}
			g.dataDir = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--data-dir="):
			g.dataDir = strings.TrimPrefix(a, "--data-dir=")
			i++
		case a == "--json":
			g.jsonOut = true
			i++
		case a == "--timeout":
			if i+1 >= len(args) {
				return usageErr(g, "--timeout 需要秒数")
			}
			sec, err := strconv.Atoi(args[i+1])
			if err != nil || sec <= 0 {
				return usageErr(g, "--timeout 需要正整数秒数")
			}
			g.timeout = time.Duration(sec) * time.Second
			i += 2
		default:
			goto parsed
		}
	}
parsed:
	rest := args[i:]
	if len(rest) == 0 {
		usageTo(g.errOut)
		return 2
	}
	cmd := rest[0]
	sub := rest[1:]
	switch cmd {
	case "help", "-h", "--help", "/?":
		usageTo(g.out)
		return 0
	case "version", "--version":
		if g.jsonOut {
			printJSON(g, map[string]any{"name": cliName, "version": client.ClientVersion, "protocol": protocol.ProtocolVersion, "alpn": protocol.ALPN})
		} else {
			fmt.Fprintf(g.out, "%s %s (gamelink/%d, ALPN %s)\n", cliName, client.ClientVersion, protocol.ProtocolVersion, protocol.ALPN)
		}
		return 0
	case "status":
		return cmdStatus(g, sub)
	case "profile":
		return cmdProfile(g, sub)
	case "host":
		return cmdHost(g, sub)
	case "network":
		return cmdNetwork(g, sub)
	case "member", "members":
		return cmdMember(g, sub)
	case "invite":
		return cmdInvite(g, sub)
	case "tunnel":
		return cmdTunnel(g, sub)
	case "vlan":
		return cmdVLAN(g, sub)
	case "import":
		return cmdImport(g, sub)
	case "preview":
		return cmdPreview(g, sub)
	case "run":
		return cmdRun(g, sub)
	default:
		return usageErr(g, "未知命令: %q", cmd)
	}
}

// ---- vlan（v0.2.5 可选 VLAN 扩展） ----

func cmdVLAN(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "vlan 需要子命令: status | capabilities | refresh | rooms | room | create | update | delete | join | leave | lease | stats | listen")
	}
	sub := args[0]
	rest := args[1:]
	fs := newFlagSet(g, "vlan "+sub)
	network := fs.String("network", "", "网络 ID")
	room := fs.String("room", "", "VLAN 房间 ID（16 位 hex）")
	name := fs.String("name", "", "房间名称")
	subnet := fs.String("subnet", "", "房间子网（RFC1918 规范 IPv4 CIDR，/16../29，如 10.42.0.0/24）")
	poolStart := fs.String("pool-start", "", "自动分配池起始 IPv4（含）")
	poolEnd := fs.String("pool-end", "", "自动分配池结束 IPv4（含）")
	staticStart := fs.String("static-start", "", "可选静态范围起始 IPv4（含；与 --static-end 同时给出）")
	staticEnd := fs.String("static-end", "", "可选静态范围结束 IPv4（含）")
	mode := fs.String("mode", protocol.VLANModeAuto, "租约模式 auto|static")
	ip := fs.String("ip", "", "static 模式请求的 IPv4 地址")
	seconds := fs.Int("seconds", 0, "listen 监听秒数（默认使用 --timeout）")
	if code, ok := parseFlags(g, fs, rest); !ok {
		return code
	}
	if *network == "" {
		return usageErr(g, "vlan %s 需要 --network", sub)
	}
	switch sub {
	case "status", "capabilities", "refresh", "rooms", "room", "create", "update", "delete", "join", "leave", "lease", "stats", "listen":
	default:
		return usageErr(g, "未知 vlan 子命令: %q", sub)
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	nid, perr := parseNetworkID(*network)
	if perr != nil {
		return fail(g, perr)
	}
	ctx, cancel := g.ctx()
	defer cancel()
	if eerr := ensureOnline(ctx, m, nid); eerr != nil {
		return fail(g, eerr)
	}
	printVS := func(vs client.VLANStatus, msg string) int {
		if g.jsonOut {
			printJSON(g, vs)
		} else {
			if msg != "" {
				fmt.Fprintln(g.out, msg)
			}
			printVLANStatus(g, vs)
		}
		return 0
	}
	in := client.VLANRoomInput{Name: *name, Subnet: *subnet, PoolStart: *poolStart, PoolEnd: *poolEnd, StaticStart: *staticStart, StaticEnd: *staticEnd}
	switch sub {
	case "capabilities":
		caps, cerr := m.QueryCapabilities(ctx, nid)
		if cerr != nil {
			return fail(g, cerr)
		}
		if g.jsonOut {
			printJSON(g, caps)
		} else {
			fmt.Fprintf(g.out, "服务端能力来源: %s  VLAN 支持: %v  能力: %v\n", caps.Source, caps.VLANSupported, caps.Capabilities)
			if caps.VLANSupported && caps.VLAN != nil {
				fmt.Fprintf(g.out, "VLAN 限额: MTU=%d max_packet=%d max_datagram=%d max_fragments=%d rooms/network=%d leases/room=%d pps/conn=%d pps/room=%d Bps/conn=%d Bps/room=%d\n",
					caps.VLAN.MTU, caps.VLAN.MaxPacketSize, caps.VLAN.MaxDatagramSize, caps.VLAN.MaxFragments, caps.VLAN.MaxRoomsPerNetwork, caps.VLAN.MaxLeasesPerRoom,
					caps.VLAN.PacketsPerSecondPerConn, caps.VLAN.PacketsPerSecondPerRoom, caps.VLAN.BytesPerSecondPerConn, caps.VLAN.BytesPerSecondPerRoom)
			} else if caps.UnsupportedReason != "" {
				fmt.Fprintf(g.out, "说明: %s\n", caps.UnsupportedReason)
			}
		}
		return 0
	case "status":
		caps, cerr := m.QueryCapabilities(ctx, nid)
		if cerr != nil {
			return fail(g, cerr)
		}
		if caps.VLANSupported {
			vs, rerr := m.RefreshVLAN(ctx, nid)
			if rerr != nil {
				return fail(g, rerr)
			}
			stats, _ := m.VLANDataStats(nid)
			if g.jsonOut {
				printJSON(g, map[string]any{"vlan": vs, "data_stats": stats})
			} else {
				printVLANStatus(g, vs)
				fmt.Fprintf(g.out, "数据面计数: 发送包=%d 分片=%d 发送丢弃=%d 发送拒绝=%d 接收包=%d 接收丢弃=%d 队列丢弃=%d\n",
					stats.PacketsSent, stats.DatagramsSent, stats.SendDropped, stats.SendRejected, stats.PacketsReceived, stats.ReceiveDropped, stats.QueueDropped)
			}
			return 0
		}
		vs, ok := m.VLANStatus(nid)
		if !ok {
			return fail(g, &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true})
		}
		stats, _ := m.VLANDataStats(nid)
		if g.jsonOut {
			printJSON(g, map[string]any{"vlan": vs, "data_stats": stats, "capabilities": caps})
		} else {
			fmt.Fprintf(g.out, "服务端不支持/未启用 VLAN（能力来源: %s，能力: %v）\n", caps.Source, caps.Capabilities)
			if caps.UnsupportedReason != "" {
				fmt.Fprintf(g.out, "说明: %s\n", caps.UnsupportedReason)
			}
		}
		return 0
	case "refresh":
		vs, rerr := m.RefreshVLAN(ctx, nid)
		if rerr != nil {
			return fail(g, rerr)
		}
		return printVS(vs, "已刷新 VLAN 房间/租约快照")
	case "rooms":
		vs, rerr := m.RefreshVLAN(ctx, nid)
		if rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, vs.Rooms)
			return 0
		}
		if len(vs.Rooms) == 0 {
			fmt.Fprintln(g.out, "（无 VLAN 房间）")
			return 0
		}
		for _, r := range vs.Rooms {
			fmt.Fprintf(g.out, "%s 「%s」 子网:%s 自动池:%s-%s 静态:%s-%s 创建:%s 更新:%s 租约:%d\n",
				r.RoomID, r.Name, r.Subnet, r.PoolStart, r.PoolEnd, dashIP(r.StaticStart), dashIP(r.StaticEnd), formatUnix(r.CreatedAt), formatUnix(r.UpdatedAt), countRoomLeases(vs, r.RoomID))
		}
		return 0
	case "room":
		if *room == "" {
			return usageErr(g, "vlan room 需要 --network 与 --room")
		}
		if _, rerr := m.RefreshVLAN(ctx, nid); rerr != nil {
			return fail(g, rerr)
		}
		d, derr := m.VLANRoomDetail(nid, *room)
		if derr != nil {
			return fail(g, derr)
		}
		if g.jsonOut {
			printJSON(g, d)
			return 0
		}
		r := d.Room
		fmt.Fprintf(g.out, "房间 %s 「%s」 子网:%s 自动池:%s-%s 静态:%s-%s\n", r.RoomID, r.Name, r.Subnet, r.PoolStart, r.PoolEnd, dashIP(r.StaticStart), dashIP(r.StaticEnd))
		if len(d.Leases) == 0 {
			fmt.Fprintln(g.out, "租约: （无）")
		} else {
			for _, l := range d.Leases {
				own := ""
				if d.MyLease != nil && d.MyLease.IP == l.IP && d.MyLease.RoomID == l.RoomID {
					own = "  ← 本机"
				}
				fmt.Fprintf(g.out, "  - %s/%-32s %s mode:%s assigned:%s updated:%s%s\n", l.OwnerType, l.OwnerID, l.IP, l.Mode, formatUnix(l.AssignedAt), formatUnix(l.UpdatedAt), own)
			}
		}
		return 0
	case "create":
		if *name == "" || *subnet == "" || *poolStart == "" || *poolEnd == "" {
			return usageErr(g, "vlan create 需要 --name --subnet --pool-start --pool-end（可选 --static-start --static-end）")
		}
		vs, cerr := m.CreateVLANRoom(ctx, nid, in)
		if cerr != nil {
			return fail(g, cerr)
		}
		return printVS(vs, "已创建 VLAN 房间")
	case "update":
		if *room == "" || *name == "" || *subnet == "" || *poolStart == "" || *poolEnd == "" {
			return usageErr(g, "vlan update 需要 --room --name --subnet --pool-start --pool-end（可选 --static-start --static-end）")
		}
		vs, uerr := m.UpdateVLANRoom(ctx, nid, *room, in)
		if uerr != nil {
			return fail(g, uerr)
		}
		return printVS(vs, "已更新 VLAN 房间（不再合法的既有租约已由服务端校正）")
	case "delete":
		if *room == "" {
			return usageErr(g, "vlan delete 需要 --network 与 --room")
		}
		vs, derr := m.DeleteVLANRoom(ctx, nid, *room)
		if derr != nil {
			return fail(g, derr)
		}
		return printVS(vs, "已删除 VLAN 房间及其全部租约")
	case "join":
		if *room == "" {
			return usageErr(g, "vlan join 需要 --network 与 --room（--mode auto|static；static 需 --ip）")
		}
		vs, jerr := m.JoinVLAN(ctx, nid, *room, client.VLANJoinOptions{Mode: *mode, RequestedIP: *ip})
		if jerr != nil {
			return fail(g, jerr)
		}
		return printVS(vs, "已加入 VLAN 房间")
	case "leave":
		if *room == "" {
			return usageErr(g, "vlan leave 需要 --network 与 --room")
		}
		vs, lerr := m.LeaveVLAN(ctx, nid, *room)
		if lerr != nil {
			return fail(g, lerr)
		}
		return printVS(vs, "已请求离开 VLAN 房间（幂等）")
	case "lease":
		if *room == "" {
			return usageErr(g, "vlan lease 需要 --network --room --mode auto|static（static 需 --ip）")
		}
		vs, lerr := m.RequestVLANLease(ctx, nid, *room, client.VLANLeaseOptions{Mode: *mode, RequestedIP: *ip})
		if lerr != nil {
			return fail(g, lerr)
		}
		return printVS(vs, "已变更 VLAN 租约")
	case "stats":
		stats, ok := m.VLANDataStats(nid)
		if !ok {
			return fail(g, &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true})
		}
		if g.jsonOut {
			printJSON(g, stats)
		} else {
			fmt.Fprintf(g.out, "发送包=%d 分片=%d 发送丢弃=%d 发送拒绝=%d 接收包=%d 接收丢弃=%d 队列丢弃=%d\n",
				stats.PacketsSent, stats.DatagramsSent, stats.SendDropped, stats.SendRejected, stats.PacketsReceived, stats.ReceiveDropped, stats.QueueDropped)
		}
		return 0
	case "listen":
		wait := *seconds
		if wait <= 0 {
			wait = int(g.timeout / time.Second)
			if wait <= 0 {
				wait = 1
			}
		}
		if herr := m.SetVLANPacketHandler(func(p client.VLANPacket) {
			if g.jsonOut {
				_ = json.NewEncoder(g.out).Encode(p)
			} else {
				fmt.Fprintf(g.out, "%s %s → %s (%d bytes): %s\n", p.RoomID, p.SrcIP, p.DstIP, len(p.Packet), hex.EncodeToString(p.Packet))
			}
		}); herr != nil {
			return fail(g, herr)
		}
		timer := time.NewTimer(time.Duration(wait) * time.Second)
		defer timer.Stop()
		<-timer.C
		return 0
	}
	return 2
}

func dashIP(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func countRoomLeases(vs client.VLANStatus, rid protocol.VLANRoomID) int {
	n := 0
	for _, l := range vs.Leases {
		if l.RoomID == rid {
			n++
		}
	}
	return n
}

func printVLANStatus(g globalOpts, vs client.VLANStatus) {
	fmt.Fprintf(g.out, "网络: %s  VLAN 支持: %v（已获知能力:%v，已连接:%v） 能力: %v\n", vs.NetworkID, vs.Supported, vs.CapabilityKnown, vs.Connected, vs.Capabilities)
	if vs.UnsupportedReason != "" && !vs.Supported {
		fmt.Fprintf(g.out, "说明: %s\n", vs.UnsupportedReason)
	}
	if vs.Capability != nil {
		c := vs.Capability
		fmt.Fprintf(g.out, "能力限额: MTU=%d max_packet=%d max_datagram=%d max_fragments=%d rooms/network=%d leases/room=%d\n", c.MTU, c.MaxPacketSize, c.MaxDatagramSize, c.MaxFragments, c.MaxRoomsPerNetwork, c.MaxLeasesPerRoom)
	}
	fmt.Fprintf(g.out, "同步: %v  数据面可用: %v  可管理房间: %v  可加入: %v\n", vs.Synced, vs.Active, vs.CanManageRooms, vs.CanJoin)
	if vs.StateKnown {
		fmt.Fprintf(g.out, "房间（%d）:\n", len(vs.Rooms))
		for _, r := range vs.Rooms {
			fmt.Fprintf(g.out, "  - %s 「%s」 子网:%s 自动池:%s-%s 静态:%s-%s 租约:%d\n", r.RoomID, r.Name, r.Subnet, r.PoolStart, r.PoolEnd, dashIP(r.StaticStart), dashIP(r.StaticEnd), countRoomLeases(vs, r.RoomID))
		}
		fmt.Fprintf(g.out, "租约（%d）:\n", len(vs.Leases))
		for _, l := range vs.Leases {
			own := ""
			if vs.MyLease != nil && l.RoomID == vs.MyLease.RoomID && l.IP == vs.MyLease.IP && l.OwnerType == vs.MyLease.OwnerType && l.OwnerID == vs.MyLease.OwnerID {
				own = "  ← 本机"
			}
			fmt.Fprintf(g.out, "  - %s/%-32s 房间:%s IP:%s mode:%s%s\n", l.OwnerType, l.OwnerID, l.RoomID, l.IP, l.Mode, own)
		}
	}
	if vs.MyLease != nil {
		roomName := "-"
		if vs.MyRoom != nil {
			roomName = vs.MyRoom.Name
		}
		fmt.Fprintf(g.out, "自身租约: 房间 %s「%s」 IP %s mode:%s assigned:%s updated:%s\n", vs.MyLease.RoomID, roomName, vs.MyLease.IP, vs.MyLease.Mode, formatUnix(vs.MyLease.AssignedAt), formatUnix(vs.MyLease.UpdatedAt))
	} else {
		fmt.Fprintln(g.out, "自身租约: （无）")
	}
}

func usageTo(w io.Writer) {
	fmt.Fprintf(w, `%s %s — Game Link（鸽链）v0.2.6 客户端核心命令行（gamelink/2）

用法: %s [--data-dir DIR] [--json] [--timeout 秒] <命令> [参数]

全局选项:
  --data-dir DIR   客户端数据目录（默认 %%APPDATA%%\GameLink；配置/DPAPI 密钥/本地状态）
  --json           以 JSON 输出结果（便于脚本/测试）
  --timeout 秒     单次操作/等待的默认超时（默认 20）

资料与设备:
  profile show                       全局昵称、自动采集的只读设备名、当前设备指纹哈希（仅哈希）
  profile nickname <昵称|--clear>    设置/清空全局昵称（trim；宽度 ≤16：中文/全角/emoji 记 2、ASCII 记 1）；
                                     自动同步到所有在线网络身份（离线网络重连时同步）

服务器（房主）:
  host list                         列出房主服务器概览（指纹固定状态、建房密钥掩码提示、关联网络）
  host add --server ADDR --host-key KEY   添加/更新服务器与建房密钥（密钥仅加密保存，仅显示掩码）
  host trust --server ADDR [--fingerprint HEX] [--yes]
                                    首次 TOFU：仅握手探测证书指纹（不发送凭据）；无 --yes 时打印指纹并退出码 3 等待核对；
                                     带 --yes 且与 --fingerprint（或探测值）一致时固定
  host rename --server ADDR --name 备注名   设置备注名
  host rm --server ADDR             移除未被房主网络引用的服务器
  host create --server ADDR --name 网络名   在已固定指纹的服务器上创建持久化网络（NETWORK_CREATE）并上线
  host networks --server ADDR       列出该服务器的房主网络

网络生命周期:
  network list                      列出全部网络状态
  network show --network ID         显示单个网络详情
  network start --network ID        启动/恢复网络（清除终态、启用并连接）
  network stop --network ID         仅停止本地连接（置 Enabled=false，不删除远端网络）
  network enable|disable --network ID
  network refresh --network ID      主动拉取最新快照与可见邀请列表
  network delete --network ID       仅房主：显式永久删除服务端网络（清除成员/邀请/隧道/封禁指纹）
  network remove --network ID       仅从本机移除档案（不向服务端发送删除）；成员“忘记网络”用此命令
  network delete 不会由 stop/remove/退出触发；房主退出只关闭本机连接。

成员与角色（管理员管理低阶；玩家/访客无越权入口）:
  member list --network ID          列出成员（角色/昵称/设备名/在线）
  member role --network ID --member ID --role admin|player|guest|2|3|4
                                    房主：任意成员→2/3/4；管理员：仅玩家↔访客
  member kick --network ID --member ID
                                    踢出（删除其全部隧道、作废其邀请、永久拉黑其设备指纹并断开连接）

邀请码（每人同一时刻一张 active；全部加入为访客；仅自己可见明文）:
  invite new --network ID [--ttl 1d|3d|7d|never|600|600s]
                                    房主/管理员：1d/3d/7d/never；玩家固定 600（其它值报 INVITE_TTL_INVALID）
  invite refresh --network ID       刷新/更换自己的邀请码（玩家固定 600 秒；房主/管理员沿用当前 TTL，默认 1d）
  invite show --network ID          显示自己当前可分享的完整 GLI2 邀请码（仅本地生成，不来自服务端）
  invite list --network ID          列出当前角色可见的邀请记录元数据（同步拉取最新；永不含他人密钥/哈希）
  invite revoke --network ID --invite ID   按角色可见范围撤销（仅 active 可撤销）

自建隧道（房主/管理员/玩家；访客保留隧道仅可删除）:
  tunnel list --network ID          列出网络内全部隧道及其锁/配额/保留/在线状态
  tunnel create --network ID --name N --protocol tcp|udp --local-port P --external-port P [--service-id ID]
  tunnel update --network ID --service ID --name N --protocol tcp|udp --local-port P --external-port P
  tunnel enable|disable --network ID --service ID
                                    所有者启停；被锁/配额禁用/访客保留不能启用；停用对被锁隧道仍允许
  tunnel delete --network ID --service ID
                                    所有者始终可删自己的；房主可删任意；管理员可删玩家/访客的
  tunnel lock|unlock --network ID --service ID
                                    管理员仅锁玩家隧道(admin 级)/仅解 admin 级；房主锁管理员/玩家隧道(host 级)/可解任意级别
  tunnel toggle                     托盘语义：跨所有在线网络切换全部自建隧道（任一启用→全部停用；否则启用全部有资格者；
                                    被锁定/配额禁用/访客保留一律跳过，不绕过）
  tunnel check-port --network ID --protocol tcp|udp --external-port P [--exclude-service ID]
                                    预检外部端口是否被同网络内其他隧道占用（所有所有者共用端口空间）

加入网络（成员）:
  preview <GLI2 邀请码>             解码预览（不触网）：服务器/网络/有效期/是否已导入/本地身份状态
  import <GLI2 邀请码> [--name 显示名]   导入并加入（首次恒为访客）；GLI1 旧码不支持；成功后等待在线
  run [--network ID] [--seconds N]  前台事件循环（自动启动已启用网络；打印事件/状态；Ctrl+C 或 --seconds 到时退出）

虚拟局域网 VLAN 扩展（v0.2.5 可选能力；旧服务端返回 VLAN_UNSUPPORTED 或明确“不支持”状态，不崩溃）:
  vlan status --network ID          显示 VLAN 状态：服务端能力/限额、同步/数据面是否可用、房间与租约、自身租约、计数
  vlan capabilities --network ID    发送 CAPABILITY_QUERY 查询服务端扩展能力（旧服务端回退 HELLO，vlan_supported=false）
  vlan refresh --network ID         发送 VLAN_ROOM_LIST 拉取最新房间/租约全量快照
  vlan rooms --network ID           列出房间；vlan room --network ID --room ID 查看房间租约详情
  vlan create --network ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]
  vlan update --network ID --room ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]
                                    房主/管理员：创建/全量更新房间（更新会校正既有租约）
  vlan delete --network ID --room ID   房主/管理员：删除房间及其全部租约
  vlan join --network ID --room ID [--mode auto|static] [--ip IP]
                                    房主/管理员/玩家：加入房间（auto 自动池；static 必填 --ip）；访客 FORBIDDEN；全局单房间
  vlan leave --network ID --room ID    释放自己在房间内的租约（任意已绑定角色，幂等）
  vlan lease --network ID --room ID --mode auto|static [--ip IP]
                                    已加入者变更租约（切回自动池或更换静态 IP；不改变房间）
  vlan stats --network ID           显示覆盖层数据通道计数（发送/接收/丢弃/队列）
  vlan listen --network ID [--seconds N]   注册接收回调，打印收到的完整 IPv4 覆盖层包（JSON 行或十六进制），到时退出

说明: 日志与错误信息不包含建房密钥、邀请密钥、设备种子、签名或指纹原始分量；设备名自动采集且只读。
`, cliName, client.ClientVersion, cliName)
}

func usageErr(g globalOpts, format string, a ...any) int {
	fmt.Fprintf(g.errOut, "错误: "+format+"\n", a...)
	fmt.Fprintf(g.errOut, "运行 `%s help` 查看用法。\n", cliName)
	return 2
}

func (g globalOpts) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), g.timeout)
}

func openManager(g globalOpts) (*client.Manager, error) {
	return client.NewManager(client.Options{DataDir: g.dataDir})
}

// ensureOnline 确保指定网络已启动并在线（CLI 为一次性进程：需要网络的命令会自动连接并等待就绪；
// 退出时 Close 只释放本机连接，不删除远端网络）。
func ensureOnline(ctx context.Context, m *client.Manager, nid string) error {
	st, ok := m.Status(nid)
	if !ok {
		return &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true}
	}
	if st.Terminal {
		msg := st.StatusMessage
		if msg == "" {
			msg = client.ErrorText(st.ErrorCode)
		}
		return &client.Error{Code: st.ErrorCode, Message: msg, Terminal: true}
	}
	if st.State == client.StateOnline && st.Connected {
		return nil
	}
	// 一次性 CLI 进程：即使档案 Enabled=true，也可能尚未启动运行态（StateStopped）——统一显式 StartNetwork。
	if err := m.StartNetwork(nid); err != nil {
		return err
	}
	return m.WaitReady(ctx, nid)
}

func printJSON(g globalOpts, v any) {
	enc := json.NewEncoder(g.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func fail(g globalOpts, err error) int {
	if err == nil {
		return 0
	}
	ce := &client.Error{}
	code := client.ErrorCode(err)
	msg := err.Error()
	if errors.As(err, &ce) {
		msg = ce.Message
		if msg == "" {
			msg = client.ErrorText(code)
		}
	}
	if g.jsonOut {
		_ = json.NewEncoder(g.out).Encode(map[string]any{"ok": false, "error": map[string]any{"code": code, "message": msg}})
	}
	fmt.Fprintf(g.errOut, "错误 [%s]: %s\n", code, msg)
	if code == "UNEXPECTED" {
		return 1
	}
	return 1
}

func newFlagSet(g globalOpts, name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(g.errOut)
	fs.Usage = func() {}
	return fs
}

func parseFlags(g globalOpts, fs *flag.FlagSet, args []string) (int, bool) {
	if err := fs.Parse(args); err != nil {
		return usageErr(g, "%v", err), false
	}
	return 0, true
}

func parseNetworkID(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	nid, err := protocol.ParseNetworkID(raw)
	if err != nil || nid.IsZero() {
		return "", &client.Error{Code: client.ErrCodeInvalidArgument, Message: "network_id 格式不正确（应为 32 位十六进制）", Terminal: true}
	}
	return nid.String(), nil
}

func shortID(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:8] + "…"
}

func roleText(r protocol.Role) string {
	switch r {
	case protocol.RoleHost:
		return "房主(1)"
	case protocol.RoleAdmin:
		return "管理员(2)"
	case protocol.RolePlayer:
		return "玩家(3)"
	case protocol.RoleGuest:
		return "访客(4)"
	default:
		return "无身份(0)"
	}
}

func stateText(st client.NetworkStatus) string {
	switch st.State {
	case client.StateOnline:
		if st.IsHost() {
			return "在线（网络已打开）"
		}
		if st.HostOnline {
			return "在线（房主在线）"
		}
		return "在线（房主离线：成员自有隧道仍可用）"
	case client.StateConnecting:
		return "连接中…"
	case client.StateReconnecting:
		return "重连中…"
	case client.StateError:
		msg := st.StatusMessage
		if msg == "" {
			msg = st.ErrorMessage
		}
		return "错误[" + st.ErrorCode + "]: " + msg
	default:
		if !st.Enabled {
			return "已停止"
		}
		return "未启动"
	}
}

func formatUnix(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

func expiresText(ts int64) string {
	if ts == 0 {
		return "长期有效"
	}
	rem := ts - time.Now().Unix()
	if rem <= 0 {
		return formatUnix(ts) + "（已过期）"
	}
	return fmt.Sprintf("%s（剩余 %s）", formatUnix(ts), (time.Duration(rem) * time.Second).Round(time.Second))
}

func displayName(nickname, deviceName string) string {
	if nickname != "" {
		return nickname + "（" + deviceName + "）"
	}
	return deviceName
}

func printInviteResult(g globalOpts, inv client.InviteResult) {
	if g.jsonOut {
		printJSON(g, inv)
		return
	}
	fmt.Fprintf(g.out, "邀请码（仅本地生成，只展示给创建者本人；加入一律为访客）:\n%s\n", inv.Code)
	fmt.Fprintf(g.out, "  网络: %s  邀请记录: %s  邀请者角色: %s  TTL: %d 秒  有效期至: %s\n", inv.NetworkID, inv.InviteID, roleText(inv.InviterRole), inv.TTLSeconds, expiresText(inv.ExpiresAt))
}

// ---- status / profile ----

func cmdStatus(g globalOpts, args []string) int {
	fs := newFlagSet(g, "status")
	network := fs.String("network", "", "网络 ID")
	connect := fs.Bool("connect", false, "先启动已启用网络并等待在线/终态再显示状态")
	if code, ok := parseFlags(g, fs, args); !ok {
		return code
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	if *connect {
		ctx, cancel := g.ctx()
		m.StartEnabled()
		for _, st := range m.Statuses() {
			if st.Enabled && !st.Terminal {
				_ = m.WaitReady(ctx, st.NetworkID)
			}
		}
		cancel()
	}
	if *network != "" {
		nid, err := parseNetworkID(*network)
		if err != nil {
			return fail(g, err)
		}
		st, ok := m.Status(nid)
		if !ok {
			return fail(g, &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true})
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			printStatus(g, st)
		}
		return 0
	}
	sts := m.Statuses()
	if g.jsonOut {
		printJSON(g, map[string]any{"device_name": m.DeviceName(), "nickname": m.Nickname(), "networks": sts, "tunnel_switch": m.TunnelSwitchState()})
		return 0
	}
	fmt.Fprintf(g.out, "设备名（只读自动）: %s  昵称: %s\n", m.DeviceName(), orDash(m.Nickname()))
	for _, st := range sts {
		fmt.Fprintf(g.out, "\n[%s] %s  %s\n  状态: %s\n", shortID(st.NetworkID), st.Name, st.Role, stateText(st))
	}
	return 0
}

func orDash(s string) string {
	if s == "" {
		return "（未设置）"
	}
	return s
}

func printStatus(g globalOpts, st client.NetworkStatus) {
	fmt.Fprintf(g.out, "网络: %s (%s)  名称: %s\n", st.NetworkID, st.Name, st.Name)
	fmt.Fprintf(g.out, "本地身份: %s  当前角色: %s  成员ID: %s\n", st.Role, roleText(st.MyRole), orDash(st.MyMemberID))
	fmt.Fprintf(g.out, "服务器: %s  指纹固定: %v  回环地址: %s\n", st.ServerAddress, st.FingerprintPinned, st.LoopbackIP)
	fmt.Fprintf(g.out, "状态: %s  Enabled: %v  修订: %d  HostOnline: %v\n", stateText(st), st.Enabled, st.Revision, st.HostOnline)
	if st.DeviceName != "" {
		fmt.Fprintf(g.out, "设备名（只读）: %s\n", st.DeviceName)
	}
	if st.HasSnapshot {
		h := st.Snapshot.Host
		fmt.Fprintf(g.out, "房主: %s  在线: %v\n", displayName(h.Nickname, h.DeviceName), h.Online)
		if len(st.Snapshot.Members) == 0 {
			fmt.Fprintf(g.out, "成员: （无）\n")
		} else {
			fmt.Fprintf(g.out, "成员:\n")
			for _, mem := range st.Snapshot.Members {
				own := ""
				if mem.MemberID.String() == st.MyMemberID {
					own = "  ← 本机"
				}
				fmt.Fprintf(g.out, "  - %s %s  %s  在线:%v  joined:%s%s\n", mem.MemberID, roleText(mem.Role), displayName(mem.Nickname, mem.DeviceName), mem.Online, formatUnix(mem.JoinedAt), own)
			}
		}
		if len(st.Snapshot.Tunnels) == 0 {
			fmt.Fprintf(g.out, "隧道: （无）\n")
		} else {
			fmt.Fprintf(g.out, "隧道:\n")
			for _, tun := range st.Snapshot.Tunnels {
				flags := ""
				if st.OwnsTunnel(tun) {
					flags += " [自有]"
				}
				if tun.Lock != nil {
					flags += " [锁定:" + tun.Lock.Level + "]"
				}
				if tun.QuotaDisabled {
					flags += " [配额禁用]"
				}
				if tun.GuestRetained {
					flags += " [访客保留]"
				}
				owner := tun.OwnerType
				if tun.OwnerType == protocol.OwnerTypeMember {
					owner += " " + shortID(tun.OwnerID.String())
				}
				fmt.Fprintf(g.out, "  - %s 「%s」 %s %d→%d  启用:%v 在线:%v  所有者:%s%s\n", tun.ServiceID, tun.Name, strings.ToUpper(tun.Protocol), tun.LocalPort, tun.ExternalPort, tun.Enabled, tun.Online, owner, flags)
			}
		}
	}
	if st.OwnInvite != nil {
		fmt.Fprintf(g.out, "自己的邀请码: %s  TTL:%d 秒  有效期至: %s\n  %s\n", st.OwnInvite.InviteID, st.OwnInvite.TTLSeconds, expiresText(st.OwnInvite.ExpiresAt), st.OwnInvite.Code)
	}
	if len(st.Invites) > 0 {
		fmt.Fprintf(g.out, "可见邀请记录（%d）:\n", len(st.Invites))
		for _, r := range st.Invites {
			inv := r.InviterType
			if r.InviterType == protocol.OwnerTypeMember {
				inv += " " + shortID(r.InviterID.String())
			}
			extra := ""
			if r.InvalidReason != "" {
				extra = " 原因:" + r.InvalidReason
			}
			fmt.Fprintf(g.out, "  - %s 邀请者:%s(%s) TTL:%d 到期:%s 状态:%s%s\n", r.InviteID, inv, roleText(r.InviterRole), r.TTLSeconds, expiresText(r.ExpiresAt), r.Status, extra)
		}
	}
	if len(st.ListenErrors) > 0 {
		fmt.Fprintf(g.out, "回环监听失败:\n")
		for _, le := range st.ListenErrors {
			fmt.Fprintf(g.out, "  - %s %s: %s\n", le.Protocol, le.Address, le.Error)
		}
	}
	if len(st.RelayErrors) > 0 {
		fmt.Fprintf(g.out, "最近中继重置:\n")
		for _, re := range st.RelayErrors {
			fmt.Fprintf(g.out, "  - %s %s [%s]: %s\n", re.ServiceID, strings.ToUpper(re.Protocol), re.Text, re.Message)
		}
	}
}

func cmdProfile(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "profile 需要子命令: show | nickname")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	switch args[0] {
	case "show", "list":
		fp, ferr := m.FingerprintHash()
		if ferr != nil {
			fp = ""
		}
		res := map[string]any{"device_name": m.DeviceName(), "nickname": m.Nickname(), "fingerprint_hash": fp, "data_dir": m.DataDir(), "secret_store": m.SecretStoreName()}
		if g.jsonOut {
			printJSON(g, res)
			return 0
		}
		fmt.Fprintf(g.out, "设备名（只读自动，失败回退 Windows-PC-xxxx）: %s\n", m.DeviceName())
		fmt.Fprintf(g.out, "全局昵称: %s\n", orDash(m.Nickname()))
		if fp != "" {
			fmt.Fprintf(g.out, "设备指纹哈希（不可逆；原始标识不落盘/不上送）: %s\n", fp)
		}
		fmt.Fprintf(g.out, "数据目录: %s  密钥存储: %s\n", m.DataDir(), m.SecretStoreName())
		return 0
	case "nickname", "set-nickname", "nick":
		fs := newFlagSet(g, "profile nickname")
		clear := fs.Bool("clear", false, "清空全局昵称（展示回退设备名）")
		if code, ok := parseFlags(g, fs, args[1:]); !ok {
			return code
		}
		rest := fs.Args()
		var raw string
		if *clear {
			raw = ""
		} else {
			if len(rest) == 0 {
				return usageErr(g, "profile nickname 需要昵称参数或 --clear")
			}
			raw = strings.Join(rest, " ")
		}
		norm, nerr := m.SetNickname(raw)
		if nerr != nil {
			return fail(g, nerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true, "nickname": norm, "device_name": m.DeviceName()})
			return 0
		}
		if norm == "" {
			fmt.Fprintf(g.out, "已清空全局昵称（展示回退只读设备名 %s）；已同步到所有在线网络身份。\n", m.DeviceName())
		} else {
			fmt.Fprintf(g.out, "已设置全局昵称「%s」（宽度合法，允许重复）；已同步到所有在线网络身份，离线网络重连时自动同步。\n", norm)
		}
		return 0
	default:
		return usageErr(g, "未知 profile 子命令: %q", args[0])
	}
}

// ---- host ----

func cmdHost(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "host 需要子命令: list | add | trust | rename | rm | create | networks")
	}
	sub := args[0]
	rest := args[1:]
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	switch sub {
	case "list", "ls":
		infos := m.HostInfos()
		if g.jsonOut {
			printJSON(g, infos)
			return 0
		}
		if len(infos) == 0 {
			fmt.Fprintf(g.out, "（尚未添加房主服务器）\n")
			return 0
		}
		for _, h := range infos {
			printHostInfo(g, h)
		}
		return 0
	case "add":
		fs := newFlagSet(g, "host add")
		server := fs.String("server", "", "服务器地址 host[:port]")
		key := fs.String("host-key", "", "建房密钥 glhost_...")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" || *key == "" {
			return usageErr(g, "host add 需要 --server 与 --host-key")
		}
		info, aerr := m.AddHostServer(*server, *key)
		if aerr != nil {
			return fail(g, aerr)
		}
		if g.jsonOut {
			printJSON(g, info)
		} else {
			printHostInfo(g, info)
			if !info.FingerprintPinned {
				fmt.Fprintf(g.out, "提示: 尚未固定服务器证书指纹；请执行 `host trust --server %s` 与管理端 init 输出的指纹核对确认。\n", info.ServerAddress)
			}
		}
		return 0
	case "trust":
		fs := newFlagSet(g, "host trust")
		server := fs.String("server", "", "服务器地址")
		fpHex := fs.String("fingerprint", "", "已核对的期望指纹（64 位 hex；可选）")
		yes := fs.Bool("yes", false, "确认固定探测到的指纹")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" {
			return usageErr(g, "host trust 需要 --server")
		}
		ctx, cancel := g.ctx()
		defer cancel()
		observed, perr := m.ProbeHostFingerprint(ctx, *server)
		if perr != nil {
			return fail(g, perr)
		}
		want := observed
		if *fpHex != "" {
			parsed, perr := protocol.ParseFingerprint(strings.TrimSpace(*fpHex))
			if perr != nil || parsed.IsZero() {
				return fail(g, &client.Error{Code: client.ErrCodeInvalidArgument, Message: "指纹格式不正确（应为 64 位 hex）", Terminal: true})
			}
			want = parsed
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"server_address": *server, "observed_fingerprint": observed.String(), "expected_fingerprint": want.String(), "confirmed": false})
		} else {
			fmt.Fprintf(g.out, "探测到服务器证书指纹（尚未发送任何凭据）:\n  %s\n", observed.String())
		}
		if !*yes {
			if !g.jsonOut {
				fmt.Fprintf(g.out, "请与管理端 init 输出的指纹逐字核对；一致后运行:\n  %s --data-dir <同目录> host trust --server %s --fingerprint %s --yes\n", cliName, *server, observed.String())
			}
			return 3
		}
		if observed != want {
			return fail(g, &client.Error{Code: client.ErrCodeFingerprintMismatch, Message: "探测到的指纹与 --fingerprint 不一致，未固定（请重新核对）", Terminal: true})
		}
		if cerr := m.ConfirmHostFingerprint(*server, observed); cerr != nil {
			return fail(g, cerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"server_address": *server, "fingerprint": observed.String(), "confirmed": true})
		} else {
			fmt.Fprintf(g.out, "已固定服务器证书指纹: %s\n", observed.String())
		}
		return 0
	case "rename":
		fs := newFlagSet(g, "host rename")
		server := fs.String("server", "", "服务器地址")
		name := fs.String("name", "", "备注名（空串清除）")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" {
			return usageErr(g, "host rename 需要 --server 与 --name")
		}
		if rerr := m.RenameHostServer(*server, *name); rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true})
		} else {
			fmt.Fprintf(g.out, "已更新服务器备注名。\n")
		}
		return 0
	case "rm", "remove":
		fs := newFlagSet(g, "host rm")
		server := fs.String("server", "", "服务器地址")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" {
			return usageErr(g, "host rm 需要 --server")
		}
		if rerr := m.RemoveHostServer(*server); rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true})
		} else {
			fmt.Fprintf(g.out, "已移除服务器配置与建房密钥（未被任何房主网络引用）。\n")
		}
		return 0
	case "create":
		fs := newFlagSet(g, "host create")
		server := fs.String("server", "", "服务器地址")
		name := fs.String("name", "", "网络名称")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" || *name == "" {
			return usageErr(g, "host create 需要 --server 与 --name")
		}
		ctx, cancel := g.ctx()
		defer cancel()
		st, cerr := m.CreateHostNetwork(ctx, *server, *name)
		if cerr != nil {
			return fail(g, cerr)
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "已创建持久化网络并上线:\n")
			printStatus(g, st)
		}
		return 0
	case "networks":
		fs := newFlagSet(g, "host networks")
		server := fs.String("server", "", "服务器地址")
		if code, ok := parseFlags(g, fs, rest); !ok {
			return code
		}
		if *server == "" {
			return usageErr(g, "host networks 需要 --server")
		}
		var out []client.NetworkStatus
		for _, st := range m.Statuses() {
			if st.IsHost() && (st.ServerAddress == *server || st.ServerID == *server) {
				out = append(out, st)
			}
		}
		if g.jsonOut {
			printJSON(g, out)
			return 0
		}
		if len(out) == 0 {
			fmt.Fprintf(g.out, "（该服务器下没有房主网络）\n")
			return 0
		}
		for _, st := range out {
			fmt.Fprintf(g.out, "%s  %s  %s  %s\n", st.NetworkID, st.Name, st.Role, stateText(st))
		}
		return 0
	default:
		return usageErr(g, "未知 host 子命令: %q", sub)
	}
}

func printHostInfo(g globalOpts, h client.HostInfo) {
	fp := "未固定"
	if h.FingerprintPinned {
		fp = h.ServerFingerprint
	}
	fmt.Fprintf(g.out, "- %s  备注:%s\n  指纹:%s  建房密钥:%v %s  host_key_id:%s\n  关联网络:%s\n", h.ServerAddress, orDash(h.ServerName), fp, h.HasHostKey, orDash(h.HostKeyHint), orDash(h.HostKeyID), strings.Join(h.NetworkIDs, ", "))
	if h.Pending {
		fmt.Fprintf(g.out, "  待确认指纹: %s（请与 init 输出核对后 `host trust --server %s --fingerprint %s --yes`）\n", h.PendingFingerprint, h.ServerAddress, h.PendingFingerprint)
	}
}

// ---- network ----

func cmdNetwork(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "network 需要子命令: list | show | start | stop | enable | disable | refresh | delete | remove")
	}
	sub := args[0]
	rest := args[1:]
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	fs := newFlagSet(g, "network "+sub)
	network := fs.String("network", "", "网络 ID")
	if code, ok := parseFlags(g, fs, rest); !ok {
		return code
	}
	if sub == "list" || sub == "ls" {
		sts := m.Statuses()
		if g.jsonOut {
			printJSON(g, sts)
			return 0
		}
		if len(sts) == 0 {
			fmt.Fprintf(g.out, "（尚未添加任何网络）\n")
			return 0
		}
		for _, st := range sts {
			fmt.Fprintf(g.out, "%s  %-16s %-6s %-16s %s\n", st.NetworkID, st.Name, st.Role, roleText(st.MyRole), stateText(st))
		}
		return 0
	}
	if *network == "" {
		return usageErr(g, "network %s 需要 --network", sub)
	}
	nid, perr := parseNetworkID(*network)
	if perr != nil {
		return fail(g, perr)
	}
	ctx, cancel := g.ctx()
	defer cancel()
	switch sub {
	case "show":
		st, ok := m.Status(nid)
		if !ok {
			return fail(g, &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true})
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			printStatus(g, st)
		}
		return 0
	case "start", "connect":
		if serr := m.StartNetwork(nid); serr != nil {
			return fail(g, serr)
		}
		if werr := m.WaitReady(ctx, nid); werr != nil {
			return fail(g, werr)
		}
		st, _ := m.Status(nid)
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "网络已上线: %s %s\n", st.NetworkID, st.Name)
		}
		return 0
	case "stop":
		if serr := m.StopNetwork(nid); serr != nil {
			return fail(g, serr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true, "network_id": nid, "state": "stopped"})
		} else {
			fmt.Fprintf(g.out, "已停止本地连接（远端持久网络与成员保留；未发送 NETWORK_DELETE）。\n")
		}
		return 0
	case "enable", "disable":
		st, serr := m.SetNetworkEnabled(nid, sub == "enable")
		if serr != nil {
			return fail(g, serr)
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "已%s网络（Enabled=%v）。\n", map[bool]string{true: "启用", false: "停用"}[sub == "enable"], st.Enabled)
		}
		return 0
	case "refresh":
		if eerr := ensureOnline(ctx, m, nid); eerr != nil {
			return fail(g, eerr)
		}
		st, rerr := m.RefreshNetwork(ctx, nid)
		if rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			printStatus(g, st)
		}
		return 0
	case "delete", "delete-remote":
		if eerr := ensureOnline(ctx, m, nid); eerr != nil {
			return fail(g, eerr)
		}
		derr := m.DeleteHostNetwork(ctx, nid)
		if derr != nil {
			return fail(g, derr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true, "network_id": nid, "deleted": true})
		} else {
			fmt.Fprintf(g.out, "已永久删除网络（服务端已清除成员/邀请/隧道/封禁指纹，本机档案已移除）。\n")
		}
		return 0
	case "remove", "rm", "forget":
		rerr := m.RemoveNetwork(nid)
		if rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true, "network_id": nid, "removed_locally": true})
		} else {
			fmt.Fprintf(g.out, "已仅从本机移除网络档案（未向服务端发送删除；房主网络仍保留在服务端，成员记录留给房主/管理员处理）。\n")
		}
		return 0
	default:
		return usageErr(g, "未知 network 子命令: %q", sub)
	}
}

// ---- member ----

func parseRoleArg(s string) (protocol.Role, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "admin", "管理员", "2":
		return protocol.RoleAdmin, nil
	case "player", "玩家", "3":
		return protocol.RolePlayer, nil
	case "guest", "访客", "4":
		return protocol.RoleGuest, nil
	default:
		return 0, &client.Error{Code: client.ErrCodeInvalidArgument, Message: "角色只能是 admin(2)/player(3)/guest(4)；不能授予房主", Terminal: true}
	}
}

func cmdMember(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "member 需要子命令: list | role | kick")
	}
	sub := args[0]
	rest := args[1:]
	fs := newFlagSet(g, "member "+sub)
	network := fs.String("network", "", "网络 ID")
	member := fs.String("member", "", "成员 ID")
	roleArg := fs.String("role", "", "admin|player|guest")
	if code, ok := parseFlags(g, fs, rest); !ok {
		return code
	}
	if *network == "" {
		return usageErr(g, "member %s 需要 --network", sub)
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	nid, perr := parseNetworkID(*network)
	if perr != nil {
		return fail(g, perr)
	}
	ctx, cancel := g.ctx()
	defer cancel()
	if eerr := ensureOnline(ctx, m, nid); eerr != nil {
		return fail(g, eerr)
	}
	switch sub {
	case "list", "ls":
		mems, merr := m.Members(nid)
		if merr != nil {
			return fail(g, merr)
		}
		if g.jsonOut {
			printJSON(g, mems)
			return 0
		}
		st, _ := m.Status(nid)
		fmt.Fprintf(g.out, "房主: %s 在线:%v\n", displayName(st.Snapshot.Host.Nickname, st.Snapshot.Host.DeviceName), st.Snapshot.Host.Online)
		if len(mems) == 0 {
			fmt.Fprintf(g.out, "（无成员）\n")
			return 0
		}
		for _, mem := range mems {
			own := ""
			if mem.MemberID.String() == st.MyMemberID {
				own = "  ← 本机"
			}
			fmt.Fprintf(g.out, "- %s  %s  %s  在线:%v  joined:%s  last_seen:%s%s\n", mem.MemberID, roleText(mem.Role), displayName(mem.Nickname, mem.DeviceName), mem.Online, formatUnix(mem.JoinedAt), formatUnix(mem.LastSeenAt), own)
		}
		return 0
	case "role", "set-role":
		if *member == "" || *roleArg == "" {
			return usageErr(g, "member role 需要 --network、--member 与 --role")
		}
		role, rerr := parseRoleArg(*roleArg)
		if rerr != nil {
			return fail(g, rerr)
		}
		st, serr := m.SetMemberRole(ctx, nid, *member, role)
		if serr != nil {
			return fail(g, serr)
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "已修改成员角色；当前快照修订 %d。\n", st.Revision)
		}
		return 0
	case "kick":
		if *member == "" {
			return usageErr(g, "member kick 需要 --network 与 --member")
		}
		st, kerr := m.KickMember(ctx, nid, *member)
		if kerr != nil {
			return fail(g, kerr)
		}
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "已踢出成员：其隧道已删除、邀请已作废、设备指纹已永久拉黑；当前快照修订 %d。\n", st.Revision)
		}
		return 0
	default:
		return usageErr(g, "未知 member 子命令: %q", sub)
	}
}

// ---- invite ----

func parseTTLArg(s string) (int64, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1d", "1day", "24h":
		return protocol.InviteTTL1DaySeconds, nil
	case "3d", "3days", "72h":
		return protocol.InviteTTL3DaysSeconds, nil
	case "7d", "7days", "168h":
		return protocol.InviteTTL7DaysSeconds, nil
	case "never", "0", "forever", "long", "长期":
		return protocol.InviteTTLNeverSeconds, nil
	case "600", "600s", "10m", "10min", "player":
		return protocol.InviteTTLPlayerSeconds, nil
	default:
		return 0, &client.Error{Code: protocol.CodeInviteTTLInvalid, Message: "邀请码有效期不合法（可选 1d/3d/7d/never；玩家固定 600 秒=10 分钟）", Terminal: true}
	}
}

func cmdInvite(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "invite 需要子命令: new | refresh | show | list | revoke")
	}
	sub := args[0]
	rest := args[1:]
	fs := newFlagSet(g, "invite "+sub)
	network := fs.String("network", "", "网络 ID")
	ttl := fs.String("ttl", "", "有效期：1d|3d|7d|never|600")
	inviteID := fs.String("invite", "", "邀请记录 ID（撤销用）")
	if code, ok := parseFlags(g, fs, rest); !ok {
		return code
	}
	if *network == "" {
		return usageErr(g, "invite %s 需要 --network", sub)
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	nid, perr := parseNetworkID(*network)
	if perr != nil {
		return fail(g, perr)
	}
	ctx, cancel := g.ctx()
	defer cancel()
	if eerr := ensureOnline(ctx, m, nid); eerr != nil {
		return fail(g, eerr)
	}
	switch sub {
	case "new":
		if *ttl == "" {
			return usageErr(g, "invite new 需要 --ttl（房主/管理员 1d|3d|7d|never；玩家 600）")
		}
		ttlSec, terr := parseTTLArg(*ttl)
		if terr != nil {
			return fail(g, terr)
		}
		res, gerr := m.GenerateInvite(ctx, nid, ttlSec)
		if gerr != nil {
			return fail(g, gerr)
		}
		printInviteResult(g, res)
		return 0
	case "refresh":
		res, gerr := m.RefreshInvite(ctx, nid)
		if gerr != nil {
			return fail(g, gerr)
		}
		printInviteResult(g, res)
		return 0
	case "show", "current":
		res, ok := m.CurrentInvite(nid)
		if !ok {
			st, _ := m.Status(nid)
			msg := "当前没有可分享的有效邀请码（未生成、已过期/被替换/撤销，或网络离线）"
			if st.OwnInvite == nil && st.MyRole == protocol.RoleGuest {
				msg = "访客不能创建邀请码"
			}
			return fail(g, &client.Error{Code: client.ErrCodeNoInvite, Message: msg, Terminal: true})
		}
		printInviteResult(g, res)
		return 0
	case "list", "ls":
		// 一次性 CLI 的确定性：ensureOnline 已保证初始可见邀请同步完成（WaitReady 返回即已应用）；
		// 这里再做一次同步刷新（NETWORK_GET + INVITE_LIST，带事件代次保护/失败重试），确保打印的是
		// 服务端当前按本机角色过滤后的完整可见列表，而不是可能过期的本地缓存，也不依赖 sleep。
		st, rerr := m.RefreshNetwork(ctx, nid)
		if rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, st.Invites)
			return 0
		}
		if len(st.Invites) == 0 {
			fmt.Fprintf(g.out, "（当前角色可见的邀请记录为空）\n")
			return 0
		}
		for _, r := range st.Invites {
			inv := r.InviterType
			if r.InviterType == protocol.OwnerTypeMember {
				inv += " " + r.InviterID.String()
			}
			extra := ""
			if r.InvalidReason != "" {
				extra = " 原因:" + r.InvalidReason
			}
			fmt.Fprintf(g.out, "%s  邀请者:%s(%s)  TTL:%d  到期:%s  状态:%s%s\n", r.InviteID, inv, roleText(r.InviterRole), r.TTLSeconds, expiresText(r.ExpiresAt), r.Status, extra)
		}
		return 0
	case "revoke":
		if *inviteID == "" {
			return usageErr(g, "invite revoke 需要 --network 与 --invite")
		}
		rec, rerr := m.RevokeInvite(ctx, nid, *inviteID)
		if rerr != nil {
			return fail(g, rerr)
		}
		if g.jsonOut {
			printJSON(g, rec)
		} else {
			fmt.Fprintf(g.out, "已撤销邀请记录 %s（状态:%s）。\n", rec.InviteID, rec.Status)
		}
		return 0
	default:
		return usageErr(g, "未知 invite 子命令: %q", sub)
	}
}

// ---- tunnel ----

func cmdTunnel(g globalOpts, args []string) int {
	if len(args) == 0 {
		return usageErr(g, "tunnel 需要子命令: list | create | update | enable | disable | delete | lock | unlock | toggle | check-port")
	}
	sub := args[0]
	rest := args[1:]
	if sub == "toggle" {
		return cmdTunnelToggle(g, rest)
	}
	fs := newFlagSet(g, "tunnel "+sub)
	network := fs.String("network", "", "网络 ID")
	service := fs.String("service", "", "隧道 service_id（16 位 hex）")
	serviceID := fs.String("service-id", "", "创建时指定 service_id（可选）")
	name := fs.String("name", "", "隧道名称")
	protoName := fs.String("protocol", "", "协议 tcp|udp")
	localPort := fs.Int("local-port", 0, "所有者本机 127.0.0.1 目标端口")
	externalPort := fs.Int("external-port", 0, "其他成员回环映射端口")
	exclude := fs.String("exclude-service", "", "check-port 排除的 service_id（更新预检用）")
	if code, ok := parseFlags(g, fs, rest); !ok {
		return code
	}
	if *network == "" {
		return usageErr(g, "tunnel %s 需要 --network", sub)
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	nid, perr := parseNetworkID(*network)
	if perr != nil {
		return fail(g, perr)
	}
	ctx, cancel := g.ctx()
	defer cancel()
	if eerr := ensureOnline(ctx, m, nid); eerr != nil {
		return fail(g, eerr)
	}
	printAction := func(st client.NetworkStatus, msg string) int {
		if g.jsonOut {
			printJSON(g, st)
		} else {
			fmt.Fprintf(g.out, "%s（快照修订 %d）\n", msg, st.Revision)
		}
		return 0
	}
	switch sub {
	case "list", "ls":
		st, ok := m.Status(nid)
		if !ok {
			return fail(g, &client.Error{Code: client.ErrCodeNetworkNotFound, Message: "网络不存在", Terminal: true})
		}
		if g.jsonOut {
			printJSON(g, st.Snapshot.Tunnels)
			return 0
		}
		if len(st.Snapshot.Tunnels) == 0 {
			fmt.Fprintf(g.out, "（无隧道）\n")
			return 0
		}
		for _, tun := range st.Snapshot.Tunnels {
			fmt.Fprintf(g.out, "%s 「%s」 %s local:%d external:%d 所有者:%s/%s enabled:%v online:%v lock:%s quota_disabled:%v guest_retained:%v\n", tun.ServiceID, tun.Name, strings.ToUpper(tun.Protocol), tun.LocalPort, tun.ExternalPort, tun.OwnerType, shortID(tun.OwnerID.String()), tun.Enabled, tun.Online, lockText(tun.Lock), tun.QuotaDisabled, tun.GuestRetained)
		}
		return 0
	case "create":
		if *name == "" || *protoName == "" || *localPort == 0 || *externalPort == 0 {
			return usageErr(g, "tunnel create 需要 --name --protocol --local-port --external-port（可选 --service-id）")
		}
		st, cerr := m.CreateTunnel(ctx, nid, client.TunnelInput{ServiceID: *serviceID, Name: *name, Protocol: *protoName, LocalPort: *localPort, ExternalPort: *externalPort})
		if cerr != nil {
			return fail(g, cerr)
		}
		return printAction(st, "已创建隧道（默认启用）")
	case "update":
		if *service == "" || *name == "" || *protoName == "" || *localPort == 0 || *externalPort == 0 {
			return usageErr(g, "tunnel update 需要 --service --name --protocol --local-port --external-port")
		}
		st, uerr := m.UpdateTunnel(ctx, nid, *service, client.TunnelInput{Name: *name, Protocol: *protoName, LocalPort: *localPort, ExternalPort: *externalPort})
		if uerr != nil {
			return fail(g, uerr)
		}
		return printAction(st, "已修改隧道参数（旧流/路由由服务端回收）")
	case "enable", "disable":
		if *service == "" {
			return usageErr(g, "tunnel %s 需要 --network 与 --service", sub)
		}
		st, serr := m.SetTunnelEnabled(ctx, nid, *service, sub == "enable")
		if serr != nil {
			return fail(g, serr)
		}
		return printAction(st, map[bool]string{true: "已请求启用隧道", false: "已请求停用隧道"}[sub == "enable"])
	case "delete", "rm":
		if *service == "" {
			return usageErr(g, "tunnel delete 需要 --network 与 --service")
		}
		st, derr := m.DeleteTunnel(ctx, nid, *service)
		if derr != nil {
			return fail(g, derr)
		}
		return printAction(st, "已删除隧道")
	case "lock":
		if *service == "" {
			return usageErr(g, "tunnel lock 需要 --network 与 --service")
		}
		st, lerr := m.LockTunnel(ctx, nid, *service)
		if lerr != nil {
			return fail(g, lerr)
		}
		return printAction(st, "已锁定隧道（enabled 不变，立即离线）")
	case "unlock":
		if *service == "" {
			return usageErr(g, "tunnel unlock 需要 --network 与 --service")
		}
		st, uerr := m.UnlockTunnel(ctx, nid, *service)
		if uerr != nil {
			return fail(g, uerr)
		}
		return printAction(st, "已解除隧道锁（按公式重算在线）")
	case "check-port":
		if *protoName == "" || *externalPort == 0 {
			return usageErr(g, "tunnel check-port 需要 --network --protocol --external-port [--exclude-service]")
		}
		if cerr := m.CheckExternalPort(nid, *protoName, *externalPort, *exclude); cerr != nil {
			return fail(g, cerr)
		}
		if g.jsonOut {
			printJSON(g, map[string]any{"ok": true, "available": true})
		} else {
			fmt.Fprintf(g.out, "外部端口 %s/%d 可用（该网络内没有其他同协议隧道占用）。\n", strings.ToUpper(*protoName), *externalPort)
		}
		return 0
	default:
		return usageErr(g, "未知 tunnel 子命令: %q", sub)
	}
}

func lockText(l *protocol.TunnelLock) string {
	if l == nil {
		return "-"
	}
	return l.Level
}

func cmdTunnelToggle(g globalOpts, args []string) int {
	fs := newFlagSet(g, "tunnel toggle")
	_ = fs.Parse(args)
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	ctx, cancel := g.ctx()
	defer cancel()
	// CLI 为一次性进程：托盘切换语义针对“已连接网络中的自有隧道”，先启动已启用网络并等待就绪（不触碰终态网络）。
	m.StartEnabled()
	for _, st := range m.Statuses() {
		if st.Enabled && !st.Terminal {
			_ = m.WaitReady(ctx, st.NetworkID)
		}
	}
	before := m.TunnelSwitchState()
	res, terr := m.ToggleAllTunnels(ctx)
	if terr != nil {
		return fail(g, terr)
	}
	if g.jsonOut {
		printJSON(g, res)
		return 0
	}
	if before.CanToggle == false {
		fmt.Fprintf(g.out, "当前没有可切换的自有隧道（没有已连接网络，或只有访客保留/不可启用隧道）。\n")
		return 0
	}
	fmt.Fprintf(g.out, "托盘切换（%s）: 成功 %d，失败 %d，跳过 %d\n", map[string]string{"disabled": "全部停用", "enabled": "全部启用", "none": "无动作"}[res.Action], res.SucceededCount, res.FailedCount, res.SkippedCount)
	for _, it := range res.Items {
		extra := ""
		if it.Code != "" {
			extra = " [" + it.Code + "] " + it.Message
		}
		fmt.Fprintf(g.out, "  - %s %s %s: %s%s\n", shortID(it.NetworkID), shortID(it.ServiceID), it.Name, it.Outcome, extra)
	}
	fmt.Fprintf(g.out, "切换后托盘状态: 可操作=%v 标签=%q 已启用=%d 可启用=%d\n", res.Tray.CanToggle, res.Tray.Label, res.Tray.EnabledCount, res.Tray.EligibleCount)
	return 0
}

// ---- import / preview ----

func cmdImport(g globalOpts, args []string) int {
	fs := newFlagSet(g, "import")
	name := fs.String("name", "", "本机显示的网络名（可选）")
	if code, ok := parseFlags(g, fs, args); !ok {
		return code
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return usageErr(g, "import 需要恰好一个 GLI2 邀请码参数")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	ctx, cancel := g.ctx()
	defer cancel()
	st, ierr := m.ImportInvite(ctx, rest[0], client.ImportOptions{NetworkName: *name})
	if ierr != nil {
		return fail(g, ierr)
	}
	if g.jsonOut {
		printJSON(g, st)
	} else {
		fmt.Fprintf(g.out, "已加入网络（新成员初始为访客，需房主/管理员调整角色后才能建隧道/分享邀请码）:\n")
		printStatus(g, st)
	}
	return 0
}

func cmdPreview(g globalOpts, args []string) int {
	if len(args) != 1 {
		return usageErr(g, "preview 需要恰好一个邀请码参数")
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	pv, perr := m.PreviewInvite(args[0])
	if perr != nil {
		return fail(g, perr)
	}
	if g.jsonOut {
		printJSON(g, pv)
		return 0
	}
	fmt.Fprintf(g.out, "邀请码预览（GLI2，未触网）:\n  服务器: %s\n  证书指纹: %s\n  网络: %s\n  有效期: %s\n  本地时钟预检过期: %v（服务端权威）\n", pv.ServerAddress, pv.CertFingerprint, pv.NetworkID, expiresText(pv.ExpiresAt), pv.ExpiredLocally)
	if pv.AlreadyImported {
		fmt.Fprintf(g.out, "  已导入: 是（%s，有效成员身份:%v）\n", pv.ExistingRole, pv.HasValidIdentity)
		if pv.NeedsInvite {
			fmt.Fprintf(g.out, "  本地身份需要重新加入")
			if pv.TerminalCode != "" {
				fmt.Fprintf(g.out, "（终态 %s: %s）", pv.TerminalCode, pv.TerminalMessage)
			}
			fmt.Fprintf(g.out, "\n")
		}
	} else {
		fmt.Fprintf(g.out, "  已导入: 否（导入后将以访客加入）\n")
	}
	return 0
}

// ---- run ----

func cmdRun(g globalOpts, args []string) int {
	fs := newFlagSet(g, "run")
	network := fs.String("network", "", "只运行指定网络（默认启动全部 Enabled 且非终态网络）")
	seconds := fs.Int("seconds", 0, "运行指定秒数后正常退出（0=直到 Ctrl+C）")
	if code, ok := parseFlags(g, fs, args); !ok {
		return code
	}
	m, err := openManager(g)
	if err != nil {
		return fail(g, err)
	}
	defer m.Close()
	events := m.Subscribe()
	if *network != "" {
		nid, perr := parseNetworkID(*network)
		if perr != nil {
			return fail(g, perr)
		}
		if serr := m.StartNetwork(nid); serr != nil {
			return fail(g, serr)
		}
		// 仅运行该网络：关闭其余已启用网络的自动启动效果（本进程启动时未 AutoStart，其他网络保持未启动）。
	} else {
		m.StartEnabled()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var timer <-chan time.Time
	if *seconds > 0 {
		t := time.NewTimer(time.Duration(*seconds) * time.Second)
		defer t.Stop()
		timer = t.C
	}
	if !g.jsonOut {
		fmt.Fprintf(g.out, "已启动客户端核心（%s %s）；设备名=%s；Ctrl+C 退出（真实退出仅关闭本机连接，不删除任何网络）。\n", cliName, client.ClientVersion, m.DeviceName())
		for _, st := range m.Statuses() {
			fmt.Fprintf(g.out, "  [%s] %s %s: %s\n", shortID(st.NetworkID), st.Name, st.Role, stateText(st))
		}
	}
	onEvent := func(ev client.Event) {
		if g.jsonOut {
			_ = json.NewEncoder(g.out).Encode(ev)
			return
		}
		line := fmt.Sprintf("%s 事件 %s", time.Now().Format("15:04:05"), ev.Type)
		if ev.NetworkID != "" {
			line += " [" + shortID(ev.NetworkID) + "]"
		}
		if ev.Message != "" {
			line += " " + ev.Message
		}
		if ev.Status != nil {
			line += " → " + stateText(*ev.Status)
			if ev.Type == client.EventInvite || ev.Type == client.EventNetwork {
				if ev.Type == client.EventInvite {
					line += fmt.Sprintf("（可见邀请 %d 条", len(ev.Status.Invites))
					if ev.Status.OwnInvite != nil {
						line += "；自己的邀请码有效至 " + expiresText(ev.Status.OwnInvite.ExpiresAt)
					}
					line += "）"
				}
				if ev.Status.HasSnapshot {
					line += fmt.Sprintf(" rev=%d 成员=%d 隧道=%d", ev.Status.Revision, len(ev.Status.Snapshot.Members), len(ev.Status.Snapshot.Tunnels))
				}
			}
		}
		if ev.Tray != nil {
			line += fmt.Sprintf(" 托盘: 可操作=%v 标签=%q 已启用=%d 可启用=%d", ev.Tray.CanToggle, ev.Tray.Label, ev.Tray.EnabledCount, ev.Tray.EligibleCount)
		}
		fmt.Fprintln(g.out, line)
	}
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return 0
			}
			onEvent(ev)
		case <-timer:
			return 0
		case <-ctx.Done():
			return 0
		}
	}
}
