import { useMemo, useState, type ReactNode } from 'react';
import {
  Activity,
  Cable,
  Crown,
  Download,
  Inbox,
  Network as NetworkIcon,
  Plus,
  Users,
  Waypoints,
} from 'lucide-react';
import type { Network } from '../api/types';
import { ROLE_HOST } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { DemoBanner } from '../components/DemoBanner';
import { EmptyState } from '../components/EmptyState';
import { CreateNetworkModal } from '../features/networks/CreateNetworkModal';
import { ImportInviteModal } from '../features/networks/ImportInviteModal';
import { NetworkCard } from '../features/networks/NetworkCard';
import { isOwnTunnel } from '../lib/permissions';

type RoleFilter = 'all' | 'host' | 'joined';

function myTunnelCount(network: Network): number {
  const actor = { role: network.role, memberId: network.myMemberId };
  return network.tunnels.filter((tunnel) => isOwnTunnel(actor, tunnel)).length;
}

/** 网络 / 隧道主页：概览、按“我创建的 / 我加入的”筛选、v0.2 网络卡片（隧道 / 成员 / 邀请码）。 */
export function NetworksPage() {
  const { boot, refresh, toast } = useApp();
  const networks = boot.networks;
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  const stats = useMemo(() => {
    const online = networks.filter((n) => n.status === 'online').length;
    const mine = networks.reduce((sum, n) => sum + myTunnelCount(n), 0);
    const tunnels = networks.reduce((sum, n) => sum + n.tunnels.length, 0);
    let onlineIdentities = 0;
    let totalIdentities = 0;
    for (const n of networks) {
      totalIdentities += 1 + n.members.length;
      onlineIdentities += (n.host.online ? 1 : 0) + n.members.filter((m) => m.online).length;
    }
    return { online, mine, tunnels, onlineIdentities, totalIdentities };
  }, [networks]);

  const counts = useMemo(
    () => ({
      all: networks.length,
      host: networks.filter((n) => n.role === ROLE_HOST).length,
      joined: networks.filter((n) => n.role !== ROLE_HOST).length,
    }),
    [networks],
  );

  const filtered = useMemo(
    () =>
      roleFilter === 'all'
        ? networks
        : roleFilter === 'host'
          ? networks.filter((n) => n.role === ROLE_HOST)
          : networks.filter((n) => n.role !== ROLE_HOST),
    [networks, roleFilter],
  );

  const revealNetwork = (networkId: string) => {
    setRoleFilter('all');
    window.setTimeout(() => {
      document.getElementById(`network-${networkId}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }, 180);
  };

  const handleReload = async () => {
    await refresh();
    toast('info', '已刷新网络状态快照');
  };

  const filterTabs: Array<{ key: RoleFilter; label: string; icon: ReactNode; count: number }> = [
    { key: 'all', label: '全部', icon: <Waypoints size={14} />, count: counts.all },
    { key: 'host', label: '我创建的', icon: <Crown size={14} />, count: counts.host },
    { key: 'joined', label: '我加入的', icon: <Users size={14} />, count: counts.joined },
  ];

  return (
    <div className="page page--networks">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">网络与隧道</h1>
          <p className="page-header__subtitle">
            创建持久化网络、管理成员与邀请码，或导入好友的 GLI2 邀请码以访客身份加入联机。
          </p>
        </div>
        <div className="page-header__actions">
          <Button variant="ghost" icon={<Activity size={16} />} onClick={() => void handleReload()}>
            刷新状态
          </Button>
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
            <div className="stat-card__label">在线网络</div>
            <div className="stat-card__value">
              {stats.online}
              <span className="stat-card__unit">/ {networks.length}</span>
            </div>
            <div className="stat-card__sub">
              {networks.length === 0
                ? '还没有网络'
                : stats.online === networks.length
                  ? '全部已连接'
                  : `${networks.length - stats.online} 个未连接`}
            </div>
          </div>
        </div>

        <div className="stat-card stat-card--violet">
          <div className="stat-card__icon" aria-hidden="true">
            <Cable size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">我创建的隧道</div>
            <div className="stat-card__value">{stats.mine}</div>
            <div className="stat-card__sub">全部网络共 {stats.tunnels} 条 · 玩家每人最多 2 条</div>
          </div>
        </div>

        <div className="stat-card stat-card--blue">
          <div className="stat-card__icon" aria-hidden="true">
            <Users size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">在线身份</div>
            <div className="stat-card__value">
              {stats.onlineIdentities}
              <span className="stat-card__unit">/ {stats.totalIdentities}</span>
            </div>
            <div className="stat-card__sub">房主与成员（含离线成员）</div>
          </div>
        </div>

        <div className="stat-card stat-card--amber">
          <div className="stat-card__icon" aria-hidden="true">
            <NetworkIcon size={20} />
          </div>
          <div className="stat-card__body">
            <div className="stat-card__label">回环映射网段</div>
            <div className="stat-card__value stat-card__value--mono">{boot.limits.loopbackCidr}</div>
            <div className="stat-card__sub">一网络一地址 · 自有隧道不经中继</div>
          </div>
        </div>
      </section>

      <div className="list-toolbar">
        <div className="list-toolbar__title">
          <h2>我的网络</h2>
          <span className="count-chip">{networks.length}</span>
        </div>
        <div className="filter-tabs" role="group" aria-label="按身份筛选网络">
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
            description="创建一个房主网络并分享邀请码，或者导入好友发来的 GLI2 邀请码加入他们的房间（加入后为访客）。"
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
                ? '用已固定指纹的中继服务器创建一个持久化网络，添加隧道后即可邀请好友加入。'
                : '向好友索取 GLI2 邀请码，导入后会自动获得回环连接地址；加入身份一律为访客。'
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
          {filtered.map((network: Network) => (
            <div key={network.id} id={`network-${network.id}`}>
              <NetworkCard network={network} limits={boot.limits} />
            </div>
          ))}
        </div>
      )}

      {createOpen ? (
        <CreateNetworkModal onClose={() => setCreateOpen(false)} onCreated={(network) => revealNetwork(network.id)} />
      ) : null}
      {importOpen ? (
        <ImportInviteModal onClose={() => setImportOpen(false)} onImported={(network) => revealNetwork(network.id)} />
      ) : null}
    </div>
  );
}
