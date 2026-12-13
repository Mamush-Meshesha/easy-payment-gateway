import { createApi } from '@reduxjs/toolkit/query/react';
import type { BaseQueryFn, FetchArgs, FetchBaseQueryError } from '@reduxjs/toolkit/query/react';
import { http, readBody } from '@/lib/http';

const API_PREFIX = '/api/v1';
const REQUEST_TIMEOUT_MS = 10_000;

function withQuery(url: string, params?: Record<string, unknown>) {
  if (!params) return url;
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') q.append(k, String(v));
  }
  const s = q.toString();
  return s ? `${url}${url.includes('?') ? '&' : '?'}${s}` : url;
}

/**
 * RTK Query transport. Auth, tenant headers and the 401 refresh live in
 * lib/http.ts; this only adapts its answer to RTK Query's result shape.
 */
const httpBaseQuery: BaseQueryFn<string | FetchArgs, unknown, FetchBaseQueryError, { timeoutMs?: number }> = async (args, api, options) => {
  const { url, params, body, headers, method = 'GET' } = typeof args === 'string' ? { url: args } as FetchArgs : args;
  const h = new Headers(headers as HeadersInit | undefined);
  if (!h.has('X-Request-ID')) h.set('X-Request-ID', crypto.randomUUID());

  try {
    const res = await http(withQuery(`${API_PREFIX}${url}`, params), {
      method,
      headers: h,
      body: body === undefined || body instanceof FormData || body instanceof Blob ? body : JSON.stringify(body),
      signal: AbortSignal.any([api.signal, AbortSignal.timeout(options?.timeoutMs ?? REQUEST_TIMEOUT_MS)]),
    });
    const data = await readBody(res);
    return res.ok ? { data } : { error: { status: res.status, data } };
  } catch (e) {
    if (e instanceof DOMException && e.name === 'TimeoutError') {
      return { error: { status: 'TIMEOUT_ERROR', error: 'Request timed out' } };
    }
    return { error: { status: 'FETCH_ERROR', error: e instanceof Error ? e.message : String(e) } };
  }
};

// Global API slice. Feature slices inject their endpoints here.
export const baseApi = createApi({
  reducerPath: 'api',
  baseQuery: httpBaseQuery,
  tagTypes: ['Payment', 'Merchant', 'Webhook', 'WebhookDelivery', 'ApiKey', 'Refund', 'Dispute', 'Settlement', 'PayoutDestination', 'PaymentMethod', 'Team', 'Kyc', 'Provider', 'Corridor', 'FxRate', 'FxPosition', 'Liquidity', 'Reconciliation', 'KpiBaseline', 'RiskRule', 'RiskDecision', 'Price', 'PricingSetting', 'Payable', 'Country', 'ScreeningList', 'ComplianceCase', 'CompliancePolicy', 'Approval', 'Scheme'],
  endpoints: () => ({}),
});
