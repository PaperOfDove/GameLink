package main

// live_backend.go（v0.2.0 / t5 真实集成；v0.2.1 沿用并随客户端核心 2.0.1 带入 LN-002 修复；v0.2.2 测试稳定性补丁沿用；v0.2.3 多所有者 UDP 重连恢复修复沿用；v0.2.4 测试端口夹具可靠性补丁沿用；v0.2.5 官方扩展中心/虚拟局域网与客户端核心 2.0.5 沿用；v0.2.6 沿用 v0.2.5 能力，经本地 replace 编入客户端核心 2.0.6，带入 LN-R025-02 失败错误帧解析兜底与 LN-R025-03 VLAN 重连数据面就绪加固；v0.2.7 仅桌面客户端版本升级，沿用上述能力，客户端核心 2.0.6 与服务端 0.2.6 不变）：
//
// LiveBackend 把桌面 Backend 接口映射到真实客户端核心 client.Manager（gamelink/2）：
//   - 快照/角色/权限/成员/邀请/隧道/在线状态 ← Manager.Statuses() + Status(id)（轮询）；
//   - 事件刷新 ← Manager.Subscribe() 后台事件循环（状态/角色/终态/踢出/网络删除/提示 → 日志 + 桌面事件）；
//   - 管理动作 ← SetNickname / SetMemberRole / KickMember / GenerateInvite / RevokeInvite / Create|Update|Delete|Lock|Unlock|SetEnabledTunnel /
//     DeleteHostNetwork / SetNetworkEnabled / CreateHostNetwork / ImportInvite 等；
//   - 托盘批量开关 ← Manager.TunnelSwitchState() + ToggleAllTunnels(ctx)（绝不绕过锁/配额/访客保留；部分失败如实报告）；
//   - 服务器管理 ← HostInfo*/AddHostServer/RenameHostServer/RemoveHostServer/ChangeHostServerAddress/ProbeHostFingerprint/ConfirmHostFingerprint；
//   - 真退出 ← Manager.Close()（幂等；释放连接/回环监听/goroutine；绝不发送 NETWORK_DELETE）。
//
// 生产路径不读写任何真实服务器/密钥于测试之外；集成测试通过 LiveOptions 注入合成设备指纹/设备名/独立回环段。

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/desktop/shell"
	"github.com/game-link/game-link/pkg/protocol"
)

const (
	maxLogEntries      = 500
	opTimeout          = 20 * time.Second
	connectOpTimeout   = 40 * time.Second
	toggleAllTimeout   = 90 * time.Second
	probeTimeout       = 30 * time.Second
	stateEventType     = eventTypeState
	defaultStatusLabel = "网络"
)

// LiveOptions 配置 LiveBackend。
//
// DataDir 为空时由客户端核心使用默认数据目录（%APPDATA%\GameLink；可用 GAMELINK_DATA_DIR 覆盖）。
// 其余字段仅用于自动化测试/集成验证注入（生产 NewApp 保持零值：使用真实设备指纹、设备名与默认回环段）。
type LiveOptions struct {
	DataDir string

	FingerprintFunc       func() (protocol.DeviceFingerprintHash, error)
	DeviceNameFunc        func() string
	LoopbackBase          int
	ConnectTimeout        time.Duration
	RequestTimeout        time.Duration
	ReconnectMinDelay     time.Duration
	ReconnectMaxDelay     time.Duration
	UDPIdleGrace          time.Duration
	ListenerRetryInterval time.Duration
	EventBuffer           int
	Now                   func() time.Time
	// Ext 仅测试/集成注入扩展管理与 helper 运行时（生产零值：真实官方 HTTP、内嵌公钥与 Windows 运行时）。
	Ext *ExtServiceOptions
}

// LiveBackend 是 Backend 的真实实现（client.Manager v2）。
type LiveBackend struct {
	mgr     *client.Manager
	dataDir string
	opts    LiveOptions

	mu           sync.Mutex
	logs         []LogEntry
	logSeq       int
	lastState    map[string]string
	lastRole     map[string]int
	lastTerminal map[string]string
	closed       bool
	sink         func(DesktopEvent)

	stopCh    chan struct{}
	wg        sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
	ext       *extensionService
}

var _ Backend = (*LiveBackend)(nil)
var _ eventSinkSetter = (*LiveBackend)(nil)
var _ trayMenuStateProvider = (*LiveBackend)(nil)
var _ autoStarter = (*LiveBackend)(nil)

// NewLiveBackend 打开真实客户端核心（client.NewManager，AutoStart=false：启动连接由 App.startup 按
// AutoConnect 偏好调用 StartAutoConnect → Manager.StartEnabled 控制），并启动事件循环。
//
// 旧版 v1 配置/密文会使 client.NewManager 返回明确错误，由 App 显示在启动页（提示清空数据目录重新配置）。
func NewLiveBackend(opts LiveOptions) (*LiveBackend, error) {
	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		d, err := client.DefaultDataDir()
		if err != nil {
			return nil, fmt.Errorf("无法确定客户端数据目录：%v", err)
		}
		dataDir = d
	}
	mgr, err := client.NewManager(client.Options{
		DataDir:               dataDir,
		AutoStart:             false,
		ConnectTimeout:        opts.ConnectTimeout,
		RequestTimeout:        opts.RequestTimeout,
		ReconnectMinDelay:     opts.ReconnectMinDelay,
		ReconnectMaxDelay:     opts.ReconnectMaxDelay,
		UDPIdleGrace:          opts.UDPIdleGrace,
		ListenerRetryInterval: opts.ListenerRetryInterval,
		EventBuffer:           opts.EventBuffer,
		Now:                   opts.Now,
		FingerprintFunc:       opts.FingerprintFunc,
		DeviceNameFunc:        opts.DeviceNameFunc,
		LoopbackBase:          opts.LoopbackBase,
	})
	if err != nil {
		return nil, err
	}
	b := &LiveBackend{
		mgr:          mgr,
		dataDir:      mgr.DataDir(),
		opts:         opts,
		lastState:    map[string]string{},
		lastRole:     map[string]int{},
		lastTerminal: map[string]string{},
		stopCh:       make(chan struct{}),
	}
	b.logSeq = 1
	b.logs = []LogEntry{{
		ID:          "log_1",
		TS:          b.nowMs(),
		Level:       "info",
		NetworkName: "系统",
		Message:     fmt.Sprintf("Game Link v%s 已启动（协议 %s）；自动只读设备名：%s", appVersion, protocolVersionLabel, mgr.DeviceName()),
	}}
	events := mgr.Subscribe()
	b.initExtensions(opts.Ext)
	b.wg.Add(1)
	go b.eventLoop(events)
	return b, nil
}

