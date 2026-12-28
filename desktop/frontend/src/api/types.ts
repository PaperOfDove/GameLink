/**
 * Game Link（鸽链）v0.2.7（gamelink/2）桌面前端与桥接层之间的数据契约（v0.2.0 定义；v0.2.5 新增官方扩展中心与虚拟局域网房间/租约，v0.2.6 沿用，v0.2.7 仅客户端 UI 调整：虚拟局域网独立页面与入口按安装状态显示）。
 *
 * 所有字段使用 camelCase；Go 侧 DTO 通过 json tag 一一对应。
 * 前端只通过 `DesktopBridge`（见 api/index.ts）读写数据：
 *   - 浏览器预览 / 独立前端开发：TS Mock 适配器（localStorage 持久化演示数据，不发起真实连接）
 *   - Wails 桌面外壳（真实模式）：window.go.main.App 绑定 → Go LiveBackend → client.Manager
 */

export type PageKey = 'networks' | 'virtual-lan' | 'extensions' | 'logs' | 'settings' | 'about';
export type Protocol = 'tcp' | 'udp';
/** online=已连接；offline=已断开；connecting=连接中；reconnecting=重连中；error=异常 */
export type NetworkStatus = 'online' | 'offline' | 'connecting' | 'reconnecting' | 'error';
export type LogLevel = 'info' | 'success' | 'warn' | 'error';
export type AppMode = 'mock' | 'live';
export type CloseBehavior = 'ask' | 'tray' | 'quit';
export type CloseAction = 'tray' | 'quit';

/** 四级角色（协议中为 JSON 整数 1..4）。 */
export const ROLE_HOST = 1;
export const ROLE_ADMIN = 2;
export const ROLE_PLAYER = 3;
export const ROLE_GUEST = 4;
export type MemberRole = typeof ROLE_ADMIN | typeof ROLE_PLAYER | typeof ROLE_GUEST;
export type Role = typeof ROLE_HOST | MemberRole;

export const ROLE_LABEL: Record<Role, string> = {
  1: '房主',
  2: '管理员',
  3: '玩家',
  4: '访客',
};

export function isMemberRole(value: unknown): value is MemberRole {
  return value === 2 || value === 3 || value === 4;
}

export type TunnelLockLevel = 'admin' | 'host';
export type InviteStatus = 'active' | 'replaced' | 'revoked' | 'expired' | 'invalid';
export type InviteInvalidReason = 'replaced' | 'revoked' | 'expired' | 'role_changed' | 'inviter_removed';
export type OwnerType = 'host' | 'member';

export interface HostState {
  deviceName: string;
  /** 空/缺省表示未设置昵称，展示时回退设备名。 */
  nickname?: string;
  online: boolean;
  lastSeenAt?: number;
}

export interface MemberState {
  memberId: string;
  role: MemberRole;
  deviceName: string;
  nickname?: string;
  online: boolean;
  /** Unix 秒。 */
  joinedAt: number;
  lastSeenAt: number;
}

export interface TunnelLock {
  level: TunnelLockLevel;
  /** 管理员成员 ID；房主锁定时为空字符串。 */
  actorId: string;
  actorRole: Role;
  lockedAt: number;
}

export interface Tunnel {
  serviceId: string;
  name: string;
  protocol: Protocol;
  /** 隧道所有者本机 127.0.0.1 目标端口。 */
  localPort: number;
  /** 对外端口：其他成员连接 `回环IP:externalPort`。 */
  externalPort: number;
  ownerType: OwnerType;
  /** 房主隧道为空字符串；成员隧道为成员 ID。 */
  ownerId: string;
  enabled: boolean;
  lock: TunnelLock | null;
  quotaDisabled: boolean;
  guestRetained: boolean;
  /** 服务端计算的可路由状态：ownerOnline && enabled && !lock && !quotaDisabled && !guestRetained */
  online: boolean;
  createdAt: number;
  updatedAt: number;
}

export interface InviteRecord {
  inviteId: string;
  inviterType: OwnerType;
  inviterId: string;
  /** 创建时角色：1/2/3。 */
  inviterRole: Role;
  ttlSeconds: number;
  /** Unix 秒；0 表示长期有效。 */
  expiresAt: number;
  createdAt: number;
  status: InviteStatus;
  invalidReason?: InviteInvalidReason;
  invalidatedAt?: number;
}

