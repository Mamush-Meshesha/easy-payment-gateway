/**
 * Hosted checkout that can be paid from several countries: the merchant's price,
 * where and how it can be paid, and the price in the payer's currency. As in
 * checkout.ts, an answer that is not complete is not shown.
 */
import { ApiError, publicJson } from './apiError';
import { invalidCheckout, PHASES, safeUrl, type CheckoutPhase } from './checkout';
import { currencyExponent } from './format';
import { resolveCheckoutMethods } from './paymentMethods';

export interface PhoneFormat {
  callingCode: string;
  trunk: string;
  mobile: string;
  example: string;
}

export interface SessionMethod {
  code: string;
  name: string;
  type: 'MOBILE_MONEY' | 'BANK';
  prefixes: string[];
}

export interface SessionCountry {
  /** Country and currency: a country can have two. */
  key: string;
  country: string;
  name: string;
  currency: string;
  phone: PhoneFormat;
  methods: SessionMethod[];
}

export interface SessionPayment {
  id: string;
  status: string;
  phase: CheckoutPhase;
  amount: number;
  currency: string;
  methodName: string;
  fxRate?: string;
  continueUrl?: string;
}

export interface Session {
  id: string;
  environment: 'TEST' | 'LIVE';
  merchantName: string;
  amount: number;
  currency: string;
  returnUrl?: string;
  cancelUrl?: string;
  ended: boolean;
  countries: SessionCountry[];
  payment?: SessionPayment;
}

export interface SessionQuote {
  id: string;
  amount: number;
  currency: string;
  rate?: string;
  officialRates: { currency: string; source: string; rate: string }[];
  /** What the law wants to know about the payer, e.g. payer.name. */
  payerDetails: string[];
  expiresIn: number;
}

type Raw = Record<string, unknown>;
const text = (v: unknown) => (typeof v === 'string' ? v.trim() : '');
const list = (v: unknown) => (Array.isArray(v) ? (v as Raw[]) : []);
const strings = (v: unknown) => list(v).map(String);
function money(amount: unknown, currency: unknown): { amount: number; currency: string } {
  const c = text(currency).toUpperCase();
  if (!Number.isSafeInteger(amount) || (amount as number) <= 0 || currencyExponent(c) === undefined) invalidCheckout();
  return { amount: amount as number, currency: c };
}

function parseMethods(raw: unknown): SessionMethod[] {
  return list(raw).flatMap((m) => {
    const code = text(m.code);
    const known = resolveCheckoutMethods([code]).methods[0];
    // Cards are not collected here yet.
    if (!known || known.inputKind === 'card') return [];
    return [{ code, name: text(m.name) || known.label, type: m.type === 'BANK' ? 'BANK' : 'MOBILE_MONEY', prefixes: strings(m.prefixes) }];
  });
}

function parsePayment(p: Raw): SessionPayment {
  const status = text(p.status).toUpperCase();
  const phase = PHASES[status];
  if (!text(p.id) || !phase) invalidCheckout();
  return { id: text(p.id), status, phase, ...money(p.amount, p.currency), methodName: text(p.methodName) || text(p.method), fxRate: text(p.fxRate) || undefined, continueUrl: safeUrl(text(p.checkoutUrl)) };
}

export function parseSession(raw: unknown): Session {
  const d = (raw ?? {}) as Raw;
  const environment = text(d.environment);
  if (!text(d.id) || !text(d.merchantName) || (environment !== 'TEST' && environment !== 'LIVE')) invalidCheckout();
  return {
    id: text(d.id),
    environment,
    merchantName: text(d.merchantName),
    ...money(d.amount, d.currency),
    returnUrl: text(d.returnUrl) || undefined,
    cancelUrl: text(d.cancelUrl) || undefined,
    ended: d.ended === true,
    countries: list(d.countries).flatMap((c) => {
      const methods = parseMethods(c.methods);
      const phone = (c.phone ?? {}) as Raw;
      const currency = text(c.currency);
      if (!methods.length || !text(c.country) || currencyExponent(currency) === undefined || !text(phone.callingCode) || !text(phone.mobile)) return [];
      return [
        {
          key: `${text(c.country)}-${currency}`,
          country: text(c.country),
          name: text(c.name),
          currency,
          phone: { callingCode: text(phone.callingCode), trunk: text(phone.trunk), mobile: text(phone.mobile), example: text(phone.example) },
          methods,
        },
      ];
    }),
    payment: d.payment ? parsePayment(d.payment as Raw) : undefined,
  };
}

const at = (id: string) => `/api/v1/checkout/sessions/${encodeURIComponent(id)}`;
const send = (path: string, body: unknown, headers?: HeadersInit) => publicJson(path, { method: 'POST', body: JSON.stringify(body), headers }) as Promise<Raw>;

export const getSession = async (id: string) => parseSession(await publicJson(at(id)));

export async function quoteSession(id: string, country: SessionCountry, method: string): Promise<SessionQuote> {
  const d = await send(`${at(id)}/quotes`, { country: country.country, currency: country.currency, method });
  const price = money(d.amount, d.currency);
  if (!text(d.quoteId) || price.currency !== country.currency || typeof d.expiresIn !== 'number') invalidCheckout();
  return {
    id: text(d.quoteId),
    ...price,
    rate: text(d.fxRate) || undefined,
    officialRates: list(d.officialRates).map((r) => ({ currency: text(r.currency), source: text(r.source), rate: text(r.rate) })),
    payerDetails: strings(d.payerDetails),
    expiresIn: d.expiresIn,
  };
}

export interface PayerDetails {
  name: string;
  birthDate: string;
}

export const paySession = async (id: string, quoteId: string, phone: string, payer?: PayerDetails) => parsePayment(await send(`${at(id)}/payments`, { quoteId, phone, payer }));

/** Starts a checkout for an amount the payer typed after scanning a merchant's QR code. */
export async function createMerchantSession(merchantId: string, body: { amount: number; currency: string; customerNote?: string }, idempotencyKey: string): Promise<string> {
  const d = await send(`/api/v1/checkout/merchants/${encodeURIComponent(merchantId)}/sessions`, body, { 'Idempotency-Key': idempotencyKey });
  return text(d.id) || invalidCheckout();
}

/** The payer details a refusal asks for; null when it is about something else. */
export function missingDetails(error: unknown): string[] | null {
  if (!(error instanceof ApiError) || error.code !== 'payer_details_required') return null;
  return strings((error.body as Raw | null)?.missing);
}

// ── Phone numbers ────────────────────────────────────────────────────────────

/**
 * The national part of a typed mobile number, or null when it is not one of the
 * country: "+254 712 345 678", "0712345678" and "712345678" are the same.
 */
export function nationalNumber(typed: string, phone: PhoneFormat): string | null {
  const digits = typed.replace(/\D/g, '');
  const mobile = new RegExp(`^(?:${phone.mobile})$`);
  const starts = typed.trim().startsWith('+') ? [phone.callingCode] : ['', phone.trunk, phone.callingCode, `00${phone.callingCode}`];
  for (const start of starts) {
    if (digits.startsWith(start) && mobile.test(digits.slice(start.length))) return digits.slice(start.length);
  }
  return null;
}

/** The method whose operator usually has a number; a hint only, people keep their number. */
export function likelyMethod(national: string, methods: SessionMethod[]): string | undefined {
  let best = { length: 0, code: undefined as string | undefined };
  for (const m of methods) {
    for (const p of m.prefixes) if (p.length > best.length && national.startsWith(p)) best = { length: p.length, code: m.code };
  }
  return best.code;
}
