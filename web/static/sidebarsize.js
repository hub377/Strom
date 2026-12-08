/* Strom — sidebar size: the sidebar follows System Settings › Appearance › Sidebar icon size (Small, Medium,
   Large), as Finder's does (DESIGN §11.2). The engine reads the global default NSTableViewDefaultSizeMode (1 small,
   2 medium, 3 large, missing = medium) with the other Finder settings: GET /api/finder → prefs.sidebarSize, and the
   macOS major version (prefs.macOSMajor), because macOS 26 draws its sidebars larger at the same setting.

   This file maps the size to CSS variables on <html> (--sb-row, --sb-icon, --sb-glyph, --sb-font, …) that app.css,
   glass.css, mind.css and tree/mac.css use with the medium values as fallbacks, and marks <html data-sidebar-size>.
   It runs in <head> (index.html and tree/index.html), so the first paint already has the last size seen (kept in
   localStorage); the page then applies what /api/finder says, on load and whenever the window comes back to the
   front or shows again (app.js re-reads /api/finder then and fires strom:finder when anything changed). Other
   pages of the same origin (the tree frame, other windows) follow through the storage event.
   module.exports for node --test (web/jstest/sidebarsize.test.js). */
(function (root) {
  'use strict';
  const SIZES = ['small', 'medium', 'large'];
  const CACHE = 'strom.sidebarSize';

  // Two tables, by macOS version (`glyph` is the size Strom draws its 16-unit symbol box at: NativeLook.symbolPNG fits
  // a 13.5 pt SF Symbol into 16 pt; `file` is the colour file icon the Classic look shows instead of a symbol):
  //
  // macOS 13–15: Apple Human Interface Guidelines › Sidebars (macOS), default metrics per sidebar size: row height
  // 24 / 28 / 32 pt, icon 16 / 20 / 24 pt, text 11 / 13 / 15 pt (Subhead / Body / Title 3), SF Symbols at medium
  // scale; the symbol inside the icon box at about the text size.
  //
  // macOS 26 and later: Finder's sidebar measured on macOS 27 at Medium: rows 32 pt apart, text still 13 pt, symbols
  // 1.5 times Strom's 1.3.0 ones (the circle of Downloads 18 pt, the page of Documents 19 pt tall), so a 24 pt box.
  // Small and Large are not measured: they keep the HIG's text sizes (11 / 15 pt) and scale row and symbol with the
  // text from the Medium measurement (rows 28 / 36, symbols 20 / 28).
  //
  // Section titles (bold, secondary colour), tree indent and chevrons are Strom's own steps: Apple gives no numbers.
  const METRICS = {
    legacy: {
      small: { row: 24, icon: 16, glyph: 12, file: 14, font: 11, head: 10, headRow: 22, indent: 12, chev: 9, toggle: 14, radius: 6 },
      medium: { row: 28, icon: 20, glyph: 15, file: 16, font: 13, head: 11, headRow: 24, indent: 14, chev: 10, toggle: 16, radius: 8 },
      large: { row: 32, icon: 24, glyph: 18, file: 20, font: 15, head: 12, headRow: 28, indent: 16, chev: 11, toggle: 18, radius: 9 }
    },
    modern: {
      small: { row: 28, icon: 20, glyph: 20, file: 16, font: 11, head: 10, headRow: 24, indent: 14, chev: 9, toggle: 14, radius: 8 },
      medium: { row: 32, icon: 24, glyph: 24, file: 20, font: 13, head: 11, headRow: 28, indent: 16, chev: 10, toggle: 16, radius: 10 },
      large: { row: 36, icon: 28, glyph: 28, file: 24, font: 15, head: 12, headRow: 30, indent: 18, chev: 11, toggle: 18, radius: 11 }
    }
  };
  /** 'legacy' for macOS 13–15, 'modern' for macOS 26 and later and when the version is not known (Strom's Mac look
   *  is the macOS 26 one; a browser off macOS gets the same). */
  const era = (major) => (typeof major === 'number' && major > 0 && major < 26 ? 'legacy' : 'modern');
  const VARS = {
    row: '--sb-row', icon: '--sb-icon', glyph: '--sb-glyph', file: '--sb-file', font: '--sb-font', head: '--sb-head',
    headRow: '--sb-head-row', indent: '--sb-indent', chev: '--sb-chev', toggle: '--sb-toggle', radius: '--sb-radius-item'
  };

  /** 'small' | 'medium' | 'large' from a size name or NSTableViewDefaultSizeMode (1–3); anything else is medium. */
  function normalize(v) {
    if (typeof v === 'string' && SIZES.includes(v.trim().toLowerCase())) return v.trim().toLowerCase();
    const n = typeof v === 'number' ? v : (typeof v === 'string' && /^\s*[123]\s*$/.test(v) ? +v : NaN);
    return n === 1 || n === 2 || n === 3 ? SIZES[n - 1] : 'medium';
  }

  /** The CSS variables for a size on a macOS major version: {'--sb-row': '32px', …}. */
  function vars(size, major) {
    const m = METRICS[era(major)][normalize(size)];
    const out = {};
    for (const k of Object.keys(VARS)) out[VARS[k]] = m[k] + 'px';
    return out;
  }

  /** What the Finder snapshot (GET /api/finder) asks for: {size, major}, or null when it says nothing usable. */
  function fromFinder(snap) {
    if (!snap || typeof snap !== 'object' || snap.available === false) return null;
    const p = snap.prefs;
    if (!p || typeof p.sidebarSize !== 'string' || !SIZES.includes(p.sidebarSize)) return null;
    return { size: p.sidebarSize, major: typeof p.macOSMajor === 'number' ? p.macOSMajor : 0 };
  }

  /** The key of a size on a macOS version: 'medium' (macOS 26+ or unknown) or 'medium legacy' (macOS 13–15). */
  const key = (size, major) => normalize(size) + (era(major) === 'legacy' ? ' legacy' : '');
  /** Back from a key (localStorage) to {size, major}. */
  function parseKey(k) {
    const [size, e] = String(k || '').split(' ');
    return { size: normalize(size), major: e === 'legacy' ? 15 : 0 };
  }

  /** Sets the variables and data-sidebar-size (the size, plus " legacy" before macOS 26) on <html>; does nothing
   *  when that is already applied (no restyle). Returns the key. */
  function apply(doc, size, major) {
    const k = key(size, major);
    const de = doc && doc.documentElement;
    if (!de) return k;
    if (de.getAttribute('data-sidebar-size') === k) return k;
    const v = vars(size, major);
    for (const n of Object.keys(v)) de.style.setProperty(n, v[n]);
    de.setAttribute('data-sidebar-size', k);
    return k;
  }

  const api = { SIZES, METRICS, normalize, era, vars, fromFinder, key, parseKey, apply };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }

  // ---- in the page ---------------------------------------------------------------------------------------------
  const doc = root.document;
  let cached = null;
  try { cached = root.localStorage.getItem(CACHE); } catch (e) { /* no storage */ }
  const first0 = parseKey(cached);
  let current = apply(doc, first0.size, first0.major);

  function set(v, major) {
    const k = key(v, major);
    if (k === current && doc.documentElement.getAttribute('data-sidebar-size') === k) return;
    current = apply(doc, v, major);
    try { root.localStorage.setItem(CACHE, current); } catch (e) { /* no storage */ }
    try { root.dispatchEvent(new root.CustomEvent('strom:sidebar-size', { detail: { size: parseKey(current).size, key: current } })); } catch (e) { /* old engine */ }
  }
  const fromSnap = (snap) => { const s = fromFinder(snap); if (s) set(s.size, s.major); };

  root.StromSidebarSize = Object.assign({}, api, { set, current: () => current });
  root.addEventListener('strom:finder', (e) => fromSnap(e.detail));           // app.js: /api/finder changed
  root.addEventListener('storage', (e) => {
    if (e.key === CACHE && e.newValue) { const p = parseKey(e.newValue); current = apply(doc, p.size, p.major); }
  });
  // first value: as soon as the main page can ask for the Finder settings (the tree frame has no window.strom and
  // follows the main page through the storage event)
  (function first(tries) {
    const s = root.strom;
    if (s && s.finder) { Promise.resolve(s.whenReady).then(() => s.finder()).then(fromSnap, () => {}); return; }
    if (tries > 0 && !/\/tree\//.test(String(root.location && root.location.pathname))) setTimeout(() => first(tries - 1), 100);
  })(100);
})(typeof window !== 'undefined' ? window : globalThis);
