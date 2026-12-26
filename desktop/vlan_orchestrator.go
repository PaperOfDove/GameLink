package main

// vlan_orchestrator.go：桌面后端对 GameLinkVlanHelper 的编排（房间/租约 → IPC enable/update_lease/disable；数据帧双向转发）。
//
// 语义（docs/virtual-lan.md §12、docs/extensions.md §10）：
//   - 仅当用户已启用扩展且当前存在活动租约（Active && MyLease != nil && MyRoom != nil）时下发 enable/update_lease；
//   - 租约消失/断线/离开/被降级为访客/房间删除 → disable（保留服务，停用适配器/规则与转发）；
//   - 首次启用/服务版本不匹配 → 用户点击启用时才会 UAC 调起已验签用户目录内 helper 的 install --user-sid；
//     自动恢复（启动/重连/休眠唤醒）不额外触发 UAC，失败只报告错误；
//   - 主客户端退出时显式 disable 并断开 IPC（管道断开后 helper 也会立即清理）；
//   - 停用只发 disable 并断开当前会话，不卸载服务（卸载由用户明确确认后走 UAC uninstall）。

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/extmanifest"
	"github.com/game-link/game-link/pkg/protocol"
)

const (
	helperDialTimeout    = 10 * time.Second
	helperControlTimeout = 20 * time.Second
	helperDisableTimeout = 8 * time.Second
)

type helperInstallInfo struct {
	ServiceInstalled bool
	InstalledVersion string
	InstallDir       string
}

// helperRuntime 抽象 Windows 真实 helper 服务/UAC/命名管道（测试注入 fake）。
type helperRuntime interface {
	Supported() bool
	InstallInfo() (helperInstallInfo, error)
	CurrentUserSID() (string, error)
	ElevateInstall(ctx context.Context, helperExePath, userSID string) error
	ElevateUninstall(ctx context.Context, helperExePath string) error
	Dial(ctx context.Context) (io.ReadWriteCloser, error)
}

// unsupportedHelperRuntime 用于非 Windows 或未提供运行时的环境。
type unsupportedHelperRuntime struct{}

func (unsupportedHelperRuntime) Supported() bool { return false }
func (unsupportedHelperRuntime) InstallInfo() (helperInstallInfo, error) {
	return helperInstallInfo{}, nil
}
func (unsupportedHelperRuntime) CurrentUserSID() (string, error) {
	return "", errors.New("当前平台不支持虚拟局域网服务")
}
func (unsupportedHelperRuntime) ElevateInstall(context.Context, string, string) error {
	return errors.New("当前平台不支持安装虚拟局域网服务")
}
func (unsupportedHelperRuntime) ElevateUninstall(context.Context, string) error {
	return errors.New("当前平台不支持卸载虚拟局域网服务")
}
func (unsupportedHelperRuntime) Dial(context.Context) (io.ReadWriteCloser, error) {
	return nil, errors.New("当前平台不支持连接虚拟局域网服务")
}

type vlanOrchestrator struct {
	opMu sync.Mutex

	mu         sync.Mutex
	mgr        *extManager
	rt         helperRuntime
	listVLAN   func() []client.VLANStatus
	sendPacket func(networkID string, packet []byte) error
	triggerCh  chan struct{}
	stopCh     chan struct{}
	wg         sync.WaitGroup
	stopped    bool

	conn          *helperIPC
	currentCfg    *protocol.IPCLeaseConfig
	currentNet    string
	helperEnabled bool
	helperState   string
	ipcStatus     protocol.IPCStatus
	lastError     string
	lastStage     string
}

func newVLANOrchestrator(mgr *extManager, rt helperRuntime, listVLAN func() []client.VLANStatus, sendPacket func(string, []byte) error) *vlanOrchestrator {
	if rt == nil {
		rt = unsupportedHelperRuntime{}
	}
	o := &vlanOrchestrator{
		mgr:         mgr,
		rt:          rt,
		listVLAN:    listVLAN,
		sendPacket:  sendPacket,
		triggerCh:   make(chan struct{}, 1),
		stopCh:      make(chan struct{}),
		helperState: "disabled",
	}
	o.wg.Add(1)
	go o.worker()
	return o
}

