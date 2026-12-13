import { acceptedDocumentTypes, BUSINESS_TYPES, countryCode, requiredDocuments, supportedCountries, taxIdValid } from '../../src/services/kyc-requirements';

describe('KYB requirements', () => {
  it('cover all 54 countries and every business type', () => {
    const countries = supportedCountries();
    expect(countries).toHaveLength(54);
    for (const { code, name, taxId } of countries) {
      expect(name).toBeTruthy();
      expect(() => new RegExp(taxId.pattern)).not.toThrow();
      for (const type of BUSINESS_TYPES) {
        const docs = requiredDocuments(code, type);
        expect(docs.length).toBeGreaterThanOrEqual(3);
        for (const d of docs) {
          expect(d.label).toBeTruthy();
          expect(acceptedDocumentTypes(code).has(d.type)).toBe(true);
        }
      }
    }
  });

  it("a country's own rules win over the defaults", () => {
    expect(taxIdValid('KE', 'A123456789B')).toBe(true);
    expect(taxIdValid('KE', '123456')).toBe(false);
    expect(taxIdValid('ZMB', '1001234567')).toBe(true);
    expect(taxIdValid('ZM', '?')).toBe(false);
    expect(requiredDocuments('KE', 'COMPANY').map((d) => d.label)).toContain('KRA PIN certificate');
    expect(requiredDocuments('ZM', 'COMPANY').map((d) => d.type)).toContain('PROOF_OF_ADDRESS');
    expect(countryCode('FR')).toBeNull();
  });
});
