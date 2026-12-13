import { Request, Response } from 'express';
import * as grpc from '@grpc/grpc-js';
import { REQUEST_CONTEXT_METADATA_KEY, serializeRequestContext } from 'ts-grpc-auth';
import { logger } from '../utils/logger';
import { askSecond } from './approvals.controller';
import { routingClient, fxClient, providerClient } from '../services/network.clients';

// Admin endpoints for the payment network: providers, exchange rates and corridors.
// Validation lives in provider-, fx- and routing-service; this maps their answers.

export const HTTP_FOR_GRPC: Record<number, number> = {
  [grpc.status.INVALID_ARGUMENT]: 400,
  [grpc.status.NOT_FOUND]: 404,
  [grpc.status.FAILED_PRECONDITION]: 409,
  [grpc.status.ALREADY_EXISTS]: 409,
  [grpc.status.ABORTED]: 409, // changed by someone else since it was read
  [grpc.status.PERMISSION_DENIED]: 403,
  [grpc.status.UNAVAILABLE]: 503,
};

/** The admin as a super-admin request context, in the environment they are viewing. */
export function adminContext(req: Request, environment: string): grpc.Metadata {
  const user = (req as any).user;
  const md = new grpc.Metadata();
  md.set(
    REQUEST_CONTEXT_METADATA_KEY,
    serializeRequestContext({
      subjectId: user.userId,
      merchantId: '',
      roles: (user.roles ?? []).map((r: any) => r.role),
      permissions: [],
      sessionId: '',
      authType: 'USER',
      callerService: 'admin-service',
      contextVersion: 1,
      environment,
    }),
  );
  return md;
}

export function call(client: any, method: string, req: object, res: Response, onOk: (r: any) => void) {
  if (!client) {
    res.status(503).json({ error: 'service_unavailable', message: `${method} is not configured on this deployment` });
    return;
  }
  client[method](req, (err: any, out: any) => {
    if (err) {
      const status = HTTP_FOR_GRPC[err.code] ?? 502;
      logger.error(`gRPC ${method} failed`, { code: err.code, error: err.details || err.message });
      res.status(status).json({ error: status === 502 ? 'upstream_error' : 'request_rejected', message: err.details || err.message });
      return;
    }
    onOk(out);
  });
}

const actor = (req: Request) => (req as any).user?.id || (req as any).user?.userId || 'unknown';

const PROVIDER_STATUSES = ['ACTIVE', 'INACTIVE'];

/** An int64 from gRPC (a string) as a number; refuses values a JS number cannot hold exactly. */
export function minor(v: unknown): number {
  const n = Number(v ?? 0);
  if (!Number.isSafeInteger(n)) throw new Error(`amount out of range: ${String(v)}`);
  return n;
}

export function toCorridor(c: any) {
  return {
    id: c.id,
    srcCountry: c.src_country,
    dstCountry: c.dst_country,
    srcCurrency: c.src_currency,
    dstCurrency: c.dst_currency,
    collectProvider: c.collect_provider,
    payoutProvider: c.payout_provider,
    enabled: Boolean(c.enabled),
    minAmount: minor(c.min_amount),
    maxAmount: minor(c.max_amount),
    dailyLimit: minor(c.daily_limit),
    usedToday: minor(c.used_today),
    nettingEnabled: Boolean(c.netting_enabled),
    minKycTier: Number(c.min_kyc_tier) || 1,
    collectTimeoutMin: minor(c.collect_timeout_min),
    payoutTimeoutMin: minor(c.payout_timeout_min),
    payoutRetries: minor(c.payout_retries),
    returnAfterMin: minor(c.return_after_min),
    // The approval of the currency route (needed with a controlled currency).
    fxApprovalRef: c.fx_approval_ref || '',
    fxApprovedUntil: c.fx_approved_until || null,
  };
}

/** A corridor's FX margin. Margins are minor units of targetCurrency; 0 means no limit. */
function toSpread(s: any) {
  return {
    corridorId: s.corridor_id,
    sourceCurrency: s.source_currency,
    targetCurrency: s.target_currency,
    spreadBps: minor(s.spread_bps),
    minMargin: minor(s.min_margin),
    maxMargin: minor(s.max_margin),
    updatedBy: s.updated_by || null,
    updatedAt: new Date(minor(s.updated_at)).toISOString(),
  };
}

/** Sends a mapped answer; a value that cannot be mapped exactly is an upstream error, never a guess. */
export function sendMapped(res: Response, build: () => unknown) {
  try {
    res.json(build());
  } catch (err: any) {
    logger.error('Could not map an upstream answer', { error: err.message });
    res.status(502).json({ error: 'upstream_error', message: 'The answer could not be read' });
  }
}

