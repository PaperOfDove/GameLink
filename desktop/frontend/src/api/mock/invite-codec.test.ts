import { describe, expect, it } from 'vitest';
import { hexToBytes } from './random';
import {
  InviteCodeError,
  decodeInviteCode,
  encodeInviteCode,
  zbase32Decode,
  zbase32Encode,
  type InvitePayload,
} from './invite-codec';

function payload(): InvitePayload {
  return {
    serverAddress: 'relay.example.com:443',
    certFingerprint: Uint8Array.from({ length: 32 }, (_, i) => i),
    networkId: Uint8Array.from({ length: 16 }, (_, i) => 0x20 + i),
    inviteKey: Uint8Array.from({ length: 32 }, (_, i) => 0x30 + i),
    expiresAt: 1798077600,
  };
}

/** 由仓库根 pkg/invite + pkg/zbase32（Go 1.27.5）对相同载荷生成的标准答案向量。 */
const PROTOCOL_VECTOR =
  'GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyyb-yeboe-begyh-ry1no-mbogo-hdaon-rjbgf-yinam-toge4-dcqb4-8o9ry-o1re3-rrwun-qkbjf-ei1am-jqfha-dnctu-go4uc-p3a8r-7dsxb-78a9w-yokne-pnrkt-18jbr-ww14c-ji8r6-yyyyy-ygsmd-hwbco-hxqto-a';

describe('z-base-32', () => {
  it('编码结果只使用规范字母表并可往返', () => {
    const bytes = Uint8Array.from([0, 1, 2, 250, 255, 128, 64]);
    const text = zbase32Encode(bytes);
    expect(text).toMatch(/^[ybndrfg8ejkmcpqxot1uwisza345h769]+$/);
    expect(Array.from(zbase32Decode(text))).toEqual(Array.from(bytes));
  });

  it('全零字节编码为全 y', () => {
    expect(zbase32Encode(new Uint8Array(32))).toBe('y'.repeat(52));
  });

  it('拒绝字母表外字符与非规范填充', () => {
    expect(() => zbase32Decode('y0')).toThrow(InviteCodeError);
    expect(() => zbase32Decode('yyy')).toThrow(InviteCodeError);
  });
});

describe('邀请码 v1 编解码（与 Go pkg/invite 对齐）', () => {
  it('确定性载荷生成与 Go 规范完全一致的标准答案向量', () => {
    const code = encodeInviteCode(payload());
    expect(code).toBe(PROTOCOL_VECTOR);
    expect(code.startsWith('GLI1-')).toBe(true);
    // 每 5 个字符一组、各组以 '-' 分隔。
    const groups = code.slice(5).split('-');
    expect(groups.every((g) => g.length === 5 || g === groups[groups.length - 1])).toBe(true);
    expect(groups[groups.length - 1]!.length).toBeLessThanOrEqual(5);
  });

  it('可解码回原始字段', () => {
    const decoded = decodeInviteCode(PROTOCOL_VECTOR);
    expect(decoded.serverAddress).toBe('relay.example.com:443');
    expect(decoded.certFingerprint).toEqual(payload().certFingerprint);
    expect(decoded.networkId).toEqual(payload().networkId);
    expect(decoded.inviteKey).toEqual(payload().inviteKey);
    expect(decoded.expiresAt).toBe(1798077600);
  });

  it('容忍大小写、空白、换行与多余的连字符', () => {
    const messy = `  ${PROTOCOL_VECTOR.toLowerCase().slice(0, 40)}\n ${PROTOCOL_VECTOR
      .slice(40)
      .toUpperCase()
      .replaceAll('-', ' - ')}  \r\n`;
    const decoded = decodeInviteCode(messy);
    expect(decoded.serverAddress).toBe('relay.example.com:443');
  });

  it('拒绝格式错误、校验和错误与不支持的版本', () => {
    try {
      decodeInviteCode('not-an-invite');
      throw new Error('should fail');
    } catch (err) {
      expect(err).toBeInstanceOf(InviteCodeError);
      expect((err as InviteCodeError).code).toBe('malformed');
    }

    const tampered = PROTOCOL_VECTOR.slice(0, 30) + (PROTOCOL_VECTOR[30] === 'y' ? 'b' : 'y') + PROTOCOL_VECTOR.slice(31);
    try {
      decodeInviteCode(tampered);
      throw new Error('should fail');
    } catch (err) {
      expect(err).toBeInstanceOf(InviteCodeError);
      expect((err as InviteCodeError).code).toBe('checksum');
    }

    try {
      decodeInviteCode('GLI2-' + PROTOCOL_VECTOR.slice(5));
      throw new Error('should fail');
    } catch (err) {
      expect(err).toBeInstanceOf(InviteCodeError);
      expect((err as InviteCodeError).code).toBe('version');
    }

    expect(() => decodeInviteCode('')).toThrow(InviteCodeError);
    expect(() => decodeInviteCode('GLI1-中文')).toThrow(InviteCodeError);
  });

  it('长期有效（expiresAt=0）可正确往返，变更加密字段会改变邀请码', () => {
    const inv = payload();
    inv.expiresAt = 0;
    const code = encodeInviteCode(inv);
    expect(decodeInviteCode(code).expiresAt).toBe(0);
    const other = payload();
    other.inviteKey = hexToBytes('ff'.repeat(32));
    expect(encodeInviteCode(other)).not.toBe(PROTOCOL_VECTOR);
  });

  it('拒绝非法输入载荷', () => {
    const base = payload();
    expect(() => encodeInviteCode({ ...base, serverAddress: '' })).toThrow(InviteCodeError);
    expect(() => encodeInviteCode({ ...base, certFingerprint: new Uint8Array(31) })).toThrow(InviteCodeError);
    expect(() => encodeInviteCode({ ...base, networkId: new Uint8Array(16) })).toThrow(InviteCodeError);
    expect(() => encodeInviteCode({ ...base, expiresAt: -1 })).toThrow(InviteCodeError);
  });
});
