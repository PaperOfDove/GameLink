/**
 * TS Mock 适配器（v0.2 / gamelink/2 语义）：与真实 Wails 绑定（Go LiveBackend）实现相同的 `DesktopBridge` 契约。
 *
 * - 仅用于浏览器预览、独立前端开发与前端测试；不发起任何真实网络连接。
 * - 演示数据保存在 localStorage（可用 `storage: null` 关闭），首次运行由 seed 生成。
 * - 角色权限、邀请替换/撤销/失效、玩家配额、访客保留、锁定与托盘批量开关均按协议规则在 Mock 内强制执行，
 *   用于验证界面在“服务端拒绝/状态变化”时的表现；真实环境以中继服务端为准。
 */
import type {
  AboutInfo,
  Bootstrap,
  CloseBehavior,
  ConfirmServerFingerprintInput,
  CreateInviteInput,
  CreateNetworkInput,
  CreateTunnelInput,
  DeleteNetworkInput,
  DeleteServerInput,
  DeleteTunnelInput,
  DesktopBridge,
  DesktopEvent,
  DeleteVLANRoomInput,
  ExtensionCenter,
  ExtensionInfo,
  ExtensionLogEntry,
  FingerprintResult,
  HelperStatusInfo,
  ImportInviteInput,
  InviteRecord,
  KickMemberInput,
  Limits,
  LockTunnelInput,
  LogLevel,
  LeaveVLANInput,
  MemberState,
  Network,
  OwnInvite,
  Preferences,
  ProbeServerFingerprintInput,
  ResolveCloseInput,
  RevokeInviteInput,
  Role,
  RefreshVLANInput,
  SaveServerInput,
  SaveVLANRoomInput,
  ServerProfile,
  SetCloseBehaviorInput,
  SetMemberRoleInput,
  SetNetworkEnabledInput,
  SetTunnelEnabledInput,
  Tunnel,
  TrayToggleResult,
  UnlockTunnelInput,
  UpdatePreferencesInput,
  UpdateProfileInput,
  UpdateTunnelInput,
  VLANLease,
  VLANLeaseActionInput,
  VLANRoom,
  VLANStatus,
} from '../types';
import {
  PLAYER_INVITE_TTL_SECONDS,
  ROLE_ADMIN,
  ROLE_GUEST,
  ROLE_HOST,
  ROLE_PLAYER,
  isMemberRole,
} from '../types';
import {
  hostKeyHint,
  normalizeHostKey,
  normalizeServerAddress,
  validateDisplayName,
  validateTunnelForm,
} from '../../lib/validators';
import { validateNickname } from '../../lib/nickname';
import { deriveInviteStatus, formatFingerprint, ttlLabel } from '../../lib/format';
import {
  parseCanonicalIPv4,
  parseCanonicalPrivateCIDR,
  staticIPAllowed,
  validateVLANRoomDraft,
} from '../../lib/vlan';
import {
  canCreateInvite,
  canCreateTunnel,
  canDeleteTunnel,
  canKickMember,
  canLockTunnel,
  canManageRole,
  canSeeInvite,
  canUnlockLevel,
  inviteTtlAllowed,
  isOwnInviteRecord,
  isOwnTunnel,
  tunnelOwnerRole,
  type Actor,
} from '../../lib/permissions';
import { collectOwnTunnels } from '../../lib/tray';
import {
  DEMO_INVITE_CODE,
  DEMO_INVITE_NETWORK,
  MOCK_STORAGE_KEY,
  MOCK_VLAN_CAPABILITY,
  createSeedState,
  defaultMockExtensions,
  type MockExtensionsState,
  type MockState,
} from './seed';
import { randomHex, randomInt } from './random';

export { MOCK_STORAGE_KEY, DEMO_INVITE_CODE, DEMO_INVITE_NETWORK };

const MOCK_LIMITS: Limits = {
  loopbackCidr: '127.77.0.0/16',
  maxNetworks: 16,
  maxTunnelsPerNetwork: 32,
  maxMembersPerNetwork: 32,
  maxNameBytes: 96,
  maxNicknameWidth: 16,
  playerTunnelQuota: 2,
  maxInviteRecordsPerNetwork: 128,
};

/** 演示用官方清单条目（与仓库已签 extensions/manifest.json 的公开字段一致；Mock 不联网、不执行安装）。 */
const MOCK_EXTENSION_INFO: ExtensionInfo = {
  id: 'virtual-lan',
  name: '虚拟局域网',
  description: '通过 Game Link 组起 IPv4 虚拟局域网',
  version: '1.0.0',
  releaseTag: 'ext-vlan-v1.0.0',
  assetName: 'gamelink-ext-virtual-lan-1.0.0.zip',
  size: 1998714,
  sha256: 'cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3',
  minClientVersion: '0.2.5',
  minServerVersion: '0.2.5',
  platforms: ['windows'],
};

const MOCK_EXTENSION_VERSION = '1.0.0';

const VLAN_ERR = {
  unsupported: '服务端不支持或未启用虚拟局域网（VLAN）能力，请将服务端升级到 v0.2.5 或更高版本',
  roomNotFound: 'VLAN 房间不存在或已被删除',
  notJoined: '当前未加入该 VLAN 房间（没有有效租约）',
  alreadyJoined: '已在其他 VLAN 房间持有租约（同一身份全局只能加入一个房间），请先离开；或已在本房间持有不同租约',
  poolExhausted: 'VLAN 自动地址池已耗尽，没有空闲地址',
  leaseLimit: 'VLAN 房间租约数已达服务端上限',
  ipConflict: '请求的静态 IPv4 地址已被该房间的其他成员占用',
  ipNotAllowed: '请求的静态 IPv4 地址不在该房间允许的静态范围内',
  notConnected: '网络当前离线，请重新连接后再操作虚拟局域网。',
  badMode: '租约模式无效：仅支持自动分配或静态 IP。',
  staticNeedIP: '选择静态 IP 时必须填写合法的 IPv4 地址。',
} as const;

function defaultVLANForNetwork(network: Network, nowMs: number): VLANStatus {
  const connected = network.enabled && network.status === 'online';
  const canManageRooms = connected && (network.role === ROLE_HOST || network.role === ROLE_ADMIN);
  const canJoin = connected && network.role !== ROLE_GUEST;
  return {
    networkId: network.id,
    connected,
    capabilityKnown: true,
    supported: true,
    capabilities: ['vlan'],
    capability: { ...MOCK_VLAN_CAPABILITY },
    synced: connected,
    stateKnown: connected,
    active: false,
    rooms: [],
    leases: [],
    myLease: null,
    myRoom: null,
    canManageRooms,
    canJoin,
    updatedAt: Math.floor(nowMs / 1000),
  };
}

function compareLooseSemver(a: string, b: string): number {
  const pa = a.split('.').map((p) => Number(p) || 0);
  const pb = b.split('.').map((p) => Number(p) || 0);
  for (let i = 0; i < 3; i += 1) {
    const diff = (pa[i] ?? 0) - (pb[i] ?? 0);
    if (diff !== 0) return diff > 0 ? 1 : -1;
  }
  return 0;
}

export interface MockBridgeOptions {
  /** 传入 null 可禁用持久化（测试用）；省略时使用 window.localStorage。 */
  storage?: Storage | null;
  /** 模拟异步延迟（毫秒）；0 表示立即完成（测试用）。默认 220。 */
  latencyMs?: number;
  /** 可注入时钟（测试用）。 */
  now?: () => number;
}

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T;
}

