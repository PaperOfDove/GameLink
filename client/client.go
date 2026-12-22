// Package client 是 Game Link（鸽链）客户端核心：被 cmd/gamelink-client（无 GUI 的测试/命令行入口）
// 与 Windows 图形客户端共同调用。
//
// 职责范围（对应 docs/protocol.md §5.9 与 §9.3）：
//   - 配置与敏感字段存储：非敏感档案写入 ClientConfig（config.json）；建房密钥、邀请密钥、
//     设备种子写入 ClientSecrets，Windows 上经 DPAPI（CryptProtectData）加密后保存为 secrets.dat；
//     非 Windows 仅提供带 0600 权限的文件回退（仅供自动化测试）。
//   - 服务器指纹信任：房主首次连接某服务器走 TOFU（仅握手取指纹、不发任何凭据，用户确认后固定）；
//     成员导入邀请码时直接按邀请码携带的指纹固定拨号。之后指纹不符一律中止。
//   - 房主流程：服务器地址 + 建房密钥 → 指纹确认 → 创建/恢复网络 → 房间打开、服务对账、
//     邀请码生成/更换（1/3/7 日或长期）、成员列表与踢人。
//   - 成员流程：导入邀请码 → 设备身份（种子）→ 加入/恢复会话 → 按房间快照在 127.77.x.y
//     为每个 TCP/UDP 服务建立回环监听；邀请码过期只阻止新加入，已加入成员凭设备身份继续。
//   - 中继：TCP 经 QUIC 双向流转发（传播半关闭与流错误码），UDP 经 QUIC DATAGRAM 分片/重组转发；
//     仅访问 127.0.0.1 上房主本地登记端口，只有房主可声明服务。
//   - 断线重连（指数退避 + 抖动）、房主离线状态、被踢/设备吊销/房间关闭时停止重连并提示。
//
// 日志与错误信息中不包含建房密钥、邀请密钥、设备种子、签名或中继载荷。
package client

import (
	"errors"
	"time"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// ClientVersion 是客户端在 HELLO 中上报的版本号。
const ClientVersion = "1.0.0"

// 邀请码有效期预设（界面提供的 1/3/7 日与长期有效）。
const (
	TTL1Day  = invite.TTL1Day
	TTL3Days = invite.TTL3Days
	TTL7Days = invite.TTL7Days
	TTLNever = invite.TTLNever
)

// 客户端操作错误码（与协议 API 错误码共用字符串空间；出现在 *Error.Code 与 NetworkStatus.ErrorCode）。
const (
	ErrCodeInvalidArgument         = "INVALID_ARGUMENT"
	ErrCodeNetworkNotFound         = "NETWORK_NOT_FOUND"
	ErrCodeHostNotFound            = "HOST_NOT_FOUND"
	ErrCodeHostInUse               = "HOST_IN_USE" // 仍有房主网络引用该服务器，无法删除或修改地址
	ErrCodeHostExists              = "HOST_EXISTS" // 目标服务器地址已存在
	ErrCodeNotConnected            = "NOT_CONNECTED"
	ErrCodeNotHost                 = "NOT_HOST"
	ErrCodeNotMember               = "NOT_MEMBER"
	ErrCodeNoInvite                = "NO_INVITE"
	ErrCodeFingerprintNotConfirmed = "FINGERPRINT_NOT_CONFIRMED"
	ErrCodeFingerprintMismatch     = "FINGERPRINT_MISMATCH"
	ErrCodeFingerprintUnavailable  = "FINGERPRINT_UNAVAILABLE"
	ErrCodeInvalidHostKey          = "INVALID_HOST_KEY"
	ErrCodeInviteMalformed         = "INVITE_MALFORMED"
	ErrCodeInviteChecksum          = "INVITE_CHECKSUM"
	ErrCodeInviteVersion           = "INVITE_VERSION_UNSUPPORTED"
	ErrCodeInviteAddress           = "INVITE_INVALID_ADDRESS"
	ErrCodeKicked                  = "KICKED"
	ErrCodeDeviceRevoked           = "DEVICE_REVOKED"
	ErrCodeRoomClosed              = "ROOM_CLOSED"
	ErrCodeConnectionLost          = "CONNECTION_LOST"
	ErrCodeServerRestarting        = "SERVER_RESTARTING"
	ErrCodeProtocolError           = "PROTOCOL_ERROR"
	ErrCodeUnsupportedVersion      = "UNSUPPORTED_VERSION"
	ErrCodeTimeout                 = "TIMEOUT"
	ErrCodeCanceled                = "CANCELED"
	ErrCodeNetwork                 = "NETWORK"
	ErrCodeClosed                  = "CLOSED"
	ErrCodeInternal                = "INTERNAL"
)

// Error 是客户端核心返回的结构化错误。
//
// Code 为稳定的机器可读代码（协议 API 错误码如 "INVITE_EXPIRED" / "UNAUTHORIZED"，或本包定义的
// ErrCode* 常量）。Message 为可直接展示的中文说明，不包含密钥、签名或载荷。
// Terminal 表示该错误不可通过重试恢复（如被踢、设备吊销、指纹不符、未授权），会话将停止重连。
type Error struct {
	Code         string
	Message      string
	RetryAfterMS int
	Terminal     bool
	Err          error

	// fromResumeFallback 标记：已有历史成员身份、MEMBER_RESUME 未找到后回退 MEMBER_JOIN 时得到的
	// INVITE_INVALID（无状态服务端重启窗口内房主可能尚未重新登记邀请码）。仅会话自动恢复循环据此
	// 在有限宽限（Options.InviteInvalidGrace）内重试；首次导入/首次加入仍立即终态。
	fromResumeFallback bool
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// Unwrap 返回底层错误（例如 *protocol.APIError）。
func (e *Error) Unwrap() error { return e.Err }

// ErrorCode 返回任意错误对应的稳定错误码字符串（无法识别时返回 "INTERNAL" 或底层文本）。
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Code
	}
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code
	}
	return ErrCodeInternal
}

