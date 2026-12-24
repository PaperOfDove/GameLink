import { useId, useState, type ReactNode } from 'react';
import {
  Cable,
  Lock,
  Network as NetworkIcon,
  RefreshCw,
  ShieldOff,
  Ticket,
  Trash2,
  Unlock,
  UserMinus,
  Users,
} from 'lucide-react';
import type {
  InviteRecord,
  Limits,
  MemberRole,
  MemberState,
  Network,
  Tunnel,
} from '../../api/types';
import { ROLE_ADMIN, ROLE_GUEST, ROLE_LABEL, ROLE_PLAYER } from '../../api/types';
import { useApp } from '../../app/context';
import { Button } from '../../components/Button';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { Identity, RoleBadge, primaryName } from '../../components/Identity';
import { StatusPill } from '../../components/StatusPill';
import { Switch } from '../../components/Switch';
import { errorMessage } from '../../lib/errors';
import { formatUnixTime, ttlLabel } from '../../lib/format';
import { isOwnTunnel, type Actor } from '../../lib/permissions';
import { InvitesPanel } from './InvitesPanel';
import { MembersPanel } from './MembersPanel';
import { TunnelFormModal } from './TunnelFormModal';
import { TunnelsPanel } from './TunnelsPanel';

type TabKey = 'tunnels' | 'members' | 'invites';

type ConfirmState =
  | { kind: 'deleteNetwork' }
  | { kind: 'createInvite'; ttlSeconds: number; replace: boolean }
  | { kind: 'revokeInvite'; record: InviteRecord; own: boolean }
  | { kind: 'deleteTunnel'; tunnel: Tunnel }
  | { kind: 'lockTunnel'; tunnel: Tunnel }
  | { kind: 'unlockTunnel'; tunnel: Tunnel }
  | { kind: 'setRole'; member: MemberState; newRole: MemberRole }
  | { kind: 'kick'; member: MemberState };

interface ConfirmContent {
  title: string;
  message: ReactNode;
  detail: ReactNode;
  confirmLabel: string;
  tone: 'primary' | 'danger' | 'warning';
  icon: ReactNode;
}

