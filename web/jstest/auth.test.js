// node --test web/jstest/auth.test.js   The page's credential (AD-1): web/static/auth.js keeps the page token in
// memory (in sessionStorage only in the Strom app's window) and removes the launch key from the address bar; the
// page explains how to open Strom without it.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const A = require('../static/auth.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

function store(init) {
  const m = new Map(Object.entries(init || {}));
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k), m };
}

test('a token from the page is kept for this window', () => {
  const s = store();
  assert.strictEqual(A.resolve('abc', s), 'abc');
  assert.strictEqual(s.getItem(A.KEY), 'abc');
});

test('a reload (page without a token) uses the stored token', () => {
  const s = store({ [A.KEY]: 'abc' });
  assert.strictEqual(A.resolve('', s), 'abc');
});

test('a fresh page token replaces a stored one (new engine run)', () => {
  const s = store({ [A.KEY]: 'old' });
  assert.strictEqual(A.resolve('new', s), 'new');
  assert.strictEqual(s.getItem(A.KEY), 'new');
});

test('no page token and nothing stored: no token', () => {
  assert.strictEqual(A.resolve('', store()), '');
});

test('storage that throws: the page token alone', () => {
  const bad = { getItem() { throw new Error('off'); }, setItem() { throw new Error('off'); } };
  assert.strictEqual(A.resolve('abc', bad), 'abc');
  assert.strictEqual(A.resolve('', bad), '');
});

test('forget removes the stored token', () => {
  const s = store({ [A.KEY]: 'abc' });
  A.forget(s);
  assert.strictEqual(s.getItem(A.KEY), null);
});

test('the launch key is removed from the address, everything else is kept', () => {
  assert.strictEqual(A.stripKey('http://127.0.0.1:47321/?k=abc'), '/');
  assert.strictEqual(A.stripKey('http://127.0.0.1:47321/?a=1&k=abc&b=2#x'), '/?a=1&b=2#x');
  assert.strictEqual(A.stripKey('http://127.0.0.1:47321/'), null);
  assert.strictEqual(A.stripKey('not a url'), null);
});

test('index.html loads auth.js first and explains how to open Strom', () => {
  const html = read('index.html');
  const auth = html.indexOf('<script src="auth.js">');
  assert.ok(auth > 0 && auth < html.indexOf('</head>'), 'auth.js in <head>');
  for (const s of ['look.js', 'tools.js', 'app.js']) assert.ok(auth < html.indexOf(`<script src="${s}">`), 'auth.js before ' + s);
  assert.match(html, /id="no-access"/);
  assert.match(html, /link printed in the terminal/);
  const css = read('app.css');
  assert.match(css, /#no-access\s*\{\s*display:\s*none/);
  assert.match(css, /html\.no-access body > :not\(#no-access\)\s*\{\s*display:\s*none/);
});

// auth.js as the page runs it: a window (browser or the Strom app's web view) with the token in the meta tag.
function runPage({ app = false, meta = '', stored } = {}) {
  const s = store(stored);
  const tag = { v: meta, getAttribute() { return this.v; }, setAttribute(k, v) { this.v = v; } };
  const classes = new Set();
  const win = {
    URL,
    document: {
      querySelector: (q) => (q.includes('strom-token') ? tag : null),
      documentElement: { classList: { add: (c) => classes.add(c) } }
    },
    location: { href: 'http://127.0.0.1:47321/?k=abc' },
    history: { state: null, replaceState() {} },
    sessionStorage: s
  };
  if (app) win.webkit = { messageHandlers: { strom: { postMessage() {} } } };
  win.window = win;
  vm.runInNewContext(read('auth.js'), win);
  return { win, s, tag, classes };
}

test('only the Strom app window keeps the token for a reload', () => {
  const s = store();
  assert.strictEqual(A.tokenStore({ sessionStorage: s }), null, 'a browser');
  assert.strictEqual(A.tokenStore({ webkit: {}, sessionStorage: s }), null, 'a web view that is not the Strom app');
  assert.strictEqual(A.tokenStore({ webkit: { messageHandlers: { strom: {} } }, sessionStorage: s }), s);
  assert.strictEqual(A.resolve('abc', null), 'abc');
});

// A Chromium browser writes sessionStorage to its profile on disk, where any program of the user could read it.
test('a browser window keeps the token in memory only', () => {
  const p = runPage({ meta: 'tok' });
  assert.strictEqual(p.win.StromAuth.token(), 'tok');
  assert.strictEqual(p.tag.v, 'tok');
  assert.strictEqual(p.s.getItem(A.KEY), null, 'the token must not reach sessionStorage');
  assert.ok(!p.classes.has('no-access'));
});

test('a browser reload has no token, and a token an older Strom stored is removed', () => {
  const p = runPage({ meta: '', stored: { [A.KEY]: 'old' } });
  assert.strictEqual(p.win.StromAuth.token(), '');
  assert.ok(p.classes.has('no-access'));
  assert.strictEqual(p.s.getItem(A.KEY), null);
});

test('in the Strom app the token survives a reload', () => {
  const p = runPage({ app: true, meta: 'tok' });
  assert.strictEqual(p.s.getItem(A.KEY), 'tok');
  const r = runPage({ app: true, meta: '', stored: { [A.KEY]: 'tok' } });
  assert.strictEqual(r.win.StromAuth.token(), 'tok');
  assert.ok(!r.classes.has('no-access'));
});

// A browser keeps the addresses of a window's frames in its session files on disk, so the PDF preview's frame must
// not carry the token (t=) there: in a browser app.js fetches the PDF with the token in a header and shows a blob:.
test('the PDF preview puts the token into no frame address in a browser', () => {
  const app = read('app.js');
  const at = app.indexOf("kind === 'pdf'");
  const pdf = app.slice(at, app.indexOf("kind === 'video'", at));
  assert.ok(at > 0 && pdf.length > 0, 'the PDF branch of the preview');
  const [shell, browser] = pdf.split('} else {');
  assert.match(shell, /window\.webkit\.messageHandlers\.strom/, 'rawUrl (t=) only in the Strom app');
  assert.doesNotMatch(browser, /rawUrl\(|\bt:\s*TOKEN|[?&]t=/);
  assert.match(browser, /'X-Strom-Token': TOKEN/);
  assert.match(browser, /createObjectURL/);
});
