package protocol

// 本文件定义控制流上的全部 JSON 消息、响应数据、事件与公共状态结构（gamelink/2）。
// 所有定长二进制字段（ID、指纹、密钥、签名、nonce、设备指纹哈希）在 JSON 中均为小写十六进制字符串；
// 未知字段必须被忽略以保证前向兼容。所有示例/测试数据均为合成数据。

// RequestHeader 是每个请求载荷的公共字段；响应必须原样回显 id（非零、连接内唯一）。
type RequestHeader struct {
	ID uint64 `json:"id"`
}

// HelloRequest（0x01）是连接建立后的第一条请求。
type HelloRequest struct {
	RequestHeader
	Protocol      int    `json:"protocol,omitempty"` // 客户端协议版本；应为 2（0 视为未携带，由 ALPN 保证）
	ClientName    string `json:"client_name,omitempty"`
	ClientVersion string `json:"client_version,omitempty"`
	Platform      string `json:"platform,omitempty"`
	Role          string `json:"role,omitempty"` // "host" | "member"，仅提示，不得用于授权
	// Capabilities 是客户端可选能力列表（v0.2.5+）；新客户端使用 VLAN 时发送 ["vlan"]。
	// 旧服务端忽略未知字段；新服务端仅向通告了 "vlan" 的已绑定会话推送 EVENT_VLAN_STATE。
	Capabilities []string `json:"capabilities,omitempty"`
}

// ServerHelloData 是 HELLO 成功响应的 data。
type ServerHelloData struct {
	Protocol   int    `json:"protocol"` // 必须为 2
	Nonce      Nonce  `json:"nonce"`    // 32 字节随机挑战，仅本连接有效
	ServerTime int64  `json:"server_time"`
	ServerName string `json:"server_name,omitempty"`
	Limits     Limits `json:"limits"`
	// Capabilities 是服务端可选能力列表（v0.2.5+）；支持 VLAN 的新服务端发送 ["vlan"]。
	// 旧服务端省略该字段 → 新客户端据此判定不支持 VLAN（亦可用 CAPABILITY_QUERY 复核；旧服务端返回 UNSUPPORTED_MESSAGE）。
	Capabilities []string `json:"capabilities,omitempty"`
	// VLAN 是 VLAN 能力与限额；仅当 Capabilities 含 "vlan" 时出现。旧服务端省略。
	VLAN *VLANCapability `json:"vlan,omitempty"`
}

// HostAuthRequest（0x02）由房主在 SERVER_HELLO 之后发送。
type HostAuthRequest struct {
	RequestHeader
	Signature Signature `json:"signature"` // SignHostAuth(priv, nonce)（域标签 gamelink/v2/host-auth）
}

// HostAuthData 是 HOST_AUTH 成功响应的 data。
type HostAuthData struct {
	ServerTime int64  `json:"server_time"`
	HostKeyID  string `json:"host_key_id,omitempty"` // 16 位 hex，仅展示
}

// MemberJoinRequest（0x03）由新成员发送：凭有效邀请码加入，登记设备公钥与设备指纹哈希。
// 成功加入后的角色始终为访客（RoleGuest=4），与邀请者角色无关。
type MemberJoinRequest struct {
	RequestHeader
	NetworkID       NetworkID             `json:"network_id"`
	InviteKey       InviteKey             `json:"invite_key"`         // 邀请码中的 256 bit 邀请密钥明文（TLS 内）
	DevicePublicKey PublicKey             `json:"device_public_key"`  // 设备 Ed25519 公钥
	FingerprintHash DeviceFingerprintHash `json:"fingerprint_hash"`   // 设备指纹哈希（不可逆，仅客户端计算）
	DeviceName      string                `json:"device_name"`        // 只读设备名（ValidName，由客户端上报）
	Nickname        string                `json:"nickname,omitempty"` // 可选昵称；服务端按 NormalizeNickname 后校验
}

// MemberResumeRequest（0x04）由已加入成员发送：以设备私钥签名 + 绑定指纹恢复会话。
type MemberResumeRequest struct {
	RequestHeader
	NetworkID       NetworkID             `json:"network_id"`
	MemberID        MemberID              `json:"member_id"`
	FingerprintHash DeviceFingerprintHash `json:"fingerprint_hash"`
	Signature       Signature             `json:"signature"` // SignMemberResume(priv, nonce, network_id, member_id)
}

