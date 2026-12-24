package client

import (
	"context"

	"github.com/game-link/game-link/pkg/protocol"
)

// TunnelInput 是创建/更新自建隧道的输入（参数与 protocol.Tunnel 的可编辑部分一一对应）。
// 创建时 ServiceID 为空表示由客户端随机生成；更新时忽略 ServiceID（以参数中的 serviceID 为准）。
type TunnelInput struct {
	ServiceID    string `json:"service_id,omitempty"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"local_port"`
	ExternalPort int    `json:"external_port"`
}

func tunnelProtocolCN(p string) string {
	switch p {
	case protocol.ProtocolTCP:
		return "TCP"
	case protocol.ProtocolUDP:
		return "UDP"
	default:
		return p
	}
}

// tunnelOwnerLabel 生成隧道所有者的展示名（用于端口冲突/列表提示）。
func tunnelOwnerLabel(st NetworkStatus, t protocol.Tunnel) string {
	if t.OwnerType == protocol.OwnerTypeHost {
		if st.Snapshot.Host.Nickname != "" {
			return "房主 " + st.Snapshot.Host.Nickname
		}
		if st.Snapshot.Host.DeviceName != "" {
			return "房主 " + st.Snapshot.Host.DeviceName
		}
		return "房主"
	}
	if mem, ok := st.MemberByID(t.OwnerID); ok {
		if mem.Nickname != "" {
			return mem.Nickname
		}
		return mem.DeviceName
	}
	return "成员"
}

