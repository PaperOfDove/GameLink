package client

import (
	"context"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// HostInfo 是房主视角某个服务器的概览（地址、备注名、指纹固定状态、建房密钥脱敏提示、关联网络）。
type HostInfo struct {
	ServerAddress      string   `json:"server_address"`
	ServerName         string   `json:"server_name,omitempty"` // 备注名（用户可改）
	ServerFingerprint  string   `json:"server_fingerprint,omitempty"`
	FingerprintPinned  bool     `json:"fingerprint_pinned"`
	PendingFingerprint string   `json:"pending_fingerprint,omitempty"` // 已探测但尚未确认的指纹
	Pending            bool     `json:"pending"`
	HostKeyHint        string   `json:"host_key_hint,omitempty"` // 脱敏提示，如 "glhost_••••abcd"，绝不回显明文
	HostKeyID          string   `json:"host_key_id,omitempty"`   // 公钥短标识（16 位 hex）
	HasHostKey         bool     `json:"has_host_key"`
	NetworkIDs         []string `json:"network_ids"`
	CreatedAt          int64    `json:"created_at,omitempty"`
}

func (m *Manager) hostInfoLocked(addr string) HostInfo {
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return HostInfo{}
	}
	info := HostInfo{
		ServerAddress:     hp.ServerAddress,
		ServerName:        hp.ServerName,
		FingerprintPinned: !hp.ServerFingerprint.IsZero(),
		NetworkIDs:        []string{},
		CreatedAt:         hp.CreatedAt,
	}
	if info.FingerprintPinned {
		info.ServerFingerprint = hp.ServerFingerprint.String()
	}
	if pending, ok := m.pendingTOFU[addr]; ok {
		info.Pending = true
		info.PendingFingerprint = pending.String()
	}
	if key := m.secrets.HostKeyFor(addr); key != "" {
		info.HasHostKey = true
		info.HostKeyHint = hostKeyHintSafe(hp, key)
		if raw, err := protocol.ParseHostKey(key); err == nil {
			info.HostKeyID = protocol.HostKeyID(protocol.HostPublicKeyFromRaw(raw))
		}
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == addr {
			info.NetworkIDs = append(info.NetworkIDs, n.NetworkID.String())
		}
	}
	return info
}

// HostInfo 返回房主视角某个服务器的概览；未知服务器返回 false。
func (m *Manager) HostInfo(rawAddress string) (HostInfo, bool) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return HostInfo{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hostInfoLocked(addr), m.hostProfileLocked(addr) != nil
}

// HostInfos 返回全部房主服务器概览（按配置顺序）。
func (m *Manager) HostInfos() []HostInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]HostInfo, 0, len(m.cfg.Hosts))
	for i := range m.cfg.Hosts {
		out = append(out, m.hostInfoLocked(m.cfg.Hosts[i].ServerAddress))
	}
	return out
}

