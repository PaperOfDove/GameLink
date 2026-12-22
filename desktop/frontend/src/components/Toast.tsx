import { CheckCircle2, CircleAlert, Info, TriangleAlert, X } from 'lucide-react';
import { useApp } from '../app/context';
import type { ToastKind } from '../app/context';

const ICONS: Record<ToastKind, typeof CheckCircle2> = {
  success: CheckCircle2,
  error: CircleAlert,
  info: Info,
  warning: TriangleAlert,
};

/** 右下角浮动通知栈（aria-live 播报）。 */
export function ToastStack() {
  const { toasts, dismissToast } = useApp();
  return (
    <div className="toast-stack" role="region" aria-label="通知" aria-live="polite">
      {toasts.map((toast) => {
        const Icon = ICONS[toast.kind];
        return (
          <div
            key={toast.id}
            className={`toast toast--${toast.kind}`}
            role={toast.kind === 'error' ? 'alert' : 'status'}
            data-testid="toast"
          >
            <span className="toast__icon" aria-hidden="true">
              <Icon size={18} />
            </span>
            <div className="toast__content">
              {toast.title ? <div className="toast__title">{toast.title}</div> : null}
              <div className="toast__message">{toast.message}</div>
            </div>
            <button
              type="button"
              className="toast__close"
              aria-label="关闭通知"
              onClick={() => dismissToast(toast.id)}
            >
              <X size={14} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
