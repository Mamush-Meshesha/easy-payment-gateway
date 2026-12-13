import { useCallback } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import type { AppDispatch, RootState } from '@/store/store';
import { can, type Action } from '@/lib/permissions';

export const useAppDispatch = () => useDispatch<AppDispatch>();
export const useAppSelector = useSelector.withTypes<RootState>();

/** The signed-in user, the active membership and the environment. */
export function useSession() {
  const user = useAppSelector((s) => s.auth.user);
  const environment = useAppSelector((s) => s.workspace.environment);
  const membership = user?.memberships.find((m) => m.merchantId === user.merchantId) ?? null;
  return { user, membership, environment, isTest: environment === 'TEST' };
}

/** `can('payments.refund')` for the active role. */
export function useCan() {
  const role = useAppSelector((s) => s.auth.user?.role);
  return useCallback((action: Action) => can(role, action), [role]);
}
