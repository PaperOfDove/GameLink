/**
 * v0.2 演示数据种子（纯虚构）：地址仅使用 RFC 2606 / RFC 5737 示例地址；
 * 指纹、ID、邀请码、建房密钥均为运行期生成的假数据，不连接任何真实服务器。
 *
 * 种子覆盖全部四级角色视角（房主 / 管理员 / 玩家 / 访客），以及：
 *  - 昵称 + 只读设备名双层展示、无昵称回退设备名；
 *  - 在线 / 离线成员、管理员锁定 / 房主锁定 / 配额禁用 / 访客保留 / 所有者停用隧道；
 *  - 自己的 active 邀请码（含明文，仅演示）、已替换 / 已撤销 / 已过期 / 已失效记录。
 */
import type {
  ExtensionLogEntry,
  InviteRecord,
  LogEntry,
  LogLevel,
  MemberState,
  Network,
  OwnInvite,
  Preferences,
  Protocol,
  Role,
  ServerProfile,
  Tunnel,
  VLANCapability,
  VLANLease,
  VLANRoom,
  VLANStatus,
} from '../types';
import { ROLE_ADMIN, ROLE_GUEST, ROLE_HOST, ROLE_PLAYER } from '../types';
import { hostKeyHint } from '../../lib/validators';
import { randomHex } from './random';

export const MOCK_STORAGE_KEY = 'gamelink.desktop.mock.v2';
export const DEMO_INVITE_CODE = 'GLI2-demo-wanglao-forest-0001';
export const DEMO_INVITE_NETWORK = '老王的森林小屋';

export interface MockState {
  version: 2;
  seededAt: number;
  preferences: Preferences;
  servers: ServerProfile[];
  networks: Network[];
  logs: LogEntry[];
  importedCodes: string[];
  /** v0.2.5 演示用扩展管理状态（官方清单/安装/启用/日志）；由桥接模拟，不触网。 */
  extensions?: MockExtensionsState;
}

/** 演示模式的扩展管理状态（真实安装/helper 仅由 Go 后端执行）。 */
export interface MockExtensionsState {
  manifestStatus: 'idle' | 'ok' | 'error';
  manifestCheckedAt?: number;
  manifestError?: string;
  installedVersion: string | null;
  installedAt?: number;
  enabled: boolean;
  serviceInstalled: boolean;
  stage: string;
  stageMessage?: string;
  progressReceived?: number;
  progressTotal?: number;
  lastError?: string;
  logs: ExtensionLogEntry[];
  helperError?: string;
}

export function defaultMockExtensions(): MockExtensionsState {
  return {
    manifestStatus: 'idle',
    installedVersion: null,
    enabled: false,
    serviceInstalled: false,
    stage: 'idle',
    logs: [],
  };
}

const DAY = 86400;
const HOUR = 3600;

export const HOST_DEVICE_NAME = 'DESKTOP-7K3Q9M2';

/** 固定 ID（测试与演示稳定；全部为合法十六进制字符串）。 */
const NET_HOST = 'aa'.repeat(16);
const NET_ADMIN = 'bb'.repeat(16);
const NET_PLAYER = 'cc'.repeat(16);
const NET_GUEST = 'dd'.repeat(16);

const SELF_ADMIN_ID = '55'.repeat(16);
const SELF_PLAYER_ID = '66'.repeat(16);
const SELF_GUEST_ID = '88'.repeat(16);

function hexID(prefix: string, n: number): string {
  return `${prefix}${String(n).padStart(15, '0')}`;
}

function demoHostKey(): string {
  // 演示用假密钥：仅满足掩码展示格式，不是真实可用的建房密钥。
  return `glhost_${randomHex(26)}`;
}

function makeLog(
  tsSec: number,
  level: LogLevel,
  network: { id: string; name: string } | null,
  message: string,
): LogEntry {
  return {
    id: `log_${randomHex(6)}`,
    ts: tsSec * 1000,
    level,
    networkId: network?.id ?? '',
    networkName: network?.name ?? '系统',
    message,
  };
}

function mkMember(
  id: string,
  role: MemberState['role'],
  deviceName: string,
  nickname: string | undefined,
  online: boolean,
  joinedAt: number,
  now: number,
): MemberState {
  return {
    memberId: id,
    role,
    deviceName,
    ...(nickname ? { nickname } : {}),
    online,
    joinedAt,
    lastSeenAt: online ? now : now - 2 * HOUR,
  };
}

interface TunnelSpec {
  serviceId: string;
  name: string;
  protocol: Protocol;
  localPort: number;
  externalPort: number;
  ownerType: Tunnel['ownerType'];
  ownerId?: string;
  enabled?: boolean;
  lock?: Tunnel['lock'];
  quotaDisabled?: boolean;
  guestRetained?: boolean;
  createdAt: number;
  updatedAt?: number;
}

