# Game Link v0.2（gamelink/2）契约冻结点与实现要点

> 面向 server-dev / client-dev / gui-dev / qa 的速查。**规范正文以 `docs/protocol.md` 为准**，字段/常量/权限辅助以 `pkg/` 代码与测试为准。
> 冻结基线（t1 / protocol-v2 完成时）：
>
> - `ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`FormatVersion=2`、`CodePrefix="GLI2"`、`ConfigVersion=2`、`StateVersion=2`。
> - 角色枚举：`1` 房主 / `2` 管理员 / `3` 玩家 / `4` 访客（JSON **整数**）。
> - 域分离标签全部 `gamelink/v2/*`（host-key-derive、host-key-id、invite-key、host-auth、member-resume、invite-checksum、device-fingerprint）。
> - 共享包已实现并通过 `pwsh -NoProfile -File scripts/go.ps1 test ./pkg/... -count=1`、`vet ./pkg/...`、gofmt。
> - 旧 `server/`、`client/`、`cmd/*`、`desktop/`、`tests/` 尚未迁移，**在各自任务完成前根模块全量 build/test 会失败**，这是预期；各自只改自己目录，发现共享契约缺口先报告 architect/captain，不要私改 `pkg/`。

---

## 1. 共享包改动清单（已冻结）

| 文件 | 内容 |
|---|---|
| `pkg/protocol/version.go` | 版本/ALPN/协议/名称常量；`MaxNicknameWidth=16`、`MaxNicknameBytes=128`、`PlayerTunnelQuota=2`、`MaxInviteRecordsPerNetwork=128`、`HelloRoleHost/Member`。 |
| `pkg/protocol/roles.go` | `Role` 与常量、`String/Valid/IsMember`；`OwnerType*`、`LockLevel*`、`InviteStatus*`、`InviteReason*`、`InviteTTL*Seconds`；权限辅助函数（见 §4）。 |
| `pkg/protocol/nickname.go` | `NormalizeNickname`、`ValidateNickname`、`ValidNickname`、`NicknameWidth`、`ErrInvalidNickname`。 |
| `pkg/protocol/errors.go` | v2 `Code*`、`ConnErr*`（`ConnErrNetworkDeleted`）、`RelayErr*`（0x2001–0x200C，含 `OwnerOffline/TunnelDisabled/TunnelLocked/QuotaDisabled/GuestRetained/NetworkDeleted`）。 |
| `pkg/protocol/types.go` | v2 请求/事件枚举（`NETWORK_*`、`PROFILE_UPDATE`、`MEMBER_SET_ROLE`、`INVITE_*`、`TUNNEL_*`、`EVENT_*`）。 |
| `pkg/protocol/messages.go` | 全部请求/响应/事件/公共类型（`NetworkState`/`HostState`/`Member`/`Tunnel`/`TunnelLock`/`InviteRecord` 等）；`Tunnel.Routable(ownerOnline)`、`Tunnel.Locked()`。 |
| `pkg/protocol/ids.go` | 新增 `InviteID`、`DeviceFingerprintHash`；`InviteKey.Hash()` 改用 v2 标签。 |
| `pkg/protocol/keys.go` | 全部域标签 v2；`HashDeviceFingerprint(parts ...string)`（`SHA-256("gamelink/v2/device-fingerprint\n" || Σ uint32_be(len)||part)`）。 |
| `pkg/protocol/limits.go` | 新 `Limits` 字段（`max_networks`、`max_tunnels_per_network`、`max_members_per_network`、`max_relay_streams_per_conn/owner`、`max_udp_flows_per_conn`、`max_udp_routes_per_owner`、`max_control_payload`、`max_datagram_size`、`udp_flow_idle_seconds`）；默认 `max_control_payload=131072`，范围 65536..1048576（硬上限 1 MiB）。 |
| `pkg/protocol/frame.go` | 帧格式未变；`MaxControlPayload=1<<20`（硬上限），`MaxPreAuthPayload=4096`、`MaxStreamPreamblePayload=1024` 未变。 |
| `pkg/protocol/datagram.go` | 40 字节头布局未变；`DatagramVersion=2`；多所有者逐跳 flow_id/route_id 语义；`FragmentUDP`/`Reassembler` 未变。 |
| `pkg/protocol/validate.go` | `ValidName`/`ValidProtocol`/`ValidPort`；`ValidateTunnelParams(...)`、`Tunnel.ValidateParams()`、`ErrInvalidTunnel`（替代旧 `Service.Validate`/`ErrInvalidService`）。 |
| `pkg/invite/invite.go` | `GLI2`（payload 0x02 + v2 checksum 域）；`TTLPlayer=600s`；`ExpiryFromSeconds`、`ValidTTLSeconds`；`GLI1` → `ErrUnsupportedVersion`。 |
| `pkg/config/server.go` | `ConfigVersion=2`；`RateLimits` 改 `datagrams_per_second_per_network`、`relay_bytes_per_second_per_network`；v1 配置报版本错误。 |
| `pkg/config/client.go` | `ClientConfig.Version=2`、全局 `Nickname`；`NetworkProfile` 新字段（`device_name`、`member_id`、`member_role`、`fingerprint_hash`、`tunnels`、`own_invite`）；`TunnelProfile`、`InviteProfile`；`ClientSecrets` 语义更新。 |
| `pkg/config/state.go` | **新增**：`ServerState` v2 schema、`PersistedNetwork/Member/InviteRecord/BannedFingerprint`、`ToRecord(now)`、`ParseServerState`/`LoadServerState`/`SaveServerState`、`ErrUnsupportedStateVersion`/`ErrInvalidState`；v1 状态拒绝。 |
| `pkg/transport/transport.go` | ALPN 随 `protocol.ALPN`；`ClientQUICConfig().MaxIncomingStreams = HardMaxRelayStreamsPerOwner+4`；`ServerQUICConfig(limits)` 用 `limits.MaxRelayStreamsPerConn+4`；文档注释更新。 |

删除了 v1 专用类型/常量（`RoomState`、`Service`、`RoomOpen/Close`、`TypeRoom*`、`CodeRoom*`、`RelayErrHostOffline/RoomClosed`、旧 `RoleHost="host"` 字符串角色、`ErrInvalidService` 等）。不要在新代码里引用。

---

## 2. 默认值与硬上限（`protocol.DefaultLimits` / `config.DefaultRateLimits`）

| 项 | 默认 | 硬上限/范围 |
|---|---|---|
| `max_networks` | 16 | 64 |
| `max_tunnels_per_network` | **32（沿用）** | 128 |
| `max_members_per_network` | 32 | 256 |
| `max_relay_streams_per_conn`（请求者并发 TCP 流） | 128 | 1024 |
| `max_relay_streams_per_owner`（所有者入站并发 TCP 流） | 1024 | 4096 |
| `max_udp_flows_per_conn`（请求者 flow） | 64 | 1024 |
| `max_udp_routes_per_owner`（所有者路由） | 2048 | 8192 |
| `max_control_payload` | 131072（128 KiB） | 65536..1048576 |
| `max_datagram_size` | 1200 | 576..1200 |
| `udp_flow_idle_seconds` | 60 | 5..600 |
| `PlayerTunnelQuota` | 2（协议常量，非 Limits） | — |
| `MaxInviteRecordsPerNetwork` | 128（协议常量） | — |
| 昵称宽度/字节 | 16 列 / 128 UTF-8 字节 | 协议常量 |
| 名称字节（网络/隧道/设备） | 96 | 协议常量 |
| 邀请 TTL 秒 | 房主/管理员 `0,86400,259200,604800`；玩家 `600` | 协议/邀请常量 |
| 限速默认 | 连接/IP 32；尝试/IP 20/s；认证失败/IP 10/min；join/IP 20/min；控制请求/连接 50/s；中继打开/连接 50/s；数据报/连接 1000/s；数据报/网络 5000/s；中继字节/网络 32 MiB/s | 全为正 |
| QUIC | 握手 5s / 空闲 30s / 保活 10s / AuthTimeout 15s（推荐）；客户端入站流 4100 | `pkg/transport` |

完整说明：`docs/protocol.md` §3.3、§11。

---

## 3. 消息速查（请求 → 响应 `data` / 副作用）

所有控制请求/响应字段见 `pkg/protocol/messages.go`。带 `network_id` 的请求统一先做绑定检查（房主须已在本连接 `CREATE/OPEN`；成员须本网络）。除 `NETWORK_CREATE`/`OPEN` 外，**成功响应若是状态变更类均为 `NetworkData`（最新快照）**，并可能伴随广播事件（含发给操作者自己的；按 `revision` 幂等应用）。

| 请求（值） | 调用者 | 关键请求字段 | 成功 `data` | 主要错误码 |
|---|---|---|---|---|
| `HELLO` 0x01 | 未认证 | `protocol`(2), `client_name/client_version/platform/role`(提示) | `ServerHelloData{protocol:2,nonce,server_time,limits}` | `UNSUPPORTED_VERSION` |
| `HOST_AUTH` 0x02 | 未认证 | `signature`（v2 host-auth 域） | `HostAuthData{server_time,host_key_id}` | `UNAUTHORIZED`、`ALREADY_AUTHENTICATED` |
| `MEMBER_JOIN` 0x03 | 未认证 | `network_id, invite_key, device_public_key, fingerprint_hash, device_name, nickname?` | `MemberAuthData{member_id, role:4, network}` | `NETWORK_NOT_FOUND`、`DEVICE_BANNED`、`INVITE_INVALID`、`INVITE_EXPIRED`、`FINGERPRINT_IN_USE`、`MEMBER_LIMIT`、`BAD_REQUEST` |
| `MEMBER_RESUME` 0x04 | 未认证 | `network_id, member_id, fingerprint_hash, signature`（v2 member-resume 域） | `MemberAuthData{member_id, role(2/3/4), network}` | `NETWORK_NOT_FOUND`、`DEVICE_BANNED`、`MEMBER_NOT_FOUND`、`FINGERPRINT_MISMATCH`、`UNAUTHORIZED` |
| `NETWORK_CREATE` 0x05 | 房主 | `network_id, name, device_name, nickname?` | `NetworkData` | `NETWORK_EXISTS`、`NETWORK_LIMIT`、`FORBIDDEN`、`BAD_REQUEST` |
| `NETWORK_OPEN` 0x06 | 房主 | `network_id, device_name, nickname?, name?` | `NetworkData` | `NETWORK_NOT_FOUND`、`FORBIDDEN`、`BAD_REQUEST` |
| `NETWORK_DELETE` 0x07 | 房主 | `network_id` | `NetworkDeleteData{network_id}` | `NETWORK_NOT_FOUND`、`FORBIDDEN` |
| `NETWORK_GET` 0x08 | 房主/成员 | `network_id` | `NetworkData` | `NETWORK_NOT_FOUND`（房主未绑定）、`FORBIDDEN`（成员跨网络） |
| `PROFILE_UPDATE` 0x09 | 房主/成员 | `network_id, nickname, device_name?`（`device_name` 空=保持） | `NetworkData` | `BAD_REQUEST`、`FORBIDDEN`、`NETWORK_NOT_FOUND` |
| `MEMBER_SET_ROLE` 0x0A | 房主/管理员 | `network_id, member_id, role(2/3/4)` | `NetworkData` | `MEMBER_NOT_FOUND`、`FORBIDDEN`、`BAD_REQUEST` |
| `MEMBER_KICK` 0x0B | 房主/管理员 | `network_id, member_id` | `NetworkData` | `MEMBER_NOT_FOUND`、`FORBIDDEN`、`BAD_REQUEST` |
| `INVITE_CREATE` 0x0C | 房主/管理员/玩家 | `network_id, key_hash(=InviteKey.Hash()), ttl_seconds` | `InviteData{invite}` | `FORBIDDEN`(访客)、`INVITE_TTL_INVALID`、`INVITE_CONFLICT`、`BAD_REQUEST` |
| `INVITE_REVOKE` 0x0D | 按可见范围 | `network_id, invite_id` | `InviteData{invite}` | `INVITE_NOT_FOUND`、`FORBIDDEN`、`INVITE_NOT_ACTIVE`、`BAD_REQUEST` |
| `INVITE_LIST` 0x0E | 所有角色（过滤） | `network_id` | `InviteListData{invites:[]}` | `NETWORK_NOT_FOUND`、`FORBIDDEN` |
| `TUNNEL_CREATE` 0x0F | 房主/管理员/玩家 | `network_id, service_id, name, protocol, local_port, external_port` | `NetworkData` | `FORBIDDEN`(访客)、`TUNNEL_EXISTS`、`TUNNEL_LIMIT`、`QUOTA_EXCEEDED`、`PORT_CONFLICT`、`BAD_REQUEST` |
| `TUNNEL_UPDATE` 0x10 | 所有者 | `network_id, service_id, name, protocol, local_port, external_port` | `NetworkData` | `TUNNEL_NOT_FOUND`、`FORBIDDEN`、`TUNNEL_RETAINED`、`PORT_CONFLICT`、`BAD_REQUEST` |
| `TUNNEL_SET_ENABLED` 0x11 | 所有者 | `network_id, service_id, enabled` | `NetworkData` | `TUNNEL_NOT_FOUND`、`FORBIDDEN`、`TUNNEL_RETAINED`、`TUNNEL_LOCKED`、`QUOTA_EXCEEDED` |
| `TUNNEL_DELETE` 0x12 | 所有者/房主/管理员按权限 | `network_id, service_id` | `NetworkData` | `TUNNEL_NOT_FOUND`、`FORBIDDEN` |
| `TUNNEL_LOCK` 0x13 | 房主/管理员 | `network_id, service_id` | `NetworkData` | `TUNNEL_NOT_FOUND`、`FORBIDDEN`（含管理员对 host 级锁或目标角色不符） |
| `TUNNEL_UNLOCK` 0x14 | 房主/管理员 | `network_id, service_id` | `NetworkData` | `TUNNEL_NOT_FOUND`、`FORBIDDEN`、`TUNNEL_NOT_LOCKED` |
| `PING` 0x1F | 任意阶段 | `client_time?` | `PingData{server_time}` | 仅限流 |

**事件**：`EVENT_NETWORK_STATE`(0x41, `{network}` / `NetworkStateEvent`)；`EVENT_KICKED`(0x42, `{network_id,member_id,reason}`)；`EVENT_GOING_AWAY`(0x44, `{reason,reconnect_after_ms}`)；`EVENT_NETWORK_DELETED`(0x45, `{network_id,reason}`)；`EVENT_HOST_PRESENCE`(0x46, `{network_id,host_online,revision}`)；`EVENT_INVITE_STATE`(0x47, `{network_id,invites:[...]}` 按接收者过滤的全量)。

**中继**：`STREAM_HELLO`(0xC0) 类型不变、JSON `{network_id,service_id,protocol:"tcp"}`，请求者→服务端 与 服务端→隧道所有者 同格式；UDP 头 40 字节不变、`version=2`。

---

## 4. 权限辅助（`pkg/protocol/roles.go`，server 与 client 共用）

```go
RoleHost=1, RoleAdmin=2, RolePlayer=3, RoleGuest=4   // Role 为 uint8，JSON 整数
InviteTTLAllowed(role, ttlSeconds) bool              // host/admin {0,86400,259200,604800}; player only 600
CanCreateNetwork(role)                               // host only
CanCreateInvite(role)                                // host/admin/player
CanCreateTunnel(role)                                // host/admin/player
CanEditTunnel(actor, isOwner)                        // owner && actor in {host,admin,player}（访客保留不可改）
CanManageRole(actor, targetCurrent, newRole)         // host: 任意成员→2/3/4; admin: player↔guest only
CanKickMember(actor, targetCurrent)                  // host: any member; admin: player/guest
CanSeeInvite(actorRole, actorMemberID, rec, inviterExists, inviterCurrentRole) bool // 列表过滤与撤销鉴权共用
CanDeleteTunnel(actor, isOwner, targetOwnerRole)     // owner 始终; host 任意; admin: player/guest 所有
CanLockTunnel(actor, targetOwnerRole)                // host: admin/player 所有; admin: player 所有
CanUnlockLevel(actor, level)                         // host: admin+host; admin: admin only
ValidLockLevel(level)                                // "admin"|"host"
```

`CanSeeInvite` 的 `inviterExists/inviterCurrentRole`：成员邀请者在当前 `members` 中存在/当前角色；房主记录视为 `true, RoleHost`；被踢出者为 `false, 0`。`CanSeeInvite` 返回 true 即列表可见、`INVITE_REVOKE` 允许（撤销时再检查存储状态 `active`）。`CanDeleteTunnel` 的 `targetOwnerRole`：房主自有隧道传 `RoleHost`；成员自有隧道传该成员当前角色。`TUNNEL_LOCK`/`UNLOCK` 不传 owner 自己作为特例，按上表。

---

## 5. 校验顺序速查（服务端按此实现，qa 按此断言）

- **通用前置**：绑定/认证/角色（§4.6）→ 字段零值/格式（`BAD_REQUEST`，TTL 用 `INVITE_TTL_INVALID`）→ 查找（`*_NOT_FOUND`/`NETWORK_NOT_FOUND`）→ 权限（`FORBIDDEN`）→ 业务冲突（`TUNNEL_EXISTS`/`TUNNEL_LIMIT`/`QUOTA_EXCEEDED`/`PORT_CONFLICT`/`INVITE_CONFLICT`/`INVITE_NOT_ACTIVE`/`TUNNEL_LOCKED`/`TUNNEL_NOT_LOCKED`/`TUNNEL_RETAINED`）。细节见 `docs/protocol.md` 各请求小节。
- `MEMBER_JOIN`：限流 → 字段（含昵称规范化校验）→ 网络存在 → **指纹拉黑 `DEVICE_BANNED`** → 邀请记录 active/邀请者当前角色有效/TTL 一致（`INVITE_INVALID`）→ 未过期（`INVITE_EXPIRED`）→ 指纹已绑定（`FINGERPRINT_IN_USE`）→ 成员上限（`MEMBER_LIMIT`）→ 创建**访客**。
- `MEMBER_RESUME`：限流 → 字段 → 网络存在 → 指纹拉黑（`DEVICE_BANNED`）→ 成员存在（`MEMBER_NOT_FOUND`）→ 指纹一致（`FINGERPRINT_MISMATCH`）→ 签名（`UNAUTHORIZED`）→ 接管并绑定。
- `MEMBER_SET_ROLE`：绑定 → `role ∈ {2,3,4}` 且 `member_id` 非零（`BAD_REQUEST`）→ 成员存在 → `CanManageRole`（`FORBIDDEN`）→ 同角色 no-op → 角色变更 + 邀请 `invalid/role_changed` + 隧道标记重算 + 回收不可路由流/路由 + revision++/事件 → 响应快照。
- `MEMBER_KICK`：绑定 → 字段非零 → 成员存在 → `CanKickMember` → 原子{记录删除、指纹加入封禁集合、删除其全部隧道、其所有 active 邀请→`invalid/inviter_removed`、回收资源、revision++、过滤后的邀请事件、对在线目标 `EVENT_KICKED` 后 `ConnErrKicked` 关闭} → 响应快照。
- `INVITE_CREATE`：绑定 → 角色（访客 `FORBIDDEN`）→ `key_hash` 非零（`BAD_REQUEST`）、TTL（`INVITE_TTL_INVALID`）→ key_hash 全记录去重（`INVITE_CONFLICT`）→ 旧 active 置 `replaced`、建新 active、超 128 淘汰最旧终态 → 过滤 `EVENT_INVITE_STATE` 给各在线会话 → 响应 `InviteData`。
- `INVITE_REVOKE`：绑定 → `invite_id` 非零 → 查找（`INVITE_NOT_FOUND`）→ `CanSeeInvite`（`FORBIDDEN`）→ 存储 status 必须 `active`（`INVITE_NOT_ACTIVE`；已过期但存储 active 可撤销→`revoked`）→ 置 `revoked` → 事件 → 响应。
- `TUNNEL_CREATE`：绑定 → 角色 → 参数 → `TUNNEL_EXISTS` → `TUNNEL_LIMIT` → 玩家 `QUOTA_EXCEEDED` → `PORT_CONFLICT` → 创建（enabled=true，online=true）。
- `TUNNEL_UPDATE`：绑定/字段 → `TUNNEL_NOT_FOUND` → 所有者（`FORBIDDEN`）→ 角色非访客（`TUNNEL_RETAINED`）→ 参数 → `PORT_CONFLICT`（排除自身）→ 相同参数 no-op → 更新参数/回收流路由/revision++。
- `TUNNEL_SET_ENABLED`：绑定/字段 → `TUNNEL_NOT_FOUND` → 所有者（`FORBIDDEN`）→ 所有者当前为访客/`guest_retained` → 无论 true/false 一律 `TUNNEL_RETAINED`（仅可删除）；否则启用时 `TUNNEL_LOCKED` > `QUOTA_EXCEEDED`，停用总允许；同值 no-op。
- `TUNNEL_DELETE`：绑定/字段 → `TUNNEL_NOT_FOUND` → `CanDeleteTunnel` → 删除 + 回收（`RelayErrServiceNotFound`）+ 若成员当前为玩家重算剩余配额 → revision++/广播。
- `TUNNEL_LOCK`：绑定/字段 → 查找 → 角色 host/admin → `CanLockTunnel`（`FORBIDDEN`）→ 既有锁：admin 遇 host 锁 `FORBIDDEN`；同 admin 锁 no-op；host 遇 admin 锁升级为 host 锁；同 host 锁 no-op → 写锁、回收流路由（`RelayErrTunnelLocked`）、revision++（enabled 不变）。
- `TUNNEL_UNLOCK`：绑定/字段 → 查找 → 角色 host/admin → 无锁 `TUNNEL_NOT_LOCKED` → `CanUnlockLevel`（admin 对 host 锁 `FORBIDDEN`）→ 清锁、重算 online、revision++（不恢复旧流）。
- `PROFILE_UPDATE`：绑定 → 规范化昵称/校验、非空设备名校验 → 应用 → 有变化才 revision++/广播（无变化 no-op）。

---

## 6. 关键状态公式（server/client 必须一致）

- `Tunnel.online = ownerOnline && enabled && lock == nil && !quota_disabled && !guest_retained`（`Tunnel.Routable`）。
- `ownerOnline`：`owner_type=="host"` → `host.online`；`owner_type=="member"` → 该成员记录 `online`（仅有在线绑定会话时为 true）。
- 玩家配额排序：自有隧道按 `(created_at DESC, service_id 字符串 DESC)`：名次 0、1 免配额（`quota_disabled=false`）；名次 ≥2 → `quota_disabled=true`。只在成员当前角色为玩家时适用；管理员/房主均为 false。
- 访客保留：成员当前角色为访客 → 其全部自有隧道 `guest_retained=true`、`enabled=false`（强制）、`quota_disabled=false`；锁保留。
- 重算时机：成员角色变更时、该成员的自有隧道被删除后；管理员→玩家/访客→玩家/访客→管理员均按新角色重算。创建时对玩家校验 ≤2（若此前已因降级 >2 则创建被 `QUOTA_EXCEEDED` 拒绝）。
- 降级在线保持：管理员→玩家时最新 2 条不改 `enabled`/`lock`（原本启用的继续在线；已锁/已停用保持离线）；旧超额强制 quota 禁用离线但 `enabled` 原值可保留，数量降到 ≤2 时自动恢复（若 enabled=true、无锁、非访客、所有者在线）。
- 修改影响力：任何使隧道由可路由→不可路由的状态变化必须**立即**回收该 `service_id` 全部活动 TCP 流（请求者重置 §6.5 对应码）与 UDP 路由。
- 邀请失效：任何**实际**角色变更 → 目标自己的 active 邀请 → `invalid/role_changed`；踢出 → 目标作为邀请者的所有 active 邀请 → `invalid/inviter_removed`。访客无邀请权限。
- `revision`：仅 `NetworkState` 可见字段变化 +1；邀请记录变化不进入快照/不递增 revision，只发 `EVENT_INVITE_STATE`。

---

## 7. server-dev 实现要点

1. **会话模型**：连接状态 `preAuth → host | member`；`host` 会话维护 `map[NetworkID]*hostBinding`；`member` 会话绑定单个 `{networkID, memberID}`。成员角色每次请求从成员记录读取当前值（不要缓存）。旧 `room` 概念全部替换为持久化网络。
2. **乐观看待断线**：连接关闭钩子遍历所指派：成员离线（记录保留、online=false、隧道/路由回收、revision++/广播）；房主离线（每个绑定网络 `host.online=false`、房主隧道离线/路由回收、成员与成员隧道保留、revision++、快照+`EVENT_HOST_PRESENCE`）。切勿因房主断开删除网络。
3. **持久化**：直接使用 `config.ServerState` 模型 + `LoadServerState`/`SaveServerState`（或等价原子写）。启动：`state_file==""` 空状态；否则文件不存在→空；存在→Load（v1/非法 → 记录明确错误并拒绝启动，绝不覆盖旧文件）。加载后全部网络/成员/隧道离线（Load 已清 `Tunnel.Online`；在线字段不在持久化结构体中）。每次成功变更在回成功响应前落盘；失败返回 `INTERNAL`。保存前更新持久网络的 `revision/updated_at/隧道 online=false/成员角色/邀请/封禁`。不要用 `SaveServerState` 去覆盖 v1 文件；拒绝启动即可。检查状态校验器的不变量（玩家配额标记、访客保留、锁 actor 约定、邀请 active 唯一/角色一致/key_hash 全记录唯一/expires 一致、历史 ≤128）。
4. **邀请**：只存 `key_hash`；`INVITE_CREATE` 前查全记录去重；替换旧 active（含过期者）→ replaced；超 128 淘汰最旧终态；事件为每会话过滤后的全量列表（用 `CanSeeInvite` + `ToRecord(now)` + 排序）；`INVITE_LIST` 同过滤。`MEMBER_JOIN` 用 `InviteKey.Hash()` 与记录的 `KeyHash.Equal` 常量时间比较；不要记录明文。
5. **指纹/拉黑**：成员记录存 `fingerprint_hash`/`device_public_key`；快照 `Member` 不含它们。封禁集合 `{fingerprint_hash,banned_at,former_member_id,reason}` 持久、网络删除才清、更换邀请码不清（与 v1 不同！）。`MEMBER_JOIN` 先查拉黑再校验邀请；`MEMBER_RESUME` 先查拉黑→成员→指纹一致→签名。踢出原子包含作废邀请、删除隧道、拉黑指纹、断开。
6. **角色/配额**：实现一个统一的 `recomputeMemberTunnelFlags(memberID)`（角色/删除后调用）：按当前角色写 `guest_retained/enabled/quota_disabled/updated_at` 并返回哪些隧道由可路由变不可路由，用于回收流/路由并选重置码。`MEMBER_SET_ROLE` 改角色后调用；`TUNNEL_DELETE`（当所有者是玩家）后调用；`MEMBER_KICK` 直接删隧道无需重算。`TUNNEL_CREATE` 对玩家校验自有数量 <2。`TUNNEL_UPDATE`/`SET_ENABLED`/`DELETE` 以所有者为当前会话（房主→`owner_type=host`，成员→`owner_id=memberID`）。
7. **快照编码**：每次广播按当前状态构造 `NetworkState`（成员排序、隧道排序、空 `[]`、`host.online` 正确、`tunnel.online` 用公式、`host.nickname`/成员 `nickname` 空则省略、`lock` nil 省略）。`revision++` 只在可见变化时；响应与事件可重复发送同 revision，客户端幂等。注意 `encode/json` 会把 `<>&` 转义；帧上限默认 128 KiB 足够默认资源，服务端编码失败（`OKFrame` 返回 error）时不要发出畸形帧——按配置/上限核对（或用 `Encoder.SetEscapeHTML(false)`？协议 JSON 未要求转义策略；但帧长度必须 ≤ 通告 `max_control_payload`；默认已按 Go 默认转义最坏体积预留）。
8. **多所有者中继 TCP**：见 `docs/protocol.md` §6。关键：隧道查找后判定 `tunnel.OwnerType/OwnerID` 得到所有者会话（房主绑定/成员会话）；**若请求者==所有者 → `RelayErrForbidden`**；按 5→8 状态优先级选择重置码；再查所有者在线；并发计数（请求者连接计数器、所有者连接入站计数器）与速率；向所有者连接 `OpenStreamSync` 并写 `STREAM_HELLO`（≤1024）；桥接原始字节（半关闭）；把所有者流的 `*quic.StreamError` 错误码传回请求者流（`CancelWrite(code)`/`CancelRead(code)`）；所有状态变化/断线时按 §6.5 重置并计数减一。不要向成员/房主之外的“请求者”开放额外角色限制：所有已绑定角色都可作请求者。
9. **多所有者中继 UDP**：按 `(network_id,service_id)` 找隧道 → 比较 `route.Owner == 发送连接` 判定方向（不要先按 flow 表猜）：
   - 非所有者发送：校验已绑定网络/隧道为 UDP/非自有/可路由（5→8 静默丢弃）/所有者在线/限速 → 请求者 flow `(conn,network,service,flow_id)` 映射 → 分配 `route_id`（所有者连接内唯一、非零）→ 改写 flow_id → 发往所有者连接；维护双向活动时间。
   - 所有者发送：`flow_id` 即 `route_id`，查本连接路由表且 network/service 匹配 → 改回请求者原始 flow_id → 发往请求者连接；不匹配丢弃（自有隧道自请求也因此被丢弃）。
   - 空闲清扫 `udp_flow_idle_seconds`；状态变化/断线/删除回收；计数：请求者连接活动 flow ≤ `max_udp_flows_per_conn`、所有者连接活动路由 ≤ `max_udp_routes_per_owner`；数据报/链路速率/网络字节速率共用。
10. **事件**：`EVENT_NETWORK_STATE` 广播所有已绑定在线会话（含触发者）；`EVENT_HOST_PRESENCE` 仅 `host.online` 实际翻转（0→1 / 1→0；接管保持 true 不触发）；`EVENT_INVITE_STATE` 每次邀请集合实际变化后按接收者过滤发送；`EVENT_KICKED`/`EVENT_NETWORK_DELETED` 后关闭码；`EVENT_GOING_AWAY`（停机 `"server shutdown"` + `reconnect_after_ms`；接管 `"replaced"`）。`FrameWriter` 串行化每连接控制流写入。
11. **限流/安全**：保留 v1 全部边界（每 IP 连接/握手/认证失败/join 尝试、每连接控制请求、每连接/网络数据报、每网络中继字节、每连接/所有者流与 UDP 上限、帧/前导/数据报长度、常量时间比较、不记录密钥/payload、recover、写截止时间）。默认值/字段名见 §2。`AuthTimeout`、`ServerQUICConfig` 已适配。
12. **旧测试/旧名称清理**：自建 `server/` 内旧 `Room/Service` 测试按新语义重写；`scripts/go.ps1 test ./server/... ./cmd/gamelink-server/... -count=1` 与 build 为验收。

---

## 8. client-dev 实现要点

1. **配置/密钥**：`config.ClientConfig` v2 是初始模型（`Nickname` 全局；`NetworkProfile` 存 `MemberID/MemberRole/FingerprintHash/DeviceName/Tunnels/OwnInvite`）；可按需追加可选字段（客户端前缀变化状态等）。敏感字段只用 `ClientSecrets` 并 DPAPI（非 Windows 测试回退）。`LoadClient` 拒绝 v1 配置。自己邀请明文 `InviteKeys[networkID]` 仅当前 active 自己的码；替换/撤销/过期/角色变访客/被踢/网络删除时清除或轮换。
2. **设备指纹**：Windows 采集稳定分量（MachineGuid + SMBIOS/主板 UUID 等，读取失败的兜底策略自定并文档化）；调用 `protocol.HashDeviceFingerprint(parts...)`；非 Windows 仅测试合成回退；原始分量不落盘/不日志/不上送。加入时保存服务器绑定的 `fingerprint_hash` 到档案；每次启动/连接对比当前计算值——不同即失效该网络本地成员身份（清 `MemberID/MemberRole/FingerprintHash`、移除 `DeviceSeeds[network]`/`InviteKeys[network]`/`OwnInvite`，停重连，提示需新邀请码）。`MEMBER_RESUME` 带 `fingerprint_hash`。被踢/`DEVICE_BANNED`/`ConnErrNetworkDeleted`/网络删除终态：清理并停重连。同指纹同网络只能一个成员；不同网络独立种子/身份。
3. **昵称/设备名**：设备名自动取（Windows 计算机名，失败回退 `Windows-PC-xxxx`，确保 `ValidName`），只读。全局昵称先 `NormalizeNickname` + `ValidateNickname`（函数在 `pkg/protocol`）；变更后对所有网络身份发送 `PROFILE_UPDATE`（房主更新宿主资料、成员更新成员记录）；新建/加入/打开时携带当前昵称；收到快照更新缓存；空昵称回退设备名展示；同名允许。展示规则见协议 §5.9.4（GUI 用后端返回的 nickname/device_name 双层显示）。
4. **加入流程**：`invite.Decode`（`GLI1` → `ErrUnsupportedVersion`，提示旧码不兼容要新码）→ 预检过期仅提示 → 本地档案/设备种子/LoopbackIP → `HELLO{protocol:2}` 检查 `SERVER_HELLO.protocol==2` → `MEMBER_JOIN{network_id,invite_key,device_public_key,fingerprint_hash,device_name,nickname}`；已有有效本地成员记录先 `MEMBER_RESUME{network_id,member_id,fingerprint_hash,signature}`（`SignMemberResume(seed.PrivateKey(), nonce, netID, memberID)`）。失败/关闭处理；`MEMBER_NOT_FOUND` 不静默重入，提示需新邀请（具体 UI 流程自定）。成功保存 `MemberAuthData` 快照与 role；保存成员 `fingerprint_hash`（来自本地计算——入网登记值就是本次上报值）。
5. **房主流程**：`HELLO/HOST_AUTH`（`DeriveHostKeyPair(ParseHostKey(hostKey))`、`SignHostAuth`）→ `NETWORK_CREATE{network_id,name,device_name,nickname}` 或 `NETWORK_OPEN{network_id,device_name,nickname,name?}`（恢复/接管；重复 OPEN 幂等）→ 用快照对账自有登记（服务端已持久恢复；本地差异用 TUNNEL_CREATE/UPDATE/DELETE）→ 接受入站中继 + 为成员隧道建立请求者映射。连接关闭不删除网络；只有显式删除调用 `NETWORK_DELETE`。房主多网络可同一连接管理。
6. **邀请**：房主/管理员提供 1/3/7 日/长期（`ttl_seconds` 0/86400/259200/604800）；玩家固定 600（客户端禁自选，只能刷新/更换）；`INVITE_CREATE{network_id,key_hash:key.Hash(),ttl_seconds}` → 用响应 `InviteRecord.expires_at` + 本地 `InviteKey` + 网络 `ServerAddress/CertFingerprint/NetworkID` 组 `invite.Invite` → `invite.Encode`（`GLI2-...`）；明文/二维码仅本地。替换=再次 `INVITE_CREATE` 新密钥；撤销 `INVITE_REVOKE{invite_id}`；列表/事件缓存按 `EVENT_INVITE_STATE` 全量替换（永不含他人明文/key_hash）。自己的 active 记录消失/变化时更新 `OwnInvite` 与 `InviteKeys`。
7. **隧道**：客户端预检与服务端同规则（`ValidateTunnelParams`、角色、`PlayerTunnelQuota`、总上限、端口唯一、锁/配额/保留状态）；调用对应 `TUNNEL_*`。以快照为准显示状态。所有者可编辑参数/启停/删除自己的（访客保留时仅删除；服务端对访客保留隧道的一切 `TUNNEL_SET_ENABLED`/`TUNNEL_UPDATE` 都返回 `TUNNEL_RETAINED`）。托盘批量开关语义见协议 §5.9.13：任一自有非保留隧道 `enabled==true` → 对所有 `enabled==true` 的非保留自有隧道发 `TUNNEL_SET_ENABLED(false)`（被锁定的也可停用；访客保留跳过）；否则对“有资格启用”的自有（角色非访客、非保留、无锁、非配额禁用）发 enabled=true，跳过不可启用者；逐项结果以服务端响应/事件为准，不绕过锁/配额。Manager 需暴露真实退出（释放连接/监听/goroutine）与仅隐藏托盘的区分。
8. **多所有者中继**：见协议 §5.9.10、§6、§7。实现要点：
   - 对每个已绑定网络连接，从快照得到 `ownTunnels`（房主会话 `owner_type=="host"`；成员会话 `owner_id==自身 MemberID`）与 `remoteOnline`（非自有且 `online==true`）。
   - 所有者路径：对 `ownTunnels` 保存本地登记（`ServiceID, Protocol, LocalPort, Enabled`；来自本地配置/创建响应）；接受服务端发起的双向流（`conn.AcceptStream`）：读 `STREAM_HELLO`（≤1024），校验 `network_id` 为本会话网络、`service_id` 属于 `ownTunnels` 且 `protocol=="tcp"`，拨号 `127.0.0.1:<本地 LocalPort>`；失败/未知按错误码 reset；双向桥接、半关闭、错误传播。UDP：统一接收循环按 `(network_id,service_id)` 是否自有分流到所有者重组/转发路径；回复用收到的 `route_id` 原样回显。
   - 请求者路径：仅对 `remoteOnline` 在 `LoopbackIP:ExternalPort` 监听 TCP/UDP；本地 TCP 接受后打开流写 `STREAM_HELLO`（`protocol:"tcp"`）→ 桥接；流 reset 时按 `quic.StreamError` 错误码关闭本地连接并记录原因。UDP 请求者 flow 表 `(service_id, local_source)` → `flow_id/msg_id/Reassembler`；收到 `(network_id,service_id)` 非自有的数据报按请求者 flow 分组重组并发回 `local_source`。快照变化时同步监听：非自有在线才映射；自有/离线/删除/参数变化撤旧映射；不得映射自有隧道。`ClientQUICConfig()` 已允许 4100 入站流。
   - 同一连接可同时收发请求/所有者数据报；按快照将入站数据报分流（自有→所有者路径；非自有→请求者路径）；发往自有隧道的数据报只来自所有者回复路径（route_id）；不向自有隧道发请求者流/流前导（防止自请求）。
   - 断线清理该连接全部监听/本地 TCP/UDP/所有者 socket 与 goroutine；重连后按新快照重建。
9. **事件/重连**：快照按 revision 应用；role 变化更新能力；`EVENT_HOST_PRESENCE` 可用于房主上下线提示；`EVENT_KICKED`/`ConnErrKicked`、`EVENT_NETWORK_DELETED`/`ConnErrNetworkDeleted`、`DEVICE_BANNED`、指纹变化为终态不自动重连；普通断开退避重连（0.1/0.5 起乘 2 上限 10s+抖动，自定但合理）；`EVENT_GOING_AWAY{replaced}` 旧连接不重连；`EVENT_GOING_AWAY{server shutdown}` 重连恢复。
10. **CLI/API**：按任务书更新 CLI（角色/成员管理/邀请创建列表撤销/资料/隧道 CRUD/启停/锁定/解锁/删除/删除网络等）及给 gui-dev 的稳定 API（建议在 `docs/client-v2-api.md` 或消息中交付；不要改 `desktop/`）。CLI 版本建议 2.0.0（与 architect/captain 约定后写入文档）。
11. 测试与联调：自建 `client/` 旧 v1 测试重写；与 server-dev 实际跑通 `scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1` + build；验收涵盖指纹变化失效、角色、邀请生命周期、自建隧道锁/配额/保留、多所有者 TCP/UDP、房主离线成员隧道、昵称同步、托盘 toggle 语义、重启恢复。

---

## 9. gui-dev 所用数据映射（来自快照/事件）

- **成员列表**：`NetworkState.members[]`（role 2/3/4、nickname、device_name、online、joined_at、last_seen_at）；房主用 `NetworkState.host`（role=1、nickname、device_name、online）；`members` 不含房主，UI 自行把 host 放在列表首位。展示：`nickname != "" ? nickname : device_name` 为主，昵称为主时下方小字 `device_name`；设备名只读。角色标签：1 房主 / 2 管理员 / 3 玩家 / 4 访客。
- **权限 UI**（用 `pkg/protocol` 同规则或后端导出的权限快照）：房主可改任意非房主角色（2/3/4）、踢任意成员、删除任意隧道、锁定管理员/玩家隧道、解锁任意锁、创建网络/邀请；管理员可改玩家↔访客、踢玩家/访客、查看/撤销自己+玩家/访客邀请、锁定/删除玩家隧道、删除访客保留隧道、解锁 admin 级锁、创建自己的邀请（1/3/7/never）；玩家：自建至多 2 条、启停/编辑/删除自有、固定 600s 自己的邀请、查看/撤销仅自己的记录、可访问任意非自有在线隧道；访客：无建隧道/邀请入口，保留隧道仅删除，可访问在线隧道。**不要给管理员提供管理管理员/房主或授予管理员的入口**。
- **邀请 UI**：自己的 active 邀请通过 `INVITE_CREATE` 生成/刷新（房主/管理员可选 1/3/7 日/长期；玩家固定 10 分钟无时长选择）；本地 `InviteKeys` + `InviteRecord.expires_at` 编码 `GLI2` 文本/二维码，只展示自己的；记录列表来自 `InviteListData`/`EVENT_INVITE_STATE`，按权限已过滤（`inviter_type/inviter_id/inviter_role/ttl_seconds/expires_at/created_at/status/invalid_reason`），展示创建者（用当前 members/host 资料），状态 active/replaced/revoked/expired/invalid（中文：有效/已替换/已撤销/已过期/已失效）；撤销仅对 active；过期可由 `expires_at` 本地推导。永不展示他人明文/哈希。
- **隧道 UI**：`tunnels[]` 字段：所有者（host 或 `owner_id` 对应成员，按昵称/设备名显示）、`protocol/local_port/external_port/enabled/lock{level,actor_id,actor_role,locked_at}/quota_disabled/guest_retained/online`。展示状态：`online==true` 在线可用；`lock.level=="admin"` 管理员锁定（actor_id 对应管理员）；`lock.level=="host"` 房主锁定；`quota_disabled` 配额禁用；`guest_retained` 访客保留；`enabled==false` 所有者停用；`enabled==true` 且无锁/无配额/非保留但 `online==false` → 所有者离线（房主离线或成员离线）。操作按钮按角色/所有权/状态显示/置灰（参考权限辅助）；错误码映射中文提示（`PORT_CONFLICT` 外部端口冲突、`QUOTA_EXCEEDED` 玩家配额 2 条上限、`TUNNEL_LOCKED` 被锁定、`TUNNEL_RETAINED` 访客保留仅可删除等）。
- **全局昵称/托盘/关闭偏好**：全局昵称由后端保存并同步；托盘菜单“开启所有隧道/关闭所有隧道”由后端 Manager 状态决定文案（任一自有非保留隧道 `enabled==true` → 显示“关闭所有隧道”；否则“开启所有隧道”；无自有/有资格隧道时合理置灰）；只操作自有非访客保留隧道，不绕过锁定/配额/保留。关闭偏好（每次询问/最小化到托盘/直接退出，默认每次询问；弹窗默认焦点“最小化到托盘”；“不再询问”记住本次选择）由 desktop 持久化于 `desktop.json`，最小化到托盘=保持进程与连接/隧道，直接退出/关闭客户端/托盘退出=真实退出 `Manager.Close`。GUI 不直接改协议/共享包。

---

## 10. qa 对照点 / 测试向量

- 已固化测试向量（`pkg/` 单测与 `docs/protocol.md` §10 同步）：
  - `GLI2` 已知答案（`relay.example.com:443`、指纹 01..20、network `a0..af`、key 40..5f、expires 1800000000）→ `GLI2-yekzr-...-f9c13-y`（见协议 §10.4）。
  - `HashDeviceFingerprint("gamelink-test/machine-guid","00112233-4455-6677-8899-aabbccddeeff")` → `1751e6f2e5229e3c77600d9231b81f1b44375bd3bf9cec78519d47396ebff5db`。
  - `InviteKey(40..5f).Hash()` → `c469ab7de8d6d72caf8250d830f554d2ec5ec6b495be04e0169628331eb6986f`。
  - 合成 host key raw 01..20 → `glhost_yrbygbyfyadoonekbcgy4doxnyetrrawnwmbqgy3depta8e6dhoy`，`host_key_id=2cd2bb913640d2ce`，`host_pub=de46e969...c5cd`。
- 现有 `pkg/...` 单测覆盖：角色枚举/权限矩阵（全组合）、TTL 策略、昵称宽度（CJK/全角/emoji/ZWJ/VS16/组合/控制字符/字节上限）、InviteKey/Hash/GLI2 编解码/旧版拒绝、Host/成员签名域、指纹哈希、Limits/RateLimits、全部消息/响应/事件往返与 JSON golden、UDP 头 v2/分片重组、state v2 校验/拒绝/原子读写/排序/配额不变量、transport ALPN/QUIC、zbase32。
- 独立 QA 需覆盖的行为清单见任务书 t6 与协议 §5.6.8、§6.5、§9.2/9.3；旧版不兼容断言：`invite.Decode("GLI1-...")`→`ErrUnsupportedVersion`；`LoadServerState`/`ParseServerState` v1→`ErrUnsupportedStateVersion`；`LoadServer/LoadClient` v1→版本错误；旧 ALPN 握手失败（`transport_test` 已有 `TestQUICDialRejectsWrongALPN` 模式）。
- 测试/联调注意：`pkg/config.ServerState.Validate` 是严格的（玩家配额/访客保留标记必须与角色一致、锁 actor 约定、active 邀请唯一/角色一致/邀请者存在、key_hash 全记录唯一、expires==created+ttl）；server 持久化前请按该不变量维护状态，否则 `SaveServerState` 会报错（这也是防漂移的一层保障）。若认为某不变量过严，先报告 architect 而不是绕过校验。

---

## 11. 已知未决/协调约定

- **CLI 版本号**：协议包无 CLI 版本常量；建议 server 0.2.0、desktop 0.2.0、CLI `2.0.0`（或与 architect/captain 统一为 0.2.0）。请 client-dev 在交付说明中明确，docs-dev 写入文档。
- **`HELLO.protocol`**：客户端应发送 `2`；服务端 `HelloRequest.Protocol` 非 0 且 ≠2 → `UNSUPPORTED_VERSION`；`SERVER_HELLO.protocol` 必须为 2。旧 `gamelink/1` 客户端在 ALPN 失败，无应用层回退。
- **`max_control_payload` 提升**：v2 默认 128 KiB、硬上限 1 MiB、最小 65536（原因见协议 §3.3）；不要沿用 v1 的 65536 硬上限。`MaxControlPayload` 在 `frame.go`。
- **旧 `host_public_key`/建房密钥**：v2 派生标签为 `gamelink/v2/host-key-derive`；旧 v0.1.x 配置被 `version` 拒绝，需重新 `init`（新建房密钥/证书/公钥）；旧 `glhost_` 字符串仍可被 v2 `ParseHostKey` 解析但派生不同密钥，不用于旧配置。docs-dev 在升级说明中写明“不保留旧配置/旧密钥，重新 init”。
- **邀请历史淘汰**：超 128 条时只淘汰最旧终态记录（`(created_at, invite_id)` 升序），active 永不淘汰；这是协议行为，qa 可据此验证。
- **单次操作使用同一 `now`**：`INVITE_CREATE` 的 `created_at` 与 `expires_at = created_at + ttl_seconds` 必须用同一个服务端秒值（否则 `ServerState.Validate` 会报 expires 不一致）；建议每请求/每个状态变更事件捕获一次 `now`，统一写入 `updated_at`/`last_seen_at`/`invalidated_at`/`locked_at`。`ttl_seconds==0` 时 `expires_at` 必须为 0。
- **没有 `NETWORK_CLOSE` 请求**：房主“关闭客户端/退出”只是断开 QUIC 连接（服务端置 `host.online=false`，网络持久保留）；只有显式 `NETWORK_DELETE` 才删除网络。成员断开/恢复同理不删除成员记录（踢出除外）。
- **门禁**：t1 验收命令 `pwsh -NoProfile -File scripts/go.ps1 test ./pkg/... -count=1`、`gofmt -l pkg` 为空、`vet ./pkg/...` 通过。共享契约如需变更（尤其字段名/默认值/错误码/权限辅助），由 architect（当前任务 owner）更新 `pkg/`、测试、`docs/protocol.md` 与本文件，并通知 captain 与各 owner；不要各自私改。

---

## 12. v0.2.5 增补：可选扩展 / VLAN（协议仍为 gamelink/2，不升版本）

> 规范正文：[protocol.md](protocol.md) §15、[virtual-lan.md](virtual-lan.md)、[extensions.md](extensions.md)。本节只是实现速查；旧 v0.2.4 冻结基线（§1–§11）全部不变。VLAN 为**可选能力**：旧服务端不支持时客户端可识别；新服务端不改变旧客户端行为。本增补由 `vlan-protocol-contract`（t1）落地共享包与文档；服务端/客户端/helper/桌面实现与真实环境验证由后续任务完成。

### 12.1 共享包新增/改动清单

| 文件 | 内容 |
|---|---|
| `pkg/protocol/vlan.go` | `CapabilityVLAN="vlan"`、`VLANCapabilityVersion=1`、模式/默认与硬上限常量；`VLANRoomID`；`VLANCapability`/`DefaultVLANCapability`/`Validate`；`DefaultCapabilities`/`HasCapability`；角色辅助 `CanManageVLANRooms`/`CanJoinVLAN`/`CanLeaveVLAN`；`VLANRoomConfig`/`VLANRoomPlan`/`ParseVLANRoomPlan`/`ValidateVLANRoomConfig`/`ParseVLANIPv4`；`VLANRoom`/`VLANLease`/`VLANState` 及 `Validate`；`ValidateVLANLease`/`MatchesRoom`/`SortVLANRooms`/`SortVLANLeases`；`ErrInvalidVLANRoom`/`ErrVLANInvalidSubnet`/`ErrVLANInvalidRange`/`ErrInvalidVLANLease`/`ErrInvalidVLANState`。 |
| `pkg/protocol/vlan_messages.go` | `CapabilityQueryRequest`、`CapabilityData`、`VLANRoomListRequest`、`VLANRoomCreateRequest`、`VLANRoomUpdateRequest`、`VLANRoomDeleteRequest`、`VLANJoinRequest`、`VLANLeaveRequest`、`VLANLeaseRequest`、`VLANStateEvent`（=`VLANState` 别名）；`Config()` 辅助。 |
| `pkg/protocol/messages.go` | `HelloRequest.Capabilities`（可选）；`ServerHelloData.Capabilities`、`ServerHelloData.VLAN *VLANCapability`（可选，旧服务端省略）。既有字段/JSON 形状不变。 |
| `pkg/protocol/types.go` | 新请求 `TypeCapabilityQuery=0x20`、`TypeVLANRoomList=0x21`、`TypeVLANRoomCreate=0x22`、`TypeVLANRoomUpdate=0x23`、`TypeVLANRoomDelete=0x24`、`TypeVLANJoin=0x25`、`TypeVLANLeave=0x26`、`TypeVLANLeaseRequest=0x27`；新事件 `TypeEventVLANState=0x48`；`String()` 名称（响应自动 `RESPONSE_*`）。 |
| `pkg/protocol/errors.go` | 新 `CodeVLAN*`：`VLAN_UNSUPPORTED`、`VLAN_ROOM_NOT_FOUND`、`VLAN_ROOM_LIMIT`、`VLAN_ROOM_NAME_CONFLICT`、`VLAN_SUBNET_CONFLICT`、`VLAN_INVALID_SUBNET`、`VLAN_INVALID_RANGE`、`VLAN_NOT_JOINED`、`VLAN_ALREADY_JOINED`、`VLAN_POOL_EXHAUSTED`、`VLAN_LEASE_LIMIT`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`。既有错误码不变。 |
| `pkg/protocol/datagram.go` | `DatagramKindVLAN=2`、`PeekDatagramKind(pkt)`；UDP 数据报布局/`DatagramHeader`/`DecodeDatagram`/`FragmentUDP`/`Reassembler` 语义不变（仍只接受 kind=1）。 |
| `pkg/protocol/vlan_datagram.go` | `VLANDatagramVersion=2`、`VLANDatagramKind=2`、`VLANHeaderSize=40`、`MaxVLANDatagramSize=1200`、`MaxVLANChunkSize=1160`、`DefaultVLANReassemblyMaxInFlight=64`、`DefaultVLANReassemblyTimeout=5s`；`VLANHeader`/`EncodeVLANDatagram`/`DecodeVLANDatagram`/`FragmentVLAN`；`VLANReassemblerOptions`/`VLANReassembler`（`Add`/`InFlight`）；`ErrInvalidVLANDatagram`。 |
| `pkg/protocol/vlan_ipv4.go` | `IPv4PacketInfo`/`ParseIPv4Packet`/`IPv4HeaderChecksum`/`ErrInvalidIPv4Packet`；`VLANDestinationKind`（invalid/unicast/subnet_broadcast/limited_broadcast/multicast）；`VLANRoomPlan.ClassifyDestination`/`ClassifyPacket`。 |
| `pkg/protocol/vlan_ipc.go` | IPC 常量（`VLANIPCPipeName`、`VLANServiceName`、`VLANAdapterName`、`VLANHelperExecutable`、版本/上限/超时、`IPCOp*`/`IPCState*`/`IPCEventKind*`/`IPCLogLevel*`/`IPCCode*`）；`IPCFrameType`（Hello=0x01/HelloAck=0x02/Request=0x10/Response=0x11/Event=0x20/Data=0x30）、`IPCFrame`；`EncodeIPCFrame`/`DecodeIPCFrame`/`ReadIPCFrame`/`WriteIPCFrame`；`IPCHello`/`IPCHelloAck`/`IPCLeaseConfig`/`IPCOptions`/`IPCRequest`/`IPCError`/`IPCResponse`（`DecodeStatus`）/`IPCPacketStats`/`IPCStatus`/`IPCEvent` 及 `Validate`；`ParseIPCHello`/`ParseIPCHelloAck`/`ParseIPCRequest`/`ParseIPCResponse`/`ParseIPCEvent`/`ValidIPCOp`/`IPCMarshal`/`IPCDecodeJSON`；`ErrInvalidIPCFrame`/`ErrInvalidIPCRequest`/`ErrInvalidIPCConfig`/`ErrInvalidIPCMessage`。 |
| `pkg/config/state.go` | `PersistedNetwork.VLAN *PersistedVLAN`（`json:"vlan,omitempty"`）；`PersistedVLAN{Rooms []protocol.VLANRoom, Leases []protocol.VLANLease}`；clone/canonicalize（排序、空省略）/validate（房间/租约/角色/全局单房间）。`ServerState`/旧状态/既有字段语义不变。 |
| `pkg/extmanifest/`（**新增包**） | `extmanifest.go`、`canonical.go`、`package.go`、`official_key.go` + 测试：官方清单规范化/Ed25519 验签/semver/包 SHA-256/zip 结构/`extension.json` 元数据校验与常量。官方公钥常量 `OfficialPublicKeyHex` 目前为空串（由 `extension-release-pipeline` 填入生产公钥）；空时 `VerifyOfficial` 返回 `ErrNoOfficialKey`。 |
| `docs/virtual-lan.md`、`docs/extensions.md`（**新增**） | VLAN 协议/数据面/IPC/服务与持久化技术契约；官方扩展框架/清单/包/安装/发布契约。 |
| `docs/protocol.md`、`docs/protocol-v2-notes.md` | 增补 §15 / 本节；既有冻结基线章节保持原语义。 |

### 12.2 消息速查（新增）

| 请求（值 → 响应） | 调用者 | 请求字段（除 `id`） | 成功 `data` | 主要错误码 |
|---|---|---|---|---|
| `CAPABILITY_QUERY` 0x20→0xA0 | 已认证（不要求绑定） | — | `CapabilityData{capabilities:["vlan"],vlan:VLANCapability}` | 旧服务端 `UNSUPPORTED_MESSAGE`；可选 `VLAN_UNSUPPORTED` |
| `VLAN_ROOM_LIST` 0x21→0xA1 | 任意已绑定（含访客只读） | `network_id` | `VLANState` | 绑定错误、`BAD_REQUEST` |
| `VLAN_ROOM_CREATE` 0x22→0xA2 | 房主/管理员 | `network_id,name,subnet,pool_start,pool_end,static_start?,static_end?` | `VLANState` | `FORBIDDEN`、`VLAN_ROOM_LIMIT`、`VLAN_ROOM_NAME_CONFLICT`、`VLAN_SUBNET_CONFLICT`、`VLAN_INVALID_SUBNET`、`VLAN_INVALID_RANGE` |
| `VLAN_ROOM_UPDATE` 0x23→0xA3 | 房主/管理员 | 同上 + `room_id`（全量替换） | `VLANState`（校正后） | 同上 + `VLAN_ROOM_NOT_FOUND` |
| `VLAN_ROOM_DELETE` 0x24→0xA4 | 房主/管理员 | `network_id,room_id` | `VLANState` | `FORBIDDEN`、`VLAN_ROOM_NOT_FOUND` |
| `VLAN_JOIN` 0x25→0xA5 | 房主/管理员/玩家 | `network_id,room_id,mode("auto"｜"static"),requested_ip?` | `VLANState`（含租约） | `FORBIDDEN`（访客）、`VLAN_ROOM_NOT_FOUND`、`VLAN_ALREADY_JOINED`、`VLAN_LEASE_LIMIT`、`VLAN_POOL_EXHAUSTED`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`、`BAD_REQUEST` |
| `VLAN_LEAVE` 0x26→0xA6 | 任意已绑定角色（含访客） | `network_id,room_id` | `VLANState` | 幂等成功（无租约 no-op；房间不存在也成功） |
| `VLAN_LEASE_REQUEST` 0x27→0xA7 | 当前在该房间有租约的非访客 | `network_id,room_id,mode,requested_ip?` | `VLANState` | `FORBIDDEN`、`VLAN_NOT_JOINED`、`VLAN_POOL_EXHAUSTED`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`、`BAD_REQUEST` |
| 事件 `EVENT_VLAN_STATE` 0x48 | S→C 仅通告 `"vlan"` 的已绑定在线会话 | 载荷=`VLANState{network_id,rooms[],leases[]}` | 全量快照，无 revision | — |

关键语义（详见 [virtual-lan.md](virtual-lan.md) §5/§7）：同一参与者 `(owner_type, owner_id)` 跨全部网络全局只能加入一个房间；已在其他房间 JOIN → `VLAN_ALREADY_JOINED`（先 LEAVE）；同房间相同租约重复 JOIN 幂等成功、不同 mode/IP → `VLAN_ALREADY_JOINED`（改用 `VLAN_LEASE_REQUEST`）；`auto` 选自动池最低空闲地址（含离线保留占用）；`static` 须在静态允许范围（配置了静态范围=该闭区间；未配置=可用主机范围减自动池）；租约无 TTL、断线保留/重连恢复/重启恢复；释放仅：LEAVE、房间删除、房间更新校正、降级访客、踢出、网络删除/状态清理。访客不可加入/持有租约；房主/管理员可管理且可加入；玩家仅可加入/离开/变更自己租约。

### 12.3 默认值/硬上限与数据面速查

| 项 | 默认 | 硬上限/范围 |
|---|---|---|
| `max_rooms_per_network` | 4 | 4（`HardMaxVLANRoomsPerNetwork`） |
| `max_leases_per_room` | 64 | 64（`HardMaxVLANLeasesPerRoom`） |
| `mtu` | 1400 | 576..1400 |
| `max_packet_size`（单个 IPv4 包） | 1500 | 576..1500 |
| `max_datagram_size`（VLAN QUIC DATAGRAM 含 40 字节头） | 1200 | 576..1200（且 = `min(1200, limits.max_datagram_size)`） |
| `max_fragments` | 4 | 1..4；`(max_datagram_size-40)*max_fragments ≥ max_packet_size` |
| 每连接包/字节速率 | 1000/s、4 MiB/s | 10000/s、16 MiB/s |
| 每房间包/字节速率 | 5000/s、32 MiB/s | 50000/s、64 MiB/s |
| 房间子网 | RFC1918 私网、规范 CIDR、`/16../29`、同网络不重叠 | `VLANMinPrefixLen=16`、`VLANMaxPrefixLen=29` |
| 自动/静态范围 | 可用主机范围内闭区间，不含网络/广播地址，静态与自动池不重叠 | — |
| 未完成重组 | 64/重组器、5 秒超时、最旧淘汰 | `DefaultVLANReassemblyMaxInFlight`/`Timeout` |
| 全量 `VLANState` 最坏 JSON | 4 房间×64 租约 ≈ 62 KiB | < 65536（`max_control_payload` 最小值） |

数据面（[virtual-lan.md](virtual-lan.md) §9–§10）：同一 QUIC 连接 DATAGRAM 按 `pkt[1]` 分用（1=既有 UDP 中继，2=VLAN）；VLAN 头 40 字节 `version=0x02 kind=0x02 flags reserved msg_id frag_index frag_count src_ip[4] room_id[8] network_id[16] chunk`；包按 `max_datagram_size` 切片（1..4 片），**服务端用 `VLANReassembler` 重组为完整 IPv4 包、校验后为每个目标重新分片**；客户端接收同样重组。IPv4 校验 `ParseIPv4Packet`（version 4、IHL、总长=包长、首部校验和、≤1500）；源 IP 必须等于发送者租约与外层 `src_ip`；目的：同房间子网内单播按目的租约定向转发给在线持有者；子网广播/受限广播 `255.255.255.255`/组播 `224.0.0.0/4`（含 `224.0.0.251`、`239.255.255.250`）仅同房间其他在线持租约成员扇出（不回发送者）；子网外/无效/伪造/非成员/未加入/超限静默丢弃。无 IPv6、无出口网关/默认路由、无 DHCP/ARP/L2、不注入服务端主机栈；TTL/首部/负载原样透传。所有超限静默丢弃不关连接；控制请求仍用既有 `RATE_LIMITED`。

### 12.4 持久化速查（`state_file` v2 可选 `vlan`）

- `PersistedNetwork.VLAN *PersistedVLAN{Rooms []protocol.VLANRoom, Leases []protocol.VLANLease}`（`json:"vlan,omitempty"`）。旧状态无 `vlan`/`null` → nil；无房间且无租约 → 保存省略该字段（与 v0.2.4 状态形状相同）。旧 v1 仍拒绝。
- 规范化：`rooms` 按 `(created_at ASC, room_id ASC)`；`leases` 按 `(room_id ASC, IPv4 数值 ASC)`；空写 `[]`；克隆不修改调用方；原子写/0600/属主保留沿用。
- `ServerState.Validate` 追加不变量：房间/租约合法；网络归属一致；`room_id`/名称唯一；同网络子网不重叠；租约属于本网络房间、IP 符合房间规划与模式；同房间 IP/参与者唯一；成员持有者存在且角色为管理员/玩家（访客租约 → 拒绝加载）；`owner_type=host` 时 owner_id 全零；**跨全部网络全局单房间**（房主零 owner 与成员 ID 同键；违反 → `ErrInvalidState`，服务端拒绝启动并保留原文件）。
- 服务端 `buildStateLocked`/`restoreNetwork` 需读写 `vlan`（server-dev）；在线/重组/令牌桶/包计数不持久化。降级警告：v0.2.4 读含 `vlan` 状态会忽略并在下次保存丢弃之，不支持降级保留；回退前备份。

### 12.5 VLAN 数据面帧/IPC/清单速查

- **VLAN DATAGRAM**：`EncodeVLANDatagram(h, chunk)` / `DecodeVLANDatagram(pkt)` / `FragmentVLAN(h, ipPacket, maxDatagramSize)`（`h.SrcIP` 必须=内层 IPv4 源；`maxDatagramSize` 41..1200，通常 `min(1200, 通告 max_datagram_size)`）；`VLANReassembler.Add(pkt, now) (packet, complete, err)` 键 `(network_id, room_id, src_ip, msg_id)`。UDP 旧解码器拒绝 kind=2；VLAN 解码器拒绝 kind=1。
- **IPC**：管道 `\\.\pipe\GameLinkVlanHelper`；帧头 `[version=1,type,reserved=0,length BE32]`；`Hello(0x01)/HelloAck(0x02)/Request(0x10)/Response(0x11)/Event(0x20)/Data(0x30)`；握手 5 秒内 HELLO→HELLO_ACK（`disabled`）；`IPCRequest{id,op,config?,options?}`，`op` ∈ `enable`/`disable`/`update_lease`/`configure`/`status`/`ping`；`IPCResponse{id,ok,data=IPCStatus?,error?}`；`IPCStatus{state,enabled,adapter_name,network_id,room_id,ip,prefix_len,subnet,mtu,discovery_firewall,firewall_rules,packet_stats,last_error?,updated_at?}`；`IPCEvent{kind:state|log|error,...}`。`IPCLeaseConfig{network_id,room_id,ip,prefix_len,subnet,mtu}` 规范校验；DATA 帧载荷=完整 IPv4 包（20..1500，`ParseIPv4Packet`）。helper→桌面源 IP=租约 IP；桌面→helper 目的须为本机租约 IP/子网广播/255.255.255.255/224.0.0.0/4 且源在房间子网内≠本机；禁用/未握手 DATA 静默丢弃；管道断开/崩溃自动停用清理，重连重新握手+`enable`；休眠唤醒恢复并上报 `state` 事件。CLI：`install --user-sid <SID>`、`uninstall`、`service`；服务 `GameLinkVlanHelper`；适配器 `GameLink VLAN`。
- **扩展清单/包**（`pkg/extmanifest`）：官方清单 `https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json`；信封 `{schema:1,algorithm:"ed25519",payload:"<规范 JSON 字符串>",signature:"<128 位小写 hex>"}`；签名输入 `gamelink/ext-manifest/v1\n || payload`；`VerifyOfficial` 用 `OfficialPublicKeyHex`（当前由 t2 填入；空 → `ErrNoOfficialKey`）。Payload `Manifest{schema:1,generated_at,extensions[]}`，`Extension` 字段 `id,name,description,version,release_tag,asset_name,download_url,size,sha256,min_client_version,min_server_version,platforms`；`download_url` 必须=`DownloadURLFor(release_tag,asset_name)`，仅 GitHub `PaperOfDove/GameLink` Releases。v1：`virtual-lan` `1.0.0`、tag `ext-vlan-v1.0.0`、资产 `gamelink-ext-virtual-lan-1.0.0.zip`、最低客户端/服务端 `0.2.5`、平台 `["windows"]`。zip 根普通文件必选 `extension.json`、`gamelink-vlan-helper.exe`、`wintun.dll`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`（可选 `wintun.sys`、`README.txt`）；`extension.json`（`PackageMetadata`）`id/version/min_client_version/min_server_version/platforms` 必须与签名条目一致且 helper/service/wintun 为固定名。下载后 `VerifyPackage`（size+SHA-256）→`VerifyVLANPackage`（zip 布局+元数据）→安全解压原子切换；失败保留旧版本；仅手动安装/更新/卸载；Secret `EXT_VLAN_SIGNING_KEY`（标准 base64 的 32 字节 Ed25519 种子/自洽 64 字节私钥）；私钥不入库/日志。详见 [extensions.md](extensions.md)。

### 12.6 实现/测试边界

- t1 已落地：上述共享包、单测（`pkg/protocol/vlan*_test.go`、`pkg/config/state_vlan_test.go`、`pkg/extmanifest/*_test.go`）、三份技术文档与协议增补。门禁：`pwsh -NoProfile -File scripts/go.ps1 test ./pkg/... -count=1`、`pwsh -NoProfile -File scripts/go.ps1 vet ./pkg/...`、`gofmt -l pkg` 为空、`pwsh -NoProfile -File scripts/go.ps1 build ./...`。
- t1 **不做**：服务端/客户端业务逻辑、helper/Wintun/Windows 服务、desktop、GitHub workflow、生产密钥/清单/Release。t2 已生成生产密钥、把公钥写入 `OfficialPublicKeyHex`（`pkg/extmanifest/official_key.go`）并维护 `extensions/manifest.json`/`extensions/schema`/`extensions/README.md`、`cmd/gamelink-extsign`、`.github/workflows/extension-release.yml` 与本地演练脚本 `scripts/extension-release-local.ps1`；`OfficialPublicKeyHex` 为空时 `VerifyOfficial` 仍按契约返回 `ErrNoOfficialKey`。生产私钥仅存于被忽略的 `.tools/keys/` 与 GitHub Actions Secret `EXT_VLAN_SIGNING_KEY`，实际 Actions/Release 由 captain 在发布阶段执行并核验（未运行前 NOT RUN）。
- 未实跑边界：真实 Wintun/驱动加载、Windows 服务、UAC、防火墙/网络位置、双机单播/广播/mDNS/SSDP、休眠重连、真实 GitHub Actions/Release/在线下载；未运行前一律 NOT RUN。所有共享测试证据仅覆盖类型/编解码/校验/持久化模型/验签/包结构。
