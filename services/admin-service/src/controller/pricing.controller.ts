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
    corridorId: p.corridor_id || null,
    minFee: minor(p.min_fee) || null,
    maxFee: minor(p.max_fee) || null,
    allowBelowCost: Boolean(p.allow_below_cost),
  };
}

const KINDS = ['COST', 'SHARE', 'TAX'];

function toSetting(s: any) {
  const value = s.cost
    ? {
        leg: s.cost.leg,
        partner: s.cost.partner,
        currency: s.cost.currency,
        rateBps: minor(s.cost.rate_bps),
        fixedFee: minor(s.cost.fixed_fee),
        messageFee: minor(s.cost.message_fee),
        paymentsPerMessage: minor(s.cost.payments_per_message),
      }
    : s.share
      ? { corridorId: s.share.corridor_id || null, lines: (s.share.lines || []).map((l: any) => ({ party: l.party, bps: minor(l.bps) })) }
      : { country: s.tax?.country, name: s.tax?.name, rateBps: minor(s.tax?.rate_bps) };
  return {
    id: minor(s.id),
    value,
    removed: Boolean(s.removed),
    changedAt: new Date(minor(s.changed_at)).toISOString(),
    actorId: s.actor_id,
    reason: s.reason,
  };
}

/** The body's value as pricing-service takes it, or null when a number in it is not whole. */
function settingValue(kind: string, v: any): object | null {
  const ints = (names: Record<string, unknown>) => {
    const out = Object.fromEntries(Object.entries(names).map(([k, n]) => [k, whole(n ?? 0)]));
    return Object.values(out).some((n) => n === null) ? null : out;
  };
  if (kind === 'COST') {
    const n = ints({ rate_bps: v.rateBps, fixed_fee: v.fixedFee, message_fee: v.messageFee, payments_per_message: v.paymentsPerMessage ?? 1 });
    return n && { cost: { leg: String(v.leg ?? ''), partner: String(v.partner ?? ''), currency: String(v.currency ?? ''), ...n } };
  }
  if (kind === 'TAX') {
    const n = ints({ rate_bps: v.rateBps });
    return n && { tax: { country: String(v.country ?? ''), name: String(v.name ?? ''), ...n } };
  }
  const lines = (Array.isArray(v.lines) ? v.lines : []).map((l: any) => ({ party: String(l?.party ?? ''), bps: whole(l?.bps) }));
  return lines.some((l: any) => l.bps === null) ? null : { share: { corridor_id: String(v.corridorId ?? ''), lines } };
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
    const nums = { min_volume: whole(b.minVolume ?? 0), rate_bps: whole(b.rateBps), fixed_fee: whole(b.fixedFee), min_fee: whole(b.minFee ?? 0), max_fee: whole(b.maxFee ?? 0) };
    if (Object.values(nums).some((v) => v === null)) {
      res.status(400).json({ error: 'validation_failed', message: 'minVolume, rateBps, fixedFee, minFee and maxFee must be whole numbers' });
      return;
    }
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = {
      currency: String(b.currency ?? ''),
      merchant_id: String(b.merchantId ?? ''),
      payment_method: String(b.paymentMethod ?? ''),
      corridor_id: String(b.corridorId ?? ''),
      allow_below_cost: b.allowBelowCost === true,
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
    const nums = { rate_bps: whole(b.rateBps), fixed_fee: whole(b.fixedFee), min_fee: whole(b.minFee ?? 0), max_fee: whole(b.maxFee ?? 0) };
    if (Object.values(nums).some((v) => v === null)) {
      res.status(400).json({ error: 'validation_failed', message: 'rateBps, fixedFee, minFee and maxFee must be whole numbers' });
      return;
    }
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = { id: String(req.params.id), ...nums, allow_below_cost: b.allowBelowCost === true, actor_id: actorId(req), reason };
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

  /** GET /pricing/settings?kind=COST|SHARE|TAX&history=true : partner costs, revenue shares or taxes. */
  settings(req: Request, res: Response) {
    const kind = String(req.query.kind ?? '');
    if (!KINDS.includes(kind)) {
      res.status(400).json({ error: 'validation_failed', message: `kind must be one of ${KINDS.join(', ')}` });
      return;
    }
    const msg = { kind, history: req.query.history === 'true', limit: MAX_HISTORY };
    call(pricingClient, 'ListSettings', msg, res, (out) => sendMapped(res, () => ({ data: (out.settings || []).map(toSetting) })));
  }

  /** PUT /pricing/settings { kind, value, removed?, reason } : sets a value, or ends it. */
  saveSetting(req: Request, res: Response) {
    const b = req.body || {};
    const value = KINDS.includes(b.kind) && b.value && typeof b.value === 'object' ? settingValue(b.kind, b.value) : null;
    if (!value) {
      res.status(400).json({ error: 'validation_failed', message: 'a kind and its value with whole numbers are required' });
      return;
    }
    const reason = reasonOrReply(req, res);
    if (reason === null) return;
    const msg = { setting: { ...value, removed: b.removed === true, actor_id: actorId(req), reason } };
    call(pricingClient, 'SaveSetting', msg, res, (out) => {
      logger.info('Pricing setting saved', { kind: b.kind, setting: value, removed: msg.setting.removed, actor: msg.setting.actor_id });
      sendMapped(res, () => toSetting(out));
    });
  }
}
