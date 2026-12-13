import { Request, Response } from 'express';
import * as grpc from '@grpc/grpc-js';
import { ApprovalError, decide, KINDS, listApprovals, requestApproval } from '../services/approvals';
import { paymentWriteClient } from '../services/network.clients';
import { logger } from '../utils/logger';
import { adminContext, HTTP_FOR_GRPC } from './network.controller';

const MAX_SHOWN = 100;
const MAX_NOTE = 500;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const userId = (req: Request) => String((req as any).user?.userId ?? '');

function fail(res: Response, err: any) {
  const status = err instanceof ApprovalError ? err.status : (HTTP_FOR_GRPC[err?.code] ?? 500);
  if (status >= 500) logger.error('Approval failed', { error: err?.details || err?.message });
  res.status(status).json({ error: status === 500 ? 'internal_error' : 'request_rejected', message: status === 500 ? 'Something went wrong.' : err.details || err.message });
}

/** Answers 202 with the stored request: nothing is done before another administrator approves it. */
export async function askSecond(req: Request, res: Response, kind: keyof typeof KINDS, environment: string | null, payload: object, id?: string) {
  if (id !== undefined && !UUID.test(id)) {
    res.status(400).json({ error: 'validation_failed', message: 'id must be a UUID' });
    return;
  }
  try {
    const a = await requestApproval(kind, environment, payload, userId(req), id);
    logger.info('Approval asked for', { id: a.id, kind, environment, actor: a.requestedBy });
    res.status(202).json({ approvalId: a.id, status: a.status });
  } catch (err) {
    fail(res, err);
  }
}

export class ApprovalsController {
  /** GET /approvals: what waits, oldest first, and the latest decisions. */
  async list(_req: Request, res: Response) {
    try {
      res.json(await listApprovals(MAX_SHOWN));
    } catch (err) {
      fail(res, err);
    }
  }

  /** POST /approvals/:id/decision { approve, note }: a rejection says why. */
  async decide(req: Request, res: Response) {
    const { approve, note = '' } = req.body || {};
    if (!UUID.test(String(req.params.id)) || typeof approve !== 'boolean' || typeof note !== 'string' || note.length > MAX_NOTE || (!approve && !note.trim())) {
      res.status(400).json({ error: 'validation_failed', message: `approve (true or false) is required, and a reason of up to ${MAX_NOTE} characters to reject` });
      return;
    }
    try {
      const a = await decide(String(req.params.id), userId(req), approve, note.trim(), (environment) => adminContext(req, environment));
      logger.info('Approval decided', { id: a.id, kind: a.kind, status: a.status, actor: userId(req) });
      res.json(a);
    } catch (err) {
      fail(res, err);
    }
  }

  /**
   * POST /returns/:paymentId { environment, action: RETRY | PAID, bankReference }:
   * a payer whose refund the provider refused. RETRY asks the provider again;
   * PAID closes it as paid back at a bank, which needs a second person in LIVE.
   */
  resolveReturn(req: Request, res: Response) {
    const { environment, action, bankReference } = req.body || {};
    const reference = typeof bankReference === 'string' ? bankReference.trim() : '';
    if ((environment !== 'TEST' && environment !== 'LIVE') || (action !== 'RETRY' && action !== 'PAID') || (action === 'PAID') !== (reference !== '') || reference.length > 100) {
      res.status(400).json({ error: 'validation_failed', message: 'environment, and action RETRY or PAID with the bank reference, are required' });
      return;
    }
    const msg = { payment_id: String(req.params.paymentId), action, bank_reference: reference };
    if (action === 'PAID' && environment === 'LIVE') {
      void askSecond(req, res, 'RETURN_PAID', environment, msg);
      return;
    }
    if (!paymentWriteClient) return fail(res, new ApprovalError(503, 'payment-service is not configured on this deployment'));
    paymentWriteClient.ResolveReturn(msg, adminContext(req, environment), (err: grpc.ServiceError | null, out: any) => {
      if (err) return fail(res, err);
      logger.info('Return resolved', { ...msg, actor: userId(req) });
      res.json({ settlementStatus: out.settlement_status });
    });
  }
}
