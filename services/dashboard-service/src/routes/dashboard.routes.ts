import { Router } from 'express';
import { DashboardController } from '../controller/dashboard.controller';
import { PaymentsController } from '../payments/payments.controller';
import { DisputesController } from '../disputes/disputes.controller';
import { RiskDecisionsController } from '../risk/risk-decisions.controller';
import { WebhookReadController } from '../controller/webhook-read.controller';
import { SettlementReadController } from '../controller/settlement-read.controller';
import { NotificationReadController } from '../controller/notification-read.controller';
import { requireTenantRole } from '../context/tenant';

const router = Router();
const controller = new DashboardController();
const payments = new PaymentsController();
const disputes = new DisputesController();
const PAYMENT_READERS = ['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER'];
const webhookController = new WebhookReadController();
const settlementController = new SettlementReadController();
const notificationController = new NotificationReadController();

router.get('/payments', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.list(req, res, next));
// Static paths before /payments/:id.
router.get('/payments/stats', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.stats(req, res, next));
router.get('/payments/export.csv', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.exportCsv(req, res, next));
router.get('/payments/:id', requireTenantRole(PAYMENT_READERS) as any, (req, res, next) => payments.detail(req, res, next));
router.get('/payments/:id/refund-quote', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any, (req, res, next) => payments.refundQuote(req, res, next));
router.post('/payments/:id/refund', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any, (req, res, next) => payments.refund(req, res, next));

router.get('/balances', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  controller.getBalances(req, res, next)
);

router.get('/transactions', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  controller.getTransactions(req, res, next)
);

router.get('/webhooks/deliveries', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_DEV']) as any, (req, res) => webhookController.getDeliveries(req, res));
// Replay sends a real request to the merchant's server again.
router.post('/webhooks/deliveries/:id/replay', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_DEV']) as any, (req, res) => webhookController.replayDelivery(req, res));

router.get('/disputes', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res) => disputes.list(req, res));
router.get('/disputes/:id', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res) => disputes.detail(req, res));
// Accepting moves money (the disputed amount is reversed): owners and admins only.
router.post('/disputes/:id/accept', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN']) as any, (req, res) => disputes.accept(req, res));

// Risk decisions on the merchant's own payments (risk-service; read-only).
const riskDecisions = new RiskDecisionsController();
router.get('/risk/decisions', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res) => riskDecisions.list(req, res));

router.get('/refunds', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) => payments.refunds(req, res, next));

router.get('/invoices', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res) => payments.invoices(req, res));
router.get('/quotes', requireTenantRole(PAYMENT_READERS) as any, (req, res) => payments.quotes(req, res));
router.get('/payer-countries', requireTenantRole(PAYMENT_READERS) as any, (req, res) => payments.payerCountries(req, res));
router.get('/settlements', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  settlementController.getSettlements(req, res, next)
);

router.get('/settlements/balance', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER']) as any, (req, res, next) =>
  settlementController.getSettlementBalance(req, res, next)
);

router.get('/notifications', requireTenantRole(['MERCHANT_OWNER', 'MERCHANT_ADMIN', 'MERCHANT_MEMBER', 'MERCHANT_DEV']) as any, (req, res, next) =>
  notificationController.getNotifications(req, res, next)
);

export default router;
