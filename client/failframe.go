package client

import (
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件实现 LN-R025-02（v0.2.6）的客户端侧权威失败原因兜底解析：
//
// 背景：服务端在 MEMBER_JOIN/MEMBER_RESUME/HOST_AUTH/HELLO 等失败路径先写出权威失败响应帧
// （error.code = INVITE_INVALID/DEVICE_BANNED/UNAUTHORIZED/...），再以应用关闭码结束 QUIC 连接。
// 高负载或短冲刷窗口下，失败帧可能在 CONNECTION_CLOSE 之后才到/被丢弃，客户端只拿到关闭码
// （如 ConnErrAuthFailed=0x1002）而退化为通用 UNAUTHORIZED。
//
// v0.2.6 服务端加固（server/conn.go）：权威失败响应帧写出后保持连接等待对端确认（读取失败响应后
// 主动 closeQuietly）或 DefaultFailCloseGrace 到期；关闭 reason 统一追加
// `<原 reason>; code=<API错误码>`（仅公开 API 错误码；事件关闭 kicked/network deleted/replaced/
// server shutdown 与无失败帧的立即关闭不追加）。该后缀对旧客户端透明（仍按关闭码回退）。
//
// 客户端约定：仅在 errors.As 未取得 *protocol.APIError 失败帧时，才从 remote CONNECTION_CLOSE 的
// reason 解析最后一个 `; code=` 后缀并还原为等价的 API 错误码，再走与收到失败帧完全相同的分类逻辑
// （有帧时始终以帧为准，帧内的 message/retry_after_ms 优先）。无后缀/不合法的 reason 返回 nil，
// 调用方沿用既有按关闭码的回退分类（旧服务端行为不变）。无需在连接关闭后 sleep/drain：读取失败帧后
// 立即 closeQuietly 即是对服务端的确认，服务端据此立即清理。

// failCloseCodeMarker 是服务端权威失败关闭 reason 的兜底编码标记（分号 + 一个空格，精确匹配）。
const failCloseCodeMarker = "; code="

// failCloseAPICodeMaxLen 是兜底 API 错误码的最大长度上限（所有公开 API 错误码均远小于该值）。
const failCloseAPICodeMaxLen = 64

// failCloseAPICode 从 CONNECTION_CLOSE 的 reason 中解析服务端兜底的权威 API 错误码：
//   - 只取最后一个 `; code=` 之后的部分（原 reason 文本不被信任，也不参与分类）；
//   - 值必须是 1..64 个字符且仅由大写字母 A-Z、数字 0-9 与下划线 `_` 组成（公开错误码形如
//     INVITE_INVALID / DEVICE_BANNED / RATE_LIMITED；空值、小写、连字符、空格、换行等一律拒绝）；
//   - 不符合时返回空串（调用方按无兜底处理，绝不据此猜测或覆盖真实关闭码语义）。
func failCloseAPICode(reason string) string {
	i := strings.LastIndex(reason, failCloseCodeMarker)
	if i < 0 {
		return ""
	}
	code := reason[i+len(failCloseCodeMarker):]
	if len(code) == 0 || len(code) > failCloseAPICodeMaxLen {
		return ""
	}
	for j := 0; j < len(code); j++ {
		b := code[j]
		if (b < 'A' || b > 'Z') && (b < '0' || b > '9') && b != '_' {
			return ""
		}
	}
	return code
}

// failCloseAPIErrorFrom 从已取得的连接关闭原因（通常是 *quic.ApplicationError）还原服务端兜底的
// 权威 API 错误码；无可用兜底码时返回 nil。返回的 *protocol.APIError 只带 Code（message 与
// retry_after_ms 只在失败响应帧内出现，关闭 reason 不携带）。
func failCloseAPIErrorFrom(closedErr error) *protocol.APIError {
	if closedErr == nil {
		return nil
	}
	if _, reason, _, ok := appErrorOf(closedErr); ok {
		if code := failCloseAPICode(reason); code != "" {
			return &protocol.APIError{Code: code}
		}
	}
	return nil
}

// failCloseAPIError 是 failCloseAPIErrorFrom(cc.closedError()) 的便捷形式；cc 为 nil 时返回 nil。
func failCloseAPIError(cc *controlConn) *protocol.APIError {
	if cc == nil {
		return nil
	}
	return failCloseAPIErrorFrom(cc.closedError())
}
