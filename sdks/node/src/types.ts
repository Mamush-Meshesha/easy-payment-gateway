export type PaymentStatus = 
  | 'CREATED'
  | 'INITIATED'
  | 'PROCESSING'
  | 'PENDING'
  | 'UNKNOWN'
  | 'COMPLETION_PENDING'
  | 'REQUIRES_ACTION'
  /** Held for a compliance check; nothing is collected yet. It ends in another status. */
  | 'IN_REVIEW'
  | 'SUCCEEDED'
  | 'FAILED'
  | 'CANCELLED'
  | 'EXPIRED';

export type SettlementStatus = 'PENDING' | 'SETTLED' | 'PAID_OUT' | 'FAILED' | 'RETURN_PENDING' | 'RETURNED' | 'RETURN_FAILED';

export interface PaymentResponse {
  id: string;
  status: PaymentStatus;
  merchantId: string;
  environment: 'LIVE' | 'TEST';
  merchantReference: string;
  amount: number;
  currency: string;
  refundedAmount: number;
  paymentMethod: string;
  customerId?: string;
  payerCountry?: string;
  /** Set when the payer paid on a hosted checkout: the id of checkout.create(). */
  checkoutSessionId?: string;
  /** Cross-border only, as are the next three. */
  settlementCurrency?: string;
  settlementAmount?: number;
  fxRate?: string;
  /** How far the money is on its way to you. */
  settlementStatus?: SettlementStatus;
  createdAt: string;
  updatedAt: string;
}

/** Who pays. The law of some countries asks for it on cross-border payments. */
export interface PayerDetails {
  name?: string;
  /** YYYY-MM-DD */
  birthDate?: string;
  address?: string;
  idNumber?: string;
}

export interface CreatePaymentOptions {
  merchantReference: string;
  amount: number; // in smallest denomination (e.g. cents)
  currency: string;
  customerId?: string;
  ipAddress?: string;
  /** Required for domestic payments, e.g. 'TELEBIRR', 'CBE_BIRR', 'MPESA'. Cross-border payments are routed by corridor. */
  paymentMethod?: string;
  /** Only to name a provider yourself; the payment method already has one. */
  providerId?: string;
  /** The payer's mobile number, for push-to-phone methods such as M-Pesa. */
  payerPhone?: string;
  /** ISO 3166-1 alpha-2 country of the payer. Required for cross-border payments. */
  payerCountry?: string;
  /** Cross-border: send what a PayerDetailsRequiredError asks for. */
  payer?: PayerDetails;
  /** Cross-border: the currency the merchant is settled in (e.g. 'ETB' for a KES payment). */
  settlementCurrency?: string;
  /** Cross-border: a lockId from fx.quote(). Without one the current rate is locked at creation. */
  fxLockId?: string;
  /** A quoteId from quotes.create(). The other fields must match the quote; do not send fxLockId with it. */
  quoteId?: string;
  returnUrl?: string;
  cancelUrl?: string;
}

export interface RefundResponse {
  id: string;
  paymentId: string;
  status: 'REQUESTED' | 'PENDING' | 'REFUNDED' | 'FAILED' | 'UNKNOWN';
  amount: number;
  reason?: string;
  createdAt: string;
  /** Cross-border only: what it costs you, taken from your balance at `fxRate`. */
  merchantAmount?: number;
  merchantCurrency?: string;
  fxRate?: string;
}

export interface RefundPaymentOptions {
  amount: number;
  reason?: string;
  /** Cross-border: refuse the refund when it costs you more than this, in your settlement currency. */
  maxMerchantAmount?: number;
}

export interface WalletBalanceItem {
  currency: string;
  amount: number; // in smallest denomination (e.g. cents)
}

export interface WalletBalanceResponse {
  object: 'balance';
  environment: 'LIVE' | 'TEST';
  merchant_id: string;
  available: WalletBalanceItem[];
  pending: WalletBalanceItem[];
}

export interface WalletTransactionItem {
  id: string;
  journal_id: string;
  entry_type: 'CREDIT' | 'DEBIT';
  account_group: string;
  reference_type: string;
  reference_id: string;
  provider_id?: string;
  provider_transaction_id?: string;
  amount: number;
  currency: string;
  effective_at: string;
}

export interface WalletTransactionsResponse {
  object: 'list';
  data: WalletTransactionItem[];
  has_more: boolean;
  next_cursor?: string;
}

export interface GetTransactionsOptions {
  currency?: string;
  limit?: number;
  starting_after?: string;
}


/** What POST /payments returns. A FAILED payment is thrown as PaymentFailedError instead. */
export interface CreatePaymentResponse {
  id: string;
  status: PaymentStatus;
  reason?: string;
  /** Set on some refusals, e.g. limit_exceeded. */
  code?: string;
  checkout_url?: string;
  /** Cross-border only: the merchant is credited settlementAmount (minor units) of settlementCurrency. */
  settlementCurrency?: string;
  settlementAmount?: number;
  fxRate?: string;
}

export interface CreateQuoteOptions {
  /** Minor units of currency. */
  amount: number;
  currency: string;
  /** Required for domestic payments. */
  paymentMethod?: string;
  /** ISO 3166-1 alpha-2 country of the payer. Required for cross-border payments. */
  payerCountry?: string;
  /** Cross-border: the currency you are settled in. */
  settlementCurrency?: string;
}

