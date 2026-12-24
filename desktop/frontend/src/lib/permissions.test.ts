import { describe, expect, it } from 'vitest';
import type { InviteRecord, Tunnel } from '../api/types';
import {
  assignableRoles,
  canCreateInvite,
  canCreateTunnel,
  canDeleteTunnel,
  canEditTunnel,
  canKickMember,
  canLockTunnel,
  canManageRole,
  canRevokeInvite,
  canSeeInvite,
  canUnlockLevel,
  inviteTtlAllowed,
  tunnelActions,
} from './permissions';

const R1 = 1 as const;
const R2 = 2 as const;
const R3 = 3 as const;
const R4 = 4 as const;
const ROLES = [R1, R2, R3, R4] as const;

function tunnel(partial: Partial<Tunnel>): Tunnel {
  return {
    serviceId: 'svc',
    name: '测试隧道',
    protocol: 'tcp',
    localPort: 25565,
    externalPort: 25565,
    ownerType: 'member',
    ownerId: 'm-owner',
    enabled: true,
    lock: null,
    quotaDisabled: false,
    guestRetained: false,
    online: true,
    createdAt: 1,
    updatedAt: 1,
    ...partial,
  };
}

describe('角色管理权限矩阵（CanManageRole / CanKickMember）', () => {
  it('房主：任意成员可改为 管理员/玩家/访客；不能设为房主', () => {
    for (const target of [R2, R3, R4] as const) {
      expect(canManageRole(R1, target, R2)).toBe(true);
      expect(canManageRole(R1, target, R3)).toBe(true);
      expect(canManageRole(R1, target, R4)).toBe(true);
      expect(canManageRole(R1, target, R1)).toBe(false);
      expect(canKickMember(R1, target)).toBe(true);
    }
    expect(canKickMember(R1, R1)).toBe(false);
    expect(assignableRoles(R1, R2).sort()).toEqual([3, 4]);
    expect(assignableRoles(R1, R3).sort()).toEqual([2, 4]);
    expect(assignableRoles(R1, R4).sort()).toEqual([2, 3]);
  });

  it('管理员：仅可把玩家/访客改为 玩家↔访客；不能管理管理员/房主，不能授予管理员', () => {
    expect(canManageRole(R2, R3, R4)).toBe(true);
    expect(canManageRole(R2, R4, R3)).toBe(true);
    expect(canManageRole(R2, R3, R2)).toBe(false);
    expect(canManageRole(R2, R4, R2)).toBe(false);
    expect(canManageRole(R2, R2, R3)).toBe(false);
    expect(canManageRole(R2, R2, R4)).toBe(false);
    expect(canManageRole(R2, R2, R2)).toBe(false);
    expect(canManageRole(R2, R1, R3)).toBe(false);
    for (const target of ROLES) {
      for (const next of ROLES) {
        if (target === R3 && next === R4) continue;
        if (target === R4 && next === R3) continue;
        if (target === R3 && next === R3) continue;
        if (target === R4 && next === R4) continue;
        expect(canManageRole(R2, target, next)).toBe(false);
      }
    }
    expect(assignableRoles(R2, R3)).toEqual([4]);
    expect(assignableRoles(R2, R4)).toEqual([3]);
    expect(assignableRoles(R2, R2)).toEqual([]);
    expect(canKickMember(R2, R3)).toBe(true);
    expect(canKickMember(R2, R4)).toBe(true);
    expect(canKickMember(R2, R2)).toBe(false);
    expect(canKickMember(R2, R1)).toBe(false);
  });

  it('玩家/访客：不能管理角色或踢人；也不能新建网络（由客户端仅房主提供入口）', () => {
    for (const actor of [R3, R4] as const) {
      for (const target of ROLES) {
        for (const next of ROLES) expect(canManageRole(actor, target, next)).toBe(false);
        expect(canKickMember(actor, target)).toBe(false);
        expect(assignableRoles(actor, target)).toEqual([]);
      }
    }
  });
});

