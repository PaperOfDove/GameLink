# Game Link v0.2.6 客户端核心（`client` 包）稳定 API 契约（gamelink/2）

> 面向 gui-dev（桌面 v0.2）与 cmd/gamelink-client。**实现以 `client/` 代码与本文件为准**；协议语义见 `docs/protocol.md`（gamelink/2）。
> 版本：`client.ClientVersion = "2.0.6"`（CLI 同版本；`version`/`--json version`/`--help` 标题同步为 2.0.6，HELLO 上报 `client_name="gamelink-client"`、`client_version="2.0.6"`、`protocol=2`、`capabilities=["vlan"]`；协议仍为 `gamelink/2`、`protocol=2`、`ALPN=gamelink/2`）。
> v0.2.5 新增**官方扩展框架的客户端 VLAN 核心与覆盖层数据通道**（可选能力 `"vlan"`，详见 §20）：服务端能力查询、房间 CRUD、自动/静态 IPv4 租约、全量房间/租约事件同步、断线/重连/角色变化/踢出/网络删除清理、IPv4 覆盖层分片/重组收发与回调解耦；CLI 新增 `vlan` 子命令。既有 `gamelink/2` 消息编号/语义、端口映射数据面/加密/认证/限流、四级角色/邀请/自建隧道/中继、配置 `ClientConfig` v2 / `ClientSecrets` / `state.json` v2 与既有公开 API 签名全部不变；旧服务端（无 `"vlan"` 能力）行为见 §20.3。v0.2.4 的测试可靠性补丁与历史说明保留在 §19（LN-R023-01 已在 `tests/` 修复）；LN-R022-01/LN-R021-01/LN-002 继续继承。
> v0.2.6 是面向外部 Linux 复测 LN-R025-01/02/03 的客户端稳定性补丁（**不改变任何公开 API 签名、协议消息编号/语义、配置/状态格式或错误码取值**，协议仍为 `gamelink/2`；详见 §21）：① LN-R025-01：`client/` 测试夹具 `freePort` 与进程内测试服务端监听端口改由按顶层测试作用域隔离的非临时端口分配器 `clientTestPorts` 分配（TCP/UDP 统一已用集合、真实 bind 探测跳过忙/wildcard、`[20000,29999]`、耗尽明确失败、不长期占位；本地回显 `startTCPEcho`/`startUDPEcho` 的 `:0` 动态端口保留）；② LN-R025-02：客户端新增 `CONNECTION_CLOSE` reason 的 `; code=<API错误码>` 兜底解析（`client/failframe.go`），失败响应帧未送达时 MEMBER_JOIN/MEMBER_RESUME/HOST_AUTH/HELLO 仍按同一 API 错误码分类（`INVITE_INVALID`/`DEVICE_BANNED` 等不再退化为通用 `UNAUTHORIZED`；有帧仍以帧为准；旧服务端无后缀回退不变），并把 `client/` 与 CLI 测试服务端夹具的 `FlushDelay` 恢复生产默认（75ms、`FailCloseGrace` 1s）；③ LN-R025-03：`VLANStatus.Active=true` 的发布与当前连接 relay 数据面的武装（`vlanActive`/重组器）改在同一 Manager 状态锁临界区内原子完成（`armVLANDataPlane`），消除“Active 已可见但首个 QUIC DATAGRAM 在 relay 尚未就绪时被丢弃”的运行时窗口；VLAN 生命周期集成测试增加“连接代次前进 + 在线 + Active”确定性重启屏障与按 UDP 语义的正向送达重试（8s 上限不变，负向/不可靠语义断言保持单次发送）。
> v0.2.3 是面向 LN-R022-01 的客户端稳定性补丁（协议 `gamelink/2`、公开 API 签名、配置/状态格式与角色/权限/中继语义均不变）：修复所有者客户端在重连认证窗口内提前到达的 DATAGRAM/入站 TCP 流被误丢弃/重置的真实运行时竞态（`client/relay_session.go`，详见 §18），并按公开快照强化多所有者 UDP/重启回显测试的同步点与失败诊断；同时同步版本元数据为 Client/CLI 2.0.3 与包/CLI 文案 v0.2.3。该轮客户端范围仅 `client/`、`cmd/gamelink-client/` 与本文件；LN-R021-01（§17）、LN-002（§16）及更早修复全部继承。

## 1. 入口与生命周期

```go
m, err := client.NewManager(client.Options{
    DataDir:   dataDir,     // 默认 %APPDATA%\GameLink（非 Windows 测试回退为 ~/.config/game-link）
    AutoStart: false,       // true = NewManager 立即启动 Enabled 且非终态网络
    // 其余零值用默认：ConnectTimeout 15s、RequestTimeout 15s、ReconnectMinDelay 500ms、ReconnectMaxDelay 10s、
    // UDPIdleGrace 15s、ListenerRetryInterval 2s、EventBuffer 128、Now time.Now
})
defer m.Close()
events := m.Subscribe()     // <-chan client.Event；Unsubscribe(ch) 可取消
```

- **`Manager.Close()` = 真正退出**：停止全部会话、关闭 QUIC 连接、回环监听、TCP 桥接、UDP 套接字，等待 goroutine 退出；幂等/并发安全（后续调用等待首次清理完成）。**绝不发送 `NETWORK_DELETE`**，远端持久化网络/成员/邀请/隧道保留。
- **仅隐藏到托盘 = 不调用任何 Manager 方法**（保持进程、连接、隧道、监听）；GUI 负责窗口隐藏。
- `StopNetwork(id)` 仅停止该网络本地连接（`Enabled=false`、状态 `stopped`）；`RemoveNetwork(id)` 仅移除本机档案；二者与 `Close()` 都不删除远端网络。只有 `DeleteHostNetwork(id)`（房主显式删除）才发送 `NETWORK_DELETE`。
- 数据目录三文件：`config.json`（非敏感 `config.ClientConfig` v2）、`secrets.dat`（Windows DPAPI 密文；非 Windows 测试回退 `secrets.json` 0600）、`state.json`（客户端私有终态标记/回退设备名，version 2）。旧 v1 配置被明确拒绝；旧 DPAPI 密文（v1 entropy）不兼容。
- 只读查询（`Status/Statuses/HostInfo/HostInfos/Nickname/DeviceName/FingerprintHash/TunnelSwitchState/CurrentInvite/Invites/Members/OwnTunnels/Tunnels`）在 Close 后仍可调用；其余返回 `*Error{Code:"CLOSED"}`。

## 2. 错误模型

```go
type Error struct {
    Code string; Message string   // Message 为可直接展示的中文说明（不含密钥/签名/原始指纹）
    RetryAfterMS int; Terminal bool
}
func ErrorCode(err error) string   // 稳定代码；nil→""
func IsTerminal(err error) bool
func ErrorText(code string) string // 代码→中文说明（未知返回 ""）
```

协议 API 错误码直接作为 `Error.Code`：`FORBIDDEN`、`BAD_REQUEST`、`UNAUTHORIZED`、`UNSUPPORTED_VERSION`、`RATE_LIMITED`、`SERVER_BUSY`、`INTERNAL`、`NETWORK_NOT_FOUND`、`NETWORK_EXISTS`、`NETWORK_LIMIT`、`MEMBER_NOT_FOUND`、`MEMBER_LIMIT`、`FINGERPRINT_IN_USE`、`FINGERPRINT_MISMATCH`、`DEVICE_BANNED`、`INVITE_INVALID`、`INVITE_EXPIRED`、`INVITE_TTL_INVALID`、`INVITE_CONFLICT`、`INVITE_NOT_FOUND`、`INVITE_NOT_ACTIVE`、`TUNNEL_NOT_FOUND`、`TUNNEL_EXISTS`、`TUNNEL_LIMIT`、`PORT_CONFLICT`、`QUOTA_EXCEEDED`、`TUNNEL_LOCKED`、`TUNNEL_NOT_LOCKED`、`TUNNEL_RETAINED`。

客户端自有代码（`client.ErrCode*` 常量）：`INVALID_ARGUMENT`、`INVALID_NICKNAME`、`HOST_NOT_FOUND`、`HOST_IN_USE`、`HOST_EXISTS`、`NOT_CONNECTED`、`NOT_HOST`、`NOT_MEMBER`、`NO_INVITE`、`NEEDS_INVITE`、`ALREADY_JOINED`、`FINGERPRINT_NOT_CONFIRMED`、`CERT_FINGERPRINT_MISMATCH`（服务器证书固定指纹不符，≠设备指纹）、`FINGERPRINT_CHANGED`（本机设备指纹变化→本地旧身份已作废）、`FINGERPRINT_UNAVAILABLE`、`INVALID_HOST_KEY`、`INVITE_MALFORMED`、`INVITE_CHECKSUM`、`INVITE_VERSION_UNSUPPORTED`（旧 GLI1）、`INVITE_INVALID_ADDRESS`、`KICKED`、`NETWORK_DELETED`、`REPLACED`（被另一客户端接管）、`CONNECTION_LOST`、`SERVER_BUSY`（连接被拒/满）、`SERVER_RESTARTING`、`PROTOCOL_ERROR`、`TIMEOUT`、`CANCELED`、`NETWORK`、`CLOSED`、`INTERNAL`。

所有业务方法返回 `error`，可直接断言 `*client.Error`（`errors.As`）以读取 `Code/Message`。

## 3. 事件（`Subscribe() <-chan Event`）

```go
type Event struct {
    Type EventType; NetworkID string; At int64; Message string
    Status *NetworkStatus           // 事件发生时该网络最新状态（网络已移除时 nil）
    Invites []protocol.InviteRecord // EventInvite 时为全量可见列表（与 Status.Invites 一致）
    Tray *TunnelSwitchInfo          // EventTray 时为最新托盘状态
}
```

`EventType`：`status`（连接态/角色/错误/监听失败/中继重置等运行态变化）、`network`（网络快照更新）、`invite`（可见邀请缓存或自己邀请码变化；全量替换）、`profile`（全局昵称变化）、`tray`（托盘开关状态变化）、`kicked`（成员被踢终态）、`network_deleted`（成员所在网络被删终态 / 房主显式删除成功）、`network_removed`（仅本机移除档案）、`host_presence`（房主上下线提示）、`notice`（如房主对账无法恢复本地隧道登记）。

通道缓冲 `Options.EventBuffer`；满时丢弃最旧事件以保留最新（状态可随时 `Status/Statuses` 取权威值）。GUI 建议订阅 + 轮询 `Statuses()` 双保险。

## 4. 网络状态（`Status(id) (NetworkStatus, bool)` / `Statuses() []NetworkStatus`）

```go
type NetworkStatus struct {
    NetworkID, Name string
    Role       string        // 本地身份类型 "host" | "member"（config.role）
    MyRole     protocol.Role // 当前协议角色 1 房主 / 2 管理员 / 3 玩家 / 4 访客；0=无有效成员身份
    MyMemberID string
    ServerID, ServerAddress, ServerName string // ServerID=规范化地址（与 HostInfo.ServerAddress 一致）
    ServerFingerprint string // 已固定时 64 位 hex；FingerprintPinned bool
    LoopbackIP string
    Enabled    bool          // 档案期望启用（StartNetwork=true / StopNetwork=false；终态时可能仍为 true 但不会自动连）
    State      NetworkState  // "stopped" | "connecting" | "online" | "reconnecting" | "error"
    Connected  bool          // 当前已认证并绑定
    HostOnline bool          // 成员网络：Connected && 快照 host.online（房主离线时成员仍 online，HostOnline=false）
    Terminal   bool          // 终态错误：不会自动重连，需用户处理（重新导入/重试/移除）
    ErrorCode, ErrorMessage, StatusMessage string // StatusMessage：人类可读当前状态/错误
    DeviceName string        // 自动采集的只读设备名（当前值；非用户可编辑）
    HasSnapshot bool; Snapshot protocol.NetworkState // 最近应用快照（按 revision 幂等；离线时保留最后快照）
    Revision uint64          // = Snapshot.Revision（无快照 0）
    Invites []protocol.InviteRecord // 当前角色可见邀请元数据全量（永不含密钥/哈希；已派生过期状态；读取时按当前角色/最新快照过滤，见 §10/§16）
    OwnInvite *OwnInviteInfo // 仅当本地持有自己 active 邀请密钥、服务端确认记录 active 且未过期时非 nil
    Permissions Permissions  // 见 §5
    LastConnectedAt, UpdatedAt int64
    ListenErrors []ListenError   // {Protocol, ExternalPort, Address, Error}：为他人在线隧道建回环监听失败（后台重试）
    RelayErrors []RelayErrorInfo // {ServiceID, Protocol, Code uint64, Text, Message, At}：最近一次中继流重置/本地连接失败
}
```

`State` 语义：`stopped`（未启动/用户停止/停止的网络=offline 展示）、`connecting`（首次连接/认证/打开网络）、`online`（已认证；房主网络已打开、成员已恢复且**初始可见邀请列表已同步并应用**、回环监听已同步；`WaitReady`/`ConnectNetwork`/`ImportInvite` 返回时成员的 `Status().Invites` 已就绪）、`reconnecting`（普通断开/首次失败/成员初始邀请同步失败，按指数退避自动重连）、`error`（终态；`Terminal=true` 或非终态 error；以 `Terminal/ErrorCode` 区分）。

终态 `ErrorCode`：`KICKED`（被踢，同时本地身份/种子/邀请/隧道登记作废）、`DEVICE_BANNED`、`FINGERPRINT_CHANGED`（本机设备指纹变化：本地旧凭据作废；旧服务端记录留待管理员/房主踢出；需要新邀请码）、`FINGERPRINT_MISMATCH`、`MEMBER_NOT_FOUND`、`NETWORK_NOT_FOUND`、`NETWORK_DELETED`（网络被房主删除：本地凭据作废）、`UNAUTHORIZED`、`NEEDS_INVITE`、`REPLACED`（身份被另一客户端接管；保留凭据但不自动重连）、`CERT_FINGERPRINT_MISMATCH`、`UNSUPPORTED_VERSION`、`PROTOCOL_ERROR` 等；终态持久化于 `state.json`，重启后仍显示且 `StartEnabled` 不再自动连接，直到显式 `StartNetwork`（清除终态并重试；无效身份返回 `NEEDS_INVITE`）或重新 `ImportInvite`/`RemoveNetwork`。

`OwnInviteInfo`：`{InviteID, Code（完整 GLI2 文本，仅本地/仅自己）, TTLSeconds, ExpiresAt, CreatedAt, NeverExpires, Expired}`。自己的邀请码明文只在本地密钥存储；替换/撤销/过期/角色变更/降权访客/被踢/网络删除即清除（`OwnInvite=nil`、`CurrentInvite` false）。

### 4.1 `NetworkStatus` 上的便捷判断（与服务端同一套 `protocol` 权限辅助）

```go
st.IsHost() bool; st.ActorRole() protocol.Role; st.ActorMemberID() protocol.MemberID
st.MemberByID(id) (protocol.Member, bool); st.FindMember(raw) (protocol.Member, bool); st.FindTunnel(raw) (protocol.Tunnel, bool)
st.OwnsTunnel(t) bool              // host：owner_type=="host"；member：owner_type=="member" 且 owner_id==自己
st.TunnelOwnerRole(t) protocol.Role
st.InviterExistsRole(rec) (exists bool, role protocol.Role)
st.InviterProfile(rec) (deviceName, nickname string, exists bool) // 邀请者当前资料（房主用快照 Host）
st.CanManageMember(target protocol.Member, newRole protocol.Role) bool // 房主任意→2/3/4；管理员仅玩家↔访客
st.CanKickMember(target protocol.Member) bool       // 房主任意；管理员仅玩家/访客
st.CanEditTunnel(t) bool; st.CanDeleteTunnel(t) bool; st.CanLockTunnel(t) bool; st.CanUnlockTunnel(t) bool
st.CanSetTunnelEnabled(t, enabled bool) bool       // 预检：停用=自有非保留；启用还须无锁且非配额禁用、角色允许
st.CanRevokeInvite(rec) bool                       // 可见范围 且 status=="active"
```

展示规则（协议 §5.9.4）：`nickname != "" ? nickname : device_name` 为主显示；昵称为主时下方小字显示只读 `device_name`；邀请者资料按 `inviter_type/inviter_id` 关联快照 Host/Members/`InviterProfile`。角色标签：1 房主 / 2 管理员 / 3 玩家 / 4 访客。

### 4.2 能力快照 `Permissions`

```go
type Permissions struct {
    Role protocol.Role
    CanCreateInvite bool; AllowedTTLSeconds []int64 // 房主/管理员 [0,86400,259200,604800]；玩家 [600]；访客 nil
    CanManageRoles, CanKickMembers, CanCreateTunnel, CanLockTunnels, CanUnlockTunnels bool
    CanDeleteNetwork bool // 仅本地房主网络
    CanShareInvite bool   // 同 CanCreateInvite
    CanToggleTunnels bool // = TunnelSwitchInfo.CanToggle（仅该网络自有隧道）
}
```

管理员没有管理管理员/房主或授予管理员的入口（`CanManageMember/CanKickMember/CanLockTunnel` 对管理员目标返回 false）；仅所有者能改自己隧道参数/启停；访客保留隧道 `CanEditTunnel=false`、`CanSetTunnelEnabled=false`、`CanDeleteTunnel=true`。

## 5. 托盘批量开关

```go
type TunnelSwitchInfo struct {
    Action string        // 下一次切换将执行："disable" | "enable" | "none"
    WillDisable bool     // 存在任一自有非访客保留且 enabled==true → true（菜单显示“关闭所有隧道”）
    CanToggle bool       // 是否存在可操作项（否则托盘菜单置灰）
    Label string         // "关闭所有隧道" / "开启所有隧道" / ""（不可操作）
    EnabledCount int     // 自有、非访客保留且 enabled==true 的数量（停用目标数）
    EligibleCount int    // 全部停用时，可被启用（非保留、角色非访客、无锁、非配额禁用、当前 enabled==false）的数量
    OwnTunnelCount int   // 已连接网络快照中自有隧道总数（含保留/被锁/配额禁用）
}
func (m *Manager) TunnelSwitchState() TunnelSwitchInfo
func (m *Manager) ToggleAllTunnels(ctx context.Context) (ToggleResult, error)

type ToggleResult struct {
    Action string        // 实际执行："disabled" | "enabled" | "none"
    Items []ToggleItem   // 每个自有隧道一项：{NetworkID, ServiceID, Name, Action:"enabled"|"disabled", Outcome:"ok"|"skipped"|"failed", Code, Message}
    SucceededCount, FailedCount, SkippedCount int
    Tray TunnelSwitchInfo // 操作后的 TunnelSwitchState()
}
```

语义（协议 §5.9.13）：

