import type { NextFunction, Request, Response } from 'express';
import { buildRequestContext } from '../context/request-context.builder';
import { resolveTenantOrReply } from '../context/tenant';
import { replyGrpcError } from '../utils/grpc-errors';
import { callPaymentRead } from './payment-read.client';
import { quoteRefund, refundPayment } from './payment-write.client';
import { csvCell, toHistoryEntry, toInvoice, toLeg, toPayment, toQuote, toRefund, toStats } from './payment.mapper';

/** Rows per page the dashboard may ask for, and the most a CSV export contains. */
const MAX_PAGE_SIZE = 100;
const DEFAULT_PAGE_SIZE = 25;
const EXPORT_MAX_ROWS = Number(process.env.PAYMENT_EXPORT_MAX_ROWS) || 10_000;

const str = (v: unknown) => (typeof v === 'string' ? v.trim() : '');

/** Query string → PaymentFilter. Dates are passed through; payment-service validates them. */
function filterFrom(req: Request) {
  return {
    status: str(req.query.status),
    currency: str(req.query.currency),
    payment_method: str(req.query.method),
    reference: str(req.query.reference),
    settlement_status: str(req.query.settlement),
    from_created_at: str(req.query.from),
    to_created_at: str(req.query.to),
  };
}

function scope(req: Request, res: Response) {
  const tenant = resolveTenantOrReply(req, res);
  if (!tenant) return null;
  return { tenant, metadata: buildRequestContext((req as any).user, tenant.environment, tenant.merchantId) };
}

export class PaymentsController {
  /** GET ?status&currency&method&reference&from&to&limit&cursor */
  async list(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    try {
      const r: any = await callPaymentRead(
        'GetPayments',
        { merchant_id: s.tenant.merchantId, filter: filterFrom(req), after_cursor: str(req.query.cursor), limit },
        s.metadata,
      );
      res.json({ data: (r.payments || []).map(toPayment), nextCursor: r.next_cursor || null, hasMore: Boolean(r.has_more) });
    } catch (err) {
      replyGrpcError(res, err, 'payments');
    }
  }

  /** GET /:id → payment, legs and state history. */
  async detail(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const request = { payment_id: req.params.id, merchant_id: s.tenant.merchantId };
    try {
      const [p, h]: any[] = await Promise.all([
        callPaymentRead('GetPayment', request, s.metadata),
        callPaymentRead('GetPaymentStatusHistory', request, s.metadata),
      ]);
      res.json({ ...toPayment(p.payment), legs: (p.legs || []).map(toLeg), history: (h.entries || []).map(toHistoryEntry) });
    } catch (err) {
      replyGrpcError(res, err, 'payment');
    }
  }

  /** GET /invoices → the merchant's monthly invoices for our fees, newest first. */
  async invoices(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    try {
      const r: any = await callPaymentRead('ListInvoices', { merchant_id: s.tenant.merchantId }, s.metadata);
      res.json({ data: (r.invoices || []).map(toInvoice) });
    } catch (err) {
      replyGrpcError(res, err, 'invoices');
    }
  }

  /** GET /quotes?page&limit → prices given to payers, newest first. */
  async quotes(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    const page = Math.max(parseInt(String(req.query.page), 10) || 1, 1);
    try {
      const r = await callPaymentRead('ListQuotes', { merchant_id: s.tenant.merchantId, limit, offset: (page - 1) * limit }, s.metadata);
      const total = Number(r.total) || 0;
      res.json({ data: (r.quotes || []).map(toQuote), total, page, limit, totalPages: Math.ceil(total / limit) });
    } catch (err) {
      replyGrpcError(res, err, 'quotes');
    }
  }

  /** GET /payer-countries → where customers can pay from now, and how. */
  async payerCountries(req: Request, res: Response) {
    const s = scope(req, res);
    if (!s) return;
    try {
      const r = await callPaymentRead('ListPayerCountries', { merchant_id: s.tenant.merchantId }, s.metadata);
      res.json({
        currency: r.currency,
        countries: (r.countries || []).map((c: any) => ({ country: c.country, name: c.name, currency: c.currency, crossBorder: Boolean(c.cross_border), methods: c.methods || [] })),
      });
    } catch (err) {
      replyGrpcError(res, err, 'payer countries');
    }
  }

  /** GET /refunds?page&limit&paymentId → refunds, newest first. */
  async refunds(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    const page = Math.max(parseInt(String(req.query.page), 10) || 1, 1);
    try {
      const r = await callPaymentRead(
        'GetRefunds',
        { merchant_id: s.tenant.merchantId, payment_id: str(req.query.paymentId), limit, offset: (page - 1) * limit },
        s.metadata,
      );
      const total = Number(r.total) || 0;
      res.json({ data: (r.refunds || []).map(toRefund), total, page, limit, totalPages: Math.ceil(total / limit) });
    } catch (err) {
      replyGrpcError(res, err, 'refunds');
    }
  }

