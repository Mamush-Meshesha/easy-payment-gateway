import { Router } from 'express';
import { AdminController } from '../controller/admin.controller';
import { requireRole } from '@payment-gateway/shared-auth';

const router = Router();
const controller = new AdminController();

// Strictly SUPER_ADMIN only for all admin routes
router.get('/merchants', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.listMerchants(req, res, next)
);

router.get('/merchants/:id', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.getMerchantDetails(req, res, next)
);

router.patch('/merchants/:id/suspend', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.suspendMerchant(req, res, next)
);

router.patch('/merchants/:id/approve', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.approveMerchant(req, res, next)
);

router.put('/merchants/:id/limit', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.updateMerchantLimit(req, res, next)
);

router.get('/system/health', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.systemHealth(req, res, next)
);

// Global Providers routes
router.get('/providers', (req, res, next) =>
  controller.listProviders(req, res, next)
);

router.post('/providers', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.createProvider(req, res, next)
);

router.put('/providers/:id', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.updateProvider(req, res, next)
);

// Emergency Compliance Account Freeze
router.post('/merchants/:id/freeze', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.freezeMerchant(req, res, next)
);

// Merchant Provider Routing Overrides
router.get('/merchants/:id/providers', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.getMerchantProviders(req, res, next)
);

router.put('/merchants/:id/providers', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.updateMerchantProviders(req, res, next)
);

// Merchant Fee Schedules
router.get('/merchants/:id/fees', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.getMerchantFees(req, res, next)
);

router.put('/merchants/:id/fees', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.updateMerchantFees(req, res, next)
);

// Admin KYC Review and Approvals
router.get('/kyc', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.listKyc(req, res, next)
);

router.get('/kyc/:id', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.getKyc(req, res, next)
);

router.post('/kyc/:id/approve', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.approveKyc(req, res, next)
);

router.post('/kyc/:id/reject', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.rejectKyc(req, res, next)
);

export default router;

