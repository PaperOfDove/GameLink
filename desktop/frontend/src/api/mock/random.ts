/** 随机数与 hex 工具（浏览器 / Node 测试环境通用，不依赖 Wails 运行时）。 */

export function randomBytes(length: number): Uint8Array {
  const out = new Uint8Array(length);
  const c = globalThis.crypto;
  if (c && typeof c.getRandomValues === 'function') {
    for (let offset = 0; offset < length; offset += 65536) {
      c.getRandomValues(out.subarray(offset, Math.min(length, offset + 65536)));
    }
    return out;
  }
  for (let i = 0; i < length; i += 1) out[i] = Math.floor(Math.random() * 256);
  return out;
}

export function bytesToHex(bytes: Uint8Array): string {
  let out = '';
  for (const b of bytes) out += b.toString(16).padStart(2, '0');
  return out;
}

export function hexToBytes(hex: string): Uint8Array {
  const clean = hex.trim().toLowerCase();
  if (clean.length % 2 !== 0 || !/^[0-9a-f]*$/.test(clean)) {
    throw new Error('invalid hex string');
  }
  const out = new Uint8Array(clean.length / 2);
  for (let i = 0; i < out.length; i += 1) out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  return out;
}

export function randomHex(byteLength: number): string {
  return bytesToHex(randomBytes(byteLength));
}

export function randomInt(min: number, max: number): number {
  const span = max - min + 1;
  return min + (randomBytes(4).reduce((acc, b) => (acc * 256 + b) % span, 0) % span);
}
