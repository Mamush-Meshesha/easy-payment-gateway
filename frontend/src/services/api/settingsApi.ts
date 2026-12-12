import { baseApi } from './baseApi';

/** The merchant's profile. Legal details come from registration and KYC. */
export interface MerchantProfile {
  id: string;
  legalName: string;
  /** The name customers see at checkout. */
  displayName: string;
  status: string;
  country: string;
  defaultCurrency: string;
  createdAt: string;
}

export interface PaymentMethodSetting {
  code: string;
  name: string;
  kind: 'WALLET' | 'CARD';
  enabled: boolean;
}


const m = (merchantId: string) => `/merchants/${encodeURIComponent(merchantId)}`;

export const settingsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getMerchantProfile: builder.query<MerchantProfile, string>({
      query: (merchantId) => m(merchantId),
      providesTags: ['Merchant'],
    }),
    updateDisplayName: builder.mutation<MerchantProfile, { merchantId: string; displayName: string }>({
      query: ({ merchantId, displayName }) => ({ url: m(merchantId), method: 'PATCH', body: { displayName } }),
      invalidatesTags: ['Merchant'],
    }),
    getPaymentMethods: builder.query<PaymentMethodSetting[], string>({
      query: (merchantId) => `${m(merchantId)}/payment-methods`,
      providesTags: ['PaymentMethod'],
    }),
    setPaymentMethod: builder.mutation<PaymentMethodSetting[], { merchantId: string; code: string; isEnabled: boolean }>({
      query: ({ merchantId, code, isEnabled }) => ({
        url: `${m(merchantId)}/payment-methods/${encodeURIComponent(code)}`,
        method: 'PATCH',
        body: { isEnabled },
      }),
      invalidatesTags: ['PaymentMethod'],
    }),
  }),
  overrideExisting: false,
});

export const {
  useGetMerchantProfileQuery,
  useUpdateDisplayNameMutation,
  useGetPaymentMethodsQuery,
  useSetPaymentMethodMutation,
} = settingsApi;
