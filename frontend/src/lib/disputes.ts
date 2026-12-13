/** What each network dispute reason means, in the merchant's words. */
export const DISPUTE_REASONS: Record<string, { label: string; meaning: string }> = {
  FRAUD: { label: 'Fraudulent', meaning: 'The cardholder or account holder says they did not make this payment.' },
  PRODUCT_UNACCEPTABLE: { label: 'Product unacceptable', meaning: 'The payer says the goods or service were defective or not as described.' },
  UNRECOGNIZED: { label: 'Unrecognized', meaning: 'The payer does not recognise this payment on their statement.' },
  DUPLICATE: { label: 'Duplicate', meaning: 'The payer says they were charged more than once for the same purchase.' },
};

export function disputeReason(code: string) {
  return DISPUTE_REASONS[code] ?? { label: code, meaning: '' };
}
