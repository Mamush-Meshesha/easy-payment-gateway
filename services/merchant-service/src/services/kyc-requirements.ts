import config from '../config/kyc-requirements.json';

/**
 * What a merchant must provide to be verified, per country of registration and
 * business type. The rules live in config/kyc-requirements.json; this module
 * only reads them, so changing a rule is an edit to that file. Its countries
 * are those of routing-service's registry (checked by a test there).
 */

interface CountryRules {
  alpha3: string;
  name: string;
  taxId: { label: string; pattern: string; hint: string };
  documents: Record<string, string[]>;
  labels?: Record<string, string>;
}

// A country's own rules win over the defaults, which apply until somebody has
// checked what that country really asks for.
const COUNTRIES: Record<string, CountryRules> = Object.fromEntries(
  Object.entries(config.countries).map(([code, own]) => [code, { ...config.defaults, ...own }]),
);

export type BusinessType = keyof typeof config.businessTypes;
export const BUSINESS_TYPES = Object.keys(config.businessTypes) as BusinessType[];

export interface RequiredDocument {
  type: string;
  label: string;
  description: string;
}

/** The configured country for an ISO alpha-2 or alpha-3 code, or null. */
export function countryCode(raw: string | null | undefined): string | null {
  const code = (raw ?? '').trim().toUpperCase();
  for (const [alpha2, rules] of Object.entries(COUNTRIES)) {
    if (code === alpha2 || code === rules.alpha3) return alpha2;
  }
  return null;
}

function rulesFor(country: string): CountryRules | null {
  const code = countryCode(country);
  return code ? (COUNTRIES[code] ?? null) : null;
}

/** Countries we can verify businesses in, for the country picker. */
export function supportedCountries() {
  return Object.entries(COUNTRIES).map(([code, r]) => ({ code, name: r.name, taxId: r.taxId }));
}

export function businessTypes() {
  return BUSINESS_TYPES.map((code) => ({ code, ...config.businessTypes[code] }));
}

/** Every document type a country accepts, for any business type. */
export function acceptedDocumentTypes(country: string): Set<string> {
  const rules = rulesFor(country);
  return new Set(rules ? Object.values(rules.documents).flat() : []);
}

export function requiredDocuments(country: string, businessType: string): RequiredDocument[] {
  const rules = rulesFor(country);
  const types: string[] = rules?.documents[businessType as BusinessType] ?? [];
  const labels: Record<string, string> = rules?.labels ?? {};
  return types.map((type) => {
    const base = config.documentTypes[type as keyof typeof config.documentTypes];
    return { type, label: labels[type] ?? base.label, description: base.description };
  });
}

export function taxIdValid(country: string, taxId: string): boolean {
  const rules = rulesFor(country);
  return Boolean(rules && new RegExp(rules.taxId.pattern).test(taxId));
}
