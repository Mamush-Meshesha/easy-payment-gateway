import { MerchantAdminService } from '../../src/services/merchant-admin.service';
import { ValidationError } from '../../src/services/kyc.service';
import { ConflictError, NotFoundError } from '../../src/services/errors';
import { prisma } from '../../src/dal/prisma';

jest.mock('../../src/dal/prisma', () => {
  const p: any = {
    merchant: { findUnique: jest.fn(), updateMany: jest.fn() },
    merchantStatusChange: { create: jest.fn() },
    outboxEvent: { create: jest.fn() },
  };
  p.$transaction = jest.fn((fn: any) => fn(p));
  return { prisma: p };
});

const mock = (fn: unknown) => fn as jest.Mock;
const detail = { id: 'm1', status: 'SUSPENDED', kycProfile: null, apiKeys: [], webhookConfigs: [], statusChanges: [] };

beforeEach(() => jest.clearAllMocks());

describe('MerchantAdminService.changeStatus', () => {
  it('suspends with the reason recorded and the event published in one transaction', async () => {
    mock(prisma.merchant.findUnique).mockResolvedValueOnce({ status: 'ACTIVE' }).mockResolvedValueOnce(detail);
    mock(prisma.merchant.updateMany).mockResolvedValue({ count: 1 });

    await MerchantAdminService.changeStatus('m1', 'SUSPENDED', '  Chargeback ratio too high ', 'admin-1');

    expect(prisma.merchant.updateMany).toHaveBeenCalledWith({ where: { id: 'm1', status: 'ACTIVE' }, data: { status: 'SUSPENDED' } });
    expect(prisma.merchantStatusChange.create).toHaveBeenCalledWith({
      data: { merchantId: 'm1', fromStatus: 'ACTIVE', toStatus: 'SUSPENDED', reason: 'Chargeback ratio too high', actorId: 'admin-1' },
    });
    const event = mock(prisma.outboxEvent.create).mock.calls[0][0].data.payload;
    expect(event).toMatchObject({ eventType: 'merchant.status.changed', payload: { merchantId: 'm1', previousStatus: 'ACTIVE', newStatus: 'SUSPENDED' } });
  });

  it('needs a reason', async () => {
    await expect(MerchantAdminService.changeStatus('m1', 'SUSPENDED', ' no ', 'admin-1')).rejects.toBeInstanceOf(ValidationError);
    expect(prisma.merchant.updateMany).not.toHaveBeenCalled();
  });

  it('refuses transitions that are not allowed', async () => {
    mock(prisma.merchant.findUnique).mockResolvedValue({ status: 'PENDING' });
    await expect(MerchantAdminService.changeStatus('m1', 'SUSPENDED', 'Looks fraudulent', 'admin-1')).rejects.toBeInstanceOf(ConflictError);
    expect(prisma.merchant.updateMany).not.toHaveBeenCalled();
  });

  it('writes nothing when another admin changed the status first', async () => {
    mock(prisma.merchant.findUnique).mockResolvedValue({ status: 'ACTIVE' });
    mock(prisma.merchant.updateMany).mockResolvedValue({ count: 0 });
    await expect(MerchantAdminService.changeStatus('m1', 'SUSPENDED', 'Looks fraudulent', 'admin-1')).rejects.toBeInstanceOf(ConflictError);
    expect(prisma.merchantStatusChange.create).not.toHaveBeenCalled();
    expect(prisma.outboxEvent.create).not.toHaveBeenCalled();
  });

  it('reports a missing merchant', async () => {
    mock(prisma.merchant.findUnique).mockResolvedValue(null);
    await expect(MerchantAdminService.changeStatus('nope', 'ACTIVE', 'Reactivating now', 'admin-1')).rejects.toBeInstanceOf(NotFoundError);
  });
});
