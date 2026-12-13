import { baseApi } from './baseApi';
import type { PaginatedResponse } from './paymentApi';

/** A payout of settled funds to the merchant's payout destination. */
export interface InvoiceParty {
  name: string;
  country: string | null;
  taxId: string | null;
  address: string | null;
}

/** The fees of one month, already taken out of the payments. Amounts in minor units. */
export interface Invoice {
  id: string;
  number: string;
  /** YYYY-MM */
  period: string;
  issuedAt: string;
  seller: InvoiceParty;
  buyer: InvoiceParty;
  lines: { currency: string; taxCountry: string | null; payments: number; returned: number; volume: number; fee: number; tax: number }[];
}

export interface Payout {
  id: string;
  amount: number;
  currency: string;
  status: string;
  /** Masked: only the last 4 characters are visible. */
  destination: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface LedgerBalance {
  accountId: string;
  /** MERCHANT_PAYABLE = available to pay out; SETTLEMENT_RESERVE = reserved for a payout in progress. */
  accountGroup: string;
  currency: string;
  balanceMinorUnits: number;
}

export interface SettlementBalance {
  balances: LedgerBalance[];
}

/** Where payouts in one currency are sent. The account number comes back masked. */
export interface PayoutDestination {
  currency: string;
  country: string;
  method: string;
  providerCode: string;
  accountRef: string;
  accountName: string | null;
  bankCode: string | null;
  updatedAt: string;
}

export interface PayoutDestinationInput {
  currency: string;
  country: string;
  method: 'MOBILE_MONEY' | 'BANK';
  /** Mobile money only. */
  providerCode?: string;
  accountRef: string;
  /** Bank only. */
  bankCode?: string;
  accountName?: string;
}

export interface Provider {
  id: string;
  code: string;
  name: string;
  country: string | null;
  status: string;
  capabilities: { operation: string; currency: string }[];
}

export const settlementApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getPayouts: builder.query<PaginatedResponse<Payout>, { page?: number; limit?: number }>({
      query: (params) => ({ url: '/dashboard/settlements', params }),
      providesTags: ['Settlement'],
    }),
    getInvoices: builder.query<Invoice[], void>({
      query: () => '/dashboard/invoices',
      transformResponse: (r: { data: Invoice[] }) => r.data,
      providesTags: ['Settlement'],
    }),
    getSettlementBalance: builder.query<SettlementBalance, void>({
      query: () => '/dashboard/settlements/balance',
      providesTags: ['Settlement'],
    }),
    getPayoutDestinations: builder.query<PayoutDestination[], string>({
      query: (merchantId) => `/merchants/${encodeURIComponent(merchantId)}/payout-destinations`,
      providesTags: ['PayoutDestination'],
    }),
    setPayoutDestination: builder.mutation<PayoutDestination, { merchantId: string } & PayoutDestinationInput>({
      query: ({ merchantId, currency, ...body }) => ({
        url: `/merchants/${encodeURIComponent(merchantId)}/payout-destinations/${encodeURIComponent(currency)}`,
        method: 'PUT',
        body,
      }),
      invalidatesTags: ['PayoutDestination'],
    }),
    getProviders: builder.query<Provider[], void>({
      query: () => '/providers',
    }),
  }),
});

export const {
  useGetInvoicesQuery,
  useGetPayoutsQuery,
  useGetSettlementBalanceQuery,
  useGetPayoutDestinationsQuery,
  useSetPayoutDestinationMutation,
  useGetProvidersQuery,
} = settlementApi;

/** Available and reserved funds per currency, largest available first. */
export function balancesByCurrency(balances: LedgerBalance[] = []) {
  const byCurrency = new Map<string, { available: number; reserved: number }>();
  for (const b of balances) {
    const row = byCurrency.get(b.currency) ?? { available: 0, reserved: 0 };
    if (b.accountGroup === 'MERCHANT_PAYABLE') row.available += b.balanceMinorUnits;
    if (b.accountGroup === 'SETTLEMENT_RESERVE') row.reserved += b.balanceMinorUnits;
    byCurrency.set(b.currency, row);
  }
  return [...byCurrency.entries()].sort((a, b) => b[1].available - a[1].available);
}
