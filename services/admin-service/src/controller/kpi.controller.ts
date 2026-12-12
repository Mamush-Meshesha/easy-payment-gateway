import { Request, Response } from 'express';
import * as grpc from '@grpc/grpc-js';
import { REQUEST_CONTEXT_METADATA_KEY, serializeRequestContext } from 'ts-grpc-auth';
import { logger } from '../utils/logger';
import { paymentReadClient, routingClient } from '../services/network.clients';
import { HTTP_FOR_GRPC, minor, toCorridor } from './network.controller';
import { summarize, type Baseline, type MeasuredPayment } from '../kpi/summary';

// Corridor KPIs against the current-route baselines (plan step 3.11).
// Baselines live with the corridors (routing-service); measured payments come
// from payment-service in the admin's environment (TEST or LIVE).

const ENVIRONMENTS = ['TEST', 'LIVE'];

class HttpError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

function rpc<T = any>(client: any, method: string, req: object, md = new grpc.Metadata()): Promise<T> {
  if (!client) return Promise.reject(new HttpError(503, `${method} is not configured on this deployment`));
  return new Promise((resolve, reject) =>
    client[method](req, md, (err: any, out: T) => {
      if (!err) return resolve(out);
      const status = HTTP_FOR_GRPC[err.code] ?? 502;
      if (status === 502) logger.error(`gRPC ${method} failed`, { code: err.code, error: err.details || err.message });
      reject(new HttpError(status, err.details || err.message));
    }),
  );
}

function fail(res: Response, err: any) {
  if (err instanceof HttpError) {
    res.status(err.status).json({ error: err.status >= 500 ? 'upstream_error' : 'request_rejected', message: err.message });
    return;
  }
  logger.error('KPI request failed', { error: err?.message });
  res.status(502).json({ error: 'upstream_error', message: 'The answer could not be read' });
}

const userId = (req: Request): string => (req as any).user?.userId || '';

/** The admin as a super-admin request context, in the environment they are viewing. */
function adminContext(req: Request, environment: string): grpc.Metadata {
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

function toBaseline(b: any): Baseline & Record<string, unknown> {
  return {
    id: b.id,
    corridorId: b.corridor_id,
    minAmount: minor(b.min_amount),
    maxAmount: minor(b.max_amount),
    routeName: b.route_name,
    settlementTimeMinutes: minor(b.settlement_time_minutes),
    totalCostBps: minor(b.total_cost_bps),
    source: b.source,
    measuredOn: b.measured_on,
    updatedBy: b.updated_by,
    updatedAt: b.updated_at,
  };
}

function toMeasured(p: any): MeasuredPayment {
  return {
    corridorId: p.corridor_id,
    amount: minor(p.amount),
    costKnown: Boolean(p.cost_known),
    costPpm: minor(p.cost_ppm),
    paidOut: Boolean(p.paid_out),
    settlementSeconds: minor(p.settlement_seconds),
  };
}

const isInt = (v: unknown) => typeof v === 'number' && Number.isSafeInteger(v);

export class KpiController {
  async corridorKpis(req: Request, res: Response) {
    const environment = String(req.header('x-environment') ?? 'LIVE').trim().toUpperCase();
    const { from, to } = req.query;
    if (!ENVIRONMENTS.includes(environment)) {
      res.status(400).json({ error: 'invalid_request', message: 'X-Environment must be TEST or LIVE' });
      return;
    }
    if (typeof from !== 'string' || typeof to !== 'string' || Number.isNaN(Date.parse(from)) || Number.isNaN(Date.parse(to))) {
      res.status(400).json({ error: 'invalid_request', message: 'from and to are required ISO 8601 dates' });
      return;
    }
    try {
      const [corridors, baselines, measured] = await Promise.all([
        rpc(routingClient, 'ListCorridors', {}),
        rpc(routingClient, 'ListKpiBaselines', {}),
        rpc(paymentReadClient, 'GetCorridorPayments', { from_created_at: from, to_created_at: to }, adminContext(req, environment)),
      ]);
      const summary = summarize(
        (corridors.corridors ?? []).map(toCorridor),
        (baselines.baselines ?? []).map(toBaseline),
        (measured.payments ?? []).map(toMeasured),
      );
      res.json({ from, to, environment, truncated: Boolean(measured.truncated), ...summary });
    } catch (err) {
      fail(res, err);
    }
  }

  async upsertBaseline(req: Request, res: Response) {
    const actor = userId(req);
    if (!actor) {
      res.status(401).json({ error: 'unauthorized', message: 'The signed-in admin could not be identified' });
      return;
    }
    const b = req.body ?? {};
    const ints = ['minAmount', 'maxAmount', 'settlementTimeMinutes', 'totalCostBps'];
    if (typeof b.corridorId !== 'string' || ints.some((k) => !isInt(b[k]))) {
      res.status(400).json({ error: 'invalid_request', message: `corridorId is required; ${ints.join(', ')} are whole numbers` });
      return;
    }
    try {
      const saved = await rpc(routingClient, 'UpsertKpiBaseline', {
        id: typeof req.params.id === 'string' ? req.params.id : '',
        corridor_id: b.corridorId,
        min_amount: b.minAmount,
        max_amount: b.maxAmount,
        route_name: String(b.routeName ?? ''),
        settlement_time_minutes: b.settlementTimeMinutes,
        total_cost_bps: b.totalCostBps,
        source: String(b.source ?? ''),
        measured_on: String(b.measuredOn ?? ''),
        updated_by: actor,
      });
      res.json(toBaseline(saved));
    } catch (err) {
      fail(res, err);
    }
  }

  async deleteBaseline(req: Request, res: Response) {
    try {
      await rpc(routingClient, 'DeleteKpiBaseline', { id: String(req.params.id) });
      res.status(204).end();
    } catch (err) {
      fail(res, err);
    }
  }
}
