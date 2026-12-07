// node --test web/jstest/thumbs.test.js   Which items the icons view asks /api/thumb for (web/static/app.js
// wantsThumb): never an item that is only in the cloud, because making its thumbnail would download it (A-01).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// wantsThumb lives inside app.js's page closure: run its block (the THUMB_* constants and the function) alone.
const app = fs.readFileSync(path.join(__dirname, '..', 'static', 'app.js'), 'utf8');
const from = app.indexOf('  let THUMB_ANY = IS_MAC;');
const end = app.indexOf('\n  }\n', app.indexOf('  function wantsThumb(e) {', from)) + 5;
assert.ok(from > 0 && end > from, 'the thumbnail block of app.js');
const block = app.slice(from, end);

function wants(isMac) {
  const ctx = { IS_MAC: isMac, iconSize: () => 64, window: {} };
  vm.runInNewContext(block + '\nthis.wantsThumb = wantsThumb;', ctx);
  return ctx.wantsThumb;
}

test('downloaded items get a thumbnail as before', () => {
  const w = wants(true);
  assert.strictEqual(w({ name: 'a.jpg', ext: 'jpg' }), true);
  assert.strictEqual(w({ name: 'Deck.key', ext: 'key', isPackage: true }), true);
  assert.strictEqual(w({ name: 'Deck.key', ext: 'key', isPackage: true, cloud: 'local' }), true);
  assert.strictEqual(w({ name: 'Folder', isDir: true }), false);
});

test('items only in the cloud are not asked for, files and packages alike', () => {
  for (const isMac of [true, false]) {
    const w = wants(isMac);
    assert.strictEqual(w({ name: 'a.jpg', ext: 'jpg', cloud: 'cloud' }), false, 'image, mac=' + isMac);
    assert.strictEqual(w({ name: 'Deck.key', ext: 'key', isPackage: true, cloud: 'cloud' }), false, 'package, mac=' + isMac);
  }
});
