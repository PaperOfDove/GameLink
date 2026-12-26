/**
 * 虚拟局域网房间表单的本地预检（与客户端核心/服务端同规则；最终仍以服务端为准）。
 * 错误文案与客户端错误码对应说明保持一致；仅用于界面即时校验。
 */
import type { VLANRoom } from '../api/types';

export interface VLANRoomDraft {
  name: string;
  subnet: string;
  poolStart: string;
  poolEnd: string;
  staticStart: string;
  staticEnd: string;
}

export const VLAN_ROOM_NAME_ERROR = 'VLAN 房间名称不合法（需为 1–96 字节，不含首尾空白与控制字符）';
export const VLAN_INVALID_SUBNET_ERROR =
  'VLAN 房间子网非法（需为 RFC1918 私网的规范 IPv4 CIDR，前缀长度 /16../29）';
export const VLAN_INVALID_RANGE_ERROR =
  'VLAN 地址池或静态范围非法（越界、起止倒置、包含网络/广播地址、静态范围与自动池重叠或只填一端）';
export const VLAN_NAME_CONFLICT_ERROR = '当前网络已存在同名 VLAN 房间';
export const VLAN_SUBNET_CONFLICT_ERROR = 'VLAN 房间子网与当前网络的其他房间重叠';
export const VLAN_ROOM_LIMIT_ERROR = 'VLAN 房间数量已达服务端上限';

/** 解析规范点分十进制 IPv4（拒绝前导零/空白/IPv6/后缀），返回 uint32 或 null。 */
export function parseCanonicalIPv4(value: string): number | null {
  const parts = value.split('.');
  if (parts.length !== 4) return null;
  let out = 0;
  for (const part of parts) {
    if (!/^(0|[1-9]\d{0,2})$/.test(part)) return null;
    const n = Number(part);
    if (n > 255) return null;
    out = out * 256 + n;
  }
  return out >>> 0;
}

export function formatIPv4(value: number): string {
  return [24, 16, 8, 0].map((shift) => String((value >>> shift) & 0xff)).join('.');
}

export interface ParsedCIDR {
  network: number;
  broadcast: number;
  bits: number;
  subnet: string;
}

/** 解析规范的私网 IPv4 CIDR（主机位必须为 0，前缀 /16../29，完全位于 RFC1918）。 */
export function parseCanonicalPrivateCIDR(value: string): ParsedCIDR | null {
  if (value !== value.trim() || /\s/.test(value)) return null;
  const slash = value.indexOf('/');
  if (slash <= 0 || value.indexOf('/', slash + 1) !== -1) return null;
  const ip = parseCanonicalIPv4(value.slice(0, slash));
  const bitsText = value.slice(slash + 1);
  if (ip === null || !/^(1[6-9]|2[0-9])$/.test(bitsText)) return null;
  const bits = Number(bitsText);
  const hostMask = bits === 0 ? 0xffffffff : (0xffffffff >>> bits);
  if ((ip & hostMask) !== 0) return null; // 非规范网络地址
  const network = (ip & ~hostMask) >>> 0;
  const broadcast = (ip | hostMask) >>> 0;
  const inPrivate = (a: number) =>
    ((a >= 0x0a000000 && a <= 0x0affffff) ||
      (a >= 0xac100000 && a <= 0xac1fffff) ||
      (a >= 0xc0a80000 && a <= 0xc0a8ffff));
  if (!inPrivate(network) || !inPrivate(broadcast)) return null;
  return { network, broadcast, bits, subnet: value };
}

function trimBytes(text: string): number {
  return new TextEncoder().encode(text).length;
}

