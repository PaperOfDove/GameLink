package client

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// pendingInvite 记录一次进行中的 INVITE_CREATE（用于处理响应与 EVENT_INVITE_STATE 的到达顺序竞争）。
type pendingInvite struct {
	key           protocol.InviteKey
	prevKey       protocol.InviteKey
	hadPrevKey    bool
	prevOwnInvite *config.InviteProfile
}

// netRuntime 是 Manager 侧保存的网络运行态（由各会话更新，供 Status 汇总）。
type netRuntime struct {
	state           NetworkState
	connected       bool
	hostOnline      bool
	terminal        bool
	errCode         string
	errMsg          string
	hasSnapshot     bool
	snapshot        protocol.NetworkState
	invites         []protocol.InviteRecord
	appliedRevision uint64
	lastConnectedAt int64
	listenErrs      map[listenerKey]ListenError
	relayErrs       map[protocol.ServiceID]RelayErrorInfo
	updatedAt       int64
	limits          protocol.Limits
	limitsKnown     bool

	// VLAN/扩展运行态（受 Manager.mu 保护；见 vlan_state.go）。
	vlanCapKnown    bool     // 已从 SERVER_HELLO/CAPABILITY_QUERY 获知服务端能力
	vlanCaps        []string // 服务端通告的能力列表（非 nil）
	vlanSupported   bool     // 服务端支持 VLAN 且能力结构合法
	vlanCap         *protocol.VLANCapability
	vlanUnsupported string // 不支持/未启用时的可展示原因
	vlanSynced      bool   // 当前连接已同步 VLAN 全量快照（VLAN_ROOM_LIST/事件）
	vlanStateKnown  bool
	vlanState       protocol.VLANState  // 最近一次应用的完整房间/租约快照
	vlanMyLease     *protocol.VLANLease // 当前参与者租约（离线保留时仍保留最近已知值）
	vlanMyRoom      *protocol.VLANRoom
	vlanUpdatedAt   int64
	vlanApplySeq    uint64 // 已应用快照序号（用于校验响应确实按到达顺序生效）
	vlanActiveGen   uint64 // 当前活动数据面代次（0=不可收发）；重连/租约变化/断开即失效
	vlanActiveConn  uint64 // 活动代次绑定的会话连接 epoch
	vlanActiveKey   string // 活动代次的租约身份（room/ip）
	vlanStats       VLANDataStats
}

// setNetworkLimits 记录服务端在 SERVER_HELLO 中通告的资源上限（用于客户端侧配额/总量预检）。
func (m *Manager) setNetworkLimits(nid protocol.NetworkID, limits protocol.Limits) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return
	}
	rt := m.ensureRuntimeLocked(nid)
	rt.limits = limits
	rt.limitsKnown = true
}

// Manager 是客户端核心的门面：加载本地配置与密钥、管理房主/成员会话、提供 GUI/CLI 可调用的稳定 API。
// 所有导出方法可并发调用；Close 之后除只读状态/资料查询外均返回 CLOSED 错误。
type Manager struct {
	opts  Options
	store *localStore
	// deviceName 是自动采集并清洗后的只读设备名（失败回退 Windows-PC-xxxx，持久化于本地状态）。
	deviceName string

	opMu     sync.Mutex // 串行化复合管理操作（服务器/网络/邀请生成/导入邀请等）
	inviteMu sync.Mutex // 串行化可见邀请记录全量视图的应用（事件 vs INVITE_LIST 响应按调用顺序生效）
	mu       sync.Mutex // 保护下方全部字段
	cfg      config.ClientConfig
	secrets  config.ClientSecrets
	state    localState

	closed         bool
	closeOnce      sync.Once
	changeCh       chan struct{} // 任意状态变化时关闭并替换，用于唤醒 WaitReady/ConnectNetwork
	runtime        map[protocol.NetworkID]*netRuntime
	hostSessions   map[string]*session
	memberSessions map[protocol.NetworkID]*session
	pendingTOFU    map[string]protocol.Fingerprint // 已探测、等待用户确认的服务器指纹（仅内存）
	subs           map[chan Event]struct{}
	lastTray       TunnelSwitchInfo
	serverOffset   int64 // 估计的服务端时间 - 本地时间（秒）
	invitePending  map[string]*pendingInvite
	pendingCreate  map[protocol.NetworkID]bool // 本地新建、等待房主会话 NETWORK_CREATE 的房主网络

	// VLAN 覆盖层接收回调（见 vlan_data.go）：有界 FIFO 队列 + 单 dispatcher goroutine。
	vlanQueue     chan VLANPacket
	vlanStopCh    chan struct{}
	vlanStopOnce  sync.Once
	vlanHandlerMu sync.RWMutex
	vlanHandler   func(VLANPacket)
	vlanGenSeq    uint64 // 数据面活动代次分配器（受 m.mu 保护）

	maintStop chan struct{}
	maintDone chan struct{}
}

// NewManager 打开/初始化数据目录下的配置与密钥存储并返回客户端核心实例。
// 默认不自动连接；设置 Options.AutoStart 或显式调用 StartEnabled/StartNetwork/ConnectNetwork。
func NewManager(opts Options) (*Manager, error) {
	opts = opts.withDefaults()
	dir := opts.DataDir
	if dir == "" {
		d, err := DefaultDataDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	store, err := openLocalStore(dir)
	if err != nil {
		return nil, err
	}
	cfg, err := store.loadConfig()
	if err != nil {
		return nil, err
	}
	secrets, err := store.loadSecrets()
	if err != nil {
		return nil, err
	}
	state, err := store.loadState()
	if err != nil {
		return nil, err
	}
	m := &Manager{
		opts:           opts,
		store:          store,
		cfg:            cfg,
		secrets:        secrets,
		state:          state,
		changeCh:       make(chan struct{}),
		runtime:        make(map[protocol.NetworkID]*netRuntime),
		hostSessions:   make(map[string]*session),
		memberSessions: make(map[protocol.NetworkID]*session),
		pendingTOFU:    make(map[string]protocol.Fingerprint),
		subs:           make(map[chan Event]struct{}),
		invitePending:  make(map[string]*pendingInvite),
		pendingCreate:  make(map[protocol.NetworkID]bool),
		vlanQueue:      make(chan VLANPacket, opts.VLANReceiveQueue),
		vlanStopCh:     make(chan struct{}),
		maintStop:      make(chan struct{}),
		maintDone:      make(chan struct{}),
	}
	go m.vlanDispatchLoop()
	m.deviceName = m.initDeviceName()
	// 启动时立即比对设备指纹：与本地成员档案绑定值不一致 → 作废本地旧成员凭据并进入终态（不自动重连）。
	m.checkStartupFingerprints()
	// 启动时清理过期/不再合法的自己邀请码（按本地时钟估计；服务端仍是权威）。
	m.maintenanceTick()
	go m.maintenanceLoop()
	if opts.AutoStart {
		m.StartEnabled()
	}
	return m, nil
}

// initDeviceName 自动采集并清洗设备名；采集/清洗失败回退持久化的 Windows-PC-xxxx（跨进程稳定）。
func (m *Manager) initDeviceName() string {
	raw := ""
	if m.opts.DeviceNameFunc != nil {
		raw = m.opts.DeviceNameFunc()
	} else {
		raw = collectDeviceName()
	}
	if name := sanitizeDeviceName(raw); name != "" {
		return name
	}
	if existing := sanitizeDeviceName(m.state.FallbackDeviceName); existing != "" {
		return existing
	}
	fb := fallbackDeviceName()
	if sanitizeDeviceName(fb) == "" {
		fb = "Windows-PC-0000"
	}
	m.state.FallbackDeviceName = fb
	_ = m.store.saveState(m.state)
	return fb
}

func (m *Manager) maintenanceLoop() {
	defer close(m.maintDone)
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-m.maintStop:
			return
		case <-t.C:
			m.maintenanceTick()
		}
	}
}

