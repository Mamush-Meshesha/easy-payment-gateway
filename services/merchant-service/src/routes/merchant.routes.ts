import { Router } from 'express';
import { MerchantController } from '../controller/merchant.controller';
import { validationMiddleware } from '../middlewares/validation.middleware';
import { CreateMerchantDto, GenerateApiKeyDto, CreateWebhookConfigDto, UpdateMerchantProfileDto } from '../dtos/merchant.dto';
import { authenticateJWT, requireRole } from '@payment-gateway/shared-auth';

const router = Router();

// Only SUPER_ADMIN can create new merchants globally
router.post(
  '/',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN']) as any,
  validationMiddleware(CreateMerchantDto),
  MerchantController.createMerchant
);

// Developer settings (API keys, webhook endpoints) are scoped to the merchant
// in the path, so a user picks the merchant explicitly and the role is checked
// at that merchant. Owners, admins and developers manage them.
const DEVELOPER_ROLES = ['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_DEV'];

router.get('/:merchantId/apikeys', authenticateJWT as any, requireRole(DEVELOPER_ROLES) as any, MerchantController.getApiKeys);
router.get('/:merchantId/webhooks', authenticateJWT as any, requireRole(DEVELOPER_ROLES) as any, MerchantController.getWebhooks);
router.delete('/:merchantId/webhooks/:webhookId', authenticateJWT as any, requireRole(DEVELOPER_ROLES) as any, MerchantController.deleteWebhook);

// Get Merchant details (SUPER_ADMIN or specific MERCHANT_OWNER / MERCHANT_ADMIN)
router.get(
  '/:merchantId',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any,
  MerchantController.getMerchant
);

// Update the display name customers see (legal details come from KYC)
router.patch(
  '/:merchantId',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any,
  validationMiddleware(UpdateMerchantProfileDto),
  MerchantController.updateProfile
);

// Generate API Key
router.post(
  '/:merchantId/apikeys',
  authenticateJWT as any,
  requireRole(DEVELOPER_ROLES) as any,
  validationMiddleware(GenerateApiKeyDto),
  MerchantController.generateApiKey
);

// API Keys// Revoke API Key
router.delete(
  '/:merchantId/apikeys/:keyId',
  authenticateJWT as any,
  requireRole(DEVELOPER_ROLES) as any,
  MerchantController.revokeApiKey
);

// Configure Webhook
router.post(
  '/:merchantId/webhooks',
  authenticateJWT as any,
  requireRole(DEVELOPER_ROLES) as any,
  validationMiddleware(CreateWebhookConfigDto),
  MerchantController.configureWebhook
);

// Payment Methods
router.get(
  '/:merchantId/payment-methods',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_DEV', 'MERCHANT_ADMIN']) as any,
  MerchantController.getPaymentMethods
);

router.patch(
  '/:merchantId/payment-methods/:methodCode',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any,
  MerchantController.togglePaymentMethod
);

// Payout destinations (where settlement pays the merchant). Only the owner can
// change them: redirecting payouts is the classic account-takeover attack.
router.get(
  '/:merchantId/payout-destinations',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any,
  MerchantController.getPayoutDestinations
);

router.put(
  '/:merchantId/payout-destinations/:currency',
  authenticateJWT as any,
  requireRole(['SUPER_ADMIN', 'MERCHANT_OWNER']) as any,
  MerchantController.setPayoutDestination
);

export default router;