function hasControl(text: string): boolean {
  for (const ch of text) {
    const code = ch.codePointAt(0) ?? 0;
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

export function validateVLANRoomName(name: string): string | null {
  if (name === '' || name !== name.trim() || trimBytes(name) > 96 || hasControl(name)) return VLAN_ROOM_NAME_ERROR;
  return null;
}

function overlaps(aStart: number, aEnd: number, bStart: number, bEnd: number): boolean {
  return aStart <= bEnd && bStart <= aEnd;
}

/**
 * 校验房间配置（名称、子网、自动池、可选静态范围、重名/子网重叠/房间数上限）。
 * 返回 null 表示通过；否则返回中文错误文案。
 */
export function validateVLANRoomDraft(
  draft: VLANRoomDraft,
  existingRooms: ReadonlyArray<VLANRoom>,
  editingRoomId?: string,
  maxRooms = 8,
): string | null {
  const nameError = validateVLANRoomName(draft.name);
  if (nameError) return nameError;
  const cidr = parseCanonicalPrivateCIDR(draft.subnet);
  if (!cidr) return VLAN_INVALID_SUBNET_ERROR;
  const firstHost = cidr.network + 1;
  const lastHost = cidr.broadcast - 1;
  const poolStart = parseCanonicalIPv4(draft.poolStart);
  const poolEnd = parseCanonicalIPv4(draft.poolEnd);
  if (poolStart === null || poolEnd === null) return VLAN_INVALID_RANGE_ERROR;
  if (poolStart < firstHost || poolStart > lastHost || poolEnd < firstHost || poolEnd > lastHost) {
    return VLAN_INVALID_RANGE_ERROR;
  }
  if (poolStart > poolEnd) return VLAN_INVALID_RANGE_ERROR;
  const hasStaticStart = draft.staticStart !== '';
  const hasStaticEnd = draft.staticEnd !== '';
  if (hasStaticStart !== hasStaticEnd) return VLAN_INVALID_RANGE_ERROR;
  if (hasStaticStart) {
    const staticStart = parseCanonicalIPv4(draft.staticStart);
    const staticEnd = parseCanonicalIPv4(draft.staticEnd);
    if (staticStart === null || staticEnd === null) return VLAN_INVALID_RANGE_ERROR;
    if (staticStart < firstHost || staticStart > lastHost || staticEnd < firstHost || staticEnd > lastHost) {
      return VLAN_INVALID_RANGE_ERROR;
    }
    if (staticStart > staticEnd) return VLAN_INVALID_RANGE_ERROR;
    if (overlaps(poolStart, poolEnd, staticStart, staticEnd)) return VLAN_INVALID_RANGE_ERROR;
  }
  const others = existingRooms.filter((room) => room.roomId !== editingRoomId);
  if (!editingRoomId && existingRooms.length >= maxRooms) return VLAN_ROOM_LIMIT_ERROR;
  if (others.some((room) => room.name === draft.name)) return VLAN_NAME_CONFLICT_ERROR;
  for (const room of others) {
    const other = parseCanonicalPrivateCIDR(room.subnet);
    if (!other) continue;
    if (overlaps(cidr.network, cidr.broadcast, other.network, other.broadcast)) return VLAN_SUBNET_CONFLICT_ERROR;
  }
  return null;
}

/** 静态 IP 是否在房间允许范围内：在可用主机内、不在自动池内，若配置静态范围则须在该范围内。 */
export function staticIPAllowed(room: Pick<VLANRoom, 'subnet' | 'poolStart' | 'poolEnd' | 'staticStart' | 'staticEnd'>, ip: string): boolean {
  const cidr = parseCanonicalPrivateCIDR(room.subnet);
  const addr = parseCanonicalIPv4(ip);
  if (!cidr || addr === null) return false;
  const firstHost = cidr.network + 1;
  const lastHost = cidr.broadcast - 1;
  if (addr < firstHost || addr > lastHost) return false;
  const poolStart = parseCanonicalIPv4(room.poolStart);
  const poolEnd = parseCanonicalIPv4(room.poolEnd);
  if (poolStart !== null && poolEnd !== null && addr >= poolStart && addr <= poolEnd) return false;
  if (room.staticStart && room.staticEnd) {
    const s = parseCanonicalIPv4(room.staticStart);
    const e = parseCanonicalIPv4(room.staticEnd);
    if (s === null || e === null || addr < s || addr > e) return false;
  }
  return true;
}

export function vlanRoomDraft(room?: VLANRoom | null): VLANRoomDraft {
  return {
    name: room?.name ?? '',
    subnet: room?.subnet ?? '',
    poolStart: room?.poolStart ?? '',
    poolEnd: room?.poolEnd ?? '',
    staticStart: room?.staticStart ?? '',
    staticEnd: room?.staticEnd ?? '',
  };
}