// portConflictErr 构造外部端口冲突错误（同网络内所有所有者的隧道共用 (protocol, external_port) 空间）。
func portConflictErr(st NetworkStatus, t protocol.Tunnel, wantProto string, wantPort int) *Error {
	return &Error{
		Code: protocol.CodePortConflict,
		Message: "外部端口 " + tunnelProtocolCN(wantProto) + "/" + itoa(wantPort) + " 已被该网络内隧道「" + t.Name + "」（" +
			tunnelOwnerLabel(st, t) + "）占用：同一网络内所有隧道共用外部端口，请更换端口",
		Terminal: true,
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// findPortConflict 在快照中查找 (protocol, external_port) 冲突（排除 excludeServiceID 自身）。
func findPortConflict(st NetworkStatus, proto string, externalPort int, exclude protocol.ServiceID) (protocol.Tunnel, bool) {
	for _, t := range st.Snapshot.Tunnels {
		if t.ServiceID == exclude {
			continue
		}
		if t.Protocol == proto && t.ExternalPort == externalPort {
			return t, true
		}
	}
	return protocol.Tunnel{}, false
}

// CheckExternalPort 提示外部端口是否已被该网络内其他同协议隧道占用（含其他所有者的隧道，客户端预检）。
// 返回 nil 表示可用；冲突返回 *Error（Code=PORT_CONFLICT，Message 指明占用隧道）；参数非法/网络不存在返回对应错误。
func (m *Manager) CheckExternalPort(networkID, protocolName string, externalPort int, excludeServiceID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if !protocol.ValidProtocol(protocolName) {
		return newError(protocol.CodeBadRequest, "协议只能是 tcp 或 udp", true)
	}
	if !protocol.ValidPort(externalPort) {
		return newError(protocol.CodeBadRequest, "外部端口必须在 1..65535 之间", true)
	}
	var exclude protocol.ServiceID
	if excludeServiceID != "" {
		if sid, perr := protocol.ParseServiceID(excludeServiceID); perr == nil {
			exclude = sid
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	st := m.statusForProfileLocked(m.cfg.Networks[idx])
	if !st.HasSnapshot {
		return newError(ErrCodeNotConnected, "尚未获取网络快照，无法预检端口", false)
	}
	if t, conflict := findPortConflict(st, protocolName, externalPort, exclude); conflict {
		return portConflictErr(st, t, protocolName, externalPort)
	}
	return nil
}

// OwnTunnels 返回当前快照中属于本机身份的隧道（房主：owner_type=="host"；成员：owner_id==自己）。
func (m *Manager) OwnTunnels(networkID string) ([]protocol.Tunnel, bool) {
	st, ok := m.Status(networkID)
	if !ok {
		return nil, false
	}
	out := make([]protocol.Tunnel, 0)
	for _, t := range st.Snapshot.Tunnels {
		if st.OwnsTunnel(t) {
			out = append(out, t)
		}
	}
	return out, true
}

// Tunnels 返回网络快照中的全部隧道（按 service_id 升序；空时为 []）。
func (m *Manager) Tunnels(networkID string) ([]protocol.Tunnel, bool) {
	st, ok := m.Status(networkID)
	if !ok {
		return nil, false
	}
	out := make([]protocol.Tunnel, len(st.Snapshot.Tunnels))
	copy(out, st.Snapshot.Tunnels)
	return out, true
}

// CreateTunnel 创建自有隧道（房主/管理员/玩家；访客 FORBIDDEN）。客户端按与服务端相同的规则预检：
// 参数合法、service_id 不存在、网络隧道总数 ≤ limits.max_tunnels_per_network、玩家自有声明 < 2、
// (protocol, external_port) 在网络内（所有所有者合并）唯一。成功返回应用响应快照后的状态。
func (m *Manager) CreateTunnel(ctx context.Context, networkID string, in TunnelInput) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	var sid protocol.ServiceID
	if in.ServiceID == "" {
		gen, gerr := protocol.NewServiceID()
		if gerr != nil {
			return NetworkStatus{}, wrapError(ErrCodeInternal, "生成 service_id 失败", true, gerr)
		}
		sid = gen
	} else {
		parsed, perr := protocol.ParseServiceID(in.ServiceID)
		if perr != nil || parsed.IsZero() {
			return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
		}
		sid = parsed
	}
	if verr := protocol.ValidateTunnelParams(sid, in.Name, in.Protocol, in.LocalPort, in.ExternalPort); verr != nil {
		return NetworkStatus{}, wrapError(protocol.CodeBadRequest, "隧道参数不合法（名称 1-96 字节无首尾空白/控制字符；协议 tcp/udp；端口 1-65535）", true, verr)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	st := m.statusForProfileLocked(*p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	role := st.MyRole
	if !protocol.CanCreateTunnel(role) {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "当前角色不能创建隧道（访客无建隧道权限，请等待房主/管理员调整角色）", true)
	}
	for _, t := range st.Snapshot.Tunnels {
		if t.ServiceID == sid {
			return NetworkStatus{}, newError(protocol.CodeTunnelExists, "该网络已存在相同 service_id 的隧道", true)
		}
	}
	maxTunnels := protocol.DefaultLimits().MaxTunnelsPerNetwork
	if rt != nil && rt.limitsKnown {
		if rt.limits.MaxTunnelsPerNetwork > 0 {
			maxTunnels = rt.limits.MaxTunnelsPerNetwork
		}
	}
	if len(st.Snapshot.Tunnels) >= maxTunnels {
		return NetworkStatus{}, newError(protocol.CodeTunnelLimit, "网络隧道总数已达上限（"+itoa(maxTunnels)+" 条），请先删除不用的隧道", true)
	}
	if role == protocol.RolePlayer {
		ownCount := 0
		for _, t := range st.Snapshot.Tunnels {
			if st.OwnsTunnel(t) {
				ownCount++
			}
		}
		if ownCount >= protocol.PlayerTunnelQuota {
			return NetworkStatus{}, newError(protocol.CodeQuotaExceeded, "玩家配额已满：每位玩家最多声明 2 条隧道（含停用/被锁/配额禁用的隧道）；可删除旧隧道后再创建", true)
		}
	}
	if t, conflict := findPortConflict(st, in.Protocol, in.ExternalPort, sid); conflict {
		return NetworkStatus{}, portConflictErr(st, t, in.Protocol, in.ExternalPort)
	}
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{
		NetworkID:    nid,
		ServiceID:    sid,
		Name:         in.Name,
		Protocol:     in.Protocol,
		LocalPort:    in.LocalPort,
		ExternalPort: in.ExternalPort,
	})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// UpdateTunnel 所有者修改自有隧道参数（全量替换 name/protocol/local_port/external_port）。
// 仅所有者可改且非访客保留；被锁/配额禁用不阻止修改（保持离线）。端口冲突排除自身。
func (m *Manager) UpdateTunnel(ctx context.Context, networkID, serviceID string, in TunnelInput) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	sid, serr := protocol.ParseServiceID(serviceID)
	if serr != nil || sid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	st := m.statusForProfileLocked(*p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	t, found := st.FindTunnel(serviceID)
	if !found {
		return NetworkStatus{}, newError(protocol.CodeTunnelNotFound, apiErrorText(protocol.CodeTunnelNotFound), true)
	}
	if !st.OwnsTunnel(t) {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "只有隧道所有者可以修改其参数（管理员/房主不能改他人隧道的参数）", true)
	}
	if t.GuestRetained || st.MyRole == protocol.RoleGuest {
		return NetworkStatus{}, newError(protocol.CodeTunnelRetained, apiErrorText(protocol.CodeTunnelRetained), true)
	}
	if verr := protocol.ValidateTunnelParams(sid, in.Name, in.Protocol, in.LocalPort, in.ExternalPort); verr != nil {
		return NetworkStatus{}, wrapError(protocol.CodeBadRequest, "隧道参数不合法（名称 1-96 字节无首尾空白/控制字符；协议 tcp/udp；端口 1-65535）", true, verr)
	}
	if other, conflict := findPortConflict(st, in.Protocol, in.ExternalPort, sid); conflict {
		return NetworkStatus{}, portConflictErr(st, other, in.Protocol, in.ExternalPort)
	}
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelUpdate, &protocol.TunnelUpdateRequest{
		NetworkID:    nid,
		ServiceID:    sid,
		Name:         in.Name,
		Protocol:     in.Protocol,
		LocalPort:    in.LocalPort,
		ExternalPort: in.ExternalPort,
	})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// stalePrecheckCode 报告某个隧道本地预检错误是否来自可能稍后到达的事件所更新的可变状态；
// 命中时调用方先主动拉取一次最新快照（NETWORK_GET）再重新预检，避免用旧缓存误拒服务端已接受的操作。
func stalePrecheckCode(code string) bool {
	switch code {
	case protocol.CodeTunnelLocked, protocol.CodeTunnelRetained, protocol.CodeTunnelNotFound,
		protocol.CodeForbidden, protocol.CodeQuotaExceeded, protocol.CodeTunnelNotLocked:
		return true
	}
	return false
}

// precheckSetTunnelEnabled 以当前快照对“所有者启停自有隧道”做客户端预检（与服务端同规则）。
func (m *Manager) precheckSetTunnelEnabled(nid protocol.NetworkID, sid protocol.ServiceID, enabled bool) (NetworkStatus, protocol.Tunnel, *Error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, protocol.Tunnel{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, protocol.Tunnel{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	st := m.statusForProfileLocked(p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, protocol.Tunnel{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	t, found := st.FindTunnel(sid.String())
	if !found {
		return NetworkStatus{}, protocol.Tunnel{}, newError(protocol.CodeTunnelNotFound, apiErrorText(protocol.CodeTunnelNotFound), true)
	}
	if !st.OwnsTunnel(t) {
		return NetworkStatus{}, protocol.Tunnel{}, newError(protocol.CodeForbidden, "只有隧道所有者可以启停自己的隧道（管理员/房主请使用锁定/解锁）", true)
	}
	if t.GuestRetained || st.MyRole == protocol.RoleGuest {
		return NetworkStatus{}, protocol.Tunnel{}, newError(protocol.CodeTunnelRetained, apiErrorText(protocol.CodeTunnelRetained), true)
	}
	if enabled {
		if t.Lock != nil {
			msg := "隧道已被锁定，不能启用（所有者仍可停用/删除，或等待有权限者解锁）"
			if t.Lock.Level == protocol.LockLevelHost {
				msg = "隧道已被房主锁定，不能启用（仅房主可解锁）；所有者可停用/删除"
			} else if t.Lock.Level == protocol.LockLevelAdmin {
				msg = "隧道已被管理员锁定，不能启用（管理员/房主可解锁）；所有者可停用/删除"
			}
			return NetworkStatus{}, protocol.Tunnel{}, newError(protocol.CodeTunnelLocked, msg, true)
		}
		if t.QuotaDisabled {
			return NetworkStatus{}, protocol.Tunnel{}, newError(protocol.CodeQuotaExceeded, "该隧道因玩家配额（最新 2 条免配额）被禁用，不能启用；请删除多余隧道使总数 ≤2", true)
		}
	}
	return st, t, nil
}

// SetTunnelEnabled 所有者启停自有隧道（owner enabled）。启用被锁/配额禁用/访客保留阻止（对应错误码）；
// 停用对非访客保留隧道总是允许（被锁的也可停用）。访客保留隧道一律 TUNNEL_RETAINED。
//
// 客户端按当前快照预检与服务端同规则；若预检因可变状态（锁/配额/保留/角色/存在性）失败，会先主动拉取一次
// 最新快照（NETWORK_GET）重评估，避免另一客户端的解锁/解锁等广播事件尚未到达本地缓存时误拒。
// 服务端始终是最终裁决者：客户端预检通过而服务端状态已变时返回服务端错误码。
func (m *Manager) SetTunnelEnabled(ctx context.Context, networkID, serviceID string, enabled bool) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	sid, serr := protocol.ParseServiceID(serviceID)
	if serr != nil || sid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for attempt := 0; attempt < 2; attempt++ {
		st, t, ce := m.precheckSetTunnelEnabled(nid, sid, enabled)
		if ce != nil {
			if attempt == 0 && stalePrecheckCode(ce.Code) {
				if _, rerr := m.RefreshNetwork(ctx, nid.String()); rerr == nil {
					continue
				}
			}
			return NetworkStatus{}, ce
		}
		if t.Enabled == enabled {
			return st, nil
		}
		s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: nid, ServiceID: sid, Enabled: enabled})
		if rerr != nil {
			return NetworkStatus{}, toClientError(rerr)
		}
		data, derr := decodeNetworkData(resp)
		if derr != nil {
			return NetworkStatus{}, derr
		}
		s.applySnapshot(nid, data.Network)
		return m.statusOrZero(nid)
	}
	return NetworkStatus{}, newError(ErrCodeNotConnected, "网络状态持续变化，请稍后重试", false)
}

// DeleteTunnel 删除隧道：所有者始终可删自己的（含访客保留/被锁/配额禁用）；房主可删任意；
// 管理员可删自己的 + 玩家/访客拥有的；其他 FORBIDDEN。
func (m *Manager) DeleteTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	sid, serr := protocol.ParseServiceID(serviceID)
	if serr != nil || sid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	st := m.statusForProfileLocked(*p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	t, found := st.FindTunnel(serviceID)
	if !found {
		return NetworkStatus{}, newError(protocol.CodeTunnelNotFound, apiErrorText(protocol.CodeTunnelNotFound), true)
	}
	if !st.CanDeleteTunnel(t) {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "没有权限删除该隧道（管理员仅可删除玩家/访客拥有的隧道或自己的；玩家/访客仅可删除自己的）", true)
	}
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelDelete, &protocol.TunnelDeleteRequest{NetworkID: nid, ServiceID: sid})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// LockTunnel 管理员/房主禁用他人隧道（admin 级：仅玩家隧道；host 级：管理员/玩家隧道；房主对已有 admin 锁升级为 host 锁）。
func (m *Manager) LockTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	sid, serr := protocol.ParseServiceID(serviceID)
	if serr != nil || sid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	st := m.statusForProfileLocked(*p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	t, found := st.FindTunnel(serviceID)
	if !found {
		return NetworkStatus{}, newError(protocol.CodeTunnelNotFound, apiErrorText(protocol.CodeTunnelNotFound), true)
	}
	switch st.MyRole {
	case protocol.RoleHost, protocol.RoleAdmin:
	default:
		return NetworkStatus{}, newError(protocol.CodeForbidden, "只有房主/管理员可以锁定隧道", true)
	}
	if !protocol.CanLockTunnel(st.MyRole, st.TunnelOwnerRole(t)) {
		if st.MyRole == protocol.RoleAdmin {
			return NetworkStatus{}, newError(protocol.CodeForbidden, "管理员只能锁定玩家拥有的隧道（不能锁定自己的、其他管理员、房主或访客保留的隧道）", true)
		}
		return NetworkStatus{}, newError(protocol.CodeForbidden, "房主只能锁定管理员或玩家拥有的隧道（自己的隧道请直接停用，访客保留隧道请删除）", true)
	}
	if t.Lock != nil && t.Lock.Level == protocol.LockLevelHost && st.MyRole == protocol.RoleAdmin {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "该隧道已被房主锁定（host 级），管理员不能覆盖或升级；仅房主可解锁", true)
	}
	_ = roleCN
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelLock, &protocol.TunnelLockRequest{NetworkID: nid, ServiceID: sid})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// UnlockTunnel 按锁级别解锁：房主可解 admin/host 级；管理员仅可解 admin 级；无锁 TUNNEL_NOT_LOCKED。
func (m *Manager) UnlockTunnel(ctx context.Context, networkID, serviceID string) (NetworkStatus, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	sid, serr := protocol.ParseServiceID(serviceID)
	if serr != nil || sid.IsZero() {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	st := m.statusForProfileLocked(*p)
	rt := m.runtime[nid]
	m.mu.Unlock()
	if rt == nil || !st.Connected || !st.HasSnapshot {
		return NetworkStatus{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	t, found := st.FindTunnel(serviceID)
	if !found {
		return NetworkStatus{}, newError(protocol.CodeTunnelNotFound, apiErrorText(protocol.CodeTunnelNotFound), true)
	}
	if st.MyRole != protocol.RoleHost && st.MyRole != protocol.RoleAdmin {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "只有房主/管理员可以解锁隧道", true)
	}
	if t.Lock == nil {
		return NetworkStatus{}, newError(protocol.CodeTunnelNotLocked, apiErrorText(protocol.CodeTunnelNotLocked), true)
	}
	if !protocol.CanUnlockLevel(st.MyRole, t.Lock.Level) {
		return NetworkStatus{}, newError(protocol.CodeForbidden, "该隧道被房主锁定（host 级），仅房主可解锁", true)
	}
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelUnlock, &protocol.TunnelUnlockRequest{NetworkID: nid, ServiceID: sid})
	if rerr != nil {
		return NetworkStatus{}, toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return NetworkStatus{}, derr
	}
	s.applySnapshot(nid, data.Network)
	return m.statusOrZero(nid)
}

// ToggleAllTunnels 托盘“切换所有自建隧道”（跨所有已连接网络；不是线上消息）：
//   - 若存在任意自有、非访客保留的隧道 enabled==true → 对所有 enabled==true 的自有非访客保留隧道发送
//     TUNNEL_SET_ENABLED(false)（被锁定的也可停用；访客保留不发送，直接跳过）；
//   - 否则（全部自有可启停隧道 enabled==false）→ 仅对“有资格启用”的自有隧道（当前角色非访客、非 guest_retained、
//     无 lock、!quota_disabled、当前未启用）发送 TUNNEL_SET_ENABLED(true)；被锁定/配额禁用/访客保留一律跳过，
//     绝不绕过。
//
// 逐隧道以服务端响应为准；部分失败在 Items 的 Outcome="failed" + Code 中如实报告（不伪造成全部成功）。
// 返回的 Tray 是操作完成后的 TunnelSwitchState()。
func (m *Manager) ToggleAllTunnels(ctx context.Context) (ToggleResult, error) {
	res := ToggleResult{Action: "none", Items: []ToggleItem{}}
	if ctx == nil {
		ctx = context.Background()
	}
	type plan struct {
		nid     protocol.NetworkID
		sid     protocol.ServiceID
		want    bool // 目标 enabled 状态（false=停用，true=启用）
		skip    bool
		code    string
		message string
		name    string
		itemIdx int
	}
	var plans []plan

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return res, m.closedErr()
	}
	info := m.tunnelSwitchInfoLocked()
	if !info.CanToggle {
		res.Tray = info
		m.mu.Unlock()
		return res, nil
	}
	disable := info.WillDisable
	if disable {
		res.Action = "disabled"
	} else {
		res.Action = "enabled"
	}
	for i := range m.cfg.Networks {
		st := m.statusForProfileLocked(m.cfg.Networks[i])
		if !st.HasSnapshot || !st.Connected || st.State != StateOnline {
			continue
		}
		for _, t := range st.Snapshot.Tunnels {
			if !st.OwnsTunnel(t) {
				continue
			}
			p := plan{nid: m.cfg.Networks[i].NetworkID, sid: t.ServiceID, name: t.Name, want: !disable}
			if disable {
				switch {
				case t.GuestRetained:
					p.skip, p.code, p.message = true, protocol.CodeTunnelRetained, "访客保留隧道本就停用且仅可删除，不发送启停请求"
				case !t.Enabled:
					p.skip, p.code, p.message = true, "ALREADY_DISABLED", "已经是停用状态"
				}
			} else {
				switch {
				case t.GuestRetained:
					p.skip, p.code, p.message = true, protocol.CodeTunnelRetained, "访客保留隧道不可启用（仅可删除）"
				case st.MyRole == protocol.RoleGuest:
					p.skip, p.code, p.message = true, "ROLE_GUEST", "访客不能启用隧道（仅可删除保留隧道）"
				case t.Lock != nil:
					p.skip = true
					p.code = protocol.CodeTunnelLocked
					p.message = "被管理员/房主锁定，未尝试启用（不绕过锁）"
				case t.QuotaDisabled:
					p.skip, p.code, p.message = true, protocol.CodeQuotaExceeded, "因玩家配额被禁用，未尝试启用（不绕过配额）"
				case t.Enabled:
					p.skip, p.code, p.message = true, "ALREADY_ENABLED", "已经是启用状态"
				}
			}
			p.itemIdx = len(res.Items)
			res.Items = append(res.Items, ToggleItem{
				NetworkID: st.NetworkID,
				ServiceID: t.ServiceID.String(),
				Name:      t.Name,
				Action:    map[bool]string{true: "enabled", false: "disabled"}[p.want],
			})
			plans = append(plans, p)
		}
	}
	m.mu.Unlock()

	for _, p := range plans {
		it := &res.Items[p.itemIdx]
		if p.skip {
			it.Outcome = "skipped"
			it.Code = p.code
			it.Message = p.message
			res.SkippedCount++
			continue
		}
		if err := m.toggleSetEnabled(ctx, p.nid, p.sid, p.want); err != nil {
			ce := toClientError(err)
			it.Outcome = "failed"
			it.Code = ce.Code
			it.Message = ce.Message
			res.FailedCount++
			continue
		}
		it.Outcome = "ok"
		res.SucceededCount++
	}
	res.Tray = m.TunnelSwitchState()
	return res, nil
}

// toggleSetEnabled 发送单条 TUNNEL_SET_ENABLED 并应用响应快照（不做客户端预检绕过：以决择时的快照筛选，服务端最终裁决）。
func (m *Manager) toggleSetEnabled(ctx context.Context, nid protocol.NetworkID, sid protocol.ServiceID, enabled bool) error {
	s, resp, rerr := m.networkRequest(ctx, nid, protocol.TypeTunnelSetEnabled, &protocol.TunnelSetEnabledRequest{NetworkID: nid, ServiceID: sid, Enabled: enabled})
	if rerr != nil {
		return toClientError(rerr)
	}
	data, derr := decodeNetworkData(resp)
	if derr != nil {
		return derr
	}
	s.applySnapshot(nid, data.Network)
	return nil
}
