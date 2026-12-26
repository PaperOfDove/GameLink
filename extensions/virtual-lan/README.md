# Game Link 虚拟局域网扩展（virtual-lan 1.0.0 / Windows）

本目录是独立于 `GameLink.exe` 的官方扩展实现：Windows helper/服务 `gamelink-vlan-helper.exe`
（服务名 `GameLinkVlanHelper`）、受限命名管道 IPC、Wintun L3 TUN、IPv4 地址/MTU/跃点配置、
专用网络位置与作用域防火墙规则、提权安装/更新/卸载，以及确定性打包脚本。

上层契约（协议、IPC、清单、zip 布局）见仓库内 [虚拟局域网契约](../../docs/virtual-lan.md) 与
[官方扩展框架契约](../../docs/extensions.md)。本扩展不修改 desktop/server/client 核心，
也不写入 `extensions/manifest.json`、不生成签名、不发布 Release。

## 1. 目录

| 路径 | 说明 |
|---|---|
| `cmd/gamelink-vlan-helper/` | 独立 exe 入口（仅转发到 `helper.Main`） |
| `helper/engine.go` | 状态机：disabled / enabled / error，enable/update_lease/configure/disable、回滚、休眠恢复、孤儿清理 |
| `helper/ipc.go`、`testfakes_test.go` | IPC 服务端：HELLO/HELLO_ACK 握手、单活动会话、请求分派、事件、数据帧、断开清理 |
| `helper/firewall.go` | PowerShell 防火墙规则生成/执行/回滚（仅本房间子网 + 适配器 + Private） |
| `helper/netconfig.go` | netsh 静态 IPv4/掩码/MTU/跃点、IPv6 绑定禁用、地址清除、健康检查 |
| `helper/install.go` | 提权安装/更新/卸载编排（与平台接口解耦，可用 fake 测试） |
| `helper/pipe_windows.go` | 真实 Windows 命名管道（显式受保护 DACL、overlapped I/O 并发读写） |
| `helper/wintun_windows.go` | 动态加载官方 `wintun.dll`（只用公开 API），L3 IPv4 读写会话 |
| `helper/installenv_windows.go` | SCM（`golang.org/x/sys/windows/svc/mgr`）、HKLM 登记值、管理员与 SID 校验、事件日志 |
| `helper/svc_windows.go` | SCM `svc.Handler`：启动/停止/Interrogate/电源恢复事件 |
| `helper/platform_windows.go`、`platform_other.go` | Windows 真实装配与 CLI 钩子；非 Windows 只编译 stub，拒绝一切系统修改 |
| `cmd/vlan-pack/` | 构建期确定性 zip 打包器（不随包分发）；产出后用 `pkg/extmanifest.VerifyVLANPackage` 自检 |
| `scripts/build-package.ps1` | 构建脚本：vet/测试 → 交叉构建 helper → 校验并取 Wintun → 确定性 zip |
| `scripts/manual-verify.ps1` | 只读人工验证诊断收集脚本 |
| `docs/MANUAL_VERIFICATION.md` | 人工验证清单（真实 Wintun/UAC/防火墙/双机/休眠均标 **NOT RUN**） |
| `extension.json` | 包元数据（id=virtual-lan, version=1.0.0, min client/server=0.2.5, platforms=["windows"]） |
| `third_party/`、`packaging/README.txt` | 第三方声明（Wintun 许可证全文）与包内 README |

## 2. 安全与功能边界

- **仅 IPv4 私网 L3**：虚拟适配器 `GameLink VLAN`（Wintun L3 TUN）只配置静态 IPv4/掩码/MTU/高跃点（4270），
  明确 `gateway=none`、不配置 DNS、不启用 DHCP、禁用适配器 IPv6 绑定；不做 ARP/L2 桥接、NAT、ICMP 代答或公网转发。
- **数据帧语义**（共享编解码见 `pkg/protocol/vlan_ipc.go`，本扩展只做 helper 侧强制）：
  - Wintun→桌面：`ParseIPv4Packet` 通过且 IPv4 源地址 == 当前租约 IP，否则静默丢弃并计数；不修改包内容。
  - 桌面→Wintun：目的必须是本机租约 IP、房间子网广播、`255.255.255.255` 或 `224.0.0.0/4` 组播（含 mDNS/SSDP）；
    源必须位于房间子网且不等于本机 IP；其他目的（其他单播、子网外、`240/4`、回环、网络地址）与未启用状态一律丢弃。
  - 双向队列有界（默认 128，测试可调）；满时丢包计数，不阻塞控制请求；禁用后写方向门控保证不发送已排队的旧包。
  - 日志/错误事件只含状态、错误码与计数，不含 IPv4 载荷/凭据。
