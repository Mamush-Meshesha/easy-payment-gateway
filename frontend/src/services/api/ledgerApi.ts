import { baseApi } from './baseApi';

/** What one ledger entry did to one of the merchant's balances. */
export interface BalanceChange {
  /** MERCHANT_PAYABLE (available), SETTLEMENT_RESERVE (reserved for a payout) or SETTLED (paid out). */
  accountGroup: string;
  /** Signed, integer minor units. */
  amount: number;
}

export interface LedgerEntry {
  id: string;
  /** PAYMENT, PAYMENT_FX, REFUND, SETTLEMENT_*, DISPUTE_*, or a reconciliation type. */
  type: string;
  referenceId: string;
  providerTransactionId: string | null;
  currency: string;
  /** Total size of the entry, integer minor units. */
  amount: number;
  changes: BalanceChange[];
  effectiveAt: string;
}

export interface LedgerPage {
  entries: LedgerEntry[];
  nextCursor: string | null;
  hasMore: boolean;
}

export const ledgerApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getLedgerEntries: builder.query<LedgerPage, { currency?: string; cursor?: string; limit?: number }>({
      query: (params) => ({ url: '/dashboard/transactions', params }),
      providesTags: ['Payment', 'Refund', 'Settlement'],
    }),
  }),
});

export const { useGetLedgerEntriesQuery } = ledgerApi;

const ENTRY_LABELS: Record<string, string> = {
  PAYMENT: 'Payment',
  PAYMENT_FX: 'Cross-border payment',
  REFUND: 'Refund',
  SETTLEMENT_RESERVE: 'Payout started',
  SETTLEMENT_RELEASE: 'Payout cancelled',
  SETTLEMENT_COMPLETE: 'Payout sent',
  DISPUTE_FREEZE: 'Dispute: funds held',
  DISPUTE_RELEASE: 'Dispute: funds released',
  DISPUTE_REVERSAL: 'Dispute lost',
};

const BALANCE_LABELS: Record<string, string> = {
  MERCHANT_PAYABLE: 'Available',
  SETTLEMENT_RESERVE: 'Reserved',
  SETTLED: 'Paid out',
};

export const entryLabel = (type: string) => ENTRY_LABELS[type] ?? type.replaceAll('_', ' ').toLowerCase().replace(/^\w/, (c) => c.toUpperCase());
export const balanceLabel = (group: string) => BALANCE_LABELS[group] ?? group;

/** Entries whose reference is a payment ID, so they can open the payment. */
export const PAYMENT_REFERENCE_TYPES = new Set(['PAYMENT', 'PAYMENT_FX', 'DISPUTE_FREEZE', 'DISPUTE_RELEASE', 'DISPUTE_REVERSAL']);
