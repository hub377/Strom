// node --test web/jstest/glass.test.js   Native look (web/static/glass.js, glass.css): SF Symbols, system file icons,
// window drag regions, system fonts only.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const G = require('../static/glass.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

test('every icon of the toolbar, command bar and menus has an SF Symbol', () => {
  const html = read('index.html');
  const ids = new Set([...html.matchAll(/href="#(i-[a-z0-9-]+)"/g)].map((m) => m[1]));
  assert.ok(ids.size > 30, 'index.html names ' + ids.size + ' icons');
  for (const id of ids) assert.ok(G.SYMBOLS[id], id + ' has no SF Symbol');
  for (const [id, name] of Object.entries(G.SYMBOLS)) assert.match(name, /^[a-z0-9]+(\.[a-z0-9]+)*$/, id + ' → ' + name);
});

test('sidebar places use SF Symbols, file rows use the system file icons', () => {
  for (const id of ['ft-folder', 'ft-desktop', 'ft-documents', 'ft-downloads', 'ft-home', 'ft-disk', 'ft-volume', 'ft-icloud', 'ft-app'])
    assert.ok(G.PLACE_SYMBOLS[id], id + ' has no sidebar symbol');
  for (const id of ['ft-folder', 'ft-file', 'ft-text', 'ft-code', 'ft-pdf', 'ft-image', 'ft-audio', 'ft-video', 'ft-archive', 'ft-doc',
    'ft-sheet', 'ft-slides', 'ft-font', 'ft-exec', 'ft-disk-image', 'ft-app', 'ft-package'])
    assert.ok(G.FILE_TYPES[id] && /^(ext:[a-z0-9]+|[a-z0-9.-]+)$/.test(G.FILE_TYPES[id]), id + ' has no file type');
});

test('a masked symbol is tinted with currentColor and keeps the drawn icon as fallback', () => {
  const s = G.symbolMarkup('i-back', { sym: 'data:image/png;base64,AAAA' }, '<path d="M1 1"/>');
  assert.match(s, /<mask id="m-i-back"/);
  assert.match(s, /<image [^>]*href="data:image\/png;base64,AAAA"/);
  assert.match(s, /fill="currentColor" mask="url\(#m-i-back\)"/);
  assert.doesNotMatch(s, /M1 1/, 'a UI icon is replaced by its symbol');
});

test('place icons keep the colour icon for rows and show the symbol only in the sidebar', () => {
  const s = G.symbolMarkup('ft-folder', { sym: 'data:image/png;base64,SYM', small: 'data:image/png;base64,SM', large: 'data:image/png;base64,LG' }, '<path d="M2 2"/>');
  assert.match(s, /display:var\(--ico-sym,none\)/);
  assert.match(s, /display:var\(--ico-sm,inline\)[^>]*>.*SM/);
  assert.match(s, /display:var\(--ico-lg,none\)[^>]*>.*LG/);
  const noNative = G.symbolMarkup('ft-folder', { sym: 'data:image/png;base64,SYM' }, '<path d="M2 2"/>');
  assert.match(noNative, /M2 2/, 'without a system file icon the drawn icon stays for rows');
});

test('only data: images get into the sprite', () => {
  assert.strictEqual(G.symbolMarkup('i-back', { sym: 'https://example.com/x.png' }, '<path/>'), null);
  assert.strictEqual(G.symbolMarkup('i-back', { sym: 'data:image/png;base64,A"onload="x' }, '<path/>'), null);
});

test('drag regions: bars minus their controls, nothing while a dialog or menu is open', () => {
  const r = G.dragRegions([{ x: 248, y: 0, w: 900, h: 52 }], [{ x: 260, y: 10, w: 60, h: 32 }], false);
  assert.deepStrictEqual(r.drag, [[248, 0, 900, 52]]);
  assert.deepStrictEqual(r.noDrag, [[260, 10, 60, 32]]);
  assert.deepStrictEqual(G.dragRegions([{ x: 0, y: 0, w: 10, h: 10 }], [], true), { drag: [], noDrag: [] });
  assert.deepStrictEqual(G.dragRegions([{ x: 0, y: 0, w: 0, h: 52 }], [], false).drag, [], 'empty rects are left out');
});

test('glass mode follows what the app says (liquid on macOS 26+, vibrancy before, off when turned off)', () => {
  assert.strictEqual(G.mode({ glass: 'liquid' }), 'liquid');
  assert.strictEqual(G.mode({ glass: 'vibrancy' }), 'vibrancy');
  assert.strictEqual(G.mode({ glass: 'bogus' }), 'off');
  assert.strictEqual(G.mode(null), 'off');
});

test('styles use the system fonts only: SF Pro for text, SF Mono for code, no web fonts', () => {
  const files = [];
  (function walk(dir) {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name);
      if (e.isDirectory()) walk(p); else if (/\.css$/.test(e.name)) files.push(p);
    }
  })(STATIC);
  assert.ok(files.length >= 6);
  for (const f of files) {
    const css = fs.readFileSync(f, 'utf8');
    const rel = path.relative(STATIC, f);
    assert.doesNotMatch(css, /@font-face|@import|url\(\s*['"]?(https?:)?\/\//i, rel + ' loads something from elsewhere');
  }
  // the Mac look (glass.css) names only the Mac's fonts; the Classic sheets keep the 1.1.x stacks, where
  // -apple-system comes first, so the Mac draws the same font either way
  const glass = read('glass.css');
  assert.doesNotMatch(glass, /Segoe|Consolas|Arial|Roboto|Inter\b/, 'glass.css names a font that is not the Mac’s');
  assert.match(glass, /--font-text:\s*-apple-system,\s*BlinkMacSystemFont,\s*system-ui/);
  assert.match(glass, /body \{ font-family: var\(--font-text\); font-size: 13px;/, 'body is 13 pt SF Pro');
  assert.match(glass, /--font-mono:\s*ui-monospace,\s*"SF Mono"/);
  assert.match(read('app.css'), /body\s*\{[^}]*font:\s*13px\/[\d.]+\s+-apple-system,/, 'Classic: SF Pro first too');
});

test('glass.css respects Reduce Transparency and Increase Contrast', () => {
  const glass = read('glass.css');
  assert.match(glass, /prefers-reduced-transparency:\s*reduce/);
  assert.match(glass, /\[data-reduce-transparency\]/);
  assert.match(glass, /prefers-contrast:\s*more/);
  assert.match(glass, /backdrop-filter/);
  const html = read('index.html');
  assert.match(html, /<link rel="stylesheet" href="glass.css">\s*<script src="look.js"><\/script>\s*<script src="theme.js"><\/script>\s*<\/head>/, 'glass.css is the last style sheet');
  assert.match(html, /<script src="glass.js"><\/script>/);
});
