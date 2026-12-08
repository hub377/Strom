// node --test web/jstest/clip.test.js   Scrolled content stays inside the box that draws it (DESIGN §22).
// The style sheets are checked as text: the layout itself needs a browser, and the Mac app's glass panel is native.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const glass = read('glass.css');
const app = read('app.css');

// The declarations of every top-level rule whose selector list is exactly `selector`, joined.
function rule(css, selector) {
  const re = new RegExp('^' + selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*\\{([^}]*)\\}', 'gm');
  const found = [...css.matchAll(re)].map((m) => m[1]);
  assert.ok(found.length, 'rule not found: ' + selector);
  return found.join(';');
}

test('the sidebar scroll box is the floating glass panel: inset on every side, panel radius inside', () => {
  const nav = rule(glass, '#nav');
  // a border as wide as the inset on all four sides (not only the right), so nothing scrolls into the frame below
  assert.match(nav, /(^|;|\s)border:\s*var\(--sb-inset\)\s+solid\s+transparent/);
  assert.doesNotMatch(nav, /border-right:/);
  // the inner (padding-box) radius equals the panel's radius
  assert.match(nav, /border-radius:\s*calc\(var\(--sb-radius\)\s*\+\s*var\(--sb-inset\)\)/);
  assert.match(nav, /background-clip:\s*padding-box/);
  // the inset is not counted twice in the padding
  assert.doesNotMatch(nav, /padding:[^;]*--sb-inset/);
});

test('the glass panel the window draws has the same rectangle as the sidebar scroll box', () => {
  const js = fs.readFileSync(path.join(STATIC, 'glass.js'), 'utf8');
  // [x + inset, inset, width - 2 inset, height - 2 inset]: the nav's padding box with an inset-wide border
  assert.match(js, /n\.x \+ inset\), Math\.round\(inset\), Math\.round\(Math\.max\(0, n\.w - 2 \* inset\)\), Math\.round\(Math\.max\(0, root\.innerHeight - 2 \* inset\)\)/);
});

test('the inactive pane dims its status contents, never the opaque bar the rows scroll under', () => {
  assert.doesNotMatch(app, /\.pane\.inactive \.pane-status\s*\{[^}]*opacity/);
  assert.match(app, /\.pane-status\s*\{[^}]*position:\s*sticky[^}]*background:\s*var\(--content\)/);
});
