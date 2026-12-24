package client

import (
	"context"
	"errors"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// memberEstablished 是 ImportInvite 首次加入成功后直接交给成员会话的首条连接
// （避免刚加入就断开再恢复造成成员离线/在线抖动）。
type memberEstablished struct {
	cc      *controlConn
	relay   *relayConn
	limits  protocol.Limits
	role    protocol.Role
	network protocol.NetworkState
}

// runMember 是成员会话（每个网络一条 QUIC 连接）的 run 循环：
// 每轮先校验本机设备指纹与本地身份绑定值一致，再走 MEMBER_RESUME（带设备签名 + 指纹哈希），
// 成功后应用快照/同步中继；普通断开按指数退避重连，终态（被踢/拉黑/指纹变化/网络删除/被接管等）停止。
func (s *session) runMember() {
	defer close(s.done)
	defer s.m.onMemberSessionExit(s)

	attempt := 0
	for {
		if s.isStopped() {
			return
		}
		p, ok := s.m.memberProfileForSession(s.nid, s.memberID)
		if !ok {
			return // 配置被移除/禁用/身份已变更
		}

		// 每次连接前重新计算设备指纹并与本地档案绑定值比对；不一致立即作废本地旧成员凭据。
		cur, ferr := s.m.currentFingerprint()
		if ferr != nil {
			s.m.markMemberReconnecting(s.nid, &Error{
				Code: ErrCodeFingerprintUnavailable, Message: apiErrorText(ErrCodeFingerprintUnavailable) + "：" + shortDetail(ferr.Error()), Terminal: false, Err: ferr,
			})
			attempt++
			if !sleepCtx(s.ctx, s.m.backoffDelay(attempt-1)) {
				return
			}
			continue
		}
		if p.FingerprintHash.IsZero() || cur != p.FingerprintHash {
			s.m.handleMemberFingerprintChanged(s.nid, s, p, cur)
			return
		}
		if s.m.deviceSeedFor(s.nid).IsZero() {
			s.m.markMemberTerminal(s.nid, s, terminalInfo{Code: ErrCodeNeedsInvite, Message: "本地设备密钥缺失，需要新的邀请码重新加入", At: s.m.nowUnix()})
			return
		}

		if attempt > 0 {
			if !sleepCtx(s.ctx, s.m.backoffDelay(attempt-1)) {
				return
			}
			// 退避后继续本次尝试（不额外 continue，避免再次进入退避分支）；睡眠期间指纹/身份若变化，
			// 由下方成员连接流程（或 ImportInvite 停止本会话）兜底。
		}

		// 首次加入建立好的连接（仅 ImportInvite 路径存在）。
		if est := s.takeInitial(); est != nil {
			if s.isStopped() {
				est.cc.closeQuietly("stopped")
				est.relay.close()
				return
			}
			err, authed := s.serveMemberConn(p, est.cc, est.relay, est.role, est.network, est.limits)
			if s.isStopped() {
				return
			}
			if err == nil {
				return
			}
			if err.Terminal {
				s.m.markMemberTerminal(s.nid, s, terminalInfo{Code: err.Code, Message: err.Message, At: s.m.nowUnix()})
				return
			}
			s.m.markMemberReconnecting(s.nid, err)
			if authed {
				attempt = 1
			} else {
				attempt++
			}
			continue
		}

		err, authed := s.memberConnectAndServe(p, cur)
		if err == nil {
			return // 主动停止或事件已处理终态
		}
		if s.isStopped() {
			return
		}
		if err.Terminal {
			s.m.markMemberTerminal(s.nid, s, terminalInfo{Code: err.Code, Message: err.Message, At: s.m.nowUnix()})
			return
		}
		s.m.markMemberReconnecting(s.nid, err)
		if authed {
			attempt = 1
		} else {
			attempt++
		}
	}
}

func (s *session) takeInitial() *memberEstablished {
	s.mu.Lock()
	defer s.mu.Unlock()
	est := s.initial
	s.initial = nil
	return est
}

// memberConnectAndServe 拨号 → HELLO → MEMBER_RESUME（签名 + 指纹哈希）→ 服务。
func (s *session) memberConnectAndServe(p config.NetworkProfile, cur protocol.DeviceFingerprintHash) (*Error, bool) {
	if p.ServerFingerprint.IsZero() {
		return newError(ErrCodeFingerprintNotConfirmed, "成员网络缺少邀请码携带的服务器证书指纹，已拒绝拨号", true), false
	}
	seed := s.m.deviceSeedFor(s.nid)
	if seed.IsZero() {
		return newError(ErrCodeNeedsInvite, "本地设备密钥缺失，需要新的邀请码重新加入", true), false
	}
	dctx, dcancel := context.WithTimeout(s.ctx, s.m.opts.ConnectTimeout)
	cc, sh, derr := dialControl(dctx, p.ServerAddress, p.ServerFingerprint, "member", s.handlers())
	dcancel()
	if s.isStopped() {
		if cc != nil {
			cc.closeQuietly("stopped")
		}
		return nil, false
	}
	if derr != nil {
		ce := asClientError(derr, s.ctx)
		if ce.Code == ErrCodeCertFingerprintMismatch {
			return ce, false
		}
		if ce.Code == ErrCodeCanceled {
			ce = &Error{Code: ErrCodeConnectionLost, Message: "连接已取消", Terminal: false, Err: derr}
		}
		return ce, false
	}
	s.m.updateServerTime(sh.ServerTime)

	// 先占位：MEMBER_RESUME 成功响应与紧随其后的广播事件都按 revision 幂等应用。
	s.attachPlaceholder(s.nid, parseLoopback(p.LoopbackIP), p.MemberRole)

	sig := protocol.SignMemberResume(seed.PrivateKey(), sh.Nonce, s.nid, p.MemberID)
	rctx, rcancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
	data, rerr := callData[protocol.MemberAuthData](cc, rctx, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID:       s.nid,
		MemberID:        p.MemberID,
		FingerprintHash: cur,
		Signature:       sig,
	})
	rcancel()
	if s.isStopped() {
		cc.closeQuietly("stopped")
		s.detachNet(s.nid)
		return nil, false
	}
	if rerr != nil {
		cc.closeQuietly("member resume failed")
		s.detachNet(s.nid)
		return classifyMemberResumeError(rerr, cc), false
	}
	relay := newRelayConn(s, cc, sh.Limits, false, p.MemberID)
	return s.serveMemberConn(p, cc, relay, data.Role, data.Network, sh.Limits)
}

