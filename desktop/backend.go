package main

// Backend 是桌面外壳与实现之间的适配边界（v0.2 / gamelink/2）。
//
// 实现为 LiveBackend（live_backend.go）：最终由它调用仓库根模块的 client.Manager，
// 由客户端核心负责 QUIC 会话、持久化网络、四级角色、邀请码、隧道与 DPAPI 密钥存储。
// 绑定层（App）只依赖本文件的接口与 DTO；DTO 与 frontend/src/api/types.ts 一一对应（camelCase）。
//
// 关闭偏好（每次询问 / 最小化到托盘 / 直接退出）与托盘/窗口行为属于桌面壳层，
// 由 App 与 shell 包处理，不进入 Backend 接口。
type Backend interface {
	// DataDir 返回本机数据目录（desktop.json 与客户端配置所在目录）。
	DataDir() string

	GetBootstrap() (Bootstrap, error)
	UpdateProfile(UpdateProfileInput) (Preferences, error)
	UpdatePreferences(UpdatePreferencesInput) (Preferences, error)

	CreateNetwork(CreateNetworkInput) (Network, error)
	DeleteNetwork(DeleteNetworkInput) error
	SetNetworkEnabled(SetNetworkEnabledInput) (Network, error)
	ImportInvite(ImportInviteInput) (Network, error)

	SetMemberRole(SetMemberRoleInput) (Network, error)
	KickMember(KickMemberInput) (Network, error)

	CreateInvite(CreateInviteInput) (Network, error)
	RevokeInvite(RevokeInviteInput) (Network, error)

	CreateTunnel(CreateTunnelInput) (Network, error)
	UpdateTunnel(UpdateTunnelInput) (Network, error)
	SetTunnelEnabled(SetTunnelEnabledInput) (Network, error)
	DeleteTunnel(DeleteTunnelInput) (Network, error)
	LockTunnel(LockTunnelInput) (Network, error)
	UnlockTunnel(UnlockTunnelInput) (Network, error)

	// ToggleAllTunnels 执行托盘“开启所有隧道 / 关闭所有隧道”的同一语义：
	// 仅作用于自己创建的非访客保留隧道；开启时跳过被锁定/配额禁用/访客保留者，绝不绕过锁与配额。
	ToggleAllTunnels() (TrayToggleResult, error)

	SaveServer(SaveServerInput) (ServerProfile, error)
	DeleteServer(DeleteServerInput) error
	ProbeServerFingerprint(ProbeServerFingerprintInput) (FingerprintResult, error)
	ConfirmServerFingerprint(ConfirmServerFingerprintInput) (ServerProfile, error)

	ClearLogs() error
	ResetDemoData() (Bootstrap, error)

	// Close 真实退出：停止全部会话/监听并释放资源；可重复调用。仅隐藏到托盘时不得调用。
	Close() error
}

