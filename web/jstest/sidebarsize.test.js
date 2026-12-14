// node --test web/jstest/sidebarsize.test.js   The sidebar follows System Settings › Appearance › Sidebar icon size
// (NSTableViewDefaultSizeMode, read by the engine into /api/finder prefs.sidebarSize): web/static/sidebarsize.js maps
// it to CSS variables that app.css, glass.css, mind.css and tree/mac.css use.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const Z = require('../static/sidebarsize.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

test('normalize: names and NSTableViewDefaultSizeMode 1–3; anything else is medium', () => {
  assert.strictEqual(Z.normalize('small'), 'small');
  assert.strictEqual(Z.normalize(' Large '), 'large');
  assert.strictEqual(Z.normalize(1), 'small');
  assert.strictEqual(Z.normalize(2), 'medium');
  assert.strictEqual(Z.normalize(3), 'large');
  assert.strictEqual(Z.normalize('3'), 'large');
  for (const v of [undefined, null, '', 0, 4, 2.5, 'huge', {}, true]) assert.strictEqual(Z.normalize(v), 'medium', String(v));
});

test('era: the HIG metrics before macOS 26, Finder\'s larger macOS 26 metrics from 26 on and when unknown', () => {
  assert.strictEqual(Z.era(13), 'legacy');
  assert.strictEqual(Z.era(15), 'legacy');
  assert.strictEqual(Z.era(26), 'modern');
  assert.strictEqual(Z.era(27), 'modern');
  for (const v of [0, undefined, null, 'x', -1]) assert.strictEqual(Z.era(v), 'modern', String(v));
});

test('vars, macOS 13–15: Apple\'s HIG sidebar metrics (row / icon box / text 24/16/11, 28/20/13, 32/24/15)', () => {
  const s = Z.vars('small', 15), m = Z.vars('medium', 15), l = Z.vars('large', 13);
  assert.deepStrictEqual([s['--sb-row'], s['--sb-icon'], s['--sb-font']], ['24px', '16px', '11px']);
  assert.deepStrictEqual([m['--sb-row'], m['--sb-icon'], m['--sb-font']], ['28px', '20px', '13px']);
  assert.deepStrictEqual([l['--sb-row'], l['--sb-icon'], l['--sb-font']], ['32px', '24px', '15px']);
});

test('vars, macOS 26+: Finder\'s measured Medium (rows 32, text 13, symbols in a 24 pt box); Small/Large scaled', () => {
  const m = Z.vars('medium', 27);
  assert.deepStrictEqual([m['--sb-row'], m['--sb-icon'], m['--sb-glyph'], m['--sb-font']], ['32px', '24px', '24px', '13px']);
  assert.deepStrictEqual(Z.vars('medium'), m, 'unknown version → macOS 26+');
  assert.deepStrictEqual(Z.vars('nonsense', 26), m, 'unknown size → medium');
  assert.strictEqual(Z.vars('small', 26)['--sb-font'], '11px');
  assert.strictEqual(Z.vars('large', 26)['--sb-font'], '15px');
  // larger than the HIG table at every size, text the same
  for (const sz of Z.SIZES) {
    assert.ok(parseFloat(Z.vars(sz, 26)['--sb-row']) > parseFloat(Z.vars(sz, 15)['--sb-row']), sz);
    assert.strictEqual(Z.vars(sz, 26)['--sb-font'], Z.vars(sz, 15)['--sb-font'], sz);
  }
});

test('vars: every variable grows (or stays) from small to large; glyphs fit their box; titles below the text', () => {
  for (const major of [15, 26]) {
    const s = Z.vars('small', major), m = Z.vars('medium', major), l = Z.vars('large', major);
    for (const k of Object.keys(m)) {
      assert.ok(k in s && k in l, k);
      assert.ok(parseFloat(s[k]) <= parseFloat(m[k]) && parseFloat(m[k]) <= parseFloat(l[k]), major + ' ' + k);
    }
    for (const v of [s, m, l]) {
      assert.ok(parseFloat(v['--sb-glyph']) <= parseFloat(v['--sb-icon']));
      assert.ok(parseFloat(v['--sb-head']) < parseFloat(v['--sb-font']));
      assert.ok(parseFloat(v['--sb-head-row']) <= parseFloat(v['--sb-row']));
      assert.ok(parseFloat(v['--sb-icon']) < parseFloat(v['--sb-row']));
    }
  }
});

