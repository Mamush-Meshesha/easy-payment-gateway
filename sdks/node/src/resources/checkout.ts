import * as crypto from 'crypto';
import { HTTPClient } from '../client';
import { Checkout as CheckoutSession, CreateCheckoutOptions } from '../types';

export class Checkout {
  constructor(private readonly client: HTTPClient) {}

  /**
   * Make a hosted checkout and send the payer to its `url`. They pick the country they
   * pay from and a wallet there, see the price in their currency, and pay on their phone.
   * @param idempotencyKey Reuse it when retrying: the same checkout is returned.
   */
  public async create(options: CreateCheckoutOptions, idempotencyKey: string = crypto.randomUUID()): Promise<CheckoutSession> {
    return this.client.request<CheckoutSession>('POST', '/checkout/sessions', options, { 'Idempotency-Key': idempotencyKey });
  }
}
