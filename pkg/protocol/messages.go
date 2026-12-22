package protocol

// 本文件定义控制流上的全部 JSON 消息载荷。所有定长二进制字段（ID、指纹、密钥、签名、
// nonce）在 JSON 中均为小写十六进制字符串；未知字段应被忽略以保证前向兼容。

// RequestHeader 是每个请求载荷的公共字段；响应必须原样回显 id。
type RequestHeader struct {
	ID uint64 `json:"id"`
}

// HelloRequest（0x01）是连接建立后的第一条请求。
type HelloRequest struct {
	RequestHeader
	ClientName    string `json:"client_name,omitempty"`
	ClientVersion string `json:"client_version,omitempty"`
	Platform      string `json:"platform,omitempty"`
	Role          string `json:"role,omitempty"` // "host" | "member"，仅提示
}

// ServerHelloData 是 HELLO 成功响应的 data。
type ServerHelloData struct {
	Protocol   int    `json:"protocol"`
	Nonce      Nonce  `json:"nonce"`       // 32 字节随机挑战，仅本连接有效
	ServerTime int64  `json:"server_time"` // Unix 秒，服务端权威时间
	ServerName string `json:"server_name,omitempty"`
	Limits     Limits `json:"limits"`
}

// HostAuthRequest（0x02）由房主在 SERVER_HELLO 之后发送。
type HostAuthRequest struct {
	RequestHeader
	Signature Signature `json:"signature"` // SignHostAuth(priv, nonce)
}

// HostAuthData 是 HOST_AUTH 成功响应的 data。
type HostAuthData struct {
	ServerTime int64  `json:"server_time"`
	HostKeyID  string `json:"host_key_id,omitempty"`
}

// MemberJoinRequest（0x03）由新成员发送：以邀请密钥加入，并登记设备公钥。
type MemberJoinRequest struct {
	RequestHeader
	NetworkID       NetworkID `json:"network_id"`
	InviteKey       InviteKey `json:"invite_key"`
	DevicePublicKey PublicKey `json:"device_public_key"`
	DeviceName      string    `json:"device_name"`
}

// MemberResumeRequest（0x04）由已加入成员发送：以设备私钥签名恢复会话。
type MemberResumeRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	MemberID  MemberID  `json:"member_id"`
	Signature Signature `json:"signature"` // SignMemberResume(priv, nonce, network_id, member_id)
}

// MemberAuthData 是 MEMBER_JOIN / MEMBER_RESUME 成功响应的 data。
type MemberAuthData struct {
	MemberID MemberID  `json:"member_id"`
	Room     RoomState `json:"room"`
}

// RoomOpenRequest（0x05，房主）创建或恢复房间；已存在时用非空 name 更新名称。
type RoomOpenRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	Name      string    `json:"name"`
}

// RoomCloseRequest（0x06，房主）关闭并删除房间，踢出全部成员。
type RoomCloseRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// RoomGetRequest（0x07，房主或成员）拉取当前房间快照。
type RoomGetRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// RoomData 是房间类请求（ROOM_OPEN/ROOM_GET/SERVICE_SET/SERVICE_DELETE/INVITE_SET/MEMBER_KICK）
// 成功响应的 data。
type RoomData struct {
	Room RoomState `json:"room"`
}

// RoomCloseData 是 ROOM_CLOSE 成功响应的 data（房间已被删除，不再返回快照）。
type RoomCloseData struct {
	NetworkID NetworkID `json:"network_id"`
}

// ServiceSetRequest（0x08，房主）按 service_id 新增或更新服务（幂等 upsert）。
type ServiceSetRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	Service   Service   `json:"service"`
}

// ServiceDeleteRequest（0x09，房主）删除服务并终止其活动中继流/路由。
type ServiceDeleteRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
}

