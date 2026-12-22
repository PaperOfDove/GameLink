import type { InviteInfo, NetworkStatus } from '../api/types';

const pad = (n: number) => String(n).padStart(2, '0');

/** 本地时间 YYYY-MM-DD HH:mm。 */
export function formatDateTime(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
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

export interface InviteExpiryView {
  expired: boolean;
  /** 如“有效期至 2026-12-30 01:46 · 剩余 6 天 23 小时”或“已过期 · 请更换邀请码”。 */
  text: string;
  /** 仅剩余时间部分。 */
  remaining: string;
}

export function describeInvite(invite: Pick<InviteInfo, 'expiresAt'>, nowMs: number): InviteExpiryView {
  if (invite.expiresAt === 0) {
    return { expired: false, text: '长期有效 · 直到手动更换', remaining: '' };
  }
  const expiresMs = invite.expiresAt * 1000;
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

export const NETWORK_STATUS_META: Record<NetworkStatus, { label: string; tone: 'success' | 'muted' | 'pending' | 'danger' }> = {
  running: { label: '运行中', tone: 'success' },
  stopped: { label: '已停止', tone: 'muted' },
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

/** 从服务名称取一个汉字/字母作为头像。 */
export function monogram(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return '?';
  return Array.from(trimmed)[0]!.toUpperCase();
}
