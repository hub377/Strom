/*
 * treecam.js: the camera that circles the tree. Pure maths, no DOM. window.StromTreeCam / module.exports.
 *
 * The tree turns about its trunk; the camera stays where it is and looks slightly down.
 * State { az, yc, px, d, D }:
 *   az   how far the tree is turned
 *   yc   the height of what you look at (height is time)
 *   px   how far what you look at sits to the right of the trunk
 *   d    how far it sits in front of the trunk, toward you (0 = level with the trunk, never behind it)
 *   D    how far away from it the camera is
 * One rule for every gesture: what you look at follows the fingers.
 *
 *   limits(W, H, dims) -> lim            dims = { ground, top, radius }: the tree's extent
 *   depthOf(D, lim) -> 0..1              0 = the whole tree, 1 = as close as it goes
 *   clampState(st, lim)                  keeps the camera outside the trunk and in front of the tree; zooming out re-centres
 *   basis(st, W, H, out?) -> b           camera position C, axes R, U, FW, HF, screen centre cx, cy, scale s at what you look at
 *   project(b, P, out) -> bool           out = { x, y, s, z }
 *   under(b, x, y, z, out) -> P          the world point under a pixel at depth z
 *   lever(st, P) -> { a, b, r, phi }     P seen from above: a to the right, b toward you, phi 0 = straight in front
 *   fly(st, mx, my, lim)                 mx px to the right turns the tree, my px down pulls it down
 *   zoomAt(st, f, x, y, W, H, lim, P?, turn?)   come closer by f: P stays under the pixel and its distance becomes 1/f;
 *                                        with turn, a P at the side or the back of the tree is brought round to the front
 *   keepInView(st, W, H, pts, lim?, rect?) -> bool   if none of the points is on screen (inside rect), moves sideways and up or down to the nearest
 *   bring(st, W, H, P, rect, lim?) -> bool    moves sideways and up or down until P is inside rect [x0, y0, x1, y1]
 *   mix(a, b, u, out)                    the state between two states
 *   turnToward(az, target)               the short way round
 */
