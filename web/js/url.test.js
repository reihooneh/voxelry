import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseHash, toolHash, sanitize } from './url.js';

const tool = { params: [
  { key: 'n', kind: 'int', min: 32, max: 256, browserMax: 128, default: '96' },
  { key: 'dose', kind: 'number', min: 0, max: 1e7, default: '5000' },
  { key: 'm', kind: 'select', default: 'a', options: [{ value: 'a' }, { value: 'b' }] },
  { key: 'c', kind: 'text', default: '1,2/3,4', maxLen: 20 },
] };

test('routes', () => {
  assert.deepEqual(parseHash('#/'), { route: 'hub', params: {} });
  assert.equal(parseHash('#/t/ct?n=64').id, 'ct');
  assert.equal(parseHash('#/t/ct?n=64').params.n, '64');
  assert.equal(parseHash('#/methods').route, 'methods');
  assert.equal(parseHash('#/study/abcdef0123').id, 'abcdef0123');
  assert.equal(parseHash('#/study/../../x').id, null);
  assert.equal(parseHash('#/t/<script>').route, 'hub');
});

test('hostile query strings are bounded', () => {
  const p = parseHash(`#/t/ct?${'a=1&'.repeat(100)}%E0%A4%A=1&n=${'9'.repeat(300)}&__proto__=x&Bad-Key=1`).params;
  assert.ok(!('n' in p), 'over-long values dropped');
  assert.ok(!Object.prototype.hasOwnProperty.call(p, '__proto__'));
  assert.ok(!('Bad-Key' in p));
});

test('sanitize enforces the schema and browser limits', () => {
  const r = sanitize(tool, { n: '256', dose: 'NaN', m: 'z', c: 'x'.repeat(50), evil: '1' });
  assert.deepEqual(r.values, { n: '96', dose: '5000', m: 'a', c: '1,2/3,4' });
  assert.deepEqual(r.rejected.sort(), ['c', 'dose', 'evil', 'm', 'n']);
  const ok = sanitize(tool, { n: '128', dose: '1e4', m: 'b' });
  assert.deepEqual(ok.rejected, []);
  assert.equal(ok.values.dose, '1e4');
  assert.deepEqual(sanitize(tool, { n: '64.5' }).rejected, ['n']);
});

test('toolHash round trip', () => {
  const h = toolHash('roc', { counts: '33,6 / 3,2', mode: 'counts' });
  assert.equal(parseHash(h).params.counts, '33,6 / 3,2');
});
