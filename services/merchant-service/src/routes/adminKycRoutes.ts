import { Router } from 'express';
import { adminKycController } from '../controllers/adminKycController';
import { authenticateJWT, requireRole } from '@payment-gateway/shared-auth';

const router = Router();

// All admin KYC routes require SUPER_ADMIN
const adminOnly = [authenticateJWT as any, requireRole(['SUPER_ADMIN']) as any];

// List all KYC profiles (with optional ?status= filter)
router.get('/', ...adminOnly, adminKycController.list);

// Get a single KYC profile in detail
router.get('/:profileId', ...adminOnly, adminKycController.get);

// Approve a KYC profile: { tier? } (1 to 3, default 1)
router.post('/:profileId/approve', ...adminOnly, adminKycController.approve);

// Change the tier of a verified business: { tier }
router.put('/:profileId/tier', ...adminOnly, adminKycController.setTier);

// Reject a KYC profile: { reason, documentIds? }
router.post('/:profileId/reject', ...adminOnly, adminKycController.reject);

// View a document (decrypted) while reviewing
router.get('/:profileId/documents/:documentId', ...adminOnly, adminKycController.downloadDocument);

export { router as adminKycRoutes };