func (o *vlanOrchestrator) worker() {
	defer o.wg.Done()
	for {
		select {
		case <-o.stopCh:
			return
		case <-o.triggerCh:
			for {
				o.opMu.Lock()
				o.mu.Lock()
				stopped := o.stopped
				o.mu.Unlock()
				if !stopped {
					ctx, cancel := context.WithTimeout(context.Background(), helperControlTimeout+15*time.Second)
					_ = o.reconcileLocked(ctx)
					cancel()
				}
				o.opMu.Unlock()
				select {
				case <-o.triggerCh:
					continue
				default:
				}
				break
			}
		}
	}
}

// TriggerReconcile 非阻塞请求按最新客户端 VLAN 状态对齐 helper（由客户端事件循环调用；不阻塞事件处理）。
func (o *vlanOrchestrator) TriggerReconcile() {
	if o == nil {
		return
	}
	select {
	case o.triggerCh <- struct{}{}:
	default:
	}
}

func (o *vlanOrchestrator) notifyChange() {
	if o != nil && o.mgr != nil {
		o.mgr.notify()
	}
}

func (o *vlanOrchestrator) inUse() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.conn != nil || o.helperEnabled
}

func (o *vlanOrchestrator) listVLANLocked() []client.VLANStatus {
	if o.listVLAN == nil {
		return nil
	}
	return o.listVLAN()
}

func (o *vlanOrchestrator) serverSupport() string {
	supported, unsupported := false, false
	for _, vs := range o.listVLANLocked() {
		if !vs.Connected {
			continue
		}
		if vs.Supported {
			supported = true
		} else if vs.CapabilityKnown || vs.StateKnown {
			unsupported = true
		}
	}
	if supported {
		return "supported"
	}
	if unsupported {
		return "unsupported"
	}
	return "unknown"
}

func (o *vlanOrchestrator) HelperStatus() HelperStatus {
	hs := HelperStatus{Supported: o != nil && o.rt != nil && o.rt.Supported(), State: "unknown"}
	if o == nil || o.rt == nil || !o.rt.Supported() {
		return hs
	}
	if info, err := o.rt.InstallInfo(); err == nil {
		hs.ServiceInstalled = info.ServiceInstalled
		hs.ServiceVersion = info.InstalledVersion
	}
	o.mu.Lock()
	hs.Connected = o.conn != nil
	state := o.helperState
	if o.conn == nil && state == "enabled" {
		state = "disabled"
	}
	if state == "" {
		state = "unknown"
	}
	hs.State = state
	st := o.ipcStatus
	hs.AdapterName = st.AdapterName
	hs.IP = st.IP
	hs.PrefixLen = st.PrefixLen
	hs.Subnet = st.Subnet
	hs.MTU = st.MTU
	hs.DiscoveryFirewall = st.DiscoveryFirewall
	hs.FirewallRules = st.FirewallRules
	hs.PacketStats = ExtensionPacketStats{
		FromTunPackets: st.PacketStats.FromTunPackets,
		FromTunBytes:   st.PacketStats.FromTunBytes,
		ToTunPackets:   st.PacketStats.ToTunPackets,
		ToTunBytes:     st.PacketStats.ToTunBytes,
		DroppedPackets: st.PacketStats.DroppedPackets,
	}
	hs.UpdatedAt = st.UpdatedAt
	hs.LastError = o.lastError
	o.mu.Unlock()
	return hs
}

func (o *vlanOrchestrator) setLastErrorLocked(msg string) {
	o.lastError = msg
	if msg != "" {
		o.helperState = "error"
	}
}

func (o *vlanOrchestrator) failRuntime(msg string) error {
	err := errors.New(msg)
	o.mu.Lock()
	o.setLastErrorLocked(msg)
	o.mu.Unlock()
	if o.mgr != nil {
		o.mgr.addLog("error", "client", msg)
	}
	return err
}

func (o *vlanOrchestrator) applyIPCStatusLocked(st protocol.IPCStatus) {
	o.ipcStatus = st
	o.helperState = st.State
	o.helperEnabled = st.State == protocol.IPCStateEnabled
	if st.LastError != nil {
		o.lastError = st.LastError.Error()
	} else if st.State != protocol.IPCStateError {
		o.lastError = ""
	}
}