// serveMemberConn 在已认证的成员连接上应用快照、同步资料并服务直到连接关闭/停止。
func (s *session) serveMemberConn(p config.NetworkProfile, cc *controlConn, relay *relayConn, role protocol.Role, network protocol.NetworkState, limits protocol.Limits) (*Error, bool) {
	s.setConnected(cc, relay, limits)
	s.m.setNetworkLimits(s.nid, limits)
	s.attachPlaceholder(s.nid, parseLoopback(p.LoopbackIP), p.MemberRole)

	cleanup := func() {
		cc.closeQuietly("member session ended")
		relay.close()
		s.dropAttached()
		s.m.onMemberConnectionClosed(s.nid)
	}
	defer cleanup()

	// 认证响应携带当前角色；快照中的成员记录为权威（applySnapshot 会据此更新角色并触发能力刷新）。
	s.setAuthRole(s.nid, role)
	s.applySnapshot(s.nid, network)
	s.m.onNetworkOnline(s.nid, false, p.MemberID)

	// 补拉一次快照，覆盖“认证响应与占位之间到达的事件”窗口（同 revision 幂等）。
	s.refreshSnapshotFromConn(cc, s.nid)

	// 恢复当前可见邀请记录（事件只在变化时下发）。
	if !s.isStopped() {
		ictx, icancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
		inv, ierr := callData[protocol.InviteListData](cc, ictx, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: s.nid})
		icancel()
		if ierr == nil && !s.isStopped() {
			s.m.onInviteState(s.nid, inv.Invites)
		}
	}

	// 把全局昵称与只读设备名同步到本网络成员资料（离线期间可能已变更；相同则服务端幂等）。
	if !s.isStopped() {
		pctx, pcancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
		pdata, perr := callData[protocol.NetworkData](cc, pctx, protocol.TypeProfileUpdate, &protocol.ProfileUpdateRequest{
			NetworkID:  s.nid,
			Nickname:   s.m.nicknameString(),
			DeviceName: s.m.deviceNameString(),
		})
		pcancel()
		if perr == nil && !s.isStopped() {
			s.applySnapshot(s.nid, pdata.Network)
		}
	}

	select {
	case <-s.ctx.Done():
		return nil, true
	case <-cc.closed:
		if s.isStopped() {
			return nil, true
		}
		s.mu.Lock()
		kicked, deleted, replaced := s.kickedSeen, s.deletedSeen, s.replacedSeen
		s.mu.Unlock()
		if kicked || deleted {
			// 事件回调已写入终态并作废本地凭据；这里只结束循环。
			return nil, true
		}
		if replaced {
			return newError(ErrCodeReplaced, apiErrorText(ErrCodeReplaced), true), true
		}
		return classifyMemberCloseError(cc.closedError()), true
	}
}

