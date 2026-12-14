/* Strom — system appearance: the page follows System Settings › Appearance and Accessibility › Display the way a
   native app does (DESIGN §11.3): the accent colour, the highlight colour of selected text, Increase Contrast,
   Reduce Transparency, Differentiate Without Colour, Show Scroll Bars, and whether the window is the active one.

   Where the values come from, most exact first:
     1. the window (Strom.app): AppKit's own colours and accessibility switches, sent at start (window.__stromGlass)
        and on every change (glass.js → StromSystem.native), live;
     2. the engine: the global defaults (AppleAccentColor, AppleHighlightColor, AppleShowScrollBars, …) read with the
        Finder settings, GET /api/finder → prefs.appearance, re-read whenever the window comes back to the front or
        shows again (app.js fires strom:finder when anything changed);
     3. nothing known: macOS as installed (blue, automatic scroll bars).
   Light/Dark itself, Reduce Motion and Increase Contrast also reach the page through its media queries
   (prefers-color-scheme, prefers-reduced-motion, prefers-contrast), which WebKit keeps live.

   This file turns them into colour tokens (CSS variables --sys-*, one set for Light and one for Dark, used by app.css,
   glass.css and tree/mac.css with macOS's blue as fallback) and attributes on <html>. It runs in <head> (index.html
   and tree/index.html), so the first paint already has the last values seen (kept in localStorage); other pages of
   the same origin (the tree frame, other windows) follow through the storage event. The tree frame also takes the
   Appearance setting (Light/Dark/System) from here, so it never flashes in the wrong one.
   window.StromSystem in the page, module.exports for node --test (web/jstest/system.test.js). */
