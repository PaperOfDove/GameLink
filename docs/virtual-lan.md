# Game Link 虚拟局域网（VLAN）扩展技术契约（v0.2.5）

> 适用范围：Game Link v0.2.5。协议仍为 **gamelink/2**（`ProtocolVersion=2`、`ALPN="gamelink/2"`）；VLAN 是新增的**可选能力**（`"vlan"`），不改变旧端口映射/邀请/角色/锁/配额语义。
> 共享代码：`pkg/protocol/vlan.go`、`vlan_messages.go`、`vlan_datagram.go`、`vlan_ipv4.go`、`vlan_ipc.go`；持久化模型 `pkg/config/state.go`（`PersistedVLAN`）；扩展示例/包/发布契约见 [extensions.md](extensions.md)。
> 本文档为技术契约；用户手册与验收记录由文档/QA 任务维护。本契约任务只落地共享类型/编解码/校验与文档，**未实现/未验证**真实 Wintun 驱动、服务安装、UAC、防火墙、双机广播/mDNS/SSDP、休眠恢复等外部行为（由扩展/桌面/QA 任务与人工清单覆盖，未实跑前一律 NOT RUN）。

## 1. 定位与硬边界

虚拟局域网扩展通过现有 Game Link QUIC 连接，在**同一网络**的成员之间承载一个（且同一参与者全局仅一个）**IPv4 L3 TUN 覆盖网**：

