import { useId } from 'react';

export interface BrandMarkProps {
  size?: number;
  className?: string;
}

/** Game Link 品牌标识：粉紫渐变圆角方块 + 白鸽（链上信鸽，呼应“鸽链”）。 */
export function BrandMark({ size = 40, className }: BrandMarkProps) {
  const rawId = useId();
  const gradId = `gl-brand-${rawId.replace(/[^a-zA-Z0-9_-]/g, '')}`;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 48 48"
      className={className}
      role="img"
      aria-label="Game Link 标识"
    >
      <defs>
        <linearGradient id={gradId} x1="4" y1="2" x2="44" y2="46" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#ffb0d0" />
          <stop offset="0.45" stopColor="#f0509b" />
          <stop offset="1" stopColor="#7c5cff" />
        </linearGradient>
      </defs>
      <rect x="1.5" y="1.5" width="45" height="45" rx="13.5" fill={`url(#${gradId})`} />
      <rect x="1.5" y="1.5" width="45" height="45" rx="13.5" fill="none" stroke="rgba(255,255,255,0.3)" strokeWidth="1" />
      <ellipse cx="22" cy="14" rx="16" ry="10" fill="rgba(255,255,255,0.11)" />
      <g
        transform="translate(10 9.5) scale(1.2)"
        fill="none"
        stroke="#ffffff"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M16 7h.01" />
        <path d="M3.4 18H12a8 8 0 0 0 8-8V7a4 4 0 0 0-7.28-2.3L2 20" />
        <path d="m20 7 2 .5-2 .5" />
        <path d="M10 18v3" />
        <path d="M14 17.75V21" />
        <path d="M7 18a6 6 0 0 0 3.84-10.61" />
      </g>
    </svg>
  );
}

/** 樱花装饰（纯 SVG，可通过 className 控制颜色/位置/动画）。 */
export function Sakura({ size = 96, className }: { size?: number; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 48 48"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <g fill="currentColor">
        {[0, 1, 2, 3, 4].map((i) => (
          <path
            key={i}
            transform={`rotate(${i * 72} 24 24)`}
            d="M24 23.2c-4.4-3.7-6.6-8.6-4.6-12.2.9-1.5 2.6-2.6 4.6-3.2 2 .6 3.7 1.7 4.6 3.2 2 3.6-.2 8.5-4.6 12.2Z"
            opacity={i % 2 === 0 ? 0.95 : 0.78}
          />
        ))}
      </g>
      <circle cx="24" cy="24" r="2.6" fill="currentColor" opacity="0.55" />
      <g stroke="currentColor" strokeWidth="0.9" strokeLinecap="round" opacity="0.9">
        {[0, 60, 120, 180, 240, 300].map((deg) => (
          <line
            key={deg}
            x1="24"
            y1="24"
            x2={24 + 4.6 * Math.cos((deg * Math.PI) / 180)}
            y2={24 + 4.6 * Math.sin((deg * Math.PI) / 180)}
          />
        ))}
      </g>
      {[0, 60, 120, 180, 240, 300].map((deg) => (
        <circle
          key={`dot-${deg}`}
          cx={24 + 4.8 * Math.cos((deg * Math.PI) / 180)}
          cy={24 + 4.8 * Math.sin((deg * Math.PI) / 180)}
          r="0.95"
          fill="currentColor"
        />
      ))}
    </svg>
  );
}