// maintenanceTick 清理已过期/当前角色不允许的自有邀请码（清除本地明文与摘要并通知）。
func (m *Manager) maintenanceTick() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	nowServer := m.serverNowUnix()
	nowLocal := m.opts.Now()
	cfgChanged := false
	secChanged := false
	var changedNets []string
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		pending := m.invitePending[p.NetworkID.String()] != nil
		if pending {
			continue
		}
		role := m.actorRoleLocked(p)
		invalid := false
		if p.OwnInvite != nil {
			if !protocol.CanCreateInvite(role) || !protocol.InviteTTLAllowed(role, p.OwnInvite.TTLSeconds) {
				invalid = true
			}
			if p.OwnInvite.ExpiresAt != 0 && nowServer >= p.OwnInvite.ExpiresAt {
				invalid = true
			}
			if p.Role == config.RoleMember && p.MemberID.IsZero() {
				invalid = true
			}
			if invalid {
				p.OwnInvite = nil
				cfgChanged = true
				changedNets = append(changedNets, p.NetworkID.String())
			}
		}
		nidStr := p.NetworkID.String()
		if key, ok := m.secrets.InviteKeys[nidStr]; ok && (!key.IsZero() || p.OwnInvite == nil) {
			// ownInvite 无效或不存在时不得保留明文；pending 期间不清理。
			if p.OwnInvite == nil {
				delete(m.secrets.InviteKeys, nidStr)
				secChanged = true
				if !containsString(changedNets, nidStr) {
					changedNets = append(changedNets, nidStr)
				}
			}
		}
	}
	if cfgChanged {
		_ = m.store.saveConfig(m.cfg, nowLocal)
	}
	if secChanged {
		_ = m.store.saveSecrets(m.secrets)
	}
	for _, nidStr := range changedNets {
		m.emitLocked(Event{Type: EventInvite, NetworkID: nidStr})
	}
	m.mu.Unlock()
}

// checkStartupFingerprints 在 NewManager 打开本地数据后立即校验各成员网络的设备指纹：
// 当前计算的指纹哈希与档案中“加入时绑定”的 FingerprintHash 不一致（或缺失）→ 按协议 §5.9.3 自动作废
// 本地旧成员凭据（member_id/member_role/fingerprint_hash/设备种子/自己的邀请明文/隧道登记），写入终态
// FINGERPRINT_CHANGED 并持久化；旧服务端成员记录保持离线，留给管理员/房主踢出。
func (m *Manager) checkStartupFingerprints() {
	cur, err := m.currentFingerprint()
	if err != nil {
		return
	}
	now := m.nowUnix()
	m.mu.Lock()
	defer m.mu.Unlock()
	anyTerminal := false
	var changedNets []string
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		if p.Role != config.RoleMember || p.MemberID.IsZero() {
			continue
		}
		if !p.FingerprintHash.IsZero() && cur == p.FingerprintHash {
			continue
		}
		info := terminalInfo{Code: ErrCodeFingerprintChanged, Message: apiErrorText(ErrCodeFingerprintChanged), At: now}
		cfgChanged, secChanged, invCleared := m.invalidateMemberIdentityLocked(p)
		m.state.setTerminal(p.NetworkID.String(), &info)
		rt := m.ensureRuntimeLocked(p.NetworkID)
		rt.terminal = true
		rt.state = StateError
		rt.errCode = info.Code
		rt.errMsg = info.Message
		rt.connected = false
		rt.hostOnline = false
		rt.updatedAt = now
		if cfgChanged {
			_ = m.store.saveConfig(m.cfg, m.opts.Now())
		}
		if secChanged {
			_ = m.store.saveSecrets(m.secrets)
		}
		_ = m.store.saveState(m.state)
		changedNets = append(changedNets, p.NetworkID.String())
		if invCleared {
			changedNets = append(changedNets, p.NetworkID.String())
		}
		anyTerminal = true
	}
	if anyTerminal {
		m.notifyLocked()
		for _, nidStr := range changedNets {
			m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
		}
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// doClose 执行真正的退出清理：停止全部会话（关闭 QUIC 连接、本地监听、转发与 UDP 套接字）、
// 等待 goroutine 退出、关闭订阅通道。不发送 NETWORK_DELETE（远端持久网络保留）。
func (m *Manager) doClose() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	sessions := make([]*session, 0, len(m.hostSessions)+len(m.memberSessions))
	for _, s := range m.hostSessions {
		sessions = append(sessions, s)
	}
	for _, s := range m.memberSessions {
		sessions = append(sessions, s)
	}
	m.hostSessions = make(map[string]*session)
	m.memberSessions = make(map[protocol.NetworkID]*session)
	for ch := range m.subs {
		delete(m.subs, ch)
		close(ch)
	}
	m.notifyLocked()
	m.mu.Unlock()

	close(m.maintStop)
	m.vlanStopOnce.Do(func() { close(m.vlanStopCh) })
	for _, s := range sessions {
		s.stop()
	}
	for _, s := range sessions {
		s.waitDone()
	}
	<-m.maintDone

	m.mu.Lock()
	now := m.nowUnix()
	for nid, rt := range m.runtime {
		rt.connected = false
		rt.terminal = false
		rt.listenErrs = nil
		rt.relayErrs = nil
		rt.vlanSynced = false
		rt.vlanActiveGen = 0
		rt.vlanActiveConn = 0
		rt.vlanActiveKey = ""
		rt.updatedAt = now
		if m.state.terminal(nid.String()) == nil {
			rt.state = StateStopped
			rt.errCode = ""
			rt.errMsg = ""
		}
	}
	for nid, rt := range m.runtime {
		_ = nid
		_ = rt
	}
	m.notifyLocked()
	m.mu.Unlock()
}

// Close 真正退出客户端核心：停止全部会话与本地监听/转发、关闭 QUIC 连接并释放订阅通道，等待清理完成。
// 可重复/并发调用（幂等，后续调用等待首次清理完成）。仅隐藏到托盘时不要调用本方法。
// Close 绝不发送 NETWORK_DELETE：远端持久化网络、成员记录与邀请保持。
func (m *Manager) Close() error {
	m.closeOnce.Do(func() { m.doClose() })
	return nil
}

// DataDir 返回数据目录。
func (m *Manager) DataDir() string { return m.store.Dir() }

// SecretStoreName 返回敏感字段存储后端："dpapi"（Windows）或 "file-test-fallback"（非 Windows 测试回退）。
func (m *Manager) SecretStoreName() string { return m.store.SecretStoreName() }

// DeviceName 返回自动采集的只读设备名（计算机名或回退 Windows-PC-xxxx）；用户不可编辑。
func (m *Manager) DeviceName() string { return m.deviceName }

// Nickname 返回全局昵称（空串=未设置，界面展示回退设备名）。
func (m *Manager) Nickname() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Nickname
}

// FingerprintHash 返回本机当前设备指纹哈希（64 位小写 hex；不可逆，仅本机展示/诊断用）。
// 采集失败返回空串与错误；原始设备标识绝不返回。
func (m *Manager) FingerprintHash() (string, error) {
	h, err := m.currentFingerprint()
	if err != nil {
		return "", err
	}
	return h.String(), nil
}

