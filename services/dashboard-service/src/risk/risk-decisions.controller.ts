import type { Request, Response } from 'express';
import { resolveTenantOrReply } from '../context/tenant';
import { logger } from '../utils/logger';

/**
 * A merchant's own risk decisions. risk-service's HTTP API is internal (the
 * gateway does not route it) and trusts the merchantId/environment it is given,
 * so they come only from the tenant resolved from the JWT, never the query.
 */
const MAX_PAGE_SIZE = 100;
const DEFAULT_PAGE_SIZE = 25;
const UPSTREAM_TIMEOUT_MS = 5_000;
const ACTIONS = ['ALLOW', 'FLAG', 'REVIEW', 'BLOCK'] as const;

const baseUrl = () => process.env.RISK_SERVICE_URL?.replace(/\/+$/, '');

/** Only what the merchant needs: no rule ids, no model score. */
export function toDecision(d: any) {
  return {
    id: d.id,
    paymentId: d.paymentId,
    action: d.actionTaken,
    reason: d.reason || '',
    amount: Number(d.amount) || 0,
    currency: d.currency,
    requires3ds: Boolean(d.requires3ds),
    createdAt: d.createdAt,
  };
}

export function toCounts(byAction: Record<string, unknown> | undefined) {
  return Object.fromEntries(ACTIONS.map((a) => [a, Number(byAction?.[a]) || 0]));
}

export class RiskDecisionsController {
  /** GET ?page&limit → { data, total, page, limit, totalPages, byAction } */
  async list(req: Request, res: Response) {
    const tenant = resolveTenantOrReply(req, res);
    if (!tenant) return;
    if (!tenant.merchantId) {
      res.status(400).json({ error: 'Choose a merchant to see its risk decisions' });
      return;
    }
    const base = baseUrl();
    if (!base) {
      res.status(503).json({ error: 'Risk decisions are not available on this deployment' });
      return;
    }
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    const page = Math.max(parseInt(String(req.query.page), 10) || 1, 1);
    const q = new URLSearchParams({
      merchantId: tenant.merchantId,
      environment: tenant.environment,
      limit: String(limit),
      offset: String((page - 1) * limit),
    });
    try {
      const upstream = await fetch(`${base}/api/v1/risk/decisions?${q}`, { signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS) });
      const body: any = await upstream.json().catch(() => ({}));
      if (!upstream.ok) {
        logger.error('risk-service decisions failed', { status: upstream.status, error: body?.error });
        res.status(502).json({ error: 'Could not load risk decisions' });
        return;
      }
      const total = Number(body.total) || 0;
      res.json({
        data: (body.decisions || []).map(toDecision),
        total,
        page,
        limit,
        totalPages: Math.ceil(total / limit),
        byAction: toCounts(body.byAction),
      });
    } catch (err) {
      logger.error('risk-service unreachable', { error: (err as Error)?.message });
      res.status(502).json({ error: 'Could not load risk decisions' });
    }
  }
}
