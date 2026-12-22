import { Check, CircleAlert, Copy, Gamepad2, Info, Sparkles } from 'lucide-react';
import type { Network } from '../../api/types';
import { useApp } from '../../app/context';
import { EmptyState } from '../../components/EmptyState';
import { useCopy } from '../../hooks/useCopy';

/** 成员网络主体：由邀请码自动生成的连接地址（每个服务一个回环监听地址）。 */
export function MemberSections({ network }: { network: Network }) {
  const { toast } = useApp();
  const { copiedKey, copy } = useCopy();
  const active = network.status === 'running' || network.status === 'connecting' || network.status === 'reconnecting';
  const hostOffline = network.status === 'running' && network.hostOnline === false;

  const handleCopy = async (address: string, serviceId: string, name: string) => {
    const ok = await copy(address, serviceId);
    if (ok) toast('success', `已复制「${name}」的连接地址 ${address}`);
    else toast('error', '复制失败，请手动选择地址文本后复制');
  };

  return (
    <section className="connect-panel" aria-labelledby={`connect-title-${network.id}`}>
      <div className="section__head">
        <div className="section__title">
          <span className="section__title-icon section__title-icon--violet" aria-hidden="true">
            <Gamepad2 size={16} />
          </span>
          <h4 id={`connect-title-${network.id}`}>连接地址</h4>
          <span className="auto-chip">
            <Sparkles size={12} aria-hidden="true" />
            已由邀请码自动配置
          </span>
        </div>
        <span className="section__hint">把游戏连接地址填成下面的回环地址即可</span>
      </div>

      {network.services.length === 0 ? (
        <EmptyState
          icon={<Gamepad2 size={22} />}
          title="房主还没有声明可连接的服务"
          description="请让房主在客户端添加端口映射，连接地址会自动出现在这里。"
        />
      ) : (
        <div className={`connect-list ${active ? '' : 'is-paused'}`}>
          {network.services.map((service) => {
            const address = `${network.loopbackIp}:${service.externalPort}`;
            const copied = copiedKey === service.id;
            return (
              <div className="connect-row" key={service.id} data-testid={`connect-row-${service.name}`}>
                <span className={`proto-chip proto-chip--${service.protocol}`}>
                  {service.protocol.toUpperCase()}
                </span>
                <div className="connect-row__label">
                  <div className="connect-row__name">{service.name}</div>
                  <div className="connect-row__hint">成员本机回环地址 · 自动转发到房主的服务</div>
                </div>
                <button
                  type="button"
                  className={`address-pill ${copied ? 'is-copied' : ''}`}
                  onClick={() => handleCopy(address, service.id, service.name)}
                  aria-label={`复制「${service.name}」的连接地址 ${address}`}
                  title="点击复制连接地址"
                >
                  <code>{address}</code>
                  <span className="address-pill__icon" aria-hidden="true">
                    {copied ? <Check size={15} /> : <Copy size={15} />}
                  </span>
                </button>
              </div>
            );
          })}
        </div>
      )}

      {!active ? (
        <div className="connect-note connect-note--paused" role="status">
          <Info size={15} aria-hidden="true" />
          <span>网络当前已停止，回环转发处于暂停状态；打开右上角开关后即可恢复连接。</span>
        </div>
      ) : null}

      {hostOffline ? (
        <div className="connect-note" role="status">
          <Info size={15} aria-hidden="true" />
          <span>房主当前离线：连接地址与本机监听已就绪，房主重新上线后会自动恢复转发。</span>
        </div>
      ) : null}

      {network.listenErrors && network.listenErrors.length > 0 ? (
        <div className="connect-note connect-note--error" role="alert">
          <CircleAlert size={15} aria-hidden="true" />
          <span>部分回环端口监听失败（后台会自动重试）：{network.listenErrors.join('；')}</span>
        </div>
      ) : null}

      <p className="connect-panel__tip">
        <Info size={14} aria-hidden="true" />
        <span>
          在游戏里把服务器地址填为 <code>127.77.x.y</code> 开头的地址即可联机，无需公网 IP，也无需修改房主的本地端口。同一台电脑上的多个网络会分配到不同的回环地址，互不冲突。
        </span>
      </p>
    </section>
  );
}
