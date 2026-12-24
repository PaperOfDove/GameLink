package protocol

import "fmt"

// Role 是网络内的四级角色枚举（JSON 中为整数 1..4）：
//
//	1 房主（host）   ：唯一、不可变；凭建房密钥认证；拥有网络并可管理全部成员/邀请/隧道。
//	2 管理员（admin）：由房主授予的成员；可管理玩家/访客，不能管理管理员/房主。
//	3 玩家（player）：普通成员；可自建至多 2 条隧道并分享一个固定 600 秒的邀请码。
//	4 访客（guest）：通过邀请码加入的默认角色；不可建隧道/分享邀请码，仅可访问在线隧道。
//
// 房主不是成员记录（不出现在 NetworkState.Members 中），其资料在 NetworkState.Host。
type Role uint8

const (
	// RoleHost 是房主（1）。只能作为房主会话角色，不能授予成员。
	RoleHost Role = 1
	// RoleAdmin 是管理员（2）。
	RoleAdmin Role = 2
	// RolePlayer 是玩家（3）。
	RolePlayer Role = 3
	// RoleGuest 是访客（4）；所有 MEMBER_JOIN 的初始角色。
	RoleGuest Role = 4
)

// String 返回角色的可读名称（未知值输出 role(N)）。
func (r Role) String() string {
	switch r {
	case RoleHost:
		return "host"
	case RoleAdmin:
		return "admin"
	case RolePlayer:
		return "player"
	case RoleGuest:
		return "guest"
	default:
		return fmt.Sprintf("role(%d)", uint8(r))
	}
}

// Valid 报告是否为协议定义的四级角色之一。
func (r Role) Valid() bool { return r >= RoleHost && r <= RoleGuest }

// IsMember 报告角色是否为加入型成员（管理员/玩家/访客，不含房主）。
func (r Role) IsMember() bool { return r >= RoleAdmin && r <= RoleGuest }

// 隧道所有者类型（Tunnel.OwnerType）。房主拥有的隧道 OwnerID 为零；成员拥有的隧道 OwnerID 为成员 ID。
const (
	OwnerTypeHost   = "host"
	OwnerTypeMember = "member"
)

// 管理员/房主锁定级别（TunnelLock.Level）。
const (
	// LockLevelAdmin 是管理员级锁定：管理员或房主可解除。
	LockLevelAdmin = "admin"
	// LockLevelHost 是房主级锁定：仅房主可解除。
	LockLevelHost = "host"
)

// ValidLockLevel 报告锁定级别是否合法。
func ValidLockLevel(level string) bool { return level == LockLevelAdmin || level == LockLevelHost }

// 邀请记录状态（InviteRecord.Status）。
const (
	InviteStatusActive   = "active"   // 当前唯一有效
	InviteStatusReplaced = "replaced" // 被同一邀请者创建的新邀请码替换
	InviteStatusRevoked  = "revoked"  // 被主动撤销
	InviteStatusExpired  = "expired"  // 已过期（由 expires_at 与服务器时间计算）
	InviteStatusInvalid  = "invalid"  // 因角色变更或邀请者被移除而永久失效
)

// 邀请记录失效原因（InviteRecord.InvalidReason）；active 时为空串。
const (
	InviteReasonReplaced       = "replaced"
	InviteReasonRevoked        = "revoked"
	InviteReasonExpired        = "expired"
	InviteReasonRoleChanged    = "role_changed"
	InviteReasonInviterRemoved = "inviter_removed"
)

// 邀请有效期（秒）。房主/管理员可选 1 日/3 日/7 日/长期（0）；玩家固定 600 秒且不可自选。
const (
	InviteTTLNeverSeconds  int64 = 0
	InviteTTL1DaySeconds   int64 = 86400
	InviteTTL3DaysSeconds  int64 = 259200
	InviteTTL7DaysSeconds  int64 = 604800
	InviteTTLPlayerSeconds int64 = 600
)

// InviteTTLAllowed 报告角色 role 是否允许请求 ttlSeconds 的邀请有效期。
// 房主/管理员仅允许 {0, 86400, 259200, 604800}；玩家仅允许 600；访客/非法角色一律不允许。
func InviteTTLAllowed(role Role, ttlSeconds int64) bool {
	switch role {
	case RoleHost, RoleAdmin:
		return ttlSeconds == InviteTTLNeverSeconds || ttlSeconds == InviteTTL1DaySeconds ||
			ttlSeconds == InviteTTL3DaysSeconds || ttlSeconds == InviteTTL7DaysSeconds
	case RolePlayer:
		return ttlSeconds == InviteTTLPlayerSeconds
	default:
		return false
	}
}

// 角色权限辅助（server 强制、client 预检、qa 对照共用同一套规则）。

// CanCreateNetwork 报告角色是否可创建/打开/删除持久化网络（仅房主）。
func CanCreateNetwork(role Role) bool { return role == RoleHost }

// CanCreateInvite 报告角色是否可创建（或替换）自己的邀请码：房主/管理员/玩家；访客不可。
func CanCreateInvite(role Role) bool {
	return role == RoleHost || role == RoleAdmin || role == RolePlayer
}

