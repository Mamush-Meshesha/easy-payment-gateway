import type { Request, Response } from 'express';
import { resolveTenantOrReply } from '../context/tenant';
import { logger } from '../utils/logger';
import { callDisputes, DisputeServiceError } from './dispute.client';

const MAX_PAGE_SIZE = 100;
const DEFAULT_PAGE_SIZE = 25;
/** Client errors from dispute-service that are safe to pass on as they are. */
const PASS_THROUGH = new Set([400, 404, 409]);

export function toDispute(d: any) {
  return {
    id: d.id,
    paymentId: d.paymentId,
    amount: Number(d.amount) || 0,
    currency: d.currency,
    reason: d.reason,
    status: d.status,
    // What is held from the merchant's balance; another currency for a cross-border payment.
    hold: d.holdCurrency ? { amount: Number(d.holdAmount), currency: d.holdCurrency, held: d.moneyState === 'HELD' } : null,
    dueBy: d.dueBy,
    createdAt: d.createdAt,
    updatedAt: d.updatedAt,
  };
}

function scope(req: Request, res: Response) {
  const tenant = resolveTenantOrReply(req, res);
  if (!tenant) return null;
  if (!tenant.merchantId) {
    res.status(400).json({ error: 'Choose a merchant to see its disputes' });
    return null;
  }
  return { merchantId: tenant.merchantId, environment: tenant.environment };
}

function reply(res: Response, err: unknown) {
  if (err instanceof DisputeServiceError && PASS_THROUGH.has(err.status)) {
    res.status(err.status).json({ error: err.message });
    return;
  }
  logger.error('dispute-service call failed', { error: (err as Error)?.message });
  res.status(err instanceof DisputeServiceError && err.status === 503 ? 503 : 502).json({ error: 'Could not reach disputes' });
}

const idParam = (req: Request) => encodeURIComponent(String(req.params.id));

export class DisputesController {
  /** GET ?page&limit → { data, total, page, limit, totalPages } */
  async list(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    const page = Math.max(parseInt(String(req.query.page), 10) || 1, 1);
    try {
      const r = await callDisputes('GET', `?limit=${limit}&offset=${(page - 1) * limit}`, s);
      const total = Number(r.total) || 0;
      res.json({ data: (r.data || []).map(toDispute), total, page, limit, totalPages: Math.ceil(total / limit) });
    } catch (err) {
      reply(res, err);
    }
  }

  /** GET /:id → the dispute, its evidence and whether the response deadline has passed. */
  async detail(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    try {
      const r = await callDisputes('GET', `/${idParam(req)}`, s);
      res.json({
        ...toDispute(r.dispute),
        isOverdue: Boolean(r.isOverdue),
        evidence: (r.evidence || []).map((e: any) => ({ id: e.id, fileName: e.fileName, mimeType: e.mimeType, createdAt: e.createdAt })),
      });
    } catch (err) {
      reply(res, err);
    }
  }

  /** POST /:id/accept → the merchant concedes; the disputed amount is reversed. */
  async accept(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    try {
      await callDisputes('POST', `/${idParam(req)}/accept`, s);
      res.json({ status: 'ACCEPTED' });
    } catch (err) {
      reply(res, err);
    }
  }
}
