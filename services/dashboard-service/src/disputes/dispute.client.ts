/**
 * dispute-service's HTTP API is internal (the gateway does not route it). It
 * trusts the X-Merchant-Id and X-Environment headers, so only this service,
 * after resolving the tenant from the JWT, may set them.
 */
const BASE_URL = (process.env.DISPUTE_SERVICE_URL || 'http://dispute-service:3017').replace(/\/$/, '');
const TIMEOUT_MS = Number(process.env.DISPUTE_SERVICE_TIMEOUT_MS) || 5000;

export class DisputeServiceError extends Error {
  constructor(readonly status: number, message: string) {
    super(message);
  }
}

export async function callDisputes<T = any>(
  method: 'GET' | 'POST',
  path: string,
  scope: { merchantId: string; environment: string },
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${BASE_URL}/api/v1/disputes${path}`, {
      method,
      headers: { 'X-Merchant-Id': scope.merchantId, 'X-Environment': scope.environment },
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
  } catch {
    throw new DisputeServiceError(503, 'Dispute service is unavailable');
  }
  const body: any = await res.json().catch(() => ({}));
  if (!res.ok) throw new DisputeServiceError(res.status, body?.error || `Dispute service returned ${res.status}`);
  return body as T;
}
