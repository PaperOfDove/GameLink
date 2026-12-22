/**
 * Game Link（鸽链）桌面前端与桥接层之间的数据契约。
 *
 * 所有字段使用 camelCase；Go 侧 DTO 通过 json tag 一一对应。
 * 前端只通过 `DesktopBridge`（见 bridge.ts）读写数据：
 *   - 浏览器预览 / 独立前端开发：TS Mock 适配器（localStorage 持久化演示数据）
 *   - Wails 桌面外壳（真实模式）：window.go.main.App 绑定 → Go LiveBackend → client.Manager → 真实中继服务端
 */

export type PageKey = 'networks' | 'logs' | 'settings' | 'about';
export type Role = 'host' | 'member';
export type Protocol = 'tcp' | 'udp';
export type InviteTtl = '1d' | '3d' | '7d' | 'never';
/** running=在线；stopped=已停止；connecting=连接中；reconnecting=重连中；error=异常 */
export type NetworkStatus = 'running' | 'stopped' | 'connecting' | 'reconnecting' | 'error';
export type LogLevel = 'info' | 'success' | 'warn' | 'error';
export type AppMode = 'mock' | 'live';

export interface Service {
  id: string;
  name: string;
  protocol: Protocol;
  /** 房主本机游戏/服务端口；成员视角下为房主侧端口（不用于本机连接）。 */
  localPort: number;
  /** 对外端口：成员连接 `回环IP:externalPort`。 */
  externalPort: number;
}

export interface Member {
  id: string;
  deviceName: string;
  online: boolean;
  /** Unix 秒。 */
  joinedAt: number;
  /** Unix 秒。 */
  lastSeenAt: number;
}

export interface InviteInfo {
  /** 完整邀请码文本（GLI1-...）。 */
  code: string;
  /** 当前邀请码的有效期档位。 */
  ttl: InviteTtl;
  /** Unix 秒；0 表示长期有效。 */
  expiresAt: number;
  /** Unix 秒。 */
  updatedAt: number;
  /** 已生成/更换的次数，用于界面展示“第 N 版”。 */
  version: number;
}

export interface Network {
  /** network_id：32 位 hex。 */
  id: string;
  name: string;
  role: Role;
  /** 关联的中继服务器档案 ID（成员网络可能为空字符串）。 */
  serverId: string;
  serverAddress: string;
  serverName: string;
  /** 本机为该网络分配的回环地址（127.77.0.0/16 内唯一）。 */
  loopbackIp: string;
  /** 用户意图：是否启用该网络。 */
  enabled: boolean;
  status: NetworkStatus;
  /** 异常或重连时的说明文字。 */
  statusMessage: string;
  services: Service[];
  /** 仅房主网络存在。 */
  invite: InviteInfo | null;
  /** 仅房主网络维护成员列表。 */
  members: Member[];
  /** 成员网络的本机设备名。 */
  deviceName: string;
  /** Unix 秒。 */
  createdAt: number;
  /** 演示用最近一次测得的中继延迟（毫秒）；未知为 null。 */
  latencyMs: number | null;
  /** 仅成员网络有意义：成员仍在线但房主客户端离线时为 false（真实模式由核心提供）。 */
  hostOnline?: boolean;
  /** 仅异常状态非空：客户端核心给出的稳定错误码（诊断用）。 */
  errorCode?: string;
  /** 成员侧回环端口绑定失败的说明（不影响在线状态，后台会自动重试）。 */
  listenErrors?: string[];
}

export interface ServerProfile {
  id: string;
  /** 规范化后的 host:port。 */
  address: string;
  /** 备注名称（可为空，界面回退显示地址）。 */
  name: string;
  /** 建房密钥掩码，如 glhost_••••••••••••3x7q；真实模式下绝不回传明文。 */
  hostKeyHint: string;
  hasHostKey: boolean;
  /** 建房密钥派生公钥的短标识（16 位 hex，真实模式由核心提供）。 */
  hostKeyId?: string;
  /**
   * 已固定时为服务器证书 SHA-256 指纹（64 位 hex）；
   * 未固定但已探测等待用户确认时，为待确认的观察指纹（pending=true）；否则为空。
   */
  fingerprint: string;
  fingerprintPinned: boolean;
  /** 指纹已探测、等待用户核对确认（TOFU）。 */
  pending?: boolean;
  createdAt: number;
}

