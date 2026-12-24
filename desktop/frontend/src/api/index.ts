import type { DesktopBridge } from './types';
import { createWailsBridge } from './wails/bridge';
import { createMockBridge } from './mock/bridge';

/**
 * 全局桥接单例：
 *   - 在 Wails 桌面外壳（window.go.main.App 存在）中 → 调用 Go 后端绑定（真实 LiveBackend → client.Manager v2）；
 *   - 以下场景才允许使用 TS Mock 浏览器演示适配器（由 vite.config.ts 的 __GAMELINK_ALLOW_MOCK__ 编译期开关控制）：
 *       · 单元测试（vitest，MODE=test）：零延迟、纯内存 Mock；
 *       · Vite 开发服务器（npm run dev）；
 *       · 显式设置环境变量 VITE_GAMELINK_ALLOW_MOCK=1 后重新构建（仅用于独立前端演示）。
 *   - 生产构建（Wails exe 内嵌的 frontend/dist）中 __GAMELINK_ALLOW_MOCK__ 为 false：Mock 与演示种子数据会被
 *     打包器整体裁剪，不进入 exe；若运行环境缺失 Wails 绑定则给出明确错误，而不是回退到演示数据。
 */
declare const __GAMELINK_ALLOW_MOCK__: boolean;

// 单元测试环境（vitest，MODE=test）使用零延迟、纯内存的 TS Mock，避免计时器与共享存储干扰断言。
const isTest = import.meta.env.MODE === 'test';

const UNAVAILABLE_MESSAGE =
  '此生产构建不包含浏览器演示适配器：请使用 Game Link 桌面客户端运行；如需在浏览器预览界面，请在 desktop/frontend 运行 npm run dev。';

function createUnavailableBridge(): DesktopBridge {
  const base: Pick<DesktopBridge, 'kind' | 'subscribe'> = {
    kind: 'wails',
    subscribe: () => () => undefined,
  };
  return new Proxy(base as DesktopBridge, {
    get(target, prop, receiver) {
      if (prop in target) return Reflect.get(target, prop, receiver);
      return () => Promise.reject(new Error(UNAVAILABLE_MESSAGE));
    },
  });
}

export const bridge: DesktopBridge = (() => {
  const wails = createWailsBridge();
  if (wails) return wails;
  if (__GAMELINK_ALLOW_MOCK__) {
    return createMockBridge(isTest ? { storage: null, latencyMs: 0 } : {});
  }
  return createUnavailableBridge();
})();

export * from './types';
