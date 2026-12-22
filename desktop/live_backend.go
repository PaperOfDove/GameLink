package main

// LiveBackend 是桌面图形界面的真实后端：直接调用仓库根模块的 client.Manager。
//
//   - 会话、回环监听、邀请码、成员管理、TOFU 指纹固定与配置/密钥存储全部由 client 包实现；
//   - 敏感凭据（建房密钥、邀请密钥、设备种子）经 Windows DPAPI 加密后写入数据目录的 secrets.dat，
//     本文件从不读写这些明文密钥，只把用户输入交给 client.Manager，并从 HostInfo 读取掩码提示；
//   - 本文件额外负责：把 client 状态映射为界面 DTO、维护最近 500 条运行日志、持久化桌面偏好
//     （设备名 / 启动自动连接 / 邀请码档位与版次，均为非敏感信息）以及把错误转换为可直接展示的中文。
//
// 默认数据目录为客户端核心的默认值（Windows：%APPDATA%\GameLink）；可用环境变量
// GAMELINK_DATA_DIR 覆盖（仅用于隔离测试、便携运行或自动化验证）。

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// LiveOptions 配置 LiveBackend；零值字段使用生产默认值。
type LiveOptions struct {
	DataDir string
	// 以下字段用于测试注入更短的超时；生产构建保持零值（使用 client 默认与下方常量）。
	connectTimeout   time.Duration
	requestTimeout   time.Duration
	reconnectMin     time.Duration
	reconnectMax     time.Duration
	inviteWait       time.Duration
	createTimeout    time.Duration
	importTimeout    time.Duration
	probeTimeout     time.Duration
	disableEventLoop bool
}

type desktopPrefs struct {
	Version       int               `json:"version"`
	DeviceName    string            `json:"deviceName"`
	AutoConnect   bool              `json:"autoConnect"`
	InviteTTL     map[string]string `json:"inviteTtl,omitempty"`
	InviteVersion map[string]int    `json:"inviteVersion,omitempty"`
}

type memberSeen struct {
	Name   string
	Online bool
}

// LiveBackend 实现 Backend；可安全并发调用（Manager 自身线程安全，本结构体只用 mu 保护日志与元数据）。
type LiveBackend struct {
	mgr     *client.Manager
	dataDir string

	mu             sync.Mutex
	prefs          desktopPrefs
	logs           []LogEntry
	lastState      map[string]string
	lastHostOnline map[string]bool
	lastMembers    map[string]map[string]memberSeen
	lastServiceSig map[string]string
	lastListenSig  map[string]string

	events <-chan client.Event
	wg     sync.WaitGroup

	closeOnce sync.Once
	closeErr  error

	inviteWait    time.Duration
	createTimeout time.Duration
	importTimeout time.Duration
	probeTimeout  time.Duration
	noEventLoop   bool
}

const (
	defaultInviteWait    = 8 * time.Second
	defaultCreateTimeout = 25 * time.Second
	defaultImportTimeout = 30 * time.Second
	defaultProbeTimeout  = 15 * time.Second
)

func defaultDesktopPrefs() desktopPrefs {
	return desktopPrefs{
		Version:       1,
		DeviceName:    "我的电脑",
		AutoConnect:   true,
		InviteTTL:     map[string]string{},
		InviteVersion: map[string]int{},
	}
}

// loadDesktopPrefs 读取数据目录下的 desktop.json；文件缺失或损坏时回退默认值（不含任何敏感信息）。
func loadDesktopPrefs(dataDir string) desktopPrefs {
	prefs := defaultDesktopPrefs()
	data, err := os.ReadFile(filepath.Join(dataDir, desktopPrefsFileName))
	if err != nil {
		return prefs
	}
	var loaded desktopPrefs
	if err := json.Unmarshal(data, &loaded); err != nil || loaded.Version != 1 {
		return prefs
	}
	if strings.TrimSpace(loaded.DeviceName) == "" {
		loaded.DeviceName = prefs.DeviceName
	}
	if loaded.InviteTTL == nil {
		loaded.InviteTTL = map[string]string{}
	}
	if loaded.InviteVersion == nil {
		loaded.InviteVersion = map[string]int{}
	}
	return loaded
}

// NewLiveBackend 打开客户端核心并启动事件日志循环。
func NewLiveBackend(opts LiveOptions) (*LiveBackend, error) {
	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		d, err := client.DefaultDataDir()
		if err != nil {
			return nil, fmt.Errorf("无法确定客户端数据目录：%v", err)
		}
		dataDir = d
	}
	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("数据目录无效：%v", err)
	}
	dataDir = absDir
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("无法创建数据目录：%v", err)
	}
	if info, statErr := os.Stat(dataDir); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("数据目录无效：%s 不是目录", dataDir)
	}

	prefs := loadDesktopPrefs(dataDir)
	clientOpts := client.Options{DataDir: dataDir, AutoStart: false}
	if opts.connectTimeout > 0 {
		clientOpts.ConnectTimeout = opts.connectTimeout
	}
	if opts.requestTimeout > 0 {
		clientOpts.RequestTimeout = opts.requestTimeout
	}
	if opts.reconnectMin > 0 {
		clientOpts.ReconnectMinDelay = opts.reconnectMin
	}
	if opts.reconnectMax > 0 {
		clientOpts.ReconnectMaxDelay = opts.reconnectMax
	}
	mgr, err := client.NewManager(clientOpts)
	if err != nil {
		return nil, fmt.Errorf("初始化客户端核心失败：%v", err)
	}

	b := &LiveBackend{
		mgr:            mgr,
		dataDir:        dataDir,
		prefs:          prefs,
		logs:           []LogEntry{},
		lastState:      map[string]string{},
		lastHostOnline: map[string]bool{},
		lastMembers:    map[string]map[string]memberSeen{},
		lastServiceSig: map[string]string{},
		lastListenSig:  map[string]string{},
		inviteWait:     defaultInviteWait,
		createTimeout:  defaultCreateTimeout,
		importTimeout:  defaultImportTimeout,
		probeTimeout:   defaultProbeTimeout,
		noEventLoop:    opts.disableEventLoop,
	}
	if opts.inviteWait > 0 {
		b.inviteWait = opts.inviteWait
	}
	if opts.createTimeout > 0 {
		b.createTimeout = opts.createTimeout
	}
	if opts.importTimeout > 0 {
		b.importTimeout = opts.importTimeout
	}
	if opts.probeTimeout > 0 {
		b.probeTimeout = opts.probeTimeout
	}

	b.events = mgr.Subscribe()
	if !b.noEventLoop {
		b.wg.Add(1)
		go b.eventLoop()
	}

	statuses := mgr.Statuses()
	hostInfos := mgr.HostInfos()
	b.mu.Lock()
	b.addLogLocked("info", "", "", fmt.Sprintf("客户端已启动 · 密钥存储：%s · 数据目录：%s", b.secretStorageLabelLocked(), b.displayDataDirLocked()))
	b.addLogLocked("info", "", "", fmt.Sprintf("已载入 %d 个网络档案与 %d 台中继服务器配置", len(statuses), len(hostInfos)))
	b.mu.Unlock()

	if prefs.AutoConnect {
		mgr.StartEnabled()
	}
	return b, nil
}

