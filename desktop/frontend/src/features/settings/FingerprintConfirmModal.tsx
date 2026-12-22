import { useState } from 'react';
import { CircleAlert, Fingerprint, ShieldCheck } from 'lucide-react';
import { bridge } from '../../api';
import type { ServerProfile } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { Modal } from '../../components/Modal';
import { errorMessage } from '../../lib/errors';

export interface FingerprintConfirmModalProps {
  server: Pick<ServerProfile, 'id' | 'address' | 'name'>;
  /** 64 位 hex 的观察指纹（来自 TOFU 探测结果）。 */
  fingerprint: string;
  onClose: () => void;
  onConfirmed?: (profile: ServerProfile) => void;
}

/** 把 64 位 hex 指纹格式化为 32 组冒号分隔的字节，便于逐字核对。 */
export function formatFullFingerprint(fp: string): string {
  const clean = fp
    .trim()
    .toLowerCase()
    .replace(/[^0-9a-f]/g, '');
  const pairs = clean.match(/.{1,2}/g);
  return pairs ? pairs.join(':') : fp;
}

/**
 * TOFU 指纹确认对话框：展示完整 SHA-256 证书指纹，用户核对后调用客户端核心的
 * ConfirmHostFingerprint 固定；固定后若指纹变化核心会拒绝连接。
 */
export function FingerprintConfirmModal({ server, fingerprint, onClose, onConfirmed }: FingerprintConfirmModalProps) {
  const { refresh, toast } = useApp();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const full = formatFullFingerprint(fingerprint);
  const serverLabel = server.name ? `${server.name}（${server.address}）` : server.address;

  const handleConfirm = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const profile = await bridge.confirmServerFingerprint({ serverId: server.id, fingerprint });
      await refresh();
      toast('success', `已固定服务器 ${profile.address} 的证书指纹`);
      onClose();
      onConfirmed?.(profile);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="确认服务器指纹"
      subtitle={`请核对 ${serverLabel} 的 SHA-256 证书指纹`}
      icon={<Fingerprint size={20} />}
      tone="violet"
      size="md"
      onClose={onClose}
      busy={busy}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy} data-autofocus>
            取消
          </Button>
          <Button
            variant="primary"
            icon={<ShieldCheck size={16} />}
            loading={busy}
            onClick={() => void handleConfirm()}
          >
            {busy ? '正在固定…' : '确认并固定指纹'}
          </Button>
        </>
      }
    >
      {error ? (
        <div className="form-alert" role="alert">
          <CircleAlert size={16} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      <div className="fingerprint-card">
        <div className="fingerprint-card__label">SHA-256 证书指纹</div>
        <code className="fingerprint-card__value" data-testid="fingerprint-value">
          {full}
        </code>
      </div>

      <div className="summary-box summary-box--violet">
        <ShieldCheck size={16} aria-hidden="true" />
        <div>
          <strong>为什么要核对指纹？</strong>
          <ul>
            <li>首次连接中继服务器前核对指纹，可以防止中间人冒充服务器窃取建房密钥或中继流量。</li>
            <li>
              请让服务器管理员查看部署时 <code>gamelink-server init</code> 输出或服务端日志中的 SHA-256 指纹，逐字核对以上 32 组十六进制字符。
            </li>
            <li>确认后本机会固定该指纹；如果之后服务器证书发生变化，客户端会拒绝连接并提示风险，而不会自动信任新证书。</li>
          </ul>
        </div>
      </div>
      <p className="modal-footnote">
        <Fingerprint size={14} aria-hidden="true" />
        <span>指纹文本可直接选中复制，便于与服务器管理员提供的指纹逐字比较。</span>
      </p>
    </Modal>
  );
}
