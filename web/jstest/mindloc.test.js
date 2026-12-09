// node --test web/jstest/mindloc.test.js   Where Strom Mind's groups are (mindloc.js, DESIGN §19.21): the icon, the compact
// label, the tooltip and VoiceOver text of cloud and network groups, the "n of m files are in …" mark of entities, the
// sidebar order and the "Where" filter of a page.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const ML = require('../static/mindloc.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

const HERE = { kind: 'local' };
const OD = { kind: 'cloud', label: 'OneDrive – ExampleOrg' };
const SP = { kind: 'cloud', label: 'SharePoint – ExampleOrg' };
const ICLOUD = { kind: 'cloud', label: 'iCloud Drive' };
const SHARE = { kind: 'network', label: 'Example Share' };

test('a group on this Mac gets no mark; anything unknown counts as this Mac', () => {
  for (const loc of [HERE, null, undefined, {}, { kind: 'external', label: 'Example USB' }, { kind: 'synced' }]) {
    assert.strictEqual(ML.isLocal(loc), true);
    assert.strictEqual(ML.glyphKind(loc), '');
    assert.strictEqual(ML.iconHtml(loc), '');
    assert.strictEqual(ML.labelHtml(loc), '');
    assert.strictEqual(ML.shortLabel(loc), '');
    assert.strictEqual(ML.aria(loc), '');
    assert.strictEqual(ML.key(loc), 'local');
  }
});

test('a cloud group takes the cloud outline of the storage marks, a network group the network drive', () => {
  assert.strictEqual(ML.glyphKind(OD), 'synced');
  assert.strictEqual(ML.glyphKind(SHARE), 'network');
  assert.match(ML.iconHtml(OD), /<use href="#st-synced"\/>/);
  assert.match(ML.iconHtml(SHARE), /<use href="#st-network"\/>/);
  assert.match(ML.iconHtml(OD), /aria-hidden="true"/);
  // the glyphs exist in the storage sprite
  const SS = require('../static/storage.js');
  assert.ok(SS.SYMBOLS['st-synced'] && SS.SYMBOLS['st-network']);
});

test('the label after the name is compact, and stays unambiguous', () => {
  assert.strictEqual(ML.shortLabel(OD, [OD.label, ICLOUD.label]), 'OneDrive');
  assert.strictEqual(ML.shortLabel(ICLOUD, [OD.label, ICLOUD.label]), 'iCloud Drive');
  assert.strictEqual(ML.shortLabel(SHARE), 'Example Share');
  // two accounts of the same service: the whole label
  const other = 'OneDrive – Example Ltd';
  assert.strictEqual(ML.shortLabel(OD, [OD.label, other]), 'OneDrive – ExampleOrg');
  assert.strictEqual(ML.compact(other, [OD.label, other]), other);
  assert.strictEqual(ML.shortLabel(SP, [OD.label, SP.label]), 'SharePoint');
  // a label the engine withheld (an agent's view): the kind alone
  assert.strictEqual(ML.shortLabel({ kind: 'cloud' }), 'Cloud');
  assert.strictEqual(ML.shortLabel({ kind: 'network' }), 'Network');
  assert.match(ML.labelHtml(OD, [OD.label]), /^<span class="mind-loc-label st-synced" aria-hidden="true">OneDrive<\/span>$/);
});

test('tooltip and VoiceOver text name the provider', () => {
  assert.match(ML.explain(OD), /in OneDrive – ExampleOrg/);
  assert.match(ML.explain(OD), /not only on this Mac/);
  assert.match(ML.explain(SHARE), /network share “Example Share”/);
  assert.strictEqual(ML.aria(OD), 'cloud group in OneDrive – ExampleOrg');
  assert.strictEqual(ML.aria(SHARE), 'group on the network share Example Share');
  assert.strictEqual(ML.aria({ kind: 'cloud' }), 'cloud group');
  assert.strictEqual(ML.where(HERE), 'on this Mac');
});

test('labels are escaped', () => {
  const evil = { kind: 'cloud', label: '<img src=x onerror=alert(1)>' };
  assert.ok(!ML.labelHtml(evil).includes('<img'));
  assert.ok(!ML.chipHtml('synced', evil.label, evil.label).includes('<img'));
  assert.ok(!ML.markHtml(ML.summary([{ kind: 'cloud', label: '"><b>', count: 1 }], 2)).includes('<b>'));
});