// desiredLeaseConfig 从客户端核心缓存的 VLAN 状态推导 helper 应使用的权威租约配置（全局单房间）。
func desiredLeaseConfig(states []client.VLANStatus) (*protocol.IPCLeaseConfig, string, error) {
	for i := range states {
		vs := &states[i]
		if !(vs.Active && vs.Supported && vs.Connected && vs.Synced) || vs.MyLease == nil || vs.MyRoom == nil {
			continue
		}
		room, lease := vs.MyRoom, vs.MyLease
		prefix, err := netip.ParsePrefix(room.Subnet)
		if err != nil || !prefix.Addr().Is4() {
			return nil, "", fmt.Errorf("房间子网格式无效：%q", room.Subnet)
		}
		mtu := protocol.DefaultVLANCapability().MTU
		if vs.Capability != nil && vs.Capability.MTU >= protocol.VLANMinMTU && vs.Capability.MTU <= protocol.VLANMaxMTU {
			mtu = vs.Capability.MTU
		}
		nid, err := protocol.ParseNetworkID(vs.NetworkID)
		if err != nil {
			return nil, "", fmt.Errorf("网络标识无效：%v", err)
		}
		rid, err := protocol.ParseVLANRoomID(lease.RoomID.String())
		if err != nil {
			return nil, "", fmt.Errorf("房间标识无效：%v", err)
		}
		cfg := protocol.IPCLeaseConfig{
			NetworkID: nid,
			RoomID:    rid,
			IP:        lease.IP,
			PrefixLen: prefix.Bits(),
			Subnet:    room.Subnet,
			MTU:       mtu,
		}
		if err := cfg.Validate(); err != nil {
			return nil, "", err
		}
		return &cfg, vs.NetworkID, nil
	}
	return nil, "", nil
}

func (o *vlanOrchestrator) currentConn() *helperIPC {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.conn
}

func (o *vlanOrchestrator) connect(ctx context.Context) (*helperIPC, error) {
	o.mu.Lock()
	stopped := o.stopped
	o.mu.Unlock()
	if stopped {
		return nil, errors.New("客户端正在退出")
	}
	dialCtx, dialCancel := context.WithTimeout(ctx, helperDialTimeout)
	defer dialCancel()
	rwc, err := o.rt.Dial(dialCtx)
	if err != nil {
		return nil, fmt.Errorf("连接虚拟局域网服务失败：%v", err)
	}
	var ipc *helperIPC
	ipc = newHelperIPC(rwc,
		func(ev protocol.IPCEvent) { o.onEvent(ipc, ev) },
		func(pkt []byte) { o.onHelperData(ipc, pkt) },
		func(err error) { o.onConnClosed(ipc, err) },
	)
	helloCtx, helloCancel := context.WithTimeout(ctx, protocol.VLANIPCHandshakeTimeout)
	defer helloCancel()
	ack, err := ipc.Hello(helloCtx, o.mgr.opts.ClientVersion)
	if err != nil {
		ipc.Close()
		return nil, fmt.Errorf("虚拟局域网服务握手失败：%v", err)
	}
	o.mu.Lock()
	if o.stopped || o.conn != nil {
		o.mu.Unlock()
		ipc.Close()
		return nil, errors.New("虚拟局域网服务会话状态已变化，请重试")
	}
	o.conn = ipc
	o.ipcStatus = ack.Status
	o.helperState = ack.Status.State
	o.helperEnabled = false
	o.currentCfg = nil
	o.currentNet = ""
	o.lastStage = ""
	o.mu.Unlock()
	o.mgr.addLog("info", "helper", fmt.Sprintf("已连接虚拟局域网服务 v%s（服务名：%s）", ack.HelperVersion, ack.ServiceName))
	o.notifyChange()
	return ipc, nil
}

func (o *vlanOrchestrator) onConnClosed(ipc *helperIPC, err error) {
	o.mu.Lock()
	if o.conn != ipc {
		o.mu.Unlock()
		return
	}
	o.conn = nil
	o.currentCfg = nil
	o.currentNet = ""
	o.helperEnabled = false
	o.helperState = "disabled"
	o.mu.Unlock()
	msg := "虚拟局域网服务连接已断开"
	if err != nil {
		msg = err.Error()
	}
	o.mu.Lock()
	o.lastError = msg
	o.mu.Unlock()
	o.mgr.addLog("warn", "helper", msg)
	o.notifyChange()
	// 若仍处于用户启用状态且有活动租约，尝试自动重连（helper 重启/休眠后恢复）。
	o.TriggerReconcile()
}

func ipcEventLevel(level string) string {
	switch level {
	case protocol.IPCLogLevelDebug, protocol.IPCLogLevelInfo, protocol.IPCLogLevelWarn, protocol.IPCLogLevelError:
		return level
	default:
		return "info"
	}
}

