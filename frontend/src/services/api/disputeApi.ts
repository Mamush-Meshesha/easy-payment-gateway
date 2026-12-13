import { baseApi } from './baseApi';
import type { PaginatedResponse } from './paymentApi';

/** A chargeback: the payer's bank asks for the money back. */
export interface Dispute {
  id: string;
  paymentId: string;
  amount: number;
  currency: string;
  /** FRAUD, PRODUCT_UNACCEPTABLE, UNRECOGNIZED or DUPLICATE. */
  reason: string;
  /** NEEDS_RESPONSE, UNDER_REVIEW, WON, LOST or ACCEPTED. */
  status: string;
  /** What is taken from the balance: another currency for a cross-border payment. held: false = waiting for enough balance, or given back. */
  hold: { amount: number; currency: string; held: boolean } | null;
  /** Last moment to respond; after it the dispute is lost. */
  dueBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface DisputeEvidence {
  id: string;
  fileName: string;
  mimeType: string;
  createdAt: string;
}

export interface DisputeDetail extends Dispute {
  isOverdue: boolean;
  evidence: DisputeEvidence[];
}

export const disputeApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getDisputes: builder.query<PaginatedResponse<Dispute>, { page?: number; limit?: number }>({
      query: (params) => ({ url: '/dashboard/disputes', params }),
      providesTags: ['Dispute'],
    }),
    getDispute: builder.query<DisputeDetail, string>({
      query: (id) => `/dashboard/disputes/${encodeURIComponent(id)}`,
      providesTags: (_r, _e, id) => [{ type: 'Dispute', id }],
    }),
    acceptDispute: builder.mutation<{ status: string }, string>({
      query: (id) => ({ url: `/dashboard/disputes/${encodeURIComponent(id)}/accept`, method: 'POST' }),
      // Accepting reverses funds, so balances change too.
      invalidatesTags: (_r, _e, id) => ['Dispute', { type: 'Dispute', id }, 'Settlement'],
    }),
  }),
});

export const { useGetDisputesQuery, useGetDisputeQuery, useAcceptDisputeMutation } = disputeApi;

/** Disputes the merchant can still act on. */
export const OPEN_DISPUTE_STATUSES = new Set(['NEEDS_RESPONSE', 'UNDER_REVIEW']);