func (b *LiveBackend) nowMs() int64 {
	if b.opts.Now != nil {
		return b.opts.Now().UnixMilli()
	}
	return time.Now().UnixMilli()
}

// DataDir 返回客户端数据目录（desktop.json 与客户端配置/密钥所在目录）。
func (b *LiveBackend) DataDir() string {
	if b == nil {
		return ""
	}
	return b.dataDir
}

// SetEventSink 注册桌面事件接收回调（由 App 注入；事件循环在后台 goroutine 中调用）。
func (b *LiveBackend) SetEventSink(fn func(DesktopEvent)) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.sink = fn
	b.mu.Unlock()
}

// StartAutoConnect 按 AutoConnect 偏好启动全部 Enabled 且非终态的网络（不阻塞；连接在后台建立/重连）。
func (b *LiveBackend) StartAutoConnect() {
	if b == nil || b.mgr == nil {
		return
	}
	b.mgr.StartEnabled()
	if b.ext != nil {
		b.ext.orch.TriggerReconcile()
	}
}

// Close 真实退出：停止事件循环并调用 Manager.Close（幂等；释放连接、回环监听、本地 TCP/UDP 与 goroutine；
// 绝不发送 NETWORK_DELETE，远端持久化网络保持不变）。
func (b *LiveBackend) Close() error {
	if b == nil {
		return nil
	}
	b.closeOnce.Do(func() {
		close(b.stopCh)
		b.mu.Lock()
		b.closed = true
		b.mu.Unlock()
		if b.ext != nil {
			b.ext.mgr.markClosed()
			b.ext.orch.Shutdown()
		}
		if b.mgr != nil {
			b.closeErr = b.mgr.Close()
		}
		b.wg.Wait()
	})
	return b.closeErr
}

/* ------------------------------ 错误 / 展示映射辅助 ------------------------------ */

// localizeClientError 把客户端 *client.Error 归一为可直接展示的中文错误（保留 Message；
// 不向界面泄漏内部代码前缀或底层英文网络错误）。
func localizeClientError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("操作超时：中继服务器未在规定时间内响应，请检查网络后重试。")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("操作已取消。")
	}
	var ce *client.Error
	if errors.As(err, &ce) {
		msg := strings.TrimSpace(ce.Message)
		if msg == "" {
			msg = strings.TrimSpace(client.ErrorText(ce.Code))
		}
		if msg == "" {
			msg = fmt.Sprintf("操作失败（%s）", ce.Code)
		}
		return errors.New(msg)
	}
	return err
}

func roleLabelCN(role int) string {
	switch role {
	case roleHost:
		return "房主"
	case roleAdmin:
		return "管理员"
	case rolePlayer:
		return "玩家"
	default:
		return "访客"
	}
}

func uiNetworkStatus(state client.NetworkState) string {
	switch state {
	case client.StateStopped:
		return "offline"
	case client.StateConnecting:
		return "connecting"
	case client.StateOnline:
		return "online"
	case client.StateReconnecting:
		return "reconnecting"
	default:
		return "error"
	}
}

