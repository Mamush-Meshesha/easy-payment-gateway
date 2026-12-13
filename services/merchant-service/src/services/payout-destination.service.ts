import { prisma } from '../dal/prisma';
import { logger } from '../utils/logger';
import { open, seal } from './field-encryption';
import { IBAN_LENGTHS, validIban } from './iban';
import { countryCode } from './kyc-requirements';

export const PAYOUT_METHODS = ['MOBILE_MONEY', 'BANK'] as const;
const MAX_NAME = 140;

export class PayoutDestinationError extends Error {}

export interface PayoutDestinationInput {
  country: string;
  method: string;
  /** MOBILE_MONEY only: the provider that pays out. */
  providerCode?: string;
  /** Phone number, account number or IBAN. */
  accountRef: string;
  /** BANK only: SWIFT/BIC or national bank code. Optional with an IBAN, which contains it. */
  bankCode?: string;
  /** Required for BANK. */
  accountName?: string;
}

const fail = (message: string): never => {
  throw new PayoutDestinationError(message);
};

/** Validates and normalises a destination. Throws PayoutDestinationError. */
export function validatePayoutDestination(currency: string, input: PayoutDestinationInput) {
  const cur = String(currency || '').toUpperCase();
  const country = String(input.country || '').toUpperCase();
  const method = String(input.method || '').toUpperCase();
  const accountRef = String(input.accountRef || '').replace(/[\s-]/g, '');
  const accountName = String(input.accountName || '').trim().slice(0, MAX_NAME) || null;

  if (!/^[A-Z]{3}$/.test(cur)) fail('currency must be an ISO 4217 code');
  if (!/^[A-Z]{2}$/.test(country)) fail('country must be ISO 3166-1 alpha-2');
  const base = { currency: cur, country, method, accountName };

  if (method === 'MOBILE_MONEY') {
    const providerCode = String(input.providerCode || '').trim().toLowerCase();
    if (!/^[a-z0-9_]{2,50}$/.test(providerCode)) fail('providerCode is required');
    if (!/^\+?[0-9]{7,15}$/.test(accountRef)) fail('accountRef must be the payee phone number');
    return { ...base, providerCode, accountRef, bankCode: null };
  }
  if (method === 'BANK') {
    if (countryCode(country) !== country) fail('bank payouts are not offered in this country');
    const account = accountRef.toUpperCase();
    const bankCode = String(input.bankCode || '').replace(/[\s-]/g, '').toUpperCase() || null;
    const iban = IBAN_LENGTHS[country] !== undefined;
    if (iban && !validIban(account, country)) fail(`accountRef must be a valid IBAN of ${IBAN_LENGTHS[country]} characters starting with ${country}`);
    if (!iban && !/^[A-Z0-9]{5,30}$/.test(account)) fail('accountRef must be the bank account number');
    if (!iban && !bankCode) fail('bankCode is required');
    if (bankCode && !/^[A-Z0-9]{2,20}$/.test(bankCode)) fail('bankCode must be the SWIFT code or the national bank code');
    if (!accountName) fail('accountName is required for a bank account');
    return { ...base, providerCode: `bank_${country.toLowerCase()}`, accountRef: account, bankCode };
  }
  return fail(`method must be one of ${PAYOUT_METHODS.join(', ')}`);
}

/** Shown to dashboard users: the number is masked except its last 4 digits. */
export function maskDestination<T extends { method?: string; accountRef: string; accountLast4?: string | null }>(d: T): T {
  // A bank account number is stored encrypted: only its last 4 digits are known here.
  if (d.method === 'BANK') return { ...d, accountRef: `****${d.accountLast4 ?? ''}` };
  const tail = d.accountRef.slice(-4);
  return { ...d, accountRef: `${'*'.repeat(Math.max(0, d.accountRef.length - 4))}${tail}` };
}

const contextOf = (merchantId: string, currency: string) => `payout-destination/${merchantId}/${currency}`;

export class PayoutDestinationService {
  static async list(merchantId: string) {
    const rows = await prisma.payoutDestination.findMany({ where: { merchantId }, orderBy: { currency: 'asc' } });
    return rows.map(maskDestination);
  }

  static async set(merchantId: string, currency: string, input: PayoutDestinationInput, actor: string) {
    const { currency: cur, ...d } = validatePayoutDestination(currency, input);
    const fields =
      d.method === 'BANK'
        ? { ...d, accountRef: seal(contextOf(merchantId, cur), d.accountRef), accountLast4: d.accountRef.slice(-4) }
        : { ...d, accountLast4: null };
    const row = await prisma.payoutDestination.upsert({
      where: { merchantId_currency: { merchantId, currency: cur } },
      update: fields,
      create: { merchantId, currency: cur, ...fields },
    });
    // Changing where money goes is security-sensitive: always leave a trace.
    logger.info('Payout destination set', { merchantId, currency: cur, method: d.method, providerCode: d.providerCode, actor });
    return maskDestination(row);
  }

  /** For settlement-service (gRPC). Unmasked; a bank account number is decrypted. */
  static async get(merchantId: string, currency: string) {
    const cur = String(currency || '').toUpperCase();
    const row = await prisma.payoutDestination.findUnique({ where: { merchantId_currency: { merchantId, currency: cur } } });
    if (row?.method !== 'BANK') return row;
    return { ...row, accountRef: open(contextOf(merchantId, cur), row.accountRef) };
  }
}
