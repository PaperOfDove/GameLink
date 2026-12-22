package client

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// KickNotice 是踢出成员后应展示给房主的固定提示（§5.6 / §9.1）。
const KickNotice = "已将该设备移出网络并吊销其设备身份。注意：踢人只吊销该设备，不会让已泄露的邀请码失效；如需彻底阻断旧邀请码，请立即「更换邀请码」。"

// ServiceInput 是房主新增/更新服务的输入。ServiceID 为空表示新增并由客户端生成；
// 非空表示更新（不存在时以该 ID 新增）。
type ServiceInput struct {
	ServiceID    string `json:"service_id,omitempty"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"local_port"`
	ExternalPort int    `json:"external_port"`
}

// InviteResult 是生成/查询邀请码的结果。Code 含 256 位邀请密钥明文，仅应展示给房主本人。
type InviteResult struct {
	Code            string `json:"code"`
	NetworkID       string `json:"network_id"`
	ServerAddress   string `json:"server_address"`
	CertFingerprint string `json:"cert_fingerprint"`
	ExpiresAt       int64  `json:"expires_at"`
	NeverExpires    bool   `json:"never_expires"`
	Expired         bool   `json:"expired"` // 按本机时钟判断，仅作提示；服务端为权威
	UpdatedAt       int64  `json:"updated_at,omitempty"`
}

// KickResult 是踢出成员的结果：最新房间快照 + 固定提示语。
type KickResult struct {
	Room   protocol.RoomState `json:"room"`
	Notice string             `json:"notice"`
}

// InvitePreview 是导入前对邀请码文本的解码预览（不触网、不改本地状态）。
type InvitePreview struct {
	ServerAddress   string `json:"server_address"`
	CertFingerprint string `json:"cert_fingerprint"`
	NetworkID       string `json:"network_id"`
	ExpiresAt       int64  `json:"expires_at"`
	NeverExpires    bool   `json:"never_expires"`
	ExpiredLocally  bool   `json:"expired_locally"` // 本机时钟预检，仅提示；服务端为权威
	AlreadyImported bool   `json:"already_imported"`
	ExistingRole    string `json:"existing_role,omitempty"`
	Removed         bool   `json:"removed,omitempty"`
	NeedsInvite     bool   `json:"needs_invite,omitempty"`
	RoomClosed      bool   `json:"room_closed,omitempty"`
}

// ImportOptions 是导入邀请码的可选项。
type ImportOptions struct {
	DeviceName  string `json:"device_name,omitempty"`  // 展示给房主的设备名；空则沿用旧值或系统主机名
	NetworkName string `json:"network_name,omitempty"` // 本机显示的网络名；空则沿用旧值或默认「网络 xxxxxxxx」
}

// Manager 是客户端核心的门面：加载本地配置与密钥、管理房主/成员会话、提供 GUI/CLI 可调用的 API。
// 所有导出方法可并发调用，Close 之后除 Status/Statuses/HostInfo(s) 外均返回 CLOSED 错误。
type Manager struct {
	opts  Options
	store *localStore

	opMu    sync.Mutex // 串行化管理类操作（配置/密钥/房间管理）
	mu      sync.Mutex // 保护下方全部字段
	cfg     config.ClientConfig
	secrets config.ClientSecrets
	flags   localState

	closed         bool
	changeCh       chan struct{} // 任意状态变化时关闭并替换，用于唤醒 WaitReady
	runtime        map[protocol.NetworkID]*netRuntime
	hostSessions   map[string]*hostSession
	memberSessions map[protocol.NetworkID]*memberSession
	pendingTOFU    map[string]protocol.Fingerprint // 已探测、等待用户确认的服务器指纹（仅内存）
	subs           map[chan Event]struct{}
	wg             sync.WaitGroup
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
	flags, err := store.loadState()
	if err != nil {
		return nil, err
	}
	m := &Manager{
		opts:           opts,
		store:          store,
		cfg:            cfg,
		secrets:        secrets,
		flags:          flags,
		changeCh:       make(chan struct{}),
		runtime:        make(map[protocol.NetworkID]*netRuntime),
		hostSessions:   make(map[string]*hostSession),
		memberSessions: make(map[protocol.NetworkID]*memberSession),
		pendingTOFU:    make(map[string]protocol.Fingerprint),
		subs:           make(map[chan Event]struct{}),
	}
	if opts.AutoStart {
		m.StartEnabled()
	}
	return m, nil
}

// Close 停止全部会话与本地监听、关闭 QUIC 连接并释放订阅通道。可重复调用。
func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	memberSessions := make([]*memberSession, 0, len(m.memberSessions))
	for _, s := range m.memberSessions {
		memberSessions = append(memberSessions, s)
	}
	m.memberSessions = make(map[protocol.NetworkID]*memberSession)
	hostSessions := make([]*hostSession, 0, len(m.hostSessions))
	for _, s := range m.hostSessions {
		hostSessions = append(hostSessions, s)
	}
	m.hostSessions = make(map[string]*hostSession)
	for ch := range m.subs {
		delete(m.subs, ch)
		close(ch)
	}
	m.notifyLocked()
	m.mu.Unlock()

	for _, s := range memberSessions {
		s.stop()
	}
	for _, s := range hostSessions {
		s.shutdown()
	}
	m.wg.Wait()
	for _, s := range memberSessions {
		<-s.done
	}
	// 所有会话已停止：把运行态归零（保留“被移出/需邀请码/房间关闭”等终态错误展示）。
	m.mu.Lock()
	now := m.nowUnix()
	for nid, rt := range m.runtime {
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.listening = nil
		rt.listenErrs = nil
		if fl := m.flags.Networks[nid.String()]; fl == nil || !(fl.Removed || fl.RoomClosed || fl.NeedsInvite) {
			rt.state = StateStopped
			rt.errCode = ""
			rt.errMsg = ""
			rt.errCause = nil
		}
		rt.updatedAt = now
	}
	m.notifyLocked()
	m.mu.Unlock()
	return nil
}

// DataDir 返回数据目录。
func (m *Manager) DataDir() string { return m.store.Dir() }

// SecretStoreName 返回敏感字段存储后端："dpapi"（Windows）或 "file-test-fallback"（非 Windows 测试回退）。
func (m *Manager) SecretStoreName() string { return m.store.SecretStoreName() }

func (m *Manager) closedForSessions() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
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
	for hi := 0; hi < 256; hi++ {
		for lo := 1; lo <= 254; lo++ {
			cand := fmt.Sprintf("127.77.%d.%d", hi, lo)
			if _, ok := used[cand]; !ok {
				return cand, nil
			}
		}
	}
	return "", errors.New("client: loopback mapping pool 127.77.0.0/16 exhausted")
}

// resetRuntimeForConnect 在发起新的连接尝试前，同步把指定网络的运行态重置为“连接中”并清空
// 上一次失败/终态残留的全部错误字段与连接标志（F1）。调用方须保证此后才启动/唤醒连接循环。
func (m *Manager) resetRuntimeForConnect(nid protocol.NetworkID) {
	now := m.nowUnix()
	m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.state = StateConnecting
		rt.errCode = ""
		rt.errMsg = ""
		rt.errCause = nil
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.listening = nil
		rt.listenErrs = nil
		rt.updatedAt = now
	})
}

func (m *Manager) rtUpdate(nid protocol.NetworkID, evType EventType, fn func(rt *netRuntime)) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	rt := m.runtime[nid]
	if rt == nil {
		rt = &netRuntime{}
		m.runtime[nid] = rt
	}
	if fn != nil {
		fn(rt)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: evType, NetworkID: nid.String()})
	m.mu.Unlock()
}

// ---- 供各会话调用的内部辅助 ----

func (m *Manager) hostCredentials(addr string) (protocol.Fingerprint, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return protocol.Fingerprint{}, "", false
	}
	return hp.ServerFingerprint, m.secrets.HostKeyFor(addr), true
}

func (m *Manager) hostDesired(nid protocol.NetworkID) (string, []protocol.Service, protocol.InviteKey, *config.InviteProfile, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		return "", nil, protocol.InviteKey{}, nil, false
	}
	p := m.cfg.Networks[idx]
	svcs := make([]protocol.Service, 0, len(p.Services))
	for _, sp := range p.Services {
		svcs = append(svcs, sp.ToService())
	}
	var inv *config.InviteProfile
	if p.Invite != nil {
		v := *p.Invite
		inv = &v
	}
	return p.Name, svcs, m.secrets.InviteKeys[nid.String()], inv, true
}

func (m *Manager) localServiceByID(nid protocol.NetworkID, sid protocol.ServiceID) (protocol.Service, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		return protocol.Service{}, false
	}
	for _, sp := range m.cfg.Networks[idx].Services {
		if sp.ServiceID == sid {
			return sp.ToService(), true
		}
	}
	return protocol.Service{}, false
}

type memberConnectParams struct {
	nid         protocol.NetworkID
	serverAddr  string
	fingerprint protocol.Fingerprint
	inviteKey   protocol.InviteKey
	seed        protocol.DeviceSeed
	memberID    protocol.MemberID
	deviceName  string
	removed     bool
	handlers    controlHandlers
}