test('an entity says how many of its files are in a cloud', () => {
  assert.strictEqual(ML.summary([], 12), null);
  assert.strictEqual(ML.summary([{ kind: 'local', count: 12 }], 12), null);
  assert.strictEqual(ML.summary(null, 3), null);
  let s = ML.summary([{ kind: 'local', count: 9 }, Object.assign({ count: 3 }, OD)], 12);
  assert.deepStrictEqual([s.kind, s.text, s.all], ['synced', '3 of 12 files are in OneDrive – ExampleOrg', false]);
  s = ML.summary([{ kind: 'local', count: 11 }, Object.assign({ count: 1 }, OD)], 12);
  assert.strictEqual(s.text, '1 of 12 files is in OneDrive – ExampleOrg');
  s = ML.summary([Object.assign({ count: 12 }, OD)], 12);
  assert.deepStrictEqual([s.text, s.all], ['All 12 files are in OneDrive – ExampleOrg', true]);
  s = ML.summary([Object.assign({ count: 1 }, SHARE)], 1);
  assert.deepStrictEqual([s.kind, s.text], ['network', 'The file is on the network share “Example Share”']);
  s = ML.summary([{ kind: 'local', count: 7 }, Object.assign({ count: 3 }, OD), Object.assign({ count: 2 }, SHARE)], 12);
  assert.strictEqual(s.text, '5 of 12 files are not on this Mac: 3 in OneDrive – ExampleOrg, 2 on the network share “Example Share”');
  assert.strictEqual(s.kind, 'synced');
  // without a total the places add up
  assert.strictEqual(ML.summary([{ kind: 'local', count: 2 }, Object.assign({ count: 2 }, ICLOUD)]).text, '2 of 4 files are in iCloud Drive');
  assert.match(ML.markHtml(s), /class="st-nav mind-loc-mark st-synced" title="5 of 12 files/);
  assert.strictEqual(ML.markHtml(null), '');
});

test('order: groups on this Mac first, then per cloud, then network shares; the given order otherwise', () => {
  const nodes = [
    { id: 'c:5', location: SHARE }, { id: 'c:4', location: OD }, { id: 'c:1', location: HERE }, { id: 'c:3', location: ICLOUD },
    { id: 'c:2' }, { id: 'c:6', location: OD }
  ];
  assert.deepStrictEqual(ML.sortGroups(nodes).map((n) => n.id), ['c:1', 'c:2', 'c:3', 'c:4', 'c:6', 'c:5']);
  assert.deepStrictEqual(ML.labelsOf([{ children: nodes }]).sort(), ['Example Share', 'OneDrive – ExampleOrg', 'iCloud Drive']);
});

test('the "Where" filter: nothing to choose when all is on this Mac; else this Mac and each cloud', () => {
  assert.deepStrictEqual(ML.filterChoices([]), []);
  assert.deepStrictEqual(ML.filterChoices([{ kind: 'local', count: 4, paths: ['/a'] }]), []);
  assert.deepStrictEqual(ML.filterChoices([Object.assign({ count: 4, paths: ['/a'] }, OD)]), []);   // a cloud group: one location
  const places = [
    { kind: 'local', count: 2, paths: ['/Users/demo/Documents/a.txt', '/Users/demo/Documents/b.txt'] },
    Object.assign({ count: 1, paths: ['/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg/c.txt'] }, OD),
    Object.assign({ count: 1, paths: ['/Volumes/Example Share/d.txt'] }, SHARE)
  ];
  const ch = ML.filterChoices(places);
  assert.deepStrictEqual(ch.map((c) => [c.id, c.text, c.kind, c.count]), [
    ['', 'Everywhere', '', 4], ['local', 'On this Mac', '', 2], ['cloud:OneDrive – ExampleOrg', 'OneDrive', 'synced', 1], ['network:Example Share', 'Example Share', 'network', 1]
  ]);
  assert.strictEqual(ML.filterFor(places, ''), null);
  assert.strictEqual(ML.filterFor(places, 'cloud:Gone'), null);
  const local = ML.filterFor(places, 'local'), od = ML.filterFor(places, 'cloud:OneDrive – ExampleOrg');
  assert.strictEqual(local({ path: '/Users/demo/Documents/a.txt' }), true);
  assert.strictEqual(local({ path: '/Volumes/Example Share/d.txt' }), false);
  assert.strictEqual(od({ path: '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg/c.txt' }), true);
  assert.strictEqual(od({ path: '/Users/demo/Documents/a.txt' }), false);
});

test('wiring: the page loads mindloc.js after storage.js and before mind.js; the sidebar, the bar and the tree use it', () => {
  const html = read('index.html');
  const at = (n) => html.indexOf(`<script src="${n}"></script>`);
  assert.ok(at('storage.js') > 0 && at('storage.js') < at('mindloc.js') && at('mindloc.js') < at('mind.js'));
  const mind = read('mind.js');
  assert.match(mind, /decorateLoc\(el, n\)/);
  assert.match(mind, /StromMindLoc\.filterFor\(barPlaces, place\)/);
  assert.match(mind, /id = 'mind-bar-loc'/);
  assert.match(read('storage.js'), /StromMindLoc\.LEGEND_NOTE/);
  assert.match(read('tree/live.js'), /SD\.BRANCH_LOC\[t\.name\] = t\.location/);
  assert.match(read('tree/tree.js'), /SD\.BRANCH_LOC\[name\]/);
  const css = read('mind.css');
  assert.match(css, /\.mind-loc-label/);
  assert.match(css, /var\(--st-synced\)/);   // the storage marks' colours, light and dark
});