function toProvider(p: any) {
  return {
    id: p.id,
    code: p.code,
    name: p.name,
    country: p.country || null,
    status: p.status,
    currencies: p.currencies || [],
    supportsRefund: Boolean(p.supports_refund),
    liveEnabled: Boolean(p.live_enabled),
    sandbox: Boolean(p.sandbox),
    operations: p.operations || [],
    schemes: p.schemes || [],
    async: Boolean(p.async),
    refundWindowDays: Number(p.refund_window_days) || null,
    statusReason: p.status_reason || null,
    statusChangedAt: Number(p.status_changed_at) ? new Date(Number(p.status_changed_at)).toISOString() : null,
    statusChangedBy: p.status_changed_by || null,
  };
}

export class NetworkController {
  /** GET /providers: the catalog and how each provider is served. */
  listProviders(_req: Request, res: Response) {
    call(providerClient, 'ListProviders', {}, res, (out) => res.json({ data: (out.providers || []).map(toProvider) }));
  }

  /** PUT /providers/:id/status  { status: "ACTIVE" | "INACTIVE", reason } */
  setProviderStatus(req: Request, res: Response) {
    const { status, reason } = req.body || {};
    if (!PROVIDER_STATUSES.includes(status) || typeof reason !== 'string' || !reason.trim()) {
      res.status(400).json({ error: 'validation_failed', message: 'status (ACTIVE or INACTIVE) and a reason are required' });
      return;
    }
    // No user id, no change: provider-service refuses an empty actor.
    const msg = { provider_id: String(req.params.id), status, reason, actor_id: String((req as any).user?.userId ?? '') };
    call(providerClient, 'SetProviderStatus', msg, res, (out) => {
      logger.info('Provider status set', { provider: out.code, status, actor: msg.actor_id });
      res.json(toProvider(out));
    });
  }

  /** PUT /fx/rates/:source/:target  { rate: "0.4312", source: "nbe-indicative" }: what that source says; the median of the sources is used. */
  setFxRate(req: Request, res: Response) {
    const { rate, source } = req.body || {};
    if (typeof rate !== 'string' || !rate || typeof source !== 'string' || !source) {
      res.status(400).json({ error: 'validation_failed', message: 'rate (decimal string) and source are required' });
      return;
    }
    const msg = {
      source_currency: String(req.params.source).toUpperCase(),
      target_currency: String(req.params.target).toUpperCase(),
      rate,
      source,
      actor_id: String((req as any).user?.userId ?? ''),
    };
    // TEST and LIVE convert at the same rates, so one person alone never sets one.
    void askSecond(req, res, 'FX_RATE', null, msg);
  }

  /** DELETE /fx/rates/:source/:target/sources/:name: forgets what one source said about the pair. */
  removeFxRateSource(req: Request, res: Response) {
    const msg = {
      source_currency: String(req.params.source).toUpperCase(),
      target_currency: String(req.params.target).toUpperCase(),
      source: String(req.params.name),
    };
    call(fxClient, 'RemoveExchangeRateSource', { ...msg, actor_id: String((req as any).user?.userId ?? '') }, res, () => {
      logger.info('FX rate source removed', { ...msg, actor: actor(req) });
      res.status(204).end();
    });
  }

  /** GET /fx/rates: stored base rates, their effective rate and age, and the spread and maximum age in force. */
  listFxRates(_req: Request, res: Response) {
    call(fxClient, 'ListExchangeRates', {}, res, (out) =>
      sendMapped(res, () => ({
        spreads: (out.spreads || []).map(toSpread),
        maxRateAgeSeconds: minor(out.max_rate_age_seconds),
        minSources: minor(out.min_sources),
        outlierBandBps: minor(out.outlier_band_bps),
        pivot: out.pivot || null,
        rates: (out.rates || []).map((r: any) => ({
          sourceCurrency: r.source_currency,
          targetCurrency: r.target_currency,
          rate: r.rate,
          source: r.source,
          updatedAt: new Date(minor(r.updated_at)).toISOString(),
          stale: Boolean(r.stale),
          reason: r.reason || null,
          updatedBy: r.updated_by || null,
          sources: (r.sources || []).map((s: any) => ({
            source: s.source,
            rate: s.rate,
            observedAt: new Date(minor(s.observed_at)).toISOString(),
            updatedBy: s.updated_by || null,
            state: s.state,
          })),
        })),
      })),
    );
  }

  /** GET /corridors[?merchantId=]: all corridors, or those enabled for a merchant. */
  listCorridors(req: Request, res: Response) {
    call(routingClient, 'ListCorridors', { merchant_id: String(req.query.merchantId || '') }, res, (out) =>
      sendMapped(res, () => ({ data: (out.corridors || []).map(toCorridor) })),
    );
  }

