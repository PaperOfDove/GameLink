import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  Activity,
  CheckCircle2,
  CircleAlert,
  Download,
  Eraser,
  Globe,
  LoaderCircle,
  LogIn,
  LogOut,
  Network as NetworkIcon,
  Pencil,
  Plus,
  Power,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import type { ExtensionCenter, Network, VLANLease, VLANRoom, VLANStatus } from '../api/types';
import { ROLE_GUEST, ROLE_HOST, ROLE_LABEL } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { EmptyState } from '../components/EmptyState';
import { errorMessage } from '../lib/errors';
import { formatClock } from '../lib/format';
import { VLANRoomModal } from '../features/extensions/VLANRoomModal';

type BadgeTone = 'success' | 'muted' | 'warning' | 'danger' | 'info';
type LeaseMode = 'auto' | 'static';

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '—';
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

function leaseModeLabel(mode: string): string {
  return mode === 'static' ? '静态 IP' : '自动分配';
}

function isOwnLease(network: Network, lease: VLANLease): boolean {
  if (network.role === ROLE_HOST) return lease.ownerType === 'host';
  return lease.ownerType === 'member' && network.myMemberId !== '' && lease.ownerId === network.myMemberId;
}

function leaseOwnerLabel(network: Network, lease: VLANLease): string {
  if (lease.ownerType === 'host') {
    const name = (network.host.nickname || network.host.deviceName || '房主').trim();
    return `${name}（房主）`;
  }
  const member = network.members.find((m) => m.memberId === lease.ownerId);
  if (!member) return '已离开的成员';
  const name = (member.nickname || member.deviceName || '成员').trim();
  return `${name}（${ROLE_LABEL[member.role]}）`;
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

/* ------------------------------ 扩展卡片徽标 ------------------------------ */

function ExtTag({ tone, children, testId }: { tone: BadgeTone; children: ReactNode; testId?: string }) {
  return (
    <span className={`v2-tag v2-tag--${tone}`} data-testid={testId}>
      {children}
    </span>
  );
}

/* ------------------------------ 房间卡片（房间管理 + 加入/离开 + 静态 IP + 租约） ------------------------------ */

interface RoomCardProps {
  network: Network;
  vlan: VLANStatus;
  room: VLANRoom;
  busy: boolean;
  onEdit: (room: VLANRoom) => void;
  onDelete: (room: VLANRoom) => void;
  onJoin: (room: VLANRoom, mode: LeaseMode, ip: string) => void;
  onChangeLease: (room: VLANRoom, mode: LeaseMode, ip: string) => void;
  onLeave: (room: VLANRoom) => void;
}

function RoomCardView({ network, vlan, room, busy, onEdit, onDelete, onJoin, onChangeLease, onLeave }: RoomCardProps) {
  const mine = vlan.myLease && vlan.myLease.roomId === room.roomId;
  const [mode, setMode] = useState<LeaseMode>(() => (mine && vlan.myLease?.mode === 'static' ? 'static' : 'auto'));
  const [ip, setIp] = useState(() => (mine && vlan.myLease?.mode === 'static' ? vlan.myLease.ip : ''));

  // 自身租约被服务端快照校正/切换后，同步输入默认值。
  const myLeaseRoom = mine ? vlan.myLease?.roomId : '';
  const myLeaseMode = mine ? vlan.myLease?.mode : '';
  const myLeaseIP = mine ? vlan.myLease?.ip : '';
  useEffect(() => {
    if (mine) {
      setMode(myLeaseMode === 'static' ? 'static' : 'auto');
      setIp(myLeaseMode === 'static' ? (myLeaseIP ?? '') : '');
    } else {
      setMode('auto');
      setIp('');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [myLeaseRoom, myLeaseMode, myLeaseIP]);

  const leases = vlan.leases.filter((l) => l.roomId === room.roomId);
  const hasOtherLease = vlan.myLease !== null && vlan.myLease !== undefined && vlan.myLease.roomId !== room.roomId;
  const isGuest = network.role === ROLE_GUEST;
  const canJoinHere = vlan.canJoin && !hasOtherLease;
  const needsIp = mode === 'static' && ip.trim() === '';
  const staticRange = room.staticStart && room.staticEnd ? `${room.staticStart} – ${room.staticEnd}` : '未单独指定（自动池之外的可用主机地址）';

  return (
    <li className={`ext-room ${mine ? 'is-current' : ''}`} data-testid={`vlan-room-${room.name}`} data-room-id={room.roomId}>
      <div className="ext-room__head">
        <div className="ext-room__title">
          <h4>{room.name}</h4>
          {mine ? <ExtTag tone="success">当前房间</ExtTag> : null}
          {!room.staticStart ? <ExtTag tone="muted">无静态范围</ExtTag> : null}
        </div>
        {vlan.canManageRooms ? (
          <div className="ext-room__tools">
            <Button
              variant="ghost"
              size="sm"
              icon={<Pencil size={14} />}
              disabled={busy}
              aria-label={`编辑房间：${room.name}`}
              onClick={() => onEdit(room)}
            >
              编辑
            </Button>
            <Button
              variant="ghost-danger"
              size="sm"
              icon={<Trash2 size={14} />}
              disabled={busy}
              aria-label={`删除房间：${room.name}`}
              onClick={() => onDelete(room)}
            >
              删除
            </Button>
          </div>
        ) : null}
      </div>

      <dl className="ext-room__facts">
        <div>
          <dt>子网</dt>
          <dd>
            <code>{room.subnet}</code>
          </dd>
        </div>
        <div>
          <dt>自动分配池</dt>
          <dd>
            <code>{room.poolStart}</code> – <code>{room.poolEnd}</code>
          </dd>
        </div>
        <div>
          <dt>静态范围</dt>
          <dd>{room.staticStart && room.staticEnd ? <><code>{staticRange}</code></> : staticRange}</dd>
        </div>
      </dl>

      <div className="ext-room__leases">
        <div className="ext-room__leases-title">
          <span>房间成员与租约</span>
          <span className="count-chip">{leases.length}</span>
        </div>
        {leases.length === 0 ? (
          <p className="ext-muted">暂无成员加入此房间。</p>
        ) : (
          <div className="v2-table-wrap">
            <table className="v2-table ext-lease-table">
              <thead>
                <tr>
                  <th scope="col">IP 地址</th>
                  <th scope="col">成员</th>
                  <th scope="col">分配方式</th>
                </tr>
              </thead>
              <tbody>
                {leases.map((lease) => {
                  const own = isOwnLease(network, lease);
                  return (
                    <tr key={`${lease.roomId}:${lease.ownerType}:${lease.ownerId}`} data-testid={`vlan-lease-${lease.ip}`}>
                      <td>
                        <code>{lease.ip}</code>
                        {own ? (
                          <span className="v2-self-chip" data-testid="lease-self-chip">
                            本机
                          </span>
                        ) : null}
                      </td>
                      <td>{leaseOwnerLabel(network, lease)}</td>
                      <td>{leaseModeLabel(lease.mode)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {vlan.canJoin && !isGuest ? (
        <div className="ext-room__join">
          {mine ? (
            <div className="ext-inline-fields">
              <label className="ext-inline-field">
                <span>分配方式</span>
                <select
                  className="input select ext-select-sm"
                  aria-label={`分配方式：${room.name}`}
                  value={mode}
                  disabled={busy}
                  onChange={(event) => setMode(event.target.value as LeaseMode)}
                >
                  <option value="auto">自动分配</option>
                  <option value="static">静态 IP</option>
                </select>
              </label>
              {mode === 'static' ? (
                <label className="ext-inline-field">
                  <span>静态 IP</span>
                  <input
                    className="input input--mono ext-input-sm"
                    aria-label={`静态 IP：${room.name}`}
                    value={ip}
                    placeholder="例如 10.42.0.100"
                    spellCheck={false}
                    autoComplete="off"
                    disabled={busy}
                    onChange={(event) => setIp(event.target.value)}
                  />
                </label>
              ) : null}
              <Button
                variant="soft"
                size="sm"
                icon={<CheckCircle2 size={14} />}
                disabled={busy || needsIp}
                onClick={() => onChangeLease(room, mode, ip.trim())}
              >
                变更租约
              </Button>
              <Button
                variant="ghost-danger"
                size="sm"
                icon={<LogOut size={14} />}
                disabled={busy}
                onClick={() => onLeave(room)}
              >
                离开房间
              </Button>
            </div>
          ) : hasOtherLease ? (
            <p className="ext-room__hint">你已在其他房间持有租约；请先离开当前房间后再加入这里。</p>
          ) : (
            <div className="ext-inline-fields">
              <label className="ext-inline-field">
                <span>分配方式</span>
                <select
                  className="input select ext-select-sm"
                  aria-label={`分配方式：${room.name}`}
                  value={mode}
                  disabled={busy || !canJoinHere}
                  onChange={(event) => setMode(event.target.value as LeaseMode)}
                >
                  <option value="auto">自动分配</option>
                  <option value="static">静态 IP</option>
                </select>
              </label>
              {mode === 'static' ? (
                <label className="ext-inline-field">
                  <span>静态 IP</span>
                  <input
                    className="input input--mono ext-input-sm"
                    aria-label={`静态 IP：${room.name}`}
                    value={ip}
                    placeholder={room.staticStart ? `例如 ${room.staticStart}` : '例如 10.42.0.100'}
                    spellCheck={false}
                    autoComplete="off"
                    disabled={busy || !canJoinHere}
                    onChange={(event) => setIp(event.target.value)}
                  />
                </label>
              ) : null}
              <Button
                variant="primary"
                size="sm"
                icon={<LogIn size={14} />}
                disabled={busy || !canJoinHere || needsIp}
                title={hasOtherLease ? '请先离开当前房间' : '加入此房间并获取租约'}
                onClick={() => onJoin(room, mode, ip.trim())}
              >
                加入房间
              </Button>
            </div>
          )}
        </div>
      ) : null}
    </li>
  );
}

/* ------------------------------ 页面主体 ------------------------------ */

/** 扩展页：官方扩展管理（验签清单/在线下载/安装更新/启用停用/卸载）+ 虚拟局域网房间/租约管理。 */
export function ExtensionsPage() {
  const { bridge, boot, refresh, toast } = useApp();
  const center = boot.extensions;
  const [selectedNetworkId, setSelectedNetworkId] = useState(() => boot.networks[0]?.id ?? '');
  const [extError, setExtError] = useState<string | null>(null);
  const [extLocalBusy, setExtLocalBusy] = useState(false);
  const [vlanError, setVlanError] = useState<string | null>(null);
  const [vlanBusy, setVlanBusy] = useState(false);
  const [roomModal, setRoomModal] = useState<{ room?: VLANRoom } | null>(null);
  const [deleteRoomTarget, setDeleteRoomTarget] = useState<VLANRoom | null>(null);
  const [deleteRoomBusy, setDeleteRoomBusy] = useState(false);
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

  const network = useMemo(
    () => boot.networks.find((n) => n.id === selectedNetworkId) ?? boot.networks[0],
    [boot.networks, selectedNetworkId],
  );
  const vlan = network?.vlan;

  const ensureSelected = useCallback(() => {
    if (network && network.id !== selectedNetworkId) setSelectedNetworkId(network.id);
  }, [network, selectedNetworkId]);
  useEffect(() => {
    if (boot.networks.length > 0 && !boot.networks.some((n) => n.id === selectedNetworkId)) {
      setSelectedNetworkId(boot.networks[0]!.id);
    }
  }, [boot.networks, selectedNetworkId]);

  const runVLAN = async (fn: () => Promise<Network>, successText: string) => {
    if (vlanBusy || !network) return;
    setVlanError(null);
    setVlanBusy(true);
    try {
      await fn();
      await refresh();
      ensureSelected();
      toast('success', successText);
    } catch (err) {
      setVlanError(errorMessage(err));
    } finally {
      setVlanBusy(false);
    }
  };

  const handleRefreshVLAN = () =>
    runVLAN(() => bridge.refreshVLAN({ networkId: network!.id }), '已刷新房间与租约');

  const handleJoin = (room: VLANRoom, mode: LeaseMode, ip: string) =>
    void runVLAN(
      () =>
        bridge.joinVLAN({
          networkId: network!.id,
          roomId: room.roomId,
          mode,
          ...(mode === 'static' ? { requestedIp: ip } : {}),
        }),
      `已加入房间「${room.name}」`,
    );

  const handleChangeLease = (room: VLANRoom, mode: LeaseMode, ip: string) =>
    void runVLAN(
      () =>
        bridge.requestVLANLease({
          networkId: network!.id,
          roomId: room.roomId,
          mode,
          ...(mode === 'static' ? { requestedIp: ip } : {}),
        }),
      '租约已更新',
    );

  const handleLeave = (room: VLANRoom) =>
    void runVLAN(() => bridge.leaveVLAN({ networkId: network!.id, roomId: room.roomId }), `已离开房间「${room.name}」`);

  const handleDeleteRoom = async () => {
    if (!deleteRoomTarget || deleteRoomBusy || !network) return;
    setDeleteRoomBusy(true);
    setVlanError(null);
    try {
      await bridge.deleteVLANRoom({ networkId: network.id, roomId: deleteRoomTarget.roomId });
      await refresh();
      toast('success', `已删除房间「${deleteRoomTarget.name}」`);
      setDeleteRoomTarget(null);
    } catch (err) {
      setVlanError(errorMessage(err));
      setDeleteRoomTarget(null);
    } finally {
      setDeleteRoomBusy(false);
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
          <p className="page-header__subtitle">官方签名扩展与虚拟局域网房间。仅在手动点击后下载、安装或更新。</p>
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

      {/* ------------------------------ 虚拟局域网房间/租约 ------------------------------ */}
      <section className="settings-card ext-card" aria-labelledby="vlan-title" data-testid="vlan-section">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--blue" aria-hidden="true">
              <NetworkIcon size={19} />
            </span>
            <div>
              <h2 id="vlan-title" className="settings-card__title">
                虚拟局域网房间
              </h2>
              <p className="settings-card__desc">在同一网络的成员之间组建 IPv4 虚拟局域网；不提供互联网出口或默认网关。</p>
            </div>
          </div>
          {network && vlan?.supported && vlan.connected ? (
            <Button
              variant="secondary"
              size="sm"
              icon={<RefreshCw size={14} />}
              disabled={vlanBusy}
              onClick={() => void handleRefreshVLAN()}
            >
              刷新房间
            </Button>
          ) : null}
        </div>

        {boot.networks.length === 0 ? (
          <EmptyState
            icon={<NetworkIcon size={24} />}
            title="还没有网络"
            description="创建或加入网络后，即可在这里管理虚拟局域网房间与租约。"
          />
        ) : (
          <>
            <div className="ext-vlan-toolbar">
              <label className="ext-inline-field">
                <span>网络</span>
                <select
                  className="input select ext-network-select"
                  aria-label="选择虚拟局域网网络"
                  value={network?.id ?? ''}
                  onChange={(event) => {
                    setSelectedNetworkId(event.target.value);
                    setVlanError(null);
                  }}
                >
                  {boot.networks.map((n) => (
                    <option key={n.id} value={n.id}>
                      {n.name}（{ROLE_LABEL[n.role]}）
                    </option>
                  ))}
                </select>
              </label>
              {network ? (
                <span className={`v2-tag ${network.status === 'online' ? 'v2-tag--success' : 'v2-tag--muted'}`} data-testid="vlan-network-state">
                  {network.status === 'online' ? '网络在线' : '网络离线'}
                </span>
              ) : null}
              {vlan?.supported && vlan.capability ? (
                <span className="ext-muted">
                  MTU {vlan.capability.mtu} · 每网络最多 {vlan.capability.maxRoomsPerNetwork} 个房间 · 每房间最多 {vlan.capability.maxLeasesPerRoom} 个租约
                </span>
              ) : null}
            </div>

            {vlanError ? (
              <div className="form-alert" role="alert" data-testid="vlan-error">
                <CircleAlert size={16} aria-hidden="true" />
                <span>{vlanError}</span>
              </div>
            ) : null}

            {!network || !vlan ? (
              <p className="v2-panel-note">正在读取虚拟局域网状态…</p>
            ) : !vlan.capabilityKnown ? (
              <p className="v2-panel-note">正在获取服务端虚拟局域网能力…</p>
            ) : !vlan.supported ? (
              <div className="v2-note v2-note--warn" role="status" data-testid="server-upgrade-notice-vlan">
                <CircleAlert size={15} aria-hidden="true" />
                <span>
                  <strong>需要升级服务端：</strong>当前中继服务器不支持虚拟局域网（VLAN）。请将服务端升级到 v0.2.5 或更高版本后再创建或加入房间。
                  {vlan.unsupportedReason ? <span className="ext-raw-reason">{vlan.unsupportedReason}</span> : null}
                </span>
              </div>
            ) : !vlan.connected ? (
              <div className="v2-note v2-note--warn" role="status" data-testid="vlan-offline-notice">
                <CircleAlert size={15} aria-hidden="true" />
                <span>网络当前离线：重新连接后才能管理房间、加入房间或变更租约。</span>
              </div>
            ) : !vlan.synced && !vlan.stateKnown ? (
              <p className="v2-panel-note" role="status">
                正在同步房间与租约…
              </p>
            ) : (
              <>
                {network.role === ROLE_GUEST ? (
                  <div className="v2-note v2-note--info" data-testid="vlan-guest-note">
                    <ShieldCheck size={15} aria-hidden="true" />
                    <span>访客不能加入房间或更改租约，只能查看房间与成员租约列表。</span>
                  </div>
                ) : null}

                {vlan.myLease && vlan.myRoom ? (
                  <div className="ext-my-lease" data-testid="my-vlan-lease">
                    <div className="ext-my-lease__main">
                      <span className="ext-my-lease__label">本机租约</span>
                      <code className="ext-my-lease__ip">{vlan.myLease.ip}</code>
                      <span className="ext-my-lease__room">房间：{vlan.myRoom.name}</span>
                      <ExtTag tone="success">{leaseModeLabel(vlan.myLease.mode)}</ExtTag>
                      {vlan.connected && vlan.active ? <ExtTag tone="success">可收发</ExtTag> : <ExtTag tone="muted">当前不转发</ExtTag>}
                    </div>
                    {!vlan.active && vlan.connected && network.role !== ROLE_GUEST ? (
                      <p className="ext-my-lease__hint">租约尚未生效，正在等待状态同步。</p>
                    ) : null}
                    {installed ? (
                      center.enabled && center.helper.state === 'enabled' ? (
                        <p className="ext-my-lease__hint">
                          <CheckCircle2 size={14} aria-hidden="true" /> 扩展运行中：本机虚拟网卡已就绪，可收发房间流量。
                        </p>
                      ) : center.enabled ? (
                        <p className="ext-my-lease__hint">
                          扩展已启用，但虚拟网卡尚未运行{center.helper.lastError ? `：${center.helper.lastError}` : '，正在等待服务就绪。'}
                        </p>
                      ) : (
                        <p className="ext-my-lease__hint">已加入房间；启用上方「虚拟局域网」扩展后，本机才能收发房间流量。</p>
                      )
                    ) : (
                      <p className="ext-my-lease__hint">已加入房间；安装并启用上方「虚拟局域网」扩展后，本机才能收发房间流量。</p>
                    )}
                  </div>
                ) : (
                  <p className="ext-muted ext-my-lease-none" data-testid="no-my-vlan-lease">
                    你尚未加入任何房间。{network.role !== ROLE_GUEST ? '可加入下方房间获取自动或静态 IPv4 租约。' : ''}
                  </p>
                )}

                <div className="ext-rooms-head">
                  <div className="ext-rooms-head__title">
                    <h3>房间</h3>
                    <span className="count-chip">{vlan.rooms.length}</span>
                  </div>
                  {vlan.canManageRooms ? (
                    <Button variant="primary" size="sm" icon={<Plus size={15} />} disabled={vlanBusy} onClick={() => setRoomModal({})}>
                      新建房间
                    </Button>
                  ) : null}
                </div>

                {vlan.rooms.length === 0 ? (
                  <EmptyState
                    icon={<NetworkIcon size={24} />}
                    title="还没有房间"
                    description={vlan.canManageRooms ? '创建第一个房间并设置子网与地址池，成员即可加入获取租约。' : '等待房主或管理员创建房间。'}
                  />
                ) : (
                  <ul className="ext-rooms" aria-label="虚拟局域网房间列表">
                    {vlan.rooms.map((room) => (
                      <RoomCardView
                        key={room.roomId}
                        network={network}
                        vlan={vlan}
                        room={room}
                        busy={vlanBusy}
                        onEdit={(target) => setRoomModal({ room: target })}
                        onDelete={(target) => setDeleteRoomTarget(target)}
                        onJoin={handleJoin}
                        onChangeLease={handleChangeLease}
                        onLeave={handleLeave}
                      />
                    ))}
                  </ul>
                )}
              </>
            )}
          </>
        )}
      </section>

      {roomModal && network && vlan ? (
        <VLANRoomModal
          network={network}
          rooms={vlan.rooms}
          maxRooms={vlan.capability?.maxRoomsPerNetwork ?? 8}
          room={roomModal.room}
          onClose={() => setRoomModal(null)}
          onSaved={(updated) => {
            if (network.id !== selectedNetworkId) setSelectedNetworkId(updated.id);
          }}
        />
      ) : null}

      {deleteRoomTarget ? (
        <ConfirmDialog
          title={`删除房间「${deleteRoomTarget.name}」？`}
          message="将删除该房间及其全部成员租约，房间内的虚拟局域网连接会立即中断。"
          detail="此操作不可撤销；释放的 IP 地址之后可能被重新分配。"
          confirmLabel="删除房间"
          tone="danger"
          icon={<Trash2 size={20} />}
          busy={deleteRoomBusy}
          onConfirm={() => void handleDeleteRoom()}
          onCancel={() => {
            if (!deleteRoomBusy) setDeleteRoomTarget(null);
          }}
        />
      ) : null}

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