- 仅统计**已连接且在线**网络的快照中的自有隧道；跨全部网络（房主自有 + 成员自有）。
- 若存在任一自有、非访客保留且 `enabled==true` 的隧道 → 对全部 `enabled==true` 的自有非保留隧道发送 `TUNNEL_SET_ENABLED(false)`（**被锁定的也可停用**；访客保留/已停用 → `skipped`，不发请求）。
- 否则 → 仅对有资格的自有隧道（角色非访客、非 `guest_retained`、`lock==nil`、`!quota_disabled`、当前未启用）发送 `TUNNEL_SET_ENABLED(true)`；被锁/配额禁用/访客保留 → `Outcome:"skipped"` + `Code`（`TUNNEL_LOCKED`/`QUOTA_EXCEEDED`/`TUNNEL_RETAINED`/`ROLE_GUEST`/`ALREADY_*`），**绝不绕过**。
- 逐隧道以服务端响应/快照为准；失败 → `Outcome:"failed"` + `Code/Message`（如 `TUNNEL_LOCKED`、并发/断线错误），部分失败不伪造成全部成功；整体 `error` 仅在客户端已关闭时返回 `CLOSED`。
- `EventTray` 在状态变化时广播；`EventNetwork/EventStatus` 亦可用于刷新菜单。

## 6. 资料（全局昵称 / 只读设备名 / 设备指纹）

```go
func (m *Manager) DeviceName() string       // 自动采集：Windows 计算机名（ActiveComputerName→ComputerName→os.Hostname），
                                            // 清洗失败回退持久化 "Windows-PC-xxxx"；只读
func (m *Manager) Nickname() string         // 全局昵称（空=未设置）
func (m *Manager) SetNickname(raw string) (string, error)
func (m *Manager) FingerprintHash() (string, error) // 当前设备指纹哈希（64 hex，不可逆；诊断/展示；不含原始标识）
```

- `SetNickname`：`NormalizeNickname`（TrimSpace）+ `ValidateNickname`（合法 UTF-8、≤128 字节、≤16 列：CJK/全角/emoji 2、ASCII 1、组合/VS16/ZWJ 不重复计宽；可清空；**允许重复**；非法→`INVALID_NICKNAME`，不修改旧值）。成功保存全局配置并**立即向所有在线网络身份发送 `PROFILE_UPDATE`**（房主=宿主资料；成员=成员资料；携带只读设备名）；离线网络在重连时自动同步（房主 `NETWORK_OPEN` 携带；成员连接后自动发 `PROFILE_UPDATE`）。返回规范化后的昵称；在线同步为 best-effort，失败不阻塞（重连补齐）。
- 设备指纹（Windows）：`MachineGuid`（HKLM\SOFTWARE\Microsoft\Cryptography，64 位视图）+ SMBIOS Type 1 UUID（`GetSystemFirmwareTable('RSMB')` 原始表解析，全零/全 FF/占位文本省略）；两者都不可读时兜底系统卷序列号；仍不可得→`FINGERPRINT_UNAVAILABLE`。用 `protocol.HashDeviceFingerprint("windows/machine-guid:…","windows/smbios-uuid:…")` 计算；**只上报哈希**，原始分量不落盘/不日志/不上送。非 Windows 为仅测试用确定性合成回退（`gamelink-test/nonwindows-fallback:<os>:<hostname>`）。重装系统/换主板会改变指纹→形成新设备身份（旧服务端记录留待管理员/房主踢出）。
- 指纹绑定：成员加入时把本次上报的指纹哈希缓存到 `NetworkProfile.FingerprintHash`；`MEMBER_RESUME` 必带同一哈希 + 设备私钥签名。**启动（NewManager 打开数据后立即）与每次成员连接前**重新计算并与缓存比对：不一致 → 自动作废本地旧成员凭据（清 `member_id/member_role/fingerprint_hash`、移除设备种子、`InviteKeys/OwnInvite`、本地隧道登记），写入终态 `FINGERPRINT_CHANGED` 并持久化，停止重连；旧服务端成员记录保持离线留给管理员/房主踢出。服务端返回 `FINGERPRINT_MISMATCH/DEVICE_BANNED/MEMBER_NOT_FOUND/NETWORK_NOT_FOUND` 等同样进入终态并作废凭据（`REPLACED/CERT_FINGERPRINT_MISMATCH/UNSUPPORTED_VERSION` 不清身份）。
- 同网络同指纹服务端 `FINGERPRINT_IN_USE`；同客户端可加入多个网络（各自 `member_id`/设备种子/回环地址，指纹为设备级共用）。

## 7. 服务器管理（房主）

```go
type HostInfo struct {
    ServerAddress, ServerName string
    ServerFingerprint string; FingerprintPinned bool
    PendingFingerprint string; Pending bool // 已探测待确认（仅内存）
    HostKeyHint string       // 如 "glhost_••••abcd"（绝不回显明文）；HostKeyID string；HasHostKey bool
    NetworkIDs []string; CreatedAt int64
}
func (m *Manager) HostInfo(rawAddress string) (HostInfo, bool)
func (m *Manager) HostInfos() []HostInfo
func (m *Manager) AddHostServer(rawAddress, hostKey string) (HostInfo, error) // 密钥仅入加密存储；已固定指纹不重置
func (m *Manager) RenameHostServer(rawAddress, remarkName string) error
func (m *Manager) RemoveHostServer(rawAddress string) error // 仍被房主网络引用→HOST_IN_USE
func (m *Manager) ChangeHostServerAddress(oldRaw, newRaw string) (HostInfo, error)
func (m *Manager) ProbeHostFingerprint(ctx context.Context, rawAddress string) (protocol.Fingerprint, error) // TOFU：仅握手取指纹，不发凭据
func (m *Manager) PendingHostFingerprint(rawAddress string) (protocol.Fingerprint, bool)
func (m *Manager) ConfirmHostFingerprint(rawAddress string, observed protocol.Fingerprint) error // observed 必须等于最近探测值；已固定不同值→CERT_FINGERPRINT_MISMATCH
func (m *Manager) CreateHostNetwork(ctx context.Context, rawAddress, name string) (NetworkStatus, error) // NETWORK_CREATE→等待在线；失败回滚本地新建档案
func (m *Manager) DeleteHostNetwork(ctx context.Context, networkID string) error // 显式永久删除（仅房主；成员网络→NOT_HOST；未连接→NOT_CONNECTED）
```

- `CreateHostNetwork` 需已固定指纹并配置建房密钥；失败/超时返回错误（`HOST_NOT_FOUND/FINGERPRINT_NOT_CONFIRMED/INVALID_HOST_KEY/NETWORK_*`）。运行中新增房主网络会立即在同一房主连接上 `NETWORK_CREATE`（无需重启）。
- 房主同一服务器多个网络共用一条 QUIC 连接；`NETWORK_OPEN` 时以响应快照为准对账本地隧道登记（本地有而服务端没有的用 `TUNNEL_CREATE` 补齐；服务端已有并入本地）。
- 房主接管（另一房主会话 `NETWORK_OPEN` 同一网络）导致旧会话不再绑定任何网络 → 旧客户端进入终态 `REPLACED`，不自动重连。

## 8. 网络生命周期

```go
func (m *Manager) StartEnabled()                                  // 启动全部 Enabled 且非终态网络（不阻塞）
func (m *Manager) StartNetwork(networkID string) error            // 置 Enabled=true、清终态、启动会话（不阻塞）；成员无有效身份→NEEDS_INVITE
func (m *Manager) StopNetwork(networkID string) error             // 仅释放本地连接（Enabled=false、state stopped）；不删远端
func (m *Manager) SetNetworkEnabled(networkID string, enabled bool) (NetworkStatus, error)
func (m *Manager) ConnectNetwork(ctx context.Context, networkID string) error // StartNetwork + 等待在线/终态错误
func (m *Manager) WaitReady(ctx context.Context, networkID string) error      // 等待在线或返回终态 *Error；ctx 超时→TIMEOUT；成员 online 返回时初始 INVITE_LIST 已同步并应用（§16）
func (m *Manager) RemoveNetwork(networkID string) error           // 仅本机移除档案与本地密钥（不触网删除）
func (m *Manager) RefreshNetwork(ctx context.Context, networkID string) (NetworkStatus, error) // NETWORK_GET + INVITE_LIST（同步应用；INVITE_LIST 最终失败返回错误：超时→TIMEOUT、ctx 取消→CANCELED、API 错误→对应码；快照可能已应用）
```

- 房主 `StopNetwork`/`RemoveNetwork` 会使该服务器的房主连接短暂断开并为仍在启用的其他房主网络自动重连（无逐网络解绑请求）；成员网络只影响其自身会话。
- 成员 `MEMBER_NOT_FOUND`（旧身份在服务端不存在）→ 终态并作废本地身份，提示需新邀请码；再次 `ImportInvite` 同一网络时若本地身份已作废则走新加入。
- **成员就绪确定性（v0.2.1 / LN-002）**：成员每次连接（首次加入、重连、一次性 CLI 每次启动）都必须先完成 `INVITE_LIST` 全量同步并应用到缓存，随后才 `onNetworkOnline`（`StateOnline`/`Connected` 并唤醒 `WaitReady`）。`WaitReady`/`ConnectNetwork`/`ImportInvite` 返回后立即调用 `Status(id)`、`Statuses()`、`Invites(id)`、`CurrentInvite(id)`（以及一次性 CLI `invite list --json`/`invite show`）即可得到完整结果，无需轮询/`sleep`/长驻事件循环。初始同步暂时失败会重试并在连接存活时退避重连重新同步，不会带着未同步的邀请缓存进入 `online`。
- **`RefreshNetwork` 语义收紧（v0.2.1）**：可见邀请全量同步带事件代次保护与暂时性失败重试；`INVITE_LIST` 最终失败时返回错误（而不是像 v0.2.0 那样静默返回旧/空缓存）；快照 `NETWORK_GET` 可能已应用。`SetTunnelEnabled` 的预检重评估仍只在其成功时继续。

## 9. 成员与角色

```go
func (m *Manager) Members(networkID string) ([]protocol.Member, error)
func (m *Manager) SetMemberRole(ctx context.Context, networkID, memberID string, role protocol.Role) (NetworkStatus, error)
func (m *Manager) KickMember(ctx context.Context, networkID, memberID string) (NetworkStatus, error)
```

- `role` 只能 2/3/4（1→`BAD_REQUEST`）；房主可改任意成员为 2/3/4；管理员仅玩家↔访客（`CanManageRole`）；玩家/访客 `FORBIDDEN`（客户端预检+服务端强制）。
- 角色变更实时经快照/事件生效：`MyRole`/`Permissions`/`snapshot.members`/`Invites` 更新；任何实际角色变更使目标自己的 active 邀请 `invalid/role_changed` 且本地明文清除；降玩家重算配额（最新 2 条免配额）；降访客→`guest_retained`；升/降管理员等按服务端快照。
- **角色变更后的邀请完整性与可见范围（v0.2.1）**：`Status().Invites` 在读取时按当前角色/最新快照二次过滤（`protocol.CanSeeInvite`），因此管理员降为玩家/访客时，一旦快照显示新角色就立即隐藏原可见的他人记录，不会出现等待邀请事件的越权窗口；自己的历史记录（replaced/revoked/invalid 等）对本人始终保留可见。服务端只在“目标自己的 active 邀请失效”时广播 `EVENT_INVITE_STATE`；访客/玩家被晋升为管理员且尚无自己 active 邀请（或降权但无自身 active 邀请）时不会推送邀请事件，客户端检测到快照中本人角色实际变化后会主动重拉 `INVITE_LIST` 全量替换缓存，所以长驻会话/桌面端无需重连即可看到新角色可见的完整记录（含管理员可见的当前玩家/访客记录）。
- `KickMember`：房主可踢任意成员，管理员仅玩家/访客；成功后快照移除成员及其隧道；目标客户端收到事件/关闭码→终态 `KICKED`、本地身份/种子/邀请/隧道登记作废并停止重连；该设备指纹在该网络永久拉黑（之后任何邀请码→`DEVICE_BANNED`）；被踢者邀请记录 `invalid/inviter_removed`（对房主仍可见历史）。

## 10. 邀请码

```go
type InviteResult struct {
    Code string; NetworkID, InviteID string
    InviterType string; InviterRole protocol.Role
    TTLSeconds, ExpiresAt, CreatedAt int64; NeverExpires, Expired bool; Status string
}
func (m *Manager) GenerateInvite(ctx context.Context, networkID string, ttlSeconds int64) (InviteResult, error)
func (m *Manager) RefreshInvite(ctx context.Context, networkID string) (InviteResult, error)
func (m *Manager) CurrentInvite(networkID string) (InviteResult, bool)
func (m *Manager) Invites(networkID string) ([]protocol.InviteRecord, bool)
func (m *Manager) RevokeInvite(ctx context.Context, networkID, inviteID string) (protocol.InviteRecord, error)
```

- 每人同一时刻至多一张 active；`GenerateInvite` 再次调用即替换旧码（旧密钥/记录失效）。本地 `protocol.NewInviteKey()` 生成密钥，只发送 `key.Hash()` + `ttl_seconds`；明文仅存加密存储，用于编码 `GLI2` 返回（`InviteResult.Code`，仅自己可见）。
- TTL：房主/管理员 `0`（never）/`86400`/`259200`/`604800`；**玩家固定 `600`**，传其它值→`INVITE_TTL_INVALID`（不发送请求；`RefreshInvite` 对玩家固定 600，对房主/管理员沿用当前码 TTL，无则默认 86400）；访客→`FORBIDDEN`。CLI `--ttl 1d|3d|7d|never|600`。
- `RefreshInvite` = 生成新密钥替换旧码。`CurrentInvite` 在无有效明文（未生成/过期/撤销/角色变更/离线）时 false。`RevokeInvite` 按可见范围（房主任意；管理员自己+当前玩家/访客成员；玩家/访客仅自己）；撤销自己的码即清本地明文；仅 active 可撤销（否则 `INVITE_NOT_ACTIVE`）。
- `InviteRecord` 元数据永不含他人密钥/哈希；`Invites`/`Status.Invites` 按角色过滤：房主全部（含已离开邀请者的历史）；管理员自己（含历史）+当前玩家/访客成员创建的记录；玩家/访客仅自己（含历史）。服务端在 `INVITE_LIST` 响应与 `EVENT_INVITE_STATE` 事件中按其当前角色过滤并全量下发；客户端缓存全量替换，并在读取 `Status`/`Invites` 时按本地当前角色/最新快照再过滤一次（v0.2.1，见 §9/§16）。
- 事件 `EVENT_INVITE_STATE` 全量替换缓存；过期由 `expires_at` 与服务端时间估算（客户端维护 `serverOffset`），过期/失效后自动清本地明文并发 `EventInvite`。
- 初始/刷新 `INVITE_LIST` 响应与同连接上 `EVENT_INVITE_STATE` 的竞态（v0.2.1）：每个会话按网络维护事件代次并在同一把锁内“检查代次 → 应用全量”；若请求期间读循环已分发同网络的更新事件，则丢弃可能较旧的响应并重拉（最多 `inviteSyncAttempts=3` 次），绝不把旧响应覆盖到新事件之上。暂时性失败（单请求超时/限流/INTERNAL/SERVER_BUSY/传输错误且连接仍存活）最多尝试 3 次；连接关闭/被替换、会话停止/ctx 取消、鉴权/参数类 API 错误立即返回错误。
- 一次性 CLI `invite list --json`（v0.2.1）：先 `ensureOnline`（初始邀请已同步才 `WaitReady` 返回），再同步 `RefreshNetwork`（`NETWORK_GET` + `INVITE_LIST`）并打印其返回的 `st.Invites`；`RefreshNetwork` 失败则命令以非 0 退出并输出错误（不会把旧/空缓存当作结果打印）。`invite show --json`/`CurrentInvite` 依赖同一初始同步，`WaitReady` 返回后立即可用。
- 全部邀请加入的成员初始为**访客**，之后由房主/管理员调整角色。

## 11. 导入邀请码（成员加入）

```go
type ImportOptions struct { NetworkName string } // 可选本机显示名；空则「网络 xxxxxxxx」
type InvitePreview struct {
    ServerAddress, CertFingerprint, NetworkID string
    ExpiresAt int64; NeverExpires, ExpiredLocally bool
    AlreadyImported bool; ExistingRole string; HasValidIdentity bool
    NeedsInvite bool; TerminalCode, TerminalMessage string; FingerprintChanged bool
}
func (m *Manager) PreviewInvite(code string) (InvitePreview, error) // 不触网
func (m *Manager) ImportInvite(ctx context.Context, code string, opts ImportOptions) (NetworkStatus, error)
```

