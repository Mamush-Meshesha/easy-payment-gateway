export const MIN_REASON = 5;
export const MAX_REASON = 500;
export const MAX_BPS = 10000;
export const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export const METHOD = /^[A-Z0-9_]{1,50}$/;

/** "2.9" → 290 basis points, exactly (no floating point); null if invalid. */
export function percentToBps(v: string): number | null {
  const m = /^\s*(\d{1,3})(?:\.(\d{0,2}))?\s*$/.exec(v);
  if (!m) return null;
  const bps = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return bps <= MAX_BPS ? bps : null;
}

export const bpsToPercent = (bps: number) => `${Math.floor(bps / 100)}.${String(bps % 100).padStart(2, '0')}`;

export const reasonValid = (r: string) => r.trim().length >= MIN_REASON;
