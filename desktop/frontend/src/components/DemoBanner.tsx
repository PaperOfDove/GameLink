import { FlaskConical } from 'lucide-react';
import type { ReactNode } from 'react';

/** 演示模式提示条（真实模式不渲染）。 */
export function DemoBanner({ children }: { children?: ReactNode }) {
  return (
    <div className="demo-banner" role="note">
      <span className="demo-banner__icon" aria-hidden="true">
        <FlaskConical size={16} />
      </span>
      <div className="demo-banner__text">
        {children ?? (
          <>
            <strong>演示模式</strong>
            <span>当前界面使用本地模拟数据，不会连接任何真实服务器；你在这里的每一步操作都可以放心体验。</span>
          </>
        )}
      </div>
    </div>
  );
}
