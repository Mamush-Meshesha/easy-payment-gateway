import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { liquidityClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Money in each country to pay merchants out of (pools), and the movements
// between countries that keep it there (instructions). Rules: liquidity-service.

const actorId = (req: Request) => String((req as any).user?.userId ?? '');
const isEnvironment = (v: unknown): v is string => v === 'TEST' || v === 'LIVE';
const isAmount = (v: unknown) => Number.isSafeInteger(v) && (v as number) >= 0;
const refuse = (res: Response, message: string) => void res.status(400).json({ error: 'validation_failed', message });

function toPool(p: any) {
  return {
    id: p.id,
    environment: p.environment,
    country: p.country,
    currency: p.currency,
    partner: p.partner,
    minBalance: minor(p.min_balance),
    targetBalance: minor(p.target_balance),
    maxBalance: minor(p.max_balance) || null,
    enabled: Boolean(p.enabled),
    balance: minor(p.balance),
    balanceAt: p.balance_at || null,
    committed: minor(p.committed),
    available: minor(p.available),
    state: p.state,
    reportsBalance: Boolean(p.reports_balance),
    updatedBy: p.actor_id || null,
  };
}

function toInstruction(i: any) {
  return {
    id: i.id,
    environment: i.environment,
    from: { country: i.from_country, currency: i.from_currency, amount: minor(i.from_amount) },
    to: { country: i.to_country, currency: i.to_currency, amount: minor(i.to_amount) },
    route: i.route,
    status: i.status,
    payments: minor(i.payments),
    reference: i.reference || null,
    soldAmount: minor(i.sold_amount) || null,
    boughtAmount: minor(i.bought_amount) || null,
    resolvedBy: i.resolved_by || null,
    sentAt: i.sent_at || null,
    // ISO 20022 status of the bank (ACSP, ACSC, RJCT, …) and why it refused.
    bankStatus: i.bank_status || null,
    bankReason: i.bank_reason || null,
    sendProblem: i.send_problem || null,
    settleAt: i.settle_at || null,
    resolvedAt: i.resolved_at || null,
    createdAt: i.created_at,
  };
}

function toAccount(a: any) {
  return { environment: a.environment, country: a.country, currency: a.currency, name: a.name, bic: a.bic, account: a.account, opensAt: a.opens_at || null, cutOff: a.cut_off || null, updatedBy: a.actor_id || null };
}

export class LiquidityController {
  /** GET /liquidity/accounts?environment=: the platform's bank accounts that instructions move money between. */
  listAccounts(req: Request, res: Response) {
    if (!isEnvironment(req.query.environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(liquidityClient, 'ListBankAccounts', { environment: req.query.environment }, res, (out) => sendMapped(res, () => ({ data: (out.accounts || []).map(toAccount) })));
  }

  /** PUT /liquidity/accounts  { environment, country, currency, name, bic, account, opensAt?, cutOff? }: the bank's hours are HH:MM in the country's time. */
  saveAccount(req: Request, res: Response) {
    const b = req.body || {};
    if (!isEnvironment(b.environment)) return refuse(res, 'environment must be TEST or LIVE');
    const fields = ['country', 'currency', 'name', 'bic', 'account'];
    if (fields.some((f) => typeof b[f] !== 'string' || !b[f].trim())) return refuse(res, `${fields.join(', ')} are required`);
    if ([b.opensAt, b.cutOff].some((v) => v != null && typeof v !== 'string')) return refuse(res, 'opensAt and cutOff are times, e.g. 08:00');
    const msg = { environment: b.environment, country: b.country, currency: b.currency, name: b.name, bic: b.bic, account: b.account, opens_at: b.opensAt ?? '', cut_off: b.cutOff ?? '', actor_id: actorId(req) };
    call(liquidityClient, 'SaveBankAccount', msg, res, (out) => {
      logger.info('Settlement bank account saved', { ...msg, account: undefined });
      sendMapped(res, () => toAccount(out));
    });
  }

  /** GET /liquidity/pools?environment=: the pools, and the payments that wait for money. */
  listPools(req: Request, res: Response) {
    if (!isEnvironment(req.query.environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(liquidityClient, 'ListPools', { environment: req.query.environment }, res, (out) =>
      sendMapped(res, () => ({
        pools: (out.pools || []).map(toPool),
        waiting: (out.waiting || []).map((w: any) => ({ country: w.country, currency: w.currency, amount: minor(w.amount), payments: minor(w.payments), oldest: w.oldest })),
      })),
    );
  }

  /** PUT /liquidity/pools  { environment, country, currency, partner, minBalance, targetBalance, maxBalance?, enabled } in minor units. */
  savePool(req: Request, res: Response) {
    const b = req.body || {};
    if (!isEnvironment(b.environment)) return refuse(res, 'environment must be TEST or LIVE');
    if (['country', 'currency', 'partner'].some((f) => typeof b[f] !== 'string') || typeof b.enabled !== 'boolean') {
      return refuse(res, 'country, currency, partner and enabled are required');
    }
    const max = b.maxBalance ?? 0;
    if (![b.minBalance, b.targetBalance, max].every(isAmount)) return refuse(res, 'the balances must be whole numbers of minor units');
    const msg = {
      environment: b.environment,
      country: b.country,
      currency: b.currency,
      partner: b.partner,
      min_balance: String(b.minBalance),
      target_balance: String(b.targetBalance),
      max_balance: String(max),
      enabled: b.enabled,
      actor_id: actorId(req),
    };
    call(liquidityClient, 'SavePool', msg, res, (out) => {
      logger.info('Liquidity pool saved', msg);
      sendMapped(res, () => toPool(out));
    });
  }

  /** PUT /liquidity/pools/:id/balance  { balance }: for a partner that does not report it, from its statement. */
  recordBalance(req: Request, res: Response) {
    if (!isAmount(req.body?.balance)) return refuse(res, 'balance must be a whole number of minor units');
    const msg = { pool_id: String(req.params.id), balance: String(req.body.balance), actor_id: actorId(req) };
    call(liquidityClient, 'RecordBalance', msg, res, (out) => {
      logger.info('Liquidity pool balance recorded', msg);
      sendMapped(res, () => toPool(out));
    });
  }

  /** GET /liquidity/instructions?environment=[&status=OPEN] */
  listInstructions(req: Request, res: Response) {
    if (!isEnvironment(req.query.environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(liquidityClient, 'ListInstructions', { environment: req.query.environment, status: String(req.query.status || ''), limit: 50 }, res, (out) =>
      sendMapped(res, () => ({ data: (out.instructions || []).map(toInstruction) })),
    );
  }

  /**
   * POST /liquidity/instructions/:id/resolve
   * { outcome: CONFIRMED, reference, soldAmount, boughtAmount } once the bank executed it, or { outcome: REJECTED, reference: why }.
   */
  resolve(req: Request, res: Response) {
    const { outcome, reference, soldAmount = 0, boughtAmount = 0 } = req.body || {};
    if (outcome !== 'CONFIRMED' && outcome !== 'REJECTED') return refuse(res, 'outcome must be CONFIRMED or REJECTED');
    if (typeof reference !== 'string' || !reference.trim()) return refuse(res, 'reference is required');
    if (![soldAmount, boughtAmount].every(isAmount)) return refuse(res, 'the amounts must be whole numbers of minor units');
    const msg = { id: String(req.params.id), outcome, reference, sold_amount: String(soldAmount), bought_amount: String(boughtAmount), actor_id: actorId(req) };
    call(liquidityClient, 'ResolveInstruction', msg, res, (out) => {
      logger.info('Settlement instruction resolved', msg);
      sendMapped(res, () => toInstruction(out));
    });
  }
}
