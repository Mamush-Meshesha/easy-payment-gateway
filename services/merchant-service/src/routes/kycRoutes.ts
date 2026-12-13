import express, { Router } from 'express';
import { authenticateJWT, requireRole } from '@payment-gateway/shared-auth';
import { kycController } from '../controllers/kycController';
import { ACCEPTED_CONTENT_TYPES, maxDocumentBytes } from '../services/kyc.service';

const router = Router();

// Verification decides who can take live payments, so only owners and admins
// (and platform admins) see or change it. requireRole checks :merchantId.
const KYC_ROLES = ['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN'];
const auth = [authenticateJWT as any, requireRole(KYC_ROLES) as any];

// The file is the request body; its real type is checked from its bytes.
const rawFile = express.raw({ type: ACCEPTED_CONTENT_TYPES, limit: maxDocumentBytes() });

router.get('/kyc/options', authenticateJWT as any, kycController.options);
router.get('/:merchantId/kyc', ...auth, kycController.get);
router.patch('/:merchantId/kyc', ...auth, kycController.saveDraft);
router.post('/:merchantId/kyc/documents', ...auth, rawFile, kycController.uploadDocument);
router.get('/:merchantId/kyc/documents/:documentId', ...auth, kycController.downloadDocument);
router.delete('/:merchantId/kyc/documents/:documentId', ...auth, kycController.removeDocument);
router.post('/:merchantId/kyc/submit', ...auth, kycController.submit);

export { router as kycRoutes };
