import { HTTPClient, ClientOptions } from './client';
import { Payments } from './resources/payments';
import { Webhooks } from './resources/webhooks';
import { Wallet } from './resources/wallet';
import { FX } from './resources/fx';
import { Quotes } from './resources/quotes';
import { Payouts } from './resources/payouts';
import { Checkout } from './resources/checkout';

export * from './types';
export * from './errors';
export * from './resources/wallet';
export * from './resources/fx';
export * from './resources/quotes';
export * from './resources/payouts';

export class PaymentGateway {
  private readonly client: HTTPClient;
  public readonly payments: Payments;
  public readonly webhooks: Webhooks;
  public readonly wallet: Wallet;
  public readonly balance: Wallet;
  public readonly fx: FX;
  public readonly quotes: Quotes;
  public readonly payouts: Payouts;
  public readonly checkout: Checkout;

  /**
   * Initialize the Payment Gateway SDK.
   * @param apiKey Your secret API key (`sk_live_...` or `sk_test_...`)
   * @param options `baseUrl` is your gateway's API, e.g. `https://pay.example.com/api/v1`
   */
  constructor(apiKey: string, options: Omit<ClientOptions, 'apiKey'>) {
    this.client = new HTTPClient({ apiKey, ...options });
    
    this.payments = new Payments(this.client);
    this.webhooks = new Webhooks();
    this.wallet = new Wallet(this.client);
    this.balance = this.wallet;
    this.fx = new FX(this.client);
    this.quotes = new Quotes(this.client);
    this.payouts = new Payouts(this.client);
    this.checkout = new Checkout(this.client);
  }
}

export default PaymentGateway;
