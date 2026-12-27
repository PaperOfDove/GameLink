# Game Link 官方扩展与虚拟局域网用户手册（v0.2.6）

> 适用范围：Game Link（鸽链）**v0.2.6** 桌面客户端 `0.2.6`、服务端 `0.2.6`、客户端核心/CLI `2.0.6`、官方扩展 `virtual-lan 1.0.0`（Windows；**扩展清单/zip/签名与独立 Release `ext-vlan-v1.0.0` 在 v0.2.6 保持不变、不重发、无需重装**）。协议仍为 `gamelink/2`。v0.2.6 是稳定性与测试可靠性补丁（CI-01、LN-R025-01/02/03 修复、LN-R025-04 文档更正等），不改变本手册所述扩展安装/验签/VLAN 使用流程；已知非阻断 backlog `ImportInvite` 既有恢复分支见 [`release-v0.2.6.md`](release-v0.2.6.md) §5.1。
> 本文面向**使用者与人工复核人员**：如何在扩展页安装/更新/启用/停用/卸载官方扩展，如何用虚拟局域网扩展在同一个 Game Link 网络内组起 IPv4 三层（L3）虚拟局域网，以及真实 Windows 环境的人工验证清单与已知限制。
> 技术契约（实现与审核的权威口径，不在此重复细节）：[`extensions.md`](extensions.md)（清单签名、包校验、安装/更新/卸载行为、发布流水线）、[`virtual-lan.md`](virtual-lan.md)（VLAN 协议/权限/租约/数据面/helper IPC）。真实 Windows 人工验证逐项步骤与证据模板见 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)；扩展构建/测试见 [`extensions/virtual-lan/README.md`](../extensions/virtual-lan/README.md) 与 [`extensions/README.md`](../extensions/README.md)；桌面端实现见 [`desktop/README.md`](../desktop/README.md)。
> **验证状态（如实披露）**：扩展管理、VLAN 协议/房间/租约/转发与 helper 自动化已在 Windows 开发机与 WSL2 Linux 上通过（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13）；真实 Wintun 驱动加载、`GameLinkVlanHelper` 实际 SCM 服务、UAC 弹窗、Windows 防火墙/网络位置实际生效、双机广播/mDNS/SSDP 发现、休眠/唤醒恢复、真实 exe 界面**尚未实跑（NOT RUN）**；真实 GitHub Actions/Release 在线发布与 raw 清单/资产下载验签已由 captain 实测通过（`ext-vlan-v1.0.0`），必须由人工按清单在真实 Windows 环境复核，结果交回前不得写成已通过。

## 1. 先看：你需要准备什么

| 项目 | 要求 / 说明 |
|---|---|
| 桌面客户端 | Windows 10 2004 (19041)+ 或 Windows 11 x64，`GameLink.exe` **0.2.6**（PE `0.2.6`）；需要 WebView2 Runtime（Windows 11 通常自带）；已安装的 `virtual-lan 1.0.0` 升级后继续可用 |
| 服务端 | `gamelink-server` **0.2.6**（Docker 8443/udp 或 systemd 443/udp，均不新增端口/配置字段）；仍用你现有的中继服务器、网络与邀请码 |
| 虚拟局域网扩展 | 官方 `virtual-lan 1.0.0`（仅 `windows`），由客户端扩展页从官方 GitHub Releases 在线下载；**不提供离线/第三方/镜像安装** |
| 网络与角色 | 房主或管理员负责创建/编辑/删除房间；房主/管理员/玩家可以加入房间；**访客只读，不能加入或持有租约** |
| 权限 | 普通成员无需管理员权限；首次启用扩展、更新服务版本或卸载服务时 Windows 会弹 UAC 管理员同意框（`GameLinkVlanHelper` 服务以 `LocalSystem` 自动启动） |
| 网络环境 | 覆盖层只承载 **IPv4 私网**（房间子网必须为 RFC1918 `/16`–`/29`）；**没有 IPv6、DHCP、DNS、默认网关/出口或公网转发**；成员仍需能连到同一个中继服务器 |

**只有服务端与桌面都支持 VLAN（服务端与桌面均 ≥ `0.2.5`；当前 `0.2.6` 均支持）且扩展为 `1.0.0` 时才能使用虚拟局域网。** `0.2.6` 桌面连接 `0.2.4` 或更旧服务端时，既有端口映射/邀请/角色照常工作，扩展页会显示「需要升级服务端」并禁用启用按钮；升级服务端后再试即可。旧客户端（含 `0.2.5`）连接 `0.2.6` 服务端行为不变；`virtual-lan 1.0.0` 的 `min_client_version/min_server_version` 仍为 `0.2.5/0.2.5`，不抬高下限。

