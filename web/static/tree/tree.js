/*
 * tree.js: the search as a tree in space, drawn in the look of the Folders list, turned, climbed and entered with the
 * hands (prototype).
 * The trunk is time (roots = the oldest file, top = today). Each topic is a strand of the trunk that leaves it as a
 * branch; a topic that began earlier branches lower. A branch splits into one limb per place its files live in. Each
 * file is a leaf, further out the newer it is, larger and brighter the better it matches. The roots are the places.
 * Camera: treecam.js. Input: strom-gestures.js. Data and names: treedata.js. window.__tree is for the tests only.
 *
 * The hands, in one rule: what you look at follows the fingers.
 *   two fingers sideways  the tree turns; a leaf in front of the trunk moves with the fingers
 *   two fingers up, down  you move through time (height is time)
 *   pinch                 the leaf under the fingers stays there and comes closer as far as the fingers spread; a leaf at
 *                         the side or the back of the tree comes round to the front on the way
 *   click                 a name or a branch: go there. A leaf: hold the file. Empty space: let go
 * Something of the tree is always on screen (never lost); nothing here is zoomed or swiped away by the browser.
 *
 * The tree learns from use, like a brain. The way to a file you open often becomes a highway: a wide, bright path from
 * the ground to its leaf. At the beginning the highways to the most used files and to the favorites are what you see
 * first. Typing leaves only the branches and leaves that contain what you typed. On the right you pick from the most
 * used and the favorites of today, this week or all time; on the left you say what a branch stands for (topic, label,
 * person, kind). A leaf never changes its height (its time) or its roots (its place).
 */
