// node --test web/jstest/menuhl.test.js   The one highlighted item of a menu (web/static/menuhl.js): mouse and
// keyboard share it, a submenu's parent keeps it, a resting pointer never takes it.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const HL = require('../static/menuhl.js');

const read = (f) => fs.readFileSync(path.join(__dirname, '..', 'static', f), 'utf8');

// a menu with painted items: `lit` is what the user sees highlighted on each level
function menu() {
  const lit = { root: new Set(), sub: new Set() };
  const hl = HL.create((level, item, on) => { if (on) lit[level].add(item); else lit[level].delete(item); });
  const seen = () => ({ root: [...lit.root], sub: [...lit.sub] });
  return { hl, seen };
}

test('a menu that has just opened shows no highlight', () => {
  const { hl, seen } = menu();
  hl.reset();
  assert.deepStrictEqual(seen(), { root: [], sub: [] });
  assert.strictEqual(hl.cur('root'), null);
});

test('the pointer highlights the item under it, one at a time, and nothing once it has left', () => {
  const { hl, seen } = menu();
  hl.point('root', 'Open');
  hl.point('root', 'Copy');
  assert.deepStrictEqual(seen().root, ['Copy']);
  hl.point('root', null);                       // a separator, a title or an item that is not offered
  assert.deepStrictEqual(seen().root, []);
  hl.point('root', 'Rename');
  hl.leave('root');
  assert.deepStrictEqual(seen(), { root: [], sub: [] });
});

test('mouse and keyboard move the same highlight', () => {
  const { hl, seen } = menu();
  hl.key('root', 'Open');
  hl.key('root', 'Copy');
  assert.deepStrictEqual(seen().root, ['Copy']);
  hl.point('root', 'Rename');                   // the mouse takes over
  assert.deepStrictEqual(seen().root, ['Rename']);
  hl.key('root', 'Move to Trash');              // and the keyboard takes it back from a resting pointer
  assert.deepStrictEqual(seen().root, ['Move to Trash']);
  assert.strictEqual(hl.cur('root'), 'Move to Trash');
});

test('the parent of an open submenu stays highlighted while the pointer is in the submenu', () => {
  const { hl, seen } = menu();
  hl.point('root', 'Tags');
  hl.subOpen('Tags');
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: [] });
  hl.leave('root');                              // on the way into the submenu
  assert.deepStrictEqual(seen().root, ['Tags']);
  hl.point('sub', 'Red');
  hl.point('sub', 'Blue');
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: ['Blue'] });
  hl.leave('sub');
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: [] });
});

test('another item under the pointer takes the highlight from the submenu parent at once; the submenu gives it back', () => {
  const { hl, seen } = menu();
  hl.point('root', 'Tags');
  hl.subOpen('Tags');
  hl.point('root', 'Compress');                  // crossing a neighbour on the way to the submenu
  assert.deepStrictEqual(seen().root, ['Compress']);
  hl.leave('root');
  hl.point('sub', 'Red');                        // arrived: the parent is the root level's item again
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: ['Red'] });
  hl.point('root', 'Compress');
  hl.subClose();
  assert.deepStrictEqual(seen(), { root: ['Compress'], sub: [] });
  assert.strictEqual(hl.parent(), null);
});

test('a submenu may open only for the item that is still highlighted', () => {
  const { hl } = menu();
  hl.point('root', 'Tags');
  assert.strictEqual(hl.mayOpenSub('Tags'), true);
  hl.point('root', 'Compress');                  // swept on before the delay ran out
  assert.strictEqual(hl.mayOpenSub('Tags'), false);
  hl.point('root', 'Tags');
  hl.leave('root');                              // or left the menu
  assert.strictEqual(hl.mayOpenSub('Tags'), false);
});

test('an open submenu closes after the delay unless the pointer went back to it or its parent', () => {
  const { hl } = menu();
  hl.point('root', 'Tags'); hl.subOpen('Tags');
  hl.point('root', 'Compress');
  assert.strictEqual(hl.mayCloseSub(), true);
  hl.leave('root'); hl.point('sub', 'Red');
  assert.strictEqual(hl.mayCloseSub(), false);
  hl.point('root', 'Tags');
  assert.strictEqual(hl.mayCloseSub(), false);
});

test('keyboard in a submenu: the first item on entering, the parent alone after closing', () => {
  const { hl, seen } = menu();
  hl.key('root', 'Tags');
  hl.subOpen('Tags');
  hl.key('sub', 'Red');
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: ['Red'] });
  hl.subClose();
  assert.deepStrictEqual(seen(), { root: ['Tags'], sub: [] });
});

test('reset forgets everything, also what the last menu left behind', () => {
  const { hl, seen } = menu();
  hl.point('root', 'Tags'); hl.subOpen('Tags'); hl.point('sub', 'Red');
  hl.reset();
  assert.deepStrictEqual(seen(), { root: [], sub: [] });
  assert.strictEqual(hl.parent(), null);
});

test('a mousemove at the place of the last one is the engine repeating itself, not the user', () => {
  let handler = null;
  const doc = { addEventListener: (type, fn, capture) => { assert.strictEqual(type, 'mousemove'); assert.strictEqual(capture, true); handler = fn; } };
  const p = HL.pointer(doc);
  const move = (x, y) => { const e = { clientX: x, clientY: y }; handler(e); return e; };
  assert.strictEqual(p.moved(move(10, 10)), true);
  assert.strictEqual(p.moved(move(10, 10)), false);   // WebKit after a scroll or a change under the pointer
  assert.strictEqual(p.moved(move(10, 11)), true);
  assert.deepStrictEqual(p.at(), { x: 10, y: 11 });
  assert.strictEqual(p.moved({ clientX: 1, clientY: 1 }), true);   // an event the tracker never saw counts as real
});

test('the page: one highlight class, no :hover and no second class that paints a menu item', () => {
  const html = read('index.html');
  assert.ok(html.indexOf('src="menuhl.js"') > 0 && html.indexOf('src="menuhl.js"') < html.indexOf('src="tools.js"'));
  for (const f of ['app.css', 'glass.css']) {
    const css = read(f).replace(/\/\*[\s\S]*?\*\//g, '');
    for (const rule of css.split('}')) {
      const sel = rule.split('{')[0];
      if (!/menu-item|view-opt/.test(sel)) continue;
      assert.doesNotMatch(sel, /:hover/, f + ': ' + sel.trim());
      if (/\.sub-open/.test(sel)) assert.doesNotMatch(rule, /background/, f + ': ' + sel.trim());
    }
  }
  assert.doesNotMatch(read('tools.css').replace(/\/\*[\s\S]*?\*\//g, ''), /\.usage-mi[^{,]*:hover/);
  const app = read('app.js');
  assert.match(app, /StromMenuHL\.create\(/);
  assert.match(app, /StromMenuHL\.mouse\.moved\(/);
});
