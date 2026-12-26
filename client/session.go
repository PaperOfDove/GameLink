package client

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

type sessionKind int

const (
	sessionHost sessionKind = iota
	sessionMember
)

// attachedNet 是会话当前已绑定/占位的网络快照与角色（受 session.mu 保护）。
type attachedNet struct {
	nid         protocol.NetworkID
	loopback    netip.Addr
	role        protocol.Role
	hasSnapshot bool
	snapshot    protocol.NetworkState
}

// session 表示一条逻辑会话（房主按服务器地址一条，可绑定多网络；成员每个网络一条）。
// run 循环在 host.go / member.go；本文件承载连接后的公共状态、事件应用与中继同步。
type session struct {
	m    *Manager
	kind sessionKind
	addr string             // 房主：服务器规范化地址
	nid  protocol.NetworkID // 成员：网络 ID
	// memberID 仅成员会话：本次会话使用的成员身份（加入/恢复时确定，重连期间不变）。
	memberID protocol.MemberID

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	// stopOnce/stopped：用户停止或 Close（不再重连）。
	stopOnce sync.Once
	stopped  atomic.Bool

	// applyMu 串行化快照应用（读循环事件与响应处理协程可能并发调用 applySnapshot）：
	// 保证“按 revision 比较 → 更新附加状态 → Manager 持久化/广播 → 同步中继”整体按顺序完成，
	// 避免较旧 revision 在较新 revision 之后写入运行态。
	applyMu sync.Mutex

	mu      sync.Mutex
	nets    map[protocol.NetworkID]*attachedNet
	cc      *controlConn
	relay   *relayConn
	limits  protocol.Limits
	stateCh chan struct{} // 连接建立/断开/停止时关闭并替换，供 waitConnected 等待
	// 事件派生的标记（均仅对当前连接有效，重连时在 resetConnFlags 清除）
	kickedSeen   bool
	deletedSeen  bool
	replacedSeen bool
	// initial 是 ImportInvite 加入成功后直接交给成员会话的首条连接（消费一次）。
	initial *memberEstablished
	// wakeCh 用于通知运行中的房主会话：期望网络集合发生变化（新建网络），需立即 OPEN/CREATE。
	wakeCh chan struct{}
	// inviteSeq/inviteSyncMu：按网络记录当前连接已分发的 EVENT_INVITE_STATE 代次，并串行化
	// “检查代次 → 应用邀请全量”（事件与初始/刷新 INVITE_LIST 响应），保证较旧的响应不会覆盖较新的事件。
	inviteSyncMu sync.Mutex
	inviteSeq    map[protocol.NetworkID]uint64
	// inviteWakeCh 用于通知运行中的成员会话：快照显示本人角色已变化，需要主动重新拉取可见邀请列表
	// （服务端只在自身 active 邀请失效时广播邀请事件；晋升且尚无自己邀请时不会推送，需客户端补齐）。
	inviteWakeCh chan struct{}
	// connEpoch 在每次 setConnected 时递增（受 s.mu 保护），用于给 VLAN 数据面活动代次绑定具体连接：
	// 重连后即使租约身份不变也分配新代次，使旧连接/旧代次排队的覆盖层包不会写入新会话。
	connEpoch uint64
}

func newSession(m *Manager, kind sessionKind, addr string, nid protocol.NetworkID, memberID protocol.MemberID) *session {
	ctx, cancel := context.WithCancel(context.Background())
	return &session{
		m:            m,
		kind:         kind,
		addr:         addr,
		nid:          nid,
		memberID:     memberID,
		ctx:          ctx,
		cancel:       cancel,
		done:         make(chan struct{}),
		nets:         make(map[protocol.NetworkID]*attachedNet),
		stateCh:      make(chan struct{}),
		wakeCh:       make(chan struct{}, 1),
		inviteSeq:    make(map[protocol.NetworkID]uint64),
		inviteWakeCh: make(chan struct{}, 1),
	}
}

func (s *session) isHost() bool { return s.kind == sessionHost }

