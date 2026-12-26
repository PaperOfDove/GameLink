/**
 * Wails 桌面外壳适配器：把 DesktopBridge 契约映射到 window.go.main.App 上的 Go 绑定。
 *
 * 运行时 Go 侧为真实后端 LiveBackend（v0.2 接入 client.Manager gamelink/2）；
 * 本文件只负责调用约定，不导入 Wails 生成的代码，因此前端在浏览器里可以独立构建与运行。
 *
 * 事件约定（Go 侧 `runtime.EventsEmit`，前端 `window.runtime.EventsOn`）：
 *   - `gamelink:event`：参数为 DesktopEvent（state-changed / close-requested / toast）。
 */
import type { Bootstrap, DesktopBridge, DesktopEvent } from '../types';

type GoMethod = (...args: unknown[]) => Promise<unknown>;
type GoApp = Record<string, GoMethod>;

export const WAILS_EVENT_NAME = 'gamelink:event';

function resolveGoApp(): GoApp | null {
  try {
    const app = window.go?.main?.App;
    if (app && typeof app === 'object') return app;
  } catch {
    /* 非 Wails 运行环境 */
  }
  return null;
}

/** 当前是否运行在 Wails 桌面外壳中（window.go.main.App 可用）。 */
export function isWailsRuntime(): boolean {
  return resolveGoApp() !== null;
}

function normalizeRejection(err: unknown): Error {
  if (typeof err === 'string' && err.trim()) return new Error(err.trim());
  if (err && typeof err === 'object' && 'message' in err) {
    const message = (err as { message?: unknown }).message;
    if (typeof message === 'string' && message.trim()) return new Error(message.trim());
  }
  return new Error('操作失败，请稍后重试。');
}

/** 把后端推送的事件载荷规范化为 DesktopEvent；未知/畸形载荷返回 null。 */
export function normalizeDesktopEvent(payload: unknown): DesktopEvent | null {
  if (!payload || typeof payload !== 'object') return null;
  const raw = payload as { type?: unknown; boot?: unknown; level?: unknown; message?: unknown };
  if (raw.type === 'close-requested') return { type: 'close-requested' };
  if (raw.type === 'state-changed') {
    const event: DesktopEvent = { type: 'state-changed' };
    if (raw.boot && typeof raw.boot === 'object') event.boot = raw.boot as Bootstrap;
    if (typeof raw.message === 'string') event.message = raw.message;
    return event;
  }
  if (raw.type === 'toast' && typeof raw.message === 'string') {
    const level =
      raw.level === 'success' || raw.level === 'warning' || raw.level === 'error' ? raw.level : 'info';
    return { type: 'toast', level, message: raw.message };
  }
  return null;
}

/** 返回 Wails 适配器；不在 Wails 运行时中返回 null（由调用方回退到 TS Mock）。 */
export function createWailsBridge(): DesktopBridge | null {
  const app = resolveGoApp();
  if (!app) return null;

  async function call<T>(method: string, ...args: unknown[]): Promise<T> {
    const fn = app![method];
    if (typeof fn !== 'function') {
      throw new Error(`桌面绑定缺失：App.${method}，请重新构建客户端。`);
    }
    try {
      return (await fn(...args)) as T;
    } catch (err) {
      throw normalizeRejection(err);
    }
  }

  return {
    kind: 'wails',
    getBootstrap: () => call('GetBootstrap'),
    subscribe(listener) {
      const runtime = window.runtime;
      if (!runtime?.EventsOn) return () => undefined;
      const off = runtime.EventsOn(WAILS_EVENT_NAME, (...args: unknown[]) => {
        const event = normalizeDesktopEvent(args[0]);
        if (event) listener(event);
      });
      return typeof off === 'function' ? off : () => runtime.EventsOff?.(WAILS_EVENT_NAME);
    },
    updateProfile: (input) => call('UpdateProfile', input),
    updatePreferences: (input) => call('UpdatePreferences', input),
    setCloseBehavior: (input) => call('SetCloseBehavior', input),
    resolveClose: (input) => call('ResolveClose', input),

    createNetwork: (input) => call('CreateNetwork', input),
    deleteNetwork: (input) => call('DeleteNetwork', input),
    setNetworkEnabled: (input) => call('SetNetworkEnabled', input),
    importInvite: (input) => call('ImportInvite', input),

    setMemberRole: (input) => call('SetMemberRole', input),
    kickMember: (input) => call('KickMember', input),

    createInvite: (input) => call('CreateInvite', input),
    revokeInvite: (input) => call('RevokeInvite', input),

    createTunnel: (input) => call('CreateTunnel', input),
    updateTunnel: (input) => call('UpdateTunnel', input),
    setTunnelEnabled: (input) => call('SetTunnelEnabled', input),
    deleteTunnel: (input) => call('DeleteTunnel', input),
    lockTunnel: (input) => call('LockTunnel', input),
    unlockTunnel: (input) => call('UnlockTunnel', input),

    toggleAllTunnels: () => call('ToggleAllTunnels'),

    saveServer: (input) => call('SaveServer', input),
    deleteServer: (input) => call('DeleteServer', input),
    probeServerFingerprint: (input) => call('ProbeServerFingerprint', input),
    confirmServerFingerprint: (input) => call('ConfirmServerFingerprint', input),
    clearLogs: () => call('ClearLogs'),
    resetDemoData: () => call('ResetDemoData'),

    getExtensionCenter: () => call('GetExtensionCenter'),
    refreshExtensions: () => call('RefreshExtensions'),
    installExtension: () => call('InstallExtension'),
    updateExtension: () => call('UpdateExtension'),
    enableExtension: () => call('EnableExtension'),
    disableExtension: () => call('DisableExtension'),
    uninstallExtension: () => call('UninstallExtension'),
    cancelExtensionOperation: () => call('CancelExtensionOperation'),
    clearExtensionLogs: () => call('ClearExtensionLogs'),

    refreshVLAN: (input) => call('RefreshVLAN', input),
    createVLANRoom: (input) => call('CreateVLANRoom', input),
    updateVLANRoom: (input) => call('UpdateVLANRoom', input),
    deleteVLANRoom: (input) => call('DeleteVLANRoom', input),
    joinVLAN: (input) => call('JoinVLAN', input),
    requestVLANLease: (input) => call('RequestVLANLease', input),
    leaveVLAN: (input) => call('LeaveVLAN', input),
  };
}
