import { HTTPClient } from '../client';
import { ListPayoutsOptions, PayoutListResponse } from '../types';

export class Payouts {
  constructor(private readonly client: HTTPClient) {}

  /** List payouts to your account, newest first, for the API key's environment. */
  public async list(options?: ListPayoutsOptions): Promise<PayoutListResponse> {
    const params = new URLSearchParams();
    if (options?.limit) params.append('limit', String(options.limit));
    if (options?.offset) params.append('offset', String(options.offset));
    const qs = params.toString() ? `?${params.toString()}` : '';
    return this.client.request<PayoutListResponse>('GET', `/payouts${qs}`);
  }
}
