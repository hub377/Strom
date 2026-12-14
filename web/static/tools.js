/* Strom tools module: modal framework, multi-rename, compare/sync, duplicates,
   checksums, actions, command palette, Settings window and keyboard help.
   Contract: DESIGN.md §9.6 / §9.7 / §10.5 / §12 (English UI, Apple HIG settings). Works only through the window.strom hook
   interface (resolved lazily — this file loads before app.js) and only touches
   the DOM inside #modal-root. No inline handlers, everything escaped. */
(function () {
  'use strict';

  // ------------------------------------------------------------------ hooks
  const S = () => window.strom || {};
  function has(name) { return typeof S()[name] === 'function'; }
  function hook(name, fallback, ...args) {
    if (!has(name)) return typeof fallback === 'function' ? fallback(...args) : fallback;
    try { return S()[name](...args); } catch (err) { console.warn('[tools] strom.' + name + ' failed', err); return typeof fallback === 'function' ? fallback(...args) : fallback; }
  }

  function tokenFromMeta() {
    const m = document.querySelector('meta[name="strom-token"]');
    return m ? m.getAttribute('content') || '' : '';
  }
  async function api(method, path, body) {
    if (has('api')) return S().api(method, path, body);
    const opt = { method, headers: { 'X-Strom-Token': hook('token', tokenFromMeta) } };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    const res = await fetch(path, opt);
    let data = null;
    try { data = await res.json(); } catch (_) { data = null; }
    if (!res.ok) {
      const err = new Error((data && data.error) || ('HTTP ' + res.status));
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  }

  const current = () => hook('current', '') || '';
  const otherPane = () => hook('otherPane', null) || null;
  const refreshAll = () => { hook('refresh', null); };
  const isArchivePath = (p) => has('isArchivePath') ? !!hook('isArchivePath', false, p) : /\.[a-z0-9]+!\//i.test(p || '');

  function toast(msg, kind) {
    if (has('toast')) { hook('toast', null, msg, kind || 'info'); return; }
    fallbackToast(msg, kind);
  }
  let toastTimer = 0;
  function fallbackToast(msg, kind) {
    const root = modalRoot();
    if (!root) return;
    let t = root.querySelector('.tl-toast');
    if (!t) { t = h('div', { class: 'tl-toast', role: 'status' }); root.appendChild(t); }
    t.textContent = msg;
    t.className = 'tl-toast show ' + (kind || 'info');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.remove('show'), 3200);
  }

  async function confirmDlg(opts) {
    suspended++;
    try {
      if (has('confirm')) return !!(await S().confirm(opts));
      return window.confirm((opts.title ? opts.title + '\n\n' : '') + (opts.text || ''));
    } catch (err) {
      console.warn('[tools] confirm failed', err);
      return false;
    } finally {
      suspended--;
      // give focus back to the modal if the confirm dialog stole it
      if (active && !active.el.contains(document.activeElement)) focusFirst(active.el);
    }
  }

  // ------------------------------------------------------------------ helpers
  // a mousemove the engine repeats under a resting pointer (after a scroll) is not the user pointing (menuhl.js)
  const realMove = (e) => !(window.StromMenuHL && StromMenuHL.mouse) || StromMenuHL.mouse.moved(e);
  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const k in attrs) {
        const v = attrs[k];
        if (v === undefined || v === null || v === false) continue;
        if (k === 'class') el.className = v;
        else if (k === 'text') el.textContent = window.StromText ? StromText.safe(v) : v;
        else if (k === 'dataset') Object.assign(el.dataset, v);
        else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
        else if (v === true) el.setAttribute(k, '');
        else el.setAttribute(k, String(v));
      }
    }
    for (const kid of kids.flat()) {
      if (kid === null || kid === undefined || kid === false) continue;
      el.appendChild(typeof kid === 'string' || typeof kid === 'number' ? document.createTextNode(window.StromText ? StromText.safe(kid) : String(kid)) : kid);
    }
    return el;
  }
  // Static (trusted, constant) SVG markup only.
  const SVGNS = 'http://www.w3.org/2000/svg';
  const ICONS = {
    close: '<path d="M4 4l8 8M12 4l-8 8"/>',
    rename: '<path d="M7 4.5H3a1.5 1.5 0 0 0-1.5 1.5v4A1.5 1.5 0 0 0 3 11.5h4M11 4.5h2A1.5 1.5 0 0 1 14.5 6v4a1.5 1.5 0 0 1-1.5 1.5h-2M9 2v12M7.5 2h3M7.5 14h3"/>',
    compare: '<path d="M2.5 3.5h4.5v9H2.5zM9 3.5h4.5v9H9z"/><path d="M4.2 6.5h1.2M4.2 9h1.2M10.6 6.5h1.2"/>',
    dup: '<rect x="2" y="2" width="8.5" height="8.5" rx="1.4"/><path d="M5.5 13.5h7a1 1 0 0 0 1-1v-7"/>',
    hash: '<path d="M6.2 2 4.8 14M11.2 2 9.8 14M2.5 5.6h11.2M2.3 10.4h11.2"/>',
    bolt: '<path d="M9 1.8 3.4 9h4.2L7 14.2 12.6 7H8.4z"/>',
    search: '<circle cx="7.2" cy="7.2" r="5"/><path d="M11 11 14.5 14.5"/>',
    folder: '<path d="M1.8 4.2c0-.66.54-1.2 1.2-1.2h3l1.4 1.4H13c.66 0 1.2.54 1.2 1.2v6.2c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2z"/>',
    pin: '<path d="M9.9 2.1 13.9 6.1M11.9 4.1 9.2 6.8l-3.1-.4-1.5 1.5 3.5 3.5 1.5-1.5-.4-3.1M6.3 9.7 2.4 13.6"/>',
    cmd: '<path d="M4.6 6.2 6.6 8l-2 1.8M8.2 10.2h3.2"/><rect x="1.6" y="2.6" width="12.8" height="10.8" rx="1.6"/>',
    copy: '<rect x="5.4" y="5.4" width="8.6" height="8.6" rx="1.3"/><path d="M3.6 10.4h-.3A1.3 1.3 0 0 1 2 9.1V3.3A1.3 1.3 0 0 1 3.3 2h5.8a1.3 1.3 0 0 1 1.3 1.3v.3"/>',
    trash: '<path d="M2.6 4.2h10.8M6.2 4.2V2.9a.9.9 0 0 1 .9-.9h1.8a.9.9 0 0 1 .9.9v1.3M4 4.2l.7 8.7a1.2 1.2 0 0 0 1.2 1.1h4.2a1.2 1.2 0 0 0 1.2-1.1l.7-8.7"/>',
    play: '<path d="M5 3.2v9.6L12.6 8z"/>',
    refresh: '<path d="M13.2 8.6A5.3 5.3 0 1 1 11.6 4M12.2 1.9v2.6H9.6"/>',
    check: '<path d="M3.4 8.4 6.6 11.4 12.6 4.6"/>',
    warn: '<path d="M8 2.2 14.4 13.4H1.6z"/><path d="M8 6.4v3.4M8 11.6v.1"/>',
    image: '<rect x="2" y="3" width="12" height="10" rx="1.5"/><circle cx="10.5" cy="6.3" r="1.1"/><path d="m2.4 11.6 3.6-3.8 3.1 3.2 1.6-1.5 2.9 2.7"/>',
    code: '<path d="M5.6 4.4 2 8l3.6 3.6M10.4 4.4 14 8l-3.6 3.6"/>',
    shortcut: '<rect x="2.2" y="2.2" width="11.6" height="11.6" rx="3.2"/><path d="M6 5.6h4.6M6 8h4.6M6 10.4h2.6"/>',
    git: '<circle cx="4.6" cy="3.8" r="1.5"/><circle cx="4.6" cy="12.2" r="1.5"/><circle cx="11.4" cy="6.2" r="1.5"/><path d="M4.6 5.3v5.4M11.4 7.7c0 2.4-6.8 1.6-6.8 3"/>',
    shield: '<path d="M8 1.8 13.2 3.8v4c0 3.1-2.2 5.4-5.2 6.4-3-1-5.2-3.3-5.2-6.4v-4z"/>',
    tree: '<path d="M3 2.5v10.5M3 5.5h4M3 10.5h4"/><rect x="7.5" y="3.8" width="6" height="3.4" rx=".8"/><rect x="7.5" y="8.8" width="6" height="3.4" rx=".8"/>',
    gear: '<circle cx="8" cy="8" r="2.1"/><path d="M8 1.6v1.6M8 12.8v1.6M14.4 8h-1.6M3.2 8H1.6M12.5 3.5l-1.1 1.1M4.6 11.4l-1.1 1.1M12.5 12.5l-1.1-1.1M4.6 4.6 3.5 3.5"/><circle cx="8" cy="8" r="4.6"/>',
    keyboard: '<rect x="1.4" y="3.6" width="13.2" height="8.8" rx="1.6"/><path d="M4 6.4h.01M6.4 6.4h.01M8.8 6.4h.01M11.2 6.4h.01M4 8.6h.01M11.2 8.6h.01M6.2 8.6h3.6M5.2 10.4h5.6"/>',
    mouse: '<rect x="4.2" y="1.8" width="7.6" height="12.4" rx="3.8"/><path d="M8 1.8v4.4M4.2 6.2h7.6"/>',
    palette: '<rect x="1.8" y="2.6" width="12.4" height="10.8" rx="1.6"/><path d="M1.8 5.6h12.4M4.6 8.4l1.6 1.4-1.6 1.4"/>',
    sun: '<circle cx="8" cy="8" r="3"/><path d="M8 1.4v1.4M8 13.2v1.4M14.6 8h-1.4M2.8 8H1.4M12.7 3.3l-1 1M4.3 11.7l-1 1M12.7 12.7l-1-1M4.3 4.3l-1-1"/>',
    moon: '<path d="M13.4 9.6A5.6 5.6 0 0 1 6.4 2.6a5.6 5.6 0 1 0 7 7z"/>',
    info: '<circle cx="8" cy="8" r="6.2"/><path d="M8 7.2v4M8 4.9v.1"/>',
    sidebar: '<rect x="1.6" y="2.6" width="12.8" height="10.8" rx="1.8"/><path d="M6 2.6v10.8M3.2 5.2h1.2M3.2 7.2h1.2M3.2 9.2h1.2"/>',
    sliders: '<path d="M2 4.4h7.2M12.4 4.4H14M2 11.6h1.6M6.8 11.6H14"/><circle cx="10.8" cy="4.4" r="1.6"/><circle cx="5.2" cy="11.6" r="1.6"/>',
    lock: '<rect x="3" y="7" width="10" height="7.2" rx="1.6"/><path d="M5.2 7V5a2.8 2.8 0 0 1 5.6 0v2M8 9.8v1.6"/>',
    minus: '<path d="M4 8h8"/>',
    cloud: '<path d="M4.6 12.6a3 3 0 0 1-.5-5.95 4 4 0 0 1 7.75-.9 2.95 2.95 0 0 1 .35 5.88c-.15.02-.3.03-.45.03z"/>',
    server: '<rect x="1.8" y="2.6" width="12.4" height="4.8" rx="1.2"/><rect x="1.8" y="8.6" width="12.4" height="4.8" rx="1.2"/><path d="M4.4 5h.01M4.4 11h.01M7 5h4.6M7 11h4.6"/>',
    history: '<path d="M2.6 8a5.4 5.4 0 1 0 1.6-3.8M2.4 2.4v2.4h2.4"/><path d="M8 5.2V8l2 1.4"/>',
    undo: '<path d="M5.2 3.4 2.4 6.2 5.2 9M2.6 6.2h7a3.8 3.8 0 0 1 0 7.6H7"/>',
    tabs: '<rect x="1.8" y="4.4" width="12.4" height="9" rx="1.4"/><path d="M1.8 7h12.4M4 4.4V2.6h4.4v1.8"/>',
    smart: '<path d="M1.8 4.2c0-.66.54-1.2 1.2-1.2h3l1.4 1.4H13c.66 0 1.2.54 1.2 1.2v6.2c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2z"/><circle cx="7.6" cy="8.6" r="1.8"/><path d="M8.9 9.9 10.6 11.6"/>',
    sync: '<path d="M13 6.2A5.2 5.2 0 0 0 3.6 4.4M3 9.8a5.2 5.2 0 0 0 9.4 1.8"/><path d="M3.4 1.8v2.8h2.8M12.6 14.2v-2.8H9.8"/>',
    usage: '<rect x="1.8" y="2.2" width="12.4" height="11.6" rx="1.2"/><path d="M8.6 2.2v11.6M8.6 7.4h5.6M1.8 9.6h6.8M11.4 7.4v6.4"/>',
    up: '<path d="M8 13V3.4M3.8 7.4 8 3.2l4.2 4.2"/>',
    mind: '<circle cx="8" cy="8" r="2.4"/><path d="M8 4.6V2.4M8 13.6v-2.2M4.9 6.2 3 5.1M13 10.9l-1.9-1.1M4.9 9.8 3 10.9M13 5.1l-1.9 1.1"/>',
    inbox: '<path d="M1.8 9.2h3.4l1 1.8h3.6l1-1.8h3.4M3.4 3.2h9.2l1.6 6v3.4c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2V9.2z"/>',
    sparkle: '<path d="M7.2 1.8 8.4 5.6l3.8 1.2-3.8 1.2-1.2 3.8L6 8 2.2 6.8 6 5.6zM12.4 10.2l.6 1.6 1.6.6-1.6.6-.6 1.6-.6-1.6-1.6-.6 1.6-.6z"/>',
    pack: '<path d="M8 1.8 14 4.6v6.8L8 14.2 2 11.4V4.6zM2 4.6l6 2.8 6-2.8M8 7.4v6.8"/>',
    entity: '<path d="M2 2h5.6l6.6 6.6-5.6 5.6L2 7.6z"/><circle cx="5" cy="5" r="1.1"/>',
    cluster: '<circle cx="4.6" cy="8" r="2"/><circle cx="11.4" cy="4.4" r="1.8"/><circle cx="11.4" cy="11.6" r="1.8"/><path d="M6.2 6.6 9.8 5.2M6.4 9.8l3.4 1.2"/>',
    why: '<circle cx="8" cy="8" r="6.2"/><path d="M6.1 6.1a2 2 0 1 1 2.6 1.9c-.4.15-.7.5-.7.95v.65M8 11.3v.1"/>',
    key: '<circle cx="5" cy="10.6" r="2.8"/><path d="M7 8.6 13.6 2M11.2 4.4l1.8 1.8M9.6 6l1.4 1.4"/>',
    agent: '<rect x="2.4" y="4.6" width="11.2" height="8.4" rx="2"/><path d="M8 4.6V2.4M5.6 8.4v.8M10.4 8.4v.8M6 11h4"/>',
    eye: '<path d="M1.6 8s2.4-4.4 6.4-4.4S14.4 8 14.4 8s-2.4 4.4-6.4 4.4S1.6 8 1.6 8z"/><circle cx="8" cy="8" r="1.8"/>',
    download: '<path d="M8 2.4v8M4.6 7.2 8 10.6l3.4-3.4M2.6 13.4h10.8"/>',
    pulse: '<path d="M1.6 8.4h2.8l1.6-4 2.4 8 1.8-5.2.9 1.2h3.3"/>',
    log: '<rect x="2.6" y="1.8" width="10.8" height="12.4" rx="1.4"/><path d="M5.2 5h5.6M5.2 7.6h5.6M5.2 10.2h3.4"/>'
  };
  function icon(name, cls) {
    const svg = document.createElementNS(SVGNS, 'svg');
    svg.setAttribute('viewBox', '0 0 16 16');
    svg.setAttribute('class', 'tl-i' + (cls ? ' ' + cls : ''));
    svg.setAttribute('aria-hidden', 'true');
    svg.innerHTML = ICONS[name] || ICONS.bolt; // constant markup
    return svg;
  }
  function actionIcon(name) {
    const map = { image: 'image', photo: 'image', code: 'code', vscode: 'code', git: 'git', shield: 'shield', quarantine: 'shield', tree: 'tree', terminal: 'cmd', shortcut: 'shortcut', copy: 'copy', folder: 'folder' };
    return icon(map[name] || (ICONS[name] ? name : 'bolt'));
  }
  // core returns an <svg> html string (trusted, from our own app.js)
  function entryIcon(entry) {
    const span = h('span', { class: 'tl-ficon' });
    let html = '';
    if (has('icon')) { try { html = S().icon(entry) || ''; } catch (_) { html = ''; } }
    if (!html && window.StromIcons) { try { html = window.StromIcons.svg(window.StromIcons.forEntry(entry)); } catch (_) { html = ''; } }
    if (html) span.innerHTML = html; else span.appendChild(icon(entry.isDir ? 'folder' : 'copy'));
    return span;
  }

  const basename = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i >= 0 ? s.slice(i + 1) : s; };
  const dirname = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i > 0 ? s.slice(0, i) : (i === 0 ? '/' : ''); };
  const joinPath = (a, b) => (!b ? a : (a.endsWith('/') ? a + b : a + '/' + b));
  const tildify = (p) => {
    const home = S().home && typeof S().home === 'function' ? hook('home', '') : '';
    return home && p.startsWith(home) ? '~' + p.slice(home.length) : p;
  };

  // English UI (DESIGN §12); numbers and dates follow the system locale via Intl.
  const LOCALE = (() => { try { return navigator.language || 'en-US'; } catch (_) { return 'en-US'; } })();
  const PR = (() => { try { return new Intl.PluralRules('en'); } catch (_) { return null; } })();
  function plural(n, one, other) {
    const k = PR ? PR.select(Number(n)) : (Math.abs(n) === 1 ? 'one' : 'other');
    return k === 'one' ? one : (other === undefined ? one + 's' : other);
  }
  let NUMF = null;
  try { NUMF = new Intl.NumberFormat(LOCALE); } catch (_) { NUMF = null; }
  const num = (n) => (NUMF ? NUMF.format(Number(n)) : String(n));
  const count = (n, one, other) => num(n) + ' ' + plural(n, one, other);
  const items = (n) => count(n, 'item');
  const files = (n) => count(n, 'file');
  const quote = (s) => '\u201C' + s + '\u201D';

  function fmtSize(n) {
    if (has('formatSize')) { const r = hook('formatSize', null, n); if (r !== null && r !== undefined) return String(r); }
    if (!n) return '0 bytes';
    if (n < 1000) return count(n, 'byte');
    const u = ['KB', 'MB', 'GB', 'TB'];
    let v = n, i = -1;
    do { v /= 1000; i++; } while (v >= 1000 && i < u.length - 1);
    return v.toLocaleString(LOCALE, { maximumFractionDigits: v < 10 ? 1 : 0 }) + ' ' + u[i];
  }
  let DATEF = null;
  try { DATEF = new Intl.DateTimeFormat(LOCALE, { dateStyle: 'medium', timeStyle: 'short' }); } catch (_) { DATEF = null; }
  function fmtDate(ms) {
    if (!ms) return '';
    if (has('formatDate')) { const r = hook('formatDate', null, ms); if (r) return String(r); }
    const d = new Date(ms);
    return DATEF ? DATEF.format(d) : d.toLocaleString();
  }
  function fmtMs(ms) {
    if (ms < 1000) return num(ms) + ' ms';
    return (ms / 1000).toLocaleString(LOCALE, { maximumFractionDigits: 1 }) + ' s';
  }

  async function copyText(text) {
    try {
      if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return true; }
    } catch (_) { /* fall through */ }
    // Fallback (WebKit without clipboard permission, non-secure contexts). The textarea
    // lives inside the active modal so the focus trap does not steal the selection.
    const prev = document.activeElement;
    const ta = h('textarea', { class: 'tl-offscreen', 'aria-hidden': 'true', readonly: true, tabindex: '-1' });
    ta.value = text;
    ((active && active.el) || modalRoot() || document.body).appendChild(ta);
    let ok = false;
    try {
      ta.focus({ preventScroll: true });
      ta.select();
      ta.setSelectionRange(0, ta.value.length);
      ok = document.execCommand('copy');
    } catch (_) { ok = false; }
    ta.remove();
    if (prev && prev !== document.body && document.contains(prev)) { try { prev.focus({ preventScroll: true }); } catch (_) { /* ignore */ } }
    return ok;
  }

  function normEntry(x) {
    if (!x) return null;
    if (typeof x === 'string') {
      const list = hook('entries', []) || [];
      const found = list.find((e) => e && e.path === x);
      if (found) return found;
      const name = basename(x);
      const dot = name.lastIndexOf('.');
      return { path: x, name, isDir: false, size: 0, mtime: 0, ext: dot > 0 ? name.slice(dot + 1).toLowerCase() : '' };
    }
    if (x.path && !x.name) return Object.assign({}, x, { name: basename(x.path) });
    return x;
  }
  const selection = () => (hook('selection', []) || []).map(normEntry).filter(Boolean);
  const listed = () => (hook('entries', []) || []).map(normEntry).filter(Boolean);
  function targets(opts) {
    if (opts && Array.isArray(opts.entries) && opts.entries.length) return opts.entries.map(normEntry).filter(Boolean);
    const sel = selection();
    return sel.length ? sel : listed();
  }

  function spinner(label) {
    return h('div', { class: 'tl-loading', role: 'status' }, h('span', { class: 'tl-spin', 'aria-hidden': 'true' }), h('span', { text: label || 'Loading…' }));
  }
  function btn(label, opts) {
    opts = opts || {};
    const b = h('button', { type: 'button', class: 'tl-btn' + (opts.primary ? ' primary' : '') + (opts.cls ? ' ' + opts.cls : ''), id: opts.id, title: opts.title, disabled: opts.disabled });
    if (opts.icon) b.appendChild(icon(opts.icon));
    b.appendChild(h('span', { text: label }));
    if (opts.onClick) b.addEventListener('click', opts.onClick);
    return b;
  }
  function field(label, input, extra) {
    return h('label', { class: 'tl-field' + (extra ? ' ' + extra : '') }, h('span', { class: 'tl-label', text: label }), input);
  }
  function check(id, label, checked) {
    const cb = h('input', { type: 'checkbox', id, checked: !!checked });
    return { el: h('label', { class: 'tl-check', for: id }, cb, h('span', { text: label })), input: cb };
  }

  // ------------------------------------------------------------------ modal framework
  let active = null;         // { name, el, backdrop, busy, onClose, prevFocus }
  let suspended = 0;         // > 0 while core's confirm dialog is shown
  const modalRoot = () => document.getElementById('modal-root');
  let seq = 0;

  const FOCUSABLE = 'button:not([disabled]), [href], input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
  function focusables(root) {
    return [...root.querySelectorAll(FOCUSABLE)].filter((el) => el.offsetParent !== null || el === document.activeElement);
  }
  function focusFirst(root) {
    const pref = root.querySelector('[data-autofocus]');
    const target = pref && !pref.disabled ? pref : (focusables(root).find((el) => !el.classList.contains('modal-close')) || root.querySelector('.modal-close') || root);
    try { target.focus({ preventScroll: true }); if (target.select && target.dataset.autofocus === 'select') target.select(); } catch (_) { /* ignore */ }
  }

  function openModal(o) {
    closeModal(true);
    const root = modalRoot();
    if (!root) { console.warn('[tools] #modal-root missing'); return null; }
    const id = 'tl-title-' + (++seq);
    const closeBtn = h('button', { type: 'button', class: 'modal-close', 'aria-label': 'Close', title: 'Close (Esc)' }, icon('close'));
    const titleEl = h('h2', { class: 'modal-title', id, text: o.title || '' });
    const head = h('header', { class: 'modal-head' }, o.icon ? h('span', { class: 'modal-icon' }, icon(o.icon)) : null, titleEl, o.headExtra || null, closeBtn);
    const body = h('div', { class: 'modal-body' });
    const foot = h('footer', { class: 'modal-foot' });
    const el = h('div', { class: 'modal tl-' + (o.size || 'md'), 'data-modal': o.name, role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': id, tabindex: '-1' }, head, body, foot);
    const backdrop = h('div', { class: 'tl-backdrop' + (o.top ? ' top' : '') }, el);
    const ctx = {
      name: o.name, el, backdrop, body, foot, head, titleEl, busy: false, onClose: o.onClose || null,
      prevFocus: document.activeElement,
      setTitle(t) { titleEl.textContent = t; },
      setBusy(b) { ctx.busy = !!b; el.classList.toggle('busy', ctx.busy); closeBtn.disabled = ctx.busy; el.setAttribute('aria-busy', ctx.busy ? 'true' : 'false'); },
      close() { if (active === ctx) closeModal(); }
    };
    closeBtn.addEventListener('click', () => { if (!ctx.busy) closeModal(); });
    let downOnBackdrop = false;
    backdrop.addEventListener('mousedown', (e) => { downOnBackdrop = e.target === backdrop; });
    backdrop.addEventListener('click', (e) => {
      if (e.target === backdrop && downOnBackdrop && !ctx.busy && !suspended) closeModal();
      downOnBackdrop = false;
    });
    // Keep the core's (bubble-phase) global shortcuts away while typing in a modal;
    // core additionally checks StromTools.isOpen().
    backdrop.addEventListener('keydown', (e) => { if (e.key !== 'Escape') e.stopPropagation(); });
    if (o.hideFoot) foot.hidden = true;
    root.appendChild(backdrop);
    root.classList.add('open');
    active = ctx;
    return ctx;
  }

  function reducedMotion() {
    try { return window.matchMedia('(prefers-reduced-motion: reduce)').matches; } catch (_) { return false; }
  }
  // Critically damped spring (Apple: damping 1.0, response ~0.4 s) as a CSS curve: fast start, no overshoot.
  const SPRING = 'cubic-bezier(.22, 1, .36, 1)';

  function closeModal(silent) {
    if (!active) return false;
    const ctx = active;
    active = null;
    try { if (ctx.onClose) ctx.onClose(); } catch (err) { console.warn(err); }
    const root = modalRoot();
    const done = () => {
      ctx.backdrop.remove();
      if (root && !root.querySelector('.tl-backdrop:not(.closing)')) root.classList.remove('open');
    };
    // Exit along the entry path (fade + slight scale), unless another modal replaces this one
    // right away (silent) or the user asked for less motion. Input is never blocked: the closing
    // layer ignores the pointer and a new modal can open on top of it at once.
    if (silent || reducedMotion()) done();
    else {
      ctx.backdrop.classList.add('closing');
      ctx.backdrop.addEventListener('animationend', (e) => { if (e.target === ctx.backdrop) done(); }, { once: false });
      setTimeout(done, 260);   // fallback if animationend never fires (hidden window)
    }
    if (!silent && ctx.prevFocus && document.contains(ctx.prevFocus)) {
      try { ctx.prevFocus.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
    }
    return true;
  }

  // Keyboard: Esc + focus trap. Capture phase so core never sees keys meant for us.
  document.addEventListener('keydown', (e) => {
    if (!active || suspended) return;
    if (e.key === 'Escape') {
      e.preventDefault(); e.stopPropagation();
      if (active.onEscape && active.onEscape()) return;   // e.g. a popup menu inside the dialog
      if (!active.busy) closeModal();
      return;
    }
    if (e.key === 'Tab') {
      const list = focusables(active.el);
      if (!list.length) { e.preventDefault(); return; }
      const first = list[0], last = list[list.length - 1];
      const inside = active.el.contains(document.activeElement);
      if (!inside) { e.preventDefault(); first.focus(); }
      else if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      e.stopPropagation();
      return;
    }
  }, true);
  document.addEventListener('focusin', (e) => {
    if (!active || suspended) return;
    const t = e.target;
    if (active.el.contains(t)) return;
    if (t && t.closest && t.closest('#confirm, .menu, #toast, .tl-toast, .tl-offscreen')) return;
    focusFirst(active.el);
  });

  // ------------------------------------------------------------------ multi-rename
  const MR_DEFAULTS = { mask: '[N]', ext: '[E]', search: '', replace: '', regex: false, matchCase: false, caseMode: 'keep', start: 1, step: 1, digits: 1 };

  function splitName(e) {
    if (e.isDir) return { base: e.name, ext: '' };
    const i = e.name.lastIndexOf('.');
    if (i <= 0 || i === e.name.length - 1) return { base: e.name, ext: '' };
    return { base: e.name.slice(0, i), ext: e.name.slice(i + 1) };
  }
  // TC-style substring spec: "", "2", "2-5", "2-", "-3", "-8-", "-8--5", "2,5", "-8,5" (1-based, negatives from end)
  function substrSpec(str, spec) {
    const chars = Array.from(str);
    const L = chars.length;
    if (!spec) return str;
    const m = /^(-?\d+)(?:(-)(-?\d+)?|,(\d+))?$/.exec(spec);
    if (!m) return null;
    const pos = (v) => { const n = parseInt(v, 10); return n < 0 ? L + n + 1 : n; };
    let s = pos(m[1]), e;
    if (m[4] !== undefined) e = s + parseInt(m[4], 10) - 1;
    else if (m[2]) e = m[3] !== undefined ? pos(m[3]) : L;
    else e = s;
    s = Math.max(1, s); e = Math.min(L, e);
    return e < s ? '' : chars.slice(s - 1, e).join('');
  }
  function applyMask(mask, ctx) {
    return mask.replace(/\[([^\[\]]*)\]|\[(\[)\]|\[(\])\]/g, (all, tok, lb, rb) => {
      if (lb) return '[';
      if (rb) return ']';
      if (tok === undefined) return all;
      const t = tok;
      let m;
      if ((m = /^([NEP])(.*)$/.exec(t))) {
        const src = m[1] === 'N' ? ctx.base : (m[1] === 'E' ? ctx.ext : ctx.parent);
        const r = substrSpec(src, m[2]);
        return r === null ? all : r;
      }
      if (t === 'C') return ctx.counter;
      // metadata tokens (§17.8): missing value → empty; date taken falls back to the modified date
      if (META_TOKENS.has(t)) return metaToken(t, ctx);
      const d = ctx.date;
      if (!d) { if (/^(YMD|Y|M|D|hms|h|m|s)$/.test(t)) return ''; return all; }
      const p = (x) => String(x).padStart(2, '0');
      switch (t) {
        case 'YMD': return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
        case 'Y': return String(d.getFullYear());
        case 'M': return p(d.getMonth() + 1);
        case 'D': return p(d.getDate());
        case 'hms': return `${p(d.getHours())}.${p(d.getMinutes())}.${p(d.getSeconds())}`;
        case 'h': return p(d.getHours());
        case 'm': return p(d.getMinutes());
        case 's': return p(d.getSeconds());
        default: return all;
      }
    });
  }
  const META_TOKENS = new Set(['T', 'TY', 'TM', 'TD', 'Th', 'Tm', 'Ts', 'W', 'H', 'Dur', 'Cam', 'Artist', 'Title', 'Album']);
  const META_RE = /\[(T|TY|TM|TD|Th|Tm|Ts|W|H|Dur|Cam|Artist|Title|Album)\]/;
  function parseTaken(v) {
    if (!v) return null;
    const m = /^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::(\d{2}))?)?/.exec(String(v));
    if (!m) { const d = new Date(v); return isNaN(d) ? null : d; }
    return new Date(+m[1], +m[2] - 1, +m[3], +(m[4] || 0), +(m[5] || 0), +(m[6] || 0));
  }
  // same as rename_mask.go: "/" → "-", NUL removed
  const nameSafe = (v) => String(v === undefined || v === null ? '' : Array.isArray(v) ? v.join(', ') : v).replace(/\//g, '-').replace(/\u0000/g, '').trim();
  function fmtDuration(sec) {
    if (sec === undefined || sec === null || sec === '' || !isFinite(+sec) || +sec <= 0) return '';   // like rename_mask.go: no duration → empty
    const t = Math.round(+sec), p = (x) => String(x).padStart(2, '0');
    const hh = Math.floor(t / 3600), mm = Math.floor((t % 3600) / 60), ss = t % 60;
    return hh ? `${hh}-${p(mm)}-${p(ss)}` : `${p(mm)}-${p(ss)}`;
  }
  function metaToken(t, ctx) {
    const m = ctx.meta || {};
    const p = (x) => String(x).padStart(2, '0');
    if (t.charAt(0) === 'T' && t.length <= 2) {
      const d = parseTaken(m.taken) || ctx.date;
      if (!d) return '';
      switch (t) {
        case 'T': return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
        case 'TY': return String(d.getFullYear());
        case 'TM': return p(d.getMonth() + 1);
        case 'TD': return p(d.getDate());
        case 'Th': return p(d.getHours());
        case 'Tm': return p(d.getMinutes());
        case 'Ts': return p(d.getSeconds());
        default: return '';
      }
    }
    switch (t) {
      case 'W': return m.width > 0 ? String(m.width) : '';
      case 'H': return m.height > 0 ? String(m.height) : '';
      case 'Dur': return fmtDuration(m.duration);
      case 'Cam': return nameSafe(m.camera);
      case 'Artist': return nameSafe(m.artist);
      case 'Title': return nameSafe(m.title);
      case 'Album': return nameSafe(m.album);
      default: return '';
    }
  }
  function titleCase(s) {
    return s.toLocaleLowerCase(LOCALE).replace(/(^|[\s_\-.(\[{])(\p{L})/gu, (m, a, b) => a + b.toLocaleUpperCase(LOCALE));
  }
  function escapeRe(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }
  function utf8Len(s) { return new TextEncoder().encode(s).length; }

  // Pure computation of the preview (exported for tests via StromTools._mr).
  // A folder path the user typed: kept byte for byte (a folder name may end in a space), only a value of spaces
  // alone counts as empty. The engine keeps such paths exactly as sent (QA2-01), so the page must not trim them.
  function typedPath(v) {
    const s = v == null ? '' : String(v);
    return /^\s*$/.test(s) ? '' : s;
  }

  function computeRename(list, o, others) {
    let re = null, reError = '';
    if (o.search) {
      const src = o.regex ? o.search : escapeRe(o.search);
      const fl = 'g' + (o.matchCase ? '' : 'i');
      // Unicode mode first (\p{L}, astral characters); it rejects identity escapes such as
      // \- or \: that users type out of habit, so retry in legacy mode before giving up (QA2-17).
      try { re = new RegExp(src, fl + 'u'); }
      catch (_) {
        try { re = new RegExp(src, fl); }
        catch (err) { reError = String(err.message || err).replace(/^Invalid regular expression: /, ''); re = null; }
      }
    }
    // empty or invalid fields fall back to the defaults (QA2-17: empty start gave 0)
    const numOr = (v, d) => { const t = String(v === undefined || v === null ? '' : v).trim(); if (t === '') return d; const n = Number(t); return Number.isFinite(n) ? n : d; };
    const start = numOr(o.start, 1);
    const step = numOr(o.step, 1);
    const digits = Math.max(1, Math.min(10, parseInt(o.digits, 10) || 1));
    const rows = list.map((e, i) => {
      const { base, ext } = splitName(e);
      const n = start + i * step;
      const counter = (n < 0 ? '-' : '') + String(Math.abs(n)).padStart(digits, '0');
      const ctx = { base, ext, parent: basename(dirname(e.path)), counter, date: e.mtime ? new Date(e.mtime) : null, meta: o.meta ? o.meta.get(e.path) || null : null };
      let nb = applyMask(o.mask === undefined ? '[N]' : o.mask, ctx);
      let ne = applyMask(o.ext === undefined ? '[E]' : o.ext, ctx);
      let name = ne ? nb + '.' + ne : nb;
      if (re && !reError) {
        re.lastIndex = 0;
        name = o.regex ? name.replace(re, o.replace || '') : name.replace(re, () => o.replace || '');
      }
      if (o.caseMode === 'upper') name = name.toLocaleUpperCase(LOCALE);
      else if (o.caseMode === 'lower') name = name.toLocaleLowerCase(LOCALE);
      else if (o.caseMode === 'title') name = titleCase(name);
      name = name.normalize('NFC');
      return { entry: e, old: e.name, name, changed: name !== e.name.normalize('NFC') || name !== e.name, problem: '' };
    });
    // validation
    const counts = new Map();
    // APFS-style case-insensitive comparison; plain toLowerCase (locale-free, ~20x faster: QA2-15)
    const key = (dir, n) => dir + '\u0000' + n.toLowerCase();
    for (const r of rows) {
      const k = key(dirname(r.entry.path), r.name);
      counts.set(k, (counts.get(k) || 0) + 1);
    }
    const participants = new Set(rows.map((r) => r.entry.path));
    const occupied = new Set();
    for (const e of others || []) {
      if (!participants.has(e.path)) occupied.add(key(dirname(e.path), e.name.normalize('NFC')));
    }
    let conflicts = 0, changed = 0;
    for (const r of rows) {
      const n = r.name;
      if (!n.trim()) r.problem = 'Name is empty';
      else if (n.includes('/')) r.problem = 'Name can\'t contain "/"';
      else if (n.includes('\u0000')) r.problem = 'Invalid character';
      else if (n === '.' || n === '..') r.problem = 'Invalid name';
      else if (utf8Len(n) > 255) r.problem = 'Name is too long';
      else if (r.changed && counts.get(key(dirname(r.entry.path), n)) > 1) r.problem = 'Two items would get the same name';
      else if (r.changed && n.toLowerCase() !== r.old.normalize('NFC').toLowerCase() && occupied.has(key(dirname(r.entry.path), n))) r.problem = 'An item with this name already exists';
      if (r.problem && r.changed) conflicts++;
      else if (r.problem && !r.changed) r.problem = '';
      if (r.changed) changed++;
    }
    return { rows, conflicts, changed, reError };
  }

  function openRename(opts) {
    const list = targets(opts).filter((e) => e && e.name);
    const ctx = openModal({ name: 'rename', title: 'Multi-Rename Tool', icon: 'rename', size: 'lg' });
    if (!ctx) return;
    if (!list.length) {
      ctx.body.appendChild(h('div', { class: 'tl-empty', text: 'There are no items to rename in this folder.' }));
      ctx.foot.appendChild(btn('Close', { onClick: () => ctx.close() }));
      return;
    }
    const inArchive = list.some((e) => isArchivePath(e.path));
    const o = Object.assign({}, MR_DEFAULTS);

    const mask = h('input', { id: 'mr-mask', type: 'text', class: 'tl-input mono', value: o.mask, spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const ext = h('input', { id: 'mr-ext', type: 'text', class: 'tl-input mono', value: o.ext, spellcheck: 'false', autocomplete: 'off' });
    const search = h('input', { id: 'mr-search', type: 'text', class: 'tl-input', spellcheck: 'false', autocomplete: 'off', placeholder: 'Text or pattern' });
    const replace = h('input', { id: 'mr-replace', type: 'text', class: 'tl-input', spellcheck: 'false', autocomplete: 'off', placeholder: 'Replacement (regex: $1…)' });
    const regex = check('mr-regex', 'Regular expression', false);
    const mcase = check('mr-matchcase', 'Match case', false);
    const caseSel = h('select', { id: 'mr-case', class: 'tl-select' },
      h('option', { value: 'keep', text: 'Unchanged' }), h('option', { value: 'upper', text: 'UPPERCASE' }),
      h('option', { value: 'lower', text: 'lowercase' }), h('option', { value: 'title', text: 'Title Case' }));
    const startIn = h('input', { id: 'mr-start', type: 'number', class: 'tl-input num', value: o.start, step: '1' });
    const stepIn = h('input', { id: 'mr-step', type: 'number', class: 'tl-input num', value: o.step, step: '1' });
    const digitsIn = h('input', { id: 'mr-digits', type: 'number', class: 'tl-input num', value: o.digits, min: '1', max: '10', step: '1' });
    const reErr = h('div', { class: 'tl-field-error', id: 'mr-regex-error', role: 'alert', hidden: true });

    function tokenBtn(label, title, target, tok) {
      return h('button', {
        type: 'button', class: 'tl-token', title, tabindex: '-1',
        onclick: () => {
          const s = target.selectionStart ?? target.value.length, en = target.selectionEnd ?? s;
          target.value = target.value.slice(0, s) + tok + target.value.slice(en);
          target.focus();
          target.setSelectionRange(s + tok.length, s + tok.length);
          schedule();
        }
      }, label);
    }
    const tokens = h('div', { class: 'tl-tokens' },
      tokenBtn('[N]', 'Name without extension', mask, '[N]'),
      tokenBtn('[N1-3]', 'Characters 1 to 3 of the name (also [N2-], [N-3-], [N2,4])', mask, '[N1-3]'),
      tokenBtn('[C]', 'Counter (start / step / digits)', mask, '[C]'),
      tokenBtn('[YMD]', 'Date modified YYYY-MM-DD (or [Y] [M] [D] separately)', mask, '[YMD]'),
      tokenBtn('[hms]', 'Time modified HH.MM.SS (or [h] [m] [s] separately)', mask, '[hms]'),
      tokenBtn('[P]', 'Name of the enclosing folder', mask, '[P]'),
      tokenBtn('[T]', 'Date taken YYYY-MM-DD, from photo metadata; falls back to the modified date (or [TY] [TM] [TD] [Th] [Tm] [Ts])', mask, '[T]'),
      tokenBtn('[W]x[H]', 'Image or video width × height in pixels', mask, '[W]x[H]'),
      tokenBtn('[Dur]', 'Duration of audio or video (mm-ss, h-mm-ss)', mask, '[Dur]'),
      tokenBtn('[Cam]', 'Camera model (also [Artist] [Title] [Album] for music)', mask, '[Cam]'));
    const extTokens = h('div', { class: 'tl-tokens' }, tokenBtn('[E]', 'Original extension', ext, '[E]'));

    const form = h('div', { class: 'mr-form' },
      h('div', { class: 'mr-col' },
        field('Rename mask', mask), tokens,
        h('div', { class: 'mr-pair' }, field('Extension', ext, 'ext'), extTokens)),
      h('div', { class: 'mr-col' },
        h('div', { class: 'mr-pair' }, field('Find', search), field('Replace with', replace)),
        h('div', { class: 'mr-checks' }, regex.el, mcase.el), reErr),
      h('div', { class: 'mr-col narrow' },
        field('Case', caseSel),
        h('div', { class: 'mr-counter' }, field('Counter start', startIn), field('Step', stepIn), field('Digits', digitsIn))));

    const tbody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
    const table = h('div', { class: 'tl-table mr-table', role: 'table', 'aria-label': 'Rename preview' },
      h('div', { class: 'tl-thead', role: 'row' }, h('span', { role: 'columnheader', text: 'Old name' }), h('span', { class: 'mr-arrow', 'aria-hidden': 'true' }), h('span', { role: 'columnheader', text: 'New name' })),
      tbody);
    ctx.body.append(form, table);
    ctx.body.classList.add('mr-body');

    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const resetBtn = btn('Reset', { cls: 'subtle', title: 'Restore the default options', onClick: () => {
      mask.value = MR_DEFAULTS.mask; ext.value = MR_DEFAULTS.ext; search.value = ''; replace.value = '';
      regex.input.checked = false; mcase.input.checked = false; caseSel.value = 'keep';
      startIn.value = 1; stepIn.value = 1; digitsIn.value = 1; schedule();
    } });
    const applyBtn = btn('Rename', { id: 'mr-apply', primary: true, disabled: true });
    const cancelBtn = btn('Close', { onClick: () => ctx.close() });
    ctx.foot.append(resetBtn, status, h('span', { class: 'tl-grow' }), cancelBtn, applyBtn);

    // Preview is virtualized (QA2-15): only the visible rows exist in the DOM.
    const RH = 26, OVERSCAN = 12;
    const spacer = h('div', { class: 'mr-spacer' });
    tbody.appendChild(spacer);
    tbody.classList.add('mr-virtual');
    const others = listed();
    let last = null;
    let errorMode = false;
    const pool = [];
    function rowEl() {
      const oldEl = h('span', { class: 'mr-old', role: 'cell' });
      const newEl = h('span', { class: 'mr-new', role: 'cell' });
      const row = h('div', { class: 'mr-row', role: 'row' }, oldEl, h('span', { class: 'mr-arrow', 'aria-hidden': 'true', text: '→' }), newEl);
      return { row, oldEl, newEl };
    }
    function paint() {
      if (!last || errorMode) return;
      const n = last.rows.length;
      spacer.style.height = (n * RH) + 'px';
      const top = tbody.scrollTop, hgt = tbody.clientHeight || 400;
      const from = Math.max(0, Math.floor(top / RH) - OVERSCAN);
      const to = Math.min(n, Math.ceil((top + hgt) / RH) + OVERSCAN);
      while (pool.length < to - from) { const el = rowEl(); pool.push(el); spacer.appendChild(el.row); }
      pool.forEach((el, k) => {
        const i = from + k;
        if (i >= to) { el.row.hidden = true; return; }
        const r = last.rows[i];
        el.row.hidden = false;
        el.row.style.transform = 'translateY(' + (i * RH) + 'px)';
        el.row.setAttribute('aria-rowindex', String(i + 2));
        el.row.classList.toggle('alt', i % 2 === 1);
        if (el.oldEl.textContent !== r.old) el.oldEl.textContent = r.old;
        if (el.newEl.textContent !== r.name) el.newEl.textContent = r.name;
        el.row.dataset.path = r.entry.path;
        el.row.classList.toggle('changed', r.changed);
        el.row.classList.toggle('conflict', !!r.problem);
        if (r.problem) el.row.title = r.problem; else el.row.removeAttribute('title');
      });
    }
    let paintRaf = 0;
    tbody.addEventListener('scroll', () => { if (!paintRaf) paintRaf = requestAnimationFrame(() => { paintRaf = 0; paint(); }); }, { passive: true });
    // metadata for [T] [W] [H] [Dur] [Cam]… (§17.8): fetched once per dialog, only when the mask uses it
    let meta = null, metaState = '', metaError = '';   // metaState: '' | 'loading' | 'done' | 'error'
    function wantsMeta() { return META_RE.test(mask.value) || META_RE.test(ext.value); }
    async function loadMeta() {
      if (metaState) return;
      metaState = 'loading';
      const map = new Map();
      try {
        const paths = list.map((e) => e.path);
        for (let i = 0; i < paths.length; i += 2000) {
          const res = await api('POST', '/api/meta', { paths: paths.slice(i, i + 2000) });
          for (const it of (res && res.items) || []) if (it && it.path) map.set(it.path, it);
        }
        metaState = 'done';
      } catch (err) {
        metaState = 'error';
        metaError = err.status === 404 ? 'Metadata isn’t available' : 'Couldn’t read metadata: ' + err.message;
      }
      meta = map;
      if (active === ctx) render();
    }
    function render() {
      raf = 0; timer = 0;
      if (!metaState && wantsMeta() && !inArchive) loadMeta();
      if (errorMode) {
        errorMode = false;
        tbody.textContent = '';
        tbody.appendChild(spacer);
      }
      const opt = {
        mask: mask.value, ext: ext.value, search: search.value, replace: replace.value,
        regex: regex.input.checked, matchCase: mcase.input.checked, caseMode: caseSel.value,
        start: startIn.value, step: stepIn.value, digits: digitsIn.value, meta
      };
      last = computeRename(list, opt, others);
      reErr.hidden = !last.reError;
      reErr.textContent = last.reError ? 'Invalid regular expression: ' + last.reError : '';
      search.classList.toggle('invalid', !!last.reError);
      search.setAttribute('aria-invalid', last.reError ? 'true' : 'false');
      table.setAttribute('aria-rowcount', String(last.rows.length + 1));
      paint();
      const metaWait = metaState === 'loading' && wantsMeta();
      const blocked = !!last.reError || last.conflicts > 0 || last.changed === 0 || inArchive || ctx.busy || metaWait;
      applyBtn.disabled = blocked;
      applyBtn.lastChild.textContent = last.changed ? 'Rename (' + num(last.changed) + ')' : 'Rename';
      let msg = items(list.length) + ' · ' + (last.changed ? num(last.changed) + ' will change' : 'no changes');
      if (last.conflicts) {
        const first = last.rows.find((r) => r.problem && r.changed);
        msg += ' · ' + count(last.conflicts, 'conflict') + (first ? ' (' + first.old + ': ' + first.problem + ')' : '');
      }
      if (metaWait) msg = 'Reading metadata…';
      else if (metaState === 'error' && wantsMeta()) msg += ' · ' + metaError;
      if (inArchive) msg = 'Archives are read-only';
      status.textContent = msg;
      status.classList.toggle('error', !!last.conflicts || !!last.reError || inArchive);
    }
    let raf = 0, timer = 0;
    // small lists update every frame; large ones are debounced so typing stays responsive
    const DEBOUNCE = list.length > 400 ? 80 : 0;
    function schedule() {
      if (DEBOUNCE) { clearTimeout(timer); timer = setTimeout(render, DEBOUNCE); return; }
      if (!raf) raf = requestAnimationFrame(render);
    }
    for (const el of [mask, ext, search, replace, startIn, stepIn, digitsIn]) el.addEventListener('input', schedule);
    for (const el of [regex.input, mcase.input, caseSel]) el.addEventListener('change', schedule);
    for (const el of [mask, ext, search, replace]) {
      el.addEventListener('keydown', (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        if (timer || raf) { clearTimeout(timer); if (raf) cancelAnimationFrame(raf); render(); } // never apply a stale preview
        if (!applyBtn.disabled) applyBtn.click();
      });
    }
    render();

    applyBtn.addEventListener('click', async () => {
      if (!last || applyBtn.disabled) return;
      const changedRows = last.rows.filter((r) => r.changed);
      const payload = changedRows.map((r) => ({ path: r.entry.path, newName: r.name }));
      ctx.setBusy(true); applyBtn.disabled = true;
      status.classList.remove('error');
      status.textContent = 'Renaming ' + items(payload.length) + '…';
      try {
        const res = await api('POST', '/api/batchrename', { items: payload });
        const results = (res && res.results) || [];
        const failed = results.filter((r) => r.error);
        ctx.setBusy(false);
        if (failed.length) {
          showRenameErrors(failed);
          refreshAll();
          return;
        }
        const n = results.length || payload.length;
        ctx.close();
        refreshAll();
        const newPaths = results.map((r) => r.target).filter(Boolean);
        if (newPaths.length && has('select')) setTimeout(() => hook('select', null, newPaths), 120);
        toast('Renamed ' + items(n) + ' (⌘Z to undo)', 'success');
      } catch (err) {
        ctx.setBusy(false);
        const per = err && err.data && Array.isArray(err.data.results) ? err.data.results.filter((r) => r.error) : [];
        if (per.length) { showRenameErrors(per, err.message); return; }
        render();
        status.textContent = 'Rename failed: ' + err.message;
        status.classList.add('error');
      }
    });

    function showRenameErrors(failed, msg) {
      errorMode = true;
      tbody.textContent = '';
      tbody.scrollTop = 0;
      for (const f of failed.slice(0, 500)) {
        tbody.appendChild(h('div', { class: 'mr-row conflict', role: 'row' },
          h('span', { class: 'mr-old', role: 'cell', text: basename(f.source) }),
          h('span', { class: 'mr-arrow', 'aria-hidden': 'true', text: '→' }),
          h('span', { class: 'mr-new', role: 'cell', text: f.error })));
      }
      status.textContent = (msg ? msg + ' — ' : 'Couldn\'t rename ' + items(failed.length) + ' — ') + 'nothing was renamed.';
      status.classList.add('error');
      applyBtn.disabled = true;
    }
  }

  // ------------------------------------------------------------------ compare / sync
  const CMP_STATUS = [
    { id: 'newer-left', glyph: '→', label: 'Newer on left' },
    { id: 'only-left', glyph: '▶', label: 'Only on left' },
    { id: 'newer-right', glyph: '←', label: 'Newer on right' },
    { id: 'only-right', glyph: '◀', label: 'Only on right' },
    { id: 'differ', glyph: '≠', label: 'Different' },
    { id: 'same', glyph: '=', label: 'Identical' }
  ];
  const CMP_BY_ID = Object.fromEntries(CMP_STATUS.map((s) => [s.id, s]));
  function lsGet(k, d) { try { const v = localStorage.getItem(k); return v === null ? d : v; } catch (_) { return d; } }
  function lsSet(k, v) { try { localStorage.setItem(k, v); } catch (_) { /* ignore */ } }

  function openCompare(opts) {
    opts = opts || {};
    const left = opts.left || current();
    const other = opts.right || otherPane();
    const ctx = openModal({ name: 'compare', title: 'Compare & Synchronize Folders', icon: 'compare', size: 'xl' });
    if (!ctx) return;

    const leftBox = h('div', { class: 'cmp-path', title: left }, h('span', { class: 'cmp-side', text: 'Left' }), h('span', { class: 'cmp-path-text', text: tildify(left) }));
    let rightInput = null;
    let right = other || '';
    let rightBox;
    if (other) {
      rightBox = h('div', { class: 'cmp-path', title: other }, h('span', { class: 'cmp-side', text: 'Right' }), h('span', { class: 'cmp-path-text', text: tildify(other) }));
    } else {
      rightInput = h('input', { id: 'cmp-right', type: 'text', class: 'tl-input mono', spellcheck: 'false', autocomplete: 'off', placeholder: 'Path of the right folder, e.g. ~/Backup', value: lsGet('strom.cmp.right', ''), 'data-autofocus': 'select', 'aria-label': 'Right folder' });
      rightBox = h('div', { class: 'cmp-path edit' }, h('span', { class: 'cmp-side', text: 'Right' }), rightInput);
    }
    const content = check('cmp-content', 'Compare contents (SHA-256)', false);
    const recursive = check('cmp-recursive', 'Include subfolders', true);
    const runBtn = btn('Compare', { id: 'cmp-run', primary: !!rightInput, icon: 'refresh' });
    if (!rightInput) runBtn.dataset.autofocus = '1';
    const bar = h('div', { class: 'cmp-bar' }, leftBox, h('span', { class: 'cmp-vs', 'aria-hidden': 'true', text: '⇄' }), rightBox);
    const opts2 = h('div', { class: 'cmp-opts' }, content.el, recursive.el, h('span', { class: 'tl-grow' }), runBtn);

    const filters = h('div', { class: 'cmp-filters', role: 'group', 'aria-label': 'Filter' });
    const shown = new Set(CMP_STATUS.map((s) => s.id));
    const chipEls = {};
    for (const s of CMP_STATUS) {
      const cnt = h('span', { class: 'cnt', text: '0' });
      const chip = h('button', { type: 'button', class: 'cmp-filter on', 'data-status': s.id, 'aria-pressed': 'true', title: s.label },
        h('span', { class: 'cmp-glyph st-' + s.id, text: s.glyph }), h('span', { text: s.label }), cnt);
      chip.addEventListener('click', () => {
        if (shown.has(s.id)) shown.delete(s.id); else shown.add(s.id);
        chip.classList.toggle('on', shown.has(s.id));
        chip.setAttribute('aria-pressed', shown.has(s.id) ? 'true' : 'false');
        applyFilter();
      });
      chipEls[s.id] = { chip, cnt };
      filters.appendChild(chip);
    }
    const allCb = h('input', { type: 'checkbox', class: 'cmp-all', 'aria-label': 'Select all shown' });
    const thead = h('div', { class: 'tl-thead cmp-grid', role: 'row' },
      h('span', { class: 'c-cb' }, allCb), h('span', { text: 'Name' }),
      h('span', { class: 'c-num', text: 'Size' }), h('span', { text: 'Date Modified' }),
      h('span', { class: 'c-st', text: '' }),
      h('span', { text: 'Date Modified' }), h('span', { class: 'c-num', text: 'Size' }));
    const tbody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
    const table = h('div', { class: 'tl-table cmp-table', role: 'table', 'aria-label': 'Comparison result' }, thead, tbody);
    const placeholder = h('div', { class: 'tl-empty' }, rightInput ? 'Only one pane is open — enter the right folder and click Compare.' : 'Comparing…');
    ctx.body.classList.add('cmp-body');
    ctx.body.append(bar, opts2, filters, table);
    tbody.appendChild(placeholder);

    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const progress = h('progress', { class: 'tl-progress', max: '1', value: '0', hidden: true });
    const copyLeft = btn('Copy to Left', { id: 'cmp-copy-left', icon: 'copy', disabled: true, title: 'Copy the checked items from the right folder to the left one' });
    const copyRight = btn('Copy to Right', { id: 'cmp-copy-right', icon: 'copy', primary: true, disabled: true, title: 'Copy the checked items from the left folder to the right one' });
    const syncBtn = btn('Synchronize…', { id: 'cmp-sync', icon: 'sync', title: 'Make the folders equal: mirror, update or two-way synchronization' });
    const backBtn = btn('Back to Comparison', { id: 'sync-back', cls: 'subtle' });
    const syncRun = btn('Synchronize', { id: 'sync-run', primary: true, icon: 'sync', disabled: true });
    backBtn.hidden = true; syncRun.hidden = true;
    ctx.foot.append(syncBtn, backBtn, status, progress, h('span', { class: 'tl-grow' }), copyLeft, copyRight, syncRun, btn('Close', { onClick: () => ctx.close() }));

    let data = [];          // [{item, row, cb}]
    let lastRight = right;

    function sizeTxt(e) { return !e ? '' : (e.isDir ? 'Folder' : fmtSize(e.size)); }
    function render(res) {
      tbody.textContent = '';
      data = [];
      const itemsArr = (res && res.items) || [];
      const counts = Object.fromEntries(CMP_STATUS.map((s) => [s.id, 0]));
      const frag = document.createDocumentFragment();
      for (const it of itemsArr) {
        counts[it.status] = (counts[it.status] || 0) + 1;
        const e = it.left || it.right || {};
        const st = CMP_BY_ID[it.status] || { glyph: '?', label: it.status };
        const defaultOn = it.status === 'newer-left' || it.status === 'only-left' || it.status === 'newer-right' || it.status === 'only-right';
        const cb = h('input', { type: 'checkbox', checked: defaultOn, 'aria-label': 'Select ' + it.rel, disabled: it.status === 'same' });
        const dir = dirname(it.rel);
        const nameCell = h('span', { class: 'c-name', title: it.rel }, entryIcon(e), h('span', { class: 'nm', text: basename(it.rel) }), dir && dir !== '.' ? h('span', { class: 'sub', text: dir }) : null);
        const row = h('div', { class: 'cmp-row cmp-grid', role: 'row', 'data-status': it.status, 'data-rel': it.rel },
          h('span', { class: 'c-cb' }, cb), nameCell,
          h('span', { class: 'c-num' + (it.left ? '' : ' none'), text: it.left ? sizeTxt(it.left) : '—' }),
          h('span', { class: 'c-date' + (it.status === 'newer-left' ? ' newer' : ''), text: it.left ? fmtDate(it.left.mtime) : '' }),
          h('span', { class: 'c-st cmp-glyph st-' + it.status, title: st.label, 'aria-label': st.label, text: st.glyph }),
          h('span', { class: 'c-date' + (it.status === 'newer-right' ? ' newer' : ''), text: it.right ? fmtDate(it.right.mtime) : '' }),
          h('span', { class: 'c-num' + (it.right ? '' : ' none'), text: it.right ? sizeTxt(it.right) : '—' }));
        row.addEventListener('click', (ev) => {
          if (ev.target === cb || cb.disabled) return;
          cb.checked = !cb.checked; updateButtons();
        });
        cb.addEventListener('change', updateButtons);
        data.push({ item: it, row, cb });
        frag.appendChild(row);
      }
      tbody.appendChild(frag);
      for (const s of CMP_STATUS) chipEls[s.id].cnt.textContent = num(counts[s.id] || 0);
      if (!itemsArr.length) tbody.appendChild(h('div', { class: 'tl-empty' }, 'Both folders are empty.'));
      const diff = itemsArr.length - (counts.same || 0);
      let msg = itemsArr.length ? (diff ? count(diff, 'difference') + ' in ' + items(itemsArr.length) : 'The folders are identical (' + items(itemsArr.length) + ')') : '';
      if (res && res.truncated) msg += ' · results truncated';
      if (res && res.skippedCloud > 0) msg += (msg ? ' · ' : '') + (res.skippedNote || `skipped: ${res.skippedCloud} cloud-only ${res.skippedCloud === 1 ? 'file' : 'files'} (not downloaded)`);
      status.textContent = msg;
      status.classList.remove('error');
      applyFilter();
    }
    function applyFilter() {
      let visible = 0;
      for (const d of data) {
        const on = shown.has(d.item.status);
        d.row.hidden = !on;
        if (on) visible++;
      }
      let note = tbody.querySelector('.tl-empty.filtered');
      if (data.length && !visible) { if (!note) tbody.appendChild(h('div', { class: 'tl-empty filtered' }, 'No items match the filter.')); }
      else if (note) note.remove();
      updateButtons();
    }
    // Direction-filtered like Total Commander (QA2-03): "Copy to Right" takes only rows whose
    // arrow points right (newer/only on the left) plus "different" rows the user ticked; the
    // mirror for "Copy to Left". A newer file on the target side is never overwritten.
    const TO = {
      right: { auto: ['newer-left', 'only-left'], src: 'left', dst: 'right' },
      left: { auto: ['newer-right', 'only-right'], src: 'right', dst: 'left' }
    };
    function eligible(d, dir) {
      const t = TO[dir];
      return !!d.item[t.src] && (t.auto.includes(d.item.status) || d.item.status === 'differ');
    }
    function picked(dir) {
      return data.filter((d) => d.cb.checked && !d.row.hidden && d.item.status !== 'same' && (!dir || eligible(d, dir)));
    }
    function updateButtons() {
      const vis = data.filter((d) => !d.row.hidden && !d.cb.disabled);
      allCb.checked = vis.length > 0 && vis.every((d) => d.cb.checked);
      allCb.indeterminate = !allCb.checked && vis.some((d) => d.cb.checked);
      const toRight = picked('right').length;
      const toLeft = picked('left').length;
      copyRight.disabled = ctx.busy || !toRight || isArchivePath(right);
      copyLeft.disabled = ctx.busy || !toLeft || isArchivePath(left);
      copyRight.lastChild.textContent = 'Copy to Right' + (toRight ? ' (' + num(toRight) + ')' : '');
      copyLeft.lastChild.textContent = 'Copy to Left' + (toLeft ? ' (' + num(toLeft) + ')' : '');
      for (const d of data) d.row.classList.toggle('picked', d.cb.checked);
    }
    allCb.addEventListener('change', () => {
      for (const d of data) if (!d.row.hidden && !d.cb.disabled) d.cb.checked = allCb.checked;
      updateButtons();
    });

    async function run() {
      if (rightInput) {
        right = rightInput.value.trim();
        if (!right) { status.textContent = 'Enter the right folder.'; status.classList.add('error'); rightInput.focus(); return; }
        lsSet('strom.cmp.right', right);
      }
      lastRight = right;
      ctx.setBusy(true); runBtn.disabled = true; copyLeft.disabled = copyRight.disabled = true;
      tbody.textContent = '';
      tbody.appendChild(spinner(content.input.checked ? 'Comparing, including file contents…' : 'Comparing…'));
      status.textContent = '';
      try {
        const res = await api('POST', '/api/compare', { left, right, recursive: recursive.input.checked, content: content.input.checked, hidden: false });
        ctx.setBusy(false);
        render(res);
      } catch (err) {
        ctx.setBusy(false);
        tbody.textContent = '';
        tbody.appendChild(h('div', { class: 'tl-empty error' }, 'Comparison failed: ' + err.message));
        status.textContent = '';
      } finally {
        runBtn.disabled = false;
      }
    }
    runBtn.addEventListener('click', run);
    if (rightInput) rightInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); run(); } });

    // Jobs API (§10.2): one job per destination folder, conflict "replace" = old version to
    // the Trash + a single undo entry per job that also puts the old version back.
    let jobsAvail = null;
    async function hasJobs() {
      if (jobsAvail === null) {
        try { await api('GET', '/api/jobs'); jobsAvail = true; } catch (_) { jobsAvail = false; }
      }
      return jobsAvail;
    }
    const JOB_END = ['done', 'failed', 'cancelled'];
    async function runJob(body, onProgress) {
      const r = await api('POST', '/api/jobs', body);
      const id = r && r.id;
      if (!id) throw new Error('The copy job could not be started');
      if (r.job && JOB_END.includes(r.job.state)) return r.job;
      // progress also arrives over SSE for the core's jobs panel; polling keeps tools independent
      for (;;) {
        await new Promise((res) => setTimeout(res, 250));
        let j;
        try { j = await api('GET', '/api/jobs/' + encodeURIComponent(id)); } catch (err) { if (err.status === 404) throw err; continue; }
        if (onProgress) onProgress(j);
        if (j && JOB_END.includes(j.state)) return j;
      }
    }

    async function sync(dir) {
      const t = TO[dir];
      const srcRoot = dir === 'right' ? left : lastRight;
      const dstRoot = dir === 'right' ? lastRight : left;
      const sideKey = t.src, dstKey = t.dst;
      let list = picked(dir).map((d) => d.item);
      // a selected folder is copied recursively -> skip its selected descendants
      const dirs = list.filter((it) => it[sideKey].isDir && !it[dstKey]).map((it) => it.rel + '/');
      list = list.filter((it) => !dirs.some((p) => it.rel.startsWith(p)));
      if (!list.length) return;
      const overwrite = list.filter((it) => it[dstKey]);
      const differ = overwrite.filter((it) => it.status === 'differ');
      const total = list.length;
      const where = dir === 'right' ? 'to the right' : 'to the left';
      const side = dir === 'right' ? 'right' : 'left';
      let text = 'Copy ' + items(total) + ' ' + where + ' into ' + quote(tildify(dstRoot)) + '?';
      if (overwrite.length) {
        const names = overwrite.slice(0, 8).map((it) => '• ' + it.rel);
        if (overwrite.length > 8) names.push('… and ' + num(overwrite.length - 8) + ' more');
        text += '\n\n' + plural(overwrite.length, 'This item on the ' + side + ' will be replaced:', 'These ' + num(overwrite.length) + ' items on the ' + side + ' will be replaced:') + '\n' + names.join('\n') +
          '\n\nThe current versions will be moved to the Trash.';
        if (differ.length) text += ' ' + plural(differ.length, '1 of them differs in content but isn\'t older — make sure you want the ' + sideKey + ' version.', num(differ.length) + ' of them differ in content but aren\'t older — make sure you want the ' + sideKey + ' versions.');
      }
      const ok = await confirmDlg({ title: 'Synchronize Folders', text, okLabel: overwrite.length ? 'Copy and Replace' : 'Copy' });
      if (!ok) return;

      // group by destination folder (relative subfolder preserved). In recursive mode
      // every parent of a listed item exists on both sides (compare only recurses into
      // folders present on both), so no mkdir is needed.
      const groups = new Map();
      for (const it of list) {
        const sub = dirname(it.rel);
        const dest = sub && sub !== '.' && sub !== '/' ? joinPath(dstRoot, sub) : dstRoot;
        if (!groups.has(dest)) groups.set(dest, []);
        groups.get(dest).push(it);
      }
      ctx.setBusy(true); updateButtons(); runBtn.disabled = true;
      progress.hidden = false; progress.max = total; progress.value = 0;
      let done = 0;
      const errors = [];
      const useJobs = await hasJobs();
      let undoable = false;
      try {
        if (useJobs) {
          for (const [dest, arr] of groups) {
            status.textContent = 'Copying ' + num(done + 1) + ' of ' + num(total) + '…';
            try {
              const j = await runJob({ kind: 'copy', sources: arr.map((it) => it[sideKey].path), dest, conflict: 'replace' }, (jj) => {
                const k = jj && jj.done && jj.total && jj.total.items ? Math.min(arr.length, Math.round(arr.length * jj.done.items / jj.total.items)) : 0;
                progress.value = done + k;
              });
              if (j.state !== 'done') errors.push(dest + ': ' + (j.error || j.state));
              for (const r of j.results || []) if (r.error) errors.push(basename(r.source) + ': ' + r.error);
            } catch (err) {
              errors.push(dest + ': ' + err.message);
            }
            done += arr.length;
            progress.value = done;
          }
          undoable = groups.size === 1; // one job = one undo entry
        } else {
          if (overwrite.length) {
            status.textContent = 'Moving replaced items to the Trash…';
            const res = await api('POST', '/api/trash', { paths: overwrite.map((it) => it[dstKey].path) });
            const bad = new Set(((res && res.results) || []).filter((r) => r.error).map((r) => r.source));
            if (bad.size) {
              for (const it of overwrite) if (bad.has(it[dstKey].path)) errors.push(it.rel + ': can\'t be replaced');
              for (const [k, arr] of groups) groups.set(k, arr.filter((it) => !(it[dstKey] && bad.has(it[dstKey].path))));
            }
          }
          for (const [dest, arr] of groups) {
            if (!arr.length) continue;
            status.textContent = 'Copying ' + num(done + 1) + ' of ' + num(total) + '…';
            try {
              const res = await api('POST', '/api/copy', { sources: arr.map((it) => it[sideKey].path), dest });
              for (const r of (res && res.results) || []) if (r.error) errors.push(basename(r.source) + ': ' + r.error);
            } catch (err) {
              errors.push(dest + ': ' + err.message);
            }
            done += arr.length;
            progress.value = done;
          }
          undoable = !overwrite.length && groups.size === 1;
        }
      } catch (err) {
        errors.push(err.message);
      }
      progress.hidden = true;
      ctx.setBusy(false);
      refreshAll();
      if (errors.length) {
        toast('Copying finished with ' + count(errors.length, 'error'), 'error');
        await run();
        status.textContent = 'Errors: ' + errors.slice(0, 3).join(' · ') + (errors.length > 3 ? ' …' : '');
        status.classList.add('error');
      } else {
        // only promise ⌘Z when a single undo step really restores everything
        toast('Copied ' + items(total) + ' ' + where + (undoable ? ' (⌘Z to undo)' : (overwrite.length ? ' — replaced versions are in the Trash' : '')), 'success');
        await run();
      }
    }
    copyRight.addEventListener('click', () => sync('right'));
    copyLeft.addEventListener('click', () => sync('left'));

    // ---- Synchronize (§17.6): plan → checked rows → one background job (deletions go to the Trash)
    const SYNC_OPS = {
      'copy-right': { glyph: '→', label: 'Copy to right' }, 'copy-left': { glyph: '←', label: 'Copy to left' },
      'delete-right': { glyph: '✕', label: 'Delete on right (to Trash)' }, 'delete-left': { glyph: '✕', label: 'Delete on left (to Trash)' },
      conflict: { glyph: '!', label: 'Conflict — changed on both sides' }, skip: { glyph: '–', label: 'Skipped' }
    };
    const SYNC_MODES = [['mirror', 'Mirror — make the right folder equal to the left'], ['update', 'Update — copy new and newer items to the right'], ['two-way', 'Two-way — newer items win on both sides']];
    const modeSel = h('select', { id: 'sync-mode', class: 'tl-select', 'aria-label': 'Synchronization mode' }, SYNC_MODES.map(([v, t]) => h('option', { value: v, text: t, selected: v === lsGet('strom.sync.mode', 'mirror') })));
    const delCb = check('sync-delete', 'Delete items that exist only on the right (to Trash)', lsGet('strom.sync.delete', '') === '1');
    const planBtn = btn('Refresh Plan', { id: 'sync-plan', cls: 'sm', icon: 'refresh' });
    const syncAll = h('input', { type: 'checkbox', class: 'sync-all', 'aria-label': 'Select all' });
    const syncHead = h('div', { class: 'tl-thead sync-grid', role: 'row' },
      h('span', { class: 'c-cb' }, syncAll), h('span', { role: 'columnheader', text: 'Name' }), h('span', { role: 'columnheader', class: 'c-op', text: 'Action' }),
      h('span', { role: 'columnheader', text: 'Reason' }), h('span', { role: 'columnheader', class: 'c-num', text: 'Size' }));
    const syncBody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
    const syncTable = h('div', { class: 'tl-table sync-table', role: 'table', 'aria-label': 'Synchronization plan' }, syncHead, syncBody);
    const syncSummary = h('div', { class: 'sync-summary', role: 'status', 'aria-live': 'polite' });
    const syncPane = h('div', { class: 'sync-pane', hidden: true },
      h('div', { class: 'sync-opts' }, field('Mode', modeSel, 'sync-mode-field'), delCb.el, h('span', { class: 'tl-grow' }), planBtn),
      syncSummary, syncTable);
    ctx.body.appendChild(syncPane);
    let syncRows = [];   // [{item, row, cb}]
    let syncing = false, planSeq = 0;
    function syncView(on) {
      syncing = on;
      for (const n of [opts2, filters, table]) n.hidden = on;
      syncPane.hidden = !on;
      copyLeft.hidden = copyRight.hidden = on;
      syncBtn.hidden = on; backBtn.hidden = !on; syncRun.hidden = !on;
      ctx.setTitle(on ? 'Synchronize Folders' : 'Compare & Synchronize Folders');
      status.textContent = ''; status.classList.remove('error');
      if (on) { plan(); setTimeout(() => modeSel.focus(), 0); }
      else { updateButtons(); runBtn.focus(); }
    }
    function updDelete() { delCb.input.disabled = modeSel.value !== 'mirror'; delCb.el.classList.toggle('disabled', delCb.input.disabled); }
    async function plan() {
      if (rightInput) {
        right = rightInput.value.trim();
        if (!right) { syncView(false); status.textContent = 'Enter the right folder first.'; status.classList.add('error'); rightInput.focus(); return; }
        lsSet('strom.cmp.right', right);
      }
      lastRight = right;
      const seq = ++planSeq;
      updDelete();
      syncBody.textContent = '';
      syncBody.appendChild(spinner('Planning…'));
      syncSummary.textContent = '';
      syncRun.disabled = true;
      try {
        const res = await api('POST', '/api/sync/plan', { left, right, mode: modeSel.value, recursive: recursive.input.checked, hidden: false, content: content.input.checked, deleteExtra: modeSel.value === 'mirror' && delCb.input.checked });
        if (seq !== planSeq || active !== ctx) return;
        renderPlan(res || {});
      } catch (err) {
        if (seq !== planSeq) return;
        syncBody.textContent = '';
        syncBody.appendChild(h('div', { class: 'tl-empty error', text: 'Couldn’t plan the synchronization: ' + err.message }));
      }
    }
    function renderPlan(res) {
      syncBody.textContent = '';
      syncRows = [];
      const list = (res.items || []);
      const frag = document.createDocumentFragment();
      for (const it of list) {
        const op = SYNC_OPS[it.op] || { glyph: '?', label: it.op };
        const actionable = /^(copy|delete)-/.test(it.op);
        const e = it.left || it.right || {};
        const cb = h('input', { type: 'checkbox', checked: actionable, disabled: !actionable, 'aria-label': op.label + ': ' + it.rel });
        const dir = dirname(it.rel);
        const row = h('div', { class: 'sync-row sync-grid op-' + it.op, role: 'row', 'aria-selected': actionable ? 'true' : 'false', 'data-rel': it.rel, 'data-op': it.op },
          h('span', { class: 'c-cb', role: 'cell' }, cb),
          h('span', { class: 'c-name', role: 'cell', title: it.rel }, entryIcon(e), h('span', { class: 'nm', text: basename(it.rel) }), dir && dir !== '.' ? h('span', { class: 'sub', text: dir }) : null),
          h('span', { class: 'c-op', role: 'cell', title: op.label }, h('span', { class: 'sync-glyph', 'aria-hidden': 'true', text: op.glyph }), h('span', { class: 'sync-op-label', text: op.label })),
          h('span', { class: 'c-reason', role: 'cell', text: it.reason || '' }),
          h('span', { class: 'c-num', role: 'cell', text: it.size ? fmtSize(it.size) : '' }));
        row.addEventListener('click', (ev) => { if (ev.target === cb || cb.disabled) return; cb.checked = !cb.checked; updSync(); });
        cb.addEventListener('change', updSync);
        syncRows.push({ item: it, row, cb });
        frag.appendChild(row);
      }
      syncBody.appendChild(frag);
      if (!list.length) syncBody.appendChild(h('div', { class: 'tl-empty ok' }, icon('check'), h('span', { text: 'The folders are already in sync.' })));
      const sm = res.summary || {};
      const parts = [];
      if (sm.copy) parts.push(num(sm.copy) + ' to copy' + (sm.bytes ? ' (' + fmtSize(sm.bytes) + ')' : ''));
      if (sm.delete) parts.push(num(sm.delete) + ' to delete (moved to the Trash)');
      if (sm.conflicts) parts.push(count(sm.conflicts, 'conflict') + ' — resolve in the comparison');
      if (res.truncated) parts.push('plan truncated');
      syncSummary.textContent = parts.join(' · ') || (list.length ? 'Nothing to do' : '');
      updSync();
    }
    function picks() { return syncRows.filter((d) => d.cb.checked && !d.cb.disabled); }
    function updSync() {
      const p = picks();
      const able = syncRows.filter((d) => !d.cb.disabled);
      syncAll.checked = able.length > 0 && able.every((d) => d.cb.checked);
      syncAll.indeterminate = !syncAll.checked && able.some((d) => d.cb.checked);
      syncAll.disabled = !able.length;
      for (const d of syncRows) { d.row.classList.toggle('picked', d.cb.checked); d.row.setAttribute('aria-selected', d.cb.checked ? 'true' : 'false'); }
      syncRun.disabled = ctx.busy || !p.length;
      syncRun.lastChild.textContent = 'Synchronize' + (p.length ? ' (' + num(p.length) + ')' : '');
    }
    syncAll.addEventListener('change', () => { for (const d of syncRows) if (!d.cb.disabled) d.cb.checked = syncAll.checked; updSync(); });
    modeSel.addEventListener('change', () => { lsSet('strom.sync.mode', modeSel.value); plan(); });
    delCb.input.addEventListener('change', () => { lsSet('strom.sync.delete', delCb.input.checked ? '1' : ''); plan(); });
    planBtn.addEventListener('click', plan);
    syncBtn.addEventListener('click', () => syncView(true));
    backBtn.addEventListener('click', () => { syncView(false); run(); });
    syncRun.addEventListener('click', async () => {
      const p = picks();
      if (!p.length) return;
      const dels = p.filter((d) => /^delete-/.test(d.item.op));
      if (dels.length) {
        const names = dels.slice(0, 8).map((d) => '• ' + d.item.rel + (d.item.op === 'delete-left' ? ' (left)' : ' (right)'));
        if (dels.length > 8) names.push('… and ' + num(dels.length - 8) + ' more');
        const ok = await confirmDlg({ title: 'Synchronize and delete ' + items(dels.length) + '?', text: plural(dels.length, 'This item is', 'These items are') + ' moved to the Trash:\n' + names.join('\n') + '\n\nYou can undo the whole synchronization with ⌘Z.', okLabel: 'Synchronize' });
        if (!ok) return;
      }
      ctx.setBusy(true); updSync(); planBtn.disabled = true; modeSel.disabled = true;
      progress.hidden = false; progress.max = 1; progress.value = 0;
      status.classList.remove('error'); status.textContent = 'Synchronizing ' + items(p.length) + '…';
      let job = null, err = null;
      try {
        const r = await api('POST', '/api/sync/run', { left, right: lastRight, items: p.map((d) => ({ rel: d.item.rel, op: d.item.op })) });
        job = r && r.job;
        const id = (r && r.id) || (job && job.id);
        while (id && !(job && JOB_END.includes(job.state))) {
          await new Promise((res) => setTimeout(res, 250));
          try { job = await api('GET', '/api/jobs/' + encodeURIComponent(id)); } catch (e2) { if (e2.status === 404) break; continue; }
          if (job && job.total && job.total.bytes) { progress.max = job.total.bytes; progress.value = (job.done && job.done.bytes) || 0; }
          else if (job && job.total && job.total.items) { progress.max = job.total.items; progress.value = (job.done && job.done.items) || 0; }
        }
      } catch (e) { err = e; }
      progress.hidden = true;
      ctx.setBusy(false); planBtn.disabled = false; modeSel.disabled = false;
      refreshAll();
      if (active !== ctx) return;
      const fails = ((job && job.results) || []).filter((x) => x.error);
      if (err || (job && job.state !== 'done') || fails.length) {
        const msg = err ? err.message : job && job.state !== 'done' ? (job.error || 'Synchronization ' + job.state) : count(fails.length, 'error') + ': ' + fails.slice(0, 2).map((x) => basename(x.source || x.path || '') + ' — ' + x.error).join(' · ');
        await plan();
        status.textContent = msg; status.classList.add('error');
        toast('Synchronization finished with problems', 'error');
      } else {
        await plan();
        status.textContent = 'Synchronized ' + items(p.length);
        toast('Synchronized ' + items(p.length) + ' (⌘Z to undo)', 'success');
      }
    });

    if (opts.sync && (!rightInput || rightInput.value.trim())) syncView(true);
    else if (!rightInput) run();
    else if (rightInput.value) setTimeout(() => rightInput.select(), 0);
  }

  // ------------------------------------------------------------------ duplicates
  function openDuplicates(opts) {
    opts = opts || {};
    const root = opts.path || current();
    const ctx = openModal({ name: 'duplicates', title: 'Find Duplicates', icon: 'dup', size: 'xl' });
    if (!ctx) return;
    ctx.body.classList.add('dup-body');
    const summary = h('div', { class: 'dup-summary' }, h('span', { class: 'cmp-side', text: 'Folder' }), h('span', { class: 'cmp-path-text', title: root, text: tildify(root) }));
    const list = h('div', { class: 'dup-list', role: 'list' });
    ctx.body.append(summary, list);

    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const autoBtn = btn('Select All but Newest', { id: 'dup-select-auto', icon: 'check', disabled: true, title: 'Keep the newest file in each group' });
    const noneBtn = btn('Deselect All', { cls: 'subtle', disabled: true });
    const trashBtn = btn('Move to Trash', { id: 'dup-trash', icon: 'trash', cls: 'danger', disabled: true });
    const rescan = btn('Scan Again', { cls: 'subtle', icon: 'refresh' });
    ctx.foot.append(rescan, status, h('span', { class: 'tl-grow' }), noneBtn, autoBtn, trashBtn, btn('Close', { onClick: () => ctx.close() }));

    let groups = [];   // [{size, hash, el, rows:[{path, cb, row, entry}]}]
    let meta = new Map();
    let token = 0;

    function relLoc(p) {
      const d = dirname(p);
      if (d === root) return '.';
      if (d.startsWith(root.replace(/\/$/, '') + '/')) return d.slice(root.replace(/\/$/, '').length + 1);
      return tildify(d);
    }

    async function scan() {
      const my = ++token;
      ctx.setBusy(true); rescan.disabled = true;
      list.textContent = '';
      list.appendChild(spinner('Looking for duplicates… (large folders can take up to a minute)'));
      status.textContent = '';
      status.classList.remove('error');
      groups = []; meta = new Map();
      updateFoot();
      let res;
      try {
        res = await api('POST', '/api/duplicates', { path: root, hidden: false });
      } catch (err) {
        if (my !== token) return;
        ctx.setBusy(false); rescan.disabled = false;
        list.textContent = '';
        list.appendChild(h('div', { class: 'tl-empty error' }, 'Search failed: ' + err.message));
        return;
      }
      if (my !== token || !active || active !== ctx) return;
      ctx.setBusy(false); rescan.disabled = false;
      render(res);
      loadMeta(my);
    }

    function render(res) {
      list.textContent = '';
      const gs = ((res && res.groups) || []).filter((g) => g.paths && g.paths.length > 1);
      gs.sort((a, b) => b.size * (b.paths.length - 1) - a.size * (a.paths.length - 1));
      let wasted = 0, dupFiles = 0;
      for (const g of gs) {
        const w = g.size * (g.paths.length - 1);
        wasted += w; dupFiles += g.paths.length;
        const rowsWrap = h('div', { class: 'dup-rows', role: 'group' });
        const head = h('div', { class: 'dup-head' },
          h('span', { class: 'dup-count', text: num(g.paths.length) + ' ×' }),
          h('span', { class: 'dup-size', text: fmtSize(g.size) }),
          h('span', { class: 'dup-waste', text: fmtSize(w) + ' wasted' }),
          h('span', { class: 'tl-grow' }),
          g.hash ? h('span', { class: 'dup-hash mono', title: 'SHA-256 ' + g.hash, text: g.hash.slice(0, 12) + '…' }) : null);
        const groupEl = h('div', { class: 'dup-group', role: 'listitem', 'data-hash': g.hash || '' }, head, rowsWrap);
        const grp = { size: g.size, hash: g.hash, el: groupEl, rows: [] };
        for (const p of g.paths) {
          const cb = h('input', { type: 'checkbox', 'aria-label': 'Select ' + basename(p) });
          const date = h('span', { class: 'c-date' });
          const e = { path: p, name: basename(p), isDir: false, ext: (basename(p).split('.').length > 1 ? basename(p).split('.').pop().toLowerCase() : '') };
          const row = h('div', { class: 'dup-row', 'data-path': p, title: p },
            h('span', { class: 'c-cb' }, cb),
            h('span', { class: 'c-name' }, entryIcon(e), h('span', { class: 'nm', text: e.name })),
            h('span', { class: 'c-loc', text: relLoc(p) }),
            h('span', { class: 'c-num', text: fmtSize(g.size) }),
            date);
          row.addEventListener('click', (ev) => { if (ev.target !== cb) { cb.checked = !cb.checked; updateFoot(); } });
          row.addEventListener('dblclick', () => { ctx.close(); hook('reveal', null, p); });
          cb.addEventListener('change', updateFoot);
          const r = { path: p, cb, row, date, mtime: 0 };
          grp.rows.push(r);
          rowsWrap.appendChild(row);
        }
        groups.push(grp);
        list.appendChild(groupEl);
      }
      if (!gs.length) list.appendChild(h('div', { class: 'tl-empty ok' }, icon('check'), ' No duplicate files found.'));
      const scanned = res && res.scanned ? ' · ' + files(res.scanned) + ' scanned' : '';
      summary.textContent = '';
      summary.append(h('span', { class: 'cmp-side', text: 'Folder' }), h('span', { class: 'cmp-path-text', title: root, text: tildify(root) }));
      if (gs.length) {
        summary.append(h('span', { class: 'dup-stat' },
          count(gs.length, 'group') + ' · ' + files(dupFiles) + ' · ',
          h('strong', { text: fmtSize(wasted) }), ' wasted', scanned));
      } else if (scanned) summary.append(h('span', { class: 'dup-stat', text: scanned.slice(3) }));
      if (res && res.skippedCloud > 0) summary.append(h('span', { class: 'tl-note dup-skipped', text: res.skippedNote || `skipped: ${res.skippedCloud} cloud-only ${res.skippedCloud === 1 ? 'file' : 'files'} (not downloaded)` }));
      if (res && res.truncated) summary.append(h('span', { class: 'tl-note warn' }, icon('warn'), ' The search was cut short (time limit or too many files) — results may be incomplete.'));
      updateFoot();
    }

    async function loadMeta(my) {
      const dirs = [...new Set(groups.flatMap((g) => g.rows.map((r) => dirname(r.path))))];
      let i = 0;
      async function worker() {
        while (i < dirs.length) {
          const d = dirs[i++];
          try {
            const res = await api('GET', '/api/list?path=' + encodeURIComponent(d) + '&hidden=1');
            for (const e of (res && res.entries) || []) meta.set(e.path, e);
          } catch (_) { /* ignore */ }
          if (my !== token) return;
        }
      }
      await Promise.all([worker(), worker(), worker(), worker()]);
      if (my !== token) return;
      for (const g of groups) {
        for (const r of g.rows) {
          const e = meta.get(r.path);
          if (e) { r.mtime = e.mtime || 0; r.date.textContent = fmtDate(r.mtime); }
        }
        const newest = newestOf(g);
        for (const r of g.rows) r.row.classList.toggle('newest', r === newest);
      }
    }
    function newestOf(g) { return g.rows.reduce((best, r) => (r.mtime > best.mtime ? r : best), g.rows[0]); }

    function chosen() { return groups.flatMap((g) => g.rows.filter((r) => r.cb.checked)); }
    function updateFoot() {
      const c = chosen();
      const bytes = groups.reduce((s, g) => s + g.size * g.rows.filter((r) => r.cb.checked).length, 0);
      const allGone = groups.filter((g) => g.rows.length && g.rows.every((r) => r.cb.checked));
      for (const g of groups) g.el.classList.toggle('all-checked', g.rows.length > 0 && g.rows.every((r) => r.cb.checked));
      for (const g of groups) for (const r of g.rows) r.row.classList.toggle('picked', r.cb.checked);
      trashBtn.disabled = ctx.busy || !c.length;
      autoBtn.disabled = ctx.busy || !groups.length;
      noneBtn.disabled = ctx.busy || !c.length;
      if (!groups.length) { status.textContent = ''; return; }
      let msg = c.length ? files(c.length) + ' selected (' + fmtSize(bytes) + ')' : 'Nothing selected';
      if (allGone.length) msg += ' · no copy will be left in ' + count(allGone.length, 'group') + '!';
      status.textContent = msg;
      status.classList.toggle('error', allGone.length > 0);
    }
    autoBtn.addEventListener('click', () => {
      for (const g of groups) { const keep = newestOf(g); for (const r of g.rows) r.cb.checked = r !== keep; }
      updateFoot();
    });
    noneBtn.addEventListener('click', () => { for (const g of groups) for (const r of g.rows) r.cb.checked = false; updateFoot(); });
    rescan.addEventListener('click', scan);
    trashBtn.addEventListener('click', async () => {
      const c = chosen();
      if (!c.length) return;
      const bytes = groups.reduce((s, g) => s + g.size * g.rows.filter((r) => r.cb.checked).length, 0);
      const allGone = groups.filter((g) => g.rows.every((r) => r.cb.checked)).length;
      let text = 'Move ' + files(c.length) + ' (' + fmtSize(bytes) + ') to the Trash?';
      if (allGone) text += '\n\nWarning: every copy is selected in ' + count(allGone, 'group') + '.';
      const ok = await confirmDlg({ title: 'Remove Duplicates', text, okLabel: 'Move to Trash' });
      if (!ok) return;
      ctx.setBusy(true); updateFoot();
      status.textContent = 'Moving to the Trash…';
      try {
        const res = await api('POST', '/api/trash', { paths: c.map((r) => r.path) });
        const failed = new Map(((res && res.results) || []).filter((r) => r.error).map((r) => [r.source, r.error]));
        let moved = 0;
        for (const g of groups) {
          g.rows = g.rows.filter((r) => {
            if (!r.cb.checked) return true;
            if (failed.has(r.path)) { r.row.classList.add('failed'); r.row.title = failed.get(r.path); return true; }
            moved++; r.row.remove(); return false;
          });
          if (g.rows.length < 2 && !g.rows.some((r) => failed.has(r.path))) g.el.remove();
        }
        groups = groups.filter((g) => document.contains(g.el));
        ctx.setBusy(false);
        refreshAll();
        if (!groups.length) list.appendChild(h('div', { class: 'tl-empty ok' }, icon('check'), ' No more duplicates.'));
        updateFoot();
        if (failed.size) toast('Moved ' + files(moved) + ' to the Trash; ' + num(failed.size) + ' couldn\'t be moved', 'error');
        else toast('Moved ' + files(moved) + ' to the Trash', 'success');
      } catch (err) {
        ctx.setBusy(false); updateFoot();
        status.textContent = 'Error: ' + err.message;
        status.classList.add('error');
      }
    });
    scan();
  }

  // ------------------------------------------------------------------ checksum
  const SUM_EXT = /\.(sha256|sha256sum|sha1|sha1sum|md5|md5sum)$/i;
  const ALGO_LEN = { 32: 'md5', 40: 'sha1', 64: 'sha256' };
  const ALGO_NAME = { sha256: 'SHA-256', sha1: 'SHA-1', md5: 'MD5' };

  function openChecksum(opts) {
    opts = opts || {};
    const all = (opts.entries ? opts.entries.map(normEntry) : selection()).filter((e) => e && !e.isDir);
    const sumFiles = all.filter((e) => SUM_EXT.test(e.name));
    const filesList = all.filter((e) => !SUM_EXT.test(e.name)).length ? all.filter((e) => !SUM_EXT.test(e.name)) : all;
    const ctx = openModal({ name: 'checksum', title: 'Checksums', icon: 'hash', size: 'lg' });
    if (!ctx) return;
    ctx.body.classList.add('ck-body');
    const algo = h('select', { id: 'ck-algo', class: 'tl-select' }, h('option', { value: 'sha256', text: 'SHA-256' }), h('option', { value: 'sha1', text: 'SHA-1' }), h('option', { value: 'md5', text: 'MD5' }));
    algo.value = opts.algo || 'sha256';
    const verify = h('input', { id: 'ck-verify', type: 'text', class: 'tl-input mono', spellcheck: 'false', autocomplete: 'off', placeholder: 'Paste a checksum to verify…', 'data-autofocus': '1' });
    const verifyMsg = h('div', { class: 'ck-verify-msg', role: 'status', 'aria-live': 'polite' });
    const top = h('div', { class: 'ck-top' }, field('Algorithm', algo, 'algo'), field('Verify', verify, 'grow'));
    const tbody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
    const table = h('div', { class: 'tl-table ck-table', role: 'table', 'aria-label': 'Checksums' },
      h('div', { class: 'tl-thead ck-grid', role: 'row' }, h('span', { text: 'File' }), h('span', { text: 'Checksum (click to copy)' }), h('span', { text: '' })), tbody);
    ctx.body.append(top, verifyMsg, table);
    const status = h('div', { class: 'tl-status', role: 'status' });
    const copyAll = btn('Copy All', { id: 'ck-copy', icon: 'copy', disabled: true, title: 'Lines in sha256sum format: "checksum  name"' });
    ctx.foot.append(status, h('span', { class: 'tl-grow' }), copyAll, btn('Close', { onClick: () => ctx.close() }));

    if (!filesList.length) {
      verify.disabled = true; algo.disabled = true;
      tbody.appendChild(h('div', { class: 'tl-empty', text: 'Select one or more files (folders can\'t be checksummed).' }));
      return;
    }
    const rows = filesList.map((e) => {
      const hash = h('button', { type: 'button', class: 'ck-hash mono pending', title: 'Click to copy', disabled: true }, h('span', { class: 'tl-spin sm', 'aria-hidden': 'true' }), ' Calculating…');
      const badge = h('span', { class: 'ck-badge' });
      const row = h('div', { class: 'ck-row ck-grid', role: 'row', 'data-path': e.path },
        h('span', { class: 'c-name', title: e.path }, entryIcon(e), h('span', { class: 'nm', text: e.name }), e.size ? h('span', { class: 'sub', text: fmtSize(e.size) }) : null),
        hash, badge);
      hash.addEventListener('click', async () => {
        const v = hash.dataset.hash;
        if (!v) return;
        if (await copyText(v)) { toast('Checksum copied', 'success'); hash.classList.add('flash'); setTimeout(() => hash.classList.remove('flash'), 600); }
      });
      tbody.appendChild(row);
      return { e, row, hash, badge, value: '' };
    });
    const cache = {};
    let expected = new Map(); // name -> {hash, algo}
    let my = 0;

    async function compute() {
      const a = algo.value;
      const t = ++my;
      for (const r of rows) {
        r.value = ''; r.hash.disabled = true; r.hash.dataset.hash = '';
        r.hash.className = 'ck-hash mono pending';
        r.hash.textContent = '';
        r.hash.append(h('span', { class: 'tl-spin sm', 'aria-hidden': 'true' }), ' Calculating…');
      }
      copyAll.disabled = true;
      status.textContent = 'Calculating ' + (ALGO_NAME[a] || a) + ' for ' + files(rows.length) + '…';
      let results = cache[a];
      if (!results) {
        try {
          const res = await api('POST', '/api/checksum', { paths: rows.map((r) => r.e.path), algo: a });
          results = (res && res.results) || [];
          cache[a] = results;
        } catch (err) {
          if (t !== my) return;
          for (const r of rows) { r.hash.className = 'ck-hash error'; r.hash.textContent = err.message; }
          status.textContent = '';
          return;
        }
      }
      if (t !== my) return;
      const byPath = new Map(results.map((x) => [x.path, x]));
      let okN = 0;
      for (const r of rows) {
        const x = byPath.get(r.e.path);
        if (x && x.hash && !x.error) {
          r.value = x.hash.toLowerCase();
          r.hash.className = 'ck-hash mono';
          r.hash.textContent = r.value;
          r.hash.dataset.hash = r.value;
          r.hash.disabled = false;
          okN++;
        } else {
          r.hash.className = 'ck-hash error';
          r.hash.textContent = (x && x.error) || 'Error';
        }
      }
      copyAll.disabled = !okN;
      status.textContent = (ALGO_NAME[a] || a) + ' · ' + files(okN) + (okN < rows.length ? ' · ' + count(rows.length - okN, 'error') : '');
      runVerify();
    }

    function parseHash(s) {
      const m = /\b([0-9a-fA-F]{32}|[0-9a-fA-F]{40}|[0-9a-fA-F]{64})\b/.exec(s || '');
      return m ? m[1].toLowerCase() : '';
    }
    function runVerify() {
      const raw = verify.value.trim();
      const want = parseHash(raw);
      verify.classList.remove('match', 'mismatch');
      for (const r of rows) {
        r.row.classList.remove('match', 'nomatch');
        r.badge.textContent = '';
        r.badge.className = 'ck-badge';
        const ex = expected.get(r.e.name.normalize('NFC'));
        if (ex && ex.algo === algo.value && r.value) {
          const ok = ex.hash === r.value;
          r.badge.className = 'ck-badge ' + (ok ? 'ok' : 'bad');
          r.badge.textContent = ok ? '✓ Matches' : '✗ Doesn\'t match';
          r.badge.title = 'Checked against ' + ex.src;
        }
      }
      if (!raw) { verifyMsg.textContent = expected.size ? 'Verified against ' + sumFiles.map((f) => f.name).join(', ') : ''; verifyMsg.className = 'ck-verify-msg'; return; }
      if (!want) { verifyMsg.textContent = 'Unrecognized checksum format (expected 32, 40 or 64 hexadecimal characters).'; verifyMsg.className = 'ck-verify-msg bad'; verify.classList.add('mismatch'); return; }
      const needAlgo = ALGO_LEN[want.length];
      if (needAlgo !== algo.value) {
        algo.value = needAlgo;
        verifyMsg.textContent = 'Switching to ' + ALGO_NAME[needAlgo] + '…';
        verifyMsg.className = 'ck-verify-msg';
        compute();
        return;
      }
      if (rows.some((r) => !r.value && r.hash.classList.contains('pending'))) return;
      const hit = rows.filter((r) => r.value === want);
      for (const r of hit) r.row.classList.add('match');
      if (hit.length) {
        verify.classList.add('match');
        verifyMsg.textContent = '✓ Match: ' + hit.map((r) => r.e.name).join(', ');
        verifyMsg.className = 'ck-verify-msg ok';
        hit[0].row.scrollIntoView({ block: 'nearest' });
      } else {
        verify.classList.add('mismatch');
        verifyMsg.textContent = '✗ No file has this ' + ALGO_NAME[algo.value] + ' checksum.';
        verifyMsg.className = 'ck-verify-msg bad';
      }
    }
    verify.addEventListener('input', runVerify);
    algo.addEventListener('change', compute);
    copyAll.addEventListener('click', async () => {
      const lines = rows.filter((r) => r.value).map((r) => r.value + '  ' + r.e.name).join('\n') + '\n';
      const nl = rows.filter((r) => r.value).length;
      if (await copyText(lines)) toast('Copied ' + count(nl, 'line'), 'success');
      else toast('Couldn\'t copy to the clipboard', 'error');
    });

    // expectations from selected .sha256/.md5/... files
    async function loadSumFiles() {
      for (const f of sumFiles) {
        try {
          const res = await api('GET', '/api/text?path=' + encodeURIComponent(f.path) + '&max=262144');
          for (const line of String((res && res.text) || '').split(/\r?\n/)) {
            const m = /^\\?([0-9a-fA-F]{32}|[0-9a-fA-F]{40}|[0-9a-fA-F]{64})\s+[* ]?(.+)$/.exec(line.trim());
            const bsd = /^(MD5|SHA1|SHA256)\s*\((.+)\)\s*=\s*([0-9a-fA-F]+)$/i.exec(line.trim());
            let hash = '', name = '';
            if (m) { hash = m[1]; name = m[2]; } else if (bsd) { hash = bsd[3]; name = bsd[2]; }
            if (!hash || !ALGO_LEN[hash.length]) continue;
            expected.set(basename(name.trim()).normalize('NFC'), { hash: hash.toLowerCase(), algo: ALGO_LEN[hash.length], src: f.name });
          }
        } catch (_) { /* ignore unreadable */ }
      }
      if (expected.size) {
        const first = expected.values().next().value;
        if (first.algo !== algo.value) { algo.value = first.algo; }
      }
    }
    (async () => {
      if (sumFiles.length && filesList !== all) await loadSumFiles();
      if (active === ctx) compute();
    })();
  }

  // ------------------------------------------------------------------ actions
  let actCache = null;
  let actPromise = null;
  const SOURCE_LABEL = { builtin: 'Built-in', script: 'Script', shortcut: 'Shortcut' };
  const APPLIES_LABEL = { files: 'Files', folders: 'Folders', any: 'Files and folders', none: 'No selection (current folder)' };
  const QUARANTINE_ID = 'builtin:quarantine';

  function loadActions() {
    if (actPromise) return actPromise;
    actPromise = api('GET', '/api/actions').then((res) => {
      actCache = { actions: (res && res.actions) || [], dir: (res && res.dir) || '', shortcutsAvailable: !!(res && res.shortcutsAvailable) };
      return actCache;
    }).catch((err) => {
      console.warn('[tools] /api/actions failed', err);
      if (!actCache) actCache = { actions: [], dir: '', shortcutsAvailable: false, error: err.message };
      return actCache;
    }).finally(() => { actPromise = null; });
    return actPromise;
  }

  // §12.2.4: the backend refuses unsafe scripts and says why in `blocked`
  // (a reason string; tolerate `blocked: true` + `blockedReason`/`reason`).
  function blockedReason(a) {
    if (!a || !a.blocked) return '';
    if (typeof a.blocked === 'string') return a.blocked;
    return String(a.blockedReason || a.reason || 'This script was blocked for your safety.');
  }
  function applicable(a, entries) {
    if (!a || a.available === false || blockedReason(a)) return false;
    const list = (entries || []).map(normEntry).filter(Boolean);
    const applies = a.applies || 'any';
    if (applies === 'none') return true;
    if (!list.length) return false;
    if (applies === 'files' && list.some((e) => e.isDir)) return false;
    if (applies === 'folders' && list.some((e) => !e.isDir)) return false;
    const exts = (a.ext || []).map((x) => String(x).toLowerCase().replace(/^\./, '')).filter(Boolean);
    if (exts.length) {
      for (const e of list) {
        if (e.isDir) continue;
        const ext = (e.ext || (e.name.includes('.') ? e.name.split('.').pop() : '')).toLowerCase();
        if (!exts.includes(ext)) return false;
      }
    }
    return true;
  }
  function sortActions(arr) {
    const rank = (a) => (a.source === 'shortcut' && /^Strom:/i.test(a.name) ? 0 : (a.source === 'script' ? 1 : a.source === 'builtin' ? 2 : 3));
    return arr.slice().sort((a, b) => rank(a) - rank(b) || String(a.name).localeCompare(String(b.name), LOCALE));
  }
  // §16.6 action keys: ⌃⌥1…⌃⌥9 run the first nine usable actions in list order
  // (the slot doesn't depend on the selection, so a key always means the same action)
  function slotActions() {
    if (!actCache) return [];
    return sortActions(actCache.actions.filter((a) => a.available !== false && !blockedReason(a))).slice(0, 9);
  }
  function slotKey(id) {
    const i = slotActions().findIndex((a) => a.id === id);
    return i < 0 ? '' : '⌃⌥' + (i + 1);
  }
  async function runSlot(n, entries) {
    if (!actCache) await loadActions();
    const a = slotActions()[n - 1];
    if (!a) { toast('No action on ⌃⌥' + n + ' — add actions in Tools › Actions', 'info'); return null; }
    const list = (entries || selection()).map(normEntry).filter(Boolean);
    if (!applicable(a, list)) { toast(quote(a.name) + ' can\'t be used on the current selection', 'info'); return null; }
    return runAction(a.id, list);
  }
  function actionsFor(entries) {
    if (!actCache) { loadActions(); return []; }
    return sortActions(actCache.actions.filter((a) => applicable(a, entries))).map((a) => ({ id: a.id, name: a.name, icon: a.icon || '', source: a.source, key: slotKey(a.id) }));
  }

  // Confirmation text for actions that weaken a macOS protection (§12.2.3).
  function confirmFor(a, list) {
    if (a.id === QUARANTINE_ID) {
      const what = list.length === 1 ? quote(list[0].name) : items(list.length);
      return {
        title: 'Remove quarantine from ' + what + '?',
        text: 'macOS marks files downloaded from the internet with a quarantine flag, so Gatekeeper checks them ' +
          '(signature, notarization, malware) the first time they are opened.\n\n' +
          'Removing the flag skips that check. Only do this for items from a source you trust. ' +
          'Only the selected items are changed.',
        okLabel: 'Remove Quarantine'
      };
    }
    if (a.confirm) return { title: a.name, text: typeof a.confirm === 'string' ? a.confirm : 'Run ' + quote(a.name) + '?', okLabel: 'Run' };
    return null;
  }

  async function runAction(id, entries) {
    if (!actCache) await loadActions();
    const a = (actCache.actions || []).find((x) => x.id === id) || { id, name: id, applies: 'any' };
    const why = blockedReason(a);
    if (why) { toast(quote(a.name) + ' can\'t run: ' + why, 'error'); return null; }
    const list = (entries || selection()).map(normEntry).filter(Boolean);
    const paths = a.applies === 'none' ? [] : list.map((e) => e.path);
    const body = { id, paths, cwd: current() };
    const ask = confirmFor(a, list);
    if (ask) {
      if (a.id === QUARANTINE_ID && !paths.length) { toast('Select the items to remove the quarantine from first.', 'error'); return null; }
      if (!(await confirmDlg(ask))) return null;
      body.confirmed = true;
    }
    // The "Running…" toast only appears for slow actions and is replaced or dismissed
    // as soon as the result arrives (QA2-18).
    let runningShown = false;
    const runningTimer = setTimeout(() => { runningShown = true; toast('Running ' + quote(a.name) + '…', 'info'); }, 400);
    const settle = () => {
      clearTimeout(runningTimer);
      if (!runningShown) return false;
      runningShown = false;
      if (has('dismissToast')) { hook('dismissToast', null); return false; }
      return true; // caller must replace it with a final toast
    };
    let res;
    try {
      res = await api('POST', '/api/actions/run', body);
    } catch (err) {
      settle();
      // the server may insist on an explicit confirmation we did not anticipate
      const need = err && (err.status === 428 || (err.data && (err.data.confirmationRequired || err.data.needsConfirm || err.data.confirm)));
      if (need && !body.confirmed) {
        const text = (err.data && typeof err.data.confirm === 'string' && err.data.confirm) || err.message;
        if (!(await confirmDlg({ title: 'Run ' + quote(a.name) + '?', text, okLabel: 'Run' }))) return null;
        body.confirmed = true;
        try { res = await api('POST', '/api/actions/run', body); } catch (err2) { toast(quote(a.name) + ' failed: ' + err2.message, 'error'); return null; }
      } else {
        toast(quote(a.name) + ' failed: ' + err.message, 'error');
        return null;
      }
    }
    const mustReplace = settle();
    res = res || {};
    let clipFailed = false;
    if (res.clipboard) clipFailed = !(await copyText(res.clipboard));
    if (clipFailed) {
      // Safari only allows clipboard writes during a click: show the text so it can be copied by hand
      res = Object.assign({}, res, { stdout: res.stdout || res.clipboard, clipboard: '' });
      toast('Couldn\'t copy to the clipboard — the result is shown instead', 'error');
    }
    const out = String(res.stdout || ''), errOut = String(res.stderr || '');
    if (out.trim() || errOut.trim()) {
      openActionOutput(a, res);
      const failedRun = res.ok === false || (res.code && res.code !== 0);
      if (mustReplace && !clipFailed) toast(failedRun ? quote(a.name) + ' exited with code ' + res.code : quote(a.name) + ' finished', failedRun ? 'error' : 'success');
    } else if (res.ok === false || (res.code && res.code !== 0)) {
      toast(quote(a.name) + ' exited with code ' + res.code, 'error');
    } else {
      toast(res.clipboard ? 'Done — copied to the clipboard' : quote(a.name) + ' finished', 'success');
    }
    refreshAll();
    // §16.6: items the action produced or named on stdout are selected
    const pick = Array.isArray(res.select) ? res.select.filter((p) => typeof p === 'string' && p) : [];
    if (pick.length && has('select')) setTimeout(() => hook('select', null, pick), 150);
    return res;
  }

  function openActionOutput(a, res) {
    const ctx = openModal({ name: 'actions', title: 'Output: ' + a.name, icon: 'cmd', size: 'lg' });
    if (!ctx) return;
    ctx.body.classList.add('act-body');
    const ok = res.ok !== false && !res.code;
    const meta = h('div', { class: 'act-meta' },
      h('span', { class: 'act-code ' + (ok ? 'ok' : 'bad'), id: 'act-code' }, ok ? icon('check') : icon('warn'), ' Exit code ' + (res.code || 0)),
      res.ms !== undefined ? h('span', { class: 'muted', text: fmtMs(res.ms) }) : null,
      res.clipboard ? h('span', { class: 'muted', text: 'Copied to the clipboard' }) : null);
    const pre = h('pre', { id: 'act-output', class: 'act-output', tabindex: '0' });
    if (res.stdout) pre.appendChild(h('span', { class: 'out', text: String(res.stdout) }));
    if (res.stderr) {
      if (res.stdout && !String(res.stdout).endsWith('\n')) pre.appendChild(document.createTextNode('\n'));
      pre.appendChild(h('span', { class: 'err', text: String(res.stderr) }));
    }
    ctx.body.append(meta, pre);
    const copyBtn = btn('Copy Output', { icon: 'copy', onClick: async () => {
      if (await copyText(pre.textContent)) toast('Output copied', 'success');
    } });
    const back = btn('All Actions', { cls: 'subtle', onClick: () => openActions() });
    const close = btn('Close', { primary: true, onClick: () => ctx.close() });
    close.dataset.autofocus = '1';
    ctx.foot.append(back, h('span', { class: 'tl-grow' }), copyBtn, close);
    focusFirst(ctx.el);
  }

  function revealActionsDir() {
    return api('POST', '/api/actions/reveal-dir', {})
      .then(() => toast('Actions folder shown in Finder', 'success'))
      .catch((err) => toast('Couldn\'t show the actions folder: ' + err.message, 'error'));
  }

  function openActions(opts) {
    opts = opts || {};
    if (opts.output) { openActionOutput(opts.output.action || { name: opts.output.name || 'Action' }, opts.output); return; }
    const entries = opts.entries ? opts.entries.map(normEntry) : selection();
    const ctx = openModal({ name: 'actions', title: 'Actions', icon: 'bolt', size: 'lg' });
    if (!ctx) return;
    ctx.body.classList.add('act-body');
    const listEl = h('div', { class: 'act-list', role: 'list' });
    const help = h('details', { class: 'act-help' },
      h('summary', { text: 'How to add your own action' }),
      h('p', null, 'Every executable file (or ', h('code', { text: '.sh' }), ', ', h('code', { text: '.py' }), ', ', h('code', { text: '.zsh' }), ' script) in the actions folder is one action. Describe it with comments in its first 20 lines:'),
      h('pre', { class: 'act-sample', text: '#!/bin/zsh\n# strom-name: Resize images to 1600 px\n# strom-applies: files        # files | folders | any | none\n# strom-ext: jpg,jpeg,png,heic # optional extension filter\n# strom-icon: image            # optional\nfor f in "$@"; do sips -Z 1600 "$f" --out "${f%.*}-1600.${f##*.}"; done' }),
      h('p', null, 'The script gets the selected paths as arguments and runs in the current folder. The variables ', h('code', { text: 'STROM_DIR' }), ' and ', h('code', { text: 'STROM_SELECTION' }), ' (paths separated by newlines) are set, and ', h('code', { text: 'PATH' }), ' includes Homebrew. When the paths add up to more than 256 KiB, ', h('code', { text: 'STROM_SELECTION' }), ' is not set; ', h('code', { text: 'STROM_SELECTION_FILE' }), ' names a file with one path per line instead, removed when the action ends. The arguments always hold every path.'),
      h('p', null, 'For your safety, a script runs only if it is owned by you and not writable by others (the same applies to the actions folder). Blocked scripts are greyed out with the reason.'),
      h('p', null, 'Shortcuts from the Shortcuts app appear automatically. Name them with the ', h('code', { text: 'Strom:' }), ' prefix (e.g. ', quote('Strom: Send by Email'), ') to list them first; they receive the selected files as input.'));
    ctx.body.append(h('div', { class: 'act-intro', text: entries.length ? items(entries.length) + ' selected. Actions that can\'t be used on the selection are dimmed.' : 'Nothing is selected — only actions for the current folder can run.' }), listEl, help);
    const status = h('div', { class: 'tl-status', role: 'status' });
    const revealBtn = btn('Show Actions Folder', { icon: 'folder', id: 'act-reveal-dir', onClick: revealActionsDir });
    const reload = btn('Reload', { cls: 'subtle', icon: 'refresh', onClick: () => fill(true) });
    ctx.foot.append(revealBtn, reload, status, h('span', { class: 'tl-grow' }), btn('Close', { onClick: () => ctx.close() }));

    async function fill(force) {
      listEl.textContent = '';
      listEl.appendChild(spinner('Loading actions…'));
      if (force || !actCache) await loadActions();
      if (active !== ctx) return;
      listEl.textContent = '';
      const acts = sortActions(actCache.actions || []);
      if (actCache.error) listEl.appendChild(h('div', { class: 'tl-empty error', text: 'Couldn\'t load actions: ' + actCache.error }));
      else if (!acts.length) listEl.appendChild(h('div', { class: 'tl-empty', text: 'No actions yet. Add a script to the actions folder.' }));
      let blockedN = 0;
      for (const a of acts) {
        const why = blockedReason(a);
        if (why) blockedN++;
        const can = applicable(a, entries);
        const exts = (a.ext || []).filter(Boolean);
        const desc = (APPLIES_LABEL[a.applies] || a.applies || '') + (exts.length ? ' · ' + exts.join(', ') : '');
        const tip = why ? 'Blocked: ' + why : (can ? 'Run on the selection' : (a.available === false ? 'Not available on this Mac' : 'Can\'t be used on the current selection'));
        const runB = h('button', { type: 'button', class: 'tl-btn sm act-run', disabled: !can, 'data-action-id': a.id, title: tip }, icon(why ? 'shield' : 'play'), h('span', { text: why ? 'Blocked' : 'Run' }));
        runB.addEventListener('click', () => { if (blockedReason(a)) return; ctx.close(); runAction(a.id, entries); });
        const descEl = why
          ? h('span', { class: 'act-desc act-blocked-why' }, icon('warn'), h('span', { text: why }))
          : h('span', { class: 'act-desc', text: desc + (a.available === false ? ' · not available' : '') });
        listEl.appendChild(h('div', { class: 'act-item' + (a.available === false ? ' unavailable' : '') + (why ? ' blocked' : ''), role: 'listitem', 'data-action-id': a.id, 'data-blocked': why ? 'true' : null, title: why ? 'Blocked: ' + why : null, 'aria-disabled': why ? 'true' : null },
          h('span', { class: 'act-icon' }, actionIcon(a.icon)),
          h('span', { class: 'act-text' }, h('span', { class: 'act-name', text: a.name }), descEl),
          h('span', { class: 'act-src src-' + (a.source || 'other'), text: SOURCE_LABEL[a.source] || a.source || '' }),
          slotKey(a.id) ? h('kbd', { class: 'act-key', title: 'Keyboard shortcut', text: slotKey(a.id) }) : h('span', { class: 'act-key' }),
          runB));
      }
      let msg = count(acts.length, 'action');
      if (blockedN) msg += ' · ' + num(blockedN) + ' blocked';
      if (actCache.shortcutsAvailable === false) msg += ' · Shortcuts not available';
      status.textContent = msg;
      status.title = actCache.dir || '';
    }
    fill(true);
  }

  // ------------------------------------------------------------------ command palette
  function fold(s) {
    // per-character fold keeps index mapping 1:1 with the original string
    const out = [];
    for (const ch of String(s)) out.push(ch.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase() || ch);
    return out;
  }
  // returns {score, idx:[char indices]} or null
  function fuzzy(query, text) {
    const q = fold(query).join('').replace(/\s+/g, '');
    if (!q) return { score: 0, idx: [] };
    const chars = Array.from(String(text));
    const t = fold(text);
    const tl = t.join('');
    // fast path: contiguous substring
    const sub = tl.indexOf(q);
    if (sub >= 0 && t.every((c) => c.length === 1)) {
      const idx = []; for (let i = 0; i < q.length; i++) idx.push(sub + i);
      const wordStart = sub === 0 || /[\s\-_/.:]/.test(chars[sub - 1]);
      return { score: 100 + (sub === 0 ? 60 : 0) + (wordStart ? 30 : 0) - sub * 0.5 - (chars.length - q.length) * 0.1, idx };
    }
    let qi = 0, score = 0, prev = -2;
    const idx = [];
    for (let i = 0; i < t.length && qi < q.length; i++) {
      if (t[i] === q[qi]) {
        const wordStart = i === 0 || /[\s\-_/.:]/.test(chars[i - 1]);
        score += 1 + (prev === i - 1 ? 5 : 0) + (wordStart ? 8 : 0);
        idx.push(i); prev = i; qi++;
      }
    }
    if (qi < q.length) return null;
    return { score: score - (idx[idx.length - 1] - idx[0]) * 0.2 - chars.length * 0.05, idx };
  }
  function highlight(text, idx) {
    const frag = document.createDocumentFragment();
    if (!idx || !idx.length) { frag.appendChild(document.createTextNode(text)); return frag; }
    const set = new Set(idx);
    const chars = Array.from(text);
    let buf = '', inMark = false;
    const flush = () => { if (!buf) return; frag.appendChild(inMark ? h('mark', { text: buf }) : document.createTextNode(buf)); buf = ''; };
    chars.forEach((c, i) => { const m = set.has(i); if (m !== inMark) { flush(); inMark = m; } buf += c; });
    flush();
    return frag;
  }

  // Tools' own entries; skipped when strom.commands() already has one with the
  // same label or one of the alias ids.
  const TOOL_COMMANDS = [
    { id: 'tools:rename', label: 'Multi-Rename Tool…', icon: 'rename', aliases: ['tool-rename', 'multi-rename'], run: () => open('rename') },
    { id: 'tools:compare', label: 'Compare Folders…', icon: 'compare', aliases: ['tool-compare'], run: () => open('compare') },
    { id: 'tools:duplicates', label: 'Find Duplicates…', icon: 'dup', aliases: ['tool-duplicates'], run: () => open('duplicates') },
    { id: 'tools:checksum', label: 'Checksums…', icon: 'hash', aliases: ['tool-checksum'], run: () => open('checksum') },
    { id: 'tools:actions', label: 'Actions…', icon: 'bolt', aliases: ['tool-actions'], run: () => open('actions') },
    { id: 'tools:settings', label: 'Settings…', shortcut: '⌘,', icon: 'gear', aliases: ['settings', 'open-settings', 'preferences'], run: () => open('settings') },
    { id: 'tools:help', label: 'Keyboard Shortcuts', shortcut: 'F1', icon: 'keyboard', aliases: ['help', 'shortcuts', 'keyboard-shortcuts', 'keyboard-help'], run: () => open('help') },
    { id: 'tools:health', label: 'Strom Health', icon: 'pulse', aliases: ['health', 'strom-health'], run: () => open('settings', { pane: 'health' }) },
    { id: 'tools:config-import', label: 'Import Configuration…', icon: 'download', aliases: ['config-import', 'import-configuration'], run: () => open('config-import') },
    { id: 'tools:about', label: 'About Strom', icon: 'info', aliases: ['about', 'about-strom'], run: () => open('about') },
    // §15.7 where files are (storage.js)
    { id: 'storage:legend', label: 'Where Your Files Are', icon: 'info', aliases: ['storage-legend'], run: () => window.StromStorage && window.StromStorage.openLegend() },
    { id: 'storage:only-local', label: 'Show Only Items on This Mac (on/off)', icon: 'shield', aliases: ['storage-filter'], run: () => window.StromStorage && window.StromStorage.setFilter(window.StromStorage.filterMode() === 'local' ? 'all' : 'local') }
  ];
  const labelKey = (l) => String(l || '').toLocaleLowerCase(LOCALE).replace(/[…\.]+$/, '').trim();

  function paletteSources() {
    const out = [];
    const seenLabels = new Set();
    const seenIds = new Set();
    let cmds = [];
    try { cmds = hook('commands', []) || []; } catch (_) { cmds = []; }
    for (const c of cmds) {
      if (!c || !c.label) continue;
      let enabled = true;
      try { enabled = typeof c.enabled === 'function' ? c.enabled() !== false : c.enabled !== false; } catch (_) { enabled = true; }
      seenLabels.add(labelKey(c.label));
      if (c.id) seenIds.add(String(c.id));
      let why = '';   // why a command is not offered (organize.js: Tidy is off for cloud folders)
      if (!enabled && typeof c.why === 'function') { try { why = c.why() || ''; } catch (_) { why = ''; } }
      out.push({ kind: 'cmd', id: String(c.id || c.label), label: String(c.label), hint: c.shortcut || '', icon: 'cmd', enabled, why: why, run: () => { if (typeof c.run === 'function') c.run(); } });
    }
    for (const c of TOOL_COMMANDS) {
      if (seenLabels.has(labelKey(c.label)) || c.aliases.some((x) => seenIds.has(x))) continue;
      out.push({ kind: 'cmd', id: c.id, label: c.label, hint: c.shortcut || '', icon: c.icon, enabled: true, run: c.run });
    }
    const sel = selection();
    for (const a of actionsFor(sel)) {
      out.push({ kind: 'action', id: 'action:' + a.id, label: a.name, detail: SOURCE_LABEL[a.source] || '', icon: a.icon || 'bolt', enabled: true, run: () => runAction(a.id, sel) });
    }
    const seenPaths = new Set();
    for (const p of hook('pins', []) || []) {
      if (!p || !p.path || seenPaths.has(p.path)) continue;
      seenPaths.add(p.path);
      out.push({ kind: 'pin', id: 'pin:' + p.path, label: p.name || basename(p.path) || p.path, detail: tildify(p.path), icon: 'pin', enabled: true, run: () => hook('navigate', null, p.path) });
    }
    for (const p of (hook('recentFolders', []) || []).slice(0, 20)) {
      if (!p || seenPaths.has(p) || p === current()) continue;
      seenPaths.add(p);
      out.push({ kind: 'folder', id: 'folder:' + p, label: basename(p) || p, detail: tildify(p), icon: 'folder', enabled: true, run: () => hook('navigate', null, p) });
    }
    return out;
  }
  const SECTION = { cmd: 'Commands', action: 'Actions', pin: 'Pinned', folder: 'Recent Folders', path: 'Go To' };
  const SECTION_ORDER_EMPTY = ['folder', 'pin', 'cmd', 'action'];

  function openPalette(opts) {
    opts = opts || {};
    const ctx = openModal({ name: 'palette', title: 'Command Palette', size: 'palette', top: true, hideFoot: true });
    if (!ctx) return;
    ctx.head.classList.add('pal-head');
    const input = h('input', { id: 'palette-input', type: 'text', class: 'pal-input', spellcheck: 'false', autocomplete: 'off', placeholder: 'Search commands, actions and folders…  (> commands only, / path)', 'aria-label': 'Search commands', role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'palette-list', 'aria-autocomplete': 'list', 'data-autofocus': '1' });
    input.value = opts.query || '';
    ctx.titleEl.classList.add('tl-sr');
    ctx.head.insertBefore(h('span', { class: 'pal-search' }, icon('search')), ctx.titleEl);
    ctx.head.insertBefore(input, ctx.titleEl.nextSibling);
    const list = h('div', { class: 'pal-list', id: 'palette-list', role: 'listbox', 'aria-label': 'Results' });
    ctx.body.classList.add('pal-body');
    ctx.body.appendChild(list);
    ctx.body.appendChild(h('div', { class: 'pal-foot', 'aria-hidden': 'true' },
      h('span', null, h('kbd', { text: '↑' }), h('kbd', { text: '↓' }), ' select'), h('span', null, h('kbd', { text: '↵' }), ' run'), h('span', null, h('kbd', { text: 'Esc' }), ' close')));

    let sources = paletteSources();
    let flat = [];
    let cur = 0;
    if (!actCache) loadActions().then(() => { if (active === ctx) { sources = paletteSources(); render(); } });

    function render() {
      const raw = input.value;
      let q = raw.trim();
      let pool = sources;
      const groups = new Map();
      if (q.startsWith('>')) { q = q.slice(1).trim(); pool = sources.filter((s) => s.kind === 'cmd' || s.kind === 'action'); }
      const isPath = /^(\/|~)/.test(q);
      if (isPath) {
        groups.set('path', [{ item: { kind: 'path', id: 'path:' + q, label: 'Go to ' + q, icon: 'folder', enabled: true, run: () => hook('navigate', null, q) }, m: { score: 1e6, idx: [] } }]);
        pool = sources.filter((s) => s.kind === 'pin' || s.kind === 'folder');
      }
      if (!q) {
        for (const k of SECTION_ORDER_EMPTY) {
          const arr = pool.filter((s) => s.kind === k).slice(0, k === 'folder' ? 6 : 200).map((item) => ({ item, m: { score: 0, idx: [] } }));
          if (arr.length) groups.set(k, arr);
        }
      } else {
        for (const s of pool) {
          let m = fuzzy(q, s.label);
          let onDetail = false;
          if (!m && s.detail && (s.kind === 'folder' || s.kind === 'pin')) { const md = fuzzy(q, s.detail); if (md) { m = { score: md.score - 40, idx: [] }; onDetail = md; } }
          if (!m) continue;
          if (!s.enabled) m.score -= 50;
          if (!groups.has(s.kind)) groups.set(s.kind, []);
          groups.get(s.kind).push({ item: s, m, onDetail });
        }
        for (const arr of groups.values()) arr.sort((a, b) => b.m.score - a.m.score);
      }
      const ordered = [...groups.entries()].sort((a, b) => {
        if (!q) return SECTION_ORDER_EMPTY.indexOf(a[0]) - SECTION_ORDER_EMPTY.indexOf(b[0]);
        return (b[1][0].m.score) - (a[1][0].m.score);
      });
      list.textContent = '';
      flat = [];
      let n = 0;
      for (const [kind, arr] of ordered) {
        list.appendChild(h('div', { class: 'pal-section', role: 'presentation', text: SECTION[kind] || kind }));
        for (const { item, m, onDetail } of arr.slice(0, 60)) {
          const i = n++;
          const el = h('div', { class: 'palette-item' + (item.enabled ? '' : ' disabled'), role: 'option', id: 'pal-opt-' + i, 'data-cmd': item.id, 'aria-disabled': item.enabled ? 'false' : 'true', 'aria-selected': 'false' },
            h('span', { class: 'pal-icon' }, item.kind === 'action' ? actionIcon(item.icon) : icon(ICONS[item.icon] ? item.icon : 'cmd')),
            h('span', { class: 'pal-label' }, highlight(item.label, m.idx)),
            item.detail ? h('span', { class: 'pal-detail' }, onDetail ? highlight(item.detail, onDetail.idx) : item.detail) : null,
            item.hint ? h('kbd', { class: 'pal-key', text: item.hint }) : null);
          if (item.why) { el.title = item.why; el.setAttribute('aria-description', item.why); }
          el.addEventListener('mousemove', (e) => { if (cur !== i && realMove(e)) setCur(i, false); });
          el.addEventListener('click', () => execute(i));
          list.appendChild(el);
          flat.push({ item, el });
        }
      }
      if (!flat.length) list.appendChild(h('div', { class: 'pal-empty', text: 'No results.' }));
      const firstEnabled = flat.findIndex((f) => f.item.enabled);
      setCur(firstEnabled >= 0 ? firstEnabled : 0, true);
    }
    function setCur(i, scroll) {
      if (!flat.length) { cur = 0; input.removeAttribute('aria-activedescendant'); return; }
      cur = (i + flat.length) % flat.length;
      flat.forEach((f, k) => { f.el.classList.toggle('active', k === cur); f.el.setAttribute('aria-selected', k === cur ? 'true' : 'false'); });
      input.setAttribute('aria-activedescendant', flat[cur].el.id);
      if (scroll !== false) flat[cur].el.scrollIntoView({ block: 'nearest' });
    }
    function execute(i) {
      const f = flat[i];
      if (!f || !f.item.enabled) return;
      try { remember(f.item.id); } catch (_) { /* ignore */ }
      closeModal();
      setTimeout(() => {
        try { f.item.run(); } catch (err) { toast('Command failed: ' + err.message, 'error'); }
      }, 0);
    }
    function remember() { /* reserved: MRU ordering */ }
    input.addEventListener('input', render);
    input.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown') { e.preventDefault(); setCur(cur + 1); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); setCur(cur - 1); }
      else if (e.key === 'PageDown') { e.preventDefault(); setCur(Math.min(flat.length - 1, cur + 8)); }
      else if (e.key === 'PageUp') { e.preventDefault(); setCur(Math.max(0, cur - 8)); }
      else if (e.key === 'Enter') { e.preventDefault(); execute(cur); }
    });
    render();
  }

  // ------------------------------------------------------------------ settings (§12.1, Apple HIG)
  // Read via strom.settings(), write via strom.setSettings(patch) (core applies the
  // change live). Fallback: /api/settings + a one-time "after reload" note.
  const SET_PANES = [
    { id: 'general', label: 'General', icon: 'gear' },
    { id: 'sidebar', label: 'Sidebar', icon: 'sidebar' },
    { id: 'advanced', label: 'Advanced', icon: 'sliders' },
    { id: 'privacy', label: 'Privacy & Security', icon: 'lock' },
    { id: 'intelligence', label: 'Intelligence', icon: 'mind' },  // §19.8, built by mind.js
    { id: 'health', label: 'Health', icon: 'pulse' }               // E5, built by health.js
  ];
  const SET_PANE_KEY = 'strom.settings.pane';
  const SET_H_KEY = 'strom.settings.height.';
  // Keys as stored by the backend (/api/settings, internal/fsapi/settings.go).
  const SET_DEFAULTS = {
    newWindow: 'finder', newWindowPath: '', view: 'details', foldersFirst: true, singleClick: false, confirmTrash: false,
    appearance: 'system', look: 'mac', showFinderFavorites: true, showVolumes: true, showCloud: true, showTags: true,
    extensionWarning: true, dateStyle: 'absolute', iconSize: 96, shortcutsInActions: true, exampleActions: false, globalHotkey: 'off', tidyInCloud: false
  };
  const FDA_URL = 'x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles';
  const AUTOMATION_URL = 'x-apple.systempreferences:com.apple.preference.security?Privacy_Automation';
  const FINDER_TARGET = { PfHm: 'Home', PfDe: 'Desktop', PfDo: 'Documents', PfCm: 'Computer', PfVo: 'Computer', PfID: 'iCloud Drive', PfAF: 'Recents', PfLo: 'path', home: 'Home', desktop: 'Desktop', documents: 'Documents', computer: 'Computer', recents: 'Recents', icloud: 'iCloud Drive', path: 'path' };
  let reloadNoted = false;

  async function maybe(v) { try { return await v; } catch (err) { console.warn('[tools]', err); return undefined; } }
  async function readSettings() {
    if (has('settings')) {
      const r = await maybe(S().settings());
      if (r && typeof r === 'object') return Object.assign({}, r.settings && typeof r.settings === 'object' ? r.settings : r);
    }
    try { const r = await api('GET', '/api/settings'); return Object.assign({}, (r && r.settings) || {}); } catch (_) { return {}; }
  }
  async function writeSettings(patch, all) {
    if (has('setSettings')) { await S().setSettings(patch); return true; }
    await api('POST', '/api/settings', { settings: patch }); // the backend merges (null = back to default)
    if (!reloadNoted) { reloadNoted = true; toast('Some changes apply after reload', 'info'); }
    return false;
  }
  async function readSystem() {
    if (has('system')) { const r = await maybe(S().system()); if (r && typeof r === 'object') return r; }
    try { return (await api('GET', '/api/system')) || {}; } catch (_) { return {}; }
  }
  async function readFinder() {
    if (has('finder')) { const r = await maybe(S().finder()); if (r && typeof r === 'object') return r; }
    try { return (await api('GET', '/api/finder')) || {}; } catch (_) { return {}; }
  }
  // true | false | null (unknown), whatever shape the backend reports
  function triState(v) {
    if (v === true || v === 'granted' || v === 'yes' || v === 'authorized') return true;
    if (v === false || v === 'denied' || v === 'no' || v === 'notGranted' || v === 'not-granted') return false;
    if (v && typeof v === 'object') return triState(v.granted !== undefined ? v.granted : v.status);
    return null;
  }

  function openSettings(opts) {
    opts = opts || {};
    const ctx = openModal({ name: 'settings', title: 'Strom Settings', size: 'settings', hideFoot: true });
    if (!ctx) return;
    ctx.el.classList.add('set-window');
    // macOS window chrome: close button on the left, centred title
    const closeBtn = ctx.head.querySelector('.modal-close');
    closeBtn.classList.add('set-close');
    ctx.head.classList.add('set-head');
    ctx.head.insertBefore(closeBtn, ctx.head.firstChild);
    const saved = h('span', { class: 'set-saved', id: 'set-saved', role: 'status', 'aria-live': 'polite' });
    ctx.head.appendChild(saved);
    const tabs = h('div', { class: 'set-tabs', role: 'tablist', 'aria-label': 'Settings panes' });
    ctx.el.insertBefore(tabs, ctx.body);
    ctx.body.classList.add('set-body');
    ctx.body.setAttribute('role', 'tabpanel');

    let state = Object.assign({}, SET_DEFAULTS);
    let loaded = {};
    let sys = {}, finder = {};
    let pane = SET_PANES.some((p) => p.id === opts.pane) ? opts.pane : lsGet(SET_PANE_KEY, 'general');
    if (!SET_PANES.some((p) => p.id === pane)) pane = 'general';
    const tabEls = {};
    for (const p of SET_PANES) {
      const t = h('button', { type: 'button', class: 'set-tab', role: 'tab', 'data-pane': p.id, id: 'set-tab-' + p.id, 'aria-selected': 'false', 'aria-controls': 'set-pane' },
        h('span', { class: 'set-tab-icon' }, icon(p.icon)), h('span', { class: 'set-tab-label', text: p.label }));
      t.addEventListener('click', () => show(p.id, true));
      tabEls[p.id] = t;
      tabs.appendChild(t);
    }
    // WAI-ARIA tabs pattern (automatic activation): ←/→ wrap, Home/End jump
    tabs.addEventListener('keydown', (e) => {
      const i = SET_PANES.findIndex((p) => p.id === pane);
      let j;
      if (e.key === 'ArrowRight' || e.key === 'ArrowDown') j = (i + 1) % SET_PANES.length;
      else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') j = (i + SET_PANES.length - 1) % SET_PANES.length;
      else if (e.key === 'Home') j = 0;
      else if (e.key === 'End') j = SET_PANES.length - 1;
      else return;
      e.preventDefault();
      const n = SET_PANES[j].id;
      show(n, true); tabEls[n].focus();
    });
    ctx.body.id = 'set-pane';

    let savedTimer = 0;
    function flashSaved(ok) {
      saved.textContent = '';
      saved.append(icon(ok ? 'check' : 'warn'), h('span', { text: ok ? 'Saved' : 'Not saved' }));
      saved.className = 'set-saved show' + (ok ? '' : ' bad');
      clearTimeout(savedTimer);
      savedTimer = setTimeout(() => { saved.classList.remove('show'); }, 1400);
    }
    async function save(patch) {
      Object.assign(state, patch);
      try {
        await writeSettings(patch, Object.assign({}, loaded, state));
        Object.assign(loaded, patch);
        if (active === ctx) flashSaved(true);
      } catch (err) {
        if (active === ctx) flashSaved(false);
        toast('Couldn\'t save the setting: ' + err.message, 'error');
      }
    }

    // ---- form primitives (macOS: right-aligned labels, controls on the left edge of column 2)
    function row(label, ...controls) {
      return h('div', { class: 'set-row' }, h('div', { class: 'set-label' }, label || ''), h('div', { class: 'set-ctl' }, ...controls));
    }
    function note(text) { return h('div', { class: 'set-note', text }); }
    function sep() { return h('div', { class: 'set-sep', role: 'separator' }); }
    function checkbox(id, key, label, onChange) {
      const cb = h('input', { type: 'checkbox', id, checked: !!state[key] });
      cb.addEventListener('change', () => { save({ [key]: cb.checked }).then(() => { if (onChange) onChange(cb.checked); }); });
      return h('label', { class: 'set-check', for: id }, cb, h('span', { text: label }));
    }
    function select(id, key, options, onChange) {
      const sel = h('select', { id, class: 'set-select' }, options.map(([v, t]) => h('option', { value: v, text: t })));
      sel.value = String(state[key]);
      if (sel.selectedIndex < 0) sel.selectedIndex = 0;
      sel.addEventListener('change', () => { save({ [key]: sel.value }); if (onChange) onChange(sel.value); });
      return sel;
    }
    function labelFor(text, id) { return h('label', { for: id, text }); }
    function copyable(text, id) {
      const code = h('code', { class: 'set-code', id, text });
      const b = h('button', { type: 'button', class: 'set-mini', title: 'Copy' }, icon('copy'), h('span', { text: 'Copy' }));
      b.addEventListener('click', async () => { const ok = await copyText(text); toast(ok ? 'Copied' : 'Couldn\'t copy to the clipboard', ok ? 'success' : 'error'); });
      return h('div', { class: 'set-codebox' }, code, b);
    }
    function pushBtn(label, opts2) {
      const b = h('button', { type: 'button', class: 'set-push' + (opts2 && opts2.cls ? ' ' + opts2.cls : ''), id: opts2 && opts2.id }, label);
      if (opts2 && opts2.onClick) b.addEventListener('click', opts2.onClick);
      return b;
    }

    // ---- panes
    function finderDefaultLabel() {
      const p = (finder && finder.prefs) || {};
      const t = p.newWindowTarget || p.NewWindowTarget;
      const name = FINDER_TARGET[t] || (t && typeof t === 'string' && !/^Pf/.test(t) ? t : '');
      const path = p.newWindowPath || p.newWindowTargetPath || p.NewWindowTargetPath || '';
      if (name === 'path') return path ? 'Finder default (' + basename(String(path).replace(/^file:\/\//, '')) + ')' : 'Finder default';
      return name ? 'Finder default (' + name + ')' : 'Finder default';
    }
    // §15.7: what the cloud / network marks next to names mean (storage.js)
    function storageRow() {
      const b = h('button', { type: 'button', class: 'set-push', id: 'set-storage-legend' }, 'Where your files are…');
      b.addEventListener('click', () => { if (window.StromStorage) window.StromStorage.openLegend(); });
      return h('div', {}, b, h('div', { class: 'set-note', text: 'A cloud outline marks items synced with a cloud service, a cloud with an arrow items that are online only, a network drive items on a network share. Items on this Mac have no mark.' }));
    }
    function paneGeneral() {
      const path = h('input', { type: 'text', id: 'set-new-window-path', class: 'set-input', value: state.newWindowPath || '', placeholder: '~/Projects', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Custom folder' });
      const commitPath = () => { const v = typedPath(path.value); if (v !== (state.newWindowPath || '')) save({ newWindowPath: v }); };
      path.addEventListener('change', commitPath);
      path.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); commitPath(); } });
      const pathRow = row('', path);
      const syncPath = (v) => { pathRow.hidden = v !== 'custom'; if (v === 'custom') setTimeout(() => path.focus(), 0); };
      const nw = select('set-new-window', 'newWindow', [['finder', finderDefaultLabel()], ['home', 'Home'], ['last', 'Last folder'], ['custom', 'Custom…']], syncPath);
      pathRow.hidden = nw.value !== 'custom';
      return [
        row(labelFor('Appearance:', 'set-appearance'), select('set-appearance', 'appearance', [['system', 'System (follow the Mac)'], ['light', 'Light'], ['dark', 'Dark']])),
        row(labelFor('Look:', 'set-look'), select('set-look', 'look', [['mac', 'Mac'], ['classic', 'Classic (Windows-style)']])),
        sep(),
        row(labelFor('New windows open:', 'set-new-window'), nw),
        pathRow,
        row(labelFor('Default view:', 'set-view'), select('set-view', 'view', [['details', 'Details'], ['list', 'List'], ['icons', 'Icons']])),
        sep(),
        row('Sorting:', checkbox('set-folders-first', 'foldersFirst', 'Keep folders on top')),
        row('Opening:', checkbox('set-single-click', 'singleClick', 'Open items with a single click')),
        row('Trash:', checkbox('set-confirm-trash', 'confirmTrash', 'Ask before moving items to the Trash')),
        sep(),
        row('Storage marks:', storageRow())
      ];
    }
    // "Why are my Finder favorites missing?": what /api/finder reported (warnings, and per-file details when present)
    function diagLines(v, depth) {
      if (v === null || v === undefined || v === '') return [];
      if (typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') return [String(v)];
      if (depth > 3) return [];
      if (Array.isArray(v)) return v.slice(0, 50).flatMap((x) => diagLines(x, depth + 1));
      if (typeof v === 'object') {
        return Object.keys(v).slice(0, 30).flatMap((k) => {
          const sub = diagLines(v[k], depth + 1);
          if (!sub.length) return [];
          return sub.length === 1 && typeof v[k] !== 'object' ? [k + ': ' + sub[0]] : [k + ':'].concat(sub.map((x) => '  ' + x));
        });
      }
      return [];
    }
    function finderWhy() {
      const f = finder || {};
      const fs = String(f.favoritesStatus || '');
      const diag = f.favoritesDiag && typeof f.favoritesDiag === 'object' ? f.favoritesDiag : null;
      const d = h('details', { class: 'set-why', id: 'set-finder-why' }, h('summary', { text: 'Why are my Finder favorites missing?' }));
      const usedFile = (diag && (diag.used || (diag.tried || []).filter((t) => t && t.result && t.result !== 'not found').map((t) => t.file)[0])) || 'the favorites file';
      const SENT = {
        ok: 'Strom can read your Finder favorites. Nothing is wrong.',
        missing: 'macOS keeps no favorites file where Strom looks for it.',
        permission: 'Strom may not read the file where Finder keeps its favorites. Allow Full Disk Access for Strom in System Settings › Privacy & Security.',
        unreadable: 'The file ' + usedFile + ' has a format Strom cannot read yet.',
        undecodable: 'The file ' + usedFile + ' has a format Strom cannot read yet.',
        'n/a': 'Finder favorites are not available on this system.'
      };
      if (fs === 'ok') return d;   // nothing to explain
      d.appendChild(h('div', { class: 'set-note', id: 'set-finder-why-sentence', text: SENT[fs] || (f.available === false ? SENT['n/a'] : 'Strom reads the list of favorites that Finder keeps in your user folder. If it is missing, macOS may store it somewhere new or Strom may not be allowed to read it.') }));
      if (fs === 'permission' && f.settingsUrl) {
        const open = h('button', { type: 'button', class: 'set-push', id: 'set-finder-open-settings' }, 'Open System Settings');
        open.addEventListener('click', async () => { try { if (has('openURL')) await S().openURL(f.settingsUrl); else await api('POST', '/api/open', { path: f.settingsUrl }); } catch (err) { toast(err.message, 'error'); } });
        d.appendChild(open);
      }
      const warn = diagLines(f.warnings, 0);
      if (warn.length) d.appendChild(h('div', { class: 'set-note', text: warn.join(' ') }));
      if (diag) {
        const tried = Array.isArray(diag.tried) ? diag.tried : [];
        if (diag.dir && diag.dirStatus && diag.dirStatus !== 'ok') d.appendChild(h('div', { class: 'set-note', text: 'Folder ' + diag.dir + ': ' + diag.dirStatus + (diag.dirError ? ' (' + diag.dirError + ')' : '') }));
        if (tried.length) {
          d.appendChild(h('div', { class: 'set-note', text: 'Files Strom tried:' }));
          d.appendChild(h('ul', { class: 'set-why-list', id: 'set-finder-tried' }, tried.map((t) => h('li', { text: String((t && t.file) || '') + ' — ' + String((t && t.result) || 'unknown') + (t && t.error ? ' (' + t.error + ')' : '') }))));
        }
        const present = Array.isArray(diag.present) ? diag.present : [];
        if (present.length) {
          d.appendChild(h('div', { class: 'set-note', text: 'Files with “favorite” in the name in that folder:' }));
          d.appendChild(h('ul', { class: 'set-why-list', id: 'set-finder-present' }, present.map((n) => h('li', { text: String(n) }))));
        }
        const copy = h('button', { type: 'button', class: 'set-mini', id: 'set-finder-copy' }, icon('copy'), h('span', { text: 'Copy details' }));
        copy.addEventListener('click', async () => { const ok = await copyText(JSON.stringify(diag, null, 2)); toast(ok ? 'Details copied' : 'Couldn\'t copy to the clipboard', ok ? 'success' : 'error'); });
        d.appendChild(copy);
      }
      return d;
    }
    function paneSidebar() {
      const list = h('div', { class: 'set-pins', id: 'set-pins', role: 'list' });
      function fillPins() {
        list.textContent = '';
        const pins = hook('pins', []) || [];
        if (!pins.length) { list.appendChild(h('div', { class: 'set-pins-empty', text: 'No pins yet. Drag a folder to Quick access to pin it.' })); return; }
        for (const p of pins) {
          const rm = h('button', { type: 'button', class: 'set-pin-remove', title: 'Remove ' + (p.name || basename(p.path)) + ' from Quick access', 'aria-label': 'Remove ' + (p.name || basename(p.path)) }, icon('minus'));
          rm.addEventListener('click', async () => {
            rm.disabled = true;
            try {
              if (has('unpin')) await S().unpin(p.path);
              else if (has('removePin')) await S().removePin(p.path);
              else {
                await api('POST', '/api/pins', { pins: pins.filter((x) => x.path !== p.path).map((x) => ({ name: x.name, path: x.path })) });
                if (!reloadNoted) { reloadNoted = true; toast('Some changes apply after reload', 'info'); }
              }
              flashSaved(true);
            } catch (err) { toast('Couldn\'t remove the pin: ' + err.message, 'error'); }
            setTimeout(() => { if (active === ctx && pane === 'sidebar') fillPins(); }, 60);
          });
          list.appendChild(h('div', { class: 'set-pin', role: 'listitem', 'data-path': p.path, title: p.path },
            h('span', { class: 'set-pin-icon' }, icon('folder')),
            h('span', { class: 'set-pin-name', text: p.name || basename(p.path) }),
            h('span', { class: 'set-pin-path', text: tildify(p.path) }), rm));
        }
      }
      fillPins();
      const favNote = finder && finder.available === false ? note('Finder favorites aren\'t available on this system.') : note('Shown in the same order as in Finder\'s sidebar.');
      // sections the user hid from the sidebar (header menu › Hide section) and how to show them again
      const hid = h('div', { class: 'set-pins', id: 'set-hidden-sections', role: 'list' });
      function fillHidden() {
        hid.textContent = '';
        const hs = hook('hiddenSections', []) || [];
        if (!hs.length) { hid.appendChild(h('div', { class: 'set-pins-empty', text: 'No hidden sections.' })); return; }
        for (const sct of hs) {
          const b = h('button', { type: 'button', class: 'set-mini', 'data-section': sct.id, 'aria-label': 'Show ' + sct.label + ' in the sidebar' }, h('span', { text: 'Show' }));
          b.addEventListener('click', () => { hook('showSection', null, sct.id); flashSaved(true); setTimeout(() => { if (active === ctx && pane === 'sidebar') fillHidden(); }, 60); });
          hid.appendChild(h('div', { class: 'set-pin', role: 'listitem' }, h('span', { class: 'set-pin-name', text: sct.label }), b));
        }
      }
      fillHidden();
      return [
        row('Show in sidebar:', checkbox('set-finder-favorites', 'showFinderFavorites', 'Finder favorites')),
        row('', favNote),
        row('', finderWhy()),
        row('', checkbox('set-cloud', 'showCloud', 'Cloud storage')),
        row('', checkbox('set-volumes', 'showVolumes', 'Volumes')),
        row('', checkbox('set-tags', 'showTags', 'Tags')),
        sep(),
        row('Hidden sections:', hid),
        row('', note('Right-click a section title in the sidebar to hide it.')),
        sep(),
        row('Strom pins:', list),
        row('', note('Pins are folders you added to Quick access in Strom.'))
      ];
    }
    function paneAdvanced() {
      const sample = Date.now() - 5 * 60000;
      let absTxt = 'Absolute';
      try { absTxt = 'Absolute (' + new Intl.DateTimeFormat(LOCALE, { dateStyle: 'medium', timeStyle: 'short' }).format(sample) + ')'; } catch (_) { /* ignore */ }
      let relTxt = 'Relative (5 min ago)';
      try { relTxt = 'Relative (' + new Intl.RelativeTimeFormat(LOCALE, { numeric: 'auto', style: 'short' }).format(-5, 'minute') + ')'; } catch (_) { /* ignore */ }
      const size = h('input', { type: 'range', id: 'set-icon-size', class: 'set-range', min: '64', max: '256', step: '16', value: String(state.iconSize || 96), 'aria-label': 'Icon size' });
      const sizeVal = h('span', { class: 'set-range-val', text: (state.iconSize || 96) + ' px' });
      let sizeTimer = 0;
      size.addEventListener('input', () => {
        sizeVal.textContent = size.value + ' px';
        clearTimeout(sizeTimer);
        sizeTimer = setTimeout(() => save({ iconSize: +size.value }), 180);
      });
      size.addEventListener('change', () => { clearTimeout(sizeTimer); if (+size.value !== state.iconSize) save({ iconSize: +size.value }); });
      const dirTxt = h('span', { class: 'set-path', text: actCache && actCache.dir ? tildify(actCache.dir) : '' });
      if (!actCache || !actCache.dir) loadActions().then(() => { if (actCache && actCache.dir) dirTxt.textContent = tildify(actCache.dir); });
      const cli = (sys && sys.cli) || {};
      const cliCmd = cli.command || 'mkdir -p ~/.local/bin && ln -sf "/Applications/Strom.app/Contents/MacOS/strom-cli" ~/.local/bin/strom';
      const cliState = cli.installed === true ? note('Installed' + (cli.path ? ' at ' + tildify(cli.path) : '') + '. Use ' + quote('strom <folder>') + ' to open a folder in Strom.')
        : note('To open folders from Terminal with ' + quote('strom <folder>') + ', run this once (no administrator password needed; make sure ~/.local/bin is in your PATH):');
      return [
        row('Renaming:', checkbox('set-extension-warning', 'extensionWarning', 'Show a warning before changing an extension')),
        row(labelFor('Dates:', 'set-date'), select('set-date', 'dateStyle', [['absolute', absTxt], ['relative', relTxt]])),
        row(labelFor('Icon size:', 'set-icon-size'), h('div', { class: 'set-range-wrap' }, h('span', { class: 'set-range-cap small', 'aria-hidden': 'true' }, icon('image')), size, h('span', { class: 'set-range-cap', 'aria-hidden': 'true' }, icon('image')), sizeVal)),
        sep(),
        row('Actions:', checkbox('set-shortcuts', 'shortcutsInActions', 'Show Shortcuts in the Actions menu')),
        // examples, off by default (owner decision C-09/E-16)
        row('', checkbox('set-example-actions', 'exampleActions', 'Show the example actions Open in VS Code and Git status', () => loadActions())),
        row('', note('Git status runs git with the folder\'s own repository settings. Use it only in repositories you trust.')),
        row('', h('div', { class: 'set-inline' }, pushBtn('Reveal Actions Folder', { id: 'set-reveal-actions', onClick: revealActionsDir }), dirTxt)),
        sep(),
        document.documentElement.classList.contains('native-shell')
          ? row(labelFor('Global shortcut:', 'set-hotkey'), select('set-hotkey', 'globalHotkey', [['off', 'None'], ['ctrl-opt-cmd-s', '⌃⌥⌘S'], ['ctrl-opt-cmd-f', '⌃⌥⌘F'], ['ctrl-opt-cmd-o', '⌃⌥⌘O']]))
          : null,
        document.documentElement.classList.contains('native-shell')
          ? row('', note('Brings Strom to the front from any app. With ⇧ added, opens the folder of the front Finder window in Strom.'))
          : null,
        document.documentElement.classList.contains('native-shell') ? sep() : null,
        row('Command line:', cliState),
        cli.installed === true ? null : row('', copyable(cliCmd, 'set-cli-cmd')),
        // E6: export / import of the configuration (health.js)
        window.StromHealth ? sep() : null,
        window.StromHealth ? window.StromHealth.configRows({ row, note, pushBtn }) : null
      ];
    }
    function statusBadge(v, labels) {
      const cls = v === true ? 'ok' : (v === false ? 'bad' : 'unknown');
      return h('span', { class: 'set-status ' + cls }, h('span', { class: 'set-dot', 'aria-hidden': 'true' }), h('span', { text: v === true ? labels[0] : (v === false ? labels[1] : labels[2]) }));
    }
    function openURLButton(label, url, id) {
      const canBackend = has('openURL') || (sys && (sys.openURL === true || sys.canOpenURL === true));
      if (canBackend) {
        return pushBtn(label, { id, onClick: async () => {
          try { if (has('openURL')) await S().openURL(url); else await api('POST', '/api/open', { path: url }); }
          catch (err) { toast('Couldn\'t open System Settings: ' + err.message, 'error'); }
        } });
      }
      // A plain link: the browser hands the x-apple.systempreferences: scheme to macOS.
      return h('a', { class: 'set-push', id, href: url, rel: 'noopener' }, label);
    }
    function paneSecurity() {
      const fda = triState(sys.fullDiskAccess);
      const autoRaw = sys.automationFinder !== undefined ? sys.automationFinder : (sys.automation && sys.automation.finder !== undefined ? sys.automation.finder : sys.automation);
      const auto = autoRaw !== undefined ? triState(autoRaw) : undefined;
      const fdaHelp = fda === true
        ? 'Strom can see protected folders such as Mail, Messages and other apps\' data.'
        : 'Without it, macOS hides some folders (Mail, Messages, Safari data, other users\' files). Turn on Strom in System Settings › Privacy & Security › Full Disk Access.';
      const reset = pushBtn('Reset All Settings…', { id: 'set-reset', cls: 'danger', onClick: async () => {
        const ok = await confirmDlg({ title: 'Reset all settings?', text: 'All Strom settings return to their defaults. Your pins, actions and files are not affected.', okLabel: 'Reset' });
        if (!ok) return;
        try {
          if (has('resetSettings')) await S().resetSettings();
          else {
            await api('POST', '/api/settings', { reset: true });
            if (!reloadNoted) { reloadNoted = true; toast('Some changes apply after reload', 'info'); }
          }
          loaded = await readSettings();
          state = Object.assign({}, SET_DEFAULTS, loaded);
          show(pane, false);
          flashSaved(true);
          toast('Settings reset to defaults', 'success');
        } catch (err) { toast('Couldn\'t reset settings: ' + err.message, 'error'); }
      } });
      const out = [
        row('Full Disk Access:', h('div', { class: 'set-inline' }, statusBadge(fda, ['Allowed', 'Not allowed', 'Unknown']), h('span', { id: 'set-fda-status', class: 'tl-sr', text: fda === true ? 'granted' : (fda === false ? 'denied' : 'unknown') }))),
        row('', note(fdaHelp)),
        row('', h('div', { class: 'set-inline' }, openURLButton('Open System Settings', FDA_URL, 'set-open-fda'),
          // WP N: the steps in a native sheet with "Reveal Strom in Finder", for when the link opens only the first page
          window.stromNative && fda !== true ? pushBtn('Show Steps…', { id: 'set-fda-steps', onClick: () => window.stromNative.post({ cmd: 'fda-help' }) }) : null)),
        row('', copyable(FDA_URL, 'set-fda-url'))
      ];
      if (auto !== undefined) {
        out.push(row('Automation (Finder):', statusBadge(auto, ['Allowed', 'Not allowed', 'Unknown'])),
          row('', note('Needed to move items to the Trash with Put Back support. macOS asks the first time.')),
          auto === false ? row('', openURLButton('Open Automation Settings', AUTOMATION_URL, 'set-open-automation')) : null);
      }
      // leave guard (leaveguard.js, DESIGN §23): the synced folders Strom may write into without asking
      if (window.StromLeave) out.push(...window.StromLeave.settingsRows({ row, note, sep, h, api, toast, tildify, checkbox }));
      out.push(sep(),
        row('Downloaded files:', h('div', { class: 'set-explain' },
          h('p', null, 'When you extract an archive or copy items out of it, Strom passes the archive\'s quarantine flag on to every extracted item, like Archive Utility. Gatekeeper still checks downloaded apps and scripts before they first run.'),
          h('p', null, 'The ', quote('Remove quarantine'), ' action always asks first, because it skips that check.'))),
        row('Actions:', h('div', { class: 'set-explain' },
          h('p', null, 'Scripts run only from the actions folder, and only if they are owned by you and not writable by other users — the same applies to the folder itself. Anything else is blocked and shown with the reason.'))),
        row('Local server:', h('div', { class: 'set-explain' },
          h('p', null, 'Strom\'s window talks to a server that listens only on this Mac (127.0.0.1), uses a new random key for every launch and rejects requests from web pages and other sites.'))),
        sep(),
        row('', reset));
      return out;
    }
    function paneIntelligence() {
      const M = window.StromMind;
      if (!M || typeof M.settingsPane !== 'function') return [row('', note('Strom Mind isn\'t available in this build.'))];
      try {
        return M.settingsPane({ row, note, sep, labelFor, copyable, pushBtn, flashSaved, ctx, isActive: () => active === ctx && pane === 'intelligence', rebuild: () => { if (active === ctx && pane === 'intelligence') show('intelligence', false); } });
      } catch (err) { console.warn('[tools] intelligence pane', err); return [row('', note('Couldn\'t show the Intelligence settings: ' + err.message))]; }
    }
    function paneHealth() {
      const H = window.StromHealth;
      if (!H) return [row('', note('The health view isn\'t available.'))];
      return H.settingsPane({ row, note, sep, pushBtn, isActive: () => active === ctx && pane === 'health' });
    }
    const BUILDERS = { general: paneGeneral, sidebar: paneSidebar, advanced: paneAdvanced, privacy: paneSecurity, intelligence: paneIntelligence, health: paneHealth };
    function show(id, remember) {
      pane = id;
      if (remember) lsSet(SET_PANE_KEY, id);
      const meta = SET_PANES.find((p) => p.id === id);
      ctx.setTitle('Strom Settings — ' + meta.label);
      for (const p of SET_PANES) {
        tabEls[p.id].classList.toggle('active', p.id === id);
        tabEls[p.id].setAttribute('aria-selected', p.id === id ? 'true' : 'false');
        tabEls[p.id].tabIndex = p.id === id ? 0 : -1;
      }
      ctx.body.setAttribute('aria-labelledby', 'set-tab-' + id);
      ctx.body.dataset.pane = id;
      const changedPane = ctx.el.dataset.pane !== id;
      ctx.el.dataset.pane = id;
      const form = h('div', { class: 'set-form' });
      for (const el of BUILDERS[id]().flat()) if (el) form.appendChild(el);
      ctx.body.textContent = '';
      ctx.body.appendChild(form);
      if (resizeObs) { resizeObs.disconnect(); resizeObs.observe(form); }
      if (changedPane && remember && !reducedMotion() && typeof form.animate === 'function') {
        form.animate([{ opacity: 0, transform: 'translateY(4px)' }, { opacity: 1, transform: 'none' }], { duration: 240, easing: SPRING });
      }
    }

    // Morph the window height whenever its content changes size (pane switch, settings
    // loaded, a pane filling in its own data later) instead of jumping, like macOS Settings.
    // The observer runs after layout and before paint, so the new size never flashes. A new
    // morph starts from the live (animated) height, so fast tab switching never snaps.
    let heightAnim = null;
    let lastH = 0;
    function morphHeight() {
      const el = ctx.el;
      if (!el.isConnected) return;
      const from = heightAnim ? el.getBoundingClientRect().height : lastH;
      if (heightAnim) { heightAnim.cancel(); heightAnim = null; }
      const to = el.getBoundingClientRect().height;
      lastH = to;
      // remember each pane's real height, so the window opens at its final size next time
      if (!ctx.body.classList.contains('loading') && to > 0) lsSet(SET_H_KEY + pane, Math.round(to));
      if (!from || Math.abs(to - from) < 2 || reducedMotion() || typeof el.animate !== 'function') return;
      heightAnim = el.animate([{ height: from + 'px' }, { height: to + 'px' }], { duration: 340, easing: SPRING });
      heightAnim.onfinish = () => { heightAnim = null; };
    }
    const resizeObs = typeof ResizeObserver === 'function' ? new ResizeObserver(morphHeight) : null;

    // build immediately with defaults so the window appears at once, then fill in
    ctx.body.classList.add('loading');
    show(pane, false);
    const hint = Number(lsGet(SET_H_KEY + pane, 0)) || 0;
    if (hint > 0) ctx.el.style.minHeight = Math.min(hint, window.innerHeight - 48) + 'px';
    Promise.all([readSettings(), readSystem(), readFinder()]).then(([st, sy, fi]) => {
      if (active !== ctx) return;
      ctx.el.style.minHeight = '';
      loaded = st || {};
      sys = sy || {};
      finder = fi || {};
      state = Object.assign({}, SET_DEFAULTS, loaded);
      const focusedId = document.activeElement && ctx.el.contains(document.activeElement) ? document.activeElement.id : '';
      ctx.body.classList.remove('loading');
      show(pane, false);
      const f = focusedId && document.getElementById(focusedId);
      if (f) f.focus({ preventScroll: true }); else if (!ctx.el.contains(document.activeElement)) ctx.el.focus({ preventScroll: true });
    });
    try { ctx.el.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
  }

  // ------------------------------------------------------------------ keyboard shortcuts help
  const HELP_GROUPS = ['Navigation', 'Selection', 'Files', 'View', 'Tools'];
  function commandGroup(c) {
    if (c.group && HELP_GROUPS.includes(c.group)) return c.group;
    const id = String(c.id || '');
    if (/^(tool|tools)[-:]|^(settings|help|palette|actions|shortcuts|keyboard)/.test(id) || TOOL_COMMANDS.some((t) => t.aliases.includes(id))) return 'Tools';
    if (/select|invert|quick-filter|filter/.test(id)) return 'Selection';
    if (/^(go-|edit-address|search|new-tab|close-tab|next-tab|prev-tab|switch-|open|reveal|terminal|swap-panes|back|forward|up$)/.test(id)) return 'Navigation';
    if (/^(toggle-|view|zoom|icon-size|sizes|refresh|quicklook|quick-look|preview|sort)/.test(id)) return 'View';
    return 'Files';
  }
  // Keys that are not (or not only) commands. Shown unless a command already lists the same keys.
  const HELP_EXTRA = [
    { group: 'Navigation', label: 'Open the selected item', keys: '↵' },
    { group: 'Navigation', label: 'Enclosing Folder', keys: '⌫', cmd: 'go-up' },
    { group: 'Navigation', label: 'Switch between panes (dual pane)', keys: '⇥' },
    { group: 'Selection', label: 'Select All', keys: '⌘A', cmd: 'select-all' },
    { group: 'Selection', label: 'Extend the selection', keys: '⇧↑ / ⇧↓' },
    { group: 'Selection', label: 'Select by typing the start of a name', keys: 'a–z' },
    { group: 'Selection', label: 'Quick Filter', keys: '/', cmd: 'quick-filter' },
    { group: 'Files', label: 'New Folder', keys: 'F7', cmd: 'new-folder' },
    { group: 'Files', label: 'Move to Trash', keys: '⌦ / F8', cmd: 'trash' },
    { group: 'View', label: 'Quick Look', keys: '⌘Y', cmd: 'quicklook' },
    { group: 'View', label: 'Preview pane', keys: 'Space' },
    { group: 'Tools', label: 'Command Palette', keys: '⌘⇧P', cmd: 'palette' },
    { group: 'Tools', label: 'Settings', keys: '⌘,', cmd: 'settings' },
    { group: 'Tools', label: 'Keyboard Shortcuts', keys: 'F1 / ?', cmd: 'help' }
  ];
  const HELP_MOUSE = [
    { label: 'Open a folder in a new tab', keys: 'Middle-click' },
    { label: 'Copy instead of moving while dragging', keys: '⌥-drag' },
    { label: 'Pin a folder', keys: 'Drag a folder to Quick access' },
    { label: 'Add an item to the selection', keys: '⌘-click' },
    { label: 'Select a range', keys: '⇧-click' },
    { label: 'Select with a rectangle', keys: 'Drag on empty space' },
    { label: 'Show the context menu', keys: 'Right-click / ⌃-click' }
  ];
  const MOD_ORDER = '⌃⌥⇧⌘';
  function keycaps(spec) {
    const wrap = h('span', { class: 'help-keys' });
    String(spec || '').split(/\s+\/\s+|,\s+/).forEach((alt, i) => {
      if (i) wrap.appendChild(h('span', { class: 'help-or', text: 'or' }));
      const combo = h('span', { class: 'help-combo' });
      const chars = Array.from(alt.trim());
      const mods = chars.filter((ch) => MOD_ORDER.includes(ch)).sort((a, b) => MOD_ORDER.indexOf(a) - MOD_ORDER.indexOf(b));
      let rest = chars.filter((ch) => !MOD_ORDER.includes(ch)).join('');
      if (/^-(click|drag)$/.test(rest) && mods.length) { for (const m of mods) combo.appendChild(h('kbd', { text: m, title: MOD_NAME[m] })); combo.appendChild(document.createTextNode(rest.slice(1) === 'click' ? ' click' : ' drag')); wrap.appendChild(combo); return; }
      if (mods.length && rest.startsWith('-')) rest = rest.slice(1);
      for (const m of mods) combo.appendChild(h('kbd', { text: m, title: MOD_NAME[m] }));
      if (rest) {
        if (!mods.length && rest.length > 1 && !KEY_NAMES.test(rest) && /\w/.test(rest)) combo.appendChild(h('span', { class: 'help-gesture', text: rest }));
        else combo.appendChild(h('kbd', { text: rest.length === 1 ? rest.toUpperCase() : rest }));
      }
      wrap.appendChild(combo);
    });
    return wrap;
  }
  const MOD_NAME = { '⌘': 'Command', '⌥': 'Option', '⇧': 'Shift', '⌃': 'Control' };
  const KEY_NAMES = /^(F\d{1,2}|Space|Esc|Tab|Enter|Return|Delete|Home|End|PgUp|PgDn|a–z)$/;
  const normKeys = (k) => String(k || '').replace(/\s+/g, '').toUpperCase();

  function openHelp(opts) {
    opts = opts || {};
    const ctx = openModal({ name: 'help', title: 'Keyboard Shortcuts', icon: 'keyboard', size: 'help' });
    if (!ctx) return;
    ctx.body.classList.add('help-body');
    const input = h('input', { id: 'help-input', type: 'search', class: 'tl-input help-search', placeholder: 'Search shortcuts', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Search shortcuts', 'data-autofocus': '1' });
    input.value = opts.query || '';
    const list = h('div', { class: 'help-list', role: 'list' });
    ctx.body.append(h('div', { class: 'help-top' }, h('span', { class: 'help-search-icon', 'aria-hidden': 'true' }, icon('search')), input), list);
    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const close = btn('Close', { onClick: () => ctx.close() });
    ctx.foot.append(h('span', { class: 'help-legend', 'aria-hidden': 'true' },
      ...Object.entries(MOD_NAME).sort((a, b) => MOD_ORDER.indexOf(b[0]) - MOD_ORDER.indexOf(a[0])).map(([k, n]) => h('span', null, h('kbd', { text: k }), ' ' + n))), status, h('span', { class: 'tl-grow' }), close);

    const rows = [];
    const seen = new Set();
    let cmds = [];
    try { cmds = hook('commands', []) || []; } catch (_) { cmds = []; }
    for (const c of cmds) {
      if (!c || !c.label || !c.shortcut) continue;
      const g = commandGroup(c);
      seen.add(normKeys(c.shortcut));
      rows.push({ group: g, label: String(c.label).replace(/…$/, ''), keys: String(c.shortcut), id: String(c.id || '') });
    }
    const cmdIds = new Set(cmds.map((c) => c && String(c.id || '')));
    for (const c of TOOL_COMMANDS) {
      if (!c.shortcut || seen.has(normKeys(c.shortcut)) || c.aliases.some((x) => cmdIds.has(x))) continue;
      seen.add(normKeys(c.shortcut));
      rows.push({ group: 'Tools', label: c.label.replace(/…$/, ''), keys: c.shortcut, id: c.id });
    }
    for (const x of HELP_EXTRA) {
      // keys already listed by a command are skipped; extra keys for a known command are merged into its row
      const alts = x.keys.split(/\s+\/\s+/).filter((k) => !seen.has(normKeys(k)));
      if (!alts.length) continue;
      const same = rows.find((r) => (x.cmd && r.id === x.cmd) || labelKey(r.label) === labelKey(x.label));
      for (const k of alts) seen.add(normKeys(k));
      if (same) same.keys += ' / ' + alts.join(' / ');
      else rows.push({ group: x.group, label: x.label, keys: alts.join(' / '), id: '' });
    }
    for (const x of HELP_MOUSE) rows.push({ group: 'Mouse', label: x.label, keys: x.keys, id: '', mouse: true });

    const sections = [];
    for (const g of [...HELP_GROUPS, 'Mouse']) {
      const mine = rows.filter((r) => r.group === g);
      if (!mine.length) continue;
      const head = h('div', { class: 'help-group', role: 'presentation' }, g === 'Mouse' ? icon('mouse') : null, h('span', { text: g === 'Mouse' ? 'Mouse & Trackpad' : g }));
      const els = mine.map((r) => {
        const el = h('div', { class: 'help-row' + (r.mouse ? ' mouse' : ''), role: 'listitem', 'data-group': g, 'data-cmd': r.id || null },
          h('span', { class: 'help-label', text: r.label }), keycaps(r.keys));
        el._search = fold(r.label + ' ' + r.keys + ' ' + g + ' ' + r.keys.replace(/⌘/g, ' cmd command ').replace(/⌥/g, ' alt option ').replace(/⇧/g, ' shift ').replace(/⌃/g, ' ctrl control ')).join('');
        return el;
      });
      list.appendChild(head);
      for (const el of els) list.appendChild(el);
      sections.push({ head, els });
    }
    const empty = h('div', { class: 'tl-empty', text: 'No shortcuts match.', hidden: true });
    list.appendChild(empty);

    function filter() {
      const words = fold(input.value.trim()).join('').split(/\s+/).filter(Boolean);
      let shown = 0;
      for (const s of sections) {
        let any = false;
        for (const el of s.els) {
          const on = words.every((w) => el._search.includes(w));
          el.hidden = !on;
          if (on) { any = true; shown++; }
        }
        s.head.hidden = !any;
      }
      empty.hidden = shown > 0;
      status.textContent = words.length ? count(shown, 'shortcut') : '';
    }
    input.addEventListener('input', filter);
    filter();
  }


  // ------------------------------------------------------------------ about (§13: version, privacy, licenses)
  const ABOUT_ICON = '<defs><linearGradient id="tl-about-bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5AA9FF"/><stop offset="1" stop-color="#0A64D8"/></linearGradient>' +
    '<linearGradient id="tl-about-fd" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#FFD86B"/><stop offset="1" stop-color="#F2AE1C"/></linearGradient></defs>' +
    '<rect x="6" y="6" width="116" height="116" rx="26" fill="url(#tl-about-bg)"/>' +
    '<path d="M26 44a8 8 0 0 1 8-8h20l8 8h32a8 8 0 0 1 8 8v36a8 8 0 0 1-8 8H34a8 8 0 0 1-8-8z" fill="#E2A31B"/>' +
    '<path d="M26 56a8 8 0 0 1 8-8h60a8 8 0 0 1 8 8v32a8 8 0 0 1-8 8H34a8 8 0 0 1-8-8z" fill="url(#tl-about-fd)"/>' +
    '<path d="M64 60v26M64 70l-9-7M64 76l9-7" stroke="#fff" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" fill="none"/>';
  const DEFAULT_LICENSES = [{ name: 'Go standard library', license: 'BSD-3-Clause', url: 'https://go.dev/LICENSE' }];

  function openAbout() {
    const ctx = openModal({ name: 'about', title: 'About Strom', size: 'about', hideFoot: true });
    if (!ctx) return;
    ctx.el.classList.add('about-window');
    ctx.titleEl.classList.add('tl-sr');
    const closeBtn = ctx.head.querySelector('.modal-close');
    closeBtn.classList.add('set-close');
    ctx.head.classList.add('set-head');
    ctx.body.classList.add('about-body');
    const art = document.createElementNS(SVGNS, 'svg');
    art.setAttribute('viewBox', '0 0 128 128');
    art.setAttribute('class', 'about-icon');
    art.setAttribute('aria-hidden', 'true');
    art.innerHTML = ABOUT_ICON; // constant markup
    const ver = h('div', { class: 'about-version', id: 'about-version', text: 'Version …' });
    const copy = h('div', { class: 'about-copyright', id: 'about-copyright' });
    const privacy = h('section', { class: 'about-section', 'aria-labelledby': 'about-privacy-h' },
      h('h3', { id: 'about-privacy-h', text: 'Privacy' }),
      h('p', { id: 'about-privacy', text: 'Strom runs on this Mac. The window talks only to Strom\'s own engine at 127.0.0.1. Strom connects to anything else only when you turn it on: update checks (GitHub), a model server you set up, or a cloud model with your own key.' }));
    const licList = h('ul', { class: 'about-licenses', id: 'about-licenses', 'aria-label': 'Acknowledgements' });
    const acks = h('section', { class: 'about-section', 'aria-labelledby': 'about-acks-h' },
      h('h3', { id: 'about-acks-h', text: 'Acknowledgements' }),
      h('p', { text: 'Strom is built with the following software:' }), licList);
    ctx.body.append(art, h('div', { class: 'about-name', text: 'Strom' }), ver, copy, privacy, acks);

    function fill(sys) {
      sys = sys || {};
      const v = sys.version || 'dev';
      let build = String(sys.build || sys.buildNumber || sys.commit || '');
      if (build === '0') build = ''; // unset in dev builds
      ver.textContent = 'Version ' + v + (build ? ' (' + build + ')' : '');
      copy.textContent = sys.copyright || ('Copyright © ' + new Date().getFullYear() + ' The Strom authors');
      licList.textContent = '';
      const lics = Array.isArray(sys.licenses) && sys.licenses.length ? sys.licenses : DEFAULT_LICENSES;
      for (const l of lics) {
        const name = String((l && (l.name || l.module || l.package)) || 'Unknown');
        const kind = String((l && (l.license || l.spdx || l.type)) || '');
        const head = h('span', { class: 'about-lic-head' }, h('span', { class: 'about-lic-name', text: name + (l && l.version ? ' ' + l.version : '') }), kind ? h('span', { class: 'about-lic-kind', text: kind }) : null);
        let item;
        if (l && l.text) {
          item = h('li', { class: 'about-license' }, h('details', null, h('summary', null, head), h('pre', { class: 'about-lic-text', tabindex: '0', text: String(l.text) })));
        } else {
          item = h('li', { class: 'about-license' }, head, l && l.url ? h('span', { class: 'about-lic-url', text: String(l.url) }) : null);
        }
        licList.appendChild(item);
      }
    }
    fill({});
    readSystem().then((sys) => { if (active === ctx) fill(sys); });
    try { ctx.el.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
  }

  // ------------------------------------------------------------------ Connect to Server (⌘K, §15.3)
  const CONNECT_SCHEMES = ['smb', 'afp', 'nfs'];   // the shares Finder mounts; Strom hands the address to macOS and makes no connection itself
  const CONNECT_MAX_RECENT = 10;
  // "nas.local/share" → "smb://nas.local/share" (like Finder); → {url} or {error}
  function normalizeServerURL(raw) {
    let v = String(raw || '').trim();
    if (!v) return { error: 'Enter a server address, e.g. smb://server/share' };
    if (!/^[a-z][a-z0-9+.-]*:/i.test(v)) v = 'smb://' + v.replace(/^\/+/, '');
    const m = /^([a-z][a-z0-9+.-]*):\/\/([^/?#\s]+)/i.exec(v);
    if (!m) return { error: 'That doesn’t look like a server address' };
    const scheme = m[1].toLowerCase();
    if (!CONNECT_SCHEMES.includes(scheme)) return { error: `“${scheme}://” isn’t supported. Use smb, afp or nfs.` };
    if (/[\s\u0000-\u001f]/.test(v)) return { error: 'The address can’t contain spaces or control characters' };
    return { url: scheme + v.slice(m[1].length) };
  }
  // smb://user:secret@host/share → smb://user@host/share. A password typed into the address is for this one
  // connection: the engine hands it to macOS on stdin (AD-9). It is never kept in the recent servers (the
  // preferences file) or shown again; macOS asks for it next time. The engine applies the same rule.
  function withoutPassword(url) {
    const m = /^((?:[a-z][a-z0-9+.-]*:\/\/)?)([^/?#]*)([\s\S]*)$/i.exec(String(url || ''));
    const at = m[2].lastIndexOf('@');
    if (at < 0) return m[0];
    return m[1] + m[2].slice(0, at).split(':')[0] + m[2].slice(at) + m[3];
  }
  function recentServers() {
    const st = hook('settings', {}) || {};
    return (Array.isArray(st.recentServers) ? st.recentServers : []).filter((x) => typeof x === 'string' && x)
      .map(withoutPassword).filter((x, i, all) => all.indexOf(x) === i).slice(0, CONNECT_MAX_RECENT);
  }
  function saveRecentServers(list) {
    hook('setSettings', null, { recentServers: list.map(withoutPassword).slice(0, CONNECT_MAX_RECENT) });
  }
  // Puts a connected address first in the recent servers; returns it as it may be shown (no password).
  function rememberServer(url) {
    const shown = withoutPassword(url);
    saveRecentServers([shown, ...recentServers().filter((x) => x !== shown)]);
    return shown;
  }

  function openConnect() {
    const ctx = openModal({ name: 'connect', title: 'Connect to Server', icon: 'server', size: 'sm' });
    if (!ctx) return;
    const input = h('input', {
      id: 'connect-url', type: 'text', class: 'tl-input', spellcheck: 'false', autocomplete: 'off', autocapitalize: 'off',
      placeholder: 'smb://server/share', 'aria-describedby': 'connect-hint', 'data-autofocus': 'select'
    });
    const err = h('div', { class: 'connect-error', role: 'alert', hidden: true });
    const hint = h('div', { id: 'connect-hint', class: 'connect-hint',
      text: 'smb://, afp:// or nfs://. macOS asks for the name and password and mounts the share; it then appears under Volumes.' });
    const list = h('ul', { class: 'connect-recent', role: 'listbox', 'aria-label': 'Recent servers', tabindex: '-1' });
    const recentHead = h('div', { class: 'connect-recent-head' }, h('span', { class: 'tl-label', text: 'Recent servers' }));
    const clearBtn = btn('Clear', { cls: 'connect-clear', title: 'Forget all recent servers' });
    recentHead.appendChild(clearBtn);
    const goBtn = btn('Connect', { primary: true, id: 'connect-go' });
    const cancelBtn = btn('Cancel', { onClick: () => ctx.close() });

    function showError(msg) { err.textContent = msg || ''; err.hidden = !msg; input.setAttribute('aria-invalid', msg ? 'true' : 'false'); }
    function renderRecent() {
      const items = recentServers();
      list.textContent = '';
      recentHead.hidden = list.hidden = !items.length;
      items.forEach((u, i) => {
        const pick = h('button', { type: 'button', class: 'connect-item', role: 'option', 'aria-selected': 'false', title: 'Double-click to connect', dataset: { url: u } },
          icon('server'), h('span', { class: 'connect-url', text: u }));
        const del = h('button', { type: 'button', class: 'connect-remove', 'aria-label': 'Remove ' + u, title: 'Remove from recent servers' }, icon('close'));
        pick.addEventListener('click', () => {
          input.value = u; showError('');
          list.querySelectorAll('.connect-item').forEach((b) => b.setAttribute('aria-selected', b === pick ? 'true' : 'false'));
        });
        pick.addEventListener('dblclick', () => { input.value = u; connect(); });
        pick.addEventListener('keydown', (e) => {
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            const all = [...list.querySelectorAll('.connect-item')];
            const next = all[all.indexOf(pick) + (e.key === 'ArrowDown' ? 1 : -1)];
            if (next) { next.focus(); next.click(); }
          } else if (e.key === 'Enter') { e.preventDefault(); input.value = u; connect(); }
          else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); del.click(); }
        });
        del.addEventListener('click', () => {
          saveRecentServers(recentServers().filter((x) => x !== u));
          renderRecent();
          const all = list.querySelectorAll('.connect-item');
          (all[Math.min(i, all.length - 1)] || input).focus();
        });
        list.appendChild(h('li', { class: 'connect-row', role: 'presentation' }, pick, del));
      });
    }
    async function connect() {
      if (ctx.busy) return;
      const n = normalizeServerURL(input.value);
      if (n.error) { showError(n.error); input.focus(); return; }
      showError('');
      ctx.setBusy(true);
      goBtn.disabled = true;
      try {
        await api('POST', '/api/connect', { url: n.url });
      } catch (e) {
        ctx.setBusy(false); goBtn.disabled = false;
        showError(e.status === 501 ? 'Connecting to servers is only available on macOS.' : (e.message || 'Couldn’t connect'));
        input.focus();
        return;
      }
      const shown = rememberServer(n.url);
      ctx.setBusy(false);
      ctx.close();
      toast(`Connecting to ${shown}… The server appears under Volumes once it’s mounted.`, 'info');
    }
    clearBtn.addEventListener('click', () => { saveRecentServers([]); renderRecent(); input.focus(); });
    goBtn.addEventListener('click', connect);
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); connect(); }
      else if (e.key === 'ArrowDown') { const first = list.querySelector('.connect-item'); if (first) { e.preventDefault(); first.focus(); first.click(); } }
    });
    input.addEventListener('input', () => showError(''));

    ctx.body.append(field('Server address', input), err, hint, recentHead, list);
    ctx.foot.append(h('span', { class: 'tl-grow' }), cancelBtn, goBtn);
    renderRecent();
    const recent = recentServers();
    if (recent.length) input.value = recent[0];
    setTimeout(() => { try { input.focus(); input.select(); } catch (_) { /* ignore */ } }, 0);
  }

  // ------------------------------------------------------------------ folder rules (§16.4)
  const RULE_FIELDS = [
    { id: 'name', label: 'Name' }, { id: 'ext', label: 'Extension' }, { id: 'kind', label: 'Kind' },
    { id: 'size', label: 'Size' }, { id: 'age', label: 'Age (days since added or changed)' },
    { id: 'added', label: 'Date added' }, { id: 'tag', label: 'Tag' },
    { id: 'taken', label: 'Date taken' }, { id: 'width', label: 'Width (pixels)' }, { id: 'height', label: 'Height (pixels)' },
    { id: 'duration', label: 'Duration' }
  ];
  const RULE_STR_OPS = [['is', 'is'], ['isNot', 'is not'], ['contains', 'contains'], ['startsWith', 'starts with'], ['endsWith', 'ends with'], ['matches', 'matches pattern']];
  const RULE_OPS = {
    name: RULE_STR_OPS, ext: RULE_STR_OPS, tag: RULE_STR_OPS,
    kind: [['is', 'is'], ['isNot', 'is not']],
    size: [['gt', 'is larger than'], ['lt', 'is smaller than']],
    age: [['gt', 'is older than'], ['lt', 'is newer than']],
    added: [['is', 'is'], ['gt', 'is after'], ['lt', 'is before']],
    taken: [['is', 'is'], ['isNot', 'is not'], ['gt', 'is after'], ['lt', 'is before']],
    width: [['gt', 'is greater than'], ['lt', 'is less than']],
    height: [['gt', 'is greater than'], ['lt', 'is less than']],
    duration: [['gt', 'is longer than'], ['lt', 'is shorter than']]
  };
  const RULE_KINDS = ['image', 'video', 'audio', 'pdf', 'document', 'text', 'archive', 'diskimage', 'installer', 'application', 'code', 'folder'];
  const RULE_PLACEHOLDER = { name: 'Screenshot*', ext: 'pdf, png', tag: 'Red', size: '10 MB', age: '30', added: 'today or 2026-11-01', taken: '2026-01-01', width: '1920', height: '1080', duration: '90 or 1:30' };
  const RULE_UNIT = { age: 'days', width: 'px', height: 'px', duration: 'sec' };
  const RULE_ACTIONS = [
    ['move', 'Move to folder'], ['copy', 'Copy to folder'], ['rename', 'Rename'], ['tag', 'Add tags'], ['untag', 'Remove tags'],
    ['extract', 'Extract archive'], ['compress', 'Compress (zip)'], ['shortcut', 'Run shortcut'], ['script', 'Run script'], ['trash', 'Move to Trash'],
    ['propose-place', 'Propose a place (Strom Mind)']   // §19.11
  ];
  const RULE_ACTION_LABEL = Object.fromEntries(RULE_ACTIONS);
  // §19.11 iPhone Inbox: the folder is created on Save (when iCloud Drive is set up) and the editor explains how to use it
  const IPHONE_INBOX = '~/Library/Mobile Documents/com~apple~CloudDocs/Strom Inbox';
  const isIphoneInbox = (f) => tildify(String(f || '')).replace(/\/+$/, '') === IPHONE_INBOX;
  const IPHONE_INBOX_HELP = [
    'Strom creates the folder “Strom Inbox” in iCloud Drive when you save this rule.',
    'On your iPhone or iPad: in Photos, Camera scans or any app, tap Share › Save to Files › iCloud Drive › Strom Inbox.',
    'When a file arrives on this Mac, Strom Mind proposes the folder it belongs in (Proposals Inbox). Nothing moves until you accept, unless you turn on auto-file below.'
  ];
  const RULE_TEMPLATES = [
    { key: 'screenshots', label: 'Screenshots → Pictures/Screenshots/{YYYY}-{MM}', rule: {
      name: 'Screenshots', folder: '~/Desktop', match: 'all',
      conditions: [{ field: 'name', op: 'startsWith', value: 'Screenshot' }, { field: 'ext', op: 'is', value: 'png' }],
      actions: [{ type: 'move', to: '~/Pictures/Screenshots/{YYYY}-{MM}' }] } },
    { key: 'archives', label: 'Downloads: archives → extract and trash the archive', rule: {
      name: 'Extract downloaded archives', folder: '~/Downloads', match: 'all',
      conditions: [{ field: 'ext', op: 'is', value: 'zip' }],
      actions: [{ type: 'extract' }, { type: 'trash' }] } },
    { key: 'old', label: 'Downloads older than 30 days → Trash', rule: {
      name: 'Clean up old downloads', folder: '~/Downloads', match: 'all', applyTo: 'all',
      conditions: [{ field: 'age', op: 'gt', value: '30' }],
      actions: [{ type: 'trash' }] } },
    { key: 'invoices', label: 'PDF invoices → Documents/Invoices/{YYYY}', rule: {
      name: 'PDF invoices', folder: '~/Downloads', match: 'all',
      conditions: [{ field: 'ext', op: 'is', value: 'pdf' }, { field: 'name', op: 'contains', value: 'invoice' }],
      actions: [{ type: 'move', to: '~/Documents/Invoices/{YYYY}' }] } },
    { key: 'photos', label: 'Photos → Pictures/{TY}/{TY}-{TM}', rule: {
      name: 'Sort photos by date taken', folder: '~/Downloads', match: 'any',
      conditions: [{ field: 'kind', op: 'is', value: 'image' }],
      actions: [{ type: 'move', to: '~/Pictures/{TY}/{TY}-{TM}' }] } },
    // §19.11: files arriving from the iPhone (iCloud Drive) get a Mind "place" proposal; filed only when accepted
    { key: 'iphone', label: 'iPhone Inbox (iCloud Drive) → ask Strom Mind for the best place', rule: {
      name: 'iPhone Inbox', folder: IPHONE_INBOX, match: 'any',
      conditions: [{ field: 'name', op: 'matches', value: '*' }],
      actions: [{ type: 'propose-place' }] } }
  ];
  const clone = (o) => JSON.parse(JSON.stringify(o));

  function openRules(opts) {
    opts = opts || {};
    const tabRules = h('button', { type: 'button', class: 'tl-seg on', id: 'rules-tab-rules', role: 'tab', 'aria-selected': 'true', text: 'Rules' });
    const tabLog = h('button', { type: 'button', class: 'tl-seg', id: 'rules-tab-log', role: 'tab', 'aria-selected': 'false', text: 'Log' });
    const seg = h('div', { class: 'tl-segs rules-tabs', role: 'tablist', 'aria-label': 'View' }, tabRules, tabLog);
    const ctx = openModal({ name: 'rules', title: 'Folder Rules', icon: 'bolt', size: 'lg', headExtra: seg });
    if (!ctx) return;
    ctx.body.classList.add('rules-body');

    let rules = [];          // saved rules (server state)
    let editing = null;      // working copy of the selected rule
    let editingIsNew = false;
    let dirty = false;
    let shortcuts = [], scripts = [];

    const listEl = h('div', { class: 'rule-list', role: 'list', 'aria-label': 'Rules' });
    const tplSel = h('select', { id: 'rule-template', class: 'tl-select', 'aria-label': 'New rule' },
      h('option', { value: '', text: 'New Rule…' }), h('option', { value: 'blank', text: 'Empty rule' }),
      ...RULE_TEMPLATES.map((t) => h('option', { value: t.key, text: t.label })));
    const side = h('div', { class: 'rule-side' }, listEl, tplSel);
    const editor = h('div', { class: 'rule-editor' });
    const rulesPane = h('div', { class: 'rules-pane' }, side, editor);
    const logPane = h('div', { class: 'rules-log', hidden: true });
    ctx.body.append(rulesPane, logPane);

    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const delBtn = btn('Delete', { id: 'rule-delete', cls: 'subtle', icon: 'trash' });
    const testBtn = btn('Test', { id: 'rule-test', title: 'Show what the rule would do now, without changing anything' });
    const runBtn = btn('Run Now', { id: 'rule-run', icon: 'play', title: 'Apply the rule to every matching item now' });
    const saveBtn = btn('Save', { id: 'rule-save', primary: true });
    const closeBtn = btn('Close', { onClick: () => ctx.close() });
    ctx.foot.append(delBtn, status, h('span', { class: 'tl-grow' }), closeBtn, testBtn, runBtn, saveBtn);

    function setStatus(msg, err) { status.textContent = msg || ''; status.classList.toggle('error', !!err); }
    function setDirty(d) { dirty = d; saveBtn.disabled = !editing || !dirty; }

    // ---- data
    async function load(selectId) {
      listEl.textContent = '';
      listEl.appendChild(spinner('Loading rules…'));
      try {
        const [r, acts] = await Promise.all([api('GET', '/api/rules'), loadActions()]);
        rules = (r && r.rules) || [];
        shortcuts = ((acts && acts.actions) || []).filter((a) => a.source === 'shortcut').map((a) => a.id.replace(/^shortcut:/, ''));
        scripts = ((acts && acts.actions) || []).filter((a) => a.source === 'script' && !blockedReason(a)).map((a) => ({ id: a.id, name: a.name }));
      } catch (err) {
        listEl.textContent = '';
        listEl.appendChild(h('div', { class: 'tl-empty error', text: 'Couldn\'t load the rules: ' + err.message }));
        return;
      }
      if (active !== ctx) return;
      // a new rule the user started while the list was loading (template or Empty rule) stays in the editor
      if (editing && editingIsNew) { renderList(); }
      else {
        const sel = rules.find((x) => x.id === selectId) || rules[0] || null;
        if (sel) select(sel.id, true); else { editing = null; editingIsNew = false; renderList(); renderEditor(); }
      }
      if (opts.template) { newFrom(opts.template); opts.template = null; }
    }
    async function saveAll(list) {
      const res = await api('POST', '/api/rules', { rules: list });
      rules = (res && res.rules) || list;
      return rules;
    }

    // ---- list
    function renderList() {
      listEl.textContent = '';
      const shown = rules.slice();
      if (editing && editingIsNew) shown.push(editing);
      if (!shown.length) listEl.appendChild(h('div', { class: 'tl-empty', text: 'No rules yet. Start from a template below.' }));
      for (const r of shown) {
        const isNew = editingIsNew && r === editing;
        const toggle = h('input', { type: 'checkbox', class: 'rule-toggle', checked: !!r.enabled, disabled: isNew, 'aria-label': 'Enable ' + (r.name || 'rule'), title: isNew ? 'Save the rule first' : (r.enabled ? 'Enabled' : 'Disabled') });
        toggle.addEventListener('click', (e) => e.stopPropagation());
        toggle.addEventListener('change', () => setEnabled(r.id, toggle.checked, toggle));
        const row = h('div', { class: 'rule-row' + (editing && editing.id === r.id ? ' on' : '') + (r.enabled ? '' : ' off'), role: 'listitem', tabindex: '0', 'data-id': r.id || '' },
          toggle,
          h('span', { class: 'rule-row-text' },
            h('span', { class: 'rule-row-name', text: (r.name || 'Untitled rule') + (isNew ? ' (not saved)' : '') }),
            h('span', { class: 'rule-row-folder', text: tildify(r.folder || '') })));
        row.addEventListener('click', () => { if (!isNew) select(r.id); });
        row.addEventListener('keydown', (e) => { if ((e.key === 'Enter' || e.key === ' ') && e.target === row) { e.preventDefault(); if (!isNew) select(r.id); } });
        listEl.appendChild(row);
      }
    }
    // An enabled rule that applies to all items handles the items already in its folder on its next run, at once
    // (the engine keeps no baseline for it, §16.4): turning one on, or saving a new or changed enabled All-items rule,
    // asks first, like Run Now, and says how many items match right now.
    const appliesToAll = (r) => !!(r && r.enabled && r.applyTo === 'all');
    // The engine forgets which items a rule already handled whenever its stored definition changes — any field,
    // the name included — and handles them all again (rules_engine save): so an enabled All-items rule asks
    // before any changed version of it is saved, not only when it is switched to All items.
    const ruleDef = (r) => JSON.stringify(r, (k, v) => (k === 'enabledAt' ? undefined
      : v && typeof v === 'object' && !Array.isArray(v) ? Object.keys(v).sort().reduce((o, x) => { o[x] = v[x]; return o; }, {}) : v));
    const sameRule = (a, b) => !!(a && b) && ruleDef(a) === ruleDef(b);
    async function confirmAllItems(r, title, okLabel) {
      let n = '';
      try {
        const res = await api('POST', '/api/rules/test', { rule: Object.assign({}, r, { applyTo: 'all' }) });
        const k = ((res && res.matches) || []).length;
        n = k ? (res.truncated ? 'More than ' + count(k, 'item') : count(k, 'item')) + ' in the folder match it now. ' : 'No items in the folder match it right now. ';
      } catch (err) { n = ''; }
      return confirmDlg({ title: title + ' ' + quote(r.name || 'this rule') + '?', text: n + 'The rule applies to all items: it handles the matching items already in the folder right away, and new ones from now on. You can undo each run with ⌘Z.', okLabel });
    }
    async function setEnabled(id, on, toggle) {
      if (dirty && editing && editing.id === id) { toggle.checked = !on; setStatus('Save or discard your changes first.', true); return; }
      const r = Object.assign({}, rules.find((x) => x.id === id), { enabled: on });
      if (on && appliesToAll(r)) {
        toggle.disabled = true;
        const ok = await confirmAllItems(r, 'Turn on', 'Turn On');
        toggle.disabled = false;
        if (!ok) { toggle.checked = false; setStatus('The rule stays off.'); return; }
      }
      const next = rules.map((x) => (x.id === id ? Object.assign({}, x, { enabled: on }) : x));
      try {
        await saveAll(next);
        if (editing && editing.id === id) { editing = clone(rules.find((r) => r.id === id)); renderEditor(); }
        renderList();
        setStatus(!on ? 'Rule disabled' : appliesToAll(r) ? 'Rule enabled — it applies to all matching items, including existing ones' : 'Rule enabled — it applies to items added from now on');
      } catch (err) { toggle.checked = !on; setStatus(err.message, true); }
    }
    async function confirmDiscard() {
      if (!dirty) return true;
      return confirmDlg({ title: 'Discard changes?', text: 'The changes to ' + quote(editing.name || 'this rule') + ' haven\'t been saved.', okLabel: 'Discard' });
    }
    async function select(id, force) {
      if (!force && editing && editing.id === id && !editingIsNew) return;
      if (!force && !(await confirmDiscard())) return;
      const r = rules.find((x) => x.id === id);
      editing = r ? clone(r) : null; editingIsNew = false;
      setDirty(false); renderList(); renderEditor(); setStatus('');
    }
    async function newFrom(key) {
      if (!(await confirmDiscard())) return;
      const t = RULE_TEMPLATES.find((x) => x.key === key);
      const base = t ? clone(t.rule) : { name: '', folder: tildify(current() || '~'), match: 'all', conditions: [{ field: 'name', op: 'contains', value: '' }], actions: [{ type: 'move', to: '' }] };
      editing = Object.assign({ id: '', enabled: false, recursive: false, applyTo: 'new' }, base);
      editingIsNew = true;
      setDirty(true); renderList(); renderEditor();
      setStatus(t ? 'Check the folders, then Save and enable the rule.' : 'Describe the rule, then Save.');
      const nm = editor.querySelector('#rule-name'); if (nm) { nm.focus(); nm.select(); }
    }
    tplSel.addEventListener('change', () => { const v = tplSel.value; tplSel.value = ''; if (v) newFrom(v === 'blank' ? '' : v); });

    // ---- editor
    function opsFor(field) { return RULE_OPS[field] || RULE_STR_OPS; }
    function sel(cls, options, value, label) {
      const s = h('select', { class: 'tl-select ' + cls, 'aria-label': label });
      for (const [v, t] of options) s.appendChild(h('option', { value: v, text: t, selected: v === value }));
      if (value !== undefined && ![...s.options].some((o) => o.value === value)) s.value = options.length ? options[0][0] : '';
      return s;
    }
    function condRow(c, i) {
      const fieldSel = sel('rule-cond-field', RULE_FIELDS.map((f) => [f.id, f.label]), c.field, 'Field');
      const opSel = sel('rule-cond-op', opsFor(c.field), c.op, 'Operator');
      if (opSel.value !== c.op) c.op = opSel.value;
      let valEl;
      if (c.field === 'kind') {
        valEl = sel('rule-cond-value', RULE_KINDS.map((k) => [k, k[0].toUpperCase() + k.slice(1)]), String(c.value || ''), 'Kind');
        if (!c.value) c.value = valEl.value;
      } else {
        valEl = h('input', { type: 'text', class: 'tl-input rule-cond-value', value: c.value === undefined || c.value === null ? '' : String(c.value), placeholder: RULE_PLACEHOLDER[c.field] || '', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Value' });
      }
      const unit = RULE_UNIT[c.field] ? h('span', { class: 'rule-unit', text: RULE_UNIT[c.field] }) : null;
      const rm = h('button', { type: 'button', class: 'tl-btn sm subtle rule-remove', 'aria-label': 'Remove condition', title: 'Remove condition', disabled: editing.conditions.length < 2 }, icon('minus'));
      fieldSel.addEventListener('change', () => { c.field = fieldSel.value; c.op = opsFor(c.field)[0][0]; c.value = ''; changed(true); });
      opSel.addEventListener('change', () => { c.op = opSel.value; changed(false); });
      valEl.addEventListener(valEl.tagName === 'SELECT' ? 'change' : 'input', () => { c.value = valEl.value; changed(false); });
      rm.addEventListener('click', () => { editing.conditions.splice(i, 1); changed(true); });
      return h('div', { class: 'rule-cond', 'data-index': String(i) }, fieldSel, opSel, valEl, unit, rm);
    }
    function actRow(a, i) {
      const typeSel = sel('rule-act-type', RULE_ACTIONS, a.type, 'Action');
      const parts = [];
      const input = (key, ph, label) => {
        const el = h('input', { type: 'text', class: 'tl-input rule-act-' + key, value: key === 'tags' ? (a.tags || []).join(', ') : (a[key] || ''), placeholder: ph, spellcheck: 'false', autocomplete: 'off', 'aria-label': label });
        el.addEventListener('input', () => {
          if (key === 'tags') a.tags = el.value.split(',').map((x) => x.trim()).filter(Boolean); else a[key] = el.value;
          changed(false);
        });
        return el;
      };
      switch (a.type) {
        case 'move': case 'copy': parts.push(input('to', '~/Documents/Sorted/{YYYY}', 'Destination folder')); break;
        case 'extract': case 'compress': parts.push(input('to', 'Same folder (or a destination folder)', 'Destination folder (optional)')); break;
        case 'rename': parts.push(input('mask', '{YYYY}-{MM}-{DD} {name}', 'New name (the extension is kept)')); break;
        case 'tag': case 'untag': parts.push(input('tags', 'Red, Invoices', 'Tags')); break;
        case 'shortcut': {
          const opts2 = shortcuts.map((n) => [n, n]);
          if (a.shortcut && !shortcuts.includes(a.shortcut)) opts2.unshift([a.shortcut, a.shortcut + ' (not found)']);
          if (!opts2.length) parts.push(h('span', { class: 'rule-note', text: 'No shortcuts found in the Shortcuts app.' }));
          else {
            const s = sel('rule-act-shortcut', opts2, a.shortcut, 'Shortcut');
            if (!a.shortcut) a.shortcut = s.value;
            s.addEventListener('change', () => { a.shortcut = s.value; changed(false); });
            parts.push(s);
          }
          break;
        }
        case 'script': {
          const opts2 = scripts.map((x) => [x.id, x.name]);
          if (a.script && !scripts.some((x) => x.id === a.script)) opts2.unshift([a.script, a.script.replace(/^script:/, '') + ' (not found)']);
          if (!opts2.length) parts.push(h('span', { class: 'rule-note', text: 'No scripts in the actions folder.' }));
          else {
            const s = sel('rule-act-script', opts2, a.script, 'Script');
            if (!a.script) a.script = s.value;
            s.addEventListener('change', () => { a.script = s.value; changed(false); });
            parts.push(s);
          }
          break;
        }
        case 'trash': parts.push(h('span', { class: 'rule-note', text: 'Can be undone and put back from the Trash.' })); break;
        case 'propose-place': {
          const id = 'rule-act-autofile-' + i;
          const cb = h('input', { type: 'checkbox', id, class: 'rule-act-autofile', checked: !!a.autoFile });
          cb.addEventListener('change', () => { if (cb.checked) { a.autoFile = true; a.minConfidence = 0.9; } else { delete a.autoFile; delete a.minConfidence; } changed(false); });
          parts.push(h('span', { class: 'rule-note', text: 'Strom Mind suggests a folder in the Proposals inbox; the file moves only when you accept.' }),
            h('label', { class: 'tl-check', for: id }, cb, h('span', { text: 'Auto-file when confidence ≥ 0.9' })));
          break;
        }
      }
      if (['move', 'copy', 'rename', 'extract', 'compress'].includes(a.type)) {
        const cf = sel('rule-act-conflict', [['keepboth', 'If it exists: keep both'], ['replace', 'If it exists: replace (old one to Trash)'], ['skip', 'If it exists: skip']], a.conflict || 'keepboth', 'If the name exists');
        cf.addEventListener('change', () => { a.conflict = cf.value; changed(false); });
        parts.push(cf);
      }
      const rm = h('button', { type: 'button', class: 'tl-btn sm subtle rule-remove', 'aria-label': 'Remove action', title: 'Remove action', disabled: editing.actions.length < 2 }, icon('minus'));
      typeSel.addEventListener('change', () => {
        const keep = { type: typeSel.value };
        if (a.conflict) keep.conflict = a.conflict;
        editing.actions[i] = keep;
        changed(true);
      });
      rm.addEventListener('click', () => { editing.actions.splice(i, 1); changed(true); });
      return h('div', { class: 'rule-act', 'data-index': String(i) }, typeSel, h('span', { class: 'rule-act-params' }, parts), rm);
    }
    let preview = null;
    function changed(rerender) {
      setDirty(true);
      if (preview) { preview.remove(); preview = null; }
      if (rerender) renderEditor();
      updateButtons();
    }
    function updateButtons() {
      delBtn.disabled = !editing;
      testBtn.disabled = !editing;
      runBtn.disabled = !editing;
      saveBtn.disabled = !editing || !dirty;
    }
    function renderEditor() {
      editor.textContent = '';
      preview = null;
      updateButtons();
      if (!editing) {
        editor.appendChild(h('div', { class: 'tl-empty rule-empty' },
          h('p', { text: 'Folder rules sort, rename, tag or clean up files automatically when they appear in a folder — while Strom is running.' }),
          h('p', { text: 'Choose a template from “New Rule…” to start.' })));
        return;
      }
      const r = editing;
      const name = h('input', { id: 'rule-name', type: 'text', class: 'tl-input', value: r.name || '', placeholder: 'Rule name', autocomplete: 'off' });
      const rowPart = (cls) => listEl.querySelector('.rule-row[data-id="' + CSS.escape(r.id || '') + '"] ' + cls);
      name.addEventListener('input', () => { r.name = name.value; setDirty(true); const el = rowPart('.rule-row-name'); if (el) el.textContent = (name.value || 'Untitled rule') + (editingIsNew ? ' (not saved)' : ''); });
      const folder = h('input', { id: 'rule-folder', type: 'text', class: 'tl-input mono', value: r.folder || '', placeholder: '~/Downloads', spellcheck: 'false', autocomplete: 'off' });
      folder.addEventListener('input', () => { r.folder = folder.value; changed(false); const el = rowPart('.rule-row-folder'); if (el) el.textContent = tildify(folder.value); });
      const useCur = btn('Use Current Folder', { cls: 'sm subtle', onClick: () => { const c = current(); if (c) { folder.value = tildify(c); folder.dispatchEvent(new Event('input')); } } });
      const rec = check('rule-recursive', 'Include subfolders', r.recursive);
      rec.input.addEventListener('change', () => { r.recursive = rec.input.checked; changed(false); });
      const applySel = sel('rule-applyto', [['new', 'New items only'], ['all', 'All items, also existing ones']], r.applyTo || 'new', 'Apply to');
      applySel.id = 'rule-applyto';
      applySel.addEventListener('change', () => { r.applyTo = applySel.value; changed(false); });
      const matchSel = sel('rule-match', [['all', 'all'], ['any', 'any']], r.match || 'all', 'Match');
      matchSel.id = 'rule-match';
      matchSel.addEventListener('change', () => { r.match = matchSel.value; changed(false); });

      const conds = h('div', { class: 'rule-conds' }, (r.conditions || []).map(condRow));
      const addCond = btn('Add Condition', { cls: 'sm subtle', id: 'rule-add-cond', onClick: () => { r.conditions.push({ field: 'name', op: 'contains', value: '' }); changed(true); } });
      addCond.disabled = r.conditions.length >= 20;
      const acts = h('div', { class: 'rule-acts' }, (r.actions || []).map(actRow));
      const addAct = btn('Add Action', { cls: 'sm subtle', id: 'rule-add-act', onClick: () => {
        const at = r.actions.length && r.actions[r.actions.length - 1].type === 'trash' ? r.actions.length - 1 : r.actions.length;
        r.actions.splice(at, 0, { type: 'tag', tags: [] }); changed(true);
      } });
      addAct.disabled = r.actions.length >= 20;

      editor.append(
        h('div', { class: 'rule-grid' },
          field('Name', name),
          h('div', { class: 'rule-folder-row' }, field('Folder', folder), useCur),
          h('div', { class: 'rule-opts' }, rec.el, field('Apply to', applySel))),
        isIphoneInbox(r.folder) ? h('div', { class: 'rule-section rule-help', id: 'rule-iphone-help', role: 'note', 'aria-label': 'How the iPhone Inbox works' },
          h('div', { class: 'rule-section-head' }, h('span', { text: 'How the iPhone Inbox works' })),
          IPHONE_INBOX_HELP.map((t) => h('p', { class: 'rule-hint', text: t }))) : null,
        h('div', { class: 'rule-section' },
          h('div', { class: 'rule-section-head' }, h('span', { text: 'If' }), matchSel, h('span', { text: 'of these conditions are met:' })),
          conds, addCond),
        h('div', { class: 'rule-section' },
          h('div', { class: 'rule-section-head' }, h('span', { text: 'Do the following:' })),
          acts, addAct,
          h('p', { class: 'rule-hint', text: 'In folders and names you can use {YYYY} {MM} {DD} (date added), {T} {TY} {TM} {TD} (date taken, or modified when unknown), {name} and {ext}. Rename sets the name without the extension (the extension is kept) and also accepts the Multi-Rename tokens like [N], [T] and [W]x[H]; [C] is the first number that gives a free name.' })));
    }

    // ---- buttons
    // The iPhone Inbox folder does not exist until someone creates it: create it (not "Strom Inbox 2") inside iCloud Drive.
    // Asked without 404 probes: /api/places lists iCloud Drive only when it exists (in the Cloud section since
    // 1.3.0, before that in Quick access), its listing shows the Inbox. Found by its folder, not by section or icon.
    async function ensureIphoneInbox() {
      const places = await api('GET', '/api/places');
      const drive = ((places && places.sections) || []).flatMap((x) => x.items || [])
        .find((x) => x && !x.pinned && /\/Library\/Mobile Documents\/com~apple~CloudDocs$/.test(x.path || ''));
      if (!drive) throw new Error('iCloud Drive isn\'t set up on this Mac, so the Strom Inbox can\'t be created. Turn on iCloud Drive in System Settings › your name › iCloud, or choose another folder.');
      const name = basename(IPHONE_INBOX);
      const listing = await api('GET', '/api/list?hidden=1&path=' + encodeURIComponent(drive.path));
      const have = ((listing && listing.entries) || []).find((e) => e.name === name);
      if (have && have.isDir) return false;
      if (have) throw new Error('“' + name + '” in iCloud Drive is not a folder.');
      await api('POST', '/api/mkdir', { path: drive.path, name });
      return true;
    }
    async function persistEditing() {
      if (isIphoneInbox(editing.folder) && await ensureIphoneInbox()) toast('Created “Strom Inbox” in iCloud Drive', 'success');
      const r = clone(editing);
      const next = editingIsNew ? rules.concat([r]) : rules.map((x) => (x.id === r.id ? r : x));
      const before = new Set(rules.map((x) => x.id));
      const saved = await saveAll(next);
      const s = editingIsNew ? saved.find((x) => !before.has(x.id)) : saved.find((x) => x.id === r.id);
      editing = clone(s || saved[saved.length - 1]); editingIsNew = false;
      setDirty(false); renderList(); renderEditor();
      return editing;
    }
    saveBtn.addEventListener('click', async () => {
      if (!editing) return;
      // an enabled All-items rule that is new, switched to All items, or changed in any way starts handling the
      // existing items once saved
      const before = editingIsNew ? null : rules.find((x) => x.id === editing.id);
      if (appliesToAll(editing) && !sameRule(editing, before) && !(await confirmAllItems(clone(editing), 'Save', 'Save'))) { setStatus('Not saved.'); return; }
      ctx.setBusy(true); setStatus('Saving…');
      try { await persistEditing(); setStatus(editing.enabled ? 'Saved — the rule is active' : 'Saved. Turn the rule on in the list to activate it.'); }
      catch (err) { setStatus(err.message, true); }
      finally { ctx.setBusy(false); updateButtons(); }
    });
    testBtn.addEventListener('click', async () => {
      if (!editing) return;
      ctx.setBusy(true); setStatus('Testing…');
      try {
        const res = await api('POST', '/api/rules/test', { rule: Object.assign({}, editing, { applyTo: 'all' }) });
        showPreview(res);
      } catch (err) { setStatus(err.message, true); }
      finally { ctx.setBusy(false); updateButtons(); }
    });
    function showPreview(res) {
      if (preview) preview.remove();
      const matches = (res && res.matches) || [];
      const tbody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
      for (const m of matches.slice(0, 500)) {
        const steps = (m.actions || []).map((x) => (RULE_ACTION_LABEL[x.type] || x.type) + (x.target ? ': ' + tildify(x.target) : '') + (x.error ? ' — ' + x.error : '')).join(' · ');
        tbody.appendChild(h('div', { class: 'rule-preview-row' + ((m.actions || []).some((x) => x.error) ? ' bad' : ''), role: 'row', 'data-path': m.path },
          h('span', { class: 'rule-preview-name', role: 'cell', text: basename(m.path), title: m.path }),
          h('span', { class: 'rule-preview-steps', role: 'cell', text: steps })));
      }
      if (!matches.length) tbody.appendChild(h('div', { class: 'tl-empty', text: 'No items in the folder match the conditions right now.' }));
      preview = h('div', { class: 'rule-preview' },
        h('div', { class: 'rule-section-head' }, h('span', { text: 'Test — nothing was changed' })),
        h('div', { class: 'tl-table', role: 'table', 'aria-label': 'Test result' }, tbody));
      editor.appendChild(preview);
      preview.scrollIntoView({ block: 'nearest' });
      setStatus(matches.length ? count(matches.length, 'item') + ' would be processed' + (res.truncated ? ' (more not shown)' : '') : 'No matching items');
    }
    runBtn.addEventListener('click', async () => {
      if (!editing) return;
      const ok = await confirmDlg({ title: 'Run ' + quote(editing.name || 'this rule') + ' now?', text: 'The rule is applied to every matching item in the folder, including existing ones. You can undo it with ⌘Z.', okLabel: 'Run Now' });
      if (!ok) return;
      ctx.setBusy(true); setStatus('Running…');
      try {
        if (dirty || editingIsNew) await persistEditing();
        const res = await api('POST', '/api/rules/run', { id: editing.id });
        const errs = ((res && res.results) || []).filter((x) => x.error);
        setStatus(res.processed ? count(res.processed, 'item') + ' processed' + (errs.length ? ', ' + count(errs.length, 'error') + ' (see Log)' : '') : 'No matching items', errs.length > 0);
        refreshAll();
      } catch (err) { setStatus(err.message, true); }
      finally { ctx.setBusy(false); updateButtons(); }
    });
    delBtn.addEventListener('click', async () => {
      if (!editing) return;
      if (editingIsNew) { editing = null; editingIsNew = false; setDirty(false); select((rules[0] || {}).id, true); return; }
      if (!(await confirmDlg({ title: 'Delete ' + quote(editing.name || 'this rule') + '?', text: 'Files the rule already processed are not affected.', okLabel: 'Delete' }))) return;
      try {
        await saveAll(rules.filter((x) => x.id !== editing.id));
        editing = null; setDirty(false);
        select((rules[0] || {}).id, true);
        if (!rules.length) { renderList(); renderEditor(); }
        setStatus('Rule deleted');
      } catch (err) { setStatus(err.message, true); }
    });

    // ---- log
    async function showLog() {
      logPane.textContent = '';
      logPane.appendChild(spinner('Loading the log…'));
      let entries = [];
      try { const res = await api('GET', '/api/rules/log'); entries = (res && res.entries) || []; }
      catch (err) { logPane.textContent = ''; logPane.appendChild(h('div', { class: 'tl-empty error', text: err.message })); return; }
      if (active !== ctx) return;
      logPane.textContent = '';
      if (!entries.length) { logPane.appendChild(h('div', { class: 'tl-empty', text: 'No rule has run since Strom started.' })); return; }
      const tbody = h('div', { class: 'tl-tbody', role: 'rowgroup' });
      for (const e of entries) {
        tbody.appendChild(h('div', { class: 'rule-log-row' + (e.error ? ' bad' : ''), role: 'row', 'data-path': e.path },
          h('span', { class: 'rule-log-time', role: 'cell', text: fmtDate(e.time) }),
          h('span', { class: 'rule-log-rule', role: 'cell', text: e.rule }),
          h('span', { class: 'rule-log-file', role: 'cell', text: basename(e.path), title: e.path }),
          h('span', { class: 'rule-log-what', role: 'cell', text: (RULE_ACTION_LABEL[e.action] || e.action) + (e.target ? ' → ' + tildify(e.target) : '') + (e.error ? ' — ' + e.error : '') })));
      }
      logPane.appendChild(h('div', { class: 'tl-table', role: 'table', 'aria-label': 'Rule log' }, tbody));
    }
    function showTab(log) {
      tabRules.classList.toggle('on', !log); tabLog.classList.toggle('on', log);
      tabRules.setAttribute('aria-selected', String(!log)); tabLog.setAttribute('aria-selected', String(log));
      rulesPane.hidden = log; logPane.hidden = !log;
      for (const b of [delBtn, testBtn, runBtn, saveBtn]) b.hidden = log;
      setStatus('');
      if (log) showLog();
    }
    tabRules.addEventListener('click', () => showTab(false));
    tabLog.addEventListener('click', () => showTab(true));

    renderEditor();
    if (opts.log) showTab(true);
    load(opts.id);
  }


  // ------------------------------------------------------------------ undo history (§17.3)
  const SOURCE_BADGE = { rule: 'Rule', action: 'Action' };
  function relTime(iso) {
    const ms = typeof iso === 'number' ? iso : Date.parse(iso);
    if (!ms || isNaN(ms)) return '';
    const r = has('formatDateRelative') ? hook('formatDateRelative', null, ms) : null;
    return r ? String(r) : fmtDate(ms);
  }
  function openHistory() {
    const ctx = openModal({ name: 'history', title: 'Undo History', icon: 'history', size: 'md' });
    if (!ctx) return;
    ctx.body.classList.add('history-body');
    const intro = h('p', { class: 'history-intro', text: 'Select a step to undo it together with every step after it. Newest steps are at the top.' });
    const listEl = h('div', { class: 'history-list', role: 'listbox', 'aria-label': 'Undo steps', tabindex: '0' });
    ctx.body.append(intro, listEl);
    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const undoBtn = btn('Undo', { id: 'history-undo', primary: true, icon: 'undo', disabled: true });
    ctx.foot.append(status, h('span', { class: 'tl-grow' }), btn('Close', { onClick: () => ctx.close() }), undoBtn);

    let items = [];
    let selId = null;
    const rows = new Map();
    const selIndex = () => items.findIndex((x) => x.id === selId);
    function paint() {
      const k = selIndex();
      items.forEach((it, i) => {
        const r = rows.get(it.id);
        if (!r) return;
        const on = it.id === selId;
        r.classList.toggle('selected', on);
        r.classList.toggle('will-undo', k >= 0 && i <= k);
        r.setAttribute('aria-selected', on ? 'true' : 'false');
      });
      if (k >= 0) listEl.setAttribute('aria-activedescendant', rows.get(selId).id); else listEl.removeAttribute('aria-activedescendant');
      const n = k + 1;
      undoBtn.disabled = ctx.busy || n < 1;
      undoBtn.lastChild.textContent = n > 1 ? 'Undo ' + num(n) + ' Steps' : 'Undo';
      if (!ctx.busy) {
        status.classList.remove('error');
        status.textContent = !items.length ? '' : n < 1 ? count(items.length, 'step') + ' can be undone' : n === 1 ? 'This step will be undone' : 'These ' + num(n) + ' steps will be undone';
      }
    }
    function render(list) {
      items = (list || []).slice();
      if (selId !== null && !items.some((x) => x.id === selId)) selId = null;
      listEl.textContent = '';
      rows.clear();
      if (!items.length) {
        listEl.appendChild(h('div', { class: 'tl-empty', text: 'Nothing to undo.' }));
        paint();
        return;
      }
      for (const it of items) {
        const paths = (it.paths || []).filter(Boolean);
        const badge = SOURCE_BADGE[it.source];
        const row = h('div', { class: 'history-row', role: 'option', id: 'hist-' + it.id, 'data-id': String(it.id), 'aria-selected': 'false',
          title: paths.length ? paths.map(tildify).join('\n') : null },
          h('span', { class: 'history-label', text: it.label || 'Change' }),
          badge ? h('span', { class: 'history-badge src-' + it.source, text: badge }) : null,
          h('span', { class: 'history-time', text: relTime(it.time) }),
          paths.length ? h('span', { class: 'history-paths', text: paths.map(basename).join(', ') }) : null);
        row.addEventListener('click', () => { selId = it.id; paint(); });
        row.addEventListener('dblclick', () => { selId = it.id; paint(); doUndo(); });
        rows.set(it.id, row);
        listEl.appendChild(row);
      }
      paint();
    }
    listEl.addEventListener('keydown', (e) => {
      if (!items.length) return;
      let k = selIndex();
      if (e.key === 'ArrowDown') k = Math.min(items.length - 1, k + 1);
      else if (e.key === 'ArrowUp') k = Math.max(0, k - 1);
      else if (e.key === 'Home') k = 0;
      else if (e.key === 'End') k = items.length - 1;
      else if (e.key === 'Enter') { e.preventDefault(); if (selId !== null) doUndo(); return; }
      else return;
      e.preventDefault();
      selId = items[k].id;
      paint();
      const r = rows.get(selId);
      if (r) r.scrollIntoView({ block: 'nearest' });
    });
    async function load() {
      if (has('undoItems') && hook('undoItems', null)) render(hook('undoItems', []));
      try { const r = await api('GET', '/api/undo'); if (active === ctx) render((r && r.items) || []); }
      catch (err) { if (active === ctx) { listEl.textContent = ''; listEl.appendChild(h('div', { class: 'tl-empty error', text: 'Couldn’t load the undo history: ' + err.message })); } }
    }
    async function doUndo() {
      const k = selIndex();
      if (k < 0 || ctx.busy) return;
      const it = items[k];
      // the newest step shown now: a job or rule that adds a step while the dialog is open makes the engine refuse (409)
      const top = items[0].id;
      if (k > 0) {
        const ok = await confirmDlg({ title: 'Undo ' + num(k + 1) + ' steps?', text: 'This undoes ' + quote(it.label) + ' and the ' + count(k, 'step') + ' after it, newest first.', okLabel: 'Undo ' + num(k + 1) + ' Steps' });
        if (!ok) return;
      }
      ctx.setBusy(true); undoBtn.disabled = true;
      status.textContent = 'Undoing…';
      let r;
      try {
        if (has('undoTo')) r = await S().undoTo(it.id, top);
        else { r = await api('POST', '/api/undo', { id: it.id, top }); refreshAll(); }
      } catch (err) { r = { ok: false, error: err.message, undone: [] }; }
      ctx.setBusy(false);
      if (active !== ctx) return;
      selId = null;
      await load();
      if (r && r.ok === false) { status.textContent = (r.undone && r.undone.length ? 'Undid ' + count(r.undone.length, 'step') + ', then stopped: ' : '') + (r.error || 'Undo failed'); status.classList.add('error'); }
      else status.textContent = 'Undone: ' + ((r && r.undone) || []).join(', ');
    }
    undoBtn.addEventListener('click', doUndo);
    const onUndo = (e) => { if (active === ctx && !ctx.busy) render((e && e.detail) || []); };
    window.addEventListener('strom:undo', onUndo);
    ctx.onClose = () => window.removeEventListener('strom:undo', onUndo);
    listEl.dataset.autofocus = '1';
    load();
  }


  // ------------------------------------------------------------------ workspaces (§17.4)
  function openWorkspaceDlg(opts) {
    opts = opts || {};
    const list = hook('workspaces', []) || [];
    const editing = opts.id ? list.find((w) => w.id === opts.id) : null;
    if (opts.id && !editing) { toast('This workspace no longer exists', 'error'); return; }
    const ctx = openModal({ name: 'workspace', title: editing ? 'Rename Workspace' : 'Save Tabs as Workspace', icon: 'tabs', size: 'sm' });
    if (!ctx) return;
    const set = editing ? null : hook('tabSet', null);
    const suggested = editing ? editing.name : (basename(current()) || 'Workspace');
    const name = h('input', { id: 'ws-name', type: 'text', class: 'tl-input', value: suggested, maxlength: '80', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const note = h('div', { class: 'tl-note warn ws-note', hidden: true });
    ctx.body.classList.add('ws-body');
    ctx.body.append(field('Name', name), note);
    if (set) {
      const panes = (set.panes || []).filter((p) => p.tabs.length);
      const box = h('div', { class: 'ws-tabs', role: 'list', 'aria-label': 'Tabs to save' });
      panes.forEach((p, i) => {
        if (panes.length > 1) box.appendChild(h('div', { class: 'ws-pane', text: i ? 'Right pane' : 'Left pane' }));
        p.tabs.forEach((t, k) => box.appendChild(h('div', { class: 'ws-tab' + (k === p.active ? ' active' : ''), role: 'listitem', title: t.path },
          entryIcon({ path: t.path, name: basename(t.path), isDir: true }), h('span', { class: 'ws-tab-name', text: basename(t.path) || t.path }), h('span', { class: 'ws-tab-path', text: tildify(dirname(t.path)) }))));
      });
      const n = panes.reduce((a, p) => a + p.tabs.length, 0);
      ctx.body.append(h('div', { class: 'tl-label', text: count(n, 'tab') + (set.dual ? ' in two panes' : '') + ' will be saved' }), box);
    }
    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const saveBtn = btn(editing ? 'Rename' : 'Save', { id: 'ws-save', primary: true });
    ctx.foot.append(status, h('span', { class: 'tl-grow' }), btn('Cancel', { onClick: () => ctx.close() }), saveBtn);
    const clash = () => { const v = name.value.trim().toLowerCase(); return list.find((w) => w !== editing && String(w.name).toLowerCase() === v) || null; };
    function check() {
      const v = name.value.trim();
      const c = clash();
      note.hidden = !c;
      note.textContent = c ? (editing ? 'Another workspace already has this name.' : 'A workspace with this name exists — it will be replaced with the current tabs.') : '';
      saveBtn.disabled = ctx.busy || !v || (editing && !!c) || (!editing && !(set && set.panes.some((p) => p.tabs.length)));
      saveBtn.lastChild.textContent = editing ? 'Rename' : (c ? 'Replace' : 'Save');
    }
    async function save() {
      check();
      if (saveBtn.disabled) return;
      const v = name.value.trim();
      let next;
      if (editing) next = list.map((w) => (w.id === editing.id ? Object.assign({}, w, { name: v }) : w));
      else {
        const c = clash();
        const body = { dual: !!set.dual, panes: set.panes.filter((p) => p.tabs.length) };
        if (c) next = list.map((w) => (w === c ? Object.assign({}, w, body, { name: v }) : w));
        else {
          if (list.length >= 50) { status.textContent = 'You can keep up to 50 workspaces — delete one first.'; status.classList.add('error'); return; }
          next = list.concat([Object.assign({ name: v, created: Date.now() }, body)]);
        }
      }
      ctx.setBusy(true); saveBtn.disabled = true; status.classList.remove('error'); status.textContent = 'Saving…';
      try {
        if (has('saveWorkspaces')) await S().saveWorkspaces(next);
        else await api('POST', '/api/workspaces', { workspaces: next });
        ctx.setBusy(false);
        ctx.close();
        toast(editing ? 'Renamed to ' + quote(v) : 'Saved workspace ' + quote(v), 'success');
      } catch (err) {
        ctx.setBusy(false);
        status.textContent = err.message; status.classList.add('error'); check();
      }
    }
    name.addEventListener('input', check);
    name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); save(); } });
    saveBtn.addEventListener('click', save);
    check();
  }

  // ------------------------------------------------------------------ smart folders (§17.5)
  const SMART_KINDS = [['image', 'Images'], ['video', 'Movies'], ['audio', 'Music'], ['pdf', 'PDF'], ['document', 'Documents'], ['text', 'Text'],
    ['archive', 'Archives'], ['application', 'Apps'], ['code', 'Code'], ['folder', 'Folders']];
  const SMART_DAYS = [['', 'Any time'], ['1', 'Today'], ['7', 'Last 7 days'], ['30', 'Last 30 days'], ['90', 'Last 3 months'], ['365', 'Last year']];
  function parseSizeText(t) {
    const m = /^\s*(\d+(?:[.,]\d+)?)\s*(b|bytes?|k|kb|m|mb|g|gb|t|tb)?\s*$/i.exec(String(t || ''));
    if (!m) return null;
    const mult = { b: 1, byte: 1, bytes: 1, k: 1e3, kb: 1e3, m: 1e6, mb: 1e6, g: 1e9, gb: 1e9, t: 1e12, tb: 1e12 }[(m[2] || 'mb').toLowerCase()];
    return Math.round(parseFloat(m[1].replace(',', '.')) * mult);
  }
  function sizeText(n) {
    if (!n) return '';
    for (const [u, f] of [['GB', 1e9], ['MB', 1e6], ['KB', 1e3]]) if (n >= f && n % (f / 10) === 0) return (n / f) + ' ' + u;
    return n + ' bytes';
  }
  function openSmart(opts) {
    opts = opts || {};
    const list = hook('smartFolders', []) || [];
    const editing = opts.id ? list.find((x) => x.id === opts.id) : null;
    if (opts.id && !editing) { toast('This Smart Folder no longer exists', 'error'); return; }
    if (editing && (editing.meaning || editing.tree) && OPENERS['smart-meaning']) { OPENERS['smart-meaning'](opts); return; }   // §22: made from meaning or the tree (organize.js)
    const ctx = openModal({ name: 'smart', title: editing ? 'Edit Smart Folder' : 'New Smart Folder', icon: 'smart', size: 'md' });
    if (!ctx) return;
    const src = editing || { name: opts.query ? opts.query : '', scope: opts.scope ? tildify(opts.scope) : '~', query: opts.query || '', contents: !!opts.contents, kinds: [], tags: [], modifiedWithinDays: null, sizeMin: null };
    const name = h('input', { id: 'smart-name', type: 'text', class: 'tl-input', value: src.name || '', maxlength: '80', placeholder: 'e.g. Recent PDFs', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const scope = h('input', { id: 'smart-scope', type: 'text', class: 'tl-input mono', value: src.scope ? tildify(src.scope) : '~', placeholder: '~/Documents', spellcheck: 'false', autocomplete: 'off' });
    const useCur = btn('Use Current Folder', { cls: 'sm subtle', onClick: () => { const c = current(); if (c && !isArchivePath(c)) { scope.value = tildify(c); upd(); } } });
    const query = h('input', { id: 'smart-query', type: 'text', class: 'tl-input', value: src.query || '', placeholder: 'Name contains… (leave empty to match by the criteria below)', spellcheck: 'false', autocomplete: 'off' });
    const contents = check('smart-contents', 'Search inside files (Spotlight)', !!src.contents);
    const kindBox = h('div', { class: 'smart-kinds', role: 'group', 'aria-label': 'Kinds' });
    const kinds = new Set(src.kinds || []);
    for (const [k, label] of SMART_KINDS) {
      const b = h('button', { type: 'button', class: 'smart-kind' + (kinds.has(k) ? ' on' : ''), 'data-kind': k, 'aria-pressed': kinds.has(k) ? 'true' : 'false', text: label });
      b.addEventListener('click', () => { if (kinds.has(k)) kinds.delete(k); else kinds.add(k); b.classList.toggle('on', kinds.has(k)); b.setAttribute('aria-pressed', kinds.has(k) ? 'true' : 'false'); upd(); });
      kindBox.appendChild(b);
    }
    const tags = h('input', { id: 'smart-tags', type: 'text', class: 'tl-input', value: (src.tags || []).join(', '), placeholder: 'Red, Work', spellcheck: 'false', autocomplete: 'off' });
    const days = h('select', { id: 'smart-date', class: 'tl-select' }, SMART_DAYS.map(([v, t]) => h('option', { value: v, text: t, selected: String(src.modifiedWithinDays || '') === v })));
    if (src.modifiedWithinDays && !SMART_DAYS.some(([v]) => v === String(src.modifiedWithinDays))) days.appendChild(h('option', { value: String(src.modifiedWithinDays), text: 'Last ' + count(src.modifiedWithinDays, 'day'), selected: true }));
    const size = h('input', { id: 'smart-size', type: 'text', class: 'tl-input', value: sizeText(src.sizeMin), placeholder: 'e.g. 10 MB', spellcheck: 'false', autocomplete: 'off' });
    ctx.body.classList.add('smart-body');
    ctx.body.append(
      field('Name', name),
      h('div', { class: 'smart-row' }, field('Search in', scope), useCur),
      field('Name or text', query), contents.el,
      h('div', { class: 'tl-label', text: 'Kind (any of)' }), kindBox,
      h('div', { class: 'smart-grid' }, field('Tags (any of)', tags), field('Modified', days), field('At least', size)),
      h('p', { class: 'smart-hint', text: 'Smart Folders are saved searches: they always show the current matches. On a Mac they use Spotlight.' }));
    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const delBtn = editing ? btn('Delete', { id: 'smart-delete', cls: 'subtle', icon: 'trash' }) : null;
    const saveBtn = btn(editing ? 'Save' : 'Save and Show', { id: 'smart-save', primary: true });
    ctx.foot.append(...[delBtn, status, h('span', { class: 'tl-grow' }), btn('Cancel', { onClick: () => ctx.close() }), saveBtn].filter(Boolean));
    function collect() {
      const sz = size.value.trim() ? parseSizeText(size.value) : null;
      return {
        name: name.value.trim(), scope: scope.value.trim() || '~', query: query.value.trim(), contents: contents.input.checked,
        kinds: SMART_KINDS.map(([k]) => k).filter((k) => kinds.has(k)),
        tags: tags.value.split(',').map((x) => x.trim()).filter(Boolean),
        modifiedWithinDays: days.value ? +days.value : null, sizeMin: sz
      };
    }
    function upd() {
      const c = collect();
      let err = '';
      if (size.value.trim() && c.sizeMin === null) err = 'Enter a size like 500 KB or 10 MB';
      else if (!/^(~|\/)/.test(c.scope)) err = 'The folder must be a full path (or start with ~)';
      else if (c.contents && !c.query) err = 'Searching inside files needs a search text';
      else if (!c.query && !c.kinds.length && !c.tags.length && !c.modifiedWithinDays && !c.sizeMin) err = 'Add a search text or at least one criterion';
      size.classList.toggle('invalid', !!size.value.trim() && c.sizeMin === null);
      status.textContent = err; status.classList.toggle('error', !!err);
      saveBtn.disabled = ctx.busy || !!err || !c.name;
      return !err && c.name;
    }
    for (const el of [name, scope, query, tags, size]) el.addEventListener('input', upd);
    for (const el of [contents.input, days]) el.addEventListener('change', upd);
    for (const el of [name, scope, query, tags, size]) el.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); save(); } });
    async function persist(next) {
      if (has('saveSmartFolders')) return S().saveSmartFolders(next);
      const r = await api('POST', '/api/smart', { smart: next });
      return (r && r.smart) || next;
    }
    async function save() {
      if (!upd()) return;
      const c = collect();
      // a name that is already taken gets a number ("Invoices 2") instead of a second identical entry
      const taken = new Set(list.filter((x) => !editing || x.id !== editing.id).map((x) => String(x.name || '').trim().toLowerCase()));
      if (taken.has(c.name.toLowerCase())) { let n = 2; while (taken.has((c.name + ' ' + n).toLowerCase())) n++; c.name = c.name + ' ' + n; }
      const before = new Set(list.map((x) => x.id));
      const next = editing ? list.map((x) => (x.id === editing.id ? Object.assign({}, x, c) : x)) : list.concat([c]);
      ctx.setBusy(true); saveBtn.disabled = true; status.classList.remove('error'); status.textContent = 'Saving…';
      try {
        const saved = await persist(next) || [];
        const it = editing ? saved.find((x) => x.id === editing.id) : saved.find((x) => !before.has(x.id));
        ctx.setBusy(false);
        ctx.close();
        if (it && has('openSmart')) hook('openSmart', null, it.id);
        toast((editing ? 'Saved Smart Folder ' : 'Created Smart Folder ') + quote(c.name), 'success');
      } catch (err) {
        ctx.setBusy(false);
        status.textContent = err.message; status.classList.add('error'); upd();
      }
    }
    saveBtn.addEventListener('click', save);
    if (delBtn) delBtn.addEventListener('click', async () => {
      if (!(await confirmDlg({ title: 'Delete Smart Folder ' + quote(editing.name) + '?', text: 'Only the saved search is deleted; the files it finds are not touched.', okLabel: 'Delete' }))) return;
      try { await persist(list.filter((x) => x.id !== editing.id)); ctx.close(); toast('Deleted Smart Folder ' + quote(editing.name)); }
      catch (err) { status.textContent = err.message; status.classList.add('error'); }
    });
    upd();
  }


  // ------------------------------------------------------------------ disk usage map (§17.7)
  const USAGE_KINDS = [['folder', 'Folders'], ['image', 'Images'], ['video', 'Movies'], ['audio', 'Music'], ['archive', 'Archives & disk images'], ['app', 'Apps & packages'], ['other', 'Other']];
  function usageKind(n) {
    if (n.other) return 'other';
    if (n.dir) return 'folder';
    const dot = n.name.lastIndexOf('.');
    const e = { name: n.name, ext: dot > 0 ? n.name.slice(dot + 1).toLowerCase() : '', isDir: false, isPackage: !!n.package };
    const id = window.StromIcons ? window.StromIcons.forEntry(e) : '';
    return { 'ft-image': 'image', 'ft-video': 'video', 'ft-audio': 'audio', 'ft-archive': 'archive', 'ft-disk-image': 'archive', 'ft-app': 'app', 'ft-package': 'app' }[id] || (n.package ? 'app' : 'other');
  }
  // squarified treemap algorithm of values (desc) into the rect → [{x, y, w, h}]
  function squarify(values, x, y, w, h) {
    const out = new Array(values.length);
    const total = values.reduce((a, v) => a + v, 0);
    if (!total || w <= 0 || h <= 0) return values.map(() => ({ x, y, w: 0, h: 0 }));
    const scale = (w * h) / total;
    const areas = values.map((v) => v * scale);
    let i = 0;
    const worst = (sum, min, max, side) => Math.max((side * side * max) / (sum * sum), (sum * sum) / (side * side * min));
    while (i < areas.length) {
      const side = Math.min(w, h);
      let j = i, sum = 0, min = Infinity, max = 0, prev = Infinity;
      while (j < areas.length) {
        const a = areas[j];
        const s2 = sum + a, mn = Math.min(min, a), mx = Math.max(max, a);
        const wr = worst(s2, mn, mx, side);
        if (j > i && wr > prev) break;
        sum = s2; min = mn; max = mx; prev = wr; j++;
      }
      // lay out areas[i..j) along the shorter side
      const thick = sum / side;
      let off = 0;
      for (let k = i; k < j; k++) {
        const len = areas[k] / thick;
        out[k] = w >= h ? { x, y: y + off, w: thick, h: len } : { x: x + off, y, w: len, h: thick };
        off += len;
      }
      if (w >= h) { x += thick; w -= thick; } else { y += thick; h -= thick; }
      i = j;
    }
    return out;
  }
  function openUsage(opts) {
    opts = opts || {};
    const rootPath = opts.path || current();
    const ctx = openModal({ name: 'usage', title: 'Disk Usage', icon: 'usage', size: 'xl' });
    if (!ctx) return;
    ctx.body.classList.add('usage-body');
    const crumbs = h('nav', { id: 'usage-crumbs', class: 'usage-crumbs', 'aria-label': 'Folder path' });
    const upBtn = btn('', { cls: 'sm subtle usage-up', icon: 'up', title: 'Zoom out (⌫)' });
    upBtn.setAttribute('aria-label', 'Zoom out');
    const refreshBtn = btn('', { cls: 'sm subtle', icon: 'refresh', title: 'Recalculate' });
    refreshBtn.setAttribute('aria-label', 'Recalculate');
    const info = h('span', { class: 'usage-info', 'aria-live': 'polite' });
    const map = h('div', { class: 'usage-map', role: 'img', 'aria-label': 'Treemap' });
    const legend = h('div', { class: 'usage-legend', 'aria-hidden': 'true' }, USAGE_KINDS.map(([k, t]) => h('span', { class: 'usage-key' }, h('i', { class: 'k-' + k }), t)));
    const listEl = h('div', { class: 'usage-list', role: 'listbox', 'aria-label': 'Largest items', tabindex: '0', 'data-autofocus': '1' });
    const tip = h('div', { class: 'usage-tip', hidden: true, 'aria-hidden': 'true' });
    ctx.body.append(
      h('div', { class: 'usage-bar' }, upBtn, crumbs, h('span', { class: 'tl-grow' }), info, refreshBtn),
      h('div', { class: 'usage-main' }, h('div', { class: 'usage-left' }, map, legend), listEl), tip);
    const status = h('div', { class: 'tl-status', role: 'status', 'aria-live': 'polite' });
    const revealBtn = btn('Reveal in Strom', { id: 'usage-reveal', icon: 'folder', disabled: true });
    const qlBtn = btn('Quick Look', { id: 'usage-ql', disabled: true });
    const trashBtn = btn('Move to Trash', { id: 'usage-trash', icon: 'trash', cls: 'danger', disabled: true });
    ctx.foot.append(status, h('span', { class: 'tl-grow' }), revealBtn, qlBtn, trashBtn, btn('Close', { onClick: () => ctx.close() }));

    let root = null, zoom = null, sel = null, ctl = null;
    const byPath = new Map();
    function index(n, parent) {
      n._parent = parent || null;
      if (n.path) byPath.set(n.path, n);
      for (const c of n.children || []) index(c, n);
    }
    async function fetchUsage(path, refresh) {
      if (ctl) ctl.abort();
      ctl = new AbortController();
      const q = new URLSearchParams({ path, depth: '3' });
      if (refresh) q.set('refresh', '1');
      const res = await fetch('/api/usage?' + q.toString(), { headers: { 'X-Strom-Token': hook('token', tokenFromMeta) }, signal: ctl.signal, cache: 'no-store' });
      let data = null;
      try { data = await res.json(); } catch (_) { data = null; }
      if (!res.ok) { const e = new Error((data && data.error) || 'HTTP ' + res.status); e.status = res.status; throw e; }
      return data;
    }
    function busy(msg) {
      map.textContent = ''; listEl.textContent = '';
      listEl.appendChild(spinner(msg));
      info.textContent = '';
    }
    async function load(path, refresh, keepZoom) {
      busy('Calculating sizes…');
      status.textContent = ''; status.classList.remove('error');
      let d;
      try { d = await fetchUsage(path, refresh); }
      catch (err) {
        if (err.name === 'AbortError' || active !== ctx) return;
        listEl.textContent = '';
        listEl.appendChild(h('div', { class: 'tl-empty error', text: 'Couldn’t measure ' + quote(tildify(path)) + ': ' + err.message }));
        return;
      }
      if (active !== ctx) return;
      byPath.clear();
      root = d; root.dir = true;
      index(root, null);
      let z = keepZoom && byPath.get(keepZoom);
      if (keepZoom && !z && keepZoom.startsWith(root.path + '/')) z = await graft(keepZoom);
      show(z || root, null);
      status.textContent = d.truncated ? 'The folder is very large — sizes are incomplete (time or item limit reached).' : '';
    }
    // a folder below the fetched depth: fetch it and attach its children
    async function graft(path) {
      let n = byPath.get(path);
      if (n && (n.children || !n.dir)) return n;
      busy('Calculating sizes…');
      let d;
      try { d = await fetchUsage(path, false); } catch (err) { if (err.name !== 'AbortError' && active === ctx) { status.textContent = err.message; status.classList.add('error'); } return null; }
      if (!n) {
        // deeper than anything known: walk up to the nearest known ancestor is not needed — attach to root as a view only
        n = d; index(n, byPath.get(dirname(path)) || root);
      } else {
        n.children = d.children || [];
        n.size = d.size; n.items = d.items;
        for (const c of n.children) index(c, n);
      }
      return n;
    }
    async function zoomTo(n) {
      if (!n || n.other) return;
      if (!n.dir) { select(n, true); return; }
      if (!n.children && n.items > 0) { n = await graft(n.path); if (!n) { show(zoom, sel); return; } }
      show(n, null);
    }
    function zoomOut() {
      if (zoom && zoom._parent) show(zoom._parent, zoom);
    }
    const pct = (n) => (zoom && zoom.size ? (n.size / zoom.size) * 100 : 0);
    const pctText = (v) => (v >= 10 ? Math.round(v) : v >= 0.1 ? v.toFixed(1) : '<0.1') + ' %';
    function show(n, selectNode) {
      zoom = n;
      renderCrumbs();
      upBtn.disabled = !zoom._parent;
      info.textContent = fmtSize(zoom.size) + ' · ' + items(zoom.items || 0) + (root && root.elapsedMs >= 100 && zoom === root ? ' · ' + fmtMs(root.elapsedMs) : '');
      map.setAttribute('aria-label', 'Treemap of ' + (zoom.name || basename(zoom.path)));
      renderList();
      renderMap();
      select(selectNode || null, false);
    }
    function renderCrumbs() {
      crumbs.textContent = '';
      const chain = [];
      for (let c = zoom; c; c = c._parent) chain.unshift(c);
      chain.forEach((c, i) => {
        if (i) crumbs.appendChild(h('span', { class: 'usage-sep', 'aria-hidden': 'true', text: '›' }));
        const b = h('button', { type: 'button', class: 'usage-crumb' + (c === zoom ? ' current' : ''), text: i === 0 ? tildify(c.path) : c.name, title: c.path, 'aria-current': c === zoom ? 'location' : null });
        b.addEventListener('click', () => { if (c !== zoom) show(c, null); });
        crumbs.appendChild(b);
      });
    }
    const rowEls = new Map();
    function renderList() {
      listEl.textContent = '';
      rowEls.clear();
      const kids = (zoom.children || []).slice(0, 500);
      if (!kids.length) { listEl.appendChild(h('div', { class: 'tl-empty', text: zoom.items ? 'Contents not measured.' : 'This folder is empty.' })); listEl.removeAttribute('aria-activedescendant'); return; }
      const max = kids[0].size || 1;
      kids.forEach((c, i) => {
        const kind = usageKind(c);
        const row = h('div', { class: 'usage-row', role: 'option', id: 'usage-opt-' + i, 'aria-selected': 'false', 'data-path': c.path || '', title: c.path || c.name },
          h('span', { class: 'usage-dot k-' + kind, 'aria-hidden': 'true' }),
          h('span', { class: 'usage-name', text: c.name + (c.dir ? '' : '') }),
          c.dir ? h('span', { class: 'usage-chev', 'aria-hidden': 'true', text: '›' }) : h('span'),
          h('span', { class: 'usage-size', text: fmtSize(c.size) }),
          h('span', { class: 'usage-barwrap', 'aria-hidden': 'true' }, h('span', { class: 'usage-fill k-' + kind, style: 'width:' + Math.max(1, Math.round((c.size / max) * 100)) + '%' })),
          h('span', { class: 'usage-pct', text: pctText(pct(c)) }));
        row.setAttribute('aria-label', c.name + ', ' + (c.dir ? 'folder, ' : '') + fmtSize(c.size) + ', ' + pctText(pct(c)));
        row.addEventListener('click', () => select(c, false));
        row.addEventListener('dblclick', () => zoomTo(c));
        row.addEventListener('contextmenu', (e) => { e.preventDefault(); select(c, false); menu(c, e.clientX, e.clientY); });
        rowEls.set(c, row);
        listEl.appendChild(row);
      });
    }
    const cellEls = new Map();
    function renderMap() {
      map.textContent = '';
      cellEls.clear();
      const W = map.clientWidth, H = map.clientHeight;
      if (!W || !H) return;
      let budget = 1500;
      const place = (nodes, x, y, w, hgt, depth, parentCell) => {
        const list = nodes.filter((c) => c.size > 0);
        if (!list.length) return;
        const rects = squarify(list.map((c) => c.size), x, y, w, hgt);
        list.forEach((c, i) => {
          const r = rects[i];
          if (budget <= 0 || r.w < 2 || r.h < 2) return;
          budget--;
          const kind = usageKind(c);
          const cell = h('div', { class: 'usage-cell k-' + kind + (depth ? ' nested' : '') + (c.dir ? ' dir' : ''), 'data-path': c.path || '' });
          cell.style.cssText = `left:${r.x}px;top:${r.y}px;width:${r.w}px;height:${r.h}px`;
          const group = depth === 0 && c.dir && c.children && c.children.length && r.w > 70 && r.h > 46;
          if (r.w > 46 && r.h > 18) cell.appendChild(h('span', { class: 'usage-cell-label', text: c.name }));
          if (r.w > 60 && r.h > (group ? 30 : 34) && !group) cell.appendChild(h('span', { class: 'usage-cell-size', text: fmtSize(c.size) }));
          if (group) cell.classList.add('group');
          cell._node = c;
          map.appendChild(cell);
          cellEls.set(c, cell);
          if (group) place(c.children, r.x + 3, r.y + 18, r.w - 6, r.h - 21, depth + 1, cell);
        });
      };
      place(zoom.children || [], 0, 0, W, H, 0, null);
    }
    function select(n, scroll) {
      if (sel && rowEls.get(sel)) { rowEls.get(sel).classList.remove('selected'); rowEls.get(sel).setAttribute('aria-selected', 'false'); }
      for (const c of map.querySelectorAll('.usage-cell.selected')) c.classList.remove('selected');
      sel = n && !n.other ? n : null;
      const r = sel && rowEls.get(sel);
      if (r) { r.classList.add('selected'); r.setAttribute('aria-selected', 'true'); listEl.setAttribute('aria-activedescendant', r.id); if (scroll !== false) r.scrollIntoView({ block: 'nearest' }); }
      else listEl.removeAttribute('aria-activedescendant');
      const cell = sel && cellEls.get(sel);
      if (cell) cell.classList.add('selected');
      const ok = !!(sel && sel.path);
      revealBtn.disabled = qlBtn.disabled = trashBtn.disabled = !ok || ctx.busy;
    }
    // ---- map interaction
    map.addEventListener('click', (e) => {
      const cell = e.target.closest('.usage-cell');
      if (!cell || !cell._node) return;
      const n = cell._node;
      if (n.dir) zoomTo(n);
      else { const top = (zoom.children || []).includes(n) ? n : null; select(top || n, true); }
    });
    map.addEventListener('contextmenu', (e) => {
      const cell = e.target.closest('.usage-cell');
      e.preventDefault();
      if (!cell || !cell._node || cell._node.other) return;
      select(cell._node, true);
      menu(cell._node, e.clientX, e.clientY);
    });
    map.addEventListener('mousemove', (e) => {
      const cell = e.target.closest('.usage-cell');
      if (!cell || !cell._node) { tip.hidden = true; return; }
      const n = cell._node;
      tip.textContent = '';
      tip.append(h('b', { text: n.name }), h('span', { text: fmtSize(n.size) + ' · ' + pctText(pct(n)) + (n.dir ? ' · ' + items(n.items || 0) : '') }));
      tip.hidden = false;
      const br = ctx.el.getBoundingClientRect();
      let x = e.clientX - br.left + 14, y = e.clientY - br.top + 16;
      if (x + tip.offsetWidth > br.width - 8) x = e.clientX - br.left - tip.offsetWidth - 10;
      if (y + tip.offsetHeight > br.height - 8) y = e.clientY - br.top - tip.offsetHeight - 10;
      tip.style.left = x + 'px'; tip.style.top = y + 'px';
    });
    map.addEventListener('mouseleave', () => { tip.hidden = true; });
    // ---- list keyboard (primary path)
    listEl.addEventListener('keydown', (e) => {
      const kids = (zoom && zoom.children || []).slice(0, 500);
      let i = sel ? kids.indexOf(sel) : -1;
      if (e.key === 'ArrowDown') i = Math.min(kids.length - 1, i + 1);
      else if (e.key === 'ArrowUp') i = Math.max(0, i - 1);
      else if (e.key === 'Home') i = 0;
      else if (e.key === 'End') i = kids.length - 1;
      else if (e.key === 'Enter' || (e.key === 'ArrowRight' && sel && sel.dir)) { e.preventDefault(); if (sel) zoomTo(sel); return; }
      else if (e.key === 'Backspace' || e.key === 'ArrowLeft' || (e.altKey && e.key === 'ArrowUp')) { e.preventDefault(); zoomOut(); return; }
      else if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) { e.preventDefault(); const r = sel && rowEls.get(sel); if (r) { const b = r.getBoundingClientRect(); menu(sel, b.left + 40, b.bottom); } return; }
      else if (e.key === ' ' && sel) { e.preventDefault(); quickLook(sel); return; }
      else return;
      e.preventDefault();
      if (kids[i]) select(kids[i], true);
    });
    ctx.el.addEventListener('keydown', (e) => {
      if (e.key === 'Backspace' && !/^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) && e.target !== listEl) { e.preventDefault(); zoomOut(); }
    });
    upBtn.addEventListener('click', zoomOut);
    refreshBtn.addEventListener('click', () => load(root ? root.path : rootPath, true, zoom && zoom.path));
    // ---- actions
    function quickLook(n) {
      if (!n || !n.path) return;
      const nat = window.stromNative;   // native app: QLPreviewPanel (§17.2)
      if (nat && typeof nat.quicklook === 'function' && nat.quicklook([n.path], 0)) return;
      api('POST', '/api/quicklook', { paths: [n.path] }).catch((err) => toast(err.message, 'error'));
    }
    function reveal(n) { if (!n || !n.path) return; ctx.close(); hook('reveal', null, n.path); }
    async function trash(n) {
      if (!n || !n.path) return;
      const ok = await confirmDlg({ title: 'Move ' + quote(n.name) + ' to the Trash?', text: fmtSize(n.size) + (n.dir ? ' in ' + items(n.items || 0) : '') + ' will be moved to the Trash. You can undo this with ⌘Z.', okLabel: 'Move to Trash' });
      if (!ok) return;
      ctx.setBusy(true); select(sel, false);
      try {
        const r = await api('POST', '/api/trash', { paths: [n.path] });
        const bad = ((r && r.results) || []).find((x) => x.error);
        if (bad) throw new Error(bad.error);
        ctx.setBusy(false);
        toast('Moved ' + quote(n.name) + ' to the Trash (⌘Z to undo)', 'success');
        refreshAll();
        await load(root.path, true, zoom && zoom.path);
      } catch (err) { ctx.setBusy(false); status.textContent = 'Couldn’t move to the Trash: ' + err.message; status.classList.add('error'); select(sel, false); }
    }
    revealBtn.addEventListener('click', () => reveal(sel));
    qlBtn.addEventListener('click', () => quickLook(sel));
    trashBtn.addEventListener('click', () => trash(sel));
    let menuEl = null;
    function closeMenu() { if (menuEl) { menuEl.remove(); menuEl = null; } }
    function menu(n, x, y) {
      closeMenu();
      const br = ctx.el.getBoundingClientRect();
      const item = (label, fn, cls) => {
        const b = h('button', { type: 'button', class: 'usage-mi' + (cls ? ' ' + cls : ''), role: 'menuitem', text: label });
        b.addEventListener('click', () => { closeMenu(); fn(); });
        b.addEventListener('mousemove', (e) => { if (document.activeElement !== b && realMove(e)) b.focus(); });   // one highlight: the focused item
        return b;
      };
      menuEl = h('div', { class: 'usage-menu', role: 'menu', 'aria-label': n.name },
        n.dir ? item('Open', () => zoomTo(n)) : null,
        item('Reveal in Strom', () => reveal(n)), item('Quick Look', () => quickLook(n)),
        h('div', { class: 'usage-msep', role: 'separator' }),
        item('Move to Trash…', () => trash(n), 'danger'));
      ctx.el.appendChild(menuEl);
      menuEl.style.left = Math.min(x - br.left, br.width - 200) + 'px';
      menuEl.style.top = Math.min(y - br.top, br.height - menuEl.offsetHeight - 8) + 'px';
      menuEl.addEventListener('keydown', (e) => {
        const bs = [...menuEl.querySelectorAll('.usage-mi')];
        const k = bs.indexOf(document.activeElement);
        if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); bs[(k + (e.key === 'ArrowDown' ? 1 : bs.length - 1)) % bs.length].focus(); }
        else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeMenu(); listEl.focus(); }
      });
      menuEl.querySelector('.usage-mi').focus();
    }
    ctx.el.addEventListener('mousedown', (e) => { if (menuEl && !menuEl.contains(e.target)) closeMenu(); });
    const ro = window.ResizeObserver ? new ResizeObserver(() => { if (zoom) renderMap(); }) : null;
    if (ro) ro.observe(map);
    ctx.onClose = () => { if (ctl) ctl.abort(); if (ro) ro.disconnect(); };
    ctx.onEscape = () => { if (!menuEl) return false; closeMenu(); listEl.focus(); return true; };
    if (!rootPath || isArchivePath(rootPath)) { listEl.textContent = ''; listEl.appendChild(h('div', { class: 'tl-empty', text: 'Disk usage isn’t available for archives.' })); return; }
    load(rootPath, false, null);
  }

  // ------------------------------------------------------------------ public API
  // extensions (mind.js registers its dialogs here; §19)
  function register(name, fn) { if (name && typeof fn === 'function' && !OPENERS[name]) OPENERS[name] = fn; }
  const OPENERS = { usage: openUsage, workspace: openWorkspaceDlg, smart: openSmart, history: openHistory, rules: openRules, connect: openConnect, rename: openRename, compare: openCompare, duplicates: openDuplicates, checksum: openChecksum, actions: openActions, palette: openPalette, settings: openSettings, help: openHelp, about: openAbout };
  function open(name, opts) {
    try {
      const fn = OPENERS[name];
      if (!fn) { console.warn('[tools] unknown tool', name); return; }
      fn(opts);
      if (active && !active.el.contains(document.activeElement)) focusFirst(active.el);
    } catch (err) {
      console.error('[tools] open failed', err);
      toast('Couldn\'t open the tool: ' + err.message, 'error');
    }
  }

  window.StromTools = {
    open,
    close: () => closeModal(),
    isOpen: () => !!active,
    current: () => (active ? active.name : null),
    actionsFor,
    loadActions,
    runAction,
    runSlot,
    register,
    // shared helpers for extension modules (mind.js)
    typedPath,
    kit: { h, btn, field, check, icon, spinner, openModal, closeModal, confirmDlg, toast, api, copyText, fmtSize, fmtDate, num, count, quote, tildify, basename, dirname, focusFirst, isActive: (c) => active === c, current: () => active },
    _mr: { computeRename, applyMask, substrSpec, fmtDuration }, // for tests
    _connect: { normalizeServerURL, withoutPassword, recentServers, rememberServer }, // for tests
    _fuzzy: fuzzy
  };
})();
