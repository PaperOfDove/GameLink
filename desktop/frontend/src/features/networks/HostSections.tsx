import {
  Cable,
  Check,
  Clock,
  Copy,
  Info,
  Plus,
  RefreshCw,
  Ticket,
  Trash2,
  UserMinus,
  UserPlus,
  Users,
} from 'lucide-react';
import type { InviteTtl, Limits, Member, Network, Service } from '../../api/types';
import { TTL_OPTIONS } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { EmptyState } from '../../components/EmptyState';
import { useCopy } from '../../hooks/useCopy';
import { describeInvite, formatShortDateTime, monogram } from '../../lib/format';
import { ttlLabel } from '../../lib/validators';

export interface HostSectionsProps {
  network: Network;
  limits: Limits;
  nowMs: number;
  onAddService: (network: Network) => void;
  onRemoveService: (network: Network, service: Service) => void;
  onRequestInviteChange: (network: Network, ttl: InviteTtl) => void;
  onKick: (network: Network, member: Member) => void;
}

/** 房主网络主体：端口映射 + 邀请码面板 + 成员管理。 */
export function HostSections({
  network,
  limits,
  nowMs,
  onAddService,
  onRemoveService,
  onRequestInviteChange,
  onKick,
}: HostSectionsProps) {
  const onlineCount = network.members.filter((m) => m.online).length;
  const atServiceLimit = network.services.length >= limits.maxServicesPerRoom;

  return (
    <>
      {/* ------------------------------ 端口映射 ------------------------------ */}
      <section className="section" aria-labelledby={`services-title-${network.id}`}>
        <div className="section__head">
          <div className="section__title">
            <span className="section__title-icon" aria-hidden="true">
              <Cable size={16} />
            </span>
            <h4 id={`services-title-${network.id}`}>端口映射</h4>
            <span className="count-chip">{network.services.length}</span>
          </div>
          <Button
            variant="soft"
            size="sm"
            icon={<Plus size={15} />}
            onClick={() => onAddService(network)}
            disabled={atServiceLimit}
            title={atServiceLimit ? `已达到单个网络的服务数量上限（${limits.maxServicesPerRoom} 个）` : '添加一条本地端口映射'}
          >
            添加服务
          </Button>
        </div>

        {network.services.length === 0 ? (
          <EmptyState
            icon={<Cable size={22} />}
            title="还没有端口映射"
            description="添加一条映射，把本机运行的游戏服务分享给网络里的成员。"
            action={
              <Button variant="soft" size="sm" icon={<Plus size={14} />} onClick={() => onAddService(network)}>
                添加第一个服务
              </Button>
            }
          />
        ) : (
          <ul className="service-list">
            {network.services.map((service) => (
              <li key={service.id} className="service-row" data-testid={`service-row-${service.name}`}>
                <span className={`proto-chip proto-chip--${service.protocol}`}>
                  {service.protocol.toUpperCase()}
                </span>
                <div className="service-row__main">
                  <div className="service-row__name">{service.name}</div>
                  <div className="service-row__map">
                    <span className="port-pill" title="房主本机运行游戏或服务的地址">
                      <span className="port-pill__label">本地</span>
                      <code>
                        127.0.0.1:{service.localPort}
                      </code>
                    </span>
                    <span className="map-arrow" aria-hidden="true">
                      <span className="map-arrow__line" />
                      <span className="map-arrow__head" />
                    </span>
                    <span className="port-pill port-pill--external" title="成员连接时使用的对外端口">
                      <span className="port-pill__label">对外</span>
                      <code>:{service.externalPort}</code>
                    </span>
                  </div>
                </div>
                <Button
                  variant="ghost-danger"
                  size="icon-sm"
                  icon={<Trash2 size={16} />}
                  aria-label={`删除端口映射「${service.name}」`}
                  title="删除端口映射"
                  onClick={() => onRemoveService(network, service)}
                />
              </li>
            ))}
          </ul>
        )}
        <p className="section__footnote">
          <span aria-hidden="true">提示</span>
          成员把游戏连接到 <code>对方回环地址:对外端口</code>，流量会经中继转发到你的 <code>127.0.0.1:本地端口</code>。
        </p>
      </section>

      {/* ------------------------------ 邀请码 ------------------------------ */}
      <HostInvitePanel network={network} nowMs={nowMs} onRequestInviteChange={onRequestInviteChange} />

      {/* ------------------------------ 成员 ------------------------------ */}
      <section className="section" aria-labelledby={`members-title-${network.id}`}>
        <div className="section__head">
          <div className="section__title">
            <span className="section__title-icon" aria-hidden="true">
              <Users size={16} />
            </span>
            <h4 id={`members-title-${network.id}`}>成员</h4>
            <span className="count-chip">
              {onlineCount}/{network.members.length} 在线
            </span>
          </div>
          <span className="section__hint">移出成员只吊销该设备，不会让邀请码失效</span>
        </div>

        {network.members.length === 0 ? (
          <EmptyState
            icon={<UserPlus size={22} />}
            title="还没有成员加入"
            description="复制上方的邀请码分享给好友，他们导入后会显示在这里。"
          />
        ) : (
          <ul className="member-list">
            {network.members.map((member, index) => (
              <li
                key={member.id}
                className={`member-row ${member.online ? '' : 'is-offline'}`}
                data-testid={`member-row-${member.deviceName}`}
              >
                <span className={`member-avatar member-avatar--t${(index % 3) + 1}`} aria-hidden="true">
                  {monogram(member.deviceName)}
                </span>
                <div className="member-row__main">
                  <div className="member-row__name">
                    <span>{member.deviceName}</span>
                    {member.online ? (
                      <span className="member-row__live">在线</span>
                    ) : (
                      <span className="member-row__away">离线</span>
                    )}
                  </div>
                  <div className="member-row__sub">
                    <span>
                      {member.online
                        ? '当前已连接'
                        : `上次在线 ${formatShortDateTime(member.lastSeenAt * 1000)}`}
                    </span>
                    <span className="dot-sep" aria-hidden="true">
                      ·
                    </span>
                    <span>加入于 {formatShortDateTime(member.joinedAt * 1000)}</span>
                  </div>
                </div>
                <code className="member-row__id" title={member.id}>
                  #{member.id.slice(0, 6)}
                </code>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  icon={<UserMinus size={15} />}
                  aria-label={`移出成员「${member.deviceName}」`}
                  onClick={() => onKick(network, member)}
                >
                  移出
                </Button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

interface HostInvitePanelProps {
  network: Network;
  nowMs: number;
  onRequestInviteChange: (network: Network, ttl: InviteTtl) => void;
}

function HostInvitePanel({ network, nowMs, onRequestInviteChange }: HostInvitePanelProps) {
  const { toast } = useApp();
  const { copiedKey, copy } = useCopy();
  const invite = network.invite;

  if (!invite) {
    const canGenerate = network.status === 'running';
    return (
      <section className="invite-panel invite-panel--empty" aria-label="邀请成员">
        <div className="invite-panel__head">
          <div className="section__title">
            <span className="section__title-icon" aria-hidden="true">
              <Ticket size={16} />
            </span>
            <h4>邀请成员</h4>
          </div>
          <Button
            variant="soft"
            size="sm"
            icon={<RefreshCw size={14} />}
            disabled={!canGenerate}
            onClick={() => onRequestInviteChange(network, '7d')}
            title={canGenerate ? '生成一枚 7 日有效的邀请码（之后可调整有效期或更换）' : '请先开启网络并等待在线后再生成邀请码'}
          >
            生成邀请码
          </Button>
        </div>
        <p className="invite-panel__desc">
          {canGenerate
            ? '当前网络还没有可用的邀请码，请生成一枚 7 日有效邀请码；生成后可随时调整有效期或更换。'
            : '当前网络还没有可用的邀请码；请先开启网络并等待在线，再生成邀请码。'}
        </p>
      </section>
    );
  }

  const expiry = describeInvite(invite, nowMs);
  const copied = copiedKey === 'invite';
  // 真实核心要求网络在线才能更换邀请码/调整有效期（需要服务端权威时间登记）；离线时仅可复制当前邀请码。
  const canRotate = network.status === 'running';

  const handleCopy = async () => {
    const ok = await copy(invite.code, 'invite');
    if (ok) {
      toast('success', '邀请码已复制，快发给好友吧');
    } else {
      toast('error', '复制失败，请手动选中邀请码文本后复制');
    }
  };

  return (
    <section
      className={`invite-panel ${expiry.expired ? 'is-expired' : ''}`}
      aria-labelledby={`invite-title-${network.id}`}
    >
      <div className="invite-panel__head">
        <div className="section__title">
          <span className="section__title-icon section__title-icon--pink" aria-hidden="true">
            <Ticket size={16} />
          </span>
          <h4 id={`invite-title-${network.id}`}>邀请成员</h4>
          <span className="version-chip">第 {invite.version} 版</span>
        </div>
        <div className="ttl-group" role="radiogroup" aria-label="邀请码有效期">
          {TTL_OPTIONS.map((option) => {
            const active = invite.ttl === option.value;
            return (
              <button
                key={option.value}
                type="button"
                role="radio"
                aria-checked={active}
                disabled={!canRotate}
                title={
                  !canRotate
                    ? '网络未在线：请先开启网络并等待连接成功后再更换邀请码或调整有效期'
                    : active
                      ? `当前有效期：${option.hint}`
                      : `切换为${option.longLabel}（会生成新邀请码）`
                }
                className={`ttl-option ${active ? 'is-active' : ''}`}
                onClick={() => {
                  if (!active) onRequestInviteChange(network, option.value);
                }}
              >
                {option.label}
              </button>
            );
          })}
        </div>
      </div>

      <p className="invite-panel__desc">
        好友导入邀请码后会自动获得本网络的回环连接地址。邀请码内含服务器地址与房间密钥，请只发给信任的人。
      </p>

      <div className={`invite-expiry ${expiry.expired ? 'is-expired' : ''}`}>
        <Clock size={14} aria-hidden="true" />
        <span data-testid="invite-expiry">{expiry.text}</span>
      </div>

      {!canRotate ? (
        <div className="invite-panel__offline" role="status">
          <Info size={14} aria-hidden="true" />
          <span>网络当前未在线：仍可复制上方邀请码，但更换邀请码或调整有效期需先开启网络并等待在线。</span>
        </div>
      ) : null}

      <div className="invite-code-box">
        <code className="invite-code" data-testid="invite-code" aria-label="当前邀请码">
          {invite.code}
        </code>
        <div className="invite-code-box__actions">
          <Button
            variant="primary"
            size="md"
            icon={copied ? <Check size={16} /> : <Copy size={16} />}
            onClick={handleCopy}
            aria-label="复制邀请码"
          >
            {copied ? '已复制' : '复制邀请码'}
          </Button>
          <Button
            variant="secondary"
            size="md"
            icon={<RefreshCw size={15} />}
            onClick={() => onRequestInviteChange(network, invite.ttl)}
            disabled={!canRotate}
            title={
              canRotate
                ? `更换邀请码（保持${ttlLabel(invite.ttl)}有效期，旧邀请码立即失效）`
                : '网络未在线：请先开启网络并等待连接成功后再更换邀请码'
            }
            aria-label="更换邀请码"
          >
            更换
          </Button>
        </div>
      </div>
    </section>
  );
}
