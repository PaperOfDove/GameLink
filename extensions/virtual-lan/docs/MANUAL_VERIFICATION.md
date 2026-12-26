# 虚拟局域网扩展人工验证清单（真实 Windows 环境）

> 状态：**全部真实环境项 NOT RUN**（截至 v0.2.5 扩展实现完成时，仅在开发机运行了纯 Go fake 测试与真实命名管道往返测试；
> 未在真实机器上安装/启动 `GameLinkVlanHelper` 服务，未加载真实 Wintun 驱动，未执行 UAC/防火墙/休眠/双机发现验证）。
> 测试人员必须按本清单在受控 Windows 机器上逐项执行并填写结果与证据；未执行的项保持 **NOT RUN**，不得写成通过。

## 0. 测试环境与安全须知

- 推荐：两台 Windows 10/11 x64 机器（或一台主机 + 一台同 LAN 虚拟机）；同一物理局域网，测试前给 VM 做快照。
- 账号：一个管理员账号（UAC 可用）作为桌面交互用户；如验证 ACL 拒绝，另备一个**普通标准用户**账号（非 Administrators）。本地 `LocalSystem` 服务。
- 仅使用测试/合成环境：不要在存有重要配置的机器上测试；卸载/回滚前记录原有防火墙规则/路由，避免与现有 VPN/WireGuard 网卡冲突。
- 需要桌面端集成（扩展页/扩展管理后端）或等价的已验签 IPC 客户端来驱动 helper。本清单假设桌面端已按 [extensions.md](../../../docs/extensions.md) 与 [virtual-lan.md](../../../docs/virtual-lan.md) 完成集成。
- 全程不得记录/上传私钥、签名种子、生产 secret；候选 zip 的 SHA-256/大小可记录。日志/错误中不得出现 IPv4 负载或凭据。
- 建议先执行本目录 `scripts/manual-verify.ps1` 保存“启用前”基线报告；每个阶段再采集一次。

```powershell
# 只读收集器（不解压、不安装、不改任何系统设置；可重复运行）
pwsh -NoProfile -File extensions/virtual-lan/scripts/manual-verify.ps1 `
  -PackageZip dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip `
  -OutFile .tools/tmp/manual-vlan-01-baseline.txt
```

## 1. 自动化基线（本机可执行，非真实 Wintun/UAC）

在仓库根（Windows）执行并记录退出码与摘要（这些项应在人工清单开始前 PASS；若失败则不得发布）：

```powershell
pwsh -NoProfile -File scripts/go.ps1 vet ./extensions/virtual-lan/...
pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=1 -timeout 120s

$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X github.com/game-link/game-link/extensions/virtual-lan/helper.helperVersion=1.0.0" -o .tools/tmp/vlan-manual-check/gamelink-vlan-helper.exe ./extensions/virtual-lan/cmd/gamelink-vlan-helper
$env:GOOS='linux'; $env:GOARCH='amd64'
pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/vlan-manual-check/gamelink-vlan-helper-linux ./extensions/virtual-lan/cmd/gamelink-vlan-helper
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED

# 候选包（确定性）：记下 stdout 的 OUT_SIZE/OUT_SHA256，与发布清单签署值比对
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
```

| 项 | 期望 | 结果 |
|---|---|---|
| A1 `go vet`/`go test ./extensions/virtual-lan/...`（Windows 含真实命名管道测试） | exit 0；`helper`、`cmd/vlan-pack` 全部通过 | 待 QA/发布执行 |
| A2 Windows helper 交叉构建 | 产出 `gamelink-vlan-helper.exe`；不含在 `GameLink.exe` 构建图中 | 待 QA/发布执行 |
| A3 Linux stub 构建 | exit 0；`version/help` 可用，其余命令拒绝且不修改系统 | 待 QA/发布执行 |
| A4 `build-package.ps1` 两次构建 | 两次 SHA-256/字节数一致；与已签名 manifest `size`/`sha256` 一致 | 待 QA/发布执行 |
| A5 打包器/扩展单测 | 见 `extensions/virtual-lan/README.md` §5 覆盖项全部通过 | 待 QA/发布执行 |

## 2. 人工验证项（真实环境，初始均 NOT RUN）

> 结果列只允许填写 `PASS`（附证据路径）/`FAIL`（附缺陷编号）/`NOT RUN`。每条至少记录日期、机器/OS build、操作者。

### M1 扩展包与验签安装（来源：官方 GitHub Release）

