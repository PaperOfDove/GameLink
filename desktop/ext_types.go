package main

import (
	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是 v0.2.5 桌面扩展页（官方扩展 + 虚拟局域网）的 DTO（camelCase，与 frontend/src/api/types.ts 一一对应）。
// 所有切片在返回前保证为非 nil，确保序列化为 [] 而不是 null。

/* ------------------------------ 官方扩展中心 ------------------------------ */

// ExtensionInfo 是已签名官方清单中 virtual-lan 条目的展示信息（名称/简介以清单为准）。
type ExtensionInfo struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Version          string   `json:"version"`
	ReleaseTag       string   `json:"releaseTag"`
	AssetName        string   `json:"assetName"`
	Size             int64    `json:"size"`
	SHA256           string   `json:"sha256"`
	MinClientVersion string   `json:"minClientVersion"`
	MinServerVersion string   `json:"minServerVersion"`
	Platforms        []string `json:"platforms"`
}

// ExtensionLog 是扩展管理与 helper IPC 日志（保留原始消息，供扩展页原样查看；不含载荷/密钥）。
type ExtensionLog struct {
	ID      string `json:"id"`
	TS      int64  `json:"ts"`
	Level   string `json:"level"`  // debug / info / warn / error / success
	Source  string `json:"source"` // client（桌面扩展管理）/ helper（服务 IPC）
	Message string `json:"message"`
}

// ExtensionPacketStats 是 helper 上报的累计包计数（不含载荷）。
type ExtensionPacketStats struct {
	FromTunPackets uint64 `json:"fromTunPackets"`
	FromTunBytes   uint64 `json:"fromTunBytes"`
	ToTunPackets   uint64 `json:"toTunPackets"`
	ToTunBytes     uint64 `json:"toTunBytes"`
	DroppedPackets uint64 `json:"droppedPackets"`
}

// HelperStatus 是虚拟局域网 helper 服务与 IPC 的最新状态。
type HelperStatus struct {
	Supported         bool                 `json:"supported"`
	ServiceInstalled  bool                 `json:"serviceInstalled"`
	ServiceVersion    string               `json:"serviceVersion,omitempty"`
	Connected         bool                 `json:"connected"`
	State             string               `json:"state"` // unknown / disabled / enabled / error
	AdapterName       string               `json:"adapterName,omitempty"`
	IP                string               `json:"ip,omitempty"`
	PrefixLen         int                  `json:"prefixLen,omitempty"`
	Subnet            string               `json:"subnet,omitempty"`
	MTU               int                  `json:"mtu,omitempty"`
	DiscoveryFirewall bool                 `json:"discoveryFirewall"`
	FirewallRules     int                  `json:"firewallRules"`
	PacketStats       ExtensionPacketStats `json:"packetStats"`
	LastError         string               `json:"lastError,omitempty"`
	UpdatedAt         int64                `json:"updatedAt,omitempty"`
}

// ExtensionCenter 是扩展页所需的完整状态快照（Bootstrap.Extensions + 扩展动作返回值）。
type ExtensionCenter struct {
	PlatformSupported bool           `json:"platformSupported"`
	Platform          string         `json:"platform"`
	ClientVersion     string         `json:"clientVersion"`
	ManifestStatus    string         `json:"manifestStatus"` // idle / ok / error
	ManifestCheckedAt int64          `json:"manifestCheckedAt,omitempty"`
	ManifestError     string         `json:"manifestError,omitempty"`
	Extension         *ExtensionInfo `json:"extension"`
	InstalledVersion  string         `json:"installedVersion,omitempty"`
	InstalledAt       int64          `json:"installedAt,omitempty"`
	Enabled           bool           `json:"enabled"`
	UpdateAvailable   bool           `json:"updateAvailable"`
	ServerSupport     string         `json:"serverSupport"` // supported / unsupported / unknown
	Busy              bool           `json:"busy"`
	Stage             string         `json:"stage"`
	StageMessage      string         `json:"stageMessage,omitempty"`
	ProgressReceived  int64          `json:"progressReceived,omitempty"`
	ProgressTotal     int64          `json:"progressTotal,omitempty"`
	Helper            HelperStatus   `json:"helper"`
	LastError         string         `json:"lastError,omitempty"`
	Logs              []ExtensionLog `json:"logs"`
}

