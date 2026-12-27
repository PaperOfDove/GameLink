# Game Link（鸽链）架构说明

> 本文面向想了解「它是怎么工作的」的用户、部署者与贡献者，说明 **v0.2.6**（协议 `gamelink/2`；**稳定性与测试可靠性补丁**：CI 桌面集成测试临时路径 CI-01、client 测试端口分配器 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面就绪顺序 LN-R025-03、CLI VLAN 文档更正 LN-R025-04、完整交付资产与 Docker 复测建议 LN-R025-05/06；服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`、官方扩展 `virtual-lan 1.0.0` 保持不变）各组件的职责、数据如何流动、信任边界在哪里。
> **v0.2.6 变化概要**：协议版本仍为 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`），`GLI2`、v2 配置/状态（含可选 `vlan`）、`GLFILE2`/`GLDPAPI2`、既有角色/权限/邀请/隧道/锁/配额/端口映射与 VLAN 语义、部署端口（Docker `8443/udp`、systemd `443/udp`）均未改变；未新增外部依赖/公开 API/协议消息/错误码取值；官方扩展 `virtual-lan 1.0.0`、清单、zip、签名与独立 Release `ext-vlan-v1.0.0` 未改、不重发。变化集中在：① 服务端权威失败响应（`MEMBER_JOIN`/`MEMBER_RESUME`/`HOST_AUTH`/`HELLO` 等）写出后保持连接等对端确认或 `DefaultFailCloseGrace=1s` 有界宽限，期间 QUIC 重传失败帧，关闭 reason 追加 `; code=<API错误码>` 作兜底（关闭码/消息/帧内错误码不变；事件关闭仍 `DefaultFlushDelay=75ms` 且无后缀）；客户端 `client/failframe.go` 仅在无 `*protocol.APIError` 帧时解析最后一个 `; code=` 并按同一 API 错误码分类（有帧优先、旧服务端/非法后缀旧回退）；② 客户端 VLAN 数据面由 `armVLANDataPlane` 在同一 `m.mu` 临界区内发布 `Active` 并武装 relay 收发，消除“Active 已可见而 relay 未就绪”的首包丢弃窗口；③ 测试可靠性：`desktop/integration_v2_test.go` 构建临时路径全部绝对化（CI-01）、`client/testports_test.go` 端口分配器（LN-R025-01）、共享 QA/client 夹具恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`、重启后等待连接代次并对正向送达按 UDP 语义重试（8s 上限不变）。v0.2.5 引入的官方扩展框架、Windows 虚拟局域网与可选 VLAN 架构仍适用（详见 §14；线级契约以 [`extensions.md`](extensions.md) 与 [`virtual-lan.md`](virtual-lan.md) 为准）。**继承与验证边界**：LN-R022-01（v0.2.3）、LN-R023-01/LN-R023-02（v0.2.4）、LN-R024-01（v0.2.5 测试同步）与 v0.2.5 功能面继续保留；v0.2.6 本机/WSL2 证据见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（独立 QA PASS：Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围）。**v0.2.5 外部复测**为 A1/A2/A4/A5/C 系统级 PASS、A3.1 8 轮中 5 PASS/3 FAIL（LN-R025-01/02/03，已在 v0.2.6 修复）、B Docker 因测试机出口受限 BLOCKED、D/W NOT RUN，LN-R024-01/LN-R023-01 因 A3.1 未全绿未正式关闭；**v0.2.6 的 GitHub Actions 全部 job 与 Release（待 captain 发布阶段实跑回填）、外部独立 Linux 完整多轮 `-race`、Docker/systemd 0.2.6 实机、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 均 NOT RUN/待完成**（见 [`release.md`](release.md) §5 与 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)）；v0.2.5 及更早说明归档于 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release-v0.2.4.md`](release-v0.2.4.md) 等。已知非阻断 backlog：`ImportInvite` 既有身份恢复分支在 `StopNetwork` 后用同一有效邀请码重复导入可能超时（非 v0.2.6 回归、未修复；恢复已有身份请用 `network start`/重连），见 [`release-v0.2.6.md`](release-v0.2.6.md) §5.1。
> 线级细节（帧格式、字段、错误码、状态机、权限辅助）以 [`protocol.md`](protocol.md) 为唯一权威；本文与协议冲突时以协议为准。客户端 API 见 [`client-v2-api.md`](client-v2-api.md)，实现要点速查见 [`protocol-v2-notes.md`](protocol-v2-notes.md)。

## 1. 设计目标

Game Link 想解决的是一个很小的场景：**几个朋友想联机玩一款只认局域网/本机地址的游戏，但房主没有公网 IP（或在 NAT 后面），也不想把自家电脑的端口直接暴露到公网。**

v0.2.0 引入、v0.2.1/v0.2.2/v0.2.3/v0.2.4 沿用、v0.2.5 继续沿用的治理能力是「小圈子也要有基本治理」：网络不再随房主断开而消失，成员分四级角色、每人有自己的可撤销邀请码、被移出设备按指纹拉黑、成员也能分享自己的游戏端口（多所有者隧道），并限制玩家可声明的隧道数量；v0.2.5 在此基础上新增可选的官方扩展与房间内 IPv4 虚拟局域网。

| 目标 | 做法 | 代价 |
|---|---|---|
| 房主零入站暴露 | 房主只主动向外连中继；游戏服务继续只监听 `127.0.0.1` | 需要一台有公网 UDP 端口的小服务器 |
| 成员零配置 | 导入邀请码后，客户端在本机 `127.77.x.y` 回环地址上监听，游戏把 `127.77.x.y:端口` 当成本机地址连接 | 成员也必须运行 Game Link 客户端 |
| 只开放明确声明的隧道 | 隧道由所有者声明（协议、本地端口、对外端口）；协议中没有任意目标地址字段 | 访客不能自行转发任意端口；成员只能访问网络内已声明的在线隧道 |
| 持久化网络 | 状态落盘 `state_file` v2；房主离线只置离线，只有显式 `NETWORK_DELETE` 才删除 | 需要可写数据卷；纯内存模式（`--no-state`）重启丢全部状态 |
| 分权治理 | 房主/管理员/玩家/访客四级角色；服务端强制权限、每成员独立邀请、玩家最多 2 条隧道、管理员/房主锁、指纹级永久拉黑 | 不是匿名网络；角色与指纹是治理边界，不是身份认证 |
| 小圈子自建 | 单二进制服务端、单 UDP 端口、自签证书 + 指纹固定、邀请码即凭证 | 不是面向公网大群体的多租户服务 |
| 可信中继 | 服务端只在已认证的 QUIC 连接之间转发字节/数据报 | **服务端可见明文，不是端到端加密**（见 [security.md](security.md)） |

它不是 VPN、不是组网 overlay、不是 CDN 或通用反向代理，也不提供匿名或抗审查能力。

## 2. 组件

| 组件 | 位置 | 语言 / 形态 | 职责 |
|---|---|---|---|
| 中继服务端 `gamelink-server` | `server/`、`cmd/gamelink-server/` | Go 单二进制，Docker / systemd 部署，版本 `0.2.6` | 监听单个 UDP 端口（QUIC，ALPN `gamelink/2`）；认证房主与成员；管理持久化网络、角色、邀请记录（仅密钥哈希）、设备指纹绑定/拉黑、多所有者隧道与锁/配额/访客保留标记；按 `(network_id, service_id)` 在任意所有者的连接与成员连接之间中继 TCP 流与 UDP 数据报；状态变更落盘 v2 并广播事件；限速与资源上限。**v0.2.5**：可选 VLAN 能力通告（HELLO/`CAPABILITY_QUERY`）、VLAN 房间/租约控制面与权限、`state_file` 可选 `vlan` 持久化、VLAN 数据报（kind=2）校验/重组/IPv4 分类/房间内转发/隔离/入向限速。**v0.2.6**：权威失败响应等对端确认或 `DefaultFailCloseGrace=1s` 有界宽限并重传，reason 追加 `; code=<API错误码>` 兜底（不改关闭码/消息/帧内错误码）；事件关闭仍 `DefaultFlushDelay=75ms` 无后缀 |
| 客户端核心 `client` | `client/`、`cmd/gamelink-client/` | Go 库 + 测试 CLI（`2.0.6`） | 配置与 DPAPI 密钥存储、证书指纹固定、房主/成员会话、设备指纹采集与哈希、昵称/设备名、每成员邀请码、自建隧道登记与本机 `127.0.0.1` 拨号/监听、多所有者回环映射、断线重连、托盘批量开关语义与真实退出；自 v0.2.3 起所有者侧在首个网络视图登记前短暂等待提前到达的中继数据报/入站 TCP 流（LN-R022-01）；**v0.2.5** 新增能力查询/旧服务端回退、VLAN 状态与房间/租约 API、QUIC DATAGRAM 覆盖层分片发送/重组/回调（`client-v2-api.md` §20）；CLI 与 GUI 共用同一 `Manager`；**v0.2.6**：新增 `client/failframe.go`（无失败帧时 `; code=` 兜底分类）、`armVLANDataPlane` 原子发布 `Active`+武装 relay（`setVLANLease` 返回生效）；`client/testports_test.go` 测试端口分配器（仅测试）。公开 API 不变 |
| Windows 图形客户端 | `desktop/` | 单 exe（Wails v2 外壳，内嵌 React 前端；`0.2.6`） | 暗色中文界面；昵称/设备名双层显示；角色/成员/邀请/隧道管理；原生通知区托盘；关闭主窗口偏好；调用客户端核心。**v0.2.5** 新增「扩展」页：官方清单在线验签/刷新、安装/更新/启用/停用/卸载（UAC/回滚/进度/取消/原样日志）、扩展状态与 helper 状态、虚拟局域网房间/租约 UI 与 helper 编排；静态文案精简（日志/错误/诊断原样）。**v0.2.6**：版本/文案升 `0.2.6`、重建单 exe、`integration_v2_test.go` 构建临时路径全部绝对化（CI-01）；扩展/VLAN 逻辑与扩展 `1.0.0` 不变 |
| 共享协议包 | `pkg/protocol`、`pkg/invite`、`pkg/config`、`pkg/transport`、`pkg/zbase32`、`pkg/extmanifest` | 纯 Go 库 | 帧与消息、ID、角色权限辅助、昵称宽度、密钥与签名（`gamelink/v2/*` 域分离）、指纹哈希、限额；`GLI2` 邀请码；v2 配置与 `ServerState` 模型/原子读写；证书/指纹固定/QUIC 参数。**v0.2.5**：`pkg/protocol/vlan*.go`（能力/消息/数据报/IPv4 校验/IPC）、`pkg/config` 可选 `PersistedVLAN`、`pkg/extmanifest`（Ed25519 清单验签/规范 JSON/包校验/生产公钥常量）；**v0.2.6 未改 `pkg/`** |
| Windows helper/服务（扩展） | `extensions/virtual-lan/`、`extensions/manifest.json`、`.github/workflows/extension-release.yml` | 独立扩展包（`gamelink-vlan-helper.exe` + 官方 `wintun.dll`），不随主 exe 打包；`GameLinkVlanHelper` 服务 `LocalSystem` 自动启动 | Wintun L3 TUN 适配器 `GameLink VLAN`（IPv4/MTU/跃点、`gateway=none`、禁 IPv6 绑定、不配 DHCP/DNS）；受保护命名管道 IPC；静态 IPv4 配置、Private 网络位置与 `GameLink-VLAN-*` 防火墙规则；有界数据面队列与校验/回滚；UAC 安装/更新/回滚/卸载、休眠恢复与孤儿清理；官方清单签名/打包脚本 |
| 客户端扩展管理与编排（桌面后端） | `desktop/ext_manager.go`、`vlan_orchestrator.go`、`vlan_ipc.go`、`vlan_runtime_windows.go`、`live_extensions.go`、`app_extensions.go` | Go（Wails 后端，Windows 运行时；非 Windows stub） | 固定官方 URL 在线拉取已签清单并 `VerifyOfficial`；从唯一官方 `download_url` 下载并按签名 `size`/`sha256` + zip 白名单 + `extension.json` 校验后安全解压、暂存→原子切换；按需 UAC 调起受管 helper `install --user-sid`/`uninstall`；按权威租约状态向 helper `enable`/`update_lease`/`disable`；双向转发完整 IPv4 包；原始日志/错误保留；退出时 `disable` 并关闭 IPC，不卸载服务 |

