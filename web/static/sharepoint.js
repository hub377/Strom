/*
 * sharepoint.js: SharePoint through OneDrive (AD-10 first part, E8; DESIGN §11.6). No sign-in and nothing leaves
 * the Mac: the engine reads which SharePoint library OneDrive syncs into which folder (GET /api/sharepoint) and
 * looks pasted links up there (POST /api/sharepoint/resolve).
 *   * File › Open SharePoint Link… and the command palette: paste a link, Strom opens the folder (and selects the
 *     file); a library that is not synced gets the one step to do in the browser.
 *   * Context menu: Copy SharePoint Link and Open in SharePoint for items in synced libraries, only when the
 *     address is known from OneDrive's settings; otherwise the items are disabled and say why.
 *   * Sidebar (the Cloud section): synced libraries are labelled with their site and address.
 * The pure parts at the top are tested with node (web/jstest/sharepoint.test.js).
 */
(function (root) {
  'use strict';

  // ------------------------------------------------------------------ pure helpers
  const strip = (p) => (p && p.length > 1 ? String(p).replace(/\/+$/, '') : String(p || ''));
  const under = (p, base) => !!base && (p === base || p.startsWith(base + '/'));
  const base = (p) => strip(p).split('/').pop();

  // the library (longest folder prefix) and the OneDrive root a path lies in
  function libraryFor(path, state) {
    path = strip(path);
    let best = null;
    for (const l of (state && state.libraries) || []) {
      if (l.path && under(path, l.path) && (!best || l.path.length > best.path.length)) best = l;
    }
    return best;
  }
  function rootFor(path, state) {
    path = strip(path);
    return ((state && state.roots) || []).find((r) => under(path, r.path)) || null;
  }
  // the web address of path inside lib (each segment escaped like the engine does)
  function linkFor(path, lib) {
    if (!lib || !lib.url) return '';
    const rel = strip(path).slice(strip(lib.path).length).split('/').filter(Boolean);
    return lib.url + rel.map((s) => '/' + encodeURIComponent(s).replace(/[!'()*]/g, (c) => '%' + c.charCodeAt(0).toString(16).toUpperCase())).join('');
  }
  const libLabel = (l) => (l ? (l.kind === 'onedrive' ? 'OneDrive' : [l.site, l.library].filter(Boolean).join(' › ') || base(l.path)) : '');

  // what Strom knows about path: { inScope, url, reason, word, lib }
  function linkInfo(path, state) {
    const lib = libraryFor(path, state);
    const r = rootFor(path, state);
    if (!lib && (!r || r.kind === 'personal')) return { inScope: false, url: '', reason: '', word: 'SharePoint', lib: null };
    const word = lib && lib.kind === 'onedrive' ? 'OneDrive' : 'SharePoint';
    if (lib && lib.certain && lib.url) return { inScope: true, url: linkFor(path, lib), reason: '', word, lib };
    let reason;
    if (lib && lib.note) reason = lib.note;
    else if (state && state.settings !== 'read') reason = 'OneDrive’s settings weren’t found on this Mac, so Strom doesn’t know this library’s SharePoint address.';
    else reason = 'OneDrive’s settings don’t list this folder, so Strom doesn’t know its SharePoint address.';
    return { inScope: true, url: '', reason, word, lib };
  }

  // the context menu items for entries (descriptors for the core's showMenu)
  function menuItems(entries, state, act) {
    entries = (entries || []).filter((e) => e && e.path);
    if (!entries.length || !state) return [];
    const infos = entries.map((e) => linkInfo(e.path, state));
    if (!infos.some((i) => i.inScope)) return [];
    const word = infos.every((i) => i.word === 'OneDrive') ? 'OneDrive' : 'SharePoint';
    const missing = infos.find((i) => !i.url);
    const many = entries.length > 1;
    const copy = { action: 'sp-copy', label: many ? `Copy ${word} Links` : `Copy ${word} Link`, icon: 'i-link' };
    const web = { action: 'sp-web', label: `Open in ${word}`, icon: 'i-open' };
    if (missing) {
      const tip = missing.reason || 'This item isn’t in a SharePoint library synced by OneDrive.';
      copy.disabled = web.disabled = true;
      copy.tip = web.tip = many ? 'Not every selected item has a known SharePoint address. ' + tip : tip;
    } else {
      const urls = infos.map((i) => i.url);
      copy.run = act ? () => act.copy(urls) : null;
      if (many) { web.disabled = true; web.tip = 'Choose one item to open it in the browser.'; }
      else web.run = act ? () => act.open(webURL(urls[0], entries[0])) : null;
    }
    return [{ sep: true }, copy, web];
  }
  // a file opens in the browser's viewer (Word, Excel, PDF) with ?web=1
  const webURL = (url, entry) => (entry && !entry.isDir ? url + '?web=1' : url);

  // how the dialog shows a resolve answer: { tone, title, text, actions, close, toast }
  function resultView(res) {
    if (!res) return null;
    const actions = [];
    const browser = (primary) => ({ id: 'browser', label: 'Open in Browser', url: res.webUrl, primary: !!primary });
    const lib = res.library;
    const where = lib ? libLabel(lib) : '';
    const target = res.select ? base(res.select) : (res.open ? base(res.open) : '');
    const unsure = lib && !res.certain
      ? `Matched by folder name only: “${base(lib.path)}” looks like this library, but OneDrive’s settings don’t confirm it.` : '';
    switch (res.status) {
      case 'found':
        if (res.certain) return { tone: 'ok', close: true, toast: `Opened “${target}” in ${where}`, open: res.open, select: res.select };
        actions.push({ id: 'open', label: res.select ? `Show “${target}”` : `Open “${target}”`, path: res.open, select: res.select, primary: true }, browser());
        return { tone: 'warn', title: 'Not certain this is the right folder', text: unsure + ' Check the folder before you rely on it.', actions };
      case 'partial': {
        const miss = (res.missing || []).join('/');
        actions.push({ id: 'open', label: `Open “${base(res.open)}”`, path: res.open, primary: true }, browser());
        return { tone: 'warn', title: 'Part of the path isn’t on this Mac',
          text: `“${miss}” isn’t in “${base(res.open)}”. OneDrive may still be syncing it, it may have been moved or renamed, or only part of the library is synced.` + (unsure ? ' ' + unsure : ''), actions };
      }
      case 'ambiguous':
        for (const c of res.candidates || []) actions.push({ id: 'open', label: `${base(c.path)}${c.tenant ? ' (' + c.tenant + ')' : ''}`, path: c.path });
        actions.push(browser());
        return { tone: 'warn', title: 'Several folders could be this library', text: 'OneDrive’s settings don’t say which one it is. Choose a folder, or open the link in the browser.', actions };
      case 'no-location': {
        const file = res.link && res.link.file ? `It names “${res.link.file}” but not its folder. ` : '';
        for (const c of res.candidates || []) actions.push({ id: 'open', label: `Open ${libLabel(c)}`, path: c.path });
        actions.unshift(browser(true));
        return { tone: 'info', title: 'This link doesn’t say where the item is',
          text: file + 'Sharing links like this one name the item by a code, so Strom can’t find it on this Mac. Open it in the browser.' +
            (res.candidates && res.candidates.length ? ' The site’s libraries on this Mac:' : ''), actions };
      }
      case 'not-synced':
        actions.push(browser(true), { id: 'copy', label: 'Copy Link', url: res.webUrl });
        return { tone: 'info', title: 'This library isn’t synced to this Mac',
          text: 'Open it in the browser and choose Sync, or Add shortcut to My files, in the library’s toolbar. OneDrive then shows it in the Cloud section of the sidebar, and this link opens here.', actions };
      case 'no-onedrive':
        actions.push(browser(true));
        return { tone: 'info', title: 'OneDrive isn’t set up on this Mac',
          text: 'Strom opens SharePoint links through the OneDrive app. Install OneDrive and sign in with your work account, then choose Sync or Add shortcut to My files on the library in the browser.', actions };
    }
    return { tone: 'error', title: 'Strom couldn’t follow this link', text: '', actions: [browser()] };
  }

  // the sidebar label of a folder that is a known library: { title, badge }
  function sidebarLabel(path, state) {
    path = strip(path);
    const lib = ((state && state.libraries) || []).find((l) => l.path === path && l.certain);
    if (lib) {
      const what = lib.kind === 'onedrive' ? 'OneDrive' : `SharePoint: ${libLabel(lib)}`;
      // a shortcut's folder name alone doesn't say which site it comes from
      const badge = lib.kind === 'shortcut' && lib.site && !base(path).startsWith(lib.site) ? lib.site : '';
      return { title: `${what}\n${lib.url}`, badge };
    }
    const r = ((state && state.roots) || []).find((x) => x.path === path);
    if (r && r.kind === 'shared') {
      const libs = ((state && state.libraries) || []).filter((l) => l.certain && under(l.path, r.path) && l.path !== r.path);
      const sites = [...new Set(libs.map((l) => l.site).filter(Boolean))].sort();
      if (!libs.length) return { title: `${r.name}\nSharePoint libraries synced by OneDrive`, badge: '' };
      return { title: `${r.name}\n${libs.length} synced ${libs.length === 1 ? 'library' : 'libraries'} from ${sites.length === 1 ? 'the site' : sites.length + ' sites'} ${sites.join(', ')}`, badge: '' };
    }
    return null;
  }

  const SP = { libraryFor, rootFor, linkFor, linkInfo, menuItems, resultView, sidebarLabel, libLabel, webURL };
  if (typeof module === 'object' && module.exports) module.exports = SP;
  if (!root || !root.document) return;

  // ------------------------------------------------------------------ the page
  const S = () => root.strom;
  let STATE = null, loadedAt = 0, loading = null;
  function load(scan) {
    if (loading && !scan) return loading;
    const s = S(); if (!s || !s.api) return Promise.resolve(STATE);
    loading = s.api('GET', '/api/sharepoint' + (scan ? '?scan=1' : '')).then((st) => {
      STATE = st || null; loadedAt = Date.now(); loading = null; decorate(); return STATE;
    }, () => { loading = null; return STATE; });
    return loading;
  }
  const fresh = () => STATE && Date.now() - loadedAt < 30000;

  function openURL(url) {
    if (!/^https?:\/\//i.test(String(url || ''))) return;
    const a = document.createElement('a');
    a.href = url; a.target = '_blank'; a.rel = 'noopener noreferrer';
    document.body.append(a); a.click(); a.remove();
  }
  async function copy(urls) {
    const T = root.StromTools, s = S();
    const ok = T && T.kit ? await T.kit.copyText(urls.join('\n')) : false;
    if (s) s.toast(ok ? (urls.length > 1 ? `Copied ${urls.length} links` : 'Link copied') : 'Couldn’t copy the link', ok ? 'success' : 'error');
  }
  const act = { copy, open: openURL };

  // ---- context menu and commands (called by the core)
  SP.menuItems = (entries) => menuItems(entries, STATE, act);
  SP.commands = (c) => {
    const sel = () => { const s = S(); return s ? s.selection() : []; };
    const known = () => { const e = sel(); return e.length > 0 && e.every((x) => linkInfo(x.path, STATE).url); };
    return [
      c('sharepoint-open', 'Open SharePoint Link…', '', 'i-link', () => openDialog()),
      c('sharepoint-copy', 'Copy SharePoint Link', '', 'i-link', () => { const e = sel(); if (known()) copy(e.map((x) => linkInfo(x.path, STATE).url)); }, known),
      c('sharepoint-web', 'Open in SharePoint', '', 'i-open', () => { const e = sel(); if (e.length === 1 && known()) openURL(webURL(linkInfo(e[0].path, STATE).url, e[0])); }, () => sel().length === 1 && known())
    ];
  };

  // ---- sidebar: label the known libraries (the Cloud section and its tree)
  let decoTimer = 0;
  function decorate() {
    const nav = document.getElementById('nav');
    if (!nav || !STATE) return;
    for (const n of nav.querySelectorAll('.tree-node[data-path], .nav-item[data-place]')) {
      const p = n.dataset.path || n.dataset.place;
      const lab = sidebarLabel(p, STATE);
      const key = lab ? lab.title + '|' + lab.badge : '';
      if ((n.dataset.spDeco || '') === key) continue;
      n.dataset.spDeco = key;
      const old = n.querySelector('.sp-site');
      if (old) old.remove();
      if (!lab) { n.classList.remove('sp-lib'); if (n.dataset.spTitle) { n.removeAttribute('title'); delete n.dataset.spTitle; } continue; }
      n.title = lab.title; n.dataset.spTitle = '1';
      n.classList.add('sp-lib');
      if (lab.badge) {
        const b = document.createElement('span');
        b.className = 'sp-site';
        b.textContent = lab.badge;
        b.setAttribute('aria-hidden', 'true');
        const label = n.querySelector('.tree-label, .nav-label');
        if (label) { label.after(b); n.setAttribute('aria-label', `${label.textContent}, SharePoint site ${lab.badge}`); }
      }
    }
  }
  function watchNav() {
    const nav = document.getElementById('nav');
    if (!nav) { setTimeout(watchNav, 300); return; }
    new MutationObserver(() => { clearTimeout(decoTimer); decoTimer = setTimeout(decorate, 60); }).observe(nav, { childList: true, subtree: true });
  }

  // ---- the dialog
  function openDialog(opts) {
    const T = root.StromTools;
    if (!T || !T.kit) return;
    const { h, btn, field, openModal } = T.kit;
    const ctx = openModal({ name: 'sharepoint', title: 'Open SharePoint Link', icon: 'cloud', size: 'sm' });
    if (!ctx) return;
    const input = h('input', { id: 'sp-url', type: 'text', class: 'tl-input', spellcheck: 'false', autocomplete: 'off', autocapitalize: 'off',
      placeholder: 'https://…sharepoint.com/sites/…', 'aria-describedby': 'sp-hint' });
    const hint = h('div', { id: 'sp-hint', class: 'connect-hint',
      text: 'A SharePoint or Teams link to a file or folder. Strom looks it up in the libraries OneDrive syncs to this Mac; nothing is sent anywhere.' });
    const out = h('div', { class: 'sp-result', role: 'status', 'aria-live': 'polite', hidden: true });
    const known = h('div', { class: 'sp-known' });
    const goBtn = btn('Open', { primary: true, id: 'sp-go' });
    const cancelBtn = btn('Cancel', { onClick: () => ctx.close() });
    function showKnown(st) {
      known.textContent = '';
      if (!st) return;
      const libs = (st.libraries || []).filter((l) => l.kind !== 'onedrive');
      const sure = libs.filter((l) => l.certain).length;
      let text;
      if (!st.roots.length && st.settings !== 'read') text = 'OneDrive isn’t set up on this Mac (no OneDrive folder in ~/Library/CloudStorage).';
      else if (st.settings === 'read') text = `OneDrive on this Mac: ${sure} synced ${sure === 1 ? 'library' : 'libraries'} with a known address` + (libs.length > sure ? `, ${libs.length - sure} matched by name only.` : '.');
      else text = 'OneDrive’s settings weren’t found, so Strom matches libraries by folder name. Such matches are shown as uncertain.';
      known.append(h('span', { text }));
    }
    function render(v) {
      out.textContent = '';
      out.hidden = !v;
      if (!v) return;
      out.className = 'sp-result tone-' + v.tone;
      if (v.title) out.append(h('div', { class: 'sp-title', text: v.title }));
      if (v.text) out.append(h('p', { class: 'sp-text', text: v.text }));
      const row = h('div', { class: 'sp-actions' });
      for (const a of v.actions || []) {
        const b = btn(a.label, { primary: !!a.primary, cls: 'sp-act', title: a.path || a.url || '' });
        b.dataset.act = a.id;
        b.addEventListener('click', () => runAction(a));
        row.append(b);
      }
      if (row.childNodes.length) out.append(row);
      const first = row.querySelector('.tl-btn.primary') || row.querySelector('.tl-btn');
      if (first) setTimeout(() => { try { first.focus(); } catch (_) { /* ignore */ } }, 0);
    }
    function go(path, select) {
      const s = S(); if (!s) return;
      ctx.close();
      if (select) s.navigateSelect(path, [select]); else s.navigate(path);
    }
    function runAction(a) {
      if (a.id === 'open') go(a.path, a.select);
      else if (a.id === 'browser') openURL(a.url);
      else if (a.id === 'copy') copy([a.url]);
    }
    async function resolve() {
      if (ctx.busy) return;
      const url = input.value.trim();
      if (!url) { render({ tone: 'error', title: 'Paste a SharePoint or Teams link first.' }); input.focus(); return; }
      ctx.setBusy(true); goBtn.disabled = true;
      let res;
      try { res = await S().api('POST', '/api/sharepoint/resolve', { url }); } catch (e) {
        ctx.setBusy(false); goBtn.disabled = false;
        render({ tone: 'error', title: (e && e.message) || 'Strom couldn’t follow this link' });
        input.setAttribute('aria-invalid', 'true'); input.focus();
        return;
      }
      ctx.setBusy(false); goBtn.disabled = false;
      input.setAttribute('aria-invalid', 'false');
      const v = resultView(res);
      load(false);   // the resolve scanned: pick up what it found
      if (v.close) { go(v.open, v.select); S().toast(v.toast, 'success'); return; }
      render(v);
    }
    goBtn.addEventListener('click', resolve);
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); resolve(); } });
    input.addEventListener('input', () => { input.removeAttribute('aria-invalid'); });
    ctx.body.append(field('SharePoint or Teams link', input), hint, out, known);
    ctx.foot.append(h('span', { class: 'tl-grow' }), cancelBtn, goBtn);
    if (opts && opts.url) input.value = String(opts.url);
    load(false).then(showKnown);
    setTimeout(() => { try { input.focus(); input.select(); } catch (_) { /* ignore */ } }, 0);
    return ctx;
  }
  SP.open = openDialog;
  SP.state = () => STATE;
  SP.reload = (scan) => load(!!scan);
  root.StromSharePoint = SP;

  function boot() {
    const T = root.StromTools;
    if (T && T.register) T.register('sharepoint', openDialog);
    watchNav();
    const s = S();
    const ready = s && s.whenReady ? s.whenReady : Promise.resolve();
    ready.then(() => load(false), () => load(false));
    root.addEventListener('strom:quick', () => { if (!fresh()) load(false); else decorate(); });
    // in a OneDrive folder the provider is awake anyway: look at its roots and shortcuts once
    root.addEventListener('strom:recent', () => {
      const cur = s && s.current ? s.current() : '';
      if (cur && STATE && !STATE.scanned && rootFor(cur, STATE)) load(true);
    });
  }
  boot();
})(typeof window !== 'undefined' ? window : globalThis);