1. 在桌面扩展页手动刷新清单：确认仅从官方 `main` 清单拉取、Ed25519 验签通过、显示 `virtual-lan 1.0.0`、平台 Windows、兼容 0.2.5。
2. 点击安装/启用：确认桌面校验 SHA-256/字节数/zip 布局/扩展元数据后原子解压到 `%APPDATA%\GameLink\extensions\virtual-lan\1.0.0\`；记录该目录文件。
3. 首次启用触发 UAC：输入管理员凭据。用采集器确认：
   - `HKLM\SOFTWARE\GameLink\VlanHelper` 的 `AllowedUserSid` = 当前交互用户 SID（`whoami /user`）、`InstalledVersion=1.0.0`、`InstallDir=%ProgramFiles%\GameLink\Extensions\virtual-lan\1.0.0`；
   - `%ProgramFiles%\GameLink\Extensions\virtual-lan\1.0.0\` 含 `gamelink-vlan-helper.exe`、`wintun.dll`、`extension.json`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`（及可选 `README.txt`）；无暂存/备份目录残留；普通用户对 Program Files 目录不可写；
   - `Get-Service GameLinkVlanHelper`：`Running`、`StartType=Automatic`；`Win32_Service`：`StartMode=Auto`、`StartName=LocalSystem`、`PathName` 指向受保护目录 exe + `service` 参数；
   - UAC 取消时：桌面报错且不谎报成功；不残留半安装服务/不删除已验证的用户版本（重复验证）。
4. 可选安装日志：`%ProgramData%` 无需额外日志文件；若事件日志源已注册，采集器显示服务启停事件。

**结果：NOT RUN**（真实 UAC/SCM/Program Files ACL 未执行）

### M2 命名管道 ACL 与握手

1. 服务 Running 时以**登记的交互用户**运行桌面并启用：IPC 连接 `\\.\pipe\GameLinkVlanHelper` 成功；握手 `HELLO_ACK` 显示 `helper_version=1.0.0`、`service_name=GameLinkVlanHelper`、`state=disabled`。
2. 以**另一普通标准用户**（非管理员、非登记 SID）尝试用 PowerShell 打开管道（例如 `[IO.File]::Open('\\.\pipe\GameLinkVlanHelper','Open','ReadWrite','None')` 或桌面切换到该用户启用）：应收到 Access Denied；不得收到 `HELLO_ACK`、不得启用适配器。以管理员账号（同属 Administrators）可打开符合契约。
3. 可选 ACL 取证：用 `AccessChk.exe -ou \\.\pipe\GameLinkVlanHelper`（Sysinternals，若环境允许）或 Procexp 查看 DACL：仅 `NT AUTHORITY\SYSTEM`、`BUILTIN\Administrators`、登记用户 SID 有完全控制；不存在 Everyone/Authenticated Users；为受保护 DACL。记录输出路径。
4. 安全负例：以普通用户/管理员删除或改写 `HKLM\SOFTWARE\GameLink\VlanHelper`：应被拒绝（HKLM 受保护）；自报 SID 的客户端无效（协议无此字段）。

**结果：NOT RUN**（真实受限令牌/跨用户 DACL 未验证；本机自动化仅覆盖 SDDL 生成、同用户打开与真实管道往返）

### M3 Wintun 适配器 / IPv4 配置 / 无出口

在桌面点击启用并取得租约（例如 `/24` 子网 `10.42.0.0/24`、自动租约 `10.42.0.10`、MTU 1400）后，运行采集器并保存报告：

