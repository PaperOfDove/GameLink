import { describe, expect, it } from 'vitest';
import type { Service } from '../api/types';
import {
  hostKeyHint,
  normalizeHostKey,
  normalizeServerAddress,
  parsePort,
  ttlToExpiresAt,
  utf8ByteLength,
  validateDisplayName,
  validateServiceForm,
} from './validators';

const ZBASE = 'ybndrfg8ejkmcpqxot1uwisza345h769';
function mockHostKey(fill = 'n'): string {
  return `glhost_${fill.repeat(52)}`;
}

describe('validateDisplayName', () => {
  it('接受中英文与符号，拒绝空白、控制字符与超长名称', () => {
    expect(validateDisplayName('周末开黑', '网络名称')).toBeNull();
    expect(validateDisplayName('Minecraft 生存服 v2', '服务名称')).toBeNull();
    expect(validateDisplayName('   ', '网络名称')).toBe('请输入网络名称。');
    expect(validateDisplayName('a\u0001b', '服务名称')).toBe('服务名称不能包含控制字符。');
    expect(validateDisplayName('鸽'.repeat(32), '网络名称')).toBeNull(); // 96 字节
    expect(validateDisplayName('鸽'.repeat(33), '网络名称')).toContain('网络名称过长（最多 96 字节');
    expect(utf8ByteLength('Minecraft 生存服')).toBe(9 + 1 + 9);
  });

  it('支持自定义字节上限', () => {
    expect(validateDisplayName('abcdef', '备注', 5)).toContain('最多 5 字节');
    expect(validateDisplayName('abcde', '备注', 5)).toBeNull();
  });
});

describe('parsePort', () => {
  it('仅接受 1–65535 的十进制整数', () => {
    expect(parsePort('25565', '端口')).toEqual({ value: 25565, error: null });
    expect(parsePort('1', '端口')).toEqual({ value: 1, error: null });
    expect(parsePort('65535', '端口')).toEqual({ value: 65535, error: null });
    expect(parsePort('', '对外端口')).toEqual({ value: null, error: '请输入对外端口。' });
    expect(parsePort('0', '对外端口')?.error).toContain('1–65535');
    expect(parsePort('65536', '对外端口')).toEqual({ value: null, error: '对外端口超出范围，应为 1–65535。' });
    expect(parsePort('12a', '本地目标端口')).toEqual({ value: null, error: '本地目标端口必须是 1–65535 之间的整数。' });
    expect(parsePort('-1', '本地目标端口')?.error).toContain('整数');
    expect(parsePort('25.5', '本地目标端口')?.error).toContain('整数');
  });
});

describe('validateServiceForm', () => {
  const services: Service[] = [
    { id: 's1', name: 'Minecraft 生存服', protocol: 'tcp', localPort: 25565, externalPort: 25565 },
    { id: 's2', name: '基岩版', protocol: 'udp', localPort: 19132, externalPort: 19132 },
  ];
  const ctx = { services, maxServices: 32 };

  it('生成规范化输入', () => {
    const result = validateServiceForm(
      { name: '  新服务  ', protocol: 'tcp', localPort: '8080', externalPort: '18080' },
      ctx,
      'net-1',
    );
    expect(result.errors).toEqual({});
    expect(result.input).toEqual({
      networkId: 'net-1',
      name: '新服务',
      protocol: 'tcp',
      localPort: 8080,
      externalPort: 18080,
    });
  });

  it('同一协议下对外端口重复时报错，不同协议允许相同端口', () => {
    const conflict = validateServiceForm(
      { name: '冲突', protocol: 'tcp', localPort: '8080', externalPort: '25565' },
      ctx,
      'net-1',
    );
    expect(conflict.input).toBeNull();
    expect(conflict.errors.externalPort).toBe(
      '对外端口 25565 已被「Minecraft 生存服」占用（TCP），请更换对外端口。',
    );

    const udpSame = validateServiceForm(
      { name: 'UDP 同端口', protocol: 'udp', localPort: '25565', externalPort: '25565' },
      ctx,
      'net-1',
    );
    expect(udpSame.errors).toEqual({});
    expect(udpSame.input?.externalPort).toBe(25565);
  });

  it('汇总名称、端口与数量上限错误', () => {
    const result = validateServiceForm(
      { name: ' ', protocol: 'tcp', localPort: '', externalPort: '70000' },
      { services: [], maxServices: 0 },
      'net-1',
    );
    expect(result.input).toBeNull();
    expect(result.errors.name).toBe('请输入服务名称。');
    expect(result.errors.localPort).toBe('请输入本地目标端口。');
    expect(result.errors.externalPort).toBe('对外端口超出范围，应为 1–65535。');
    expect(result.errors.limit).toContain('服务数量上限（0 个）');
  });
});

