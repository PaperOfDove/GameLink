import {
  Check,
  Copy,
  Gamepad2,
  Heart,
  LockKeyhole,
  Network,
  Plus,
  Share2,
  ShieldCheck,
  Sparkles,
  Ticket,
} from 'lucide-react';
import { useApp } from '../app/context';
import { Button } from '../components/Button';
import { BrandMark, Sakura } from '../components/Logo';
import { useCopy } from '../hooks/useCopy';

const STEPS = [
  {
    no: '01',
    icon: Plus,
    title: '创建网络',
    desc: '在设置中保存服务器地址与建房密钥，然后创建一个网络并选择邀请码有效期。',
  },
  {
    no: '02',
    icon: Share2,
    title: '邀请好友',
    desc: '复制邀请码发给朋友，对方导入后会自动获得回环连接地址，无需手动配置服务器。',
  },
  {
    no: '03',
    icon: Gamepad2,
    title: '开始联机',
    desc: '好友把游戏连接到 127.77.x.y:对外端口，流量经 QUIC 中继到达你的本机服务。',
  },
];

const SECURITY_ITEMS = [
  {
    icon: LockKeyhole,
    title: '加密传输通道',
    desc: '房主与成员分别通过 QUIC + TLS 1.3 加密连接接入中继，控制消息与 TCP / UDP 中继流量都在加密通道内传输。',
  },
  {
    icon: ShieldCheck,
    title: '服务器身份固定',
    desc: '首次连接中继服务器时展示证书 SHA-256 指纹供你确认并固定（TOFU），之后指纹变化会被拒绝。',
  },
  {
    icon: Ticket,
    title: '邀请码准入与成员管理',
    desc: '只有持有有效邀请码的设备才能加入；房主可随时更换邀请码或移出成员，成员只能访问已声明的服务。',
  },
  {
    icon: Sparkles,
    title: '凭据只留本机',
    desc: '建房密钥、邀请密钥与设备种子保存在这台电脑上，Windows 下由 DPAPI 加密，绝不会写入普通配置文件。',
  },
];

