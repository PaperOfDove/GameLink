import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { CircleAlert, LoaderCircle, RotateCcw } from 'lucide-react';
import { bridge } from './api';
import type { Bootstrap, DesktopBridge, DesktopEvent, PageKey } from './api/types';
import { AppContext, type AppContextValue, type ToastItem, type ToastKind } from './app/context';
import { Button } from './components/Button';
import { CloseBehaviorDialog } from './components/CloseBehaviorDialog';
import { BrandMark, Sakura } from './components/Logo';
import { Sidebar } from './components/Sidebar';
import { ToastStack } from './components/Toast';
import { errorMessage } from './lib/errors';
import { AboutPage } from './pages/AboutPage';
import { ExtensionsPage } from './pages/ExtensionsPage';
import { LogsPage } from './pages/LogsPage';
import { NetworksPage } from './pages/NetworksPage';
import { SettingsPage } from './pages/SettingsPage';
import { VirtualLanPage } from './pages/VirtualLanPage';

const TOAST_DURATION: Record<ToastKind, number> = {
  success: 3800,
  info: 3800,
  warning: 4800,
  error: 5600,
};

export interface AppProps {
  /** 仅测试注入：替换默认桥接单例（默认使用 api/index.ts 解析出的 Wails 或 TS Mock 适配器）。 */
  bridge?: DesktopBridge;
}