1. `Get-NetAdapter -Name 'GameLink VLAN'` 存在且 Up/Connected；描述为 Wintun 类适配器。
2. `Get-NetIPAddress -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv4`：恰有租约 IP（`10.42.0.10/24`），`PrefixOrigin=Manual`（静态），无 DHCP/APIPA 地址；IPv6 无全局/链路本地地址（或绑定禁用后无 IPv6 地址）。
3. `Get-NetIPInterface -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv4`：`NlMtu=1400`、`InterfaceMetric=4270`、`Dhcp=Disabled`。
4. `Get-NetRoute -InterfaceIndex <ifIndex> -AddressFamily IPv4`：只有房间子网 on-link 路由（如 `10.42.0.0/24` `NextHop=0.0.0.0`）；**不存在** `0.0.0.0/0` 默认路由/网关；`Get-NetIPConfiguration -InterfaceAlias 'GameLink VLAN'` 的 `IPv4DefaultGateway` 为空。
5. `Get-DnsClientServerAddress -InterfaceAlias 'GameLink VLAN'` 无 helper 配置的 DNS 服务器。
6. `Get-NetAdapterBinding -Name 'GameLink VLAN' -ComponentID ms_tcpip6`：`Enabled=False`（若系统未安装该绑定组件，记录实际输出并核对无 IPv6 地址）。
7. 无出口验证：在启用状态下 `Resolve-DnsName example.com` / 浏览器访问互联网仍走物理网卡；`tracert 8.8.8.8` / `Test-NetConnection 8.8.8.8 -Port 53` 不经过 `GameLink VLAN`；向 `8.8.8.8` 发往虚拟网卡所在路由表的包不应出现默认路由。断开物理网络后访问公网应失败（虚拟适配器不提供出口）。
8. 断开/停用后：`GameLink VLAN` 适配器被移除（`Get-NetAdapter` 不存在）或不再有 IPv4 地址，服务仍 Running；重新启用可再次获得租约（试不同 IP/MTU/子网，如 `/29`、MTU 1280 或 576）。
9. 可选 Wintun 驱动取证：`fltmc`/`driverquery` 查看 Wintun 驱动加载版本（0.14.1），`pnputil /enum-drivers` 中该驱动发布者 WireGuard LLC；记录。
10. 注入错误（可选）：临时重命名/移走安装目录 `wintun.dll` 后再启用：应回滚并报 `ADAPTER_ERROR`（`state=error`，不转发），恢复文件后可重新启用成功；不得出现半配置适配器/规则。注意：操作 Program Files 需管理员且操作后立即还原，优先在测试 VM 执行。

**结果：NOT RUN**（真实 Wintun 驱动/适配器/路由未执行）

### M4 Windows 防火墙 / 网络位置 / 规则清理

1. 启用后 `Get-NetConnectionProfile -InterfaceAlias 'GameLink VLAN'`：`NetworkCategory=Private`（网络位置为专用；若识别为“未识别的网络”，等待重试后仍应为 Private；记录 `Name`）。
2. `Get-NetFirewallRule | Where Name -like 'GameLink-VLAN-*'` 恰 4 条（默认 discovery=true）：`GameLink-VLAN-TCP-In`、`GameLink-VLAN-UDP-In`、`GameLink-VLAN-mDNS-In`、`GameLink-VLAN-SSDP-In`；Encrypted 状态按系统默认（记录）。
3. 逐条查看过滤器（采集器已输出）：`Enabled=True`、`Direction=Inbound`、`Action=Allow`、`Profile=Private`；协议/端口：TCP Any、UDP Any、UDP LocalPort 5353、UDP LocalPort 1900；`RemoteAddress` 恰为房间子网（如 `10.42.0.0/24`），不是 Any/Public；接口过滤器为 `GameLink VLAN` 适配器；无公共/域配置文件规则、无公网范围规则。记录所有字段截图/文本。
4. 桌面对同一会话关闭“局域网发现/发现防火墙”选项（`configure discovery_firewall=false`）：规则数变 2（仅 TCP/UDP 入站），mDNS/SSDP 规则被删除；重新开启恢复 4 条。记录。
5. 启用期间修改房间子网/静态租约（`VLAN_LEASE_REQUEST` 或管理员更新房间后 `update_lease`/`enable`）：新规则 `RemoteAddress` 为新房间子网，旧子网规则不残留。
6. 停用（桌面点击停用或断开会话）：`GameLink-VLAN-*` 规则为 0；服务仍 Running；**其它扩展/系统的防火墙规则前后计数不变**（启用前用 `Get-NetFirewallRule | Measure-Object` 记录总数）。
7. 失败回退（可选，仅测试 VM）：临时禁用 Windows Defender Firewall 服务（`Set-Service mpssvc -StartupType Disabled` 需重启，或通过策略阻止 cmdlet——不要在生产机做）使 `New-NetFirewallRule`/`Set-NetConnectionProfile` 失败：桌面应显示 `FIREWALL_ERROR`，helper `state=error` 不转发、无规则/地址残留；恢复系统后重新启用成功。记录后恢复防火墙服务与快照。若不执行失败注入，保持 NOT RUN 项并说明自动化 fake 仅覆盖命令生成/回滚序列。
8. 卸载后规则全部清理；重启服务/重启系统后服务启动自动清理任何残留（可在测试 VM 中事先手工创建一条 `GameLink-VLAN-Orphan-Test` 规则验证启动时被删除，仅清理该前缀）。

