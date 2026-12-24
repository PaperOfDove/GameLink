import { createContext, useContext } from 'react';
import type { AppMode, Bootstrap, DesktopBridge, LogEntry, PageKey } from '../api/types';

export type ToastKind = 'success' | 'error' | 'info' | 'warning';

export interface ToastItem {
  id: number;
  kind: ToastKind;
  title?: string;
  message: string;
}

export interface AppContextValue {
  /** 当前使用的桌面桥接（Wails 绑定或 TS Mock；测试可注入）。 */
  bridge: DesktopBridge;
  /** 最近一次从桥接层获取的完整状态。 */
  boot: Bootstrap;
  logs: LogEntry[];
  mode: AppMode;
  page: PageKey;
  /** 约每 30 秒更新一次的当前时间（毫秒），驱动邀请码剩余有效期等展示。 */
  nowMs: number;
  /** 重新拉取状态（变更操作成功后调用）。 */
  refresh: () => Promise<void>;
  /** 直接用桥接层返回的 Bootstrap 替换当前状态（重置演示数据时使用）。 */
  replaceBoot: (next: Bootstrap) => void;
  navigate: (page: PageKey) => void;
  toast: (kind: ToastKind, message: string, title?: string) => void;
  dismissToast: (id: number) => void;
  toasts: ToastItem[];
  /** 当前正在刷新状态的网络 ID（用于卡片上的过渡态）。 */
  pendingNetworkId: string | null;
  setPendingNetworkId: (id: string | null) => void;
}

export const AppContext = createContext<AppContextValue | null>(null);

export function useApp(): AppContextValue {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp 必须在 AppContext.Provider 内使用');
  return ctx;
}