func terminalStatusText(st *client.NetworkStatus) string {
	if st == nil {
		return ""
	}
	for _, text := range []string{st.StatusMessage, st.ErrorMessage, client.ErrorText(st.ErrorCode)} {
		if strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	if st.ErrorCode != "" {
		return "需要处理（" + st.ErrorCode + "）"
	}
	return "需要处理后才能继续使用"
}

// mapInviteRecord 把协议公开邀请元数据映射为界面 DTO（永不含密钥/哈希）。
func mapInviteRecord(rec protocol.InviteRecord) InviteRecord {
	return InviteRecord{
		InviteID:      rec.InviteID.String(),
		InviterType:   rec.InviterType,
		InviterID:     rec.InviterID.String(),
		InviterRole:   int(rec.InviterRole),
		TTLSeconds:    rec.TTLSeconds,
		ExpiresAt:     rec.ExpiresAt,
		CreatedAt:     rec.CreatedAt,
		Status:        rec.Status,
		InvalidReason: rec.InvalidReason,
		InvalidatedAt: rec.InvalidatedAt,
	}
}

// networkDTO 把客户端核心的 NetworkStatus 映射为界面 Network DTO。
func networkDTO(st client.NetworkStatus) Network {
	role := int(st.MyRole)
	if role < roleHost || role > roleGuest {
		// 身份无效/终态时 MyRole 可能为 0：房主身份按房主展示，成员按访客兜底（同时展示终态提示）。
		if st.Role == "host" {
			role = roleHost
		} else {
			role = roleGuest
		}
	}

	host := HostState{DeviceName: st.DeviceName, Online: false}
	members := make([]Member, 0)
	tunnels := make([]Tunnel, 0)
	createdAt, updatedAt, revision := int64(0), st.UpdatedAt, st.Revision
	if st.HasSnapshot {
		snap := st.Snapshot
		host = HostState{
			DeviceName: snap.Host.DeviceName,
			Nickname:   snap.Host.Nickname,
			Online:     snap.Host.Online,
			LastSeenAt: snap.Host.LastSeenAt,
		}
		if host.DeviceName == "" {
			host.DeviceName = st.DeviceName
		}
		members = make([]Member, 0, len(snap.Members))
		for _, m := range snap.Members {
			members = append(members, Member{
				MemberID:   m.MemberID.String(),
				Role:       int(m.Role),
				DeviceName: m.DeviceName,
				Nickname:   m.Nickname,
				Online:     m.Online,
				JoinedAt:   m.JoinedAt,
				LastSeenAt: m.LastSeenAt,
			})
		}
		tunnels = make([]Tunnel, 0, len(snap.Tunnels))
		for _, t := range snap.Tunnels {
			var lock *TunnelLock
			if t.Lock != nil {
				lock = &TunnelLock{
					Level:     t.Lock.Level,
					ActorID:   t.Lock.ActorID.String(),
					ActorRole: int(t.Lock.ActorRole),
					LockedAt:  t.Lock.LockedAt,
				}
			}
			tunnels = append(tunnels, Tunnel{
				ServiceID:     t.ServiceID.String(),
				Name:          t.Name,
				Protocol:      t.Protocol,
				LocalPort:     t.LocalPort,
				ExternalPort:  t.ExternalPort,
				OwnerType:     t.OwnerType,
				OwnerID:       t.OwnerID.String(),
				Enabled:       t.Enabled,
				Lock:          lock,
				QuotaDisabled: t.QuotaDisabled,
				GuestRetained: t.GuestRetained,
				Online:        t.Online,
				CreatedAt:     t.CreatedAt,
				UpdatedAt:     t.UpdatedAt,
			})
		}
		createdAt, updatedAt = snap.CreatedAt, snap.UpdatedAt
		if snap.Revision != 0 {
			revision = snap.Revision
		}
	}

	invites := make([]InviteRecord, 0, len(st.Invites))
	for _, rec := range st.Invites {
		invites = append(invites, mapInviteRecord(rec))
	}

	var own *OwnInvite
	if st.OwnInvite != nil && !st.OwnInvite.Expired && st.OwnInvite.Code != "" {
		own = &OwnInvite{
			InviteID:   st.OwnInvite.InviteID,
			Code:       st.OwnInvite.Code,
			TTLSeconds: st.OwnInvite.TTLSeconds,
			ExpiresAt:  st.OwnInvite.ExpiresAt,
			CreatedAt:  st.OwnInvite.CreatedAt,
		}
	}

	listenErrors := make([]string, 0, len(st.ListenErrors))
	for _, le := range st.ListenErrors {
		proto := strings.ToUpper(le.Protocol)
		if proto == "" {
			proto = "映射"
		}
		msg := fmt.Sprintf("%s 127.0.0.1:%d 回环映射监听失败：%s（后台自动重试）", proto, le.ExternalPort, le.Error)
		if le.Address != "" {
			msg = fmt.Sprintf("%s %s 回环映射监听失败：%s（后台自动重试）", proto, le.Address, le.Error)
		}
		listenErrors = append(listenErrors, msg)
	}

	statusMessage := strings.TrimSpace(st.StatusMessage)
	if statusMessage == "" {
		statusMessage = strings.TrimSpace(st.ErrorMessage)
	}

	return Network{
		ID:            st.NetworkID,
		Name:          st.Name,
		Role:          role,
		MyMemberID:    st.MyMemberID,
		ServerID:      st.ServerID,
		ServerAddress: st.ServerAddress,
		ServerName:    st.ServerName,
		LoopbackIP:    st.LoopbackIP,
		Enabled:       st.Enabled,
		Status:        uiNetworkStatus(st.State),
		StatusMessage: statusMessage,
		Revision:      revision,
		Host:          host,
		Members:       members,
		Tunnels:       tunnels,
		Invites:       invites,
		OwnInvite:     own,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
		LatencyMs:     nil,
		ErrorCode:     st.ErrorCode,
		ListenErrors:  listenErrors,
		VLAN:          vlanStatusDTO(st.VLAN),
	}
}

func serverDTO(hi client.HostInfo) ServerProfile {
	fp := ""
	if hi.FingerprintPinned {
		fp = hi.ServerFingerprint
	} else if hi.Pending {
		fp = hi.PendingFingerprint
	}
	return ServerProfile{
		ID:                hi.ServerAddress,
		Address:           hi.ServerAddress,
		Name:              hi.ServerName,
		HostKeyHint:       hi.HostKeyHint,
		HasHostKey:        hi.HasHostKey,
		HostKeyID:         hi.HostKeyID,
		Fingerprint:       fp,
		FingerprintPinned: hi.FingerprintPinned,
		Pending:           hi.Pending,
		CreatedAt:         hi.CreatedAt,
	}
}

/* ------------------------------ 日志 ------------------------------ */

func (b *LiveBackend) appendLogLocked(level string, ref *client.NetworkStatus, message string) {
	b.logSeq++
	networkID, networkName := "", "系统"
	if ref != nil {
		networkID = ref.NetworkID
		networkName = ref.Name
		if networkName == "" {
			networkName = defaultStatusLabel
		}
	}
	b.logs = append(b.logs, LogEntry{
		ID:          fmt.Sprintf("log_%d", b.logSeq),
		TS:          b.nowMs(),
		Level:       level,
		NetworkID:   networkID,
		NetworkName: networkName,
		Message:     message,
	})
	if len(b.logs) > maxLogEntries {
		b.logs = append([]LogEntry(nil), b.logs[len(b.logs)-maxLogEntries:]...)
	}
}

// addLog 追加一条运行日志（内存中最多保留 500 条；不写文件、不上传）。
func (b *LiveBackend) addLog(level, networkID, message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ref *client.NetworkStatus
	if networkID != "" && b.mgr != nil {
		if st, ok := b.mgr.Status(networkID); ok {
			ref = &st
		}
	}
	b.appendLogLocked(level, ref, message)
}

// opError 归一错误并在可能时记录到网络日志（不改变返回值）。
func (b *LiveBackend) opError(networkID, action string, err error) error {
	if err == nil {
		return nil
	}
	localized := localizeClientError(err)
	if networkID != "" {
		b.addLog("warn", networkID, action+"失败："+localized.Error())
	}
	return localized
}

func (b *LiveBackend) contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

/* ------------------------------ 快照与偏好 ------------------------------ */

func (b *LiveBackend) aboutLocked() AboutInfo {
	storage := "Windows DPAPI 加密保存密钥（secrets.dat）"
	if b.mgr.SecretStoreName() != "dpapi" {
		storage = "非 Windows 测试回退存储（仅自动化测试；不用于正式桌面）"
	}
	return AboutInfo{
		Version:      appVersion,
		Channel:      liveChannel,
		Runtime:      "wails",
		WailsVersion: wailsVersion,
		GoVersion:    runtime.Version(),
		Platform:     runtime.GOOS,
		Arch:         runtime.GOARCH,
		Frontend:     "React 19 · Vite · TypeScript",
		Storage:      storage,
	}
}

func (b *LiveBackend) limitsLocked() Limits {
	lim := protocol.DefaultLimits()
	return Limits{
		LoopbackCidr:               loopbackCidr,
		MaxNetworks:                lim.MaxNetworks,
		MaxTunnelsPerNetwork:       lim.MaxTunnelsPerNetwork,
		MaxMembersPerNetwork:       lim.MaxMembersPerNetwork,
		MaxNameBytes:               protocol.MaxNameBytes,
		MaxNicknameWidth:           protocol.MaxNicknameWidth,
		PlayerTunnelQuota:          protocol.PlayerTunnelQuota,
		MaxInviteRecordsPerNetwork: protocol.MaxInviteRecordsPerNetwork,
	}
}

func (b *LiveBackend) serversLocked() []ServerProfile {
	infos := b.mgr.HostInfos()
	out := make([]ServerProfile, 0, len(infos))
	for _, hi := range infos {
		out = append(out, serverDTO(hi))
	}
	return out
}

func (b *LiveBackend) snapshotLocked() Bootstrap {
	statuses := b.mgr.Statuses()
	networks := make([]Network, 0, len(statuses))
	for _, st := range statuses {
		networks = append(networks, networkDTO(st))
	}
	logs := append([]LogEntry(nil), b.logs...)
	prefs := Preferences{
		Nickname:    b.mgr.Nickname(),
		DeviceName:  b.mgr.DeviceName(),
		AutoConnect: true, // 由 App 用 desktop.json 偏好覆盖
	}
	return Bootstrap{
		Mode:        "live",
		About:       b.aboutLocked(),
		Limits:      b.limitsLocked(),
		Preferences: prefs,
		Servers:     b.serversLocked(),
		Networks:    networks,
		Logs:        logs,
		Demo:        nil, // 真实模式永不含演示数据
		Extensions:  b.extCenter(),
	}
}

// GetBootstrap 返回界面启动/刷新所需的完整快照（CloseBehavior/AutoConnect 由 App 用本机偏好覆盖）。
func (b *LiveBackend) GetBootstrap() (Bootstrap, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snapshotLocked(), nil
}

// TrayMenuState 把客户端核心的 TunnelSwitchState 映射为托盘菜单状态：
// 文案由核心给出（“关闭所有隧道 / 开启所有隧道”），CanToggle=false 时置灰。
// 仅统计已连接且在线网络中的自有隧道（跨全部网络），不包含他人或访客保留隧道。
func (b *LiveBackend) TrayMenuState() (shell.TrayMenuState, bool) {
	if b == nil || b.mgr == nil {
		return shell.TrayMenuState{}, false
	}
	info := b.mgr.TunnelSwitchState()
	st := shell.EmptyTrayMenu()
	st.ToggleEnabled = info.CanToggle && info.Action != "none"
	st.WillDisable = info.WillDisable
	st.EnabledCount = info.EnabledCount
	st.EligibleCount = info.EligibleCount
	if st.ToggleEnabled {
		switch {
		case info.Label != "":
			st.ToggleLabel = info.Label
		case info.WillDisable:
			st.ToggleLabel = shell.TrayLabelDisableAll
		default:
			st.ToggleLabel = shell.TrayLabelEnableAll
		}
		if info.WillDisable {
			st.ID = shell.TrayIDDisableAll
		} else {
			st.ID = shell.TrayIDEnableAll
		}
	} else {
		st.ToggleLabel = shell.TrayLabelEnableAll
		st.ID = shell.TrayIDNone
	}
	return st, true
}

/* ------------------------------ 客户端事件循环 ------------------------------ */

func (b *LiveBackend) eventLoop(events <-chan client.Event) {
	defer b.wg.Done()
	for {
		select {
		case <-b.stopCh:
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			b.handleClientEvent(ev)
		}
	}
}

// handleClientEvent 把客户端事件转换为运行日志 + 桌面事件：
//   - 状态变化（连接/重连/终态/角色变化/房主上下线）写日志；
//   - 被踢、网络被删除、指纹变化/终态错误等通过 toast 事件提示用户；
//   - 每次事件都附带最新 Bootstrap 推送给前端（前端同时有 1.5s 轮询兜底）。
func (b *LiveBackend) handleClientEvent(ev client.Event) {
	var st *client.NetworkStatus
	if ev.Status != nil {
		cp := *ev.Status
		st = &cp
	} else if ev.NetworkID != "" && b.mgr != nil {
		if s, ok := b.mgr.Status(ev.NetworkID); ok {
			st = &s
		}
	}

	var toasts []DesktopEvent
	b.mu.Lock()
	if st != nil {
		name := st.Name
		if name == "" {
			name = "网络"
		}
		// 1) 连接态 / 错误签名变化：写日志（避免重复刷屏）。
		sig := string(st.State) + "|" + st.ErrorCode
		if prev, ok := b.lastState[st.NetworkID]; !ok || prev != sig {
			b.lastState[st.NetworkID] = sig
			if ev.Type == client.EventStatus {
				switch st.State {
				case client.StateOnline:
					b.appendLogLocked("success", st, fmt.Sprintf("网络「%s」已连接（当前角色：%s）", name, roleLabelCN(int(st.MyRole))))
				case client.StateReconnecting:
					b.appendLogLocked("warn", st, fmt.Sprintf("网络「%s」连接中断，正在自动重连… %s", name, terminalStatusText(st)))
				case client.StateError:
					b.appendLogLocked("error", st, fmt.Sprintf("网络「%s」进入终态：%s", name, terminalStatusText(st)))
				case client.StateStopped:
					b.appendLogLocked("info", st, fmt.Sprintf("网络「%s」已断开：本机连接/回环监听已释放，远端持久化网络与成员保留", name))
				}
			}
		}

		// 2) 角色变化：写日志并提示（角色变更/降级/提升实时生效）。
		role := int(st.MyRole)
		if role >= roleHost && role <= roleGuest {
			if prev, ok := b.lastRole[st.NetworkID]; ok && prev != role {
				msg := fmt.Sprintf("你在网络「%s」中的角色已变更为「%s」", name, roleLabelCN(role))
				b.appendLogLocked("info", st, msg)
				toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelInfo, Message: msg})
			}
			b.lastRole[st.NetworkID] = role
		}

		// 3) 终态（被踢 / 网络被删除之外的终态，如指纹变化、身份失效、被接管、证书不匹配等）：
		//    记录并提示；KICKED 与 NETWORK_DELETED 在下方单独给出更明确的说明。
		term := ""
		if st.Terminal || st.State == client.StateError {
			term = st.ErrorCode
			if term == "" {
				term = "ERROR"
			}
		}
		prevTerm, hadTerm := b.lastTerminal[st.NetworkID]
		newTerm := term != "" && (!hadTerm || prevTerm != term)
		if newTerm && term != "KICKED" && term != "NETWORK_DELETED" {
			msg := fmt.Sprintf("网络「%s」需要处理：%s", name, terminalStatusText(st))
			b.appendLogLocked("error", st, msg)
			toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelError, Message: msg})
		}
		if term != "" {
			b.lastTerminal[st.NetworkID] = term
		} else {
			delete(b.lastTerminal, st.NetworkID)
		}

		switch ev.Type {
		case client.EventKicked:
			msg := fmt.Sprintf("你已被移出网络「%s」：该设备指纹已被永久拉黑，本地身份、隧道登记与自己的邀请明文已作废", name)
			b.appendLogLocked("warn", st, msg)
			toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelError, Message: msg})
		case client.EventNetworkDeleted:
			if ev.Status != nil {
				msg := fmt.Sprintf("房主已永久删除网络「%s」：你的成员身份已失效，本地凭据已作废", name)
				b.appendLogLocked("error", st, msg)
				toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelError, Message: msg})
			}
		case client.EventNetworkRemoved:
			b.appendLogLocked("info", st, fmt.Sprintf("已从本机移除网络「%s」（未删除中继服务器上的远端网络）", name))
		case client.EventHostPresence:
			if st.HasSnapshot {
				if st.Snapshot.Host.Online {
					b.appendLogLocked("info", st, fmt.Sprintf("房主已上线（网络「%s」）", name))
				} else {
					b.appendLogLocked("warn", st, fmt.Sprintf("房主已离线（网络「%s」）：成员与成员自有隧道仍保持可用", name))
				}
			}
		case client.EventNotice:
			if strings.TrimSpace(ev.Message) != "" {
				b.appendLogLocked("info", st, ev.Message)
				toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelInfo, Message: ev.Message})
			}
		}
	} else {
		switch ev.Type {
		case client.EventNetworkDeleted:
			b.appendLogLocked("warn", nil, "已永久删除房主网络：全部成员、隧道、邀请记录与设备指纹封禁记录已清除")
		case client.EventNotice:
			if strings.TrimSpace(ev.Message) != "" {
				b.appendLogLocked("info", nil, ev.Message)
				toasts = append(toasts, DesktopEvent{Type: eventTypeToast, Level: eventLevelInfo, Message: ev.Message})
			}
		}
	}

	boot := b.snapshotLocked()
	// 清理已不存在网络的去重状态（仅保留当前快照中的网络）。
	alive := make(map[string]struct{}, len(boot.Networks))
	for _, n := range boot.Networks {
		alive[n.ID] = struct{}{}
	}
	for id := range b.lastState {
		if _, ok := alive[id]; !ok {
			delete(b.lastState, id)
		}
	}
	for id := range b.lastRole {
		if _, ok := alive[id]; !ok {
			delete(b.lastRole, id)
		}
	}
	for id := range b.lastTerminal {
		if _, ok := alive[id]; !ok {
			delete(b.lastTerminal, id)
		}
	}
	sink := b.sink
	b.mu.Unlock()

	if b.ext != nil {
		b.ext.orch.TriggerReconcile()
	}
	if sink == nil {
		return
	}
	for _, t := range toasts {
		sink(t)
	}
	sink(DesktopEvent{Type: stateEventType, Boot: &boot})
}

