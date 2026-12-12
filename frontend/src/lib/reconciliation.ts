import type { ReconciliationJob, ReconciliationJobStatus } from '@/services/api/adminApi';

/** Columns reconciliation-service reads from a statement CSV (header names, case-insensitive). */
export const STATEMENT_COLUMNS = {
  required: ['provider_transaction_id', 'amount'],
  optional: ['fee', 'currency', 'status'],
};

/** Jobs still matching; the pages refresh until none are. */
export const RUNNING: ReconciliationJobStatus[] = ['PENDING', 'PROCESSING'];
export const REFRESH_WHILE_RUNNING_MS = 3000;

export const isRunning = (j: Pick<ReconciliationJob, 'status'>) => RUNNING.includes(j.status);

export function jobTone(status: ReconciliationJobStatus) {
  if (status === 'COMPLETED') return 'success' as const;
  if (status === 'FAILED') return 'danger' as const;
  return 'warning' as const;
}

/** What each exception type means for the person resolving it. */
export const EXCEPTION_HELP: Record<string, string> = {
  MISSING_IN_LEDGER: 'The provider reports this transaction; we have no record of it.',
  MISSING_IN_PROVIDER: 'We recorded this payment; the provider statement does not include it.',
  AMOUNT_MISMATCH: 'The provider and our ledger disagree on the amount.',
  STATUS_MISMATCH: 'The provider and our ledger disagree on whether it succeeded.',
  CURRENCY_MISMATCH: 'The provider and our ledger disagree on the currency.',
  DUPLICATE_PROVIDER_RECORD: 'The statement lists this transaction more than once.',
  DUPLICATE_INTERNAL_RECORD: 'Our ledger holds this transaction more than once.',
  UNEXPECTED_FEE: 'The provider charged a fee we did not expect.',
  FEE_SKEW: 'The provider fee differs from the fee we expected.',
  TIMING_FLOAT: 'In our ledger but not yet in this statement; it may appear in the next one.',
  GHOST_SETTLEMENT: 'The provider settled money with no matching payment.',
};
