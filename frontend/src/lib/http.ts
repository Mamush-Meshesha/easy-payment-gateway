import type { Action } from '@reduxjs/toolkit';
import { logout, setCredentials, type User } from '@/store/slices/authSlice';
import { apiErrorFrom, readBody, toUrl } from './apiError';

export { API_BASE, ApiError, apiErrorFrom, readBody, toUrl } from './apiError';

/**
 * The one HTTP layer of the app. RTK Query (services/api/baseApi.ts) and the
 * remaining apiFetch callers both go through `http`, so auth, session refresh,
 * tenant headers and error handling are implemented once.
 */

interface SessionStore {
  getState(): {
    auth: { accessToken: string | null; refreshToken: string | null; user: User | null };
    workspace: { environment: string };
  };
  dispatch(action: Action): unknown;
}

let store: SessionStore | null = null;

/** Called once by store.ts; keeps this module free of an import cycle with the store. */
export function bindSessionStore(s: SessionStore) {
  store = s;
}

function session() {
  if (!store) throw new Error('http: bindSessionStore was not called');
  return store;
}

/** Headers every authenticated request carries: token, active merchant and TEST/LIVE. */
function applySession(headers: Headers) {
  const { auth, workspace } = session().getState();
  if (auth.accessToken) headers.set('Authorization', `Bearer ${auth.accessToken}`);
  if (auth.user?.merchantId && !headers.has('X-Merchant-Id')) headers.set('X-Merchant-Id', auth.user.merchantId);
  if (!headers.has('X-Environment')) headers.set('X-Environment', workspace.environment);
}

let refreshing: Promise<string | null> | null = null;

/** Refreshes the access token once, however many requests hit a 401 together. */
function refreshSession(): Promise<string | null> {
  if (!refreshing) {
    const { refreshToken, user } = session().getState().auth;
    refreshing = (async () => {
      if (!refreshToken || !user) return null;
      const res = await fetch(toUrl('/api/v1/auth/refresh'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refreshToken }),
      });
      if (!res.ok) return null;
      const body = await res.json();
      if (!body?.accessToken) return null;
      session().dispatch(setCredentials({ user, accessToken: body.accessToken, refreshToken: body.refreshToken || refreshToken }));
      return body.accessToken as string;
    })()
      .catch(() => null)
      .finally(() => {
        refreshing = null;
      });
  }
  return refreshing;
}

export interface HttpOptions extends RequestInit {
  /** Send the session headers (default true). Public pages pass false. */
  auth?: boolean;
}

/**
 * fetch with the session applied. On 401 it refreshes the session once and
 * retries; if that fails the user is logged out. Returns the raw Response.
 */
export async function http(path: string, { auth = true, headers, ...init }: HttpOptions = {}): Promise<Response> {
  const h = new Headers(headers);
  if (init.body && !(init.body instanceof FormData) && !h.has('Content-Type')) {
    h.set('Content-Type', 'application/json');
  }
  if (auth) applySession(h);

  const res = await fetch(toUrl(path), { ...init, headers: h });
  if (res.status !== 401 || !auth) return res;

  const token = await refreshSession();
  if (!token) {
    session().dispatch(logout('expired'));
    return res;
  }
  h.set('Authorization', `Bearer ${token}`);
  return fetch(toUrl(path), { ...init, headers: h });
}

/** JSON request; throws ApiError on a non-2xx answer. */
export async function httpJson<T = unknown>(path: string, options?: HttpOptions): Promise<T> {
  const res = await http(path, options);
  const body = await readBody(res);
  if (!res.ok) throw apiErrorFrom(res, body);
  return body as T;
}
