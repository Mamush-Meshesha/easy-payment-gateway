/** Length of an IBAN in the African countries of the IBAN registry. Elsewhere accounts have a national number. */
export const IBAN_LENGTHS: Record<string, number> = {
  BI: 27, DJ: 27, EG: 29, LY: 25, MR: 27, MU: 30, SC: 31, SD: 18, SO: 23, ST: 25, TN: 24,
};

/** Checks country, length and the ISO 13616 check digits (mod 97 = 1). */
export function validIban(iban: string, country: string): boolean {
  if (!iban.startsWith(country) || iban.length !== IBAN_LENGTHS[country] || !/^[A-Z]{2}[0-9]{2}[A-Z0-9]+$/.test(iban)) return false;
  const digits = (iban.slice(4) + iban.slice(0, 4)).replace(/[A-Z]/g, (c) => String(c.charCodeAt(0) - 55));
  let rest = 0;
  for (const d of digits) rest = (rest * 10 + Number(d)) % 97;
  return rest === 1;
}
