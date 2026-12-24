/**
 * 角色权限辅助：与 `pkg/protocol/roles.go` 的 Can* 函数逐条对应。
 * 前端只用于预检与按权限展示/禁用入口；最终以服务端响应为准。
 */
import {
  PLAYER_INVITE_TTL_SECONDS,
  ROLE_ADMIN,
  ROLE_GUEST,
  ROLE_HOST,
  ROLE_PLAYER,
  isMemberRole,
  type InviteRecord,
  type MemberRole,
  type Role,
  type Tunnel,
  type TunnelLockLevel,
} from '../api/types';

export interface Actor {
  role: Role;
  memberId: string;
}

export function isRole(value: unknown): value is Role {
  return value === 1 || value === 2 || value === 3 || value === 4;
}

/** 房主/管理员可选 {0,86400,259200,604800}；玩家固定 600；访客不可。 */
export function inviteTtlAllowed(role: Role, ttlSeconds: number): boolean {
  if (role === ROLE_HOST || role === ROLE_ADMIN) {
    return ttlSeconds === 0 || ttlSeconds === 86400 || ttlSeconds === 259200 || ttlSeconds === 604800;
  }
  if (role === ROLE_PLAYER) return ttlSeconds === PLAYER_INVITE_TTL_SECONDS;
  return false;
}

export function canCreateInvite(role: Role): boolean {
  return role === ROLE_HOST || role === ROLE_ADMIN || role === ROLE_PLAYER;
}

export function canCreateTunnel(role: Role): boolean {
  return role === ROLE_HOST || role === ROLE_ADMIN || role === ROLE_PLAYER;
}

/**
 * 房主：任意成员 → 2/3/4；管理员：仅当前为玩家/访客的成员 → 仅玩家/访客。
 * 任何角色都不能把成员设为房主；管理员不能管理管理员/房主，也不能授予管理员。
 */
export function canManageRole(actor: Role, targetCurrent: Role, newRole: Role): boolean {
  if (!isMemberRole(newRole)) return false;
  if (actor === ROLE_HOST) return isMemberRole(targetCurrent);
  if (actor === ROLE_ADMIN) {
    return (
      (targetCurrent === ROLE_PLAYER || targetCurrent === ROLE_GUEST) &&
      (newRole === ROLE_PLAYER || newRole === ROLE_GUEST)
    );
  }
  return false;
}

/** 返回 actor 可将 target 变更到的合法角色（不含当前角色）；空数组表示没有管理入口。 */
export function assignableRoles(actor: Role, targetCurrent: Role): MemberRole[] {
  const candidates: MemberRole[] = actor === ROLE_HOST ? [ROLE_ADMIN, ROLE_PLAYER, ROLE_GUEST] : [ROLE_PLAYER, ROLE_GUEST];
  return candidates.filter((role) => role !== targetCurrent && canManageRole(actor, targetCurrent, role));
}

export function canKickMember(actor: Role, targetCurrent: Role): boolean {
  if (!isMemberRole(targetCurrent)) return false;
  if (actor === ROLE_HOST) return true;
  if (actor === ROLE_ADMIN) return targetCurrent === ROLE_PLAYER || targetCurrent === ROLE_GUEST;
  return false;
}

/** 修改隧道参数：必须是该隧道所有者，且当前角色不是访客（访客保留仅可删除）。 */
export function canEditTunnel(actor: Role, isOwner: boolean): boolean {
  return isOwner && (actor === ROLE_HOST || actor === ROLE_ADMIN || actor === ROLE_PLAYER);
}

/**
 * 删除隧道：所有者始终可删；房主任意；管理员仅可删玩家/访客拥有的隧道；
 * 玩家/访客不能删他人隧道。
 */
export function canDeleteTunnel(actor: Role, isOwner: boolean, targetOwnerRole: Role): boolean {
  if (!isRole(actor)) return false;
  if (isOwner) return true;
  if (actor === ROLE_HOST) return true;
  if (actor === ROLE_ADMIN) return targetOwnerRole === ROLE_PLAYER || targetOwnerRole === ROLE_GUEST;
  return false;
}

/**
 * 禁用锁定：房主可锁定管理员/玩家拥有的他人隧道（host 级）；
 * 管理员仅可锁定玩家拥有的他人隧道（admin 级）；不能锁定自己的隧道或房主隧道/访客保留隧道。
 */
export function canLockTunnel(actor: Role, targetOwnerRole: Role, isOwn = false): boolean {
  if (isOwn) return false;
  if (actor === ROLE_HOST) return targetOwnerRole === ROLE_ADMIN || targetOwnerRole === ROLE_PLAYER;
  if (actor === ROLE_ADMIN) return targetOwnerRole === ROLE_PLAYER;
  return false;
}

/** 解锁：房主可解 admin/host 两种级别；管理员仅可解 admin 级。 */
export function canUnlockLevel(actor: Role, level: TunnelLockLevel): boolean {
  if (level !== 'admin' && level !== 'host') return false;
  if (actor === ROLE_HOST) return true;
  if (actor === ROLE_ADMIN) return level === 'admin';
  return false;
}

/**
 * 邀请可见/可撤销范围：
 *  - 房主：全部记录；
 *  - 管理员：自己创建的记录 + 邀请者当前仍为玩家/访客的成员所创建的记录；
 *  - 玩家/访客：仅自己创建的记录。
 */
