import { formatPercent, toMajorUnits } from '@/lib/format';
import type { CorridorKpis, KpiBaseline, KpiSample } from '@/services/api/adminApi';

const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** A duration in the two largest units that matter, e.g. "2 d 4 h", "45 min". */
export function formatDuration(seconds: number): string {
  if (seconds < MINUTE) return `${Math.round(seconds)} s`;
  if (seconds < HOUR) return `${Math.round(seconds / MINUTE)} min`;
  if (seconds < DAY) {
    const h = Math.floor(seconds / HOUR);
    const m = Math.round((seconds % HOUR) / MINUTE);
    return m ? `${h} h ${m} min` : `${h} h`;
  }
  const d = Math.floor(seconds / DAY);
  const h = Math.round((seconds % DAY) / HOUR);
  return h ? `${d} d ${h} h` : `${d} d`;
}

export const ppmToRatio = (ppm: number) => ppm / 1_000_000;
export const bpsToRatio = (bps: number) => bps / 10_000;

/** "0 – 20,000.00 ETB", "From 20,000.00 ETB", or "All amounts". */
export function formatBand(b: Pick<KpiBaseline, 'minAmount' | 'maxAmount'>, currency: string): string {
  if (!b.minAmount && !b.maxAmount) return 'All amounts';
  if (!b.maxAmount) return `From ${toMajorUnits(b.minAmount, currency)} ${currency}`;
  return `${toMajorUnits(b.minAmount, currency)} – ${toMajorUnits(b.maxAmount, currency)} ${currency}`;
}

/** Percentage text ("8.5") as basis points, exactly; null when not 0–100 with at most 2 decimals. */
export function percentToBps(text: string): number | null {
  const m = /^(\d{1,3})(?:\.(\d{1,2}))?$/.exec(text.trim());
  if (!m) return null;
  const bps = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return bps <= 10_000 ? bps : null;
}

function csvCell(v: string | number | null): string {
  if (v === null) return '';
  const s = String(v);
  return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

const minutes = (s: number | undefined) => (s === undefined ? null : Math.round(s / 60));
const pct = (ratio: number | undefined) => (ratio === undefined ? null : (ratio * 100).toFixed(2));

/** The comparison as CSV for the weekly pilot report: one row per corridor and per baseline. */
export function kpiCsv(data: CorridorKpis): string {
  const header = [
    'corridor', 'payer_currency', 'settlement_currency', 'band', 'current_route', 'baseline_source', 'baseline_measured_on',
    'baseline_settlement_minutes', 'baseline_cost_pct', 'payments_collected', 'settled_end_to_end',
    'settlement_median_minutes', 'settlement_p90_minutes', 'cost_measured_payments', 'cost_median_pct', 'cost_p90_pct',
    'cost_actual_payments', 'margin_payments', 'margin_total_minor', 'margin_pct',
    'environment', 'from', 'to',
  ];
  const row = (route: string, band: string, sample: KpiSample, c: CorridorKpis['corridors'][number]['corridor'], b?: KpiBaseline) => [
    `${c.srcCountry}-${c.dstCountry}`, c.srcCurrency, c.dstCurrency, band, route, b?.source ?? null, b?.measuredOn ?? null,
    b?.settlementTimeMinutes ?? null, b ? pct(bpsToRatio(b.totalCostBps)) : null, sample.payments, sample.paidOut,
    minutes(sample.settlementSeconds?.median), minutes(sample.settlementSeconds?.p90), sample.costKnown,
    pct(sample.costPpm ? ppmToRatio(sample.costPpm.median) : undefined), pct(sample.costPpm ? ppmToRatio(sample.costPpm.p90) : undefined),
    sample.costActual, sample.margin?.payments ?? 0, sample.margin?.total ?? null, pct(sample.margin ? ppmToRatio(sample.margin.ppm) : undefined),
    data.environment, data.from, data.to,
  ];
  const rows = data.corridors.flatMap(({ corridor, sample, baselines }) => [
    row('gateway', 'All amounts', sample, corridor),
    ...baselines.map(({ baseline, sample: s }) => row(baseline.routeName, formatBand(baseline, corridor.srcCurrency), s, corridor, baseline)),
  ]);
  return [header, ...rows].map((r) => r.map(csvCell).join(',')).join('\n') + '\n';
}

/** "−6.2 pts" / "+1.0 pts": the gateway's cost against the baseline, in percentage points. */
export function costDelta(gatewayPpm: number, baselineBps: number) {
  const points = (ppmToRatio(gatewayPpm) - bpsToRatio(baselineBps)) * 100;
  return { better: points < 0, text: `${points > 0 ? '+' : points < 0 ? '−' : ''}${Math.abs(points).toFixed(1)} pts` };
}

/** "−92%": the gateway's settlement time against the baseline. */
export function timeDelta(gatewaySeconds: number, baselineMinutes: number) {
  const ratio = gatewaySeconds / (baselineMinutes * 60) - 1;
  return { better: ratio < 0, text: `${ratio > 0 ? '+' : ratio < 0 ? '−' : ''}${formatPercent(Math.abs(ratio), 0)}` };
}
