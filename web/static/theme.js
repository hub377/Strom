/* Strom — Appearance: System (follow the Mac, the default), Light or Dark. Settings › General › Appearance,
   stored as the setting `appearance` (/api/settings). window.StromTheme in the page, module.exports for node --test
   (web/jstest/theme.test.js).

   The style sheets keep their dark colours in @media (prefers-color-scheme: dark) blocks, so System needs nothing.
   Light and Dark rewrite those queries to always-false / always-true, which works in any browser; the native app also
   sets the window's NSAppearance (native.js → AppDelegate), so title bar, menus and the web view agree. The tree's
   frame (tree/mac.css) has its own [data-theme] rules; it gets the attribute. */
(function (root) {
  'use strict';
  const ALWAYS = '(min-width: 0px)';
  const NEVER = '(max-width: 0px) and (min-width: 1px)';
  const SCHEME = /\(\s*prefers-color-scheme\s*:\s*(dark|light)\s*\)/gi;
  const MODES = ['system', 'light', 'dark'];
  const ORIGINAL = '__stromMedia';

  const normalize = (m) => (MODES.includes(m) ? m : 'system');

  function mediaFor(text, mode) {
    const m = normalize(mode);
    if (m === 'system') return text;
    return String(text).replace(SCHEME, (_, want) => (want.toLowerCase() === m ? ALWAYS : NEVER));
  }

  function eachMediaRule(rules, fn) {
    if (!rules) return;
    for (let i = 0; i < rules.length; i++) {
      const r = rules[i];
      if (r && r.media && typeof r.media.mediaText === 'string') fn(r);
      if (r && r.cssRules) eachMediaRule(r.cssRules, fn);
    }
  }

  function apply(doc, mode) {
    if (!doc || !doc.documentElement) return;
    const m = normalize(mode);
    const html = doc.documentElement;
    if (m === 'system') html.removeAttribute('data-theme'); else html.setAttribute('data-theme', m);
    const sheets = doc.styleSheets || [];
    for (let i = 0; i < sheets.length; i++) {
      let rules = null;
      try { rules = sheets[i].cssRules; } catch (e) { continue; }   // not ours (cross-origin): leave it
      eachMediaRule(rules, (r) => {
        if (r[ORIGINAL] === undefined) {
          if (!/prefers-color-scheme/i.test(r.media.mediaText)) return;
          r[ORIGINAL] = r.media.mediaText;
        }
        const want = mediaFor(r[ORIGINAL], m);
        if (r.media.mediaText !== want) r.media.mediaText = want;
      });
    }
    if (doc.querySelector) {
      const meta = doc.querySelector('meta[name="color-scheme"]');
      if (meta) meta.setAttribute('content', m === 'system' ? 'light dark' : m);
    }
  }

  const api = { mediaFor, apply, normalize, MODES };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }
  root.StromTheme = api;

  // ---- in the page: follow the setting, live; also the tree's frame (same origin) -----------------------------
  let mode = 'system';
  function frames() { return Array.prototype.slice.call(document.querySelectorAll('iframe')); }
  function applyFrame(f) {
    try {
      const d = f.contentDocument;
      if (!d || !d.documentElement) return;
      if (mode === 'system') d.documentElement.removeAttribute('data-theme'); else d.documentElement.setAttribute('data-theme', mode);
    } catch (e) { /* not ours */ }
  }
  function set(m) {
    m = normalize(m);
    if (m === mode && document.documentElement.getAttribute('data-theme') === (m === 'system' ? null : m)) return;
    mode = m;
    apply(document, mode);
    frames().forEach(applyFrame);
  }
  api.set = set;
  api.current = () => mode;
  window.addEventListener('strom:settings', (e) => set(e.detail && e.detail.appearance));
  document.addEventListener('load', (e) => { if (e.target && e.target.tagName === 'IFRAME') applyFrame(e.target); }, true);
  // first value: as soon as the page has loaded its settings
  (function first(tries) {
    const s = window.strom;
    if (s && s.settings && s.whenReady) { Promise.resolve(s.whenReady).then(() => set(s.settings().appearance)); return; }
    if (tries > 0) setTimeout(() => first(tries - 1), 100);
  })(100);
})(typeof window !== 'undefined' ? window : this);
