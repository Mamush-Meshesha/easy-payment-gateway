import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { complianceClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Screening lists, the cases people decide on, and the rules behind them.
// Validation and decisions live in compliance-service, which also keeps who did what.

const actorId = (req: Request) => String((req as any).user?.userId ?? '');
const isEnvironment = (v: unknown): v is string => v === 'TEST' || v === 'LIVE';
const isCount = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;
const isText = (v: unknown): v is string => typeof v === 'string' && Boolean(v.trim());
const refuse = (res: Response, message: string) => void res.status(400).json({ error: 'validation_failed', message });

const toMatch = (m: any) => ({ list: m.list_code, ref: m.ref, name: m.name, programme: m.programme || null, score: Number(m.score), birthYears: m.birth_years || [] });

const toList = (l: any) => ({
  code: l.code,
  name: l.name,
  kind: l.kind,
  format: l.format,
  url: l.url || null,
  countries: l.countries || [],
  maxAgeHours: Number(l.max_age_hours),
  threshold: Number(l.threshold),
  enabled: Boolean(l.enabled),
  version: minor(l.version),
  entries: Number(l.entries),
  checkedAt: l.checked_at || null,
  lastError: l.last_error || null,
  stale: Boolean(l.stale),
});

const toCase = (c: any) => ({
  id: c.id,
  environment: c.environment,
  kind: c.kind,
  subject: c.subject,
  paymentId: c.payment_id || null,
  merchantId: c.merchant_id || null,
  amount: minor(c.amount),
  currency: c.currency || null,
  held: Boolean(c.held),
  status: c.status,
  proposed: c.proposed || null,
  proposedBy: c.proposed_by || null,
  assigneeId: c.assignee_id || null,
  createdAt: c.created_at,
  closedAt: c.closed_at || null,
  summary: c.summary,
});

const toFullCase = (c: any) => ({
  ...toCase(c),
  needsSecond: Boolean(c.needs_second),
  person: c.person
    ? { name: c.person.name || null, birthDate: c.person.birth_date || null, address: c.person.address || null, idNumber: c.person.id_number || null, phone: c.person.phone || null }
    : null,
  matches: (c.matches || []).map(toMatch),
  rules: c.rules || [],
  events: (c.events || []).map((e: any) => ({ kind: e.kind, actorId: e.actor_id || null, text: e.text, at: e.at })),
});

const toRule = (r: any) => ({
  kind: r.kind,
  name: r.name,
  count: Number(r.count),
  windowMinutes: Number(r.window_minutes),
  withinPercent: Number(r.within_percent),
  roundTo: minor(r.round_to),
  score: Number(r.score),
  enabled: Boolean(r.enabled),
});
const toCountry = (r: any) => ({
  country: r.country,
  currency: r.currency,
  travelFrom: minor(r.travel_from),
  largeFrom: minor(r.large_from),
  secondFrom: minor(r.second_from),
  retentionDays: Number(r.retention_days),
});
const toTier = (t: any) => ({ country: t.country, tier: Number(t.tier), currency: t.currency, perPayment: minor(t.per_payment), perMonth: minor(t.per_month) });
const toFormat = (f: any) => ({
  country: f.country,
  kind: f.kind,
  delimiter: f.delimiter,
  dateFormat: f.date_format,
  columns: (f.columns || []).map((c: any) => ({ header: c.header, field: c.field, required: Boolean(c.required) })),
});

export class ComplianceController {
  /** GET /compliance/lists */
  listLists(_req: Request, res: Response) {
    call(complianceClient, 'ListLists', {}, res, (out) => sendMapped(res, () => ({ data: (out.lists || []).map(toList) })));
  }

  /** PUT /compliance/lists/:code  { name, kind, format, url?, countries?, maxAgeHours, threshold, enabled } */
  saveList(req: Request, res: Response) {
    const b = req.body || {};
    if (![b.name, b.kind, b.format].every(isText) || typeof b.enabled !== 'boolean') return refuse(res, 'name, kind, format and enabled are required');
    if (![b.maxAgeHours, b.threshold].every(isCount)) return refuse(res, 'maxAgeHours and threshold must be whole numbers');
    const countries = b.countries ?? [];
    if (!Array.isArray(countries) || !countries.every(isText)) return refuse(res, 'countries must be a list of two-letter codes');
    const msg = {
      code: String(req.params.code), name: b.name, kind: b.kind, format: b.format, url: String(b.url ?? ''), countries,
      max_age_hours: b.maxAgeHours, threshold: b.threshold, enabled: b.enabled, actor_id: actorId(req),
    };
    call(complianceClient, 'SaveList', msg, res, (out) => sendMapped(res, () => toList(out)));
  }

  /** POST /compliance/lists/:code/refresh[?acceptSmaller=true]: from its publisher, or from the text/plain body. */
  refreshList(req: Request, res: Response) {
    const content = typeof req.body === 'string' ? req.body : '';
    const msg = { code: String(req.params.code), content, accept_smaller: req.query.acceptSmaller === 'true', actor_id: actorId(req) };
    call(complianceClient, 'RefreshList', msg, res, (out) => {
      logger.info('Screening list read', { code: out.code, entries: out.entries, uploaded: Boolean(content), actor: msg.actor_id });
      sendMapped(res, () => toList(out));
    });
  }

  /** POST /compliance/search  { name, birthDate? }: a body, because names do not belong in access logs. */
  search(req: Request, res: Response) {
    const { name, birthDate } = req.body || {};
    if (!isText(name)) return refuse(res, 'name is required');
    call(complianceClient, 'SearchName', { name, birth_date: String(birthDate ?? '') }, res, (out) => sendMapped(res, () => ({ data: (out.matches || []).map(toMatch) })));
  }

  /** GET /compliance/cases?environment=[&status=WAITING][&assigneeId=][&limit=][&offset=] */
  listCases(req: Request, res: Response) {
    const { environment, status, assigneeId } = req.query;
    if (!isEnvironment(environment)) return refuse(res, 'environment must be TEST or LIVE');
    const [limit, offset] = [Number(req.query.limit ?? 25), Number(req.query.offset ?? 0)];
    if (!isCount(limit) || !isCount(offset)) return refuse(res, 'limit and offset must be whole numbers');
    const msg = { environment, status: String(status ?? ''), assignee_id: String(assigneeId ?? ''), limit, offset };
    call(complianceClient, 'ListCases', msg, res, (out) => sendMapped(res, () => ({ data: (out.cases || []).map(toCase), total: Number(out.total) })));
  }

  private oneCase(method: string, msg: object, res: Response) {
    call(complianceClient, method, msg, res, (out) => sendMapped(res, () => toFullCase(out)));
  }

  /** GET /compliance/cases/:id: with the personal data; who looked is kept. */
  getCase(req: Request, res: Response) {
    this.oneCase('GetCase', { id: String(req.params.id), actor_id: actorId(req) }, res);
  }

  /** PUT /compliance/cases/:id/assignee  { assigneeId }: "" = nobody */
  assignCase(req: Request, res: Response) {
    const { assigneeId } = req.body || {};
    if (typeof assigneeId !== 'string') return refuse(res, 'assigneeId is required');
    this.oneCase('AssignCase', { id: String(req.params.id), assignee_id: assigneeId, actor_id: actorId(req) }, res);
  }

  /** POST /compliance/cases/:id/notes  { text } */
  addNote(req: Request, res: Response) {
    const { text } = req.body || {};
    if (!isText(text)) return refuse(res, 'text is required');
    this.oneCase('AddCaseNote', { id: String(req.params.id), text, actor_id: actorId(req) }, res);
  }

  /** POST /compliance/cases/:id/decision  { decision: RELEASE | REJECT | REPORT, reason } */
  decide(req: Request, res: Response) {
    const { decision, reason } = req.body || {};
    if (!['RELEASE', 'REJECT', 'REPORT'].includes(decision) || !isText(reason)) return refuse(res, 'decision (RELEASE, REJECT or REPORT) and a reason are required');
    this.oneCase('DecideCase', { id: String(req.params.id), decision, reason, actor_id: actorId(req) }, res);
  }

  /** GET /compliance/policy: rules, what countries ask for, limits per tier and report formats. */
  policy(_req: Request, res: Response) {
    call(complianceClient, 'GetPolicy', {}, res, (out) =>
      sendMapped(res, () => ({
        rules: (out.rules || []).map(toRule),
        countries: (out.countries || []).map(toCountry),
        tiers: (out.tiers || []).map(toTier),
        formats: (out.formats || []).map(toFormat),
        alertScore: Number(out.alert_score),
        holdScore: Number(out.hold_score),
        reportFields: out.report_fields || {},
      })),
    );
  }

  /** PUT /compliance/rules/:kind  { name, count, windowMinutes, withinPercent, roundTo, score, enabled } */
  saveRule(req: Request, res: Response) {
    const b = req.body || {};
    const numbers = [b.count, b.windowMinutes, b.withinPercent, b.roundTo, b.score];
    if (!isText(b.name) || typeof b.enabled !== 'boolean' || !numbers.every(isCount)) return refuse(res, 'name, enabled, and whole numbers for the rest are required');
    const msg = {
      kind: String(req.params.kind), name: b.name, count: b.count, window_minutes: b.windowMinutes, within_percent: b.withinPercent,
      round_to: String(b.roundTo), score: b.score, enabled: b.enabled, actor_id: actorId(req),
    };
    call(complianceClient, 'SaveRule', msg, res, (out) => sendMapped(res, () => toRule(out)));
  }

  /** PUT /compliance/countries/:country  { currency, travelFrom, largeFrom, secondFrom, retentionDays } in minor units. */
  saveCountry(req: Request, res: Response) {
    const b = req.body || {};
    if (!isText(b.currency) || ![b.travelFrom, b.largeFrom, b.secondFrom, b.retentionDays].every(isCount)) return refuse(res, 'currency, and whole numbers for the rest are required');
    const msg = {
      country: String(req.params.country), currency: b.currency, travel_from: String(b.travelFrom), large_from: String(b.largeFrom),
      second_from: String(b.secondFrom), retention_days: b.retentionDays, actor_id: actorId(req),
    };
    call(complianceClient, 'SaveCountryRule', msg, res, (out) => sendMapped(res, () => toCountry(out)));
  }

  /** PUT /compliance/limits  { country, tier, currency, perPayment, perMonth } in minor units. */
  saveLimit(req: Request, res: Response) {
    const b = req.body || {};
    if (![b.country, b.currency].every(isText) || ![b.tier, b.perPayment, b.perMonth].every(isCount)) return refuse(res, 'country, tier, currency, perPayment and perMonth are required');
    const msg = { country: b.country, tier: b.tier, currency: b.currency, per_payment: String(b.perPayment), per_month: String(b.perMonth), actor_id: actorId(req) };
    call(complianceClient, 'SaveTierLimit', msg, res, (out) => sendMapped(res, () => toTier(out)));
  }

  /** PUT /compliance/formats  { country, kind, delimiter, dateFormat, columns: [{ header, field, required }] } */
  saveFormat(req: Request, res: Response) {
    const b = req.body || {};
    if (![b.country, b.kind, b.delimiter, b.dateFormat].every((v) => typeof v === 'string' && v)) return refuse(res, 'country, kind, delimiter and dateFormat are required');
    if (!Array.isArray(b.columns) || !b.columns.every((c: any) => isText(c?.header) && isText(c?.field))) return refuse(res, 'columns need a header and a field');
    const columns = b.columns.map((c: any) => ({ header: c.header, field: c.field, required: c.required === true }));
    const msg = { country: b.country, kind: b.kind, delimiter: b.delimiter, date_format: b.dateFormat, columns, actor_id: actorId(req) };
    call(complianceClient, 'SaveReportFormat', msg, res, (out) => sendMapped(res, () => toFormat(out)));
  }

  /** POST /compliance/reports  { environment, country, kind, from, to }: the file, or why it cannot be made yet. */
  exportReport(req: Request, res: Response) {
    const b = req.body || {};
    if (!isEnvironment(b.environment) || ![b.country, b.kind, b.from, b.to].every(isText)) return refuse(res, 'environment, country, kind, from and to are required');
    const msg = { environment: b.environment, country: b.country, kind: b.kind, from: b.from, to: b.to, actor_id: actorId(req) };
    call(complianceClient, 'ExportReport', msg, res, (out) => {
      logger.info('Compliance report exported', { ...msg, rows: out.rows, problems: out.problems?.length });
      sendMapped(res, () => ({ fileName: out.file_name, content: out.content, rows: Number(out.rows), problems: out.problems || [] }));
    });
  }
}
