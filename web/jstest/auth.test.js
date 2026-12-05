// node --test web/jstest/auth.test.js   The page's credential (AD-1): web/static/auth.js keeps the page token in
// sessionStorage and removes the launch key from the address bar; the page explains how to open Strom without it.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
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