  /** GET /stats?from&to → totals per currency, counts per status, daily series. */
  async stats(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    try {
      const r = await callPaymentRead(
        'GetPaymentStats',
        { merchant_id: s.tenant.merchantId, from_created_at: str(req.query.from), to_created_at: str(req.query.to) },
        s.metadata,
      );
      res.json(toStats(r));
    } catch (err) {
      replyGrpcError(res, err, 'payment stats');
    }
  }

  /** GET /export.csv with the list filters; at most EXPORT_MAX_ROWS rows, newest first. */
  async exportCsv(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const filter = filterFrom(req);
    const rows: ReturnType<typeof toPayment>[] = [];
    let cursor = '';
    try {
      while (rows.length < EXPORT_MAX_ROWS) {
        const r: any = await callPaymentRead(
          'GetPayments',
          { merchant_id: s.tenant.merchantId, filter, after_cursor: cursor, limit: MAX_PAGE_SIZE },
          s.metadata,
        );
        rows.push(...(r.payments || []).map(toPayment));
        if (!r.has_more) break;
        cursor = r.next_cursor;
      }
    } catch (err) {
      replyGrpcError(res, err, 'payments');
      return;
    }

    const columns: [string, (p: ReturnType<typeof toPayment>) => unknown][] = [
      ['id', (p) => p.id],
      ['created_at', (p) => p.createdAt],
      ['status', (p) => p.status],
      ['amount_minor', (p) => p.amount],
      ['currency', (p) => p.currency],
      ['refunded_minor', (p) => p.refundedAmount],
      ['fee_minor', (p) => p.feeAmount],
      ['method', (p) => p.method],
      ['merchant_reference', (p) => p.merchantReference],
      ['customer_id', (p) => p.customerId],
      ['cross_border', (p) => p.isCrossBorder],
      ['settlement_amount_minor', (p) => p.settlementAmount],
      ['settlement_currency', (p) => p.settlementCurrency],
      ['fx_rate', (p) => p.fxRate],
      ['settlement_status', (p) => p.settlementStatus],
      ['reconciled_at', (p) => p.reconciledAt],
    ];
    const lines = [columns.map(([h]) => h).join(','), ...rows.slice(0, EXPORT_MAX_ROWS).map((p) => columns.map(([, f]) => csvCell(f(p))).join(','))];
    const stamp = new Date().toISOString().slice(0, 10);
    res.setHeader('Content-Type', 'text/csv; charset=utf-8');
    res.setHeader('Content-Disposition', `attachment; filename="payments-${s.tenant.environment.toLowerCase()}-${stamp}.csv"`);
    if (rows.length >= EXPORT_MAX_ROWS) res.setHeader('X-Export-Truncated', String(EXPORT_MAX_ROWS));
    res.send(lines.join('\n') + '\n');
  }

  /** GET /:id/refund-quote?amount → what the refund costs the merchant now. Nothing moves. */
  async refundQuote(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const amount = Number(req.query.amount);
    if (!Number.isSafeInteger(amount) || amount <= 0) {
      res.status(400).json({ error: 'amount must be a positive whole number of minor units' });
      return;
    }
    try {
      const q = await quoteRefund({ merchant_id: s.tenant.merchantId, payment_id: req.params.id, amount }, s.metadata);
      res.json({ merchantAmount: Number(q.merchant_amount), merchantCurrency: q.merchant_currency, fxRate: q.fx_rate || null, covered: Boolean(q.covered) });
    } catch (err) {
      replyGrpcError(res, err, 'refund quote');
    }
  }

  /**
   * POST /:id/refund  { amount, reason, maxMerchantAmount? }  with an Idempotency-Key header.
   * maxMerchantAmount is the cost the merchant confirmed (cross-border): a
   * refund that costs more by now is refused.
   */
  async refund(req: Request, res: Response, next: NextFunction) {
    const s = scope(req, res);
    if (!s) return;
    const idempotencyKey = str(req.header('Idempotency-Key'));
    const amount = Number(req.body?.amount);
    if (!idempotencyKey) {
      res.status(400).json({ error: 'Idempotency-Key header is required' });
      return;
    }
    if (!Number.isSafeInteger(amount) || amount <= 0) {
      res.status(400).json({ error: 'amount must be a positive whole number of minor units' });
      return;
    }
    const max = req.body?.maxMerchantAmount ?? 0;
    if (!Number.isSafeInteger(max) || max < 0) {
      res.status(400).json({ error: 'maxMerchantAmount must be a whole number of minor units' });
      return;
    }
    try {
      const r = await refundPayment(
        {
          merchant_id: s.tenant.merchantId,
          payment_id: req.params.id,
          amount,
          reason: str(req.body?.reason),
          idempotency_key: idempotencyKey,
          max_merchant_amount: max,
        },
        s.metadata,
      );
      res.status(r.status === 'FAILED' ? 422 : 202).json({ id: r.refund_id, status: r.status, reason: r.reason || null });
    } catch (err) {
      replyGrpcError(res, err, 'refund');
    }
  }
}
