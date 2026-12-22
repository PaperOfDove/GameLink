/**
 * 邀请码编解码（与仓库根模块 pkg/invite + pkg/zbase32 的 v1 规范逐字节一致）。
 *
 * 用途：TS Mock 适配器生成/校验格式合法的演示邀请码，使浏览器预览下的
 * “复制邀请码 → 导入邀请码”闭环与真实客户端行为一致。真实桌面外壳由 Go 后端处理，
 * 不经过本文件。
 *
 * 二进制载荷（网络字节序）：
 *   u8 version(1) | u8 addr_len | addr | 32 fingerprint | 16 network_id |
 *   32 invite_key | u64 expires_at | 5 checksum
 * checksum = SHA-256("gamelink/v1/invite-checksum" || payload) 的前 5 字节。
 */
import { sha256 } from '@noble/hashes/sha2.js';

export const ZBASE32_ALPHABET = 'ybndrfg8ejkmcpqxot1uwisza345h769';
const DECODE_TABLE: Record<string, number> = {};
for (let i = 0; i < ZBASE32_ALPHABET.length; i += 1) DECODE_TABLE[ZBASE32_ALPHABET[i]!] = i;

const CHECKSUM_DOMAIN = 'gamelink/v1/invite-checksum';
const CHECKSUM_SIZE = 5;

export type InviteCodeErrorCode = 'malformed' | 'checksum' | 'version' | 'address';

export class InviteCodeError extends Error {
  readonly code: InviteCodeErrorCode;
  constructor(code: InviteCodeErrorCode, message: string) {
    super(message);
    this.name = 'InviteCodeError';
    this.code = code;
  }
}

export function zbase32Encode(bytes: Uint8Array): string {
  let out = '';
  let buffer = 0;
  let bits = 0;
  for (const b of bytes) {
    buffer = (buffer << 8) | b;
    bits += 8;
    while (bits >= 5) {
      bits -= 5;
      out += ZBASE32_ALPHABET[(buffer >> bits) & 31];
      buffer &= (1 << bits) - 1;
    }
  }
  if (bits > 0) out += ZBASE32_ALPHABET[(buffer << (5 - bits)) & 31];
  return out;
}

export function zbase32Decode(text: string): Uint8Array {
  const out: number[] = [];
  let buffer = 0;
  let bits = 0;
  for (const ch of text) {
    const val = DECODE_TABLE[ch];
    if (val === undefined) throw new InviteCodeError('malformed', 'invalid z-base-32 character');
    buffer = (buffer << 5) | val;
    bits += 5;
    while (bits >= 8) {
      bits -= 8;
      out.push((buffer >> bits) & 0xff);
      buffer &= (1 << bits) - 1;
    }
  }
  if (bits >= 5) throw new InviteCodeError('malformed', 'non-canonical z-base-32 length');
  if (bits > 0 && buffer !== 0) throw new InviteCodeError('malformed', 'non-zero padding bits');
  return Uint8Array.from(out);
}

export interface InvitePayload {
  serverAddress: string;
  certFingerprint: Uint8Array;
  networkId: Uint8Array;
  inviteKey: Uint8Array;
  /** Unix 秒；0 表示长期有效。 */
  expiresAt: number;
}

function checksum(payload: Uint8Array): Uint8Array {
  const domain = new TextEncoder().encode(CHECKSUM_DOMAIN);
  const data = new Uint8Array(domain.length + payload.length);
  data.set(domain, 0);
  data.set(payload, domain.length);
  return sha256(data).slice(0, CHECKSUM_SIZE);
}

function isAsciiPrintable(s: string): boolean {
  for (let i = 0; i < s.length; i += 1) {
    const c = s.charCodeAt(i);
    if (c < 0x21 || c > 0x7e) return false;
  }
  return true;
}

function isZero(bytes: Uint8Array): boolean {
  return bytes.every((b) => b === 0);
}

/** 把邀请载荷编码为规范文本 GLI1-XXXXX-XXXXX-…。 */
export function encodeInviteCode(inv: InvitePayload): string {
  const addr = new TextEncoder().encode(inv.serverAddress);
  if (addr.length === 0 || addr.length > 255) throw new InviteCodeError('address', 'server address length out of range');
  if (!isAsciiPrintable(inv.serverAddress)) throw new InviteCodeError('address', 'server address must be ASCII printable');
  if (inv.certFingerprint.length !== 32 || isZero(inv.certFingerprint)) throw new InviteCodeError('malformed', 'bad fingerprint');
  if (inv.networkId.length !== 16 || isZero(inv.networkId)) throw new InviteCodeError('malformed', 'bad network id');
  if (inv.inviteKey.length !== 32 || isZero(inv.inviteKey)) throw new InviteCodeError('malformed', 'bad invite key');
  if (!Number.isInteger(inv.expiresAt) || inv.expiresAt < 0) throw new InviteCodeError('malformed', 'bad expiry');

  const payload = new Uint8Array(2 + addr.length + 32 + 16 + 32 + 8);
  let pos = 0;
  payload[pos++] = 1;
  payload[pos++] = addr.length;
  payload.set(addr, pos);
  pos += addr.length;
  payload.set(inv.certFingerprint, pos);
  pos += 32;
  payload.set(inv.networkId, pos);
  pos += 16;
  payload.set(inv.inviteKey, pos);
  pos += 32;
  const view = new DataView(payload.buffer, payload.byteOffset + pos, 8);
  view.setBigUint64(0, BigInt(inv.expiresAt), false);
  pos += 8;

  const sum = checksum(payload);
  const raw = new Uint8Array(payload.length + CHECKSUM_SIZE);
  raw.set(payload, 0);
  raw.set(sum, payload.length);

  const encoded = zbase32Encode(raw);
  const groups: string[] = [];
  for (let i = 0; i < encoded.length; i += 5) groups.push(encoded.slice(i, i + 5));
  return `GLI1-${groups.join('-')}`;
}