- **命名管道 IPC**（`\\.\pipe\GameLinkVlanHelper`）：字节模式、双向、`PIPE_REJECT_REMOTE_CLIENTS`、overlapped I/O。
  DACL 为受保护 `D:P(A;;GA;;;SY)(A;;GA;;;BA)`，仅当安装登记了合法且非宽泛内置主体的 `AllowedUserSid` 时追加
  `(A;;GA;;;<SID>)`；没有 Everyone/Authenticated Users。服务只从受保护 HKLM 登记读取 SID，不信任客户端自报。
  首帧必须为 HELLO（5 秒超时、版本/JSON 校验失败即关闭）；新连接 HELLO 成功即作废旧会话并清理为干净 disabled；
  断开/服务停止立即清理。未知 op → `UNSUPPORTED_OP`；字段校验 → `BAD_REQUEST`/`INVALID_CONFIG`。
- **启用失败回滚**：Wintun 打开失败 → `ADAPTER_ERROR`；IPv4/MTU/跃点配置失败 → 清理地址并关闭 TUN → `ADAPTER_ERROR`；
  防火墙/网络位置失败 → 删规则、清地址、关 TUN → `FIREWALL_ERROR`。`state=error` 不转发，发射 error + state 事件，
  可再次 `enable` 恢复。`update_lease`/`configure` 仅在 enabled 可用，失败同样回滚为不转发错误态（configure 恢复原选项）。
- **防火墙/网络位置**：启用时先把适配器网络位置设为 Private（最多 6 次、间隔 500ms 重试），再创建规则：
  `GameLink-VLAN-TCP-In`（TCP Any）、`GameLink-VLAN-UDP-In`（UDP Any）；默认发现规则另加
  `GameLink-VLAN-mDNS-In`（UDP 5353）与 `GameLink-VLAN-SSDP-In`（UDP 1900）。全部为入站 Allow、
  `-Profile Private`、`-InterfaceAlias 'GameLink VLAN'`、`-RemoteAddress '<房间子网CIDR>'`；无公共/域配置文件或无范围规则。
  `discovery_firewall=false` 仅建前 2 条。禁用/断开/卸载/服务启动清理时仅按 `GameLink-VLAN-*` 前缀删除本扩展规则。
- **状态机**：单活动 IPC 会话；默认 `discovery_firewall=true`（跨 disable/enable 保留，新连接重置）。
  计数器自进程启动累计。`status`/`ping` 任意时刻可用。
- **休眠/网络变化恢复**：SCM `SERVICE_CONTROL_POWEREVENT` 的 resume 事件、Wintun 读错误（适配器终止）与可选的周期健康检查
  （`WindowsNetConfigurator.CheckLink`：适配器存在 + 租约 IP 存在 + 网络分类仍为 Private）触发异步恢复：重建 TUN/IPv4/规则，
  成功发 `EVENT(kind=state, status=enabled)`，失败进入 error 并上报错误；桌面核心随后用 `enable`/`update_lease` 下发重新协商的租约。
- **孤儿清理**：服务启动、安装前、卸载时会清理 `GameLink-VLAN-*` 规则、关闭残留 Wintun 句柄、移除 `GameLink VLAN` 适配器。

## 3. 构建、测试与打包

环境：Go 1.27.5（`go.mod`；工作区可用 `.tools/go` 或 PATH 中的 go）、PowerShell 5.1+/pwsh。

```powershell
# 仅扩展测试/vet（本机 Windows 会运行真实命名管道传输测试；Wintun/SCM/UAC/防火墙为 fake/命令生成测试）
pwsh -NoProfile -File scripts/go.ps1 vet ./extensions/virtual-lan/...
pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=1

# 交叉构建 Windows helper 与 Linux stub
$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X github.com/game-link/game-link/extensions/virtual-lan/helper.helperVersion=1.0.0" -o .tools/tmp/gamelink-vlan-helper.exe ./extensions/virtual-lan/cmd/gamelink-vlan-helper
$env:GOOS='linux'; $env:GOARCH='amd64'
pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/gamelink-vlan-helper-linux ./extensions/virtual-lan/cmd/gamelink-vlan-helper
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED

# 官方候选包（确定性；不签名/不发布；由发布流水线签名并写 manifest）
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
```

