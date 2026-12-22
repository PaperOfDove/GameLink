import {
  useCallback,
  useEffect,
  useId,
  useRef,
  type FormEventHandler,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';

export type ModalTone = 'sakura' | 'violet' | 'danger' | 'warning' | 'neutral';

export interface ModalProps {
  title: string;
  subtitle?: string;
  icon?: ReactNode;
  tone?: ModalTone;
  size?: 'sm' | 'md' | 'lg';
  onClose: () => void;
  /** 提交/处理中：忽略 Esc、遮罩点击与关闭按钮。 */
  busy?: boolean;
  showClose?: boolean;
  role?: 'dialog' | 'alertdialog';
  /** 提供后，主体与底栏会被包在 <form> 内（底栏按钮可用 type="submit"）。 */
  onSubmit?: FormEventHandler<HTMLFormElement>;
  children: ReactNode;
  footer?: ReactNode;
}

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** 可访问的模态框：Portal 挂载、遮罩/ Esc 关闭、焦点圈闭与焦点恢复、背景滚动锁定。 */
export function Modal({
  title,
  subtitle,
  icon,
  tone = 'sakura',
  size = 'md',
  onClose,
  busy = false,
  showClose = true,
  role = 'dialog',
  onSubmit,
  children,
  footer,
}: ModalProps) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const subtitleId = useId();
  const onCloseRef = useRef(onClose);
  const busyRef = useRef(busy);
  onCloseRef.current = onClose;
  busyRef.current = busy;

  useEffect(() => {
    const dialog = dialogRef.current;
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    const target =
      dialog?.querySelector<HTMLElement>('[data-autofocus]') ??
      dialog?.querySelector<HTMLElement>(
        '.modal__body input:not([disabled]), .modal__body textarea:not([disabled]), .modal__body select:not([disabled])',
      ) ??
      dialog?.querySelector<HTMLElement>('.modal__footer button:not([disabled])') ??
      dialog;
    target?.focus({ preventScroll: true });

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        if (!busyRef.current) {
          event.preventDefault();
          event.stopPropagation();
          onCloseRef.current();
        }
        return;
      }
      if (event.key !== 'Tab') return;
      const root = dialogRef.current;
      if (!root) return;
      const nodes = Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (nodes.length === 0) {
        event.preventDefault();
        root.focus();
        return;
      }
      const first = nodes[0]!;
      const last = nodes[nodes.length - 1]!;
      const active = document.activeElement;
      if (event.shiftKey) {
        if (active === first || active === root || !root.contains(active)) {
          event.preventDefault();
          last.focus();
        }
      } else if (active === last || !root.contains(active)) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('keydown', onKeyDown, true);
      document.body.style.overflow = previousOverflow;
      previous?.focus?.({ preventScroll: true });
    };
  }, []);

  const handleOverlayDown = useCallback(
    (event: MouseEvent<HTMLDivElement>) => {
      if (event.target === event.currentTarget && !busyRef.current) onCloseRef.current();
    },
    [],
  );

  const content = (
    <>
      <div className="modal__body">{children}</div>
      {footer ? <footer className="modal__footer">{footer}</footer> : null}
    </>
  );

  return createPortal(
    <div className="modal-overlay" onMouseDown={handleOverlayDown}>
      <div
        ref={dialogRef}
        className={`modal modal--${size} modal--${tone}`}
        role={role}
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={subtitle ? subtitleId : undefined}
        tabIndex={-1}
      >
        <div className="modal__glow" aria-hidden="true" />
        <header className="modal__head">
          {icon ? (
            <div className="modal__icon" aria-hidden="true">
              {icon}
            </div>
          ) : null}
          <div className="modal__heading">
            <h2 id={titleId} className="modal__title">
              {title}
            </h2>
            {subtitle ? (
              <p id={subtitleId} className="modal__subtitle">
                {subtitle}
              </p>
            ) : null}
          </div>
          {showClose ? (
            <button
              type="button"
              className="icon-btn modal__close"
              aria-label="关闭对话框"
              onClick={onClose}
              disabled={busy}
            >
              <X size={18} />
            </button>
          ) : null}
        </header>
        {onSubmit ? (
          <form className="modal__form" onSubmit={onSubmit} noValidate>
            {content}
          </form>
        ) : (
          content
        )}
      </div>
    </div>,
    document.body,
  );
}
