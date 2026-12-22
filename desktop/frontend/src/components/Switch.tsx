import { LoaderCircle } from 'lucide-react';

export interface SwitchProps {
  checked: boolean;
  onChange: () => void;
  disabled?: boolean;
  loading?: boolean;
  /** 无障碍名称，例如“开启网络 周末开黑”。 */
  label: string;
  title?: string;
}

/** 状态开关（role="switch"），加载时显示旋转指示并锁定点击。 */
export function Switch({ checked, onChange, disabled = false, loading = false, label, title }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      aria-busy={loading || undefined}
      title={title ?? label}
      className={`switch ${checked ? 'is-on' : ''} ${loading ? 'is-loading' : ''}`}
      disabled={disabled || loading}
      onClick={onChange}
    >
      <span className="switch__track" aria-hidden="true">
        <span className="switch__thumb">{loading ? <LoaderCircle size={11} className="spin" /> : null}</span>
      </span>
    </button>
  );
}
