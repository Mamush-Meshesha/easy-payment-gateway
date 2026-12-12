import { ShieldAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { Navigate } from 'react-router-dom';
import { MERCHANT_NAV, visibleNav } from '@/components/shell/nav';
import { useCan } from '@/hooks/useSession';
import type { Action } from '@/lib/permissions';
import { StatusPage } from '@/pages/system/StatusPage';

/**
 * Renders a merchant page only if the active role may use it. The dashboard
 * home sends roles without payments access (e.g. developers) to their first page.
 */
export function RequireAction({ action, children, isHome }: { action: Action; children: ReactNode; isHome?: boolean }) {
  const can = useCan();
  if (can(action)) return <>{children}</>;

  if (isHome) {
    const first = visibleNav(MERCHANT_NAV, can)[0]?.items[0];
    if (first) return <Navigate to={first.to} replace />;
  }
  return (
    <StatusPage
      code="403"
      title="Your role can't open this page"
      description="Ask an owner of this account for access, or switch to another workspace."
      icon={ShieldAlert}
    />
  );
}
