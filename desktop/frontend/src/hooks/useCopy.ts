import { useCallback, useEffect, useRef, useState } from 'react';
import { copyText } from '../lib/clipboard';

/** 复制到剪贴板并维护“已复制”反馈状态（按 key 区分同一页面内的多个复制目标）。 */
export function useCopy(resetMs = 2000): {
  copiedKey: string | null;
  copy: (text: string, key?: string) => Promise<boolean>;
} {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const timer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  const copy = useCallback(
    async (text: string, key: string = 'default'): Promise<boolean> => {
      const ok = await copyText(text);
      if (ok) {
        setCopiedKey(key);
        if (timer.current !== null) window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => setCopiedKey(null), resetMs);
      }
      return ok;
    },
    [resetMs],
  );

  return { copiedKey, copy };
}