// IsTerminal 报告错误是否为终态（不应自动重试）。
func IsTerminal(err error) bool {
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Terminal
	}
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
			return false
		}
		return true
	}
	return false
}

func newError(code, message string, terminal bool) *Error {
	return &Error{Code: code, Message: message, Terminal: terminal}
}

func wrapError(code, message string, terminal bool, err error) *Error {
	return &Error{Code: code, Message: message, Terminal: terminal, Err: err}
}

// apiErrorText 把协议 API 错误码映射为中文说明。
func apiErrorText(code string) string {
	switch code {
	case protocol.CodeBadRequest:
		return "请求参数不合法"
	case protocol.CodeUnsupportedVersion:
		return "服务端不支持当前协议版本"
	case protocol.CodeUnauthorized:
		return "认证失败：凭据与服务端不匹配"
	case protocol.CodeForbidden:
		return "没有权限执行该操作"
	case protocol.CodeNotAuthenticated:
		return "尚未完成认证"
	case protocol.CodeAlreadyAuthenticated:
		return "连接已完成认证"
	case protocol.CodeRateLimited:
		return "操作过于频繁，已被服务端限流"
	case protocol.CodeServerBusy:
		return "服务端繁忙，请稍后重试"
	case protocol.CodeInviteInvalid:
		return "邀请码无效或已被房主更换，请向房主索取新的邀请码"
	case protocol.CodeInviteExpired:
		return "邀请码已过期，请向房主索取新的邀请码"
	case protocol.CodeInviteExpiryInvalid:
		return "邀请码有效期不合法"
	case protocol.CodeRoomNotFound:
		return "房间不存在或已关闭"
	case protocol.CodeRoomLimit:
		return "服务端房间数量已达上限"
	case protocol.CodeServiceNotFound:
		return "服务不存在"
	case protocol.CodeServiceLimit:
		return "房间服务数量已达上限"
	case protocol.CodePortConflict:
		return "对外端口已被房间内其他同协议服务占用"
	case protocol.CodeMemberNotFound:
		return "成员不存在"
	case protocol.CodeMemberLimit:
		return "房间成员数量已达上限"
	case protocol.CodeDeviceRevoked:
		return "该设备已被房主移出，需房主更换邀请码后重新导入"
	case protocol.CodeUnsupportedMessage:
		return "服务端不支持该请求"
	case protocol.CodeInternal:
		return "服务端内部错误"
	default:
		return "服务端返回错误"
	}
}