/* ------------------------------ 资料与偏好 ------------------------------ */

// UpdateProfile 更新全局昵称：client.Manager.SetNickname 规范化/校验并同步到全部在线网络身份
// （离线网络重连时自动补齐）；返回更新后的 Preferences（错误为中文，非法昵称不修改旧值）。
func (b *LiveBackend) UpdateProfile(input UpdateProfileInput) (Preferences, error) {
	normalized, err := b.mgr.SetNickname(input.Nickname)
	if err != nil {
		return Preferences{}, localizeClientError(err)
	}
	if normalized == "" {
		b.addLog("info", "", "已清空全局昵称：界面主显示将回退为只读设备名，并同步到在线网络")
	} else {
		b.addLog("info", "", fmt.Sprintf("已更新全局昵称「%s」：已同步到在线网络（离线网络重连后自动补齐）", normalized))
	}
	b.mu.Lock()
	boot := b.snapshotLocked()
	b.mu.Unlock()
	return boot.Preferences, nil
}

// UpdatePreferences：AutoConnect 属于桌面壳层偏好，由 App 持久化并返回；此处返回客户端当前偏好。
func (b *LiveBackend) UpdatePreferences(_ UpdatePreferencesInput) (Preferences, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Preferences{Nickname: b.mgr.Nickname(), DeviceName: b.mgr.DeviceName(), AutoConnect: true}, nil
}

