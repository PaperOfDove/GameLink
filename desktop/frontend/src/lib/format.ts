import type {
  InviteInvalidReason,
  InviteRecord,
  InviteStatus,
  NetworkStatus,
  OwnInvite,
  Tunnel,
} from '../api/types';
import { INVITE_INVALID_REASON_LABEL, INVITE_STATUS_LABEL } from '../api/types';

const pad = (n: number) => String(n).padStart(2, '0');

/** 本地时间 YYYY-MM-DD HH:mm（输入毫秒）。 */
export function formatDateTime(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** Unix 秒 → 本地 YYYY-MM-DD HH:mm；0 表示长期/未设置。 */
export function formatUnixTime(sec: number, empty = '—'): string {
  if (!sec) return empty;
  return formatDateTime(sec * 1000);
}

/** 本地时间 MM-DD HH:mm。 */
export function formatShortDateTime(ms: number): string {
  const d = new Date(ms);
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** 本地时间 HH:mm:ss。 */
export function formatClock(ms: number): string {
  const d = new Date(ms);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** 日志时间：当天只显示 HH:mm:ss，否则显示 MM-DD HH:mm:ss。 */
export function formatLogTime(ts: number, nowMs: number = Date.now()): string {
  const a = new Date(ts);
  const b = new Date(nowMs);
  const sameDay =
    a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  return sameDay ? formatClock(ts) : `${pad(a.getMonth() + 1)}-${pad(a.getDate())} ${formatClock(ts)}`;
}

/** 把剩余毫秒描述为中文时长（最多两级单位）。 */
export function formatRemaining(ms: number): string {
  if (ms <= 0) return '已到期';
  const totalMinutes = Math.floor(ms / 60000);
  if (totalMinutes < 1) return '不足 1 分钟';
  const days = Math.floor(totalMinutes / 1440);
  const hours = Math.floor((totalMinutes % 1440) / 60);
  const minutes = totalMinutes % 60;
  if (days > 0) return hours > 0 ? `剩余 ${days} 天 ${hours} 小时` : `剩余 ${days} 天`;
  if (hours > 0) return minutes > 0 ? `剩余 ${hours} 小时 ${minutes} 分钟` : `剩余 ${hours} 小时`;
  return `剩余 ${minutes} 分钟`;
}

/** 邀请 TTL：0=长期；600=10 分钟；其他按天/小时。 */
export function ttlLabel(seconds: number): string {
  if (seconds === 0) return '长期';
  if (seconds === 86400) return '1 日';
  if (seconds === 259200) return '3 日';
  if (seconds === 604800) return '7 日';
  if (seconds === 600) return '10 分钟';
  if (seconds % 86400 === 0) return `${seconds / 86400} 日`;
  if (seconds % 3600 === 0) return `${seconds / 3600} 小时`;
  if (seconds % 60 === 0) return `${seconds / 60} 分钟`;
  return `${seconds} 秒`;
}

export interface InviteExpiryView {
  expired: boolean;
  text: string;
  remaining: string;
}

/** 自己邀请码的有效期描述（expiresAt 为 Unix 秒）。 */
export function describeInviteExpiry(expiresAtSec: number, nowMs: number): InviteExpiryView {
  if (expiresAtSec === 0) {
    return { expired: false, text: '长期有效 · 直到手动更换或撤销', remaining: '' };
  }
  const expiresMs = expiresAtSec * 1000;
  if (nowMs >= expiresMs) {
    return {
      expired: true,
      text: `已过期 · ${formatDateTime(expiresMs)} 失效，请更换邀请码`,
      remaining: '已过期',
    };
  }
  const remaining = formatRemaining(expiresMs - nowMs);
  return {
    expired: false,
    text: `有效期至 ${formatDateTime(expiresMs)} · ${remaining}`,
    remaining,
  };
}

export function describeOwnInvite(invite: Pick<OwnInvite, 'expiresAt'>, nowMs: number): InviteExpiryView {
  return describeInviteExpiry(invite.expiresAt, nowMs);
}

export const NETWORK_STATUS_META: Record<
  NetworkStatus,
  { label: string; tone: 'success' | 'muted' | 'pending' | 'danger' }
> = {
  online: { label: '在线', tone: 'success' },
  offline: { label: '已断开', tone: 'muted' },
  connecting: { label: '连接中', tone: 'pending' },
  reconnecting: { label: '重连中', tone: 'pending' },
  error: { label: '异常', tone: 'danger' },
};

/** 截断显示长 hex/ID：保留头尾。 */
export function ellipsizeMiddle(value: string, head = 6, tail = 4): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

/** 把 64 位 hex 指纹格式化为前 8 字节冒号分隔（足够界面展示），如 ab:cd:ef:01:…。 */
export function formatFingerprint(fp: string): string {
  if (!fp) return '';
  const clean = fp.replace(/[^0-9a-fA-F]/g, '').toLowerCase();
  const bytes = clean.match(/.{1,2}/g) ?? [];
  const shown = bytes.slice(0, 8).join(':');
  return bytes.length > 8 ? `${shown}:…` : shown;
}

/** 从名称取一个汉字/字母作为头像。 */
export function monogram(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return '?';
  return Array.from(trimmed)[0]!.toUpperCase();
}

/* ------------------------------ 邀请状态 ------------------------------ */

export interface DerivedInviteStatus {
  status: InviteStatus;
  invalidReason?: InviteInvalidReason;
  label: string;
  detail: string;
}

/**
 * 有效状态派生：存储为 active 且带过期时间的记录，在当前时间 >= expiresAt 时展示为“已过期”。
 * 记录列表已由服务端按权限过滤；UI 不展示任何他人明文/哈希。
 */
export function deriveInviteStatus(
  rec: Pick<InviteRecord, 'status' | 'expiresAt' | 'invalidReason'>,
  nowMs: number,
): DerivedInviteStatus {
  let status = rec.status;
  let reason = rec.invalidReason;
  if (status === 'active' && rec.expiresAt !== 0 && nowMs >= rec.expiresAt * 1000) {
    status = 'expired';
    reason = 'expired';
  }
  const label = INVITE_STATUS_LABEL[status];
  const detail = reason ? INVITE_INVALID_REASON_LABEL[reason] : '';
  return { status, invalidReason: reason, label, detail };
}

/* ------------------------------ 隧道状态 ------------------------------ */

export type TunnelTone = 'success' | 'muted' | 'warning' | 'danger' | 'info';

export interface TunnelStatusTag {
  key: string;
  label: string;
  tone: TunnelTone;
}

/**
 * 隧道状态标签（互不互斥，按原因全部展示）：
 *  - 在线：online==true；
 *  - 管理员锁定 / 房主锁定；
 *  - 配额禁用；
 *  - 访客保留；
 *  - 所有者停用（enabled==false 且非访客保留）；
 *  - 所有者离线/网络未连接（enabled、无锁/无配额/非保留，但 online==false）。
 */
export function tunnelStatusTags(tunnel: Tunnel, ownerOnline: boolean): TunnelStatusTag[] {
  const tags: TunnelStatusTag[] = [];
  if (tunnel.online) {
    tags.push({ key: 'online', label: '在线', tone: 'success' });
  }
  if (tunnel.lock?.level === 'admin') tags.push({ key: 'lock-admin', label: '管理员锁定', tone: 'warning' });
  if (tunnel.lock?.level === 'host') tags.push({ key: 'lock-host', label: '房主锁定', tone: 'danger' });
  if (tunnel.quotaDisabled) tags.push({ key: 'quota', label: '配额禁用', tone: 'warning' });
  if (tunnel.guestRetained) tags.push({ key: 'retained', label: '访客保留', tone: 'info' });
  if (!tunnel.guestRetained && !tunnel.enabled) tags.push({ key: 'disabled', label: '所有者停用', tone: 'muted' });
  const blocked = Boolean(tunnel.lock) || tunnel.quotaDisabled || tunnel.guestRetained;
  if (!tunnel.online && tunnel.enabled && !blocked) {
    tags.push({
      key: 'owner-offline',
      label: ownerOnline ? '离线' : '所有者离线',
      tone: 'muted',
    });
  }
  return tags;
}