/** 应用根组件：载入桥接数据、管理页面导航、后端事件（托盘/关闭询问）、全局通知与上下文。 */
export default function App({ bridge: bridgeOverride }: AppProps = {}) {
  const client = bridgeOverride ?? bridge;
  const [boot, setBoot] = useState<Bootstrap | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [page, setPage] = useState<PageKey>('networks');
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [pendingNetworkId, setPendingNetworkId] = useState<string | null>(null);
  const [closeRequest, setCloseRequest] = useState<number | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const toastSeq = useRef(0);
  const toastTimers = useRef<Map<number, number>>(new Map());
  const closeSeq = useRef(0);
  const clientRef = useRef(client);
  clientRef.current = client;
  // 虚拟局域网入口/页面仅在扩展已安装时有效；卸载或状态快照不再含 installedVersion 时立即回退扩展页。
  const extensionInstalled = Boolean(boot?.extensions?.installedVersion);
  const effectivePage: PageKey = page === 'virtual-lan' && !extensionInstalled ? 'extensions' : page;

  useEffect(() => {
    if (page === 'virtual-lan' && boot && !extensionInstalled) setPage('extensions');
  }, [page, boot, extensionInstalled]);

  const dismissToast = useCallback((id: number) => {
    const timer = toastTimers.current.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      toastTimers.current.delete(id);
    }
    setToasts((prev) => prev.filter((item) => item.id !== id));
  }, []);

  const toast = useCallback((kind: ToastKind, message: string, title?: string) => {
    toastSeq.current += 1;
    const id = toastSeq.current;
    const item: ToastItem = { id, kind, message, title };
    setToasts((prev) => [...prev.slice(-3), item]);
    const timer = window.setTimeout(() => {
      toastTimers.current.delete(id);
      setToasts((prev) => prev.filter((entry) => entry.id !== id));
    }, TOAST_DURATION[kind]);
    toastTimers.current.set(id, timer);
  }, []);

  useEffect(() => {
    const timers = toastTimers.current;
    return () => {
      for (const timer of timers.values()) window.clearTimeout(timer);
      timers.clear();
    };
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const next = await client.getBootstrap();
      setBoot(next);
      setNowMs(Date.now());
    } catch (err) {
      setLoadError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [client]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const timer = window.setInterval(() => setNowMs(Date.now()), 30000);
    return () => window.clearInterval(timer);
  }, []);

  // 订阅后端事件：托盘菜单动作后的状态刷新/提示，以及“每次询问”关闭偏好下的 X 关闭请求。
  useEffect(() => {
    const handleEvent = async (event: DesktopEvent) => {
      if (event.type === 'close-requested') {
        closeSeq.current += 1;
        setCloseRequest(closeSeq.current);
        return;
      }
      if (event.type === 'toast') {
        toast(event.level, event.message);
        return;
      }
      if (event.boot) {
        setBoot(event.boot);
        setNowMs(Date.now());
      } else {
        try {
          const next = await clientRef.current.getBootstrap();
          setBoot(next);
          setNowMs(Date.now());
        } catch {
          /* 事件驱动的刷新失败不打扰用户；轮询/手动刷新会补偿 */
        }
      }
      if (event.message) toast('info', event.message);
    };
    return client.subscribe((event) => void handleEvent(event));
  }, [client, toast]);

  // 真实模式下状态由后台会话与事件驱动：每 1.5 秒轮询一次快照（窗口重新获得焦点时立即刷新）。
  // 浏览器预览/测试使用 TS Mock，不启用轮询。
  const bootMode = boot?.mode;
  useEffect(() => {
    if (bootMode !== 'live') return;
    let cancelled = false;
    const tick = async () => {
      try {
        const next = await client.getBootstrap();
        if (!cancelled) {
          setBoot(next);
          setNowMs(Date.now());
        }
      } catch {
        /* 轮询偶发失败不打扰用户；后续轮询或手动操作会再次刷新 */
      }
    };
    const timer = window.setInterval(() => void tick(), 1500);
    const onFocus = () => void tick();
    window.addEventListener('focus', onFocus);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      window.removeEventListener('focus', onFocus);
    };
  }, [bootMode, client]);

  const refresh = useCallback(async () => {
    try {
      const next = await client.getBootstrap();
      setBoot(next);
      setNowMs(Date.now());
    } catch (err) {
      toast('error', `刷新状态失败：${errorMessage(err)}`);
    }
  }, [client, toast]);

  const replaceBoot = useCallback((next: Bootstrap) => {
    setBoot(next);
    setNowMs(Date.now());
  }, []);

  const navigate = useCallback((next: PageKey) => {
    setPage(next);
    if (scrollRef.current) scrollRef.current.scrollTop = 0;
  }, []);

  const value = useMemo<AppContextValue | null>(() => {
    if (!boot) return null;
    return {
      bridge: client,
      boot,
      logs: boot.logs,
      mode: boot.mode,
      page: effectivePage,
      nowMs,
      refresh,
      replaceBoot,
      navigate,
      toast,
      dismissToast,
      toasts,
      pendingNetworkId,
      setPendingNetworkId,
    };
  }, [client, boot, effectivePage, nowMs, refresh, replaceBoot, navigate, toast, dismissToast, toasts, pendingNetworkId]);

  if (!value) {
    return (
      <div className="splash">
        <div className="splash__glow" aria-hidden="true" />
        <Sakura size={260} className="splash__sakura" />
        <div className="splash__card">
          <BrandMark size={64} />
          <div className="splash__brand">
            <span className="splash__name">Game Link</span>
            <span className="splash__sub">鸽链 · 游戏联机中继</span>
          </div>
          {loading ? (
            <div className="splash__loading" role="status">
              <LoaderCircle size={18} className="spin" aria-hidden="true" />
              <span>正在载入网络与配置…</span>
            </div>
          ) : (
            <div className="splash__error" role="alert">
              <CircleAlert size={18} aria-hidden="true" />
              <span>{loadError ?? '无法载入客户端数据'}</span>
            </div>
          )}
          {!loading ? (
            <Button variant="primary" icon={<RotateCcw size={16} />} onClick={() => void load()}>
              重新载入
            </Button>
          ) : null}
        </div>
      </div>
    );
  }

  return (
    <AppContext.Provider value={value}>
      <div className="app">
        <div className="app__backdrop" aria-hidden="true">
          <span className="app__orb app__orb--pink" />
          <span className="app__orb app__orb--violet" />
          <span className="app__orb app__orb--blue" />
        </div>
        <Sidebar page={effectivePage} onNavigate={navigate} />
        <main className="main" aria-label="主内容">
          <div className="main__scroll" ref={scrollRef}>
            <div className="main__inner">
              {effectivePage === 'networks' ? <NetworksPage /> : null}
              {effectivePage === 'virtual-lan' ? <VirtualLanPage /> : null}
              {effectivePage === 'extensions' ? <ExtensionsPage /> : null}
              {effectivePage === 'logs' ? <LogsPage /> : null}
              {effectivePage === 'settings' ? <SettingsPage /> : null}
              {effectivePage === 'about' ? <AboutPage /> : null}
            </div>
          </div>
        </main>
        <ToastStack />
        {closeRequest !== null ? (
          <CloseBehaviorDialog
            requestKey={closeRequest}
            onResolved={() => {
              setCloseRequest(null);
              // 弹窗可能保存了“不再询问”的新偏好：立即刷新界面，使设置页单选项与后端状态一致。
              void refresh();
            }}
          />
        ) : null}
      </div>
    </AppContext.Provider>
  );
}