/*
以下 DTO 与 frontend/src/api/types.ts 一一对应（JSON 字段 camelCase）。
所有切片在返回前保证为非 nil，确保序列化为 [] 而不是 null。
角色 Role 为协议整数 1..4：1 房主 / 2 管理员 / 3 玩家 / 4 访客。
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
	LoopbackCidr               string `json:"loopbackCidr"`
	MaxNetworks                int    `json:"maxNetworks"`
	MaxTunnelsPerNetwork       int    `json:"maxTunnelsPerNetwork"`
	MaxMembersPerNetwork       int    `json:"maxMembersPerNetwork"`
	MaxNameBytes               int    `json:"maxNameBytes"`
	MaxNicknameWidth           int    `json:"maxNicknameWidth"`
	PlayerTunnelQuota          int    `json:"playerTunnelQuota"`
	MaxInviteRecordsPerNetwork int    `json:"maxInviteRecordsPerNetwork"`
}

// Preferences 是界面展示的本机偏好。Nickname/DeviceName/AutoConnect 来自客户端核心；
// CloseBehavior 由桌面壳层（App）覆盖填充并持久化于 desktop.json。
type Preferences struct {
	Nickname      string `json:"nickname"`
	DeviceName    string `json:"deviceName"`
	AutoConnect   bool   `json:"autoConnect"`
	CloseBehavior string `json:"closeBehavior"`
}

type HostState struct {
	DeviceName string `json:"deviceName"`
	Nickname   string `json:"nickname,omitempty"`
	Online     bool   `json:"online"`
	LastSeenAt int64  `json:"lastSeenAt,omitempty"`
}

type Member struct {
	MemberID   string `json:"memberId"`
	Role       int    `json:"role"`
	DeviceName string `json:"deviceName"`
	Nickname   string `json:"nickname,omitempty"`
	Online     bool   `json:"online"`
	JoinedAt   int64  `json:"joinedAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
}

type TunnelLock struct {
	Level     string `json:"level"`
	ActorID   string `json:"actorId"`
	ActorRole int    `json:"actorRole"`
	LockedAt  int64  `json:"lockedAt"`
}

type Tunnel struct {
	ServiceID     string      `json:"serviceId"`
	Name          string      `json:"name"`
	Protocol      string      `json:"protocol"`
	LocalPort     int         `json:"localPort"`
	ExternalPort  int         `json:"externalPort"`
	OwnerType     string      `json:"ownerType"`
	OwnerID       string      `json:"ownerId"`
	Enabled       bool        `json:"enabled"`
	Lock          *TunnelLock `json:"lock"`
	QuotaDisabled bool        `json:"quotaDisabled"`
	GuestRetained bool        `json:"guestRetained"`
	Online        bool        `json:"online"`
	CreatedAt     int64       `json:"createdAt"`
	UpdatedAt     int64       `json:"updatedAt"`
}

type InviteRecord struct {
	InviteID      string `json:"inviteId"`
	InviterType   string `json:"inviterType"`
	InviterID     string `json:"inviterId"`
	InviterRole   int    `json:"inviterRole"`
	TTLSeconds    int64  `json:"ttlSeconds"`
	ExpiresAt     int64  `json:"expiresAt"`
	CreatedAt     int64  `json:"createdAt"`
	Status        string `json:"status"`
	InvalidReason string `json:"invalidReason,omitempty"`
	InvalidatedAt int64  `json:"invalidatedAt,omitempty"`
}

// OwnInvite 是当前身份自己唯一有效的邀请码（Code 为本地明文 GLI2 文本，只在本机出现）。
type OwnInvite struct {
	InviteID   string `json:"inviteId"`
	Code       string `json:"code"`
	TTLSeconds int64  `json:"ttlSeconds"`
	ExpiresAt  int64  `json:"expiresAt"`
	CreatedAt  int64  `json:"createdAt"`
}

type Network struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Role          int            `json:"role"`
	MyMemberID    string         `json:"myMemberId"`
	ServerID      string         `json:"serverId"`
	ServerAddress string         `json:"serverAddress"`
	ServerName    string         `json:"serverName"`
	LoopbackIP    string         `json:"loopbackIp"`
	Enabled       bool           `json:"enabled"`
	Status        string         `json:"status"`
	StatusMessage string         `json:"statusMessage"`
	Revision      uint64         `json:"revision"`
	Host          HostState      `json:"host"`
	Members       []Member       `json:"members"`
	Tunnels       []Tunnel       `json:"tunnels"`
	Invites       []InviteRecord `json:"invites"`
	OwnInvite     *OwnInvite     `json:"ownInvite"`
	CreatedAt     int64          `json:"createdAt"`
	UpdatedAt     int64          `json:"updatedAt"`
	LatencyMs     *int           `json:"latencyMs"`
	ErrorCode     string         `json:"errorCode,omitempty"`
	ListenErrors  []string       `json:"listenErrors,omitempty"`
	// VLAN 是客户端核心缓存的该网络虚拟局域网状态（v0.2.5；旧服务端/未连接时仍为明确的 Supported=false 状态）。
	VLAN *VLANStatusDTO `json:"vlan"`
}

type ServerProfile struct {
	ID                string `json:"id"`
	Address           string `json:"address"`
	Name              string `json:"name"`
	HostKeyHint       string `json:"hostKeyHint"`
	HasHostKey        bool   `json:"hasHostKey"`
	HostKeyID         string `json:"hostKeyId,omitempty"`
	Fingerprint       string `json:"fingerprint"`
	FingerprintPinned bool   `json:"fingerprintPinned"`
	Pending           bool   `json:"pending,omitempty"`
	CreatedAt         int64  `json:"createdAt"`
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
	Demo        *DemoHint       `json:"demo"`
	// Extensions 是官方扩展中心（扩展管理/helper/VLAN 内容与扩展日志）的最新快照（v0.2.5）。
	Extensions ExtensionCenter `json:"extensions"`
}

/* ------------------------------ 输入 / 事件 ------------------------------ */

