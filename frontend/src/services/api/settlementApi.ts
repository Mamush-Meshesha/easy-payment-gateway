import { baseApi } from './baseApi';
import type { PaginatedResponse } from './paymentApi';

export interface Settlement {
  id: string;
  merchantId: string;
  amount: number;
  currency: string;
  status: 'PENDING' | 'COMPLETED' | 'FAILED';
  destinationAccount: string;
  createdAt: string;
  updatedAt: string;
}

export interface GetSettlementsArgs {
  page?: number;
  limit?: number;
  status?: string;
}

export interface SettlementBalance {
  availableBalance: number;
  pendingSettlement: number;
  currency: string;
}

export interface SettlementCalculation {
  gross_amount: number;
  gateway_fee: number;
  refund_deductions: number;
  dispute_holds: number;
  rolling_reserve_held: number;
  released_reserve: number;
  net_payout: number;
}

export interface StatementGenerationResponse {
  statement_id: string;
  download_url: string;
  period_start: string;
  period_end: string;
  gross_volume: number;
  net_volume: number;
}

export const settlementApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getSettlements: builder.query<PaginatedResponse<Settlement>, GetSettlementsArgs>({
      query: (args) => ({
        url: '/dashboard/settlements',
        params: args,
      }),
      providesTags: ['Settlement'],
    }),
    getSettlementById: builder.query<Settlement, string>({
      query: (id) => `/dashboard/settlements/${id}`,
      providesTags: (_result, _error, id) => [{ type: 'Settlement', id }],
    }),
    getSettlementBalance: builder.query<SettlementBalance, void>({
      query: () => '/dashboard/settlements/balance',
      providesTags: ['Settlement'],
    }),
    triggerSettlement: builder.mutation<Settlement, { amount: number }>({
      query: (body) => ({
        url: '/settlements/trigger',
        method: 'POST',
        body,
      }),
      invalidatesTags: ['Settlement'],
    }),
    calculateSettlement: builder.mutation<SettlementCalculation, {
      gross_amount: number;
      refunds?: number;
      dispute_holds?: number;
      fee_percentage?: number;
      reserve_percentage?: number;
    }>({
      query: (body) => ({
        url: '/settlements/calculate',
        method: 'POST',
        body,
      }),
    }),
    generateStatement: builder.mutation<StatementGenerationResponse, {
      merchant_id?: string;
      start_date: string;
      end_date: string;
      format?: string;
    }>({
      query: (body) => ({
        url: '/settlements/statement',
        method: 'POST',
        body,
      }),
    }),
    getPayouts: builder.query<any[], void>({
      query: () => '/settlements/payouts',
      providesTags: ['Settlement'],
    }),
  }),
});

export const { 
  useGetSettlementsQuery, 
  useGetSettlementByIdQuery,
  useGetSettlementBalanceQuery,
  useTriggerSettlementMutation,
  useCalculateSettlementMutation,
  useGenerateStatementMutation,
  useGetPayoutsQuery,
} = settlementApi;
