import { useState, type FormEvent } from 'react';
import { Download, KeyRound } from 'lucide-react';
import type { Network } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';

export interface ImportInviteModalProps {
  onClose: () => void;
  onImported: (network: Network) => void;
}

/** 导入新的 GLI2 邀请码加入网络（旧版 GLI1 邀请码不兼容，会被明确拒绝）。 */
export function ImportInviteModal({ onClose, onImported }: ImportInviteModalProps) {
  const { bridge, boot, refresh, toast } = useApp();
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    if (!code.trim()) {
      setError('请粘贴邀请码。');
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const network = await bridge.importInvite({ code: code.trim() });
      await refresh();
      toast('success', `已加入「${network.name}」，你的身份为访客；房主或管理员可以调整你的角色`);
      onImported(network);
      onClose();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="导入邀请码加入网络"
      subtitle="粘贴好友分享的 GLI2 邀请码。加入后你的身份一律为访客（可访问在线隧道，不能创建隧道或分享邀请码）。"
      icon={<KeyRound size={20} />}
      tone="violet"
      size="md"
      onClose={() => {
        if (!busy) onClose();
      }}
      busy={busy}
      onSubmit={(event) => void handleSubmit(event)}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button type="submit" variant="primary" icon={<Download size={16} />} loading={busy}>
            加入网络
          </Button>
        </>
      }
    >
      <div className="form-grid">
        <FormField
          label="邀请码（GLI2-…）"
          htmlFor="import-invite-code"
          error={error}
          hint="邀请码包含中继服务器地址、证书指纹与一次性邀请密钥；本机核对证书指纹后才会连接。旧版 GLI1 邀请码不兼容 v0.2.4，请向房主索取新的邀请码。"
        >
          <textarea
            id="import-invite-code"
            className={`input invite-input ${error ? 'has-error' : ''}`}
            value={code}
            rows={3}
            spellCheck={false}
            autoComplete="off"
            placeholder="GLI2-…"
            aria-invalid={Boolean(error)}
            data-autofocus
            onChange={(event) => {
              setCode(event.target.value);
              if (error) setError(null);
            }}
          />
        </FormField>

        <div className="v2-note v2-note--info">
          <span>
            <strong>加入一律为访客：</strong>通过邀请码加入的成员初始角色是访客；需要创建隧道或分享邀请码时，请让房主或管理员把你的角色调整为玩家或管理员。
          </span>
        </div>

        {boot.mode === 'mock' && boot.demo ? (
          <div className="v2-demo-fill">
            <Button variant="soft" size="sm" icon={<KeyRound size={14} />} onClick={() => setCode(boot.demo!.inviteCode)}>
              填入演示邀请码（加入「{boot.demo.networkName}」）
            </Button>
          </div>
        ) : null}
      </div>
    </Modal>
  );
}
