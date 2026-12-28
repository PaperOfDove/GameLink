import { describe, expect, it } from 'vitest';
import type { DesktopEvent, MemberRole, Network } from '../types';
import { DEMO_INVITE_CODE, DEMO_INVITE_NETWORK, createMockBridge } from './bridge';

const HOST_NET = '周末开黑';
const ADMIN_NET = '独立游戏测试间';
const PLAYER_NET = '阿哲的泰拉瑞亚小屋';
const GUEST_NET = '小周的星露谷牧场';

function setup() {
  let clock = new Date('2026-12-24T12:00:00+08:00').getTime();
  const bridge = createMockBridge({ storage: null, latencyMs: 0, now: () => clock });
  const advance = (ms: number) => {
    clock += ms;
  };
  return { bridge, advance };
}

async function net(bridge: ReturnType<typeof createMockBridge>, name: string): Promise<Network> {
  const boot = await bridge.getBootstrap();
  const found = boot.networks.find((n) => n.name === name);
  if (!found) throw new Error(`missing network ${name}`);
  return found;
}

const expectReject = async (promise: Promise<unknown>, pattern: RegExp | string) => {
  await expect(promise).rejects.toThrow(pattern);
};

describe('TS Mock 适配器：v0.2 角色 / 邀请 / 隧道 / 托盘语义', () => {
  it('种子覆盖四级角色视角与默认偏好', async () => {
    const { bridge } = setup();
    const boot = await bridge.getBootstrap();
    expect(boot.mode).toBe('mock');
    expect(boot.about.version).toBe('0.2.7');
    expect(boot.logs.some((entry) => entry.message === 'Game Link v0.2.7 已启动（演示模式，不发起真实连接）')).toBe(true);
    // 当前桌面版本（Mock 与真实后端 appVersion 对齐）满足官方清单最低版本；清单最低兼容版本仍为 0.2.5。
    expect(boot.extensions.clientVersion).toBe('0.2.7');
    const center = await bridge.refreshExtensions();
    expect(center.extension?.minClientVersion).toBe('0.2.5');
    expect(center.extension?.minServerVersion).toBe('0.2.5');
    expect(boot.preferences).toEqual({ nickname: '小明', deviceName: 'DESKTOP-7K3Q9M2', autoConnect: true, closeBehavior: 'ask' });
    expect(boot.limits).toMatchObject({ maxTunnelsPerNetwork: 32, playerTunnelQuota: 2, maxNicknameWidth: 16, maxInviteRecordsPerNetwork: 128 });
    expect(boot.networks.map((n) => [n.name, n.role])).toEqual([
      [HOST_NET, 1],
      [ADMIN_NET, 2],
      [PLAYER_NET, 3],
      [GUEST_NET, 4],
    ]);
    expect(boot.networks.every((n) => n.myMemberId === '' || n.members.some((m) => m.memberId === n.myMemberId))).toBe(true);
    expect(boot.demo).toEqual({ inviteCode: DEMO_INVITE_CODE, networkName: DEMO_INVITE_NETWORK });
  });

  it('全局昵称：trim、宽度校验、同步所有网络身份、可清空；非法时拒绝且不改状态', async () => {
    const { bridge } = setup();
    await expectReject(bridge.updateProfile({ nickname: '汉'.repeat(9) }), /最多 16 列/);
    await expectReject(bridge.updateProfile({ nickname: 'a\u0007b' }), /控制字符/);
    let boot = await bridge.getBootstrap();
    expect(boot.preferences.nickname).toBe('小明');

    const prefs = await bridge.updateProfile({ nickname: '  阿明  ' });
    expect(prefs.nickname).toBe('阿明');
    boot = await bridge.getBootstrap();
    const hostNet = boot.networks.find((n) => n.name === HOST_NET)!;
    expect(hostNet.host.nickname).toBe('阿明'); // 房主自身（宿主资料）
    for (const name of [ADMIN_NET, PLAYER_NET, GUEST_NET]) {
      const n = boot.networks.find((item) => item.name === name)!;
      expect(n.members.find((m) => m.memberId === n.myMemberId)?.nickname).toBe('阿明'); // 成员身份
      expect(n.host.nickname).not.toBe('阿明'); // 他人宿主资料不变
    }

    const cleared = await bridge.updateProfile({ nickname: '   ' });
    expect(cleared.nickname).toBe('');
    boot = await bridge.getBootstrap();
    const hostAfter = boot.networks.find((n) => n.name === HOST_NET)!;
    expect(hostAfter.host.nickname).toBeUndefined();
    expect(hostAfter.host.deviceName).toBe('DESKTOP-7K3Q9M2');
    const playerAfter = boot.networks.find((n) => n.name === PLAYER_NET)!;
    expect(playerAfter.members.find((m) => m.memberId === playerAfter.myMemberId)?.nickname).toBeUndefined();
  });

  it('关闭偏好默认每次询问；勾选“不再询问”记住本次选择；预览关闭按偏好分支', async () => {
    const { bridge } = setup();
    const events: DesktopEvent[] = [];
    const off = bridge.subscribe((event) => events.push(event));
    const boot = await bridge.getBootstrap();
    expect(boot.preferences.closeBehavior).toBe('ask');
    bridge.previewClose?.();
    expect(events.map((e) => e.type)).toEqual(['close-requested']);

    // 不记住：偏好保持 ask
    let prefs = await bridge.resolveClose({ action: 'tray', remember: false });
    expect(prefs.closeBehavior).toBe('ask');
    // 记住本次选择 quit
    prefs = await bridge.resolveClose({ action: 'quit', remember: true });
    expect(prefs.closeBehavior).toBe('quit');
    bridge.previewClose?.();
    expect(events[events.length - 1]).toMatchObject({ type: 'toast', level: 'info' });
    expect((events[events.length - 1] as { message: string }).message).toContain('关闭客户端');

    prefs = await bridge.setCloseBehavior({ closeBehavior: 'tray' });
    expect(prefs.closeBehavior).toBe('tray');
    const before = events.length;
    bridge.previewClose?.();
    expect(events).toHaveLength(before + 1);
    expect(events[events.length - 1]).toMatchObject({ type: 'toast' });
    expect((events[events.length - 1] as { message: string }).message).toContain('最小化到托盘');

    await bridge.setCloseBehavior({ closeBehavior: 'ask' });
    const countBefore = events.length;
    bridge.previewClose?.();
    expect(events.length).toBe(countBefore + 1);
    expect(events[countBefore]?.type).toBe('close-requested');

    await expectReject(bridge.setCloseBehavior({ closeBehavior: 'invalid' as never }), /选项无效/);
    off();
    const afterOff = events.length;
    bridge.previewClose?.();
    expect(events.length).toBe(afterOff);
  });

  it('邀请码可见范围：房主全部；管理员看不到房主与其他管理员；玩家只看自己；访客仅自己的历史', async () => {
    const { bridge } = setup();
    const host = await net(bridge, HOST_NET);
    const admin = await net(bridge, ADMIN_NET);
    const player = await net(bridge, PLAYER_NET);
    const guest = await net(bridge, GUEST_NET);

    expect(host.role).toBe(1);
    expect(host.invites.map((r) => r.status).sort()).toEqual(['active', 'active', 'active', 'expired', 'invalid', 'replaced']);
    expect(host.invites.some((r) => r.inviterType === 'host' && r.status === 'active')).toBe(true);
    expect(host.ownInvite).toMatchObject({ ttlSeconds: 604800 });
    expect(host.ownInvite?.code.startsWith('GLI2-')).toBe(true);

    expect(admin.invites).toHaveLength(7);
    expect(admin.invites.every((r) => r.inviterType === 'member')).toBe(true);
    expect(admin.invites.some((r) => r.inviterId === admin.myMemberId && r.status === 'active')).toBe(true);
    // 房主记录（inv10）与其他管理员老陈的记录（inv17）不在管理员列表
    expect(admin.invites.some((r) => r.inviterId === '56'.repeat(16))).toBe(false);
    expect(admin.invites.some((r) => r.inviterId === '57'.repeat(16) && r.status === 'active')).toBe(true);
    expect(admin.invites.map((r) => r.status)).toContain('replaced');
    expect(admin.invites.map((r) => r.status)).toContain('revoked');
    expect(admin.invites.map((r) => r.status)).toContain('invalid');

    expect(player.invites).toHaveLength(2);
    expect(player.invites.every((r) => r.inviterId === player.myMemberId)).toBe(true);
    expect(player.ownInvite?.ttlSeconds).toBe(600);
    expect(guest.invites).toHaveLength(1);
    expect(guest.invites[0]).toMatchObject({ status: 'invalid', invalidReason: 'role_changed' });
    expect(guest.ownInvite).toBeNull();
    expect(guest.tunnels.some((t) => t.ownerId === guest.myMemberId && t.guestRetained)).toBe(true);
  });

  it('房主邀请：可选 1/3/7 日或长期；非法时长拒绝；更换即替换旧码；撤销清除本机明文', async () => {
    const { bridge } = setup();
    const hostBefore = await net(bridge, HOST_NET);
    const oldInviteId = hostBefore.ownInvite!.inviteId;
    await expectReject(bridge.createInvite({ networkId: hostBefore.id, ttlSeconds: 600 }), /有效期无效/);

    const updated = await bridge.createInvite({ networkId: hostBefore.id, ttlSeconds: 86400 });
    const oldRecord = updated.invites.find((r) => r.inviteId === oldInviteId)!;
    expect(oldRecord).toMatchObject({ status: 'replaced', invalidReason: 'replaced' });
    expect(updated.ownInvite).not.toBeNull();
    expect(updated.ownInvite!.inviteId).not.toBe(oldInviteId);
    expect(updated.ownInvite!.ttlSeconds).toBe(86400);
    expect(updated.ownInvite!.expiresAt).toBe(updated.ownInvite!.createdAt + 86400);
    expect(updated.invites.filter((r) => r.status === 'active' && r.inviterType === 'host')).toHaveLength(1);

    const longLived = await bridge.createInvite({ networkId: hostBefore.id, ttlSeconds: 0 });
    expect(longLived.ownInvite).toMatchObject({ ttlSeconds: 0, expiresAt: 0 });

    const revoked = await bridge.revokeInvite({ networkId: hostBefore.id, inviteId: longLived.ownInvite!.inviteId });
    expect(revoked.ownInvite).toBeNull();
    expect(revoked.invites.find((r) => r.inviteId === longLived.ownInvite!.inviteId)).toMatchObject({ status: 'revoked' });
    await expectReject(bridge.revokeInvite({ networkId: hostBefore.id, inviteId: longLived.ownInvite!.inviteId }), /不能再次撤销/);
  });

  it('玩家邀请固定 600 秒且只能刷新/更换；撤销自己的码；过期后 ownInvite 不再有效', async () => {
    const { bridge, advance } = setup();
    const player = await net(bridge, PLAYER_NET);
    await expectReject(bridge.createInvite({ networkId: player.id, ttlSeconds: 0 }), /固定为 10 分钟/);
    await expectReject(bridge.createInvite({ networkId: player.id, ttlSeconds: 86400 }), /固定为 10 分钟/);

    const oldId = player.ownInvite!.inviteId;
    const replaced = await bridge.createInvite({ networkId: player.id, ttlSeconds: 600 });
    expect(replaced.invites.find((r) => r.inviteId === oldId)?.status).toBe('replaced');
    expect(replaced.ownInvite!.ttlSeconds).toBe(600);
    expect(replaced.ownInvite!.inviteId).not.toBe(oldId);

    const revoked = await bridge.revokeInvite({ networkId: player.id, inviteId: replaced.ownInvite!.inviteId });
    expect(revoked.ownInvite).toBeNull();
    // 玩家看不到他人的邀请（即使尝试撤销他人 invite_id 也不可见）
    const host = await net(bridge, HOST_NET);
    await expectReject(bridge.revokeInvite({ networkId: player.id, inviteId: host.invites[0]!.inviteId }), /不存在/);

    // 访客无邀请能力
    const guest = await net(bridge, GUEST_NET);
    await expectReject(bridge.createInvite({ networkId: guest.id, ttlSeconds: 600 }), /访客/);
    await expectReject(bridge.revokeInvite({ networkId: guest.id, inviteId: guest.invites[0]!.inviteId }), /不能再次撤销/);

    // 新建后 10 分钟过期：ownInvite 被清除，记录派生为 expired
    const fresh = await bridge.createInvite({ networkId: player.id, ttlSeconds: 600 });
    const freshId = fresh.ownInvite!.inviteId;
    advance(601 * 1000);
    const expiredView = await net(bridge, PLAYER_NET);
    expect(expiredView.ownInvite).toBeNull();
    expect(expiredView.invites.find((r) => r.inviteId === freshId)).toMatchObject({ status: 'expired', invalidReason: 'expired' });
  });

  it('房主调整成员角色：邀请失效 + 玩家配额重算 + 访客保留；管理员只能玩家↔访客且不能授予管理员', async () => {
    const { bridge } = setup();
    const host = await net(bridge, HOST_NET);
    const xiaoyu = host.members.find((m) => m.deviceName === 'DESKTOP-XIAOYU')!;
    // 玩家 → 管理员：配额禁用清除、邀请失效
    let updated = await bridge.setMemberRole({ networkId: host.id, memberId: xiaoyu.memberId, role: 2 });
    const asAdmin = updated.members.find((m) => m.memberId === xiaoyu.memberId)!;
    expect(asAdmin.role).toBe(2);
    expect(updated.tunnels.filter((t) => t.ownerId === xiaoyu.memberId).every((t) => !t.quotaDisabled && !t.guestRetained)).toBe(true);
    expect(updated.invites.find((r) => r.inviterId === xiaoyu.memberId)?.status).toBe('invalid');
    expect(updated.invites.find((r) => r.inviterId === xiaoyu.memberId)?.invalidReason).toBe('role_changed');
    // 管理员 → 玩家：按最新优先重排，第 3 条（最早创建的 Minecraft 小号服）配额禁用
    updated = await bridge.setMemberRole({ networkId: host.id, memberId: xiaoyu.memberId, role: 3 });
    const mine = updated.tunnels.filter((t) => t.ownerId === xiaoyu.memberId);
    expect(mine.find((t) => t.name === 'Minecraft 小号服')).toMatchObject({ quotaDisabled: true, enabled: true, online: false });
    expect(mine.find((t) => t.name === '星露谷 · 合作农场')).toMatchObject({ quotaDisabled: false, online: true });
    expect(mine.find((t) => t.name === '胡闹厨房 2')).toMatchObject({ quotaDisabled: false, enabled: false, online: false });
    // 玩家 → 访客：全部访客保留、强制停用、仅可删除
    updated = await bridge.setMemberRole({ networkId: host.id, memberId: xiaoyu.memberId, role: 4 });
    const retained = updated.tunnels.filter((t) => t.ownerId === xiaoyu.memberId);
    expect(retained).toHaveLength(3);
    expect(retained.every((t) => t.guestRetained && !t.enabled && !t.quotaDisabled && !t.online)).toBe(true);
    // 访客 → 玩家：不自动恢复启用（enabled 保持 false），配额按 1 条计算
    updated = await bridge.setMemberRole({ networkId: host.id, memberId: xiaoyu.memberId, role: 3 });
    const restored = updated.tunnels.filter((t) => t.ownerId === xiaoyu.memberId);
    expect(restored.every((t) => !t.guestRetained && !t.enabled && !t.online)).toBe(true);
    expect(restored.find((t) => t.name === 'Minecraft 小号服')?.quotaDisabled).toBe(true);
    expect(restored.find((t) => t.name === '星露谷 · 合作农场')?.quotaDisabled).toBe(false);
    // 将合法新角色限制为 2/3/4
    await expectReject(bridge.setMemberRole({ networkId: host.id, memberId: xiaoyu.memberId, role: 1 as MemberRole }), /目标角色无效/);

    // 管理员视角：可改玩家↔访客，但不能管理管理员/房主、不能授予管理员
    const adminNet = await net(bridge, ADMIN_NET);
    const otherAdmin = adminNet.members.find((m) => m.deviceName === 'CHEN-PC')!;
    const mei = adminNet.members.find((m) => m.deviceName === 'MEI-LAPTOP')!;
    const jie = adminNet.members.find((m) => m.deviceName === 'Windows-PC-9C1D')!;
    await expectReject(bridge.setMemberRole({ networkId: adminNet.id, memberId: otherAdmin.memberId, role: 3 }), /管理员只能/);
    await expectReject(bridge.setMemberRole({ networkId: adminNet.id, memberId: mei.memberId, role: 2 }), /管理员只能/);
    const demoted = await bridge.setMemberRole({ networkId: adminNet.id, memberId: mei.memberId, role: 4 });
    expect(demoted.members.find((m) => m.memberId === mei.memberId)?.role).toBe(4);
    expect(demoted.tunnels.filter((t) => t.ownerId === mei.memberId).every((t) => t.guestRetained && !t.enabled)).toBe(true);
    expect(demoted.invites.find((r) => r.inviterId === mei.memberId && r.status === 'active')).toBeUndefined();
    const promoted = await bridge.setMemberRole({ networkId: adminNet.id, memberId: jie.memberId, role: 4 });
    expect(promoted.members.find((m) => m.memberId === jie.memberId)?.role).toBe(4);
    await expectReject(bridge.kickMember({ networkId: adminNet.id, memberId: otherAdmin.memberId }), /没有权限移出/);

    // 玩家/访客不能管理
    const playerNet = await net(bridge, PLAYER_NET);
    const someone = playerNet.members.find((m) => m.memberId !== playerNet.myMemberId)!;
    await expectReject(bridge.setMemberRole({ networkId: playerNet.id, memberId: someone.memberId, role: 3 }), /没有权限/);
    await expectReject(bridge.kickMember({ networkId: playerNet.id, memberId: someone.memberId }), /没有权限/);
    const guestNet = await net(bridge, GUEST_NET);
    const guests = guestNet.members.find((m) => m.memberId !== guestNet.myMemberId)!;
    await expectReject(bridge.kickMember({ networkId: guestNet.id, memberId: guests.memberId }), /没有权限/);
  });

  it('踢出成员：删除其全部隧道、作废其邀请（inviter_removed）、从列表移除；被踢者的历史仅房主可见', async () => {
    const { bridge } = setup();
    const host = await net(bridge, HOST_NET);
    const azhe = host.members.find((m) => m.deviceName === 'AZHE-PC')!;
    const updated = await bridge.kickMember({ networkId: host.id, memberId: azhe.memberId });
    expect(updated.members.some((m) => m.memberId === azhe.memberId)).toBe(false);
    expect(updated.tunnels.some((t) => t.ownerId === azhe.memberId)).toBe(false);
    // 其当前 active 的邀请（inv06）→ invalid/inviter_removed；早已 replaced 的 inv02 保持终态不变
    expect(updated.invites.find((r) => r.inviteId === '1000000000000006')).toMatchObject({
      status: 'invalid',
      invalidReason: 'inviter_removed',
    });
    expect(updated.invites.find((r) => r.inviteId === '1000000000000002')?.status).toBe('replaced');
    expect(updated.invites.filter((r) => r.inviterId === azhe.memberId && r.status === 'active')).toHaveLength(0);

    // 管理员仍可踢出玩家：阿杰的隧道被删除、其历史邀请失效
    const adminNet = await net(bridge, ADMIN_NET);
    const jie = adminNet.members.find((m) => m.deviceName === 'Windows-PC-9C1D')!;
    const afterKick = await bridge.kickMember({ networkId: adminNet.id, memberId: jie.memberId });
    expect(afterKick.tunnels.some((t) => t.ownerId === jie.memberId)).toBe(false);
    // 被踢出成员的历史记录仅房主可见：管理员视角下这些记录（含被作废的 active 记录）全部消失
    expect(afterKick.invites.filter((r) => r.inviterId === jie.memberId)).toHaveLength(0);
  });

  it('隧道：参数冲突/配额/锁定/访客保留按服务端规则强制执行', async () => {
    const { bridge } = setup();
    const host = await net(bridge, HOST_NET);
    // 端口冲突
    await expectReject(
      bridge.createTunnel({ networkId: host.id, name: '冲突', protocol: 'tcp', localPort: 40000, externalPort: 25565 }),
      /外部端口 25565 冲突/,
    );
    // 房主可创建超过 2 条（无玩家配额）
    const created = await bridge.createTunnel({ networkId: host.id, name: '新房主服', protocol: 'tcp', localPort: 40000, externalPort: 40000 });
    const added = created.tunnels.find((t) => t.name === '新房主服')!;
    expect(added).toMatchObject({ ownerType: 'host', ownerId: '', enabled: true, online: true, lock: null });
    // 不能编辑/启停他人隧道
    const azheTunnel = created.tunnels.find((t) => t.name === '泰拉瑞亚 · 开黑')!;
    await expectReject(
      bridge.updateTunnel({ networkId: host.id, serviceId: azheTunnel.serviceId, name: '被篡改', protocol: 'tcp', localPort: 1, externalPort: 1 }),
      /只能修改自己创建的隧道参数/,
    );
    await expectReject(bridge.setTunnelEnabled({ networkId: host.id, serviceId: azheTunnel.serviceId, enabled: false }), /只能启用或停用自己创建的隧道/);
    // 不能锁定访客保留隧道（应删除）
    const retained = host.tunnels.find((t) => t.guestRetained)!;
    await expectReject(bridge.lockTunnel({ networkId: host.id, serviceId: retained.serviceId }), /没有权限锁定/);
    // 房主把已有 admin 锁升级为 host 锁：老王 英灵神殿
    const hostLocked = await bridge.lockTunnel({ networkId: host.id, serviceId: '0400000000000001' });
    expect(hostLocked.tunnels.find((t) => t.serviceId === '0400000000000001')?.lock).toMatchObject({ level: 'host', actorRole: 1 });
    // 房主给玩家 小雨 的隧道施加 host 级锁 → 立即离线；玩家的启用被拒但停用/删除允许
    const locked = await bridge.lockTunnel({ networkId: host.id, serviceId: '0300000000000001' });
    const lockedTunnel = locked.tunnels.find((t) => t.serviceId === '0300000000000001')!;
    expect(lockedTunnel.lock).toMatchObject({ level: 'host', actorId: '', actorRole: 1 });
    expect(lockedTunnel).toMatchObject({ online: false, enabled: true });
    const unlocked = await bridge.unlockTunnel({ networkId: host.id, serviceId: '0300000000000001' });
    expect(unlocked.tunnels.find((t) => t.serviceId === '0300000000000001')).toMatchObject({ lock: null, online: true });

    // 管理员视角
    const adminNet = await net(bridge, ADMIN_NET);
    const hostTunnel = adminNet.tunnels.find((t) => t.ownerType === 'host')!;
    const otherAdminTunnel = adminNet.tunnels.find((t) => t.name === '老陈的模组服')!;
    const meiTunnel = adminNet.tunnels.find((t) => t.name === '双人成行')!;
    const guestTunnel = adminNet.tunnels.find((t) => t.name === '访客旧隧道')!;
    await expectReject(bridge.deleteTunnel({ networkId: adminNet.id, serviceId: hostTunnel.serviceId }), /没有权限删除/);
    await expectReject(bridge.deleteTunnel({ networkId: adminNet.id, serviceId: otherAdminTunnel.serviceId }), /没有权限删除/);
    await expectReject(bridge.lockTunnel({ networkId: adminNet.id, serviceId: otherAdminTunnel.serviceId }), /没有权限锁定/);
    const adminLocked = await bridge.lockTunnel({ networkId: adminNet.id, serviceId: meiTunnel.serviceId });
    expect(adminLocked.tunnels.find((t) => t.serviceId === meiTunnel.serviceId)?.lock).toMatchObject({
      level: 'admin',
      actorId: adminNet.myMemberId,
      actorRole: 2,
    });
    // 管理员可解除 admin 级锁（不要求是施加者）：解锁自己刚施加的管理员锁后隧道恢复在线
    const unlockedAdmin = await bridge.unlockTunnel({ networkId: adminNet.id, serviceId: meiTunnel.serviceId });
    expect(unlockedAdmin.tunnels.find((t) => t.serviceId === meiTunnel.serviceId)).toMatchObject({ lock: null, online: true });
    // 删除访客保留隧道（房主/管理员可删玩家/访客的任意状态隧道）
    const deletedGuest = await bridge.deleteTunnel({ networkId: adminNet.id, serviceId: guestTunnel.serviceId });
    expect(deletedGuest.tunnels.some((t) => t.serviceId === guestTunnel.serviceId)).toBe(false);

    // 玩家视角：配额已满不能创建；被锁/配额禁用不能启用；自己的可停用/启用/删除
    const playerNet = await net(bridge, PLAYER_NET);
    await expectReject(
      bridge.createTunnel({ networkId: playerNet.id, name: '第三条', protocol: 'tcp', localPort: 1, externalPort: 40001 }),
      /最多创建 2 条/,
    );
    await expectReject(bridge.setTunnelEnabled({ networkId: playerNet.id, serviceId: '3300000000000001', enabled: true }), /只能启用或停用自己创建的隧道/);
    await expectReject(bridge.lockTunnel({ networkId: playerNet.id, serviceId: '3300000000000001' }), /只有房主或管理员/);
    await expectReject(bridge.deleteTunnel({ networkId: playerNet.id, serviceId: '3100000000000001' }), /没有权限删除/);
    const enabled = await bridge.setTunnelEnabled({ networkId: playerNet.id, serviceId: '3400000000000002', enabled: true });
    expect(enabled.tunnels.find((t) => t.serviceId === '3400000000000002')).toMatchObject({ enabled: true, online: true });
    // 删除自己的一条后配额释放，可创建新隧道
    const afterDelete = await bridge.deleteTunnel({ networkId: playerNet.id, serviceId: '3400000000000002' });
    expect(afterDelete.tunnels.filter((t) => t.ownerId === playerNet.myMemberId)).toHaveLength(1);
    const newPlayerTunnel = await bridge.createTunnel({ networkId: playerNet.id, name: '新玩家服', protocol: 'udp', localPort: 40002, externalPort: 40002 });
    expect(newPlayerTunnel.tunnels.find((t) => t.name === '新玩家服')).toMatchObject({ ownerId: playerNet.myMemberId, enabled: true, online: true });

    // 访客视角：不能创建/启停/改参数，保留隧道仅可删除
    const guestNet = await net(bridge, GUEST_NET);
    await expectReject(
      bridge.createTunnel({ networkId: guestNet.id, name: '越权', protocol: 'tcp', localPort: 1, externalPort: 40003 }),
      /访客不能创建隧道/,
    );
    await expectReject(bridge.setTunnelEnabled({ networkId: guestNet.id, serviceId: '4300000000000001', enabled: true }), /访客保留/);
    await expectReject(
      bridge.updateTunnel({ networkId: guestNet.id, serviceId: '4300000000000001', name: '改名', protocol: 'tcp', localPort: 25565, externalPort: 25565 }),
      /访客保留/,
    );
    const guestDeleted = await bridge.deleteTunnel({ networkId: guestNet.id, serviceId: '4300000000000001' });
    expect(guestDeleted.tunnels.some((t) => t.serviceId === '4300000000000001')).toBe(false);
    // 他人隧道：访客无操作
    await expectReject(bridge.deleteTunnel({ networkId: guestNet.id, serviceId: '4100000000000001' }), /没有权限删除/);
  });

  it('托盘批量开关：任一自有非保留隧道启用→全部停用；否则只启用有资格的（跨网络、跳过访客保留）', async () => {
    const { bridge } = setup();
    const first = await bridge.toggleAllTunnels();
    // 初始启用的自有非保留：房主 3 条中 2 条 + 管理员网络 1 条 + 玩家网络 1 条 = 4
    expect(first).toMatchObject({ action: 'disabled', changed: 4, skipped: 2, failed: 0 });
    expect(first.message).toContain('已关闭所有隧道');

    let boot = await bridge.getBootstrap();
    const ownOf = (n: Network) => n.tunnels.filter((t) => (n.role === 1 ? t.ownerType === 'host' : t.ownerId === n.myMemberId));
    const host = boot.networks.find((n) => n.name === HOST_NET)!;
    const admin = boot.networks.find((n) => n.name === ADMIN_NET)!;
    const player = boot.networks.find((n) => n.name === PLAYER_NET)!;
    const guest = boot.networks.find((n) => n.name === GUEST_NET)!;
    expect(ownOf(host).every((t) => !t.enabled && !t.online)).toBe(true);
    expect(ownOf(admin).every((t) => !t.enabled && !t.online)).toBe(true);
    expect(ownOf(player).every((t) => !t.enabled && !t.online)).toBe(true);
    // 访客保留隧道不参与切换：保持 guestRetained 且禁用
    expect(ownOf(guest)[0]).toMatchObject({ guestRetained: true, enabled: false, online: false });
    // 他人隧道不受影响
    expect(host.tunnels.find((t) => t.name === '泰拉瑞亚 · 开黑')?.enabled).toBe(true);

    const second = await bridge.toggleAllTunnels();
    // 有资格：房主 3 条 + 管理员 1 条 + 玩家 2 条 = 6；访客保留不计
    expect(second).toMatchObject({ action: 'enabled', changed: 6, skipped: 0, failed: 0 });
    expect(second.message).toContain('已开启所有隧道');
    boot = await bridge.getBootstrap();
    const hostAfter = boot.networks.find((n) => n.name === HOST_NET)!;
    expect(hostAfter.tunnels.filter((t) => t.ownerType === 'host').every((t) => t.enabled && t.online)).toBe(true);

    const third = await bridge.toggleAllTunnels();
    expect(third).toMatchObject({ action: 'disabled', changed: 6, skipped: 0, failed: 0 });
  });

  it('网络生命周期：创建（校验服务器指纹与时长）、断开保留、删除仅房主、导入 GLI2 为访客、拒绝 GLI1', async () => {
    const { bridge } = setup();
    const boot = await bridge.getBootstrap();
    const server = boot.servers[0]!;
    await expectReject(bridge.createNetwork({ name: '新网络', serverId: server.id, inviteTtlSeconds: 600 }), /有效期无效/);
    await expectReject(bridge.createNetwork({ name: '  ', serverId: server.id, inviteTtlSeconds: 0 }), /请输入网络名称/);
    const created = await bridge.createNetwork({ name: '新建联机室', serverId: server.id, inviteTtlSeconds: 259200 });
    expect(created).toMatchObject({ name: '新建联机室', role: 1, status: 'online', revision: 1 });
    expect(created.host).toMatchObject({ nickname: '小明', deviceName: 'DESKTOP-7K3Q9M2', online: true });
    expect(created.ownInvite).toMatchObject({ ttlSeconds: 259200 });
    expect(created.invites).toHaveLength(1);

    // 断开房主连接：网络持久保留、房主离线、成员仍在线、成员隧道保持在线
    const host = await net(bridge, HOST_NET);
    const offline = await bridge.setNetworkEnabled({ networkId: host.id, enabled: false });
    expect(offline).toMatchObject({ status: 'offline', enabled: false });
    expect(offline.host.online).toBe(false);
    expect(offline.members.find((m) => m.deviceName === 'AZHE-PC')?.online).toBe(true);
    expect(offline.tunnels.find((t) => t.name === '泰拉瑞亚 · 开黑')?.online).toBe(true);
    expect(offline.tunnels.find((t) => t.name === 'Minecraft 生存服')?.online).toBe(false);
    const online = await bridge.setNetworkEnabled({ networkId: host.id, enabled: true });
    expect(online.status).toBe('online');
    expect(online.host.online).toBe(true);
    expect(online.tunnels.find((t) => t.name === 'Minecraft 生存服')?.online).toBe(true);

    // 成员视角：断开后自己的隧道离线，他人隧道保持原状态
    const player = await net(bridge, PLAYER_NET);
    const playerOffline = await bridge.setNetworkEnabled({ networkId: player.id, enabled: false });
    expect(playerOffline.status).toBe('offline');
    expect(playerOffline.tunnels.find((t) => t.serviceId === '3400000000000001')?.online).toBe(false);
    expect(playerOffline.tunnels.find((t) => t.serviceId === '3100000000000001')?.online).toBe(true);
    await expectReject(
      bridge.createTunnel({ networkId: player.id, name: '离线创建', protocol: 'tcp', localPort: 1, externalPort: 40009 }),
      /当前离线/,
    );

    // 只有房主可以删除网络
    await expectReject(bridge.deleteNetwork({ networkId: player.id }), /只有房主/);
    await bridge.deleteNetwork({ networkId: created.id });
    expect((await bridge.getBootstrap()).networks.some((n) => n.id === created.id)).toBe(false);

    // 导入邀请码：GLI1 旧码明确拒绝；GLI2 演示码加入为访客
    await expectReject(bridge.importInvite({ code: 'GLI1-abcdefghijklmnop' }), /GLI1.*不兼容/);
    await expectReject(bridge.importInvite({ code: 'not-an-invite' }), /格式不正确/);
    const joined = await bridge.importInvite({ code: DEMO_INVITE_CODE });
    expect(joined).toMatchObject({ name: DEMO_INVITE_NETWORK, role: 4, status: 'online' });
    expect(joined.members.find((m) => m.memberId === joined.myMemberId)?.role).toBe(4);
    expect(joined.ownInvite).toBeNull();
    const afterJoin = await bridge.getBootstrap();
    expect(afterJoin.demo).toBeNull();
    await expectReject(bridge.importInvite({ code: DEMO_INVITE_CODE }), /已经加入过/);
  });
});
