import { Request, Response } from 'express';
import { logger } from '../utils/logger';

// Admin risk rules: forwards to risk-service, whose HTTP API the public gateway
// does not route. Rules apply to the whole platform, so only admins reach this.
// The acting admin comes from the verified session, never from the body.

const ACTOR_HEADER = 'X-Actor-Id';
const UPSTREAM_TIMEOUT_MS = 10_000;

const baseUrl = () => process.env.RISK_SERVICE_URL?.replace(/\/+$/, '');
const actor = (req: Request): string => (req as any).user?.userId || (req as any).user?.id || '';

async function forward(req: Request, res: Response, path: string, init: RequestInit = {}) {
  const base = baseUrl();
  if (!base) {
    res.status(503).json({ error: 'service_unavailable', message: 'Risk rules are not configured on this deployment' });
    return;
  }
  const who = actor(req);
  if (!who) {
    res.status(401).json({ error: 'unauthorized', message: 'The signed-in admin could not be identified' });
    return;
  }
  try {
    const upstream = await fetch(`${base}/api/v1/risk${path}`, {
      ...init,
      headers: { ...(init.headers as Record<string, string>), [ACTOR_HEADER]: who },
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
    const body = await upstream.json().catch(() => ({}));
    if (upstream.status >= 500) {
      logger.error('Risk request failed', { path, status: upstream.status, error: body?.error });
      res.status(502).json({ error: 'upstream_error', message: 'Risk service failed' });
      return;
    }
    if (upstream.status >= 400) {
      res.status(upstream.status).json({ error: body?.error || 'request_rejected', message: body?.message || 'Request rejected' });
      return;
    }
    res.status(upstream.status).json(body);
  } catch (err: any) {
    logger.error('Risk service unreachable', { path, error: err.message });
    res.status(502).json({ error: 'upstream_error', message: 'Risk service is unreachable' });
  }
}

const json = (body: unknown): RequestInit => ({
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
});

export class RiskController {
  listRules(req: Request, res: Response) {
    return forward(req, res, '/rules');
  }

  /** Only the rule's own fields are sent on; risk-service validates them. */
  createRule(req: Request, res: Response) {
    const { name, priority, condition, action, stopProcessing } = req.body ?? {};
    return forward(req, res, '/rules', { method: 'POST', ...json({ name, priority, condition, action, stopProcessing }) });
  }

  setRuleActive(req: Request, res: Response) {
    const active = req.body?.active;
    if (typeof active !== 'boolean') {
      res.status(400).json({ error: 'invalid_request', message: 'active must be true or false' });
      return;
    }
    return forward(req, res, `/rules/${encodeURIComponent(String(req.params.id))}/active`, { method: 'PATCH', ...json({ active }) });
  }
}
