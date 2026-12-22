/**
 * TS Mock 适配器：与真实 Wails 绑定（Go LiveBackend）实现相同的 `DesktopBridge` 契约。
 *
 * - 仅用于浏览器预览、独立前端开发与前端测试；不发起任何真实网络连接。
 * - 演示数据保存在 localStorage（可用 `storage: null` 关闭），首次运行由 seed 生成。
 * - 邀请码使用与协议一致的 v1 编解码，复制后可被本演示环境导入。
 * - 真实桌面模式（window.go 存在）不会走到这里。
 */
import type {
  AboutInfo,
  AddServiceInput,
  Bootstrap,
  ConfirmServerFingerprintInput,
  CreateNetworkInput,
  DeleteServerInput,
  DemoHint,
  DesktopBridge,
  FingerprintResult,
  GenerateInviteInput,
  ImportInviteInput,
  KickMemberInput,
  Limits,
  LogLevel,
  Network,
  Preferences,
  ProbeServerFingerprintInput,
  RemoveServiceInput,
  SaveServerInput,
  ServerProfile,
  Service,
  SetNetworkEnabledInput,
  UpdatePreferencesInput,
} from '../types';
import {
  hostKeyHint,
  isInviteTtl,
  normalizeHostKey,
  normalizeServerAddress,
  ttlLabel,
  ttlToExpiresAt,
  validateDisplayName,
} from '../../lib/validators';
import { formatFingerprint } from '../../lib/format';
import { createSeedState, encodeTemplateInvite, type MockState } from './seed';
import { decodeInviteCode, encodeInviteCode, InviteCodeError, type InvitePayload } from './invite-codec';
import { bytesToHex, hexToBytes, randomHex, randomInt } from './random';

export const MOCK_STORAGE_KEY = 'gamelink.desktop.mock.v1';

const MOCK_LIMITS: Limits = {
  loopbackCidr: '127.77.0.0/16',
  maxServicesPerRoom: 32,
  maxMembersPerRoom: 32,
  maxNameBytes: 96,
};

