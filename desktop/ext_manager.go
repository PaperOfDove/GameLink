package main

// ext_manager.go：官方扩展（virtual-lan）的桌面管理后端（v0.2.5）。
//
// 安全契约（docs/extensions.md §10）：
//   - 仅在线获取固定官方清单（extmanifest.OfficialManifestURL）并用内置生产 Ed25519 公钥 VerifyOfficial；
//     失败只提示错误并清除可安装状态，无离线/第三方源/镜像/缓存回退。
//   - 安装/更新仅在用户手动点击后执行：重新在线获取并验签清单 → 校验平台/客户端版本/更新关系 →
//     从已签名 download_url（唯一官方 GitHub Releases 地址）下载 → VerifyVLANPackage（大小、SHA-256、zip 白名单布局、
//     extension.json 一致性）→ 安全解压到临时目录 → 原子切换 `%APPDATA%\\GameLink\\extensions\\virtual-lan\\<version>`。
//   - 任一步失败：不切换版本、清理临时目录、保留原版本与记录，返回清晰错误。
//   - 更新：仅当清单版本高于已安装版本且扩展未被占用（未启用/未运行）时执行；若服务已安装，调用新 helper 提权
//     `install --user-sid` 更新；失败保留旧用户版本并尝试恢复旧服务；成功后清理旧版本。
//   - 不自动后台更新、不降级、不执行未验签/哈希错误的包。

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/game-link/game-link/pkg/extmanifest"
)

const (
	extStateFileName  = "extensions-state.json"
	extStateVersion   = 1
	extMaxLogs        = 300
	extRefreshTimeout = 30 * time.Second
	extInstallTimeout = 8 * time.Minute
)

var errExtensionBusy = errors.New("已有扩展操作正在进行，请稍候。")
var randReader io.Reader = rand.Reader

// ExtManagerOptions 配置 extManager。除 HTTPClient/VerifyManifest 外均保守默认（测试注入合成清单/传输）。
type ExtManagerOptions struct {
	DataDir       string
	ClientVersion string
	HTTPClient    *http.Client
	Verify        func([]byte) (*extmanifest.VerifiedManifest, error)
	Now           func() time.Time
	OnChange      func()
	// manifestURL 仅测试注入替换（生产始终 extmanifest.OfficialManifestURL）。
	manifestURL string
	// preDurations 仅测试用于缩短阶段演示（生产为 0，不等待）。
	downloadDelay func(context.Context) error
}

