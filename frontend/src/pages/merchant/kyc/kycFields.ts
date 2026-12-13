import type { KycFields } from '@/services/api/kycApi';

export type FieldKey = keyof KycFields;

export interface StepDef {
  id: 'business' | 'contact' | 'representative' | 'documents' | 'review';
  title: string;
  /** Fields this step edits; the required ones mirror merchant-service. */
  fields: FieldKey[];
  required: FieldKey[];
}

export const STEPS: StepDef[] = [
  {
    id: 'business',
    title: 'Business',
    fields: ['country', 'businessType', 'businessName', 'registrationNo', 'taxId'],
    required: ['country', 'businessType', 'businessName', 'registrationNo', 'taxId'],
  },
  {
    id: 'contact',
    title: 'Contact and address',
    fields: ['supportEmail', 'websiteUrl', 'addressLine1', 'city', 'state', 'postalCode', 'expectedVolume'],
    required: ['supportEmail', 'addressLine1', 'city', 'expectedVolume'],
  },
  {
    id: 'representative',
    title: 'Representative',
    fields: ['representativeName', 'representativeDob'],
    required: ['representativeName', 'representativeDob'],
  },
  { id: 'documents', title: 'Documents', fields: [], required: [] },
  { id: 'review', title: 'Review and submit', fields: [], required: [] },
];

export const FIELD_LABELS: Record<FieldKey, string> = {
  country: 'Country of registration',
  businessType: 'Business type',
  businessName: 'Registered business name',
  registrationNo: 'Registration or licence number',
  taxId: 'Tax ID',
  websiteUrl: 'Website',
  supportEmail: 'Support email',
  addressLine1: 'Street address',
  city: 'City',
  state: 'Region or state',
  postalCode: 'Postal code',
  expectedVolume: 'Expected monthly volume',
  representativeName: 'Full legal name',
  representativeDob: 'Date of birth',
};

export const VOLUME_LABELS: Record<string, string> = {
  UNDER_10K: 'Under 10,000',
  '10K_100K': '10,000 to 100,000',
  '100K_1M': '100,000 to 1,000,000',
  OVER_1M: 'Over 1,000,000',
};

export const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function formatBytes(n: number | null | undefined): string {
  if (!n) return '';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
