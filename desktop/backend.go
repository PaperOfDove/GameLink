package main

// Backend 是桌面外壳与实现之间的适配边界。
//
// 唯一的实现是 LiveBackend（live_backend.go）：它调用仓库根模块的 client.Manager，
// 由客户端核心负责 QUIC 会话、回环映射、配置与 Windows DPAPI 密钥存储。
// 绑定层（App）只依赖本文件的接口与 DTO；DTO 与 frontend/src/api/types.ts 一一对应（camelCase）。
type Backend interface {
	GetBootstrap() (Bootstrap, error)
	CreateNetwork(CreateNetworkInput) (Network, error)
	AddService(AddServiceInput) (Service, error)
	RemoveService(RemoveServiceInput) error
	SetNetworkEnabled(SetNetworkEnabledInput) (Network, error)
	GenerateInvite(GenerateInviteInput) (Network, error)
	KickMember(KickMemberInput) error
	ImportInvite(ImportInviteInput) (Network, error)
	SaveServer(SaveServerInput) (ServerProfile, error)
	DeleteServer(DeleteServerInput) error
	ProbeServerFingerprint(ProbeServerFingerprintInput) (FingerprintResult, error)
	ConfirmServerFingerprint(ConfirmServerFingerprintInput) (ServerProfile, error)
	UpdatePreferences(UpdatePreferencesInput) (Preferences, error)
	ClearLogs() error
	ResetDemoData() (Bootstrap, error)
	// Close 停止全部会话与本地监听并释放资源；可重复调用。
	Close() error
}

/*
以下 DTO 与 frontend/src/api/types.ts 一一对应（JSON 字段 camelCase）。
所有切片在返回前保证为非 nil，确保序列化为 [] 而不是 null。
*/

type AboutInfo struct {
	Version      string `json:"version"`
	Channel      string `json:"channel"`
	Runtime      string `json:"runtime"`
	WailsVersion string `json:"wailsVersion"`
	GoVersion    string `json:"goVersion"`
	Platform     string `json:"platform"`
	Arch         string `json:"arch"`
	Frontend     string `json:"frontend"`
	Storage      string `json:"storage"`
}

type Limits struct {
	LoopbackCidr       string `json:"loopbackCidr"`
	MaxServicesPerRoom int    `json:"maxServicesPerRoom"`
	MaxMembersPerRoom  int    `json:"maxMembersPerRoom"`
	MaxNameBytes       int    `json:"maxNameBytes"`
}

type Preferences struct {
	DeviceName  string `json:"deviceName"`
	AutoConnect bool   `json:"autoConnect"`
}

type Service struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"localPort"`
	ExternalPort int    `json:"externalPort"`
}

type Member struct {
	ID         string `json:"id"`
	DeviceName string `json:"deviceName"`
	Online     bool   `json:"online"`
	JoinedAt   int64  `json:"joinedAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
}

