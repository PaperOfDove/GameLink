import type { ReactNode } from 'react';
import { CircleHelp, TriangleAlert } from 'lucide-react';
import { Button } from './Button';
import { Modal, type ModalTone } from './Modal';

export interface ConfirmDialogProps {
  title: string;
  message: ReactNode;
  /** 补充说明（如：踢人不会吊销邀请码）。 */
  detail?: ReactNode;
  confirmLabel: string;
  cancelLabel?: string;
  tone?: 'danger' | 'primary' | 'warning';
  icon?: ReactNode;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** 二次确认对话框：默认聚焦“取消”，危险操作使用 danger 色调。 */
export function ConfirmDialog({
  title,
  message,
  detail,
  confirmLabel,
  cancelLabel = '取消',
  tone = 'primary',
  icon,
  busy = false,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const modalTone: ModalTone = tone === 'primary' ? 'sakura' : tone;
  const leadingIcon = icon ?? (tone === 'danger' ? <TriangleAlert size={20} /> : <CircleHelp size={20} />);
  return (
    <Modal
      title={title}
      size="sm"
      tone={modalTone}
      icon={leadingIcon}
      onClose={onCancel}
      busy={busy}
      role="alertdialog"
      footer={
        <>
          <Button variant="secondary" onClick={onCancel} disabled={busy} data-autofocus>
            {cancelLabel}
          </Button>
          <Button
            variant={tone === 'danger' ? 'danger' : 'primary'}
            onClick={onConfirm}
            loading={busy}
          >
            {confirmLabel}
          </Button>
        </>
      }
    >
      <div className="confirm">
        <p className="confirm__message">{message}</p>
        {detail ? <div className="confirm__detail">{detail}</div> : null}
      </div>
    </Modal>
  );
}
