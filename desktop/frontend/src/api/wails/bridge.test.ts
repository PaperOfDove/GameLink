import { afterEach, describe, expect, it, vi } from 'vitest';
import { createWailsBridge, isWailsRuntime } from './bridge';

type AsyncFn = (...args: unknown[]) => Promise<unknown>;

function installGoApp(methods: Record<string, AsyncFn>): void {
  window.go = { main: { App: methods } };
}

afterEach(() => {
  delete window.go;
  delete window.runtime;
});

describe('Wails 运行时适配器', () => {
  it('没有 window.go.main.App 时返回 null（由调用方回退到 TS Mock）', () => {
    expect(isWailsRuntime()).toBe(false);
    expect(createWailsBridge()).toBeNull();
    window.go = { main: {} };
    expect(createWailsBridge()).toBeNull();
  });

  it('把 DesktopBridge 的每个方法映射到同名 Go 绑定并按位置传参', async () => {
    const fns: Record<string, AsyncFn & ReturnType<typeof vi.fn>> = {};
    const names = [
      'GetBootstrap',
      'CreateNetwork',
      'AddService',
      'RemoveService',
      'SetNetworkEnabled',
      'GenerateInvite',
      'KickMember',
      'ImportInvite',
      'SaveServer',
      'DeleteServer',
      'ProbeServerFingerprint',
      'ConfirmServerFingerprint',
      'UpdatePreferences',
      'ClearLogs',
      'ResetDemoData',
    ];
    for (const name of names) {
      fns[name] = vi.fn(async () => ({ ok: name })) as unknown as AsyncFn & ReturnType<typeof vi.fn>;
    }
    installGoApp(fns);

    const bridge = createWailsBridge();
    expect(bridge).not.toBeNull();
    expect(bridge!.kind).toBe('wails');
    const invoke = bridge as unknown as Record<string, (...args: unknown[]) => Promise<unknown>>;

    // [JS 方法名, Go 绑定方法名, 位置参数]
    const calls: Array<[string, string, unknown[]]> = [
      ['getBootstrap', 'GetBootstrap', []],
      ['createNetwork', 'CreateNetwork', [{ name: 'n', serverId: 's', inviteTtl: '7d' }]],
      ['addService', 'AddService', [{ networkId: 'n', name: 'svc', protocol: 'tcp', localPort: 1, externalPort: 2 }]],
      ['removeService', 'RemoveService', [{ networkId: 'n', serviceId: 's' }]],
      ['setNetworkEnabled', 'SetNetworkEnabled', [{ networkId: 'n', enabled: true }]],
      ['generateInvite', 'GenerateInvite', [{ networkId: 'n', ttl: '1d' }]],
      ['kickMember', 'KickMember', [{ networkId: 'n', memberId: 'm' }]],
      ['importInvite', 'ImportInvite', [{ code: 'GLI1-...' }]],
      ['saveServer', 'SaveServer', [{ address: 'a:443', name: '', hostKey: 'k' }]],
      ['deleteServer', 'DeleteServer', [{ id: 's1' }]],
      ['probeServerFingerprint', 'ProbeServerFingerprint', [{ serverId: 'a:443' }]],
      ['confirmServerFingerprint', 'ConfirmServerFingerprint', [{ serverId: 'a:443', fingerprint: 'fp' }]],
      ['updatePreferences', 'UpdatePreferences', [{ deviceName: '我的电脑' }]],
      ['clearLogs', 'ClearLogs', []],
      ['resetDemoData', 'ResetDemoData', []],
    ];

    for (const [jsName, goName, args] of calls) {
      await invoke[jsName]!(...args);
      expect(fns[goName]).toHaveBeenCalledTimes(1);
      expect(fns[goName]).toHaveBeenCalledWith(...args);
    }
  });

  it('把 Go 返回的字符串/对象拒绝规范化为 Error(message)，缺失绑定给出明确错误', async () => {
    installGoApp({
      CreateNetwork: async () => {
        throw '网络名称过长（最多 96 字节，约 32 个汉字）。';
      },
      AddService: async () => {
        throw { message: '对外端口已被占用。', code: 42 };
      },
    });
    const bridge = createWailsBridge()!;

    await expect(bridge.createNetwork({ name: 'x', serverId: 's', inviteTtl: '7d' })).rejects.toThrow(
      '网络名称过长（最多 96 字节，约 32 个汉字）。',
    );
    await expect(
      bridge.addService({ networkId: 'n', name: 'svc', protocol: 'tcp', localPort: 1, externalPort: 2 }),
    ).rejects.toThrow('对外端口已被占用。');
    await expect(bridge.clearLogs()).rejects.toThrow('桌面绑定缺失：App.ClearLogs');
    await expect(bridge.getBootstrap()).rejects.toThrow('桌面绑定缺失：App.GetBootstrap');
  });

  it('Go 返回的数据原样透传给调用方', async () => {
    const snapshot = { mode: 'mock', networks: [{ id: 'n1' }] };
    installGoApp({ GetBootstrap: async () => snapshot });
    await expect(createWailsBridge()!.getBootstrap()).resolves.toBe(snapshot);
  });
});
