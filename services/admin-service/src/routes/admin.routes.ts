import { Router } from 'express';
import { AdminController } from '../controller/admin.controller';
import { requireRole } from '@payment-gateway/shared-auth';
import { NetworkController } from '../controller/network.controller';
import { ReconciliationController } from '../controller/reconciliation.controller';
import { KpiController } from '../controller/kpi.controller';
import { RiskController } from '../controller/risk.controller';
import { PricingController } from '../controller/pricing.controller';
import { CountriesController } from '../controller/countries.controller';
import { SchemesController } from '../controller/schemes.controller';
import { LiquidityController } from '../controller/liquidity.controller';
import { TreasuryController } from '../controller/treasury.controller';

const router = Router();
const controller = new AdminController();

// Strictly SUPER_ADMIN only for all admin routes. Merchant administration
// (/admin/merchants) and KYC review (/admin/kyc) are served by merchant-service.
router.get('/system/health', requireRole(['SUPER_ADMIN']) as any, (req, res, next) =>
  controller.systemHealth(req, res, next)
);

// Payment network configuration: providers (provider-service), exchange rates
// (fx-service) and corridors with per-merchant enablement (routing-service).
const network = new NetworkController();
const treasury = new TreasuryController();
const liquidity = new LiquidityController();
router.get('/providers', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.listProviders(req, res));
router.put('/providers/:id/status', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.setProviderStatus(req, res));
router.get('/fx/positions', requireRole(['SUPER_ADMIN']) as any, (req, res) => treasury.list(req, res));
router.put('/fx/positions/:environment/:currency/limit', requireRole(['SUPER_ADMIN']) as any, (req, res) => treasury.setLimit(req, res));
router.post('/fx/trades', requireRole(['SUPER_ADMIN']) as any, (req, res) => treasury.recordTrade(req, res));
router.get('/liquidity/pools', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.listPools(req, res));
router.put('/liquidity/pools', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.savePool(req, res));
router.put('/liquidity/pools/:id/balance', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.recordBalance(req, res));
router.get('/liquidity/accounts', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.listAccounts(req, res));
router.put('/liquidity/accounts', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.saveAccount(req, res));
router.get('/liquidity/instructions', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.listInstructions(req, res));
router.post('/liquidity/instructions/:id/resolve', requireRole(['SUPER_ADMIN']) as any, (req, res) => liquidity.resolve(req, res));
router.get('/fx/rates', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.listFxRates(req, res));
router.delete('/fx/rates/:source/:target/sources/:name', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.removeFxRateSource(req, res));
router.put('/fx/rates/:source/:target', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.setFxRate(req, res));
router.get('/corridors', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.listCorridors(req, res));
router.put('/corridors', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.upsertCorridor(req, res));
router.put('/corridors/:corridorId/fx-spread', requireRole(['SUPER_ADMIN']) as any, (req, res) => network.setCorridorSpread(req, res));
router.put('/corridors/:corridorId/merchants/:merchantId', requireRole(['SUPER_ADMIN']) as any, (req, res) =>
  network.setMerchantCorridor(req, res)
);

// Country registry (routing-service).
const countries = new CountriesController();
router.get('/countries', requireRole(['SUPER_ADMIN']) as any, (req, res) => countries.list(req, res));
router.get('/countries/history', requireRole(['SUPER_ADMIN']) as any, (req, res) => countries.history(req, res));
router.put('/countries/:iso2', requireRole(['SUPER_ADMIN']) as any, (req, res) => countries.update(req, res));

// Scheme catalog (routing-service).
const schemes = new SchemesController();
router.get('/schemes', requireRole(['SUPER_ADMIN']) as any, (req, res) => schemes.list(req, res));
router.get('/schemes/history', requireRole(['SUPER_ADMIN']) as any, (req, res) => schemes.history(req, res));
router.put('/schemes/:code/:currency', requireRole(['SUPER_ADMIN']) as any, (req, res) => schemes.save(req, res));
router.post('/schemes/:code/:currency/certify', requireRole(['SUPER_ADMIN']) as any, (req, res) => schemes.certify(req, res));

// Price list (pricing-service). Static path before /prices/:id.
const pricing = new PricingController();
router.get('/prices', requireRole(['SUPER_ADMIN']) as any, (req, res) => pricing.list(req, res));
router.get('/prices/history', requireRole(['SUPER_ADMIN']) as any, (req, res) => pricing.history(req, res));
router.post('/prices', requireRole(['SUPER_ADMIN']) as any, (req, res) => pricing.create(req, res));
router.put('/prices/:id', requireRole(['SUPER_ADMIN']) as any, (req, res) => pricing.update(req, res));
router.delete('/prices/:id', requireRole(['SUPER_ADMIN']) as any, (req, res) => pricing.remove(req, res));

// Statement reconciliation (reconciliation-service).
const recon = new ReconciliationController();
router.get('/reconciliation/jobs', requireRole(['SUPER_ADMIN']) as any, (req, res) => recon.listJobs(req, res));
router.get('/reconciliation/jobs/:id', requireRole(['SUPER_ADMIN']) as any, (req, res) => recon.getJob(req, res));
router.get('/reconciliation/jobs/:id/exceptions', requireRole(['SUPER_ADMIN']) as any, (req, res) => recon.listExceptions(req, res));
router.post('/reconciliation/statements', requireRole(['SUPER_ADMIN']) as any, (req, res) => recon.uploadStatement(req, res));
router.post('/reconciliation/exceptions/:id/resolve', requireRole(['SUPER_ADMIN']) as any, (req, res) =>
  recon.resolveException(req, res)
);

// Corridor KPIs against the current-route baselines.
const kpi = new KpiController();
router.get('/kpis/corridors', requireRole(['SUPER_ADMIN']) as any, (req, res) => kpi.corridorKpis(req, res));
router.post('/kpis/baselines', requireRole(['SUPER_ADMIN']) as any, (req, res) => kpi.upsertBaseline(req, res));
router.put('/kpis/baselines/:id', requireRole(['SUPER_ADMIN']) as any, (req, res) => kpi.upsertBaseline(req, res));
router.delete('/kpis/baselines/:id', requireRole(['SUPER_ADMIN']) as any, (req, res) => kpi.deleteBaseline(req, res));

// Platform-wide risk rules (risk-service).
const risk = new RiskController();
router.get('/risk/rules', requireRole(['SUPER_ADMIN']) as any, (req, res) => risk.listRules(req, res));
router.post('/risk/rules', requireRole(['SUPER_ADMIN']) as any, (req, res) => risk.createRule(req, res));
router.patch('/risk/rules/:id/active', requireRole(['SUPER_ADMIN']) as any, (req, res) => risk.setRuleActive(req, res));

export default router;

