import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { providerClient, routingClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Admin endpoints for the scheme catalog (routing-service), which validates
// every change and records it with the admin and the reason.

const MAX_HISTORY = 200;
// Leaves room for the result of the run in the audit log (500 characters).
const MAX_CERTIFY_REASON = 400;

function toScheme(s: any) {
  return {
    code: s.code,
    currency: s.currency,
    country: s.country,
    type: s.type,
    name: s.name,
    capabilities: s.capabilities || [],
    minAmount: minor(s.min_amount),
    maxAmount: minor(s.max_amount),
    cutOff: s.cut_off || null,
    disputeResponseDays: Number(s.dispute_response_days),
    enabled: Boolean(s.enabled),
    // Best first; certifiedAt is set by the conformance kit only.
    rails: (s.rails || []).map((r: any) => ({
      rail: r.rail,
      capabilities: r.capabilities || [],
      enabled: Boolean(r.enabled),
      certifiedAt: r.certified_at || null,
    })),
    version: minor(s.version),
    updatedBy: s.updated_by || null,
    updatedAt: s.updated_at,
  };
}

const isTextList = (v: unknown): v is string[] => Array.isArray(v) && v.every((x) => typeof x === 'string');
const isAmount = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;
const isRail = (r: any) => Boolean(r) && typeof r.rail === 'string' && isTextList(r.capabilities) && typeof r.enabled === 'boolean';

export class SchemesController {
  /** GET /schemes?country= */
  list(req: Request, res: Response) {
    call(routingClient, 'ListSchemes', { country: String(req.query.country || '') }, res, (out) =>
      sendMapped(res, () => ({ data: (out.schemes || []).map(toScheme) })),
    );
  }

  /**
   * PUT /schemes/:code/:currency: the whole scheme, the version that was read
   * (0 creates it) and a reason. A missing field would be saved as empty, so
   * all are required.
   */
  save(req: Request, res: Response) {
    const b = req.body || {};
    const missing: string[] = [
      ...['country', 'type', 'name', 'reason'].filter((f) => typeof b[f] !== 'string'),
      ...(isTextList(b.capabilities) ? [] : ['capabilities']),
      ...['minAmount', 'maxAmount', 'version'].filter((f) => !isAmount(b[f])),
      ...(b.cutOff === null || typeof b.cutOff === 'string' ? [] : ['cutOff']),
      ...(b.disputeResponseDays === undefined || isAmount(b.disputeResponseDays) ? [] : ['disputeResponseDays']),
      ...(typeof b.enabled === 'boolean' ? [] : ['enabled']),
      ...(Array.isArray(b.rails) && b.rails.every(isRail) ? [] : ['rails']),
    ];
    if (missing.length) {
      res.status(400).json({ error: 'validation_failed', message: `missing or invalid: ${missing.join(', ')}` });
      return;
    }
    const msg = {
      scheme: {
        code: String(req.params.code),
        currency: String(req.params.currency),
        country: b.country,
        type: b.type,
        name: b.name,
        capabilities: b.capabilities,
        min_amount: String(b.minAmount),
        max_amount: String(b.maxAmount),
        cut_off: b.cutOff ?? '',
        dispute_response_days: b.disputeResponseDays ?? 0, // 0 = leave it as it is
        enabled: b.enabled,
        rails: b.rails.map((r: any) => ({ rail: r.rail, capabilities: r.capabilities, enabled: r.enabled })),
        version: String(b.version),
      },
      actor_id: String((req as any).user?.userId ?? ''),
      reason: b.reason,
    };
    call(routingClient, 'SaveScheme', msg, res, (out) => {
      logger.info('Scheme changed', { scheme: out.code, currency: out.currency, enabled: out.enabled, actor: msg.actor_id });
      sendMapped(res, () => toScheme(out));
    });
  }

  /**
   * POST /schemes/:code/:currency/certify { rail, reason }: runs the conformance
   * kit and stores the outcome. Only the kit's result decides; a rail that does
   * not pass everything on answers captured from the partner loses its certificate.
   */
  certify(req: Request, res: Response) {
    const { rail, reason } = req.body || {};
    if (typeof rail !== 'string' || !rail || typeof reason !== 'string' || reason.trim().length < 5 || reason.length > MAX_CERTIFY_REASON) {
      res.status(400).json({ error: 'validation_failed', message: `rail and a reason of 5 to ${MAX_CERTIFY_REASON} characters are required` });
      return;
    }
    const code = String(req.params.code);
    const currency = String(req.params.currency);
    call(providerClient, 'RunConformance', { provider_id: rail, scheme: code, currency }, res, (run) => {
      const checks: any[] = run.checks || [];
      const count = (outcome: string) => checks.filter((c) => c.outcome === outcome).length;
      const summary = `conformance: ${count('PASS')} passed, ${count('FAIL')} failed, ${count('MISSING')} missing, ${checks.filter((c) => c.recorded).length} recorded`;
      const msg = {
        code,
        currency,
        rail,
        capabilities: run.certified_capabilities || [],
        actor_id: String((req as any).user?.userId ?? ''),
        reason: `${reason.trim()} (${summary})`,
      };
      call(routingClient, 'RecordConformance', msg, res, (out) => {
        logger.info('Conformance run recorded', { scheme: code, currency, rail, summary, actor: msg.actor_id });
        sendMapped(res, () => {
          const scheme = toScheme(out);
          return {
            certified: Boolean(scheme.rails.find((r: any) => r.rail === rail)?.certifiedAt),
            summary,
            checks: checks.map((c) => ({ name: c.name, capability: c.capability, outcome: c.outcome, recorded: Boolean(c.recorded), detail: c.detail || null })),
            scheme,
          };
        });
      });
    });
  }

  /** GET /schemes/history?code=&limit= : newest first. */
  history(req: Request, res: Response) {
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || 50, 1), MAX_HISTORY);
    call(routingClient, 'ListSchemeChanges', { code: String(req.query.code || ''), limit }, res, (out) =>
      sendMapped(res, () => ({
        data: (out.changes || []).map((c: any) => ({
          id: c.id,
          before: c.before ? toScheme(c.before) : null,
          after: toScheme(c.after),
          actorId: c.actor_id,
          reason: c.reason,
          changedAt: c.changed_at,
        })),
      })),
    );
  }
}