func (m *Manager) memberParams(nid protocol.NetworkID) (memberConnectParams, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember {
		return memberConnectParams{}, false
	}
	p := m.cfg.Networks[idx]
	nidStr := nid.String()
	return memberConnectParams{
		nid:         nid,
		serverAddr:  p.ServerAddress,
		fingerprint: p.ServerFingerprint,
		inviteKey:   m.secrets.InviteKeys[nidStr],
		seed:        m.secrets.DeviceSeeds[nidStr],
		memberID:    p.MemberID,
		deviceName:  p.DeviceName,
		removed:     m.flags.flagged(nidStr),
	}, true
}

// memberAuthOutcome 是一次成功认证的结果（连接 + 初始房间快照）。
type memberAuthOutcome struct {
	cc         *controlConn
	auth       protocol.MemberAuthData
	limits     protocol.Limits
	serverTime int64
	joined     bool
}

// establishMember 建立成员连接并完成认证：已有 member_id 时先 MEMBER_RESUME；
// 仅在未被移出且持有邀请密钥时，遇 MEMBER_NOT_FOUND / ROOM_NOT_FOUND 换新连接回退 MEMBER_JOIN。
func (m *Manager) establishMember(ctx context.Context, p memberConnectParams) (*memberAuthOutcome, *Error) {
	allowJoin := !p.inviteKey.IsZero() && !p.removed
	tryResume := !p.memberID.IsZero()
	// resumeTried 记录本次认证是否以“已有历史成员身份的 MEMBER_RESUME”开始；为 true 时，
	// 后续 MEMBER_JOIN 属于 RESUME 未找到后的自动回退（F2 的有界宽限仅适用于该路径）。
	resumeTried := tryResume
	for hop := 0; hop < 3; hop++ {
		if ctx.Err() != nil {
			return nil, asClientError(ctx.Err(), nil)
		}
		attemptCtx, cancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
		cc, sh, err := dialControl(attemptCtx, p.serverAddr, p.fingerprint, protocol.RoleMember, p.handlers)
		if err != nil {
			cancel()
			return nil, asClientError(err, ctx)
		}
		if tryResume {
			sig := protocol.SignMemberResume(p.seed.PrivateKey(), sh.Nonce, p.nid, p.memberID)
			data, rerr := callData[protocol.MemberAuthData](cc, attemptCtx, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
				NetworkID: p.nid,
				MemberID:  p.memberID,
				Signature: sig,
			})
			cancel()
			if rerr != nil {
				var apiErr *protocol.APIError
				if errors.As(rerr, &apiErr) {
					switch apiErr.Code {
					case protocol.CodeMemberNotFound, protocol.CodeRoomNotFound:
						// 认证失败响应后服务端会关闭本连接：换新连接，按规则决定是否回退 JOIN。
						cc.closeQuietly("resume fallback")
						if allowJoin {
							tryResume = false
							continue
						}
						if apiErr.Code == protocol.CodeRoomNotFound {
							return nil, &Error{Code: ErrCodeRoomClosed, Message: "房间不存在或已关闭，且本机没有可用邀请码；请联系房主获取新的邀请码", Terminal: true, Err: apiErr}
						}
						return nil, mapAPIError(apiErr)
					default:
						cc.closeQuietly("resume rejected")
						e := mapAPIError(apiErr)
						switch apiErr.Code {
						case protocol.CodeUnauthorized:
							e.Terminal = true
							e.Message = "设备身份恢复失败（UNAUTHORIZED）"
						case protocol.CodeDeviceRevoked:
							e.Message = "该设备已被房主移出；需房主更换邀请码后重新导入新邀请码才能再次加入"
						case protocol.CodeRateLimited:
							e.Terminal = false
						}
						return nil, e
					}
				}
				cc.closeQuietly("resume error")
				return nil, asClientError(rerr, ctx)
			}
			return &memberAuthOutcome{cc: cc, auth: data, limits: sh.Limits, serverTime: sh.ServerTime}, nil
		}
		// MEMBER_JOIN
		data, jerr := callData[protocol.MemberAuthData](cc, attemptCtx, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID:       p.nid,
			InviteKey:       p.inviteKey,
			DevicePublicKey: p.seed.PublicKey(),
			DeviceName:      p.deviceName,
		})
		cancel()
		if jerr != nil {
			var apiErr *protocol.APIError
			if errors.As(jerr, &apiErr) {
				cc.closeQuietly("join rejected")
				e := mapMemberJoinAPIError(apiErr)
				if apiErr.Code == protocol.CodeInviteInvalid && resumeTried && !p.removed {
					// 自动恢复路径：无状态服务端重启后房间已由房主 ROOM_OPEN 重建，但房主尚未用
					// 同一邀请码完成 INVITE_SET 的短暂窗口。标记后由会话循环在有限宽限内重试；
					// 错误本身仍为终态（首次 ImportInvite 直接返回、立即失败，语义不变）。
					e.fromResumeFallback = true
				}
				return nil, e
			}
			cc.closeQuietly("join error")
			return nil, asClientError(jerr, ctx)
		}
		return &memberAuthOutcome{cc: cc, auth: data, limits: sh.Limits, serverTime: sh.ServerTime, joined: true}, nil
	}
	return nil, newError(ErrCodeInternal, "认证流程未能完成", true)
}

// mapMemberJoinAPIError 映射 MEMBER_JOIN 的错误。ROOM_NOT_FOUND 视为可重试：
// 服务端无状态重启后房间要等房主重连重建，成员持有效邀请码应持续重试直到房间恢复；
// 房间被永久关闭时通常先收到 ConnErrRoomClosed，或随后因邀请码被更换而得到 INVITE_INVALID（终态）。
func mapMemberJoinAPIError(apiErr *protocol.APIError) *Error {
	switch apiErr.Code {
	case protocol.CodeRoomNotFound:
		return &Error{Code: protocol.CodeRoomNotFound, Message: "房间暂不存在（可能已被房主关闭，或正在等待房主重连恢复），将自动重试", Terminal: false, Err: apiErr}
	case protocol.CodeInviteExpired:
		return &Error{Code: protocol.CodeInviteExpired, Message: apiErrorText(protocol.CodeInviteExpired), Terminal: true, Err: apiErr}
	case protocol.CodeInviteInvalid:
		return &Error{Code: protocol.CodeInviteInvalid, Message: apiErrorText(protocol.CodeInviteInvalid), Terminal: true, Err: apiErr}
	case protocol.CodeDeviceRevoked:
		return &Error{Code: protocol.CodeDeviceRevoked, Message: "该设备已被房主移出；需房主更换邀请码后重新导入新邀请码才能再次加入", Terminal: true, Err: apiErr}
	case protocol.CodeMemberLimit:
		return &Error{Code: protocol.CodeMemberLimit, Message: apiErrorText(protocol.CodeMemberLimit), Terminal: true, Err: apiErr}
	case protocol.CodeBadRequest:
		return &Error{Code: protocol.CodeBadRequest, Message: "加入请求被服务端拒绝（请检查设备名称等参数）", Terminal: true, Err: apiErr}
	default:
		return mapAPIError(apiErr)
	}
}

// onMemberAuthSuccess 在成员认证成功后持久化新的 member_id 并清除本地失效标志。
func (m *Manager) onMemberAuthSuccess(nid protocol.NetworkID, memberID protocol.MemberID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember {
		return
	}
	cfgChanged := false
	if m.cfg.Networks[idx].MemberID != memberID {
		m.cfg.Networks[idx].MemberID = memberID
		cfgChanged = true
	}
	nidStr := nid.String()
	flagsChanged := false
	if m.flags.Networks[nidStr] != nil {
		delete(m.flags.Networks, nidStr)
		flagsChanged = true
	}
	if flagsChanged {
		_ = m.store.saveState(m.flags)
	}
	if cfgChanged {
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
}

// diffServices 返回旧快照相比新快照中“被修改或删除”的服务 ID（新增服务不包含在内）。
func diffServices(oldSvcs, newSvcs []protocol.Service) []protocol.ServiceID {
	if len(oldSvcs) == 0 {
		return nil
	}
	oldByID := make(map[protocol.ServiceID]protocol.Service, len(oldSvcs))
	for _, s := range oldSvcs {
		oldByID[s.ServiceID] = s
	}
	newByID := make(map[protocol.ServiceID]struct{}, len(newSvcs))
	var out []protocol.ServiceID
	for _, s := range newSvcs {
		newByID[s.ServiceID] = struct{}{}
		if o, ok := oldByID[s.ServiceID]; ok && o != s {
			out = append(out, s.ServiceID)
		}
	}
	for _, o := range oldSvcs {
		if _, ok := newByID[o.ServiceID]; !ok {
			out = append(out, o.ServiceID)
		}
	}
	return out
}

// hostApplyRoom 把房主视角的房间快照按 revision 应用到运行态（reset=true 用于新连接的 ROOM_OPEN 响应）。
// 返回被修改/删除（需要回收 UDP flow）的服务 ID。
func (m *Manager) hostApplyRoom(nid protocol.NetworkID, room protocol.RoomState, reset bool) []protocol.ServiceID {
	if room.NetworkID != nid {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	rt := m.runtime[nid]
	if rt == nil {
		return nil
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		return nil
	}
	if !reset && rt.hasSnapshot && room.Revision <= rt.appliedRevision {
		return nil
	}
	var drop []protocol.ServiceID
	if rt.hasSnapshot {
		drop = diffServices(rt.snapshot.Services, room.Services)
	}
	rt.hasSnapshot = true
	rt.snapshot = freshSnapshot(room)
	rt.appliedRevision = room.Revision
	rt.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventRoom, NetworkID: nid.String()})
	return drop
}

