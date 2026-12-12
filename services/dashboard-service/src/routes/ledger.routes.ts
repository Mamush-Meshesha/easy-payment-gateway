import { Router } from 'express';
import { LedgerReadController } from '../controller/ledger-read.controller';
import { requireTenantRole } from '../context/tenant';

const router = Router();
const controller = new LedgerReadController();

router.get('/accounts/:id/balance', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  controller.getBalance(req, res, next)
);

router.get('/entries', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  controller.getEntries(req, res, next)
);

export default router;
