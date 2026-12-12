import { baseApi } from './baseApi';

/** A payment as dashboard-service returns it; amounts are integer minor units. */
export interface Payment {
  id: string;
  status: string;
  amount: number;
  currency: string;
  method: string;
  customerId: string;
  merchantReference: string;
  refundedAmount: number;
  createdAt: string;
  updatedAt: string;
  isCrossBorder: boolean;
  settlementCurrency: string | null;
  settlementAmount: number | null;
  fxRate: string | null;
  feeAmount: number;
  settlementStatus: string | null;
  payerCountry: string | null;
}

export interface PaymentLeg {
  leg: 'COLLECTION' | 'FX' | 'PAYOUT' | string;
  status: string;
  providerCode: string | null;
  amount: number;
  currency: string;
  costAmount: number;
  costCurrency: string | null;
  startedAt: string;
  completedAt: string | null;
}

export interface PaymentHistoryEntry {
  status: string;
  reason: string | null;
  at: string;
}

export interface PaymentDetail extends Payment {
  legs: PaymentLeg[];
  history: PaymentHistoryEntry[];
}

/** List filters; also the URL query of the payments page. */
export interface PaymentFilters {
  status?: string;
  currency?: string;
  method?: string;
  reference?: string;
  from?: string; // RFC 3339
  to?: string; // RFC 3339, exclusive
}

export interface PaymentPage {
  data: Payment[];
  nextCursor: string | null;
  hasMore: boolean;
}

export interface PaymentStats {
  currencies: { currency: string; succeededAmount: number; succeededCount: number; refundedAmount: number; feeAmount: number }[];
  statuses: { status: string; count: number }[];
  daily: { date: string; currency: string; succeededAmount: number; succeededCount: number; totalCount: number }[];
  /** Outcomes per payment method; the method in canonical form (e.g. CBEBIRR). */
  methods: { method: string; totalCount: number; succeededCount: number; failedCount: number }[];
  /** Outcomes per provider (its id), for payments already routed to one. */
  providers: { providerId: string; totalCount: number; succeededCount: number; failedCount: number }[];
}

export interface RefundResult {
  id: string;
  status: string;
  reason: string | null;
}

/** Older list endpoints (refunds, webhooks…) still page by number. */
export interface PaginatedResponse<T> {
  data: T[];
  total: number;
  page: number;
  limit: number;
  totalPages?: number;
}

/** What a refund costs the merchant now. */
export interface RefundQuote {
  merchantAmount: number;
  merchantCurrency: string;
  /** Cross-border: 1 merchantCurrency = fxRate of the payment's currency. */
  fxRate: string | null;
  /** The merchant's balance, less what is owed to payouts, is enough. */
  covered: boolean;
}

export const paymentApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getPayments: builder.query<PaymentPage, PaymentFilters & { cursor?: string; limit?: number }>({
      query: (params) => ({ url: '/dashboard/payments', params }),
      providesTags: ['Payment'],
    }),
    getPayment: builder.query<PaymentDetail, string>({
      query: (id) => `/dashboard/payments/${encodeURIComponent(id)}`,
      providesTags: (_r, _e, id) => [{ type: 'Payment', id }],
    }),
    getPaymentStats: builder.query<PaymentStats, { from: string; to: string }>({
      query: (params) => ({ url: '/dashboard/payments/stats', params }),
      providesTags: ['Payment'],
    }),
    getRefundQuote: builder.query<RefundQuote, { paymentId: string; amount: number }>({
      query: ({ paymentId, amount }) => ({ url: `/dashboard/payments/${encodeURIComponent(paymentId)}/refund-quote`, params: { amount } }),
      keepUnusedDataFor: 0, // the rate moves
    }),
    refundPayment: builder.mutation<RefundResult, { paymentId: string; amount: number; reason: string; maxMerchantAmount?: number; idempotencyKey: string }>({
      query: ({ paymentId, idempotencyKey, ...body }) => ({
        url: `/dashboard/payments/${encodeURIComponent(paymentId)}/refund`,
        method: 'POST',
        headers: { 'Idempotency-Key': idempotencyKey },
        body,
      }),
      invalidatesTags: (_r, _e, { paymentId }) => ['Payment', 'Refund', { type: 'Payment', id: paymentId }],
    }),
  }),
});

export const { useGetPaymentsQuery, useGetPaymentQuery, useGetPaymentStatsQuery, useRefundPaymentMutation, useGetRefundQuoteQuery } = paymentApi;
