import { LoaderCircle } from 'lucide-react';
import type { NetworkStatus } from '../api/types';
import { NETWORK_STATUS_META } from '../lib/format';

export interface StatusPillProps {
  status: NetworkStatus;
  /** 过渡态文案覆盖，例如“正在停止”。 */
  label?: string;
  /** 色调覆盖：例如成员网络在线但房主离线时用 warning 提示。 */
  tone?: 'success' | 'muted' | 'pending' | 'warning' | 'danger';
}

/** 网络运行状态胶囊：运行中 / 已停止 / 连接中 / 重连中 / 异常。 */
export function StatusPill({ status, label, tone }: StatusPillProps) {
  const meta = NETWORK_STATUS_META[status];
  const resolvedTone = tone ?? meta.tone;
  const pending = resolvedTone === 'pending';
  return (
    <span className={`status-pill status-pill--${resolvedTone}`} data-status={status}>
      {pending ? (
        <LoaderCircle size={12} className="spin status-pill__spin" aria-hidden="true" />
      ) : (
        <span className="status-pill__dot" aria-hidden="true" />
      )}
      <span className="status-pill__label">{label ?? meta.label}</span>
    </span>
  );
}
