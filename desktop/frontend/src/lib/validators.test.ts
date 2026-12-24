import { describe, expect, it } from 'vitest';
import type { Tunnel } from '../api/types';
import {
  hostKeyHint,
  normalizeHostKey,
  normalizeServerAddress,
  parsePort,
  validateDisplayName,
  validateTunnelForm,
} from './validators';

const ZBASE = 'ybndrfg8ejkmcpqxot1uwisza345h769';
const VALID_HOST_KEY = `glhost_${`n${ZBASE.repeat(2)}`.slice(0, 52)}`;

function tunnel(partial: Partial<Tunnel>): Tunnel {
  return {
    serviceId: 'existing',
    name: '既有隧道',
    protocol: 'tcp',
    localPort: 25565,
    externalPort: 25565,
    ownerType: 'member',
    ownerId: 'me',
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

const baseCtx = {
  tunnels: [] as Tunnel[],
  maxTunnels: 32,
  playerQuota: 2,
  actorRole: 1,
  actorMemberId: '',
};

describe('显示名称与端口校验', () => {
  it('名称：非空、无控制字符、UTF-8 ≤ 96 字节', () => {
    expect(validateDisplayName('周末开黑', '网络名称')).toBeNull();
    expect(validateDisplayName('   ', '网络名称')).toContain('请输入');
    expect(validateDisplayName('a\u0000b', '网络名称')).toContain('控制字符');
    expect(validateDisplayName('汉'.repeat(32), '网络名称')).toBeNull();
    expect(validateDisplayName('汉'.repeat(33), '网络名称')).toContain('96 字节');
  });

  it('端口：1–65535 整数', () => {
    expect(parsePort('25565', '端口')).toEqual({ value: 25565, error: null });
    expect(parsePort('0', '端口').error).toContain('超出范围');
    expect(parsePort('65536', '端口').error).toContain('超出范围');
    expect(parsePort('12a', '端口').error).toContain('整数');
    expect(parsePort('', '端口').error).toContain('请输入');
  });
});

describe('隧道表单校验（端口冲突 / 配额 / 总上限）', () => {
  it('合法创建返回参数', () => {
    const result = validateTunnelForm({ name: ' 新隧道 ', protocol: 'udp', localPort: '27015', externalPort: '27015' }, baseCtx);
    expect(result.params).toEqual({ name: '新隧道', protocol: 'udp', localPort: 27015, externalPort: 27015 });
  });

  it('外部端口冲突：同协议同 externalPort 被占用；TCP 与 UDP 可共用', () => {
    const ctx = { ...baseCtx, tunnels: [tunnel({ protocol: 'tcp', externalPort: 25565 })] };
    const conflict = validateTunnelForm({ name: '新隧道', protocol: 'tcp', localPort: '25565', externalPort: '25565' }, ctx);
    expect(conflict.params).toBeNull();
    expect(conflict.errors.externalPort).toContain('外部端口 25565 冲突');
    expect(conflict.errors.externalPort).toContain('既有隧道');
    const udpOk = validateTunnelForm({ name: '新隧道', protocol: 'udp', localPort: '25565', externalPort: '25565' }, ctx);
    expect(udpOk.params?.protocol).toBe('udp');
  });

  it('编辑自身隧道时排除自身，不检查配额与总上限', () => {
    const mine = tunnel({ serviceId: 'mine', protocol: 'tcp', externalPort: 25565 });
    const ctx = {
      ...baseCtx,
      tunnels: [mine, tunnel({ serviceId: 'other1', externalPort: 11111 }), tunnel({ serviceId: 'other2', externalPort: 1234 })],
      actorRole: 3,
      actorMemberId: 'me',
      editingServiceId: 'mine',
    };
    const result = validateTunnelForm({ name: '改名', protocol: 'tcp', localPort: '25565', externalPort: '25565' }, ctx);
    expect(result.params).toEqual({ name: '改名', protocol: 'tcp', localPort: 25565, externalPort: 25565 });
    const conflict = validateTunnelForm({ name: '抢占', protocol: 'tcp', localPort: '1', externalPort: '1234' }, ctx);
    expect(conflict.errors.externalPort).toContain('外部端口 1234 冲突');
  });

  it('玩家配额：已有 2 条自有（含停用/锁定）时创建被拒；管理员/房主不受 2 条限制', () => {
    const owned = [
      tunnel({ serviceId: 'a', ownerId: 'me', enabled: false }),
      tunnel({ serviceId: 'b', ownerId: 'me', lock: { level: 'admin', actorId: 'x', actorRole: 2, lockedAt: 1 } }),
    ];
    const ctx = {
      ...baseCtx,
      tunnels: owned,
      actorRole: 3,
      actorMemberId: 'me',
    };
    const player = validateTunnelForm({ name: '第三条', protocol: 'tcp', localPort: '1', externalPort: '30000' }, ctx);
    expect(player.params).toBeNull();
    expect(player.errors.quota).toContain('最多创建 2 条');
    const playerOthers = validateTunnelForm(
      { name: '只有他人隧道', protocol: 'tcp', localPort: '1', externalPort: '30000' },
      { ...ctx, tunnels: [tunnel({ serviceId: 'x', ownerId: 'other' }), tunnel({ serviceId: 'y', ownerId: 'other', externalPort: 2 })] },
    );
    expect(playerOthers.params).not.toBeNull();
    // 管理员 / 房主即使已有 2 条也不受配额限制
    for (const role of [1, 2]) {
      const ok = validateTunnelForm(
        { name: '第三条', protocol: 'tcp', localPort: '1', externalPort: '30000' },
        { ...ctx, actorRole: role },
      );
      expect(ok.params).not.toBeNull();
    }
  });

  it('网络总上限 32 条', () => {
    const full = Array.from({ length: 32 }, (_, i) => tunnel({ serviceId: `s${i}`, externalPort: i + 1 }));
    const result = validateTunnelForm({ name: '第 33 条', protocol: 'tcp', localPort: '1', externalPort: '40000' }, { ...baseCtx, tunnels: full });
    expect(result.params).toBeNull();
    expect(result.errors.limit).toContain('总上限（32 条）');
  });
});

describe('服务器地址与建房密钥', () => {
  it('地址规范化为 host:port', () => {
    expect(normalizeServerAddress('relay.example.com')).toEqual({ address: 'relay.example.com:443' });
    expect(normalizeServerAddress(' 203.0.113.10:8443 ')).toEqual({ address: '203.0.113.10:8443' });
    expect(normalizeServerAddress('https://relay.example.com').error).toContain('host:port');
    expect(normalizeServerAddress('relay.example.com:70000').error).toContain('超出范围');
    expect(normalizeServerAddress('').error).toContain('请输入');
  });

  it('建房密钥：glhost_ + 52 位 z-base-32；掩码仅保留末 4 位', () => {
    const ok = normalizeHostKey(`  ${VALID_HOST_KEY.toUpperCase()}  `);
    expect(ok.key).toBe(VALID_HOST_KEY);
    expect(hostKeyHint(VALID_HOST_KEY)).toBe(`glhost_${'•'.repeat(12)}${VALID_HOST_KEY.slice(-4)}`);
    expect(normalizeHostKey('glhost_short').error).toContain('长度不正确');
    expect(normalizeHostKey(`glhost_${'0'.repeat(52)}`).error).toContain('无效字符');
    expect(normalizeHostKey(`glhost_${'y'.repeat(52)}`).error).toContain('全零');
  });
});
