// Package client 是 Game Link（鸽链）v0.2.6（gamelink/2）客户端核心：被 cmd/gamelink-client
// （无 GUI 的测试/命令行入口）与 Windows 图形客户端共同调用。
//
// 职责范围（对应 docs/protocol.md §5.9 与 §9.3）：
//   - 配置与敏感字段存储：非敏感档案写入 ClientConfig v2（config.json）；建房密钥、自己的邀请密钥、
//     设备种子写入 ClientSecrets，Windows 上经 DPAPI（CryptProtectData）加密保存为 secrets.dat；
//     非 Windows 仅提供带 0600 权限的测试回退文件（仅供自动化测试）。
//   - 设备指纹与设备名：Windows 读取 MachineGuid + SMBIOS UUID（兜底系统卷序列号），本地调用
//     protocol.HashDeviceFingerprint 得到不可逆哈希并只上报哈希；原始标识不落盘、不日志、不上送。
//     非 Windows 为仅测试用的确定性合成回退。设备名自动取计算机名，失败回退 Windows-PC-xxxx（只读）。
//     每成员网络身份绑定加入时的指纹哈希；本机指纹变化时自动作废本地旧成员凭据并进入终态。
//   - 房主流程：服务器地址 + 建房密钥 → TOFU 指纹确认 → 创建/恢复持久化网络（多网络可共用一条房主连接）→
//     对账自有隧道/邀请/资料 → 作为所有者接受服务端发起的中继，同时为其他所有者的在线隧道建立回环映射。
//   - 成员流程：导入 GLI2 邀请码 → 独立设备种子与回环地址 → 首次 MEMBER_JOIN（恒为访客）/后续 MEMBER_RESUME →
//     按快照建立/撤销非自有在线隧道的回环映射；同时作为自建隧道所有者接受服务端发起的中继。
//   - 多所有者中继：TCP 经 QUIC 双向流（STREAM_HELLO 前导、半关闭、流错误码传播），UDP 经 QUIC DATAGRAM
//     分片/重组、请求者 flow_id 与所有者 route_id 逐跳语义；所有者只拨号 127.0.0.1:<本地登记端口>。
//   - 四级角色（房主/管理员/玩家/访客）、每成员独立邀请码、自建隧道 CRUD/启停/锁定/配额/访客保留、
//     全局昵称与只读设备名同步、托盘批量开关语义、断线重连与终态处理。
//   - 可选 VLAN（虚拟局域网）扩展（v0.2.5，见 vlan.go / vlan_state.go / vlan_data.go）：服务端能力查询
//     （CAPABILITY_QUERY，旧服务端回退 HELLO 并明确暴露 VLAN_UNSUPPORTED）、房间 CRUD、自动/静态租约
//     加入/离开/变更、全量房间/租约快照与事件同步、覆盖层 IPv4 分片/重组数据通道与回调解耦；
//     协议仍为 gamelink/2（VLAN 是可选能力 "vlan"），不影响既有端口映射/认证/限流语义。
//
// 日志与错误信息中不包含建房密钥、邀请密钥、设备种子、签名、指纹原始分量或中继载荷。
package client

