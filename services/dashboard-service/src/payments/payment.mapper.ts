/** Shapes payment-service read models for the dashboard (camelCase, numeric amounts). */

// proto-loader returns int64 as strings; minor units stay far below 2^53.
const num = (v: unknown): number => (v === undefined || v === null || v === '' ? 0 : Number(v));

export function toPayment(p: any) {
  return {
    id: p.payment_id,
    status: p.status,
    amount: num(p.amount),
    currency: p.currency,
    method: p.payment_method,
    customerId: p.customer_id,
    merchantReference: p.merchant_reference,
    refundedAmount: num(p.refunded_amount),
    createdAt: p.created_at,
    updatedAt: p.updated_at,
    isCrossBorder: Boolean(p.is_cross_border),
    settlementCurrency: p.settlement_currency || null,
    settlementAmount: p.is_cross_border ? num(p.settlement_amount) : null,
    fxRate: p.fx_rate || null,
    feeAmount: num(p.fee_amount),
    taxAmount: num(p.tax_amount),
    settlementStatus: p.settlement_status || null,
    payerCountry: p.payer_country || null,
    reconciledAt: p.reconciled_at || null,
  };
}

export function toLeg(l: any) {
  return {
    leg: l.leg,
    status: l.status,
    providerCode: l.provider_code || null,
    amount: num(l.amount),
    currency: l.currency,
    costAmount: num(l.cost_amount),
    costCurrency: l.cost_currency || null,
    startedAt: l.started_at,
    completedAt: l.completed_at || null,
    expectedAt: l.expected_at || null,
  };
}

export function toQuote(q: any) {
  return {
    id: q.id,
    status: q.status,
    payerCountry: q.payer_country || null,
    payerAmount: num(q.payer_amount),
    payerCurrency: q.payer_currency,
    merchantAmount: num(q.merchant_amount),
    merchantCurrency: q.merchant_currency,
    feeAmount: num(q.fee_amount),
    fxRate: q.fx_rate || null,
    method: q.payment_method,
    paymentId: q.payment_id || null,
    checkout: Boolean(q.checkout),
    createdAt: q.created_at,
    expiresAt: q.expires_at,
  };
}

export function toInvoice(i: any) {
  const party = (p: any) => ({ name: p?.name || '', country: p?.country || null, taxId: p?.tax_id || null, address: p?.address || null });
  return {
    id: i.id,
    number: i.number,
    period: i.period,
    issuedAt: i.issued_at,
    seller: party(i.seller),
    buyer: party(i.buyer),
    lines: (i.lines || []).map((l: any) => ({
      currency: l.currency,
      taxCountry: l.tax_country || null,
      payments: num(l.payments),
      returned: num(l.returned),
      volume: num(l.volume),
      fee: num(l.fee),
      tax: num(l.tax),
    })),
  };
}

export function toRefund(r: any) {
  return {
    id: r.id,
    paymentId: r.payment_id,
    amount: Number(r.amount) || 0,
    currency: r.currency,
    status: r.status,
    reason: r.reason || null,
    // Cross-border: what it took from the merchant's balance.
    merchantAmount: r.merchant_currency ? Number(r.merchant_amount) : null,
    merchantCurrency: r.merchant_currency || null,
    createdAt: r.created_at,
    updatedAt: r.updated_at,
  };
}

export function toHistoryEntry(h: any) {
  return { status: h.status, reason: h.reason || null, at: h.recorded_at };
}

export function toStats(s: any) {
  return {
    currencies: (s.currencies || []).map((c: any) => ({
      currency: c.currency,
      succeededAmount: num(c.succeeded_amount),
      succeededCount: num(c.succeeded_count),
      refundedAmount: num(c.refunded_amount),
      feeAmount: num(c.fee_amount),
    })),
    statuses: (s.statuses || []).map((c: any) => ({ status: c.status, count: num(c.count) })),
    daily: (s.daily || []).map((d: any) => ({
      date: d.date,
      currency: d.currency,
      succeededAmount: num(d.succeeded_amount),
      succeededCount: num(d.succeeded_count),
      totalCount: num(d.total_count),
    })),
    methods: (s.methods || []).map((m: any) => ({
      method: m.method,
      totalCount: num(m.total_count),
      succeededCount: num(m.succeeded_count),
      failedCount: num(m.failed_count),
    })),
    providers: (s.providers || []).map((p: any) => ({
      providerId: p.provider_id,
      totalCount: num(p.total_count),
      succeededCount: num(p.succeeded_count),
      failedCount: num(p.failed_count),
    })),
  };
}

/** One CSV cell; text starting with = + - @ is neutralised so spreadsheets don't run it as a formula. */
export function csvCell(v: unknown): string {
  let s = v === null || v === undefined ? '' : String(v);
  if (typeof v === 'string' && /^[=+\-@\t\r]/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}