// currentFingerprint 计算当前设备指纹哈希（测试可通过 Options.FingerprintFunc 注入）。
func (m *Manager) currentFingerprint() (protocol.DeviceFingerprintHash, error) {
	var h protocol.DeviceFingerprintHash
	var err error
	if m.opts.FingerprintFunc != nil {
		h, err = m.opts.FingerprintFunc()
	} else {
		h, err = collectDeviceFingerprint()
	}
	if err != nil {
		return protocol.DeviceFingerprintHash{}, err
	}
	if h.IsZero() {
		return protocol.DeviceFingerprintHash{}, newError(ErrCodeFingerprintUnavailable, apiErrorText(ErrCodeFingerprintUnavailable), false)
	}
	return h, nil
}

func (m *Manager) deviceNameString() string { return m.deviceName }

func (m *Manager) nicknameString() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Nickname
}

// ---- 配置/运行态内部辅助 ----

func (m *Manager) hostProfileLocked(addr string) *config.HostProfile {
	for i := range m.cfg.Hosts {
		if m.cfg.Hosts[i].ServerAddress == addr {
			return &m.cfg.Hosts[i]
		}
	}
	return nil
}

func (m *Manager) networkIndexLocked(nid protocol.NetworkID) int {
	for i := range m.cfg.Networks {
		if m.cfg.Networks[i].NetworkID == nid {
			return i
		}
	}
	return -1
}

func (m *Manager) ensureRuntimeLocked(nid protocol.NetworkID) *netRuntime {
	rt := m.runtime[nid]
	if rt == nil {
		rt = &netRuntime{state: StateStopped}
		m.runtime[nid] = rt
	}
	return rt
}

// actorRoleLocked 返回网络档案当前的有效协议角色（房主 1；成员为 MemberRole，无有效身份为 0）。
func (m *Manager) actorRoleLocked(p *config.NetworkProfile) protocol.Role {
	if p.Role == config.RoleHost {
		return protocol.RoleHost
	}
	if p.MemberID.IsZero() {
		return 0
	}
	return p.MemberRole
}

func (m *Manager) newNetworkIDLocked() (protocol.NetworkID, error) {
	for i := 0; i < 8; i++ {
		nid, err := protocol.NewNetworkID()
		if err != nil {
			return protocol.NetworkID{}, err
		}
		if nid.IsZero() || m.networkIndexLocked(nid) >= 0 {
			continue
		}
		return nid, nil
	}
	return protocol.NetworkID{}, errors.New("client: cannot allocate unique network id")
}

// allocateLoopbackLocked 在 127.77.0.0/16 内为本机新网络分配唯一回环地址（127.77.x.1..254）。
func (m *Manager) allocateLoopbackLocked() (string, error) {
	used := make(map[string]struct{}, len(m.cfg.Networks))
	for _, n := range m.cfg.Networks {
		used[n.LoopbackIP] = struct{}{}
	}
	base := ((m.opts.LoopbackBase % 256) + 256) % 256
	for off := 0; off < 256; off++ {
		hi := (base + off) % 256
		for lo := 1; lo <= 254; lo++ {
			cand := fmt.Sprintf("127.77.%d.%d", hi, lo)
			if _, ok := used[cand]; !ok {
				return cand, nil
			}
		}
	}
	return "", errors.New("client: loopback mapping pool 127.77.0.0/16 exhausted")
}

func (m *Manager) updateServerTime(serverTime int64) {
	if serverTime <= 0 {
		return
	}
	m.mu.Lock()
	m.serverOffset = serverTime - m.opts.Now().Unix()
	m.mu.Unlock()
}

// toClientError 把任意错误归一化为 *Error（协议 API 错误码映射为中文说明）。
func toClientError(err error) *Error {
	if err == nil {
		return nil
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce
	}
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		return mapAPIError(apiErr)
	}
	return asClientError(err, nil)
}

func (m *Manager) closedErr() *Error {
	return newError(ErrCodeClosed, apiErrorText(ErrCodeClosed), true)
}

func (m *Manager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// sessionForNetwork 返回当前可用的已认证会话（未连接/未认证返回 NOT_CONNECTED）。
func (m *Manager) sessionForNetwork(nid protocol.NetworkID) (*session, *Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return nil, newError(ErrCodeNetworkNotFound, apiErrorText(ErrCodeNetworkNotFound), true)
	}
	p := m.cfg.Networks[idx]
	var s *session
	if p.Role == config.RoleHost {
		s = m.hostSessions[p.ServerAddress]
	} else {
		s = m.memberSessions[nid]
	}
	if s == nil || s.isStopped() {
		return nil, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	return s, nil
}

// callOnNetwork 在当前已认证连接上发送控制请求（自动加 RequestTimeout）；返回原始响应或错误。
func (m *Manager) callOnNetwork(ctx context.Context, nid protocol.NetworkID, reqType protocol.MessageType, req any) (*protocol.Response, error) {
	if m.isClosed() {
		return nil, m.closedErr()
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return nil, ce
	}
	cc := s.currentConn()
	if cc == nil {
		return nil, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cctx, cancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	defer cancel()
	resp, err := cc.call(cctx, reqType, req)
	if err != nil {
		return nil, toClientError(err)
	}
	return resp, nil
}

// callNetworkData 发送控制请求并把成功响应 data 解码为 T；失败返回 *Error。
func callNetworkData[T any](m *Manager, ctx context.Context, nid protocol.NetworkID, reqType protocol.MessageType, req any) (T, error) {
	var zero T
	resp, err := m.callOnNetwork(ctx, nid, reqType, req)
	if err != nil {
		return zero, err
	}
	data, derr := protocol.DataAs[T](resp)
	if derr != nil {
		if ce, ok := derr.(*Error); ok {
			return zero, ce
		}
		if apiErr, ok := derr.(*protocol.APIError); ok {
			return zero, mapAPIError(apiErr)
		}
		return zero, newError(ErrCodeProtocolError, "服务端响应格式非法："+shortDetail(derr.Error()), false)
	}
	return data, nil
}

// ---- 房主会话辅助 ----

func (m *Manager) hostDesiredNetworks(addr string) []hostDesiredNet {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]hostDesiredNet, 0, 2)
	if m.closed {
		return out
	}
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		if p.Role != config.RoleHost || p.ServerAddress != addr || !p.Enabled {
			continue
		}
		if m.state.terminal(p.NetworkID.String()) != nil {
			continue
		}
		out = append(out, hostDesiredNet{nid: p.NetworkID, loopback: p.LoopbackIP, name: p.Name, create: m.pendingCreate[p.NetworkID]})
	}
	return out
}

// clearPendingCreate 清除某房主网络的“待 NETWORK_CREATE”标记。
func (m *Manager) clearPendingCreate(nid protocol.NetworkID) {
	m.mu.Lock()
	delete(m.pendingCreate, nid)
	m.mu.Unlock()
}

