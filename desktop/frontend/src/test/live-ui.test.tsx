import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import App from '../App';
import type { Bootstrap, DesktopBridge } from '../api/types';
import { createMockBridge } from '../api/mock/bridge';

const FP_PINNED = 'a1'.repeat(32);
const FP_PENDING = 'b2'.repeat(32);
const FAKE_INVITE_CODE = `GLI1-${'demo5-'.repeat(30)}end`;

function fakeInvite(days: number) {
  const now = Math.floor(Date.now() / 1000);
  return {
    code: FAKE_INVITE_CODE,
    ttl: (days === 0 ? 'never' : '3d') as '3d' | 'never',
    expiresAt: days === 0 ? 0 : now + days * 86400,
    updatedAt: now - 60,
    version: days === 0 ? 1 : 2,
  };
}

/** 真实模式（backend Mode=live）的界面状态夹具：只用于验证 live 分支渲染，不用于后端证据。 */
function liveFixture(): Bootstrap {
  const now = Math.floor(Date.now() / 1000);
  return {
    mode: 'live',
    about: {
      version: '0.1.1',
      channel: 'Windows 桌面版',
      runtime: 'wails',
      wailsVersion: 'v2.17.4',
      goVersion: 'go1.27.5',
      platform: 'Windows',
      arch: 'amd64',
      frontend: 'React 19 · Vite · TypeScript',
      storage: 'Windows DPAPI（secrets.dat） · 数据目录 %APPDATA%\\GameLink',
    },
    limits: { loopbackCidr: '127.77.0.0/16', maxServicesPerRoom: 32, maxMembersPerRoom: 32, maxNameBytes: 96 },
    preferences: { deviceName: '测试机', autoConnect: true },
    demo: null,
    servers: [
      {
        id: 'relay.example.com:443',
        address: 'relay.example.com:443',
        name: '已固定节点',
        hostKeyHint: 'glhost_••••abcd',
        hasHostKey: true,
        hostKeyId: '0123456789abcdef',
        fingerprint: FP_PINNED,
        fingerprintPinned: true,
        createdAt: now - 3600,
      },
      {
        id: 'pending.example.com:443',
        address: 'pending.example.com:443',
        name: '待确认节点',
        hostKeyHint: 'glhost_••••wxyz',
        hasHostKey: true,
        fingerprint: FP_PENDING,
        pending: true,
        fingerprintPinned: false,
        createdAt: now - 1800,
      },
      {
        id: 'new.example.com:443',
        address: 'new.example.com:443',
        name: '待验证节点',
        hostKeyHint: 'glhost_••••1234',
        hasHostKey: true,
        fingerprint: '',
        fingerprintPinned: false,
        createdAt: now - 600,
      },
    ],
    networks: [
      {
        id: '11111111111111111111111111111111',
        name: '真实房间',
        role: 'host',
        serverId: 'relay.example.com:443',
        serverAddress: 'relay.example.com:443',
        serverName: '已固定节点',
        loopbackIp: '127.77.10.1',
        enabled: true,
        status: 'running',
        statusMessage: '',
        services: [
          { id: 'svc0000000000001', name: 'Minecraft 真实服', protocol: 'tcp', localPort: 25565, externalPort: 25565 },
        ],
        invite: fakeInvite(3),
        members: [
          { id: 'm000000000000001', deviceName: '小樱的电脑', online: true, joinedAt: now - 500, lastSeenAt: now - 2 },
          { id: 'm000000000000002', deviceName: '离线访客', online: false, joinedAt: now - 900, lastSeenAt: now - 300 },
        ],
        deviceName: '',
        createdAt: now - 3600,
        latencyMs: null,
        hostOnline: true,
      },
      {
        id: '22222222222222222222222222222222',
        name: '离线房间',
        role: 'host',
        serverId: 'relay.example.com:443',
        serverAddress: 'relay.example.com:443',
        serverName: '已固定节点',
        loopbackIp: '127.77.10.2',
        enabled: false,
        status: 'stopped',
        statusMessage: '',
        services: [],
        invite: fakeInvite(0),
        members: [],
        deviceName: '',
        createdAt: now - 7200,
        latencyMs: null,
        hostOnline: false,
      },
      {
        id: '33333333333333333333333333333333',
        name: '好友的房间',
        role: 'member',
        serverId: '',
        serverAddress: 'friend.example.com:443',
        serverName: '好友的中继',
        loopbackIp: '127.77.10.3',
        enabled: true,
        status: 'running',
        statusMessage: '',
        services: [{ id: 'svc0000000000003', name: '泰拉瑞亚 · 开荒局', protocol: 'tcp', localPort: 7777, externalPort: 7777 }],
        invite: null,
        members: [],
        deviceName: '测试机',
        createdAt: now - 1000,
        latencyMs: null,
        hostOnline: false,
      },
    ],
    logs: [
      { id: 'log1', ts: Date.now() - 3000, level: 'success', networkId: '11111111111111111111111111111111', networkName: '真实房间', message: '网络「真实房间」已连接中继并在线，房间已开启' },
      { id: 'log2', ts: Date.now() - 2000, level: 'warn', networkId: '33333333333333333333333333333333', networkName: '好友的房间', message: '房主当前离线，网络「好友的房间」保持连接并等待房主重新上线' },
      { id: 'log3', ts: Date.now() - 1000, level: 'info', networkId: '', networkName: '系统', message: '客户端已启动 · 密钥存储：Windows DPAPI（secrets.dat）' },
    ],
  };
}

