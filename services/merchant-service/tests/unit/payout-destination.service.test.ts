const mockUpsert = jest.fn();
const mockFindUnique = jest.fn();
const mockFindMany = jest.fn();

jest.mock('../../src/dal/prisma', () => ({
  prisma: {
    payoutDestination: { upsert: mockUpsert, findUnique: mockFindUnique, findMany: mockFindMany },
  },
}));
jest.mock('../../src/utils/logger', () => ({ logger: { info: jest.fn(), error: jest.fn(), warn: jest.fn() } }));

import { FieldEncryptionError } from '../../src/services/field-encryption';
import {
  PayoutDestinationError,
  PayoutDestinationService,
  maskDestination,
  validatePayoutDestination,
} from '../../src/services/payout-destination.service';

const ok = { country: 'ke', method: 'mobile_money', providerCode: 'MPESA', accountRef: '+254 711-223344' };
const bank = { country: 'KE', method: 'BANK', accountRef: '1102 345-678', bankCode: 'kcblkenx', accountName: ' Acme Ltd ' };

describe('validatePayoutDestination', () => {
  it('normalises a mobile money destination', () => {
    expect(validatePayoutDestination('kes', ok)).toEqual({
      currency: 'KES', country: 'KE', method: 'MOBILE_MONEY', providerCode: 'mpesa',
      accountRef: '+254711223344', accountName: null, bankCode: null,
    });
  });

  it.each([
    ['bad currency', 'KSHS', ok],
    ['bad country', 'KES', { ...ok, country: 'KEN' }],
    ['unknown method', 'KES', { ...ok, method: 'CASH' }],
    ['no provider', 'KES', { ...ok, providerCode: '' }],
    ['not a phone number', 'KES', { ...ok, accountRef: 'ACC-12' }],
  ])('rejects %s', (_name, currency, input) => {
    expect(() => validatePayoutDestination(currency as string, input as any)).toThrow(PayoutDestinationError);
  });

  it('normalises a bank account', () => {
    expect(validatePayoutDestination('KES', bank)).toEqual({
      currency: 'KES', country: 'KE', method: 'BANK', providerCode: 'bank_ke', accountRef: '1102345678', accountName: 'Acme Ltd', bankCode: 'KCBLKENX',
    });
  });

  it('takes an IBAN where the country uses one', () => {
    const egypt = { country: 'EG', method: 'BANK', accountRef: 'EG38 0019 0005 0000 0000 2631 8000 2', accountName: 'Acme' };
    expect(validatePayoutDestination('EGP', egypt)).toMatchObject({ accountRef: 'EG380019000500000000263180002', bankCode: null });
    for (const accountRef of ['EG390019000500000000263180002', 'EG38001900050000000026318000', '263180002', 'TN5910006035183598478831']) {
      expect(() => validatePayoutDestination('EGP', { ...egypt, accountRef })).toThrow(PayoutDestinationError);
    }
  });

  it.each([
    ['account name', { accountName: ' ' }],
    ['bank code', { bankCode: '' }],
    ['a valid account number', { accountRef: '12' }],
    ['an African country', { country: 'FR' }],
  ])('a bank account needs %s', (_name, change) => {
    expect(() => validatePayoutDestination('KES', { ...bank, ...change })).toThrow(PayoutDestinationError);
  });
});

describe('PayoutDestinationService', () => {
  it('upserts one destination per currency and returns it masked', async () => {
    mockUpsert.mockImplementation(async (args: any) => ({ id: 'd1', merchantId: 'm1', ...args.create }));
    const res = await PayoutDestinationService.set('m1', 'kes', ok, 'user-1');
    const args = mockUpsert.mock.calls[0][0];
    expect(args.where).toEqual({ merchantId_currency: { merchantId: 'm1', currency: 'KES' } });
    expect(args.update.currency).toBeUndefined();
    expect(res.accountRef).toBe('*********3344');
  });

  it('refuses an invalid destination without writing', async () => {
    await expect(PayoutDestinationService.set('m1', 'KES', { ...bank, bankCode: '' }, 'u')).rejects.toThrow(PayoutDestinationError);
    expect(mockUpsert).not.toHaveBeenCalled();
  });

  describe('bank accounts', () => {
    const key = process.env.DOCUMENT_ENCRYPTION_KEY;
    beforeEach(() => {
      process.env.DOCUMENT_ENCRYPTION_KEY = Buffer.alloc(32, 7).toString('base64');
      mockUpsert.mockImplementation(async (args: any) => ({ merchantId: 'm1', ...args.create }));
    });
    afterEach(() => {
      if (key === undefined) delete process.env.DOCUMENT_ENCRYPTION_KEY;
      else process.env.DOCUMENT_ENCRYPTION_KEY = key;
    });

    it('are stored encrypted, shown masked and decrypted for settlement only', async () => {
      const shown = await PayoutDestinationService.set('m1', 'KES', bank, 'user-1');
      expect(shown.accountRef).toBe('****5678');
      const row = mockUpsert.mock.calls[0][0].create;
      expect(JSON.stringify(row)).not.toContain('1102345678');

      mockFindUnique.mockResolvedValue(row);
      expect((await PayoutDestinationService.get('m1', 'KES'))?.accountRef).toBe('1102345678');
      // The same ciphertext on another merchant's row is refused.
      await expect(PayoutDestinationService.get('m2', 'KES')).rejects.toThrow();
    });

    it('are refused without an encryption key', async () => {
      delete process.env.DOCUMENT_ENCRYPTION_KEY;
      await expect(PayoutDestinationService.set('m1', 'KES', bank, 'user-1')).rejects.toThrow(FieldEncryptionError);
      expect(mockUpsert).not.toHaveBeenCalled();
    });
  });

  it('settlement lookup is by merchant and currency, unmasked', async () => {
    mockFindUnique.mockResolvedValue({ accountRef: '+254711223344' });
    const d = await PayoutDestinationService.get('m1', 'kes');
    expect(mockFindUnique).toHaveBeenCalledWith({ where: { merchantId_currency: { merchantId: 'm1', currency: 'KES' } } });
    expect(d?.accountRef).toBe('+254711223344');
  });
});

it('maskDestination keeps the last 4 digits', () => {
  expect(maskDestination({ accountRef: '0711223344' }).accountRef).toBe('******3344');
});