// AddHostServer 添加或更新一个房主服务器（地址规范化；建房密钥只保存脱敏派生的密文存储中，返回信息仅含掩码提示）。
// 已固定过指纹的服务器不会被重置为未确认；更换地址/服务器请使用 ChangeHostServerAddress 或移除后重新添加。
func (m *Manager) AddHostServer(rawAddress, hostKey string) (HostInfo, error) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		return HostInfo{}, wrapError(ErrCodeInvalidHostKey, apiErrorText(ErrCodeInvalidHostKey), true, err)
	}
	canonical := protocol.FormatHostKey(raw)
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return HostInfo{}, m.closedErr()
	}
	if m.hostProfileLocked(addr) == nil {
		m.cfg.Hosts = append(m.cfg.Hosts, config.HostProfile{ServerAddress: addr, CreatedAt: m.nowUnix()})
	}
	if m.secrets.HostKeys == nil {
		m.secrets.HostKeys = map[string]string{}
	}
	oldKey := m.secrets.HostKeys[addr]
	if oldKey != canonical {
		m.secrets.HostKeys[addr] = canonical
		if err := m.store.saveSecrets(m.secrets); err != nil {
			if oldKey == "" {
				delete(m.secrets.HostKeys, addr)
			} else {
				m.secrets.HostKeys[addr] = oldKey
			}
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
	if err != nil || addr == "" {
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
		return m.closedErr()
	}
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		return newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
	}
	if hp.ServerName == remarkName {
		return nil
	}
	old := hp.ServerName
	hp.ServerName = remarkName
	if err := m.store.saveConfig(m.cfg, m.opts.Now()); err != nil {
		hp.ServerName = old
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

// RemoveHostServer 删除一个未被任何房主网络引用的服务器档案：移除 HostProfile、清除加密存储中的建房密钥
// 与该地址的待确认指纹。仍有房主网络引用该服务器时拒绝（HOST_IN_USE）。
func (m *Manager) RemoveHostServer(rawAddress string) error {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return m.closedErr()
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
		return newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == addr {
			m.mu.Unlock()
			return newError(ErrCodeHostInUse, "仍有房主网络「"+n.Name+"」引用该服务器，无法删除；请先删除或移除相关网络", true)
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
		hs.stop()
		hs.waitDone()
	}
	return nil
}

// ChangeHostServerAddress 把未被任何房主网络引用的服务器档案迁移到新地址（移动 HostProfile 与建房密钥；
// 新地址须重新 Probe+Confirm 指纹）。仍有房主网络引用旧地址时拒绝（HOST_IN_USE）；新地址已存在时拒绝（HOST_EXISTS）。
func (m *Manager) ChangeHostServerAddress(oldRaw, newRaw string) (HostInfo, error) {
	oldAddr, err := protocol.NormalizeServerAddress(oldRaw, 0)
	if err != nil || oldAddr == "" {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "原服务器地址格式不正确", true, err)
	}
	newAddr, err := protocol.NormalizeServerAddress(newRaw, 0)
	if err != nil || newAddr == "" {
		return HostInfo{}, wrapError(ErrCodeInvalidArgument, "新服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return HostInfo{}, m.closedErr()
	}
	hp := m.hostProfileLocked(oldAddr)
	if hp == nil {
		m.mu.Unlock()
		return HostInfo{}, newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
	}
	if oldAddr == newAddr {
		info := m.hostInfoLocked(oldAddr)
		m.mu.Unlock()
		return info, nil
	}
	for _, n := range m.cfg.Networks {
		if n.Role == config.RoleHost && n.ServerAddress == oldAddr {
			m.mu.Unlock()
			return HostInfo{}, newError(ErrCodeHostInUse, "仍有房主网络「"+n.Name+"」引用该服务器，无法修改地址；请先删除或移除相关网络", true)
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
		hs.stop()
		hs.waitDone()
	}
	return info, nil
}

// ProbeHostFingerprint 仅以 TOFU TLS 握手探测服务器证书指纹并暂存为待确认（不发送任何凭据）。
func (m *Manager) ProbeHostFingerprint(ctx context.Context, rawAddress string) (protocol.Fingerprint, error) {
	var zero protocol.Fingerprint
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return zero, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确", true, err)
	}
	if m.isClosed() {
		return zero, m.closedErr()
	}
	if ctx == nil {
		ctx = context.Background()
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
		return zero, m.closedErr()
	}
	m.pendingTOFU[addr] = fp
	m.notifyLocked()
	m.mu.Unlock()
	return fp, nil
}

// PendingHostFingerprint 返回已探测但尚未确认的指纹（仅保存在内存中）。
func (m *Manager) PendingHostFingerprint(rawAddress string) (protocol.Fingerprint, bool) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return protocol.Fingerprint{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	fp, ok := m.pendingTOFU[addr]
	return fp, ok
}

// ConfirmHostFingerprint 由用户核对后固定指纹：observed 必须与最近一次 ProbeHostFingerprint 结果一致；
// 若已固定过不同指纹则拒绝（绝不静默替换）。成功后更新 HostProfile 与引用该服务器的房主网络。
func (m *Manager) ConfirmHostFingerprint(rawAddress string, observed protocol.Fingerprint) error {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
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
		return m.closedErr()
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
		return newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
	}
	if !hp.ServerFingerprint.IsZero() && hp.ServerFingerprint != observed {
		return newError(ErrCodeCertFingerprintMismatch, "服务器证书指纹与已固定值不一致（可能存在中间人攻击，或服务器已重装）；已拒绝更换指纹", true)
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

// CreateHostNetwork 在已固定指纹的房主服务器上创建新的持久化网络：本地生成 network_id/独占回环地址、
// 房主会话 NETWORK_CREATE → 等待网络在线后返回状态。失败时回滚本地新建档案。
func (m *Manager) CreateHostNetwork(ctx context.Context, rawAddress, name string) (NetworkStatus, error) {
	addr, err := protocol.NormalizeServerAddress(rawAddress, 0)
	if err != nil || addr == "" {
		return NetworkStatus{}, wrapError(ErrCodeInvalidArgument, "服务器地址格式不正确（应为 域名/IP[:端口]，默认端口 443）", true, err)
	}
	if !protocol.ValidName(name) {
		return NetworkStatus{}, newError(ErrCodeInvalidArgument, "网络名称不合法（1-96 字节，无首尾空白与控制字符）", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return NetworkStatus{}, m.closedErr()
	}
	hp := m.hostProfileLocked(addr)
	if hp == nil {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeHostNotFound, apiErrorText(ErrCodeHostNotFound), true)
	}
	if hp.ServerFingerprint.IsZero() {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeFingerprintNotConfirmed, apiErrorText(ErrCodeFingerprintNotConfirmed), true)
	}
	if m.secrets.HostKeyFor(addr) == "" {
		m.mu.Unlock()
		return NetworkStatus{}, newError(ErrCodeInvalidHostKey, apiErrorText(ErrCodeInvalidHostKey), true)
	}
	nid, nerr := m.newNetworkIDLocked()
	if nerr != nil {
		m.mu.Unlock()
		return NetworkStatus{}, wrapError(ErrCodeInternal, "生成 network_id 失败", true, nerr)
	}
	loopback, lerr := m.allocateLoopbackLocked()
	if lerr != nil {
		m.mu.Unlock()
		return NetworkStatus{}, wrapError(ErrCodeInternal, "分配回环映射地址失败", true, lerr)
	}
	now := m.nowUnix()
	p := config.NetworkProfile{
		NetworkID:         nid,
		Name:              name,
		Role:              config.RoleHost,
		ServerAddress:     addr,
		ServerFingerprint: hp.ServerFingerprint,
		LoopbackIP:        loopback,
		Enabled:           true,
		DeviceName:        m.deviceName,
		CreatedAt:         now,
	}
	m.cfg.Networks = append(m.cfg.Networks, p)
	m.pendingCreate[nid] = true
	if serr := m.store.saveConfig(m.cfg, m.opts.Now()); serr != nil {
		m.cfg.Networks = m.cfg.Networks[:len(m.cfg.Networks)-1]
		delete(m.pendingCreate, nid)
		m.mu.Unlock()
		return NetworkStatus{}, wrapError(ErrCodeInternal, "保存配置失败", true, serr)
	}
	rt := m.ensureRuntimeLocked(nid)
	rt.terminal = false
	rt.connected = false
	rt.hostOnline = false
	rt.errCode = ""
	rt.errMsg = ""
	rt.state = StateConnecting
	rt.updatedAt = now
	m.notifyLocked()
	m.emitLocked(Event{Type: EventStatus, NetworkID: nid.String()})
	m.mu.Unlock()

	m.ensureHostSession(addr)
	m.wakeHostSession(addr)

	waitCtx := ctx
	if _, ok := waitCtx.Deadline(); !ok {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(waitCtx, m.opts.ConnectTimeout+2*m.opts.RequestTimeout+5*time.Second)
		defer cancel()
	}
	if werr := m.waitNetwork(waitCtx, nid.String()); werr != nil {
		_ = m.removeNetworkCore(nid, EventNetworkRemoved)
		return NetworkStatus{}, werr
	}
	st, ok := m.Status(nid.String())
	if !ok {
		return NetworkStatus{}, newError(ErrCodeInternal, "网络创建后状态丢失", true)
	}
	return st, nil
}

// DeleteHostNetwork 显式永久删除房主网络：向服务端发送 NETWORK_DELETE（成功后服务端清除成员、邀请、隧道与
// 封禁指纹），随后移除本地档案并释放本机连接/监听。仅此方法与房主显式删除会删除服务端网络；
// StopNetwork/RemoveNetwork/Close 都不会。成员网络调用返回 NOT_HOST。
func (m *Manager) DeleteHostNetwork(ctx context.Context, networkID string) error {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if ctx == nil {
		ctx = context.Background()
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
	p := m.cfg.Networks[idx]
	if p.Role != config.RoleHost {
		m.mu.Unlock()
		return newError(ErrCodeNotHost, "只有房主网络可以永久删除；成员网络只能由房主删除或在本机移除（RemoveNetwork）", true)
	}
	s := m.hostSessions[p.ServerAddress]
	m.mu.Unlock()
	if s == nil || s.isStopped() {
		return newError(ErrCodeNotConnected, "网络尚未连接，无法删除；请先启动并等待在线", true)
	}
	if !s.isAttached(nid) {
		return newError(ErrCodeNotConnected, "网络尚未在当前房主连接上打开，无法删除；请稍后重试", true)
	}
	if _, derr := callNetworkData[protocol.NetworkDeleteData](m, ctx, nid, protocol.TypeNetworkDelete, &protocol.NetworkDeleteRequest{NetworkID: nid}); derr != nil {
		return toClientError(derr)
	}
	if rerr := m.removeNetworkCore(nid, EventNetworkDeleted); rerr != nil {
		return rerr
	}
	return nil
}