**结果：NOT RUN**（真实防火墙 cmdlet/网络位置/Windows 防火墙服务未执行）

### M5 双机 IPv4 单播 / 子网广播 / 受限广播 / 组播（mDNS/SSDP）

环境：同一网络内 A、B 两台机器分别安装并启用扩展、加入同一房间（不同静态或自动租约，例如 A `10.42.0.10/24`、B `10.42.0.11/24`，网关均无），服务端/客户端为 v0.2.5 候选。所有探测在该虚拟适配器地址上进行（源/目的为租约 IP；UDP/TCP 均需验证）。

1. **单播 TCP**：B 上启动监听（PowerShell）：`$l=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Parse('10.42.0.11'),34567);$l.Start();$c=$l.AcceptTcpClient();$s=$c.GetStream();$b=New-Object byte[] 64;$n=$s.Read($b,0,64);Write-Host ("recv="+[Text.Encoding]::ASCII.GetString($b,0,$n));$c.Close();$l.Stop()`；A 上发送：`$c=[Net.Sockets.TcpClient]::new('10.42.0.11',34567);$s=$c.GetStream();$b=[Text.Encoding]::ASCII.GetBytes('tcp-unicast-ok');$s.Write($b,0,$b.Length);$s.Flush();$c.Close()`。期望 B 收到 `recv=tcp-unicast-ok`。反向再测一次。若失败先检查 M4 规则/Private 位置。
2. **单播 UDP**：B：`$u=[Net.Sockets.UdpClient]::new(34568);$u.Client.Bind([Net.IPEndPoint]::new([Net.IPAddress]::Any,34568));$ep=[Net.IPEndPoint]::new([Net.IPAddress]::Any,0);$d=$u.Receive([ref]$ep);Write-Host ("from="+$ep.Address+" data="+[Text.Encoding]::ASCII.GetString($d));$u.Close()`（注意绑定 Any 也会收到物理网卡？使用 `Get-NetUDPEndpoint -LocalPort 34568` 验证接收套接字绑定；若物理网卡也有流量，用防火墙/端口隔离避免误判——更严格做法：在 B 上先断开物理网卡，仅靠虚拟适配器通信，或绑定到 `10.42.0.11` 但广播/组播需 `ReuseAddress`）。A：`$u=[Net.Sockets.UdpClient]::new();$b=[Text.Encoding]::ASCII.GetBytes('udp-unicast-ok');$u.Send($b,$b.Length,'10.42.0.11',34568);$u.Close()`。期望收到。记录发送源地址为 A 租约 IP。
3. **子网广播**：B 监听同上（建议断开物理网卡/绑定房间端口，确保不是物理 LAN 广播）；A 发送到 `10.42.0.255`（房间子网广播地址）同一端口；期望 B 收到且源 IP 为 A 租约；房间外主机/同物理 LAN 上非房间成员不应收到（若有抓包验证）。组播/广播只在房间内；在不同房间 C（同网络另一房间或另一网络）监听同端口应**收不到**。
4. **受限广播**：A 发送到 `255.255.255.255` 端口；期望同房间 B 收到。记录 Windows 套接字可能需绑定虚拟适配器/启用 `EnableBroadcast` 的实际输出。
5. **组播 mDNS/SSDP**：验证房间子网内组播可达且被作用域规则允许：
   - mDNS：A/B 启用后确认防火墙允许 UDP 5353 入站（规则 mDNS-In）。可在 A 运行 `udp` 组播发送到 `224.0.0.251:5353`（源租约 IP），B 用 `SocketOptionName.AddMembership` 加入组并使用 `MulticastInterface` 指向 `10.42.0.11`（或使用实际支持 mDNS 的应用/游戏启动 LAN 发现）。记录 B 收到、以及房间外 C 未收到。
   - SSDP：A 发送到 `239.255.255.250:1900`（M-SEARCH 风格 UDP），B 加入组并绑定虚拟接口应收到；或运行实际 SSDP/局域网发现应用观察发现列表。
   - 若使用现成游戏/应用：两台进入其局域网联机/发现界面，确认互相发现并能进行房间内联机；记录应用名/版本与截图。ICMP Echo 不在规则开放范围，`ping` 失败不作为缺陷（TCP/UDP 探测为准）。
