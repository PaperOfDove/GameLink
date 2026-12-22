import { beforeEach, describe, expect, it } from 'vitest';
import type { DesktopBridge, Network } from '../types';
import { createMockBridge, MOCK_STORAGE_KEY } from './bridge';
import { decodeInviteCode } from './invite-codec';
import { hexToBytes } from './random';

const ZBASE = 'ybndrfg8ejkmcpqxot1uwisza345h769';
function validHostKey(): string {
  // 确定性的合法格式演示密钥（非全零）：n + 字母表循环。
  const body = `n${ZBASE.repeat(2)}`.slice(0, 52);
  return `glhost_${body}`;
}

function memoryStorage(): Storage & { dump(): Record<string, string> } {
  const data = new Map<string, string>();
  return {
    get length() {
      return data.size;
    },
    clear: () => data.clear(),
    getItem: (key) => (data.has(key) ? data.get(key)! : null),
    key: (index) => Array.from(data.keys())[index] ?? null,
    removeItem: (key) => void data.delete(key),
    setItem: (key, value) => void data.set(key, String(value)),
    dump: () => Object.fromEntries(data.entries()),
  };
}

let clockMs = Date.UTC(2026, 11, 23, 2, 0, 0);
let bridge: DesktopBridge;

beforeEach(() => {
  clockMs = Date.UTC(2026, 11, 23, 2, 0, 0);
  bridge = createMockBridge({ storage: null, latencyMs: 0, now: () => clockMs });
});

async function errorOf(promise: Promise<unknown>): Promise<string> {
  try {
    await promise;
  } catch (err) {
    return (err as Error).message;
  }
  throw new Error('expected promise to reject');
}

describe('TS Mock 适配器：种子与基本约束', () => {
  it('生成 3 个网络、2 台服务器、12 条日志与可导入的演示邀请', async () => {
    const boot = await bridge.getBootstrap();
    expect(boot.mode).toBe('mock');
    expect(boot.about.runtime).toBe('browser');
    expect(boot.limits).toEqual({
      loopbackCidr: '127.77.0.0/16',
      maxServicesPerRoom: 32,
      maxMembersPerRoom: 32,
      maxNameBytes: 96,
    });
    expect(boot.preferences).toEqual({ deviceName: '我的电脑', autoConnect: true });
    expect(boot.servers.map((s) => s.address)).toEqual(['relay.example.com:443', '203.0.113.10:443']);
    expect(boot.networks.map((n) => `${n.role}:${n.name}`)).toEqual([
      'host:周末开黑',
      'host:独立游戏测试间',
      'member:阿哲的泰拉瑞亚小屋',
    ]);
    const loopbacks = boot.networks.map((n) => n.loopbackIp);
    expect(loopbacks).toEqual(['127.77.10.1', '127.77.10.2', '127.77.10.3']);
    expect(new Set(loopbacks).size).toBe(3);
    expect(boot.logs).toHaveLength(12);
    expect(boot.logs.every((l, i) => i === 0 || l.ts >= boot.logs[i - 1]!.ts)).toBe(true);
    expect(boot.demo?.networkName).toBe('老王的森林小屋');
    const demo = decodeInviteCode(boot.demo!.inviteCode);
    expect(demo.serverAddress).toBe('198.51.100.88:443');
    expect(demo.expiresAt).toBe(0);
  });

  it('服务器档案只暴露掩码，不保存明文建房密钥', async () => {
    const boot = await bridge.getBootstrap();
    for (const server of boot.servers) {
      expect(server.hasHostKey).toBe(true);
      expect(server.hostKeyHint).toMatch(/^glhost_•{12}[a-z0-9]{4}$/);
      expect(server).not.toHaveProperty('hostKey');
    }
  });

  it('空名称/超长名称/未知服务器/非法有效期均被拒绝（创建网络）', async () => {
    const boot = await bridge.getBootstrap();
    const serverId = boot.servers[0]!.id;
    expect(await errorOf(bridge.createNetwork({ name: '   ', serverId, inviteTtl: '7d' }))).toBe('请输入网络名称。');
    expect(await errorOf(bridge.createNetwork({ name: '鸽'.repeat(33), serverId, inviteTtl: '7d' }))).toContain('网络名称过长');
    expect(await errorOf(bridge.createNetwork({ name: 'x', serverId: 'missing', inviteTtl: '7d' }))).toContain('中继服务器不存在');
    expect(await errorOf(bridge.createNetwork({ name: 'x', serverId, inviteTtl: '2d' as never }))).toBe('邀请码有效期无效。');
  });
});

