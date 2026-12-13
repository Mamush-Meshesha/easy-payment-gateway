export type Tone = 'success' | 'warning' | 'danger' | 'info' | 'neutral';

const STATUS_TONES: Record<string, Tone> = {
  SUCCEEDED: 'success', SUCCESS: 'success', COMPLETED: 'success', PAID: 'success', ACTIVE: 'success',
  APPROVED: 'success', VERIFIED: 'success', DELIVERED: 'success', SETTLED: 'success', WON: 'success', ALLOW: 'success',
  PENDING: 'warning', PROCESSING: 'warning', COMPLETION_PENDING: 'warning', REQUIRES_ACTION: 'warning',
  UNDER_REVIEW: 'warning', IN_REVIEW: 'warning', REVIEW: 'warning', NEEDS_RESPONSE: 'warning', PAST_DUE: 'warning', OPEN: 'warning',
  FLAG: 'warning', REQUESTED: 'info', TRIALING: 'info', RETRY_WAIT: 'info', UNKNOWN: 'info', SCHEDULED: 'info', REFUNDED: 'info',
  PARTIALLY_REFUNDED: 'info', PAID_OUT: 'success', RETURN_PENDING: 'warning', RETURNED: 'info', RETURN_FAILED: 'danger',
  FAILED: 'danger', DECLINED: 'danger', REJECTED: 'danger', SUSPENDED: 'danger', FROZEN: 'danger', LOST: 'danger',
  DEAD_LETTER: 'danger', DEAD_LETTERED: 'danger', DELIVERING: 'info', BLOCK: 'danger', UNCOLLECTIBLE: 'danger', DISPUTED: 'danger',
  CANCELLED: 'neutral', CANCELED: 'neutral', EXPIRED: 'neutral', VOIDED: 'neutral', IDLE: 'neutral',
};

export function statusTone(status: string): Tone {
  return STATUS_TONES[status?.toUpperCase()] ?? 'neutral';
}

/** "COMPLETION_PENDING" → "Completion pending". */
export function humanizeStatus(status: string): string {
  const s = (status || '').replace(/_/g, ' ').toLowerCase();
  return s.charAt(0).toUpperCase() + s.slice(1);
}
