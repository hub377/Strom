// node --test web/jstest/pilot.test.js   The Pilot's hands, without a camera.
'use strict';
const test = require('node:test'), assert = require('node:assert'), P = require('../static/pilot.js');
// a hand at (cx, cy) of a given size; fingers 'open' | 'fist' | 'point'; pinch = thumb on index tip
function hand(cx, cy, size, shape, pinched) {
  const s = size, p = [[cx, cy + s]]; // wrist below
  const up = (x, len) => [[cx + x, cy + s * 0.55], [cx + x, cy + s * (0.55 - 0.3 * len)], [cx + x, cy + s * (0.55 - 0.6 * len)], [cx + x, cy + s * (0.55 - 0.9 * len)]];
  const curl = (x) => [[cx + x, cy + s * 0.55], [cx + x, cy + s * 0.3], [cx + x, cy + s * 0.5], [cx + x, cy + s * 0.7]];
  const thumb = [[cx - 0.3 * s, cy + s * 0.8], [cx - 0.45 * s, cy + s * 0.6], [cx - 0.55 * s, cy + s * 0.4], [cx - 0.6 * s, cy + s * 0.2]];
  const fingers = [-0.2, 0, 0.2, 0.4].map((x, i) => (shape === 'open' || (shape === 'point' && i === 0)) ? up(x * s, 1.3) : curl(x * s));
  const pts = p.concat(thumb, ...fingers);
  pts[9] = [cx, cy];                                         // middle knuckle: the measure of the hand's size
  if (pinched) pts[4] = [pts[8][0] + 0.02 * s, pts[8][1]];
  return pts;
}
const types = (ev) => ev.map(e => e.type);
const run = (r, frames) => frames.flatMap(([hs, t]) => r.feed(hs, t));

test('pointing moves the light, and it follows the finger in direction', () => {
  const r = P.recognizer();
  const a = r.feed([hand(0.3, 0.5, 0.2, 'point')], 0).find(e => e.type === 'point');
  let b; for (let i = 1; i < 12; i++) b = r.feed([hand(0.7, 0.5, 0.2, 'point')], i * 33).find(e => e.type === 'point');
  assert.ok(a && b && b.x > a.x + 0.3 && Math.abs(b.y - a.y) < 0.05, JSON.stringify([a, b]));
});

test('a short pinch is a click; a pinch that moves drags and is not a click', () => {
  let r = P.recognizer();
  let ev = run(r, [[[hand(0.5, 0.5, 0.2, 'point')], 0], [[hand(0.5, 0.5, 0.2, 'point', true)], 100], [[hand(0.5, 0.5, 0.2, 'point')], 300]]);
  assert.deepEqual(types(ev).filter(t => t !== 'point'), ['grab', 'tap']);
  r = P.recognizer();
  ev = run(r, [[[hand(0.5, 0.5, 0.2, 'point', true)], 0], [[hand(0.56, 0.5, 0.2, 'point', true)], 60], [[hand(0.62, 0.5, 0.2, 'point', true)], 120], [[hand(0.62, 0.5, 0.2, 'point')], 200]]);
  const t = types(ev).filter(x => x !== 'point');
  assert.ok(t.includes('move') && t[t.length - 1] === 'drop' && !t.includes('tap'), t.join());
  const dx = ev.filter(e => e.type === 'move').reduce((s, e) => s + e.dx, 0);
  assert.ok(dx > 0.05, 'the list goes the way the hand goes');
});

test('a trembling pinch does not flicker between held and let go', () => {
  const r = P.recognizer(), frames = [];
  for (let i = 0; i < 20; i++) { const h = hand(0.5, 0.5, 0.2, 'point', true); h[4] = [h[8][0] + (i % 2 ? 0.05 : 0.065), h[8][1]]; frames.push([[h], i * 33]); }
  r.feed([hand(0.5, 0.5, 0.2, 'point', true)], -40);
  assert.ok(!types(run(r, frames)).some(t => t === 'tap' || t === 'drop' || t === 'grab'));
});

test('pinch and pull toward the camera opens, once', () => {
  const r = P.recognizer();
  const ev = run(r, [[[hand(0.5, 0.5, 0.2, 'point', true)], 0], [[hand(0.5, 0.5, 0.24, 'point', true)], 100], [[hand(0.5, 0.5, 0.28, 'point', true)], 200], [[hand(0.5, 0.5, 0.3, 'point', true)], 300], [[hand(0.5, 0.5, 0.3, 'point')], 400]]);
  assert.equal(types(ev).filter(t => t === 'pull').length, 1);
  assert.ok(!types(ev).includes('tap'));
});

test('two pinched hands moving apart come closer by the same factor', () => {
  const r = P.recognizer();
  r.feed([hand(0.4, 0.5, 0.15, 'point', true), hand(0.6, 0.5, 0.15, 'point', true)], 0);
  const ev = r.feed([hand(0.3, 0.5, 0.15, 'point', true), hand(0.7, 0.5, 0.15, 'point', true)], 33);
  const z = ev.find(e => e.type === 'zoom');
  assert.ok(z && Math.abs(z.f - 2) < 0.15 && !types(ev).includes('move'), JSON.stringify(ev));
});

test('an open palm pushed forward goes back, once; a still palm does nothing', () => {
  let r = P.recognizer(), ev = [];
  for (let i = 0; i < 8; i++) ev = ev.concat(r.feed([hand(0.5, 0.5, 0.18 + i * 0.012, 'open')], i * 40));
  assert.equal(types(ev).filter(t => t === 'push').length, 1);
  r = P.recognizer(); ev = [];
  for (let i = 0; i < 30; i++) ev = ev.concat(r.feed([hand(0.5, 0.5, 0.2, 'open')], i * 40));
  assert.ok(!types(ev).includes('push') && !types(ev).includes('grab'));
});

test('a fist freezes everything until the hand opens; a vanished hand lets go', () => {
  const r = P.recognizer(); let ev = [];
  for (let i = 0; i < 12; i++) ev = ev.concat(r.feed([hand(0.3 + i * 0.03, 0.5, 0.2, 'fist')], i * 40));
  assert.ok(ev.some(e => e.type === 'freeze' && e.on) && ev.filter(e => e.type === 'point').length <= 8);
  const after = r.feed([hand(0.9, 0.2, 0.2, 'fist')], 600);
  assert.deepEqual(after, []);
  assert.ok(r.feed([hand(0.5, 0.5, 0.2, 'open')], 700).some(e => e.type === 'freeze' && !e.on));
  r.feed([hand(0.5, 0.5, 0.2, 'point', true)], 800);
  assert.deepEqual(types(r.feed([], 900)), ['drop', 'gone']);
});

test('there is no voice', () => { assert.equal(P.command, undefined); });