// Close 关闭客户端核心（停止全部会话与本地监听）并等待事件循环退出。
func (b *LiveBackend) Close() error {
	if b == nil {
		return nil
	}
	b.closeOnce.Do(func() {
		if b.mgr != nil {
			b.closeErr = b.mgr.Close()
		}
		b.wg.Wait()
	})
	return b.closeErr
}

/* ------------------------------ 随机 / 错误 / 校验辅助 ------------------------------ */

func randHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// localizeError 把 client / protocol 错误转换为可直接展示的中文文案（不带 "CODE: " 前缀）。
func localizeError(err error) error {
	if err == nil {
		return nil
	}
	var ce *client.Error
	if errors.As(err, &ce) {
		if strings.TrimSpace(ce.Message) != "" {
			return errors.New(ce.Message)
		}
		return errors.New(ce.Code)
	}
	var ae *protocol.APIError
	if errors.As(err, &ae) {
		if strings.TrimSpace(ae.Message) != "" {
			return errors.New(ae.Message)
		}
		return fmt.Errorf("服务端返回错误（%s）", ae.Code)
	}
	return errors.New(err.Error())
}

func validateDisplayName(value, label string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("请输入%s。", label)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%s不能包含控制字符。", label)
		}
	}
	if len(value) > protocol.MaxNameBytes {
		return fmt.Errorf("%s过长（最多 %d 字节，约 32 个汉字）。", label, protocol.MaxNameBytes)
	}
	return nil
}

func validatePort(port int, label string) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%s必须是 1–65535 之间的整数。", label)
	}
	return nil
}

func looksLikeURLWithScheme(raw string) bool {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return false
	}
	for i, r := range raw[:idx] {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit && r != '+' && r != '-' && r != '.' {
			return false
		}
	}
	return true
}

// normalizeAddressForUI 规范化服务器地址为小写 host:port，并给出与前端一致的中文错误。
func normalizeAddressForUI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("请输入服务器地址。")
	}
	if looksLikeURLWithScheme(trimmed) {
		return "", errors.New("服务器地址格式应为 host:port，例如 relay.example.com:443（无需填写 https:// 等前缀）。")
	}
	normalized, err := protocol.NormalizeServerAddress(trimmed, 0)
	if err != nil {
		if len(trimmed) > 255 {
			return "", errors.New("服务器地址过长（最多 255 个字符）。")
		}
		return "", errors.New("服务器地址格式不正确，应为 host:port（例如 relay.example.com:443；IPv6 请使用方括号，例如 [2001:db8::1]:443）。")
	}
	return strings.ToLower(normalized), nil
}

// normalizeHostKey 校验建房密钥文本并返回规范小写形式；错误文案与前端一致（含全零密钥拒绝）。
func normalizeHostKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("请输入建房密钥。")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, protocol.HostKeyPrefix) {
		return "", errors.New("建房密钥格式不正确：应以 glhost_ 开头，后接 52 位 z-base-32 字符。")
	}
	body := lower[len(protocol.HostKeyPrefix):]
	if len(body) != 52 {
		return "", fmt.Errorf("建房密钥长度不正确：glhost_ 后应恰好为 52 位字符（当前 %d 位）。", len(body))
	}
	const alphabet = "ybndrfg8ejkmcpqxot1uwisza345h769"
	for _, r := range body {
		if !strings.ContainsRune(alphabet, r) {
			return "", errors.New("建房密钥包含无效字符：仅允许 z-base-32 字母表（y b n d r f g 8 e j k m c p q x o t 1 u w i s z a 3 4 5 h 7 6 9）。")
		}
	}
	if body == strings.Repeat("y", 52) {
		return "", errors.New("建房密钥无效：不能使用全零密钥。")
	}
	rawKey, err := protocol.ParseHostKey(lower)
	if err != nil {
		return "", errors.New("建房密钥无效：不能使用全零密钥。")
	}
	return strings.ToLower(protocol.FormatHostKey(rawKey)), nil
}

func formatFingerprint(fpHex string) string {
	clean := strings.ToLower(fpHex)
	pairs := make([]string, 0, 8)
	for i := 0; i+2 <= len(clean) && len(pairs) < 8; i += 2 {
		pairs = append(pairs, clean[i:i+2])
	}
	if len(pairs) == 0 {
		return ""
	}
	out := strings.Join(pairs, ":")
	if len(clean) > 16 {
		out += ":…"
	}
	return out
}

func parseTTL(ttl string) (time.Duration, string, error) {
	switch ttl {
	case "1d":
		return client.TTL1Day, "1d", nil
	case "3d":
		return client.TTL3Days, "3d", nil
	case "7d":
		return client.TTL7Days, "7d", nil
	case "never":
		return client.TTLNever, "never", nil
	default:
		return 0, "", errors.New("邀请码有效期无效。")
	}
}