export interface Preferences {
  /** 成员设备名（导入邀请码时向房主展示）。 */
  deviceName: string;
  /** 启动后自动开启“已启用”的网络。 */
  autoConnect: boolean;
}

export interface LogEntry {
  id: string;
  /** Unix 毫秒。 */
  ts: number;
  level: LogLevel;
  /** 所属网络 ID；系统日志为空字符串。 */
  networkId: string;
  /** 所属网络显示名；系统日志为“系统”。 */
  networkName: string;
  message: string;
}

export interface Limits {
  loopbackCidr: string;
  maxServicesPerRoom: number;
  maxMembersPerRoom: number;
  maxNameBytes: number;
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
}

/* ------------------------------ 输入 / 结果 ------------------------------ */

export interface CreateNetworkInput {
  name: string;
  serverId: string;
  inviteTtl: InviteTtl;
}

export interface AddServiceInput {
  networkId: string;
  name: string;
  protocol: Protocol;
  localPort: number;
  externalPort: number;
}

export interface RemoveServiceInput {
  networkId: string;
  serviceId: string;
}

export interface SetNetworkEnabledInput {
  networkId: string;
  enabled: boolean;
}

export interface GenerateInviteInput {
  /** 生成新邀请码：新密钥 + 新有效期；旧邀请码立即失效。 */
  networkId: string;
  ttl: InviteTtl;
}

export interface KickMemberInput {
  networkId: string;
  memberId: string;
}

export interface ImportInviteInput {
  code: string;
}

export interface SaveServerInput {
  /** 为空表示新增；非空表示编辑已有服务器。 */
  id?: string;
  address: string;
  name: string;
  /** 新增必填；编辑时留空表示保持原建房密钥不变。 */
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
  /** 64 位小写 hex 的 SHA-256 证书指纹。 */
  fingerprint: string;
}

export interface ConfirmServerFingerprintInput {
  serverId: string;
  /** 必须与最近一次探测结果一致。 */
  fingerprint: string;
}

export interface UpdatePreferencesInput {
  deviceName?: string;
  autoConnect?: boolean;
}

export interface DesktopBridge {
  readonly kind: 'mock' | 'wails';
  getBootstrap(): Promise<Bootstrap>;
  createNetwork(input: CreateNetworkInput): Promise<Network>;
  addService(input: AddServiceInput): Promise<Service>;
  removeService(input: RemoveServiceInput): Promise<void>;
  setNetworkEnabled(input: SetNetworkEnabledInput): Promise<Network>;
  generateInvite(input: GenerateInviteInput): Promise<Network>;
  kickMember(input: KickMemberInput): Promise<void>;
  importInvite(input: ImportInviteInput): Promise<Network>;
  saveServer(input: SaveServerInput): Promise<ServerProfile>;
  deleteServer(input: DeleteServerInput): Promise<void>;
  /** TOFU：仅握手探测服务器证书指纹（不发送任何凭据），结果暂存为待确认。 */
  probeServerFingerprint(input: ProbeServerFingerprintInput): Promise<FingerprintResult>;
  /** 用户核对后固定指纹；之后若指纹变化核心会拒绝连接。 */
  confirmServerFingerprint(input: ConfirmServerFingerprintInput): Promise<ServerProfile>;
  updatePreferences(input: UpdatePreferencesInput): Promise<Preferences>;
  clearLogs(): Promise<void>;
  resetDemoData(): Promise<Bootstrap>;
}

/* ------------------------------ 展示辅助常量 ------------------------------ */

export const TTL_OPTIONS: ReadonlyArray<{ value: InviteTtl; label: string; longLabel: string; hint: string }> = [
  { value: '1d', label: '1 日', longLabel: '1 日', hint: '24 小时内有效' },
  { value: '3d', label: '3 日', longLabel: '3 日', hint: '3 天内有效' },
  { value: '7d', label: '7 日', longLabel: '7 日', hint: '7 天内有效' },
  { value: 'never', label: '长期', longLabel: '长期有效', hint: '直到手动更换' },
];

export const PROTOCOL_LABEL: Record<Protocol, string> = { tcp: 'TCP', udp: 'UDP' };

export const TTL_MS: Record<InviteTtl, number> = {
  '1d': 24 * 60 * 60 * 1000,
  '3d': 3 * 24 * 60 * 60 * 1000,
  '7d': 7 * 24 * 60 * 60 * 1000,
  never: 0,
};