`build-package.ps1` 流程：
1. `go vet ./extensions/virtual-lan/...` + `go test ./extensions/virtual-lan/... -count=1`（可用 `-SkipTests` 仅调试跳过）。
2. `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X ...helperVersion=<Version>"`。
3. 获取官方 **Wintun 0.14.1** `wintun-0.14.1.zip`（`-WintunArchive` / `GAMELINK_WINTUN_ARCHIVE` / `.tools/downloads` 缓存 / `https://www.wintun.net/builds/wintun-0.14.1.zip`）。
   强制校验：
   - 归档 SHA-256 `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51`
   - 解出 `bin/amd64/wintun.dll` SHA-256 `e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce`
   - 官方 `LICENSE.txt` SHA-256 `183adac21e7d96c508c8fd34d394b7b6708bc81564ad1bad61ab66143a008cd2`
   - Authenticode：`Status=Valid` 且签名者含 `WireGuard LLC`（受控离线环境可显式 `-SkipSignatureCheck`，哈希仍强制）。
   0.14.1 的驱动已内嵌于官方签名的 `wintun.dll`，不单独分发 `wintun.sys`。
4. 暂存目录 `.tools/tmp/ext-vlan-build/<Version>/`：`extension.json`、helper exe、`wintun.dll`、根 `LICENSE`、
   `third_party/THIRD_PARTY_NOTICES.txt`（含 Wintun 许可证全文 + x/sys/Go BSD 声明）、`packaging/README.txt` → `README.txt`。
5. `go run ./extensions/virtual-lan/cmd/vlan-pack`：只接受白名单根级普通文件与必选文件；核对 `extension.json` 官方固定值；
   固定条目顺序（extension.json, gamelink-vlan-helper.exe, wintun.dll, LICENSE, THIRD_PARTY_NOTICES.txt, 可选 wintun.sys, README.txt）、
   固定时间戳 `1980-01-01 00:00:00`、Deflate 默认级别、统一权限 0644、无注释；写入后用 `extmanifest.VerifyVLANPackage` 自检
   （大小、SHA-256、zip 布局、元数据一致）；任何失败不覆盖已有输出。
