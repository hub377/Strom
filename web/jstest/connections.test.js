// node --test web/jstest/connections.test.js   Local connections (web/static/connections.js, DESIGN §19.20).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const C = require('../static/connections.js');

test('meetings are grouped by month, newest first, undated last', () => {
  const m = (name, y, mo, d) => ({ name, when: y ? new Date(y, mo - 1, d, 10).getTime() : 0 });
  const g = C.monthGroups([m('a', 2026, 3, 4), m('b', 2026, 4, 1), m('c'), m('d', 2026, 3, 20), m('e', 2025, 12, 31)]);
  assert.deepStrictEqual(g.map((x) => x.key), ['2026-04', '2026-03', '2025-12', '']);
  assert.deepStrictEqual(g[1].items.map((x) => x.name), ['d', 'a']);
  assert.deepStrictEqual(C.monthGroups([]), []);
});

test('person summary names only what there is', () => {
  assert.strictEqual(C.personSummary({ mails: 12, meetings: [{}, {}, {}], sent: 1, contacts: 0 }), '12 mails · 3 meetings · 1 file sent');
  assert.strictEqual(C.personSummary({ mails: 1, meetings: [] }), '1 mail');
  assert.strictEqual(C.personSummary({}), '');
});

test('meeting times: a day with hours, an all-day event without', () => {
  const from = new Date(2026, 2, 4, 10, 0).getTime();
  const s = C.whenText(from, from + 3600000, 'en-GB');
  assert.match(s, /4 Mar 2026/);
  assert.match(s, /10:00.11:00/);
  assert.doesNotMatch(C.whenText(new Date(2026, 3, 1).getTime(), 0, 'en-GB'), /:/);
  assert.strictEqual(C.whenText(0), '');
});

test('the five kinds', () => {
  assert.deepStrictEqual(C.KINDS.map((k) => k[0]), ['eml', 'msg', 'ics', 'vcf', 'vtt']);
});
