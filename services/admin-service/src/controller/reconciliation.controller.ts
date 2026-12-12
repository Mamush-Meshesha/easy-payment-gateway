import { Request, Response } from 'express';
import { logger } from '../utils/logger';

// Admin reconciliation: forwards to reconciliation-service, which the public
// gateway does not route to. The resolving admin comes from the verified session.

const ACTOR_HEADER = 'X-Actor-Id';
const UPSTREAM_TIMEOUT_MS = 60_000;
const PASSED_QUERY = ['limit', 'offset', 'status'];

const baseUrl = () => process.env.RECONCILIATION_SERVICE_URL?.replace(/\/+$/, '');
const actor = (req: Request): string => (req as any).user?.userId || (req as any).user?.id || '';

function query(req: Request): string {
  const q = new URLSearchParams();
  for (const k of PASSED_QUERY) {
    const v = req.query[k];
    if (typeof v === 'string') q.set(k, v);
  }
  const s = q.toString();
  return s ? `?${s}` : '';
}

async function forward(req: Request, res: Response, path: string, init: RequestInit & { duplex?: 'half' } = {}) {
  const base = baseUrl();
  if (!base) {
    res.status(503).json({ error: 'service_unavailable', message: 'Reconciliation is not configured on this deployment' });
    return;
  }
  const who = actor(req);
  if (!who) {
    res.status(401).json({ error: 'unauthorized', message: 'The signed-in admin could not be identified' });
    return;
  }
  try {
    const upstream = await fetch(`${base}/api/v1/reconciliation${path}`, {
      ...init,
      headers: { ...(init.headers as Record<string, string>), [ACTOR_HEADER]: who },
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
    const body = await upstream.json().catch(() => ({}));
    if (upstream.status >= 500) {
      logger.error('Reconciliation request failed', { path, status: upstream.status, error: body?.error });
      res.status(502).json({ error: 'upstream_error', message: body?.error || 'Reconciliation failed' });
      return;
    }
    if (upstream.status >= 400) {
      res.status(upstream.status).json({ error: 'request_rejected', message: body?.error || 'Request rejected' });
      return;
    }
    res.status(upstream.status).json(body);
  } catch (err: any) {
    logger.error('Reconciliation service unreachable', { path, error: err.message });
    res.status(502).json({ error: 'upstream_error', message: 'Reconciliation service is unreachable' });
  }
}

export class ReconciliationController {
  listJobs(req: Request, res: Response) {
    return forward(req, res, `/jobs${query(req)}`);
  }

  getJob(req: Request, res: Response) {
    return forward(req, res, `/jobs/${encodeURIComponent(String(req.params.id))}`);
  }

  listExceptions(req: Request, res: Response) {
    return forward(req, res, `/jobs/${encodeURIComponent(String(req.params.id))}/exceptions${query(req)}`);
  }

  /** Streams the multipart statement (provider_id + file) through unparsed. */
  uploadStatement(req: Request, res: Response) {
    const type = req.headers['content-type'] || '';
    if (!type.startsWith('multipart/form-data')) {
      res.status(400).json({ error: 'invalid_request', message: 'Send the statement as multipart/form-data' });
      return;
    }
    return forward(req, res, '/statements/upload', {
      method: 'POST',
      headers: { 'Content-Type': type },
      body: req as any,
      duplex: 'half',
    });
  }

  resolveException(req: Request, res: Response) {
    const { reason, reference } = req.body ?? {};
    return forward(req, res, `/exceptions/${encodeURIComponent(String(req.params.id))}/resolve`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ reason, reference }),
    });
  }
}