/* ------------------------------ 网络生命周期 ------------------------------ */

func (b *LiveBackend) currentNetwork(networkID string) (Network, error) {
	st, ok := b.mgr.Status(networkID)
	if !ok {
		return Network{}, errors.New("网络不存在或已被删除，请刷新后重试。")
	}
	return networkDTO(st), nil
}

// CreateNetwork 用已固定证书指纹的中继服务器创建持久化房主网络，并按所选时长生成首枚邀请码（1/3/7 日或长期）。
func (b *LiveBackend) CreateNetwork(input CreateNetworkInput) (Network, error) {
	ttl := input.InviteTTLSeconds
	if ttl != client.TTLNeverSeconds && ttl != client.TTL1DaySeconds && ttl != client.TTL3DaysSeconds && ttl != client.TTL7DaysSeconds {
		return Network{}, errors.New("邀请码有效期无效：房主仅可选 1 日、3 日、7 日或长期。")
	}
	ctx, cancel := b.contextWithTimeout(connectOpTimeout)
	defer cancel()
	st, err := b.mgr.CreateHostNetwork(ctx, input.ServerID, input.Name)
	if err != nil {
		return Network{}, b.opError("", "创建网络", err)
	}
	b.addLog("info", st.NetworkID, fmt.Sprintf("正在连接中继服务器 %s 并创建持久化网络「%s」…", st.ServerAddress, st.Name))
	if _, ierr := b.mgr.GenerateInvite(ctx, st.NetworkID, ttl); ierr != nil {
		b.addLog("warn", st.NetworkID, "网络已创建，但首枚邀请码生成失败："+localizeClientError(ierr).Error())
		return Network{}, b.opError(st.NetworkID, "生成首枚邀请码", ierr)
	}
	b.addLog("success", st.NetworkID, fmt.Sprintf("网络「%s」已创建并持久保存在中继（房主离线时网络仍保留）", st.Name))
	b.addLog("info", st.NetworkID, fmt.Sprintf("已生成你的首枚邀请码（有效期：%d 秒）：加入一律为访客，明文只显示给你本人", ttl))
	return b.currentNetwork(st.NetworkID)
}

// DeleteNetwork 显式永久删除房主网络（NETWORK_DELETE；清除成员、隧道、邀请记录与指纹封禁）。成员网络返回错误。
func (b *LiveBackend) DeleteNetwork(input DeleteNetworkInput) error {
	ctx, cancel := b.contextWithTimeout(connectOpTimeout)
	defer cancel()
	stBefore, _ := b.mgr.Status(input.NetworkID)
	if err := b.mgr.DeleteHostNetwork(ctx, input.NetworkID); err != nil {
		return b.opError(input.NetworkID, "删除网络", err)
	}
	ref := stBefore
	b.mu.Lock()
	b.appendLogLocked("warn", &ref, fmt.Sprintf("已永久删除网络「%s」：全部成员、隧道、邀请记录与设备指纹封禁已清除", stBefore.Name))
	b.mu.Unlock()
	return nil
}

