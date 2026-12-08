// node --test web/jstest/spacecam.test.js   The trackpad bridge of the Tree (E9) and the menu bar's state (WP N),
// with a fake shell: what the page sends to the app and what reaches the tree's frame.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const SC = require('../static/spacecam.js');

const STATIC = path.join(__dirname, '..', 'static');

// A window with the shell's message handler; posted collects what the page sent.
function fakeWindow(extra) {
  const posted = [];
  const plain = (m) => posted.push(JSON.parse(JSON.stringify(m)));   // objects of the other realm, as plain data
  const listeners = {};
  const win = {
    webkit: { messageHandlers: { strom: { postMessage: plain } } },
    document: {
      activeElement: null,
      documentElement: { classList: { add() {} } },
      addEventListener() {}
    },
    addEventListener: (n, f) => { (listeners[n] = listeners[n] || []).push(f); },
    performance: { now: () => win.__t || 0 },
    setTimeout: () => 0, clearTimeout() {},
    Promise, JSON, Map, Set, Date, Math, Error, Object, Array, String, Number, isFinite, CustomEvent: function () {}
  };
  win.window = win;
  Object.assign(win, extra || {});
  return { win, posted };
}
function load(file, win) {
  vm.runInNewContext(fs.readFileSync(path.join(STATIC, file), 'utf8'), win, { filename: file });
}

test('gestures from the shell are checked and bounded', () => {
  assert.strictEqual(SC.cleanGesture('scroll', 1, 2, 0, 'change'), null);          // not one the shell forwards
  assert.strictEqual(SC.cleanGesture('magnify', NaN, 2, 0.1, 'change'), null);
  assert.deepStrictEqual(SC.cleanGesture('swipe', 1, 2, -1, 'end'), { kind: 'swipe', x: 1, y: 2, value: -1, phase: 'end' });
  assert.strictEqual(SC.cleanGesture('swipe', 1, 2, 0.3, 'end').value, 1);
  assert.strictEqual(SC.cleanGesture('magnify', 1, 2, 7, 'change').value, 0.5);
  assert.strictEqual(SC.cleanGesture('rotate', 1, 2, -90, 'begin').value, -45);
  assert.strictEqual(SC.cleanGesture('smartMagnify', 1, 2, 3, 'odd').value, 0);
  assert.strictEqual(SC.cleanGesture('smartMagnify', 1, 2, 3, 'odd').phase, 'change');
  assert.deepStrictEqual(SC.toFrame(100, 80, { left: 0, top: 36 }), [100, 44]);
});

test('a gesture reaches the open tree in its frame\'s coordinates, and nothing when it is closed', () => {
  const got = [];
  let open = true;
  const frame = {
    getBoundingClientRect: () => ({ left: 0, top: 36 }),
    contentWindow: { StromSpaceCam: { gesture: (...a) => { got.push(a); return true; } } }
  };
  const { win } = fakeWindow({ stromTree: { isOpen: () => open, frame: () => frame } });
  load('spacecam.js', win);
  assert.strictEqual(win.StromSpaceCam.gesture('smartMagnify', 200, 136, 0, 'end'), true);
  assert.deepStrictEqual(got[0], ['smartMagnify', 200, 100, 0, 'end']);
  assert.strictEqual(win.StromSpaceCam.gesture('nonsense', 200, 136, 0, 'end'), false);
  open = false;
  assert.strictEqual(win.StromSpaceCam.gesture('swipe', 200, 136, 1, 'end'), false);
  assert.strictEqual(got.length, 1);
});

test('the shell is told when the tree opens and closes, once each time', () => {
  const { win, posted } = fakeWindow({ GestureEvent: function () {} });
  load('spacecam.js', win);
  win.StromSpaceCam.setActive(true);
  win.StromSpaceCam.setActive(true);
  win.StromSpaceCam.setActive(false);
  assert.deepStrictEqual(posted, [{ cmd: 'spacecam', active: true, pinch: false }, { cmd: 'spacecam', active: false, pinch: false }]);
  // without Safari's gesture events the page asks the shell for pinch and twist too
  const b = fakeWindow();
  load('spacecam.js', b.win);
  b.win.StromSpaceCam.setActive(true);
  assert.deepStrictEqual(b.posted, [{ cmd: 'spacecam', active: true, pinch: true }]);
});

test('haptics: known kinds only, never a burst', () => {
  const { win, posted } = fakeWindow();
  load('spacecam.js', win);
  win.__t = 1000; win.StromSpaceCam.haptic('tick');
  win.__t = 1010; win.StromSpaceCam.haptic('thud');                  // 10 ms later: dropped
  win.__t = 1100; win.StromSpaceCam.haptic('rm -rf');                 // unknown: a tick
  assert.deepStrictEqual(posted, [{ cmd: 'haptic', kind: 'tick' }, { cmd: 'haptic', kind: 'tick' }]);
});

test('in a browser (no shell) every call is a quiet no-op', () => {
  const { win } = fakeWindow();
  delete win.webkit;
  load('spacecam.js', win);
  assert.strictEqual(win.StromSpaceCam.setActive(true), false);
  assert.strictEqual(win.StromSpaceCam.haptic('tick'), false);
  assert.strictEqual(win.StromSpaceCam.gesture('swipe', 1, 1, 1, 'end'), false);
});

// ---- WP N: the menu bar's state (native.js menuState) --------------------------------------------------------------
function nativeWindow(commands, active) {
  const { win, posted } = fakeWindow();
  win.strom = { commands: () => commands, whenReady: new Promise(() => {}) };
  win.document.activeElement = active || null;
  load('native.js', win);
  return { win, posted };
}

test('menuState lists the commands that do not apply now', () => {
  const cmds = [
    { id: 'copy', enabled: () => false }, { id: 'paste', enabled: () => true }, { id: 'refresh' },
    { id: 'trash', enabled: () => false }
  ];
  const { win } = nativeWindow(cmds);
  const st = win.stromNative.menuState();
  assert.deepStrictEqual(Array.from(st.disabled), ['copy', 'trash']);
  assert.strictEqual(st.edit, false);
});

test('menuState: a text field of the page, also inside the tree\'s frame, makes the Edit items WebKit\'s', () => {
  const input = { tagName: 'INPUT', type: 'search', readOnly: false };
  assert.strictEqual(nativeWindow([], input).win.stromNative.menuState().edit, true);
  const frameWithField = { tagName: 'IFRAME', contentDocument: { activeElement: input } };
  assert.strictEqual(nativeWindow([], frameWithField).win.stromNative.menuState().edit, true);
  const frameWithCanvas = { tagName: 'IFRAME', contentDocument: { activeElement: { tagName: 'CANVAS' } } };
  assert.strictEqual(nativeWindow([], frameWithCanvas).win.stromNative.menuState().edit, false);
  // and run() then lets AppKit copy the text instead of copying the selected files
  const ran = [];
  const { win } = nativeWindow([{ id: 'copy', run: () => ran.push('copy') }], frameWithField);
  assert.strictEqual(win.stromNative.run('copy', null, false), 'native');
  assert.deepStrictEqual(ran, []);
});

test('menuState survives a command whose check throws', () => {
  const { win } = nativeWindow([{ id: 'x', enabled: () => { throw new Error('boom'); } }]);
  assert.deepStrictEqual(Array.from(win.stromNative.menuState().disabled), []);
});
