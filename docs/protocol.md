# Game Link（鸽链）协议与共享基础规范 v0.2（gamelink/2）

> 状态：**已冻结，可并行实现**（协议版本 `2`，ALPN `gamelink/2`，模块路径 `github.com/game-link/game-link`）。
>
> 本文档与 `pkg/` 下的共享 Go 包共同构成服务端、客户端核心、图形客户端、安全验证与文档之间的接口契约：
>
> - **行为、状态机、错误语义、权限矩阵**以本文档为准；
> - **JSON 字段名、定长二进制字段文本编码、帧/数据报字节布局、权限辅助函数**以 `pkg/` 代码与本文档一致为准；
> - 给 server / client / gui 的实现要点速查见 `docs/protocol-v2-notes.md`。
>
> **与 v1 不兼容（不迁移）**：`gamelink/2` 同时升级 ALPN、签名/哈希域分离标签、邀请码前缀（`GLI2`）、配置版本（2）、
> state_file 版本（2）与设备身份指纹模型。旧 `gamelink/1` 客户端在 TLS ALPN 阶段失败；旧 `GLI1` 邀请码、version=1 配置/状态文件
> 被明确拒绝。升级需重新 `init` 服务端并让客户端重新加入（详见 §11.6 与 §14）。
>
> 如需变更协议，先与 captain / architect 协调；任何破坏兼容的修改必须升级 `ProtocolVersion`、`ALPN` 或邀请码格式版本。
> 新增可选 JSON 字段（接收方忽略未知字段）属于兼容变更。
>
> **v0.2.5 增补（协议仍为 gamelink/2，不升版本）**：新增可选扩展能力查询与虚拟局域网（VLAN）扩展：`CAPABILITY_QUERY`、`VLAN_*` 控制消息、`EVENT_VLAN_STATE`、VLAN 覆盖层 QUIC DATAGRAM 编码（kind=2）、`state_file` v2 可选 `vlan` 字段与官方扩展清单验签包 `pkg/extmanifest`。它们全部是可选的：旧服务端不支持时新客户端可识别；旧客户端不发送 `"vlan"` 能力、不接收 VLAN 事件并忽略未知事件类型；既有字段/消息/默认 Limits/权限/状态公式不变。规范正文见 **§15**、[virtual-lan.md](virtual-lan.md) 与 [extensions.md](extensions.md)。
>
> **v0.2.6 增补（协议仍为 `gamelink/2`，不升版本；仅澄清权威失败关闭的 reason 兜底格式）**：自 v0.2.6 起，服务端写出权威失败响应（如 `MEMBER_JOIN`/`MEMBER_RESUME`/`HOST_AUTH`/`HELLO` 的失败响应）后会保持连接等待对端确认或至多约 1 秒的有界宽限再关闭，期间 QUIC 正常重传失败响应帧。权威失败响应后的 `CONNECTION_CLOSE` reason 形如 `<短说明>; code=<API错误码>`（例 `auth failed; code=INVITE_INVALID`、`auth failed; code=DEVICE_BANNED`），作为失败响应帧未送达时客户端按同一 API 错误码分类的兜底；**关闭码、消息与既有错误码取值/语义均不变**，旧客户端忽略后缀仍按关闭码回退，`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY` 等事件关闭 reason 不含该后缀。详见 §4.5 与 §8.2。

---

## 目录