func ttlLabel(ttl string) string {
	switch ttl {
	case "1d":
		return "1 日"
	case "3d":
		return "3 日"
	case "7d":
		return "7 日"
	default:
		return "长期"
	}
}

// inferTTL 根据邀请码摘要反推有效期档位（client-dev 确认：ExpiresAt - UpdatedAt ≈ 所选 TTL，δ 很小）。
func inferTTL(expiresAt, updatedAt int64) string {
	if expiresAt == 0 {
		return "never"
	}
	delta := expiresAt - updatedAt
	if delta <= 0 {
		return "7d"
	}
	const (
		day = int64(86400)
	)
	candidates := []struct {
		key string
		val int64
	}{
		{"1d", day},
		{"3d", 3 * day},
		{"7d", 7 * day},
	}
	bestKey := "7d"
	bestDiff := int64(1<<62 - 1)
	for _, c := range candidates {
		diff := delta - c.val
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			bestKey = c.key
		}
	}
	return bestKey
}

/* ------------------------------ 数据目录展示与桌面偏好 ------------------------------ */

func (b *LiveBackend) displayDataDirLocked() string {
	dir := filepath.Clean(b.dataDir)
	if base, err := os.UserConfigDir(); err == nil {
		base = filepath.Clean(base)
		if strings.EqualFold(dir, filepath.Join(base, "GameLink")) {
			return `%APPDATA%\GameLink`
		}
		if rel, relErr := filepath.Rel(base, dir); relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return `%APPDATA%\` + rel
		}
	}
	return dir
}

func (b *LiveBackend) secretStorageLabelLocked() string {
	switch b.mgr.SecretStoreName() {
	case "dpapi":
		return "Windows DPAPI（secrets.dat）"
	case "file-test-fallback":
		return "测试回退存储（file-test-fallback，仅非 Windows 测试）"
	default:
		return b.mgr.SecretStoreName()
	}
}

func (b *LiveBackend) savePrefsLocked() error {
	data, err := json.MarshalIndent(b.prefs, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(b.dataDir, desktopPrefsFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

/* ------------------------------ 日志 ------------------------------ */

func (b *LiveBackend) addLogLocked(level, networkID, networkName, message string) {
	if networkName == "" {
		networkName = "系统"
	}
	b.logs = append(b.logs, LogEntry{
		ID:          "log_" + randHex(6),
		TS:          time.Now().UnixMilli(),
		Level:       level,
		NetworkID:   networkID,
		NetworkName: networkName,
		Message:     message,
	})
	if len(b.logs) > 500 {
		trimmed := make([]LogEntry, 500)
		copy(trimmed, b.logs[len(b.logs)-500:])
		b.logs = trimmed
	}
}

func (b *LiveBackend) logForEventLocked(level string, ev client.Event, st *client.NetworkStatus, message string) {
	networkID := ev.NetworkID
	networkName := ""
	if st != nil {
		networkName = st.Name
	}
	b.addLogLocked(level, networkID, networkName, message)
}

func (b *LiveBackend) eventLoop() {
	defer b.wg.Done()
	for ev := range b.events {
		b.handleEvent(ev)
	}
}

func (b *LiveBackend) handleEvent(ev client.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := ev.Status
	if st == nil && ev.NetworkID != "" {
		if s, ok := b.mgr.Status(ev.NetworkID); ok {
			st = &s
		}
	}
	switch ev.Type {
	case client.EventStatus:
		if st != nil {
			b.logStatusTransitionLocked(*st)
		}
	case client.EventRoom:
		if st != nil {
			b.logRoomChangeLocked(*st)
		}
	case client.EventKicked:
		name := networkDisplayName(st, ev.NetworkID)
		b.logForEventLocked("error", ev, st, fmt.Sprintf("你已被房主移出网络「%s」，已停止自动重连；请联系房主获取新的邀请码后重新导入", name))
	case client.EventRoomClosed:
		name := networkDisplayName(st, ev.NetworkID)
		b.logForEventLocked("warn", ev, st, fmt.Sprintf("房主已关闭房间「%s」，已停止自动重连；如需再次加入请联系房主获取新的邀请码", name))
	case client.EventGoingAway:
		name := networkDisplayName(st, ev.NetworkID)
		b.logForEventLocked("warn", ev, st, fmt.Sprintf("中继服务器即将停机或重启，网络「%s」将在稍后自动重连", name))
	case client.EventInvite:
		// 邀请码生成/更换由 GenerateInvite 方法显式记录，避免重复。
	default:
		// 未知事件忽略（向前兼容）。
	}
}

func networkDisplayName(st *client.NetworkStatus, networkID string) string {
	if st != nil && st.Name != "" {
		return st.Name
	}
	if networkID != "" {
		return "网络 " + networkID[:min(8, len(networkID))]
	}
	return "网络"
}

func (b *LiveBackend) logStatusTransitionLocked(st client.NetworkStatus) {
	nid := st.NetworkID
	name := st.Name
	state := string(st.State)
	prev, seen := b.lastState[nid]

	if prev != state {
		switch st.State {
		case client.StateConnecting:
			if prev != string(client.StateReconnecting) {
				b.addLogLocked("info", nid, name, fmt.Sprintf("网络「%s」正在连接中继服务器 %s…", name, st.ServerAddress))
			}
		case client.StateOnline:
			var msg string
			switch {
			case prev == string(client.StateReconnecting):
				if st.Role == string(protocol.RoleHost) {
					msg = fmt.Sprintf("网络「%s」已重新连接中继，房间在线", name)
				} else {
					msg = fmt.Sprintf("网络「%s」已重新连接，回环转发已恢复", name)
				}
			case st.Role == string(protocol.RoleHost):
				msg = fmt.Sprintf("网络「%s」已连接中继并在线，房间已开启", name)
			default:
				msg = fmt.Sprintf("网络「%s」已上线，回环转发已就绪", name)
			}
			b.addLogLocked("success", nid, name, msg)
		case client.StateReconnecting:
			b.addLogLocked("warn", nid, name, fmt.Sprintf("网络「%s」与中继的连接中断，正在自动重连…", name))
		case client.StateError:
			msg := st.ErrorMessage
			if msg == "" {
				msg = st.ErrorCode
			}
			if msg == "" {
				msg = "未知错误"
			}
			b.addLogLocked("error", nid, name, fmt.Sprintf("网络「%s」异常：%s", name, msg))
		case client.StateStopped:
			if seen && prev != string(client.StateStopped) {
				b.addLogLocked("info", nid, name, fmt.Sprintf("网络「%s」已停止", name))
			}
		}
	}

	// 成员网络：房主离线/重新上线提示（仅在线状态且前后均为在线时记录）。
	if st.State == client.StateOnline && st.Role == string(protocol.RoleMember) {
		prevHost, hostSeen := b.lastHostOnline[nid]
		if seen && prev == string(client.StateOnline) && hostSeen && prevHost != st.HostOnline {
			if st.HostOnline {
				b.addLogLocked("success", nid, name, fmt.Sprintf("房主已重新上线，网络「%s」可正常转发", name))
			} else {
				b.addLogLocked("warn", nid, name, fmt.Sprintf("房主当前离线，网络「%s」保持连接并等待房主重新上线", name))
			}
		}
	}

	// 成员侧本机回环监听失败提示。
	if len(st.ListenErrors) > 0 {
		parts := make([]string, 0, len(st.ListenErrors))
		for _, le := range st.ListenErrors {
			parts = append(parts, fmt.Sprintf("%s %s（%s）", strings.ToUpper(le.Protocol), le.Address, le.Error))
		}
		sig := strings.Join(parts, "；")
		if b.lastListenSig[nid] != sig {
			b.lastListenSig[nid] = sig
			b.addLogLocked("warn", nid, name, fmt.Sprintf("网络「%s」部分本机回环端口监听失败（后台会自动重试）：%s", name, sig))
		}
	} else {
		b.lastListenSig[nid] = ""
	}

	b.lastState[nid] = state
	b.lastHostOnline[nid] = st.HostOnline
}

func (b *LiveBackend) logRoomChangeLocked(st client.NetworkStatus) {
	nid := st.NetworkID
	name := st.Name
	if st.Role == string(protocol.RoleHost) {
		cur := make(map[string]memberSeen, len(st.Members))
		for _, m := range st.Members {
			cur[m.MemberID.String()] = memberSeen{Name: m.DeviceName, Online: m.Online}
		}
		prev, hadPrev := b.lastMembers[nid]
		if !hadPrev {
			prev = map[string]memberSeen{}
		}
		for id, m := range cur {
			old, existed := prev[id]
			switch {
			case !existed:
				b.addLogLocked("success", nid, name, fmt.Sprintf("成员「%s」已加入网络", m.Name))
			case old.Online != m.Online:
				if m.Online {
					b.addLogLocked("success", nid, name, fmt.Sprintf("成员「%s」已上线", m.Name))
				} else {
					b.addLogLocked("warn", nid, name, fmt.Sprintf("成员「%s」已下线", m.Name))
				}
			}
		}
		for id, old := range prev {
			if _, exists := cur[id]; !exists {
				b.addLogLocked("warn", nid, name, fmt.Sprintf("成员「%s」已离开网络", old.Name))
			}
		}
		b.lastMembers[nid] = cur
		return
	}

	// 成员网络：可用服务列表变化提示（首次快照不记录）。
	sigParts := make([]string, 0, len(st.Services))
	for _, s := range st.Services {
		sigParts = append(sigParts, fmt.Sprintf("%s/%s/%d/%d", s.ServiceID, s.Protocol, s.LocalPort, s.ExternalPort))
	}
	sig := strings.Join(sigParts, "|")
	if prevSig, ok := b.lastServiceSig[nid]; ok && prevSig != sig {
		b.addLogLocked("info", nid, name, fmt.Sprintf("网络「%s」的可用服务已更新（共 %d 个）", name, len(st.Services)))
	}
	b.lastServiceSig[nid] = sig
}

/* ------------------------------ DTO 构建 ------------------------------ */

func serverDTOFromHostInfo(hi client.HostInfo) ServerProfile {
	dto := ServerProfile{
		ID:                hi.ServerAddress,
		Address:           hi.ServerAddress,
		Name:              hi.ServerName,
		HostKeyHint:       hi.HostKeyHint,
		HasHostKey:        hi.HasHostKey,
		HostKeyID:         hi.HostKeyID,
		FingerprintPinned: hi.FingerprintPinned,
		CreatedAt:         hi.CreatedAt,
	}
	if hi.FingerprintPinned && hi.ServerFingerprint != "" {
		dto.Fingerprint = hi.ServerFingerprint
	} else if hi.Pending && hi.PendingFingerprint != "" {
		dto.Fingerprint = hi.PendingFingerprint
		dto.Pending = true
	}
	return dto
}

func (b *LiveBackend) buildNetworkDTO(st client.NetworkStatus, hostNames map[string]string, ttlHint string, inviteVersion int) Network {
	n := Network{
		ID:            st.NetworkID,
		Name:          st.Name,
		Role:          st.Role,
		ServerAddress: st.ServerAddress,
		ServerName:    hostNames[st.ServerAddress],
		LoopbackIP:    st.LoopbackIP,
		Enabled:       st.Enabled && st.State != client.StateStopped,
		StatusMessage: st.ErrorMessage,
		Services:      make([]Service, 0, len(st.Services)),
		Members:       []Member{},
		Invite:        nil,
		DeviceName:    st.DeviceName,
		LatencyMs:     nil,
		HostOnline:    st.HostOnline,
		ErrorCode:     st.ErrorCode,
	}
	if st.Role == string(protocol.RoleHost) {
		n.ServerID = st.ServerAddress
	}
	switch st.State {
	case client.StateOnline:
		n.Status = "running"
	case client.StateConnecting:
		n.Status = "connecting"
	case client.StateReconnecting:
		n.Status = "reconnecting"
	case client.StateError:
		n.Status = "error"
	default:
		n.Status = "stopped"
	}

	for _, s := range st.Services {
		n.Services = append(n.Services, Service{
			ID:           s.ServiceID,
			Name:         s.Name,
			Protocol:     s.Protocol,
			LocalPort:    s.LocalPort,
			ExternalPort: s.ExternalPort,
		})
	}
	if st.Role == string(protocol.RoleHost) {
		for _, m := range st.Members {
			n.Members = append(n.Members, Member{
				ID:         m.MemberID.String(),
				DeviceName: m.DeviceName,
				Online:     m.Online,
				JoinedAt:   m.JoinedAt,
				LastSeenAt: m.LastSeenAt,
			})
		}
		if st.Invite != nil && st.Invite.Available {
			if res, err := b.mgr.CurrentInvite(st.NetworkID); err == nil {
				ttl := ttlHint
				if ttl == "" {
					ttl = inferTTL(res.ExpiresAt, res.UpdatedAt)
				}
				version := inviteVersion
				if version <= 0 {
					version = 1
				}
				n.Invite = &InviteInfo{
					Code:      res.Code,
					TTL:       ttl,
					ExpiresAt: res.ExpiresAt,
					UpdatedAt: res.UpdatedAt,
					Version:   version,
				}
			}
		}
	} else {
		for _, le := range st.ListenErrors {
			n.ListenErrors = append(n.ListenErrors, fmt.Sprintf("%s %s：%s", strings.ToUpper(le.Protocol), le.Address, le.Error))
		}
	}
	return n
}

func (b *LiveBackend) aboutLocked() AboutInfo {
	return AboutInfo{
		Version:      appVersion,
		Channel:      liveChannel,
		Runtime:      "wails",
		WailsVersion: wailsVersion,
		GoVersion:    runtime.Version(),
		Platform:     "Windows",
		Arch:         runtime.GOARCH,
		Frontend:     "React 19 · Vite · TypeScript",
		Storage:      b.secretStorageLabelLocked() + " · 数据目录 " + b.displayDataDirLocked(),
	}
}

func (b *LiveBackend) snapshot() Bootstrap {
	hostInfos := b.mgr.HostInfos()
	hostNames := make(map[string]string, len(hostInfos))
	servers := make([]ServerProfile, 0, len(hostInfos))
	for _, hi := range hostInfos {
		hostNames[hi.ServerAddress] = hi.ServerName
		servers = append(servers, serverDTOFromHostInfo(hi))
	}
	statuses := b.mgr.Statuses()

	b.mu.Lock()
	ttlCopy := make(map[string]string, len(b.prefs.InviteTTL))
	for k, v := range b.prefs.InviteTTL {
		ttlCopy[k] = v
	}
	verCopy := make(map[string]int, len(b.prefs.InviteVersion))
	for k, v := range b.prefs.InviteVersion {
		verCopy[k] = v
	}
	prefs := b.prefs
	prefs.InviteTTL = nil
	prefs.InviteVersion = nil
	about := b.aboutLocked()
	b.mu.Unlock()

	networks := make([]Network, 0, len(statuses))
	for _, st := range statuses {
		networks = append(networks, b.buildNetworkDTO(st, hostNames, ttlCopy[st.NetworkID], verCopy[st.NetworkID]))
	}

	b.mu.Lock()
	logs := append([]LogEntry{}, b.logs...)
	b.mu.Unlock()

	limits := protocol.DefaultLimits()
	return Bootstrap{
		Mode:  "live",
		About: about,
		Limits: Limits{
			LoopbackCidr:       loopbackCidr,
			MaxServicesPerRoom: limits.MaxServicesPerRoom,
			MaxMembersPerRoom:  limits.MaxMembersPerRoom,
			MaxNameBytes:       protocol.MaxNameBytes,
		},
		Preferences: Preferences{DeviceName: prefs.DeviceName, AutoConnect: prefs.AutoConnect},
		Servers:     servers,
		Networks:    networks,
		Logs:        logs,
		Demo:        nil,
	}
}

// networkSnapshot 返回指定网络的最新 DTO（带当前邀请码/档位/版次）。
func (b *LiveBackend) networkSnapshot(networkID string) (Network, error) {
	st, ok := b.mgr.Status(networkID)
	if !ok {
		return Network{}, errors.New("网络不存在或已被删除，请刷新后重试。")
	}
	hostNames := map[string]string{}
	for _, hi := range b.mgr.HostInfos() {
		hostNames[hi.ServerAddress] = hi.ServerName
	}
	b.mu.Lock()
	ttl := b.prefs.InviteTTL[networkID]
	ver := b.prefs.InviteVersion[networkID]
	b.mu.Unlock()
	return b.buildNetworkDTO(st, hostNames, ttl, ver), nil
}

func (b *LiveBackend) networkName(networkID string) string {
	if st, ok := b.mgr.Status(networkID); ok {
		return st.Name
	}
	return ""
}

/* ------------------------------ Backend 实现 ------------------------------ */

func (b *LiveBackend) GetBootstrap() (Bootstrap, error) {
	return b.snapshot(), nil
}

func (b *LiveBackend) UpdatePreferences(in UpdatePreferencesInput) (Preferences, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if in.DeviceName != nil {
		value := strings.TrimSpace(*in.DeviceName)
		if err := validateDisplayName(value, "设备名称"); err != nil {
			return Preferences{}, err
		}
		b.prefs.DeviceName = value
	}
	if in.AutoConnect != nil {
		b.prefs.AutoConnect = *in.AutoConnect
	}
	if err := b.savePrefsLocked(); err != nil {
		return Preferences{}, fmt.Errorf("保存本机偏好失败：%v", err)
	}
	b.addLogLocked("info", "", "", "已更新本机设置")
	return Preferences{DeviceName: b.prefs.DeviceName, AutoConnect: b.prefs.AutoConnect}, nil
}

func (b *LiveBackend) ClearLogs() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.logs = []LogEntry{}
	return nil
}

// ResetDemoData 真实模式不支持移除演示数据后的重置操作。
func (b *LiveBackend) ResetDemoData() (Bootstrap, error) {
	return Bootstrap{}, errors.New("真实模式不支持重置演示数据。")
}

/* ---------- 中继服务器与 TOFU 指纹 ---------- */

func (b *LiveBackend) SaveServer(in SaveServerInput) (ServerProfile, error) {
	rawAddr := strings.TrimSpace(in.Address)
	if strings.TrimSpace(in.ID) == "" && rawAddr == "" && strings.TrimSpace(in.HostKey) == "" {
		return ServerProfile{}, errors.New("请输入服务器地址。")
	}
	address, err := normalizeAddressForUI(in.Address)
	if err != nil {
		return ServerProfile{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name != "" {
		if err := validateDisplayName(name, "服务器备注"); err != nil {
			return ServerProfile{}, err
		}
	}
	rawKey := strings.TrimSpace(in.HostKey)
	canonicalKey := ""
	if rawKey != "" {
		canonicalKey, err = normalizeHostKey(rawKey)
		if err != nil {
			return ServerProfile{}, err
		}
	}

	infos := b.mgr.HostInfos()
	existingIdx := -1
	if in.ID != "" {
		for i := range infos {
			if infos[i].ServerAddress == in.ID {
				existingIdx = i
				break
			}
		}
		if existingIdx < 0 {
			return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
		}
	}
	if existingIdx >= 0 {
		existing := infos[existingIdx]
		if address != existing.ServerAddress {
			// 被房主网络引用时核心会拒绝；未引用时由核心迁移档案/密钥/备注，并清除旧地址待确认指纹。
			updated, changeErr := b.mgr.ChangeHostServerAddress(existing.ServerAddress, address)
			if changeErr != nil {
				return ServerProfile{}, localizeError(changeErr)
			}
			existing = updated
		}
		if name != existing.ServerName {
			if err := b.mgr.RenameHostServer(existing.ServerAddress, name); err != nil {
				return ServerProfile{}, localizeError(err)
			}
		}
		if canonicalKey != "" {
			if _, err := b.mgr.AddHostServer(existing.ServerAddress, canonicalKey); err != nil {
				return ServerProfile{}, localizeError(err)
			}
		}
		finalInfo, ok := b.mgr.HostInfo(existing.ServerAddress)
		if !ok {
			return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
		}
		b.mu.Lock()
		b.addLogLocked("info", "", "", fmt.Sprintf("已更新中继服务器 %s", finalInfo.ServerAddress))
		b.mu.Unlock()
		return serverDTOFromHostInfo(finalInfo), nil
	}

	if canonicalKey == "" {
		return ServerProfile{}, errors.New("请输入建房密钥。")
	}
	// 其它服务器已占用同一地址（大小写/端口规范化后相同）。
	for _, hi := range infos {
		if strings.EqualFold(hi.ServerAddress, address) {
			return ServerProfile{}, fmt.Errorf("服务器地址 %s 已存在，请直接编辑已有条目。", address)
		}
	}
	if _, err := b.mgr.AddHostServer(address, canonicalKey); err != nil {
		return ServerProfile{}, localizeError(err)
	}
	if name != "" {
		if err := b.mgr.RenameHostServer(address, name); err != nil {
			return ServerProfile{}, localizeError(err)
		}
	}
	info, ok := b.mgr.HostInfo(address)
	if !ok {
		return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
	}
	b.mu.Lock()
	b.addLogLocked("info", "", "", fmt.Sprintf("已添加中继服务器 %s（首次连接前需验证并固定服务器证书指纹）", info.ServerAddress))
	b.mu.Unlock()
	return serverDTOFromHostInfo(info), nil
}

func (b *LiveBackend) DeleteServer(in DeleteServerInput) error {
	infos := b.mgr.HostInfos()
	found := false
	for _, hi := range infos {
		if hi.ServerAddress == in.ID {
			found = true
			break
		}
	}
	if !found {
		return errors.New("服务器不存在或已被删除，请刷新后重试。")
	}
	if err := b.mgr.RemoveHostServer(in.ID); err != nil {
		return localizeError(err)
	}
	b.mu.Lock()
	delete(b.prefs.InviteTTL, in.ID)
	delete(b.prefs.InviteVersion, in.ID)
	b.addLogLocked("warn", "", "", fmt.Sprintf("已删除中继服务器 %s", in.ID))
	b.mu.Unlock()
	return nil
}

func (b *LiveBackend) serverAddressByID(serverID string) (client.HostInfo, error) {
	for _, hi := range b.mgr.HostInfos() {
		if hi.ServerAddress == serverID {
			return hi, nil
		}
	}
	return client.HostInfo{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
}

func (b *LiveBackend) ProbeServerFingerprint(in ProbeServerFingerprintInput) (FingerprintResult, error) {
	info, err := b.serverAddressByID(in.ServerID)
	if err != nil {
		return FingerprintResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), b.probeTimeout)
	defer cancel()
	fp, err := b.mgr.ProbeHostFingerprint(ctx, info.ServerAddress)
	if err != nil {
		return FingerprintResult{}, fmt.Errorf("无法获取服务器指纹：%w", localizeError(err))
	}
	b.mu.Lock()
	b.addLogLocked("info", "", "", fmt.Sprintf("已探测中继服务器 %s 的证书指纹 %s，等待你核对确认", info.ServerAddress, formatFingerprint(fp.String())))
	b.mu.Unlock()
	return FingerprintResult{ServerID: info.ServerAddress, Address: info.ServerAddress, Fingerprint: fp.String()}, nil
}

func (b *LiveBackend) ConfirmServerFingerprint(in ConfirmServerFingerprintInput) (ServerProfile, error) {
	info, err := b.serverAddressByID(in.ServerID)
	if err != nil {
		return ServerProfile{}, err
	}
	fpHex := strings.ToLower(strings.TrimSpace(in.Fingerprint))
	fp, err := protocol.ParseFingerprint(fpHex)
	if err != nil {
		return ServerProfile{}, errors.New("指纹格式不正确：应为 64 位十六进制 SHA-256 指纹。")
	}
	if err := b.mgr.ConfirmHostFingerprint(info.ServerAddress, fp); err != nil {
		return ServerProfile{}, localizeError(err)
	}
	updated, ok := b.mgr.HostInfo(info.ServerAddress)
	if !ok {
		return ServerProfile{}, errors.New("服务器不存在或已被删除，请刷新后重试。")
	}
	b.mu.Lock()
	b.addLogLocked("success", "", "", fmt.Sprintf("已固定中继服务器 %s 的证书指纹 %s", info.ServerAddress, formatFingerprint(fp.String())))
	b.mu.Unlock()
	return serverDTOFromHostInfo(updated), nil
}

/* ---------- 网络生命周期 ---------- */

func (b *LiveBackend) CreateNetwork(in CreateNetworkInput) (Network, error) {
	name := strings.TrimSpace(in.Name)
	if err := validateDisplayName(name, "网络名称"); err != nil {
		return Network{}, err
	}
	ttlDur, ttlKey, err := parseTTL(in.InviteTTL)
	if err != nil {
		return Network{}, err
	}
	info, err := b.serverAddressByID(in.ServerID)
	if err != nil {
		return Network{}, errors.New("所选的中继服务器不存在，请先在「设置」中添加服务器。")
	}
	if !info.FingerprintPinned {
		return Network{}, errors.New("该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。")
	}

	profile, err := b.mgr.CreateHostNetwork(info.ServerAddress, name)
	if err != nil {
		return Network{}, localizeError(err)
	}
	nid := profile.NetworkID.String()
	rollback := func() {
		_ = b.mgr.StopNetwork(nid)
		_ = b.mgr.RemoveNetwork(nid)
		b.mu.Lock()
		delete(b.prefs.InviteTTL, nid)
		delete(b.prefs.InviteVersion, nid)
		b.mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), b.createTimeout)
	connErr := b.mgr.ConnectNetwork(ctx, nid)
	cancel()
	if connErr != nil {
		rollback()
		return Network{}, fmt.Errorf("无法连接中继服务器：%w", localizeError(connErr))
	}
	inv, genErr := b.mgr.GenerateInvite(nid, ttlDur)
	if genErr != nil {
		rollback()
		return Network{}, fmt.Errorf("连接成功但生成邀请码失败：%w", localizeError(genErr))
	}
	b.mu.Lock()
	b.prefs.InviteTTL[nid] = ttlKey
	b.prefs.InviteVersion[nid] = 1
	_ = b.savePrefsLocked()
	b.addLogLocked("success", nid, name, fmt.Sprintf("邀请码已生成（有效期：%s，版本 1）", ttlLabel(ttlKey)))
	b.mu.Unlock()
	_ = inv
	return b.networkSnapshot(nid)
}

func (b *LiveBackend) SetNetworkEnabled(in SetNetworkEnabledInput) (Network, error) {
	if in.Enabled {
		if err := b.mgr.StartNetwork(in.NetworkID); err != nil {
			return Network{}, localizeError(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), b.inviteWait)
		waitErr := b.mgr.WaitReady(ctx, in.NetworkID)
		cancel()
		if waitErr != nil {
			var ce *client.Error
			if errors.As(waitErr, &ce) && ce.Code != client.ErrCodeTimeout && ce.Code != client.ErrCodeCanceled {
				// 终态或明确失败：保留核心状态（界面会显示异常胶囊与原因），把错误交给调用方提示。
				return Network{}, localizeError(waitErr)
			}
			// 超时：核心仍在后台连接/重连，不作为错误，返回当前状态（connecting/reconnecting）。
		}
	} else {
		if err := b.mgr.StopNetwork(in.NetworkID); err != nil {
			return Network{}, localizeError(err)
		}
	}
	return b.networkSnapshot(in.NetworkID)
}

func (b *LiveBackend) GenerateInvite(in GenerateInviteInput) (Network, error) {
	st, ok := b.mgr.Status(in.NetworkID)
	if !ok {
		return Network{}, errors.New("网络不存在或已被删除，请刷新后重试。")
	}
	if st.Role != string(protocol.RoleHost) {
		return Network{}, errors.New("只有房主网络可以生成邀请码。")
	}
	if st.State != client.StateOnline {
		return Network{}, errors.New("网络当前未连接中继服务器，请先开启并等待网络在线后再更换邀请码或调整有效期。")
	}
	ttlDur, ttlKey, err := parseTTL(in.TTL)
	if err != nil {
		return Network{}, err
	}
	if _, err := b.mgr.GenerateInvite(in.NetworkID, ttlDur); err != nil {
		return Network{}, localizeError(err)
	}
	b.mu.Lock()
	b.prefs.InviteTTL[in.NetworkID] = ttlKey
	if b.prefs.InviteVersion[in.NetworkID] <= 0 {
		b.prefs.InviteVersion[in.NetworkID] = 1
	}
	b.prefs.InviteVersion[in.NetworkID]++
	_ = b.savePrefsLocked()
	b.addLogLocked("info", in.NetworkID, st.Name, fmt.Sprintf("已生成新的邀请码（有效期：%s），此前发出的邀请码已失效", ttlLabel(ttlKey)))
	b.mu.Unlock()
	return b.networkSnapshot(in.NetworkID)
}

func (b *LiveBackend) KickMember(in KickMemberInput) error {
	memberName := ""
	if st, ok := b.mgr.Status(in.NetworkID); ok {
		for _, m := range st.Members {
			if m.MemberID.String() == in.MemberID {
				memberName = m.DeviceName
				break
			}
		}
	}
	res, err := b.mgr.KickMember(in.NetworkID, in.MemberID)
	if err != nil {
		return localizeError(err)
	}
	name := b.networkName(in.NetworkID)
	b.mu.Lock()
	label := memberName
	if label == "" {
		label = "该成员"
	}
	b.addLogLocked("warn", in.NetworkID, name, fmt.Sprintf("已将成员「%s」移出网络（仅吊销该设备，邀请码仍然有效）", label))
	if res.Notice != "" {
		b.addLogLocked("info", in.NetworkID, name, res.Notice)
	}
	b.mu.Unlock()
	return nil
}

func (b *LiveBackend) ImportInvite(in ImportInviteInput) (Network, error) {
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return Network{}, errors.New("请粘贴邀请码。")
	}
	b.mu.Lock()
	deviceName := b.prefs.DeviceName
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), b.importTimeout)
	defer cancel()
	profile, err := b.mgr.ImportInvite(ctx, code, client.ImportOptions{DeviceName: deviceName})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return Network{}, errors.New("加入网络超时，请检查网络连接或稍后重试。")
		}
		return Network{}, localizeError(err)
	}
	nid := profile.NetworkID.String()
	network, snapErr := b.networkSnapshot(nid)
	if snapErr != nil {
		return Network{}, snapErr
	}
	displayDevice := network.DeviceName
	if displayDevice == "" {
		displayDevice = deviceName
	}
	b.mu.Lock()
	b.addLogLocked("info", network.ID, network.Name, fmt.Sprintf("正在使用邀请码加入网络「%s」（设备名：%s）", network.Name, displayDevice))
	b.addLogLocked("success", network.ID, network.Name, fmt.Sprintf("已导入邀请码并加入网络「%s」，回环映射地址 %s", network.Name, network.LoopbackIP))
	for _, svc := range network.Services {
		b.addLogLocked("info", network.ID, network.Name, fmt.Sprintf("回环转发已就绪：%s:%d → %s（%s）", network.LoopbackIP, svc.ExternalPort, svc.Name, strings.ToUpper(svc.Protocol)))
	}
	b.mu.Unlock()
	return network, nil
}

/* ---------- 端口映射 ---------- */

func (b *LiveBackend) AddService(in AddServiceInput) (Service, error) {
	st, ok := b.mgr.Status(in.NetworkID)
	if !ok {
		return Service{}, errors.New("网络不存在或已被删除，请刷新后重试。")
	}
	if st.Role != string(protocol.RoleHost) {
		return Service{}, errors.New("只有房主网络可以执行此操作。")
	}
	name := strings.TrimSpace(in.Name)
	if err := validateDisplayName(name, "服务名称"); err != nil {
		return Service{}, err
	}
	if in.Protocol != protocol.ProtocolTCP && in.Protocol != protocol.ProtocolUDP {
		return Service{}, errors.New("协议仅支持 TCP 或 UDP。")
	}
	if err := validatePort(in.LocalPort, "本地目标端口"); err != nil {
		return Service{}, err
	}
	if err := validatePort(in.ExternalPort, "对外端口"); err != nil {
		return Service{}, err
	}
	if len(st.Services) >= protocol.HardMaxServicesPerRoom {
		return Service{}, fmt.Errorf("已达到单个网络的服务数量上限（%d 个）。", protocol.HardMaxServicesPerRoom)
	}
	for _, s := range st.Services {
		if s.Protocol == in.Protocol && s.ExternalPort == in.ExternalPort {
			return Service{}, fmt.Errorf("对外端口 %d 已被「%s」占用（%s），请更换对外端口。", in.ExternalPort, s.Name, strings.ToUpper(in.Protocol))
		}
	}
	sp, err := b.mgr.SetService(in.NetworkID, client.ServiceInput{
		Name:         name,
		Protocol:     in.Protocol,
		LocalPort:    in.LocalPort,
		ExternalPort: in.ExternalPort,
	})
	if err != nil {
		return Service{}, localizeError(err)
	}
	svc := Service{ID: sp.ServiceID.String(), Name: sp.Name, Protocol: sp.Protocol, LocalPort: sp.LocalPort, ExternalPort: sp.ExternalPort}
	b.mu.Lock()
	if st.State == client.StateOnline {
		b.addLogLocked("success", in.NetworkID, st.Name, fmt.Sprintf("已添加端口映射并下发到中继：%s 127.0.0.1:%d → 对外 :%d「%s」", strings.ToUpper(svc.Protocol), svc.LocalPort, svc.ExternalPort, svc.Name))
	} else {
		b.addLogLocked("info", in.NetworkID, st.Name, fmt.Sprintf("已添加端口映射：%s 127.0.0.1:%d → 对外 :%d「%s」（网络上线后自动同步到中继）", strings.ToUpper(svc.Protocol), svc.LocalPort, svc.ExternalPort, svc.Name))
	}
	b.mu.Unlock()
	return svc, nil
}

func (b *LiveBackend) RemoveService(in RemoveServiceInput) error {
	st, ok := b.mgr.Status(in.NetworkID)
	if !ok {
		return errors.New("网络不存在或已被删除，请刷新后重试。")
	}
	if st.Role != string(protocol.RoleHost) {
		return errors.New("只有房主网络可以执行此操作。")
	}
	var removed *client.ServiceStatus
	for i := range st.Services {
		if st.Services[i].ServiceID == in.ServiceID {
			removed = &st.Services[i]
			break
		}
	}
	if err := b.mgr.DeleteService(in.NetworkID, in.ServiceID); err != nil {
		return localizeError(err)
	}
	b.mu.Lock()
	if removed != nil {
		b.addLogLocked("warn", in.NetworkID, st.Name, fmt.Sprintf("已删除端口映射「%s」（%s :%d）", removed.Name, strings.ToUpper(removed.Protocol), removed.ExternalPort))
	} else {
		b.addLogLocked("warn", in.NetworkID, st.Name, "已删除一条端口映射")
	}
	b.mu.Unlock()
	return nil
}