function mkTunnel(spec: TunnelSpec, ownerOnline: boolean): Tunnel {
  const enabled = spec.enabled ?? true;
  const lock = spec.lock ?? null;
  const quotaDisabled = spec.quotaDisabled ?? false;
  const guestRetained = spec.guestRetained ?? false;
  return {
    serviceId: spec.serviceId,
    name: spec.name,
    protocol: spec.protocol,
    localPort: spec.localPort,
    externalPort: spec.externalPort,
    ownerType: spec.ownerType,
    ownerId: spec.ownerType === 'host' ? '' : (spec.ownerId ?? ''),
    enabled,
    lock,
    quotaDisabled,
    guestRetained,
    online: ownerOnline && enabled && !lock && !quotaDisabled && !guestRetained,
    createdAt: spec.createdAt,
    updatedAt: spec.updatedAt ?? spec.createdAt,
  };
}

interface InviteSpec {
  id: number;
  inviterType: InviteRecord['inviterType'];
  inviterId?: string;
  inviterRole: Role;
  ttlSeconds: number;
  createdAt: number;
  status?: InviteRecord['status'];
  invalidReason?: InviteRecord['invalidReason'];
  invalidatedAt?: number;
}

function mkInvite(spec: InviteSpec): InviteRecord {
  const status = spec.status ?? 'active';
  const expiresAt = spec.ttlSeconds === 0 ? 0 : spec.createdAt + spec.ttlSeconds;
  return {
    inviteId: hexID('1', spec.id),
    inviterType: spec.inviterType,
    inviterId: spec.inviterType === 'host' ? '' : (spec.inviterId ?? ''),
    inviterRole: spec.inviterRole,
    ttlSeconds: spec.ttlSeconds,
    expiresAt,
    createdAt: spec.createdAt,
    status,
    ...(status === 'active'
      ? {}
      : {
          invalidReason: spec.invalidReason ?? (status as InviteRecord['invalidReason']),
          invalidatedAt: spec.invalidatedAt ?? spec.createdAt + Math.min(spec.ttlSeconds || HOUR, HOUR),
        }),
  };
}

function mkOwnInvite(rec: InviteRecord, code: string): OwnInvite {
  return {
    inviteId: rec.inviteId,
    code,
    ttlSeconds: rec.ttlSeconds,
    expiresAt: rec.expiresAt,
    createdAt: rec.createdAt,
  };
}

/* ------------------------------ v0.2.5 演示用虚拟局域网房间/租约 ------------------------------ */

export const MOCK_VLAN_CAPABILITY: VLANCapability = {
  version: 1,
  maxRoomsPerNetwork: 8,
  maxLeasesPerRoom: 32,
  mtu: 1400,
  maxPacketSize: 1500,
  maxDatagramSize: 1200,
  maxFragments: 4,
  packetsPerSecondPerConn: 1000,
  packetsPerSecondPerRoom: 5000,
  bytesPerSecondPerConn: 4 * 1024 * 1024,
  bytesPerSecondPerRoom: 32 * 1024 * 1024,
};

function mkVLANRoom(
  seq: number,
  networkId: string,
  name: string,
  subnet: string,
  poolStart: string,
  poolEnd: string,
  staticStart: string | undefined,
  staticEnd: string | undefined,
  ts: number,
): VLANRoom {
  return {
    roomId: hexID('4', seq),
    networkId,
    name,
    subnet,
    poolStart,
    poolEnd,
    ...(staticStart ? { staticStart } : {}),
    ...(staticEnd ? { staticEnd } : {}),
    createdAt: ts,
    updatedAt: ts,
  };
}

function mkVLANLease(
  room: VLANRoom,
  ownerType: 'host' | 'member',
  ownerId: string,
  ip: string,
  mode: 'auto' | 'static',
  ts: number,
): VLANLease {
  return {
    networkId: room.networkId,
    roomId: room.roomId,
    ownerType,
    ownerId: ownerType === 'host' ? '' : ownerId,
    ip,
    mode,
    assignedAt: ts,
    updatedAt: ts,
  };
}

