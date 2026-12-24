/**
 * 昵称规范化与显示宽度校验 —— 与 `pkg/protocol/nickname.go` 的 `NicknameWidth` / `ValidateNickname`
 * 保持同一规则（后端仍会再次校验；前端用于即时反馈与预检）：
 *   - 先 trim（裁剪首尾空白），空串合法（表示未设置/清空）；
 *   - UTF-8 字节数 ≤ 128；显示宽度 ≤ 16；
 *   - ASCII/普通拉丁 = 1；中日韩文字、全角字符、常见 emoji = 2；
 *   - 组合记号、变体选择符与肤色修饰符 = 0；VS16 可把前面的窄字符提升为 emoji 宽 2；
 *   - ZWJ 连接的后续 emoji 同属一簇不重复计宽；国旗（区域指示符成对）合计宽 2；
 *   - 控制字符与除 ZWJ(U+200D) 外的不可见格式字符非法。
 */
export const MAX_NICKNAME_WIDTH = 16;
export const MAX_NICKNAME_BYTES = 128;

const RE_MN_ME = /^[\p{Mn}\p{Me}]$/u;
const RE_CONTROL_OR_FORMAT = /^[\p{Cc}\p{Cf}]$/u;
const RE_WHITESPACE = /^\p{White_Space}$/u;

function isSkinTone(r: number): boolean {
  return r >= 0x1f3fb && r <= 0x1f3ff;
}

function isRegionalIndicator(r: number): boolean {
  return r >= 0x1f1e6 && r <= 0x1f1ff;
}

function isEmojiWide(r: number): boolean {
  if (r >= 0x1f000 && r <= 0x1faff) return !isRegionalIndicator(r) && !isSkinTone(r);
  if (r >= 0x2600 && r <= 0x27bf) return true;
  if (r === 0x231a || r === 0x231b || r === 0x23f0 || r === 0x23f3) return true;
  if (r >= 0x23e9 && r <= 0x23ec) return true;
  if (r === 0x25fd || r === 0x25fe) return true;
  if (r >= 0x2b1b && r <= 0x2b1c) return true;
  return r === 0x2b50 || r === 0x2b55;
}

function isWideRune(r: number): boolean {
  return (
    (r >= 0x1100 && r <= 0x115f) ||
    r === 0x2329 ||
    r === 0x232a ||
    (r >= 0x2e80 && r <= 0x303e) ||
    (r >= 0x3041 && r <= 0x33ff) ||
    (r >= 0x3400 && r <= 0x4dbf) ||
    (r >= 0x4e00 && r <= 0x9fff) ||
    (r >= 0xa000 && r <= 0xa4cf) ||
    (r >= 0xa960 && r <= 0xa97f) ||
    (r >= 0xac00 && r <= 0xd7a3) ||
    (r >= 0xf900 && r <= 0xfaff) ||
    (r >= 0xfe10 && r <= 0xfe19) ||
    (r >= 0xfe30 && r <= 0xfe6f) ||
    (r >= 0xff00 && r <= 0xff60) ||
    (r >= 0xffe0 && r <= 0xffe6) ||
    (r >= 0x1b000 && r <= 0x1b2ff) ||
    (r >= 0x20000 && r <= 0x3fffd)
  );
}

export interface NicknameWidthResult {
  width: number;
  ok: boolean;
}

/** 计算显示宽度并报告是否不含控制/禁止的格式字符。 */
export function nicknameWidth(value: string): NicknameWidthResult {
  const ZWJ = 0x200d;
  const VS16 = 0xfe0f;
  let width = 0;
  let inEmojiCluster = false;
  let prevZWJ = false;
  let prevRI = false;
  let lastBaseWidth = 0;

  for (const ch of value) {
    const r = ch.codePointAt(0)!;
    if (r === ZWJ) {
      prevZWJ = true;
      prevRI = false;
      continue;
    }
    if (r === VS16) {
      if (lastBaseWidth === 1 && !inEmojiCluster) {
        width += 1;
        inEmojiCluster = true;
        lastBaseWidth = 2;
      }
      continue;
    }
    if (isSkinTone(r)) {
      if (inEmojiCluster) continue;
      width += 2;
      inEmojiCluster = true;
      lastBaseWidth = 2;
      prevRI = false;
      continue;
    }
    if (RE_MN_ME.test(ch)) continue;
    if (RE_CONTROL_OR_FORMAT.test(ch)) return { width: 0, ok: false };

    if (isRegionalIndicator(r)) {
      inEmojiCluster = false;
      prevZWJ = false;
      lastBaseWidth = 0;
      if (prevRI) {
        prevRI = false;
      } else {
        prevRI = true;
        width += 2;
      }
      continue;
    }
    prevRI = false;

    if (isEmojiWide(r)) {
      if (prevZWJ && inEmojiCluster) {
        prevZWJ = false;
        lastBaseWidth = 0;
        continue;
      }
      width += 2;
      inEmojiCluster = true;
      prevZWJ = false;
      lastBaseWidth = 2;
      continue;
    }
    prevZWJ = false;
    inEmojiCluster = false;
    if (isWideRune(r)) {
      width += 2;
      lastBaseWidth = 2;
    } else {
      width += 1;
      lastBaseWidth = 1;
    }
  }
  return { width, ok: true };
}

export function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

/** 规范化（trim 首尾 Unicode 空白），不做其它改写。 */
export function normalizeNickname(raw: string): string {
  return raw.trim();
}

export interface NicknameValidation {
  normalized: string;
  width: number;
  /** 校验错误的中文提示；无错误为 null。 */
  error: string | null;
}

/** 校验并返回规范化昵称；空串合法（表示清空昵称）。 */
export function validateNickname(raw: string): NicknameValidation {
  const normalized = normalizeNickname(raw ?? '');
  if (normalized === '') return { normalized, width: 0, error: null };
  if (utf8ByteLength(normalized) > MAX_NICKNAME_BYTES) {
    return { normalized, width: 0, error: `昵称过长（最多 ${MAX_NICKNAME_BYTES} 字节）。` };
  }
  const { width, ok } = nicknameWidth(normalized);
  if (!ok) {
    return { normalized, width: 0, error: '昵称不能包含控制字符或不可见格式字符。' };
  }
  if (width > MAX_NICKNAME_WIDTH) {
    return {
      normalized,
      width,
      error: `昵称过宽：当前 ${width} 列，最多 ${MAX_NICKNAME_WIDTH} 列（中文/全角/emoji 每字 2 列，ASCII 每字 1 列）。`,
    };
  }
  return { normalized, width, error: null };
}

export function isValidNickname(raw: string): boolean {
  return validateNickname(raw).error === null;
}

/** 首尾是否含 Unicode 空白（供 UI 提示；校验前会先规范化）。 */
export function hasSurroundingWhitespace(raw: string): boolean {
  const chars = Array.from(raw);
  if (chars.length === 0) return false;
  return RE_WHITESPACE.test(chars[0]!) || RE_WHITESPACE.test(chars[chars.length - 1]!);
}
