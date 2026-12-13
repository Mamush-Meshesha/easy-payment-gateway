import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { fxClient, ledgerClient } from '../services/network.clients';
import { askSecond } from './approvals.controller';
import { call, minor, sendMapped } from './network.controller';

// The platform's currency positions: how exposed it is (ledger), how exposed it
// may get (fx-service), and the bank trades that bring it back. Changes to LIVE
// wait for a second administrator (see approvals.ts).

const actorId = (req: Request) => String((req as any).user?.userId ?? '');
const isEnvironment = (v: unknown): v is string => v === 'TEST' || v === 'LIVE';
const isAmount = (v: unknown) => Number.isSafeInteger(v) && (v as number) > 0;

const refuse = (res: Response, message: string) => void res.status(400).json({ error: 'validation_failed', message });

export class TreasuryController {
  /** GET /fx/positions?environment=TEST|LIVE: positive = long (collected, not exchanged yet), negative = short; minor units. */
  list(req: Request, res: Response) {
    if (!isEnvironment(req.query.environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(fxClient, 'ListFxPositions', { environment: req.query.environment }, res, (out) =>
      sendMapped(res, () => ({
        data: (out.positions || []).map((p: any) => ({
          currency: p.currency,
          position: minor(p.position),
          limit: minor(p.limit) || null,
          state: p.state,
          updatedBy: p.updated_by || null,
        })),
      })),
    );
  }

  /** PUT /fx/positions/:environment/:currency/limit  { limit } in minor units. */
  setLimit(req: Request, res: Response) {
    const { limit } = req.body || {};
    if (!isEnvironment(req.params.environment)) return refuse(res, 'environment must be TEST or LIVE');
    if (!isAmount(limit)) return refuse(res, 'limit must be a whole number of minor units above 0');
    const msg = { environment: req.params.environment, currency: String(req.params.currency).toUpperCase(), limit: String(limit), actor_id: actorId(req) };
    if (msg.environment === 'LIVE') return void askSecond(req, res, 'POSITION_LIMIT', 'LIVE', msg);
    call(fxClient, 'SetPositionLimit', msg, res, () => {
      logger.info('FX position limit set', msg);
      res.json({ environment: msg.environment, currency: msg.currency, limit });
    });
  }

  /**
   * POST /fx/trades: books an exchange made at a bank.
   * { id (UUID, so a repeated request books once), environment, soldCurrency, soldAmount, boughtCurrency, boughtAmount, bankReference }
   */
  recordTrade(req: Request, res: Response) {
    const b = req.body || {};
    if (!isEnvironment(b.environment)) return refuse(res, 'environment must be TEST or LIVE');
    if (!isAmount(b.soldAmount) || !isAmount(b.boughtAmount)) return refuse(res, 'amounts must be whole numbers of minor units above 0');
    if (['id', 'soldCurrency', 'boughtCurrency', 'bankReference'].some((f) => typeof b[f] !== 'string' || !b[f].trim())) {
      return refuse(res, 'id, soldCurrency, boughtCurrency and bankReference are required');
    }
    const msg = {
      trade_id: b.id,
      environment: b.environment,
      sold_currency: b.soldCurrency,
      sold_amount: String(b.soldAmount),
      bought_currency: b.boughtCurrency,
      bought_amount: String(b.boughtAmount),
      bank_reference: b.bankReference,
    };
    if (msg.environment === 'LIVE') return void askSecond(req, res, 'FX_TRADE', 'LIVE', msg, b.id);
    call(ledgerClient, 'RecordFxTrade', msg, res, () => {
      logger.info('FX trade booked', { ...msg, actor: actorId(req) });
      res.status(201).json({ id: b.id });
    });
  }

  /** GET /payables?environment=TEST|LIVE: what is owed to partners (revenue shares) and tax offices; minor units. */
  payables(req: Request, res: Response) {
    if (!isEnvironment(req.query.environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(ledgerClient, 'ListPayables', { environment: req.query.environment }, res, (out) =>
      sendMapped(res, () => ({
        data: (out.payables || []).map((p: any) => ({ kind: p.account_group === 'TAX_PAYABLE' ? 'TAX' : 'SHARE', holder: p.holder, currency: p.currency, balance: minor(p.balance) })),
      })),
    );
  }

  /** POST /payables/payments: books a bank payment of it. { id (UUID, so a repeat books once), environment, kind, holder, currency, amount, bankReference } */
  payPayable(req: Request, res: Response) {
    const b = req.body || {};
    if (!isEnvironment(b.environment)) return refuse(res, 'environment must be TEST or LIVE');
    if (b.kind !== 'TAX' && b.kind !== 'SHARE') return refuse(res, 'kind must be TAX or SHARE');
    if (!isAmount(b.amount)) return refuse(res, 'amount must be a whole number of minor units above 0');
    if (['id', 'holder', 'currency', 'bankReference'].some((f) => typeof b[f] !== 'string' || !b[f].trim())) {
      return refuse(res, 'id, holder, currency and bankReference are required');
    }
    const msg = {
      payment_id: b.id,
      environment: b.environment,
      account_group: b.kind === 'TAX' ? 'TAX_PAYABLE' : 'REVENUE_SHARE_PAYABLE',
      holder: b.holder,
      currency: b.currency,
      amount: String(b.amount),
      bank_reference: b.bankReference,
    };
    if (msg.environment === 'LIVE') return void askSecond(req, res, 'PAYABLE_PAYMENT', 'LIVE', msg, b.id);
    call(ledgerClient, 'PayPayable', msg, res, () => {
      logger.info('Payable payment booked', { ...msg, actor: actorId(req) });
      res.status(201).json({ id: b.id });
    });
  }
}
