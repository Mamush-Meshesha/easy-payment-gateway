/**
 * The parts of the HTTP layer that need no session: error shape, URL and body
 * parsing, and a JSON call for public endpoints. Payer pages (checkout) use only
 * this module, so their bundle carries no Redux store.
 */

export const API_BASE = import.meta.env.VITE_API_BASE_URL || '';

/** The gateway's error body: `{ error, message, reference }`. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly reference?: string;
  readonly body: unknown;

  constructor(status: number, code: string, message: string, reference?: string, body?: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.reference = reference;
    this.body = body;
  }
}

export function toUrl(path: string): string {
  return path.startsWith('http') ? path : `${API_BASE}${path}`;
}

/** Reads a response body as JSON when it is JSON, else text; null when empty. */
export async function readBody(res: Response): Promise<unknown> {
  if (res.status === 204) return null;
  const type = res.headers.get('content-type') || '';
  try {
    return type.includes('application/json') ? await res.json() : await res.text();
  } catch {
    return null;
  }
}

export function apiErrorFrom(res: Response, body: unknown): ApiError {
  const b = (body && typeof body === 'object' ? body : {}) as Record<string, unknown>;
  const message =
    (typeof b.message === 'string' && b.message) ||
    (typeof b.error === 'string' && b.error) ||
    (typeof body === 'string' && body.trim()) ||
    `Request failed (${res.status})`;
  const code = (typeof b.error === 'string' && b.error) || `http_${res.status}`;
  return new ApiError(res.status, code, message, typeof b.reference === 'string' ? b.reference : undefined, body);
}

/** JSON request to a public endpoint (no session headers); throws ApiError on a non-2xx answer. */
export async function publicJson<T = unknown>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
  const res = await fetch(toUrl(path), { ...init, headers });
  const body = await readBody(res);
  if (!res.ok) throw apiErrorFrom(res, body);
  return body as T;
}