/** 自己当前有效的邀请（明文邀请码只在本机出现，永不由服务端回传）。 */
export interface OwnInvite {
  inviteId: string;
  /** 完整可分享邀请码文本（GLI2-...）。 */
  code: string;
  ttlSeconds: number;
  expiresAt: number;
  createdAt: number;
}

export interface Network {
  /** network_id。 */
  id: string;
  name: string;
  /** 我在本网络中的当前角色（房主为 1；成员为 2/3/4）。 */
  role: Role;
  /** 成员网络：我的成员 ID；房主网络为空字符串。 */
  myMemberId: string;
  serverId: string;
  serverAddress: string;
  serverName: string;
  /** 本网络独占回环地址（127.77.0.0/16）。 */
  loopbackIp: string;
  /** 本机是否已开启该网络连接。 */
  enabled: boolean;
  status: NetworkStatus;
  statusMessage: string;
  revision: number;
  host: HostState;
  members: MemberState[];
  tunnels: Tunnel[];
  /** 按当前角色过滤后的可见邀请记录（永不含他人明文/哈希）。 */
  invites: InviteRecord[];
  /** 自己当前 active 邀请（含本地明文）；无则为 null。 */
  ownInvite: OwnInvite | null;
  createdAt: number;
  updatedAt: number;
  latencyMs: number | null;
  errorCode?: string;
  listenErrors?: string[];
  /** v0.2.5 虚拟局域网状态（客户端核心缓存；旧服务端/未连接时为明确的 supported=false 状态）。 */
  vlan?: VLANStatus;
}

/* ------------------------------ 虚拟局域网（房间 / 租约） ------------------------------ */

export interface VLANCapability {
  version: number;
  maxRoomsPerNetwork: number;
  maxLeasesPerRoom: number;
  mtu: number;
  maxPacketSize: number;
  maxDatagramSize: number;
  maxFragments: number;
  packetsPerSecondPerConn: number;
  packetsPerSecondPerRoom: number;
  bytesPerSecondPerConn: number;
  bytesPerSecondPerRoom: number;
}

export interface VLANRoom {
  roomId: string;
  networkId: string;
  name: string;
  subnet: string;
  poolStart: string;
  poolEnd: string;
  staticStart?: string;
  staticEnd?: string;
  createdAt: number;
  updatedAt: number;
}

export interface VLANLease {
  networkId: string;
  roomId: string;
  ownerType: 'host' | 'member' | string;
  ownerId: string;
  ip: string;
  mode: 'auto' | 'static' | string;
  assignedAt: number;
  updatedAt: number;
}

export interface VLANStatus {
  networkId: string;
  connected: boolean;
  capabilityKnown: boolean;
  supported: boolean;
  capabilities: string[];
  capability: VLANCapability | null;
  unsupportedReason?: string;
  synced: boolean;
  stateKnown: boolean;
  active: boolean;
  rooms: VLANRoom[];
  leases: VLANLease[];
  myLease: VLANLease | null;
  myRoom: VLANRoom | null;
  canManageRooms: boolean;
  canJoin: boolean;
  updatedAt?: number;
}

/* ------------------------------ 官方扩展中心 ------------------------------ */

export interface ExtensionInfo {
  id: string;
  name: string;
  description: string;
  version: string;
  releaseTag: string;
  assetName: string;
  size: number;
  sha256: string;
  minClientVersion: string;
  minServerVersion: string;
  platforms: string[];
}

export type ExtensionLogLevel = 'debug' | 'info' | 'warn' | 'error' | 'success';

export interface ExtensionLogEntry {
  id: string;
  ts: number;
  level: ExtensionLogLevel;
  source: 'client' | 'helper' | string;
  message: string;
}

export interface ExtensionPacketStats {
  fromTunPackets: number;
  fromTunBytes: number;
  toTunPackets: number;
  toTunBytes: number;
  droppedPackets: number;
}

export type HelperState = 'unknown' | 'disabled' | 'enabled' | 'error';

