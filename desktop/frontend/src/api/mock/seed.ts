/**
 * 演示数据种子（纯虚构）：所有地址均为 RFC 2606 / RFC 5737 保留的示例地址，
 * 证书指纹、网络 ID、邀请密钥与建房密钥都是运行期随机生成的假数据。
 */
import type {
  InviteInfo,
  LogEntry,
  LogLevel,
  Member,
  Network,
  Preferences,
  ServerProfile,
  Service,
} from '../types';
import { hostKeyHint } from '../../lib/validators';
import { encodeInviteCode, zbase32Encode } from './invite-codec';
import { hexToBytes, randomBytes, randomHex } from './random';

export interface DemoInviteTemplate {
  networkId: string;
  inviteKeyHex: string;
  certFingerprintHex: string;
  serverAddress: string;
  serverName: string;
  name: string;
  services: Array<Pick<Service, 'name' | 'protocol' | 'localPort' | 'externalPort'>>;
}

export interface MockState {
  version: 1;
  seededAt: number;
  preferences: Preferences;
  servers: ServerProfile[];
  networks: Network[];
  logs: LogEntry[];
  /** 房主网络 → 当前邀请密钥（hex），仅用于校验演示邀请码。 */
  inviteKeys: Record<string, string>;
  /** 模拟远端房主的内置演示邀请模板。 */
  demoInvites: DemoInviteTemplate[];
  /** 尚未加入、可在导入弹窗中一键填入的演示邀请。 */
  demoHintNetworkId: string;
}

const DAY = 86400;

function demoHostKey(): string {
  return `glhost_${zbase32Encode(randomBytes(32))}`;
}

function isoSeconds(nowMs: number): number {
  return Math.floor(nowMs / 1000);
}

function makeInvite(
  template: Pick<DemoInviteTemplate, 'networkId' | 'inviteKeyHex' | 'certFingerprintHex' | 'serverAddress'>,
  expiresAt: number,
): string {
  return encodeInviteCode({
    serverAddress: template.serverAddress,
    certFingerprint: hexToBytes(template.certFingerprintHex),
    networkId: hexToBytes(template.networkId),
    inviteKey: hexToBytes(template.inviteKeyHex),
    expiresAt,
  });
}

export function encodeTemplateInvite(template: DemoInviteTemplate): string {
  return makeInvite(template, 0);
}

function makeLog(
  tsMs: number,
  level: LogLevel,
  network: { id: string; name: string } | null,
  message: string,
): LogEntry {
  return {
    id: `log_${randomHex(6)}`,
    ts: tsMs,
    level,
    networkId: network?.id ?? '',
    networkName: network?.name ?? '系统',
    message,
  };
}