// memberApplyRoom 把成员视角的事件快照按 revision 应用到运行态；只接受更高修订。
func (m *Manager) memberApplyRoom(nid protocol.NetworkID, room protocol.RoomState) bool {
	if room.NetworkID != nid {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	rt := m.runtime[nid]
	if rt == nil || !rt.connected {
		return false
	}
	if rt.hasSnapshot && room.Revision <= rt.appliedRevision {
		return false
	}
	rt.hasSnapshot = true
	rt.snapshot = freshSnapshot(room)
	rt.appliedRevision = room.Revision
	rt.hostOnline = rt.connected && room.HostOnline
	rt.updatedAt = m.nowUnix()
	m.notifyLocked()
	m.emitLocked(Event{Type: EventRoom, NetworkID: nid.String()})
	return true
}

// ---- 房主：服务器与首次指纹确认 ----

// AddHostServer 登记（或更新）房主服务器地址与建房密钥。地址按 NormalizeServerAddress 规范化
// （可省略端口，默认 443）；建房密钥经 ParseHostKey 校验后以规范形式存入加密密钥存储。
// 不发起网络连接、不改变既有指纹；返回含脱敏密钥提示的 HostInfo。
func (m *Manager) AddHostServer(rawAddress, hostKey string) (HostInfo, error) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		return HostInfo{}, wrapError(ErrCodeInvalidHostKey, "建房密钥格式不正确（应为 glhost_ 开头的长密钥）", true, err)
	}
	canonical := protocol.FormatHostKey(raw)
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return HostInfo{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	if m.hostProfileLocked(addr) == nil {
		m.cfg.Hosts = append(m.cfg.Hosts, config.HostProfile{ServerAddress: addr, CreatedAt: m.nowUnix()})
	}
	if m.secrets.HostKeys == nil {
		m.secrets.HostKeys = map[string]string{}
	}
	if m.secrets.HostKeys[addr] != canonical {
		m.secrets.HostKeys[addr] = canonical
		if err := m.store.saveSecrets(m.secrets); err != nil {
			return HostInfo{}, wrapError(ErrCodeInternal, "保存建房密钥失败", true, err)
		}
	}
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		return HostInfo{}, wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	info := m.hostInfoLocked(addr)
	for i := range m.cfg.Networks {
		if m.cfg.Networks[i].Role == config.RoleHost && m.cfg.Networks[i].ServerAddress == addr {
			m.emitLocked(Event{Type: EventStatus, NetworkID: m.cfg.Networks[i].NetworkID.String()})
		}
	}
	return info, nil
}

// RenameHostServer 设置房主服务器的备注名（空串表示清除）。
func (m *Manager) RenameHostServer(rawAddress, remarkName string) error {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确", true, err)
	}
	if remarkName != "" && !protocol.ValidName(remarkName) {
		return newError(ErrCodeInvalidArgument, "备注名不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return newError(ErrCodeHostNotFound, "未找到该房主服务器配置", true)
	}
	if hp.ServerName == remarkName {
		return nil
	}
	hp.ServerName = remarkName
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		return wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	for i := range m.cfg.Networks {
		if m.cfg.Networks[i].Role == config.RoleHost && m.cfg.Networks[i].ServerAddress == addr {
			m.emitLocked(Event{Type: EventStatus, NetworkID: m.cfg.Networks[i].NetworkID.String()})
		}
	}
	return nil
}

// RemoveHostServer 删除一个未被任何房主网络引用的服务器档案：移除 HostProfile、
// 清除加密存储中的建房密钥与该地址的待确认指纹。仍有 RoleHost 网络引用该服务器时拒绝（HOST_IN_USE），
// 不存在时返回 HOST_NOT_FOUND；成功后 HostInfo 不再返回该服务器。
func (m *Manager) RemoveHostServer(rawAddress string) error {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := -1
	for i := range m.cfg.Hosts {
		if m.cfg.Hosts[i].ServerAddress == addr {
			idx = i
			break
		}
	}
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeHostNotFound, "未找到该房主服务器配置", true)
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == addr {
			m.mu.Unlock()
			return newError(ErrCodeHostInUse, "仍有房主网络「"+n.Name+"」引用该服务器，无法删除；请先移除相关网络", true)
		}
	}
	origHosts := append([]config.HostProfile(nil), m.cfg.Hosts...)
	m.cfg.Hosts = append(append([]config.HostProfile(nil), origHosts[:idx]...), origHosts[idx+1:]...)
	oldKey, hadKey := "", false
	if m.secrets.HostKeys != nil {
		oldKey, hadKey = m.secrets.HostKeys[addr]
		if hadKey {
			delete(m.secrets.HostKeys, addr)
		}
	}
	oldPending, hadPending := m.pendingTOFU[addr]
	delete(m.pendingTOFU, addr)
	hs := m.hostSessions[addr]
	delete(m.hostSessions, addr)

	var secretsErr, cfgErr error
	if hadKey {
		secretsErr = m.store.saveSecrets(m.secrets)
	}
	if secretsErr == nil {
		cfgErr = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if secretsErr != nil || cfgErr != nil {
		// 回滚内存状态（原子写失败时磁盘文件保持原样或仅密钥文件已更新，需恢复）。
		m.cfg.Hosts = origHosts
		if hadKey {
			if m.secrets.HostKeys == nil {
				m.secrets.HostKeys = map[string]string{}
			}
			m.secrets.HostKeys[addr] = oldKey
		}
		if hadPending {
			m.pendingTOFU[addr] = oldPending
		}
		if hs != nil {
			m.hostSessions[addr] = hs
		}
		if secretsErr == nil {
			_ = m.store.saveSecrets(m.secrets)
		}
		m.mu.Unlock()
		if secretsErr != nil {
			return wrapError(ErrCodeInternal, "保存密钥失败", true, secretsErr)
		}
		return wrapError(ErrCodeInternal, "保存配置失败", true, cfgErr)
	}
	m.notifyLocked()
	m.mu.Unlock()
	if hs != nil {
		hs.shutdown()
	}
	return nil
}

