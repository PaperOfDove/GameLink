package client

import (
	"context"
	"errors"

	"github.com/game-link/game-link/pkg/protocol"
)

// hostDesiredNet 是房主会话循环从配置读取的期望网络（Enabled、未终态、归属该服务器）。
type hostDesiredNet struct {
	nid      protocol.NetworkID
	loopback string
	name     string
	create   bool // 本地新建、尚未在服务端 NETWORK_CREATE
}

// runHost 是房主会话的 run 循环（每个服务器地址一个会话；同一 QUIC 连接管理该服务器的多个网络）。
func (s *session) runHost() {
	defer close(s.done)
	defer s.m.onHostSessionExit(s)

	attempt := 0
	for {
		if s.isStopped() {
			return
		}
		nets := s.m.hostDesiredNetworks(s.addr)
		if len(nets) == 0 {
			return
		}
		if attempt > 0 {
			if !sleepCtx(s.ctx, s.m.backoffDelay(attempt-1)) {
				return
			}
			// 退避后重新读取期望网络集合，再立即尝试连接（不额外 continue，避免再次进入退避分支）。
			nets = s.m.hostDesiredNetworks(s.addr)
			if len(nets) == 0 {
				return
			}
		}
		err, authed := s.hostConnectAndServe(nets)
		if err == nil {
			return // 主动停止（StopNetwork/Close）
		}
		if s.isStopped() {
			return
		}
		if err.Terminal {
			// 认证/协议类终态：影响该服务器下所有仍期望的房主网络。
			s.m.terminalHostNets(s.addr, terminalInfo{Code: err.Code, Message: err.Message, At: s.m.nowUnix()})
			return
		}
		if s.m.hostDesiredCount(s.addr) == 0 {
			return
		}
		s.m.markHostReconnecting(s.addr, err)
		if authed {
			attempt = 1
		} else {
			attempt++
		}
	}
}

// hostConnectAndServe 进行一次拨号 → HELLO → HOST_AUTH → 各网络 CREATE/OPEN → 对账 → 服务，直到连接断开/停止。
// 返回 (nil, _) 表示主动停止；非 nil 的 *Error.Terminal 表示应停止重连的终态。
func (s *session) hostConnectAndServe(nets []hostDesiredNet) (*Error, bool) {
	pinned, hostKey, ok := s.m.hostCredentials(s.addr)
	if !ok || pinned.IsZero() {
		return newError(ErrCodeFingerprintNotConfirmed, apiErrorText(ErrCodeFingerprintNotConfirmed), true), false
	}
	if hostKey == "" {
		return newError(ErrCodeInvalidHostKey, apiErrorText(ErrCodeInvalidHostKey), true), false
	}
	raw, perr := protocol.ParseHostKey(hostKey)
	if perr != nil {
		return wrapError(ErrCodeInvalidHostKey, apiErrorText(ErrCodeInvalidHostKey), true, perr), false
	}
	priv, _ := protocol.DeriveHostKeyPair(raw)

	dctx, dcancel := context.WithTimeout(s.ctx, s.m.opts.ConnectTimeout)
	cc, sh, derr := dialControl(dctx, s.addr, pinned, "host", s.handlers())
	dcancel()
	if s.isStopped() {
		if cc != nil {
			cc.closeQuietly("stopped")
		}
		return nil, false
	}
	if derr != nil {
		ce := asClientError(derr, s.ctx)
		if ce.Code == ErrCodeCanceled {
			ce = &Error{Code: ErrCodeConnectionLost, Message: "连接已取消", Terminal: false, Err: derr}
		}
		return ce, false
	}
	s.m.updateServerTime(sh.ServerTime)

	// HOST_AUTH
	sig := protocol.SignHostAuth(priv, sh.Nonce)
	actx, acancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
	_, aerr := callData[protocol.HostAuthData](cc, actx, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: sig})
	acancel()
	if s.isStopped() {
		cc.closeQuietly("stopped")
		return nil, false
	}
	if aerr != nil {
		cc.closeQuietly("host auth failed")
		return classifyHostAuthError(aerr, cc), false
	}

	relay := newRelayConn(s, cc, sh.Limits, true, protocol.MemberID{})
	s.setConnected(cc, relay, sh.Limits)
	for _, n := range nets {
		s.m.setNetworkLimits(n.nid, sh.Limits)
		s.applyServerCapabilities(n.nid, cc)
	}

	cleanup := func() {
		ids := s.attachedIDs()
		cc.closeQuietly("host session ended")
		relay.close()
		s.dropAttached()
		s.m.onHostConnectionClosed(s, ids)
	}
	defer cleanup()

	// 先为全部期望网络占位：响应与紧随其后的广播事件都按 revision 幂等应用。
	for _, n := range nets {
		s.attachPlaceholder(n.nid, parseLoopback(n.loopback), protocol.RoleHost)
	}

	bound := 0
	var lastErr *Error
	for _, n := range nets {
		if s.isStopped() {
			return nil, true
		}
		if oerr := s.hostOpenOne(cc, n); oerr != nil {
			if s.isStopped() {
				return nil, true
			}
			if oerr.Code == ErrCodeCanceled && s.ctx.Err() != nil {
				return nil, true
			}
			s.detachNet(n.nid)
			if oerr.Terminal {
				if n.create {
					s.m.clearPendingCreate(n.nid)
				}
				s.m.markHostNetworkTerminal(n.nid, terminalInfo{Code: oerr.Code, Message: oerr.Message, At: s.m.nowUnix()})
			} else {
				lastErr = oerr
			}
			continue
		}
		bound++
	}
	if bound == 0 {
		if lastErr != nil {
			return lastErr, true
		}
		return newError(ErrCodeConnectionLost, "未能打开任何房主网络", false), true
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
			replaced := s.replacedSeen
			s.mu.Unlock()
			if replaced {
				return newError(ErrCodeReplaced, apiErrorText(ErrCodeReplaced), true), true
			}
			ce := asClientError(cc.closedError(), nil)
			if ce.Code == ErrCodeCertFingerprintMismatch || ce.Code == ErrCodeUnsupportedVersion || ce.Code == ErrCodeProtocolError {
				return ce, true
			}
			return ce, true
		case <-s.wakeCh:
			// 运行中新增了房主网络（CreateHostNetwork）：立即 CREATE/OPEN 并纳入本连接。
			s.hostReconcileNew(cc)
		}
	}
}