> 版本与产物：桌面 `0.2.6`（`dist/GameLink.exe` **16,536,576 字节**，SHA-256 `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`）、扩展 zip **仍为 1,998,714 字节 / SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`**（不变、不重发）、已签清单 819 B / SHA-256 `54cdf96a…bfb8a3`（不变）、服务端 `gamelink-server 0.2.6 (protocol v2)`、客户端核心/CLI `2.0.6`。以最终 Release 附件、随附 `SHA256SUMS` 与扩展页实际显示为准；详见 [`release-v0.2.6.md`](release-v0.2.6.md) 与 [`release.md`](release.md)。v0.2.6 的 GitHub Actions 全部 job/Release 待 captain 发布阶段实跑回填，本文不预填通过。

## 2. 扩展页：官方扩展的来源、校验与操作

### 2.1 在哪里

打开 `GameLink.exe` → 左侧边栏「**扩展**」（拼图图标）。当官方清单显示有比本机更高的可用版本时，入口旁显示「更新」徽标。扩展页包含三块：

1. **官方扩展卡片**：名称、简介、版本、大小、最低客户端/服务端版本、状态徽标（未安装 / 可安装 / 已安装 / 可更新 / 已启用 / 已运行 / 已停用 / 需要升级服务端等）以及「安装」「更新」「启用」「停用」「卸载」按钮。
2. **系统服务与虚拟网卡状态**：`GameLinkVlanHelper` 服务安装/版本/helper 连接状态、适配器 `GameLink VLAN · IP/前缀`、房间子网/MTU、防火墙规则数、收/发/丢弃计数、helper 最近错误（原样显示）。
3. **扩展日志**：客户端扩展管理事件与 helper 日志，按时间/级别/来源/原始消息展示，可清空（保留最近 300 条，原文不改写）。

扩展页打开时会**自动在线刷新一次**官方清单；右上角「刷新清单」可手动重试。清单刷新失败时只提示错误，不展示可安装状态，也不会回退到缓存/镜像/本地清单。

### 2.2 唯一官方来源与校验（你能核对的信任链）

- **清单**：只从仓库 `main` 的固定地址 `https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json` 在线拉取。清单是 Ed25519 签名信封，客户端**只信任内嵌在程序里的官方公钥**（`pkg/extmanifest/official_key.go`，公钥不是秘密），不信任清单自带的密钥/算法/URL。
- **扩展包**：只从已签名清单条目里的 `download_url` 下载，即官方 GitHub Releases 资产 `https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip`（独立 Release tag `ext-vlan-v1.0.0`，不是主程序 tag）。
- **安装前校验**：客户端先验证清单签名与规范载荷 → 平台必须是 `windows` → 桌面版本 `≥ 0.2.5`（`0.2.6` 满足） → 下载时限制大小并显示进度/支持取消 → 校验 zip 字节数、**SHA-256**、zip 只允许根级白名单普通文件（拒绝目录/符号链接/加密/重复名/路径穿越/未知文件）→ `extension.json` 与已签名条目逐字段一致 → 才按白名单安全解压到本机扩展目录并原子切换。任何一步失败都不会覆盖旧版本、不会执行包内程序。
- **不支持**：离线包、第三方源、镜像、自定义清单 URL、本地替代清单、跳过哈希、后台静默自动更新、降级安装。若清单或资产尚未发布/无法访问，只会报错并保留原状态。

### 2.3 安装、更新、启用、停用、卸载

所有操作都由你在扩展页**手动点击**触发。静默安装指的是不走向导、不逐文件确认，但会有进度/阶段提示，失败会原样显示错误并写入扩展日志。

| 操作 | 你点按钮后发生什么 | 权限 / 状态 |
|---|---|---|
| **安装** | 在线重新验签清单 → 满足 Windows 平台与 `≥0.2.5` 客户端版本 → 从官方 Release 下载 zip（可取消）→ 大小/SHA-256/zip 结构/`extension.json` 校验 → 解压到 `%APPDATA%\GameLink\extensions\virtual-lan\<version>\`（先暂存目录，成功后原子改名）→ 记录安装版本与文件摘要 | 只写用户目录，**安装本身不弹 UAC**；失败清理临时文件、保留旧状态 |
| **更新** | 仅当清单版本**高于**本机已安装版本且扩展**未启用/未占用**（helper 未启用、无活动 IPC 会话）时可用。先下载并完整校验新版本到独立暂存目录并切换用户目录；若系统服务已安装，则经 UAC 用**新版本 helper** `install --user-sid <你的用户SID>` 更新服务；失败保留/回滚旧用户目录并尝试恢复旧服务 | 已启用/运行中不能更新（界面会禁用并说明）；更新不会降级，也不会后台自动进行；UAC 被取消视为失败并保留旧版 |
| **启用** | 校验本机已安装 helper 存在且摘要与安装记录一致；若所有已连接网络都明确不支持 VLAN，直接提示「当前中继服务器不支持虚拟局域网，请先升级服务端。」并拒绝启用；服务未安装或版本不一致 → UAC 调起已验签并已安装到受保护目录的 helper `install --user-sid <SID>`（注册/更新自动启动、`LocalSystem` 服务）→ 连接命名管道并下发当前租约 `enable`；若眼下无活动租约，则保持服务已连接但适配器停用，等你加入房间后自动启用 | 首次启用/服务版本不一致时弹 **UAC**；**用户取消 UAC = 失败**，偏好恢复停用、不留下半启用状态；成功后记住启用偏好 |
| **停用** | 仅经 IPC `disable` 停用转发、清除适配器 IPv4 配置/规则，然后断开当前会话；**保留 `GameLinkVlanHelper` 服务与用户扩展文件** | **不弹 UAC**；下次启用无需重装；helper 在管道断开时也会自动清理 |
| **卸载** | 先停用并断开 helper 会话 → 若系统服务已安装，经 UAC 调起受管 helper `uninstall`（停止并删除服务、清理本扩展防火墙规则/适配器、删除 `%ProgramFiles%\GameLink\Extensions\virtual-lan\` 与登记项）→ 成功后删除 `%APPDATA%\GameLink\extensions\virtual-lan\` 与本机安装状态 | 二次确认，**明确不可逆**并说明移除范围；任何一步失败会报告未完成项并**保留**本机文件/安装状态供重试，不会谎报已卸载；不删除受管目录以外的用户文件 |

补充说明：

- **下载/校验/安装阶段**有阶段消息、字节进度/百分比与取消按钮；取消或失败保留原版本并记录原始错误。
- **扩展日志清空**只清空扩展页日志显示，不影响已安装文件/服务状态；日志不记录载荷/密钥/凭据。
- **启用偏好**保存在 `%APPDATA%\GameLink\extensions-state.json`（`version`/`enabled`/`installedVersion`/`installedAt`/`helperSha256`/`packageSha256`，原子写）。启动加载时会校验已安装目录必需文件与 helper SHA-256；缺失或被篡改视为未安装并停用。
- **自动恢复**：已持久化启用且服务版本匹配时，客户端在重连/租约恢复/角色变化等事件后自动连接 helper 并下发 `enable`/`update_lease`；helper 重启或管道意外断开会自动重连并重发配置。**自动恢复不会额外弹 UAC**；若服务未安装或版本不匹配，只报告错误，需要你到扩展页点击启用/重试。
- **退出客户端**：发送 `disable`（最多等 8 秒）并关闭 IPC 会话，再关闭客户端核心；**不卸载服务、不删除文件**。服务保持自动启动，停用后等待下次连接。

### 2.4 本机文件与登记位置（排查/手工清理时用）

| 位置 | 内容 | 谁写入 |
|---|---|---|
| `%APPDATA%\GameLink\extensions\virtual-lan\<version>\` | 经验证并解压的扩展包文件（`extension.json`、`gamelink-vlan-helper.exe`、`wintun.dll`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`、可选 `README.txt` 等） | 桌面扩展管理器（卸载时删除；失败时保留） |
| `%APPDATA%\GameLink\extensions-state.json` | 扩展启用偏好、安装版本、摘要 | 桌面扩展管理器 |
| `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\` | 受保护的 helper 安装目录（`LocalSystem` 服务运行此处的 exe） | 仅通过 UAC 提权的 helper `install`（`uninstall` 删除） |
| Windows 服务 `GameLinkVlanHelper`（显示名 `Game Link VLAN Helper`，自动启动、`LocalSystem`） | SCM 服务登记，`ImagePath` 指向受保护目录 helper 的 `service` 子命令 | helper `install` / `uninstall` |
| `HKLM\SOFTWARE\GameLink\VlanHelper` | `AllowedUserSid`、`InstalledVersion`、`InstallDir` | helper `install` / `uninstall` |
| 虚拟适配器 `GameLink VLAN`（Wintun L3 TUN）与 `GameLink-VLAN-*` 防火墙规则 | 仅在启用并持有租约时配置；停用/断开/卸载/服务启动时会清理 | helper 引擎 |
| 命名管道 `\\.\pipe\GameLinkVlanHelper` | 仅允许 `SYSTEM`、`Administrators` 与登记的当前用户 SID 的本地受保护管道；拒绝远程客户端与其他用户 | `GameLinkVlanHelper` 服务 |

> 不要手动编辑 `extensions-state.json` 或服务登记来绕过启用/卸载；不要从其他来源替换 `gamelink-vlan-helper.exe`/`wintun.dll`。手工清理步骤见 §6。

### 2.5 扩展页常见状态与提示

| 状态/提示 | 含义与处理 |
|---|---|
| 未安装 / 可安装 | 清单验签与兼容检查通过，可点击安装；安装前请核对版本与大小 |
| 已安装 / 已停用 | 文件已校验落盘、未启用或已停用；可启用/卸载；服务是否安装以「系统服务」区为准 |
| 已启用 / 已运行 | 偏好启用且 helper 正常；若本机无活动租约，适配器保持停用直到你加入房间 |
| 可更新 | 签名清单版本高于本机且当前未启用/未占用；点击更新后走 UAC（若服务已安装） |
| 需要升级服务端 | 当前连接的服务端不支持 VLAN；升级中继服务端到 `0.2.6`（或 ≥ `0.2.5` 的兼容版本）并重启客户端连接后再启用；既有端口映射仍可用 |
| 扩展未启用 / 未运行 / helper 错误 | 按扩展页提示启用或查看「helper 最近错误」/扩展日志原文；`ADAPTER_ERROR`、`FIREWALL_ERROR`、`INVALID_CONFIG`、`NOT_ENABLED` 等会连同原文显示 |
| 签名/哈希/网络/下载失败 | 原样显示错误并写日志；不会安装半成品；可「刷新清单」或检查网络后重试。若持续提示签名无效，不要尝试其他来源安装 |

## 3. 虚拟局域网怎么工作（用户视角）

- 虚拟局域网是**可选的官方扩展**，复用你现有的中继服务器、Game Link 网络、邀请码与成员身份；不新增服务器、端口或账号。
- 在同一网络内，房主/管理员可创建最多 **4 个房间**，每个房间是一段互不重叠的 RFC1918 私网子网（`/16`–`/29`）。每个参与者（房主/管理员/玩家）**全局同一时刻只能加入一个房间**（跨全部网络也一样）。
- 加入房间后你会得到一个 **IPv4 租约**（自动分配或静态指定）。本机 helper 把该 IP 配到 `GameLink VLAN` 适配器上（不设默认网关、不配 DNS、不启用 DHCP/IPv6），于是你可以在游戏/应用里直接使用这个 IPv4 地址，与**同房间**其他在线成员通信。
- 覆盖层只转发以下房间内流量：**到某一租约 IP 的单播**、**房间子网广播地址**、**受限广播 `255.255.255.255`**、以及 **IPv4 组播 `224.0.0.0/4`**（含 mDNS `224.0.0.251:5353`、SSDP `239.255.255.250:1900`）。后三类（广播/组播）只发给同房间其他在线持租约者，不回发给自己，也绝不跨房间/跨网络。
- **没有出口网关**：目的地不在本房间子网的单播（公网、其他私网、其他房间子网、`240.0.0.0/4`、回环等）一律丢弃；访问互联网仍用你正常上网的网卡。覆盖层不提供 NAT、ICMP 代答、ARP 或 IPv6。
- **离线/重启保留**：租约没有过期时间。你离线或服务端/客户端重启后，重新上线并取回原租约即可继续用原 IP；代价是离线成员仍占用地址与房间容量（每房间最多 64 个含离线租约）。

## 4. 房主/管理员：创建与管理房间

房主或管理员在扩展页的「虚拟局域网」区选择已连接且支持 VLAN 的网络（界面显示角色、在线状态与能力限额），然后：

### 4.1 新建房间（房主/管理员）

点击「新建房间」，填写：

| 字段 | 规则 |
|---|---|
| 房间名称 | 必填，合法 UTF-8、≤96 字节、无首尾空白/控制字符；同网络内名称精确唯一（重名 → `VLAN_ROOM_NAME_CONFLICT`） |
| 子网 CIDR | 规范 IPv4 **网络地址**形式（主机位必须为 0，如 `10.42.0.0/24`，不能写 `10.42.0.1/24`）；前缀 `/16`–`/29`；整个子网必须在 RFC1918 私网内（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`）；同网络内任意两个房间子网不得重叠（→ `VLAN_SUBNET_CONFLICT`） |
| 自动池 | `pool_start`、`pool_end`：自动分配闭区间，必须在可用主机地址范围（网络地址+1 … 广播地址-1）内，`pool_start ≤ pool_end` 且至少 1 个地址；**不得**包含网络地址/广播地址（→ `VLAN_INVALID_RANGE`） |
| 静态范围（可选） | `static_start`、`static_end`：**同时填写或同时留空**；非空时也必须在可用主机范围内、顺序正确，且不得与自动池重叠（→ `VLAN_INVALID_RANGE`）。留空时允许静态分配的地址 = 全部可用主机地址减去自动池 |

