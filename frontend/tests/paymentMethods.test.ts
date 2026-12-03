import test from 'node:test';
import assert from 'node:assert/strict';
import {
  normalizePaymentMethodCode,
  resolveCheckoutMethods,
} from '../src/lib/paymentMethods';

test('normalizes provider aliases and deduplicates checkout methods', () => {
  assert.equal(normalizePaymentMethodCode('stripe'), 'CARD');
  assert.equal(normalizePaymentMethodCode('VISA'), 'CARD');
  assert.equal(normalizePaymentMethodCode('cbebirr'), 'CBE_BIRR');
  assert.equal(normalizePaymentMethodCode('M-PESA'), 'MPESA');

  const { methods, initialMethodCode } = resolveCheckoutMethods(
    ['TELEBIRR', 'CARD', 'STRIPE', 'VISA', 'cbebirr', 'CBE_BIRR'],
    'telebirr'
  );

  assert.deepEqual(
    methods.map((m) => m.code),
    ['TELEBIRR', 'CARD', 'CBE_BIRR']
  );
  assert.equal(initialMethodCode, 'TELEBIRR');
  assert.equal(methods[0].inputKind, 'phone');
  assert.equal(methods[1].inputKind, 'card');
  assert.equal(methods[2].inputKind, 'phone');
});

test('selects preferred method when allowed, otherwise falls back to first allowed method', () => {
  const res1 = resolveCheckoutMethods(['TELEBIRR', 'CARD'], 'CARD');
  assert.equal(res1.initialMethodCode, 'CARD');

  const res2 = resolveCheckoutMethods(['CARD'], 'TELEBIRR');
  assert.equal(res2.initialMethodCode, 'CARD');
});