function buildConfirm(network: Network, state: ConfirmState): ConfirmContent {
  const actor: Actor = { role: network.role, memberId: network.myMemberId };
  const hostName = primaryName(network.host.nickname, network.host.deviceName);
  const memberName = (m: MemberState) => primaryName(m.nickname, m.deviceName);

  switch (state.kind) {
    case 'deleteNetwork':
      return {
        title: `永久删除网络「${network.name}」？`,
        message: '这是永久删除操作：只删除中继服务器上持久保存的这个网络，不影响你加入的其他网络。',
        detail:
          '删除后：所有在线成员立即断开，之后需要新邀请码才能重新加入；全部隧道、邀请记录与设备指纹封禁记录一并清除，端口与配额释放。此操作不可撤销，也不会保留旧成员或旧邀请码。',
        confirmLabel: '永久删除网络',
        tone: 'danger',
        icon: <Trash2 size={20} />,
      };
    case 'createInvite': {
      const ttl = ttlLabel(state.ttlSeconds);
      return state.replace
        ? {
            title: '更换邀请码？',
            message: (
              <>
                将生成一张新的 <strong>{ttl}</strong> 邀请码，并立即替换你在「{network.name}」中的当前邀请码。
              </>
            ),
            detail:
              '当前邀请码（包括已经分享出去的明文）会立即失效；已经加入的成员不受影响。新成员必须使用新邀请码加入，且加入后一律为访客。',
            confirmLabel: '更换邀请码',
            tone: 'primary',
            icon: <RefreshCw size={20} />,
          }
        : {
            title: '生成邀请码？',
            message: (
              <>
                将为你在「{network.name}」中生成一张 <strong>{ttl}</strong> 有效的邀请码。
              </>
            ),
            detail:
              '邀请码明文只保存在本机并只展示给你，其他人看不到明文。新成员使用后一律以访客身份加入，之后可由房主或管理员调整角色。',
            confirmLabel: '生成邀请码',
            tone: 'primary',
            icon: <Ticket size={20} />,
          };
    }
    case 'revokeInvite': {
      const member =
        state.record.inviterType === 'member'
          ? network.members.find((m) => m.memberId === state.record.inviterId)
          : undefined;
      const inviterName =
        state.record.inviterType === 'host'
          ? hostName
          : primaryName(member?.nickname ?? (member ? undefined : '已离开的成员'), member?.deviceName ?? '');
      return {
        title: state.own ? '撤销我的邀请码？' : '撤销这枚邀请码？',
        message: (
          <>
            将撤销由 <strong>{inviterName}</strong> 创建的邀请码（时长 {ttlLabel(state.record.ttlSeconds)}，创建于{' '}
            {formatUnixTime(state.record.createdAt)}，当前状态：有效）。
          </>
        ),
        detail:
          '撤销后该邀请码立即失效，无法再用于加入网络；已经通过它加入的成员不受影响。若这是你自己的当前邀请码，本机保存的明文也会被清除，需要重新生成才能分享。此操作不可撤销。',
        confirmLabel: '撤销邀请码',
        tone: 'danger',
        icon: <ShieldOff size={20} />,
      };
    }
    case 'deleteTunnel': {
      const tunnel = state.tunnel;
      const isOwn = isOwnTunnel(actor, tunnel);
      const ownerMember =
        tunnel.ownerType === 'member' ? network.members.find((m) => m.memberId === tunnel.ownerId) : undefined;
      const ownerName =
        tunnel.ownerType === 'host' ? hostName : primaryName(ownerMember?.nickname, ownerMember?.deviceName ?? '已离开的成员');
      return {
        title: `删除隧道「${tunnel.name}」？`,
        message: isOwn ? (
          <>
            将删除你在「{network.name}」中的隧道「{tunnel.name}」（{tunnel.protocol.toUpperCase()} 对外 :
            {tunnel.externalPort}）。
          </>
        ) : (
          <>
            将以 <strong>{ROLE_LABEL[network.role]}</strong> 身份删除所有者「{ownerName}」的隧道「{tunnel.name}」（
            {tunnel.protocol.toUpperCase()} 对外 :{tunnel.externalPort}）。
          </>
        ),
        detail:
          '删除后，该隧道的端口与配额占位立即释放，所有经它转发的连接会被中断；若所有者是玩家，其剩余隧道会按配额规则重新计算（总数不超过 2 条时全部恢复资格）。此操作不可撤销。',
        confirmLabel: '删除隧道',
        tone: 'danger',
        icon: <Trash2 size={20} />,
      };
    }
    case 'lockTunnel': {
      const tunnel = state.tunnel;
      const ownerMember =
        tunnel.ownerType === 'member' ? network.members.find((m) => m.memberId === tunnel.ownerId) : undefined;
      const ownerName =
        tunnel.ownerType === 'host' ? hostName : primaryName(ownerMember?.nickname, ownerMember?.deviceName ?? '已离开的成员');
      const upgrade = tunnel.lock?.level === 'admin' && network.role === 1;
      const hostLock = network.role === 1;
      return {
        title: upgrade ? `升级为房主锁定「${tunnel.name}」？` : `锁定隧道「${tunnel.name}」？`,
        message: (
          <>
            将禁用所有者「{ownerName}」的隧道「{tunnel.name}」（{tunnel.protocol.toUpperCase()} 对外 :
            {tunnel.externalPort}）。
          </>
        ),
        detail: upgrade
          ? '该隧道当前为管理员级锁定；升级为房主级锁定后，仅房主可以解除，管理员不能再解锁。隧道保持离线，进行中的连接已被中断。'
          : hostLock
            ? '将施加房主级锁定：隧道立即离线，所有经它转发的连接中断；只有房主可以解除。所有者仍可停用自己的隧道或删除它，但不能启用被锁定的隧道，也不能借此绕过锁。'
            : '将施加管理员级锁定：隧道立即离线，所有经它转发的连接中断；管理员或房主可以解除。所有者不能启用被锁定的隧道，但不能修改他人隧道的参数或启停。',
        confirmLabel: upgrade ? '升级为房主锁定' : hostLock ? '确认锁定（房主级）' : '确认锁定（管理员级）',
        tone: 'warning',
        icon: <Lock size={20} />,
      };
    }
    case 'unlockTunnel': {
      const tunnel = state.tunnel;
      return {
        title: `解除隧道「${tunnel.name}」的锁定？`,
        message: (
          <>
            将解除「{tunnel.name}」上的
            <strong>{tunnel.lock?.level === 'host' ? '房主级' : '管理员级'}</strong>锁定。
          </>
        ),
        detail:
          '解锁不会恢复此前被中断的连接；若所有者已启用该隧道、未被配额禁用且所有者在线，隧道会重新上线并接受新连接。',
        confirmLabel: '解除锁定',
        tone: 'primary',
        icon: <Unlock size={20} />,
      };
    }
    case 'setRole': {
      const { member, newRole } = state;
      const from = ROLE_LABEL[member.role];
      const to = ROLE_LABEL[newRole];
      let consequence: string;
      if (member.role === ROLE_GUEST && newRole === ROLE_PLAYER) {
        consequence =
          '访客被改为玩家后，其原有访客保留隧道不会自动恢复启用（需其本人重新启用，且受玩家最多 2 条配额约束）；现在可创建至多 2 条隧道并拥有一张固定 10 分钟的邀请码。';
      } else if (newRole === ROLE_ADMIN) {
        consequence =
          '成为管理员后可创建 1 日 / 3 日 / 7 日或长期邀请码，并可锁定、删除玩家隧道及管理玩家与访客；管理员不能管理其他管理员或房主，也不能再授予管理员。';
      } else if (newRole === ROLE_PLAYER) {
        consequence =
          '成为玩家后其自有隧道按玩家配额重算：仅最新 2 条有效，第 3 条及以后会被配额禁用并离线（不会删除）；玩家邀请码固定 10 分钟，只能刷新/更换。';
      } else if (member.role === ROLE_ADMIN) {
        consequence =
          '管理员被改为访客后，其全部自有隧道转为“访客保留”：强制停用、仅可删除，不能再启用、停用或修改参数；也不再能管理成员或锁定他人隧道。';
      } else {
        consequence =
          '玩家被改为访客后，其全部自有隧道转为“访客保留”：强制停用、仅可删除，不能再启用、停用或修改参数；访客也不能创建隧道或分享邀请码。';
      }
      return {
        title: `将「${memberName(member)}」改为${to}？`,
        message: (
          <>
            确定把成员「{memberName(member)}」的角色由 <strong>{from}</strong> 调整为 <strong>{to}</strong> 吗？
          </>
        ),
        detail: (
          <>
            其当前有效的邀请码会立即失效（角色变更后需按新角色重新生成）。{consequence}
            <br />
            角色变更即时生效并广播给所有在线成员；若其在线，连接保持。
          </>
        ),
        confirmLabel: `确认改为${to}`,
        tone: newRole === 4 ? 'warning' : 'primary',
        icon: <Users size={20} />,
      };
    }
    case 'kick': {
      const member = state.member;
      return {
        title: `移出成员「${memberName(member)}」？`,
        message: (
          <>
            确定要把「{memberName(member)}」（当前角色：{ROLE_LABEL[member.role]}）从网络「{network.name}」中永久移出吗？
            对方将立即断开与本网络的连接。
          </>
        ),
        detail: (
          <>
            <strong>移出的后果：</strong>
            <br />
            1. 该设备的指纹会被<strong>永久拉黑</strong>：即使更换邀请码或重新加入也会被拒绝，直到网络被删除；
            <br />
            2. 其<strong>全部隧道将被删除</strong>，经这些隧道转发的连接立即中断，端口与配额占位释放；
            <br />
            3. 其作为邀请者创建的所有有效邀请码同时作废（已通过其邀请码加入的其他成员不受影响）；
            <br />
            此操作不可撤销。
          </>
        ),
        confirmLabel: '移出并永久拉黑',
        tone: 'danger',
        icon: <UserMinus size={20} />,
      };
    }
  }
}

