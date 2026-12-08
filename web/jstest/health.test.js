// node --test web/jstest/health.test.js   Settings › Health (PLAN E5) and the import preview (E6): the lines the
// Health pane shows for an engine state, and the summary of a preview section. health.js runs in a vm with no page.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load() {
  const win = {};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '..', 'static', 'health.js'), 'utf8'), { window: win, setTimeout() {} });
  return win.StromHealth._t;
}
const H = load();

const BASE = {
  version: '1.3.0', build: '42', uptimeSec: 3720, data: { bytes: 5 * 1024 * 1024, files: 12 },
  mind: { state: 'running', roots: 2, files: 100, indexed: 80, passages: 400, pending: 3, unreadable: { 'in the cloud - not downloaded': 5 }, failed: 0, lastScan: 0 },
  stores: [], degraded: [], watcher: { backend: 'kqueue + FSEvents', folders: 2, internal: 4 }, stalled: [],
  rules: { total: 3, enabled: 2, watching: true, folders: 2 }, jobs: { counts: { running: 1, done: 0 } }
};

test('uptime and sizes read like a person would write them', () => {
  assert.strictEqual(H.fmtUptime(45), '45 s');
  assert.strictEqual(H.fmtUptime(3720), '1 h 2 min');
  assert.strictEqual(H.fmtUptime(90000), '1 d 1 h');
  assert.strictEqual(H.fmtBytes(512), '512 bytes');
  assert.strictEqual(H.fmtBytes(5 * 1024 * 1024), '5 MB');
  assert.strictEqual(H.plural(1, 'rule'), '1 rule');
  assert.strictEqual(H.plural(2, 'rule'), '2 rules');
});

test('a healthy engine: every check is OK, cloud-only files are counted', () => {
  const lines = H.healthLines(BASE);
  const by = (label) => lines.find((l) => l[0] === label);
  assert.match(by('Strom:')[1], /^1\.3\.0 \(build 42\) · running for 1 h 2 min$/);
  assert.strictEqual(by('Stores:')[2], 'ok');
  assert.strictEqual(by('Engine parts:')[1], 'All running');
  assert.match(by('File watcher:')[1], /^kqueue \+ FSEvents · 2 folders/);
  assert.strictEqual(by('Volumes:')[1], 'All answering');
  assert.ok(lines.some((l) => /Not read: 5 in the cloud - not downloaded/.test(l[1])));
  assert.ok(lines.some((l) => /80 files read into 400 passages, 3 waiting/.test(l[1])));
  assert.match(by('Jobs:')[1], /^1 running$/);
  assert.ok(!lines.some((l) => l[2] === 'bad'));
});

test('problems are marked: a store, a stopped part, a stalled volume, a rule that does not watch', () => {
  const s = Object.assign({}, BASE, {
    stores: [{ name: 'Rules', file: 'rules.json', kind: 'newer', message: 'Written by a newer Strom' }],
    degraded: [{ part: 'mind.scan', panic: true, count: 2, error: 'boom' }], stalled: ['Example Share'],
    rules: { total: 1, enabled: 1, watching: false, folders: 0, logErrors: 2 }, mind: { state: 'not started' }, watcher: {}
  });
  const lines = H.healthLines(s);
  const bad = lines.filter((l) => l[2] === 'bad').map((l) => l[1]);
  assert.ok(bad.includes('Rules: Written by a newer Strom'));
  assert.ok(bad.includes('mind.scan stopped 2 times: boom'));
  assert.ok(bad.includes('Not answering: Example Share'));
  assert.ok(bad.some((t) => /not watching/.test(t)));
  assert.ok(bad.includes('2 errors in the rules log'));
  assert.ok(lines.some((l) => l[0] === 'Strom Mind:' && l[2] === 'unknown'));
  assert.ok(lines.some((l) => l[0] === 'File watcher:' && /Not started/.test(l[1])));
});

test('preview summary names what changes and what is not on this Mac', () => {
  assert.strictEqual(H.sectionSummary({ add: 2, change: 1, remove: 1, same: 3, missing: 1 }), '2 new, 1 changed, 1 removed, 3 unchanged, 1 not on this Mac');
  assert.strictEqual(H.sectionSummary({ add: 0, change: 0, remove: 0, same: 0, missing: 0 }), 'empty');
});

test('connections: kinds on and counts of people, threads and meetings, no names', () => {
  const s = Object.assign({}, BASE, { mind: Object.assign({}, BASE.mind, { connections: { kinds: { eml: true, msg: false, ics: true, vcf: false, vtt: true }, people: 1, threads: 3, meetings: 0 } }) });
  const line = H.healthLines(s).find((l) => l[0] === 'Connections:');
  assert.ok(line, 'a Connections line');
  assert.strictEqual(line[1], 'eml, ics, vtt on · 1 person, 3 threads, 0 meetings');
  const off = Object.assign({}, BASE, { mind: Object.assign({}, BASE.mind, { connections: { kinds: {}, people: 0, threads: 0, meetings: 0 } }) });
  assert.match(H.healthLines(off).find((l) => l[0] === 'Connections:')[1], /^All kinds off · 0 people/);
  assert.ok(!H.healthLines(BASE).some((l) => l[0] === 'Connections:'), 'no line without the data');
});

test('the conversion after an update and storage probe stalls are shown, and nothing when idle', () => {
  const idle = H.healthLines(BASE).map((l) => l[1]).join('\n');
  assert.doesNotMatch(idle, /word index|Updating the index|Storage checks/);
  const busy = Object.assign({}, BASE, {
    upgrade: { wordIndex: { building: true, done: 250, total: 1000 }, conversion: { running: true, started: 1, recompute: 48000, recomputed: 12000, toRead: 120, read: 3, connections: 20 } },
    storage: { stalls: 2, lastStall: 1 }
  });
  const lines = H.healthLines(busy);
  const text = lines.map((l) => l[1]).join('\n');
  assert.match(text, /Rebuilding the word index after the update: 25 % \(250 of 1000 files\)/);
  assert.match(text, /12000 of 48000 converted without reading the files; 3 of 120 files read again \(20 mail, calendar and contact files among them\), when the Mac is idle/);
  assert.match(text, /Storage checks timed out 2 times/);
  assert.strictEqual(lines.find((l) => /Storage checks/.test(l[1]))[2], 'bad');
  const stopped = H.upgradeLines({ upgrade: { conversion: { running: false, started: 1, finished: 0, recompute: 10, recomputed: 4 } } });
  assert.match(stopped[0][1], /continues at the next start/);
  assert.strictEqual(H.upgradeLines({ upgrade: { conversion: { started: 1, finished: 2 } } }).length, 0);
});
