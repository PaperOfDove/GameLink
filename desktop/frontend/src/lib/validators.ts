import type { Protocol, Tunnel } from '../api/types';
import { utf8ByteLength } from './nickname';

export const ZBASE32_ALPHABET = 'ybndrfg8ejkmcpqxot1uwisza345h769';
const ZBASE32_SET = new Set(ZBASE32_ALPHABET.split(''));
export const HOST_KEY_PREFIX = 'glhost_';
export const HOST_KEY_RAW_CHARS = 52;

export { utf8ByteLength };

/** 校验网络名/隧道名/设备名：非空、无控制字符、UTF-8 ≤ 96 字节。 */
export function validateDisplayName(value: string, label: string, maxBytes = 96): string | null {
  const trimmed = (value ?? '').trim();
  if (!trimmed) return `请输入${label}。`;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(trimmed)) return `${label}不能包含控制字符。`;
  if (utf8ByteLength(trimmed) > maxBytes) {
    const approx = maxBytes === 96 ? '约 32 个汉字' : `${maxBytes} 字节`;
    return `${label}过长（最多 ${maxBytes} 字节，${approx}）。`;
  }
  return null;
}

export interface ParsedPort {
  value: number | null;
  error: string | null;
}

/** 端口输入：1–65535 的十进制整数。 */
export function parsePort(raw: string, label: string): ParsedPort {
  const value = (raw ?? '').trim();
  if (value === '') return { value: null, error: `请输入${label}。` };
  if (!/^\d+$/.test(value)) return { value: null, error: `${label}必须是 1–65535 之间的整数。` };
  const port = Number(value);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return { value: null, error: `${label}超出范围，应为 1–65535。` };
  }
  return { value: port, error: null };
}

/* ------------------------------ 隧道参数 ------------------------------ */

export interface TunnelFormValues {
  name: string;
  protocol: Protocol;
  localPort: string;
  externalPort: string;
}

export interface TunnelFormContext {
  tunnels: Tunnel[];
  /** 网络总上限（limits.maxTunnelsPerNetwork）。 */
  maxTunnels: number;
  /** 玩家每人自有声明上限（PlayerTunnelQuota=2）。 */
  playerQuota: number;
  /** 操作者当前角色及成员 ID（用于预检配额）。 */
  actorRole: number;
  actorMemberId: string;
  /** 编辑已有隧道时传其 serviceId；新建时为 undefined。 */
  editingServiceId?: string;
}

export interface TunnelFormErrors {
  name?: string;
  protocol?: string;
  localPort?: string;
  externalPort?: string;
  limit?: string;
  quota?: string;
}

export interface TunnelParams {
  name: string;
  protocol: Protocol;
  localPort: number;
  externalPort: number;
}

export interface TunnelFormResult {
  errors: TunnelFormErrors;
  params: TunnelParams | null;
}

/**
 * 校验“创建/编辑隧道”表单（与协议 ValidateTunnelParams 及服务端约束同规则，仅作前端预检）：
 *  - 名称合法；协议 tcp/udp；端口 1..65535；
 *  - 对外端口冲突：(protocol, externalPort) 在同网络所有其他隧道中唯一（TCP 与 UDP 可同端口）；
 *  - 网络总上限；玩家每人最多 2 条自有声明（编辑已有隧道不增加计数）。
 */
export function validateTunnelForm(values: TunnelFormValues, ctx: TunnelFormContext): TunnelFormResult {
  const errors: TunnelFormErrors = {};
  const name = (values.name ?? '').trim();
  const nameError = validateDisplayName(values.name, '隧道名称');
  if (nameError) errors.name = nameError;
  if (values.protocol !== 'tcp' && values.protocol !== 'udp') {
    errors.protocol = '协议仅支持 TCP 或 UDP。';
  }
  const local = parsePort(values.localPort, '本地目标端口');
  if (local.error) errors.localPort = local.error;
  const external = parsePort(values.externalPort, '对外端口');
  if (external.error) errors.externalPort = external.error;

  const editing = ctx.editingServiceId !== undefined;
  const others = ctx.tunnels.filter((t) => t.serviceId !== ctx.editingServiceId);

  if (!editing) {
    if (ctx.tunnels.length >= ctx.maxTunnels) {
      errors.limit = `已达到网络隧道总上限（${ctx.maxTunnels} 条）。`;
    }
    if (ctx.actorRole === 3) {
      const ownCount = ctx.tunnels.filter(
        (t) => t.ownerType === 'member' && t.ownerId === ctx.actorMemberId,
      ).length;
      if (ownCount >= ctx.playerQuota) {
        errors.quota = `玩家每人最多创建 ${ctx.playerQuota} 条隧道（配额已满，请先删除自己的旧隧道）。`;
      }
    }
  }

  if (external.value !== null) {
    const conflict = others.find((t) => t.protocol === values.protocol && t.externalPort === external.value);
    if (conflict) {
      errors.externalPort = `外部端口 ${external.value} 冲突：「${conflict.name}」已占用 ${values.protocol.toUpperCase()} :${external.value}（同一网络内同协议的外部端口必须唯一），请更换对外端口。`;
    }
  }

  const hasErrors = Object.keys(errors).length > 0;
  if (hasErrors || local.value === null || external.value === null) {
    return { errors, params: null };
  }
  return {
    errors,
    params: { name, protocol: values.protocol, localPort: local.value, externalPort: external.value },
  };
}