export interface HelperStatusInfo {
  supported: boolean;
  serviceInstalled: boolean;
  serviceVersion?: string;
  connected: boolean;
  state: HelperState;
  adapterName?: string;
  ip?: string;
  prefixLen?: number;
  subnet?: string;
  mtu?: number;
  discoveryFirewall: boolean;
  firewallRules: number;
  packetStats: ExtensionPacketStats;
  lastError?: string;
  updatedAt?: number;
}

export type ExtensionManifestStatus = 'idle' | 'ok' | 'error';
export type ServerVLANSupport = 'supported' | 'unsupported' | 'unknown';

export interface ExtensionCenter {
  platformSupported: boolean;
  platform: string;
  clientVersion: string;
  manifestStatus: ExtensionManifestStatus;
  manifestCheckedAt?: number;
  manifestError?: string;
  extension: ExtensionInfo | null;
  installedVersion?: string;
  installedAt?: number;
  enabled: boolean;
  updateAvailable: boolean;
  serverSupport: ServerVLANSupport;
  busy: boolean;
  stage: string;
  stageMessage?: string;
  progressReceived?: number;
  progressTotal?: number;
  helper: HelperStatusInfo;
  lastError?: string;
  logs: ExtensionLogEntry[];
}

export interface ServerProfile {
  id: string;
  address: string;
  name: string;
  hostKeyHint: string;
  hasHostKey: boolean;
  hostKeyId?: string;
  fingerprint: string;
  fingerprintPinned: boolean;
  pending?: boolean;
  createdAt: number;
}

export interface Preferences {
  /** 全局昵称（可空；最多 16 显示宽度）。 */
  nickname: string;
  /** 自动获取的只读设备名（计算机名/回退名），用户不可编辑。 */
  deviceName: string;
  autoConnect: boolean;
  /** 关闭主窗口时的行为，默认每次询问。 */
  closeBehavior: CloseBehavior;
}

export interface LogEntry {
  id: string;
  /** Unix 毫秒。 */
  ts: number;
  level: LogLevel;
  networkId: string;
  networkName: string;
  message: string;
}

export interface Limits {
  loopbackCidr: string;
  maxNetworks: number;
  maxTunnelsPerNetwork: number;
  maxMembersPerNetwork: number;
  maxNameBytes: number;
  maxNicknameWidth: number;
  playerTunnelQuota: number;
  maxInviteRecordsPerNetwork: number;
}

export interface AboutInfo {
  version: string;
  channel: string;
  runtime: 'wails' | 'browser';
  wailsVersion: string;
  goVersion: string;
  platform: string;
  arch: string;
  frontend: string;
  storage: string;
}

/** 演示模式专用的内置邀请码提示（真实模式为 null）。 */
export interface DemoHint {
  inviteCode: string;
  networkName: string;
}

export interface Bootstrap {
  mode: AppMode;
  about: AboutInfo;
  limits: Limits;
  preferences: Preferences;
  servers: ServerProfile[];
  networks: Network[];
  logs: LogEntry[];
  demo: DemoHint | null;
  extensions: ExtensionCenter;
}

/* ------------------------------ 输入 / 结果 ------------------------------ */

export interface UpdateProfileInput {
  nickname: string;
}

export interface UpdatePreferencesInput {
  autoConnect?: boolean;
}

export interface SetCloseBehaviorInput {
  closeBehavior: CloseBehavior;
}

/** 用户在关闭询问弹窗中作出的选择；remember=true 时记住本次选择。 */
export interface ResolveCloseInput {
  action: CloseAction;
  remember: boolean;
}

export interface CreateNetworkInput {
  name: string;
  serverId: string;
  inviteTtlSeconds: number;
}

export interface DeleteNetworkInput {
  networkId: string;
}

export interface SetNetworkEnabledInput {
  networkId: string;
  enabled: boolean;
}

export interface SaveServerInput {
  id?: string;
  address: string;
  name: string;
  hostKey?: string;
}

export interface DeleteServerInput {
  id: string;
}

export interface ProbeServerFingerprintInput {
  serverId: string;
}

export interface FingerprintResult {
  serverId: string;
  address: string;
  fingerprint: string;
}

export interface ConfirmServerFingerprintInput {
  serverId: string;
  fingerprint: string;
}