普通用户只需要图形客户端；房主或组织者需要额外部署一个服务端。服务端与客户端都是同一仓库的 Go 代码，协议版本 `2`，ALPN `gamelink/2`。v0.1.x（`gamelink/1`）与 v0.2.x（当前 v0.2.6）不能互通。

## 3. 拓扑与数据流

```text
┌──────────── 房主电脑 ────────────┐          ┌──────────────── 中继服务端（公网）────────────────┐
│ 游戏服务（仅监听 127.0.0.1:port）  │          │ 单个 UDP 端口（原生 443 / Docker 8443）            │
│               ▲                  │          │ QUIC + TLS 1.3 + DATAGRAM（ALPN gamelink/2）       │
│               │ 127.0.0.1:port    │          │ 持久化网络：host、members、tunnels、invites、ban    │
│     ┌─────────┴─────────┐        │ 一条QUIC │                                                   │
│     │ 房主客户端（exe）   │◀═══════╪═════════╪═▶ 房主会话（role=1，凭建房密钥）                    │
│     └───────────────────┘        │          │        ▲ 按 (network_id, service_id) 路由到所有者   │
└──────────────────────────────────┘          │        │                                          │
┌──────── 成员电脑 A（管理员/玩家）─┐          │  ┌─────┴────────────┐      ┌────────────────────┐  │
│ 游戏服务 ◀── 127.0.0.1:localA     │          │  │ 成员 A 会话       │      │ 成员 B 会话         │  │
│ 成员A客户端：自有隧道=所有者/请求者 │◀═════════╪══│ 自有隧道 A 的所有者│◀────▶│ 自有隧道 B 的所有者 │  │
└──────────────────────────────────┘ 一条QUIC │  └──────────────────┘      └────────────────────┘  │
┌──────── 成员电脑 B（玩家/访客）───┐          │          ▲ 请求者映射：只访问非自有且 online 的隧道  │
│ 游戏 ─▶ 127.77.x.y:external_port  │◀═════════╪══════════╝                                          │
│ 成员B客户端（映射他人在线隧道）     │ 一条QUIC │                                                   │
└──────────────────────────────────┘          └───────────────────────────────────────────────────┘
```

要点：

- **每条客户端连接只有一条 QUIC 连接**；房主对同一服务器的多个网络共用一条连接，每个成员网络各一条连接。控制流（双向流 #0）、TCP 中继流与 UDP 数据报复用其上。
- **所有角色都可以是隧道所有者，也都可以是请求者**：房主、管理员、玩家自建的隧道登记在各自身份下；任何已绑定该网络的会话（含访客）都可请求**非自有且在线**的隧道。请求者路径与所有者路径在同一连接上按快照和 `(network_id, service_id)` 分流。
- **服务端只做配对与逐跳改写**：从不主动连接任何玩家网络或游戏端口；TCP 在请求者流与所有者流之间桥接；UDP 在请求者 flow 与所有者连接内 `route_id` 之间转发，不重组负载。
- **控制面与数据面分离**：控制流上只走 JSON 控制帧；中继数据走额外双向流（TCP）或 QUIC DATAGRAM（UDP），服务端不解析游戏负载。
- **每台服务端只有一个房主主体**（由配置中的 `host_public_key` 决定）；角色 2/3/4 是同一网络内成员的身份，不是额外的房主账号。

## 4. 建立连接与身份认证

### 4.1 传输与指纹固定

- 传输层为 QUIC，仅 TLS 1.3，ALPN 固定 `gamelink/2`；必须启用 QUIC DATAGRAM；禁用单向流；数据报头版本为 2。
- 服务端证书由 `gamelink-server init` 生成，是**自签名的 Ed25519 证书**，默认有效期 10 年。不需要域名、不需要公网 CA、不需要 ACME。
- 客户端的唯一信任锚是**证书指纹** `SHA-256(叶子证书 DER)`（64 位小写 hex），不使用系统 CA，也不校验证书有效期或主机名：
  - **成员**：指纹来自 `GLI2` 邀请码，首次连接即固定校验。
  - **房主首次连接（TOFU）**：客户端展示探测到的指纹，用户对照服务端 `init` 输出的指纹确认后，才持久化指纹并发送建房密钥；确认前只做握手探测、不发送任何凭据（`ProbeHostFingerprint`）。之后每次拨号都用固定指纹，不匹配即中止并发 `CERT_FINGERPRINT_MISMATCH`。
- 服务器证书指纹变化（重新 `init`）是破坏性事件：旧邀请码与旧固定指纹全部失效，需要新的 `GLI2` 邀请码。不要把它与客户端**设备指纹**混淆——后者用于成员设备绑定/拉黑，两者互不相关。

### 4.2 应用层身份

TLS 只证明「对端持有那张证书」，不证明「对端是谁」。身份全部在应用层完成（全部签名域标签为 `gamelink/v2/*`）：

| 身份 | 认证方式 | 服务端保存什么 |
|---|---|---|
| 房主（role 1） | 建房密钥（256 bit 高熵随机数，`glhost_...`）按 v2 域分离派生 Ed25519 密钥对，对 `SERVER_HELLO.nonce` 签名（`HOST_AUTH`） | 仅保存派生**公钥** `host_public_key`，不保存建房密钥 |
| 成员首次加入（`MEMBER_JOIN`） | `GLI2` 邀请码内的地址、证书指纹、`network_id`、邀请密钥；携带 `fingerprint_hash`、设备公钥、只读 `device_name`、可选昵称；服务端用 `InviteKey.Hash()` 与 active 记录常量时间比较 | 仅保存邀请密钥哈希 `key_hash`、成员设备公钥、**设备指纹哈希**、角色（恒为访客 4）、资料、时间戳 |
| 成员恢复（`MEMBER_RESUME`） | `network_id + member_id + fingerprint_hash`，并用设备种子派生的 Ed25519 私钥对挑战签名 | 设备公钥、指纹哈希、成员记录；被移出时只保留封禁指纹记录 |

`SERVER_HELLO` 的 `nonce` 每连接随机、一次性；握手后超过认证超时（默认推荐 15 秒）未完成认证即断开。`HELLO` 必须携带协议版本 2；`gamelink/1` 客户端在 ALPN 阶段即失败，应用层版本不符返回 `UNSUPPORTED_VERSION` 后关闭。认证失败、限流、重复认证等按协议关闭连接，客户端重新建连（终态错误除外）。

### 4.3 设备指纹（客户端采集，服务端只收哈希）

- **Windows 采集**（`client/fingerprint_windows.go`）：`MachineGuid`（HKLM `SOFTWARE\Microsoft\Cryptography`，64 位视图）+ SMBIOS Type 1 UUID（`GetSystemFirmwareTable('RSMB')`）；这两个分量都不可读时才回退系统盘卷序列号。用 `protocol.HashDeviceFingerprint` 计算 `SHA-256("gamelink/v2/device-fingerprint\n" || Σ len‖part)`，输出 64 位小写 hex。
- 原始分量只存在于采集调用栈的局部变量，**不落盘、不写日志、不上送**；客户端只把哈希上送/缓存/显示（`FingerprintHash()` 仅返回哈希）。服务端成员记录、封禁记录、`state_file` 与客户端 `config.json` 中只有哈希。注意哈希是可关联的稳定标识，不是匿名化。
- 设备指纹的唯一性与生命周期见 §5.4。非 Windows 平台的 `client` 构建使用**仅测试用**的确定性合成回退（平台 + 主机名），不是硬件指纹；生产客户端只支持 Windows。

## 5. 持久化网络模型

v0.2 用**持久化网络（Network）**取代 v1 的「房间（Room）」。一个网络由 128 bit `network_id` 标识；房主可创建多个网络（默认上限 16）。网络内包含：房主资料（`host`）、成员记录、隧道、邀请记录、封禁指纹集合、`revision` 与时间戳。

### 5.1 权威状态与快照

- 服务端内存状态是权威；启用 `state_file` 时，**每次成功状态变更在返回成功响应之前**原子落盘（`config.SaveServerState`，权限 0600，校验不变量）；落盘失败返回 `INTERNAL`，不向客户端宣称成功。
- 客户端只应用更高 `revision` 的**完整快照** `NetworkState`（`EVENT_NETWORK_STATE` 或成功响应 `NetworkData`），重复快照幂等。`revision` 仅在快照可见字段实际变化时递增；邀请记录的变更不进入快照/不递增 `revision`，只发送按接收者过滤的全量 `EVENT_INVITE_STATE`。
- 快照含：`network_id`、`name`、`revision`、`host{role=1, device_name, nickname?, online, last_seen_at, …}`、`members[]`（role 2/3/4、`device_name`、`nickname?`、`online`、`joined_at`、`last_seen_at` 等）、`tunnels[]`（所有者类型/ID、参数、`enabled`、`lock?`、`quota_disabled`、`guest_retained`、`online`）、时间戳。**快照永不含**邀请密钥/哈希、设备指纹哈希、设备公钥或任何私钥。
- 事件：`EVENT_NETWORK_STATE`（快照）、`EVENT_INVITE_STATE`（按可见范围过滤的邀请元数据全量）、`EVENT_HOST_PRESENCE`（仅 `host.online` 实际翻转；接管保持在线不触发）、`EVENT_KICKED`、`EVENT_NETWORK_DELETED`、`EVENT_GOING_AWAY`（停机 `server shutdown` 或会话被接管 `replaced`）。

