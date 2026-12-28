import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { bridge } from '../api';

const HOST_NET = '周末开黑';
const ADMIN_NET = '独立游戏测试间';
const PLAYER_NET = '阿哲的泰拉瑞亚小屋';
const GUEST_NET = '小周的星露谷牧场';
const DEVICE = 'DESKTOP-7K3Q9M2';

function card(name: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-testid="network-card-${name}"]`);
  if (!el) throw new Error(`未找到网络卡片 ${name}`);
  return el;
}

function tunnelRow(cardEl: HTMLElement, name: string): HTMLElement {
  return within(cardEl).getByTestId(`tunnel-row-${name}`);
}

async function renderApp() {
  const user = userEvent.setup();
  render(<App />);
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
  return user;
}

async function openTab(user: ReturnType<typeof userEvent.setup>, cardEl: HTMLElement, label: RegExp) {
  await user.click(within(cardEl).getByRole('tab', { name: label }));
}

async function goSettings(user: ReturnType<typeof userEvent.setup>) {
  const nav = screen.getByRole('navigation', { name: '主导航' });
  await user.click(within(nav).getByRole('button', { name: '设置' }));
  await screen.findByRole('heading', { name: '设置', level: 1 });
}

async function goNetworks(user: ReturnType<typeof userEvent.setup>) {
  const nav = screen.getByRole('navigation', { name: '主导航' });
  await user.click(within(nav).getByRole('button', { name: /网络 \/ 隧道/ }));
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
}

function alertDialog(): HTMLElement {
  return screen.getByRole('alertdialog');
}

async function confirmDialog(label: string | RegExp) {
  const dlg = alertDialog();
  const button = within(dlg).getByRole('button', { name: label });
  await userEvent.setup().click(button);
  await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
}

beforeEach(async () => {
  await bridge.resetDemoData();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('Game Link v0.2 桌面界面：概览与昵称/设备名展示', () => {
  it('首屏渲染侧边栏、概览与四个角色视角网络卡片，保持暗色中文界面结构', async () => {
    await renderApp();
    const nav = screen.getByRole('navigation', { name: '主导航' });
    expect(within(nav).getByRole('button', { name: /网络 \/ 隧道/ })).toHaveAttribute('aria-current', 'page');
    expect(within(nav).getByRole('button', { name: /日志/ })).toBeInTheDocument();
    expect(within(nav).getByRole('button', { name: '设置' })).toBeInTheDocument();
    expect(within(nav).getByRole('button', { name: '关于' })).toBeInTheDocument();
    expect(screen.getByText('演示模式', { selector: '.mode-card__title' })).toBeInTheDocument();

    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual([
      HOST_NET,
      ADMIN_NET,
      PLAYER_NET,
      GUEST_NET,
    ]);
    for (const [name, role] of [
      [HOST_NET, '1'],
      [ADMIN_NET, '2'],
      [PLAYER_NET, '3'],
      [GUEST_NET, '4'],
    ] as const) {
      expect(card(name)).toHaveAttribute('data-role', role);
    }
    const host = card(HOST_NET);
    expect(within(host).getByText('我的角色：房主')).toBeInTheDocument();
    expect(within(host).getByText('relay.example.com:443')).toBeInTheDocument();
    expect(within(host).getByText('127.77.10.1')).toBeInTheDocument();
    // “我在本网络”资料：主显示全局昵称，下方小字显示只读设备名
    const me = within(host).getByTestId(`network-me-${HOST_NET}`);
    expect(within(me).getByText('小明')).toBeInTheDocument();
    expect(within(me).getByText(DEVICE)).toBeInTheDocument();
    expect(within(host).getByRole('switch', { name: `开启或断开网络「${HOST_NET}」` })).toHaveAttribute('aria-checked', 'true');
    expect(within(card(ADMIN_NET)).getByText('我的角色：管理员')).toBeInTheDocument();
    expect(within(card(PLAYER_NET)).getByText('我的角色：玩家')).toBeInTheDocument();
    expect(within(card(GUEST_NET)).getByText('我的角色：访客')).toBeInTheDocument();
    // 房主卡片有“删除网络”，其余角色没有
    expect(within(host).getByRole('button', { name: `删除网络：${HOST_NET}` })).toBeInTheDocument();
    expect(within(card(ADMIN_NET)).queryByRole('button', { name: /删除网络/ })).toBeNull();
  });

  it('关于页与侧边栏展示当前版本 v0.2.7', async () => {
    const user = await renderApp();
    expect(document.querySelector('.mode-card__version')?.textContent).toBe('v0.2.7');
    const nav = screen.getByRole('navigation', { name: '主导航' });
    await user.click(within(nav).getByRole('button', { name: '关于' }));
    await screen.findByRole('heading', { name: '关于', level: 1 });
    expect(document.querySelector('.about-hero .version-badge')?.textContent).toBe('v0.2.7');
    expect(screen.getAllByText('v0.2.7').length).toBeGreaterThanOrEqual(2);
  });

  it('成员列表 / 隧道所有者 / 邀请创建者：有昵称主显示昵称并下方小字显示只读设备名；无昵称主显示设备名', async () => {
    const user = await renderApp();
    const host = card(HOST_NET);

    // 成员列表
    await openTab(user, host, /成员/);
    const azhe = within(host).getByTestId('member-row-AZHE-PC');
    expect(azhe.querySelector('.identity')).toHaveAttribute('data-display', 'nickname');
    expect(within(azhe).getByText('阿哲')).toBeInTheDocument();
    expect(within(azhe).getByText('AZHE-PC')).toBeInTheDocument();
    expect(within(azhe).getByText('AZHE-PC')).toHaveClass('identity__sub');
    const dali = within(host).getByTestId('member-row-Windows-PC-4F2A');
    expect(dali.querySelector('.identity')).toHaveAttribute('data-display', 'device');
    expect(dali.querySelector('.identity__sub')).toBeNull();
    expect(within(dali).getByText('Windows-PC-4F2A')).toBeInTheDocument();
    expect(within(dali).getByText('Windows-PC-4F2A')).toHaveClass('identity__main');
    // 成员在线/离线、加入时间等信息
    expect(within(dali).getByTestId('member-online-Windows-PC-4F2A')).toHaveTextContent('离线');
    expect(within(azhe).getByTestId('member-online-AZHE-PC')).toHaveTextContent('在线');
    expect(azhe.textContent).toContain('加入时间：');
    const hostRow = within(host).getByTestId('member-row-host');
    expect(hostRow.querySelector('.identity')).toHaveAttribute('data-display', 'nickname');
    expect(within(hostRow).getByText(DEVICE)).toBeInTheDocument();
    expect(hostRow.textContent).toContain('网络创建者');

    // 隧道所有者
    await openTab(user, host, /隧道/);
    const xiaoyuTunnel = tunnelRow(host, '星露谷 · 合作农场');
    expect(within(xiaoyuTunnel).getByText('小雨')).toBeInTheDocument();
    expect(within(xiaoyuTunnel).getByText('DESKTOP-XIAOYU')).toBeInTheDocument();
    const retainedTunnel = tunnelRow(host, '泰拉瑞亚 · 旧服');
    expect(retainedTunnel.querySelector('.identity')).toHaveAttribute('data-display', 'device');
    expect(within(retainedTunnel).getByText('Windows-PC-4F2A')).toBeInTheDocument();
    const hostTunnel = tunnelRow(host, 'Minecraft 生存服');
    expect(within(hostTunnel).getByText('小明')).toBeInTheDocument();
    expect(within(hostTunnel).getByText(DEVICE)).toBeInTheDocument();
    expect(within(hostTunnel).getByText('我创建')).toBeInTheDocument();

    // 邀请创建者
    await openTab(user, host, /邀请码/);
    const inviteRow = within(host).getByTestId('invite-row-1000000000000003');
    expect(within(inviteRow).getByText('小雨')).toBeInTheDocument();
    expect(within(inviteRow).getByText('DESKTOP-XIAOYU')).toBeInTheDocument();
    const guestInvite = within(host).getByTestId('invite-row-1000000000000005');
    expect(guestInvite.querySelector('.identity')).toHaveAttribute('data-display', 'device');
    expect(within(guestInvite).getByText('Windows-PC-4F2A')).toBeInTheDocument();
  }, 20000);

  it('设置全局昵称：宽度校验（中文/全角/emoji=2，ASCII=1）、trim、可清空；同步到所有网络身份；设备名只读', async () => {
    const user = await renderApp();
    await goSettings(user);
    const input = screen.getByLabelText('全局昵称');
    expect(input).toHaveValue('小明');
    expect(screen.getByTestId('nickname-width')).toHaveTextContent('4 / 16 列');
    // 只读设备名：没有可编辑控件
    expect(screen.getByTestId('device-name-readonly')).toHaveTextContent(DEVICE);
    expect(screen.queryByRole('textbox', { name: /设备名/ })).toBeNull();

    // 9 个汉字 = 18 列 > 16：即时提示并阻止保存
    await user.clear(input);
    await user.type(input, '汉'.repeat(9));
    expect(screen.getByTestId('nickname-width')).toHaveTextContent('18 / 16 列');
    expect(screen.getByTestId('nickname-width')).toHaveClass('is-over');
    await user.click(screen.getByRole('button', { name: '保存昵称' }));
    expect(await screen.findByText(/昵称过宽：当前 18 列，最多 16 列/)).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');

    // 8 个 emoji = 16 列合法；16 个 ASCII 合法，17 个超宽
    await user.clear(input);
    await user.type(input, '😀'.repeat(8));
    expect(screen.getByTestId('nickname-width')).toHaveTextContent('16 / 16 列');
    await user.clear(input);
    await user.type(input, 'a'.repeat(17));
    expect(screen.getByTestId('nickname-width')).toHaveTextContent('17 / 16 列');
    await user.click(screen.getByRole('button', { name: '保存昵称' }));
    expect(input).toHaveAttribute('aria-invalid', 'true');

    // 混合并按列相加，首尾空白会在保存时裁剪
    await user.clear(input);
    await user.type(input, '  ab中文ab中文abcd  ');
    expect(screen.getByTestId('nickname-width')).toHaveTextContent('16 / 16 列');
    expect(screen.getByText('保存时会自动去除首尾空白')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '保存昵称' }));
    expect(await screen.findByText(/全局昵称已保存为「ab中文ab中文abcd」/)).toBeInTheDocument();
    expect(input).toHaveValue('ab中文ab中文abcd');
    expect(await screen.findByText('16 / 16 列')).toBeInTheDocument();

    // 同步到房主自身资料与所有成员身份
    await goNetworks(user);
    const me = within(card(HOST_NET)).getByTestId(`network-me-${HOST_NET}`);
    expect(within(me).getByText('ab中文ab中文abcd')).toBeInTheDocument();
    expect(within(me).getByText(DEVICE)).toBeInTheDocument();
    const playerMe = within(card(PLAYER_NET)).getByTestId(`network-me-${PLAYER_NET}`);
    expect(within(playerMe).getByText('ab中文ab中文abcd')).toBeInTheDocument();
    // 他人身份不受影响
    expect(within(card(HOST_NET)).getByTestId('tunnel-row-泰拉瑞亚 · 开黑').textContent).toContain('阿哲');

    // 清空昵称：主显示回退为只读设备名
    await goSettings(user);
    const input2 = screen.getByLabelText('全局昵称');
    await user.click(screen.getByRole('button', { name: '清空' }));
    expect(input2).toHaveValue('');
    await user.click(screen.getByRole('button', { name: '保存昵称' }));
    expect(await screen.findByText(/已清空全局昵称，将显示设备名/)).toBeInTheDocument();
    await goNetworks(user);
    const meAfter = within(card(HOST_NET)).getByTestId(`network-me-${HOST_NET}`);
    expect(meAfter.querySelector('.identity')).toHaveAttribute('data-display', 'device');
    expect(within(meAfter).getByText(DEVICE)).toHaveClass('identity__main');
    expect(within(card(PLAYER_NET)).getByTestId(`network-me-${PLAYER_NET}`).querySelector('.identity')).toHaveAttribute(
      'data-display',
      'device',
    );
  }, 30000);
});

describe('角色与成员管理 UI（权限矩阵、确认弹窗与后果）', () => {
  it('房主：可把任意成员改为管理员/玩家/访客并可移出；角色变更确认说明邀请失效与隧道重算，并真实生效', async () => {
    const user = await renderApp();
    const host = card(HOST_NET);
    await openTab(user, host, /成员/);

    const adminSelect = within(host).getByLabelText('修改成员「阿哲」的角色');
    expect(within(adminSelect).getAllByRole('option').map((o) => o.textContent)).toEqual(['管理员（当前）', '玩家', '访客']);
    const playerSelect = within(host).getByLabelText('修改成员「小雨」的角色');
    expect(within(playerSelect).getAllByRole('option').map((o) => o.textContent)).toEqual(['玩家（当前）', '管理员', '访客']);
    const guestSelect = within(host).getByLabelText('修改成员「Windows-PC-4F2A」的角色');
    expect(within(guestSelect).getAllByRole('option').map((o) => o.textContent)).toEqual(['访客（当前）', '管理员', '玩家']);
    // 房主行没有任何管理控件
    const hostRow = within(host).getByTestId('member-row-host');
    expect(within(hostRow).queryByRole('combobox')).toBeNull();
    expect(within(hostRow).queryByRole('button')).toBeNull();
    // 所有成员都有“移出”入口
    for (const device of ['AZHE-PC', 'DESKTOP-XIAOYU', 'LENOVO-LEGION', 'Windows-PC-4F2A']) {
      expect(within(within(host).getByTestId(`member-row-${device}`)).getByRole('button', { name: /^移出成员：/ })).toBeInTheDocument();
    }

    // 把玩家 小雨 改为访客：确认弹窗
    await user.selectOptions(playerSelect, '4');
    let dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '将「小雨」改为访客？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('由 玩家 调整为 访客');
    expect(dlg.textContent).toContain('其当前有效的邀请码会立即失效');
    expect(dlg.textContent).toContain('访客保留');
    expect(dlg.textContent).toContain('不能再启用、停用或修改参数');
    // 取消不改变角色
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
    expect(within(host).getByTestId('member-row-DESKTOP-XIAOYU')).toHaveAttribute('data-role', '3');
    // 再次选择并确认
    await user.selectOptions(within(host).getByLabelText('修改成员「小雨」的角色'), '4');
    await confirmDialog('确认改为访客');
    expect(await screen.findByText(/已将「小雨」改为访客，旧邀请码已失效/)).toBeInTheDocument();
    const demoted = within(host).getByTestId('member-row-DESKTOP-XIAOYU');
    expect(demoted).toHaveAttribute('data-role', '4');
    expect(demoted.textContent).toContain('访客（当前）');
    expect(within(within(host).getByLabelText('修改成员「小雨」的角色')).getAllByRole('option').map((o) => o.textContent)).toEqual([
      '访客（当前）',
      '管理员',
      '玩家',
    ]);

    // 隧道按新角色重算：小雨的全部自有隧道变成访客保留、强制停用，仅可删除
    await openTab(user, host, /隧道/);
    const star = tunnelRow(host, '星露谷 · 合作农场');
    expect(within(star).getByText('访客保留')).toBeInTheDocument();
    expect(within(star).queryByRole('switch')).toBeNull();
    expect(within(star).queryByRole('button', { name: /编辑隧道/ })).toBeNull();
    expect(within(star).getByRole('button', { name: '删除隧道：星露谷 · 合作农场' })).toBeInTheDocument();
    expect(within(tunnelRow(host, 'Minecraft 小号服')).getByText('访客保留')).toBeInTheDocument();
    expect(within(tunnelRow(host, 'Minecraft 小号服')).queryByText('配额禁用')).toBeNull();

    // 邀请：小雨的 active 记录立即失效（原“有效”变为“已失效 / 邀请者角色变更”）
    await openTab(user, host, /邀请码/);
    const inviteRow = within(host).getByTestId('invite-row-1000000000000003');
    expect(within(inviteRow).getByTestId('invite-status-1000000000000003')).toHaveTextContent('已失效');
    expect(inviteRow.textContent).toContain('邀请者角色变更');
    expect(within(inviteRow).queryByRole('button')).toBeNull();

    // 把管理员 阿哲 改为玩家：确认提示配额重算
    await openTab(user, host, /成员/);
    await user.selectOptions(within(host).getByLabelText('修改成员「阿哲」的角色'), '3');
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '将「阿哲」改为玩家？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('由 管理员 调整为 玩家');
    expect(dlg.textContent).toContain('仅最新 2 条有效');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
  }, 30000);

  it('管理员：只能把玩家↔访客（不能授予管理员），可移出玩家/访客；对管理员/房主无任何管理入口', async () => {
    const user = await renderApp();
    const adminNet = card(ADMIN_NET);
    await openTab(user, adminNet, /成员/);
    expect(within(adminNet).getByTestId('admin-manage-note').textContent).toContain('不能管理其他管理员或房主，也不能授予管理员');

    // 房主行、其他管理员行、自己（管理员）行：无角色选择、无移出
    for (const testId of ['member-row-host', `member-row-${DEVICE}`, 'member-row-CHEN-PC']) {
      const row = within(adminNet).getByTestId(testId);
      expect(within(row).queryByRole('combobox')).toBeNull();
      expect(within(row).queryByRole('button', { name: /移出成员/ })).toBeNull();
    }
    expect(within(adminNet).getByTestId('member-readonly-CHEN-PC')).toHaveTextContent('不可管理');
    expect(within(adminNet).getByTestId('member-row-host').textContent).toContain('房主不可被管理');

    // 玩家行：只有 玩家（当前）/访客 两个选项，绝不出现“管理员”；有移出入口
    const meiSelect = within(adminNet).getByLabelText('修改成员「小美」的角色');
    expect(within(meiSelect).getAllByRole('option').map((o) => o.textContent)).toEqual(['玩家（当前）', '访客']);
    expect(within(meiSelect).queryByRole('option', { name: '管理员' })).toBeNull();
    expect(within(adminNet).getByRole('button', { name: '移出成员：小美' })).toBeInTheDocument();
    // 访客行：只有 访客（当前）/玩家
    const guestSelect = within(adminNet).getByLabelText('修改成员「GUEST-PC」的角色');
    expect(within(guestSelect).getAllByRole('option').map((o) => o.textContent)).toEqual(['访客（当前）', '玩家']);
    expect(within(adminNet).getByRole('button', { name: '移出成员：GUEST-PC' })).toBeInTheDocument();
    // 阿杰（无昵称玩家）：显示回退为设备名
    expect(within(adminNet).getByLabelText('修改成员「Windows-PC-9C1D」的角色')).toBeInTheDocument();
    expect(within(adminNet).getByRole('button', { name: '移出成员：Windows-PC-9C1D' })).toBeInTheDocument();

    // 管理员把访客 路人甲 改为玩家
    await user.selectOptions(guestSelect, '3');
    const dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '将「GUEST-PC」改为玩家？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('访客保留隧道不会自动恢复启用');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));

    // 管理员把玩家 小美 改为访客
    await user.selectOptions(within(adminNet).getByLabelText('修改成员「小美」的角色'), '4');
    await confirmDialog('确认改为访客');
    expect(await screen.findByText(/已将「小美」改为访客/)).toBeInTheDocument();
    expect(within(adminNet).getByTestId('member-row-MEI-LAPTOP')).toHaveAttribute('data-role', '4');

    // 小美的隧道转为访客保留；管理员仍可删除，但不可启用/编辑
    await openTab(user, adminNet, /隧道/);
    const double = tunnelRow(adminNet, '双人成行');
    expect(within(double).getByText('访客保留')).toBeInTheDocument();
    expect(within(double).queryByRole('switch')).toBeNull();
    expect(within(double).queryByRole('button', { name: /编辑隧道/ })).toBeNull();
    expect(within(double).getByRole('button', { name: '删除隧道：双人成行' })).toBeInTheDocument();

    // 踢出玩家：确认弹窗明确说明永久拉黑设备指纹、删除其隧道、作废邀请
    await openTab(user, adminNet, /成员/);
    await user.click(within(adminNet).getByRole('button', { name: '移出成员：Windows-PC-9C1D' }));
    const kickDlg = alertDialog();
    expect(within(kickDlg).getByRole('heading', { name: '移出成员「Windows-PC-9C1D」？' })).toBeInTheDocument();
    expect(kickDlg.textContent).toContain('永久拉黑');
    expect(kickDlg.textContent).toContain('全部隧道将被删除');
    expect(kickDlg.textContent).toContain('所有有效邀请码同时作废');
    expect(kickDlg.textContent).toContain('此操作不可撤销');
    await user.click(within(kickDlg).getByRole('button', { name: '移出并永久拉黑' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已将「Windows-PC-9C1D」移出并永久拉黑设备指纹/)).toBeInTheDocument();
    expect(within(adminNet).queryByTestId('member-row-Windows-PC-9C1D')).toBeNull();

    await openTab(user, adminNet, /隧道/);
    expect(within(adminNet).queryByTestId('tunnel-row-像素工厂 · 多人')).toBeNull();
  }, 30000);

  it('玩家与访客视角：成员管理只读（无角色选择、无移出）', async () => {
    const user = await renderApp();
    for (const name of [PLAYER_NET, GUEST_NET]) {
      const c = card(name);
      await openTab(user, c, /成员/);
      expect(within(c).queryAllByRole('combobox')).toHaveLength(0);
      expect(within(c).queryAllByRole('button', { name: /移出成员/ })).toHaveLength(0);
      expect(within(c).getByTestId('member-row-host')).toBeInTheDocument();
      expect(within(c).queryAllByRole('button', { name: /^移出成员：/ })).toHaveLength(0);
    }
  }, 20000);
});

describe('邀请码 UI（时长策略、明文边界、记录范围与撤销）', () => {
  it('房主：可选 1/3/7 日/长期；更换邀请码替换旧码；复制、撤销、重新生成；记录显示全部状态', async () => {
    const user = await renderApp();
    const host = card(HOST_NET);
    await openTab(user, host, /邀请码/);

    const panel = within(host).getByTestId('invites-panel');
    expect(within(panel).getByTestId('invite-join-note').textContent).toContain('加入一律为访客');
    expect(within(panel).getByTestId('invite-privacy-note').textContent).toContain('看不到他人明文');
    const ttlGroup = within(panel).getByRole('radiogroup', { name: '邀请码时长' });
    expect(within(ttlGroup).getAllByRole('radio').map((r) => r.textContent)).toEqual(['1 日', '3 日', '7 日', '长期']);
    expect(within(ttlGroup).getByRole('radio', { name: '7 日' })).toHaveAttribute('aria-checked', 'true');
    expect(within(panel).queryByTestId('invite-fixed-ttl')).toBeNull();

    const originalCode = within(panel).getByTestId('own-invite-code').textContent!;
    expect(originalCode).toBe('GLI2-demo-host-7k3q-mn4v');
    expect(within(panel).getByTestId('own-invite-expiry').textContent).toContain('时长 7 日');
    expect(within(panel).getByTestId('own-invite-expiry').textContent).toContain('有效期至');

    // 记录：房主可见全部（含已被替换、已过期、已失效）
    expect(within(panel).getByTestId('invite-row-1000000000000001')).toHaveAttribute('data-status', 'active');
    expect(within(panel).getByTestId('invite-row-1000000000000002')).toHaveAttribute('data-status', 'replaced');
    expect(within(panel).getByTestId('invite-row-1000000000000004')).toHaveAttribute('data-status', 'expired');
    expect(within(panel).getByTestId('invite-row-1000000000000005')).toHaveAttribute('data-status', 'invalid');
    expect(within(panel).getByTestId('invite-status-1000000000000005')).toHaveTextContent('已失效');
    expect(within(panel).getByTestId('invite-row-1000000000000005').textContent).toContain('邀请者角色变更');
    // 仅 active 记录可撤销（过期 / 已替换 / 已失效均无撤销按钮）
    expect(within(panel).getAllByRole('button', { name: /^撤销邀请码：/ })).toHaveLength(3);
    expect(within(within(panel).getByTestId('invite-row-1000000000000004')).queryByRole('button')).toBeNull();
    expect(within(within(panel).getByTestId('invite-row-1000000000000002')).queryByRole('button')).toBeNull();

    // 选择 3 日后更换邀请码 → 确认 → 新码生效、旧码记录变为已替换
    await user.click(within(ttlGroup).getByRole('radio', { name: '3 日' }));
    await user.click(within(panel).getByRole('button', { name: '更换邀请码' }));
    let dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '更换邀请码？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('新的 3 日 邀请码');
    expect(dlg.textContent).toContain('加入后一律为访客');
    await user.click(within(dlg).getByRole('button', { name: '更换邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/邀请码已更换为「3 日」有效，旧邀请码已失效/)).toBeInTheDocument();
    await waitFor(() => {
      const code = within(card(HOST_NET)).getByTestId('own-invite-code').textContent!;
      expect(code).not.toBe(originalCode);
      expect(code.startsWith('GLI2-demo-')).toBe(true);
    });
    const newCode = within(card(HOST_NET)).getByTestId('own-invite-code').textContent!;
    expect(within(card(HOST_NET)).getByTestId('own-invite-expiry').textContent).toContain('时长 3 日');
    expect(within(card(HOST_NET)).getByTestId('invite-row-1000000000000001')).toHaveAttribute('data-status', 'replaced');
    expect(within(card(HOST_NET)).getAllByTestId(/^invite-row-/).filter((r) => r.getAttribute('data-status') === 'replaced')).toHaveLength(2);

    // 复制邀请码
    const clipboard = vi.spyOn(navigator.clipboard, 'writeText');
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '复制邀请码' }));
    expect(clipboard).toHaveBeenCalledWith(newCode);
    expect(await screen.findByText('邀请码已复制，发给好友即可')).toBeInTheDocument();

    // 撤销自己的邀请码 → 明文消失 → 重新生成
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '撤销我的邀请码' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '撤销我的邀请码？' })).toBeInTheDocument();
    await user.click(within(dlg).getByRole('button', { name: '撤销邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已撤销你的邀请码，本机明文已清除/)).toBeInTheDocument();
    await waitFor(() => expect(within(card(HOST_NET)).queryByTestId('own-invite-code')).toBeNull());
    expect(within(card(HOST_NET)).getByTestId('no-own-invite')).toBeInTheDocument();

    await user.click(within(within(card(HOST_NET)).getByRole('radiogroup', { name: '邀请码时长' })).getByRole('radio', { name: '长期' }));
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '生成邀请码' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '生成邀请码？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('长期 有效');
    await user.click(within(dlg).getByRole('button', { name: '生成邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(HOST_NET)).getByTestId('own-invite-code')).toBeInTheDocument());
    expect(within(card(HOST_NET)).getByTestId('own-invite-expiry').textContent).toContain('长期有效');
  }, 30000);

  it('管理员：可选时长、记录范围不含房主与其他管理员；可撤销当前玩家可见记录', async () => {
    const user = await renderApp();
    const adminNet = card(ADMIN_NET);
    await openTab(user, adminNet, /邀请码/);
    const panel = within(adminNet).getByTestId('invites-panel');
    expect(within(panel).getByRole('radiogroup', { name: '邀请码时长' })).toBeInTheDocument();
    expect(within(panel).getByTestId('own-invite-code')).toHaveTextContent('GLI2-demo-admin-3d-k9x2');
    // 记录范围：自己（inv11 active、inv12 revoked）+ 小美（inv13 active、inv16 replaced）+ 阿杰（inv14 active、inv18 revoked）+ 路人甲（inv15 invalid）
    expect(within(panel).getAllByTestId(/^invite-row-/)).toHaveLength(7);
    expect(within(panel).queryByTestId('invite-row-1000000000000010')).toBeNull(); // 房主记录不可见
    expect(within(panel).queryByTestId('invite-row-1000000000000017')).toBeNull(); // 其他管理员记录不可见
    expect(within(panel).getByTestId('invite-row-1000000000000011')).toHaveAttribute('data-status', 'active');
    expect(within(panel).getByTestId('invite-row-1000000000000013')).toHaveAttribute('data-status', 'active');
    expect(within(panel).getByTestId('invite-row-1000000000000016')).toHaveAttribute('data-status', 'replaced');
    expect(within(panel).getByTestId('invite-row-1000000000000015')).toHaveAttribute('data-status', 'invalid');
    // 当前 active 且可见的记录：inv11（自己）、inv13（小美）、inv14（阿杰）
    const revokeButtons = within(panel).getAllByRole('button', { name: /^撤销邀请码：/ });
    expect(revokeButtons).toHaveLength(3);
    expect(within(within(panel).getByTestId('invite-row-1000000000000011')).getByRole('button')).toBeInTheDocument();
    expect(within(within(panel).getByTestId('invite-row-1000000000000013')).getByRole('button')).toBeInTheDocument();

    // 撤销小美的邀请码
    await user.click(within(within(panel).getByTestId('invite-row-1000000000000013')).getByRole('button'));
    const dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '撤销这枚邀请码？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('小美');
    await user.click(within(dlg).getByRole('button', { name: '撤销邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() =>
      expect(within(card(ADMIN_NET)).getByTestId('invite-row-1000000000000013')).toHaveAttribute('data-status', 'revoked'),
    );
    expect(within(within(card(ADMIN_NET)).getByTestId('invite-row-1000000000000013')).queryByRole('button')).toBeNull();
    expect(within(card(ADMIN_NET)).getAllByRole('button', { name: /^撤销邀请码：/ })).toHaveLength(2);
  }, 25000);

  it('玩家：邀请固定 10 分钟且没有任何时长选择控件；只能看到自己的记录；可撤销并重新生成', async () => {
    const user = await renderApp();
    const player = card(PLAYER_NET);
    await openTab(user, player, /邀请码/);
    const panel = within(player).getByTestId('invites-panel');
    expect(within(panel).getByTestId('invite-fixed-ttl').textContent).toContain('固定 10 分钟');
    expect(within(panel).getByTestId('invite-fixed-ttl').textContent).toContain('不能修改时长');
    expect(within(panel).queryByRole('radiogroup')).toBeNull();
    expect(within(panel).queryByRole('radio')).toBeNull();
    expect(within(panel).getByTestId('own-invite-code')).toHaveTextContent('GLI2-demo-player-600s-4p7w');
    expect(within(panel).getByTestId('own-invite-expiry').textContent).toContain('时长 10 分钟');
    // 只有自己的两条记录（active + revoked），看不到房主/管理员/其他玩家的记录
    expect(within(panel).getAllByTestId(/^invite-row-/)).toHaveLength(2);
    expect(within(panel).queryByTestId('invite-row-1000000000000020')).toBeNull();
    expect(within(panel).queryByTestId('invite-row-1000000000000023')).toBeNull();
    expect(within(panel).queryByTestId('invite-row-1000000000000024')).toBeNull();
    expect(within(panel).getByTestId('invite-row-1000000000000021')).toHaveAttribute('data-status', 'active');
    expect(within(panel).getByTestId('invite-row-1000000000000022')).toHaveAttribute('data-status', 'revoked');
    expect(within(panel).getAllByRole('button', { name: /^撤销邀请码：/ })).toHaveLength(1);

    // 撤销自己的邀请码
    await user.click(within(panel).getByRole('button', { name: '撤销我的邀请码' }));
    let dlg = alertDialog();
    await user.click(within(dlg).getByRole('button', { name: '撤销邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(PLAYER_NET)).queryByTestId('own-invite-code')).toBeNull());
    // 再次生成：仍为固定 10 分钟，不出现时长选择
    await user.click(within(card(PLAYER_NET)).getByRole('button', { name: '生成邀请码' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '生成邀请码？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('10 分钟');
    await user.click(within(dlg).getByRole('button', { name: '生成邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(PLAYER_NET)).getByTestId('own-invite-code')).toBeInTheDocument());
    expect(within(card(PLAYER_NET)).queryByRole('radiogroup')).toBeNull();
    expect(within(card(PLAYER_NET)).getByTestId('own-invite-expiry').textContent).toContain('时长 10 分钟');
    const rows = within(card(PLAYER_NET)).getAllByTestId(/^invite-row-/);
    expect(rows).toHaveLength(3);
    expect(rows.filter((r) => r.getAttribute('data-status') === 'active')).toHaveLength(1);
  }, 25000);

  it('访客：无邀请码入口、无生成/更换/撤销按钮，仅能看到自己的历史记录；加入说明常驻', async () => {
    const user = await renderApp();
    const guest = card(GUEST_NET);
    await openTab(user, guest, /邀请码/);
    const panel = within(guest).getByTestId('invites-panel');
    expect(within(panel).getByTestId('guest-no-invite').textContent).toContain('访客不能创建或分享邀请码');
    expect(within(panel).queryByTestId('my-invite-card')).toBeNull();
    expect(within(panel).queryAllByRole('button')).toHaveLength(0);
    expect(within(panel).queryByRole('radiogroup')).toBeNull();
    expect(within(panel).getAllByTestId(/^invite-row-/)).toHaveLength(1);
    expect(within(panel).getByTestId('invite-row-1000000000000031')).toHaveAttribute('data-status', 'invalid');
    expect(within(panel).getByTestId('invite-join-note').textContent).toContain('加入一律为访客');
  }, 20000);
});

describe('隧道 UI（所有权、锁/配额/访客保留状态与可用操作）', () => {
  it('房主视角：仅所有者可编辑/启停自有隧道；对管理员/玩家隧道可锁定（含升级/解锁）/删除；访客保留仅删除', async () => {
    const user = await renderApp();
    const host = card(HOST_NET);
    expect(within(host).getByTestId('tunnel-quota-hint').textContent).toContain('11 / 32');
    expect(within(host).getByTestId('tunnel-quota-hint').textContent).toContain('每人最多 2 条');

    // 自有启用隧道：开关 + 编辑 + 删除，无锁定
    const mine = tunnelRow(host, 'Minecraft 生存服');
    expect(within(mine).getByText('在线')).toBeInTheDocument();
    expect(within(mine).getByRole('switch', { name: '启用或停用隧道「Minecraft 生存服」' })).toHaveAttribute('aria-checked', 'true');
    expect(within(mine).getByRole('button', { name: '编辑隧道：Minecraft 生存服' })).toBeInTheDocument();
    expect(within(mine).getByRole('button', { name: '删除隧道：Minecraft 生存服' })).toBeInTheDocument();
    expect(within(mine).queryByRole('button', { name: /锁定/ })).toBeNull();
    expect(within(mine).getByText(/本机直连 127\.0\.0\.1:25565/)).toBeInTheDocument();
    // 自有停用隧道：显示“所有者停用”，可重新启用
    const mineOff = tunnelRow(host, '基岩版 · 联机大厅');
    expect(within(mineOff).getByText('所有者停用')).toBeInTheDocument();
    expect(within(mineOff).getByRole('switch', { name: '启用或停用隧道「基岩版 · 联机大厅」' })).toHaveAttribute('aria-checked', 'false');
    expect(within(mineOff).getByRole('switch', { name: '启用或停用隧道「基岩版 · 联机大厅」' })).toBeEnabled();

    // 管理员隧道（在线，无锁）：房主可锁定/删除，不可编辑或启停
    const azheTunnel = tunnelRow(host, '泰拉瑞亚 · 开黑');
    expect(within(azheTunnel).getByText('在线')).toBeInTheDocument();
    expect(within(azheTunnel).queryByRole('switch')).toBeNull();
    expect(within(azheTunnel).queryByRole('button', { name: /编辑隧道/ })).toBeNull();
    expect(within(azheTunnel).getByRole('button', { name: '锁定（房主级）：泰拉瑞亚 · 开黑' })).toBeInTheDocument();
    expect(within(azheTunnel).getByRole('button', { name: '删除隧道：泰拉瑞亚 · 开黑' })).toBeInTheDocument();
    // 管理员隧道（已被房主锁）：可解锁/删除
    const palworld = tunnelRow(host, 'Palworld 专用服');
    expect(within(palworld).getByText('房主锁定')).toBeInTheDocument();
    expect(within(palworld).getByTestId('lock-note-Palworld 专用服')).toHaveTextContent('由房主锁定');
    expect(within(palworld).getByRole('button', { name: '解锁隧道：Palworld 专用服' })).toBeInTheDocument();
    expect(within(palworld).queryByRole('button', { name: /锁定：/ })).toBeNull();
    expect(within(palworld).queryByRole('switch')).toBeNull();

    // 玩家隧道（已有管理员锁）：房主可升级为房主锁 / 解锁 / 删除
    const valheim = tunnelRow(host, '英灵神殿 · 开荒');
    expect(within(valheim).getByText('管理员锁定')).toBeInTheDocument();
    expect(within(valheim).getByTestId('lock-note-英灵神殿 · 开荒').textContent).toContain('由管理员「阿哲」锁定');
    expect(within(valheim).getByRole('button', { name: '升级为房主锁定：英灵神殿 · 开荒' })).toBeInTheDocument();
    expect(within(valheim).getByRole('button', { name: '解锁隧道：英灵神殿 · 开荒' })).toBeInTheDocument();
    expect(within(valheim).queryByRole('switch')).toBeNull();
    // 玩家隧道：配额禁用状态，可锁定/删除
    const quota = tunnelRow(host, 'Minecraft 小号服');
    expect(within(quota).getByText('配额禁用')).toBeInTheDocument();
    expect(within(quota).queryByText('在线')).toBeNull();
    expect(within(quota).getByRole('button', { name: '锁定（房主级）：Minecraft 小号服' })).toBeInTheDocument();
    // 访客保留隧道：仅删除
    const retained = tunnelRow(host, '泰拉瑞亚 · 旧服');
    expect(within(retained).getByText('访客保留')).toBeInTheDocument();
    expect(within(retained).queryByRole('switch')).toBeNull();
    expect(within(retained).getByRole('button', { name: '删除隧道：泰拉瑞亚 · 旧服' })).toBeInTheDocument();
    expect(within(retained).queryByRole('button', { name: /锁定|解锁|编辑/ })).toBeNull();

    // 锁定玩家隧道（房主级）
    await user.click(within(host).getByRole('button', { name: '锁定（房主级）：星露谷 · 合作农场' }));
    let dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '锁定隧道「星露谷 · 合作农场」？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('所有者「小雨」');
    expect(dlg.textContent).toContain('房主级锁定');
    expect(dlg.textContent).toContain('只有房主可以解除');
    await user.click(within(dlg).getByRole('button', { name: '取消' }));
    expect(within(tunnelRow(host, '星露谷 · 合作农场')).getByText('在线')).toBeInTheDocument();
    await user.click(within(host).getByRole('button', { name: '锁定（房主级）：星露谷 · 合作农场' }));
    await confirmDialog('确认锁定（房主级）');
    await waitFor(() => expect(within(tunnelRow(host, '星露谷 · 合作农场')).getByText('房主锁定')).toBeInTheDocument());
    expect(within(tunnelRow(host, '星露谷 · 合作农场')).getByRole('button', { name: '解锁隧道：星露谷 · 合作农场' })).toBeInTheDocument();
    expect(within(tunnelRow(host, '星露谷 · 合作农场')).queryByText('在线')).toBeNull();

    // 升级管理员锁 → 房主锁
    await user.click(within(host).getByRole('button', { name: '升级为房主锁定：英灵神殿 · 开荒' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '升级为房主锁定「英灵神殿 · 开荒」？' })).toBeInTheDocument();
    await user.click(within(dlg).getByRole('button', { name: '升级为房主锁定' }));
    await waitFor(() => {
      const row = tunnelRow(card(HOST_NET), '英灵神殿 · 开荒');
      expect(within(row).getByText('房主锁定')).toBeInTheDocument();
      expect(within(row).queryByRole('button', { name: /升级为房主锁定/ })).toBeNull();
    });

    // 解锁管理员隧道 → 恢复在线并重新出现所有者开关
    await user.click(within(host).getByRole('button', { name: '解锁隧道：Palworld 专用服' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '解除隧道「Palworld 专用服」的锁定？' })).toBeInTheDocument();
    await user.click(within(dlg).getByRole('button', { name: '解除锁定' }));
    await waitFor(() => {
      const row = tunnelRow(card(HOST_NET), 'Palworld 专用服');
      expect(within(row).getByText('在线')).toBeInTheDocument();
      expect(within(row).getByRole('button', { name: '锁定（房主级）：Palworld 专用服' })).toBeInTheDocument();
      expect(within(row).getByRole('button', { name: '删除隧道：Palworld 专用服' })).toBeInTheDocument();
      // 房主不是该隧道的所有者：解锁后仍没有参数编辑或启停开关
      expect(within(row).queryByRole('switch')).toBeNull();
      expect(within(row).queryByRole('button', { name: /编辑隧道/ })).toBeNull();
    });

    // 删除他人隧道
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '删除隧道：Palworld 专用服' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '删除隧道「Palworld 专用服」？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('所有者「阿哲」');
    expect(dlg.textContent).toContain('所有经它转发的连接会被中断');
    await user.click(within(dlg).getByRole('button', { name: '删除隧道' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已删除隧道「Palworld 专用服」/)).toBeInTheDocument();
    expect(within(card(HOST_NET)).queryByTestId('tunnel-row-Palworld 专用服')).toBeNull();
  }, 40000);

  it('创建/编辑自己的隧道：外部端口冲突提示、配额内创建、启停与删除；玩家配额满时禁用添加入口', async () => {
    const user = await renderApp();
    const host = card(HOST_NET);

    // 房主添加隧道：先填冲突的外部端口
    await user.click(within(host).getByRole('button', { name: '添加隧道' }));
    let dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '添加隧道' })).toBeInTheDocument();
    await user.type(within(dlg).getByLabelText('隧道名称'), '测试新隧道');
    await user.type(within(dlg).getByLabelText('本地目标端口'), '50000');
    await user.type(within(dlg).getByLabelText('对外端口'), '25565');
    await user.click(within(dlg).getByRole('button', { name: '创建隧道' }));
    const summary = await within(dlg).findByTestId('tunnel-form-error');
    expect(summary).toHaveTextContent('外部端口 25565 冲突');
    expect(summary).toHaveTextContent('Minecraft 生存服');
    // 修正对外端口后创建成功
    await user.clear(within(dlg).getByLabelText('对外端口'));
    await user.type(within(dlg).getByLabelText('对外端口'), '40000');
    await user.click(within(dlg).getByRole('button', { name: '创建隧道' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已添加隧道「测试新隧道」/)).toBeInTheDocument();
    const added = tunnelRow(card(HOST_NET), '测试新隧道');
    expect(within(added).getByText('在线')).toBeInTheDocument();
    expect(added.textContent).toContain('127.0.0.1:50000');
    expect(added.textContent).toContain(':40000');
    expect(added.textContent).toContain('本机直连 127.0.0.1:50000');

    // 编辑自己的隧道
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '编辑隧道：测试新隧道' }));
    dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '编辑隧道「测试新隧道」' })).toBeInTheDocument();
    const nameInput = within(dlg).getByLabelText('隧道名称') as HTMLInputElement;
    expect(nameInput.value).toBe('测试新隧道');
    expect((within(dlg).getByLabelText('对外端口') as HTMLInputElement).value).toBe('40000');
    await user.clear(nameInput);
    await user.type(nameInput, '测试新隧道改');
    await user.click(within(dlg).getByRole('button', { name: '保存修改' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(HOST_NET)).getByTestId('tunnel-row-测试新隧道改')).toBeInTheDocument());
    expect(within(card(HOST_NET)).queryByTestId('tunnel-row-测试新隧道')).toBeNull();

    // 启停自己的隧道
    const toggle = within(tunnelRow(card(HOST_NET), '测试新隧道改')).getByRole('switch', {
      name: '启用或停用隧道「测试新隧道改」',
    });
    await user.click(toggle);
    await waitFor(() => {
      const row = tunnelRow(card(HOST_NET), '测试新隧道改');
      expect(within(row).getByRole('switch')).toHaveAttribute('aria-checked', 'false');
      expect(within(row).getByText('所有者停用')).toBeInTheDocument();
    });
    await user.click(within(tunnelRow(card(HOST_NET), '测试新隧道改')).getByRole('switch'));
    await waitFor(() => expect(within(tunnelRow(card(HOST_NET), '测试新隧道改')).getByText('在线')).toBeInTheDocument());

    // 删除自己的隧道
    await user.click(within(card(HOST_NET)).getByRole('button', { name: '删除隧道：测试新隧道改' }));
    dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '删除隧道「测试新隧道改」？' })).toBeInTheDocument();
    await user.click(within(dlg).getByRole('button', { name: '删除隧道' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(HOST_NET)).queryByTestId('tunnel-row-测试新隧道改')).toBeNull());

    // 玩家视角：自有 2/2 条 → 添加按钮禁用；自己的停用隧道可启用；他人隧道只读（含被管理员锁定的）
    const player = card(PLAYER_NET);
    expect(within(player).getByTestId('own-quota-count')).toHaveTextContent('你当前自有 2 / 2 条');
    const addBtn = within(player).getByRole('button', { name: '添加隧道' });
    expect(addBtn).toBeDisabled();
    expect(addBtn).toHaveAttribute('title', expect.stringContaining('配额已满'));
    expect(within(player).getByTestId('quota-full-note').textContent).toContain('删除自己的旧隧道后才能创建新隧道');

    const own = tunnelRow(player, '我的世界小服');
    const ownSwitch = within(own).getByRole('switch', { name: '启用或停用隧道「我的世界小服」' });
    expect(ownSwitch).toHaveAttribute('aria-checked', 'false');
    expect(ownSwitch).toBeEnabled();
    expect(within(own).getByRole('button', { name: '编辑隧道：我的世界小服' })).toBeInTheDocument();
    await user.click(ownSwitch);
    await waitFor(() => {
      const row = tunnelRow(card(PLAYER_NET), '我的世界小服');
      expect(within(row).getByRole('switch')).toHaveAttribute('aria-checked', 'true');
      expect(within(row).getByText('在线')).toBeInTheDocument();
    });
    // 自己的配额满后删除一条 → 添加入口恢复可用
    await user.click(within(card(PLAYER_NET)).getByRole('button', { name: '删除隧道：我的世界小服' }));
    let dlgPlayer = alertDialog();
    expect(within(dlgPlayer).getByRole('heading', { name: '删除隧道「我的世界小服」？' })).toBeInTheDocument();
    expect(dlgPlayer.textContent).toContain('你在「阿哲的泰拉瑞亚小屋」中的隧道');
    await user.click(within(dlgPlayer).getByRole('button', { name: '删除隧道' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => {
      expect(within(card(PLAYER_NET)).getByTestId('own-quota-count')).toHaveTextContent('你当前自有 1 / 2 条');
      expect(within(card(PLAYER_NET)).getByRole('button', { name: '添加隧道' })).toBeEnabled();
    });
    expect(within(card(PLAYER_NET)).queryByTestId('quota-full-note')).toBeNull();

    // 玩家对他人隧道（房主/管理员/被锁的玩家隧道）只读
    for (const [name, owner] of [
      ['泰拉瑞亚 · 开荒局', '阿哲'],
      ['泰拉瑞亚 MOD 服', '小雨'],
      ['饥荒联机版', '老王'],
    ] as const) {
      const row = tunnelRow(card(PLAYER_NET), name);
      expect(within(row).queryByRole('switch')).toBeNull();
      expect(within(row).queryByRole('button')).toBeNull();
      expect(within(row).getByTestId(`tunnel-readonly-${name}`).textContent).toContain(`只读（所有者：${owner}）`);
    }
    const lockedByAdmin = tunnelRow(card(PLAYER_NET), '饥荒联机版');
    expect(within(lockedByAdmin).getByText('管理员锁定')).toBeInTheDocument();
    expect(within(lockedByAdmin).getByTestId('lock-note-饥荒联机版').textContent).toContain('由管理员「小雨」锁定');
    expect(within(card(PLAYER_NET)).getByTestId('tunnel-quota-hint').textContent).toContain('5 / 32');
  }, 40000);

  it('管理员视角：对玩家隧道只能禁用/解锁/删除（无参数编辑与启停）；管理员/房主隧道只读；访客保留仅删除', async () => {
    const user = await renderApp();
    const adminNet = card(ADMIN_NET);
    // 房主隧道 / 其他管理员隧道：完全只读
    for (const [name, owner] of [
      ['测试服 · 固定房间', '老周'],
      ['老陈的模组服', '老陈'],
    ] as const) {
      const row = tunnelRow(adminNet, name);
      expect(within(row).queryByRole('switch')).toBeNull();
      expect(within(row).queryByRole('button')).toBeNull();
      expect(within(row).getByTestId(`tunnel-readonly-${name}`).textContent).toContain(`只读（所有者：${owner}）`);
    }
    // 自己的隧道：可编辑/启停/删除，无锁定
    const own = tunnelRow(adminNet, '本地联机测试');
    expect(within(own).getByRole('switch', { name: '启用或停用隧道「本地联机测试」' })).toBeInTheDocument();
    expect(within(own).getByRole('button', { name: '编辑隧道：本地联机测试' })).toBeInTheDocument();
    expect(within(own).getByRole('button', { name: '删除隧道：本地联机测试' })).toBeInTheDocument();
    expect(within(own).queryByRole('button', { name: /锁定/ })).toBeNull();

    // 玩家隧道（无锁）：只有 锁定 + 删除，没有编辑或启停
    const double = tunnelRow(adminNet, '双人成行');
    expect(within(double).getByRole('button', { name: '锁定：双人成行' })).toBeInTheDocument();
    expect(within(double).getByRole('button', { name: '删除隧道：双人成行' })).toBeInTheDocument();
    expect(within(double).queryByRole('button', { name: /编辑隧道/ })).toBeNull();
    expect(within(double).queryByRole('switch')).toBeNull();
    // 玩家隧道（已有管理员锁）：只有 解锁 + 删除，没有再次锁定
    const oldHall = tunnelRow(adminNet, '旧版联机大厅');
    expect(within(oldHall).getByText('管理员锁定')).toBeInTheDocument();
    expect(within(oldHall).getByTestId('lock-note-旧版联机大厅').textContent).toContain('由管理员「小明」锁定');
    expect(within(oldHall).getByRole('button', { name: '解锁隧道：旧版联机大厅' })).toBeInTheDocument();
    expect(within(oldHall).getByRole('button', { name: '删除隧道：旧版联机大厅' })).toBeInTheDocument();
    expect(within(oldHall).queryByRole('button', { name: /锁定：/ })).toBeNull();
    // 其他玩家隧道：可锁定/删除
    const factory = tunnelRow(adminNet, '像素工厂 · 多人');
    expect(within(factory).getByRole('button', { name: '锁定：像素工厂 · 多人' })).toBeInTheDocument();
    expect(within(factory).queryByRole('switch')).toBeNull();
    // 访客保留隧道：仅删除
    const guestRetained = tunnelRow(adminNet, '访客旧隧道');
    expect(within(guestRetained).getByText('访客保留')).toBeInTheDocument();
    expect(within(guestRetained).getByRole('button', { name: '删除隧道：访客旧隧道' })).toBeInTheDocument();
    expect(within(guestRetained).queryByRole('button', { name: /锁定|解锁|编辑/ })).toBeNull();
    expect(within(guestRetained).queryByRole('switch')).toBeNull();

    // 管理员锁定玩家隧道 → 管理员级锁，可再解锁
    await user.click(within(adminNet).getByRole('button', { name: '锁定：双人成行' }));
    let dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '锁定隧道「双人成行」？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('管理员级锁定');
    expect(dlg.textContent).toContain('管理员或房主可以解除');
    await user.click(within(dlg).getByRole('button', { name: '确认锁定（管理员级）' }));
    await waitFor(() => {
      const row = tunnelRow(card(ADMIN_NET), '双人成行');
      expect(within(row).getByText('管理员锁定')).toBeInTheDocument();
      expect(within(row).getByTestId('lock-note-双人成行').textContent).toContain('由管理员「小明」锁定');
      expect(within(row).getByRole('button', { name: '解锁隧道：双人成行' })).toBeInTheDocument();
      expect(within(row).queryByRole('button', { name: /锁定：/ })).toBeNull();
      expect(within(row).queryByText('在线')).toBeNull();
    });
    await user.click(within(card(ADMIN_NET)).getByRole('button', { name: '解锁隧道：双人成行' }));
    dlg = alertDialog();
    await user.click(within(dlg).getByRole('button', { name: '解除锁定' }));
    await waitFor(() => expect(within(tunnelRow(card(ADMIN_NET), '双人成行')).getByText('在线')).toBeInTheDocument());
  }, 30000);

  it('访客视角：无添加隧道入口；自有访客保留隧道仅可删除（无启用/编辑/锁定）', async () => {
    const user = await renderApp();
    const guest = card(GUEST_NET);
    expect(within(guest).getByTestId('guest-no-tunnel').textContent).toContain('访客不能创建隧道');
    expect(within(guest).queryByRole('button', { name: '添加隧道' })).toBeNull();
    // 他人隧道只读
    const hostTunnel = tunnelRow(guest, '星露谷物语 · 合作农场');
    expect(within(hostTunnel).queryByRole('button')).toBeNull();
    expect(within(hostTunnel).queryByRole('switch')).toBeNull();
    expect(within(hostTunnel).getByTestId('tunnel-readonly-星露谷物语 · 合作农场').textContent).toContain('只读（所有者：小周）');
    // 自己的访客保留隧道：只有删除
    const retained = tunnelRow(guest, '我曾经的小屋');
    expect(within(retained).getByText('访客保留')).toBeInTheDocument();
    expect(within(retained).getByTestId('retained-note-我曾经的小屋').textContent).toContain('仅可删除');
    expect(within(retained).queryByRole('switch')).toBeNull();
    expect(within(retained).queryByRole('button', { name: /编辑隧道|锁定|解锁/ })).toBeNull();
    expect(within(retained).getByRole('button', { name: '删除隧道：我曾经的小屋' }).textContent).toContain('删除');
    await user.click(within(retained).getByRole('button', { name: '删除隧道：我曾经的小屋' }));
    const dlg = alertDialog();
    expect(within(dlg).getByRole('heading', { name: '删除隧道「我曾经的小屋」？' })).toBeInTheDocument();
    expect(dlg.textContent).toContain('你在「小周的星露谷牧场」中的隧道');
    await user.click(within(dlg).getByRole('button', { name: '删除隧道' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    await waitFor(() => expect(within(card(GUEST_NET)).queryByTestId('tunnel-row-我曾经的小屋')).toBeNull());
    expect(within(card(GUEST_NET)).queryByRole('button', { name: '添加隧道' })).toBeNull();
  }, 25000);
});

describe('关闭行为、不再询问与托盘菜单状态', () => {
  it('默认“每次询问”：X 询问弹窗默认焦点“最小化到托盘”、键盘 Esc 可用；未勾选不记住；勾选后记住本次选择并直接按偏好处理', async () => {
    const user = await renderApp();
    await goSettings(user);

    // 默认偏好
    expect(screen.getByRole('radiogroup', { name: '关闭主窗口时' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: /^每次询问/ })).toBeChecked();
    expect(screen.getByRole('radio', { name: /^最小化到托盘/ })).not.toBeChecked();
    expect(screen.getByRole('radio', { name: /^直接退出/ })).not.toBeChecked();

    const preview = screen.getByRole('button', { name: /预览关闭询问弹窗/ });
    await user.click(preview);
    let dlg = await screen.findByRole('alertdialog');
    expect(within(dlg).getByRole('heading', { name: '关闭 Game Link？' })).toBeInTheDocument();
    expect(within(dlg).getByRole('button', { name: '最小化到托盘' })).toBeInTheDocument();
    expect(within(dlg).getByRole('button', { name: '关闭客户端' })).toBeInTheDocument();
    // 默认焦点“最小化到托盘”
    expect(within(dlg).getByRole('button', { name: '最小化到托盘' })).toHaveFocus();
    const remember = within(dlg).getByRole('checkbox', { name: /不再询问，记住我的选择/ });
    expect(remember).not.toBeChecked();
    expect(within(dlg).queryByRole('button', { name: '关闭对话框' })).toBeNull();

    // Esc = 最小化到托盘（安全默认），不记住
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已最小化到托盘，连接与隧道保持畅通/)).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: /^每次询问/ })).toBeChecked();

    // 第二次仍弹出询问框；勾选“不再询问”并选择“关闭客户端”→ 记住为直接退出
    await user.click(screen.getByRole('button', { name: /预览关闭询问弹窗/ }));
    dlg = await screen.findByRole('alertdialog');
    const remember2 = within(dlg).getByRole('checkbox', { name: /不再询问，记住我的选择/ });
    expect(remember2).not.toBeChecked();
    await user.click(remember2);
    expect(remember2).toBeChecked();
    await user.click(within(dlg).getByRole('button', { name: '关闭客户端' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已退出 Game Link，下次将直接退出/)).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('radio', { name: /^直接退出/ })).toBeChecked());

    // 现在 X 不再弹窗，直接按“直接退出”处理
    await user.click(screen.getByRole('button', { name: /预览关闭询问弹窗/ }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(await screen.findByText(/已按偏好关闭客户端/)).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: /^直接退出/ })).toBeChecked();

    // 重新挂载 App（保留桥接持久化偏好）后偏好仍然生效
    cleanup();
    render(<App />);
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    const user2 = userEvent.setup();
    await goSettings(user2);
    await waitFor(() => expect(screen.getByRole('radio', { name: /^直接退出/ })).toBeChecked());
  }, 35000);

  it('设置关闭偏好为“最小化到托盘/直接退出/每次询问”并持久化；勾选不再询问时记住本次选择（最小化到托盘）', async () => {
    const user = await renderApp();
    await goSettings(user);

    // 直接选择“最小化到托盘”
    await user.click(screen.getByRole('radio', { name: /^最小化到托盘/ }));
    expect(await screen.findByText(/关闭主窗口时：最小化到托盘（已保存到本机偏好）/)).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: /^最小化到托盘/ })).toBeChecked();
    await user.click(screen.getByRole('button', { name: /预览关闭询问弹窗/ }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(await screen.findByText(/已按偏好最小化到托盘/)).toBeInTheDocument();

    // 改回“每次询问”，再通过弹窗勾选“不再询问”并选择“最小化到托盘”→ 偏好变为 tray
    await user.click(screen.getByRole('radio', { name: /^每次询问/ }));
    await waitFor(() => expect(screen.getByRole('radio', { name: /^每次询问/ })).toBeChecked());
    await user.click(screen.getByRole('button', { name: /预览关闭询问弹窗/ }));
    const dlg = await screen.findByRole('alertdialog');
    // 每次打开弹窗复选框都重置为未勾选
    const remember = within(dlg).getByRole('checkbox', { name: /不再询问/ });
    expect(remember).not.toBeChecked();
    const minButton = within(dlg).getByRole('button', { name: '最小化到托盘' });
    expect(minButton).toHaveFocus();
    await user.click(remember);
    await user.click(minButton);
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已最小化到托盘，下次将直接最小化/)).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('radio', { name: /^最小化到托盘/ })).toBeChecked());
    // 再次 X → 不再弹窗，直接最小化到托盘
    await user.click(screen.getByRole('button', { name: /预览关闭询问弹窗/ }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
  }, 30000);

  it('托盘菜单状态：初始显示“关闭所有隧道”；批量停用后变为“开启所有隧道”；执行后再次恢复“关闭所有隧道”', async () => {
    const user = await renderApp();
    await goSettings(user);
    const preview = screen.getByTestId('tray-menu-preview');
    expect(within(preview).getByTestId('tray-menu-show')).toHaveTextContent('显示主窗口');
    expect(within(preview).getByTestId('tray-menu-exit')).toHaveTextContent('退出 Game Link');
    let toggleItem = within(preview).getByTestId('tray-menu-toggle');
    expect(toggleItem).toHaveTextContent('关闭所有隧道');
    expect(toggleItem).toHaveAttribute('data-disabled', 'false');
    expect(within(preview).getByRole('button', { name: '模拟点击：关闭所有隧道' })).toBeEnabled();

    await user.click(within(preview).getByRole('button', { name: '模拟点击：关闭所有隧道' }));
    expect(await screen.findByText(/已关闭所有隧道：停用 4 条自有隧道，跳过 2 条/)).toBeInTheDocument();
    await waitFor(() => expect(within(preview).getByTestId('tray-menu-toggle')).toHaveTextContent('开启所有隧道'));
    toggleItem = within(preview).getByTestId('tray-menu-toggle');
    expect(toggleItem).toHaveAttribute('data-disabled', 'false');
    expect(within(preview).getByRole('button', { name: '模拟点击：开启所有隧道' })).toBeEnabled();

    await user.click(within(preview).getByRole('button', { name: '模拟点击：开启所有隧道' }));
    expect(await screen.findByText(/已开启所有隧道：启用 6 条/)).toBeInTheDocument();
    await waitFor(() => expect(within(preview).getByTestId('tray-menu-toggle')).toHaveTextContent('关闭所有隧道'));

    // 状态变化同步反映到网络卡片：所有自有非保留隧道恢复启用；访客保留隧道仍停用
    await goNetworks(user);
    expect(within(card(HOST_NET)).getByRole('switch', { name: '启用或停用隧道「基岩版 · 联机大厅」' })).toHaveAttribute('aria-checked', 'true');
    expect(within(card(ADMIN_NET)).getByRole('switch', { name: '启用或停用隧道「本地联机测试」' })).toHaveAttribute('aria-checked', 'true');
    expect(within(card(PLAYER_NET)).getByRole('switch', { name: '启用或停用隧道「我的世界小服」' })).toHaveAttribute('aria-checked', 'true');
    expect(within(card(GUEST_NET)).getByText('访客保留')).toBeInTheDocument();
    expect(within(tunnelRow(card(GUEST_NET), '我曾经的小屋')).queryByRole('switch')).toBeNull();
  }, 30000);
});

describe('创建网络与导入邀请码（GLI2 / 旧版拒绝 / 加入为访客）', () => {
  it('导入演示邀请码：新成员一律为访客并展示对应角色与可用操作；旧版 GLI1 被明确拒绝', async () => {
    const user = await renderApp();
    await user.click(screen.getByRole('button', { name: '导入邀请码' }));
    let dlg = screen.getByRole('dialog');
    expect(within(dlg).getByText(/旧版 GLI1 邀请码不兼容 v0\.2\.7/)).toBeInTheDocument();
    const box = within(dlg).getByLabelText(/邀请码（GLI2/);
    await user.type(box, 'GLI1-abcdefghijk');
    await user.click(within(dlg).getByRole('button', { name: '加入网络' }));
    expect(await within(dlg).findByText(/旧版邀请码（GLI1）不兼容 v0\.2\.7/)).toBeInTheDocument();
    expect(dlg.textContent).toContain('加入一律为访客');

    await user.clear(box);
    await user.click(within(dlg).getByRole('button', { name: /填入演示邀请码/ }));
    expect((box as HTMLTextAreaElement).value).toBe('GLI2-demo-wanglao-forest-0001');
    await user.click(within(dlg).getByRole('button', { name: '加入网络' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/已加入「老王的森林小屋」，你的身份为访客/)).toBeInTheDocument();
    const joined = card('老王的森林小屋');
    expect(joined).toHaveAttribute('data-role', '4');
    expect(within(joined).getByText('我的角色：访客')).toBeInTheDocument();
    // 新加入网络：访客无邀请码入口、无添加隧道入口
    await openTab(user, joined, /邀请码/);
    expect(within(joined).getByTestId('guest-no-invite')).toBeInTheDocument();
    await openTab(user, joined, /隧道/);
    expect(within(joined).getByTestId('guest-no-tunnel')).toBeInTheDocument();
  }, 25000);

  it('创建网络：选择中继服务器与首枚邀请码时长（1/3/7 日/长期），创建后显示为房主网络', async () => {
    const user = await renderApp();
    await user.click(screen.getByRole('button', { name: '创建网络' }));
    const dlg = screen.getByRole('dialog');
    expect(within(dlg).getByRole('heading', { name: '创建网络' })).toBeInTheDocument();
    await user.type(within(dlg).getByLabelText('网络名称'), '周日联机室');
    const ttlGroup = within(dlg).getByRole('radiogroup', { name: '首枚邀请码时长' });
    expect(within(ttlGroup).getAllByRole('radio').map((r) => r.textContent)).toEqual(['1 日', '3 日', '7 日', '长期']);
    await user.click(within(ttlGroup).getByRole('radio', { name: '3 日' }));
    await user.click(within(dlg).getByRole('button', { name: '创建网络' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(await screen.findByText(/网络「周日联机室」已创建，首枚邀请码已生成/)).toBeInTheDocument();
    const created = card('周日联机室');
    expect(created).toHaveAttribute('data-role', '1');
    expect(within(created).getByText('我的角色：房主')).toBeInTheDocument();
    await openTab(user, created, /邀请码/);
    expect(within(created).getByTestId('own-invite-code').textContent).toMatch(/^GLI2-demo-/);
    expect(within(created).getByTestId('own-invite-expiry').textContent).toContain('时长 3 日');
  }, 25000);
});
