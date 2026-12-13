// What the screens offer must match what the services allow.
import test from 'node:test';
import assert from 'node:assert/strict';
import { providerRate, refundableAmount } from '../src/lib/payments';
import { can, MERCHANT_ROLES } from '../src/lib/permissions';
import { describeCondition, textValues } from '../src/lib/risk';
import { statusTone, humanizeStatus } from '../src/lib/status';
import { change, daysIn, rangeFor } from '../src/lib/dates';

const paid = { status: 'SUCCEEDED', amount: 1000, refundedAmount: 300, isCrossBorder: false, settlementStatus: null };

test('a refund is offered only for money that can go back', () => {
  assert.equal(refundableAmount(paid), 700);
  assert.equal(refundableAmount({ ...paid, refundedAmount: 1000 }), 0);
  assert.equal(refundableAmount({ ...paid, status: 'PENDING' }), 0);
  // A cross-border payment that is on its way is returned, not refunded.
  assert.equal(refundableAmount({ ...paid, isCrossBorder: true, settlementStatus: 'PENDING' }), 0);
  assert.equal(refundableAmount({ ...paid, isCrossBorder: true, settlementStatus: 'RETURNED' }), 0);
  assert.equal(refundableAmount({ ...paid, isCrossBorder: true, settlementStatus: 'PAID_OUT' }), 700);
});

test('only the owner can change where payouts go', () => {
  assert.deepEqual(MERCHANT_ROLES.filter((r) => can(r, 'payouts.manage')), ['MERCHANT_OWNER']);
  assert.equal(can('MERCHANT_MEMBER', 'payments.refund'), false);
  assert.equal(can('MERCHANT_DEV', 'balances.read'), false);
  assert.equal(can(undefined, 'payments.read'), false);
  assert.equal(can('SOMETHING_NEW', 'payments.read'), false);
});

test('a success rate without outcomes is unknown, not zero', () => {
  assert.equal(providerRate({ succeededCount: 0, failedCount: 0 }), null);
  assert.equal(providerRate({ succeededCount: 3, failedCount: 1 }), 0.75);
  assert.equal(change(5, 0), null);
  assert.equal(change(15, 10), 0.5);
});

test('risk rules read as sentences', () => {
  assert.equal(
    describeCondition({ operator: 'AND', conditions: [{ field: 'currency', operator: '==', value: 'ETB' }, { field: 'amount', operator: '>=', value: 1000000 }] }).replace(/\u00a0/g, ' '),
    'Amount is at least ETB 10,000.00',
  );
  assert.deepEqual(textValues('currency', ' etb, kes,, '), ['ETB', 'KES']);
});

test('statuses', () => {
  assert.equal(statusTone('RETURN_FAILED'), 'danger');
  assert.equal(statusTone('PAID_OUT'), 'success');
  assert.equal(statusTone('NEVER_HEARD_OF'), 'neutral');
  assert.equal(humanizeStatus('COMPLETION_PENDING'), 'Completion pending');
});

test('ranges are whole UTC days and the one before has the same length', () => {
  const { current, previous } = rangeFor('7d', new Date('2026-12-13T23:30:00Z'));
  assert.deepEqual([daysIn(current)[0], daysIn(current).at(-1)], ['2026-12-07', '2026-12-13']);
  assert.equal(previous.to.getTime(), current.from.getTime());
  assert.equal(daysIn(previous).length, 7);
});
