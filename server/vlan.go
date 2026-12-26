package server

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是服务端 VLAN（虚拟局域网，v0.2.5 可选扩展能力）的内存模型与公共辅助：
//   - 房间（每网络 ≤ max_rooms_per_network）与租约（每房间 ≤ max_leases_per_room，含离线保留）；
//   - 参与者身份键：host → "host:<全零 member id>"，member → "member:<member id>"；
//     同一参与者在全部网络的全部房间中至多持有一个租约（全局单房间）；
//   - 快照 VLANState 仅含房间与租约（rooms/leases 始终为非 nil 数组，按契约排序），不含在线状态；
//   - 持久化投影进入 config.PersistedNetwork.VLAN（空则省略整个 vlan 字段）。
//
// 全部字段由 Server.mu 保护；数据面与持久化的具体处理见 vlan_control.go / vlan_datapath.go / state.go。

// vlanOutQueueSize 是每连接 VLAN 出站批次队列容量（一个批次 = 一个完整 IPv4 包对某目标的全部重分片）。
// 队列满时仅丢弃该目标的本次包（QUIC DATAGRAM 不可靠），不阻塞发送者、其他目标或控制流。
const vlanOutQueueSize = 64

// vlanRoomState 是单个 VLAN 房间的运行时状态（Server.mu 保护）。
// leases 以规范 IPv4 字符串为键，owners 以参与者键为键，二者指向同一 *protocol.VLANLease。
type vlanRoomState struct {
	room       protocol.VLANRoom
	plan       protocol.VLANRoomPlan
	leases     map[string]*protocol.VLANLease // ip → lease
	owners     map[string]*protocol.VLANLease // participant key → lease
	pktBucket  *tokenBucket                   // 房间 VLAN 入向包速率
	byteBucket *tokenBucket                   // 房间 VLAN 入向字节速率（按完整 IPv4 包字节）
}

// vlanLeaseRemoval 记录一次被清理的租约及其所在房间，用于持久化失败时回滚。
type vlanLeaseRemoval struct {
	rs    *vlanRoomState
	lease *protocol.VLANLease
}

// vlanOwnerKey 返回参与者身份键（与 protocol.VLANState.Validate 的单房间键语义一致）。
func vlanOwnerKey(ownerType string, ownerID protocol.MemberID) string {
	return ownerType + ":" + ownerID.String()
}

func vlanLeaseOwnerKey(l *protocol.VLANLease) string {
	return vlanOwnerKey(l.OwnerType, l.OwnerID)
}

// newVLANRoomStateLocked 创建带速率桶的空房间运行时状态。
func (s *Server) newVLANRoomStateLocked(room protocol.VLANRoom, plan protocol.VLANRoomPlan) *vlanRoomState {
	pktRate := float64(s.vlan.PacketsPerSecondPerRoom)
	byteRate := float64(s.vlan.BytesPerSecondPerRoom)
	return &vlanRoomState{
		room:       room,
		plan:       plan,
		leases:     make(map[string]*protocol.VLANLease),
		owners:     make(map[string]*protocol.VLANLease),
		pktBucket:  newTokenBucket(pktRate, pktRate),
		byteBucket: newTokenBucket(byteRate, byteRate),
	}
}

// initVLANRoomBucketsLocked 为从状态文件恢复的房间补齐速率桶（易失，不持久化）。
func (s *Server) initVLANRoomBucketsLocked(rs *vlanRoomState) {
	pktRate := float64(s.vlan.PacketsPerSecondPerRoom)
	byteRate := float64(s.vlan.BytesPerSecondPerRoom)
	if rs.pktBucket == nil {
		rs.pktBucket = newTokenBucket(pktRate, pktRate)
	}
	if rs.byteBucket == nil {
		rs.byteBucket = newTokenBucket(byteRate, byteRate)
	}
}

// insertLeaseLocked 把租约同时登记到房间 IP 表与参与者表。
func (rs *vlanRoomState) insertLeaseLocked(l *protocol.VLANLease) {
	rs.leases[l.IP] = l
	rs.owners[vlanLeaseOwnerKey(l)] = l
}

