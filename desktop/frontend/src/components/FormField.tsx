import type { ReactNode } from 'react';

export interface FormFieldProps {
  label: string;
  htmlFor: string;
  hint?: ReactNode;
  error?: string | null;
  optional?: boolean;
  /** 标签右侧的附加内容（字符计数、快捷操作等）。 */
  aside?: ReactNode;
  children: ReactNode;
  className?: string;
}

/** 表单字段容器：标签 + 控件 + 提示/错误信息（错误带 role="alert"）。 */
export function FormField({
  label,
  htmlFor,
  hint,
  error,
  optional = false,
  aside,
  children,
  className,
}: FormFieldProps) {
  return (
    <div className={`field ${error ? 'has-error' : ''} ${className ?? ''}`}>
      <div className="field__top">
        <label className="field__label" htmlFor={htmlFor}>
          {label}
          {optional ? <span className="field__optional">可选</span> : null}
        </label>
        {aside ? <div className="field__aside">{aside}</div> : null}
      </div>
      {children}
      {error ? (
        <p className="field__error" id={`${htmlFor}-error`} role="alert">
          {error}
        </p>
      ) : hint ? (
        <p className="field__hint" id={`${htmlFor}-hint`}>
          {hint}
        </p>
      ) : null}
    </div>
  );
}