function delay(ms: number): Promise<void> {
  if (ms <= 0) return Promise.resolve();
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function safeLocalStorage(): Storage | null {
  try {
    if (typeof window !== 'undefined' && window.localStorage) return window.localStorage;
  } catch {
    /* 隐私模式或受限环境：退回内存态 */
  }
  return null;
}

function browserAbout(): AboutInfo {
  const nav = typeof navigator !== 'undefined' ? navigator : undefined;
  const uaDataPlatform = (nav as (Navigator & { userAgentData?: { platform?: string } }) | undefined)?.userAgentData
    ?.platform;
  const platform = uaDataPlatform || nav?.platform || '未知平台';
  const ua = nav?.userAgent ?? '';
  const arch = /arm|aarch/i.test(ua) ? 'arm64' : /x64|win64|wow64|x86_64/i.test(ua) ? 'x64' : '未知';
  return {
    version: '0.2.6',
    channel: '开发预览 · 界面演示',
    runtime: 'browser',
    wailsVersion: '—（浏览器预览）',
    goVersion: '—',
    platform,
    arch,
    frontend: 'React 19 · Vite · TypeScript',
    storage: '浏览器 localStorage（仅演示数据）',
  };
}

function roleName(role: Role): string {
  switch (role) {
    case ROLE_HOST:
      return '房主';
    case ROLE_ADMIN:
      return '管理员';
    case ROLE_PLAYER:
      return '玩家';
    default:
      return '访客';
  }
}

function mockInviteCode(): string {
  return `GLI2-demo-${randomHex(4)}-${randomHex(4)}-${randomHex(4)}-${randomHex(4)}`;
}

function isValidCloseBehavior(value: unknown): value is CloseBehavior {
  return value === 'ask' || value === 'tray' || value === 'quit';
}

export function createMockBridge(options: MockBridgeOptions = {}): DesktopBridge {
  const now = options.now ?? (() => Date.now());
  const baseLatency = options.latencyMs ?? 220;
  const pause = (extra = 0) => delay(baseLatency > 0 ? baseLatency + extra : 0);
  const storage = 'storage' in options ? (options.storage ?? null) : safeLocalStorage();

  function loadState(): MockState | null {
    if (!storage) return null;
    try {
      const raw = storage.getItem(MOCK_STORAGE_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw) as Partial<MockState>;
      if (
        parsed.version !== 2 ||
        !Array.isArray(parsed.networks) ||
        !Array.isArray(parsed.servers) ||
        !Array.isArray(parsed.logs) ||
        !Array.isArray(parsed.importedCodes) ||
        !parsed.preferences
      ) {
        return null;
      }
      const loaded = parsed as MockState;
      if (!loaded.extensions || typeof loaded.extensions !== 'object') {
        loaded.extensions = defaultMockExtensions();
      }
      for (const network of loaded.networks) {
        if (!network.vlan) network.vlan = defaultVLANForNetwork(network, now());
      }
      return loaded;
    } catch {
      return null;
    }
  }

  let state: MockState = loadState() ?? createSeedState(now());
  if (!state.extensions) state.extensions = defaultMockExtensions();

  function persist(): void {
    if (!storage) return;
    try {
      storage.setItem(MOCK_STORAGE_KEY, JSON.stringify(state));
    } catch {
      /* 存储不可用或配额不足：保持内存态，不影响演示 */
    }
  }

  const listeners = new Set<(event: DesktopEvent) => void>();
  function emit(event: DesktopEvent): void {
    for (const listener of [...listeners]) {
      try {
        listener(event);
      } catch {
        /* 单个监听者异常不影响其它监听者 */
      }
    }
  }

  const currentMs = () => now();
  const currentSec = () => Math.floor(now() / 1000);

  function pushLog(level: LogLevel, ref: { id: string; name: string } | null, message: string): void {
    state.logs.push({
      id: `log_${randomHex(6)}`,
      ts: currentMs(),
      level,
      networkId: ref?.id ?? '',
      networkName: ref?.name ?? '系统',
      message,
    });
    if (state.logs.length > 500) state.logs.splice(0, state.logs.length - 500);
  }

  function findNetwork(networkId: string): Network {
    const network = state.networks.find((n) => n.id === networkId);
    if (!network) throw new Error('网络不存在或已被删除，请刷新后重试。');
    return network;
  }

  function requireOnline(network: Network): void {
    if (network.status !== 'online') {
      throw new Error('网络当前离线，重新连接后才能执行该操作。');
    }
  }

  function actorOf(network: Network): Actor {
    return { role: network.role, memberId: network.myMemberId };
  }

  function findMember(network: Network, memberId: string): MemberState {
    const member = network.members.find((m) => m.memberId === memberId);
    if (!member) throw new Error('成员不存在或已被移出，请刷新后重试。');
    return member;
  }

  function findTunnel(network: Network, serviceId: string): Tunnel {
    const tunnel = network.tunnels.find((t) => t.serviceId === serviceId);
    if (!tunnel) throw new Error('隧道不存在或已被删除，请刷新后重试。');
    return tunnel;
  }

  function recomputeOnline(network: Network): void {
    for (const t of network.tunnels) {
      const ownerOnline =
        t.ownerType === 'host'
          ? network.host.online
          : (network.members.find((m) => m.memberId === t.ownerId)?.online ?? false);
      t.online = ownerOnline && t.enabled && !t.lock && !t.quotaDisabled && !t.guestRetained;
    }
  }

  /** 按成员新角色重算其自有隧道标记：访客保留 / 玩家配额（最新 2 条免配额）/ 管理员无限制。 */
  function applyRoleToTunnels(network: Network, memberId: string, role: Role, nowSec: number): void {
    const own = network.tunnels.filter((t) => t.ownerType === 'member' && t.ownerId === memberId);
    if (role === ROLE_GUEST) {
      for (const t of own) {
        t.enabled = false;
        t.guestRetained = true;
        t.quotaDisabled = false;
        t.updatedAt = nowSec;
      }
    } else if (role === ROLE_PLAYER) {
      const ranked = [...own].sort((a, b) => {
        if (b.createdAt !== a.createdAt) return b.createdAt - a.createdAt;
        if (a.serviceId === b.serviceId) return 0;
        return a.serviceId < b.serviceId ? 1 : -1;
      });
      const rank = new Map(ranked.map((t, index) => [t.serviceId, index] as const));
      for (const t of own) {
        t.guestRetained = false;
        t.quotaDisabled = (rank.get(t.serviceId) ?? 0) >= 2;
        t.updatedAt = nowSec;
      }
    } else if (role === ROLE_ADMIN) {
      for (const t of own) {
        t.guestRetained = false;
        t.quotaDisabled = false;
        t.updatedAt = nowSec;
      }
    }
    recomputeOnline(network);
  }

  function invalidateOwnActiveInvites(network: Network, memberId: string, reason: InviteRecord['invalidReason'], nowSec: number): void {
    for (const rec of network.invites) {
      if (rec.inviterType === 'member' && rec.inviterId === memberId && rec.status === 'active') {
        rec.status = 'invalid';
        rec.invalidReason = reason;
        rec.invalidatedAt = nowSec;
      }
    }
    if (network.myMemberId === memberId) network.ownInvite = null;
  }

  function trimInviteHistory(network: Network): void {
    while (network.invites.length > MOCK_LIMITS.maxInviteRecordsPerNetwork) {
      let oldestIndex = -1;
      for (let i = 0; i < network.invites.length; i += 1) {
        const rec = network.invites[i]!;
        if (rec.status === 'active') continue;
        if (oldestIndex < 0) {
          oldestIndex = i;
          continue;
        }
        const best = network.invites[oldestIndex]!;
        if (rec.createdAt < best.createdAt || (rec.createdAt === best.createdAt && rec.inviteId < best.inviteId)) {
          oldestIndex = i;
        }
      }
      if (oldestIndex < 0) break;
      network.invites.splice(oldestIndex, 1);
    }
  }

  /** 为自己（当前身份）创建/替换 active 邀请记录并更新本地明文 ownInvite。 */
  function createInviteRecord(network: Network, ttlSeconds: number): OwnInvite {
    const nowSec = currentSec();
    const actor = actorOf(network);
    for (const rec of network.invites) {
      if (isOwnInviteRecord(actor, rec) && rec.status === 'active') {
        rec.status = 'replaced';
        rec.invalidReason = 'replaced';
        rec.invalidatedAt = nowSec;
      }
    }
    const ttl = actor.role === ROLE_PLAYER ? PLAYER_INVITE_TTL_SECONDS : ttlSeconds;
    const record: InviteRecord = {
      inviteId: randomHex(16),
      inviterType: actor.role === ROLE_HOST ? 'host' : 'member',
      inviterId: actor.role === ROLE_HOST ? '' : actor.memberId,
      inviterRole: actor.role,
      ttlSeconds: ttl,
      expiresAt: ttl === 0 ? 0 : nowSec + ttl,
      createdAt: nowSec,
      status: 'active',
    };
    network.invites.push(record);
    trimInviteHistory(network);
    const own: OwnInvite = {
      inviteId: record.inviteId,
      code: mockInviteCode(),
      ttlSeconds: ttl,
      expiresAt: record.expiresAt,
      createdAt: record.createdAt,
    };
    network.ownInvite = own;
    return own;
  }

  function deriveRecord(rec: InviteRecord): InviteRecord {
    const derived = deriveInviteStatus(rec, currentMs());
    if (derived.status === rec.status) return { ...rec };
    return { ...rec, status: derived.status, invalidReason: derived.invalidReason, invalidatedAt: rec.expiresAt };
  }

  /* ------------------------------ v0.2.5 Mock：虚拟局域网（房间/租约） ------------------------------ */

  function ownLeaseOf(network: Network, v: VLANStatus): VLANLease | undefined {
    if (network.role === ROLE_HOST) {
      return v.leases.find((l) => l.ownerType === 'host' && l.roomId === v.myLease?.roomId);
    }
    if (!network.myMemberId) return undefined;
    return v.leases.find((l) => l.ownerType === 'member' && l.ownerId === network.myMemberId);
  }

  /** 重算 VLAN 派生标志（连接/角色/租约变化后调用；保留离线缓存的房间与租约供展示）。 */
  function recomputeVLAN(network: Network): VLANStatus {
    if (!network.vlan) network.vlan = defaultVLANForNetwork(network, currentMs());
    const v = network.vlan;
    const connected = network.enabled && network.status === 'online';
    v.connected = connected;
    v.capabilityKnown = true;
    v.synced = connected && v.supported;
    v.canManageRooms = connected && v.supported && (network.role === ROLE_HOST || network.role === ROLE_ADMIN);
    v.canJoin = connected && v.supported && network.role !== ROLE_GUEST;
    if (!v.supported) {
      v.canManageRooms = false;
      v.canJoin = false;
    }
    if (network.role === ROLE_GUEST && v.myLease) {
      const roomId = v.myLease.roomId;
      v.leases = v.leases.filter((l) => !(l.roomId === roomId && l.ownerType === v.myLease!.ownerType && l.ownerId === v.myLease!.ownerId));
      v.myLease = null;
      v.myRoom = null;
    }
    if (v.myLease) {
      const own = v.leases.find(
        (l) => l.roomId === v.myLease!.roomId && l.ownerType === v.myLease!.ownerType && l.ownerId === v.myLease!.ownerId,
      );
      if (own) {
        v.myLease = { ...own };
        v.myRoom = v.rooms.find((r) => r.roomId === own.roomId) ?? null;
      } else {
        v.myLease = null;
        v.myRoom = null;
      }
    } else {
      v.myRoom = null;
    }
    v.active = Boolean(connected && v.supported && v.synced && v.myLease && v.myRoom && network.role !== ROLE_GUEST);
    v.updatedAt = Math.floor(currentMs() / 1000);
    return v;
  }

  /** 角色降为访客/被移出时清理其持有的租约（含离线保留）。 */
  function removeMemberLeases(network: Network, memberId: string): void {
    const v = recomputeVLAN(network);
    const before = v.leases.length;
    v.leases = v.leases.filter((l) => !(l.ownerType === 'member' && l.ownerId === memberId));
    if (v.leases.length !== before) {
      const remaining = new Set(v.leases.map((l) => `${l.roomId}:${l.ownerType}:${l.ownerId}`));
      if (v.myLease && !remaining.has(`${v.myLease.roomId}:${v.myLease.ownerType}:${v.myLease.ownerId}`)) {
        v.myLease = null;
        v.myRoom = null;
      }
    }
    recomputeVLAN(network);
  }

  function vlanForAction(networkId: string): { network: Network; v: VLANStatus } {
    const network = findNetwork(networkId);
    const v = recomputeVLAN(network);
    if (!v.supported) throw new Error(VLAN_ERR.unsupported);
    if (!v.connected) throw new Error(VLAN_ERR.notConnected);
    return { network, v };
  }

  function findVLANRoom(v: VLANStatus, roomId: string): VLANRoom {
    const room = v.rooms.find((r) => r.roomId === roomId);
    if (!room) throw new Error(VLAN_ERR.roomNotFound);
    return room;
  }

  function roomDraft(input: SaveVLANRoomInput) {
    return {
      name: input.name ?? '',
      subnet: input.subnet ?? '',
      poolStart: input.poolStart ?? '',
      poolEnd: input.poolEnd ?? '',
      staticStart: input.staticStart ?? '',
      staticEnd: input.staticEnd ?? '',
    };
  }

  function normalizeLeaseChoice(modeInput: string, ipInput: string | undefined): { mode: 'auto' | 'static'; ip: string } {
    const mode = modeInput;
    const ip = (ipInput ?? '').trim();
    if (mode !== 'auto' && mode !== 'static') throw new Error(VLAN_ERR.badMode);
    if (mode === 'auto') {
      if (ip !== '') throw new Error('请求参数不合法：自动分配时不能指定静态 IP。');
      return { mode, ip: '' };
    }
    if (parseCanonicalIPv4(ip) === null) throw new Error(VLAN_ERR.staticNeedIP);
    return { mode, ip };
  }

  function firstFreePoolIP(room: VLANRoom, v: VLANStatus): string | null {
    const start = parseCanonicalIPv4(room.poolStart);
    const end = parseCanonicalIPv4(room.poolEnd);
    if (start === null || end === null) return null;
    const used = new Set(
      v.leases.filter((l) => l.roomId === room.roomId).map((l) => parseCanonicalIPv4(l.ip)).filter((n): n is number => n !== null),
    );
    for (let n = start; n <= end; n += 1) {
      if (!used.has(n)) return `${(n >>> 24) & 0xff}.${(n >>> 16) & 0xff}.${(n >>> 8) & 0xff}.${n & 0xff}`;
    }
    return null;
  }

  function guessLeaseOwnerIP(room: VLANRoom, v: VLANStatus, mode: 'auto' | 'static', requested: string): string {
    if (mode === 'static') {
      if (!staticIPAllowed(room, requested)) throw new Error(VLAN_ERR.ipNotAllowed);
      if (v.leases.some((l) => l.roomId === room.roomId && l.ip === requested)) throw new Error(VLAN_ERR.ipConflict);
      return requested;
    }
    const free = firstFreePoolIP(room, v);
    if (!free) throw new Error(VLAN_ERR.poolExhausted);
    return free;
  }

  /* ------------------------------ v0.2.5 Mock：扩展管理（不联网、不执行真实 helper） ------------------------------ */

  const extState = (): MockExtensionsState => {
    if (!state.extensions) state.extensions = defaultMockExtensions();
    return state.extensions;
  };

  function addExtLog(level: ExtensionLogEntry['level'], source: ExtensionLogEntry['source'], message: string): void {
    const ext = extState();
    ext.logs.push({ id: `extlog_${randomHex(6)}`, ts: currentMs(), level, source, message });
    if (ext.logs.length > 300) ext.logs.splice(0, ext.logs.length - 300);
  }

  function mockServerSupport(): ExtensionCenter['serverSupport'] {
    let supported = false;
    let unsupported = false;
    for (const network of state.networks) {
      const v = recomputeVLAN(network);
      if (!v.connected) continue;
      if (v.supported) supported = true;
      else if (v.capabilityKnown || v.stateKnown) unsupported = true;
    }
    return supported ? 'supported' : unsupported ? 'unsupported' : 'unknown';
  }

  function mockActiveLeaseNetwork(): Network | null {
    for (const network of state.networks) {
      const v = recomputeVLAN(network);
      if (v.active && v.myLease && v.myRoom) return network;
    }
    return null;
  }

  function mockExtensionCenter(): ExtensionCenter {
    const ext = extState();
    const installed = ext.installedVersion ?? '';
    const entry = ext.manifestStatus === 'ok' ? { ...MOCK_EXTENSION_INFO, platforms: [...MOCK_EXTENSION_INFO.platforms] } : null;
    const serverSupport = mockServerSupport();
    const enabled = ext.enabled && installed !== '';
    const serviceInstalled = ext.serviceInstalled && installed !== '';
    const updateAvailable = Boolean(installed && entry && compareLooseSemver(MOCK_EXTENSION_VERSION, installed) > 0);
    const activeNet = mockActiveLeaseNetwork();
    const v = activeNet ? recomputeVLAN(activeNet) : null;
    const running = enabled && serviceInstalled && !ext.helperError && v?.active === true && v.myLease != null && v.myRoom != null;
    const bits = v?.myRoom ? (parseCanonicalPrivateCIDR(v.myRoom.subnet)?.bits ?? 24) : 0;
    const helper: HelperStatusInfo = {
      supported: true,
      serviceInstalled,
      ...(serviceInstalled ? { serviceVersion: installed } : {}),
      connected: running,
      state: ext.helperError ? 'error' : running ? 'enabled' : 'disabled',
      discoveryFirewall: running,
      firewallRules: running ? 4 : 0,
      packetStats: { fromTunPackets: 0, fromTunBytes: 0, toTunPackets: 0, toTunBytes: 0, droppedPackets: 0 },
      ...(running && v?.myLease && v.myRoom
        ? {
            adapterName: 'GameLink VLAN',
            ip: v.myLease.ip,
            prefixLen: bits,
            subnet: v.myRoom.subnet,
            mtu: v.capability?.mtu ?? 1400,
            updatedAt: Math.floor(currentMs() / 1000),
          }
        : {}),
      ...(ext.helperError ? { lastError: ext.helperError } : {}),
    };
    return {
      platformSupported: true,
      platform: 'windows',
      clientVersion: '0.2.6',
      manifestStatus: ext.manifestStatus,
      ...(ext.manifestCheckedAt ? { manifestCheckedAt: ext.manifestCheckedAt } : {}),
      ...(ext.manifestError ? { manifestError: ext.manifestError } : {}),
      extension: entry,
      ...(installed ? { installedVersion: installed, installedAt: ext.installedAt ?? 0 } : {}),
      enabled,
      updateAvailable,
      serverSupport,
      busy: false,
      stage: ext.stage,
      ...(ext.stageMessage ? { stageMessage: ext.stageMessage } : {}),
      progressReceived: ext.progressReceived ?? 0,
      progressTotal: ext.progressTotal ?? 0,
      helper,
      ...(ext.lastError ? { lastError: ext.lastError } : {}),
      logs: clone(ext.logs),
    };
  }

  /** 生成给前端的网络视图：派生过期状态、按权限过滤邀请列表、清理失效的 ownInvite 明文。 */
  function networkView(raw: Network): Network {
    recomputeVLAN(raw);
    const n = clone(raw);
    if (n.ownInvite) {
      const rec = raw.invites.find((r) => r.inviteId === n.ownInvite!.inviteId);
      const own = rec ? isOwnInviteRecord(actorOf(raw), rec) : false;
      const active = rec ? deriveRecord(rec).status === 'active' : false;
      if (!rec || !own || !active) {
        raw.ownInvite = null;
        n.ownInvite = null;
      }
    }
    const actor = actorOf(n);
    n.invites = raw.invites
      .map(deriveRecord)
      .filter((rec) => canSeeInvite(actor, rec, n.members))
      .sort((a, b) => (a.createdAt !== b.createdAt ? a.createdAt - b.createdAt : a.inviteId < b.inviteId ? -1 : 1));
    return n;
  }

  function allocateLoopback(): string {
    const used = new Set(state.networks.map((n) => n.loopbackIp));
    for (let third = 10; third <= 254; third += 1) {
      for (let host = 1; host <= 254; host += 1) {
        const ip = `127.77.${third}.${host}`;
        if (!used.has(ip)) return ip;
      }
    }
    throw new Error('回环地址池已用尽（127.77.0.0/16）。');
  }

  function buildDemoHint(): Bootstrap['demo'] {
    if (state.importedCodes.includes(DEMO_INVITE_CODE)) return null;
    return { inviteCode: DEMO_INVITE_CODE, networkName: DEMO_INVITE_NETWORK };
  }

  function snapshot(): Bootstrap {
    return {
      mode: 'mock',
      about: browserAbout(),
      limits: { ...MOCK_LIMITS },
      preferences: clone(state.preferences),
      servers: clone(state.servers),
      networks: state.networks.map(networkView),
      logs: clone(state.logs),
      demo: buildDemoHint(),
      extensions: mockExtensionCenter(),
    };
  }

  const serverRefs = (serverId: string) => state.networks.filter((n) => n.role === ROLE_HOST && n.serverId === serverId);

  const bridge: DesktopBridge = {
    kind: 'mock',

    async getBootstrap(): Promise<Bootstrap> {
      await pause();
      return snapshot();
    },

    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },

    previewClose() {
      // 与桌面壳 OnBeforeClose 的分支一致：仅“每次询问”弹出询问框；托盘/退出偏好直接按偏好处理。
      const behavior = state.preferences.closeBehavior;
      if (behavior === 'ask') {
        emit({ type: 'close-requested' });
      } else if (behavior === 'tray') {
        emit({ type: 'toast', level: 'info', message: '已按偏好最小化到托盘：窗口隐藏，连接与隧道保持运行（演示环境窗口不会真的隐藏）' });
      } else {
        emit({ type: 'toast', level: 'info', message: '已按偏好关闭客户端：断开全部连接并停止本地转发（演示环境不会真正退出）' });
      }
    },

    /* ------------------------------ 全局资料与关闭偏好 ------------------------------ */

    async updateProfile(input: UpdateProfileInput): Promise<Preferences> {
      await pause();
      const check = validateNickname(input.nickname ?? '');
      if (check.error) throw new Error(check.error);
      const nickname = check.normalized;
      state.preferences.nickname = nickname;
      for (const network of state.networks) {
        if (network.role === ROLE_HOST) {
          network.host.nickname = nickname || undefined;
        } else {
          const me = network.members.find((m) => m.memberId === network.myMemberId);
          if (me) me.nickname = nickname || undefined;
        }
      }
      pushLog(
        'info',
        null,
        nickname ? `已更新全局昵称「${nickname}」，并同步到 ${state.networks.length} 个网络` : '已清空全局昵称，将回退显示自动设备名',
      );
      persist();
      return clone(state.preferences);
    },

    async updatePreferences(input: UpdatePreferencesInput): Promise<Preferences> {
      await pause();
      if (input.autoConnect !== undefined) {
        state.preferences.autoConnect = Boolean(input.autoConnect);
        pushLog('info', null, state.preferences.autoConnect ? '已开启：启动时自动连接已启用的网络' : '已关闭：启动时不再自动连接网络');
      }
      persist();
      return clone(state.preferences);
    },

    async setCloseBehavior(input: SetCloseBehaviorInput): Promise<Preferences> {
      await pause();
      if (!isValidCloseBehavior(input.closeBehavior)) throw new Error('关闭行为选项无效。');
      state.preferences.closeBehavior = input.closeBehavior;
      persist();
      return clone(state.preferences);
    },

    async resolveClose(input: ResolveCloseInput): Promise<Preferences> {
      await pause(60);
      if (input.action !== 'tray' && input.action !== 'quit') throw new Error('关闭操作无效。');
      if (input.remember) {
        state.preferences.closeBehavior = input.action === 'tray' ? 'tray' : 'quit';
      }
      persist();
      return clone(state.preferences);
    },

    /* ------------------------------ 网络 ------------------------------ */

    async createNetwork(input: CreateNetworkInput): Promise<Network> {
      await pause();
      const name = (input.name ?? '').trim();
      const nameError = validateDisplayName(name, '网络名称', MOCK_LIMITS.maxNameBytes);
      if (nameError) throw new Error(nameError);
      if (state.networks.filter((n) => n.role === ROLE_HOST).length >= MOCK_LIMITS.maxNetworks) {
        throw new Error(`已达到可创建网络数量上限（${MOCK_LIMITS.maxNetworks} 个）。`);
      }
      const server = state.servers.find((s) => s.id === input.serverId);
      if (!server) throw new Error('所选的中继服务器不存在，请先在「设置」中添加服务器。');
      if (!server.fingerprintPinned || !server.fingerprint) {
        throw new Error('该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。');
      }
      const ttl = input.inviteTtlSeconds;
      if (!inviteTtlAllowed(ROLE_HOST, ttl)) {
        throw new Error('邀请码有效期无效：房主仅可选 1 日、3 日、7 日或长期。');
      }
      const nowSec = currentSec();
      const network: Network = {
        id: randomHex(16),
        name,
        role: ROLE_HOST,
        myMemberId: '',
        serverId: server.id,
        serverAddress: server.address,
        serverName: server.name || server.address,
        loopbackIp: allocateLoopback(),
        enabled: true,
        status: 'online',
        statusMessage: '',
        revision: 1,
        host: {
          deviceName: state.preferences.deviceName,
          ...(state.preferences.nickname ? { nickname: state.preferences.nickname } : {}),
          online: true,
          lastSeenAt: nowSec,
        },
        members: [],
        tunnels: [],
        invites: [],
        ownInvite: null,
        createdAt: nowSec,
        updatedAt: nowSec,
        latencyMs: randomInt(18, 42),
      };
      network.vlan = defaultVLANForNetwork(network, currentMs());
      state.networks.push(network);
      pushLog('info', network, `正在连接中继服务器 ${server.address}（演示）`);
      pushLog('success', network, `网络「${name}」已创建并持久保存在中继（演示）`);
      const own = createInviteRecord(network, ttl);
      pushLog('info', network, `已生成你的首枚邀请码（有效期：${ttlLabel(own.ttlSeconds)}），好友使用后将以访客身份加入`);
      persist();
      return networkView(network);
    },

    async deleteNetwork(input: DeleteNetworkInput): Promise<void> {
      await pause();
      const network = findNetwork(input.networkId);
      if (network.role !== ROLE_HOST) throw new Error('只有房主可以删除网络。');
      const index = state.networks.indexOf(network);
      state.networks.splice(index, 1);
      pushLog('warn', null, `已删除网络「${network.name}」：全部成员、隧道、邀请记录与封禁指纹已清除（演示）`);
      persist();
    },

    async setNetworkEnabled(input: SetNetworkEnabledInput): Promise<Network> {
      await pause(120);
      const n = findNetwork(input.networkId);
      if (input.enabled) {
        if (n.enabled && n.status === 'online') return networkView(n);
        n.enabled = true;
        n.status = 'online';
        n.statusMessage = '';
        n.latencyMs = randomInt(18, 44);
        if (n.role === ROLE_HOST) {
          n.host.online = true;
          n.host.lastSeenAt = currentSec();
        } else {
          const me = n.members.find((m) => m.memberId === n.myMemberId);
          if (me) {
            me.online = true;
            me.lastSeenAt = currentSec();
          }
        }
        recomputeOnline(n);
        pushLog('success', n, `已开启「${n.name}」，连接已恢复（演示）`);
      } else {
        if (!n.enabled && n.status === 'offline') return networkView(n);
        n.enabled = false;
        n.status = 'offline';
        n.statusMessage = '';
        n.latencyMs = null;
        if (n.role === ROLE_HOST) {
          n.host.online = false;
          pushLog('info', n, `已停止「${n.name}」：房主离线，网络仍持久保留，成员连接不受影响`);
        } else {
          const me = n.members.find((m) => m.memberId === n.myMemberId);
          if (me) me.online = false;
          pushLog('info', n, `已断开「${n.name}」：本机回环转发与自有隧道已停止`);
        }
        recomputeOnline(n);
      }
      n.revision += 1;
      n.updatedAt = currentSec();
      recomputeVLAN(n);
      persist();
      return networkView(n);
    },

    async importInvite(input: ImportInviteInput): Promise<Network> {
      await pause(100);
      const code = (input.code ?? '').trim();
      if (!code) throw new Error('请粘贴邀请码。');
      if (/^GLI1-/i.test(code) || /^GLI1/i.test(code)) {
        throw new Error('旧版邀请码（GLI1）不兼容 v0.2.6，请向房主索取新的 GLI2 邀请码。');
      }
      if (!/^GLI2-[A-Za-z0-9-]{8,}$/.test(code)) {
        throw new Error('邀请码格式不正确：应为以 GLI2- 开头的完整邀请码，请确认已完整复制。');
      }
      if (state.importedCodes.includes(code)) {
        throw new Error('你已经加入过该邀请码对应的网络，无需重复导入。');
      }
      const nowSec = currentSec();
      const isDemo = code === DEMO_INVITE_CODE;
      const hostTunnel: Tunnel = {
        serviceId: randomHex(8),
        name: isDemo ? '英灵神殿 · 开荒局' : '演示服务',
        protocol: 'tcp',
        localPort: isDemo ? 2456 : 25565,
        externalPort: isDemo ? 2456 : 25565,
        ownerType: 'host',
        ownerId: '',
        enabled: true,
        lock: null,
        quotaDisabled: false,
        guestRetained: false,
        online: true,
        createdAt: nowSec - 3600,
        updatedAt: nowSec - 3600,
      };
      const network: Network = {
        id: randomHex(16),
        name: isDemo ? DEMO_INVITE_NETWORK : '新加入的联机小屋',
        role: ROLE_GUEST,
        myMemberId: randomHex(16),
        serverId: '',
        serverAddress: isDemo ? '198.51.100.88:443' : '198.51.100.10:443',
        serverName: isDemo ? '老王的中继 · 示例' : '演示中继 · 示例',
        loopbackIp: allocateLoopback(),
        enabled: true,
        status: 'online',
        statusMessage: '',
        revision: 2,
        host: {
          deviceName: isDemo ? 'WANG-LAO-PC' : 'DEMO-HOST-PC',
          nickname: isDemo ? '老王' : '演示房主',
          online: true,
          lastSeenAt: nowSec,
        },
        members: [],
        tunnels: [hostTunnel],
        invites: [],
        ownInvite: null,
        createdAt: nowSec,
        updatedAt: nowSec,
        latencyMs: randomInt(20, 48),
      };
      network.vlan = defaultVLANForNetwork(network, currentMs());
      const me: MemberState = {
        memberId: network.myMemberId,
        role: ROLE_GUEST,
        deviceName: state.preferences.deviceName,
        ...(state.preferences.nickname ? { nickname: state.preferences.nickname } : {}),
        online: true,
        joinedAt: nowSec,
        lastSeenAt: nowSec,
      };
      network.members.push(me);
      state.networks.push(network);
      state.importedCodes.push(code);
      pushLog('info', network, `正在使用邀请码加入网络「${network.name}」…（演示）`);
      pushLog('success', network, `已加入网络「${network.name}」，加入身份为访客；可由房主或管理员调整角色`);
      pushLog('info', network, `回环转发已就绪：${network.loopbackIp}:${hostTunnel.externalPort} → ${hostTunnel.name}`);
      persist();
      return networkView(network);
    },

    /* ------------------------------ 成员管理 ------------------------------ */

    async setMemberRole(input: SetMemberRoleInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const member = findMember(n, input.memberId);
      const newRole = input.role as Role;
      if (!isMemberRole(newRole)) throw new Error('目标角色无效：成员只能设为管理员、玩家或访客。');
      const actor = actorOf(n);
      if (!canManageRole(actor.role, member.role, newRole)) {
        throw new Error(
          actor.role === ROLE_ADMIN
            ? '管理员只能调整玩家 ↔ 访客，不能管理管理员或房主，也不能授予管理员。'
            : '没有权限进行该角色变更。',
        );
      }
      if (member.role === newRole) return networkView(n);
      const nowSec = currentSec();
      const oldRole = member.role;
      member.role = newRole as MemberState['role'];
      member.lastSeenAt = nowSec;
      invalidateOwnActiveInvites(n, member.memberId, 'role_changed', nowSec);
      applyRoleToTunnels(n, member.memberId, newRole, nowSec);
      if (newRole === ROLE_GUEST) removeMemberLeases(n, member.memberId);
      else recomputeVLAN(n);
      n.revision += 1;
      n.updatedAt = nowSec;
      const display = member.nickname || member.deviceName;
      pushLog('info', n, `已将成员「${display}」的角色由「${roleName(oldRole)}」调整为「${roleName(newRole)}」`);
      persist();
      return networkView(n);
    },

    async kickMember(input: KickMemberInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const member = findMember(n, input.memberId);
      const actor = actorOf(n);
      if (!canKickMember(actor.role, member.role)) {
        throw new Error('没有权限移出该成员：管理员只能移出玩家或访客，不能移出管理员或房主。');
      }
      const nowSec = currentSec();
      const display = member.nickname || member.deviceName;
      n.members = n.members.filter((m) => m.memberId !== member.memberId);
      n.tunnels = n.tunnels.filter((t) => !(t.ownerType === 'member' && t.ownerId === member.memberId));
      invalidateOwnActiveInvites(n, member.memberId, 'inviter_removed', nowSec);
      for (const t of n.tunnels) {
        if (t.ownerType === 'member' && t.ownerId === member.memberId) continue;
        // 只重算可路由状态；其它成员的配额标记不因踢出变化
      }
      recomputeOnline(n);
      removeMemberLeases(n, member.memberId);
      n.revision += 1;
      n.updatedAt = nowSec;
      pushLog('warn', n, `已将成员「${display}」移出网络：永久拉黑该设备指纹、删除其全部隧道，并作废其邀请码`);
      persist();
      return networkView(n);
    },

    /* ------------------------------ 邀请码 ------------------------------ */

    async createInvite(input: CreateInviteInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const role = n.role;
      if (!canCreateInvite(role)) throw new Error('当前身份为访客，不能创建或分享邀请码。');
      if (role === ROLE_PLAYER) {
        if (input.ttlSeconds !== PLAYER_INVITE_TTL_SECONDS) {
          throw new Error('玩家的邀请码固定为 10 分钟（600 秒）有效，不能修改时长，只可刷新或更换。');
        }
      } else if (!inviteTtlAllowed(role, input.ttlSeconds)) {
        throw new Error('邀请码有效期无效：房主/管理员仅可选 1 日、3 日、7 日或长期。');
      }
      const own = createInviteRecord(n, input.ttlSeconds);
      pushLog(
        'info',
        n,
        `已生成新的邀请码（有效期：${ttlLabel(own.ttlSeconds)}）；此前你分享的邀请码已失效，新人加入一律为访客`,
      );
      persist();
      return networkView(n);
    },

    async revokeInvite(input: RevokeInviteInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const rec = n.invites.find((r) => r.inviteId === input.inviteId);
      if (!rec) throw new Error('邀请记录不存在，或不在你的可见范围内。');
      const actor = actorOf(n);
      if (!canSeeInvite(actor, rec, n.members)) throw new Error('没有权限撤销该邀请码。');
      const derived = deriveRecord(rec);
      if (derived.status !== 'active') {
        throw new Error('该邀请已失效、被替换、被撤销或已过期，不能再次撤销。');
      }
      const nowSec = currentSec();
      rec.status = 'revoked';
      rec.invalidReason = 'revoked';
      rec.invalidatedAt = nowSec;
      if (n.ownInvite?.inviteId === rec.inviteId) n.ownInvite = null;
      pushLog('info', n, '已撤销一枚邀请码，该邀请码立即失效（已加入的成员不受影响）');
      persist();
      return networkView(n);
    },

    /* ------------------------------ 隧道 ------------------------------ */

    async createTunnel(input: CreateTunnelInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const actor = actorOf(n);
      if (!canCreateTunnel(actor.role)) throw new Error('访客不能创建隧道，只能访问在线隧道。');
      const result = validateTunnelForm(
        { name: input.name, protocol: input.protocol, localPort: String(input.localPort ?? ''), externalPort: String(input.externalPort ?? '') },
        {
          tunnels: n.tunnels,
          maxTunnels: MOCK_LIMITS.maxTunnelsPerNetwork,
          playerQuota: MOCK_LIMITS.playerTunnelQuota,
          actorRole: actor.role,
          actorMemberId: actor.memberId,
        },
      );
      if (!result.params) {
        throw new Error(result.errors.quota ?? result.errors.limit ?? result.errors.externalPort ?? result.errors.name ?? result.errors.localPort ?? result.errors.protocol ?? '隧道参数无效。');
      }
      const nowSec = currentSec();
      let serviceId = randomHex(8);
      while (n.tunnels.some((t) => t.serviceId === serviceId)) serviceId = randomHex(8);
      const p = result.params;
      const tunnel: Tunnel = {
        serviceId,
        name: p.name,
        protocol: p.protocol,
        localPort: p.localPort,
        externalPort: p.externalPort,
        ownerType: actor.role === ROLE_HOST ? 'host' : 'member',
        ownerId: actor.role === ROLE_HOST ? '' : actor.memberId,
        enabled: true,
        lock: null,
        quotaDisabled: false,
        guestRetained: false,
        online: true,
        createdAt: nowSec,
        updatedAt: nowSec,
      };
      n.tunnels.push(tunnel);
      n.tunnels.sort((a, b) => (a.serviceId < b.serviceId ? -1 : 1));
      n.revision += 1;
      n.updatedAt = nowSec;
      pushLog('info', n, `已添加隧道「${tunnel.name}」（${p.protocol.toUpperCase()} 本机 127.0.0.1:${p.localPort} → 对外 :${p.externalPort}）`);
      persist();
      return networkView(n);
    },

    async updateTunnel(input: UpdateTunnelInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const tunnel = findTunnel(n, input.serviceId);
      const actor = actorOf(n);
      if (!isOwnTunnel(actor, tunnel)) throw new Error('只能修改自己创建的隧道参数。');
      if (actor.role === ROLE_GUEST || tunnel.guestRetained) {
        throw new Error('访客保留的隧道仅可删除，不能修改参数。');
      }
      const result = validateTunnelForm(
        { name: input.name, protocol: input.protocol, localPort: String(input.localPort ?? ''), externalPort: String(input.externalPort ?? '') },
        {
          tunnels: n.tunnels,
          maxTunnels: MOCK_LIMITS.maxTunnelsPerNetwork,
          playerQuota: MOCK_LIMITS.playerTunnelQuota,
          actorRole: actor.role,
          actorMemberId: actor.memberId,
          editingServiceId: tunnel.serviceId,
        },
      );
      if (!result.params) {
        throw new Error(result.errors.externalPort ?? result.errors.name ?? result.errors.localPort ?? result.errors.protocol ?? '隧道参数无效。');
      }
      const p = result.params;
      const unchanged =
        tunnel.name === p.name &&
        tunnel.protocol === p.protocol &&
        tunnel.localPort === p.localPort &&
        tunnel.externalPort === p.externalPort;
      if (unchanged) return networkView(n);
      tunnel.name = p.name;
      tunnel.protocol = p.protocol;
      tunnel.localPort = p.localPort;
      tunnel.externalPort = p.externalPort;
      tunnel.updatedAt = currentSec();
      recomputeOnline(n);
      n.revision += 1;
      n.updatedAt = currentSec();
      pushLog('info', n, `已更新隧道「${tunnel.name}」的参数；此前建立的连接会被重置`);
      persist();
      return networkView(n);
    },

    async setTunnelEnabled(input: SetTunnelEnabledInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const tunnel = findTunnel(n, input.serviceId);
      const actor = actorOf(n);
      if (!isOwnTunnel(actor, tunnel)) throw new Error('只能启用或停用自己创建的隧道；他人的隧道只能按其权限锁定或删除。');
      if (actor.role === ROLE_GUEST || tunnel.guestRetained) {
        throw new Error('访客保留的隧道仅可删除，不能启用或停用。');
      }
      if (input.enabled) {
        if (tunnel.lock) throw new Error('该隧道已被管理员或房主锁定，不能启用（被锁定的隧道仍可停用）。');
        if (tunnel.quotaDisabled) {
          throw new Error('玩家每人最多保留 2 条隧道：超出配额的隧道已被禁用，不能启用（请先删除其他隧道或请房主调整角色）。');
        }
        if (tunnel.enabled) return networkView(n);
        tunnel.enabled = true;
      } else {
        if (!tunnel.enabled) return networkView(n);
        tunnel.enabled = false;
      }
      tunnel.updatedAt = currentSec();
      recomputeOnline(n);
      n.revision += 1;
      n.updatedAt = currentSec();
      pushLog('info', n, `${input.enabled ? '已启用' : '已停用'}隧道「${tunnel.name}」`);
      persist();
      return networkView(n);
    },

    async deleteTunnel(input: DeleteTunnelInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const tunnel = findTunnel(n, input.serviceId);
      const actor = actorOf(n);
      const isOwn = isOwnTunnel(actor, tunnel);
      const ownerRole = tunnelOwnerRole(tunnel, n.members);
      if (!canDeleteTunnel(actor.role, isOwn, ownerRole)) {
        throw new Error('没有权限删除该隧道：管理员只能删除玩家或访客拥有的隧道，不能删除其他管理员或房主的隧道。');
      }
      n.tunnels = n.tunnels.filter((t) => t.serviceId !== tunnel.serviceId);
      if (tunnel.ownerType === 'member') {
        const owner = n.members.find((m) => m.memberId === tunnel.ownerId);
        if (owner) applyRoleToTunnels(n, owner.memberId, owner.role, currentSec());
        else recomputeOnline(n);
      } else {
        recomputeOnline(n);
      }
      n.revision += 1;
      n.updatedAt = currentSec();
      pushLog('warn', n, `已删除隧道「${tunnel.name}」（${tunnel.protocol.toUpperCase()} 对外 :${tunnel.externalPort}）`);
      persist();
      return networkView(n);
    },

    async lockTunnel(input: LockTunnelInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const tunnel = findTunnel(n, input.serviceId);
      const actor = actorOf(n);
      if (actor.role !== ROLE_HOST && actor.role !== ROLE_ADMIN) throw new Error('只有房主或管理员可以锁定他人的隧道。');
      const isOwn = isOwnTunnel(actor, tunnel);
      if (isOwn) throw new Error('不能锁定自己的隧道，请使用启用/停用开关。');
      const ownerRole = tunnelOwnerRole(tunnel, n.members);
      if (!canLockTunnel(actor.role, ownerRole, false)) {
        throw new Error(
          actor.role === ROLE_ADMIN
            ? '没有权限锁定该隧道：管理员只能锁定玩家拥有的隧道。'
            : '没有权限锁定该隧道：房主只能锁定管理员或玩家拥有的隧道，访客保留隧道请直接删除。',
        );
      }
      const nowSec = currentSec();
      const existing = tunnel.lock;
      if (existing) {
        if (existing.level === 'host') {
          if (actor.role === ROLE_ADMIN) throw new Error('该隧道已被房主锁定，管理员不能覆盖或升级房主锁。');
          return networkView(n);
        }
        // 既有管理员级锁
        if (actor.role === ROLE_ADMIN) return networkView(n);
        tunnel.lock = { level: 'host', actorId: '', actorRole: ROLE_HOST, lockedAt: nowSec };
      } else {
        tunnel.lock =
          actor.role === ROLE_HOST
            ? { level: 'host', actorId: '', actorRole: ROLE_HOST, lockedAt: nowSec }
            : { level: 'admin', actorId: actor.memberId, actorRole: ROLE_ADMIN, lockedAt: nowSec };
      }
      tunnel.updatedAt = nowSec;
      recomputeOnline(n);
      n.revision += 1;
      n.updatedAt = nowSec;
      pushLog('warn', n, `${actor.role === ROLE_HOST ? '房主' : '管理员'}锁定：隧道「${tunnel.name}」已被禁用（${tunnel.lock?.level === 'host' ? '房主级锁，仅房主可解' : '管理员级锁'}）`);
      persist();
      return networkView(n);
    },

    async unlockTunnel(input: UnlockTunnelInput): Promise<Network> {
      await pause();
      const n = findNetwork(input.networkId);
      requireOnline(n);
      const tunnel = findTunnel(n, input.serviceId);
      const actor = actorOf(n);
      if (actor.role !== ROLE_HOST && actor.role !== ROLE_ADMIN) throw new Error('只有房主或管理员可以解除锁定。');
      if (!tunnel.lock) throw new Error('该隧道当前未被锁定。');
      if (!canUnlockLevel(actor.role, tunnel.lock.level)) {
        throw new Error('该隧道为房主级锁定，只能由房主解除，管理员无法解锁。');
      }
      tunnel.lock = null;
      tunnel.updatedAt = currentSec();
      recomputeOnline(n);
      n.revision += 1;
      n.updatedAt = currentSec();
      pushLog('info', n, `已解除隧道「${tunnel.name}」的锁定${tunnel.online ? '，隧道已恢复在线' : ''}`);
      persist();
      return networkView(n);
    },

    /* ------------------------------ 托盘批量开关 ------------------------------ */

    async toggleAllTunnels(): Promise<TrayToggleResult> {
      await pause(80);
      const nowSec = currentSec();
      const entries = collectOwnTunnels(state.networks).filter((e) => e.toggleable);
      if (entries.length === 0) {
        pushLog('info', null, '托盘：没有可开启或关闭的自有隧道');
        persist();
        return { action: 'enabled', changed: 0, skipped: 0, failed: 0, message: '没有可开启或关闭的自有隧道' };
      }
      const willDisable = entries.some((e) => e.enabled);
      let changed = 0;
      let skipped = 0;
      const touched = new Set<Network>();
      if (willDisable) {
        for (const entry of entries) {
          if (!entry.enabled) {
            skipped += 1;
            continue;
          }
          entry.tunnel.enabled = false;
          entry.tunnel.updatedAt = nowSec;
          changed += 1;
          touched.add(findNetwork(entry.networkId));
        }
        for (const n of touched) {
          recomputeOnline(n);
          n.revision += 1;
          n.updatedAt = nowSec;
        }
        const message = `已关闭所有隧道：停用 ${changed} 条自有隧道${skipped ? `，跳过 ${skipped} 条` : ''}。`;
        pushLog('info', null, `托盘：${message}（被锁定的自有隧道也可停用；访客保留隧道跳过）`);
        persist();
        return { action: 'disabled', changed, skipped, failed: 0, message };
      }
      for (const entry of entries) {
        if (!entry.enableEligible || entry.tunnel.enabled) {
          skipped += 1;
          continue;
        }
        entry.tunnel.enabled = true;
        entry.tunnel.updatedAt = nowSec;
        changed += 1;
        touched.add(findNetwork(entry.networkId));
      }
      for (const n of touched) {
        recomputeOnline(n);
        n.revision += 1;
        n.updatedAt = nowSec;
      }
      const message = `已开启所有隧道：启用 ${changed} 条${skipped ? `，跳过 ${skipped} 条（被锁定、配额禁用或访客保留）` : ''}。`;
      pushLog('info', null, `托盘：${message}`);
      persist();
      return { action: 'enabled', changed, skipped, failed: 0, message };
    },

    /* ------------------------------ 中继服务器 ------------------------------ */

    async saveServer(input: SaveServerInput): Promise<ServerProfile> {
      await pause();
      const addressResult = normalizeServerAddress(input.address ?? '');
      if (addressResult.error !== undefined) throw new Error(addressResult.error);
      const address = addressResult.address.toLowerCase();
      const name = (input.name ?? '').trim();
      if (name) {
        const nameError = validateDisplayName(name, '服务器备注', MOCK_LIMITS.maxNameBytes);
        if (nameError) throw new Error(nameError);
      }
      const existing = input.id ? state.servers.find((s) => s.id === input.id) : undefined;
      if (input.id && !existing) throw new Error('服务器不存在或已被删除，请刷新后重试。');
      const duplicate = state.servers.find((s) => s.id !== input.id && s.address.toLowerCase() === address);
      if (duplicate) throw new Error(`服务器地址 ${address} 已存在，请直接编辑已有条目。`);

      const rawKey = (input.hostKey ?? '').trim();
      let hint: string;
      if (rawKey) {
        const keyResult = normalizeHostKey(rawKey);
        if (keyResult.error !== undefined) throw new Error(keyResult.error);
        hint = hostKeyHint(keyResult.key);
      } else if (existing) {
        hint = existing.hostKeyHint;
      } else {
        throw new Error('请输入建房密钥。');
      }

      if (existing) {
        const hostRefs = serverRefs(existing.id);
        if (hostRefs.length > 0 && existing.address.toLowerCase() !== address) {
          throw new Error(`该服务器正被 ${hostRefs.length} 个网络使用，地址不可修改；可修改备注名称或更换建房密钥。`);
        }
        if (existing.address.toLowerCase() !== address && !existing.fingerprintPinned) {
          existing.fingerprint = '';
          existing.pending = false;
        }
        if (existing.fingerprintPinned) existing.pending = false;
        existing.address = address;
        existing.name = name;
        existing.hostKeyHint = hint;
        existing.hasHostKey = true;
        for (const network of hostRefs) {
          network.serverAddress = address;
          network.serverName = name || address;
        }
        pushLog('info', null, `已更新中继服务器 ${address}`);
        persist();
        return clone(existing);
      }

      const created: ServerProfile = {
        id: randomHex(6),
        address,
        name,
        hostKeyHint: hint,
        hasHostKey: true,
        fingerprint: '',
        fingerprintPinned: false,
        createdAt: currentSec(),
      };
      state.servers.push(created);
      pushLog('info', null, `已添加中继服务器 ${address}（首次连接时需核对并固定服务器证书指纹，TOFU）`);
      persist();
      return clone(created);
    },

    async deleteServer(input: DeleteServerInput): Promise<void> {
      await pause();
      const index = state.servers.findIndex((s) => s.id === input.id);
      if (index < 0) throw new Error('服务器不存在或已被删除。');
      const refs = serverRefs(input.id);
      if (refs.length > 0) {
        throw new Error(`有 ${refs.length} 个房主网络正在使用该服务器，请先删除这些网络后再试。`);
      }
      const [removed] = state.servers.splice(index, 1);
      pushLog('warn', null, `已删除中继服务器 ${removed!.address}`);
      persist();
    },

    async probeServerFingerprint(input: ProbeServerFingerprintInput): Promise<FingerprintResult> {
      await pause();
      const server = state.servers.find((s) => s.id === input.serverId);
      if (!server) throw new Error('服务器不存在或已被删除，请刷新后重试。');
      if (!server.fingerprint) server.fingerprint = randomHex(32);
      server.pending = !server.fingerprintPinned;
      pushLog(
        'info',
        null,
        `已探测中继服务器 ${server.address} 的证书指纹 ${formatFingerprint(server.fingerprint)}，等待你核对确认（演示）`,
      );
      persist();
      return { serverId: server.id, address: server.address, fingerprint: server.fingerprint };
    },

    async confirmServerFingerprint(input: ConfirmServerFingerprintInput): Promise<ServerProfile> {
      await pause();
      const server = state.servers.find((s) => s.id === input.serverId);
      if (!server) throw new Error('服务器不存在或已被删除，请刷新后重试。');
      const fingerprint = (input.fingerprint ?? '').trim().toLowerCase();
      if (!/^[0-9a-f]{64}$/.test(fingerprint)) {
        throw new Error('指纹格式不正确：应为 64 位十六进制 SHA-256 指纹。');
      }
      if (server.fingerprintPinned) {
        if (server.fingerprint !== fingerprint) {
          throw new Error('服务器证书指纹与已固定值不一致（可能存在中间人攻击，或服务器已重装）；已拒绝更换指纹。');
        }
        return clone(server);
      }
      if (!server.fingerprint) throw new Error('尚未探测该服务器的指纹，请先执行指纹探测。');
      if (server.fingerprint !== fingerprint) {
        throw new Error('确认的指纹与最近一次探测结果不一致，请重新探测并与服务端输出核对。');
      }
      server.fingerprintPinned = true;
      server.pending = false;
      pushLog('success', null, `已固定中继服务器 ${server.address} 的证书指纹 ${formatFingerprint(server.fingerprint)}（演示）`);
      persist();
      return clone(server);
    },

    async clearLogs(): Promise<void> {
      await pause();
      state.logs = [];
      persist();
    },

    async resetDemoData(): Promise<Bootstrap> {
      await pause(80);
      state = createSeedState(now());
      persist();
      return snapshot();
    },

    /* ------------------------------ v0.2.5 官方扩展管理（演示，不联网/不提权） ------------------------------ */

    async getExtensionCenter(): Promise<ExtensionCenter> {
      await pause();
      return mockExtensionCenter();
    },

    async refreshExtensions(): Promise<ExtensionCenter> {
      await pause(80);
      const ext = extState();
      ext.manifestStatus = 'ok';
      delete ext.manifestError;
      ext.manifestCheckedAt = currentSec();
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = '官方扩展清单已更新';
      addExtLog('info', 'client', '已获取并验证官方扩展清单：虚拟局域网 1.0.0（演示）');
      persist();
      return mockExtensionCenter();
    },

    async installExtension(): Promise<ExtensionCenter> {
      await pause(160);
      const ext = extState();
      const fail = (message: string): never => {
        ext.stage = 'error';
        ext.lastError = message;
        addExtLog('error', 'client', message);
        persist();
        throw new Error(message);
      };
      if (ext.manifestStatus === 'error') fail(`安装失败：${ext.manifestError ?? '官方扩展清单校验失败'}`);
      if (ext.installedVersion) fail(`安装失败：扩展 v${ext.installedVersion} 已安装，如需升级请使用更新。`);
      ext.manifestStatus = 'ok';
      ext.manifestCheckedAt = ext.manifestCheckedAt ?? currentSec();
      ext.installedVersion = MOCK_EXTENSION_VERSION;
      ext.installedAt = currentSec();
      ext.enabled = false;
      ext.serviceInstalled = false;
      delete ext.helperError;
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = `虚拟局域网扩展 v${MOCK_EXTENSION_VERSION} 已安装`;
      ext.progressReceived = MOCK_EXTENSION_INFO.size;
      ext.progressTotal = MOCK_EXTENSION_INFO.size;
      addExtLog('success', 'client', `已安装虚拟局域网扩展 v${MOCK_EXTENSION_VERSION}（演示）`);
      persist();
      return mockExtensionCenter();
    },

    async updateExtension(): Promise<ExtensionCenter> {
      await pause(160);
      const ext = extState();
      const fail = (message: string): never => {
        ext.stage = 'error';
        ext.lastError = message;
        addExtLog('error', 'client', message);
        persist();
        throw new Error(message);
      };
      if (!ext.installedVersion) fail('更新失败：扩展尚未安装，请先安装。');
      if (ext.enabled) fail('更新失败：请先停用扩展后再更新。');
      const cmp = compareLooseSemver(MOCK_EXTENSION_VERSION, ext.installedVersion!);
      if (cmp === 0) fail(`更新失败：已安装最新版本 v${ext.installedVersion}。`);
      if (cmp < 0) fail(`更新失败：官方清单版本 v${MOCK_EXTENSION_VERSION} 低于已安装版本 v${ext.installedVersion}，不执行降级。`);
      ext.installedVersion = MOCK_EXTENSION_VERSION;
      ext.installedAt = currentSec();
      ext.enabled = false;
      delete ext.helperError;
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = `虚拟局域网扩展 v${MOCK_EXTENSION_VERSION} 已更新`;
      ext.progressReceived = MOCK_EXTENSION_INFO.size;
      ext.progressTotal = MOCK_EXTENSION_INFO.size;
      addExtLog('success', 'client', `已更新虚拟局域网扩展 v${MOCK_EXTENSION_VERSION}（演示）`);
      persist();
      return mockExtensionCenter();
    },

    async enableExtension(): Promise<ExtensionCenter> {
      await pause(120);
      const ext = extState();
      const fail = (message: string): never => {
        ext.stage = 'error';
        ext.lastError = message;
        delete ext.helperError;
        addExtLog('error', 'client', message);
        persist();
        throw new Error(message);
      };
      if (!ext.installedVersion) fail('扩展尚未安装或本机文件不完整，请先安装扩展。');
      if (mockServerSupport() === 'unsupported') fail('当前中继服务器不支持虚拟局域网，请先升级服务端。');
      ext.serviceInstalled = true;
      ext.enabled = true;
      delete ext.helperError;
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = '虚拟局域网扩展已启用';
      addExtLog('info', 'client', `虚拟局域网服务已就绪（v${ext.installedVersion}，演示）`);
      addExtLog('info', 'helper', '已连接虚拟局域网服务 v1.0.0');
      persist();
      return mockExtensionCenter();
    },

    async disableExtension(): Promise<ExtensionCenter> {
      await pause(100);
      const ext = extState();
      const wasEnabled = ext.enabled;
      ext.enabled = false;
      delete ext.helperError;
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = '虚拟局域网扩展已停用';
      if (wasEnabled) {
        addExtLog('info', 'helper', '虚拟局域网服务状态：disabled（规则 0 条）');
        addExtLog('info', 'client', '虚拟局域网扩展已停用（适配器与规则已停用，服务保留）');
      }
      persist();
      return mockExtensionCenter();
    },

    async uninstallExtension(): Promise<ExtensionCenter> {
      await pause(140);
      const ext = extState();
      ext.enabled = false;
      ext.installedVersion = null;
      delete ext.installedAt;
      ext.serviceInstalled = false;
      delete ext.helperError;
      delete ext.lastError;
      ext.stage = 'done';
      ext.stageMessage = '虚拟局域网扩展已卸载';
      ext.progressReceived = 0;
      ext.progressTotal = 0;
      addExtLog('success', 'client', '虚拟局域网扩展已卸载（演示）');
      persist();
      return mockExtensionCenter();
    },

    async cancelExtensionOperation(): Promise<boolean> {
      return false;
    },

    async clearExtensionLogs(): Promise<ExtensionCenter> {
      await pause(40);
      extState().logs = [];
      persist();
      return mockExtensionCenter();
    },

    /* ------------------------------ v0.2.5 虚拟局域网（房间/租约） ------------------------------ */

    async refreshVLAN(input: RefreshVLANInput): Promise<Network> {
      await pause(80);
      const { network } = vlanForAction(input.networkId);
      persist();
      return networkView(network);
    },

    async createVLANRoom(input: SaveVLANRoomInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      const draft = roomDraft(input);
      const err = validateVLANRoomDraft(draft, v.rooms, undefined, v.capability?.maxRoomsPerNetwork ?? 8);
      if (err) throw new Error(err);
      if (network.role !== ROLE_HOST && network.role !== ROLE_ADMIN) throw new Error('没有权限执行该操作');
      const nowSec = currentSec();
      const room: VLANRoom = {
        roomId: randomHex(8),
        networkId: network.id,
        name: draft.name,
        subnet: draft.subnet,
        poolStart: draft.poolStart,
        poolEnd: draft.poolEnd,
        ...(draft.staticStart ? { staticStart: draft.staticStart, staticEnd: draft.staticEnd } : {}),
        createdAt: nowSec,
        updatedAt: nowSec,
      };
      v.rooms.push(room);
      recomputeVLAN(network);
      pushLog('info', network, `已创建虚拟局域网房间「${room.name}」（${room.subnet}）`);
      persist();
      return networkView(network);
    },

    async updateVLANRoom(input: SaveVLANRoomInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      const draft = roomDraft(input);
      const roomId = input.roomId ?? '';
      const err = validateVLANRoomDraft(draft, v.rooms, roomId, v.capability?.maxRoomsPerNetwork ?? 8);
      if (err) throw new Error(err);
      if (network.role !== ROLE_HOST && network.role !== ROLE_ADMIN) throw new Error('没有权限执行该操作');
      const room = findVLANRoom(v, roomId);
      const nowSec = currentSec();
      room.name = draft.name;
      room.subnet = draft.subnet;
      room.poolStart = draft.poolStart;
      room.poolEnd = draft.poolEnd;
      if (draft.staticStart) {
        room.staticStart = draft.staticStart;
        room.staticEnd = draft.staticEnd;
      } else {
        delete room.staticStart;
        delete room.staticEnd;
      }
      room.updatedAt = nowSec;
      // 按新规划校正既有租约：不再合法的租约释放（离线保留的也一并检查）。
      const poolStart = parseCanonicalIPv4(room.poolStart);
      const poolEnd = parseCanonicalIPv4(room.poolEnd);
      for (const lease of [...v.leases]) {
        if (lease.roomId !== room.roomId) continue;
        const ip = parseCanonicalIPv4(lease.ip);
        let stillValid = false;
        if (ip !== null) {
          if (lease.mode === 'auto') stillValid = poolStart !== null && poolEnd !== null && ip >= poolStart && ip <= poolEnd;
          else stillValid = staticIPAllowed(room, lease.ip);
        }
        if (!stillValid) v.leases = v.leases.filter((l) => l !== lease);
      }
      recomputeVLAN(network);
      pushLog('info', network, `已更新虚拟局域网房间「${room.name}」的配置`);
      persist();
      return networkView(network);
    },

    async deleteVLANRoom(input: DeleteVLANRoomInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      if (network.role !== ROLE_HOST && network.role !== ROLE_ADMIN) throw new Error('没有权限执行该操作');
      const room = findVLANRoom(v, input.roomId);
      v.rooms = v.rooms.filter((r) => r.roomId !== room.roomId);
      v.leases = v.leases.filter((l) => l.roomId !== room.roomId);
      recomputeVLAN(network);
      pushLog('warn', network, `已删除虚拟局域网房间「${room.name}」，其全部租约已释放`);
      persist();
      return networkView(network);
    },

    async joinVLAN(input: VLANLeaseActionInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      const room = findVLANRoom(v, input.roomId);
      const choice = normalizeLeaseChoice(input.mode, input.requestedIp);
      if (network.role === ROLE_GUEST || !v.canJoin) throw new Error('没有权限执行该操作');
      const own = ownLeaseOf(network, v);
      if (own) {
        if (own.roomId === room.roomId && own.mode === choice.mode && (choice.mode === 'auto' || own.ip === choice.ip)) {
          recomputeVLAN(network);
          return networkView(network);
        }
        throw new Error(VLAN_ERR.alreadyJoined);
      }
      const maxLeases = v.capability?.maxLeasesPerRoom ?? 32;
      if (v.leases.filter((l) => l.roomId === room.roomId).length >= maxLeases) throw new Error(VLAN_ERR.leaseLimit);
      const ip = guessLeaseOwnerIP(room, v, choice.mode, choice.ip);
      const nowSec = currentSec();
      const lease: VLANLease = {
        networkId: network.id,
        roomId: room.roomId,
        ownerType: network.role === ROLE_HOST ? 'host' : 'member',
        ownerId: network.role === ROLE_HOST ? '' : network.myMemberId,
        ip,
        mode: choice.mode,
        assignedAt: nowSec,
        updatedAt: nowSec,
      };
      v.leases.push(lease);
      v.myLease = { ...lease };
      v.myRoom = room;
      recomputeVLAN(network);
      pushLog('success', network, `虚拟局域网：已加入房间「${room.name}」，本机 IP ${ip}（${choice.mode === 'auto' ? '自动分配' : '静态'}）`);
      persist();
      return networkView(network);
    },

    async requestVLANLease(input: VLANLeaseActionInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      if (network.role === ROLE_GUEST) throw new Error('没有权限执行该操作');
      const room = findVLANRoom(v, input.roomId);
      const choice = normalizeLeaseChoice(input.mode, input.requestedIp);
      const own = ownLeaseOf(network, v);
      if (!own || own.roomId !== room.roomId) throw new Error(VLAN_ERR.notJoined);
      let targetIP: string;
      if (choice.mode === 'auto') {
        const used = new Set(
          v.leases
            .filter((l) => l.roomId === room.roomId && l !== own)
            .map((l) => parseCanonicalIPv4(l.ip))
            .filter((n): n is number => n !== null),
        );
        const start = parseCanonicalIPv4(room.poolStart);
        const end = parseCanonicalIPv4(room.poolEnd);
        let found: number | null = null;
        if (start !== null && end !== null) {
          for (let n = start; n <= end; n += 1) {
            if (!used.has(n)) {
              found = n;
              break;
            }
          }
        }
        if (found === null) throw new Error(VLAN_ERR.poolExhausted);
        targetIP = `${(found >>> 24) & 0xff}.${(found >>> 16) & 0xff}.${(found >>> 8) & 0xff}.${found & 0xff}`;
      } else {
        if (!staticIPAllowed(room, choice.ip)) throw new Error(VLAN_ERR.ipNotAllowed);
        if (v.leases.some((l) => l !== own && l.roomId === room.roomId && l.ip === choice.ip)) throw new Error(VLAN_ERR.ipConflict);
        targetIP = choice.ip;
      }
      if (own.mode === choice.mode && own.ip === targetIP) {
        recomputeVLAN(network);
        return networkView(network);
      }
      own.mode = choice.mode;
      own.ip = targetIP;
      own.updatedAt = currentSec();
      v.myLease = { ...own };
      recomputeVLAN(network);
      pushLog('info', network, `虚拟局域网租约已更新：本机 IP ${targetIP}（${choice.mode === 'auto' ? '自动分配' : '静态'}）`);
      persist();
      return networkView(network);
    },

    async leaveVLAN(input: LeaveVLANInput): Promise<Network> {
      await pause();
      const { network, v } = vlanForAction(input.networkId);
      const own = ownLeaseOf(network, v);
      if (own && own.roomId === input.roomId) {
        const roomName = v.rooms.find((r) => r.roomId === own.roomId)?.name ?? '';
        v.leases = v.leases.filter((l) => l !== own);
        v.myLease = null;
        v.myRoom = null;
        pushLog('info', network, `虚拟局域网：已离开房间「${roomName}」，租约已释放`);
      }
      recomputeVLAN(network);
      persist();
      return networkView(network);
    },
  };

  return bridge;
}
