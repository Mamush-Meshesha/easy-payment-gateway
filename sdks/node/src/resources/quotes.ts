import { HTTPClient } from '../client';
import { CreateQuoteOptions, Quote } from '../types';

export class Quotes {
  constructor(private readonly client: HTTPClient) {}

  /**
   * Price a payment: the fee, the exchange rate and what you are credited, fixed
   * until expiresAt. Pass quoteId and the same details to payments.create().
   */
  public async create(options: CreateQuoteOptions): Promise<Quote> {
    return this.client.request<Quote>('POST', '/quotes', options);
  }
}
