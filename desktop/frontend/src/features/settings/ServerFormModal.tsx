import { useState, type FormEvent } from 'react';
import { CircleAlert, Eye, EyeOff, Pencil, Server, ShieldCheck } from 'lucide-react';
import { bridge } from '../../api';
import type { ServerProfile } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { formatFingerprint } from '../../lib/format';
import { normalizeHostKey, normalizeServerAddress, validateDisplayName } from '../../lib/validators';

export interface ServerFormModalProps {
  /** 传入表示编辑已有服务器；省略表示新增。 */
  server?: ServerProfile;
  onClose: () => void;
}

interface FormErrors {
  address?: string;
  name?: string;
  hostKey?: string;
  form?: string;
}

/** 添加 / 编辑中继服务器（服务器地址 + 建房密钥 + 备注）。 */
export function ServerFormModal({ server, onClose }: ServerFormModalProps) {
  const { boot, refresh, toast } = useApp();
  const isEdit = Boolean(server);
  const refCount = server
    ? boot.networks.filter((n) => n.role === 'host' && n.serverId === server.id).length
    : 0;
  const addressLocked = Boolean(server && refCount > 0);

  const [address, setAddress] = useState(server?.address ?? '');
  const [name, setName] = useState(server?.name ?? '');
  const [hostKey, setHostKey] = useState('');
  const [reveal, setReveal] = useState(false);
  const [errors, setErrors] = useState<FormErrors>({});
  const [submitting, setSubmitting] = useState(false);

  const addressId = 'server-address';
  const nameId = 'server-name';
  const hostKeyId = 'server-hostkey';

  const clearError = (key: keyof FormErrors) => {
    setErrors((prev) => {
      if (!prev[key] && !prev.form) return prev;
      return { ...prev, [key]: undefined, form: undefined };
    });
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) return;
    const next: FormErrors = {};
    let normalizedAddress = server?.address ?? '';

    if (!addressLocked) {
      const result = normalizeServerAddress(address);
      if (result.error !== undefined) next.address = result.error;
      else normalizedAddress = result.address.toLowerCase();
    }

    const trimmedName = name.trim();
    if (trimmedName) {
      const nameError = validateDisplayName(trimmedName, '服务器备注', boot.limits.maxNameBytes);
      if (nameError) next.name = nameError;
    }

    const trimmedKey = hostKey.trim();
    if (!trimmedKey && !isEdit) {
      next.hostKey = '请输入建房密钥。';
    } else if (trimmedKey) {
      const keyResult = normalizeHostKey(trimmedKey);
      if (keyResult.error !== undefined) next.hostKey = keyResult.error;
    }

    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }

    setErrors({});
    setSubmitting(true);
    try {
      await bridge.saveServer({
        id: server?.id,
        address: normalizedAddress,
        name: trimmedName,
        hostKey: trimmedKey || undefined,
      });
      await refresh();
      toast('success', isEdit ? '服务器设置已更新' : `已添加中继服务器 ${normalizedAddress}`);
      onClose();
    } catch (err) {
      setErrors({ form: errorMessage(err) });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={isEdit ? '编辑中继服务器' : '添加中继服务器'}
      subtitle={
        isEdit
          ? '可修改备注名称或更换建房密钥；已有密钥不会回显'
          : '填写服务器地址与建房密钥，用于创建并认证你的房主网络'
      }
      icon={isEdit ? <Pencil size={19} /> : <Server size={20} />}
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
          <Button type="submit" variant="primary" icon={<ShieldCheck size={16} />} loading={submitting}>
            {submitting ? '正在保存…' : isEdit ? '保存修改' : '保存服务器'}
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
        label="服务器地址"
        htmlFor={addressId}
        error={errors.address}
        hint={
          addressLocked
            ? `该服务器正被 ${refCount} 个网络使用，地址不可修改；你可以修改备注名称或更换建房密钥。`
            : '格式为 host:port；只填域名或 IP 时默认端口 443。无需填写 http:// 等前缀。'
        }
      >
        <input
          id={addressId}
          className="input input--mono"
          data-autofocus={!addressLocked || undefined}
          value={address}
          disabled={addressLocked}
          placeholder="relay.example.com:443"
          autoComplete="off"
          spellCheck={false}
          aria-invalid={Boolean(errors.address)}
          aria-describedby={errors.address ? `${addressId}-error` : `${addressId}-hint`}
          onChange={(event) => {
            setAddress(event.target.value);
            clearError('address');
          }}
        />
      </FormField>

      <FormField
        label="备注名称"
        htmlFor={nameId}
        optional
        error={errors.name}
        hint="只用于在本机区分不同服务器，不会发送给中继服务器。"
      >
        <input
          id={nameId}
          className="input"
          data-autofocus={addressLocked || undefined}
          value={name}
          placeholder="例如：主力节点"
          autoComplete="off"
          maxLength={96}
          aria-invalid={Boolean(errors.name)}
          aria-describedby={errors.name ? `${nameId}-error` : `${nameId}-hint`}
          onChange={(event) => {
            setName(event.target.value);
            clearError('name');
          }}
        />
      </FormField>

      <FormField
        label="建房密钥"
        htmlFor={hostKeyId}
        optional={isEdit}
        error={errors.hostKey}
        hint={
          isEdit
            ? `当前已保存：${server?.hostKeyHint ?? ''}。留空表示保持不变；输入新密钥将替换原有密钥。`
            : '以 glhost_ 开头，后接 52 位 z-base-32 字符（共 59 个字符）。保存后仅显示掩码。'
        }
        aside={
          <button
            type="button"
            className="link-btn link-btn--icon"
            onClick={() => setReveal((value) => !value)}
            disabled={!hostKey}
            aria-label={reveal ? '隐藏建房密钥' : '显示建房密钥'}
            aria-pressed={reveal}
          >
            {reveal ? <EyeOff size={14} aria-hidden="true" /> : <Eye size={14} aria-hidden="true" />}
            {reveal ? '隐藏' : '显示'}
          </button>
        }
      >
        <input
          id={hostKeyId}
          type={reveal ? 'text' : 'password'}
          className="input input--mono input--secret"
          value={hostKey}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          autoComplete="new-password"
          placeholder={isEdit ? `已保存 ${server?.hostKeyHint ?? ''}（留空保持不变）` : 'glhost_…（粘贴或输入建房密钥）'}
          aria-invalid={Boolean(errors.hostKey)}
          aria-describedby={errors.hostKey ? `${hostKeyId}-error` : `${hostKeyId}-hint`}
          onChange={(event) => {
            setHostKey(event.target.value);
            clearError('hostKey');
          }}
        />
      </FormField>

      <div className="summary-box">
        <ShieldCheck size={16} aria-hidden="true" />
        <div>
          <strong>建房密钥如何保管？</strong>
          <ul>
            <li>建房密钥只保存在这台电脑上，真实模式由 Windows DPAPI 加密存储，界面只显示掩码。</li>
            <li>中继服务器只保存由建房密钥派生的公钥，无法据此反推出密钥本身。</li>
            <li>
              {server?.fingerprintPinned && server.fingerprint
                ? `已固定的服务器证书指纹：${formatFingerprint(server.fingerprint)}`
                : '首次连接该服务器时，客户端会显示证书指纹供你核对并固定（TOFU）。'}
            </li>
          </ul>
        </div>
      </div>
    </Modal>
  );
}