(function (root) {
  'use strict';
  var F = 1250, EPS = 7 * Math.PI / 180, CE = Math.cos(EPS), SE = Math.sin(EPS);
  var RHO = 520, RHO_NEAR = 160;       // a leaf this far in front of the trunk moves exactly as fast as the fingers: at the whole tree, and close up
  var PHI = 50 * Math.PI / 180;        // coming closer never leaves what you hold further round the side than this
  var TURN_K = 1.4;                    // how quickly it comes round: twice as close leaves 38% of the way to go
  function clamp(v, a, b) { return v < a ? a : (v > b ? b : v); }
  function dot(a, b) { return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]; }

  function limits(W, H, dims) {
    var tall = dims.top - dims.ground + 240, wide = 2 * dims.radius;
    return {
      dMin: 240, dMax: F * Math.max(tall / (0.82 * H), 0.62 * wide / (0.92 * W)),
      ycFit: (dims.top + dims.ground) / 2 + 30, ground: dims.ground, top: dims.top + 60, radius: dims.radius
    };
  }
  function depthOf(D, lim) { return clamp(Math.log(lim.dMax / D) / Math.log(lim.dMax / lim.dMin), 0, 1); }
  // How far out the camera is: 1 = at the distance of the whole tree. Measured to the trunk's plane along the line of sight.
  function outOf(st, lim) { return (st.D + st.d / CE) / lim.dMax; }
  function clampState(st, lim) {
    if (!(st.D > 0)) st.D = lim.dMin;
    var Dq = st.D + st.d / CE, Dq1 = clamp(Dq, lim.dMin, lim.dMax);
    if (Dq1 !== Dq) { st.D += Dq1 - Dq; Dq = Dq1; }                 // the camera moves along its own line of sight
    var out = Dq / lim.dMax, cap = (lim.radius + 60) * clamp((1 - out) / 0.4, 0, 1);
    var d1 = clamp(st.d, 0, Math.max(0, Math.min(cap, (Dq - lim.dMin) * CE)));
    if (d1 !== st.d) { st.yc -= SE * (st.d - d1) / CE; st.d = d1; }   // what you look at slides along the line of sight: the picture stays
    st.D = Dq - st.d / CE;
    var a = clamp((1 - out) / 0.45, 0, 1), half = 0.25 * (lim.top - lim.ground), lo = lim.ycFit - half, hi = lim.ycFit + half;
    st.yc = clamp(st.yc, lo + (lim.ground - lo) * a, hi + (lim.top - hi) * a);
    var pm = (lim.radius + 100) * a;
    st.px = clamp(st.px, -pm, pm);
    return st;
  }
  function basis(st, W, H, out) {
    var b = out || {}, sa = Math.sin(st.az), ca = Math.cos(st.az);
    b.R = [ca, 0, -sa];
    b.HF = [sa, 0, ca];
    b.FW = [-sa * CE, -SE, -ca * CE];
    b.U = [-sa * SE, CE, -ca * SE];
    b.T = [ca * st.px + sa * st.d, st.yc, -sa * st.px + ca * st.d];
    b.C = [b.T[0] - b.FW[0] * st.D, b.T[1] - b.FW[1] * st.D, b.T[2] - b.FW[2] * st.D];
    b.cx = W / 2; b.cy = 0.47 * H; b.s = F / st.D; b.D = st.D; b.W = W; b.H = H;   // a little above the middle: the controls sit below
    return b;
  }
  function project(b, P, out) {
    var vx = P[0] - b.C[0], vy = P[1] - b.C[1], vz = P[2] - b.C[2];
    var z = vx * b.FW[0] + vy * b.FW[1] + vz * b.FW[2], s = F / (z > 1 ? z : 1);
    out.x = b.cx + (vx * b.R[0] + vz * b.R[2]) * s;
    out.y = b.cy - (vx * b.U[0] + vy * b.U[1] + vz * b.U[2]) * s;
    out.s = s; out.z = z;
    return z > 60;
  }
  function under(b, x, y, z, out) {
    var rx = (x - b.cx) / F, ry = (b.cy - y) / F, o = out || [0, 0, 0];
    for (var i = 0; i < 3; i++) o[i] = b.C[i] + z * (b.FW[i] + rx * b.R[i] + ry * b.U[i]);
    return o;
  }
  function lever(st, P) {
    var sa = Math.sin(st.az), ca = Math.cos(st.az), a = P[0] * ca - P[2] * sa, b = P[0] * sa + P[2] * ca;
    return { a: a, b: b, r: Math.hypot(a, b), phi: Math.atan2(a, b) };
  }
  // Sideways the tree turns: what you look at moves with the fingers when it sits in front of the trunk. Near the trunk
  // nothing can follow (it is the axis), so there the turn has a fixed pace, quicker the closer you are.
  function reach(st, lim) { return Math.max(st.d, lim ? RHO - (RHO - RHO_NEAR) * clamp(depthOf(st.D, lim) / 0.35, 0, 1) : RHO); }
  function fly(st, mx, my, lim) {
    var s = F / st.D;
    st.az -= mx / (reach(st, lim) * s);
    st.yc += my / (s * CE);
    return st;
  }
  var _b = {}, _o = { x: 0, y: 0, s: 0, z: 0 };
  function zoomAt(st, f, x, y, W, H, lim, P, turn) {
    var b = basis(st, W, H, _b), A = P || under(b, x, y, st.D), i;
    var z = (A[0] - b.C[0]) * b.FW[0] + (A[1] - b.C[1]) * b.FW[1] + (A[2] - b.C[2]) * b.FW[2];
    if (!(z > 40)) { A = under(b, x, y, st.D); z = st.D; }
    if (turn && f > 1) {
      var lv = lever(st, A), ex = Math.abs(lv.phi) - PHI;
      if (ex > 0 && lv.r > 60) {
        st.az += (lv.phi < 0 ? -1 : 1) * ex * (1 - Math.pow(f, -TURN_K)) * clamp((lv.r - 60) / 200, 0, 1);
        b = basis(st, W, H, _b);                                    // only the axes are used from here on
      }
    }
    var rx = (x - b.cx) / F, ry = (b.cy - y) / F, kk = CE + ry * SE, bA = dot(A, b.HF), z1 = z / f;
    // the camera stays between "as close as it goes" and "the whole tree" while what you hold stays under the fingers
    if (kk > 0.2) {
      var zLo = (lim.dMin * CE - bA) / kk, zHi = (lim.dMax * CE - bA) / kk;
      if (f > 1) z1 = Math.min(z, Math.max(z1, zLo, lim.dMin)); else z1 = Math.max(z, Math.min(z1, zHi));
    }
    var Q = [0, 0, 0];
    for (i = 0; i < 3; i++) Q[i] = A[i] - z1 * (rx * b.R[i] + ry * b.U[i]);   // the point straight ahead at the same depth
    st.D = z1; st.px = dot(Q, b.R); st.yc = Q[1]; st.d = dot(Q, b.HF);
    return clampState(st, lim);
  }
  // Moving the camera sideways and along its own "up" changes no depth, so a point lands exactly where it is sent.
  function shift(st, dx, dy, s) { st.px -= dx / s; st.yc += dy / s * CE; st.d -= dy / s * SE; }
  function keepInView(st, W, H, pts, lim, rect) {
    var b = basis(st, W, H, _b), x0 = rect ? rect[0] : 0.1 * W, x1 = rect ? rect[2] : 0.9 * W, y0 = rect ? rect[1] : 0.16 * H, y1 = rect ? rect[3] : 0.84 * H, near = Math.max(150, 0.3 * st.D + 60);
    var bx = 0, by = 0, bs = 0, bc = Infinity;
    for (var i = 0; i < pts.length; i++) {
      if (!project(b, pts[i], _o) || _o.z < near) continue;
      var dx = _o.x < x0 - 0.5 ? x0 - _o.x : (_o.x > x1 + 0.5 ? x1 - _o.x : 0), dy = _o.y < y0 - 0.5 ? y0 - _o.y : (_o.y > y1 + 0.5 ? y1 - _o.y : 0);
      if (!dx && !dy) return false;
      var c = Math.hypot(dx, dy) / _o.s;
      if (c < bc) { bc = c; bx = dx; by = dy; bs = _o.s; }
    }
    if (!bs) return false;
    shift(st, bx, by, bs);
    if (lim) clampState(st, lim);
    return true;
  }
  function bring(st, W, H, P, rect, lim) {
    var b = basis(st, W, H, _b);
    if (!project(b, P, _o)) return false;
    var dx = _o.x < rect[0] ? rect[0] - _o.x : (_o.x > rect[2] ? rect[2] - _o.x : 0), dy = _o.y < rect[1] ? rect[1] - _o.y : (_o.y > rect[3] ? rect[3] - _o.y : 0);
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) return false;
    shift(st, dx, dy, _o.s);
    if (lim) clampState(st, lim);
    return true;
  }
  function mix(a, b, u, out) {
    out.az = a.az + (b.az - a.az) * u; out.yc = a.yc + (b.yc - a.yc) * u; out.px = a.px + (b.px - a.px) * u; out.d = a.d + (b.d - a.d) * u;
    out.D = Math.exp(Math.log(a.D) + (Math.log(b.D) - Math.log(a.D)) * u);
    return out;
  }
  function turnToward(az, target) {
    var d = (target - az) % (2 * Math.PI);
    if (d > Math.PI) d -= 2 * Math.PI; else if (d < -Math.PI) d += 2 * Math.PI;
    return az + d;
  }
  var api = { F: F, RHO: RHO, EPS: EPS, PHI: PHI, limits: limits, depthOf: depthOf, outOf: outOf, clampState: clampState, basis: basis, project: project, under: under,
    lever: lever, reach: reach, fly: fly, zoomAt: zoomAt, keepInView: keepInView, bring: bring, mix: mix, turnToward: turnToward };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root && root.document) root.StromTreeCam = api;
})(typeof window !== 'undefined' ? window : globalThis);