### 5.2 在线状态、房主离线、接管与删除

- **在线状态由连接决定**：房主在某网络有已认证并 `OPEN` 的会话 → `host.online=true`；成员有在线绑定会话 → 该成员 `online=true`。连接断开只置离线，**不删除网络、成员、邀请或隧道**。
- **房主离线**：网络保留，成员保持在线且 `host.online=false`；房主自有的隧道离线（`OWNER_OFFLINE`），但管理员/玩家自建的隧道继续在线可用。房主重连（`NETWORK_OPEN`）后宿主资料恢复、房主隧道重新上线；成员无需重新加入。房主离线期间成员仍可生成自己的邀请码、加入新访客（新访客看到 `host.online=false`）、创建/管理自己的隧道（以服务端快照为准）。
- **房主接管**：同一网络同时只保留一个在线房主会话。新的 `NETWORK_OPEN` 接管该网络，旧会话在该网络被解绑、其请求者流/路由被回收（旧流以 `OWNER_OFFLINE` 重置）；若旧会话不再持有任何网络，它收到 `EVENT_GOING_AWAY{replaced}` 后连接关闭。同一房主连接管理多个网络时，只有被接管的那一个网络受影响，其余网络照常。真实客户端上，旧会话若没有其他在管网络会进入终态 `REPLACED` 且不自动抢回；建议每个网络只运行一个房主实例（同一份房主数据目录不要并发启动多个进程，也不要在 `run` 运行时用同一数据目录执行其他房主命令）。
- **成员接管**：新连接凭同一成员身份 + 指纹 + 签名恢复在线会顶替旧连接（旧连接收 `EVENT_GOING_AWAY{replaced}`），成员保持在线；同一数据目录同一时间只应有一个客户端进程在运行。
- **显式删除**：只有房主 `NETWORK_DELETE` 才删除网络；服务端删除该网络的全部成员、隧道、邀请记录与封禁指纹集合并持久化，向在线成员发送 `EVENT_NETWORK_DELETED` 并以 `ConnErrNetworkDeleted` 关闭，成员客户端进入终态 `NETWORK_DELETED` 并作废本地身份/密钥/邀请/隧道登记。同一 `network_id` 之后可重新创建为全新网络（`revision=1`、无成员/隧道/邀请/封禁）。没有 `NETWORK_CLOSE`/关闭房间请求；客户端 `StopNetwork`/`RemoveNetwork`/`Close` 与房主退出都只是本地断开或移除档案，**不发送删除**。
- **服务端重启**：优雅停机发送 `EVENT_GOING_AWAY{reason:"server shutdown", reconnect_after_ms}`，落盘后退出。启用 `state_file` 时重启加载网络、宿主/成员资料、角色、隧道参数与锁/配额/保留标记、邀请记录与封禁指纹，全部在线标志归零；房主重连 `NETWORK_OPEN` 并对账本地隧道登记，成员 `MEMBER_RESUME` 恢复；客户端自动退避重连，不需要重新导入邀请码。**纯内存模式（`--no-state`）**重启丢失全部网络/成员/邀请/封禁：房主需重新创建网络并分发新邀请码，成员需重新加入；生产不推荐。
- **房主重连对账**：`HELLO → HOST_AUTH → NETWORK_OPEN` 后，客户端按响应快照对齐自己的本地隧道登记（本地有而服务端没有的用 `TUNNEL_CREATE` 补齐；服务端已有的纳入本地登记；对账失败产生 `EventNotice`）；邀请记录以 `INVITE_LIST`/`EVENT_INVITE_STATE` 为准；自己的邀请密钥明文只在本地加密存储中，且必须匹配服务端仍 active 的 `invite_id`。

### 5.3 角色与权限模型

角色是协议整数：`1` 房主（不在 `members[]` 中，不能授予）、`2` 管理员、`3` 玩家、`4` 访客（`MEMBER_JOIN` 的初始且唯一角色）。权限辅助函数在 `pkg/protocol/roles.go`，服务端在每次请求时按成员记录的**当前角色**强制校验（不缓存），客户端与界面用同一套规则做预检；绕过客户端直接发协议请求同样被拒（独立 QA 用原始协议客户端验证）。

| 动作 | 房主 | 管理员 | 玩家 | 访客 |
|---|---|---|---|---|
| `NETWORK_CREATE/OPEN/DELETE` | ✅ | ❌ | ❌ | ❌ |
| `PROFILE_UPDATE`（自己的昵称/资料） | ✅ | ✅ | ✅ | ✅ |
| `INVITE_CREATE`（自己的邀请码，替换旧码） | ✅ TTL 0/1d/3d/7d | ✅ 同左 | ✅ 仅 600 秒 | ❌ `FORBIDDEN` |
| `INVITE_LIST` / `INVITE_REVOKE` | 全部可见记录 | 自己 + 当前玩家/访客成员创建的记录 | 仅自己创建的记录 | 仅自己的（通常为空） |
| `MEMBER_SET_ROLE` | 任意成员 → 2/3/4 | 仅当前玩家/访客 ↔ 玩家/访客 | ❌ | ❌ |
| `MEMBER_KICK` | 任意成员 | 仅当前玩家/访客 | ❌ | ❌ |
| `TUNNEL_CREATE`（自己的） | ✅ | ✅ | ✅ 自有总数最多 2 | ❌ |
| `TUNNEL_UPDATE` / `TUNNEL_SET_ENABLED`（自己的） | ✅ 非保留 | ✅ 非保留 | ✅ 非保留 | ❌ 保留隧道 `TUNNEL_RETAINED` |
| `TUNNEL_DELETE` | 任意隧道 | 自己的 + 玩家/访客的 | 仅自己的 | 仅自己保留的 |
| `TUNNEL_LOCK` | 管理员/玩家拥有的隧道 → `host` 级（可把 `admin` 锁升级） | 仅玩家拥有的 → `admin` 级 | ❌ | ❌ |
| `TUNNEL_UNLOCK` | 任意级别 | 仅 `admin` 级 | ❌ | ❌ |
| 作为请求者访问非自有且 `online` 的隧道 | ✅ | ✅ | ✅ | ✅ |

补充约束（完整校验顺序见协议 §5）：

- 管理员不能修改/踢出其他管理员或自己，不能把任何人设为管理员或房主，不能锁定管理员/房主/自己的隧道，不能解除或升级 `host` 级锁（`FORBIDDEN`），对他人隧道没有参数编辑与启停入口（`FORBIDDEN`）。
- 房主不能锁定访客保留隧道或自己的隧道；房主可以删除任意隧道（包括访客保留、管理员自有），但不能编辑或启停他人的隧道。
- 只有所有者本人可以 `TUNNEL_UPDATE`/`TUNNEL_SET_ENABLED`；`TUNNEL_UPDATE` 在访客保留时返回 `TUNNEL_RETAINED`；被锁定/配额禁用的非保留隧道仍可改参数或停用（保持离线），启用被拒。
- 成员角色变更（实际变化）立即重算其隧道标记与可路由性并回收不再可路由的流/路由，使其自己的 active 邀请码 `invalid/role_changed`；同角色 no-op 不改状态/不递增 `revision`。`MEMBER_SET_ROLE` 不能设为房主（`BAD_REQUEST`）。
- 成员每次请求都按记录当前角色判定：旧客户端缓存了旧角色不会获得额外权限。

### 5.4 设备指纹绑定、唯一性与永久拉黑

- **加入**：`MEMBER_JOIN` 顺序校验限流 → 字段/昵称 → 网络存在 → **指纹拉黑**（`DEVICE_BANNED`）→ 邀请 active/邀请者当前角色有效/TTL 一致（`INVITE_INVALID`）→ 未过期（`INVITE_EXPIRED`）→ 指纹未绑定同网络其他成员（`FINGERPRINT_IN_USE`，离线成员也算）→ 成员上限（`MEMBER_LIMIT`）→ 创建访客成员并绑定该 `fingerprint_hash`。
- **恢复**：`MEMBER_RESUME` 校验限流 → 字段 → 网络存在 → 指纹拉黑（`DEVICE_BANNED`）→ 成员存在（`MEMBER_NOT_FOUND`）→ 指纹与绑定值一致（`FINGERPRINT_MISMATCH`）→ 设备私钥签名（`UNAUTHORIZED`）→ 绑定为在线会话。
- **同指纹唯一**：同一网络内一个指纹只能对应一个成员记录，离线记录仍占用；同一设备可加入多个网络，每个网络有独立成员 ID、设备种子、回环地址与角色，指纹是设备级共用的哈希。
- **客户端指纹变化**：启动时（`NewManager` 打开数据后）与每次成员连接前重新计算本机指纹并与本地档案缓存比对。不一致 → 立即作废该网络本地旧成员凭据（清 `member_id`/`member_role`/`fingerprint_hash`、设备种子、自己的邀请密钥明文/`OwnInvite`、隧道登记），写入并持久化终态 `FINGERPRINT_CHANGED`，停止重连；旧服务端成员记录保持离线，留给房主/管理员移出。把指纹改回原值也不会恢复旧身份；重新加入需要有效的新邀请码。服务端返回 `FINGERPRINT_MISMATCH`/`DEVICE_BANNED`/`MEMBER_NOT_FOUND`/`NETWORK_NOT_FOUND`（成员）等同样进入终态并作废身份；`REPLACED`/`CERT_FINGERPRINT_MISMATCH`/`UNSUPPORTED_VERSION` 不清身份。
- **移出（踢出）**：`MEMBER_KICK` 原子完成：删除成员记录 ⇒ 把其 `fingerprint_hash` 写入该网络的封禁集合（`banned_at`、`former_member_id`、`reason="kicked"`）⇒ 删除其全部自有隧道并回收 ⇒ 其创建的全部 active 邀请码置 `invalid/inviter_removed` ⇒ 回收该会话的资源 ⇒ `revision++`/广播过滤后的邀请事件 ⇒ 对在线目标发 `EVENT_KICKED` 后以 `ConnErrKicked` 关闭。目标客户端收到后进入终态 `KICKED`，清除本地身份/种子/邀请明文/隧道登记并停止重连（`state.json` 持久化）。
- **拉黑的作用域与生命周期**：拉黑是**每网络**的、由指纹哈希索引的；`MEMBER_JOIN` 在任何邀请校验之前先查拉黑，`MEMBER_RESUME` 亦然。**重新生成/更换邀请码不会解除拉黑**（与 v1 更换码清墓碑相反）；只有被移出者的指纹被拉黑，其他成员不受影响；同一指纹仍可加入**另一个**网络（独立治理域）；房主显式删除网络时该网络的全部封禁记录一并清除。被移出者使用新设备（新指纹）并拿到有效邀请码，仍可按正常流程加入为访客。
- **不属于认证**：服务端只能看到客户端自报的哈希，无法证明其来自真实硬件；修改过的客户端可伪造或复制指纹，指纹变化/重装/换硬件也会形成新身份。它是面向诚实客户端的治理与防误入机制，不是硬件证明或防多开方案。

