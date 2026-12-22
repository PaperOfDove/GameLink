/**
 * Wails 桌面外壳适配器：把 DesktopBridge 契约映射到 window.go.main.App 上的 Go 绑定。
 *
 * 运行时 Go 侧为真实后端 LiveBackend（调用 client.Manager 连接真实中继服务端）；
 * 本文件只负责调用约定，不关心后端实现，也不导入 Wails 生成的代码，
 * 因此前端在浏览器里可以独立构建与运行。
 */
import type { DesktopBridge } from '../types';

type GoMethod = (...args: unknown[]) => Promise<unknown>;
type GoApp = Record<string, GoMethod>;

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
    createNetwork: (input) => call('CreateNetwork', input),
    addService: (input) => call('AddService', input),
    removeService: (input) => call('RemoveService', input),
    setNetworkEnabled: (input) => call('SetNetworkEnabled', input),
    generateInvite: (input) => call('GenerateInvite', input),
    kickMember: (input) => call('KickMember', input),
    importInvite: (input) => call('ImportInvite', input),
    saveServer: (input) => call('SaveServer', input),
    deleteServer: (input) => call('DeleteServer', input),
    probeServerFingerprint: (input) => call('ProbeServerFingerprint', input),
    confirmServerFingerprint: (input) => call('ConfirmServerFingerprint', input),
    updatePreferences: (input) => call('UpdatePreferences', input),
    clearLogs: () => call('ClearLogs'),
    resetDemoData: () => call('ResetDemoData'),
  };
}
