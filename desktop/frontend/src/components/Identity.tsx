import type { Role } from '../api/types';
import { ROLE_LABEL } from '../api/types';

export interface IdentityProps {
  nickname?: string;
  deviceName: string;
  className?: string;
  /** 设备名小字的说明后缀（如“只读设备名”）。 */
  deviceHint?: string;
}

/**
 * 昵称 / 只读设备名双层显示：
 *  - 有昵称：主显示昵称，下方小字显示只读设备名（自动计算机名/回退名）；
 *  - 无昵称：仅主显示设备名（昵称留空回退设备名）。
 */
export function Identity({ nickname, deviceName, className, deviceHint = '只读设备名 · 自动获取' }: IdentityProps) {
  const nick = (nickname ?? '').trim();
  const safeDevice = (deviceName ?? '').trim() || '未知设备';
  if (nick) {
    return (
      <span className={`identity identity--stack ${className ?? ''}`} data-display="nickname">
        <span className="identity__main">{nick}</span>
        <span className="identity__sub" title={deviceHint}>
          {safeDevice}
        </span>
      </span>
    );
  }
  return (
    <span className={`identity ${className ?? ''}`} data-display="device">
      <span className="identity__main identity__main--device" title="只读设备名（自动获取）">
        {safeDevice}
      </span>
    </span>
  );
}

/** 主显示名（用于无障碍标签、toast 文案）：有昵称用昵称，否则设备名。 */
export function primaryName(nickname: string | undefined, deviceName: string): string {
  const nick = (nickname ?? '').trim();
  return nick || (deviceName ?? '').trim() || '未知设备';
}

const ROLE_CLASS: Record<Role, string> = {
  1: 'role-chip--host',
  2: 'role-chip--admin',
  3: 'role-chip--player',
  4: 'role-chip--guest',
};

/** 四级角色徽标：房主 / 管理员 / 玩家 / 访客。 */
export function RoleBadge({ role, withPrefix = false }: { role: Role; withPrefix?: boolean }) {
  return (
    <span className={`role-chip ${ROLE_CLASS[role] ?? 'role-chip--guest'}`} data-role={role}>
      {withPrefix ? '我的角色：' : ''}
      {ROLE_LABEL[role] ?? '访客'}
    </span>
  );
}