### 5.5 每成员邀请码生命周期

- 邀请密钥是 256 bit 随机数；`InviteKey.Hash()` 使用 v2 域分离标签。客户端只把 `key_hash` 与 `ttl_seconds` 发送给服务端（`INVITE_CREATE`）；服务端只保存哈希与元数据，明文只在生成它的客户端本机（加密存储）用于编码 `GLI2-...`。服务端在 `MEMBER_JOIN` 时会短暂收到邀请密钥明文（在 TLS 内、仅用于哈希比较），不落盘不写日志。
- **每人一张 active**：邀请者身份 = 房主（`inviter_type="host"`，全网络唯一一个房主邀请槽）或某个成员（`inviter_type="member"`, `inviter_id`）。同一邀请者再次 `INVITE_CREATE` 会把其旧 active 记录置 `replaced`（含已过期但存储仍 active 的记录）并创建新 active；旧密钥立即不能加入。撤销（`INVITE_REVOKE`）只能对存储状态为 `active` 的记录，置 `revoked`。
- **TTL**：房主/管理员只允许 `0`（长期）/`86400`/`259200`/`604800`；玩家只允许 `600`；其他值 `INVITE_TTL_INVALID`。`expires_at = created_at + ttl_seconds`（长期为 0），同一操作使用同一服务端秒值；过期状态由 `expires_at` 与服务端时间派生（`expired/expired`，`invalidated_at=expires_at`），只阻止新加入：到期后 `MEMBER_JOIN` 返回 `INVITE_EXPIRED`；存储状态仍为 active 的到期记录可被替换（旧记录 `replaced`）或撤销（`revoked`），之后再用旧码加入得到 `INVITE_INVALID`；已加入成员凭设备身份继续，不受影响。
- **失效**：任何实际角色变更 → 目标自己的 active 邀请码 `invalid/role_changed`；被移出成员 → 其创建的全部 active 邀请码 `invalid/inviter_removed`。被移出成员自己持有/创建的明文在客户端清除。已经通过这些邀请码加入的成员不受影响；邀请者被移出后，其邀请记录仅房主仍可见（管理员看不到已离开成员的历史）。
- **可见范围**：房主看到所有记录（含被移出成员历史）；管理员看到自己创建的 + 当前玩家/访客成员创建的记录；玩家/访客只看到自己创建的记录。`INVITE_LIST` 与 `EVENT_INVITE_STATE` 都按接收者过滤，记录只含 `invite_id/inviter_type/inviter_id/inviter_role/ttl_seconds/expires_at/created_at/status/invalid_reason/invalidated_at` 等元数据，**永不含密钥明文或哈希**；`INVITE_REVOKE` 的鉴权与列表可见性共用同一规则。管理员不能撤销房主/其他管理员/被移出成员的历史；玩家/访客不能撤销他人记录。
- **历史上限**：每网络最多保存 128 条邀请记录；新建超出时按 `(created_at, invite_id)` 升序只淘汰最旧的**终态**记录；active 记录永不淘汰（因此可能同时存在多张 active——每位邀请者各一张）。
- **角色与邀请的联动**：管理员被降为玩家 → 其长期码失效，之后只能生成 600 秒码；玩家升管理员 → 原 600 秒码失效，可生成长期码；访客没有任何邀请权限（`INVITE_CREATE` → `FORBIDDEN`），通常也没有自己的邀请记录。任何邀请码加入的新成员初始角色恒为访客，不会继承邀请者角色。

### 5.6 隧道、锁定、玩家配额与访客保留

- **隧道（Tunnel）**：由所有者声明，字段 `service_id`（网络内唯一）、`name`、`protocol`（`tcp`/`udp`）、`local_port`（所有者本机 `127.0.0.1` 目标端口）、`external_port`（其他成员回环映射端口）。`(protocol, external_port)` 在**整个网络内跨所有所有者**唯一（`PORT_CONFLICT`）；不同协议可同号；`local_port` 可重复。`owner_type="host"`（`owner_id` 为零）或 `"member"`（`owner_id=成员 ID`）。
- **路由公式**：`online = ownerOnline && enabled && lock == nil && !quota_disabled && !guest_retained`。`ownerOnline`：房主隧道看 `host.online`；成员隧道看该成员记录当前是否在线。任何使隧道由可路由变为不可路由的状态变化必须立即回收对应 `service_id` 的全部活动 TCP 流与 UDP 路由；锁/离线/删除/停用/降级/访客保留/网络删除分别用对应重置码通知请求者（见 §7）。
- **创建**（`TUNNEL_CREATE`）：所有者是当前会话身份（房主或成员自己）。校验顺序（关键部分）：角色可创建（访客 `FORBIDDEN`）→ 参数（`BAD_REQUEST`）→ `service_id` 冲突（`TUNNEL_EXISTS`）→ 网络隧道总数上限（`TUNNEL_LIMIT`）→ 玩家自有总数 ≥2 则 `QUOTA_EXCEEDED` → 端口冲突（`PORT_CONFLICT`）。新隧道 `enabled=true`；若所有者在线且非访客则立即可路由。
- **编辑/启停**（`TUNNEL_UPDATE`/`TUNNEL_SET_ENABLED`）：仅所有者；访客保留时一律 `TUNNEL_RETAINED`（启停均拒）；启用时先查锁（`TUNNEL_LOCKED`）再查配额（`QUOTA_EXCEEDED`）；停用对非保留隧道总是允许（包括被锁/配额禁用），不改变锁与 `quota_disabled`。启用被拒时返回错误码，客户端会先自动刷新快照重评估一次再下结论，避免本地缓存过期导致误拒。
- **删除**（`TUNNEL_DELETE`）：所有者始终可删自己的（含访客保留、被锁、配额禁用）；房主可删任意；管理员可删自己的 + 玩家/访客的（不能删其他管理员/房主）；否则 `FORBIDDEN`。删除后若所有者为当前玩家，服务端按其剩余自有隧道重算配额；总数为 ≤2 时清除旧超额者的 `quota_disabled`（若其 `enabled=true` 且无锁、所有者在线、非访客则自动重新上线）。
- **锁定**（`TUNNEL_LOCK`/`TUNNEL_UNLOCK`）：锁是 `{level: "admin"|"host", actor_id, actor_role, locked_at}`，存在 `tunnel.lock` 中；`enabled` 不变，但隧道立即离线并回收流/路由（`TUNNEL_LOCKED`）。房主只能锁管理员/玩家隧道（`host` 级；目标已有 `admin` 锁时由房主升级覆盖）；管理员只能锁玩家隧道（`admin` 级），对管理员/房主/自己/已有 `host` 锁的隧道 `FORBIDDEN`；不能锁访客保留隧道。解锁：房主任意级别清锁；管理员仅能清 `admin` 级，对 `host` 级 `FORBIDDEN`；无锁 `TUNNEL_NOT_LOCKED`。解锁不恢复旧流；若 `enabled=true`、未配额禁用、所有者在线且非访客则重新上线。被锁隧道所有者仍可停用/改参数/删除。
- **玩家配额（降级保留最新 2 条）**：只对当前角色为玩家的成员适用。自有隧道按 `(created_at DESC, service_id DESC)` 排序：名次 0、1 免配额（`quota_disabled=false`）；名次 ≥2 标记 `quota_disabled=true`，强制不可路由，但保留其 `enabled` 原值。管理员（原本可拥有任意多条）被降为玩家时：最新 2 条保持原 `enabled`/锁/在线状态（原本启用的继续在线）；更早的超额者变 `quota_disabled=true` 而离线。配额禁用期间启用超额者或新建隧道 → `QUOTA_EXCEEDED`。删除隧道（自己的或房主/管理员删除的）使总数 ≤2 时自动重算，原 `enabled=true` 的超额者恢复可路由并重新上线；若所有者此前已停用（`enabled=false`），配额标记清除后仍需显式启用。角色升为管理员/房主时不再受配额限制，`quota_disabled` 清除。配额数量是协议常量 `PlayerTunnelQuota=2`，不是可调 `limits` 项。
- **访客保留**：成员当前角色为访客时，其全部自有隧道 `guest_retained=true`、强制 `enabled=false`、`quota_disabled=false`，已有锁保留但不可新增锁。访客不能创建隧道，不能启用/停用/编辑保留隧道（`TUNNEL_RETAINED`，即使请求停用），只能删除自己保留的隧道；房主/管理员可删除访客保留隧道（管理员可删玩家/访客的），但都不能锁定它。访客升为玩家/管理员时 `guest_retained` 清除、`enabled` 保持 false（不自动恢复启用），由所有者重新启用并按新角色受配额/权限约束；访客升管理员后其保留隧道按管理员自有隧道处理（可启用、无配额）。
- **资源上限**：每网络隧道总数默认 32（最大 128）；每连接并发 TCP 中继流、每所有者入站流、每连接 UDP flow、每所有者 UDP 路由、控制帧与数据报大小均有各自上限（§9）。

## 6. 寻址与安全边界