// MemberAuthData 是 MEMBER_JOIN / MEMBER_RESUME 成功响应的 data。
type MemberAuthData struct {
	MemberID MemberID     `json:"member_id"`
	Role     Role         `json:"role"` // 认证完成时的当前角色（2/3/4）；新加入为 4
	Network  NetworkState `json:"network"`
}

// NetworkCreateRequest（0x05，房主）新建持久化网络并绑定当前房主会话。
// NetworkID 由房主客户端随机生成（crypto/rand）；Name/DeviceName 必填；Nickname 可选（空=未设置）。
type NetworkCreateRequest struct {
	RequestHeader
	NetworkID  NetworkID `json:"network_id"`
	Name       string    `json:"name"`
	DeviceName string    `json:"device_name"`
	Nickname   string    `json:"nickname,omitempty"`
}

// NetworkOpenRequest（0x06，房主）打开/恢复已有持久化网络并绑定当前房主会话。
// 新会话打开已被另一房主会话持有的网络时执行接管（见协议文档）。
// DeviceName 必填、Nickname 按传入值（空=清空）覆盖宿主资料；Name 非空且不同时更新网络名。
type NetworkOpenRequest struct {
	RequestHeader
	NetworkID  NetworkID `json:"network_id"`
	DeviceName string    `json:"device_name"`
	Nickname   string    `json:"nickname,omitempty"`
	Name       string    `json:"name,omitempty"`
}

// NetworkDeleteRequest（0x07，房主）显式永久删除网络及其成员、邀请记录、隧道、封禁指纹。
type NetworkDeleteRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// NetworkGetRequest（0x08，房主/成员）拉取当前网络快照。
type NetworkGetRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// NetworkData 是全部网络/成员/邀请/隧道状态变更类请求成功响应的 data（返回变更后的权威快照）。
type NetworkData struct {
	Network NetworkState `json:"network"`
}

// NetworkDeleteData 是 NETWORK_DELETE 成功响应的 data。
type NetworkDeleteData struct {
	NetworkID NetworkID `json:"network_id"`
}

// ProfileUpdateRequest（0x09，房主/成员）更新自己的资料：
//   - 房主会话：更新该网络的宿主资料（HostState.DeviceName/Nickname）；
//   - 成员会话：更新自己的成员记录（Nickname；可选 DeviceName）。
//
// Nickname 总是被规范化并应用（空串/仅空白=清空昵称）；DeviceName 非空时校验并更新，空串表示保持不变。
type ProfileUpdateRequest struct {
	RequestHeader
	NetworkID  NetworkID `json:"network_id"`
	Nickname   string    `json:"nickname"`
	DeviceName string    `json:"device_name,omitempty"`
}

// MemberSetRoleRequest（0x0A）修改成员角色。Role 只能为 2/3/4（1 为非法请求值）。
type MemberSetRoleRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	MemberID  MemberID  `json:"member_id"`
	Role      Role      `json:"role"`
}

// MemberKickRequest（0x0B）踢出成员：删除其全部隧道、作废其邀请记录、永久拉黑其设备指纹并断开连接。
type MemberKickRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	MemberID  MemberID  `json:"member_id"`
}

// InviteCreateRequest（0x0C）创建或替换自己的邀请码（每个身份同一时刻至多一张 active）。
// KeyHash 为客户端本地生成的邀请密钥的 InviteKey.Hash()（v2 域分离）；服务端永不接触邀请密钥明文。
// TTLSeconds 必须属于操作者当前角色允许的预设：房主/管理员 {0,86400,259200,604800}；玩家固定 600。
type InviteCreateRequest struct {
	RequestHeader
	NetworkID  NetworkID     `json:"network_id"`
	KeyHash    InviteKeyHash `json:"key_hash"`
	TTLSeconds int64         `json:"ttl_seconds"`
}

// InviteRevokeRequest（0x0D）按权限撤销邀请记录。
type InviteRevokeRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	InviteID  InviteID  `json:"invite_id"`
}

