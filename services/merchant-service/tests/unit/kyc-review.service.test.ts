import { KycReviewService } from '../../src/services/kyc-review.service';
import { ValidationError } from '../../src/services/kyc.service';
import { ConflictError, NotFoundError } from '../../src/services/errors';
import { prisma } from '../../src/dal/prisma';
import { merchantIsClear } from '../../src/grpc/compliance.client';

jest.mock('../../src/dal/prisma', () => {
  const p: any = {
    kycProfile: { findUnique: jest.fn(), findMany: jest.fn(), count: jest.fn(), updateMany: jest.fn(), findUniqueOrThrow: jest.fn() },
    merchant: { update: jest.fn() },
    kycDocument: { updateMany: jest.fn() },
  };
  p.$transaction = jest.fn((fn: any) => fn(p));
  return { prisma: p };
});

jest.mock('../../src/grpc/compliance.client', () => ({ merchantIsClear: jest.fn() }));

const mock = (fn: unknown) => fn as jest.Mock;
const full = { id: 'k1', merchantId: 'm1', status: 'VERIFIED', country: null, businessType: null, documents: [], merchant: { id: 'm1' }, reviewedAt: null, reviewedBy: 'admin-1' };

beforeEach(() => {
  jest.clearAllMocks();
  mock(merchantIsClear).mockResolvedValue(true);
  mock(prisma.kycProfile.findUniqueOrThrow).mockResolvedValue({ merchantId: 'm1', country: 'KE' });
});

describe('KycReviewService', () => {
  it('approves a submission under review and records the reviewer', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'UNDER_REVIEW' }).mockResolvedValueOnce(full);
    mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 1 });

    await KycReviewService.approve('k1', 'admin-1');

    const call = mock(prisma.kycProfile.updateMany).mock.calls[0][0];
    expect(call.where).toEqual({ id: 'k1', status: 'UNDER_REVIEW' });
    expect(call.data).toMatchObject({ status: 'VERIFIED', tier: 1, reviewedBy: 'admin-1', rejectionReason: null });
    expect(prisma.kycDocument.updateMany).toHaveBeenCalledWith({ where: { kycProfileId: 'k1' }, data: { verificationStatus: 'VERIFIED', rejectionReason: null } });
  });

  it('verifies nobody with a case against them, or without an answer', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ status: 'UNDER_REVIEW', merchantId: 'm1' });
    mock(merchantIsClear).mockResolvedValueOnce(false).mockRejectedValueOnce(new Error('down'));
    await expect(KycReviewService.approve('k1', 'admin-1')).rejects.toThrow('compliance case');
    await expect(KycReviewService.approve('k1', 'admin-1')).rejects.toThrow('not available');
    expect(merchantIsClear).toHaveBeenCalledWith('m1');
    expect(prisma.kycProfile.updateMany).not.toHaveBeenCalled();
  });

  it('makes the verified country the merchant\'s country', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'UNDER_REVIEW' }).mockResolvedValueOnce(full);
    mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 1 });
    await KycReviewService.approve('k1', 'admin-1', 2);
    expect(mock(prisma.kycProfile.updateMany).mock.calls[0][0].data.tier).toBe(2);
    expect(prisma.merchant.update).toHaveBeenCalledWith({ where: { id: 'm1' }, data: { country: 'KE' } });
  });

  it('sets the tier of a verified business only, from 1 to 3', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue(full);
    mock(prisma.kycProfile.updateMany).mockResolvedValueOnce({ count: 1 }).mockResolvedValueOnce({ count: 0 });
    await KycReviewService.setTier('k1', 'admin-1', 3);
    expect(mock(prisma.kycProfile.updateMany).mock.calls[0][0]).toMatchObject({ where: { id: 'k1', status: 'VERIFIED' }, data: { tier: 3, reviewedBy: 'admin-1' } });
    await expect(KycReviewService.setTier('k1', 'admin-1', 2)).rejects.toBeInstanceOf(ConflictError);
    for (const tier of [0, 4, 1.5, '2', undefined]) {
      await expect(KycReviewService.setTier('k1', 'admin-1', tier)).rejects.toBeInstanceOf(ValidationError);
    }
  });

  it('refuses to decide on anything not under review, and on unknown profiles', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'PENDING' }).mockResolvedValueOnce(null);
    await expect(KycReviewService.approve('k1', 'admin-1')).rejects.toBeInstanceOf(ConflictError);
    await expect(KycReviewService.approve('k2', 'admin-1')).rejects.toBeInstanceOf(NotFoundError);
    expect(prisma.kycProfile.updateMany).not.toHaveBeenCalled();
  });

  it('fails when another reviewer decided first', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'UNDER_REVIEW' });
    mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 0 });
    await expect(KycReviewService.reject('k1', 'Blurry ID photo', 'admin-1')).rejects.toBeInstanceOf(ConflictError);
  });

  it('rejects with a reason and marks only this profile\'s documents', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'UNDER_REVIEW' }).mockResolvedValueOnce(full);
    mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 1 });
    mock(prisma.kycDocument.updateMany).mockResolvedValue({ count: 1 });

    await KycReviewService.reject('k1', '  Blurry ID photo ', 'admin-1', ['d1']);

    expect(mock(prisma.kycProfile.updateMany).mock.calls[0][0].data).toMatchObject({ status: 'REJECTED', rejectionReason: 'Blurry ID photo', reviewedBy: 'admin-1' });
    expect(prisma.kycDocument.updateMany).toHaveBeenCalledWith({
      where: { id: { in: ['d1'] }, kycProfileId: 'k1' },
      data: { verificationStatus: 'REJECTED', rejectionReason: 'Blurry ID photo' },
    });
  });

  it('refuses document ids from another profile, undoing the rejection', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValueOnce({ status: 'UNDER_REVIEW' });
    mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 1 });
    mock(prisma.kycDocument.updateMany).mockResolvedValue({ count: 0 });
    await expect(KycReviewService.reject('k1', 'Blurry ID photo', 'admin-1', ['other'])).rejects.toBeInstanceOf(ValidationError);
  });

  it('needs a reason the merchant can act on', async () => {
    await expect(KycReviewService.reject('k1', ' bad ', 'admin-1')).rejects.toBeInstanceOf(ValidationError);
    expect(prisma.kycProfile.findUnique).not.toHaveBeenCalled();
  });

  it('lists the review queue oldest first and refuses unknown statuses', async () => {
    mock(prisma.kycProfile.findMany).mockResolvedValue([{ id: 'k1', _count: { documents: 3 } }]);
    mock(prisma.kycProfile.count).mockResolvedValue(1);

    const page = await KycReviewService.list({ status: 'UNDER_REVIEW', limit: 1000 });

    const args = mock(prisma.kycProfile.findMany).mock.calls[0][0];
    expect(args.orderBy[0]).toEqual({ submittedAt: 'asc' });
    expect(args.take).toBe(100);
    expect(page.data[0]).toEqual({ id: 'k1', documentCount: 3 });
    await expect(KycReviewService.list({ status: 'NOPE' })).rejects.toBeInstanceOf(ValidationError);
  });
});