// ChangeHostServerAddress 把未启用/未被引用的房主服务器档案迁移到新地址：移动 HostProfile
// （含已固定指纹与备注名）与加密存储中的建房密钥；旧地址的待确认 TOFU 指纹不随迁移
// （新地址对应不同服务器证书，必须重新 Probe + Confirm）。仍有 RoleHost 网络引用旧地址时拒绝
// （HOST_IN_USE）；新地址已有房主服务器档案时拒绝（HOST_EXISTS）；新旧规范化后相同则幂等返回当前 HostInfo。
func (m *Manager) ChangeHostServerAddress(oldRaw, newRaw string) (HostInfo, error) {
	oldAddr, err := protocol.NormalizeServerAddress(oldRaw, 0)
	if err != nil {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "原服务器地址格式不正确", true, err)
	}
	newAddr, err := protocol.NormalizeServerAddress(newRaw, 0)
	if err != nil {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "新服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return HostInfo{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	hp := m.hostProfileLocked(oldAddr)
	if hp == nil {
		m.mu.Unlock()
		return HostInfo{}, newError(ErrCodeHostNotFound, "未找到原服务器配置", true)
	}
	if oldAddr == newAddr {
		info := m.hostInfoLocked(oldAddr)
		m.mu.Unlock()
		return info, nil
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == oldAddr {
			m.mu.Unlock()
			return HostInfo{}, newError(ErrCodeHostInUse, "仍有房主网络「"+n.Name+"」引用该服务器，无法修改地址；请先移除相关网络", true)
		}
	}
	if m.hostProfileLocked(newAddr) != nil {
		m.mu.Unlock()
		return HostInfo{}, newError(ErrCodeHostExists, "目标服务器地址已存在，无法修改", true)
	}
	origHosts := append([]config.HostProfile(nil), m.cfg.Hosts...)
	oldPending, hadPending := m.pendingTOFU[oldAddr]
	var oldKey, staleNewKey string
	var hadOldKey, hadStaleNewKey bool
	if m.secrets.HostKeys != nil {
		oldKey, hadOldKey = m.secrets.HostKeys[oldAddr]
		staleNewKey, hadStaleNewKey = m.secrets.HostKeys[newAddr]
	}
	hp.ServerAddress = newAddr
	delete(m.pendingTOFU, oldAddr)
	if m.secrets.HostKeys == nil {
		m.secrets.HostKeys = map[string]string{}
	}
	if hadOldKey {
		delete(m.secrets.HostKeys, oldAddr)
		m.secrets.HostKeys[newAddr] = oldKey
	} else {
		delete(m.secrets.HostKeys, newAddr)
	}
	var secretsErr, cfgErr error
	if hadOldKey || hadStaleNewKey {
		secretsErr = m.store.saveSecrets(m.secrets)
	}
	if secretsErr == nil {
		cfgErr = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if secretsErr != nil || cfgErr != nil {
		// 回滚
		m.cfg.Hosts = origHosts
		if m.secrets.HostKeys == nil {
			m.secrets.HostKeys = map[string]string{}
		}
		if hadOldKey {
			m.secrets.HostKeys[oldAddr] = oldKey
		} else {
			delete(m.secrets.HostKeys, oldAddr)
		}
		if hadStaleNewKey {
			m.secrets.HostKeys[newAddr] = staleNewKey
		} else {
			delete(m.secrets.HostKeys, newAddr)
		}
		if hadPending {
			m.pendingTOFU[oldAddr] = oldPending
		}
		if secretsErr == nil {
			_ = m.store.saveSecrets(m.secrets)
		}
		m.mu.Unlock()
		if secretsErr != nil {
			return HostInfo{}, wrapError(ErrCodeInternal, "保存密钥失败", true, secretsErr)
		}
		return HostInfo{}, wrapError(ErrCodeInternal, "保存配置失败", true, cfgErr)
	}
	hs := m.hostSessions[oldAddr]
	delete(m.hostSessions, oldAddr)
	m.notifyLocked()
	info := m.hostInfoLocked(newAddr)
	m.mu.Unlock()
	if hs != nil {
		hs.shutdown()
	}
	return info, nil
}

// ProbeHostFingerprint 执行一次仅握手的 TOFU 探测：不打开流、不发送任何帧或凭据，
// 返回观察到的服务端证书指纹并暂存为“待确认”。用户须将其与服务端 init 输出核对后，
// 调用 ConfirmHostFingerprint 才会固定。
func (m *Manager) ProbeHostFingerprint(ctx context.Context, rawAddress string) (protocol.Fingerprint, error) {
	var zero protocol.Fingerprint
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return zero, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确", true, err)
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return zero, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	attemptCtx, cancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
	defer cancel()
	fp, err := probeTLSFingerprint(attemptCtx, addr)
	if err != nil {
		return zero, asClientError(err, ctx)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return zero, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	m.pendingTOFU[addr] = fp
	m.notifyLocked()
	m.mu.Unlock()
	return fp, nil
}

// PendingHostFingerprint 返回已探测但尚未确认的指纹（仅保存在内存中）。
func (m *Manager) PendingHostFingerprint(rawAddress string) (protocol.Fingerprint, bool) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return protocol.Fingerprint{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	fp, ok := m.pendingTOFU[addr]
	return fp, ok
}

// ConfirmHostFingerprint 由用户确认指纹后将其固定到 HostProfile 与对应房主网络档案。
// observed 必须与最近一次 ProbeHostFingerprint 的结果完全一致；若已固定过不同指纹则拒绝（绝不静默替换）。
func (m *Manager) ConfirmHostFingerprint(rawAddress string, observed protocol.Fingerprint) error {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确", true, err)
	}
	if observed.IsZero() {
		return newError(ErrCodeInvalidArgument, "指纹不能为零值", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	pending, ok := m.pendingTOFU[addr]
	if !ok {
		return newError(ErrCodeFingerprintUnavailable, "尚未探测该服务器的指纹，请先执行指纹探测", true)
	}
	if pending != observed {
		return newError(ErrCodeFingerprintMismatch, "确认的指纹与最近一次探测结果不一致，请重新探测并与服务端 init 输出核对", true)
	}
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return newError(ErrCodeHostNotFound, "未找到该房主服务器配置，请先添加服务器", true)
	}
	if !hp.ServerFingerprint.IsZero() && hp.ServerFingerprint != observed {
		return newError(ErrCodeFingerprintMismatch, "服务器证书指纹与已固定值不一致（可能存在中间人攻击，或服务器已重装）；已拒绝更换指纹", true)
	}
	hp.ServerFingerprint = observed
	for i := range m.cfg.Networks {
		n := &m.cfg.Networks[i]
		if n.Role == config.RoleHost && n.ServerAddress == addr && n.ServerFingerprint != observed {
			n.ServerFingerprint = observed
		}
	}
	delete(m.pendingTOFU, addr)
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		return wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	for i := range m.cfg.Networks {
		if m.cfg.Networks[i].Role == config.RoleHost && m.cfg.Networks[i].ServerAddress == addr {
			m.emitLocked(Event{Type: EventStatus, NetworkID: m.cfg.Networks[i].NetworkID.String()})
		}
	}
	return nil
}

// CreateHostNetwork 在已固定指纹的房主服务器下创建新的网络档案（随机 network_id、唯一 127.77.x.y、
// RoleHost），初始为未连接状态。
func (m *Manager) CreateHostNetwork(rawAddress, name string) (config.NetworkProfile, error) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil {
		return config.NetworkProfile{}, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确", true, err)
	}
	if !protocol.ValidName(name) {
		return config.NetworkProfile{}, newError(ErrCodeInvalidArgument, "网络名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return config.NetworkProfile{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return config.NetworkProfile{}, newError(ErrCodeHostNotFound, "未找到该房主服务器配置，请先添加服务器", true)
	}
	if hp.ServerFingerprint.IsZero() {
		return config.NetworkProfile{}, newError(ErrCodeFingerprintNotConfirmed, "尚未完成服务器指纹确认，请先探测并确认指纹", true)
	}
	if m.secrets.HostKeyFor(addr) == "" {
		return config.NetworkProfile{}, newError(ErrCodeInvalidHostKey, "该服务器尚未配置建房密钥", true)
	}
	nid, err := m.newNetworkIDLocked()
	if err != nil {
		return config.NetworkProfile{}, wrapError(ErrCodeInternal, "生成 network_id 失败", true, err)
	}
	loopback, err := m.allocateLoopbackLocked()
	if err != nil {
		return config.NetworkProfile{}, wrapError(ErrCodeInternal, "分配回环映射地址失败", true, err)
	}
	p := config.NetworkProfile{
		NetworkID:         nid,
		Name:              name,
		Role:              config.RoleHost,
		ServerAddress:     addr,
		ServerFingerprint: hp.ServerFingerprint,
		LoopbackIP:        loopback,
		Enabled:           true,
		CreatedAt:         m.nowUnix(),
	}
	m.cfg.Networks = append(m.cfg.Networks, p)
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.cfg.Networks = m.cfg.Networks[:len(m.cfg.Networks)-1]
		return config.NetworkProfile{}, wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	return cloneNetwork(p), nil
}

// ---- 会话启动/停止 ----

func terminalFlagCode(f *networkFlags) string {
	switch {
	case f.Removed:
		if f.RemovedReason != "" {
			return f.RemovedReason
		}
		return ErrCodeDeviceRevoked
	case f.RoomClosed:
		return ErrCodeRoomClosed
	case f.NeedsInvite:
		if f.NeedsInviteReason != "" {
			return f.NeedsInviteReason
		}
		return protocol.CodeInviteExpired
	}
	return ""
}

func terminalFlagMessage(f *networkFlags) string {
	switch {
	case f.Removed:
		return "你已被房主移出该网络，已停止自动重连；请联系房主获取新的邀请码后重新导入"
	case f.RoomClosed:
		return "房主已关闭房间，已停止自动重连；如需再次加入请联系房主获取新的邀请码"
	case f.NeedsInvite:
		if f.NeedsInviteReason == protocol.CodeInviteExpired {
			return "邀请码已过期，无法加入；请联系房主获取新的邀请码"
		}
		return "邀请码已失效（可能已被房主更换）；请联系房主获取新的邀请码"
	}
	return ""
}

// StartNetwork 启动（或恢复）指定网络的会话，非阻塞；用 WaitReady/ConnectNetwork 等待就绪。
// 对本地已标记“被移出/房间关闭/需新邀请码”的成员网络直接返回终态错误（需重新导入邀请码）。
func (m *Manager) StartNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确（应为 32 位十六进制）", true, err)
	}
	m.opMu.Lock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		m.opMu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		m.opMu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	var hs *hostSession
	var ms *memberSession
	if p.Role == config.RoleMember {
		if fl := m.flags.Networks[nid.String()]; fl != nil && (fl.Removed || fl.RoomClosed || fl.NeedsInvite) {
			code, msg := terminalFlagCode(fl), terminalFlagMessage(fl)
			rt := m.runtime[nid]
			if rt == nil {
				rt = &netRuntime{}
				m.runtime[nid] = rt
			}
			rt.state = StateError
			rt.errCode = code
			rt.errMsg = msg
			rt.errCause = nil
			rt.connected = false
			rt.online = false
			rt.hostOnline = false
			rt.listening = nil
			rt.listenErrs = nil
			rt.updatedAt = m.nowUnix()
			m.notifyLocked()
			m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
			m.mu.Unlock()
			m.opMu.Unlock()
			return &Error{Code: code, Message: msg, Terminal: true}
		}
	} else {
		hp := m.hostProfileLocked(p.ServerAddress)
		if hp == nil {
			m.mu.Unlock()
			m.opMu.Unlock()
			return newError(ErrCodeHostNotFound, "未找到对应的房主服务器配置", true)
		}
		if hp.ServerFingerprint.IsZero() {
			m.mu.Unlock()
			m.opMu.Unlock()
			return newError(ErrCodeFingerprintNotConfirmed, "尚未完成服务器指纹确认，请先核对并固定服务器指纹", true)
		}
		if m.secrets.HostKeyFor(p.ServerAddress) == "" {
			m.mu.Unlock()
			m.opMu.Unlock()
			return newError(ErrCodeInvalidHostKey, "尚未配置建房密钥", true)
		}
	}
	if !p.Enabled {
		m.cfg.Networks[idx].Enabled = true
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	if p.Role == config.RoleHost {
		hs = m.hostSessions[p.ServerAddress]
		if hs == nil {
			hs = newHostSession(m, p.ServerAddress)
			m.hostSessions[p.ServerAddress] = hs
		}
	} else {
		ms = m.memberSessions[nid]
		if ms == nil {
			ip, perr := netip.ParseAddr(p.LoopbackIP)
			if perr != nil || !protocol.IsMappingIP(ip) {
				m.mu.Unlock()
				m.opMu.Unlock()
				return newError(ErrCodeInvalidArgument, "网络档案的 loopback_ip 不在 127.77.0.0/16 内", true)
			}
			// 新建成员会话：在同一次临界区内同步重置运行态，避免 WaitReady 在新会话循环
			// 尚未调度前读到上一次失败残留的终态错误/错误链。
			now := m.nowUnix()
			rt := m.runtime[nid]
			if rt == nil {
				rt = &netRuntime{}
				m.runtime[nid] = rt
			}
			rt.state = StateConnecting
			rt.errCode = ""
			rt.errMsg = ""
			rt.errCause = nil
			rt.connected = false
			rt.online = false
			rt.hostOnline = false
			rt.listening = nil
			rt.listenErrs = nil
			rt.updatedAt = now
			m.notifyLocked()
			m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
			ms = newMemberSession(m, nid, ip, nil)
			m.memberSessions[nid] = ms
			ms.start()
		}
	}
	m.notifyLocked()
	m.mu.Unlock()
	m.opMu.Unlock()
	if hs != nil {
		hs.addNetwork(nid)
	}
	return nil
}

// ConnectNetwork 启动网络并阻塞等待其进入 online 状态（或返回终态错误/ctx 结束）。
func (m *Manager) ConnectNetwork(ctx context.Context, networkID string) error {
	if err := m.StartNetwork(networkID); err != nil {
		return err
	}
	return m.WaitReady(ctx, networkID)
}

// WaitReady 等待指定网络进入 online；进入 error 时返回终态 *Error；ctx 到期返回 TIMEOUT/CANCELED。
func (m *Manager) WaitReady(ctx context.Context, networkID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	for {
		m.mu.Lock()
		st, ok := m.statusLocked(nid)
		ch := m.changeCh
		closed := m.closed
		var cause error
		if rt := m.runtime[nid]; rt != nil {
			cause = rt.errCause
		}
		m.mu.Unlock()
		if !ok {
			return newError(ErrCodeNetworkNotFound, "网络不存在", true)
		}
		if closed {
			return newError(ErrCodeClosed, "客户端已关闭", true)
		}
		switch st.State {
		case StateOnline:
			return nil
		case StateError:
			return &Error{Code: st.ErrorCode, Message: st.ErrorMessage, Terminal: true, Err: cause}
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return wrapError(ErrCodeTimeout, "等待网络就绪超时", false, ctx.Err())
			}
			return wrapError(ErrCodeCanceled, "等待网络就绪已取消", false, ctx.Err())
		case <-ch:
		}
	}
}