func (o *vlanOrchestrator) onEvent(ipc *helperIPC, ev protocol.IPCEvent) {
	switch ev.Kind {
	case protocol.IPCEventKindLog:
		o.mgr.addLog(ipcEventLevel(ev.Level), "helper", ev.Message)
	case protocol.IPCEventKindError:
		msg := ev.Code
		if strings.TrimSpace(ev.Message) != "" {
			msg = ev.Code + ": " + ev.Message
		}
		o.mu.Lock()
		if o.conn == ipc {
			o.lastError = msg
			if o.ipcStatus.State != protocol.IPCStateError {
				// 保留当前 helper 状态，错误另行展示；随后的 state 事件会更新。
			}
		}
		o.mu.Unlock()
		o.mgr.addLog("error", "helper", msg)
		o.notifyChange()
	case protocol.IPCEventKindState:
		if ev.Status == nil {
			return
		}
		o.mu.Lock()
		if o.conn != ipc {
			o.mu.Unlock()
			return
		}
		prevState := o.helperState
		o.applyIPCStatusLocked(*ev.Status)
		o.mu.Unlock()
		level := "info"
		if ev.Status.State == protocol.IPCStateError {
			level = "error"
		}
		msg := fmt.Sprintf("虚拟局域网服务状态：%s（规则 %d 条）", ev.Status.State, ev.Status.FirewallRules)
		if ev.Status.LastError != nil {
			msg += "；" + ev.Status.LastError.Error()
		}
		o.mgr.addLog(level, "helper", msg)
		o.notifyChange()
		if ev.Status.State == protocol.IPCStateError || prevState != ev.Status.State {
			o.TriggerReconcile()
		}
	}
}

func (o *vlanOrchestrator) onHelperData(ipc *helperIPC, packet []byte) {
	o.mu.Lock()
	ok := o.conn == ipc && o.helperEnabled && o.currentNet != "" && o.currentCfg != nil
	netID := o.currentNet
	o.mu.Unlock()
	if !ok || o.sendPacket == nil {
		return
	}
	// 客户端核心校验源/目的/租约代次并分片发送到当前房间；失败静默丢弃（不可靠覆盖层）。
	_ = o.sendPacket(netID, append([]byte(nil), packet...))
}

// HandleInboundPacket 由客户端核心的 VLAN 接收回调调用（完整 IPv4 包），仅当前启用会话转发给 helper 写入 Wintun。
func (o *vlanOrchestrator) HandleInboundPacket(pkt client.VLANPacket) {
	o.mu.Lock()
	conn := o.conn
	enabled := o.helperEnabled
	cfg := o.currentCfg
	netID := o.currentNet
	o.mu.Unlock()
	if conn == nil || !enabled || cfg == nil {
		return
	}
	if !strings.EqualFold(pkt.NetworkID, netID) || !strings.EqualFold(pkt.RoomID, cfg.RoomID.String()) {
		return
	}
	// 队列满时丢弃新包，不阻塞客户端接收回调。
	conn.SendData(pkt.Packet)
}

func (o *vlanOrchestrator) callControl(ctx context.Context, conn *helperIPC, op string, cfg *protocol.IPCLeaseConfig) (protocol.IPCStatus, error) {
	reqCtx, cancel := context.WithTimeout(ctx, helperControlTimeout)
	defer cancel()
	return conn.Call(reqCtx, op, cfg, nil)
}

func (o *vlanOrchestrator) recordControlFailure(conn *helperIPC, action string, err error) error {
	msg := fmt.Sprintf("%s失败：%v", action, err)
	o.mu.Lock()
	closed := false
	select {
	case <-conn.closed:
		closed = true
	default:
	}
	if !closed {
		o.lastError = msg
		if o.conn == conn && o.ipcStatus.State == protocol.IPCStateEnabled {
			// helper 仍连接但最近一次操作失败：保留状态，错误单独展示。
		}
	}
	o.mu.Unlock()
	o.mgr.addLog("error", "helper", msg)
	o.notifyChange()
	return errors.New(msg)
}

