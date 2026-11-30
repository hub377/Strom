/* Strom — the native look (DESIGN §22). In the Mac app the Swift window puts real Liquid Glass (macOS 26+) or the
   classic sidebar material (older macOS) behind a transparent sidebar, and hands the page the Mac's own SF Symbols
   and file icons as PNG data. This file:
     * replaces the drawn line icons of the sprite (icons.js) with SF Symbols, tinted with currentColor; place icons
       (Desktop, Documents, folders…) become SF Symbols in the sidebar only and the system file icons in the rows;
       without the app (browser, tests) the drawn icons stay;
     * tells the window where the sidebar is (for the glass) and where the window may be dragged (the toolbar band:
       WKWebView covers the title bar, so dragging and double-click are done natively from these rectangles);
     * keeps html[data-glass], [data-reduce-transparency], [data-contrast] up to date for glass.css.
   Pure helpers are exported for node --test (web/jstest/glass.test.js). */
(function (root) {
  'use strict';

  // SF Symbols for the UI line icons (icons.js i-*). Symbols an older macOS doesn't have come back empty from the
  // app; those icons keep their drawing.
  const SYMBOLS = {
    'i-apps': 'square.grid.2x2', 'i-archive': 'archivebox', 'i-back': 'chevron.left', 'i-forward': 'chevron.right',
    'i-up': 'arrow.up', 'i-refresh': 'arrow.clockwise', 'i-bolt': 'bolt', 'i-branch': 'list.bullet.indent',
    'i-chat': 'bubble.left.and.bubble.right', 'i-check': 'checkmark', 'i-chev-down': 'chevron.down',
    'i-chev-left2': 'chevron.left.2', 'i-chev-right': 'chevron.right', 'i-clip': 'paperclip', 'i-close': 'xmark',
    'i-cloud': 'icloud', 'i-cloud-down': 'icloud.and.arrow.down', 'i-cluster': 'circle.hexagongrid',
    'i-command': 'command', 'i-compare': 'arrow.left.and.right.square', 'i-compress': 'archivebox',
    'i-copy': 'doc.on.doc', 'i-cut': 'scissors', 'i-dual': 'rectangle.split.2x1', 'i-duplicate': 'plus.square.on.square',
    'i-duplicates': 'square.on.square', 'i-eject': 'eject', 'i-entity': 'cube', 'i-error': 'exclamationmark.octagon',
    'i-extract': 'tray.and.arrow.up', 'i-eye': 'eye', 'i-file-line': 'doc', 'i-filter': 'line.3.horizontal.decrease.circle',
    'i-finder': 'macwindow', 'i-folder-line': 'folder', 'i-gear': 'gearshape', 'i-hash': 'number',
    'i-history': 'clock.arrow.circlepath', 'i-inbox': 'tray', 'i-info': 'info.circle', 'i-keyboard': 'keyboard',
    'i-link': 'link', 'i-lock': 'lock', 'i-mind': 'brain', 'i-more': 'ellipsis.circle', 'i-new-file': 'doc.badge.plus',
    'i-new-folder': 'folder.badge.plus', 'i-open': 'arrow.up.right.square', 'i-pack': 'shippingbox',
    'i-paste': 'doc.on.clipboard', 'i-pause': 'pause', 'i-pin': 'pin', 'i-play': 'play', 'i-plus': 'plus',
    'i-power': 'power', 'i-preview': 'sidebar.right', 'i-quicklook': 'eye', 'i-rename': 'pencil',
    'i-search': 'magnifyingglass', 'i-send': 'paperplane', 'i-server': 'server.rack', 'i-share': 'square.and.arrow.up',
    'i-sizes': 'chart.bar.xaxis', 'i-skip': 'forward.end', 'i-smart': 'gearshape.2', 'i-sort': 'arrow.up.arrow.down',
    'i-sparkle': 'sparkles', 'i-stop': 'stop', 'i-success': 'checkmark.circle', 'i-swap': 'arrow.left.arrow.right',
    'i-sync': 'arrow.triangle.2.circlepath', 'i-tab': 'square.on.square', 'i-tag': 'tag', 'i-template': 'doc.text',
    'i-terminal': 'terminal', 'i-trash': 'trash', 'i-undo': 'arrow.uturn.backward', 'i-unpin': 'pin.slash',
    'i-usage': 'chart.pie', 'i-view-details': 'list.bullet', 'i-view-icons': 'square.grid.2x2', 'i-view-list': 'list.dash',
    'i-warn': 'exclamationmark.triangle', 'i-why': 'questionmark.circle', 'i-workspace': 'square.stack.3d.up'
  };
  // Sidebar (Finder-style accent-tinted symbols) for the place and folder icons.
  const PLACE_SYMBOLS = {
    'ft-folder': 'folder', 'ft-desktop': 'menubar.dock.rectangle', 'ft-documents': 'doc', 'ft-downloads': 'arrow.down.circle',
    'ft-pictures': 'photo', 'ft-music': 'music.note', 'ft-movies': 'film', 'ft-home': 'house', 'ft-disk': 'internaldrive',
    'ft-volume': 'externaldrive', 'ft-icloud': 'icloud', 'ft-airdrop': 'dot.radiowaves.left.and.right', 'ft-recents': 'clock',
    'ft-network': 'network', 'ft-search': 'magnifyingglass', 'ft-smart': 'gearshape', 'ft-workspace': 'square.stack',
    'ft-tag': 'tag', 'ft-app': 'a.square', 'ft-file': 'doc', 'ft-package': 'shippingbox', 'ft-text': 'doc.text'
  };
  // System file icons (NSWorkspace) for the rows: a uniform type identifier, or ext:<extension>.
  const FILE_TYPES = {
    'ft-folder': 'public.folder', 'ft-file': 'public.data', 'ft-text': 'public.plain-text', 'ft-code': 'public.source-code',
    'ft-pdf': 'com.adobe.pdf', 'ft-image': 'public.png', 'ft-audio': 'public.mp3', 'ft-video': 'com.apple.quicktime-movie',
    'ft-archive': 'public.zip-archive', 'ft-doc': 'ext:docx', 'ft-sheet': 'ext:xlsx', 'ft-slides': 'ext:pptx',
    'ft-font': 'ext:otf', 'ft-exec': 'public.unix-executable', 'ft-disk-image': 'ext:dmg',
    'ft-app': 'com.apple.application-bundle', 'ft-package': 'com.apple.package'
  };

  const DATA = /^data:image\/png;base64,[A-Za-z0-9+/=]+$/;
  const okData = (s) => typeof s === 'string' && DATA.test(s);

  /** The inner markup of <symbol id> for the given images (sym: white SF Symbol mask; small/large: colour file
   *  icons). `drawn` is the symbol's current markup, kept where nothing replaces it. null when nothing applies. */
  function symbolMarkup(id, imgs, drawn) {
    imgs = imgs || {};
    const sym = okData(imgs.sym) ? imgs.sym : '';
    const small = okData(imgs.small) ? imgs.small : '';
    const large = okData(imgs.large) ? imgs.large : '';
    if (!sym && !small) return null;
    const mask = sym ? `<mask id="m-${id}" maskUnits="userSpaceOnUse" x="0" y="0" width="16" height="16">` +
      `<image x="0" y="0" width="16" height="16" href="${sym}"/></mask>` +
      `<rect x="0" y="0" width="16" height="16" fill="currentColor" mask="url(#m-${id})"/>` : '';
    if (/^i-/.test(id)) return sym ? mask : null;      // UI icon: the symbol replaces the drawing
    // place / file icon: rows show the colour icon (system or drawn), the sidebar shows the symbol
    const full = small ? `<image x="0" y="0" width="16" height="16" href="${small}"/>` : drawn;
    const big = large ? `<image x="0" y="0" width="16" height="16" href="${large}"/>` : full;
    return `<g style="display:var(--ico-sm,inline)">${full}</g>` +
      `<g style="display:var(--ico-lg,none)">${big}</g>` +
      (sym ? `<g style="display:var(--ico-sym,none)">${mask}</g>` : `<g style="display:var(--ico-sym,none)">${full}</g>`);
  }

  /** Window drag rectangles: the bars, minus the controls in them; none while a dialog or menu is open. */
  function dragRegions(bars, controls, blocked) {
    if (blocked) return { drag: [], noDrag: [] };
    const r = (b) => [Math.round(b.x), Math.round(b.y), Math.round(b.w), Math.round(b.h)];
    return { drag: bars.filter((b) => b.w > 0 && b.h > 0).map(r), noDrag: controls.filter((b) => b.w > 0 && b.h > 0).map(r) };
  }

  function mode(info) {
    const g = info && info.glass;
    return g === 'liquid' || g === 'vibrancy' ? g : 'off';
  }

  const api = { SYMBOLS, PLACE_SYMBOLS, FILE_TYPES, symbolMarkup, dragRegions, mode };
  if (typeof module === 'object' && module.exports) { module.exports = api; return; }

  // ---------------------------------------------------------------------------------------------- in the page
  const doc = root.document;
  const de = doc.documentElement;

  /** Replaces sprite symbols; map: id → {sym, small, large}. Returns how many were replaced. */
  function applySymbols(map) {
    let n = 0;
    const parser = new root.DOMParser();
    for (const [id, imgs] of Object.entries(map || {})) {
      const el = doc.getElementById(id);
      if (!el || el.tagName.toLowerCase() !== 'symbol') continue;
      if (!el.dataset.drawn) el.dataset.drawn = '1', el.__drawn = el.innerHTML;
      const markup = symbolMarkup(id, imgs, el.__drawn);
      if (!markup) continue;
      const svg = parser.parseFromString(`<svg xmlns="http://www.w3.org/2000/svg">${markup}</svg>`, 'image/svg+xml').documentElement;
      if (!svg || svg.querySelector('parsererror')) continue;
      el.replaceChildren(...Array.from(svg.childNodes).map((c) => doc.importNode(c, true)));
      n++;
    }
    if (n) de.classList.add('sf-symbols');
    return n;
  }

  /** Called by the window (Swift) at start and whenever an accessibility or colour setting changes. */
  function update(info) {
    info = info || {};
    const m = mode(info);
    if (m === 'off') delete de.dataset.glass; else de.dataset.glass = m;
    if (info.reduceTransparency) de.dataset.reduceTransparency = '1'; else delete de.dataset.reduceTransparency;
    if (info.increaseContrast) de.dataset.contrast = 'more'; else delete de.dataset.contrast;
    if (info.fullScreen) de.dataset.fullscreen = '1'; else delete de.dataset.fullscreen;
    if (info.accent) de.style.setProperty('--native-accent', info.accent);
    if (info.selection) de.style.setProperty('--native-selection', info.selection);
    if (info.macos) de.dataset.macos = String(info.macos);
    schedule();
  }

  const handler = root.webkit && root.webkit.messageHandlers && root.webkit.messageHandlers.strom;
  const rect = (el) => { const b = el.getBoundingClientRect(); return { x: b.left, y: b.top, w: b.width, h: b.height }; };
  const CONTROLS = 'button, input, select, textarea, a[href], [role="tab"], [role="button"], [role="radio"], .tab, #address, #search';

  function layout() {
    const nav = doc.getElementById('nav');
    const tree = doc.getElementById('strom-tree');
    const blocked = !!(doc.querySelector('#modal-root .tl-backdrop, #confirm.show, .menu:not([hidden])'));
    const bars = [], controls = [];
    if (tree) {
      bars.push({ x: 0, y: 0, w: root.innerWidth, h: 52 });
      try {      // the tree's own toolbar (same origin): its controls stay clickable
        const fd = tree.querySelector('iframe').contentDocument;
        const fr = tree.querySelector('iframe').getBoundingClientRect();
        fd.querySelectorAll('.bar ' + CONTROLS.split(', ').join(', .bar ')).forEach((c) => {
          const b = c.getBoundingClientRect(); controls.push({ x: b.left + fr.left, y: b.top + fr.top, w: b.width, h: b.height });
        });
      } catch (e) { /* not loaded yet */ }
      tree.querySelectorAll(':scope > div ' + 'button').forEach((c) => controls.push(rect(c)));
    } else {
      ['toolbar', 'tabs', 'commandbar'].forEach((id) => {
        const el = doc.getElementById(id);
        if (!el || el.hidden) return;
        bars.push(rect(el));
        el.querySelectorAll(CONTROLS).forEach((c) => controls.push(rect(c)));
      });
      if (nav) { const n = rect(nav); bars.push({ x: n.x, y: 0, w: n.w, h: 52 }); }      // above the sidebar's items
    }
    const regions = dragRegions(bars, controls, blocked);
    const n = nav ? rect(nav) : { x: 0, y: 0, w: 0, h: 0 };
    const inset = parseFloat(getComputedStyle(de).getPropertyValue('--sb-inset')) || 0;
    const radius = parseFloat(getComputedStyle(de).getPropertyValue('--sb-radius')) || 0;
    return {
      cmd: 'chrome',
      sidebar: tree ? [0, 0, 0, 0] : [Math.round(n.x + inset), Math.round(inset), Math.round(Math.max(0, n.w - 2 * inset)), Math.round(Math.max(0, root.innerHeight - 2 * inset))],
      radius, drag: regions.drag, noDrag: regions.noDrag
    };
  }

  let last = '', queued = 0;
  function schedule() {
    if (!handler || queued) return;
    queued = root.requestAnimationFrame(() => {
      queued = 0;
      const msg = layout(), key = JSON.stringify(msg);
      if (key === last) return;
      last = key;
      try { handler.postMessage(msg); } catch (e) { /* the app is gone */ }
    });
  }

  async function loadSymbols() {
    const n = root.stromNative;
    if (!handler || !n || !n.call) return;
    try {
      const want = Object.assign({}, SYMBOLS);
      for (const [id, s] of Object.entries(PLACE_SYMBOLS)) want[id] = s;
      const r = await n.call('symbols', { symbols: want, files: FILE_TYPES }, { timeout: 8000 });
      applySymbols(r && r.icons);
    } catch (e) { /* keep the drawn icons */ }
  }

  function start() {
    if (!handler) return;
    const ro = new root.ResizeObserver(schedule);
    ['toolbar', 'tabs', 'commandbar', 'nav', 'app'].forEach((id) => { const el = doc.getElementById(id); if (el) ro.observe(el); });
    root.addEventListener('resize', schedule);
    const mo = new root.MutationObserver(schedule);
    const watch = (sel, opts) => { const el = doc.querySelector(sel); if (el) mo.observe(el, opts); };
    watch('#modal-root', { childList: true });
    watch('#confirm', { attributes: true, attributeFilter: ['class'] });
    watch('#tabs', { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'hidden'] });
    doc.querySelectorAll('.menu').forEach((m) => mo.observe(m, { attributes: true, attributeFilter: ['hidden'] }));
    mo.observe(doc.body, { childList: true });      // the tree overlay comes and goes
    doc.addEventListener('load', (e) => { if (e.target && e.target.tagName === 'IFRAME') { markFrame(e.target); schedule(); } }, true);
    loadSymbols();
    schedule();
  }

  // The tree's frame gets the title-bar padding too (its toolbar sits where the window's buttons are).
  function markFrame(f) {
    try { if (f.closest('#strom-tree')) f.contentDocument.documentElement.classList.add('native-titlebar'); } catch (e) { /* other origin */ }
  }

  root.StromGlass = Object.assign({}, api, { applySymbols, update, layout, schedule });
  if (root.__stromGlass) update(root.__stromGlass);      // the window's start script ran first
  if (doc.readyState === 'loading') doc.addEventListener('DOMContentLoaded', start); else start();
})(typeof window !== 'undefined' ? window : globalThis);