function mkVLANStatus(
  networkId: string,
  rooms: VLANRoom[],
  leases: VLANLease[],
  myLease: VLANLease | null,
  canManageRooms: boolean,
  canJoin: boolean,
  now: number,
): VLANStatus {
  const myRoom = myLease ? (rooms.find((r) => r.roomId === myLease.roomId) ?? null) : null;
  const active = Boolean(myLease && myRoom && canJoin);
  return {
    networkId,
    connected: true,
    capabilityKnown: true,
    supported: true,
    capabilities: ['vlan'],
    capability: { ...MOCK_VLAN_CAPABILITY },
    synced: true,
    stateKnown: true,
    active,
    rooms,
    leases,
    myLease,
    myRoom,
    canManageRooms,
    canJoin,
    updatedAt: now,
  };
}

export function createSeedState(nowMs: number = Date.now()): MockState {
  const now = Math.floor(nowMs / 1000);

  /* ------------------------------ 中继服务器（房主视角） ------------------------------ */
  const serverPrimary: ServerProfile = {
    id: '5e0001',
    address: 'relay.example.com:443',
    name: '示例中继 · 主节点（演示）',
    hostKeyHint: hostKeyHint(demoHostKey()),
    hasHostKey: true,
    fingerprint: randomHex(32),
    fingerprintPinned: true,
    createdAt: now - 30 * DAY,
  };
  const serverBackup: ServerProfile = {
    id: '5e0002',
    address: '203.0.113.10:443',
    name: '测试节点 · 备用（演示）',
    hostKeyHint: hostKeyHint(demoHostKey()),
    hasHostKey: true,
    fingerprint: randomHex(32),
    fingerprintPinned: true,
    createdAt: now - 12 * DAY,
  };
  const servers = [serverPrimary, serverBackup];

  const preferences: Preferences = {
    nickname: '小明',
    deviceName: HOST_DEVICE_NAME,
    autoConnect: true,
    closeBehavior: 'ask',
  };

  /* ============================================================================
   * 1. 房主视角：「周末开黑」（我 = 房主，可管理全部成员 / 邀请 / 隧道）
   * ========================================================================== */
  const admin1 = mkMember('11'.repeat(16), ROLE_ADMIN, 'AZHE-PC', '阿哲', true, now - 6 * DAY, now);
  const player1 = mkMember('22'.repeat(16), ROLE_PLAYER, 'DESKTOP-XIAOYU', '小雨', true, now - 5 * DAY, now);
  const player2 = mkMember('33'.repeat(16), ROLE_PLAYER, 'LENOVO-LEGION', '老王', true, now - 4 * DAY, now);
  const guest1 = mkMember('44'.repeat(16), ROLE_GUEST, 'Windows-PC-4F2A', undefined, false, now - 1 * DAY, now);

  const hostTunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '0100000000000001',
        name: 'Minecraft 生存服',
        protocol: 'tcp',
        localPort: 25565,
        externalPort: 25565,
        ownerType: 'host',
        createdAt: now - 7 * DAY,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '0100000000000002',
        name: '网页地图 · Dynmap',
        protocol: 'tcp',
        localPort: 8080,
        externalPort: 18080,
        ownerType: 'host',
        createdAt: now - 7 * DAY + 300,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '0100000000000003',
        name: '基岩版 · 联机大厅',
        protocol: 'udp',
        localPort: 19132,
        externalPort: 19132,
        ownerType: 'host',
        enabled: false,
        createdAt: now - 6 * DAY,
        updatedAt: now - 3 * HOUR,
      },
      true,
    ),
  ];
  const admin1Tunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '0200000000000001',
        name: '泰拉瑞亚 · 开黑',
        protocol: 'tcp',
        localPort: 7777,
        externalPort: 7777,
        ownerType: 'member',
        ownerId: admin1.memberId,
        createdAt: now - 5 * DAY,
      },
      admin1.online,
    ),
    mkTunnel(
      {
        serviceId: '0200000000000002',
        name: 'Palworld 专用服',
        protocol: 'udp',
        localPort: 8211,
        externalPort: 18211,
        ownerType: 'member',
        ownerId: admin1.memberId,
        lock: { level: 'host', actorId: '', actorRole: ROLE_HOST, lockedAt: now - HOUR },
        createdAt: now - 2 * DAY,
        updatedAt: now - HOUR,
      },
      admin1.online,
    ),
  ];
  const player1Tunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '0300000000000001',
        name: '星露谷 · 合作农场',
        protocol: 'tcp',
        localPort: 24642,
        externalPort: 24642,
        ownerType: 'member',
        ownerId: player1.memberId,
        createdAt: now - 2 * DAY,
      },
      player1.online,
    ),
    mkTunnel(
      {
        serviceId: '0300000000000002',
        name: '胡闹厨房 2',
        protocol: 'udp',
        localPort: 12346,
        externalPort: 12346,
        ownerType: 'member',
        ownerId: player1.memberId,
        enabled: false,
        createdAt: now - 1 * DAY,
        updatedAt: now - 5 * HOUR,
      },
      player1.online,
    ),
    mkTunnel(
      {
        serviceId: '0300000000000003',
        name: 'Minecraft 小号服',
        protocol: 'tcp',
        localPort: 25566,
        externalPort: 25566,
        ownerType: 'member',
        ownerId: player1.memberId,
        quotaDisabled: true,
        createdAt: now - 3 * DAY,
        updatedAt: now - 1 * DAY,
      },
      player1.online,
    ),
  ];
  const player2Tunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '0400000000000001',
        name: '英灵神殿 · 开荒',
        protocol: 'tcp',
        localPort: 2456,
        externalPort: 2456,
        ownerType: 'member',
        ownerId: player2.memberId,
        lock: { level: 'admin', actorId: admin1.memberId, actorRole: ROLE_ADMIN, lockedAt: now - 1800 },
        createdAt: now - 4 * DAY,
        updatedAt: now - 1800,
      },
      player2.online,
    ),
    mkTunnel(
      {
        serviceId: '0400000000000002',
        name: '异星工厂 · 自动化',
        protocol: 'udp',
        localPort: 34197,
        externalPort: 34197,
        ownerType: 'member',
        ownerId: player2.memberId,
        createdAt: now - 4 * DAY + 200,
      },
      player2.online,
    ),
  ];
  const guest1Tunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '0500000000000001',
        name: '泰拉瑞亚 · 旧服',
        protocol: 'tcp',
        localPort: 7778,
        externalPort: 7778,
        ownerType: 'member',
        ownerId: guest1.memberId,
        enabled: false,
        guestRetained: true,
        createdAt: now - 2 * DAY,
        updatedAt: now - HOUR,
      },
      guest1.online,
    ),
  ];

  const hostInviteOwn = mkInvite({
    id: 1,
    inviterType: 'host',
    inviterRole: ROLE_HOST,
    ttlSeconds: 604800,
    createdAt: now - HOUR,
  });
  const hostInvites: InviteRecord[] = [
    hostInviteOwn,
    mkInvite({
      id: 2,
      inviterType: 'member',
      inviterId: admin1.memberId,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 86400,
      createdAt: now - 2 * DAY,
      status: 'replaced',
      invalidReason: 'replaced',
      invalidatedAt: now - 1 * DAY,
    }),
    mkInvite({
      id: 6,
      inviterType: 'member',
      inviterId: admin1.memberId,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 259200,
      createdAt: now - 1800,
    }),
    mkInvite({
      id: 3,
      inviterType: 'member',
      inviterId: player1.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 120,
    }),
    mkInvite({
      id: 4,
      inviterType: 'member',
      inviterId: player2.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 900,
    }),
    mkInvite({
      id: 5,
      inviterType: 'member',
      inviterId: guest1.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 5 * HOUR,
      status: 'invalid',
      invalidReason: 'role_changed',
      invalidatedAt: now - 3 * HOUR,
    }),
  ];

  const hostNetwork: Network = {
    id: NET_HOST,
    name: '周末开黑',
    role: ROLE_HOST,
    myMemberId: '',
    serverId: serverPrimary.id,
    serverAddress: serverPrimary.address,
    serverName: serverPrimary.name,
    loopbackIp: '127.77.10.1',
    enabled: true,
    status: 'online',
    statusMessage: '',
    revision: 12,
    host: { deviceName: HOST_DEVICE_NAME, nickname: '小明', online: true, lastSeenAt: now },
    members: [admin1, player1, player2, guest1],
    tunnels: [...hostTunnels, ...admin1Tunnels, ...player1Tunnels, ...player2Tunnels, ...guest1Tunnels],
    invites: hostInvites,
    ownInvite: mkOwnInvite(hostInviteOwn, 'GLI2-demo-host-7k3q-mn4v'),
    createdAt: now - 7 * DAY,
    updatedAt: now - 120,
    latencyMs: 28,
    vlan: (() => {
      const main = mkVLANRoom(1, NET_HOST, '周末主房间', '10.42.0.0/24', '10.42.0.10', '10.42.0.20', '10.42.0.100', '10.42.0.110', now - 2 * DAY);
      const spare = mkVLANRoom(2, NET_HOST, '备用房间', '10.43.0.0/24', '10.43.0.10', '10.43.0.15', undefined, undefined, now - DAY);
      const leases = [
        mkVLANLease(main, 'member', admin1.memberId, '10.42.0.10', 'auto', now - 4 * HOUR),
        mkVLANLease(main, 'member', player1.memberId, '10.42.0.11', 'auto', now - 2 * HOUR),
      ];
      return mkVLANStatus(NET_HOST, [main, spare], leases, null, true, true, now);
    })(),
  };

  /* ============================================================================
   * 2. 管理员视角：「独立游戏测试间」（我 = 管理员；不能管理其他管理员/房主）
   * ========================================================================== */
  const selfAdmin = mkMember(SELF_ADMIN_ID, ROLE_ADMIN, HOST_DEVICE_NAME, '小明', true, now - 4 * DAY, now);
  const otherAdmin = mkMember('56'.repeat(16), ROLE_ADMIN, 'CHEN-PC', '老陈', true, now - 10 * DAY, now);
  const mei = mkMember('57'.repeat(16), ROLE_PLAYER, 'MEI-LAPTOP', '小美', true, now - 3 * DAY, now);
  const jie = mkMember('58'.repeat(16), ROLE_PLAYER, 'Windows-PC-9C1D', undefined, true, now - 2 * DAY, now);
  const passerby = mkMember('59'.repeat(16), ROLE_GUEST, 'GUEST-PC', undefined, true, now - 1 * DAY, now);

  const adminNetTunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '2100000000000001',
        name: '测试服 · 固定房间',
        protocol: 'tcp',
        localPort: 9000,
        externalPort: 9000,
        ownerType: 'host',
        createdAt: now - 10 * DAY,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '2200000000000001',
        name: '本地联机测试',
        protocol: 'tcp',
        localPort: 5000,
        externalPort: 15000,
        ownerType: 'member',
        ownerId: SELF_ADMIN_ID,
        createdAt: now - 2 * DAY,
      },
      selfAdmin.online,
    ),
    mkTunnel(
      {
        serviceId: '2300000000000001',
        name: '老陈的模组服',
        protocol: 'tcp',
        localPort: 4500,
        externalPort: 4500,
        ownerType: 'member',
        ownerId: otherAdmin.memberId,
        createdAt: now - 3 * DAY,
      },
      otherAdmin.online,
    ),
    mkTunnel(
      {
        serviceId: '2400000000000001',
        name: '双人成行',
        protocol: 'tcp',
        localPort: 1234,
        externalPort: 1234,
        ownerType: 'member',
        ownerId: mei.memberId,
        createdAt: now - 1 * DAY,
      },
      mei.online,
    ),
    mkTunnel(
      {
        serviceId: '2400000000000002',
        name: '旧版联机大厅',
        protocol: 'udp',
        localPort: 1235,
        externalPort: 1235,
        ownerType: 'member',
        ownerId: mei.memberId,
        lock: { level: 'admin', actorId: SELF_ADMIN_ID, actorRole: ROLE_ADMIN, lockedAt: now - 600 },
        createdAt: now - 2 * DAY,
        updatedAt: now - 600,
      },
      mei.online,
    ),
    mkTunnel(
      {
        serviceId: '2500000000000001',
        name: '像素工厂 · 多人',
        protocol: 'tcp',
        localPort: 2345,
        externalPort: 2345,
        ownerType: 'member',
        ownerId: jie.memberId,
        createdAt: now - 1 * HOUR,
      },
      jie.online,
    ),
    mkTunnel(
      {
        serviceId: '2600000000000001',
        name: '访客旧隧道',
        protocol: 'tcp',
        localPort: 3456,
        externalPort: 3456,
        ownerType: 'member',
        ownerId: passerby.memberId,
        enabled: false,
        guestRetained: true,
        createdAt: now - 6 * HOUR,
        updatedAt: now - HOUR,
      },
      passerby.online,
    ),
  ];

  const adminOwnInvite = mkInvite({
    id: 11,
    inviterType: 'member',
    inviterId: SELF_ADMIN_ID,
    inviterRole: ROLE_ADMIN,
    ttlSeconds: 259200,
    createdAt: now - HOUR,
  });
  const adminNetInvites: InviteRecord[] = [
    adminOwnInvite,
    mkInvite({
      id: 12,
      inviterType: 'member',
      inviterId: SELF_ADMIN_ID,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 86400,
      createdAt: now - 2 * DAY,
      status: 'revoked',
      invalidReason: 'revoked',
      invalidatedAt: now - 1 * DAY,
    }),
    // 对管理员不可见：房主记录、其他管理员记录
    mkInvite({
      id: 10,
      inviterType: 'host',
      inviterRole: ROLE_HOST,
      ttlSeconds: 0,
      createdAt: now - 4 * DAY,
    }),
    mkInvite({
      id: 17,
      inviterType: 'member',
      inviterId: otherAdmin.memberId,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 604800,
      createdAt: now - 2 * DAY + 50,
    }),
    // 管理员可见：当前玩家/访客的记录（含历史）
    mkInvite({
      id: 13,
      inviterType: 'member',
      inviterId: mei.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 60,
    }),
    mkInvite({
      id: 14,
      inviterType: 'member',
      inviterId: jie.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 30,
    }),
    mkInvite({
      id: 18,
      inviterType: 'member',
      inviterId: jie.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 2 * HOUR,
      status: 'revoked',
      invalidReason: 'revoked',
      invalidatedAt: now - HOUR,
    }),
    mkInvite({
      id: 15,
      inviterType: 'member',
      inviterId: passerby.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 3 * HOUR,
      status: 'invalid',
      invalidReason: 'role_changed',
      invalidatedAt: now - HOUR,
    }),
    mkInvite({
      id: 16,
      inviterType: 'member',
      inviterId: mei.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 1 * DAY,
      status: 'replaced',
      invalidReason: 'replaced',
      invalidatedAt: now - 2 * HOUR,
    }),
  ];

  const adminNetwork: Network = {
    id: NET_ADMIN,
    name: '独立游戏测试间',
    role: ROLE_ADMIN,
    myMemberId: SELF_ADMIN_ID,
    serverId: '',
    serverAddress: '198.51.100.24:443',
    serverName: '老周的中继 · 示例',
    loopbackIp: '127.77.20.1',
    enabled: true,
    status: 'online',
    statusMessage: '',
    revision: 8,
    host: { deviceName: 'ZHOU-HOME-PC', nickname: '老周', online: true, lastSeenAt: now },
    members: [selfAdmin, otherAdmin, mei, jie, passerby],
    tunnels: adminNetTunnels,
    invites: adminNetInvites,
    ownInvite: mkOwnInvite(adminOwnInvite, 'GLI2-demo-admin-3d-k9x2'),
    createdAt: now - 10 * DAY,
    updatedAt: now - 60,
    latencyMs: 35,
    vlan: (() => {
      const room = mkVLANRoom(3, NET_ADMIN, '独立游戏房间', '10.44.0.0/24', '10.44.0.10', '10.44.0.20', '10.44.0.100', '10.44.0.110', now - 3 * DAY);
      const selfLease = mkVLANLease(room, 'member', SELF_ADMIN_ID, '10.44.0.10', 'auto', now - 5 * HOUR);
      const leases = [selfLease, mkVLANLease(room, 'member', mei.memberId, '10.44.0.11', 'auto', now - 3 * HOUR)];
      return mkVLANStatus(NET_ADMIN, [room], leases, selfLease, true, true, now);
    })(),
  };

  /* ============================================================================
   * 3. 玩家视角：「阿哲的泰拉瑞亚小屋」（我 = 玩家；配额 2 条已满；邀请固定 600 秒）
   * ========================================================================== */
  const selfPlayer = mkMember(SELF_PLAYER_ID, ROLE_PLAYER, HOST_DEVICE_NAME, '小明', true, now - 10 * DAY, now);
  const yuAdmin = mkMember('77'.repeat(16), ROLE_ADMIN, 'XIAOYU-PC', '小雨', true, now - 8 * DAY, now);
  const wangPlayer = mkMember('78'.repeat(16), ROLE_PLAYER, 'LENOVO-LEGION', '老王', true, now - 6 * DAY, now);
  const newcomer = mkMember('79'.repeat(16), ROLE_GUEST, 'Windows-PC-77AB', undefined, false, now - HOUR, now);

  const playerNetTunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '3100000000000001',
        name: '泰拉瑞亚 · 开荒局',
        protocol: 'tcp',
        localPort: 7777,
        externalPort: 7777,
        ownerType: 'host',
        createdAt: now - 15 * DAY,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '3100000000000002',
        name: '求生之路 2 · 四人合作',
        protocol: 'udp',
        localPort: 27015,
        externalPort: 27015,
        ownerType: 'host',
        createdAt: now - 15 * DAY + 60,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '3200000000000001',
        name: '泰拉瑞亚 MOD 服',
        protocol: 'tcp',
        localPort: 7778,
        externalPort: 17778,
        ownerType: 'member',
        ownerId: yuAdmin.memberId,
        createdAt: now - 5 * DAY,
      },
      yuAdmin.online,
    ),
    mkTunnel(
      {
        serviceId: '3300000000000001',
        name: '饥荒联机版',
        protocol: 'udp',
        localPort: 10999,
        externalPort: 10999,
        ownerType: 'member',
        ownerId: wangPlayer.memberId,
        lock: { level: 'admin', actorId: yuAdmin.memberId, actorRole: ROLE_ADMIN, lockedAt: now - HOUR },
        createdAt: now - 4 * DAY,
        updatedAt: now - HOUR,
      },
      wangPlayer.online,
    ),
    mkTunnel(
      {
        serviceId: '3400000000000001',
        name: '我的泰拉瑞亚服',
        protocol: 'tcp',
        localPort: 7777,
        externalPort: 27777,
        ownerType: 'member',
        ownerId: SELF_PLAYER_ID,
        createdAt: now - 2 * DAY,
      },
      selfPlayer.online,
    ),
    mkTunnel(
      {
        serviceId: '3400000000000002',
        name: '我的世界小服',
        protocol: 'tcp',
        localPort: 25565,
        externalPort: 25565,
        ownerType: 'member',
        ownerId: SELF_PLAYER_ID,
        enabled: false,
        createdAt: now - 1 * DAY,
        updatedAt: now - 2 * HOUR,
      },
      selfPlayer.online,
    ),
  ];

  const playerOwnInvite = mkInvite({
    id: 21,
    inviterType: 'member',
    inviterId: SELF_PLAYER_ID,
    inviterRole: ROLE_PLAYER,
    ttlSeconds: 600,
    createdAt: now - 120,
  });
  const playerNetInvites: InviteRecord[] = [
    playerOwnInvite,
    mkInvite({
      id: 22,
      inviterType: 'member',
      inviterId: SELF_PLAYER_ID,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 3 * HOUR,
      status: 'revoked',
      invalidReason: 'revoked',
      invalidatedAt: now - 2 * HOUR,
    }),
    // 对玩家不可见（只有自己的记录可见）
    mkInvite({
      id: 20,
      inviterType: 'host',
      inviterRole: ROLE_HOST,
      ttlSeconds: 604800,
      createdAt: now - 6 * DAY,
    }),
    mkInvite({
      id: 23,
      inviterType: 'member',
      inviterId: yuAdmin.memberId,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 259200,
      createdAt: now - 2 * DAY,
    }),
    mkInvite({
      id: 24,
      inviterType: 'member',
      inviterId: wangPlayer.memberId,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 30,
    }),
  ];

  const playerNetwork: Network = {
    id: NET_PLAYER,
    name: '阿哲的泰拉瑞亚小屋',
    role: ROLE_PLAYER,
    myMemberId: SELF_PLAYER_ID,
    serverId: '',
    serverAddress: '198.51.100.24:443',
    serverName: '阿哲的中继 · 示例',
    loopbackIp: '127.77.30.1',
    enabled: true,
    status: 'online',
    statusMessage: '',
    revision: 21,
    host: { deviceName: 'AZHE-PC', nickname: '阿哲', online: true, lastSeenAt: now },
    members: [yuAdmin, wangPlayer, selfPlayer, newcomer],
    tunnels: playerNetTunnels,
    invites: playerNetInvites,
    ownInvite: mkOwnInvite(playerOwnInvite, 'GLI2-demo-player-600s-4p7w'),
    createdAt: now - 15 * DAY,
    updatedAt: now - 120,
    latencyMs: 41,
    vlan: (() => {
      const room = mkVLANRoom(4, NET_PLAYER, '泰拉瑞亚局域网', '10.45.0.0/24', '10.45.0.10', '10.45.0.30', '10.45.0.100', '10.45.0.120', now - 5 * DAY);
      const selfLease = mkVLANLease(room, 'member', SELF_PLAYER_ID, '10.45.0.10', 'auto', now - 6 * HOUR);
      const leases = [selfLease, mkVLANLease(room, 'member', wangPlayer.memberId, '10.45.0.11', 'auto', now - 4 * HOUR)];
      return mkVLANStatus(NET_PLAYER, [room], leases, selfLease, false, true, now);
    })(),
  };

  /* ============================================================================
   * 4. 访客视角：「小周的星露谷牧场」（我 = 访客；无创建入口，保留隧道仅可删除）
   * ========================================================================== */
  const selfGuest = mkMember(SELF_GUEST_ID, ROLE_GUEST, HOST_DEVICE_NAME, '小明', true, now - 2 * HOUR, now);
  const huaAdmin = mkMember('91'.repeat(16), ROLE_ADMIN, 'HUA-PC', '小花', true, now - 20 * DAY, now);
  const guestOther = mkMember('92'.repeat(16), ROLE_GUEST, 'Windows-PC-00AB', undefined, false, now - 5 * HOUR, now);

  const guestNetTunnels: Tunnel[] = [
    mkTunnel(
      {
        serviceId: '4100000000000001',
        name: '星露谷物语 · 合作农场',
        protocol: 'udp',
        localPort: 24642,
        externalPort: 24642,
        ownerType: 'host',
        createdAt: now - 25 * DAY,
      },
      true,
    ),
    mkTunnel(
      {
        serviceId: '4200000000000001',
        name: '牧场模组服',
        protocol: 'tcp',
        localPort: 24643,
        externalPort: 24643,
        ownerType: 'member',
        ownerId: huaAdmin.memberId,
        createdAt: now - 10 * DAY,
      },
      huaAdmin.online,
    ),
    mkTunnel(
      {
        serviceId: '4300000000000001',
        name: '我曾经的小屋',
        protocol: 'tcp',
        localPort: 25565,
        externalPort: 25565,
        ownerType: 'member',
        ownerId: SELF_GUEST_ID,
        enabled: false,
        guestRetained: true,
        createdAt: now - 1 * DAY,
        updatedAt: now - 2 * HOUR,
      },
      selfGuest.online,
    ),
  ];

  const guestNetInvites: InviteRecord[] = [
    mkInvite({
      id: 31,
      inviterType: 'member',
      inviterId: SELF_GUEST_ID,
      inviterRole: ROLE_PLAYER,
      ttlSeconds: 600,
      createdAt: now - 1 * DAY,
      status: 'invalid',
      invalidReason: 'role_changed',
      invalidatedAt: now - 2 * HOUR,
    }),
    mkInvite({
      id: 30,
      inviterType: 'host',
      inviterRole: ROLE_HOST,
      ttlSeconds: 0,
      createdAt: now - 25 * DAY,
    }),
    mkInvite({
      id: 32,
      inviterType: 'member',
      inviterId: huaAdmin.memberId,
      inviterRole: ROLE_ADMIN,
      ttlSeconds: 604800,
      createdAt: now - 10 * DAY,
    }),
  ];

  const guestNetwork: Network = {
    id: NET_GUEST,
    name: '小周的星露谷牧场',
    role: ROLE_GUEST,
    myMemberId: SELF_GUEST_ID,
    serverId: '',
    serverAddress: '198.51.100.66:443',
    serverName: '小周的中继 · 示例',
    loopbackIp: '127.77.40.1',
    enabled: true,
    status: 'online',
    statusMessage: '',
    revision: 6,
    host: { deviceName: 'XIAOZHOU-NAS', nickname: '小周', online: true, lastSeenAt: now },
    members: [huaAdmin, selfGuest, guestOther],
    tunnels: guestNetTunnels,
    invites: guestNetInvites,
    ownInvite: null,
    createdAt: now - 25 * DAY,
    updatedAt: now - 2 * HOUR,
    latencyMs: 52,
    vlan: (() => {
      const room = mkVLANRoom(5, NET_GUEST, '星露谷房间', '10.46.0.0/24', '10.46.0.10', '10.46.0.20', '10.46.0.100', '10.46.0.110', now - 6 * DAY);
      const leases = [
        mkVLANLease(room, 'host', '', '10.46.0.10', 'auto', now - DAY),
        mkVLANLease(room, 'member', huaAdmin.memberId, '10.46.0.11', 'auto', now - 12 * HOUR),
      ];
      return mkVLANStatus(NET_GUEST, [room], leases, null, false, false, now);
    })(),
  };

  const networks = [hostNetwork, adminNetwork, playerNetwork, guestNetwork];

  const logs: LogEntry[] = [
    makeLog(now - 300, 'success', hostNetwork, '你的邀请码已生成（长期有效），好友使用后将以访客身份加入'),
    makeLog(now - 600, 'warn', hostNetwork, '房主锁定：成员「阿哲」的隧道「Palworld 专用服」已被你禁用'),
    makeLog(now - 1800, 'warn', hostNetwork, '管理员「阿哲」锁定：成员「老王」的隧道「英灵神殿 · 开荒」已禁用'),
    makeLog(now - 2 * HOUR, 'info', playerNetwork, '成员「小明」改为访客：其隧道已转为访客保留（仅可删除）'),
    makeLog(now - 3 * HOUR, 'info', guestNetwork, '已加入网络「小周的星露谷牧场」，加入身份为访客'),
    makeLog(now - 4 * HOUR, 'info', adminNetwork, '已连接到中继服务器 198.51.100.24:443（演示）'),
    makeLog(now - 5 * HOUR, 'warn', playerNetwork, '玩家「小明」的邀请码将在 10 分钟后过期（演示提示）'),
    makeLog(now - 6 * HOUR, 'info', null, 'Game Link v0.2.7 已启动（演示模式，不发起真实连接）'),
  ];

  return {
    version: 2,
    seededAt: nowMs,
    preferences,
    servers,
    networks,
    logs,
    importedCodes: [],
    extensions: defaultMockExtensions(),
  };
}
