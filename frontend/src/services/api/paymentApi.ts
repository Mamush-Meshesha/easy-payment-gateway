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
  /** The part of feeAmount that is tax. */
  taxAmount: number;
  settlementStatus: string | null;
  payerCountry: string | null;
  /** When every part of the journey was found on the partners' statements. */
  reconciledAt: string | null;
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
  /** A settlement that missed the banks' cut-off: when it can next go on. */
  expectedAt?: string | null;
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
  /** Settlement status; RETURN = any that goes or went back to the payer. */
  settlement?: string;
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

/** A price given to a payer. */
export interface Quote {
  id: string;
  status: 'OPEN' | 'USED' | 'EXPIRED';
  payerCountry: string | null;
  payerAmount: number;
  payerCurrency: string;
  /** After our fee. */
  merchantAmount: number;
  merchantCurrency: string;
  feeAmount: number;
  fxRate: string | null;
  method: string;
  paymentId: string | null;
  /** Made on a checkout page, not by the API. */
  checkout: boolean;
  createdAt: string;
  expiresAt: string;
}

export interface PayerCountries {
  /** What the merchant is paid in. */
  currency: string;
  countries: { country: string; name: string; currency: string; crossBorder: boolean; methods: string[] }[];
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
    getQuotes: builder.query<PaginatedResponse<Quote>, { page: number; limit: number }>({
      query: (params) => ({ url: '/dashboard/quotes', params }),
      providesTags: ['Payment'],
    }),
    getPayerCountries: builder.query<PayerCountries, void>({
      query: () => '/dashboard/payer-countries',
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

export const { useGetQuotesQuery, useGetPayerCountriesQuery, useGetPaymentsQuery, useGetPaymentQuery, useGetPaymentStatsQuery, useRefundPaymentMutation, useGetRefundQuoteQuery } = paymentApi;
