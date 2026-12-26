import { useEffect, useId, useState } from 'react';
import { PanelBottomClose, Power, X } from 'lucide-react';
import type { CloseAction } from '../api/types';
import { useApp } from '../app/context';
import { Button } from './Button';
import { Modal } from './Modal';

export interface CloseBehaviorDialogProps {
  /** 每次收到关闭请求时递增，用于重置“不再询问”勾选状态（默认不勾选）。 */
  requestKey: number;
  /** 关闭弹窗（用户已作出选择或取消）。 */
  onResolved: (action: CloseAction, remember: boolean) => void;
}

/**
 * 主窗口关闭询问弹窗（偏好为“每次询问”时由 X 关闭触发）：
 *  - 两个按钮：“最小化到托盘”（默认焦点）与“关闭客户端”；
 *  - 复选框“不再询问”：未勾选则下次继续询问；勾选后把本次选择持久化为关闭偏好；
 *  - 可访问性：role=alertdialog、焦点圈闭、Esc = 安全的“最小化到托盘”、键盘可达。
 */
export function CloseBehaviorDialog({ requestKey, onResolved }: CloseBehaviorDialogProps) {
  const { bridge, toast } = useApp();
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState<CloseAction | null>(null);
  const checkboxId = useId();
  const hintId = useId();

  useEffect(() => {
    setRemember(false);
    setBusy(null);
  }, [requestKey]);

  const choose = async (action: CloseAction) => {
    if (busy) return;
    setBusy(action);
    try {
      await bridge.resolveClose({ action, remember });
      onResolved(action, remember);
      toast(
        'info',
        action === 'tray'
          ? remember
            ? '已最小化到托盘，下次将直接最小化'
            : '已最小化到托盘，连接与隧道保持畅通'
          : remember
            ? '已退出 Game Link，下次将直接退出'
            : '正在退出 Game Link，将断开全部连接',
      );
    } catch (err) {
      setBusy(null);
      toast('error', `关闭操作失败：${err instanceof Error ? err.message : '请稍后重试'}`);
    }
  };

  return (
    <Modal
      title="关闭 Game Link？"
      subtitle="请选择关闭主窗口时要执行的操作。"
      icon={<PanelBottomClose size={20} />}
      tone="warning"
      size="sm"
      role="alertdialog"
      showClose={false}
      busy={busy !== null}
      onClose={() => void choose('tray')}
      footer={
        <>
          <Button
            variant="secondary"
            icon={<Power size={15} />}
            loading={busy === 'quit'}
            disabled={busy !== null}
            onClick={() => void choose('quit')}
          >
            关闭客户端
          </Button>
          <Button
            variant="primary"
            icon={<PanelBottomClose size={15} />}
            loading={busy === 'tray'}
            disabled={busy !== null}
            data-autofocus
            onClick={() => void choose('tray')}
          >
            最小化到托盘
          </Button>
        </>
      }
    >
      <div className="confirm close-dialog">
        <p className="confirm__message">
          <strong>最小化到托盘</strong>：隐藏主窗口，Game Link 继续在后台运行，连接与隧道不中断；单击或双击托盘图标即可恢复窗口。
        </p>
        <div className="confirm__detail">
          <strong>关闭客户端</strong>：真正退出 Game Link，断开全部连接并停止本地转发；网络仍保留在中继服务器上，下次启动后重新连接。
        </div>
        <div className="close-dialog__remember">
          <input
            id={checkboxId}
            type="checkbox"
            checked={remember}
            disabled={busy !== null}
            aria-describedby={hintId}
            onChange={(event) => setRemember(event.target.checked)}
          />
          <label htmlFor={checkboxId}>不再询问，记住我的选择</label>
        </div>
        <p className="close-dialog__hint" id={hintId}>
          不勾选则下次仍会询问；勾选后，本次选择会保存为“设置 → 关闭主窗口时”的偏好，可随时改回“每次询问”。
        </p>
        <p className="close-dialog__esc">
          <X size={13} aria-hidden="true" /> 按 Esc 等同于“最小化到托盘”。
        </p>
      </div>
    </Modal>
  );
}
