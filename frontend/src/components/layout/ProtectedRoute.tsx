import React from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { PageLoader } from '@/components/patterns/PageLoader';
import { useAppSelector } from '@/hooks/useSession';
import { homePath } from '@/lib/session';

interface ProtectedRouteProps {
  children: React.ReactNode;
  /** Roles allowed at the active merchant (or SUPER_ADMIN for the admin console). */
  allowedRoles?: string[];
  /** The admin console: requires a platform admin, whatever merchant is active. */
  platformAdmin?: boolean;
}

const ProtectedRoute: React.FC<ProtectedRouteProps> = ({ children, allowedRoles, platformAdmin }) => {
  const { isAuthenticated, user, isInitialized } = useAppSelector((state) => state.auth);
  const location = useLocation();

  if (!isInitialized) return <PageLoader />;

  if (!isAuthenticated || !user) {
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  if (platformAdmin) {
    return user.isPlatformAdmin ? <>{children}</> : <Navigate to="/unauthorized" replace />;
  }

  if (allowedRoles) {
    // A platform admin with no merchant selected belongs in the admin console.
    if (!user.merchantId) return <Navigate to={homePath(user)} replace />;
    if (!allowedRoles.includes(user.role)) return <Navigate to="/unauthorized" replace />;
  }

  return <>{children}</>;
};

export default ProtectedRoute;
