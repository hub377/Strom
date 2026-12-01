/*
 * strom-gestures.js: one place where a MacBook trackpad, a mouse, a touch screen, Safari's gesture events and the
 * macOS shell become the same few gestures. No drawing, no camera, no app state. window.StromGestures / module.exports.
 *
 *   var g = StromGestures.attach(surface, handlers, options)
 *
 * handlers (all optional; x, y are pixels inside the surface; info = { device, axis, momentum, source, phase }):
 *   move(dx, dy, x, y, kind, info)   what is under the fingers moves by (dx, dy). kind 'wheel' | 'drag' | 'touch' | 'glide'
 *   zoom(factor, x, y, kind, info)   closer (> 1) or further, about (x, y). kind 'wheel' | 'pinch'
 *   twist(degrees, x, y, info)       two fingers turned, clockwise positive, since the last call
 *   begin(gesture, info), end(gesture, info)   gesture 'pan' | 'pinch' | 'twist' | 'drag'
 *   click(x, y, ev), dbl(x, y), context(x, y), hover(x, y)   hover(-1, -1) when the pointer leaves
 *   claim(x, y, pointerType) -> { holdMs?, move(x, y), up(x, y, vx, vy), cancel() }   take a press as a drag of a thing
 *   grab(bool)                       the surface itself is being dragged
 *   idle()                           a wheel gesture has ended
 *   smart(x, y), quick(x, y), swipe(dir)   only from g.gesture(): what the macOS shell forwards (a page never sees these)
 *
 * What it does about the things that make a trackpad feel broken in a browser:
 *   - Trackpad or mouse? Decided per gesture from several signals (deltaMode, sideways deltas, wheelDelta = -3 x delta,
 *     notch-sized deltas, event cadence). A mouse wheel zooms by default; two fingers on a trackpad move.
 *   - Axis lock. A two-finger swipe is decided once as sideways, up/down or free, so a sideways swipe does not also
 *     climb. A clear change of direction frees the lock.
 *   - The system's glide (momentum after the fingers lift) is recognised and cut short, so a flick does not spin
 *     the view for a second. options.momentum: 'damp' (default), 'native' (pass it on), 'drop'.
 *   - A gain curve: slow moves are 1:1, fast flicks are softened.
 *   - Pinch from every source (ctrl-wheel in Chrome, Firefox and Edge; GestureEvent in Safari; two touches; the
 *     shell), never counted twice. Twist where the browser has it (Safari, touch, the shell).
 *   - Routing: options.route sends wheel and pinch over panels and bars to the surface, keeps real lists scrolling,
 *     and stops the browser from zooming the page or swiping back.
 *   - A mouse drag or a touch swipe glides on a little after release.
 *   - g.stats and g.log() say what was recognised; StromGestures.readout(g, parent) shows it live.
 */
