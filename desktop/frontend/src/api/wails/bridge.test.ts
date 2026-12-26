import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DesktopEvent } from '../types';
import { WAILS_EVENT_NAME, createWailsBridge, isWailsRuntime, normalizeDesktopEvent } from './bridge';

type Call = { method: string; args: unknown[] };

function installGo(overrides: Record<string, (...args: unknown[]) => unknown> = {}) {
  const calls: Call[] = [];
  const app = new Proxy<Record<string, (...args: unknown[]) => unknown>>(overrides, {
    get(target, prop) {
      if (typeof prop !== 'string') return undefined;
      if (prop in target) return target[prop];
      return (...args: unknown[]) => {
        calls.push({ method: prop, args });
        return Promise.resolve(`ok:${prop}`);
      };
    },
  });
  window.go = { main: { App: app as unknown as Record<string, (...args: unknown[]) => Promise<unknown>> } };
  return calls;
}

afterEach(() => {
  delete window.go;
  delete window.runtime;
  vi.restoreAllMocks();
});

describe('Wails 桌面适配器（DesktopBridge v0.2 绑定映射）', () => {
  it('非 Wails 运行时返回 null；存在 window.go.main.App 时可用', () => {
    expect(isWailsRuntime()).toBe(false);
    expect(createWailsBridge()).toBeNull();
    installGo();
    expect(isWailsRuntime()).toBe(true);
    expect(createWailsBridge()).not.toBeNull();
  });

  it('所有 DesktopBridge 方法映射到约定的 Go 绑定名与入参', async () => {
    const calls = installGo();
    const bridge = createWailsBridge()!;
    expect(bridge.kind).toBe('wails');

    await bridge.getBootstrap();
    await bridge.updateProfile({ nickname: '小明' });
    await bridge.updatePreferences({ autoConnect: false });
    await bridge.setCloseBehavior({ closeBehavior: 'tray' });
    await bridge.resolveClose({ action: 'quit', remember: true });
    await bridge.createNetwork({ name: 'n', serverId: 's', inviteTtlSeconds: 86400 });
    await bridge.deleteNetwork({ networkId: 'n1' });
    await bridge.setNetworkEnabled({ networkId: 'n1', enabled: false });
    await bridge.importInvite({ code: 'GLI2-abcdefgh' });
    await bridge.setMemberRole({ networkId: 'n1', memberId: 'm1', role: 3 });
    await bridge.kickMember({ networkId: 'n1', memberId: 'm1' });
    await bridge.createInvite({ networkId: 'n1', ttlSeconds: 86400 });
    await bridge.revokeInvite({ networkId: 'n1', inviteId: 'i1' });
    await bridge.createTunnel({ networkId: 'n1', name: 't', protocol: 'tcp', localPort: 1, externalPort: 2 });
    await bridge.updateTunnel({ networkId: 'n1', serviceId: 's1', name: 't', protocol: 'tcp', localPort: 1, externalPort: 2 });
    await bridge.setTunnelEnabled({ networkId: 'n1', serviceId: 's1', enabled: true });
    await bridge.deleteTunnel({ networkId: 'n1', serviceId: 's1' });
    await bridge.lockTunnel({ networkId: 'n1', serviceId: 's1' });
    await bridge.unlockTunnel({ networkId: 'n1', serviceId: 's1' });
    await bridge.toggleAllTunnels();
    await bridge.saveServer({ address: 'relay.example.com:443', name: '示例', hostKey: 'glhost_x' });
    await bridge.deleteServer({ id: 'srv1' });
    await bridge.probeServerFingerprint({ serverId: 'srv1' });
    await bridge.confirmServerFingerprint({ serverId: 'srv1', fingerprint: 'ab' });
    await bridge.clearLogs();
    await bridge.resetDemoData();
    await bridge.getExtensionCenter();
    await bridge.refreshExtensions();
    await bridge.installExtension();
    await bridge.updateExtension();
    await bridge.enableExtension();
    await bridge.disableExtension();
    await bridge.uninstallExtension();
    await bridge.cancelExtensionOperation();
    await bridge.clearExtensionLogs();
    await bridge.refreshVLAN({ networkId: 'n1' });
    await bridge.createVLANRoom({ networkId: 'n1', name: '主房间', subnet: '10.42.0.0/24', poolStart: '10.42.0.10', poolEnd: '10.42.0.20' });
    await bridge.updateVLANRoom({ networkId: 'n1', roomId: 'r1', name: '主房间', subnet: '10.42.0.0/24', poolStart: '10.42.0.10', poolEnd: '10.42.0.20' });
    await bridge.deleteVLANRoom({ networkId: 'n1', roomId: 'r1' });
    await bridge.joinVLAN({ networkId: 'n1', roomId: 'r1', mode: 'static', requestedIp: '10.42.0.100' });
    await bridge.requestVLANLease({ networkId: 'n1', roomId: 'r1', mode: 'auto' });
    await bridge.leaveVLAN({ networkId: 'n1', roomId: 'r1' });

    expect(calls.map((c) => c.method)).toEqual([
      'GetBootstrap',
      'UpdateProfile',
      'UpdatePreferences',
      'SetCloseBehavior',
      'ResolveClose',
      'CreateNetwork',
      'DeleteNetwork',
      'SetNetworkEnabled',
      'ImportInvite',
      'SetMemberRole',
      'KickMember',
      'CreateInvite',
      'RevokeInvite',
      'CreateTunnel',
      'UpdateTunnel',
      'SetTunnelEnabled',
      'DeleteTunnel',
      'LockTunnel',
      'UnlockTunnel',
      'ToggleAllTunnels',
      'SaveServer',
      'DeleteServer',
      'ProbeServerFingerprint',
      'ConfirmServerFingerprint',
      'ClearLogs',
      'ResetDemoData',
      'GetExtensionCenter',
      'RefreshExtensions',
      'InstallExtension',
      'UpdateExtension',
      'EnableExtension',
      'DisableExtension',
      'UninstallExtension',
      'CancelExtensionOperation',
      'ClearExtensionLogs',
      'RefreshVLAN',
      'CreateVLANRoom',
      'UpdateVLANRoom',
      'DeleteVLANRoom',
      'JoinVLAN',
      'RequestVLANLease',
      'LeaveVLAN',
    ]);
    expect(calls[0]!.args).toEqual([]);
    expect(calls[1]!.args).toEqual([{ nickname: '小明' }]);
    expect(calls[4]!.args).toEqual([{ action: 'quit', remember: true }]);
    expect(calls[17]!.args).toEqual([{ networkId: 'n1', serviceId: 's1' }]);
    expect(calls[19]!.args).toEqual([]);
    const createRoomCall = calls.find((c) => c.method === 'CreateVLANRoom');
    expect(createRoomCall?.args).toEqual([
      { networkId: 'n1', name: '主房间', subnet: '10.42.0.0/24', poolStart: '10.42.0.10', poolEnd: '10.42.0.20' },
    ]);
    const joinCall = calls.find((c) => c.method === 'JoinVLAN');
    expect(joinCall?.args).toEqual([{ networkId: 'n1', roomId: 'r1', mode: 'static', requestedIp: '10.42.0.100' }]);
  });

  it('缺少绑定或 Go 返回错误时规范化为 Error（保留中文消息）', async () => {
    installGo({
      UpdateProfile: () => Promise.reject('昵称过宽：当前 17 列，最多 16 列。'),
      KickMember: () => Promise.reject({ message: '没有权限移出该成员' }),
      DeleteTunnel: () => Promise.reject({ code: 'FORBIDDEN' }),
    });
    const bridge = createWailsBridge()!;
    await expect(bridge.updateProfile({ nickname: 'x' })).rejects.toThrow('昵称过宽：当前 17 列，最多 16 列。');
    await expect(bridge.kickMember({ networkId: 'n', memberId: 'm' })).rejects.toThrow('没有权限移出该成员');
    await expect(bridge.deleteTunnel({ networkId: 'n', serviceId: 's' })).rejects.toThrow('操作失败，请稍后重试。');
    delete window.go;
    const fresh = createWailsBridge();
    expect(fresh).toBeNull();
  });

  it('subscribe 通过 Wails EventsOn 接收后端事件（关闭询问 / 状态刷新 / toast），并返回取消订阅', () => {
    installGo();
    let handler: ((...args: unknown[]) => void) | null = null;
    const off = vi.fn();
    window.runtime = {
      EventsOn: vi.fn((name: string, callback: (...args: unknown[]) => void) => {
        expect(name).toBe(WAILS_EVENT_NAME);
        handler = callback;
        return off;
      }),
    };
    const bridge = createWailsBridge()!;
    const events: DesktopEvent[] = [];
    const unsubscribe = bridge.subscribe((event) => events.push(event));
    expect(window.runtime.EventsOn).toHaveBeenCalledTimes(1);
    expect(handler).not.toBeNull();

    const boot = { mode: 'live', networks: [] } as unknown as never;
    handler!({ type: 'close-requested' });
    handler!({ type: 'state-changed', message: '托盘：已关闭 2 条自有隧道' });
    handler!({ type: 'state-changed', boot });
    handler!({ type: 'toast', level: 'warning', message: '房主已离线' });
    handler!({ type: 'toast', level: 'bogus', message: '级别兜底为 info' });
    handler!({ type: 'unknown-event' });
    handler!(null);
    expect(events).toEqual([
      { type: 'close-requested' },
      { type: 'state-changed', message: '托盘：已关闭 2 条自有隧道' },
      { type: 'state-changed', boot },
      { type: 'toast', level: 'warning', message: '房主已离线' },
      { type: 'toast', level: 'info', message: '级别兜底为 info' },
    ]);
    unsubscribe();
    expect(off).toHaveBeenCalledTimes(1);
  });

  it('EventsOn 返回 void 时回退 EventsOff；非 Wails 环境 subscribe 为空操作', () => {
    installGo();
    const eventsOff = vi.fn();
    window.runtime = { EventsOn: vi.fn(() => undefined), EventsOff: eventsOff };
    const dispose = createWailsBridge()!.subscribe(() => undefined);
    dispose();
    expect(eventsOff).toHaveBeenCalledWith(WAILS_EVENT_NAME);

    delete window.runtime;
    const noop = createWailsBridge()!.subscribe(() => undefined);
    expect(typeof noop).toBe('function');
    expect(() => noop()).not.toThrow();
  });

  it('normalizeDesktopEvent 忽略畸形载荷', () => {
    expect(normalizeDesktopEvent('x')).toBeNull();
    expect(normalizeDesktopEvent({ type: 'toast' })).toBeNull();
    expect(normalizeDesktopEvent({ type: 'close-requested' })).toEqual({ type: 'close-requested' });
  });
});
