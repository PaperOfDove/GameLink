package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/game-link/game-link/pkg/protocol"
)

// stateVersion 是 state_file 的格式版本（与协议版本独立演进，目前为 1）。
const stateVersion = 1

// persistedState 是 state_file 的顶层结构。只包含 §5.8 允许的元数据：
// 房间、服务、邀请哈希与有效期、成员（设备公钥）、吊销墓碑与时间戳；
// 绝不包含建房密钥、邀请密钥明文、设备种子、签名或任何中继负载。
type persistedState struct {
	Version int             `json:"version"`
	SavedAt int64           `json:"saved_at"`
	Rooms   []persistedRoom `json:"rooms"`
}

type persistedRoom struct {
	NetworkID string               `json:"network_id"`
	Name      string               `json:"name"`
	Revision  uint64               `json:"revision"`
	CreatedAt int64                `json:"created_at"`
	UpdatedAt int64                `json:"updated_at"`
	Services  []protocol.Service   `json:"services"`
	Members   []persistedMember    `json:"members"`
	Revoked   []persistedTombstone `json:"revoked"`
	Invite    persistedInvite      `json:"invite"`
}

type persistedMember struct {
	MemberID        protocol.MemberID  `json:"member_id"`
	DevicePublicKey protocol.PublicKey `json:"device_public_key"`
	DeviceName      string             `json:"device_name"`
	JoinedAt        int64              `json:"joined_at"`
	LastSeenAt      int64              `json:"last_seen_at"`
}

type persistedTombstone struct {
	MemberID        protocol.MemberID  `json:"member_id"`
	DevicePublicKey protocol.PublicKey `json:"device_public_key"`
}

type persistedInvite struct {
	Configured bool                   `json:"configured"`
	KeyHash    protocol.InviteKeyHash `json:"key_hash,omitempty"`
	ExpiresAt  int64                  `json:"expires_at"`
	UpdatedAt  int64                  `json:"updated_at,omitempty"`
}

// marshalStateLocked 在当前持有 s.mu 时把内存状态序列化为 JSON。
func (s *Server) marshalStateLocked() ([]byte, error) {
	st := persistedState{Version: stateVersion, SavedAt: s.now().Unix(), Rooms: make([]persistedRoom, 0, len(s.rooms))}
	for _, r := range s.rooms {
		if r.deleted {
			continue
		}
		pr := persistedRoom{
			NetworkID: r.id.String(),
			Name:      r.name,
			Revision:  r.revision,
			CreatedAt: r.createdAt,
			UpdatedAt: r.updatedAt,
			Services:  make([]protocol.Service, 0, len(r.services)),
			Members:   make([]persistedMember, 0, len(r.members)),
			Revoked:   make([]persistedTombstone, 0, len(r.revoked)),
			Invite: persistedInvite{
				Configured: r.inviteConfigured,
				ExpiresAt:  r.inviteExpiresAt,
				UpdatedAt:  r.inviteUpdatedAt,
			},
		}
		if r.inviteConfigured {
			pr.Invite.KeyHash = r.inviteHash
		}
		for _, svc := range r.services {
			pr.Services = append(pr.Services, svc)
		}
		sortServices(pr.Services)
		for _, m := range r.members {
			pr.Members = append(pr.Members, persistedMember{
				MemberID:        m.id,
				DevicePublicKey: m.pub,
				DeviceName:      m.name,
				JoinedAt:        m.joinedAt,
				LastSeenAt:      m.lastSeenAt,
			})
		}
		sortPersistedMembers(pr.Members)
		for id, pub := range r.revoked {
			pr.Revoked = append(pr.Revoked, persistedTombstone{MemberID: id, DevicePublicKey: pub})
		}
		sortTombstones(pr.Revoked)
		st.Rooms = append(st.Rooms, pr)
	}
	sortPersistedRooms(st.Rooms)
	return json.MarshalIndent(st, "", "  ")
}

// persistLocked 在持有 s.mu 时把状态原子写入 state_file（未配置则无操作）。
// 失败只记录错误日志（不泄露密钥/载荷），不中断服务。
func (s *Server) persistLocked() {
	if s.statePath == "" {
		return
	}
	data, err := s.marshalStateLocked()
	if err != nil {
		s.logger.Error("state marshal failed", "error", err)
		return
	}
	if err := writeFileAtomic(s.statePath, data, 0o600); err != nil {
		s.logger.Error("state persist failed", "error", err)
		return
	}
}

// loadState 从 state_file 恢复房间/成员/墓碑/邀请哈希。文件不存在视为空状态。
// 文件损坏或结构非法时返回错误（启动失败），不会静默丢弃吊销墓碑等安全状态。
func (s *Server) loadState() error {
	if s.statePath == "" {
		return nil
	}
	data, err := os.ReadFile(s.statePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("server: read state file: %w", err)
	}
	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("server: parse state file: %w", err)
	}
	if st.Version != stateVersion {
		return fmt.Errorf("server: unsupported state file version %d", st.Version)
	}
	for i, pr := range st.Rooms {
		r, err := restoreRoom(pr)
		if err != nil {
			return fmt.Errorf("server: state file room[%d]: %w", i, err)
		}
		if _, dup := s.rooms[r.id]; dup {
			return fmt.Errorf("server: state file has duplicate room %s", r.id)
		}
		s.initRoomBucketsLocked(r)
		s.rooms[r.id] = r
	}
	return nil
}