export interface SetMemberRoleInput {
  networkId: string;
  memberId: string;
  role: MemberRole;
}

export interface KickMemberInput {
  networkId: string;
  memberId: string;
}

export interface CreateInviteInput {
  networkId: string;
  ttlSeconds: number;
}

export interface RevokeInviteInput {
  networkId: string;
  inviteId: string;
}

export interface ImportInviteInput {
  code: string;
}

export interface CreateTunnelInput {
  networkId: string;
  name: string;
  protocol: Protocol;
  localPort: number;
  externalPort: number;
}

export interface UpdateTunnelInput {
  networkId: string;
  serviceId: string;
  name: string;
  protocol: Protocol;
  localPort: number;
  externalPort: number;
}

export interface SetTunnelEnabledInput {
  networkId: string;
  serviceId: string;
  enabled: boolean;
}

export interface DeleteTunnelInput {
  networkId: string;
  serviceId: string;
}

export interface LockTunnelInput {
  networkId: string;
  serviceId: string;
}

export interface UnlockTunnelInput {
  networkId: string;
  serviceId: string;
}

/** 托盘“开启/关闭所有隧道”的结果（仅统计自己创建、非访客保留的隧道）。 */
export interface TrayToggleResult {
  action: 'enabled' | 'disabled';
  changed: number;
  skipped: number;
  failed: number;
  message: string;
}

/** 后端/托盘推送到前端的事件。 */
export type DesktopEvent =
  | { type: 'state-changed'; boot?: Bootstrap; message?: string }
  | { type: 'close-requested' }
  | { type: 'toast'; level: 'info' | 'success' | 'warning' | 'error'; message: string };

/* ------------------------------ 扩展 / VLAN 动作输入 ------------------------------ */

export interface RefreshVLANInput {
  networkId: string;
}

export interface SaveVLANRoomInput {
  networkId: string;
  roomId?: string;
  name: string;
  subnet: string;
  poolStart: string;
  poolEnd: string;
  staticStart?: string;
  staticEnd?: string;
}

export interface DeleteVLANRoomInput {
  networkId: string;
  roomId: string;
}

export interface VLANLeaseActionInput {
  networkId: string;
  roomId: string;
  mode: 'auto' | 'static';
  requestedIp?: string;
}

export interface LeaveVLANInput {
  networkId: string;
  roomId: string;
}

export interface DesktopBridge {
  readonly kind: 'mock' | 'wails';
  getBootstrap(): Promise<Bootstrap>;
  /** 订阅后端事件（托盘动作后的状态刷新、X 关闭询问等）；返回取消订阅函数。 */
  subscribe(listener: (event: DesktopEvent) => void): () => void;
  /** 仅浏览器演示模式提供：模拟点击主窗口 X，供预览关闭询问弹窗。 */
  previewClose?(): void;

  updateProfile(input: UpdateProfileInput): Promise<Preferences>;
  updatePreferences(input: UpdatePreferencesInput): Promise<Preferences>;
  setCloseBehavior(input: SetCloseBehaviorInput): Promise<Preferences>;
  /** 关闭询问弹窗中的选择：最小化到托盘（隐藏窗口、保持后台运行）或关闭客户端（真实退出）。 */
  resolveClose(input: ResolveCloseInput): Promise<Preferences>;

  createNetwork(input: CreateNetworkInput): Promise<Network>;
  deleteNetwork(input: DeleteNetworkInput): Promise<void>;
  setNetworkEnabled(input: SetNetworkEnabledInput): Promise<Network>;
  importInvite(input: ImportInviteInput): Promise<Network>;

  setMemberRole(input: SetMemberRoleInput): Promise<Network>;
  kickMember(input: KickMemberInput): Promise<Network>;

  createInvite(input: CreateInviteInput): Promise<Network>;
  revokeInvite(input: RevokeInviteInput): Promise<Network>;

  createTunnel(input: CreateTunnelInput): Promise<Network>;
  updateTunnel(input: UpdateTunnelInput): Promise<Network>;
  setTunnelEnabled(input: SetTunnelEnabledInput): Promise<Network>;
  deleteTunnel(input: DeleteTunnelInput): Promise<Network>;
  lockTunnel(input: LockTunnelInput): Promise<Network>;
  unlockTunnel(input: UnlockTunnelInput): Promise<Network>;

