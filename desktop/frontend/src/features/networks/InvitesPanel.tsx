import { useEffect, useState } from 'react';
import { Check, Copy, Info, RefreshCw, ShieldOff, Ticket, Trash2 } from 'lucide-react';
import type { InviteRecord, Limits, Network } from '../../api/types';
import {
  INVITE_TTL_OPTIONS,
  PLAYER_INVITE_TTL_SECONDS,
  ROLE_HOST,
  ROLE_PLAYER,
} from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { Identity, RoleBadge, primaryName } from '../../components/Identity';
import { useCopy } from '../../hooks/useCopy';
import { deriveInviteStatus, describeOwnInvite, formatUnixTime, ttlLabel } from '../../lib/format';
import {
  canCreateInvite,
  canRevokeInvite,
  inviteTtlAllowed,
  isOwnInviteRecord,
  type Actor,
} from '../../lib/permissions';

export interface InvitesPanelProps {
  network: Network;
  limits: Limits;
  busy: boolean;
  onRequestCreate: (ttlSeconds: number) => void;
  onRequestReplace: (ttlSeconds: number) => void;
  onRequestRevoke: (record: InviteRecord) => void;
}

const STATUS_TONE: Record<string, string> = {
  active: 'success',
  replaced: 'muted',
  revoked: 'muted',
  expired: 'warning',
  invalid: 'danger',
};

/**
 * 邀请码面板：
 *  - 房主/管理员：可选 1 日 / 3 日 / 7 日 / 长期，生成/更换/撤销自己的唯一 active 邀请码；
 *  - 玩家：固定 10 分钟（600 秒），不提供任何时长选择，只可生成/更换/撤销与复制；
 *  - 访客：无邀请码入口，仅能看到自己的历史记录（通常为空）；
 *  - 邀请记录按权限范围展示（创建者、创建/过期时间、状态），只对可见且 active 的记录提供撤销；
 *  - 永远不展示他人的明文或摘要；加入一律为访客的说明常驻。
 */
