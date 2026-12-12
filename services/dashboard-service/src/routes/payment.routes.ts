import { Router } from 'express';
import { PaymentsController } from '../payments/payments.controller';
import { requireTenantRole } from '../context/tenant';

/** /api/v1/payments read routes (the same handlers as /api/v1/dashboard/payments). */
const router = Router();
const payments = new PaymentsController();
const PAYMENT_READERS = ['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER'];

router.get('/', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.list(req, res, next));
router.get('/:id', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.detail(req, res, next));

export default router;
