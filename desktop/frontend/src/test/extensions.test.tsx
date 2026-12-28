import { act, cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { bridge } from '../api';
import type { DesktopBridge, DesktopEvent, ExtensionCenter, Network } from '../api/types';
import { createMockBridge } from '../api/mock/bridge';
import { MOCK_STORAGE_KEY, createSeedState, defaultMockExtensions, type MockExtensionsState, type MockState } from '../api/mock/seed';

class MemoryStorage implements Storage {
  private map = new Map<string, string>();
  get length(): number {
    return this.map.size;
  }
  clear(): void {
    this.map.clear();
  }
  getItem(key: string): string | null {
    return this.map.has(key) ? this.map.get(key)! : null;
  }
  key(index: number): string | null {
    return Array.from(this.map.keys())[index] ?? null;
  }
  removeItem(key: string): void {
    this.map.delete(key);
  }
  setItem(key: string, value: string): void {
    this.map.set(key, String(value));
  }
}

function installedExtensions(overrides: Partial<MockExtensionsState> = {}): MockExtensionsState {
  return {
    ...defaultMockExtensions(),
    manifestStatus: 'ok',
    manifestCheckedAt: Math.floor(Date.now() / 1000),
    installedVersion: '1.0.0',
    installedAt: Math.floor(Date.now() / 1000) - 3600,
    enabled: false,
    serviceInstalled: false,
    stage: 'idle',
    ...overrides,
  };
}

function customBridgeWithState(mutate: (state: MockState) => void): { bridge: DesktopBridge; state: MockState; storage: MemoryStorage } {
  const state = JSON.parse(JSON.stringify(createSeedState(Date.now()))) as MockState;
  mutate(state);
  const storage = new MemoryStorage();
  storage.setItem(MOCK_STORAGE_KEY, JSON.stringify(state));
  const custom = createMockBridge({ storage, latencyMs: 0, now: () => Date.now() });
  return { bridge: custom, state, storage };
}

/** 包装 Mock 桥接并在测试中手动推送桌面事件（模拟后台安装状态变化后推送的最新 Bootstrap）。 */
function withEventControl(inner: DesktopBridge): { bridge: DesktopBridge; emit: (event: DesktopEvent) => void } {
  let listener: ((event: DesktopEvent) => void) | null = null;
  const wrapped: DesktopBridge = {
    ...inner,
    subscribe(next) {
      listener = next;
      return inner.subscribe(next);
    },
  };
  return {
    bridge: wrapped,
    emit: (event: DesktopEvent) => {
      if (listener) listener(event);
    },
  };
}

async function renderExtensions(bridgeOverride?: DesktopBridge) {
  const user = userEvent.setup();
  render(<App bridge={bridgeOverride} />);
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
  const nav = screen.getByRole('navigation', { name: '主导航' });
  expect(within(nav).getByRole('button', { name: /扩展/ })).toBeInTheDocument();
  await user.click(within(nav).getByRole('button', { name: /扩展/ }));
  await screen.findByRole('heading', { name: '扩展', level: 1 });
  return user;
}

function extCard(): HTMLElement {
  return screen.getByTestId('extension-card');
}

beforeEach(async () => {
  await bridge.resetDemoData();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('v0.2.7 扩展页与虚拟局域网入口：官方扩展管理独立于虚拟局域网页', () => {
  it('扩展安装/启用/运行中/停用/卸载确认与扩展日志（含确认弹窗不可撤销说明）', async () => {
    const user = await renderExtensions();
    const nav = screen.getByRole('navigation', { name: '主导航' });
    // 未安装：侧边栏不显示虚拟局域网入口
    expect(within(nav).queryByRole('button', { name: '虚拟局域网' })).toBeNull();
    // 打开扩展页自动在线刷新官方清单（Mock）；清单合法后展示可安装卡片
    const installBtn = await screen.findByRole('button', { name: '安装' });
    const card = extCard();
    expect(within(card).getByText('虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByText('通过 Game Link 组起 IPv4 虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByTestId('extension-status')).toHaveTextContent('未安装');
    expect(within(card).getByText('可安装')).toBeInTheDocument();
    expect(within(card).getByText('1.91 MB')).toBeInTheDocument();
    // Mock 扩展中心上报当前客户端版本 0.2.7；官方清单最低兼容版本仍为 0.2.5。
    expect(within(card).getByText('v0.2.7')).toBeInTheDocument();
    expect(within(card).getAllByText('v0.2.5')).toHaveLength(2);
    expect(screen.queryByTestId('helper-status')).toBeNull();
    expect(screen.getByTestId('extension-logs').textContent).toContain('已获取并验证官方扩展清单：虚拟局域网 1.0.0（演示）');

    // 安装（仅手动点击；不触发 UAC/服务）
    await user.click(installBtn);
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已安装'));
    expect(await screen.findByText('扩展已安装')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '安装' })).toBeNull();
    expect(within(extCard()).getByRole('button', { name: '启用' })).toBeEnabled();
    expect(within(extCard()).getByRole('button', { name: '卸载' })).toBeInTheDocument();
    expect(within(extCard()).getByTestId('helper-status').textContent).toContain('未安装');
    // 安装成功刷新后侧边栏入口出现
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getAllByTestId('extension-log').some((row) => row.textContent?.includes('已安装虚拟局域网扩展 v1.0.0（演示）'))).toBe(true),
    );

    // 启用：Mock 演示 helper 就绪并运行中
    await user.click(within(extCard()).getByRole('button', { name: '启用' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('运行中'));
    expect(await screen.findByText('虚拟局域网已启用')).toBeInTheDocument();
    const helper = within(extCard()).getByTestId('helper-status');
    expect(helper.textContent).toContain('已安装 v1.0.0');
    expect(helper.textContent).toContain('已连接');
    expect(helper.textContent).toContain('GameLink VLAN');
    expect(within(extCard()).getByText('已启用')).toBeInTheDocument();
    const logs = screen.getAllByTestId('extension-log').map((row) => row.textContent ?? '');
    expect(logs.some((text) => text.includes('helper') && text.includes('已连接虚拟局域网服务 v1.0.0'))).toBe(true);

    // 停用：只停用适配器/规则，保留服务；侧边栏入口仍保留
    await user.click(within(extCard()).getByRole('button', { name: '停用' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用'));
    expect(await screen.findByText('虚拟局域网已停用')).toBeInTheDocument();
    expect(within(extCard()).getByTestId('helper-status').textContent).toContain('已安装 v1.0.0');
    expect(within(extCard()).getByTestId('helper-status').textContent).toContain('未连接');
    expect(within(extCard()).getByRole('button', { name: '启用' })).toBeInTheDocument();
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();

    // 卸载：必须二次确认（明确不可逆），取消不改变状态
    await user.click(within(extCard()).getByRole('button', { name: '卸载' }));
    let dlg = screen.getByRole('alertdialog');
    expect(within(dlg).getByRole('heading', { name: '卸载虚拟局域网扩展？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('此操作不可撤销');
    expect(dlg.textContent).toContain('移除系统服务与本机扩展文件');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用');
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();

    await user.click(within(extCard()).getByRole('button', { name: '卸载' }));
    dlg = screen.getByRole('alertdialog');
    await user.click(within(dlg).getByRole('button', { name: '卸载扩展' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('未安装'));
    expect(await screen.findByText('扩展已卸载')).toBeInTheDocument();
    expect(screen.queryByTestId('helper-status')).toBeNull();
    // 卸载后侧边栏入口消失
    expect(within(nav).queryByRole('button', { name: '虚拟局域网' })).toBeNull();
    expect(within(extCard()).getByRole('button', { name: '安装' })).toBeEnabled();
    await waitFor(() =>
      expect(screen.getAllByTestId('extension-log').some((row) => row.textContent?.includes('虚拟局域网扩展已卸载（演示）'))).toBe(true),
    );

    // 扩展日志可手动清空
    await user.click(screen.getByRole('button', { name: '清空日志' }));
    await waitFor(() => expect(screen.queryAllByTestId('extension-log')).toHaveLength(0));
    expect(screen.getByTestId('extension-logs').textContent).toContain('暂无扩展日志。');
  }, 30000);

  it('未安装时侧边栏无虚拟局域网入口、扩展页无房间/租约区但保留官方卡片；安装后入口按序出现且可进入独立页面', async () => {
    const user = await renderExtensions();
    const nav = screen.getByRole('navigation', { name: '主导航' });
    // 未安装：侧边栏不渲染虚拟局域网入口
    expect(within(nav).queryByRole('button', { name: '虚拟局域网' })).toBeNull();

    // 官方扩展卡片仍保留名称/简介/安装按钮（安装所必需）
    const installBtn = await screen.findByRole('button', { name: '安装' });
    const card = extCard();
    expect(within(card).getByText('虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByText('通过 Game Link 组起 IPv4 虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: '安装' })).toBeEnabled();

    // 扩展页只保留官方扩展管理：副标题不再提“虚拟局域网房间”，无任何 VLAN 房间/租约内容
    expect(document.querySelector('.page--extensions .page-header__subtitle')?.textContent).toBe('官方签名扩展管理：仅在手动点击后下载、安装、更新或启用。');
    expect(document.querySelector('.page--extensions .page-header__subtitle')?.textContent).not.toContain('虚拟局域网房间');
    expect(screen.queryByTestId('virtual-lan-page')).toBeNull();
    expect(screen.queryByTestId('vlan-section')).toBeNull();
    expect(screen.queryByLabelText('选择虚拟局域网网络')).toBeNull();
    expect(screen.queryByRole('button', { name: '新建房间' })).toBeNull();
    expect(screen.queryByTestId('my-vlan-lease')).toBeNull();
    expect(screen.queryByTestId('no-my-vlan-lease')).toBeNull();
    expect(screen.queryByTestId('vlan-error')).toBeNull();
    expect(document.querySelector('[data-testid^="vlan-room-"]')).toBeNull();
    expect(document.querySelector('[data-testid^="vlan-lease-"]')).toBeNull();

    // 安装成功后刷新：侧边栏入口出现，顺序为 网络/隧道 → 虚拟局域网 → 扩展 → 日志（Network 图标、无额外徽标）
    await user.click(installBtn);
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已安装'));
    const vlanNav = within(nav).getByRole('button', { name: '虚拟局域网' });
    expect(vlanNav).toBeInTheDocument();
    expect(vlanNav.querySelector('.nav__badge')).toBeNull();
    expect(vlanNav.querySelector('svg')).toBeInTheDocument();
    expect(Array.from(nav.querySelectorAll('.nav__label')).map((el) => el.textContent)).toEqual([
      '网络 / 隧道',
      '虚拟局域网',
      '扩展',
      '日志',
      '设置',
      '关于',
    ]);

    // 进入独立虚拟局域网页：仅显示 VLAN 页面，不混入扩展管理/日志内容
    await user.click(vlanNav);
    await screen.findByRole('heading', { name: '虚拟局域网', level: 1 });
    expect(screen.getByTestId('virtual-lan-page')).toBeInTheDocument();
    expect(screen.getByTestId('vlan-section')).toBeInTheDocument();
    expect(screen.queryByTestId('extension-card')).toBeNull();
    expect(screen.queryByTestId('extension-logs')).toBeNull();
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toHaveAttribute('aria-current', 'page');

    // 返回扩展页：房间/租约区不会残留在扩展页
    await user.click(within(nav).getByRole('button', { name: '扩展' }));
    await screen.findByRole('heading', { name: '扩展', level: 1 });
    expect(screen.queryByTestId('virtual-lan-page')).toBeNull();
    expect(screen.queryByTestId('vlan-section')).toBeNull();
    expect(screen.getByTestId('extension-card')).toBeInTheDocument();
  }, 30000);

  it('从虚拟局域网页变为未安装时自动回退扩展页、入口消失且无残留 VLAN UI；重新安装入口恢复但保持扩展页', async () => {
    const { bridge: innerBridge } = customBridgeWithState((state) => {
      state.extensions = installedExtensions();
    });
    const { bridge: controllable, emit } = withEventControl(innerBridge);
    const user = userEvent.setup();
    render(<App bridge={controllable} />);
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    const nav = screen.getByRole('navigation', { name: '主导航' });

    await user.click(within(nav).getByRole('button', { name: '虚拟局域网' }));
    await screen.findByRole('heading', { name: '虚拟局域网', level: 1 });
    expect(screen.getByTestId('virtual-lan-page')).toBeInTheDocument();
    expect(screen.getByTestId('vlan-section')).toBeInTheDocument();

    // 扩展在后台卸载/状态刷新后推送不含 installedVersion 的最新快照（仍停留在虚拟局域网页）
    await innerBridge.uninstallExtension();
    const nextBoot = await innerBridge.getBootstrap();
    expect(nextBoot.extensions.installedVersion).toBeUndefined();
    await act(async () => {
      emit({ type: 'state-changed', boot: nextBoot });
    });

    // 自动回退扩展页：无空白、无残留 VLAN UI，侧边栏高亮扩展
    await waitFor(() => expect(screen.getByRole('heading', { name: '扩展', level: 1 })).toBeInTheDocument());
    expect(screen.queryByTestId('virtual-lan-page')).toBeNull();
    expect(screen.queryByTestId('vlan-section')).toBeNull();
    expect(screen.queryByRole('heading', { name: '虚拟局域网', level: 1 })).toBeNull();
    expect(screen.queryByTestId('my-vlan-lease')).toBeNull();
    expect(screen.queryByLabelText('选择虚拟局域网网络')).toBeNull();
    expect(within(nav).queryByRole('button', { name: '虚拟局域网' })).toBeNull();
    expect(within(nav).getByRole('button', { name: '扩展' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByTestId('extension-card')).toBeInTheDocument();
    expect(within(screen.getByTestId('extension-card')).getByRole('button', { name: '安装' })).toBeInTheDocument();

    // 重新安装后入口恢复；页面保持扩展页，不会意外跳回虚拟局域网页
    await user.click(within(screen.getByTestId('extension-card')).getByRole('button', { name: '安装' }));
    await waitFor(() => expect(within(screen.getByTestId('extension-card')).getByTestId('extension-status')).toHaveTextContent('已安装'));
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '扩展', level: 1 })).toBeInTheDocument();
    expect(screen.queryByTestId('virtual-lan-page')).toBeNull();
  }, 30000);

  it('扩展更新：清单版本高于已安装版本时显示可更新；仅停用后可更新，更新后版本与日志同步', async () => {
    // 已安装旧版本 0.9.0、已停用 → 可更新
    const { bridge: updateBridge } = customBridgeWithState((state) => {
      state.extensions = {
        ...defaultMockExtensions(),
        manifestStatus: 'ok',
        manifestCheckedAt: Math.floor(Date.now() / 1000),
        installedVersion: '0.9.0',
        installedAt: Math.floor(Date.now() / 1000) - 3600,
        enabled: false,
        serviceInstalled: true,
        stage: 'done',
      };
    });
    const user = await renderExtensions(updateBridge);
    const nav = screen.getByRole('navigation', { name: '主导航' });
    // 安装过（即使有更新/已停用）入口仍保留
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();
    const card = extCard();
    expect(within(card).getByTestId('extension-status')).toHaveTextContent('已停用');
    expect(within(card).getByTestId('extension-update-badge')).toHaveTextContent('可更新');
    expect(within(card).getByTestId('update-hint').textContent).toContain('已安装 v0.9.0，官方清单提供 v1.0.0');
    expect(within(card).getByRole('button', { name: '更新' })).toBeEnabled();
    expect(within(card).getByRole('button', { name: '启用' })).toBeEnabled();
    expect(within(card).getByTestId('helper-status').textContent).toContain('已安装 v0.9.0');
    await user.click(within(card).getByRole('button', { name: '更新' }));
    expect(await screen.findByText('扩展已更新')).toBeInTheDocument();
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用'));
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();
    expect(within(extCard()).queryByTestId('extension-update-badge')).toBeNull();
    const metaText = within(extCard()).getByTestId('helper-status').textContent ?? '';
    expect(metaText).toContain('已安装 v1.0.0');
    expect(extCard().textContent).toContain('v1.0.0');
    expect(screen.getAllByTestId('extension-log').some((row) => row.textContent?.includes('已更新虚拟局域网扩展 v1.0.0（演示）'))).toBe(true);
    cleanup();

    // 已启用运行中：可更新徽标显示但更新按钮禁用（需先停用）
    const { bridge: busyBridge } = customBridgeWithState((state) => {
      state.extensions = {
        ...defaultMockExtensions(),
        manifestStatus: 'ok',
        manifestCheckedAt: Math.floor(Date.now() / 1000),
        installedVersion: '0.9.0',
        installedAt: Math.floor(Date.now() / 1000) - 3600,
        enabled: true,
        serviceInstalled: true,
        stage: 'done',
      };
    });
    await renderExtensions(busyBridge);
    const activeCard = extCard();
    expect(within(activeCard).getByTestId('extension-status')).toHaveTextContent('运行中');
    expect(within(activeCard).getByTestId('extension-update-badge')).toHaveTextContent('可更新');
    expect(within(activeCard).getByTestId('update-hint').textContent).toContain('请先停用扩展后再更新');
    const updateBtn = within(activeCard).getByRole('button', { name: '更新' });
    expect(updateBtn).toBeDisabled();
    expect(updateBtn).toHaveAttribute('title', '请先停用扩展后再更新');
  }, 30000);

  it('扩展中心类型：原始日志/错误文案按后端返回值展示，不被静态文案精简改写', async () => {
    const { bridge: rawBridge, state } = customBridgeWithState((s) => {
      s.extensions = {
        ...defaultMockExtensions(),
        manifestStatus: 'ok',
        manifestCheckedAt: Math.floor(Date.now() / 1000),
        installedVersion: '1.0.0',
        installedAt: Math.floor(Date.now() / 1000) - 60,
        enabled: false,
        serviceInstalled: false,
        stage: 'idle',
        logs: [
          { id: 'extlog_raw_1', ts: Date.now(), level: 'error', source: 'helper', message: 'FIREWALL_ERROR: Access is denied. [raw-error-文本保持原样]' },
        ],
      };
    });
    expect(state.extensions?.logs[0]?.message).toContain('raw-error');
    await renderExtensions(rawBridge);
    const rows = screen.getAllByTestId('extension-log');
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent('FIREWALL_ERROR: Access is denied. [raw-error-文本保持原样]');
    expect(rows[0]).toHaveAttribute('data-source', 'helper');
    expect(rows[0]).toHaveAttribute('data-level', 'error');
    // 让 /api 类型被使用：扩展中心返回的 logs 原样映射
    const center: ExtensionCenter = await rawBridge.getExtensionCenter();
    expect(center.logs[0]?.message).toBe('FIREWALL_ERROR: Access is denied. [raw-error-文本保持原样]');
    const networks: Network[] = await Promise.all([rawBridge.refreshVLAN({ networkId: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' })]);
    expect(networks[0]?.vlan?.rooms.length).toBeGreaterThan(0);
  }, 20000);
});
