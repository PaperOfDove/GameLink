import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import type { DesktopBridge } from '../api/types';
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

function installedBridge(mutate?: (state: MockState) => void, overrides: Partial<MockExtensionsState> = {}): { bridge: DesktopBridge; state: MockState; storage: MemoryStorage } {
  return customBridgeWithState((state) => {
    state.extensions = installedExtensions(overrides);
    mutate?.(state);
  });
}

async function renderVlan(bridgeOverride: DesktopBridge) {
  const user = userEvent.setup();
  render(<App bridge={bridgeOverride} />);
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
  const nav = screen.getByRole('navigation', { name: '主导航' });
  await user.click(within(nav).getByRole('button', { name: '虚拟局域网' }));
  await screen.findByRole('heading', { name: '虚拟局域网', level: 1 });
  return user;
}

async function renderExtensions(bridgeOverride: DesktopBridge) {
  const user = userEvent.setup();
  render(<App bridge={bridgeOverride} />);
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
  const nav = screen.getByRole('navigation', { name: '主导航' });
  await user.click(within(nav).getByRole('button', { name: /扩展/ }));
  await screen.findByRole('heading', { name: '扩展', level: 1 });
  return user;
}

function extCard(): HTMLElement {
  return screen.getByTestId('extension-card');
}

function vlanSection(): HTMLElement {
  return screen.getByTestId('vlan-section');
}