// classifyMemberResumeError 把 MEMBER_RESUME 失败分类为终态/可重试错误（协议 §4.5.2/§8）。
func classifyMemberResumeError(err error, cc *controlConn) *Error {
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case protocol.CodeFingerprintMismatch:
			return &Error{Code: ErrCodeFingerprintChanged, Message: apiErrorText(protocol.CodeFingerprintMismatch), Terminal: true, Err: apiErr}
		case protocol.CodeDeviceBanned:
			return &Error{Code: protocol.CodeDeviceBanned, Message: apiErrorText(protocol.CodeDeviceBanned), Terminal: true, Err: apiErr}
		case protocol.CodeMemberNotFound:
			return &Error{Code: protocol.CodeMemberNotFound, Message: apiErrorText(protocol.CodeMemberNotFound) + "；需要新的邀请码重新加入", Terminal: true, Err: apiErr}
		case protocol.CodeNetworkNotFound:
			return &Error{Code: protocol.CodeNetworkNotFound, Message: "网络不存在或已被删除（服务端状态可能已丢失）；已停止自动重连", Terminal: true, Err: apiErr}
		case protocol.CodeRateLimited:
			return &Error{Code: protocol.CodeRateLimited, Message: apiErrorText(protocol.CodeRateLimited), RetryAfterMS: apiErr.RetryAfterMS, Terminal: false, Err: apiErr}
		case protocol.CodeInternal, protocol.CodeServerBusy:
			return &Error{Code: apiErr.Code, Message: apiErrorText(apiErr.Code), RetryAfterMS: apiErr.RetryAfterMS, Terminal: false, Err: apiErr}
		default:
			return mapAPIError(apiErr)
		}
	}
	ce := asClientError(err, nil)
	if code, _, _, ok := appErrorOf(cc.closedError()); ok {
		switch code {
		case protocol.ConnErrAuthFailed:
			return newError(ErrCodeUnauthorized, "成员认证失败（签名/设备身份与服务端不匹配）", true)
		case protocol.ConnErrRateLimited:
			return newError(protocol.CodeRateLimited, apiErrorText(protocol.CodeRateLimited), false)
		case protocol.ConnErrServerBusy:
			return newError(ErrCodeServerConnectionBusy, "服务端连接数已满，稍后自动重试", false)
		case protocol.ConnErrProtocolError:
			return newError(ErrCodeProtocolError, "服务端以协议错误关闭连接（可能协议版本不兼容）", true)
		}
	}
	if ce.Code == ErrCodeCanceled {
		return &Error{Code: ErrCodeConnectionLost, Message: "连接已取消", Terminal: false, Err: err}
	}
	return ce
}

// classifyMemberCloseError 分类已建立成员连接的关闭原因。
func classifyMemberCloseError(cause error) *Error {
	if code, _, _, ok := appErrorOf(cause); ok {
		switch code {
		case protocol.ConnErrKicked:
			return newError(ErrCodeKicked, apiErrorText(ErrCodeKicked), true)
		case protocol.ConnErrNetworkDeleted:
			return newError(ErrCodeNetworkDeleted, apiErrorText(ErrCodeNetworkDeleted), true)
		case protocol.ConnErrGoingAway:
			return newError(ErrCodeServerRestarting, apiErrorText(ErrCodeServerRestarting), false)
		case protocol.ConnErrAuthFailed:
			return newError(ErrCodeUnauthorized, "成员认证失败（签名/设备身份与服务端不匹配）", true)
		case protocol.ConnErrProtocolError:
			return newError(ErrCodeProtocolError, "服务端以协议错误关闭连接", true)
		case protocol.ConnErrRateLimited:
			return newError(protocol.CodeRateLimited, apiErrorText(protocol.CodeRateLimited), false)
		case protocol.ConnErrServerBusy:
			return newError(ErrCodeServerConnectionBusy, "服务端连接数已满，稍后自动重试", false)
		}
	}
	return asClientError(cause, nil)
}