// hostReconcileNew 为运行中的房主会话接纳新出现的期望网络。
func (s *session) hostReconcileNew(cc *controlConn) {
	if s.isStopped() || s.currentConn() != cc {
		return
	}
	nets := s.m.hostDesiredNetworks(s.addr)
	for _, n := range nets {
		if s.isStopped() || s.currentConn() != cc {
			return
		}
		if s.isAttached(n.nid) {
			continue
		}
		s.applyServerCapabilities(n.nid, cc)
		s.attachPlaceholder(n.nid, parseLoopback(n.loopback), protocol.RoleHost)
		if oerr := s.hostOpenOne(cc, n); oerr != nil {
			s.detachNet(n.nid)
			if oerr.Terminal {
				if n.create {
					s.m.clearPendingCreate(n.nid)
				}
				s.m.markHostNetworkTerminal(n.nid, terminalInfo{Code: oerr.Code, Message: oerr.Message, At: s.m.nowUnix()})
			}
		}
	}
}

// hostOpenOne 对单个期望网络执行 NETWORK_CREATE（新网络）或 NETWORK_OPEN（恢复/接管），并完成对账与上线。
func (s *session) hostOpenOne(cc *controlConn, n hostDesiredNet) *Error {
	if n.create {
		ctx, cancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
		resp, err := cc.call(ctx, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{
			NetworkID:  n.nid,
			Name:       n.name,
			DeviceName: s.m.deviceNameString(),
			Nickname:   s.m.nicknameString(),
		})
		cancel()
		if s.isStopped() {
			return newError(ErrCodeCanceled, "操作已取消", false)
		}
		if err != nil {
			ce := toClientError(err)
			if ce.Code == ErrCodeCanceled && s.ctx.Err() != nil {
				return ce
			}
			if ce.Code != protocol.CodeNetworkExists {
				return ce
			}
			// 服务器已存在同 ID 网络（如上次创建响应丢失）：清除待创建标记并按 OPEN 恢复。
			s.m.clearPendingCreate(n.nid)
		} else {
			var data protocol.NetworkData
			if derr := resp.DecodeData(&data); derr != nil {
				return toClientError(derr)
			}
			s.m.clearPendingCreate(n.nid)
			s.afterNetworkOpened(cc, n.nid, data.Network)
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
	resp, err := cc.call(ctx, protocol.TypeNetworkOpen, &protocol.NetworkOpenRequest{
		NetworkID:  n.nid,
		DeviceName: s.m.deviceNameString(),
		Nickname:   s.m.nicknameString(),
	})
	cancel()
	if s.isStopped() {
		return newError(ErrCodeCanceled, "操作已取消", false)
	}
	if err != nil {
		return toClientError(err)
	}
	var data protocol.NetworkData
	if derr := resp.DecodeData(&data); derr != nil {
		return toClientError(derr)
	}
	s.afterNetworkOpened(cc, n.nid, data.Network)
	return nil
}

// afterNetworkOpened 在 CREATE/OPEN 成功后应用快照、拉取可见邀请列表并应用（带事件代次保护）、
// 标记在线并对其本地隧道登记。与成员路径一致：邀请全量先于 onNetworkOnline 应用。
func (s *session) afterNetworkOpened(cc *controlConn, nid protocol.NetworkID, snap protocol.NetworkState) {
	s.applyServerCapabilities(nid, cc)
	s.applySnapshot(nid, snap)
	// 事件只在变化时下发：恢复当前可见邀请全量（失败保持既有 best-effort 语义：事件/下次刷新补齐，
	// 不阻塞房主上线；但绝不把较旧响应覆盖到同连接上已分发的新邀请事件之上）。
	_ = s.syncInvitesFromConn(s.ctx, cc, nid, 1)
	// v0.2.5：绑定网络后同步拉取 VLAN 全量快照（旧服务端/不支持时跳过；暂时性失败转后台退避重试）。
	s.beginVLANInitialSync(cc, nid)
	s.m.onNetworkOnline(nid, true, protocol.MemberID{})
	s.vlanAfterOnline(nid)
	// 以服务器快照为准对账本地登记的房主自有隧道：本地有而服务器没有的用 TUNNEL_CREATE 补齐。
	s.reconcileHostTunnels(cc, nid)
}

// classifyHostAuthError 把 HOST_AUTH 失败分类为终态/可重试错误。
func classifyHostAuthError(err error, cc *controlConn) *Error {
	var closedErr error
	if cc != nil {
		closedErr = cc.closedError()
	}
	return classifyHostAuthFailure(err, closedErr)
}

// classifyHostAuthFailure 是 classifyHostAuthError 的分类核心（err=请求错误；closedErr=连接关闭原因）。
//   - 优先使用失败响应帧（*protocol.APIError）：RATE_LIMITED/SERVER_BUSY 非终态（保留 retry_after_ms），
//     其余（含 UNAUTHORIZED）按 mapAPIError 默认终态；
//   - LN-R025-02（v0.2.6）：失败帧未送达时从 CONNECTION_CLOSE reason 的 `; code=<API错误码>` 兜底后缀
//     还原等价 API 错误码，走与收到失败帧完全相同的映射（UNAUTHORIZED 终态、RATE_LIMITED/SERVER_BUSY
//     非终态等）；有帧时始终以帧为准；
//   - 无兜底后缀（旧服务端/事件关闭/无失败帧的立即关闭）：沿用既有按 QUIC 关闭码回退，行为不变。
func classifyHostAuthFailure(err error, closedErr error) *Error {
	var apiErr *protocol.APIError
	if !errors.As(err, &apiErr) {
		apiErr = failCloseAPIErrorFrom(closedErr)
	}
	if apiErr != nil {
		ce := mapAPIError(apiErr)
		if ce.Code == protocol.CodeRateLimited || ce.Code == protocol.CodeServerBusy {
			ce.Terminal = false
			ce.RetryAfterMS = apiErr.RetryAfterMS
		}
		return ce
	}
	ce := asClientError(err, nil)
	if ce.Code == ErrCodeNetwork || ce.Code == ErrCodeTimeout || ce.Code == ErrCodeCanceled || ce.Code == ErrCodeConnectionLost {
		if code, _, _, ok := appErrorOf(closedErr); ok {
			switch code {
			case protocol.ConnErrAuthFailed:
				return newError(ErrCodeUnauthorized, apiErrorText(protocol.CodeUnauthorized)+"（建房密钥与服务端不匹配）", true)
			case protocol.ConnErrProtocolError:
				return newError(ErrCodeProtocolError, "服务端以协议错误关闭连接（可能协议版本不兼容）", true)
			case protocol.ConnErrServerBusy:
				return newError(ErrCodeServerConnectionBusy, "服务端连接数已满，稍后自动重试", false)
			case protocol.ConnErrRateLimited:
				return newError(protocol.CodeRateLimited, apiErrorText(protocol.CodeRateLimited), false)
			}
		}
		if ce.Code == ErrCodeCanceled {
			return &Error{Code: ErrCodeConnectionLost, Message: "连接已取消", Terminal: false, Err: err}
		}
	}
	return ce
}

// ErrCodeServerConnectionBusy 表示服务端全局连接数已满（可重试）。
const ErrCodeServerConnectionBusy = "SERVER_BUSY"

// reconcileHostTunnels 以服务端快照为准对账本地房主隧道登记：
// 本地有而服务器快照没有的条目尝试 TUNNEL_CREATE；无法恢复时放弃该本地登记并给出提示。
func (s *session) reconcileHostTunnels(cc *controlConn, nid protocol.NetworkID) {
	for round := 0; round < 8; round++ {
		if s.isStopped() || s.currentConn() != cc {
			return
		}
		missing := s.m.hostMissingLocalTunnels(nid)
		if len(missing) == 0 {
			return
		}
		progressed := false
		for _, tp := range missing {
			if s.isStopped() || s.currentConn() != cc {
				return
			}
			if err := tp.Validate(); err != nil {
				s.m.dropLocalTunnel(nid, tp.ServiceID, "本地登记的隧道参数非法，已放弃恢复："+tp.Name)
				progressed = true
				continue
			}
			ctx, cancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
			resp, err := cc.call(ctx, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{
				NetworkID:    nid,
				ServiceID:    tp.ServiceID,
				Name:         tp.Name,
				Protocol:     tp.Protocol,
				LocalPort:    tp.LocalPort,
				ExternalPort: tp.ExternalPort,
			})
			cancel()
			if err != nil {
				if s.isStopped() || s.ctx.Err() != nil {
					return
				}
				ce := asClientError(err, nil)
				if ce.Code == ErrCodeCanceled {
					return
				}
				if ce.Code == ErrCodeTimeout || ce.Code == ErrCodeNetwork || ce.Code == ErrCodeConnectionLost || ce.Code == protocol.CodeRateLimited || ce.Code == protocol.CodeInternal || ce.Code == protocol.CodeServerBusy {
					return // 传输/暂时性错误：下次重连再对账
				}
				s.m.dropLocalTunnel(nid, tp.ServiceID, "无法在服务端恢复本地登记的隧道「"+tp.Name+"」："+ce.Message)
				progressed = true
				continue
			}
			var data protocol.NetworkData
			if derr := resp.DecodeData(&data); derr != nil {
				ce := toClientError(derr)
				if ce.Code == protocol.CodeTunnelExists {
					s.refreshSnapshotFromConn(cc, nid)
					progressed = true
					continue
				}
				return
			}
			s.applySnapshot(nid, data.Network)
			progressed = true
			// 若服务器仍无该隧道且响应快照未包含（异常服务端），下一轮会再次尝试；最多 8 轮后放弃本次。
		}
		if !progressed {
			return
		}
	}
}

// refreshSnapshotFromConn 通过当前连接发送 NETWORK_GET 并应用快照（失败忽略，事件/下次重连会补齐）。
func (s *session) refreshSnapshotFromConn(cc *controlConn, nid protocol.NetworkID) {
	ctx, cancel := context.WithTimeout(s.ctx, s.m.opts.RequestTimeout)
	defer cancel()
	data, err := callData[protocol.NetworkData](cc, ctx, protocol.TypeNetworkGet, &protocol.NetworkGetRequest{NetworkID: nid})
	if err == nil {
		s.applySnapshot(nid, data.Network)
	}
}
