import { useMemo, useState, type ReactNode } from 'react';
import {
  Activity,
  Cable,
  Crown,
  Download,
  Inbox,
  Network as NetworkIcon,
  Plus,
  RefreshCw,
  Trash2,
  UserMinus,
  Users,
  Waypoints,
} from 'lucide-react';
import { bridge } from '../api';
import type { InviteTtl, Member, Network, Role, Service } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { DemoBanner } from '../components/DemoBanner';
import { EmptyState } from '../components/EmptyState';
import { AddServiceModal } from '../features/networks/AddServiceModal';
import { CreateNetworkModal } from '../features/networks/CreateNetworkModal';
import { ImportInviteModal } from '../features/networks/ImportInviteModal';
import { NetworkCard } from '../features/networks/NetworkCard';
import { errorMessage } from '../lib/errors';
import { ttlLabel } from '../lib/validators';

type RoleFilter = 'all' | Role;

type ConfirmState =
  | { type: 'invite'; networkId: string; networkName: string; ttl: InviteTtl; sameTtl: boolean }
  | { type: 'kick'; networkId: string; networkName: string; member: Member }
  | { type: 'removeService'; networkId: string; networkName: string; service: Service; loopbackIp: string };

interface ConfirmContent {
  title: string;
  message: ReactNode;
  detail: ReactNode;
  confirmLabel: string;
  tone: 'primary' | 'danger';
  icon: ReactNode;
}

function buildConfirmContent(state: ConfirmState): ConfirmContent {
  if (state.type === 'invite') {
    if (state.sameTtl) {
      return {
        title: '更换邀请码？',
        message: (
          <>
            将为网络「{state.networkName}」生成一枚新的 <strong>{ttlLabel(state.ttl)}</strong> 有效邀请码。
          </>
        ),
        detail: '当前显示的邀请码会立即失效；已经加入的成员不受影响。新成员必须使用新邀请码才能加入。',
        confirmLabel: '更换邀请码',
        tone: 'primary',
        icon: <RefreshCw size={20} />,
      };
    }
    return {
      title: '更换邀请码有效期？',
      message: (
        <>
          将把「{state.networkName}」的邀请码有效期改为 <strong>{ttlLabel(state.ttl)}</strong>，并生成一枚新的邀请码。
        </>
      ),
      detail: '当前邀请码会立即失效，即使它还没有到期；已加入的成员不受影响，新成员需使用带新有效期的邀请码。',
      confirmLabel: '生成新邀请码',
      tone: 'primary',
      icon: <RefreshCw size={20} />,
    };
  }
  if (state.type === 'kick') {
    return {
      title: `移出成员「${state.member.deviceName}」？`,
      message: (
        <>
          确定要把「{state.member.deviceName}」从网络「{state.networkName}」中移出吗？对方将立即断开与本网络的连接。
        </>
      ),
      detail: '移出成员只会吊销该设备的访问权限，邀请码不会因此失效；如需阻止旧邀请码继续加入，请随后更换邀请码。',
      confirmLabel: '移出成员',
      tone: 'danger',
      icon: <UserMinus size={20} />,
    };
  }
  return {
    title: '删除端口映射？',
    message: (
      <>
        将删除「{state.networkName}」中的映射「{state.service.name}」（{state.service.protocol.toUpperCase()} 对外 :
        {state.service.externalPort}）。
      </>
    ),
    detail: `删除后，成员将无法再通过回环地址 ${state.loopbackIp}:${state.service.externalPort} 访问该服务，已有连接会被关闭。`,
    confirmLabel: '删除映射',
    tone: 'danger',
    icon: <Trash2 size={20} />,
  };
}