(function (root) {
  'use strict';
  var DEFAULTS = {
    sessionGap: 160,        // ms of silence that ends a wheel gesture
    lockAt: 7,              // px of travel before the axis is decided
    lockRatio: 1.7,         // the stronger axis must lead by this much to lock
    unlockAt: 90,           // px the locked-out axis must collect, while leading, to free the lock
    gainKnee: 16,           // px per event moved 1:1
    gainSlope: 0.5,         // above the knee, this much of each further px
    momentum: 'damp',       // 'damp' | 'native' | 'drop'
    momentumTau: 110,       // ms: how quickly the system's glide is cut down when damped
    momentumRun: 3,         // events in a row that only shrink before it counts as the system's glide
    mouseWheel: 'zoom',     // what a mouse wheel does: 'zoom' | 'pan'
    mouseStep: 1.15,        // zoom per wheel notch
    pinchSpeed: 0.01,       // zoom per px of ctrl-wheel
    pinchLock: 0.03,        // |ln scale| that makes a two-finger gesture a pinch (trackpad)
    twistLock: 3,           // degrees that make it a twist (trackpad)
    touchPinchLock: 0.07, touchTwistLock: 9,
    slop: { mouse: 3, pen: 4, touch: 8 },
    dragInertia: true, inertiaTau: 260, inertiaMin: 260,   // ms; px/s below which there is no glide
    route: null             // { from: document, scrollable: '.scrolls', active: function () { return true; } }
  };

  function clamp(v, a, b) { return v < a ? a : (v > b ? b : v); }
  function merge(a, b) { var o = {}, k; for (k in a) o[k] = a[k]; if (b) for (k in b) o[k] = b[k]; return o; }

  // ---- pure helpers (tested in node) ------------------------------------------------------------------------------
  var NOTCH_MAC = 4.000244140625;
  // One wheel event's vote: 'mouse', 'trackpad' or null when it cannot tell. dt = ms since the previous wheel event.
  function wheelVote(e, dt) {
    if (e.deltaMode === 1 || e.deltaMode === 2) return 'mouse';
    var dx = e.deltaX || 0, dy = e.deltaY || 0;
    if (dx !== 0 && dy !== 0) return 'trackpad';                     // a wheel moves one axis
    if (dx !== 0 && !e.shiftKey) return 'trackpad';                  // sideways without shift: fingers
    var d = Math.abs(dy || dx), wd = e.wheelDeltaY != null && dy ? e.wheelDeltaY : (e.wheelDeltaX != null && dx ? e.wheelDeltaX : null);
    if (wd != null && wd !== 0 && Math.abs(Math.abs(wd) - 3 * d) < 0.01) return 'trackpad';   // Chrome and Safari on a Mac
    if (d >= 50 && Math.abs(d - Math.round(d)) < 1e-6) return 'mouse';                        // a notch: 100, 120, 53 …
    if (d >= 3.9 && Math.abs(d / NOTCH_MAC - Math.round(d / NOTCH_MAC)) < 1e-4) return 'mouse'; // Chrome on a Mac, a mouse
    if (d < 10 && dt != null && dt < 30) return 'trackpad';                                     // small and quick
    if (Math.abs(d - Math.round(d)) > 1e-6) return 'trackpad';
    return null;
  }
  // The axis a two-finger move keeps. acc = { x, y } travelled so far in this gesture (absolute), axis = current.
  function axisLock(axis, acc, o) {
    o = o || DEFAULTS;
    if (!axis) {
      if (acc.x + acc.y < o.lockAt) return null;
      if (acc.x > o.lockRatio * acc.y) return 'x';
      if (acc.y > o.lockRatio * acc.x) return 'y';
      return 'free';
    }
    if (axis === 'x' && acc.y > o.unlockAt && acc.y > acc.x) return 'free';
    if (axis === 'y' && acc.x > o.unlockAt && acc.x > acc.y) return 'free';
    return axis;
  }
  function gain(d, o) {
    o = o || DEFAULTS;
    var a = Math.abs(d);
    return a <= o.gainKnee ? d : (d < 0 ? -1 : 1) * (o.gainKnee + (a - o.gainKnee) * o.gainSlope);
  }
  // The system's glide: after the fingers lift the deltas only shrink, at an even pace. Feed |delta| per event.
  function MomentumSpotter(o) { this.o = o || DEFAULTS; this.reset(); }
  MomentumSpotter.prototype.reset = function () { this.run = 0; this.prev = 0; this.peak = 0; this.on = false; this.since = 0; };
  MomentumSpotter.prototype.feed = function (mag, t, dt) {
    if (this.on) {
      if (mag > this.prev * 1.25 + 0.5) { this.reset(); this.prev = mag; this.peak = mag; return false; }   // fingers again
      this.prev = mag; return true;
    }
    if (mag > this.peak) this.peak = mag;
    var same = this.prev > 0 && Math.abs(mag - this.prev) <= 0.01;
    if (this.prev > 0 && mag < this.prev - 0.01 && this.peak >= 6 && (dt == null || dt < 120)) this.run++;   // only shrinking, without a pause
    else if (!same) this.run = 0;            // a steady swipe (the same step again) neither counts nor resets
    this.prev = mag;
    if (this.run >= this.o.momentumRun) { this.on = true; this.since = t; }
    return this.on;
  };
  function pinchFromWheel(dy, device, o) {
    o = o || DEFAULTS;
    if (device === 'mouse') return dy < 0 ? o.mouseStep : (dy > 0 ? 1 / o.mouseStep : 1);
    return clamp(Math.exp(-clamp(dy, -40, 40) * o.pinchSpeed), 0.8, 1.25);
  }
  function lockTwo(rotDeg, scale, touch, o) {
    o = o || DEFAULTS;
    var l = Math.abs(Math.log(scale));
    if (l >= (touch ? o.touchPinchLock : o.pinchLock)) return 'pinch';
    if (Math.abs(rotDeg) >= (touch ? o.touchTwistLock : o.twistLock)) return 'twist';
    return null;
  }
  function wheelUnits(mode, H) { return mode === 1 ? 16 : (mode === 2 ? H : 1); }

  // ---- attach -----------------------------------------------------------------------------------------------------
  function attach(el, h, options) {
    var o = merge(DEFAULTS, options), doc = el.ownerDocument || root.document, win = doc.defaultView || root;
    var rect = { left: 0, top: 0 }, H = 1, measured = -1e9;
    var ses = null, webkit = null, two = null, drag = null, glide = null, lastTap = null, idleTimer = 0, lastWheelT = 0;
    var pointers = new Map(), spot = new MomentumSpotter(o), logBuf = [], listeners = [];
    var g = {
      twoFinger: false,
      stats: { device: '-', gesture: '-', axis: '-', momentum: false, source: '-', events: 0, rate: 0, safariGestures: false, nativeBridge: false, touch: false, last: '' },
      onstat: null
    };
    function now() { return (win.performance || Date).now(); }
    function measure(force) { if (!force && now() - measured < 300) return; var r = el.getBoundingClientRect(); rect.left = r.left; rect.top = r.top; H = r.height || 1; measured = now(); }
    function loc(cx, cy) { return [cx - rect.left, cy - rect.top]; }
    function on(target, type, fn, opt) { target.addEventListener(type, fn, opt); listeners.push([target, type, fn, opt]); }
    var rateN = 0, rateT = 0;
    function note(gesture, info, extra) {
      var s = g.stats; s.events++; rateN++;
      var t = now(); if (t - rateT > 1000) { s.rate = Math.round(rateN * 1000 / Math.max(1, t - rateT)); rateN = 0; rateT = t; }
      if (gesture) s.gesture = gesture;
      if (info) { if (info.device) s.device = info.device; s.axis = info.axis || '-'; s.momentum = !!info.momentum; if (info.source && /pinch|zoom|twist/.test(gesture || '')) s.source = info.source; }
      s.last = (gesture || '') + (extra ? ' ' + extra : '');
      logBuf.push([Math.round(t), gesture || '', info && info.device || '', info && info.axis || '', info && info.momentum ? 1 : 0, extra || '']);
      if (logBuf.length > 400) logBuf.splice(0, 100);
      if (g.onstat) g.onstat(s);
    }
    function stopGlide() { if (glide) { win.cancelAnimationFrame(glide.raf); glide = null; } }
    function idle() { clearTimeout(idleTimer); idleTimer = setTimeout(endSession, o.sessionGap); }
    function endSession() {
      if (!ses) return;
      var s = ses; ses = null; spot.reset();
      if (s.kind && h.end) h.end(s.kind, s.info);
      if (h.idle) h.idle();
      note('end ' + (s.kind || 'wheel'), s.info);
    }

    // -- wheel: two fingers on a trackpad, a mouse wheel, and ctrl-wheel pinches --
    function wheel(e, cx, cy) {
      measure();
      var t = now(), dt = lastWheelT ? t - lastWheelT : null; lastWheelT = t;
      var pinch = e.ctrlKey || e.metaKey, gap = dt == null || dt > o.sessionGap;
      if (ses && (gap || ses.pinch !== pinch)) { clearTimeout(idleTimer); endSession(); }
      var vote = wheelVote(e, gap ? null : dt);
      if (!ses) {
        stopGlide();
        ses = { pinch: pinch, device: vote || 'trackpad', acc: { x: 0, y: 0 }, axis: null, kind: null, info: null, t0: t };
      } else if (vote === 'trackpad' && ses.device !== 'trackpad') ses.device = 'trackpad';    // a later event can tell better
      var p = loc(cx, cy), u = wheelUnits(e.deltaMode, H), dx = (e.deltaX || 0) * u, dy = (e.deltaY || 0) * u;
      if (e.shiftKey && !dx) { dx = dy; dy = 0; }
      if (webkit && pinch) { idle(); return; }       // Safari already reports this pinch as a GestureEvent
      if (pinch) {
        var info = { device: ses.device, source: ses.device === 'mouse' ? 'ctrl-wheel (mouse)' : 'ctrl-wheel', phase: ses.kind ? 'change' : 'begin' };
        if (!ses.kind) { ses.kind = 'pinch'; ses.info = info; if (h.begin) h.begin('pinch', info); }
        var f = pinchFromWheel(dy, ses.device, o);
        if (f !== 1 && h.zoom) h.zoom(f, p[0], p[1], 'wheel', info);
        note('pinch', info, 'x' + f.toFixed(3));
        idle(); return;
      }
      if (ses.device === 'mouse' && o.mouseWheel === 'zoom' && !e.shiftKey) {
        var mi = { device: 'mouse', source: 'wheel', phase: ses.kind ? 'change' : 'begin' };
        if (!ses.kind) { ses.kind = 'pinch'; ses.info = mi; if (h.begin) h.begin('pinch', mi); }
        var steps = clamp(Math.abs(dy) / 100, 0.25, 3), fm = Math.pow(o.mouseStep, steps * (dy < 0 ? 1 : -1));
        if (dy && h.zoom) h.zoom(fm, p[0], p[1], 'wheel', mi);
        note('zoom', mi, 'x' + fm.toFixed(3));
        idle(); return;
      }
      // two fingers move: axis lock, the system's glide, the gain curve
      var mag = Math.hypot(dx, dy), mom = ses.device === 'trackpad' && spot.feed(mag, t, gap ? null : dt);
      if (!mom) { ses.acc.x += Math.abs(dx); ses.acc.y += Math.abs(dy); ses.axis = axisLock(ses.axis, ses.acc, o); }
      var ax = ses.axis || 'free';
      if (ax === 'x') dy = 0; else if (ax === 'y') dx = 0;
      if (mom) {
        if (o.momentum === 'drop') { note('glide dropped', { device: ses.device, axis: ax, momentum: true }); idle(); return; }
        if (o.momentum === 'damp') { var k = Math.exp(-(t - spot.since) / o.momentumTau); dx *= k; dy *= k; }
      }
      if (ses.device === 'trackpad') { dx = gain(dx, o); dy = gain(dy, o); }
      var pi = { device: ses.device, axis: ax, momentum: mom, source: 'wheel', phase: ses.kind ? 'change' : 'begin' };
      if (!ses.kind) { ses.kind = 'pan'; ses.info = pi; if (h.begin) h.begin('pan', pi); }
      ses.info = pi;
      if ((dx || dy) && h.move) h.move(-dx, -dy, p[0], p[1], 'wheel', pi);
      note('pan', pi, Math.round(-dx) + ',' + Math.round(-dy));
      idle();
    }
    on(el, 'wheel', function (e) { e.preventDefault(); wheel(e, e.clientX, e.clientY); }, { passive: false });

    // -- Safari: pinch and twist as GestureEvents --
    function twoStep(st, scale, rot, x, y, touch, info) {
      if (!st.mode) {
        st.mode = lockTwo(rot, scale, touch, o);
        if (!st.mode) return;
        info.phase = 'begin'; if (h.begin) h.begin(st.mode, info);    // st.scale and st.rot are still 1 and 0: nothing before the decision is lost
      }
      if (st.mode === 'pinch') { var f = scale / st.scale; if (f !== 1 && h.zoom) h.zoom(f, x, y, 'pinch', info); st.scale = scale; note('pinch', info, 'x' + f.toFixed(3)); }
      else { var d = rot - st.rot; if (d && h.twist) h.twist(d, x, y, info); st.rot = rot; note('twist', info, d.toFixed(1) + '°'); }
    }
    function gStart(e) { e.preventDefault(); measure(true); stopGlide(); g.stats.safariGestures = true; webkit = { mode: null, scale: 1, rot: 0 }; g.twoFinger = true; }
    function gChange(e) {
      e.preventDefault(); if (!webkit) return;
      var p = loc(e.clientX || rect.left + el.clientWidth / 2, e.clientY || rect.top + H / 2);
      twoStep(webkit, e.scale || 1, e.rotation || 0, p[0], p[1], false, { device: 'trackpad', source: 'Safari gesture', phase: 'change' });
    }
    function gEnd(e) { e.preventDefault(); if (webkit && webkit.mode && h.end) h.end(webkit.mode, { device: 'trackpad', source: 'Safari gesture' }); webkit = null; g.twoFinger = false; if (h.idle) h.idle(); }
    on(el, 'gesturestart', gStart); on(el, 'gesturechange', gChange); on(el, 'gestureend', gEnd);

    // -- pointers: mouse and pen drags, one and two touches --
    function pair() { var a = null, b = null; pointers.forEach(function (p) { if (p.type === 'touch') { if (!a) a = p; else if (!b) b = p; } }); return b ? [a, b] : null; }
    function metrics(pr) { var dx = pr[1].x - pr[0].x, dy = pr[1].y - pr[0].y; return { d: Math.hypot(dx, dy) || 1, a: Math.atan2(dy, dx) * 180 / Math.PI, cx: (pr[0].x + pr[1].x) / 2, cy: (pr[0].y + pr[1].y) / 2 }; }
    function endDrag(cancelled) {
      if (!drag) return;
      clearTimeout(drag.holdTimer);
      if (drag.claim && drag.active && cancelled) drag.claim.cancel();
      if (drag.grab && h.grab) h.grab(false);
      if (drag.grab && h.end) h.end('drag', { device: drag.type });
      drag = null;
    }
    on(el, 'pointerdown', function (e) {
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      measure(true); stopGlide();
      var p = loc(e.clientX, e.clientY);
      pointers.set(e.pointerId, { x: p[0], y: p[1], type: e.pointerType });
      try { el.setPointerCapture(e.pointerId); } catch (x) { /* synthetic event */ }
      if (e.pointerType === 'touch') {
        g.stats.touch = true;
        var pr = pair();
        if (pr) { endDrag(true); var m = metrics(pr); two = { mode: null, scale: 1, rot: 0, d0: m.d, aPrev: m.a, acc: 0, cx: m.cx, cy: m.cy }; g.twoFinger = true; return; }
      }
      var c = h.claim ? h.claim(p[0], p[1], e.pointerType) : null;
      drag = { id: e.pointerId, x0: p[0], y0: p[1], x: p[0], y: p[1], started: false, claim: c, active: false, grab: false, hist: [], type: e.pointerType, slop: o.slop[e.pointerType] || 3 };
      if (c && e.pointerType === 'touch' && c.holdMs) drag.holdTimer = setTimeout(function () { if (drag && !drag.started) { drag.started = true; drag.active = true; } }, c.holdMs);
    });
    on(el, 'pointermove', function (e) {
      var rec = pointers.get(e.pointerId), p = loc(e.clientX, e.clientY);
      if (!rec) { if (e.pointerType === 'mouse' && !e.buttons && h.hover) { measure(); h.hover(p[0], p[1]); } return; }
      rec.x = p[0]; rec.y = p[1];
      if (two) {
        var pr = pair(); if (!pr) return;
        var m = metrics(pr), da = m.a - two.aPrev;
        if (da > 180) da -= 360; else if (da < -180) da += 360;
        two.acc += da; two.aPrev = m.a;
        var ti = { device: 'touch', source: 'two touches', axis: 'free' };
        if (h.move && (m.cx !== two.cx || m.cy !== two.cy)) h.move(m.cx - two.cx, m.cy - two.cy, m.cx, m.cy, 'touch', ti);
        two.cx = m.cx; two.cy = m.cy;
        twoStep(two, m.d / two.d0, two.acc, m.cx, m.cy, true, ti);
        return;
      }
      if (!drag || drag.id !== e.pointerId) return;
      drag.hist.push(now(), p[0], p[1]); if (drag.hist.length > 30) drag.hist.splice(0, 3);
      if (!drag.started) {
        if (Math.hypot(p[0] - drag.x0, p[1] - drag.y0) < drag.slop) return;
        if (drag.type === 'touch' && drag.claim && drag.claim.holdMs) drag.claim = null;   // moved before the hold: the surface is dragged
        drag.started = true; if (drag.claim) drag.active = true;
        drag.x = p[0]; drag.y = p[1];
        if (!drag.active) { drag.grab = true; if (h.grab) h.grab(true); if (h.begin) h.begin('drag', { device: drag.type }); }
        return;
      }
      if (drag.active && drag.claim) { drag.claim.move(p[0], p[1]); return; }
      var di = { device: drag.type, source: 'drag', axis: 'free' };
      if (h.move) h.move(p[0] - drag.x, p[1] - drag.y, p[0], p[1], drag.type === 'touch' ? 'touch' : 'drag', di);
      note('drag', di);
      drag.x = p[0]; drag.y = p[1];
    });
    function velocity(hh) {
      var n = hh.length; if (n < 6) return [0, 0];
      var t1 = hh[n - 3]; if (now() - t1 > 80) return [0, 0];            // held still before letting go: no glide
      var i = n - 6; while (i > 0 && t1 - hh[i - 3] < 90) i -= 3;
      var dt = (t1 - hh[i]) / 1000; return dt > 0 ? [(hh[n - 2] - hh[i + 1]) / dt, (hh[n - 1] - hh[i + 2]) / dt] : [0, 0];
    }
    function startGlide(vx, vy, x, y, device) {
      if (!o.dragInertia || Math.hypot(vx, vy) < o.inertiaMin) return;
      stopGlide();
      var last = now(), gi = { device: device, source: 'glide', axis: 'free', momentum: true };
      glide = { vx: vx, vy: vy, raf: 0 };
      (function step() {
        glide.raf = win.requestAnimationFrame(function () {
          if (!glide) return;
          var t = now(), dt = Math.min(40, t - last); last = t;
          var k = Math.exp(-dt / o.inertiaTau); glide.vx *= k; glide.vy *= k;
          if (Math.hypot(glide.vx, glide.vy) < 20) { glide = null; if (h.idle) h.idle(); return; }
          if (h.move) h.move(glide.vx * dt / 1000, glide.vy * dt / 1000, x, y, 'glide', gi);
          step();
        });
      })();
    }
    function up(e, cancelled) {
      var rec = pointers.get(e.pointerId); pointers.delete(e.pointerId);
      if (two) { if (!pair()) { if (two.mode && h.end) h.end(two.mode, { device: 'touch' }); two = null; g.twoFinger = false; } return; }
      if (!rec || !drag || drag.id !== e.pointerId) return;
      var p = loc(e.clientX, e.clientY), d = drag;
      if (cancelled) { endDrag(true); return; }
      if (!d.started) {
        endDrag(false);
        if (d.type !== 'mouse' && lastTap && now() - lastTap.t < 320 && Math.hypot(p[0] - lastTap.x, p[1] - lastTap.y) < 30) { lastTap = null; if (h.dbl) h.dbl(p[0], p[1]); return; }
        if (d.type !== 'mouse') lastTap = { t: now(), x: p[0], y: p[1] };
        if (h.click) h.click(p[0], p[1], e);
        return;
      }
      var v = velocity(d.hist);
      if (d.active && d.claim) d.claim.up(p[0], p[1], v[0], v[1]);
      else startGlide(v[0], v[1], p[0], p[1], d.type);
      endDrag(false);
    }
    on(el, 'pointerup', function (e) { up(e, false); });
    on(el, 'pointercancel', function (e) { up(e, true); });
    on(el, 'pointerleave', function (e) { if (e.pointerType === 'mouse' && h.hover) h.hover(-1, -1); });
    on(el, 'dblclick', function (e) { measure(true); var p = loc(e.clientX, e.clientY); if (h.dbl) h.dbl(p[0], p[1]); });
    on(el, 'contextmenu', function (e) { e.preventDefault(); measure(true); var p = loc(e.clientX, e.clientY); if (h.context) h.context(p[0], p[1]); });

    // -- routing: gestures over panels and bars belong to the surface; real lists keep scrolling --
    if (o.route) {
      var R = o.route, from = R.from || doc, active = R.active || function () { return true; };
      var canScroll = function (sc, dx, dy) {
        if (Math.abs(dx) > Math.abs(dy)) return sc.scrollWidth > sc.clientWidth + 1 && ((dx < 0 && sc.scrollLeft > 0) || (dx > 0 && sc.scrollLeft + sc.clientWidth < sc.scrollWidth - 1));
        return sc.scrollHeight > sc.clientHeight + 1 && ((dy < 0 && sc.scrollTop > 0) || (dy > 0 && sc.scrollTop + sc.clientHeight < sc.scrollHeight - 1));
      };
      on(from, 'wheel', function (e) {
        if (e.target === el || (el.contains && el.contains(e.target))) return;
        var pinch = e.ctrlKey || e.metaKey;
        if (!active()) { if (pinch || Math.abs(e.deltaX) > Math.abs(e.deltaY)) e.preventDefault(); return; }    // no page zoom, no swipe back
        var sc = R.scrollable && e.target.closest ? e.target.closest(R.scrollable) : null;
        if (sc && !pinch) { if (!canScroll(sc, e.deltaX, e.deltaY)) e.preventDefault(); return; }   // over a list the fingers belong to the list
        e.preventDefault(); wheel(e, e.clientX, e.clientY);
      }, { passive: false });
      ['gesturestart', 'gesturechange', 'gestureend'].forEach(function (n) {
        on(from, n, function (e) {
          if (e.target === el || (el.contains && el.contains(e.target))) return;
          e.preventDefault(); if (!active()) return;
          if (n === 'gesturestart') gStart(e); else if (n === 'gesturechange') gChange(e); else gEnd(e);
        });
      });
    }

    // -- the macOS shell: what a web page never sees. kind, client x, y, value, phase ('begin' | 'change' | 'end') --
    g.gesture = function (kind, cx, cy, value, phase) {
      measure(true); g.stats.nativeBridge = true;
      var p = loc(cx, cy), info = { device: 'trackpad', source: 'shell', phase: phase || 'change' };
      if (kind === 'smartMagnify') { if (h.smart) h.smart(p[0], p[1]); note('smart zoom', info); }
      else if (kind === 'quickLook') { if (h.quick) h.quick(p[0], p[1]); note('force click', info); }
      else if (kind === 'swipe') { if (h.swipe) h.swipe(value < 0 ? -1 : 1); note('swipe', info, value < 0 ? 'left' : 'right'); }
      else if (kind === 'magnify') { if (phase === 'begin' && h.begin) h.begin('pinch', info); if (value && h.zoom) h.zoom(1 + value, p[0], p[1], 'pinch', info); if (phase === 'end' && h.end) h.end('pinch', info); note('pinch', info); }
      else if (kind === 'rotate') { if (phase === 'begin' && h.begin) h.begin('twist', info); if (value && h.twist) h.twist(value, p[0], p[1], info); if (phase === 'end' && h.end) h.end('twist', info); note('twist', info); }
      else if (kind === 'scroll') {     // the shell's own scroll with real phases: momentum is known, not guessed
        var mi = { device: 'trackpad', source: 'shell', axis: 'free', momentum: phase === 'momentum' };
        if (h.move) h.move(value[0], value[1], p[0], p[1], 'wheel', mi); note('pan', mi);
      }
    };
    g.log = function () { return logBuf.map(function (r) { return r.join('\t'); }).join('\n'); };
    g.cancelGlide = stopGlide;
    g.options = o;
    g.destroy = function () { stopGlide(); clearTimeout(idleTimer); listeners.forEach(function (l) { l[0].removeEventListener(l[1], l[2], l[3]); }); listeners.length = 0; };
    return g;
  }

  // ---- a live readout of what is recognised ----------------------------------------------------------------------
  function readout(g, parent) {
    var doc = parent.ownerDocument, box = doc.createElement('section');
    box.className = 'sg-readout'; box.setAttribute('aria-label', 'What the gestures do');
    box.innerHTML = '<h4>Gestures</h4><dl></dl><p class="sg-tip"></p><button type="button">Copy log</button>';
    var dl = box.querySelector('dl'), tip = box.querySelector('.sg-tip'), btn = box.querySelector('button'), timer = 0;
    var rows = [['device', 'Input'], ['gesture', 'Now'], ['axis', 'Axis'], ['momentum', 'System glide'], ['source', 'Pinch from'], ['twist', 'Twist'], ['rate', 'Events/s']];
    var dd = {};
    rows.forEach(function (r) { var dt = doc.createElement('dt'), d = doc.createElement('dd'); dt.textContent = r[1]; dl.appendChild(dt); dl.appendChild(d); dd[r[0]] = d; });
    function paint() {
      timer = 0; var s = g.stats;
      dd.device.textContent = s.device; dd.gesture.textContent = s.last || s.gesture; dd.axis.textContent = s.axis;
      dd.momentum.textContent = s.momentum ? 'cut short' : '-'; dd.source.textContent = s.source;
      dd.twist.textContent = s.nativeBridge ? 'yes (app)' : (s.safariGestures ? 'yes (Safari)' : (s.touch ? 'yes (touch)' : 'not in this browser'));
      dd.rate.textContent = String(s.rate);
      tip.textContent = s.events ? '' : 'Move two fingers on the trackpad over the picture.';
    }
    g.onstat = function () { if (!timer) timer = setTimeout(paint, 100); };
    btn.addEventListener('click', function () {
      var text = g.log() || '(nothing yet)';
      function fallback() { var ta = doc.createElement('textarea'); ta.value = text; box.appendChild(ta); ta.select(); try { doc.execCommand('copy'); } catch (x) { /* nothing */ } box.removeChild(ta); }
      try { var nav = doc.defaultView.navigator; if (nav.clipboard && nav.clipboard.writeText) nav.clipboard.writeText(text).catch(fallback); else fallback(); } catch (x) { fallback(); }
      btn.textContent = 'Copied';
      setTimeout(function () { btn.textContent = 'Copy log'; }, 1600);
    });
    parent.appendChild(box); paint();
    return box;
  }

  var api = { attach: attach, readout: readout, DEFAULTS: DEFAULTS, wheelVote: wheelVote, axisLock: axisLock, gain: gain,
    MomentumSpotter: MomentumSpotter, pinchFromWheel: pinchFromWheel, lockTwo: lockTwo };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root && root.document) root.StromGestures = api;
})(typeof window !== 'undefined' ? window : globalThis);
