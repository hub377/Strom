/* Strom — Look: Mac (the native macOS look, DESIGN §22, the default) or Classic (the Windows-style look of 1.1.x).
   Settings › General › Look, stored as the setting `look` (/api/settings). window.StromLook in the page,
   module.exports for node --test (web/jstest/look.test.js).

   Everything the Mac look changes in the page lives in glass.css and glass.js. Classic turns glass.css off (its <link>
   gets media="not all": the sheet stays loaded, so switching back is instant and theme.js's Light/Dark rewrite of
   its rules is kept) and tells glass.js to stand down (drawn icons back, no drag regions, no glass state). The window
   (native.js → AppDelegate → NativeChrome.setLook) installs or removes its own native chrome.

   This file runs in <head>, right after glass.css, so the first paint already has the right look: in the app the
   window's start script sets window.__stromLook from the stored setting; in a browser the last look seen is kept in
   localStorage. The stored setting then wins as soon as the page has loaded its settings. */
(function (root) {
  'use strict';
  const LOOKS = ['mac', 'classic'];
  const CACHE = 'strom.look';

  const normalize = (v) => (LOOKS.includes(v) ? v : 'mac');

  /** Marks <html data-look> and turns glass.css on (Mac) or off (Classic). Returns the look applied. */
  function apply(doc, look) {
    const l = normalize(look);
    if (!doc || !doc.documentElement) return l;
    doc.documentElement.setAttribute('data-look', l);
    const link = doc.querySelector && doc.querySelector('link[href="glass.css"]');
    if (link) {
      if (l === 'mac') { if (link.getAttribute('media') !== null) link.removeAttribute('media'); }
      else if (link.getAttribute('media') !== 'not all') link.setAttribute('media', 'not all');
    }
    return l;
  }

  const api = { LOOKS, normalize, apply };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }

  // ---- in the page ---------------------------------------------------------------------------------------------
  const doc = root.document;
  let cached = null;
  try { cached = root.localStorage.getItem(CACHE); } catch (e) { /* no storage */ }
  let look = apply(doc, root.__stromLook || cached || 'mac');

  function set(v) {
    const l = normalize(v);
    if (l === look && doc.documentElement.getAttribute('data-look') === l) return;
    look = apply(doc, l);
    try { root.localStorage.setItem(CACHE, look); } catch (e) { /* no storage */ }
    if (root.StromGlass && root.StromGlass.setLook) root.StromGlass.setLook(look);
    // the bars changed size: what app.js fits to them (breadcrumb collapse, list columns) is fitted again, as after
    // a window resize; then the window is told (native.js)
    try { root.dispatchEvent(new root.Event('resize')); } catch (e) { /* old engine */ }
    try { root.dispatchEvent(new root.CustomEvent('strom:look', { detail: { look } })); } catch (e) { /* old engine */ }
  }

  root.StromLook = Object.assign({}, api, { set, current: () => look });
  root.addEventListener('strom:settings', (e) => set(e.detail && e.detail.look));      // the stored settings: no key = Mac
  // first value: as soon as the page has loaded its settings (as theme.js)
  (function first(tries) {
    const s = root.strom;
    if (s && s.settings && s.whenReady) { Promise.resolve(s.whenReady).then(() => set(s.settings().look)); return; }
    if (tries > 0) setTimeout(() => first(tries - 1), 100);
  })(100);
})(typeof window !== 'undefined' ? window : this);