describe('邀请码权限与时长', () => {
  it('房主/管理员：{0,1d,3d,7d}；玩家固定 600；访客不可', () => {
    for (const ttl of [0, 86400, 259200, 604800]) {
      expect(inviteTtlAllowed(R1, ttl)).toBe(true);
      expect(inviteTtlAllowed(R2, ttl)).toBe(true);
      expect(inviteTtlAllowed(R3, ttl)).toBe(false);
    }
    expect(inviteTtlAllowed(R3, 600)).toBe(true);
    for (const ttl of [60, 1200, 3600, 86401]) {
      expect(inviteTtlAllowed(R1, ttl)).toBe(false);
      expect(inviteTtlAllowed(R2, ttl)).toBe(false);
    }
    for (const ttl of [0, 600, 86400]) expect(inviteTtlAllowed(R4, ttl)).toBe(false);
    expect(canCreateInvite(R1)).toBe(true);
    expect(canCreateInvite(R2)).toBe(true);
    expect(canCreateInvite(R3)).toBe(true);
    expect(canCreateInvite(R4)).toBe(false);
  });

  const members = [
    { memberId: 'admin1', role: R2 },
    { memberId: 'admin2', role: R2 },
    { memberId: 'player1', role: R3 },
    { memberId: 'guest1', role: R4 },
  ];
  const rec = (inviterType: 'host' | 'member', inviterId: string): Pick<InviteRecord, 'inviterType' | 'inviterId'> => ({
    inviterType,
    inviterId,
  });

  it('邀请可见/可撤销范围：房主全部；管理员自己+玩家/访客；玩家/访客仅自己', () => {
    const records = [
      rec('host', ''),
      rec('member', 'admin1'),
      rec('member', 'admin2'),
      rec('member', 'player1'),
      rec('member', 'guest1'),
      rec('member', 'removed'),
    ];
    expect(records.filter((r) => canSeeInvite({ role: R1, memberId: '' }, r, members))).toHaveLength(6);
    expect(records.filter((r) => canSeeInvite({ role: R2, memberId: 'admin1' }, r, members))).toEqual([
      records[1],
      records[3],
      records[4],
    ]);
    expect(records.filter((r) => canSeeInvite({ role: R3, memberId: 'player1' }, r, members))).toEqual([records[3]]);
    expect(records.filter((r) => canSeeInvite({ role: R4, memberId: 'guest1' }, r, members))).toEqual([records[4]]);
    // 被踢出成员的历史记录仅房主可见
    expect(canSeeInvite({ role: R2, memberId: 'admin1' }, records[5]!, members)).toBe(false);
    expect(canSeeInvite({ role: R3, memberId: 'player1' }, records[5]!, members)).toBe(false);
  });

  it('撤销入口仅对派生后仍为 active 的可见记录开放', () => {
    const active = { ...rec('member', 'admin1'), status: 'active' as const };
    const expired = { ...rec('member', 'admin1'), status: 'expired' as const };
    expect(canRevokeInvite({ role: R2, memberId: 'admin1' }, active, members)).toBe(true);
    expect(canRevokeInvite({ role: R2, memberId: 'admin1' }, expired, members)).toBe(false);
    expect(canRevokeInvite({ role: R2, memberId: 'admin2' }, active, members)).toBe(false);
    expect(canRevokeInvite({ role: R1, memberId: '' }, { ...rec('host', ''), status: 'active' }, members)).toBe(true);
  });
});

