import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  CheckCircle2,
  CircleAlert,
  LogIn,
  LogOut,
  Network as NetworkIcon,
  Pencil,
  Plus,
  RefreshCw,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import type { Network, VLANLease, VLANRoom } from '../api/types';
import { ROLE_GUEST, ROLE_HOST, ROLE_LABEL } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { EmptyState } from '../components/EmptyState';
import { ExtTag } from '../components/ExtTag';
import { errorMessage } from '../lib/errors';
import { VLANRoomModal } from '../features/extensions/VLANRoomModal';

type LeaseMode = 'auto' | 'static';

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

/* ------------------------------ 房间卡片（房间管理 + 加入/离开 + 静态 IP + 租约） ------------------------------ */

interface RoomCardProps {
  network: Network;
  vlan: NonNullable<Network['vlan']>;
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

/** 虚拟局域网页：房间/租约查看与管理（独立页面；仅在已安装扩展时由侧边栏和 App 路由开放）。 */
export function VirtualLanPage() {
  const { bridge, boot, refresh, toast, navigate } = useApp();
  const center = boot.extensions;
  const installed = Boolean(center.installedVersion);
  const [selectedNetworkId, setSelectedNetworkId] = useState(() => boot.networks[0]?.id ?? '');
  const [vlanError, setVlanError] = useState<string | null>(null);
  const [vlanBusy, setVlanBusy] = useState(false);
  const [roomModal, setRoomModal] = useState<{ room?: VLANRoom } | null>(null);
  const [deleteRoomTarget, setDeleteRoomTarget] = useState<VLANRoom | null>(null);
  const [deleteRoomBusy, setDeleteRoomBusy] = useState(false);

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

  return (
    <div className="page page--virtual-lan" data-testid="virtual-lan-page">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">虚拟局域网</h1>
          <p className="page-header__subtitle">在同一网络的成员之间组建 IPv4 虚拟局域网；不提供互联网出口或默认网关。</p>
        </div>
      </header>

      {installed && !center.enabled ? (
        <div className="v2-note v2-note--warn vlan-not-enabled-note" role="status" data-testid="vlan-not-enabled-notice">
          <CircleAlert size={15} aria-hidden="true" />
          <span className="vlan-not-enabled-note__text">扩展已安装但尚未启用，请在「扩展」页启用后收发房间流量</span>
          <Button variant="secondary" size="sm" onClick={() => navigate('extensions')}>
            前往扩展页
          </Button>
        </div>
      ) : null}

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
                        <p className="ext-my-lease__hint">已加入房间；在「扩展」页启用「虚拟局域网」扩展后，本机才能收发房间流量。</p>
                      )
                    ) : (
                      <p className="ext-my-lease__hint">已加入房间；在「扩展」页安装并启用「虚拟局域网」扩展后，本机才能收发房间流量。</p>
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
    </div>
  );
}
