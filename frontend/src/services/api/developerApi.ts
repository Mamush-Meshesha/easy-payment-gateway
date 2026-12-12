import { baseApi } from './baseApi';
import type { PaginatedResponse } from './paymentApi';

export type Environment = 'TEST' | 'LIVE';

export interface ApiKey {
  id: string;
  name: string | null;
  environment: Environment;
  keyType: 'SECRET' | 'PUBLISHABLE';
  /** e.g. "sk_test_"; with keyLast4 it identifies the key without revealing it. */
  keyPrefix: string;
  keyLast4: string;
  createdAt: string;
  lastUsedAt: string | null;
}

/** Returned once, at creation. The raw key is never available again. */
export interface CreatedApiKey {
  id: string;
  name: string | null;
  environment: Environment;
  keyType: ApiKey['keyType'];
  rawKey: string;
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  environment: Environment;
  isActive: boolean;
  createdAt: string;
}

/** Returned once, at creation: the secret signs every event sent to the endpoint. */
export interface CreatedWebhookEndpoint extends WebhookEndpoint {
  secret: string;
}

export interface WebhookDelivery {
  id: string;
  eventType: string;
  /** PENDING, DELIVERING, DELIVERED, RETRY_WAIT or DEAD_LETTERED. */
  status: string;
  attemptCount: number;
  createdAt: string;
  nextRetryAt: string | null;
  lastError: string | null;
  /** The JSON body that is (or was) sent. */
  payload: string;
}

const m = (merchantId: string) => `/merchants/${encodeURIComponent(merchantId)}`;

export const developerApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getApiKeys: builder.query<ApiKey[], string>({
      query: (merchantId) => `${m(merchantId)}/apikeys`,
      providesTags: ['ApiKey'],
    }),
    createApiKey: builder.mutation<CreatedApiKey, { merchantId: string; name: string; environment: Environment }>({
      query: ({ merchantId, ...body }) => ({ url: `${m(merchantId)}/apikeys`, method: 'POST', body }),
      invalidatesTags: ['ApiKey'],
    }),
    revokeApiKey: builder.mutation<void, { merchantId: string; keyId: string }>({
      query: ({ merchantId, keyId }) => ({ url: `${m(merchantId)}/apikeys/${encodeURIComponent(keyId)}`, method: 'DELETE' }),
      invalidatesTags: ['ApiKey'],
    }),

    getWebhookEndpoints: builder.query<WebhookEndpoint[], string>({
      query: (merchantId) => `${m(merchantId)}/webhooks`,
      providesTags: ['Webhook'],
    }),
    createWebhookEndpoint: builder.mutation<CreatedWebhookEndpoint, { merchantId: string; url: string; environment: Environment }>({
      query: ({ merchantId, ...body }) => ({ url: `${m(merchantId)}/webhooks`, method: 'POST', body }),
      invalidatesTags: ['Webhook'],
    }),
    deleteWebhookEndpoint: builder.mutation<void, { merchantId: string; id: string }>({
      query: ({ merchantId, id }) => ({ url: `${m(merchantId)}/webhooks/${encodeURIComponent(id)}`, method: 'DELETE' }),
      invalidatesTags: ['Webhook'],
    }),

    getWebhookDeliveries: builder.query<PaginatedResponse<WebhookDelivery>, { page?: number; limit?: number }>({
      query: (params) => ({ url: '/dashboard/webhooks/deliveries', params }),
      providesTags: ['WebhookDelivery'],
    }),
    replayWebhookDelivery: builder.mutation<{ status: string }, string>({
      query: (id) => ({ url: `/dashboard/webhooks/deliveries/${encodeURIComponent(id)}/replay`, method: 'POST' }),
      invalidatesTags: ['WebhookDelivery'],
    }),
  }),
});

export const {
  useGetApiKeysQuery,
  useCreateApiKeyMutation,
  useRevokeApiKeyMutation,
  useGetWebhookEndpointsQuery,
  useCreateWebhookEndpointMutation,
  useDeleteWebhookEndpointMutation,
  useGetWebhookDeliveriesQuery,
  useReplayWebhookDeliveryMutation,
} = developerApi;

/** Deliveries that gave up or are waiting to retry: these can be sent again now. */
export const REPLAYABLE_STATUSES = new Set(['DEAD_LETTERED', 'RETRY_WAIT']);
