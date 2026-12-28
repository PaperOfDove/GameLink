import type { ReactNode } from 'react';

export type BadgeTone = 'success' | 'muted' | 'warning' | 'danger' | 'info';

/** 扩展管理页与虚拟局域网页共用的状态徽标。 */
export function ExtTag({ tone, children, testId }: { tone: BadgeTone; children: ReactNode; testId?: string }) {
  return (
    <span className={`v2-tag v2-tag--${tone}`} data-testid={testId}>
      {children}
    </span>
  );
}
