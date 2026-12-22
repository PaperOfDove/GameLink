import { useEffect, useState, type FormEvent } from 'react';
import {
  Fingerprint,
  KeyRound,
  MonitorSmartphone,
  Pencil,
  Plus,
  RadioTower,
  RotateCcw,
  Server,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  Waypoints,
} from 'lucide-react';
import { bridge } from '../api';
import type { ServerProfile } from '../api/types';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { DemoBanner } from '../components/DemoBanner';
import { EmptyState } from '../components/EmptyState';
import { Switch } from '../components/Switch';
import { FingerprintConfirmModal } from '../features/settings/FingerprintConfirmModal';
import { ServerFormModal } from '../features/settings/ServerFormModal';
import { errorMessage } from '../lib/errors';
import { formatFingerprint } from '../lib/format';
import { validateDisplayName } from '../lib/validators';

/** 设置页：中继服务器与建房密钥、本机与启动偏好、数据与安全。 */
export function SettingsPage() {
  const { boot, refresh, replaceBoot, toast } = useApp();
  const prefs = boot.preferences;

  const [serverModal, setServerModal] = useState<{ server?: ServerProfile } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ServerProfile | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [fingerprintTarget, setFingerprintTarget] = useState<{ server: ServerProfile; fingerprint: string } | null>(null);
  const [probingId, setProbingId] = useState<string | null>(null);
  const [deviceName, setDeviceName] = useState(prefs.deviceName);
  const [deviceError, setDeviceError] = useState<string | null>(null);
  const [savingDevice, setSavingDevice] = useState(false);
  const [autoPending, setAutoPending] = useState(false);
  const [resetOpen, setResetOpen] = useState(false);
  const [resetting, setResetting] = useState(false);

  useEffect(() => {
    setDeviceName(prefs.deviceName);
    setDeviceError(null);
  }, [prefs.deviceName]);

  const refCount = (serverId: string) =>
    boot.networks.filter((n) => n.role === 'host' && n.serverId === serverId).length;
  const deviceDirty = deviceName.trim() !== prefs.deviceName;

  const handleSaveDevice = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (savingDevice || !deviceDirty) return;
    const err = validateDisplayName(deviceName, '设备名称', boot.limits.maxNameBytes);
    if (err) {
      setDeviceError(err);
      return;
    }
    setDeviceError(null);
    setSavingDevice(true);
    try {
      await bridge.updatePreferences({ deviceName: deviceName.trim() });
      await refresh();
      toast('success', '设备名称已更新');
    } catch (error) {
      setDeviceError(errorMessage(error));
    } finally {
      setSavingDevice(false);
    }
  };

  const handleAutoToggle = async () => {
    if (autoPending) return;
    const next = !prefs.autoConnect;
    setAutoPending(true);
    try {
      await bridge.updatePreferences({ autoConnect: next });
      await refresh();
      toast('success', next ? '已开启：启动后自动连接已启用的网络' : '已关闭：启动时不再自动连接网络');
    } catch (error) {
      toast('error', errorMessage(error));
    } finally {
      setAutoPending(false);
    }
  };

  const handleDeleteServer = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    try {
      await bridge.deleteServer({ id: deleteTarget.id });
      await refresh();
      toast('success', `已删除中继服务器 ${deleteTarget.address}`);
      setDeleteTarget(null);
    } catch (error) {
      toast('error', errorMessage(error));
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  };

  const handleVerifyFingerprint = async (server: ServerProfile) => {
    if (probingId) return;
    // 已探测、尚未确认的指纹由客户端核心暂存于内存；直接打开核对弹窗。
    if (!server.fingerprintPinned && server.fingerprint) {
      setFingerprintTarget({ server, fingerprint: server.fingerprint });
      return;
    }
    setProbingId(server.id);
    try {
      const result = await bridge.probeServerFingerprint({ serverId: server.id });
      await refresh();
      setFingerprintTarget({ server, fingerprint: result.fingerprint });
    } catch (error) {
      toast('error', errorMessage(error));
    } finally {
      setProbingId(null);
    }
  };

  const handleReset = async () => {
    if (resetting) return;
    setResetting(true);
    try {
      const next = await bridge.resetDemoData();
      replaceBoot(next);
      setResetOpen(false);
      toast('success', '演示数据已重置为初始状态');
    } catch (error) {
      toast('error', errorMessage(error));
      setResetOpen(false);
    } finally {
      setResetting(false);
    }
  };

  return (
    <div className="page page--settings">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">设置</h1>
          <p className="page-header__subtitle">管理中继服务器、建房密钥与本机连接偏好。</p>
        </div>
      </header>

      {boot.mode === 'mock' ? (
        <DemoBanner>
          <strong>演示模式</strong>
          <span>本页的服务器、建房密钥掩码与指纹均为虚构数据；真实客户端会把密钥交给 Windows DPAPI 加密保存，且不会回显明文。</span>
        </DemoBanner>
      ) : null}

      {/* ------------------------------ 中继服务器与建房密钥 ------------------------------ */}
      <section className="settings-card" aria-labelledby="settings-servers-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--pink" aria-hidden="true">
              <Server size={19} />
            </span>
            <div>
              <h2 id="settings-servers-title" className="settings-card__title">
                中继服务器与建房密钥
              </h2>
              <p className="settings-card__desc">
                添加你作为房主使用的中继服务器。建房密钥用于证明房主身份，创建网络、生成邀请码与踢人时都会用到。
              </p>
            </div>
          </div>
          <Button variant="primary" icon={<Plus size={16} />} onClick={() => setServerModal({})}>
            添加服务器
          </Button>
        </div>

        {boot.servers.length === 0 ? (
          <EmptyState
            icon={<Server size={24} />}
            title="还没有配置中继服务器"
            description="添加服务器地址与建房密钥后，就可以在「网络 / 隧道」中创建属于你的网络了。"
            action={
              <Button variant="primary" icon={<Plus size={16} />} onClick={() => setServerModal({})}>
                添加第一台服务器
              </Button>
            }
          />
        ) : (
          <ul className="server-list">
            {boot.servers.map((server) => {
              const refs = refCount(server.id);
              return (
                <li key={server.id} className="server-row" data-testid={`server-row-${server.address}`}>
                  <div className="server-row__icon" aria-hidden="true">
                    <RadioTower size={20} />
                  </div>
                  <div className="server-row__main">
                    <div className="server-row__title">
                      <span className="server-row__name">{server.name || '未命名服务器'}</span>
                      {refs > 0 ? (
                        <span className="usage-chip">
                          <Waypoints size={12} aria-hidden="true" />
                          {refs} 个网络使用中
                        </span>
                      ) : null}
                    </div>
                    <div className="server-row__addr">
                      <code>{server.address}</code>
                    </div>
                    <div className="server-row__meta">
                      <span className="key-chip" title="建房密钥掩码（不回显明文）">
                        <KeyRound size={13} aria-hidden="true" />
                        <span>建房密钥</span>
                        <code>{server.hostKeyHint}</code>
                      </span>
                      {server.fingerprintPinned && server.fingerprint ? (
                        <span
                          className="fp-chip fp-chip--ok"
                          title={`服务器证书 SHA-256 指纹（已固定）：${server.fingerprint}`}
                        >
                          <ShieldCheck size={13} aria-hidden="true" />
                          已固定指纹 <code>{formatFingerprint(server.fingerprint)}</code>
                        </span>
                      ) : server.fingerprint ? (
                        <span
                          className="fp-chip fp-chip--pending"
                          title={`已探测到待确认的证书指纹：${server.fingerprint}。请与服务器管理员核对后固定。`}
                        >
                          <ShieldAlert size={13} aria-hidden="true" />
                          待确认指纹 <code>{formatFingerprint(server.fingerprint)}</code>
                        </span>
                      ) : (
                        <span
                          className="fp-chip fp-chip--pending"
                          title="创建网络前需要先探测服务器证书指纹，并与服务器管理员核对后固定（TOFU）"
                        >
                          <ShieldAlert size={13} aria-hidden="true" />
                          尚未固定指纹 · 首次连接前需核对
                        </span>
                      )}
                    </div>
                  </div>
                  <div className="server-row__actions">
                    {!server.fingerprintPinned ? (
                      <Button
                        variant="soft"
                        size="sm"
                        icon={<Fingerprint size={14} />}
                        loading={probingId === server.id}
                        disabled={probingId !== null && probingId !== server.id}
                        onClick={() => void handleVerifyFingerprint(server)}
                        aria-label={`验证服务器 ${server.address} 的证书指纹`}
                        title={
                          server.fingerprint
                            ? '查看待确认指纹并与服务器管理员核对后固定'
                            : '仅握手探测服务器证书指纹（不发送任何凭据），随后由你核对并固定'
                        }
                      >
                        验证指纹
                      </Button>
                    ) : null}
                    <Button
                      variant="ghost"
                      size="sm"
                      icon={<Pencil size={14} />}
                      onClick={() => setServerModal({ server })}
                      aria-label={`编辑服务器 ${server.address}`}
                    >
                      编辑
                    </Button>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      icon={<Trash2 size={14} />}
                      disabled={refs > 0}
                      title={refs > 0 ? `正被 ${refs} 个网络使用，无法删除` : '删除服务器'}
                      onClick={() => setDeleteTarget(server)}
                      aria-label={`删除服务器 ${server.address}`}
                    >
                      删除
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}

        <div className="settings-note">
          <ShieldCheck size={15} aria-hidden="true" />
          <span>
            建房密钥是房主身份的唯一凭据，仅保存在本机并由系统加密（Windows DPAPI）；中继服务器只保存由其派生的公钥。请勿通过聊天工具发送或截图分享建房密钥。
          </span>
        </div>
      </section>

      {/* ------------------------------ 本机与启动 ------------------------------ */}
      <section className="settings-card" aria-labelledby="settings-device-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--violet" aria-hidden="true">
              <MonitorSmartphone size={19} />
            </span>
            <div>
              <h2 id="settings-device-title" className="settings-card__title">
                本机与启动
              </h2>
              <p className="settings-card__desc">这些偏好只影响这台电脑，不会同步到中继服务器或其他成员。</p>
            </div>
          </div>
        </div>

        <div className="pref-rows">
          <form className="pref-row pref-row--form" onSubmit={handleSaveDevice} noValidate>
            <div className="pref-row__text">
              <label className="pref-row__label" htmlFor="pref-device-name">
                设备名称
              </label>
              <p className="pref-row__desc" id="pref-device-name-hint">
                使用邀请码加入好友的网络时，向房主展示的设备名字；最多 96 字节（约 32 个汉字）。
              </p>
            </div>
            <div className="pref-row__control">
              <div className="inline-form">
                <input
                  id="pref-device-name"
                  className={`input ${deviceError ? 'has-error' : ''}`}
                  value={deviceName}
                  maxLength={96}
                  autoComplete="off"
                  aria-invalid={Boolean(deviceError)}
                  aria-describedby={deviceError ? 'pref-device-name-error' : 'pref-device-name-hint'}
                  onChange={(event) => {
                    setDeviceName(event.target.value);
                    if (deviceError) setDeviceError(null);
                  }}
                />
                <Button type="submit" variant="secondary" loading={savingDevice} disabled={!deviceDirty}>
                  {savingDevice ? '正在保存…' : '保存'}
                </Button>
              </div>
              {deviceError ? (
                <p className="field__error" id="pref-device-name-error" role="alert">
                  {deviceError}
                </p>
              ) : null}
            </div>
          </form>

          <div className="pref-row">
            <div className="pref-row__text">
              <span className="pref-row__label" id="pref-auto-label">
                启动时自动连接已启用的网络
              </span>
              <p className="pref-row__desc">
                客户端启动后自动开启上次处于“已启用”状态的网络；关闭后，每次启动都需要手动打开网络开关。
              </p>
            </div>
            <div className="pref-row__control pref-row__control--switch">
              <Switch
                checked={prefs.autoConnect}
                loading={autoPending}
                onChange={handleAutoToggle}
                label="启动时自动连接已启用的网络"
              />
            </div>
          </div>

          <div className="pref-row">
            <div className="pref-row__text">
              <span className="pref-row__label">
                回环映射网段
                <span className="readonly-chip">固定值</span>
              </span>
              <p className="pref-row__desc">
                每个网络自动分配一个 127.77.x.y 地址，只在接入中继流量的本机使用。同机多个网络可以使用相同的端口而互不冲突。
              </p>
            </div>
            <div className="pref-row__control pref-row__control--code">
              <code className="pref-row__code">{boot.limits.loopbackCidr}</code>
            </div>
          </div>
        </div>
      </section>

      {/* ------------------------------ 数据与安全 ------------------------------ */}
      <section className="settings-card" aria-labelledby="settings-data-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--blue" aria-hidden="true">
              <KeyRound size={19} />
            </span>
            <div>
              <h2 id="settings-data-title" className="settings-card__title">
                数据与安全
              </h2>
              <p className="settings-card__desc">敏感凭据只留在本机；中继服务器只转发已声明的服务流量。</p>
            </div>
          </div>
        </div>

        <dl className="info-rows">
          <div className="info-row">
            <dt>凭据存储</dt>
            <dd>
              {boot.mode === 'mock'
                ? `演示数据：${boot.about.storage}，不会上传`
                : '建房密钥、邀请密钥与设备种子由 Windows DPAPI 加密保存，仅存于本机'}
            </dd>
          </div>
          <div className="info-row">
            <dt>运行日志</dt>
            <dd>
              {boot.mode === 'mock'
                ? '仅保存在本机浏览器存储，最多保留最近 500 条'
                : '仅保存在本机内存中，最多保留最近 500 条；重启客户端后清空，不会上传到中继服务器'}
            </dd>
          </div>
          <div className="info-row">
            <dt>本机回环地址</dt>
            <dd>
              仅在 <code>{boot.limits.loopbackCidr}</code> 内分配，每个网络一个独立地址
            </dd>
          </div>
          <div className="info-row">
            <dt>软件版本</dt>
            <dd>
              Game Link v{boot.about.version} · {boot.about.channel}
            </dd>
          </div>
        </dl>

        {boot.mode === 'mock' ? (
          <div className="danger-zone">
            <div className="danger-zone__text">
              <strong>重置演示数据</strong>
              <p>清除你在演示模式下产生的全部改动（网络、映射、邀请码、成员与日志），恢复到初始示例数据。</p>
            </div>
            <Button variant="ghost-danger" icon={<RotateCcw size={15} />} onClick={() => setResetOpen(true)}>
              重置演示数据
            </Button>
          </div>
        ) : null}
      </section>

      {serverModal ? (
        <ServerFormModal server={serverModal.server} onClose={() => setServerModal(null)} />
      ) : null}

      {fingerprintTarget ? (
        <FingerprintConfirmModal
          server={fingerprintTarget.server}
          fingerprint={fingerprintTarget.fingerprint}
          onClose={() => setFingerprintTarget(null)}
        />
      ) : null}

      {deleteTarget ? (
        <ConfirmDialog
          title={`删除服务器「${deleteTarget.name || deleteTarget.address}」？`}
          message={
            <>
              将删除中继服务器 <strong>{deleteTarget.address}</strong> 的本机配置，包括其建房密钥掩码与已固定的证书指纹。
            </>
          }
          detail="删除后无法再用该服务器创建新的房主网络；此操作不可撤销。"
          confirmLabel="删除服务器"
          tone="danger"
          icon={<Trash2 size={20} />}
          busy={deleting}
          onConfirm={handleDeleteServer}
          onCancel={() => {
            if (!deleting) setDeleteTarget(null);
          }}
        />
      ) : null}

      {resetOpen ? (
        <ConfirmDialog
          title="重置演示数据？"
          message="将清除你在演示模式下产生的全部改动，包括新建的网络、端口映射、邀请码、成员变更与日志。"
          detail="重置后会恢复到初始示例数据；此操作不可撤销。"
          confirmLabel="重置演示数据"
          tone="danger"
          icon={<RotateCcw size={20} />}
          busy={resetting}
          onConfirm={handleReset}
          onCancel={() => {
            if (!resetting) setResetOpen(false);
          }}
        />
      ) : null}
    </div>
  );
}