/** A central bank's rate, shown where the law of a country on the corridor wants it. It does not change the price. */
export interface OfficialRate {
  /** Whose official rate it is. */
  currency: string;
  source: string;
  /** 1 payer currency = rate merchant currency. */
  rate: string;
}

/** Amounts are minor units of the currency they belong to. */
export interface Quote {
  quoteId: string;
  payerAmount: number;
  payerCurrency: string;
  /** What you are credited, after the fee. */
  merchantAmount: number;
  merchantCurrency: string;
  /** In payerCurrency, with tax. */
  fee: number;
  /** The part of fee that is tax. */
  tax?: number;
  /** Cross-border only. */
  fxRate?: string;
  /** Set when there is no direct rate: the currency it was priced through, e.g. USD. */
  fxPivot?: string;
  /** Cross-border only: in merchantCurrency, already part of fxRate. */
  fxMargin?: number;
  corridorId?: string;
  /** Show these to the payer next to fxRate. */
  officialRates?: OfficialRate[];
  expiresAt: string;
}

export interface CreateCheckoutOptions {
  /** What you are paid, in minor units of currency. The payer pays in their own currency. */
  amount: number;
  currency: string;
  merchantReference: string;
  customerId?: string;
  /** Where the payer goes after paying. Learn the outcome from the webhook, not from this visit. */
  returnUrl?: string;
  cancelUrl?: string;
}

export interface Checkout {
  id: string;
  /** Send the payer here. */
  url: string;
  expiresAt: string;
}

export interface FXQuoteOptions {
  sourceCurrency: string;
  targetCurrency: string;
  /** Minor units of sourceCurrency. */
  amount: number;
  /** ISO 3166-1 alpha-2, e.g. KE. It finds the corridor, whose spread applies. */
  payerCountry: string;
}

export interface FXQuote {
  /** Pass as fxLockId to payments.create() before expiresAt to use this rate. */
  lockId: string;
  sourceCurrency: string;
  targetCurrency: string;
  amount: number;
  rate: string;
  convertedAmount: number;
  spreadCost: number;
  expiresAt: string;
  /** Set when there is no direct rate: the currency it was priced through, e.g. USD. */
  pivot?: string;
  /** Show these to the payer next to rate. */
  officialRates?: OfficialRate[];
}

export type PayoutStatus =
  | 'CREATED'
  | 'RESERVING'
  | 'RESERVE_UNKNOWN'
  | 'FUNDS_RESERVED'
  | 'SUBMITTING'
  | 'PROCESSING'
  | 'UNKNOWN'
  | 'COMPLETED'
  | 'FAILED'
  | 'RELEASING'
  | 'RELEASED';

export interface Payout {
  id: string;
  status: PayoutStatus;
  amount: number;
  currency: string;
  destination: {
    method: 'MOBILE_MONEY' | 'BANK';
    country: string;
    provider: string;
    /** Masked, e.g. '********3344'. */
    account: string;
  };
  /** The cross-border payment this payout pays out; absent on a withdrawal of your balance. */
  paymentId?: string;
  providerReference?: string;
  createdAt: string;
  updatedAt: string;
}

export interface ListPayoutsOptions {
  limit?: number; // 1-100, default 20
  offset?: number;
}

export interface PayoutListResponse {
  object: 'list';
  data: Payout[];
  total: number;
  limit: number;
  offset: number;
}

/**
 * `payment.status.changed` is the only event that changes `status`: fulfil the order on it.
 * The others follow a cross-border payment's way to you. They may arrive out of order; `occurredAt` says when each happened.
 *
 * - `payment.collected`: the payer's money is in.
 * - `payment.fx_booked`: it was converted at the agreed rate.
 * - `payment.settled`: it is in your country.
 * - `payment.paid_out`: `merchantAmount` was paid to your payout destination.
 * - `payment.payout_failed`: a payout failed; check your payout destination.
 * - `payment.returned`: the payer got it back in full; do not deliver the order.
 */
export type PaymentEventType =
  | 'payment.status.changed'
  | 'payment.collected'
  | 'payment.fx_booked'
  | 'payment.settled'
  | 'payment.paid_out'
  | 'payment.payout_failed'
  | 'payment.returned';

/** The body of a `quote.expired` webhook: the quote ended without a payment. */
export interface QuoteExpiredEvent {
  eventId: string;
  eventType: 'quote.expired';
  eventVersion: number;
  quoteId: string;
  amount: number;
  currency: string;
  merchantAmount: number;
  settlementCurrency: string;
  /** Cross-border quotes only. */
  fxRate?: string;
  occurredAt: string;
}

/** Every webhook body; `eventType` tells which. */
export type WebhookEvent = PaymentStatusChangedEvent | QuoteExpiredEvent;

/** The body of a payment webhook. Act on `eventType` first: `status` stays SUCCEEDED on the events about the way out. */
export interface PaymentStatusChangedEvent {
  eventId: string;
  eventType: PaymentEventType;
  eventVersion: number;
  paymentId: string;
  merchantReference: string;
  status: PaymentStatus;
  amount: number;
  currency: string;
  occurredAt: string;
  /** Cross-border payments only. */
  settlementCurrency?: string;
  settlementAmount?: number;
  fxRate?: string;
  /** Not on status changes: how far the money is on its way to you. */
  settlementStatus?: SettlementStatus;
  /** Not on status changes: what you get, after the fee, in settlementCurrency. */
  merchantAmount?: number;
}