// SetNetworkEnabled 开启/断开一个网络（StartNetwork/StopNetwork 语义）：断开仅释放本机连接与回环监听，
// 远端持久化网络、成员、邀请与隧道保留（绝不发送 NETWORK_DELETE）。
func (b *LiveBackend) SetNetworkEnabled(input SetNetworkEnabledInput) (Network, error) {
	st, err := b.mgr.SetNetworkEnabled(input.NetworkID, input.Enabled)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "切换网络连接", err)
	}
	if st.Name == "" {
		if cur, ok := b.mgr.Status(input.NetworkID); ok {
			st = cur
		}
	}
	b.addLog("info", input.NetworkID, map[bool]string{true: "已请求开启网络连接（正在连接中继）", false: "已断开网络：本机连接/回环监听已释放，远端网络保留"}[input.Enabled])
	return networkDTO(st), nil
}

// ImportInvite 导入 GLI2 邀请码加入网络（新成员一律为访客）；旧版 GLI1/校验失败由客户端核心给出中文错误。
func (b *LiveBackend) ImportInvite(input ImportInviteInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(connectOpTimeout)
	defer cancel()
	st, err := b.mgr.ImportInvite(ctx, input.Code, client.ImportOptions{})
	if err != nil {
		b.addLog("warn", "", "导入邀请码失败："+localizeClientError(err).Error())
		return Network{}, localizeClientError(err)
	}
	b.addLog("success", st.NetworkID, fmt.Sprintf("已使用邀请码加入网络「%s」，加入身份为访客；可由房主或管理员调整角色", st.Name))
	return networkDTO(st), nil
}

/* ------------------------------ 成员与角色 ------------------------------ */

func memberDisplayName(st client.NetworkStatus, memberID string) string {
	if st.HasSnapshot {
		for _, m := range st.Snapshot.Members {
			if m.MemberID.String() == memberID {
				if m.Nickname != "" {
					return m.Nickname
				}
				if m.DeviceName != "" {
					return m.DeviceName
				}
			}
		}
	}
	return memberID
}

// SetMemberRole 按权限矩阵调整成员角色（房主：任意成员→2/3/4；管理员：仅玩家↔访客；服务端最终强制）。
func (b *LiveBackend) SetMemberRole(input SetMemberRoleInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	var before client.NetworkStatus
	if st, ok := b.mgr.Status(input.NetworkID); ok {
		before = st
	}
	role := protocol.Role(input.Role)
	st, err := b.mgr.SetMemberRole(ctx, input.NetworkID, input.MemberID, role)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "调整成员角色", err)
	}
	if before.HasSnapshot {
		oldRole := ""
		for _, m := range before.Snapshot.Members {
			if m.MemberID.String() == input.MemberID {
				oldRole = roleLabelCN(int(m.Role))
			}
		}
		name := memberDisplayName(before, input.MemberID)
		if oldRole != "" {
			b.addLog("info", input.NetworkID, fmt.Sprintf("已将成员「%s」的角色由「%s」调整为「%s」：其旧邀请码已失效，隧道状态已按新角色重算", name, oldRole, roleLabelCN(int(role))))
		}
	}
	return networkDTO(st), nil
}

// KickMember 移出成员：永久拉黑其设备指纹、删除其全部隧道、作废其作为邀请者的所有有效邀请码；
// 被踢者客户端收到事件/关闭码后进入终态 KICKED 并清除本地身份、隧道登记与自己的邀请明文。
func (b *LiveBackend) KickMember(input KickMemberInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	var before client.NetworkStatus
	if st, ok := b.mgr.Status(input.NetworkID); ok {
		before = st
	}
	st, err := b.mgr.KickMember(ctx, input.NetworkID, input.MemberID)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "移出成员", err)
	}
	name := memberDisplayName(before, input.MemberID)
	b.addLog("warn", input.NetworkID, fmt.Sprintf("已将成员「%s」移出网络：永久拉黑该设备指纹、删除其全部隧道并作废其邀请码；已通过其邀请入网的成员不受影响", name))
	return networkDTO(st), nil
}

/* ------------------------------ 邀请码 ------------------------------ */

// CreateInvite 生成/替换自己唯一的 active 邀请码（房主/管理员：1/3/7 日或长期；玩家固定 600 秒）。
// 返回更新后的网络快照（含新的 ownInvite 明文与已替换的旧记录）。
func (b *LiveBackend) CreateInvite(input CreateInviteInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	res, err := b.mgr.GenerateInvite(ctx, input.NetworkID, input.TTLSeconds)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "生成邀请码", err)
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("已生成新的邀请码（有效期：%d 秒）；此前你分享的邀请码已失效，新人加入一律为访客，明文仅在本机显示给你", res.TTLSeconds))
	return b.currentNetwork(input.NetworkID)
}

// RevokeInvite 按可见/可撤销范围撤销一枚 active 邀请记录；若为自己当前邀请码则同步清除本地明文。
func (b *LiveBackend) RevokeInvite(input RevokeInviteInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	rec, err := b.mgr.RevokeInvite(ctx, input.NetworkID, input.InviteID)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "撤销邀请码", err)
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("已撤销邀请记录 %s（状态：%s）：该邀请码立即失效，已加入的成员不受影响", shortID(rec.InviteID.String()), rec.Status))
	return b.currentNetwork(input.NetworkID)
}

/* ------------------------------ 自建隧道 ------------------------------ */

// CreateTunnel 创建自己的隧道（访客 FORBIDDEN；玩家每人 2 条配额；网络总上限 32；外部端口不得冲突）。
func (b *LiveBackend) CreateTunnel(input CreateTunnelInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	st, err := b.mgr.CreateTunnel(ctx, input.NetworkID, client.TunnelInput{
		Name:         input.Name,
		Protocol:     input.Protocol,
		LocalPort:    input.LocalPort,
		ExternalPort: input.ExternalPort,
	})
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "创建隧道", err)
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("已添加隧道「%s」（%s 本机 127.0.0.1:%d → 对外 :%d）", input.Name, strings.ToUpper(input.Protocol), input.LocalPort, input.ExternalPort))
	return networkDTO(st), nil
}

// UpdateTunnel 修改自己隧道的参数（仅所有者且非访客保留；锁/配额禁用不阻止改参数，隧道保持离线）。
func (b *LiveBackend) UpdateTunnel(input UpdateTunnelInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	st, err := b.mgr.UpdateTunnel(ctx, input.NetworkID, input.ServiceID, client.TunnelInput{
		ServiceID:    input.ServiceID,
		Name:         input.Name,
		Protocol:     input.Protocol,
		LocalPort:    input.LocalPort,
		ExternalPort: input.ExternalPort,
	})
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "更新隧道参数", err)
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("已更新隧道「%s」的参数（%s 本机 127.0.0.1:%d → 对外 :%d）；经该隧道的已有连接会被重置", input.Name, strings.ToUpper(input.Protocol), input.LocalPort, input.ExternalPort))
	return networkDTO(st), nil
}