import (
	"context"
	"errors"
	"time"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// ClientVersion 是客户端在 HELLO 中上报的版本号（与 v0.2.6 发布约定一致：CLI/客户端核心 2.0.6；协议仍为 gamelink/2）。
const ClientVersion = "2.0.6"

// 邀请码有效期预设（秒；与 protocol.InviteTTL*Seconds 相同）。
// 房主/管理员可选 1 日/3 日/7 日/长期有效（0）；玩家固定 10 分钟（600 秒），不可自选。
const (
	TTLNeverSeconds  int64 = protocol.InviteTTLNeverSeconds
	TTL1DaySeconds   int64 = protocol.InviteTTL1DaySeconds
	TTL3DaysSeconds  int64 = protocol.InviteTTL3DaysSeconds
	TTL7DaysSeconds  int64 = protocol.InviteTTL7DaysSeconds
	TTLPlayerSeconds int64 = protocol.InviteTTLPlayerSeconds
)

// 邀请有效期预设（time.Duration 形式，便于旧代码/界面使用）。
const (
	TTLNever  = invite.TTLNever
	TTL1Day   = invite.TTL1Day
	TTL3Days  = invite.TTL3Days
	TTL7Days  = invite.TTL7Days
	TTLPlayer = invite.TTLPlayer
)

// 客户端操作错误码（与协议 API 错误码共用字符串空间；出现在 *Error.Code 与 NetworkStatus.ErrorCode）。
const (
	ErrCodeInvalidArgument         = "INVALID_ARGUMENT"
	ErrCodeInvalidNickname         = "INVALID_NICKNAME"
	ErrCodeNetworkNotFound         = protocol.CodeNetworkNotFound
	ErrCodeHostNotFound            = "HOST_NOT_FOUND"
	ErrCodeHostInUse               = "HOST_IN_USE" // 仍有房主网络引用该服务器，无法删除或修改地址
	ErrCodeHostExists              = "HOST_EXISTS" // 目标服务器地址已存在
	ErrCodeNotConnected            = "NOT_CONNECTED"
	ErrCodeNotHost                 = "NOT_HOST"
	ErrCodeNotMember               = "NOT_MEMBER"
	ErrCodeNoInvite                = "NO_INVITE"
	ErrCodeNeedsInvite             = "NEEDS_INVITE" // 本地成员身份已失效，需要（重新）导入新邀请码
	ErrCodeAlreadyJoined           = "ALREADY_JOINED"
	ErrCodeFingerprintNotConfirmed = "FINGERPRINT_NOT_CONFIRMED"
	ErrCodeFingerprintMismatch     = protocol.CodeFingerprintMismatch
	ErrCodeCertFingerprintMismatch = "CERT_FINGERPRINT_MISMATCH" // 服务器证书指纹与已固定值不一致（TLS 固定校验失败）
	ErrCodeFingerprintChanged      = "FINGERPRINT_CHANGED"       // 本机设备指纹与加入时绑定的不一致 → 本地旧身份已作废
	ErrCodeFingerprintUnavailable  = "FINGERPRINT_UNAVAILABLE"
	ErrCodeInvalidHostKey          = "INVALID_HOST_KEY"
	ErrCodeInviteMalformed         = "INVITE_MALFORMED"
	ErrCodeInviteChecksum          = "INVITE_CHECKSUM"
	ErrCodeInviteVersion           = "INVITE_VERSION_UNSUPPORTED"
	ErrCodeInviteAddress           = "INVITE_INVALID_ADDRESS"
	ErrCodeUnauthorized            = protocol.CodeUnauthorized
	ErrCodeKicked                  = "KICKED"
	ErrCodeNetworkDeleted          = "NETWORK_DELETED"
	ErrCodeReplaced                = "REPLACED" // 会话/成员身份已被另一客户端连接接管
	ErrCodeMemberGone              = "MEMBER_GONE"
	ErrCodeConnectionLost          = "CONNECTION_LOST"
	ErrCodeServerRestarting        = "SERVER_RESTARTING"
	ErrCodeProtocolError           = "PROTOCOL_ERROR"
	ErrCodeUnsupportedVersion      = protocol.CodeUnsupportedVersion
	ErrCodeTimeout                 = "TIMEOUT"
	ErrCodeCanceled                = "CANCELED"
	ErrCodeNetwork                 = "NETWORK"
	ErrCodeClosed                  = "CLOSED"
	ErrCodeInternal                = "INTERNAL"

	// VLAN/扩展（v0.2.5）：服务端未启用/不支持 VLAN（旧服务端对 VLAN 请求返回 UNSUPPORTED_MESSAGE 时亦映射为本码）。
	ErrCodeVLANUnsupported = protocol.CodeVLANUnsupported
)

// Error 是客户端核心返回的结构化错误。
//
// Code 为稳定的机器可读代码（协议 API 错误码如 "INVITE_EXPIRED" / "UNAUTHORIZED" / "TUNNEL_LOCKED"，
// 或本包定义的 ErrCode* 常量）。Message 为可直接展示的中文说明，不包含密钥、签名或载荷。
// Terminal 表示该错误不可通过重试恢复（如被踢、指纹变化、指纹不符、未授权），会话将停止重连。
type Error struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	RetryAfterMS int    `json:"retry_after_ms,omitempty"`
	Terminal     bool   `json:"terminal,omitempty"`
	Err          error  `json:"-"`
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

// ErrorCode 返回任意错误对应的稳定错误码字符串（无法识别时返回 "INTERNAL"）。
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
	if errors.Is(err, context.Canceled) {
		return ErrCodeCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrCodeTimeout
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

// ErrorText 把错误码映射为可直接展示的中文说明（未知代码返回空串）。
// 实际错误对象（*Error）的 Message 已包含中文说明；本函数供 GUI 映射底层 *protocol.APIError 或日志码。
func ErrorText(code string) string { return apiErrorText(code) }

// apiErrorText 把协议 API 错误码与客户端错误码映射为中文说明。
func apiErrorText(code string) string {
	switch code {
	case protocol.CodeBadRequest:
		return "请求参数不合法（请检查名称、昵称、端口、协议或角色值）"
	case protocol.CodeUnsupportedVersion:
		return "服务端与客户端协议版本不兼容（需要 gamelink/2 / v0.2.x）"
	case protocol.CodeUnauthorized:
		return "认证失败：凭据或设备身份与服务端不匹配"
	case protocol.CodeForbidden:
		return "没有权限执行该操作"
	case protocol.CodeNotAuthenticated:
		return "尚未完成认证"
	case protocol.CodeAlreadyAuthenticated:
		return "连接已完成认证"
	case protocol.CodeRateLimited:
		return "操作过于频繁，已被服务端限流，请稍后重试"
	case protocol.CodeServerBusy:
		return "服务端繁忙，请稍后重试"
	case protocol.CodeUnsupportedMessage:
		return "服务端不支持该请求"
	case protocol.CodeInternal:
		return "服务端内部错误"
	case protocol.CodeNetworkNotFound:
		return "网络不存在、已被删除，或尚未在当前连接上打开"
	case protocol.CodeNetworkExists:
		return "网络标识已存在（恢复已有网络请使用打开）"
	case protocol.CodeNetworkLimit:
		return "服务端网络数量已达上限"
	case protocol.CodeMemberNotFound:
		return "成员不存在或已离开网络"
	case protocol.CodeMemberLimit:
		return "网络成员数量已达上限"
	case protocol.CodeFingerprintInUse:
		return "该设备指纹已在本网络绑定其他成员身份（同一设备在同一网络只能加入一次）"
	case protocol.CodeFingerprintMismatch:
		return "设备指纹与成员绑定值不一致：设备指纹已变化，需要新邀请码以新设备身份加入"
	case ErrCodeFingerprintChanged:
		return "设备指纹已变化，本地旧成员身份已自动作废并停止重连；需要新邀请码以新设备身份重新加入（旧服务端记录留给管理员/房主踢出）"
	case ErrCodeCertFingerprintMismatch:
		return "服务器证书指纹与已固定值不一致（可能是中间人攻击或服务器重装），已中止连接且未发送任何凭据"
	case protocol.CodeDeviceBanned:
		return "该设备已被移出本网络并永久拉黑，无法再凭任何邀请码加入"
	case protocol.CodeInviteInvalid:
		return "邀请码无效或已失效（已被替换、撤销或邀请者已变更），请向邀请者索取新的 GLI2 邀请码"
	case protocol.CodeInviteExpired:
		return "邀请码已过期，请向邀请者索取新的 GLI2 邀请码"
	case protocol.CodeInviteTTLInvalid:
		return "邀请码有效期不合法（房主/管理员可选 1/3/7 日或长期；玩家固定 10 分钟、不可自选）"
	case protocol.CodeInviteConflict:
		return "邀请密钥与已有记录冲突，请重试生成"
	case protocol.CodeInviteNotFound:
		return "邀请记录不存在"
	case protocol.CodeInviteNotActive:
		return "该邀请记录已不是有效状态（已替换/撤销/失效/过期），无法撤销"
	case protocol.CodeTunnelNotFound:
		return "隧道不存在"
	case protocol.CodeTunnelExists:
		return "该网络已存在相同 service_id 的隧道"
	case protocol.CodeTunnelLimit:
		return "网络隧道总数已达上限"
	case protocol.CodePortConflict:
		return "外部端口已被该网络内其他同协议隧道占用"
	case protocol.CodeQuotaExceeded:
		return "玩家配额已满：每位玩家最多声明 2 条隧道（含停用/被锁的隧道）"
	case protocol.CodeTunnelLocked:
		return "隧道已被管理员或房主锁定，不能启用（可停用/删除，或等待有权限者解锁）"
	case protocol.CodeTunnelNotLocked:
		return "该隧道当前没有被锁定"
	case protocol.CodeTunnelRetained:
		return "访客保留隧道仅可删除，不能启用、停用或修改参数"
	case protocol.CodeVLANUnsupported:
		return "服务端不支持或未启用虚拟局域网（VLAN）能力，请将服务端升级到 v0.2.5 或更高版本"
	case protocol.CodeVLANRoomNotFound:
		return "VLAN 房间不存在或已被删除"
	case protocol.CodeVLANRoomLimit:
		return "VLAN 房间数量已达服务端上限"
	case protocol.CodeVLANRoomNameConflict:
		return "当前网络已存在同名 VLAN 房间"
	case protocol.CodeVLANSubnetConflict:
		return "VLAN 房间子网与当前网络的其他房间重叠"
	case protocol.CodeVLANInvalidSubnet:
		return "VLAN 房间子网非法（需为 RFC1918 私网的规范 IPv4 CIDR，前缀长度 /16../29）"
	case protocol.CodeVLANInvalidRange:
		return "VLAN 地址池或静态范围非法（越界、起止倒置、包含网络/广播地址、静态范围与自动池重叠或只填一端）"
	case protocol.CodeVLANNotJoined:
		return "当前未加入该 VLAN 房间（没有有效租约）"
	case protocol.CodeVLANAlreadyJoined:
		return "已在其他 VLAN 房间持有租约（同一身份全局只能加入一个房间），请先离开；或已在本房间持有不同租约"
	case protocol.CodeVLANPoolExhausted:
		return "VLAN 自动地址池已耗尽，没有空闲地址"
	case protocol.CodeVLANLeaseLimit:
		return "VLAN 房间租约数已达服务端上限"
	case protocol.CodeVLANIPConflict:
		return "请求的静态 IPv4 地址已被该房间的其他成员占用"
	case protocol.CodeVLANIPNotAllowed:
		return "请求的静态 IPv4 地址不在该房间允许的静态范围内"
	case ErrCodeInvalidArgument:
		return "参数不合法"
	case ErrCodeInvalidNickname:
		return "昵称不合法（最多 16 列：中文/全角/emoji 记 2 列、ASCII 记 1 列；不能含控制字符；可清空）"
	case ErrCodeHostNotFound:
		return "未找到该房主服务器配置，请先添加服务器"
	case ErrCodeHostInUse:
		return "仍有房主网络引用该服务器，无法删除或修改地址"
	case ErrCodeHostExists:
		return "目标服务器地址已存在"
	case ErrCodeNotConnected:
		return "网络尚未连接，请先启动/等待连接成功"
	case ErrCodeNotHost:
		return "该操作仅房主网络可用"
	case ErrCodeNotMember:
		return "该操作仅成员网络可用"
	case ErrCodeNoInvite:
		return "当前没有可分享的有效邀请码，请先生成/刷新"
	case ErrCodeNeedsInvite:
		return "本地成员身份已失效，需要导入新的 GLI2 邀请码重新加入"
	case ErrCodeAlreadyJoined:
		return "已经加入该网络，无需重复导入"
	case ErrCodeFingerprintNotConfirmed:
		return "尚未确认服务器证书指纹：请先探测并与服务端 init 输出核对后再确认"
	case ErrCodeFingerprintUnavailable:
		return "无法读取本机稳定设备标识，暂时无法计算设备指纹"
	case ErrCodeInvalidHostKey:
		return "建房密钥格式不正确（应为 glhost_ 开头的长密钥）"
	case ErrCodeInviteMalformed:
		return "邀请码格式不正确（应为 GLI2- 开头的长文本）"
	case ErrCodeInviteChecksum:
		return "邀请码校验和不匹配（可能复制不完整或抄写错误）"
	case ErrCodeInviteVersion:
		return "旧版 GLI1 邀请码与 v0.2.x（gamelink/2）不兼容，请让邀请者重新生成 GLI2 邀请码"
	case ErrCodeInviteAddress:
		return "邀请码中的服务器地址不合法"
	case ErrCodeKicked:
		return "你已被移出该网络，已停止自动重连；该设备指纹在本网络被永久拉黑，任何邀请码都无法再次加入"
	case ErrCodeNetworkDeleted:
		return "网络已被房主删除，已停止自动重连"
	case ErrCodeReplaced:
		return "该网络身份已在另一客户端上线（连接被接管），已停止自动重连"
	case ErrCodeMemberGone:
		return "成员身份在服务端已不存在，需要新的邀请码重新加入"
	case ErrCodeConnectionLost:
		return "与服务器的连接已断开"
	case ErrCodeServerRestarting:
		return "服务端正在停机/重启，将自动重连"
	case ErrCodeProtocolError:
		return "协议错误：服务端响应不符合 gamelink/2 约定"
	case ErrCodeTimeout:
		return "操作超时"
	case ErrCodeCanceled:
		return "操作已取消"
	case ErrCodeNetwork:
		return "无法连接服务器，请检查网络与服务器地址"
	case ErrCodeClosed:
		return "客户端已关闭"
	}
	return ""
}

// mapAPIError 把协议错误响应映射为 *Error。默认视为终态；限流、内部错误与繁忙可重试。
func mapAPIError(apiErr *protocol.APIError) *Error {
	if apiErr == nil {
		return newError(ErrCodeInternal, "服务端返回错误", true)
	}
	terminal := true
	switch apiErr.Code {
	case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
		terminal = false
	}
	msg := apiErrorText(apiErr.Code)
	if msg == "" {
		msg = apiErr.Message
	}
	if msg == "" {
		msg = apiErr.Code
	}
	return &Error{
		Code:         apiErr.Code,
		Message:      msg,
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
	// ListenerRetryInterval 是回环映射监听失败（如端口被占）后的重试间隔，默认 2s。
	ListenerRetryInterval time.Duration
	// EventBuffer 是事件订阅通道的缓冲长度，默认 128；缓冲满时丢弃最旧事件（可随时用 Status 取最新状态）。
	EventBuffer int
	// AutoStart 为 true 时 NewManager 会立即启动所有 Enabled 且未处于终态的网络。
	AutoStart bool
	// Now 可在测试中注入时钟；默认 time.Now。
	Now func() time.Time
	// FingerprintFunc 覆盖设备指纹采集（仅测试/自动化注入用；生产必须留空以使用真实采集）。
	// 返回的必须是不可逆哈希（protocol.DeviceFingerprintHash）；原始设备标识绝不返回值/日志/配置。
	FingerprintFunc func() (protocol.DeviceFingerprintHash, error)
	// DeviceNameFunc 覆盖设备名采集（仅测试/自动化注入用）。返回值会再经合法性清洗，非法/空则回退。
	DeviceNameFunc func() string
	// LoopbackBase 是回环映射地址分配的起始第二段（127.77.<LoopbackBase>.x，0..255；默认 0）。
	// 仅用于同机多客户端实例的自动化测试（每个实例分配不同 127.77.<n>.0/24 以避免回环映射端口冲突）；
	// 普通单实例客户端保持默认 0 即可（其多个网络在同实例内自动分配唯一 127.77.x.y）。
	LoopbackBase int
	// VLANReceiveQueue 是 VLAN 覆盖层接收回调队列的容量（完整 IPv4 包数），默认 256。
	// 队列满时（或未注册回调时）丢弃新包并计入 VLANDataStats.QueueDropped，绝不阻塞 QUIC 接收循环；
	// 回调在独立 goroutine 中串行 FIFO 调用，保证交付顺序。
	VLANReceiveQueue int

	// testHooks 仅包内测试使用（未导出）：在真实 server 集成测试中确定性地门闩/延迟 INVITE_LIST 响应
	// （LN-002 事件代次保护），或在成员认证成功后、认证快照应用前停住/观测所有者侧首个网络视图的登记窗口
	// （LN-R022-01 回归）。生产路径恒为 nil，无任何行为影响。
	testHooks *testHooks
}

// testHooks 是包内测试可注入的时序钩子（未导出；仅通过 Options.testHooks 传入）。
type testHooks struct {
	// beforeInviteListResponse 在收到成功的 INVITE_LIST 响应之后、应用/校验事件代次之前调用；
	// 返回非 nil 错误时放弃本次响应（并参与同步失败/重试路径）。
	beforeInviteListResponse func(ctx context.Context, networkID protocol.NetworkID) error
	// beforeRelaySync 在成员连接认证成功、setConnected 之后、applySnapshot（进而 syncNetwork 登记
	// relayConn.nets/own）之前调用；用于确定性复现“服务端已广播隧道 online 并转发请求，而所有者客户端
	// 尚未完成首个网络视图登记”的重连窗口。生产路径恒为 nil。
	beforeRelaySync func(networkID protocol.NetworkID)
	// onOwnerDatagramAwaitingSync 在所有者侧 relayConn 收到 DATAGRAM 时网络视图尚未登记、进入短暂等待时调用；
	// 用于确定性验证该窗口内的数据报被保留而不是丢弃。生产路径恒为 nil。
	onOwnerDatagramAwaitingSync func(networkID protocol.NetworkID, serviceID protocol.ServiceID)
	// beforeRelayArm 在 armVLANDataPlane 已计算/发布新活动租约（持有 Manager 状态锁）而尚未调用
	// relay.setVLANLease 武装数据面时调用；仅用于确定性回归验证“公开 Active/SendVLANPacket 的可见性不早于
	// relay 收发就绪”（LN-R025-03）。生产路径恒为 nil。
	beforeRelayArm func(networkID protocol.NetworkID)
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
	if o.ListenerRetryInterval <= 0 {
		o.ListenerRetryInterval = 2 * time.Second
	}
	if o.EventBuffer <= 0 {
		o.EventBuffer = 128
	}
	if o.VLANReceiveQueue <= 0 {
		o.VLANReceiveQueue = 256
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}