// StartEnabled 启动全部 Enabled 且未被标记失效的网络（后台运行，不阻塞）。
func (m *Manager) StartEnabled() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	var ids []string
	for _, p := range m.cfg.Networks {
		if !p.Enabled {
			continue
		}
		if p.Role == config.RoleMember && m.flags.flagged(p.NetworkID.String()) {
			continue
		}
		ids = append(ids, p.NetworkID.String())
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.StartNetwork(id)
	}
}

// StopNetwork 停止指定网络的会话（设 Enabled=false 并释放本地监听/连接）。房间在服务端的保留。
func (m *Manager) StopNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.opMu.Lock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		m.opMu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		m.opMu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Enabled {
		m.cfg.Networks[idx].Enabled = false
		_ = m.store.saveConfig(m.cfg, m.opts.Now())
	}
	var hs *hostSession
	var ms *memberSession
	if p.Role == config.RoleHost {
		hs = m.hostSessions[p.ServerAddress]
	} else {
		ms = m.memberSessions[nid]
		if ms != nil {
			delete(m.memberSessions, nid)
		}
	}
	m.notifyLocked()
	m.mu.Unlock()
	m.opMu.Unlock()

	if hs != nil {
		hs.removeNetwork(nid)
	}
	if ms != nil {
		ms.stop()
		<-ms.done
	}
	m.rtUpdate(nid, EventStatus, func(rt *netRuntime) {
		rt.state = StateStopped
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.errCode = ""
		rt.errMsg = ""
		rt.errCause = nil
		rt.listening = nil
		rt.listenErrs = nil
		rt.updatedAt = m.nowUnix()
	})
	return nil
}

// RemoveNetwork 停止并删除一个本地网络档案及其密钥（邀请密钥、设备种子）与本地标志。
// 若房主网络当前在线，会尽力先发送 ROOM_CLOSE 删除服务端房间并作废邀请码（失败不阻塞删除）。
func (m *Manager) RemoveNetwork(networkID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	var hs *hostSession
	var ms *memberSession
	if p.Role == config.RoleHost {
		hs = m.hostSessions[p.ServerAddress]
	} else {
		ms = m.memberSessions[nid]
		if ms != nil {
			delete(m.memberSessions, nid)
		}
	}
	m.notifyLocked()
	m.mu.Unlock()

	if ms != nil {
		ms.stop()
		<-ms.done
	}
	if hs != nil {
		if cc, online := hs.onlineConn(nid); online {
			cctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _ = callData[protocol.RoomCloseData](cc, cctx, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: nid})
			cancel()
		}
		hs.removeNetwork(nid)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if idx := m.networkIndexLocked(nid); idx >= 0 {
		m.cfg.Networks = append(m.cfg.Networks[:idx], m.cfg.Networks[idx+1:]...)
	}
	nidStr := nid.String()
	if m.secrets.InviteKeys != nil {
		delete(m.secrets.InviteKeys, nidStr)
	}
	if m.secrets.DeviceSeeds != nil {
		delete(m.secrets.DeviceSeeds, nidStr)
	}
	delete(m.flags.Networks, nidStr)
	delete(m.runtime, nid)
	_ = m.store.saveSecrets(m.secrets)
	_ = m.store.saveState(m.flags)
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		return wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
	return nil
}

// disconnectHostSession 返回服务器地址对应的当前房主会话（可能为 nil）。
func (m *Manager) hostSessionFor(addr string) *hostSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hostSessions[addr]
}

func (m *Manager) memberSessionFor(nid protocol.NetworkID) *memberSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.memberSessions[nid]
}

// ---- 房主：服务管理 ----

