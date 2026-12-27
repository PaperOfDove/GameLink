import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { bridge } from '../api';
import type { DesktopBridge, ExtensionCenter, Network } from '../api/types';
import { createMockBridge } from '../api/mock/bridge';
import { MOCK_STORAGE_KEY, createSeedState, defaultMockExtensions, type MockState } from '../api/mock/seed';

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

function customBridgeWithState(mutate: (state: MockState) => void): { bridge: DesktopBridge; state: MockState; storage: MemoryStorage } {
  const state = JSON.parse(JSON.stringify(createSeedState(Date.now()))) as MockState;
  mutate(state);
  const storage = new MemoryStorage();
  storage.setItem(MOCK_STORAGE_KEY, JSON.stringify(state));
  const custom = createMockBridge({ storage, latencyMs: 0, now: () => Date.now() });
  return { bridge: custom, state, storage };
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

function vlanSection(): HTMLElement {
  return screen.getByTestId('vlan-section');
}

function roomCard(name: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-testid="vlan-room-${name}"]`);
  if (!el) throw new Error(`未找到房间卡片 ${name}`);
  return el;
}

beforeEach(async () => {
  await bridge.resetDemoData();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('v0.2.6 扩展页（v0.2.5 引入）：官方扩展管理与虚拟局域网', () => {
  it('扩展安装/启用/运行中/停用/卸载确认与扩展日志（含确认弹窗不可撤销说明）', async () => {
    const user = await renderExtensions();
    // 打开扩展页自动在线刷新官方清单（Mock）；清单合法后展示可安装卡片
    const installBtn = await screen.findByRole('button', { name: '安装' });
    const card = extCard();
    expect(within(card).getByText('虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByText('通过 Game Link 组起 IPv4 虚拟局域网')).toBeInTheDocument();
    expect(within(card).getByTestId('extension-status')).toHaveTextContent('未安装');
    expect(within(card).getByText('可安装')).toBeInTheDocument();
    expect(within(card).getByText('1.91 MB')).toBeInTheDocument();
    // Mock 扩展中心上报当前客户端版本 0.2.6；官方清单最低兼容版本仍为 0.2.5。
    expect(within(card).getByText('v0.2.6')).toBeInTheDocument();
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

    // 停用：只停用适配器/规则，保留服务
    await user.click(within(extCard()).getByRole('button', { name: '停用' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用'));
    expect(await screen.findByText('虚拟局域网已停用')).toBeInTheDocument();
    expect(within(extCard()).getByTestId('helper-status').textContent).toContain('已安装 v1.0.0');
    expect(within(extCard()).getByTestId('helper-status').textContent).toContain('未连接');
    expect(within(extCard()).getByRole('button', { name: '启用' })).toBeInTheDocument();

    // 卸载：必须二次确认（明确不可逆），取消不改变状态
    await user.click(within(extCard()).getByRole('button', { name: '卸载' }));
    let dlg = screen.getByRole('alertdialog');
    expect(within(dlg).getByRole('heading', { name: '卸载虚拟局域网扩展？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('此操作不可撤销');
    expect(dlg.textContent).toContain('移除系统服务与本机扩展文件');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已停用');

    await user.click(within(extCard()).getByRole('button', { name: '卸载' }));
    dlg = screen.getByRole('alertdialog');
    await user.click(within(dlg).getByRole('button', { name: '卸载扩展' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('未安装'));
    expect(await screen.findByText('扩展已卸载')).toBeInTheDocument();
    expect(screen.queryByTestId('helper-status')).toBeNull();
    expect(within(extCard()).getByRole('button', { name: '安装' })).toBeEnabled();
    await waitFor(() =>
      expect(screen.getAllByTestId('extension-log').some((row) => row.textContent?.includes('虚拟局域网扩展已卸载（演示）'))).toBe(true),
    );

    // 扩展日志可手动清空
    await user.click(screen.getByRole('button', { name: '清空日志' }));
    await waitFor(() => expect(screen.queryAllByTestId('extension-log')).toHaveLength(0));
    expect(screen.getByTestId('extension-logs').textContent).toContain('暂无扩展日志。');
  }, 30000);

  it('虚拟局域网房间：房主创建校验/编辑/删除、自动/静态加入、变更静态 IP、离开房间', async () => {
    const user = await renderExtensions();
    await screen.findByRole('button', { name: '安装' });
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
    expect(within(section).getByTestId('my-vlan-lease').textContent).toContain('已加入房间；安装并启用上方');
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

  it('角色权限：管理员可管理、玩家仅可加入/变更自己的租约、访客只读不可加入；服务器不支持时提示需要升级服务端', async () => {
    const user = await renderExtensions();
    await screen.findByRole('button', { name: '安装' });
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

    // 旧服务端/不支持 VLAN：扩展页显示需要升级服务端，启用按钮禁用；VLAN 区提示升级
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
    await screen.findByRole('button', { name: '安装' });
    expect(within(extCard()).getByTestId('server-upgrade-badge')).toHaveTextContent('需要升级服务端');
    expect(within(extCard()).getByTestId('server-upgrade-notice').textContent).toContain('请将服务端升级到 v0.2.5 或更高版本');
    expect(within(vlanSection()).getByTestId('server-upgrade-notice-vlan').textContent).toContain('需要升级服务端');
    expect(within(vlanSection()).getByTestId('server-upgrade-notice-vlan').textContent).toContain('需升级服务端（演示旧服务端）');
    expect(within(vlanSection()).queryByRole('button', { name: '新建房间' })).toBeNull();
    // 可安装扩展文件，但不能在旧服务端上启用
    await user2.click(within(extCard()).getByRole('button', { name: '安装' }));
    await waitFor(() => expect(within(extCard()).getByTestId('extension-status')).toHaveTextContent('已安装'));
    expect(within(extCard()).getByRole('button', { name: '启用' })).toBeDisabled();
    expect(within(extCard()).getByTestId('server-upgrade-badge')).toBeInTheDocument();
  }, 40000);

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
