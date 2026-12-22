import { useState, type FormEvent } from 'react';
import { Download, FlaskConical, Link2, ShieldCheck, Ticket, Wand2 } from 'lucide-react';
import { bridge } from '../../api';
import type { Network } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';

export interface ImportInviteModalProps {
  onClose: () => void;
  onImported?: (network: Network) => void;
}

/** 导入邀请码：校验并自动生成成员网络的回环连接地址与服务器配置。 */
export function ImportInviteModal({ onClose, onImported }: ImportInviteModalProps) {
  const { boot, refresh, toast } = useApp();
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const inputId = 'import-invite-code';
  const demo = boot.mode === 'mock' ? boot.demo : null;

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) return;
    const trimmed = code.trim();
    if (!trimmed) {
      setError('请粘贴邀请码。');
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const network = await bridge.importInvite({ code: trimmed });
      await refresh();
      toast(
        'success',
        network.services.length > 0
          ? `已导入邀请码，并为「${network.name}」自动配置了 ${network.services.length} 个连接地址`
          : `已导入邀请码，网络「${network.name}」已加入列表`,
      );
      onClose();
      onImported?.(network);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="导入邀请码"
      subtitle="粘贴好友发来的邀请码，自动生成连接设置"
      icon={<Download size={20} />}
      tone="violet"
      size="md"
      onClose={onClose}
      busy={submitting}
      onSubmit={handleSubmit}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button type="submit" variant="primary" icon={<Link2 size={16} />} loading={submitting}>
            {submitting ? '正在验证邀请码…' : '导入并配置连接'}
          </Button>
        </>
      }
    >
      <div className="field">
        <div className="field__top">
          <label className="field__label" htmlFor={inputId}>
            邀请码
          </label>
          <div className="field__aside">
            <button
              type="button"
              className="link-btn"
              onClick={() => {
                setCode('');
                setError(null);
              }}
              disabled={!code || submitting}
            >
              清空
            </button>
          </div>
        </div>
        <textarea
          id={inputId}
          className={`input textarea invite-input ${error ? 'has-error' : ''}`}
          data-autofocus
          value={code}
          rows={5}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          autoComplete="off"
          placeholder="GLI1-XXXXX-XXXXX-XXXXX-…（把完整邀请码粘贴到这里）"
          aria-invalid={Boolean(error)}
          aria-describedby={error ? `${inputId}-error` : `${inputId}-hint`}
          onChange={(event) => {
            setCode(event.target.value);
            if (error) setError(null);
          }}
        />
        {error ? (
          <p className="field__error" id={`${inputId}-error`} role="alert">
            {error}
          </p>
        ) : (
          <p className="field__hint" id={`${inputId}-hint`}>
            支持直接粘贴完整邀请码；大小写、空格或换行不影响识别。
          </p>
        )}
      </div>

      {boot.mode === 'mock' ? (
        <div className="demo-fill">
          <div className="demo-fill__text">
            <FlaskConical size={15} aria-hidden="true" />
            {demo ? (
              <span>
                演示模式：可填入内置示例邀请（<strong>{demo.networkName}</strong>）体验导入；已加入或本机房主网络的邀请码会提示无需重复导入。
              </span>
            ) : (
              <span>演示模式：内置示例邀请都已加入过，可在「设置 → 重置演示数据」后再次体验导入。</span>
            )}
          </div>
          {demo ? (
            <Button
              variant="soft"
              size="sm"
              icon={<Wand2 size={14} />}
              disabled={submitting}
              onClick={() => {
                setCode(demo.inviteCode);
                setError(null);
              }}
            >
              填入演示邀请码
            </Button>
          ) : null}
        </div>
      ) : null}

      <div className="summary-box summary-box--violet">
        <Ticket size={16} aria-hidden="true" />
        <div>
          <strong>导入后会自动完成</strong>
          <ul>
            <li>解析邀请码中的服务器地址与证书指纹，无需手动填写服务器。</li>
            <li>登记本机设备身份，并为每个服务分配独立的回环连接地址。</li>
            <li>立即加入网络；之后即使邀请码过期，已加入的设备仍可自动重连。</li>
          </ul>
        </div>
      </div>

      <p className="modal-footnote">
        <ShieldCheck size={14} aria-hidden="true" />
        <span>邀请码等同进入房间的钥匙，请确认来源可信。已过期、已被更换或校验失败的邀请码无法导入。</span>
      </p>
      <span className="sr-only" aria-live="polite">
        {submitting ? '正在验证邀请码' : ''}
      </span>
    </Modal>
  );
}
