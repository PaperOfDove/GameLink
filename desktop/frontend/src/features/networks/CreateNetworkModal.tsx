import { useState, type FormEvent } from 'react';
import { Plus, Waypoints } from 'lucide-react';
import type { Network } from '../../api/types';
import { INVITE_TTL_OPTIONS } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { validateDisplayName } from '../../lib/validators';

export interface CreateNetworkModalProps {
  onClose: () => void;
  onCreated: (network: Network) => void;
}

/** 创建房主网络：网络名称、中继服务器（须已固定证书指纹）与首枚邀请码时长（1/3/7 日/长期）。 */
export function CreateNetworkModal({ onClose, onCreated }: CreateNetworkModalProps) {
  const { bridge, boot, refresh, toast } = useApp();
  const pinned = boot.servers.filter((s) => s.fingerprintPinned && s.fingerprint);
  const [name, setName] = useState('');
  const [serverId, setServerId] = useState(pinned[0]?.id ?? '');
  const [ttlSeconds, setTtlSeconds] = useState(604800);
  const [error, setError] = useState<string | null>(null);
  const [nameError, setNameError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    const nameCheck = validateDisplayName(name, '网络名称', boot.limits.maxNameBytes);
    if (nameCheck) {
      setNameError(nameCheck);
      return;
    }
    if (!serverId) {
      setError('请选择一个已固定证书指纹的中继服务器；没有可用服务器时请先到「设置」添加并验证指纹。');
      return;
    }
    setNameError(null);
    setError(null);
    setBusy(true);
    try {
      const network = await bridge.createNetwork({ name: name.trim(), serverId, inviteTtlSeconds: ttlSeconds });
      await refresh();
      toast('success', `网络「${network.name}」已创建并持久保存在中继，首枚邀请码已生成`);
      onCreated(network);
      onClose();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="创建网络"
      subtitle="创建一个持久化的房主网络：你离线时网络仍保留，成员自有隧道继续可用；只有显式删除网络才会清除它。"
      icon={<Waypoints size={20} />}
      tone="sakura"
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
          <Button type="submit" variant="primary" icon={<Plus size={16} />} loading={busy}>
            创建网络
          </Button>
        </>
      }
    >
      <div className="form-grid">
        <FormField
          label="网络名称"
          htmlFor="create-network-name"
          error={nameError}
          hint={`展示给所有成员；最多 ${boot.limits.maxNameBytes} 字节（约 32 个汉字）。`}
        >
          <input
            id="create-network-name"
            className={`input ${nameError ? 'has-error' : ''}`}
            value={name}
            maxLength={96}
            autoComplete="off"
            placeholder="例如：周末开黑"
            aria-invalid={Boolean(nameError)}
            data-autofocus
            onChange={(event) => {
              setName(event.target.value);
              if (nameError) setNameError(null);
            }}
          />
        </FormField>

        <FormField
          label="中继服务器"
          htmlFor="create-network-server"
          hint="仅列出已核对并固定证书指纹的服务器；房主将用其建房密钥向该服务器认证。"
          error={pinned.length === 0 ? '没有可用的中继服务器：请先在「设置 → 中继服务器与建房密钥」添加服务器并完成指纹验证。' : null}
        >
          <select
            id="create-network-server"
            className="input"
            value={serverId}
            disabled={pinned.length === 0}
            onChange={(event) => setServerId(event.target.value)}
          >
            {pinned.length === 0 ? <option value="">（暂无可用的已固定服务器）</option> : null}
            {pinned.map((server) => (
              <option key={server.id} value={server.id}>
                {server.name || '未命名服务器'} — {server.address}
              </option>
            ))}
          </select>
        </FormField>

        <div className="field">
          <span className="field__label" id="create-network-ttl-label">
            首枚邀请码时长
          </span>
          <div className="v2-ttl-options" role="radiogroup" aria-label="首枚邀请码有效期" aria-labelledby="create-network-ttl-label">
            {INVITE_TTL_OPTIONS.map((option) => {
              const active = ttlSeconds === option.seconds;
              return (
                <button
                  key={option.seconds}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  className={`v2-ttl-option ${active ? 'is-active' : ''}`}
                  title={option.hint}
                  onClick={() => setTtlSeconds(option.seconds)}
                >
                  {option.label}
                </button>
              );
            })}
          </div>
          <p className="field__hint">
            {INVITE_TTL_OPTIONS.find((o) => o.seconds === ttlSeconds)?.hint ?? ''}；创建后可在「邀请码」中随时更换或撤销。新成员加入一律为访客。
          </p>
        </div>

        {error ? (
          <div className="form-error-summary" role="alert" data-testid="create-network-error">
            <p>{error}</p>
          </div>
        ) : null}
      </div>
    </Modal>
  );
}