// SetService 新增或更新房主网络的服务声明（local_port 为房主本机 127.0.0.1 目标端口，
// external_port 为成员侧对外端口）。校验名称/协议/端口与本网络内 (protocol, external_port) 唯一性；
// 若该网络当前在线，先向服务端 SERVICE_SET，成功后更新本地档案（服务端错误如 PORT_CONFLICT/SERVICE_LIMIT
// 会原样返回且不修改本地）；离线时仅保存本地，连接后由对账同步。
func (m *Manager) SetService(networkID string, in ServiceInput) (config.ServiceProfile, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return config.ServiceProfile{}, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	name := in.Name
	if !protocol.ValidName(name) {
		return config.ServiceProfile{}, newError(ErrCodeInvalidArgument, "服务名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	if !protocol.ValidProtocol(in.Protocol) {
		return config.ServiceProfile{}, newError(ErrCodeInvalidArgument, "协议必须为 \"tcp\" 或 \"udp\"", true)
	}
	if !protocol.ValidPort(in.LocalPort) {
		return config.ServiceProfile{}, newError(ErrCodeInvalidArgument, "本地目标端口必须在 1..65535 之间", true)
	}
	if !protocol.ValidPort(in.ExternalPort) {
		return config.ServiceProfile{}, newError(ErrCodeInvalidArgument, "对外端口必须在 1..65535 之间", true)
	}
	var sp config.ServiceProfile
	sp.Name, sp.Protocol, sp.LocalPort, sp.ExternalPort = name, in.Protocol, in.LocalPort, in.ExternalPort
	if strings.TrimSpace(in.ServiceID) != "" {
		sid, perr := protocol.ParseServiceID(strings.TrimSpace(in.ServiceID))
		if perr != nil {
			return config.ServiceProfile{}, wrapError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true, perr)
		}
		sp.ServiceID = sid
	} else {
		var sid protocol.ServiceID
		for i := 0; i < 8; i++ {
			sid, err = protocol.NewServiceID()
			if err == nil && !sid.IsZero() {
				break
			}
		}
		if sid.IsZero() {
			return config.ServiceProfile{}, newError(ErrCodeInternal, "生成 service_id 失败", true)
		}
		sp.ServiceID = sid
	}
	if err := sp.Validate(); err != nil {
		return config.ServiceProfile{}, wrapError(ErrCodeInvalidArgument, "服务声明不合法", true, err)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return config.ServiceProfile{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return config.ServiceProfile{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := m.cfg.Networks[idx]
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return config.ServiceProfile{}, newError(ErrCodeNotHost, "只有房主可以声明服务；成员网络的服务来自房间快照", true)
	}
	oldSP := config.ServiceProfile{}
	existed := false
	for _, other := range p.Services {
		if other.ServiceID == sp.ServiceID {
			oldSP = other
			existed = true
			continue
		}
		if other.Protocol == sp.Protocol && other.ExternalPort == sp.ExternalPort {
			otherName := other.Name
			m.mu.Unlock()
			return config.ServiceProfile{}, &Error{Code: protocol.CodePortConflict, Message: "对外端口 " + strconv.Itoa(sp.ExternalPort) + "（" + sp.Protocol + "）已被本网络的服务「" + otherName + "」占用", Terminal: true}
		}
	}
	if !existed && len(p.Services) >= protocol.HardMaxServicesPerRoom {
		m.mu.Unlock()
		return config.ServiceProfile{}, &Error{Code: protocol.CodeServiceLimit, Message: apiErrorText(protocol.CodeServiceLimit), Terminal: true}
	}
	changed := !existed || oldSP != sp
	services := make([]config.ServiceProfile, 0, len(p.Services)+1)
	for _, s := range p.Services {
		if s.ServiceID == sp.ServiceID {
			continue
		}
		services = append(services, s)
	}
	services = append(services, sp)
	serverAddr := p.ServerAddress
	hs := m.hostSessions[serverAddr]
	m.mu.Unlock()

	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	}
	if cc != nil {
		cctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
		data, cerr := callData[protocol.RoomData](cc, cctx, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: nid, Service: sp.ToService()})
		cancel()
		if cerr != nil {
			ce := asClientError(cerr, nil)
			if ce.Code == ErrCodeConnectionLost || ce.Code == ErrCodeNetwork {
				// 连接抖动导致未送达：本地未修改，调用方可重试
				ce.Terminal = false
			}
			return config.ServiceProfile{}, ce
		}
		dropIDs := m.hostApplyRoom(nid, data.Room, false)
		if changed {
			hs.dropUDPServices(nid, append(dropIDs, sp.ServiceID))
		}
	}

	m.mu.Lock()
	idx = m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		m.mu.Unlock()
		return config.ServiceProfile{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	m.cfg.Networks[idx].Services = services
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.mu.Unlock()
		return config.ServiceProfile{}, wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventRoom, NetworkID: nid.String()})
	m.mu.Unlock()
	return sp, nil
}

// DeleteService 删除房主网络的一个服务声明。在线时先 SERVICE_DELETE（服务端 SERVICE_NOT_FOUND 视为已删除），
// 然后更新本地档案；离线时仅更新本地，连接后对账会删除服务端残留服务。
func (m *Manager) DeleteService(networkID, serviceID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	sid, err := protocol.ParseServiceID(strings.TrimSpace(serviceID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "service_id 格式不正确（应为 16 位十六进制）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return newError(ErrCodeNotHost, "只有房主可以删除服务", true)
	}
	found := false
	kept := make([]config.ServiceProfile, 0, len(p.Services))
	for _, s := range p.Services {
		if s.ServiceID == sid {
			found = true
			continue
		}
		kept = append(kept, s)
	}
	if !found {
		m.mu.Unlock()
		return &Error{Code: protocol.CodeServiceNotFound, Message: "服务不存在", Terminal: true}
	}
	hs := m.hostSessions[p.ServerAddress]
	m.mu.Unlock()

	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	}
	if cc != nil {
		cctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
		data, cerr := callData[protocol.RoomData](cc, cctx, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: nid, ServiceID: sid})
		cancel()
		if cerr != nil {
			var apiErr *protocol.APIError
			if !(errors.As(cerr, &apiErr) && apiErr.Code == protocol.CodeServiceNotFound) {
				ce := asClientError(cerr, nil)
				if ce.Code == ErrCodeConnectionLost || ce.Code == ErrCodeNetwork {
					ce.Terminal = false
				}
				return ce
			}
		} else {
			m.hostApplyRoom(nid, data.Room, false)
			hs.dropUDPServices(nid, []protocol.ServiceID{sid})
		}
	}

	m.mu.Lock()
	idx = m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	m.cfg.Networks[idx].Services = kept
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.mu.Unlock()
		return wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventRoom, NetworkID: nid.String()})
	m.mu.Unlock()
	return nil
}

// ---- 房主：邀请码、成员与房间 ----

func (m *Manager) buildInviteResult(nid protocol.NetworkID, addr string, fp protocol.Fingerprint, key protocol.InviteKey, expiresAt int64, updatedAt int64) (InviteResult, error) {
	inv := invite.Invite{ServerAddress: addr, CertFingerprint: fp, NetworkID: nid, InviteKey: key, ExpiresAt: expiresAt}
	code, err := invite.Encode(inv)
	if err != nil {
		return InviteResult{}, wrapError(ErrCodeInternal, "生成邀请码失败", true, err)
	}
	return InviteResult{
		Code:            code,
		NetworkID:       nid.String(),
		ServerAddress:   addr,
		CertFingerprint: fp.String(),
		ExpiresAt:       expiresAt,
		NeverExpires:    expiresAt == 0,
		Expired:         inv.IsExpired(m.opts.Now()),
		UpdatedAt:       updatedAt,
	}, nil
}

// GenerateInvite 为房主网络生成新的邀请密钥并登记到服务端（INVITE_SET）；再次调用即“更换邀请码”：
// 新 key 生效后旧邀请码对新加入立即失效（已加入成员凭设备身份不受影响），服务端同时清空被踢设备的墓碑。
// ttl 为 0（invite.TTLNever）表示长期有效；否则有效期 = 服务端当前时间（实时 PING 获取）+ ttl。
// 要求网络当前在线（需要服务端权威时间登记有效期）。
func (m *Manager) GenerateInvite(networkID string, ttl time.Duration) (InviteResult, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return InviteResult{}, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	if ttl < 0 {
		return InviteResult{}, newError(ErrCodeInvalidArgument, "有效期不能为负", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNotHost, "只有房主可以生成邀请码", true)
	}
	fp := p.ServerFingerprint
	if hp := m.hostProfileLocked(p.ServerAddress); hp != nil {
		fp = hp.ServerFingerprint
	}
	hs := m.hostSessions[p.ServerAddress]
	m.mu.Unlock()
	if fp.IsZero() {
		return InviteResult{}, newError(ErrCodeFingerprintNotConfirmed, "尚未完成服务器指纹确认", true)
	}
	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	}
	if cc == nil {
		return InviteResult{}, newError(ErrCodeNotConnected, "网络尚未连接，请先连接后再生成邀请码（有效期以服务端时间为准）", false)
	}
	ttlSecs := int64(0)
	if ttl > 0 {
		ttlSecs = int64((ttl + time.Second - 1) / time.Second)
		if ttlSecs < 1 {
			ttlSecs = 1
		}
	}
	pingServerTime := func() (int64, error) {
		pc, pcancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
		defer pcancel()
		pd, perr := callData[protocol.PingData](cc, pc, protocol.TypePing, &protocol.PingRequest{ClientTime: m.nowUnix()})
		if perr != nil {
			return 0, asClientError(perr, nil)
		}
		return pd.ServerTime, nil
	}
	serverTime, perr := pingServerTime()
	if perr != nil {
		return InviteResult{}, perr
	}
	expiresAt := int64(0)
	if ttl > 0 {
		expiresAt = serverTime + ttlSecs
	}
	key, kerr := protocol.NewInviteKey()
	if kerr != nil || key.IsZero() {
		return InviteResult{}, wrapError(ErrCodeInternal, "生成邀请密钥失败", true, kerr)
	}
	var data protocol.RoomData
	ok := false
	for try := 0; try < 2 && !ok; try++ {
		ic, icancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
		d, ierr := callData[protocol.RoomData](cc, ic, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: nid, KeyHash: key.Hash(), ExpiresAt: expiresAt})
		icancel()
		if ierr == nil {
			data = d
			ok = true
			break
		}
		var apiErr *protocol.APIError
		if errors.As(ierr, &apiErr) && apiErr.Code == protocol.CodeInviteExpiryInvalid && ttl > 0 && try == 0 {
			// 服务端时钟在 PING 与 INVITE_SET 之间前进：重新取服务端时间后再试一次。
			st, terr := pingServerTime()
			if terr == nil {
				serverTime = st
				expiresAt = serverTime + ttlSecs
				continue
			}
		}
		return InviteResult{}, asClientError(ierr, nil)
	}
	if !ok {
		return InviteResult{}, newError(ErrCodeInternal, "登记邀请码失败", true)
	}
	updatedAt := serverTime
	if data.Room.Invite != nil {
		if data.Room.Invite.UpdatedAt > 0 {
			updatedAt = data.Room.Invite.UpdatedAt
		}
		if data.Room.Invite.ExpiresAt != expiresAt {
			expiresAt = data.Room.Invite.ExpiresAt
		}
	}
	m.hostApplyRoom(nid, data.Room, false)

	m.mu.Lock()
	idx = m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleHost {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	if m.secrets.InviteKeys == nil {
		m.secrets.InviteKeys = map[string]protocol.InviteKey{}
	}
	m.secrets.InviteKeys[nid.String()] = key
	m.cfg.Networks[idx].Invite = &config.InviteProfile{ExpiresAt: expiresAt, UpdatedAt: updatedAt}
	m.cfg.Networks[idx].ServerFingerprint = fp
	serr := m.store.saveSecrets(m.secrets)
	cerr2 := m.store.saveConfig(m.cfg, m.opts.Now())
	m.notifyLocked()
	m.emitLocked(Event{Type: EventInvite, NetworkID: nid.String()})
	m.mu.Unlock()
	if serr != nil {
		return InviteResult{}, wrapError(ErrCodeInternal, "保存邀请密钥失败", true, serr)
	}
	if cerr2 != nil {
		return InviteResult{}, wrapError(ErrCodeInternal, "保存配置失败", true, cerr2)
	}
	return m.buildInviteResult(nid, p.ServerAddress, fp, key, expiresAt, updatedAt)
}