describe('隧道权限：编辑 / 删除 / 锁定 / 解锁', () => {
  it('创建与编辑：访客保留仅可删除，其余角色仅能编辑自己的隧道', () => {
    expect(canCreateTunnel(R1)).toBe(true);
    expect(canCreateTunnel(R2)).toBe(true);
    expect(canCreateTunnel(R3)).toBe(true);
    expect(canCreateTunnel(R4)).toBe(false);
    expect(canEditTunnel(R1, true)).toBe(true);
    expect(canEditTunnel(R2, true)).toBe(true);
    expect(canEditTunnel(R3, true)).toBe(true);
    expect(canEditTunnel(R4, true)).toBe(false);
    for (const actor of ROLES) expect(canEditTunnel(actor, false)).toBe(false);
  });

  it('删除：所有者始终可删；房主任意；管理员仅玩家/访客隧道；玩家/访客不能删他人', () => {
    for (const actor of ROLES) expect(canDeleteTunnel(actor, true, R1)).toBe(true);
    for (const owner of ROLES) expect(canDeleteTunnel(R1, false, owner)).toBe(true);
    expect(canDeleteTunnel(R2, false, R3)).toBe(true);
    expect(canDeleteTunnel(R2, false, R4)).toBe(true);
    expect(canDeleteTunnel(R2, false, R2)).toBe(false);
    expect(canDeleteTunnel(R2, false, R1)).toBe(false);
    for (const owner of ROLES) {
      expect(canDeleteTunnel(R3, false, owner)).toBe(false);
      expect(canDeleteTunnel(R4, false, owner)).toBe(false);
    }
  });

  it('锁定/解锁级别：房主锁管理员/玩家为 host 级；管理员只锁玩家为 admin 级；管理员不能解 host 级', () => {
    expect(canLockTunnel(R1, R2, false)).toBe(true);
    expect(canLockTunnel(R1, R3, false)).toBe(true);
    expect(canLockTunnel(R1, R4, false)).toBe(false);
    expect(canLockTunnel(R1, R1, false)).toBe(false);
    expect(canLockTunnel(R2, R3, false)).toBe(true);
    expect(canLockTunnel(R2, R2, false)).toBe(false);
    expect(canLockTunnel(R2, R1, false)).toBe(false);
    expect(canLockTunnel(R2, R4, false)).toBe(false);
    for (const owner of ROLES) expect(canLockTunnel(R3, owner, false)).toBe(false);
    // 自己的隧道不能锁定（以上锁函数 isOwn 参数）
    expect(canLockTunnel(R1, R2, true)).toBe(false);
    expect(canLockTunnel(R2, R3, true)).toBe(false);

    expect(canUnlockLevel(R1, 'admin')).toBe(true);
    expect(canUnlockLevel(R1, 'host')).toBe(true);
    expect(canUnlockLevel(R2, 'admin')).toBe(true);
    expect(canUnlockLevel(R2, 'host')).toBe(false);
    expect(canUnlockLevel(R3, 'admin')).toBe(false);
    expect(canUnlockLevel(R4, 'host')).toBe(false);
  });

  it('tunnelActions：管理员对玩家隧道只能锁定/解锁/删除；不能启停或编辑他人隧道', () => {
    const t = tunnel({ ownerType: 'member', ownerId: 'player9', enabled: true, online: true });
    const members = [{ memberId: 'player9', role: R3 }];
    const a = tunnelActions({ role: R2, memberId: 'admin1' }, t, members);
    expect(a.isOwn).toBe(false);
    expect(a.canEdit).toBe(false);
    expect(a.showEnabledSwitch).toBe(false);
    expect(a.canLock).toBe(true);
    expect(a.canUnlock).toBe(false);
    expect(a.canDelete).toBe(true);

    const locked = tunnel({
      ownerType: 'member',
      ownerId: 'player9',
      lock: { level: 'admin', actorId: 'admin1', actorRole: R2, lockedAt: 5 },
      online: false,
    });
    const a2 = tunnelActions({ role: R2, memberId: 'admin1' }, locked, members);
    expect(a2.canLock).toBe(false); // 已有管理员级锁：再次锁定是 no-op，不提供入口
    expect(a2.canUnlock).toBe(true);
    expect(a2.canDelete).toBe(true);
  });

  it('tunnelActions：管理员不能操作管理员/房主隧道；房主可解锁两类锁并升级 admin 锁', () => {
    const members = [
      { memberId: 'admin2', role: R2 },
      { memberId: 'player9', role: R3 },
    ];
    const adminTunnel = tunnel({ ownerType: 'member', ownerId: 'admin2' });
    const hostTunnel = tunnel({ ownerType: 'host', ownerId: '' });
    for (const other of [adminTunnel, hostTunnel]) {
      const a = tunnelActions({ role: R2, memberId: 'admin1' }, other, members);
      expect(a.canEdit).toBe(false);
      expect(a.showEnabledSwitch).toBe(false);
      expect(a.canLock).toBe(false);
      expect(a.canUnlock).toBe(false);
      expect(a.canDelete).toBe(false);
    }
    const adminLockedPlayer = tunnel({
      ownerType: 'member',
      ownerId: 'player9',
      lock: { level: 'admin', actorId: 'admin1', actorRole: R2, lockedAt: 1 },
    });
    const hostOnPlayer = tunnelActions({ role: R1, memberId: '' }, adminLockedPlayer, members);
    expect(hostOnPlayer.canLock).toBe(true);
    expect(hostOnPlayer.lockLabel).toBe('升级为房主锁定');
    expect(hostOnPlayer.canUnlock).toBe(true);
    expect(hostOnPlayer.canDelete).toBe(true);
    expect(hostOnPlayer.canEdit).toBe(false);

    const hostLockedAdmin = tunnel({
      ownerType: 'member',
      ownerId: 'admin2',
      lock: { level: 'host', actorId: '', actorRole: R1, lockedAt: 1 },
    });
    const hostOnAdmin = tunnelActions({ role: R1, memberId: '' }, hostLockedAdmin, members);
    expect(hostOnAdmin.canLock).toBe(false); // 已是房主锁：锁定为 no-op
    expect(hostOnAdmin.canUnlock).toBe(true);
    expect(hostOnAdmin.canDelete).toBe(true);

    const adminOnHostLocked = tunnelActions({ role: R2, memberId: 'admin1' }, hostLockedAdmin, members);
    expect(adminOnHostLocked.canUnlock).toBe(false);
    expect(adminOnHostLocked.canDelete).toBe(false);
  });

  it('tunnelActions：所有者受锁/配额禁用时不可启用但仍可停用与删除；访客保留仅删除', () => {
    const members = [{ memberId: 'player9', role: R3 }];
    const actor = { role: R3, memberId: 'player9' };
    const ownDisabled = tunnel({ ownerId: 'player9', enabled: false });
    const a = tunnelActions(actor, ownDisabled, members);
    expect(a.isOwn).toBe(true);
    expect(a.canEdit).toBe(true);
    expect(a.showEnabledSwitch).toBe(true);
    expect(a.canEnable).toBe(true);
    expect(a.canDisable).toBe(false);
    expect(a.canLock).toBe(false);
    expect(a.canDelete).toBe(true);

    const ownEnabledLocked = tunnel({
      ownerId: 'player9',
      enabled: true,
      lock: { level: 'admin', actorId: 'admin1', actorRole: R2, lockedAt: 1 },
      online: false,
    });
    const b = tunnelActions(actor, ownEnabledLocked, members);
    expect(b.showEnabledSwitch).toBe(true);
    expect(b.canDisable).toBe(true); // 被锁定仍可停用
    expect(b.canEnable).toBe(false);
    expect(b.canUnlock).toBe(false); // 玩家不能解锁

    const ownDisabledLocked = { ...ownEnabledLocked, enabled: false };
    const c = tunnelActions(actor, ownDisabledLocked, members);
    expect(c.canEnable).toBe(false);
    expect(c.showEnabledSwitch).toBe(true);
    expect(c.enableBlockedReason).toContain('锁定');

    const ownDisabledQuota = tunnel({ ownerId: 'player9', enabled: false, quotaDisabled: true });
    const d = tunnelActions(actor, ownDisabledQuota, members);
    expect(d.canEnable).toBe(false);
    expect(d.enableBlockedReason).toContain('配额');

    const guestActor = { role: R4, memberId: 'guest1' };
    const retained = tunnel({ ownerId: 'guest1', enabled: false, guestRetained: true, online: false });
    const e = tunnelActions(guestActor, retained, [{ memberId: 'guest1', role: R4 }]);
    expect(e.isOwn).toBe(true);
    expect(e.showEnabledSwitch).toBe(false);
    expect(e.canEdit).toBe(false);
    expect(e.canEnable).toBe(false);
    expect(e.canDelete).toBe(true);
    expect(e.canLock).toBe(false);
  });
});
