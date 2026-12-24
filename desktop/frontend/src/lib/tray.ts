/**
 * 托盘菜单“开启所有隧道 / 关闭所有隧道”的状态模型（与 Go 侧 TrayController、
 * 协议 §5.9.13 同一语义）：
 *  - 只统计“自己创建、且非访客保留”的隧道（跨全部网络）；
 *  - 任一此类隧道 enabled==true → 菜单显示“关闭所有隧道”：对所有 enabled==true 的非访客保留自有隧道停用
 *    （被锁定的也可停用）；
 *  - 否则 → 显示“开启所有隧道”：只对有资格启用（非访客保留、无锁、非配额禁用、且自己当前不是访客）的
 *    自有隧道启用；被锁/配额禁用/访客保留的跳过，绝不绕过；
 *  - 没有任何自有非保留隧道（无自建能力或只有访客保留隧道）→ 菜单项置灰不可点。
 */
import type { Network, Role, Tunnel } from '../api/types';
import { ROLE_HOST, ROLE_GUEST } from '../api/types';

export interface OwnTunnelEntry {
  networkId: string;
  tunnel: Tunnel;
  actorRole: Role;
  /** 是否可启停（非访客保留且自身角色非访客）。 */
  toggleable: boolean;
  /** 是否已有 enabled=true。 */
  enabled: boolean;
  /** 是否可被“开启所有隧道”启用（仅关闭方向不生效）。 */
  enableEligible: boolean;
  /** 跳过原因（仅用于说明）。 */
  blockedReason: string | null;
}

export interface TrayToggleState {
  canToggle: boolean;
  /** true → 菜单显示“关闭所有隧道”；false → “开启所有隧道”。 */
  willDisable: boolean;
  label: '关闭所有隧道' | '开启所有隧道';
  enabledCount: number;
  eligibleCount: number;
  toggleableCount: number;
  entries: OwnTunnelEntry[];
}

export function isOwnTunnelFor(network: Pick<Network, 'role' | 'myMemberId'>, tunnel: Tunnel): boolean {
  if (network.role === ROLE_HOST) return tunnel.ownerType === 'host';
  return tunnel.ownerType === 'member' && network.myMemberId !== '' && tunnel.ownerId === network.myMemberId;
}

export function collectOwnTunnels(networks: ReadonlyArray<Network>): OwnTunnelEntry[] {
  const entries: OwnTunnelEntry[] = [];
  for (const network of networks) {
    for (const tunnel of network.tunnels) {
      if (!isOwnTunnelFor(network, tunnel)) continue;
      const guestRetained = tunnel.guestRetained || network.role === ROLE_GUEST;
      const toggleable = !guestRetained;
      let blockedReason: string | null = null;
      if (guestRetained) blockedReason = '访客保留（仅可删除）';
      else if (tunnel.lock) blockedReason = tunnel.lock.level === 'host' ? '已被房主锁定' : '已被管理员锁定';
      else if (tunnel.quotaDisabled) blockedReason = '超出玩家配额（2 条）被禁用';
      entries.push({
        networkId: network.id,
        tunnel,
        actorRole: network.role,
        toggleable,
        enabled: toggleable && tunnel.enabled,
        enableEligible: toggleable && !tunnel.lock && !tunnel.quotaDisabled && network.role !== ROLE_GUEST,
        blockedReason,
      });
    }
  }
  return entries;
}

export function trayToggleState(networks: ReadonlyArray<Network>): TrayToggleState {
  const entries = collectOwnTunnels(networks);
  const toggleable = entries.filter((e) => e.toggleable);
  const enabledCount = toggleable.filter((e) => e.enabled).length;
  const eligibleCount = toggleable.filter((e) => e.enableEligible).length;
  const canToggle = toggleable.length > 0;
  const willDisable = enabledCount > 0;
  return {
    canToggle,
    willDisable,
    label: willDisable ? '关闭所有隧道' : '开启所有隧道',
    enabledCount,
    eligibleCount,
    toggleableCount: toggleable.length,
    entries,
  };
}

/** 托盘菜单项的可见文案与禁用态（界面“托盘菜单预览”与实际托盘菜单共用同一结果）。 */
export function trayMenuModel(networks: ReadonlyArray<Network>): {
  showWindowLabel: string;
  toggleLabel: string;
  toggleEnabled: boolean;
  toggleId: 'tunnel-enable-all' | 'tunnel-disable-all' | 'none';
  exitLabel: string;
} {
  const state = trayToggleState(networks);
  let toggleId: 'tunnel-enable-all' | 'tunnel-disable-all' | 'none' = 'none';
  if (state.canToggle) toggleId = state.willDisable ? 'tunnel-disable-all' : 'tunnel-enable-all';
  return {
    showWindowLabel: '显示主窗口',
    toggleLabel: state.label,
    toggleEnabled: state.canToggle,
    toggleId,
    exitLabel: '退出 Game Link',
  };
}