// wakeHostSession 通知运行中的房主会话：期望网络集合已变化。
func (m *Manager) wakeHostSession(addr string) {
	m.mu.Lock()
	s := m.hostSessions[addr]
	m.mu.Unlock()
	if s != nil {
		select {
		case s.wakeCh <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) hostDesiredCount(addr string) int {
	return len(m.hostDesiredNetworks(addr))
}

func (m *Manager) hostCredentials(addr string) (protocol.Fingerprint, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return protocol.Fingerprint{}, "", false
	}
	return hp.ServerFingerprint, m.secrets.HostKeyFor(addr), true
}

func (m *Manager) ensureHostSession(addr string) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if hs := m.hostSessions[addr]; hs != nil && !hs.isStopped() {
		m.mu.Unlock()
		return
	}
	s := newSession(m, sessionHost, addr, protocol.NetworkID{}, protocol.MemberID{})
	m.hostSessions[addr] = s
	m.mu.Unlock()
	go s.runHost()
}

func (m *Manager) onHostSessionExit(s *session) {
	m.mu.Lock()
	if m.hostSessions[s.addr] == s {
		delete(m.hostSessions, s.addr)
	}
	closeCh := false
	select {
	case <-m.changeCh:
	default:
		closeCh = true
	}
	if closeCh {
		m.notifyLocked()
	}
	m.mu.Unlock()
}

// terminalHostNets 把该服务器下所有仍期望的房主网络标记为终态（认证/协议错误/被接管）。
func (m *Manager) terminalHostNets(addr string, info terminalInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	any := false
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		if p.Role != config.RoleHost || p.ServerAddress != addr || !p.Enabled {
			continue
		}
		m.markHostNetworkTerminalLocked(p, info)
		any = true
	}
	if any {
		_ = m.store.saveState(m.state)
		m.notifyLocked()
	}
}

func (m *Manager) markHostNetworkTerminal(nid protocol.NetworkID, info terminalInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		return
	}
	p := &m.cfg.Networks[idx]
	m.markHostNetworkTerminalLocked(p, info)
	_ = m.store.saveState(m.state)
	m.notifyLocked()
}

func (m *Manager) markHostNetworkTerminalLocked(p *config.NetworkProfile, info terminalInfo) {
	nidStr := p.NetworkID.String()
	if m.state.terminal(nidStr) != nil && m.state.terminal(nidStr).Code == info.Code {
		// 已是同一终态（幂等）。
	} else {
		m.state.setTerminal(nidStr, &info)
	}
	rt := m.ensureRuntimeLocked(p.NetworkID)
	rt.terminal = true
	rt.state = StateError
	rt.errCode = info.Code
	rt.errMsg = info.Message
	rt.connected = false
	rt.hostOnline = false
	rt.listenErrs = nil
	rt.relayErrs = nil
	rt.updatedAt = m.nowUnix()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
	m.emitTrayIfChangedLocked()
}

// markHostReconnecting 把该服务器下仍期望且未终态/未停止的房主网络置为自动重连中。
func (m *Manager) markHostReconnecting(addr string, _ *Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	changed := false
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		if p.Role != config.RoleHost || p.ServerAddress != addr || !p.Enabled {
			continue
		}
		if m.state.terminal(p.NetworkID.String()) != nil {
			continue
		}
		rt := m.ensureRuntimeLocked(p.NetworkID)
		if rt.terminal || rt.state == StateStopped {
			continue
		}
		rt.connected = false
		rt.hostOnline = false
		rt.state = StateReconnecting
		rt.errCode = ""
		rt.errMsg = ""
		rt.updatedAt = m.nowUnix()
		m.emitLocked(Event{Type: EventStatus, NetworkID: p.NetworkID.String()})
		changed = true
	}
	if changed {
		m.notifyLocked()
		m.emitTrayIfChangedLocked()
	}
}

// onHostConnectionClosed 在房主连接的已认证会话结束时，把已附加网络置为断开/重连中（终态/已停止的保持不变）。
func (m *Manager) onHostConnectionClosed(s *session, ids []protocol.NetworkID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	changed := false
	for _, nid := range ids {
		if m.markConnLostLocked(nid) {
			changed = true
		}
	}
	if changed {
		m.notifyLocked()
		m.emitTrayIfChangedLocked()
	}
}

// markConnLostLocked 在网络连接断开时更新运行态（调用方持有 m.mu）；管理员其他终态/停止态保持不变。
func (m *Manager) markConnLostLocked(nid protocol.NetworkID) bool {
	if m.networkIndexLocked(nid) < 0 {
		// 档案已被移除：清理可能残留的运行态。
		if rt := m.runtime[nid]; rt != nil {
			rt.connected = false
			rt.hostOnline = false
			rt.listenErrs = nil
			rt.relayErrs = nil
			if rt.state == StateStopped || rt.state == "" {
				delete(m.runtime, nid)
			}
		}
		return false
	}
	rt := m.ensureRuntimeLocked(nid)
	rt.connected = false
	rt.hostOnline = false
	rt.listenErrs = nil
	rt.relayErrs = nil
	rt.vlanSynced = false
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	rt.updatedAt = m.nowUnix()
	if rt.terminal || rt.state == StateStopped {
		m.emitLocked(Event{Type: EventVLAN, NetworkID: nid.String()})
		return true
	}
	rt.state = StateReconnecting
	rt.errCode = ""
	rt.errMsg = ""
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.emitLocked(Event{Type: EventVLAN, NetworkID: nid.String()})
	return true
}

// hostMissingLocalTunnels 返回本地登记但服务器快照中不存在的房主自有隧道（用于对账 TUNNEL_CREATE）。
func (m *Manager) hostMissingLocalTunnels(nid protocol.NetworkID) []config.TunnelProfile {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		return nil
	}
	rt := m.runtime[nid]
	if rt == nil || !rt.connected || !rt.hasSnapshot {
		return nil
	}
	onServer := make(map[protocol.ServiceID]struct{})
	for _, t := range rt.snapshot.Tunnels {
		if t.OwnerType == protocol.OwnerTypeHost {
			onServer[t.ServiceID] = struct{}{}
		}
	}
	var out []config.TunnelProfile
	for _, tp := range m.cfg.Networks[idx].Tunnels {
		if _, ok := onServer[tp.ServiceID]; !ok {
			out = append(out, tp)
		}
	}
	return out
}

// dropLocalTunnel 放弃一个本地隧道登记并给出提示（服务端无法恢复/拒绝时）。
func (m *Manager) dropLocalTunnel(nid protocol.NetworkID, sid protocol.ServiceID, notice string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return
	}
	p := &m.cfg.Networks[idx]
	removed := false
	out := p.Tunnels[:0]
	for _, tp := range p.Tunnels {
		if tp.ServiceID == sid {
			removed = true
			continue
		}
		out = append(out, tp)
	}
	if removed {
		p.Tunnels = append([]config.TunnelProfile(nil), out...)
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if rt := m.runtime[nid]; rt != nil {
		delete(rt.relayErrs, sid)
	}
	m.notifyLocked()
	if notice != "" {
		m.emitLocked(Event{Type: EventNotice, NetworkID: nid.String(), Message: notice})
	}
}

// onNetworkOnline 标记网络已连接并在线（认证/打开成功）。
func (m *Manager) onNetworkOnline(nid protocol.NetworkID, isHost bool, memberID protocol.MemberID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return
	}
	p := &m.cfg.Networks[idx]
	if p.Role == config.RoleMember && !memberID.IsZero() && p.MemberID != memberID {
		return
	}
	rt := m.ensureRuntimeLocked(nid)
	now := m.nowUnix()
	rt.connected = true
	rt.terminal = false
	rt.state = StateOnline
	rt.errCode = ""
	rt.errMsg = ""
	rt.lastConnectedAt = now
	rt.updatedAt = now
	if m.state.terminal(nid.String()) != nil {
		m.state.clear(nid.String())
		_ = m.store.saveState(m.state)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.emitTrayIfChangedLocked()
}

