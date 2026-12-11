import { test } from 'node:test';
import assert from 'node:assert/strict';
import { niceTicks, fmt } from './charts.js';
import { csvCell } from './export.js';

test('nice ticks cover the range with round steps', () => {
  assert.deepEqual(niceTicks(0, 10, 5), [0, 2, 4, 6, 8, 10]);
  assert.deepEqual(niceTicks(0.13, 0.91, 4), [0.2, 0.4, 0.6, 0.8]);
  const t = niceTicks(-1000, 3000, 5);
  assert.ok(t.length >= 3 && t.length <= 6);
  assert.deepEqual(niceTicks(5, 5, 5).length > 1, true);
  assert.deepEqual(niceTicks(NaN, 1), [0, 1]);
});

test('compact labels', () => {
  assert.equal(fmt(0), '0');
  assert.equal(fmt(1234), '1234');
  assert.equal(fmt(0.123456), '0.123');
  assert.equal(fmt(2e6), '2e6');
});

test('CSV cells are quoted and formula-safe', () => {
  assert.equal(csvCell('a,b'), '"a,b"');
  assert.equal(csvCell('=HYPERLINK("x")'), `"'=HYPERLINK(""x"")"`);
  assert.equal(csvCell(-12.5), '-12.5');
  assert.equal(csvCell('+cmd'), "'+cmd");
});