export function InvitesPanel({
  network,
  limits,
  busy,
  onRequestCreate,
  onRequestReplace,
  onRequestRevoke,
}: InvitesPanelProps) {
  const { toast, nowMs } = useApp();
  const { copiedKey, copy } = useCopy();
  const actor: Actor = { role: network.role, memberId: network.myMemberId };
  const canCreate = canCreateInvite(network.role);
  const isPlayer = network.role === ROLE_PLAYER;
  const [ttlSeconds, setTtlSeconds] = useState<number>(() =>
    network.ownInvite && inviteTtlAllowed(network.role, network.ownInvite.ttlSeconds) ? network.ownInvite.ttlSeconds : 604800,
  );

  useEffect(() => {
    if (network.ownInvite && inviteTtlAllowed(network.role, network.ownInvite.ttlSeconds)) {
      setTtlSeconds(network.ownInvite.ttlSeconds);
    }
  }, [network.ownInvite, network.role]);

  const selectedTtl = isPlayer ? PLAYER_INVITE_TTL_SECONDS : ttlSeconds;
  const own = network.ownInvite;
  const ownExpiry = own ? describeOwnInvite(own, nowMs) : null;
  const ownUsable = own !== null && ownExpiry !== null && !ownExpiry.expired;
  const offline = network.status !== 'online';

  const handleCopy = async () => {
    if (!own) return;
    const ok = await copy(own.code, 'own-invite');
    if (ok) toast('success', '邀请码已复制到剪贴板，把它发给好友即可');
    else toast('error', '复制失败，请手动选中邀请码文本后复制');
  };

  return (
    <div className="v2-panel-body" data-testid="invites-panel">
      <div className="v2-note v2-note--info" data-testid="invite-join-note">
        <Info size={15} aria-hidden="true" />
        <span>
          <strong>加入一律为访客：</strong>任何人通过邀请码加入后初始身份都是访客（只能访问在线隧道，不能创建隧道或分享邀请码）；房主或管理员之后可以将其调整为玩家或管理员。
        </span>
      </div>

      {canCreate ? (
        <section className="v2-self-invite" aria-label="我的邀请码" data-testid="my-invite-card">
          <div className="v2-self-invite__head">
            <div className="v2-self-invite__title">
              <span className="settings-card__icon settings-card__icon--pink" aria-hidden="true">
                <Ticket size={17} />
              </span>
              <div>
                <h4>我的邀请码</h4>
                <p>
                  每个身份同一时刻只有一张有效的邀请码；生成新码会立即替换并作废旧码。你当前的角色为
                  <strong>{network.role === ROLE_HOST ? '房主' : network.role === ROLE_PLAYER ? '玩家' : '管理员'}</strong>。
                </p>
              </div>
            </div>
          </div>

          {isPlayer ? (
            <div className="v2-fixed-ttl" data-testid="invite-fixed-ttl">
              <strong>固定 10 分钟有效</strong>
              <span>玩家邀请码固定为 600 秒（10 分钟），不能修改时长，只可刷新 / 更换。</span>
            </div>
          ) : (
            <div className="v2-ttl-row">
              <span className="v2-ttl-row__label" id={`ttl-label-${network.id}`}>
                邀请码时长
              </span>
              <div className="v2-ttl-options" role="radiogroup" aria-label="邀请码时长">
                {INVITE_TTL_OPTIONS.map((option) => {
                  const active = selectedTtl === option.seconds;
                  return (
                    <button
                      key={option.seconds}
                      type="button"
                      role="radio"
                      aria-checked={active}
                      className={`v2-ttl-option ${active ? 'is-active' : ''}`}
                      title={option.hint}
                      disabled={busy}
                      onClick={() => setTtlSeconds(option.seconds)}
                    >
                      {option.label}
                    </button>
                  );
                })}
              </div>
              <span className="v2-ttl-row__hint">
                {INVITE_TTL_OPTIONS.find((o) => o.seconds === selectedTtl)?.hint ?? '选择有效期'}
              </span>
            </div>
          )}

          {ownUsable && own && ownExpiry ? (
            <>
              <div className="v2-invite-box">
                <code className="v2-invite-code" data-testid="own-invite-code">
                  {own.code}
                </code>
                <div className="v2-invite-box__actions">
                  <Button
                    variant="soft"
                    size="sm"
                    icon={copiedKey === 'own-invite' ? <Check size={14} /> : <Copy size={14} />}
                    aria-label="复制邀请码"
                    onClick={() => void handleCopy()}
                  >
                    {copiedKey === 'own-invite' ? '已复制' : '复制邀请码'}
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    icon={<RefreshCw size={14} />}
                    disabled={busy || offline}
                    title={offline ? '网络当前离线，重新连接后才能更换邀请码' : '生成新密钥并立即替换当前邀请码'}
                    aria-label="更换邀请码"
                    onClick={() => onRequestReplace(selectedTtl)}
                  >
                    更换邀请码
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    icon={<ShieldOff size={14} />}
                    disabled={busy || offline}
                    aria-label="撤销我的邀请码"
                    onClick={() => onRequestRevoke(network.invites.find((r) => r.inviteId === own.inviteId) ?? {
                      inviteId: own.inviteId,
                      inviterType: network.role === ROLE_HOST ? 'host' : 'member',
                      inviterId: network.role === ROLE_HOST ? '' : network.myMemberId,
                      inviterRole: network.role,
                      ttlSeconds: own.ttlSeconds,
                      expiresAt: own.expiresAt,
                      createdAt: own.createdAt,
                      status: 'active',
                    })}
                  >
                    撤销
                  </Button>
                </div>
              </div>
              <p className="invite-expiry" data-testid="own-invite-expiry">
                <Ticket size={13} aria-hidden="true" /> 时长 {ttlLabel(own.ttlSeconds)} · {ownExpiry.text}
              </p>
            </>
          ) : (
            <div className="v2-invite-empty">
              <p data-testid="no-own-invite">你当前没有有效的邀请码{own && ownExpiry?.expired ? '（上一枚已过期）' : ''}。</p>
              <Button
                variant="primary"
                size="sm"
                icon={<Ticket size={15} />}
                disabled={busy || offline}
                title={offline ? '网络当前离线，重新连接后才能生成邀请码' : '生成一张新的邀请码'}
                aria-label="生成邀请码"
                onClick={() => onRequestCreate(selectedTtl)}
              >
                生成邀请码
              </Button>
            </div>
          )}

          {offline ? (
            <p className="v2-panel-note v2-panel-note--warn">网络当前离线：重新连接后才能生成、更换或撤销邀请码。</p>
          ) : null}

          <p className="v2-privacy" data-testid="invite-privacy-note">
            只有你能看到并复制自己的邀请码明文；邀请记录只展示创建者、时间与状态等元数据，<strong>看不到他人明文或摘要</strong>。
          </p>
        </section>
      ) : (
        <div className="v2-note v2-note--muted" data-testid="guest-no-invite">
          <ShieldOff size={15} aria-hidden="true" />
          <span>访客不能创建或分享邀请码。你可以访问网络内的在线隧道；下方只显示你自己的历史记录（通常为空）。</span>
        </div>
      )}

      <section className="v2-records" aria-label="邀请记录">
        <div className="v2-records__head">
          <h4>邀请记录</h4>
          <span className="count-chip">{network.invites.length}</span>
          <span className="v2-records__scope">
            {network.role === ROLE_HOST
              ? '房主可见全部记录（含已失效历史与被移出成员的历史）'
              : network.role === 2
                ? '管理员可见自己创建的记录，以及当前玩家/访客成员创建的记录；看不到房主或其他管理员的邀请'
                : network.role === ROLE_PLAYER
                  ? '玩家只能看到自己创建的记录'
                  : '访客只能看到自己的历史记录'}
            ；每网络最多保留 {limits.maxInviteRecordsPerNetwork} 条历史。
          </span>
        </div>

        {network.invites.length === 0 ? (
          <p className="v2-empty-line">暂无可见的邀请记录。</p>
        ) : (
          <div className="v2-table-wrap">
            <table className="v2-table">
              <thead>
                <tr>
                  <th scope="col">创建者</th>
                  <th scope="col">创建时间</th>
                  <th scope="col">过期时间</th>
                  <th scope="col">状态</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                {network.invites.map((rec) => {
                  const derived = deriveInviteStatus(rec, nowMs);
                  const member =
                    rec.inviterType === 'member' ? network.members.find((m) => m.memberId === rec.inviterId) : undefined;
                  const inviterNickname = rec.inviterType === 'host' ? network.host.nickname : member?.nickname;
                  const inviterDevice =
                    rec.inviterType === 'host' ? network.host.deviceName : (member?.deviceName ?? '已离开的成员');
                  const inviterName = primaryName(inviterNickname, inviterDevice);
                  const ownRecord = isOwnInviteRecord(actor, rec);
                  const revocable = canRevokeInvite(actor, { ...rec, status: derived.status }, network.members);
                  return (
                    <tr key={rec.inviteId} data-testid={`invite-row-${rec.inviteId}`} data-status={derived.status}>
                      <td>
                        <div className="v2-inviter-cell">
                          <Identity nickname={inviterNickname} deviceName={inviterDevice} deviceHint="邀请者只读设备名（自动获取）" />
                          <span className="v2-inviter-tags">
                            <RoleBadge role={rec.inviterRole} />
                            <span className="v2-created-role">创建时角色</span>
                            {ownRecord ? <span className="v2-self-chip">我创建</span> : null}
                          </span>
                        </div>
                      </td>
                      <td>
                        <span className="v2-mono-time">{formatUnixTime(rec.createdAt)}</span>
                      </td>
                      <td>
                        <span className="v2-mono-time">
                          {rec.expiresAt === 0 ? '长期有效' : formatUnixTime(rec.expiresAt)}
                        </span>
                        <span className="v2-cell-sub">时长 {ttlLabel(rec.ttlSeconds)}</span>
                      </td>
                      <td>
                        <span className={`v2-tag v2-tag--${STATUS_TONE[derived.status] ?? 'muted'}`} data-testid={`invite-status-${rec.inviteId}`}>
                          {derived.label}
                        </span>
                        {derived.detail ? <span className="v2-cell-sub">{derived.detail}</span> : null}
                      </td>
                      <td>
                        {revocable ? (
                          <Button
                            variant="ghost-danger"
                            size="sm"
                            icon={<Trash2 size={14} />}
                            disabled={busy}
                            aria-label={`撤销邀请码：${inviterName}（${formatUnixTime(rec.createdAt)}）`}
                            onClick={() => onRequestRevoke(rec)}
                          >
                            撤销
                          </Button>
                        ) : (
                          <span className="v2-readonly-note">{derived.status === 'active' ? '仅创建者可撤销' : '不可撤销'}</span>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
        <p className="v2-privacy">
          邀请记录只包含公开元数据（创建者、创建/过期时间、状态）；任何人的邀请码明文与摘要都不会出现在这里。
        </p>
      </section>
    </div>
  );
}
