import { useEffect, useRef, useState } from 'react';
import {
  Activity,
  CircleAlert,
  Download,
  Eraser,
  Globe,
  LoaderCircle,
  Power,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import type { ExtensionCenter } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { EmptyState } from '../components/EmptyState';
import { ExtTag, type BadgeTone } from '../components/ExtTag';
import { errorMessage } from '../lib/errors';
import { formatClock } from '../lib/format';

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '—';
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

function primaryExtensionStatus(center: ExtensionCenter): { label: string; tone: BadgeTone } {
  const installed = Boolean(center.installedVersion);
  if (!installed) return { label: '未安装', tone: 'muted' };
  if (center.enabled) {
    if (center.helper.state === 'enabled') return { label: '运行中', tone: 'success' };
    if (center.helper.state === 'error') return { label: '已启用（异常）', tone: 'danger' };
    return { label: '已启用（未运行）', tone: 'warning' };
  }
  if (center.helper.serviceInstalled) return { label: '已停用', tone: 'muted' };
  return { label: '已安装', tone: 'info' };
}

/* ------------------------------ 页面主体 ------------------------------ */

/** 扩展页：官方扩展管理（验签清单/在线下载/安装更新/启用停用/卸载）与服务/日志查看。 */
export function ExtensionsPage() {
  const { bridge, boot, refresh, toast } = useApp();
  const center = boot.extensions;
  const [extError, setExtError] = useState<string | null>(null);
  const [extLocalBusy, setExtLocalBusy] = useState(false);
  const [uninstallOpen, setUninstallOpen] = useState(false);
  const [uninstallBusy, setUninstallBusy] = useState(false);
  const autoRefreshedRef = useRef(false);

  const extBusy = center.busy || extLocalBusy;

  // 打开扩展页时在线获取并验签官方清单（仅一次；失败只显示错误，不缓存回退）。
  useEffect(() => {
    if (autoRefreshedRef.current) return;
    if (center.manifestStatus !== 'idle' || center.busy) return;
    autoRefreshedRef.current = true;
    let cancelled = false;
    void (async () => {
      try {
        await bridge.refreshExtensions();
        if (!cancelled) await refresh();
      } catch (err) {
        if (!cancelled) {
          await refresh().catch(() => undefined);
          toast('error', errorMessage(err));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [bridge, center.manifestStatus, center.busy, refresh, toast]);

  const handleRefreshManifest = async () => {
    if (extBusy) return;
    setExtError(null);
    try {
      await bridge.refreshExtensions();
      await refresh();
      toast('success', '官方扩展清单已更新');
    } catch (err) {
      await refresh().catch(() => undefined);
      toast('error', errorMessage(err));
    }
  };

  const runExtAction = async (fn: () => Promise<ExtensionCenter>, successText: string) => {
    if (extBusy) return;
    setExtError(null);
    setExtLocalBusy(true);
    try {
      await fn();
      await refresh();
      toast('success', successText);
    } catch (err) {
      setExtError(errorMessage(err));
      await refresh().catch(() => undefined);
    } finally {
      setExtLocalBusy(false);
    }
  };

  const handleCancel = async () => {
    try {
      await bridge.cancelExtensionOperation();
      await refresh();
    } catch (err) {
      setExtError(errorMessage(err));
    }
  };

  const handleClearLogs = async () => {
    if (extBusy) return;
    try {
      await bridge.clearExtensionLogs();
      await refresh();
    } catch (err) {
      setExtError(errorMessage(err));
    }
  };

  const handleUninstall = async () => {
    if (uninstallBusy) return;
    setUninstallBusy(true);
    setExtError(null);
    try {
      await bridge.uninstallExtension();
      await refresh();
      setUninstallOpen(false);
      toast('success', '扩展已卸载');
    } catch (err) {
      setExtError(errorMessage(err));
      setUninstallOpen(false);
      await refresh().catch(() => undefined);
    } finally {
      setUninstallBusy(false);
    }
  };

  /* ------------------------------ 扩展卡片派生状态 ------------------------------ */

  const installed = Boolean(center.installedVersion);
  const entry = center.extension;
  const status = primaryExtensionStatus(center);
  const clientCompatible = entry ? center.clientVersion === entry.minClientVersion || compareSemverSimple(center.clientVersion, entry.minClientVersion) >= 0 : true;
  const canInstall = !installed && Boolean(entry) && center.platformSupported && clientCompatible;
  const serverUpgradeNeeded = center.serverSupport === 'unsupported';
  const actionErrorText = extError ?? (center.lastError && center.lastError !== center.manifestError ? center.lastError : null);
  const downloading = center.busy && center.stage === 'downloading' && (center.progressTotal ?? 0) > 0;
  const progressPercent = downloading ? Math.min(100, Math.round(((center.progressReceived ?? 0) / (center.progressTotal ?? 1)) * 100)) : 0;
  const showCancel = extLocalBusy && ['fetching', 'downloading', 'verifying', 'extracting', 'installing'].includes(center.stage);
  const displayName = entry?.name ?? '虚拟局域网';
  const displayDesc = entry?.description ?? '通过 Game Link 组起 IPv4 虚拟局域网';
  const showExtensionCard = Boolean(entry) || installed;

  return (
    <div className="page page--extensions">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">扩展</h1>
          <p className="page-header__subtitle">官方签名扩展管理：仅在手动点击后下载、安装、更新或启用。</p>
        </div>
        <div className="page-header__actions">
          <Button
            variant="secondary"
            icon={extBusy && center.stage === 'fetching' ? <LoaderCircle size={16} className="spin" /> : <RefreshCw size={16} />}
            disabled={extBusy}
            onClick={() => void handleRefreshManifest()}
          >
            刷新清单
          </Button>
        </div>
      </header>

      {actionErrorText ? (
        <div className="form-alert" role="alert" data-testid="extension-error">
          <CircleAlert size={16} aria-hidden="true" />
          <span>{actionErrorText}</span>
        </div>
      ) : null}
      {center.manifestStatus === 'error' && center.manifestError ? (
        <div className="form-alert" role="alert" data-testid="manifest-error">
          <CircleAlert size={16} aria-hidden="true" />
          <span>{center.manifestError}</span>
        </div>
      ) : null}

      <section className="settings-card ext-card" aria-labelledby="extension-title" data-testid="extension-card">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--pink" aria-hidden="true">
              <Globe size={19} />
            </span>
            <div>
              <h2 id="extension-title" className="settings-card__title">
                {showExtensionCard ? displayName : '官方扩展'}
              </h2>
              <p className="settings-card__desc">
                {showExtensionCard ? displayDesc : '刷新官方清单后查看可安装的扩展。'}
              </p>
            </div>
          </div>
          {showExtensionCard ? (
            <div className="ext-badges">
              <ExtTag tone={status.tone} testId="extension-status">
                {status.label}
              </ExtTag>
              {installed ? <ExtTag tone="muted">已安装</ExtTag> : <ExtTag tone="muted">未安装</ExtTag>}
              {canInstall ? <ExtTag tone="info">可安装</ExtTag> : null}
              {center.updateAvailable ? <ExtTag tone="warning" testId="extension-update-badge">可更新</ExtTag> : null}
              {center.enabled ? <ExtTag tone="success">已启用</ExtTag> : null}
              {serverUpgradeNeeded ? (
                <ExtTag tone="warning" testId="server-upgrade-badge">
                  需要升级服务端
                </ExtTag>
              ) : null}
            </div>
          ) : null}
        </div>

        {!showExtensionCard ? (
          <EmptyState
            icon={extBusy ? <LoaderCircle size={24} className="spin" /> : <Globe size={24} />}
            title={extBusy ? '正在获取官方扩展清单…' : center.manifestStatus === 'error' ? '官方扩展清单暂不可用' : '尚未获取官方扩展清单'}
            description={extBusy ? '正在校验官方签名，请稍候。' : '点击右上角“刷新清单”在线获取并验证官方签名清单。'}
          />
        ) : (
          <>
            <div className="ext-meta">
              <span>
                <Server size={14} aria-hidden="true" /> 版本 <code>v{entry?.version ?? center.installedVersion}</code>
              </span>
              {entry ? (
                <span>
                  <Download size={14} aria-hidden="true" /> {formatBytes(entry.size)}
                </span>
              ) : null}
              {entry ? (
                <span>
                  <ShieldCheck size={14} aria-hidden="true" /> 需要客户端 / 服务端 ≥ <code>v{entry.minClientVersion}</code> /{' '}
                  <code>v{entry.minServerVersion}</code>
                </span>
              ) : null}
              <span>
                客户端 <code>v{center.clientVersion}</code>
              </span>
            </div>

            {!center.platformSupported ? (
              <p className="v2-panel-note v2-panel-note--warn" role="status">
                当前系统不支持虚拟局域网扩展（仅支持 Windows）。
              </p>
            ) : null}
            {serverUpgradeNeeded ? (
              <div className="v2-note v2-note--warn" data-testid="server-upgrade-notice">
                <CircleAlert size={15} aria-hidden="true" />
                <span>
                  <strong>需要升级服务端：</strong>当前中继服务器不支持虚拟局域网（VLAN）。请将服务端升级到 v0.2.5 或更高版本后再启用本扩展；你仍可以安装或更新扩展文件。
                </span>
              </div>
            ) : null}
            {installed && center.updateAvailable ? (
              <p className="v2-panel-note" data-testid="update-hint">
                已安装 v{center.installedVersion}，官方清单提供 v{entry?.version}。
                {center.enabled ? ' 请先停用扩展后再更新。' : ' 点击“更新”将下载并校验新版本。'}
              </p>
            ) : null}

            {center.busy || extLocalBusy ? (
              <div className="ext-progress" data-testid="extension-progress" role={downloading ? 'progressbar' : 'status'} aria-valuenow={downloading ? progressPercent : undefined} aria-valuemin={downloading ? 0 : undefined} aria-valuemax={downloading ? 100 : undefined}>
                <div className="ext-progress__top">
                  <span>
                    <LoaderCircle size={15} className="spin" aria-hidden="true" /> {center.stageMessage || '正在处理扩展操作…'}
                  </span>
                  {downloading ? (
                    <span className="ext-progress__numbers">
                      {(center.progressReceived ?? 0) >= 1048576
                        ? `${((center.progressReceived ?? 0) / 1048576).toFixed(2)} / ${((center.progressTotal ?? 0) / 1048576).toFixed(2)} MB`
                        : `${formatBytes(center.progressReceived ?? 0)} / ${formatBytes(center.progressTotal ?? 0)}`}
                    </span>
                  ) : null}
                </div>
                {downloading ? (
                  <div className="ext-progress__bar" aria-hidden="true">
                    <span style={{ width: `${progressPercent}%` }} />
                  </div>
                ) : null}
                {showCancel ? (
                  <div className="ext-progress__actions">
                    <Button variant="secondary" size="sm" onClick={() => void handleCancel()}>
                      取消
                    </Button>
                  </div>
                ) : null}
              </div>
            ) : null}

            <div className="ext-actions">
              {canInstall ? (
                <Button
                  variant="primary"
                  icon={<Download size={16} />}
                  disabled={extBusy}
                  loading={extBusy && ['fetching', 'downloading', 'verifying', 'extracting', 'installing'].includes(center.stage)}
                  onClick={() => void runExtAction(() => bridge.installExtension(), '扩展已安装')}
                >
                  安装
                </Button>
              ) : null}
              {installed && center.updateAvailable ? (
                <Button
                  variant="primary"
                  icon={<RefreshCw size={16} />}
                  disabled={extBusy || center.enabled}
                  title={center.enabled ? '请先停用扩展后再更新' : '下载并校验新版本'}
                  onClick={() => void runExtAction(() => bridge.updateExtension(), '扩展已更新')}
                >
                  更新
                </Button>
              ) : null}
              {installed && !center.enabled ? (
                <Button
                  variant="primary"
                  icon={<Power size={16} />}
                  disabled={extBusy || !center.platformSupported || serverUpgradeNeeded}
                  title={serverUpgradeNeeded ? '需要升级服务端' : '安装/启动虚拟局域网服务并启用扩展'}
                  onClick={() => void runExtAction(() => bridge.enableExtension(), '虚拟局域网已启用')}
                >
                  启用
                </Button>
              ) : null}
              {installed && center.enabled ? (
                <Button
                  variant="secondary"
                  icon={<Power size={16} />}
                  disabled={extBusy}
                  onClick={() => void runExtAction(() => bridge.disableExtension(), '虚拟局域网已停用')}
                >
                  停用
                </Button>
              ) : null}
              {installed ? (
                <Button
                  variant="ghost-danger"
                  icon={<Trash2 size={15} />}
                  disabled={extBusy || uninstallBusy}
                  onClick={() => setUninstallOpen(true)}
                >
                  卸载
                </Button>
              ) : null}
            </div>

            {installed ? (
              <div className="ext-helper" data-testid="helper-status">
                <div className="ext-helper__title">
                  <Activity size={15} aria-hidden="true" />
                  <span>服务与虚拟网卡</span>
                </div>
                <dl className="ext-helper__grid">
                  <div>
                    <dt>系统服务</dt>
                    <dd>
                      {center.helper.serviceInstalled
                        ? `已安装${center.helper.serviceVersion ? ` v${center.helper.serviceVersion}` : ''}`
                        : '未安装'}
                    </dd>
                  </div>
                  <div>
                    <dt>helper 连接</dt>
                    <dd>{center.helper.connected ? '已连接' : '未连接'}</dd>
                  </div>
                  <div>
                    <dt>虚拟适配器</dt>
                    <dd>
                      {center.helper.state === 'enabled' && center.helper.ip
                        ? `${center.helper.adapterName || 'GameLink VLAN'} · ${center.helper.ip}/${center.helper.prefixLen ?? 24}`
                        : center.helper.state === 'error'
                          ? '异常'
                          : '未运行'}
                    </dd>
                  </div>
                  {center.helper.subnet ? (
                    <div>
                      <dt>子网 / MTU</dt>
                      <dd>
                        <code>{center.helper.subnet}</code> · {center.helper.mtu ?? '—'}
                      </dd>
                    </div>
                  ) : null}
                  <div>
                    <dt>防火墙规则</dt>
                    <dd>{center.helper.firewallRules} 条（仅房间子网）</dd>
                  </div>
                  <div>
                    <dt>数据包</dt>
                    <dd>
                      收 {center.helper.packetStats.fromTunPackets} · 发 {center.helper.packetStats.toTunPackets} · 丢弃{' '}
                      {center.helper.packetStats.droppedPackets}
                    </dd>
                  </div>
                </dl>
                {center.helper.lastError ? (
                  <p className="ext-helper__error" role="status" data-testid="helper-last-error">
                    {center.helper.lastError}
                  </p>
                ) : null}
              </div>
            ) : null}
          </>
        )}
      </section>

      {/* ------------------------------ 扩展日志（原样展示） ------------------------------ */}
      <section className="settings-card ext-card" aria-labelledby="ext-logs-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--violet" aria-hidden="true">
              <Eraser size={19} />
            </span>
            <div>
              <h2 id="ext-logs-title" className="settings-card__title">
                扩展日志
              </h2>
              <p className="settings-card__desc">扩展管理与虚拟局域网服务的原始日志与错误，仅保存在本机。</p>
            </div>
          </div>
          <Button variant="ghost" size="sm" icon={<Eraser size={14} />} disabled={center.logs.length === 0 || extBusy} onClick={() => void handleClearLogs()}>
            清空日志
          </Button>
        </div>
        <div className="ext-logs" data-testid="extension-logs" aria-live="off">
          {center.logs.length === 0 ? (
            <p className="ext-muted">暂无扩展日志。</p>
          ) : (
            <ol className="ext-log-list">
              {center.logs.map((log) => (
                <li key={log.id} className={`ext-log ext-log--${log.level}`} data-testid="extension-log" data-level={log.level} data-source={log.source}>
                  <time className="ext-log__time">{formatClock(log.ts)}</time>
                  <span className="ext-log__level">{log.level === 'success' ? '成功' : log.level === 'error' ? '错误' : log.level === 'warn' ? '警告' : log.level === 'debug' ? '调试' : '信息'}</span>
                  <span className="ext-log__source">{log.source === 'helper' ? 'helper' : '扩展管理'}</span>
                  <span className="ext-log__msg">{log.message}</span>
                </li>
              ))}
            </ol>
          )}
        </div>
      </section>

      {uninstallOpen ? (
        <ConfirmDialog
          title="卸载虚拟局域网扩展？"
          message="将停用虚拟局域网并断开当前连接，然后移除系统服务与本机扩展文件。"
          detail="卸载后已加入的虚拟局域网租约不再转发；如需恢复请重新安装并启用。此操作不可撤销。"
          confirmLabel="卸载扩展"
          tone="danger"
          icon={<Trash2 size={20} />}
          busy={uninstallBusy}
          onConfirm={() => void handleUninstall()}
          onCancel={() => {
            if (!uninstallBusy) setUninstallOpen(false);
          }}
        />
      ) : null}
    </div>
  );
}

/** 轻量语义化版本比较（仅用于展示层判断客户端版本是否满足清单最低要求）。 */
function compareSemverSimple(a: string, b: string): number {
  const pa = a.split('.').map((part) => Number(part) || 0);
  const pb = b.split('.').map((part) => Number(part) || 0);
  for (let i = 0; i < 3; i += 1) {
    const diff = (pa[i] ?? 0) - (pb[i] ?? 0);
    if (diff !== 0) return diff > 0 ? 1 : -1;
  }
  return 0;
}