// removeLeaseLocked 从房间两张索引中移除租约（仅移除指向同一对象的条目，幂等）。
func (rs *vlanRoomState) removeLeaseLocked(l *protocol.VLANLease) {
	if l == nil {
		return
	}
	if cur := rs.leases[l.IP]; cur == l {
		delete(rs.leases, l.IP)
	}
	if cur := rs.owners[vlanLeaseOwnerKey(l)]; cur == l {
		delete(rs.owners, vlanLeaseOwnerKey(l))
	}
}

// lowestFreeAutoIPLocked 在房间自动池 [pool_start, pool_end] 中按数值升序找最小的未被占用的 IPv4
// （排除本房间全部现存租约，含离线保留；exclude 指向当前租约自身时视为可复用）。
// 房间租约数 ≤ max_leases_per_room（≤64），因此循环最多经过（已占用数 + 1）个地址即返回。
func (rs *vlanRoomState) lowestFreeAutoIPLocked(exclude *protocol.VLANLease) (netip.Addr, bool) {
	for ip := rs.plan.PoolStart; ; ip = ip.Next() {
		if cur := rs.leases[ip.String()]; cur == nil || cur == exclude {
			return ip, true
		}
		if ip == rs.plan.PoolEnd {
			return netip.Addr{}, false
		}
	}
}

// vlanStateLocked 构造当前网络的 VLAN 全量快照：rooms 按 (created_at, room_id)、leases 按
// (room_id, IPv4 数值) 排序；空数组为 []（非 nil）。不包含任何在线/载荷/密钥信息。
func (s *Server) vlanStateLocked(n *network) protocol.VLANState {
	st := protocol.VLANState{
		NetworkID: n.id,
		Rooms:     make([]protocol.VLANRoom, 0, len(n.vlanRooms)),
		Leases:    make([]protocol.VLANLease, 0),
	}
	for _, rs := range n.vlanRooms {
		if rs == nil {
			continue
		}
		st.Rooms = append(st.Rooms, rs.room)
		for _, l := range rs.leases {
			if l != nil {
				st.Leases = append(st.Leases, *l)
			}
		}
	}
	protocol.SortVLANRooms(st.Rooms)
	protocol.SortVLANLeases(st.Leases)
	return st
}

// broadcastVLANStateLocked 向该网络已绑定、在线、且在 HELLO 中通告了 "vlan" 能力的全部会话
// （含触发者）广播 EVENT_VLAN_STATE（全量快照）。旧客户端不发能力 → 不会收到该事件。
// 调用方持有 Server.mu，保证响应/事件在控制流上的入队顺序与状态变更顺序一致。
func (s *Server) broadcastVLANStateLocked(n *network, state protocol.VLANState) {
	if n == nil || n.deleted {
		return
	}
	frame, err := s.encodeEventFor(protocol.TypeEventVLANState, protocol.VLANStateEvent(state))
	if err != nil {
		s.logger.Error("encode vlan state event failed", "network", shortID(n.id.String()), "error", err)
		return
	}
	for _, c := range s.boundConnsLocked(n) {
		if !c.vlanAnnounced || c.isClosing() {
			continue
		}
		c.enqueue(frame)
	}
}

// findVLANLeaseByOwnerLocked 在全部未删除网络的房间中查找参与者的租约（全局单房间判定）。
func (s *Server) findVLANLeaseByOwnerLocked(ownerType string, ownerID protocol.MemberID) (*network, *vlanRoomState, *protocol.VLANLease) {
	key := vlanOwnerKey(ownerType, ownerID)
	for _, n := range s.networks {
		if n == nil || n.deleted {
			continue
		}
		for _, rs := range n.vlanRooms {
			if rs == nil {
				continue
			}
			if l := rs.owners[key]; l != nil {
				return n, rs, l
			}
		}
	}
	return nil, nil, nil
}

// vlanOwnerConnLocked 返回参与者在该网络当前已绑定的在线会话（离线/已解绑返回 nil）。
func vlanOwnerConnLocked(n *network, ownerType string, ownerID protocol.MemberID) *conn {
	switch ownerType {
	case protocol.OwnerTypeHost:
		if n.host != nil && n.host.kind == sessHost && n.host.hostNets[n.id] == n && !n.host.detached {
			return n.host
		}
	case protocol.OwnerTypeMember:
		rec := n.members[ownerID]
		if rec != nil && rec.conn != nil && rec.conn.kind == sessMember && rec.conn.memberNet == n && rec.conn.memberID == ownerID && !rec.conn.detached {
			return rec.conn
		}
	}
	return nil
}