- 虚拟适配器（Wintun）是 **L3 TUN**：只承载 IPv4 包（version=4，长度 20..1500）；**没有** IPv6、ARP/L2 桥接、DHCP 协议、默认网关/出口路由、NAT、ICMP 代答或公网转发。
- 房间子网只能是 **RFC1918 私网**（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16` 内的 `/16../29`）；目的地址在房间子网外的单播一律丢弃（**无出口网关**），`240.0.0.0/4` 等保留地址同样丢弃。
- 转发只发生在**同一房间**的在线持租约参与者之间；跨房间、跨网络严格隔离：房间 A 的单播/广播/组播绝不进入房间 B 或其他网络。
- 允许且仅允许三类房间内扇出：**子网定向广播**（房间子网广播地址）、**受限广播 `255.255.255.255`**、**IPv4 组播 `224.0.0.0/4`**（含 mDNS `224.0.0.251`、SSDP `239.255.255.250` 等），扇出对象为同房间其他在线持租约参与者（**不回发送者**）。
- 生命期：租约**无时间过期**，成员断线保留租约以便重连恢复，服务端重启从 `state_file` v2 恢复；只在 §7 列出的清理事件释放。
- 复用现有网络、邀请码、成员身份/角色、QUIC 连接/认证与 `Limits.max_datagram_size`；不新增额外监听端口或中继服务器。

## 2. 能力通告与旧版本兼容

### 2.1 能力标识

- 能力名：`protocol.CapabilityVLAN = "vlan"`；能力结构版本：`protocol.VLANCapabilityVersion = 1`。
- 客户端发送 `HELLO.capabilities`（可选 `[]string`；使用 VLAN 的新客户端发送 `["vlan"]`）；旧服务端忽略未知 JSON 字段。
- 服务端在 `SERVER_HELLO`（`ServerHelloData`）新增可选字段：
  - `capabilities`：`["vlan"]`（支持时）；旧服务端省略。
  - `vlan`：`VLANCapability`（仅当 `capabilities` 含 `"vlan"` 时出现）；旧服务端省略。
- 新客户端判定：`protocol.HasCapability(serverHello.Capabilities, protocol.CapabilityVLAN)` 且 `serverHello.VLAN != nil`；否则视为**旧服务端/不支持 VLAN**（扩展页提示需要升级服务端，不发送 VLAN 请求、不启用 helper）。
- 已认证会话可发送 `CAPABILITY_QUERY`（0x20，无参数）复核；新服务端返回 `CapabilityData{capabilities:["vlan"],vlan:VLANCapability}`。**旧服务端对 0x20 返回 `UNSUPPORTED_MESSAGE` 并保持连接**（现有通用行为），客户端必须把 `UNSUPPORTED_MESSAGE`（以及可选 `VLAN_UNSUPPORTED`）映射为“服务端不支持 VLAN”，不得当作致命协议错误或崩溃。服务端未启用 VLAN 时也可用 `UNSUPPORTED_MESSAGE`/`VLAN_UNSUPPORTED` 拒绝 VLAN 请求。
- 事件投递：新服务端仅向**已绑定该网络、在线且 HELLO 通告了 `"vlan"`** 的会话推送 `EVENT_VLAN_STATE`；旧客户端不发送 `"vlan"`、不会收到新事件（且旧客户端本就按 §3.4 忽略未知事件类型），VLAN 数据报 kind=2 被旧解码器当作非法数据报静默丢弃，因此**旧客户端连接行为不变**。
- 新客户端在绑定网络后（`NETWORK_CREATE`/`NETWORK_OPEN` 的房主，`MEMBER_JOIN`/`MEMBER_RESUME` 的成员）应发送 `VLAN_ROOM_LIST` 取得初始快照；之后再按到达顺序应用 `EVENT_VLAN_STATE`（无 revision；全量快照，最后到达者为准；响应与事件共用控制流到达顺序）。

### 2.2 `VLANCapability`（JSON，网络字节序无关）

| 字段 | 默认值 | 合法范围（`Validate`） | 含义 |
|---|---|---|---|
| `version` | `1` | 必须为 `1` | 能力契约版本 |
| `max_rooms_per_network` | `4` | `1..4`（`HardMaxVLANRoomsPerNetwork`） | 每网络房间数上限 |
| `max_leases_per_room` | `64` | `1..64`（`HardMaxVLANLeasesPerRoom`） | 每房间租约上限（含离线保留） |
| `mtu` | `1400` | `576..1400`（`VLANMinMTU..VLANMaxMTU`） | 虚拟适配器 MTU（helper 配置用） |
| `max_packet_size` | `1500` | `576..1500`（`MaxVLANIPv4PacketSize`） | 单个完整 IPv4 包上限；`mtu ≤ max_packet_size` |
| `max_datagram_size` | `1200` | `576..1200`（`MaxVLANDatagramSize`） | 单个 QUIC DATAGRAM 应用载荷上限（含 40 字节 VLAN 头） |
| `max_fragments` | `4` | `1..4`（`MaxVLANFragmentCount`） | 单包最大分片数；须满足 `(max_datagram_size-40)*max_fragments ≥ max_packet_size` |
| `packets_per_second_per_conn` | `1000` | `1..10000` | 每发送连接 VLAN 入向包速率上限（超限丢弃） |
| `packets_per_second_per_room` | `5000` | `1..50000` | 每房间 VLAN 入向包速率上限 |
| `bytes_per_second_per_conn` | `4194304`（4 MiB/s） | `1..16777216` | 每发送连接 VLAN 入向字节速率上限（按完整 IPv4 包字节计） |
| `bytes_per_second_per_room` | `33554432`（32 MiB/s） | `1..67108864` | 每房间 VLAN 入向字节速率上限 |

`protocol.DefaultVLANCapability()` 返回上表默认值；`DefaultCapabilities()` 返回 `["vlan"]`；`VLANCapability.Validate()` 严格校验（零值不视为默认值）。服务端必须通告不超过硬上限的实际值并按通告值执行；客户端/helper 以通告的 `mtu`、`max_packet_size`、`max_datagram_size`、`max_fragments` 为绝对边界（取与本契约硬上限的较小值）。

## 3. 参与者、权限与全局单房间

### 3.1 参与者身份

租约 `owner_type`/`owner_id` 标识参与者：

- `owner_type="host"`：`owner_id` 为全零（房主是服务端全局唯一主体；同一房主会话可绑定多网络，但作为参与者仍**全局只能在一个房间**）。
- `owner_type="member"`：`owner_id` 为该网络成员 ID（成员会话仅绑定一个网络；该身份仍受全局单房间约束）。

**全局单房间**：同一参与者键（`"host:"+零 owner_id` 或 `"member:"+member_id`）在**全部网络的全部房间**中同一时刻至多持有一个租约。已在其他房间（本网络或其他网络）持有租约时 `VLAN_JOIN` 返回 `VLAN_ALREADY_JOINED`，必须先用 `VLAN_LEAVE` 释放；`VLAN_LEASE_REQUEST` 只能在当前租约所在房间内变更 IP/模式，不改变房间。持久化加载时 `ServerState.Validate` 强制该不变量（跨网络；同网络两次出现也拒绝）。

### 3.2 角色权限（共享辅助 `pkg/protocol/vlan.go`，服务端强制/客户端预检/QA 对照）

| 操作 | 房主(1) | 管理员(2) | 玩家(3) | 访客(4) | 辅助函数 |
|---|---|---|---|---|---|
| `VLAN_ROOM_LIST`（只读查看） | ✔ | ✔ | ✔ | ✔（只读） | 任意已绑定会话 |
| `VLAN_ROOM_CREATE/UPDATE/DELETE` | ✔ | ✔ | ✘ `FORBIDDEN` | ✘ `FORBIDDEN` | `CanManageVLANRooms(role)` 仅 host/admin |
| `VLAN_JOIN` | ✔ | ✔ | ✔ | ✘ `FORBIDDEN` | `CanJoinVLAN(role)` host/admin/player |
| `VLAN_LEASE_REQUEST` | ✔（须已加入） | ✔（须已加入） | ✔（须已加入） | ✘ `FORBIDDEN` | `CanJoinVLAN(role)` |
| `VLAN_LEAVE` | ✔ | ✔ | ✔ | ✔（幂等 no-op；访客不会持有租约） | `CanLeaveVLAN(role)` 任意合法角色 |

说明：房主/管理员可管理房间，同时也可作为参与者加入房间（否则房主无法参与自己网络的虚拟局域网）。普通成员（玩家）**仅**可加入/离开/变更自己的租约，不能建改删房间。访客可只读查看房间列表但不允许加入或持有租约；被降级为访客时既有租约按 §7 清理。所有角色变更以服务端当前角色为准（实时检查，不信任客户端）。

## 4. 房间模型与校验

### 4.1 结构与 JSON 字段

`protocol.VLANRoom`（也是 `VLANState.rooms[]` 与持久化元素）：

| 字段 | 类型 | 说明 |
|---|---|---|
| `room_id` | 16 位小写 hex（`VLANRoomID`，64 位） | 服务端 `VLAN_ROOM_CREATE` 用 `crypto/rand` 生成（`NewVLANRoomID`）；网络内唯一、不可变 |
| `network_id` | 32 位小写 hex | 所属网络，与所在 `VLANState.network_id` 一致 |
| `name` | string | 房间名：`ValidName`（非空、合法 UTF-8、≤96 字节、无首尾空白/控制字符）；同网络精确唯一 |
| `subnet` | string | 规范 IPv4 CIDR（**网络地址**形式，如 `"10.42.0.0/24"`，主机位必须为 0、无前导零/空白）；见 §4.2 |
| `pool_start`、`pool_end` | string | 自动分配池闭区间 `[pool_start, pool_end]`：规范 IPv4 点分十进制；见 §4.2 |
| `static_start`、`static_end` | string，`omitempty` | 可选静态范围闭区间：必须同时为空或同时存在；见 §4.2 |
| `created_at`、`updated_at` | int64 Unix 秒 | `created_at>0`、`updated_at ≥ created_at`；创建时相等；更新/校正时刷新 `updated_at`（`created_at` 不变） |

`VLANState`（`VLAN_ROOM_LIST` 与全部 VLAN 变更请求的成功 `data`；`EVENT_VLAN_STATE` 载荷别名同结构）：

```json
{
  "network_id": "<32 hex>",
  "rooms": [ /* VLANRoom[]，按 (created_at ASC, room_id ASC) 排序；空为 [] */ ],
  "leases": [ /* VLANLease[]，按 (room_id ASC, IPv4 数值 ASC) 排序；空为 [] */ ]
}
```

`rooms`/`leases` 在响应/事件中始终为 JSON 数组（空为 `[]`，不为 `null`）。快照只含房间配置与租约（含离线保留），不含在线状态/设备信息/密钥。

### 4.2 房间字段校验（`protocol.ParseVLANRoomPlan` / `ValidateVLANRoomConfig` / `VLANRoom.Validate`）

1. **名称**：`ValidName`（失败包装 `ErrInvalidVLANRoom` → 请求 `BAD_REQUEST`）。
2. **子网**：`netip.ParsePrefix` 且为纯 IPv4；必须已屏蔽主机位且 `String()==输入`（规范网络地址）；前缀长度 `/16../29`（`VLANMinPrefixLen..VLANMaxPrefixLen`）；整个子网（网络地址与广播地址）都落在 RFC1918 私网块内。失败包装 `ErrVLANInvalidSubnet` → 请求错误码 `VLAN_INVALID_SUBNET`。
3. **自动池**：`pool_start`/`pool_end` 为规范 IPv4 点分十进制；均在可用主机范围 `[网络地址+1, 广播地址-1]`（**不得**使用网络地址或广播地址）；`pool_start ≤ pool_end`；至少 1 个地址。失败包装 `ErrVLANInvalidRange` → `VLAN_INVALID_RANGE`。
4. **静态范围**：`static_start`/`static_end` 同时为空或同时非空（只填一端 → `VLAN_INVALID_RANGE`）；非空时同样必须在可用主机范围内、`static_start ≤ static_end`，且**与自动池闭区间不重叠**（→ `VLAN_INVALID_RANGE`）。
5. **未配置静态范围时**：静态租约允许的地址集合 = 整个可用主机范围 `[网络地址+1, 广播地址-1]` **减去**自动池闭区间。例如 `/24`、自动池 `.1-.99`、无静态范围：`.100-.254` 可静态分配。若自动池覆盖全部可用主机地址，则无可分配静态地址（房间仍可创建；静态请求返回 `VLAN_IP_NOT_ALLOWED`）。
6. **同网络唯一/冲突**：房间名称精确唯一（`VLAN_ROOM_NAME_CONFLICT`）；同网络任意两房间子网不得重叠（相等或包含；`netip.Prefix.Overlaps`）→ `VLAN_SUBNET_CONFLICT` / `VLAN_INVALID_SUBNET` 视实现取更具体者，文档约定子网重叠用 `VLAN_SUBNET_CONFLICT`。不同网络的房间子网允许重叠（网络间严格隔离，由 `network_id` 限定）。
7. **数量**：每网络房间数 ≤ 通告的 `max_rooms_per_network`（默认/硬上限 4）→ 超出 `VLAN_ROOM_LIMIT`。

解析结果 `protocol.VLANRoomPlan`：`Subnet`、`NetworkAddr`、`BroadcastAddr`、`FirstHost`、`LastHost`、`PoolStart`、`PoolEnd`、`StaticStart`、`StaticEnd`（无静态范围时零值且 `HasStaticRange=false`）。辅助：`PoolContains(ip)`、`StaticAllowed(ip)`、`LeaseIPAllowed(mode, ip)`、`ClassifyDestination(dst)`。
规范 IPv4 点分十进制解析（`requested_ip`、状态/配置校验共用）：`protocol.ParseVLANIPv4(s)`（拒绝 IPv6、前导零、空白、CIDR 后缀）。

### 4.3 房间 CRUD 语义

- `VLAN_ROOM_CREATE`（房主/管理员）：校验名称/子网/池/静态范围及冲突、房间数上限；生成 `room_id`，`created_at=updated_at=now`；**新房间无租约**；成功 `data=VLANState`；广播 `EVENT_VLAN_STATE`。
- `VLAN_ROOM_UPDATE`（房主/管理员）：按 `room_id` 定位（不存在 → `VLAN_ROOM_NOT_FOUND`）；**全量替换**可编辑字段（名称/子网/池/静态范围）；名称唯一与子网重叠检查排除本房间自身；`room_id`/`created_at` 不变，`updated_at=now`。随后**校正既有租约**：逐条检查本房间现有租约在新规划下是否仍合法（`auto` 的 IP 必须仍在新自动池；`static` 的 IP 必须仍在新静态允许集合），不合法者**删除租约**（相关在线参与者视为已离开房间，服务端丢弃其未完成重组状态；客户端收到新快照发现自己不再持有租约时必须停用覆盖层并通知 helper `disable`/清理）。合法租约保留（IP/模式/时间戳不变）。若新规划校验失败则不修改任何状态（原租约不变）。成功 `data=VLANState`（校正后）；广播。
- `VLAN_ROOM_DELETE`（房主/管理员）：按 `room_id` 定位（不存在 → `VLAN_ROOM_NOT_FOUND`）；删除房间及其中**全部租约**；在线参与者的租约随快照消失（客户端按上文停用）；`data=VLANState`；广播。
- 只读：`VLAN_ROOM_LIST`（任意已绑定会话）返回当前 `VLANState`。

## 5. 租约模型与分配

### 5.1 `protocol.VLANLease`

| 字段 | 类型 | 说明 |
|---|---|---|
| `network_id` | 32 hex | 所属网络 |
| `room_id` | 16 hex | 所属房间 |
| `owner_type` | `"host"` \| `"member"` | 参与者类型 |
| `owner_id` | 32 hex | 成员 ID；`owner_type="host"` 时必须为全零 `00000000000000000000000000000000` |
| `ip` | string | 规范 IPv4 点分十进制；在该房间内唯一 |
| `mode` | `"auto"` \| `"static"` | 分配模式 |
| `assigned_at` | int64 Unix 秒 | 首次加入该房间并创建本租约的时间；同一租约被 `VLAN_LEASE_REQUEST` 变更时保持不变 |
| `updated_at` | int64 Unix 秒 | 最近一次变更（加入或 IP/模式变更）的时间；`updated_at ≥ assigned_at` |

租约无 `online`/TTL/过期时间字段：在线与否由服务端会话绑定实时推导（不持久化）。离线保留租约；服务端转发时只发给在线持租约参与者。

### 5.2 分配规则

- **自动（auto）**：只能从该房间自动池 `[pool_start,pool_end]` 分配；服务端选择**最小的未占用 IPv4**（按数值升序，跳过本房间现存全部租约占用的 IP，**含离线保留租约**）。确定性分配便于重连与测试。
- **静态（static）**：请求 `requested_ip` 必须为规范 IPv4，且满足 `VLANRoomPlan.StaticAllowed`（见 §4.2 第 5 条）；已被本房间其他参与者租用 → `VLAN_IP_CONFLICT`；不在允许集合 → `VLAN_IP_NOT_ALLOWED`（格式非法 → `BAD_REQUEST`）。同一 IP 只能被一个租约持有；模式不改变 IP 独占性。
- **容量**：每房间租约总数（含离线保留）≤ 通告的 `max_leases_per_room`（默认/硬上限 64）→ 超出 `VLAN_LEASE_LIMIT`（在分配新租约前检查；幂等重复加入不新增租约）。自动池耗尽 → `VLAN_POOL_EXHAUSTED`。
- **原子性/持久化**：任何改变房间或租约的成功请求必须先原子写入 `state_file`（`SaveServerState`，含 `vlan` 字段）再发送成功响应；写盘失败返回 `INTERNAL`，不改变已确认状态（按现有服务端落盘语义）。

### 5.3 `VLAN_JOIN`（0x25）

请求字段：`network_id`、`room_id`、`mode`（`"auto"`/`"static"`）、`requested_ip`（仅 static；auto 时若提供非空 → `BAD_REQUEST`）。权限：host/admin/player；guest → `FORBIDDEN`。

判定顺序（服务端实现与 QA 对照建议）：

1. 字段/格式校验（ID 非零、mode 合法、requested_ip 与 mode 匹配）→ `BAD_REQUEST`。
2. 角色权限：访客 → `FORBIDDEN`。
3. 房间存在？否则 `VLAN_ROOM_NOT_FOUND`。
4. 调用者是否已在某房间持有租约（全局扫描）？
   - 在**其他房间** → `VLAN_ALREADY_JOINED`（不改动现有租约）。
   - 在**本房间**：
     - 当前 `mode=auto`：请求也为 `auto` → **幂等成功**返回原租约（不重新分配、不改时间戳）；请求 `static` → `VLAN_ALREADY_JOINED`（改用 `VLAN_LEASE_REQUEST`）。
     - 当前 `mode=static`：请求为 `static` 且 `requested_ip==当前 IP` → **幂等成功**；否则（不同 IP、不同 mode）→ `VLAN_ALREADY_JOINED`。
5. 新租约：
   - 先检查房间租约数上限 → `VLAN_LEASE_LIMIT`。
   - `auto` → 取最小空闲池地址；无 → `VLAN_POOL_EXHAUSTED`。
   - `static` → 校验 `StaticAllowed`（→ `VLAN_IP_NOT_ALLOWED`）与占用（→ `VLAN_IP_CONFLICT`）。
   - 创建租约：`assigned_at=updated_at=now`；持久化；返回 `VLANState`；广播 `EVENT_VLAN_STATE`。

### 5.4 `VLAN_LEASE_REQUEST`（0x27）

请求字段：`network_id`、`room_id`、`mode`、`requested_ip`（mode 约束同 JOIN）。权限：非访客（`FORBIDDEN`）；调用者必须在该 `(network_id, room_id)` 当前持有租约，否则 `VLAN_NOT_JOINED`（房间不存在/已删除/租约已被清理同样如此）。

- 目标 `auto`：
  - 当前已是 `auto` → 幂等成功（不变更、`updated_at` 不变）。
  - 当前是 `static` → 选自动池中最小空闲 IPv4（排除本房间其他参与者的租约；自己的旧静态地址随替换释放，且静态地址本就不在自动池内）；池耗尽 → `VLAN_POOL_EXHAUSTED`。原租约原地更新：`mode="auto"`、`ip=新地址`、`updated_at=now`、`assigned_at` 不变。
- 目标 `static`：
  - 当前是相同 IP 的 `static` → 幂等成功。
  - 否则校验 `requested_ip`（格式 → `BAD_REQUEST`；不允许 → `VLAN_IP_NOT_ALLOWED`；被**其他**参与者占用 → `VLAN_IP_CONFLICT`；自己当前占用的 IP 视为可复用/释放后重分配，不会与自己冲突）。原地更新 `mode/ip/updated_at`。
- 成功：持久化 → 返回 `VLANState` → 广播。房间租约数不变（不触发容量上限）。角色变为访客的瞬间租约已被清理，因此访客调用只能得到 `FORBIDDEN`。

### 5.5 `VLAN_LEAVE`（0x26）

请求字段：`network_id`、`room_id`。任意已绑定角色（含访客）可调用；**幂等**：若调用者在该房间持有租约则删除之并丢弃其未完成重组状态，否则成功 no-op（即使房间已不存在）。成功 `data=VLANState`；实际释放租约时广播 `EVENT_VLAN_STATE`；无租约可释放时不必广播。

## 6. 控制消息与事件（gamelink/2，v0.2.5 新增）

所有消息仍为 8 字节帧头 + JSON 载荷（§3.1–§3.4 的 JSON 约定、`id` 非零、响应类型 = 请求类型 | 0x80；未知字段忽略）。全部请求带 `RequestHeader{id}`。

| 类型 | 值 | 响应类型 | 名称 | 调用者 | 成功 `data` |
|---|---|---|---|---|---|
| 请求 | `0x20` | `0xA0` | `CAPABILITY_QUERY` | 任意已认证会话（不要求已绑定网络） | `CapabilityData` |
| 请求 | `0x21` | `0xA1` | `VLAN_ROOM_LIST` | 任意已绑定会话 | `VLANState` |
| 请求 | `0x22` | `0xA2` | `VLAN_ROOM_CREATE` | 房主/管理员 | `VLANState`（新建后） |
| 请求 | `0x23` | `0xA3` | `VLAN_ROOM_UPDATE` | 房主/管理员 | `VLANState`（校正租约后） |
| 请求 | `0x24` | `0xA4` | `VLAN_ROOM_DELETE` | 房主/管理员 | `VLANState`（删除后） |
| 请求 | `0x25` | `0xA5` | `VLAN_JOIN` | 房主/管理员/玩家 | `VLANState`（含新/既有租约） |
| 请求 | `0x26` | `0xA6` | `VLAN_LEAVE` | 任意已绑定角色（幂等） | `VLANState` |
| 请求 | `0x27` | `0xA7` | `VLAN_LEASE_REQUEST` | 已加入的非访客 | `VLANState`（更新后） |
| 事件 | `0x48` | — | `EVENT_VLAN_STATE` | S→C（仅通告 `"vlan"` 的已绑定在线会话） | 事件载荷 = `VLANState`（无 id；全量） |

Go 常量：`TypeCapabilityQuery`、`TypeVLANRoomList`、`TypeVLANRoomCreate`、`TypeVLANRoomUpdate`、`TypeVLANRoomDelete`、`TypeVLANJoin`、`TypeVLANLeave`、`TypeVLANLeaseRequest`、`TypeEventVLANState`；`MessageType.String()` 按上表名称输出（响应为 `RESPONSE_<名称>`）。既有类型编号/语义不变。

### 6.1 请求/数据结构（`pkg/protocol/vlan_messages.go`）

- `CapabilityQueryRequest{id}`；`CapabilityData{capabilities []string, vlan *VLANCapability}`（`capabilities` 非 nil；无 VLAN 支持时为 `[]` 且 `vlan` 省略）。
- `VLANRoomListRequest{id, network_id}`。
- `VLANRoomCreateRequest{id, network_id, name, subnet, pool_start, pool_end, static_start?, static_end?}`。
- `VLANRoomUpdateRequest{id, network_id, room_id, name, subnet, pool_start, pool_end, static_start?, static_end?}`。
- `VLANRoomDeleteRequest{id, network_id, room_id}`。
- `VLANJoinRequest{id, network_id, room_id, mode, requested_ip?}`。
- `VLANLeaveRequest{id, network_id, room_id}`。
- `VLANLeaseRequest{id, network_id, room_id, mode, requested_ip?}`。
- 成功响应 `data` 均为 `VLANState{network_id, rooms, leases}`；失败为标准 `{"id","ok":false,"error":{"code","message","retry_after_ms?"}}`。
- `VLANStateEvent = VLANState`（类型别名；事件帧 `0x48` 的 payload 就是该 JSON 对象，不再包一层 `network` 字段）。

所有带 `network_id` 的 VLAN 请求沿用既有绑定检查：房主会话须已在本连接 `CREATE`/`OPEN` 该网络（否则 `NETWORK_NOT_FOUND`）；成员会话的 `network_id` 必须为其绑定网络（否则 `FORBIDDEN`）；未认证 → `NOT_AUTHENTICATED`。VLAN 请求同样受现有控制请求限流（超限 `RATE_LIMITED`）。

### 6.2 事件语义

- 触发：房间创建/更新/删除、租约加入/离开/变更、租约因角色降级访客/踢出/网络删除/房间配置校正/服务端清理而移除。每次实际变化后向该网络**已绑定且在线、HELLO 通告 `"vlan"`** 的全部会话（含触发者）广播一条全量 `EVENT_VLAN_STATE`。
- 无 revision：全量快照；客户端整体替换本地 VLAN 状态；`VLAN_ROOM_LIST` 响应与事件按控制流到达顺序以最后收到者为准（服务端在同一网络串行处理变更，保证顺序）。
- 成员离线/重连：离线本身不改变房间/租约（不触发清理事件；租约保留）。成员 `MEMBER_RESUME` 后重新 `VLAN_ROOM_LIST` 取回租约并恢复数据面。
- 角色变化 admin↔player：租约保留；访客降级：见 §7。房主离线/重连（`NETWORK_OPEN`）：房主租约保留（离线不转发，重连恢复）；`NETWORK_DELETE` 清除该网络全部房间/租约（随网络删除事件/连接关闭，不再需要 VLAN 事件）。

### 6.3 新增 API 错误码（`pkg/protocol/errors.go`，`error.code`）

| 代码 | 含义 |
|---|---|
| `VLAN_UNSUPPORTED` | 服务端未启用/不支持 VLAN（客户端亦须把 `UNSUPPORTED_MESSAGE` 视为不支持） |
| `VLAN_ROOM_NOT_FOUND` | 指定 `room_id` 在该网络不存在（UPDATE/DELETE/JOIN/LEASE_REQUEST 定位失败；LEAVE 不返回该错误） |
| `VLAN_ROOM_LIMIT` | 达到 `max_rooms_per_network` |
| `VLAN_ROOM_NAME_CONFLICT` | 同网络已有同名房间 |
| `VLAN_SUBNET_CONFLICT` | 子网与同网络其他房间重叠 |
| `VLAN_INVALID_SUBNET` | 子网非规范 IPv4 CIDR、前缀长度不在 `/16../29`、或不在 RFC1918 私网块 |
| `VLAN_INVALID_RANGE` | 自动池/静态范围非法（越界、倒置、含网络/广播地址、静态范围与自动池重叠、静态范围只填一端等） |
| `VLAN_NOT_JOINED` | `VLAN_LEASE_REQUEST` 时调用者在该房间没有租约 |
| `VLAN_ALREADY_JOINED` | 已在其他房间持有租约（全局单房间）；或已在本房间但以不同 mode/IP 重复 JOIN |
| `VLAN_POOL_EXHAUSTED` | 自动池无空闲地址 |
| `VLAN_LEASE_LIMIT` | 达到 `max_leases_per_room`（含离线保留） |
| `VLAN_IP_CONFLICT` | 静态请求 IP 已被本房间其他参与者租用 |
| `VLAN_IP_NOT_ALLOWED` | 静态请求 IP 不在该房间允许的静态范围/可用主机范围内 |

权限不足用既有 `FORBIDDEN`；字段格式/类型错误用 `BAD_REQUEST`；未知请求类型由旧服务端返回 `UNSUPPORTED_MESSAGE`。客户端按 `code` 分支，不解析 `message`。

## 7. 生命周期与清理语义（必须一致）

| 事件 | 房间 | 租约 | 数据面/后续 |
|---|---|---|---|
| 成员正常断线/网络故障（非踢出） | 保留 | **保留**（含 IP/模式/时间） | 该成员离线不接收转发；未完成重组条目超时清理；重连 `MEMBER_RESUME` 后原租约恢复 |
| 成员重新 `MEMBER_RESUME`（含新连接接管旧连接） | 保留 | 保留（同一租约，不重新分配） | 客户端重取 `VLAN_ROOM_LIST` 后恢复收发；若旧连接数据迟到按连接隔离丢弃 |
| 房主连接断开 | 保留 | 房主租约**保留** | 房主离线不接收转发；在线成员间转发继续；房主重连 `NETWORK_OPEN` 后恢复 |
| 主动 `VLAN_LEAVE`（或其租约被房间更新校正/删除） | 保留（除房间删除） | 删除调用者在该房间的租约 | 丢弃该参与者未完成重组状态；广播；客户端发现租约消失停用覆盖层 |
| `VLAN_ROOM_DELETE` | 删除 | 删除该房间全部租约 | 广播新快照 |
| `VLAN_ROOM_UPDATE` 使既有租约不再合法 | 保留（新配置） | 仅删除不合法租约；合法保留 | 广播新快照 |
| `MEMBER_SET_ROLE` → `guest`（降级访客） | 保留 | **删除该成员在全部网络/房间的租约**（实际仅本网络） | 广播（若网络仍在）；成员会话仍在线但不再能收发 VLAN 数据；之后 JOIN/LEASE_REQUEST → `FORBIDDEN` |
| `MEMBER_SET_ROLE` admin↔player（或 guest→admin/player） | 保留 | 已有租约保留（访客不可能有租约）；不自动加入 | 简言之：非访客角色之间变更不影响租约 |
| `MEMBER_KICK`（踢出） | 保留 | 删除该成员全部租约 | 该成员连接被关闭并永久拉黑；其他成员收到新快照（若可见） |
| 房主 `NETWORK_DELETE` | 全部删除 | 全部删除 | 成员连接以 `ConnErrNetworkDeleted` 关闭；后续持久化不再含该网络 `vlan` |
| 服务端重启（加载 state_file） | 全部恢复 | 全部恢复（离线保留） | 全部会话离线；成员/房主重连后自动恢复租约与转发；重新加载时严格校验不变量 |
| 角色当前为访客却存在租约（异常状态文件） | — | 加载拒绝（`ErrInvalidState`） | 服务端拒绝启动并保留原文件（不静默修复） |
| 服务端停机/状态清理 | 保留 | 保留 | 内存中活动重组/令牌桶/包计数为易失，不持久化 |

**状态文件加载不变量**（`pkg/config/state.go` `validatePersistedVLAN` + `ServerState.Validate`）：

- `vlan` 为可选对象：缺省/null → 无房间/租约（旧状态兼容）；有数据时 `rooms[]`/`leases[]` 规范化排序（见 §8）。房间数 ≤4；每房间租约 ≤64；租约总数隐含受限。
- 房间合法、`room.network_id` 等于所属网络；`room_id` 唯一；名称唯一；同网络子网两两不重叠。
- 租约合法；`lease.network_id` 与所属网络一致；`room_id` 指向本网络现有房间；`lease.MatchesRoom(room)`（IP 符合模式与房间规划）；同房间 IP 唯一；同房间参与者唯一；同网络参与者至多一个租约。
- 成员租约：`owner_id` 必须存在于该网络成员记录，且当前角色为管理员或玩家（**访客不得持有租约**）；`owner_type="host"` 时 `owner_id` 必须全零。
- **全局单房间**：`ServerState.Validate` 在所有网络间检查参与者的 `(owner_type, owner_id)` 唯一（房主零 owner_id 是跨网络唯一主体；成员 ID 也不得跨网络/房间重复持有）。违反 → `ErrInvalidState`，拒绝启动。

## 8. 持久化：`state_file` v2 可选字段 `vlan`

`state_file` 版本仍为 `version: 2`；`config.PersistedNetwork` 新增可选字段：

```json
{
  "version": 2,
  "saved_at": 1800000300,
  "networks": [
    {
      "network_id": "<32 hex>",
      "name": "樱花联机",
      "revision": 9,
      "host_profile": {"device_name": "HostPC"},
      "members": [ /* 既有成员记录，角色 2/3/4 */ ],
      "tunnels": [],
      "invites": [],
      "banned_fingerprints": [],
      "created_at": 1800000000,
      "updated_at": 1800000200,
      "vlan": {
        "rooms": [
          {"room_id":"0102030405060708","network_id":"<32 hex>","name":"主房间","subnet":"10.42.0.0/24",
           "pool_start":"10.42.0.10","pool_end":"10.42.0.99","static_start":"10.42.0.100","static_end":"10.42.0.200",
           "created_at":1800000300,"updated_at":1800000300}
        ],
        "leases": [
          {"network_id":"<32 hex>","room_id":"0102030405060708","owner_type":"host","owner_id":"00000000000000000000000000000000",
           "ip":"10.42.0.10","mode":"auto","assigned_at":1800000500,"updated_at":1800000500}
        ]
      }
    }
  ]
}
```

（上例为字段示意，省略号/占位为说明用合法字段。）

- 类型：`config.PersistedVLAN{Rooms []protocol.VLANRoom, Leases []protocol.VLANLease}`，挂在 `PersistedNetwork.VLAN *PersistedVLAN`（JSON `vlan`，`omitempty`）。`rooms` 与 `leases` 均为 `[]`（非 null）；**两者都为空时整个 `vlan` 字段省略**，因此不含 VLAN 数据的 v0.2.5 状态文件与 v0.2.4 形状一致。
- 规范化（`SaveServerState`/`ParseServerState`）：克隆后排序：`rooms` 按 `(created_at ASC, room_id ASC)`；`leases` 按 `(room_id ASC, IPv4 数值 ASC)`；空数组写 `[]`；不修改调用方内存；写盘仍原子（临时文件+Sync+rename、0600、属主保留语义）。
- 旧状态兼容：v0.2.4 的 `state_file`（无 `vlan` 字段或 `"vlan":null`）被 v0.2.5 `ParseServerState`/`LoadServerState` 正常加载并视为无 VLAN 数据；v1 状态仍被 `ErrUnsupportedStateVersion` 拒绝。旧**网络**、成员、邀请、隧道、封禁、锁/配额等全部校验与语义不变；`ServerState.Validate` 仅在 `vlan` 非空时追加 §7 的 VLAN 不变量。旧 `PersistedNetwork` 构造（`VLAN` 为零）行为不变。
- **降级警告**：v0.2.4 旧服务端读取含 `vlan` 的新状态文件时会忽略未知字段，并在其下次保存时**丢弃** VLAN 房间/租约。不支持带 VLAN 数据的状态降级运行；回退旧二进制前必须备份并接受 VLAN 数据丢失（在发布/升级文档中说明）。
- 服务端内存模型（`server-dev` 实现）须在 `buildStateLocked` 写出 `vlan` 并在 `restoreNetwork` 恢复房间/租约；`vlan` 为空/无房间无租约时置 nil；持久化失败按既有 `INTERNAL`/不确认成功语义处理。**不持久化**在线状态、重组缓冲、令牌桶、包计数或任何负载/密钥。

## 9. 数据面：VLAN 数据报与分片/重组

### 9.1 复用 QUIC DATAGRAM

覆盖层数据走现有 QUIC 连接上的 **DATAGRAM** 帧（不新开流、不新增端口）。应用层载荷第 1 字节（offset 1，`kind`）用于在同一连接上分用：

| `pkt[0]` version | `pkt[1]` kind | 含义 |
|---|---|---|
| `0x02` | `0x01`（`DatagramKindUDP`） | 既有 UDP 中继数据报（布局/语义完全不变） |
| `0x02` | `0x02`（`DatagramKindVLAN` / `VLANDatagramKind`） | VLAN 覆盖层 IPv4 分片（本节） |

辅助：`protocol.PeekDatagramKind(pkt)` 返回 `pkt[1]`（不足 2 字节返回 0）。服务端/客户端数据报入口应先分用：kind 1 → 既有 UDP 中继处理；kind 2 → VLAN 处理；其他丢弃。既有 `DecodeDatagram` 仍只接受 kind 1（旧端把 VLAN 数据报判为非法并静默丢弃）；VLAN 解码器 `DecodeVLANDatagram` 拒绝 kind 1。`Limits.max_datagram_size` 对两种数据报同样适用（默认 1200，最小 576）；`VLANCapability.max_datagram_size` 应等于该值（≤1200）。

### 9.2 VLAN 数据报头（40 字节，网络字节序）

```text
偏移  大小  字段        说明
0     1     version     = 0x02（VLANDatagramVersion）
1     1     kind        = 0x02（VLANDatagramKind）
2     1     flags       保留，必须为 0
3     1     reserved    保留，必须为 0
4     4     msg_id      uint32；发送端按 (房间, 发送者) 每发送一个 IPv4 包递增（回绕自然处理），同一包全部分片相同
8     2     frag_index  uint16；从 0 起
10    2     frag_count  uint16；1..MaxVLANFragmentCount(4)；frag_index < frag_count
12    4     src_ip      [4]byte；发送成员的租约 IPv4（必须等于内层 IPv4 源地址）
16    8     room_id     [8]byte
24    16    network_id  [16]byte
40    N     chunk       分片数据：一个完整 IPv4 包按顺序切分后的本片字节；每片非空，N ≤ MaxVLANChunkSize(1160)
```

常量：`VLANHeaderSize=40`、`MaxVLANDatagramSize=1200`、`MaxVLANChunkSize=1160`、`MaxVLANFragmentCount=4`、`MaxVLANIPv4PacketSize=1500`、`MinVLANIPv4PacketSize=20`、`VLANDefaultMTU=1400`。

编解码 API：`VLANHeader{Version,Kind,Flags,MsgID,FragIndex,FragCount,SrcIP,RoomID,NetworkID}`；`EncodeVLANDatagram(h, chunk)`、`DecodeVLANDatagram(pkt)`（返回头+分片切片引用）、`FragmentVLAN(h, ipPacket, maxDatagramSize)`。

- `Encode/Decode` 校验：version=2、kind=2、flags=0、reserved=0（解码）；`src_ip` 非零且不是回环/组播/广播/`0.0.0.0/8`；`1≤frag_count≤4`、`frag_index<frag_count`；`room_id`/`network_id` 非零；分片长度 `1..1160`；数据报总长 `≤1200`。违规 → 包装 `ErrInvalidVLANDatagram`。
- `FragmentVLAN`：`h.SrcIP` 必须等于内层 IPv4 源地址；`ipPacket` 须为合法 IPv4 包且长度 20..1500；`maxDatagramSize` 为 `41..1200`（通常取 `min(服务端通告 max_datagram_size, 1200)`，即 576..1200）；按顺序把完整 IPv4 包切分为 `ceil(len/chunkSize)` 片（`chunkSize=maxDatagramSize-40`），分片数 >4 报错（合法 576..1200 下 1500 字节包最多 3 片）；自动规范化 version/kind/flags 与 `frag_index/frag_count`。`msg_id` 由调用方分配。
- `msg_id`：发送端对每个 `(房间, 发送者)` 的每个**新完整 IPv4 包**递增（建议从 1 起）；同一包的所有分片使用同一 `msg_id`。接收方重组键包含 `src_ip`，因此不同发送者使用相同 `msg_id` 不会冲突（测试覆盖）。

### 9.3 分片与重组语义

- 一个完整 IPv4 包（≤`max_packet_size`，默认 1500）在 VLAN 层切为 1..4 个数据报，每个 QUIC DATAGRAM 应用载荷 ≤ `min(1200, 通告 max_datagram_size)`。默认 MTU 1400 → 1400 字节包在 1200 数据报下为 2 片；1500 字节为 2 片（1160+340+40 头）；1160 字节及以下为 1 片；在最小 576 数据报下 1500 字节为 3 片（536×3）。
- **服务端负责重组再转发**：服务端收到客户端分片后，按 `(network_id, room_id, src_ip, msg_id)` 用 `VLANReassembler`（有界：默认最多 64 个未完成包、5 秒超时、最旧淘汰；`VLANReassemblerOptions{MaxInFlight,Timeout}`）重组为完整 IPv4 包，校验 §10 的转发规则，再为**每个目标成员**按服务端 `min(1200, max_datagram_size)` 重新 `FragmentVLAN` 发送（保留 `msg_id`/`src_ip`/`room_id`/`network_id`，重写 `frag_index/frag_count/chunk`）。服务端不转发不完整包；不对 IP 层分片（内层 IPv4 的 MF/offset）做重组/改写（见 §10.1）。
- **客户端接收端同样重组**：`VLANReassembler.Add(pkt, now)` 对每个入向数据报重组；完整包长度必须 20..1500（累计 >1500 立即丢弃条目并报错；完整包 <20 报错）。同一 `msg_id` 分片数不一致 → 丢弃条目并报错；重复分片忽略；超时/淘汰清理。返回值是新分配切片的完整 IPv4 包；调用方再用 `ParseIPv4Packet` 与头部 `SrcIP` 比对。
- 任一分片丢失：该完整包不完整并被超时丢弃（DATAGRAM 不可靠、不重传，上层 IP 协议自行处理）；不得把部分分片交付 TUN/IPC。
- 有界资源：每参与者/每连接未完成重组条目数、单包字节数、分片数均受限；重组失败/超限只丢包不关闭连接。服务端应在租约被释放/踢出/访客降级/房间更新时清理该参与者的未完成重组条目（实现可用带 generation 的桶或空闲清理；契约要求不把旧租约的分片重组后转发）。

## 10. IPv4 包校验与转发语义

### 10.1 `ParseIPv4Packet`（共享）

输入为完整 IPv4 包（L3 TUN 载荷）。校验（失败包装 `ErrInvalidIPv4Packet`，返回 `IPv4PacketInfo`）：

- 长度 `20..1500`；
- `version=4`（IPv6/其他一律拒绝）；`IHL=(pkt[0]&0x0f)*4`，`20≤IHL≤60` 且 `IHL≤len`；总长度字段 ≥ IHL 且**等于实际包长**（不允许截断/尾随）；
- IPv4 首部校验和合法（`IPv4HeaderChecksum` 可用于构造测试包；校验包括 IHL 覆盖的选项字节）；
- 保留标志位（bit 15）不得置位；IP 层分片（MF / fragment offset）**允许**并原样透传（每个 IPv4 分片本身是独立完整 IPv4 包，源/目的地址在每个分片头中）。

`IPv4PacketInfo{IHL, TotalLength, TTL, Protocol, Src, Dst, MoreFragments, FragmentOffset}`；协议号不限制（UDP/TCP/ICMP/IGMP 等均作为不透明 IPv4 载荷透传；覆盖层不生成 ICMP 错误）。

### 10.2 目的分类（`VLANRoomPlan.ClassifyDestination(dst)` / `ClassifyPacket(pkt)`）

| 目的地址 | 类别 | 转发行为 |
|---|---|---|
| `255.255.255.255` | `VLANDestLimitedBroadcast`（受限广播） | 扇出给同房间其他在线持租约参与者（不含发送者） |
| `224.0.0.0/4`（`224.0.0.0`–`239.255.255.255`；含 `224.0.0.251` mDNS、`239.255.255.250` SSDP） | `VLANDestMulticast`（组播） | 同上扇出（不把组播外泄到房间外/公网） |
| 房间子网广播地址（如 `10.42.0.255`） | `VLANDestSubnetBroadcast`（子网定向广播） | 同上扇出 |
| 房间子网内其他单播地址（`网络地址+1..广播地址-1`） | `VLANDestUnicast` | 仅转发给该目的 IP 当前租约持有者（须在线且在同一房间；不含发送者） |
| 房间网络地址、子网外任意单播（含公网/其他私网/其他房间子网）、`0.0.0.0/8`、`240.0.0.0/4`、`127/8`、IPv6 等 | `VLANDestInvalid` | 丢弃（**无出口网关/默认路由**；服务端绝不把包注入自身网络栈或转发到其他网络/房间/互联网） |

### 10.3 发送路径（客户端核心 / helper）

1. helper 从 Wintun 读取一个完整 IPv4 包；数值校验（`ParseIPv4Packet`、长度 ≤ `max_packet_size`）且**内层源 IP == 当前租约 IP**（否则丢弃，不关闭 IPC）；通过 `IPCFrameData` 发给桌面后端。
2. 客户端核心仅在：连接已认证并绑定网络、服务端通告 `"vlan"`、自身持有该房间租约、helper/桌面处于启用状态时发送。构造 `VLANHeader{Version:2,Kind:2,Flags:0,MsgID:递增,SrcIP:租约 IPv4[4],RoomID,NetworkID}`，调用 `FragmentVLAN(header, ipPacket, min(1200, 服务端通告 max_datagram_size))`，按序把各分片作为 QUIC DATAGRAM 载荷发送。无租约/未加入/旧服务端 → 丢弃（不排队到重连后发送旧包）。分片过小/非法不发送。

### 10.4 服务端接收、校验与转发（server-dev 必须强制）

对每个 `kind=2` 的 QUIC DATAGRAM：

1. 帧/头校验：`DecodeVLANDatagram` 全规则；数据报长度 ≤ `min(1200, s.limits.MaxDatagramSize)`；否则静默丢弃。
2. 身份/绑定：数据报来自已认证、已绑定会话；`network_id` 必须为该会话绑定网络（房主须已在本连接绑定该网络；成员为其唯一网络）；`room_id` 必须为该网络现有房间；发送者必须是该房间当前租约持有者（`owner_type`/`owner_id` 由会话身份决定：房主会话为 `host`/零；成员会话为 `member`/member_id）；**外层 `src_ip` 必须等于发送者租约 IPv4**；否则丢弃（不报错、不关闭连接）。
3. 速率与资源：每个发送连接/每房间按通告的 `packets_per_second_per_conn/room` 与 `bytes_per_second_per_conn/room` 令牌桶（burst 建议等于 rate；入向按完整 IPv4 包字节计）；超限丢弃；重组器有界（按发送者/房间隔离，默认 64 未完成、5 秒超时、最旧淘汰；实现应确保单个发送者不能占满全部条目导致其他成员饥饿）。
4. 重组：`VLANReassembler.Add`（键 `network_id,room_id,src_ip,msg_id`）；错误/不完整/超时丢弃；完成得到完整 IPv4 包。
5. 包校验：`ParseIPv4Packet`；长度 ≤ `min(1500, 通告 max_packet_size)`；**内层源 IP 必须等于外层 `src_ip` 且等于发送者当前租约 IP**；源 IP 属于房间子网（租约保证）；否则丢弃。
6. 目的分类与转发（§10.2）：
   - 单播：在**同一房间**租约表中按目的 IP 精确查找目标；目标必须存在、在线（有绑定连接，非发送者）且仍持该租约 → 只向该目标的连接发送（重新分片）；否则丢弃（离线保留租约不缓存/不排队）。
   - 子网广播 / 受限广播 / 组播：向**同一房间**内除发送者外的全部在线持租约参与者的连接各发送一份（重新分片）；扇出仅限该房间，绝不跨房间/跨网络；不向离线租约持有者发送；不把包交给服务端主机网络栈。
   - 无效/子网外单播：丢弃（无网关、无 NAT、无 ICMP 代答、不记录负载）。
7. 保持 TTL/首部/负载字节原样（不 decrement TTL、不重写地址、不修改校验和）；同一包对每个目标的重组/分片字节一致；发送失败/队列满对单个目标丢弃，不影响其他目标与控制流。
8. 租约变化：导出前再次确认发送者仍持租约；若重组期间租约被移除/房间被删除/角色降级/踢出，未完成条目丢弃、已完成包不得再转发；目标集合按发送时在线租约实时确定。

### 10.5 客户端接收与交付

客户端收到服务端 `kind=2` DATAGRAM：解码（无效丢弃）→ `VLANReassembler`（有界）重组 → `ParseIPv4Packet`：

- 外层 `src_ip` 必须等于内层 IPv4 源地址，且源地址 != 本机租约 IP、源地址位于当前房间子网内；
- 目的地址必须是：本机租约 IP（单播）、房间子网广播、`255.255.255.255`、或 `224.0.0.0/4`；否则丢弃；
- 当前必须仍持有对应房间租约且服务端能力有效；房间不匹配/已离开/已停用 → 丢弃；
- 通过后经 IPC `IPCFrameData` 交给 helper（helper 再次验证目的类别与源规则后写入 Wintun，§12）。

客户端不得把在途旧连接/旧租约的包写入新会话的适配器。断线/重连时清理重组缓冲与发送队列；重新取得租约后恢复。

### 10.6 限速/资源限制汇总

| 限制 | 默认 | 硬上限 | 超限行为 |
|---|---|---|---|
| 每网络房间数 | 4 | 4 | 控制请求 `VLAN_ROOM_LIMIT` |
| 每房间租约数（含离线保留） | 64 | 64 | `VLAN_LEASE_LIMIT`（自动池耗尽另有 `VLAN_POOL_EXHAUSTED`） |
| 每连接 VLAN 入向包速率 / 字节速率 | 1000/s / 4 MiB/s | 10000/s / 16 MiB/s | 静默丢弃（不关闭连接、不报错） |
| 每房间 VLAN 入向包速率 / 字节速率 | 5000/s / 32 MiB/s | 50000/s / 64 MiB/s | 静默丢弃 |
| 单 IPv4 包 | ≤1500（默认 MTU 1400） | `max_packet_size` | 超过 `max_packet_size` 丢弃（IP 栈不应发出 >MTU 的包） |
| 单数据报 | ≤1200（或通告更小值，最小 576） | 1200 | 解码/长度校验丢弃 |
| 单包分片数 | ≤4（合法大小下实际 ≤3） | 4 | 丢弃/拒绝 |
| 未完成重组条目 | 64/重组器 | 有界 | 最旧淘汰；5 秒超时丢弃 |
| 每房间扇出目标数 | ≤ 在线持租约成员数-1（≤63） | 64 租约上限 | 仅向在线者发送，受入向限速约束 |

服务端/客户端应使用通告的 `VLANCapability` 执行；客户端发送分片大小不得超过 `min(1200, 服务端通告 max_datagram_size)`。所有数据面违规均**静默丢弃**（丢弃计数可用于日志/诊断，日志不得记录 IPv4 载荷/地址清单原文以外的敏感数据；建议只记录计数/错误码）。

## 11. 客户端核心职责摘要（client-dev 对照）

- 能力：解析 `SERVER_HELLO.capabilities/vlan`；不支持时对外暴露明确“服务端不支持 VLAN/需升级服务端”状态；可用 `CAPABILITY_QUERY` 复核，映射 `UNSUPPORTED_MESSAGE`。
- 控制 API：`VLAN_ROOM_LIST`、`VLAN_ROOM_CREATE/UPDATE/DELETE`（按角色/权限预检，服务端权威）、`VLAN_JOIN`（auto/static）、`VLAN_LEAVE`、`VLAN_LEASE_REQUEST`；成功响应与 `EVENT_VLAN_STATE` 全量替换本地 `VLANState`；缓存自身当前租约（由 owner_type/owner_id 匹配）。
- 生命周期：绑定网络后查询初始状态；角色变化/踢出/网络删除/断线重连/服务端重启后依据快照与事件清理或恢复；租约消失（房间删除/更新校正/离开/降级等）立即停止发送、清重组缓冲并通知桌面对 helper `disable`（或按桌面编排更新租约）；重连 `MEMBER_RESUME`/`NETWORK_OPEN` 后重新查询并恢复。
- 数据通道：提供安全的发送（完整 IPv4 包 → 分片 → DATAGRAM）与接收（DATAGRAM → 过滤/重组/校验 → 完整 IPv4 包回调），非阻塞/有界队列/关闭安全；旧连接关闭清理缓冲；不修改旧 TCP/UDP 端口映射数据面/限流/认证语义。
- 协议细节以 `pkg/protocol` 共享编解码/校验为准（不要复制另一套算法）。

## 12. Windows `GameLinkVlanHelper` 服务与命名管道 IPC 契约

> 本节是扩展（ext-dev）与桌面（gui-dev）之间的接口契约；共享纯 Go 编解码/校验在 `pkg/protocol/vlan_ipc.go`（helper 与桌面后端都导入该包）。真实 Windows 服务/Wintun/UAC/防火墙/休眠行为由扩展/桌面实现与 QA fake/人工清单验证；本契约任务未实跑这些外部环境。

### 12.1 服务、文件与安装约定

- **可执行文件**：`gamelink-vlan-helper.exe`（扩展包根目录，见 [extensions.md](extensions.md) §9）。
- **Windows 服务名**：`GameLinkVlanHelper`（`protocol.VLANServiceName`）；显示名建议 `Game Link VLAN Helper`；启动类型自动（开机自启）；账户 `LocalSystem`（最小必要权限）；二进制路径指向受保护安装目录内 helper 的 `service` 子命令（SCM 入口）。
- **虚拟适配器显示名**：`GameLink VLAN`（`protocol.VLANAdapterName`；Wintun L3 TUN 适配器别名）；MTU 取自 `IPCLeaseConfig.MTU`（通常为能力通告的 `mtu`，默认 1400）；只配置 IPv4 地址/子网掩码/跃点（不设默认网关、不配 DNS、不做 DHCP/IPv6；应禁用适配器 IPv6 绑定以防泄漏）。
- **受保护安装目录**：`%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`（含 `gamelink-vlan-helper.exe`、`wintun.dll`、`extension.json`、`LICENSE`、`THIRD_PARTY_NOTICES.txt` 及可选 `wintun.sys`/`README.txt`）。
- **用户扩展目录**（桌面管理）：`%APPDATA%\GameLink\extensions\virtual-lan\<version>\`（经 `pkg/extmanifest.VerifyVLANPackage` 验证并安全解压的同一包文件）。
- **CLI 子命令**（提权调用）：
  - `gamelink-vlan-helper.exe install --user-sid <SID>`：需管理员（UAC）；幂等安装/更新。校验 SID 合法（`S-1-...`）；从**当前可执行文件所在目录**（已验签的用户扩展目录）复制扩展包文件到 `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`；登记允许的交互用户 SID；注册/更新服务为自动启动、LocalSystem、指向新版本路径；若旧版本服务运行中先停用清理再切换并启动；启动失败返回非零并提示。桌面**不直接写 Program Files 或 SCM**，只通过 UAC 调起本命令。
  - `gamelink-vlan-helper.exe uninstall`：需管理员（UAC）；幂等：停止服务、停用并清理孤儿适配器/防火墙规则、删除服务与安装目录/登记项；不得删除用户扩展目录（由桌面处理）或其他用户文件。
  - `gamelink-vlan-helper.exe service`：SCM 服务入口（由服务控制管理器启动，不接受普通用户交互）。
  - 其它内部/测试子命令（如状态/清理）由扩展实现定义，不得改变上述契约。
- **服务登记项**：`HKLM\SOFTWARE\GameLink\VlanHelper`（或等价受保护位置）：`AllowedUserSid`（字符串 SID，来自 `install --user-sid`）、`InstalledVersion`、`InstallDir`。`uninstall` 清理。
- **UAC 流程**：桌面首次启用扩展、服务版本与已安装扩展版本不一致（更新）、或卸载服务时，以 `runas` 提权调用**已安装/已验签的** helper 对应子命令；用户取消 UAC 视为失败并保持原状态（不清除已验证的用户版本，不谎报成功）。停用不触发 UAC（仅 IPC `disable`，保留服务）。
- **退出/崩溃清理**：管道断开（桌面退出/崩溃）→ helper 立即停用转发、清除适配器 IPv4 配置/路由与防火墙规则，保留服务并等待新连接；服务启动时清理孤儿适配器/规则；卸载时全部清理。幂等。
- **休眠/唤醒与网络变化**：helper 监听电源/网络事件，唤醒后恢复适配器 IPv4 配置/MTU、规则与转发，并以 `EVENT(kind=state)` 上报状态；桌面核心重新协商租约（`VLAN_ROOM_LIST`/事件）后用 `enable`/`update_lease` 下发最新租约。恢复失败进入 `error` 状态并上报 `last_error`，可重新 `enable`。
- **防火墙/网络位置**：启用时把该适配器的网络位置设为专用，添加**仅作用于本房间虚拟子网/适配器**的入站规则（至少含局域网发现：mDNS UDP 5353、SSDP UDP 1900；可含扩展实现支持的游戏发现端口；不开放公网/其他适配器）；停用/退出/卸载时删除本扩展添加的规则；失败需回滚/上报 `FIREWALL_ERROR`（不得静默假装已配置）。具体规则生成/命令实现由扩展任务负责并用 fake 执行器测试。
- **日志**：helper 日志/`IPCEvent(kind=log|error)` 不得包含密钥/凭据/IPv4 载荷；可记录状态迁移、错误码、适配器名、计数、截断的 room/network ID。IPC 错误码 + message 供桌面原样展示/诊断。

### 12.2 命名管道

- 管道全名：`\\.\pipe\GameLinkVlanHelper`（`protocol.VLANIPCPipeName`）。字节模式、双向、本地机器；`PIPE_REJECT_REMOTE_CLIENTS`；建议 `PIPE_TYPE_BYTE | PIPE_READMODE_BYTE | PIPE_WAIT`，实例数 ≥4、输出缓冲 ≥64 KiB。
- **ACL（用户 SID 隔离）**：服务创建管道实例时设置受保护 DACL，仅允许 `NT AUTHORITY\SYSTEM`（完全控制）、`BUILTIN\Administrators`（完全控制）与 `AllowedUserSid` 登记的交互用户 SID（完全控制）；拒绝其他所有用户/组（不包含 Everyone/Authenticated Users）。`AllowedUserSid` 不存在时仅允许 SYSTEM/Administrators（普通用户启用会 Access Denied → 桌面提示需（重新）安装服务并提权 `install --user-sid`）。服务不得仅凭客户端自报 SID 授权；以管道 ACL + 调用者令牌为准。
- 一次只服务一个活动控制会话；新连接完成 `HELLO` 握手时旧会话作废并立即清理其适配器/规则/转发状态（新连接总是从干净 `disabled` 开始）。旧管道断开到新连接前保持 `disabled`。

### 12.3 IPC 帧格式（`pkg/protocol/vlan_ipc.go`）

每帧 = 8 字节头 + 载荷（网络字节序）：

```text
偏移 0  version  uint8  = 1（VLANIPCVersion）
偏移 1  type     uint8  （IPCFrameType）
偏移 2  reserved uint16 = 0
偏移 4  length   uint32 载荷字节数（不含 8 字节头）
偏移 8  payload  [length]byte
```

| `type` | 值 | 方向 | 载荷 | 说明 |
|---|---|---|---|---|
| `IPCFrameHello` | `0x01` | 客户端→helper | JSON `IPCHello` | 首帧 |
| `IPCFrameHelloAck` | `0x02` | helper→客户端 | JSON `IPCHelloAck` | 握手应答（含干净 `IPCStatus`） |
| `IPCFrameRequest` | `0x10` | 客户端→helper | JSON `IPCRequest` | 控制请求（`id` 非零） |
| `IPCFrameResponse` | `0x11` | helper→客户端 | JSON `IPCResponse` | 回显 `id`；成功 `data=IPCStatus` |
| `IPCFrameEvent` | `0x20` | helper→客户端 | JSON `IPCEvent` | 异步 `state`/`log`/`error` |
| `IPCFrameData` | `0x30` | 双向 | 原始完整 IPv4 包 | 20..1500 字节；经 `ParseIPv4Packet` 校验 |

校验（`EncodeIPCFrame`/`DecodeIPCFrame`/`ReadIPCFrame`/`WriteIPCFrame`）：

- 帧头 version 必须 1、reserved 为 0、type 为已知 6 种之一（未知类型 → `ErrInvalidIPCFrame` 并关闭连接）；`length` 必须与实际载荷匹配（`ReadIPCFrame` 按类型在分配前检查上限）。
- `IPCFrameData`：载荷长度 20..1500 且为合法 IPv4 包（`ParseIPv4Packet`）；超限/非法在编解码层拒绝。数据帧无额外头/分片（分片/重组在客户端核心 ↔ 服务端之间，IPC 两侧只交换完整 IPv4 包）。
- 其他帧：JSON 载荷（`json.Valid`），长度 `1..VLANIPCMaxControlPayload(65536)`；事件/控制消息字段校验见下。超限/畸形控制帧 → 关闭连接（协议违规）。`IPCFrameData` 违反编解码层规则（非 IPv4/超限/非法）→ `ErrInvalidIPCFrame`，对端应关闭连接并走断开清理/重连（合法对端不会发送此类帧）。**通过编解码层的合法 IPv4 包**若违反 §12.6 的租约源/目的语义，则在 helper/桌面按包丢弃并计入 `dropped_packets`，不关闭连接；未启用/握手未完成时收到的 DATA 帧静默丢弃。

### 12.4 握手与重连

1. 桌面连接 `\\.\pipe\GameLinkVlanHelper`（若不存在/拒绝访问：服务未安装或 SID 未授权 → 提示 UAC 安装/更新）。
2. 客户端在 `VLANIPCHandshakeTimeout = 5s` 内发送首帧 `IPCFrameHello`：`IPCHello{version:1, client_version:"0.2.5", client_pid?:...}`。首帧不是 HELLO、版本不符、超时、JSON 非法 → helper 关闭连接。客户端收到非 `HELLO_ACK` 首帧或版本不符 → 关闭并报明确错误（helper 版本不兼容，需要更新扩展/桌面）。
3. helper 以 `IPCFrameHelloAck` 应答：`IPCHelloAck{version:1, helper_version:"1.0.0", service_name:"GameLinkVlanHelper", status:IPCStatus(disabled)}`。`status.State` 必须为 `"disabled"`（新连接前已清理）。
4. 握手后客户端发 `IPCFrameRequest`（`id` 非零、连接内唯一递增）与 `IPCFrameData`；helper 按到达顺序处理，回 `IPCFrameResponse{id, ok:true, data:IPCStatus}` 或 `{id, ok:false, error:{code,message}}`，并可随时发 `IPCFrameEvent`。未知 `op`：`ok:false, error.code="UNSUPPORTED_OP"`。响应与事件共用管道写方向须串行化；`id` 未命中/重复由实现校验（建议 `BAD_REQUEST`）。
5. 重连：管道断开后 helper 立即回到 `disabled`；桌面重连后重新握手并 `enable`（幂等全量配置）。桌面重新协商租约后 `update_lease`；服务重启/桌面重启/休眠恢复均按此流程。

### 12.5 控制消息 JSON（Go 类型见 `pkg/protocol/vlan_ipc.go`）

`IPCHello`：`{"version":1,"client_version":"0.2.5","client_pid":1234}`（`client_version` 为桌面应用版本；1..32 字节安全版本字符）。

`IPCHelloAck`：`{"version":1,"helper_version":"1.0.0","service_name":"GameLinkVlanHelper","status":{...}}`。

`IPCLeaseConfig`（`enable`/`update_lease` 的 `config`）：

```json
{
  "network_id": "<32 hex>",
  "room_id": "<16 hex>",
  "ip": "10.42.0.150",
  "prefix_len": 24,
  "subnet": "10.42.0.0/24",
  "mtu": 1400
}
```

校验（`IPCLeaseConfig.Validate` → `ErrInvalidIPCConfig`）：`network_id`/`room_id` 非零；`mtu` 576..1400；`prefix_len` 16..29；`subnet` 为规范 IPv4 CIDR、前缀长度与 `prefix_len` 一致、位于 RFC1918 私网；`ip` 为规范 IPv4、在子网内且不是网络地址/广播地址。配置必须来自服务端权威 `VLANState` 中调用者当前租约与房间，不得由 helper/桌面自造。

`IPCOptions`：`{"discovery_firewall": true|false}`（指针语义：省略=保持当前；默认 `true`，启用时添加发现入站规则）。

`IPCRequest`：

```json
{"id":1,"op":"enable","config":{...},"options":{"discovery_firewall":true}}
```

| `op` | 必填 | 行为 |
|---|---|---|
| `enable` | `config` 必填、`options` 可选 | 未启用：创建/打开适配器、配置 IPv4/掩码/MTU、网络位置、防火墙规则、开始转发；已启用：按新配置重新应用（租约/房间变化）；幂等；成功返回最终 `IPCStatus` |
| `disable` | 无（不得带 config/options） | 停用转发、清除适配器 IPv4 配置/路由与防火墙规则，保留服务；幂等；成功返回 `IPCStatus(state=disabled)` |
| `update_lease` | `config` 必填、`options` 可选；要求当前 `enabled` | 原子更新租约/IP/子网/MTU/房间并重建规则；未启用 → `NOT_ENABLED`；成功返回 `IPCStatus` |
| `configure` | `options` 必填；不得带 config；要求当前 `enabled` | 仅更新运行选项（发现规则）；未启用 → `NOT_ENABLED`；成功返回 `IPCStatus` |
| `status` | 无 | 任意时刻返回 `IPCStatus` |
| `ping` | 无 | 任意时刻成功返回 `IPCStatus`（保活/探活） |

`IPCRequest.Validate()` 校验字段组合（`ErrInvalidIPCRequest`/`ErrInvalidIPCConfig`）；未知 op 返回 `UNSUPPORTED_OP`（先 `ValidIPCOp` 预判）。`enable/update_lease/configure` 失败时必须回滚到不转发状态（`state="error"` 或 `"disabled"`，`last_error` 说明；不得留下半配置适配器/规则），响应 `ok:false` 带 `IPCError{code,message}`。错误码：`BAD_REQUEST`、`UNSUPPORTED_OP`、`NOT_ENABLED`、`INVALID_CONFIG`、`ADAPTER_ERROR`（Wintun 失败）、`FIREWALL_ERROR`、`INTERNAL`。

`IPCResponse`：`{"id":7,"ok":true,"data":IPCStatus}` 或 `{"id":7,"ok":false,"error":{"code":"NOT_ENABLED","message":"..."}}`。`DecodeStatus()` 在成功时解析并校验状态，失败返回 `*IPCError`。

`IPCStatus`：

```json
{
  "state": "enabled",
  "enabled": true,
  "adapter_name": "GameLink VLAN",
  "network_id": "<32 hex>",
  "room_id": "<16 hex>",
  "ip": "10.42.0.150",
  "prefix_len": 24,
  "subnet": "10.42.0.0/24",
  "mtu": 1400,
  "discovery_firewall": true,
  "firewall_rules": 4,
  "packet_stats": {"from_tun_packets":0,"from_tun_bytes":0,"to_tun_packets":0,"to_tun_bytes":0,"dropped_packets":0},
  "updated_at": 1800000000
}
```

- `state` ∈ `disabled` / `enabled` / `error`；`enabled == (state=="enabled")`。`state="error"` 时 `last_error` 必填（`IPCError{code,message?}`）。启用状态必须携带合法租约字段（`IPCLeaseConfig.Validate` 通过）。`firewall_rules` 为当前扩展添加的规则数（≥0）；`packet_stats` 为累计计数（`from_tun_*` Wintun→IPC、`to_tun_*` IPC→Wintun、`dropped_packets` 校验失败/未启用/队列满丢弃）。`updated_at` Unix 秒可选。

`IPCEvent`（`IPCFrameEvent` 载荷）：`kind` ∈ `"state"`（`status` 必填，状态变化如休眠恢复/适配器异常）、`"log"`（`level` ∈ `debug|info|warn|error`、可选 `code`、`message`；无 `status`）、`"error"`（`code` 必填、`message`；无 `status`）。`message` ≤ `VLANIPCMaxLogMessageBytes=4096` 字节；不得含密钥/凭据/IPv4 载荷。

### 12.6 数据帧方向规则（helper 强制）

- **helper → 桌面**（`IPCFrameData`，来自 Wintun 的完整 IPv4 包）：编解码层 `ParseIPv4Packet` 通过（否则协议错误）；语义校验：长度 ≤ 当前 `max_packet_size`；**源 IP == 当前租约 IP**；否则丢弃并计入 `dropped_packets`。仅 `state=enabled` 时发送。`FromTun*` 计数。
- **桌面 → helper**（`IPCFrameData`，待写入 Wintun 的完整 IPv4 包）：编解码层 `ParseIPv4Packet` 通过（否则协议错误）；语义校验：目的地址按当前租约的子网规划（仅需子网/掩码与租约，不需要池）必须是：本机租约 IP（单播）、房间子网广播、`255.255.255.255`、或 `224.0.0.0/4`；源 IP 位于房间子网内且 != 本机租约 IP；否则丢弃并计入 `dropped_packets`。仅 `state=enabled` 时写入 Wintun；禁用状态静默丢弃。`ToTun*` 计数。
- 队列满/背压：丢弃数据包（不可靠覆盖层），不阻塞控制消息/响应；数据帧和控制帧在同一管道复用，按帧头 type 分派。
- 不得把收到的包注入主机真实网卡/回环/默认路由；Wintun 适配器不设置网关/DNS，不启用 IPv6/DHCP，不转发非房间地址。

## 13. 安全边界与已知限制（须如实披露）

- 服务端终止 QUIC/TLS，可见 VLAN IPv4 明文中继内容（与现有中继同一信任模型）；不提供端到端加密。服务端/helper 日志不得记录载荷/密钥/凭据。
- 覆盖层是 IPv4 私网 L3 覆盖：无 IPv6、无 L2/ARP 桥接、无 DHCP、无默认网关/出口、无 NAT/ICMP 代答；访问互联网请用正常网卡。部分依赖广播/组播发现（mDNS/SSDP）的游戏/应用在 Windows 防火墙/网络位置配置正确且房间内其他成员在线时可工作；实际效果取决于对端应用与网络环境。
- 数据面基于 QUIC DATAGRAM：不保证送达/顺序，分片包丢一片即整包丢弃；高丢包网络下大包/发现流量可能丢失，由上层协议重试。
- 租约持久保留且无过期：离线成员占用的 IP 不会被重新分配，直到其主动离开、被踢、降级访客、房间/网络被删除或房间配置更新使其不合法；管理员可通过删除/更新房间或踢出/调整角色回收地址。
- 全局单房间：同一参与者（含房主）同一时刻只能加入一个房间；切换房间必须先 `VLAN_LEAVE` 再 `VLAN_JOIN`。
- 未实现/未实跑（本契约任务）：真实 Wintun 适配器/驱动加载、Windows 服务 `GameLinkVlanHelper` 的 SCM 行为、UAC 安装/更新/卸载、防火墙/网络位置生效、真实双机单播/广播/mDNS/SSDP 发现、休眠恢复、旧服务端/旧客户端实机互通。这些由 `server-vlan-v025`、`client-vlan-core-v025`、`vlan-helper-windows-v025`、`desktop-extension-v025`、`qa-v025` 实现/测试；**在真实环境运行并记录证据前一律标注 NOT RUN**，不得写成已通过。