export interface MockBridgeOptions {
  /** 传入 null 可禁用持久化（测试用）；省略时使用 window.localStorage。 */
  storage?: Storage | null;
  /** 模拟异步延迟（毫秒）；0 表示立即完成（测试用）。默认 240。 */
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
    version: '0.1.0',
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

function mapInviteError(err: unknown): string {
  if (err instanceof InviteCodeError) {
    switch (err.code) {
      case 'malformed':
        return '邀请码格式不正确，请确认已完整复制。';
      case 'checksum':
        return '邀请码校验失败，可能复制不完整或被修改。';
      case 'version':
        return '不支持的邀请码版本，请升级客户端后再试。';
      case 'address':
        return '邀请码中的服务器地址无效。';
    }
  }
  return '邀请码无效，请检查后重试。';
}

export function createMockBridge(options: MockBridgeOptions = {}): DesktopBridge {
  const now = options.now ?? (() => Date.now());
  const baseLatency = options.latencyMs ?? 240;
  const pause = (extra = 0) => delay(baseLatency > 0 ? baseLatency + extra : 0);
  const storage = 'storage' in options ? (options.storage ?? null) : safeLocalStorage();

  function loadState(): MockState | null {
    if (!storage) return null;
    try {
      const raw = storage.getItem(MOCK_STORAGE_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw) as Partial<MockState>;
      if (
        parsed.version !== 1 ||
        !Array.isArray(parsed.networks) ||
        !Array.isArray(parsed.servers) ||
        !Array.isArray(parsed.logs) ||
        !Array.isArray(parsed.demoInvites) ||
        !parsed.preferences ||
        !parsed.inviteKeys
      ) {
        return null;
      }
      return parsed as MockState;
    } catch {
      return null;
    }
  }

  let state: MockState = loadState() ?? createSeedState(now());

  function persist(): void {
    if (!storage) return;
    try {
      storage.setItem(MOCK_STORAGE_KEY, JSON.stringify(state));
    } catch {
      /* 存储不可用或配额不足：保持内存态，不影响演示 */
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

  function requireHost(network: Network): void {
    if (network.role !== 'host') throw new Error('只有房主网络可以执行此操作。');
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

  function uniqueServiceId(services: Service[]): string {
    let id = randomHex(8);
    while (services.some((s) => s.id === id)) id = randomHex(8);
    return id;
  }

  function buildDemoHint(): DemoHint | null {
    // 优先推荐尚未加入的内置示例邀请；全部加入后不再提供一键填入。
    const template =
      state.demoInvites.find((d) => !state.networks.some((n) => n.id === d.networkId)) ?? null;
    if (!template) return null;
    return { inviteCode: encodeTemplateInvite(template), networkName: template.name };
  }

  function snapshot(): Bootstrap {
    return clone<Bootstrap>({
      mode: 'mock',
      about: browserAbout(),
      limits: MOCK_LIMITS,
      preferences: state.preferences,
      servers: state.servers,
      networks: state.networks,
      logs: state.logs,
      demo: buildDemoHint(),
    });
  }

  function ensureInvitePayload(
    network: Network,
    keyHex: string,
    expiresAt: number,
  ): InvitePayload {
    const server = state.servers.find((s) => s.id === network.serverId);
    const fingerprintHex = server?.fingerprint ?? '';
    if (!fingerprintHex) throw new Error('服务器证书指纹尚未固定，无法生成邀请码，请重新连接服务器后再试。');
    return {
      serverAddress: network.serverAddress,
      certFingerprint: hexToBytes(fingerprintHex),
      networkId: hexToBytes(network.id),
      inviteKey: hexToBytes(keyHex),
      expiresAt,
    };
  }

  return {
    kind: 'mock',

    async getBootstrap(): Promise<Bootstrap> {
      await pause();
      return snapshot();
    },

    async createNetwork(input: CreateNetworkInput): Promise<Network> {
      await pause();
      const name = (input.name ?? '').trim();
      const nameError = validateDisplayName(name, '网络名称', MOCK_LIMITS.maxNameBytes);
      if (nameError) throw new Error(nameError);
      const server = state.servers.find((s) => s.id === input.serverId);
      if (!server) throw new Error('所选的中继服务器不存在，请先在「设置」中添加服务器。');
      if (!isInviteTtl(input.inviteTtl)) throw new Error('邀请码有效期无效。');
      if (!server.fingerprintPinned || !server.fingerprint) {
        throw new Error('该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。');
      }

      const ms = currentMs();
      const id = randomHex(16);
      const loopbackIp = allocateLoopback();
      const keyHex = randomHex(32);
      const expiresAt = ttlToExpiresAt(input.inviteTtl, ms);

      const inviteCode = encodeInviteCode({
        serverAddress: server.address,
        certFingerprint: hexToBytes(server.fingerprint),
        networkId: hexToBytes(id),
        inviteKey: hexToBytes(keyHex),
        expiresAt,
      });

      const network: Network = {
        id,
        name,
        role: 'host',
        serverId: server.id,
        serverAddress: server.address,
        serverName: server.name || server.address,
        loopbackIp,
        enabled: true,
        status: 'running',
        statusMessage: '',
        services: [],
        invite: {
          code: inviteCode,
          ttl: input.inviteTtl,
          expiresAt,
          updatedAt: Math.floor(ms / 1000),
          version: 1,
        },
        members: [],
        deviceName: '',
        createdAt: Math.floor(ms / 1000),
        latencyMs: randomInt(18, 42),
      };
      state.networks.push(network);
      state.inviteKeys[id] = keyHex;

      pushLog('info', network, `正在连接中继服务器 ${server.address}（演示）`);
      pushLog('success', network, `网络「${name}」已创建，房间在线`);
      pushLog('info', network, `已生成新的邀请码（有效期：${ttlLabel(input.inviteTtl)}），复制后即可邀请好友加入`);
      persist();
      return clone(network);
    },

    async addService(input: AddServiceInput): Promise<Service> {
      await pause();
      const network = findNetwork(input.networkId);
      requireHost(network);
      const name = (input.name ?? '').trim();
      const nameError = validateDisplayName(name, '服务名称', MOCK_LIMITS.maxNameBytes);
      if (nameError) throw new Error(nameError);
      if (input.protocol !== 'tcp' && input.protocol !== 'udp') throw new Error('协议仅支持 TCP 或 UDP。');
      if (!Number.isInteger(input.localPort) || input.localPort < 1 || input.localPort > 65535) {
        throw new Error('本地目标端口必须是 1–65535 之间的整数。');
      }
      if (!Number.isInteger(input.externalPort) || input.externalPort < 1 || input.externalPort > 65535) {
        throw new Error('对外端口必须是 1–65535 之间的整数。');
      }
      if (network.services.length >= MOCK_LIMITS.maxServicesPerRoom) {
        throw new Error(`已达到单个网络的服务数量上限（${MOCK_LIMITS.maxServicesPerRoom} 个）。`);
      }
      const conflict = network.services.find(
        (s) => s.protocol === input.protocol && s.externalPort === input.externalPort,
      );
      if (conflict) {
        throw new Error(
          `对外端口 ${input.externalPort} 已被「${conflict.name}」占用（${input.protocol.toUpperCase()}），请更换对外端口。`,
        );
      }
      const service: Service = {
        id: uniqueServiceId(network.services),
        name,
        protocol: input.protocol,
        localPort: input.localPort,
        externalPort: input.externalPort,
      };
      network.services.push(service);
      pushLog(
        'info',
        network,
        `已添加端口映射：${input.protocol.toUpperCase()} 127.0.0.1:${input.localPort} → 对外 :${input.externalPort}「${name}」`,
      );
      if (network.status === 'running') {
        pushLog('success', network, `端口映射已下发到中继：${input.protocol.toUpperCase()} :${input.externalPort}`);
      }
      persist();
      return clone(service);
    },

    async removeService(input: RemoveServiceInput): Promise<void> {
      await pause();
      const network = findNetwork(input.networkId);
      requireHost(network);
      const index = network.services.findIndex((s) => s.id === input.serviceId);
      if (index < 0) throw new Error('端口映射不存在或已被删除。');
      const [removed] = network.services.splice(index, 1);
      pushLog(
        'warn',
        network,
        `已删除端口映射「${removed!.name}」（${removed!.protocol.toUpperCase()} :${removed!.externalPort}）`,
      );
      persist();
    },

    async setNetworkEnabled(input: SetNetworkEnabledInput): Promise<Network> {
      await pause(140);
      const network = findNetwork(input.networkId);
      if (input.enabled) {
        if (network.enabled && network.status === 'running') return clone(network);
        network.enabled = true;
        network.status = 'running';
        network.statusMessage = '';
        network.latencyMs = randomInt(18, 44);
        if (network.role === 'host') {
          pushLog('info', network, `正在连接中继服务器 ${network.serverAddress}（演示）`);
          pushLog('success', network, `网络「${network.name}」已开启，房间在线`);
        } else {
          pushLog('info', network, `正在连接 ${network.serverName || network.serverAddress}（演示）`);
          pushLog('success', network, `网络「${network.name}」已连接，回环转发已启动`);
        }
      } else {
        if (!network.enabled && network.status === 'stopped') return clone(network);
        network.enabled = false;
        network.status = 'stopped';
        network.statusMessage = '';
        network.latencyMs = null;
        if (network.role === 'host') {
          for (const member of network.members) member.online = false;
          pushLog('info', network, `网络「${network.name}」已停止，成员连接已断开`);
        } else {
          pushLog('info', network, `网络「${network.name}」已停止，回环转发已关闭`);
        }
      }
      persist();
      return clone(network);
    },

    async generateInvite(input: GenerateInviteInput): Promise<Network> {
      await pause();
      const network = findNetwork(input.networkId);
      requireHost(network);
      if (!isInviteTtl(input.ttl)) throw new Error('邀请码有效期无效。');
      const ms = currentMs();
      const keyHex = randomHex(32);
      const expiresAt = ttlToExpiresAt(input.ttl, ms);
      const code = encodeInviteCode(ensureInvitePayload(network, keyHex, expiresAt));
      const previousVersion = network.invite?.version ?? 0;
      network.invite = {
        code,
        ttl: input.ttl,
        expiresAt,
        updatedAt: Math.floor(ms / 1000),
        version: previousVersion + 1,
      };
      state.inviteKeys[network.id] = keyHex;
      pushLog('info', network, `已生成新的邀请码（有效期：${ttlLabel(input.ttl)}），此前发出的邀请码已失效`);
      persist();
      return clone(network);
    },

    async kickMember(input: KickMemberInput): Promise<void> {
      await pause();
      const network = findNetwork(input.networkId);
      requireHost(network);
      const index = network.members.findIndex((m) => m.id === input.memberId);
      if (index < 0) throw new Error('成员不存在或已被移出。');
      const [removed] = network.members.splice(index, 1);
      pushLog(
        'warn',
        network,
        `已将成员「${removed!.deviceName}」移出网络（仅吊销该设备，邀请码仍然有效）`,
      );
      persist();
    },

    async importInvite(input: ImportInviteInput): Promise<Network> {
      await pause(100);
      const code = (input.code ?? '').trim();
      if (!code) throw new Error('请粘贴邀请码。');
      let decoded: InvitePayload;
      try {
        decoded = decodeInviteCode(code);
      } catch (err) {
        throw new Error(mapInviteError(err));
      }
      const nowSec = currentSec();
      if (decoded.expiresAt !== 0 && nowSec >= decoded.expiresAt) {
        throw new Error('邀请码已过期，请向房主索取新的邀请码。');
      }
      const networkId = bytesToHex(decoded.networkId);
      const inviteKeyHex = bytesToHex(decoded.inviteKey);
      const existing = state.networks.find((n) => n.id === networkId);
      if (existing) {
        throw new Error(
          existing.role === 'host'
            ? `这是你作为房主创建的网络「${existing.name}」，无需导入自己的邀请码。`
            : `你已经加入过网络「${existing.name}」，无需重复导入。`,
        );
      }

      let name: string;
      let serverAddress = decoded.serverAddress;
      let serverName: string;
      let services: Service[];

      const localHost = state.networks.find(
        (n) => n.role === 'host' && n.id === networkId && state.inviteKeys[n.id] === inviteKeyHex,
      );
      const template = state.demoInvites.find(
        (t) => t.networkId === networkId && t.inviteKeyHex === inviteKeyHex,
      );
      if (localHost) {
        name = localHost.name;
        serverName = localHost.serverName || '本机中继服务器';
        services = localHost.services.map((s) => ({
          id: randomHex(8),
          name: s.name,
          protocol: s.protocol,
          localPort: s.localPort,
          externalPort: s.externalPort,
        }));
      } else if (template) {
        name = template.name;
        serverAddress = template.serverAddress;
        serverName = template.serverName;
        services = template.services.map((s) => ({ id: randomHex(8), ...s }));
      } else {
        throw new Error(
          '邀请码无效或已被更换，请向房主索取最新的邀请码。（演示模式仅支持由本机演示网络生成的邀请码）',
        );
      }

      const ms = currentMs();
      const loopbackIp = allocateLoopback();
      const matchedServer = state.servers.find((s) => s.address === serverAddress);
      const deviceName = state.preferences.deviceName || '我的电脑';
      const network: Network = {
        id: networkId,
        name,
        role: 'member',
        serverId: matchedServer?.id ?? '',
        serverAddress,
        serverName,
        loopbackIp,
        enabled: true,
        status: 'running',
        statusMessage: '',
        services,
        invite: null,
        members: [],
        deviceName,
        createdAt: Math.floor(ms / 1000),
        latencyMs: randomInt(20, 48),
      };
      state.networks.push(network);
      pushLog('info', network, `正在使用邀请码加入网络「${name}」…`);
      pushLog('success', network, `已加入网络「${name}」，设备身份已登记（设备名：${deviceName}）`);
      pushLog(
        'info',
        network,
        `回环转发已就绪：${services.map((s) => `${loopbackIp}:${s.externalPort} → ${s.name}`).join('；')}`,
      );
      persist();
      return clone(network);
    },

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
      const duplicate = state.servers.find(
        (s) => s.id !== input.id && s.address.toLowerCase() === address,
      );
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
        const hostRefs = state.networks.filter((n) => n.role === 'host' && n.serverId === existing.id);
        if (hostRefs.length > 0 && existing.address.toLowerCase() !== address) {
          throw new Error(
            `该服务器正被 ${hostRefs.length} 个网络使用，地址不可修改；可修改备注名称或更换建房密钥。`,
          );
        }
        // 与真实核心语义一致：改址时已固定指纹随档案迁移；未固定的待确认指纹作废，需对新地址重新探测。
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
      pushLog('info', null, `已添加中继服务器 ${address}（首次连接时将提示确认服务器指纹）`);
      persist();
      return clone(created);
    },

    async deleteServer(input: DeleteServerInput): Promise<void> {
      await pause();
      const index = state.servers.findIndex((s) => s.id === input.id);
      if (index < 0) throw new Error('服务器不存在或已被删除。');
      const refs = state.networks.filter((n) => n.role === 'host' && n.serverId === input.id);
      if (refs.length > 0) {
        throw new Error(
          `有 ${refs.length} 个网络正在使用该服务器，请先移除这些网络或更换其服务器后再试。`,
        );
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

    async updatePreferences(input: UpdatePreferencesInput): Promise<Preferences> {
      await pause();
      if (input.deviceName !== undefined) {
        const err = validateDisplayName(input.deviceName, '设备名称', MOCK_LIMITS.maxNameBytes);
        if (err) throw new Error(err);
        state.preferences.deviceName = input.deviceName.trim();
      }
      if (input.autoConnect !== undefined) state.preferences.autoConnect = Boolean(input.autoConnect);
      pushLog('info', null, '已更新本机设置');
      persist();
      return clone(state.preferences);
    },

    async clearLogs(): Promise<void> {
      await pause();
      state.logs = [];
      persist();
    },

    async resetDemoData(): Promise<Bootstrap> {
      await pause(120);
      state = createSeedState(now());
      persist();
      return snapshot();
    },
  };
}
