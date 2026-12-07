// node --test web/jstest/paths.test.js   Folder paths the user types in Settings are sent as typed: a folder name may
// end in a space ("Project Alpha "), and the engine keeps such paths exactly (QA2-01). Only a value of spaces alone
// counts as empty. Covers the new-window "Custom…" field (tools.js) and the watched-folder "Add" field (mind.js).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

// tools.js is a page script: run it in a sandbox whose DOM swallows everything.
function sink() {
  const f = function () {};
  return new Proxy(f, {
    get: (t, k) => (k === Symbol.toPrimitive ? () => '' : k === 'then' ? undefined : sink()),
    apply: () => sink(), construct: () => sink(), set: () => true
  });
}
const page = {
  document: sink(), localStorage: sink(), location: sink(), navigator: { language: 'en-US' },
  addEventListener() {}, matchMedia: () => ({ matches: false, addEventListener() {} }),
  setTimeout, clearTimeout, console, TextEncoder
};
page.window = page;
vm.createContext(page);
vm.runInContext(read('tools.js'), page, { filename: 'tools.js' });

test('typedPath keeps a trailing space and empties a value of spaces alone', () => {
  const typedPath = page.StromTools.typedPath;
  assert.strictEqual(typeof typedPath, 'function', 'StromTools.typedPath exists');
  assert.strictEqual(typedPath('/Users/demo/Documents/Project Alpha '), '/Users/demo/Documents/Project Alpha ');
  assert.strictEqual(typedPath(' ~/Project Alpha'), ' ~/Project Alpha');
  assert.strictEqual(typedPath('~/Projects'), '~/Projects');
  assert.strictEqual(typedPath('   '), '');
  assert.strictEqual(typedPath('\t'), '');
  assert.strictEqual(typedPath(''), '');
  assert.strictEqual(typedPath(undefined), '');
});

// The statement that commits each field, found by its id, must not trim the value it saves.
function commitCode(src, marker, len) {
  const i = src.indexOf(marker);
  assert.ok(i >= 0, 'found ' + marker);
  return src.slice(i, i + len);
}

test('the new-window Custom… field saves the path as typed', () => {
  const src = read('tools.js');
  const line = src.split('\n').find((l) => /const commitPath = \(\) =>/.test(l));
  assert.ok(line, 'commitPath found');
  assert.ok(/typedPath\(path\.value\)/.test(line), 'commitPath uses typedPath: ' + line.trim());
  assert.ok(!/path\.value\.trim\(\)/.test(line), 'commitPath does not trim: ' + line.trim());
});

test('the watched-folder Add field sends the path as typed', () => {
  const code = commitCode(read('mind.js'), "pushBtn('Add', { id: 'mind-root-add-btn'", 400);
  assert.ok(/const v = add\.value;/.test(code), 'Add keeps add.value as typed: ' + code.slice(0, 160));
  assert.ok(!/const v = add\.value\.trim\(\)/.test(code), 'Add does not trim the value it sends');
  assert.ok(/roots\.concat\(\[v\]\)/.test(code), 'Add sends v');
});
