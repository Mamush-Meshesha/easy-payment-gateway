// The payment methods a merchant can offer. Codes are what the API and the
// hosted checkout send; payment-service matches them ignoring case and
// punctuation ("cbebirr" is CBE_BIRR).
export const PAYMENT_METHODS = [
  { code: 'TELEBIRR', name: 'Telebirr', kind: 'WALLET' },
  { code: 'CBE_BIRR', name: 'CBE Birr', kind: 'WALLET' },
  { code: 'MPESA', name: 'M-Pesa', kind: 'WALLET' },
  { code: 'AWASH', name: 'Awash Birr', kind: 'WALLET' },
  { code: 'BOA', name: 'Bank of Abyssinia', kind: 'WALLET' },
  { code: 'CARD', name: 'Card', kind: 'CARD' },
] as const;

export type PaymentMethodCode = (typeof PAYMENT_METHODS)[number]['code'];

const canonical = (code: string) => code.toUpperCase().replace(/[^A-Z0-9]/g, '');

/** The catalog code for any spelling of a method, or null if it is not one we offer. */
export function toMethodCode(raw: string): PaymentMethodCode | null {
  const want = canonical(raw);
  return PAYMENT_METHODS.find((m) => canonical(m.code) === want)?.code ?? null;
}

/**
 * Every method is on until the merchant switches it off, so the result is the
 * catalog minus the disabled rows. The list is explicit: empty means none.
 */
export function enabledMethodCodes(rows: { methodCode: string; isEnabled: boolean }[]): PaymentMethodCode[] {
  const off = new Set(rows.filter((r) => !r.isEnabled).map((r) => toMethodCode(r.methodCode)));
  return PAYMENT_METHODS.map((m) => m.code).filter((code) => !off.has(code));
}
