# Game Link（鸽链）协议与共享基础规范 v1

> 状态：**已冻结，可并行实现**（协议版本 `1`，ALPN `gamelink/1`，模块路径 `github.com/game-link/game-link`）。
>
> 本文档与 `pkg/` 下的共享 Go 包共同构成服务端（server-core）、客户端核心（client-core）、
> 图形客户端（gui-shell / desktop-integration）、安全验证（qa）与文档（docs）之间的接口契约：
>
> - **行为、状态机、错误语义**以本文档为准；
> - **JSON 字段名、定长二进制字段的文本编码、帧/数据报字节布局**以 `pkg/` 代码与本文档一致为准
>   （`pkg/protocol`、`pkg/invite`、`pkg/config`、`pkg/transport` 已被测试覆盖，可直接复用，不必重复造轮子）。
>
> 如需变更协议，先与 captain / architect 协调；任何破坏兼容的修改必须升级 `ProtocolVersion`、
> `ALPN` 或邀请码格式版本。新增可选 JSON 字段（接收方忽略未知字段）属于兼容变更。

---

## 目录

1. [术语与总体架构](#1-术语与总体架构)
2. [传输层：QUIC + TLS 1.3 单连接](#2-传输层quic--tls-13-单连接)
3. [帧格式与长度上限](#3-帧格式与长度上限)
4. [控制连接、认证与角色权限](#4-控制连接认证与角色权限)
5. [控制消息与房间生命周期](#5-控制消息与房间生命周期)
6. [TCP 中继（流）](#6-tcp-中继流)
7. [UDP 中继（QUIC DATAGRAM）](#7-udp-中继quic-datagram)
8. [错误码总表](#8-错误码总表)
9. [安全要求与边界](#9-安全要求与边界)
10. [邀请码、密钥与指纹格式](#10-邀请码密钥与指纹格式)
11. [配置模型与默认值](#11-配置模型与默认值)
12. [仓库结构、模块与构建测试命令](#12-仓库结构模块与构建测试命令)
13. [已知限制与设计取舍](#13-已知限制与设计取舍)
14. [变更管理](#14-变更管理)

---

## 1. 术语与总体架构

| 术语 | 含义 |
|---|---|
| 中继服务端（relay） | 部署在公网服务器上的 Go 程序，监听**单个 UDP 端口**（默认 443），提供 QUIC/TLS 1.3 接入与房间内中继。 |
| 房主（host） | 掌握「建房密钥」的人。持有建房密钥的客户端可认证为房主，创建/管理房间、声明服务、生成邀请码、踢人。**每台服务端只有一个房主主体**（由配置中的房主公钥决定）。 |
| 成员（member） | 通过邀请码加入某个房间的设备。只能访问该房间房主声明的服务，不能声明服务、不能管理房间。 |
| 网络 / 房间（network / room） | 由 `network_id`（128 bit 随机数，32 位 hex）标识的隔离单元。同一服务端可有多个房间（上限见 `limits.max_rooms`）。 |
| 服务（service） | 房主声明的端口映射：协议（TCP/UDP）、房主本机目标端口 `local_port`、成员侧对外端口 `external_port`、名称。 |
| 建房密钥（host key） | 256 bit 高熵随机材料，文本形如 `glhost_<52 位 z-base-32>`。`gamelink-server init` 只输出一次明文；服务端配置只保存由其派生的**公钥**。 |
| 设备身份（device identity） | 成员客户端本地生成的 Ed25519 密钥对；加入成功时向服务端登记公钥与 `member_id`。此后凭设备私钥签名恢复会话，不再依赖邀请码。 |
| 邀请码（invite code） | 长文本 `GLI1-...`，内含服务端地址、证书指纹、`network_id`、256 bit 邀请密钥、有效期与校验和。 |
| 映射回环地址 | 成员本机为每个导入网络分配的独立 `127.77.x.y`（`127.77.0.0/16`）。成员游戏连接到 `127.77.x.y:external_port`，由客户端核心经中继转发。 |

数据流（ASCII 示意）：

```text
成员本机游戏 ──TCP/UDP──▶ 127.77.x.y:external_port（成员客户端监听）
                              │  QUIC 连接（控制流 + TCP 中继流 + UDP DATAGRAM）
                              ▼
                       中继服务端（只按 房间/服务 路由，不访问玩家局域网）
                              │  QUIC 连接（控制流 + TCP 中继流 + UDP DATAGRAM）
                              ▼
房主客户端 ──TCP/UDP──▶ 127.0.0.1:local_port（房主的游戏服务）
```

关键约束：

- 服务端**从不**主动连接玩家网络或游戏端口；它只在两条已认证的 QUIC 连接之间转发字节/数据报。
- 成员客户端**只**监听回环映射网段，**只**能请求自己所在房间中已声明的 `service_id`；协议里不存在任意目标地址字段。
- 房主客户端**只**连接 `127.0.0.1:local_port`，且 `local_port` 取自房主自己的本地服务登记，不信任服务端下发的端口。
- 每条 QUIC 连接：成员会话绑定**一个**房间；房主会话可管理**多个**房间（每个房间上限独立）。
- 一个房间同一时刻只有**一个**在线房主会话（新会话接管旧会话，见 §5.8）。

---

## 2. 传输层：QUIC + TLS 1.3 单连接

### 2.1 连接与 ALPN

- 传输协议：QUIC（RFC 9000/9001/9002），**必须**启用 QUIC DATAGRAM（RFC 9221，UDP 中继必需）。
- TLS：**仅 TLS 1.3**；ALPN 唯一允许值 `gamelink/1`（`protocol.ALPN`）。
- 每个客户端与服务器之间只有**一条** QUIC 连接承载控制流、全部中继流与数据报（断线重连时建立新连接）。
- 服务端不要求 TLS 客户端证书；身份认证全部在应用层完成（§4）。
- 服务端与客户端都**禁用单向流**（`MaxIncomingUniStreams = -1`）；任何单向流均视为协议违规。

### 2.2 服务端证书与指纹固定

- `gamelink-server init` 生成自签名的 **Ed25519** 服务端证书（X.509，自签名，`KeyUsageDigitalSignature` / `ExtKeyUsageServerAuth`），
  以 PEM 写入 `cert_file`（`CERTIFICATE`）与 `key_file`（PKCS#8 `PRIVATE KEY`）。默认有效期 10 年；`pkg/transport` 提供生成/加载函数。
- **证书指纹** `Fingerprint = SHA-256(叶子证书 DER 编码)`（32 字节，文本为 64 位小写 hex）。
  - 服务端 `init` 应打印指纹，供房主首次配置时与客户端界面对照。
  - 邀请码携带该指纹。
- 客户端**不使用**系统 CA、不校验证书有效期或主机名，唯一信任锚是固定指纹：
  - `transport.ClientTLSConfig(pinned)`：握手时以常量时间比较 `SHA-256(peer rawCerts[0])` 与 `pinned`，不一致即中止并返回 `ErrFingerprintMismatch`
    （实现为 `InsecureSkipVerify: true` + `VerifyPeerCertificate` 固定校验；零指纹直接拒绝拨号）。
  - **成员**：指纹来自邀请码（`invite.CertFingerprint`），首次连接即按固定指纹拨号。
  - **房主首次连接某服务器（TOFU）**：`HostProfile.ServerFingerprint` 为零时，使用 `transport.TOFUTLSConfig(onPresent)` 完成握手，
    把捕获到的指纹展示给用户，由其确认与服务端 init 输出一致后再持久化到 `HostProfile.ServerFingerprint` 与对应 `NetworkProfile.ServerFingerprint`。
    **在用户确认之前，不得在该连接上发送建房密钥或任何敏感数据**（`TOFUTLSConfig` 的注释是规范的一部分）。
    之后每次拨号一律使用 `ClientTLSConfig(pinned)`；指纹变化必须报错并提示中间人/服务器重装风险，不得静默接受新指纹。

### 2.3 流与数据报的用途

| QUIC 对象 | 发起方 | 用途 |
|---|---|---|
| 双向流 #0（控制流） | 客户端打开，**必须是客户端打开的第一条双向流** | 双向传输控制帧（§3–§5）：请求/响应/事件。 |
| 客户端发起的其余双向流 | 仅成员 | 每个被中继的 TCP 连接一条（§6）。房主不得向服务端打开额外双向流。 |
| 服务端发起的双向流 | 仅向房主连接 | 每个被中继的 TCP 连接一条（§6）。服务端不得向成员连接打开流。 |
| QUIC DATAGRAM | 双方（认证后） | 仅承载 UDP 中继分片（§7）；未认证连接收到的数据报一律丢弃。 |

### 2.4 推荐的 QUIC 参数（`pkg/transport` 已固化）

| 参数 | 值 | 说明 |
|---|---|---|
| `HandshakeIdleTimeout` | 5 s | 握手空闲超时。 |
| `MaxIdleTimeout` | 30 s | 握手完成后的连接最大空闲；两端取较小值。 |
| `KeepAlivePeriod` | 10 s | QUIC PING 保活，使空闲连接保持在线（应用层另可用 `PING` 测 RTT）。 |
| `AuthTimeout`（服务端） | 15 s（推荐） | 连接建立后超过该时间仍未完成认证，服务端发送/直接以 `ConnErrAuthFailed` 关闭连接。 |
| `EnableDatagrams` | `true` | 两端必须一致，否则 UDP 中继不可用。 |
| `MaxIncomingStreams`（服务端） | `limits.max_relay_streams_per_conn + 4` | 控制流占 1 条额度，另留余量；超出上限的中继流由应用层重置（`RelayErrTooManyStreams`）。 |
| `MaxIncomingStreams`（客户端） | `protocol.HardMaxRelayStreamsPerHost + 4`（4100） | 供房主接收服务端发起的中继流；实际并发同时受通告的 `limits.max_relay_streams_per_host` 限制。 |
| `MaxIncomingUniStreams` | `-1` | 禁止单向流。 |

重连建议：客户端在连接关闭（QUIC 空闲超时、`CONNECTION_CLOSE`、网络错误）后以指数退避重连
（建议 0.5 s 起，乘 2，上限 10 s，加随机抖动）；收到 `ConnErrKicked` / `ConnErrRoomClosed` / `DEVICE_REVOKED` 时**停止**自动重连。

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

- `flags` 或 `reserved` 非零、长度超限、JSON 非法均属违规：控制流上服务端/客户端应以 `ConnErrProtocolError` 关闭连接；
  中继流前导非法由对应一方重置该流（§6）。
- 读取超限帧时**不得**先分配载荷内存（共享 `ReadFrame` 已保证）。
- 一条控制流上帧顺序严格按写入顺序到达；`FrameWriter` 用于多协程并发写同一流的互斥保护（服务端同时发响应与事件时必须使用）。

### 3.2 类型编码空间

| 范围 | 方向 | 用途 |
|---|---|---|
| `0x01–0x3F` | 客户端 → 服务端 | 请求 |
| `0x40–0x7F` | 服务端 → 客户端 | 事件（仅控制流） |
| `0x81–0xBF` | 服务端 → 客户端 | 响应；**响应类型 = 请求类型 \| 0x80** |
| `0xC0–0xCF` | 双方（仅中继流首帧） | `STREAM_HELLO = 0xC0` |

| 类型 | 值 | 方向/角色 | 名称 |
|---|---|---|---|
| 请求 | `0x01` | C→S | `HELLO` |
| 请求 | `0x02` | C→S（房主） | `HOST_AUTH` |
| 请求 | `0x03` | C→S（成员首次） | `MEMBER_JOIN` |
| 请求 | `0x04` | C→S（成员恢复） | `MEMBER_RESUME` |
| 请求 | `0x05` | C→S（房主） | `ROOM_OPEN` |
| 请求 | `0x06` | C→S（房主） | `ROOM_CLOSE` |
| 请求 | `0x07` | C→S（房主/成员） | `ROOM_GET` |
| 请求 | `0x08` | C→S（房主） | `SERVICE_SET` |
| 请求 | `0x09` | C→S（房主） | `SERVICE_DELETE` |
| 请求 | `0x0A` | C→S（房主） | `INVITE_SET` |
| 请求 | `0x0B` | C→S（房主） | `MEMBER_KICK` |
| 请求 | `0x1F` | C→S（任意阶段） | `PING` |
| 事件 | `0x41` | S→C | `EVENT_ROOM_STATE` |
| 事件 | `0x42` | S→C | `EVENT_KICKED` |
| 事件 | `0x44` | S→C | `EVENT_GOING_AWAY` |
| 事件 | `0x45` | S→C | `EVENT_ROOM_CLOSED` |
| 中继前导 | `0xC0` | 中继流 | `STREAM_HELLO` |

### 3.3 载荷上限（按上下文）

| 上下文 | 最大载荷（不含 8 字节帧头） | 常量 |
|---|---|---|
| 认证完成前的一切帧（`HELLO`、`HOST_AUTH`、`MEMBER_JOIN`、`MEMBER_RESUME`、认证前的 `PING` 及其响应） | 4096 字节 | `protocol.MaxPreAuthPayload` |
| 认证后的控制流帧（服务端通告 `limits.max_control_payload`，硬上限 65536） | 默认 65536 字节 | `protocol.MaxControlPayload` |
| 中继流首帧 `STREAM_HELLO` | 1024 字节 | `protocol.MaxStreamPreamblePayload` |
| 单个 QUIC DATAGRAM 应用载荷（含 40 字节头） | 1200 字节（或通告的 `limits.max_datagram_size`，更小） | `protocol.MaxRelayDatagramSize` |

超限处理：控制流上直接 `ConnErrProtocolError` 关闭；中继流前导超限 → 对端重置该流（`RelayErrProtocolError`）；UDP 数据报超限/非法 → 静默丢弃。

### 3.4 JSON 约定

- 编码 UTF-8；字段名为小写下划线。
- **所有定长二进制字段**（`NetworkID`、`MemberID`、`ServiceID`、`Fingerprint`、`InviteKey`、`InviteKeyHash`、`Nonce`、`PublicKey`、`Signature`、`DeviceSeed`）
  在 JSON 中均为**小写十六进制字符串**（无 `0x` 前缀）：长度分别固定为 32/32/16/64/64/64/64/64/128/64 个字符。解码时可接受大写，输出必须小写。
- 时间戳为 Unix **秒**（`int64`），由服务端时钟给出权威值（`server_time`）。
- 接收方**必须忽略未知字段**；未知事件类型客户端应忽略；未知响应类型客户端应忽略。
- 非法十六进制、长度不符、JSON 类型错误 → 视为该请求载荷非法（`BAD_REQUEST`），不得导致进程崩溃。
- 示例中 `<...>` 为占位符；本文档所有地址、密钥、ID 示例均为合成测试数据。

---

## 4. 控制连接、认证与角色权限

### 4.1 控制流建立与请求模型

1. 客户端 QUIC 握手成功后**立即**打开第一条双向流作为控制流（`conn.OpenStreamSync`），并在其上发送第一帧 `HELLO`。
2. 服务端 `AcceptStream` 得到的第一条客户端双向流即控制流，第一帧必须是 `HELLO`；否则以 `ConnErrProtocolError` 关闭连接。
3. 所有请求都带 `id`（`uint64`，**必须非零**，同一连接内唯一；推荐从 1 起严格递增）。响应必须原样回显 `id`。
4. 客户端可在同一连接上流水线发送多个请求；服务端可按任意顺序回复，按 `id` 关联。同一房间的状态变更必须被服务端串行化。
5. 事件没有 `id`，可穿插在响应之间；客户端读循环按帧类型分发。
6. 服务端**不会**在控制流上向客户端发送请求类型帧；客户端收到 `0x01–0x3F` 应视为协议违规并关闭连接。
7. 客户端不得在认证前发送 `ROOM_*`/`SERVICE_*`/`INVITE_SET`/`MEMBER_KICK`。

### 4.2 响应信封

响应帧类型 = 请求类型 `| 0x80`，载荷为：

```json
{"id":7,"ok":true,"data":{ ... }}
{"id":7,"ok":false,"error":{"code":"INVITE_EXPIRED","message":"邀请码已过期","retry_after_ms":0}}
```

- `data` 仅在成功时出现；`error` 仅在失败时出现（`retry_after_ms` 可选，仅 `RATE_LIMITED` 等场景使用）。
- 失败响应的 `error.code` 取值见 §8.1；`message` 仅供展示/日志，客户端**不得**依赖其文本做逻辑判断，必须以 `code` 为准。
- Go：`protocol.OKFrame(reqType, id, data)`、`protocol.ErrorFrame(reqType, id, code, message)`、`protocol.ErrorResponseFrame(...)`、
  `protocol.ParseResponse(frame)`、`resp.DecodeData(&dst)` / `protocol.DataAs[T](resp)`（失败时返回 `*protocol.APIError`）。

### 4.3 `HELLO`（0x01）与 `SERVER_HELLO`

客户端请求（认证前 ≤ 4096 字节）：

```json
{"id":1,"client_name":"desktop","client_version":"1.0.0","platform":"windows","role":"host"}
```

`client_name/client_version/platform/role` 均为可选提示（`role` 取 `host` 或 `member`），服务端可仅用于日志，不得据此授权。

服务端成功响应 `data`（`protocol.ServerHelloData`）：

```json
{
  "protocol": 1,
  "nonce": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
  "server_time": 1800000000,
  "server_name": "Game Link Relay",
  "limits": {
    "max_rooms": 16, "max_services_per_room": 32, "max_members_per_room": 32,
    "max_relay_streams_per_conn": 128, "max_relay_streams_per_host": 1024,
    "max_udp_flows_per_conn": 64, "max_udp_routes_per_host": 2048,
    "max_control_payload": 65536, "max_datagram_size": 1200, "udp_flow_idle_seconds": 60
  }
}
```

规则：

- 每个连接服务端生成新的 256 bit 随机 `nonce`，仅本连接有效、一次性用于本连接的认证挑战；`nonce` 不得全零或可预测。
- `server_time` 为服务端当前 Unix 秒；`limits` 为服务端生效资源上限（必须通过 `Limits.Validate()`，见 §11.2）。
- 协议版本不支持时：响应 `ok=false, error.code=UNSUPPORTED_VERSION`，随后以 `ConnErrProtocolError` 关闭连接。
- `HELLO` 之后认证前只接受 `HOST_AUTH`/`MEMBER_JOIN`/`MEMBER_RESUME`/`PING`；重复 `HELLO` → `ConnErrProtocolError`。
- 客户端必须检查 `data.protocol == 1`；接收到 `ok=true` 但协议不符时按不兼容处理并断开。
- 服务端在连接建立后 `AuthTimeout`（推荐 15 s）内未完成认证必须关闭（`ConnErrAuthFailed`）。

### 4.4 房主认证 `HOST_AUTH`（0x02）

- 服务端配置保存房主公钥 `host_public_key`（= 建房密钥派生公钥，§10.1）；服务端**不保存**建房密钥明文或私钥。
- 客户端由建房密钥派生 Ed25519 密钥对，对 `SERVER_HELLO.nonce` 签名：

```text
HostAuthSigningInput = ASCII("gamelink/v1/host-auth\n") || nonce[32 bytes]
signature            = Ed25519_Sign(host_private_key, HostAuthSigningInput)
```

请求：

```json
{"id":2,"signature":"<128 位 hex Ed25519 签名>"}
```

成功响应 `data`：`{"server_time":1800000000,"host_key_id":"0123456789abcdef"}`（`host_key_id` 可选，16 位 hex，仅展示）。

失败：

- 签名错误/格式错误/公钥不匹配 → `UNAUTHORIZED`；服务端记录失败计数（按 IP 限流），响应后以 `ConnErrAuthFailed` 关闭连接。
- 已验证过其他身份后再次认证 → `ALREADY_AUTHENTICATED`（不改变现有身份）。
- 认证成功后会话角色为 `host`。房主认证本身不改变任何房间状态；随后通过 `ROOM_OPEN` 打开/恢复房间。

Go：`protocol.DeriveHostKeyPair(raw)`、`protocol.SignHostAuth(priv, nonce)`、`protocol.VerifyHostAuth(pub, nonce, sig)`、`protocol.HostKeyID(pub)`。

### 4.5 成员：`MEMBER_JOIN`（0x03）、`MEMBER_RESUME`（0x04）、设备身份与吊销

**首次加入 `MEMBER_JOIN`**（必须在 `SERVER_HELLO` 之后、未认证状态）：

```json
{
  "id": 2,
  "network_id": "00112233445566778899aabbccddeeff",
  "invite_key": "<64 位 hex，邀请码中的 256 bit 邀请密钥明文>",
  "device_public_key": "<64 位 hex，Ed25519 设备公钥>",
  "device_name": "小明的电脑"
}
```

服务端校验（顺序即建议顺序）：

1. 速率限制（按 IP 的 join 尝试、认证失败计数）→ `RATE_LIMITED`。
2. `network_id`、`invite_key`、`device_public_key` 非零；`device_name` 合法名称（§5.0）→ 否则 `BAD_REQUEST`。
3. 房间存在 → 否则 `ROOM_NOT_FOUND`。
4. 房间已配置邀请码，且 `inviteKey.Hash() == room.inviteHash`（常量时间比较）→ 否则 `INVITE_INVALID`（包含已更换的旧邀请码、未配置邀请码）。
5. 未过期：`ExpiresAt == 0 || now < ExpiresAt` → 否则 `INVITE_EXPIRED`（`now >= ExpiresAt` 即过期）。
6. 设备公钥未被吊销（见下）→ 否则 `DEVICE_REVOKED`。
7. 成员记录数（含离线成员）< `limits.max_members_per_room` → 否则 `MEMBER_LIMIT`。

成功：

- 分配随机 `member_id`（128 bit，32 位 hex，房间内唯一）；创建成员记录 `{member_id, device_public_key, device_name, online:true, joined_at:now, last_seen_at:now}`。
- 会话绑定到 `(room, member_id)`；响应 `data` 为 `MemberAuthData{member_id, room}`（`room` 为成员视角快照，**不含** `invite`）。
- 房间 `revision++`，向房间内其他在线会话广播 `EVENT_ROOM_STATE`（见 §5.7）。

失败响应后服务端一律以 `ConnErrAuthFailed` 关闭连接（除下文 `DEVICE_REVOKED` 同样关闭）；客户端换新连接重试。

> 说明：邀请密钥明文只用于本次校验；服务端仅保存 `InviteKey.Hash()`。同一设备公钥每次成功 `MEMBER_JOIN` 都会创建新的成员记录（推荐客户端优先 `MEMBER_RESUME`；只有本地无成员记录或服务端返回 `MEMBER_NOT_FOUND` 且未被吊销时才回退 `MEMBER_JOIN`）。

**恢复会话 `MEMBER_RESUME`**（已加入成员重连；不依赖邀请码是否过期）：

```json
{
  "id": 3,
  "network_id": "00112233445566778899aabbccddeeff",
  "member_id": "3132333435363738393a3b3c3d3e3f40",
  "signature": "<128 位 hex Ed25519 签名>"
}
```

```text
MemberResumeSigningInput = ASCII("gamelink/v1/member-resume\n") || nonce[32] || network_id[16] || member_id[16]
signature                = Ed25519_Sign(device_private_key, MemberResumeSigningInput)
```

服务端校验：

1. 速率限制 → `RATE_LIMITED`。
2. 房间存在 → 否则 `ROOM_NOT_FOUND`。
3. `(network_id, member_id)`：
   - 活跃成员记录：用登记的设备公钥验证签名；失败/零签名 → `UNAUTHORIZED`。
   - 已吊销墓碑：→ `DEVICE_REVOKED`。
   - 不存在（从未有过或服务端状态丢失）：→ `MEMBER_NOT_FOUND`。
4. 成功：若该成员正在另一连接在线，新连接接管（旧连接以 `ConnErrGoingAway` 关闭，旧连接的中继流/路由回收）；标记 `online=true, last_seen_at=now`，绑定会话，必要时 `revision++` 并广播；响应 `MemberAuthData{member_id, room}`。

失败响应后服务端以 `ConnErrAuthFailed` 关闭连接。

**设备身份（客户端）**：`protocol.GenerateDeviceSeed()` 生成 32 字节种子（敏感，存 DPAPI/密钥存储），`seed.PublicKey()` 得公钥；
`seed.PrivateKey()` 用于 `SignMemberResume`。`MEMBER_JOIN` 成功后客户端持久化 `member_id`。被踢 / `DEVICE_REVOKED` 后客户端必须把该网络标记为「已被移出」，
停止自动重连，提示用户联系房主获取新邀请码；只有用户重新导入新的邀请码后才可再次加入。

**吊销与重新邀请语义**：

- `MEMBER_KICK` 移除活跃记录，同时保留**吊销墓碑**（`member_id` 与设备公钥）。
- 被吊销设备：`MEMBER_RESUME` → `DEVICE_REVOKED`；即使仍持有旧邀请密钥，`MEMBER_JOIN` 也以 `DEVICE_REVOKED` 拒绝。因此踢人后旧设备**立即且持续**失效，不依赖旧邀请码是否过期。
- 房主 `INVITE_SET` **更换**邀请密钥哈希（新哈希 ≠ 当前哈希）时，服务端清空该房间全部吊销墓碑：新邀请码视为房主有意重新接纳设备（原被踢设备导入新邀请码后可再次加入）。
- 仅延长/缩短有效期而哈希不变（同一邀请码改 TTL）**不清除**吊销。
- 房间关闭/删除时清除其全部记录与墓碑。无 `StateFile` 的服务端重启会丢失吊销墓碑（见 §5.8）。

### 4.6 角色与请求权限矩阵

| 请求 | 未完成 HELLO | 已 HELLO 未认证 | 房主会话 | 成员会话 |
|---|---|---|---|---|
| `HELLO`（首帧之后） | 非 HELLO 首帧 → 关连接 | `ConnErrProtocolError` | `ConnErrProtocolError` | `ConnErrProtocolError` |
| `PING` | `ConnErrProtocolError`（首帧非 HELLO） | 允许 | 允许 | 允许 |
| `HOST_AUTH` / `MEMBER_JOIN` / `MEMBER_RESUME` | `ConnErrProtocolError` | 允许（失败即关连接） | `ALREADY_AUTHENTICATED` | `ALREADY_AUTHENTICATED` |
| `ROOM_OPEN` / `ROOM_CLOSE` / `SERVICE_SET` / `SERVICE_DELETE` / `INVITE_SET` / `MEMBER_KICK` | 关连接 | `NOT_AUTHENTICATED` | 允许（房间须已在本连接打开，否则 `ROOM_NOT_FOUND`） | `FORBIDDEN` |
| `ROOM_GET` | 关连接 | `NOT_AUTHENTICATED` | 仅本连接已打开的房间，否则 `ROOM_NOT_FOUND` | 仅自己的房间；其他 `network_id` → `FORBIDDEN` |
| 未知请求类型 `0x01–0x3F` | — | `UNSUPPORTED_MESSAGE`（可解析 `id` 时） | 同左 | 同左 |

补充：

- 角色不允许的请求：返回相应错误响应，**不执行**任何动作；重复滥用可按限流处理或关连接，但不得影响其他连接。
- 已知请求类型但载荷 JSON 非法或 `id == 0`：返回 `BAD_REQUEST`（`id` 能解析则回显，否则 0），不执行动作；同一连接累计 3 次畸形请求后服务端可 `ConnErrProtocolError` 关闭。
- 帧头 flags/reserved 非零、长度超限：立即 `ConnErrProtocolError` 关闭（无法安全重新同步）。
- 控制流上收到事件/响应/中继前导类型（`0x40–0x7F`、`0x81–0xCF`）由客户端发往服务端：`ConnErrProtocolError`。

---

## 5. 控制消息与房间生命周期

> 所有定长 ID/哈希/签名示例均为十六进制字符串；结构体字段定义见 `pkg/protocol/messages.go`，JSON tag 与下文一致。

### 5.0 通用校验

| 项 | 规则 |
|---|---|
| `network_id` / `member_id` / `service_id` | 非零；服务端生成/校验格式（长度由定长类型保证）。`network_id`、`service_id` 由房主客户端用 `crypto/rand` 生成；`member_id` 由服务端生成。 |
| 名称（房间名、服务名、设备名） | 合法 UTF-8；非空；无首尾空白；不含控制字符；UTF-8 字节长度 ≤ 96（`MaxNameBytes`）。见 `protocol.ValidName`。 |
| 协议 | 仅 `"tcp"` 或 `"udp"`（小写）。 |
| 端口 | 整数 `1..65535`。 |
| `expires_at` | Unix 秒；`0` 表示长期有效；负值非法。`INVITE_SET` 中非零值必须 `> 服务端当前时间`，否则 `INVITE_EXPIRY_INVALID`。 |
| 未知/多余字段 | 忽略。 |
| 校验失败 | 返回 `BAD_REQUEST`（服务/端口冲突用专门错误码），不产生任何状态变化。 |

### 5.1 公共数据结构

**`RoomState`（房间完整快照）**：

```json
{
  "network_id": "00112233445566778899aabbccddeeff",
  "name": "樱花联机",
  "host_online": true,
  "revision": 7,
  "services": [
    {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565},
    {"service_id":"0807060504030201","name":"Minecraft UDP","protocol":"udp","local_port":25565,"external_port":25565}
  ],
  "members": [
    {"member_id":"3132333435363738393a3b3c3d3e3f40","device_name":"小明的电脑","online":true,"joined_at":1800000100,"last_seen_at":1800000200}
  ],
  "invite": {"configured": true, "expires_at": 1800259200, "updated_at": 1800000000},
  "created_at": 1800000000,
  "updated_at": 1800000200
}
```

- `services`：按 `service_id` 文本升序排序；空时为 `[]`（不得为 `null`）。
- `members`：仅成员（不含房主）；按 `(joined_at, member_id)` 升序；空时为 `[]`。离线成员保留，`online=false`。
- `invite`：**仅房主会话可见**，始终由服务端在给房主的快照中给出（未配置时 `{"configured":false,"expires_at":0}`）；**任何发给成员的响应或事件中都必须省略该字段**（`Invite == nil`）。
- `revision`：房间创建时为 1，此后每次成员可见或房主可见状态发生实际变化时 +1（严格递增、不重置，除非房间被删除后重建；持久化恢复后继续递增）。
- `host_online`：存在绑定到该房间的在线房主会话时为 `true`。
- `created_at/updated_at`：服务端 Unix 秒。

**`Service`**：`service_id`、`name`、`protocol`、`local_port`（房主本机 `127.0.0.1` 目标端口）、`external_port`（成员回环地址监听端口）。
同一房间内：`service_id` 唯一；`(protocol, external_port)` 唯一（`PORT_CONFLICT`）；不同协议可使用相同 `external_port`（如 TCP 与 UDP 同端口）；`local_port` 可重复。

**`Member`**：`member_id`、`device_name`、`online`、`joined_at`、`last_seen_at`。成员断开时 `online=false` 并更新 `last_seen_at`。

**`InviteInfo`**：`configured`（是否已登记邀请码哈希）、`expires_at`（0 = 长期）、`updated_at`（可选）。

**`RoomData`**（`ROOM_OPEN`/`ROOM_GET`/`SERVICE_SET`/`SERVICE_DELETE`/`INVITE_SET`/`MEMBER_KICK` 的成功 `data`）：`{"room": RoomState}`。

### 5.2 `ROOM_OPEN`（0x05，房主）— 创建或恢复房间

请求：

```json
{"id": 4, "network_id": "00112233445566778899aabbccddeeff", "name": "樱花联机"}
```

规则：

- `network_id` 非零；新房间要求 `name` 为合法名称，已有房间 `name==""` 表示不改名，非空则校验后更新。
- 房间不存在：房间数达到 `limits.max_rooms` → `ROOM_LIMIT`；否则创建房间：`services=[]`、`members=[]`、无邀请码、`revision=1`、`host_online=true`，绑定当前房主连接，响应 `RoomData`（含 `invite:{configured:false,...}`）。
- 房间已存在且由**当前**连接持有：幂等恢复；若 `name` 变化则更新；确保 `host_online=true`；返回最新 `RoomData`。无变化时不递增 `revision`。
- 房间已存在但当前由**另一条**房主连接持有：**接管**——新连接成为该房间唯一房主会话：
  - 旧连接对该房间的绑定被移除；该房间所有活动 TCP 中继流与 UDP 路由立即回收（成员流以 `RelayErrHostOffline` 或直接终止）；
  - 若旧连接不再持有任何房间，服务端向旧连接发送 `EVENT_GOING_AWAY{reason:"replaced"}` 后以 `ConnErrGoingAway` 关闭；否则旧连接继续管理其余房间，之后对已失去房间的请求返回 `ROOM_NOT_FOUND`；
  - 房间 `host_online` 保持/变为 `true`，`revision++`，向成员广播 `EVENT_ROOM_STATE`；新连接获得完整 `RoomData`。
- 房主重连恢复流程（客户端）：`HELLO → HOST_AUTH → ROOM_OPEN`，随后按本地配置对账：
  1. 对每个本地服务调用 `SERVICE_SET`（幂等 upsert）；
  2. 对响应快照中本地已不存在的服务调用 `SERVICE_DELETE`；
  3. 若本地持有当前邀请码且未过期（或长期有效，按 `server_time` 判断）→ `INVITE_SET` 重新登记同一 `key_hash` 与 `expires_at`；若已过期则跳过（等待房主生成新邀请码）；
  4. 再开始接受/发起中继。
  （服务端有 `StateFile` 且状态完整时这些操作均为幂等无变化；无状态重启后靠此流程恢复。）

### 5.3 `ROOM_CLOSE`（0x06，房主）— 关闭并删除房间

请求：`{"id": 5, "network_id": "..."}`；成功 `data`：`{"network_id":"..."}`（`RoomCloseData`）。

- 房间须已在本房主连接打开，否则 `ROOM_NOT_FOUND`。
- 服务端：回收该房间全部中继流/路由；向每个在线成员发送 `EVENT_ROOM_CLOSED{network_id, reason:"room closed"}` 后以其连接 `ConnErrRoomClosed` 关闭（短暂等待事件冲刷，如 50–100 ms；客户端以关闭码为准）；删除房间及其成员、邀请哈希、服务、吊销墓碑；解除房主绑定。`revision` 随房间消亡不再使用。
- 之后同一 `network_id` 再 `ROOM_OPEN` 将创建全新房间（`revision=1`，旧成员与旧邀请码全部失效）。
- 房主连接本身保持（可继续管理其他房间）。若房主直接断开连接而未 `ROOM_CLOSE`，房间**保留**并进入 `host_online=false`（见 §5.8）。

### 5.4 `SERVICE_SET`（0x08，房主）与 `SERVICE_DELETE`（0x09，房主）

`SERVICE_SET` 请求（按 `service_id` **upsert**）：

```json
{
  "id": 6, "network_id": "00112233445566778899aabbccddeeff",
  "service": {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565}
}
```

- 房间须已在本连接打开，否则 `ROOM_NOT_FOUND`。
- `service` 校验失败 → `BAD_REQUEST`。
- 新增：服务数达 `limits.max_services_per_room` → `SERVICE_LIMIT`；与房间内**其他** `service_id` 出现相同 `(protocol, external_port)` → `PORT_CONFLICT`。
- 已存在同 `service_id`：替换为新声明（允许修改名称/端口/协议；修改后仍需满足端口唯一性）。若新旧声明完全相同 → 幂等无操作、不递增 `revision`、不中断中继流。
- 若声明发生实际变化：服务端必须终止该 `service_id` 下所有活动 TCP 中继流（重置）与 UDP 路由，确保旧端口映射不再生效；`revision++`；广播 `EVENT_ROOM_STATE`；响应 `RoomData`。
- 新服务可用后，成员客户端据快照更新回环监听（§5.9）。

`SERVICE_DELETE` 请求：`{"id":7,"network_id":"...","service_id":"0102030405060708"}`。

- 房间未打开 → `ROOM_NOT_FOUND`；服务不存在 → `SERVICE_NOT_FOUND`。
- 删除并终止该服务全部活动 TCP 流/UDP 路由；`revision++`；广播；响应 `RoomData`。

### 5.5 `INVITE_SET`（0x0A，房主）— 登记 / 更换邀请码

请求：

```json
{
  "id": 8,
  "network_id": "00112233445566778899aabbccddeeff",
  "key_hash": "<64 位 hex = InviteKey.Hash()>",
  "expires_at": 1800259200
}
```

- `key_hash` 非零；`expires_at == 0` 或 `expires_at > 服务端当前时间`，否则 `INVITE_EXPIRY_INVALID`。
- 房主客户端负责生成 256 bit 邀请密钥（`protocol.NewInviteKey()`）与邀请码字符串；**只把 `key.Hash()` 与 `expires_at` 发给服务端**；服务端永远不知道邀请密钥明文。
- 房主计算 `expires_at` 应基于 `SERVER_HELLO.server_time`（`server_time + TTL 秒数`；`TTLNever → 0`），保证与邀请码内嵌值一致且不会因本机时钟偏差被服务端拒绝。
- 该房间当前唯一有效邀请码即 `(key_hash, expires_at)`；新 `INVITE_SET` 原子替换旧值：旧邀请码对新加入立即失效（`INVITE_INVALID`）。已在线/已登记的成员设备身份不受影响。
- 若 `key_hash` 与当前哈希**不同**（更换邀请码）：清空房间吊销墓碑（被踢设备可凭新邀请码重新加入）。
- 若与当前 `(key_hash, expires_at)` 完全相同：幂等无操作。若哈希相同仅 `expires_at` 改变：更新有效期，**不清除**吊销。
- 实际变化时更新 `invite.updated_at`、`revision++`、广播快照（成员快照仍不含 `invite`）、响应 `RoomData`（含房主可见 `invite`）。
- 有效期语义：过期只阻止**新加入**（`MEMBER_JOIN` → `INVITE_EXPIRED`）；已加入成员凭设备身份 `MEMBER_RESUME` 继续，直到被踢出、房间关闭或设备被吊销。

### 5.6 `MEMBER_KICK`（0x0B，房主）

请求：`{"id":9,"network_id":"...","member_id":"3132..."}`。

- 房间未打开 → `ROOM_NOT_FOUND`；目标不是活跃成员 → `MEMBER_NOT_FOUND`（房主不是成员，不可作为目标）。
- 服务端：移除活跃成员记录并写入吊销墓碑（`member_id` + 设备公钥）；回收该成员的活动 TCP 流与 UDP 路由；
  - 若目标在线：发送 `EVENT_KICKED{network_id, reason:"kicked"}`，随后关闭其连接（`ConnErrKicked`）；客户端即使未收到事件也必须依据 `ConnErrKicked` 判定被踢。
  - 若目标离线：无连接可通知，墓碑保证其下次重连得到 `DEVICE_REVOKED`。
- `revision++`；向其余在线会话（含房主）广播 `EVENT_ROOM_STATE`；响应 `RoomData`（已移除该成员的快照）。
- 房主界面应提示：踢人只吊销该设备，不吊销可能已泄露的邀请码；如需彻底阻断旧邀请码，请「更换邀请码」。

### 5.7 `PING`（0x1F）与事件

`PING` 在 `HELLO` 之后任意阶段可用（认证前受 `MaxPreAuthPayload` 限制）。
请求：`{"id":10,"client_time":1800000000}`（`client_time` 可选）；响应 `data`：`{"server_time":1800000000}`。

事件均为服务端 → 客户端、无 `id`，定义如下：

| 事件 | 类型 | 载荷 | 触发 |
|---|---|---|---|
| `EVENT_ROOM_STATE` | `0x41` | `{"room": RoomState}` | 房间状态每次实际变化（`revision++`）后向房间内所有在线会话广播；成员版本省略 `invite`。 |
| `EVENT_KICKED` | `0x42` | `{"network_id":"...","reason":"kicked"}` | 当前成员被踢；随后关闭连接 `ConnErrKicked`。 |
| `EVENT_ROOM_CLOSED` | `0x45` | `{"network_id":"...","reason":"room closed"}` | 房间被房主关闭；随后关闭成员连接 `ConnErrRoomClosed`。 |
| `EVENT_GOING_AWAY` | `0x44` | `{"reason":"server shutdown","reconnect_after_ms":1500}` | 服务端优雅停机（对所有已认证连接）；随后 `ConnErrGoingAway` 关闭。 |

客户端处理规则：以 `revision` 去重/排序——收到 `room.revision <= 当前已应用 revision` 的快照可忽略（同 revision 重复快照幂等）；只应用更高 revision 的完整快照。请求响应与广播事件可能针对同一变更各到达一次，重复无副作用。客户端不得把成员快照中缺失的 `invite` 解释为邀请码被清除。

### 5.8 服务端状态机、断线与重启恢复

**在线/离线**：

- 成员连接断开（正常关闭、空闲超时、被接管）：成员记录保留，`online=false`、更新 `last_seen_at`、`revision++`、向房间其他在线会话广播 `EVENT_ROOM_STATE`；回收其全部中继流/路由（TCP 流对房主侧结束，UDP 路由删除）。
- 房主连接断开：该连接持有的每个房间解除绑定：`host_online=false`、`revision++`、向该房间在线成员广播 `EVENT_ROOM_STATE`；房间、服务、邀请哈希、成员记录（保持各自在线状态？——成员仍在线则保持 `online=true`）全部保留；该房间所有活动 TCP 流/UDP 路由回收。
  - 成员在房主离线期间保持连接，界面显示「房主离线」；新的中继请求（TCP 流或 UDP 新 flow）被拒绝/丢弃（`RelayErrHostOffline` / 静默丢弃）。房主重连并 `ROOM_OPEN` 后 `host_online=true`、`revision++`、广播，中继自动恢复可用。
- 优雅停机：服务端停止接受新连接/新流，向全部已认证会话发送 `EVENT_GOING_AWAY`，尽力冲刷后以 `ConnErrGoingAway` 关闭；若配置了 `StateFile` 先落盘。

**持久化（`state_file`，推荐启用）**：

- 持久化内容：全部房间（名称、revision、时间戳、host 在线状态重置为 `false`）、服务、邀请哈希与 `expires_at`、成员记录（含设备公钥，恢复时 `online=false`）、吊销墓碑、`created_at/updated_at`。**不持久化**建房密钥、邀请密钥明文、任何负载数据。
- 启动时加载：所有房间 `host_online=false`，成员 `online=false`；`revision` 从持久值继续递增。使用原子写（临时文件 + rename）避免半写状态；权限 0600。
- 无 `StateFile`（纯内存）重启：全部房间/成员/墓碑丢失。房主重连后按 §5.2 重建房间与服务；成员 `MEMBER_RESUME` 得 `MEMBER_NOT_FOUND`：
  - 客户端若**未被本地标记为被移出**且仍持有未过期/长期邀请码 → 自动回退 `MEMBER_JOIN`（新 `member_id`、同一设备种子）重新加入；
  - 若邀请码已过期/已更换或本地已标记被移出 → 停止重连，提示需要房主提供新邀请码。
- 两种模式都必须满足：**服务端重启后房主重新连接即可恢复其网络与服务**（内存模式依赖房主重连对账，持久模式状态直接恢复）。

**建议状态转换摘要**（房间）：

```text
[不存在] --ROOM_OPEN(host)--> [host_online] --host 断开--> [host_offline] --ROOM_OPEN(host)--> [host_online]
[host_online] --新 host 会话 ROOM_OPEN--> [host_online(接管)]（旧会话失去该房间）
任意 --ROOM_CLOSE(host)--> [已删除，成员连接 ConnErrRoomClosed]
[host_offline] 期间成员保持在线；新加入仍可用有效邀请码（房间存在即可），但无法中继直到房主回来
```

### 5.9 客户端行为规范（client-core 必须满足）

1. **配置与密钥存储**：非敏感档案用 `config.ClientConfig` 模型；建房密钥、邀请密钥、设备种子放入 `ClientSecrets` 模型并交给 DPAPI（Windows）加密保存；非 Windows 仅测试回退。日志/错误信息不得输出密钥、签名或载荷。
2. **指纹固定**：成员网络拨号前必须已有非零 `ServerFingerprint`（来自邀请码）；房主首次连接走 §2.2 的 TOFU 确认流程；指纹不匹配时中止并提示，不得继续发送凭据。
3. **房主流程**：填写服务器地址（`NormalizeServerAddress` 允许省略端口默认 443）+ 建房密钥 → 首次连接确认指纹 → 创建或恢复网络档案（随机 `network_id`、分配唯一 `LoopbackIP`、`RoleHost`）→ `ROOM_OPEN` → 对账服务与邀请码 → 接受/发起中继。生成/更换邀请码：新 `InviteKey`、按 1/3/7 日或长期（`expires_at = server_time + TTL` 或 0）组 `invite.Invite` 并 `invite.Encode`；调用 `INVITE_SET`；把邀请密钥存入 `ClientSecrets.InviteKeys[network_id]`，摘要写入 `NetworkProfile.Invite`；界面可随时重新编码出当前邀请码（含过期检查）。
4. **成员流程**：导入邀请码（`invite.Decode`，容忍空白/换行/大小写）→ 校验前缀/校验和/地址；本地预检过期仅作提示，服务端为权威；生成/复用自己的设备种子（首次导入生成，重导入沿用同一网络档案的种子，除非用户删除网络）；分配唯一 `LoopbackIP`；`ClientTLSConfig(invite.CertFingerprint)` 拨号 → `HELLO → MEMBER_JOIN`（或已有记录时先 `MEMBER_RESUME`）→ 保存 `member_id` 与房间/服务快照 → 在回环地址监听。
5. **回环监听边界**：成员客户端只允许在 `127.77.0.0/16` 的本网络独占地址上监听，端口仅来自快照中服务的 `external_port`，协议与 `protocol` 一致；同一台电脑多个网络各自地址不同，因此允许相同端口并行。**禁止**在 `0.0.0.0`、局域网地址或非映射回环地址上监听。
6. **成员中继输入校验**：仅接受本网络 `LoopbackIP:external_port` 上对应协议服务的本地连接/数据报；打开 TCP 中继流时 `STREAM_HELLO.network_id` 必须等于会话房间、`service_id` 必须是快照中存在的 TCP 服务；不得接受本地请求指定的任意目标。只有房主能声明服务：成员客户端没有添加服务的操作路径，服务端也拒绝成员的任何 `SERVICE_*`/`ROOM_OPEN` 等请求。
7. **房主中继边界**：收到服务端发起的中继流后，`STREAM_HELLO` 的 `network_id` + `service_id` + `protocol` 必须与**本机持有**的房主服务登记匹配；`local_port` 取自本地登记，拨号目标严格为 `127.0.0.1:local_port`。不匹配 → 重置流（`RelayErrProtocolError` / `RelayErrServiceNotFound`）。
8. **断线重连与状态提示**：收到 `EVENT_ROOM_STATE` 更新界面（房主离线提示、成员上下线、服务增删、邀请码更换后的状态）；被踢/吊销/房间关闭停止重连并提示；普通断开按 §2.4 退避重连。房主重连后执行 §5.2 对账；成员优先 `MEMBER_RESUME`，仅按 §4.5/§5.8 规则回退或停止。
9. **TCP 本地转发**：成员侧打开到 `127.77.x.y:external_port` 的本地连接 → 打开一条 QUIC 双向流写 `STREAM_HELLO` → 双向转发、传播半关闭；流被重置/结束时关闭或中止本地连接（见 §6）。房主侧对每个服务端中继流拨号本地目标并双向转发、传播半关闭。
10. **UDP 本地转发**：按 §7 实现 flow_id/msg_id 分配、分片、重组、空闲回收、限额与丢包处理。

---

## 6. TCP 中继（流）

每个被中继的 TCP 连接 = 成员客户端发起的一条 QUIC 双向流 + 服务端向房主连接发起的一条 QUIC 双向流，由服务端成对桥接。

### 6.1 成员 → 服务端：打开请求流

1. 成员在本地回环监听器 `Accept` 到连接后，在该成员的 QUIC 连接上 `OpenStreamSync` 打开一条新的双向流。
2. 流的**第一帧**必须是 `STREAM_HELLO`（类型 `0xC0`，载荷 ≤ 1024 字节）：

   ```json
   {"network_id":"00112233445566778899aabbccddeeff","service_id":"0102030405060708","protocol":"tcp"}
   ```

3. 写完前导帧后即可直接写入本地 TCP 数据（无额外分帧；流是有序可靠字节流）。客户端可并发打开多个流（受 `limits.max_relay_streams_per_conn` 与打开速率限制）。
4. 服务端读取前导帧（`ReadFrame(stream, MaxStreamPreamblePayload)`），校验：

   | 条件 | 处理（重置该成员流，RESET/STOP_SENDING 错误码） |
   |---|---|
   | 会话不是成员 / 未认证 / 角色不符 | `RelayErrForbidden` |
   | 帧非法、前导超限、JSON 错误 | `RelayErrProtocolError` |
   | `protocol != "tcp"` | `RelayErrProtocolError` |
   | `network_id` ≠ 成员会话所在房间 | `RelayErrForbidden` |
   | 房间无此服务，或服务 `protocol != "tcp"` | `RelayErrServiceNotFound` |
   | 房主不在线 / 未绑定该房间 | `RelayErrHostOffline` |
   | 成员并发流数达到 `limits.max_relay_streams_per_conn` | `RelayErrTooManyStreams` |
   | 打开流速率超限 | `RelayErrRateLimited` |

   拒绝方式：服务端不向房主发起任何流，对成员流调用 `CancelWrite(code)`（并可 `CancelRead(code)`）发出 `RESET_STREAM`/`STOP_SENDING`；成员端的流读取/写入返回 `*quic.StreamError`，其 `ErrorCode` 即上表错误码，成员客户端据此中止本地 TCP 连接并可记录原因。

### 6.2 服务端 → 房主：下发流

- 校验通过后，服务端在该房间绑定的房主连接上 `OpenStreamSync` 打开一条新的双向流，写入**同格式**的 `STREAM_HELLO` 前导帧（`network_id`、`service_id`、`protocol:"tcp"`，≤ 1024 字节），随后桥接两条流的原始字节。
- 服务端并发控制：房主连接跨房间活动流总数达到 `limits.max_relay_streams_per_host` 时，对成员流重置 `RelayErrTooManyStreams`（并回收已开的房主流）。
- 房主连接此时若恰好断开/被接管：成员流重置 `RelayErrHostOffline`。
- 房主收到前导帧后：解析并按 §5.9.7 校验本地登记；然后 `net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)), 连接超时)`（建议超时 5 s）。
  - 拨号失败：房主对该流 `CancelWrite(RelayErrLocalConnectFailed)`（`RESET_STREAM`）；服务端把错误码传播给成员流（`CancelWrite(RelayErrLocalConnectFailed)`），成员关闭本地连接。
  - 前导非法/未知服务：房主 `CancelWrite(RelayErrProtocolError)` 或 `RelayErrServiceNotFound`，服务端同样传播。

### 6.3 字节桥接与关闭语义

- 认证后两条流上除首帧前导外不再有任何帧/长度前缀，全部为原始 TCP 字节；建议转发缓冲区 32 KiB。
- **半关闭传播**（推荐实现，保证请求-响应型游戏协议不丢尾部数据）：
  - 每个方向：`io.Copy(dst, src)` 正常结束后，对 `dst` 调用 `Close()`（发送 FIN）；
  - 一侧读到 EOF（对端 FIN）只关闭另一侧的写方向；另一方向继续传输直到其自身 EOF/错误；
  - 两端都结束后释放流与计数。
- **错误传播**：任一侧读/写返回 `*quic.StreamError`（对端重置）时，向另一侧对应流调用 `CancelWrite(该错误码)`（或 `CancelRead`）并结束该方向；若为本地 TCP 错误（如连接被重置），对应客户端对 QUIC 流调用 `CancelWrite(RelayErrLocalConnectFailed 或直接 FIN)` 并关闭另一方向。
- 服务端不解析、不记录、不缓存负载内容；只在内存中复制。
- 释放时机：房间关闭、服务被修改/删除、成员被踢/断开、房主断开/接管、连接关闭时，服务端必须重置或关闭相关流并清理计数，避免泄漏。房主/成员客户端在连接断开时必须关闭其所有本地转发连接（成员的本地 TCP 连接关闭/中止；房主的本地目标连接关闭）。
- 不设置强制单流空闲超时（长连接游戏可长时间空闲）；连接级保活（§2.4）维持在线。服务端可按资源上限拒绝新流。

### 6.4 中继流错误码（`protocol.RelayErrorCode`，转换为 `quic.StreamErrorCode`）

| 值 | 常量 | 含义 |
|---|---|---|
| `0x2001` | `RelayErrProtocolError` | 前导帧非法/超限、协议字段非 tcp、角色或流顺序违规 |
| `0x2002` | `RelayErrServiceNotFound` | 服务不存在或协议不匹配 |
| `0x2003` | `RelayErrHostOffline` | 房主不在线/房间未绑定房主 |
| `0x2004` | `RelayErrForbidden` | 未认证、角色不符或网络不匹配 |
| `0x2005` | `RelayErrTooManyStreams` | 并发 TCP 中继流达到上限 |
| `0x2006` | `RelayErrRateLimited` | 新建中继流速率超限 |
| `0x2007` | `RelayErrLocalConnectFailed` | 房主连接本机目标失败（房主 → 服务端 → 成员传播） |
| `0x2008` | `RelayErrRoomClosed` | 房间已关闭 |

---

## 7. UDP 中继（QUIC DATAGRAM）

UDP 无连接：成员本地每个 `(service_id, 本地游戏源地址)` 对应一个成员侧 flow；服务端为每个成员 flow 在房主连接上分配唯一 `route_id`（写入数据报头 `flow_id` 字段，逐跳重写）；房主侧按 `(network_id, service_id, route_id)` 维护一个到 `127.0.0.1:local_port` 的 UDP 套接字。服务端**不重组**，只逐数据报校验、改写 `flow_id` 并转发；**房主与成员客户端**负责分片与重组。

### 7.1 数据报头（40 字节，网络字节序）

```text
偏移  大小  字段        说明
0     1     version     = 0x01
1     1     kind        = 0x01（UDP 分片）
2     1     flags       保留，必须为 0
3     1     reserved    保留，必须为 0
4     4     flow_id     uint32 非零；逐跳语义见下
8     4     msg_id      uint32；同一 flow 内每发送一条新 UDP 消息递增（回绕自然处理）
12    2     frag_index  uint16；0 起
14    2     frag_count  uint16；≥1，且 frag_index < frag_count
16    8     service_id  原始 8 字节
24    16    network_id  原始 16 字节
40    N     chunk       分片数据；N ≤ max_datagram_size - 40（默认 ≤ 1160）
```

- `flow_id` 逐跳语义：
  - **成员 → 服务端**：成员为每个本地流分配在该成员连接内唯一的非零 `flow_id`（随机或带随机起点的计数器；同一 flow 生命周期内保持不变）；
  - **服务端 → 房主**：服务端把 `flow_id` 改写为自己分配、在该房主连接内唯一的非零 `route_id`；
  - **房主 → 服务端**：原样回显 `route_id`（房主不感知成员 flow_id）；
  - **服务端 → 成员**：按 `route_id` 查表并把 `flow_id` 改回成员原始值。
- `msg_id`：发送端对同一 flow 上每条新 UDP 消息使用新的 `msg_id`（推荐从 0 或随机值起，每条消息 +1，`uint32` 回绕）。不同消息的分片即使丢失/乱序/交错也不会混淆；重组键为 `(network_id, service_id, flow_id, msg_id)`。
- 单条 UDP 载荷上限 65507 字节（`protocol.MaxUDPPayloadSize`）；默认 `max_datagram_size=1200` 时每条消息最多 57 个分片。零长度载荷合法：单分片、`frag_count=1`、仅 40 字节头、无分片数据。
- 每个 QUIC DATAGRAM 承载一个完整中继数据报（头 + 一个分片），应用层载荷总长 ≤ 服务端通告的 `limits.max_datagram_size`（≤ 1200，硬上限）。

Go 辅助（`pkg/protocol`）：`DatagramHeader`、`EncodeDatagram`、`DecodeDatagram`、`FragmentUDP(h, payload, maxDatagramSize)`、`Reassembler`（`NewReassembler`、`Add(pkt, now)`）。

### 7.2 成员客户端发送（本地 → 中继）

1. 本地 UDP 套接字只绑定 `127.77.x.y:external_port`（网络独占地址）。收到来自本地游戏源地址 `src` 的数据报 `payload`（≤ 65507；超长不可能由 UDP 产生）：
2. 以 `(service_id, src)` 查找本地 flow；不存在则新建 `flow_id`（非零、在本连接活动 flow 中唯一）与消息计数 `msg_id`（限制：活动 flow 数 < `limits.max_udp_flows_per_conn`，超限丢弃新流数据报）。
3. 取 `maxDatagramSize = min(limits.max_datagram_size, protocol.MaxRelayDatagramSize)`；调用 `FragmentUDP(DatagramHeader{FlowID: flowID, MsgID: nextMsgID(flow), ServiceID: serviceID, NetworkID: 会话 networkID}, payload, maxDatagramSize)`；对每个分片 `conn.SendDatagram(pkt)`。每条新消息 `msg_id` 递增一次（不是每分片）。
4. QUIC 数据报不重传：发送失败/过大（`DatagramTooLargeError`）则丢弃该消息（UDP 语义），不得阻塞控制流。
5. flow 空闲超过 `limits.udp_flow_idle_seconds`（双向均无流量）后本地回收（释放 flow_id，可延迟到再次使用时惰性清理；不得早于服务端超时提前丢弃仍可能有回复的 flow；建议客户端空闲超时 ≥ 服务端值）。

### 7.3 服务端处理

每个已认证连接有独立接收循环 `conn.ReceiveDatagram(ctx)`：

- **来自成员连接**：`DecodeDatagram` 校验（版本/kind/flags/reserved/flow_id/分片计数/非零 ID/总长）；非法 → 静默丢弃。校验会话是成员且 `pkt.NetworkID == 会话房间`、`pkt.ServiceID` 在该房间存在且 `protocol=="udp"`；否则丢弃。
  - 以 `(成员连接, flow_id, service_id)` 查成员侧路由：
    - 不存在：房主不在线/未绑定 → 丢弃；成员活动 flow 数 ≥ `limits.max_udp_flows_per_conn` 或房主连接活动路由数 ≥ `limits.max_udp_routes_per_host` → 丢弃；否则分配新的非零 `route_id`（房主连接内活动路由唯一）并建立映射 `route_id → {成员会话, 原始 flow_id, service_id, network_id, 最后活动时间}`。
    - 命中限速（单连接/单房间数据报速率）→ 丢弃。
  - 更新最后活动时间；复制头部并把 `flow_id` 改为 `route_id`（其余字段不变，`msg_id`/分片序号保持），通过房主连接 `SendDatagram`；失败则丢弃。
- **来自房主连接**：`DecodeDatagram` 校验；会话须为已认证房主；`route_id = pkt.FlowID` 在该房主连接路由表中存在，且 `route.ServiceID == pkt.ServiceID`、`route.NetworkID == pkt.NetworkID`；否则丢弃。受单连接/单房间数据报限速。更新最后活动时间；把 `flow_id` 改回 `route.原始成员flow_id`，向对应成员连接 `SendDatagram`；失败则丢弃。
- **空闲回收**：路由自最后活动时间起超过 `limits.udp_flow_idle_seconds` 无任何方向流量即删除（建议周期清扫 + 访问时惰性检查）。路由回收后房主/成员发来的旧 `flow_id`/`route_id` 数据报被丢弃；成员后续数据报将以同一或新 `flow_id` 新建路由（房主本地若仍保留旧 flow 套接字会按同一 route_id 复用；若房主已回收则以新 route 建立新套接字）。
- 服务端不重写分片内容、不缓存重组状态、不记录负载；仅 40 字节头校验 + `flow_id` 改写。数据报处理不得阻塞控制流；资源上限与限速参数见 §11。
- 房间关闭、服务修改/删除、成员被踢/断开、房主断开/接管时，相关路由立即回收（已排队的数据报丢弃）。

### 7.4 房主客户端转发（中继 → 本地）

1. 为房主连接启动数据报接收循环。收到数据报：`DecodeDatagram`；`network_id` 必须是本机托管的房间，`service_id` 必须是本地登记中该房间的 UDP 服务；`flow_id` 为不透明 `route_id`；超限/非法丢弃。
2. 用 `protocol.Reassembler`（建议 `MaxInFlight=64`、`Timeout=5s`）按 `(network_id, service_id, route_id, msg_id)` 重组；不完整分片超时或超限淘汰则丢该消息。
3. 完整消息：以 `(network_id, service_id, route_id)` 查本地 UDP flow；不存在则创建 `net.DialUDP("udp4", nil, 127.0.0.1:local_port)`（目标严格 `127.0.0.1`，端口取自本地登记；活动 flow 数 ≤ `limits.max_udp_routes_per_host`，超限丢弃并回收最旧空闲 flow 或拒绝新 flow），并启动该套接字的读取协程。
4. 把完整 UDP 载荷作为**单个数据报**写入该套接字（`Write`）；写失败忽略（UDP）。
5. 读取协程收到来自 `127.0.0.1:local_port` 的回复（≤ 65507）：对每个回复分配该 flow 的下一 `msg_id`，`FragmentUDP(DatagramHeader{FlowID: route_id, MsgID: msgID, ServiceID, NetworkID}, reply, maxDatagramSize)`，逐个 `SendDatagram` 发回服务端；读错误退出并回收 flow。
6. flow 空闲超过 `limits.udp_flow_idle_seconds`（双向无流量）关闭套接字并删除；之后旧 route 的新数据报到达时按新 flow 重新建立套接字。

### 7.5 成员客户端接收（中继 → 本地）

1. 成员连接数据报接收循环：`DecodeDatagram`；`network_id` 须为会话房间；`(service_id, flow_id)` 须对应本地活动 flow（否则丢弃，例如已回收/过期）；`flow_id` 已是自己的原始值（服务端已改写）。
2. `Reassembler` 按 `(network_id, service_id, flow_id, msg_id)` 重组；完整消息通过本地监听套接字 `WriteToUDPAddrPort(payload, flow.localSource)` 发回发起该 flow 的本地游戏源地址（源地址显示为 `127.77.x.y:external_port`）。重组超时/丢失分片则丢该消息；flow 空闲超时回收。

### 7.6 限制与丢包特性

- QUIC DATAGRAM 不可靠、不重传，且发送时若路径 MTU 不足可能被丢弃（`SendDatagram` 返回错误）；分片越多丢失概率越高。载荷 ≤ `max_datagram_size - 40`（默认 1160 字节）时无需分片。
- 超限（数据报非法/超长、flow 达上限、限速、房主离线）一律**静默丢弃**（UDP 无错误信令；成员客户端可用房主在线状态在界面提示）。
- `udp_flow_idle_seconds` 到期即回收路由与客户端 flow；新的本地数据报会自动建立新 flow（新的随机/递增 `flow_id`，动作上等同 UDP NAT 映射超时）。
- 服务端不解密/检查应用负载之外的内容，不保证顺序、不保证送达、不重传。

---

## 8. 错误码总表

### 8.1 控制响应 `APIError.code`

| 代码 | 含义 / 典型触发 |
|---|---|
| `BAD_REQUEST` | 载荷校验失败（缺字段、零 ID、非法名称/端口/协议、JSON 类型错误等） |
| `UNSUPPORTED_VERSION` | `HELLO` 协议版本不受支持 |
| `UNAUTHORIZED` | `HOST_AUTH`/`MEMBER_RESUME` 签名验证失败 |
| `FORBIDDEN` | 角色或房间不匹配（成员越权、跨网络 `ROOM_GET`、前导/请求越界） |
| `NOT_AUTHENTICATED` | 尚未认证却发送需认证的请求 |
| `ALREADY_AUTHENTICATED` | 已认证连接再次发送认证请求 |
| `RATE_LIMITED` | 触发限速；可附 `retry_after_ms` |
| `SERVER_BUSY` | 服务端全局连接/资源耗尽，稍后重试 |
| `INVITE_INVALID` | 邀请密钥与当前登记哈希不匹配（未配置、错误、已更换） |
| `INVITE_EXPIRED` | 邀请码已过期（仅阻止新加入） |
| `INVITE_EXPIRY_INVALID` | `INVITE_SET.expires_at` 非 0 且不晚于服务端当前时间 |
| `ROOM_NOT_FOUND` | 房间不存在、已关闭，或房主会话未在本连接打开该房间 |
| `ROOM_LIMIT` | 达到服务端房间总数上限 |
| `SERVICE_NOT_FOUND` | 服务不存在 |
| `SERVICE_LIMIT` | 达到房间服务数量上限 |
| `PORT_CONFLICT` | 同协议 `external_port` 已被房间内其他服务占用 |
| `MEMBER_NOT_FOUND` | 成员不存在（含已吊销、或服务端无状态重启后未知） |
| `MEMBER_LIMIT` | 达到房间成员数量上限 |
| `DEVICE_REVOKED` | 设备已被踢出：拒绝恢复与用旧邀请码重新加入，直到房主更换邀请码 |
| `UNSUPPORTED_MESSAGE` | 未知请求类型 |
| `INTERNAL` | 服务端内部错误（不得在 message 中泄露敏感细节） |

Go 常量：`protocol.CodeBadRequest` … `protocol.CodeInternal`（见 `pkg/protocol/errors.go`）。

### 8.2 连接级应用错误码（`CONNECTION_CLOSE`，`quic.ApplicationErrorCode`）

| 值 | 常量 | 含义 |
|---|---|---|
| `0x1001` | `ConnErrProtocolError` | 帧格式非法/超限、首帧非 HELLO、重复 HELLO、单向流/多余流、消息顺序或角色严重违规 |
| `0x1002` | `ConnErrAuthFailed` | 认证失败或认证超时（随失败响应后关闭） |
| `0x1004` | `ConnErrKicked` | 当前成员被房主踢出（权威信号） |
| `0x1005` | `ConnErrGoingAway` | 服务端优雅停机，或在线成员/房主会话被新连接接管替换 |
| `0x1006` | `ConnErrRoomClosed` | 成员所在房间被房主关闭 |
| `0x1007` | `ConnErrServerBusy` | 全局/单 IP 连接数已满，拒绝服务 |
| `0x1008` | `ConnErrRateLimited` | 触发限流被服务端断开（持续滥用） |

`reason` 字段仅短 ASCII 说明，不得包含密钥/载荷。客户端收到未列出的应用错误码按普通断开处理（可重连）。

### 8.3 中继流错误码

见 §6.4 表（`0x2001–0x2008`）。

---

## 9. 安全要求与边界

### 9.1 信任模型与加密边界（文档必须如实表述）

- 每个客户端到服务端的一段 QUIC 连接由 TLS 1.3 加密并完整性保护；客户端固定服务端证书指纹，因此能抵御针对该固定指纹的被动窃听与主动中间人。
- **服务端是中继终点**：它终止 QUIC/TLS，在内存中把字节/数据报从一条连接转发到另一条连接，因此**能接触明文负载**。本协议不提供端到端加密；服务端必须作为受信任组件加固（最小权限、非 root、只读根文件系统、不记录负载/密钥）。
- 服务端不得在日志、错误信息、指标标签中记录：建房密钥、邀请密钥、签名、设备种子、中继负载内容、完整数据报；允许记录：时间、连接数、房间/服务计数、错误码、host_key_id、网络/成员 ID 的截断形式。
- 邀请码是**持有即凭证**：泄露给谁，谁就能在有效期内以其设备身份加入该网络；过期只阻止新加入，不能撤销已加入设备；撤销必须踢人（吊销设备）并在必要时更换邀请码。文档与界面须明确提示。
- 建房密钥一旦泄露，攻击者可完全控制服务端上的房主能力；服务端只保存派生公钥，init 明文只输出一次，房主应妥善离线保管。

### 9.2 服务端强制检查清单（server-core / qa 对照）

1. 未认证连接：不分配任何房间中继资源；只处理 `HELLO`/认证/`PING`；超过 `AuthTimeout` 关闭。
2. 房主请求：必须已完成 `HOST_AUTH` 且会话角色为 `host`，并且目标房间已在本连接 `ROOM_OPEN`；否则 `FORBIDDEN` / `NOT_AUTHENTICATED` / `ROOM_NOT_FOUND`。成员发送任何房主请求一律 `FORBIDDEN`。
3. 成员请求：`ROOM_GET` 仅限本会话房间；中继流/数据报仅限本会话房间；`network_id` 不匹配一律拒绝。
4. 邀请校验：哈希常量时间比较；先比哈希再判断有效期；踢人写入墓碑并拒绝恢复与旧邀请码重入；更换邀请码清墓碑；绝不保存邀请密钥明文。
5. TCP 中继：只按 `room_id + service_id` 路由到该房间的房主连接；每条客户端流对应一条房主流；成员并发/房主总并发/打开速率/房间字节速率受限；服务变化、踢人、断开、关闭房间时回收。
6. UDP 中继：逐数据报校验会话房间、服务存在且为 UDP、头部合法与长度上限；`route_id` 为服务端分配、与成员原始 `flow_id` 隔离（不同成员使用相同 `flow_id` 不串流）；限速与 flow/route 上限；空闲回收；房主离线/服务删除/成员断开时回收。
7. 资源上限：全局连接 `max_connections`、每 IP 连接与握手速率、每 IP 认证失败次数、每连接控制请求速率、房间数、每房间服务/成员数、每连接/房主流与 UDP 流/路由数、控制帧/前导/数据报长度、房间字节速率——全部按配置与协议硬上限取较小值执行。
8. 恶意输入：超长帧长度、非法十六进制、零 ID、未知类型、超大分片计数、错 JSON 类型、畸形前导/数据报、重复认证、并发流洪泛均不得 panic、不得阻塞其他连接/房间、不得越权分配资源；服务端每个连接应有 recover 边界与写截止时间，避免慢客户端拖垮全局。
9. 全局单写者：每连接控制流写入通过互斥（`FrameWriter`）串行化，防止帧交错。
10. 服务端代码不得读取/转发任何玩家游戏内容到日志或磁盘；`state_file` 只含 §5.8 所列元数据。

### 9.3 客户端强制检查清单（client-core / qa 对照）

1. 只监听 `127.77.0.0/16` 内属于本网络档案的地址与 `external_port`；不得绑定 `0.0.0.0`/`::`/其他回环地址/非映射地址。
2. 同一电脑多网络：每个网络独立 `LoopbackIP`、独立 QUIC 连接、独立服务表；一个网络的本地连接/数据报绝不发往另一网络的服务或连接；相同端口可并行监听在不同回环 IP 上。
3. 房主拨号目标只能是 `127.0.0.1` + 本地登记服务的 `local_port`；绝不拨号服务端/远端在流前导中给出的任何地址/端口（前导中根本没有端口字段）。
4. 成员只接受本地到达的回环连接；发往服务端的 `STREAM_HELLO`/数据报只带 `service_id`，不带任意目标主机/端口。
5. 指纹：成员必须用邀请码内指纹固定；房主首次 TOFU 必须用户确认后才发送建房密钥并持久化指纹；之后指纹不符必须失败。
6. 敏感字段：建房密钥、邀请密钥、设备种子只进 DPAPI 加密存储/内存；不写入普通配置、日志、崩溃提示；日志只显示脱敏信息（如成员名、服务名、错误码）。
7. 被踢/吊销/房间关闭：停止重连；不自动用旧邀请码重新加入；提示用户。
8. 断线时不遗留监听/转发资源或 goroutine 泄漏；退出时关闭全部本地套接字与 QUIC 连接。

### 9.4 已知限制（须在安全文档中如实披露）

- 服务端可见明文中继内容（见 §9.1）；不是 VPN/端到端加密工具，定位是受信任中继。
- 建房密钥为单因素高熵共享密钥（无 2FA/多房主）；每台服务端一个房主主体。
- 邀请码过期不撤销既有成员；踢人依赖服务端内存墓碑（`StateFile` 关闭时重启丢失）且必须靠更换邀请码阻断旧邀请码泄露。
- 服务端看到客户端 IP 与流量元数据；按 IP 限速对 NAT 后多用户共享 IP 可能误伤，可调高配置。
- UDP 大包分片在 QUIC DATAGRAM 下不可靠；极端情况下高丢包链路会丢大包。
- 同机多网络依赖 `127.77.0.0/16` 回环网段；非 Windows 测试回退的文件密钥存储不提供 DPAPI 保护。
- 房主会话接管策略意味着同一建房密钥的第二个房主客户端会顶掉第一个。

---

## 10. 邀请码、密钥与指纹格式

### 10.1 建房密钥（host key）与房主认证密钥对

- 生成：`protocol.GenerateHostKey()` → 32 字节 `crypto/rand` → 文本 `glhost_` + z-base-32（小写，52 字符，总长 59）。示例（合成）：`glhost_` 后接 52 位 z-base-32。
- 解析：`protocol.ParseHostKey(s)` 大小写不敏感，忽略空白与 `-` 分组，拒绝全零密钥与错误长度。
- 派生（确定性）：

```text
seed        = SHA-256( ASCII("gamelink/v1/host-key-derive") || raw32 )
host_priv   = Ed25519_NewKeyFromSeed(seed)
host_pub    = Ed25519_Public(host_priv)
host_key_id = hex( SHA-256( ASCII("gamelink/v1/host-key-id") || host_pub )[0:8] )   // 16 位 hex
```

- 服务端 `init`：生成建房密钥 → 派生公钥 → 仅保存 `host_public_key`；明文只在 stdout 输出一次（可加 `--show-host-key` 之类显式选项，由 server-core 设计命令行并在 README 记录），不得写入配置/日志/状态文件。用户把 `glhost_...` 填入房主客户端设置。
- 房主认证签名输入：`ASCII("gamelink/v1/host-auth\n") || nonce[32]`；Ed25519 签名 64 字节。
- 房主客户端可先用 `ParseHostKey` 校验格式再连接；建房密钥错误时服务端只回 `UNAUTHORIZED`。

### 10.2 设备身份

- `protocol.GenerateDeviceSeed()` → 32 字节种子（敏感）；`seed.PublicKey()` 为 32 字节 Ed25519 公钥；`seed.PrivateKey()` 为 64 字节私钥。
- 恢复签名输入：`ASCII("gamelink/v1/member-resume\n") || nonce[32] || network_id[16] || member_id[16]`。

### 10.3 邀请密钥与哈希

- `protocol.NewInviteKey()` → 32 字节（256 bit）随机邀请密钥。
- 发给服务端登记/比对的值：`key.Hash() = SHA-256( ASCII("gamelink/v1/invite-key") || key32 )`（`InviteKeyHash`，64 位 hex）。
- 服务端保存哈希；成员 `MEMBER_JOIN` 发送明文 `invite_key`（在 TLS 内），服务端计算 `Hash()` 后常量时间比较。

### 10.4 邀请码文本格式

规范形式（`invite.Encode`）：

```text
GLI1-XXXXX-XXXXX-...-XXXXX
```

- 前缀 `GLI1`（版本 1）；`-` 后为 z-base-32 编码（字母表 `ybndrfg8ejkmcpqxot1uwisza345h769`，小写输出，每 5 bit 一组，末组右侧补 0），按每 5 个字符用 `-` 分组，最后一组可不足 5 字符。总长为长字符串（示例 228 字符）。
- 解码（`invite.Decode`）：大小写不敏感；忽略所有 Unicode 空白（空格、换行、制表符等）与 `-`；要求前缀为 `GLI1`（`GLI2...` → `ErrUnsupportedVersion`）；z-base-32 必须规范（拒绝非零填充位/多余字符）；校验和不符 → `ErrChecksum`。

**二进制载荷（编码前，网络字节序）**：

```text
偏移   大小        字段
0      1           version = 0x01
1      1           addr_len（1..255）
2      addr_len    server_address：ASCII "host:port"（域名 / IPv4 / 方括号 IPv6）
2+addr 32          cert_fingerprint = SHA-256(服务端证书 DER)
...    16          network_id
...    32          invite_key
...    8           expires_at = uint64 Unix 秒（0 = 长期有效）
末尾   5           checksum = SHA-256( ASCII("gamelink/v1/invite-checksum") || 之前全部字节 ) 的前 5 字节
```

- 地址校验：`protocol.ValidateServerAddress`——必须是 `host:port`，端口为 1..65535 数字，主机为 ASCII（域名/IPv4/方括号内纯 IPv6，不允许空白、控制字符、路径、scheme、zone）；总长 ≤ 255 字节。`protocol.NormalizeServerAddress(raw, 0)` 可把用户输入的裸主机名/IP 规范化为 `host:port`（默认端口 443，IPv6 自动加括号）。
- 有效期预设：`invite.TTL1Day`（24h）、`TTL3Days`、`TTL7Days`、`TTLNever`（0）；`invite.ExpiryFromTTL(now, ttl)`；`inv.IsExpired(now)` 为 `ExpiresAt != 0 && now.Unix() >= ExpiresAt`。
- 邀请码内 `expires_at` 与 `INVITE_SET.expires_at` 必须一致（由房主客户端生成时使用同一值）。

**已知答案向量（合成测试数据，仅用于核对实现；对应 `pkg/invite/invite_test.go`）**：

```text
ServerAddress   = "relay.example.com:443"
CertFingerprint = 0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20
NetworkID       = a0a1a2a3a4a5a6a7a8a9aaabacadaeaf
InviteKey       = 404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f
ExpiresAt       = 1800000000

GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1ydb4-agc44-c
```

### 10.5 证书指纹

`Fingerprint = SHA-256(叶子证书 DER)`；`protocol.FingerprintFromCertDER(der)`。服务端证书 PEM 由 `transport.GenerateSelfSignedCert` 生成（Ed25519、自签名、有效 10 年），`transport.LoadServerCertificate(certPEM, keyPEM)` 加载并返回同一指纹。

---

## 11. 配置模型与默认值

共享 Go 模型：`pkg/config`（`ServerConfig`、`RateLimits`、`ClientConfig`、`HostProfile`、`NetworkProfile`、`ServiceProfile`、`InviteProfile`、`ClientSecrets`、`LoadServer`、`LoadClient`）。各 owner 可**追加**可选字段，不得更改既有字段语义/JSON 名。

### 11.1 服务端配置 `ServerConfig`（JSON，示例）

```json
{
  "version": 1,
  "listen": "0.0.0.0:443",
  "server_name": "Game Link Relay",
  "cert_file": "certs/server.crt.pem",
  "key_file": "certs/server.key.pem",
  "host_public_key": "<64 位 hex，由建房密钥派生>",
  "state_file": "data/state.json",
  "max_connections": 256,
  "limits": {
    "max_rooms": 16, "max_services_per_room": 32, "max_members_per_room": 32,
    "max_relay_streams_per_conn": 128, "max_relay_streams_per_host": 1024,
    "max_udp_flows_per_conn": 64, "max_udp_routes_per_host": 2048,
    "max_control_payload": 65536, "max_datagram_size": 1200, "udp_flow_idle_seconds": 60
  },
  "rate_limits": {
    "max_connections_per_ip": 32,
    "connection_attempts_per_second_per_ip": 20,
    "auth_failures_per_minute_per_ip": 10,
    "join_attempts_per_minute_per_ip": 20,
    "control_requests_per_second_per_conn": 50,
    "relay_opens_per_second_per_conn": 50,
    "datagrams_per_second_per_conn": 1000,
    "datagrams_per_second_per_room": 5000,
    "relay_bytes_per_second_per_room": 33554432
  },
  "log_level": "info"
}
```

- 字段缺省/零值由 `ServerConfig.ApplyDefaults()` 补默认值；`Validate()` 严格校验（含证书/密钥路径非空、`host_public_key` 非零、`.pem` 文件实际存在与格式由服务端启动时加载校验）。未知字段忽略。相对路径相对于服务端进程工作目录。
- `listen` 可为 `:443`、`0.0.0.0:443`、`[::]:443` 等；仅 UDP/QUIC。
- `max_connections` 默认 256，范围 1..10000；超出以 `ConnErrServerBusy` 拒绝新连接。
- `state_file` 为空 = 纯内存模式；生产推荐设置并确保进程对所在目录可写、文件权限 0600。
- `init` 生成的文件（证书、私钥、配置、状态）不得提交仓库（`.gitignore` 已覆盖 `certs/`、`data/`、`*.pem`、`*.key`、`*.local.json`、`/server.json` 等）。

### 11.2 `Limits` 默认值与硬上限

| 字段 | 默认 | 允许范围（硬上限） | 说明 |
|---|---|---|---|
| `max_rooms` | 16 | 1..64 | 服务端房间总数（含房主离线房间） |
| `max_services_per_room` | 32 | 1..128 | 每房间服务数 |
| `max_members_per_room` | 32 | 1..256 | 每房间成员记录（含离线；吊销墓碑另计） |
| `max_relay_streams_per_conn` | 128 | 1..1024 | 每成员连接并发 TCP 中继流（控制流不计） |
| `max_relay_streams_per_host` | 1024 | 1..4096 | 每房主连接跨房间并发 TCP 中继流 |
| `max_udp_flows_per_conn` | 64 | 1..1024 | 每成员连接并发 UDP flow |
| `max_udp_routes_per_host` | 2048 | 1..8192 | 每房主连接跨房间并发 UDP 路由 |
| `max_control_payload` | 65536 | 1024..65536 | 认证后控制帧载荷上限（硬上限 65536） |
| `max_datagram_size` | 1200 | 576..1200 | 中继数据报总长（含 40 字节头） |
| `udp_flow_idle_seconds` | 60 | 5..600 | UDP 路由/flow 空闲回收秒数 |

`Limits.Normalize()` 将 0 填为默认并校验范围（负值/越界报错，不静默截断）；`Limits.Validate()` 严格校验（不把 0 当默认）。

### 11.3 `RateLimits` 默认值

| 字段 | 默认 | 说明 |
|---|---|---|
| `max_connections_per_ip` | 32 | 单源 IP 并发 QUIC 连接 |
| `connection_attempts_per_second_per_ip` | 20 | 单 IP 每秒新连接/握手接受速率 |
| `auth_failures_per_minute_per_ip` | 10 | 单 IP 每分钟认证失败次数（超出后限流/拒绝） |
| `join_attempts_per_minute_per_ip` | 20 | 单 IP 每分钟 `MEMBER_JOIN`/`MEMBER_RESUME` 尝试 |
| `control_requests_per_second_per_conn` | 50 | 单连接控制请求速率（超出 → `RATE_LIMITED`，附 `retry_after_ms`；持续滥用可 `ConnErrRateLimited`） |
| `relay_opens_per_second_per_conn` | 50 | 单连接每秒新建 TCP 中继流（超出 → `RelayErrRateLimited`） |
| `datagrams_per_second_per_conn` | 1000 | 单连接每秒中继数据报（超出丢弃） |
| `datagrams_per_second_per_room` | 5000 | 单房间每秒中继数据报（超出丢弃） |
| `relay_bytes_per_second_per_room` | 33554432（32 MiB/s） | 单房间每秒中继字节数（TCP+UDP 合计；超出时服务端对 TCP 施加背压、对 UDP 丢弃） |

实现细节（令牌桶/窗口大小、突发量）由 server-core 决定，但有效速率不得超过配置值；`RateLimits.Normalize/Validate` 要求全部字段为正。测试/运维可通过配置调高限速以免误伤。

### 11.4 客户端配置 `ClientConfig` 与 `ClientSecrets`

非敏感 `ClientConfig`（JSON；示例见 `pkg/config/client.go`）：

```json
{
  "version": 1,
  "hosts": [
    {"server_address":"relay.example.com:443","server_fingerprint":"<64 hex>","server_name":"樱花中继","created_at":1800000000}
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
      "services": [
        {"service_id":"0102030405060708","name":"Minecraft","protocol":"tcp","local_port":25565,"external_port":25565}
      ],
      "invite": {"expires_at": 1800259200, "updated_at": 1800000000},
      "member_id": "00000000000000000000000000000000",
      "created_at": 1800000000
    }
  ]
}
```

- `hosts`：房主视角服务器条目；`server_fingerprint` 全零 = 尚未首次连接确认（TOFU 待确认；拨号前必须由用户确认并写入）。
- `networks[].role`：`"host"` 或 `"member"`。
  - 房主网络：必须有对应 `hosts` 条目；携带 `services`、`invite`（当前邀请码有效期摘要）；`member_id` 全零、无 `device_name`。
  - 成员网络：无 `services`、无 `invite`；`member_id` 零值表示尚未加入成功（或已因 `DEVICE_REVOKED` 标记失效，客户端可自行扩展状态字段）；`device_name` 为展示名。
  - 所有网络：`loopback_ip` 必须是 `127.77.0.0/16` 内的唯一 IPv4 地址；`network_id` 唯一；`(protocol, external_port)` 在单网络内唯一；`server_fingerprint` 成员网络必须非零（来自邀请码）。
- `ClientSecrets`（敏感；**仅**序列化后交给 DPAPI 加密保存/测试回退存储，绝不写入 `ClientConfig` 文件）：

```json
{
  "host_keys": {"relay.example.com:443": "glhost_<...>"},
  "invite_keys": {"00112233445566778899aabbccddeeff": "<64 hex 邀请密钥>"},
  "device_seeds": {"2122232425262728292a2b2c2d2e2f30": "<64 hex 设备种子>"}
}
```

  映射键：`host_keys` 用 `ServerAddress`；`invite_keys`/`device_seeds` 用 `NetworkID.String()`。测试回退的文件存储必须有 0600 权限且仅用于非 Windows 自动化测试；GUI/生产 Windows 必须走 DPAPI。

---

## 12. 仓库结构、模块与构建测试命令

### 12.1 模块与工具链

- Go module：`github.com/game-link/game-link`（仓库根 `go.mod`）。
- Go 工具链：**go1.27.5**（`go.mod` 的 `go 1.27.5`；本地固定安装到被忽略的 `.tools/go`）。
- 固定依赖：`github.com/quic-go/quic-go v0.67.0`（及 `golang.org/x/{crypto,net,sys}` 间接依赖，见 `go.sum`）。不要升级 quic-go 版本，除非全队协调并重跑传输实测。
- 共享包零第三方依赖（`pkg/zbase32`、`pkg/protocol`、`pkg/invite`、`pkg/config`）；`pkg/transport` 依赖 quic-go。
- `desktop/`（若 gui-dev 采用独立 Go module）不属于根模块，根模块的 `go test ./...` 不覆盖它；它通过 `replace github.com/game-link/game-link => ../` 引用根模块的 `client` 包。CI 需分别构建根模块与 `desktop/`。

### 12.2 目录与职责边界

```text
.
├── go.mod / go.sum              # 根模块（architect 维护；依赖升级需协调）
├── .gitignore / .gitattributes  # 忽略工具链/缓存/产物/真实密钥/日志（docs-dev 可完善）
├── docs/protocol.md             # 本文件（architect 维护）
├── docs/…                       # 其余中文文档（docs-dev 维护）
├── pkg/
│   ├── zbase32/                 # z-base-32 编码（共享，architect）
│   ├── protocol/                # 帧、消息、ID、错误码、密钥/签名、限额、数据报、重组器（共享，architect）
│   ├── invite/                  # 邀请码编解码/校验/有效期（共享，architect）
│   ├── config/                  # 服务端/客户端/限速配置模型（共享，architect）
│   └── transport/               # 证书、固定指纹 TLS、TOFU、QUIC 参数（共享，architect）
├── server/                      # 服务端实现包（server-dev）
├── cmd/gamelink-server/         # 服务端可执行入口（server-dev）
├── client/                      # 客户端核心实现包（client-dev）
├── cmd/gamelink-client/         # 客户端核心 CLI/测试入口（client-dev）
├── desktop/                     # Windows 图形客户端（gui-dev，独立 module 可选）
├── deploy/                      # Dockerfile / compose / systemd 等（server-dev 产出，docs-dev 文档化）
├── tests/                       # 端到端/安全测试（qa 可在此添加；不改实现）
├── scripts/
│   ├── bootstrap-go.ps1         # 下载并校验 go1.27.5 到 .tools/go（SHA-256 固定）
│   ├── go.ps1                   # 用 .tools/go + 隔离缓存执行 go 命令
│   └── check.ps1                # gofmt + go vet + go test + go build
├── .tools/                      # 本地工具链/缓存/临时目录（被忽略，不提交）
├── README.md                    # 中文总览（docs-dev 维护；基础阶段为占位）
└── SECURITY.md / LICENSE / .github/workflows/（docs-dev 在发布阶段补齐）
```

边界约定：只修改自己负责的目录；共享包需要新增导出能力时先与 architect 协调（由 architect 或获准的 owner 追加，保持向后兼容）。`server/`、`client/`、`cmd/*` 当前是仅可编译的 stub，由对应 owner 替换。

### 12.3 可复现构建与测试命令（Windows / PowerShell）

首次（或 `.tools` 被清理后）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
```

- 从 `https://go.dev/dl/go1.27.5.windows-amd64.zip` 下载，校验官方 SHA-256
  `d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847`，解压到 `.tools/go`；重复执行幂等（`-Force` 强制重装）。
- 工具链、模块缓存、构建缓存、临时目录全部位于 `.tools/`（`GOPATH=.tools/gopath`、`GOCACHE=.tools/gocache`、`GOTMPDIR=.tools/tmp`、`GOTOOLCHAIN=local`、`GOTELEMETRY=off`），
  不写入用户目录、不提交仓库。`scripts/go.ps1` 默认 `GOSUMDB=sum.golang.google.cn`（官方校验和数据库镜像；`sum.golang.org` 在部分网络不可达），可用环境变量覆盖。

日常命令（等价于在配置好 Go 1.27.5 的环境中直接运行同名 `go` 命令）：

```powershell
pwsh -NoProfile -File scripts/go.ps1 version          # go version go1.27.5 windows/amd64
pwsh -NoProfile -File scripts/go.ps1 test ./...       # 全部单元/集成测试
pwsh -NoProfile -File scripts/go.ps1 vet ./...        # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./...      # 构建全部包与 stub 可执行文件
pwsh -NoProfile -File scripts/go.ps1 build ./cmd/gamelink-server   # （实现后）构建服务端
pwsh -NoProfile -File scripts/go.ps1 build ./cmd/gamelink-client   # （实现后）构建客户端 CLI
pwsh -NoProfile -File scripts/go.ps1 list ./pkg/...
pwsh -NoProfile -File scripts/check.ps1               # gofmt -l + vet + test + build 一键质量门
```

Linux/macOS（或 CI）：安装 Go 1.27.5 后直接 `go test ./...`、`go vet ./...`、`go build ./...`；GitHub Actions 可用 `actions/setup-go` 的 `go-version-file: go.mod`。不要提交 `.tools/`、`go.env` 或任何本机路径。

当前基础阶段验收结果（architect 已执行，`scripts/check.ps1`）：`gofmt` 无差异、`go vet ./...` 通过、`go test ./...` 全部通过、`go build ./...` 通过。

### 12.4 共享包接口速查

| 包 | 主要导出 | 用途 |
|---|---|---|
| `pkg/zbase32` | `Encode`、`Decode`、`Alphabet`、`ErrInvalidCharacter`、`ErrNonCanonical` | 邀请码/建房密钥文本编码。 |
| `pkg/protocol` | 常量 `ProtocolVersion=1`、`ALPN="gamelink/1"`、各 `Max*`/`Hard*`；类型 `MessageType`、`Frame`、`Limits`、`NetworkID`/`MemberID`/`ServiceID`/`Fingerprint`/`InviteKey`/`InviteKeyHash`/`Nonce`/`PublicKey`/`Signature`/`DeviceSeed`；`ReadFrame`/`WriteFrame`/`EncodeFrame`/`FrameWriter`；全部请求/响应/事件结构体；`RequestFrame`/`OKFrame`/`ErrorFrame`/`ErrorResponseFrame`/`ParseResponse`/`DecodeData`/`DataAs`/`DecodePayload`；`GenerateHostKey`/`ParseHostKey`/`DeriveHostKeyPair`/`HostKeyID`/`SignHostAuth`/`VerifyHostAuth`/`GenerateDeviceSeed`/`SignMemberResume`/`VerifyMemberResume`；`ValidName`/`ValidProtocol`/`ValidPort`/`Service.Validate`；`ValidateServerAddress`/`NormalizeServerAddress`/`IsMappingIP`/`IsLocalTargetIP`；`DatagramHeader`/`EncodeDatagram`/`DecodeDatagram`/`FragmentUDP`/`NewReassembler`；错误码常量。 | 全部共享协议原语与消息类型。 |
| `pkg/invite` | `Invite`、`Encode`、`Decode`、`IsExpired`、`ExpiryFromTTL`、`TTL*`、`ErrMalformed`/`ErrChecksum`/`ErrUnsupportedVersion`/`ErrInvalidAddress`、`FormatVersion`、`CodePrefix` | 邀请码。 |
| `pkg/config` | `ServerConfig`、`RateLimits`、`ClientConfig`、`HostProfile`、`NetworkProfile`（`Validate`）、`ServiceProfile`（`ToService`/`FromService`）、`InviteProfile`、`ClientSecrets`、`Default*`、`LoadServer`/`LoadClient` | 配置模型/默认值/校验。 |
| `pkg/transport` | `GenerateSelfSignedCert`、`SelfSignedCert`、`LoadServerCertificate`、`ServerTLSConfig`、`ClientTLSConfig`、`TOFUTLSConfig`、`ServerQUICConfig`、`ClientQUICConfig`、`ErrFingerprintMismatch`、超时常量 | 证书/指纹固定/QUIC 参数。 |

---

## 13. 已知限制与设计取舍

1. **单房主主体**：每台服务端配置一个 `host_public_key`，所有房间归同一房主；不支持多租户/多房主。适合个人/小圈子自建中继。
2. **单房主会话接管**：同一房间同时只保留一个房主连接；新连接 `ROOM_OPEN` 接管会重置旧会话在该房间的中继流。两个房主客户端同时运行时可能互相接管（后者胜出）；文档建议同一网络只运行一个房主实例。
3. **房间状态存储**：默认内存模式重启后房间丢失，依赖房主重连恢复（成员需有效邀请码重入）；`state_file` 模式可完整恢复成员/邀请/墓碑。两种模式均不持久化任何密钥明文或负载。
4. **踢人吊销**：依赖服务端内存墓碑；`state_file` 关闭时重启丢失墓碑；更换邀请码会清空墓碑（有意重新接纳）。旧邀请码泄露时仅踢人不够，必须同时更换邀请码。
5. **成员加入无审核**：任何持有有效邀请码的设备都可加入，直到成员数上限；房主可在成员列表中踢出。加入速率按 IP 限制。
6. **服务端可见明文**：不是端到端加密/VPN；定位为受信任自建中继。
7. **UDP 分片**：QUIC DATAGRAM 单包上限 1200 字节（含 40 字节头），大 UDP 载荷（如 >1160 字节）分片且整体不可靠；游戏联机通常使用小包，影响有限。
8. **回环网段**：`127.77.0.0/16` 最多 65,536 个映射地址；客户端只监听回环，不对外暴露端口（除 QUIC 外连）。
9. **IPv4 映射**：映射地址仅 IPv4（`127.77.x.y`）；服务端地址支持 IPv4/IPv6/域名（邀请码内为 ASCII `host:port`）。
10. **成员连接绑定单房间**：同一设备加入多个网络时客户端为每个网络建立独立 QUIC 连接与回环地址；房主连接可管理多个房间。
11. **一个成员记录不跨设备迁移**：设备种子即身份；删除本地数据后需重新用邀请码加入（生成新成员记录，旧记录留待房主踢出）。
12. **限速阈值**：默认值面向小圈子；NAT 后共享 IP 的大群体可能触发单 IP 限制，可通过配置调高。

---

## 14. 变更管理

- 兼容变更（不升版本）：新增可选 JSON 字段、新增请求/事件类型（旧客户端忽略未知事件）、新增配置可选字段、修正文档措辞。
- 破坏性变更（必须升 `ProtocolVersion` / `ALPN` / 邀请码前缀版本并通知全队）：已有字段改名/改类型、帧头/数据报布局变化、错误码/关闭码语义变化、签名输入或派生公式变化、邀请码载荷布局变化。
- `pkg/protocol`、`pkg/invite`、`pkg/config`、`pkg/transport` 的导出 API 变更必须保持向后兼容并在提交说明中列出；`server-core`/`client-core` 发现协议缺口时先告知 architect（经 captain），不要各自私改共享包。
- 发现实现与文档不一致时：以本文档 + 共享包测试向量为裁决依据；由 captain 指派修复并更新对应测试。
