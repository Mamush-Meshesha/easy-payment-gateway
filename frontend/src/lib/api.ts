import { apiErrorFrom, http, httpJson, readBody, type HttpOptions } from './http';

/**
 * Legacy helpers kept for pages not yet on RTK Query; they share lib/http.ts.
 * Errors are ApiError (an Error subclass), so `err.message` still works.
 */
interface FetchOptions extends Omit<HttpOptions, 'auth'> {
  requireAuth?: boolean;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function apiFetch(url: string, { requireAuth = true, ...rest }: FetchOptions = {}): Promise<any> {
  return httpJson(url, { ...rest, auth: requireAuth });
}

/** Like apiFetch, but returns the body as a Blob (file downloads). */
export async function apiFetchBlob(url: string, { requireAuth = true, ...rest }: FetchOptions = {}): Promise<Blob> {
  const res = await http(url, { ...rest, auth: requireAuth });
  if (!res.ok) throw apiErrorFrom(res, await readBody(res));
  return res.blob();
}
