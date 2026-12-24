import { describe, expect, it } from 'vitest';
import {
  MAX_NICKNAME_WIDTH,
  hasSurroundingWhitespace,
  nicknameWidth,
  normalizeNickname,
  validateNickname,
} from './nickname';

describe('昵称宽度算法（与 pkg/protocol/nickname.go 对齐）', () => {
  it('ASCII 每字 1 列：16 个合法、17 个超宽', () => {
    expect(MAX_NICKNAME_WIDTH).toBe(16);
    expect(nicknameWidth('a'.repeat(16))).toEqual({ width: 16, ok: true });
    expect(validateNickname('a'.repeat(16)).error).toBeNull();
    expect(validateNickname('a'.repeat(17)).error).toContain('17 列');
    expect(validateNickname('a'.repeat(128)).error).toContain('最多 16 列');
  });

  it('中文 / 全角 / 常见 emoji 每字 2 列：8 个合法、9 个超宽', () => {
    expect(nicknameWidth('小明').width).toBe(4);
    expect(validateNickname('汉'.repeat(8)).error).toBeNull();
    expect(validateNickname('汉'.repeat(9)).error).toContain('最多 16 列');
    expect(nicknameWidth('ＡＢ').width).toBe(4);
    expect(nicknameWidth('😀').width).toBe(2);
    expect(validateNickname('😀'.repeat(8)).error).toBeNull();
    expect(validateNickname('😀'.repeat(9)).error).not.toBeNull();
    expect(nicknameWidth('mixed小明AB').width).toBe(5 + 4 + 2);
  });

  it('混合宽度按列相加；16 列边界', () => {
    expect(nicknameWidth('ab中文ab中文abcd').width).toBe(16);
    expect(validateNickname('ab中文ab中文abcd').error).toBeNull();
    expect(validateNickname('abcd中文abcd中文abX').error).not.toBeNull();
  });

  it('组合记号、ZWJ 簇、肤色修饰符、VS16 与国旗不计重复宽度', () => {
    expect(nicknameWidth('e\u0301').width).toBe(1); // e + combining acute
    expect(nicknameWidth('👨‍👩‍👧‍👦').width).toBe(2); // ZWJ 家庭
    expect(nicknameWidth('👩‍💻').width).toBe(2); // ZWJ 职业
    expect(nicknameWidth('👍🏽').width).toBe(2); // 肤色修饰符
    expect(nicknameWidth('❤️').width).toBe(2); // VS16 提升为 emoji
    expect(nicknameWidth('1️⃣').width).toBe(2); // keycap
    expect(nicknameWidth('🇨🇳').width).toBe(2); // 区域指示符成对
    expect(nicknameWidth('🇨🇳🇯🇵').width).toBe(4);
    expect(validateNickname('👨‍👩‍👧‍👦'.repeat(5)).error).toBeNull(); // 5×25=125 字节，宽 10
    expect(validateNickname('👨‍👩‍👧‍👦'.repeat(6)).error).toContain('128 字节'); // 字节上限先于宽度触发
  });

  it('trim 首尾空白；空昵称合法；ZWNJ/控制字符非法', () => {
    expect(normalizeNickname('  小明  ')).toBe('小明');
    expect(validateNickname('  小明  ').normalized).toBe('小明');
    expect(validateNickname('   ')).toEqual({ normalized: '', width: 0, error: null });
    expect(validateNickname('').error).toBeNull();
    expect(validateNickname('a\u0007b').error).toContain('控制字符');
    expect(nicknameWidth('a\u0007b').ok).toBe(false);
    expect(validateNickname('a\u200cb').error).toContain('不可见格式字符'); // U+200C ZWNJ 不允许
    expect(validateNickname('a\u200db').error).toBeNull(); // ZWJ 允许
    expect(hasSurroundingWhitespace(' 小明')).toBe(true);
    expect(hasSurroundingWhitespace('小明')).toBe(false);
  });
});
