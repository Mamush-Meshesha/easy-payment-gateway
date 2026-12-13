import { Request, Response } from 'express';
import { logger } from '../utils/logger';
import { routingClient } from '../services/network.clients';
import { call, minor, sendMapped } from './network.controller';

// Admin endpoints for the country registry (routing-service), which validates
// every change and records it with the admin and the reason.

const MAX_HISTORY = 200;
const TEXT_FIELDS = ['status', 'regulator', 'papssStatus', 'fxRegime', 'officialRateSource', 'fxNotes', 'repatriationRules', 'licenceRoute', 'licensee', 'dataResidency'] as const;
const LIST_FIELDS = ['currencies', 'languages', 'businessDays'] as const;

function toCountry(c: any) {
  return {
    iso2: c.iso2,
    iso3: c.iso3,
    name: c.name,
    phoneCode: c.phone_code,
    timezone: c.timezone,
    status: c.status,
    currencies: c.currencies || [],
    languages: c.languages || [],
    regulator: c.regulator,
    papssStatus: c.papss_status,
    fxRegime: c.fx_regime,
    officialRateSource: c.official_rate_source || '',
    fxNotes: c.fx_notes,
    repatriationRules: c.repatriation_rules,
    licenceRoute: c.licence_route,
    licensee: c.licensee,
    dataResidency: c.data_residency,
    businessDays: c.business_days || [],
    holidays: (c.holidays || []).map((h: any) => ({ date: h.date, name: h.name })),
    version: minor(c.version),
    updatedBy: c.updated_by || null,
    updatedAt: c.updated_at,
  };
}

const isTextList = (v: unknown): v is string[] => Array.isArray(v) && v.every((x) => typeof x === 'string');

const isHolidays = (v: unknown) => Array.isArray(v) && v.every((h) => typeof h?.date === 'string' && typeof h?.name === 'string');

export class CountriesController {
  /** GET /countries */
  list(_req: Request, res: Response) {
    call(routingClient, 'ListCountries', {}, res, (out) => sendMapped(res, () => ({ data: (out.countries || []).map(toCountry) })));
  }

  /**
   * PUT /countries/:iso2: every changeable field, the version that was read and a reason.
   * All fields are required: a missing one would otherwise be saved as empty.
   */
  update(req: Request, res: Response) {
    const b = req.body || {};
    const missing: string[] = [
      ...[...TEXT_FIELDS, 'reason'].filter((f) => typeof b[f] !== 'string'),
      ...LIST_FIELDS.filter((f) => !isTextList(b[f])),
      ...(isHolidays(b.holidays) ? [] : ['holidays']),
      ...(Number.isSafeInteger(b.version) ? [] : ['version']),
    ];
    if (missing.length) {
      res.status(400).json({ error: 'validation_failed', message: `missing or invalid: ${missing.join(', ')}` });
      return;
    }
    const msg = {
      country: {
        iso2: String(req.params.iso2),
        status: b.status,
        currencies: b.currencies,
        languages: b.languages,
        regulator: b.regulator,
        papss_status: b.papssStatus,
        fx_regime: b.fxRegime,
        official_rate_source: b.officialRateSource,
        fx_notes: b.fxNotes,
        repatriation_rules: b.repatriationRules,
        licence_route: b.licenceRoute,
        licensee: b.licensee,
        data_residency: b.dataResidency,
        business_days: b.businessDays,
        holidays: b.holidays.map((h: any) => ({ date: h.date, name: h.name })),
        version: String(b.version),
      },
      actor_id: String((req as any).user?.userId ?? ''),
      reason: b.reason,
    };
    call(routingClient, 'UpdateCountry', msg, res, (out) => {
      logger.info('Country changed', { country: out.iso2, status: out.status, actor: msg.actor_id });
      sendMapped(res, () => toCountry(out));
    });
  }

  /** GET /countries/history?country=&limit= : newest first. */
  history(req: Request, res: Response) {
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || 50, 1), MAX_HISTORY);
    call(routingClient, 'ListCountryChanges', { iso2: String(req.query.country || ''), limit }, res, (out) =>
      sendMapped(res, () => ({
        data: (out.changes || []).map((c: any) => ({
          id: c.id,
          country: c.iso2,
          before: toCountry(c.before),
          after: toCountry(c.after),
          actorId: c.actor_id,
          reason: c.reason,
          changedAt: c.changed_at,
        })),
      })),
    );
  }
}
