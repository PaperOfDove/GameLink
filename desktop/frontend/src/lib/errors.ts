/** 把桥接层抛出的错误（Error / Wails 字符串拒绝）规范化为用户可读的中文提示。 */
export function errorMessage(err: unknown): string {
  if (typeof err === 'string' && err.trim()) return err.trim();
  if (err && typeof err === 'object' && 'message' in err) {
    const message = (err as { message?: unknown }).message;
    if (typeof message === 'string' && message.trim()) return message.trim();
  }
  return '操作失败，请稍后重试。';
}
