/** Payment states and grouping, mirroring payment-service's PaymentState. */

export const PAYMENT_STATUSES = [
  'SUCCEEDED',
  'PENDING',
  'PROCESSING',
  'REQUIRES_ACTION',
  'IN_REVIEW',
  'COMPLETION_PENDING',
  'UNKNOWN',
  'FAILED',
  'CANCELLED',
  'EXPIRED',
  'CREATED',
  'INITIATED',
] as const;

/** Finished payments: the base of the success rate. */
export const TERMINAL_STATUSES = new Set(['SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED']);

/** The money's state is not settled yet and the gateway is still confirming it. */
export const NEEDS_CONFIRMATION_STATUSES = new Set(['UNKNOWN', 'COMPLETION_PENDING']);

/** Where the money of a cross-border payment is, as a list filter. */
export const SETTLEMENT_FILTERS = [
  { value: 'PENDING', label: 'On its way' },
  { value: 'SETTLED', label: 'Settled, not paid out' },
  { value: 'PAID_OUT', label: 'Paid out' },
  { value: 'FAILED', label: 'Payout failed' },
  { value: 'RETURN', label: 'Returned to payer' },
];

/** Order of a payment's journey on the detail page. */
export const LEG_ORDER = ['COLLECTION', 'FX', 'SETTLEMENT', 'PAYOUT', 'RETURN'];

export const LEG_LABELS: Record<string, string> = {
  COLLECTION: 'Collection from payer',
  FX: 'Currency conversion',
  SETTLEMENT: 'Settlement between countries',
  PAYOUT: 'Payout to merchant',
  RETURN: 'Return to payer',
};

/** Refund is offered for succeeded payments with something left to refund; a cross-border one once it is paid out. */
export function refundableAmount(p: { status: string; amount: number; refundedAmount: number; isCrossBorder: boolean; settlementStatus: string | null }): number {
  if (p.status !== 'SUCCEEDED' || (p.isCrossBorder && p.settlementStatus !== 'PAID_OUT')) return 0;
  return Math.max(p.amount - p.refundedAmount, 0);
}

/** Succeeded out of succeeded + failed: cancelled and expired are the payer's choice, not the provider's. Null with no outcomes yet. */
export const providerRate = (m: { succeededCount: number; failedCount: number }): number | null =>
  m.succeededCount + m.failedCount > 0 ? m.succeededCount / (m.succeededCount + m.failedCount) : null;
