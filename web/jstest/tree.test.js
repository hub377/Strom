// node --test web/jstest/tree.test.js   The pure parts of the tree: gestures, and what a branch is.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const G = require('../static/tree/strom-gestures.js');

test('trackpad or mouse, from one wheel event', () => {
  assert.strictEqual(G.wheelVote({ deltaMode: 1, deltaY: 3 }), 'mouse');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaX: 2, deltaY: -1 }), 'trackpad');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaX: 5, deltaY: 0 }), 'trackpad');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: -4, wheelDeltaY: 12 }), 'trackpad');       // Mac: wheelDelta = -3 x delta
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: 100, wheelDeltaY: -120 }), 'mouse');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: 4.000244140625, wheelDeltaY: -120 }), 'mouse');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: 2.5 }, 12), 'trackpad');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: 3 }, 16), 'trackpad');
  assert.strictEqual(G.wheelVote({ deltaMode: 0, deltaY: 0, deltaX: 100, shiftKey: true }), 'mouse');
});

test('axis lock: decided once, freed only by a clear change', () => {
  assert.strictEqual(G.axisLock(null, { x: 3, y: 1 }), null);
  assert.strictEqual(G.axisLock(null, { x: 20, y: 6 }), 'x');
  assert.strictEqual(G.axisLock(null, { x: 4, y: 30 }), 'y');
  assert.strictEqual(G.axisLock(null, { x: 15, y: 12 }), 'free');
  assert.strictEqual(G.axisLock('x', { x: 200, y: 80 }), 'x');      // noise while swiping sideways
  assert.strictEqual(G.axisLock('x', { x: 60, y: 120 }), 'free');   // the fingers really went up
});

test('gain: slow is 1:1, a flick is softened', () => {
  assert.strictEqual(G.gain(10), 10);
  assert.strictEqual(G.gain(-16), -16);
  assert.strictEqual(G.gain(56), 36);
  assert.strictEqual(G.gain(-56), -36);
});

test('the system glide after a flick is recognised', () => {
  const m = new G.MomentumSpotter();
  const fingers = [4, 9, 18, 30, 34, 29, 33];          // fingers on: up and down
  const glide = [31, 28, 25, 22, 19, 17, 15, 13, 11];  // fingers off: only shrinks, every frame
  let t = 0, on = false;
  fingers.forEach(d => { t += 16; on = m.feed(d, t, 16); assert.strictEqual(on, false); });
  const seen = glide.map(d => { t += 16; return m.feed(d, t, 16); });
  assert.deepStrictEqual(seen.slice(0, 3), [false, false, true], 'the third frame that only shrinks counts as the glide');
  assert.strictEqual(seen[seen.length - 1], true);
  t += 16; assert.strictEqual(m.feed(30, t, 16), false, 'fingers back on the trackpad end the glide');
});

test('a slow, deliberate move is not taken for the glide', () => {
  const m = new G.MomentumSpotter();
  let t = 0;
  [2, 3, 2, 3, 3, 2, 2, 3, 2, 2, 1, 2].forEach(d => { t += 16; assert.strictEqual(m.feed(d, t, 16), false); });
});

test('pinch from ctrl-wheel and from a mouse with ctrl', () => {
  assert.ok(G.pinchFromWheel(-5, 'trackpad') > 1);
  assert.ok(G.pinchFromWheel(5, 'trackpad') < 1);
  assert.strictEqual(G.pinchFromWheel(-400, 'trackpad'), 1.25);
  assert.strictEqual(G.pinchFromWheel(-100, 'mouse'), G.DEFAULTS.mouseStep);
});

test('two fingers: pinch or twist, decided once', () => {
  assert.strictEqual(G.lockTwo(1, 1.01, false), null);
  assert.strictEqual(G.lockTwo(1, 1.05, false), 'pinch');
  assert.strictEqual(G.lockTwo(5, 1.0, false), 'twist');
  assert.strictEqual(G.lockTwo(5, 1.0, true), null);
  assert.strictEqual(G.lockTwo(12, 1.0, true), 'twist');
});

test('a steady swipe is not taken for the glide', () => {
  const m = new G.MomentumSpotter();
  let t = 0;
  for (let i = 0; i < 20; i++) { t += 16; assert.strictEqual(m.feed(10, t, 16), false); }
});

// ---- what a branch is: folders, tags, kinds; nothing worked out from the files -------------------------------------
const SD = require('../static/tree/treedata.js');
test('experimental groupings are off: branches are folders, tags and kinds', () => {
  assert.strictEqual(SD.EXPERIMENTAL, false);
  assert.deepStrictEqual(SD.CATS.map(c => c.id), ['folder', 'label', 'kind']);
});
test('a folder branch is the first folder below the place, or the name the engine gives', () => {
  SD.PLACES.length = 0; SD.PLACES.push({ id: 'p0', name: 'Documents', root: '~/Documents' }, { id: 'p1', name: 'Desktop', root: '~/Desktop' });
  const f = (place, path, branch) => ({ place, path, branch, labels: [], people: [], kind: 'doc', topic: 0, name: 'a', ext: 'txt' });
  assert.strictEqual(SD.topFolder(f(0, '~/Documents/Payroll/2025')), 'Payroll');
  assert.strictEqual(SD.topFolder(f(0, '~/Documents/Payroll')), 'Payroll');
  assert.strictEqual(SD.topFolder(f(0, '~/Documents')), 'Documents');
  assert.strictEqual(SD.topFolder(f(1, '~/Desktop/Inbox/x/y')), 'Inbox');
  const data = { topics: [{ name: 'T' }] };
  assert.strictEqual(SD.keyOf(f(0, '~/Documents/Payroll/2025', 'Other folders'), 'folder', data), 'Other folders');
  assert.strictEqual(SD.keyOf(f(0, '~/Documents/Payroll/2025'), 'folder', data), 'Payroll');
  assert.strictEqual(SD.keyOf(Object.assign(f(0, '~/Documents'), { labels: ['Red', 'Blue'] }), 'label', data), 'Red');
  assert.strictEqual(SD.keyOf(f(0, '~/Documents'), 'label', data), 'No tag');
});
test('search looks at names, folders, tags, places and kinds, not at topics or people', () => {
  SD.PLACES.length = 0; SD.PLACES.push({ id: 'p0', name: 'Documents', root: '~/Documents' });
  const data = { topics: [{ name: 'Secretworkedouttopic' }] };
  const f = { place: 0, path: '~/Documents/Payroll', labels: ['Urgent'], people: ['Jana Novakova'], kind: 'sheet', topic: 0, name: 'Wage types', ext: 'xlsx' };
  const hit = q => SD.matches(f, SD.words(q), data);
  assert.ok(hit('wage') && hit('payroll') && hit('urgent') && hit('documents') && hit('xlsx'));
  assert.ok(!hit('secretworkedouttopic') && !hit('novakova'));
});
