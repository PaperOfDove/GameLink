/// <reference types="vite/client" />

interface WailsRuntime {
  ClipboardSetText?: (text: string) => Promise<boolean>;
  BrowserOpenURL?: (url: string) => void;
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