- `code` 为 `GLI2-…`（容忍大小写/空白/换行）；`GLI1`→`INVITE_VERSION_UNSUPPORTED`；校验和→`INVITE_CHECKSUM`；格式→`INVITE_MALFORMED`。
- 新网络/本地无有效身份：生成新设备种子、以当前指纹 `MEMBER_JOIN`（携带设备名/全局昵称）→ 成功后保存档案（`member_role`=4、`fingerprint_hash`）、设备种子（加密）；用响应快照初始化并启动成员会话，等待在线（= 初始可见邀请已同步并应用，v0.2.1）后返回 `NetworkStatus`（其 `Invites` 立即反映当前角色可见全量；新访客无自己的记录 → 空列表）。
- 已有有效成员身份且邀请码服务器地址/指纹与档案一致：走恢复（`MEMBER_RESUME`）并等待在线（不覆盖身份、不新增成员）；不一致→`INVALID_ARGUMENT`。
- 失败（`INVITE_INVALID/INVITE_EXPIRED/DEVICE_BANNED/FINGERPRINT_IN_USE/NETWORK_NOT_FOUND/MEMBER_LIMIT`）不创建/不改动本地档案，返回中文错误；被拉黑设备即使新码也 `DEVICE_BANNED`。
- **权威失败原因兜底（v0.2.6，LN-R025-02）**：服务端在高负载/短冲刷窗口下可能先以 `CONNECTION_CLOSE` 结束连接、而权威失败响应帧（`error.code=INVITE_INVALID/DEVICE_BANNED/UNAUTHORIZED/...`）尚未送达。客户端仅在未取得 `*protocol.APIError` 失败帧时解析 remote close reason 末尾的 `; code=<API错误码>` 后缀（仅接受最后一个标记后 1–64 位大写 `[A-Z0-9_]`），并走与收到失败帧相同的分类：`INVITE_INVALID`/`DEVICE_BANNED`/`FINGERPRINT_MISMATCH`（→`FINGERPRINT_CHANGED`）/`MEMBER_NOT_FOUND`/`NETWORK_NOT_FOUND`/`UNAUTHORIZED` 等终态，`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态可重试；有失败帧时始终以帧为准（含 `retry_after_ms`）；旧服务端/事件关闭（`kicked`/`network deleted`/`replaced`/`server shutdown` 等）无此后缀时保持既有按关闭码回退（`AUTH_FAILED(0x1002)` → 通用 `UNAUTHORIZED`）。读取失败响应后仍立即 `closeQuietly` 作为对服务端的确认，客户端不需要在关闭后 sleep/drain。
- 离线/重启后：`StartEnabled`/`StartNetwork` 自动 `MEMBER_RESUME`；房主离线时成员仍可在线并访问其他成员隧道。

## 12. 自建隧道（房主与成员同样适用）

```go
type TunnelInput struct { ServiceID, Name, Protocol string; LocalPort, ExternalPort int } // 创建时 ServiceID 可空（自动生成）
func (m *Manager) CreateTunnel(ctx context.Context, networkID string, in TunnelInput) (NetworkStatus, error)
func (m *Manager) UpdateTunnel(ctx context.Context, networkID, serviceID string, in TunnelInput) (NetworkStatus, error)
func (m *Manager) SetTunnelEnabled(ctx context.Context, networkID, serviceID string, enabled bool) (NetworkStatus, error)
func (m *Manager) DeleteTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error)
func (m *Manager) LockTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error)
func (m *Manager) UnlockTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error)
func (m *Manager) Tunnels(networkID string) ([]protocol.Tunnel, bool)
func (m *Manager) OwnTunnels(networkID string) ([]protocol.Tunnel, bool)
func (m *Manager) CheckExternalPort(networkID, protocol string, externalPort int, excludeServiceID string) error
```

预检（与服务端同规则；服务端最终权威）：

- `CreateTunnel`：角色 `CanCreateTunnel`（访客 `FORBIDDEN`）→ 参数 `ValidateTunnelParams`（`BAD_REQUEST`）→ `service_id` 已存在 `TUNNEL_EXISTS` → 网络隧道总数 ≥ 通告 `max_tunnels_per_network` `TUNNEL_LIMIT` → 玩家自有声明数 ≥ `PlayerTunnelQuota=2` `QUOTA_EXCEEDED`（按协议顺序配额先于端口冲突）→ `(protocol, external_port)` 网络内（所有所有者合并）冲突 `PORT_CONFLICT`（消息指出占用隧道与所有者；`CheckExternalPort` 可单独提示）。
- `UpdateTunnel`：仅所有者且非访客保留（他人 `FORBIDDEN`；访客保留/降访客 `TUNNEL_RETAINED`）；被锁/配额禁用仍可改参数（保持离线）；端口冲突排除自身。
- `SetTunnelEnabled`：仅所有者；访客保留/降访客一律 `TUNNEL_RETAINED`（true/false 均同）；启用时 `TUNNEL_LOCKED` 优先于 `QUOTA_EXCEEDED`；停用对非保留隧道总是允许（被锁/配额禁用也可停用）；已处于目标状态幂等返回当前状态。若本地快照预检因可变状态失败，会先自动 `RefreshNetwork` 重评估一次再决定（避免另一客户端的解锁/角色事件尚未到达缓存时误拒）。
- `DeleteTunnel`：所有者始终可删自有（含访客保留/被锁/配额禁用）；房主可删任意；管理员可删自己的+玩家/访客的（不能删其他管理员/房主）→ 否则 `FORBIDDEN`。删除后服务端重算该玩家剩余隧道配额（总数 ≤2 时自动恢复 `quota_disabled` 与在线）。
- `LockTunnel`：房主→管理员/玩家隧道（`host` 级锁；管理员隧道升级）；管理员→仅玩家隧道（`admin` 级）；管理员不能覆盖/升级房主锁（`FORBIDDEN`）；不能锁自己/房主/访客保留隧道。`UnlockTunnel`：房主可解任意级别；管理员仅 `admin` 级；无锁 `TUNNEL_NOT_LOCKED`。锁不改变 `enabled`，立即离线并由服务端以 `RelayErrTunnelLocked` 回收活动流/路由。
- 快照中自有登记以服务端为准（params/`enabled`）：成员隧道被管理员/房主删除或自己删除后本地登记自动移除；房主本地多出的登记在对账时 `TUNNEL_CREATE` 恢复，失败则放弃并 `EventNotice`。
- 状态展示字段：`lock{level,actor_id,actor_role,locked_at}`、`quota_disabled`、`guest_retained`、`enabled`（所有者期望）、`online`（服务端可路由=ownerOnline&&enabled&&!lock&&!quota_disabled&&!guest_retained）。

## 13. 成员网络与多所有者中继（内部实现要点）

- 房主：每服务器一条 QUIC 连接（多网络共用）；成员：每网络一条独立连接。每次认证后：打开第一条双向流为控制流 → `HELLO(protocol=2)` → 房主 `HOST_AUTH`/成员 `MEMBER_RESUME`（首次 `MEMBER_JOIN` 在 ImportInvite 内完成）→ 房主逐网络 `NETWORK_CREATE/OPEN`、`NETWORK_GET` 刷新、`INVITE_LIST`、`PROFILE_UPDATE` 同步全局昵称/设备名（v0.2.1 起成员顺序为：应用认证快照 → `NETWORK_GET` 补拉快照 → **`INVITE_LIST` 同步并应用（初始同步，失败重试/连接关闭分类）** → `onNetworkOnline`（置 `StateOnline`/`Connected` 并唤醒 `WaitReady`）→ best-effort `PROFILE_UPDATE` → 事件循环；事件循环在快照显示本人角色变化时主动重拉 `INVITE_LIST`）。
- 中继（每个已认证连接）：
  - 所有者（自有隧道，房主或成员）：`AcceptStream` → 校验 `STREAM_HELLO{network_id=本会话网络, service_id=本机自有登记, protocol="tcp"}` → 只拨号 `127.0.0.1:<本地登记 local_port>`（5s 超时）→ 双向桥接半关闭；失败按 `RelayErrServiceNotFound/RelayErrProtocolError/RelayErrLocalConnectFailed` 重置流并记录 `RelayErrors`。UDP：按 `(network_id,service_id)` 属于自有 → 以 `flow_id` 为 route_id 重组（`Reassembler` MaxInFlight=128/5s）→ 写 `127.0.0.1:<local_port>` UDP 套接字；回复每消息新 `msg_id`，原样回显 route_id。
  - 请求者（仅非自有且 `online==true` 的隧道，在 `LoopbackIP:external_port` 监听 TCP/UDP；`127.77.0.0/16` 独占回环地址由 `NetworkProfile.LoopbackIP` 分配；自有隧道不建映射）：TCP 本地连接 → `OpenStreamSync` → 写 `STREAM_HELLO` → 桥接；流被对端重置时关闭本地 TCP 并按 `quic.StreamError` 记录原因（`TUNNEL_DISABLED/TUNNEL_LOCKED/QUOTA_DISABLED/GUEST_RETAINED/OWNER_OFFLINE/SERVICE_NOT_FOUND/NETWORK_DELETED/...`）。UDP：`(service_id, 本地源地址)` → 非零唯一 `flow_id`/`msg_id` → `FragmentUDP(max_datagram_size)` → `SendDatagram`；回程重组后经原监听套接字 `WriteToUDPAddrPort` 回源；请求者 flow≤`max_udp_flows_per_conn`、所有者路由≤`max_udp_routes_per_owner`；空闲超时=`udp_flow_idle_seconds+UDPIdleGrace`。
  - 快照变化即同步：隧道下线/删除/改自有/参数变化撤销旧监听与 flow；所有者登记变更清理其 UDP 路由；监听绑定失败记录 `ListenErrors` 并周期重试。连接断开/停止：关闭全部监听/本地 TCP/UDP 套接字/桥接并等待 goroutine 退出（`Close` 真退出完整清理；隐藏托盘不触发）。
- 断线重连：普通断开指数退避（`ReconnectMinDelay×2^n` 封顶 `ReconnectMaxDelay` + ±25% 抖动）；`EVENT_GOING_AWAY{server shutdown}`/`ConnErrGoingAway`（非 replaced）自动重连；`replaced`→终态 `REPLACED` 不重连；被踢/删除/拉黑/指纹变化/成员不存在/认证失败等终态不重连。重连成功后房主 `NETWORK_OPEN` 对账、成员 `MEMBER_RESUME`，快照/邀请/角色/自己的邀请码按服务端恢复。成员重连同样必须在 `onNetworkOnline` 之前完成初始 `INVITE_LIST` 同步；若同步期间连接被踢/被删/被接管，沿用事件标记与关闭码分类（`KICKED`/`NETWORK_DELETED`/`REPLACED`/`GOING_AWAY` 等）；若同步在存活连接上最终失败，返回非终态错误并按退避重连重试，绝不以空/过期邀请缓存进入 `online`。

## 14. 给 GUI 的映射建议（与 gui-dev 需求对应）

- 每网络 DTO：`NetworkStatus.{NetworkID→id, Name, Role(本地类型), MyRole→当前角色, MyMemberID, ServerAddress/ServerID, ServerName, LoopbackIP, Enabled, State→status（stopped 可展示为 offline）, StatusMessage, ErrorCode, ListenErrors, HasSnapshot+Snapshot, Invites, OwnInvite, Revision, UpdatedAt}`；角色标签用 `MyRole`（1..4）。
- 全局：`m.Nickname()`/`m.DeviceName()`；设置用 `m.SetNickname(raw)`（返回规范化值或 `*Error`）。
- 管理动作：`SetMemberRole/KickMember/GenerateInvite/RefreshInvite/RevokeInvite/CreateTunnel/UpdateTunnel/SetTunnelEnabled/DeleteTunnel/LockTunnel/UnlockTunnel/DeleteHostNetwork/SetNetworkEnabled/CreateHostNetwork/ImportInvite/RemoveNetwork`；错误 `errors.As(&client.Error{})` 取 `Code/Message`；`client.ErrorText(code)` 可映射裸 API 错误。
- 托盘：`m.TunnelSwitchState()` 驱动文案/置灰（`CanToggle=false` 置灰；`Label` 即菜单文案）；点击调用 `m.ToggleAllTunnels(ctx)` 并用 `Items`/`Tray` 展示结果；订阅 `EventTray`（或 `EventNetwork/EventStatus`）更新；无网络/无资格时 `Action=none`。
- 退出：关闭偏好“直接退出/关闭客户端/托盘退出” → `m.Close()`（幂等）；“最小化到托盘” → 不调用；关闭弹窗每次询问/记住选择由 desktop 持久化于 `desktop.json`。`OnBeforeClose`/`OnShutdown` 可能各调一次 `Close()`，安全。
- 服务器管理：`HostInfos/HostInfo/AddHostServer/RenameHostServer/RemoveHostServer/ProbeHostFingerprint/PendingHostFingerprint/ConfirmHostFingerprint`；`SaveServer` = `AddHostServer`（明文 `hostKey` 仅入参，结果只有 `HostKeyHint` 掩码）。
- 事件 `Event` 自带最新 `Status`（若网络存在）与 `Invites`/`Tray`；桌面可轮询 `Statuses()` 双保险。

## 15. 测试与联调

- 客户端测试（`client/`，真实进程内 `server` 包 v2 + 合成证书/密钥 + 每个测试客户端注入合成设备指纹与独立 127.77.<n>.0/24 回环段，不读写真实硬件标识）：
  - `invite_sync_ln002_test.go`（v0.2.1 新增，LN-002 确定性回归）：
    - `TestLN002MemberInitialInviteListBeforeReady`：复测报告场景（建网→导入为访客→提升管理员→生成 A(7d)、替换为 B(1d)→模拟一次性 CLI 重开 Manager 并 `StartNetwork`+`WaitReady`）；用包内测试钩子在“已收到 `INVITE_LIST` 响应、尚未应用”处门闩：断言门闩期间不得 `online` 且 `WaitReady` 不得返回；放行后**立即**读取 `Status().Invites` 恰为 A(replaced)+B(active)、`Invites()` 一致、`CurrentInvite`=B。降为玩家后再做同样一次性连接：立即得到自己的全部历史 A(replaced)+B(invalid/role_changed)，无房主/他人记录，旧管理员码不可再分享。修复前该测试确定性失败（`WaitReady` 在门闩处已返回/网络已 `online`）。
    - `TestLN002OneShotInviteListRepeated`：不加门闩纯真实时序，管理员与降为玩家后各 12 轮重开 Manager→`StartNetwork`+`WaitReady`/`ConnectNetwork` 返回即读 `Status().Invites`/`Invites()`/`CurrentInvite`；修复前首轮即复现 `Status().Invites=[]`（与复测报告一次性 CLI `invite list --json` 返回 `[]` 一致）。测试夹具放宽测试服务端的按 IP 加入/连接速率窗口，避免默认 `join_attempts_per_minute_per_ip=20` 先触发限流掩盖被测时序（产品默认限流不变）。
    - `TestLN002RoleVisibilityAndRoleChangeResync`：房主看全部（4 张房主邀请码 + 成员记录）、管理员看自己 A/B + 当前玩家 Bob 的 600 秒码、玩家只看自己、访客为空；Dave（访客、无自己邀请）晋升管理员后无需重连即由客户端主动重拉得到 Bob 的记录且看不到房主/管理员记录；Dave 降为玩家（自身无 active 邀请 → 服务端不广播邀请事件）时 `Status().Invites` 一旦显示新角色即已为空且缓存被重拉替换；Alice（管理员、有 active B）降玩家时自己的 A(replaced)+B(invalid/role_changed) 历史立即保留可见且不泄露 Bob 的记录；再次晋升管理员后重新看到 Bob 的记录。
    - `TestLN002InviteListResponseDoesNotOverrideNewerEvent`：门闩卡住 `RefreshNetwork` 的旧响应 [A active]，期间生成 B 触发并应用事件 [A replaced, B active]；放行旧响应后必须丢弃并重拉，`RefreshNetwork` 返回/缓存均为最新 2 条；注入一次可重试 `INTERNAL` 初始同步失败自动重试成功（连接在线且邀请完整、钩子调用 2 次）；`RefreshNetwork` 注入不可重试 `FORBIDDEN` 返回错误（不静默返回旧缓存）且再次调用恢复；持续初始同步失败时 `ConnectNetwork` 超时（TIMEOUT）且从未 `online`，清除注入后自动重连并完成初始同步恢复。另断言 `RefreshNetwork` 的 ctx 取消→`CANCELED`、已过期截止时间→`TIMEOUT`。
    - `TestLN002KickDuringInitialInviteSync`：成员初始 `INVITE_LIST` 响应被门闩卡住期间被房主踢出：读循环仍能分发 `EVENT_KICKED`（同步等待响应不持锁/不阻塞事件），`ConnectNetwork` 立即以终态 `KICKED` 返回而非挂死或误重连，本地身份作废且状态保持终态。
  - `unit_test.go`：指纹分量规范化/SMBIOS 原始表解析/已知向量、设备名清洗与回退持久化、昵称规范化宽度边界/持久化/清空、TTL 常量、权限辅助全角色矩阵、托盘状态计算、邀请撤销可见范围。
  - `smoke_test.go`、`roles_invites_test.go`：主链路、邀请生命周期（替换/撤销/角色变更失效/过期清除/玩家固定 600/管理员可见范围）、角色管理/越权、踢出与拉黑。
  - `tunnels_test.go`：端口/配额/总量/参数预检、所有者边界、admin/host 锁与升级/解锁、降级配额重算与删除恢复、访客保留仅可删除。
  - `relay_integration_test.go`：多所有者 TCP/UDP（访客/房主/成员互访、大包分片、本地目标失败 `LOCAL_CONNECT_FAILED`、停用重置 `TUNNEL_DISABLED`、成员/房主离线与恢复、自有不建映射）。
  - `profile_fingerprint_test.go`：昵称/设备名房主与成员同步、离线变更重连同步、重复昵称；指纹绑定/原始标识不落盘/DPAPI 密文不含明文种子、同指纹唯一、指纹变化启动即失效并停止重连、旧记录留待踢出/旧指纹拉黑、新指纹重新加入、多网络独立身份/种子/回环、客户端重启恢复。
  - `tray_test.go`：托盘 toggle 语义（房主/管理员被锁/玩家部分跳过不绕过/降访客置灰）。
  - `lifecycle_restart_test.go`：Stop/Close/RemoveNetwork 本地语义 vs 显式 `NETWORK_DELETE`、在线/离线成员删除终态与持久化、服务端重启恢复（角色/邀请/隧道/锁/中继）、成员/房主客户端重启恢复、state_file v2。
- CLI 测试（`cmd/gamelink-client/main_test.go`）：帮助/版本/用法（版本断言已更新为 2.0.2）、昵称/资料/空状态/GLI1 拒绝、真实 server v2 的完整房主 CLI 端到端（add→trust→nickname→create→status --connect→invite new/show/list→tunnel create/check-port/list/toggle×2→member list→delete→空列表）；v0.2.1 新增 `TestCLIEndToEndMemberInviteListAfterRoleChange`：真实 server v2 + 两个独立数据目录，全程为独立的一次性 CLI 调用（每次都是新 Manager→`ensureOnline`→`WaitReady`→读取/打印）：房主建网/发码 → 成员导入（访客）→ `invite list --json` 输出 `[]` → 房主提升管理员 → `invite new` 7d 码 A 再替换为 1d 码 B → 连续 6 次独立进程 `invite list --json` 均立即得到 A(replaced)+B(active)（原始 JSON 无 `code`/`key`/`key_hash` 字段；修复前复测报告环境为 `[]`）→ `invite show --json` 立即返回 B → 房主降为玩家（B→invalid/role_changed）→ 连续 8 次独立进程 `invite list --json` 均得到自己的全部历史 A(replaced)+B(invalid/role_changed) → 玩家 7d 被拒 `INVITE_TTL_INVALID`、600 生成新码 C → 连续 4 次列表为 A+B+C → `invite show` 返回 C → 房主 `invite list --json` 看到全部 4 条（自己的 active + 成员 A/B/C）。测试夹具放宽测试服务端按 IP 加入/连接速率窗口以承载短时间多次一次性重连，产品默认限流不变。
- 验收命令（v0.2.2）：`pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1` 与 `-count=3`；`pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run 'TestServerRestartAndClientRestartRecovery' -count=100`；审计涉及的同类用例多轮（见 §17）；`build ./client/... ./cmd/gamelink-client/...`、`vet ./client/... ./cmd/gamelink-client/...`、`gofmt -l client cmd/gamelink-client` 为空；Linux 交叉构建与测试编译通过。本机 Windows 无 gcc 未执行 `-race`，真实 `-race` 由外部 Linux 复测阶段确认（命令建议见 §17）。CLI/客户端核心版本 **2.0.2**（协议仍 `gamelink/2`）。
> 注：以上 §14–§17 中出现的 2.0.1/2.0.2 为对应历史版本的证据原文；v0.2.3 的版本与验收证据见 §18；v0.2.4 的版本说明见 §19；v0.2.5 的扩展/VLAN 客户端 API 见 §20；当前 v0.2.6 的补丁说明与验收证据见 §21。

## 16. v0.2.1 补丁说明（LN-002：成员初始可见邀请列表同步时序）

- **缺陷现象（v0.2.0 Linux 复测 LN-002）**：管理员/成员一次性 CLI `invite list --json` 返回 `[]`，房主与长驻 `run` 能看到；服务端数据正确。根因在 `client/member.go` 的 `serveMemberConn`：先 `onNetworkOnline` 置 `StateOnline` 并唤醒 `WaitReady`，随后才发 `INVITE_LIST` 并在响应后 `onInviteState`；一次性 CLI 在同步完成前退出并打印 `Status.Invites`（`invite show`/`CurrentInvite` 同源风险）。
- **修复顺序（成员每次连接）**：`setConnected` → 占位/`setAuthRole` → 应用认证响应快照 → `NETWORK_GET` 补拉最新快照 → **初始 `INVITE_LIST` 同步并应用**（`syncInvitesFromConn`，最多 3 次尝试、事件代次保护）→ `onNetworkOnline`（此时才 `StateOnline`/`Connected` 并唤醒 `WaitReady`/`ConnectNetwork`/`ImportInvite`）→ best-effort `PROFILE_UPDATE`（响应快照仍按 revision 幂等应用）→ 事件循环（角色变化时主动重拉 `INVITE_LIST`；连接关闭/停止仍由原 select 分支分类）。房主路径（`afterNetworkOpened`）保留既有 best-effort 语义并改用同一带事件代次保护/超时控制的同步助手，顺序仍为快照→邀请→在线→对账。
- **错误/超时/重连**：初始 `INVITE_LIST` 的暂时性失败（单请求超时、`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY`、传输错误且连接仍存活）自动重试（50ms、100ms，受会话 ctx 取消约束）；重试耗尽或不可重试 API 错误时：连接已关闭→按事件标记/关闭码分类（`KICKED`/`NETWORK_DELETED`/`REPLACED`/`GOING_AWAY` 等）；连接存活→返回非终态错误，`runMember` 按既有指数退避重连并在新连接重新执行初始同步；会话停止/ctx 取消→直接结束不重连。任何情况下都不会在初始邀请未同步时置 `online`，也不会死锁（等待响应期间不持锁；事件回调只在读循环内同步应用邀请全量）。
- **事件不丢失/不被旧响应覆盖**：每会话按网络维护已分发 `EVENT_INVITE_STATE` 代次；事件处理器与同步助手在 `inviteSyncMu` 内“递增/检查代次 → 应用全量”。同连接上若请求期间已有更新的同网络事件被分发，则丢弃可能较旧的 `INVITE_LIST` 响应并重拉；重试耗尽仍被事件抢先时保留已应用的事件全量（全量替换，后续变化继续推送）。
- **读取时可见范围**：服务端仍按角色过滤并全量下发（未改服务端）；客户端 `Status.Invites`/`Invites()`/`EventInvite.Invites` 读取时再按当前角色/最新快照过滤一次（`protocol.CanSeeInvite`），封住“角色快照已变、邀请事件未到”的降权可见窗口；晋升管理员但服务端未广播邀请事件时由角色变化触发主动重拉补齐。过期状态仍由服务端 `ToRecord(now)` 派生。
- **CLI 确定性**：`gamelink-client invite list --json` 在 `ensureOnline` 后同步调用 `RefreshNetwork` 并打印其返回的 `st.Invites`（失败非 0 退出）；不依赖 `sleep`/长驻 `run`。`invite show`/`CurrentInvite` 依赖 `WaitReady` 返回前的初始同步。`version`/`--json version`/HELLO `client_version` 均为 `2.0.1`，`protocol=2`、`ALPN=gamelink/2` 不变。
- **测试钩子（仅包内测试）**：`client.Options.testHooks`（未导出字段，生产恒为 `nil`）允许包内 LN-002 测试在“成功的 `INVITE_LIST` 响应之后、应用之前”确定性门闩/延迟/注入错误；不影响外部 API、生产行为或协议。
- **边界**：修复不改变服务端广播策略（仅在邀请记录变化/自身 active 邀请被角色变更失效时推送 `EVENT_INVITE_STATE`）；晋升/降权导致的可见范围变化由客户端读取时过滤 + 角色变化主动重拉补齐（重拉在异步一次 RTT 内完成；`Status` 在快照显示新角色的同一刻即按新角色过滤已缓存记录）。邀请列表反映服务端在请求处理/事件生成时刻的状态；同步开始后并发发生的邀请变化由后续事件继续送达。测试服务端为承载短时间多次一次性重连放宽了测试夹具的按 IP 加入/连接速率窗口；产品默认限流与生产 server 未改。

## 17. v0.2.2 测试稳定性补丁（LN-R021-01：跨客户端测试的快照同步假设）

- **缺陷现象（v0.2.1 Linux 复测 LN-R021-01）**：完整 `CGO_ENABLED=1 go test -race -count=1 ./...` 3 轮中，run1 的 `client` 包 `TestServerRestartAndClientRestartRecovery` 偶发失败 `lifecycle_restart_test.go:230: host lock alice tunnel: TUNNEL_NOT_FOUND`；同一轮 0 DATA RACE；单测 `-race -count=5` 与普通 `-count=10` 均通过。服务端状态正确，请求并未到达服务端。
- **根因（测试同步假设，非产品运行逻辑缺陷）**：该测试在 `alice.mgr.CreateTunnel(...AliceLocked...)` 成功后立即从 Alice 自己的快照取 `service_id` 并调用 `host.mgr.LockTunnel(...)`；而 `Manager.LockTunnel` 在发请求前先按**调用方（房主）本机快照**预检 `st.FindTunnel(serviceID)` 与权限（`client/manager_tunnels.go`）。`CreateTunnel` 返回只代表服务端已接受且 Alice 已应用自己的响应快照；服务端用 `EVENT_NETWORK_STATE` 向包括房主在内的其他会话广播的新快照，在 `-race`/高并发负载下可能尚未被房主的读循环应用到缓存，于是房主在本地预检得到 `TUNNEL_NOT_FOUND`，`TUNNEL_LOCK` 请求未发送。客户端按 revision 幂等应用快照、服务端为最终裁决者的运行逻辑保持不变。
- **LN-R021-01 修复**：`client/lifecycle_restart_test.go` 在 `host.mgr.LockTunnel(ctx, nid, lockedSID)` 之前调用 `waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, ...)`，带超时等待**房主自己的** `Status(nid).Snapshot` 满足：`HasSnapshot`、已包含 `AliceLocked` 的 `service_id`、`OwnerType=member`/`OwnerID=Alice`、`Enabled=true`、`Lock=nil`，且同一快照中成员 Alice 当前角色为 `RoleAdmin`、房主自身 `MyRole=RoleHost`（即房主可对该管理员隧道施加 host 级锁的权限状态已就绪）。等待成功后照常调用 `LockTunnel`（请求真正到达服务端）；不以固定 `sleep`、缩短/弱化断言或跳过测试代替。锁持久化与重启恢复验证保持不变：重启后房主快照仍为 4 条隧道，被锁隧道保持 `Lock.Level=host`、离线且 `Enabled` 不变，成员/房主客户端重启后仍恢复该状态。
- **审计 helper（`client/testenv_test.go`）**：
  - `waitForTunnelInSnapshot(t, m, nid, sid, timeout, what, cond)`：轮询 `m.Status(nid)` 的本地快照，直到出现指定 `service_id` 且 `cond(NetworkStatus, Tunnel)` 成立；超时失败信息包含 `snapshot/found/name/enabled/online/retained/lock/ownerRole/myRole/rev`，便于区分“事件未到”与语义不符。
  - `waitForMemberInSnapshot(t, m, nid, mid, timeout, what, cond)`：同类成员同步点，供 `SetMemberRole`/`KickMember` 等会按调用方快照预检目标成员存在性与角色的操作使用。
  - `cluster.join`：`importInvite` 返回后除等待房主在线外，再等房主自己的快照已包含新成员（`waitForMemberInSnapshot`）。
  - `cluster.setRole`：调用房主 `SetMemberRole` 前先等房主快照包含目标成员；操作后仍等待目标客户端自己的状态反映新角色及房主快照反映新角色。
- **审计修复的同类同步假设**（均为“A 客户端创建/修改后，B 客户端依赖自己本地快照预检的操作”，只改测试同步点，不改产品逻辑）：
  - `tray_test.go`：房主锁定 Alice 的 A1 前，等房主快照包含 A1 且 Alice 为管理员、隧道启用无锁；Alice 锁定 Bob 的 B2 前，等 Alice 快照包含 B2 且 Bob 为其快照中的玩家、隧道启用无锁。
  - `tunnels_test.go`：房主对 Bob 隧道 `SetTunnelEnabled(false)` 断言 `FORBIDDEN` 前，等房主快照包含该玩家隧道（避免误走 `TUNNEL_NOT_FOUND` 分支）；Alice 锁定 Bob 的 `BobTCP` 前等自己的快照看到在线且 Bob 为玩家；房主把 admin 锁升级为 host 锁前，等房主快照已应用 Bob 修改后的名称、admin 锁、离线及 Bob 仍为玩家；Alice 对 host 锁执行解锁/再锁定断言 `FORBIDDEN` 前，等 Alice 快照也看到 host 级锁（命中本地预检而非靠服务端拒绝）；房主锁定 Alice 的管理员隧道前，等房主快照看到在线、无锁的管理员隧道；Alice 与房主锁定 Charlie 的访客保留隧道断言 `FORBIDDEN` 前，各自等自己的快照看到 `GuestRetained`、停用且 Charlie 当前为访客；Alice 删除 Bob 的 UDP 隧道、房主删除 Alice 的管理员隧道前各自等自己的快照包含目标且所有者角色符合；房主逐条删除 Bob 剩余隧道（列表来自 Bob 自己的快照）前，逐条等房主快照包含该玩家隧道。
  - `roles_invites_test.go`：Charlie 晋升管理员改用 `c.setRole(t, charlie, charlieID, RoleAdmin)`（等待 Charlie 自己看到新角色）后再 `CreateTunnel`，避免 Charlie 仍以访客缓存命中本地角色预检 `FORBIDDEN`；Alice 在对其执行降级/踢出并断言 `FORBIDDEN` 前，等自己的快照看到 Charlie 为管理员（否则可能 `MEMBER_NOT_FOUND`）；Alice 对 Charlie 的管理员隧道执行锁定/删除/启停并断言 `FORBIDDEN` 前，等自己的快照看到该隧道且所有者为管理员；Alice 把 Bob 由访客升玩家前等自己的快照看到 Bob 为访客；Bob 作为玩家对 Charlie 执行降级/踢出并断言 `FORBIDDEN` 前等自己的快照看到 Charlie 为管理员。
  - `invite_sync_ln002_test.go`：`TestLN002KickDuringInitialInviteSync` 中房主踢出 Bob 依赖 `c.join` 的房主快照成员等待，确保房主本地快照已有目标成员，不会在“初始邀请同步被门闩卡住”场景下偶发 `MEMBER_NOT_FOUND`；测试本身的门闩与终态断言未改。
- **审计结论（未改的运行逻辑与无需修改的站点）**：未发现产品运行逻辑缺陷。`LockTunnel`/`UnlockTunnel`/`DeleteTunnel`/`UpdateTunnel` 的本地预检是既定的“客户端快速失败 + 服务端权威”，`SetTunnelEnabled` 对可变状态失败已有 `RefreshNetwork` 重评估自愈；其余测试中的同客户端操作都基于自己的响应快照按 revision 应用，或已有 `waitStatus`/`waitTunnel` 等同步点，不属于本次同类缺陷。`RevokeInvite` 对不可见/未缓存记录不做本地拒绝而交由服务端裁决，角色变更/邀请同步的既有门闩测试断言均保留。
- **版本**：`client.ClientVersion` 与 CLI/HELLO/`version`/`--json version`/`--help` 标题统一为 **2.0.2**（`cmd/gamelink-client/main_test.go` 版本断言同步）；`protocol=2`、`ALPN=gamelink/2`、邀请码 GLI2、配置/状态 schema 与全部 API 不变。除版本常量与包/CLI 说明文字外无产品代码改动。
- **本机验证证据（Windows amd64，Go 1.27.5 工作区工具链；本机无 gcc）**：
  - `pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1`：`client` 4.348s、`cmd/gamelink-client` 2.647s，均 `ok`。
  - 同上 `-count=3`：`client` 13.400s、`cmd/gamelink-client` 1.674s，均 `ok`。
  - `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run 'TestServerRestartAndClientRestartRecovery' -count=100`：`ok ... 23.493s`（100 轮 PASS）。
  - 审计同类用例多轮：`-run '^(TestTunnelLockQuotaRetained|TestTrayToggleSemantics)$' -count=25`：`ok ... 38.118s`（两用例各 25 轮）；`-run '^(TestInviteAndRoleLifecycle|TestLN002KickDuringInitialInviteSync)$' -count=25`：`ok ... 10.298s`（两用例各 25 轮）。
  - 额外并发压力（模拟并发负载下的广播延迟）：4 个独立进程同时执行 `-run '^TestServerRestartAndClientRestartRecovery$' -count=40`，4 个 worker 均 exit 0（`ok ... 11.525s / 11.559s / 11.599s / 11.699s`），合计 160 轮 PASS，无 `TUNNEL_NOT_FOUND`。这是普通构建下的额外时序压力，不替代 `-race`。
  - `gofmt -l client cmd/gamelink-client` 为空；`vet ./client/... ./cmd/gamelink-client/...`、`build ./client/... ./cmd/gamelink-client/...` 通过；`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下上述构建通过，`client` 与 `cmd/gamelink-client` 的测试二进制（`go test -c`）及 Linux CLI 可执行文件均编译成功（仅交叉编译，未在 Linux 运行）。
