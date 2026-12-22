import type { ReactNode } from 'react';

export interface EmptyStateProps {
  icon: ReactNode;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  /** inline=卡片内嵌的虚线空状态；page=整页空状态。 */
  variant?: 'inline' | 'page';
}

export function EmptyState({ icon, title, description, action, variant = 'inline' }: EmptyStateProps) {
  return (
    <div className={`empty-state empty-state--${variant}`}>
      <div className="empty-state__icon" aria-hidden="true">
        {icon}
      </div>
      <div className="empty-state__title">{title}</div>
      {description ? <div className="empty-state__desc">{description}</div> : null}
      {action ? <div className="empty-state__action">{action}</div> : null}
    </div>
  );
}