/** 关于页：品牌、工作方式、安全设计、版本与运行环境、诊断信息复制。 */
export function AboutPage() {
  const { boot, toast } = useApp();
  const { copiedKey, copy } = useCopy();
  const about = boot.about;
  const running = boot.networks.filter((n) => n.status === 'running').length;
  const runtimeLabel = about.runtime === 'wails' ? `Wails ${about.wailsVersion}` : '浏览器预览（Mock 适配器）';

  const diagnostics = [
    'Game Link（鸽链）桌面客户端诊断信息',
    `版本: v${about.version} (${about.channel})`,
    `运行外壳: ${runtimeLabel}`,
    `Wails: ${about.wailsVersion}`,
    `Go: ${about.goVersion}`,
    `界面技术: ${about.frontend}`,
    `平台: ${about.platform} / ${about.arch}`,
    `数据存储: ${about.storage}`,
    `运行模式: ${boot.mode === 'mock' ? '演示模式（本地模拟数据）' : '真实模式'}`,
    `网络: ${boot.networks.length} 个（运行中 ${running} 个）`,
    `中继服务器: ${boot.servers.length} 台`,
  ].join('\r\n');

  const handleCopyDiagnostics = async () => {
    const ok = await copy(diagnostics, 'diagnostics');
    if (ok) toast('success', '诊断信息已复制到剪贴板');
    else toast('error', '复制失败，请稍后重试');
  };

  const facts: Array<{ label: string; value: string; mono?: boolean }> = [
    { label: '版本', value: `v${about.version}`, mono: true },
    { label: '发布通道', value: about.channel },
    { label: '运行外壳', value: runtimeLabel },
    { label: 'Wails 版本', value: about.wailsVersion, mono: true },
    { label: 'Go 版本', value: about.goVersion, mono: true },
    { label: '界面技术', value: about.frontend },
    { label: '平台 / 架构', value: `${about.platform} · ${about.arch}` },
    { label: '数据存储', value: about.storage },
  ];

  return (
    <div className="page page--about">
      <header className="page-header">
        <div className="page-header__text">
          <h1 className="page-header__title">关于</h1>
          <p className="page-header__subtitle">Game Link（鸽链）—— 让好友跨越网络，直接连进你的游戏房间。</p>
        </div>
      </header>

      <section className="about-hero" aria-labelledby="about-hero-title">
        <div className="about-hero__glow" aria-hidden="true" />
        <Sakura size={240} className="about-hero__sakura about-hero__sakura--one" />
        <Sakura size={150} className="about-hero__sakura about-hero__sakura--two" />
        <div className="about-hero__main">
          <BrandMark size={68} className="about-hero__mark" />
          <div className="about-hero__text">
            <div className="about-hero__title-row">
              <h2 id="about-hero-title" className="about-hero__name">
                Game Link <span className="about-hero__cn">鸽链</span>
              </h2>
              <span className="version-badge">v{about.version}</span>
              <span className="channel-badge">{about.channel}</span>
            </div>
            <p className="about-hero__tagline">
              基于 QUIC 的游戏联机中继客户端。房主把本机的游戏服务映射到中继，好友导入邀请码后，用自己电脑上的回环地址就能直接连进来——不需要公网 IP，也不用把端口暴露给整个互联网。
            </p>
            <div className="about-hero__chips">
              <span className="feature-chip">
                <LockKeyhole size={13} aria-hidden="true" /> QUIC · TLS 1.3
              </span>
              <span className="feature-chip">
                <ShieldCheck size={13} aria-hidden="true" /> 证书指纹固定
              </span>
              <span className="feature-chip">
                <Network size={13} aria-hidden="true" /> TCP + UDP 中继
              </span>
              <span className="feature-chip">
                <Ticket size={13} aria-hidden="true" /> 邀请码准入
              </span>
            </div>
          </div>
        </div>
      </section>

      <section aria-labelledby="about-how-title">
        <div className="section-heading">
          <h3 id="about-how-title">它是如何工作的</h3>
          <p>三步完成一次跨网络联机。</p>
        </div>
        <div className="steps-grid">
          {STEPS.map((step) => {
            const Icon = step.icon;
            return (
              <div className="step-card" key={step.no}>
                <div className="step-card__top">
                  <span className="step-card__icon" aria-hidden="true">
                    <Icon size={20} />
                  </span>
                  <span className="step-card__no" aria-hidden="true">
                    {step.no}
                  </span>
                </div>
                <h4 className="step-card__title">{step.title}</h4>
                <p className="step-card__desc">{step.desc}</p>
              </div>
            );
          })}
        </div>
      </section>

      <div className="about-grid">
        <section className="about-card" aria-labelledby="about-security-title">
          <div className="about-card__head">
            <span className="about-card__icon about-card__icon--green" aria-hidden="true">
              <ShieldCheck size={18} />
            </span>
            <h3 id="about-security-title">安全设计</h3>
          </div>
          <ul className="security-list">
            {SECURITY_ITEMS.map((item) => {
              const Icon = item.icon;
              return (
                <li key={item.title} className="security-item">
                  <span className="security-item__icon" aria-hidden="true">
                    <Icon size={16} />
                  </span>
                  <div>
                    <div className="security-item__title">{item.title}</div>
                    <p className="security-item__desc">{item.desc}</p>
                  </div>
                </li>
              );
            })}
          </ul>
        </section>

        <section className="about-card" aria-labelledby="about-env-title">
          <div className="about-card__head">
            <span className="about-card__icon about-card__icon--violet" aria-hidden="true">
              <Network size={18} />
            </span>
            <h3 id="about-env-title">版本与运行环境</h3>
            <Button
              className="about-card__action"
              variant="ghost"
              size="sm"
              icon={copiedKey === 'diagnostics' ? <Check size={14} /> : <Copy size={14} />}
              onClick={handleCopyDiagnostics}
            >
              {copiedKey === 'diagnostics' ? '已复制' : '复制诊断信息'}
            </Button>
          </div>
          <dl className="facts">
            {facts.map((fact) => (
              <div className="fact-row" key={fact.label}>
                <dt>{fact.label}</dt>
                <dd className={fact.mono ? 'mono' : undefined}>{fact.value}</dd>
              </div>
            ))}
          </dl>
        </section>
      </div>

      <footer className="about-foot">
        <span>
          <Heart size={13} aria-hidden="true" /> Game Link（鸽链）· 开源项目 · MIT 许可证
        </span>
        <span className="about-foot__sep" aria-hidden="true">
          ·
        </span>
        <span>
          {boot.mode === 'mock'
            ? '当前为界面演示模式，所有数据均为本地模拟。'
            : '感谢每一位把朋友连进同一局游戏的房主。'}
        </span>
      </footer>
    </div>
  );
}
