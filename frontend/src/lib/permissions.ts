/**
 * What each merchant role may do in the dashboard. Mirrors the role checks in
 * dashboard-service routes; the backend still enforces, the UI only avoids
 * offering what would be refused.
 */

export type MerchantRole = 'MERCHANT_OWNER' | 'MERCHANT_ADMIN' | 'MERCHANT_MEMBER' | 'MERCHANT_DEV';
export type Role = MerchantRole | 'SUPER_ADMIN';

export type Action =
  | 'payments.read'
  | 'payments.refund'
  | 'balances.read'
  | 'payouts.read'
  | 'payouts.manage'
  | 'disputes.manage'
  | 'risk.read'
  | 'developers.read'
  | 'apikeys.manage'
  | 'webhooks.manage'
  | 'notifications.read'
  | 'settings.manage'
  | 'team.manage'
  | 'kyc.manage';

const READ: Action[] = ['payments.read', 'balances.read', 'notifications.read', 'risk.read'];
const DEVELOPER: Action[] = ['developers.read', 'apikeys.manage', 'webhooks.manage', 'notifications.read'];
const MANAGE: Action[] = [
  ...READ,
  ...DEVELOPER,
  'payments.refund',
  'payouts.read',
  'disputes.manage',
  'settings.manage',
  'team.manage',
  'kyc.manage',
];

const GRANTS: Record<Role, ReadonlySet<Action>> = {
  // Only the owner may redirect payouts: changing where money goes is the classic takeover move.
  MERCHANT_OWNER: new Set([...MANAGE, 'payouts.manage']),
  MERCHANT_ADMIN: new Set(MANAGE),
  MERCHANT_MEMBER: new Set(READ),
  MERCHANT_DEV: new Set(DEVELOPER),
  SUPER_ADMIN: new Set([...MANAGE, 'payouts.manage']),
};

export const MERCHANT_ROLES: MerchantRole[] = ['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER', 'MERCHANT_DEV'];

export function can(role: string | undefined, action: Action): boolean {
  return Boolean(role && GRANTS[role as Role]?.has(action));
}

const ROLE_LABELS: Record<Role, string> = {
  MERCHANT_OWNER: 'Owner',
  MERCHANT_ADMIN: 'Admin',
  MERCHANT_MEMBER: 'Viewer',
  MERCHANT_DEV: 'Developer',
  SUPER_ADMIN: 'Platform admin',
};

export function roleLabel(role: string | undefined): string {
  return (role && ROLE_LABELS[role as Role]) || role || '';
}
