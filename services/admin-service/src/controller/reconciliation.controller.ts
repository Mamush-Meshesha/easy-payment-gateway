import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { reconciliationClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Our accounts at partners, their statements, the differences and the daily proof.
// Validation and decisions live in reconciliation-service, which also keeps who did what.

const DECISIONS = ['ACCEPT', 'COST', 'FLOAT'];
const actorId = (req: Request) => String((req as any).user?.userId ?? '');
const isEnvironment = (v: unknown): v is string => v === 'TEST' || v === 'LIVE';
const isCount = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;
const isText = (v: unknown): v is string => typeof v === 'string' && Boolean(v.trim());
const text = (v: unknown) => (typeof v === 'string' ? v : '');
const refuse = (res: Response, message: string) => void res.status(400).json({ error: 'validation_failed', message });

const toKey = (k: any) => ({ environment: k.environment, partner: k.partner, currency: k.currency });

const toAccount = (a: any) => ({
  ...toKey(a.key),
  format: a.format || null,
  lateAfterHours: Number(a.late_after_hours),
  pull: Boolean(a.pull),
  startsAt: a.starts_at || null,
  coveredTo: a.covered_to || null,
  statementBalance: a.balance_given ? minor(a.statement_balance) : null,
  bookBalance: minor(a.book_balance),
  ledgerBalance: a.ledger_known ? minor(a.ledger_balance) : null,
  openBreaks: Number(a.open_breaks),
  waiting: Number(a.waiting),
  oldestWaiting: a.oldest_waiting || null,
  problem: a.problem || null,
});

const toStatement = (s: any) => ({
  id: s.id,
  ...toKey(s.key),
  source: s.source,
  fileName: s.file_name || null,
  from: s.from,
  to: s.to,
  lines: Number(s.lines),
  matched: Number(s.matched),
  breaks: Number(s.breaks),
  closingBalance: s.closing_given ? minor(s.closing_balance) : null,
  difference: minor(s.difference),
  actorId: s.actor_id || null,
  createdAt: s.created_at,
});

const toBreak = (b: any) => ({
  id: b.id,
  ...toKey(b.key),
  kind: b.kind,
  status: b.status,
  movementKind: b.movement_kind || null,
  paymentId: b.payment_id || null,
  reference: b.reference || null,
  out: Boolean(b.out),
  ourAmount: minor(b.our_amount),
  theirAmount: minor(b.their_amount),
  summary: b.summary,
  assigneeId: b.assignee_id || null,
  proposal: b.proposal || null,
  proposedBy: b.proposed_by || null,
  resolution: b.resolution || null,
  resolvedBy: b.resolved_by || null,
  occurredAt: b.occurred_at,
  createdAt: b.created_at,
  closedAt: b.closed_at || null,
});

const toFullBreak = (b: any) => ({
  ...toBreak(b),
  decisions: b.decisions || [],
  events: (b.events || []).map((e: any) => ({ kind: e.kind, actorId: e.actor_id || null, text: e.text, at: e.at })),
});

const toRow = (r: any) => ({
  day: r.day,
  corridorId: r.corridor_id || null,
  payments: Number(r.payments),
  reconciled: Number(r.reconciled),
  clean: Number(r.clean),
  broken: Number(r.broken),
  waiting: Number(r.waiting),
});

/** The account named in a query or a body; nothing when it is not complete. */
function keyOf(from: any, res: Response) {
  const { environment, partner, currency } = from || {};
  if (isEnvironment(environment) && isText(partner) && isText(currency)) return { environment, partner, currency };
  refuse(res, 'environment (TEST or LIVE), partner and currency are required');
  return null;
}

export class ReconciliationController {
  /** GET /reconciliation/accounts?environment= */
  listAccounts(req: Request, res: Response) {
    const { environment } = req.query;
    if (!isEnvironment(environment)) return refuse(res, 'environment must be TEST or LIVE');
    call(reconciliationClient, 'ListAccounts', { environment }, res, (out) => sendMapped(res, () => ({ data: (out.accounts || []).map(toAccount) })));
  }

  /** PUT /reconciliation/accounts  { environment, partner, currency, format?, lateAfterHours, pull } */
  saveAccount(req: Request, res: Response) {
    const b = req.body || {};
    const key = keyOf(b, res);
    if (!key) return;
    if (!isCount(b.lateAfterHours) || typeof b.pull !== 'boolean') return refuse(res, 'lateAfterHours (a whole number) and pull are required');
    const msg = { key, format: text(b.format), late_after_hours: b.lateAfterHours, pull: b.pull, actor_id: actorId(req) };
    call(reconciliationClient, 'SaveAccount', msg, res, (out) => sendMapped(res, () => toAccount(out)));
  }

  /** GET /reconciliation/statements?environment=[&partner=][&currency=][&limit=] */
  listStatements(req: Request, res: Response) {
    const { environment, partner, currency } = req.query;
    if (!isEnvironment(environment)) return refuse(res, 'environment must be TEST or LIVE');
    const limit = Number(req.query.limit ?? 50);
    if (!isCount(limit)) return refuse(res, 'limit must be a whole number');
    call(reconciliationClient, 'ListStatements', { environment, partner: text(partner), currency: text(currency), limit }, res, (out) =>
      sendMapped(res, () => ({ data: (out.statements || []).map(toStatement) }))
    );
  }

  private oneStatement(method: string, msg: any, res: Response) {
    call(reconciliationClient, method, msg, res, (out) => {
      logger.info('Statement reconciled', { ...msg.key, source: out.source, lines: out.lines, matched: out.matched, actor: msg.actor_id });
      sendMapped(res, () => toStatement(out));
    });
  }

  /**
   * POST /reconciliation/statements?environment=&partner=&currency=[&fileName=][&from=&to=][&openingBalance=][&closingBalance=]
   * The body is the file itself, as application/octet-stream.
   */
  uploadStatement(req: Request, res: Response) {
    const key = keyOf(req.query, res);
    if (!key) return;
    if (!Buffer.isBuffer(req.body) || req.body.length === 0) return refuse(res, 'send the file as application/octet-stream');
    const q = req.query;
    this.oneStatement('LoadStatement', {
      key, file_name: text(q.fileName), content: req.body, from: text(q.from), to: text(q.to),
      opening_balance: text(q.openingBalance), closing_balance: text(q.closingBalance), actor_id: actorId(req),
    }, res);
  }

  /** POST /reconciliation/statements/fetch  { environment, partner, currency }: from the partner's API. */
  fetchStatement(req: Request, res: Response) {
    const key = keyOf(req.body, res);
    if (key) this.oneStatement('FetchStatement', { key, actor_id: actorId(req) }, res);
  }

  /** GET /reconciliation/breaks?environment=[&status=WAITING][&kind=][&partner=][&limit=][&offset=] */
  listBreaks(req: Request, res: Response) {
    const { environment, status, kind, partner } = req.query;
    if (!isEnvironment(environment)) return refuse(res, 'environment must be TEST or LIVE');
    const [limit, offset] = [Number(req.query.limit ?? 25), Number(req.query.offset ?? 0)];
    if (!isCount(limit) || !isCount(offset)) return refuse(res, 'limit and offset must be whole numbers');
    const msg = { environment, status: text(status), kind: text(kind), partner: text(partner), limit, offset };
    call(reconciliationClient, 'ListBreaks', msg, res, (out) => sendMapped(res, () => ({ data: (out.breaks || []).map(toBreak), total: Number(out.total) })));
  }

  private oneBreak(method: string, msg: object, res: Response) {
    call(reconciliationClient, method, msg, res, (out) => sendMapped(res, () => toFullBreak(out)));
  }

  /** GET /reconciliation/breaks/:id */
  getBreak(req: Request, res: Response) {
    this.oneBreak('GetBreak', { id: String(req.params.id) }, res);
  }

  /** PUT /reconciliation/breaks/:id/assignee  { assigneeId }: "" = nobody */
  assignBreak(req: Request, res: Response) {
    const { assigneeId } = req.body || {};
    if (typeof assigneeId !== 'string') return refuse(res, 'assigneeId is required');
    this.oneBreak('AssignBreak', { id: String(req.params.id), assignee_id: assigneeId, actor_id: actorId(req) }, res);
  }

  /** POST /reconciliation/breaks/:id/notes  { text } */
  addNote(req: Request, res: Response) {
    if (!isText(req.body?.text)) return refuse(res, 'text is required');
    this.oneBreak('AddBreakNote', { id: String(req.params.id), text: req.body.text, actor_id: actorId(req) }, res);
  }

  /** POST /reconciliation/breaks/:id/decision  { decision: ACCEPT | COST | FLOAT, reason } */
  decide(req: Request, res: Response) {
    const { decision, reason } = req.body || {};
    if (!DECISIONS.includes(decision) || !isText(reason)) return refuse(res, 'decision (ACCEPT, COST or FLOAT) and reason are required');
    logger.info('Break decision', { id: req.params.id, decision, actor: actorId(req) });
    this.oneBreak('DecideBreak', { id: String(req.params.id), decision, reason, actor_id: actorId(req) }, res);
  }

  /** GET /reconciliation/proof?environment=&from=&to=: payments by the day they were collected, and corridor. */
  proof(req: Request, res: Response) {
    const { environment, from, to } = req.query;
    if (!isEnvironment(environment) || !isText(from) || !isText(to)) return refuse(res, 'environment, from and to are required');
    call(reconciliationClient, 'GetProof', { environment, from, to }, res, (out) => sendMapped(res, () => ({ data: (out.rows || []).map(toRow) })));
  }
}
