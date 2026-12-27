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

// serveMemberConn 在已认证的成员连接上应用快照、同步可见邀请与资料并服务直到连接关闭/停止。
//
// 就绪顺序（LN-002）：setConnected → 占位/角色 → 应用认证快照 → NETWORK_GET 补拉快照 →
// 初始 INVITE_LIST 同步并应用（带重试/事件代次保护）→ onNetworkOnline（置 online 并唤醒 WaitReady）→
// best-effort PROFILE_UPDATE → 事件服务循环（角色变化时主动重拉 INVITE_LIST）。
// 关键保证：WaitReady/ConnectNetwork 返回（StateOnline/Connected）时，Status().Invites 已包含本次连接
// 按当前角色过滤的完整可见邀请历史；邀请同步失败不会进入 online，而是按关闭/可重试错误处理（重连重试）。
func (s *session) serveMemberConn(p config.NetworkProfile, cc *controlConn, relay *relayConn, role protocol.Role, network protocol.NetworkState, limits protocol.Limits) (*Error, bool) {
	s.setConnected(cc, relay, limits)
	s.m.setNetworkLimits(s.nid, limits)
	s.attachPlaceholder(s.nid, parseLoopback(p.LoopbackIP), p.MemberRole)
	s.applyServerCapabilities(s.nid, cc)

	cleanup := func() {
		cc.closeQuietly("member session ended")
		relay.close()
		s.dropAttached()
		s.m.onMemberConnectionClosed(s.nid)
	}
	defer cleanup()

	// 认证响应携带当前角色；快照中的成员记录为权威（applySnapshot 会据此更新角色并触发能力刷新）。
	s.setAuthRole(s.nid, role)
	// 仅测试钩子（生产为 nil）：在认证快照应用（syncNetwork 登记所有者路径）之前提供确定性窗口。
	if hook := s.m.opts.testHooks; hook != nil && hook.beforeRelaySync != nil {
		hook.beforeRelaySync(s.nid)
	}
	s.applySnapshot(s.nid, network)

	// 补拉一次快照，覆盖“认证响应与占位之间到达的事件”窗口（同 revision 幂等）；同时保证随后的初始
	// 邀请同步依据最新角色/成员表（可见范围派生自二者）。
	s.refreshSnapshotFromConn(cc, s.nid)
	if s.isStopped() {
		return nil, true
	}

	// LN-002：恢复当前可见邀请记录（事件只在变化时下发，重连后必须主动拉全量），且必须在
	// onNetworkOnline 之前完成并应用——否则 WaitReady 会被提前唤醒，一次性 CLI 可能在同步完成前
	// 退出并打印空/过期列表。失败不进入 online：连接已关闭则按关闭码/事件分类，存活则返回可重试错误
	// （runMember 退避重连后重新同步），不丢事件、不死锁。
	if ierr := s.syncInvitesFromConn(s.ctx, cc, s.nid, inviteSyncAttempts); ierr != nil {
		return s.classifyMemberSyncFailure(cc, ierr)
	}
	if s.isStopped() || s.ctx.Err() != nil {
		return nil, true
	}
	// v0.2.5：重连/首次加入后同步拉取 VLAN 全量快照，恢复（或清除）自身租约与数据面；旧服务端跳过。
	s.beginVLANInitialSync(cc, s.nid)
	if s.isStopped() || s.ctx.Err() != nil {
		return nil, true
	}

	// 快照与初始可见邀请均已应用：标记在线并唤醒 WaitReady/ConnectNetwork。
	s.m.onNetworkOnline(s.nid, false, p.MemberID)
	s.vlanAfterOnline(s.nid)

	// 把全局昵称与只读设备名同步到本网络成员资料（离线期间可能已变更；相同则服务端幂等；best-effort）。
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

	for {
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
		case <-s.inviteWakeCh:
			// 快照显示本人角色实际变化：服务端只在自身 active 邀请失效时推送 EVENT_INVITE_STATE；
			// 例如访客/玩家被晋升管理员且尚无自己的邀请时不会收到全量事件，这里主动重拉，确保
			// 长驻会话/桌面端无需重连即可看到新角色可见的完整邀请记录（降权也即时纠正缓存）。
			if s.isStopped() || s.currentConn() != cc {
				return nil, true
			}
			_ = s.syncInvitesFromConn(s.ctx, cc, s.nid, inviteSyncAttempts)
		}
	}
}

// classifyMemberSyncFailure 把“认证成功后初始邀请同步失败”分类为会话错误：
//   - 会话已停止/ctx 取消：返回 (nil, _)，由调用方按主动停止处理；
//   - 同步期间被踢/网络被删：事件回调已写入终态并作废本地凭据，返回 (nil, _) 仅结束循环；
//   - 被另一连接接管：终态 REPLACED；
//   - 连接已关闭：按关闭码分类（GOING_AWAY 可重试；KICKED/NETWORK_DELETED/协议错误等终态）；
//   - 连接仍存活但同步失败（超时/限流/内部错误/繁忙等）：返回非终态错误，由 runMember 退避重连后
//     重新认证并再次执行初始同步；WaitReady 继续等待直到真正就绪或终态/ctx 超时。
func (s *session) classifyMemberSyncFailure(cc *controlConn, cause error) (*Error, bool) {
	if s.isStopped() || s.ctx.Err() != nil {
		return nil, true
	}
	s.mu.Lock()
	kicked, deleted, replaced := s.kickedSeen, s.deletedSeen, s.replacedSeen
	s.mu.Unlock()
	if kicked || deleted {
		return nil, true
	}
	if replaced {
		return newError(ErrCodeReplaced, apiErrorText(ErrCodeReplaced), true), true
	}
	if cc.isClosed() {
		return classifyMemberCloseError(cc.closedError()), true
	}
	ce := toClientError(cause)
	if ce == nil {
		ce = newError(ErrCodeConnectionLost, "同步可见邀请列表失败", false)
	}
	return &Error{Code: ce.Code, Message: ce.Message, RetryAfterMS: ce.RetryAfterMS, Terminal: false, Err: ce.Err}, true
}

// classifyMemberResumeError 把 MEMBER_RESUME 失败分类为终态/可重试错误（协议 §4.5.2/§8）。
func classifyMemberResumeError(err error, cc *controlConn) *Error {
	var closedErr error
	if cc != nil {
		closedErr = cc.closedError()
	}
	return classifyMemberResumeFailure(err, closedErr)
}

// classifyMemberResumeFailure 是 classifyMemberResumeError 的分类核心（err=请求错误；closedErr=连接关闭原因）。
//   - 优先使用失败响应帧（*protocol.APIError）；LN-R025-02（v0.2.6）：失败帧未送达时从 CONNECTION_CLOSE
//     reason 的 `; code=<API错误码>` 兜底后缀还原等价 API 错误码，走同一映射（DEVICE_BANNED 终态、
//     FINGERPRINT_MISMATCH → FINGERPRINT_CHANGED 终态、MEMBER_NOT_FOUND/NETWORK_NOT_FOUND 终态、
//     RATE_LIMITED/INTERNAL/SERVER_BUSY 非终态重试、其余按 mapAPIError）；
//   - 无兜底后缀（旧服务端/事件关闭/无失败帧的立即关闭）：沿用既有按 QUIC 关闭码回退，行为不变。
func classifyMemberResumeFailure(err error, closedErr error) *Error {
	var apiErr *protocol.APIError
	if !errors.As(err, &apiErr) {
		apiErr = failCloseAPIErrorFrom(closedErr)
	}
	if apiErr != nil {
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
	if code, _, _, ok := appErrorOf(closedErr); ok {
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
