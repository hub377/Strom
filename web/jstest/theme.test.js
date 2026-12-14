// node --test web/jstest/theme.test.js   Appearance: System / Light / Dark (web/static/theme.js).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const T = require('../static/theme.js');

const ALWAYS = '(min-width: 0px)';
const NEVER = '(max-width: 0px) and (min-width: 1px)';

test('System leaves every media query as it was written', () => {
  assert.strictEqual(T.mediaFor('(prefers-color-scheme: dark)', 'system'), '(prefers-color-scheme: dark)');
  assert.strictEqual(T.mediaFor('(prefers-contrast: more) and (prefers-color-scheme: dark)', 'system'), '(prefers-contrast: more) and (prefers-color-scheme: dark)');
});

test('Dark turns the dark rules on, Light turns them off', () => {
  assert.strictEqual(T.mediaFor('(prefers-color-scheme: dark)', 'dark'), ALWAYS);
  assert.strictEqual(T.mediaFor('(prefers-color-scheme: dark)', 'light'), NEVER);
  assert.strictEqual(T.mediaFor('(prefers-color-scheme:dark)', 'dark'), ALWAYS);
});

test('rules for light-only follow the other way round', () => {
  assert.strictEqual(T.mediaFor('(prefers-color-scheme: light)', 'dark'), NEVER);
  assert.strictEqual(T.mediaFor('(prefers-color-scheme: light)', 'light'), ALWAYS);
});

test('other conditions in the same query are kept', () => {
  assert.strictEqual(T.mediaFor('(prefers-contrast: more) and (prefers-color-scheme: dark)', 'dark'), '(prefers-contrast: more) and ' + ALWAYS);
  assert.strictEqual(T.mediaFor('(max-width: 700px)', 'dark'), '(max-width: 700px)');
});

test('an unknown mode is treated as System', () => {
  assert.strictEqual(T.normalize('bogus'), 'system');
  assert.strictEqual(T.normalize(undefined), 'system');
  assert.strictEqual(T.normalize('dark'), 'dark');
});

// a tiny stand-in for a document with style sheets (CSSMediaRule inside @supports too)
function fakeDoc() {
  const media = (text) => ({ media: { mediaText: text }, cssRules: [{ selectorText: ':root' }] });
  const dark = media('(prefers-color-scheme: dark)');
  const nested = media('(prefers-color-scheme: dark)');
  const supports = { conditionText: '(color: AccentColor)', cssRules: [nested] };
  const plain = { selectorText: 'body' };
  const attrs = {};
  const doc = {
    documentElement: {
      setAttribute: (k, v) => { attrs[k] = String(v); },
      removeAttribute: (k) => { delete attrs[k]; },
      getAttribute: (k) => (k in attrs ? attrs[k] : null)
    },
    styleSheets: [{ cssRules: [plain, dark, supports] }, { get cssRules() { throw new Error('cross-origin'); } }]
  };
  return { doc, dark, nested, attrs };
}

test('apply rewrites every dark rule, also nested ones, and marks the page', () => {
  const { doc, dark, nested, attrs } = fakeDoc();
  T.apply(doc, 'dark');
  assert.strictEqual(dark.media.mediaText, ALWAYS);
  assert.strictEqual(nested.media.mediaText, ALWAYS);
  assert.strictEqual(attrs['data-theme'], 'dark');
  T.apply(doc, 'light');
  assert.strictEqual(dark.media.mediaText, NEVER);
  assert.strictEqual(attrs['data-theme'], 'light');
});

test('back to System restores the original queries and removes the mark', () => {
  const { doc, dark, nested, attrs } = fakeDoc();
  T.apply(doc, 'dark');
  T.apply(doc, 'system');
  assert.strictEqual(dark.media.mediaText, '(prefers-color-scheme: dark)');
  assert.strictEqual(nested.media.mediaText, '(prefers-color-scheme: dark)');
  assert.ok(!('data-theme' in attrs));
});

test('apply survives a missing document', () => {
  assert.doesNotThrow(() => T.apply(null, 'dark'));
});

test('the appearance is kept for the first paint (localStorage strom.appearance), also for the tree frame', () => {
  const fs = require('node:fs'), path = require('node:path');
  const src = fs.readFileSync(path.join(__dirname, '..', 'static', 'theme.js'), 'utf8');
  assert.strictEqual(T.CACHE, 'strom.appearance');
  assert.match(src, /mode = normalize\(window\.localStorage\.getItem\(CACHE\)\)/, 'read before the first paint');
  assert.match(src, /if \(mode !== 'system'\) apply\(document, mode\)/, 'and applied at once');
  assert.match(src, /window\.localStorage\.setItem\(CACHE, mode\)/, 'kept when the setting changes');
  const sys = fs.readFileSync(path.join(__dirname, '..', 'static', 'system.js'), 'utf8');
  assert.match(sys, /if \(inTree\) \{ const t = read\(THEME_CACHE\); if \(t === 'light' \|\| t === 'dark'\) de\.setAttribute\('data-theme', t\); \}/, 'the tree frame takes it before its first paint');
});