/** 网络 / 隧道主页：概览、筛选、网络卡片列表与所有网络相关的弹窗。 */
export function NetworksPage() {
  const { boot, refresh, toast, nowMs } = useApp();
  const networks = boot.networks;
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [addServiceNetworkId, setAddServiceNetworkId] = useState<string | null>(null);
  const [pendingToggles, setPendingToggles] = useState<Record<string, { enabled: boolean } | undefined>>({});
  const [confirmState, setConfirmState] = useState<ConfirmState | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);

  const stats = useMemo(() => {
    const running = networks.filter((n) => n.status === 'running').length;
    const hostNetworks = networks.filter((n) => n.role === 'host');
    const hostServices = hostNetworks.reduce((sum, n) => sum + n.services.length, 0);
    const onlineMembers = hostNetworks.reduce((sum, n) => sum + n.members.filter((m) => m.online).length, 0);
    const totalMembers = hostNetworks.reduce((sum, n) => sum + n.members.length, 0);
    return { running, hostServices, onlineMembers, totalMembers };
  }, [networks]);

  const counts = useMemo(
    () => ({
      all: networks.length,
      host: networks.filter((n) => n.role === 'host').length,
      member: networks.filter((n) => n.role === 'member').length,
    }),
    [networks],
  );

  const filtered = useMemo(
    () => (roleFilter === 'all' ? networks : networks.filter((n) => n.role === roleFilter)),
    [networks, roleFilter],
  );

  const addServiceNetwork = addServiceNetworkId
    ? networks.find((n) => n.id === addServiceNetworkId) ?? null
    : null;

  const revealNetwork = (networkId: string) => {
    setRoleFilter('all');
    window.setTimeout(() => {
      document.getElementById(`network-${networkId}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }, 180);
  };

  const handleToggle = async (network: Network) => {
    if (pendingToggles[network.id]) return;
    const next = !network.enabled;
    setPendingToggles((prev) => ({ ...prev, [network.id]: { enabled: next } }));
    try {
      const updated = await bridge.setNetworkEnabled({ networkId: network.id, enabled: next });
      await refresh();
      if (next) {
        if (updated.status === 'running') {
          toast(
            'success',
            network.role === 'host'
              ? `已开启「${network.name}」，房间在线`
              : `已开启「${network.name}」，回环转发已启动`,
          );
        } else {
          toast('info', `已开启「${network.name}」，正在连接中继服务器…`);
        }
      } else {
        toast(
          'success',
          network.role === 'host' ? `已停止「${network.name}」，房间已关闭` : `已停止「${network.name}」，回环转发已关闭`,
        );
      }
    } catch (err) {
      toast('error', errorMessage(err));
      await refresh();
    } finally {
      setPendingToggles((prev) => {
        const copy = { ...prev };
        delete copy[network.id];
        return copy;
      });
    }
  };

  const handleConfirm = async () => {
    if (!confirmState || confirmBusy) return;
    setConfirmBusy(true);
    try {
      if (confirmState.type === 'invite') {
        await bridge.generateInvite({ networkId: confirmState.networkId, ttl: confirmState.ttl });
        await refresh();
        toast(
          'success',
          confirmState.sameTtl
            ? '邀请码已更换，旧邀请码已失效'
            : `邀请码有效期已改为「${ttlLabel(confirmState.ttl)}」，新邀请码已生效`,
        );
      } else if (confirmState.type === 'kick') {
        await bridge.kickMember({ networkId: confirmState.networkId, memberId: confirmState.member.id });
        await refresh();
        toast('success', `已将「${confirmState.member.deviceName}」移出网络，邀请码仍然有效`);
      } else {
        await bridge.removeService({
          networkId: confirmState.networkId,
          serviceId: confirmState.service.id,
        });
        await refresh();
        toast('success', `已删除端口映射「${confirmState.service.name}」`);
      }
      setConfirmState(null);
    } catch (err) {
      toast('error', errorMessage(err));
      setConfirmState(null);
    } finally {
      setConfirmBusy(false);
    }
  };

  const confirmContent = confirmState ? buildConfirmContent(confirmState) : null;
  const filterTabs: Array<{ key: RoleFilter; label: string; icon: ReactNode; count: number }> = [
    { key: 'all', label: '全部', icon: <Waypoints size={14} />, count: counts.all },
    { key: 'host', label: '我创建的', icon: <Crown size={14} />, count: counts.host },
    { key: 'member', label: '我加入的', icon: <Users size={14} />, count: counts.member },
  ];

  return (
    <div className="page page--networks">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">网络与隧道</h1>
          <p className="page-header__subtitle">
            创建房间、映射本机端口，或导入好友的邀请码，和朋友直接联机。
          </p>
        </div>
        <div className="page-header__actions">
          <Button variant="secondary" icon={<Download size={16} />} onClick={() => setImportOpen(true)}>
            导入邀请码
          </Button>
          <Button variant="primary" icon={<Plus size={17} />} onClick={() => setCreateOpen(true)}>
            创建网络
          </Button>
        </div>
      </header>

      {boot.mode === 'mock' ? <DemoBanner /> : null}

      <section className="stat-grid" aria-label="网络概览">
        <div className="stat-card stat-card--pink">
          <div className="stat-card__icon" aria-hidden="true">
            <Activity size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">运行中的网络</div>
            <div className="stat-card__value">
              {stats.running}
              <span className="stat-card__unit">/ {networks.length}</span>
            </div>
            <div className="stat-card__sub">
              {networks.length === 0
                ? '还没有网络'
                : stats.running === networks.length
                  ? '全部在线'
                  : `${networks.length - stats.running} 个未运行`}
            </div>
          </div>
        </div>

        <div className="stat-card stat-card--violet">
          <div className="stat-card__icon" aria-hidden="true">
            <Cable size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">端口映射</div>
            <div className="stat-card__value">{stats.hostServices}</div>
            <div className="stat-card__sub">由我创建的网络声明</div>
          </div>
        </div>

        <div className="stat-card stat-card--blue">
          <div className="stat-card__icon" aria-hidden="true">
            <Users size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">在线成员</div>
            <div className="stat-card__value">
              {stats.onlineMembers}
              <span className="stat-card__unit">/ {stats.totalMembers}</span>
            </div>
            <div className="stat-card__sub">房主网络中的设备</div>
          </div>
        </div>

        <div className="stat-card stat-card--amber">
          <div className="stat-card__icon" aria-hidden="true">
            <NetworkIcon size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">回环映射网段</div>
            <div className="stat-card__value stat-card__value--mono">{boot.limits.loopbackCidr}</div>
            <div className="stat-card__sub">一网络一地址 · 多网络隔离</div>
          </div>
        </div>
      </section>

      <div className="list-toolbar">
        <div className="list-toolbar__title">
          <h2>我的网络</h2>
          <span className="count-chip">{networks.length}</span>
        </div>
        <div className="filter-tabs" role="group" aria-label="按角色筛选网络">
          {filterTabs.map((tab) => {
            const active = roleFilter === tab.key;
            return (
              <button
                key={tab.key}
                type="button"
                aria-pressed={active}
                className={`filter-tab ${active ? 'is-active' : ''}`}
                onClick={() => setRoleFilter(tab.key)}
              >
                <span className="filter-tab__icon" aria-hidden="true">
                  {tab.icon}
                </span>
                <span>{tab.label}</span>
                <span className="filter-tab__count">{tab.count}</span>
              </button>
            );
          })}
        </div>
      </div>

      {filtered.length === 0 ? (
        networks.length === 0 ? (
          <EmptyState
            variant="page"
            icon={<Waypoints size={30} />}
            title="还没有任何网络"
            description="创建一个房主网络并分享邀请码，或者导入好友发来的邀请码加入他们的房间。"
            action={
              <div className="empty-state__actions">
                <Button variant="secondary" icon={<Download size={16} />} onClick={() => setImportOpen(true)}>
                  导入邀请码
                </Button>
                <Button variant="primary" icon={<Plus size={17} />} onClick={() => setCreateOpen(true)}>
                  创建网络
                </Button>
              </div>
            }
          />
        ) : (
          <EmptyState
            variant="page"
            icon={<Inbox size={30} />}
            title={roleFilter === 'host' ? '你还没有创建过网络' : '你还没有加入任何网络'}
            description={
              roleFilter === 'host'
                ? '用已保存的中继服务器创建一个网络，添加端口映射后即可邀请好友加入。'
                : '向好友索取邀请码，导入后会自动配置回环连接地址。'
            }
            action={
              <div className="empty-state__actions">
                <Button variant="secondary" onClick={() => setRoleFilter('all')}>
                  查看全部网络
                </Button>
                {roleFilter === 'host' ? (
                  <Button variant="primary" icon={<Plus size={17} />} onClick={() => setCreateOpen(true)}>
                    创建网络
                  </Button>
                ) : (
                  <Button variant="primary" icon={<Download size={16} />} onClick={() => setImportOpen(true)}>
                    导入邀请码
                  </Button>
                )}
              </div>
            }
          />
        )
      ) : (
        <div className="network-list">
          {filtered.map((network) => (
            <NetworkCard
              key={network.id}
              network={network}
              limits={boot.limits}
              nowMs={nowMs}
              pending={pendingToggles[network.id]}
              onToggle={handleToggle}
              onAddService={(n) => setAddServiceNetworkId(n.id)}
              onRemoveService={(n, service) =>
                setConfirmState({
                  type: 'removeService',
                  networkId: n.id,
                  networkName: n.name,
                  service,
                  loopbackIp: n.loopbackIp,
                })
              }
              onRequestInviteChange={(n, ttl) =>
                setConfirmState({
                  type: 'invite',
                  networkId: n.id,
                  networkName: n.name,
                  ttl,
                  sameTtl: !n.invite || n.invite.ttl === ttl,
                })
              }
              onKick={(n, member) =>
                setConfirmState({
                  type: 'kick',
                  networkId: n.id,
                  networkName: n.name,
                  member,
                })
              }
            />
          ))}
        </div>
      )}

      {createOpen ? (
        <CreateNetworkModal onClose={() => setCreateOpen(false)} onCreated={(n) => revealNetwork(n.id)} />
      ) : null}
      {importOpen ? (
        <ImportInviteModal onClose={() => setImportOpen(false)} onImported={(n) => revealNetwork(n.id)} />
      ) : null}
      {addServiceNetwork ? (
        <AddServiceModal
          network={addServiceNetwork}
          onClose={() => setAddServiceNetworkId(null)}
          onAdded={() => revealNetwork(addServiceNetwork.id)}
        />
      ) : null}
      {confirmState && confirmContent ? (
        <ConfirmDialog
          title={confirmContent.title}
          message={confirmContent.message}
          detail={confirmContent.detail}
          confirmLabel={confirmContent.confirmLabel}
          tone={confirmContent.tone}
          icon={confirmContent.icon}
          busy={confirmBusy}
          onConfirm={handleConfirm}
          onCancel={() => {
            if (!confirmBusy) setConfirmState(null);
          }}
        />
      ) : null}
    </div>
  );
}