// InviteListRequest（0x0E）按权限返回当前会话可见的邀请记录元数据（永不含邀请密钥明文或哈希）。
type InviteListRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// InviteRecord 是邀请记录的**元数据**（INVITE_CREATE/INVITE_REVOKE 响应、INVITE_LIST 响应与
// EVENT_INVITE_STATE 事件使用）。它绝不包含邀请密钥明文或 key_hash；服务端只保存 key_hash 用于入网比对。
//
// Status 语义：
//   - "active"：当前有效且未过期；每个邀请者至多一条；
//   - "replaced"：被同一邀请者新创建的邀请码替换（InvalidReason="replaced"）；
//   - "revoked"：被主动撤销（InvalidReason="revoked"）；
//   - "expired"：expires_at 非 0 且已到/超过（InvalidReason="expired"；可由服务端在读取时计算）；
//   - "invalid"：因角色变更（"role_changed"）或邀请者被踢出/移除（"inviter_removed"）永久失效。
//
// InviterType 为 "host" 时 InviterID 为零、InviterRole=1；成员创建时 InviterID 为成员 ID、InviterRole 为创建时角色（2 或 3）。
type InviteRecord struct {
	InviteID      InviteID `json:"invite_id"`
	InviterType   string   `json:"inviter_type"`
	InviterID     MemberID `json:"inviter_id"`
	InviterRole   Role     `json:"inviter_role"`
	TTLSeconds    int64    `json:"ttl_seconds"`
	ExpiresAt     int64    `json:"expires_at"` // Unix 秒；0=长期有效（仅房主/管理员可创建）
	CreatedAt     int64    `json:"created_at"`
	Status        string   `json:"status"`
	InvalidReason string   `json:"invalid_reason,omitempty"`
	InvalidatedAt int64    `json:"invalidated_at,omitempty"`
}

// InviteData 是 INVITE_CREATE / INVITE_REVOKE 成功响应的 data。
type InviteData struct {
	Invite InviteRecord `json:"invite"`
}

// InviteListData 是 INVITE_LIST 成功响应的 data；Invites 按 (created_at, invite_id) 升序，空时为 []。
type InviteListData struct {
	Invites []InviteRecord `json:"invites"`
}

// TunnelCreateRequest（0x0F）创建自有隧道（房主/管理员/玩家；访客 FORBIDDEN）。
// 新隧道初始 Enabled=true、无锁、非配额禁用/访客保留；所有者即当前会话对应的身份。
// 同一网络内 service_id 唯一、(protocol, external_port) 唯一、总数受 limits.max_tunnels_per_network 限制；
// 玩家每个成员身份最多声明 PlayerTunnelQuota(2) 条（含禁用/配额禁用）。
type TunnelCreateRequest struct {
	RequestHeader
	NetworkID    NetworkID `json:"network_id"`
	ServiceID    ServiceID `json:"service_id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`
	LocalPort    int       `json:"local_port"`
	ExternalPort int       `json:"external_port"`
}

// TunnelUpdateRequest（0x10）所有者修改自有隧道参数（全量替换 name/protocol/local_port/external_port）。
// 不能修改 service_id/所有者/enabled；他人（含房主/管理员）一律 FORBIDDEN；访客保留隧道 TUNNEL_RETAINED。
type TunnelUpdateRequest struct {
	RequestHeader
	NetworkID    NetworkID `json:"network_id"`
	ServiceID    ServiceID `json:"service_id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`
	LocalPort    int       `json:"local_port"`
	ExternalPort int       `json:"external_port"`
}

// TunnelSetEnabledRequest（0x11）所有者启停自有隧道（Enabled 为所有者期望状态）。
// 启用受锁定/配额/访客保留限制；停用总是允许（写入 enabled=false）。
type TunnelSetEnabledRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
	Enabled   bool      `json:"enabled"`
}

// TunnelDeleteRequest（0x12）删除隧道（所有者/房主/管理员按权限）。
type TunnelDeleteRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
}

// TunnelLockRequest（0x13）禁用（锁定）他人隧道：管理员锁定玩家隧道（admin 级）；房主锁定管理员/玩家隧道（host 级）。
type TunnelLockRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
}

// TunnelUnlockRequest（0x14）按锁级别解锁：房主可解 admin/host 级；管理员仅可解 admin 级。
type TunnelUnlockRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
}

