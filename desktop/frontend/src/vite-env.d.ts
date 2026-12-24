/// <reference types="vite/client" />

interface WailsRuntime {
  ClipboardSetText?: (text: string) => Promise<boolean>;
  BrowserOpenURL?: (url: string) => void;
  /** 订阅后端事件；返回取消订阅函数（或使用 EventsOff 取消）。 */
  EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => (() => void) | void;
  EventsOff?: (eventName: string) => void;
  EventsEmit?: (eventName: string, ...data: unknown[]) => void;
}

interface Window {
  /** Wails v2 在运行期注入的绑定命名空间（仅桌面外壳存在）。 */
  go?: {
    main?: {
      App?: Record<string, (...args: unknown[]) => Promise<unknown>>;
    };
  };
  /** Wails v2 运行期 API（仅桌面外壳存在）。 */
  runtime?: WailsRuntime;
}