(function (root) {
  'use strict';
  const CACHE = 'strom.system';
  const THEME_CACHE = 'strom.appearance';       // theme.js: system | light | dark

  // controlAccentColor per accent colour in Light and Dark (sRGB, macOS 11 and later; the window sends the exact
  // colour of this Mac when it can). Multicolour means "each app's own accent colour": Strom has none, so blue.
  const ACCENTS = {
    blue: { light: '#007AFF', dark: '#0A84FF' },
    purple: { light: '#953D96', dark: '#A550A7' },
    pink: { light: '#F74F9E', dark: '#F74F9E' },
    red: { light: '#E0383E', dark: '#FF5257' },
    orange: { light: '#F7821B', dark: '#F7821B' },
    yellow: { light: '#FFC726', dark: '#FFC726' },
    green: { light: '#62BA46', dark: '#62BA46' },
    graphite: { light: '#989898', dark: '#8C8C8C' }
  };
  const ACCENT_NAMES = ['multicolor'].concat(Object.keys(ACCENTS));
  const SCROLLBARS = ['automatic', 'scrolling', 'always'];
  // the surfaces text and controls sit on: the content area in Light, the lightest dark surface (a dialog) in Dark
  const SURFACE = { light: '#FFFFFF', dark: '#2C2C2E' };
  const WHITE = '#FFFFFF', BLACK = '#000000';
  const DEFAULTS = {
    dark: false, auto: false, accent: 'multicolor', highlight: '', highlightName: '', scrollBars: 'automatic', scrollClick: 'page',
    wallpaperTinting: true, reduceTransparency: false, increaseContrast: false, reduceMotion: false, differentiateWithoutColor: false
  };

  // ---- colour arithmetic (sRGB, WCAG 2 relative luminance) ---------------------------------------------------
  const isHex = (s) => typeof s === 'string' && /^#[0-9a-fA-F]{6}$/.test(s);
  const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const hex = (c) => '#' + c.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, '0')).join('').toUpperCase();
  const triplet = (h) => rgb(h).join(', ');
  /** a mixed with b: t = 0 gives a, t = 1 gives b. */
  const mix = (a, b, t) => { const x = rgb(a), y = rgb(b); return hex(x.map((v, i) => v + (y[i] - v) * t)); };
  function luminance(h) {
    const [r, g, b] = rgb(h).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  }
  function contrast(a, b) {
    const x = luminance(a), y = luminance(b);
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  }
  /** `color` moved towards `toward` (black or white) in 1 % steps until it has `ratio`:1 against `against`; unchanged
   *  when it already has. */
  function toContrast(color, against, ratio, toward) {
    for (let i = 0; i <= 100; i++) {
      const c = i ? mix(color, toward, i / 100) : color.toUpperCase();
      if (contrast(c, against) >= ratio) return c;
    }
    return toward;
  }

  // ---- settings → tokens -------------------------------------------------------------------------------------
  const bool = (v, d) => (typeof v === 'boolean' ? v : d);
  /** A complete appearance object from whatever /api/finder (or the cache) gave; anything not valid is the default. */
  function normalize(a) {
    const o = Object.assign({}, DEFAULTS);
    if (!a || typeof a !== 'object') return o;
    for (const k of ['dark', 'auto', 'wallpaperTinting', 'reduceTransparency', 'increaseContrast', 'reduceMotion', 'differentiateWithoutColor']) o[k] = bool(a[k], o[k]);
    if (ACCENT_NAMES.includes(a.accent)) o.accent = a.accent;
    if (isHex(a.highlight)) o.highlight = a.highlight.toUpperCase();
    if (typeof a.highlightName === 'string') o.highlightName = a.highlightName.slice(0, 40);
    if (SCROLLBARS.includes(a.scrollBars)) o.scrollBars = a.scrollBars;
    if (a.scrollClick === 'page' || a.scrollClick === 'spot') o.scrollClick = a.scrollClick;
    return o;
  }
  /** What the window sends (NativeChrome.stateJSON), reduced to what is used here; null when it sent nothing usable. */
  function normalizeNative(i) {
    if (!i || typeof i !== 'object') return null;
    const o = {};
    if (isHex(i.accent)) o.accent = i.accent.toUpperCase();
    if (isHex(i.selection)) o.selection = i.selection.toUpperCase();
    if (i.scheme === 'light' || i.scheme === 'dark') o.scheme = i.scheme;
    for (const k of ['reduceTransparency', 'increaseContrast', 'differentiateWithoutColor', 'reduceMotion']) if (typeof i[k] === 'boolean') o[k] = i[k];
    return Object.keys(o).length ? o : null;
  }
  /** The base accent colour of an accent name in a scheme ('light' | 'dark'). */
  const accentBase = (name, scheme) => (ACCENTS[name] || ACCENTS.blue)[scheme === 'dark' ? 'dark' : 'light'];

  /** The tokens of one scheme. base: the accent colour; o.selection: AppKit's selectedContentBackgroundColor when the
   *  window told it; o.highlight: the highlight colour of the setting; o.more: Increase Contrast.
   *    vivid      the accent as the system draws it: focus rings, tints, switches, glyphs in the sidebar
   *    onVivid    text on vivid
   *    accent     the accent as text or a small mark on the window's surfaces (WCAG AA, 4.5:1)
   *    onAccent   text on accent
   *    fill       a filled control with white text: default button, selected rows, the menu highlight (4.5:1)
   *    fillHover  that under the pointer
   *    highlight  the background of selected text */
  function tokens(base, scheme, o) {
    o = o || {};
    const dark = scheme === 'dark';
    const ratio = o.more ? 7 : 4.5;
    const vivid = base.toUpperCase();
    const fill = toContrast(isHex(o.selection) ? o.selection : vivid, WHITE, ratio, BLACK);
    const accent = dark ? toContrast(vivid, SURFACE.dark, ratio, WHITE) : toContrast(vivid, SURFACE.light, ratio, BLACK);
    const onAccent = dark ? mix(accent, BLACK, 0.88) : WHITE;
    const onVivid = contrast(vivid, WHITE) >= 3 ? WHITE : mix(vivid, BLACK, 0.85);
    let highlight;
    if (isHex(o.highlight)) highlight = dark ? mix(o.highlight, BLACK, 0.5) : o.highlight.toUpperCase();
    else highlight = dark ? mix(vivid, '#1E1E1E', 0.55) : mix(vivid, WHITE, 0.7);
    return { vivid, onVivid, accent, onAccent, fill, fillHover: mix(fill, dark ? WHITE : BLACK, 0.12), highlight };
  }

  const TOKEN_VARS = { vivid: 'vivid', onVivid: 'on-vivid', accent: 'accent', onAccent: 'on-accent', fill: 'fill', fillHover: 'fill-hover', highlight: 'hl' };
  const RGB_VARS = { vivid: 'vivid-rgb', accent: 'accent-rgb', onAccent: 'on-accent-rgb', fill: 'fill-rgb' };     // tree/mac.css works with triplets

  /** Every CSS variable for an appearance (and what the window said, for the scheme it said it for):
   *  {'--sys-accent-l': '#0064E1', …, '--sys-accent-d': …}. */
  function vars(appearance, native) {
    const a = normalize(appearance);
    const n = normalizeNative(native) || {};
    const more = a.increaseContrast || n.increaseContrast === true;
    const out = {};
    for (const scheme of ['light', 'dark']) {
      const exact = n.scheme === scheme;       // AppKit resolved its colours for this scheme
      const t = tokens(exact && n.accent ? n.accent : accentBase(a.accent, scheme), scheme,
        { selection: exact ? n.selection : '', highlight: a.highlight, more });
      const s = scheme === 'dark' ? 'd' : 'l';
      for (const k of Object.keys(TOKEN_VARS)) out['--sys-' + TOKEN_VARS[k] + '-' + s] = t[k];
      for (const k of Object.keys(RGB_VARS)) out['--sys-' + RGB_VARS[k] + '-' + s] = triplet(t[k]);
    }
    return out;
  }

  /** The attributes on <html> for an appearance: {name: value | null (absent)}. */
  function attrs(appearance, native) {
    const a = normalize(appearance);
    const n = normalizeNative(native) || {};
    const on = (k) => (n[k] === true || a[k] === true ? '1' : null);
    return {
      'data-accent': a.accent,
      'data-scrollbars': a.scrollBars,
      'data-reduce-transparency': on('reduceTransparency'),
      'data-contrast': on('increaseContrast') ? 'more' : null,
      'data-diff': on('differentiateWithoutColor')
    };
  }

  /** What the Finder snapshot (GET /api/finder) says: the appearance object, or null when it says nothing usable. */
  function fromFinder(snap) {
    if (!snap || typeof snap !== 'object' || snap.available === false) return null;
    const a = snap.prefs && snap.prefs.appearance;
    if (!a || typeof a !== 'object' || !ACCENT_NAMES.includes(a.accent)) return null;
    return normalize(a);
  }

  /** Sets variables and attributes on <html>; returns a key of what is applied ('' without a document). */
  function apply(doc, appearance, native) {
    const de = doc && doc.documentElement;
    if (!de) return '';
    const v = vars(appearance, native), at = attrs(appearance, native);
    const k = JSON.stringify([v, at]);
    if (de.__stromSystem === k) return k;
    for (const n of Object.keys(v)) de.style.setProperty(n, v[n]);
    for (const n of Object.keys(at)) { if (at[n] === null) de.removeAttribute(n); else de.setAttribute(n, at[n]); }
    de.__stromSystem = k;
    return k;
  }

  const api = { ACCENTS, ACCENT_NAMES, SCROLLBARS, SURFACE, DEFAULTS, normalize, normalizeNative, accentBase, tokens, vars, attrs, fromFinder, apply, mix, contrast, luminance, toContrast };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }

  // ---- in the page ---------------------------------------------------------------------------------------------
  const doc = root.document;
  const de = doc.documentElement;
  const inTree = /\/tree\//.test(String(root.location && root.location.pathname));
  // the Mac app, known before the first paint (native.js marks it again later): native scroll bars from the start
  try { if (root.webkit && root.webkit.messageHandlers && root.webkit.messageHandlers.strom) de.classList.add('native-shell'); } catch (e) { /* a browser */ }

  const read = (key) => { try { return root.localStorage.getItem(key); } catch (e) { return null; } };
  const write = (key, v) => { try { root.localStorage.setItem(key, v); } catch (e) { /* no storage */ } };
  const parse = (s) => { try { return JSON.parse(s) || {}; } catch (e) { return {}; } };

  // the scheme the page shows: the Appearance setting when it is Light or Dark, else the Mac's
  const mq = root.matchMedia ? root.matchMedia('(prefers-color-scheme: dark)') : null;
  function scheme() {
    const t = de.getAttribute('data-theme');
    if (t === 'light' || t === 'dark') return t;
    return mq && mq.matches ? 'dark' : 'light';
  }

  const cached = parse(read(CACHE));
  let appearance = normalize(cached.appearance);
  // what the window said: at start before the page's own scripts (the main frame), else the last one seen
  let native = null;
  function setNative(i, keep) {
    const n = normalizeNative(i);
    if (n && !n.scheme && (n.accent || n.selection)) n.scheme = scheme();     // AppKit resolves for the appearance shown
    native = n;
    if (keep !== false) save();
  }
  function save() { write(CACHE, JSON.stringify({ appearance, native })); }
  // Increase Contrast as the browser engine reports it (WebKit: live from the Mac's setting)
  const cmq = root.matchMedia ? root.matchMedia('(prefers-contrast: more)') : null;
  const seen = () => (cmq && cmq.matches ? Object.assign({}, native, { increaseContrast: true }) : native);
  function paint() {
    apply(doc, appearance, seen());
    try { root.dispatchEvent(new root.CustomEvent('strom:system', { detail: { appearance: Object.assign({}, appearance), native } })); } catch (e) { /* old engine */ }
  }

  if (root.__stromGlass) setNative(root.__stromGlass, false); else native = normalizeNative(cached.native);
  // the tree frame: the Appearance setting before its first paint (theme.js sets it again when the frame has loaded)
  if (inTree) { const t = read(THEME_CACHE); if (t === 'light' || t === 'dark') de.setAttribute('data-theme', t); }
  apply(doc, appearance, seen());
  const listen = (q, fn) => { if (q && q.addEventListener) q.addEventListener('change', fn); };
  listen(cmq, () => paint());
  // Light ↔ Dark: what the window said holds for the scheme it said it for; it says it again for the new one
  listen(mq, () => paint());

  /** The engine's values (prefs.appearance of GET /api/finder), or a part of them (tests, screenshots). */
  function set(a) {
    appearance = normalize(Object.assign({}, appearance, a || {}));
    save(); paint();
  }
  /** The window's values (glass.js calls this at start and on every change, in both looks). */
  function fromNative(i) { setNative(i); paint(); }

  // the active window: selections and default buttons lose their colour in a window that is not the key window
  function windowState() {
    let active = true;
    try { active = doc.hasFocus(); } catch (e) { /* keep */ }
    if (inTree) { try { active = root.parent.document.hasFocus(); } catch (e) { /* not ours */ } }
    if (active) de.removeAttribute('data-window'); else de.setAttribute('data-window', 'inactive');
  }
  root.addEventListener('focus', windowState);
  root.addEventListener('blur', () => setTimeout(windowState, 0));      // after the focus has arrived where it goes
  doc.addEventListener('visibilitychange', windowState);
  if (inTree) { try { root.parent.addEventListener('focus', windowState); root.parent.addEventListener('blur', () => setTimeout(windowState, 0)); } catch (e) { /* not ours */ } }

  /** The CSS system colours this browser engine resolves, for checking on a Mac (docs/MAC-CHECKLIST.md › Appearance):
   *  {AccentColor: 'rgb(…)', Highlight: …, '-apple-system-control-accent': …, …}; '' = not supported. */
  function probe() {
    const names = ['AccentColor', 'AccentColorText', 'Highlight', 'HighlightText', 'SelectedItem', 'SelectedItemText', 'ButtonFace', 'Canvas', 'CanvasText',
      '-apple-system-control-accent', '-apple-system-selected-content-background', '-apple-system-unemphasized-selected-content-background',
      '-apple-system-selected-text-background', '-apple-system-label', '-apple-system-secondary-label', '-apple-system-separator', '-webkit-focus-ring-color'];
    const el = doc.createElement('span');
    (doc.body || de).appendChild(el);
    const out = {};
    for (const n of names) { el.style.color = ''; el.style.color = n; out[n] = el.style.color ? root.getComputedStyle(el).color : ''; }
    el.remove();
    out.tokens = vars(appearance, seen());
    out.attributes = attrs(appearance, seen());
    return out;
  }

  root.StromSystem = Object.assign({}, api, { set, native: fromNative, probe, scheme, current: () => ({ appearance: Object.assign({}, appearance), native: native && Object.assign({}, native) }) });
  root.addEventListener('strom:finder', (e) => { const a = fromFinder(e.detail); if (a) set(a); });      // app.js: /api/finder changed
  root.addEventListener('storage', (e) => {
    if (e.key === CACHE && e.newValue) { const c = parse(e.newValue); appearance = normalize(c.appearance); native = normalizeNative(c.native); paint(); }
    if (e.key === THEME_CACHE && inTree) { if (e.newValue === 'light' || e.newValue === 'dark') de.setAttribute('data-theme', e.newValue); else de.removeAttribute('data-theme'); }
  });
  if (doc.readyState === 'loading') doc.addEventListener('DOMContentLoaded', windowState); else windowState();
  // first value: as soon as the main page can ask for the Finder settings (the tree frame has no window.strom and
  // follows the main page through the storage event)
  (function first(tries) {
    const s = root.strom;
    if (s && s.finder) { Promise.resolve(s.whenReady).then(() => s.finder()).then((snap) => { const a = fromFinder(snap); if (a) set(a); }, () => {}); return; }
    if (tries > 0 && !inTree) setTimeout(() => first(tries - 1), 100);
  })(100);
})(typeof window !== 'undefined' ? window : globalThis);
