import { baseApi } from './baseApi';
import type { PaginatedResponse } from './paymentApi';

export interface Refund {
  id: string;
  paymentId: string;
  amount: number;
  currency: string;
  /** REQUESTED, PENDING, REFUNDED, FAILED, or UNKNOWN while the provider has not confirmed. */
  status: string;
  /** What the merchant gave as the reason. */
  reason: string | null;
  /** Cross-border: what it took from the merchant's balance. */
  merchantAmount: number | null;
  merchantCurrency: string | null;
  createdAt: string;
  updatedAt: string;
}

export const refundApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getRefunds: builder.query<PaginatedResponse<Refund>, { page?: number; limit?: number; paymentId?: string }>({
      query: (params) => ({ url: '/dashboard/refunds', params }),
      providesTags: ['Refund'],
    }),
  }),
});

export const { useGetRefundsQuery } = refundApi;