- 每网络房间上限 `max_rooms_per_network`（默认/硬上限 4）→ 超出 `VLAN_ROOM_LIMIT`。
- 界面会本地预检格式并显示后端返回的原始错误；**最终权限、校验与隔离以服务端为准**。
- 新建房间没有任何租约；创建成功后同网络所有在线成员（含访客）都会收到新快照。

示例（占位）：房间「樱花联机」子网 `10.42.0.0/24`、自动池 `10.42.0.10`–`10.42.0.99`、静态范围 `10.42.0.100`–`10.42.0.200`。

### 4.2 编辑房间（房主/管理员）

- 房间的 `room_id`、`created_at` 不变；名称/子网/自动池/静态范围按新表单**全量替换**。
- 保存后服务端会逐条校正现有租约：**自动**租约的 IP 必须仍在新的自动池；**静态**租约的 IP 必须仍落在新配置允许的静态集合内。不合法的租约会被**删除**（对应在线成员随即失去房间/覆盖层并被停用转发）；合法租约保留原 IP 与模式/时间戳。
- 若新配置本身校验失败（含与其他房间冲突），服务端不修改任何状态，原房间与租约保持不变。
- 要保留成员地址，请让新自动池仍覆盖其自动 IP、新静态范围仍覆盖其静态 IP。修改子网或池前先与成员沟通。