// PingRequest（0x1F）可在任意阶段发送；认证前同样受 MaxPreAuthPayload 限制。
type PingRequest struct {
	RequestHeader
	ClientTime int64 `json:"client_time,omitempty"`
}

// PingData 是 PING 成功响应的 data。
type PingData struct {
	ServerTime int64 `json:"server_time"`
}

// NetworkState 是持久化网络的共享快照（所有角色看到同一视图；不含邀请记录与任何密钥/指纹哈希）。
// 任何可见字段的实际变化都会使 Revision 严格递增并广播给该网络内所有已绑定在线会话（含房主）。
type NetworkState struct {
	NetworkID NetworkID `json:"network_id"`
	Name      string    `json:"name"`
	Revision  uint64    `json:"revision"`
	Host      HostState `json:"host"`
	Members   []Member  `json:"members"` // 仅成员（管理员/玩家/访客），按 (joined_at, member_id) 升序；空时为 []
	Tunnels   []Tunnel  `json:"tunnels"` // 按 service_id 文本升序；空时为 []
	CreatedAt int64     `json:"created_at"`
	UpdatedAt int64     `json:"updated_at"`
}

// HostState 是网络宿主（房主）的公开资料与在线状态。房主不是成员记录。
type HostState struct {
	DeviceName string `json:"device_name"` // 只读设备名（NETWORK_CREATE/OPEN/PROFILE_UPDATE 上报）
	Nickname   string `json:"nickname,omitempty"`
	Online     bool   `json:"online"`                 // 是否有房主会话绑定该网络（NetworkState 中权威）
	LastSeenAt int64  `json:"last_seen_at,omitempty"` // 服务端 Unix 秒（最近认证/打开/断开时间）
}

// Member 是成员记录（离线成员保留记录直到被踢出/网络删除；被踢出后其指纹进入永久拉黑集合）。
// 出于隐私，快照不暴露设备公钥与设备指纹哈希；它们仅保存在服务端状态中用于认证/拉黑。
type Member struct {
	MemberID   MemberID `json:"member_id"`
	Role       Role     `json:"role"` // 2 管理员 / 3 玩家 / 4 访客
	DeviceName string   `json:"device_name"`
	Nickname   string   `json:"nickname,omitempty"`
	Online     bool     `json:"online"`
	JoinedAt   int64    `json:"joined_at"`
	LastSeenAt int64    `json:"last_seen_at"`
}

// Tunnel 是被声明的隧道（中继服务）。字段语义见协议文档 §5/§7。
//
// 状态判定：
//   - Enabled：所有者期望状态（TUNNEL_SET_ENABLED 修改；创建时为 true；降为访客时服务端强制 false）；
//   - Lock：管理员/房主锁定（TUNNEL_LOCK/UNLOCK）；锁存在时不可路由，所有者不能通过启用绕过；
//   - QuotaDisabled：成员当前为玩家且其自有隧道按 (created_at DESC, service_id DESC) 排在第 3 条及以后；
//   - GuestRetained：所有者成员当前角色为访客（隧道仅可删除，离线保留）；
//   - Online（服务端计算的当前可路由状态）：Enabled && Lock==nil && !QuotaDisabled && !GuestRetained
//     且所有者会话在线并绑定该网络。请求者不得请求自己拥有的隧道。
type Tunnel struct {
	ServiceID     ServiceID   `json:"service_id"`
	Name          string      `json:"name"`
	Protocol      string      `json:"protocol"`      // "tcp" | "udp"
	LocalPort     int         `json:"local_port"`    // 所有者本机 127.0.0.1 目标端口，1-65535
	ExternalPort  int         `json:"external_port"` // 其他成员回环映射监听端口，1-65535；网络内 (protocol,external_port) 唯一
	OwnerType     string      `json:"owner_type"`    // "host" | "member"
	OwnerID       MemberID    `json:"owner_id"`      // 成员所有者 ID；房主隧道为零值（32 个 '0'）
	Enabled       bool        `json:"enabled"`
	Lock          *TunnelLock `json:"lock,omitempty"`
	QuotaDisabled bool        `json:"quota_disabled,omitempty"`
	GuestRetained bool        `json:"guest_retained,omitempty"`
	Online        bool        `json:"online"`
	CreatedAt     int64       `json:"created_at"`
	UpdatedAt     int64       `json:"updated_at"`
}