function normalizeCode(code: string): string {
  let out = '';
  for (const r of code) {
    if (/\s/.test(r) || r === '-') continue;
    const cp = r.codePointAt(0)!;
    if (cp > 0x7f) throw new InviteCodeError('malformed', 'non-ASCII character');
    out += r >= 'A' && r <= 'Z' ? r.toLowerCase() : r;
  }
  if (!out) throw new InviteCodeError('malformed', 'empty input');
  return out;
}

function validateAddressLoose(addr: string): boolean {
  if (addr.length === 0 || addr.length > 255 || !isAsciiPrintable(addr)) return false;
  if (addr.startsWith('[')) {
    const m = /^\[([^\]]+)\]:(\d+)$/.exec(addr);
    if (!m) return false;
    const port = Number(m[2]);
    return m[1]!.includes(':') && port >= 1 && port <= 65535;
  }
  const idx = addr.lastIndexOf(':');
  if (idx <= 0) return false;
  if (addr.indexOf(':') !== idx) return false;
  const host = addr.slice(0, idx);
  const portStr = addr.slice(idx + 1);
  if (!/^\d+$/.test(portStr)) return false;
  const port = Number(portStr);
  if (port < 1 || port > 65535) return false;
  return /^[A-Za-z0-9._-]+$/.test(host);
}

/** 解码邀请码文本（容忍空白/换行/连字符与大小写），不判断是否过期。 */
export function decodeInviteCode(code: string): InvitePayload {
  const norm = normalizeCode(code);
  if (norm.length < 4 || norm[0] !== 'g' || norm[1] !== 'l' || norm[2] !== 'i') {
    throw new InviteCodeError('malformed', 'missing GLI1 prefix');
  }
  if (norm[3] !== '1') throw new InviteCodeError('version', 'unsupported invite prefix version');
  let raw: Uint8Array;
  try {
    raw = zbase32Decode(norm.slice(4));
  } catch (err) {
    if (err instanceof InviteCodeError && err.code === 'malformed') throw err;
    throw new InviteCodeError('malformed', 'bad z-base-32 payload');
  }
  const minPayload = 2 + 1 + 32 + 16 + 32 + 8;
  if (raw.length < minPayload + CHECKSUM_SIZE) throw new InviteCodeError('malformed', 'payload too short');
  const payload = raw.slice(0, raw.length - CHECKSUM_SIZE);
  const want = raw.slice(raw.length - CHECKSUM_SIZE);
  const got = checksum(payload);
  let diff = 0;
  for (let i = 0; i < CHECKSUM_SIZE; i += 1) diff |= got[i]! ^ want[i]!;
  if (diff !== 0) throw new InviteCodeError('checksum', 'checksum mismatch');
  if (payload[0] !== 1) throw new InviteCodeError('version', 'unsupported payload version');
  const addrLen = payload[1]!;
  if (addrLen === 0) throw new InviteCodeError('malformed', 'empty server address');
  const expected = 2 + addrLen + 32 + 16 + 32 + 8;
  if (payload.length !== expected) throw new InviteCodeError('malformed', 'payload length mismatch');
  let pos = 2;
  const serverAddress = new TextDecoder('ascii').decode(payload.slice(pos, pos + addrLen));
  pos += addrLen;
  if (!validateAddressLoose(serverAddress)) throw new InviteCodeError('address', 'invalid server address');
  const certFingerprint = payload.slice(pos, pos + 32);
  pos += 32;
  const networkId = payload.slice(pos, pos + 16);
  pos += 16;
  const inviteKey = payload.slice(pos, pos + 32);
  pos += 32;
  const view = new DataView(payload.buffer, payload.byteOffset + pos, 8);
  const big = view.getBigUint64(0, false);
  if (big > BigInt('9223372036854775807')) throw new InviteCodeError('malformed', 'expires_at out of range');
  const expiresAt = Number(big);
  if (isZero(certFingerprint) || isZero(networkId) || isZero(inviteKey)) {
    throw new InviteCodeError('malformed', 'zero fingerprint, network_id or invite_key');
  }
  return { serverAddress, certFingerprint, networkId, inviteKey, expiresAt };
}
