import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { bridge } from '../api';

const ZBASE = 'ybndrfg8ejkmcpqxot1uwisza345h769';
const VALID_HOST_KEY = `glhost_${`n${ZBASE.repeat(2)}`.slice(0, 52)}`;

function card(name: string, role: 'host' | 'member'): HTMLElement {
  const el = document.querySelector(`[data-testid="network-card-${name}"][data-role="${role}"]`);
  if (!el) throw new Error(`未找到网络卡片 ${name}/${role}`);
  return el as HTMLElement;
}

function lastToast(): HTMLElement {
  const all = screen.queryAllByTestId('toast');
  const last = all[all.length - 1];
  if (!last) throw new Error('当前没有 toast');
  return last;
}

async function renderApp() {
  const user = userEvent.setup();
  render(<App />);
  await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
  return user;
}

function nav(): HTMLElement {
  return screen.getByRole('navigation', { name: '主导航' });
}

beforeEach(async () => {
  await bridge.resetDemoData();
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('Game Link 桌面界面（TS Mock 适配器）', () => {
  it('首屏渲染侧边栏、概览、房主/成员网络卡片，并可切换四个页面', async () => {
    const user = await renderApp();

    const navEl = nav();
    expect(within(navEl).getByRole('button', { name: /网络 \/ 隧道/ })).toHaveAttribute('aria-current', 'page');
    expect(within(navEl).getByRole('button', { name: /日志/ })).toBeInTheDocument();
    expect(within(navEl).getByRole('button', { name: '设置' })).toBeInTheDocument();
    expect(within(navEl).getByRole('button', { name: '关于' })).toBeInTheDocument();
    expect(screen.getByText('演示模式', { selector: '.mode-card__title' })).toBeInTheDocument();
    expect(screen.getByRole('note')).toHaveTextContent('当前界面使用本地模拟数据');

    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual([
      '周末开黑',
      '独立游戏测试间',
      '阿哲的泰拉瑞亚小屋',
    ]);

    // 房主卡片：名称、服务器、状态开关、端口映射、邀请码与成员。
    const host = card('周末开黑', 'host');
    expect(within(host).getByText('房主')).toBeInTheDocument();
    expect(within(host).getByText('relay.example.com:443')).toBeInTheDocument();
    expect(within(host).getByText('示例中继 · 主节点（演示）')).toBeInTheDocument();
    const hostSwitch = within(host).getByRole('switch', { name: '开启或停止网络「周末开黑」' });
    expect(hostSwitch).toHaveAttribute('aria-checked', 'true');
    expect(within(host).getByText('运行中')).toBeInTheDocument();

    const mcRow = within(host).getByTestId('service-row-Minecraft 生存服');
    expect(mcRow).toHaveTextContent('TCP');
    expect(mcRow).toHaveTextContent('127.0.0.1:25565');
    expect(mcRow).toHaveTextContent('对外:25565');
    const webRow = within(host).getByTestId('service-row-网页地图 · Dynmap');
    expect(webRow).toHaveTextContent('127.0.0.1:8080');
    expect(webRow).toHaveTextContent('对外:18080');
    expect(within(host).getByTestId('service-row-基岩版 · 联机大厅')).toHaveTextContent('UDP');

    expect(within(host).getByText('第 3 版')).toBeInTheDocument();
    expect(within(host).getByRole('radiogroup', { name: '邀请码有效期' })).toBeInTheDocument();
    expect(within(host).getByRole('radio', { name: '7 日' })).toHaveAttribute('aria-checked', 'true');
    expect(within(host).getByTestId('invite-code').textContent).toMatch(/^GLI1-[a-z0-9]{5}-/);
    expect(within(host).getByTestId('invite-expiry').textContent).toMatch(/^有效期至 \d{4}-\d{2}-\d{2} \d{2}:\d{2} · 剩余 /);
    expect(within(host).getByRole('button', { name: '复制邀请码' })).toBeInTheDocument();
    expect(within(host).getByRole('button', { name: '更换邀请码' })).toBeInTheDocument();

    expect(within(host).getByTestId('member-row-小樱的电脑')).toHaveTextContent('在线');
    expect(within(host).getByTestId('member-row-阿哲的笔记本')).toHaveTextContent('在线');
    expect(within(host).getByTestId('member-row-周末访客')).toHaveTextContent('离线');
    expect(within(host).getByRole('button', { name: '移出成员「周末访客」' })).toBeInTheDocument();

    // 已停止的房主网络与空成员/映射状态。
    const stopped = card('独立游戏测试间', 'host');
    expect(within(stopped).getByRole('switch', { name: '开启或停止网络「独立游戏测试间」' })).toHaveAttribute('aria-checked', 'false');
    expect(within(stopped).getByText('已停止')).toBeInTheDocument();
    expect(within(stopped).getByText('还没有成员加入')).toBeInTheDocument();
    expect(within(stopped).getByRole('radio', { name: '3 日' })).toHaveAttribute('aria-checked', 'true');

    // 成员卡片：自动生成的连接地址。
    const member = card('阿哲的泰拉瑞亚小屋', 'member');
    expect(within(member).getByText('成员')).toBeInTheDocument();
    expect(within(member).getByText('已由邀请码自动配置')).toBeInTheDocument();
    expect(within(member).getByRole('button', { name: '复制「泰拉瑞亚 · 开荒局」的连接地址 127.77.10.3:7777' })).toBeInTheDocument();
    expect(within(member).getByRole('button', { name: '复制「求生之路 2 · 四人合作」的连接地址 127.77.10.3:27015' })).toBeInTheDocument();
    expect(within(member).queryByRole('button', { name: /添加服务/ })).not.toBeInTheDocument();

    // 筛选按钮。
    await user.click(screen.getByRole('button', { name: /^我加入的/ }));
    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['阿哲的泰拉瑞亚小屋']);
    await user.click(screen.getByRole('button', { name: /^我创建的/ }));
    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['周末开黑', '独立游戏测试间']);
    await user.click(screen.getByRole('button', { name: /^全部/ }));
    expect(screen.getAllByRole('heading', { level: 3 })).toHaveLength(3);

    // 日志页。
    await user.click(within(navEl).getByRole('button', { name: /日志/ }));
    expect(await screen.findByRole('heading', { name: '运行日志', level: 1 })).toBeInTheDocument();
    expect(document.querySelectorAll('.log-row')).toHaveLength(12);
    expect(screen.getByText('共 12 条 · 最新在前')).toBeInTheDocument();

    // 设置页：服务器、建房密钥掩码与固定指纹提示。
    await user.click(within(navEl).getByRole('button', { name: '设置' }));
    expect(await screen.findByRole('heading', { name: '设置', level: 1 })).toBeInTheDocument();
    expect(screen.getByText('示例中继 · 主节点（演示）')).toBeInTheDocument();
    expect(screen.getByText('relay.example.com:443')).toBeInTheDocument();
    expect(screen.getAllByText(/^glhost_•{12}[a-z0-9]{4}$/)).toHaveLength(2);
    expect(screen.getAllByText(/^已固定指纹/)).toHaveLength(2);
    expect(screen.getByLabelText('设备名称')).toHaveValue('我的电脑');

    // 关于页。
    await user.click(within(navEl).getByRole('button', { name: '关于' }));
    expect(await screen.findByRole('heading', { name: '关于', level: 1 })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '它是如何工作的' })).toBeInTheDocument();
    expect(screen.getByText('凭据只留本机')).toBeInTheDocument();
    expect(screen.getByText('浏览器预览（Mock 适配器）')).toBeInTheDocument();
  });

  it('创建网络：空名称内联报错，填写后可创建并生成长期邀请码，回到列表自动定位到新卡片', async () => {
    const user = await renderApp();

    await user.click(screen.getByRole('button', { name: '创建网络' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '创建网络' })).toBeInTheDocument();
    expect(document.activeElement).toBe(within(dialog).getByLabelText('网络名称'));

    await user.click(within(dialog).getByRole('button', { name: '创建网络' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('请输入网络名称。');

    const nameInput = within(dialog).getByLabelText('网络名称');
    await user.type(nameInput, '深夜开黑局');
    expect(within(dialog).getByText('15/96 字节')).toBeInTheDocument();
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('radio', { name: '长期' }));
    expect(within(dialog).getByRole('radio', { name: '长期' })).toHaveAttribute('aria-checked', 'true');
    expect(within(dialog).getByText('直到手动更换')).toBeInTheDocument();

    // 服务器下拉应包含已保存的两台中继。
    const select = within(dialog).getByLabelText('中继服务器');
    expect(within(select).getAllByRole('option')).toHaveLength(2);

    await user.click(within(dialog).getByRole('button', { name: '创建网络' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    const heading = await screen.findByRole('heading', { name: '深夜开黑局', level: 3 });
    const created = heading.closest('article')!;
    expect(within(created).getByText('房主')).toBeInTheDocument();
    expect(within(created).getByText('第 1 版')).toBeInTheDocument();
    expect(within(created).getByRole('radio', { name: '长期' })).toHaveAttribute('aria-checked', 'true');
    expect(within(created).getByTestId('invite-expiry')).toHaveTextContent('长期有效 · 直到手动更换');
    expect(within(created).getByText('127.77.10.4')).toBeInTheDocument();
    expect(within(created).getByText('还没有端口映射')).toBeInTheDocument();
    expect(within(created).getByText('还没有成员加入')).toBeInTheDocument();
    expect(within(created).getByRole('switch', { name: '开启或停止网络「深夜开黑局」' })).toHaveAttribute('aria-checked', 'true');
    expect(lastToast()).toHaveTextContent('网络「深夜开黑局」已创建并开启，邀请码已生成');
    expect(screen.getAllByRole('heading', { level: 3 })).toHaveLength(4);
  });

  it('添加端口映射：重复对外端口内联提示，切换 UDP 后允许同端口并成功添加', async () => {
    const user = await renderApp();
    const host = card('周末开黑', 'host');

    await user.click(within(host).getByRole('button', { name: '添加服务' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '添加端口映射' })).toBeInTheDocument();
    expect(within(dialog).getByRole('radio', { name: /^TCP/ })).toHaveAttribute('aria-checked', 'true');

    // 空提交：名称、本地端口、对外端口全部内联报错。
    await user.click(within(dialog).getByRole('button', { name: '添加映射' }));
    expect(within(dialog).getAllByRole('alert').map((e) => e.textContent)).toEqual([
      '请输入服务名称。',
      '请输入本地目标端口。',
      '请输入对外端口。',
    ]);

    await user.type(within(dialog).getByLabelText('服务名称'), '模组服');
    await user.type(within(dialog).getByLabelText('本地目标端口'), '25566');
    await user.click(within(dialog).getByText('同本地端口'));
    expect(within(dialog).getByLabelText('对外端口')).toHaveValue('25566');
    await user.clear(within(dialog).getByLabelText('对外端口'));
    await user.type(within(dialog).getByLabelText('对外端口'), '25565');

    await user.click(within(dialog).getByRole('button', { name: '添加映射' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent(
      '对外端口 25565 已被「Minecraft 生存服」占用（TCP），请更换对外端口。',
    );
    expect(within(dialog).getByLabelText('对外端口')).toHaveAttribute('aria-invalid', 'true');

    // 切换为 UDP 后，同一对外端口不再冲突。
    await user.click(within(dialog).getByRole('radio', { name: /^UDP/ }));
    expect(within(dialog).getByRole('radio', { name: /^UDP/ })).toHaveAttribute('aria-checked', 'true');
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '添加映射' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    const updated = card('周末开黑', 'host');
    const row = within(updated).getByTestId('service-row-模组服');
    expect(row).toHaveTextContent('UDP');
    expect(row).toHaveTextContent('127.0.0.1:25566');
    expect(row).toHaveTextContent('对外:25565');
    expect(within(updated).getByText('端口映射')).toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已添加端口映射 UDP :25565「模组服」');
  });

  it('邀请码有效期切换与更换均需确认；复制邀请码；踢出成员有提示且不改变邀请码', async () => {
    const user = await renderApp();
    let host = card('周末开黑', 'host');
    const originalCode = within(host).getByTestId('invite-code').textContent!;

    // 切换有效期：先取消，不产生任何变化。
    await user.click(within(host).getByRole('radio', { name: '1 日' }));
    let dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '更换邀请码有效期？' })).toBeInTheDocument();
    expect(within(dialog).getByText(/将把「周末开黑」的邀请码有效期改为/)).toBeInTheDocument();
    expect(within(dialog).getByText(/当前邀请码会立即失效/)).toBeInTheDocument();
    expect(document.activeElement).toBe(within(dialog).getByRole('button', { name: '取消' }));
    await user.click(within(dialog).getByRole('button', { name: '取消' }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(within(host).getByRole('radio', { name: '7 日' })).toHaveAttribute('aria-checked', 'true');
    expect(within(host).getByTestId('invite-code').textContent).toBe(originalCode);

    // 确认切换为 1 日：生成新邀请码，版本 +1，有效期改为约 24 小时。
    await user.click(within(host).getByRole('radio', { name: '1 日' }));
    dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: '生成新邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    host = card('周末开黑', 'host');
    const codeAfterTtl = within(host).getByTestId('invite-code').textContent!;
    expect(codeAfterTtl).not.toBe(originalCode);
    expect(codeAfterTtl).toMatch(/^GLI1-/);
    expect(within(host).getByRole('radio', { name: '1 日' })).toHaveAttribute('aria-checked', 'true');
    expect(within(host).getByText('第 4 版')).toBeInTheDocument();
    expect(within(host).getByTestId('invite-expiry')).toHaveTextContent(/剩余 23 小时/);
    expect(lastToast()).toHaveTextContent('邀请码有效期已改为「1 日」，新邀请码已生效');

    // 点击“更换”：确认框说明旧邀请码立即失效、已加入成员不受影响。
    await user.click(within(host).getByRole('button', { name: '更换邀请码' }));
    dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '更换邀请码？' })).toBeInTheDocument();
    expect(within(dialog).getByText(/已经加入的成员不受影响/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '更换邀请码' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    host = card('周末开黑', 'host');
    const codeAfterRotate = within(host).getByTestId('invite-code').textContent!;
    expect(codeAfterRotate).not.toBe(codeAfterTtl);
    expect(within(host).getByText('第 5 版')).toBeInTheDocument();
    expect(within(host).getByRole('radio', { name: '1 日' })).toHaveAttribute('aria-checked', 'true');
    expect(lastToast()).toHaveTextContent('邀请码已更换，旧邀请码已失效');

    // 复制邀请码：调用剪贴板并给出“已复制”反馈与 toast。
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    await user.click(within(host).getByRole('button', { name: '复制邀请码' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(codeAfterRotate));
    expect(within(host).getByRole('button', { name: '复制邀请码' })).toHaveTextContent('已复制');
    expect(lastToast()).toHaveTextContent('邀请码已复制，快发给好友吧');

    // 踢人确认框：写明只吊销该设备、邀请码仍有效。
    await user.click(within(host).getByRole('button', { name: '移出成员「周末访客」' }));
    dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '移出成员「周末访客」？' })).toBeInTheDocument();
    expect(within(dialog).getByText(/对方将立即断开与本网络的连接/)).toBeInTheDocument();
    expect(within(dialog).getByText(/邀请码不会因此失效/)).toBeInTheDocument();
    expect(document.activeElement).toBe(within(dialog).getByRole('button', { name: '取消' }));
    await user.click(within(dialog).getByRole('button', { name: '移出成员' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());

    host = card('周末开黑', 'host');
    expect(within(host).queryByTestId('member-row-周末访客')).not.toBeInTheDocument();
    expect(within(host).getByTestId('member-row-小樱的电脑')).toBeInTheDocument();
    expect(within(host).getByText('2/2 在线')).toBeInTheDocument();
    expect(within(host).getByTestId('invite-code').textContent).toBe(codeAfterRotate);
    expect(lastToast()).toHaveTextContent('已将「周末访客」移出网络，邀请码仍然有效');
  });

  it('导入邀请码：格式错误内联提示、演示邀请导入后自动生成连接地址并防重复导入', async () => {
    const user = await renderApp();

    await user.click(screen.getByRole('button', { name: '导入邀请码' }));
    let dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '导入邀请码' })).toBeInTheDocument();
    expect(document.activeElement).toBe(within(dialog).getByLabelText('邀请码'));

    await user.click(within(dialog).getByRole('button', { name: '导入并配置连接' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('请粘贴邀请码。');

    await user.type(within(dialog).getByLabelText('邀请码'), 'not-an-invite');
    await user.click(within(dialog).getByRole('button', { name: '导入并配置连接' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('邀请码格式不正确，请确认已完整复制。');

    // 一键填入演示邀请并导入。
    expect(within(dialog).getByText(/老王的森林小屋/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '填入演示邀请码' }));
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();
    expect((within(dialog).getByLabelText('邀请码') as HTMLTextAreaElement).value).toMatch(/^GLI1-/);
    await user.click(within(dialog).getByRole('button', { name: '导入并配置连接' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    const imported = card('老王的森林小屋', 'member');
    expect(within(imported).getByText('成员')).toBeInTheDocument();
    expect(within(imported).getByText('198.51.100.88:443')).toBeInTheDocument();
    expect(within(imported).getByRole('button', { name: '复制「英灵神殿 · 开荒局」的连接地址 127.77.10.4:2456' })).toBeInTheDocument();
    expect(within(imported).getByRole('button', { name: '复制「异星工厂 · 自动化车间」的连接地址 127.77.10.4:34197' })).toBeInTheDocument();
    expect(within(imported).getByText('已由邀请码自动配置')).toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已导入邀请码，并为「老王的森林小屋」自动配置了 2 个连接地址');

    // 再次打开：演示提示切换到下一枚未加入的邀请；导入自己的房主邀请码会被明确拒绝。
    await user.click(screen.getByRole('button', { name: '导入邀请码' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/小周的星露谷牧场/)).toBeInTheDocument();

    const hostCode = within(card('周末开黑', 'host')).getByTestId('invite-code').textContent!.trim();
    const textarea = within(dialog).getByLabelText('邀请码');
    await user.click(textarea);
    await user.paste(hostCode);
    await user.click(within(dialog).getByRole('button', { name: '导入并配置连接' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      '这是你作为房主创建的网络「周末开黑」，无需导入自己的邀请码。',
    );

    // 导入第二枚演示邀请后，提示全部已加入。
    await user.click(within(dialog).getByRole('button', { name: '填入演示邀请码' }));
    await user.click(within(dialog).getByRole('button', { name: '导入并配置连接' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(card('小周的星露谷牧场', 'member')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '导入邀请码' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/内置示例邀请都已加入过/)).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: '填入演示邀请码' })).not.toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('启停网络：房主停止后成员离线，重新开启恢复运行；成员网络开关同样生效', async () => {
    const user = await renderApp();
    const host = card('周末开黑', 'host');
    const sw = within(host).getByRole('switch', { name: '开启或停止网络「周末开黑」' });

    // 在线时可调整邀请码有效期/更换。
    expect(within(host).getByRole('radio', { name: '7 日' })).toBeEnabled();
    expect(within(host).getByRole('button', { name: '更换邀请码' })).toBeEnabled();

    await user.click(sw);
    await waitFor(() => expect(host).toHaveAttribute('data-status', 'stopped'));
    expect(within(host).getByText('已停止')).toBeInTheDocument();
    expect(within(host).getByRole('switch', { name: '开启或停止网络「周末开黑」' })).toHaveAttribute('aria-checked', 'false');
    expect(within(host).getByTestId('member-row-小樱的电脑')).toHaveTextContent('离线');
    expect(within(host).getByText('0/3 在线')).toBeInTheDocument();
    // 离线时仍可复制当前邀请码，但更换邀请码/调整有效期需先开启网络（与真实核心保持一致）。
    expect(within(host).getByRole('button', { name: '复制邀请码' })).toBeEnabled();
    expect(within(host).getByRole('radio', { name: '7 日' })).toBeDisabled();
    expect(within(host).getByRole('button', { name: '更换邀请码' })).toBeDisabled();
    expect(within(host).getByText(/网络当前未在线/)).toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已停止「周末开黑」，房间已关闭');

    await user.click(within(host).getByRole('switch', { name: '开启或停止网络「周末开黑」' }));
    await waitFor(() => expect(host).toHaveAttribute('data-status', 'running'));
    expect(within(host).getByRole('switch', { name: '开启或停止网络「周末开黑」' })).toHaveAttribute('aria-checked', 'true');
    expect(within(host).getByText('运行中')).toBeInTheDocument();
    expect(within(host).getByRole('radio', { name: '7 日' })).toBeEnabled();
    expect(within(host).getByRole('button', { name: '更换邀请码' })).toBeEnabled();
    expect(lastToast()).toHaveTextContent('已开启「周末开黑」，房间在线');

    const member = card('阿哲的泰拉瑞亚小屋', 'member');
    await user.click(within(member).getByRole('switch', { name: '开启或停止网络「阿哲的泰拉瑞亚小屋」' }));
    await waitFor(() => expect(member).toHaveAttribute('data-status', 'stopped'));
    expect(within(member).getByText(/回环转发处于暂停状态/)).toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已停止「阿哲的泰拉瑞亚小屋」，回环转发已关闭');
  });

  it('设置：服务器地址与建房密钥校验、保存与编辑、设备名称、重置演示数据', async () => {
    const user = await renderApp();
    await user.click(within(nav()).getByRole('button', { name: '设置' }));
    await screen.findByRole('heading', { name: '设置', level: 1 });

    // 添加服务器：空提交 → 两个字段报错。
    await user.click(screen.getByRole('button', { name: '添加服务器' }));
    let dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '添加中继服务器' })).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '保存服务器' }));
    expect(within(dialog).getAllByRole('alert').map((e) => e.textContent)).toEqual([
      '请输入服务器地址。',
      '请输入建房密钥。',
    ]);

    // 协议前缀被拒绝；建房密钥只允许掩码显示。
    await user.type(within(dialog).getByLabelText('服务器地址'), 'https://relay2.example.com');
    const keyInput = within(dialog).getByLabelText('建房密钥');
    expect(keyInput).toHaveAttribute('type', 'password');
    await user.type(keyInput, VALID_HOST_KEY);
    expect(keyInput).toHaveAttribute('type', 'password');
    expect(within(dialog).getByRole('button', { name: '显示建房密钥' })).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '显示建房密钥' }));
    expect(within(dialog).getByLabelText('建房密钥')).toHaveAttribute('type', 'text');

    await user.click(within(dialog).getByRole('button', { name: '保存服务器' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('无需填写 https:// 等前缀');

    // 修正地址，填写备注并保存。
    await user.clear(within(dialog).getByLabelText('服务器地址'));
    await user.type(within(dialog).getByLabelText('服务器地址'), 'relay2.example.com');
    await user.type(within(dialog).getByLabelText(/备注名称/), '备用节点 · 演示');
    await user.click(within(dialog).getByRole('button', { name: '保存服务器' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    const newRow = screen.getByTestId('server-row-relay2.example.com:443');
    expect(newRow).toHaveTextContent('备用节点 · 演示');
    expect(newRow).toHaveTextContent('尚未固定指纹 · 首次连接前需核对');
    expect(within(newRow).getByText(`glhost_${'•'.repeat(12)}${VALID_HOST_KEY.slice(-4)}`)).toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已添加中继服务器 relay2.example.com:443');

    // TOFU：探测指纹 → 展示完整 SHA-256 指纹供核对 → 取消后保留待确认状态 → 再次打开并确认固定。
    await user.click(within(newRow).getByRole('button', { name: '验证服务器 relay2.example.com:443 的证书指纹' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '确认服务器指纹' })).toBeInTheDocument();
    expect(within(dialog).getByText(/为什么要核对指纹/)).toBeInTheDocument();
    const fullFingerprint = within(dialog).getByTestId('fingerprint-value').textContent!;
    expect(fullFingerprint).toMatch(/^([0-9a-f]{2}:){31}[0-9a-f]{2}$/);
    expect(document.activeElement).toBe(within(dialog).getByRole('button', { name: '取消' }));
    await user.click(within(dialog).getByRole('button', { name: '取消' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    const pendingRow = screen.getByTestId('server-row-relay2.example.com:443');
    expect(pendingRow).toHaveTextContent('待确认指纹');
    expect(pendingRow).not.toHaveTextContent('已固定指纹');

    // 再次点击“验证指纹”：直接展示已探测的待确认指纹（不重新探测），确认后固定。
    await user.click(within(pendingRow).getByRole('button', { name: '验证服务器 relay2.example.com:443 的证书指纹' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('fingerprint-value')).toHaveTextContent(fullFingerprint);
    await user.click(within(dialog).getByRole('button', { name: '确认并固定指纹' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const pinnedRow = screen.getByTestId('server-row-relay2.example.com:443');
    expect(pinnedRow).toHaveTextContent('已固定指纹');
    expect(pinnedRow).not.toHaveTextContent('尚未固定指纹');
    expect(pinnedRow).not.toHaveTextContent('待确认指纹');
    expect(within(pinnedRow).queryByRole('button', { name: /验证服务器/ })).not.toBeInTheDocument();
    expect(lastToast()).toHaveTextContent('已固定服务器 relay2.example.com:443 的证书指纹');

    // 被网络使用的服务器：地址锁定，删除按钮禁用；备注可改。
    const primaryRow = screen.getByTestId('server-row-relay.example.com:443');
    expect(within(primaryRow).getByRole('button', { name: '删除服务器 relay.example.com:443' })).toBeDisabled();
    expect(primaryRow).toHaveTextContent('1 个网络使用中');
    await user.click(within(primaryRow).getByRole('button', { name: '编辑服务器 relay.example.com:443' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '编辑中继服务器' })).toBeInTheDocument();
    expect(within(dialog).getByLabelText('服务器地址')).toBeDisabled();
    expect(within(dialog).getByText(/该服务器正被 1 个网络使用，地址不可修改/)).toBeInTheDocument();
    await user.clear(within(dialog).getByLabelText(/备注名称/));
    await user.type(within(dialog).getByLabelText(/备注名称/), '示例中继 · 主节点');
    await user.click(within(dialog).getByRole('button', { name: '保存修改' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByTestId('server-row-relay.example.com:443')).toHaveTextContent('示例中继 · 主节点');

    // 删除未使用的新服务器。
    await user.click(screen.getByRole('button', { name: '删除服务器 relay2.example.com:443' }));
    dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '删除服务器「备用节点 · 演示」？' })).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '删除服务器' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(screen.queryByTestId('server-row-relay2.example.com:443')).not.toBeInTheDocument();
    expect(screen.getAllByTestId(/^server-row-/)).toHaveLength(2);

    // 设备名称：空值报错，保存后 toast 并保持新值。
    const deviceInput = screen.getByLabelText('设备名称');
    await user.clear(deviceInput);
    await user.type(deviceInput, '   ');
    await user.click(screen.getByRole('button', { name: '保存' }));
    expect(screen.getByRole('alert')).toHaveTextContent('请输入设备名称。');
    await user.clear(deviceInput);
    await user.type(deviceInput, '小樱的飞行堡垒');
    await user.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => expect(screen.getByLabelText('设备名称')).toHaveValue('小樱的飞行堡垒'));
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled();
    expect(lastToast()).toHaveTextContent('设备名称已更新');

    // 自动连接开关。
    const autoSwitch = screen.getByRole('switch', { name: '启动时自动连接已启用的网络' });
    expect(autoSwitch).toHaveAttribute('aria-checked', 'true');
    await user.click(autoSwitch);
    await waitFor(() => expect(screen.getByRole('switch', { name: '启动时自动连接已启用的网络' })).toHaveAttribute('aria-checked', 'false'));
    expect(lastToast()).toHaveTextContent('已关闭：启动时不再自动连接网络');

    // 重置演示数据：恢复到初始示例，服务器名称与设备名称还原。
    await user.click(screen.getByRole('button', { name: '重置演示数据' }));
    dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '重置演示数据？' })).toBeInTheDocument();
    expect(document.activeElement).toBe(within(dialog).getByRole('button', { name: '取消' }));
    await user.click(within(dialog).getByRole('button', { name: '重置演示数据' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(await screen.findByText('示例中继 · 主节点（演示）')).toBeInTheDocument();
    expect(screen.getByLabelText('设备名称')).toHaveValue('我的电脑');
    expect(lastToast()).toHaveTextContent('演示数据已重置为初始状态');

    // 重置后回到网络页：初始 3 个网络。
    await user.click(within(nav()).getByRole('button', { name: /网络 \/ 隧道/ }));
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    expect(screen.getAllByRole('heading', { level: 3 })).toHaveLength(3);
  });

  it('未固定指纹的服务器：创建网络时提示并引导到设置，验证并固定指纹后可创建网络', async () => {
    const user = await renderApp();

    // 添加一台未固定指纹的新服务器。
    await user.click(within(nav()).getByRole('button', { name: '设置' }));
    await screen.findByRole('heading', { name: '设置', level: 1 });
    await user.click(screen.getByRole('button', { name: '添加服务器' }));
    let dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('服务器地址'), 'relay3.example.com');
    await user.type(within(dialog).getByLabelText('建房密钥'), VALID_HOST_KEY.replace('n', 'd'));
    await user.type(within(dialog).getByLabelText(/备注名称/), '待验证节点');
    await user.click(within(dialog).getByRole('button', { name: '保存服务器' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByTestId('server-row-relay3.example.com:443')).toHaveTextContent('尚未固定指纹');

    // 创建网络时选择该服务器：出现安全提示，提交被阻止并给出内联错误。
    await user.click(within(nav()).getByRole('button', { name: /网络 \/ 隧道/ }));
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    await user.click(screen.getByRole('button', { name: '创建网络' }));
    dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('网络名称'), '待验证服务器网络');
    await user.selectOptions(
      within(dialog).getByLabelText('中继服务器'),
      within(dialog).getByRole('option', { name: /relay3\.example\.com/ }),
    );
    expect(within(dialog).getByText('该服务器尚未固定证书指纹')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '创建网络' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent(
      '该服务器的证书指纹尚未确认，请先在「设置」中验证并固定服务器指纹。',
    );
    expect(screen.getAllByRole('heading', { level: 3 })).toHaveLength(3);

    // 按提示跳到设置，探测并确认指纹。
    await user.click(within(dialog).getByRole('button', { name: '前往设置验证指纹' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await screen.findByRole('heading', { name: '设置', level: 1 });
    const row = screen.getByTestId('server-row-relay3.example.com:443');
    await user.click(within(row).getByRole('button', { name: '验证服务器 relay3.example.com:443 的证书指纹' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('fingerprint-value').textContent).toMatch(/^([0-9a-f]{2}:){31}[0-9a-f]{2}$/);
    await user.click(within(dialog).getByRole('button', { name: '确认并固定指纹' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByTestId('server-row-relay3.example.com:443')).toHaveTextContent('已固定指纹');

    // 再次创建网络：安全提示消失，成功创建并生成邀请码。
    await user.click(within(nav()).getByRole('button', { name: /网络 \/ 隧道/ }));
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    await user.click(screen.getByRole('button', { name: '创建网络' }));
    dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('网络名称'), '待验证服务器网络');
    await user.selectOptions(
      within(dialog).getByLabelText('中继服务器'),
      within(dialog).getByRole('option', { name: /relay3\.example\.com/ }),
    );
    expect(within(dialog).queryByText('该服务器尚未固定证书指纹')).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '创建网络' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const heading = await screen.findByRole('heading', { name: '待验证服务器网络', level: 3 });
    const created = heading.closest('article')!;
    expect(within(created).getByText('待验证节点')).toBeInTheDocument();
    expect(within(created).getByText('第 1 版')).toBeInTheDocument();
    expect(within(created).getByTestId('invite-code').textContent).toMatch(/^GLI1-/);
    expect(lastToast()).toHaveTextContent('网络「待验证服务器网络」已创建并开启，邀请码已生成');
  });

  it('日志：按级别/范围/关键词筛选、复制当前视图与清空日志', async () => {
    const user = await renderApp();
    await user.click(within(nav()).getByRole('button', { name: /日志/ }));
    await screen.findByRole('heading', { name: '运行日志', level: 1 });
    expect(document.querySelectorAll('.log-row')).toHaveLength(12);

    await user.click(screen.getByRole('button', { name: /^警告/ }));
    expect(document.querySelectorAll('.log-row')).toHaveLength(1);
    expect(document.querySelector('.log-row')).toHaveAttribute('data-level', 'warn');
    expect(screen.getByText('显示 1 条 · 共 12 条')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /^全部/ }));
    await user.selectOptions(screen.getByLabelText('按网络范围筛选日志'), '系统');
    expect(document.querySelectorAll('.log-row')).toHaveLength(2);
    expect([...document.querySelectorAll('.log-scope')].every((el) => el.textContent === '系统')).toBe(true);

    await user.selectOptions(screen.getByLabelText('按网络范围筛选日志'), 'all');
    await user.type(screen.getByLabelText('搜索日志'), '邀请码');
    expect(document.querySelectorAll('.log-row')).toHaveLength(1);
    expect(screen.getByText(/正在使用邀请码加入网络/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '清空搜索关键词' }));

    // 无结果时展示空状态并可一键清除筛选。
    await user.type(screen.getByLabelText('搜索日志'), '不存在的关键词');
    expect(document.querySelectorAll('.log-row')).toHaveLength(0);
    expect(screen.getByText('没有符合条件的日志')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '清除筛选条件' }));
    expect(document.querySelectorAll('.log-row')).toHaveLength(12);
    expect(screen.getByLabelText('搜索日志')).toHaveValue('');

    // 复制当前日志（按时间升序、含级别与网络名）。
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    await user.click(screen.getByRole('button', { name: '复制当前日志' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1));
    const copied = writeText.mock.calls[0]![0] as string;
    const lines = copied.split('\r\n');
    expect(lines).toHaveLength(12);
    expect(lines[0]).toMatch(/^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}\] \[信息] \[阿哲的泰拉瑞亚小屋] 正在使用邀请码加入网络/);
    expect(lines[lines.length - 1]).toContain('[信息] [系统] 已载入 3 个网络档案与 2 个中继服务器配置');
    expect(lastToast()).toHaveTextContent('已复制 12 条日志到剪贴板');

    // 清空日志需要确认。
    await user.click(screen.getByRole('button', { name: '清空日志' }));
    let dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByRole('heading', { name: '清空全部日志？' })).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '取消' }));
    expect(document.querySelectorAll('.log-row')).toHaveLength(12);

    await user.click(screen.getByRole('button', { name: '清空日志' }));
    dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: '清空日志' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(document.querySelectorAll('.log-row')).toHaveLength(0);
    expect(screen.getByText('还没有日志')).toBeInTheDocument();
    expect(screen.getByText('共 0 条 · 最新在前')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '清空日志' })).toBeDisabled();
    expect(lastToast()).toHaveTextContent('日志已清空');
  });
});