- **请求者侧只监听回环**：每个网络在 `127.77.0.0/16` 内独占一个地址（如 `127.77.0.1`，同一客户端多网络自动分配不同地址），只在该地址与**非自有且在线**隧道的 `external_port` 上监听 TCP/UDP。不绑定 `0.0.0.0`、`::`、局域网地址；自有隧道永不建立请求者映射（即使所有者同时是房主，也不会把自有隧道映射给自己）。
- **同机多网络**：每个网络独立回环 IP、独立 QUIC 连接（成员）或同一房主连接下的独立网络绑定、独立快照与隧道表；不同网络可以在不同回环 IP 上使用相同端口并行监听。同一网络内的端口空间跨所有者统一：不同所有者的对外端口不能相同。
- **请求者不能指定目标**：打开 TCP 流或发送 UDP 数据报时只携带 `network_id` + `service_id`（+ 数据报头），协议中没有任意主机/端口字段。服务端校验会话已绑定该网络、隧道存在且协议匹配、请求者不是所有者、隧道按 §5.6 可路由。
- **所有者只拨本机登记端口**：所有者收到服务端下发的 `STREAM_HELLO`/数据报后，用 `network_id + service_id + protocol` 匹配**自己本地加密存储/登记**的隧道，目标严格为 `127.0.0.1:<local_port>`，不信任服务端下发的任何端口；对同名但非自有/未知/协议不符的请求按错误码重置。
- **服务端不主动拨号**：只接受 QUIC 连接，只在已认证连接的内存表里配对/改写流与数据报。
- **所有者的准入**：只有已认证并绑定该网络的会话（房主会话或成员会话）能作为所有者接收该网络的流/数据报；未绑定/跨网络/被移出/其他所有者的流量不会串入。

## 7. 数据平面：TCP 中继

```text
请求者游戏 ──TCP──▶ 127.77.x.y:external_port（请求者客户端，仅非自有且 online）
                      │ 打开 QUIC 双向流：STREAM_HELLO{network_id, service_id, protocol:"tcp"} + 原始字节
                      ▼
                   服务端：校验绑定/网络/隧道/协议/请求者≠所有者/在线顺序 → 查所有者会话 → 在所有者连接上打开一条双向流（同格式前导）→ 双向桥接
                      ▼
所有者客户端 ──TCP──▶ 127.0.0.1:local_port（所有者本机游戏服务；仅 127.0.0.1）
```

- 每个被中继的 TCP 连接对请求者与所有者各占一条 QUIC 双向流；流前导之后没有任何分帧，全部是原始 TCP 字节。流前导 ≤1024 字节；前导非法/协议字段非 `tcp` 以 `PROTOCOL_ERROR`（`0x2001`）重置。
- 半关闭（FIN/`CloseWrite`）双向传播；会话关闭/流重置时错误码沿链传播。允许长连接，不设单流强制空闲超时；连接级保活由 QUIC PING 维持。
- **服务端拒绝/回收顺序与重置码**（对请求者流 `CANCEL/RESET`；目标所有者不会收到流）：`PROTOCOL_ERROR`(0x2001) → `SERVICE_NOT_FOUND`(0x2002，未知 `service_id`、协议不匹配、被删除/参数变更) → `FORBIDDEN`(0x2004，未绑定/跨网络/自有隧道自请求) → 按 5→8 状态：`TUNNEL_DISABLED`(0x2009，所有者停用)、`TUNNEL_LOCKED`(0x200A)、`QUOTA_DISABLED`(0x200B)、`GUEST_RETAINED`(0x200C)、`OWNER_OFFLINE`(0x2003；含房主离线时房主自有隧道) → 并发/速率 `TOO_MANY_STREAMS`(0x2005)/`RATE_LIMITED`(0x2006) → 打开目标失败 `SERVICE_NOT_FOUND`。所有者拨号本机失败/读写失败：所有者侧重置流，错误码 `LOCAL_CONNECT_FAILED`(0x2007) 传回请求者（客户端在 `RelayErrors` 记录并关闭本地连接）；`NETWORK_DELETED`(0x2008) 用于网络删除回收。
- **回收时机**：锁/解锁（锁立即回收，解锁不恢复旧流）、停用/启用、参数修改/删除、成员角色变更（降玩家超额/降访客/升管理员重算）、成员离线/重连接管、房主离线/接管、请求者离线、网络删除、服务端停机。服务端与所有者/请求者客户端对全部活动流做计数并释放（`max_relay_streams_per_conn` 为请求者并发，`max_relay_streams_per_owner` 为所有者入站并发）。
- **两个 `max_relay_streams_*` 的区别**：前者限制某连接作为请求者同时打开的中继 TCP 流数（默认 128），后者限制某连接作为隧道所有者同时接受的中继 TCP 流数（默认 1024，跨其全部自有隧道与该连接上所有请求者合计）。共享同一所有者的流互不阻塞已建立的连接。

## 8. 数据平面：UDP 中继

```text
请求者游戏 ──UDP──▶ 127.77.x.y:external_port（请求者客户端）
     每个本地来源一条逻辑 flow（flow_id）→ 分片 → QUIC DATAGRAM
                    ▼
     服务端：按发送连接判定方向（是否该隧道的所有者连接），校验（绑定网络、UDP 隧道、非自有、可路由、所有者在线、限速、配额）→ 分配/查表 route_id（在所有者连接内唯一、非零）
             → 把 flow_id 改写为 route_id → 发往所有者连接（不重组、不缓存、不记录负载）
                    ▼
所有者客户端：按 (network_id, service_id, route_id, msg_id) 重组 → 单个数据报发往 127.0.0.1:local_port
            回复：以收到的 route_id 原样作为 flow_id 分片发回 → 服务端查该所有者连接的路由表 → 改回请求者原始 flow_id → 发往请求者连接
```

