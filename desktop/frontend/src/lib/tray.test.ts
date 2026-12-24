import { describe, expect, it } from 'vitest';
import type { Network, Role, Tunnel } from '../api/types';
import { collectOwnTunnels, trayMenuModel, trayToggleState } from './tray';

let seq = 0;
function tunnel(partial: Partial<Tunnel> = {}): Tunnel {
  seq += 1;
  return {
    serviceId: `svc-${seq}`,
    name: `隧道 ${seq}`,
    protocol: 'tcp',
    localPort: 1000 + seq,
    externalPort: 1000 + seq,
    ownerType: 'member',
    ownerId: 'me',
    enabled: true,
    lock: null,
    quotaDisabled: false,
    guestRetained: false,
    online: true,
    createdAt: seq,
    updatedAt: seq,
    ...partial,
  };
}

function network(role: Role, tunnels: Tunnel[], myMemberId = role === 1 ? '' : 'me'): Network {
  return {
    id: `net-${seq}-${role}`,
    name: '测试网络',
    role,
    myMemberId,
    serverId: '',
    serverAddress: 'relay.example.com:443',
    serverName: '示例中继',
    loopbackIp: '127.77.10.1',
    enabled: true,
    status: 'online',
    statusMessage: '',
    revision: 1,
    host: { deviceName: 'HOST-PC', online: true },
    members: [],
    tunnels,
    invites: [],
    ownInvite: null,
    createdAt: 1,
    updatedAt: 1,
    latencyMs: null,
  };
}

describe('托盘菜单“开启所有隧道 / 关闭所有隧道”状态模型', () => {
  it('只统计自己创建的非访客保留隧道（跨全部网络），完全不统计他人隧道', () => {
    const ownHost = tunnel({ ownerType: 'host', ownerId: '' });
    const otherHost = tunnel({ ownerType: 'member', ownerId: 'someone-else' });
    const hostNet = network(1, [ownHost, otherHost]);
    const ownPlayer = tunnel({ ownerType: 'member', ownerId: 'me' });
    const otherPlayer = tunnel({ ownerType: 'member', ownerId: 'other-player' });
    const playerNet = network(3, [ownPlayer, otherPlayer]);
    const entries = collectOwnTunnels([hostNet, playerNet]);
    expect(entries.map((e) => e.tunnel.serviceId)).toEqual([ownHost.serviceId, ownPlayer.serviceId]);
    expect(entries.every((e) => e.toggleable)).toBe(true);
  });

  it('任一自有非保留隧道 enabled=true → 显示“关闭所有隧道”', () => {
    const hostNet = network(1, [
      tunnel({ ownerType: 'host', ownerId: '', enabled: true }),
      tunnel({ ownerType: 'host', ownerId: '', enabled: false }),
      tunnel({ ownerType: 'member', ownerId: 'other', enabled: true }),
    ]);
    const state = trayToggleState([hostNet]);
    expect(state.canToggle).toBe(true);
    expect(state.willDisable).toBe(true);
    expect(state.label).toBe('关闭所有隧道');
    expect(state.enabledCount).toBe(1);
    const menu = trayMenuModel([hostNet]);
    expect(menu).toMatchObject({
      showWindowLabel: '显示主窗口',
      toggleLabel: '关闭所有隧道',
      toggleEnabled: true,
      toggleId: 'tunnel-disable-all',
      exitLabel: '退出 Game Link',
    });
  });

  it('全部自有可启停隧道 enabled=false → 显示“开启所有隧道”，被锁定/配额禁用/访客保留的跳过不计入可启用', () => {
    const hostNet = network(1, [
      tunnel({ ownerType: 'host', ownerId: '', enabled: false }),
      tunnel({ ownerType: 'host', ownerId: '', enabled: false }),
    ]);
    // 使用玩家网络验证被锁定与配额禁用
    const playerNet = network(3, [
      tunnel({ ownerType: 'member', ownerId: 'me', enabled: false }),
      tunnel({
        ownerType: 'member',
        ownerId: 'me',
        enabled: false,
        lock: { level: 'admin', actorId: 'admin1', actorRole: 2, lockedAt: 1 },
        online: false,
      }),
      tunnel({ ownerType: 'member', ownerId: 'me', enabled: false, quotaDisabled: true, online: false }),
      tunnel({ ownerType: 'member', ownerId: 'me', enabled: false, guestRetained: true, online: false }),
    ]);
    const state = trayToggleState([hostNet, playerNet]);
    expect(state.label).toBe('开启所有隧道');
    expect(state.willDisable).toBe(false);
    expect(state.toggleableCount).toBe(5); // 房主 2 条 + 玩家 3 条；访客保留不计入可启停
    expect(state.eligibleCount).toBe(3); // 房主 2 条 + 玩家未锁未配额禁用的 1 条
    expect(state.entries.filter((e) => e.toggleable && !e.enableEligible).map((e) => e.blockedReason)).toEqual([
      '已被管理员锁定',
      '超出玩家配额（2 条）被禁用',
    ]);
    const menu = trayMenuModel([hostNet, playerNet]);
    expect(menu.toggleId).toBe('tunnel-enable-all');
    expect(menu.toggleLabel).toBe('开启所有隧道');
  });

  it('没有任何自有非保留隧道时菜单项置灰（disabled）', () => {
    const otherOnly = network(3, [tunnel({ ownerType: 'member', ownerId: 'other', enabled: true })]);
    expect(trayMenuModel([otherOnly])).toMatchObject({
      toggleLabel: '开启所有隧道',
      toggleEnabled: false,
      toggleId: 'none',
    });
    const guestNet = network(4, [
      tunnel({ ownerType: 'member', ownerId: 'me', enabled: false, guestRetained: true, online: false }),
    ]);
    // 访客只有保留隧道：不可切换，菜单置灰
    expect(trayToggleState([guestNet]).canToggle).toBe(false);
    expect(trayMenuModel([guestNet]).toggleEnabled).toBe(false);
    expect(trayMenuModel([]).toggleEnabled).toBe(false);
    // 访客角色的“非保留”自有隧道（若有）同样不可启停
    expect(trayMenuModel([network(4, [tunnel({ ownerType: 'member', ownerId: 'me', enabled: true })])]).toggleEnabled).toBe(false);
  });

  it('关闭方向：被锁定的自有隧道仍计入 enabledCount（允许停用）', () => {
    const playerNet = network(3, [
      tunnel({
        ownerType: 'member',
        ownerId: 'me',
        enabled: true,
        lock: { level: 'host', actorId: '', actorRole: 1, lockedAt: 1 },
        online: false,
      }),
      tunnel({ ownerType: 'member', ownerId: 'me', enabled: false }),
    ]);
    const state = trayToggleState([playerNet]);
    expect(state.willDisable).toBe(true);
    expect(state.enabledCount).toBe(1);
    expect(state.label).toBe('关闭所有隧道');
  });
});