// SetTunnelEnabled 启用/停用自己的隧道：访客保留一律拒绝；被锁/配额禁用不可启用（仍可停用），绝不绕过。
func (b *LiveBackend) SetTunnelEnabled(input SetTunnelEnabledInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	st, err := b.mgr.SetTunnelEnabled(ctx, input.NetworkID, input.ServiceID, input.Enabled)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "切换隧道启停", err)
	}
	action := "已停用"
	if input.Enabled {
		action = "已启用"
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("%s隧道（service_id=%s）", action, shortID(input.ServiceID)))
	return networkDTO(st), nil
}

// DeleteTunnel 删除隧道：所有者始终可删自有（含访客保留/被锁/配额禁用）；房主任意；管理员仅玩家/访客隧道。
func (b *LiveBackend) DeleteTunnel(input DeleteTunnelInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	name := input.ServiceID
	if before, ok := b.mgr.Status(input.NetworkID); ok && before.HasSnapshot {
		for _, t := range before.Snapshot.Tunnels {
			if t.ServiceID.String() == input.ServiceID {
				name = t.Name
				break
			}
		}
	}
	st, err := b.mgr.DeleteTunnel(ctx, input.NetworkID, input.ServiceID)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "删除隧道", err)
	}
	b.addLog("warn", input.NetworkID, fmt.Sprintf("已删除隧道「%s」：端口与配额占位释放，所有经它转发的连接已中断", name))
	return networkDTO(st), nil
}

// LockTunnel 禁用锁定他人隧道（房主：管理员/玩家隧道→host 级，可升级 admin 锁；管理员：仅玩家隧道→admin 级）。
func (b *LiveBackend) LockTunnel(input LockTunnelInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	st, err := b.mgr.LockTunnel(ctx, input.NetworkID, input.ServiceID)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "锁定隧道", err)
	}
	level := ""
	if st.HasSnapshot {
		for _, t := range st.Snapshot.Tunnels {
			if t.ServiceID.String() == input.ServiceID && t.Lock != nil {
				if t.Lock.Level == protocol.LockLevelHost {
					level = "房主级锁定（仅房主可解除）"
				} else {
					level = "管理员级锁定（管理员或房主可解除）"
				}
				break
			}
		}
	}
	b.addLog("warn", input.NetworkID, fmt.Sprintf("已禁用锁定隧道（service_id=%s）：%s；活动连接已回收，所有者不能启用被锁定的隧道", shortID(input.ServiceID), level))
	return networkDTO(st), nil
}

// UnlockTunnel 解除隧道锁定（房主可解 admin/host；管理员仅 admin 级）；解锁后按公式重算在线状态。
func (b *LiveBackend) UnlockTunnel(input UnlockTunnelInput) (Network, error) {
	ctx, cancel := b.contextWithTimeout(opTimeout)
	defer cancel()
	st, err := b.mgr.UnlockTunnel(ctx, input.NetworkID, input.ServiceID)
	if err != nil {
		return Network{}, b.opError(input.NetworkID, "解除隧道锁定", err)
	}
	b.addLog("info", input.NetworkID, fmt.Sprintf("已解除隧道锁定（service_id=%s）；若所有者已启用且未被配额禁用并在线，隧道会重新上线", shortID(input.ServiceID)))
	return networkDTO(st), nil
}

/* ------------------------------ 托盘批量开关 ------------------------------ */

// summarizeToggleResult 把客户端 ToggleResult 映射为界面/托盘提示摘要（部分失败如实报告，不伪造成全部成功）。
func summarizeToggleResult(res client.ToggleResult) TrayToggleResult {
	out := TrayToggleResult{
		Action:  res.Action,
		Changed: res.SucceededCount,
		Skipped: res.SkippedCount,
		Failed:  res.FailedCount,
	}
	if out.Action != "disabled" {
		out.Action = "enabled"
	}
	switch res.Action {
	case "disabled":
		out.Message = fmt.Sprintf("已关闭所有隧道：停用 %d 条自有隧道", res.SucceededCount)
	case "enabled":
		out.Message = fmt.Sprintf("已开启所有隧道：启用 %d 条自有隧道", res.SucceededCount)
	default:
		out.Message = "没有可开启或关闭的自有隧道"
	}
	if res.Action == "none" {
		return out
	}
	if res.SkippedCount > 0 {
		out.Message += fmt.Sprintf("，跳过 %d 条", res.SkippedCount)
	}
	if res.FailedCount > 0 {
		out.Message += fmt.Sprintf("，失败 %d 条", res.FailedCount)
		for _, item := range res.Items {
			if item.Outcome == "failed" {
				detail := strings.TrimSpace(item.Message)
				if detail == "" {
					detail = client.ErrorText(item.Code)
				}
				if detail == "" {
					detail = item.Code
				}
				if item.Name != "" {
					out.Message += fmt.Sprintf("（「%s」：%s）", item.Name, detail)
				} else {
					out.Message += fmt.Sprintf("（%s）", detail)
				}
				break
			}
		}
	}
	out.Message += "。"
	return out
}

// ToggleAllTunnels 执行托盘“开启所有隧道 / 关闭所有隧道”：只操作自己创建的非访客保留隧道；
// 开启时跳过被锁定/配额禁用/访客保留者（客户端核心逐项预检+服务端最终校验），部分失败如实计数。
func (b *LiveBackend) ToggleAllTunnels() (TrayToggleResult, error) {
	ctx, cancel := b.contextWithTimeout(toggleAllTimeout)
	defer cancel()
	res, err := b.mgr.ToggleAllTunnels(ctx)
	if err != nil {
		return TrayToggleResult{}, b.opError("", "托盘批量开关", err)
	}
	out := summarizeToggleResult(res)
	if res.Action != "none" {
		b.addLog("info", "", "托盘批量开关："+out.Message)
	}
	return out, nil
}

/* ------------------------------ 中继服务器（房主） ------------------------------ */

