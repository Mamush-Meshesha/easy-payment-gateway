export type PaymentInputKind = 'card' | 'phone';

export interface PaymentMethodDescriptor {
  /** Canonical uppercase code sent/matched against backend (e.g. TELEBIRR, CARD, CBE_BIRR, MPESA) */
  code: string;
  /** Value sent in POST /checkout/payments/:id/process */
  apiValue: string;
  /** Human-readable label shown on tabs and form headings */
  label: string;
  /** Short subtitle displayed in structured payment method tiles */
  subtitle: string;
  /** Controls which form inputs render dynamically */
  inputKind: PaymentInputKind;
  /** Mobile phone country prefix for wallet methods */
  phonePrefix?: string;
  /** Placeholder example for wallet phone input */
  phonePlaceholder?: string;
  /** Contextual helper text below the input */
  hint: string;
}

const REGISTRY: Record<string, PaymentMethodDescriptor> = {
  TELEBIRR: {
    code: 'TELEBIRR',
    apiValue: 'telebirr',
    label: 'Telebirr',
    subtitle: 'Mobile wallet',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '911 234 567',
    hint: 'You will receive a Telebirr prompt on your phone to confirm this payment with your PIN.',
  },
  CBE_BIRR: {
    code: 'CBE_BIRR',
    apiValue: 'cbebirr',
    label: 'CBE Birr',
    subtitle: 'Bank wallet',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '911 234 567',
    hint: 'Enter your CBE Birr registered mobile number to approve payment.',
  },
  MPESA: {
    code: 'MPESA',
    apiValue: 'mpesa',
    label: 'M-Pesa',
    subtitle: 'STK Push',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '711 234 567',
    hint: 'An M-Pesa STK Push prompt will be sent to your phone to enter your PIN.',
  },
  AWASH: {
    code: 'AWASH',
    apiValue: 'awash',
    label: 'Awash Birr',
    subtitle: 'Mobile wallet',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '911 234 567',
    hint: 'Enter your Awash Birr mobile number to authorize this payment.',
  },
  BOA: {
    code: 'BOA',
    apiValue: 'boa',
    label: 'Bank of Abyssinia',
    subtitle: 'Mobile banking',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '911 234 567',
    hint: 'Enter your Bank of Abyssinia mobile banking number.',
  },
  CARD: {
    code: 'CARD',
    apiValue: 'card',
    label: 'Card',
    subtitle: 'Visa / Mastercard',
    inputKind: 'card',
    hint: 'Your card details are encrypted end-to-end with 256-bit TLS.',
  },
};

const ALIAS_MAP: Record<string, string> = {
  TELEBIRR: 'TELEBIRR',
  CBEBIRR: 'CBE_BIRR',
  CBE_BIRR: 'CBE_BIRR',
  MPESA: 'MPESA',
  'M-PESA': 'MPESA',
  M_PESA: 'MPESA',
  AWASH: 'AWASH',
  AWASH_PAY: 'AWASH',
  AWASHBIRR: 'AWASH',
  BOA: 'BOA',
  CARD: 'CARD',
  CARDS: 'CARD',
  STRIPE: 'CARD',
  VISA: 'CARD',
  MASTERCARD: 'CARD',
};

/**
 * Normalizes backend/provider aliases (e.g., STRIPE/VISA -> CARD, CBEBIRR -> CBE_BIRR)
 * so checkout tabs are never duplicated.
 */
export function normalizePaymentMethodCode(raw: string | undefined | null): string {
  if (!raw) return '';
  const cleaned = raw.trim().toUpperCase();
  if (!cleaned) return '';
  return ALIAS_MAP[cleaned] ?? cleaned;
}

export function getPaymentMethodDescriptor(rawCode: string): PaymentMethodDescriptor {
  const code = normalizePaymentMethodCode(rawCode);
  if (REGISTRY[code]) {
    return REGISTRY[code];
  }
  // Unknown wallet/method from backend config: treat explicitly without dropping it
  const formattedLabel = code
    .replace(/_/g, ' ')
    .toLowerCase()
    .replace(/\b\w/g, (ch) => ch.toUpperCase());

  return {
    code,
    apiValue: code.toLowerCase(),
    label: formattedLabel,
    subtitle: 'Mobile wallet',
    inputKind: 'phone',
    phonePrefix: '+251',
    phonePlaceholder: '911 234 567',
    hint: `Enter your ${formattedLabel} mobile number to complete payment.`,
  };
}

/**
 * Resolves a deduplicated, ordered list of checkout payment methods and selects
 * the active default method based on the payment session's preferred method.
 */
export function resolveCheckoutMethods(
  allowedRaw: readonly string[] | undefined | null,
  preferredRaw?: string | null
): {
  methods: PaymentMethodDescriptor[];
  initialMethodCode: string;
} {
  const seen = new Set<string>();
  const methods: PaymentMethodDescriptor[] = [];

  if (Array.isArray(allowedRaw)) {
    for (const entry of allowedRaw) {
      if (typeof entry !== 'string') continue;
      const code = normalizePaymentMethodCode(entry);
      if (!code || seen.has(code)) continue;
      seen.add(code);
      methods.push(getPaymentMethodDescriptor(code));
    }
  }

  const preferredCode = normalizePaymentMethodCode(preferredRaw);
  if (preferredCode && methods.length === 0) {
    seen.add(preferredCode);
    methods.push(getPaymentMethodDescriptor(preferredCode));
  }

  const initialMethodCode =
    preferredCode && seen.has(preferredCode)
      ? preferredCode
      : methods[0]?.code ?? '';

  return { methods, initialMethodCode };
}