- **未实跑边界与 Linux `-race` 复测建议**：本机无 gcc/CGO `-race` 不可执行，以上普通构建/测试结果不代表 `-race` 已通过；真实 `-race` 须由外部 Linux 复测阶段确认。建议在具备 gcc 的 Linux 检出上执行（`-timeout` 可按机器性能放宽）：
  ```bash
  gofmt -l client cmd/gamelink-client            # 期望为空
  CGO_ENABLED=1 go test -race -count=1 -timeout 20m ./client/... ./cmd/gamelink-client/...
  CGO_ENABLED=1 go test -race -count=100 -timeout 20m -run '^TestServerRestartAndClientRestartRecovery$' ./client/
  CGO_ENABLED=1 go test -race -count=10 -timeout 20m -run '^(TestTunnelLockQuotaRetained|TestTrayToggleSemantics|TestInviteAndRoleLifecycle|TestLN002KickDuringInitialInviteSync)$' ./client/
  for i in 1 2 3; do CGO_ENABLED=1 go test -race -count=1 -timeout 30m ./... || break; done
  ```
  预期：targeted `-race -count=100` 无 `TUNNEL_NOT_FOUND`/`MEMBER_NOT_FOUND` 类本地预检失败，同类用例 `-race -count=10` 通过，完整套件 3 轮均 `ok` 且无 DATA RACE。若仍出现失败，请保留 `-v` 输出与失败行的 `snapshot/found/ownerRole/myRole/rev`（helper 超时信息）以区分事件未到达与权限/语义错误。`-race` 完整套件耗时明显高于普通模式，测试内的 3–5 秒同步超时在正常 Linux 机器上应足够；若复测环境极慢且超时集中在 helper，应先评估机器负载而不是放宽同步条件。

## 18. v0.2.3 稳定性补丁（LN-R022-01：多所有者 UDP 重连恢复、所有者认证窗口与测试同步）

### 18.1 缺陷现象与本地复现边界

- **外部 Linux 复测 LN-R022-01**：v0.2.2 完整 `CGO_ENABLED=1 go test -race -count=1 ./...` 5 轮中第 4 轮，`client` 包 `TestMultiOwnerTCPAndUDP (6.35s)` 失败于 `client/relay_integration_test.go:216: udp echo via 127.77.31.1:46714 timed out (payload 19 bytes)`（Bob 关闭→重开→`waitOnline(bob.mgr)`→Charlie 看到 BobTCP online→BobTCP 回显成功后，立即向 Charlie 的 BobUDP 回显地址发单包 `bob-udp-back-online`，6s 重试耗尽）；同轮 0 DATA RACE，其余 4 轮与定向 `-race -count=10`、普通 `-count=10` 通过。
- **本地未能复现该 6.35s 超时**：Windows 普通构建下 `TestMultiOwnerTCPAndUDP -count=200` 200/200、回归与重启两用例各 100 轮、`client` 全包 `-count=5 -shuffle=on` 全过；Linux `-race` 下（见 §18.6）目标/同类测试、`client` 全包乱序、多包并发累计超过 300 轮全部 PASS、0 DATA RACE，其中多轮因调度出现 0.57–0.86s 慢轮但均在重试预算内恢复。因此**本报告不把外部 6.35s 超时唯一归因于某个已被复现证实的运行时缺陷**；下表区分“已确定性复现并修复的真实竞态”与“测试同步弱点/诊断缺口”。

### 18.2 审计发现（跨端时序）

