import test from 'node:test';
import assert from 'node:assert/strict';
import { parseQrCheckoutTarget } from '../src/lib/qrCheckout';

const SAMPLE_UUID = '01a236df-a8d3-7860-ae90-52884b2cd4f3';

test('parses official Vercel checkout URL', () => {
  const res = parseQrCheckoutTarget(
    `https://easy-payment-gateway.vercel.app/checkout/${SAMPLE_UUID}`
  );
  assert.deepEqual(res, {
    kind: 'checkout',
    paymentId: SAMPLE_UUID,
    session: false,
    checkoutPath: `/checkout/${SAMPLE_UUID}`,
  });
});

test('parses per-tenant static merchant QR URL (/pay/:merchantId and /qr/:merchantId)', () => {
  const payUrl = parseQrCheckoutTarget(
    `https://easy-payment-gateway.vercel.app/pay/${SAMPLE_UUID}`
  );
  assert.deepEqual(payUrl, {
    kind: 'merchant_pay',
    merchantId: SAMPLE_UUID,
    payPath: `/pay/${SAMPLE_UUID}`,
  });

  const qrUrl = parseQrCheckoutTarget(`/qr/${SAMPLE_UUID}`);
  assert.deepEqual(qrUrl, {
    kind: 'merchant_pay',
    merchantId: SAMPLE_UUID,
    payPath: `/pay/${SAMPLE_UUID}`,
  });
});

test('parses current host checkout URL cleanly', () => {
  const res = parseQrCheckoutTarget(
    `https://custom-preview.example.com/checkout/${SAMPLE_UUID}?utm_source=qr`,
    'custom-preview.example.com'
  );
  assert.equal(res.kind, 'checkout');
  if (res.kind === 'checkout') {
    assert.equal(res.paymentId, SAMPLE_UUID);
    assert.equal(res.checkoutPath, `/checkout/${SAMPLE_UUID}`);
  }
});

test('parses bare UUID and relative checkout path', () => {
  const fromUuid = parseQrCheckoutTarget(SAMPLE_UUID.toUpperCase());
  assert.deepEqual(fromUuid, {
    kind: 'checkout',
    paymentId: SAMPLE_UUID,
    session: false,
    checkoutPath: `/checkout/${SAMPLE_UUID}`,
  });

  const fromRelative = parseQrCheckoutTarget(`/checkout/${SAMPLE_UUID}/`);
  assert.deepEqual(fromRelative, {
    kind: 'checkout',
    paymentId: SAMPLE_UUID,
    session: false,
    checkoutPath: `/checkout/${SAMPLE_UUID}`,
  });
});

test('tells a checkout session from a payment', () => {
  assert.deepEqual(parseQrCheckoutTarget(`/checkout/s/${SAMPLE_UUID}`), {
    kind: 'checkout',
    paymentId: SAMPLE_UUID,
    session: true,
    checkoutPath: `/checkout/s/${SAMPLE_UUID}`,
  });
});

test('rejects untrusted external URLs and unsafe schemes (open-redirect defense)', () => {
  const phishing = parseQrCheckoutTarget(
    `https://evil-phishing.example/checkout/${SAMPLE_UUID}`,
    'easy-payment-gateway.vercel.app'
  );
  assert.equal(phishing.kind, 'invalid');

  const xss = parseQrCheckoutTarget('javascript:alert(1)');
  assert.equal(xss.kind, 'invalid');

  const badId = parseQrCheckoutTarget('https://easy-payment-gateway.vercel.app/checkout/not-a-uuid');
  assert.equal(badId.kind, 'invalid');

  const empty = parseQrCheckoutTarget('   ');
  assert.equal(empty.kind, 'invalid');
});

test('decodes EMVCo TLV QR payload and verifies CRC-16', () => {
  // Construct valid CRC-16 over EMVCo payload matching Go GenerateDynamicEMVCoPayload
  const bodyWithoutCrc =
    '000201' +
    '010212' +
    '26310017ET.PAYMENTGATEWAY0106M12345' +
    '52045999' +
    '5303230' +
    '540550.00' +
    '5802ET' +
    '5912Addis Coffee' +
    '6011Addis Ababa' +
    '6304';

  let crc = 0xffff;
  for (let i = 0; i < bodyWithoutCrc.length; i += 1) {
    crc ^= bodyWithoutCrc.charCodeAt(i) << 8;
    for (let j = 0; j < 8; j += 1) {
      crc = (crc & 0x8000) !== 0 ? ((crc << 1) ^ 0x1021) & 0xffff : (crc << 1) & 0xffff;
    }
  }
  const fullEmvco = bodyWithoutCrc + crc.toString(16).toUpperCase().padStart(4, '0');

  const res = parseQrCheckoutTarget(fullEmvco);
  assert.equal(res.kind, 'emvco');
  if (res.kind === 'emvco') {
    assert.equal(res.merchantName, 'Addis Coffee');
    assert.equal(res.amount, '50.00');
    assert.equal(res.currency, 'ETB');
    assert.equal(res.merchantAccount, 'M12345');
    assert.equal(res.crcValid, true);
  }
});