// stop 请求会话停止：取消 run 循环、关闭当前 QUIC 连接（带 NO_ERROR），不等待 done。
// 可重复调用；等待退出用 waitDone。
func (s *session) stop() {
	s.stopOnce.Do(func() {
		s.stopped.Store(true)
		s.cancel()
		s.mu.Lock()
		cc := s.cc
		relay := s.relay
		s.mu.Unlock()
		if cc != nil {
			cc.closeQuietly("client stopped")
		}
		if relay != nil {
			relay.close()
		}
		s.signalState()
	})
}

func (s *session) isStopped() bool { return s.stopped.Load() }

func (s *session) waitDone() { <-s.done }

// signalState 唤醒 waitConnected 的等待者（调用方不得持有 s.mu 时调用亦可：内部自行加锁）。
func (s *session) signalState() {
	s.mu.Lock()
	close(s.stateCh)
	s.stateCh = make(chan struct{})
	s.mu.Unlock()
}

// signalStateLocked 版本（调用方持有 s.mu）。
func (s *session) signalStateLocked() {
	close(s.stateCh)
	s.stateCh = make(chan struct{})
}

// setConnected 登记新建立的已认证连接及其 relay（并唤醒等待者）。
func (s *session) setConnected(cc *controlConn, relay *relayConn, limits protocol.Limits) {
	s.mu.Lock()
	s.connEpoch++
	s.cc = cc
	s.relay = relay
	s.limits = limits
	s.kickedSeen = false
	s.deletedSeen = false
	s.replacedSeen = false
	s.signalStateLocked()
	s.mu.Unlock()
}

// takeConn 返回当前连接（若仍为 cc）与 relay；用于清理时确认只清理自己的连接。
func (s *session) takeConn(cc *controlConn) (*relayConn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cc != cc {
		return nil, false
	}
	relay := s.relay
	s.cc = nil
	s.relay = nil
	return relay, true
}

// dropAttached 清空本连接的已附加网络（重连前重新占位）。
func (s *session) dropAttached() {
	s.mu.Lock()
	s.nets = make(map[protocol.NetworkID]*attachedNet)
	s.mu.Unlock()
}

// attachPlaceholder 在发送 OPEN/RESUME 前占位：保证响应与紧随其后的广播事件按 revision 幂等应用。
func (s *session) attachPlaceholder(nid protocol.NetworkID, loopback netip.Addr, role protocol.Role) {
	if !loopback.IsValid() {
		return
	}
	s.mu.Lock()
	if an := s.nets[nid]; an != nil {
		an.loopback = loopback
		an.role = role
		s.mu.Unlock()
		return
	}
	s.nets[nid] = &attachedNet{nid: nid, loopback: loopback, role: role}
	s.mu.Unlock()
}

// detachNet 取消某网络的附加状态并释放其在 relay 上的映射。
func (s *session) detachNet(nid protocol.NetworkID) {
	s.mu.Lock()
	delete(s.nets, nid)
	relay := s.relay
	s.mu.Unlock()
	if relay != nil {
		relay.dropNetwork(nid)
	}
}

// attachedIDs 返回当前占位的网络 ID 列表。
func (s *session) attachedIDs() []protocol.NetworkID {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]protocol.NetworkID, 0, len(s.nets))
	for nid := range s.nets {
		out = append(out, nid)
	}
	return out
}

// setAuthRole 用认证响应中的当前角色更新占位网络的角色（成员会话）。
func (s *session) setAuthRole(nid protocol.NetworkID, role protocol.Role) {
	if !role.IsMember() {
		return
	}
	s.mu.Lock()
	if an := s.nets[nid]; an != nil {
		an.role = role
	}
	s.mu.Unlock()
}

