import { UserMinus, Users } from 'lucide-react';
import type { MemberRole, MemberState, Network } from '../../api/types';
import { ROLE_LABEL } from '../../api/types';
import { Button } from '../../components/Button';
import { EmptyState } from '../../components/EmptyState';
import { Identity, RoleBadge, primaryName } from '../../components/Identity';
import { formatUnixTime, monogram } from '../../lib/format';
import { assignableRoles, canKickMember } from '../../lib/permissions';

export interface MembersPanelProps {
  network: Network;
  busy: boolean;
  onRequestRoleChange: (member: MemberState, newRole: MemberRole) => void;
  onRequestKick: (member: MemberState) => void;
}

/**
 * 成员列表：房主置顶（role=1），成员按加入时间排列。
 *  - 房主：可把任意成员改为管理员/玩家/访客，可移出任意成员；
 *  - 管理员：仅可对当前为玩家/访客的成员切换 玩家↔访客，可移出玩家/访客；
 *    不提供管理管理员/房主或授予管理员的入口；
 *  - 玩家/访客：只读。
 */
export function MembersPanel({ network, busy, onRequestRoleChange, onRequestKick }: MembersPanelProps) {
  const hostName = primaryName(network.host.nickname, network.host.deviceName);

  return (
    <div className="v2-panel-body" data-testid="members-panel">
      {network.role === 1 ? (
        <p className="v2-panel-note">
          你是房主：可把任意成员设为管理员、玩家或访客，或移出任意成员（移出会永久拉黑其设备指纹并删除其隧道、作废其邀请码）。
        </p>
      ) : network.role === 2 ? (
        <p className="v2-panel-note v2-panel-note--warn" data-testid="admin-manage-note">
          你是管理员：只能把玩家改为访客或把访客改为玩家，或移出玩家/访客；不能管理其他管理员或房主，也不能授予管理员。管理员只能锁定/删除玩家隧道，不能修改他人隧道的参数或启停。
        </p>
      ) : (
        <p className="v2-panel-note">
          只有房主和管理员可以调整成员角色或移出成员；你的角色变更会由服务端快照实时生效。
        </p>
      )}

      <ul className="v2-list" aria-label="成员列表">
        <li className="v2-item v2-member-row" data-testid="member-row-host" data-role="1">
          <span className="v2-avatar v2-avatar--host" aria-hidden="true">
            {monogram(hostName)}
          </span>
          <div className="v2-item__main">
            <div className="v2-item__title-row">
              <Identity nickname={network.host.nickname} deviceName={network.host.deviceName} deviceHint="房主只读设备名（自动获取）" />
              <RoleBadge role={1} />
              {network.role === 1 ? <span className="v2-self-chip">我</span> : null}
              <span className={`v2-tag ${network.host.online ? 'v2-tag--success' : 'v2-tag--muted'}`} data-testid="host-online-state">
                {network.host.online ? '在线' : '离线'}
              </span>
            </div>
            <div className="v2-item__meta">
              <span>加入时间：{formatUnixTime(network.createdAt)}（网络创建者）</span>
              {network.host.lastSeenAt ? (
                <>
                  <span className="v2-item__sep" aria-hidden="true" />
                  <span>最近在线：{formatUnixTime(network.host.lastSeenAt)}</span>
                </>
              ) : null}
            </div>
          </div>
          <div className="v2-item__actions">
            <span className="v2-readonly-note">房主不可被管理</span>
          </div>
        </li>

        {network.members.length === 0 ? (
          <li className="v2-empty-line">
            <EmptyState
              icon={<Users size={22} />}
              title="还没有成员加入"
              description="分享你的邀请码，好友加入后一律成为访客；你可以再把他们设为玩家或管理员。"
            />
          </li>
        ) : null}

        {network.members.map((member) => {
          const isMe = member.memberId === network.myMemberId && network.role !== 1;
          const display = primaryName(member.nickname, member.deviceName);
          const roleOptions = assignableRoles(network.role, member.role);
          const canKick = canKickMember(network.role, member.role);
          return (
            <li
              key={member.memberId}
              className="v2-item v2-member-row"
              data-testid={`member-row-${member.deviceName}`}
              data-role={member.role}
              data-online={member.online}
            >
              <span className={`v2-avatar v2-avatar--role-${member.role} ${member.online ? '' : 'is-offline'}`} aria-hidden="true">
                {monogram(display)}
              </span>
              <div className="v2-item__main">
                <div className="v2-item__title-row">
                  <Identity nickname={member.nickname} deviceName={member.deviceName} />
                  <RoleBadge role={member.role} />
                  {isMe ? <span className="v2-self-chip">我</span> : null}
                  <span
                    className={`v2-tag ${member.online ? 'v2-tag--success' : 'v2-tag--muted'}`}
                    data-testid={`member-online-${member.deviceName}`}
                  >
                    {member.online ? '在线' : '离线'}
                  </span>
                </div>
                <div className="v2-item__meta">
                  <span>加入时间：{formatUnixTime(member.joinedAt)}</span>
                  <span className="v2-item__sep" aria-hidden="true" />
                  <span>最近在线：{formatUnixTime(member.lastSeenAt)}</span>
                </div>
              </div>
              <div className="v2-item__actions" aria-label={`成员「${display}」的管理操作`}>
                {roleOptions.length > 0 ? (
                  <label className="v2-role-select">
                    <span className="sr-only">修改成员「{display}」的角色</span>
                    <select
                      className="input v2-select"
                      aria-label={`修改成员「${display}」的角色`}
                      value={member.role}
                      disabled={busy}
                      onChange={(event) => {
                        const next = Number(event.target.value) as MemberRole;
                        if (next !== member.role) onRequestRoleChange(member, next);
                      }}
                    >
                      <option value={member.role}>{ROLE_LABEL[member.role]}（当前）</option>
                      {roleOptions.map((role) => (
                        <option key={role} value={role}>
                          {ROLE_LABEL[role]}
                        </option>
                      ))}
                    </select>
                  </label>
                ) : null}
                {canKick ? (
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    icon={<UserMinus size={14} />}
                    disabled={busy}
                    aria-label={`移出成员：${display}`}
                    onClick={() => onRequestKick(member)}
                  >
                    移出
                  </Button>
                ) : null}
                {roleOptions.length === 0 && !canKick ? (
                  <span className="v2-readonly-note" data-testid={`member-readonly-${member.deviceName}`}>
                    {network.role === 1 ? '无可用操作' : '不可管理'}
                  </span>
                ) : null}
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
