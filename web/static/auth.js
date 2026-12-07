/* Strom — the page's credential (docs/PLAN.md AD-1, DESIGN §12.3). Runs in <head>, before every other script.

   The engine puts its page token (uiToken) into <meta name="strom-token"> only when the page was opened with the
   launch key (?k=…, from the Strom app or the link the engine prints in the terminal). This script removes k from
   the address bar with history.replaceState and writes the token back into the meta tag, so app.js and tools.js read
   it as before. In the Strom app's own window it also keeps the token in sessionStorage, which the app's web view
   holds in memory, so it survives a reload. A browser keeps it in memory only: Chrome and the other Chromium
   browsers write a window's sessionStorage to the profile on disk (for session restore), where any program of the
   user could read it; a document reload there needs a fresh launch (⌘R or Ctrl+R refreshes the folder, not the page).
   A page opened without the key and without a stored token gets <html class="no-access">: app.css then shows
   #no-access, which says how to open Strom, instead of the window.

   module.exports for node --test (web/jstest/auth.test.js). */
(function (root) {
  'use strict';
  const KEY = 'strom.uiToken';

  /** The URL (path + query + hash) without the launch key, or null when there is none to remove. */
  function stripKey(href) {
    let u;
    try { u = new URL(href); } catch (e) { return null; }
    if (!u.searchParams.has('k')) return null;
    u.searchParams.delete('k');
    return u.pathname + u.search + u.hash;
  }

  /** Where the token may be kept for a reload: sessionStorage in the Strom app's window, nowhere (null) in a browser. */
  function tokenStore(root) {
    let app = false;
    try { app = !!(root.webkit && root.webkit.messageHandlers && root.webkit.messageHandlers.strom); } catch (e) { app = false; }
    if (!app) return null;
    try { return root.sessionStorage || null; } catch (e) { return null; }
  }

  /** Picks the token: a fresh one from the page wins and is stored; otherwise the stored one. No storage: the page's. */
  function resolve(fromPage, storage) {
    let t = fromPage || '';
    if (!storage) return t;
    try {
      if (t) storage.setItem(KEY, t);
      else t = storage.getItem(KEY) || '';
    } catch (e) { /* storage off: the page token alone */ }
    return t;
  }

  /** Forgets the stored token (the engine was restarted: the token is dead). */
  function forget(storage) {
    try { storage.removeItem(KEY); } catch (e) { /* ignore */ }
  }

  const api = { KEY, stripKey, tokenStore, resolve, forget };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }
  if (!root || !root.document) return;

  const doc = root.document;
  const meta = doc.querySelector('meta[name="strom-token"]');
  const storage = tokenStore(root);
  if (!storage) { try { forget(root.sessionStorage); } catch (e) { /* a token an older Strom kept there */ } }
  const token = resolve(meta ? meta.getAttribute('content') : '', storage);
  if (meta) meta.setAttribute('content', token);
  const clean = stripKey(root.location.href);
  if (clean !== null) {
    try { root.history.replaceState(root.history.state, '', clean); } catch (e) { /* ignore */ }
  }
  if (!token) doc.documentElement.classList.add('no-access');
  root.StromAuth = { token: () => token, has: () => !!token, forget: () => { if (storage) forget(storage); } };
})(typeof window !== 'undefined' ? window : this);