function roomCard(name: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-testid="vlan-room-${name}"]`);
  if (!el) throw new Error(`未找到房间卡片 ${name}`);
  return el;
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('v0.2.7 独立虚拟局域网页：房间/租约管理、角色权限、未启用与旧服务端提示', () => {
  it('虚拟局域网页：房主创建校验/编辑/删除、自动/静态加入、变更静态 IP、离开房间', async () => {
    const { bridge: hostBridge } = installedBridge();
    const user = await renderVlan(hostBridge);
    expect(screen.getByTestId('virtual-lan-page')).toBeInTheDocument();
    // 已安装但未启用：顶部提示存在，但房间/租约仍可正常查看与管理
    expect(screen.getByTestId('vlan-not-enabled-notice').textContent).toContain('扩展已安装但尚未启用，请在「扩展」页启用后收发房间流量');
    const section = vlanSection();
    // 默认选中房主网络「周末开黑」：可管理房间、种子含两个房间与成员租约
    expect(within(section).getByLabelText('选择虚拟局域网网络')).toHaveValue('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
    await waitFor(() => expect(within(section).getByTestId('vlan-room-周末主房间')).toBeInTheDocument());
    expect(within(section).getByTestId('vlan-room-备用房间')).toBeInTheDocument();
    expect(within(section).getByTestId('no-my-vlan-lease').textContent).toContain('你尚未加入任何房间');
    const mainRoom = roomCard('周末主房间');
    expect(mainRoom.textContent).toContain('10.42.0.0/24');
    expect(mainRoom.textContent).toContain('10.42.0.10');
    expect(mainRoom.textContent).toContain('阿哲（管理员）');
    expect(mainRoom.textContent).toContain('小雨（玩家）');
    expect(within(mainRoom).getByTestId('vlan-lease-10.42.0.10').textContent).toContain('自动分配');
    expect(within(section).getByRole('button', { name: '新建房间' })).toBeInTheDocument();
    expect(within(mainRoom).getByRole('button', { name: '编辑房间：周末主房间' })).toBeInTheDocument();
    expect(within(mainRoom).getByRole('button', { name: '删除房间：周末主房间' })).toBeInTheDocument();

    // 新建房间：本地校验错误（子网主机位非零 / 池倒置 / 静态范围与自动池重叠）
    await user.click(within(section).getByRole('button', { name: '新建房间' }));
    let dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '新建房间' })).toBeInTheDocument();
    const nameInput = within(dlg).getByLabelText('房间名称');
    const subnetInput = within(dlg).getByLabelText('子网（CIDR）');
    const poolStartInput = within(dlg).getByLabelText('自动分配池起始');
    const poolEndInput = within(dlg).getByLabelText('自动分配池结束');
    await user.type(nameInput, '测试房间');
    await user.type(subnetInput, '10.50.0.1/24');
    await user.type(poolStartInput, '10.50.0.10');
    await user.type(poolEndInput, '10.50.0.20');
    await user.click(within(dlg).getByRole('button', { name: '创建房间' }));
    expect(within(dlg).getByTestId('vlan-room-error')).toHaveTextContent('VLAN 房间子网非法');
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    await user.clear(subnetInput);
    await user.type(subnetInput, '10.50.0.0/24');
    await user.clear(poolEndInput);
    await user.type(poolEndInput, '10.50.0.5');
    await user.click(within(dlg).getByRole('button', { name: '创建房间' }));
    expect(within(dlg).getByTestId('vlan-room-error')).toHaveTextContent('VLAN 地址池或静态范围非法');

    await user.clear(poolEndInput);
    await user.type(poolEndInput, '10.50.0.20');
    await user.type(within(dlg).getByLabelText(/静态范围起始/), '10.50.0.15');
    await user.type(within(dlg).getByLabelText(/静态范围结束/), '10.50.0.25');
    await user.click(within(dlg).getByRole('button', { name: '创建房间' }));
    expect(within(dlg).getByTestId('vlan-room-error')).toHaveTextContent('VLAN 地址池或静态范围非法');

    await user.clear(within(dlg).getByLabelText(/静态范围起始/));
    await user.clear(within(dlg).getByLabelText(/静态范围结束/));
    await user.click(within(dlg).getByRole('button', { name: '创建房间' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(await screen.findByText('已创建房间「测试房间」')).toBeInTheDocument();
    expect(roomCard('测试房间').textContent).toContain('10.50.0.0/24');
    expect(roomCard('测试房间').textContent).toContain('10.50.0.20');

    // 编辑房间名称
    await user.click(within(roomCard('测试房间')).getByRole('button', { name: '编辑房间：测试房间' }));
    dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '编辑房间「测试房间」' })).toBeInTheDocument();
    const editName = within(dlg).getByLabelText('房间名称');
    await user.clear(editName);
    await user.type(editName, '周末竞速房');
    await user.click(within(dlg).getByRole('button', { name: '保存修改' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(await screen.findByText('已保存房间「周末竞速房」的配置')).toBeInTheDocument();
    expect(roomCard('周末竞速房')).toBeInTheDocument();

    // 自动加入房间 → 获得自动池最小空闲 IP .10
    let room = roomCard('周末竞速房');
    expect(within(room).getByLabelText('分配方式：周末竞速房')).toHaveValue('auto');
    await user.click(within(room).getByRole('button', { name: '加入房间' }));
    expect(await screen.findByText('已加入房间「周末竞速房」')).toBeInTheDocument();
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.50.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('周末竞速房');
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('自动分配');
    // 已安装未启用时沿用等待启用提示（提示在「扩展」页启用，不再写“上方”）
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('已加入房间；在「扩展」页启用「虚拟局域网」扩展后，本机才能收发房间流量。');
    room = roomCard('周末竞速房');
    expect(within(room).getByTestId('vlan-lease-10.50.0.10').textContent).toContain('本机');
    expect(within(room).getByRole('button', { name: '变更租约' })).toBeInTheDocument();
    expect(within(room).getByRole('button', { name: '离开房间' })).toBeInTheDocument();
    // 全局单房间：其他房间不显示加入按钮并给出提示
    const spare = roomCard('备用房间');
    expect(within(spare).queryByRole('button', { name: '加入房间' })).toBeNull();
    expect(spare.textContent).toContain('已在其他房间持有租约');

    // 静态 IP 不在允许范围（自动池内）→ 服务端规则错误原样显示，租约不变
    await user.selectOptions(within(room).getByLabelText('分配方式：周末竞速房'), 'static');
    const staticInput = within(room).getByLabelText('静态 IP：周末竞速房');
    await user.type(staticInput, '10.50.0.15');
    await user.click(within(room).getByRole('button', { name: '变更租约' }));
    await waitFor(() =>
      expect(within(section).getByTestId('vlan-error')).toHaveTextContent('请求的静态 IPv4 地址不在该房间允许的静态范围内'),
    );
    expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.50.0.10');

    // 手动静态 IP 变更成功（自动池之外、子网内可用主机地址）
    await user.clear(staticInput);
    await user.type(staticInput, '10.50.0.200');
    await user.click(within(room).getByRole('button', { name: '变更租约' }));
    expect(await screen.findByText('租约已更新')).toBeInTheDocument();
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.50.0.200'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('静态 IP');
    expect(within(section).queryByTestId('vlan-error')).toBeNull();
    expect(within(roomCard('周末竞速房')).getByTestId('vlan-lease-10.50.0.200').textContent).toContain('静态 IP');

    // 离开房间 → 租约释放
    await user.click(within(roomCard('周末竞速房')).getByRole('button', { name: '离开房间' }));
    expect(await screen.findByText('已离开房间「周末竞速房」')).toBeInTheDocument();
    await waitFor(() => expect(within(section).getByTestId('no-my-vlan-lease')).toBeInTheDocument());
    expect(within(section).queryByTestId('my-vlan-lease')).toBeNull();

    // 以静态 IP 加入「备用房间」（未设置静态范围时允许自动池之外的可用主机地址）
    const spareNow = roomCard('备用房间');
    await user.selectOptions(within(spareNow).getByLabelText('分配方式：备用房间'), 'static');
    await user.type(within(spareNow).getByLabelText('静态 IP：备用房间'), '10.43.0.100');
    await user.click(within(spareNow).getByRole('button', { name: '加入房间' }));
    expect(await screen.findByText('已加入房间「备用房间」')).toBeInTheDocument();
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.43.0.100'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('静态 IP');
    await user.click(within(roomCard('备用房间')).getByRole('button', { name: '离开房间' }));
    expect(await screen.findByText('已离开房间「备用房间」')).toBeInTheDocument();

    // 删除房间：需二次确认（不可撤销）；取消不删除，确认后移除
    await user.click(within(roomCard('周末竞速房')).getByRole('button', { name: '删除房间：周末竞速房' }));
    dlg = screen.getByRole('alertdialog');
    expect(within(dlg).getByRole('heading', { name: '删除房间「周末竞速房」？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('此操作不可撤销');
    expect(dlg.textContent).toContain('全部成员租约');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
    expect(roomCard('周末竞速房')).toBeInTheDocument();
    await user.click(within(roomCard('周末竞速房')).getByRole('button', { name: '删除房间：周末竞速房' }));
    dlg = screen.getByRole('alertdialog');
    await user.click(within(dlg).getByRole('button', { name: '删除房间' }));
    expect(await screen.findByText('已删除房间「周末竞速房」')).toBeInTheDocument();
    await waitFor(() => expect(document.querySelector('[data-testid="vlan-room-周末竞速房"]')).toBeNull());
    expect(roomCard('周末主房间')).toBeInTheDocument();
  }, 40000);

  it('角色权限：管理员可管理、玩家仅可加入/变更自己的租约、访客只读不可加入；旧服务端在扩展页提示并可安装但不可启用，虚拟局域网页提示需要升级服务端', async () => {
    const { bridge: rolesBridge } = installedBridge();
    const user = await renderVlan(rolesBridge);
    const section = vlanSection();
    const select = within(section).getByLabelText('选择虚拟局域网网络');
    await waitFor(() => expect(within(section).getByTestId('vlan-room-周末主房间')).toBeInTheDocument());

    // 管理员视角：可管理房间，同时自身已有租约（运行/待启用提示）
    await user.selectOptions(select, 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb');
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.44.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('独立游戏房间');
    expect(within(section).getByRole('button', { name: '新建房间' })).toBeInTheDocument();
    expect(within(roomCard('独立游戏房间')).getByRole('button', { name: '编辑房间：独立游戏房间' })).toBeInTheDocument();
    expect(within(roomCard('独立游戏房间')).getByRole('button', { name: '删除房间：独立游戏房间' })).toBeInTheDocument();

    // 玩家视角：无房间管理入口，但可变更自己的租约/离开房间
    await user.selectOptions(select, 'cccccccccccccccccccccccccccccccc');
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.45.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('泰拉瑞亚局域网');
    expect(within(section).queryByRole('button', { name: '新建房间' })).toBeNull();
    const playerRoom = roomCard('泰拉瑞亚局域网');
    expect(within(playerRoom).queryByRole('button', { name: /编辑房间|删除房间/ })).toBeNull();
    expect(within(playerRoom).getByLabelText('分配方式：泰拉瑞亚局域网')).toBeInTheDocument();
    expect(within(playerRoom).getByRole('button', { name: '变更租约' })).toBeInTheDocument();
    expect(within(playerRoom).getByRole('button', { name: '离开房间' })).toBeInTheDocument();

    // 访客视角：只读提示，无加入/租约编辑/房间管理入口
    await user.selectOptions(select, 'dddddddddddddddddddddddddddddddd');
    await waitFor(() => expect(within(section).getByTestId('vlan-guest-note')).toBeInTheDocument());
    expect(within(section).getByTestId('vlan-guest-note').textContent).toContain('访客不能加入房间或更改租约');
    expect(within(section).queryByRole('button', { name: '新建房间' })).toBeNull();
    const guestRoom = roomCard('星露谷房间');
    expect(within(guestRoom).queryByRole('button', { name: /编辑房间|删除房间|加入房间|变更租约|离开房间/ })).toBeNull();
    expect(within(guestRoom).queryByLabelText('分配方式：星露谷房间')).toBeNull();
    expect(within(section).queryByTestId('my-vlan-lease')).toBeNull();
    expect(within(section).getByTestId('no-my-vlan-lease').textContent).toContain('你尚未加入任何房间');
    expect(guestRoom.textContent).toContain('小周（房主）');
    cleanup();

    // 旧服务端/不支持 VLAN：未安装起步，扩展页显示需要升级服务端，可安装扩展文件但不能启用
    const { bridge: oldServerBridge } = customBridgeWithState((state) => {
      for (const n of state.networks) {
        if (n.vlan) {
          n.vlan.supported = false;
          n.vlan.capability = null;
          n.vlan.capabilities = [];
          n.vlan.synced = false;
          n.vlan.stateKnown = true;
          n.vlan.active = false;
          n.vlan.myLease = null;
          n.vlan.myRoom = null;
          n.vlan.canManageRooms = false;
          n.vlan.canJoin = false;
          n.vlan.unsupportedReason = '需升级服务端（演示旧服务端）';
        }
      }
    });
    const user2 = await renderExtensions(oldServerBridge);
    const nav2 = screen.getByRole('navigation', { name: '主导航' });
    await screen.findByRole('button', { name: '安装' });
    expect(within(nav2).queryByRole('button', { name: '虚拟局域网' })).toBeNull();
    expect(within(extCard()).getByTestId('server-upgrade-badge')).toHaveTextContent('需要升级服务端');
    expect(within(extCard()).getByTestId('server-upgrade-notice').textContent).toContain('请将服务端升级到 v0.2.5 或更高版本');
    await user2.click(within(extCard()).getByRole('button', { name: '安装' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已安装'));
    expect(within(extCard()).getByRole('button', { name: '启用' })).toBeDisabled();
    expect(within(extCard()).getByTestId('server-upgrade-badge')).toBeInTheDocument();

    // 安装后可进入独立虚拟局域网页：升级提示原样显示，不提供新建房间入口，也不影响扩展页提示
    await user2.click(within(nav2).getByRole('button', { name: '虚拟局域网' }));
    await screen.findByRole('heading', { name: '虚拟局域网', level: 1 });
    expect(within(vlanSection()).getByTestId('server-upgrade-notice-vlan').textContent).toContain('需要升级服务端');
    expect(within(vlanSection()).getByTestId('server-upgrade-notice-vlan').textContent).toContain('需升级服务端（演示旧服务端）');
    expect(within(vlanSection()).queryByRole('button', { name: '新建房间' })).toBeNull();
    expect(screen.getByTestId('vlan-not-enabled-notice')).toBeInTheDocument();
  }, 40000);

  it('已启用时沿用运行中/helper 异常提示；停用后入口仍保留，未启用提示不阻断房间/租约管理并可跳转扩展页', async () => {
    // 已启用运行中（管理员网络已有本机租约 → helper 就绪）
    const { bridge: runningBridge } = installedBridge(undefined, { enabled: true, serviceInstalled: true });
    const user = await renderVlan(runningBridge);
    expect(screen.queryByTestId('vlan-not-enabled-notice')).toBeNull();
    let section = vlanSection();
    await waitFor(() => expect(within(section).getByTestId('vlan-room-周末主房间')).toBeInTheDocument());
    await user.selectOptions(within(section).getByLabelText('选择虚拟局域网网络'), 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb');
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.44.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('扩展运行中：本机虚拟网卡已就绪，可收发房间流量。');
    cleanup();

    // helper 异常：已启用但虚拟网卡未运行，沿用带 lastError 的提示
    const { bridge: helperErrorBridge } = installedBridge(undefined, { enabled: true, serviceInstalled: true, helperError: 'helper 启动失败：拒绝访问' });
    const user2 = await renderVlan(helperErrorBridge);
    expect(screen.queryByTestId('vlan-not-enabled-notice')).toBeNull();
    section = vlanSection();
    await user2.selectOptions(within(section).getByLabelText('选择虚拟局域网网络'), 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb');
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.44.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('扩展已启用，但虚拟网卡尚未运行：helper 启动失败：拒绝访问');
    cleanup();

    // 已启用 → 在扩展页停用 → 入口仍保留；回到虚拟局域网页顶部提示未启用，房间/租约管理不受阻，可跳转扩展页
    const { bridge: disableBridge } = installedBridge(undefined, { enabled: true, serviceInstalled: true });
    const user3 = await renderVlan(disableBridge);
    const nav = screen.getByRole('navigation', { name: '主导航' });
    await user3.click(within(nav).getByRole('button', { name: '扩展' }));
    await screen.findByRole('heading', { name: '扩展', level: 1 });
    await user3.click(within(extCard()).getByRole('button', { name: '停用' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用'));
    expect(within(nav).getByRole('button', { name: '虚拟局域网' })).toBeInTheDocument();
    await user3.click(within(nav).getByRole('button', { name: '虚拟局域网' }));
    await screen.findByRole('heading', { name: '虚拟局域网', level: 1 });
    expect(screen.queryByTestId('extension-card')).toBeNull();
    const notice = screen.getByTestId('vlan-not-enabled-notice');
    expect(notice.textContent).toContain('扩展已安装但尚未启用，请在「扩展」页启用后收发房间流量');
    section = vlanSection();
    await waitFor(() => expect(within(section).getByTestId('vlan-room-周末主房间')).toBeInTheDocument());
    expect(within(section).getByTestId('vlan-room-备用房间')).toBeInTheDocument();
    expect(within(section).getByRole('button', { name: '新建房间' })).toBeInTheDocument();
    // 查看本机租约与等待启用提示（查看不受未启用影响）
    await user3.selectOptions(within(section).getByLabelText('选择虚拟局域网网络'), 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb');
    await waitFor(() => expect(within(section).getByTestId('my-vlan-lease')).toHaveTextContent('10.44.0.10'));
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('在「扩展」页启用「虚拟局域网」扩展后，本机才能收发房间流量。');
    // 管理入口仍可用：打开新建房间弹窗后取消
    await user3.click(within(section).getByRole('button', { name: '新建房间' }));
    const dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '新建房间' })).toBeInTheDocument();
    await user3.click(within(dlg).getByRole('button', { name: '取消' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    // 「前往扩展页」按钮跳转扩展页
    await user3.click(within(notice).getByRole('button', { name: '前往扩展页' }));
    await screen.findByRole('heading', { name: '扩展', level: 1 });
    expect(screen.queryByTestId('virtual-lan-page')).toBeNull();
    expect(screen.getByTestId('extension-card')).toBeInTheDocument();
    expect(within(nav).getByRole('button', { name: '扩展' })).toHaveAttribute('aria-current', 'page');
  }, 40000);
});