- 数据报头固定 40 字节：版本（2）、类型、`flow_id`、`msg_id`、分片序号/总数、`service_id`、`network_id`、分片数据。版本 1 头或非法字段返回 `ErrInvalidDatagram` 并被丢弃。
- **双向改写与隔离**：每个所有者连接维护自己的 `route_id` 空间（默认上限 2048 条活动路由），每个请求者连接维护自己的 `flow_id` 空间（默认上限 64 条活动 flow）。不同所有者的同一 `flow_id` 互不相通；同一所有者的不同请求者各自得到不同的 `route_id`。所有者发送的数据报，`flow_id` 被解释为其连接内的 `route_id`：只匹配该连接上该 `(network, service)` 的活动路由才改写回请求者原始 `flow_id`；不匹配（含伪造、跨网络、向自有隧道自请求、请求者发送他人 `route_id` 试图冒充）一律丢弃或按请求者流量重新分配，不会注入其他请求者。
- **不可路由静默丢弃**：隧道停用/锁定/配额禁用/访客保留/所有者离线/跨网络/非 UDP 隧道/超限/超速/格式非法（符合 UDP 语义），目标所有者不会收到数据报；TCP 的对应场景则返回重置码。
- **分片与重组**：`FragmentUDP` 在两端按 `limits.max_datagram_size`（默认 1200，范围 576..1200）分片，单包载荷 = `max_datagram_size - 40`（默认 1160 字节）；UDP 载荷理论上限 65507 字节（默认配置下约 57 片）。QUIC DATAGRAM 不可靠、不重传、不保序；丢失任一分片整条消息丢弃。服务端不重组、不缓存、不记录负载，只校验与逐跳改写。
- **空闲回收**：flow / 路由双向活动时间超过 `udp_flow_idle_seconds`（默认 60 秒，范围 5..600）回收；客户端另有 `UDPIdleGrace`（默认 15 秒）宽限本地 flow 表。状态变化/断线/删除/网络关闭时立即回收相关路由并通知/静默丢弃（按场景）。
- **限速**：数据报按每连接每秒 1000、每网络每秒 5000（`datagrams_per_second_per_network`）计；中继字节按每网络 32 MiB/s（`relay_bytes_per_second_per_network`，TCP+UDP 合计）计；超限丢弃。
- **所有者侧重连就绪（v0.2.3，LN-R022-01；v0.2.4 未改）**：服务端在 `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后即可广播隧道 online 并转发请求者的 DATAGRAM；而客户端 `relayConn` 的 `nets`/`own` 映射要等认证响应 → `applySnapshot` → `syncNetwork` 才登记。v0.2.3 起所有者侧的 `handleDatagram`/`handleOwnerTCPStream` 在视图尚未登记时短暂等待 `syncCh` 关闭（`syncNetwork` 完成登记即唤醒；`stopCh` 关闭或最长 `relayOwnerSyncWait=2s` 后按原语义丢弃/重置）；`dropNetwork` 显式移除的网络由 `droppedNets` 记录并立即唤醒丢弃，不阻塞其它网络。正常服务端下等待为毫秒级；异常服务端对从未进入快照的未知网络投递可使该连接其它网络的数据报最多延后 2s，属已知低风险观察，不影响协议与合法流量。服务端转发逻辑与 UDP 线协议未变。该修复已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭（8/8 完整轮 + 定向压力全过），v0.2.4 原样继承。

## 9. 资源上限与限速

默认值面向个人/小圈子自建；可在服务端配置中按需调整，但不能超过协议硬上限。完整字段与范围见 [`protocol.md`](protocol.md) 第 11 节与 `deploy/server.example.json`（v2 示例）。

| 类别 | 默认值（括号为硬上限/范围） |
|---|---|
| 全局连接 | `max_connections=256`（1..10000），超出以 `ConnErrServerBusy` 拒绝 |
| 网络 / 隧道 / 成员 | `max_networks=16`（64）；`max_tunnels_per_network=32`（128，所有所有者合计）；`max_members_per_network=32`（256，含离线成员） |
| 中继并发 | 每连接作为请求者的并发 TCP 流 `max_relay_streams_per_conn=128`（1024）；每连接作为所有者的入站并发流 `max_relay_streams_per_owner=1024`（4096）；每连接活动 UDP flow `max_udp_flows_per_conn=64`（1024）；每所有者连接活动 UDP 路由 `max_udp_routes_per_owner=2048`（8192） |
| 载荷 | 认证前控制帧 ≤ 4096 字节、流前导 ≤ 1024 字节；认证后控制帧默认 `max_control_payload=131072` 字节（范围 65536..1048576，硬上限 1 MiB）；QUIC DATAGRAM ≤ `max_datagram_size=1200` 字节；UDP flow 空闲 `udp_flow_idle_seconds=60`（5..600） |
| 单 IP | 并发连接 32；每秒新连接尝试 20；每分钟认证失败 10；每分钟加入/恢复尝试 20 |
| 单连接 / 网络 | 控制请求 50 次/秒；每连接新 TCP 中继打开 50 次/秒；数据报 1000/秒/连接、5000/秒/网络；网络中继字节 32 MiB/s（TCP+UDP 合计） |
| 协议常量 | 玩家隧道配额 2；每网络邀请历史 128（永不淘汰 active）；昵称显示宽度 16 列 / 128 UTF-8 字节；名称（网络/隧道/设备名）≤ 96 字节 UTF-8 |
| VLAN（v0.2.5 可选，能力通告值；硬上限括号） | 每网络房间 `max_rooms_per_network=4`（≤4）；每房间租约（含离线保留）`max_leases_per_room=64`（≤64）；虚拟适配器 MTU `mtu=1400`（576..1400）；单 IPv4 包 `max_packet_size=1500`；单 QUIC DATAGRAM `max_datagram_size=1200`（含 40 字节 VLAN 头）；单包最多 `max_fragments=4`（合法大小下实际 ≤3）；每连接入向 `packets_per_second_per_conn=1000`、`bytes_per_second_per_conn=4 MiB/s`；每房间入向 `packets_per_second_per_room=5000`、`bytes_per_second_per_room=32 MiB/s`（硬上限 16 MiB/s、64 MiB/s）；未完成重组 64 条/5 秒超时，最旧淘汰 |

`SERVER_HELLO.limits` 向客户端通告这些值（不含速率与协议常量）；客户端据此做资源预检并展示上限。配置校验拒绝越界或非正速率。

## 10. 密钥、数据与隐私

| 数据 | 房主客户端 | 成员客户端 | 服务端 |
|---|---|---|---|
| 建房密钥 `glhost_...` | 用户输入，保存在 `secrets.dat`（Windows DPAPI `GLDPAPI2`）；界面只显示掩码 | — | **不保存**；只保存 v2 派生公钥 `host_public_key` |
| 邀请密钥明文（自己的当前 active） | 保存在 `secrets.dat`；用于本地编码 `GLI2` 文本/二维码 | 同左（仅自己的邀请；访客通常没有） | **不保存明文**；不持久化；仅在 `MEMBER_JOIN` 的 TLS 内短暂接收并哈希比较 |
| 邀请记录元数据（`key_hash`、TTL、过期/状态等） | 本地缓存可见记录（不含他人密钥/哈希） | 同左 | `state_file` v2 持久化（含 `key_hash`） |
| 设备种子 / 私钥 | — | 每网络一份，存 `secrets.dat`（DPAPI） | 不保存；只保存设备公钥 |
| 设备指纹 | 本机原始分量只在采集栈内；缓存**哈希**于 `config.json` | 同左 | 只保存哈希（成员记录、封禁记录、`state_file`）；快照/事件不暴露 |
| 昵称 / 只读设备名 | `config.json` 保存全局昵称与各网络设备名；上线同步 | 同左 | 成员/宿主资料（快照可见）；`state_file` 持久化 |
| 网络 / 隧道 / 锁 / 配额 / 访客保留元数据 | 本地 `config.json` 档案（含自建隧道登记、成员 ID/角色、邀请摘要） | 同左（自己的成员身份、角色、邀请摘要） | 内存 + `state_file`（0600，原子写；v2 不保存 `online` 字段，加载时全置离线） |
| 中继负载 | 明文经过内存 | 明文经过内存 | **明文经过内存，仅转发，不落盘、不写日志** |

- 服务端日志只允许出现时间、监听地址、证书指纹（公开值）、`host_key_id`、网络/成员/服务计数的截断值、错误码等；不得记录建房密钥、邀请密钥/邀请码/哈希、签名、设备种子、设备指纹原始分量、中继负载或完整数据报。`state_file` v2 保存 `key_hash`、`fingerprint_hash` 等不可逆哈希（运行期产物防泄漏测试已断言不含明文密钥、邀请码、载荷或原始指纹分量）。
- 客户端日志（桌面内存 500 条 / CLI）不输出密钥、签名、原始指纹分量或载荷；桌面端仅显示建房密钥掩码，邀请码明文只对持有者本人展示（复制给自己分享）。
- 证书、私钥、状态文件、真实配置与 `secrets.dat` 都不应提交到仓库；`.gitignore` 已覆盖常见路径。v0.2 的 `GLDPAPI2` 密文与 v1 `GLDPAPI1` 不兼容，v1 数据不迁移。
- `state_file` v2 结构（`version: 2`）：`networks[]`，每项含 `network_id/name/revision/host_profile/members[](member_id, role, device_public_key, fingerprint_hash, device_name, nickname, 时间)/tunnels[](参数、enabled、lock、quota_disabled、guest_retained；online 不持久化)/invites[](invite_id, inviter_type/id/role, key_hash, ttl_seconds, expires_at, created_at, status, invalid_reason, invalidated_at)/banned_fingerprints[](fingerprint_hash, banned_at, former_member_id, reason)/created_at/updated_at`。读写按确定顺序规范化；启动遇到 v1 或损坏文件明确报错并**拒绝启动、不覆盖旧文件**。

## 11. 部署形态

- 服务端是单个 Go 可执行文件，只需要一个 UDP 端口与可写的状态目录：原生/systemd 与二进制 `init` 默认 `0.0.0.0:443`；Docker Compose 模板默认 `8443/udp`（非 root `65532`、不保留任何 capability，`init --listen 0.0.0.0:8443` 写入配置，见 [deploy-docker.md](deploy-docker.md)）。两种路径的默认端口与 v0.1.1 相同，**v0.2.0 未改动，v0.2.1、v0.2.2、v0.2.3、v0.2.4 与 v0.2.5 保持不变**；v0.2.5 的 VLAN 能力不新增监听端口或必填配置字段，默认启用。
- 两种部署方式：[Docker / Compose](deploy-docker.md) 与 [systemd](deploy-systemd.md)。均要求以非 root 身份运行、只读程序文件、仅持久化 `state_file`（以及由操作者保管的配置、证书私钥）。两套路径的磁盘布局不同，切勿混用：Docker 卷 `./data → /var/lib/gamelink`（配置 `server.json`、`certs/`、状态 `data/state.json` 相对路径）；systemd `/etc/gamelink/server.json` + `/etc/gamelink/certs/` + `/var/lib/gamelink/state.json`。
- 启用 `state_file`（默认与生产推荐）时，服务端重启恢复网络、角色、隧道参数与标记、邀请记录与封禁指纹（在线状态重置为离线），并依靠客户端自动重连恢复；v0.2.5 还恢复可选的 VLAN 房间与租约（无 VLAN 数据时不写 `vlan` 字段，状态形状与 v0.2.4 相同）；`--no-state` 为纯内存模式，重启丢失全部状态（含 VLAN 房间/租约）。**降级警告**：v0.2.4 及更旧服务端读取含 `vlan` 的状态文件会忽略未知字段并在下次保存时丢弃 VLAN 数据；回退前备份并接受该丢失。
- v0.2.x（自 v0.2.0 起，当前 v0.2.6 沿用）与 v0.1.x 不兼容：旧的 `version: 1` 配置/状态会被拒绝且不迁移。升级必须按部署文档**全新初始化**（新建房密钥/证书/指纹、空状态），客户端清空旧数据并重新加入。
- v0.2.0/v0.2.1/v0.2.2/v0.2.3/v0.2.4/v0.2.5→v0.2.6 为保数据升级：协议仍 `gamelink/2`、`state_file` v2（v0.2.5 起可选 `vlan`，旧状态无该字段正常加载，v0.2.6 不改格式）、客户端 `config.json`/DPAPI 容器（`GLDPAPI2`）/`GLFILE2` 不变；服务端与所有客户端一起替换、保留原配置/证书/私钥/状态/客户端数据即可，无需重新 `init` 或重发仍有效的邀请码；官方扩展 `virtual-lan 1.0.0` 与清单/zip/签名不变、无需重装/不重发。**启用 VLAN 需服务端与桌面都 ≥ 0.2.5**（`0.2.6` 满足）；旧服务端下新桌面显示「需要升级服务端」并继续既有映射；旧客户端连新服务端行为不变。**外部实测边界**：v0.2.0→v0.2.3 的 B4/C-upgrade 仅历史；v0.2.5 外部 A1/A2/A4/A5/C 系统级 PASS、B Docker 因出口受限 BLOCKED、D/W NOT RUN；**v0.2.5→v0.2.6 实机升级冒烟与 v0.2.6 外部复测尚未执行（NOT RUN）**，见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与 [`release.md`](release.md) §5；回退到 v0.2.4 或更旧服务端前备份并接受含 `vlan` 状态可能丢失 VLAN 数据。
- 服务端只接受 UDP/QUIC，不监听 TCP；不需要域名或公网 CA 证书。

## 12. 已知限制（如实披露）

1. **服务端可见明文**：它在内存中转发字节/数据报，能接触明文中继内容。只在受信任的服务器上部署并做好加固；不要把敏感流量交给不可信的运营者。
2. **单房主主体**：每台服务端只有一个房主公钥，不支持多租户/多房主；房主角色不可授予。同一网络第二个房主会话会接管第一个（旧客户端 `REPLACED`）。
3. **邀请码是持有即凭证**：泄露后任何新设备指纹都能在有效期内以访客加入；过期不撤销既有成员；每成员独立、可撤销/替换，但只撤销泄露的码不会断开已加入成员（需移出设备）。
4. **拉黑是每网络、指纹级、可被伪造**：设备指纹由客户端自算，不是硬件证明；换设备/改指纹可重新加入，因此邀请码仍只发给信任的人。指纹变化/重装/换硬件会使旧身份作废（新邀请码、旧记录留给房主移出）。纯内存模式重启丢失全部封禁；只有删除网络才清除封禁。
5. **成员加入无审核**：持有有效邀请码的新设备指纹即可加入为访客，直到成员上限（含离线成员）；房主/管理员事后调整角色或移出。离线成员仍占名额与（若为玩家）配额。
6. **网络内无服务级 ACL**：任何已绑定成员（含访客）都能访问非自有且在线隧道；访客可访问管理员/玩家/房主开放的隧道，因此每位所有者只应声明愿意让该网络成员访问的本机端口；所有者只拨号 `127.0.0.1`。
7. **UDP 不可靠**：大包分片在丢包链路上容易整体丢失；无重传、无有序保证。
8. **仅 IPv4 回环映射**：成员侧映射地址为 `127.77.0.0/16`；服务端地址支持域名/IPv4/IPv6。
9. **客户端形态**：Windows 图形客户端 + Go 客户端核心/测试 CLI（CLI 版本 `2.0.6`）；没有移动端、自动更新器或企业集中管理/审计。v0.2.5 起引入的 `GameLinkVlanHelper` 是随官方 Windows 扩展按需安装的 `LocalSystem` 服务（仅用于虚拟局域网的适配器/规则/数据面），不是通用后台服务。非 Windows 密钥回退、设备指纹回退仅供自动化测试。
10. **网络/成员/邀请/封禁状态依赖服务端磁盘**：启用 `state_file` 且可写才可靠；`state_file` 丢失或被删除等于全新空服务端。房主/成员数据目录（`secrets.dat`）丢失则房主建房密钥/成员设备身份不可恢复（成员需新邀请码、房主可轮换建房密钥）。
11. **v0.2.x（当前 v0.2.6）不兼容 v0.1.x**：该边界自 v0.2.0 引入，v0.2.1–v0.2.6 沿用；无迁移工具、旧数据不读取。相邻 v0.2.x 之间（含 v0.2.4→v0.2.5、v0.2.5→v0.2.6）保持数据兼容（v0.2.5 起可选 `vlan`，v0.2.6 不改格式；回退到 v0.2.4 或更旧服务端可能丢弃 VLAN 数据）；详见 [release-v0.2.6.md](release-v0.2.6.md)（升级路径）、[release-v0.2.5.md](release-v0.2.5.md)（历史）、[release-v0.2.4.md](release-v0.2.4.md)（历史）、[release-v0.2.3.md](release-v0.2.3.md)（历史）与 [release-v0.2.0.md](release-v0.2.0.md)（历史兼容矩阵）。
12. **验证边界**：v0.2.6 为稳定性与测试可靠性补丁；独立 QA（`t6/qa-v026` + `t4/qa-fixtures-v026`）在 Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围上 **PASS**（[tests/QA-REPORT.md](../tests/QA-REPORT.md) §14）：根/桌面质量门 exit 0（vitest 8 文件 73 用例；桌面 Go 28 顶层 PASS，GOTMPDIR 清空模拟下 3 个真实 server 0.2.6 集成 PASS）、Windows 全量乱序 114 顶层 PASS、QA06 200、QA04 300/500、WSL2 最终无 `.git` 快照全量 `-race -count=2 -shuffle=on` 112 PASS/2 设计 SKIP/0 DATA RACE、`server -race` 105 PASS、client MultiOwner/VLAN 重连（常规与 4 核+16 干扰）`-race c100` 100 PASS、VLANReady c20、QA02/03 client c50 合计 100、QA14 c10 60、无 `.git` 副本、Linux 交叉仅编译；exe 与扩展 zip/清单一致。**v0.2.5 外部复测**：A1/A2/A4/A5/C 系统级 PASS、A3.1 8 轮 5 PASS/3 FAIL（LN-R025-01/02/03，已修）、B Docker 因出口受限 BLOCKED、D/W NOT RUN，LN-R024-01/LN-R023-01 尚未正式关闭（见 [release-v0.2.6.md](release-v0.2.6.md) §4.1）。**已由 captain 实跑完成**：v0.2.6 的 GitHub Actions 全部 job（`ci.yml` run `52121835126` 四 job success）与主 Release `v0.2.6`（已发布并在线下载核对）；**仍为 NOT RUN**：v0.2.6 外部独立 Linux 完整多轮 `-race`/长稳/公网/WAN/NAT；Docker/systemd 0.2.6 实机与 v0.2.5→v0.2.6 升级；真实 Wintun 驱动/适配器、`GameLinkVlanHelper` SCM 服务、UAC、防火墙/网络位置实际生效、双机单播/广播/组播 mDNS/SSDP、休眠恢复；真实 exe/WebView2/扩展页人工 UI；Windows 原生 `-race`。`t8/release-v026` 最终集成/验收报告与 captain 冻结发布已完成。详见 [release.md](release.md)、[release-v0.2.6.md](release-v0.2.6.md) 与 [server-retest-v0.2.6.md](server-retest-v0.2.6.md)；结果交回/回填前不得写成这些项已通过。
13. **已知低风险产品边界 LN-R023-02（v0.2.4 记录，运行时未改、非阻断）**：Linux 上请求者回环监听绑定 `127.77.x.y:P` 时，若外部端口 `P` 落在 OS 临时端口范围，所有者重连/`StartNetwork` 新建的 QUIC 客户端 UDP socket（内核分配 wildcard `0.0.0.0:<临时端口>`）可能恰好选中刚释放的同一 `P`；Linux 上 wildcard 与特定地址绑定互斥，请求者重新监听会持续 `bind: address already in use` 直到该 socket 关闭（实测 >10s 不恢复）；`127.0.0.1:P` 与 `127.77.x.y:P` 可共存。Windows 探针允许 wildcard 与 `127.0.0.1`/`127.77.54.1` 共存，该失败在 Windows 未复现。v0.2.4 只在 `tests/` 侧把夹具候选端口移出临时范围（`20000–29999`）并强化数据面同步屏障/严格 `ok` 判定，**产品运行时未修复**。建议 `external_port` 避开 Linux 默认临时范围 `32768–60999` 与 Windows 默认临时范围 `49152–65535`，优先使用 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围；若遇所有者重连后映射持续不可用，检查 `ListenErrors` 含 `address already in use` 时可重启请求者客户端或更换 `external_port`。后续版本可评估运行时避让（如监听冲突重试/端口选择策略）。
14. **v0.2.5 新增已知限制（扩展与虚拟局域网，摘要）**：虚拟局域网仅 Windows 官方扩展 `virtual-lan 1.0.0`、仅 IPv4 RFC1918 `/16../29` 私网 L3（无 IPv6/ARP/L2/DHCP/DNS/默认网关/出口/NAT/ICMP 代答/公网转发）；仅同房间在线持租约者互通，广播/子网广播/受限广播/组播仅扇出同房间其他在线持租约者（不回发送者），跨房间/跨网络/访客严格隔离；全局单房间（含房主跨全部网络）；访客不可加入/持租约；每网络 ≤4 房间、每房间 ≤64 租约（含离线保留且无过期）；QUIC DATAGRAM 不可靠、分片丢一片整包丢弃；服务端可见 VLAN IPv4 明文；扩展只从官方已签清单指定的 GitHub Releases 在线下载，仅手动操作、不自动更新/不降级、不支持离线/第三方源；UAC 仅用于受管 helper 的 `install`/`uninstall`，停用不发 UAC、保留服务；`GameLinkVlanHelper` 自动启动 `LocalSystem`；扩展/helper/exe 未做 Authenticode 代码签名（`wintun.dll` 为官方 Wintun 0.14.1 签名 `WireGuard LLC`）。**真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 仍未实跑（NOT RUN）**；扩展在线发布（v0.2.5 独立 Release `ext-vlan-v1.0.0`）已由 captain 实测通过，**v0.2.6 不重发扩展、清单/zip 不变**；v0.2.6 的 GitHub Actions 全部 job/Release 待 captain 实跑回填。详见 [`virtual-lan.md`](virtual-lan.md) §13、[`extensions.md`](extensions.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`release-v0.2.6.md`](release-v0.2.6.md) §5.2。

更完整的威胁模型与加固建议见 [security.md](security.md)；协议级细节见 [protocol.md](protocol.md) 与 [protocol-v2-notes.md](protocol-v2-notes.md)。

## 13. 延伸阅读

- [protocol.md](protocol.md)：帧格式、消息字段、权限矩阵、错误码、状态机、数据报布局、邀请码/指纹测试向量、`state_file` v2、配置默认值。
- [protocol-v2-notes.md](protocol-v2-notes.md)：gamelink/2 实现要点速查（给开发者/审查者）。
- [client-v2-api.md](client-v2-api.md)：客户端核心稳定 API。
- [security.md](security.md)：威胁模型、加密边界、邀请/角色/指纹/拉黑、建房密钥、部署加固清单。
- [deploy-docker.md](deploy-docker.md) / [deploy-systemd.md](deploy-systemd.md)：把服务端跑起来（v0.2.6 稳定性补丁升级、v0.2.5 功能与 v0.1.x 全新初始化；含 `external_port` 避开系统临时端口范围的建议与 VLAN 状态降级警告见发布说明）。
- [development.md](development.md)：构建、测试与贡献。
- [faq.md](faq.md)：常见问题。
- [extensions.md](extensions.md) / [virtual-lan.md](virtual-lan.md)：官方扩展框架/发布契约与虚拟局域网技术契约；[extensions-vlan-guide.md](extensions-vlan-guide.md)：用户手册与人工清单。
- [release-v0.2.6.md](release-v0.2.6.md) / [release.md](release.md)：v0.2.6 发布、升级、校验值与验证边界（候选）；[server-retest-v0.2.6.md](server-retest-v0.2.6.md) v0.2.6 外部 Linux 复测任务书；历史 [release-v0.2.5.md](release-v0.2.5.md)、[server-retest-v0.2.5.md](server-retest-v0.2.5.md)、[final-acceptance-v0.2.5.md](final-acceptance-v0.2.5.md)（顶部 v0.2.6 历史注记）、[release-v0.2.4.md](release-v0.2.4.md)、[release-v0.2.3.md](release-v0.2.3.md)、[release-v0.2.2.md](release-v0.2.2.md)、[release-v0.2.1.md](release-v0.2.1.md)、[release-v0.2.0.md](release-v0.2.0.md)。

## 14. v0.2.5 起新增（v0.2.6 保持不变）：官方扩展框架与虚拟局域网数据面

### 14.1 官方扩展的信任链与安装流程

- **信任根**：客户端源码内嵌官方 Ed25519 公钥（`pkg/extmanifest/official_key.go`，公钥不是秘密）；清单 `extensions/manifest.json` 位于仓库 `main`，客户端只从固定 HTTPS URL 在线拉取（默认 90s 超时、限制重定向仅到官方 GitHub 主机、禁止清单与资产用途交叉跳转、最终 URL 再校验；失败清除可安装状态，无缓存/镜像回退）。信封 `{schema, algorithm, payload, signature}` 严格解码；签名输入为 `ASCII("gamelink/ext-manifest/v1\n") || 规范 JSON payload`。`payload` 覆盖扩展全部字段（id/name/description/version/release_tag/asset_name/download_url/size/sha256/min_client_version/min_server_version/platforms）与 `generated_at`；信封无未签名却影响行为的字段。
- **包校验**：`download_url` 必须恰为 `https://github.com/PaperOfDove/GameLink/releases/download/<release_tag>/<asset_name>`（官方 Release `ext-vlan-v1.0.0`、资产 `gamelink-ext-virtual-lan-1.0.0.zip`）；先比大小再比 SHA-256，再验证 zip 仅为根级白名单普通文件（必选 `extension.json`/`gamelink-vlan-helper.exe`/`wintun.dll`/`LICENSE`/`THIRD_PARTY_NOTICES.txt`，可选 `wintun.sys`/`README.txt`；拒绝目录/链接/加密/重复/大小写变体/未知条目）并核对 `extension.json` 与签名条目逐字段一致；不写盘、不执行。
- **安装/更新/卸载**：通过后按白名单安全解压到 `%APPDATA%\GameLink\extensions\virtual-lan\.staging-*`（逐文件复核名/大小/CRC/读取字节）→ 旧目标备份 → `os.Rename` 原子切换到 `<version>` → 写 `extensions-state.json`（`version/enabled/installedVersion/installedAt/helperSha256/packageSha256`，原子写；启动校验 helper 摘要）。更新仅当清单版本更高且未启用/未占用；若服务已安装，经 UAC 用新 helper `install --user-sid <SID>` 更新，失败回滚用户目录并尝试恢复旧服务。卸载先 `disable`/断开会话 → UAC `uninstall` → 删用户目录/状态；部分失败保留文件并报告未完成项。日志最多 300 条原文保留。**安装只写用户目录，不执行包内程序；UAC 仅用于调用已验签并位于受保护目录的受管 helper 的 `install`/`uninstall`。**
- **发布流水线**：`.github/workflows/extension-release.yml`（`workflow_dispatch`，`windows-latest`）→ `extensions/virtual-lan/scripts/build-package.ps1` 构建并自测候选 zip → 签名 job（`contents: write`）用 Secret `EXT_VLAN_SIGNING_KEY` 经 `cmd/gamelink-extsign sign` 重签 `extensions/manifest.json` → 用生产公钥 `verify -in … -asset <zip>` → 先上传/更新独立 Release `ext-vlan-v1.0.0` → 再提交签名清单到 `main`（`[skip ci]`）。Secret 只出现在签名步骤 env，不打印/不入 artifact/不进命令行参数。**实际 GitHub 运行/在线下载 NOT RUN**，见 [`extensions.md`](extensions.md) §11 与 [`extensions/README.md`](../extensions/README.md)。

