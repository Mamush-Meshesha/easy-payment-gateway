/** Date ranges for dashboards. Days are UTC, matching payment-service's daily buckets. */

export const RANGE_OPTIONS = [
  { value: '7d', label: 'Last 7 days', days: 7 },
  { value: '30d', label: 'Last 30 days', days: 30 },
  { value: '90d', label: 'Last 90 days', days: 90 },
] as const;

export type RangeValue = (typeof RANGE_OPTIONS)[number]['value'];
export const DEFAULT_RANGE: RangeValue = '30d';

const DAY_MS = 86_400_000;

function utcMidnight(d: Date): Date {
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()));
}

export interface DateRange {
  from: Date; // inclusive
  to: Date; // exclusive
  days: number;
}

/** The last `days` UTC days including today, and the same-length period before it. */
export function rangeFor(value: string, now: Date = new Date()): { current: DateRange; previous: DateRange } {
  const days = RANGE_OPTIONS.find((r) => r.value === value)?.days ?? RANGE_OPTIONS[1].days;
  const to = new Date(utcMidnight(now).getTime() + DAY_MS);
  const from = new Date(to.getTime() - days * DAY_MS);
  return {
    current: { from, to, days },
    previous: { from: new Date(from.getTime() - days * DAY_MS), to: from, days },
  };
}

/** Every UTC day in the range as YYYY-MM-DD, for filling gaps in a series. */
export function daysIn(range: DateRange): string[] {
  return Array.from({ length: range.days }, (_, i) => new Date(range.from.getTime() + i * DAY_MS).toISOString().slice(0, 10));
}

/** Relative change, or null when there is nothing to compare with. */
export function change(current: number, previous: number): number | null {
  return previous > 0 ? (current - previous) / previous : null;
}