// CurrentInvite 由本地保存的邀请密钥与有效期摘要重新编码出当前邀请码（含过期标记），不触网。
func (m *Manager) CurrentInvite(networkID string) (InviteResult, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return InviteResult{}, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.mu.Lock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return InviteResult{}, newError(ErrCodeNotHost, "只有房主网络有邀请码", true)
	}
	fp := p.ServerFingerprint
	if hp := m.hostProfileLocked(p.ServerAddress); hp != nil {
		fp = hp.ServerFingerprint
	}
	key := m.secrets.InviteKeys[nid.String()]
	m.mu.Unlock()
	if key.IsZero() || p.Invite == nil {
		return InviteResult{}, newError(ErrCodeNoInvite, "当前没有可用的邀请码，请先生成邀请码", false)
	}
	return m.buildInviteResult(nid, p.ServerAddress, fp, key, p.Invite.ExpiresAt, p.Invite.UpdatedAt)
}

// Members 返回房主视角的房间成员列表（来自最新房间快照；不包含房主本人）。
func (m *Manager) Members(networkID string) ([]protocol.Member, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return nil, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return nil, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	if m.cfg.Networks[idx].Role != config.RoleHost {
		return nil, newError(ErrCodeNotHost, "只有房主可以查看成员列表", true)
	}
	rt := m.runtime[nid]
	if rt == nil || !rt.hasSnapshot {
		return []protocol.Member{}, nil
	}
	out := make([]protocol.Member, len(rt.snapshot.Members))
	copy(out, rt.snapshot.Members)
	return out, nil
}

// KickMember 踢出成员并吊销其设备身份（MEMBER_KICK）。返回最新房间快照与提示语（KickNotice）。
// 踢人只吊销该设备，不吊销邀请码；如需阻断旧邀请码须随后调用 GenerateInvite 更换。
func (m *Manager) KickMember(networkID, memberID string) (KickResult, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return KickResult{}, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	mid, err := protocol.ParseMemberID(strings.TrimSpace(memberID))
	if err != nil {
		return KickResult{}, wrapError(ErrCodeInvalidArgument, "member_id 格式不正确（应为 32 位十六进制）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return KickResult{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return KickResult{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return KickResult{}, newError(ErrCodeNotHost, "只有房主可以踢出成员", true)
	}
	hs := m.hostSessions[p.ServerAddress]
	m.mu.Unlock()
	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	}
	if cc == nil {
		return KickResult{}, newError(ErrCodeNotConnected, "网络尚未连接，无法踢出成员", false)
	}
	cctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
	data, cerr := callData[protocol.RoomData](cc, cctx, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: nid, MemberID: mid})
	cancel()
	if cerr != nil {
		return KickResult{}, asClientError(cerr, nil)
	}
	m.hostApplyRoom(nid, data.Room, false)
	return KickResult{Room: freshSnapshot(data.Room), Notice: KickNotice}, nil
}

// RefreshRoom 主动向服务端拉取最新房间快照（ROOM_GET）并应用；要求网络在线。
func (m *Manager) RefreshRoom(networkID string) (protocol.RoomState, error) {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return protocol.RoomState{}, wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.mu.Lock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return protocol.RoomState{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	var hs *hostSession
	var ms *memberSession
	if p.Role == config.RoleHost {
		hs = m.hostSessions[p.ServerAddress]
	} else {
		ms = m.memberSessions[nid]
	}
	m.mu.Unlock()
	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	} else if ms != nil {
		if c, ok := ms.onlineConn(); ok {
			cc = c
		}
	}
	if cc == nil {
		return protocol.RoomState{}, newError(ErrCodeNotConnected, "网络尚未连接", false)
	}
	cctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
	data, cerr := callData[protocol.RoomData](cc, cctx, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: nid})
	cancel()
	if cerr != nil {
		return protocol.RoomState{}, asClientError(cerr, nil)
	}
	if p.Role == config.RoleHost {
		if drop := m.hostApplyRoom(nid, data.Room, false); len(drop) > 0 && hs != nil {
			hs.dropUDPServices(nid, drop)
		}
	} else if ms != nil {
		ms.onRoomState(cc, data.Room)
	}
	return freshSnapshot(data.Room), nil
}