// reconcileLocked 对齐期望状态；调用方必须持有 opMu。allowUAC 仅用于用户显式启用/修复。
func (o *vlanOrchestrator) reconcileLocked(ctx context.Context) error {
	o.mu.Lock()
	stopped := o.stopped
	o.mu.Unlock()
	if stopped {
		return nil
	}
	enabled := o.mgr.isEnabled()
	if !enabled {
		if o.currentConn() != nil {
			_ = o.disableAndClose(ctx, false)
		}
		return nil
	}
	version, _, _, err := o.mgr.installedHelper()
	if err != nil {
		o.failRuntime(err.Error())
		return err
	}
	if o.rt == nil || !o.rt.Supported() {
		return o.failRuntime("当前系统不支持虚拟局域网服务。")
	}
	if o.serverSupport() == "unsupported" {
		return o.failRuntime("当前中继服务器不支持虚拟局域网，请先升级服务端。")
	}
	info, err := o.rt.InstallInfo()
	if err != nil {
		return o.failRuntime("读取虚拟局域网服务状态失败：" + err.Error())
	}
	if !info.ServiceInstalled || info.InstalledVersion != version {
		return o.failRuntime(fmt.Sprintf("虚拟局域网服务未安装或版本不匹配（需要 v%s），请在扩展页点击启用。", version))
	}
	cfg, netID, derr := desiredLeaseConfig(o.listVLANLocked())
	if derr != nil {
		return o.failRuntime("虚拟局域网租约配置无效：" + derr.Error())
	}
	conn := o.currentConn()
	if conn == nil {
		if cfg == nil {
			// 无活动租约：无需连接/转发；清除“等待租约”类软错误，保持已启用待命状态。
			o.mu.Lock()
			if o.conn == nil {
				o.helperState = "disabled"
				if o.lastError != "" {
					o.lastError = ""
				}
			}
			o.mu.Unlock()
			return nil
		}
		var cerr error
		conn, cerr = o.connect(ctx)
		if cerr != nil {
			msg := cerr.Error()
			o.mu.Lock()
			o.lastError = msg
			o.helperState = "error"
			o.mu.Unlock()
			o.mgr.addLog("error", "client", msg)
			o.notifyChange()
			return cerr
		}
	}
	if cfg == nil {
		o.mu.Lock()
		wasEnabled := o.helperEnabled && o.conn == conn
		o.mu.Unlock()
		if wasEnabled {
			if _, err := o.callControl(ctx, conn, protocol.IPCOpDisable, nil); err != nil {
				return o.recordControlFailure(conn, "停用虚拟局域网", err)
			}
			o.mu.Lock()
			if o.conn == conn {
				o.applyIPCStatusLocked(protocol.IPCStatus{State: protocol.IPCStateDisabled, AdapterName: protocol.VLANAdapterName})
				o.ipcStatus.State = protocol.IPCStateDisabled
				o.ipcStatus.Enabled = false
				o.helperEnabled = false
				o.currentCfg = nil
				o.currentNet = ""
				o.lastError = ""
			}
			o.mu.Unlock()
			o.mgr.addLog("info", "client", "已释放虚拟局域网租约：适配器与规则已停用，服务保留")
			o.notifyChange()
		} else {
			o.mu.Lock()
			if o.conn == conn && o.lastError != "" && o.ipcStatus.State != protocol.IPCStateError {
				o.lastError = ""
			}
			o.mu.Unlock()
		}
		return nil
	}
	// 有活动租约：下发 enable / update_lease。
	o.mu.Lock()
	cur := o.currentCfg
	curNet := o.currentNet
	applied := o.conn == conn && o.helperEnabled && cur != nil && curNet != ""
	o.mu.Unlock()
	if applied && *cur == *cfg && curNet == netID {
		return nil
	}
	op := protocol.IPCOpEnable
	action := "启用虚拟局域网"
	if applied {
		op = protocol.IPCOpUpdateLease
		action = "更新虚拟局域网租约"
		if cur.NetworkID != cfg.NetworkID || cur.RoomID != cfg.RoomID {
			op = protocol.IPCOpEnable
			action = "切换虚拟局域网房间"
		}
	}
	st, err := o.callControl(ctx, conn, op, cfg)
	if err != nil {
		return o.recordControlFailure(conn, action, err)
	}
	o.mu.Lock()
	if o.conn == conn {
		o.applyIPCStatusLocked(st)
		cfgCopy := *cfg
		o.currentCfg = &cfgCopy
		o.currentNet = netID
		if !o.helperEnabled {
			o.lastError = ""
		}
	}
	o.mu.Unlock()
	if op == protocol.IPCOpEnable && !applied {
		o.mgr.addLog("success", "helper", fmt.Sprintf("虚拟局域网已运行：本机 %s（%s，MTU %d）", cfg.IP, cfg.Subnet, cfg.MTU))
	} else {
		o.mgr.addLog("info", "helper", fmt.Sprintf("虚拟局域网租约已更新：本机 %s（%s）", cfg.IP, cfg.Subnet))
	}
	o.notifyChange()
	return nil
}

