import { useState, type FormEvent } from 'react';
import { Cable, Pencil, Plus } from 'lucide-react';
import type { Limits, Network, Protocol, Tunnel } from '../../api/types';
import { PROTOCOL_LABEL } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { FormField } from '../../components/FormField';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';
import { validateTunnelForm, type TunnelFormErrors } from '../../lib/validators';

export interface TunnelFormModalProps {
  network: Network;
  limits: Limits;
  /** 传入表示编辑自己的既有隧道；不传表示创建新隧道。 */
  tunnel?: Tunnel;
  onClose: () => void;
}

/**
 * 创建 / 编辑自己的隧道参数（仅所有者可用；管理员/房主不能修改他人隧道参数）。
 * 前端预检端口范围、同网络内 (协议, 对外端口) 唯一、网络总上限与玩家 2 条配额；最终以服务端结果为准。
 */
export function TunnelFormModal({ network, limits, tunnel, onClose }: TunnelFormModalProps) {
  const { bridge, refresh, toast } = useApp();
  const editing = tunnel !== undefined;
  const [name, setName] = useState(tunnel?.name ?? '');
  const [protocol, setProtocol] = useState<Protocol>(tunnel?.protocol ?? 'tcp');
  const [localPort, setLocalPort] = useState(tunnel ? String(tunnel.localPort) : '');
  const [externalPort, setExternalPort] = useState(tunnel ? String(tunnel.externalPort) : '');
  const [errors, setErrors] = useState<TunnelFormErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    const result = validateTunnelForm(
      { name, protocol, localPort, externalPort },
      {
        tunnels: network.tunnels,
        maxTunnels: limits.maxTunnelsPerNetwork,
        playerQuota: limits.playerTunnelQuota,
        actorRole: network.role,
        actorMemberId: network.myMemberId,
        editingServiceId: tunnel?.serviceId,
      },
    );
    setErrors(result.errors);
    setFormError(null);
    if (!result.params) return;
    setBusy(true);
    try {
      if (editing && tunnel) {
        await bridge.updateTunnel({ networkId: network.id, serviceId: tunnel.serviceId, ...result.params });
        toast('success', `已更新隧道「${result.params.name}」的参数；已有连接会被重置`);
      } else {
        await bridge.createTunnel({ networkId: network.id, ...result.params });
        toast(
          'success',
          `已添加隧道「${result.params.name}」：其他成员可通过 ${network.loopbackIp}:${result.params.externalPort} 访问`,
        );
      }
      await refresh();
      onClose();
    } catch (err) {
      const message = errorMessage(err);
      setFormError(message);
      toast('error', message);
    } finally {
      setBusy(false);
    }
  };

  const errorList = Object.values(errors).filter((value): value is string => Boolean(value));

  return (
    <Modal
      title={editing ? `编辑隧道「${tunnel.name}」` : '添加隧道'}
      subtitle={
        editing
          ? '修改参数后，经该隧道转发的已有连接会被重置；锁/配额状态不会被编辑解除。'
          : `在「${network.name}」中声明一条本机服务映射；新成员加入后一律为访客，需由房主/管理员调整角色。`
      }
      icon={editing ? <Pencil size={20} /> : <Cable size={20} />}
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
          <Button type="submit" variant="primary" icon={editing ? <Pencil size={15} /> : <Plus size={16} />} loading={busy}>
            {editing ? '保存修改' : '创建隧道'}
          </Button>
        </>
      }
    >
      <div className="form-grid">
        <FormField label="隧道名称" htmlFor="tunnel-name" error={errors.name ?? null} hint="最多 96 字节（约 32 个汉字），将展示给网络内的其他成员。">
          <input
            id="tunnel-name"
            className={`input ${errors.name ? 'has-error' : ''}`}
            value={name}
            maxLength={96}
            autoComplete="off"
            placeholder="例如：Minecraft 生存服"
            aria-invalid={Boolean(errors.name)}
            data-autofocus
            onChange={(event) => {
              setName(event.target.value);
              if (errors.name) setErrors((prev) => ({ ...prev, name: undefined }));
            }}
          />
        </FormField>

        <div className="form-grid form-grid--2">
          <FormField label="协议" htmlFor="tunnel-protocol" error={errors.protocol ?? null}>
            <select
              id="tunnel-protocol"
              className="input"
              value={protocol}
              onChange={(event) => {
                setProtocol(event.target.value as Protocol);
                if (errors.externalPort) setErrors((prev) => ({ ...prev, externalPort: undefined }));
              }}
            >
              <option value="tcp">TCP</option>
              <option value="udp">UDP</option>
            </select>
          </FormField>
          <div className="form-grid__spacer" aria-hidden="true" />
        </div>

        <div className="form-grid form-grid--2">
          <FormField
            label="本地目标端口"
            htmlFor="tunnel-local-port"
            error={errors.localPort ?? null}
            hint="仅隧道所有者本机使用：转发到 127.0.0.1:<端口>。"
          >
            <input
              id="tunnel-local-port"
              className={`input input--port ${errors.localPort ? 'has-error' : ''}`}
              value={localPort}
              inputMode="numeric"
              autoComplete="off"
              placeholder="1–65535"
              aria-invalid={Boolean(errors.localPort)}
              onChange={(event) => {
                setLocalPort(event.target.value);
                if (errors.localPort) setErrors((prev) => ({ ...prev, localPort: undefined }));
              }}
            />
          </FormField>
          <FormField
            label="对外端口"
            htmlFor="tunnel-external-port"
            error={errors.externalPort ?? null}
            hint={`其他成员访问 ${network.loopbackIp}:<对外端口>。同网络内同协议不可重复，TCP 与 UDP 可共用。`}
          >
            <input
              id="tunnel-external-port"
              className={`input input--port ${errors.externalPort ? 'has-error' : ''}`}
              value={externalPort}
              inputMode="numeric"
              autoComplete="off"
              placeholder="1–65535"
              aria-invalid={Boolean(errors.externalPort)}
              onChange={(event) => {
                setExternalPort(event.target.value);
                if (errors.externalPort) setErrors((prev) => ({ ...prev, externalPort: undefined }));
              }}
            />
          </FormField>
        </div>

        <div className="tunnel-preview" aria-live="polite">
          <span className="tunnel-preview__label">映射预览</span>
          <code>
            {PROTOCOL_LABEL[protocol]} 127.0.0.1:{localPort || '本地端口'} → 对外 :{externalPort || '对外端口'}
          </code>
        </div>

        {network.role === 3 && !editing ? (
          <p className="modal-note modal-note--warn">
            <span>
              玩家配额：每人最多拥有 <strong>{limits.playerTunnelQuota} 条</strong>隧道（含停用与被锁定的）。
              网络总上限 {limits.maxTunnelsPerNetwork} 条。
            </span>
          </p>
        ) : null}

        {errorList.length > 0 || formError ? (
          <div className="form-error-summary" role="alert" data-testid="tunnel-form-error">
            {formError ? <p>{formError}</p> : null}
            {errorList.map((message) => (
              <p key={message}>{message}</p>
            ))}
          </div>
        ) : null}
      </div>
    </Modal>
  );
}