### 14.2 虚拟局域网控制面（服务端权威）

- **能力**：`HELLO.capabilities=["vlan"]`；`SERVER_HELLO.capabilities=["vlan"]` + `vlan` 结构（`version=1`；默认 `max_rooms_per_network=4`、`max_leases_per_room=64`、`mtu=1400`、`max_packet_size=1500`、`max_datagram_size=1200`、`max_fragments=4`、每连接入向 1000 包/s 与 4 MiB/s、每房间 5000 包/s 与 32 MiB/s）；`CAPABILITY_QUERY 0x20` 复核（旧服务端回 `UNSUPPORTED_MESSAGE` 且保持连接；未启用可回 `VLAN_UNSUPPORTED`）；服务端默认启用 VLAN，不新增端口/配置字段。
- **消息**：`0x21 VLAN_ROOM_LIST`、`0x22 CREATE`、`0x23 UPDATE`、`0x24 DELETE`、`0x25 JOIN`、`0x26 LEAVE`、`0x27 LEASE_REQUEST`；响应 `0xA1..0xA7`，成功 `data` 统一为全量 `VLANState{network_id,rooms[],leases[]}`；`EVENT_VLAN_STATE 0x48` 向该网络已绑定、在线且 HELLO 通告 `"vlan"` 的全部会话广播全量快照（无 revision，按控制流到达顺序以最后者为准）。旧客户端不发送能力、不收事件；VLAN 数据报 kind=2 对旧解码器为非法数据报而静默丢弃，旧客户端连接不变。
- **角色与全局单房间**：查询/离开任意已绑定角色（访客可只读、离开幂等 no-op）；房间建改删仅 host/admin（`CanManageVLANRooms`）；加入/租约请求/变更仅 host/admin/player（`CanJoinVLAN`），访客 `FORBIDDEN`。参与者键 `host:`+零 owner_id 或 `member:`+member_id 在全部网络全部房间同一时刻至多一个租约（`VLAN_ALREADY_JOINED`）；`VLAN_LEASE_REQUEST` 只改当前租约所在房间的 IP/模式，不换房间。
- **房间**：RFC1918 私网子网 `/16../29`、规范网络地址；自动池与可选静态范围为可用主机内闭区间、静态范围与自动池不重叠、两端同时给出；名称同网络唯一；子网同网络不重叠（`VLAN_SUBNET_CONFLICT`）；每网络 ≤ 4。更新为全量替换并**校正现有租约**（不再合法的自动/静态租约删除，合法保留）；删除房间清除其全部租约。
- **租约**：自动 = 自动池中**最小未占用 IPv4**（跳过含离线保留的全部现存租约），同一自动租约重复加入幂等；静态 = 请求 IP 在允许静态集合（未配置静态范围时为可用主机减去自动池）且未被本房间他人占用（`VLAN_IP_NOT_ALLOWED`/`VLAN_IP_CONFLICT`）；每房间租约总数 ≤ 64（含离线保留，`VLAN_LEASE_LIMIT`），自动池耗尽 `VLAN_POOL_EXHAUSTED`。租约无过期；正常断线/房主离线/服务端重启保留；`VLAN_LEAVE`/房间更新校正/删房/降级访客/踢出/删网清理。角色 admin↔player 不影响租约。
- **持久化**：状态仍 `version: 2`；`PersistedNetwork.vlan` 为可选 `{rooms[],leases[]}`，两者都空时整体省略（无 VLAN 数据的状态形状与 v0.2.4 相同）；加载严格校验房间/池/静态/租约/角色/全局单房间不变量，异常状态（如访客持有租约）拒绝启动且不覆盖原文件；成功变更先原子落盘再响应。服务端不持久化在线状态、重组缓冲、令牌桶或包计数。