### 4.3 删除房间（房主/管理员）

- 二次确认，**不可撤销**：删除房间及其中**全部租约**；在线成员随即失去该房间租约并停用覆盖层，转发停止。房间名称/子网释放后可重新创建。
- 删除网络（房主显式永久删除）：清除该网络全部房间与租约，成员连接被关闭为终态 `NETWORK_DELETED`。

### 4.4 与其他管理操作的关系

- **角色调整**：管理员↔玩家变更不影响已有租约；把成员**降级为访客**会立即删除其租约并广播，此后不能加入/变更租约（`FORBIDDEN`）；重新提升为玩家/管理员后可重新加入（通常重新获得最小空闲自动 IP，不保证原 IP）。
- **移出（踢出）成员**：删除其全部租约、断开连接并永久拉黑；其他成员看到更新，房间保留。
- **房主离线**：房主租约保留但不转发；在线成员之间转发继续；房主重连后恢复。
- **服务端重启**：房间与租约从 `state_file` 恢复（全部离线保留），客户端重连后自动取回并恢复转发。

## 5. 加入、变更租约与离开（房主/管理员/玩家）

### 5.1 加入房间

1. 在扩展页「虚拟局域网」区确认当前网络支持 VLAN、本机 helper 已启用（已启用偏好且服务/helper 正常）。若扩展未启用，先按 §2.3 启用。
2. 在房间列表点击「加入」，选择**自动分配**或**静态 IP**：
   - **自动**：服务端从该房间自动池中分配**最小空闲 IPv4**（跳过本房间全部现有租约，含离线保留）。同一房间重复以自动方式加入是幂等的（返回原 IP，不刷新分配时间）。
   - **静态**：填写规范 IPv4 地址（点分十进制，不带 CIDR/空格/前导零）。该地址必须在该房间的静态允许集合内（→ `VLAN_IP_NOT_ALLOWED`），且未被本房间其他参与者占用（→ `VLAN_IP_CONFLICT`）；自己当前占用的地址不会与自己冲突。
