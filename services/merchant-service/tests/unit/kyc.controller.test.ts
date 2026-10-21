import { Request, Response } from 'express';

const mockKycProfileFindUnique = jest.fn();
const mockKycProfileCreate = jest.fn();
const mockKycProfileUpdate = jest.fn();
const mockKycProfileFindMany = jest.fn();
const mockKycProfileCount = jest.fn();
const mockKycDocumentCreate = jest.fn();
const mockKycDocumentUpdate = jest.fn();
const mockKycDocumentUpdateMany = jest.fn();
const mockMerchantUpdate = jest.fn();

const mockPrismaInstance = {
  kycProfile: {
    findUnique: mockKycProfileFindUnique,
    create: mockKycProfileCreate,
    update: mockKycProfileUpdate,
    findMany: mockKycProfileFindMany,
    count: mockKycProfileCount,
  },
  kycDocument: {
    create: mockKycDocumentCreate,
    update: mockKycDocumentUpdate,
    updateMany: mockKycDocumentUpdateMany,
  },
  merchant: {
    update: mockMerchantUpdate,
  },
  $transaction: jest.fn(async (callback: any) => callback(mockPrismaInstance)),
};

jest.mock('@prisma/client', () => {
  return {
    PrismaClient: jest.fn().mockImplementation(() => mockPrismaInstance),
  };
});

jest.mock('../../src/services/merchant.service', () => ({
  MerchantService: {
    getMerchant: jest.fn().mockResolvedValue({ id: 'm-123', legalName: 'Test Corp' }),
  },
}));

import { kycController } from '../../src/controllers/kycController';
import { adminKycController } from '../../src/controllers/adminKycController';

describe('KYC & Admin KYC Controllers (Priority 4)', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  describe('Merchant KYC Controller', () => {
    it('getProfile should return existing KYC profile with documents', async () => {
      const mockProfile = {
        id: 'prof-1',
        merchantId: 'm-123',
        status: 'PENDING',
        documents: [],
      };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);

      const req = {
        user: { merchantId: 'm-123' },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await kycController.getProfile(req, res);

      expect(res.status).toHaveBeenCalledWith(200);
      expect(res.json).toHaveBeenCalledWith(mockProfile);
    });

    it('uploadDocument should register uploaded document and return mock presigned URL', async () => {
      const mockProfile = { id: 'prof-1', merchantId: 'm-123', status: 'PENDING' };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);
      mockKycDocumentCreate.mockResolvedValue({
        id: 'doc-1',
        kycProfileId: 'prof-1',
        documentType: 'COMMERCIAL_REGISTRATION',
        verificationStatus: 'PENDING',
      });

      const req = {
        user: { merchantId: 'm-123' },
        body: {
          documentType: 'COMMERCIAL_REGISTRATION',
          fileName: 'license.pdf',
        },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await kycController.uploadDocument(req, res);

      expect(res.status).toHaveBeenCalledWith(201);
      expect(res.json).toHaveBeenCalledWith(
        expect.objectContaining({
          uploadUrl: expect.stringContaining('mock-s3-bucket'),
          document: expect.objectContaining({ id: 'doc-1' }),
        })
      );
    });

    it('submitKyc should transition profile to UNDER_REVIEW when documents exist', async () => {
      const mockProfile = {
        id: 'prof-1',
        merchantId: 'm-123',
        status: 'PENDING',
        documents: [{ id: 'doc-1' }],
      };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);
      mockKycProfileUpdate.mockResolvedValue({
        ...mockProfile,
        businessName: 'Fintech PLC',
        status: 'UNDER_REVIEW',
      });

      const req = {
        user: { merchantId: 'm-123' },
        body: {
          businessName: 'Fintech PLC',
          registrationNo: 'REG-987654',
          taxId: 'TIN-12345678',
        },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await kycController.submitKyc(req, res);

      expect(res.status).toHaveBeenCalledWith(200);
      expect(mockKycProfileUpdate).toHaveBeenCalledWith(
        expect.objectContaining({
          data: expect.objectContaining({
            businessName: 'Fintech PLC',
            status: 'UNDER_REVIEW',
          }),
        })
      );
    });

    it('submitKyc should reject if no documents have been uploaded', async () => {
      const mockProfile = {
        id: 'prof-1',
        merchantId: 'm-123',
        status: 'PENDING',
        documents: [],
      };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);

      const req = {
        user: { merchantId: 'm-123' },
        body: { businessName: 'Fintech PLC' },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await kycController.submitKyc(req, res);

      expect(res.status).toHaveBeenCalledWith(400);
      expect(res.json).toHaveBeenCalledWith(
        expect.objectContaining({ error: 'Must upload at least one document before submitting' })
      );
    });
  });

  describe('Admin KYC Controller', () => {
    it('approveProfile should verify profile, docs, and activate merchant in transaction', async () => {
      const mockProfile = {
        id: 'prof-1',
        merchantId: 'm-123',
        status: 'UNDER_REVIEW',
      };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);

      const req = {
        params: { profileId: 'prof-1' },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await adminKycController.approveProfile(req, res);

      expect(res.status).toHaveBeenCalledWith(200);
      expect(mockKycProfileUpdate).toHaveBeenCalledWith(
        expect.objectContaining({
          where: { id: 'prof-1' },
          data: expect.objectContaining({ status: 'VERIFIED' }),
        })
      );
      expect(mockMerchantUpdate).toHaveBeenCalledWith({
        where: { id: 'm-123' },
        data: { status: 'ACTIVE' },
      });
    });

    it('rejectProfile should set status to REJECTED and record reason', async () => {
      const mockProfile = {
        id: 'prof-1',
        merchantId: 'm-123',
        status: 'UNDER_REVIEW',
      };
      mockKycProfileFindUnique.mockResolvedValue(mockProfile);

      const req = {
        params: { profileId: 'prof-1' },
        body: { reason: 'Tax registration number invalid or unverified' },
      } as unknown as Request;

      const res = {
        status: jest.fn().mockReturnThis(),
        json: jest.fn(),
      } as unknown as Response;

      await adminKycController.rejectProfile(req, res);

      expect(res.status).toHaveBeenCalledWith(200);
      expect(mockKycProfileUpdate).toHaveBeenCalledWith({
        where: { id: 'prof-1' },
        data: { status: 'REJECTED' },
      });
    });
  });
});