### 14.3 虚拟局域网数据面（客户端核心 + 服务端 + helper）

```text
应用/游戏 ── IPv4 包 ──> Wintun "GameLink VLAN"（L3 TUN，MTU 1400，仅 IPv4）
   ── helper 校验（ParseIPv4Packet、≤max_packet_size、源 IP==租约 IP）──> IPC DATA 帧（完整 IPv4 包，有界队列）
   ── 桌面编排器 ──> client.Manager.SendVLANPacket → FragmentVLAN（≤min(1200,cap.max_datagram_size)）
   ── QUIC DATAGRAM kind=2（40 字节 VLAN 头 + 分片，msg_id 递增）──> 服务端
   ── 服务端校验/重组（有界，5s 超时）/IPv4 校验/目的分类/入向限速
         ├─ 单播：仅发给同房间该目的 IP 的在线租约持有者
         ├─ 子网广播 / 255.255.255.255 / 224.0.0.0/4 组播：同房间其他在线持租约者（不含发送者）
         └─ 其他/子网外/保留地址：丢弃（无出口）
   ── 服务端按目标重新分片 ──> 对端客户端重组/校验/按租约交付 ──> IPC DATA ──> helper 再次校验目的/来源 ──> Wintun
```

- **分片/重组**：VLAN 数据报头 40 字节（version=2、kind=2、flags/reserved=0、msg_id、frag_index/frag_count、外层 src_ip、room_id、network_id）；分片载荷 ≤ 1160 字节；每包 ≤4 片；任一片丢失整包不完整而被超时丢弃，不把部分分片交付；服务端与客户端均有界重组（默认最多 64 个未完成、5 秒超时、最旧淘汰，隔离发送者避免饥饿）；不转发不完整包、不改写内层 IPv4 首部/TTL/校验和（IP 层分片 MF/offset 原样透传）。
- **IPv4 校验**：version=4、IHL 20..60、总长度等于实际包长（20..1500）、首部校验和合法、保留标志位 0；协议载荷不解释（UDP/TCP/ICMP/IGMP 等原样透传，不生成 ICMP 错误）。源 IP 必须等于外层 `src_ip` 且等于发送者当前租约 IP，目的必须符合房间规划；违规静默丢弃并计数（不关连接、不报错）。
- **目的分类**：`255.255.255.255`、`224.0.0.0/4`（含 mDNS `224.0.0.251`、SSDP `239.255.255.250`）、房间子网广播地址 → 同房间其他在线持租约者扇出（不回发送者）；房间子网内其他单播 → 仅该 IP 当前在线租约持有者（离线不缓存/不排队）；房间网络地址、子网外任意单播（含公网、其他私网/房间、`0.0.0.0/8`、`240.0.0.0/4`、`127/8`）、IPv6 → 丢弃。跨房间/跨网络严格按 `network_id`/`room_id` 隔离；广播/组播不外泄到房间外或服务端主机网络栈。
- **helper IPC**：`\\.\pipe\GameLinkVlanHelper`，字节模式双向、`PIPE_REJECT_REMOTE_CLIENTS`、overlapped I/O；受保护 DACL 仅 `SYSTEM`/`Administrators`/登记用户 SID；一次只服务一个活动控制会话，新连接 HELLO 成功即作废旧会话并清理为干净 `disabled`。帧类型 HELLO/HELLO_ACK/REQUEST/RESPONSE/EVENT DATA；`enable`/`update_lease`/`disable`/`configure`/`status`/`ping`；`IPCLeaseConfig` 必须来自服务端权威 `VLANState`（调用者当前租约与房间；`network_id`/`room_id` 非零、MTU 576..1400、前缀 16..29、RFC1918 子网、IP 在子网内且非网络/广播地址）。helper `enable` 在 Wintun/IPv4/防火墙失败时回滚为不转发错误态（`ADAPTER_ERROR`/`FIREWALL_ERROR` 等）；管道断开、停用、卸载、服务启动清理时删除本扩展规则、关闭 TUN、移除适配器；Wintun 读错误/电源恢复/健康检查触发异步重建并上报状态事件。
- **防火墙/网络位置**：仅 `GameLink VLAN` 适配器 + Private 配置档 + 房间子网远端地址的入站 Allow 规则：`GameLink-VLAN-TCP-In`、`GameLink-VLAN-UDP-In`，默认发现规则另加 `GameLink-VLAN-mDNS-In`（UDP 5353）、`GameLink-VLAN-SSDP-In`（UDP 1900）；共 4 条（关闭发现规则时 2 条）；启用先设 Private（有界重试），失败删规则/清地址/关 TUN 并报 `FIREWALL_ERROR`。
- **有效期/运行时边界**：归 v0.2.5 `virtual-lan 1.0.0`；真实 Wintun 驱动加载/适配器创建、真实 SCM 服务/UAC/防火墙生效、双机单播/广播/组播发现、休眠恢复、真实 exe 扩展页联调均为 **NOT RUN**，须按人工清单验证。详见 [`virtual-lan.md`](virtual-lan.md) §9–§13。