1. **真实客户端运行时竞态——所有者侧“认证快照应用前”的提前交付被丢弃（已确定性复现并修复）**：
   - 服务端（server-dev 独立审计确认，见 `server/udp_lifecycle_test.go`）：`handleMemberResume` 持 `s.mu` 时回收旧连接全部 route/流、把 `rec.conn` 绑定到新连接，并在解锁前向包括该新连接在内的所有绑定会话广播 `online=true`；随后才 `sendOK`。因此 Charlie 可能早于 Bob 客户端处理完认证响应就看到 Bob 的隧道 online 并立即发送 DATAGRAM；服务端会把它转发到 Bob 的新 QUIC 连接，quic-go 在 Bob 应用层 `ReceiveDatagram` 前最多缓存 128 个数据报。入站 TCP 中继流同理可在 Bob 认证响应处理完成前到达。
   - 旧客户端：`newRelayConn` 在 `memberConnectAndServe` 中一创建就启动 `receiveDatagrams`/`acceptInboundStreams`，但 `relayConn.nets`（含 `own` 本地登记）要等 `serveMemberConn` 应用认证快照 `applySnapshot→syncNetwork` 才建立；旧 `handleDatagram` 在 `rn==nil` 时直接 `return`（丢包），旧 `handleOwnerTCPStream` 在 `rn==nil` 时以 `RelayErrServiceNotFound` 重置流。**这是真实产品竞态**：请求者/游戏在所有者重连瞬间发出的首个 UDP 数据报或首次 TCP 建连会无谓失败（协议不重传 DATAGRAM，游戏侧仅看到一次丢包/断连）。它并不等同于外部 6.35s 超时（该测试在 Bob `waitOnline` 后才发 UDP，此时 Bob 已应用快照），但属于同一“重连恢复窗口”审计范围且已被确定性回归覆盖。
   - 确定性证据（Linux `-race`）：新增 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` 在保留新测试/新钩子、仅把 `client/relay_session.go` 换回旧运行时时 **FAIL**（`relay_owner_ready_test.go:154: early owner-side UDP datagram never reached the waiting relay path while snapshot sync was held`，4.19s）；应用新运行时后 `-race -count=100` 100/100 PASS。
2. **测试同步弱点与诊断缺口（已按公开 API 强化，不以加大超时或 sleep 掩盖）**：
   - 旧 `TestMultiOwnerTCPAndUDP` 在 Bob 重开/房主重开后只 `waitOnline(重开者)` + `waitTunnel(charlie, 仅 BobTCP/HostTCP online)` 就依次做 TCP、UDP 回显；没有独立确认同一所有者另一协议隧道（BobUDP/HostUDP）也在请求者公开快照中 online，没有检查 `Status.ListenErrors`（回环监听绑定失败由 `sweepLoop` 周期重试，期间 public `Status` 已显示隧道 online），失败信息也不含状态/尝试次数。
   - `Manager.Status` 的快照在 `session.applySnapshot→onSnapshotApplied` 中先更新并广播，随后才调用 `relay.syncNetwork` 完成监听/映射对账；因此 `waitTunnel` 看到 online 的瞬间，请求者侧回环监听可能尚未绑定。`tcpEchoThrough` 通过 5s 拨号重试吸收该窗口；旧 `udpEchoThrough` 的首包若落在该窗口会被内核拒绝并需等下一次 360ms 重试（本地观测到的 0.57–0.86s 慢轮属于此类调度/对账窗口）。同所有者的 TCP 与 UDP 隧道来自同一快照、同时 online，所以**单独补等 BobUDP online 本身并不能解释/消除持续 6s 的超时**；但强化后的同步点可确保两条隧道都已可见且监听无遗留错误后才开始回显，并把任何再次失败定位到具体状态。
   - 同类审计：`client/` 中实际做 UDP 中继回显的测试只有 `relay_integration_test.go` 与 `lifecycle_restart_test.go`，二者在 Bob 重连/服务端重启/房主重开后的 UDP 回显点均已补强；`tunnels_test.go`、`tray_test.go` 只做 UDP 隧道的创建/预检/启停/锁定/配额状态断言（不发送 UDP 中继数据），`unit_test.go`/`smoke_test.go`/`profile_fingerprint_test.go`/`roles_invites_test.go` 不涉及 UDP 数据面回显，无同类“只等单条隧道就断言 UDP”假设。新增的 owner-ready 回归另用确定性钩子，不依赖固定 sleep。
3. **服务端审计（server-dev t2，结论引用）**：UDP route 四份索引只在 `s.mu` 下变更、`removeRouteLocked` 幂等；`handleMemberResume` 先回收旧连接路由再绑定新连接；`cleanupConn` 先回收且仅当 `rec.conn==c` 才标离线；`rt.owner != 当前 owner` 惰性重建；新 `route_id` 在所有者连接内唯一；回程按 `route_id` 查表改回 `requesterFlowID`；服务端/旧连接/并发重连压测未发现导致 >6s 或永久丢回显的服务端缺陷。**服务端未改产品代码**（仅新增审计测试；server/ 与版本升 0.2.3 由 server-dev 负责）。

### 18.3 客户端运行时修复（`client/relay_session.go`）

- `relayConn` 新增 `syncCh`（受 `r.mu` 保护）与 `relayOwnerSyncWait = 2s` 兜底上限：`syncNetwork` 在 desired/own/监听对账整体生效后调用 `signalSyncedLocked()`（关闭并替换通道）；`dropNetwork` 也唤醒等待者。
- `handleDatagram`：当 `rn==nil` 且该网络未被 `dropNetwork` 显式移除时，不再立即丢包，而是在 `syncCh`/`stopCh`/上限之间等待网络视图登记，然后重新按“自有隧道→所有者入站”或“请求者回程 flow”处理；等待后以实际处理时刻更新 `now`（flow lastActivity/重组超时）。所有其他丢弃条件（非法报文、过大、已移除网络、非自有且无匹配 flow、监听已关闭、重组未完成等）保持原语义。
- `handleOwnerTCPStream`：读完 `STREAM_HELLO` 后若 `rn==nil` 且未显式移除，同样等待 `syncCh` 登记后再查 `rn.own`；`r.closed`/超时/已移除网络仍按原错误码重置（OwnerOffline/ServiceNotFound）。TCP 流处理在独立协程中等待，不阻塞其他流；UDP `receiveDatagrams` 为单协程，提前数据报等待期间后续数据报由 quic-go 接收队列（≤128）暂存，正常同步在毫秒级完成。
- 显式移除保护：新增 `droppedNets`（仅 `dropNetwork` 标记、`syncNetwork` 清理）；已移除网络的迟到 DATAGRAM/流立即按原语义丢弃，不会因等待同步而阻塞同一连接上其他网络的交付；`close()` 关闭 `stopCh` 立即唤醒所有等待。
- **不改协议、帧/数据报格式、公开 API 签名、配置/状态 schema、限速/配额/权限语义**；仅消除所有者侧认证快照登记前的错误丢弃/重置。正常热路径（`rn` 已登记）不分配定时器。

### 18.4 测试修复、回归与诊断（客户端范围）

- `client/testenv_test.go`：
  - 新增 `waitTunnelsReady(t, m, nid, timeout, what, sids...) NetworkStatus`：轮询**公开** `Status(nid)`，要求网络 `online + connected + hasSnapshot`、`ListenErrors` 为空、全部指定隧道存在且 `Enabled && Online`；超时 `t.Fatalf` 输出 `state/connected/hasSnapshot/rev/listen_errors/relay_errors` 与逐隧道 `[found/enabled/online]`（`describeTunnelStatus`）。轮询间隔 10ms 仅为采样，无固定 sleep。
  - 新增 `udpEchoThroughDiag`（`udpEchoThrough` 保持原签名与 **6s 上限、300ms 读超时、60ms 间隔**不变）：失败信息增加 `attempts` 与可选 `tunnelDiagnostics`（公开 `Status` 的监听错误/相关隧道状态），仅在失败时采样；不弱化成功断言。
- `client/relay_integration_test.go`：保留全部原断言；在初始 UDP 矩阵前、Bob 离线期间 HostUDP 回显前、Bob 重开后（新增等待 Bob 自己的快照与 Charlie 的公开快照均同时 `BobTCP+BobUDP online` 且无 `ListenErrors`）、房主离线期间 BobUDP 回显前、房主重开后（`HostTCP+HostUDP online` 且无 `ListenErrors`）增加 `waitTunnelsReady`；关键 UDP 回显改用 `udpEchoThroughDiag` 输出尝试次数与 Charlie 状态诊断。
- `client/lifecycle_restart_test.go`：服务端重启后 Charlie 回显前等待 `HostTCP+BobTCP+BobUDP online` 且无 `ListenErrors`；Bob 客户端重启后新增等待 Bob 自己与 Charlie 快照均同时 `BobTCP+BobUDP online` 且无 `ListenErrors`；房主重启后 Bob 等待 `HostTCP online` 且无 `ListenErrors`；UDP 回显改用诊断版本。原中继恢复/角色/邀请/锁/终态断言未变。
- **新增确定性回归 `client/relay_owner_ready_test.go`**（`TestOwnerRelayDeliversDuringAuthSnapshotWindow`）：Bob（玩家）+ Charlie（访客）分别创建/访问 BobUDP 与 BobTCP 并先验证基线回显；Bob `Close` 后安装仅包内可见的 `testHooks`，重开时 `beforeRelaySync` 在 `setConnected` 之后、`applySnapshot` 之前停住 Bob；等 Charlie 公开快照看到 `BobUDP+BobTCP online`（服务端已绑定新连接）后，在 Bob 尚未登记 `rn` 时建立 Charlie→BobTCP 的 TCP 连接并写入、向 BobUDP 回环端口发送 UDP（在 Bob 窗口内小间隔重发直到 `onOwnerDatagramAwaitingSync` 证明首包已在“等待视图登记”路径而非被丢弃），随后放行快照应用，要求 TCP 与**未重发的 UDP 首包/在途包**均成功回显，且放行后 Bob 正常 `waitOnline`、后续常规回显仍成功。旧运行时在该步骤确定性失败（见 §18.2/§18.6）。
- 仅包内测试钩子扩展（`client.Options.testHooks`，生产恒 `nil`）：`beforeRelaySync(networkID)`、`onOwnerDatagramAwaitingSync(networkID, serviceID)`；不导出、不改变任何生产路径（除上述运行时等待修复本身）。
- 版本：`client.ClientVersion` 与 CLI/HELLO/`version`/`--json version`/`--help` 标题统一为 **2.0.3**；包注释/CLI 说明标题更新为 v0.2.3；`protocol=2`、`ALPN=gamelink/2`、`GLI2`、v2 配置/状态与全部公开 API 不变；`cmd/gamelink-client/main_test.go` 版本断言同步为 2.0.3。

### 18.5 验证证据（本机 final 代码）

- **Linux `-race`（WSL2 Ubuntu 24.04，真实 Linux 内核/Go race 检测器，Go 1.27.5 linux/amd64，gcc 13.3，20 vCPU；非高配空载云主机/公网）**，对象为包含本文改动与 server-dev 当前版本的同步快照：
  - `go test -race ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v`：**100/100 PASS，0 FAIL，0 DATA RACE**，`ok ... 17.690s`。
  - `go test -race ./client/ -run '^(TestMultiOwnerTCPAndUDP|TestServerRestartAndClientRestartRecovery|TestOwnerRelayDeliversDuringAuthSnapshotWindow)$' -count=50 -v`：三用例各 **50/50 PASS（共 150）**，0 FAIL，0 DATA RACE，`ok ... 40.257s`。
  - `go test -race ./client/ -count=5 -shuffle=on -v`：**135 PASS / 0 FAIL / 0 DATA RACE**（`TestMultiOwnerTCPAndUDP` 5/5），`ok ... 29.649s`。
  - `go test -race ./client/ ./cmd/gamelink-client/ ./pkg/... ./server/ -count=1 -v`：8 个包全部 `ok`（client、cmd/gamelink-client、pkg/config、pkg/invite、pkg/protocol、pkg/transport、pkg/zbase32、server），186 PASS / 0 FAIL / 0 DATA RACE；server 含 server-dev 新增 UDP 生命周期测试通过。
  - **负向对照**：同一套新测试/钩子 + `git HEAD` 旧 `client/relay_session.go`（`/root/gl-neg`）运行 `go test -race ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=1 -v` → **FAIL**（4.19s，等待路径钩子未触发，首包被丢）；应用新运行时后 100/100 PASS。
  - 额外探索性稳定性（在加入最终 `now` 取时刻/回归重发细节前，同一架构）：`client` 有序 `-race -count=1` 每进程循环 40 轮全过；`./... -race`（含 tests，跳过因并发发布中版本元数据暂不一致的 QA10 静态项）6 CPU 约束 10 轮、2 CPU 约束 8 轮全过；带诊断日志副本 40 轮 + `GOMAXPROCS=1`/单核 12 轮全过（0 DATA RACE、0 `drop`/SendDatagram FAIL 日志；其中诊断副本 6 轮为 0.61–0.86s 慢轮，另有 2 CPU 约束的 fullB 1 轮 0.57s；均为调度/对账慢轮，未出现持久丢包日志）。
- **Windows amd64（工作区 Go 1.27.5；另在 `.tools/` 临时下载便携 MinGW GCC 14.0.1 仅用于本地 `-race`，不入库/不随交付）**：
  - `gofmt -l client cmd/gamelink-client` 为空；`go vet ./client/ ./cmd/gamelink-client/` 通过；`go test ./client/ ./cmd/gamelink-client/ -count=1` → `client` ok 5.112s、`cmd/gamelink-client` ok 3.188s；`CGO_ENABLED=1 go test -race ./client/ ./cmd/gamelink-client/ -count=1` → 两包均 ok（10.984s / 5.614s）。
  - `go test ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=200 -v`（final 代码）：**200/200 PASS**，`ok ... 37.034s`；`-run '^(TestOwnerRelayDeliversDuringAuthSnapshotWindow|TestServerRestartAndClientRestartRecovery)$' -count=100`：各 100/100 PASS；`./client/ -count=5 -shuffle=on`：**135 PASS / 0 FAIL**。
  - `GOOS=linux GOARCH=amd64/arm64 CGO_ENABLED=0 go build ./cmd/gamelink-client` 与 `GOOS=linux GOARCH=amd64 go test -c ./client` 均成功（交叉编译；真实 Linux 运行以上述 WSL2 `-race` 为准）。

### 18.6 未实跑边界与外部复测命令

- **未证明外部 LN-R022-01 的 6.35s 超时由本次修复的运行时窗口直接造成**：本地在 Windows/Linux `-race` 多轮（含乱序/多包并发/资源约束）均未能复现该 6 秒耗尽；本次同时修复了审计发现的所有者认证窗口真实竞态（旧运行时确定性 FAIL → 新运行时 100/100 PASS），并按公开快照补强了 UDP/重启测试同步与诊断。外部复测若再次出现 6s 超时，新版失败信息将包含 `attempts` 与 requester 的 `listen_errors/relay_errors/相关隧道 online`，可直接区分监听绑定失败、快照未同步或传输丢包。不宣称“LN-R022-01 已由外部 Linux `-race` 实测关闭”。
- **未在独立高配空载 Linux 云主机/公网环境执行**，未跑 Docker/systemd、未做公网/高延迟丢包矩阵；WSL2 `-race` 是在本机虚拟化的真实 Linux 环境（共享 Windows 主机 CPU/内存），不能替代最终高配空载 Linux 专用 runner 门禁。Windows `-race` 使用 `.tools/` 临时便携 gcc，`tests/` QA 黑盒套件与发布文档版本核对由 qa-verify-023/集成阶段执行；本轮 Linux 多包 `-race` 未包含 `tests` 包（发布元数据并发编辑中）。
- **建议外部 Linux 复测命令**（具备 gcc/CGO；`-timeout` 可按机器放宽）：
  ```bash
  gofmt -l client cmd/gamelink-client                                  # 期望为空
  CGO_ENABLED=1 go test -race ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v
  CGO_ENABLED=1 go test -race ./client/ -run '^(TestMultiOwnerTCPAndUDP|TestServerRestartAndClientRestartRecovery|TestOwnerRelayDeliversDuringAuthSnapshotWindow)$' -count=50 -v
  CGO_ENABLED=1 go test -race ./client/ -count=5 -shuffle=on -v
  CGO_ENABLED=1 go test -race ./client/ ./cmd/gamelink-client/ ./pkg/... ./server/ -count=1 -timeout 30m
  for i in 1 2 3 4 5; do CGO_ENABLED=1 go test -race -count=1 -timeout 30m ./... || break; done  # 至少 3 轮/建议 5 轮，全 exit 0、0 DATA RACE
  ```
  期望：owner-ready 回归 100/100 PASS；三用例各 50/50 PASS；client 全包乱序 5 轮 0 FAIL；上述各包 0 DATA RACE；完整 `./...` 每轮 exit 0 且 0 `WARNING: DATA RACE`。任何 FAIL/race 请保留完整 `-v` 日志、失败行诊断（`attempts`、`listen_errors`、隧道 `online` 标志）与 `nproc`/内核/负载信息。

## 19. v0.2.4 测试可靠性补丁（客户端仅版本元数据）

- **范围与缺陷归属**：v0.2.4 修复 v0.2.3 外部 Linux 复测唯一阻断 LN-R023-01（QA04 `-count=200` 中 1 次测试夹具 `freeTCPPort` 连续 bind-close 端口复用导致 `PORT_CONFLICT`）：在 `tests/` 引入按测试作用域保证互不重复的 TCP/UDP 端口分配器并迁移全部调用点、审计同类夹具。该修复位于 `tests/` 与 v0.2.4 测试/发布文档，不在 `client/`、`cmd/gamelink-client/` 范围内；LN-R023-01 与客户端产品代码无关。
- **历史缺陷状态**：LN-R022-01 已在 v0.2.3 修复（所有者认证窗口真实运行时竞态修复与测试同步强化见 §18），v0.2.4 未改动 `client/` 运行时逻辑与测试逻辑；v0.2.3 的外部 Linux `-race` 8/8、LN-R022-01 closed、B4/C-upgrade PASS 记录见 v0.2.4 发布文档。
- **版本**：`client.ClientVersion` 与 CLI/HELLO/`version`/`--json version`/`--help` 标题统一为 **2.0.4**；包注释/CLI 说明标题更新为 v0.2.4；`protocol=2`、`ALPN=gamelink/2`、`GLI2`、v2 配置/状态与全部公开 API 不变；`cmd/gamelink-client/main_test.go` 版本断言同步为 2.0.4。客户端仅改动版本常量/注释/测试期望与本文件。
- **验证（客户端范围）**：`gofmt -l client cmd/gamelink-client` 为空；`go vet ./client/ ./cmd/gamelink-client/` 通过；`go test ./client/... ./cmd/gamelink-client/... -count=1` 通过；临时构建 `gamelink-client version` 输出 `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`，`--json version` 返回 `version=2.0.4`、`protocol=2`、`alpn=gamelink/2`。

## 20. v0.2.5 新增：扩展/VLAN 客户端 API 与覆盖层数据通道

> 实现文件：`client/vlan.go`（公开 API/类型/错误映射）、`client/vlan_state.go`（能力解析、快照应用、活动代次、同步/重试）、`client/vlan_data.go`（覆盖层发送/接收/回调队列）；共享编解码/校验全部复用 `pkg/protocol`（`vlan*.go`），不复制算法。
> 协议契约见 [docs/virtual-lan.md](virtual-lan.md)（gamelink/2 可选能力 `"vlan"`）；扩展清单/安装属桌面后端与 `pkg/extmanifest`（[docs/extensions.md](extensions.md)），不在 `client` 包内。
> **兼容性**：不新增/修改 `gamelink/2` 既有消息与 DATAGRAM kind=1（UDP 中继）语义；v0.2.5 客户端 HELLO 新增 `capabilities:["vlan"]`（旧服务端忽略未知字段）。`ClientConfig` v2 / `ClientSecrets` / `state.json` v2 形状不变；VLAN 运行态仅内存缓存（不落盘），重连后由服务端快照恢复。`gamelink-client` 的日志/错误中文文案不因静态界面文案精简而改变。

### 20.1 新增类型一览

```go
// VLANStatus：单个网络上的 VLAN 扩展全量状态（只读派生；Rooms/Leases/Capabilities 始终为非 nil 切片）。
type VLANStatus struct {
    NetworkID string
    Connected bool   // 当前连接已认证且该网络已绑定
    CapabilityKnown bool // 已从 SERVER_HELLO 或 CAPABILITY_QUERY 获知服务端能力
    Supported bool   // 服务端通告 "vlan" 且 VLANCapability 有效；旧服务端 false
    Capabilities []string              // 服务端可选能力列表
    Capability *protocol.VLANCapability // Supported 时非 nil（MTU/max_packet_size/max_datagram_size/max_fragments/限额）
    UnsupportedReason string           // CapabilityKnown && !Supported 时可展示原因（需升级服务端等）
    Synced bool      // 当前连接已应用 VLAN 全量快照（VLAN_ROOM_LIST 响应或有效 EVENT_VLAN_STATE）
    StateKnown bool  // 已获得至少一份快照（离线保留最近已知值供展示/对账）
    Active bool      // 数据面可收发：Connected && Supported && Synced && 持有有效租约 && 角色非访客；v0.2.6 起与当前连接 relay 收发数据面武装在同一 Manager 锁临界区原子发布（Active=true ⇒ 已可收发，见 §21）
    Rooms  []protocol.VLANRoom
    Leases []protocol.VLANLease        // 含离线保留租约（服务端快照原样）
    MyLease *protocol.VLANLease        // 当前参与者租约（房主 host/零 owner_id；成员 member/自己 member_id）
    MyRoom  *protocol.VLANRoom         // MyLease 所属房间
    CanManageRooms bool                // 已连接 && Supported && 当前角色为房主/管理员
    CanJoin bool                       // 已连接 && Supported && 当前角色非访客（房主/管理员/玩家）
    UpdatedAt int64
}
func (s VLANStatus) FindRoom(roomID string) (protocol.VLANRoom, bool) // 接受大小写十六进制，规范化匹配
func (s VLANStatus) RoomLeases(roomID string) []protocol.VLANLease
func (s VLANStatus) LeaseByIP(ip string) (protocol.VLANLease, bool)

