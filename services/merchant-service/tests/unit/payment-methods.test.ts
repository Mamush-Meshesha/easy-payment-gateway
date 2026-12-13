import { PAYMENT_METHODS, enabledMethodCodes, toMethodCode } from '../../src/services/payment-methods';
import { MerchantService } from '../../src/services/merchant.service';
import { NotFoundError } from '../../src/services/errors';
import { prisma } from '../../src/dal/prisma';

jest.mock('../../src/dal/prisma', () => ({
  prisma: {
    merchantPaymentMethod: { findMany: jest.fn() },
    $transaction: jest.fn(),
  },
}));

const ALL = PAYMENT_METHODS.map((m) => m.code);

describe('payment method catalog', () => {
  it('maps any spelling to the catalog code', () => {
    expect(toMethodCode('cbebirr')).toBe('CBE_BIRR');
    expect(toMethodCode('m-pesa')).toBe('MPESA');
    expect(toMethodCode('STRIPE')).toBeNull();
  });

  it('enables every method until the merchant switches one off', () => {
    expect(enabledMethodCodes([])).toEqual(ALL);
    expect(enabledMethodCodes([{ methodCode: 'TELEBIRR', isEnabled: false }])).toEqual(ALL.filter((c) => c !== 'TELEBIRR'));
  });

  it('gives an empty list when every method is off', () => {
    expect(enabledMethodCodes(ALL.map((methodCode) => ({ methodCode, isEnabled: false })))).toEqual([]);
  });
});

describe('MerchantService.togglePaymentMethod', () => {
  beforeEach(() => jest.clearAllMocks());

  it('refuses a code outside the catalog without writing', async () => {
    await expect(MerchantService.togglePaymentMethod('m1', 'STRIPE', false)).rejects.toBeInstanceOf(NotFoundError);
    expect(prisma.$transaction).not.toHaveBeenCalled();
  });

  it('lists the catalog with each method on or off', async () => {
    (prisma.merchantPaymentMethod.findMany as jest.Mock).mockResolvedValue([{ methodCode: 'CARD', isEnabled: false }]);
    const methods = await MerchantService.getPaymentMethods('m1');
    expect(methods.map((m) => m.code)).toEqual(ALL);
    expect(methods.find((m) => m.code === 'CARD')?.enabled).toBe(false);
    expect(methods.find((m) => m.code === 'TELEBIRR')?.enabled).toBe(true);
  });
});

describe('MerchantService.publishConfigUpdatedEvent', () => {
  it('writes an envelope consumers can route, with the explicit enabled list', async () => {
    const tx = {
      merchantPreference: { upsert: jest.fn().mockResolvedValue({ version: 7, transactionFeePayer: 'MERCHANT' }) },
      merchantPaymentMethod: { findMany: jest.fn().mockResolvedValue(ALL.map((methodCode) => ({ methodCode, isEnabled: false }))) },
      outboxEvent: { create: jest.fn() },
    };
    await MerchantService.publishConfigUpdatedEvent(tx, 'm1');
    const envelope = tx.outboxEvent.create.mock.calls[0][0].data.payload;
    expect(envelope.eventType).toBe('merchant.config_updated');
    expect(envelope.eventId).toEqual(expect.any(String));
    expect(envelope.payload).toMatchObject({ merchant_id: 'm1', version: 7, enabled_payment_methods: [] });
  });
});
