import { Cable, Eye, Lock, Pencil, Plus, Trash2, Unlock } from 'lucide-react';
import type { Limits, Network, Tunnel } from '../../api/types';
import { PROTOCOL_LABEL } from '../../api/types';
import { Button } from '../../components/Button';
import { EmptyState } from '../../components/EmptyState';
import { Identity, RoleBadge, primaryName } from '../../components/Identity';
import { Switch } from '../../components/Switch';
import { tunnelStatusTags } from '../../lib/format';
import {
  canCreateTunnel,
  isOwnTunnel,
  tunnelActions,
  tunnelOwnerRole,
  type Actor,
} from '../../lib/permissions';
import { isOwnTunnelFor } from '../../lib/tray';

export interface TunnelsPanelProps {
  network: Network;
  limits: Limits;
  pendingServiceId: string | null;
  onAdd: () => void;
  onEdit: (tunnel: Tunnel) => void;
  onToggle: (tunnel: Tunnel, enabled: boolean) => void;
  onRequestDelete: (tunnel: Tunnel) => void;
  onRequestLock: (tunnel: Tunnel) => void;
  onRequestUnlock: (tunnel: Tunnel) => void;
}

/** 隧道列表：按角色 / 所有权 / 锁 / 配额 / 保留状态显示可用操作，不提供任何绕过锁或配额的入口。 */
export function TunnelsPanel({
  network,
  limits,
  pendingServiceId,
  onAdd,
  onEdit,
  onToggle,
  onRequestDelete,
  onRequestLock,
  onRequestUnlock,
}: TunnelsPanelProps) {
  const actor: Actor = { role: network.role, memberId: network.myMemberId };
  const canCreate = canCreateTunnel(network.role);
  const offline = network.status !== 'online';
  const ownTunnels = network.tunnels.filter((t) => isOwnTunnelFor(network, t));
  const total = network.tunnels.length;
  const totalFull = total >= limits.maxTunnelsPerNetwork;
  const playerQuotaFull = network.role === 3 && ownTunnels.length >= limits.playerTunnelQuota;
  const addDisabled = offline || totalFull || playerQuotaFull;
  const addTitle = offline
    ? '网络当前离线，重新连接后才能添加隧道'
    : totalFull
      ? `已达到网络隧道总上限（${limits.maxTunnelsPerNetwork} 条）`
      : playerQuotaFull
        ? `玩家每人最多拥有 ${limits.playerTunnelQuota} 条隧道（配额已满，请先删除自己的旧隧道）`
        : '添加一条自己的隧道';

  return (
    <div className="v2-panel-body" data-testid="tunnels-panel">
      <div className="v2-hint-bar" data-testid="tunnel-quota-hint">
        <span className="v2-hint-bar__item">
          <Cable size={14} aria-hidden="true" /> 网络隧道总上限：
          <strong>
            {total} / {limits.maxTunnelsPerNetwork}
          </strong>{' '}
          条
        </span>
        <span className="v2-hint-bar__sep" aria-hidden="true" />
        <span className="v2-hint-bar__item">
          玩家配额：每人最多 <strong>{limits.playerTunnelQuota}</strong> 条
          {network.role === 3 ? (
            <strong data-testid="own-quota-count">（你当前自有 {ownTunnels.length} / {limits.playerTunnelQuota} 条）</strong>
          ) : (
            <span>（最新 2 条免配额，超出配额的隧道被禁用并离线）</span>
          )}
        </span>
        {canCreate ? (
          <Button
            variant="primary"
            size="sm"
            icon={<Plus size={15} />}
            disabled={addDisabled}
            title={addTitle}
            aria-label="添加隧道"
            onClick={onAdd}
          >
            添加隧道
          </Button>
        ) : (
          <span className="v2-readonly-note" data-testid="guest-no-tunnel">
            <Eye size={14} aria-hidden="true" /> 访客不能创建隧道，只能访问在线隧道；保留的隧道仅可删除。
          </span>
        )}
      </div>
      {offline ? (
        <p className="v2-panel-note" role="status">
          网络当前离线：隧道状态可能已过期，重新连接后才能管理隧道。
        </p>
      ) : null}
      {playerQuotaFull && !offline ? (
        <p className="v2-panel-note v2-panel-note--warn" data-testid="quota-full-note">
          玩家配额已满（{ownTunnels.length} / {limits.playerTunnelQuota} 条）：删除自己的旧隧道后才能创建新隧道；超出配额的第 3 条及以后隧道会被禁用，无法启用。
        </p>
      ) : null}

      {network.tunnels.length === 0 ? (
        <EmptyState
          icon={<Cable size={24} />}
          title="还没有隧道"
          description={
            canCreate
              ? '添加一条端口映射：把本机 127.0.0.1 上的游戏服务开放给网络内其他成员访问。'
              : '访客不能创建隧道；房主、管理员或玩家添加隧道后，你可以在线访问它们。'
          }
          action={
            canCreate ? (
              <Button variant="primary" icon={<Plus size={16} />} disabled={addDisabled} title={addTitle} onClick={onAdd}>
                添加第一条隧道
              </Button>
            ) : undefined
          }
        />
      ) : (
        <ul className="v2-list" aria-label="隧道列表">
          {network.tunnels.map((tunnel) => {
            const isOwn = isOwnTunnel(actor, tunnel);
            const ownerRole = tunnelOwnerRole(tunnel, network.members);
            const ownerMember = tunnel.ownerType === 'host' ? null : network.members.find((m) => m.memberId === tunnel.ownerId);
            const ownerNickname = tunnel.ownerType === 'host' ? network.host.nickname : ownerMember?.nickname;
            const ownerDevice = tunnel.ownerType === 'host' ? network.host.deviceName : (ownerMember?.deviceName ?? '已离开的成员');
            const ownerOnline = tunnel.ownerType === 'host' ? network.host.online : Boolean(ownerMember?.online);
            const actions = tunnelActions(actor, tunnel, network.members);
            const tags = tunnelStatusTags(tunnel, ownerOnline);
            const pending = pendingServiceId === tunnel.serviceId;
            const lockActor =
              tunnel.lock?.level === 'admin'
                ? network.members.find((m) => m.memberId === tunnel.lock?.actorId)
                : undefined;
            const ownerName = primaryName(ownerNickname, ownerDevice);
            return (
              <li
                key={tunnel.serviceId}
                className={`v2-item v2-tunnel-row ${tunnel.online ? 'is-online' : 'is-offline'}`}
                data-testid={`tunnel-row-${tunnel.name}`}
                data-online={tunnel.online}
                data-own={isOwn}
                data-owner-role={ownerRole}
              >
                <div className="v2-item__main">
                  <div className="v2-item__title-row">
                    <span className="v2-item__title">{tunnel.name}</span>
                    <span className={`proto-chip proto-chip--${tunnel.protocol}`}>{PROTOCOL_LABEL[tunnel.protocol]}</span>
                    {isOwn ? <span className="v2-self-chip">我创建</span> : null}
                    {tags.map((tag) => (
                      <span key={tag.key} className={`v2-tag v2-tag--${tag.tone}`} data-tag={tag.key}>
                        {tag.label}
                      </span>
                    ))}
                  </div>
                  <div className="v2-item__meta">
                    <span>
                      映射 <code>127.0.0.1:{tunnel.localPort}</code> → 对外 <code>:{tunnel.externalPort}</code>
                    </span>
                    <span className="v2-item__sep" aria-hidden="true" />
                    <span>
                      {isOwn && tunnel.ownerType === 'host'
                        ? `本机直连 127.0.0.1:${tunnel.localPort}（自有隧道不经中继）`
                        : `访问地址 ${network.loopbackIp}:${tunnel.externalPort}`}
                    </span>
                  </div>
                  <div className="v2-item__owner">
                    <span className="v2-item__owner-label">所有者</span>
                    <Identity nickname={ownerNickname} deviceName={ownerDevice} deviceHint="所有者只读设备名（自动获取）" />
                    <RoleBadge role={ownerRole} />
                    {tunnel.lock ? (
                      <span className="v2-lock-note" data-testid={`lock-note-${tunnel.name}`}>
                        <Lock size={12} aria-hidden="true" />
                        {tunnel.lock.level === 'host'
                          ? '由房主锁定'
                          : `由管理员${lockActor ? `「${primaryName(lockActor.nickname, lockActor.deviceName)}」` : ''}锁定`}
                      </span>
                    ) : null}
                    {!tunnel.enabled && !tunnel.guestRetained && !tunnel.lock && !tunnel.quotaDisabled && isOwn ? (
                      <span className="v2-lock-note">已由你停用</span>
                    ) : null}
                    {!tunnel.online && !tunnel.enabled && !tunnel.lock && !tunnel.quotaDisabled && !tunnel.guestRetained && !ownerOnline ? (
                      <span className="v2-lock-note">所有者离线</span>
                    ) : null}
                  </div>
                  {isOwn && !tunnel.enabled && actions.enableBlockedReason ? (
                    <p className="v2-blocked-note" data-testid={`blocked-note-${tunnel.name}`}>
                      {actions.enableBlockedReason}
                    </p>
                  ) : null}
                  {isOwn && tunnel.guestRetained ? (
                    <p className="v2-blocked-note" data-testid={`retained-note-${tunnel.name}`}>
                      访客保留隧道：已强制停用，仅可删除；不能启用、停用或修改参数。
                    </p>
                  ) : null}
                </div>

                <div className="v2-item__actions" aria-label={`隧道「${tunnel.name}」的操作`}>
                  {actions.showEnabledSwitch ? (
                    <div className="v2-switch-wrap">
                      <Switch
                        checked={tunnel.enabled}
                        loading={pending}
                        disabled={pending || (!tunnel.enabled && !actions.canEnable)}
                        label={`启用或停用隧道「${tunnel.name}」`}
                        title={
                          !tunnel.enabled && actions.enableBlockedReason
                            ? actions.enableBlockedReason
                            : tunnel.enabled
                              ? '停用后隧道立即离线（即使已被锁定也可停用）'
                              : '启用该隧道'
                        }
                        onChange={() => onToggle(tunnel, !tunnel.enabled)}
                      />
                      <span className="v2-switch-label">{tunnel.enabled ? '已启用' : '已停用'}</span>
                    </div>
                  ) : null}
                  {actions.canEdit ? (
                    <Button
                      variant="soft"
                      size="sm"
                      icon={<Pencil size={14} />}
                      aria-label={`编辑隧道：${tunnel.name}`}
                      onClick={() => onEdit(tunnel)}
                    >
                      编辑
                    </Button>
                  ) : null}
                  {actions.canLock && actions.lockLabel ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      icon={<Lock size={14} />}
                      aria-label={`${actions.lockLabel}：${tunnel.name}`}
                      onClick={() => onRequestLock(tunnel)}
                    >
                      {actions.lockLabel}
                    </Button>
                  ) : null}
                  {actions.canUnlock ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      icon={<Unlock size={14} />}
                      aria-label={`解锁隧道：${tunnel.name}`}
                      onClick={() => onRequestUnlock(tunnel)}
                    >
                      解锁
                    </Button>
                  ) : null}
                  {actions.canDelete ? (
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      icon={<Trash2 size={14} />}
                      aria-label={`删除隧道：${tunnel.name}`}
                      onClick={() => onRequestDelete(tunnel)}
                    >
                      删除
                    </Button>
                  ) : null}
                  {!actions.isOwn && !actions.canLock && !actions.canUnlock && !actions.canDelete ? (
                    <span className="v2-readonly-note" data-testid={`tunnel-readonly-${tunnel.name}`}>
                      <Eye size={13} aria-hidden="true" /> 只读（所有者：{ownerName}）
                    </span>
                  ) : null}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