type ServerCapabilities struct {
    Capabilities []string; VLANSupported bool; VLAN *protocol.VLANCapability
    Source string // "query"（CAPABILITY_QUERY 成功）| "hello"（旧服务端拒绝后回退 HELLO）
    UnsupportedReason string
}
type VLANRoomInput struct { Name, Subnet, PoolStart, PoolEnd, StaticStart, StaticEnd string } // 同 VLANRoomConfig
func (in VLANRoomInput) Validate() error // 本地预检；VLAN_INVALID_SUBNET / VLAN_INVALID_RANGE / BAD_REQUEST
type VLANJoinOptions struct { Mode string; RequestedIP string } // "auto" | "static"（static 必填 requested_ip）
type VLANLeaseOptions = VLANJoinOptions // 同一组字段；用于租约变更
type VLANRoomDetail struct {
    NetworkID string; Room protocol.VLANRoom; Leases []protocol.VLANLease
    MyLease *protocol.VLANLease; CanManage, CanJoin bool
}
type VLANPacket struct {
    NetworkID, RoomID, SrcIP, DstIP string
    Packet []byte // 完整 IPv4 包（本回调独占；长度 20..1500）
}
type VLANDataStats struct {
    PacketsSent, DatagramsSent, SendDropped, SendRejected uint64
    PacketsReceived, ReceiveDropped, QueueDropped uint64
}
```

- `NetworkStatus` 新增 `VLAN *VLANStatus`（所有网络均非 nil；旧服务端/未连接时为明确的 `Supported=false` 状态）；`Permissions` 新增 `CanManageVLANRooms`、`CanJoinVLAN`（按当前角色 + 已连接 + 服务端支持 VLAN 预计算）。
- `Event` 新增 `Type=EventVLAN("vlan")` 与 `VLAN *VLANStatus`（事件发生时最新全量状态；`Status.VLAN` 同值）。`EventVLAN` 在以下时点广播（非阻塞，缓冲满丢最旧）：获知/变更/失去服务端能力、任何 VLAN 快照应用（成功响应或 `EVENT_VLAN_STATE`）、自身租约变化/消失（离开/校正/降级/踢出/房间删除/网络删除）、连接断开/重连/停止导致 `Active` 翻转、角色变化。
- `Options` 新增 `VLANReceiveQueue int`（接收回调队列容量，默认 256）。

### 20.2 服务端扩展/VLAN 能力查询

```go
func (m *Manager) QueryCapabilities(ctx context.Context, networkID string) (ServerCapabilities, error)
```

- 在指定网络当前已认证连接上发送 `CAPABILITY_QUERY`（0x20，无需已绑定网络）；成功返回并应用 `CapabilityData{capabilities,vlan}`，`Source="query"`；能力变化会更新 `VLANStatus` 并广播 `EventVLAN`。
- 服务端能力解析规则（`SERVER_HELLO` 与 `CAPABILITY_QUERY` 共用）：能力列表含 `"vlan"` 且 `VLAN != nil` 且 `VLAN.Validate()` 成功 → `Supported=true`；含 `"vlan"` 但缺少结构 → 按契约视为不支持（不崩溃、不发 VLAN 请求）；结构存在但字段越界/不满足 `MTU≤max_packet_size`、`(max_datagram_size-40)*max_fragments≥max_packet_size` 等 → HELLO/QUERY 以 `PROTOCOL_ERROR` 拒绝（服务端通告了非法限额）。未知能力名保留并去重。
- 连接建立后自动缓存 HELLO 结果（`CapabilityKnown=true`）；`VLANStatus`/`NetworkStatus.VLAN` 立即可读，绑定网络后（房主 `NETWORK_CREATE/OPEN`、成员 `MEMBER_JOIN/MEMBER_RESUME`）自动发送一次 `VLAN_ROOM_LIST` 取得初始快照（见 §20.4 同步）。
- **旧服务端/未启用 VLAN**：见 §20.3；`QueryCapabilities` 返回 `(ServerCapabilities{VLANSupported:false, Source:"hello", UnsupportedReason:...}, nil)`——不是错误、不崩溃、保持连接。
- 错误：`INVALID_ARGUMENT`（network_id 非法）、`NETWORK_NOT_FOUND`、`NOT_CONNECTED`、`CLOSED`、`CANCELED`/`TIMEOUT`（ctx）、`PROTOCOL_ERROR`（能力结构非法）、其他传输/API 错误映射。

### 20.3 旧服务端 / VLAN 未启用兼容行为

| 场景 | 客户端行为 |
|---|---|
| 旧服务端 HELLO 省略 `capabilities`/`vlan` | 不发任何 `VLAN_*` 请求；`VLANStatus.Supported=false/CapabilityKnown=true/Synced=false/Active=false`、`UnsupportedReason` 为“需升级服务端”说明、`Capabilities=[]`、`Rooms/Leases=[]`；`Permissions` VLAN 权限为 false。网络/邀请/隧道/中继照常工作。 |
| 旧服务端收到 `CAPABILITY_QUERY` 返回 `UNSUPPORTED_MESSAGE` | `QueryCapabilities` 回退 HELLO 结果（`Source="hello"`、`VLANSupported=false`、nil error）；连接保持；再次查询/刷新网络仍正常。 |
| 新客户端调用任何 VLAN 操作（`RefreshVLAN`/CRUD/JOIN/LEAVE/LEASE_REQUEST） | 本地按已缓存能力直接返回 `*Error{Code:"VLAN_UNSUPPORTED", Terminal:false}`（不向旧服务端发送未知消息）；若服务端在请求处理中返回 `UNSUPPORTED_MESSAGE` 或 `VLAN_UNSUPPORTED`，同样映射为 `VLAN_UNSUPPORTED` 并把该网络标记为不支持（清空快照/租约/活动代次、广播 `EventVLAN`）。 |
| `SendVLANPacket` | 同上返回 `VLAN_UNSUPPORTED`（计入 `SendRejected`）；不排队、不缓存旧包。 |
| 重连时从新服务端降级为不支持 VLAN | 清除该网络 VLAN 快照/租约/活动代次并广播 `EventVLAN`（`Active=false`），避免沿用旧租约发送。 |

本地参数错误优先于能力/权限判断（例如 malformed `room_id` → `INVALID_ARGUMENT`、非法 mode/`requested_ip` → `INVALID_ARGUMENT`/`BAD_REQUEST`，即使旧服务端/未连接也先报参数错误）。

### 20.4 房间/租约 API（全部有超时/取消/错误映射）

所有方法签名中的 `networkID`/`roomID` 为字符串（`networkID` 32 位 hex；`roomID` 16 位 hex，接受大写并规范化）。`ctx` 为 nil 按 `context.Background()`；每个请求受 `Options.RequestTimeout` 上限约束；`ctx` 取消 → `CANCELED`、超时 → `TIMEOUT`、Manager 已 `Close` → `CLOSED`（只读查询除外）。

| 方法 | 权限（客户端按角色预检 + 服务端权威） | 请求/语义 | 成功返回 | 主要错误码 |
|---|---|---|---|---|
| `RefreshVLAN(ctx, nid) (VLANStatus, error)` | 任意已绑定角色（含访客只读） | `VLAN_ROOM_LIST` 拉取并应用全量快照 | 最新 `VLANStatus` | `VLAN_UNSUPPORTED`、`NOT_CONNECTED`、`NETWORK_NOT_FOUND`、`TIMEOUT`/`CANCELED`、`FORBIDDEN`、`RATE_LIMITED` |
| `CreateVLANRoom(ctx, nid, VLANRoomInput) (VLANStatus, error)` | 房主/管理员（玩家/访客 `FORBIDDEN`） | `VLAN_ROOM_CREATE`；服务端分配 `room_id` 与时间戳 | 含新房间的全量 `VLANStatus` | `FORBIDDEN`、`BAD_REQUEST`、`VLAN_INVALID_SUBNET`、`VLAN_INVALID_RANGE`、`VLAN_ROOM_NAME_CONFLICT`、`VLAN_SUBNET_CONFLICT`、`VLAN_ROOM_LIMIT` |
| `UpdateVLANRoom(ctx, nid, rid, VLANRoomInput) (VLANStatus, error)` | 房主/管理员 | `VLAN_ROOM_UPDATE` 全量替换可编辑字段；服务端校正既有租约（不再合法者被移除，相关参与者 `Active=false`/`MyLease=nil` 并收到 `EventVLAN`） | 校正后的全量 `VLANStatus` | 同上 + `VLAN_ROOM_NOT_FOUND`、`INVALID_ARGUMENT` |
| `DeleteVLANRoom(ctx, nid, rid) (VLANStatus, error)` | 房主/管理员 | `VLAN_ROOM_DELETE` 删除房间及其全部租约 | 空/缩减后的全量 `VLANStatus` | 同上 |
| `JoinVLAN(ctx, nid, rid, VLANJoinOptions) (VLANStatus, error)` | 房主/管理员/玩家；访客 `FORBIDDEN` | `VLAN_JOIN`；`Mode="auto"` 从自动池取最小空闲 IPv4（须 `RequestedIP==""`）；`Mode="static"` 用 `RequestedIP`（规范 IPv4，房间静态允许范围）；同一身份跨全部网络全局只允许一个房间 | 应用后的 `VLANStatus`（`MyLease/MyRoom/Active/Synced` 最新） | `FORBIDDEN`、`VLAN_ROOM_NOT_FOUND`、`VLAN_ALREADY_JOINED`（已在其他房间，或同房间不同 mode/IP）、`VLAN_LEASE_LIMIT`、`VLAN_POOL_EXHAUSTED`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`、`BAD_REQUEST`、`INVALID_ARGUMENT` |
| `JoinVLANAuto(ctx, nid, rid)` / `JoinVLANStatic(ctx, nid, rid, ip)` | 同上 | `JoinVLAN` 的便捷形式 | 同上 | 同上 |
| `LeaveVLAN(ctx, nid, rid) (VLANStatus, error)` | 任意已绑定角色（含访客）；幂等 | `VLAN_LEAVE` 释放自己在 `rid` 的租约；无租约/房间已删除仍成功 no-op | 应用后的 `VLANStatus`（`MyLease=nil`、`Active=false`） | `VLAN_UNSUPPORTED`、`NOT_CONNECTED`、`INVALID_ARGUMENT`、传输错误 |
| `RequestVLANLease(ctx, nid, rid, VLANLeaseOptions) (VLANStatus, error)` | 已加入该房间的非访客（访客 `FORBIDDEN`） | `VLAN_LEASE_REQUEST` 原地变更自己的租约（`auto` 切回自动池 / `static` 换静态 IP）；不改变房间；`assigned_at` 保持、`updated_at` 刷新 | 应用后的 `VLANStatus` | `FORBIDDEN`、`VLAN_NOT_JOINED`、`VLAN_POOL_EXHAUSTED`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`、`BAD_REQUEST` |
| `RequestVLANLeaseAuto(ctx, nid, rid)` / `RequestVLANLeaseStatic(ctx, nid, rid, ip)` | 同上 | 便捷形式 | 同上 | 同上 |

只读缓存查询（不触网；`Close` 后仍可调用）：

```go
func (m *Manager) VLANStatus(networkID string) (VLANStatus, bool) // 网络不存在/ID 非法 → false
func (m *Manager) VLANRooms(networkID string) ([]protocol.VLANRoom, error)
func (m *Manager) VLANRoomDetail(networkID, roomID string) (VLANRoomDetail, error) // 不存在 → VLAN_ROOM_NOT_FOUND；非法 rid → INVALID_ARGUMENT
func (m *Manager) VLANDataStats(networkID string) (VLANDataStats, bool)
```

- 成功响应的 `data` 必须是合法 `VLANState` 且 `network_id` 匹配请求网络；否则返回 `PROTOCOL_ERROR`（不应用非法快照）。`VLANStatus` 的 `Rooms/Leases` 是最近一次应用的全量快照（无 revision；最后到达者生效）。
- 本地校验错误码：`INVALID_ARGUMENT`（network_id/room_id 格式、mode 非 auto/static）；`BAD_REQUEST`（auto 带 `requested_ip`、static 缺/非法 `requested_ip`、房间名非法等）；`VLAN_INVALID_SUBNET`/`VLAN_INVALID_RANGE` 与服务端同码。`VLANRoomInput.Validate()` 可单独用于界面预检。
- 访客：`RefreshVLAN`/`VLANStatus`/`VLANRoomDetail` 只读可用；`JoinVLAN*`/`RequestVLANLease*` 返回 `FORBIDDEN`；`LeaveVLAN` 幂等成功（无租约）。
- `RequestVLANLease` 对未加入/房间不存在返回服务端 `VLAN_NOT_JOINED`；已经在目标 mode/IP 时服务端幂等成功且不刷新时间戳。
- 成功响应由读循环钩子在交付请求协程前按到达顺序应用；即使成功响应超时后才到达（请求已 `TIMEOUT`），其快照仍按到达顺序更新缓存并广播 `EventVLAN`。

### 20.5 快照到达顺序、同步与生命周期

- **到达顺序**：`controlConn.readLoop` 收到成功的 VLAN 快照响应（0xA1..0xA7 / 0x21..0x27 的对应响应）时，在交付请求协程之前调用会话 `onVLANResponse` 应用快照；`EVENT_VLAN_STATE`（0x48）在事件分发中应用。两者运行在同一读循环协程，严格按控制流到达顺序整体替换，因此并发请求的响应与广播事件交叉时不会出现“旧响应覆盖新事件”。应用时完整校验 `VLANState.Validate()` 且仅当前连接 + 已附加网络 + 服务端支持 VLAN；非法/不属于本网络的快照被忽略。
- **初始同步**：房主绑定网络（`NETWORK_CREATE/OPEN` 后）与成员每次 `MEMBER_JOIN/MEMBER_RESUME` 成功后，若 HELLO 通告支持 VLAN，在标记 `online` 之前同步发送 `VLAN_ROOM_LIST`（最多 2 次尝试；暂时性失败转后台退避重试：100ms 起翻倍封顶 2s，直到成功/不支持/连接关闭）。首次进入 `StateOnline` 时通常已完成同步；界面应以 `VLANStatus.Supported && Synced && Connected` 判断就绪、以 `Active` 判断能否收发。同步失败不影响既有 online/邀请/中继逻辑，由后台重试补齐。
- **角色变化**：`admin↔player` 租约保留；降级为访客时服务端清除租约并广播，客户端应用后 `MyLease/MyRoom=nil`、`Active=false`、`EventVLAN` 触发桌面停用 helper；在收到事件前，`applySnapshot` 发现角色变访客会立即撤销活动代次（`Active=false`、发送 `FORBIDDEN`）。
- **成员被踢/网络删除/身份作废**：写入终态并清空该网络 VLAN 快照、租约与活动代次（`Rooms/Leases=[]`、`MyLease=nil`、`Active=false`），广播 `EventVLAN`；`SendVLANPacket` 返回 `NOT_CONNECTED`（或 `CLOSED`）。
- **房间更新/删除**：成功响应/事件应用后，自身租约消失 → `MyLease/MyRoom=nil`、`Active=false`、活动租约与重组缓冲清空，广播 `EventVLAN`；后续 `SendVLANPacket` 返回 `VLAN_NOT_JOINED`（访客 `FORBIDDEN`）。重新 `JoinVLAN*` 后恢复。
- **成员/房主断线（非终态）**：本地立即 `Synced=false/Active=false` 并广播 `EventVLAN`；`MyLease/MyRoom` 保留最近已知值仅用于展示与重连对账（**不得据此发送/接收**）。服务端保留租约（离线不转发）。连接关闭时旧连接的活动租约代次、重组缓冲与发送 `msg_id` 计数器全部丢弃。
- **重连（`MEMBER_RESUME` / `NETWORK_OPEN`）**：新连接重新协商能力（HELLO，必要时 `CAPABILITY_QUERY`），重新 `VLAN_ROOM_LIST` 取回快照；若原租约仍存在 → `Active=true` 且分配新活动代次（即使 IP/mode 不变），数据面恢复；若租约已被清理/不再合法 → `MyLease=nil`、`Active=false` 并广播 `EventVLAN`（桌面停用 helper）。旧连接/旧代次已入队的接收包在交付前被跳过，不会混入新会话。
- **服务端重启**：客户端自动重连并按上述流程恢复；租约/房间/时间戳由服务端持久化恢复（客户端不落盘 VLAN 状态）。

### 20.6 覆盖层 IPv4 数据通道

```go
func (m *Manager) SetVLANPacketHandler(h func(VLANPacket)) error // 传 nil 清除；Close 后返回 CLOSED
func (m *Manager) SendVLANPacket(networkID string, ipPacket []byte) error
```

- **发送**（`SendVLANPacket`）：把完整 IPv4 包经现有已认证 QUIC 连接的 DATAGRAM（kind=2）发送到当前租约房间，不新开流/连接/端口。前置校验：网络存在/已连接（否则 `NETWORK_NOT_FOUND`/`NOT_CONNECTED`）、服务端支持 VLAN（`VLAN_UNSUPPORTED`）、当前连接已同步且有租约（`VLAN_NOT_JOINED`）且角色非访客（`FORBIDDEN`）、长度 ≤ `min(1500, 服务端通告 max_packet_size)`、`protocol.ParseIPv4Packet` 合法、IPv4 源地址 == 当前租约 IP（否则 `INVALID_ARGUMENT`，计入 `SendRejected`）；`Close` 后 `CLOSED`。分片用 `protocol.FragmentVLAN`，数据报大小上限 = `min(1200, 服务端通告 max_datagram_size, limits.max_datagram_size)`（并受 `VLANCapability.Validate` 约束），分片数 ≤ `min(4, 服务端通告 max_fragments)`；每个完整 IPv4 包分配递增 `msg_id`（随机非零起点，重连/租约变化重置），全部分片共用；逐片 `SendDatagram` 非阻塞，失败/连接关闭按 DATAGRAM 不可靠语义丢弃（计入 `SendDropped`，不重传、不阻塞控制流），返回 `nil` 表示已按序交给 QUIC。**无租约/未加入/旧服务端/未同步时拒绝且不排队旧包**。
- **接收**：`relayConn.handleDatagram` 以 `protocol.PeekDatagramKind` 分用——kind=1 走既有 UDP 中继逻辑（完全不变），kind=2 走 `handleVLANDatagram`，其他丢弃。校验链（全部静默丢弃并计入 `ReceiveDropped`，不关闭连接、不阻塞接收循环）：数据报长度 ≤ 活动租约协商的 `max_datagram_size` 且 ≤1200；`DecodeVLANDatagram` 全规则；外层 `network_id/room_id` 必须等于当前活动租约、`src_ip` 必须是房间子网内可用主机地址且不是本机租约 IP（网络地址/广播地址/子网外/自己拒绝）；按 `(network,room,src_ip,msg_id)` 的 `protocol.VLANReassembler`（每连接独立、默认 64 未完成/5s 超时/最旧淘汰；租约变化或断开时整体重置）；完整包 `ParseIPv4Packet` 且内层源 == 外层 `src_ip`；目的只允许本机租约 IP、房间子网广播、受限广播 `255.255.255.255`、`224.0.0.0/4` 组播（其他单播/网络地址/子网外/保留地址丢弃）。通过后以活动代次标记入队。
- **回调解耦/顺序/背压/关闭安全**：`relayConn.receiveDatagrams` 只做非阻塞入队到有界 FIFO（`Options.VLANReceiveQueue`，默认 256 个完整包）；单独 dispatcher goroutine 串行调用 `SetVLANPacketHandler` 注册的回调（同一时刻仅一个回调、FIFO 交付顺序与重组完成顺序一致；回调内不得同步调用 `Manager.Close`）。队列满时丢弃**新**包（Drop-New，已入队顺序不变）并计入 `QueueDropped`；未注册回调同样丢弃并计 `QueueDropped`。旧连接/旧租约代次已入队的包在交付前再次核验活动代次，失效则跳过（不调用回调）。`Close` 关闭停止信号：不再调用回调（正在执行的回调无法中断），且不等待回调返回（避免用户回调阻塞导致 Close 卡死）。
- **统计**（`VLANDataStats`，只在运行时内存累加，Close 后仍可读）：`PacketsSent`（进入分片发送流程的完整包）、`DatagramsSent`（`SendDatagram` 成功片数）、`SendDropped`（发送失败/连接关闭丢弃的片数）、`SendRejected`（被拒绝的发送调用次数）、`PacketsReceived`（通过全部校验并成功入队的完整包）、`ReceiveDropped`（无效数据报/重组失败/来源或目的过滤/旧代次丢弃的计数）、`QueueDropped`（队列满/无回调丢弃的完整包）。
- **不改既有数据面**：UDP 中继 `DatagramKindUDP=1`、TCP 流中继、加密/认证、控制请求限流与 `Limits` 语义保持原样；VLAN DATAGRAM 仅在活动 VLAN 租约存在时才会被接收/发送。

### 20.7 错误码与中文说明（`ErrorText` 已映射）

| 代码 | 客户端/协议含义 |
|---|---|
| `VLAN_UNSUPPORTED` | 服务端不支持/未启用 VLAN（旧服务端 `UNSUPPORTED_MESSAGE` 亦映射为此码；非致命 `*Error`，可提示升级服务端）。`ErrCodeVLANUnsupported` 常量同值。 |
| `VLAN_ROOM_NOT_FOUND` | 房间不存在（UPDATE/DELETE/JOIN/LEASE_REQUEST/详情；LEAVE 不返回） |
| `VLAN_ROOM_LIMIT` | 达到通告的 `max_rooms_per_network` |
| `VLAN_ROOM_NAME_CONFLICT` | 同网络已有同名房间 |
| `VLAN_SUBNET_CONFLICT` | 子网与同网络其他房间重叠 |
| `VLAN_INVALID_SUBNET` | 子网非规范 IPv4 CIDR/RFC1918 私网/前缀不在 `/16../29` |
| `VLAN_INVALID_RANGE` | 自动池/静态范围非法（越界、倒置、含网络/广播地址、静态与自动池重叠、只填一端） |
| `VLAN_NOT_JOINED` | 当前未加入该房间/无有效租约（LEASE_REQUEST、无租约发送） |
| `VLAN_ALREADY_JOINED` | 已在其他房间持有租约（全局单房间）或同房间不同 mode/IP 重复 JOIN |
| `VLAN_POOL_EXHAUSTED` | 自动池无空闲地址 |
| `VLAN_LEASE_LIMIT` | 达到通告的 `max_leases_per_room` |
| `VLAN_IP_CONFLICT` | 请求的静态 IP 已被房间内其他参与者占用 |
| `VLAN_IP_NOT_ALLOWED` | 静态 IP 不在房间允许的静态范围内 |
| `FORBIDDEN` / `BAD_REQUEST` / `INVALID_ARGUMENT` / `NOT_CONNECTED` / `NETWORK_NOT_FOUND` / `CLOSED` / `TIMEOUT` / `CANCELED` / `PROTOCOL_ERROR` | 复用既有代码：权限（访客/玩家越权）、字段语义/格式、参数格式、未连接/未同步、网络不存在、已关闭、ctx、非法快照/能力结构 |

`client.Error` 的 `Code` 为上述稳定代码、`Message` 为中文说明（不含载荷/密钥）；`IsTerminal(err)` 对协议业务错误按既有 `mapAPIError` 语义（`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 可重试，其余业务错误为 true），`VLAN_UNSUPPORTED` 为非终态。