// applySnapshot 按 revision 幂等应用网络快照：更新附加状态 → 通知 Manager 持久化/广播 → 同步中继映射。
func (s *session) applySnapshot(nid protocol.NetworkID, snap protocol.NetworkState) bool {
	if snap.NetworkID != nid {
		return false
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	s.mu.Lock()
	an := s.nets[nid]
	if an == nil {
		s.mu.Unlock()
		return false
	}
	if an.hasSnapshot && snap.Revision <= an.snapshot.Revision {
		s.mu.Unlock()
		return false
	}
	newRole := an.role
	if !s.isHost() && !s.memberID.IsZero() {
		for _, mem := range snap.Members {
			if mem.MemberID == s.memberID {
				newRole = mem.Role
				break
			}
		}
	}
	prevRole := an.role
	an.role = newRole
	an.snapshot = cloneStatusSnapshot(snap)
	an.hasSnapshot = true
	relay := s.relay
	s.mu.Unlock()

	roleChanged := prevRole != newRole && newRole.IsMember()
	view := s.m.onSnapshotApplied(nid, s.isHost(), s.memberID, newRole, roleChanged, snap)
	if roleChanged && !s.isHost() {
		// 角色实际变化：通知成员会话运行循环重新同步可见邀请列表（非阻塞合并；不阻塞读循环回调）。
		select {
		case s.inviteWakeCh <- struct{}{}:
		default:
		}
	}
	if relay != nil && view.Loopback.IsValid() {
		relay.syncNetwork(view)
	}
	// VLAN：角色变化（如降为访客）会立即撤销活动租约/发送能力；重连后的租约恢复由 VLAN 同步路径设置。
	s.refreshVLANRelay(nid)
	if roleChanged {
		s.m.emitVLAN(nid)
	}
	return true
}

// syncRelay 使用 Manager 当前权威视图同步某网络的 relay 映射（连接建立后调用）。
func (s *session) syncRelay(nid protocol.NetworkID) {
	s.mu.Lock()
	relay := s.relay
	an := s.nets[nid]
	var view relayView
	if an != nil && an.hasSnapshot {
		view = s.m.relayViewFor(nid, an.role)
	}
	s.mu.Unlock()
	if relay != nil && view.Loopback.IsValid() {
		relay.syncNetwork(view)
	}
}

// inviteSyncAttempts 是初始邀请同步/显式刷新对“暂时性失败”与“同连接事件抢先”的最大尝试次数。
const inviteSyncAttempts = 3

// inviteSyncRetryDelay 返回第 attempt 次（从 0 起）重试前的短暂等待（受 ctx 取消约束）。
func inviteSyncRetryDelay(attempt int) time.Duration {
	d := 50 * time.Millisecond
	for i := 0; i < attempt && d < 400*time.Millisecond; i++ {
		d *= 2
	}
	return d
}

// inviteSyncRetryable 报告邀请同步错误是否值得在同一条仍存活的连接上重试：
// 取消、鉴权/参数类 API 错误不重试；超时、限流、内部错误、繁忙与传输层错误可重试。
// （调用方还会检查连接是否已关闭/被替换/会话是否停止，那些情况一律不重试。）
func inviteSyncRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
			return true
		default:
			return false
		}
	}
	var ce *Error
	if errors.As(err, &ce) {
		switch ce.Code {
		case ErrCodeTimeout, ErrCodeNetwork, ErrCodeConnectionLost, protocol.CodeRateLimited, protocol.CodeInternal, protocol.CodeServerBusy:
			return true
		default:
			return false
		}
	}
	return true
}

