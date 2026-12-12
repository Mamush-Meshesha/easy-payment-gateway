import { baseApi } from './baseApi';
import type { RiskAction } from '@/lib/risk';
import type { PaginatedResponse } from './paymentApi';

/** A risk check on one of the merchant's own payments. */
export interface RiskDecision {
  id: string;
  paymentId: string;
  action: RiskAction;
  reason: string;
  amount: number;
  currency: string;
  requires3ds: boolean;
  createdAt: string;
}

export interface RiskDecisionPage extends PaginatedResponse<RiskDecision> {
  byAction: Record<RiskAction, number>;
}

export const riskApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getRiskDecisions: builder.query<RiskDecisionPage, { page: number; limit: number }>({
      query: (params) => ({ url: '/dashboard/risk/decisions', params }),
      providesTags: ['RiskDecision'],
    }),
  }),
});

export const { useGetRiskDecisionsQuery } = riskApi;