func (m *Manager) relayViewFor(nid protocol.NetworkID, role protocol.Role) relayView {
	m.mu.Lock()
	defer m.mu.Unlock()
	var view relayView
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return view
	}
	p := &m.cfg.Networks[idx]
	view.NID = nid
	view.Loopback = parseLoopback(p.LoopbackIP)
	view.Role = role
	view.OwnRegs = make(map[protocol.ServiceID]ownTunnelReg)
	rt := m.runtime[nid]
	if rt == nil || !rt.hasSnapshot {
		return view
	}
	view.HasSnapshot = true
	view.Snapshot = cloneStatusSnapshot(rt.snapshot)
	if p.Role == config.RoleHost || !p.MemberID.IsZero() {
		for _, tp := range p.Tunnels {
			view.OwnRegs[tp.ServiceID] = ownTunnelReg{Protocol: tp.Protocol, LocalPort: tp.LocalPort}
		}
	}
	return view
}

// recordRelayError 记录某隧道最近一次中继重置/本地连接失败（仅界面提示）。
func (m *Manager) recordRelayError(nid protocol.NetworkID, sid protocol.ServiceID, proto string, code protocol.RelayErrorCode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return
	}
	rt := m.ensureRuntimeLocked(nid)
	if rt.relayErrs == nil {
		rt.relayErrs = make(map[protocol.ServiceID]RelayErrorInfo)
	}
	rt.relayErrs[sid] = RelayErrorInfo{
		ServiceID: sid.String(),
		Protocol:  proto,
		Code:      uint64(code),
		Text:      protocol.RelayErrorText(code),
		Message:   relayErrorTextCN(code),
		At:        m.nowUnix(),
	}
	rt.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
}

func relayErrorTextCN(code protocol.RelayErrorCode) string {
	switch code {
	case protocol.RelayErrServiceNotFound:
		return "隧道不存在或已变更/删除，映射已失效"
	case protocol.RelayErrOwnerOffline:
		return "隧道所有者离线或被接管"
	case protocol.RelayErrLocalConnectFailed:
		return "所有者无法连接本机 127.0.0.1 目标端口"
	case protocol.RelayErrTunnelDisabled:
		return "隧道已被所有者停用"
	case protocol.RelayErrTunnelLocked:
		return "隧道已被管理员/房主锁定"
	case protocol.RelayErrQuotaDisabled:
		return "隧道因玩家配额被禁用"
	case protocol.RelayErrGuestRetained:
		return "隧道为访客保留状态，不可用"
	case protocol.RelayErrNetworkDeleted:
		return "网络已被删除"
	case protocol.RelayErrTooManyStreams:
		return "中继并发流达到上限"
	case protocol.RelayErrRateLimited:
		return "新建中继流过于频繁"
	case protocol.RelayErrForbidden:
		return "无权请求该隧道（含请求自己拥有的隧道）"
	case protocol.RelayErrProtocolError:
		return "中继前导协议错误"
	default:
		return protocol.RelayErrorText(code)
	}
}

// setListenErrors 更新某网络回环监听失败列表（无变化不广播）。
func (m *Manager) setListenErrors(nid protocol.NetworkID, errs map[listenerKey]ListenError) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.networkIndexLocked(nid) < 0 {
		return
	}
	rt := m.ensureRuntimeLocked(nid)
	if listenErrsEqual(rt.listenErrs, errs) {
		return
	}
	if len(errs) == 0 {
		rt.listenErrs = nil
	} else {
		rt.listenErrs = make(map[listenerKey]ListenError, len(errs))
		for k, v := range errs {
			rt.listenErrs[k] = v
		}
	}
	rt.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
}

func listenErrsEqual(a, b map[listenerKey]ListenError) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w.Error != v.Error || w.Address != v.Address {
			return false
		}
	}
	return true
}

// emitHostPresence 将房主在线翻转事件转发给订阅者（提示用；状态以随后快照为准）。
func (m *Manager) emitHostPresence(ev protocol.HostPresenceEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msg := "房主已离线（成员自有隧道仍可使用）"
	if ev.HostOnline {
		msg = "房主已上线"
	}
	m.emitLocked(Event{Type: EventHostPresence, NetworkID: ev.NetworkID.String(), Message: msg})
}

// onHostSessionExit/onMemberSessionExit 已在上方/下方定义。
func (m *Manager) onMemberSessionExit(s *session) {
	m.mu.Lock()
	if m.memberSessions[s.nid] == s {
		delete(m.memberSessions, s.nid)
	}
	m.notifyLocked()
	m.mu.Unlock()
}

// ---- 成员会话辅助 ----

func (m *Manager) memberProfileForSession(nid protocol.NetworkID, memberID protocol.MemberID) (config.NetworkProfile, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return config.NetworkProfile{}, false
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return config.NetworkProfile{}, false
	}
	p := m.cfg.Networks[idx]
	if p.Role != config.RoleMember || !p.Enabled || p.MemberID.IsZero() || p.MemberID != memberID {
		return config.NetworkProfile{}, false
	}
	if m.state.terminal(nid.String()) != nil {
		return config.NetworkProfile{}, false
	}
	return cloneNetwork(p), true
}

func (m *Manager) deviceSeedFor(nid protocol.NetworkID) protocol.DeviceSeed {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.secrets.DeviceSeeds[nid.String()]
}

// markMemberReconnecting 把成员网络置为自动重连中（终态/停止态保持不变）。
func (m *Manager) markMemberReconnecting(nid protocol.NetworkID, _ *Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return
	}
	rt := m.ensureRuntimeLocked(nid)
	if rt.terminal || rt.state == StateStopped {
		return
	}
	rt.connected = false
	rt.hostOnline = false
	rt.state = StateReconnecting
	rt.errCode = ""
	rt.errMsg = ""
	rt.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.emitTrayIfChangedLocked()
}

// onMemberConnectionClosed 在成员连接结束时更新运行态（被踢/删除/指纹变化/停止等终态不覆盖）。
func (m *Manager) onMemberConnectionClosed(nid protocol.NetworkID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	if m.markConnLostLocked(nid) {
		m.notifyLocked()
		m.emitTrayIfChangedLocked()
	}
}

// clearOwnInviteLocked 清除自己的邀请码摘要与明文密钥（调用方持有 m.mu）。
func (m *Manager) clearOwnInviteLocked(p *config.NetworkProfile, nidStr string) (cfgChanged, secChanged bool) {
	if p.OwnInvite != nil {
		p.OwnInvite = nil
		cfgChanged = true
	}
	if _, ok := m.secrets.InviteKeys[nidStr]; ok {
		delete(m.secrets.InviteKeys, nidStr)
		secChanged = true
	}
	return
}

func inviteProfileFromRecord(rec protocol.InviteRecord) *config.InviteProfile {
	return &config.InviteProfile{InviteID: rec.InviteID, TTLSeconds: rec.TTLSeconds, ExpiresAt: rec.ExpiresAt, CreatedAt: rec.CreatedAt}
}

