package protocol

import "fmt"

// API 错误码：出现在响应 JSON 的 error.code 字段中。
const (
	CodeBadRequest           = "BAD_REQUEST"           // 载荷校验失败（字段缺失、名称非法、端口越界、零 ID 等）
	CodeUnsupportedVersion   = "UNSUPPORTED_VERSION"   // HELLO 协议版本不受支持
	CodeUnauthorized         = "UNAUTHORIZED"          // HOST_AUTH 签名验证失败
	CodeForbidden            = "FORBIDDEN"             // 角色无权执行该请求（如成员尝试管理房间）
	CodeNotAuthenticated     = "NOT_AUTHENTICATED"     // 尚未完成认证
	CodeAlreadyAuthenticated = "ALREADY_AUTHENTICATED" // 本连接已完成认证，不能再次认证
	CodeRateLimited          = "RATE_LIMITED"          // 触发限流；可带 retry_after_ms
	CodeServerBusy           = "SERVER_BUSY"           // 服务端资源耗尽，稍后重试
	CodeInviteInvalid        = "INVITE_INVALID"        // 邀请密钥与服务端登记的活动邀请码不匹配（含已被更换）
	CodeInviteExpired        = "INVITE_EXPIRED"        // 邀请码已过期
	CodeInviteExpiryInvalid  = "INVITE_EXPIRY_INVALID" // expires_at 非 0 且不晚于服务端当前时间
	CodeRoomNotFound         = "ROOM_NOT_FOUND"        // 房间不存在或已关闭
	CodeRoomLimit            = "ROOM_LIMIT"            // 达到服务端房间数量上限
	CodeServiceNotFound      = "SERVICE_NOT_FOUND"     // 服务不存在
	CodeServiceLimit         = "SERVICE_LIMIT"         // 达到房间服务数量上限
	CodePortConflict         = "PORT_CONFLICT"         // 同协议对外端口已被房间内其他服务占用
	CodeMemberNotFound       = "MEMBER_NOT_FOUND"      // 成员不存在、已被踢出或服务端状态已重置
	CodeMemberLimit          = "MEMBER_LIMIT"          // 达到房间成员数量上限
	CodeDeviceRevoked        = "DEVICE_REVOKED"        // 设备已被房主踢出；更换邀请码前拒绝恢复与重新加入
	CodeUnsupportedMessage   = "UNSUPPORTED_MESSAGE"   // 未知请求类型
	CodeInternal             = "INTERNAL"              // 服务端内部错误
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
	ConnErrProtocolError ConnErrorCode = 0x1001 // 帧格式非法、超限、消息顺序/角色违规
	ConnErrAuthFailed    ConnErrorCode = 0x1002 // 认证失败
	ConnErrKicked        ConnErrorCode = 0x1004 // 被房主踢出
	ConnErrGoingAway     ConnErrorCode = 0x1005 // 服务端优雅停机
	ConnErrRoomClosed    ConnErrorCode = 0x1006 // 房间已被房主关闭
	ConnErrServerBusy    ConnErrorCode = 0x1007 // 服务端连接数已满
	ConnErrRateLimited   ConnErrorCode = 0x1008 // 限流断开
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
	case ConnErrRoomClosed:
		return "ROOM_CLOSED"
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
	RelayErrProtocolError      RelayErrorCode = 0x2001 // 流前导帧非法或角色/顺序违规
	RelayErrServiceNotFound    RelayErrorCode = 0x2002 // 服务不存在或协议不匹配
	RelayErrHostOffline        RelayErrorCode = 0x2003 // 房主不在线
	RelayErrForbidden          RelayErrorCode = 0x2004 // 未认证或不属于该房间
	RelayErrTooManyStreams     RelayErrorCode = 0x2005 // 达到并发 TCP 中继流上限
	RelayErrRateLimited        RelayErrorCode = 0x2006 // 触发打开流限流
	RelayErrLocalConnectFailed RelayErrorCode = 0x2007 // 房主连接本机 127.0.0.1:local_port 失败
	RelayErrRoomClosed         RelayErrorCode = 0x2008 // 房间已关闭
)

// RelayErrorText 返回中继流错误码的可读说明。
func RelayErrorText(code RelayErrorCode) string {
	switch code {
	case RelayErrProtocolError:
		return "PROTOCOL_ERROR"
	case RelayErrServiceNotFound:
		return "SERVICE_NOT_FOUND"
	case RelayErrHostOffline:
		return "HOST_OFFLINE"
	case RelayErrForbidden:
		return "FORBIDDEN"
	case RelayErrTooManyStreams:
		return "TOO_MANY_STREAMS"
	case RelayErrRateLimited:
		return "RATE_LIMITED"
	case RelayErrLocalConnectFailed:
		return "LOCAL_CONNECT_FAILED"
	case RelayErrRoomClosed:
		return "ROOM_CLOSED"
	default:
		return fmt.Sprintf("RELAY_ERROR_0x%X", uint64(code))
	}
}