// InviteSetRequest（0x0A，房主）登记或更换房间当前唯一有效邀请码：
// 服务端只保存 key_hash 与 expires_at，不接触邀请密钥明文。
type InviteSetRequest struct {
	RequestHeader
	NetworkID NetworkID     `json:"network_id"`
	KeyHash   InviteKeyHash `json:"key_hash"`   // InviteKey.Hash()
	ExpiresAt int64         `json:"expires_at"` // Unix 秒；0 表示长期有效（直到被更换）
}

// MemberKickRequest（0x0B，房主）踢出成员并吊销其设备身份。
type MemberKickRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
	MemberID  MemberID  `json:"member_id"`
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

// RoomState 是房间完整快照，随每次变更（revision 递增）推送给房间内所有在线会话。
type RoomState struct {
	NetworkID  NetworkID   `json:"network_id"`
	Name       string      `json:"name"`
	HostOnline bool        `json:"host_online"`
	Revision   uint64      `json:"revision"`
	Services   []Service   `json:"services"`         // 按 service_id 排序；空时序列化为 []
	Members    []Member    `json:"members"`          // 仅成员记录，不含房主；按 joined_at, member_id 排序；空时为 []
	Invite     *InviteInfo `json:"invite,omitempty"` // 仅房主会话可见；成员快照中必须省略
	CreatedAt  int64       `json:"created_at"`
	UpdatedAt  int64       `json:"updated_at"`
}

// Service 是房主声明的服务：成员在各自回环地址的 ExternalPort 上访问，
// 房主客户端把中继数据转发到 127.0.0.1:LocalPort。
type Service struct {
	ServiceID    ServiceID `json:"service_id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`      // "tcp" | "udp"
	LocalPort    int       `json:"local_port"`    // 房主本机 127.0.0.1 目标端口，1-65535
	ExternalPort int       `json:"external_port"` // 成员回环地址监听端口，1-65535
}

// Member 是成员记录；离线成员保留记录（凭设备身份恢复），直到被踢出或房间关闭。
type Member struct {
	MemberID   MemberID `json:"member_id"`
	DeviceName string   `json:"device_name"`
	Online     bool     `json:"online"`
	JoinedAt   int64    `json:"joined_at"`
	LastSeenAt int64    `json:"last_seen_at"`
}

// InviteInfo 是房主可见的邀请码配置摘要（绝不下发给成员）。
type InviteInfo struct {
	Configured bool  `json:"configured"`
	ExpiresAt  int64 `json:"expires_at"` // 0 = 长期有效
	UpdatedAt  int64 `json:"updated_at,omitempty"`
}

// RoomStateEvent（0x41）是房间快照变更事件；载荷与 RoomData 相同。
type RoomStateEvent struct {
	Room RoomState `json:"room"`
}

// KickedEvent（0x42）通知当前成员已被踢出；服务端随后以 ConnErrKicked 关闭连接。
type KickedEvent struct {
	NetworkID NetworkID `json:"network_id"`
	Reason    string    `json:"reason,omitempty"`
}

// RoomClosedEvent（0x45）通知成员房间已被房主关闭；服务端随后以 ConnErrRoomClosed 关闭连接。
type RoomClosedEvent struct {
	NetworkID NetworkID `json:"network_id"`
	Reason    string    `json:"reason,omitempty"`
}

// GoingAwayEvent（0x44）通知服务端即将停机/重启；随后服务端以 ConnErrGoingAway 关闭连接。
type GoingAwayEvent struct {
	Reason           string `json:"reason,omitempty"`
	ReconnectAfterMS int    `json:"reconnect_after_ms,omitempty"`
}

// StreamHello（0xC0）是每个 TCP 中继流的首个帧载荷。
//   - 成员 → 服务端：NetworkID 必须等于会话房间，ServiceID 为请求的服务，Protocol 为 "tcp"。
//   - 服务端 → 房主：携带 NetworkID、ServiceID、Protocol，房主据自身声明查 LocalPort 并连接 127.0.0.1。
type StreamHello struct {
	NetworkID NetworkID `json:"network_id"`
	ServiceID ServiceID `json:"service_id"`
	Protocol  string    `json:"protocol"`
}