type extPersistedState struct {
	Version          int    `json:"version"`
	Enabled          bool   `json:"enabled"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	InstalledAt      int64  `json:"installedAt,omitempty"`
	HelperSHA256     string `json:"helperSha256,omitempty"`
	PackageSHA256    string `json:"packageSha256,omitempty"`
}

type extManager struct {
	mu       sync.Mutex
	opts     ExtManagerOptions
	rt       helperRuntime
	orch     *vlanOrchestrator
	http     *http.Client
	verify   func([]byte) (*extmanifest.VerifiedManifest, error)
	manifest string

	state extPersistedState

	verifiedManifest *extmanifest.VerifiedManifest
	entry            extmanifest.Extension
	hasEntry         bool
	manifestErr      string
	checkedAt        int64

	busy             bool
	stage            string
	stageMessage     string
	progressReceived int64
	progressTotal    int64
	lastProgressEmit time.Time
	lastError        string
	cancel           context.CancelFunc
	closed           bool

	logs   []ExtensionLog
	logSeq int
}

func newExtManager(opts ExtManagerOptions, rt helperRuntime) *extManager {
	if opts.ClientVersion == "" {
		opts.ClientVersion = appVersion
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = newOfficialHTTPClient()
	}
	if opts.Verify == nil {
		opts.Verify = extmanifest.VerifyOfficial
	}
	if opts.manifestURL == "" {
		opts.manifestURL = extmanifest.OfficialManifestURL
	}
	m := &extManager{
		opts:     opts,
		rt:       rt,
		http:     opts.HTTPClient,
		verify:   opts.Verify,
		manifest: opts.manifestURL,
		stage:    "idle",
	}
	m.loadState()
	return m
}

func (m *extManager) nowMs() int64 { return m.opts.Now().UnixMilli() }

func (m *extManager) notify() {
	if m.opts.OnChange != nil {
		m.opts.OnChange()
	}
}

/* ------------------------------ 状态持久化 ------------------------------ */

func (m *extManager) statePath() string {
	return filepath.Join(m.opts.DataDir, extStateFileName)
}

func (m *extManager) vlanRoot() string {
	return filepath.Join(m.opts.DataDir, "extensions", "virtual-lan")
}

func (m *extManager) installDir(version string) string {
	return filepath.Join(m.vlanRoot(), version)
}

func validInstalledDir(dir, helperSHA string) bool {
	for _, name := range extmanifest.VLANRequiredFiles() {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || st.IsDir() {
			return false
		}
	}
	if helperSHA != "" {
		raw, err := os.ReadFile(filepath.Join(dir, extmanifest.VLANHelperExecutable))
		if err != nil {
			return false
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != helperSHA {
			return false
		}
	}
	return true
}

// installedPackageValid 校验当前记录的已安装目录仍完整且 helper 摘要与安装时一致（防篡改/缺失）。
func (m *extManager) installedPackageValid() (string, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.installedPackageValidLocked()
}

func (m *extManager) installedPackageValidLocked() (version, dir string, ok bool) {
	st := m.state
	if st.InstalledVersion == "" {
		return "", "", false
	}
	if _, err := extmanifest.ParseSemver(st.InstalledVersion); err != nil {
		return "", "", false
	}
	dir = m.installDir(st.InstalledVersion)
	if !validInstalledDir(dir, st.HelperSHA256) {
		return "", "", false
	}
	return st.InstalledVersion, dir, true
}

func (m *extManager) loadState() {
	raw, err := os.ReadFile(m.statePath())
	if err != nil {
		return
	}
	var st extPersistedState
	if err := json.Unmarshal(raw, &st); err != nil || st.Version != extStateVersion {
		return
	}
	m.state = st
	if _, _, ok := m.installedPackageValidLocked(); !ok {
		m.state.InstalledVersion = ""
		m.state.InstalledAt = 0
		m.state.HelperSHA256 = ""
		m.state.PackageSHA256 = ""
		m.state.Enabled = false
	}
}

func (m *extManager) persistStateLocked() error {
	if err := os.MkdirAll(m.opts.DataDir, 0o700); err != nil {
		return fmt.Errorf("写入扩展状态失败：%v", err)
	}
	st := m.state
	st.Version = extStateVersion
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("写入扩展状态失败：%v", err)
	}
	raw = append(raw, '\n')
	tmp := filepath.Join(m.opts.DataDir, fmt.Sprintf(".%s.tmp-%d", extStateFileName, m.opts.Now().UnixNano()))
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("写入扩展状态失败：%v", err)
	}
	if err := os.Rename(tmp, m.statePath()); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入扩展状态失败：%v", err)
	}
	return nil
}

/* ------------------------------ 日志与阶段 ------------------------------ */

func (m *extManager) appendLogLocked(level, source, message string) {
	if strings.TrimSpace(message) == "" {
		return
	}
	m.logSeq++
	m.logs = append(m.logs, ExtensionLog{
		ID:      fmt.Sprintf("extlog_%d", m.logSeq),
		TS:      m.nowMs(),
		Level:   level,
		Source:  source,
		Message: message,
	})
	if len(m.logs) > extMaxLogs {
		m.logs = append([]ExtensionLog(nil), m.logs[len(m.logs)-extMaxLogs:]...)
	}
}

// addLog 追加一条扩展日志（保留原始消息，不截断、不改写；随后通知界面刷新）。
func (m *extManager) addLog(level, source, message string) {
	m.mu.Lock()
	m.appendLogLocked(level, source, message)
	m.mu.Unlock()
	m.notify()
}

func (m *extManager) clearLogs() {
	m.mu.Lock()
	m.logs = []ExtensionLog{}
	m.mu.Unlock()
	m.notify()
}

func (m *extManager) setStageInternal(stage, message string) {
	m.mu.Lock()
	m.stage = stage
	m.stageMessage = message
	m.mu.Unlock()
	m.notify()
}

func (m *extManager) setExternalStage(stage, message string) {
	m.mu.Lock()
	m.stage = stage
	m.stageMessage = message
	m.mu.Unlock()
}

func (m *extManager) setExternalError(message string) {
	m.mu.Lock()
	m.lastError = message
	m.mu.Unlock()
}

func (m *extManager) clearExternalError() {
	m.mu.Lock()
	m.lastError = ""
	m.mu.Unlock()
}

func (m *extManager) setBusy(stage, message string) {
	m.mu.Lock()
	m.busy = true
	m.stage = stage
	m.stageMessage = message
	m.progressReceived = 0
	m.progressTotal = 0
	m.mu.Unlock()
	m.notify()
}

func (m *extManager) endBusy(stage, message string, opErr error) {
	m.mu.Lock()
	if c := m.cancel; c != nil {
		c()
		m.cancel = nil
	}
	m.busy = false
	if opErr != nil {
		m.stage = "error"
		m.lastError = opErr.Error()
	} else {
		if stage != "" {
			m.stage = stage
		}
		m.stageMessage = message
		m.lastError = ""
	}
	m.mu.Unlock()
	m.notify()
}

/* ------------------------------ HTTP：固定官方来源 ------------------------------ */

var officialRedirectHosts = map[string]bool{
	"raw.githubusercontent.com":            true,
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// checkOfficialURL 只允许 https 的官方 GitHub 主机（清单/发布资产及其官方重定向目标）。
func checkOfficialURL(u *url.URL) error {
	if u == nil {
		return errors.New("缺少请求地址")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("拒绝访问非官方来源：%s", u.String())
	}
	host := strings.ToLower(u.Hostname())
	if !officialRedirectHosts[host] {
		return fmt.Errorf("拒绝访问非官方来源：%s", u.String())
	}
	if u.User != nil {
		return fmt.Errorf("拒绝访问非官方来源：%s", u.String())
	}
	return nil
}

func newOfficialHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("重定向次数过多")
			}
			// 只允许清单/下载的官方地址及其官方重定向；且不跨用途跳转。
			if err := checkOfficialURL(req.URL); err != nil {
				return err
			}
			if len(via) > 0 && via[0].URL.Hostname() == "raw.githubusercontent.com" && strings.ToLower(req.URL.Hostname()) != "raw.githubusercontent.com" {
				return fmt.Errorf("拒绝访问非官方来源：%s", req.URL.String())
			}
			if len(via) > 0 && via[0].URL.Hostname() == "github.com" && strings.EqualFold(req.URL.Hostname(), "raw.githubusercontent.com") {
				return fmt.Errorf("拒绝访问非官方来源：%s", req.URL.String())
			}
			return nil
		},
	}
}

func (m *extManager) setManifestFailure(format string, args ...any) {
	err := fmt.Errorf(format, args...)
	m.mu.Lock()
	m.manifestErr = err.Error()
	m.lastError = err.Error()
	m.checkedAt = m.opts.Now().Unix()
	// 没有合法签名清单时不得展示可安装状态：清除上次结果。
	m.verifiedManifest = nil
	m.entry = extmanifest.Extension{}
	m.hasEntry = false
	m.appendLogLocked("error", "client", err.Error())
	m.mu.Unlock()
}

func (m *extManager) fetchManifest(ctx context.Context) error {
	m.mu.Lock()
	m.checkedAt = m.opts.Now().Unix()
	m.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.manifest, nil)
	if err != nil {
		return fmt.Errorf("获取官方扩展清单失败：%v", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := m.http.Do(req)
	if err != nil {
		err = fmt.Errorf("获取官方扩展清单失败：%v", err)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	defer resp.Body.Close()
	if err := checkOfficialURL(resp.Request.URL); err != nil {
		err = fmt.Errorf("获取官方扩展清单失败：%v", err)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	if resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("获取官方扩展清单失败：HTTP %d", resp.StatusCode)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, extmanifest.MaxEnvelopeBytes+1))
	if err != nil {
		err = fmt.Errorf("获取官方扩展清单失败：%v", err)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	if len(raw) > extmanifest.MaxEnvelopeBytes {
		err = fmt.Errorf("官方扩展清单校验失败：%v", extmanifest.ErrEnvelopeTooLarge)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	verified, err := m.verify(raw)
	if err != nil {
		err = fmt.Errorf("官方扩展清单校验失败：%v", err)
		m.setManifestFailure("%s", err.Error())
		return err
	}
	entry, hasEntry := verified.Extension(extmanifest.ExtensionIDVirtualLAN)
	m.mu.Lock()
	m.verifiedManifest = verified
	m.entry = entry
	m.hasEntry = hasEntry
	m.manifestErr = ""
	m.lastError = ""
	m.checkedAt = m.opts.Now().Unix()
	if hasEntry {
		m.appendLogLocked("info", "client", fmt.Sprintf("已获取并验证官方扩展清单：%s %s", entry.Name, entry.Version))
	} else {
		m.appendLogLocked("warn", "client", "官方扩展清单已验证，但未包含虚拟局域网扩展。")
	}
	m.mu.Unlock()
	return nil
}

// RefreshExtensions 在线获取并验签官方清单（失败只提示错误；不保留可安装状态）。
func (m *extManager) RefreshExtensions(ctx context.Context) error {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return errExtensionBusy
	}
	if m.closed {
		m.mu.Unlock()
		return errors.New("客户端正在退出，无法刷新扩展清单。")
	}
	opCtx, cancel := context.WithCancel(ctx)
	m.busy = true
	m.stage = "fetching"
	m.stageMessage = "正在获取官方扩展清单…"
	m.progressReceived = 0
	m.progressTotal = 0
	m.lastError = ""
	m.cancel = cancel
	m.mu.Unlock()
	m.notify()

	err := m.fetchManifest(opCtx)
	m.endBusy("done", "官方扩展清单已更新", err)
	if err == nil {
		m.mu.Lock()
		m.stageMessage = "官方扩展清单已更新"
		m.mu.Unlock()
	}
	return err
}

/* ------------------------------ 下载 / 校验 / 解压 ------------------------------ */

type progressReader struct {
	r      io.Reader
	onRead func(read int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 && p.onRead != nil {
		p.onRead(int64(n))
	}
	return n, err
}

func (m *extManager) updateDownloadProgress(received, total int64, force bool) {
	m.mu.Lock()
	m.progressReceived = received
	m.progressTotal = total
	now := m.opts.Now()
	emit := force || received == total || now.Sub(m.lastProgressEmit) >= 100*time.Millisecond
	if emit {
		m.lastProgressEmit = now
	}
	m.mu.Unlock()
	if emit {
		m.notify()
	}
}

func (m *extManager) downloadPackage(ctx context.Context, entry extmanifest.Extension) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.DownloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("下载扩展包失败：%v", err)
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载扩展包失败：%v", err)
	}
	defer resp.Body.Close()
	if err := checkOfficialURL(resp.Request.URL); err != nil {
		return nil, fmt.Errorf("下载扩展包失败：%v", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载扩展包失败：HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > entry.Size {
		return nil, fmt.Errorf("扩展包校验失败：%v", extmanifest.ErrPackageSizeMismatch)
	}
	m.updateDownloadProgress(0, entry.Size, true)
	var buf bytes.Buffer
	buf.Grow(int(min(entry.Size, 8<<20)))
	pr := &progressReader{r: io.LimitReader(resp.Body, entry.Size+1)}
	pr.onRead = func(n int64) {
		m.updateDownloadProgress(int64(buf.Len()), entry.Size, false)
	}
	if _, err := io.Copy(&buf, pr); err != nil {
		return nil, fmt.Errorf("下载扩展包失败：%v", err)
	}
	data := buf.Bytes()
	if int64(len(data)) > entry.Size {
		return nil, fmt.Errorf("扩展包校验失败：%v", extmanifest.ErrPackageSizeMismatch)
	}
	m.updateDownloadProgress(int64(len(data)), entry.Size, true)
	return data, nil
}

// extractVLANPackage 把已验证的扩展包安全解压到 stagingDir（根级白名单普通文件；缺失/超额/重名/路径穿越一律拒绝）。
func extractVLANPackage(data []byte, stagingDir string) (helperSHA256 string, err error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("扩展包解压失败：%v", err)
	}
	allowed := make(map[string]bool)
	for _, name := range append(extmanifest.VLANRequiredFiles(), extmanifest.VLANOptionalFiles()...) {
		allowed[name] = true
	}
	written := make(map[string]bool, len(zr.File))
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		clean := filepath.Clean(name)
		if name == "" || clean != name || strings.ContainsAny(name, `/\`) || !extmanifest.IsAllowedVLANPackageFile(name) || !allowed[name] {
			return "", fmt.Errorf("扩展包解压失败：包含不允许的条目 %q", name)
		}
		lower := strings.ToLower(name)
		if written[lower] {
			return "", fmt.Errorf("扩展包解压失败：条目重复 %q", name)
		}
		mode := f.Mode()
		if f.FileInfo().IsDir() || mode.IsDir() || mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsRegular()) {
			return "", fmt.Errorf("扩展包解压失败：条目 %q 不是普通文件", name)
		}
		if f.Flags&0x1 != 0 {
			return "", fmt.Errorf("扩展包解压失败：条目 %q 已加密", name)
		}
		if f.UncompressedSize64 > extmanifest.MaxVLANPackageFileBytes || total+f.UncompressedSize64 > extmanifest.MaxVLANPackageUncompressedBytes {
			return "", fmt.Errorf("扩展包解压失败：解压后体积超过上限")
		}
		total += f.UncompressedSize64
		dest := filepath.Join(stagingDir, name)
		if filepath.Dir(dest) != filepath.Clean(stagingDir) {
			return "", fmt.Errorf("扩展包解压失败：条目路径越界 %q", name)
		}
		rc, oerr := f.Open()
		if oerr != nil {
			return "", fmt.Errorf("扩展包解压失败：%v", oerr)
		}
		out, cerr := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if cerr != nil {
			_ = rc.Close()
			return "", fmt.Errorf("扩展包解压失败：%v", cerr)
		}
		h := sha256.New()
		var w io.Writer = out
		var multi io.Writer = io.MultiWriter(out, h)
		if name == extmanifest.VLANHelperExecutable {
			w = multi
		}
		n, copyErr := io.Copy(w, io.LimitReader(rc, int64(extmanifest.MaxVLANPackageFileBytes)+1))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return "", fmt.Errorf("扩展包解压失败：%v", copyErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("扩展包解压失败：%v", closeErr)
		}
		if n > int64(extmanifest.MaxVLANPackageFileBytes) || uint64(n) != f.UncompressedSize64 {
			return "", fmt.Errorf("扩展包解压失败：条目 %q 大小不一致", name)
		}
		if name == extmanifest.VLANHelperExecutable {
			helperSHA256 = hex.EncodeToString(h.Sum(nil))
		}
		written[lower] = true
	}
	for _, req := range extmanifest.VLANRequiredFiles() {
		if !written[strings.ToLower(req)] {
			return "", fmt.Errorf("扩展包解压失败：缺少必需文件 %q", req)
		}
	}
	if helperSHA256 == "" {
		return "", errors.New("扩展包解压失败：缺少 helper 可执行文件")
	}
	return helperSHA256, nil
}

func randomTempSuffix() string {
	var b [6]byte
	if _, err := io.ReadFull(randReader, b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

/* ------------------------------ 安装 / 更新 ------------------------------ */

func (m *extManager) setEntry(verified *extmanifest.VerifiedManifest, entry extmanifest.Extension, hasEntry bool) {
	m.mu.Lock()
	m.verifiedManifest = verified
	m.entry = entry
	m.hasEntry = hasEntry
	m.manifestErr = ""
	m.checkedAt = m.opts.Now().Unix()
	m.mu.Unlock()
}

// installOrUpdate 执行手动安装（update=false）或手动更新（update=true）。
func (m *extManager) installOrUpdate(ctx context.Context, update bool) (retErr error) {
	verb := "安装"
	if update {
		verb = "更新"
	}
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return errExtensionBusy
	}
	if m.closed {
		m.mu.Unlock()
		return errors.New("客户端正在退出，无法执行扩展操作。")
	}
	opCtx, cancel := context.WithCancel(ctx)
	m.busy = true
	m.stage = "fetching"
	m.stageMessage = "正在获取官方扩展清单…"
	m.progressReceived = 0
	m.progressTotal = 0
	m.lastError = ""
	m.cancel = cancel
	prevState := m.state
	m.mu.Unlock()
	m.notify()

	defer func() {
		cancel()
		if retErr != nil {
			m.mu.Lock()
			m.busy = false
			m.cancel = nil
			m.stage = "error"
			m.lastError = retErr.Error()
			msg := retErr.Error()
			if !strings.HasPrefix(msg, verb+"失败：") {
				msg = verb + "失败：" + msg
			}
			m.appendLogLocked("error", "client", msg)
			m.mu.Unlock()
			m.notify()
		}
	}()

	// 1) 在线获取并验签清单（每次安装/更新都重新获取，不使用旧缓存）。
	m.setStageInternal("fetching", "正在获取官方扩展清单…")
	if err := m.fetchManifest(opCtx); err != nil {
		return fmt.Errorf("%s失败：%v", verb, err)
	}
	m.mu.Lock()
	entry := m.entry
	hasEntry := m.hasEntry
	m.mu.Unlock()
	if !hasEntry {
		return fmt.Errorf("%s失败：官方扩展清单中未找到虚拟局域网扩展。", verb)
	}
	if !entry.SupportsPlatform(extmanifest.PlatformWindows) || runtime.GOOS != "windows" {
		return fmt.Errorf("%s失败：扩展「%s」仅支持 Windows 平台。", verb, entry.Name)
	}
	if ok, err := extmanifest.VersionAtLeast(m.opts.ClientVersion, entry.MinClientVersion); err != nil || !ok {
		return fmt.Errorf("%s失败：当前客户端版本 v%s 低于扩展所需的最低版本 v%s，请先升级客户端。", verb, m.opts.ClientVersion, entry.MinClientVersion)
	}
	prevVersion, prevDir, prevValid := m.installedPackageValid()
	if update {
		if !prevValid {
			return errors.New("更新失败：扩展尚未安装，请先安装。")
		}
		cmp, err := extmanifest.CompareSemver(entry.Version, prevVersion)
		if err != nil {
			return fmt.Errorf("更新失败：%v", err)
		}
		if cmp < 0 {
			return fmt.Errorf("更新失败：官方清单版本 v%s 低于已安装版本 v%s，不执行降级。", entry.Version, prevVersion)
		}
		if cmp == 0 {
			return fmt.Errorf("更新失败：已安装最新版本 v%s。", prevVersion)
		}
		// 仅当扩展未被占用（未启用、helper 未启用）时可更新。
		m.mu.Lock()
		enabled := m.state.Enabled
		m.mu.Unlock()
		if enabled {
			return errors.New("更新失败：请先停用扩展后再更新。")
		}
		if m.orch != nil && m.orch.inUse() {
			return errors.New("更新失败：扩展正在使用中，请先停用并稍后重试。")
		}
	} else if prevValid {
		return fmt.Errorf("安装失败：扩展 v%s 已安装，如需升级请使用更新。", prevVersion)
	}

	// 2) 下载官方发布资产（唯一已签名的官方 GitHub Releases URL）。
	m.mu.Lock()
	m.stage = "downloading"
	m.stageMessage = fmt.Sprintf("正在下载 %s v%s…", entry.Name, entry.Version)
	m.progressReceived = 0
	m.progressTotal = entry.Size
	m.lastProgressEmit = time.Time{}
	m.mu.Unlock()
	m.notify()
	if m.opts.downloadDelay != nil {
		if err := m.opts.downloadDelay(opCtx); err != nil {
			return fmt.Errorf("下载扩展包失败：%v", err)
		}
	}
	data, err := m.downloadPackage(opCtx, entry)
	if err != nil {
		return fmt.Errorf("%s失败：%v", verb, err)
	}

	// 3) 校验大小/哈希/zip 结构与 extension.json 一致性。
	m.setStageInternal("verifying", "正在校验签名清单与扩展包…")
	if _, err := extmanifest.VerifyVLANPackage(data, entry); err != nil {
		return fmt.Errorf("%s失败：扩展包校验失败：%v", verb, err)
	}

	// 4) 安全解压到临时目录（与目标版本目录同卷，便于原子重命名）。
	m.setStageInternal("extracting", "正在校验并解压扩展包…")
	root := m.vlanRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("%s失败：无法创建扩展目录：%v", verb, err)
	}
	// 清理上次异常退出遗留的临时/备份目录（不触碰已安装版本）。
	cleanupStaleExtDirs(root)
	stagingDir, err := os.MkdirTemp(root, ".staging-")
	if err != nil {
		return fmt.Errorf("%s失败：无法创建临时目录：%v", verb, err)
	}
	stagingKept := false
	defer func() {
		if !stagingKept {
			_ = os.RemoveAll(stagingDir)
		}
	}()
	helperSHA, err := extractVLANPackage(data, stagingDir)
	if err != nil {
		return fmt.Errorf("%s失败：%v", verb, err)
	}
	stagingKept = true // 后续由 rename/rollback 接管清理

	// 5) 原子切换用户扩展目录（旧目录存在时先备份，失败回滚）。
	destDir := m.installDir(entry.Version)
	backupDir := filepath.Join(root, fmt.Sprintf(".backup-%s-%s", entry.Version, randomTempSuffix()))
	hadExisting := false
	if _, statErr := os.Lstat(destDir); statErr == nil {
		if err := os.Rename(destDir, backupDir); err != nil {
			_ = os.RemoveAll(stagingDir)
			return fmt.Errorf("%s失败：无法替换目标版本目录：%v", verb, err)
		}
		hadExisting = true
	} else if !os.IsNotExist(statErr) {
		_ = os.RemoveAll(stagingDir)
		return fmt.Errorf("%s失败：无法检查目标版本目录：%v", verb, statErr)
	}
	m.setStageInternal("installing", "正在安装扩展文件…")
	if err := os.Rename(stagingDir, destDir); err != nil {
		if hadExisting {
			_ = os.Rename(backupDir, destDir)
		}
		_ = os.RemoveAll(stagingDir)
		return fmt.Errorf("%s失败：无法切换扩展版本目录：%v", verb, err)
	}
	rollbackUser := func() {
		_ = os.RemoveAll(destDir)
		if hadExisting {
			_ = os.Rename(backupDir, destDir)
		}
	}

	// 6) 若系统服务已安装（例如曾启用过），通过 UAC 用新 helper 更新服务；失败回滚用户版本并尝试恢复旧服务。
	rollbackService := func() string {
		note := ""
		if prevDir != "" {
			oldExe := filepath.Join(prevDir, extmanifest.VLANHelperExecutable)
			if _, statErr := os.Stat(oldExe); statErr == nil {
				if sid, sidErr := m.rt.CurrentUserSID(); sidErr == nil {
					rollCtx, rollCancel := context.WithTimeout(context.Background(), extInstallTimeout)
					defer rollCancel()
					if rerr := m.rt.ElevateInstall(rollCtx, oldExe, sid); rerr != nil {
						note = "；恢复旧版服务也未完成：" + rerr.Error()
					} else {
						note = "；已尝试恢复旧版服务"
					}
				}
			}
		}
		return note
	}
	if update && m.rt != nil {
		info, infoErr := m.rt.InstallInfo()
		if infoErr == nil && info.ServiceInstalled {
			sid, sidErr := m.rt.CurrentUserSID()
			if sidErr != nil {
				rollbackUser()
				return fmt.Errorf("更新失败：无法确定当前用户 SID：%v", sidErr)
			}
			newExe := filepath.Join(destDir, extmanifest.VLANHelperExecutable)
			m.setStageInternal("installing", "正在更新系统服务（需要管理员授权）…")
			if err := m.rt.ElevateInstall(opCtx, newExe, sid); err != nil {
				rollbackUser()
				note := rollbackService()
				return fmt.Errorf("更新失败：更新系统服务未完成：%v%s；已保留原版本 v%s", err, note, prevVersion)
			}
		}
	}

	// 7) 持久化安装状态（失败回滚文件并尝试恢复旧服务）。
	m.mu.Lock()
	next := m.state
	next.InstalledVersion = entry.Version
	next.InstalledAt = m.opts.Now().Unix()
	next.HelperSHA256 = helperSHA
	pkgSum := sha256.Sum256(data)
	next.PackageSHA256 = hex.EncodeToString(pkgSum[:])
	if update {
		next.Enabled = false
	}
	m.state = next
	persistErr := m.persistStateLocked()
	if persistErr != nil {
		m.state = prevState
	}
	m.mu.Unlock()
	if persistErr != nil {
		rollbackUser()
		note := ""
		if update {
			note = rollbackService()
		}
		return fmt.Errorf("%s失败：%v%s", verb, persistErr, note)
	}

	// 8) 成功后清理备份与旧版本目录（仅限本扩展受管目录）。
	if hadExisting {
		_ = os.RemoveAll(backupDir)
	}
	if update && prevVersion != "" && prevVersion != entry.Version {
		_ = os.RemoveAll(m.installDir(prevVersion))
	}
	m.mu.Lock()
	m.appendLogLocked("success", "client", fmt.Sprintf("已%s虚拟局域网扩展 v%s", verb, entry.Version))
	m.stage = "done"
	m.stageMessage = fmt.Sprintf("虚拟局域网扩展 v%s 已%s", entry.Version, verb)
	m.lastError = ""
	m.progressReceived = int64(len(data))
	m.progressTotal = entry.Size
	m.busy = false
	m.cancel = nil
	m.mu.Unlock()
	cancel()
	m.notify()
	return nil
}

// cleanupStaleExtDirs 清理临时 staging / backup 残留目录（仅匹配本扩展前缀）。
func cleanupStaleExtDirs(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && (strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".backup-")) {
			_ = os.RemoveAll(filepath.Join(root, name))
		}
	}
}

/* ------------------------------ 卸载（用户扩展文件部分） ------------------------------ */

// removeUserInstall 删除用户扩展目录与安装状态（由扩展服务在服务卸载成功后调用；失败保留状态以便重试）。
func (m *extManager) removeUserInstall() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	root := m.vlanRoot()
	if err := os.RemoveAll(root); err != nil {
		return fmt.Errorf("删除本机扩展文件失败：%v", err)
	}
	m.state.InstalledVersion = ""
	m.state.InstalledAt = 0
	m.state.HelperSHA256 = ""
	m.state.PackageSHA256 = ""
	m.state.Enabled = false
	if err := m.persistStateLocked(); err != nil {
		return err
	}
	m.appendLogLocked("success", "client", "虚拟局域网扩展已卸载")
	return nil
}

func (m *extManager) persistEnabled(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.Enabled = enabled
	if err := m.persistStateLocked(); err != nil {
		m.state.Enabled = !enabled
		return err
	}
	return nil
}

func (m *extManager) isEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Enabled && m.state.InstalledVersion != ""
}

// installedHelper 返回当前已验证的用户扩展目录内 helper 可执行文件路径（失败说明原因）。
func (m *extManager) installedHelper() (version, dir, exe string, err error) {
	version, dir, ok := m.installedPackageValid()
	if !ok {
		return "", "", "", errors.New("扩展尚未安装或本机文件不完整，请先安装扩展。")
	}
	exe = filepath.Join(dir, extmanifest.VLANHelperExecutable)
	return version, dir, exe, nil
}

/* ------------------------------ 状态快照 ------------------------------ */

func (m *extManager) Center() ExtensionCenter {
	m.mu.Lock()
	center := ExtensionCenter{
		Platform:          runtime.GOOS,
		ClientVersion:     m.opts.ClientVersion,
		ManifestStatus:    "idle",
		ManifestCheckedAt: m.checkedAt,
		ManifestError:     m.manifestErr,
		InstalledVersion:  m.state.InstalledVersion,
		InstalledAt:       m.state.InstalledAt,
		Enabled:           m.state.Enabled && m.state.InstalledVersion != "",
		Busy:              m.busy,
		Stage:             m.stage,
		StageMessage:      m.stageMessage,
		ProgressReceived:  m.progressReceived,
		ProgressTotal:     m.progressTotal,
		LastError:         m.lastError,
		Logs:              append([]ExtensionLog{}, m.logs...),
	}
	if m.manifestErr != "" {
		center.ManifestStatus = "error"
	} else if m.verifiedManifest != nil {
		center.ManifestStatus = "ok"
	}
	if m.hasEntry {
		e := m.entry
		center.Extension = &ExtensionInfo{
			ID:               e.ID,
			Name:             e.Name,
			Description:      e.Description,
			Version:          e.Version,
			ReleaseTag:       e.ReleaseTag,
			AssetName:        e.AssetName,
			Size:             e.Size,
			SHA256:           e.SHA256,
			MinClientVersion: e.MinClientVersion,
			MinServerVersion: e.MinServerVersion,
			Platforms:        append([]string{}, e.Platforms...),
		}
	}
	installedValid := false
	if center.InstalledVersion != "" {
		if _, _, ok := m.installedPackageValidLocked(); ok {
			installedValid = true
		} else {
			center.InstalledVersion = ""
			center.Enabled = false
		}
	}
	if installedValid && center.Extension != nil {
		if cmp, err := extmanifest.CompareSemver(center.Extension.Version, center.InstalledVersion); err == nil && cmp > 0 {
			center.UpdateAvailable = true
		}
	}
	rtSupported := m.rt != nil && m.rt.Supported()
	m.mu.Unlock()

	center.PlatformSupported = runtime.GOOS == "windows" && rtSupported
	center.Helper = HelperStatus{Supported: rtSupported, State: "unknown"}
	if m.orch != nil {
		center.Helper = m.orch.HelperStatus()
		center.ServerSupport = m.orch.serverSupport()
	} else {
		center.ServerSupport = "unknown"
	}
	if !center.PlatformSupported {
		center.ServerSupport = "unknown"
	}
	return center
}

func (m *extManager) CancelCurrentOperation() bool {
	m.mu.Lock()
	c := m.cancel
	m.mu.Unlock()
	if c == nil {
		return false
	}
	c()
	return true
}

func (m *extManager) markClosed() {
	m.mu.Lock()
	m.closed = true
	c := m.cancel
	cancel := c
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
