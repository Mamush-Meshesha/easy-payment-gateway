import type { Membership, User } from '@/store/slices/authSlice';
import { loadWorkspacePrefs } from '@/store/slices/workspaceSlice';

/** The `user` object of the auth-service login response. */
export interface LoginUser {
  id: string;
  email: string;
  roles?: Array<{ role: string; merchantId?: string | null }>;
  memberships?: Membership[];
}

/**
 * Builds the session user from a login response. The active merchant is the
 * one this user last worked in, if they still belong to it, else the first.
 */
export function userFromLogin(u: LoginUser): User {
  const roles = u.roles ?? [];
  const memberships: Membership[] =
    u.memberships ??
    roles
      .filter((r) => r.merchantId)
      .map((r) => ({ merchantId: r.merchantId!, role: r.role, merchantName: null, merchantStatus: null }));
  const isPlatformAdmin = roles.some((r) => r.role === 'SUPER_ADMIN');

  const saved = loadWorkspacePrefs(u.id).merchantId;
  const active = memberships.find((m) => m.merchantId === saved) ?? memberships[0];

  return {
    id: u.id,
    email: u.email,
    memberships,
    isPlatformAdmin,
    role: (active?.role ?? (isPlatformAdmin ? 'SUPER_ADMIN' : roles[0]?.role)) as User['role'],
    merchantId: active?.merchantId,
  };
}

/** Where to land after login. */
export function homePath(user: User): string {
  return user.merchantId ? '/dashboard' : user.isPlatformAdmin ? '/admin' : '/unauthorized';
}

export function merchantLabel(m: Pick<Membership, 'merchantId' | 'merchantName'>): string {
  return m.merchantName || `Merchant ${m.merchantId.slice(0, 8)}`;
}