func (o *vlanOrchestrator) disableAndClose(ctx context.Context, withRPC bool) error {
	o.mu.Lock()
	conn := o.conn
	o.conn = nil
	o.currentCfg = nil
	o.currentNet = ""
	o.helperEnabled = false
	o.helperState = "disabled"
	o.lastError = ""
	o.mu.Unlock()
	var result error
	if conn != nil {
		if withRPC {
			if _, err := o.callControl(ctx, conn, protocol.IPCOpDisable, nil); err != nil {
				result = fmt.Errorf("停用虚拟局域网未确认：%v", err)
				o.mgr.addLog("warn", "client", result.Error())
			}
		}
		conn.Close()
	}
	o.mu.Lock()
	o.ipcStatus = protocol.IPCStatus{State: protocol.IPCStateDisabled, AdapterName: protocol.VLANAdapterName}
	o.helperState = "disabled"
	o.mu.Unlock()
	o.notifyChange()
	return result
}

/* ------------------------------ 用户显式操作（App/Backend 绑定） ------------------------------ */

// EnableUser 用户点击启用：校验本机已安装文件/平台/服务端支持 → 必要时 UAC 安装/更新服务 → 持久化启用 → 对齐 helper。
func (o *vlanOrchestrator) EnableUser(ctx context.Context) (retErr error) {
	o.opMu.Lock()
	defer o.opMu.Unlock()
	o.mgr.setBusy("enabling", "正在启用虚拟局域网…")
	defer func() {
		message := "虚拟局域网扩展已启用"
		stage := "done"
		if retErr != nil {
			message = ""
			stage = ""
		}
		o.mgr.endBusy(stage, message, retErr)
	}()
	o.mu.Lock()
	stopped := o.stopped
	o.mu.Unlock()
	if stopped {
		return errors.New("客户端正在退出，无法启用扩展。")
	}
	if runtime := o.rt; runtime == nil || !runtime.Supported() {
		return errors.New("当前系统不支持虚拟局域网服务（仅支持 Windows）。")
	}
	if o.serverSupport() == "unsupported" {
		return errors.New("当前中继服务器不支持虚拟局域网，请先升级服务端。")
	}
	version, _, exe, err := o.mgr.installedHelper()
	if err != nil {
		return err
	}
	info, err := o.rt.InstallInfo()
	if err != nil {
		return fmt.Errorf("读取虚拟局域网服务状态失败：%v", err)
	}
	if !info.ServiceInstalled || info.InstalledVersion != version {
		sid, err := o.rt.CurrentUserSID()
		if err != nil {
			return fmt.Errorf("无法确定当前用户 SID：%v", err)
		}
		o.mgr.setStageInternal("enabling", "正在安装虚拟局域网服务（需要管理员授权）…")
		if err := o.rt.ElevateInstall(ctx, exe, sid); err != nil {
			return fmt.Errorf("安装虚拟局域网服务未完成：%v", err)
		}
		o.mgr.addLog("info", "client", fmt.Sprintf("虚拟局域网服务已安装（v%s）", version))
	}
	if err := o.mgr.persistEnabled(true); err != nil {
		return err
	}
	if err := o.reconcileLocked(ctx); err != nil {
		// 启用失败：恢复停用偏好并断开可能已建立的会话，保留已验证的用户文件与系统服务。
		_ = o.mgr.persistEnabled(false)
		_ = o.disableAndClose(context.Background(), false)
		return fmt.Errorf("启用失败：%v", err)
	}
	return nil
}