  /** 托盘菜单“开启所有隧道/关闭所有隧道”（与托盘菜单同一语义，仅操作自己创建的非访客保留隧道）。 */
  toggleAllTunnels(): Promise<TrayToggleResult>;

  saveServer(input: SaveServerInput): Promise<ServerProfile>;
  deleteServer(input: DeleteServerInput): Promise<void>;
  probeServerFingerprint(input: ProbeServerFingerprintInput): Promise<FingerprintResult>;
  confirmServerFingerprint(input: ConfirmServerFingerprintInput): Promise<ServerProfile>;
  clearLogs(): Promise<void>;
  resetDemoData(): Promise<Bootstrap>;

  /* ------------------------------ 官方扩展与虚拟局域网（v0.2.5） ------------------------------ */
  getExtensionCenter(): Promise<ExtensionCenter>;
  /** 仅在线获取并验签官方清单（失败抛出原始错误，不缓存回退）。 */
  refreshExtensions(): Promise<ExtensionCenter>;
  installExtension(): Promise<ExtensionCenter>;
  updateExtension(): Promise<ExtensionCenter>;
  enableExtension(): Promise<ExtensionCenter>;
  disableExtension(): Promise<ExtensionCenter>;
  uninstallExtension(): Promise<ExtensionCenter>;
  cancelExtensionOperation(): Promise<boolean>;
  clearExtensionLogs(): Promise<ExtensionCenter>;

  refreshVLAN(input: RefreshVLANInput): Promise<Network>;
  createVLANRoom(input: SaveVLANRoomInput): Promise<Network>;
  updateVLANRoom(input: SaveVLANRoomInput): Promise<Network>;
  deleteVLANRoom(input: DeleteVLANRoomInput): Promise<Network>;
  joinVLAN(input: VLANLeaseActionInput): Promise<Network>;
  requestVLANLease(input: VLANLeaseActionInput): Promise<Network>;
  leaveVLAN(input: LeaveVLANInput): Promise<Network>;
}

/* ------------------------------ 展示辅助常量 ------------------------------ */

export const PROTOCOL_LABEL: Record<Protocol, string> = { tcp: 'TCP', udp: 'UDP' };

export const PLAYER_INVITE_TTL_SECONDS = 600;

export interface InviteTtlOption {
  seconds: number;
  label: string;
  longLabel: string;
  hint: string;
}

/** 房主/管理员可选的邀请时长：1 日 / 3 日 / 7 日 / 长期有效（0）。玩家固定 600 秒，不在此列表。 */
export const INVITE_TTL_OPTIONS: ReadonlyArray<InviteTtlOption> = [
  { seconds: 86400, label: '1 日', longLabel: '1 日', hint: '24 小时内有效' },
  { seconds: 259200, label: '3 日', longLabel: '3 日', hint: '3 天内有效' },
  { seconds: 604800, label: '7 日', longLabel: '7 日', hint: '7 天内有效' },
  { seconds: 0, label: '长期', longLabel: '长期有效', hint: '直到更换或撤销' },
];

export const INVITE_STATUS_LABEL: Record<InviteStatus, string> = {
  active: '有效',
  replaced: '已替换',
  revoked: '已撤销',
  expired: '已过期',
  invalid: '已失效',
};

export const INVITE_INVALID_REASON_LABEL: Record<InviteInvalidReason, string> = {
  replaced: '已被新邀请码替换',
  revoked: '已被撤销',
  expired: '已过期',
  role_changed: '邀请者角色变更',
  inviter_removed: '邀请者已被移出',
};

export const CLOSE_BEHAVIOR_OPTIONS: ReadonlyArray<{ value: CloseBehavior; label: string; hint: string }> = [
  { value: 'ask', label: '每次询问', hint: '点击关闭时弹出选择：最小化到托盘或关闭客户端' },
  { value: 'tray', label: '最小化到托盘', hint: '隐藏主窗口并保持后台运行，连接与隧道不中断' },
  { value: 'quit', label: '直接退出', hint: '立即退出 Game Link，断开全部连接并停止本地转发' },
];
