package protocol

// ProtocolVersion 是当前控制协议版本；HELLO 与 SERVER_HELLO 交换该值。
const ProtocolVersion = 1

// ALPN 是 QUIC/TLS 握手中唯一允许的应用层协议标识。
const ALPN = "gamelink/1"

// 角色标识（HELLO.role 提示与服务端会话角色）。
const (
	RoleHost   = "host"   // 房主：凭建房密钥认证，可管理房间
	RoleMember = "member" // 成员：凭邀请码加入，凭设备身份恢复
)

// 服务协议标识。
const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
)

// MaxNameBytes 是房间名、服务名、设备名的最大 UTF-8 字节数（约 32 个汉字）。
const MaxNameBytes = 96