type InviteInfo struct {
	Code      string `json:"code"`
	TTL       string `json:"ttl"`
	ExpiresAt int64  `json:"expiresAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Version   int    `json:"version"`
}

type Network struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Role          string      `json:"role"`
	ServerID      string      `json:"serverId"`
	ServerAddress string      `json:"serverAddress"`
	ServerName    string      `json:"serverName"`
	LoopbackIP    string      `json:"loopbackIp"`
	Enabled       bool        `json:"enabled"`
	Status        string      `json:"status"`
	StatusMessage string      `json:"statusMessage"`
	Services      []Service   `json:"services"`
	Invite        *InviteInfo `json:"invite"`
	Members       []Member    `json:"members"`
	DeviceName    string      `json:"deviceName"`
	CreatedAt     int64       `json:"createdAt"`
	// LatencyMs 真实模式下不测量往返延迟，保持 null（界面自动隐藏延迟展示）。
	LatencyMs *int `json:"latencyMs"`
	// HostOnline 仅成员网络有意义：成员仍在线但房主客户端离线时为 false。
	HostOnline bool `json:"hostOnline"`
	// ErrorCode 是客户端核心给出的稳定错误码（仅异常状态非空，供诊断/日志使用）。
	ErrorCode string `json:"errorCode,omitempty"`
	// ListenErrors 是成员侧回环端口绑定失败的说明（不影响在线状态，后台会自动重试）。
	ListenErrors []string `json:"listenErrors,omitempty"`
}

type ServerProfile struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	Name    string `json:"name"`
	// HostKeyHint 是脱敏提示（由客户端核心生成，如 glhost_••••abcd），从不包含明文。
	HostKeyHint       string `json:"hostKeyHint"`
	HasHostKey        bool   `json:"hasHostKey"`
	HostKeyID         string `json:"hostKeyId,omitempty"`
	FingerprintPinned bool   `json:"fingerprintPinned"`
	// Fingerprint：已固定时为 64 位 hex 指纹；未固定但已探测等待确认时为待确认指纹（pending=true）；否则为空。
	Fingerprint string `json:"fingerprint"`
	Pending     bool   `json:"pending,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
}

type LogEntry struct {
	ID          string `json:"id"`
	TS          int64  `json:"ts"`
	Level       string `json:"level"`
	NetworkID   string `json:"networkId"`
	NetworkName string `json:"networkName"`
	Message     string `json:"message"`
}

type DemoHint struct {
	InviteCode  string `json:"inviteCode"`
	NetworkName string `json:"networkName"`
}

type Bootstrap struct {
	Mode        string          `json:"mode"`
	About       AboutInfo       `json:"about"`
	Limits      Limits          `json:"limits"`
	Preferences Preferences     `json:"preferences"`
	Servers     []ServerProfile `json:"servers"`
	Networks    []Network       `json:"networks"`
	Logs        []LogEntry      `json:"logs"`
	// Demo 仅浏览器预览的 TS Mock 使用；真实模式恒为 null。
	Demo *DemoHint `json:"demo"`
}

type CreateNetworkInput struct {
	Name      string `json:"name"`
	ServerID  string `json:"serverId"`
	InviteTTL string `json:"inviteTtl"`
}

type AddServiceInput struct {
	NetworkID    string `json:"networkId"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"localPort"`
	ExternalPort int    `json:"externalPort"`
}

type RemoveServiceInput struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
}

type SetNetworkEnabledInput struct {
	NetworkID string `json:"networkId"`
	Enabled   bool   `json:"enabled"`
}

type GenerateInviteInput struct {
	NetworkID string `json:"networkId"`
	TTL       string `json:"ttl"`
}

type KickMemberInput struct {
	NetworkID string `json:"networkId"`
	MemberID  string `json:"memberId"`
}

type ImportInviteInput struct {
	Code string `json:"code"`
}

type SaveServerInput struct {
	ID      string `json:"id,omitempty"`
	Address string `json:"address"`
	Name    string `json:"name"`
	HostKey string `json:"hostKey,omitempty"`
}

type DeleteServerInput struct {
	ID string `json:"id"`
}

type ProbeServerFingerprintInput struct {
	ServerID string `json:"serverId"`
}

type FingerprintResult struct {
	ServerID    string `json:"serverId"`
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
}

type ConfirmServerFingerprintInput struct {
	ServerID    string `json:"serverId"`
	Fingerprint string `json:"fingerprint"`
}

type UpdatePreferencesInput struct {
	DeviceName  *string `json:"deviceName,omitempty"`
	AutoConnect *bool   `json:"autoConnect,omitempty"`
}

// 桌面外壳版本信息（与 wails.json / build/windows/info.json 保持一致）。
const (
	appVersion           = "0.1.1"
	liveChannel          = "Windows 桌面版"
	wailsVersion         = "v2.17.4"
	loopbackCidr         = "127.77.0.0/16"
	dataDirEnvVar        = "GAMELINK_DATA_DIR"
	desktopPrefsFileName = "desktop.json"
)
