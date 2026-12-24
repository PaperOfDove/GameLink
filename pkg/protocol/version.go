package protocol

// ProtocolVersion 是当前控制协议版本；HELLO 与 SERVER_HELLO 交换该值。
// gamelink/2 与 v1（gamelink/1）不兼容：ALPN、签名/哈希域分离标签、邀请码前缀均不同。
const ProtocolVersion = 2

// ALPN 是 QUIC/TLS 握手中唯一允许的应用层协议标识。
const ALPN = "gamelink/2"

// 服务（隧道）协议标识。
const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
)

// MaxNameBytes 是网络名、隧道名、设备名的最大 UTF-8 字节数（约 32 个汉字）。
const MaxNameBytes = 96

// 昵称显示宽度约束（不要求唯一）：
//   - ASCII 可打印字符宽度 1；中日韩文字、全角字符、emoji 宽度 2；
//   - 组合符/变体选择符/ZWJ 连接的同簇 emoji 不重复计宽；
//   - 首尾 Unicode 空白先被裁剪，空串表示清空昵称；
//   - 允许重复；不允许控制字符与不可见格式字符（ZWJ 除外）。
const (
	// MaxNicknameWidth 是昵称的最大显示宽度（列数）。
	MaxNicknameWidth = 16
	// MaxNicknameBytes 是昵称编码后 UTF-8 字节数上限，防止超长 ZWJ 组合绕过宽度限制。
	MaxNicknameBytes = 128
)

// PlayerTunnelQuota 是玩家（RolePlayer）在每个网络、每个成员身份下允许声明的隧道总数上限
// （包含已禁用、配额禁用、访客保留的隧道）。超出时保留 created_at 最新的 2 条，其余强制 quota_disabled。
const PlayerTunnelQuota = 2

// MaxInviteRecordsPerNetwork 是单个网络保留的邀请记录总数上限（含 active 与历史终态记录）。
// 超出时服务端优先淘汰最旧的终态记录（按 created_at, invite_id 升序），永不淘汰 active 记录。
// 该上限保证 INVITE_LIST / EVENT_INVITE_STATE 全量元数据始终能装入控制帧载荷上限。
const MaxInviteRecordsPerNetwork = 128

// HELLO.role 的可选提示值（仅用于日志/连接分流提示，绝不用于授权）。
const (
	HelloRoleHost   = "host"
	HelloRoleMember = "member"
)