// TunnelLock 记录管理员/房主对他人隧道的禁用锁定。
// Level 为 "admin" 或 "host"；ActorID 为施加锁定的管理员成员 ID（房主施加时为零值），
// ActorRole 为 1（房主）或 2（管理员），仅作审计；解锁权限只由操作者当前角色与 Level 决定。
type TunnelLock struct {
	Level     string   `json:"level"`
	ActorID   MemberID `json:"actor_id"`
	ActorRole Role     `json:"actor_role"`
	LockedAt  int64    `json:"locked_at"`
}

// Routable 报告隧道在所有者在线状态为 ownerOnline 时当前是否可路由（与 Tunnel.Online 同公式）。
func (t Tunnel) Routable(ownerOnline bool) bool {
	return ownerOnline && t.Enabled && t.Lock == nil && !t.QuotaDisabled && !t.GuestRetained
}

// Locked 报告隧道当前是否被管理员/房主锁定。
func (t Tunnel) Locked() bool { return t.Lock != nil }

// NetworkStateEvent（0x41）是网络快照变更事件；载荷与 NetworkData 相同。
// 任何可见字段（网络名、宿主资料/在线、成员加入/退出/在线/角色/资料/踢出、隧道参数/启停/锁/配额/在线）
// 实际变化时 revision++ 并向该网络所有已绑定在线会话广播（包括触发变更的会话）。
type NetworkStateEvent struct {
	Network NetworkState `json:"network"`
}

// KickedEvent（0x42）通知当前成员已被踢出；服务端随后以 ConnErrKicked 关闭其连接。
type KickedEvent struct {
	NetworkID NetworkID `json:"network_id"`
	MemberID  MemberID  `json:"member_id"`
	Reason    string    `json:"reason,omitempty"`
}

// NetworkDeletedEvent（0x45）通知成员网络已被房主显式删除；随后服务端以 ConnErrNetworkDeleted 关闭连接。
type NetworkDeletedEvent struct {
	NetworkID NetworkID `json:"network_id"`
	Reason    string    `json:"reason,omitempty"`
}

// GoingAwayEvent（0x44）通知服务端即将停机/重启，或当前会话因被新连接接管而失效；随后以 ConnErrGoingAway 关闭。
type GoingAwayEvent struct {
	Reason           string `json:"reason,omitempty"`
	ReconnectAfterMS int    `json:"reconnect_after_ms,omitempty"`
}

// HostPresenceEvent（0x46）在房主在线状态（NetworkState.Host.Online）每次实际翻转时广播；
// 同一变更同时触发 EVENT_NETWORK_STATE（含更高 revision）。房主离线不影响成员在线与其自有隧道。
type HostPresenceEvent struct {
	NetworkID  NetworkID `json:"network_id"`
	HostOnline bool      `json:"host_online"`
	Revision   uint64    `json:"revision"`
}

// InviteStateEvent（0x47）是**发给当前会话**的可见邀请记录全量（与 INVITE_LIST 相同的权限过滤与排序）。
// 服务端在邀请记录创建/替换/撤销/因角色或踢出而失效时，向该网络所有已绑定在线会话发送各自过滤后的全量列表；
// 事件永不含邀请密钥明文或哈希。客户端收到后整体替换本地邀请缓存，并与 INVITE_LIST 响应按到达顺序应用。
type InviteStateEvent struct {
	NetworkID NetworkID      `json:"network_id"`
	Invites   []InviteRecord `json:"invites"`
}

// StreamHello（0xC0）是每个 TCP 中继流的首个帧载荷（请求者 → 服务端 与 服务端 → 隧道所有者 同格式）。
// 任一角色（房主/管理员/玩家/访客）作为请求者打开流时：NetworkID 必须是其已绑定网络，
// ServiceID 是目标隧道（不得为自己拥有的隧道），Protocol 必须为 "tcp"。
// 服务端向隧道所有者连接的流携带相同字段；所有者据自己本地登记的隧道查 LocalPort 并连接 127.0.0.1。
type StreamHello struct {
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
	Protocol  string    `json:"protocol"`
}
