/*
 * spacecam.js: the trackpad bridge of the Tree (E9, PLAN 1.3.0). The macOS shell forwards what a web page never
 * sees, AppKit's smart zoom (a two-finger double tap), force click and swipe, and, only where the page has no
 * gesture events of its own, pinch and twist, to
 *
 *   StromSpaceCam.gesture(kind, x, y, value, phase)
 *     kind  'smartMagnify' | 'quickLook' | 'swipe' | 'magnify' | 'rotate'
 *     x, y  CSS px in the window; value: swipe -1 left / 1 right, magnify the change of scale (0.02 = 2 % closer),
 *           rotate degrees clockwise since the last call; phase 'begin' | 'change' | 'end'
 *
 * and this file hands them to the tree's frame (its own window.StromSpaceCam, tree.js). The tree asks for the
 * trackpad's haptics through StromSpaceCam.haptic(kind) ('tick' on settling on a branch, 'thud' on pruning one,
 * 'level' on changing the face). setActive(open) tells the shell whether the tree is open: only then does it take
 * those gestures from WebKit, so force click looks a word up and smart zoom does what it did everywhere else.
 * No permission is needed for any of it. In a browser there is no shell: every call is a safe no-op.
 */
(function (root) {
  'use strict';
  var KINDS = ['smartMagnify', 'quickLook', 'swipe', 'magnify', 'rotate'];
  var PHASES = ['begin', 'change', 'end'];
  var HAPTICS = ['tick', 'thud', 'level'];
  var HAPTIC_GAP = 40;          // ms: the trackpad cannot tell faster taps apart, and a burst would only buzz

  function handler() {
    try { return root.webkit.messageHandlers.strom || null; } catch (e) { return null; }
  }
  function post(msg) {
    var h = handler();
    if (!h) return false;
    try { h.postMessage(msg); return true; } catch (e) { return false; }
  }
  function finite(v) { return typeof v === 'number' && isFinite(v); }

  // The shell's arguments, checked: an unknown kind or a point that is not a number is dropped; value is bounded
  // (a pinch step of more than 50 % or a twist of more than 45° in one event is not a gesture, it is a bug).
  function cleanGesture(kind, x, y, value, phase) {
    if (KINDS.indexOf(kind) < 0 || !finite(x) || !finite(y)) return null;
    var v = finite(value) ? value : 0;
    if (kind === 'swipe') v = v < 0 ? -1 : 1;
    else if (kind === 'magnify') v = Math.max(-0.5, Math.min(0.5, v));
    else if (kind === 'rotate') v = Math.max(-45, Math.min(45, v));
    else v = 0;
    return { kind: kind, x: x, y: y, value: v, phase: PHASES.indexOf(phase) >= 0 ? phase : 'change' };
  }

  // A point of the window in the coordinates of a frame whose box is rect (getBoundingClientRect()).
  function toFrame(x, y, rect) {
    var r = rect || { left: 0, top: 0 };
    return [x - (r.left || 0), y - (r.top || 0)];
  }

  // Whether the shell must send pinch and twist itself: only where WebKit gives the page no gesture events.
  function needsPinch(win) { return typeof (win || root).GestureEvent === 'undefined'; }

  var lastActive = '';
  function setActive(open) {
    var on = !!open, pinch = on && needsPinch();
    var key = on + ':' + pinch;
    if (key === lastActive) return false;
    lastActive = key;
    return post({ cmd: 'spacecam', active: on, pinch: pinch });
  }

  var lastHaptic = -1e9;
  function now() { return root.performance && root.performance.now ? root.performance.now() : Date.now(); }
  function haptic(kind) {
    var k = HAPTICS.indexOf(kind) >= 0 ? kind : 'tick', t = now();
    if (t - lastHaptic < HAPTIC_GAP) return false;
    lastHaptic = t;
    return post({ cmd: 'haptic', kind: k });
  }

  function treeFrame() {
    var tv = root.stromTree;
    if (!tv || typeof tv.isOpen !== 'function' || !tv.isOpen() || typeof tv.frame !== 'function') return null;
    return tv.frame() || null;
  }
  // → true when the tree took the gesture
  function gesture(kind, x, y, value, phase) {
    var g = cleanGesture(kind, x, y, value, phase);
    var f = g && treeFrame();
    if (!f) return false;
    var w = null;
    try { w = f.contentWindow; } catch (e) { w = null; }
    var cam = w && w.StromSpaceCam;
    if (!cam || typeof cam.gesture !== 'function') return false;
    var p = toFrame(g.x, g.y, f.getBoundingClientRect ? f.getBoundingClientRect() : null);
    try { return !!cam.gesture(g.kind, p[0], p[1], g.value, g.phase); } catch (e) { return false; }
  }

  var api = { gesture: gesture, haptic: haptic, setActive: setActive, cleanGesture: cleanGesture, toFrame: toFrame,
    needsPinch: needsPinch, KINDS: KINDS, HAPTICS: HAPTICS };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root && root.document) root.StromSpaceCam = api;
})(typeof window !== 'undefined' ? window : this);