export interface NetworkCardProps {
  network: Network;
  limits: Limits;
}

/** 网络卡片：头部（身份 / 状态 / 连接开关）+ 标签页（隧道 / 成员 / 邀请码）与全部确认弹窗。 */
export function NetworkCard({ network: n, limits }: NetworkCardProps) {
  const { bridge, refresh, toast } = useApp();
  const [tab, setTab] = useState<TabKey>('tunnels');
  const [netPending, setNetPending] = useState(false);
  const [pendingServiceId, setPendingServiceId] = useState<string | null>(null);
  const [tunnelModal, setTunnelModal] = useState<{ tunnel?: Tunnel } | null>(null);
  const [confirm, setConfirm] = useState<ConfirmState | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);
  const baseId = useId();

  const me =
    n.role === 1
      ? { nickname: n.host.nickname, deviceName: n.host.deviceName, online: n.host.online }
      : (() => {
          const m = n.members.find((item) => item.memberId === n.myMemberId);
          return { nickname: m?.nickname, deviceName: m?.deviceName ?? '未知设备', online: m?.online ?? false };
        })();

  const notifyError = async (err: unknown) => {
    toast('error', errorMessage(err));
    await refresh();
  };

  const handleNetworkToggle = async () => {
    if (netPending) return;
    const next = !n.enabled;
    setNetPending(true);
    try {
      await bridge.setNetworkEnabled({ networkId: n.id, enabled: next });
      await refresh();
      toast(
        'success',
        next
          ? `已开启「${n.name}」，${n.role === 1 ? '房主已上线，网络恢复连接' : '已重新连接中继'}`
          : `已断开「${n.name}」；${n.role === 1 ? '网络仍持久保留在中继，成员与成员隧道不受影响' : '本机隧道与回环转发已停止'}`,
      );
    } catch (err) {
      await notifyError(err);
    } finally {
      setNetPending(false);
    }
  };

  const handleTunnelToggle = async (tunnel: Tunnel, enabled: boolean) => {
    if (pendingServiceId) return;
    setPendingServiceId(tunnel.serviceId);
    try {
      await bridge.setTunnelEnabled({ networkId: n.id, serviceId: tunnel.serviceId, enabled });
      await refresh();
      toast('success', enabled ? `已启用隧道「${tunnel.name}」` : `已停用隧道「${tunnel.name}」`);
    } catch (err) {
      await notifyError(err);
    } finally {
      setPendingServiceId(null);
    }
  };

  const handleConfirm = async () => {
    if (!confirm || confirmBusy) return;
    setConfirmBusy(true);
    try {
      switch (confirm.kind) {
        case 'deleteNetwork': {
          await bridge.deleteNetwork({ networkId: n.id });
          await refresh();
          toast('success', `已永久删除网络「${n.name}」`);
          break;
        }
        case 'createInvite': {
          await bridge.createInvite({ networkId: n.id, ttlSeconds: confirm.ttlSeconds });
          await refresh();
          toast(
            'success',
            confirm.replace
              ? `邀请码已更换为「${ttlLabel(confirm.ttlSeconds)}」有效，旧邀请码已失效`
              : `邀请码已生成（${ttlLabel(confirm.ttlSeconds)}有效），加入后一律为访客`,
          );
          break;
        }
        case 'revokeInvite': {
          await bridge.revokeInvite({ networkId: n.id, inviteId: confirm.record.inviteId });
          await refresh();
          toast('success', confirm.own ? '已撤销你的邀请码，本机明文已清除' : '已撤销该邀请码，它不能再用于加入网络');
          break;
        }
        case 'deleteTunnel': {
          await bridge.deleteTunnel({ networkId: n.id, serviceId: confirm.tunnel.serviceId });
          await refresh();
          toast('success', `已删除隧道「${confirm.tunnel.name}」`);
          break;
        }
        case 'lockTunnel': {
          await bridge.lockTunnel({ networkId: n.id, serviceId: confirm.tunnel.serviceId });
          await refresh();
          toast('success', `已锁定隧道「${confirm.tunnel.name}」，它将立即离线且所有者不能启用`);
          break;
        }
        case 'unlockTunnel': {
          await bridge.unlockTunnel({ networkId: n.id, serviceId: confirm.tunnel.serviceId });
          await refresh();
          toast('success', `已解除隧道「${confirm.tunnel.name}」的锁定`);
          break;
        }
        case 'setRole': {
          const name = primaryName(confirm.member.nickname, confirm.member.deviceName);
          await bridge.setMemberRole({ networkId: n.id, memberId: confirm.member.memberId, role: confirm.newRole });
          await refresh();
          toast('success', `已将「${name}」改为${ROLE_LABEL[confirm.newRole]}；其旧邀请码已失效，隧道状态已按新角色重算`);
          break;
        }
        case 'kick': {
          const name = primaryName(confirm.member.nickname, confirm.member.deviceName);
          await bridge.kickMember({ networkId: n.id, memberId: confirm.member.memberId });
          await refresh();
          toast('success', `已将「${name}」移出并永久拉黑设备指纹；其隧道已删除、邀请码已作废`);
          break;
        }
      }
      setConfirm(null);
    } catch (err) {
      toast('error', errorMessage(err));
      setConfirm(null);
      await refresh();
    } finally {
      setConfirmBusy(false);
    }
  };

  const content = confirm ? buildConfirm(n, confirm) : null;
  const tabs: Array<{ key: TabKey; label: string; icon: ReactNode; count?: number }> = [
    { key: 'tunnels', label: '隧道', icon: <Cable size={15} />, count: n.tunnels.length },
    { key: 'members', label: '成员', icon: <Users size={15} />, count: n.members.length + 1 },
    { key: 'invites', label: '邀请码', icon: <Ticket size={15} />, count: n.invites.length },
  ];

  return (
    <article className="network-card v2-card" data-testid={`network-card-${n.name}`} data-role={n.role}>
      <header className="v2-card__head">
        <div className="v2-card__title-wrap">
          <div className="v2-card__title-row">
            <h3 className="v2-card__title">{n.name}</h3>
            <RoleBadge role={n.role} withPrefix />
            <StatusPill status={n.status} />
            {n.latencyMs !== null && n.status === 'online' ? (
              <span className="v2-latency">
                <NetworkIcon size={12} aria-hidden="true" /> {n.latencyMs} ms
              </span>
            ) : null}
          </div>
          <div className="v2-card__meta">
            <span className="v2-card__server">
              <span className="v2-card__server-name">{n.serverName || n.serverAddress}</span>
              <code>{n.serverAddress}</code>
            </span>
            <span className="v2-item__sep" aria-hidden="true" />
            <span>
              本机回环 <code>{n.loopbackIp}</code>
            </span>
            <span className="v2-item__sep" aria-hidden="true" />
            <span>快照版本 r{n.revision}</span>
          </div>
        </div>
        <div className="v2-card__head-actions">
          <div className="v2-switch-wrap">
            <Switch
              checked={n.enabled}
              loading={netPending}
              label={`开启或断开网络「${n.name}」`}
              title={n.enabled ? '断开连接（网络与成员仍保留在中继）' : '重新连接中继'}
              onChange={() => void handleNetworkToggle()}
            />
            <span className="v2-switch-label">{n.enabled ? '已连接' : '已断开'}</span>
          </div>
          {n.role === 1 ? (
            <Button
              variant="ghost-danger"
              size="sm"
              icon={<Trash2 size={14} />}
              aria-label={`删除网络：${n.name}`}
              onClick={() => setConfirm({ kind: 'deleteNetwork' })}
            >
              删除网络
            </Button>
          ) : null}
        </div>
      </header>

      {n.statusMessage ? (
        <p className="v2-card__status-msg" role="status">
          {n.statusMessage}
        </p>
      ) : null}
      {n.listenErrors && n.listenErrors.length > 0 ? (
        <p className="v2-card__status-msg v2-card__status-msg--warn" role="status">
          回环映射提示：{n.listenErrors.join('；')}
        </p>
      ) : null}

      <div className="v2-card__profile" data-testid={`network-me-${n.name}`}>
        <span className="v2-card__profile-label">我在本网络</span>
        <Identity nickname={me.nickname} deviceName={me.deviceName} deviceHint="只读设备名（自动获取的计算机名/回退名）" />
        <RoleBadge role={n.role} />
        <span className={`v2-tag ${me.online ? 'v2-tag--success' : 'v2-tag--muted'}`}>{me.online ? '在线' : '离线'}</span>
        <span className="v2-card__profile-note">
          {n.role === 1
            ? '你是房主：可管理全部成员、邀请、隧道并删除网络；网络在房主离线时仍持久保留。'
            : '角色由房主分配，变更会实时生效；邀请记录与可用操作以你的当前角色为准。'}
        </span>
      </div>

      <div className="v2-tabs" role="tablist" aria-label={`网络「${n.name}」的内容`}>
        {tabs.map((item) => {
          const active = tab === item.key;
          const tabId = `${baseId}-tab-${item.key}`;
          const panelId = `${baseId}-panel-${item.key}`;
          return (
            <button
              key={item.key}
              id={tabId}
              type="button"
              role="tab"
              aria-selected={active}
              aria-controls={panelId}
              tabIndex={active ? 0 : -1}
              className={`v2-tab ${active ? 'is-active' : ''}`}
              onClick={() => setTab(item.key)}
              onKeyDown={(event) => {
                if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return;
                event.preventDefault();
                const index = tabs.findIndex((entry) => entry.key === item.key);
                const nextIndex = event.key === 'ArrowRight' ? (index + 1) % tabs.length : (index - 1 + tabs.length) % tabs.length;
                const next = tabs[nextIndex]!;
                setTab(next.key);
                document.getElementById(`${baseId}-tab-${next.key}`)?.focus();
              }}
            >
              <span aria-hidden="true">{item.icon}</span>
              <span>{item.label}</span>
              {item.count !== undefined ? <span className="v2-tab__count">{item.count}</span> : null}
            </button>
          );
        })}
      </div>

      <div
        id={`${baseId}-panel-${tab}`}
        role="tabpanel"
        aria-labelledby={`${baseId}-tab-${tab}`}
        className="v2-panel"
      >
        {tab === 'tunnels' ? (
          <TunnelsPanel
            network={n}
            limits={limits}
            pendingServiceId={pendingServiceId}
            onAdd={() => setTunnelModal({})}
            onEdit={(tunnel) => setTunnelModal({ tunnel })}
            onToggle={(tunnel, enabled) => void handleTunnelToggle(tunnel, enabled)}
            onRequestDelete={(tunnel) => setConfirm({ kind: 'deleteTunnel', tunnel })}
            onRequestLock={(tunnel) => setConfirm({ kind: 'lockTunnel', tunnel })}
            onRequestUnlock={(tunnel) => setConfirm({ kind: 'unlockTunnel', tunnel })}
          />
        ) : null}
        {tab === 'members' ? (
          <MembersPanel
            network={n}
            busy={confirmBusy}
            onRequestRoleChange={(member, newRole) => setConfirm({ kind: 'setRole', member, newRole })}
            onRequestKick={(member) => setConfirm({ kind: 'kick', member })}
          />
        ) : null}
        {tab === 'invites' ? (
          <InvitesPanel
            network={n}
            limits={limits}
            busy={confirmBusy}
            onRequestCreate={(ttlSeconds) => setConfirm({ kind: 'createInvite', ttlSeconds, replace: false })}
            onRequestReplace={(ttlSeconds) => setConfirm({ kind: 'createInvite', ttlSeconds, replace: true })}
            onRequestRevoke={(record) =>
              setConfirm({
                kind: 'revokeInvite',
                record,
                own: record.inviteId === n.ownInvite?.inviteId,
              })
            }
          />
        ) : null}
      </div>

      {tunnelModal ? (
        <TunnelFormModal
          network={n}
          limits={limits}
          tunnel={tunnelModal.tunnel}
          onClose={() => setTunnelModal(null)}
        />
      ) : null}

      {confirm && content ? (
        <ConfirmDialog
          title={content.title}
          message={content.message}
          detail={content.detail}
          confirmLabel={content.confirmLabel}
          tone={content.tone}
          icon={content.icon}
          busy={confirmBusy}
          onConfirm={() => void handleConfirm()}
          onCancel={() => {
            if (!confirmBusy) setConfirm(null);
          }}
        />
      ) : null}
    </article>
  );
}