// restoreRoom 校验并还原一个持久化房间（host=nil、成员全部离线、无中继资源）。
func restoreRoom(pr persistedRoom) (*room, error) {
	id, err := protocol.ParseNetworkID(pr.NetworkID)
	if err != nil || id.IsZero() {
		return nil, errors.New("invalid network_id")
	}
	if !protocol.ValidName(pr.Name) {
		return nil, errors.New("invalid room name")
	}
	if pr.Revision == 0 {
		return nil, errors.New("revision must be >= 1")
	}
	if pr.CreatedAt < 0 || pr.UpdatedAt < 0 {
		return nil, errors.New("negative timestamp")
	}
	r := &room{
		id:        id,
		name:      pr.Name,
		createdAt: pr.CreatedAt,
		updatedAt: pr.UpdatedAt,
		revision:  pr.Revision,
		services:  make(map[protocol.ServiceID]protocol.Service, len(pr.Services)),
		members:   make(map[protocol.MemberID]*memberRec, len(pr.Members)),
		revoked:   make(map[protocol.MemberID]protocol.PublicKey, len(pr.Revoked)),
		streams:   make(map[*relayStream]struct{}),
		routes:    make(map[*route]struct{}),
	}
	type protoPort struct {
		protocol string
		port     int
	}
	seenPorts := make(map[protoPort]protocol.ServiceID, len(pr.Services))
	for _, svc := range pr.Services {
		if err := svc.Validate(); err != nil {
			return nil, fmt.Errorf("invalid service: %w", err)
		}
		if _, dup := r.services[svc.ServiceID]; dup {
			return nil, errors.New("duplicate service_id")
		}
		pp := protoPort{svc.Protocol, svc.ExternalPort}
		if _, dup := seenPorts[pp]; dup {
			return nil, errors.New("duplicate (protocol, external_port)")
		}
		seenPorts[pp] = svc.ServiceID
		r.services[svc.ServiceID] = svc
	}
	for _, pm := range pr.Members {
		if pm.MemberID.IsZero() || pm.DevicePublicKey.IsZero() {
			return nil, errors.New("invalid member record")
		}
		if !protocol.ValidName(pm.DeviceName) {
			return nil, errors.New("invalid member device_name")
		}
		if pm.JoinedAt < 0 || pm.LastSeenAt < 0 {
			return nil, errors.New("negative member timestamp")
		}
		if _, dup := r.members[pm.MemberID]; dup {
			return nil, errors.New("duplicate member_id")
		}
		if _, dup := r.revoked[pm.MemberID]; dup {
			return nil, errors.New("member is both active and revoked")
		}
		if pm.DevicePublicKey.IsZero() {
			return nil, errors.New("zero device public key")
		}
		r.members[pm.MemberID] = &memberRec{
			id:         pm.MemberID,
			pub:        pm.DevicePublicKey,
			name:       pm.DeviceName,
			online:     false,
			joinedAt:   pm.JoinedAt,
			lastSeenAt: pm.LastSeenAt,
		}
	}
	for _, pt := range pr.Revoked {
		if pt.MemberID.IsZero() || pt.DevicePublicKey.IsZero() {
			return nil, errors.New("invalid revoked tombstone")
		}
		if _, dup := r.revoked[pt.MemberID]; dup {
			return nil, errors.New("duplicate revoked tombstone")
		}
		if _, active := r.members[pt.MemberID]; active {
			return nil, errors.New("revoked member is still active")
		}
		r.revoked[pt.MemberID] = pt.DevicePublicKey
	}
	r.inviteConfigured = pr.Invite.Configured
	if r.inviteConfigured {
		if pr.Invite.KeyHash.IsZero() {
			return nil, errors.New("configured invite has zero key_hash")
		}
		r.inviteHash = pr.Invite.KeyHash
	} else if !pr.Invite.KeyHash.IsZero() {
		return nil, errors.New("unconfigured invite has non-zero key_hash")
	}
	if pr.Invite.ExpiresAt < 0 || pr.Invite.UpdatedAt < 0 {
		return nil, errors.New("negative invite timestamp")
	}
	r.inviteExpiresAt = pr.Invite.ExpiresAt
	r.inviteUpdatedAt = pr.Invite.UpdatedAt
	return r, nil
}

// writeFileAtomic 以“同目录临时文件 + fsync + rename”原子写入文件并设置权限。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gamelink-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	// 覆盖已有文件时：Unix 上把临时文件属主/属组恢复为原文件（root 执行可保留
	// root:gamelink 配置、gamelink:gamelink 私钥/state_file 等关系）；无法保留时清理临时文件
	// 并返回明确错误，原文件保持不变（不静默产出属主错误的文件）。
	// 顺序：fchown 在 Chmod 之前 —— chown 可能清除 setuid/setgid 位，之后按最终权限位 Chmod
	// 可保证结果权限确定（普通 0640/0600 不受影响）。Windows 上 preserveOwner 为空操作。
	if err := ownerPreserver(path, tmp); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		// Windows 上 Chmod 只影响只读位，失败也不影响数据完整性；仍然继续。
		if !isWindows() {
			cleanup()
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
