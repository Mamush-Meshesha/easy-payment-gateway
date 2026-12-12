/**
 * Hosted checkout: the public payment session, the merchant behind a static QR,
 * and the payer's phone number. Responses are checked strictly: a session we
 * cannot read completely is not shown (fail closed), so a payer never sees a
 * guessed amount, currency or merchant.
 */
import { publicJson } from './apiError';
import { currencyExponent } from './format';
import { resolveCheckoutMethods, type PaymentMethodDescriptor } from './paymentMethods';

/** How often a session waiting on the payer's phone is re-read. */
export const CHECKOUT_POLL_MS = 3000;
/** Digits in a national mobile number (after the country code). */
export const NATIONAL_PHONE_DIGITS = 9;

export type CheckoutPhase = 'pay' | 'waiting' | 'succeeded' | 'failed' | 'cancelled' | 'expired';

const PHASES: Record<string, CheckoutPhase> = {
  CREATED: 'pay',
  INITIATED: 'pay',
  PROCESSING: 'waiting',
  PENDING: 'waiting',
  REQUIRES_ACTION: 'waiting',
  UNKNOWN: 'waiting',
  COMPLETION_PENDING: 'waiting',
  SUCCEEDED: 'succeeded',
  FAILED: 'failed',
  CANCELLED: 'cancelled',
  EXPIRED: 'expired',
};

export interface Conversion {
  currency: string;
  amount: number;
  rate: string;
}

export interface CheckoutSession {
  id: string;
  amount: number;
  currency: string;
  status: string;
  phase: CheckoutPhase;
  environment: 'TEST' | 'LIVE';
  merchantName: string;
  methods: PaymentMethodDescriptor[];
  initialMethod: string;
  returnUrl?: string;
  cancelUrl?: string;
  /** Cross-border only: what the merchant receives at the locked rate. */
  conversion?: Conversion;
}

type Raw = Record<string, unknown>;

const text = (v: unknown) => (typeof v === 'string' ? v.trim() : '');
const minor = (v: unknown) => (typeof v === 'number' && Number.isSafeInteger(v) && v > 0 ? v : null);
const known = (currency: string) => currencyExponent(currency) !== undefined;

function invalid(): never {
  throw new Error('This payment link returned incomplete details. Please ask the merchant for a new link.');
}

export function parseCheckout(raw: unknown): CheckoutSession {
  const d = (raw && typeof raw === 'object' ? raw : {}) as Raw;
  const id = text(d.id);
  const amount = minor(d.amount);
  const currency = text(d.currency).toUpperCase();
  const status = text(d.status).toUpperCase();
  const environment = text(d.environment).toUpperCase();
  const merchantName = text(d.merchantName);
  const phase = PHASES[status];
  if (!id || amount === null || !known(currency) || !phase || !merchantName) invalid();
  if (environment !== 'TEST' && environment !== 'LIVE') invalid();

  let conversion: Conversion | undefined;
  if (d.settlementCurrency !== undefined) {
    const c = text(d.settlementCurrency).toUpperCase();
    const a = minor(d.settlementAmount);
    const rate = text(d.fxRate);
    if (!known(c) || a === null || !rate) invalid();
    conversion = { currency: c, amount: a, rate };
  }

  const allowed = Array.isArray(d.allowedPaymentMethods) ? d.allowedPaymentMethods.filter((m) => typeof m === 'string') : [];
  const { methods, initialMethodCode } = resolveCheckoutMethods(allowed, text(d.paymentMethod) || undefined);
  // Only wallet methods are collected here; cards have no provider yet.
  const wallets = methods.filter((m) => m.inputKind === 'phone');

  return {
    id,
    amount,
    currency,
    status,
    phase,
    environment,
    merchantName,
    methods: wallets,
    initialMethod: wallets.some((m) => m.code === initialMethodCode) ? initialMethodCode : (wallets[0]?.code ?? ''),
    returnUrl: text(d.returnUrl) || undefined,
    cancelUrl: text(d.cancelUrl) || undefined,
    conversion,
  };
}

export async function getCheckout(paymentId: string): Promise<CheckoutSession> {
  return parseCheckout(await publicJson(`/api/v1/checkout/payments/${encodeURIComponent(paymentId)}`));
}

export interface StartResult {
  status: string;
  redirectUrl?: string;
  message?: string;
}

/** Sends the payment to the provider; the payer then approves it on their phone. */
export async function startCheckout(paymentId: string, method: PaymentMethodDescriptor, msisdn: string): Promise<StartResult> {
  const d = (await publicJson(`/api/v1/checkout/payments/${encodeURIComponent(paymentId)}/process`, {
    method: 'POST',
    body: JSON.stringify({ paymentMethod: method.apiValue, phoneNumber: msisdn }),
  })) as Raw;
  return { status: text(d.status).toUpperCase(), redirectUrl: safeUrl(text(d.checkout_url)), message: text(d.message) || undefined };
}

/** An http(s) URL, or undefined: never a javascript: or data: link. */
export function safeUrl(raw: string | undefined): string | undefined {
  if (!raw) return undefined;
  try {
    const url = new URL(raw, window.location.origin);
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.toString() : undefined;
  } catch {
    return undefined;
  }
}

/** The merchant's return or cancel URL with the payment id and outcome added. */
export function merchantRedirect(raw: string | undefined, paymentId: string, status: string): string | undefined {
  const safe = safeUrl(raw);
  if (!safe) return undefined;
  const url = new URL(safe);
  url.searchParams.set('payment_id', paymentId);
  url.searchParams.set('status', status);
  return url.toString();
}

// ── Phone numbers ────────────────────────────────────────────────────────────

/** The national digits of a typed number: "+251 0911…" → "911…". */
export function nationalDigits(raw: string, prefix: string): string {
  const cc = prefix.replace(/\D/g, '');
  return raw.replace(/\D/g, '').replace(new RegExp(`^${cc}`), '').replace(/^0/, '').slice(0, NATIONAL_PHONE_DIGITS);
}

/** "911234567" → "911 234 567". */
export function groupDigits(digits: string): string {
  return digits.replace(/^(\d{3})(\d{1,3})?(\d{1,3})?$/, (_, a, b, c) => [a, b, c].filter(Boolean).join(' '));
}

// ── Static merchant QR (/pay/:merchantId) ────────────────────────────────────

export interface PublicMerchant {
  merchantId: string;
  merchantName: string;
  currency: string;
}

export async function getPublicMerchant(merchantId: string): Promise<PublicMerchant> {
  const d = (await publicJson(`/api/v1/checkout/merchants/${encodeURIComponent(merchantId)}`)) as Raw;
  const merchantName = text(d.merchantName);
  const currency = text(d.defaultCurrency).toUpperCase();
  if (!merchantName || !known(currency)) {
    throw new Error('This merchant QR returned incomplete details. Please ask the merchant for help.');
  }
  return { merchantId: text(d.merchantId) || merchantId, merchantName, currency };
}

/**
 * Creates the payment for an amount the payer typed. The idempotency key is
 * kept by the caller per amount, so a double tap cannot create two payments.
 */
export async function createMerchantPayment(
  merchantId: string,
  body: { amount: number; currency: string; customerNote?: string },
  idempotencyKey: string,
): Promise<string> {
  const d = (await publicJson(`/api/v1/checkout/merchants/${encodeURIComponent(merchantId)}/payments`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(body),
  })) as Raw;
  const id = text(d.id);
  if (!id) throw new Error('The payment could not be started. Please try again.');
  return id;
}