// CloseRoom 关闭并删除服务端房间（ROOM_CLOSE）：在线成员随即被断开并从房间移除、墓碑清空、
// 旧邀请码全部失效。本机保留网络档案与服务声明，但停用网络并清除当前邀请密钥与摘要；
// 再次 StartNetwork/ConnectNetwork 会以全新房间（revision=1）重建，需重新 GenerateInvite。
func (m *Manager) CloseRoom(networkID string) error {
	nid, err := protocol.ParseNetworkID(strings.TrimSpace(networkID))
	if err != nil {
		return wrapError(ErrCodeInvalidArgument, "network_id 格式不正确", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	p := cloneNetwork(m.cfg.Networks[idx])
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return newError(ErrCodeNotHost, "只有房主可以关闭房间", true)
	}
	hs := m.hostSessions[p.ServerAddress]
	m.mu.Unlock()
	var cc *controlConn
	if hs != nil {
		if c, ok := hs.onlineConn(nid); ok {
			cc = c
		}
	}
	if cc == nil {
		return newError(ErrCodeNotConnected, "网络尚未连接，无法关闭服务端房间；请先连接后再执行关闭房间", false)
	}
	cctx, cancel := context.WithTimeout(context.Background(), m.opts.RequestTimeout)
	_, cerr := callData[protocol.RoomCloseData](cc, cctx, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: nid})
	cancel()
	if cerr != nil {
		return asClientError(cerr, nil)
	}
	m.mu.Lock()
	idx = m.networkIndexLocked(nid)
	if idx < 0 {
		m.mu.Unlock()
		return newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	m.cfg.Networks[idx].Enabled = false
	m.cfg.Networks[idx].Invite = nil
	if m.secrets.InviteKeys != nil {
		delete(m.secrets.InviteKeys, nid.String())
	}
	_ = m.store.saveSecrets(m.secrets)
	_ = m.store.saveConfig(m.cfg, m.opts.Now())
	if rt := m.runtime[nid]; rt != nil {
		rt.state = StateStopped
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.hasSnapshot = false
		rt.snapshot = protocol.RoomState{}
		rt.appliedRevision = 0
		rt.errCode = ""
		rt.errMsg = ""
		rt.listening = nil
		rt.listenErrs = nil
		rt.updatedAt = m.nowUnix()
	}
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.mu.Unlock()
	if hs != nil {
		hs.removeNetwork(nid)
	}
	return nil
}

// ---- 成员：邀请码预览与导入 ----

func mapInviteDecodeError(err error) *Error {
	switch {
	case errors.Is(err, invite.ErrChecksum):
		return wrapError(ErrCodeInviteChecksum, "邀请码校验失败：可能复制不完整或已被修改，请重新复制完整邀请码", true, err)
	case errors.Is(err, invite.ErrUnsupportedVersion):
		return wrapError(ErrCodeInviteVersion, "邀请码版本不受支持，请升级客户端", true, err)
	case errors.Is(err, invite.ErrInvalidAddress):
		return wrapError(ErrCodeInviteAddress, "邀请码内的服务器地址不合法", true, err)
	default:
		return wrapError(ErrCodeInviteMalformed, "邀请码格式不正确（应为 GLI1- 开头的完整长邀请码）", true, err)
	}
}

func defaultDeviceName() string {
	if h, err := os.Hostname(); err == nil {
		h = strings.TrimSpace(h)
		if protocol.ValidName(h) {
			return h
		}
	}
	return "我的设备"
}

// PreviewInvite 解码并预览邀请码内容（容忍空白/换行/大小写），不触网、不修改本地状态。
func (m *Manager) PreviewInvite(code string) (InvitePreview, error) {
	inv, err := invite.Decode(code)
	if err != nil {
		return InvitePreview{}, mapInviteDecodeError(err)
	}
	pv := InvitePreview{
		ServerAddress:   inv.ServerAddress,
		CertFingerprint: inv.CertFingerprint.String(),
		NetworkID:       inv.NetworkID.String(),
		ExpiresAt:       inv.ExpiresAt,
		NeverExpires:    inv.ExpiresAt == 0,
		ExpiredLocally:  inv.IsExpired(m.opts.Now()),
	}
	m.mu.Lock()
	if idx := m.networkIndexLocked(inv.NetworkID); idx >= 0 {
		pv.AlreadyImported = true
		pv.ExistingRole = string(m.cfg.Networks[idx].Role)
		if fl := m.flags.Networks[pv.NetworkID]; fl != nil {
			pv.Removed = fl.Removed
			pv.NeedsInvite = fl.NeedsInvite
			pv.RoomClosed = fl.RoomClosed
		}
	}
	m.mu.Unlock()
	return pv, nil
}

// ImportInvite 导入邀请码并同步完成加入：解码（容忍空白/换行/大小写）→ 校验前缀/校验和/地址 →
// 按邀请码携带的证书指纹固定拨号 → 生成或复用设备种子 → MEMBER_RESUME（已有记录）或 MEMBER_JOIN →
// 保存网络档案、邀请密钥、设备种子与 member_id → 启动会话并在 127.77.x.y 上建立回环监听。
// 本地过期预检仅作提示，服务端为权威；任何失败均不提交本地修改（已存在网络时恢复原先运行状态）。
// 重新导入同一网络的邀请码会沿用原设备种子与回环地址，并清除“被移出/需新邀请码/房间关闭”标志。
func (m *Manager) ImportInvite(ctx context.Context, code string, opts ImportOptions) (config.NetworkProfile, error) {
	inv, derr := invite.Decode(code)
	if derr != nil {
		return config.NetworkProfile{}, mapInviteDecodeError(derr)
	}
	devName := opts.DeviceName
	if devName != "" && !protocol.ValidName(devName) {
		return config.NetworkProfile{}, newError(ErrCodeInvalidArgument, "设备名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	netName := opts.NetworkName
	if netName != "" && !protocol.ValidName(netName) {
		return config.NetworkProfile{}, newError(ErrCodeInvalidArgument, "网络名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	nid := inv.NetworkID
	nidStr := nid.String()
	now := m.nowUnix()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return config.NetworkProfile{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx := m.networkIndexLocked(nid)
	var cand config.NetworkProfile
	var seed protocol.DeviceSeed
	var wasRunning *memberSession
	existed := false
	if idx >= 0 {
		old := cloneNetwork(m.cfg.Networks[idx])
		if old.Role == config.RoleHost {
			m.mu.Unlock()
			return config.NetworkProfile{}, newError(ErrCodeInvalidArgument, "该网络在本机是房主网络，不能作为成员网络导入邀请码", true)
		}
		existed = true
		cand = old
		if netName != "" {
			cand.Name = netName
		}
		cand.ServerAddress = inv.ServerAddress
		cand.ServerFingerprint = inv.CertFingerprint
		if devName != "" {
			cand.DeviceName = devName
		} else if cand.DeviceName == "" {
			cand.DeviceName = defaultDeviceName()
		}
		cand.Services = nil
		cand.Invite = nil
		cand.Role = config.RoleMember
		cand.Enabled = true
		seed = m.secrets.DeviceSeeds[nidStr]
		wasRunning = m.memberSessions[nid]
		if wasRunning != nil {
			delete(m.memberSessions, nid)
		}
	} else {
		ip, aerr := m.allocateLoopbackLocked()
		if aerr != nil {
			m.mu.Unlock()
			return config.NetworkProfile{}, wrapError(ErrCodeInternal, "分配回环映射地址失败", true, aerr)
		}
		name := netName
		if name == "" {
			name = "网络 " + nidStr[:8]
		}
		dn := devName
		if dn == "" {
			dn = defaultDeviceName()
		}
		cand = config.NetworkProfile{
			NetworkID:         nid,
			Name:              name,
			Role:              config.RoleMember,
			ServerAddress:     inv.ServerAddress,
			ServerFingerprint: inv.CertFingerprint,
			LoopbackIP:        ip,
			Enabled:           true,
			DeviceName:        dn,
			CreatedAt:         now,
		}
	}
	m.mu.Unlock()

	if wasRunning != nil {
		wasRunning.stop()
		<-wasRunning.done
	}
	if seed.IsZero() {
		var gerr error
		for i := 0; i < 4; i++ {
			seed, gerr = protocol.GenerateDeviceSeed()
			if gerr == nil && !seed.IsZero() {
				break
			}
		}
		if gerr != nil || seed.IsZero() {
			if existed {
				m.restartMemberSession(nid)
			}
			return config.NetworkProfile{}, wrapError(ErrCodeInternal, "生成设备身份失败", true, gerr)
		}
	}

	params := memberConnectParams{
		nid:         nid,
		serverAddr:  inv.ServerAddress,
		fingerprint: inv.CertFingerprint,
		inviteKey:   inv.InviteKey,
		seed:        seed,
		memberID:    cand.MemberID,
		deviceName:  cand.DeviceName,
		removed:     false, // 重新导入视为房主重新接纳：允许 RESUME 失败后回退 JOIN
	}
	est, cerr := m.establishMember(ctx, params)
	if cerr != nil {
		if existed {
			m.restartMemberSession(nid)
		}
		return config.NetworkProfile{}, cerr
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		est.cc.closeQuietly("client closing")
		return config.NetworkProfile{}, newError(ErrCodeClosed, "客户端已关闭", true)
	}
	idx = m.networkIndexLocked(nid)
	cand.MemberID = est.auth.MemberID
	if idx >= 0 {
		m.cfg.Networks[idx] = cand
	} else {
		m.cfg.Networks = append(m.cfg.Networks, cand)
	}
	if m.secrets.InviteKeys == nil {
		m.secrets.InviteKeys = map[string]protocol.InviteKey{}
	}
	if m.secrets.DeviceSeeds == nil {
		m.secrets.DeviceSeeds = map[string]protocol.DeviceSeed{}
	}
	m.secrets.InviteKeys[nidStr] = inv.InviteKey
	m.secrets.DeviceSeeds[nidStr] = seed
	delete(m.flags.Networks, nidStr)
	if err := m.store.saveSecrets(m.secrets); err != nil {
		m.mu.Unlock()
		est.cc.closeQuietly("save failed")
		return config.NetworkProfile{}, wrapError(ErrCodeInternal, "保存邀请密钥/设备种子失败", true, err)
	}
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		m.mu.Unlock()
		est.cc.closeQuietly("save failed")
		return config.NetworkProfile{}, wrapError(ErrCodeInternal, "保存配置失败", true, err)
	}
	_ = m.store.saveState(m.flags)
	ip, perr := netip.ParseAddr(cand.LoopbackIP)
	if perr != nil || !protocol.IsMappingIP(ip) {
		m.mu.Unlock()
		est.cc.closeQuietly("invalid loopback")
		return config.NetworkProfile{}, newError(ErrCodeInvalidArgument, "网络档案的 loopback_ip 不在 127.77.0.0/16 内", true)
	}
	if rt := m.runtime[nid]; rt != nil {
		rt.state = StateStopped
		rt.errCode = ""
		rt.errMsg = ""
		rt.connected = false
		rt.online = false
		rt.hostOnline = false
		rt.listening = nil
		rt.listenErrs = nil
		rt.hasSnapshot = false
		rt.snapshot = protocol.RoomState{}
		rt.appliedRevision = 0
	}
	sess := newMemberSession(m, nid, ip, est)
	m.memberSessions[nid] = sess
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nidStr})
	sess.start()
	m.mu.Unlock()
	// 等待会话完成首次回环监听就绪（通常仅数毫秒）；若之后连接断开由后台自动重连处理。
	wctx, wcancel := context.WithTimeout(context.Background(), 3*time.Second)
	_ = m.WaitReady(wctx, nidStr)
	wcancel()
	return cloneNetwork(cand), nil
}

// restartMemberSession 在失败的重新导入后恢复原先的成员会话（调用方持有 opMu）。
func (m *Manager) restartMemberSession(nid protocol.NetworkID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.memberSessions[nid] != nil {
		return
	}
	idx := m.networkIndexLocked(nid)
	if idx < 0 || m.cfg.Networks[idx].Role != config.RoleMember {
		return
	}
	ip, err := netip.ParseAddr(m.cfg.Networks[idx].LoopbackIP)
	if err != nil || !protocol.IsMappingIP(ip) {
		return
	}
	sess := newMemberSession(m, nid, ip, nil)
	m.memberSessions[nid] = sess
	sess.start()
}