### 20.8 使用示例

```go
// 1) 订阅事件：EventVLAN/VLAN 携带全量 VLANStatus；桌面据此驱动 helper enable/disable/update_lease。
events := m.Subscribe()
defer m.Unsubscribe(events)
go func() {
    for ev := range events {
        if ev.Type == client.EventVLAN && ev.VLAN != nil {
            // ev.VLAN.Active && ev.VLAN.MyLease != nil → helper enable/update_lease(ev.VLAN.MyLease.IP, ...)
            // !ev.VLAN.Active || ev.VLAN.MyLease == nil → helper disable（断线/降级/被踢/房间删除/校正）
        }
    }
}()

// 2) 注册接收回调（先于启用 helper；回调内只把完整 IPv4 包交给 IPC，不要阻塞）。
if err := m.SetVLANPacketHandler(func(p client.VLANPacket) {
    // p.Packet 为完整 IPv4 包（已校验/重组）；p.NetworkID/p.RoomID/p.SrcIP/p.DstIP 供诊断
}); err != nil { /* CLOSED */ }

// 3) 房主/管理员：查询能力、房间 CRUD、加入房间（自动/静态租约）。
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
caps, err := m.QueryCapabilities(ctx, nid) // 旧服务端：caps.VLANSupported=false, caps.Source="hello", err==nil
if err != nil { /* INVALID_ARGUMENT/NETWORK_NOT_FOUND/NOT_CONNECTED/PROTOCOL_ERROR/... */ }
if caps.VLANSupported {
    vs, err := m.CreateVLANRoom(ctx, nid, client.VLANRoomInput{
        Name: "主房间", Subnet: "10.42.0.0/24",
        PoolStart: "10.42.0.10", PoolEnd: "10.42.0.20",
        StaticStart: "10.42.0.100", StaticEnd: "10.42.0.110",
    })
    roomID := vs.Rooms[0].RoomID.String()
    vs, err = m.JoinVLANAuto(ctx, nid, roomID) // MyLease = 10.42.0.10 auto, Active=true
    vs, err = m.RequestVLANLeaseStatic(ctx, nid, roomID, "10.42.0.100") // 同房间变更静态 IP
    err = m.SendVLANPacket(nid, ipPacket) // 完整 IPv4 包：src 必须 == vs.MyLease.IP
    vs, err = m.LeaveVLAN(ctx, nid, roomID) // 幂等
}

// 4) 错误分支（按 Code，不解析 Message）：
switch client.ErrorCode(err) {
case client.ErrCodeVLANUnsupported: // 旧服务端/未启用：提示升级服务端；连接仍可用
case "VLAN_ALREADY_JOINED":         // 已在其他房间：先 LeaveVLAN 再 Join
case "VLAN_IP_CONFLICT", "VLAN_IP_NOT_ALLOWED", "VLAN_POOL_EXHAUSTED", "VLAN_LEASE_LIMIT": // 调整静态 IP/mode 或选择其他房间
case "VLAN_ROOM_NOT_FOUND":         // 刷新 VLANStatus/Rooms 后重试
case client.ErrCodeTimeout, client.ErrCodeCanceled: // ctx 到期/取消
}
```

CLI（与客户端核心同一 API；`--json` 输出机器可读结果）：

```text
gamelink-client vlan capabilities --network ID     # CAPABILITY_QUERY；旧服务端 vlan_supported=false（退出码 0）
gamelink-client vlan status --network ID           # 能力/限额/同步/Active/房间/租约/自身租约/数据面计数
gamelink-client vlan refresh --network ID          # VLAN_ROOM_LIST 刷新
gamelink-client vlan rooms --network ID            # 房间列表（--json 输出数组）
gamelink-client vlan room --network ID --room ID   # 房间详情 + 租约（含 ← 本机）
gamelink-client vlan create --network ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]
gamelink-client vlan update --network ID --room ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]
gamelink-client vlan delete --network ID --room ID
gamelink-client vlan join --network ID --room ID [--mode auto|static] [--ip IP]
gamelink-client vlan leave --network ID --room ID
gamelink-client vlan lease --network ID --room ID --mode auto|static [--ip IP]
gamelink-client vlan stats --network ID
gamelink-client vlan listen --network ID [--seconds N]   # 打印收到的完整 IPv4 包（JSON 行或十六进制），到时退出
```

### 20.9 测试与验证证据（客户端范围）

- **单元测试（不触网）**：
  - `client/vlan_unit_test.go`：版本/13 个 VLAN 错误码中文映射、能力解析（旧服务端/去重/缺结构/非法限额/拷贝隔离）、VLAN 快照响应类型映射、`vlanError` 映射（`UNSUPPORTED_MESSAGE`→`VLAN_UNSUPPORTED`、业务码保留、取消/超时）、房间输入/租约选项校验、运行态状态机（能力获知/丢失、快照校验与拒绝、`MyLease/MyRoom` 推导、活动代次按连接 epoch/租约身份分配、角色降访客撤销、能力变更采用较小 `max_datagram_size`）、`SendVLANPacket` 无连接预检与活动租约校验、接收路径（单/多/乱序/重复/3 分片重组、来源/目的/头部分片过滤、租约变化清空重组缓冲、`msg_id` 随机起点）、队列背压（Drop-New 但不乱序/重复、回调阻塞时接收非阻塞、旧代次入队包跳过、空回调计 `QueueDropped`）。
  - `client/vlan_test_helpers_test.go`：纯测试辅助（IPv4 构造/收集器）。
  - `client/vlan_oldserver_test.go`：最小化旧服务端仿制品（无 capabilities/vlan、对 `CAPABILITY_QUERY` 返回 `UNSUPPORTED_MESSAGE`）验证 HELLO 上报 2.0.6+`["vlan"]`、明确不支持状态、查询回退（非错误、连接存活）、所有 VLAN 操作返回非终态 `VLAN_UNSUPPORTED`、旧服务端收到 0 个 `VLAN_*` 请求。
- **真实服务端集成测试**（`server.New` 进程内真实 gamelink/2 QUIC；合成证书/设备指纹；additional override `server.Options.VLANCapability` 验证通告限额/分片协商）：
  - `client/vlan_integration_test.go`：能力查询/权限/错误映射；房间 CRUD 角色矩阵（房主/管理员可，玩家/访客 `FORBIDDEN`）、参数校验码、名称/子网冲突、房间上限、全量更新、详情、删除与全端收敛；加入/离开/全局单房间（同网络与跨网络房主）、访客拒绝、自动池最小空闲、幂等时间戳、静态冲突/不允许/池耗尽、租约变更（`auto`↔`static`）、`assigned_at` 保持/`updated_at` 刷新；能力覆盖（`max_rooms_per_network=1`/`max_leases_per_room=2`/`max_datagram_size=576`）下上限与 3 分片重分片收发。
  - `client/vlan_data_integration_test.go`：真实服务端多客户端数据面——单播（含 1320/1500 字节分片重组、双向）、子网定向广播、受限广播、组播（224.0.0.251/239.255.255.250/224.0.0.1）仅同房间其他成员（不回发送者、不达访客）；无效目的（子网外/公网/网络地址/无租约主机/保留地址）丢弃；客户端源地址/校验和/截断/IPv6/空/超长拒绝与计数；房间隔离（R1↔R2 广播/组播/单播/跨房间目的均不泄露、无出口网关）、旧 IP 释放后不投递、仅房主在房间时广播不外泄。
  - `client/vlan_lifecycle_integration_test.go`：`state_file` 含 `vlan` 字段、服务端重启后各端自动重连恢复同一租约/房间/数据面；成员 `StopNetwork` 离线期间本地 `Active=false` 保留最近租约展示、服务端保留租约但不转发、`ConnectNetwork` 恢复同一租约与数据；客户端重开恢复；角色 `admin↔player` 保留租约、降级访客/踢出租约清理与 `EventVLAN`、重新晋升后需重新加入；房主 `NETWORK_DELETE` 后成员终态 `NETWORK_DELETED`、本地 VLAN 快照/租约/权限清空并广播 `EventVLAN`、后续 VLAN 操作 `NOT_CONNECTED`；房间更新移除不再合法租约（保留合法租约）并触发 `EventVLAN`、删除房间清空全部租约与拒绝发送；房主与管理员并发创建 4 个房间后四个客户端快照收敛一致；回调阻塞时 `Close` 及时返回且关闭后不再回调、`Close` 后只读 API 可用/写入返回 `CLOSED`；并发发送 12 包无丢失/重复、并发读取+并发 `Close` 无死锁。
- **验收命令（本机执行记录见任务报告）**：`pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1`、`gofmt -l client cmd/gamelink-client`、`vet ./client/... ./cmd/gamelink-client/...`。
- **未实跑边界**：客户端核心只覆盖协议层/内存状态与 QUIC DATAGRAM 编解码收发；**未运行**真实 Wintun 驱动、`GameLinkVlanHelper` 命名管道 IPC/UAC/防火墙/休眠唤醒、真实双机 LAN 的 mDNS/SSDP 发现、官方扩展在线下载/签名安装（属 ext-dev/gui-dev 与 QA）。本机 Windows 已用工作区 `.tools/mingw` 的 gcc 执行 `CGO_ENABLED=1 go test -race ./client/ ./cmd/gamelink-client/ -count=1`（两包均 `ok`，0 DATA RACE），以及 VLAN 用例 `-race` 定向与 `-count=5` 重复；Linux 外部 `-race`/完整 `tests/` QA 门禁仍由 QA/复测执行。旧服务端兼容以最小化旧服务端仿制品验证，未运行真实 v0.2.4 二进制（协议形状一致）。

## 21. v0.2.6 补丁说明（客户端域：LN-R025-01 端口夹具、LN-R025-02 失败原因兜底、LN-R025-03 VLAN 数据面就绪顺序）

> 依据 v0.2.5 外部 Linux 复测报告 `retest-report-v0.2.5.md` 的 LN-R025-01/02/03，本轮客户端范围仅 `client/`、`cmd/gamelink-client/` 与本文件。**未改动任何公开 API 签名、协议消息/错误码取值、`gamelink/2` 语义、配置/状态格式或 `pkg/` 契约**；协议仍为 `gamelink/2`、`protocol=2`、`ALPN=gamelink/2`、`capabilities=["vlan"]`。

### 21.1 LN-R025-01：client 测试 `freePort` 临时端口复用（测试夹具，仅测试代码）

- **根因**：`client/testenv_test.go:freePort` 仍用 `127.0.0.1:0` bind-close 取 OS 临时端口，不去重；外部 A3.1 第 2 轮 `TestMultiOwnerTCPAndUDP` 连续取端口时 OS 把刚释放的 `40555` 再次分配给同一次 `CreateTunnel` 的另一条隧道，服务端按 `(协议, 外部端口)` 唯一规则正确返回 `PORT_CONFLICT`。`tests/` 的 `qaTestPorts` 修复（v0.2.4 LN-R023-01）此前未移植到 `client/`。
- **修复**：新增仅测试文件 `client/testports_test.go`（不改产品路径），移植并适配 `qaTestPorts` 为 `clientTestPorts`：
  - 按**顶层测试作用域**（`t.Name()` 去掉 `/` 起的子测试后缀）隔离已用端口集合；父/子测试共享同一集合；每个参与的 `*testing.T` 只登记一次 `t.Cleanup`，引用归零才删除作用域条目（`-count=N` 每次重复释放，不累积；client 测试未使用 `t.Parallel`）。
  - TCP 与 UDP 共用同一数值集合（比各协议内唯一更强）；命中已用端口或调用方排除项即重试；重试上限 `clientPortAllocMaxAttempts=1024`，耗尽返回明确错误（`freePort` 包装为 `t.Fatalf`），绝不静默返回重复端口。
  - 真实内核探针 `clientNonEphemeralProbe` 只在非系统临时范围 `[20000, 29999]` 内随机起点顺序轮转候选（低于 Linux 32768 / Windows/macOS 49152 的临时端口起点），每个候选在 `127.0.0.1:<port>` 上按协议真实 bind 后立即 Close：忙/wildcard 候选被跳过，**不长期占位**（不影响真实 relay 在 `127.77.x.y:<port>` 上绑定同名端口）。
  - `freePort(t, network)` 改为经 `clientTestPorts.alloc`（保留签名；全部 30 处 `"tcp"` + 10 处 `"udp"` 调用点自动覆盖，包括同一参数列表内连续多次调用的复合表达式）。**本地回显 `startTCPEcho`/`startUDPEcho` 的 `127.0.0.1:0` 动态端口保留**（监听 socket 全程占位、不在测试内显式复用）。
  - `newTestServerWithOptions` 的进程内测试服务端监听 UDP 端口也改由同一分配器预留（`reserveClientTestListenPort`，`[20000,29999]`、登记到当前测试作用域）：服务端监听端口与 `freePort` 的隧道外部/本地端口互不重名，并避开 OS 临时端口段（重启/重连窗口不会被新 QUIC wildcard socket 抢占该固定监听端口）；`restart()` 沿用同一 `cfg.Listen`。
- **新增回归（`client/testports_test.go`）**：`TestClientPortAllocatorRealSockets`（512 TCP + 512 UDP + 复合连续调用全部唯一且在范围内，返回后可立即按协议重新绑定 = 不占位）、`TestClientPortAllocatorProbeSkipsBusyCandidates`（真实内核同地址忙候选跳过；Linux 强制 wildcard 互斥时 0.0.0.0 占用同样跳过，Windows 内核不强制时明确记录并跳过该子断言）、`TestClientPortAllocatorSimulatedRecyclingKernel`（确定性“立即复用”恶劣内核：对照旧策略必重名；新分配器 TCP/UDP 混合 64 个全唯一、池耗尽 1024 次后明确报错、探针/协议错误上抛）、`TestClientPortAllocatorExclusionAndCleanup`（排除项登记与脚本化重试、常量复用失败闭合、清理释放）、`TestClientPortAllocatorSubtestScopeShared`（父子/兄弟子测试共享作用域）、`TestClientPortAllocatorConcurrent`（32 并发 ×8 全唯一且不占位）、`TestClientPortAllocatorRangeBoundaryAndScopeRelease`（范围/单端口边界/非法区间 panic/`freePort`+监听预留共享集合/子测试清理后作用域归零）。
- **未弱化**：`TestMultiOwnerTCPAndUDP` 及全部 `PORT_CONFLICT`/配额/锁/回显断言原样保留；未删除/跳过/减少任何轮次，未新增固定 sleep，未放大任何超时。

### 21.2 LN-R025-02：权威失败响应帧未送达时的 `; code=` 兜底分类（客户端运行时 + 测试夹具）