export function createSeedState(nowMs: number = Date.now()): MockState {
  const now = isoSeconds(nowMs);

  /* ------------------------------ 中继服务器（房主视角） ------------------------------ */
  const serverPrimary: ServerProfile = {
    id: randomHex(6),
    address: 'relay.example.com:443',
    name: '示例中继 · 主节点（演示）',
    hostKeyHint: hostKeyHint(demoHostKey()),
    hasHostKey: true,
    fingerprint: randomHex(32),
    fingerprintPinned: true,
    createdAt: now - 30 * DAY,
  };
  const serverBackup: ServerProfile = {
    id: randomHex(6),
    address: '203.0.113.10:443',
    name: '测试节点 · 备用（演示）',
    hostKeyHint: hostKeyHint(demoHostKey()),
    hasHostKey: true,
    fingerprint: randomHex(32),
    fingerprintPinned: true,
    createdAt: now - 12 * DAY,
  };
  const servers: ServerProfile[] = [serverPrimary, serverBackup];

  /* ------------------------------ 内置演示邀请（模拟好友的房主） ------------------------------ */
  const templateA: DemoInviteTemplate = {
    networkId: randomHex(16),
    inviteKeyHex: randomHex(32),
    certFingerprintHex: randomHex(32),
    serverAddress: '198.51.100.24:443',
    serverName: '阿哲的中继 · 示例',
    name: '阿哲的泰拉瑞亚小屋',
    services: [
      { name: '泰拉瑞亚 · 开荒局', protocol: 'tcp', localPort: 7777, externalPort: 7777 },
      { name: '求生之路 2 · 四人合作', protocol: 'udp', localPort: 27015, externalPort: 27015 },
    ],
  };
  const templateB: DemoInviteTemplate = {
    networkId: randomHex(16),
    inviteKeyHex: randomHex(32),
    certFingerprintHex: randomHex(32),
    serverAddress: '198.51.100.88:443',
    serverName: '老王的中继 · 示例',
    name: '老王的森林小屋',
    services: [
      { name: '英灵神殿 · 开荒局', protocol: 'tcp', localPort: 2456, externalPort: 2456 },
      { name: '异星工厂 · 自动化车间', protocol: 'udp', localPort: 34197, externalPort: 34197 },
    ],
  };
  const templateC: DemoInviteTemplate = {
    networkId: randomHex(16),
    inviteKeyHex: randomHex(32),
    certFingerprintHex: randomHex(32),
    serverAddress: '198.51.100.66:443',
    serverName: '小周的中继 · 示例',
    name: '小周的星露谷牧场',
    services: [
      { name: '星露谷物语 · 合作农场', protocol: 'udp', localPort: 24642, externalPort: 24642 },
      { name: '饥荒联机版 · 春季档', protocol: 'udp', localPort: 10999, externalPort: 10999 },
    ],
  };

  /* ------------------------------ 房主网络 1：周末开黑（运行中） ------------------------------ */
  const net1Id = randomHex(16);
  const net1KeyHex = randomHex(32);
  const net1UpdatedAt = now - DAY;
  const net1Invite: InviteInfo = {
    code: makeInvite(
      {
        networkId: net1Id,
        inviteKeyHex: net1KeyHex,
        certFingerprintHex: serverPrimary.fingerprint,
        serverAddress: serverPrimary.address,
      },
      net1UpdatedAt + 7 * DAY,
    ),
    ttl: '7d',
    expiresAt: net1UpdatedAt + 7 * DAY,
    updatedAt: net1UpdatedAt,
    version: 3,
  };
  const net1Services: Service[] = [
    { id: randomHex(8), name: 'Minecraft 生存服', protocol: 'tcp', localPort: 25565, externalPort: 25565 },
    { id: randomHex(8), name: '基岩版 · 联机大厅', protocol: 'udp', localPort: 19132, externalPort: 19132 },
    { id: randomHex(8), name: '网页地图 · Dynmap', protocol: 'tcp', localPort: 8080, externalPort: 18080 },
  ];
  const net1Members: Member[] = [
    {
      id: randomHex(8),
      deviceName: '小樱的电脑',
      online: true,
      joinedAt: now - 2 * DAY,
      lastSeenAt: now - 6,
    },
    {
      id: randomHex(8),
      deviceName: '阿哲的笔记本',
      online: true,
      joinedAt: now - DAY - 3600,
      lastSeenAt: now - 14,
    },
    {
      id: randomHex(8),
      deviceName: '周末访客',
      online: false,
      joinedAt: now - 2 * DAY - 7200,
      lastSeenAt: now - 1900,
    },
  ];
  const net1: Network = {
    id: net1Id,
    name: '周末开黑',
    role: 'host',
    serverId: serverPrimary.id,
    serverAddress: serverPrimary.address,
    serverName: serverPrimary.name,
    loopbackIp: '127.77.10.1',
    enabled: true,
    status: 'running',
    statusMessage: '',
    services: net1Services,
    invite: net1Invite,
    members: net1Members,
    deviceName: '',
    createdAt: now - 4 * DAY,
    latencyMs: 26,
  };

  /* ------------------------------ 房主网络 2：独立游戏测试间（已停止） ------------------------------ */
  const net2Id = randomHex(16);
  const net2KeyHex = randomHex(32);
  const net2UpdatedAt = now - 2 * 3600;
  const net2Invite: InviteInfo = {
    code: makeInvite(
      {
        networkId: net2Id,
        inviteKeyHex: net2KeyHex,
        certFingerprintHex: serverBackup.fingerprint,
        serverAddress: serverBackup.address,
      },
      net2UpdatedAt + 3 * DAY,
    ),
    ttl: '3d',
    expiresAt: net2UpdatedAt + 3 * DAY,
    updatedAt: net2UpdatedAt,
    version: 1,
  };
  const net2: Network = {
    id: net2Id,
    name: '独立游戏测试间',
    role: 'host',
    serverId: serverBackup.id,
    serverAddress: serverBackup.address,
    serverName: serverBackup.name,
    loopbackIp: '127.77.10.2',
    enabled: false,
    status: 'stopped',
    statusMessage: '',
    services: [
      { id: randomHex(8), name: '求生之路 2 · 战役服', protocol: 'tcp', localPort: 27015, externalPort: 27015 },
      { id: randomHex(8), name: '异星工厂 · 测试车间', protocol: 'udp', localPort: 34197, externalPort: 34197 },
    ],
    invite: net2Invite,
    members: [],
    deviceName: '',
    createdAt: now - 2 * DAY,
    latencyMs: null,
  };

  /* ------------------------------ 成员网络：已导入内置邀请 A ------------------------------ */
  const member1: Network = {
    id: templateA.networkId,
    name: templateA.name,
    role: 'member',
    serverId: '',
    serverAddress: templateA.serverAddress,
    serverName: templateA.serverName,
    loopbackIp: '127.77.10.3',
    enabled: true,
    status: 'running',
    statusMessage: '',
    services: templateA.services.map((s) => ({ id: randomHex(8), ...s })),
    invite: null,
    members: [],
    deviceName: '我的电脑',
    createdAt: now - 6 * 3600,
    latencyMs: 38,
  };

  /* ------------------------------ 日志（按时间升序） ------------------------------ */
  const net1Ref = { id: net1.id, name: net1.name };
  const net2Ref = { id: net2.id, name: net2.name };
  const member1Ref = { id: member1.id, name: member1.name };
  const logs: LogEntry[] = [
    makeLog((now - 6 * 3600 + 2) * 1000, 'info', member1Ref, '正在使用邀请码加入网络「阿哲的泰拉瑞亚小屋」…'),
    makeLog((now - 6 * 3600 + 6) * 1000, 'success', member1Ref, '已加入网络，设备身份已登记（设备名：我的电脑）'),
    makeLog(
      (now - 6 * 3600 + 7) * 1000,
      'info',
      member1Ref,
      '回环转发已就绪：127.77.10.3:7777 → 泰拉瑞亚 · 开荒局；127.77.10.3:27015 → 求生之路 2 · 四人合作',
    ),
    makeLog((now - 4 * 3600) * 1000, 'info', net2Ref, '网络「独立游戏测试间」已停止，房间已关闭'),
    makeLog((now - 3 * 3600 - 60) * 1000, 'info', net1Ref, '正在连接中继服务器 relay.example.com:443（QUIC / TLS 1.3，演示）'),
    makeLog((now - 3 * 3600 - 55) * 1000, 'success', net1Ref, '房间已开启，网络「周末开黑」在线'),
    makeLog((now - 3 * 3600 - 50) * 1000, 'info', net1Ref, '已下发 3 条端口映射：TCP :25565、UDP :19132、TCP :18080'),
    makeLog((now - 2 * 3600) * 1000, 'success', net1Ref, '成员「小樱的电脑」已上线'),
    makeLog((now - 3600 - 1800) * 1000, 'success', net1Ref, '成员「阿哲的笔记本」已上线'),
    makeLog((now - 1900) * 1000, 'warn', net1Ref, '成员「周末访客」心跳超时，已标记为离线'),
    makeLog((now - 75) * 1000, 'info', null, '界面演示模式：当前数据均为本地模拟，不会发起真实网络连接'),
    makeLog((now - 30) * 1000, 'info', null, '已载入 3 个网络档案与 2 个中继服务器配置'),
  ].sort((a, b) => a.ts - b.ts);

  return {
    version: 1,
    seededAt: nowMs,
    preferences: { deviceName: '我的电脑', autoConnect: true },
    servers,
    networks: [net1, net2, member1],
    logs,
    inviteKeys: { [net1.id]: net1KeyHex, [net2.id]: net2KeyHex },
    demoInvites: [templateA, templateB, templateC],
    demoHintNetworkId: templateB.networkId,
  };
}

/** 演示用随机延迟（毫秒）：0 表示不延迟（测试用）。 */
export function mockLatency(baseMs: number): number {
  return baseMs > 0 ? baseMs : 0;
}