/* ------------------------------ 虚拟局域网（房间/租约） ------------------------------ */

type VLANCapabilityDTO struct {
	Version                 int `json:"version"`
	MaxRoomsPerNetwork      int `json:"maxRoomsPerNetwork"`
	MaxLeasesPerRoom        int `json:"maxLeasesPerRoom"`
	MTU                     int `json:"mtu"`
	MaxPacketSize           int `json:"maxPacketSize"`
	MaxDatagramSize         int `json:"maxDatagramSize"`
	MaxFragments            int `json:"maxFragments"`
	PacketsPerSecondPerConn int `json:"packetsPerSecondPerConn"`
	PacketsPerSecondPerRoom int `json:"packetsPerSecondPerRoom"`
	BytesPerSecondPerConn   int `json:"bytesPerSecondPerConn"`
	BytesPerSecondPerRoom   int `json:"bytesPerSecondPerRoom"`
}

type VLANRoomDTO struct {
	RoomID      string `json:"roomId"`
	NetworkID   string `json:"networkId"`
	Name        string `json:"name"`
	Subnet      string `json:"subnet"`
	PoolStart   string `json:"poolStart"`
	PoolEnd     string `json:"poolEnd"`
	StaticStart string `json:"staticStart,omitempty"`
	StaticEnd   string `json:"staticEnd,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type VLANLeaseDTO struct {
	NetworkID  string `json:"networkId"`
	RoomID     string `json:"roomId"`
	OwnerType  string `json:"ownerType"` // host / member
	OwnerID    string `json:"ownerId"`
	IP         string `json:"ip"`
	Mode       string `json:"mode"` // auto / static
	AssignedAt int64  `json:"assignedAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

// VLANStatusDTO 是单个网络上客户端核心缓存的 VLAN 全量状态（由服务端权威快照派生）。
type VLANStatusDTO struct {
	NetworkID         string             `json:"networkId"`
	Connected         bool               `json:"connected"`
	CapabilityKnown   bool               `json:"capabilityKnown"`
	Supported         bool               `json:"supported"`
	Capabilities      []string           `json:"capabilities"`
	Capability        *VLANCapabilityDTO `json:"capability"`
	UnsupportedReason string             `json:"unsupportedReason,omitempty"`
	Synced            bool               `json:"synced"`
	StateKnown        bool               `json:"stateKnown"`
	Active            bool               `json:"active"`
	Rooms             []VLANRoomDTO      `json:"rooms"`
	Leases            []VLANLeaseDTO     `json:"leases"`
	MyLease           *VLANLeaseDTO      `json:"myLease"`
	MyRoom            *VLANRoomDTO       `json:"myRoom"`
	CanManageRooms    bool               `json:"canManageRooms"`
	CanJoin           bool               `json:"canJoin"`
	UpdatedAt         int64              `json:"updatedAt,omitempty"`
}

func vlanRoomDTO(r protocol.VLANRoom) VLANRoomDTO {
	return VLANRoomDTO{
		RoomID:      r.RoomID.String(),
		NetworkID:   r.NetworkID.String(),
		Name:        r.Name,
		Subnet:      r.Subnet,
		PoolStart:   r.PoolStart,
		PoolEnd:     r.PoolEnd,
		StaticStart: r.StaticStart,
		StaticEnd:   r.StaticEnd,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

func vlanLeaseDTO(l protocol.VLANLease) VLANLeaseDTO {
	return VLANLeaseDTO{
		NetworkID:  l.NetworkID.String(),
		RoomID:     l.RoomID.String(),
		OwnerType:  l.OwnerType,
		OwnerID:    l.OwnerID.String(),
		IP:         l.IP,
		Mode:       l.Mode,
		AssignedAt: l.AssignedAt,
		UpdatedAt:  l.UpdatedAt,
	}
}

// vlanStatusDTO 把客户端核心的 VLANStatus 映射为前端 DTO（nil 时返回明确的“未连接/不支持”状态）。
func vlanStatusDTO(vs *client.VLANStatus) *VLANStatusDTO {
	if vs == nil {
		return &VLANStatusDTO{
			Capabilities:      []string{},
			Rooms:             []VLANRoomDTO{},
			Leases:            []VLANLeaseDTO{},
			UnsupportedReason: "尚未连接网络",
		}
	}
	out := &VLANStatusDTO{
		NetworkID:         vs.NetworkID,
		Connected:         vs.Connected,
		CapabilityKnown:   vs.CapabilityKnown,
		Supported:         vs.Supported,
		Capabilities:      append([]string{}, vs.Capabilities...),
		UnsupportedReason: vs.UnsupportedReason,
		Synced:            vs.Synced,
		StateKnown:        vs.StateKnown,
		Active:            vs.Active,
		Rooms:             make([]VLANRoomDTO, 0, len(vs.Rooms)),
		Leases:            make([]VLANLeaseDTO, 0, len(vs.Leases)),
		CanManageRooms:    vs.CanManageRooms,
		CanJoin:           vs.CanJoin,
		UpdatedAt:         vs.UpdatedAt,
	}
	if vs.Capability != nil {
		c := vs.Capability
		out.Capability = &VLANCapabilityDTO{
			Version:                 c.Version,
			MaxRoomsPerNetwork:      c.MaxRoomsPerNetwork,
			MaxLeasesPerRoom:        c.MaxLeasesPerRoom,
			MTU:                     c.MTU,
			MaxPacketSize:           c.MaxPacketSize,
			MaxDatagramSize:         c.MaxDatagramSize,
			MaxFragments:            c.MaxFragments,
			PacketsPerSecondPerConn: c.PacketsPerSecondPerConn,
			PacketsPerSecondPerRoom: c.PacketsPerSecondPerRoom,
			BytesPerSecondPerConn:   c.BytesPerSecondPerConn,
			BytesPerSecondPerRoom:   c.BytesPerSecondPerRoom,
		}
	}
	for _, r := range vs.Rooms {
		out.Rooms = append(out.Rooms, vlanRoomDTO(r))
	}
	for _, l := range vs.Leases {
		out.Leases = append(out.Leases, vlanLeaseDTO(l))
	}
	if vs.MyLease != nil {
		ml := vlanLeaseDTO(*vs.MyLease)
		out.MyLease = &ml
	}
	if vs.MyRoom != nil {
		mr := vlanRoomDTO(*vs.MyRoom)
		out.MyRoom = &mr
	}
	return out
}

/* ------------------------------ VLAN 动作输入 ------------------------------ */

type RefreshVLANInput struct {
	NetworkID string `json:"networkId"`
}

// SaveVLANRoomInput 是创建/编辑房间表单输入（RoomID 为空表示创建）。
type SaveVLANRoomInput struct {
	NetworkID   string `json:"networkId"`
	RoomID      string `json:"roomId,omitempty"`
	Name        string `json:"name"`
	Subnet      string `json:"subnet"`
	PoolStart   string `json:"poolStart"`
	PoolEnd     string `json:"poolEnd"`
	StaticStart string `json:"staticStart,omitempty"`
	StaticEnd   string `json:"staticEnd,omitempty"`
}

type DeleteVLANRoomInput struct {
	NetworkID string `json:"networkId"`
	RoomID    string `json:"roomId"`
}

// VLANLeaseActionInput 用于加入房间与变更自己的租约（Mode: auto / static；static 时 RequestedIP 必填）。
type VLANLeaseActionInput struct {
	NetworkID   string `json:"networkId"`
	RoomID      string `json:"roomId"`
	Mode        string `json:"mode"`
	RequestedIP string `json:"requestedIp,omitempty"`
}

type LeaveVLANInput struct {
	NetworkID string `json:"networkId"`
	RoomID    string `json:"roomId"`
}