export function canSeeInvite(
  actor: Actor,
  rec: Pick<InviteRecord, 'inviterType' | 'inviterId'>,
  members: ReadonlyArray<{ memberId: string; role: Role }>,
): boolean {
  if (actor.role === ROLE_HOST) return true;
  if (actor.role !== ROLE_ADMIN && actor.role !== ROLE_PLAYER && actor.role !== ROLE_GUEST) return false;
  const ownRecord = rec.inviterType === 'member' && rec.inviterId === actor.memberId && actor.memberId !== '';
  if (ownRecord) return true;
  if (actor.role === ROLE_ADMIN) {
    if (rec.inviterType !== 'member') return false;
    const inviter = members.find((m) => m.memberId === rec.inviterId);
    return Boolean(inviter && (inviter.role === ROLE_PLAYER || inviter.role === ROLE_GUEST));
  }
  return false;
}

/**
 * 某条记录当前是否由自己创建（用当前角色对应身份判断）：
 *  - 房主：inviterType=host；
 *  - 成员：inviterType=member 且 inviterId=我的成员 ID。
 */
export function isOwnInviteRecord(actor: Actor, rec: Pick<InviteRecord, 'inviterType' | 'inviterId'>): boolean {
  if (actor.role === ROLE_HOST) return rec.inviterType === 'host';
  return rec.inviterType === 'member' && actor.memberId !== '' && rec.inviterId === actor.memberId;
}

/** 撤销入口：仅 active 记录 + 在可见/可撤销范围内。 */
export function canRevokeInvite(
  actor: Actor,
  rec: Pick<InviteRecord, 'inviterType' | 'inviterId' | 'status'>,
  members: ReadonlyArray<{ memberId: string; role: Role }>,
): boolean {
  return rec.status === 'active' && canSeeInvite(actor, rec, members);
}

export function isOwnTunnel(actor: Actor, tunnel: Pick<Tunnel, 'ownerType' | 'ownerId'>): boolean {
  if (actor.role === ROLE_HOST) return tunnel.ownerType === 'host';
  return tunnel.ownerType === 'member' && actor.memberId !== '' && tunnel.ownerId === actor.memberId;
}

/** 隧道所有者的当前角色：房主隧道为 1；成员隧道取成员当前角色（已离开按访客处理，仅影响显示兜底）。 */
export function tunnelOwnerRole(
  tunnel: Pick<Tunnel, 'ownerType' | 'ownerId'>,
  members: ReadonlyArray<{ memberId: string; role: Role }>,
): Role {
  if (tunnel.ownerType === 'host') return ROLE_HOST;
  const owner = members.find((m) => m.memberId === tunnel.ownerId);
  return owner ? owner.role : ROLE_GUEST;
}

export interface TunnelActions {
  isOwn: boolean;
  ownerRole: Role;
  /** 编辑参数（仅所有者且非访客保留）。 */
  canEdit: boolean;
  /** 删除。 */
  canDelete: boolean;
  /** 显示启用/停用开关：仅所有者且非访客保留。 */
  showEnabledSwitch: boolean;
  canDisable: boolean;
  canEnable: boolean;
  /** 启用被阻止的原因（锁/配额禁用）。 */
  enableBlockedReason: string | null;
  /** 对他人隧道施加禁用锁定。 */
  canLock: boolean;
  lockLabel: string | null;
  /** 解除已有锁。 */
  canUnlock: boolean;
}

/**
 * 计算某条隧道对当前操作者的全部可用动作。
 *  - 所有者：可编辑/启停/删除（访客保留仅删除；被锁/配额禁用时不可启用，但仍可停用）。
 *  - 房主对管理员/玩家隧道：可锁定（admin 锁可升级为 host 锁）/解锁/删除；不可改参数或启停。
 *  - 管理员对玩家隧道：可锁定/解锁 admin 锁/删除；对管理员/房主隧道无任何操作。
 */
export function tunnelActions(actor: Actor, tunnel: Tunnel, members: ReadonlyArray<{ memberId: string; role: Role }>): TunnelActions {
  const isOwn = isOwnTunnel(actor, tunnel);
  const ownerRole = tunnelOwnerRole(tunnel, members);
  const guestRetained = tunnel.guestRetained || (isOwn && actor.role === ROLE_GUEST);
  const canEdit = canEditTunnel(actor.role, isOwn) && !guestRetained;
  const canDelete = canDeleteTunnel(actor.role, isOwn, ownerRole);
  const showEnabledSwitch = isOwn && !guestRetained && canCreateTunnel(actor.role);
  let enableBlockedReason: string | null = null;
  if (tunnel.lock) enableBlockedReason = '已被管理员/房主锁定，不能启用（被锁定的隧道仍可停用）';
  else if (tunnel.quotaDisabled) enableBlockedReason = `玩家配额为 ${2} 条：这是超出配额的最新 2 条之外的隧道，不能启用`;
  const canDisable = showEnabledSwitch && tunnel.enabled;
  const canEnable = showEnabledSwitch && !tunnel.enabled && enableBlockedReason === null;

  let canLock = false;
  let lockLabel: string | null = null;
  if (canLockTunnel(actor.role, ownerRole, isOwn)) {
    if (!tunnel.lock) {
      canLock = true;
      lockLabel = actor.role === ROLE_HOST ? '锁定（房主级）' : '锁定';
    } else if (actor.role === ROLE_HOST && tunnel.lock.level === 'admin') {
      // 房主可把管理员级锁升级为房主级锁
      canLock = true;
      lockLabel = '升级为房主锁定';
    }
  }
  const canUnlock = tunnel.lock !== null && canUnlockLevel(actor.role, tunnel.lock.level);

  return {
    isOwn,
    ownerRole,
    canEdit,
    canDelete,
    showEnabledSwitch,
    canDisable,
    canEnable,
    enableBlockedReason,
    canLock,
    lockLabel,
    canUnlock,
  };
}

export { ROLE_HOST, ROLE_ADMIN, ROLE_PLAYER, ROLE_GUEST };