// DisableUser 用户点击停用：只发 IPC disable 并断开当前会话，保留服务与用户文件。
func (o *vlanOrchestrator) DisableUser(ctx context.Context) (retErr error) {
	o.opMu.Lock()
	defer o.opMu.Unlock()
	o.mgr.setBusy("disabling", "正在停用虚拟局域网…")
	defer func() {
		stage, message := "done", "虚拟局域网扩展已停用"
		if retErr != nil {
			stage, message = "", ""
		}
		o.mgr.endBusy(stage, message, retErr)
	}()
	o.mu.Lock()
	wasEnabled := o.mgr.isEnabled()
	o.mu.Unlock()
	rpcErr := o.disableAndClose(ctx, true)
	persistErr := o.mgr.persistEnabled(false)
	if rpcErr == nil && persistErr == nil {
		if wasEnabled {
			o.mgr.addLog("info", "client", "虚拟局域网扩展已停用（适配器与规则已停用，服务保留）")
		}
		return nil
	}
	if persistErr != nil {
		return persistErr
	}
	return rpcErr
}

// UninstallUser 用户确认卸载：先停用并断开 helper 会话 → 若服务已安装走 UAC uninstall → 删除用户扩展目录与状态。
// 任一步未完成都如实报告且不删除仍用于重试的本机文件/状态，不谎报已卸载。
func (o *vlanOrchestrator) UninstallUser(ctx context.Context) (retErr error) {
	o.opMu.Lock()
	defer o.opMu.Unlock()
	o.mgr.setBusy("uninstalling", "正在卸载虚拟局域网扩展…")
	defer func() {
		stage, message := "done", "虚拟局域网扩展已卸载"
		if retErr != nil {
			stage, message = "", ""
		}
		o.mgr.endBusy(stage, message, retErr)
	}()
	o.mu.Lock()
	stopped := o.stopped
	o.mu.Unlock()
	if stopped {
		return errors.New("客户端正在退出，无法卸载扩展。")
	}
	var problems []string
	if err := o.disableAndClose(ctx, true); err != nil {
		// 管道已断开；helper 在断开时也会清理。仍记录未确认项，避免假报成功。
		problems = append(problems, err.Error())
	}
	_ = o.mgr.persistEnabled(false)
	if o.rt != nil && o.rt.Supported() {
		info, ierr := o.rt.InstallInfo()
		if ierr != nil {
			problems = append(problems, "读取系统服务状态失败："+ierr.Error())
		} else if info.ServiceInstalled {
			exe := filepath.Join(info.InstallDir, extmanifest.VLANHelperExecutable)
			if info.InstallDir == "" {
				if _, _, userExe, herr := o.mgr.installedHelper(); herr == nil {
					exe = userExe
				}
			}
			if _, statErr := os.Stat(exe); statErr != nil {
				if _, _, userExe, herr := o.mgr.installedHelper(); herr == nil {
					exe = userExe
				}
			}
			o.mgr.setStageInternal("uninstalling", "正在移除系统服务（需要管理员授权）…")
			if _, statErr := os.Stat(exe); statErr != nil {
				problems = append(problems, "未找到用于卸载服务的 helper 可执行文件")
			} else if eerr := o.rt.ElevateUninstall(ctx, exe); eerr != nil {
				problems = append(problems, "系统服务卸载未完成："+eerr.Error())
			} else {
				o.mgr.addLog("info", "client", "虚拟局域网系统服务已移除")
			}
		}
	}
	if len(problems) > 0 {
		msg := "卸载未完成：" + strings.Join(problems, "；") + "。本机扩展文件与安装状态已保留，请处理后可重试卸载。"
		o.mgr.addLog("error", "client", msg)
		return errors.New(msg)
	}
	if err := o.mgr.removeUserInstall(); err != nil {
		msg := "卸载未完成：" + err.Error() + "。系统服务已移除，但本机扩展文件/状态可能未完全清理。"
		o.mgr.addLog("error", "client", msg)
		return errors.New(msg)
	}
	o.mu.Lock()
	o.helperState = "disabled"
	o.lastError = ""
	o.ipcStatus = protocol.IPCStatus{State: protocol.IPCStateDisabled, AdapterName: protocol.VLANAdapterName}
	o.mu.Unlock()
	return nil
}

// Shutdown 主客户端退出：停止后台对齐、显式 disable 并断开 IPC（不卸载服务、不发 UAC）。
func (o *vlanOrchestrator) Shutdown() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.stopped {
		o.mu.Unlock()
		return
	}
	o.stopped = true
	o.mu.Unlock()
	close(o.stopCh)
	o.wg.Wait()
	o.opMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), helperDisableTimeout)
	_ = o.disableAndClose(ctx, true)
	cancel()
	o.opMu.Unlock()
}
