import { Info, Network, Puzzle, ScrollText, Settings2, Waypoints } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { PageKey } from '../api/types';
import { useApp } from '../app/context';
import { BrandMark, Sakura } from './Logo';

interface NavItem {
  key: PageKey;
  label: string;
  icon: LucideIcon;
}

const GROUPS: Array<{ caption: string; items: NavItem[] }> = [
  {
    caption: '联机工作台',
    items: [
      { key: 'networks', label: '网络 / 隧道', icon: Waypoints },
      { key: 'extensions', label: '扩展', icon: Puzzle },
      { key: 'logs', label: '日志', icon: ScrollText },
    ],
  },
  {
    caption: '客户端',
    items: [
      { key: 'settings', label: '设置', icon: Settings2 },
      { key: 'about', label: '关于', icon: Info },
    ],
  },
];

const VLAN_NAV_ITEM: NavItem = { key: 'virtual-lan', label: '虚拟局域网', icon: Network };

/** 虚拟局域网入口仅在扩展已安装时插入到「网络 / 隧道」与「扩展」之间；停用/更新中仍保留。 */
function navGroups(extensionInstalled: boolean): Array<{ caption: string; items: NavItem[] }> {
  if (!extensionInstalled) return GROUPS;
  return GROUPS.map((group) => {
    if (!group.items.some((item) => item.key === 'extensions')) return group;
    const items: NavItem[] = [];
    for (const item of group.items) {
      if (item.key === 'extensions') items.push(VLAN_NAV_ITEM);
      items.push(item);
    }
    return { ...group, items };
  });
}

export interface SidebarProps {
  page: PageKey;
  onNavigate: (page: PageKey) => void;
}

/** 左侧固定侧边栏：品牌、导航（网络/隧道、虚拟局域网（已安装扩展时）、扩展、日志、设置、关于）与底部运行状态。 */
export function Sidebar({ page, onNavigate }: SidebarProps) {
  const { boot } = useApp();
  const groups = navGroups(Boolean(boot.extensions?.installedVersion));
  const running = boot.networks.filter((n) => n.status === 'online').length;
  const activeIssues = boot.logs.filter((l) => l.level === 'error' || l.level === 'warn').length;

  const badgeFor = (key: PageKey): { text: string; tone: 'pink' | 'muted' | 'warn' } | null => {
    if (key === 'networks') return { text: `${running}/${boot.networks.length}`, tone: 'pink' };
    if (key === 'extensions' && boot.extensions?.updateAvailable) return { text: '更新', tone: 'pink' };
    if (key === 'logs' && activeIssues > 0) return { text: String(activeIssues), tone: 'warn' };
    return null;
  };

  const isMock = boot.mode === 'mock';
  const pinnedServers = boot.servers.filter((s) => s.fingerprintPinned).length;

  return (
    <aside className="sidebar" aria-label="侧边栏导航">
      <div className="sidebar__glow" aria-hidden="true" />
      <Sakura size={190} className="sidebar__sakura sidebar__sakura--one" />
      <Sakura size={120} className="sidebar__sakura sidebar__sakura--two" />

      <button
        type="button"
        className="brand"
        onClick={() => onNavigate('networks')}
        aria-label="Game Link 鸽链 · 返回网络列表"
      >
        <BrandMark size={42} className="brand__mark" />
        <span className="brand__text">
          <span className="brand__name">Game Link</span>
          <span className="brand__sub">鸽链 · 游戏联机中继</span>
        </span>
      </button>

      <nav className="nav" aria-label="主导航">
        {groups.map((group) => (
          <div className="nav__group" key={group.caption}>
            <div className="nav__caption">{group.caption}</div>
            <ul className="nav__list">
              {group.items.map((item) => {
                const Icon = item.icon;
                const active = page === item.key;
                const badge = badgeFor(item.key);
                return (
                  <li key={item.key}>
                    <button
                      type="button"
                      className={`nav__item ${active ? 'is-active' : ''}`}
                      aria-current={active ? 'page' : undefined}
                      onClick={() => onNavigate(item.key)}
                    >
                      <span className="nav__icon" aria-hidden="true">
                        <Icon size={18} strokeWidth={2} />
                      </span>
                      <span className="nav__label">{item.label}</span>
                      {badge ? (
                        <span className={`nav__badge nav__badge--${badge.tone}`}>{badge.text}</span>
                      ) : null}
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className="sidebar__spacer" />

      <div className="sidebar__foot">
        <div className={`mode-card ${isMock ? 'mode-card--mock' : 'mode-card--live'}`}>
          <div className="mode-card__top">
            <span className={`mode-card__dot ${isMock ? 'is-pulse' : ''}`} aria-hidden="true" />
            <span className="mode-card__title">{isMock ? '演示模式' : '客户端已就绪'}</span>
            <span className="mode-card__version">v{boot.about.version}</span>
          </div>
          <p className="mode-card__desc">
            {isMock
              ? '当前为本地演示，不会发起真实连接。'
              : pinnedServers > 0
                ? `已固定 ${pinnedServers} 台中继服务器指纹。`
                : '添加中继服务器后即可创建网络。'}
          </p>
          <div className="mode-card__stats">
            <span>
              <b>{running}</b> 在线网络
            </span>
            <span className="mode-card__sep" aria-hidden="true" />
            <span>
              <b>{boot.servers.length}</b> 台中继
            </span>
          </div>
        </div>
        <p className="sidebar__copy">Game Link · 鸽链</p>
      </div>
    </aside>
  );
}
