import { HTTPClient } from '../client';
import { FXQuote, FXQuoteOptions } from '../types';

export class FX {
  constructor(private readonly client: HTTPClient) {}

  /**
   * Quote and lock an exchange rate for a cross-border payment. Pass the
   * returned lockId as fxLockId to payments.create() before it expires.
   */
  public async quote(options: FXQuoteOptions): Promise<FXQuote> {
    const params = new URLSearchParams({
      sourceCurrency: options.sourceCurrency,
      targetCurrency: options.targetCurrency,
      amount: String(options.amount),
      payerCountry: options.payerCountry,
    });
    return this.client.request<FXQuote>('GET', `/fx/quote?${params.toString()}`);
  }
}
