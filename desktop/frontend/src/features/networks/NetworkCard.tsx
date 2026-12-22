import { CircleAlert, Crown, Gauge, RadioTower, UserRound } from 'lucide-react';
import type { InviteTtl, Limits, Member, Network, Role, Service } from '../../api/types';
import { StatusPill } from '../../components/StatusPill';
import { Switch } from '../../components/Switch';
import { ellipsizeMiddle } from '../../lib/format';
import { HostSections } from './HostSections';
import { MemberSections } from './MemberSections';

export interface NetworkCardProps {
  network: Network;
  limits: Limits;
  nowMs: number;
  /** 开关切换进行中的过渡态（目标状态）。 */
  pending?: { enabled: boolean };
  onToggle: (network: Network) => void;
  onAddService: (network: Network) => void;
  onRemoveService: (network: Network, service: Service) => void;
  onRequestInviteChange: (network: Network, ttl: InviteTtl) => void;
  onKick: (network: Network, member: Member) => void;
}

const ROLE_META: Record<Role, { label: string; sub: string }> = {
  host: { label: '房主', sub: '我创建的网络' },
  member: { label: '成员', sub: '我加入的网络' },
};

/** 网络卡片：房主与成员共用头部/开关/页脚，主体按角色渲染不同区块。 */
export function NetworkCard({
  network,
  limits,
  nowMs,
  pending,
  onToggle,
  onAddService,
  onRemoveService,
  onRequestInviteChange,
  onKick,
}: NetworkCardProps) {
  const isHost = network.role === 'host';
  const RoleIcon = isHost ? Crown : UserRound;
  const roleMeta = ROLE_META[network.role];
  const checked = pending ? pending.enabled : network.enabled;
  const pendingStatus = pending ? 'connecting' : undefined;
  const pendingLabel = pending ? (pending.enabled ? '连接中' : '正在停止') : undefined;
  // 成员网络在线但房主客户端离线：保留在线状态，胶囊改为琥珀色「房主离线」提示。
  const hostOffline = !pending && network.role === 'member' && network.status === 'running' && network.hostOnline === false;
  const titleId = `network-title-${network.id}`;

  return (
    <article
      id={`network-${network.id}`}
      className={`net-card net-card--${network.role} ${pending ? 'is-pending' : ''}`}
      aria-labelledby={titleId}
      data-testid={`network-card-${network.name}`}
      data-role={network.role}
      data-status={network.status}
    >
      <header className="net-card__head">
        <div className="net-card__identity">
          <div className={`net-card__icon net-card__icon--${network.role}`} aria-hidden="true">
            <RoleIcon size={22} strokeWidth={1.9} />
          </div>
          <div className="net-card__heading">
            <div className="net-card__title-row">
              <h3 id={titleId} className="net-card__title">
                {network.name}
              </h3>
              <span className={`role-badge role-badge--${network.role}`} title={roleMeta.sub}>
                {roleMeta.label}
              </span>
            </div>
            <div className="net-card__meta">
              <span className="net-card__meta-item">
                <RadioTower size={13} aria-hidden="true" />
                <code className="net-card__server">{network.serverAddress}</code>
              </span>
              <span className="dot-sep" aria-hidden="true">
                ·
              </span>
              <span className="net-card__server-name">{network.serverName || '中继服务器'}</span>
            </div>
          </div>
        </div>

        <div className="net-card__controls">
          <StatusPill
            status={pendingStatus ?? network.status}
            label={pendingLabel ?? (hostOffline ? '房主离线' : undefined)}
            tone={hostOffline ? 'warning' : undefined}
          />
          <Switch
            checked={checked}
            loading={Boolean(pending)}
            onChange={() => onToggle(network)}
            label={`开启或停止网络「${network.name}」`}
            title={pending ? '正在处理…' : checked ? '点击停止该网络' : '点击开启该网络'}
          />
        </div>
      </header>

      {network.status === 'error' && network.statusMessage ? (
        <div className="net-card__alert" role="alert">
          <CircleAlert size={15} aria-hidden="true" />
          <span>{network.statusMessage}</span>
        </div>
      ) : null}

      <div className="net-card__body">
        {isHost ? (
          <HostSections
            network={network}
            limits={limits}
            nowMs={nowMs}
            onAddService={onAddService}
            onRemoveService={onRemoveService}
            onRequestInviteChange={onRequestInviteChange}
            onKick={onKick}
          />
        ) : (
          <MemberSections network={network} />
        )}
      </div>

      <footer className="net-card__foot">
        <span className="net-card__foot-item" title="本机为这个网络分配的独立回环地址">
          <span className="net-card__foot-label">回环地址</span>
          <code>{network.loopbackIp}</code>
        </span>
        {!isHost && network.deviceName ? (
          <span className="net-card__foot-item" title="导入邀请码时登记的设备名称">
            <span className="net-card__foot-label">设备</span>
            <span>{network.deviceName}</span>
          </span>
        ) : null}
        <span className="net-card__foot-item" title={network.id}>
          <span className="net-card__foot-label">网络 ID</span>
          <code>{ellipsizeMiddle(network.id, 8, 6)}</code>
        </span>
        {network.status === 'running' && network.latencyMs !== null ? (
          <span className="net-card__foot-item net-card__foot-item--right" title="演示数据：模拟的中继往返延迟">
            <Gauge size={13} aria-hidden="true" />
            <span>
              延迟 <code>{network.latencyMs} ms</code>
            </span>
          </span>
        ) : null}
      </footer>
    </article>
  );
}