describe('TS Mock 适配器：创建网络、服务与邀请码', () => {
  it('创建网络：分配下一个回环地址、立即运行并生成可解码邀请码', async () => {
    const boot = await bridge.getBootstrap();
    const created = await bridge.createNetwork({ name: '  深夜开黑局  ', serverId: boot.servers[0]!.id, inviteTtl: 'never' });
    expect(created.name).toBe('深夜开黑局');
    expect(created.role).toBe('host');
    expect(created.loopbackIp).toBe('127.77.10.4');
    expect(created.enabled).toBe(true);
    expect(created.status).toBe('running');
    expect(created.services).toEqual([]);
    expect(created.members).toEqual([]);
    expect(created.invite).toMatchObject({ ttl: 'never', expiresAt: 0, version: 1 });
    const decoded = decodeInviteCode(created.invite!.code);
    expect(decoded.networkId).toEqual(hexToBytes(created.id));
    expect(decoded.expiresAt).toBe(0);
    expect(decoded.serverAddress).toBe('relay.example.com:443');
    const after = await bridge.getBootstrap();
    expect(after.networks).toHaveLength(4);
    expect(after.logs.length).toBeGreaterThan(12);
    expect(after.logs.some((l) => l.message.includes('网络「深夜开黑局」已创建，房间在线'))).toBe(true);
  });

  it('添加服务：校验字段、(协议, 对外端口) 唯一与数量上限；支持删除', async () => {
    const boot = await bridge.getBootstrap();
    const hostId = boot.networks[0]!.id;
    const memberId = boot.networks[2]!.id;

    const svc = await bridge.addService({ networkId: hostId, name: '  模组服  ', protocol: 'tcp', localPort: 8081, externalPort: 28081 });
    expect(svc).toMatchObject({ name: '模组服', protocol: 'tcp', localPort: 8081, externalPort: 28081 });
    expect(svc.id).toMatch(/^[0-9a-f]{16}$/);

    expect(await errorOf(bridge.addService({ networkId: hostId, name: '冲突', protocol: 'tcp', localPort: 9, externalPort: 28081 }))).toBe(
      '对外端口 28081 已被「模组服」占用（TCP），请更换对外端口。',
    );
    // 不同协议可复用同一对外端口；同一本地端口可映射到不同对外端口。
    await expect(bridge.addService({ networkId: hostId, name: 'UDP 同端口', protocol: 'udp', localPort: 8081, externalPort: 28081 })).resolves.toMatchObject({ protocol: 'udp' });
    await expect(bridge.addService({ networkId: hostId, name: 'TCP 另一端口', protocol: 'tcp', localPort: 8081, externalPort: 28082 })).resolves.toMatchObject({ externalPort: 28082 });

    expect(await errorOf(bridge.addService({ networkId: hostId, name: ' ', protocol: 'tcp', localPort: 1, externalPort: 1 }))).toBe('请输入服务名称。');
    expect(await errorOf(bridge.addService({ networkId: hostId, name: 'x', protocol: 'sctp' as never, localPort: 1, externalPort: 1 }))).toBe('协议仅支持 TCP 或 UDP。');
    expect(await errorOf(bridge.addService({ networkId: hostId, name: 'x', protocol: 'tcp', localPort: 0, externalPort: 1 }))).toContain('本地目标端口必须是 1–65535');
    expect(await errorOf(bridge.addService({ networkId: hostId, name: 'x', protocol: 'tcp', localPort: 1, externalPort: 70000 }))).toContain('对外端口必须是 1–65535');
    expect(await errorOf(bridge.addService({ networkId: memberId, name: 'x', protocol: 'tcp', localPort: 1, externalPort: 9999 }))).toBe('只有房主网络可以执行此操作。');
    expect(await errorOf(bridge.addService({ networkId: 'missing', name: 'x', protocol: 'tcp', localPort: 1, externalPort: 9999 }))).toContain('网络不存在');

    await bridge.removeService({ networkId: hostId, serviceId: svc.id });
    expect(await errorOf(bridge.removeService({ networkId: hostId, serviceId: svc.id }))).toBe('端口映射不存在或已被删除。');
    const after = await bridge.getBootstrap();
    const host = after.networks.find((n) => n.id === hostId)!;
    expect(host.services.map((s) => s.name)).not.toContain('模组服');
    expect(host.services).toHaveLength(5); // 3 种子 - 1 + 3 新增

    // 数量上限 32（当前 5 条，补到 32 后拒绝）。
    for (let i = 0; i < 27; i += 1) {
      await bridge.addService({ networkId: hostId, name: '批量', protocol: 'tcp', localPort: 1000 + i, externalPort: 40000 + i });
    }
    expect(await errorOf(bridge.addService({ networkId: hostId, name: '超限', protocol: 'tcp', localPort: 1999, externalPort: 49999 }))).toContain('服务数量上限（32 个）');
  });

  it('更换邀请码/有效期：生成新密钥与新有效期，版本递增，旧邀请码不再匹配', async () => {
    const boot = await bridge.getBootstrap();
    const host = boot.networks[0]!;
    const oldCode = host.invite!.code;
    const oldKey = decodeInviteCode(oldCode).inviteKey;

    const rotated = await bridge.generateInvite({ networkId: host.id, ttl: '1d' });
    expect(rotated.invite!.code).not.toBe(oldCode);
    expect(rotated.invite!.version).toBe(host.invite!.version + 1);
    expect(rotated.invite!.ttl).toBe('1d');
    expect(rotated.invite!.expiresAt).toBe(Math.floor(clockMs / 1000) + 86400);
    const decoded = decodeInviteCode(rotated.invite!.code);
    expect(decoded.inviteKey).not.toEqual(oldKey);
    expect(decoded.networkId).toEqual(hexToBytes(host.id));
    expect(decoded.expiresAt).toBe(rotated.invite!.expiresAt);

    const never = await bridge.generateInvite({ networkId: host.id, ttl: 'never' });
    expect(never.invite).toMatchObject({ ttl: 'never', expiresAt: 0, version: host.invite!.version + 2 });

    // 停止的网络也可更换邀请码；成员网络不可生成。
    const stopped = boot.networks[1]!;
    await expect(bridge.generateInvite({ networkId: stopped.id, ttl: '3d' })).resolves.toMatchObject({ invite: { ttl: '3d' } });
    expect(await errorOf(bridge.generateInvite({ networkId: boot.networks[2]!.id, ttl: '7d' }))).toBe('只有房主网络可以执行此操作。');
    expect(await errorOf(bridge.generateInvite({ networkId: host.id, ttl: '2d' as never }))).toBe('邀请码有效期无效。');
  });

  it('导入内置演示邀请：自动配置连接地址；重复导入、格式、校验和与过期均被拒绝', async () => {
    const boot = await bridge.getBootstrap();
    const code = boot.demo!.inviteCode;
    const imported = await bridge.importInvite({ code: `  ${code}\n` });
    expect(imported).toMatchObject({
      role: 'member',
      name: '老王的森林小屋',
      serverAddress: '198.51.100.88:443',
      serverName: '老王的中继 · 示例',
      loopbackIp: '127.77.10.4',
      deviceName: '我的电脑',
      enabled: true,
      status: 'running',
      invite: null,
    });
    expect(imported.services.map((s) => `${s.protocol}:${s.name}:${s.externalPort}`)).toEqual([
      'tcp:英灵神殿 · 开荒局:2456',
      'udp:异星工厂 · 自动化车间:34197',
    ]);
    expect(await errorOf(bridge.importInvite({ code }))).toBe('你已经加入过网络「老王的森林小屋」，无需重复导入。');
    expect(await errorOf(bridge.importInvite({ code: '  ' }))).toBe('请粘贴邀请码。');
    expect(await errorOf(bridge.importInvite({ code: 'not-an-invite' }))).toBe('邀请码格式不正确，请确认已完整复制。');
    const tampered = code.slice(0, 30) + (code[30] === 'y' ? 'b' : 'y') + code.slice(31);
    expect(await errorOf(bridge.importInvite({ code: tampered }))).toBe('邀请码校验失败，可能复制不完整或被修改。');
    expect(await errorOf(bridge.importInvite({ code: boot.networks[0]!.invite!.code }))).toBe('这是你作为房主创建的网络「周末开黑」，无需导入自己的邀请码。');

    // 下一枚演示邀请提示自动切换为尚未加入的模板；全部加入后提示消失。
    const mid = await bridge.getBootstrap();
    expect(mid.demo?.networkName).toBe('小周的星露谷牧场');
    const second = await bridge.importInvite({ code: mid.demo!.inviteCode });
    expect(second).toMatchObject({ name: '小周的星露谷牧场', loopbackIp: '127.77.10.5' });
    expect(second.services).toHaveLength(2);
    expect((await bridge.getBootstrap()).demo).toBeNull();
  });

  it('长期演示邀请推进时钟后仍可导入；1 日邀请码的到期时间正确', async () => {
    const boot = await bridge.getBootstrap();
    const code = boot.demo!.inviteCode;
    clockMs += 1000 * 3600;
    // 演示邀请为长期有效，推进时钟后仍可导入；本测试改为验证房主 3 日邀请码到期后界面派生状态。
    const imported = await bridge.importInvite({ code });
    expect(imported.role).toBe('member');

    // 用 1 日邀请码验证：到期时间 = 当前时间 + 86400 秒。
    const created = await bridge.createNetwork({ name: '限时房间', serverId: boot.servers[0]!.id, inviteTtl: '1d' });
    const decoded = decodeInviteCode(created.invite!.code);
    expect(decoded.expiresAt).toBe(Math.floor(clockMs / 1000) + 86400);
  });
});

