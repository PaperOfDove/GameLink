package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

// 状态持久化：直接使用共享包 pkg/config 的 state_file v2 模型与严格校验/原子写：
//   - LoadServerState：文件不存在 → 空状态；v1/损坏/非法 → 明确错误（拒绝启动，绝不覆盖旧文件）；
//   - SaveServerState：每次成功变更在响应前原子落盘（同目录临时文件 + Sync + rename，0600），
//     写出前清在线字段（Tunnel.Online=false）并校验全部不变量；失败返回错误（调用方回 INTERNAL）。
//
// 状态文件只含 §5.8.3 允许的元数据：网络、宿主资料、成员（设备公钥/指纹哈希）、邀请记录（key_hash）、
// 隧道声明/状态/锁/配额/保留标记、封禁指纹与时间戳；绝不含建房密钥、邀请密钥明文、设备种子、私钥或负载。

// buildStateLocked 把内存状态投影为 config.ServerState v2（调用方持有 Server.mu）。
// 在线/会话/流/路由等易失状态不写入；SaveServerState 会再次清理并排序。
func (s *Server) buildStateLocked() *config.ServerState {
	st := &config.ServerState{
		Version:  config.StateVersion,
		Networks: make([]config.PersistedNetwork, 0, len(s.networks)),
	}
	for _, n := range s.networks {
		if n.deleted {
			continue
		}
		pn := config.PersistedNetwork{
			NetworkID: n.id,
			Name:      n.name,
			Revision:  n.revision,
			HostProfile: config.PersistedHostProfile{
				DeviceName: n.hostProfile.deviceName,
				Nickname:   n.hostProfile.nickname,
				LastSeenAt: n.hostProfile.lastSeenAt,
			},
			Members:            make([]config.PersistedMember, 0, len(n.members)),
			Tunnels:            make([]protocol.Tunnel, 0, len(n.tunnels)),
			Invites:            append(make([]config.PersistedInviteRecord, 0, len(n.invites)), n.invites...),
			BannedFingerprints: make([]config.PersistedBannedFingerprint, 0, len(n.banned)),
			CreatedAt:          n.createdAt,
			UpdatedAt:          n.updatedAt,
		}
		for _, m := range n.members {
			pn.Members = append(pn.Members, config.PersistedMember{
				MemberID:        m.id,
				Role:            m.role,
				DevicePublicKey: m.pub,
				FingerprintHash: m.fingerprint,
				DeviceName:      m.deviceName,
				Nickname:        m.nickname,
				JoinedAt:        m.joinedAt,
				LastSeenAt:      m.lastSeenAt,
			})
		}
		for _, t := range n.tunnels {
			cp := *t
			if cp.Lock != nil {
				lockCopy := *cp.Lock
				cp.Lock = &lockCopy
			}
			cp.Online = false // 在线状态是易失字段，不持久化
			pn.Tunnels = append(pn.Tunnels, cp)
		}
		for _, b := range n.banned {
			pn.BannedFingerprints = append(pn.BannedFingerprints, b)
		}
		// v0.2.5 可选 VLAN：仅当存在房间/租约时写出 vlan 字段（空/无数据省略，旧状态形状不变）。
		// 在线状态、重组缓冲、令牌桶、包计数均为易失数据，不持久化。
		pn.VLAN = s.buildPersistedVLANLocked(n)
		st.Networks = append(st.Networks, pn)
	}
	return st
}

// persistLocked 在持有 Server.mu 时把状态原子写入 state_file（未配置则无操作）。
// 成功返回 nil；失败返回错误并记录日志（不泄露密钥/载荷），调用方必须以 INTERNAL 响应且不得确认成功。
func (s *Server) persistLocked() error {
	if s.statePath == "" {
		return nil
	}
	if err := config.SaveServerState(s.statePath, s.buildStateLocked()); err != nil {
		s.logger.Error("state persist failed", "error", err)
		return err
	}
	return nil
}

// loadState 从 state_file 恢复全部持久化网络。文件不存在视为空状态。
// 旧 v1 状态、损坏或违反不变量的状态返回明确错误（启动失败），绝不覆盖旧文件。
func (s *Server) loadState() error {
	if s.statePath == "" {
		return nil
	}
	st, err := config.LoadServerState(s.statePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("server: load state_file %q: %w", s.statePath, err)
	}
	for i := range st.Networks {
		n, err := restoreNetwork(st.Networks[i])
		if err != nil {
			return fmt.Errorf("server: state_file %q networks[%d]: %w", s.statePath, i, err)
		}
		if _, dup := s.networks[n.id]; dup {
			return fmt.Errorf("server: state_file %q has duplicate network %s", s.statePath, n.id)
		}
		s.initNetworkBucketsLocked(n)
		for _, rs := range n.vlanRooms {
			s.initVLANRoomBucketsLocked(rs)
		}
		s.networks[n.id] = n
	}
	return nil
}

// restoreNetwork 把持久化网络还原为内存状态：全部成员/宿主离线、无会话/中继资源；
// revision、enabled、lock、quota_disabled、guest_retained、角色/公钥/指纹哈希/邀请记录/封禁/时间戳全部恢复。
func restoreNetwork(pn config.PersistedNetwork) (*network, error) {
	n := &network{
		id:        pn.NetworkID,
		name:      pn.Name,
		revision:  pn.Revision,
		createdAt: pn.CreatedAt,
		updatedAt: pn.UpdatedAt,
		hostProfile: hostProfile{
			deviceName: pn.HostProfile.DeviceName,
			nickname:   pn.HostProfile.Nickname,
			lastSeenAt: pn.HostProfile.LastSeenAt,
		},
		host:    nil,
		members: make(map[protocol.MemberID]*memberRec, len(pn.Members)),
		tunnels: make(map[protocol.ServiceID]*protocol.Tunnel, len(pn.Tunnels)),
		invites: append(make([]config.PersistedInviteRecord, 0, len(pn.Invites)), pn.Invites...),
		banned:  make(map[protocol.DeviceFingerprintHash]config.PersistedBannedFingerprint, len(pn.BannedFingerprints)),
		streams: make(map[*relayStream]struct{}),
		routes:  make(map[*route]struct{}),
	}
	for _, pm := range pn.Members {
		n.members[pm.MemberID] = &memberRec{
			id:          pm.MemberID,
			role:        pm.Role,
			pub:         pm.DevicePublicKey,
			fingerprint: pm.FingerprintHash,
			deviceName:  pm.DeviceName,
			nickname:    pm.Nickname,
			joinedAt:    pm.JoinedAt,
			lastSeenAt:  pm.LastSeenAt,
		}
	}
	for i := range pn.Tunnels {
		t := pn.Tunnels[i]
		t.Online = false
		if t.Lock != nil {
			lockCopy := *t.Lock
			t.Lock = &lockCopy
		}
		n.tunnels[t.ServiceID] = &t
	}
	for _, b := range pn.BannedFingerprints {
		n.banned[b.FingerprintHash] = b
	}
	sortInvites(n.invites)
	// v0.2.5 可选 VLAN：恢复房间/租约（桶/重组器等易失资源在 loadState 初始化）。
	if err := restoreVLANState(n, pn.VLAN); err != nil {
		return nil, err
	}
	return n, nil
}

// writeFileAtomic 以“同目录临时文件 + fsync + rename”原子写入文件并设置权限。
// 用于 init 写证书/私钥/配置（含 Unix 属主保留）；state_file 由 config.SaveServerState 原子写。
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
	// root:gamelink 配置、gamelink:gamelink 私钥等关系）；无法保留时清理临时文件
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
