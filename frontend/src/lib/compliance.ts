import type { Tone } from './status';

/** Words for what compliance-service answers in codes. */

export const CASE_KINDS: Record<string, string> = { SANCTIONS: 'Sanctions list', PEP: 'Political office', MONITORING: 'Unusual payments', RISK: 'Risk rule' };

export const CASE_STATUS: Record<string, { label: string; tone: Tone }> = {
  OPEN: { label: 'To decide', tone: 'warning' },
  PROPOSED: { label: 'Waits for a second person', tone: 'info' },
  RELEASED: { label: 'Released', tone: 'success' },
  REJECTED: { label: 'Refused', tone: 'danger' },
  REPORTED: { label: 'Refused and reported', tone: 'danger' },
};

export const DECISIONS = {
  RELEASE: { label: 'Release', done: 'Release', tone: 'default' },
  REJECT: { label: 'Refuse', done: 'Refusal', tone: 'destructive' },
  REPORT: { label: 'Refuse and report', done: 'Refusal with report', tone: 'destructive' },
} as const;
export type Decision = keyof typeof DECISIONS;

export const LIST_FORMATS = [
  { value: 'UN_XML', label: 'United Nations (XML)' },
  { value: 'OFAC_SDN_XML', label: 'OFAC SDN (XML)' },
  { value: 'EU_XML', label: 'European Union (XML)' },
  { value: 'UK_XML', label: 'United Kingdom (XML)' },
  { value: 'CSV', label: 'CSV (name, and optional columns)' },
];

export const REPORT_KINDS = [
  { value: 'SUSPICIOUS', label: 'Suspicious cases', hint: 'Cases refused and reported, with who it was about.' },
  { value: 'LARGE', label: 'Large payments', hint: 'Payments from the amount set for the country.' },
  { value: 'TRAVEL', label: 'Who paid whom', hint: 'Payer and receiver of each cross-border payment (travel rule).' },
  { value: 'VOLUMES', label: 'Monthly volumes', hint: 'Number and sum of payments per month, direction and currency.' },
];
export const reportLabel = (kind: string) => REPORT_KINDS.find((k) => k.value === kind)?.label ?? kind;

export const isCountryCode = (v: string) => /^[A-Z]{2}$/.test(v);
export const wholeNumber = (v: string): number | null => (/^\d{1,9}$/.test(v.trim()) ? Number(v) : null);
