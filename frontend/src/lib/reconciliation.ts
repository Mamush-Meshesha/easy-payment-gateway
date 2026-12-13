import type { Tone } from './status';

/** Words for what reconciliation-service answers in codes. */

export const BREAK_KINDS: Record<string, { label: string; help: string }> = {
  MISSING_AT_PARTNER: { label: 'Missing at the partner', help: 'Ask the partner for it. It closes by itself when a later statement has it.' },
  UNKNOWN_HERE: { label: 'Unknown here', help: 'Money nobody here recorded: perhaps a payment we lost sight of, a charge, or our own transfer.' },
  AMOUNT_MISMATCH: { label: 'Other amount', help: 'Compare what the payer was asked for with what the partner booked.' },
  STATUS_MISMATCH: { label: 'Booked, but failed here', help: 'The payer may have paid for nothing. Check the payment before you decide.' },
  DUPLICATE: { label: 'Booked twice', help: 'Ask the partner to take it back, or give the money back to the payer.' },
  BALANCE: { label: 'Balances do not add up', help: 'Most often a statement in between is missing. Load it, and this closes by itself.' },
};
export const breakLabel = (kind: string) => BREAK_KINDS[kind]?.label ?? kind;

export const BREAK_STATUS: Record<string, { label: string; tone: Tone }> = {
  OPEN: { label: 'To explain', tone: 'warning' },
  PROPOSED: { label: 'Waits for a second person', tone: 'info' },
  RESOLVED: { label: 'Closed', tone: 'success' },
};

export const RESOLUTIONS = {
  ACCEPT: { label: 'Explained', effect: 'Nothing is booked: the partner puts it right, or there is a good reason. One person is enough.' },
  COST: { label: 'Book as our cost', effect: 'The difference is booked as a loss or a gain of ours. It takes two people: the second one decides the same.' },
  FLOAT: { label: 'Our own money', effect: 'We moved money of our own to or from this account, and it is booked so. It takes two people: the second one decides the same.' },
} as const;
export type Resolution = keyof typeof RESOLUTIONS;

export const resolutionLabel = (r: string) => (r === 'ARRIVED' ? 'Arrived later' : (RESOLUTIONS[r as Resolution]?.label ?? r));

const MOVEMENTS: Record<string, string> = { COLLECTION: 'Collection', PAYOUT: 'Payout', REFUND: 'Refund', RETURN: 'Return to the payer', TRANSFER: 'Transfer between banks' };
export const movementLabel = (kind: string | null) => (kind ? (MOVEMENTS[kind] ?? kind) : 'Unknown');

/** What the standard CSV has; a partner's own columns are a setting of the account. */
export const STATEMENT_COLUMNS = { required: ['reference', 'amount', 'date'], optional: ['direction', 'fee', 'currency', 'status', 'description'] };

export const STATEMENT_FILES = '.csv,.txt,.sta,.mt940,.940,.xml';

const DAY_MS = 86_400_000;

/** Whole UTC days as the API wants them: the end is not included. Nothing unless both are given. */
export function periodOf(first: string, last: string): { from?: string; to?: string } {
  if (!first || !last) return {};
  return { from: `${first}T00:00:00Z`, to: new Date(Date.parse(`${last}T00:00:00Z`) + DAY_MS).toISOString() };
}