// applyOwnInviteLocked 根据服务端下发的可见邀请记录全量，维护“自己的 active 邀请密钥/摘要”。
func (m *Manager) applyOwnInviteLocked(p *config.NetworkProfile, invites []protocol.InviteRecord) (cfgChanged, secChanged, inviteCleared bool) {
	nidStr := p.NetworkID.String()
	role := m.actorRoleLocked(p)
	var ownActive *protocol.InviteRecord
	for i := range invites {
		rec := invites[i]
		if rec.Status != protocol.InviteStatusActive {
			continue
		}
		if p.Role == config.RoleHost {
			if rec.InviterType != protocol.OwnerTypeHost {
				continue
			}
		} else {
			if rec.InviterType != protocol.OwnerTypeMember || p.MemberID.IsZero() || rec.InviterID != p.MemberID {
				continue
			}
		}
		r := rec
		ownActive = &r
		break
	}
	if p.Role == config.RoleMember && p.MemberID.IsZero() {
		c, s := m.clearOwnInviteLocked(p, nidStr)
		return c, s, s || c
	}
	if pending := m.invitePending[nidStr]; pending != nil {
		// 创建请求进行中：事件可能先于响应到达。只在新 active 记录出现时采用本地待定密钥。
		if ownActive != nil && (p.OwnInvite == nil || p.OwnInvite.InviteID != ownActive.InviteID) && protocol.InviteTTLAllowed(role, ownActive.TTLSeconds) {
			p.OwnInvite = inviteProfileFromRecord(*ownActive)
			return true, false, false
		}
		return false, false, false
	}
	if !protocol.CanCreateInvite(role) {
		c, s := m.clearOwnInviteLocked(p, nidStr)
		return c, s, s || c
	}
	if ownActive != nil {
		if !protocol.InviteTTLAllowed(role, ownActive.TTLSeconds) || (ownActive.ExpiresAt != 0 && m.serverNowUnix() >= ownActive.ExpiresAt) {
			c, s := m.clearOwnInviteLocked(p, nidStr)
			return c, s, s || c
		}
		newProf := inviteProfileFromRecord(*ownActive)
		if p.OwnInvite != nil && p.OwnInvite.InviteID != ownActive.InviteID {
			// 同一身份被另一客户端（或旧连接）创建了新邀请码：本地旧密钥不再对应当前 active 记录，必须清除。
			if _, ok := m.secrets.InviteKeys[nidStr]; ok {
				delete(m.secrets.InviteKeys, nidStr)
				secChanged = true
				inviteCleared = true
			}
		}
		if p.OwnInvite == nil || *p.OwnInvite != *newProf {
			p.OwnInvite = newProf
			cfgChanged = true
		}
		return cfgChanged, secChanged, inviteCleared
	}
	// 自己当前没有 active 记录：清除本地明文与摘要（已替换/撤销/过期/失效）。
	c, s := m.clearOwnInviteLocked(p, nidStr)
	if c || s {
		return c, s, true
	}
	return false, false, false
}

// onInviteState 应用服务端下发的“当前会话可见邀请记录全量”（EVENT_INVITE_STATE / INVITE_LIST 响应）。
func (m *Manager) onInviteState(nid protocol.NetworkID, invites []protocol.InviteRecord) {
	m.inviteMu.Lock()
	defer m.inviteMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return
	}
	p := &m.cfg.Networks[idx]
	rt := m.ensureRuntimeLocked(nid)
	cp := make([]protocol.InviteRecord, len(invites))
	copy(cp, invites)
	rt.invites = cp
	rt.updatedAt = m.nowUnix()
	cfgChanged, secChanged, inviteCleared := m.applyOwnInviteLocked(p, cp)
	if cfgChanged {
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if secChanged {
		_ = m.store.saveSecrets(m.secrets)
	}
	_ = inviteCleared
	m.notifyLocked()
	m.emitLocked(Event{Type: EventInvite, NetworkID: nid.String()})
	m.emitTrayIfChangedLocked()
}

// mergeTunnelRegistries 把服务器快照中的自有隧道并入本地登记：
//   - 快照中的自有隧道总是权威（参数/Enabled 以服务端为准）；
//   - 房主：本地有而快照没有的条目暂时保留，供对账时 TUNNEL_CREATE 恢复；
//   - 成员：本地有而快照没有的条目视为已删除（被管理员或本人删除），从登记中移除。
func mergeTunnelRegistries(isHost bool, local, snapOwn []config.TunnelProfile) []config.TunnelProfile {
	inSnap := make(map[protocol.ServiceID]struct{}, len(snapOwn))
	out := make([]config.TunnelProfile, 0, len(snapOwn)+len(local))
	for _, t := range snapOwn {
		inSnap[t.ServiceID] = struct{}{}
		out = append(out, t)
	}
	if isHost {
		for _, lp := range local {
			if _, ok := inSnap[lp.ServiceID]; ok {
				continue
			}
			out = append(out, lp)
		}
	}
	return out
}

func tunnelListsEqual(a, b []config.TunnelProfile) bool {
	if len(a) != len(b) {
		return false
	}
	am := make(map[protocol.ServiceID]config.TunnelProfile, len(a))
	for _, t := range a {
		am[t.ServiceID] = t
	}
	for _, t := range b {
		at, ok := am[t.ServiceID]
		if !ok || at != t {
			return false
		}
	}
	return true
}

// onSnapshotApplied 在会话按 revision 应用新快照后更新运行态/档案（成员角色、自有隧道登记、邀请失效、
// 名称）并持久化、广播；返回中继同步视图（由会话交给 relay.syncNetwork）。
func (m *Manager) onSnapshotApplied(nid protocol.NetworkID, isHost bool, memberID protocol.MemberID, newRole protocol.Role, roleChanged bool, snap protocol.NetworkState) relayView {
	m.mu.Lock()
	defer m.mu.Unlock()
	var view relayView
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return view
	}
	p := &m.cfg.Networks[idx]
	rt := m.ensureRuntimeLocked(nid)
	now := m.nowUnix()
	rt.hasSnapshot = true
	rt.snapshot = cloneStatusSnapshot(snap)
	rt.appliedRevision = snap.Revision
	rt.hostOnline = snap.Host.Online
	rt.updatedAt = now

	cfgChanged := false
	secChanged := false
	inviteCleared := false
	if snap.Name != "" && p.Name != snap.Name {
		p.Name = snap.Name
		cfgChanged = true
	}
	if p.Role == config.RoleMember {
		if !memberID.IsZero() && p.MemberID != memberID {
			// 正常由 onMemberAuth 先行写入；此处兜底保持身份一致。
			p.MemberID = memberID
			cfgChanged = true
		}
		if newRole.IsMember() && p.MemberRole != newRole {
			p.MemberRole = newRole
			cfgChanged = true
			roleChanged = true
		}
		// 任何实际角色变更都会使自己的 active 邀请失效（role_changed）；访客无邀请权限。主动清理本地明文与摘要。
		if roleChanged || newRole == protocol.RoleGuest {
			if p.OwnInvite != nil || hasInviteKey(m.secrets.InviteKeys, nid.String()) {
				p.OwnInvite = nil
				delete(m.secrets.InviteKeys, nid.String())
				cfgChanged = true
				secChanged = true
				inviteCleared = true
			}
		}
	}

	// 自有隧道登记：以快照为准合并。
	snapOwn := make([]config.TunnelProfile, 0, 1)
	for _, t := range snap.Tunnels {
		own := false
		if isHost {
			own = t.OwnerType == protocol.OwnerTypeHost
		} else {
			own = t.OwnerType == protocol.OwnerTypeMember && !memberID.IsZero() && t.OwnerID == memberID
		}
		if own {
			snapOwn = append(snapOwn, config.TunnelProfileFromTunnel(t))
		}
	}
	merged := mergeTunnelRegistries(p.Role == config.RoleHost, p.Tunnels, snapOwn)
	if !tunnelListsEqual(p.Tunnels, merged) {
		p.Tunnels = merged
		cfgChanged = true
	}
	// 清理已不存在隧道的中继错误记录。
	if len(rt.relayErrs) > 0 {
		for sid := range rt.relayErrs {
			found := false
			for _, t := range snap.Tunnels {
				if t.ServiceID == sid {
					found = true
					break
				}
			}
			if !found {
				delete(rt.relayErrs, sid)
			}
		}
	}
	if cfgChanged {
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if secChanged {
		_ = m.store.saveSecrets(m.secrets)
	}

	view = relayView{
		NID:         nid,
		Loopback:    parseLoopback(p.LoopbackIP),
		Role:        newRole,
		HasSnapshot: true,
		Snapshot:    cloneStatusSnapshot(snap),
		OwnRegs:     make(map[protocol.ServiceID]ownTunnelReg),
	}
	if p.Role == config.RoleHost || !p.MemberID.IsZero() {
		for _, tp := range p.Tunnels {
			view.OwnRegs[tp.ServiceID] = ownTunnelReg{Protocol: tp.Protocol, LocalPort: tp.LocalPort}
		}
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventNetwork, NetworkID: nid.String()})
	if inviteCleared {
		m.emitLocked(Event{Type: EventInvite, NetworkID: nid.String()})
	}
	m.emitTrayIfChangedLocked()
	return view
}

