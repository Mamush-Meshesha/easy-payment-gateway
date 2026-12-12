// Corridor KPIs: median and p90 settlement time and all-in cost of the gateway's
// payments, next to the baselines measured for the current route.

export interface MeasuredPayment {
  corridorId: string;
  amount: number;
  costKnown: boolean;
  costPpm: number;
  paidOut: boolean;
  settlementSeconds: number;
}

export interface Baseline {
  id: string;
  corridorId: string;
  minAmount: number;
  maxAmount: number; // exclusive; 0 = none
  [key: string]: unknown;
}

export interface Spread {
  median: number;
  p90: number;
}

export interface Sample {
  /** Collected payments. */
  payments: number;
  /** Paid out to the merchant: settled end to end. */
  paidOut: number;
  /** Payments whose all-in cost could be measured exactly. */
  costKnown: number;
  settlementSeconds: Spread | null;
  costPpm: Spread | null;
}

/** Nearest-rank percentile of ascending values; p in (0, 1]. */
export function percentile(sorted: number[], p: number): number {
  return sorted[Math.max(0, Math.ceil(p * sorted.length) - 1)];
}

function spread(values: number[]): Spread | null {
  if (!values.length) return null;
  const sorted = [...values].sort((a, b) => a - b);
  return { median: percentile(sorted, 0.5), p90: percentile(sorted, 0.9) };
}

export function sample(payments: MeasuredPayment[]): Sample {
  const paid = payments.filter((p) => p.paidOut);
  const costed = payments.filter((p) => p.costKnown);
  return {
    payments: payments.length,
    paidOut: paid.length,
    costKnown: costed.length,
    settlementSeconds: spread(paid.map((p) => p.settlementSeconds)),
    costPpm: spread(costed.map((p) => p.costPpm)),
  };
}

const inBand = (b: Baseline) => (p: MeasuredPayment) => p.amount >= b.minAmount && (b.maxAmount === 0 || p.amount < b.maxAmount);

/** One row per corridor, each baseline with the gateway's sample in its amount band. */
export function summarize<C extends { id: string }>(corridors: C[], baselines: Baseline[], payments: MeasuredPayment[]) {
  const known = new Set(corridors.map((c) => c.id));
  return {
    corridors: corridors.map((corridor) => {
      const own = payments.filter((p) => p.corridorId === corridor.id);
      return {
        corridor,
        sample: sample(own),
        baselines: baselines.filter((b) => b.corridorId === corridor.id).map((baseline) => ({ baseline, sample: sample(own.filter(inBand(baseline))) })),
      };
    }),
    /** Payments on a corridor that no longer exists: counted, never dropped silently. */
    unknownCorridorPayments: payments.filter((p) => !known.has(p.corridorId)).length,
  };
}