6. **隔离/无出口**：房间外主机/其他房间/其他网络无法通过单播/广播/组播到达；目标地址为 `8.8.8.8`、`192.168.x.x`、网络地址 `10.42.0.0`、`240.0.0.1` 的包不写入虚拟适配器/不被转发；D 为离线成员保留租约时，发往 D 的包丢弃不缓存（上线后旧包不补发）。
7. **MTU/分片**：发送接近 MTU 1400 与略小于/超过 MTU 的 UDP 数据报（如 1300/1400/1500 负载设置 Don't Fragment），验证在覆盖层可承载范围（≤1400）内单包/分片重组后送达；超过 MTU 的行为由 IP 层/应用决定，不要求覆盖层承载 >MTU 包（记录实际）。测试不同通告 MTU（服务端配置若支持或至少 1400）。
8. **断开/重连恢复**：B 断开网络/停用后 A 发往 B 的包丢弃；B 重连/重新启用（租约保留）后双向恢复；A 断线重连后同样恢复（租约由服务端保留，桌面重新 `VLAN_ROOM_LIST`→helper enable/update_lease）。
9. **限速/权限（服务端项联动）**：访客尝试启用/发送被拒；超速丢包不中断控制连接；记录服务端日志/计数（由 server/QA 清单覆盖，本清单只做端到端抽查）。

**结果：NOT RUN**（真实双机广播/组播/mDNS/SSDP 未执行；需记录每条子项结果）

### M6 休眠/唤醒与网络变化恢复

1. 在 A 启用且与 B 数据正常时，把 A 置为睡眠/休眠（开始菜单睡眠，或 VM 暂停/恢复；记录方式），等待 ≥10 秒后唤醒。
2. 观察：桌面扩展页/helper 日志出现恢复事件与 `EVENT(kind=state, status=enabled)`（或先 error 后由桌面重新 enable/update_lease）；服务日志（事件查看器 Application，源 `GameLinkVlanHelper`，若已注册）记录 `system resumed ... requesting virtual LAN recovery`。
3. 唤醒后采集：`GameLink VLAN` 适配器存在、IP/掩码/MTU/跃点恢复、网络位置 Private、4 条规则恢复；B→A 单播/广播/mDNS 可再次送达（必要时由桌面自动重新协商租约后 `update_lease`/`enable`）。
4. 故障恢复：唤醒期间临时让 `wintun.dll` 不可用（仅测试 VM，或通过注入工具模拟）使恢复失败：helper 进入 `state=error` 并上报 `last_error`（`ADAPTER_ERROR`/`FIREWALL_ERROR`），不残留半配置；恢复文件后桌面重新 enabled 成功。若不注入故障，记录正常唤醒路径结果并注明失败路径仅 fake 测试覆盖。
5. 网络变化：在启用状态下切换物理网络（Wi‑Fi 断开/重连、切换有线/无线、临时禁用再启用物理网卡）：
   - 期望 Windows NLA 可能把虚拟网络分类改回 Public 或丢失 IP 时，monitor 健康检查（默认每 30s）或 Wintun 读错误触发恢复，把 Private/规则/IP 恢复并上报 state 事件；虚拟适配器与物理网络无关，不应被删除/泄漏到公网配置。
   - 观察最多 30–60 秒内恢复；记录前后 `Get-NetConnectionProfile -InterfaceAlias 'GameLink VLAN'`。
6. 桌面重新协商：睡眠期间若服务端租约/房间变化（管理员更新房间/回收租约），唤醒后桌面收到快照并以 `enable`/`update_lease`/`disable` 下发最新配置，helper 不继续使用旧租约转发。

**结果：NOT RUN**（真实休眠/唤醒/电源事件/网络切换未执行）

### M7 桌面崩溃/断开自动清理、重连恢复、服务重启

1. 启用状态下强制结束桌面进程（任务管理器结束 `GameLink.exe` 或等价）：≤2 秒内（人工观察/采集器）`GameLink-VLAN-*` 规则为 0、虚拟适配器移除或 IPv4 地址清除、服务仍 Running；`helper status` 仍显示 installed；桌面不在时不转发任何包。
2. 重新启动桌面并连接/启用：新会话 HELLO 得到干净 disabled 状态，enable 成功恢复；旧会话管道已关闭不可复用。
3. 启用状态下重启服务（管理员 `Restart-Service GameLinkVlanHelper` 或 `sc stop/start`）：服务启动时清理孤儿规则/适配器；桌面重连后重新 enable 恢复。强制终止 helper 进程（`taskkill /F` 模拟崩溃，测试 VM）后重启/SCM 恢复策略：启动应清理残留（若服务未自动重启，管理员手动启动后验证清理）；不得遗留可用的孤儿转发。
4. 校验事件日志/采集器无 IPv4 负载、无密钥/凭据输出。

