import { useMemo, useState } from 'react';
import {
  Check,
  ChevronDown,
  CircleAlert,
  CircleCheck,
  Copy,
  Eraser,
  Info,
  Search,
  Terminal,
  TriangleAlert,
  X,
} from 'lucide-react';
import { bridge } from '../api';
import type { LogEntry, LogLevel } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { EmptyState } from '../components/EmptyState';
import { useCopy } from '../hooks/useCopy';
import { errorMessage } from '../lib/errors';
import { formatDateTime, formatLogTime } from '../lib/format';

const LEVEL_META: Record<LogLevel, { label: string; icon: typeof Info }> = {
  info: { label: '信息', icon: Info },
  success: { label: '成功', icon: CircleCheck },
  warn: { label: '警告', icon: TriangleAlert },
  error: { label: '错误', icon: CircleAlert },
};

const LEVELS: LogLevel[] = ['info', 'success', 'warn', 'error'];

type LevelFilter = 'all' | LogLevel;

function matchesScope(log: LogEntry, scope: string): boolean {
  if (scope === 'all') return true;
  if (scope === 'system') return log.networkId === '';
  return log.networkId === scope;
}

/** 日志页：按级别/范围/关键词筛选，最新在前；支持复制当前视图与清空日志。 */
export function LogsPage() {
  const { boot, logs, refresh, toast, nowMs } = useApp();
  const [level, setLevel] = useState<LevelFilter>('all');
  const [scope, setScope] = useState('all');
  const [query, setQuery] = useState('');
  const [confirmClear, setConfirmClear] = useState(false);
  const [clearing, setClearing] = useState(false);
  const { copiedKey, copy } = useCopy();

  const scopeOptions = useMemo(() => {
    const seen = new Set<string>();
    const options: Array<{ value: string; label: string }> = [
      { value: 'all', label: '全部范围' },
      { value: 'system', label: '系统' },
    ];
    for (const network of boot.networks) {
      seen.add(network.id);
      options.push({ value: network.id, label: network.name });
    }
    for (const log of logs) {
      if (log.networkId && !seen.has(log.networkId)) {
        seen.add(log.networkId);
        options.push({ value: log.networkId, label: log.networkName });
      }
    }
    return options;
  }, [boot.networks, logs]);

  const hasActiveFilters = level !== 'all' || scope !== 'all' || query.trim() !== '';
  const clearFilters = () => {
    setLevel('all');
    setScope('all');
    setQuery('');
  };

  const base = useMemo(() => {
    const q = query.trim().toLowerCase();
    return logs
      .filter((log) => matchesScope(log, scope))
      .filter((log) => !q || log.message.toLowerCase().includes(q) || log.networkName.toLowerCase().includes(q))
      .sort((a, b) => b.ts - a.ts);
  }, [logs, scope, query]);

  const counts = useMemo(() => {
    const result: Record<LevelFilter, number> = { all: base.length, info: 0, success: 0, warn: 0, error: 0 };
    for (const log of base) result[log.level] += 1;
    return result;
  }, [base]);

  const rows = useMemo(() => (level === 'all' ? base : base.filter((log) => log.level === level)), [base, level]);

  const handleCopy = async () => {
    if (rows.length === 0) return;
    const ordered = [...rows].sort((a, b) => a.ts - b.ts);
    const text = ordered
      .map((log) => `[${formatDateTime(log.ts)}] [${LEVEL_META[log.level].label}] [${log.networkName}] ${log.message}`)
      .join('\r\n');
    const ok = await copy(text, 'logs');
    if (ok) toast('success', `已复制 ${rows.length} 条日志到剪贴板`);
    else toast('error', '复制失败，请稍后重试');
  };

  const handleClear = async () => {
    if (clearing) return;
    setClearing(true);
    try {
      await bridge.clearLogs();
      await refresh();
      setConfirmClear(false);
      toast('success', '日志已清空');
    } catch (err) {
      toast('error', errorMessage(err));
      setConfirmClear(false);
    } finally {
      setClearing(false);
    }
  };

  return (
    <div className="page page--logs">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">运行日志</h1>
          <p className="page-header__subtitle">查看中继连接、房间事件与成员动态。日志只保存在本机，不会上传。</p>
        </div>
        <div className="page-header__actions">
          <Button
            variant="secondary"
            icon={copiedKey === 'logs' ? <Check size={16} /> : <Copy size={16} />}
            onClick={handleCopy}
            disabled={rows.length === 0}
          >
            {copiedKey === 'logs' ? '已复制' : '复制当前日志'}
          </Button>
          <Button
            variant="ghost-danger"
            icon={<Eraser size={16} />}
            onClick={() => setConfirmClear(true)}
            disabled={logs.length === 0}
          >
            清空日志
          </Button>
        </div>
      </header>

      <div className="log-controls">
        <div className="log-levels" role="group" aria-label="按级别筛选日志">
          <button
            type="button"
            className={`log-filter ${level === 'all' ? 'is-active' : ''}`}
            aria-pressed={level === 'all'}
            onClick={() => setLevel('all')}
          >
            全部
            <span className="log-filter__count">{counts.all}</span>
          </button>
          {LEVELS.map((item) => {
            const meta = LEVEL_META[item];
            const Icon = meta.icon;
            return (
              <button
                key={item}
                type="button"
                className={`log-filter log-filter--${item} ${level === item ? 'is-active' : ''}`}
                aria-pressed={level === item}
                onClick={() => setLevel(item)}
              >
                <Icon size={14} aria-hidden="true" />
                {meta.label}
                <span className="log-filter__count">{counts[item]}</span>
              </button>
            );
          })}
        </div>

        <div className="log-tools">
          <div className="select-wrap select-wrap--compact">
            <select
              className="input select select--compact"
              aria-label="按网络范围筛选日志"
              value={scope}
              onChange={(event) => setScope(event.target.value)}
            >
              {scopeOptions.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
            <ChevronDown size={15} className="select-wrap__icon" aria-hidden="true" />
          </div>
          <div className="search-box">
            <Search size={15} className="search-box__icon" aria-hidden="true" />
            <input
              type="search"
              className="input search-box__input"
              aria-label="搜索日志"
              placeholder="搜索日志内容或网络…"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
            {query ? (
              <button
                type="button"
                className="search-box__clear"
                aria-label="清空搜索关键词"
                onClick={() => setQuery('')}
              >
                <X size={14} />
              </button>
            ) : null}
          </div>
        </div>
      </div>

      <section className="log-panel" aria-label="日志列表">
        <div className="log-panel__bar">
          <span className="log-panel__dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span className="log-panel__name">gamelink.log</span>
          <span className="log-panel__meta">
            {hasActiveFilters ? `显示 ${rows.length} 条 · 共 ${logs.length} 条` : `共 ${logs.length} 条 · 最新在前`}
          </span>
        </div>

        {rows.length === 0 ? (
          <EmptyState
            variant="page"
            icon={<Terminal size={28} />}
            title={logs.length === 0 ? '还没有日志' : '没有符合条件的日志'}
            description={
              logs.length === 0
                ? '日志已被清空。之后开启网络、添加映射、邀请成员等操作都会在这里留下记录。'
                : '试试调整级别、范围或搜索关键词。'
            }
            action={
              hasActiveFilters ? (
                <Button variant="secondary" onClick={clearFilters}>
                  清除筛选条件
                </Button>
              ) : undefined
            }
          />
        ) : (
          <ol className="log-list" aria-live="off">
            {rows.map((log) => {
              const meta = LEVEL_META[log.level];
              const Icon = meta.icon;
              return (
                <li key={log.id} className={`log-row log-row--${log.level}`} data-level={log.level}>
                  <time className="log-row__time" dateTime={new Date(log.ts).toISOString()}>
                    {formatLogTime(log.ts, nowMs)}
                  </time>
                  <span className={`log-level log-level--${log.level}`}>
                    <Icon size={13} aria-hidden="true" />
                    {meta.label}
                  </span>
                  <span
                    className={`log-scope ${log.networkId ? '' : 'log-scope--system'}`}
                    title={log.networkId ? `网络 ID：${log.networkId}` : '系统日志'}
                  >
                    {log.networkId ? log.networkName : '系统'}
                  </span>
                  <span className="log-row__msg">{log.message}</span>
                </li>
              );
            })}
          </ol>
        )}
      </section>

      {confirmClear ? (
        <ConfirmDialog
          title="清空全部日志？"
          message="将清空本机保存的全部运行日志，包括中继连接记录与成员动态。"
          detail="清空后无法恢复；之后的网络操作仍会产生新的日志。"
          confirmLabel="清空日志"
          tone="danger"
          icon={<Eraser size={20} />}
          busy={clearing}
          onConfirm={handleClear}
          onCancel={() => {
            if (!clearing) setConfirmClear(false);
          }}
        />
      ) : null}
    </div>
  );
}
