// node --test web/jstest/cloud.test.js   Sidebar section "Cloud" (iCloud Drive + ~/Library/CloudStorage providers):
// its icons, its title (hide / Settings › Sidebar › Hidden sections), the Settings checkbox and the Finder favorite dedup.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const G = require('../static/glass.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

function loadIcons() {
  let sprite = '';
  const holder = { set innerHTML(v) { sprite = v; }, get firstChild() { return {}; } };
  const win = { document: { createElement: () => holder, body: { prepend() {} } } };
  win.window = win;
  vm.runInNewContext(read('icons.js'), win, { filename: 'icons.js' });
  return { I: win.StromIcons, sprite: () => sprite };
}

test('cloud providers get the generic cloud icon, iCloud Drive keeps its own', () => {
  const { I, sprite } = loadIcons();
  assert.strictEqual(I.place('cloud'), 'ft-cloud');
  assert.strictEqual(I.place('icloud'), 'ft-icloud');
  assert.match(sprite(), /<symbol id="ft-cloud" viewBox="0 0 16 16">/);
  assert.strictEqual(G.PLACE_SYMBOLS['ft-cloud'], 'cloud');
  assert.strictEqual(G.PLACE_SYMBOLS['ft-icloud'], 'icloud');
});

test('the Cloud section has a title, a Settings checkbox and can be turned off', () => {
  const app = read('app.js');
  assert.match(app, /SECTION_TITLES = \{[^}]*\bcloud: 'Cloud'/, 'title (also the label in Hidden sections)');
  assert.match(app, /sec\.id !== 'cloud' \|\| settingVal\('showCloud'\) !== false/, 'Settings › Sidebar › Cloud storage');
  assert.match(app, /ch\('showCloud'\)/, 'the sidebar is rebuilt when the setting changes');
  const tools = read('tools.js');
  assert.match(tools, /checkbox\('set-cloud', 'showCloud', 'Cloud storage'\)/);
  assert.match(tools, /showCloud: true/, 'default on');
});

test('a Finder favorite iCloud Drive is not shown twice while the Cloud section shows it', () => {
  const app = read('app.js');
  assert.match(app, /it\.special === 'icloud' && cloud\.has\(it\.path\)\) continue/);
  assert.match(app, /const cloudOn = \(\) => settingVal\('showCloud'\) !== false && !isSectionHidden\('cloud'\)/);
});