3. 加入成功后，你的租约显示在「本机租约」与成员租约表中；扩展页「服务与虚拟网卡」会显示适配器 `GameLink VLAN · IP/前缀`、子网/MTU 等。客户端核心用服务端权威租约下发 helper，失败会给出原始错误。

约束与错误：

- **访客不能加入或持有租约**（按钮不显示；绕过界面也会被服务端 `FORBIDDEN` 拒绝）。访客只能只读查看房间与租约表。
- **全局单房间**：若你已在其他房间（含其他网络）持有租约，再加入会得到 `VLAN_ALREADY_JOINED` 且不影响现有租约；请先离开原房间。已在本房间但以不同模式/不同 IP 重复「加入」也会得到 `VLAN_ALREADY_JOINED`——改用「变更租约」。
- `VLAN_ROOM_NOT_FOUND`（房间已删除）、`VLAN_LEASE_LIMIT`（该房间租约总数达上限，默认 64，含离线保留）、`VLAN_POOL_EXHAUSTED`（自动池已满）按提示处理或请房主/管理员回收地址。
- 尚未启用的成员也可以先加入房间取得租约；启用扩展后自动下发到 helper。离线成员上线后自动恢复原租约与转发。

### 5.2 变更自己的租约

在本机租约卡点击变更：

- **切到自动**：若已是自动则幂等不变；若是静态 → 服务端从自动池选最小空闲 IP，原地更新租约（`assigned_at` 不变，`updated_at` 更新，释放原静态地址）。
- **切到静态**：填写允许范围内的空闲 IPv4；校验同静态加入。可把自己的租约改成新的静态 IP，原地址释放。
- 自动池满时切自动 → `VLAN_POOL_EXHAUSTED`；当前没有租约（如已被降级/踢出/房间被删）→ `VLAN_NOT_JOINED`。
- 变更成功后新的 IP/子网/前缀/MTU 会通过 `update_lease` 下发给 helper 并重建规则；旧地址上的在途包可能丢失，应用需重新连接。

### 5.3 离开房间

点击「离开」：立即删除你**在该房间**的租约（若你在其他房间的租约不受影响——但全局单房间下同一时刻你只可能有一个）；服务端广播新快照，客户端停止覆盖层并通知 helper `disable`。若原本就没有租约，离开是幂等的无操作。离开后原 IP 可被他人重新分配（自动池取最小空闲或静态请求）。

### 5.4 角色可见性速查

| 操作 | 房主 | 管理员 | 玩家 | 访客 |
|---|---|---|---|---|
| 查看房间与租约 | ✔ | ✔ | ✔ | ✔（只读） |
| 新建/编辑/删除房间 | ✔ | ✔ | ✘ `FORBIDDEN` | ✘ `FORBIDDEN` |
| 加入房间 / 自动或静态租约 / 变更自己的租约 | ✔ | ✔ | ✔ | ✘ `FORBIDDEN` |
| 离开房间 | ✔ | ✔ | ✔ | ✔（幂等 no-op） |

界面按角色隐藏无权限按钮只是体验；实际权限由客户端预检与服务端实时强制。

## 6. 网络行为、故障排查与清理

### 6.1 Wintun 适配器、IPv4 与防火墙

