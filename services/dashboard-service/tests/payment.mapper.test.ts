import { csvCell, toInvoice, toPayment, toRefund, toStats } from '../src/payments/payment.mapper';
import { toDispute } from '../src/disputes/disputes.controller';
import { toDelivery } from '../src/controller/webhook-read.controller';

describe('payment mapper', () => {
  it('turns int64 strings into numbers and keeps cross-border fields', () => {
    const p = toPayment({
      payment_id: 'p1', status: 'SUCCEEDED', amount: '125050', currency: 'ETB', refunded_amount: '0',
      is_cross_border: true, settlement_currency: 'KES', settlement_amount: '2460061', fx_rate: '2.46', fee_amount: '1800',
    });
    expect(p).toMatchObject({ id: 'p1', amount: 125050, settlementAmount: 2460061, settlementCurrency: 'KES', feeAmount: 1800, isCrossBorder: true });
  });

  it('leaves settlement fields empty for domestic payments', () => {
    expect(toPayment({ payment_id: 'p2', amount: '5', is_cross_border: false, settlement_amount: '0' })).toMatchObject({
      isCrossBorder: false, settlementAmount: null, settlementCurrency: null, fxRate: null,
    });
  });

  it('maps stats', () => {
    const s = toStats({ currencies: [{ currency: 'ETB', succeeded_amount: '10', succeeded_count: '1', refunded_amount: '0', fee_amount: '0' }], daily: [{ date: '2026-12-10', currency: 'ETB', succeeded_amount: '10', succeeded_count: '1', total_count: '2' }] });
    expect(s.currencies[0].succeededAmount).toBe(10);
    expect(s.daily[0].totalCount).toBe(2);
    expect(s.statuses).toEqual([]);
  });
});

describe('toInvoice', () => {
  it('turns int64 strings into numbers and empty fields into null', () => {
    const line = { currency: 'ETB', tax_country: '', payments: '2', returned: '0', volume: '10000', fee: '320', tax: '0' };
    expect(toInvoice({ id: 'i1', number: 'INV-2026-000001', period: '2026-11', issued_at: 't', seller: { name: 'S', tax_id: 'T' }, buyer: { name: 'B' }, lines: [line] })).toEqual({
      id: 'i1', number: 'INV-2026-000001', period: '2026-11', issuedAt: 't',
      seller: { name: 'S', country: null, taxId: 'T', address: null }, buyer: { name: 'B', country: null, taxId: null, address: null },
      lines: [{ currency: 'ETB', taxCountry: null, payments: 2, returned: 0, volume: 10000, fee: 320, tax: 0 }],
    });
  });
});

describe('toRefund', () => {
  it('maps snake_case and int64 strings, keeping the merchant reason', () => {
    expect(
      toRefund({ id: 'r1', payment_id: 'p1', amount: '100', currency: 'ETB', status: 'UNKNOWN', reason: 'Item returned', created_at: 'c', updated_at: 'u' }),
    ).toEqual({ id: 'r1', paymentId: 'p1', amount: 100, currency: 'ETB', status: 'UNKNOWN', reason: 'Item returned', merchantAmount: null, merchantCurrency: null, createdAt: 'c', updatedAt: 'u' });
  });
});

describe('csvCell', () => {
  it('quotes separators and neutralises formulas', () => {
    expect(csvCell('a,b')).toBe('"a,b"');
    expect(csvCell('say "hi"')).toBe('"say ""hi"""');
    expect(csvCell('=HYPERLINK("x")')).toBe(`"'=HYPERLINK(""x"")"`);
    expect(csvCell('-cmd')).toBe("'-cmd");
    expect(csvCell(-5)).toBe('-5');
    expect(csvCell(null)).toBe('');
    expect(csvCell(42)).toBe('42');
  });
});

describe('toDispute', () => {
  it('keeps only the fields the dashboard shows', () => {
    const d = toDispute({ id: 'd1', paymentId: 'p1', merchantId: 'm1', environment: 'TEST', amount: 8900, currency: 'ETB', reason: 'FRAUD', status: 'NEEDS_RESPONSE', dueBy: 'x', createdAt: 'c', updatedAt: 'u' });
    expect(d).toEqual({ id: 'd1', paymentId: 'p1', amount: 8900, currency: 'ETB', reason: 'FRAUD', status: 'NEEDS_RESPONSE', hold: null, dueBy: 'x', createdAt: 'c', updatedAt: 'u' });
  });
});

describe('toDelivery', () => {
  it('maps snake_case and drops the merchant id', () => {
    expect(
      toDelivery({ id: 'd1', merchant_id: 'm1', event_type: 'payment.succeeded', status: 'FAILED', attempt_count: 3, created_at: 'c', next_retry_at: '', last_error: 'timeout', payload: '{}' }),
    ).toEqual({ id: 'd1', eventType: 'payment.succeeded', status: 'FAILED', attemptCount: 3, createdAt: 'c', nextRetryAt: null, lastError: 'timeout', payload: '{}' });
  });
});