// SaveServer 新增或编辑中继服务器：
//   - ID 为空：新增（AddHostServer + 可选 RenameHostServer）；已存在同地址 → 明确报错；
//   - ID 非空：编辑（可改备注名、续/换建房密钥、在未被房主网络引用时改地址）。
//
// 明文建房密钥只作为入参传给客户端核心加密保存，DTO 只返回掩码 (hostKeyHint)。
func (b *LiveBackend) SaveServer(input SaveServerInput) (ServerProfile, error) {
	rawAddr := strings.TrimSpace(input.Address)
	if rawAddr == "" {
		return ServerProfile{}, errors.New("请输入服务器地址。")
	}
	norm, err := protocol.NormalizeServerAddress(rawAddr, 0)
	if err != nil || norm == "" {
		return ServerProfile{}, errors.New("服务器地址格式不正确：应为 host:port（例如 relay.example.com:443）。")
	}
	name := strings.TrimSpace(input.Name)
	oldID := strings.TrimSpace(input.ID)
	hostKey := strings.TrimSpace(input.HostKey)

	if oldID == "" {
		if _, exists := b.mgr.HostInfo(norm); exists {
			return ServerProfile{}, fmt.Errorf("服务器地址 %s 已存在，请直接编辑已有条目。", norm)
		}
		if hostKey == "" {
			return ServerProfile{}, errors.New("请输入建房密钥。")
		}
		hi, err := b.mgr.AddHostServer(norm, hostKey)
		if err != nil {
			return ServerProfile{}, localizeClientError(err)
		}
		if name != "" && name != hi.ServerName {
			if err := b.mgr.RenameHostServer(hi.ServerAddress, name); err != nil {
				return ServerProfile{}, localizeClientError(err)
			}
		}
		final, ok := b.mgr.HostInfo(norm)
		if !ok {
			final = hi
		}
		b.addLog("info", "", fmt.Sprintf("已添加中继服务器 %s（备注：%s）；首次连接前需探测并核对服务器证书指纹（TOFU）", final.ServerAddress, displayServerName(final)))
		return serverDTO(final), nil
	}

	oldInfo, ok := b.mgr.HostInfo(oldID)
	if !ok {
		return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
	}
	currentAddr := oldInfo.ServerAddress
	if norm != currentAddr {
		if _, exists := b.mgr.HostInfo(norm); exists {
			return ServerProfile{}, fmt.Errorf("服务器地址 %s 已存在，请直接编辑已有条目。", norm)
		}
		changed, err := b.mgr.ChangeHostServerAddress(currentAddr, norm)
		if err != nil {
			return ServerProfile{}, localizeClientError(err)
		}
		currentAddr = changed.ServerAddress
	}
	if hostKey != "" {
		if _, err := b.mgr.AddHostServer(currentAddr, hostKey); err != nil {
			return ServerProfile{}, localizeClientError(err)
		}
	}
	final, ok := b.mgr.HostInfo(currentAddr)
	if !ok {
		return ServerProfile{}, errors.New("服务器更新后无法读取配置，请刷新后重试。")
	}
	if final.ServerName != name {
		if err := b.mgr.RenameHostServer(currentAddr, name); err != nil {
			return ServerProfile{}, localizeClientError(err)
		}
		if refreshed, ok := b.mgr.HostInfo(currentAddr); ok {
			final = refreshed
		}
	}
	b.addLog("info", "", fmt.Sprintf("已更新中继服务器 %s（备注：%s）", final.ServerAddress, displayServerName(final)))
	return serverDTO(final), nil
}

func displayServerName(hi client.HostInfo) string {
	if hi.ServerName != "" {
		return hi.ServerName
	}
	return hi.ServerAddress
}

// DeleteServer 删除未被任何房主网络引用的中继服务器配置（被引用时客户端返回 HOST_IN_USE 中文说明）。
func (b *LiveBackend) DeleteServer(input DeleteServerInput) error {
	if err := b.mgr.RemoveHostServer(input.ID); err != nil {
		return localizeClientError(err)
	}
	b.addLog("warn", "", fmt.Sprintf("已删除中继服务器 %s 的本机配置（含加密保存的建房密钥与固定指纹）", input.ID))
	return nil
}

// ProbeServerFingerprint 仅握手探测服务器证书指纹（TOFU；不发送任何凭据），结果暂存为待确认。
func (b *LiveBackend) ProbeServerFingerprint(input ProbeServerFingerprintInput) (FingerprintResult, error) {
	ctx, cancel := b.contextWithTimeout(probeTimeout)
	defer cancel()
	fp, err := b.mgr.ProbeHostFingerprint(ctx, input.ServerID)
	if err != nil {
		return FingerprintResult{}, localizeClientError(err)
	}
	addr := input.ServerID
	if hi, ok := b.mgr.HostInfo(input.ServerID); ok {
		addr = hi.ServerAddress
	}
	b.addLog("info", "", fmt.Sprintf("已探测中继服务器 %s 的证书指纹 %s，等待你核对并固定（TOFU）", addr, shortFingerprint(fp.String())))
	return FingerprintResult{ServerID: addr, Address: addr, Fingerprint: fp.String()}, nil
}

// ConfirmServerFingerprint 在用户核对后固定服务器证书指纹（之后指纹变化会被拒绝）。
func (b *LiveBackend) ConfirmServerFingerprint(input ConfirmServerFingerprintInput) (ServerProfile, error) {
	raw := strings.TrimSpace(input.Fingerprint)
	fp, err := protocol.ParseFingerprint(raw)
	if err != nil {
		return ServerProfile{}, errors.New("指纹格式不正确：应为 64 位十六进制 SHA-256 指纹。")
	}
	if err := b.mgr.ConfirmHostFingerprint(input.ServerID, fp); err != nil {
		return ServerProfile{}, localizeClientError(err)
	}
	hi, ok := b.mgr.HostInfo(input.ServerID)
	if !ok {
		return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
	}
	b.addLog("success", "", fmt.Sprintf("已固定中继服务器 %s 的证书指纹 %s；之后指纹变化将被拒绝", hi.ServerAddress, shortFingerprint(hi.ServerFingerprint)))
	return serverDTO(hi), nil
}

func shortFingerprint(fp string) string {
	if len(fp) <= 16 {
		return fp
	}
	return fp[:8] + "…" + fp[len(fp)-8:]
}

func shortID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:6] + "…" + id[len(id)-4:]
}

/* ------------------------------ 日志 / 演示数据 ------------------------------ */

// ClearLogs 清空本机内存运行日志。
func (b *LiveBackend) ClearLogs() error {
	b.mu.Lock()
	b.logs = []LogEntry{}
	b.mu.Unlock()
	return nil
}

// ResetDemoData 仅浏览器预览的 TS Mock 可用；真实桌面后端不包含任何演示数据路径。
func (b *LiveBackend) ResetDemoData() (Bootstrap, error) {
	return Bootstrap{}, errors.New("真实模式不支持重置演示数据（桌面客户端不包含演示数据）")
}