(function () {
  'use strict';
  var SD = window.StromData, TC = window.StromTreeCam, SG = window.StromGestures;
  var data = SD.generate(7);
  function $(id) { return document.getElementById(id); }
  function mk(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function clamp(v, a, b) { return v < a ? a : (v > b ? b : v); }

  var canvas = $('tree'), stage = $('stage'), ctx = canvas.getContext('2d');
  var W = 1, H = 1, dpr = 1, wide = true, HGT = 1500, GROUND = -150;
  var reduced = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  var coarse = !!(window.matchMedia && window.matchMedia('(pointer: coarse)').matches) && (navigator.maxTouchPoints || 0) > 0;
  // The look of macOS: system font, system colours, the window's own white or dark grey. Every colour comes from the
  // --rgb-* triplets in mac.css, and is read again when the Mac switches between Light and Dark.
  var fDisplay, fText, fMono, GROUNDC, GROUNDRGB, LINE, LINE2, FAINT, PANEL, INK, SOFT, ARC, AMBER, ONACC, SHADOW, KINDRGB = {}, TAGRGB = {};
  function readTheme() {
    var cs = getComputedStyle(document.documentElement), v = function (n) { return cs.getPropertyValue(n).trim().replace(/\s+/g, ''); };
    fDisplay = cs.getPropertyValue('--font-display').trim(); fText = cs.getPropertyValue('--font-text').trim(); fMono = cs.getPropertyValue('--font-mono').trim();
    GROUNDRGB = v('--rgb-window'); GROUNDC = 'rgb(' + GROUNDRGB + ')';
    LINE = v('--rgb-separator'); LINE2 = v('--rgb-line'); FAINT = v('--rgb-tertiary'); PANEL = v('--rgb-hover');
    INK = v('--rgb-label'); SOFT = v('--rgb-secondary'); ARC = v('--rgb-accent'); AMBER = v('--rgb-orange'); ONACC = v('--rgb-on-accent');
    SHADOW = 'rgba(' + v('--shadow-rgb') + ',' + (parseFloat(v('--shadow-a')) || 0.12) + ')';
    KINDRGB = { doc: v('--rgb-blue'), sheet: v('--rgb-green'), pdf: v('--rgb-red'), deck: v('--rgb-orange'), other: v('--rgb-gray') };
    ['red', 'orange', 'yellow', 'green', 'blue', 'purple', 'gray'].forEach(function (c) { TAGRGB[c] = v('--rgb-' + c); });
  }
  readTheme();
  function themeChanged() { readTheme(); hudDirty = true; invalidate(); }
  if (window.matchMedia) { var mq = window.matchMedia('(prefers-color-scheme: dark)'); if (mq.addEventListener) mq.addEventListener('change', function () { themeChanged(); }); }
  new MutationObserver(function () { themeChanged(); }).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class'] });
  function kindRgb(f) { return KINDRGB[f.kind] || KINDRGB.other; }
  var ROW_H = 26;      // a file's row in the world: as tall as a row in Folders when the view is at scale 1

  // ---- the tree --------------------------------------------------------------------------------------------------
  var files = data.files, now = data.today, t0 = Infinity;
  files.forEach(function (f) { if (f.changed < t0) t0 = f.changed; });
  function hOf(t) { return 110 + (HGT - 110) * t; }
  function tOf(ms) { return (ms - t0) / (now - t0); }
  function centre(y) { return [16 * Math.sin(y / 400 + 0.5), y, 12 * Math.sin(y / 520 + 2)]; }

  var GOLD = 137.5 * Math.PI / 180, STEPS = 36, catIds = SD.CATS.map(function (c) { return c.id; });
  var S = null, netMoving = false, topics = [], leaves = [], byId = {}, sparks = [], radius = 640, dims = { ground: GROUND, top: HGT + 40, radius: 640 };
  // Height is time for everything: the trunk, every branch point and every leaf. A branch leaves the trunk when its
  // first file arrives and spreads outward as time passes, so all tips end at today and a level slice is one moment.
  function branchPoint(tp, t, dth, rk) {
    var v = clamp((t - tp.tb) / (1 - tp.tb), 0, 1), y = hOf(t), c = centre(y), r = tp.rho + tp.R * Math.pow(v, 0.75) * (rk || 1), th = tp.th + tp.tw * v + (dth || 0);
    return [c[0] + r * Math.cos(th + (v === 0 ? y / 160 : 0)), y, c[2] + r * Math.sin(th + (v === 0 ? y / 160 : 0))];
  }
  // A limb runs beside its branch: it swings out to its own angle soon after it starts.
  function limbPoint(tp, lb, t) {
    if (!lb.dth) return branchPoint(tp, t, 0, 1);
    var w = clamp((t - lb.ts) / Math.max(0.02, 0.3 * (1 - lb.ts)), 0, 1); w = w * w * (3 - 2 * w);
    return branchPoint(tp, t, lb.dth * w, 1 + (lb.rk - 1) * w);
  }
  // The tree is grown from the files: one branch for each value of what you branch by (topic, label, person, kind).
  // In the code a branch is still called a topic. Whatever the branches stand for, a file keeps its height and its place.
  // Like the app (which shows the 420 newest), the tree draws at most TREE_MAX files: the newest, favorites first (up to a quarter).
  // Folders and Ask still see every file.
  var TREE_MAX = 1500;
  // ---- version 2: a stable map ---------------------------------------------------------------------------------------
  // A place is kept. Everything about where a branch or a leaf sits comes from the thing itself (its name, its id),
  // never from its order among the others: a new file grows at the tip and nothing else moves. A branch gets its
  // slot (side and lane) the first time it is seen and keeps it; the slots are remembered between visits.
  function hash01(str, salt) { var h = 2166136261 ^ (salt || 0); str = String(str); for (var i = 0; i < str.length; i++) { h ^= str.charCodeAt(i); h = Math.imul(h, 16777619); } h ^= h >>> 15; h = Math.imul(h, 2246822507); h ^= h >>> 13; return ((h >>> 0) % 100000) / 100000; }
  var SLOTS = {};
  // A file's place must not depend on anything that changes between two looks at the folders: in the app a file is
  // known by its full path (its number is only its rank by date), in the sample by its number.
  function fk(f) { return f.full || f.id; }
  var LIVE0 = window.StromLive || null;      // in the app the engine keeps the map (and what was learned), not the browser
  try { SLOTS = JSON.parse((LIVE0 && LIVE0.loadSlots ? LIVE0.loadSlots() : localStorage.getItem('strom-tree-map-2')) || '{}') || {}; } catch (err) { SLOTS = {}; }
  function saveSlots() { try { if (LIVE0 && LIVE0.saveSlots) LIVE0.saveSlots(SLOTS); else localStorage.setItem('strom-tree-map-2', JSON.stringify(SLOTS)); } catch (err) { /* kept for this visit only */ } }
  var unfold = {};      // how many earlier files of a branch were asked for: 'topic|Workshop notes' -> 200
  // The files the tree draws: the newest TREE_MAX, plus the earlier files of the branches you unfolded. The rest stay
  // folded into an “earlier” bundle on their branch. totals: every file counted per branch, with its first date.
  var tfStamp = 0;
  function treeFiles(cat, totals) {
    if (files.length <= TREE_MAX) return files;
    var newest = function (a, b) { return b.changed - a.changed; };
    var favs = files.filter(function (f) { return f.fav; }).sort(newest).slice(0, Math.floor(TREE_MAX / 4)), want = TREE_MAX - favs.length;
    var dates = new Float64Array(files.length), n = 0; files.forEach(function (f) { if (!f.fav) dates[n++] = f.changed; });
    var d2 = dates.subarray(0, n).sort(), cut = n > want ? d2[n - want] : -Infinity;
    var rest = files.filter(function (f) { return !f.fav && f.changed >= cut; }).sort(newest).slice(0, want);
    var base = favs.concat(rest), stamp = ++tfStamp; base.forEach(function (f) { f._tb = stamp; });
    var more = null, keep = null, t, f, key, last = null, lastKey = '';
    for (var i = 0; i < files.length; i++) {
      f = files[i]; key = SD.keyOf(f, cat, data);
      if (key !== lastKey) { lastKey = key; last = totals[key] || (totals[key] = { n: 0, first: Infinity, shown: 0, uf: unfold[cat + '|' + key] || 0, more: null, keep: null }); }
      t = last; t.n++; if (f.changed < t.first) t.first = f.changed;
      if (f._tb === stamp) { t.shown++; continue; }
      if (t.uf) { (t.more || (t.more = [])).push(f); more = true; }
      else if (!t.shown) {      // a branch with none of the newest files still stands, with its own three newest
        var k3 = t.keep || (t.keep = []); keep = true;
        if (k3.length < 3) { k3.push(f); k3.sort(newest); } else if (f.changed > k3[2].changed) { k3[2] = f; k3.sort(newest); }
      }
    }
    if (more || keep) Object.keys(totals).forEach(function (k) {
      var tt = totals[k];
      if (tt.more) base = base.concat(tt.more.sort(newest).slice(0, Math.max(tt.uf, tt.shown ? 0 : 3)));
      else if (tt.keep && !tt.shown) base = base.concat(tt.keep);
      tt.more = tt.keep = null;
    });
    return base;
  }
  var LANE_R = [900, 760, 620, 480, 340];
  function grow(cat) {
    var groups = {}, order = [], totals = {}, slots = SLOTS[cat] || (SLOTS[cat] = {}), fresh = false;
    treeFiles(cat, totals).forEach(function (f) {
      var key = SD.keyOf(f, cat, data), g = groups[key];
      if (!g) { g = groups[key] = { name: key, files: [], first: Infinity, last: 0, sum: 0 }; order.push(g); }
      g.files.push(f); g.sum += f.rel; if (f.changed < g.first) g.first = f.changed; if (f.changed > g.last) g.last = f.changed;
    });
    topics.length = 0; leaves.length = 0; sparks.length = 0; byId = {}; radius = 640;
    var used = Object.keys(slots).length;
    order.sort(function (a, b) { return a.first - b.first; }).forEach(function (g) {
      var tot = totals[g.name], first = tot ? tot.first : g.first, sl = slots[g.name];
      var per = SD.PLACES.map(function (pl, j) { return g.files.filter(function (f) { return f.place === j; }); });
      if (!sl) {      // first seen: the next free slot, and its main place, for good
        var main0 = 0; per.forEach(function (l, j) { if (l.length > per[main0].length) main0 = j; });
        sl = slots[g.name] = { i: used++, tb: Math.min(tOf(first), 0.86), main: main0 }; fresh = true;
      }
      var nm = g.name, side = sl.i % 2 ? -1 : 1, lane = Math.floor(sl.i / 2);
      var tp = { id: sl.i, name: nm, files: g.files, first: first, last: g.last, total: tot ? tot.n : g.files.length, rel: g.sum / g.files.length, vis: 1, dim: 1, pruned: false, gone: false, leaves: [], limbs: [] };
      tp.more = tp.total - g.files.length;
      topics.push(tp);
      tp.tb = sl.tb;
      // seen from the front the tree is flat: branches go out to the left and the right, the older the further out,
      // each in its own lane so they never cross; a little depth keeps it a tree when you turn it
      tp.th = (side > 0 ? 0 : Math.PI) + ((lane % 3) - 1) * 0.42 + (hash01(nm, 1) - 0.5) * 0.16;
      tp.tw = (hash01(nm, 2) - 0.5) * 0.3;
      tp.R = (lane < LANE_R.length ? LANE_R[lane] : 300 - 20 * (lane - LANE_R.length)) + 40 * hash01(nm, 3);
      tp.rho = 10 + 5 * (sl.i % 3);
      tp.pts = [];
      var hb = hOf(tp.tb);
      for (var y = 30; y < hb; y += 20) { var cc = centre(y), aa = tp.th + y / 160; tp.pts.push([cc[0] + tp.rho * Math.cos(aa), y, cc[2] + tp.rho * Math.sin(aa)]); }
      tp.split = tp.pts.length;
      for (var k = 0; k <= STEPS; k++) tp.pts.push(branchPoint(tp, tp.tb + (1 - tp.tb) * k / STEPS, 0));
      // one limb per place the branch lives in: its main place keeps the branch itself
      per.forEach(function (fs, j) {
        if (!fs.length) return;
        var lb = { place: j, dth: 0, rk: 1, ts: tp.tb, pts: null, gone: false };
        if (j !== sl.main) {
          var hj = nm + '|' + j;
          lb.dth = (j % 2 ? -1 : 1) * (0.2 + 0.12 * Math.floor(j / 2) + 0.05 * hash01(hj, 4)); lb.rk = 0.92 + 0.16 * hash01(hj, 5);
          lb.ts = tp.tb + (0.12 + 0.25 * hash01(hj, 6)) * (1 - tp.tb);
          lb.pts = [];
          for (var k2 = 0; k2 <= 20; k2++) lb.pts.push(limbPoint(tp, lb, lb.ts + (1 - lb.ts) * k2 / 20));
          tp.limbs.push(lb);
        }
        fs.forEach(function (f) {
          var t = clamp(tOf(f.changed), 0, 1), Bp = limbPoint(tp, lb, Math.max(t, tp.tb)), an = hash01(fk(f), 7) * 6.2832, ln = 26 + 60 * hash01(fk(f), 8);
          var l = { f: f, tp: tp, lb: lb, t: t, B: Bp, P: [Bp[0] + Math.cos(an) * ln, Bp[1], Bp[2] + Math.sin(an) * ln],
            w: 22 + 30 * f.rel, tilt: (hash01(fk(f), 9) - 0.5) * 0.5, out: 0, outT: 0, dim: 1, lit: 0, rank: -1, top: false, path: null, pk: 0,
            sp: { x: 0, y: 0, s: 0, z: 0 }, sb: { x: 0, y: 0, s: 0, z: 0 }, sw: 0, sh: 0, on: false };
          leaves.push(l); tp.leaves.push(l);
          radius = Math.max(radius, Math.hypot(l.P[0], l.P[2]));
        });
      });
      tp.leaves.sort(function (x, y) { return y.f.changed - x.f.changed; });
    });
    if (fresh) saveSlots();
    leaves.forEach(function (l) { byId[l.f.id] = l; l.Pt = l.P.slice(); l.Bt = l.B.slice(); l.Pn = [0, 0, 0]; l.PnT = [0, 0, 0]; });
    dims.radius = Math.max(radius, 980);
    layoutNet(true); applyShape();
  }
  // ---- the net: the same files with no trunk, around the search in the middle ------------------------------------
  // A branch becomes a node near the middle; its files stand in a cone behind it. A file keeps its direction for
  // good; only its distance changes: the more it is used, the nearer the middle.
  var C0 = [0, 725, 0];
  function layoutNet(snap) {
    var n = 16, mx = 1e-9;
    topics.forEach(function (tp) { while (tp.id >= n) n *= 2; });      // room for 16 branches; more only when there are more
    leaves.forEach(function (l) { l.use = SD.strength(l.f, S ? S.range : 'week', now); if (l.use > mx) mx = l.use; });
    topics.forEach(function (tp) {
      var i = tp.id;
      var yv = 1 - 2 * (i + 0.5) / n, rho = Math.sqrt(1 - yv * yv), th = i * GOLD + 0.4;
      var d = [rho * Math.cos(th), yv * 0.62, rho * Math.sin(th)], dl = Math.hypot(d[0], d[1], d[2]); d = [d[0] / dl, d[1] / dl, d[2] / dl];
      var u = [d[2], 0, -d[0]], ul = Math.hypot(u[0], u[2]) || 1; u = [u[0] / ul, 0, u[2] / ul];
      var v = [d[1] * u[2], d[2] * u[0] - d[0] * u[2], -d[1] * u[0]];
      tp.N = [C0[0] + d[0] * 250, C0[1] + d[1] * 250, C0[2] + d[2] * 250];
      tp.npts = []; for (var k = 0; k <= 6; k++) tp.npts.push([C0[0] + d[0] * 250 * k / 6, C0[1] + d[1] * 250 * k / 6, C0[2] + d[2] * 250 * k / 6]);
      var ls = tp.leaves, spread = 0.52;
      ls.forEach(function (l) {
        var al = spread * Math.sqrt(0.04 + 0.96 * hash01(fk(l.f), 10)), a2 = hash01(fk(l.f), 11) * 6.2832, ca = Math.cos(al), sa = Math.sin(al), cu = Math.cos(a2) * sa, cv = Math.sin(a2) * sa;
        var r = 340 + 620 * (1 - Math.sqrt(l.use / mx));
        for (var c = 0; c < 3; c++) { l.PnT[c] = C0[c] + (d[c] * ca + u[c] * cu + v[c] * cv) * r; if (snap) l.Pn[c] = l.PnT[c]; }
      });
    });
    if (S && S.related) layoutRelated(snap);
    netMoving = !snap;
  }
  // Related: one file in the middle, the files opened together with it in a ring around it (the strongest at the top,
  // then clockwise), and on request the files opened with those in a second ring.
  function relatedSet(id, wide) {
    var set = {}; set[id] = 0;
    kinOf(id).forEach(function (k) { if (byId[k.id]) set[k.id] = 1; });
    if (wide) {      // one step further: the 24 strongest of the files opened with those
      var far = {};
      Object.keys(set).forEach(function (a) { if (set[a] === 1) kinOf(+a).forEach(function (k) { if (byId[k.id] && set[k.id] == null) far[k.id] = Math.max(far[k.id] || 0, k.w); }); });
      Object.keys(far).sort(function (a, b) { return far[b] - far[a] || a - b; }).slice(0, 24).forEach(function (k) { set[k] = 2; });
    }
    return set;
  }
  function layoutRelated(snap) {
    var rel = S.related, c = byId[rel.id]; if (!c) return;
    var ring1 = kinOf(rel.id).filter(function (k) { return rel.set[k.id] === 1; }), ang = {}, n1 = ring1.length || 1;
    function put(l, x, y, z) { l.PnT[0] = C0[0] + x; l.PnT[1] = C0[1] + y; l.PnT[2] = C0[2] + z; if (snap) { l.Pn[0] = l.PnT[0]; l.Pn[1] = l.PnT[1]; l.Pn[2] = l.PnT[2]; } }
    put(c, -90, 0, 40);
    ring1.forEach(function (k, i) { var a = Math.PI / 2 - 6.2832 * i / n1; ang[k.id] = a; var rx = rel.wide ? 300 : 430, lift = Math.abs(Math.cos(a)) < 0.55 && n1 > 5 ? (i % 2 ? 44 : -44) : 0; put(byId[k.id], Math.cos(a) * rx - 90, Math.sin(a) * (rel.wide ? 340 : 280) + lift, 0); });
    // the second ring stands in two columns, left and right, each file level with the one it was opened with
    var cols = [[], []];
    Object.keys(rel.set).forEach(function (id) {
      if (rel.set[id] !== 2) return;
      var best = null; kinOf(+id).forEach(function (k) { if (rel.set[k.id] === 1 && (!best || k.w > best.w)) best = k; });
      var a = best ? ang[best.id] : 0; cols[Math.cos(a) < -0.001 ? 0 : 1].push({ id: +id, y: Math.sin(a), w: best ? best.w : 0 });
    });
    if (cols[0].length > cols[1].length + 1) cols[1] = cols[1].concat(cols[0].splice(cols[1].length + Math.ceil((cols[0].length - cols[1].length) / 2)));
    else if (cols[1].length > cols[0].length + 1) cols[0] = cols[0].concat(cols[1].splice(cols[0].length + Math.ceil((cols[1].length - cols[0].length) / 2)));
    cols.forEach(function (col, ci) {
      col.sort(function (a, b) { return b.y - a.y || b.w - a.w || a.id - b.id; });
      col.forEach(function (o, j2) { put(byId[o.id], (ci ? 700 : -980), ((col.length - 1) / 2 - j2) * 72, -40); });
    });
    rel.rows = Math.max(cols[0].length, cols[1].length);
  }
  // Where everything is now: between its place on the tree and its place in the net.
  function applyShape() {
    var sh = S ? S.shape : 0; sh = sh * sh * (3 - 2 * sh);
    var g = S && S.shape > 0.5 ? 0.15 + 0.85 * S.grow : 1;
    for (var i = 0; i < leaves.length; i++) {
      var l = leaves[i], N = l.tp.N;
      for (var c = 0; c < 3; c++) {
        l.P[c] = l.Pt[c] * (1 - sh) + (C0[c] + (l.Pn[c] - C0[c]) * g) * sh;
        l.B[c] = l.Bt[c] * (1 - sh) + N[c] * sh;
      }
    }
  }
  // The way from the ground to a leaf: up the trunk in the strand of its branch, out along the branch, along its
  // limb, down its stalk. This is what becomes a highway when the file is used a lot.
  function pathOf(l) {
    if (l.path) return l.path;
    var tp = l.tp, lb = l.lb, p = [], k, onLimb = lb.dth && l.t > lb.ts;
    if (S.shape > 0.5) {      // in the net: from the middle, through its node, out to the file
      for (k = 0; k <= 14; k++) { var u = k / 14, a = (1 - u) * (1 - u), b = 2 * u * (1 - u), c = u * u; p.push([a * C0[0] + b * tp.N[0] + c * l.P[0], a * C0[1] + b * tp.N[1] + c * l.P[1], a * C0[2] + b * tp.N[2] + c * l.P[2]]); }
      l.pk = 7; return (l.path = p);
    }
    var kb = tp.split + Math.round(STEPS * clamp(((onLimb ? lb.ts : l.t) - tp.tb) / (1 - tp.tb), 0, 1));
    for (k = 0; k <= kb; k++) p.push(tp.pts[k]);
    if (onLimb) { var kl = Math.round(20 * clamp((l.t - lb.ts) / (1 - lb.ts), 0, 1)); for (k = 1; k <= kl; k++) p.push(lb.pts[k]); }
    l.pk = Math.min(tp.split, p.length - 1);
    p.push(l.B, l.P);
    return (l.path = p);
  }
  grow(SD.CATS[0].id);
  var rnd2 = SD.rng(12), fillers = [];
  for (var fi = 0; fi < 11; fi++) {
    var fp = [], ph = rnd2() * 6.28, rho = 4 + 17 * rnd2();
    for (var fy = 20; fy <= HGT + 40; fy += 20) { var fc = centre(fy), fa = ph + fy / 130; fp.push([fc[0] + rho * Math.cos(fa), fy, fc[2] + rho * Math.sin(fa)]); }
    fillers.push(fp);
  }
  var MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  function L(t) { return window.StromI18n ? StromI18n.tr(t) : t; }      // canvas words follow the window's language
  function monthYear(ms) { var d = new Date(ms); return L(MONTHS[d.getUTCMonth()] + ' ' + d.getUTCFullYear()); }
  var marks = [{ label: monthYear(t0), t: 0 }];
  [[2026, 0], [2026, 3], [2026, 6], [2026, 9]].forEach(function (m) { var ms = Date.UTC(m[0], m[1], 1); if (ms > t0) marks.push({ label: L(MONTHS[m[1]] + ' ' + m[0]), t: tOf(ms) }); });
  marks.push({ label: L('Today'), t: 1 });
  var floor = [];      // the dot grid on the ground, inside the widest ring
  for (var gx = -1140; gx <= 1140; gx += 120) for (var gz = -1140; gz <= 1140; gz += 120) if (gx * gx + gz * gz < 1100 * 1100) floor.push([gx, GROUND, gz]);
  // roots: the places. They are fixed in the world, spread around the trunk.
  var roots = SD.PLACES.map(function (p, j) {
    var an = 0.5 + j * Math.PI / 2 + 0.3 * (j % 2), d = [Math.cos(an), 0, Math.sin(an)], rad = 520 + 120 * (j % 2), pts = [], c0 = centre(70);
    for (var u = 0; u <= 1.001; u += 0.05) {
      var m = (1 - u) * (1 - u), n2 = 2 * u * (1 - u), e = u * u;
      pts.push([m * c0[0] + n2 * d[0] * rad * 0.45 + e * d[0] * rad, m * 70 + n2 * 20 + e * GROUND, m * c0[2] + n2 * d[2] * rad * 0.45 + e * d[2] * rad]);
    }
    return { j: j, name: p.name, pts: pts, n: files.filter(function (f) { return f.place === j; }).length };
  });

  // ---- state -----------------------------------------------------------------------------------------------------
  var st = { az: 0, yc: 700, px: 0, d: 0, D: 3000 }, lim = TC.limits(1, 1, dims), B = {};
  S = { multi: {}, view: 'tree', face: 'tree', shape: 0, by: SD.CATS[0].id, range: 'week', kin: {}, focus: null, held: null, hover: null, over: null, spot: null, lens: -1, query: '', grow: 1, carry: null, related: null, since: 0, lasso: null, carryLeaf: null };
  var ptr = null;
  var R = { most: [], favs: [] }, pulses = [], fitTimer = 0, freeR = [0, 0, 1, 1];
  var done = { turn: false, climb: false, zoom: false, go: false }, moved = { x: 0, y: 0 };
  var camAnim = null, growAnim = null, lastT = 0, dirty = false, flowUntil = 0, flow = 0, haptics = [];
  // E9: the trackpad's haptics, played by the macOS shell (the window's StromSpaceCam, spacecam.js); haptics keeps
  // what was asked for the tests
  function haptic(kind) {
    haptics.push(kind);
    try { var up = window.parent; if (up && up !== window && up.StromSpaceCam && up.StromSpaceCam.haptic) up.StromSpaceCam.haptic(kind); } catch (e) { /* not our window */ }
  }
  var ringY = 700, lock = null, glide = { x: 0, y: 0, z: 0, zx: 0, zy: 0 }, contentList = null;
  var stageRect = { left: 0, top: 0 }, shownNames = [], tagHits = [], q = { x: 0, y: 0, s: 0, z: 0 }, q2 = { x: 0, y: 0, s: 0, z: 0 }, perf = { n: 0, sum: 0, max: 0 };

  function depth() { return TC.depthOf(st.D, lim); }
  function proj(P, o) { return TC.project(B, P, o); }
  function fogOf(z) {
    var far = clamp(1.05 - 0.55 * (z - st.D) / 900, 0.3, 1.25), near = clamp((z - 60) / (0.3 * st.D + 40), 0, 1);
    return far * near;
  }
  function invalidate() { if (!dirty) { dirty = true; requestAnimationFrame(frame); } }
  function touchFlow() { flowUntil = performance.now() + 1200; }

  // ---- drawing ---------------------------------------------------------------------------------------------------
  function light(pts, from, to, width, alpha, rgb) {
    var pen = false;
    ctx.beginPath();
    for (var i = from; i <= to; i++) {
      if (!proj(pts[i], q)) { pen = false; continue; }
      if (pen) ctx.lineTo(q.x, q.y); else { ctx.moveTo(q.x, q.y); pen = true; }
    }
    ctx.lineWidth = width; ctx.strokeStyle = 'rgba(' + rgb + ',' + alpha + ')'; ctx.stroke();
  }
  // A branch is a hairline, like the rules between rows in Folders: a little stronger in the trunk, thinner toward the tip.
  function strand(pts, split, strength, upTo) {
    var n = Math.min(pts.length - 1, upTo == null ? 1e9 : upTo);
    if (n < 1 || strength < 0.01) return;
    proj(pts[Math.min(split, n)], q);
    var s = Math.min(q.s, 0.9), f = Math.min(1, fogOf(Math.max(q.z, 0.5 * st.D)) * strength);
    var c1 = Math.min(split, n), cuts = [0, c1, Math.min(n, Math.max(c1, Math.round(split + (n - split) * 0.5))), n], ws = [1.9, 1.5, 1.1];
    for (var i = 0; i < 3; i++) if (cuts[i + 1] > cuts[i]) light(pts, cuts[i], cuts[i + 1], Math.max(1, ws[i] * (0.6 + s)), (0.55 + 0.4 * f) * f, LINE2);
  }
  var taken = [], hud = [], hudDirty = true;
  function measureHud() {
    hudDirty = false; hud.length = 0;
    [document.querySelector('.when'), $('hint'), document.querySelector('.controls'), $('tray'), $('by'), $('values'), $('picks'), $('rail'), $('related')].forEach(function (el) {
      if (!el || el.hidden || !el.getClientRects().length) return;
      var r = el.getBoundingClientRect(); if (r.width < 2) return;
      hud.push(r.left - stageRect.left - 8, r.top - stageRect.top - 6, r.right - stageRect.left + 8, r.bottom - stageRect.top + 6);
    });
    // the part of the screen no panel covers: there the tree is kept, and there a leaf you go to is shown
    var x0 = 0.06 * W, x1 = 0.94 * W, y0 = Math.max(96, 0.14 * H), y1 = 0.84 * H, el2 = $('values'), r2, pane = $('pane');
    if (el2.getClientRects().length) { r2 = el2.getBoundingClientRect(); x0 = Math.max(x0, r2.right - stageRect.left + 24); }
    el2 = $('picks'); if (el2.getClientRects().length) { r2 = el2.getBoundingClientRect(); x1 = Math.min(x1, r2.left - stageRect.left - 24); }
    if (!pane.hidden) { r2 = pane.getBoundingClientRect(); if (wide) x1 = Math.min(x1, r2.left - stageRect.left - 70); else y1 = Math.min(y1, r2.top - stageRect.top - 50); }
    if (x1 - x0 < 160) { x0 = 0.06 * W; x1 = 0.94 * W; }
    freeR = [x0, y0, x1, y1];
  }
  function free(x0, y0, x1, y1) { for (var i = 0; i < taken.length; i += 4) if (x0 < taken[i + 2] && x1 > taken[i] && y0 < taken[i + 3] && y1 > taken[i + 1]) return false; return true; }
  function take(x0, y0, x1, y1) { taken.push(x0, y0, x1, y1); }
  function capsule(x0, y0, w, h, r) { ctx.beginPath(); if (ctx.roundRect) ctx.roundRect(x0, y0, w, h, r); else ctx.rect(x0, y0, w, h); }
  // A name over the tree: semibold text on a capsule of the window's colour, the count beside it in grey, tied to its
  // point by a hairline. On: an accent capsule with white text, as a selected item. soft: a place. Returns its rectangle.
  function tag(x, y, name, count, side, state, force, soft) {
    var fw = soft ? '500 12px ' : '600 13px ';
    ctx.font = fw + fText; var nw = ctx.measureText(name).width;
    ctx.font = '400 12px ' + fText; var cw = count ? ctx.measureText(count).width + 6 : 0;
    // a branch in a cloud or on a network share carries the storage mark before its name (DESIGN §19.21)
    var bl = !soft && S.by === 'folder' && SD.BRANCH_LOC ? SD.BRANCH_LOC[name] : null, mw = bl ? 17 : 0;
    var w = 10 + mw + nw + cw + 10, h = 22, x0 = side < 0 ? x - 10 - w : x + 10, y0 = y - h / 2;
    if (x0 < 4) x0 = 4; if (x0 + w > W - 4) x0 = W - 4 - w;
    if (!force && !free(x0 - 4, y0 - 3, x0 + w + 4, y0 + h + 3)) return null;
    take(x0, y0, x0 + w, y0 + h);
    ctx.globalCompositeOperation = 'source-over';
    var held = state === 'held', lit = state === 'on' || held, over = state === 'over', a = state === 'dim' ? 0.45 : 1;
    ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + LINE2 + ',' + a + ')';
    ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(side < 0 ? x0 + w : x0, y0 + h / 2); ctx.stroke();
    capsule(x0, y0, w, h, h / 2);
    if (lit) { ctx.fillStyle = 'rgb(' + ARC + ')'; ctx.shadowColor = SHADOW; ctx.shadowBlur = 6; ctx.shadowOffsetY = 1; ctx.fill(); ctx.shadowBlur = 0; ctx.shadowOffsetY = 0; }
    else { ctx.fillStyle = over ? 'rgba(' + PANEL + ',0.97)' : 'rgba(' + GROUNDRGB + ',0.86)'; ctx.fill(); }
    ctx.textBaseline = 'middle'; ctx.textAlign = 'left';
    ctx.font = fw + fText; ctx.fillStyle = lit ? 'rgb(' + ONACC + ')' : 'rgba(' + (soft ? SOFT : INK) + ',' + a + ')';
    if (bl) storageMark(bl.kind === 'network' ? 'network' : 'synced', x0 + 10 + 6, y0 + h / 2, 6, ctx.fillStyle);
    ctx.fillText(name, x0 + 10 + mw, y0 + h / 2 + 0.5);
    if (count) { ctx.font = '400 12px ' + fText; ctx.fillStyle = lit ? 'rgba(' + ONACC + ',0.8)' : 'rgba(' + SOFT + ',' + a + ')'; ctx.fillText(count, x0 + 10 + mw + nw + 6, y0 + h / 2 + 0.5); }
    return [x0, y0, x0 + w, y0 + h];
  }
  // A small document icon in the kind's system colour, as Finder shows an icon; h is its height.
  function docIcon(x, y, h, rgb, a) {
    var w = h * 0.78, x0 = x - w / 2, y0 = y - h / 2, f = w * 0.34, r = Math.max(1, h * 0.12);
    ctx.beginPath(); ctx.moveTo(x0 + r, y0); ctx.lineTo(x0 + w - f, y0); ctx.lineTo(x0 + w, y0 + f); ctx.lineTo(x0 + w, y0 + h - r);
    ctx.quadraticCurveTo(x0 + w, y0 + h, x0 + w - r, y0 + h); ctx.lineTo(x0 + r, y0 + h); ctx.quadraticCurveTo(x0, y0 + h, x0, y0 + h - r);
    ctx.lineTo(x0, y0 + r); ctx.quadraticCurveTo(x0, y0, x0 + r, y0); ctx.closePath();
    ctx.fillStyle = 'rgba(' + rgb + ',' + a + ')'; ctx.fill();
    if (h >= 10) { ctx.beginPath(); ctx.moveTo(x0 + w - f, y0); ctx.lineTo(x0 + w - f, y0 + f); ctx.lineTo(x0 + w, y0 + f); ctx.fillStyle = 'rgba(255,255,255,' + 0.45 * a + ')'; ctx.fill(); }
  }
  function dot(x, y, r, rgb, a) { ctx.beginPath(); ctx.arc(x, y, r, 0, 6.2832); ctx.fillStyle = 'rgba(' + rgb + ',' + a + ')'; ctx.fill(); }
  function ringAt(y, rad, steps) {
    var c = centre(y), pen = false, right = null;
    ctx.beginPath();
    for (var a = 0; a <= steps; a++) {
      if (!proj([c[0] + Math.cos(a / steps * 6.2832) * rad, y, c[2] + Math.sin(a / steps * 6.2832) * rad], q)) { pen = false; continue; }
      if (pen) ctx.lineTo(q.x, q.y); else { ctx.moveTo(q.x, q.y); pen = true; }
      if (!right || q.x > right.x) right = { x: q.x, y: q.y };
    }
    return right;
  }

  var dayFmt = null;
  function shortDay(ms) { if (!dayFmt) { try { dayFmt = new Intl.DateTimeFormat(window.StromI18n && StromI18n.lang() !== 'en' ? StromI18n.lang() : 'en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }); } catch (err) { dayFmt = { format: function (d) { return d.toISOString().slice(5, 10); } }; } } return dayFmt.format(new Date(ms)); }
  function isHov(l) { return S.hover === l.f.id || S.spot === l.f.id || S.kin[l.f.id] === 1 ? 1 : 0; }
  function nameLeaf(l2, hv) {
    var f2 = l2.f; ctx.font = '400 12px ' + fText;
    var nw = ctx.measureText(f2.name).width, tw = 14 + nw + ctx.measureText('.' + f2.ext).width;
    var x0 = clamp(l2.sp.x - tw / 2, 6, W - tw - 6), y0 = l2.sp.y + l2.sh / 2 + 12;
    if (!hv && !free(x0 - 4, y0 - 9, x0 + tw + 4, y0 + 9)) {
      if (!l2.lit) return;
      // a file you use a lot is named even in a crowd: above its leaf, or beside it
      var alt = [[l2.sp.x - tw / 2, l2.sp.y - l2.sh / 2 - 12], [l2.sp.x + l2.sw / 2 + 10, l2.sp.y], [l2.sp.x - l2.sw / 2 - 10 - tw, l2.sp.y]], okAt = -1;
      for (var a = 0; a < alt.length && okAt < 0; a++) if (alt[a][0] > 6 && alt[a][0] + tw < W - 6 && alt[a][1] > 80 && free(alt[a][0] - 4, alt[a][1] - 9, alt[a][0] + tw + 4, alt[a][1] + 9)) okAt = a;
      if (okAt < 0) return;
      x0 = alt[okAt][0]; y0 = alt[okAt][1];
    }
    take(x0, y0 - 9, x0 + tw, y0 + 9); shownNames.push(l2.f.id);
    // a small label: the kind's icon, the name, its extension in grey, on a capsule
    var ta = f2.rel < 0.5 && !hv && !l2.lit ? 0.72 : 1;
    capsule(x0 - 7, y0 - 10, tw + 16, 20, 10); ctx.fillStyle = hv ? 'rgba(' + PANEL + ',0.97)' : 'rgba(' + GROUNDRGB + ',0.86)'; ctx.fill();
    docIcon(x0 + 3, y0, 11, kindRgb(f2), 1);
    ctx.fillStyle = 'rgba(' + INK + ',' + ta + ')'; ctx.fillText(f2.name, x0 + 14, y0 + 0.5);
    ctx.fillStyle = 'rgba(' + SOFT + ',' + ta + ')'; ctx.fillText('.' + f2.ext, x0 + 14 + nw, y0 + 0.5);
  }
  // A highway: the way to a file you use a lot, wider and brighter the more you use it. A favorite's way is amber.
  function highway(l) {
    var p = pathOf(l), n = p.length - 1;
    proj(p[l.pk], q);
    var s = Math.min(q.s, 0.9), f = Math.min(1, fogOf(Math.max(q.z, 0.5 * st.D)) * l.tp.vis * l.tp.dim), hot = l.f.id === S.spot;
    var k = Math.max(l.lit, hot ? 0.9 : 0);
    // a road on a map: a dark casing so it reads over the branches, then one solid line, wider the more it is used
    if (l.rank < 0 && !hot) {      // kept, not much used: an amber way, from where its branch leaves the trunk
      light(p, l.pk, n, 4 + 2 * s, 0.9 * f, GROUNDRGB);
      light(p, l.pk, n, 1.4 + 0.6 * s, f, AMBER);
      return;
    }
    var w = (1.1 + 1.7 * k) * (0.7 + 0.45 * s);
    light(p, 0, n, w + 3, 0.9 * f, GROUNDRGB);
    light(p, 0, n, w, Math.min(0.9, (0.45 + 0.45 * k) * f), ARC);
  }
  // A pulse of light that runs once along a way: when the tree opens, when you point at a file in a list, when you open one.
  function pulse(l, delay) { if (reduced || !l) return; pulses.push({ l: l, t0: performance.now() + (delay || 0), ms: Math.min(1600, 520 + 11 * pathOf(l).length) }); invalidate(); }
  function drawPulses(tn) {
    for (var i = pulses.length - 1; i >= 0; i--) {
      var pu = pulses[i], u = (tn - pu.t0) / pu.ms, l = pu.l;
      if (u >= 1 || byId[l.f.id] !== l) { pulses.splice(i, 1); continue; }
      if (u < 0 || l.outT || l.tp.vis < 0.5) continue;
      var p = l.path || (l.path = pathOf(l)), at = u * (p.length - 1), i0 = Math.floor(at), fr = at - i0, A = p[i0], Bq = p[Math.min(i0 + 1, p.length - 1)];
      if (!proj([A[0] + (Bq[0] - A[0]) * fr, A[1] + (Bq[1] - A[1]) * fr, A[2] + (Bq[2] - A[2]) * fr], q)) continue;
      var rr = Math.max(2.2, 3.6 * Math.min(q.s, 1.1)), f = Math.min(1, fogOf(q.z) * 1.2), hx = q.x, hy = q.y;
      if (i0 > 0) light(p, Math.max(0, i0 - 3), i0, 2, 0.8 * f, ARC);
      ctx.beginPath(); ctx.arc(hx, hy, rr, 0, 6.2832); ctx.fillStyle = 'rgba(' + ARC + ',' + f + ')'; ctx.fill();
      ctx.lineWidth = 2; ctx.strokeStyle = 'rgba(' + GROUNDRGB + ',' + f + ')'; ctx.stroke();
    }
  }

  function draw() {
    var t0d = performance.now(), i, k;
    TC.basis(st, W, H, B);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.globalCompositeOperation = 'source-over'; ctx.globalAlpha = 1; ctx.shadowBlur = 0; ctx.setLineDash([]);
    ctx.fillStyle = GROUNDC; ctx.fillRect(0, 0, W, H);      // the same flat ground as the file list
    taken.length = 0; tagHits.length = 0; shownNames.length = 0;
    var e = depth(), pane = $('pane'), sr = stageRect;
    if (!pane.hidden) { var pr = pane.getBoundingClientRect(); take(pr.left - sr.left - 10, pr.top - sr.top - 10, pr.right - sr.left + 10, pr.bottom - sr.top + 10); }
    if (hudDirty) measureHud();
    for (i = 0; i < hud.length; i += 4) take(hud[i], hud[i + 1], hud[i + 2], hud[i + 3]);
    var growH = hOf(S.grow);

    var sh = S.shape * S.shape * (3 - 2 * S.shape), net = S.shape > 0.5;
    ctx.globalCompositeOperation = 'source-over';
    ctx.globalAlpha = 1 - sh;      // what belongs to the tree only
    if (sh < 0.98) {
    // the floor: the dot grid of the list, laid flat in space so you can see how far away things are
    ctx.fillStyle = 'rgba(' + LINE2 + ',1)';
    for (i = 0; i < floor.length; i++) {
      if (!proj(floor[i], q)) continue;
      var fa = Math.min(1, fogOf(q.z)) * 0.8; if (fa < 0.04) continue;
      var fr = clamp(1.6 * q.s * 1.5, 1, 2.2);
      ctx.globalAlpha = (1 - sh) * fa; ctx.fillRect(q.x - fr, q.y - fr * 0.5, 2 * fr, fr);
    }
    ctx.globalAlpha = 1 - sh;
    [260, 520, 780, 1040].forEach(function (rad, ri) {
      var c0 = [0, GROUND, 0], pen = false;
      ctx.beginPath();
      for (var a = 0; a <= 64; a++) {
        if (!proj([c0[0] + Math.cos(a / 64 * 6.2832) * rad, GROUND, Math.sin(a / 64 * 6.2832) * rad], q)) { pen = false; continue; }
        if (pen) ctx.lineTo(q.x, q.y); else { ctx.moveTo(q.x, q.y); pen = true; }
      }
      ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + LINE2 + ',' + (0.5 - ri * 0.08) + ')'; ctx.stroke();
    });
    roots.forEach(function (r) { strand(r.pts, 0, S.lens < 0 || S.lens === r.j ? 0.8 : 0.3); });
    // time marks on the trunk
    marks.forEach(function (m) {
      var right = ringAt(hOf(m.t), 72, 48);
      ctx.setLineDash([2, 4]); ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + LINE2 + ',0.7)'; ctx.stroke(); ctx.setLineDash([]);
      m.sx = right ? right.x : -1e4; m.sy = right ? right.y : -1e4;
    });
    // where you are in time: a bright ring that climbs with you
    if (e > 0.06 && S.grow >= 1 && !net) {
      ringAt(ringY, 72, 48);
      ctx.lineWidth = 1.5; ctx.strokeStyle = 'rgba(' + ARC + ',0.95)'; ctx.stroke();
      ringAt(ringY, 140 + 700 * Math.pow(clamp((ringY - 110) / (HGT - 110), 0, 1), 0.75), 96);
      ctx.setLineDash([2, 6]); ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + ARC + ',0.45)'; ctx.stroke(); ctx.setLineDash([]);
    }
    // the trunk and the branches
    var topIdx = Math.max(1, Math.round((growH - 20) / 20));
    fillers.forEach(function (fp) { strand(fp, fp.length - 1, 0.5, topIdx); });
    topics.forEach(function (tp) {
      var a = tp.vis * tp.dim;
      if (a < 0.01) return;
      if (S.over === tp && !S.carry) a = Math.min(1.4, a * 1.3 + 0.25); else if (!S.focus) a *= 0.8;
      var upTo = S.grow >= 1 ? null : (S.grow < tp.tb ? Math.round((growH - 30) / 20) : tp.split + Math.round(STEPS * (S.grow - tp.tb) / (1 - tp.tb)));
      strand(tp.pts, tp.split, a, upTo);
      tp.limbs.forEach(function (lb) { if (S.grow > lb.ts && !lb.gone) strand(lb.pts, 0, 0.7 * a, S.grow >= 1 ? null : Math.round(20 * (S.grow - lb.ts) / (1 - lb.ts))); });
    });
    }
    ctx.globalAlpha = sh;          // what belongs to the net only
    if (sh > 0.02 && !S.related) {
      topics.forEach(function (tp) { var a = tp.vis * tp.dim; if (a > 0.01) strand(tp.npts, 0, (S.over === tp ? 1.3 : 0.9) * a); });
      if (proj(C0, q)) {
        var cr = Math.max(10, 40 * Math.min(q.s, 1.2));      // the search: a disc with a dot
        ctx.beginPath(); ctx.arc(q.x, q.y, cr, 0, 6.2832); ctx.fillStyle = GROUNDC; ctx.shadowColor = SHADOW; ctx.shadowBlur = 10; ctx.shadowOffsetY = 2; ctx.fill(); ctx.shadowBlur = 0; ctx.shadowOffsetY = 0;
        ctx.lineWidth = 0.5; ctx.strokeStyle = 'rgb(' + LINE + ')'; ctx.stroke();
        dot(q.x, q.y, Math.max(4, cr * 0.22), ARC, 1);
      }
    }
    ctx.globalAlpha = 1;
    // wired together: files opened in the same sitting. The strongest are always faintly there; those of the file
    // you hold or point at are lit.
    if (S.grow >= 1) for (i = 0; i < wires.length; i++) {
      var wr = wires[i], A = byId[wr.a], Bl = byId[wr.b];
      if (!A || !Bl || A.outT || Bl.outT || A.tp.vis < 0.5 || Bl.tp.vis < 0.5) continue;
      var hotw = S.held === wr.a || S.held === wr.b || S.hover === wr.a || S.hover === wr.b || S.spot === wr.a || S.spot === wr.b;
      var relC = false;
      if (S.related) { relC = wr.a === S.related.id || wr.b === S.related.id; hotw = relC || S.held === wr.a || S.held === wr.b || S.hover === wr.a || S.hover === wr.b; }
      if (!hotw && i >= 10 && !S.related) continue;
      var arc = [], mxp = [(A.P[0] + Bl.P[0]) * 0.325, (A.P[1] + Bl.P[1]) / 2 + 70 - (net ? (((A.P[1] + Bl.P[1]) / 2) - C0[1]) * 0.35 + 70 : 0), (A.P[2] + Bl.P[2]) * 0.325];
      if (S.related) mxp = [(A.P[0] + Bl.P[0]) / 2, (A.P[1] + Bl.P[1]) / 2, (A.P[2] + Bl.P[2]) / 2];      // straight: the ring is the picture
      for (k = 0; k <= 12; k++) { var uu = k / 12, w0 = (1 - uu) * (1 - uu), w1 = 2 * uu * (1 - uu), w2 = uu * uu; arc.push([w0 * A.P[0] + w1 * mxp[0] + w2 * Bl.P[0], w0 * A.P[1] + w1 * mxp[1] + w2 * Bl.P[1], w0 * A.P[2] + w1 * mxp[2] + w2 * Bl.P[2]]); }
      ctx.setLineDash(hotw ? [] : [2, 5]);
      light(arc, 0, 12, hotw ? 1.5 : 1, (hotw ? 0.95 : 0.5) * Math.min(1, 0.4 + wr.w / 3) * Math.min(A.tp.dim, Bl.tp.dim), hotw ? ARC : LINE2);
      ctx.setLineDash([]);
      if (S.related && (wr.a === S.related.id || wr.b === S.related.id) && proj(arc[6], q)) {      // how often the two were opened together, on the link
        var wt = wr.n + '×'; ctx.font = '500 11px ' + fText; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; var ww = ctx.measureText(wt).width;
        capsule(q.x - ww / 2 - 5, q.y - 8, ww + 10, 16, 8); ctx.fillStyle = 'rgba(' + GROUNDRGB + ',0.92)'; ctx.fill(); ctx.fillStyle = 'rgb(' + ARC + ')'; ctx.fillText(wt, q.x, q.y + 0.5); ctx.textAlign = 'left';
      }
    }
    // highways: the ways you take most, from the ground to the leaf
    if (S.grow >= 1 && !S.related) for (k = 0; k < 2; k++) for (i = 0; i < leaves.length; i++) {      // the amber ways first, the white ones over them
      var lh = leaves[i], white = lh.rank >= 0 || lh.f.id === S.spot;
      if (!white && lh.amber === false && S.held !== lh.f.id && S.hover !== lh.f.id) continue;      // beyond 80 favourites: a path only when asked for
      if ((lh.lit || white) && white === (k === 1) && !lh.outT && lh.tp.vis > 0.5) highway(lh);
    }
    drawPulses(performance.now());
    // leaves, far to near
    for (i = 0; i < leaves.length; i++) {
      var l0 = leaves[i];
      l0.on = l0.tp.vis > 0.05 && l0.out < 0.98 && (net || l0.t <= S.grow + 1e-6);
      if (!l0.on) continue;
      var P = l0.P;
      if (l0.out > 0) P = [P[0], P[1] - 260 * l0.out * l0.out, P[2]];
      l0.on = proj(P, l0.sp); proj(l0.B, l0.sb);
    }
    leaves.sort(function (x, y) { return y.sp.z - x.sp.z; });
    var stalks = [[], [], [], []];
    var named = [], lead = [], mid = [], leadN = clamp(Math.round((freeR[2] - freeR[0]) * (freeR[3] - freeR[1]) / 110000), 2, 5);     // a small window names fewer
    for (i = 0; i < leaves.length; i++) {
      var l = leaves[i];
      l.rr = null;
      if (!l.on) continue;
      var p = l.sp, f = l.f, sel = S.held === f.id || S.multi[f.id] === 1, hov = S.hover === f.id || S.spot === f.id || S.kin[f.id] === 1, weak = f.rel < 0.5 && !l.lit ? 0.7 : 1;
      // at the whole tree the files you rarely touch stand back, so the highways are what you see first
      var back = l.lit || sel || hov || S.query || S.focus ? 1 : 0.55 + 0.45 * clamp(e / 0.3, 0, 1);
      var fresh = S.since > 0 && f.changed >= S.since, stale2 = S.since > 0 && !fresh && !sel;      // “changed since”: what is not new stands back
      var al = Math.min(1, fogOf(p.z)) * l.tp.vis * (sel ? 1 : l.tp.dim * l.dim) * (1 - l.out) * back * (stale2 ? 0.14 : 1);
      var rh = ROW_H * p.s * (0.86 + 0.28 * f.rel), dr = clamp(rh * 0.2, 2.6, 6) * (hov ? 1.3 : 1);
      if (sel) rh = Math.max(rh * 1.1, 24);
      if (S.related) rh = Math.max(rh, 24);
      rh = Math.min(rh, sel ? 38 : 34);      // close up a row stays the size of a row, it does not become a wall
      l.sw = l.sh = 2 * dr + 6;
      if (al < 0.02 || p.x < -60 || p.x > W + 60 || p.y < -60 || p.y > H + 60) { l.on = al >= 0.02; continue; }
      // the stalk from its twig: a hairline
      if (l.out === 0 && !S.related) {
        if (!sel && rh < 21) {      // far dots: their stalks are stroked together afterwards, in four strengths (one stroke each, not 1,500)
          var sdx = p.x - l.sb.x, sdy = p.y - l.sb.y, sdl = Math.hypot(sdx, sdy);
          if (sdl > dr + 2) { var sk = (sdl - dr - 1) / sdl, bk = stalks[al >= 0.75 ? 0 : al >= 0.5 ? 1 : al >= 0.25 ? 2 : 3]; bk.push(l.sb.x, l.sb.y, l.sb.x + sdx * sk, l.sb.y + sdy * sk); }
        } else { ctx.beginPath(); ctx.moveTo(l.sb.x, l.sb.y); ctx.lineTo(p.x, p.y); ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + (sel ? ARC : LINE2) + ',' + (sel ? 1 : 0.8 * al) + ')'; ctx.stroke(); }
      }
      if ((rh >= 21 || sel || S.related) && l.out === 0) {
        // near: a row of the Finder list, floating: icon on the point, the name, then size and date in grey
        var fs = clamp(rh * 0.5, 11, 15), pad = rh * 0.42, x0r = p.x - pad, y0r = p.y - rh / 2, gap = fs * 1.1, full = rh >= 27;
        ctx.font = '400 ' + fs.toFixed(1) + 'px ' + fText;
        var nw = ctx.measureText(f.name).width, ew = ctx.measureText('.' + f.ext).width, szT = '', dtT = '', szW = 0, dtW = 0, mfs = fs * 0.9;
        if (full) { szT = SD.fmtSize(f.size); dtT = SD.fmtDate(f.changed); ctx.font = '400 ' + mfs.toFixed(1) + 'px ' + fText; szW = Math.max(ctx.measureText(szT).width, mfs * 4.4); dtW = ctx.measureText(dtT).width; }
        var ih = fs * 1.15, nameX = x0r + pad + ih * 0.39 + gap * 0.7, favW = f.fav ? fs * 1.1 : 0, tagW = f.labels && f.labels.length ? fs * (0.5 + 0.45 * Math.min(3, f.labels.length)) : 0, stW = f.storage === 'synced' || f.storage === 'online' || f.storage === 'network' ? fs * 1.3 : 0, rw = nameX - x0r + nw + ew + favW + tagW + stW + (full ? gap * 2 + szW + gap + dtW : 0) + pad;
        var pa = Math.min(1, al * 1.5), rad = Math.min(7, rh * 0.28);
        capsule(x0r, y0r, rw, rh, rad);
        ctx.shadowColor = SHADOW; ctx.shadowBlur = sel ? 12 : 8; ctx.shadowOffsetY = sel ? 3 : 2; ctx.globalAlpha = pa;
        ctx.fillStyle = sel ? 'rgb(' + ARC + ')' : (hov ? 'rgb(' + PANEL + ')' : GROUNDC); ctx.fill();
        ctx.shadowBlur = 0; ctx.shadowOffsetY = 0; ctx.globalAlpha = 1;
        if (!sel) { ctx.lineWidth = 0.5; ctx.strokeStyle = 'rgba(' + LINE + ',' + pa + ')'; ctx.stroke(); }
        docIcon(p.x, p.y, ih, kindRgb(f), pa);
        var ta = (sel || hov ? 1 : (0.75 + 0.25 * weak)) * pa, ink = sel ? ONACC : INK, soft = sel ? ONACC : SOFT, sa = sel ? 0.8 : 1;
        ctx.textBaseline = 'middle'; ctx.textAlign = 'left'; ctx.font = '400 ' + fs.toFixed(1) + 'px ' + fText;
        ctx.fillStyle = 'rgba(' + ink + ',' + ta + ')'; ctx.fillText(f.name, nameX, p.y + 0.5);
        ctx.fillStyle = 'rgba(' + soft + ',' + ta * sa + ')'; ctx.fillText('.' + f.ext, nameX + nw, p.y + 0.5);
        if (f.labels && f.labels.length && window.StromClassic) {      // its tags, as Finder shows them: dots after the name
          var tx2 = nameX + nw + ew + (f.fav ? favW : 0) + fs * 0.35;
          f.labels.slice(0, 3).forEach(function (lb, ti) { var tc = StromClassic.tagColor(lb); if (!tc || !TAGRGB[tc]) return; ctx.beginPath(); ctx.arc(tx2 + ti * fs * 0.45, p.y, fs * 0.26, 0, 6.2832); ctx.fillStyle = 'rgb(' + TAGRGB[tc] + ')'; ctx.fill(); ctx.lineWidth = 1; ctx.strokeStyle = sel ? 'rgb(' + ONACC + ')' : GROUNDC; ctx.stroke(); });
        }
        if (stW) storageMark(f.storage, nameX + nw + ew + (f.fav ? favW : 0) + tagW + fs * 0.75, p.y, fs * 0.42, sel ? 'rgba(' + ONACC + ',' + ta + ')' : 'rgba(' + SOFT + ',' + pa + ')');
        if (f.fav) { ctx.font = '400 ' + (fs * 0.85).toFixed(1) + 'px ' + fText; ctx.fillStyle = sel ? 'rgba(' + ONACC + ',' + ta + ')' : 'rgba(' + AMBER + ',' + pa + ')'; ctx.fillText('★', nameX + nw + ew + fs * 0.3, p.y + 0.5); }
        if (full) {
          ctx.font = '400 ' + mfs.toFixed(1) + 'px ' + fText; ctx.fillStyle = 'rgba(' + soft + ',' + ta * sa + ')';
          var cx2 = nameX + nw + ew + favW + tagW + stW + gap * 2;
          ctx.textAlign = 'right'; ctx.fillText(szT, cx2 + szW, p.y + 0.5); ctx.textAlign = 'left'; ctx.fillText(dtT, cx2 + szW + gap, p.y + 0.5);
        }
        l.rr = [x0r, y0r, x0r + rw, y0r + rh]; l.sw = rw; l.sh = rh;
        continue;
      }
      // far: a dot in the kind's colour, like a Finder tag
      dot(p.x, p.y, dr * 0.8, kindRgb(f), Math.min(1, al * (0.55 + 0.45 * weak) * 1.3));
      if (hov) { ctx.beginPath(); ctx.arc(p.x, p.y, dr + 3.5, 0, 6.2832); ctx.lineWidth = 1.5; ctx.strokeStyle = 'rgb(' + ARC + ')'; ctx.stroke(); }
      if (f.fav) { ctx.font = '400 9px ' + fText; ctx.textBaseline = 'middle'; ctx.textAlign = 'center'; ctx.fillStyle = 'rgba(' + AMBER + ',' + Math.min(1, 0.3 + al) + ')'; ctx.fillText('★', p.x + dr + 4, p.y - dr - 2); ctx.textAlign = 'left'; }
      var seen = p.x > 24 && p.x < W - 24 && p.y > 70 && l.out === 0;
      if (fresh) { ctx.beginPath(); ctx.arc(p.x, p.y, dr + 2.5, 0, 6.2832); ctx.lineWidth = 1.5; ctx.strokeStyle = 'rgba(' + ARC + ',0.9)'; ctx.stroke(); }
      if (hov && l.out === 0) named.push(l);
      else if (seen && fresh && al > 0.3) mid.push(l);
      else if (seen && l.rank >= 0 && l.rank < leadN && al > 0.3) lead.push(l);
      else if (seen && l.top && al > 0.3 && e > 0.04 && e <= 0.5 && !S.query) mid.push(l);      // halfway in: the three files that matter most on each branch
      else if (seen && al > 0.6 && (S.query ? rh >= 7 : rh >= 9 && e > 0.14)) named.push(l);
    }
    for (k = 0; k < 4; k++) {
      var bk2 = stalks[k]; if (!bk2.length) continue;
      ctx.beginPath(); for (i = 0; i < bk2.length; i += 4) { ctx.moveTo(bk2[i], bk2[i + 1]); ctx.lineTo(bk2[i + 2], bk2[i + 3]); }
      ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + LINE2 + ',' + (0.8 * [0.9, 0.62, 0.38, 0.14][k]) + ')'; ctx.stroke();
    }
    ctx.globalCompositeOperation = 'source-over';
    // the held leaf: a trace to its pane
    var held = S.held != null ? byId[S.held] : null;
    if (held && held.on && !pane.hidden && wide) {
      var hp = held.sp, pr2 = pane.getBoundingClientRect(), ex = pr2.left - sr.left, ey = pr2.top - sr.top + 46, mx = ex - Math.abs(ey - hp.y) - 24;
      var hx0 = held.rr ? held.rr[2] : hp.x + held.sw * 0.75;
      ctx.beginPath(); ctx.moveTo(hx0, hp.y);
      if (mx > hx0 + 8) { ctx.lineTo(mx, hp.y); ctx.lineTo(ex - 24, ey); } else ctx.lineTo(ex - 24, ey);
      ctx.lineTo(ex, ey);
      ctx.lineWidth = 1.5; ctx.strokeStyle = 'rgba(' + ARC + ',0.9)'; ctx.stroke();
      ctx.beginPath(); ctx.arc(ex - 24, ey, 3, 0, 6.2832); ctx.fillStyle = 'rgb(' + ARC + ')'; ctx.fill();
    }
    if (held && held.on) { if (held.rr) take(held.rr[0] - 4, held.rr[1] - 4, held.rr[2] + 4, held.rr[3] + 4); else take(held.sp.x - held.sw, held.sp.y - held.sh, held.sp.x + held.sw, held.sp.y + held.sh); }
    // names: the dates on the trunk, the branches at their tips, the places at the roots, the leaves you are near
    ctx.textBaseline = 'middle'; ctx.textAlign = 'left';
    marks.forEach(function (m) {
      if (m.t > S.grow + 1e-6 || net) return;
      ctx.font = '400 11px ' + fText; var tw = ctx.measureText(m.label).width, x0 = m.sx + 12, y0 = m.sy;
      if (x0 < 0 || x0 + tw > W || !free(x0 - 2, y0 - 8, x0 + tw + 2, y0 + 8)) return;
      take(x0, y0 - 8, x0 + tw, y0 + 8);
      ctx.strokeStyle = 'rgba(' + ARC + ',0.5)'; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(m.sx + 2, y0); ctx.lineTo(m.sx + 9, y0); ctx.stroke();
      ctx.fillStyle = 'rgba(' + SOFT + ',1)'; ctx.fillText(m.label, x0, y0 + 0.5);
    });
    proj(centre(st.yc), q2);
    var trunkX = q2.x;
    var qLabel = null;      // the search's own name in the net claims its place before the branch names do
    if (net && !S.related && proj(C0, q)) {
      ctx.font = '600 13px ' + fText; var qt0 = S.query.trim() || $('query').textContent, qw0 = ctx.measureText(qt0).width;
      qLabel = { t: qt0, x: q.x, y: q.y, w: qw0 }; take(q.x - qw0 / 2 - 8, q.y + 18, q.x + qw0 / 2 + 8, q.y + 42);
    }
    lead.sort(function (x, y) { return x.rank - y.rank; }).forEach(function (l2) { nameLeaf(l2, false); });
    topics.slice().sort(function (x, y) { return (y === S.focus) - (x === S.focus) || y.rel - x.rel; }).forEach(function (tp) {
      if (tp.pruned || tp.vis < 0.5 || (!net && tp.tb > S.grow) || S.related) return;
      if (S.carry && S.carry.tp === tp) return;
      // the name sits a little past the middle of the branch; when that is out of view it rides on a part that is in view
      var order = [20, 24, 16, 28, 12, 32, 8, 36, 4];
      var state = S.focus === tp ? 'on' : (S.over === tp ? 'over' : (S.focus ? 'dim' : 'idle')), nLeft = tp.leaves.filter(function (l2) { return l2.outT === 0; }).length, cnt = L(nLeft + (nLeft === 1 ? ' file' : ' files')) + (e < 0.3 && tp.last ? ' · ' + shortDay(tp.last) : ''), r = null;
      for (var u = 0; u < order.length && !r; u++) {
        var Pt = net ? tp.N : tp.pts[tp.split + order[u]];
        if (!proj(Pt, q) || q.x < 30 || q.x > W - 30 || q.y < 100 || q.y > H - 70) continue;
        var sd = q.x < trunkX ? -1 : 1;
        r = tag(q.x, q.y - 6, tp.name, cnt, sd, state, false) || tag(q.x, q.y - 6, tp.name, cnt, -sd, state, false);
      }
      if (!r && proj(net ? tp.N : tp.pts[tp.split + 22], q) && q.x > 0 && q.x < W && q.y > 60 && q.y < H - 40) {
        var bx = q.x, by = q.y, left = bx < trunkX, ax = left ? freeR[0] + 16 : freeR[2] - 16;
        for (var v = 0; v < 13 && !r; v++) {
          var ty = clamp(by + (v % 2 ? 1 : -1) * Math.ceil(v / 2) * 27, freeR[1] + 6, H - 96);
          r = tag(ax, ty, tp.name, cnt, left ? 1 : -1, state, false);
          if (r) { ctx.beginPath(); ctx.moveTo(bx, by); ctx.lineTo(left ? r[2] + 14 : r[0] - 14, ty); ctx.lineTo(left ? r[2] : r[0], ty); ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + ARC + ',' + (state === 'dim' ? 0.2 : 0.45) + ')'; ctx.stroke(); }
        }
      }
      if (!r && S.focus === tp && proj(tp.pts[tp.split + 20], q)) r = tag(clamp(q.x, 40, W - 40), clamp(q.y - 6, 110, H - 80), tp.name, cnt, q.x < trunkX ? -1 : 1, state, true);
      if (r) tagHits.push({ type: 'topic', tp: tp, r: r });
      // the earlier files of the branch, folded into one bundle near where it leaves the trunk: a click unfolds some
      if (tp.more > 0 && !net && proj(tp.pts[Math.min(tp.pts.length - 1, tp.split + 5)], q) && q.x > 30 && q.x < W - 30 && q.y > 100 && q.y < H - 70) {
        var rb = tag(q.x, q.y + 6, '+ ' + tp.more.toLocaleString('en-US') + ' ' + L('earlier'), '', q.x < trunkX ? -1 : 1, 'idle', false, true);
        if (rb) tagHits.push({ type: 'bundle', tp: tp, r: rb });
      }
    });
    roots.forEach(function (rt) {
      var end = rt.pts[rt.pts.length - 1];
      if (net || !proj(end, q) || q.y > H - 14 || q.y < 96) return;
      var r = tag(q.x, q.y + 4, rt.name, '' + rt.n, q.x < trunkX ? -1 : 1, S.lens === rt.j ? 'on' : (S.lens >= 0 ? 'dim' : 'idle'), false, true);
      if (r) tagHits.push({ type: 'place', j: rt.j, r: r });
    });
    mid.sort(function (x, y) { return y.use - x.use; }).forEach(function (l2) { nameLeaf(l2, false); });
    named.sort(function (x, y) { return isHov(y) - isHov(x) || y.lit - x.lit || y.sw - x.sw; }).forEach(function (l2) { nameLeaf(l2, isHov(l2)); });
    if (qLabel) {
      ctx.font = '600 13px ' + fText; ctx.textAlign = 'center';
      capsule(qLabel.x - qLabel.w / 2 - 9, qLabel.y + 20, qLabel.w + 18, 20, 10); ctx.fillStyle = 'rgba(' + GROUNDRGB + ',0.9)'; ctx.fill();
      ctx.fillStyle = 'rgba(' + INK + ',1)'; ctx.fillText(qLabel.t, qLabel.x, qLabel.y + 30.5); ctx.textAlign = 'left';
    }
    if (S.carry) {
      var cr = tag(S.carry.x - 20, S.carry.y, S.carry.tp.name, '', 1, 'held', true);
      void cr;
    }
    if (S.carryLeaf) tag(S.carryLeaf.x + 4, S.carryLeaf.y, S.carryLeaf.label, '', 1, 'held', true);
    if (S.lasso) {      // the selection rectangle, as in the Finder
      var lx = Math.min(S.lasso.x0, S.lasso.x1), ly = Math.min(S.lasso.y0, S.lasso.y1), lw = Math.abs(S.lasso.x1 - S.lasso.x0), lh2 = Math.abs(S.lasso.y1 - S.lasso.y0);
      ctx.fillStyle = 'rgba(' + ARC + ',0.12)'; ctx.fillRect(lx, ly, lw, lh2); ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(' + ARC + ',0.8)'; ctx.strokeRect(lx + 0.5, ly + 0.5, lw, lh2);
    }
    if (!leaves.some(function (l3) { return l3.outT === 0 && !l3.tp.pruned; })) {
      ctx.font = '400 14px ' + fText; ctx.textAlign = 'center'; ctx.fillStyle = 'rgba(' + SOFT + ',1)';
      ctx.fillText(L('No leaf matches. Press Escape to clear the words.'), W / 2, H * 0.4); ctx.textAlign = 'left';
    }
    if (morph) drawMorph(performance.now());
    var dt = performance.now() - t0d;
    perf.n++; perf.sum += dt; if (dt > perf.max) perf.max = dt;
  }

  // ---- time: camera moves, leaves falling, branches fading, growth ----------------------------------------------
  function frame(t) {
    dirty = false;
    var dtm = Math.min(50, lastT ? t - lastT : 16), active = false, r = reduced ? 1 : 1 - Math.exp(-dtm / 110), i;
    lastT = t;
    if (camAnim) {
      var a = camAnim, u = clamp((t - a.t0) / a.ms, 0, 1), ez = u < 0.5 ? 4 * u * u * u : 1 - Math.pow(-2 * u + 2, 3) / 2;
      TC.mix(a.f, a.to, ez, st);
      if (u >= 1) camAnim = null; else active = true;
      touchFlow();
    }
    if (growAnim) {
      var gu = clamp((t - growAnim.t0) / growAnim.ms, 0, 1);
      S.grow = gu * gu * (3 - 2 * gu);
      if (gu >= 1) { growAnim = null; S.grow = 1; } else active = true;
    }
    for (i = 0; i < topics.length; i++) {
      var tp = topics[i], vt = tp.pruned || tp.gone ? 0 : 1, dt2 = S.focus && S.focus !== tp ? 0.22 : 1;
      if (Math.abs(tp.vis - vt) > 0.004) { tp.vis += (vt - tp.vis) * r; active = true; } else tp.vis = vt;
      if (Math.abs(tp.dim - dt2) > 0.004) { tp.dim += (dt2 - tp.dim) * r; active = true; } else tp.dim = dt2;
    }
    var rf = reduced ? 1 : 1 - Math.exp(-dtm / 190);
    for (i = 0; i < leaves.length; i++) {
      var l = leaves[i], dm = S.lens >= 0 && l.f.place !== S.lens ? 0.16 : 1;
      if (Math.abs(l.out - l.outT) > 0.004) { l.out += (l.outT - l.out) * (l.outT ? rf : r); active = true; } else l.out = l.outT;
      if (Math.abs(l.dim - dm) > 0.004) { l.dim += (dm - l.dim) * r; active = true; } else l.dim = dm;
    }
    if (performance.now() < flowUntil && !reduced) { flow += dtm / 1000; active = true; }
    // pulses end on their own even when nothing draws them (Folders on top, a leaf off screen): a page at rest stops animating
    for (i = pulses.length - 1; i >= 0; i--) { var pz = pulses[i]; if (S.view === 'folders' || t - pz.t0 >= pz.ms || byId[pz.l.f.id] !== pz.l) pulses.splice(i, 1); }
    if (pulses.length) active = true;
    var shT = S.face === 'net' ? 1 : 0, moved2 = false;
    if (S.shape !== shT) {
      var was = S.shape > 0.5;
      S.shape = reduced ? shT : clamp(S.shape + (shT ? 1 : -1) * dtm / 800, 0, 1);
      if ((S.shape > 0.5) !== was) { leaves.forEach(function (l) { l.path = null; }); pulses.length = 0; }
      if (S.shape === shT) contentList = null; else active = true;
      moved2 = true;
    }
    if (netMoving) {
      var far = 0;
      for (i = 0; i < leaves.length; i++) for (var c2 = 0; c2 < 3; c2++) { var dd = leaves[i].PnT[c2] - leaves[i].Pn[c2]; leaves[i].Pn[c2] += dd * r; if (Math.abs(dd) > far) far = Math.abs(dd); }
      if (far < 0.5 || reduced) { leaves.forEach(function (l) { l.Pn[0] = l.PnT[0]; l.Pn[1] = l.PnT[1]; l.Pn[2] = l.PnT[2]; }); netMoving = false; } else active = true;
      if (S.shape > 0.5) leaves.forEach(function (l) { l.path = null; });
      moved2 = true;
    }
    if (moved2 || (growAnim && S.shape > 0.5)) applyShape();
    // a wheel notch is one big step: it is spread over a few frames so the tree glides instead of jumping
    if (glide.x || glide.y || glide.z) {
      var gp = 1 - Math.exp(-dtm / 45), small = Math.abs(glide.x) + Math.abs(glide.y) < 1.5 && Math.abs(glide.z) < 0.004;
      if (small || reduced) { gp = 1; small = true; }
      var gx = glide.x * gp, gy = glide.y * gp, gz = glide.z * gp;
      glide.x -= gx; glide.y -= gy; glide.z -= gz;
      if (gx || gy) flyBy(gx, gy);
      if (gz) zoomBy2(Math.exp(gz), glide.zx, glide.zy);
      if (!small) active = true;
    }
    if (!camAnim) TC.clampState(st, lim);
    if (Math.abs(ringY - st.yc) > 0.5 && !reduced) { ringY += (st.yc - ringY) * (1 - Math.exp(-dtm / 70)); active = true; } else ringY = st.yc;
    if (morph) {
      var mu = (t - morph.t0) / morph.ms;
      if (morph.dir < 0 && mu > 0.72 && !morph.shown) { morph.shown = true; foldersEl.classList.remove('fading'); }      // the list comes in as the rows land
      if (mu >= 1) { var md = morph.dir; draw(); endMorph(md); } else active = true;
    }
    if (S.view === 'tree') { draw(); if (ptr && !hands.twoFinger && !morph) pointAt(); }
    updateReadout(); updateZoomUI();
    if (active) invalidate(); else lastT = 0;
  }
  function copyState(a, b) { b.az = a.az; b.yc = a.yc; b.px = a.px; b.d = a.d; b.D = a.D; return b; }
  function animTo(to, ms) {
    var tg = { az: to.az != null ? TC.turnToward(st.az, to.az) : st.az, yc: to.yc != null ? to.yc : st.yc, px: to.px != null ? to.px : st.px,
      d: to.d != null ? to.d : st.d, D: to.D != null ? to.D : st.D };
    TC.clampState(tg, lim);
    glide.x = glide.y = glide.z = 0; lock = null;
    if (reduced || !ms) { copyState(tg, st); camAnim = null; invalidate(); return; }
    camAnim = { t0: performance.now(), ms: ms, f: copyState(st, {}), to: tg };
    invalidate();
  }
  function stopCam() { camAnim = null; }
  function whole(ms) { animTo({ yc: lim.ycFit, D: lim.dMax, px: 0, d: 0 }, ms == null ? 420 : ms); }
  // What must never all leave the screen: the leaves that are on the tree, then the trunk and the branches.
  function content() {
    if (contentList) return contentList;
    var out = [];
    leaves.forEach(function (l) { if (!l.outT && !l.tp.pruned) out.push(l.P); });
    for (var y = 110; y <= HGT; y += 90) out.push(centre(y));
    if (S.shape > 0.5) { out.push(C0); topics.forEach(function (tp) { if (!tp.pruned && !tp.gone) out.push(tp.N); }); return (contentList = out); }
    topics.forEach(function (tp) { if (!tp.pruned && !tp.gone) for (var k = tp.split + 6; k < tp.pts.length; k += 6) out.push(tp.pts[k]); });
    return (contentList = out);
  }
  function inView(s2) { return TC.keepInView(s2, W, H, content(), lim, freeR); }
  function settleCam() { TC.clampState(st, lim); inView(st); }
  // After leaves fall or a branch is cut: if nothing is left in view, go to what is nearest.
  function findContent() {
    contentList = null;
    var s2 = copyState(camAnim ? camAnim.to : st, {});
    if (inView(s2)) animTo(s2, 420);
  }
  function reveal(l) {
    if (hudDirty) measureHud();
    var s2 = copyState(camAnim ? camAnim.to : st, {});
    if (TC.bring(s2, W, H, l.P, freeR, lim)) animTo(s2, 260);
  }
  // Bring leaves of one branch to you: the branch turns to the front and a little to the left, where its leaves follow
  // the fingers, and they are set in the part of the screen that no panel covers.
  function frameLeaves(ls, ms, closest) {
    if (hudDirty) measureHud();
    var sx = 0, sz = 0;
    ls.forEach(function (l) { sx += l.P[0]; sz += l.P[2]; });
    var side = 50 * Math.PI / 180, az = Math.PI / 2 - Math.atan2(sz, sx) + (wide ? side : 0.6 * side);
    var sa = Math.sin(az), ca = Math.cos(az), lo = 1e9, hi = -1e9, ylo = 1e9, yhi = -1e9, bs = 0;
    ls.forEach(function (l) {
      var a = l.P[0] * ca - l.P[2] * sa; bs += l.P[0] * sa + l.P[2] * ca;
      if (a < lo) lo = a; if (a > hi) hi = a; if (l.P[1] < ylo) ylo = l.P[1]; if (l.P[1] > yhi) yhi = l.P[1];
    });
    var fw = freeR[2] - freeR[0], off = (freeR[0] + freeR[2]) / 2 - W / 2;
    var Dn = clamp(TC.F * Math.max((hi - lo + 260) / (0.86 * fw), (yhi - ylo + 240) / (0.6 * H)), closest || 520, Math.min(S.query ? 2500 : 1500, lim.dMax));
    animTo({ az: az, px: (lo + hi) / 2 - off * Dn / TC.F, yc: (ylo + yhi) / 2, d: Math.max(0, bs / ls.length), D: Dn }, ms == null ? 520 : ms);
  }
  function frameTopic(tp, ms) {
    var ls = tp.leaves.filter(function (l) { return l.outT === 0; });
    if (!ls.length) ls = tp.leaves;
    frameLeaves(S.query ? ls : ls.slice(0, Math.max(3, Math.ceil(ls.length * 0.6))), ms);     // newest first
  }
  // After typing: the tree has shrunk to what matches, and what is left is set before you. One branch comes to the
  // front; several stay a tree, as close as they allow, turned so that most of them face you.
  function fit() {
    var ls = leaves.filter(function (l) { return l.outT === 0 && !l.tp.pruned; });
    if (!S.query) { if (!S.focus && S.held == null) whole(); return; }
    if (!ls.length) { whole(); return; }
    if (S.focus) { frameTopic(S.focus); return; }
    var one = ls.every(function (l) { return l.tp === ls[0].tp; });
    if (one) { frameLeaves(ls); return; }
    if (hudDirty) measureHud();
    var ylo = 1e9, yhi = -1e9, rm = 0, sx = 0, sz = 0;
    ls.forEach(function (l) { var r = Math.hypot(l.P[0], l.P[2]); ylo = Math.min(ylo, l.P[1]); yhi = Math.max(yhi, l.P[1]); rm = Math.max(rm, r); sx += l.P[0] / r; sz += l.P[2] / r; });
    var to = { yc: (ylo + yhi) / 2 + 20, px: 0, d: 0, D: clamp(TC.F * Math.max((yhi - ylo + 340) / (0.8 * H), 0.62 * 2 * (rm + 80) / (0.92 * (freeR[2] - freeR[0]))), 760, lim.dMax) };
    if (Math.hypot(sx, sz) > 0.3 * ls.length) to.az = Math.PI / 2 - Math.atan2(sz, sx);
    animTo(to, 520);
  }
  // Going to one file: it is shown among its nearest neighbours in time on its branch, so you see where it lives.
  function frameLeaf(l) {
    var near = l.tp.leaves.filter(function (x) { return x.outT === 0; }).sort(function (a, b) { return Math.abs(a.t - l.t) - Math.abs(b.t - l.t); }).slice(0, 5);
    frameLeaves(near.length ? near : [l], null, 860);
  }

  // ---- picking ---------------------------------------------------------------------------------------------------
  function tagAt(x, y) { for (var i = tagHits.length - 1; i >= 0; i--) { var r = tagHits[i].r; if (x >= r[0] - 4 && x <= r[2] + 4 && y >= r[1] - 5 && y <= r[3] + 5) return tagHits[i]; } return null; }
  function leafAt(x, y) {
    for (var j = leaves.length - 1; j >= 0; j--) {      // a row is hit anywhere on it; the nearest row is on top
      var lr = leaves[j], rr = lr.rr;
      if (rr && lr.on && !lr.outT && !lr.tp.pruned && x >= rr[0] && x <= rr[2] && y >= rr[1] - 2 && y <= rr[3] + 2) return lr;
    }
    var best = null, bd = 1e9, slack = coarse ? 22 : 14;
    for (var i = leaves.length - 1; i >= 0; i--) {
      var l = leaves[i];
      if (!l.on || l.outT || l.tp.pruned) continue;
      var d = Math.hypot(x - l.sp.x, y - l.sp.y), rr = Math.max(slack, 0.62 * l.sw + 5);
      if (d <= rr && d - 0.25 * l.sw < bd) { bd = d - 0.25 * l.sw; best = l; }
    }
    return best;
  }

  function nearSeg(x, y, ax, ay, bx, by) {
    var dx = bx - ax, dy = by - ay, t = clamp(((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy || 1), 0, 1);
    return Math.hypot(x - ax - t * dx, y - ay - t * dy);
  }
  function lineHit(pts, from, x, y, best) {
    var pen = false, lx = 0, ly = 0;
    for (var k = from; k < pts.length; k++) {
      if (!proj(pts[k], q)) { pen = false; continue; }
      if (pen) { var d = nearSeg(x, y, lx, ly, q.x, q.y); if (d < best) best = d; }
      lx = q.x; ly = q.y; pen = true;
    }
    return best;
  }
  // The branch whose line of light is under the pointer.
  function branchAt(x, y) {
    var hit = null, bd = coarse ? 14 : 8;
    TC.basis(st, W, H, B);
    topics.forEach(function (tp) {
      if (tp.pruned || tp.vis < 0.5) return;
      var d;
      if (S.shape > 0.5) d = lineHit(tp.npts, 0, x, y, bd);
      else { if (tp.tb > S.grow) return; d = lineHit(tp.pts, tp.split, x, y, bd); tp.limbs.forEach(function (lb) { d = Math.min(d, lineHit(lb.pts, 0, x, y, bd)); }); }
      if (d < bd) { bd = d; hit = tp; }
    });
    return hit;
  }
  // With no fingers to say where: the best match in front of the trunk, near the middle of the screen.
  function midLeaf() {
    var best = null, bs = -1e9, R = 0.42 * Math.min(W, H);
    for (var i = 0; i < leaves.length; i++) {
      var l = leaves[i]; if (!l.on || l.outT || l.tp.pruned || (S.focus && l.tp !== S.focus)) continue;
      var d = Math.hypot(W / 2 - l.sp.x, 0.47 * H - l.sp.y); if (d > R || l.sp.z < 120) continue;
      var sc = l.f.rel + 0.6 * l.lit - 0.6 * d / R + (TC.lever(st, l.P).b > 100 ? 0.5 : 0);
      if (sc > bs) { bs = sc; best = l; }
    }
    return best;
  }
  function nearLeaf(x, y, rad) {
    var best = null, bd = rad;
    for (var i = 0; i < leaves.length; i++) {
      var l = leaves[i]; if (!l.on || l.outT || l.tp.pruned) continue;
      var d = Math.hypot(x - l.sp.x, y - l.sp.y); if (d < bd) { bd = d; best = l; }
    }
    return best;
  }
  // What a pinch holds on to: the leaf under the fingers (or the one nearest to them), else whatever you look at.
  // It is chosen once and kept until the fingers rest, so the tree cannot slip to another leaf half way.
  function anchor(x, y) {
    var t = performance.now();
    if (lock && t - lock.t < 260 && Math.hypot(x - lock.x, y - lock.y) < 60) { lock.t = t; lock.x = x; lock.y = y; return lock.P; }
    TC.basis(st, W, H, B);
    var l = leafAt(x, y) || nearLeaf(x, y, 90);
    lock = { P: TC.under(B, x, y, l && l.sp.z > 80 ? l.sp.z : st.D, [0, 0, 0]), x: x, y: y, t: t };
    return lock.P;
  }
  function flyBy(mx, my) { TC.fly(st, mx, my, lim); settleCam(); }
  function zoomBy2(f, x, y) { TC.zoomAt(st, f, x, y, W, H, lim, anchor(x, y), true); inView(st); }

  // ---- what the hands do -----------------------------------------------------------------------------------------
  // ---- tips: one at a time, as macOS shows tips. When one is done it says so, then the next one comes. ---------------
  var TIPS = coarse
    ? { turn: ['Turn the tree', 'Slide one finger sideways.'], climb: ['Move through time', 'Slide up or down. The trunk is time: today is at the top.'],
        zoom: ['Come closer', 'Pinch with two fingers. The file under your fingers comes to you.'], go: ['Go to a branch', 'Tap a branch name to bring its files to you.'] }
    : { turn: ['Turn the tree', 'Slide two fingers sideways on the trackpad.'], climb: ['Move through time', 'Slide two fingers up or down. The trunk is time: today is at the top.'],
        zoom: ['Come closer', 'Pinch on the trackpad. The file under your fingers comes to you.'], go: ['Go to a branch', 'Click a branch name to bring its files to you.'] };
  var TIP_ORDER = ['turn', 'climb', 'zoom', 'go'], tipsOff = false, tipShown = null, tipBusy = 0;
  function padIcon(inner) { return '<svg viewBox="0 0 36 36" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="7" width="30" height="22" rx="4.5" opacity="0.4"/>' + inner + '</svg>'; }
  var TIP_ICON = {
    turn: padIcon('<circle cx="15" cy="18" r="1.9" fill="currentColor" stroke="none"/><circle cx="21" cy="18" r="1.9" fill="currentColor" stroke="none"/><path d="M7 18h4M25 18h4M9 16l-2 2 2 2M27 16l2 2-2 2"/>'),
    climb: padIcon('<circle cx="15" cy="18" r="1.9" fill="currentColor" stroke="none"/><circle cx="21" cy="18" r="1.9" fill="currentColor" stroke="none"/><path d="M18 10v3.5M18 22.5V26M16 12l2-2 2 2M16 24l2 2 2-2"/>'),
    zoom: padIcon('<circle cx="15" cy="20" r="1.9" fill="currentColor" stroke="none"/><circle cx="21" cy="16" r="1.9" fill="currentColor" stroke="none"/><path d="M11.5 23.5 8.5 26.5M8.5 23.5v3h3M24.5 12.5l3-3M24.5 9.5h3v3"/>'),
    go: padIcon('<rect x="8" y="12" width="17" height="7" rx="3.5"/><path d="M19.5 16.5v9l2.3-2.1 1.5 3.2 1.5-.7-1.5-3.1 3.1-.2z" fill="currentColor" stroke="none"/>'),
    ok: '<svg viewBox="0 0 36 36" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="18" cy="18" r="13"/><path d="M12 18.5l4 4 8-9"/></svg>'
  };
  function nextTip() { for (var i = 0; i < TIP_ORDER.length; i++) if (!done[TIP_ORDER[i]]) return TIP_ORDER[i]; return null; }
  function renderTip(k) {
    tipShown = k; var el = $('hint'); el.classList.remove('done');
    $('tip-icon').innerHTML = TIP_ICON[k]; $('tip-title').textContent = TIPS[k][0]; $('tip-text').textContent = TIPS[k][1];
    var dots = $('tip-dots'); dots.textContent = '';
    TIP_ORDER.forEach(function (t) { dots.appendChild(mk('i', done[t] ? 'done' : (t === k ? 'now' : ''))); });
  }
  // a tip shows only in the tree, and steps aside while anything else is open; it comes back afterwards
  function refreshTip() {
    var el = $('hint'), k = tipsOff ? null : nextTip(), want = !!k && S.view === 'tree' && !morph && overlay == null && $('toast').hidden;
    if (tipBusy) want = !tipsOff && S.view === 'tree' && overlay == null && $('toast').hidden;
    if (want && !tipBusy && k !== tipShown) renderTip(k);
    if (el.hidden === !want) return;
    el.hidden = !want; hudDirty = true; invalidate();
  }
  function markDone(k) {
    if (done[k]) return;
    done[k] = true;
    var el = $('hint');
    if (tipShown === k && !el.hidden && !tipBusy) {
      el.classList.add('done'); $('tip-icon').innerHTML = TIP_ICON.ok;
      var dots = $('tip-dots').children; for (var i = 0; i < TIP_ORDER.length; i++) dots[i].className = done[TIP_ORDER[i]] ? 'done' : '';
      tipBusy = setTimeout(function () { tipBusy = 0; tipShown = null; refreshTip(); }, 1100);
    } else refreshTip();
  }
  $('tip-close').addEventListener('click', function () { tipsOff = true; clearTimeout(tipBusy); tipBusy = 0; refreshTip(); canvas.focus(); });

  // What the resting pointer is on. Asked again whenever the tree has moved under it, so that what a pinch or a click
  // would take is always the thing that is lit.
  function pointAt() {
    var x = ptr ? ptr[0] : -1, y = ptr ? ptr[1] : -1;
    var l = x < 0 ? null : leafAt(x, y), tg = x < 0 ? null : tagAt(x, y), id = l && !tg ? l.f.id : null;
    var br = x < 0 ? null : (tg ? (tg.type === 'topic' ? tg.tp : null) : (l ? null : branchAt(x, y)));
    canvas.classList.toggle('over', !!(l || tg || br));
    if (id !== S.hover || br !== S.over) { S.hover = id; S.over = br; invalidate(); }
  }
  var tally = { zoom: 0, twist: 0 };
  var hands = SG.attach(canvas, {
    move: function (mx, my, x, y, kind) {
      if (kind !== 'glide') stopCam();
      if (kind === 'wheel' && !reduced && Math.abs(mx) + Math.abs(my) > 40) { glide.x += mx; glide.y += my; }
      else flyBy(mx, my);
      moved.x += Math.abs(mx); moved.y += Math.abs(my);
      if (moved.x > 60) markDone('turn');
      if (moved.y > 60) markDone('climb');
      touchFlow(); invalidate();
    },
    zoom: function (f, x, y) {
      tally.zoom++;
      stopCam();
      if (!reduced && Math.abs(Math.log(f)) > 0.12) { glide.z += Math.log(f); glide.zx = x; glide.zy = y; }
      else zoomBy2(f, x, y);
      markDone('zoom'); touchFlow(); invalidate();
    },
    twist: function (deg) { tally.twist++; stopCam(); st.az += deg * Math.PI / 180; settleCam(); markDone('turn'); touchFlow(); invalidate(); },
    idle: function () { lock = null; },
    grab: function (g) { canvas.classList.toggle('grabbing', g); },
    hover: function (x, y) { ptr = x < 0 ? null : [x, y]; pointAt(); },
    click: function (x, y) {
      canvas.focus();
      var tg = tagAt(x, y);
      if (tg && tg.type === 'topic') { focusTopic(S.focus === tg.tp ? null : tg.tp, true); markDone('go'); return; }
      if (tg && tg.type === 'place') { S.lens = S.lens === tg.j ? -1 : tg.j; invalidate(); return; }
      if (tg && tg.type === 'bundle') { unfoldMore(tg.tp); return; }
      var l = leafAt(x, y);
      if (l) { if (Object.keys(S.multi).length && !S.multi[l.f.id]) S.multi = {}; hold(l.f.id); return; }
      if (Object.keys(S.multi).length) { S.multi = {}; invalidate(); }
      var br = branchAt(x, y);
      if (br) { if (S.focus !== br) { focusTopic(br, true); markDone('go'); } return; }
      if (S.held != null) hold(null); else if (S.focus) focusTopic(null, false);
    },
    dbl: function (x, y) {
      var l = leafAt(x, y);
      if (l) { hold(l.f.id); openNote(l.f); return; }
      var tg = tagAt(x, y);
      if (tg && tg.type === 'topic') { focusTopic(tg.tp, true); return; }
      if (depth() > 0.12) { whole(); return; }
      stopCam(); lock = null;
      var s2 = copyState(st, {}), P = anchor(x, y).slice();
      TC.zoomAt(s2, 2.4, x, y, W, H, lim, P, true); inView(s2); animTo(s2, 420);
    },
    smart: function (x, y) { this.dbl(x, y); },
    quick: function (x, y) { var l = leafAt(x, y); if (l) hold(l.f.id); },
    // a swipe turns to the other face, Tree or Net (only from the macOS shell: a page never sees a swipe)
    swipe: function () { if (S.view === 'folders' || S.related) return; setView(S.face === 'net' ? 'tree' : 'net'); haptic('level'); },
    context: function (x, y) { var l = leafAt(x, y); if (!l) return; hold(l.f.id); var r = canvas.getBoundingClientRect(); if (window.StromClassic) StromClassic.leafMenu(l.f.id, r.left + x, r.top + y); },
    claim: function (x, y, type) {
      var tg = tagAt(x, y);
      if (!tg && type !== 'touch' && !(LIVE && !LIVE.fileOnto)) {
        var lf = leafAt(x, y);
        // drag a file to a branch to file it there: a file shown by name, or one you have selected (a far dot is not
        // taken, so that a drag still moves the tree)
        if (lf && !S.related && (lf.rr || S.held === lf.f.id || S.multi[lf.f.id])) return carryClaim(lf);
        if (!lf && shiftDown) return lassoClaim(x, y);    // ⇧-drag on empty space: select what is inside
      }
      if (!tg || tg.type !== 'topic') return null;
      var tp = tg.tp, x0 = x, y0 = y;
      return {
        holdMs: type === 'touch' ? 350 : 0,
        move: function (px, py) { S.carry = { tp: tp, x: px, y: py }; canvas.classList.add('grabbing'); invalidate(); },
        up: function (px, py, vx, vy) {
          var far = Math.hypot(px - x0, py - y0) > 140, fast = Math.hypot(vx, vy) > 600;
          S.carry = null; canvas.classList.remove('grabbing');
          if (far || fast) prune(tp); else invalidate();
        },
        cancel: function () { S.carry = null; canvas.classList.remove('grabbing'); invalidate(); }
      };
    }
  }, {
    // pinches and swipes over the panels and the bar steer the tree too; the lists keep scrolling; the browser never zooms the page
    route: { from: document, scrollable: '.scrolls', active: function () { return S.view === 'tree'; } }
  });
  // E9: what the macOS shell forwards (smart zoom, force click, swipe; pinch and twist where there are no gesture
  // events) comes through the window's StromSpaceCam (spacecam.js); x, y are px of this frame
  window.StromSpaceCam = {
    gesture: function (kind, x, y, value, phase) {
      if (S.view === 'folders') return false;
      hands.gesture(kind, x, y, value, phase);
      return true;
    }
  };

  // ---- version 2: act where you are -----------------------------------------------------------------------------------
  var shiftDown = false;
  window.addEventListener('keydown', function (e) { if (e.key === 'Shift') shiftDown = true; }, true);
  window.addEventListener('keyup', function (e) { if (e.key === 'Shift') shiftDown = false; }, true);
  window.addEventListener('blur', function () { shiftDown = false; });
  function selectedIds() { var m = Object.keys(S.multi).map(Number).filter(function (id) { return byId[id]; }); return m.length ? m : (S.held != null ? [S.held] : []); }
  function lassoClaim(x0, y0) {
    return {
      move: function (px, py) { S.lasso = { x0: x0, y0: y0, x1: px, y1: py }; invalidate(); },
      up: function (px, py) {
        var ax = Math.min(x0, px), bx = Math.max(x0, px), ay = Math.min(y0, py), by = Math.max(y0, py);
        var ids = leaves.filter(function (l) { return l.on && !l.outT && !l.tp.pruned && l.sp.x >= ax && l.sp.x <= bx && l.sp.y >= ay && l.sp.y <= by; }).map(function (l) { return l.f.id; });
        S.lasso = null; selectMany(ids);
      },
      cancel: function () { S.lasso = null; invalidate(); }
    };
  }
  function selectMany(ids) {
    S.multi = {};
    if (ids.length === 1) { hold(ids[0]); return; }
    ids.forEach(function (id) { S.multi[id] = 1; });
    if (ids.length) { toast(ids.length + ' files selected. Drag one onto a branch to file them all there; right-click for more.'); say(ids.length + ' files selected.'); }
    invalidate();
  }
  function carryClaim(lf) {
    var ids = S.multi[lf.f.id] ? selectedIds() : [lf.f.id], label = ids.length > 1 ? ids.length + ' files' : SD.fullName(lf.f);
    return {
      move: function (px, py) { S.carryLeaf = { x: px, y: py, label: label }; var tg = tagAt(px, py); S.over = tg && tg.type === 'topic' ? tg.tp : branchAt(px, py); canvas.classList.add('grabbing'); invalidate(); },
      up: function (px, py) {
        var tg = tagAt(px, py), tp = tg && tg.type === 'topic' ? tg.tp : branchAt(px, py);
        S.carryLeaf = null; S.over = null; canvas.classList.remove('grabbing');
        if (tp) fileOnto(ids, tp); else invalidate();
      },
      cancel: function () { S.carryLeaf = null; canvas.classList.remove('grabbing'); invalidate(); }
    };
  }
  // Dropping files on a branch files them there: on a tag branch they get the tag, on a topic branch they move to the
  // topic (a correction the tree keeps). Both can be undone with ⌘Z.
  function fileOnto(ids, tp) {
    var C = window.StromClassic, fs = ids.map(function (id) { return byId[id] && byId[id].f; }).filter(Boolean), nm = tp.name, n = fs.length, what = n === 1 ? SD.fullName(fs[0]) : n + ' files';
    if (!fs.length) return;
    if (S.by === 'label') {
      if (nm === 'No tag') { toast('Drop on a tag’s branch to add that tag.'); return; }
      fs = fs.filter(function (f) { return f.labels.indexOf(nm) < 0; });
      if (!fs.length) { toast('Already tagged ' + nm + '.'); return; }
      if (C && C.tagFiles) C.tagFiles(fs.map(function (f) { return f.id; }), nm); else { fs.forEach(function (f) { f.labels.unshift(nm); f._hay = null; }); rebuild(); }
      toast('Tagged ' + what + ' ' + nm + '. ⌘Z undoes it.');
    } else if (S.by === 'topic') {
      var ti = -1; data.topics.forEach(function (t, i) { if (t.name === nm) ti = i; });
      fs = fs.filter(function (f) { return f.topic !== ti; });
      if (ti < 0 || !fs.length) { invalidate(); return; }
      var before = fs.map(function (f) { return f.topic; });
      var doIt = function () { fs.forEach(function (f) { f.topic = ti; f._hay = null; learned.topic[f.id] = ti; }); save(); };
      var undoIt = function () { fs.forEach(function (f, i) { f.topic = before[i]; f._hay = null; delete learned.topic[f.id]; }); save(); };
      if (C && C.act) C.act('Move to ' + nm, doIt, undoIt); else { doIt(); rebuild(); }
      toast('Moved ' + what + ' to ' + nm + '. ⌘Z undoes it.');
    } else if (S.by === 'folder') {      // a folder branch: the files move into that folder, as a drop in the Finder would
      var res = C && C.moveToTop ? C.moveToTop(fs.map(function (f) { return f.id; }), nm) : null;
      if (!res || !res.moved) { toast(res && res.why ? res.why : 'Already in ' + nm + '.'); invalidate(); return; }
      toast('Moved ' + (res.moved === 1 ? SD.fullName(fs[0]) : res.moved + ' files') + ' to ' + nm + '.' + (res.skipped ? ' ' + res.skipped + ' stayed: a file of that name is already there.' : '') + ' ⌘Z undoes it.');
    } else { toast('Files can be dropped on a folder or a tag. Choose Folders or Tags on the left.'); invalidate(); return; }
    S.multi = {}; if (byId[ids[0]]) pulse(byId[ids[0]], 0);
  }
  function unfoldMore(tp) {
    var key = S.by + '|' + tp.name, step = 200, take = Math.min(step, tp.more);
    unfold[key] = (unfold[key] || 0) + step;
    rebuild(); var t2 = topics.filter(function (t) { return t.name === tp.name; })[0];
    toast(take.toLocaleString('en-US') + ' earlier files of ' + tp.name + ' unfolded.' + (t2 && t2.more > 0 ? ' ' + t2.more.toLocaleString('en-US') + ' more are folded.' : ''));
    if (t2) focusTopic(t2, true);
  }
  // Light a set of files: they are selected, framed, and a pulse runs along each of their ways (a session, an answer).
  function lightFiles(ids, label) {
    ids = ids.filter(function (id) { return byId[id]; });
    if (!ids.length) { toast('Those files are folded into “earlier” bundles. Open them in Folders.'); return; }
    if (S.related) leaveRelated(true);
    if (S.view === 'folders') setView(S.face || 'tree');
    S.multi = {}; if (ids.length > 1) ids.forEach(function (id) { S.multi[id] = 1; });
    hold(ids[0]);
    frameLeaves(ids.map(function (id) { return byId[id]; }), 500);
    ids.forEach(function (id, i) { pulse(byId[id], 120 * i); });
    if (label) toast(label);
    invalidate();
  }
  // ---- version 2: related -----------------------------------------------------------------------------------------------
  function related(id, wide) {
    if (window.StromClassic && StromClassic.sync) StromClassic.sync();
    if (stale) rebuild();
    if (!byId[id]) { toast('That file is folded into an “earlier” bundle. Unfold its branch first.'); return; }
    var set = relatedSet(id, wide);
    if (Object.keys(set).length < 2) { toast('Nothing was opened together with ' + SD.fullName(byId[id].f) + ' yet.'); return; }
    S.related = { id: id, wide: !!wide, set: set }; S.focus = null; S.multi = {};
    if (S.view === 'folders' || S.face !== 'net') setView('net');
    applyQuery(); layoutNet(false); leaves.forEach(function (l) { l.path = null; }); contentList = null;
    rank(); hold(id); showRelatedBar(); frameRelated(reduced ? 0 : 500);
    var n1 = Object.keys(set).filter(function (k) { return set[k] === 1; }).length;
    say('Related to ' + SD.fullName(byId[id].f) + ': ' + n1 + ' files opened together with it.');
  }
  function frameRelated(ms) {
    if (hudDirty) measureHud();
    var w = S.related.wide ? 1960 + 380 : 860 + 520, hh = Math.max(500, (S.related.rows || 0) * 72) + 220;
    var fw = freeR[2] - freeR[0], off = (freeR[0] + freeR[2]) / 2 - W / 2;
    var Dn = clamp(TC.F * Math.max(w / (0.92 * fw), hh / (0.62 * H)), 520, lim.dMax);
    animTo({ az: 0, px: C0[0] - off * Dn / TC.F, yc: C0[1], d: Math.max(0, C0[2]), D: Dn }, ms);
  }
  function leaveRelated(quiet) {
    if (!S.related) return;
    S.related = null; applyQuery(); layoutNet(false); leaves.forEach(function (l) { l.path = null; }); contentList = null;
    showRelatedBar(); rank(); if (!quiet) whole(); invalidate();
  }
  function showRelatedBar() {
    var bar = $('related'); if (!bar) return;
    bar.hidden = !S.related; hudDirty = true;
    if (!S.related) return;
    var n1 = 0, n2 = 0; Object.keys(S.related.set).forEach(function (k) { if (S.related.set[k] === 1) n1++; else if (S.related.set[k] === 2) n2++; });
    $('related-label').textContent = 'Related to ' + SD.fullName(byId[S.related.id].f) + ' · ' + n1 + (n1 === 1 ? ' file' : ' files') + ' opened together with it' + (n2 ? ', ' + n2 + ' more one step further' : '');
    $('related-wide').textContent = S.related.wide ? 'Nearest only' : 'One step further';
  }
  // ---- version 2: sessions ----------------------------------------------------------------------------------------------
  // A session: the files you had open in one sitting (no gap over 30 minutes). The last five are listed on the right.
  var sessList = [];
  function sessions() {
    var ev = [], out = [];
    leaves.forEach(function (l) { if (l.outT || l.tp.pruned) return; l.f.uses.forEach(function (t) { ev.push([t, l.f.id]); }); });
    ev.sort(function (a, b) { return a[0] - b[0]; });
    for (var i = 0; i < ev.length;) {
      var j = i + 1, ids = [ev[i][1]];
      while (j < ev.length && ev[j][0] - ev[j - 1][0] <= 30 * 60000) { if (ids.indexOf(ev[j][1]) < 0) ids.push(ev[j][1]); j++; }
      if (ids.length > 1) out.push({ t0: ev[i][0], t1: ev[j - 1][0], ids: ids });
      i = j;
    }
    return out.reverse().slice(0, 5);
  }
  var sessDay = null, sessTime = null;
  function sessWhen(s) {
    if (!sessDay) { var lg = window.StromI18n && StromI18n.lang() !== 'en' ? StromI18n.lang() : 'en-GB'; sessDay = new Intl.DateTimeFormat(lg, { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' }); sessTime = new Intl.DateTimeFormat(lg, { hour: '2-digit', minute: '2-digit', timeZone: 'UTC' }); }
    return sessDay.format(new Date(s.t0)) + ', ' + sessTime.format(new Date(s.t0)) + (s.t1 - s.t0 > 60000 ? '–' + sessTime.format(new Date(s.t1)) : '');
  }
  function renderSessions() {
    var box = $('sessions'); if (!box) return;
    sessList = sessions(); box.textContent = '';
    sessList.forEach(function (s, i) {
      var b = mk('button', 'sess'); b.type = 'button'; b.dataset.k = i; b.title = 'Click: light these files in the tree. Double-click: open them all.';
      b.appendChild(mk('span', 'pick-n jn-mono', '' + s.ids.length));
      b.appendChild(mk('span', 'pick-name', sessWhen(s)));
      b.appendChild(mk('span', 'pick-sub', s.ids.slice(0, 3).map(function (id) { return byId[id].f.name; }).join(', ') + (s.ids.length > 3 ? '…' : '')));
      box.appendChild(b);
    });
    if (!sessList.length) box.appendChild(mk('p', '', 'No sessions yet. Open two files within half an hour.'));
  }
  // ---- version 2: explain and correct -------------------------------------------------------------------------------------
  var backup = { uses: {}, topic: {} };
  function whyOf(f) {
    var l = byId[f.id], n = SD.usesIn(f, S.range, now), words = RANGE_WORDS[S.range], out = [];
    if (l.rank >= 0) out.push('Bright path: opened ' + n + (n === 1 ? ' time ' : ' times ') + words + ', number ' + (l.rank + 1) + ' of your most used.');
    else if (f.fav) out.push(l.amber === false ? 'A favorite. With more than 80 favorites, the least used show their amber path only when you point at them.' : 'Amber path: a favorite. Its path stays even when you do not open it.');
    else out.push('Quiet path: opened ' + n + (n === 1 ? ' time ' : ' times ') + words + '. The six most used files get a bright path.');
    out.push('Where it sits: its height is the day it was modified (' + shortDay(f.changed) + '), its branch is ' + l.tp.name + ', its limb is ' + SD.PLACES[f.place].name + '. It stays there.');
    return out;
  }
  function fillWhy(f) {
    var box = $('pane-why'); if (!box) return; box.textContent = '';
    box.appendChild(mk('h4', '', 'Why it looks like this'));
    whyOf(f).forEach(function (t) { box.appendChild(mk('p', '', t)); });
    if (f.uses.length) { var b = mk('button', 'linkish', 'Forget this file’s history'); b.type = 'button'; b.dataset.act = 'wipe'; box.appendChild(b); }
  }
  function wipe(f) {
    backup.uses[f.id] = f.uses.slice(); f.uses.length = 0; delete learned.uses[f.id]; delete learned.times[f.id]; learned.wiped[f.id] = true;
    Object.keys(learned.links).forEach(function (k) { var ab = k.split('-'); if (+ab[0] === f.id || +ab[1] === f.id) delete learned.links[k]; });
    save(); rank(); fillCard(f); setKin(f.id); toast('Forgotten: ' + SD.fullName(f) + ' has no history now.');
  }
  function unlink(a, b) {
    var key = Math.min(a, b) + '-' + Math.max(a, b); learned.unlink[key] = true; save(); rank(); setKin(S.held);
    if (S.related) { S.related.set = relatedSet(S.related.id, S.related.wide); if (Object.keys(S.related.set).length < 2) leaveRelated(); else { applyQuery(); layoutNet(false); showRelatedBar(); } }
    toast('Marked as not related. The link is gone and stays gone.'); invalidate();
  }
  function front(ms) { animTo({ az: 0, yc: lim.ycFit, D: lim.dMax, px: 0, d: 0 }, ms == null ? 420 : ms); }

  // what VoiceOver says while the arrows walk the tree: the branch, then the file
  function say(text) { var l = $('tree-live'); if (!l || S.view === 'folders') return; l.textContent = ''; setTimeout(function () { l.textContent = text; }, 30); }
  function focusTopic(tp, go) {
    if (tp && tp !== S.focus) { haptic('tick'); var nl = tp.leaves ? tp.leaves.filter(function (l) { return l.outT === 0; }).length : tp.files.length; say('Branch ' + tp.name + ', ' + nl + (nl === 1 ? ' file' : ' files') + '. Down arrow walks its files.'); }
    S.focus = tp;
    if (S.held != null && tp && byId[S.held].tp !== tp) hold(null);
    if (tp && go) frameTopic(tp);
    markValues(); invalidate();
  }
  function prune(tp) {
    tp.pruned = true;
    if (S.focus === tp) S.focus = null;
    if (S.held != null && byId[S.held].tp === tp) hold(null);
    haptic('thud'); updateTray(); rank(); renderValues(); findContent(); invalidate();
  }
  // the storage marks of Folders, drawn small: cloud outline (synced), cloud with an arrow (online only), network drive
  function storageMark(kind, x, y, r, col) {
    ctx.save(); ctx.strokeStyle = col; ctx.lineWidth = Math.max(1, r * 0.22); ctx.lineCap = 'round'; ctx.lineJoin = 'round'; ctx.beginPath();
    if (kind === 'network') {
      ctx.rect(x - r, y - r, 2 * r, r * 1.1); ctx.moveTo(x, y + r * 0.1); ctx.lineTo(x, y + r * 0.7); ctx.moveTo(x - r, y + r * 0.9); ctx.lineTo(x + r, y + r * 0.9);
    } else {
      ctx.arc(x - r * 0.45, y + r * 0.1, r * 0.5, Math.PI * 0.5, Math.PI * 1.5); ctx.arc(x + r * 0.05, y - r * 0.25, r * 0.6, Math.PI, Math.PI * 1.9);
      ctx.arc(x + r * 0.55, y + r * 0.15, r * 0.45, Math.PI * 1.5, Math.PI * 0.5); ctx.closePath();
      if (kind === 'online') { ctx.moveTo(x, y - r * 0.1); ctx.lineTo(x, y + r * 1.1); ctx.moveTo(x - r * 0.35, y + r * 0.75); ctx.lineTo(x, y + r * 1.1); ctx.lineTo(x + r * 0.35, y + r * 0.75); }
    }
    ctx.stroke(); ctx.restore();
  }
  function restore(tp) { tp.pruned = false; contentList = null; updateTray(); rank(); renderValues(); invalidate(); }
  function ago(ms) {
    var d = Math.floor((now - (now % SD.DAY) - (ms - (ms % SD.DAY))) / SD.DAY);
    return d <= 0 ? 'today' : (d === 1 ? 'yesterday' : (d < 14 ? d + ' days ago' : (d < 70 ? Math.round(d / 7) + ' weeks ago' : Math.round(d / 30.4) + ' months ago')));
  }
  // where the file's data lives (DESIGN §15.7; the engine's treeFile.storage)
  var STORED = { synced: 'On this Mac and online (synced)', online: 'Online only, not downloaded — Strom Mind skips it', network: 'On a network share — not on this Mac', external: 'On another disk connected to this Mac' };
  function fillCard(f) {
    $('pane-name').textContent = SD.fullName(f);
    var kv = $('pane-kv'), n = f.uses.length; kv.textContent = '';
    [['Opened', n ? n + (n === 1 ? ' time, ' : ' times, last ') + ago(f.uses[0]) : 'never'], ['Modified', fmtWhen(f.changed)], 
      ['Labels', f.labels.length ? f.labels.join(', ') : 'none'], ['From', f.people.join(', ')], ['Kind', typeOf(f)], ['Size', SD.fmtSize(f.size)], ['Stored', STORED[f.storage] || 'On this Mac'], ['Where', SD.EXPERIMENTAL ? SD.PLACES[f.place].name + ' › ' + data.topics[f.topic].name : (f.path || SD.PLACES[f.place].name).split('/').filter(function (s) { return s && s !== '~'; }).join(' › ')]]
      .filter(function (r) { return SD.EXPERIMENTAL || r[0] !== 'From'; })
      .forEach(function (r) { kv.appendChild(mk('dt', '', r[0])); kv.appendChild(mk('dd', '', r[1])); });
    $('pane-icon').innerHTML = bigIcon(f);
    fillWhy(f);
    var fb = $('pane-fav'); fb.setAttribute('aria-pressed', f.fav ? 'true' : 'false'); fb.textContent = f.fav ? 'Favorite' : 'Add to favorites';
  }
  function hold(id) {
    if (id != null && !byId[id]) id = null;      // a file the tree does not have (in the Trash, say)
    S.held = id;
    var f = id == null ? null : byId[id].f, pane = $('pane');
    $('side').classList.toggle('holding', !!f); hudDirty = true; markPicks(); setKin(id);
    if (!f) { pane.hidden = true; if (overlay === 'inspector') setOverlay(null); if (window.StromClassic) StromClassic.held(null); invalidate(); return; }
    pane.hidden = false;
    fillCard(f);
    var fi = S.focus ? S.focus.leaves.filter(function (l) { return l.outT === 0; }) : [], at = fi.indexOf(byId[id]);
    say(SD.fullName(f) + ', ' + typeOf(f) + ', modified ' + fmtWhen(f.changed) + (f.fav ? ', favorite' : '') + (at >= 0 ? ', ' + (at + 1) + ' of ' + fi.length : '') + '. Return opens it, Space shows Quick Look.');
    if (narrowInsp()) { if (overlay !== 'inspector') setOverlay('inspector'); }
    else if (document.body.classList.contains('no-inspector')) { document.body.classList.remove('no-inspector'); syncToggles(); }
    reveal(byId[id]);
    if (window.StromClassic) StromClassic.held(id);
    invalidate();
  }
  // The files wired to the one you hold: lit on the tree, listed on its card.
  function kinOf(id) { return wires.filter(function (w) { return w.a === id || w.b === id; }).map(function (w) { return { id: w.a === id ? w.b : w.a, n: w.n, w: w.w }; }); }
  function setKin(id) {
    S.kin = {};
    var box = $('pane-kin'); box.textContent = '';
    if (id == null) return;
    var ks = kinOf(id).filter(function (k) { return byId[k.id] && !byId[k.id].outT; }).slice(0, 4);
    ks.forEach(function (k) { S.kin[k.id] = 1; });
    if (!ks.length) return;
    box.appendChild(mk('h4', '', 'Opened together with'));
    ks.forEach(function (k) { var f = byId[k.id].f, b = mk('button', 'pick'); b.type = 'button'; b.dataset.id = f.id; b.appendChild(mk('span', 'pick-n jn-mono', '' + k.n)); var nm = mk('span', 'pick-name', f.name); nm.appendChild(mk('span', 'jn-ext', '.' + f.ext)); b.appendChild(nm);
      b.title = 'Opened in the same sitting ' + k.n + ' times';
      var row = mk('div', 'kinrow'), x = mk('button', 'kin-x', '×'); x.type = 'button'; x.dataset.unlink = f.id; x.title = 'Not related: remove this link for good'; x.setAttribute('aria-label', 'Not related to ' + SD.fullName(f));
      row.appendChild(b); row.appendChild(x); box.appendChild(row); });
  }
  var toastTimer = 0;
  function toast(msg) { var t = $('toast'); t.textContent = msg; t.hidden = false; refreshTip(); clearTimeout(toastTimer); toastTimer = setTimeout(function () { t.hidden = true; refreshTip(); }, 2600); }
  // In the app (window.StromLive, see web/static/tree/live.js) the file really opens and what the tree learned is kept by the engine.
  var LIVE = window.StromLive || null;
  function openNote(f) { use(f); if (LIVE) LIVE.open(f); else toast('Strom opens ' + SD.fullName(f) + ' in its app.'); }

  // ---- the tree learns ---------------------------------------------------------------------------------------------
  // What you did in this prototype is kept in the browser, so the highways are still there when you come back.
  var learned = { uses: {}, fav: {}, links: {} }, wires = [], lastOpen = null;
  try { var raw = JSON.parse((LIVE ? LIVE.load() : localStorage.getItem('strom-tree-learned-1')) || 'null'); if (raw && raw.uses && raw.fav) { learned = raw; learned.links = learned.links || {}; } } catch (err) { learned = { uses: {}, fav: {}, links: {} }; }
  ['links', 'unlink', 'wiped', 'topic', 'times'].forEach(function (k) { if (!learned[k] || typeof learned[k] !== 'object') learned[k] = {}; });
  function fileById(id) { id = +id; for (var i = 0; i < files.length; i++) if (files[i].id === id) return files[i]; return null; }      // by id, never by position: files come and go
  Object.keys(learned.wiped).forEach(function (id) { var f = fileById(id); if (f) { backup.uses[id] = f.uses.slice(); f.uses.length = 0; } });
  Object.keys(learned.topic).forEach(function (id) { var f = fileById(id); if (f && data.topics[learned.topic[id]]) { backup.topic[id] = f.topic; f.topic = learned.topic[id]; } });
  Object.keys(learned.uses).forEach(function (id) {
    var f = fileById(id); if (!f) return;
    var ts = (learned.times[id] || []).filter(function (t) { return t > 0 && t <= now + SD.DAY; });
    if (ts.length) { f.uses = ts.concat(f.uses.filter(function (t) { return ts.indexOf(t) < 0; })).sort(function (a, b) { return b - a; }); }      // the real times of the opens
    else for (var k = 0; k < learned.uses[id]; k++) f.uses.unshift(now);                                                                     // learned before times were kept
  });
  Object.keys(learned.fav).forEach(function (id) { var f = fileById(id); if (f) f.fav = !!learned.fav[id]; });
  function save() {
    try { if (LIVE) LIVE.save(learned); else localStorage.setItem('strom-tree-learned-1', JSON.stringify(learned)); } catch (err) { /* the tree simply forgets when the page closes */ }
    $('forget').hidden = !['uses', 'fav', 'links', 'unlink', 'wiped', 'topic', 'times'].some(function (k) { return Object.keys(learned[k] || {}).length; });
  }
  // Opening a file is using it: its way grows a little wider, at once.
  function use(f) {
    var tNow = LIVE ? Date.now() : now;
    f.uses.unshift(tNow); learned.uses[f.id] = (learned.uses[f.id] || 0) + 1;
    if (LIVE) { var tl = learned.times[f.id] || (learned.times[f.id] = []); tl.unshift(tNow); if (tl.length > 30) tl.length = 30; }
    // opened right after another file: the two are wired a little more
    if (lastOpen && lastOpen.id !== f.id && Date.now() - lastOpen.t < 30 * 60000) { var key = Math.min(lastOpen.id, f.id) + '-' + Math.max(lastOpen.id, f.id); learned.links[key] = (learned.links[key] || 0) + 1; }
    lastOpen = { id: f.id, t: Date.now() };
    save();
    rank(); pulse(byId[f.id], 0);
    if (S.held === f.id) { fillCard(f); setKin(f.id); }
    kinOf(f.id).forEach(function (k, i) { if (byId[k.id]) pulse(byId[k.id], 150 + i * 80); });      // opening one lights the others
  }
  function setFav(f, on) {
    f.fav = on;
    if (f.id in learned.fav) delete learned.fav[f.id]; else learned.fav[f.id] = on;
    save(); rank(); if (on) pulse(byId[f.id], 0);
    if (S.held === f.id) fillCard(f);
    invalidate();
  }
  function forget() {
    Object.keys(learned.uses).forEach(function (id) { var f = fileById(id); if (f) f.uses.splice(0, learned.uses[id]); });
    Object.keys(learned.fav).forEach(function (id) { var f = fileById(id); if (f) f.fav = !learned.fav[id]; });
    Object.keys(backup.uses).forEach(function (id) { var f = fileById(id); if (f) f.uses = backup.uses[id].concat(); });
    var moved2 = Object.keys(learned.topic).length > 0;
    Object.keys(backup.topic).forEach(function (id) { var f = fileById(id); if (f) { f.topic = backup.topic[id]; f._hay = null; } });
    backup = { uses: {}, topic: {} };
    learned = { uses: {}, fav: {}, links: {}, unlink: {}, wiped: {}, topic: {}, times: {} }; lastOpen = null; save(); if (moved2) rebuild(); rank(); setKin(S.held);
    if (S.held != null) fillCard(byId[S.held].f);
    toast('Forgotten. The tree is as it was.'); invalidate();
  }
  // Which ways are highways now: the most used files and the favorites of the chosen time, among what is on the tree.
  function rank() {
    var onTree = leaves.map(function (l) { return l.f; }), pool = onTree.filter(function (f) { var l = byId[f.id]; return l && !l.outT && !l.tp.pruned; }), mx = 1e-9, wm = {};
    R.most = SD.mostUsed(pool, S.range, now, 6); R.favs = SD.favorites(pool, S.range, now);
    // a way is as wide as the file is alive: a use counts half after four weeks (a favorite's way does not fade)
    R.most.concat(R.favs).forEach(function (e) { e.s = SD.strength(e.f, S.range, now); if (e.s > mx) mx = e.s; });
    R.mx = mx;
    wires = SD.links(onTree, now);
    wires.forEach(function (w) { wm[w.a + '-' + w.b] = w; });
    Object.keys(learned.links).forEach(function (k) { var w = wm[k], ab = k.split('-'); if (!w) { w = { a: +ab[0], b: +ab[1], n: 0, w: 0, last: now }; wires.push(w); } w.n += learned.links[k]; w.w += learned.links[k]; });
    wires = wires.filter(function (w) { return w.n >= 2 && !learned.unlink[w.a + '-' + w.b]; }).sort(function (p, q) { return q.w - p.w; });
    leaves.forEach(function (l) { l.lit = 0; l.rank = -1; });
    R.favs.forEach(function (e) { byId[e.f.id].lit = 0.3; });
    R.most.forEach(function (e, i) { var l = byId[e.f.id]; l.lit = 0.25 + 0.75 * Math.sqrt(e.s / mx); l.rank = i; });
    layoutNet(false);
    // the three files that matter most on each branch (most used, then newest): named when you are halfway in
    topics.forEach(function (tp) {
      var best = [];
      tp.leaves.forEach(function (l) { l.top = false; if (l.outT) return; best.push(l); });
      best.sort(function (a, b) { return b.use - a.use || b.f.changed - a.f.changed; }).slice(0, 3).forEach(function (l) { l.top = true; });
    });
    var favL = leaves.filter(function (l) { l.amber = true; return l.f.fav && !l.outT; });
    if (favL.length > 80) favL.sort(function (a, b) { return b.use - a.use || a.f.id - b.f.id; }).forEach(function (l, i) { l.amber = i < 80; });
    renderPicks(); renderSessions(); invalidate();
  }
  function fire(step) {
    R.most.forEach(function (e, i) { pulse(byId[e.f.id], i * step); });
    R.favs.filter(function (e) { return byId[e.f.id].rank < 0; }).slice(0, 6).forEach(function (e, i) { pulse(byId[e.f.id], (R.most.length + i) * step); });      // a handful, however many favorites there are
  }

  // ---- typing --------------------------------------------------------------------------------------------------------
  // The tree shrinks to what contains the typed parts: leaves that do not match fall, and a branch or a limb with no
  // leaf left draws back.
  function applyQuery() {
    var ws = SD.words(S.query);
    leaves.forEach(function (l) { l.outT = SD.matches(l.f, ws, data) && (!S.related || S.related.set[l.f.id] != null) ? 0 : 1; });
    topics.forEach(function (tp) {
      tp.gone = !tp.leaves.some(function (l) { return l.outT === 0; });
      tp.limbs.forEach(function (lb) { lb.gone = !tp.leaves.some(function (l) { return l.lb === lb && l.outT === 0; }); });
    });
    contentList = null;
  }
  function narrow(text) {
    S.query = text;
    applyQuery();
    if (S.focus && S.focus.gone) S.focus = null;
    if (S.held != null && byId[S.held].outT) hold(null);
    if (window.StromClassic) StromClassic.queryChanged();
    rank(); renderValues();
    clearTimeout(fitTimer);
    if (reduced) fit(); else fitTimer = setTimeout(function () { fitTimer = 0; fit(); }, 240);
    invalidate();
  }
  // What a branch stands for is chosen on the left. The tree grows again from the same files.
  function branchBy(cat) {
    if (cat === S.by || catIds.indexOf(cat) < 0) return;
    S.by = cat; S.focus = null; S.over = null; S.hover = null; pulses.length = 0; camAnim = null; lock = null;
    grow(cat); applyQuery();
    lim = TC.limits(Math.max(360, freeR[2] - freeR[0]), H, dims);
    copyState({ az: st.az, yc: lim.ycFit, px: 0, d: 0, D: lim.dMax }, st);
    rank(); renderCats(); updateTray();
    if (reduced) { S.grow = 1; if (S.query) fit(); }
    else { growAnim = { t0: performance.now(), ms: 1500 }; S.grow = 0; setTimeout(function () { if (S.query) fit(); else fire(60); }, 1500); }
    if (window.StromClassic) StromClassic.queryChanged();
    invalidate();
  }
  function playGrowth() {
    if (reduced) { S.grow = 1; invalidate(); return; }
    whole(300); hold(null);
    growAnim = { t0: performance.now() + 300, ms: 4200 }; S.grow = 0; invalidate();
  }

  // ---- around the tree -------------------------------------------------------------------------------------------
  var whenKey = '';
  function updateReadout() {
    var e = depth(), shown = leaves.filter(function (l) { return l.outT === 0 && !l.tp.pruned; }).length, label, subt;
    if (S.grow < 1) { label = monthYear(t0 + S.grow * (now - t0)); subt = 'The tree grows as the files arrive'; }
    else if (S.shape > 0.5) {
      var nb2 = topics.filter(function (t) { return !t.pruned && !t.gone; }).length, cat2 = SD.CATS[catIds.indexOf(S.by)];
      label = { today: 'Today', week: 'This week', all: 'All time' }[S.range];
      subt = S.focus ? S.focus.name + ', ' + S.focus.leaves.filter(function (l) { return l.outT === 0; }).length + ' files' : nb2 + ' ' + (nb2 === 1 ? cat2.one : cat2.many) + ', ' + shown + ' files. The nearer the middle, the more used';
    }
    else if (e <= 0.06) {
      var nb = topics.filter(function (t) { return !t.pruned && !t.gone; }).length, cat = SD.CATS[catIds.indexOf(S.by)];
      label = monthYear(t0) + ' to ' + monthYear(now);
      subt = nb + ' ' + (nb === 1 ? cat.one : cat.many) + ', ' + shown + (shown === 1 ? ' file' : ' files') + (S.query ? ' with ' + S.query.trim() : ', ' + SD.PLACES.length + ' places') + (files.length > TREE_MAX ? ' · ' + (files.length - leaves.length).toLocaleString('en-US') + ' earlier files folded into their branches' : '');
    }
    else { label = monthYear(t0 + clamp((st.yc - 110) / (HGT - 110), 0, 1) * (now - t0)); subt = S.focus ? S.focus.name + ', ' + S.focus.leaves.filter(function (l) { return l.outT === 0; }).length + ' files' : shown + (S.query ? ' files with ' + S.query.trim() : ' files on the tree'); }
    if (S.lens >= 0) subt += '. Lit: ' + SD.PLACES[S.lens].name;
    var key = label + '|' + subt;
    if (key === whenKey) return;
    whenKey = key; $('when-label').textContent = label; $('when-sub').textContent = subt; hudDirty = true;
  }
  var zoomShown = -1;
  function updateZoomUI() { updateRail(); updateZoomUI0(); }
  function updateZoomUI0() { var f = Math.round(depth() * 100) / 100; if (f !== zoomShown) { zoomShown = f; $('zoom-ring').setAttribute('stroke-dasharray', (f * 43.98).toFixed(1) + ' 44'); } }
  function updateTray() {
    var tr = $('tray'); tr.textContent = ''; hudDirty = true;
    topics.forEach(function (tp) {
      if (!tp.pruned) return;
      var b = mk('button', 'tchip', 'Bring back ' + tp.name); b.type = 'button';
      b.addEventListener('click', function () { restore(tp); }); tr.appendChild(b);
    });
  }

  // The right panel: the files you use most and the ones you keep, for today, this week or all time.
  var RANGE_WORDS = { today: 'today', week: 'this week', all: 'in all' };
  function pickRow(e, fav) {
    var f = e.f, b = mk('button', 'pick' + (fav ? ' pick--fav' : '')), l = byId[f.id]; b.type = 'button'; b.dataset.id = f.id;
    b.setAttribute('aria-pressed', S.held === f.id ? 'true' : 'false');
    b.setAttribute('aria-label', SD.fullName(f) + ', opened ' + e.n + (e.n === 1 ? ' time ' : ' times ') + RANGE_WORDS[S.range] + ', ' + l.tp.name);
    b.appendChild(mk('span', 'pick-n jn-mono', '' + e.n));
    var nm = mk('span', 'pick-name', f.name); nm.appendChild(mk('span', 'jn-ext', '.' + f.ext)); b.appendChild(nm);
    b.appendChild(mk('span', 'pick-sub', l.tp.name + (S.by === 'topic' || !SD.EXPERIMENTAL ? '' : ', ' + data.topics[f.topic].name) + (S.range === 'all' && f.uses.length ? ', last ' + ago(f.uses[0]) : '')));
    var bar = mk('i', 'pick-bar'); bar.style.setProperty('--w', (e.s / R.mx).toFixed(3)); b.appendChild(bar);      // the bar is how alive its way is
    return b;
  }
  function renderPicks() {
    var most = $('most'), favs = $('favs'), q = S.query.trim();
    most.textContent = ''; favs.textContent = '';
    R.most.forEach(function (e) { most.appendChild(pickRow(e, false)); });
    R.favs.slice(0, 6).forEach(function (e) { favs.appendChild(pickRow(e, true)); });
    if (!R.most.length) most.appendChild(mk('p', '', q ? 'Nothing with ' + q + ' was opened ' + RANGE_WORDS[S.range].replace('in all', 'yet') + '.' : (S.range === 'all' ? 'Nothing opened yet.' : 'Nothing opened ' + RANGE_WORDS[S.range] + ' yet.')));
    if (!R.favs.length) favs.appendChild(mk('p', '', S.range === 'all' ? (q ? 'No favorite with ' + q + '.' : 'No favorites yet. Hold a file and add it.') : 'No favorite opened ' + RANGE_WORDS[S.range] + '.'));
    hudDirty = true;
  }
  function markPicks() {
    Array.prototype.forEach.call(document.querySelectorAll('.pick'), function (b) { b.setAttribute('aria-pressed', S.held === +b.dataset.id ? 'true' : 'false'); });
  }
  $('range').textContent = '';
  SD.RANGES.forEach(function (r) {
    var b = mk('button', '', r.label); b.type = 'button'; b.dataset.range = r.id; b.dataset.world = 'meaning'; b.setAttribute('aria-pressed', r.id === S.range ? 'true' : 'false');
    $('range').appendChild(b);
  });
  $('range').addEventListener('click', function (e) {
    var b = e.target.closest('button'); if (!b || b.dataset.range === S.range) return;
    S.range = b.dataset.range;
    Array.prototype.forEach.call($('range').querySelectorAll('button'), function (x) { x.setAttribute('aria-pressed', x === b ? 'true' : 'false'); });
    rank(); renderValues(); fire(50);
  });
  // Pointing at a file in a list lights its way on the tree; a click goes to it and holds it; a double click opens it.
  function spot(id) { if (S.spot === id) return; S.spot = id; if (id != null) pulse(byId[id], 0); invalidate(); }
  $('picks').addEventListener('mouseover', function (e) { var b = e.target.closest('.pick'); spot(b ? +b.dataset.id : null); });
  $('picks').addEventListener('mouseleave', function () { spot(null); });
  $('picks').addEventListener('focusin', function (e) { var b = e.target.closest('.pick'); spot(b ? +b.dataset.id : null); });
  $('picks').addEventListener('focusout', function () { spot(null); });
  $('picks').addEventListener('click', function (e) {
    var b = e.target.closest('.pick'); if (!b) return;
    var l = byId[+b.dataset.id];
    S.focus = l.tp; markValues();      // its branch comes forward, the others step back
    hold(l.f.id); frameLeaf(l); markDone('go');
  });
  $('picks').addEventListener('dblclick', function (e) { var b = e.target.closest('.pick'); if (b) openNote(byId[+b.dataset.id].f); });
  $('forget').addEventListener('click', forget);
  $('pane-kin').addEventListener('click', function (e) { var ux = e.target.closest('.kin-x'); if (ux && S.held != null) { unlink(S.held, +ux.dataset.unlink); return; } var b = e.target.closest('.pick'); if (!b) return; var l = byId[+b.dataset.id]; S.focus = l.tp; markValues(); hold(l.f.id); frameLeaf(l); });
  // ---- one transient thing at a time --------------------------------------------------------------------------------
  // As on the Mac: a popover closes when another opens, and Esc or a click elsewhere closes it. A tip steps aside while
  // anything else is open. In a narrow window the inspector, and then the sidebar, are sheets over the content: one at a time.
  var overlay = null, readoutBox = null;      // 'readout' | 'sidebar' | 'inspector' | null
  function narrowInsp() { return window.innerWidth < 1100; }
  function narrowSide() { return window.innerWidth < 760; }
  function placeReadout() {
    if (!readoutBox) return;
    var b = $('gestures').getBoundingClientRect(), sr = stage.getBoundingClientRect(), w = 264, cx = b.left + b.width / 2 - sr.left, left = clamp(cx - w / 2, 8, sr.width - w - 8);
    readoutBox.style.left = left + 'px'; readoutBox.style.bottom = (sr.bottom - b.top + 12) + 'px'; readoutBox.style.setProperty('--arrow', (cx - left) + 'px');
  }
  function setOverlay(name) {
    if (name === 'readout' && !readoutBox) readoutBox = SG.readout(hands, stage);
    overlay = name;
    if (readoutBox) readoutBox.hidden = name !== 'readout';
    if (name === 'legend') renderLegend();
    $('legend').hidden = name !== 'legend'; $('legend-btn').setAttribute('aria-expanded', name === 'legend' ? 'true' : 'false');
    $('gestures').setAttribute('aria-expanded', name === 'readout' ? 'true' : 'false');
    document.body.classList.toggle('sidebar-open', name === 'sidebar');
    document.body.classList.toggle('inspector-open', name === 'inspector');
    if (name === 'readout') placeReadout();
    syncToggles(); refreshTip(); hudDirty = true; invalidate();
  }
  function syncToggles() {
    var b = document.body;
    $('tb-sidebar').setAttribute('aria-pressed', (narrowSide() ? overlay === 'sidebar' : !b.classList.contains('no-sidebar')) ? 'true' : 'false');
    $('picks-toggle').setAttribute('aria-expanded', (narrowInsp() ? overlay === 'inspector' : !b.classList.contains('no-inspector')) ? 'true' : 'false');
  }
  $('tb-sidebar').addEventListener('click', function () {
    if (narrowSide()) setOverlay(overlay === 'sidebar' ? null : 'sidebar');
    else { document.body.classList.toggle('no-sidebar'); syncToggles(); hudDirty = true; }
  });
  $('picks-toggle').addEventListener('click', function () {
    if (narrowInsp()) setOverlay(overlay === 'inspector' ? null : 'inspector');
    else { document.body.classList.toggle('no-inspector'); syncToggles(); hudDirty = true; }
  });
  // a click outside the open popover or sheet closes it
  document.addEventListener('pointerdown', function (e) {
    if (!overlay) return;
    var keep = overlay === 'legend' ? [$('legend'), $('legend-btn')] : overlay === 'readout' ? [readoutBox, $('gestures')] : (overlay === 'sidebar' ? [$('sidebar'), $('tb-sidebar')] : [$('side'), $('picks-toggle')]);
    for (var i = 0; i < keep.length; i++) if (keep[i] && keep[i].contains(e.target)) return;
    setOverlay(null);
  }, true);
  window.addEventListener('resize', function () {
    if ((overlay === 'sidebar' && !narrowSide()) || (overlay === 'inspector' && !narrowInsp())) setOverlay(null);
    else { syncToggles(); if (overlay === 'readout') placeReadout(); }
  });
  $('pane-fav').addEventListener('click', function () { if (S.held != null) setFav(byId[S.held].f, !byId[S.held].f.fav); });

  // The left panel: what a branch stands for, and the branches there are, the most used first.
  function renderCats() {
    var by = $('by'); by.textContent = '';
    SD.CATS.forEach(function (c) {
      var b = mk('button', '', c.label); b.type = 'button'; b.dataset.cat = c.id; b.title = 'One branch per ' + ({ Topics: 'topic', Tags: 'tag', People: 'person the files came from', Kinds: 'kind of file (documents, sheets, PDFs…)', Folders: 'folder (the first folder below Documents, OneDrive…)' }[c.label] || c.label.toLowerCase()); b.setAttribute('aria-pressed', c.id === S.by ? 'true' : 'false');
      by.appendChild(b);
    });
    renderValues();
  }
  function renderValues() {
    var box = $('values'); box.textContent = '';
    topics.map(function (tp, i) {
      var n = 0, u = 0;
      tp.leaves.forEach(function (l) { if (l.outT === 0) { n++; u += SD.usesIn(l.f, S.range, now); } });
      return { tp: tp, i: i, n: n, u: u };
    }).sort(function (a, b) { return b.u - a.u || b.n - a.n || (a.tp.name < b.tp.name ? -1 : 1); }).forEach(function (v) {
      if (!v.n || v.tp.pruned) return;
      var b = mk('button', 'val'); b.type = 'button'; b.dataset.i = v.i; b.setAttribute('aria-pressed', S.focus === v.tp ? 'true' : 'false');
      b.appendChild(mk('span', '', v.tp.name)); b.appendChild(mk('span', 'jn-mono', '' + v.n));
      box.appendChild(b);
    });
    hudDirty = true;
  }
  function markValues() {
    Array.prototype.forEach.call(document.querySelectorAll('.val'), function (b) { b.setAttribute('aria-pressed', S.focus === topics[+b.dataset.i] ? 'true' : 'false'); });
  }
  $('by').addEventListener('click', function (e) { var b = e.target.closest('button'); if (b) branchBy(b.dataset.cat); });
  $('values').addEventListener('click', function (e) {
    var b = e.target.closest('.val'); if (!b) return;
    var tp = topics[+b.dataset.i]; focusTopic(S.focus === tp ? null : tp, true); markDone('go');
  });
  $('values').addEventListener('mouseover', function (e) { var b = e.target.closest('.val'), tp = b ? topics[+b.dataset.i] : null; if (S.over !== tp) { S.over = tp; invalidate(); } });
  $('values').addEventListener('mouseleave', function () { if (S.over) { S.over = null; invalidate(); } });

  // ---- Folders is classic Strom: classic.js (window.StromClassic) owns it. Helpers the inspector of a file uses: --------
  var narrowEl = $('narrow');
  var foldersEl = $('folders');
  var KIND_NAME = { doc: 'Document', sheet: 'Spreadsheet', pdf: 'PDF document', deck: 'Presentation' };
  var KIND_VAR = { doc: 'blue', sheet: 'green', pdf: 'red', deck: 'orange', other: 'gray' };
  function typeOf(f) { if (f.ext === 'zip') return 'ZIP archive'; return f.kind === 'other' ? (f.ext ? f.ext.toUpperCase() + ' file' : 'Document') : KIND_NAME[f.kind]; }
  var dateFmt = new Intl.DateTimeFormat(navigator.language || 'en', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'UTC' });
  function fmtWhen(ms) { return dateFmt.format(new Date(ms)); }
  function bigIcon(f) {
    var v = f.ext === 'zip' ? 'gray' : KIND_VAR[f.kind] || 'gray';
    return '<svg viewBox="0 0 64 64" aria-hidden="true"><path style="fill:#fff" d="M14 4h25l13 13v41a2 2 0 0 1-2 2H14a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z"/><path style="fill:none;stroke:rgba(0,0,0,.16)" d="M14 4.5h24.8L51.5 17.2V58a1.5 1.5 0 0 1-1.5 1.5H14a1.5 1.5 0 0 1-1.5-1.5V6A1.5 1.5 0 0 1 14 4.5z"/>' +
      '<path style="fill:rgba(0,0,0,.08)" d="M39 4v11a2 2 0 0 0 2 2h11z"/><rect x="18" y="40" width="28" height="12" rx="3" style="fill:rgb(var(--rgb-' + v + '))"/>' +
      '<text x="32" y="49" text-anchor="middle" style="fill:#fff;font:700 8px var(--font-text)">' + String(f.ext || '').toUpperCase().slice(0, 4).replace(/[&<>"']/g, function (c) { return '&#' + c.charCodeAt(0) + ';'; }) + '</text></svg>';
  }
  function classicList() { return document.getElementById('file-list'); }

  // ---- the morph: Folders turns into the tree, and back --------------------------------------------------------------
  // The rows you can see leave the list and fly to their own leaves (or come back from them), while the list fades and
  // the tree grows out of the window's ground. Reduce Motion: no flight, just the switch.
  var morph = null;
  function listRects() {
    var C = (window.StromClassic || null); if (!C) return [];
    return C.visibleRows().map(function (r) { return { l: byId[r.fid], a: r.a }; }).filter(function (r) { return !!r.l; });
  }
  function morphToTree() {
    var rows = listRects();
    S.view = 'tree';
    foldersEl.classList.add('fading');
    setTimeout(function () { if (S.view === 'tree') { foldersEl.hidden = true; foldersEl.classList.remove('fading'); } }, 240);
    if (reduced || !rows.length) { morph = null; invalidate(); refreshTip(); return; }
    morph = { t0: performance.now(), ms: 900, dir: 1, rows: rows };
    invalidate();
  }
  function morphToList() {
    foldersEl.hidden = false; foldersEl.classList.add('fading'); if (window.StromClassic) (StromClassic.freshen || StromClassic.render)();
    var lst = classicList(), sel = lst && lst.querySelector('[aria-selected="true"]'); if (sel) sel.scrollIntoView({ block: 'center' });
    var rows = listRects();
    if (reduced || !rows.length) { endMorph(-1); return; }
    morph = { t0: performance.now(), ms: 900, dir: -1, rows: rows, shown: false };      // the canvas keeps drawing until it lands
    invalidate();
  }
  function endMorph(dir) {
    morph = null;
    if (dir < 0) { S.view = 'folders'; foldersEl.classList.remove('fading'); var lst = classicList(); if (lst) lst.focus({ preventScroll: true }); if (window.StromClassic) (StromClassic.freshen || StromClassic.render)(); }
    refreshTip(); invalidate();
  }
  function easeIO(u) { return u < 0.5 ? 4 * u * u * u : 1 - Math.pow(-2 * u + 2, 3) / 2; }
  function drawMorphRow(x, y, w, h, f, k, a) {
    if (a < 0.02 || w < 1) return;
    ctx.globalAlpha = a;
    if (h >= 9) {
      capsule(x, y, w, h, Math.min(7, h * 0.3) * (0.4 + 0.6 * k));
      if (k > 0.05) { ctx.shadowColor = SHADOW; ctx.shadowBlur = 8 * k; ctx.shadowOffsetY = 2 * k; }
      ctx.fillStyle = GROUNDC; ctx.fill(); ctx.shadowBlur = 0; ctx.shadowOffsetY = 0;
      if (k > 0.2) { ctx.lineWidth = 0.5; ctx.strokeStyle = 'rgba(' + LINE + ',' + k + ')'; ctx.stroke(); }
      var ih = Math.min(16, h * 0.66); docIcon(x + 6 + ih * 0.39, y + h / 2, ih, kindRgb(f), 1);
      if (h >= 12) {
        var fs = clamp(h * 0.54, 9, 13.5);
        ctx.save(); ctx.beginPath(); ctx.rect(x, y, w - 4, h); ctx.clip();
        ctx.font = '400 ' + fs.toFixed(1) + 'px ' + fText; ctx.textBaseline = 'middle'; ctx.textAlign = 'left';
        ctx.fillStyle = 'rgb(' + INK + ')'; var tx = x + 12 + ih * 0.78; ctx.fillText(f.name, tx, y + h / 2 + 0.5);
        ctx.fillStyle = 'rgb(' + SOFT + ')'; ctx.fillText('.' + f.ext, tx + ctx.measureText(f.name).width, y + h / 2 + 0.5);
        ctx.restore();
      }
    } else dot(x + w / 2, y + h / 2, Math.max(2, h / 2), kindRgb(f), 1);
    ctx.globalAlpha = 1;
  }
  function drawMorph(tn) {
    var m = morph, U = clamp((tn - m.t0) / m.ms, 0, 1);
    // the tree rises out of the window's ground, or sinks back into it
    var treeA = m.dir > 0 ? easeIO(clamp((U - 0.2) / 0.8, 0, 1)) : 1 - easeIO(clamp(U / 0.75, 0, 1));
    ctx.fillStyle = 'rgba(' + GROUNDRGB + ',' + (1 - treeA).toFixed(3) + ')'; ctx.fillRect(0, 0, W, H);
    for (var i = 0; i < m.rows.length; i++) {
      var rw = m.rows[i], l = rw.l, A = rw.a, delay = Math.min(i * 0.012, 0.3), u = easeIO(clamp((U - delay) / 0.7, 0, 1)), B, gone = false;
      if (l.on && !l.outT && byId[l.f.id] === l) B = l.rr ? [l.rr[0], l.rr[1], l.rr[2] - l.rr[0], l.rr[3] - l.rr[1]] : [l.sp.x - 4, l.sp.y - 4, 8, 8];
      else { B = [A[0] + A[2] * 0.25, A[1], A[2] * 0.5, A[3]]; gone = true; }
      var k = m.dir > 0 ? u : 1 - u, R = [0, 0, 0, 0];
      for (var c = 0; c < 4; c++) R[c] = A[c] + (B[c] - A[c]) * k;
      drawMorphRow(R[0], R[1], R[2], R[3], l.f, k, gone ? 1 - k : 1);
    }
  }
  function showInTree(id) {
    if (window.StromClassic && StromClassic.sync) StromClassic.sync();
    if (stale) rebuild();
    if (!byId[id]) { toast('That file is older than the ' + TREE_MAX.toLocaleString('en-US') + ' newest the tree shows. It stays in Folders.'); return; }
    setView(S.face || 'tree'); hold(id); var l = byId[id]; if (l) setTimeout(function () { frameLeaf(l); }, reduced ? 0 : 500);
  }

  function setView(v) {
    if (morph) { if (morph.dir < 0) endMorph(-1); else morph = null; }
    if (v === 'folders' && LIVE && LIVE.toFolders) { LIVE.toFolders(); return; }      // in the app, Folders is the app's own window
    var toFolders = v === 'folders', fromFolders = S.view === 'folders';
    if (S.related && v === 'tree') leaveRelated(true);
    if (!toFolders && window.StromClassic && StromClassic.sync) StromClassic.sync();
    if (!toFolders && stale) rebuild();
    if (toFolders && window.StromClassic && StromClassic.freshen) StromClassic.freshen();
    if (!toFolders && v !== S.face) { S.face = v; contentList = null; if (!fromFolders) whole(reduced ? 0 : 600); }
    document.body.classList.toggle('view-folders', toFolders); document.body.classList.toggle('view-tree', !toFolders); document.body.classList.toggle('face-net', S.face === 'net');
    Array.prototype.forEach.call($('viewswitch').querySelectorAll('button'), function (b) { b.setAttribute('aria-pressed', b.dataset.view === v ? 'true' : 'false'); });
    $('pane-show').textContent = toFolders ? 'Show in Tree' : 'Show in Folders';
    narrowEl.placeholder = toFolders ? 'Search' : 'Type to narrow';
    hudDirty = true;
    if (toFolders && !fromFolders) morphToList();
    else if (!toFolders && fromFolders) morphToTree();
    else invalidate();
    refreshTip();
  }

  // ---- keys --------------------------------------------------------------------------------------------------------
  function stepTopic(d) {
    var list = topics.filter(function (t) { return !t.pruned && !t.gone; }).sort(function (a, b) { return a.th % 6.2832 - b.th % 6.2832; });
    if (!list.length) return;
    var i = list.indexOf(S.focus);
    focusTopic(list[(i + d + list.length) % list.length], true); markDone('go');
  }
  function stepLeaf(d) {
    var ls = S.focus.leaves.filter(function (l) { return l.outT === 0; });
    if (!ls.length) return;
    var i = ls.indexOf(S.held != null ? byId[S.held] : null);
    hold(ls[clamp(i < 0 ? 0 : i + d, 0, ls.length - 1)].f.id);
  }
  document.addEventListener('keydown', function (e) {
    if (window.StromClassic && StromClassic.handleKey(e)) return;
    var tgt = e.target, onButton = tgt && tgt.tagName === 'BUTTON', k = e.key;
    if (k === 'Escape') {
      if (overlay) { setOverlay(null); return; }
      if (S.lasso || S.carryLeaf) { S.lasso = null; S.carryLeaf = null; invalidate(); return; }
      if (S.related && S.view !== 'folders' && !narrowEl.value) { leaveRelated(); return; }
      if (Object.keys(S.multi).length && S.view !== 'folders') { S.multi = {}; invalidate(); return; }
      if (narrowEl.value) { narrowEl.value = ''; narrowEl.blur(); narrow(''); if (S.view !== 'folders') canvas.focus(); return; }
      if (S.held != null) { hold(null); return; }
      if (S.focus) { focusTopic(null, false); return; }
      if (LIVE && LIVE.toFolders) { LIVE.toFolders(); return; }      // in the app: nothing left to close in the tree, so Esc goes back to Folders
      whole(); return;
    }
    if (S.view === 'folders') return;
    if (e.metaKey || e.ctrlKey || e.altKey || S.view !== 'tree') return;
    var inList = tgt && tgt.closest && tgt.closest('#picks, #values');
    if (inList && (k === 'ArrowUp' || k === 'ArrowDown')) {      // in a list the arrows walk the list
      var rows = Array.prototype.slice.call(inList.querySelectorAll('.pick, .val')), at = rows.indexOf(tgt);
      if (at >= 0) { e.preventDefault(); rows[clamp(at + (k === 'ArrowDown' ? 1 : -1), 0, rows.length - 1)].focus(); }
      return;
    }
    if (tgt === narrowEl) { if (k === 'ArrowDown' || k === 'Enter') { e.preventDefault(); canvas.focus(); } return; }
    if (k === 'ArrowLeft' || k === 'ArrowRight') { e.preventDefault(); if (e.shiftKey) { stopCam(); glide.x += k === 'ArrowLeft' ? 120 : -120; markDone('turn'); touchFlow(); invalidate(); } else stepTopic(k === 'ArrowRight' ? 1 : -1); return; }
    if (k === 'ArrowUp' || k === 'ArrowDown') {
      e.preventDefault();
      if (S.focus && !e.shiftKey) stepLeaf(k === 'ArrowUp' ? -1 : 1);
      else { stopCam(); glide.y += k === 'ArrowUp' ? 120 : -120; markDone('climb'); touchFlow(); invalidate(); }
      return;
    }
    if ((k === ' ' || k === 'Enter') && !onButton) { e.preventDefault(); if (S.held != null) openNote(byId[S.held].f); else if (S.focus) stepLeaf(0); return; }
    if ((k === 'Delete' || k === 'Backspace') && !narrowEl.value && S.focus) { e.preventDefault(); prune(S.focus); return; }
    if (!narrowEl.value && (k === '+' || k === '=')) { zoomBy(1.5); return; }
    if (!narrowEl.value && (k === '-' || k === '_')) { zoomBy(1 / 1.5); return; }
    if (!narrowEl.value && (k === '0' || k === 'Home')) { e.preventDefault(); front(); return; }
    if (k === 'Backspace' && narrowEl.value) { e.preventDefault(); narrowEl.value = narrowEl.value.slice(0, -1); narrowSoon(narrowEl.value); return; }
    if (k.length === 1 && /[\p{L}\p{N}]/u.test(k) && !onButton) { e.preventDefault(); narrowEl.value += k; narrowEl.focus(); narrowSoon(narrowEl.value); }
  });
  // with many files, narrowing waits for a short pause in typing instead of running on every key
  var narrowT = 0;
  function narrowSoon(v) { clearTimeout(narrowT); if (files.length <= 1500) narrow(v); else narrowT = setTimeout(function () { narrow(narrowEl.value); }, 160); }
  narrowEl.addEventListener('input', function () { if (window.StromClassic && StromClassic.asking()) return; narrowSoon(narrowEl.value); });      // while asking, typing does not narrow
  // The + button and the + key have no fingers to say where: they come closer to the file you hold, else to the leaf
  // nearest the middle, so that closer always ends at something. Further away is about the middle.
  function zoomBy(f) {
    if (camAnim) { copyState(camAnim.to, st); camAnim = null; draw(); }
    var s2 = copyState(st, {}), l = null;
    if (f > 1) l = S.held != null && byId[S.held].on ? byId[S.held] : midLeaf();
    if (l && l.sp.z > 80) TC.zoomAt(s2, f, clamp(l.sp.x, 0.2 * W, 0.8 * W), clamp(l.sp.y, 0.25 * H, 0.7 * H), W, H, lim, l.P, true);
    else TC.zoomAt(s2, f, W / 2, 0.47 * H, W, H, lim, null, false);
    inView(s2); animTo(s2, 220); markDone('zoom');
  }

  $('zoom-in').addEventListener('click', function () { zoomBy(1.5); });
  $('zoom-out').addEventListener('click', function () { zoomBy(1 / 1.5); });
  $('zoom-level').addEventListener('click', function () { whole(); });
  $('whole').addEventListener('click', function () { front(); });
  // ---- version 2: the legend, “changed since”, the time rail, related, sessions ------------------------------------------
  function renderLegend() {
    var box = $('legend'), cat = { topic: 'topic', label: 'tag', people: 'person', kind: 'kind of file', folder: 'folder' }[S.by] || 'folder', rows;
    if (S.related) rows = [['mid', 'The file in the middle is the one you asked about.'], ['ring', 'Around it: the files opened in the same sitting, the strongest at the top.'], ['num', 'The number on a link is how often the two were opened together.'], ['x', 'Wrong link? Hold a file and press × beside it under “Opened together with”.']];
    else if (S.face === 'net') rows = [['mid', 'The middle is your search.'], ['near', 'Nearer the middle = used more.'], ['dir', 'A direction is a branch (' + cat + '); a file keeps its direction.'], ['link', 'A dashed line links files opened together.'], ['dot', 'A dot’s colour is the kind of file.']];
    else rows = [['up', 'Up is newer: the trunk is time, today at the top.'], ['dir', 'A branch is a ' + cat + '. Older branches reach further out.'], ['limb', 'A limb is a place (Documents, OneDrive…).'], ['bright', 'A bright path is a file you use a lot; an amber path is a favorite.'], ['link', 'A dashed line links files opened together.'], ['dot', 'A dot’s colour is the kind of file.'], ['pin', 'A place is kept: a file stays where it is until you move it.']];
    if (!S.related && S.by === 'folder' && SD.BRANCH_LOC && Object.keys(SD.BRANCH_LOC).length) rows.push(['cloud', 'A branch with a cloud or a network drive holds only files stored there (its name says where); every other branch holds only files on this Mac.']);
    box.textContent = ''; box.appendChild(mk('h4', '', S.related ? 'How to read Related' : (S.face === 'net' ? 'How to read the Net' : 'How to read the Tree')));
    rows.forEach(function (r) { var d = mk('div', 'lg-row'); d.appendChild(mk('i', 'lg-i lg-' + r[0])); d.appendChild(mk('span', '', r[1])); box.appendChild(d); });
  }
  $('legend-btn').addEventListener('click', function () { setOverlay(overlay === 'legend' ? null : 'legend'); });
  function sinceOf(v) {
    var day0 = now - (now % SD.DAY);
    if (v === 'today') return day0;
    if (v === 'monday') { var wd = (new Date(day0).getUTCDay() + 6) % 7; return day0 - wd * SD.DAY; }
    if (v === '7' || v === '30') return day0 - (+v) * SD.DAY;
    return 0;
  }
  $('since').addEventListener('change', function () {
    S.since = sinceOf(this.value); this.classList.toggle('on', S.since > 0);
    if (S.since) { var n = leaves.filter(function (l) { return !l.outT && l.f.changed >= S.since; }).length; toast(n + (n === 1 ? ' file' : ' files') + ' new or changed since ' + shortDay(S.since) + '. The rest stand back.'); }
    invalidate();
  });
  var railIn = $('rail-in'), railOut = $('rail-out'), railBusy = false;
  function railT() { return clamp((st.yc - 110) / (HGT - 110), 0, 1); }
  function updateRail() { if (railBusy) return; var v = Math.round(railT() * 1000); if (+railIn.value !== v) railIn.value = v; var t = monthYear(t0 + railT() * (now - t0)); if (railOut.textContent !== t) railOut.textContent = t; }
  function railGo() {
    var t = railIn.value / 1000; stopCam(); glide.x = glide.y = glide.z = 0;
    if (depth() < 0.3) st.D = lim.dMax * Math.pow(lim.dMin / lim.dMax, 0.3);      // close enough for the height to matter
    st.yc = hOf(t); TC.clampState(st, lim); railOut.textContent = monthYear(t0 + t * (now - t0)); touchFlow(); invalidate();
  }
  railIn.addEventListener('input', function () { railBusy = true; railGo(); });
  railIn.addEventListener('change', function () { railBusy = false; });
  railIn.addEventListener('pointerup', function () { railBusy = false; });
  $('related-close').addEventListener('click', function () { leaveRelated(); });
  $('related-wide').addEventListener('click', function () { if (S.related) related(S.related.id, !S.related.wide); });
  $('pane-related').addEventListener('click', function () { if (S.held != null) related(S.held, false); });
  $('pane-why').addEventListener('click', function (e) { var b = e.target.closest('[data-act=wipe]'); if (b && S.held != null) wipe(byId[S.held].f); });
  $('sessions').addEventListener('click', function (e) { var b = e.target.closest('.sess'); if (!b) return; var se = sessList[+b.dataset.k]; if (se) lightFiles(se.ids, se.ids.length + ' files of the session of ' + sessWhen(se) + '.'); });
  $('sessions').addEventListener('dblclick', function (e) { var b = e.target.closest('.sess'); if (!b) return; var se = sessList[+b.dataset.k]; if (!se) return; se.ids.forEach(function (id) { if (byId[id]) { byId[id].f.uses.unshift(now); learned.uses[id] = (learned.uses[id] || 0) + 1; } }); save(); rank(); toast('Strom opens the ' + se.ids.length + ' files of this session.'); });
  $('grow').addEventListener('click', playGrowth);
  $('gestures').addEventListener('click', function () { setOverlay(overlay === 'readout' ? null : 'readout'); });
  $('pane-open').addEventListener('click', function () { if (S.held != null) openNote(byId[S.held].f); });
  $('pane-show').addEventListener('click', function () {
    if (S.view === 'folders') { if (S.held != null) showInTree(S.held); return; }
    if (S.held != null && LIVE && LIVE.showInFolder) { LIVE.showInFolder(byId[S.held].f); return; }
    if (S.held != null && window.StromClassic) StromClassic.reveal(S.held); else setView('folders');
  });
  $('pane-close').addEventListener('click', function () {
    if (S.view === 'folders' && window.StromClassic) { StromClassic._.select([]); var lst = classicList(); if (lst) lst.focus(); return; }
    hold(null); canvas.focus();
  });
  $('viewswitch').addEventListener('click', function (e) { var b = e.target.closest('button'); if (b) setView(b.dataset.view); });

  function resize() {
    var r = stage.getBoundingClientRect(), first = W === 1;
    stageRect = { left: r.left, top: r.top };
    W = Math.max(1, Math.round(r.width)); H = Math.max(1, Math.round(r.height)); wide = W >= 720; hudDirty = true;
    dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
    var wasWhole = first || st.D >= lim.dMax * 0.98;
    measureHud();
    lim = TC.limits(Math.max(360, freeR[2] - freeR[0]), H, dims);
    if (wasWhole) { st.D = lim.dMax; st.yc = lim.ycFit; st.px = 0; st.d = 0; }
    TC.clampState(st, lim);
    invalidate();
  }
  renderCats(); rank(); save(); syncToggles(); refreshTip();
  new ResizeObserver(resize).observe(stage);
  resize();
  setTimeout(function () { fire(110); }, 500);      // the one moment of its own: the highways fire once
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(invalidate);

  // The files changed in Folders (renamed, moved, trashed, new, tagged): the tree grows again from them. The camera,
  // the branch you were on, the pruned branches and the file you hold stay where they can.
  var stale = false;      // Folders changed files while the tree was hidden: it regrows when shown
  function rebuild() {
    stale = false;
    var held = S.held, focusName = S.focus ? S.focus.name : null, pruned = topics.filter(function (t) { return t.pruned; }).map(function (t) { return t.name; });
    pulses.length = 0; S.hover = null; S.over = null;
    grow(S.by);
    topics.forEach(function (t) { if (pruned.indexOf(t.name) >= 0) t.pruned = true; t.vis = t.pruned ? 0 : 1; });
    applyQuery();
    S.focus = focusName ? topics.filter(function (t) { return t.name === focusName; })[0] || null : null;
    roots.forEach(function (r) { r.n = files.filter(function (f) { return f.place === r.j; }).length; });
    Object.keys(S.multi).forEach(function (k) { if (!byId[k]) delete S.multi[k]; });
    if (held != null && !byId[held]) { S.held = null; $('pane').hidden = true; $('side').classList.remove('holding'); }
    else if (held != null) fillCard(byId[held].f);
    contentList = null; rank(); renderCats(); updateTray(); hudDirty = true; invalidate();
  }
  window.StromTree = {
    data: data, S: S, rebuild: rebuild, later: function () { stale = true; }, hold: hold, setView: setView, showInTree: showInTree, openNote: openNote, toast: toast, setFav: setFav, narrow: function (t) { narrowEl.value = t; narrow(t); },
    view: function () { return S.view === 'folders' || (morph && morph.dir < 0) ? 'folders' : S.face; }, title: function () { return $('query').textContent; },
    setMulti: function (ids) { S.multi = {}; if (ids.length > 1) ids.forEach(function (id) { S.multi[id] = 1; }); invalidate(); },
    related: related, light: lightFiles, front: front, selected: selectedIds, leafAt: function (x, y) { var l = leafAt(x, y); return l ? l.f.id : null; }, held: function () { return S.held; },
    overlay: function () { return overlay; }, closeOverlays: function () { if (overlay) setOverlay(null); }
  };
  if (!LIVE || window.__STROM_TEST === true) window.__tree = {
    st: st, S: S, R: R, done: done, perf: perf, tally: tally, haptics: haptics, hands: hands,
    get leaves() { return leaves; }, get topics() { return topics; }, get byId() { return byId; }, get free() { return freeR.slice(); },
    get lim() { return lim; }, depth: depth, size: function () { return { W: W, H: H }; },
    drawNow: function () { if (!camAnim) TC.clampState(st, lim); ringY = st.yc; draw(); updateReadout(); },
    settle: function () {
      if (camAnim) copyState(camAnim.to, st);
      camAnim = null; growAnim = null; S.grow = 1;
      if (glide.x || glide.y) flyBy(glide.x, glide.y);
      if (glide.z) zoomBy2(Math.exp(glide.z), glide.zx, glide.zy);
      glide.x = glide.y = glide.z = 0; ringY = st.yc; pulses.length = 0;
      S.shape = S.face === 'net' ? 1 : 0; leaves.forEach(function (l) { l.Pn[0] = l.PnT[0]; l.Pn[1] = l.PnT[1]; l.Pn[2] = l.PnT[2]; l.path = null; }); netMoving = false; applyShape(); contentList = null;
      if (fitTimer) { clearTimeout(fitTimer); fitTimer = 0; fit(); if (camAnim) copyState(camAnim.to, st); camAnim = null; }
      topics.forEach(function (t) { t.vis = t.pruned || t.gone ? 0 : 1; t.dim = S.focus && S.focus !== t ? 0.22 : 1; });
      leaves.forEach(function (l) { l.out = l.outT; l.dim = S.lens >= 0 && l.f.place !== S.lens ? 0.16 : 1; });
      TC.clampState(st, lim); draw(); updateReadout(); updateZoomUI();
    },
    branchAt: function (x, y) { var t = branchAt(x, y); return t ? t.name : null; },
    tags: function () { return tagHits.map(function (t) { return { type: t.type, name: t.tp ? t.tp.name : SD.PLACES[t.j].name, r: t.r }; }); },
    spots: function () { return leaves.filter(function (l) { return l.on && !l.outT && !l.tp.pruned; }).map(function (l) { return { id: l.f.id, name: SD.fullName(l.f), x: l.sp.x, y: l.sp.y, z: l.sp.z, w: l.sw, topic: l.tp.name, rel: l.f.rel }; }); },
    leafAt: function (x, y) { var l = leafAt(x, y); return l ? l.f.id : null; },
    names: function () { return shownNames.slice(); },
    trunkX: function () { TC.basis(st, W, H, B); proj(centre(st.yc), q2); return q2.x; },
    lever: function (id) { return TC.lever(st, byId[id].P); }, content: content, gliding: function () { return !!(glide.x || glide.y || glide.z); },
    whole: whole, hold: hold, focusTopic: focusTopic, prune: prune, narrow: narrow, animating: function () { return !!camAnim; },
    lum: function (P) {      // how much light there is around a point of the tree, 0 to 255
      TC.basis(st, W, H, B); if (!proj(P, q)) return -1;
      var d = ctx.getImageData(Math.round(q.x * dpr) - 3, Math.round(q.y * dpr) - 3, 7, 7).data, sum = 0;
      for (var i = 0; i < d.length; i += 4) sum += Math.max(d[i], d[i + 1], d[i + 2]);
      return sum / 49;
    },
    get wires() { return wires; }, at: function (x, y) { var l = leafAt(x, y); return { leaf: l ? l.f.id : null, tag: !!tagAt(x, y) }; }, C0: C0, setView: setView,
    branchBy: branchBy, use: use, setFav: setFav, forget: forget, rank: rank, pathOf: pathOf, related: related, leaveRelated: leaveRelated, light: lightFiles, front: front, sessions: sessions, unlink: unlink, wipe: wipe, fileOnto: fileOnto, selectMany: selectMany, hash01: hash01, why: whyOf, unfold: unfoldMore, get learned() { return learned; }, pulsing: function () { return pulses.length; }
  };
})();
