// node --test web/jstest/mask.test.js   Multi-Rename mask parity (web/static/tools.js computeRename): the vectors in
// mask-vectors.json are shared with the Go engine (internal/fsapi/rename_mask_vectors_test.go), so both give the same names.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// tools.js is a page script: run it in a sandbox whose DOM swallows everything; only the pure engine is used.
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
vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'static', 'tools.js'), 'utf8'), page, { filename: 'tools.js' });
const { computeRename } = page.StromTools._mr;

const { vectors } = JSON.parse(fs.readFileSync(path.join(__dirname, 'mask-vectors.json'), 'utf8'));

function run(v) {
  const dir = v.dir || '/Users/demo/Documents';
  const join = (n) => (dir === '/' ? '/' + n : dir + '/' + n);
  const list = [];
  for (let i = 0; i < (v.index || 0); i++) list.push({ name: 'pad-' + i + '.bin', path: join('pad-' + i + '.bin') });
  const e = { name: v.name, path: join(v.name), isDir: !!v.isDir, mtime: v.mtime ? Date.parse(v.mtime) : 0 };
  list.push(e);
  const o = Object.assign({}, v.options);
  if ('find' in o) { o.search = o.find; delete o.find; }
  if ('case' in o) { o.caseMode = o.case; delete o.case; }
  if (v.meta) o.meta = new Map([[e.path, v.meta]]);
  const res = computeRename(list, o, []);
  return { row: res.rows[res.rows.length - 1], reError: res.reError };
}

test('the vector file has vectors', () => {
  assert.ok(vectors.length >= 50, vectors.length + ' vectors');
});

for (const [i, v] of vectors.entries()) {
  test(`vector ${i}: ${JSON.stringify(v.options)} on ${JSON.stringify(v.name)}`, () => {
    const { row, reError } = run(v);
    assert.strictEqual(row.name, v.expected);
    if ('conflict' in v) assert.strictEqual(row.problem, v.conflict);
    assert.strictEqual(!!reError, !!v.reError, 'reError ' + JSON.stringify(reError));
  });
}
