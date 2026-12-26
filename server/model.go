package server

import (
	"bytes"
	"sort"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// hostProfile 是持久网络的宿主（房主）公开资料；宿主在线状态由 network.host 是否非空表达。
type hostProfile struct {
	deviceName string
	nickname   string
	lastSeenAt int64
}

// memberRec 是网络内的成员记录（管理员/玩家/访客；不含房主）。由 Server.mu 保护。
// 成员记录含认证材料（设备公钥、设备指纹哈希），但快照 NetworkState 绝不暴露它们。
type memberRec struct {
	id          protocol.MemberID
	role        protocol.Role
	pub         protocol.PublicKey
	fingerprint protocol.DeviceFingerprintHash
	deviceName  string
	nickname    string
	joinedAt    int64
	lastSeenAt  int64
	conn        *conn // 在线会话；离线时为 nil（记录保留）
}

// network 是持久化网络的内存状态。由 Server.mu 保护。
// 网络归房主所有、不随房主断线关闭；仅显式 NETWORK_DELETE 删除。
type network struct {
	id          protocol.NetworkID
	name        string
	revision    uint64
	createdAt   int64
	updatedAt   int64
	hostProfile hostProfile
	host        *conn // 当前绑定的房主会话；nil 表示房主离线
	members     map[protocol.MemberID]*memberRec
	tunnels     map[protocol.ServiceID]*protocol.Tunnel
	invites     []config.PersistedInviteRecord // 始终按 (created_at, invite_id) 升序维护
	banned      map[protocol.DeviceFingerprintHash]config.PersistedBannedFingerprint
	deleted     bool

	streams map[*relayStream]struct{}
	routes  map[*route]struct{}

	// vlanRooms 是 v0.2.5 可选 VLAN 扩展的房间/租约运行时状态（键为 room_id；空/无数据时无持久化 vlan 字段）。
	vlanRooms map[protocol.VLANRoomID]*vlanRoomState

	dgramBucket *tokenBucket // 网络数据报速率
	bytesBucket *tokenBucket // 网络中继字节速率（TCP+UDP）
}

// relayTerm 描述终止中继资源时分别发给请求者侧与所有者侧的中继错误码。
type relayTerm struct {
	requesterCode protocol.RelayErrorCode
	ownerCode     protocol.RelayErrorCode
}

// ---- 排序辅助（快照/持久化的确定性顺序） ----

func compareIDs(a, b []byte) int { return bytes.Compare(a, b) }

func sortMembers(members []protocol.Member) {
	sort.Slice(members, func(i, j int) bool {
		if members[i].JoinedAt != members[j].JoinedAt {
			return members[i].JoinedAt < members[j].JoinedAt
		}
		return compareIDs(members[i].MemberID[:], members[j].MemberID[:]) < 0
	})
}

func sortTunnels(tunnels []protocol.Tunnel) {
	sort.Slice(tunnels, func(i, j int) bool {
		return compareIDs(tunnels[i].ServiceID[:], tunnels[j].ServiceID[:]) < 0
	})
}

func sortInvites(invites []config.PersistedInviteRecord) {
	sort.SliceStable(invites, func(i, j int) bool {
		if invites[i].CreatedAt != invites[j].CreatedAt {
			return invites[i].CreatedAt < invites[j].CreatedAt
		}
		return compareIDs(invites[i].InviteID[:], invites[j].InviteID[:]) < 0
	})
}

// shortID 返回标识的截断形式（前 8 个十六进制字符），仅用于日志。
func shortID(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func windowRetryMS(d time.Duration) int {
	ms := int((d + time.Millisecond - 1) / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	return ms
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// memberRoleLocked 返回成员的当前角色（不存在返回 false）。
func (s *Server) memberRoleLocked(n *network, mid protocol.MemberID) (protocol.Role, bool) {
	rec := n.members[mid]
	if rec == nil {
		return 0, false
	}
	return rec.role, true
}

// ownerOnlineLocked 返回隧道所有者的在线状态：房主所有 → 存在房主绑定；成员所有 → 成员有在线会话。
func (s *Server) ownerOnlineLocked(n *network, t *protocol.Tunnel) bool {
	if t.OwnerType == protocol.OwnerTypeHost {
		return n.host != nil
	}
	rec := n.members[t.OwnerID]
	return rec != nil && rec.conn != nil
}

// ownerConnLocked 返回隧道所有者的当前绑定连接；所有者离线返回 nil。
func (s *Server) ownerConnLocked(n *network, t *protocol.Tunnel) *conn {
	if t.OwnerType == protocol.OwnerTypeHost {
		return n.host
	}
	rec := n.members[t.OwnerID]
	if rec == nil {
		return nil
	}
	return rec.conn
}

// ownsTunnelLocked 报告连接 c 是否是该网络内隧道 t 的所有者。
// 调用方须已确认 c 已绑定网络 n。
func (c *conn) ownsTunnelLocked(n *network, t *protocol.Tunnel) bool {
	if t.OwnerType == protocol.OwnerTypeHost {
		return c.kind == sessHost && c.hostNets[n.id] == n
	}
	return c.kind == sessMember && c.memberNet == n && c.memberID == t.OwnerID
}

// resolveNetworkLocked 校验“带 network_id 的请求”的会话绑定：
//   - 未认证 → NOT_AUTHENTICATED；
//   - network_id 为零 → BAD_REQUEST；
//   - 房主会话：须已在本连接 CREATE/OPEN 该网络，否则 NETWORK_NOT_FOUND；
//   - 成员会话：network_id 必须等于会话绑定网络，否则 FORBIDDEN。
func (s *Server) resolveNetworkLocked(c *conn, networkID protocol.NetworkID) (*network, string) {
	if !c.authenticated || c.kind == sessNone {
		return nil, protocol.CodeNotAuthenticated
	}
	if networkID.IsZero() {
		return nil, protocol.CodeBadRequest
	}
	switch c.kind {
	case sessHost:
		n := c.hostNets[networkID]
		if n == nil || n.deleted || n.host != c {
			return nil, protocol.CodeNetworkNotFound
		}
		return n, ""
	case sessMember:
		n := c.memberNet
		if n == nil || n.deleted {
			return nil, protocol.CodeNetworkNotFound
		}
		if networkID != n.id {
			return nil, protocol.CodeForbidden
		}
		rec := n.members[c.memberID]
		if rec == nil || rec.conn != c {
			return nil, protocol.CodeNotAuthenticated
		}
		return n, ""
	}
	return nil, protocol.CodeNotAuthenticated
}

// sessionActorLocked 返回连接在给定网络中的当前操作者角色与成员 ID（房主：RoleHost/零值）。
func (s *Server) sessionActorLocked(c *conn, n *network) (protocol.Role, protocol.MemberID, bool) {
	switch c.kind {
	case sessHost:
		if c.hostNets[n.id] != n {
			return 0, protocol.MemberID{}, false
		}
		return protocol.RoleHost, protocol.MemberID{}, true
	case sessMember:
		if c.memberNet != n {
			return 0, protocol.MemberID{}, false
		}
		rec := n.members[c.memberID]
		if rec == nil || rec.conn != c {
			return 0, protocol.MemberID{}, false
		}
		return rec.role, c.memberID, true
	}
	return 0, protocol.MemberID{}, false
}

// boundConnsLocked 返回网络当前已绑定的全部在线会话（房主 + 在线成员）。
func (s *Server) boundConnsLocked(n *network) []*conn {
	out := make([]*conn, 0, 1+len(n.members))
	if n.host != nil {
		out = append(out, n.host)
	}
	for _, m := range n.members {
		if m.conn != nil {
			out = append(out, m.conn)
		}
	}
	return out
}

// ---- 网络创建/快照/广播 ----

func (s *Server) initNetworkBucketsLocked(n *network) {
	dg := float64(s.rates.DatagramsPerSecondPerNetwork)
	n.dgramBucket = newTokenBucket(dg, dg)
	n.bytesBucket = newTokenBucket(float64(s.rates.RelayBytesPerSecondPerNetwork), float64(s.rates.RelayBytesPerSecondPerNetwork))
}

// touchNetworkLocked 记录一次可见状态变化：revision 严格递增并刷新 updated_at。
func touchNetworkLocked(n *network, now int64) {
	n.revision++
	n.updatedAt = now
}

// networkStateLocked 构造网络共享快照：
//   - 成员按 (joined_at, member_id) 升序，隧道按 service_id 文本升序，空列表为 []；
//   - tunnel.online 按 Routable(ownerOnline) 公式实时计算；
//   - 绝不包含设备公钥、设备指纹哈希、邀请密钥/哈希、签名或种子。
func (s *Server) networkStateLocked(n *network) protocol.NetworkState {
	st := protocol.NetworkState{
		NetworkID: n.id,
		Name:      n.name,
		Revision:  n.revision,
		Host: protocol.HostState{
			DeviceName: n.hostProfile.deviceName,
			Nickname:   n.hostProfile.nickname,
			Online:     n.host != nil,
			LastSeenAt: n.hostProfile.lastSeenAt,
		},
		Members:   make([]protocol.Member, 0, len(n.members)),
		Tunnels:   make([]protocol.Tunnel, 0, len(n.tunnels)),
		CreatedAt: n.createdAt,
		UpdatedAt: n.updatedAt,
	}
	for _, m := range n.members {
		st.Members = append(st.Members, protocol.Member{
			MemberID:   m.id,
			Role:       m.role,
			DeviceName: m.deviceName,
			Nickname:   m.nickname,
			Online:     m.conn != nil,
			JoinedAt:   m.joinedAt,
			LastSeenAt: m.lastSeenAt,
		})
	}
	sortMembers(st.Members)
	for _, t := range n.tunnels {
		cp := *t
		if cp.Lock != nil {
			lockCopy := *cp.Lock
			cp.Lock = &lockCopy
		}
		cp.Online = cp.Routable(s.ownerOnlineLocked(n, t))
		st.Tunnels = append(st.Tunnels, cp)
	}
	sortTunnels(st.Tunnels)
	return st
}

// broadcastNetworkStateLocked 向网络内所有已绑定在线会话（房主与全部在线成员，含触发者）
// 广播 EVENT_NETWORK_STATE。编码失败（超过通告上限）时记录日志且不发送畸形帧。
func (s *Server) broadcastNetworkStateLocked(n *network) {
	if n.deleted {
		return
	}
	frame, err := s.encodeEventFor(protocol.TypeEventNetworkState, protocol.NetworkStateEvent{Network: s.networkStateLocked(n)})
	if err != nil {
		s.logger.Error("encode network state event failed", "network", shortID(n.id.String()), "error", err)
		return
	}
	for _, c := range s.boundConnsLocked(n) {
		c.enqueue(frame)
	}
}

// broadcastHostPresenceLocked 在 host.online 实际翻转时广播 EVENT_HOST_PRESENCE。
func (s *Server) broadcastHostPresenceLocked(n *network, hostOnline bool) {
	frame, err := s.encodeEventFor(protocol.TypeEventHostPresence, protocol.HostPresenceEvent{
		NetworkID:  n.id,
		HostOnline: hostOnline,
		Revision:   n.revision,
	})
	if err != nil {
		s.logger.Error("encode host presence event failed", "network", shortID(n.id.String()), "error", err)
		return
	}
	for _, c := range s.boundConnsLocked(n) {
		c.enqueue(frame)
	}
}

// networkErrorText 返回网络类请求校验错误的简短说明（不包含任何敏感信息）。
func networkErrorText(code string) string {
	switch code {
	case protocol.CodeNotAuthenticated:
		return "not authenticated"
	case protocol.CodeForbidden:
		return "forbidden"
	case protocol.CodeBadRequest:
		return "invalid request"
	case protocol.CodeNetworkNotFound:
		return "network not found"
	default:
		return "request failed"
	}
}
