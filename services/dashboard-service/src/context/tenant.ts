import type { NextFunction, Request, Response } from 'express';

export type Environment = 'TEST' | 'LIVE';

export interface Tenant {
  /** '' only for a platform admin with no merchant selected. */
  merchantId: string;
  environment: Environment;
  isSuperAdmin: boolean;
}

export class TenantError extends Error {
  constructor(readonly status: 400 | 403, message: string) {
    super(message);
  }
}

interface RoleScope {
  role: string;
  merchantId?: string | null;
}

const ENVIRONMENTS: readonly Environment[] = ['TEST', 'LIVE'];
const DEFAULT_ENVIRONMENT: Environment = 'LIVE';

/**
 * The merchant and environment a request acts on.
 *
 * - `X-Merchant-Id` selects one of the caller's own merchants. It is honoured
 *   only when the JWT holds a role for that merchant (a SUPER_ADMIN may name
 *   any merchant); otherwise the request is refused, never silently widened.
 * - Without the header the caller's first merchant role is used, as before.
 * - `X-Environment` must be TEST or LIVE (default LIVE); anything else is 400.
 */
export function resolveTenant(req: Request): Tenant {
  const roles: RoleScope[] = Array.isArray((req as any).user?.roles) ? (req as any).user.roles : [];
  const isSuperAdmin = roles.some((r) => r.role === 'SUPER_ADMIN');

  const rawEnv = req.header('x-environment')?.trim().toUpperCase();
  if (rawEnv && !ENVIRONMENTS.includes(rawEnv as Environment)) {
    throw new TenantError(400, 'X-Environment must be TEST or LIVE');
  }
  const environment = (rawEnv as Environment) || DEFAULT_ENVIRONMENT;

  const requested = req.header('x-merchant-id')?.trim();
  if (requested) {
    if (roles.some((r) => r.merchantId === requested) || isSuperAdmin) {
      return { merchantId: requested, environment, isSuperAdmin };
    }
    throw new TenantError(403, 'Forbidden: no access to this merchant');
  }

  const merchantId = roles.find((r) => r.merchantId)?.merchantId || '';
  if (!merchantId && !isSuperAdmin) {
    throw new TenantError(403, 'Forbidden: merchant context required');
  }
  return { merchantId, environment, isSuperAdmin };
}

/**
 * Route guard: resolves the tenant and requires one of `allowedRoles` *at that
 * merchant* (a role at another merchant does not count). SUPER_ADMIN passes.
 * The resolved tenant is kept in res.locals for the controller.
 */
export function requireTenantRole(allowedRoles: string[]) {
  return (req: Request, res: Response, next: NextFunction) => {
    if (!(req as any).user) {
      res.status(401).json({ error: 'Unauthorized: User not authenticated' });
      return;
    }
    const tenant = resolveTenantOrReply(req, res);
    if (!tenant) return;
    const roles: RoleScope[] = (req as any).user.roles || [];
    const allowed = tenant.isSuperAdmin || roles.some((r) => r.merchantId === tenant.merchantId && allowedRoles.includes(r.role));
    if (!allowed) {
      res.status(403).json({ error: 'Forbidden: Insufficient permissions for this merchant' });
      return;
    }
    res.locals.tenant = tenant;
    next();
  };
}

/** resolveTenant for controllers: answers the request itself and returns null when refused. */
export function resolveTenantOrReply(req: Request, res: Response): Tenant | null {
  if (res.locals?.tenant) return res.locals.tenant as Tenant;
  try {
    return resolveTenant(req);
  } catch (e) {
    if (e instanceof TenantError) {
      res.status(e.status).json({ error: e.message });
      return null;
    }
    throw e;
  }
}
