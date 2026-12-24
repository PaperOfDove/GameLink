import { useEffect, useState, type FormEvent } from 'react';
import {
  Fingerprint,
  KeyRound,
  Monitor,
  PanelBottomClose,
  Pencil,
  Plus,
  Power,
  RadioTower,
  RotateCcw,
  Server,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  User,
  Waypoints,
} from 'lucide-react';
import type { CloseBehavior, ServerProfile } from '../api/types';
import { CLOSE_BEHAVIOR_OPTIONS, ROLE_HOST } from '../api/types';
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
import { nicknameWidth, validateNickname } from '../lib/nickname';
import { trayMenuModel } from '../lib/tray';

const CLOSE_ICON: Record<CloseBehavior, typeof PanelBottomClose> = {
  ask: PanelBottomClose,
  tray: Monitor,
  quit: Power,
};

/** 设置页：中继服务器、全局昵称与只读设备名、启动偏好、关闭主窗口行为与托盘状态、数据与安全。 */
export function SettingsPage() {
  const { bridge, boot, refresh, replaceBoot, toast } = useApp();
  const prefs = boot.preferences;
  const limits = boot.limits;

  const [serverModal, setServerModal] = useState<{ server?: ServerProfile } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ServerProfile | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [fingerprintTarget, setFingerprintTarget] = useState<{ server: ServerProfile; fingerprint: string } | null>(null);
  const [probingId, setProbingId] = useState<string | null>(null);
  const [autoPending, setAutoPending] = useState(false);
  const [resetOpen, setResetOpen] = useState(false);
  const [resetting, setResetting] = useState(false);

  const [nickname, setNickname] = useState(prefs.nickname);
  const [nickError, setNickError] = useState<string | null>(null);
  const [savingNick, setSavingNick] = useState(false);
  const [closePending, setClosePending] = useState<CloseBehavior | null>(null);
  const [trayPending, setTrayPending] = useState(false);

  useEffect(() => {
    setNickname(prefs.nickname);
    setNickError(null);
  }, [prefs.nickname]);

  const nicknameCheck = validateNickname(nickname);
  const liveWidth = nicknameWidth(nickname.trim()).width;
  const overWidth = liveWidth > limits.maxNicknameWidth;
  const nicknameDirty = nicknameCheck.normalized !== prefs.nickname || nickname !== nicknameCheck.normalized;

  const refCount = (serverId: string) => boot.networks.filter((n) => n.role === ROLE_HOST && n.serverId === serverId).length;
  const tray = trayMenuModel(boot.networks);

  const handleSaveNickname = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (savingNick) return;
    const check = validateNickname(nickname);
    if (check.error) {
      setNickError(check.error);
      return;
    }
    if (!nicknameDirty) {
      setNickname(check.normalized);
      return;
    }
    setNickError(null);
    setSavingNick(true);
    try {
      await bridge.updateProfile({ nickname: check.normalized });
      await refresh();
      toast(
        'success',
        check.normalized
          ? `全局昵称已保存为「${check.normalized}」，并同步到你所在的所有网络`
          : '已清空全局昵称，主显示将回退为自动设备名',
      );
    } catch (err) {
      setNickError(errorMessage(err));
    } finally {
      setSavingNick(false);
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
    } catch (err) {
      toast('error', errorMessage(err));
    } finally {
      setAutoPending(false);
    }
  };

  const handleCloseBehavior = async (value: CloseBehavior) => {
    if (closePending || value === prefs.closeBehavior) return;
    setClosePending(value);
    try {
      await bridge.setCloseBehavior({ closeBehavior: value });
      await refresh();
      const label = CLOSE_BEHAVIOR_OPTIONS.find((o) => o.value === value)?.label ?? value;
      toast('success', `关闭主窗口时：${label}（已保存到本机偏好）`);
    } catch (err) {
      toast('error', errorMessage(err));
    } finally {
      setClosePending(null);
    }
  };

  const handleTrayToggle = async () => {
    if (trayPending || !tray.toggleEnabled) return;
    setTrayPending(true);
    try {
      const result = await bridge.toggleAllTunnels();
      await refresh();
      toast(result.failed > 0 ? 'error' : 'success', result.message);
    } catch (err) {
      toast('error', errorMessage(err));
      await refresh();
    } finally {
      setTrayPending(false);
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
    } catch (err) {
      toast('error', errorMessage(err));
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  };

  const handleVerifyFingerprint = async (server: ServerProfile) => {
    if (probingId) return;
    if (!server.fingerprintPinned && server.fingerprint) {
      setFingerprintTarget({ server, fingerprint: server.fingerprint });
      return;
    }
    setProbingId(server.id);
    try {
      const result = await bridge.probeServerFingerprint({ serverId: server.id });
      await refresh();
      setFingerprintTarget({ server, fingerprint: result.fingerprint });
    } catch (err) {
      toast('error', errorMessage(err));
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
    } catch (err) {
      toast('error', errorMessage(err));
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
          <p className="page-header__subtitle">管理中继服务器与建房密钥、全局昵称、关闭主窗口行为与本机偏好。</p>
        </div>
      </header>

      {boot.mode === 'mock' ? (
        <DemoBanner>
          <strong>演示模式</strong>
          <span>本页的服务器、建房密钥掩码与指纹均为虚构数据；真实客户端会把密钥交给 Windows DPAPI 加密保存，且不会回显明文。</span>
        </DemoBanner>
      ) : null}

      {/* ------------------------------ 个人资料：全局昵称与只读设备名 ------------------------------ */}
      <section className="settings-card" aria-labelledby="settings-profile-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--pink" aria-hidden="true">
              <User size={19} />
            </span>
            <div>
              <h2 id="settings-profile-title" className="settings-card__title">
                个人资料
              </h2>
              <p className="settings-card__desc">
                全局昵称会同步到你所在的所有网络（房主网络中的你与各成员网络中的你）；设备名由客户端自动获取且只读。
              </p>
            </div>
          </div>
        </div>

        <div className="pref-rows">
          <form className="pref-row pref-row--form" onSubmit={(event) => void handleSaveNickname(event)} noValidate>
            <div className="pref-row__text">
              <label className="pref-row__label" htmlFor="pref-nickname">
                全局昵称
              </label>
              <p className="pref-row__desc" id="pref-nickname-hint">
                有昵称时：成员列表、隧道所有者与邀请管理中主显示昵称，下方小字显示只读设备名；无昵称或清空后：主显示设备名。最多{' '}
                {limits.maxNicknameWidth} 列（中文/全角/emoji 每字 2 列，ASCII 每字 1 列），允许重名，可清空。
              </p>
            </div>
            <div className="pref-row__control">
              <div className="inline-form">
                <input
                  id="pref-nickname"
                  className={`input ${nickError || overWidth ? 'has-error' : ''}`}
                  value={nickname}
                  maxLength={64}
                  autoComplete="off"
                  placeholder="留空则显示自动设备名"
                  aria-invalid={Boolean(nickError) || overWidth}
                  aria-describedby={nickError ? 'pref-nickname-error' : 'pref-nickname-hint pref-nickname-width'}
                  onChange={(event) => {
                    setNickname(event.target.value);
                    if (nickError) setNickError(null);
                  }}
                />
                {nickname !== '' ? (
                  <Button variant="ghost" size="sm" onClick={() => setNickname('')} disabled={savingNick}>
                    清空
                  </Button>
                ) : null}
                <Button type="submit" variant="secondary" loading={savingNick} disabled={savingNick || (!nicknameDirty && !nickError)}>
                  {savingNick ? '正在保存…' : '保存昵称'}
                </Button>
              </div>
              <div className="nickname-meter" aria-live="polite" id="pref-nickname-width">
                <span className={`nickname-meter__count ${overWidth ? 'is-over' : ''}`} data-testid="nickname-width">
                  {liveWidth} / {limits.maxNicknameWidth} 列
                </span>
                {nickname !== nicknameCheck.normalized && nicknameCheck.normalized !== '' ? (
                  <span className="nickname-meter__hint">保存时会自动去除首尾空白</span>
                ) : (
                  <span className="nickname-meter__hint">预览：{nicknameCheck.normalized || prefs.deviceName}</span>
                )}
              </div>
              {nickError || (overWidth ? `昵称过宽：当前 ${liveWidth} 列，最多 ${limits.maxNicknameWidth} 列。` : null) ? (
                <p className="field__error" id="pref-nickname-error" role="alert">
                  {nickError ?? `昵称过宽：当前 ${liveWidth} 列，最多 ${limits.maxNicknameWidth} 列。`}
                </p>
              ) : null}
            </div>
          </form>

          <div className="pref-row">
            <div className="pref-row__text">
              <span className="pref-row__label" id="pref-device-label">
                设备名
                <span className="readonly-chip">只读 · 自动获取</span>
              </span>
              <p className="pref-row__desc">
                由客户端自动取本机计算机名（读取失败时回退为形如 Windows-PC-xxxx 的名字），用于在昵称下方或未设置昵称时展示；无法手动修改，也不会随昵称清空而丢失。
              </p>
            </div>
            <div className="pref-row__control pref-row__control--code">
              <code className="pref-row__code" data-testid="device-name-readonly" aria-labelledby="pref-device-label">
                {prefs.deviceName}
              </code>
            </div>
          </div>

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
                onChange={() => void handleAutoToggle()}
                label="启动时自动连接已启用的网络"
              />
            </div>
          </div>
        </div>
      </section>

      {/* ------------------------------ 关闭主窗口时 ------------------------------ */}
      <section className="settings-card" aria-labelledby="settings-close-title">
        <div className="settings-card__head">
          <div className="settings-card__heading">
            <span className="settings-card__icon settings-card__icon--violet" aria-hidden="true">
              <PanelBottomClose size={19} />
            </span>
            <div>
              <h2 id="settings-close-title" className="settings-card__title">
                关闭主窗口时
              </h2>
              <p className="settings-card__desc">
                选择点击主窗口关闭按钮（X / Alt+F4）时的行为。偏好保存在本机，重启后仍然生效；任务栏最小化按钮不受影响（仍是普通最小化）。
              </p>
            </div>
          </div>
        </div>

        <div className="pref-rows">
          <div className="pref-row pref-row--column">
            <div
              className="close-options"
              role="radiogroup"
              aria-label="关闭主窗口时"
              data-testid="close-behavior-options"
            >
              {CLOSE_BEHAVIOR_OPTIONS.map((option) => {
                const active = prefs.closeBehavior === option.value;
                const Icon = CLOSE_ICON[option.value];
                const pending = closePending === option.value;
                return (
                  <label
                    key={option.value}
                    className={`close-option ${active ? 'is-active' : ''} ${closePending && !pending ? 'is-disabled' : ''}`}
                    data-testid={`close-option-${option.value}`}
                  >
                    <input
                      type="radio"
                      name="close-behavior"
                      value={option.value}
                      checked={active}
                      disabled={closePending !== null}
                      onChange={() => void handleCloseBehavior(option.value)}
                    />
                    <span className="close-option__icon" aria-hidden="true">
                      <Icon size={18} />
                    </span>
                    <span className="close-option__text">
                      <span className="close-option__label">
                        {option.label}
                        {active ? <span className="close-option__current">当前</span> : null}
                      </span>
                      <span className="close-option__hint">{option.hint}</span>
                    </span>
                  </label>
                );
              })}
            </div>
            <p className="pref-row__desc">
              “每次询问”会在点击关闭时弹出询问框：两个按钮“最小化到托盘”（默认焦点）与“关闭客户端”，并带“不再询问”复选框；勾选后自动把本次选择保存为上面的偏好。
              “直接退出”、“关闭客户端”与托盘菜单“退出 Game Link”都会真实退出客户端（断开全部连接并停止本地转发）；“最小化到托盘”只隐藏窗口，后台保持运行。
            </p>
          </div>

          <div className="pref-row pref-row--column">
            <div className="tray-preview" data-testid="tray-menu-preview" aria-label="托盘右键菜单预览">
              <div className="tray-preview__title">
                <PanelBottomClose size={15} aria-hidden="true" />
                <span>系统托盘菜单（随状态动态更新）</span>
                <span className="tray-preview__tip">左键单击 / 双击图标恢复主窗口</span>
              </div>
              <ul className="tray-menu" role="list">
                <li className="tray-menu__item" data-testid="tray-menu-show">
                  {tray.showWindowLabel}
                </li>
                <li
                  className={`tray-menu__item ${tray.toggleEnabled ? '' : 'is-disabled'}`}
                  data-testid="tray-menu-toggle"
                  data-disabled={!tray.toggleEnabled}
                  aria-disabled={!tray.toggleEnabled}
                >
                  {tray.toggleLabel}
                  {!tray.toggleEnabled ? <span className="tray-menu__why">（没有可切换的自有隧道）</span> : null}
                </li>
                <li className="tray-menu__item tray-menu__item--exit" data-testid="tray-menu-exit">
                  {tray.exitLabel}
                </li>
              </ul>
              <p className="tray-preview__desc">
                托盘“开启所有隧道 / 关闭所有隧道”只统计并操作<strong>你自己创建的非访客保留隧道</strong>（跨全部网络）：任一此类隧道已启用时显示“关闭所有隧道”（被锁定的自有隧道也可停用）；全部停用时显示“开启所有隧道”，但被锁定、配额禁用或访客保留的隧道会被跳过，绝不绕过锁与配额。
              </p>
              {boot.mode === 'mock' ? (
                <div className="tray-preview__actions">
                  <Button
                    variant="soft"
                    size="sm"
                    icon={<PanelBottomClose size={14} />}
                    disabled={!tray.toggleEnabled}
                    loading={trayPending}
                    onClick={() => void handleTrayToggle()}
                  >
                    模拟点击：{tray.toggleLabel}
                  </Button>
                  {bridge.previewClose ? (
                    <Button variant="ghost" size="sm" icon={<PanelBottomClose size={14} />} onClick={() => bridge.previewClose?.()}>
                      预览关闭询问弹窗（模拟点击 X）
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </div>
          </div>
        </div>
      </section>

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
                添加你作为房主使用的中继服务器。建房密钥用于证明房主身份，创建网络、恢复网络与管理成员时都会用到。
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
            description="添加服务器地址与建房密钥后，就可以在「网络 / 隧道」中创建属于你的持久化网络。"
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
              <p className="settings-card__desc">敏感凭据只留在本机；邀请记录只包含公开元数据，任何人的邀请码明文都不会上传到中继。</p>
            </div>
          </div>
        </div>

        <dl className="info-rows">
          <div className="info-row">
            <dt>凭据存储</dt>
            <dd>
              {boot.mode === 'mock'
                ? `演示数据：${boot.about.storage}，不会上传`
                : '建房密钥、你自己的邀请密钥明文与设备种子由 Windows DPAPI 加密保存，仅存于本机'}
            </dd>
          </div>
          <div className="info-row">
            <dt>邀请明文边界</dt>
            <dd>邀请码明文只在你自己的设备上生成与展示；服务端只保存摘要与公开元数据，也看不到他人的明文</dd>
          </div>
          <div className="info-row">
            <dt>关闭偏好与托盘</dt>
            <dd>
              本机持久化；默认“每次询问”。最小化到托盘保持后台运行，直接退出 / 关闭客户端 / 托盘退出会真实退出并停止本地转发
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
              仅在 <code>{limits.loopbackCidr}</code> 内分配，每个网络一个独立地址
            </dd>
          </div>
          <div className="info-row">
            <dt>协议与版本</dt>
            <dd>
              Game Link v{boot.about.version} · 协议 gamelink/2 · {boot.about.channel}
            </dd>
          </div>
        </dl>

        {boot.mode === 'mock' ? (
          <div className="danger-zone">
            <div className="danger-zone__text">
              <strong>重置演示数据</strong>
              <p>清除你在演示模式下产生的全部改动（网络、隧道、成员、邀请码、昵称与关闭偏好等），恢复到初始示例数据。</p>
            </div>
            <Button variant="ghost-danger" icon={<RotateCcw size={15} />} onClick={() => setResetOpen(true)}>
              重置演示数据
            </Button>
          </div>
        ) : null}
      </section>

      {serverModal ? <ServerFormModal server={serverModal.server} onClose={() => setServerModal(null)} /> : null}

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
          onConfirm={() => void handleDeleteServer()}
          onCancel={() => {
            if (!deleting) setDeleteTarget(null);
          }}
        />
      ) : null}

      {resetOpen ? (
        <ConfirmDialog
          title="重置演示数据？"
          message="将清除你在演示模式下产生的全部改动，包括新建的网络、隧道、成员角色、邀请码、昵称、关闭偏好与日志。"
          detail="重置后会恢复到初始示例数据；此操作不可撤销。"
          confirmLabel="重置演示数据"
          tone="danger"
          icon={<RotateCcw size={20} />}
          busy={resetting}
          onConfirm={() => void handleReset()}
          onCancel={() => {
            if (!resetting) setResetOpen(false);
          }}
        />
      ) : null}
    </div>
  );
}
