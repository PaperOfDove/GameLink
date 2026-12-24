package client

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"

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
}

func newSession(m *Manager, kind sessionKind, addr string, nid protocol.NetworkID, memberID protocol.MemberID) *session {
	ctx, cancel := context.WithCancel(context.Background())
	return &session{
		m:        m,
		kind:     kind,
		addr:     addr,
		nid:      nid,
		memberID: memberID,
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
		nets:     make(map[protocol.NetworkID]*attachedNet),
		stateCh:  make(chan struct{}),
		wakeCh:   make(chan struct{}, 1),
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
	if relay != nil && view.Loopback.IsValid() {
		relay.syncNetwork(view)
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
			s.m.onInviteState(ev.NetworkID, ev.Invites)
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
