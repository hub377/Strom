// node --test web/jstest/undo.test.js   Undo from the page (DESIGN §17.3): a menu item that names an undo
// entry sends that entry's id as `top`, so the engine undoes that entry or nothing; ⌘Z undoes the newest.
// app.js is one closure, so the functions under test are cut out of its source and run with stubs.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const APP = fs.readFileSync(path.join(__dirname, '..', 'static', 'app.js'), 'utf8');

// the source of `function <name>(…) {…}` (braces in its strings are balanced in these functions)
function cut(name) {
  const m = new RegExp('(async )?function ' + name + '\\(').exec(APP);
  assert.ok(m, name + ' is in app.js');
  let i = APP.indexOf('{', m.index), depth = 0;
  for (; i < APP.length; i++) {
    if (APP[i] === '{') depth++;
    else if (APP[i] === '}' && --depth === 0) break;
  }
  return APP.slice(m.index, i + 1);
}

function page(extra) {
  const ctx = Object.assign({
    posts: [], toasts: [],
    S: { undo: [{ id: 7, label: 'Rename “a.txt”' }] },
    cancelRename() {}, refreshUndo() {}, async afterUndo() {},
    toast(msg, kind) { ctx.toasts.push([msg, kind]); },
    async apiPost(url, body) { ctx.posts.push([url, body]); return { ok: true, label: 'Rename “a.txt”' }; },
  }, extra);
  vm.createContext(ctx);
  vm.runInContext('let undoBusy = false;\n' + cut('undo') + '\n' + cut('runMenuItem'), ctx);
  return ctx;
}

test('⌘Z, the toolbar and the palette undo the newest entry (no top)', async () => {
  const p = page();
  await p.undo();
  assert.deepStrictEqual(JSON.parse(JSON.stringify(p.posts)), [['/api/undo', {}]]);
});

test('the context menu item "Undo <label>" sends the id of the entry it names', async () => {
  const p = page();
  const picked = [];
  p.undo = (top) => { picked.push(top); };   // runMenuItem calls the page's undo
  p.runMenuItem({ action: 'undo', data: { top: 7 } }, {});
  assert.deepStrictEqual(picked, [7]);
  const q = page();
  await q.undo(7);
  assert.deepStrictEqual(JSON.parse(JSON.stringify(q.posts)), [['/api/undo', { top: 7 }]]);
});

test('the background menu builds its Undo item with the id of the entry in its label', () => {
  const menu = cut('openBackgroundMenu');
  const item = menu.split('\n').find((l) => l.includes("action: 'undo'"));
  assert.ok(item, 'the menu has an Undo item');
  assert.match(item, /label: S\.undo\.length \? `Undo \$\{S\.undo\[0\]\.label\}`/);
  assert.match(item, /data: S\.undo\.length \? \{ top: S\.undo\[0\]\.id \} : null/);
});

test('a refused undo (the history changed) shows the engine\'s message and undoes nothing else', async () => {
  const msg = 'The undo history has changed (an operation finished or a rule ran). Check the list and try again.';
  const p = page({ async apiPost(url, body) { p.posts.push([url, body]); const e = new Error(msg); e.status = 409; throw e; } });
  await p.undo(7);
  assert.strictEqual(p.posts.length, 1);
  assert.deepStrictEqual(p.toasts, [[msg, 'error']]);
});
