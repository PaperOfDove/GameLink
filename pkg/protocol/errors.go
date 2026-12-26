package protocol

import "fmt"

// API 错误码：出现在响应 JSON 的 error.code 字段中。
// 客户端必须依据 code 做逻辑判断，message 仅供展示/日志。
const (
	// 通用。
	CodeBadRequest           = "BAD_REQUEST"           // 载荷校验失败（缺字段、非法名称/昵称/端口/协议/角色值、零 ID 等）
	CodeUnsupportedVersion   = "UNSUPPORTED_VERSION"   // HELLO 协议版本不受支持
	CodeUnauthorized         = "UNAUTHORIZED"          // HOST_AUTH 或 MEMBER_RESUME 签名验证失败
	CodeForbidden            = "FORBIDDEN"             // 当前角色/身份/所有权/可见范围无权执行该请求
	CodeNotAuthenticated     = "NOT_AUTHENTICATED"     // 尚未完成认证
	CodeAlreadyAuthenticated = "ALREADY_AUTHENTICATED" // 本连接已完成认证，不能再次认证
	CodeRateLimited          = "RATE_LIMITED"          // 触发限流；可带 retry_after_ms
	CodeServerBusy           = "SERVER_BUSY"           // 服务端资源耗尽，稍后重试
	CodeUnsupportedMessage   = "UNSUPPORTED_MESSAGE"   // 未知请求类型
	CodeInternal             = "INTERNAL"              // 服务端内部错误

	// 持久化网络。
	CodeNetworkNotFound = "NETWORK_NOT_FOUND" // 网络不存在，或房主会话未在本连接打开该网络
	CodeNetworkExists   = "NETWORK_EXISTS"    // NETWORK_CREATE 使用的 network_id 已存在
	CodeNetworkLimit    = "NETWORK_LIMIT"     // 达到服务端网络数量上限

	// 成员与设备指纹。
	CodeMemberNotFound      = "MEMBER_NOT_FOUND"     // 目标成员/成员身份不存在
	CodeMemberLimit         = "MEMBER_LIMIT"         // 达到网络成员记录上限
	CodeFingerprintInUse    = "FINGERPRINT_IN_USE"   // 同网络已有成员绑定该设备指纹哈希（含离线成员）
	CodeFingerprintMismatch = "FINGERPRINT_MISMATCH" // MEMBER_RESUME 上报的指纹哈希与成员绑定值不一致
	CodeDeviceBanned        = "DEVICE_BANNED"        // 设备指纹哈希在该网络被永久拉黑（被踢出）

	// 邀请码。
	CodeInviteInvalid    = "INVITE_INVALID"     // 邀请密钥哈希没有对应的 active 记录（未创建、已替换、已撤销、已失效或邀请者已无效）
	CodeInviteExpired    = "INVITE_EXPIRED"     // 邀请记录有效但已过期（仅阻止新加入）
	CodeInviteTTLInvalid = "INVITE_TTL_INVALID" // ttl_seconds 不属于当前角色允许的预设（玩家必须且只能 600）
	CodeInviteConflict   = "INVITE_CONFLICT"    // key_hash 与该网络已有邀请记录冲突
	CodeInviteNotFound   = "INVITE_NOT_FOUND"   // 指定的 invite_id 在该网络不存在
	CodeInviteNotActive  = "INVITE_NOT_ACTIVE"  // 撤销目标记录已不是 active（被替换/撤销/失效/过期）

	// 隧道。
	CodeTunnelNotFound  = "TUNNEL_NOT_FOUND"  // 指定 service_id 的隧道不存在
	CodeTunnelExists    = "TUNNEL_EXISTS"     // 该网络已存在相同 service_id 的隧道
	CodeTunnelLimit     = "TUNNEL_LIMIT"      // 达到网络隧道总数上限（limits.max_tunnels_per_network）
	CodePortConflict    = "PORT_CONFLICT"     // 同网络内 (protocol, external_port) 已被其他隧道占用
	CodeQuotaExceeded   = "QUOTA_EXCEEDED"    // 玩家隧道配额（2 条）已满：创建超额或启用配额禁用的隧道
	CodeTunnelLocked    = "TUNNEL_LOCKED"     // 所有者尝试启用被管理员/房主锁定的隧道
	CodeTunnelNotLocked = "TUNNEL_NOT_LOCKED" // 解锁目标当前没有锁
	CodeTunnelRetained  = "TUNNEL_RETAINED"   // 访客保留隧道仅可删除：不可启用或修改参数

	// 可选扩展 / VLAN（v0.2.5 新增；旧服务端不认识新请求类型，会返回 UNSUPPORTED_MESSAGE）。
	CodeVLANUnsupported      = "VLAN_UNSUPPORTED"        // 服务端未启用/不支持 VLAN 能力（客户端亦须把 UNSUPPORTED_MESSAGE 视为不支持）
	CodeVLANRoomNotFound     = "VLAN_ROOM_NOT_FOUND"     // 指定 room_id 在该网络不存在
	CodeVLANRoomLimit        = "VLAN_ROOM_LIMIT"         // 达到通告的 max_rooms_per_network
	CodeVLANRoomNameConflict = "VLAN_ROOM_NAME_CONFLICT" // 同网络已有同名房间（名称精确匹配）
	CodeVLANSubnetConflict   = "VLAN_SUBNET_CONFLICT"    // 子网与同网络其他房间子网重叠
	CodeVLANInvalidSubnet    = "VLAN_INVALID_SUBNET"     // 子网非规范 IPv4 CIDR、前缀长度不在 /16../29、或不在 RFC1918 私网块
	CodeVLANInvalidRange     = "VLAN_INVALID_RANGE"      // 池/静态范围非法：越界、起止倒置、包含网络/广播地址、静态范围与自动池重叠或只填一端
	CodeVLANNotJoined        = "VLAN_NOT_JOINED"         // 调用者在该房间没有租约（VLAN_LEASE_REQUEST）
	CodeVLANAlreadyJoined    = "VLAN_ALREADY_JOINED"     // 调用者已在其他房间持有租约（全局单房间），或已在本房间但以不同 mode/IP 重复 JOIN
	CodeVLANPoolExhausted    = "VLAN_POOL_EXHAUSTED"     // 自动分配池已无空闲地址
	CodeVLANLeaseLimit       = "VLAN_LEASE_LIMIT"        // 达到通告的 max_leases_per_room（含离线保留租约）
	CodeVLANIPConflict       = "VLAN_IP_CONFLICT"        // 请求的静态 IPv4 已被本房间其他参与者租用
	CodeVLANIPNotAllowed     = "VLAN_IP_NOT_ALLOWED"     // 请求的静态 IPv4 不在该房间允许的静态范围/可用主机范围内
)

