import { useState, type FormEvent } from 'react';
import { ArrowRight, Cable, CircleAlert, Plus, RadioTower, Waves } from 'lucide-react';
import { bridge } from '../../api';
import type { Network, Protocol, Service } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { validateServiceForm } from '../../lib/validators';

export interface AddServiceModalProps {
  network: Network;
  onClose: () => void;
  onAdded?: (service: Service) => void;
}

interface FormErrors {
  name?: string;
  localPort?: string;
  externalPort?: string;
  limit?: string;
  form?: string;
}

const PROTOCOL_OPTIONS: Array<{
  value: Protocol;
  label: string;
  desc: string;
  icon: typeof Cable;
}> = [
  { value: 'tcp', label: 'TCP', desc: '稳定可靠 · 适合大多数游戏与网页服务', icon: Cable },
  { value: 'udp', label: 'UDP', desc: '低延迟 · 适合联机大厅与实时对战', icon: RadioTower },
];

/** 添加端口映射：协议（TCP/UDP）、服务名称、本地目标端口、对外端口。 */
export function AddServiceModal({ network, onClose, onAdded }: AddServiceModalProps) {
  const { boot, refresh, toast } = useApp();
  const [protocol, setProtocol] = useState<Protocol>('tcp');
  const [name, setName] = useState('');
  const [localPort, setLocalPort] = useState('');
  const [externalPort, setExternalPort] = useState('');
  const [errors, setErrors] = useState<FormErrors>({});
  const [submitting, setSubmitting] = useState(false);

  const nameId = 'add-service-name';
  const localId = 'add-service-local';
  const externalId = 'add-service-ext';
  const protocolLabelId = 'add-service-protocol-label';

  const clearError = (key: keyof FormErrors) => {
    setErrors((prev) => {
      if (!prev[key] && !prev.form) return prev;
      return { ...prev, [key]: undefined, form: undefined };
    });
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) return;
    const result = validateServiceForm(
      { name, protocol, localPort, externalPort },
      { services: network.services, maxServices: boot.limits.maxServicesPerRoom },
      network.id,
    );
    if (!result.input) {
      setErrors(result.errors);
      return;
    }
    setErrors({});
    setSubmitting(true);
    try {
      const created = await bridge.addService(result.input);
      await refresh();
      toast('success', `已添加端口映射 ${created.protocol.toUpperCase()} :${created.externalPort}「${created.name}」`);
      onClose();
      onAdded?.(created);
    } catch (err) {
      setErrors({ form: errorMessage(err) });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="添加端口映射"
      subtitle={`网络「${network.name}」· 把本机服务分享给房间里的成员`}
      icon={<Plus size={20} />}
      tone="violet"
      size="lg"
      onClose={onClose}
      busy={submitting}
      onSubmit={handleSubmit}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button type="submit" variant="primary" icon={<Plus size={16} />} loading={submitting}>
            {submitting ? '正在添加…' : '添加映射'}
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
      {errors.limit ? (
        <div className="form-alert" role="alert">
          <CircleAlert size={16} aria-hidden="true" />
          <span>{errors.limit}</span>
        </div>
      ) : null}

      <div className="field">
        <span className="field__label" id={protocolLabelId}>
          协议类型
        </span>
        <div className="proto-options" role="radiogroup" aria-labelledby={protocolLabelId}>
          {PROTOCOL_OPTIONS.map((option) => {
            const Icon = option.icon;
            const active = protocol === option.value;
            return (
              <button
                key={option.value}
                type="button"
                role="radio"
                aria-checked={active}
                className={`proto-option proto-option--${option.value} ${active ? 'is-active' : ''}`}
                onClick={() => {
                  setProtocol(option.value);
                  clearError('externalPort');
                }}
              >
                <span className="proto-option__icon" aria-hidden="true">
                  <Icon size={18} />
                </span>
                <span className="proto-option__text">
                  <span className="proto-option__title">{option.label}</span>
                  <span className="proto-option__desc">{option.desc}</span>
                </span>
                <span className="proto-option__check" aria-hidden="true" />
              </button>
            );
          })}
        </div>
      </div>

      <FormField label="服务名称" htmlFor={nameId} error={errors.name} hint="成员会在连接地址列表里看到这个名称。">
        <input
          id={nameId}
          className="input"
          data-autofocus
          value={name}
          placeholder="例如：Minecraft 生存服"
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

      <div className="field-row">
        <FormField
          label="本地目标端口"
          htmlFor={localId}
          error={errors.localPort}
          hint="房主本机游戏或服务监听的端口，范围 1 至 65535"
        >
          <div className={`input-affix ${errors.localPort ? 'has-error' : ''}`}>
            <span className="input-affix__prefix">127.0.0.1 :</span>
            <input
              id={localId}
              className="input input--port"
              value={localPort}
              placeholder="25565"
              inputMode="numeric"
              autoComplete="off"
              maxLength={5}
              aria-invalid={Boolean(errors.localPort)}
              aria-describedby={errors.localPort ? `${localId}-error` : `${localId}-hint`}
              onChange={(event) => {
                setLocalPort(event.target.value.replace(/[^\d]/g, ''));
                clearError('localPort');
              }}
            />
          </div>
        </FormField>

        <FormField
          label="对外端口"
          htmlFor={externalId}
          error={errors.externalPort}
          hint="成员连接时使用的端口，同一协议下不可重复"
          aside={
            <button
              type="button"
              className="link-btn"
              disabled={!localPort.trim()}
              onClick={() => {
                setExternalPort(localPort.trim());
                clearError('externalPort');
              }}
              title="让对外端口与本地目标端口保持一致"
            >
              同本地端口
            </button>
          }
        >
          <div className={`input-affix ${errors.externalPort ? 'has-error' : ''}`}>
            <span className="input-affix__prefix">对外 :</span>
            <input
              id={externalId}
              className="input input--port"
              value={externalPort}
              placeholder="25565"
              inputMode="numeric"
              autoComplete="off"
              maxLength={5}
              aria-invalid={Boolean(errors.externalPort)}
              aria-describedby={errors.externalPort ? `${externalId}-error` : `${externalId}-hint`}
              onChange={(event) => {
                setExternalPort(event.target.value.replace(/[^\d]/g, ''));
                clearError('externalPort');
              }}
            />
          </div>
        </FormField>
      </div>

      <div className="map-preview" aria-live="polite">
        <span className={`proto-chip proto-chip--${protocol}`}>{protocol.toUpperCase()}</span>
        <span className="map-preview__flow">
          <code>127.0.0.1:{localPort || '—'}</code>
          <ArrowRight size={14} aria-hidden="true" />
          <code>对外 :{externalPort || '—'}</code>
        </span>
        <span className="map-preview__note">
          <Waves size={13} aria-hidden="true" />
          成员通过「各自回环地址 : 对外端口」访问
        </span>
      </div>
    </Modal>
  );
}