- 启用并持有租约时，helper 创建/打开 Wintun L3 TUN 适配器 `GameLink VLAN`，设置静态 IPv4 地址/房间掩码、MTU（取服务端通告值，默认 **1400**，范围 576..1400）、接口跃点 **4270**（高跃点，避免干扰正常上网路由），并显式 **`gateway=none`**；**不配置 DHCP、DNS 或默认路由**；禁用并复核适配器 IPv6 绑定（禁用 `ms_tcpip6` 绑定）以防泄漏。
- helper 把该适配器的网络位置设为**专用（Private）**（最多 6 次、间隔 500ms 重试），并仅针对 `GameLink VLAN`、`Private`、房间子网 `-RemoteAddress <房间CIDR>` 添加入站 Allow 规则：`GameLink-VLAN-TCP-In`、`GameLink-VLAN-UDP-In`；默认另加 `GameLink-VLAN-mDNS-In`（UDP 5353）与 `GameLink-VLAN-SSDP-In`（UDP 1900），共 4 条。关闭发现规则（`discovery_firewall=false`）时只建前 2 条。不存在公网/域配置文件规则或无范围规则。
- 停用、断开、卸载、服务启动清理时只删除 `GameLink-VLAN-*` 前缀的本扩展规则；不触碰其他防火墙规则。
- 启用过程中任一步失败会回滚为不转发错误态并上报原始错误：适配器打开失败 `ADAPTER_ERROR`；IPv4/MTU/跃点配置失败清地址关 TUN → `ADAPTER_ERROR`；防火墙/网络位置失败删规则/清地址/关 TUN → `FIREWALL_ERROR`。

### 6.2 休眠/唤醒、断线与自动恢复

- helper 订阅电源恢复事件、检测 Wintun 读错误并做健康检查（适配器存在、租约 IP 存在、网络位置仍为 Private）。失败/唤醒后异步重建 TUN、IPv4 与规则；成功上报 `state=enabled`，失败进入 `error` 并上报最近错误，可再次启用恢复。
- 桌面在客户端重连/租约恢复/角色变化后重新对齐：同房间仅 IP/租约变化用 `update_lease`，网络/房间变化或首次启用 `enable`，无租约/离开/断线/降级/删房用 `disable`。管道意外断开时桌面自动重连并重发配置；自动重连不额外弹 UAC。
- 客户端断线/离线时租约保留（不转发）；恢复后取回原租约。服务端重启后客户端自动重连并重新同步 VLAN 状态。

### 6.3 故障排查

| 现象 | 可能原因与处理 |
|---|---|
| 扩展页显示「需要升级服务端」/ 启用按钮禁用 | 当前所有已连接网络的服务端都不支持 VLAN（多为旧服务端）。把中继服务端升级到 `0.2.6`（或 ≥ `0.2.5`）并确认 `gamelink-server version` 输出 `0.2.6`，重启客户端连接后再启用。若部分网络支持，界面以能力通告为准 |
| 点「启用」弹 UAC，取消后仍显示停用 | 正常：用户取消 UAC 视为失败并恢复停用偏好，不谎报成功。重新点击启用并在 UAC 选择「是」 |
| 启用时报 `ADAPTER_ERROR` / `FIREWALL_ERROR` | 真实驱动/服务/防火墙层失败，错误原文在 helper 最近错误/扩展日志。确认以管理员同意 UAC、未被安全软件拦截、系统有 Wintun 所需权限；若反复失败可按 §6.4 卸载后重装。**真实 Wintun/防火墙生效尚未自动化实测**，请保留日志与人工清单证据 |
| 已启用但适配器未配置 IP/无收发 | 启用了偏好但当前没有活动租约（未加入房间/已离开/被降级/离线/房间被删）。确认本机租约卡与房间成员表；加入或等重连恢复后自动 `enable` |
| 加入时提示 `VLAN_ALREADY_JOINED` | 你已在其他房间持有租约（全局单房间），或在本房间用不同模式/IP 重复「加入」。先离开原房间，或改用「变更租约」 |
| `VLAN_IP_CONFLICT` / `VLAN_IP_NOT_ALLOWED` / `VLAN_INVALID_RANGE` | 静态 IP 被占/不在允许静态集合；或房间自动池/静态范围填写非法。换空闲且允许的地址，或请房主/管理员调整房间。注意允许集合可能因房间编辑而变化 |
| `VLAN_POOL_EXHAUSTED` / `VLAN_LEASE_LIMIT` | 自动池已无空闲地址 / 房间租约数达 64（含离线保留）。请房主/管理员踢出不需要的成员、编辑/删除房间释放租约，或改用其他房间 |
| 加入/变更/建房间提示 `FORBIDDEN` | 当前角色无权限（访客不能加入/持有租约；玩家不能建改删房间），或刚被调整角色。界面可能尚未刷新，以服务端当前角色为准 |
| 加不了房间、房间突然消失或本机 IP 变了 | 房间被房主/管理员删除或编辑后你的租约不再合法（自动 IP 不在新自动池/静态 IP 不在新静态允许集合）→ 租约被清理、覆盖层停用；重新加入或改选合法静态 IP |
| 加入后收不到其他成员的广播/发现（mDNS/SSDP/游戏局域网列表） | 覆盖层只转发同房间广播/组播；确认双方都在线且持有**同一房间**租约、双方真实 Windows 防火墙/Private 网络位置已生效（NOT RUN，需人工验证）；组播/大包走 QUIC DATAGRAM，丢包/限速时可能丢失；部分应用只接受特定网卡/接口，需要在应用内选择 `GameLink VLAN` 对应地址或关闭其他网卡干扰 |
| 单播能通但访问互联网/房间外地址不通 | 设计如此：虚拟局域网**没有出口网关/默认路由/NAT/DNS/ICMP 代答**，子网外单播一律丢弃。上网用正常网卡；DNS 不由本扩展提供 |
| 数据能发但收不到/大包失败/偶发丢包 | 覆盖层不可靠、不重传；默认 MTU 1400、单 IPv4 包 ≤1500、单数据报 ≤1200（最多 4 片），丢一片整包丢弃；服务端默认入向限速每连接 1000 包/s、4 MiB/s，每房间 5000 包/s、32 MiB/s，超限静默丢弃。减小应用包大小/降低广播频率；查看扩展页丢包计数 |
| 扩展日志/错误含 `INVALID_CONFIG`、`NOT_ENABLED`、`BAD_REQUEST`、`UNSUPPORTED_OP`、`INTERNAL` | helper 拒绝了请求；原文保留在日志。`NOT_ENABLED` 多为配置/租约下发时序问题，通常重连或重新启用后消失；持续出现请保留原始日志 |
| 更新按钮置灰/不可用 | 扩展已启用/运行或 helper 会话仍占用时不允许更新；先在扩展页停用，再点更新；也只在清单版本高于本机时可更新（不降级） |
| 卸载报错并提示未完成项 | 多为 UAC 被取消或 helper `uninstall` 部分失败；客户端会保留用户文件与安装状态供重试。重新卸载；若仍失败，见 §6.4 手工诊断并保留原始错误文本 |

