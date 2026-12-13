/**
 * Display formatting. Amounts from the API are integer minor units; the number
 * of decimals per currency mirrors packages/go-money (ISO 4217 exponents).
 * An unknown currency is never scaled by a guessed exponent.
 */

const EXPONENTS: Record<string, number> = {
  // East Africa / Horn
  ETB: 2, KES: 2, UGX: 0, TZS: 2, RWF: 0, BIF: 0, DJF: 0, SOS: 2, SDG: 2, SSP: 2, ERN: 2,
  // West & Central Africa
  NGN: 2, GHS: 2, XOF: 0, XAF: 0, GNF: 0, SLE: 2, LRD: 2, GMD: 2, CDF: 2,
  CVE: 2, MRU: 2, STN: 2,
  // Southern & North Africa
  ZAR: 2, ZMW: 2, MWK: 2, MZN: 2, BWP: 2, NAD: 2, AOA: 2, KMF: 0, MGA: 2,
  SZL: 2, LSL: 2, MUR: 2, SCR: 2, ZWG: 2,
  EGP: 2, MAD: 2, TND: 3, DZD: 2, LYD: 3,
  // International
  USD: 2, EUR: 2, GBP: 2, CNY: 2, AED: 2, SAR: 2, INR: 2, JPY: 0,
};

export const SUPPORTED_CURRENCIES = Object.keys(EXPONENTS);

/** Decimal places of a currency, or undefined when it is not supported. */
export function currencyExponent(code: string): number | undefined {
  return EXPONENTS[code?.trim().toUpperCase()];
}

let chosenLocale = '';

/** For pages with a language of their own; without it the browser's locale is used. */
export function setFormatLocale(locale: string) {
  chosenLocale = locale;
}

const locale = () => chosenLocale || (typeof navigator !== 'undefined' && navigator.language) || 'en-US';

/** 2550 ETB → "ETB 25.50" (locale-formatted). `compact` gives "ETB 1.2M". */
export function formatMoney(minor: number | null | undefined, currency: string, opts: { compact?: boolean } = {}): string {
  if (minor === null || minor === undefined || Number.isNaN(minor)) return '—';
  const code = currency?.trim().toUpperCase();
  const exp = currencyExponent(code);
  if (exp === undefined) return `${minor} ${code || '???'} (minor units)`;

  return new Intl.NumberFormat(locale(), {
    style: 'currency',
    currency: code,
    currencyDisplay: 'code',
    notation: opts.compact ? 'compact' : 'standard',
    minimumFractionDigits: opts.compact ? 0 : exp,
    maximumFractionDigits: opts.compact ? 1 : exp,
  }).format(minor / 10 ** exp);
}

/**
 * Parses a typed major amount ("25.50") into minor units (2550) without
 * floating-point arithmetic. Returns null for invalid input or too many decimals.
 */
export function toMinorUnits(major: string, currency: string): number | null {
  const exp = currencyExponent(currency);
  const m = /^\s*(-)?(\d+)(?:\.(\d*))?\s*$/.exec(major);
  if (exp === undefined || !m) return null;
  const [, sign, whole, frac = ''] = m;
  if (frac.length > exp) return null;
  const minor = Number(whole + frac.padEnd(exp, '0'));
  if (!Number.isSafeInteger(minor)) return null;
  return sign ? -minor : minor;
}

/** The inverse of toMinorUnits, exact (no floating point): 150050 ETB → "1500.5". */
export function toMajorUnits(minor: number, currency: string): string {
  const exp = currencyExponent(currency) ?? 0;
  const digits = String(Math.abs(minor)).padStart(exp + 1, '0');
  const whole = digits.slice(0, digits.length - exp);
  const frac = exp ? digits.slice(-exp).replace(/0+$/, '') : '';
  return `${minor < 0 ? '-' : ''}${whole}${frac ? `.${frac}` : ''}`;
}

export function formatNumber(n: number | null | undefined, opts: Intl.NumberFormatOptions = {}): string {
  if (n === null || n === undefined || Number.isNaN(n)) return '—';
  return new Intl.NumberFormat(locale(), opts).format(n);
}

/** 0.0731 → "7.3%". */
export function formatPercent(ratio: number | null | undefined, digits = 1): string {
  return formatNumber(ratio, { style: 'percent', maximumFractionDigits: digits });
}

function toDate(v: string | number | Date | null | undefined): Date | null {
  if (v === null || v === undefined || v === '') return null;
  const d = v instanceof Date ? v : new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** "10 Dec 2026, 14:05" in the viewer's locale and time zone. */
export function formatDateTime(v: string | number | Date | null | undefined): string {
  const d = toDate(v);
  return d ? new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }).format(d) : '—';
}

export function formatDate(v: string | number | Date | null | undefined): string {
  const d = toDate(v);
  return d ? new Intl.DateTimeFormat(locale(), { dateStyle: 'medium' }).format(d) : '—';
}

const RELATIVE_STEPS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000], ['month', 2_592_000], ['week', 604_800], ['day', 86_400],
  ['hour', 3_600], ['minute', 60], ['second', 1],
];

/** "3 minutes ago", "in 2 days". */
export function formatRelative(v: string | number | Date | null | undefined, now: Date = new Date()): string {
  const d = toDate(v);
  if (!d) return '—';
  const secs = (d.getTime() - now.getTime()) / 1000;
  const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' });
  for (const [unit, size] of RELATIVE_STEPS) {
    if (Math.abs(secs) >= size || unit === 'second') return rtf.format(Math.round(secs / size), unit);
  }
  return '—';
}

/** Six significant digits are enough to check a price by. */
export function shortRate(rate: string): string {
  const n = Number(rate);
  return Number.isFinite(n) ? String(Number(n.toPrecision(6))) : rate;
}

/** How long something took, in its two largest units: "2 h 5 min". */
export function formatDuration(from: string, to: string): string {
  const seconds = Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000));
  if (!Number.isFinite(seconds)) return '';
  const parts: [number, string][] = [
    [Math.floor(seconds / 86_400), 'd'],
    [Math.floor(seconds / 3600) % 24, 'h'],
    [Math.floor(seconds / 60) % 60, 'min'],
    [seconds % 60, 's'],
  ];
  const first = parts.findIndex(([n]) => n > 0);
  if (first < 0) return 'under 1 s';
  return parts
    .slice(first, first + 2)
    .filter(([n]) => n > 0)
    .map(([n, unit]) => `${n} ${unit}`)
    .join(' ');
}