// syncInvitesFromConn 在指定连接上拉取某网络的“当前角色可见邀请记录全量”并应用到 Manager 缓存。
//
//   - 事件代次保护：请求发出前记录该网络已分发的 EVENT_INVITE_STATE 次数；成功响应到达后在同一把
//     inviteSyncMu 内比较代次——若期间读循环已分发同网络的更新事件（见 handlers 的 onInviteState），
//     则丢弃本次可能较旧的响应并重试，避免旧响应覆盖新事件；重试耗尽仍被事件抢先时保留已应用的事件全量
//     （事件全量替换且后续变化会继续推送）并视为成功。
//   - 暂时性失败（单次请求超时、限流/内部错误/繁忙、传输错误且连接仍存活）重试最多 attempts 次；
//     连接关闭/被替换、会话停止/ctx 取消、鉴权/参数类 API 错误立即返回错误。
//   - 不持有任何锁等待网络响应（仅在“比较代次 → 应用全量”瞬间持有 inviteSyncMu），因此不会阻塞
//     读循环分发事件，也不存在与读循环互等响应的死锁。
//
// ctx 为 nil 时使用会话 ctx；每次请求另加 RequestTimeout 上限。返回 nil 表示缓存已应用至少与请求时点
// 一致（或由更新的同网络事件覆盖）的可见邀请全量。
func (s *session) syncInvitesFromConn(ctx context.Context, cc *controlConn, nid protocol.NetworkID, attempts int) error {
	if attempts < 1 {
		attempts = 1
	}
	if ctx == nil {
		ctx = s.ctx
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if s.isStopped() {
			if lastErr != nil {
				return lastErr
			}
			return context.Canceled
		}
		if ctx.Err() != nil {
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		}
		if cc == nil || s.currentConn() != cc || cc.isClosed() {
			if lastErr != nil {
				return lastErr
			}
			return newError(ErrCodeConnectionLost, "同步邀请列表时连接已关闭", false)
		}
		s.inviteSyncMu.Lock()
		seq := s.inviteSeq[nid]
		s.inviteSyncMu.Unlock()

		cctx, cancel := context.WithTimeout(ctx, s.m.opts.RequestTimeout)
		inv, err := callData[protocol.InviteListData](cc, cctx, protocol.TypeInviteList, &protocol.InviteListRequest{NetworkID: nid})
		cancel()
		if err != nil {
			lastErr = err
			if s.isStopped() || ctx.Err() != nil || cc.isClosed() || s.currentConn() != cc || !inviteSyncRetryable(err) {
				return err
			}
			if attempt+1 < attempts {
				if !sleepCtx(ctx, inviteSyncRetryDelay(attempt)) {
					return err
				}
				continue
			}
			return err
		}
		// 仅测试钩子（生产为 nil）：在成功响应之后、应用之前调用，用于确定性门闩/延迟/错误注入。
		if h := s.m.opts.testHooks; h != nil && h.beforeInviteListResponse != nil {
			if herr := h.beforeInviteListResponse(ctx, nid); herr != nil {
				lastErr = herr
				if s.isStopped() || ctx.Err() != nil || cc.isClosed() || s.currentConn() != cc || !inviteSyncRetryable(herr) {
					return herr
				}
				if attempt+1 < attempts {
					if !sleepCtx(ctx, inviteSyncRetryDelay(attempt)) {
						return herr
					}
					continue
				}
				return herr
			}
		}

		s.inviteSyncMu.Lock()
		if s.inviteSeq[nid] != seq {
			s.inviteSyncMu.Unlock()
			if attempt+1 < attempts {
				continue
			}
			return nil // 事件已应用同网络更新（或至少全量）的可见列表；后续变化仍由事件推送。
		}
		if s.isStopped() || ctx.Err() != nil || cc.isClosed() || s.currentConn() != cc {
			s.inviteSyncMu.Unlock()
			return newError(ErrCodeConnectionLost, "同步邀请列表时连接已关闭", false)
		}
		s.m.onInviteState(nid, inv.Invites)
		s.inviteSyncMu.Unlock()
		return nil
	}
	return lastErr
}