6. 默认输出 `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（根 `dist/` 已被 `.gitignore` 忽略，不提交 zip/exe/dll）。
   同一工具链与相同输入重复构建逐字节一致；脚本 stdout 打印 `OUT_ZIP=`, `OUT_SIZE=`, `OUT_SHA256=`。

> 字节确定性依赖于相同的 Go 工具链与模块版本（go.mod 固定 Go 1.27.5）；不同 Go 版本的标准库 flate 压缩实现变化可能改变 zip 字节。
> 发布时请以该次构建产物的 `size`/`sha256` 签署 manifest。

## 4. 安装/更新/卸载（UAC 提权调用）

桌面在验签并解压到用户扩展目录后，仅通过 UAC 调起 `gamelink-vlan-helper.exe`：

- `install --user-sid <SID>`：校验管理员令牌、SID 文本/Windows 转换并拒绝宽泛内置主体（Everyone/Authenticated Users/Administrators/Users/Guests/Anonymous/SYSTEM/服务账户/INTERACTIVE）。
  从当前 exe 目录仅复制白名单包文件到 `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`（暂存目录 + 原子改名；不跟随符号链接/目录）。
  停止旧服务（如有）并做孤儿清理 → 注册/更新自动启动、`LocalSystem`、`ErrorControl=normal` 服务，
  `ImagePath` 引号包裹的 `"<InstallDir>\gamelink-vlan-helper.exe" service` → 写
  `HKLM\SOFTWARE\GameLink\VlanHelper`：`AllowedUserSid`、`InstalledVersion`、`InstallDir` → 启动并等待 Running → 清理旧版本目录/备份。
  任一步失败会恢复旧文件/备份、旧登记值，并尝试恢复旧服务注册与运行；全新安装失败则删除服务、登记值与新目录；返回非零。
- `uninstall`：要求管理员；停止并删除服务、清理规则/适配器、删除 `%ProgramFiles%\GameLink\Extensions\virtual-lan\`（仅本扩展受保护目录）与登记值；
  不删除 `%APPDATA%` 用户扩展目录或无关文件。幂等；部分失败会继续其余步骤并以非零退出报告未完成项供重试。
- `service`：仅由 SCM 启动（`LocalSystem`）。启动时清理孤儿、按 HKLM 的 `AllowedUserSid` 创建带 DACL 的管道，运行引擎与 monitor。
- `status` / `version` / `help`：只读诊断；`cleanup`：提权清理孤儿规则/适配器（内部/人工验证用）。

首次启用/更新/卸载由桌面经 UAC 发起；停用不发 UAC，仅 IPC `disable`（保留服务）。
本机自动化测试只以 fake SCM/注册表验证编排；**真实 UAC、SCM、Program Files ACL 行为为人工 NOT RUN**。

## 5. 自动化测试覆盖（本机可执行）

`pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=1`：

- **helper**：
  - 手工 IPC 编解码由共享 `pkg/protocol` 测试覆盖；本扩展测试覆盖真实服务端握手/超时/畸形首帧/误用 id/响应顺序、
    enable/disable/update_lease/configure/status/ping、错误码、回滚、事件（log/error/state）、断开清理、新会话驱逐旧会话、
    shutdown 清理、pending 握手不影响活动会话。
  - 数据面：Wintun→IPC 源校验与字节不变；IPC→Wintun 仅本机单播/子网广播/受限广播/224/4 组播 + 源在子网且非本机；
    拒绝其他单播/公网/保留地址/网络地址/越界源/自源伪造；未启用/error 静默丢弃；有界队列溢出计数且控制不被阻塞。
  - 休眠/恢复：`HandleResume` 成功重建并 state 事件、失败进入 error+事件、可重新 enable；monitor 处理电源信号、
    健康探测失败、TUN 读错误；禁用时无操作。
  - 防火墙命令生成：规则数量/顺序/参数、仅 Private + 适配器别名 + 房间子网、mDNS/SSDP 端口、失败回滚删除、错误诊断。
  - IPv4 配置命令：`gateway=none`、静态地址/正确掩码、MTU、metric 4270、store=active、禁用 IPv6 绑定并复核、
    `netsh ipv4 delete address` 清除；断言无 DHCP/DNS/默认路由；失败停止并报错。
  - 安装器：全新建/同版本重装/跨版本更新（先停旧、切路径、清旧目录）、启动/注册/复制失败回滚恢复旧文件与旧服务、
    非管理员/非法 SID/路径穿越拒绝、完整卸载只删受管目录与登记、幂等与失败聚合重试。
  - 孤儿清理调用全部后端并聚合错误；告警日志事件；并发数据压力。
  - **Windows 真实命名管道测试**（`pipe_windows_test.go`，仅 Windows 运行）：真实 `CreateNamedPipe`/`CreateFile` 往返
    HELLO→enable→TUN/IPC 数据双向→configure→断开清理→重连；握手超时关闭；Serve 取消能唤醒 pending ConnectNamedPipe；
    校验 SDDL 仅 SY/BA/允许用户 SID，拒绝宽泛 SID。
- **cmd/vlan-pack**：确定性（不同 mtime/目录重建字节相同）、根目录普通文件白名单/顺序/固定时间戳、缺必选/未知文件/子目录/
  错误元数据/不支持版本/平台/服务名拒绝且不覆盖旧输出、CLI 输出。
- **未在自动化中执行**：真实 `wintun.dll` 驱动加载/适配器创建、真实 SCM 服务安装/启停、UAC、Windows 防火墙/网络位置 cmdlet
  的实际生效、真实双机单播/广播/mDNS/SSDP、休眠/唤醒、恶意标准用户访问管道被拒。全部列为 **NOT RUN**，见人工清单。

## 6. 已知限制与人工 NOT RUN

见 [docs/MANUAL_VERIFICATION.md](docs/MANUAL_VERIFICATION.md)。在真实 Windows 测试机/双机环境按清单执行并记录证据前，不得把上述
外部行为写成已通过。非 Windows 构建仅为编译 stub，不注册服务、不创建管道、不修改任何系统设置。
