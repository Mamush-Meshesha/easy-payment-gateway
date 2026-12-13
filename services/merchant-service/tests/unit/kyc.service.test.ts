import { randomBytes } from 'crypto';
import { decrypt, encrypt, DocumentStore } from '../../src/services/document-store';
import { KycService, NotVerifiedError, ValidationError, sniffContentType } from '../../src/services/kyc.service';
import { countryCode, requiredDocuments } from '../../src/services/kyc-requirements';
import { ConflictError } from '../../src/services/errors';
import { prisma } from '../../src/dal/prisma';

jest.mock('../../src/dal/prisma', () => {
  const p: any = {
    merchant: { findUnique: jest.fn() },
    kycProfile: { findUnique: jest.fn(), create: jest.fn(), updateMany: jest.fn() },
    kycDocument: { deleteMany: jest.fn(), create: jest.fn(), findFirst: jest.fn() },
  };
  p.$transaction = jest.fn((ops: unknown) => (Array.isArray(ops) ? Promise.all(ops) : (ops as any)(p)));
  return { prisma: p };
});
jest.mock('../../src/services/document-store', () => ({
  ...jest.requireActual('../../src/services/document-store'),
  DocumentStore: { isConfigured: jest.fn(() => true), put: jest.fn(), get: jest.fn(), remove: jest.fn() },
}));

const mock = (fn: unknown) => fn as jest.Mock;
const PDF = Buffer.from('%PDF-1.7 test');

/** A complete Ethiopian sole-proprietor profile, ready to submit. */
const complete = {
  id: 'p1',
  merchantId: 'm1',
  status: 'PENDING',
  country: 'ET',
  businessType: 'SOLE_PROPRIETOR',
  businessName: 'Lalibela Crafts',
  registrationNo: 'AA/123/2020',
  taxId: '0012345678',
  supportEmail: 'help@lalibela.test',
  addressLine1: 'Bole Road 12',
  city: 'Addis Ababa',
  expectedVolume: '10K_100K',
  representativeName: 'Abebe Bikila',
  representativeDob: '1990-05-01',
  documents: requiredDocuments('ET', 'SOLE_PROPRIETOR').map((d, i) => ({ id: `d${i}`, documentType: d.type, s3Uri: `k${i}` })),
};

beforeEach(() => {
  jest.clearAllMocks();
  mock(prisma.merchant.findUnique).mockResolvedValue({ id: 'm1', country: 'ET' });
  mock(prisma.kycProfile.updateMany).mockResolvedValue({ count: 1 });
});

describe('document encryption', () => {
  const key = randomBytes(32);

  it('round-trips and never stores the plaintext', () => {
    const sealed = encrypt(key, 'kyc/m1/a', PDF);
    expect(sealed.includes(PDF)).toBe(false);
    expect(decrypt(key, 'kyc/m1/a', sealed).equals(PDF)).toBe(true);
  });

  it('refuses a file moved to another object key', () => {
    const sealed = encrypt(key, 'kyc/m1/a', PDF);
    expect(() => decrypt(key, 'kyc/m2/a', sealed)).toThrow();
  });
});

describe('rules', () => {
  it('accepts alpha-2 and alpha-3 country codes', () => {
    expect(countryCode('KEN')).toBe('KE');
    expect(countryCode('et')).toBe('ET');
    expect(countryCode('US')).toBeNull();
  });

  it('asks a company for more than a sole proprietor, with country labels', () => {
    const sole = requiredDocuments('KE', 'SOLE_PROPRIETOR').map((d) => d.type);
    const company = requiredDocuments('KE', 'COMPANY').map((d) => d.type);
    expect(company).toContain('REGISTRATION_CERTIFICATE');
    expect(sole).not.toContain('REGISTRATION_CERTIFICATE');
    expect(requiredDocuments('KE', 'COMPANY').find((d) => d.type === 'TAX_CERTIFICATE')?.label).toBe('KRA PIN certificate');
  });

  it('trusts the bytes, not the declared type', () => {
    expect(sniffContentType(PDF)).toBe('application/pdf');
    expect(sniffContentType(Buffer.from('<html>'))).toBeNull();
  });
});

describe('KycService', () => {
  it('saves only known fields and rejects a malformed tax ID', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ ...complete, taxId: null, documents: [] });
    await expect(KycService.saveDraft('m1', { taxId: '12' })).rejects.toBeInstanceOf(ValidationError);
    await KycService.saveDraft('m1', { city: ' Adama ', status: 'VERIFIED' });
    expect(mock(prisma.kycProfile.updateMany).mock.calls[0][0].data).toEqual({ city: 'Adama' });
  });

  it('refuses edits while under review', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ ...complete, status: 'UNDER_REVIEW' });
    await expect(KycService.saveDraft('m1', { city: 'Adama' })).rejects.toBeInstanceOf(ConflictError);
  });

  it('lists what is missing instead of submitting', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ ...complete, documents: [] });
    const err = await KycService.submit('m1').catch((e) => e);
    expect(err).toBeInstanceOf(ValidationError);
    expect(err.problems).toEqual(expect.arrayContaining(['TIN certificate is missing']));
    expect(prisma.kycProfile.updateMany).not.toHaveBeenCalled();
  });

  it('submits a complete profile for review', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue(complete);
    await KycService.submit('m1');
    expect(mock(prisma.kycProfile.updateMany).mock.calls[0][0].data).toMatchObject({ status: 'UNDER_REVIEW', rejectionReason: null });
  });

  it('refuses a file that is not a PDF or image before storing anything', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ ...complete, documents: [] });
    await expect(KycService.addDocument('m1', 'BUSINESS_LICENSE', 'x.pdf', 'application/pdf', Buffer.from('MZ\x90\x00'))).rejects.toBeInstanceOf(ValidationError);
    expect(DocumentStore.put).not.toHaveBeenCalled();
  });

  it('refuses a file whose contents do not match the declared type', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ ...complete, documents: [] });
    await expect(KycService.addDocument('m1', 'BUSINESS_LICENSE', 'x.png', 'image/png', PDF)).rejects.toBeInstanceOf(ValidationError);
    expect(DocumentStore.put).not.toHaveBeenCalled();
  });

  it('replaces the previous file of the same type', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue(complete);
    await KycService.addDocument('m1', 'BUSINESS_LICENSE', 'licence.pdf', 'application/pdf', PDF);
    const old = complete.documents.find((d) => d.documentType === 'BUSINESS_LICENSE')!;
    expect(prisma.kycDocument.deleteMany).toHaveBeenCalledWith({ where: { id: { in: [old.id] } } });
    expect(DocumentStore.remove).toHaveBeenCalledWith(old.s3Uri);
  });

  it('gates LIVE on a verified business and leaves TEST open', async () => {
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ status: 'UNDER_REVIEW' });
    await expect(KycService.requireVerifiedForLive('m1', 'LIVE')).rejects.toBeInstanceOf(NotVerifiedError);
    await expect(KycService.requireVerifiedForLive('m1', 'TEST')).resolves.toBeUndefined();
    mock(prisma.kycProfile.findUnique).mockResolvedValue({ status: 'VERIFIED' });
    await expect(KycService.requireVerifiedForLive('m1', 'LIVE')).resolves.toBeUndefined();
  });
});