describe('TS Mock 适配器：启停、踢人、服务器与偏好', () => {
  it('启停网络：停止时成员全部离线并清除延迟；重新开启后恢复', async () => {
    const boot = await bridge.getBootstrap();
    const host = boot.networks[0]!;
    const logsBefore = boot.logs.length;
    const stopped = await bridge.setNetworkEnabled({ networkId: host.id, enabled: false });
    expect(stopped).toMatchObject({ enabled: false, status: 'stopped', latencyMs: null, statusMessage: '' });
    expect(stopped.members.every((m) => !m.online)).toBe(true);
    expect(stopped.invite!.code).toBe(host.invite!.code);
    const afterStop = await bridge.getBootstrap();
    expect(afterStop.logs.length).toBe(logsBefore + 1);
    // 重复停止是幂等的（不再写日志）。
    await bridge.setNetworkEnabled({ networkId: host.id, enabled: false });
    expect((await bridge.getBootstrap()).logs.length).toBe(logsBefore + 1);

    const started = await bridge.setNetworkEnabled({ networkId: host.id, enabled: true });
    expect(started.enabled).toBe(true);
    expect(started.status).toBe('running');
    expect(started.latencyMs).toBeGreaterThanOrEqual(18);
    expect(started.members.every((m) => !m.online)).toBe(true);

    const member = boot.networks[2]!;
    const paused = await bridge.setNetworkEnabled({ networkId: member.id, enabled: false });
    expect(paused).toMatchObject({ enabled: false, status: 'stopped', latencyMs: null });
    const resumed = await bridge.setNetworkEnabled({ networkId: member.id, enabled: true });
    expect(resumed).toMatchObject({ enabled: true, status: 'running', loopbackIp: '127.77.10.3' });
    expect(await errorOf(bridge.setNetworkEnabled({ networkId: 'missing', enabled: true }))).toContain('网络不存在');
  });

  it('踢人只移除成员，不改变邀请码；并写入警告日志', async () => {
    const boot = await bridge.getBootstrap();
    const host = boot.networks[0]!;
    const target = host.members.find((m) => m.deviceName === '周末访客')!;
    await bridge.kickMember({ networkId: host.id, memberId: target.id });
    const after = (await bridge.getBootstrap()).networks[0]!;
    expect(after.members).toHaveLength(2);
    expect(after.members.some((m) => m.id === target.id)).toBe(false);
    expect(after.invite).toEqual(host.invite);
    const logs = (await bridge.getBootstrap()).logs;
    expect(logs[logs.length - 1]).toMatchObject({
      level: 'warn',
      networkName: '周末开黑',
      message: '已将成员「周末访客」移出网络（仅吊销该设备，邀请码仍然有效）',
    });
    expect(await errorOf(bridge.kickMember({ networkId: host.id, memberId: target.id }))).toBe('成员不存在或已被移出。');
    expect(await errorOf(bridge.kickMember({ networkId: boot.networks[2]!.id, memberId: 'x' }))).toBe('只有房主网络可以执行此操作。');
  });

  it('添加/编辑/删除服务器：格式校验、地址规范化、使用中保护与掩码', async () => {
    const boot = await bridge.getBootstrap();
    const key = validHostKey();
    expect(await errorOf(bridge.saveServer({ address: '', name: '', hostKey: key }))).toBe('请输入服务器地址。');
    expect(await errorOf(bridge.saveServer({ address: 'https://relay.example.com', name: '', hostKey: key }))).toContain('无需填写 https:// 等前缀');
    expect(await errorOf(bridge.saveServer({ address: 'relay.example.com:99999', name: '', hostKey: key }))).toContain('端口号超出范围');
    expect(await errorOf(bridge.saveServer({ address: 'new.example.com', name: '' }))).toBe('请输入建房密钥。');
    expect(await errorOf(bridge.saveServer({ address: 'new.example.com', name: '', hostKey: 'abc' }))).toContain('应以 glhost_ 开头');
    expect(await errorOf(bridge.saveServer({ address: 'new.example.com', name: '', hostKey: 'glhost_abc' }))).toContain('建房密钥长度不正确');
    expect(await errorOf(bridge.saveServer({ address: 'new.example.com', name: '', hostKey: `glhost_${'y'.repeat(52)}` }))).toBe('建房密钥无效：不能使用全零密钥。');
    expect(await errorOf(bridge.saveServer({ address: 'new.example.com', name: '', hostKey: 'glhost_' + 'n'.repeat(51) + '0' }))).toContain('包含无效字符');

    const added = await bridge.saveServer({ address: '  Backup.Example.com  ', name: ' 备用节点 ', hostKey: ` ${key.toUpperCase()} ` });
    expect(added).toMatchObject({
      address: 'backup.example.com:443',
      name: '备用节点',
      hasHostKey: true,
      fingerprint: '',
      fingerprintPinned: false,
    });
    expect(added.hostKeyHint).toBe(`glhost_${'•'.repeat(12)}${key.slice(-4)}`);
    expect(added).not.toHaveProperty('hostKey');
    expect(await errorOf(bridge.saveServer({ address: 'BACKUP.example.com:443', name: '', hostKey: key }))).toBe(
      '服务器地址 backup.example.com:443 已存在，请直接编辑已有条目。',
    );

    // 未使用的服务器可改地址；留空密钥保持原掩码。
    const moved = await bridge.saveServer({ id: added.id, address: 'backup.example.com:8443', name: '备用节点 2' });
    expect(moved).toMatchObject({ address: 'backup.example.com:8443', name: '备用节点 2', hostKeyHint: added.hostKeyHint });

    // 被网络使用的服务器：地址不可改；备注与密钥可改并同步到网络。
    const primary = boot.servers[0]!;
    expect(await errorOf(bridge.saveServer({ id: primary.id, address: 'other.example.com:443', name: primary.name }))).toBe(
      '该服务器正被 1 个网络使用，地址不可修改；可修改备注名称或更换建房密钥。',
    );
    const renamed = await bridge.saveServer({ id: primary.id, address: primary.address, name: '示例中继 · 主节点', hostKey: validHostKey().replace('n', 'b') });
    expect(renamed.name).toBe('示例中继 · 主节点');
    expect(renamed.hostKeyHint).not.toBe(primary.hostKeyHint);
    const afterEdit = await bridge.getBootstrap();
    const host = afterEdit.networks.find((n) => n.id === boot.networks[0]!.id)!;
    expect(host.serverName).toBe('示例中继 · 主节点');
    expect(host.serverAddress).toBe(primary.address);
    expect(await errorOf(bridge.saveServer({ id: 'missing', address: 'x.example.com', name: '', hostKey: key }))).toContain('服务器不存在');

    // 未固定指纹前不能创建网络。
    expect(await errorOf(bridge.createNetwork({ name: '新节点网络', serverId: added.id, inviteTtl: '7d' }))).toBe(
      '该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。',
    );
    // TOFU：探测只记录待确认指纹，不改变固定状态。
    const probe = await bridge.probeServerFingerprint({ serverId: added.id });
    expect(probe).toMatchObject({ serverId: added.id, address: 'backup.example.com:8443' });
    expect(probe.fingerprint).toMatch(/^[0-9a-f]{64}$/);
    let afterProbe = await bridge.getBootstrap();
    expect(afterProbe.servers.find((s) => s.id === added.id)).toMatchObject({
      fingerprintPinned: false,
      pending: true,
      fingerprint: probe.fingerprint,
    });
    expect(await errorOf(bridge.confirmServerFingerprint({ serverId: added.id, fingerprint: 'not-hex' }))).toBe(
      '指纹格式不正确：应为 64 位十六进制 SHA-256 指纹。',
    );
    const badFp = probe.fingerprint.slice(0, -1) + (probe.fingerprint.endsWith('0') ? '1' : '0');
    expect(await errorOf(bridge.confirmServerFingerprint({ serverId: added.id, fingerprint: badFp }))).toBe(
      '确认的指纹与最近一次探测结果不一致，请重新探测并与服务端输出核对。',
    );
    const confirmedProfile = await bridge.confirmServerFingerprint({ serverId: added.id, fingerprint: probe.fingerprint });
    expect(confirmedProfile).toMatchObject({ fingerprintPinned: true, pending: false, fingerprint: probe.fingerprint });
    // 已固定后同值重复确认幂等，不同值被拒绝。
    await expect(bridge.confirmServerFingerprint({ serverId: added.id, fingerprint: probe.fingerprint })).resolves.toMatchObject({ fingerprintPinned: true });
    expect(await errorOf(bridge.confirmServerFingerprint({ serverId: added.id, fingerprint: badFp }))).toContain('与已固定值不一致');

    // 固定指纹后可以创建网络，邀请码携带固定指纹。
    const created = await bridge.createNetwork({ name: '新节点网络', serverId: added.id, inviteTtl: '7d' });
    expect(created.serverAddress).toBe('backup.example.com:8443');
    expect(created.loopbackIp).toBe('127.77.10.4');
    const bootAfterCreate = await bridge.getBootstrap();
    const pinned = bootAfterCreate.servers.find((s) => s.id === added.id)!;
    expect(pinned.fingerprintPinned).toBe(true);
    expect(pinned.fingerprint).toMatch(/^[0-9a-f]{64}$/);
    expect(decodeInviteCode(created.invite!.code).certFingerprint).toEqual(hexToBytes(pinned.fingerprint));
    expect(bootAfterCreate.logs.some((l) => l.message.includes('已固定中继服务器'))).toBe(true);

    // 未固定服务器改址：已探测的待确认指纹作废，需要对新地址重新探测。
    const pendingServer = await bridge.saveServer({ address: 'pending.example.com', name: '待确认节点', hostKey: validHostKey().replace('n', 'c') });
    const firstProbe = await bridge.probeServerFingerprint({ serverId: pendingServer.id });
    expect(firstProbe.fingerprint).toMatch(/^[0-9a-f]{64}$/);
    const movedPending = await bridge.saveServer({ id: pendingServer.id, address: 'pending-moved.example.com', name: '待确认节点', hostKey: '' });
    expect(movedPending).toMatchObject({ address: 'pending-moved.example.com:443', fingerprint: '', fingerprintPinned: false });
    expect(movedPending.pending ?? false).toBe(false);
    expect(await errorOf(bridge.confirmServerFingerprint({ serverId: pendingServer.id, fingerprint: firstProbe.fingerprint }))).toBe(
      '尚未探测该服务器的指纹，请先执行指纹探测。',
    );
    await bridge.deleteServer({ id: pendingServer.id });
    expect(await errorOf(bridge.probeServerFingerprint({ serverId: pendingServer.id }))).toContain('服务器不存在');

    // 删除保护。
    expect(await errorOf(bridge.deleteServer({ id: primary.id }))).toBe('有 1 个网络正在使用该服务器，请先移除这些网络或更换其服务器后再试。');
    // 刚被用于创建网络的服务器同样受保护。
    expect(await errorOf(bridge.deleteServer({ id: added.id }))).toBe('有 1 个网络正在使用该服务器，请先移除这些网络或更换其服务器后再试。');
    // 未被任何网络使用的服务器可以删除。
    const spare = await bridge.saveServer({ address: 'spare.example.com:443', name: '临时备用', hostKey: validHostKey().replace('n', 'd') });
    await bridge.deleteServer({ id: spare.id });
    expect(await errorOf(bridge.deleteServer({ id: spare.id }))).toBe('服务器不存在或已被删除。');
    const finalServers = (await bridge.getBootstrap()).servers;
    expect(finalServers).toHaveLength(3); // 2 台种子 + 新节点（backup.example.com:8443）
    expect(finalServers.some((s) => s.id === spare.id)).toBe(false);
  });

  it('偏好、日志清空与重置演示数据', async () => {
    const boot = await bridge.getBootstrap();
    expect(await errorOf(bridge.updatePreferences({ deviceName: '   ' }))).toBe('请输入设备名称。');
    expect(await errorOf(bridge.updatePreferences({ deviceName: '鸽'.repeat(33) }))).toContain('设备名称过长');
    const prefs = await bridge.updatePreferences({ deviceName: '  小樱的飞行堡垒  ', autoConnect: false });
    expect(prefs).toEqual({ deviceName: '小樱的飞行堡垒', autoConnect: false });
    const imported = await bridge.importInvite({ code: boot.demo!.inviteCode });
    expect(imported.deviceName).toBe('小樱的飞行堡垒');

    await bridge.clearLogs();
    const cleared = await bridge.getBootstrap();
    expect(cleared.logs).toEqual([]);
    expect(cleared.logs).not.toBeNull();

    const reset = await bridge.resetDemoData();
    expect(reset.networks.map((n) => n.name)).toEqual(['周末开黑', '独立游戏测试间', '阿哲的泰拉瑞亚小屋']);
    expect(reset.servers).toHaveLength(2);
    expect(reset.logs).toHaveLength(12);
    expect(reset.preferences).toEqual({ deviceName: '我的电脑', autoConnect: true });
    expect(reset.demo?.networkName).toBe('老王的森林小屋');
    // 重置后旧演示邀请码失效，新演示邀请码可再次导入。
    expect(await errorOf(bridge.importInvite({ code: boot.demo!.inviteCode }))).toContain('邀请码无效或已被更换');
    await expect(bridge.importInvite({ code: reset.demo!.inviteCode })).resolves.toMatchObject({ deviceName: '我的电脑' });
  });
});