describe('normalizeServerAddress', () => {
  it('补默认端口 443 并规范化', () => {
    expect(normalizeServerAddress('relay.example.com')).toEqual({ address: 'relay.example.com:443' });
    expect(normalizeServerAddress('  relay.example.com:8443  ')).toEqual({ address: 'relay.example.com:8443' });
    expect(normalizeServerAddress('203.0.113.10')).toEqual({ address: '203.0.113.10:443' });
    expect(normalizeServerAddress('[2001:db8::1]:443')).toEqual({ address: '[2001:db8::1]:443' });
    expect(normalizeServerAddress('2001:db8::1')).toEqual({ address: '[2001:db8::1]:443' });
  });

  it('拒绝协议前缀、空白、非法端口与非法字符', () => {
    expect(normalizeServerAddress('')?.error).toBe('请输入服务器地址。');
    expect(normalizeServerAddress('https://relay.example.com')?.error).toContain('无需填写 https:// 等前缀');
    expect(normalizeServerAddress('relay example.com')?.error).toContain('不能包含空格');
    expect(normalizeServerAddress('relay.example.com:0')?.error).toContain('端口号超出范围');
    expect(normalizeServerAddress('relay.example.com:65536')?.error).toContain('端口号超出范围');
    expect(normalizeServerAddress('relay.example.com:abc')?.error).toContain('端口号必须是数字');
    expect(normalizeServerAddress('relay.example.com:')?.error).toBe('端口号不能为空，应为 1–65535。');
    expect(normalizeServerAddress('relay.example.com:443:1')?.error).toContain('服务器地址格式不正确');
    expect(normalizeServerAddress(':443')?.error).toBe('服务器地址缺少主机名或 IP。');
    expect(normalizeServerAddress('relay/path:443')?.error).toContain('服务器主机名包含不允许的字符');
    expect(normalizeServerAddress('relay@home:443')?.error).toContain('服务器主机名包含不允许的字符');
    expect(normalizeServerAddress(`[2001:db8::1`).error).toContain('IPv6 地址格式');
    expect(normalizeServerAddress('[relay.example.com]:443')?.error).toContain('纯 IPv6');
    expect(normalizeServerAddress(`${'a'.repeat(260)}`)?.error).toContain('过长');
    const longHost = `${'a'.repeat(254)}:443`;
    expect(normalizeServerAddress(longHost)?.error).toContain('过长');
  });
});

describe('normalizeHostKey', () => {
  it('接受 glhost_ + 52 位 z-base-32 字符（大小写与首尾空白不敏感）', () => {
    const text = mockHostKey('n');
    expect(normalizeHostKey(`  ${text.toUpperCase()}  `)).toEqual({ key: text });
    const alphabet = `glhost_${ZBASE}${ZBASE.slice(0, 20)}`;
    expect(alphabet.length).toBe(7 + 52);
    const ok = normalizeHostKey(alphabet);
    expect(ok.key).toBe(alphabet);
    expect(ok.error).toBeUndefined();
  });

  it('给出针对性的格式错误', () => {
    expect(normalizeHostKey('')?.error).toBe('请输入建房密钥。');
    expect(normalizeHostKey('abc')?.error).toContain('应以 glhost_ 开头');
    expect(normalizeHostKey('glhost_abc')?.error).toBe('建房密钥长度不正确：glhost_ 后应恰好为 52 位字符（当前 3 位）。');
    expect(normalizeHostKey(`glhost_${'n'.repeat(51)}0`)?.error).toContain('包含无效字符');
    expect(normalizeHostKey(`glhost_${'y'.repeat(52)}`)?.error).toBe('建房密钥无效：不能使用全零密钥。');
  });

  it('掩码只保留末尾 4 位', () => {
    const key = `glhost_${'n'.repeat(48)}ab12`;
    expect(hostKeyHint(key)).toBe(`glhost_${'•'.repeat(12)}ab12`);
    expect(hostKeyHint(key)).not.toContain('nnnn');
  });
});

describe('ttlToExpiresAt', () => {
  it('按当前时间换算有效期档位，长期有效返回 0', () => {
    const now = Date.UTC(2026, 11, 23, 2, 0, 0);
    expect(ttlToExpiresAt('never', now)).toBe(0);
    expect(ttlToExpiresAt('1d', now)).toBe(Math.floor(now / 1000) + 86400);
    expect(ttlToExpiresAt('3d', now)).toBe(Math.floor(now / 1000) + 3 * 86400);
    expect(ttlToExpiresAt('7d', now)).toBe(Math.floor(now / 1000) + 7 * 86400);
  });
});