function makeLiveBridge(fixture: Bootstrap): DesktopBridge {
  const base = createMockBridge({ storage: null, latencyMs: 0 });
  const bridge: DesktopBridge = {
    ...base,
    kind: 'wails',
    getBootstrap: async () => JSON.parse(JSON.stringify(fixture)) as Bootstrap,
  };
  return bridge;
}

function card(name: string, role: 'host' | 'member'): HTMLElement {
  const el = document.querySelector(`[data-testid="network-card-${name}"][data-role="${role}"]`);
  if (!el) throw new Error(`未找到网络卡片 ${name}/${role}`);
  return el as HTMLElement;
}

describe('真实模式界面分支（live 夹具，仅渲染验证）', () => {
  it('不渲染演示横幅/重置入口，展示真实连接状态、房主离线、离线房间邀请码限制与服务器指纹状态', async () => {
    const user = userEvent.setup();
    render(<App bridge={makeLiveBridge(liveFixture())} />);
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });

    // 无演示模式提示；侧边栏显示真实就绪状态。
    expect(screen.queryByRole('note')).not.toBeInTheDocument();
    expect(screen.queryByText('演示模式')).not.toBeInTheDocument();
    expect(screen.getByText('客户端已就绪')).toBeInTheDocument();
    expect(screen.getByText('已固定 1 台中继服务器的身份指纹。')).toBeInTheDocument();

    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['真实房间', '离线房间', '好友的房间']);

    // 房主在线网络：邀请码 3 日有效、可更换、映射与成员正常。
    const running = card('真实房间', 'host');
    expect(within(running).getByText('运行中')).toBeInTheDocument();
    expect(within(running).getByRole('radio', { name: '3 日' })).toHaveAttribute('aria-checked', 'true');
    expect(within(running).getByRole('radio', { name: '3 日' })).toBeEnabled();
    expect(within(running).getByRole('button', { name: '更换邀请码' })).toBeEnabled();
    expect(within(running).getByText('第 2 版')).toBeInTheDocument();
    expect(within(running).getByTestId('invite-expiry').textContent).toMatch(/^有效期至 .* · 剩余 /);
    expect(within(running).getByTestId('service-row-Minecraft 真实服')).toHaveTextContent('本地127.0.0.1:25565');
    expect(within(running).getByTestId('member-row-小樱的电脑')).toHaveTextContent('在线');
    expect(within(running).getByTestId('member-row-离线访客')).toHaveTextContent('离线');
    // 真实模式不展示延迟（latencyMs=null）。
    expect(within(running).queryByText(/延迟/)).not.toBeInTheDocument();

    // 停止的房主网络：仍可复制邀请码，但不能更换/调整有效期，并给出原因。
    const stopped = card('离线房间', 'host');
    expect(within(stopped).getByText('已停止')).toBeInTheDocument();
    expect(within(stopped).getByRole('switch', { name: '开启或停止网络「离线房间」' })).toHaveAttribute('aria-checked', 'false');
    expect(within(stopped).getByRole('radio', { name: '长期' })).toBeDisabled();
    expect(within(stopped).getByRole('button', { name: '更换邀请码' })).toBeDisabled();
    expect(within(stopped).getByRole('button', { name: '复制邀请码' })).toBeEnabled();
    expect(within(stopped).getByText(/网络当前未在线/)).toBeInTheDocument();

    // 成员网络在线但房主离线：胶囊提示「房主离线」，连接地址仍显示且可复制。
    const member = card('好友的房间', 'member');
    expect(within(member).getByText('房主离线')).toBeInTheDocument();
    expect(within(member).getByText(/房主当前离线：连接地址与本机监听已就绪/)).toBeInTheDocument();
    expect(within(member).getByRole('button', { name: '复制「泰拉瑞亚 · 开荒局」的连接地址 127.77.10.3:7777' })).toBeInTheDocument();

    // 设置页：无演示横幅/重置演示数据；服务器指纹三种状态与验证入口。
    await user.click(within(screen.getByRole('navigation', { name: '主导航' })).getByRole('button', { name: '设置' }));
    await screen.findByRole('heading', { name: '设置', level: 1 });
    expect(screen.queryByText(/演示模式/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '重置演示数据' })).not.toBeInTheDocument();

    const pinnedRow = screen.getByTestId('server-row-relay.example.com:443');
    expect(pinnedRow).toHaveTextContent('已固定指纹');
    expect(within(pinnedRow).queryByRole('button', { name: /验证服务器/ })).not.toBeInTheDocument();
    // 夹具中「真实房间」与「离线房间」都使用这台服务器。
    expect(pinnedRow).toHaveTextContent('2 个网络使用中');

    const pendingRow = screen.getByTestId('server-row-pending.example.com:443');
    expect(pendingRow).toHaveTextContent('待确认指纹');
    expect(pendingRow).not.toHaveTextContent('已固定指纹');
    expect(within(pendingRow).getByRole('button', { name: '验证服务器 pending.example.com:443 的证书指纹' })).toBeEnabled();

    const unpinnedRow = screen.getByTestId('server-row-new.example.com:443');
    expect(unpinnedRow).toHaveTextContent('尚未固定指纹 · 首次连接前需核对');
    expect(within(unpinnedRow).getByRole('button', { name: '验证服务器 new.example.com:443 的证书指纹' })).toBeEnabled();
    expect(within(unpinnedRow).getByText('glhost_••••1234')).toBeInTheDocument();
    expect(screen.getByText(/建房密钥、邀请密钥与设备种子由 Windows DPAPI 加密保存/)).toBeInTheDocument();
    expect(screen.getByText(/仅保存在本机内存中，最多保留最近 500 条/)).toBeInTheDocument();

    // 日志页展示真实模式日志。
    await user.click(within(screen.getByRole('navigation', { name: '主导航' })).getByRole('button', { name: /日志/ }));
    await screen.findByRole('heading', { name: '运行日志', level: 1 });
    expect(document.querySelectorAll('.log-row')).toHaveLength(3);
    expect(screen.getByText(/房主当前离线，网络「好友的房间」保持连接并等待房主重新上线/)).toBeInTheDocument();

    // 关于页：Wails 运行时、Go 版本、DPAPI 存储位置，无演示模式文案。
    await user.click(within(screen.getByRole('navigation', { name: '主导航' })).getByRole('button', { name: '关于' }));
    await screen.findByRole('heading', { name: '关于', level: 1 });
    expect(screen.getAllByText(/Wails v2\.17\.4/).length).toBeGreaterThan(0);
    expect(screen.getByText('go1.27.5')).toBeInTheDocument();
    expect(screen.getAllByText(/Windows DPAPI（secrets\.dat） · 数据目录 %APPDATA%\\GameLink/).length).toBeGreaterThan(0);
    expect(screen.queryByText(/界面演示模式/)).not.toBeInTheDocument();
    expect(screen.getByText(/感谢每一位把朋友连进同一局游戏的房主/)).toBeInTheDocument();
  });

  it('真实模式首次启动：空状态引导添加服务器，并可跳转到设置', async () => {
    const user = userEvent.setup();
    const empty: Bootstrap = {
      ...liveFixture(),
      servers: [],
      networks: [],
      logs: [{ id: 'log-start', ts: Date.now(), level: 'info', networkId: '', networkName: '系统', message: '客户端已启动 · 密钥存储：Windows DPAPI（secrets.dat）' }],
    };
    render(<App bridge={makeLiveBridge(empty)} />);
    await screen.findByRole('heading', { name: '网络与隧道', level: 1 });
    expect(screen.getByText('还没有任何网络')).toBeInTheDocument();
    expect(screen.getByText('客户端已就绪')).toBeInTheDocument();
    expect(screen.getByText('添加中继服务器后即可创建网络。')).toBeInTheDocument();

    // 没有服务器时点击创建网络 → 引导添加服务器 → 跳转到设置。
    await user.click(screen.getAllByRole('button', { name: '创建网络' })[0]!);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: '创建网络' })).toBeInTheDocument();
    expect(within(dialog).getByText('还没有可用的中继服务器')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '前往设置添加服务器' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await screen.findByRole('heading', { name: '设置', level: 1 });
    expect(screen.getByText('还没有配置中继服务器')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '重置演示数据' })).not.toBeInTheDocument();
  });
});