- **根因（客户端侧）**：服务端在 MEMBER_JOIN/MEMBER_RESUME/HOST_AUTH/HELLO 失败路径先写权威失败响应帧再关闭 QUIC；高负载/短冲刷窗口下客户端可能只拿到 `ConnErrAuthFailed(0x1002)` 等关闭码而未读到失败帧，旧分类只能按关闭码回退为通用 `UNAUTHORIZED`（外部 LN-R025-02：QA02 期望 `INVITE_INVALID` 实得 `UNAUTHORIZED`；QA03 期望 `DEVICE_BANNED` 实得 `UNAUTHORIZED`）。此外 `client/` 测试夹具 `newTestServer` 与 VLAN 能力覆盖用例把 `FlushDelay` 设为 5ms，而生产默认 `server.DefaultFlushDelay=75ms`，使夹具比生产更易触发该窗口。
- **服务端配合（t3，server 域）**：权威失败响应帧写出后保持连接等待对端确认（有界 `DefaultFailCloseGrace=1s`）再关闭，关闭 reason 统一追加 `; code=<API错误码>`（仅公开 API 错误码）；事件关闭 `kicked`/`network deleted`/`replaced`/`server shutdown` 与无失败帧立即关闭不追加后缀；关闭码全部保持不变。客户端读取失败响应后立即 `closeQuietly` 即是对服务端的确认，无需在关闭后 sleep/drain。
- **客户端修复（新增 `client/failframe.go`）**：
  - `failCloseAPICode(reason)`：取 remote `CONNECTION_CLOSE` reason 中**最后一个** `"; code="` 之后的部分，要求长度 1..64 且仅含大写字母/数字/下划线；空值、小写、连字符、空格、尾随标点/换行、超长、Unicode 一律拒绝返回空串（不猜测、不覆盖真实关闭码语义）。
  - `failCloseAPIErrorFrom(closedErr)` / `failCloseAPIError(cc)`：从 `appErrorOf(cc.closedError())` 的 reason 还原等价 `*protocol.APIError{Code: ...}`（只带公开 Code；message/retry_after_ms 仅存在于失败帧内）；非 `ApplicationError`、nil、无后缀均返回 nil。
  - 分类入口（`classifyMemberJoinError` → 纯函数 `classifyMemberJoinFailure` + `memberJoinAPIError`；`classifyMemberResumeError` → `classifyMemberResumeFailure`；`classifyHostAuthError` → `classifyHostAuthFailure`；`controlConn.hello`）：**仅在 `errors.As` 未取得 `*protocol.APIError` 失败帧时**才使用兜底码，并走与收到失败帧完全相同的分类逻辑——join：`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态、其余终态；resume：`DEVICE_BANNED` 终态、`FINGERPRINT_MISMATCH`→`FINGERPRINT_CHANGED` 终态、`MEMBER_NOT_FOUND`/`NETWORK_NOT_FOUND` 终态、`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态可重试、其余按 `mapAPIError`；host auth：`UNAUTHORIZED` 终态、`RATE_LIMITED`/`SERVER_BUSY` 非终态；HELLO：`UNSUPPORTED_VERSION` 等按 `mapAPIError`。**有失败帧时始终以帧为准**（帧内 `message` 与 `retry_after_ms` 优先于无字段的关闭原因码）；旧服务端无后缀/非法后缀保持既有按关闭码回退（`AUTH_FAILED` → 通用 `UNAUTHORIZED` 与旧文案）。**未更改任何错误码取值或既有帧路径分类**；`classifyMemberCloseError`（已建立连接的事件关闭：踢出/网络删除/going away 等）不变。
- **夹具恢复生产默认**：`client/testenv_test.go:newTestServer` 改为 `server.Options{}`（`FlushDelay=75ms`、`FailCloseGrace=1s`）；`client/vlan_integration_test.go` VLAN 能力覆盖用例改为仅 `server.Options{VLANCapability: &capDef}`；`cmd/gamelink-client/main_test.go` CLI 端到端夹具改为 `server.Options{}`。client/CLI 测试不再使用 5ms 短冲刷加速，未弱化/改写任何失败错误码期望。
- **新增回归（`client/failframe_test.go`）**：
  - `TestFailCloseAPICodeParsing`（41 个表项：全部服务端可附加码、最后一个后缀生效、事件/旧服务端/无失败帧关闭返回空串、空/小写/混合大小写/连字符/空格/尾随标点/换行/超长/Unicode/NUL 拒绝、64 字符边界、纯 error 不解析）。
  - `TestFailCloseTokenFallbackClassification`（join/resume/host 三组：`INVITE_INVALID`/`DEVICE_BANNED`/`FINGERPRINT_MISMATCH`→`FINGERPRINT_CHANGED`/`MEMBER_NOT_FOUND`/`NETWORK_NOT_FOUND`/`UNAUTHORIZED` 终态；`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态；旧服务端无后缀回退 `UNAUTHORIZED` 旧文案；非法后缀忽略；**有帧优先**且帧的 `RetryAfterMS` 保留）。
  - 端到端 `TestFailCloseTokenFallbackMemberJoin`（最小仿制对端在 MEMBER_JOIN 故意不写失败帧、仅以 `auth failed; code=INVITE_INVALID` / `auth rate limited; code=RATE_LIMITED` 关闭 → `ImportInvite` 分别得到终态 `INVITE_INVALID` / 非终态 `RATE_LIMITED`；无后缀 `auth failed` → 旧 `UNAUTHORIZED`；HELLO `unsupported protocol version; code=UNSUPPORTED_VERSION` → `UNSUPPORTED_VERSION`，无后缀仍为旧连接错误）、`TestFailCloseTokenFallbackMemberResumeEndToEnd`（真实加入在线后停止真实服务端、同证书同地址仿制对端在 MEMBER_RESUME 仅以 `auth failed; code=DEVICE_BANNED` 关闭 → 成员网络进入终态 `DEVICE_BANNED`）、`TestFailCloseTokenFallbackHostAuthEndToEnd`（HOST_AUTH 无帧 `; code=UNAUTHORIZED` → 终态 `UNAUTHORIZED` 且为 API 错误码文案；无后缀保持旧“建房密钥与服务端不匹配”文案）。

### 21.3 LN-R025-03：VLAN 重连数据面就绪顺序（客户端运行时 + 集成测试确定性屏障/按 UDP 语义重试）

- **现象与本地复现**：外部 A3.1 第 8 轮（4 vCPU 高负载）`TestVLANPersistenceServerRestartAndMemberReconnect` 在 `admin receives data after resume` 8s 超时；定向 `-race -count=10` 10/10 PASS。本机 WSL2 Linux 真实 `-race` + `taskset -c 0-3` + 16 个 CPU 干扰进程运行修复前代码 `-count=100`：**60 PASS / 40 FAIL**，其中 38 次 `timed out waiting for admin receives data after restart`（与外部 “after resume” 同一类重连后首包丢失），2 次 `host VLAN status wrong after restart: active=false synced=false`。带诊断日志的定位记录（`GL_VLAN_DEBUG` 包内/仿制对端临时插桩，仅用于诊断副本，不入库）确认两类根因：
  1. **测试就绪屏障缺陷（主因，可稳定复现）**：`vc.env.restart()`（`shutdown`+`start` 同步返回）后测试立即 `waitStatus(StateOnline && Connected)` + `waitVLANActive`。高负载下客户端尚未处理旧连接的 `server shutdown` 关闭通知，旧连接的残留 `online/Connected/Active` 仍满足等待条件，测试提前在**正在关闭的旧连接**（`gen=1`、旧 relay/旧 QUIC conn）上调用一次 `SendVLANPacket(after)`；`SendDatagram` 返回 nil 计入 `DatagramsSent`，服务端却已停止/连接已死，QUIC DATAGRAM 不重传 → admin 新连接永远收不到 → 8s 超时；随后客户端才观察断开并重连（`epoch=2`、新 relay `gen=2`）并重新 Active。同一窗口也会让后续租约一致性断言读到 `connected=false/vlanSynced=false`（2 次 `host VLAN status wrong`）。
  2. **客户端运行时 Active 可见性早于 relay 数据面武装（真实运行时窗口）**：旧 `session.refreshVLANRelay` 先 `vlanActiveLeaseFor`（发布 `vlanActiveGen` → `VLANStatus.Active=true` 立即对外可见，`SendVLANPacket` 预检放行）并释放 `m.mu`，之后才调用 `relay.setVLANLease` 武装 `relayConn.vlanActive/vlanReasm`。高负载下 goroutine 可在两步之间被抢占：观察者看到 `Active=true` 后发出的首包到达对端 relay 时 `vlanActive==nil`，`handleVLANDatagram` 直接静默返回（甚至不计 `ReceiveDropped`），DATAGRAM 不重传即丢失。这对应外部 “MEMBER_RESUME 后 waitVLANActive 通过 → 房主单包 → 8s 超时”的窗口（修复前成员重连同样经过 `vlanAfterOnline`）。
- **运行时修复（`client/vlan_state.go`、`client/vlan_data.go`）**：
  - `vlanActiveLeaseFor` 拆为加锁包装 + 持锁实现 `vlanActiveLeaseForLocked`（原语义/签名保持，单元测试与 `epoch=0` 清理路径不变）。
  - 新增 `Manager.armVLANDataPlane(nid, epoch, relay)`：在**同一个 `m.mu` 临界区**内依次 `vlanActiveLeaseForLocked`（计算并发布 `vlanActiveGen`）→（仅测试钩子 `testHooks.beforeRelayArm`）→ `relay.setVLANLease(nid, a)` 武装 relay 收发数据面；`session.refreshVLANRelay` 有当前连接时只走该函数。因 `VLANStatus` 读取、`SendVLANPacket` 预检、VLAN 回调 dispatcher 的 `vlanPacketStillActive` 检查全部需要 `m.mu`，且 relay 接收路径 `handleVLANDatagram` 在 `r.mu` 内看到的活动租约已由同一临界区武装：不存在“公开 `Active=true`/发送放行 而 relay 尚未就绪”的中间态。`Active=true` 严格蕴含当前连接可收发（含发送路径：`SendVLANPacket` 通过预检后 `relay.vlanActive` 必已设置，或 relay 已关闭时返回 `NOT_CONNECTED`）。
  - `relayConn.setVLANLease` 返回 bool：relay 已关闭时不做改动并返回 false；`armVLANDataPlane` 在 `a!=nil && !armed` 时撤销本次发布的 `vlanActiveGen`（不把已关闭连接显示为 Active）。锁序 `m.mu → relayConn.mu`：`setVLANLease` 只触碰 relay 自身状态，relay 侧所有需要 Manager 锁的操作（`addVLANStat`/`enqueueVLANPacket`/`setListenErrors`/`recordRelayError` 等）均在释放 `r.mu` 之后执行，无反向嵌套。未改动公开 API/状态字段/事件语义；`Options.testHooks` 仅新增包内未导出的 `beforeRelayArm`（生产恒 nil）。
- **确定性回归（新增 `client/vlan_ready_regression_test.go`：`TestVLANActiveVisibilityNotAheadOfRelayReady`）**：管理员 `StopNetwork` 离线后重新 `ConnectNetwork`，经包内测试钩子 `beforeRelayArm` 在“新活动租约已计算、relay 尚未武装”的临界点（修复后位于 `armVLANDataPlane` 的 `m.mu` 临界区内）停住；此时确定性断言 ① `admin.mgr.VLANStatus(nid)` 不得返回 `Active=true`（读取被同一锁阻塞到武装完成，或返回 `Active=false`，两者均接受）；② 房主此刻立即单包 `SendVLANPacket`（不重试），放行临界区后该包必须被管理员收集器收到且 `ReceiveDropped==0`，随后再发包也正常送达。修复前（Active 先发布、发送不阻塞）包会在 relay 武装前到达并被静默丢弃、等待超时；若实现绕过 `armVLANDataPlane` 原子武装，钩子永不触发同样失败。同步点全部为通道门闩，150ms 仅用于“不得提前返回 Active=true”的否定性断言，无固定 sleep 参与成功路径同步。
- **测试修复（`client/vlan_lifecycle_integration_test.go`、`client/vlan_test_helpers_test.go`、`client/testenv_test.go`）**：
  - **确定性重启屏障**：`vc.env.restart()` 前记录 `h/admin/player` 的会话连接代次（新增测试辅助 `clientConnEpoch`：按 `memberSessions`/`hostSessions` 读取 `session.connEpoch`，每次 `setConnected` 新 QUIC 连接认证成功递增）；`restart()` 后先以 `waitFor(12s)` 等待 `connEpoch > 重启前值`（证明客户端已处理旧连接断开并完成新连接认证，不会命中旧连接残留状态），再等待 `StateOnline && Connected` 与 `waitVLANActive`（v0.2.6 起 Active 原子蕴含新 relay 已武装）。成员重连阶段仍由 `StopNetwork` 同步清理 + `ConnectNetwork`（在线后）+ `waitVLANActive` 保证新连接。
  - **按 UDP 语义重试发送**：新增 `sendVLANPacketUntilDelivered`（`vlanTestTimeout=8s` 不变，每 200ms 重发同一完整 IPv4 包、5ms 轮询收集器，交付立即停止；最终失败附带尝试次数与发送端 `PacketsSent/DatagramsSent/SendDropped` 诊断）。仅用于 `TestVLANPersistenceServerRestartAndMemberReconnect` 中“期望最终送达”的正向恢复断言（before-restart、after-restart、host→player、离线期间 sentinel、after resume）；**离线期间发往 admin 的 `offlinePkt` 仍单次发送**（不补发/不重试），“离线期间不转发、不补发旧包”的负向断言与 `assertNoExact`/计数断言保持不变；`SendVLANPacket`/`SendDatagram` 失败按不可靠语义丢弃并计数的独立单元断言仍保留在 `client/vlan_unit_test.go`。不放大 8s、不删除/跳过任何断言、不新增固定 sleep 同步。

### 21.4 版本与证据（客户端域，本机实跑）

- **版本**：`client.ClientVersion = "2.0.6"`（`client/client.go`）；CLI `version`/`--json version` 输出 `version=2.0.6`、`protocol=2`、`alpn=gamelink/2`、`capabilities=["vlan"]`；`--help` 标题与包注释更新为 v0.2.6（`cmd/gamelink-client/main.go`）；HELLO 上报 `client_version="2.0.6"`、`protocol=2`、`capabilities=["vlan"]`；同步 `client/vlan_unit_test.go`、`client/vlan_oldserver_test.go`、`cmd/gamelink-client/main_test.go` 版本断言。协议/消息/错误码/配置格式均未变。
- **Windows 本机（go1.27.5 windows/amd64）**：
  - `pwsh -NoProfile -File scripts/go.ps1 test ./client ./cmd/gamelink-client -count=1 -v`：`ok client 18.782s`、`ok cmd/gamelink-client 2.603s`（72 个顶层 PASS，0 FAIL）。
  - `go test -race ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100`（工作区 mingw gcc 14.0.1，cgo）：`ok client 40.782s`，0 FAIL / 0 DATA RACE / 0 `PORT_CONFLICT`。
  - 全量 `go test -race ./client ./cmd/gamelink-client -count=1`：`ok client 23.771s`、`ok cmd/gamelink-client 6.433s`，0 FAIL / 0 DATA RACE。
  - `go test ./client ./cmd/gamelink-client -count=5 -shuffle=on`：`ok client 102.754s`、`ok cmd/gamelink-client 2.754s`，0 FAIL。
  - 新增回归（端口分配器 7 个顶层 + 子测试、`TestVLANActiveVisibilityNotAheadOfRelayReady`、`TestFailClose*` 含 4 个端到端）全部 PASS；上述 `-race` 全量与定向均覆盖。
- **WSL2 Linux 真实 `-race`（本地 WSL2 发行版 gamelink-diag，go1.27.5 linux/amd64，gcc 13.3；非外部主机）**：
  - 修复前复现：`taskset -c 0-3 go test -race ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=100` + 16 个 CPU 干扰进程 = **60 PASS / 40 FAIL**（38 次 `admin receives data after restart` 超时 + 2 次 `host VLAN status wrong after restart`）。
  - 修复后同命令同负载：**100 PASS / 0 FAIL / 0 DATA RACE / 0 panic**（首轮修复版 `ok client 164.475s`、总 185s；最终代码 `clientConnEpoch` 主机会话 `isAttached` 加固后复跑同负载仍 **100 PASS / 0 FAIL / 0 DATA RACE**，`ok client 139.312s`、总 142s；借助修复后的连接代次屏障 + 原子 Active/relay 武装 + 8s 内 UDP 语义重试）。
  - 全量 `go test -race ./client ./cmd/gamelink-client -count=1`：`ok client 20.031s`、`ok cmd/gamelink-client 2.224s`，0 FAIL / 0 DATA RACE。
  - `go test -race ./client -run 'VLAN' -count=20`：`ok client 253.547s`，0 FAIL / 0 DATA RACE。
  - `taskset -c 0-3 go test -race ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100` + 8 个干扰进程：`ok client 73.080s`，0 FAIL / 0 DATA RACE / 0 `PORT_CONFLICT`。
  - `go test -race ./client -run '^(TestClientPortAllocator|TestVLANActiveVisibilityNotAheadOfRelayReady|TestFailClose|TestVLANPersistenceServerRestartAndMemberReconnect|TestMultiOwnerTCPAndUDP)$' -count=5`：`ok`，0 FAIL / 0 DATA RACE。
  - 端口/重启/中继相关用例多轮（`TestMultiOwnerTCPAndUDP|TestServerRestartAndClientRestartRecovery|TestOwnerRelayDeliversDuringAuthSnapshotWindow|TestNetworkLifecycleLocalVsRemote|TestTunnelLockQuotaRetained|TestTunnelTotalCapClientPrecheck|TestVLANPersistenceServerRestartAndMemberReconnect`）`-count=30`：`ok client 77.870s`，0 FAIL；`-race -count=20`（`TestClientPortAllocator*|TestVLANActiveVisibilityNotAheadOfRelayReady|TestVLANPersistenceServerRestartAndMemberReconnect`）：`ok client 18.844s`，0 FAIL / 0 DATA RACE。
  - `go test ./client ./cmd/gamelink-client -count=5 -shuffle=on`（Linux）：`ok client 87.563s`、`ok cmd/gamelink-client 3.117s`，0 FAIL。
- **最终代码 WSL2 复跑**（`clientConnEpoch` 加固后）：新增/修改回归 `-race -count=5` `ok client 6.615s`；全量 `-race -count=1` `ok client 19.656s`、`ok cmd/gamelink-client 2.171s`；`-count=5 -shuffle=on` `ok client 82.021s`、`ok cmd/gamelink-client 4.013s`；均为 rc=0、0 FAIL、0 DATA RACE（另见 21.4 的 K 复跑 100 PASS）。`n- **静态/交叉**：`gofmt -l client cmd/gamelink-client` 为空；`go vet ./client ./cmd/gamelink-client` 通过；`go build ./client ./cmd/gamelink-client` 通过；`GOOS=linux GOARCH=amd64|arm64 go test -c` 对 `./client` 与 `./cmd/gamelink-client` 均编译成功（仅交叉编译，未在真实 Linux 主机/Docker/systemd 运行）。
- **未实跑边界**：本机仅 Windows 与本地 WSL2 Linux；**未运行**真实 Wintun/桌面 helper/UAC/防火墙/休眠、双机物理 LAN、外部独立 Linux 主机/Docker/systemd/GitHub Actions CI（由 QA/captain 与外部复测完成）；`tests/` 仓库级 QA 门禁（FlushDelay=75ms、QA02/QA03 高压、QA09/QA10 等）由 qa 任务独立执行。`server/` 的失败帧加固（`DefaultFailCloseGrace`、`; code=` reason、`server/failframe_test.go`）与 `tests/`、`docs/protocol.md` 的对应修改属 server-dev/qa/docs-dev，不在本文件范围；客户端兜底解析与 `server/failframe_test.go` 锁定的 wire 格式逐项一致。
