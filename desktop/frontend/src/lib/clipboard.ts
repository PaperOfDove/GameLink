/** 剪贴板写入：优先 Wails 运行期 API，其次 navigator.clipboard，最后 textarea 回退。 */
export async function copyText(text: string): Promise<boolean> {
  try {
    const runtime = window.runtime;
    if (runtime?.ClipboardSetText) {
      const ok = await runtime.ClipboardSetText(text);
      if (ok !== false) return true;
    }
  } catch {
    /* 继续尝试浏览器 API */
  }
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* 继续尝试回退方案 */
  }
  try {
    if (typeof document === 'undefined') return false;
    const area = document.createElement('textarea');
    area.value = text;
    area.setAttribute('readonly', '');
    area.style.position = 'fixed';
    area.style.top = '-1000px';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    const ok = document.execCommand('copy');
    area.remove();
    return ok;
  } catch {
    return false;
  }
}