  /** PUT /corridors  (body: the corridor's fields, camelCase or snake_case; amounts in minor units of the source currency) */
  upsertCorridor(req: Request, res: Response) {
    const b = req.body || {};
    const pick = (camel: string, snake: string) => b[camel] ?? b[snake];
    const amount = (camel: string, snake: string) => {
      const v = pick(camel, snake) ?? 0;
      return Number.isSafeInteger(Number(v)) ? String(Number(v)) : null;
    };
    const amounts = { min_amount: amount('minAmount', 'min_amount'), max_amount: amount('maxAmount', 'max_amount'), daily_limit: amount('dailyLimit', 'daily_limit') };
    if (Object.values(amounts).some((v) => v === null)) {
      res.status(400).json({ error: 'validation_failed', message: 'amounts must be whole numbers of minor units' });
      return;
    }
    const count = (camel: string, snake: string) => Number(pick(camel, snake) ?? 0); // 0 = routing-service's default
    const recovery = {
      collect_timeout_min: count('collectTimeoutMin', 'collect_timeout_min'),
      payout_timeout_min: count('payoutTimeoutMin', 'payout_timeout_min'),
      payout_retries: count('payoutRetries', 'payout_retries'),
      return_after_min: count('returnAfterMin', 'return_after_min'),
    };
    if (Object.values(recovery).some((v) => !Number.isInteger(v) || v < 0 || v > 2 ** 31 - 1)) {
      res.status(400).json({ error: 'validation_failed', message: 'timeouts (minutes) and payout retries must be whole numbers' });
      return;
    }
    const msg = {
      src_country: pick('srcCountry', 'src_country'),
      dst_country: pick('dstCountry', 'dst_country'),
      src_currency: pick('srcCurrency', 'src_currency'),
      dst_currency: pick('dstCurrency', 'dst_currency'),
      collect_provider: pick('collectProvider', 'collect_provider'),
      payout_provider: pick('payoutProvider', 'payout_provider'),
      enabled: pick('enabled', 'enabled') === true,
      ...amounts,
      netting_enabled: pick('nettingEnabled', 'netting_enabled') === true,
      min_kyc_tier: Number(pick('minKycTier', 'min_kyc_tier')) || 0, // 0 = the lowest tier
      ...recovery,
      fx_approval_ref: String(pick('fxApprovalRef', 'fx_approval_ref') ?? ''),
      fx_approved_until: String(pick('fxApprovedUntil', 'fx_approved_until') ?? ''),
    };
    call(routingClient, 'UpsertCorridor', msg, res, (out) => {
      logger.info('Corridor upserted', { corridor: out.id, ...msg, actor: actor(req) });
      sendMapped(res, () => toCorridor(out));
    });
  }

  /** PUT /corridors/:corridorId/fx-spread  { spreadBps, minMargin?, maxMargin? }: the platform's margin; new quotes only. */
  setCorridorSpread(req: Request, res: Response) {
    const { spreadBps, minMargin = 0, maxMargin = 0 } = req.body || {};
    if (![spreadBps, minMargin, maxMargin].every((v) => Number.isSafeInteger(v) && v >= 0)) {
      res.status(400).json({ error: 'validation_failed', message: 'spreadBps, minMargin and maxMargin must be whole numbers of at least 0' });
      return;
    }
    const corridorId = String(req.params.corridorId);
    // The currencies come from the corridor, not from the caller.
    call(routingClient, 'ListCorridors', {}, res, (out) => {
      const corridor = (out.corridors || []).find((c: any) => c.id === corridorId);
      if (!corridor) {
        res.status(404).json({ error: 'not_found', message: 'No such corridor' });
        return;
      }
      const msg = {
        corridor_id: corridorId,
        source_currency: corridor.src_currency,
        target_currency: corridor.dst_currency,
        spread_bps: String(spreadBps),
        min_margin: String(minMargin),
        max_margin: String(maxMargin),
        updated_by: String((req as any).user?.userId ?? ''),
      };
      call(fxClient, 'SetCorridorSpread', msg, res, (saved) => {
        logger.info('Corridor FX spread set', { ...msg, actor: actor(req) });
        sendMapped(res, () => toSpread(saved));
      });
    });
  }

  /** PUT /corridors/:corridorId/merchants/:merchantId  { enabled: true } */
  setMerchantCorridor(req: Request, res: Response) {
    if (typeof req.body?.enabled !== 'boolean') {
      res.status(400).json({ error: 'validation_failed', message: 'enabled (boolean) is required' });
      return;
    }
    const msg = { merchant_id: String(req.params.merchantId), corridor_id: String(req.params.corridorId), enabled: req.body.enabled };
    call(routingClient, 'SetMerchantCorridor', msg, res, () => {
      logger.info('Merchant corridor set', { ...msg, actor: actor(req) });
      res.json(msg);
    });
  }
}
