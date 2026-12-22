import { useState, type FormEvent } from 'react';
import {
  ChevronDown,
  CircleAlert,
  Server,
  Settings2,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Ticket,
  Waypoints,
} from 'lucide-react';
import { bridge } from '../../api';
import type { InviteTtl, Network } from '../../api/types';
import { TTL_OPTIONS } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { utf8ByteLength, validateDisplayName } from '../../lib/validators';

export interface CreateNetworkModalProps {
  onClose: () => void;
  onCreated?: (network: Network) => void;
}

interface FormErrors {
  name?: string;
  server?: string;
  form?: string;
}

/** 创建网络表单：网络名称、已保存的中继服务器、初始邀请码有效期。 */
export function CreateNetworkModal({ onClose, onCreated }: CreateNetworkModalProps) {
  const { boot, refresh, toast, navigate } = useApp();
  const servers = boot.servers;
  const [name, setName] = useState('');
  const [serverId, setServerId] = useState(servers[0]?.id ?? '');
  const [ttl, setTtl] = useState<InviteTtl>('7d');
  const [errors, setErrors] = useState<FormErrors>({});
  const [submitting, setSubmitting] = useState(false);

  const nameFieldId = 'create-network-name';
  const serverFieldId = 'create-network-server';
  const ttlFieldId = 'create-network-ttl';

  if (servers.length === 0) {
    return (
      <Modal
        title="创建网络"
        subtitle="先添加一台中继服务器，才能建立属于你的房间"
        icon={<Waypoints size={20} />}
        tone="sakura"
        onClose={onClose}
        footer={
          <>
            <Button variant="secondary" onClick={onClose}>
              取消
            </Button>
            <Button
              variant="primary"
              icon={<Settings2 size={16} />}
              onClick={() => {
                onClose();
                navigate('settings');
              }}
            >
              前往设置添加服务器
            </Button>
          </>
        }
      >
        <div className="modal-note modal-note--warn">
          <Server size={20} aria-hidden="true" />
          <div>
            <strong>还没有可用的中继服务器</strong>
            <p>
              创建网络需要使用已保存的服务器地址与建房密钥。请先到「设置 → 中继服务器与建房密钥」添加一台中继服务器，再回来创建网络。
            </p>
          </div>
        </div>
      </Modal>
    );
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) return;
    const next: FormErrors = {};
    const nameError = validateDisplayName(name, '网络名称', boot.limits.maxNameBytes);
    if (nameError) next.name = nameError;
    if (!serverId || !servers.some((s) => s.id === serverId)) {
      next.server = '请选择用于承载网络的中继服务器。';
    } else {
      const server = servers.find((s) => s.id === serverId);
      if (!server?.fingerprintPinned) {
        next.server = '该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。';
      }
    }
    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }
    setErrors({});
    setSubmitting(true);
    try {
      const created = await bridge.createNetwork({ name: name.trim(), serverId, inviteTtl: ttl });
      await refresh();
      toast('success', `网络「${created.name}」已创建并开启，邀请码已生成`);
      onClose();
      onCreated?.(created);
    } catch (err) {
      setErrors({ form: errorMessage(err) });
    } finally {
      setSubmitting(false);
    }
  };

  const selectedOption = TTL_OPTIONS.find((o) => o.value === ttl) ?? TTL_OPTIONS[2]!;
  const selectedServer = servers.find((s) => s.id === serverId);
  const needsFingerprint = Boolean(selectedServer && !selectedServer.fingerprintPinned);

  return (
    <Modal
      title="创建网络"
      subtitle="用已保存的中继服务器与建房密钥建立一个属于你的房间"
      icon={<Waypoints size={20} />}
      tone="sakura"
      size="md"
      onClose={onClose}
      busy={submitting}
      onSubmit={handleSubmit}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button type="submit" variant="primary" icon={<Sparkles size={16} />} loading={submitting}>
            {submitting ? '正在创建…' : '创建网络'}
          </Button>
        </>
      }
    >
      {errors.form ? (
        <div className="form-alert" role="alert">
          <CircleAlert size={16} aria-hidden="true" />
          <span>{errors.form}</span>
        </div>
      ) : null}

      <FormField
        label="网络名称"
        htmlFor={nameFieldId}
        error={errors.name}
        aside={
          <span className="counter">
            {name.trim() ? utf8ByteLength(name.trim()) : 0}/{boot.limits.maxNameBytes} 字节
          </span>
        }
        hint="给房间起个好记的名字，好友导入邀请码后也会看到它。"
      >
        <input
          id={nameFieldId}
          className="input"
          data-autofocus
          value={name}
          placeholder="例如：周末开黑"
          autoComplete="off"
          maxLength={96}
          aria-invalid={Boolean(errors.name)}
          aria-describedby={errors.name ? `${nameFieldId}-error` : `${nameFieldId}-hint`}
          onChange={(event) => {
            setName(event.target.value);
            if (errors.name || errors.form) setErrors((prev) => ({ ...prev, name: undefined, form: undefined }));
          }}
        />
      </FormField>

      <FormField
        label="中继服务器"
        htmlFor={serverFieldId}
        error={errors.server}
        hint="列表来自「设置」中保存的服务器；建房密钥只保存在本机，不会随网络发送。"
      >
        <div className="select-wrap">
          <select
            id={serverFieldId}
            className="input select"
            value={serverId}
            aria-invalid={Boolean(errors.server)}
            aria-describedby={errors.server ? `${serverFieldId}-error` : `${serverFieldId}-hint`}
            onChange={(event) => {
              setServerId(event.target.value);
              if (errors.server || errors.form) setErrors((prev) => ({ ...prev, server: undefined, form: undefined }));
            }}
          >
            {servers.map((server) => (
              <option key={server.id} value={server.id}>
                {server.name ? `${server.name} — ${server.address}` : server.address}
              </option>
            ))}
          </select>
          <ChevronDown size={16} className="select-wrap__icon" aria-hidden="true" />
        </div>
      </FormField>

      {needsFingerprint && selectedServer ? (
        <div className="modal-note modal-note--warn" role="note">
          <ShieldAlert size={20} aria-hidden="true" />
          <div>
            <strong>该服务器尚未固定证书指纹</strong>
            <p>
              首次连接前需要先探测服务器证书指纹，并与服务器管理员核对后固定（TOFU），以防中间人冒充服务器。请先完成指纹验证，再回来创建网络。
            </p>
            <div className="modal-note__action">
              <Button
                variant="soft"
                size="sm"
                icon={<ShieldCheck size={14} />}
                onClick={() => {
                  onClose();
                  navigate('settings');
                }}
              >
                前往设置验证指纹
              </Button>
            </div>
          </div>
        </div>
      ) : null}

      <div className="field">
        <div className="field__top">
          <span className="field__label" id={ttlFieldId}>
            邀请码有效期
          </span>
          <div className="field__aside">
            <span className="field__aside-note">{selectedOption.hint}</span>
          </div>
        </div>
        <div className="ttl-group ttl-group--form" role="radiogroup" aria-labelledby={ttlFieldId}>
          {TTL_OPTIONS.map((option) => {
            const active = ttl === option.value;
            return (
              <button
                key={option.value}
                type="button"
                role="radio"
                aria-checked={active}
                className={`ttl-option ${active ? 'is-active' : ''}`}
                onClick={() => setTtl(option.value)}
              >
                {option.label}
              </button>
            );
          })}
        </div>
        <p className="field__hint">之后可以在网络卡片里随时更换有效期或重新生成邀请码。</p>
      </div>

      <div className="summary-box">
        <Ticket size={16} aria-hidden="true" />
        <div>
          <strong>创建后会发生什么？</strong>
          <ul>
            <li>自动分配本机独立的回环地址（127.77.x.y），与其他网络互不冲突。</li>
            <li>房间立即开启，并按所选有效期生成第一枚邀请码。</li>
            <li>你可以在卡片里添加端口映射、复制或更换邀请码、管理成员。</li>
          </ul>
        </div>
      </div>
    </Modal>
  );
}
