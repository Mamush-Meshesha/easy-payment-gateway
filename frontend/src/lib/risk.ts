import { formatMoney } from './format';

/** risk-service rule shapes. Limits mirror services/risk-service/internal/domain/rule_validation.go. */
export type RiskAction = 'ALLOW' | 'FLAG' | 'REVIEW' | 'BLOCK';

export interface RuleCondition {
  field?: string;
  operator: string;
  value?: unknown;
  conditions?: RuleCondition[];
}

export const RULE_LIMITS = { nameMin: 2, nameMax: 100, priorityMax: 1000, conditionsMax: 10, listMax: 100 };

export const RISK_ACTIONS: { value: RiskAction; label: string; past: string; help: string }[] = [
  { value: 'BLOCK', label: 'Block', past: 'Blocked', help: 'The payment is refused.' },
  { value: 'REVIEW', label: 'Review', past: 'Sent to review', help: 'The payment waits for a manual review.' },
  { value: 'FLAG', label: 'Flag', past: 'Flagged', help: 'The payment goes ahead and is marked for attention.' },
  { value: 'ALLOW', label: 'Allow', past: 'Allowed', help: 'The payment goes ahead; later rules can still act if this one does not stop them.' },
];

/** Fields a rule may test. Amounts are compared per currency, so an amount always comes with one. */
export const RULE_FIELDS = [
  { value: 'amount', label: 'Amount', kind: 'amount' },
  { value: 'currency', label: 'Currency', kind: 'text' },
  { value: 'payment_method', label: 'Payment method', kind: 'text' },
  { value: 'customer_id', label: 'Customer ID', kind: 'text' },
  { value: 'ip_address', label: 'IP address', kind: 'text' },
  { value: 'merchant_id', label: 'Merchant ID', kind: 'text' },
] as const;

export type RuleField = (typeof RULE_FIELDS)[number]['value'];

export const AMOUNT_OPERATORS = [
  { value: '>=', label: 'is at least' },
  { value: '>', label: 'is more than' },
  { value: '<=', label: 'is at most' },
  { value: '<', label: 'is less than' },
  { value: '==', label: 'is exactly' },
];

export const TEXT_OPERATORS = [
  { value: '==', label: 'is' },
  { value: '!=', label: 'is not' },
  { value: 'IN', label: 'is one of' },
  { value: 'NOT_IN', label: 'is none of' },
];

/** Fields whose values risk-service compares in upper case. */
const UPPER_FIELDS = new Set<string>(['currency', 'payment_method']);

export const isListOperator = (op: string) => op === 'IN' || op === 'NOT_IN';
export const fieldKind = (f: string) => RULE_FIELDS.find((x) => x.value === f)?.kind ?? 'text';
const fieldLabel = (f?: string) => RULE_FIELDS.find((x) => x.value === f)?.label ?? f ?? '?';
const opLabel = (op: string) => [...AMOUNT_OPERATORS, ...TEXT_OPERATORS].find((o) => o.value === op)?.label ?? op;

/** Text values for a field: trimmed, split on commas for list operators, upper-cased where compared so. */
export function textValues(field: string, raw: string): string[] {
  return raw
    .split(',')
    .map((v) => v.trim())
    .filter(Boolean)
    .map((v) => (UPPER_FIELDS.has(field) ? v.toUpperCase() : v));
}

/** An amount test is the pair (currency == C AND amount op N); recognise it to show money, not minor units. */
function asAmountTest(c: RuleCondition): { op: string; amount: number; currency: string } | null {
  if (c.operator !== 'AND' || c.conditions?.length !== 2) return null;
  const cur = c.conditions.find((x) => x.field === 'currency' && x.operator === '==');
  const amt = c.conditions.find((x) => x.field === 'amount');
  if (!cur || !amt || typeof amt.value !== 'number') return null;
  return { op: amt.operator, amount: amt.value, currency: String(cur.value) };
}

function describeValue(v: unknown): string {
  return Array.isArray(v) ? v.join(', ') : String(v);
}

/** A rule's condition in words, e.g. "Amount is at least ETB 10,000.00 and Payment method is one of TELEBIRR". */
export function describeCondition(c: RuleCondition, nested = false): string {
  const amount = asAmountTest(c);
  if (amount) return `Amount ${opLabel(amount.op)} ${formatMoney(amount.amount, amount.currency)}`;
  if (c.operator === 'NOT') return `not (${describeCondition(c.conditions?.[0] ?? { operator: '?' })})`;
  if (c.operator === 'AND' || c.operator === 'OR') {
    const text = (c.conditions ?? []).map((x) => describeCondition(x, true)).join(c.operator === 'AND' ? ' and ' : ' or ');
    return nested && (c.conditions?.length ?? 0) > 1 ? `(${text})` : text;
  }
  if (c.operator === 'EXISTS') return `${fieldLabel(c.field)} ${c.value ? 'is present' : 'is missing'}`;
  if (c.field === 'amount') return `Amount ${opLabel(c.operator)} ${describeValue(c.value)} (minor units, any currency)`;
  return `${fieldLabel(c.field)} ${opLabel(c.operator)} ${describeValue(c.value)}`;
}
