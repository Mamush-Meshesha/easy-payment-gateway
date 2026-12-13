import test from 'node:test';
import assert from 'node:assert/strict';
import { formatDuration, formatMoney, formatRelative, setFormatLocale, shortRate, toMajorUnits, toMinorUnits } from '../src/lib/format';

setFormatLocale('en-US');
const plain = (s: string) => s.replace(/\u00a0/g, ' ');

test('money has the decimals of its currency', () => {
  assert.equal(plain(formatMoney(2550, 'ETB')), 'ETB 25.50');
  assert.equal(plain(formatMoney(2550, 'XOF')), 'XOF 2,550');
  assert.equal(plain(formatMoney(2550, 'TND')), 'TND 2.550');
  assert.equal(formatMoney(null, 'ETB'), '—');
});

test('an unknown currency is never scaled by a guess', () => {
  assert.equal(formatMoney(2550, 'XYZ'), '2550 XYZ (minor units)');
  assert.equal(toMinorUnits('25.50', 'XYZ'), null);
});

test('typed amounts become minor units exactly, or are refused', () => {
  assert.equal(toMinorUnits('0.29', 'ETB'), 29); // 0.29 * 100 is 28.999… in floating point
  assert.equal(toMinorUnits(' 1500.5 ', 'KES'), 150050);
  assert.equal(toMinorUnits('-3', 'ETB'), -300);
  assert.equal(toMinorUnits('1.234', 'ETB'), null);
  assert.equal(toMinorUnits('1.5', 'XOF'), null);
  assert.equal(toMinorUnits('1,500', 'ETB'), null);
  assert.equal(toMinorUnits('99999999999999999', 'ETB'), null);
});

test('major and minor units are each other\'s inverse', () => {
  for (const [minor, currency] of [[1, 'ETB'], [150050, 'KES'], [-5, 'GHS'], [1234567, 'TND'], [700, 'XOF'], [0, 'ETB']] as const) {
    assert.equal(toMinorUnits(toMajorUnits(minor, currency), currency), minor);
  }
});

test('durations, rates and relative times', () => {
  assert.equal(formatDuration('2026-12-13T08:00:00Z', '2026-12-13T10:05:30Z'), '2 h 5 min');
  assert.equal(formatDuration('2026-12-13T08:00:00Z', '2026-12-13T08:00:00Z'), 'under 1 s');
  assert.equal(shortRate('1.23456789'), '1.23457');
  const now = new Date('2026-12-13T12:00:00Z');
  assert.equal(formatRelative('2026-12-13T11:57:00Z', now), '3 minutes ago');
});