// CanManageRole 报告 actor 是否可将当前角色为 targetCurrent 的成员改为 newRole。
//   - 房主：任意成员（2/3/4）→ 任意 2/3/4；不能设为房主(1)。
//   - 管理员：仅当前为玩家/访客的成员 → 仅玩家/访客；不能管理管理员/房主，也不能授予管理员。
//   - 玩家/访客/非法角色：禁止。
func CanManageRole(actor, targetCurrent, newRole Role) bool {
	if !newRole.IsMember() {
		return false
	}
	switch actor {
	case RoleHost:
		return targetCurrent.IsMember()
	case RoleAdmin:
		return (targetCurrent == RolePlayer || targetCurrent == RoleGuest) &&
			(newRole == RolePlayer || newRole == RoleGuest)
	default:
		return false
	}
}

// CanKickMember 报告 actor 是否可踢出当前角色为 targetCurrent 的成员。
// 房主可踢任意成员；管理员仅可踢玩家/访客；玩家/访客不可；房主不可作为目标。
func CanKickMember(actor, targetCurrent Role) bool {
	if !targetCurrent.IsMember() {
		return false
	}
	switch actor {
	case RoleHost:
		return true
	case RoleAdmin:
		return targetCurrent == RolePlayer || targetCurrent == RoleGuest
	default:
		return false
	}
}

// CanSeeInvite 报告 actor 是否可查看/撤销邀请记录 rec（列表过滤与撤销鉴权共用）：
//   - 房主：全部记录（含已离开邀请者的历史记录）；
//   - 管理员：自己创建的记录，以及邀请者当前仍为玩家/访客的成员所创建的记录；
//   - 玩家/访客：仅自己创建的记录；
//   - 其他：无。
//
// inviterExists/inviterCurrentRole 描述记录中邀请者（成员）当前是否仍存在及其当前角色；
// 房主创建的记录 inviterExists=true、inviterCurrentRole=RoleHost。被踢出成员的历史记录仅房主可见。
func CanSeeInvite(actorRole Role, actorMemberID MemberID, rec InviteRecord, inviterExists bool, inviterCurrentRole Role) bool {
	if actorRole == RoleHost {
		return true
	}
	if actorRole != RoleAdmin && actorRole != RolePlayer && actorRole != RoleGuest {
		return false
	}
	ownRecord := rec.InviterType == OwnerTypeMember && rec.InviterID == actorMemberID
	// 自己的记录（包括历史记录）可见；此规则对管理员、玩家、访客一致。
	if ownRecord {
		return true
	}
	if actorRole == RoleAdmin {
		return inviterExists && rec.InviterType == OwnerTypeMember &&
			(inviterCurrentRole == RolePlayer || inviterCurrentRole == RoleGuest)
	}
	return false
}

// CanCreateTunnel 报告角色是否可创建自己的隧道：房主/管理员/玩家；访客不可。
func CanCreateTunnel(role Role) bool {
	return role == RoleHost || role == RoleAdmin || role == RolePlayer
}

// CanEditTunnel 报告 actor 是否可修改隧道参数：必须是该隧道的所有者，且当前角色不是访客
// （访客保留的隧道仅可删除）。
func CanEditTunnel(actor Role, isOwner bool) bool {
	return isOwner && (actor == RoleHost || actor == RoleAdmin || actor == RolePlayer)
}

// CanDeleteTunnel 报告 actor 是否可删除隧道：
//   - 所有者本人始终可删除自己的隧道（含访客保留的隧道）；
//   - 房主可删除任意隧道；
//   - 管理员可删除玩家/访客拥有的隧道（不能删除其他管理员或房主的隧道）；
//   - 玩家/访客不能删除他人隧道。
//
// targetOwnerRole 是隧道所有者的当前角色（房主隧道为 RoleHost；成员隧道取成员当前角色）。
func CanDeleteTunnel(actor Role, isOwner bool, targetOwnerRole Role) bool {
	if !actor.Valid() {
		return false
	}
	if isOwner {
		return true
	}
	switch actor {
	case RoleHost:
		return true
	case RoleAdmin:
		return targetOwnerRole == RolePlayer || targetOwnerRole == RoleGuest
	default:
		return false
	}
}

// CanLockTunnel 报告 actor 是否可对目标隧道施加禁用锁定：
//   - 房主可锁定管理员/玩家拥有的隧道（形成 host 级锁，仅房主可解）；
//   - 管理员仅可锁定玩家拥有的隧道（形成 admin 级锁）；
//   - 不能锁定自己的隧道（自己的隧道用 TUNNEL_SET_ENABLED 启停）、房主隧道或访客保留隧道；
//   - 玩家/访客不可。
func CanLockTunnel(actor Role, targetOwnerRole Role) bool {
	switch actor {
	case RoleHost:
		return targetOwnerRole == RoleAdmin || targetOwnerRole == RolePlayer
	case RoleAdmin:
		return targetOwnerRole == RolePlayer
	default:
		return false
	}
}

// CanUnlockLevel 报告 actor 是否可解除级别为 level 的锁定：
// 房主可解除 admin/host 两种级别；管理员只能解除 admin 级；玩家/访客不可。
// 权限按操作者当前角色与锁级别判定，与操作者是否为该锁的施加者或隧道所有者无关。
func CanUnlockLevel(actor Role, level string) bool {
	if !ValidLockLevel(level) {
		return false
	}
	switch actor {
	case RoleHost:
		return true
	case RoleAdmin:
		return level == LockLevelAdmin
	default:
		return false
	}
}
