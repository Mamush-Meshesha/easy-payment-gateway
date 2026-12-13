import test from 'node:test';
import assert from 'node:assert/strict';
import { costDelta, formatBand, percentToBps, timeDelta } from '../src/lib/kpi';

test('a percentage becomes basis points exactly', () => {
  assert.equal(percentToBps('8.5'), 850);
  assert.equal(percentToBps('0.29'), 29);
  assert.equal(percentToBps('100'), 10000);
  assert.equal(percentToBps('100.01'), null);
  assert.equal(percentToBps('8.555'), null);
  assert.equal(percentToBps('-1'), null);
});

test('cheaper and faster than the old route are better', () => {
  assert.deepEqual(costDelta(23000, 850), { better: true, text: '−6.2 pts' });
  assert.deepEqual(costDelta(95000, 850), { better: false, text: '+1.0 pts' });
  assert.deepEqual(timeDelta(3600, 60 * 24), { better: true, text: '−96%' });
});

test('amount bands', () => {
  assert.equal(formatBand({ minAmount: 0, maxAmount: 0 } as never, 'ETB'), 'All amounts');
  assert.equal(formatBand({ minAmount: 2000000, maxAmount: 0 } as never, 'ETB'), 'From 20000 ETB');
});