// mapAPIError 把协议错误响应映射为 *Error。默认视为终态；限流与内部错误可重试。
func mapAPIError(apiErr *protocol.APIError) *Error {
	if apiErr == nil {
		return newError(ErrCodeInternal, "服务端返回错误", true)
	}
	terminal := true
	switch apiErr.Code {
	case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
		terminal = false
	}
	return &Error{
		Code:         apiErr.Code,
		Message:      apiErrorText(apiErr.Code),
		RetryAfterMS: apiErr.RetryAfterMS,
		Terminal:     terminal,
		Err:          apiErr,
	}
}

// Options 配置 Manager 的行为；零值字段使用默认值。
type Options struct {
	// DataDir 是配置/密钥/本地状态目录；为空使用 DefaultDataDir()。
	DataDir string
	// ConnectTimeout 是单次拨号 + HELLO + 认证的超时，默认 15s。
	ConnectTimeout time.Duration
	// RequestTimeout 是单次控制请求的超时，默认 15s。
	RequestTimeout time.Duration
	// ReconnectMinDelay / ReconnectMaxDelay 是断线重连指数退避的起点与上限，默认 500ms / 10s。
	ReconnectMinDelay time.Duration
	ReconnectMaxDelay time.Duration
	// UDPIdleGrace 是客户端 UDP flow 本地空闲回收相对服务端 udp_flow_idle_seconds 的宽限，默认 15s
	// （客户端本地超时 = 服务端值 + 宽限，不会早于服务端提前丢弃仍可能有回复的 flow）。
	UDPIdleGrace time.Duration
	// InviteInvalidGrace 是自动恢复路径上对 INVITE_INVALID 的有界重试宽限：仅当成员已有历史成员身份、
	// MEMBER_RESUME 未找到后回退 MEMBER_JOIN 时，若服务端返回 INVITE_INVALID（典型：--no-state 纯内存
	// 服务端重启后房主刚 ROOM_OPEN、尚未用同一邀请码完成 INVITE_SET），在该宽限内视为可重试瞬态并继续
	// 自动重连；宽限耗尽仍未恢复才进入终态 NeedsInvite 并停止重连。
	// 默认 15s；显式设为负值表示禁用宽限（INVITE_INVALID 立即终态）。首次 ImportInvite/MEMBER_JOIN
	// 的 INVITE_INVALID 不受此宽限影响，始终立即失败。
	InviteInvalidGrace time.Duration
	// EventBuffer 是事件订阅通道的缓冲长度，默认 128。
	EventBuffer int
	// AutoStart 为 true 时 NewManager 会立即启动所有 enabled 且未被标记失效的网络。
	AutoStart bool
	// Now 可在测试中注入时钟；默认 time.Now。
	Now func() time.Time
}

func (o Options) withDefaults() Options {
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = 15 * time.Second
	}
	if o.RequestTimeout <= 0 {
		o.RequestTimeout = 15 * time.Second
	}
	if o.ReconnectMinDelay <= 0 {
		o.ReconnectMinDelay = 500 * time.Millisecond
	}
	if o.ReconnectMaxDelay <= 0 {
		o.ReconnectMaxDelay = 10 * time.Second
	}
	if o.ReconnectMaxDelay < o.ReconnectMinDelay {
		o.ReconnectMaxDelay = o.ReconnectMinDelay
	}
	if o.UDPIdleGrace <= 0 {
		o.UDPIdleGrace = 15 * time.Second
	}
	if o.InviteInvalidGrace == 0 {
		o.InviteInvalidGrace = 15 * time.Second
	}
	if o.EventBuffer <= 0 {
		o.EventBuffer = 128
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}