// resetConnVLANReassemblyLocked 丢弃连接的全部未完成 VLAN 重组条目（租约释放/变更/房间校正/踢出时）。
func resetConnVLANReassemblyLocked(c *conn) {
	if c == nil {
		return
	}
	c.vlanReasm = protocol.NewVLANReassembler(protocol.VLANReassemblerOptions{})
}

// resetVLANReassemblyForOwnerLocked 丢弃指定在线参与者的未完成重组条目。
func (s *Server) resetVLANReassemblyForOwnerLocked(n *network, ownerType string, ownerID protocol.MemberID) {
	if c := vlanOwnerConnLocked(n, ownerType, ownerID); c != nil {
		resetConnVLANReassemblyLocked(c)
	}
}

// removeMemberVLANLeasesLocked 删除成员在本网络全部房间的租约并返回被移除项（用于持久化失败回滚/清理）。
func (s *Server) removeMemberVLANLeasesLocked(n *network, memberID protocol.MemberID) []vlanLeaseRemoval {
	key := vlanOwnerKey(protocol.OwnerTypeMember, memberID)
	var removed []vlanLeaseRemoval
	for _, rs := range n.vlanRooms {
		if rs == nil {
			continue
		}
		l := rs.owners[key]
		if l == nil {
			continue
		}
		rs.removeLeaseLocked(l)
		removed = append(removed, vlanLeaseRemoval{rs: rs, lease: l})
	}
	return removed
}

// restoreRemovedVLANLeasesLocked 把已清理租约放回原房间（仅用于持久化失败回滚）。
func restoreRemovedVLANLeasesLocked(removed []vlanLeaseRemoval) {
	for _, r := range removed {
		if r.rs != nil && r.lease != nil {
			r.rs.insertLeaseLocked(r.lease)
		}
	}
}

// vlanRoomNameTakenLocked 报告本网络是否已有同名房间（精确匹配；exclude 房间自身不参与）。
func (s *Server) vlanRoomNameTakenLocked(n *network, name string, exclude protocol.VLANRoomID) bool {
	for id, rs := range n.vlanRooms {
		if rs == nil || id == exclude {
			continue
		}
		if rs.room.Name == name {
			return true
		}
	}
	return false
}

// vlanRoomSubnetOverlapsLocked 报告 plan 的子网是否与本网络其他房间重叠（exclude 房间自身不参与）。
func (s *Server) vlanRoomSubnetOverlapsLocked(n *network, plan protocol.VLANRoomPlan, exclude protocol.VLANRoomID) bool {
	for id, rs := range n.vlanRooms {
		if rs == nil || id == exclude {
			continue
		}
		if plan.Subnet.Overlaps(rs.plan.Subnet) {
			return true
		}
	}
	return false
}

// newUniqueVLANRoomIDLocked 生成网络内唯一且非零的随机房间 ID。
func (s *Server) newUniqueVLANRoomIDLocked(n *network) (protocol.VLANRoomID, error) {
	for i := 0; i < 32; i++ {
		id, err := protocol.NewVLANRoomID()
		if err != nil {
			return protocol.VLANRoomID{}, err
		}
		if id.IsZero() {
			continue
		}
		if _, used := n.vlanRooms[id]; used {
			continue
		}
		return id, nil
	}
	return protocol.VLANRoomID{}, errors.New("server: unable to allocate unique vlan room id")
}

// vlanRoomConfigErrorCode 把房间配置校验错误映射为 API 错误码（网络错误码表见 protocol）。
func vlanRoomConfigErrorCode(err error) string {
	switch {
	case errors.Is(err, protocol.ErrVLANInvalidSubnet):
		return protocol.CodeVLANInvalidSubnet
	case errors.Is(err, protocol.ErrVLANInvalidRange):
		return protocol.CodeVLANInvalidRange
	default:
		return protocol.CodeBadRequest
	}
}

