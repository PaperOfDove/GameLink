import type { DesktopBridge } from './types';
import { createWailsBridge } from './wails/bridge';
import { createMockBridge } from './mock/bridge';

/**
 * 全局桥接单例：
 *   - 在 Wails 桌面外壳（window.go.main.App 存在）中 → 调用 Go 后端绑定；
 *   - 在浏览器预览 / 独立前端开发 / 前端测试中 → TS Mock 适配器。
 */
// 单元测试环境（vitest，MODE=test）下使用零延迟、纯内存的 TS Mock，避免计时器与共享存储干扰断言。
const isTest = import.meta.env.MODE === 'test';

export const bridge: DesktopBridge =
  createWailsBridge() ?? createMockBridge(isTest ? { storage: null, latencyMs: 0 } : {});

export * from './types';