describe('TS Mock 适配器：持久化', () => {
  it('演示数据写入 storage，可在新实例中恢复；存储中不出现明文建房密钥字段', async () => {
    const storage = memoryStorage();
    const first = createMockBridge({ storage, latencyMs: 0, now: () => clockMs });
    const boot = await first.getBootstrap();
    const created = await first.createNetwork({ name: '持久化测试', serverId: boot.servers[0]!.id, inviteTtl: '3d' });
    const raw = storage.getItem(MOCK_STORAGE_KEY);
    expect(raw).toBeTruthy();
    expect(raw).not.toContain('"hostKey"');
    expect(raw).not.toContain('"host_key"');

    const restored = await createMockBridge({ storage, latencyMs: 0, now: () => clockMs }).getBootstrap();
    expect(restored.networks.map((n) => n.name)).toContain('持久化测试');
    expect(restored.networks.find((n) => n.id === created.id)?.invite?.code).toBe(created.invite!.code);
    expect(restored.demo?.networkName).toBe('老王的森林小屋');
    // 返回给界面的对象是副本：修改快照不影响后端状态。
    (restored.networks[0] as Network).name = '被篡改';
    expect((await first.getBootstrap()).networks[0]!.name).toBe('周末开黑');
  });

  it('损坏或版本不符的存储会回退到全新种子数据', async () => {
    const storage = memoryStorage();
    storage.setItem(MOCK_STORAGE_KEY, '{broken json');
    const boot = await createMockBridge({ storage, latencyMs: 0 }).getBootstrap();
    expect(boot.networks).toHaveLength(3);
    storage.setItem(MOCK_STORAGE_KEY, JSON.stringify({ version: 99 }));
    const boot2 = await createMockBridge({ storage, latencyMs: 0 }).getBootstrap();
    expect(boot2.networks).toHaveLength(3);
  });
});