// vlanErrorText 返回 VLAN 错误码对应的简短说明（不含任何敏感信息）。
func vlanErrorText(code string) string {
	switch code {
	case protocol.CodeVLANRoomNotFound:
		return "vlan room not found"
	case protocol.CodeVLANRoomLimit:
		return "vlan room limit reached"
	case protocol.CodeVLANRoomNameConflict:
		return "vlan room name conflict"
	case protocol.CodeVLANSubnetConflict:
		return "vlan subnet conflict"
	case protocol.CodeVLANInvalidSubnet:
		return "invalid vlan subnet"
	case protocol.CodeVLANInvalidRange:
		return "invalid vlan address range"
	case protocol.CodeVLANNotJoined:
		return "not joined to vlan room"
	case protocol.CodeVLANAlreadyJoined:
		return "already joined to a vlan room"
	case protocol.CodeVLANPoolExhausted:
		return "vlan auto pool exhausted"
	case protocol.CodeVLANLeaseLimit:
		return "vlan lease limit reached"
	case protocol.CodeVLANIPConflict:
		return "vlan ip conflict"
	case protocol.CodeVLANIPNotAllowed:
		return "vlan ip not allowed"
	case protocol.CodeVLANUnsupported:
		return "vlan unsupported"
	default:
		return networkErrorText(code)
	}
}

// buildPersistedVLANLocked 把网络内存中的 VLAN 房间/租约投影为持久化结构；无数据返回 nil（保存省略字段）。
func (s *Server) buildPersistedVLANLocked(n *network) *config.PersistedVLAN {
	if len(n.vlanRooms) == 0 {
		return nil
	}
	rooms := make([]protocol.VLANRoom, 0, len(n.vlanRooms))
	leases := make([]protocol.VLANLease, 0)
	for _, rs := range n.vlanRooms {
		if rs == nil {
			continue
		}
		rooms = append(rooms, rs.room)
		for _, l := range rs.leases {
			if l != nil {
				leases = append(leases, *l)
			}
		}
	}
	if len(rooms) == 0 && len(leases) == 0 {
		return nil
	}
	protocol.SortVLANRooms(rooms)
	protocol.SortVLANLeases(leases)
	return &config.PersistedVLAN{Rooms: rooms, Leases: leases}
}

// restoreVLANState 把持久化的可选 VLAN 数据还原为内存房间/租约表（房间桶随后由 loadState 初始化）。
// 状态文件已由 config.LoadServerState 严格校验；此处仍逐项核对引用与角色不变量（防御性）。
func restoreVLANState(n *network, pv *config.PersistedVLAN) error {
	n.vlanRooms = make(map[protocol.VLANRoomID]*vlanRoomState)
	if pv == nil {
		return nil
	}
	for i := range pv.Rooms {
		room := pv.Rooms[i]
		if room.NetworkID != n.id {
			return fmt.Errorf("vlan room %s belongs to another network", room.RoomID)
		}
		plan, err := room.Plan()
		if err != nil {
			return fmt.Errorf("vlan room %s: %w", room.RoomID, err)
		}
		if _, dup := n.vlanRooms[room.RoomID]; dup {
			return fmt.Errorf("duplicate vlan room %s", room.RoomID)
		}
		n.vlanRooms[room.RoomID] = &vlanRoomState{
			room:   room,
			plan:   plan,
			leases: make(map[string]*protocol.VLANLease),
			owners: make(map[string]*protocol.VLANLease),
		}
	}
	for i := range pv.Leases {
		l := pv.Leases[i]
		if l.NetworkID != n.id {
			return fmt.Errorf("vlan lease network_id mismatch")
		}
		rs := n.vlanRooms[l.RoomID]
		if rs == nil {
			return fmt.Errorf("vlan lease references unknown room %s", l.RoomID)
		}
		if _, dup := rs.leases[l.IP]; dup {
			return fmt.Errorf("duplicate vlan lease ip %s in room %s", l.IP, l.RoomID)
		}
		key := vlanOwnerKey(l.OwnerType, l.OwnerID)
		if _, dup := rs.owners[key]; dup {
			return fmt.Errorf("duplicate vlan lease owner in room %s", l.RoomID)
		}
		if l.OwnerType == protocol.OwnerTypeMember {
			rec := n.members[l.OwnerID]
			if rec == nil || !protocol.CanJoinVLAN(rec.role) {
				return fmt.Errorf("vlan lease owner member %s missing or not allowed", l.OwnerID)
			}
		}
		cp := l
		rs.leases[cp.IP] = &cp
		rs.owners[key] = &cp
	}
	return nil
}