/* ------------------------------ 服务器地址 / 建房密钥 ------------------------------ */

export type AddressResult = { address: string; error?: undefined } | { address?: undefined; error: string };

function isIPv6Literal(value: string): boolean {
  if (value.length < 2 || value.length > 45) return false;
  if (!/^[0-9A-Fa-f:.]+$/.test(value)) return false;
  const colons = (value.match(/:/g) ?? []).length;
  if (colons < 2) return false;
  if (value.includes(':::')) return false;
  if ((value.match(/::/g) ?? []).length > 1) return false;
  return true;
}

/**
 * 规范化服务器地址为 host:port：
 *  - 省略端口时补默认 443；
 *  - 裸 IPv6 自动加方括号；
 *  - 拒绝协议前缀、空白、非法端口与非法字符。
 */
export function normalizeServerAddress(rawInput: string): AddressResult {
  const raw = (rawInput ?? '').trim();
  if (!raw) return { error: '请输入服务器地址。' };
  // eslint-disable-next-line no-control-regex
  if (/[\s\u0000-\u001f\u007f]/.test(raw)) return { error: '服务器地址不能包含空格或控制字符。' };
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(raw)) {
    return { error: '服务器地址格式应为 host:port，例如 relay.example.com:443（无需填写 https:// 等前缀）。' };
  }
  if (raw.length > 255) return { error: '服务器地址过长（最多 255 个字符）。' };

  let host = '';
  let portStr = '443';
  let hasExplicitBrackets = false;

  if (raw.startsWith('[')) {
    hasExplicitBrackets = true;
    const m = /^\[([^\]]+)\](?::(.*))?$/.exec(raw);
    if (!m) return { error: 'IPv6 地址格式应为 [地址]:端口，例如 [2001:db8::1]:443。' };
    host = m[1]!;
    if (m[2] !== undefined) portStr = m[2];
    if (!isIPv6Literal(host)) return { error: '方括号内应为纯 IPv6 地址，例如 [2001:db8::1]:443。' };
  } else {
    const colons = (raw.match(/:/g) ?? []).length;
    if (colons === 0) {
      host = raw;
    } else if (colons === 1) {
      const idx = raw.indexOf(':');
      host = raw.slice(0, idx);
      portStr = raw.slice(idx + 1);
    } else if (isIPv6Literal(raw)) {
      host = raw;
    } else {
      return { error: '服务器地址格式不正确，应为 host:port（IPv6 请使用方括号，例如 [2001:db8::1]:443）。' };
    }
  }

  if (!host) return { error: '服务器地址缺少主机名或 IP。' };
  if (host.length > 253) return { error: '服务器主机名过长。' };
  if (/[/\\?#@[\]%]/.test(host)) return { error: '服务器主机名包含不允许的字符。' };
  if (!/^[A-Za-z0-9._:-]+$/.test(host)) {
    return { error: '服务器主机名只能包含字母、数字、点、连字符、下划线或冒号（IPv6）。' };
  }
  if (portStr === '') return { error: '端口号不能为空，应为 1–65535。' };
  if (!/^\d+$/.test(portStr)) return { error: '端口号必须是数字，范围为 1–65535。' };
  const port = Number(portStr);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return { error: '端口号超出范围，应为 1–65535。' };
  }
  const hostOut = hasExplicitBrackets || host.includes(':') ? `[${host}]` : host;
  const address = `${hostOut}:${port}`;
  if (address.length > 255) return { error: '服务器地址过长（最多 255 个字符）。' };
  return { address };
}

/** 校验建房密钥文本：glhost_ + 52 位 z-base-32（大小写不敏感，返回规范化小写）。 */
export function normalizeHostKey(
  rawInput: string,
): { key: string; error?: undefined } | { key?: undefined; error: string } {
  const key = (rawInput ?? '').trim().toLowerCase();
  if (!key) return { error: '请输入建房密钥。' };
  if (!key.startsWith(HOST_KEY_PREFIX)) {
    return { error: '建房密钥格式不正确：应以 glhost_ 开头，后接 52 位 z-base-32 字符。' };
  }
  const body = key.slice(HOST_KEY_PREFIX.length);
  if (body.length !== HOST_KEY_RAW_CHARS) {
    return {
      error: `建房密钥长度不正确：glhost_ 后应恰好为 ${HOST_KEY_RAW_CHARS} 位字符（当前 ${body.length} 位）。`,
    };
  }
  for (const ch of body) {
    if (!ZBASE32_SET.has(ch)) {
      return {
        error:
          '建房密钥包含无效字符：仅允许 z-base-32 字母表（y b n d r f g 8 e j k m c p q x o t 1 u w i s z a 3 4 5 h 7 6 9）。',
      };
    }
  }
  if (body === 'y'.repeat(HOST_KEY_RAW_CHARS)) {
    return { error: '建房密钥无效：不能使用全零密钥。' };
  }
  return { key };
}

/** 生成建房密钥掩码，只保留末尾 4 位。 */
export function hostKeyHint(key: string): string {
  const normalized = key.trim().toLowerCase();
  const tail = normalized.slice(-4);
  return `${HOST_KEY_PREFIX}${'•'.repeat(12)}${tail}`;
}