**结果：NOT RUN**（真实进程崩溃/SCM 重启/清理未执行）

### M8 更新、回滚与卸载

1. **更新**：在已有旧版本服务（如先安装 0.9.0 候选，或手工按旧版本目录/服务登记模拟）运行时，由桌面下载/验签新版本 1.0.0 并点击更新：
   - UAC 调起新版本 `install --user-sid` 成功：旧服务停止后切换到新路径 `...\1.0.0\gamelink-vlan-helper.exe`，服务 Running、`InstalledVersion=1.0.0`、`InstallDir` 更新，旧版本目录被清理，用户扩展目录由桌面更新；无暂存/备份残留。
   - 故障回滚（测试 VM）：临时让新版本服务启动失败（例如在受控副本中破坏/移走新 `wintun.dll` 或模拟启动失败；若不便注入，注明该项仅 fake 测试覆盖）：`install` 返回非零并向桌面报错；旧版本服务路径/登记/运行与旧版本文件恢复，旧目录仍在；桌面保留旧用户版本并提示失败。
2. **卸载**：桌面明确确认卸载 → UAC 调起已验签安装目录的 `gamelink-vlan-helper.exe uninstall`：
   - 服务停止并删除（`Get-Service` 不存在/SCM 无登记）；`GameLink-VLAN-*` 规则 0；虚拟适配器移除；`%ProgramFiles%\GameLink\Extensions\virtual-lan\` 删除；`HKLM\SOFTWARE\GameLink\VlanHelper` 删除；`%APPDATA%\GameLink\extensions\virtual-lan\` 由桌面删除；桌面状态记录清理。
   - 其他 GameLink 数据、其它扩展、其它防火墙规则/适配器不受影响；用户取消 UAC 时桌面明确报失败/未卸载，不谎报成功。
3. **幂等**：连续执行卸载/安装（含服务已停/目录缺失的场景）：命令返回 0（或报告真实未完成项非零并重试成功）；不重复报错、不删除无关文件。
4. 卸载后重启机器：不再有 `GameLinkVlanHelper` 服务/驱动残留（Wintun 驱动为共享驱动，若其它软件仍使用不得删除；本扩展只删除自己的服务/适配器/规则）。

**结果：NOT RUN**（真实更新切换/回滚/UAC 卸载/重启未执行）

## 3. 证据与缺陷记录

| 编号 | 项 | 日期 | 环境（OS build/机器/账号类型） | 结果（PASS/FAIL/NOT RUN） | 证据路径或缺陷编号 | 操作者 |
|---|---|---|---|---|---|---|
| M1-1 | 官方清单验签与包校验 | | | NOT RUN | | |
| M1-2 | UAC install --user-sid 布局/服务/登记 | | | NOT RUN | | |
| M1-3 | UAC 取消保持原状态 | | | NOT RUN | | |
| M2-1 | 登记用户 IPC 握手 | | | NOT RUN | | |
| M2-2 | 非登记普通用户被拒（访问拒绝） | | | NOT RUN | | |
| M2-3 | 管道 DACL 取证（仅 SY/BA/用户） | | | NOT RUN | | |
| M3-1..10 | Wintun 适配器/IPv4/MTU/跃点/无默认路由/无 DNS/IPv6 禁用/停用清理/失败回滚 | | | NOT RUN | | |
| M4-1..8 | Private 位置/4 条作用域规则/configure 2↔4/租约变化重建/停用仅删自有规则/失败回退/启动清理 | | | NOT RUN | | |
| M5-1..9 | 双机单播 TCP/UDP、子网/受限广播、224/4 mDNS/SSDP、隔离无出口、MTU、重连、限速权限联动 | | | NOT RUN | | |
| M6-1..6 | 睡眠唤醒恢复/事件/失败回退/物理网络切换/renegotiation | | | NOT RUN | | |
| M7-1..4 | 桌面崩溃断开清理/重连/服务重启/孤儿清理/日志脱敏 | | | NOT RUN | | |
| M8-1..4 | 更新切换/失败回滚/卸载/幂等/重启无残留 | | | NOT RUN | | |

> 任何 FAIL 必须附缺陷编号、复现步骤、采集器报告与相关事件日志（脱敏后）；修复后重新从对应项开始验证。
> 真实外部环境结果在测试人员填写前一律 **NOT RUN**；自动化 fake 测试通过不能替代上述人工项。
