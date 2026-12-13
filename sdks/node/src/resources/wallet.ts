import { HTTPClient } from '../client';
import { WalletBalanceResponse, WalletTransactionsResponse, GetTransactionsOptions } from '../types';

export class Wallet {
  private client: HTTPClient;

  constructor(client: HTTPClient) {
    this.client = client;
  }

  /**
   * Retrieve the current wallet balances (available and pending) across currencies.
   * @param currency Optional currency code (e.g. 'ETB', 'USD') to filter.
   */
  public async getBalance(currency?: string): Promise<WalletBalanceResponse> {
    const query = currency ? `?currency=${encodeURIComponent(currency)}` : '';
    return this.client.request<WalletBalanceResponse>('GET', `/wallet/balance${query}`);
  }

  /**
   * List paginated wallet transactions / ledger entries.
   */
  public async getTransactions(options?: GetTransactionsOptions): Promise<WalletTransactionsResponse> {
    const params = new URLSearchParams();
    if (options?.currency) params.append('currency', options.currency);
    if (options?.limit) params.append('limit', options.limit.toString());
    if (options?.starting_after) params.append('starting_after', options.starting_after);

    const qs = params.toString() ? `?${params.toString()}` : '';
    return this.client.request<WalletTransactionsResponse>('GET', `/wallet/transactions${qs}`);
  }
}