func hasInviteKey(mm map[string]protocol.InviteKey, k string) bool {
	_, ok := mm[k]
	return ok
}

// ---- 会话启动/停止（Manager 生命周期） ----

// StartEnabled 启动全部 Enabled 且不处于终态的网络（不阻塞；连接在后台建立/重连）。
func (m *Manager) StartEnabled() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	var ids []protocol.NetworkID
	for i := range m.cfg.Networks {
		p := &m.cfg.Networks[i]
		if p.Enabled && m.state.terminal(p.NetworkID.String()) == nil {
			if p.Role == config.RoleMember && p.MemberID.IsZero() {
				continue
			}
			ids = append(ids, p.NetworkID)
		}
	}
	m.mu.Unlock()
	for _, nid := range ids {
		_ = m.StartNetwork(nid.String())
	}
}

// StartNetwork 启动/恢复指定网络：置 Enabled=true、清除终态标记、启动对应会话（不阻塞）。
// 成员网络需要有效的本地成员身份，否则返回 NEEDS_INVITE。
func (m *Manager) StartNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	if p.Role == config.RoleMember {
		if p.MemberID.IsZero() || p.FingerprintHash.IsZero() {
			m.mu.Unlock()
			return newError(ErrCodeNeedsInvite, apiErrorText(ErrCodeNeedsInvite), true)
		}
		if _, ok := m.secrets.DeviceSeeds[nid.String()]; !ok {
			m.mu.Unlock()
			return newError(ErrCodeNeedsInvite, "本地设备密钥缺失，需要导入新的邀请码重新加入", true)
		}
	}
	if p.Role == config.RoleHost {
		hp := m.hostProfileLocked(p.ServerAddress)
		if hp == nil {
			m.mu.Unlock()
			return newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
		}
		if hp.ServerFingerprint.IsZero() {
			m.mu.Unlock()
			return newError(ErrCodeFingerprintNotConfirmed, apiErrorText(ErrCodeFingerprintNotConfirmed), true)
		}
		if m.secrets.HostKeyFor(p.ServerAddress) == "" {
			m.mu.Unlock()
			return newError(ErrCodeInvalidHostKey, apiErrorText(ErrCodeInvalidHostKey), true)
		}
	}
	// 已在线且会话仍在运行时，StartNetwork 幂等：只补 Enabled/清除终态，不重置运行态/不重连。
	if rtx := m.runtime[nid]; rtx != nil && rtx.state == StateOnline && rtx.connected && !rtx.terminal {
		alreadyOnline := false
		if p.Role == config.RoleHost {
			hs := m.hostSessions[p.ServerAddress]
			alreadyOnline = hs != nil && !hs.isStopped() && hs.isAttached(nid)
		} else {
			ms := m.memberSessions[nid]
			alreadyOnline = ms != nil && !ms.isStopped() && ms.memberID == p.MemberID
		}
		if alreadyOnline {
			changed := false
			if !p.Enabled {
				p.Enabled = true
				changed = true
			}
			if m.state.terminal(nid.String()) != nil {
				m.state.clear(nid.String())
				_ = m.store.saveState(m.state)
			}
			if changed {
				_ = m.store.saveConfig(m.cfg, m.opts.Now())
				m.notifyLocked()
				m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
			}
			m.mu.Unlock()
			return nil
		}
	}
	now := m.nowUnix()
	changedCfg := !p.Enabled
	p.Enabled = true
	if changedCfg {
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if m.state.terminal(nid.String()) != nil {
		m.state.clear(nid.String())
		_ = m.store.saveState(m.state)
	}
	rt := m.ensureRuntimeLocked(nid)
	rt.terminal = false
	rt.connected = false
	rt.hostOnline = false
	rt.errCode = ""
	rt.errMsg = ""
	rt.state = StateConnecting
	rt.listenErrs = nil
	rt.relayErrs = nil
	rt.vlanSynced = false
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	rt.updatedAt = now
	serverAddr := p.ServerAddress
	role := p.Role
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.mu.Unlock()

	switch role {
	case config.RoleHost:
		m.ensureHostSession(serverAddr)
	case config.RoleMember:
		// 已有同一身份的运行中会话则保持；否则（重新）启动。
		m.mu.Lock()
		cur := m.memberSessions[nid]
		needNew := cur == nil || cur.isStopped() || cur.memberID != p.MemberID
		m.mu.Unlock()
		if needNew {
			if err := m.launchMemberSession(cloneNetwork(*p), nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// launchMemberSession 停止旧的成员会话并启动一个新会话（可携带 ImportInvite 的首条已认证连接）。
func (m *Manager) launchMemberSession(p config.NetworkProfile, est *memberEstablished) error {
	m.mu.Lock()
	old := m.memberSessions[p.NetworkID]
	m.mu.Unlock()
	if old != nil {
		old.stop()
		old.waitDone()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		if est != nil {
			est.cc.closeQuietly("closed")
			est.relay.close()
		}
		return m.closedErr()
	}
	// 重读档案：确认仍存在且身份未被移除。
	idx := m.networkIndexLocked(p.NetworkID)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember || m.cfg.Networks[idx].MemberID != p.MemberID || !m.cfg.Networks[idx].Enabled {
		m.mu.Unlock()
		if est != nil {
			est.cc.closeQuietly("stale")
			est.relay.close()
		}
		return nil
	}
	s := newSession(m, sessionMember, "", p.NetworkID, p.MemberID)
	s.initial = est
	m.memberSessions[p.NetworkID] = s
	m.mu.Unlock()
	go s.runMember()
	return nil
}

// StopNetwork 停止指定网络的本地连接（释放该网络会话/连接/监听），保留远端网络与本地档案：
// 置 Enabled=false、清除终态标记、状态 stopped。不会发送 NETWORK_DELETE。房主网络停止时该服务器的房主连接
// 会短暂断开并为其仍在启用的其他房主网络自动重连。
func (m *Manager) StopNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := &m.cfg.Networks[idx]
	now := m.nowUnix()
	if p.Enabled {
		p.Enabled = false
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	m.state.clear(nid.String())
	_ = m.store.saveState(m.state)
	rt := m.ensureRuntimeLocked(nid)
	rt.state = StateStopped
	rt.terminal = false
	rt.connected = false
	rt.hostOnline = false
	rt.errCode = ""
	rt.errMsg = ""
	rt.listenErrs = nil
	rt.relayErrs = nil
	rt.vlanSynced = false
	rt.vlanActiveGen = 0
	rt.vlanActiveConn = 0
	rt.vlanActiveKey = ""
	rt.updatedAt = now
	role := p.Role
	addr := p.ServerAddress
	var hostSess *session
	var memberSess *session
	restartHost := false
	if role == config.RoleHost {
		hostSess = m.hostSessions[addr]
		delete(m.hostSessions, addr)
		// 该服务器是否仍有其他启用的房主网络需要保持连接。
		for i := range m.cfg.Networks {
			o := &m.cfg.Networks[i]
			if o.NetworkID != nid && o.Role == config.RoleHost && o.ServerAddress == addr && o.Enabled && m.state.terminal(o.NetworkID.String()) == nil {
				restartHost = true
				break
			}
		}
	} else {
		memberSess = m.memberSessions[nid]
		delete(m.memberSessions, nid)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.emitLocked(Event{Type: EventVLAN, NetworkID: nid.String()})
	m.emitTrayIfChangedLocked()
	m.mu.Unlock()

	if memberSess != nil {
		memberSess.stop()
		memberSess.waitDone()
	}
	if hostSess != nil {
		hostSess.stop()
		hostSess.waitDone()
		if restartHost {
			m.ensureHostSession(addr)
		}
	}
	return nil
}

// SetNetworkEnabled 启用/停用网络（启用=StartNetwork；停用=StopNetwork，仅释放本地连接，不删除远端网络）。
func (m *Manager) SetNetworkEnabled(networkID string, enabled bool) (NetworkStatus, error) {
	var err error
	if enabled {
		err = m.StartNetwork(networkID)
	} else {
		err = m.StopNetwork(networkID)
	}
	if err != nil {
		return NetworkStatus{}, err
	}
	st, _ := m.Status(networkID)
	return st, nil
}

// WaitReady 等待网络进入在线状态；若进入终态错误则返回该 *Error；ctx 取消返回 CANCELED/TIMEOUT。
func (m *Manager) WaitReady(ctx context.Context, networkID string) error {
	return m.waitNetwork(ctx, networkID)
}

// ConnectNetwork 启动（清除终态、置 Enabled=true）并等待网络在线或终态错误；ctx 无截止时间时使用 2×ConnectTimeout。
// 房主首次建网请用 CreateHostNetwork。
func (m *Manager) ConnectNetwork(ctx context.Context, networkID string) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*m.opts.ConnectTimeout+5*time.Second)
		defer cancel()
	}
	if err := m.StartNetwork(networkID); err != nil {
		return err
	}
	return m.waitNetwork(ctx, networkID)
}

func (m *Manager) waitNetwork(ctx context.Context, networkID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	for {
		m.mu.Lock()
		idx := m.networkIndexLocked(nid)
		if idx < 0 {
			m.mu.Unlock()
			return newError(ErrCodeNetworkNotFound, "网络不存在", true)
		}
		rt := m.ensureRuntimeLocked(nid)
		state := rt.state
		if state == "" {
			state = StateStopped
		}
		terminal := rt.terminal
		code, msg := rt.errCode, rt.errMsg
		if terminal {
			if msg == "" {
				msg = apiErrorText(code)
			}
		}
		ch := m.changeCh
		m.mu.Unlock()
		switch state {
		case StateOnline:
			return nil
		case StateError:
			if terminal {
				return &Error{Code: code, Message: msg, Terminal: true}
			}
		}
		select {
		case <-ch:
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return newError(ErrCodeTimeout, "等待网络就绪超时", false)
			}
			return newError(ErrCodeCanceled, "操作已取消", false)
		}
	}
}

// RemoveNetwork 仅从本机移除网络档案（不向服务端发送 NETWORK_DELETE）：
// 停止本地会话、清除本地密钥/邀请明文/终态标记/运行态。房主若要永久删除远端网络请用 DeleteHostNetwork。
func (m *Manager) RemoveNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	return m.removeNetworkCore(nid, EventNetworkRemoved)
}