1. [术语与总体架构](#1-术语与总体架构)
2. [传输层：QUIC + TLS 1.3 单连接](#2-传输层quic--tls-13-单连接)
3. [帧格式与长度上限](#3-帧格式与长度上限)
4. [控制连接、认证、角色与权限](#4-控制连接认证角色与权限)
5. [持久化网络、成员、资料与邀请、隧道](#5-持久化网络成员资料与邀请隧道)
6. [TCP 中继（多所有者流）](#6-tcp-中继多所有者流)
7. [UDP 中继（QUIC DATAGRAM）](#7-udp-中继quic-datagram)
8. [错误码总表](#8-错误码总表)
9. [安全要求与边界](#9-安全要求与边界)
10. [邀请码、密钥与指纹格式](#10-邀请码密钥与指纹格式)
11. [配置模型、默认值与 state_file v2](#11-配置模型默认值与-state_file-v2)
12. [仓库结构、模块与构建测试命令](#12-仓库结构模块与构建测试命令)
13. [已知限制与设计取舍](#13-已知限制与设计取舍)
14. [变更管理](#14-变更管理)
15. [可选扩展与 VLAN 能力（v0.2.5 新增）](#15-可选扩展与-vlan-能力v025-新增)

---

## 1. 术语与总体架构

| 术语 | 含义 |
|---|---|
| 中继服务端（relay） | 部署在公网服务器上的 Go 程序，监听**单个 UDP 端口**（默认 443），提供 QUIC/TLS 1.3 接入与网络内中继。 |
| 房主（host，角色 1） | 掌握「建房密钥」的主体。**每台服务端只有一个全局房主主体**（配置中的 `host_public_key`）；房主可创建/打开/删除多个持久化网络，每个网络归房主所有。房主不是成员记录。 |
| 持久化网络（network） | 由 `network_id`（128 bit 随机数，32 位 hex）标识的隔离单元。网络归房主所有，**不随房主断线而关闭**，只由房主显式 `NETWORK_DELETE` 删除；服务端通过 `state_file` 在重启后恢复。 |
| 成员（member） | 通过邀请码 `MEMBER_JOIN` 加入网络的身份记录（`member_id` 由服务端分配）。加入后初始角色恒为**访客（4）**，可由房主/管理员调整。 |
| 角色枚举 | `1` 房主 / `2` 管理员 / `3` 玩家 / `4` 访客（`protocol.Role`，JSON 整数）。房主为会话身份；管理员/玩家/访客是成员角色。 |
| 设备指纹哈希 | 客户端本地由稳定硬件/系统标识计算出的不可逆 SHA-256 哈希（`fingerprint_hash`，64 位小写 hex）。原始标识绝不上传/保存。同一网络内唯一绑定一个成员；踢出后该哈希在该网络永久拉黑。 |
| 设备身份 | 每个成员身份的设备 Ed25519 密钥对（`DeviceSeed` 仅存客户端密钥存储）；`MEMBER_RESUME` 用设备私钥签名并同时上报绑定的 `fingerprint_hash`。 |
| 昵称 / 设备名 | `nickname` 为全局可重复的展示昵称（宽度 ≤16、可清空）；`device_name` 为只读设备名（自动取计算机名或回退名）。两者实时随快照同步。 |
| 邀请码（GLI2） | 长文本 `GLI2-...`，内含服务端地址、证书指纹、`network_id`、256 bit 邀请密钥、有效期与校验和。每个可分享身份（房主/管理员/玩家）同一时刻只有一张 **active** 邀请码。 |
| 邀请记录 | 服务端保存的元数据：`invite_id`、邀请者类型/ID/角色、`key_hash`、TTL/到期、状态与失效原因。服务端**永不接触邀请密钥明文**；响应/事件只下发不含 `key_hash` 的元数据。 |
| 隧道（tunnel）/ 服务（service） | 由房主或成员（管理员/玩家）声明并**自有**的端口映射：`service_id`、名称、协议 TCP/UDP、`local_port`（所有者本机 `127.0.0.1` 目标端口）、`external_port`（其他成员回环映射端口）、所有者期望状态 `enabled`、管理员/房主锁定、玩家配额标记、访客保留标记。控制面称“隧道”，中继线格式沿用 `service_id` 字段名。 |
| 多所有者中继 | 任一网络内已认证会话（房主/管理员/玩家/访客）都可作为**请求者**访问该网络内任意**在线且非自有**的隧道；服务端按 `(network_id, service_id)` 路由到该隧道所有者的连接（房主或成员），由所有者客户端转发到其 `127.0.0.1:local_port`。 |
| 映射回环地址 | 客户端为每个导入/创建的网络分配独立 `127.77.x.y`（`127.77.0.0/16`）。对每个**非自有且在线**的隧道，在 `127.77.x.y:external_port` 上监听 TCP 或 UDP。 |

数据流（ASCII 示意，多所有者）：

```text
请求者本机游戏（任意角色，含房主访问成员隧道）
   ──TCP/UDP──▶ 127.77.x.y:external_port（请求者客户端对非自有在线隧道的回环映射）
                    │  QUIC 连接（控制流 + TCP 中继流 + UDP DATAGRAM）
                    ▼
              中继服务端（只按 network_id + service_id 路由到该隧道的所有者连接，不访问玩家局域网）
                    │  QUIC 连接（服务端向所有者连接发起流 / 发送数据报）
                    ▼
隧道所有者客户端（房主或成员；接受服务端发起的中继）
   ──TCP/UDP──▶ 127.0.0.1:local_port（所有者本地游戏/服务）
```

关键约束：

- 服务端**从不**主动连接玩家网络或游戏端口；它只在两条已认证 QUIC 连接之间转发字节/数据报，且只在同一网络内路由。
- 中继仅允许 `127.0.0.1` 作为本地目标：`local_port` 只是端口，客户端**只**拨号/发送到自己登记的 `127.0.0.1:local_port`；协议中不存在任意目标地址字段。
- 每条连接：成员会话绑定**一个**网络；房主会话可创建/打开**多个**网络（每个网络的绑定相互独立）。房主连接与成员连接**同样**既可作请求者、也可作其自有隧道的所有者。
- **请求者不得请求自己拥有的隧道**（自有本地服务直接访问，不经中继）；否则 TCP 重置 `RelayErrForbidden`，UDP 无法匹配所有者路由而丢弃。
- 房主离线：`host.online=false`，房主自有隧道离线；网络、成员、邀请记录、成员自有隧道保持有效，成员在线隧道仍可被其他成员访问。房主重新 `NETWORK_OPEN` 后恢复。
- 邀请码只决定“能加入网络并成为访客”；角色、建隧道、分享邀请码、锁定等能力全部由服务端按当前角色强制。

---

## 2. 传输层：QUIC + TLS 1.3 单连接

### 2.1 连接与 ALPN

- 传输协议：QUIC（RFC 9000/9001/9002），**必须**启用 QUIC DATAGRAM（RFC 9221，UDP 中继必需）。
- TLS：**仅 TLS 1.3**；ALPN 唯一允许值 `gamelink/2`（`protocol.ALPN`）。服务端不提供 `gamelink/1` 回退；旧客户端在握手阶段直接失败。
- 每个客户端与服务器之间只有**一条** QUIC 连接承载控制流、全部中继流与数据报（断线重连建立新连接）。
- 服务端不要求 TLS 客户端证书；身份认证全部在应用层完成（§4）。
- 服务端与客户端都**禁用单向流**（`MaxIncomingUniStreams = -1`）；任何单向流视为协议违规。

### 2.2 服务端证书与指纹固定

- 服务端证书为自签名 **Ed25519** X.509（`gamelink-server init` 生成，有效期 10 年）；PEM 写入 `cert_file`/`key_file`（PKCS#8 `PRIVATE KEY`）；`pkg/transport` 提供生成/加载函数。
- **证书指纹** `Fingerprint = SHA-256(叶子证书 DER)`（32 字节，64 位小写 hex）。`init` 应打印该指纹；邀请码内嵌该指纹。
- 客户端**不使用**系统 CA、不校验证书有效期/主机名，唯一信任锚是固定指纹：
  - `transport.ClientTLSConfig(pinned)`：握手时以常量时间比较 `SHA-256(peer rawCerts[0])` 与 `pinned`，不一致中止并返回 `ErrFingerprintMismatch`；零指纹拒绝拨号。
  - 成员：指纹来自邀请码（`invite.CertFingerprint`），首次连接即固定。
  - 房主首次连接某服务器（TOFU）：`HostProfile.ServerFingerprint` 为零时用 `transport.TOFUTLSConfig(onPresent)` 捕获指纹，用户确认与服务端 `init` 输出一致后再持久化；**确认前不得发送建房密钥或任何敏感数据**。之后一律 `ClientTLSConfig(pinned)`；指纹变化必须报错，不得静默接受。

### 2.3 流与数据报的用途

| QUIC 对象 | 发起方 | 用途 |
|---|---|---|
| 双向流 #0（控制流） | 客户端打开，**必须是客户端打开的第一条双向流** | 控制帧（§3–§5）：请求/响应/事件。 |
| 客户端发起的其余双向流 | 房主或成员（任一已绑定网络、非隧道所有者的会话） | 每个被中继的 TCP 连接一条（§6）；首帧必须是 `STREAM_HELLO`。 |
| 服务端发起的双向流 | 服务端 → 任一作为**隧道所有者**的连接（房主或成员） | 每个被中继的 TCP 连接一条（§6）；首帧 `STREAM_HELLO`。 |
| QUIC DATAGRAM | 双方（认证并绑定网络后） | 仅承载 UDP 中继分片（§7）；未认证/未绑定连接收到的数据报一律丢弃。 |

### 2.4 推荐的 QUIC 参数（`pkg/transport` 已固化）

| 参数 | 值 | 说明 |
|---|---|---|
| `HandshakeIdleTimeout` | 5 s | 握手空闲超时。 |
| `MaxIdleTimeout` | 30 s | 连接最大空闲；两端取较小值。 |
| `KeepAlivePeriod` | 10 s | QUIC PING 保活（应用层另可用 `PING` 测 RTT）。 |
| `AuthTimeout`（服务端） | 15 s（推荐） | 连接建立后超过该时间仍未完成认证，服务端以 `ConnErrAuthFailed` 关闭。 |
| `EnableDatagrams` | `true` | 两端必须一致，否则 UDP 中继不可用。 |
| `MaxIncomingStreams`（服务端） | `limits.max_relay_streams_per_conn + 4` | 允许客户端作为请求者打开的控制/中继流；超出应用层上限的流由服务端重置。房主/成员连接同一规则。 |
| `MaxIncomingStreams`（客户端） | `protocol.HardMaxRelayStreamsPerOwner + 4`（4100） | 允许服务端向任一作为所有者的连接发起的流；实际并发受通告的 `limits.max_relay_streams_per_owner` 限制。 |
| `MaxIncomingUniStreams` | `-1` | 禁止单向流。 |

重连建议：普通断开后指数退避重连（0.5 s 起、乘 2、上限 10 s、随机抖动）。收到
`ConnErrKicked`、`ConnErrNetworkDeleted`、`ConnErrAuthFailed`（认证失败）时停止自动重连；
`ConnErrGoingAway{reason:"replaced"}` 表示同一身份已在别处上线或房主绑定被接管，旧连接停止重连。

---

## 3. 帧格式与长度上限

### 3.1 线上格式（网络字节序 / 大端）

```text
偏移  大小  字段      说明
0     1     type      uint8 消息类型（§3.2）
1     1     flags     必须为 0
2     2     reserved  必须为 0
4     4     length    uint32 载荷字节数（不含 8 字节帧头）
8     N     payload   N = length；控制帧/前导帧为 UTF-8 JSON
```

- `flags`/`reserved` 非零、长度超限、JSON 非法均属违规：控制流以 `ConnErrProtocolError` 关闭；中继流前导非法重置该流（§6）。
- 读取超限帧时**不得**先分配载荷内存（`ReadFrame` 已保证，按上下文上限检查后才分配）。
- 一条控制流上帧顺序严格按写入顺序到达；`FrameWriter` 保护并发写（响应与事件共用控制流时必须使用）。

### 3.2 类型编码空间

| 范围 | 方向 | 用途 |
|---|---|---|
| `0x01–0x3F` | 客户端 → 服务端 | 请求 |
| `0x40–0x7F` | 服务端 → 客户端 | 事件（仅控制流） |
| `0x81–0xBF` | 服务端 → 客户端 | 响应；**响应类型 = 请求类型 \| 0x80** |
| `0xC0–0xCF` | 仅中继流首帧 | `STREAM_HELLO = 0xC0` |

| 类型 | 值 | 方向/角色 | 名称 |
|---|---|---|---|
| 请求 | `0x01` | C→S | `HELLO` |
| 请求 | `0x02` | C→S（房主认证） | `HOST_AUTH` |
| 请求 | `0x03` | C→S（新成员首次加入） | `MEMBER_JOIN` |
| 请求 | `0x04` | C→S（成员恢复） | `MEMBER_RESUME` |
| 请求 | `0x05` | C→S（房主） | `NETWORK_CREATE` |
| 请求 | `0x06` | C→S（房主） | `NETWORK_OPEN` |
| 请求 | `0x07` | C→S（房主） | `NETWORK_DELETE` |
| 请求 | `0x08` | C→S（房主/成员） | `NETWORK_GET` |
| 请求 | `0x09` | C→S（房主/成员） | `PROFILE_UPDATE` |
| 请求 | `0x0A` | C→S（房主/管理员） | `MEMBER_SET_ROLE` |
| 请求 | `0x0B` | C→S（房主/管理员） | `MEMBER_KICK` |
| 请求 | `0x0C` | C→S（房主/管理员/玩家） | `INVITE_CREATE` |
| 请求 | `0x0D` | C→S（按权限） | `INVITE_REVOKE` |
| 请求 | `0x0E` | C→S（按权限过滤） | `INVITE_LIST` |
| 请求 | `0x0F` | C→S（房主/管理员/玩家） | `TUNNEL_CREATE` |
| 请求 | `0x10` | C→S（所有者） | `TUNNEL_UPDATE` |
| 请求 | `0x11` | C→S（所有者） | `TUNNEL_SET_ENABLED` |
| 请求 | `0x12` | C→S（所有者/房主/管理员按权限） | `TUNNEL_DELETE` |
| 请求 | `0x13` | C→S（房主/管理员） | `TUNNEL_LOCK` |
| 请求 | `0x14` | C→S（房主/管理员） | `TUNNEL_UNLOCK` |
| 请求 | `0x1F` | C→S（任意阶段，HELLO 之后） | `PING` |
| 请求 | `0x20` | C→S（已认证；v0.2.5 可选） | `CAPABILITY_QUERY` |
| 请求 | `0x21` | C→S（已绑定；v0.2.5 可选 VLAN） | `VLAN_ROOM_LIST` |
| 请求 | `0x22` | C→S（房主/管理员；可选 VLAN） | `VLAN_ROOM_CREATE` |
| 请求 | `0x23` | C→S（房主/管理员；可选 VLAN） | `VLAN_ROOM_UPDATE` |
| 请求 | `0x24` | C→S（房主/管理员；可选 VLAN） | `VLAN_ROOM_DELETE` |
| 请求 | `0x25` | C→S（房主/管理员/玩家；可选 VLAN） | `VLAN_JOIN` |
| 请求 | `0x26` | C→S（任意已绑定角色；可选 VLAN） | `VLAN_LEAVE` |
| 请求 | `0x27` | C→S（已加入的非访客；可选 VLAN） | `VLAN_LEASE_REQUEST` |
| 事件 | `0x41` | S→C | `EVENT_NETWORK_STATE` |
| 事件 | `0x42` | S→C | `EVENT_KICKED` |
| 事件 | `0x44` | S→C | `EVENT_GOING_AWAY` |
| 事件 | `0x45` | S→C | `EVENT_NETWORK_DELETED` |
| 事件 | `0x46` | S→C | `EVENT_HOST_PRESENCE` |
| 事件 | `0x47` | S→C | `EVENT_INVITE_STATE` |
| 事件 | `0x48` | S→C（仅 HELLO 通告 `"vlan"` 的已绑定在线会话；v0.2.5 可选） | `EVENT_VLAN_STATE` |
| 中继前导 | `0xC0` | 中继流首帧 | `STREAM_HELLO` |

响应类型仍为请求类型 `| 0x80`：`CAPABILITY_QUERY`→`0xA0`，`VLAN_ROOM_LIST/CREATE/UPDATE/DELETE/JOIN/LEAVE/LEASE_REQUEST`→`0xA1..0xA7`。旧服务端对未知请求类型返回 `UNSUPPORTED_MESSAGE` 并保持连接（新客户端据此识别“不支持”）。

### 3.3 载荷上限（按上下文）

| 上下文 | 最大载荷（不含 8 字节帧头） | 常量 |
|---|---|---|
| 认证完成前的一切帧（`HELLO`、`HOST_AUTH`、`MEMBER_JOIN`、`MEMBER_RESUME`、认证前 `PING` 及响应） | 4096 字节 | `protocol.MaxPreAuthPayload` |
| 认证后的控制流帧（服务端通告 `limits.max_control_payload`） | 默认 131072（128 KiB）；配置允许 65536..1048576；硬上限 1048576（1 MiB） | `protocol.MaxControlPayload`（硬上限） |
| 中继流首帧 `STREAM_HELLO` | 1024 字节 | `protocol.MaxStreamPreamblePayload` |
| 单个 QUIC DATAGRAM 应用载荷（含 40 字节头） | 1200 字节（或通告的 `limits.max_datagram_size`，更小） | `protocol.MaxRelayDatagramSize` |
| VLAN 覆盖层 QUIC DATAGRAM 应用载荷（含 40 字节 VLAN 头） | 同上：`min(1200, limits.max_datagram_size)`（v0.2.5 可选，kind=2，见 §15.5） | `protocol.MaxVLANDatagramSize` |

- 为什么控制帧硬上限升至 1 MiB：v2 快照含成员昵称（≤128 UTF-8 字节）、设备名与多所有者隧道；JSON 对 `<`/`>`/`&` 等字符转义后最坏体积在硬上限资源量级（256 成员 + 128 隧道）约 0.5 MiB，故硬上限取 1 MiB；默认 128 KiB 足以容纳默认上限（32 成员 + 32 隧道）的最坏转义快照。`max_control_payload` 配置范围为 **65536..1048576**，默认 128 KiB；服务端必须先保证通告值足以装下其资源上限内的最坏快照与邀请列表（默认值已保证）。
- 邀请列表/事件体积：每网络最多保留 `MaxInviteRecordsPerNetwork = 128` 条邀请元数据（§5.5），全量 JSON < 64 KiB，必能装入任何合法的 `max_control_payload`（≥65536）。
- 超限处理：控制流 → `ConnErrProtocolError`；中继流前导 → 重置该流（`RelayErrProtocolError`）；UDP 数据报超限/非法 → 静默丢弃。
- 控制流硬上限仍为 1 MiB、默认 128 KiB；VLAN 全量快照（4 房间 × 64 租约最坏 JSON ≈ 62 KiB）保证 < 65536（`max_control_payload` 最小允许值），见 `pkg/protocol` 的 `TestVLANStateMaxSnapshotFitsMinControlPayload`。

### 3.4 JSON 约定

- 编码 UTF-8；字段名为小写下划线；`omitempty` 字段在零值时省略（如 `nickname` 为空、`lock` 为 nil、`quota_disabled=false`、`guest_retained=false`、`invalid_reason` 为空）。
- **所有定长二进制字段**在 JSON 中均为**小写十六进制字符串**（无前缀）：`NetworkID`/`MemberID`/`InviteID`（32 字符）、`ServiceID`（16）、`Fingerprint`（64）、`DeviceFingerprintHash`（64）、`InviteKey`/`InviteKeyHash`/`Nonce`/`PublicKey`/`DeviceSeed`（64）、`Signature`（128）。解码可接受大写，输出必须小写。
- **角色 `Role` 是 JSON 整数**（1..4），不是字符串。
- 时间戳为 Unix **秒**（`int64`），服务端时钟权威（`server_time`）。
- 接收方**必须忽略未知字段**；未知事件/响应类型客户端应忽略。
- 非法十六进制、长度不符、JSON 类型错误 → `BAD_REQUEST`（认证请求失败则随后关闭连接），不得导致进程崩溃。
- 示例中 `<...>` 为占位符；本文档所有地址、密钥、ID 均为合成测试数据。

---

## 4. 控制连接、认证、角色与权限

### 4.1 控制流建立与请求模型

1. 客户端 QUIC 握手后**立即**打开第一条双向流作为控制流，首帧必须是 `HELLO`。
2. 服务端 `AcceptStream` 得到的第一条客户端双向流即控制流；首帧非 `HELLO` → `ConnErrProtocolError` 关闭。
3. 所有请求带 `id`（`uint64`，**非零**、同一连接唯一，推荐从 1 递增）。响应原样回显 `id`。
4. 客户端可在同一控制流流水线发多个请求；服务端按 `id` 关联，但同一网络的变更必须串行化处理。多网络房主连接的请求按其 `network_id` 对应网络串行化。
5. 事件无 `id`，与响应共用控制流，可穿插到达；客户端读循环按帧类型分发。
6. 服务端**不会**在控制流上发送请求类型帧；客户端收到 `0x01–0x3F` 视为协议违规并关闭连接。
7. 客户端不得在认证前发送 `NETWORK_*`/`PROFILE_UPDATE`/成员/邀请/隧道类请求（`NOT_AUTHENTICATED`）。
8. **连接身份（认证后固定不变）**：
   - `HOST_AUTH` 成功 → **房主会话**：初始不绑定任何网络；通过 `NETWORK_CREATE`/`NETWORK_OPEN` 逐个绑定（可多个）；`NETWORK_DELETE` 解除该绑定。
   - `MEMBER_JOIN`/`MEMBER_RESUME` 成功 → **成员会话**：绑定该成员所在的一个网络，角色取成员记录**当前角色**（2/3/4）。
   - 认证成功后再次发送 `HOST_AUTH`/`MEMBER_JOIN`/`MEMBER_RESUME` → `ALREADY_AUTHENTICATED`（不改变现有身份）。

### 4.2 响应信封

响应帧类型 = 请求类型 `| 0x80`，载荷：

```json
{"id":7,"ok":true,"data":{ ... }}
{"id":7,"ok":false,"error":{"code":"TUNNEL_LOCKED","message":"隧道已被管理员锁定","retry_after_ms":0}}
```

- `data` 仅成功时出现；`error` 仅失败时出现（`retry_after_ms` 仅 `RATE_LIMITED` 等场景可选）。
- `error.code` 取值见 §8.1；`message` 仅供展示/日志，客户端**不得**依赖文本做逻辑判断。
- Go：`protocol.OKFrame(reqType, id, data)`、`ErrorFrame`/`ErrorResponseFrame`、`ParseResponse`、`resp.DecodeData(&dst)` / `DataAs[T](resp)`。
- 助手：请求载荷超 `MaxControlPayload` 时 `RequestFrame` 返回 `ErrFrameTooLarge`；成功响应 `data` 为 nil 时省略 `data`。

### 4.3 `HELLO`（0x01）与 `SERVER_HELLO`

客户端请求（认证前 ≤ 4096 字节）：

```json
{"id":1,"protocol":2,"client_name":"desktop","client_version":"0.2.0","platform":"windows","role":"host"}
```

`protocol` 应携带 `2`；`client_name/client_version/platform/role`（`role` 为 `host`/`member` 提示）仅用于日志/展示，不得用于授权。

服务端成功响应 `data`（`ServerHelloData`）：

```json
{
  "protocol": 2,
  "nonce": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
  "server_time": 1800000000,
  "server_name": "Game Link Relay",
  "limits": {
    "max_networks": 16, "max_tunnels_per_network": 32, "max_members_per_network": 32,
    "max_relay_streams_per_conn": 128, "max_relay_streams_per_owner": 1024,
    "max_udp_flows_per_conn": 64, "max_udp_routes_per_owner": 2048,
    "max_control_payload": 131072, "max_datagram_size": 1200, "udp_flow_idle_seconds": 60
  }
}
```

规则：

- 每连接新生成 256 bit 随机 `nonce`（不得全零/可预测），仅本连接有效，用于本连接认证挑战。
- `server_time` 为服务端当前 Unix 秒；`limits` 为生效资源上限（必须通过 `Limits.Validate()`，§11.2）。
- 若 `HELLO.protocol` 非 0 且不等于 2 → 响应 `ok=false, error.code=UNSUPPORTED_VERSION`，随后 `ConnErrProtocolError` 关闭连接。
- 客户端必须检查 `data.protocol == 2`；不符时按不兼容断开。
- `HELLO` 之后认证前只接受 `HOST_AUTH`/`MEMBER_JOIN`/`MEMBER_RESUME`/`PING`；重复 `HELLO` → `ConnErrProtocolError`。
- 连接建立后 `AuthTimeout`（推荐 15 s）内未认证 → `ConnErrAuthFailed` 关闭。

**`PING`（0x1F）**：`HELLO` 之后任意阶段（认证前/后）均可发送；认证前受 `MaxPreAuthPayload`（4096）限制。
请求 `{"id":10,"client_time":1800000000}`（`client_time` 可选，仅供 RTT 展示）；成功响应 `data`：`{"server_time":1800000001}`（`PingData`）。`PING` 不改变认证状态/网络状态，不计入业务限流滥用；仍受控制请求速率的总量保护。

### 4.4 房主认证 `HOST_AUTH`（0x02）

- 服务端配置保存房主公钥 `host_public_key`（= 建房密钥按 v2 标签派生的公钥，§10.1）；服务端不保存建房密钥明文/私钥。
- 客户端由建房密钥派生 Ed25519 密钥对，对 `SERVER_HELLO.nonce` 签名：

```text
HostAuthSigningInput = ASCII("gamelink/v2/host-auth\n") || nonce[32]
signature            = Ed25519_Sign(host_private_key, HostAuthSigningInput)
```

请求：`{"id":2,"signature":"<128 位 hex Ed25519 签名>"}`

成功 `data`：`{"server_time":1800000000,"host_key_id":"0123456789abcdef"}`（`host_key_id` 可选，16 位 hex，仅展示）。

失败：

- 签名错误/格式错误/公钥不匹配 → `UNAUTHORIZED`，记录按 IP 认证失败计数，响应后 `ConnErrAuthFailed` 关闭。
- 已验证其他身份后再次认证 → `ALREADY_AUTHENTICATED`（不改变现有身份）。
- 成功后会话为房主；`HOST_AUTH` 本身不创建/打开网络，随后用 `NETWORK_CREATE`/`NETWORK_OPEN`。
- Go：`DeriveHostKeyPair(raw)`、`SignHostAuth(priv, nonce)`、`VerifyHostAuth(pub, nonce, sig)`、`HostKeyID(pub)`。

### 4.5 成员：`MEMBER_JOIN`（0x03）、`MEMBER_RESUME`（0x04）、设备指纹

#### 4.5.1 首次加入 `MEMBER_JOIN`（必须已 `HELLO` 且未认证）

```json
{
  "id": 2,
  "network_id": "00112233445566778899aabbccddeeff",
  "invite_key": "<64 位 hex，邀请码中的 256 bit 邀请密钥明文>",
  "device_public_key": "<64 位 hex Ed25519 设备公钥>",
  "fingerprint_hash": "<64 位 hex 设备指纹哈希 = HashDeviceFingerprint(...)>",
  "device_name": "我的电脑",
  "nickname": "小明"
}
```

服务端校验（顺序即规范顺序）：

1. 速率限制（按 IP join 尝试/认证失败计数）→ `RATE_LIMITED`。
2. 字段校验：`network_id`、`invite_key`、`device_public_key`、`fingerprint_hash` 非零；`device_name` 为合法名称（`ValidName`，§5.0）；`nickname` 经 `NormalizeNickname` 后 `ValidateNickname`（空合法）→ 否则 `BAD_REQUEST`。**不持久化/不记录 `/` 邀请密钥明文**。
3. 网络存在 → 否则 `NETWORK_NOT_FOUND`（含被房主删除的网络）。
4. 该网络永久拉黑集合包含 `fingerprint_hash`（常量时间比较）→ `DEVICE_BANNED`（**即使持有新邀请码**也拒绝）。
5. 按 `InviteKey.Hash()`（v2 域分离，§10.3）在该网络邀请记录中查找（常量时间比较），要求：
   - 存在 `key_hash` 相同且**存储状态为 `active`** 的记录（被替换/撤销/失效或未创建 → `INVITE_INVALID`）；
   - 邀请者仍有效：`inviter_type="host"` → 恒有效；`inviter_type="member"` → 该成员仍存在且**当前角色 == `inviter_role`**（管理员/玩家；记录因角色变更会被立即置为 `invalid`，此处为纵深校验，不满足 → `INVITE_INVALID`）；
   - `ttl_seconds` 对 `inviter_role` 合法且 `expires_at` 一致（服务端不变量）。
6. 未过期：`expires_at == 0 || now < expires_at` → 否则 `INVITE_EXPIRED`（`now >= expires_at` 即过期；过期只阻止新加入）。
7. 同网络已有成员（在线或离线）绑定同一 `fingerprint_hash` → `FINGERPRINT_IN_USE`（即使旧成员离线；须先被管理员/房主踢出——踢出会永久拉黑该指纹，因此被踢设备不能凭同指纹重新加入）。
8. 成员记录数（含离线成员，不含房主与封禁集合）< `limits.max_members_per_network` → 否则 `MEMBER_LIMIT`。

成功（原子）：

- 服务端分配随机 `member_id`（128 bit，网络内唯一）；创建成员记录：
  `{member_id, role: 4(访客), device_public_key, fingerprint_hash, device_name(trim 校验后的值), nickname(规范化后，可为空), joined_at: now, last_seen_at: now, online: true}`。
  **任何邀请码加入的成员初始角色恒为访客（4）**；邀请者角色不传递、不可通过邀请码指定角色。
- 会话绑定该网络与 `member_id`，角色为 4；响应 `data` 为 `MemberAuthData{member_id, role: 4, network}`。
- 若该网络当前有在线成员/房主：`revision++`（新成员可见）、`updated_at=now`，向所有已绑定在线会话（含新成员，不含刚加入前尚未绑定者）广播 `EVENT_NETWORK_STATE`；新成员自身通过响应拿到快照。响应与事件可能针对同一 revision 各到达一次，幂等。
- 房主离线时仍可凭有效邀请加入（网络持久存在）；新访客看到 `host.online=false`，其自身无建隧道/分享权限。

失败处理：`MEMBER_JOIN` 失败响应后服务端以 `ConnErrAuthFailed` 关闭连接（`RATE_LIMITED` 可用 `ConnErrRateLimited`）；客户端重试须新建连接。**v0.2.6 澄清**：服务端写出权威失败响应帧后保持连接等待对端确认（生产客户端读完 `APIError` 即确认）或至多默认 `1s`（`server.DefaultFailCloseGrace`，可通过 `Options.FailCloseGrace` 调整，`Shutdown` 可提前唤醒）的有界宽限，再按上述关闭码关闭；宽限期间 QUIC 正常重传失败响应帧，避免丢包/短冲刷窗口使失败码丢失。该类权威失败关闭的 reason 形如 `auth failed; code=<APIError.code>`（如 `auth failed; code=INVITE_INVALID`），作为失败响应帧未送达时的兜底（§8.2）；关闭码、消息与帧内错误码取值/语义均不变。

#### 4.5.2 恢复会话 `MEMBER_RESUME`（不依赖邀请码）

```json
{
  "id": 3,
  "network_id": "00112233445566778899aabbccddeeff",
  "member_id": "3132333435363738393a3b3c3d3e3f40",
  "fingerprint_hash": "<64 位 hex>",
  "signature": "<128 位 hex Ed25519 签名>"
}
```

```text
MemberResumeSigningInput = ASCII("gamelink/v2/member-resume\n") || nonce[32] || network_id[16] || member_id[16]
signature                = Ed25519_Sign(device_private_key, MemberResumeSigningInput)
```

服务端校验（顺序）：

1. 速率限制 → `RATE_LIMITED`。
2. 字段：`network_id`/`member_id`/`fingerprint_hash` 非零 → 否则 `BAD_REQUEST`。
3. 网络存在 → 否则 `NETWORK_NOT_FOUND`。
4. `fingerprint_hash` 在该网络永久拉黑集合中 → `DEVICE_BANNED`（被踢成员恢复即此错误）。
5. 该网络的 `(member_id)` 成员记录存在 → 否则 `MEMBER_NOT_FOUND`（含已被踢出且换了指纹的情况）。
6. 记录绑定的 `fingerprint_hash` 与上报值常量时间相等 → 否则 `FINGERPRINT_MISMATCH`（本地硬件指纹变化不会自动关联旧成员）。
7. 用登记的设备公钥验证签名（`VerifyMemberResume`）→ 否则 `UNAUTHORIZED`。
8. 成功：若该成员已在另一连接在线 → **新连接接管**：旧连接移除绑定，服务端向旧连接发送 `EVENT_GOING_AWAY{reason:"replaced"}` 后以 `ConnErrGoingAway` 关闭；旧连接的活动请求者流/路由与所有侧流/路由回收；新连接成为该成员及其全部隧道的所有者绑定。成员保持 `online=true`，`last_seen_at=now`；按“可见字段实际变化”规则，若 `last_seen_at` 等快照字段因此变化则 `revision++` 并广播 `EVENT_NETWORK_STATE`（同一秒内重连且字段未变时可不递增）；响应 `MemberAuthData{member_id, role: 记录当前角色(2/3/4), network}`。房主离线不影响成员恢复；成员自有隧道在该成员绑定后即可用。
- 失败响应后以 `ConnErrAuthFailed` 关闭连接。**v0.2.6 澄清**：与 `MEMBER_JOIN` 相同，服务端写出权威失败响应帧后保持连接等待对端确认或至多默认 `1s` 的有界宽限（期间 QUIC 重传），再以 `ConnErrAuthFailed` 关闭；该类失败关闭的 reason 形如 `auth failed; code=<APIError.code>`（如 `auth failed; code=DEVICE_BANNED`、`auth failed; code=UNAUTHORIZED`），仅作失败响应帧未送达时的兜底（§8.2），关闭码与帧内错误码取值/语义不变。

#### 4.5.3 设备身份、指纹变化与客户端规则

- 客户端设备密钥：`protocol.GenerateDeviceSeed()` → 32 字节种子（敏感，存 DPAPI/密钥存储）；`seed.PublicKey()`、`seed.PrivateKey()`。每个成员网络一个设备种子（同一客户端加入多个网络各有独立成员身份与种子）；同一网络旧设备种子/本地成员凭据在指纹变化或被踢/网络删除后作废。
- 指纹哈希：客户端采集稳定设备标识（Windows 示例：MachineGuid + 主板/SMBIOS UUID 等）并按 `HashDeviceFingerprint(parts...)` 计算（§10.6）；**原始标识仅本地读取，不上送、不写入配置/日志/服务端**。非 Windows 允许仅测试用的确定性合成回退；协议/服务端无法验证硬件真实性（须在安全文档披露为可伪造边界）。
- 本地指纹变化：客户端把加入时上传的 `fingerprint_hash` 缓存在本机档案；每次连接前重新计算并与缓存比对。不一致时**自动作废本地旧成员凭据**（清除该网络的 `member_id`/`member_role`/`fingerprint_hash` 与设备种子，停止自动重连，提示需要新邀请码以新设备身份加入）；旧服务端成员记录保持离线/保留，由管理员或房主踢出（踢出同时永久拉黑旧指纹并删除其隧道）。客户端不得拿旧 `member_id` + 新指纹自动 `MEMBER_RESUME` 或自动改绑。
- 一个成员身份绑定一个设备公钥 + 一个指纹哈希，成员存续期间不可更改；同一设备指纹在同一网络至多一个成员记录（在线/离线均算）；同一指纹可在不同网络各自拥有独立成员身份。
- 被踢/`DEVICE_BANNED`/网络删除：客户端进入终态，停止自动重连；不自动用旧邀请码重新加入（同指纹被永久拉黑，新邀请码也会 `DEVICE_BANNED`）。

### 4.6 角色枚举、权限矩阵与辅助函数

角色枚举（`protocol.Role`，JSON 整数）：`1` 房主 `2` 管理员 `3` 玩家 `4` 访客；`0`/其它值非法。

| 能力 / 请求 | 房主（1） | 管理员（2） | 玩家（3） | 访客（4） |
|---|---|---|---|---|
| `NETWORK_CREATE` / `NETWORK_OPEN` / `NETWORK_DELETE` | 允许 | `FORBIDDEN` | `FORBIDDEN` | `FORBIDDEN` |
| `NETWORK_GET` / 接收 `EVENT_NETWORK_STATE` | 仅本连接已 `OPEN`/`CREATE` 的网络 | 本网络 | 本网络 | 本网络 |
| `PROFILE_UPDATE` | 更新宿主资料（须已绑定该网络） | 更新自己 | 更新自己 | 更新自己 |
| `MEMBER_SET_ROLE` | 任意成员 → 2/3/4 | 仅 玩家↔访客 | `FORBIDDEN` | `FORBIDDEN` |
| `MEMBER_KICK` | 任意成员（管理员/玩家/访客） | 仅玩家/访客 | `FORBIDDEN` | `FORBIDDEN` |
| `INVITE_CREATE`（创建/替换自己的邀请码） | 允许；TTL ∈ {0,86400,259200,604800} | 允许；同左 | 允许；TTL **固定 600** | `FORBIDDEN` |
| `INVITE_LIST` 可见记录 | 全部记录（含被踢邀请者历史） | 自己创建的 + 当前角色为玩家/访客的成员所创建的 | 仅自己创建的 | 仅自己创建的 |
| `INVITE_REVOKE` | 任意记录 | 自己 + 当前玩家/访客成员的记录 | 仅自己的记录 | 仅自己的记录 |
| `TUNNEL_CREATE` | 允许（网络总上限内） | 允许（网络总上限内） | 允许（网络总上限内且自有声明 ≤2） | `FORBIDDEN` |
| `TUNNEL_UPDATE`（改参数） | 仅自己的（非访客保留） | 仅自己的（非访客保留） | 仅自己的（非访客保留） | `TUNNEL_RETAINED`（仅可删除） |
| `TUNNEL_SET_ENABLED` | 仅自己的 | 仅自己的 | 仅自己的（受配额/锁） | `TUNNEL_RETAINED`（保留隧道仅可删除，不可启停/改参数） |
| `TUNNEL_DELETE` | 任意隧道 | 自己的 + 玩家/访客拥有的隧道 | 仅自己的 | 仅自己的（保留隧道） |
| `TUNNEL_LOCK`（禁用他人隧道） | 管理员/玩家拥有的隧道 → `host` 级锁 | 玩家拥有的隧道 → `admin` 级锁 | `FORBIDDEN` | `FORBIDDEN` |
| `TUNNEL_UNLOCK` | 任意级别（admin 与 host） | 仅 `admin` 级 | `FORBIDDEN` | `FORBIDDEN` |
| 中继请求（TCP/UDP）任意在线非自有隧道 | 允许（须该网络已打开） | 允许 | 允许 | 允许 |
| 作为自有隧道所有者接受服务端发起的中继 | 允许 | 允许 | 允许 | 保留隧道不可路由（无中继） |

- 角色检查全部在**服务端**基于成员记录**当前角色**执行（角色变更实时生效；旧会话不缓存授权）；客户端按同一套规则预检/隐藏 UI，但服务端拒绝越权时返回相应错误码且**不执行**任何动作。
- 共享权限辅助（`pkg/protocol/roles.go`，server/client/qa 共用）：
  `InviteTTLAllowed`、`CanCreateNetwork`、`CanCreateInvite`、`CanCreateTunnel`、`CanEditTunnel`、`CanManageRole`、`CanKickMember`、`CanSeeInvite`、`CanDeleteTunnel`、`CanLockTunnel`、`CanUnlockLevel`、`CanCreateNetwork`。`CanEditTunnel`/`CanDeleteTunnel`/`CanLockTunnel` 的参数语义见函数注释。
- 通用请求分类（认证后）：

| 请求 | 房主会话 | 成员会话（角色 r） |
|---|---|---|
| `NETWORK_CREATE`/`OPEN`/`DELETE` | 允许（`OPEN`/`DELETE` 只针对已存在网络；`DELETE` 须本连接已绑定，否则 `NETWORK_NOT_FOUND`） | `FORBIDDEN` |
| 其它带 `network_id` 的请求 | `network_id` 必须已在本连接 `CREATE`/`OPEN` 绑定，否则 `NETWORK_NOT_FOUND` | `network_id` 必须等于会话绑定网络，否则 `FORBIDDEN` |
| 成员/邀请/隧道/资料类 | 按房主权限；`actor_id` 无（owner_type=`host`） | 按上表当前角色；owner/member 身份为会话 `member_id` |
| `HOST_AUTH`/`MEMBER_JOIN`/`MEMBER_RESUME`（再次） | `ALREADY_AUTHENTICATED` | `ALREADY_AUTHENTICATED` |
| 未知请求 `0x01–0x3F` | `UNSUPPORTED_MESSAGE`（能解析 `id` 时回显） | 同左 |
| 认证前发送非 `HELLO`/认证/`PING` 请求 | `NOT_AUTHENTICATED` | — |

- 已知请求类型但载荷 JSON 非法或 `id == 0`：`BAD_REQUEST`（`id` 能解析则回显，否则 0），不执行动作；同一连接累计 3 次畸形请求后服务端可 `ConnErrProtocolError` 关闭。
- 帧头 flags/reserved 非零、长度超限：立即 `ConnErrProtocolError` 关闭（无法安全重同步）。
- 客户端在控制流上发送事件/响应/中继前导类型（`0x40–0x7F`、`0x81–0xCF`）→ `ConnErrProtocolError`。
- 角色不允许的请求：返回错误响应且不执行任何动作；重复滥用可按限流处理或关连接，不得影响其他连接。

---

## 5. 持久化网络、成员、资料与邀请、隧道

> 所有定长 ID/哈希/签名示例均为十六进制字符串；结构体与 JSON tag 定义见 `pkg/protocol/messages.go`，字段与下文一致。
> 除 `NETWORK_CREATE` 外，下文的“绑定/权限前置检查”统一按 §4.6 执行；错误返回后不得产生部分状态变化。

### 5.0 通用校验

| 项 | 规则 |
|---|---|
| `network_id` / `member_id` / `service_id` / `invite_id` | 非零（零值按字段错误 `BAD_REQUEST`；查找不到返回对应的 `*_NOT_FOUND`）。`network_id`/`service_id` 由客户端 `crypto/rand` 生成；`member_id`/`invite_id` 由服务端生成。 |
| 名称（网络名、隧道名、设备名） | `protocol.ValidName`：合法 UTF-8、非空、无首尾空白、不含控制字符、UTF-8 字节长度 ≤ 96（`MaxNameBytes`）。失败 `BAD_REQUEST`。 |
| 昵称 | 先 `NormalizeNickname`（`strings.TrimSpace`）再 `ValidateNickname`：空合法（未设置/清空）；合法 UTF-8；字节数 ≤128（`MaxNicknameBytes`）；无首尾空白；无控制字符（Cc）与除 ZWJ `U+200D` 外的不可见格式字符（Cf）；显示宽度 ≤16（`MaxNicknameWidth`）。失败 `BAD_REQUEST`。允许重复；不要求唯一。算法见 §5.4。 |
| 协议 | 仅 `"tcp"` 或 `"udp"`（小写）。 |
| 端口 | 整数 `1..65535`。 |
| 角色值 | 合法角色枚举 1..4；成员目标角色只能 2/3/4（1 → `BAD_REQUEST`）。 |
| `device_name` | `MEMBER_JOIN` 必填合法名称；`PROFILE_UPDATE` 中非空时必须合法，空串=保持不变；房主 `NETWORK_CREATE`/`NETWORK_OPEN` 必填合法名称。只读展示字段，用户不可编辑（客户端自动取计算机名/回退名）。 |
| TTL | `ttl_seconds` 必须为 `protocol.InviteTTLAllowed(角色, ttl)` 允许值（§5.5）。 |
| 未知/多余字段 | 忽略。 |
| 校验失败 | 返回 `BAD_REQUEST`（状态冲突/权限等使用 §8.1 专门错误码），不产生任何状态变化。 |

### 5.1 公共数据结构

**`NetworkState`（网络共享快照；所有角色同一视图）**：

```json
{
  "network_id": "00112233445566778899aabbccddeeff",
  "name": "樱花联机",
  "revision": 7,
  "host": {"device_name": "HostPC", "nickname": "房主", "online": true, "last_seen_at": 1800000200},
  "members": [
    {"member_id":"3132333435363738393a3b3c3d3e3f40","role":2,"device_name":"小明的电脑","nickname":"小明","online":true,"joined_at":1800000100,"last_seen_at":1800000200}
  ],
  "tunnels": [
    {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565,
     "owner_type":"member","owner_id":"3132333435363738393a3b3c3d3e3f40","enabled":true,"online":true,
     "created_at":1800000100,"updated_at":1800000100}
  ],
  "created_at": 1800000000,
  "updated_at": 1800000200
}
```

- `revision`：创建时为 1；此后 **`NetworkState` 中任何可见字段发生实际变化**（网络名、宿主资料/在线、成员加入/离开/在线/角色/资料、隧道集合/参数/`enabled`/`lock`/`quota_disabled`/`guest_retained`/`online` 等）时严格 +1 并广播 `EVENT_NETWORK_STATE`；无变化时不递增。**邀请记录变化不进入 `NetworkState`、不递增 `revision`**，仅通过 `EVENT_INVITE_STATE` 通道同步。`last_seen_at` 的更新属于可见变化，会 +1。持久化恢复后从持久值继续递增，网络删除重建后从 1 重新开始。
- `members`：仅成员（管理员/玩家/访客，不含房主），含离线成员；按 `(joined_at ASC, member_id ASC)` 排序；空时为 `[]`（不得为 `null`）。成员被踢出即从列表移除。
- `tunnels`：按 `service_id` 文本升序；空时为 `[]`。
- `host`：房主的公开资料与在线状态。`host.online` 为权威字段（存在房主会话绑定该网络即 `true`）；`last_seen_at` 可省略（0）。
- **隐私**：`NetworkState` 不包含设备公钥、设备指纹哈希、邀请密钥/哈希、签名/种子；成员认证材料仅存于服务端状态与私有会话。
- `created_at`/`updated_at`：服务端 Unix 秒；`updated_at` 为最近一次 `NetworkState` 变化时间。
- 请求者收到的响应 `NetworkData{network}` 与事件 `NetworkStateEvent{network}` 载荷相同；客户端按 `revision` 应用：`<= 已应用 revision` 的快照幂等忽略，只应用更高 revision 的完整快照（响应与事件对同一 revision 重复到达无副作用）。

**`HostState`**：`{device_name, nickname?, online, last_seen_at?}`。房主不是成员记录，不出现在 `members` 中；其 `Nickname`/`DeviceName` 由 `NETWORK_CREATE`/`NETWORK_OPEN`/`PROFILE_UPDATE` 更新。

**`Member`**：`{member_id, role(2|3|4), device_name, nickname?, online, joined_at, last_seen_at}`。

**`Tunnel`（隧道/服务）**：

| 字段 | 含义 |
|---|---|
| `service_id` | 64 bit 隧道标识（网络内唯一）。中继 `STREAM_HELLO` 与 UDP 头沿用 `service_id`。 |
| `name` / `protocol` / `local_port` / `external_port` | 所有者声明的参数（§5.0）。`local_port` 是所有者本机 `127.0.0.1` 目标端口。 |
| `owner_type` / `owner_id` | `"host"`（`owner_id` 全零）或 `"member"`（`owner_id` 为所有者成员 ID）。所有权创建时确定后永不变更。 |
| `enabled` | 所有者期望状态（`TUNNEL_SET_ENABLED` 修改；创建时为 `true`；所有者角色被降为访客时被服务端强制置 `false`）。 |
| `lock`（可选） | 管理员/房主对他人隧道的禁用锁定 `TunnelLock{level:"admin"|"host", actor_id, actor_role, locked_at}`。`actor_id` 为施加者管理员成员 ID（房主施加时为全零），`actor_role` 为 1 或 2（仅审计；解锁权限只由操作者当前角色与 `level` 决定）。 |
| `quota_disabled`（可选，默认 false） | 成员当前为玩家且其自有隧道按最新优先排在第 3 条及以后时为 `true`：强制离线保留、仍占配额。 |
| `guest_retained`（可选，默认 false） | 所有者成员当前为访客时为 `true`：仅可删除的离线保留隧道。 |
| `online` | 服务端计算的**当前可路由状态**：`Enabled && Lock==nil && !QuotaDisabled && !GuestRetained` 且所有者会话在线并绑定该网络（`Tunnel.Routable(ownerOnline)`）。所有者离线/房主离线只使 `online=false`，不改变 `enabled`/`lock`/配额标记，也不删除隧道。 |
| `created_at` / `updated_at` | 创建时间 / 最近一次隧道可变状态（参数、`enabled`、`lock`、`quota_disabled`、`guest_retained`）实际变化时间；`online` 随所有者在线状态变化不更新 `updated_at`。 |

**`InviteRecord`（邀请记录公开元数据；永不含 `invite_key` 或 `key_hash`）**：

```json
{
  "invite_id":"2122232425262728292a2b2c2d2e2f30",
  "inviter_type":"member", "inviter_id":"3132333435363738393a3b3c3d3e3f40", "inviter_role":3,
  "ttl_seconds":600, "expires_at":1800000600, "created_at":1800000000,
  "status":"active"
}
```

- `inviter_type`：`"host"`（`inviter_id` 全零、`inviter_role=1`）或 `"member"`（`inviter_id` 为邀请者成员 ID、`inviter_role` 为创建时角色 2 或 3）。
- `status`：`"active"` / `"replaced"` / `"revoked"` / `"expired"` / `"invalid"`；`invalid_reason` 仅在非 active 时出现：`"replaced"`、`"revoked"`、`"expired"`、`"role_changed"`、`"inviter_removed"`；`invalidated_at` 为失效 Unix 秒。
- **过期是读取时派生的**：存储状态为 `active`、`expires_at != 0` 且 `now >= expires_at` 时，对外返回 `status:"expired", invalid_reason:"expired", invalidated_at:expires_at`。规范服务端不把 `expired` 写回状态文件（state 校验容忍已落盘的 `expired`）。
- 元数据**不含** `key_hash` 或 `invite_key`：KeyHash 只保存在服务端状态中用于 `MEMBER_JOIN` 比对与去重；`InviteRecord` 的 Go 类型也不含这两个字段（见 `pkg/protocol/messages.go`）。

**响应数据**：`NetworkData{network}`（全部网络/成员/资料/邀请创建撤销/隧道变更类请求成功响应）；
`NetworkDeleteData{network_id}`（`NETWORK_DELETE`）；`InviteData{invite}`（`INVITE_CREATE`/`INVITE_REVOKE`，新/被撤销记录的公开元数据）；`InviteListData{invites}`（`INVITE_LIST`，`[]` 而非 null）。

### 5.2 网络生命周期：`NETWORK_CREATE` / `NETWORK_OPEN` / `NETWORK_DELETE` / `NETWORK_GET`

#### `NETWORK_CREATE`（0x05，房主）

```json
{"id":5,"network_id":"00112233445566778899aabbccddeeff","name":"樱花联机","device_name":"HostPC","nickname":"房主"}
```

- 仅房主会话（成员 → `FORBIDDEN`）。
- 校验：`network_id` 非零、`name`/`device_name` 合法名称、`nickname` 规范化后合法 → 否则 `BAD_REQUEST`。
- `network_id` 已存在（无论持久/由谁打开）→ `NETWORK_EXISTS`（恢复已有网络请用 `NETWORK_OPEN`）。
- 持久化网络总数 ≥ `limits.max_networks` → `NETWORK_LIMIT`（顺序：字段 → 已存在 → 上限）。
- 创建：`revision=1`；宿主资料 `{device_name, nickname, online:true, last_seen_at:now}`；成员/隧道/邀请记录/封禁集合为空；`created_at=updated_at=now`；当前房主会话绑定该网络（可同时绑定多个网络）。响应 `NetworkData`（最新快照）。
- **网络持久**：创建后归房主所有；房主断线不删除网络；仅 `NETWORK_DELETE` 删除。

#### `NETWORK_OPEN`（0x06，房主）— 打开/恢复/接管已有网络

```json
{"id":6,"network_id":"00112233445566778899aabbccddeeff","device_name":"HostPC","nickname":"房主","name":"新名字"}
```

- 仅房主会话。网络不存在 → `NETWORK_NOT_FOUND`。
- 校验：`device_name` 必填合法；`nickname` 规范化后合法（空=清空宿主昵称）；`name` 可省略或空（不改名），非空时必须合法。
- 效果：
  - 把当前房主会话绑定到该网络；**总是用请求中的 `device_name` 与规范化后的 `nickname` 覆盖宿主资料**（宿主每次打开/重连上报当前设备名与全局昵称），并把 `host.last_seen_at` 置为 `now`；`name` 非空且不同 → 更新网络名。
  - 若该网络没有其他在线房主绑定（`host.online` 由 false→true）→ `revision++`、`updated_at=now`，广播 `EVENT_NETWORK_STATE` 与 `EVENT_HOST_PRESENCE{host_online:true, revision}`；宿主自有隧道按 `Routable` 重新计算 `online`（见 §5.6）。
  - 若网络已由**另一房主会话**绑定：**接管**——新会话成为该网络唯一房主绑定，旧会话移除该网络绑定；该网络的活动中继流/UDP 路由立即回收（请求者流以 `RelayErrOwnerOffline` 重置；旧入站流关闭）；`host.online` 仍为 true。旧会话若不再绑定任何网络 → 发送 `EVENT_GOING_AWAY{reason:"replaced"}` 后以 `ConnErrGoingAway` 关闭；否则旧会话继续管理其余网络（之后对失去网络的请求按未绑定返回 `NETWORK_NOT_FOUND`）。若资料/网络名/在线状态无可见变化则不递增 `revision`；有变化则递增并广播。
  - 若同一会话重复 `OPEN`：幂等更新资料/名称；无可见变化不递增 `revision`。
- 响应 `NetworkData`。房主重连恢复流程（客户端）：`HELLO → HOST_AUTH → NETWORK_OPEN` → 以响应快照为准同步本地隧道登记（自有 `owner_type=host` 隧道已由服务端持久恢复，无需重复创建；本地差异用 `TUNNEL_CREATE`/`TUNNEL_UPDATE`/`TUNNEL_DELETE` 对账）→ 接受服务端发起的中继。`INVITE_LIST`/`EVENT_INVITE_STATE` 恢复邀请记录视图。

#### `NETWORK_DELETE`（0x07，房主）— 显式永久删除

请求：`{"id":7,"network_id":"..."}`；成功 `data`：`{"network_id":"..."}`（`NetworkDeleteData`）。

- 网络须已在本房主连接绑定（通常先 `NETWORK_OPEN`）；未绑定或不存在 → `NETWORK_NOT_FOUND`。
- 原子清除：网络本身（名称/宿主资料/revision/时间）及其全部成员记录、邀请记录（含 `key_hash`）、隧道、锁/配额/保留标记、永久拉黑指纹集合；回收该网络全部活动 TCP 中继流（请求者流以 `RelayErrNetworkDeleted` 重置）与 UDP 路由。
- 对每个当前在线成员会话：发送 `EVENT_NETWORK_DELETED{network_id, reason:"network deleted"}` 后以其连接 `ConnErrNetworkDeleted` 关闭（短暂等待事件冲刷，如 50–100 ms；客户端以关闭码为准）；成员离线记录直接丢弃。房主连接本身保持，可继续管理其它网络。
- 解除房主绑定；之后同一 `network_id` 可再次 `NETWORK_CREATE` 创建**全新**网络（`revision=1`；旧成员、邀请码、隧道、封禁全部失效/清空）。
- 不得以“房主断线/关闭客户端”代替删除：房主客户端 `Close` 只断开本机连接/停用自有隧道，不发送 `NETWORK_DELETE`。

#### `NETWORK_GET`（0x08，房主/成员）

请求：`{"id":8,"network_id":"..."}`；响应 `NetworkData`。
- 房主：须已在本连接绑定，否则 `NETWORK_NOT_FOUND`。
- 成员：`network_id` 必须等于会话绑定网络，否则 `FORBIDDEN`。只返回共享 `NetworkState`；邀请元数据用 `INVITE_LIST` 另行获取。

### 5.3 成员管理：`MEMBER_SET_ROLE`（0x0A）、`MEMBER_KICK`（0x0B）

#### 5.3.1 角色变更 `MEMBER_SET_ROLE`

```json
{"id":10,"network_id":"00112233445566778899aabbccddeeff","member_id":"3132...","role":3}
```

处理顺序与规则：

1. 绑定/权限前置检查（§4.6；`network_id` 未绑定/不匹配按 §4.6 报错）。
2. 字段：`Role` 必须为 2/3/4（`1` 或其它 → `BAD_REQUEST`）；`member_id` 非零 → 否则 `BAD_REQUEST`。
3. 目标成员存在 → 否则 `MEMBER_NOT_FOUND`。
4. 授权：`CanManageRole(actorRole, target.Role, newRole)` → 否则 `FORBIDDEN`：
   - 房主：可把**任意成员**（管理员/玩家/访客）设为 2/3/4（不能设为房主 1）。
   - 管理员：仅当目标当前为玩家或访客，且新角色为玩家或访客（玩家↔访客）；不能管理管理员/自己/房主，不能授予管理员。
   - 玩家/访客：一律 `FORBIDDEN`。
5. 若 `newRole == target.Role`：幂等无操作，返回当前 `NetworkData`（不失效邀请、不递增 revision）。
6. 实际角色变更（原子）：
   - 写入 `target.role = newRole`。
   - **邀请失效**：目标当前 active 邀请记录（若有）→ `status="invalid", invalid_reason="role_changed", invalidated_at=now`；随后向在线会话发送 `EVENT_INVITE_STATE`（过滤后）。因此管理员降玩家后其原（长期）邀请码立即 `INVITE_INVALID`；降访客同理。原管理员可重新（按新角色规则）创建自己的新邀请码。
   - **隧道标记/配额重算**（对目标拥有的全部隧道，按 `newRole`）：
     - 新角色 `guest`（访客保留）：所有自有隧道 `enabled=false`（强制，不保留原值）、`guest_retained=true`、`quota_disabled=false`；`lock` 原样保留（不自动清除；访客保留隧道不可启用，所有权/保留性质只由角色决定）。本批由可路由变为不可路由的既有流/路由以 `RelayErrGuestRetained` 回收。
     - 新角色 `player`：`guest_retained=false`；按 `(created_at DESC, service_id 文本降序)` 排序自有全部隧道：**前 2 条（最新）`quota_disabled=false`，第 3 条及以后 `quota_disabled=true`**。不改变 `enabled` 与 `lock`（“若原本启用则继续在线，已锁/禁用保持禁用”）：前 2 条中原本 `enabled=true` 且无锁的继续在线（所有者在线时）；原本 `enabled=false` 或已锁的保持禁用/离线。被新标记 `quota_disabled=true` 的隧道强制离线（`enabled` 可保留原值），既有流/路由以 `RelayErrQuotaDisabled` 回收。管理员→玩家时立即生效；访客→玩家时因访客阶段 `enabled` 已被强制 `false`，不会自动启用，需所有者自行 `TUNNEL_SET_ENABLED(true)`（受 ≤2 配额/锁约束）。
     - 新角色 `admin`：`guest_retained=false`、`quota_disabled=false`；不改变 `enabled`/`lock`（访客→管理员时原被强制的 `enabled=false` 保持，由所有者决定是否启用）。
     - 仅当某隧道上述可变标记/`enabled` 实际变化时更新其 `updated_at=now`；`online` 按新标记与所有者在线状态重新计算。
   - `revision++`、`updated_at=now`，向所有已绑定在线会话（含目标会话与房主）广播 `EVENT_NETWORK_STATE`；若邀请有变化发送 `EVENT_INVITE_STATE`；响应 `NetworkData`。
- 目标在线时其会话保持连接，客户端据快照即时更新当前角色与能力（降为玩家/访客后旧管理员/玩家操作立即按新角色被服务端拒绝）。
- 配额恢复规则：玩家删除自有隧道后，按上述排序重新计算剩余隧道标记——当声明总数 ≤2 时全部 `quota_disabled=false`（若 `enabled=true` 且无锁且所有者在线则自动恢复 `online=true`）；当总数仍 >2 时仅最新 2 条免配额，其余仍 `quota_disabled=true` 且占配额。“删除禁用项直到总声明 ≤2 恢复”即此重算规则。

#### 5.3.2 踢出成员 `MEMBER_KICK`（0x0B）

```json
{"id":11,"network_id":"00112233445566778899aabbccddeeff","member_id":"3132..."}
```

处理顺序与规则：

1. 绑定/权限前置检查；字段 `member_id` 非零 → 否则 `BAD_REQUEST`。
2. 目标成员存在 → 否则 `MEMBER_NOT_FOUND`（房主不是成员，不可作为目标）。
3. 授权：`CanKickMember(actorRole, target.Role)` → 否则 `FORBIDDEN`（房主可踢管理员/玩家/访客；管理员仅可踢玩家/访客；玩家/访客不可）。
4. 原子效果：
   - **永久拉黑设备指纹**：把目标 `fingerprint_hash` 加入该网络封禁集合
     `{fingerprint_hash, banned_at:now, former_member_id:target.member_id, reason:"kicked"}`（网络存续期间永久保留，重启不解除；即使邀请者更换邀请码/新邀请码也拒绝该指纹；网络删除才清除）。
   - **删除该成员的全部隧道**（不论启用/锁定/配额/访客保留），释放端口与配额；回收其所有活动请求者流/路由与所有侧流/路由（请求者流以 `RelayErrServiceNotFound` 重置）。
   - **作废其邀请**：该成员作为邀请者的所有存储 `active` 邀请记录 → `status="invalid", invalid_reason="inviter_removed", invalidated_at=now`（该成员本人及由其分享的邀请码立即不可用于入网；已通过其加入的其他成员不受影响，仍为访客）。
   - 移除成员记录；若其在线：解除会话绑定（此后不再向该连接发快照/邀请事件），对其发送 `EVENT_KICKED{network_id, member_id, reason:"kicked"}`，随后以 `ConnErrKicked` 关闭连接；离线成员无需通知。
   - 目标留下的配额/端口由删除自动释放；其他成员的配额标记无需变化（每个所有者独立配额）。`revision++`、`updated_at=now`；向其余已绑定在线会话（房主+其余成员）广播 `EVENT_NETWORK_STATE`；若作废了邀请记录，向其余在线会话发送各自过滤后的 `EVENT_INVITE_STATE`；响应 `NetworkData`（已移除该成员及其隧道）。
- 踢出只拉黑该设备指纹并作废其邀请，不会自动吊销曾经使用其邀请码加入的其他成员；如需阻断某张邀请码，使用 `INVITE_REVOKE`/替换，踢出邀请者亦使该邀请者全部邀请失效。
- 对离线成员踢出同样生效（记录删除、指纹拉黑、隧道删除、邀请作废、持久化）；其之后 `MEMBER_RESUME` → `DEVICE_BANNED`，用新邀请码 `MEMBER_JOIN` 同样 `DEVICE_BANNED`。

### 5.4 资料与昵称：`PROFILE_UPDATE`（0x09）

```json
{"id":9,"network_id":"00112233445566778899aabbccddeeff","nickname":"  小明  ","device_name":"NewPC"}
```

- 房主会话（须已绑定该网络）：更新该网络的宿主资料 `host.nickname = NormalizeNickname(nickname)`；`device_name` 非空且合法时更新 `host.device_name`（空=保持）；`last_seen_at` 不因此变更。
- 成员会话：更新自己的成员记录 `nickname`；`device_name` 非空且合法时更新（只读设备名由客户端上报当前计算机名，用户不可编辑）。
- 校验：`nickname` 规范化后 `ValidateNickname`；`device_name` 非空时 `ValidName` → 否则 `BAD_REQUEST`。
- `nickname` 总是应用（空串/仅空白=清空，快照中省略）；`device_name` 空串表示保持原值。
- 实际变化时：`revision++`、`updated_at=now`、广播 `EVENT_NETWORK_STATE`；响应 `NetworkData`。无变化（规范化后与原值相同且设备名未变）→ 幂等返回快照，不递增 revision。
- **昵称是“全局个人资料”而非唯一名**：同一客户端把用户级全局昵称同步到它所在的全部网络身份（房主各网络宿主资料、成员各网络成员资料）；服务端按网络/身份分别存储，允许任意重复（多人/多身份可同名）；不要求唯一、不做占用检查。空昵称展示时回退设备名（展示规则见 §5.9）。
- **显示宽度算法（`protocol.NicknameWidth` / `NormalizeNickname` / `ValidateNickname`，确定性、无第三方依赖）**：
  - 先 `NormalizeNickname = strings.TrimSpace`（裁剪首尾 Unicode 空白）。
  - 合法字符：UTF-8；不允许控制字符（Cc）与除 ZWJ `U+200D` 外的格式字符（Cf）；允许 `Mn`/`Me` 组合记号、VS16 `U+FE0F`、肤色修饰符、ZWJ。
  - 基础宽度：ASCII 可打印/普通拉丁/希腊/西里尔等 = **1**；中日韩文字（CJK 统一表意、扩展 A/B+、假名、谚文等）、全角 ASCII/标点（`U+FF00–FF60` 等）、常见 emoji = **2**。
  - 组合：组合记号（Mn/Me）与变体选择符/肤色修饰符 **0**；ZWJ 及 ZWJ 后连接的后续 emoji 同属一个簇不重复计宽（如 `👨‍👩‍👧‍👦`、`👩‍💻` 均宽 2）；国旗（区域指示符成对）合计宽 2；`VS16` 可把前面的窄字符提升为 emoji 宽 2（如 `❤️`、`©️`）；`1️⃣` 为 2。
  - 限制：显示宽度 ≤ `MaxNicknameWidth`（16）且 UTF-8 字节数 ≤ `MaxNicknameBytes`（128）。例：16 个 ASCII 合法、17 个不合法；8 个汉字/全角/emoji 合法、9 个不合法；混合按列相加。
  - 客户端/服务端必须使用同一 `pkg/protocol` 函数或等价实现；服务端拒绝未规范化/超宽/含非法字符的昵称（`BAD_REQUEST`）；客户端 UI 预检同一规则。
- 实时同步：资料更新通过 `EVENT_NETWORK_STATE` 广播给所有在线会话（含被改者自己）；客户端更新本地缓存（单网络事件驱动的昵称/设备名展示见 §5.9）。

### 5.5 邀请码 v2：每人一张 active、TTL、创建/替换/撤销/列表

**模型**：

- 可创建邀请码的身份：房主、管理员、玩家（访客不可）。**每个身份（房主在每个网络一个邀请者身份；每个成员身份各自）同一时刻至多一张 `status="active"` 的邀请记录**；重复 `INVITE_CREATE` 原子**替换**旧 active（旧 → `replaced`）。
- 邀请者记录：`inviter_type`=`host`/`member`、`inviter_id`（房主为零）、`inviter_role`（创建时角色 1/2/3）。邀请码只能让新成员成为**访客（4）**；管理员/玩家创建的邀请码同样只产生访客。
- 有效期（`ttl_seconds` 由服务端按角色强制校验，`InviteTTLAllowed`）：
  - 房主/管理员：`0`（长期有效）/ `86400`（1 日）/ `259200`（3 日）/ `604800`（7 日）；其它值 → `INVITE_TTL_INVALID`。
  - 玩家：**固定 `600` 秒（10 分钟）**，不可自选其它值（包括 0/长期）→ 非 600 → `INVITE_TTL_INVALID`；客户端不得为玩家提供时长选择，只能刷新/更换。
  - 访客：`FORBIDDEN`（无邀请码）。非法角色值由会话身份保证。
  - `expires_at = 0`（当 `ttl_seconds==0`）否则 `expires_at = created_at（服务端秒） + ttl_seconds`；邀请码内嵌的 `expires_at` 必须取响应记录的 `expires_at`（权威值）。
- **明文边界**：邀请密钥 `InviteKey` 由创建者在客户端本地生成（`protocol.NewInviteKey()`）；创建者只把 `key_hash = InviteKey.Hash()`（v2 域分离 SHA-256）与 `ttl_seconds` 发给服务端（`INVITE_CREATE`）。服务端仅保存 `key_hash` 与元数据；`MEMBER_JOIN` 时对上报明文计算 `Hash()` 后与记录常量时间比对。任何响应、事件、日志、state_file 都**不含邀请密钥明文**；`InviteRecord` 连 `key_hash` 也不下发。创建者本地保存自己邀请密钥明文（DPAPI）与 `ExpiresAt`/`network_id`/地址/证书指纹，用于重新编码 `GLI2` 邀请码分享（含二维码）；替换/撤销/失效后本地应清除该明文。
- 邀请记录状态机：
  - `active` → `replaced`（同一邀请者再次 `INVITE_CREATE` 成功：旧 `invalid_reason="replaced"`, `invalidated_at=now`）；→ `revoked`（`INVITE_REVOKE`）；→ `invalid`（`role_changed`：邀请者角色发生实际变更；`inviter_removed`：邀请者被踢出）；`expired`（读取时按 `expires_at` 派生，不落盘）。
  - 已终态记录不再改变；`INVITE_REVOKE` 仅对存储状态 `active` 成功（即使已到/超过 `expires_at` 也可撤销，结果 `revoked`；被替换/撤销/失效 → `INVITE_NOT_ACTIVE`）。
  - 角色实际变更（升/降管理员、玩家、访客）一律使目标邀请者自己的 active 邀请失效（`role_changed`）；管理员降玩家后原长期码立即失效；降访客同样。
  - 被踢出 → 邀请者自己的 active 邀请置 `invalid/inviter_removed`；已入网成员不受影响。
  - 替换/撤销/失效/过期只阻止新加入；已在线或已登记的成员身份不受影响（凭设备恢复）。
- **历史保留与上限**：每网络保留邀请记录（active 与终态）至多 `MaxInviteRecordsPerNetwork = 128` 条；新增记录导致超限时，服务端按 `(created_at ASC, invite_id ASC)` 淘汰最旧的**终态**记录直到 ≤128，**永不淘汰 `active` 记录**（≤33 个邀请者身份，故上限始终可满足）。这保证 `INVITE_LIST`/`EVENT_INVITE_STATE` 全量元数据可装入控制帧。

#### `INVITE_CREATE`（0x0C）— 创建或替换自己的邀请码

```json
{"id":12,"network_id":"00112233445566778899aabbccddeeff","key_hash":"<64 位 hex = InviteKey.Hash()>","ttl_seconds":600}
```

处理顺序：

1. 绑定前置检查（§4.6）。
2. 权限：当前角色 `CanCreateInvite`（房主/管理员/玩家）→ 访客 `FORBIDDEN`。
3. 字段：`key_hash` 非零、`ttl_seconds` 合法 → 零哈希 `BAD_REQUEST`；TTL 不合法 `INVITE_TTL_INVALID`。
4. 去重：该网络**任何**已有邀请记录的 `key_hash` 与新值相同 → `INVITE_CONFLICT`（密钥不得复用；包括已终态记录）。
5. 原子写入：
   - 若当前邀请者已有存储 `active` 记录 → 置 `status="replaced", invalid_reason="replaced", invalidated_at=now`（即使它已过期也按 replaced 处理）。
   - 新建记录：`invite_id`（服务端随机 `protocol.NewInviteID()`，网络内唯一）、`inviter_type`/`inviter_id`（房主会话：`"host"`/全零；成员会话：`"member"`/会话 `member_id`）、`inviter_role`（房主 1 / 管理员 2 / 玩家 3）、`key_hash`、`ttl_seconds`、`expires_at = (ttl==0 ? 0 : now+ttl)`、`created_at=now`、`status="active"`、无失效字段。
   - 超 `MaxInviteRecordsPerNetwork` 时淘汰最旧终态记录（§5.5）。
   - 向该网络所有已绑定在线会话发送各自过滤后的 `EVENT_INVITE_STATE`（与响应无强制先后；客户端按到达顺序整体替换缓存）。
6. 响应 `InviteData{invite: 新记录公开元数据}`。`invite_id` 用于后续撤销；`expires_at` 用于客户端编码 `GLI2` 邀请码。该响应不含 key_hash/明文。

#### `INVITE_REVOKE`（0x0D）— 按权限撤销

请求：`{"id":13,"network_id":"...","invite_id":"2122..."}`

1. 绑定前置检查；字段 `invite_id` 非零 → 否则 `BAD_REQUEST`。
2. 在该网络按 `invite_id` 查找 → 不存在 `INVITE_NOT_FOUND`。
3. 权限：按记录邀请者的当前状态调用 `CanSeeInvite(actorRole, actorMemberID, rec, inviterExists, inviterCurrentRole)`（§4.6 可见范围与撤销范围相同）→ 不满足 `FORBIDDEN`：
   - 房主：任意记录；管理员：自己创建的 + 当前仍为玩家/访客成员的记录（不可撤销其他管理员/房主/已移除成员的历史记录）；玩家/访客：仅自己创建的。
   - `inviterExists/inviterCurrentRole` 由当前成员表得出；房主记录视为存在且角色 1；已踢出成员不存在。
4. 存储状态必须为 `active` → 否则 `INVITE_NOT_ACTIVE`。
5. 置 `status="revoked", invalid_reason="revoked", invalidated_at=now`；广播过滤后的 `EVENT_INVITE_STATE`；响应 `InviteData{invite: 更新后记录}`。

#### `INVITE_LIST`（0x0E）— 按权限返回元数据

请求：`{"id":14,"network_id":"..."}`；响应 `InviteListData{invites:[InviteRecord...]}`。

- 绑定前置检查（所有角色可调用，按当前角色过滤）：
  - 房主：该网络**全部**邀请记录（含终态、含被踢成员历史）。
  - 管理员：自己创建的记录（所有状态）+ 邀请者为当前成员且当前角色为玩家或访客的记录；不含房主记录、其他管理员记录、被移除邀请者历史。
  - 玩家/访客：仅自己创建的记录（所有状态；访客通常为空或其访客化前的历史）。
- 每条记录使用 `ToRecord(now)` 派生过期状态；按 `(created_at ASC, invite_id ASC)` 排序；无记录时 `[]`。永不含明文/key_hash。
- 客户端本地缓存通常由 `EVENT_INVITE_STATE` 全量替换（与列表相同的过滤/排序）；收到 `INVITE_LIST` 响应时可按到达顺序替换或与事件合并（建议：任一全量视图赋给同一缓存，后到者生效）。

#### 邀请事件 `EVENT_INVITE_STATE`（0x47）

- 载荷：`{"network_id":"...","invites":[InviteRecord...]}`，是**针对接收会话权限过滤后的当前全量可见列表**（与 `INVITE_LIST` 同一过滤、派生过期与排序），无 `revision` 字段；客户端整体替换本地邀请缓存。
- 触发：任何邀请记录被创建/替换/撤销，或因角色变更/踢出而被置为失效（含被踢成员或降级者自己的记录变化）。服务端在每次这类变更后向该网络所有已绑定在线会话（房主及全部在线成员）各发送一份按其角色过滤的列表；不向已解绑/被踢连接发送。玩家/访客收到的事件只含其自己的记录，不会看到他人元数据。
- 过期是时钟派生：服务端可在激活记录到期时补发事件，但非强制；客户端应基于 `expires_at` 与服务端时间/本地时钟计算展示，服务端 `INVITE_LIST`/`MEMBER_JOIN` 为权威。事件/响应永不含邀请密钥明文或 `key_hash`。

#### 加入校验与“邀请者当前权限”

`MEMBER_JOIN` 的邀请校验（§4.5.1 步骤 5/6）：按 `InviteKey.Hash()` 找到存储 `active` 的记录；检查邀请者当前有效（host 恒有效；member 必须仍存在且当前角色等于记录的 `inviter_role`）+ 未过期 + TTL 合法一致；全部满足才创建**访客**成员。任何失败均为 `INVITE_INVALID`（记录不存在/非 active/邀请者无效）或 `INVITE_EXPIRED`（有效但过期）；被拉黑指纹优先返回 `DEVICE_BANNED`。邀请者离线不影响其邀请码有效（凭记录，不要求邀请者在线）。

### 5.6 隧道：所有权、CRUD、启停、锁定、配额与访客保留

#### 5.6.1 所有权与状态公式

- 创建者即所有者，永不变更：房主会话创建 → `owner_type="host", owner_id` 全零；成员会话创建 → `owner_type="member", owner_id=会话 member_id`。
- 所有者**当前角色**决定其自有隧道的配额/保留状态：成员为管理员 → 无配额、非保留；成员为玩家 → 按“最新 2 条免配额、其余 `quota_disabled`”；成员为访客 → 全部 `guest_retained`（`enabled` 强制 false）。
- **可路由公式**（`Tunnel.Routable(ownerOnline)` / 快照 `online`）：
  `online = ownerOnline && enabled && lock == nil && !quota_disabled && !guest_retained`
  - `ownerOnline`：房主所有隧道 = 存在房主会话绑定该网络（`host.online`）；成员所有隧道 = 该成员在线（其会话已绑定网络）。
  - 所有者离线/房主离线只令 `online=false`，**不删除隧道、不改 `enabled`/锁/配额**；所有者/房主重新上线绑定后按公式自动恢复 `online`。
- 同网络约束（对所有所有者合并执行）：
  - `service_id` 网络内唯一（重复 `TUNNEL_EXISTS`）。
  - `(protocol, external_port)` 网络内唯一（`PORT_CONFLICT`）；TCP 与 UDP 可同端口；`local_port` 可重复。
  - 隧道总数 ≤ `limits.max_tunnels_per_network`（默认 32；`TUNNEL_LIMIT`）。
  - 成员为玩家时每个成员身份自有声明数 ≤ `protocol.PlayerTunnelQuota = 2`（含禁用、`quota_disabled`、被锁的隧道；创建超额或启用配额禁用隧道 → `QUOTA_EXCEEDED`）。
- 只有所有者可改参数/启停；管理员/房主**不能**改他人参数或直接用 `TUNNEL_SET_ENABLED` 改他人 `enabled`，只能 `TUNNEL_LOCK` 禁用或 `TUNNEL_DELETE` 删除。
- 所有状态变更（创建/修改/启停/删除/锁定/解锁/配额重算）都按当前状态校验；成功返回 `NetworkData` 并（若有可见变化）递增 revision 广播。失败不产生部分变化。
- 所有隧道可变状态变化导致某隧道由可路由变为不可路由时，服务端立即回收该 `service_id` 下的活动 TCP 流与 UDP 路由；请求者流以 §6.5 表中对应错误码重置（UDP 路由删除，后续数据报丢弃）。

#### 5.6.2 `TUNNEL_CREATE`（0x0F）

```json
{"id":15,"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565}
```

处理顺序：

1. 绑定前置检查（房主须已打开网络；成员会话须本网络）。
2. 角色：`CanCreateTunnel(actorRole)`（房主/管理员/玩家）→ 访客 `FORBIDDEN`。
3. 字段：`ValidateTunnelParams` → 失败 `BAD_REQUEST`。
4. `service_id` 已存在于该网络 → `TUNNEL_EXISTS`。
5. 隧道总数 ≥ `limits.max_tunnels_per_network` → `TUNNEL_LIMIT`。
6. 若操作者为成员且当前角色为玩家，其自有声明数 ≥ `PlayerTunnelQuota(2)` → `QUOTA_EXCEEDED`。
7. 与网络内其他隧道 `(protocol, external_port)` 冲突 → `PORT_CONFLICT`。
8. 创建：`owner_type`/`owner_id` 取自会话；`enabled=true`；`lock=nil`；`quota_disabled=false`；`guest_retained=false`；`created_at=updated_at=now`；`online = Routable(true)`（创建者当前在线绑定，故为 `true`）。`revision++`、`updated_at=now`，广播快照，响应 `NetworkData`。
   - 管理员/房主创建时若角色允许，不受 2 条玩家配额限制（仅网络总上限）；管理员之后被降为玩家时适用重算。
   - 新隧道默认可立即被其他成员（及房主）请求路由；所有者客户端通过快照/响应得知并开始接受服务端发起的中继（§6/§7）。

#### 5.6.3 `TUNNEL_UPDATE`（0x10）— 所有者修改参数

```json
{"id":16,"network_id":"...","service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565}
```

1. 绑定前置检查；`service_id` 非零（否则 `BAD_REQUEST`）。
2. 查找隧道 → 不存在 `TUNNEL_NOT_FOUND`。
3. 所有权：当前会话必须是该隧道所有者（房主会话对 `owner_type="host"`；成员会话 `owner_id==自身 member_id` 且 `owner_type="member"`）→ 否则 `FORBIDDEN`（含房主/管理员修改他人隧道、管理员修改自己无权？—管理员自己的隧道是所有者，走“自有且非访客”规则）。
4. `CanEditTunnel(actorRole, true)`：角色为访客（即该隧道为访客保留）→ `TUNNEL_RETAINED`（仅可删除）。**锁定/配额禁用不阻止所有者编辑参数**（隧道保持离线）。
5. 参数全量替换校验 `ValidateTunnelParams` → `BAD_REQUEST`；与**其他**隧道 `(protocol, external_port)` 冲突 → `PORT_CONFLICT`。
6. 与现有参数（name/protocol/local_port/external_port）完全相同 → 幂等 no-op，响应当前快照（不递增 revision、不重置流）。
7. 有变化：更新四个参数与 `updated_at=now`；回收该 `service_id` 下所有活动 TCP 流（请求者流重置 `RelayErrServiceNotFound`）与 UDP 路由；`revision++`、网络 `updated_at=now`；广播快照；响应 `NetworkData`。`service_id`/所有者/`enabled`/`lock`/配额标记不变。

#### 5.6.4 `TUNNEL_SET_ENABLED`（0x11）— 所有者启停

```json
{"id":17,"network_id":"...","service_id":"0102030405060708","enabled":true}
```

1. 绑定前置检查；字段 `service_id` 非零（`BAD_REQUEST`）。
2. 查找隧道 → `TUNNEL_NOT_FOUND`。
3. 必须是所有者 → 否则 `FORBIDDEN`（他人只能锁定/删除，不能启停）。
4. 若所有者当前角色为访客（隧道 `guest_retained`）→ 无论请求 `enabled` 为 true 或 false，一律 `TUNNEL_RETAINED`（访客保留隧道仅可删除）。
   若请求 `enabled=true`（启用）且所有者非访客：
   - 存在 `lock` → `TUNNEL_LOCKED`（所有者不能用启用绕过管理员/房主锁定）；
   - `quota_disabled` → `QUOTA_EXCEEDED`；
   - （优先级：`TUNNEL_LOCKED` > `QUOTA_EXCEEDED`。）
   - 若 `enabled` 已为 `true`（且无上述阻止）→ 幂等 no-op，响应快照（若所有者离线 `online` 仍为 false，所有者上线后自动 online）。
5. 若非访客所有者请求 `enabled=false`（停用）：总是允许（即使被锁定/配额禁用）；若已为 false → 幂等 no-op。
6. 实际变化：写入 `enabled`；`updated_at=now`；若变为 false，回收该隧道活动 TCP 流（请求者重置 `RelayErrTunnelDisabled`）与 UDP 路由；`online` 按公式重算；`revision++`、网络 `updated_at=now`；广播快照；响应 `NetworkData`。
   - 访客保留隧道 `enabled` 恒为 false，任何 `TUNNEL_SET_ENABLED` 请求恒 `TUNNEL_RETAINED`（客户端应仅提供删除操作）。

#### 5.6.5 `TUNNEL_DELETE`（0x12）

1. 绑定前置检查；`service_id` 非零（`BAD_REQUEST`）；查找 → `TUNNEL_NOT_FOUND`。
2. 授权 `CanDeleteTunnel(actorRole, isOwner, targetOwnerRole)`，其中 `targetOwnerRole`：房主所有 → `RoleHost`；成员所有 → 该成员当前角色 → 否则 `FORBIDDEN`：
   - 所有者本人（任何角色，含访客保留/被锁/配额禁用）始终可删自己的隧道；
   - 房主可删任意隧道（含管理员/玩家/访客/自己）；
   - 管理员可删自己的、以及当前为玩家/访客成员拥有的隧道（不能删其他管理员或房主的）；
   - 玩家/访客不能删他人隧道。
3. 删除隧道并回收其活动 TCP 流（请求者重置 `RelayErrServiceNotFound`）/UDP 路由；若所有者成员当前为玩家，删除后按 §5.3.1 规则重算该成员剩余自有隧道的 `quota_disabled`（总数 ≤2 时全部清除；被清除标记且 `enabled=true`、无锁、所有者在线者恢复 `online`；标记/`enabled` 变化的隧道更新 `updated_at=now`；被重算恢复的隧道无需重建流）。
4. 被删隧道不再出现在快照；端口释放；`revision++`、网络 `updated_at=now`；广播快照；响应 `NetworkData`。

#### 5.6.6 `TUNNEL_LOCK`（0x13）— 管理员/房主禁用他人隧道

1. 绑定前置检查；`service_id` 非零；查找 → `TUNNEL_NOT_FOUND`。
2. 操作者须为房主或管理员（成员当前角色 1/2）→ 玩家/访客 `FORBIDDEN`。
3. 目标资格（`CanLockTunnel(actorRole, targetOwnerRole)`，目标为房主隧道时 `targetOwnerRole=RoleHost`）：
   - 房主：仅可锁定**当前角色为管理员或玩家**的成员所拥有的隧道 → 形成 `host` 级锁；房主自有/访客保留隧道 → `FORBIDDEN`（访客保留应删除；自己的隧道用 `TUNNEL_SET_ENABLED`）。
   - 管理员：仅可锁定**当前角色为玩家**的成员所拥有的隧道 → 形成 `admin` 级锁；管理员自己/其他管理员/房主/访客的隧道 → `FORBIDDEN`。
4. 既有锁处理：
   - 无锁：创建锁 `{level: "admin" 若管理员 / "host" 若房主, actor_id: 管理员会话 member_id 或全零（房主）, actor_role: 2 或 1, locked_at: now}`。
   - 已有 `admin` 级锁：管理员再次锁定 → 幂等 no-op（保留原 actor/locked_at，不递增 revision）；房主锁定 → **升级**为 `host` 级锁（`actor_id` 全零、`actor_role=1`、`locked_at=now`；此后仅房主可解锁）。
   - 已有 `host` 级锁：房主再次锁定 → 幂等 no-op；管理员锁定 → `FORBIDDEN`（不能覆盖/升级房主锁）。
5. 实际设置/升级锁：`enabled` **不变**；`updated_at=now`；隧道立即不可路由（`online=false`）；回收该隧道活动 TCP 流（请求者重置 `RelayErrTunnelLocked`）与 UDP 路由；`revision++`、网络 `updated_at=now`；广播快照；响应 `NetworkData`。
- 锁只阻止路由与所有者启用（`TUNNEL_LOCKED`）；所有者仍可停用（`enabled=false`）、修改参数、删除自有隧道。锁定不改变邀请/成员角色。

#### 5.6.7 `TUNNEL_UNLOCK`（0x14）— 按锁级别解锁

1. 绑定前置检查；`service_id` 非零；查找 → `TUNNEL_NOT_FOUND`。
2. 操作者须为房主或管理员；玩家/访客 `FORBIDDEN`。
3. 当前无锁 → `TUNNEL_NOT_LOCKED`。
4. 权限 `CanUnlockLevel(actorRole, lock.level)`：
   - 房主：可解除 `admin` 级与 `host` 级锁；
   - 管理员：仅可解除 `admin` 级锁（任意管理员施加的均可，不要求是施加者）；对 `host` 级锁 → `FORBIDDEN`；
   - 权限按操作者当前角色与锁级别判定，与操作者是否为隧道所有者/锁的施加者无关（管理员所有者亦可按管理员权限解除 admin 级锁，但不能解除自己隧道上的 host 级锁；玩家/访客所有者不可解锁）。
5. 清除 `lock`（`enabled` 不变）；`updated_at=now`；按公式重算 `online`（若所有者已启用、无配额禁用、非访客保留且所有者在线 → 自动恢复在线）；`revision++`、网络 `updated_at=now`；广播快照；响应 `NetworkData`。此前被锁重置的流不会复活（客户端按快照重新发起连接）。
   - 若锁存在于已变为访客保留的隧道（历史锁）：有权限者仍可按上述规则清除锁，但隧道保持 `guest_retained` 且 `enabled=false`，不会恢复在线。

#### 5.6.8 状态变化与回收原因速查

| 事件 | 隧道 `online` | 既有请求者 TCP 流重置码 | UDP 路由 |
|---|---|---|---|
| 所有者 `enabled=false` | false | `RelayErrTunnelDisabled` | 删除 |
| `TUNNEL_LOCK`（新锁或 admin→host 升级） | false | `RelayErrTunnelLocked` | 删除 |
| 降为玩家导致 `quota_disabled=true` | false | `RelayErrQuotaDisabled` | 删除 |
| 降为访客（`guest_retained`，强制停用） | false | `RelayErrGuestRetained` | 删除 |
| 所有者成员断线 / 房主断线（自有隧道） | false | `RelayErrOwnerOffline` | 删除 |
| 房主接管（旧房主会话） | 保持按新绑定计算 | `RelayErrOwnerOffline`（旧连接的活动流回收） | 删除 |
| 参数变更（`TUNNEL_UPDATE` 实际变化） | 按公式不变 | `RelayErrServiceNotFound` | 删除 |
| `TUNNEL_DELETE` / 踢出成员删除其隧道 | —（移除） | `RelayErrServiceNotFound` | 删除 |
| `NETWORK_DELETE` | —（移除） | `RelayErrNetworkDeleted` | 删除 |
| 解除锁 / 所有者重新启用 / 恢复配额 | 按公式可能 true | 不恢复旧流（新连接重新建流） | 新数据报建新 flow |

（UDP 无错误信令：不可路由/离线出站一律静默丢弃。）

### 5.7 事件总表与排序

所有事件为服务端 → 客户端、无 `id`、仅控制流。事件只发给该网络**当前已绑定在线会话**（除特殊说明）。

| 事件 | 值 | 载荷 | 触发与处理 |
|---|---|---|---|
| `EVENT_NETWORK_STATE` | `0x41` | `{"network": NetworkState}` | 任何 `NetworkState` 可见字段实际变化（`revision++`）后向所有已绑定在线会话（房主与所有在线成员，含触发者）广播；成员加入/恢复/在线、角色变更、资料更新、隧道 CRUD/启停/锁/配额/在线、宿主资料/在线变化等。客户端按 `revision` 幂等应用。 |
| `EVENT_HOST_PRESENCE` | `0x46` | `{"network_id","host_online":bool,"revision":uint64}` | 房主在线状态（`host.online`）每次实际翻转时广播（离线→在线、在线→离线；接管且保持在线时不触发）。同一变更同时发送包含新 `revision` 的 `EVENT_NETWORK_STATE`；两者先后不具语义差别，客户端以快照为准，事件可用于提示/日志。 |
| `EVENT_INVITE_STATE` | `0x47` | `{"network_id","invites":[InviteRecord...]}` | 每次邀请记录创建/替换/撤销/失效后发给各在线会话的**过滤后全量**可见记录（§5.5）。 |
| `EVENT_VLAN_STATE` | `0x48` | `{"network_id","rooms":[VLANRoom...],"leases":[VLANLease...]}` | v0.2.5 可选 VLAN：房间创建/更新/删除、租约加入/离开/变更/清理后向 HELLO 通告 `"vlan"` 的已绑定在线会话广播全量快照（无 revision，按到达顺序整体替换；见 §15 与 [virtual-lan.md](virtual-lan.md)）。旧客户端不会收到/忽略。 |
| `EVENT_KICKED` | `0x42` | `{"network_id","member_id","reason":"kicked"}` | 当前成员被 `MEMBER_KICK`；随后服务端以 `ConnErrKicked` 关闭其连接（权威信号为关闭码；短暂冲刷）。 |
| `EVENT_NETWORK_DELETED` | `0x45` | `{"network_id","reason":"network deleted"}` | 房主显式 `NETWORK_DELETE`；随后对在线成员连接以 `ConnErrNetworkDeleted` 关闭。 |
| `EVENT_GOING_AWAY` | `0x44` | `{"reason","reconnect_after_ms"}` | 服务端优雅停机（`reason:"server shutdown"`，随后 `ConnErrGoingAway` 关闭全部已认证连接）；或当前会话被新连接接管（`reason:"replaced"`：成员新 `MEMBER_RESUME` 接管旧连接；房主旧会话因网络被接管且不再绑定任何网络），随后 `ConnErrGoingAway` 关闭。 |

- **顺序**：同一网络的状态变更串行处理，`revision` 严格递增；服务端在单条控制流上按写入顺序发送。请求响应与广播事件对同一变更可能各到达一次（同一 revision），客户端应用同一快照幂等；对更新的 revision 覆盖旧的。`EVENT_INVITE_STATE` 无 revision，客户端按控制流到达顺序整体替换邀请缓存（与 `INVITE_LIST` 响应一致）。`EVENT_KICKED`/`EVENT_NETWORK_DELETED` 后服务端短暂等待冲刷再关闭连接；客户端应以连接关闭码为最终依据。
- 客户端必须忽略未知事件类型与未知字段。

### 5.8 服务端状态机、断线、重启与 state_file v2

#### 5.8.1 在线/离线转换

- **成员连接断开**（非踢出、且该连接仍是该成员的当前绑定：正常关闭、空闲超时、网络故障）：
  - 成员记录保留 `online=false`、`last_seen_at=now`；其作为所有者的全部隧道 `online=false`（`enabled`/锁/标记不变），其连接上的所有请求者流/路由与所有侧流/路由回收（请求者流以 `RelayErrOwnerOffline` 重置；其发起的请求流对端所有者侧流关闭）；`revision++`、网络 `updated_at=now`，广播 `EVENT_NETWORK_STATE`，持久化。成员记录与其邀请码（由该成员创建且 active 的）保持有效；离线不影响邀请有效性。
  - 若旧连接是因新连接 `MEMBER_RESUME` **接管**而关闭：旧连接已被解绑，关闭它**不得**把成员/隧道置为离线或广播离线快照（成员已由新连接绑定并保持在线，见 §4.5.2）；只回收旧连接上的流/路由。
  - 被踢出/`ConnErrKicked` 或网络删除导致的断开按 §5.3.2/§5.2 处理（不保留记录）。
- **房主连接断开**（关闭客户端/断网/空闲超时；房主客户端退出不发送删除；已被另一房主会话接管而失去的网络不再属于该连接绑定，关闭旧连接不得使这些网络离线）：
  - 对该连接当前仍绑定的每个网络：解除房主绑定；`host.online=false`、`host.last_seen_at=now`（宿主资料/网络名保留）；房主自有隧道 `online=false`（`enabled`/锁/标记/参数保留）；回收：指向房主隧道的请求者流以 `RelayErrOwnerOffline` 重置、入站流关闭、UDP 路由删除；**成员会话保持在线；成员自有隧道保持在线并继续可被其他成员访问**；网络不关闭、成员记录/邀请记录/封禁集合/全部隧道保留；`revision++`、网络 `updated_at=now`；持久化；向仍在线成员广播 `EVENT_NETWORK_STATE` 与 `EVENT_HOST_PRESENCE{host_online:false, revision}`。
  - 房主重连 `NETWORK_OPEN`：`host.online=true`，宿主资料更新，房主自有隧道按公式恢复 `online`；`revision++` 并广播快照与 `EVENT_HOST_PRESENCE{host_online:true}`（若打开前为离线）。成员无需重新加入。
- **房主接管**（同网络另一房主连接 `NETWORK_OPEN`）：见 §5.2；旧会话失去绑定，旧连接相关流/路由回收，新会话成为所有者绑定；网络不进入离线状态（`host.online` 保持 true）。
- **成员接管**（新 `MEMBER_RESUME` 同一成员）：见 §4.5.2；旧连接被 `EVENT_GOING_AWAY{reason:"replaced"}` + `ConnErrGoingAway` 关闭；新会话成为所有者绑定；`online` 保持 true，`last_seen_at=now`，`revision++` 广播。
- **优雅停机**：服务端停止接受新连接/新流；先落盘；向全部已认证会话发送 `EVENT_GOING_AWAY{reason:"server shutdown", reconnect_after_ms:1500}`，短暂冲刷后以 `ConnErrGoingAway` 关闭。

#### 5.8.2 状态机摘要（网络）

```text
[不存在] --NETWORK_CREATE(host)--> [在线(host.online=true)]
[在线] --房主连接断开--> [房主离线(host.online=false)]（成员在线、成员隧道仍可用；网络保留）
[房主离线] --NETWORK_OPEN(host)--> [在线]（房主隧道恢复可用）
[在线] --另一房主会话 NETWORK_OPEN--> [在线(接管；旧会话失去绑定)]
任意 --NETWORK_DELETE(host，须本连接绑定)--> [已删除；在线成员连接 ConnErrNetworkDeleted]
[房主离线/在线] 期间成员可凭有效邀请加入为访客；可 MEMBER_RESUME；成员自有隧道按其所有者在线状态可用
```

#### 5.8.3 持久化：`state_file` v2（`pkg/config/state.go`）

- **持久化配置**：`ServerConfig.state_file` 路径。生产必须设置并做好卷/目录备份；留空=仅内存模式（仅测试/临时：网络在房主断线后仍存在，但服务端重启后全部丢失；重启后房主需重新创建网络与隧道，旧成员需重新获取邀请码——旧客户端身份不自动恢复）。
- **写盘时机与原子性**：任何改变持久状态的成功请求/事件处理完成后、**发送成功响应之前**完成原子落盘（同目录临时文件 + `Sync` + `rename`，权限 `0600`）；落盘失败返回 `INTERNAL` 并视作严重错误（不得静默继续或返回成功）。优雅停机先落盘。读取到损坏/非法状态 → 拒绝启动并保留原文件（不得静默覆盖/初始化）。
- **加载行为**：启动时 `LoadServerState(path)`：文件不存在 → 空状态 `{version:2, networks:[]}`；版本≠2（含 v1）→ `ErrUnsupportedStateVersion`，服务端必须以明确错误拒绝启动（提示旧 v0.1.x 状态不兼容：清空旧 `state_file` 并重新 `init`/建网，不迁移）；内容非法 → `ErrInvalidState` 拒绝启动。加载成功后：全部网络 `host.online=false`；全部成员 `online=false`；全部隧道 `online=false`；活动流/路由/会话为空；`revision`、`enabled`、`lock`、`quota_disabled`、`guest_retained`、成员角色/公钥/指纹哈希、邀请记录（含 `key_hash` 与状态）、封禁指纹、时间戳全部恢复；随后房主 `NETWORK_OPEN`、成员 `MEMBER_RESUME`、访客凭仍有效的邀请码 `MEMBER_JOIN` 恢复在线与隧道可用性。
- **Schema（`config.ServerState`，JSON；version=2）**：

```json
{
  "version": 2,
  "saved_at": 1800000300,
  "networks": [
    {
      "network_id": "00112233445566778899aabbccddeeff",
      "name": "樱花联机",
      "revision": 9,
      "host_profile": {"device_name": "HostPC", "nickname": "房主", "last_seen_at": 1800000200},
      "members": [
        {"member_id":"3132...","role":2,"device_public_key":"<64 hex>","fingerprint_hash":"<64 hex>",
         "device_name":"AdminPC","nickname":"管理","joined_at":1800000100,"last_seen_at":1800000150}
      ],
      "tunnels": [
        {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565,
         "owner_type":"member","owner_id":"3132...","enabled":true,"online":false,"created_at":1800000100,"updated_at":1800000100}
      ],
      "invites": [
        {"invite_id":"2122...","inviter_type":"member","inviter_id":"3132...","inviter_role":2,
         "key_hash":"<64 hex>","ttl_seconds":86400,"expires_at":1800086500,"created_at":1800000100,"status":"active"}
      ],
      "banned_fingerprints": [
        {"fingerprint_hash":"<64 hex>","banned_at":1800000180,"former_member_id":"<32 hex>","reason":"kicked"}
      ],
      "created_at": 1800000000,
      "updated_at": 1800000200
    }
  ]
}
```

- 字段与校验不变量（`ServerState.Validate()` 强制，测试覆盖）：
  - 顶层 `version == 2`，网络数 ≤ `HardMaxNetworks`，`network_id` 非零且唯一；`name` 合法、`revision ≥1`、`created_at>0`、`updated_at ≥ created_at`；`host_profile.device_name` 合法、`nickname` 已规范化且合法。
  - 成员：`member_id` 非零唯一；`role ∈ {2,3,4}`；`device_public_key`、`fingerprint_hash` 非零；成员间 `fingerprint_hash` 唯一；`device_name` 合法、`nickname` 规范化合法；`joined_at>0`、`last_seen_at ≥ joined_at`；成员数 ≤ `HardMaxMembersPerNetwork`。
  - 封禁：`fingerprint_hash` 非零唯一；不得与任何现存成员指纹重叠；`banned_at>0`。
  - 隧道：参数合法；`service_id` 唯一；`(protocol, external_port)` 唯一；数量 ≤ `HardMaxTunnelsPerNetwork`；`owner_type="host"` → `owner_id` 全零且无配额/保留标记；`owner_type="member"` → `owner_id` 指向现存成员；`lock` 级别/`actor_role` 一致（admin 级：`actor_role=2` 且 `actor_id` 非零；host 级：`actor_role=1` 且 `actor_id` 全零）、`locked_at>0`；`created_at>0`、`updated_at ≥ created_at`；**标记一致性**：成员所有者当前为访客 → 全部 `guest_retained=true`、`enabled=false`、`quota_disabled=false`；为玩家 → 按 `(created_at DESC, service_id 文本 DESC)` 排名，前 2 条 `quota_disabled=false`、第 3 条及以后 `quota_disabled=true`、`guest_retained=false`；为管理员 → 两者皆 false；`online` 不持久化（写出 `false`，加载复位）。
  - 邀请：`invite_id` 非零唯一；`key_hash` 非零且**全网络记录唯一**（含终态，密钥不可复用）；`inviter_type`/`inviter_role`/`inviter_id` 一致；TTL 符合 `InviteTTLAllowed(inviter_role, ttl)` 且 `expires_at` 与 `created_at`/`ttl` 一致；`status ∈ {active,replaced,revoked,expired,invalid}` 且失效原因/时间匹配（`active` 无失效字段；非 active 有正 `invalidated_at`；`replaced`→`replaced`、`revoked`→`revoked`、`expired`→`expired`、`invalid`→`role_changed`/`inviter_removed`）；`active` 记录：邀请者为成员时必须仍存在且当前角色 == `inviter_role`，每个邀请者身份（房主或各成员）至多 1 条 `active`；记录总数 ≤ `MaxInviteRecordsPerNetwork`（128）。
  - 规范化：`SaveServerState` 复制并排序（网络按 `network_id`；成员按 `(joined_at, member_id)`；隧道按 `service_id`；邀请按 `(created_at, invite_id)`；封禁按 `fingerprint_hash`），空集合写 `[]`，写入 `saved_at`；绝不写入在线/会话/流/路由/密钥明文/种子/私钥/负载。
- 旧 v1 状态（`version:1`、`rooms` 字段）不被读取/迁移：`ParseServerState`/`LoadServerState` 返回包装 `ErrUnsupportedStateVersion` 的错误。旧 v1 服务端配置/客户端配置（`version:1`）同样被 `Validate`/`Load*` 拒绝。升级步骤：停旧服务 → 归档/清空旧 `state.json` 与旧配置/证书（或换新路径）→ 用 v0.2.0 `init` 生成 v2 配置（新建房密钥与新证书；旧 `glhost_` 文本按 v2 派生公式不再匹配旧公钥）→ 启动 → 客户端重新配置房主密钥/重新导入 `GLI2` 邀请码。
- **v0.2.5 可选 VLAN 字段**：`PersistedNetwork` 新增 `vlan`（`*config.PersistedVLAN{Rooms []protocol.VLANRoom, Leases []protocol.VLANLease}`，`json:"vlan,omitempty"`）。旧状态（无 `vlan` 或 `null`）加载为无 VLAN 数据；无房间且无租约时整个字段省略，状态形状与 v0.2.4 相同。含 `vlan` 时 `Validate` 额外强制房间/租约/角色/全局单房间等不变量，`SaveServerState` 按 `(created_at, room_id)` 与 `(room_id, IPv4)` 规范化；`version` 仍为 2。旧 v0.2.4 服务端会忽略并在下次保存丢弃 `vlan`（不支持降级保留 VLAN 数据）。详见 §15.4 与 [virtual-lan.md](virtual-lan.md) §7–§8。

### 5.9 客户端行为规范（client-core 必须满足）

1. **配置与密钥存储**：非敏感档案用 `config.ClientConfig`（version 2：全局 `nickname`、`hosts`、`networks`）；建房密钥、自己的邀请密钥明文、设备种子放 `config.ClientSecrets` 并交 DPAPI（Windows）加密保存；非 Windows 仅测试回退（受限文件/内存）。日志/错误信息不得输出建房密钥、邀请密钥、设备种子、签名、指纹原始分量或载荷。邀请记录公开元数据缓存不放密钥明文。
2. **指纹固定**：成员网络拨号前必须已有非零 `ServerFingerprint`（来自 `GLI2` 邀请码）；房主首次连接走 §2.2 TOFU 确认；指纹不匹配中止并提示，不发送凭据。
3. **设备指纹与身份失效**：首次加入生成/保存该网络设备种子并调用 `HashDeviceFingerprint` 上报；把服务器绑定的 `fingerprint_hash` 缓存到本机档案。每次启动/重连重新计算并与缓存比较：不一致 → 立即失效该网络本地成员身份（清 `member_id`/`member_role`/`fingerprint_hash`/设备种子/自己的邀请明文与摘要、停止自动重连、提示“设备指纹已变化，需要新邀请码以新设备身份加入”；旧服务端记录留给管理员/房主踢出）。同指纹在同网络只能加入一次；一个客户端可加入多个网络，各网络独立连接、设备种子、成员身份与回环地址。
4. **全局昵称与只读设备名**：设备名自动取 Windows 计算机名，失败回退形如 `Windows-PC-xxxx`（合法 `ValidName`）；用户不可编辑设备名。昵称是用户级全局设置：每次修改先 `NormalizeNickname` + `ValidateNickname`（≤16 列、可重复、可清空）；保存全局 `ClientConfig.Nickname` 并对所有已绑定网络身份发送 `PROFILE_UPDATE`（房主更新各网络宿主资料；成员更新各网络成员资料），加入/创建时同样携带；本地缓存由 `EVENT_NETWORK_STATE` 实时刷新；清空后展示回退设备名。**展示规则**：任何成员/隧道所有者/邀请者/房主自身——若 `nickname` 非空，主显示昵称为昵称，下方小字显示只读设备名；若昵称为空，主显示设备名；设备名只读自动来源。邀请记录元数据不含昵称/设备名，界面按 `inviter_id`（房主用 host 资料）关联当前资料展示。
5. **房主流程**：配置服务器地址（`NormalizeServerAddress` 默认 443）+ 建房密钥 → 首次 TOFU 确认 → 建网（随机 `network_id`、合法名称、分配唯一 `LoopbackIP`、`Role=host`）或配置已有网络 → `HELLO(protocol:2) → HOST_AUTH → NETWORK_CREATE/OPEN` → 对账自有隧道/邀请/资料 → 作为所有者接受服务端发起的中继，同时为其他所有者的在线隧道建立回环映射（可作请求者）。退出/关闭只断开连接（停用自有隧道由连接断开/在线状态体现），**不发送 `NETWORK_DELETE`**；仅用户显式“删除网络”才发送。
6. **成员流程**：导入 `GLI2` 邀请码（`invite.Decode` 容忍空白/大小写；`GLI1` → `ErrUnsupportedVersion` 提示旧码不兼容需新码）→ 本地预检过期仅提示（服务端权威）→ 新档案生成并保存设备种子（重导入已有档案沿用该网络种子，除非用户删除/身份失效）；分配唯一 `LoopbackIP`；`ClientTLSConfig(invite.CertFingerprint)` 拨号 → `HELLO → MEMBER_JOIN`（`invite_key`、设备公钥、`fingerprint_hash`、设备名、昵称）或已有有效成员记录时先 `MEMBER_RESUME`（`member_id`、`fingerprint_hash`、设备签名）→ 持久化 `member_id`/`member_role`/指纹哈希/快照。被踢（`EVENT_KICKED`/`ConnErrKicked`）、`DEVICE_BANNED`、网络删除（`EVENT_NETWORK_DELETED`/`ConnErrNetworkDeleted`）为终态：清除该网络本地成员凭据（被踢/网络删除同时清除自己邀请明文），停止重连，提示原因；不自动用旧邀请码重新加入。
7. **角色与权限**：以快照中自己的 `role` 与权限辅助决定可用操作；角色变更事件到达后立即更新本地状态与 UI，并以服务端结果为准；管理员不能获得管理管理员/房主或授予管理员的入口；玩家/访客无越权入口；客户端本地校验只是预检，服务端拒绝时按错误码提示且不改本地状态。
8. **邀请码**：本地生成 `NewInviteKey()`，`INVITE_CREATE{key_hash, ttl_seconds}`：房主/管理员提供 1/3/7 日/长期选择；玩家固定 600 秒且客户端不得让用户自选时长，只提供刷新/更换（再次 `INVITE_CREATE` 生成新密钥并自动替换旧码）。用响应 `InviteRecord.invite_id/expires_at` 与本地密钥/网络服务器信息编码 `GLI2` 邀请码（明文/二维码仅本地展示、复制、分享）；`InviteKeys[network_id]` 仅存自己当前 active 邀请密钥明文并 DPAPI 保护；收到自己的邀请记录变为 `replaced/revoked/expired/invalid` 或角色变访客/被踢/网络删除事件/列表时，清除或更新自己邀请明文与摘要（无效码不可继续展示为可分享）。列表只按服务端可见范围展示（看不到他人明文/哈希）；自己的替换/撤销即时生效；加入一律访客提示。
9. **隧道（自建，房主与成员同样适用）**：仅对自己创建（`owner_id`/`owner_type` 属于自己）的隧道提供创建/编辑参数/启停/删除；不向他人隧道提供参数或启停入口；管理员/房主对他人隧道只能锁定/解锁/删除（按权限）；访客保留隧道只显示删除。创建/更新时客户端预检参数、同网络端口唯一、网络总上限与玩家 ≤2 声明上限（服务端权威）。接收快照中的 `lock`/`quota_disabled`/`guest_retained`/`enabled`/`online` 状态展示：在线/离线（所有者离线或已停用）/管理员锁定/房主锁定/配额禁用/访客保留等；受锁/配额/访客保留的隧道不得被启用（托盘批量开关同样不得绕过）；所有者可删除自有任意状态隧道。启用/停用/锁定/解锁/删除、角色变化后以最新快照为准更新 UI。
10. **多所有者中继（每个已绑定网络连接）**：
    - **作为所有者**：对快照中属于自己（房主会话：`owner_type="host"`；成员会话：`owner_id==自身 member_id`）的全部自有隧道，保存本地登记 `local_port`/协议/`enabled`；收到服务端发起的 TCP 流时校验 `STREAM_HELLO`（`network_id` 为本会话网络、`service_id` 为本机自有隧道且 `protocol=="tcp"`），拨号严格 `127.0.0.1:<该隧道本地登记的 local_port>`（超时建议 5 s；失败重置 `RelayErrLocalConnectFailed`；未知/不匹配 `RelayErrServiceNotFound`/`RelayErrProtocolError`）；UDP 接收数据报按 `(network_id, service_id, flow_id=route_id, msg_id)` 重组并转发到 `127.0.0.1:local_port`，回复原样回显 `route_id` 发回。**不信任服务端下发的任何端口/地址**（`STREAM_HELLO`/UDP 头只含 `service_id`）。
    - **作为请求者**：仅对**非自己所有且在线（`online==true`）**的隧道，在本网络 `LoopbackIP:external_port` 上按协议建立回环映射（TCP 监听或 UDP 绑定）；快照中下线/删除/改为自己所有/参数变化时撤销旧映射并更新；**禁止为自己的隧道建立回环映射**，不得请求自己拥有的隧道。本地 TCP 连接到达 → `OpenStreamSync` → 写 `STREAM_HELLO`（`network_id`、`service_id`、`protocol:"tcp"`）→ 双向转发/半关闭；流被重置时关闭本地连接并按 `quic.StreamError` 记录/展示原因。UDP 按 §7 请求者流程（flow_id/msg_id/重组/空闲回收/限额）。
    - 同一连接可同时是请求者与所有者：入站数据报按 `(network_id, service_id)` 是否为自己所有区分“所有者接收（路由 id）”或“请求者接收（自己的 flow_id）”；出站同理。**所有已绑定会话（含房主会话）**都必须为同一网络内非自己所有的在线隧道维护回环映射并可作为请求者；房主自有隧道不经中继（本地直连 `127.0.0.1:local_port`）。
    - 回环监听边界：只允许在 `127.77.0.0/16` 中属于本网络的独占地址与来自快照的 `external_port` 上监听；禁止 `0.0.0.0`、局域网地址、其他回环地址；与本地游戏直连端口无关。对自有隧道不监听映射。
11. **UDP 转发**：按 §7 实现请求者 flow_id/msg_id/分片/重组/空闲回收/限额；所有者侧按 route_id 维护到 `127.0.0.1:local_port` 的 UDP 套接字与独立重组器；两条路径在同一连接上互不干扰。
12. **断线/重连/状态提示**：`EVENT_NETWORK_STATE` 更新界面（房主在线/离线、成员在线/离线、角色、资料、隧道、锁、配额、访客保留等）；`EVENT_HOST_PRESENCE` 可提示房主上下线；`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY{replaced}`/`DEVICE_BANNED` 按 §5.9.6 处理；普通断开按 §2.4 指数退避重连。房主重连执行 `NETWORK_OPEN` 对账；成员优先 `MEMBER_RESUME`（仅本地有有效身份且指纹未变时），`MEMBER_NOT_FOUND` 时不要自动用旧邀请码静默重入（提示需重新邀请；如保留旧邀请码，用户可显式重新导入/加入，由服务端按当前邀请记录与指纹规则判定）。房主/成员连接断开时必须关闭该连接上全部本地转发/监听/所有者 UDP 套接字；不遗留 goroutine。
13. **托盘批量开关（客户端层，不是线上消息）**：Manager 提供“切换所有自建隧道”（跨所有网络的房主自有 + 成员自有隧道）：若存在任意自有、非访客保留的隧道 `enabled==true` → 对所有 `enabled==true` 的非访客保留自有隧道发送 `TUNNEL_SET_ENABLED(false)`（停用；被锁定的自有隧道也允许停用；`guest_retained` 隧道本就恒为停用且仅可删除，不发送）；否则（全部自有可启停隧道 `enabled==false`）→ 仅对“有资格启用”的自有隧道（当前角色非访客、非 `guest_retained`、无 `lock`、`!quota_disabled`）发送 `TUNNEL_SET_ENABLED(true)`，跳过被锁定/配额禁用/访客保留者，**绝不绕过**；逐隧道以服务端响应/事件为准，部分失败不伪造成全部成功。真正退出（释放连接并关闭本机监听/转发）与仅隐藏到托盘（保持连接与隧道）语义分离（GUI 负责窗口行为）。

---

## 6. TCP 中继（多所有者流）

每个被中继的 TCP 连接 = 请求者连接上打开的一条 QUIC 双向流 + 服务端向**该隧道所有者连接**发起的一条 QUIC 双向流，由服务端成对桥接。请求者可为房主或任一角色成员（只要绑定了该网络）；所有者可为房主或成员；请求者不得是目标隧道的所有者。

### 6.1 请求者 → 服务端：打开请求流

1. 请求者在本地回环监听器 `Accept` 到非自有在线隧道的连接后，在该网络的 QUIC 连接上 `OpenStreamSync` 打开新的双向流。
2. 流首帧必须是 `STREAM_HELLO`（类型 `0xC0`，载荷 ≤1024 字节）：

   ```json
   {"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","protocol":"tcp"}
   ```

3. 写完前导帧后即可直接写入本地 TCP 数据（无额外分帧；有序可靠字节流）。可并发打开多流（受请求者并发/速率限制）。
4. 服务端 `ReadFrame(stream, MaxStreamPreamblePayload)` 并校验，按以下顺序处理（失败即重置请求者流：`CancelWrite`/`CancelRead` 对应 `quic.StreamErrorCode`，请求者流读写返回 `*quic.StreamError`）：

   | 顺序 | 条件 | 重置错误码 |
   |---|---|---|
   | 1 | 会话未认证/未绑定网络、`network_id` 非会话可路由网络、角色不符（非房主/成员） | `RelayErrForbidden` |
   | 2 | 首帧非法/载荷超限/JSON 错误、`protocol != "tcp"`、多余字段类型错误 | `RelayErrProtocolError` |
   | 3 | 该 `network_id` 下无此 `service_id`，或目标隧道 `protocol != "tcp"` | `RelayErrServiceNotFound` |
   | 4 | 请求者就是该隧道所有者（自有隧道不经中继） | `RelayErrForbidden` |
   | 5 | 隧道为访客保留（`guest_retained`） | `RelayErrGuestRetained` |
   | 6 | 隧道被管理员/房主锁定（`lock != nil`） | `RelayErrTunnelLocked` |
   | 7 | 隧道因玩家配额被强制禁用（`quota_disabled`） | `RelayErrQuotaDisabled` |
   | 8 | 所有者已停用（`enabled == false`） | `RelayErrTunnelDisabled` |
   | 9 | 所有者不在线/未绑定网络（含房主离线且目标为房主自有隧道） | `RelayErrOwnerOffline` |
   | 10 | 请求者并发请求流数 ≥ `limits.max_relay_streams_per_conn`，或目标所有者连接入站流数 ≥ `limits.max_relay_streams_per_owner` | `RelayErrTooManyStreams` |
   | 11 | 打开流速率超限（`rate_limits.relay_opens_per_second_per_conn`） | `RelayErrRateLimited` |

   - 状态优先级（5→8）：`guest_retained` → `lock` → `quota_disabled` → `!enabled`；随后才检查所有者在线。所有不满足的条件都不得向所有者发起流。
   - 请求者并发限制按连接计数（房主/成员同一规则），控制流不计入；所有者并发限制按所有者连接跨其全部自有隧道（房主跨其多网络）计数。

### 6.2 服务端 → 隧道所有者：下发流

- 校验通过后，服务端在该隧道的所有者连接（房主自有隧道 → 当前绑定该网络的房主会话；成员自有隧道 → 该成员当前在线会话）上 `OpenStreamSync` 打开新的双向流，写入**同格式** `STREAM_HELLO` 前导帧（`network_id`、`service_id`、`protocol:"tcp"`，≤1024 字节），随后桥接两条流的原始字节。服务端的路由键是 `(network_id, service_id)` → 所有者连接（每个隧道只属于一个所有者）。
- 所有者并发控制：所有者连接跨全部自有隧道的活动入站流总数达到 `limits.max_relay_streams_per_owner` 时，对请求者重置 `RelayErrTooManyStreams`（不向所有者发流，或回收已开流）。请求者并发/速率超限同理在打开前拒绝。所有者连接恰好断开/被接管 → 请求者流重置 `RelayErrOwnerOffline`。
- 所有者收到前导帧后：解析并按 §5.9.10 校验（`network_id` 为本会话网络；`service_id` 必须是本机自有且本地登记存在的隧道，`protocol=="tcp"`；参数与本机登记一致——若服务端参数已变，旧前导可能仍指向旧 `local_port`，所有者应以本地最新登记为准，无法匹配则重置 `RelayErrServiceNotFound`）；然后 `net.DialTimeout("tcp4", "127.0.0.1:"+localPort, 5s)`（目标严格 `127.0.0.1` 与本地登记端口）。
  - 拨号失败：所有者对该流 `CancelWrite(RelayErrLocalConnectFailed)`（并可 `CancelRead`）；服务端把错误码传播给请求者流（`CancelWrite(RelayErrLocalConnectFailed)` 等），请求者关闭/中止本地连接。
  - 前导非法/未知服务：所有者重置 `RelayErrProtocolError` / `RelayErrServiceNotFound`，服务端同样传播。
- 所有者对同一 `service_id` 的多个并发请求流可独立拨号本机 `local_port`（由本地服务决定是否接受多连接）。

### 6.3 字节桥接与关闭语义

- 认证后两条流上除首帧前导外不再有任何帧/长度前缀，全部为原始 TCP 字节；建议转发缓冲 32 KiB。
- **半关闭传播**：每个方向 `io.Copy` 正常结束后对目标 `Close()`（FIN）；一侧 EOF 只关闭另一侧写方向，另一方向继续直到自身 EOF/错误；两端结束后释放流与计数。请求者发送方向结束（FIN）应传播到所有者本地目标连接（CloseWrite 或等价）；所有者本地目标回复结束传播到请求者。若实现无法表达 TCP 半关闭，至少须保证 FIN 后仍能读回另一方向剩余数据（协议推荐全双工半关闭）。
- **错误传播**：任一侧读/写返回 `*quic.StreamError` 时，向另一侧对应流 `CancelWrite(该错误码)`/`CancelRead` 并结束；本地目标连接被重置等本地 TCP 错误由所有者/请求者以 `RelayErrLocalConnectFailed` 或 FIN 收尾，不得伪装成成功。
- 服务端不解析/记录/缓存负载；只在内存中复制。
- **回收**：网络删除、隧道删除/参数修改、启停、锁定、配额/访客保留变化、请求者/所有者断开、房主离线/接管、成员被踢、服务端停机时，服务端必须重置/关闭相关流并清理计数，避免泄漏；所有者/请求者客户端在连接断开时关闭全部对应本地转发连接。回收时按 §5.6.8 选择请求者流重置错误码。
- 不设强制单流空闲超时（长连接游戏可长时间空闲）；连接级保活维持在线；按资源上限/速率拒绝新流。

### 6.4 中继流错误码（`protocol.RelayErrorCode` → `quic.StreamErrorCode`）

| 值 | 常量 | 文本 | 含义 |
|---|---|---|---|
| `0x2001` | `RelayErrProtocolError` | `PROTOCOL_ERROR` | 前导帧非法/超限、协议字段非 tcp、流顺序违规 |
| `0x2002` | `RelayErrServiceNotFound` | `SERVICE_NOT_FOUND` | 隧道不存在/协议不匹配；隧道被删除、参数变更或踢出导致旧映射失效 |
| `0x2003` | `RelayErrOwnerOffline` | `OWNER_OFFLINE` | 隧道所有者不在线/未绑定网络（含房主离线时房主自有隧道；接管时旧流回收） |
| `0x2004` | `RelayErrForbidden` | `FORBIDDEN` | 未认证/未绑定该网络/角色不符；请求者请求自己拥有的隧道 |
| `0x2005` | `RelayErrTooManyStreams` | `TOO_MANY_STREAMS` | 请求者并发请求流或所有者并发入站流达到上限 |
| `0x2006` | `RelayErrRateLimited` | `RATE_LIMITED` | 打开中继流速率超限 |
| `0x2007` | `RelayErrLocalConnectFailed` | `LOCAL_CONNECT_FAILED` | 所有者连接本机 `127.0.0.1:local_port` 失败，经服务端传播给请求者 |
| `0x2008` | `RelayErrNetworkDeleted` | `NETWORK_DELETED` | 网络被房主显式删除 |
| `0x2009` | `RelayErrTunnelDisabled` | `TUNNEL_DISABLED` | 隧道所有者已停用（`enabled=false`） |
| `0x200A` | `RelayErrTunnelLocked` | `TUNNEL_LOCKED` | 隧道被管理员或房主锁定 |
| `0x200B` | `RelayErrQuotaDisabled` | `QUOTA_DISABLED` | 隧道因玩家配额被强制禁用 |
| `0x200C` | `RelayErrGuestRetained` | `GUEST_RETAINED` | 隧道为访客保留，不可路由 |

### 6.5 主动回收时请求者流的重置码

服务端在状态变化/所有者离线时主动重置请求者流，使用：`RelayErrTunnelDisabled`（所有者停用）、`RelayErrTunnelLocked`（锁定/升级）、`RelayErrQuotaDisabled`（配额重算）、`RelayErrGuestRetained`（降访客）、`RelayErrOwnerOffline`（所有者断线/房主离线/接管）、`RelayErrServiceNotFound`（隧道删除/参数变更/踢出删隧道）、`RelayErrNetworkDeleted`（网络删除）。所有者侧对应流关闭/重置；客户端关闭对应本地 TCP 连接。

---

## 7. UDP 中继（QUIC DATAGRAM，多所有者）

UDP 无连接：任一已绑定会话（房主/管理员/玩家/访客）作为请求者，为每个本地流 `(network_id, service_id, 本地游戏源地址)` 分配一个请求者侧 `flow_id`；服务端为该流在**目标隧道所有者连接**上分配唯一 `route_id`（写入数据报头 `flow_id` 字段，逐跳改写）；所有者客户端按 `(network_id, service_id, route_id)` 维护到 `127.0.0.1:local_port` 的 UDP 套接字。服务端**不重组**，逐数据报校验、改写 `flow_id` 并转发；**所有者与请求者客户端**负责分片与重组。同一连接可同时是请求者与所有者；请求者不得请求自己拥有的隧道。

### 7.1 数据报头（40 字节，网络字节序）

```text
偏移  大小  字段        说明
0     1     version     = 0x02（gamelink/2；布局与 40 字节头沿用 v1）
1     1     kind        = 0x01（UDP 分片）
2     1     flags       保留，必须为 0
3     1     reserved    保留，必须为 0
4     4     flow_id     uint32 非零；逐跳语义见下
8     4     msg_id      uint32；同一 flow 内每发送一条新 UDP 消息递增（回绕自然处理）
12    2     frag_index  uint16；0 起
14    2     frag_count  uint16；≥1，且 frag_index < frag_count
16    8     service_id  原始 8 字节
24    16    network_id  原始 16 字节
40    N     chunk       分片数据；N ≤ max_datagram_size - 40（默认 ≤1160）且 ≤1160
```

- `flow_id` 逐跳语义：
  - **请求者 → 服务端**：请求者为每个本地流分配在其连接内唯一的非零 `flow_id`（随机或带随机起点的计数器；同一 flow 生命周期内保持不变）；服务端以 `(请求者连接, network_id, service_id, flow_id)` 识别请求者 flow。
  - **服务端 → 所有者**：服务端把 `flow_id` 改写为自己分配的、在**该所有者连接内唯一**的非零 `route_id`。
  - **所有者 → 服务端**：原样回显 `route_id`（所有者不感知请求者 flow_id）。
  - **服务端 → 请求者**：按 `route_id` 查表把 `flow_id` 改回请求者原始值。
- `msg_id`：发送端对同一 flow 的每条新 UDP 消息使用新 `msg_id`（+1，uint32 回绕）。重组键 `(network_id, service_id, flow_id, msg_id)`（所有者侧 `flow_id` 即 `route_id`；请求者侧为自己的 `flow_id`）。
- 单条 UDP 载荷上限 65507 字节（`protocol.MaxUDPPayloadSize`）；默认 `max_datagram_size=1200` 时每条消息最多 57 分片。零长度载荷合法（单分片、`frag_count=1`、仅 40 字节头、无分片数据）。
- 每个 QUIC DATAGRAM 承载一个完整中继数据报（头 + 一个分片），应用层载荷总长 ≤ 通告的 `limits.max_datagram_size`（≤1200 硬上限）。
- Go 辅助（`pkg/protocol`）：`DatagramHeader`、`EncodeDatagram`、`DecodeDatagram`、`FragmentUDP(h, payload, maxDatagramSize)`、`Reassembler`（`NewReassembler`、`Add(pkt, now)`）。`DatagramVersion = 2`。

### 7.2 请求者客户端发送（本地 → 中继）

1. 本地 UDP 套接字只绑定本网络 `LoopbackIP:external_port`（仅针对**非自有且在线**的 UDP 隧道）。收到来自本地游戏源地址 `src` 的数据报 `payload`：
2. 以 `(service_id, src)` 查本地 flow；不存在则新建 `flow_id`（非零、在本连接活动 flow 中唯一）与消息计数 `msg_id`（活动请求 flow 数 < `limits.max_udp_flows_per_conn`，超限丢弃新流数据报）。
3. 取 `maxDatagramSize = min(limits.max_datagram_size, protocol.MaxRelayDatagramSize)`；调用 `FragmentUDP(DatagramHeader{Version: 2, Kind: 1, FlowID: flowID, MsgID: nextMsgID(flow), ServiceID: serviceID, NetworkID: 会话 networkID}, payload, maxDatagramSize)`；对每个分片 `conn.SendDatagram(pkt)`。每条新消息 `msg_id` 递增一次（非每分片）。
4. QUIC 数据报不重传：发送失败/过大（`DatagramTooLargeError`）丢弃该消息（UDP 语义），不得阻塞控制流。
5. flow 空闲超过 `limits.udp_flow_idle_seconds`（双向均无流量）后本地回收（不得早于服务端超时提前丢弃仍可能有回复的 flow；建议客户端空闲超时 ≥ 服务端值）。
6. 发送到自有隧道（非请求路径）的数据报只可能来自所有者回复路径（见 §7.4），不得把本地游戏流量发往自有隧道映射（不应存在该映射）。

### 7.3 服务端处理

每个已认证连接有独立数据报接收循环 `conn.ReceiveDatagram(ctx)`。服务端**先按 `(network_id, service_id)` 查找隧道并比较该隧道所有者是否为发送连接**来区分方向：

- **发送连接不是该隧道所有者（请求者路径）**：`DecodeDatagram` 校验（版本 0x02/kind/flags/reserved/flow_id/分片计数/非零 ID/总长/分片长度）；非法 → 静默丢弃。校验会话已认证且已绑定网络：房主会话的 `network_id` 必须是已打开网络；成员会话的 `network_id` 必须等于其绑定网络；否则丢弃。校验隧道存在且 `protocol=="udp"`；若请求者就是所有者 → 丢弃（见所有权判定）。按 §6.1 的 5→8 状态优先级检查隧道可路由性（访客保留/锁定/配额禁用/未启用 → 丢弃）与所有者在线（→ 丢弃）。按限速（单连接/单网络数据报）→ 超限丢弃。
  - 以 `(请求者连接, network_id, service_id, flow_id)` 查请求者 flow 映射：
    - 不存在：请求者活动 flow 数 ≥ `limits.max_udp_flows_per_conn` → 丢弃；所有者连接活动路由数 ≥ `limits.max_udp_routes_per_owner` → 丢弃；否则分配新的非零 `route_id`（在所有者连接内活动路由唯一；可在整个所有者连接生命周期内唯一或仅活动唯一，但不得与同连接其他活动路由冲突）并建立映射 `route_id → {请求者连接, 原始 flow_id, network_id, service_id, 最后活动时间}`，同时登记请求者 flow 占用。
    - 命中：更新最后活动时间。
  - 复制头部并把 `flow_id` 改为 `route_id`（其余字段不变：`version`、`kind`、`msg_id`、分片序号、`service_id`、`network_id`、分片内容），通过所有者连接 `SendDatagram`；失败则丢弃。
- **发送连接是该隧道所有者（所有者回复路径）**：`DecodeDatagram` 校验；会话已认证且绑定网络（成员自身网络 / 房主已打开网络）。以 `(所有者连接, flow_id=route_id)` 查路由表：必须存在且 `route.NetworkID == pkt.NetworkID`、`route.ServiceID == pkt.ServiceID`（且该隧道仍属此所有者）；否则丢弃。受单连接/单网络限速；更新最后活动时间；把 `flow_id` 改回请求者原始值，向请求者连接 `SendDatagram`；失败丢弃。
- **空闲回收**：路由自最后活动时间起超过 `limits.udp_flow_idle_seconds` 无任何方向流量即删除（周期清扫 + 访问惰性检查）；同时释放请求者 flow 占用。之后旧 `flow_id`/`route_id` 数据报被丢弃；新数据报会建立新路由。
- **回收触发**：网络删除、隧道删除/参数变更、所有者停用/锁定/配额禁用/访客保留、请求者或所有者断开/接管、踢出成员、房主离线（房主自有隧道）等立即删除相关路由（已排队数据报丢弃并因无路由被丢弃）。金额/数量/速率上限见 §11。
- 服务端不重写分片内容、不缓存重组状态、不记录负载；仅 40 字节头校验 + `flow_id` 改写。数据报处理不得阻塞控制流。
- 请求者请求自己拥有的隧道：由于方向判定按“隧道所有者是否为发送连接”，该连接发往自有隧道的数据报一律按所有者回复路径解释（`flow_id` 视为 `route_id`）；没有对应路由即丢弃。TCP 则直接 `RelayErrForbidden`（§6.1）。因此协议禁止自请求且客户端不得为自有隧道建映射。

### 7.4 所有者客户端转发（中继 → 本地）

对每个已绑定网络连接，作为所有者启动数据报接收循环（与请求者接收共用，见 §7.5；按隧道所有权分流）：

1. 收到数据报：`DecodeDatagram`；`network_id` 必须为本会话已绑定网络；`(network_id, service_id)` 必须是自己拥有的 UDP 隧道（否则若为非自有隧道则按请求者路径处理，见 §7.5）；`flow_id` 为不透明 `route_id`；超限/非法丢弃。
2. 用 `protocol.Reassembler`（建议 `MaxInFlight=64`、`Timeout=5s`）按 `(network_id, service_id, route_id, msg_id)` 重组；不完整分片超时/淘汰则丢该消息。
3. 完整消息：以 `(network_id, service_id, route_id)` 查本地所有者 UDP flow；不存在则创建 `net.DialUDP("udp4", nil, 127.0.0.1:local_port)`（本地登记端口；目标严格 `127.0.0.1`；活动所有者 flow 数 ≤ `limits.max_udp_routes_per_owner`，超限丢弃并回收最旧空闲 flow 或拒绝新 flow），并启动该套接字的读取协程。
4. 把完整 UDP 载荷作为**单个数据报**写入该套接字（`Write`）；写失败忽略（UDP）。
5. 读取协程收到来自 `127.0.0.1:local_port` 的回复（≤65507）：对该 flow 分配下一 `msg_id`，`FragmentUDP(DatagramHeader{Version: 2, FlowID: route_id, MsgID: msgID, ServiceID, NetworkID}, reply, maxDatagramSize)`，逐个 `SendDatagram` 发回服务端；读错误退出并回收 flow。
6. flow 空闲超过 `limits.udp_flow_idle_seconds` 关闭套接字并删除；之后旧 route 新数据报到达时按新 flow 重新建立套接字。所有者离线/停用/锁/配额/访客保留/隧道删除时客户端亦应清理对应本地 UDP 套接字；服务端路由已回收。

### 7.5 请求者客户端接收（中继 → 本地）

1. 同一连接的接收循环：`DecodeDatagram`；`network_id` 须为本会话绑定网络；(1) 若 `(network_id, service_id)` 是自己拥有的隧道 → 交 §7.4 所有者路径（`flow_id` 为 `route_id`）；(2) 否则按请求者路径：`(service_id, flow_id)` 须对应本地活动请求 flow（否则丢弃，如已回收/过期/非本网络映射）；`flow_id` 已是自己的原始值（服务端已改写）。
2. `Reassembler` 按 `(network_id, service_id, flow_id, msg_id)` 重组；完整消息通过本地监听套接字 `WriteToUDPAddrPort(payload, flow.localSource)` 发回发起该 flow 的本地游戏源地址（源地址显示为 `127.77.x.y:external_port`）。重组超时/丢分片丢该消息；flow 空闲超时回收。
3. 快照中隧道下线/删除/变自有/参数变化时撤销对应请求 flow 映射并关闭本地监听（若有）。

### 7.6 限制与丢包特性

- QUIC DATAGRAM 不可靠、不重传；路径 MTU 不足可能丢弃（`SendDatagram` 返回错误）；分片越多丢失概率越高。载荷 ≤ `max_datagram_size - 40`（默认 1160 字节）无需分片。
- 超限（数据报非法/超长、flow/路由达上限、限速、所有者离线、隧道不可路由、跨网络/未授权、自请求）一律**静默丢弃**（UDP 无错误信令；客户端可用快照中的 `online`/锁状态提示）。
- `udp_flow_idle_seconds` 到期回收路由与客户端 flow；新本地数据报自动建新 flow（动作上等同 UDP NAT 映射超时）。
- 服务端不检查/记录应用负载；不保证顺序/送达/不重传。
- 每连接数据报速率、每网络数据报速率与每网络中继字节速率（TCP+UDP 合计；超限时 TCP 背压、UDP 丢弃）按 §11.3 执行；所有多所有者路径共用同一网络额度。

---

## 8. 错误码总表

### 8.1 控制响应 `APIError.code`（`pkg/protocol/errors.go`）

| 代码 | 含义 / 典型触发 |
|---|---|
| `BAD_REQUEST` | 载荷字段校验失败（缺字段/零 ID、非法名称/昵称/设备名/端口/协议、角色值非法、JSON 类型错误等） |
| `UNSUPPORTED_VERSION` | `HELLO.protocol` 非 0 且 ≠ 2 |
| `UNAUTHORIZED` | `HOST_AUTH` 或 `MEMBER_RESUME` 签名验证失败 |
| `FORBIDDEN` | 当前角色/身份/所有权/可见范围无权执行（越权管理、改他人参数、请求他人/已绑定外网络等） |
| `NOT_AUTHENTICATED` | 尚未认证却发送需认证的请求 |
| `ALREADY_AUTHENTICATED` | 已认证连接再次发送认证请求 |
| `RATE_LIMITED` | 触发限流；可附 `retry_after_ms` |
| `SERVER_BUSY` | 服务端全局连接/资源耗尽，稍后重试 |
| `UNSUPPORTED_MESSAGE` | 未知请求类型 |
| `INTERNAL` | 服务端内部错误/持久化失败（message 不得泄露敏感细节） |
| `NETWORK_NOT_FOUND` | 网络不存在、已删除，或房主会话未在本连接创建/打开该网络 |
| `NETWORK_EXISTS` | `NETWORK_CREATE` 的 `network_id` 已存在 |
| `NETWORK_LIMIT` | 达到 `limits.max_networks` |
| `MEMBER_NOT_FOUND` | 目标/成员记录不存在（含已离开） |
| `MEMBER_LIMIT` | 达到 `limits.max_members_per_network` |
| `FINGERPRINT_IN_USE` | 同网络已有成员（含离线）绑定该设备指纹哈希 |
| `FINGERPRINT_MISMATCH` | `MEMBER_RESUME` 上报指纹哈希与成员绑定值不一致 |
| `DEVICE_BANNED` | 设备指纹哈希在该网络被永久拉黑（被踢出）；`MEMBER_JOIN`/`MEMBER_RESUME` 均拒绝，即使有新邀请码 |
| `INVITE_INVALID` | `MEMBER_JOIN`：无对应 active 邀请记录（未创建/已替换/已撤销/已失效）或邀请者已无效 |
| `INVITE_EXPIRED` | `MEMBER_JOIN`：邀请记录有效但已过期（仅阻止新加入） |
| `INVITE_TTL_INVALID` | `INVITE_CREATE`：`ttl_seconds` 不属于当前角色允许预设（玩家必须且只能 600） |
| `INVITE_CONFLICT` | `INVITE_CREATE`：`key_hash` 与该网络已有邀请记录冲突（禁止复用） |
| `INVITE_NOT_FOUND` | `INVITE_REVOKE`：该 `invite_id` 在网络中不存在 |
| `INVITE_NOT_ACTIVE` | `INVITE_REVOKE`：记录存储状态已非 active（已替换/撤销/失效/已落盘过期） |
| `TUNNEL_NOT_FOUND` | 指定 `service_id` 的隧道不存在 |
| `TUNNEL_EXISTS` | 该网络已有相同 `service_id`（创建冲突） |
| `TUNNEL_LIMIT` | 达到 `limits.max_tunnels_per_network` |
| `PORT_CONFLICT` | 同网络内 `(protocol, external_port)` 已被其他隧道占用 |
| `QUOTA_EXCEEDED` | 玩家自有声明隧道已达 2 条仍创建，或启用 `quota_disabled=true` 的隧道 |
| `TUNNEL_LOCKED` | 所有者尝试启用被管理员/房主锁定的隧道（含接管升级后的 host 锁） |
| `TUNNEL_NOT_LOCKED` | `TUNNEL_UNLOCK` 目标当前没有锁 |
| `TUNNEL_RETAINED` | 访客保留隧道：不可启用（`enabled=true`）或修改参数；仅可删除 |
| `VLAN_UNSUPPORTED` | （v0.2.5）服务端未启用/不支持 VLAN；客户端亦须把 `UNSUPPORTED_MESSAGE` 视为不支持 |
| `VLAN_ROOM_NOT_FOUND` | 指定 `room_id` 在该网络不存在 |
| `VLAN_ROOM_LIMIT` | 达到 VLAN 能力通告的 `max_rooms_per_network` |
| `VLAN_ROOM_NAME_CONFLICT` | 同网络已有同名房间 |
| `VLAN_SUBNET_CONFLICT` | 房间子网与同网络其他房间重叠 |
| `VLAN_INVALID_SUBNET` | 子网非规范 IPv4 CIDR、前缀不在 `/16../29`、或不在 RFC1918 私网 |
| `VLAN_INVALID_RANGE` | 自动池/静态范围非法（越界、倒置、含网络/广播地址、静态与自动池重叠、静态范围只填一端） |
| `VLAN_NOT_JOINED` | `VLAN_LEASE_REQUEST` 时调用者在目标房间没有租约 |
| `VLAN_ALREADY_JOINED` | 已在其他房间持有租约（全局单房间），或已在本房间以不同 mode/IP 重复 JOIN |
| `VLAN_POOL_EXHAUSTED` | 自动分配池无空闲地址 |
| `VLAN_LEASE_LIMIT` | 达到 `max_leases_per_room`（含离线保留租约） |
| `VLAN_IP_CONFLICT` | 静态请求 IPv4 已被本房间其他参与者租用 |
| `VLAN_IP_NOT_ALLOWED` | 静态请求 IPv4 不在房间允许的静态范围/可用主机范围内 |

Go 常量：`protocol.Code*`。客户端按 `code` 分支，不解析 `message`。

### 8.2 连接级应用错误码（`CONNECTION_CLOSE`，`quic.ApplicationErrorCode`）

| 值 | 常量 | 文本 | 含义 |
|---|---|---|---|
| `0x1001` | `ConnErrProtocolError` | `PROTOCOL_ERROR` | 帧格式非法/超限、首帧非 HELLO、重复 HELLO、单向流/多余流、消息顺序或角色严重违规、`HELLO.protocol` 不支持 |
| `0x1002` | `ConnErrAuthFailed` | `AUTH_FAILED` | 认证失败或认证超时（随失败响应后关闭） |
| `0x1004` | `ConnErrKicked` | `KICKED` | 当前成员被踢出（权威信号） |
| `0x1005` | `ConnErrGoingAway` | `GOING_AWAY` | 服务端优雅停机，或会话/房主绑定被新连接接管替换 |
| `0x1006` | `ConnErrNetworkDeleted` | `NETWORK_DELETED` | 成员所在网络被房主显式删除 |
| `0x1007` | `ConnErrServerBusy` | `SERVER_BUSY` | 全局/单 IP 连接数已满拒绝服务 |
| `0x1008` | `ConnErrRateLimited` | `RATE_LIMITED` | 触发限流被服务端断开（持续滥用） |

`reason` 仅短 ASCII 说明，不得含密钥/载荷。未知应用错误码按普通断开处理（可重连）。

**v0.2.6 失败关闭 reason 兜底后缀（向后兼容；不改变关闭码、消息与错误码语义）**：权威失败响应（`MEMBER_JOIN`/`MEMBER_RESUME`/`HOST_AUTH`/`HELLO` 等认证与版本校验失败）后的 `CONNECTION_CLOSE` reason 形如 `<短说明>; code=<API错误码>`（例 `auth failed; code=INVITE_INVALID`、`auth failed; code=DEVICE_BANNED`、`auth rate limited; code=RATE_LIMITED`、`unsupported protocol version; code=UNSUPPORTED_VERSION`）。`code=` 之后为 §8.1 的公开 API 错误码（大写字母、数字、下划线，长度 1..64）；客户端仅在未收到 `*protocol.APIError` 失败响应帧时取 reason 中**最后一个** `; code=` 后缀还原等价 API 错误码并走与收到失败帧相同的分类（`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 仍为非终态），有失败帧时始终以帧内 `code/message/retry_after_ms` 为准；旧客户端忽略后缀仍按本表关闭码回退，新客户端对旧服务端无后缀/非法后缀保持旧回退。`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY` 等事件关闭以及无失败响应的关闭 reason 不含该后缀、语义不变。

### 8.3 中继流错误码

见 §6.4（`0x2001–0x200C`）。

---

## 9. 安全要求与边界

### 9.1 信任模型与加密边界（文档必须如实表述）

- 每段客户端↔服务端 QUIC 连接由 TLS 1.3 加密并完整性保护；客户端固定服务端证书指纹，可抵御针对该固定指纹的被动窃听与主动中间人。
- **服务端是中继终点**：它终止 QUIC/TLS 并在内存中把字节/数据报从一条连接转发到另一条连接，因此**能接触明文负载**。本协议不提供端到端加密；服务端必须作为受信任组件加固（最小权限、非 root、只读根文件系统、不记录负载/密钥）。
- 服务端不得在日志、错误信息、指标标签中记录：建房密钥、邀请密钥明文或哈希、设备种子/私钥、签名、原始设备标识、设备指纹哈希原文（内部比对除外）、中继负载、完整数据报；允许记录：时间、连接数、网络/成员/隧道计数、错误码、`host_key_id`、网络/成员 ID 的截断形式。
- **邀请码是持有即凭证**：泄露给谁，谁就能在有效期内以访客身份加入该网络；过期/撤销/替换只阻止新加入，不撤销既有成员；踢出成员会永久拉黑其设备指纹并作废其邀请记录，但要阻断其已分享的有效邀请码须撤销/替换该邀请码。
- **设备指纹**：客户端仅上报不可逆哈希，不上报原始硬件/系统标识；哈希是设备级稳定伪标识（不含网络盐），服务端/运营者可跨网络关联同一设备（仅在哈希相同且允许访问状态时）；服务端无法证明客户端真的读取了硬件——恶意/改装的客户端可伪造任意 32 字节哈希（可伪造边界，须在安全文档披露）。指纹同网络唯一 + 永久拉黑只对“诚实客户端如实计算”的设备构成强约束；它提高被踢设备重入成本，不是抗恶意客户端的硬件证明。指纹哈希不应作为密码学认证凭据：身份认证仍由设备 Ed25519 私钥签名 + 网络内唯一/拉黑服务端规则保证。
- 建房密钥一旦泄露，攻击者可完全控制服务端上的房主能力；服务端只保存派生公钥，`init` 明文只输出一次，房主应离线妥善保管。每台服务端一个全局房主主体，所有网络归其所有。

### 9.2 服务端强制检查清单（server-core / qa 对照）

1. 未认证连接：不分配任何网络/中继资源；只处理 `HELLO`/认证/`PING`；超过 `AuthTimeout` 关闭；未绑定/未认证连接的数据报与流一律拒绝/丢弃。
2. 角色权限：所有请求按会话当前角色与成员当前角色**实时**检查（§4.6 矩阵与 `pkg/protocol/roles.go` 辅助）；管理员不能管理管理员/房主、不能授予管理员/房主、不能锁/删管理员或房主隧道；房主不能改他人参数/启停；所有者始终可删自有隧道；访客不能建隧道/分享/启用保留隧道。越权返回 `FORBIDDEN`/相应错误码且无状态副作用。
3. 网络绑定：房主请求仅针对已在本连接 `CREATE`/`OPEN` 的网络（否则 `NETWORK_NOT_FOUND`）；成员请求仅针对自身网络（否则 `FORBIDDEN`）；房主可绑定多网络且绑定相互独立；成员会话仅绑定一个网络。
4. 持久化与生命周期：网络只由房主显式 `NETWORK_DELETE` 删除（须本连接已绑定）；房主断线仅置 `host.online=false` 并离线房主自有隧道/回收其路由，成员在线与其隧道继续可用；`state_file` v2 原子落盘/严格加载/拒绝 v1；重启后 `online` 复位并恢复其余状态与 revision；`state_file` 不含任何密钥明文/种子/私钥/负载。
5. 成员与指纹：`MEMBER_JOIN` 校验 active 邀请记录 + 邀请者当前角色 + 未过期 + 仅产生访客；同网络同指纹唯一（在线/离线均计）；拉黑指纹优先拒绝（即使新邀请码）；`MEMBER_RESUME` 校验签名 + 指纹一致 + 未拉黑；`MEMBER_KICK` 原子删除成员/其全部隧道/其邀请并永久拉黑指纹、断开并通知；被踢/拉黑/指纹错误路径不泄露敏感数据。
6. 邀请码：每邀请者至多一张 active；替换原子使旧码失效；TTL 按角色强制（玩家仅 600）；管理员降玩家/降访客/被踢使原 active 记录立即失效并广播；列表/撤销按角色可见范围过滤；邀请元数据响应/事件绝无 `invite_key` 明文或 `key_hash`；服务端日志/状态只存哈希；邀请历史超 128 时只淘汰最旧终态、不淘汰 active；过期只在读取派生、加入按服务器时钟判过期。
7. 昵称/设备名：规范化后校验宽度/字节/控制字符；允许重复；实时快照广播；只读设备名只来自字段校验后的上报。
8. 隧道与锁定/配额：同网络 `service_id`、`(protocol, external_port)` 唯一与总量上限；仅所有者可改参数/启停；玩家 ≤2 声明（含禁用/保留）；锁定只由有权限者施加（admin 仅玩家隧道→admin 级；host 追锁升级/仅房主可解 host 级）；所有者不能靠 `TUNNEL_SET_ENABLED(true)` 绕过锁/配额/访客保留；角色变更原子重算 `quota_disabled`/`guest_retained`/强制停用并回收不可路由流/路由；删除后玩家配额重算恢复；所有状态变化按 §5.6.8 回收中继资源。
9. 多所有者中继：TCP/UDP 仅按 `(network_id, service_id)` 路由到该隧道所有者连接；校验请求者为该网络已绑定会话（含所有角色）、非隧道所有者、隧道 `Routable(ownerOnline)`；锁定/配额禁用/访客保留/停用/所有者离线/跨网络/未授权全部拒绝或丢弃；服务端向所有者连接发起流/数据报（所有连接同一规则）；所有者返回的 `route_id` 必须匹配其连接上的路由及 `network_id/service_id`；`route_id` 在所有者连接内唯一、与请求者 `flow_id` 空间隔离；分片/超时/限流/大小上限沿用；回收完整无泄漏。
10. 资源上限：全局连接数、每 IP 连接/握手速率、认证失败/入站尝试、每连接控制请求速率、网络数、每网络隧道/成员数、请求者/所有者并发流与 UDP flow/路由数、控制帧/前导/数据报长度、每连接/每网络数据报速率、每网络字节速率——按配置与协议硬上限取较小值执行。默认值见 §11。
11. 恶意输入：超长帧长度、非法十六进制、零 ID、未知类型、超大分片计数、错 JSON 类型、畸形前导/数据报、重复认证、并发流洪泛、超大/恶意 `nickname`/名称/邀请记录洪泛均不得 panic、不得阻塞其他连接/网络、不得越权分配资源；每连接 recover 边界与写截止时间；慢客户端不得拖垮全局。
12. 全局单写者：每连接控制流写入通过互斥（`FrameWriter`）串行化；同一网络状态变更串行化；落盘成功后才对客户端确认成功。
13. 状态文件只含 §5.8.3 所列元数据；服务端不读取/转发任何玩家游戏内容到日志或磁盘。

### 9.3 客户端强制检查清单（client-core / qa 对照）

1. 回环映射只监听 `127.77.0.0/16` 中本网络独占地址与快照内非自有在线隧道的 `external_port`；不得绑定 `0.0.0.0`/`::`/其他回环/非映射地址；不得为自有隧道建映射。
2. 同一电脑多网络：每网络独立 `LoopbackIP`、独立 QUIC 连接、独立身份/角色/快照/隧道表；一个网络的本地连接/数据报绝不发往另一网络的服务或连接；相同端口可并行监听在不同回环 IP 上。
3. 所有者的拨号/转发目标只能是 `127.0.0.1` + 自己本地登记的 `local_port`；绝不信任服务端前导/数据报中的任何地址/端口（线格式中无端口字段）；`STREAM_HELLO`/数据报的 `network_id/service_id` 必须匹配本机登记的自有隧道。
4. 请求者只接受到达本网络回环映射的本地连接/数据报；发往服务端的 `STREAM_HELLO`/数据报只带 `network_id/service_id/flow_id`，不带任意目标主机/端口；只对非自有且 `online=true` 的隧道映射/发起中继。
5. 指纹：成员用邀请码内证书指纹固定；房主首次 TOFU 须用户确认后才发送建房密钥并持久化指纹；之后指纹不符必须失败。设备指纹哈希本地计算、只上报哈希；本机缓存绑定哈希，变化即作废本地身份；绝不把原始标识落盘/外传/写日志。
6. 敏感字段：建房密钥、自己的邀请密钥明文、设备种子只进 DPAPI 加密存储/内存（非 Windows 仅测试回退）；不写入普通配置、日志、崩溃提示；日志只显示脱敏信息（昵称/设备名/服务名/错误码/截断 ID）。不缓存他人密钥。
7. 被踢/拉黑/网络删除/指纹变化：进入终态并停止重连，清除对应凭据/自己邀请明文，提示原因；不自动用旧邀请码静默重入。
8. 角色/权限 UI 与服务端一致（管理员无管理管理员/房主入口；玩家/访客无越权入口）；展示规则符合 §5.9.4；邀请时长玩家固定 10 分钟不可自选；锁定/配额/访客保留不可被任何客户端操作（含托盘批量开关）绕过。
9. 断线时不遗留监听/转发/UDP 套接字或 goroutine 泄漏；退出时关闭全部本地套接字与 QUIC 连接；仅隐藏到托盘时不退出（由 GUI 维护进程与连接）；显式退出/删除网络语义分离。
10. 收到 `ConnErrKicked`/`ConnErrNetworkDeleted` 为权威终态；`EVENT_GOING_AWAY{replaced}` 的旧连接不再重连。

### 9.4 已知限制（须在安全文档中如实披露）

- 服务端可见明文中继内容（§9.1）；不是 VPN/端到端加密工具，定位为受信任中继。
- 建房密钥为单因素高熵共享密钥（无 2FA/多房主）；每台服务端一个房主主体，所有持久化网络归同一房主。
- 设备指纹为客户端自报的不可逆哈希，无法防伪造/重放（诚实设备强约束，非硬件证明）；被踢设备的永久拉黑以同网络同指纹为限；更换硬件/重装导致指纹变化后成为新设备身份（旧记录留待管理员踢出）；指纹不含网络盐，跨网络可被服务端关联。
- 邀请码为持有即凭证且可重复使用至过期/替换/撤销；踢人不能阻断已分享给多人的有效邀请码（需撤销/替换）。邀请过期不撤销既有成员；离线成员记录与隧道保留至踢出/网络删除。
- 房主离线期间房主自有隧道不可用（成员自有隧道可用）；成员可凭有效邀请加入/恢复，但房主离线时无法建新隧道（新加入者仅访客）。
- 服务端看到客户端 IP 与流量元数据；按 IP 限速可能误伤 NAT 后多用户（可调高配置）。
- （v0.2.5 可选 VLAN）覆盖层仅 IPv4 私网 L3：无 IPv6/无出口网关/无 DHCP；数据面基于不可靠 QUIC DATAGRAM；租约无 TTL 且离线保留占用 IP；全局单房间；具体效果与真实 Wintun/防火墙/双机发现等边界见 [virtual-lan.md](virtual-lan.md) §13。
- UDP 大包分片在 QUIC DATAGRAM 下不可靠；高丢包链路会丢大包。
- 同机多网络依赖 `127.77.0.0/16` 回环网段；非 Windows 测试回退的密钥存储不提供 DPAPI 保护；非 Windows 硬件指纹为测试回退。
- 房主会话接管意味着同一建房密钥的第二个房主客户端 `NETWORK_OPEN` 会顶掉旧会话在该网络的绑定；建议同一网络只运行一个房主实例。
- `state_file` 为空时服务端重启丢失全部网络；未配置卷备份/落盘失败可能导致数据丢失。
- 邀请历史上限 128/网络（只淘汰最旧终态）；超长生命周期网络的历史邀请不再可见（不影响 active 与当前状态）。
- 控制帧/快照大小与资源上限相关：服务端必须按 §3.3 保证 `max_control_payload` 足以容纳其允许的最坏快照/邀请列表；默认配置已满足；若运维调高成员/隧道上限而未相应核对，可能触发帧超限（协议硬上限 1 MiB 覆盖硬上限资源的最坏转义体积）。

---

## 10. 邀请码、密钥与指纹格式

### 10.1 建房密钥（host key）与房主认证密钥对

- 生成：`protocol.GenerateHostKey()` → 32 字节 `crypto/rand` → 文本 `glhost_` + z-base-32（小写，52 字符，总长 59）。示例（合成）：`glhost_yrbygbyfyadoonekbcgy4doxnyetrrawnwmbqgy3depta8e6dhoy`（raw = 0x01..0x20）。
- 解析：`ParseHostKey(s)` 大小写不敏感，忽略空白与 `-` 分组，拒绝全零密钥与错误长度。
- 派生（确定性，**v2 域分离**）：

```text
seed        = SHA-256( ASCII("gamelink/v2/host-key-derive") || raw32 )
host_priv   = Ed25519_NewKeyFromSeed(seed)
host_pub    = Ed25519_Public(host_priv)
host_key_id = hex( SHA-256( ASCII("gamelink/v2/host-key-id") || host_pub )[0:8] )   // 16 位 hex
```

- 合成示例（raw=0x01..0x20）：`host_pub = de46e9694653a978c04c2b2b6887c1fad1e7bed9b354ce01a921c8c8ff63c5cd`，`host_key_id = 2cd2bb913640d2ce`。
- 服务端 `init`：生成建房密钥 → 派生公钥 → 仅保存 `host_public_key`；明文只在 stdout 输出一次；不得写配置/日志/状态文件。v0.2 配置 `version=2`；旧 v0.1.x 配置/公钥因派生标签变更而不兼容，需重新 `init`。
- 房主认证签名输入：`ASCII("gamelink/v2/host-auth\n") || nonce[32]`；Ed25519 签名 64 字节。

### 10.2 设备身份与恢复签名

- `protocol.GenerateDeviceSeed()` → 32 字节种子（敏感）；`seed.PublicKey()` 32 字节 Ed25519 公钥；`seed.PrivateKey()` 64 字节私钥。
- 恢复签名输入：`ASCII("gamelink/v2/member-resume\n") || nonce[32] || network_id[16] || member_id[16]`。`DeviceSeed` 与设备公钥按成员网络独立；指纹哈希与设备公钥在 `MEMBER_JOIN` 时一同登记，成员存续期间不可更改。

### 10.3 邀请密钥与哈希

- `protocol.NewInviteKey()` → 32 字节（256 bit）随机邀请密钥（每个邀请者本地生成）。
- 发给服务端登记/比对的值：`key.Hash() = SHA-256( ASCII("gamelink/v2/invite-key") || key32 )`（`InviteKeyHash`，64 位 hex）。
- 服务端只保存 `key_hash`；成员 `MEMBER_JOIN` 发送明文 `invite_key`（TLS 内），服务端计算 `Hash()` 后与存储 `key_hash` 常量时间比较；明文不落盘、不记录。
- 合成已知向量：key = `404142...5f`（0x40..0x5f）→ `key_hash = c469ab7de8d6d72caf8250d830f554d2ec5ec6b495be04e0169628331eb6986f`。

### 10.4 邀请码文本格式（GLI2）

规范形式（`invite.Encode`）：

```text
GLI2-XXXXX-XXXXX-...-XXXXX
```

- 前缀 `GLI2`（版本 2）；`-` 后为 z-base-32 编码（字母表 `ybndrfg8ejkmcpqxot1uwisza345h769`，小写输出，每 5 bit 一组，末组右侧补 0），按每 5 字符用 `-` 分组，最后一组可不足 5 字符。总长 228 字符（合成测试输入时）。
- 解码（`invite.Decode`）：大小写不敏感；忽略所有 Unicode 空白与 `-`；要求前缀 `GLI2`——`GLI1...`、`GLI3...` → `ErrUnsupportedVersion`（旧 v0.1.x 邀请码不兼容）；z-base-32 必须规范（拒绝非零填充位/多余字符）；校验和不符 → `ErrChecksum`；payload version 必须为 0x02。

二进制载荷（编码前，网络字节序；布局与 v1 相同，版本字节/校验和域升级为 2）：

```text
偏移   大小        字段
0      1           version = 0x02
1      1           addr_len（1..255）
2      addr_len    server_address：ASCII "host:port"（域名 / IPv4 / 方括号 IPv6）
2+addr 32          cert_fingerprint = SHA-256(服务端叶子证书 DER)
...    16          network_id
...    32          invite_key（256 bit 随机邀请密钥）
...    8           expires_at = uint64 Unix 秒（0 = 长期有效）
末尾   5           checksum = SHA-256( ASCII("gamelink/v2/invite-checksum") || 之前全部字节 ) 的前 5 字节
```

- 地址校验：`protocol.ValidateServerAddress`（`host:port`，端口 1..65535 数字，主机 ASCII 域名/IPv4/方括号内纯 IPv6，无空白/控制/路径/scheme/zone；总长 ≤255 字节）；`NormalizeServerAddress(raw, 0)` 规范化裸主机名/IP（默认端口 443，裸 IPv6 自动加括号）。
- 有效期预设：`invite.TTL1Day`（24h）、`TTL3Days`、`TTL7Days`、`TTLNever`（0）、`TTLPlayer`（600s = 10min）；`ExpiryFromTTL(now, ttl)`、`ExpiryFromSeconds(now, ttlSeconds)`；`inv.IsExpired(now)` 为 `ExpiresAt != 0 && now.Unix() >= ExpiresAt`。`ValidTTLSeconds(role, ttlSeconds)` 与 `protocol.InviteTTLAllowed` 等价。
- 邀请码内 `expires_at` 必须等于服务端 `INVITE_CREATE` 返回记录的 `expires_at`；客户端按记录权威值编码。
- 邀请码内容只含网络标识、地址、证书指纹、有效期与邀请密钥，**不含邀请者/角色/邀请记录 id**；服务端以 `Hash(invite_key)` 关联记录。

**已知答案向量（合成测试数据；对应 `pkg/invite/invite_test.go`）**：

```text
ServerAddress   = "relay.example.com:443"
CertFingerprint = 0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20
NetworkID       = a0a1a2a3a4a5a6a7a8a9aaabacadaeaf
InviteKey       = 404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f
ExpiresAt       = 1800000000

GLI2-yekzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1yd54-f9c13-y
```

### 10.5 证书指纹

`Fingerprint = SHA-256(叶子证书 DER)`；`protocol.FingerprintFromCertDER(der)`。服务端证书由 `transport.GenerateSelfSignedCert` 生成（Ed25519、自签名、10 年），`transport.LoadServerCertificate(certPEM, keyPEM)` 加载并返回同一指纹。证书重签会改变指纹，邀请码与客户端固定值随之失效（需重新生成邀请码/重新固定）。

### 10.6 设备指纹哈希格式

- 类型：`protocol.DeviceFingerprintHash`（32 字节；JSON 64 位小写 hex）。
- 计算（**仅客户端本地**）：`protocol.HashDeviceFingerprint(parts ...string)`：

```text
DeviceFingerprintHash = SHA-256( ASCII("gamelink/v2/device-fingerprint\n")
                                 || for each part: uint32_be(len(part) bytes) || part )
```

  - `parts` 为客户端规范化后的稳定设备标识分量（建议带分量名前缀避免歧义）；Windows 示例：`MachineGuid` + 主板/SMBIOS UUID（读取失败的备用稳定项由 client 决定并文档化；不可读取易变项如 CPU 负载/当前 IP）。
  - 长度前缀防拼接歧义；域分离避免与裸 SHA-256 或其它协议哈希通用。原始分量绝不离开客户端、不写入配置/日志/服务端；非 Windows 测试回退以合成字符串调用同一函数。
- 合成已知向量（`parts = ["gamelink-test/machine-guid", "00112233-4455-6677-8899-aabbccddeeff"]`）：

```text
fingerprint_hash = 1751e6f2e5229e3c77600d9231b81f1b44375bd3bf9cec78519d47396ebff5db
```

- 服务端只校验：非零 32 字节格式；同网络成员指纹唯一（`FINGERPRINT_IN_USE`）；永久拉黑集合（`DEVICE_BANNED`）；`MEMBER_RESUME` 与绑定值一致（`FINGERPRINT_MISMATCH`）。服务端不保存原始分量、无法验证其真实性。

---

## 11. 配置模型、默认值与 state_file v2

共享 Go 模型：`pkg/config`（`ServerConfig`、`RateLimits`、`ClientConfig`、`HostProfile`、`NetworkProfile`、`TunnelProfile`、`InviteProfile`、`ClientSecrets`、`ServerState` 及持久化子类型、`LoadServer`/`LoadClient`/`ParseServerState`/`LoadServerState`/`SaveServerState`）。各 owner 可**追加**可选字段，不得更改既有字段语义/JSON 名。`ConfigVersion = 2`、`StateVersion = 2`。

### 11.1 服务端配置 `ServerConfig`（JSON，version=2 示例）

```json
{
  "version": 2,
  "listen": "0.0.0.0:443",
  "server_name": "Game Link Relay",
  "cert_file": "certs/server.crt.pem",
  "key_file": "certs/server.key.pem",
  "host_public_key": "<64 位 hex，由 v2 建房密钥派生>",
  "state_file": "data/state.json",
  "max_connections": 256,
  "limits": {
    "max_networks": 16, "max_tunnels_per_network": 32, "max_members_per_network": 32,
    "max_relay_streams_per_conn": 128, "max_relay_streams_per_owner": 1024,
    "max_udp_flows_per_conn": 64, "max_udp_routes_per_owner": 2048,
    "max_control_payload": 131072, "max_datagram_size": 1200, "udp_flow_idle_seconds": 60
  },
  "rate_limits": {
    "max_connections_per_ip": 32,
    "connection_attempts_per_second_per_ip": 20,
    "auth_failures_per_minute_per_ip": 10,
    "join_attempts_per_minute_per_ip": 20,
    "control_requests_per_second_per_conn": 50,
    "relay_opens_per_second_per_conn": 50,
    "datagrams_per_second_per_conn": 1000,
    "datagrams_per_second_per_network": 5000,
    "relay_bytes_per_second_per_network": 33554432
  },
  "log_level": "info"
}
```

- `ApplyDefaults()` 补零值字段默认值；`Validate()` 严格校验（`version` 必须为 2；v1 → 明确错误；`cert_file`/`key_file` 非空、`host_public_key` 非零、limits/ratelimits 范围、`log_level` 合法）。`.pem` 实际存在/格式由服务端启动时加载校验。未知字段忽略；相对路径相对于服务端进程工作目录。
- `listen` 可为 `:443`、`0.0.0.0:443`、`[::]:443` 等；仅 UDP/QUIC。`max_connections` 默认 256，范围 1..10000；超出以 `ConnErrServerBusy` 拒绝新连接。
- `state_file` 为空=纯内存（仅测试/临时，重启丢失网络）；生产必须设置并确保目录可写/备份；详见 §5.8.3。
- `init` 生成的文件（证书、私钥、配置、状态）不得提交仓库（`.gitignore` 覆盖 `certs/`、`data/`、`*.pem`、`*.key`、`*.local.json` 等）。

### 11.2 `Limits` 默认值与硬上限（`protocol.Limits`）

| 字段 | 默认 | 允许范围（硬上限） | 说明 |
|---|---|---|---|
| `max_networks` | 16 | 1..64 | 持久化网络总数（含房主离线网络） |
| `max_tunnels_per_network` | 32 | 1..128 | 每网络隧道声明总数（所有所有者合计，含禁用/配额禁用/访客保留） |
| `max_members_per_network` | 32 | 1..256 | 每网络成员记录（管理员/玩家/访客，含离线；不含房主与封禁指纹） |
| `max_relay_streams_per_conn` | 128 | 1..1024 | 每连接作为**请求者**并发 TCP 中继流（控制流不计） |
| `max_relay_streams_per_owner` | 1024 | 1..4096 | 每连接作为**所有者**跨全部自有隧道并发入站 TCP 流 |
| `max_udp_flows_per_conn` | 64 | 1..1024 | 每连接作为请求者活动 UDP flow |
| `max_udp_routes_per_owner` | 2048 | 1..8192 | 每连接作为所有者跨全部自有隧道活动 UDP 路由 |
| `max_control_payload` | 131072（128 KiB） | 65536..1048576 | 认证后控制帧载荷上限（硬上限 1 MiB） |
| `max_datagram_size` | 1200 | 576..1200 | 中继数据报总长（含 40 字节头） |
| `udp_flow_idle_seconds` | 60 | 5..600 | UDP flow/路由空闲回收秒数 |

`Limits.Normalize()` 将 0 填默认并校验范围（负值/越界报错，不静默截断）；`Validate()` 严格校验（不把 0 当默认）。默认单网络隧道上限沿用 32；玩家每成员身份配额固定 `PlayerTunnelQuota=2`（不在 Limits 中，协议常量）。

### 11.3 `RateLimits` 默认值（`config.RateLimits`）

| 字段 | 默认 | 说明 |
|---|---|---|
| `max_connections_per_ip` | 32 | 单源 IP 并发 QUIC 连接 |
| `connection_attempts_per_second_per_ip` | 20 | 单 IP 每秒新连接/握手接受速率 |
| `auth_failures_per_minute_per_ip` | 10 | 单 IP 每分钟认证失败次数 |
| `join_attempts_per_minute_per_ip` | 20 | 单 IP 每分钟 `MEMBER_JOIN`/`MEMBER_RESUME` 尝试 |
| `control_requests_per_second_per_conn` | 50 | 单连接控制请求速率（超出 → `RATE_LIMITED` 附 `retry_after_ms`；持续滥用可 `ConnErrRateLimited`） |
| `relay_opens_per_second_per_conn` | 50 | 单连接每秒新建 TCP 中继流（房主/成员同一规则；超出 → `RelayErrRateLimited`） |
| `datagrams_per_second_per_conn` | 1000 | 单连接每秒中继数据报（超出丢弃） |
| `datagrams_per_second_per_network` | 5000 | 单网络每秒中继数据报（所有成员/所有者合计；超出丢弃） |
| `relay_bytes_per_second_per_network` | 33554432（32 MiB/s） | 单网络每秒中继字节数（TCP+UDP 合计；超出 TCP 背压、UDP 丢弃） |

算法（令牌桶/窗口、突发量）由服务端决定，但有效速率不得超过配置值；全部字段必须为正。测试/运维可调高以免误伤。

### 11.4 客户端配置 `ClientConfig`（version=2）与 `ClientSecrets`

非敏感 `ClientConfig`（JSON；示例见 `pkg/config/client.go`）：

```json
{
  "version": 2,
  "nickname": "小明",
  "hosts": [
    {"server_address":"relay.example.com:443","server_fingerprint":"<64 hex>","server_name":"示例中继","created_at":1800000000}
  ],
  "networks": [
    {
      "network_id": "00112233445566778899aabbccddeeff",
      "name": "樱花联机",
      "role": "host",
      "server_address": "relay.example.com:443",
      "server_fingerprint": "<64 hex>",
      "loopback_ip": "127.77.0.1",
      "enabled": true,
      "device_name": "HostPC",
      "member_id": "00000000000000000000000000000000",
      "tunnels": [
        {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565,"enabled":true}
      ],
      "own_invite": {"invite_id":"2122232425262728292a2b2c2d2e2f30","ttl_seconds":86400,"expires_at":1800086400,"created_at":1800000000},
      "created_at": 1800000000
    },
    {
      "network_id": "101112131415161718191a1b1c1d1e1f",
      "name": "朋友网络",
      "role": "member",
      "server_address": "relay.example.com:443",
      "server_fingerprint": "<64 hex>",
      "loopback_ip": "127.77.0.2",
      "enabled": true,
      "device_name": "小明的电脑",
      "member_id": "a1a2a3a4a5a6a7a8a9aaabacadaeafb0",
      "member_role": 2,
      "fingerprint_hash": "<64 hex>",
      "tunnels": [
        {"service_id":"030405060708090a","name":"Palworld","protocol":"udp","local_port":8211,"external_port":8211,"enabled":true}
      ],
      "own_invite": {"invite_id":"232425262728292a2b2c2d2e2f303132","ttl_seconds":604800,"expires_at":1800604800,"created_at":1800000000},
      "created_at": 1800000000
    }
  ]
}
```

- `nickname`：全局用户昵称（已规范化、`ValidateNickname` 通过；空=未设置）。客户端把它同步到所有网络身份。
- `hosts`：房主视角服务器条目；`server_fingerprint` 全零=TOFU 待确认（拨号前必须用户确认并写入）。
- `networks[].role`：本地身份类型 `"host"` 或 `"member"`（不是协议角色）。
  - 房主网络：必须有对应 `hosts` 条目；`member_id` 全零、`member_role=0`、`fingerprint_hash` 全零；`tunnels` 为本机登记的自有隧道；`own_invite` 可选（当前自己的邀请元数据）。
  - 成员网络：需非零 `server_fingerprint`（来自邀请码）；`member_id` 零值=尚无有效成员身份（未加入/被踢/网络删除/指纹变化失效），此时 `member_role` 必须 0、`fingerprint_hash` 零值、`own_invite` 为 nil；有有效 `member_id` 时 `member_role ∈ {2,3,4}` 且 `fingerprint_hash` 非零；`tunnels` 为本机登记的自有隧道（访客保留期仍可保留登记以便删除）；`own_invite` 仅角色为管理员/玩家时可有（TTL 需符合该角色，玩家只能 600）。
  - 所有网络：`network_id` 唯一；`loopback_ip` 必须为 `127.77.0.0/16` 内唯一 IPv4；`(protocol, external_port)` 在单网络内唯一；`tunnels` ≤ `HardMaxTunnelsPerNetwork`；`own_invite` 的 `ttl_seconds` 必须符合有效角色预设、`ttl=0 ⇔ expires_at=0`、`ttl>0 ⇒ expires_at>0`、`invite_id` 非零。`ConfigVersion` 必须 2（v1 拒绝）。
- `ClientSecrets`（敏感；**仅**序列化后交给 DPAPI 加密保存/测试回退存储，绝不写入 `ClientConfig` 文件）：

```json
{
  "host_keys": {"relay.example.com:443": "glhost_<...>"},
  "invite_keys": {"00112233445566778899aabbccddeeff": "<64 hex 自己当前 active 邀请密钥明文>"},
  "device_seeds": {"101112131415161718191a1b1c1d1e1f": "<64 hex 设备种子>"}
}
```

  映射键：`host_keys` 用 `ServerAddress`；`invite_keys`/`device_seeds` 用 `NetworkID.String()`。`invite_keys` 仅保存自己当前 active 邀请码的明文（房主/管理员/玩家；被替换/撤销/失效/角色变访客/被踢/网络删除即清除或轮换）；测试回退文件存储须 0600 且仅非 Windows 自动化测试；GUI/生产 Windows 必须 DPAPI。

### 11.5 state_file v2

见 §5.8.3：`config.ServerState`（`version=2`）、`PersistedNetwork`、`PersistedHostProfile`、`PersistedMember`、`PersistedInviteRecord`、`PersistedBannedFingerprint`、`protocol.Tunnel`（`online=false` 持久化/复位）、可选 `config.PersistedVLAN`（`PersistedNetwork.VLAN`，`protocol.VLANRoom`/`protocol.VLANLease`，v0.2.5；见 §15.4）。`LoadServerState`/`ParseServerState`/`SaveServerState` 已实现解析、严格校验、规范化排序、易失字段清理、原子写。旧 v1 状态拒绝（`ErrUnsupportedStateVersion`）。

### 11.6 兼容性与升级（不迁移）

| 项目 | v0.1.x（gamelink/1） | v0.2.0（gamelink/2） | 旧数据行为 |
|---|---|---|---|
| ALPN / 协议版本 | `gamelink/1` / 1 | `gamelink/2` / 2 | 旧客户端 TLS 握手失败（无回退）；新客户端拒绝 `protocol != 2` |
| 邀请码 | `GLI1-...`（payload 0x01） | `GLI2-...`（payload 0x02） | `Decode("GLI1...")` → `ErrUnsupportedVersion`；服务端不接受旧码 |
| 服务端/客户端配置 | `version:1`（`max_rooms` 等旧字段） | `version:2`（`max_networks` 等） | `Validate`/`Load*` 报版本不支持；需清理旧配置并重新 `init` |
| state_file | `version:1`（`rooms`） | `version:2`（`networks`，新字段） | `ParseServerState`/`LoadServerState` → `ErrUnsupportedStateVersion`；服务端必须拒绝启动/提示，不得静默覆盖或迁移 |
| 签名/哈希域 | `gamelink/v1/*` | `gamelink/v2/*` | 旧签名/哈希不通用；旧建房密钥文本按 v2 公式派生新公钥（旧 `host_public_key`/配置不匹配），需重新 `init` |
| 设备身份 | 设备种子 + 成员记录 | 设备种子 + 持久成员记录 + 指纹哈希绑定 | 旧成员 `member_id`/设备种子不迁移；需清空旧客户端数据并重新导入 `GLI2` 邀请码加入 |
| 角色/邀请 | 单一房主+成员、单一邀请码 | 四级角色、每成员独立邀请指纹绑定、多所有者 | 无自动兼容层 |

升级步骤建议：停旧服务 → 归档并清空旧 `state_file`/旧 `server.json`/旧证书（或改用新路径）→ 用 v0.2.0 `init`（生成 v2 配置、新证书指纹、新建房密钥）→ 启动 → 房主客户端重新配置服务器/建房密钥/TOFU 固定指纹 → 创建网络 → 生成 `GLI2` 邀请码 → 客户端升级并重新加入。旧版发布/验收文档与旧产物历史归档保留，不用于 v0.2.0 校验。

---

## 12. 仓库结构、模块与构建测试命令

### 12.1 模块与工具链

- Go module：`github.com/game-link/game-link`（根 `go.mod`）。
- Go 工具链：**go1.27.5**（`go.mod` 的 `go 1.27.5`；本地固定安装到被忽略的 `.tools/go`）。
- 固定依赖：`github.com/quic-go/quic-go v0.67.0`（及 `golang.org/x/{crypto,net,sys}` 间接依赖，见 `go.sum`）。不要升级 quic-go 版本，除非全队协调并重跑传输实测。
- 共享包零第三方依赖（`pkg/zbase32`、`pkg/protocol`、`pkg/invite`、`pkg/config`）；`pkg/transport` 依赖 quic-go。
- `desktop/` 若为独立 Go module，不属于根模块；根 `go test ./...` 不覆盖它；它通过 `replace github.com/game-link/game-link => ../` 引用根模块。CI 分别构建根模块与 `desktop/`。

### 12.2 目录与职责边界

```text
.
├── go.mod / go.sum              # 根模块（architect 维护；依赖升级需协调）
├── docs/protocol.md             # 本文件（architect 维护）
├── docs/protocol-v2-notes.md    # v2 实现要点速查（architect 维护）
├── docs/virtual-lan.md          # 虚拟局域网（VLAN）扩展技术契约（architect 维护，v0.2.5）
├── docs/extensions.md           # 官方扩展框架/清单/包/发布契约（architect 维护，v0.2.5）
├── docs/…                       # 其余中文文档（docs-dev 维护）
├── extensions/                  # 官方扩展清单 extensions/manifest.json 与 virtual-lan 扩展实现（ext-dev/发布任务）
├── pkg/
│   ├── zbase32/                 # z-base-32 编码（共享，architect）
│   ├── protocol/                # 帧、消息、ID、错误码、密钥/签名、角色/权限、昵称宽度、指纹哈希、限额、数据报、重组器（共享，architect）
│   ├── invite/                  # GLI2 邀请码编解码/校验/有效期策略（共享，architect）
│   ├── config/                  # 服务端/客户端/限速配置、state_file v2 模型与读写（共享，architect）
│   ├── transport/               # 证书、固定指纹 TLS、TOFU、QUIC 参数（共享，architect）
│   └── extmanifest/             # 官方扩展清单规范化/Ed25519 验签/zip 包校验（共享，architect，v0.2.5）
├── server/                      # 服务端实现包（server-dev）
├── cmd/gamelink-server/         # 服务端可执行入口（server-dev）
├── client/                      # 客户端核心实现包（client-dev）
├── cmd/gamelink-client/         # 客户端核心 CLI/测试入口（client-dev）
├── desktop/                     # Windows 图形客户端（gui-dev，独立 module 可选）
├── deploy/                      # Dockerfile / compose / systemd 等
├── tests/                       # 端到端/安全测试（qa）
├── scripts/
│   ├── bootstrap-go.ps1         # 下载并校验 go1.27.5 到 .tools/go
│   ├── go.ps1                   # 用 .tools/go + 隔离缓存执行 go 命令
│   └── check.ps1                # gofmt + go vet + go test + go build
├── .tools/                      # 本地工具链/缓存/临时目录（被忽略，不提交）
├── README.md / SECURITY.md / LICENSE / docs/… / .github/workflows/
```

边界约定：只修改自己负责的目录；共享包需要新增导出能力时先与 architect 协调（保持初始契约一致）。`server/`、`client/`、`cmd/*` 的 v0.1 实现/测试在 `pkg/` 升级为 v2 后暂时无法编译，由 server-dev/client-dev 按本契约迁移；`tests/` 由 qa 重写。

### 12.3 可复现构建与测试命令（Windows / PowerShell）

首次（或 `.tools` 被清理后）：`pwsh -NoProfile -File scripts/bootstrap-go.ps1`（校验官方 SHA-256 到 `.tools/go`；工具链、模块缓存、构建缓存、临时目录全部位于 `.tools/`，不写入用户目录/不提交）。

```powershell
pwsh -NoProfile -File scripts/go.ps1 version
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/... -count=1
pwsh -NoProfile -File scripts/go.ps1 vet ./pkg/...
pwsh -NoProfile -File scripts/go.ps1 test ./... -count=1
pwsh -NoProfile -File scripts/check.ps1     # gofmt -l + vet + test + build（全仓库质量门）
```

Linux/macOS/CI：安装 Go 1.27.5 后直接 `go test ./pkg/...`、`go vet ./pkg/...` 等。不要提交 `.tools/`、`go.env` 或任何本机路径。

### 12.4 共享包接口速查（gamelink/2）

| 包 | 主要导出 | 用途 |
|---|---|---|
| `pkg/zbase32` | `Encode`、`Decode`、`Alphabet`、`ErrInvalidCharacter`、`ErrNonCanonical` | 邀请码/建房密钥文本编码（未改动）。 |
| `pkg/protocol` | 常量 `ProtocolVersion=2`、`ALPN="gamelink/2"`、`ProtocolTCP/UDP`、`MaxNameBytes=96`、`MaxNicknameWidth=16`、`MaxNicknameBytes=128`、`PlayerTunnelQuota=2`、`MaxInviteRecordsPerNetwork=128`、`MaxControlPayload`/`MaxPreAuthPayload`/`MaxStreamPreamblePayload`/`MaxRelayDatagramSize`/`MaxUDPPayloadSize`/`DatagramVersion=2`、`HardMax*`、全部 `Code*`/`RelayErr*`/`ConnErr*` 与文本函数；`Role`、`RoleHost/Admin/Player/Guest`、`OwnerType*`、`LockLevel*`、`InviteStatus*`、`InviteReason*`、`InviteTTL*Seconds`、`HelloRole*`；权限辅助 `InviteTTLAllowed`、`CanCreateNetwork`、`CanCreateInvite`、`CanCreateTunnel`、`CanEditTunnel`、`CanManageRole`、`CanKickMember`、`CanSeeInvite`、`CanDeleteTunnel`、`CanLockTunnel`、`CanUnlockLevel`、`ValidLockLevel`；昵称 `NormalizeNickname`/`ValidateNickname`/`ValidNickname`/`NicknameWidth`/`ErrInvalidNickname`；名称/隧道校验 `ValidName`/`ValidProtocol`/`ValidPort`/`ValidateTunnelParams`/`Tunnel.ValidateParams`/`ErrInvalidTunnel`；类型 `MessageType`、`Frame`、`Limits`、`NetworkID`/`MemberID`/`InviteID`/`ServiceID`/`Fingerprint`/`DeviceFingerprintHash`/`InviteKey`/`InviteKeyHash`/`Nonce`/`PublicKey`/`Signature`/`DeviceSeed`；全部请求/响应/事件结构体与 `NetworkState`/`HostState`/`Member`/`Tunnel`/`TunnelLock`/`InviteRecord`、`Tunnel.Routable`/`Locked`；帧 `ReadFrame`/`WriteFrame`/`EncodeFrame`/`FrameWriter`；响应 `RequestFrame`/`OKFrame`/`ErrorFrame`/`ErrorResponseFrame`/`ParseResponse`/`DecodeData`/`DataAs`/`DecodePayload`；密钥 `GenerateHostKey`/`FormatHostKey`/`ParseHostKey`/`DeriveHostKeyPair`/`HostKeyID`/`SignHostAuth`/`VerifyHostAuth`/`GenerateDeviceSeed`/`SignMemberResume`/`VerifyMemberResume`/`HashDeviceFingerprint`；地址 `ValidateServerAddress`/`NormalizeServerAddress`/`IsMappingIP`/`IsLocalTargetIP`；UDP `DatagramHeader`/`EncodeDatagram`/`DecodeDatagram`/`FragmentUDP`/`NewReassembler`/`Reassembler`；**v0.2.5 可选扩展**：`CapabilityVLAN`、`VLANCapability`/`DefaultVLANCapability`/`VLANCapability.Validate`、`VLANRoomID`、`VLANRoom`/`VLANLease`/`VLANState`/`Validate`、`VLANRoomConfig`/`VLANRoomPlan`/`ParseVLANRoomPlan`/`ParseVLANIPv4`、`CanManageVLANRooms`/`CanJoinVLAN`/`CanLeaveVLAN`、全部 `CodeVLAN*`、`CapabilityQueryRequest`/`CapabilityData`/`VLAN*Request`、`PeekDatagramKind`/`DatagramKindVLAN`、`VLANHeader`/`EncodeVLANDatagram`/`DecodeVLANDatagram`/`FragmentVLAN`/`NewVLANReassembler`/`VLANReassembler`、`ParseIPv4Packet`/`IPv4HeaderChecksum`/`ClassifyDestination`、IPC `VLANIPCPipeName`/`VLANServiceName`/`VLANAdapterName`/`IPCFrame*`/`IPCHello*`/`IPCLeaseConfig`/`IPCRequest`/`IPCResponse`/`IPCStatus`/`IPCEvent`/`EncodeIPCFrame`/`DecodeIPCFrame`/`ReadIPCFrame`/`WriteIPCFrame`/`ParseIPC*`。 | 全部共享协议原语、消息与权限/校验辅助（VLAN 详见 §15 与 [virtual-lan.md](virtual-lan.md)）。 |
| `pkg/invite` | `Invite`、`Encode`、`Decode`、`IsExpired`、`ExpiryFromTTL`、`ExpiryFromSeconds`、`ValidTTLSeconds`、`TTLNever`/`TTL1Day`/`TTL3Days`/`TTL7Days`/`TTLPlayer`、`ErrMalformed`/`ErrChecksum`/`ErrUnsupportedVersion`/`ErrInvalidAddress`、`FormatVersion=2`、`CodePrefix="GLI2"` | `GLI2` 邀请码与 TTL 策略。 |
| `pkg/config` | `ConfigVersion=2`、`StateVersion=2`、`ServerConfig`、`RateLimits`、`ClientConfig`（`Nickname`）、`HostProfile`、`NetworkProfile`、`TunnelProfile`、`InviteProfile`、`ClientSecrets`、`Default*`、`LoadServer`/`LoadClient`；状态 `ServerState`、`PersistedNetwork`（v0.2.5 可选 `VLAN *PersistedVLAN`）、`PersistedVLAN`、`PersistedHostProfile`、`PersistedMember`、`PersistedInviteRecord`（`ToRecord`）、`PersistedBannedFingerprint`、`ParseServerState`/`LoadServerState`/`SaveServerState`、`ErrUnsupportedStateVersion`/`ErrInvalidState` | 配置/客户端档案/服务端状态 v2（含可选 VLAN 房间/租约）。 |
| `pkg/transport` | `GenerateSelfSignedCert`、`SelfSignedCert`、`LoadServerCertificate`、`ServerTLSConfig`、`ClientTLSConfig`、`TOFUTLSConfig`、`ServerQUICConfig`、`ClientQUICConfig`、`ErrFingerprintMismatch`、超时常量 | 证书/指纹固定/QUIC 参数（ALPN 随 `protocol.ALPN = gamelink/2`；客户端入站流上限按 `max_relay_streams_per_owner`）。 |
| `pkg/extmanifest` | 常量 `OfficialManifestURL`/`OfficialRepo`/`OfficialReleaseDownloadBase`、`ExtensionIDVirtualLAN`/`ExtensionVersionVirtualLAN`/`VLANReleaseTag`/`VLANAssetName`/`VLANHelperExecutable`/`VLANServiceName`/`VLANWintunDLL`/`SignatureDomain`；类型 `Manifest`/`Extension`/`Envelope`/`VerifiedManifest`/`PackageMetadata`；`CanonicalizeJSON`/`CanonicalPayload`/`SignPayload`/`BuildSignedEnvelope`/`SigningInput`/`ParseSigningSeedBase64`/`Verify`/`VerifyOfficial`/`OfficialPublicKey`/`OfficialPublicKeyHex`/`ParsePublicKeyHex`/`ParseSemver`/`CompareSemver`/`VersionAtLeast`/`DownloadURLFor`/`Extension.Validate`/`CompatibleWith`/`VerifyPackage`/`ParsePackageMetadata`/`VerifyVLANPackage`；`Err*` 哨兵 | 官方扩展清单规范化、Ed25519 验签与 zip 包校验（见 [extensions.md](extensions.md)）。 |

---

## 13. 已知限制与设计取舍

1. **单房主主体**：每台服务端配置一个 `host_public_key`；所有持久化网络归同一房主主体；不支持多租户/多房主。适合个人/小圈子自建中继。
2. **房主会话接管**：同一网络同时只保留一个在线房主绑定；新连接 `NETWORK_OPEN` 接管会重置旧会话在该网络的中继流/路由。两个房主实例同时运行会互相接管；建议同一网络只运行一个房主实例。
3. **持久化模式**：默认内存模式重启后网络丢失；生产必须配置 `state_file` 并备份。状态文件只含元数据/哈希/公钥，不含任何密钥明文、种子、负载。
4. **踢人/拉黑**：踢出永久拉黑指纹（网络内持久），但需邀请码撤销/替换以阻断已分享的旧码；指纹为客户端自报哈希、可伪造；旧设备指纹变化后形成新身份（旧记录保留到管理员踢出）；跨网络封禁不自动生效。
5. **邀请码**：可重复使用至过期/替换/撤销/角色变更/踢出；每身份一张 active；玩家固定 600s；历史记录最多 128 条（淘汰最旧终态）；邀请过期/撤销不撤销已加入成员。
6. **访客默认角色**：所有邀请加入者均为访客，需房主/管理员调整角色后才能建隧道或分享高级邀请码；房主离线时新加入者无法升级角色。
7. **服务端可见明文**：不是端到端加密/VPN；定位为受信任自建中继。
8. **UDP 分片**：QUIC DATAGRAM 单包上限 1200 字节（含 40 字节头），大载荷分片且整体不可靠；游戏联机通常小包。多所有者下所有者/请求者连接同一规则；路线表隔离。
9. **回环网段**：`127.77.0.0/16` 最多 65,536 个映射地址；仅 IPv4；客户端只监听回环，不对外暴露端口（除 QUIC 外连）。
10. **成员连接绑定单网络**：同一设备加入多个网络时每网络独立 QUIC 连接/身份/回环地址；房主连接可管理多网络。
11. **配额排序**：玩家降级后保留最新 2 条（按 `created_at DESC, service_id DESC`）；旧隧道 `enabled` 可保持 true 但仅当总数 ≤2 且无锁时自动恢复在线；被锁/访客保留保持禁用。
12. **控制帧/内存**：默认 128 KiB 控制帧与 1 MiB 硬上限；对手可用合法但超长的昵称/名称使快照更大（仍在硬上限内）；服务端应限制资源上限组合并用回压/限流防内存滥用。
13. **限速阈值**：默认面向小圈子；NAT 后共享 IP 的群体可能触发单 IP 限制，可通过配置调高。
14. **VLAN 可选扩展（v0.2.5）**：仅 IPv4 私网 L3（无 IPv6/无出口网关/无 DHCP）；数据面为不可靠 QUIC DATAGRAM、分片丢失整包丢弃；租约无 TTL、离线保留占用地址；同一参与者全局只能加入一个房间；默认每连接 1000 包/秒、每房间 5000 包/秒（字节 4/32 MiB/s），超限静默丢弃；真实 Wintun/防火墙/双机发现等外部验证边界见 [virtual-lan.md](virtual-lan.md) §13。

---

## 14. 变更管理

- 兼容变更（不升版本）：新增可选 JSON 字段、新增请求/事件类型（旧客户端忽略未知事件）、新增配置可选字段、修正文档措辞、追加不改变语义的辅助函数。
- 破坏性变更（必须升 `ProtocolVersion` / `ALPN` / 邀请码前缀版本并通知全队）：已有字段改名/改类型/改 JSON 数值语义（如角色枚举）、帧头/数据报布局变化、错误码/关闭码/中继码语义变化、签名输入或派生/哈希公式变化、邀请码载荷布局变化、权限矩阵/状态公式/默认常量语义变化。
- v0.2.0 冻结基线：`ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`FormatVersion=2`、`CodePrefix="GLI2"`、`ConfigVersion=2`、`StateVersion=2`、角色枚举 1..4、全部域分离标签 `gamelink/v2/*`、全部错误/中继/连接码、默认 Limits/RateLimits、`pkg/protocol`、`pkg/invite`、`pkg/config`、`pkg/transport` 导出为共享契约。后续修改由 architect 维护并通知各 owner。
- `pkg/*` 初始契约变更须保持向后兼容或在变更说明列出；`server-core`/`client-core` 发现协议缺口先告知 architect（经 captain），不要各自私改共享包。
- 发现实现与文档不一致时：以本文档 + 共享包测试向量为裁决依据；由 captain 指派修复并更新对应测试。

---

## 15. 可选扩展与 VLAN 能力（v0.2.5 新增）

> 本章是 v0.2.5 增补的规范入口；**完整技术契约**见 [virtual-lan.md](virtual-lan.md)（VLAN 协议/数据面/IPC/服务）与 [extensions.md](extensions.md)（官方清单签名/规范化/扩展包/发布）。共享实现：`pkg/protocol/vlan.go`、`vlan_messages.go`、`vlan_datagram.go`、`vlan_ipv4.go`、`vlan_ipc.go`、`pkg/config/state.go`、`pkg/extmanifest/`。`ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`ConfigVersion=2`、`StateVersion=2` 全部不变；现有消息/字段/错误码/默认 Limits/权限/状态公式不变。

### 15.1 可选能力通告与旧版本兼容

- 能力名 `CapabilityVLAN="vlan"`；`VLANCapabilityVersion=1`。
- `HelloRequest.Capabilities []string`（可选，`json:"capabilities,omitempty"`）：新客户端使用 VLAN 时发送 `["vlan"]`；旧服务端忽略未知字段。
- `ServerHelloData.Capabilities []string`（可选）与 `ServerHelloData.VLAN *VLANCapability`（可选）：支持 VLAN 的新服务端发送 `["vlan"]` 与限额结构；旧服务端省略。新客户端以 `HasCapability(capabilities,"vlan") && vlan != nil` 判定可用；不支持时给出明确“需升级服务端/不支持 VLAN”状态，不发送 VLAN 请求、不启用扩展。
- 新请求 `CAPABILITY_QUERY`（0x20，任意已认证会话，无参数）→ `CapabilityData{capabilities []string, vlan?}`；旧服务端返回 `UNSUPPORTED_MESSAGE` 并保持连接，新客户端须映射为“不支持”（亦可选 `VLAN_UNSUPPORTED`）。
- 新服务端只向 HELLO 通告了 `"vlan"` 且已绑定在线的会话推送 `EVENT_VLAN_STATE`；旧客户端不发能力、忽略未知事件；kind=2 数据报被旧解码器视作非法并静默丢弃。旧端口映射/邀请/角色/锁/配额/HELLO 流程不受影响。
- `VLANCapability` 字段与默认值（`DefaultVLANCapability()`，`Validate()` 严格校验）：`version=1`、`max_rooms_per_network=4`（硬上限 4）、`max_leases_per_room=64`（硬上限 64）、`mtu=1400`（576..1400）、`max_packet_size=1500`（576..1500）、`max_datagram_size=1200`（576..1200）、`max_fragments=4`（1..4）、`packets_per_second_per_conn=1000`（≤10000）、`packets_per_second_per_room=5000`（≤50000）、`bytes_per_second_per_conn=4194304`（≤16 MiB/s）、`bytes_per_second_per_room=33554432`（≤64 MiB/s）。服务端按通告值执行；客户端/helper 以通告值为边界。

### 15.2 控制消息、权限与事件速查

全部 VLAN 管理/加入/离开/租约变更请求成功 `data` 均为 `VLANState{network_id, rooms[], leases[]}` 全量快照（空数组为 `[]`、非 null）；`EVENT_VLAN_STATE`（0x48）载荷与 `VLANState` 相同（类型别名 `VLANStateEvent`），无 revision，按控制流到达顺序整体替换本地快照。绑定网络后客户端发送 `VLAN_ROOM_LIST` 取初始快照，事件全量同步。

| 消息 | 值（响应） | 请求字段（除 `id`） | 权限/要点 |
|---|---|---|---|
| `CAPABILITY_QUERY` | `0x20`（`0xA0`） | — | 已认证；`data=CapabilityData` |
| `VLAN_ROOM_LIST` | `0x21`（`0xA1`） | `network_id` | 任意已绑定会话（含访客只读） |
| `VLAN_ROOM_CREATE` | `0x22`（`0xA2`） | `network_id, name, subnet, pool_start, pool_end, static_start?, static_end?` | 房主/管理员；`room_id` 服务端随机分配；成功返回新 `VLANState` |
| `VLAN_ROOM_UPDATE` | `0x23`（`0xA3`） | `network_id, room_id, name, subnet, pool_start, pool_end, static_start?, static_end?` | 房主/管理员；全量替换可编辑字段；按新规划校正既有租约（不再合法的租约被移除） |
| `VLAN_ROOM_DELETE` | `0x24`（`0xA4`） | `network_id, room_id` | 房主/管理员；删除房间及其全部租约；不存在 → `VLAN_ROOM_NOT_FOUND` |
| `VLAN_JOIN` | `0x25`（`0xA5`） | `network_id, room_id, mode("auto"｜"static"), requested_ip?` | 房主/管理员/玩家；访客 `FORBIDDEN`；全局仅一个房间；`auto` 分配最低空闲池地址；`static` 校验范围/占用；成功返回含租约的 `VLANState` |
| `VLAN_LEAVE` | `0x26`（`0xA6`） | `network_id, room_id` | 任意已绑定角色（含访客）；幂等：有租约则释放，否则成功 no-op（房间不存在也不报错） |
| `VLAN_LEASE_REQUEST` | `0x27`（`0xA7`） | `network_id, room_id, mode, requested_ip?` | 当前在该房间持有租约的非访客；同房间内切换 auto/static 或更换静态 IP；否则 `VLAN_NOT_JOINED`/`FORBIDDEN` |
| `EVENT_VLAN_STATE` | `0x48` | 载荷 `VLANState` | 房间/租约实际变化后广播给通告 `"vlan"` 的已绑定在线会话（含触发者） |

权限辅助：`CanManageVLANRooms(role)` 仅房主/管理员；`CanJoinVLAN(role)` 房主/管理员/玩家（访客 false）；`CanLeaveVLAN(role)` 任意合法角色。角色变更/踢出/降级访客/删除网络等清理语义见 [virtual-lan.md](virtual-lan.md) §7。

### 15.3 房间、租约与错误码

- `VLANRoom` 字段：`room_id`（16 hex）、`network_id`（32 hex）、`name`、`subnet`（规范 IPv4 CIDR，网络地址形式）、`pool_start`、`pool_end`、`static_start?`、`static_end?`、`created_at`、`updated_at`。规则：名称 `ValidName` 且同网络唯一；子网为 RFC1918 私网内 `/16../29` 的规范网络地址；自动池/静态范围为可用主机范围（不含网络/广播地址）内闭区间且互不重叠；静态范围同时为空或同时非空；同网络子网两两不重叠；每网络 ≤ `max_rooms_per_network`。未配置静态范围时静态 IP 允许整个可用主机范围减去自动池。校验辅助 `ParseVLANRoomPlan`/`ValidateVLANRoomConfig`/`VLANRoom.Validate`/`VLANRoomPlan.StaticAllowed`/`LeaseIPAllowed`。
- `VLANLease` 字段：`network_id`、`room_id`、`owner_type`（`"host"`→`owner_id` 全零；`"member"`→成员 ID）、`ip`（规范 IPv4、房间内唯一）、`mode`（`"auto"`/`"static"`）、`assigned_at`、`updated_at`。成员租约持有者当前必须为管理员/玩家；租约无 TTL，断线保留、重连恢复、重启恢复；仅按 [virtual-lan.md](virtual-lan.md) §7 清理。全局单房间：同一参与者 `(owner_type, owner_id)` 全部网络/房间中至多一个租约。`VLANState.Validate` 校验单网络不变量；`config.ServerState.Validate` 追加成员角色与跨网络全局单房间校验。
- 分配与幂等细节（`VLAN_JOIN` 判定顺序、同房间重复加入、`VLAN_LEASE_REQUEST` auto/static 行为、时间戳）见 [virtual-lan.md](virtual-lan.md) §5。
- 新增错误码（`CodeVLAN*`）：`VLAN_UNSUPPORTED`、`VLAN_ROOM_NOT_FOUND`、`VLAN_ROOM_LIMIT`、`VLAN_ROOM_NAME_CONFLICT`、`VLAN_SUBNET_CONFLICT`、`VLAN_INVALID_SUBNET`、`VLAN_INVALID_RANGE`、`VLAN_NOT_JOINED`、`VLAN_ALREADY_JOINED`、`VLAN_POOL_EXHAUSTED`、`VLAN_LEASE_LIMIT`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`（权限 `FORBIDDEN`、格式 `BAD_REQUEST`、限流 `RATE_LIMITED` 沿用）。详见 §8.1。

### 15.4 持久化（state_file v2 可选 `vlan` 字段）

- `config.PersistedNetwork.VLAN *config.PersistedVLAN`（`json:"vlan,omitempty"`）；`config.PersistedVLAN{Rooms []protocol.VLANRoom, Leases []protocol.VLANLease}`。`version` 仍为 2；顶层/网络/成员/邀请/隧道既有形状不变。
- 旧状态（无 `vlan` 或 `null`）加载为无 VLAN 数据；`rooms`/`leases` 均空时保存省略整个 `vlan` 字段（无 VLAN 数据的状态文件与 v0.2.4 输出形状一致）。保存克隆后规范化：`rooms` 按 `(created_at ASC, room_id ASC)`、`leases` 按 `(room_id ASC, IPv4 数值 ASC)`，空数组写 `[]`，不修改调用方内存，保持既有原子写/0600/属主保留。`ServerState.Validate` 在 `vlan` 存在时强制：房间合法/归属/唯一/子网不重叠/数量上限；租约合法、属本网络现有房间、IP 符合模式与规划、房间内 IP/参与者唯一、成员持有者存在且角色为管理员/玩家（访客拒绝）、同网络同参与者单租约；`ServerState.Validate` 跨全部网络强制全局单房间（房主零 owner_id 参与）。违反 → `ErrInvalidState`，服务端拒绝启动并保留原文件。
- 在线状态/重组缓冲/令牌桶/包计数不持久化。持久化写入 `vlan` 的失败处理与既有 `state_file` 相同（响应前落盘，失败 `INTERNAL`、不确认成功）。
- 旧 v0.2.4 服务端会忽略并在下次保存丢弃 `vlan`：不支持降级保留 VLAN 数据；回退前备份并接受丢失。详见 [virtual-lan.md](virtual-lan.md) §8。

### 15.5 覆盖层数据面（QUIC DATAGRAM，kind=2）

- 复用现有 QUIC 连接的 DATAGRAM 帧，同一连接按应用载荷 `pkt[1]`（kind）分用：`1`=`DatagramKindUDP` 既有 UDP 中继；`2`=`DatagramKindVLAN` VLAN 覆盖层分片（`PeekDatagramKind(pkt)`）；旧解码器/旧服务端把 kind=2 当非法数据报丢弃，既有 UDP 中继不受影响。`Limits.max_datagram_size`（默认 1200、576..1200）同时约束 VLAN 数据报。
- VLAN 数据报 = 40 字节固定头 + 分片 chunk：`version=0x02`、`kind=0x02`、`flags=0`、`reserved=0`；`msg_id uint32`（发送端按房间/发送者每包递增，同包分片相同）；`frag_index uint16`、`frag_count uint16`（1..4）；`src_ip [4]`（发送成员租约 IPv4，必须等于内层 IPv4 源）；`room_id [8]`；`network_id [16]`；随后 chunk（1..1160 字节）。`MaxVLANDatagramSize=1200`、`MaxVLANChunkSize=1160`、`MaxVLANFragmentCount=4`。共享编解码：`VLANHeader`、`EncodeVLANDatagram`、`DecodeVLANDatagram`、`FragmentVLAN`、`VLANReassembler`（有界：默认 64 未完成/5 秒超时/最旧淘汰；完整 IPv4 包 20..1500）。
- 完整 IPv4 包（L3 TUN 载荷）长度 20..`max_packet_size`（默认 1500，适配器 MTU 默认 1400）；`ParseIPv4Packet` 严格校验 version=4、IHL、总长度等于包长、首部校验和、保留标志；IP 层分片（MF/offset）作为不透明 IPv4 包透传。仅 IPv4：无 IPv6、无出口网关/默认路由、无 DHCP 协议/ARP/L2 桥接。
- **服务端必须重组（`VLANReassembler`，键 `(network_id, room_id, src_ip, msg_id)`）后校验并转发，且为每个目标重新分片**：数据报/头合法；`network_id` 属会话绑定网络、`room_id` 属该网络；发送者为房间当前租约持有者（身份由会话决定）；外层 `src_ip` 等于租约 IP；内层 IPv4 校验通过且源 IP 等于外层 `src_ip` 与租约 IP；超限/伪造/非成员/未加入一律静默丢弃。按通告的每连接/每房间包与字节速率令牌桶限速（默认 1000/5000 包/秒、4/32 MiB/s），超限丢弃；资源有界。
- 转发分类（`VLANRoomPlan.ClassifyDestination`/`ClassifyPacket`）：同房间子网内单播 → 仅发给目的 IP 的当前在线租约持有者（不存在/离线/发送者自己 → 丢弃）；子网定向广播（房间子网广播地址）、受限广播 `255.255.255.255`、组播 `224.0.0.0/4`（含 224.0.0.251、239.255.255.250 等）→ 仅向同房间其他在线持租约参与者扇出（跳过发送者、不含离线、不跨房间/跨网络）；子网外单播/网络地址/0.0.0.0/240.0.0.0/4 等 → 丢弃（无出口、无 NAT、无 ICMP 代答、不注入服务端主机栈）。TTL/首部/负载字节原样透传。客户端接收端同样重组并按外层/内层源与目的再做校验后交付 helper。
- 客户端发送：helper Wintun 读包 → IPC 完整 IPv4 包（源必须为租约 IP）→ 客户端核心按 `min(1200, 服务端通告 max_datagram_size)` `FragmentVLAN` → QUIC DATAGRAM；无租约/未加入/旧服务端丢弃。断线/租约丢失清空重组缓冲与队列。
- 常量/默认值（`pkg/protocol/vlan.go`/`vlan_datagram.go`/`vlan_ipv4.go`）：`VLANMinPrefixLen=16`、`VLANMaxPrefixLen=29`、`HardMaxVLANRoomsPerNetwork=4`、`HardMaxVLANLeasesPerRoom=64`、`VLANDefaultMTU=1400`、`MaxVLANIPv4PacketSize=1500`、`MaxVLANFragmentCount=4`、`DefaultVLANReassemblyMaxInFlight=64`、`DefaultVLANReassemblyTimeout=5s`。

### 15.6 Windows helper 服务与 IPC（契约摘要）

- 服务 `GameLinkVlanHelper`（`gamelink-vlan-helper.exe`，LocalSystem、自动启动）；受保护安装目录 `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`；用户扩展目录 `%APPDATA%\GameLink\extensions\virtual-lan\<version>\`；适配器显示名 `GameLink VLAN`。CLI：`install --user-sid <SID>`（提权，幂等安装/更新，复制文件/登记 SID/注册或更新服务并启动）、`uninstall`（提权，幂等清理）、`service`（SCM 入口）；桌面不直接写 Program Files/SCM。
- 命名管道 `\\.\pipe\GameLinkVlanHelper`：DACL 仅 SYSTEM、Administrators 与登记交互用户 SID 完全控制；一次一个活动会话；新连接完成握手时旧会话状态清理。
- IPC 帧：8 字节头 `[version=1, type, reserved uint16=0, length uint32 BE]` + 载荷；类型 `IPCFrameHello=0x01`（JSON `IPCHello`）、`IPCFrameHelloAck=0x02`（`IPCHelloAck`）、`IPCFrameRequest=0x10`（`IPCRequest`）、`IPCFrameResponse=0x11`（`IPCResponse{id,ok,data?=IPCStatus,error?}`）、`IPCFrameEvent=0x20`（`IPCEvent`：state/log/error）、`IPCFrameData=0x30`（完整 IPv4 包，20..1500，双向）。控制帧 1..65536 字节合法 JSON；DATA 帧经 `ParseIPv4Packet`。握手：5 秒内首帧 HELLO → HELLO_ACK（`disabled` 干净状态）；失败关闭连接。
- 请求 `op`：`enable`（`config` 必填，`options` 可选；启用/全量重配置，幂等）、`disable`（幂等停用，清适配器 IPv4 配置/规则，保留服务）、`update_lease`（要求已启用；更新租约/配置）、`configure`（要求已启用；仅更新 `options.discovery_firewall`）、`status`、`ping`；成功响应 `data` 均为 `IPCStatus`（state disabled/enabled/error、enabled、租约字段、firewall_rules、packet_stats、last_error?）。`IPCLeaseConfig` 字段：`network_id, room_id, ip, prefix_len, subnet, mtu`（规范校验见 [virtual-lan.md](virtual-lan.md) §12.5）。错误码：`BAD_REQUEST`、`UNSUPPORTED_OP`、`NOT_ENABLED`、`INVALID_CONFIG`、`ADAPTER_ERROR`、`FIREWALL_ERROR`、`INTERNAL`。
- 管道断开/桌面崩溃：helper 立即停用转发并清除适配器 IPv4 配置/路由/防火墙规则，保持服务等待重连（新连接从 `disabled` 开始）；桌面重连后重新 HELLO + `enable`；休眠唤醒后 helper 恢复并 `EVENT(kind=state)` 上报，桌面重新协商租约后 `update_lease`/`enable`。数据帧方向校验、队列丢弃、日志不得含载荷/密钥见 [virtual-lan.md](virtual-lan.md) §12.6；共享编解码在 `pkg/protocol/vlan_ipc.go`。
- 防火墙/网络位置、Wintun 驱动、UAC、SCM、休眠恢复、真实双机发现等由扩展/桌面实现与 QA/人工清单验证；契约任务本身未实跑这些外部环境（NOT RUN）。

### 15.7 官方扩展清单与扩展包（`pkg/extmanifest`）

- 官方清单固定路径：仓库 `main` 的 `extensions/manifest.json` → `https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json`。清单信封印封 `{schema:1, algorithm:"ed25519", payload:"<规范 JSON 字符串>", signature:"<128 位小写 hex>"}`；签名输入 = `ASCII("gamelink/ext-manifest/v1\n") || payload 字节`；`Verify`/`VerifyOfficial` 严格拒绝未知字段/非规范 payload/无效签名；官方公钥为 `pkg/extmanifest/official_key.go` 的 `OfficialPublicKeyHex` 常量（由发布流水线任务填入生产公钥；空 → `ErrNoOfficialKey`）。
- Payload `Manifest{schema:1, generated_at, extensions[]}`；`Extension` 字段：`id, name, description, version, release_tag, asset_name, download_url, size, sha256, min_client_version, min_server_version, platforms`。`download_url` 必须恰为 `https://github.com/PaperOfDove/GameLink/releases/download/<release_tag>/<asset_name>`。v0.2.5 官方条目：`id=virtual-lan`、`version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`min_client_version=0.2.5`、`min_server_version=0.2.5`、`platforms=["windows"]`。规范化规则（键排序、字符串转义、整数、拒绝重复键/浮点/尾随数据/非规范形式）见 [extensions.md](extensions.md) §4。
- 扩展 zip 仅根目录普通文件：必选 `extension.json`、`gamelink-vlan-helper.exe`、`wintun.dll`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`；可选 `wintun.sys`、`README.txt`；拒绝目录/子目录/路径穿越/反斜杠/符号链接/加密/重复/未知条目。`extension.json`（`PackageMetadata`）schema=1，`id/version/min_client_version/min_server_version/platforms` 必须与已签名条目一致，`helper_executable=gamelink-vlan-helper.exe`、`service_name=GameLinkVlanHelper`、`wintun_dll=wintun.dll`。下载后必须 `VerifyPackage`（大小+SHA-256）与 `VerifyVLANPackage`（zip 结构+元数据）均通过才可原子安装；失败保留旧版本；仅手动安装/更新/卸载；仅官方 GitHub Releases 在线下载，无离线/第三方源/镜像。
- 发布流水线契约：GitHub Actions secret `EXT_VLAN_SIGNING_KEY`（标准 base64 的 32 字节 Ed25519 种子，或自洽 64 字节私钥；经 `ParseSigningSeedBase64` 解码）；独立 Release `ext-vlan-v1.0.0` 上传 `gamelink-ext-virtual-lan-1.0.0.zip`，随后把已签名 `extensions/manifest.json` 提交到 `main`；私钥绝不入库/打印/上传。真实 Actions 运行与 Release 由后续任务/captain 执行，未运行前标 NOT RUN。详见 [extensions.md](extensions.md) §10–§11。

### 15.8 实现方对照入口

| 角色/任务 | 依赖的共享契约与实现要点 |
|---|---|
| server-dev | `pkg/protocol` VLAN 类型/`VLANCapability`/`VLANState.Validate`/`VLANReassembler`/`ParseIPv4Packet`/`ClassifyPacket`；`pkg/config` `PersistedVLAN` 与校验；[virtual-lan.md](virtual-lan.md) §4–§10；版本元数据按各自任务书 |
| client-dev | `pkg/protocol` 消息/事件/能力、VLAN 数据面分片/重组/校验、IPC 客户端类型（`vlan_ipc.go`）；[virtual-lan.md](virtual-lan.md) §2、§5–§6、§10–§11 |
| ext-dev | `pkg/protocol/vlan_ipc.go`（帧/消息/状态校验）、`ParseIPv4Packet`/`ClassifyDestination`、`pkg/extmanifest`（包元数据/zip 布局/常量）；[virtual-lan.md](virtual-lan.md) §12、[extensions.md](extensions.md) §9；真实 Wintun/service/UAC/防火墙/休眠为人工验证边界 |
| gui-dev | `pkg/extmanifest`（`VerifyOfficial`/`VerifyVLANPackage`/semver/包元数据）、`pkg/protocol/vlan_ipc.go`（IPC 客户端）、`pkg/protocol` VLAN 消息/状态；[extensions.md](extensions.md) §10、[virtual-lan.md](virtual-lan.md) §12；UI 文案精简不改日志/错误原文 |
| qa | 共享包单测向量（`pkg/protocol/vlan*_test.go`、`pkg/config/state_vlan_test.go`、`pkg/extmanifest/*_test.go`）与两份技术契约 |

共享契约任务（t1）不实现服务端/客户端业务逻辑、helper、desktop 或 workflow；所有新增测试仅覆盖共享类型/编解码/校验/持久化模型/验签与包校验，外部环境行为由相应任务与 QA 实跑并如实标注。
