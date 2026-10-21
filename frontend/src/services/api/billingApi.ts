import { baseApi } from './baseApi';

export interface Plan {
  id: string;
  name: string;
  amount: number;
  currency: string;
  interval: string;
  isActive: boolean;
}

export interface Subscription {
  id: string;
  customerId: string;
  planId: string;
  status: 'ACTIVE' | 'TRIALING' | 'PAST_DUE' | 'CANCELED' | 'INCOMPLETE';
  currentPeriodEnd: string;
  trialEnd?: string;
  createdAt: string;
}

export interface Invoice {
  id: string;
  subscriptionId: string;
  customerId: string;
  subtotal: number;
  vatAmount: number; // 15% VAT
  totalAmount: number;
  currency: string;
  status: 'PAID' | 'OPEN' | 'PAST_DUE' | 'UNCOLLECTIBLE';
  attemptCount: number;
  nextRetryAt?: string;
  dueDate: string;
  createdAt: string;
}

export interface ProrationQuote {
  proration_amount: number;
  refund_credit: number;
  new_charge_amount: number;
  net_charge: number;
  currency: string;
}

export const billingApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getSubscriptions: builder.query<Subscription[], void>({
      query: () => '/billing/subscriptions',
      providesTags: ['Payment'],
    }),
    getPlans: builder.query<Plan[], void>({
      query: () => '/billing/plans',
      providesTags: ['Payment'],
    }),
    createPlan: builder.mutation<Plan, Partial<Plan>>({
      query: (body) => ({
        url: '/billing/plans',
        method: 'POST',
        body,
      }),
      invalidatesTags: ['Payment'],
    }),
    createSubscription: builder.mutation<Subscription, {
      plan_id: string;
      customer_id: string;
      default_payment_method_id: string;
    }>({
      query: (body) => ({
        url: '/billing/subscriptions',
        method: 'POST',
        body,
      }),
      invalidatesTags: ['Payment'],
    }),
    cancelSubscription: builder.mutation<void, string>({
      query: (id) => ({
        url: `/billing/subscriptions/${id}/cancel`,
        method: 'POST',
      }),
      invalidatesTags: ['Payment'],
    }),
    getInvoices: builder.query<Invoice[], void>({
      query: () => '/billing/invoices',
      providesTags: ['Payment'],
    }),
    retryInvoiceDunning: builder.mutation<{
      invoice_id: string;
      attempt_count: number;
      status: string;
      next_retry_at: string;
    }, string>({
      query: (id) => ({
        url: `/billing/invoices/${id}/retry`,
        method: 'POST',
      }),
      invalidatesTags: ['Payment'],
    }),
    calculateProration: builder.mutation<ProrationQuote, {
      current_plan_amount: number;
      new_plan_amount: number;
      days_remaining: number;
      total_days: number;
    }>({
      query: (body) => ({
        url: '/billing/subscriptions/prorate',
        method: 'POST',
        body,
      }),
    }),
  }),
});

export const {
  useGetSubscriptionsQuery,
  useGetPlansQuery,
  useCreatePlanMutation,
  useCreateSubscriptionMutation,
  useCancelSubscriptionMutation,
  useGetInvoicesQuery,
  useRetryInvoiceDunningMutation,
  useCalculateProrationMutation,
} = billingApi;