type UpdateProfileInput struct {
	Nickname string `json:"nickname"`
}

type UpdatePreferencesInput struct {
	AutoConnect *bool `json:"autoConnect,omitempty"`
}

type SetCloseBehaviorInput struct {
	CloseBehavior string `json:"closeBehavior"`
}

type ResolveCloseInput struct {
	Action   string `json:"action"`
	Remember bool   `json:"remember"`
}

type CreateNetworkInput struct {
	Name             string `json:"name"`
	ServerID         string `json:"serverId"`
	InviteTTLSeconds int64  `json:"inviteTtlSeconds"`
}

type DeleteNetworkInput struct {
	NetworkID string `json:"networkId"`
}

type SetNetworkEnabledInput struct {
	NetworkID string `json:"networkId"`
	Enabled   bool   `json:"enabled"`
}

type ImportInviteInput struct {
	Code string `json:"code"`
}

type SetMemberRoleInput struct {
	NetworkID string `json:"networkId"`
	MemberID  string `json:"memberId"`
	Role      int    `json:"role"`
}

type KickMemberInput struct {
	NetworkID string `json:"networkId"`
	MemberID  string `json:"memberId"`
}

type CreateInviteInput struct {
	NetworkID  string `json:"networkId"`
	TTLSeconds int64  `json:"ttlSeconds"`
}

type RevokeInviteInput struct {
	NetworkID string `json:"networkId"`
	InviteID  string `json:"inviteId"`
}

type CreateTunnelInput struct {
	NetworkID    string `json:"networkId"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"localPort"`
	ExternalPort int    `json:"externalPort"`
}

type UpdateTunnelInput struct {
	NetworkID    string `json:"networkId"`
	ServiceID    string `json:"serviceId"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	LocalPort    int    `json:"localPort"`
	ExternalPort int    `json:"externalPort"`
}

type SetTunnelEnabledInput struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
	Enabled   bool   `json:"enabled"`
}

type DeleteTunnelInput struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
}

type LockTunnelInput struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
}

type UnlockTunnelInput struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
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

// TrayToggleResult 是托盘“开启/关闭所有隧道”的结果摘要。
type TrayToggleResult struct {
	Action  string `json:"action"`
	Changed int    `json:"changed"`
	Skipped int    `json:"skipped"`
	Failed  int    `json:"failed"`
	Message string `json:"message,omitempty"`
}

// DesktopEvent 是后端推送到前端（runtime.EventsEmit "gamelink:event"）的事件载荷。
type DesktopEvent struct {
	Type    string     `json:"type"`
	Boot    *Bootstrap `json:"boot,omitempty"`
	Message string     `json:"message,omitempty"`
	Level   string     `json:"level,omitempty"`
}

// 桌面外壳版本与协议默认值（与 wails.json / build/windows/info.json / pkg/protocol 保持一致）。
const (
	appVersion           = "0.2.5"
	liveChannel          = "Windows 桌面版"
	wailsVersion         = "v2.17.4"
	loopbackCidr         = "127.77.0.0/16"
	dataDirEnvVar        = "GAMELINK_DATA_DIR"
	desktopEventName     = "gamelink:event"
	protocolVersionLabel = "gamelink/2"
)

func defaultLimits() Limits {
	return Limits{
		LoopbackCidr:               loopbackCidr,
		MaxNetworks:                16,
		MaxTunnelsPerNetwork:       32,
		MaxMembersPerNetwork:       32,
		MaxNameBytes:               96,
		MaxNicknameWidth:           16,
		PlayerTunnelQuota:          2,
		MaxInviteRecordsPerNetwork: 128,
	}
}
