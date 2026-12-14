/* Search by meaning (E1), Find Similar (E2), Jump by meaning (⌘P), Link To… and the Strom Mind ignore list
   (PLAN §2–§4, DESIGN §19.19). Plain JS, CSP-safe, no dependencies. window.StromMeaning.
   Talks to the engine through window.strom.api only: POST /api/mind/search, GET /api/mind/similar,
   POST /api/mind/link, POST /api/mind/unlink, GET /api/mind/node, GET /api/mind/entities, GET/POST /api/mind/roots.
   Everything works without a language model; the engine never sends these to one. */
(function () {
  'use strict';

  const S = () => window.strom || {};
  const has = (n) => typeof S()[n] === 'function';
  const K = () => (window.StromTools && window.StromTools.kit) || null;
  const M = () => window.StromMind || null;

  const basename = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i >= 0 ? s.slice(i + 1) : s; };
  const dirname = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i > 0 ? s.slice(0, i) : '/'; };
  const tildify = (p) => { const home = has('home') ? S().home() : ''; return home && p && (p === home || p.startsWith(home + '/')) ? '~' + p.slice(home.length) : (p || ''); };
  const quote = (s) => '“' + s + '”';
  const arr = (v) => (Array.isArray(v) ? v : []);
  const toast = (m, k, ms, action) => { if (has('toast')) S().toast(m, k || 'info', ms, action); };
  const announce = (m) => { if (has('announce')) S().announce(m); };
  const errText = (err) => (err && err.message) || String(err);
  const notAvail = (err) => !!(err && [404, 405, 501].includes(err.status));
  const api = (method, path, body) => (has('api') ? S().api(method, path, body) : Promise.reject(Object.assign(new Error('Strom isn’t ready'), { status: 0 })));
  const qs = (o) => { const p = new URLSearchParams(); for (const k in o) if (o[k] !== undefined && o[k] !== null && o[k] !== '') p.set(k, o[k]); const s = p.toString(); return s ? '?' + s : ''; };
  const lsGet = (k, d) => { try { const v = localStorage.getItem('strom.meaning.' + k); return v === null ? d : JSON.parse(v); } catch (_) { return d; } };
  const lsSet = (k, v) => { try { localStorage.setItem('strom.meaning.' + k, JSON.stringify(v)); } catch (_) { /* ignore */ } };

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
  function sv(id, cls) {
    const NS = 'http://www.w3.org/2000/svg';
    const s = document.createElementNS(NS, 'svg');
    s.setAttribute('class', cls || 'i');
    s.setAttribute('aria-hidden', 'true');
    const u = document.createElementNS(NS, 'use');
    u.setAttribute('href', '#' + id);
    s.appendChild(u);
    return s;
  }
  const fileIcon = (e) => sv(window.StromIcons && e ? StromIcons.forEntry(e) : 'ft-file', 'fi');

  const available = () => !!(M() && M().available && M().available());

  // ------------------------------------------------------------------ API
  const API = {
    search: (q, o) => api('POST', '/api/mind/search', Object.assign({ q }, o || {})),
    similar: (path) => api('GET', '/api/mind/similar' + qs({ path })),
    link: (body) => api('POST', '/api/mind/link', body),
    unlink: (body) => api('POST', '/api/mind/unlink', body),
    node: (path) => api('GET', '/api/mind/node' + qs({ path })),
    entities: (q) => api('GET', '/api/mind/entities' + qs({ q, limit: 8 })),
    roots: () => api('GET', '/api/mind/roots'),
    saveRoots: (patch) => api('POST', '/api/mind/roots', patch)
  };

  // a result → a list entry that keeps why it matched (shown in the row, read by VoiceOver)
  function entryOf(x) {
    if (!x || !x.entry || !x.entry.path) return null;
    const e = Object.assign({}, x.entry);
    if (x.why) e.why = x.why;
    return e;
  }
  const entriesOf = (d) => arr(d && d.results).map(entryOf).filter(Boolean);

  // ------------------------------------------------------------------ E1: search by meaning
  // Shown as a virtual folder (the search-results machinery of app.js); live while typing.
  function meaningSpec(q) {
    return {
      key: 'meaning:' + q, kind: 'meaning', name: 'By meaning: ' + q, icon: 'ft-search', q, crumb: 'Files about ' + quote(q),
      empty: 'Nothing matches by meaning. Strom finds files by their names, the people, projects and topics in them and their text.',
      query: null, engine: '',
      load: async function () {
        const d = await API.search(q, { limit: 100 });
        this.query = (d && d.query) || null;
        this.note = (d && d.note) || '';   // the word index is being rebuilt: shown in the bar (mind.js)
        return { entries: entriesOf(d) };
      }
    };
  }
  let lastLive = '';
  function search(q, opts) {
    q = String(q || '').trim();
    opts = opts || {};
    if (!q) return false;
    if (!available()) { toast('Search by meaning needs Strom Mind', 'error'); return false; }
    if (!has('showVirtual')) return false;
    lastLive = q;
    return S().showVirtual(meaningSpec(q), { keepInput: true, focusList: !!opts.focus });
  }

  // Names search mixed with matches by meaning (a choice in Settings › Intelligence › Index; off by default).
  const mixOn = () => available() && lsGet('mix', false) === true;
  function setMix(on) { lsSet('mix', !!on); }
  // adds the files found by meaning inside folder that the name search did not find, after them
  async function mixInto(d, q, folder) {
    d = d || {};
    const names = arr(d.entries);
    let more = [];
    try { more = entriesOf(await API.search(q, { folder, limit: 30 })); } catch (_) { more = []; }
    const have = new Set(names.map((e) => e.path));
    return Object.assign({}, d, { entries: names.concat(more.filter((e) => !have.has(e.path))) });
  }

  // ------------------------------------------------------------------ E2: Find Similar
  function similarSpec(path) {
    const name = basename(path);
    return {
      key: 'similar:' + path, kind: 'similar', name: 'Similar to ' + name, icon: 'ft-search', path, crumb: 'Similar to ' + quote(name),
      empty: 'Strom Mind found nothing similar to this file yet.',
      load: async function () {
        const d = await API.similar(path);
        this.note = (d && d.note) || '';
        return { entries: entriesOf(d) };
      }
    };
  }
  async function findSimilar(entries) {
    const e = arr(entries).length ? entries[0] : (has('selection') ? S().selection()[0] : null);
    if (!e || e.isDir) { toast('Select a file first'); return false; }
    if (!available()) { toast('Find Similar needs Strom Mind', 'error'); return false; }
    if (!has('showVirtual')) return false;
    try { return await S().showVirtual(similarSpec(e.path), {}); }
    catch (err) { toast(errText(err), 'error'); return false; }
  }

  // tab history / restored tabs: 'mind:meaning:<q>', 'mind:similar:<path>'
  function restore(key) {
    const m = /^mind:(meaning|similar):([\s\S]+)$/.exec(key || '');
    if (!m || !has('showVirtual')) return false;
    const run = () => S().showVirtual(m[1] === 'meaning' ? meaningSpec(m[2]) : similarSpec(m[2]), { keepInput: m[1] === 'meaning' });
    if (available()) run();
    else setTimeout(() => { if (available()) run(); }, 1500);   // Strom Mind may still be starting
    return true;
  }

  // ------------------------------------------------------------------ ⌘P: Jump by meaning
  function openJump() {
    const kit = K();
    if (!kit) return;
    if (!available()) { toast('Jump by meaning needs Strom Mind', 'error'); return; }
    const ctx = kit.openModal({ name: 'mind-jump', title: 'Jump by Meaning', size: 'palette', top: true, hideFoot: true });
    if (!ctx) return;
    ctx.el.classList.add('mj');
    ctx.head.classList.add('pal-head');
    ctx.titleEl.classList.add('tl-sr');
    const input = h('input', { id: 'mind-jump-input', type: 'text', class: 'pal-input', spellcheck: 'false', autocomplete: 'off', placeholder: 'What is the file about? A name, a person, a project, words in it…',
      'aria-label': 'Jump to a file by meaning', role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'mind-jump-list', 'aria-autocomplete': 'list', 'data-autofocus': '1' });
    ctx.head.insertBefore(h('span', { class: 'pal-search' }, sv('i-sparkle')), ctx.titleEl);
    ctx.head.insertBefore(input, ctx.titleEl.nextSibling);
    const list = h('div', { class: 'pal-list', id: 'mind-jump-list', role: 'listbox', 'aria-label': 'Files' });
    const status = h('div', { class: 'tl-sr', role: 'status', 'aria-live': 'polite' });
    ctx.body.classList.add('pal-body');
    ctx.body.append(list, status, h('div', { class: 'pal-foot', 'aria-hidden': 'true' },
      h('span', null, h('kbd', { text: '↑' }), h('kbd', { text: '↓' }), ' select'), h('span', null, h('kbd', { text: '↵' }), ' show in folder'),
      h('span', null, h('kbd', { text: '⌘↵' }), ' open'), h('span', null, h('kbd', { text: 'Esc' }), ' close')));
    let items = [], cur = 0, seq = 0, timer = 0;
    function hint(text) { list.textContent = ''; list.appendChild(h('div', { class: 'pal-empty', text })); items = []; input.removeAttribute('aria-activedescendant'); }
    function setCur(i) {
      if (!items.length) return;
      cur = (i + items.length) % items.length;
      items.forEach((it, k) => { it.el.classList.toggle('active', k === cur); it.el.setAttribute('aria-selected', k === cur ? 'true' : 'false'); });
      input.setAttribute('aria-activedescendant', items[cur].el.id);
      items[cur].el.scrollIntoView({ block: 'nearest' });
    }
    function render(rs) {
      list.textContent = ''; items = [];
      if (!rs.length) { hint('Nothing matches by meaning.'); status.textContent = 'No files'; return; }
      rs.forEach((e, i) => {
        const el = h('div', { class: 'palette-item mj-item', role: 'option', id: 'mj-opt-' + i, 'aria-selected': 'false', 'data-path': e.path },
          h('span', { class: 'pal-icon' }, fileIcon(e)),
          h('span', { class: 'mj-text' }, h('span', { class: 'pal-label', text: e.name }), h('span', { class: 'mj-why', text: [tildify(dirname(e.path)), e.why].filter(Boolean).join(' · ') })));
        el.addEventListener('mousemove', (e) => { if (cur !== i && realMove(e)) setCur(i); });
        el.addEventListener('click', (ev) => go(i, ev.metaKey || ev.ctrlKey));
        list.appendChild(el);
        items.push({ e, el });
      });
      setCur(0);
      status.textContent = rs.length + (rs.length === 1 ? ' file' : ' files');
    }
    async function run() {
      const q = input.value.trim();
      const my = ++seq;
      if (q.length < 2) { hint('Type what the file is about. Strom looks at names, people, projects, topics and the text of documents.'); return; }
      let d;
      try { d = await API.search(q, { limit: 12 }); } catch (err) { if (my === seq) hint(notAvail(err) ? 'Search by meaning isn’t available.' : errText(err)); return; }
      if (my !== seq || !kit.isActive(ctx)) return;
      render(entriesOf(d));
      if (d && d.note) { list.appendChild(h('div', { class: 'pal-empty mj-note', role: 'note', text: d.note })); status.textContent += '. ' + d.note; }
    }
    async function go(i, open) {
      const it = items[i];
      if (!it) return;
      ctx.close();
      if (open && has('api')) { try { await api('POST', '/api/open', { path: it.e.path }); } catch (err) { toast(errText(err), 'error'); } return; }
      if (has('reveal')) S().reveal(it.e.path);
    }
    input.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(run, 150); });
    input.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown') { e.preventDefault(); setCur(cur + 1); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); setCur(cur - 1); }
      else if (e.key === 'Enter') { e.preventDefault(); clearTimeout(timer); if (items.length) go(cur, e.metaKey || e.ctrlKey); else run(); }
    });
    run();
    kit.focusFirst(ctx.el);
  }

  // ------------------------------------------------------------------ Link To… / Unlink (PLAN §3), with Edit › Undo
  const TYPES = [['topic', 'topic'], ['project', 'project'], ['customer', 'customer'], ['person', 'person']];
  const undoAction = { label: 'Undo', run: () => { if (has('undo')) S().undo(); } };
  function linked(msg) { if (has('refreshUndo')) S().refreshUndo(); toast(msg + ' — ⌘Z undoes it', 'success', 6000, undoAction); announce(msg); }
  async function linkPair(a, b) {
    try {
      await API.link({ from: a.path, to: b.path });
      linked('Linked ' + quote(a.name) + ' and ' + quote(b.name));
      return true;
    } catch (err) { toast(notAvail(err) ? 'Linking isn’t available' : errText(err), 'error'); return false; }
  }
  async function openLink(entries) {
    const files = arr(entries && entries.length ? entries : (has('selection') ? S().selection() : [])).filter((e) => !e.isDir);
    if (!available()) { toast('Linking needs Strom Mind', 'error'); return; }
    if (files.length === 2) { linkPair(files[0], files[1]); return; }
    if (files.length !== 1) { toast('Select one file, or two files to link them'); return; }
    const kit = K();
    if (!kit) return;
    const src = files[0];
    const ctx = kit.openModal({ name: 'mind-link', title: 'Link ' + quote(src.name) + ' To…', icon: 'mind', size: 'md' });
    if (!ctx) return;
    const input = h('input', { type: 'text', id: 'mind-link-input', class: 'tl-input', spellcheck: 'false', autocomplete: 'off', placeholder: 'A file, a person, a project, a topic…',
      role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'mind-link-list', 'aria-autocomplete': 'list', 'data-autofocus': '1' });
    const list = h('div', { class: 'mind-link-list', id: 'mind-link-list', role: 'listbox', 'aria-label': 'Link to' });
    const current = h('div', { class: 'mind-link-current' });
    ctx.body.append(kit.field('Link to', input), list,
      h('p', { class: 'tl-hint', text: 'A link tells Strom Mind that the files belong together, or what a file is about. Nothing changes on disk. ⌘Z undoes it.' }), current);
    ctx.foot.append(kit.btn('Done', { primary: true, onClick: () => ctx.close() }));
    let opts = [], cur = 0, seq = 0, timer = 0;
    function setCur(i) {
      if (!opts.length) return;
      cur = (i + opts.length) % opts.length;
      opts.forEach((o, k) => { o.el.classList.toggle('active', k === cur); o.el.setAttribute('aria-selected', k === cur ? 'true' : 'false'); });
      input.setAttribute('aria-activedescendant', opts[cur].el.id);
      opts[cur].el.scrollIntoView({ block: 'nearest' });
    }
    function option(o, i) {
      const el = h('div', { class: 'mind-link-opt', role: 'option', id: 'ml-opt-' + i, 'aria-selected': 'false' },
        o.icon, h('span', { class: 'mind-link-name', text: o.label }), o.detail ? h('span', { class: 'mind-link-detail', text: o.detail }) : null);
      el.addEventListener('mousemove', (e) => { if (cur !== i && realMove(e)) setCur(i); });
      el.addEventListener('click', () => choose(i));
      return el;
    }
    async function run() {
      const q = input.value.trim();
      const my = ++seq;
      list.textContent = ''; opts = [];
      input.removeAttribute('aria-activedescendant');
      if (q.length < 2) return;
      const [ents, files2] = await Promise.all([API.entities(q).catch(() => null), API.search(q, { limit: 8 }).catch(() => null)]);
      if (my !== seq || !kit.isActive(ctx)) return;
      const out = [];
      const exact = arr(ents && ents.entities).some((e) => String(e.name).toLowerCase() === q.toLowerCase());
      for (const e of arr(ents && ents.entities).filter((x) => x.type !== 'year' && x.type !== 'doctype').slice(0, 6)) {
        out.push({ to: e.id, label: e.name, detail: e.type, icon: sv('i-entity'), done: 'Linked ' + quote(src.name) + ' to ' + quote(e.name) });
      }
      for (const f of entriesOf(files2).filter((x) => x.path !== src.path).slice(0, 6)) {
        out.push({ to: f.path, label: f.name, detail: tildify(dirname(f.path)), icon: fileIcon(f), done: 'Linked ' + quote(src.name) + ' and ' + quote(f.name) });
      }
      if (!exact) for (const [t, label] of TYPES) out.push({ to: q, type: t, label: 'New ' + label + ' ' + quote(q), icon: sv('i-plus'), done: 'Linked ' + quote(src.name) + ' to the new ' + label + ' ' + quote(q) });
      out.forEach((o, i) => { o.el = option(o, i); list.appendChild(o.el); });
      opts = out;
      setCur(0);
    }
    async function choose(i) {
      const o = opts[i];
      if (!o) return;
      try {
        await API.link(Object.assign({ from: src.path, to: o.to }, o.type ? { type: o.type } : {}));
        input.value = ''; list.textContent = ''; opts = [];
        linked(o.done);
        loadCurrent();
      } catch (err) { toast(errText(err), 'error'); }
    }
    async function loadCurrent() {
      let d = null;
      try { d = await API.node(src.path); } catch (err) { d = null; }
      if (!kit.isActive(ctx)) return;
      current.textContent = '';
      const mine = arr(d && d.edges).filter((e) => e.source === 'user' && ['linked', 'about', 'belongs'].includes(e.kind) && e.other);
      if (!mine.length) return;
      current.appendChild(h('h3', { class: 'mind-h3', text: 'Linked by you' }));
      const ul = h('ul', { class: 'mind-link-mine', 'aria-label': 'Linked by you' });
      for (const e of mine) {
        const o = e.other || {};
        const name = o.path ? basename(o.path) : (o.name || o.id);
        const b = h('button', { type: 'button', class: 'set-mini mind-unlink-btn', 'aria-label': 'Unlink ' + name, 'data-to': o.path || o.id }, 'Unlink');
        b.addEventListener('click', async () => {
          try {
            await API.unlink({ from: src.path, to: o.path || o.id, kind: e.kind });
            if (has('refreshUndo')) S().refreshUndo();
            toast('Unlinked ' + quote(name) + ' — ⌘Z undoes it', 'success', 6000, undoAction);
            announce('Unlinked ' + name);
            loadCurrent();
          } catch (err) { toast(errText(err), 'error'); }
        });
        ul.appendChild(h('li', { class: 'mind-link-row' }, o.path ? fileIcon({ path: o.path, name, isDir: false }) : sv(e.kind === 'belongs' ? 'i-cluster' : 'i-entity'),
          h('span', { class: 'mind-link-name', text: name }), h('span', { class: 'mind-link-detail', text: o.path ? tildify(dirname(o.path)) : (o.type || (e.kind === 'belongs' ? 'cluster' : '')) }), b));
      }
      current.appendChild(ul);
    }
    input.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(run, 150); });
    input.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown') { e.preventDefault(); setCur(cur + 1); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); setCur(cur - 1); }
      else if (e.key === 'Enter') { e.preventDefault(); if (opts.length) choose(cur); }
    });
    loadCurrent();
    kit.focusFirst(ctx.el);
  }

  // ------------------------------------------------------------------ Settings › Intelligence › Index: ignore list, files per folder, mixed search
  // k: the sub-pane kit of mind.js (row, note, sep, labelFor, pushBtn, flashSaved, rebuild)
  async function settingsRows(k) {
    const { row, note, sep, labelFor, pushBtn } = k;
    let rd;
    try { rd = await API.roots(); } catch (err) { return []; }
    const ms = (rd && rd.settings) || {};
    const defaults = arr(rd && rd.defaults && rd.defaults.ignores);
    const home = (rd && rd.home) || (has('home') ? S().home() : '');
    const all = arr(ms.ignores);
    const isForgotten = (x) => x.startsWith('/') && x.endsWith('/**');   // listed under Forgotten folders (mind.js)
    const shown = all.filter((x) => !isForgotten(x));
    const save = async (patch) => {
      try {
        const r = await API.saveRoots(patch);
        if (M() && M()._state && r && r.settings) M()._state.mindSettings = r.settings;
        k.flashSaved(true); k.rebuild(); return true;
      } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); return false; }
    };
    const out = [sep()];
    const list = h('div', { class: 'mind-list', id: 'mind-ignores', role: 'list', 'aria-label': 'Skipped by Strom Mind' });
    for (const x of shown) {
      const label = x.endsWith('/**') ? tildify(x.slice(0, -3)) + '/' : x;
      const rm = h('button', { type: 'button', class: 'mind-icon-btn', 'aria-label': 'Stop skipping ' + label, title: 'Stop skipping' }, sv('i-close'));
      rm.addEventListener('click', () => save({ ignores: all.filter((y) => y !== x) }));
      list.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-pattern': x }, sv(x.includes('/') ? 'ft-folder' : 'i-filter', x.includes('/') ? 'fi' : 'i'),
        h('span', { class: 'mind-list-path', text: label, title: x }), defaults.includes(x) ? h('span', { class: 'mind-src', text: 'Default' }) : null, rm));
    }
    if (!shown.length) list.appendChild(h('div', { class: 'mind-dim', text: 'Nothing is skipped apart from hidden files.' }));
    const add = h('input', { type: 'text', id: 'mind-ignore-add', class: 'set-input', placeholder: '*.log, Archive, ~/Documents/Old', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Add a name, pattern or folder to skip' });
    const addIt = async () => {
      let v = add.value.trim();
      if (!v) return;
      if (v === '~' || v.startsWith('~/')) v = home + v.slice(1);
      if (v.startsWith('/')) v = v.replace(/\/+(\*\*)?$/, '') + '/**';   // a folder and everything in it
      if (all.includes(v)) { add.value = ''; return; }
      if (await save({ ignores: all.concat([v]) })) toast('Strom Mind skips ' + quote(v.endsWith('/**') ? tildify(v.slice(0, -3)) : v) + ' and forgets what it knew about it');
    };
    add.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); addIt(); } });
    const addBtn = pushBtn('Skip', { id: 'mind-ignore-add-btn', onClick: addIt });
    const reset = pushBtn('Restore Defaults', { id: 'mind-ignore-reset', onClick: () => save({ ignores: defaults.concat(all.filter(isForgotten)) }) });
    out.push(row('Skip:', list, h('div', { class: 'mind-inline mind-wrap' }, add, addBtn, reset)));
    out.push(row('', note('Names and patterns (* and ?) match any part of a path, a folder (starting with / or ~) everything inside it. Strom Mind never reads what it skips, and forgets what it knew about it. The files are not touched.')));
    // max files per watched folder (Settings.maxFilesPerRoot)
    const max = h('input', { type: 'number', id: 'mind-max-files', class: 'set-input mind-num', min: '1', max: '2000000', step: '1000', value: String(ms.maxFilesPerRoot || (rd.defaults && rd.defaults.maxFilesPerRoot) || 200000) });
    max.addEventListener('change', () => {
      const n = Math.round(+max.value);
      if (!(n >= 1 && n <= 2000000)) { k.flashSaved(false); toast('Enter a number from 1 to 2,000,000', 'error'); return; }
      save({ maxFilesPerRoot: n });
    });
    out.push(row(labelFor('Files per folder:', 'mind-max-files'), h('div', { class: 'mind-inline' }, max, h('span', { class: 'mind-dim', text: 'at most, in each folder Strom reads' }))));
    out.push(row('', note('A folder with more files is read only up to this number, so a huge folder cannot keep Strom Mind busy.')));
    // mixed name search
    const mix = h('input', { type: 'checkbox', id: 'mind-mix-search', checked: lsGet('mix', false) === true });
    mix.addEventListener('change', () => { setMix(mix.checked); k.flashSaved(true); });
    out.push(row('Search:', h('label', { class: 'set-check', for: 'mind-mix-search' }, mix, h('span', { text: 'Add matches by meaning to name searches' }))));
    out.push(row('', note('Below the files whose names match, the search lists files in the same folder that match by meaning, with why. Meaning in the search field always searches by meaning only.')));
    return out;
  }

  // ------------------------------------------------------------------ commands (app.js run(): 'mind-similar', 'mind-jump', 'mind-link', 'mind-meaning')
  function command(id, ctx) {
    ctx = ctx || {};
    switch (id) {
      case 'similar': findSimilar(ctx.entries); break;
      case 'jump': openJump(); break;
      case 'link': openLink(ctx.entries); break;
      case 'meaning': if (!available()) { toast('Search by meaning needs Strom Mind', 'error'); break; } if (has('focusSearch')) S().focusSearch('meaning'); break;
      default: break;
    }
  }
  window.StromMeaning = {
    available, search, mixOn, setMix, mixInto, findSimilar, restore, openJump, openLink, settingsRows, command,
    lastLive: () => lastLive,
    _entriesOf: entriesOf   // for tests
  };
})();