// removeNetworkCore 移除本地网络档案并停止相关本地会话（调用方须持有 opMu）。
// evType 为 EventNetworkRemoved（仅本机移除）或 EventNetworkDeleted（房主显式永久删除成功）。
func (m *Manager) removeNetworkCore(nid protocol.NetworkID, evType EventType) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return m.closedErr()
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	// 删除档案（保持切片顺序）。
	m.cfg.Networks = append(append([]config.NetworkProfile(nil), m.cfg.Networks[:idx]...), m.cfg.Networks[idx+1:]...)
	nidStr := nid.String()
	delete(m.secrets.DeviceSeeds, nidStr)
	delete(m.secrets.InviteKeys, nidStr)
	delete(m.invitePending, nidStr)
	delete(m.pendingCreate, nid)
	m.state.clear(nidStr)
	delete(m.runtime, nid)
	cfgErr := m.store.saveConfig(m.cfg, m.opts.Now())
	secErr := m.store.saveSecrets(m.secrets)
	stateErr := m.store.saveState(m.state)
	var hostSess *session
	var memberSess *session
	addr := p.ServerAddress
	restartHost := false
	if p.Role == config.RoleHost {
		hostSess = m.hostSessions[addr]
		delete(m.hostSessions, addr)
		for i := range m.cfg.Networks {
			o := &m.cfg.Networks[i]
			if o.Role == config.RoleHost && o.ServerAddress == addr && o.Enabled && m.state.terminal(o.NetworkID.String()) == nil {
				restartHost = true
				break
			}
		}
	} else {
		memberSess = m.memberSessions[nid]
		delete(m.memberSessions, nid)
	}
	m.notifyLocked()
	msg := p.Name
	if evType == EventNetworkDeleted {
		msg = "网络已永久删除：" + p.Name
	}
	m.emitLocked(Event{Type: evType, NetworkID: nidStr, Message: msg})
	m.emitTrayIfChangedLocked()
	m.mu.Unlock()

	if memberSess != nil {
		memberSess.stop()
		memberSess.waitDone()
	}
	if hostSess != nil {
		hostSess.stop()
		hostSess.waitDone()
		if restartHost {
			m.ensureHostSession(addr)
		}
	}
	// 会话停止回调可能在移除后试图重写运行态；会话回调已忽略不存在的档案，这里再次清理残留。
	m.mu.Lock()
	delete(m.runtime, nid)
	m.mu.Unlock()
	if cfgErr != nil {
		return wrapError(ErrCodeInternal, "保存配置失败", true, cfgErr)
	}
	if secErr != nil {
		return wrapError(ErrCodeInternal, "保存密钥失败", true, secErr)
	}
	if stateErr != nil {
		return wrapError(ErrCodeInternal, "保存本地状态失败", true, stateErr)
	}
	return nil
}

// HostKeyHint 返回脱敏的建房密钥提示（如 "glhost_••••abcd"），绝不回显明文。
func hostKeyHintSafe(hp *config.HostProfile, key string) string {
	_ = hp
	if key == "" {
		return ""
	}
	if raw, err := protocol.ParseHostKey(key); err == nil {
		return hostKeyHint(protocol.FormatHostKey(raw))
	}
	return "glhost_••••"
}