// APIError 是控制响应中的结构化错误，同时实现 error 接口。
type APIError struct {
	Code         string `json:"code"`
	Message      string `json:"message,omitempty"`
	RetryAfterMS int    `json:"retry_after_ms,omitempty"`
}

// Error 实现 error 接口。
func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message == "" {
		return e.Code
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// ConnErrorCode 是 QUIC CONNECTION_CLOSE 的应用错误码（应用层主动关闭连接时使用）。
// quic-go 中转换为 quic.ApplicationErrorCode 使用。
type ConnErrorCode uint64

// 连接级应用错误码。
const (
	ConnErrProtocolError  ConnErrorCode = 0x1001 // 帧格式非法、超限、消息顺序/角色违规
	ConnErrAuthFailed     ConnErrorCode = 0x1002 // 认证失败或认证超时（随失败响应后关闭）
	ConnErrKicked         ConnErrorCode = 0x1004 // 当前成员被踢出（权威信号）
	ConnErrGoingAway      ConnErrorCode = 0x1005 // 服务端优雅停机，或会话/网络绑定被新连接接管
	ConnErrNetworkDeleted ConnErrorCode = 0x1006 // 成员所在网络被房主显式删除
	ConnErrServerBusy     ConnErrorCode = 0x1007 // 服务端连接数已满
	ConnErrRateLimited    ConnErrorCode = 0x1008 // 限流断开（持续滥用）
)

// ConnErrorText 返回连接级错误码的可读说明。
func ConnErrorText(code ConnErrorCode) string {
	switch code {
	case ConnErrProtocolError:
		return "PROTOCOL_ERROR"
	case ConnErrAuthFailed:
		return "AUTH_FAILED"
	case ConnErrKicked:
		return "KICKED"
	case ConnErrGoingAway:
		return "GOING_AWAY"
	case ConnErrNetworkDeleted:
		return "NETWORK_DELETED"
	case ConnErrServerBusy:
		return "SERVER_BUSY"
	case ConnErrRateLimited:
		return "RATE_LIMITED"
	default:
		return fmt.Sprintf("CONN_ERROR_0x%X", uint64(code))
	}
}

// RelayErrorCode 是中继流 RESET_STREAM / STOP_SENDING 使用的应用错误码。
// quic-go 中转换为 quic.StreamErrorCode 使用。
type RelayErrorCode uint64

// 中继流错误码。
const (
	RelayErrProtocolError      RelayErrorCode = 0x2001 // 流前导帧非法或协议字段非 tcp
	RelayErrServiceNotFound    RelayErrorCode = 0x2002 // 隧道不存在、协议不匹配，或隧道被删除/参数变更使旧映射失效
	RelayErrOwnerOffline       RelayErrorCode = 0x2003 // 隧道所有者不在线/未绑定网络（含房主离线时房主自有隧道）
	RelayErrForbidden          RelayErrorCode = 0x2004 // 未认证、不属于该网络、角色不符，或请求自己拥有的隧道
	RelayErrTooManyStreams     RelayErrorCode = 0x2005 // 请求者或所有者并发 TCP 中继流达到上限
	RelayErrRateLimited        RelayErrorCode = 0x2006 // 新建中继流速率超限
	RelayErrLocalConnectFailed RelayErrorCode = 0x2007 // 所有者连接本机 127.0.0.1:local_port 失败（所有者→服务端→请求者传播）
	RelayErrNetworkDeleted     RelayErrorCode = 0x2008 // 网络已被房主删除
	RelayErrTunnelDisabled     RelayErrorCode = 0x2009 // 隧道所有者已停用（enabled=false）
	RelayErrTunnelLocked       RelayErrorCode = 0x200A // 隧道被管理员或房主锁定
	RelayErrQuotaDisabled      RelayErrorCode = 0x200B // 隧道因玩家配额被强制禁用（quota_disabled）
	RelayErrGuestRetained      RelayErrorCode = 0x200C // 隧道为访客保留状态（guest_retained），不可路由
)

// RelayErrorText 返回中继流错误码的可读说明。
func RelayErrorText(code RelayErrorCode) string {
	switch code {
	case RelayErrProtocolError:
		return "PROTOCOL_ERROR"
	case RelayErrServiceNotFound:
		return "SERVICE_NOT_FOUND"
	case RelayErrOwnerOffline:
		return "OWNER_OFFLINE"
	case RelayErrForbidden:
		return "FORBIDDEN"
	case RelayErrTooManyStreams:
		return "TOO_MANY_STREAMS"
	case RelayErrRateLimited:
		return "RATE_LIMITED"
	case RelayErrLocalConnectFailed:
		return "LOCAL_CONNECT_FAILED"
	case RelayErrNetworkDeleted:
		return "NETWORK_DELETED"
	case RelayErrTunnelDisabled:
		return "TUNNEL_DISABLED"
	case RelayErrTunnelLocked:
		return "TUNNEL_LOCKED"
	case RelayErrQuotaDisabled:
		return "QUOTA_DISABLED"
	case RelayErrGuestRetained:
		return "GUEST_RETAINED"
	default:
		return fmt.Sprintf("RELAY_ERROR_0x%X", uint64(code))
	}
}
