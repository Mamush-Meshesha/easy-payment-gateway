export type ParsedQrTarget =
  | {
      kind: 'merchant_pay';
      merchantId: string;
      payPath: string;
    }
  | {
      kind: 'checkout';
      /** Of the payment; or of the checkout session, when that is what the path is of. */
      paymentId: string;
      session: boolean;
      checkoutPath: string;
    }
  | {
      kind: 'emvco';
      merchantName?: string;
      merchantCity?: string;
      merchantAccount?: string;
      amount?: string;
      currency?: string;
      crcValid: boolean;
    }
  | {
      kind: 'invalid';
      reason: string;
    };

const UUID_REGEX = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const CHECKOUT_PATH_REGEX = /^\/checkout\/(s\/)?([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\/?$/i;
const MERCHANT_PAY_PATH_REGEX = /^\/(?:pay|qr)\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\/?$/i;

export function isValidUuid(value: string): boolean {
  return UUID_REGEX.test(value.trim());
}

const DEFAULT_ALLOWED_HOSTS = new Set([
  'easy-payment-gateway.vercel.app',
  'd1m60yrspf2zc1.cloudfront.net',
  'localhost',
  '127.0.0.1',
  '192.168.122.127',
]);

function computeEmvcoCrc16(data: string): string {
  let crc = 0xffff;
  for (let i = 0; i < data.length; i += 1) {
    crc ^= data.charCodeAt(i) << 8;
    for (let j = 0; j < 8; j += 1) {
      if ((crc & 0x8000) !== 0) {
        crc = ((crc << 1) ^ 0x1021) & 0xffff;
      } else {
        crc = (crc << 1) & 0xffff;
      }
    }
  }
  return crc.toString(16).toUpperCase().padStart(4, '0');
}

function parseTlvMap(payload: string): Record<string, string> {
  const tags: Record<string, string> = {};
  let index = 0;

  while (index + 4 <= payload.length) {
    const tag = payload.slice(index, index + 2);
    const lenStr = payload.slice(index + 2, index + 4);
    const len = Number.parseInt(lenStr, 10);

    if (Number.isNaN(len) || len < 0 || index + 4 + len > payload.length) {
      break;
    }

    tags[tag] = payload.slice(index + 4, index + 4 + len);
    index += 4 + len;
  }

  return tags;
}

function mapEmvcoCurrency(code: string | undefined): string | undefined {
  if (!code) return undefined;
  switch (code) {
    case '230':
      return 'ETB';
    case '840':
      return 'USD';
    case '978':
      return 'EUR';
    default:
      return code;
  }
}

function parseEmvcoPayload(payload: string): ParsedQrTarget {
  const tags = parseTlvMap(payload);
  const crcTag = tags['63'];
  let crcValid = false;

  if (crcTag && payload.length >= 8) {
    const dataWithoutCrc = payload.slice(0, payload.length - 4);
    crcValid = computeEmvcoCrc16(dataWithoutCrc) === crcTag.toUpperCase();
  }

  const merchantAcctTags = tags['26'] ? parseTlvMap(tags['26']) : {};

  return {
    kind: 'emvco',
    merchantName: tags['59'],
    merchantCity: tags['60'],
    merchantAccount: merchantAcctTags['01'],
    amount: tags['54'],
    currency: mapEmvcoCurrency(tags['53']),
    crcValid,
  };
}

function checkoutTarget([, session = '', id]: RegExpMatchArray): ParsedQrTarget {
  return { kind: 'checkout', paymentId: id.toLowerCase(), session: session !== '', checkoutPath: `/checkout/${session}${id.toLowerCase()}` };
}

/**
 * Validates and extracts an internal EasyPay checkout route from a scanned QR payload.
 * Rejects untrusted external URLs and unsafe URI schemes to prevent open redirects.
 */
export function parseQrCheckoutTarget(
  rawInput: string,
  currentHostname?: string
): ParsedQrTarget {
  const trimmed = rawInput.trim();
  if (!trimmed) {
    return { kind: 'invalid', reason: 'QR payload is empty.' };
  }

  if (UUID_REGEX.test(trimmed)) {
    const id = trimmed.toLowerCase();
    return {
      kind: 'checkout',
      paymentId: id,
      session: false,
      checkoutPath: `/checkout/${id}`,
    };
  }

  if (trimmed.startsWith('/pay/') || trimmed.startsWith('/qr/')) {
    const pathOnly = trimmed.split('?')[0].split('#')[0];
    const match = pathOnly.match(MERCHANT_PAY_PATH_REGEX);
    if (!match) {
      return {
        kind: 'invalid',
        reason: 'Invalid merchant ID format in QR path.',
      };
    }
    const id = match[1].toLowerCase();
    return {
      kind: 'merchant_pay',
      merchantId: id,
      payPath: `/pay/${id}`,
    };
  }

  if (trimmed.startsWith('/checkout/')) {
    const pathOnly = trimmed.split('?')[0].split('#')[0];
    const match = pathOnly.match(CHECKOUT_PATH_REGEX);
    if (!match) {
      return {
        kind: 'invalid',
        reason: 'Invalid checkout payment ID format in path.',
      };
    }
    return checkoutTarget(match);
  }

  if (trimmed.startsWith('000201')) {
    return parseEmvcoPayload(trimmed);
  }

  let parsedUrl: URL;
  try {
    parsedUrl = new URL(trimmed);
  } catch {
    return {
      kind: 'invalid',
      reason: 'Unrecognized QR format. Expected an EasyPay /pay/<merchant-id>, /checkout/<payment-id> URL, or UUID.',
    };
  }

  if (parsedUrl.protocol !== 'https:' && parsedUrl.protocol !== 'http:') {
    return {
      kind: 'invalid',
      reason: `Unsupported URL protocol "${parsedUrl.protocol}". Only HTTP/HTTPS EasyPay URLs are permitted.`,
    };
  }

  const allowedHosts = new Set(DEFAULT_ALLOWED_HOSTS);
  if (currentHostname) {
    allowedHosts.add(currentHostname.toLowerCase());
  }

  const host = parsedUrl.hostname.toLowerCase();
  if (!allowedHosts.has(host)) {
    return {
      kind: 'invalid',
      reason: `Untrusted host "${parsedUrl.hostname}". For your security, redirects are restricted to verified EasyPay domains.`,
    };
  }

  const merchantMatch = parsedUrl.pathname.match(MERCHANT_PAY_PATH_REGEX);
  if (merchantMatch) {
    const id = merchantMatch[1].toLowerCase();
    return {
      kind: 'merchant_pay',
      merchantId: id,
      payPath: `/pay/${id}`,
    };
  }

  const checkoutMatch = parsedUrl.pathname.match(CHECKOUT_PATH_REGEX);
  if (!checkoutMatch) {
    return {
      kind: 'invalid',
      reason: `URL path "${parsedUrl.pathname}" is not a valid /pay/<merchant-id> or /checkout/<payment-id> session.`,
    };
  }

  return checkoutTarget(checkoutMatch);
}