test('fromFinder: only a usable prefs.sidebarSize from an available snapshot counts, with the macOS version', () => {
  assert.deepStrictEqual(Z.fromFinder({ available: true, prefs: { sidebarSize: 'small', macOSMajor: 15 } }), { size: 'small', major: 15 });
  assert.deepStrictEqual(Z.fromFinder({ prefs: { sidebarSize: 'large' } }), { size: 'large', major: 0 });
  assert.strictEqual(Z.fromFinder({ available: false, prefs: { sidebarSize: 'small' } }), null);
  assert.strictEqual(Z.fromFinder({ available: true, prefs: {} }), null);
  assert.strictEqual(Z.fromFinder({ available: true, prefs: { sidebarSize: 'huge' } }), null);
  assert.strictEqual(Z.fromFinder(null), null);
});

test('key / parseKey: what localStorage keeps for the first paint', () => {
  assert.strictEqual(Z.key('medium', 27), 'medium');
  assert.strictEqual(Z.key('small', 14), 'small legacy');
  assert.deepStrictEqual(Z.parseKey('small legacy'), { size: 'small', major: 15 });
  assert.deepStrictEqual(Z.parseKey('large'), { size: 'large', major: 0 });
  assert.deepStrictEqual(Z.parseKey(null), { size: 'medium', major: 0 });
  for (const [sz, mj] of [['small', 13], ['large', 26]]) assert.deepStrictEqual(Z.vars(Z.parseKey(Z.key(sz, mj)).size, Z.parseKey(Z.key(sz, mj)).major), Z.vars(sz, mj));
});

test('apply: sets the variables and data-sidebar-size on <html>, and does nothing when unchanged', () => {
  const props = {}, attrs = {};
  let writes = 0;
  const de = {
    style: { setProperty: (k, v) => { props[k] = v; writes++; } },
    getAttribute: (k) => (k in attrs ? attrs[k] : null), setAttribute: (k, v) => { attrs[k] = String(v); }
  };
  const doc = { documentElement: de };
  assert.strictEqual(Z.apply(doc, 'large', 15), 'large legacy');
  assert.strictEqual(attrs['data-sidebar-size'], 'large legacy');
  assert.strictEqual(props['--sb-row'], '32px');
  const n = writes;
  Z.apply(doc, 'large', 15);
  assert.strictEqual(writes, n, 'no restyle for the same size');
  Z.apply(doc, 'large', 26);
  assert.strictEqual(props['--sb-row'], '36px', 'a new macOS version restyles');
  Z.apply(doc, 1, 26);
  assert.strictEqual(props['--sb-font'], '11px');
  assert.strictEqual(Z.apply(null, 'small'), 'small');
});

test('the style sheets size the sidebar with the variables (medium as fallback)', () => {
  const app = read('app.css'), glass = read('glass.css'), mind = read('mind.css'), tree = read('tree/mac.css');
  assert.match(app, /\.nav-item, \.tree-node \{[^}]*height: var\(--sb-row, 32px\)[^}]*font-size: var\(--sb-font, 13px\)/);
  assert.match(app, /\.nav-section \{[^}]*font-size: var\(--sb-head, 11px\)/);
  assert.match(app, /\.tree-toggle svg \{ width: var\(--sb-chev, 10px\)/);
  assert.match(glass, /\.nav-item, \.tree-node \{ height: var\(--sb-row, 32px\)/);
  assert.match(glass, /#nav \.tree-icon \{[^}]*width: var\(--sb-icon, 24px\)/);
  assert.match(glass, /#nav \.tree-icon svg, #nav \.tree-icon svg\.fi \{ width: var\(--sb-glyph, 24px\)/);
  assert.match(glass, /\.nav-section \{[^}]*height: var\(--sb-head-row, 28px\)[^}]*font-size: var\(--sb-head, 11px\)/);
  assert.match(mind, /var\(--sb-indent, 16px\)/);
  assert.match(tree, /height: var\(--sb-row, 32px\)/);
  // no fixed row height left on sidebar rows
  assert.doesNotMatch(glass, /\.nav-item, \.tree-node \{ height: \d+px/);
  // the tree indent step follows the size too
  assert.match(read('app.js'), /var\(--sb-indent, 16px\)/);
});

test('both pages load it in <head>, before the first paint; the main page keeps glass.css + look.js last', () => {
  const html = read('index.html'), tree = read('tree/index.html');
  const head = html.slice(0, html.indexOf('</head>'));
  assert.ok(head.includes('<script src="sidebarsize.js"></script>'));
  assert.match(html, /<link rel="stylesheet" href="glass.css">\s*<script src="look.js"><\/script>\s*<script src="theme.js"><\/script>\s*<\/head>/);
  assert.ok(tree.slice(0, tree.indexOf('</head>')).includes('<script src="../sidebarsize.js"></script>'));
});