### 6.4 手工诊断与清理（仅排障/卸载失败时）

- **只读收集证据**（不改系统、不安装/启停服务，可重复）：`pwsh -NoProfile -File extensions/virtual-lan/scripts/manual-verify.ps1`（可选 `-ReportPath` 输出到指定文件，路径请放在仓库外/受控位置）。它只读 `Get-Service`、`Get-NetAdapter`、`Get-NetIPAddress`、`Get-NetRoute`、`Get-NetConnectionProfile`、`Get-NetFirewall*` 收集证据。
- **查看 helper 状态**（只读）：在受保护安装目录运行 `gamelink-vlan-helper.exe status`、`version`、`help`；不要从下载目录或未知来源运行 helper。
- **标准卸载顺序**：优先用扩展页「卸载」（不可逆确认）。若界面不可用而需手工清理，请仅处理本扩展的受管对象：停止并删除服务 `GameLinkVlanHelper`、删除适配器 `GameLink VLAN`、删除 `GameLink-VLAN-*` 规则、删除 `%ProgramFiles%\GameLink\Extensions\virtual-lan\`、`%APPDATA%\GameLink\extensions\virtual-lan\`、`extensions-state.json` 中本扩展状态与 `HKLM\SOFTWARE\GameLink\VlanHelper`。helper 提供提权子命令 `uninstall`（幂等、只删本扩展受管目录与登记）与内部/人工用 `cleanup`（清理孤儿规则/适配器）。**不要删除无关用户文件或其他软件的服务/规则。**
- **回退桌面/服务端版本前**：若服务端状态含 VLAN 数据，先备份并接受旧版可能丢弃 VLAN 房间/租约（见 [`release-v0.2.6.md`](release-v0.2.6.md) §1.3）；客户端回退旧版 exe 前可先停用/卸载扩展服务，避免旧桌面不管理该服务。**v0.2.6 不重发扩展、不重签清单**：若官方 Release `ext-vlan-v1.0.0` 仍可访问，已安装扩展无需重装/更新。

### 6.5 安全与隐私要点

- 扩展清单/包只来自官方信任根（内嵌 Ed25519 公钥 + 签名覆盖的 SHA-256）；安装只写文件，不解压后自动执行包内程序。UAC 只用于调用**已验签并已安装到受保护目录**的 helper 的 `install`/`uninstall`。
- `GameLinkVlanHelper` 服务以 `LocalSystem` 运行但只监听本地受保护命名管道；管道 DACL 仅允许 `SYSTEM`、`Administrators` 与安装时登记的当前用户 SID；不信任客户端自报身份。服务上下文中的真实 ACL 隔离尚待人工验证（M2）。
- helper/桌面日志与错误事件不记录 IPv4 载荷、密钥或凭据；只含状态、错误码、计数。扩展日志保留原始错误消息用于定位。
- 中继服务端可见 VLAN IPv4 明文中继内容（沿用现有信任模型，无端到端加密）；房间内流量也会经过中继。只在信任的自建/可信服务端上使用。覆盖层不提供匿名性。
- 设备指纹/建房密钥/邀请码的既有边界不变（见 [`security.md`](security.md)）。

## 7. 真实 Windows 人工验证清单（摘要）与已知限制

自动化测试使用 fake 执行器/内存管道/进程内多实例，**不等于**真实驱动/系统行为。以下项目初始均为 **NOT RUN**，请按 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md) 在两台真实 Windows 机器上逐项执行，记录 `PASS / FAIL / NOT RUN / BLOCKED`、命令输出、截图/日志（脱敏）与原始错误，不预填结论：

| 编号 | 人工验证项 | 关注点 |
|---|---|---|
| M1 | 扩展包与验签安装（来源：官方 GitHub Release） | 真实在线清单/资产可用、验签与 SHA-256/大小一致、UAC 安装到受保护目录、服务登记 `GameLinkVlanHelper` 自动启动 |
| M2 | 命名管道 ACL 与握手 | 登记用户可连接；其他标准用户被拒；服务上下文 DACL 与握手/断开清理 |
| M3 | Wintun 适配器 / IPv4 配置 / 无出口 | 驱动加载、`GameLink VLAN` 出现、IP/掩码/MTU 1400/跃点 4270、`gateway=none`、无 DNS/DHCP/IPv6、访问互联网不走覆盖层 |
| M4 | Windows 防火墙 / 网络位置 / 规则清理 | 网络位置 Private、4 条 `GameLink-VLAN-*` 规则仅 Private+适配器+房间子网、停用/断开/卸载后规则清理、失败回滚与 `FIREWALL_ERROR` |
| M5 | 双机 IPv4 单播 / 子网广播 / 受限广播 / 组播（mDNS/SSDP） | 同房间互通；跨房间/跨网络/访客不泄漏；广播/组播扇出不含发送者；实际游戏局域网发现（能工作的如实记录，不能工作的记录应用/网络原因）；无出口丢弃 |
| M6 | 休眠/唤醒与网络变化恢复 | 唤醒后适配器/IP/规则恢复、状态事件、桌面重新对齐租约；失败进入可重试错误态 |
| M7 | 桌面崩溃/断开自动清理、重连恢复、服务重启 | 管道断开立即停用转发并清理；重连重新 `enable`；服务重启自动恢复；不做额外 UAC |
| M8 | 更新、回滚与卸载 | 新版本 UAC 更新服务并清旧目录；UAC 取消失败保留旧版并恢复旧服务；卸载清服务/规则/适配器/受保护目录/用户目录，部分失败如实报告 |

**已知限制（摘要，完整见 §6.3、[`virtual-lan.md`](virtual-lan.md) §13 与 [`security.md`](security.md)）：**

- 覆盖层是**仅 IPv4 的房间内私网 L3 覆盖**：无 IPv6、无 ARP/L2 桥接、无 DHCP/DNS、无默认网关/出口、无 NAT/ICMP 代答；不用于访问互联网或房主/成员局域网里的其他设备。
- 仅 Windows 桌面扩展；仅官方 `virtual-lan 1.0.0`；扩展/helper/exe 未做 Authenticode 代码签名（`wintun.dll` 为官方 Wintun 0.14.1 签名 `WireGuard LLC`）；exe 首次运行可能触发 SmartScreen。
- 依赖 GitHub 在线清单与官方 Release 资产；真实在线发布/下载已由 captain 在 GitHub Actions 与 Release 上实测通过；若网络或服务不可用只报错，不回退其他来源。
- 房间/租约上限与限速见 [`virtual-lan.md`](virtual-lan.md) §10.6；离线租约不过期、占容量；全局单房间；访客不可加入。
- 数据面不可靠（QUIC DATAGRAM）；真实双机发现/防火墙/休眠效果取决于实际系统环境，**必须在真实环境验证后才可作为已通过结论**。
- 既有 LN-R023-02 低风险边界与其它 v0.2.x 限制仍适用：`external_port` 避开临时端口范围；详见 [`faq.md`](faq.md) G4 与 [`release-v0.2.6.md`](release-v0.2.6.md) §5.1/§5.2。

## 8. 相关文档

- 技术与发布契约：[extensions.md](extensions.md) · [virtual-lan.md](virtual-lan.md) · [client-v2-api.md](client-v2-api.md) §20 · [protocol.md](protocol.md)（VLAN 章节）
- 扩展源码与人工验证：[extensions/virtual-lan/README.md](../extensions/virtual-lan/README.md) · [MANUAL_VERIFICATION.md](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md) · [extensions/README.md](../extensions/README.md)（官方清单/签名发布）
- 版本与验证：[release-v0.2.6.md](release-v0.2.6.md) · [release.md](release.md)（v0.2.6 候选清单） · [server-retest-v0.2.6.md](server-retest-v0.2.6.md) · [tests/QA-REPORT.md](../tests/QA-REPORT.md) §14（v0.2.5 报告归档 [QA-REPORT-v0.2.5.md](../tests/QA-REPORT-v0.2.5.md)） · [desktop/README.md](../desktop/README.md)；历史 [release-v0.2.5.md](release-v0.2.5.md)（顶部 v0.2.6 注记）
- 安全与排障：[security.md](security.md) · [faq.md](faq.md) · [architecture.md](architecture.md) · [development.md](development.md)
