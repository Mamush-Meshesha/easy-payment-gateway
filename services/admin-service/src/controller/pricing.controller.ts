import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { pricingClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Admin endpoints for the price list (pricing-service). pricing-service
// validates the values and records every change, with the admin who made it,
// in its price history; this maps requests and answers.

const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_HISTORY = 200;

function toPrice(p: any) {
  return {
    id: p.id,
    merchantId: p.merchant_id || null,
    currency: p.currency,
    paymentMethod: p.payment_method || null,
    minVolume: minor(p.min_volume),
    rateBps: minor(p.rate_bps),
    fixedFee: minor(p.fixed_fee),
    updatedAt: new Date(minor(p.updated_at)).toISOString(),
    updatedBy: p.updated_by || null,
  };
}

const actorId = (req: Request) => String((req as any).user?.userId ?? '');

/** A whole number of minor units / basis points, or null. */
function whole(v: unknown): string | null {
  const n = typeof v === 'number' ? v : typeof v === 'string' && v.trim() !== '' ? Number(v) : NaN;
  return Number.isSafeInteger(n) ? String(n) : null;
}

/** The reason for a change, or null after answering 400. */
function reasonOrReply(req: Request, res: Response): string | null {
  const reason = typeof req.body?.reason === 'string' ? req.body.reason.trim() : '';
  if (reason.length < MIN_REASON || reason.length > MAX_REASON) {
    res.status(400).json({ error: 'validation_failed', message: `a reason of ${MIN_REASON}–${MAX_REASON} characters is required` });
    return null;
  }
  return reason;
}

export class PricingController {
  /** GET /prices?currency=&merchantId= */
  list(req: Request, res: Response) {
    const msg = { currency: String(req.query.currency || ''), merchant_id: String(req.query.merchantId || '') };
    call(pricingClient, 'ListPrices', msg, res, (out) => sendMapped(res, () => ({ data: (out.prices || []).map(toPrice) })));
  }

  /** POST /prices { currency, merchantId?, paymentMethod?, minVolume, rateBps, fixedFee, reason } */
  create(req: Request, res: Response) {
    const b = req.body || {};
    const nums = { min_volume: whole(b.minVolume ?? 0), rate_bps: whole(b.rateBps), fixed_fee: whole(b.fixedFee) };
    if (Object.values(nums).some((v) => v === null)) {
      res.status(400).json({ error: 'validation_failed', message: 'minVolume, rateBps and fixedFee must be whole numbers' });
      return;
    }
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = {
      currency: String(b.currency ?? ''),
      merchant_id: String(b.merchantId ?? ''),
      payment_method: String(b.paymentMethod ?? ''),
      ...nums,
      actor_id: actorId(req),
      reason,
    };
    call(pricingClient, 'CreatePrice', msg, res, (out) => {
      logger.info('Price created', { price: out.id, currency: out.currency, actor: msg.actor_id });
      sendMapped(res, () => toPrice(out));
    });
  }

  /** PUT /prices/:id { rateBps, fixedFee, reason } (the scope of a row cannot change) */
  update(req: Request, res: Response) {
    const b = req.body || {};
    const nums = { rate_bps: whole(b.rateBps), fixed_fee: whole(b.fixedFee) };
    if (Object.values(nums).some((v) => v === null)) {
      res.status(400).json({ error: 'validation_failed', message: 'rateBps and fixedFee must be whole numbers' });
      return;
    }
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = { id: String(req.params.id), ...nums, actor_id: actorId(req), reason };
    call(pricingClient, 'UpdatePrice', msg, res, (out) => {
      logger.info('Price changed', { price: out.id, actor: msg.actor_id });
      sendMapped(res, () => toPrice(out));
    });
  }

  /** DELETE /prices/:id { reason } */
  remove(req: Request, res: Response) {
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = { id: String(req.params.id), actor_id: actorId(req), reason };
    call(pricingClient, 'DeletePrice', msg, res, () => {
      logger.info('Price deleted', { price: msg.id, actor: msg.actor_id });
      res.status(204).end();
    });
  }

  /** GET /prices/history?currency=&limit= : newest first. */
  history(req: Request, res: Response) {
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || 50, 1), MAX_HISTORY);
    call(pricingClient, 'ListPriceChanges', { currency: String(req.query.currency || ''), limit }, res, (out) =>
      sendMapped(res, () => ({
        data: (out.changes || []).map((c: any) => ({
          id: c.id,
          priceId: c.price_id,
          action: c.action,
          before: c.before ? toPrice(c.before) : null,
          after: c.after ? toPrice(c.after) : null,
          actorId: c.actor_id,
          reason: c.reason || null,
          changedAt: new Date(minor(c.changed_at)).toISOString(),
        })),
      })),
    );
  }
}