// handlers 返回控制连接事件回调（会话整个生命周期使用同一组回调，按连接来源过滤旧连接）。
func (s *session) handlers() controlHandlers {
	return controlHandlers{
		onNetworkState: func(from *controlConn, ev protocol.NetworkStateEvent) {
			if !s.isCurrentConn(from) {
				return
			}
			s.applySnapshot(ev.Network.NetworkID, ev.Network)
		},
		onInviteState: func(from *controlConn, ev protocol.InviteStateEvent) {
			if !s.isCurrentConn(from) {
				return
			}
			if !s.isAttached(ev.NetworkID) {
				return
			}
			// 在同一把锁内递增事件代次并应用全量：与 syncInvitesFromConn 的“检查代次 → 应用响应”
			// 互斥，保证同一连接上的事件按到达顺序生效且不会被更旧的 INVITE_LIST 响应覆盖。
			s.inviteSyncMu.Lock()
			s.inviteSeq[ev.NetworkID]++
			s.m.onInviteState(ev.NetworkID, ev.Invites)
			s.inviteSyncMu.Unlock()
		},
		onKicked: func(from *controlConn, ev protocol.KickedEvent) {
			if !s.isCurrentConn(from) || s.isHost() {
				return
			}
			if ev.NetworkID != s.nid {
				return
			}
			s.mu.Lock()
			s.kickedSeen = true
			s.mu.Unlock()
			s.m.handleMemberKicked(s.nid, s)
		},
		onNetworkDeleted: func(from *controlConn, ev protocol.NetworkDeletedEvent) {
			if !s.isCurrentConn(from) || s.isHost() {
				return
			}
			if ev.NetworkID != s.nid {
				return
			}
			s.mu.Lock()
			s.deletedSeen = true
			s.mu.Unlock()
			s.m.handleMemberNetworkDeleted(s.nid, s)
		},
		onGoingAway: func(from *controlConn, ev protocol.GoingAwayEvent) {
			if !s.isCurrentConn(from) {
				return
			}
			if ev.Reason == "replaced" {
				s.mu.Lock()
				s.replacedSeen = true
				s.mu.Unlock()
			}
		},
		onHostPresence: func(from *controlConn, ev protocol.HostPresenceEvent) {
			if !s.isCurrentConn(from) || s.isHost() {
				return
			}
			if ev.NetworkID != s.nid {
				return
			}
			s.m.emitHostPresence(ev)
		},
		onVLANState: func(from *controlConn, ev protocol.VLANStateEvent) {
			if !s.isCurrentConn(from) {
				return
			}
			s.handleVLANStateEvent(from, ev)
		},
		onVLANResponse: func(from *controlConn, reqType protocol.MessageType, resp *protocol.Response) {
			if !s.isCurrentConn(from) {
				return
			}
			s.handleVLANResponse(from, reqType, resp)
		},
	}
}

func (s *session) isCurrentConn(cc *controlConn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cc == cc
}

func (s *session) isAttached(nid protocol.NetworkID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nets[nid] != nil
}

func (s *session) currentConn() *controlConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cc
}

// waitConnected 等待会话完成认证（首次或重连后）或 ctx 取消/会话停止。
func (s *session) waitConnected(ctx context.Context) error {
	for {
		if s.isStopped() {
			return newError(ErrCodeClosed, "会话已停止", true)
		}
		s.mu.Lock()
		ok := s.cc != nil && s.relay != nil
		ch := s.stateCh
		s.mu.Unlock()
		if ok {
			return nil
		}
		select {
		case <-ch:
		case <-s.done:
			// 会话循环已退出（例如认证终态）：再检查一次连接状态后返回错误。
			s.mu.Lock()
			ok := s.cc != nil && s.relay != nil
			s.mu.Unlock()
			if ok {
				return nil
			}
			return newError(ErrCodeConnectionLost, "会话已结束", false)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ---- Manager 回调所需的内部辅助（在 manager.go 中定义） ----

// parseLoopback 解析配置中的回环映射地址（必须为 127.77.0.0/16 内 IPv4）。
func parseLoopback(s string) netip.Addr {
	ip, err := netip.ParseAddr(s)
	if err != nil || !ip.Is4() || !protocol.IsMappingIP(ip) {
		return netip.Addr{}
	}
	return ip
}

// loopbackRole 从 Manager 配置读取成员网络的当前已知角色（用于占位）。
func (m *Manager) placeholderRole(p config.NetworkProfile) protocol.Role {
	if p.Role == config.RoleHost {
		return protocol.RoleHost
	}
	return p.MemberRole
}
