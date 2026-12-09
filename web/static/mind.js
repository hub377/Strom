/* Strom Mind — web UI of the meaning layer (DESIGN §19.5–§19.9, §19.16).
   Plain JS, no dependencies, CSP-safe (no inline handlers, everything escaped / built with DOM APIs).
   Talks to the backend only through window.strom.api (token-protected /api/mind/*) and uses the
   modal framework of tools.js (StromTools.kit / StromTools.register). Every feature degrades to a
   "not available" state when the backend doesn't answer (404/405/501). */
(function () {
  'use strict';

  // ------------------------------------------------------------------ hooks & helpers
  const S = () => window.strom || {};
  const has = (n) => typeof S()[n] === 'function';
  const T = () => window.StromTools || null;
  const K = () => (T() && T().kit) || null;
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));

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
  // sprite icon (icons.js ids, e.g. 'i-mind', 'ft-folder')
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
  const toast = (m, k, ms, action) => { if (has('toast')) S().toast(m, k || 'info', ms, action); };
  const announce = (m) => { if (has('announce')) S().announce(m); };
  const basename = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i >= 0 ? s.slice(i + 1) : s; };
  const dirname = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i > 0 ? s.slice(0, i) : '/'; };
  const tildify = (p) => { const home = has('home') ? S().home() : ''; return home && p && (p === home || p.startsWith(home + '/')) ? '~' + p.slice(home.length) : (p || ''); };
  const quote = (s) => '“' + s + '”';
  const plural = (n, one, many) => (n === 1 ? one : (many || one + 's'));
  const NF = (() => { try { return new Intl.NumberFormat(navigator.language || 'en-US'); } catch (_) { return null; } })();
  const num = (n) => (NF ? NF.format(n) : String(n));
  function fmtSize(b) {
    if (has('formatSize')) return S().formatSize(b);
    if (b == null) return '';
    const u = ['bytes', 'KB', 'MB', 'GB', 'TB']; let i = 0; let v = b;
    while (v >= 1000 && i < u.length - 1) { v /= 1000; i++; }
    return (i ? v.toFixed(v < 10 ? 1 : 0) : v) + ' ' + u[i];
  }
  const fmtDate = (ms) => (has('formatDate') ? S().formatDate(ms) : new Date(ms).toLocaleString());
  const toMs = (t) => (typeof t === 'number' ? (t < 1e12 ? t * 1000 : t) : (t ? Date.parse(t) || 0 : 0));
  const MONTHS = (() => { try { return new Intl.DateTimeFormat('en', { month: 'short', year: 'numeric' }); } catch (_) { return null; } })();
  const monthKey = (ms) => { const d = new Date(ms); return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0'); };
  const monthLabel = (k) => { const [y, m] = k.split('-'); return MONTHS ? MONTHS.format(new Date(+y, +m - 1, 1)) : k; };
  const lsGet = (k, d) => { try { const v = localStorage.getItem('strom.mind.' + k); return v === null ? d : JSON.parse(v); } catch (_) { return d; } };
  const lsSet = (k, v) => { try { localStorage.setItem('strom.mind.' + k, JSON.stringify(v)); } catch (_) { /* ignore */ } };
  async function copyText(text) {
    const kit = K();
    if (kit && kit.copyText) return kit.copyText(text);
    try { await navigator.clipboard.writeText(text); return true; } catch (_) { return false; }
  }

  // ------------------------------------------------------------------ API (§19.10, contracts §19.13/§19.14/§19.15)
  const UNAVAILABLE = new Set([404, 405, 501]);
  const missing = new Set();        // endpoints that answered "not available"
  async function call(method, path, body) {
    if (!has('api')) throw Object.assign(new Error('Strom isn’t ready'), { status: 0 });
    try {
      return await S().api(method, path, body);
    } catch (err) {
      if (err && UNAVAILABLE.has(err.status)) missing.add(path.split('?')[0]);
      throw err;
    }
  }
  const qs = (o) => { const p = new URLSearchParams(); for (const k in o) if (o[k] !== undefined && o[k] !== null && o[k] !== '') p.set(k, o[k]); const s = p.toString(); return s ? '?' + s : ''; };
  const notAvail = (err) => !!(err && UNAVAILABLE.has(err.status));
  const errText = (err) => (err && err.message) || String(err);

  const API = {
    status: () => call('GET', '/api/mind/status'),
    settings: () => call('GET', '/api/mind/settings'),
    saveSettings: (body) => call('POST', '/api/mind/settings', body),
    models: () => call('GET', '/api/mind/models'),
    pull: (model) => call('POST', '/api/mind/pull', { model }),
    ollamaStart: () => call('POST', '/api/mind/ollama/start', {}),            // 1.0.1
    ollamaStop: (confirm) => call('POST', '/api/mind/ollama/stop', { confirm: !!confirm }),
    tree: (parent) => call('GET', '/api/mind/tree' + qs({ id: parent, hidden: st.showHidden ? '1' : '' })),
    list: (o) => call('GET', '/api/mind/list' + qs(o)),
    why: (o) => call('GET', '/api/mind/why' + qs(o)),
    roots: () => call('GET', '/api/mind/roots'),
    saveRoots: (patch) => call('POST', '/api/mind/roots', patch),
    node: (o) => call('GET', '/api/mind/node' + qs(o)),
    related: (path) => call('GET', '/api/mind/related' + qs({ path })),
    entity: (o) => call('GET', '/api/mind/entity' + qs(o)),

    entities: (q) => call('GET', '/api/mind/entities' + qs({ q })),
    pin: (body) => call('POST', '/api/mind/pin', body),
    rename: (id, name) => call('POST', '/api/mind/rename', { id, name }),
    hide: (id, hidden) => call('POST', '/api/mind/hide', { id, hidden }),
    proposals: () => call('GET', '/api/mind/proposals'),
    accepted: () => call('GET', '/api/mind/proposals?status=accepted&limit=30'),   // recent accepts, for Undo
    accept: (id, body) => call('POST', '/api/mind/proposals/' + encodeURIComponent(id) + '/accept', body || {}),
    reject: (id, body) => call('POST', '/api/mind/proposals/' + encodeURIComponent(id) + '/reject', body || {}),
    ask: (q) => call('POST', '/api/mind/ask', { q }),
    pack: (body) => call('POST', '/api/mind/pack', body),
    garden: () => call('POST', '/api/mind/garden', {}),
    log: (o) => call('GET', '/api/mind/log' + qs(o || {})),
    reindex: (path) => call('POST', '/api/mind/reindex', path ? { path } : {}),
    forget: (path) => call('POST', '/api/mind/forget', { path }),                 // WP O: Forget this folder
    deleteAll: () => call('POST', '/api/mind/delete-all', { confirm: true }),     // WP O: Delete Strom Mind data
    privacy: (path, level) => call('POST', '/api/mind/privacy', { path, level }),
    privacyList: () => call('GET', '/api/mind/privacy'),
    key: (provider, key) => call('POST', '/api/mind/settings', { keys: { [provider]: key } }),   // §19.14: "" deletes
    job: (id) => call('GET', '/api/jobs/' + encodeURIComponent(id)),
    pullView: (id) => call('GET', '/api/mind/pull/' + encodeURIComponent(id)),
    gardenSummary: () => call('GET', '/api/mind/garden'),
    scope: () => call('GET', '/api/mcp/scope'),
    claudeDesktop: (body) => call('POST', '/api/mcp/claude-desktop', body)   // not provided by the backend yet (§19.16)
  };

  // ------------------------------------------------------------------ normalizers (tolerant to field names)
  const arr = (v) => (Array.isArray(v) ? v : []);
  const pick = (o, ...ks) => { if (!o) return undefined; for (const k of ks) if (o[k] !== undefined && o[k] !== null) return o[k]; return undefined; };
  // graph node / search hit / Entry → list Entry {path, name, isDir, size, mtime, ext, kind}
  function toEntry(x) {
    if (!x) return null;
    if (typeof x === 'string') return { path: x, name: basename(x), isDir: false, size: 0, mtime: 0, ext: (basename(x).match(/\.([^.]+)$/) || [])[1] || '', kind: '' };
    const e = x.entry && typeof x.entry === 'object' ? x.entry : x;
    const path = pick(e, 'path');
    if (!path) return null;
    const name = pick(e, 'name') || basename(path);
    const isDir = e.isDir !== undefined ? !!e.isDir : (e.kind === 'folder' || e.fileKind === 'folder');
    const out = {
      path, name, isDir, size: +pick(e, 'size') || 0, mtime: toMs(pick(e, 'mtime', 'modified')),
      ext: pick(e, 'ext') !== undefined ? String(e.ext).replace(/^\./, '') : ((name.match(/\.([^.]+)$/) || [])[1] || ''),
      kind: typeof e.kind === 'string' && !['file', 'folder', 'entity', 'cluster'].includes(e.kind) ? e.kind : (e.fileKind || ''),
      isPackage: !!e.isPackage, hidden: !!e.hidden, isSymlink: !!e.isSymlink
    };
    if (x.doctype || e.doctype) out.doctype = x.doctype || e.doctype;
    if (x.summary || e.summary) out.summary = x.summary || e.summary;
    if (x.why || x.reason) out.why = x.why || x.reason;
    return out;
  }
  function entriesOf(d) {
    if (d && d.listing && typeof d.listing === 'object') d = d.listing;   // §19.13 entity page
    const src = arr(pick(d, 'entries', 'files', 'results', 'items'));
    const seen = new Set();
    const out = [];
    for (const x of src) { const e = toEntry(x); if (e && !seen.has(e.path)) { seen.add(e.path); out.push(e); } }
    return out;
  }
  function whyText(x) {
    if (!x) return '';
    if (typeof x === 'string') return x;
    if (Array.isArray(x)) return x.map(whyText).filter(Boolean).join(' · ');
    const w = pick(x, 'why', 'explanation', 'reason');
    if (w) return whyText(w);
    if (Array.isArray(x.evidence)) return x.evidence.map((e) => (typeof e === 'string' ? e : e && e.text)).filter(Boolean).join(' · ');
    if (x.text) return x.text;
    return '';
  }
  const KIND_LABEL = { link: 'Link', entity: 'New entity', merge: 'Merge', name: 'Rename', place: 'Move', cluster: 'New project', version: 'Versions', 'watch-folder': 'Watch folder' };
  // accepts the engine can undo (PLAN §3); moves, renames and Trash go through ⌘Z instead
  const UNDO_KINDS = ['link', 'entity', 'merge', 'cluster', 'watch-folder'];
  const UNDO_CHIP = { link: 'Linked', entity: 'Created', merge: 'Merged', cluster: 'Grouped', 'watch-folder': 'Watching' };
  function canUndo(p) {
    const u = p && p.raw && p.raw.undo;
    return !!(p && p.status === 'accepted' && UNDO_KINDS.includes(p.kind) && u && !u.undone && !u.expired);
  }
  // undoes an accepted proposal; true when it was undone
  async function undoAccept(p) {
    try {
      const r = await call('POST', '/api/mind/proposals/' + encodeURIComponent(p.id) + '/undo', {});
      st.undoable = arr(st.undoable).filter((x) => x.id !== p.id);
      toast((r && r.proposal && r.proposal.result) || (p.kind === 'merge' ? 'Merge undone' : 'Undone'), 'success');
      document.dispatchEvent(new CustomEvent('strom:mind-proposals'));
      if (p.kind === 'watch-folder') { API.roots().then((rd) => { if (rd && rd.settings) st.mindSettings = rd.settings; }).catch(() => {}); loadStatus().then(schedulePoll); }
      loadTree().then(renderSection);
      return true;
    } catch (err) { toast(notAvail(err) ? 'Undo isn’t available' : errText(err), 'error'); return false; }
  }
  const TYPE_LABEL = { customer: 'Customer', project: 'Project', person: 'Person', topic: 'Topic', year: 'Year', doctype: 'Document type', thread: 'Thread', meeting: 'Meeting' };
  function normProposal(p) {
    if (!p || !p.id) return null;
    return {
      id: String(p.id), kind: p.kind || 'link', title: p.title || KIND_LABEL[p.kind] || 'Proposal', detail: p.detail || '',
      targets: arr(p.targets), confidence: typeof p.confidence === 'number' ? p.confidence : null,
      evidence: arr(p.evidence).map((e) => (typeof e === 'string' ? e : (e && (e.text || e.kind)) || '')).filter(Boolean),
      createdBy: p.createdBy || 'rules', source: typeof p.source === 'string' ? p.source : '', created: toMs(p.created || p.time), status: p.status || 'open', raw: p
    };
  }
  function normTreeNode(n, depth) {
    if (!n) return null;
    const kind = n.kind || (n.path ? 'file' : 'entity');
    const id = String(n.id || (n.path ? 'file:' + n.path : kind + ':' + (n.name || n.label)));
    return {
      id, kind, name: n.label || n.name || basename(n.path || '') || id, type: n.type || n.entityType || '',
      path: n.path || '', count: typeof n.count === 'number' ? n.count : (typeof n.files === 'number' ? n.files : null),
      pinned: !!n.pinned, hidden: !!n.hidden, virtual: !!(n.virtual || n.multiParent || (Array.isArray(n.parents) && n.parents.length > 1)),
      userLabel: !!n.userLabel, confirmed: !!n.confirmed,
      location: n.location && typeof n.location === 'object' ? n.location : null,   // clusters: where the group's files are (mindloc.js)
      places: arr(n.places),                                                         // files per location, when not all are on this Mac
      hasChildren: !!n.hasChildren || arr(n.children).length > 0,
      loaded: arr(n.children).length > 0 || !n.hasChildren,
      children: depth > 6 ? [] : arr(n.children).map((c) => normTreeNode(c, depth + 1)).filter(Boolean)
    };
  }
  function treeOf(d) {
    const src = Array.isArray(d) ? d : arr(pick(d, 'nodes', 'tree', 'roots', 'children'));
    return src.map((n) => normTreeNode(n, 0)).filter(Boolean);
  }

  // ------------------------------------------------------------------ state
  const st = {
    avail: null,            // null = unknown, true/false after the first status call
    status: null,
    tree: [],
    treeErr: '',
    proposals: [],
    models: null,
    modelsErr: '',
    settings: null,         // GET /api/mind/settings (raw)
    pulls: new Map(),       // model → {pct, text, done, error}
    expanded: new Set(lsGet('expanded', [])),
    showHidden: false,
    related: lsGet('related', false),
    onboarded: lsGet('onboarded', false)
  };
  const saveExpanded = () => lsSet('expanded', [...st.expanded].slice(-200));
  function available() { return st.avail === true; }

  // ------------------------------------------------------------------ status, models, tree, proposals
  let statusTimer = 0;
  async function loadStatus() {
    try {
      st.status = await API.status();
      const first = st.avail !== true;
      st.avail = true;
      if (first) onAvailable();
    } catch (err) {
      if (notAvail(err)) { st.avail = false; renderChrome(); }
      return null;
    }
    renderChrome();
    return st.status;
  }
  function onAvailable() {
    // E1: Meaning (search by meaning as you type, no model) in every build; Ask (a question a model may
    // turn into a query, Answer → Chat) only in a build with models: without one it would be Meaning again
    const meaning = $('#search-scope .scope-opt[data-scope="meaning"]');
    if (meaning) meaning.hidden = false;
    const ask = $('#search-scope .scope-opt[data-scope="ask"]');
    if (ask) ask.hidden = !!(st.noModels && meaning);
    const ib = $('#mind-inbox-btn');
    if (ib) ib.hidden = false;
    Promise.all([loadTree(), loadProposals(), needsOnboarding() ? loadModels() : null]).then(renderSection);
  }
  function indexing() {
    const s = st.status;
    if (!s) return null;
    const q = s.queue || {};
    const pending = (+q.new || 0) + (+q.backlog || 0);
    const busy = !!(s.scanning || pending > 0);
    return { busy, pending, done: +q.done || +s.indexed || 0, files: +s.files || 0, paused: !!s.paused };
  }
  function schedulePoll() {
    clearTimeout(statusTimer);
    const ix = indexing();
    statusTimer = setTimeout(async () => { await loadStatus(); renderSectionStatus(); schedulePoll(); }, ix && ix.busy ? 1500 : 15000);
  }
  async function loadModels() {
    if (st.noModels) { st.models = null; st.modelsErr = ''; return null; }   // no language models in this build
    try { st.models = await API.models(); st.modelsErr = ''; }
    catch (err) { st.models = null; st.modelsErr = notAvail(err) ? 'Model information isn’t available.' : errText(err); }
    return st.models;
  }
  async function loadTree() {
    try { st.tree = treeOf(await API.tree()); st.treeErr = ''; }
    catch (err) { st.tree = []; st.treeErr = notAvail(err) ? '' : errText(err); }
    return st.tree;
  }
  async function loadProposals() {
    try {
      const [d, acc] = await Promise.all([API.proposals(), API.accepted().catch(() => null)]);
      const list = (x) => arr(Array.isArray(x) ? x : pick(x, 'proposals', 'items')).map(normProposal).filter(Boolean);
      const all = list(d);
      st.proposals = all.filter((p) => p.status === 'open');
      // recent accepts that can still be undone (links, entities, merges, groups, watched folders), newest first
      const seen = new Set();
      st.undoable = all.concat(acc ? list(acc) : []).filter((p) => canUndo(p) && !seen.has(p.id) && seen.add(p.id))
        .sort((a, b) => (+b.raw.undo.time || 0) - (+a.raw.undo.time || 0)).slice(0, 10);
    } catch (err) { st.proposals = []; }
    renderBadge();
    document.dispatchEvent(new CustomEvent('strom:mind-proposals'));
    return st.proposals;
  }
  function renderBadge() {
    const b = $('#mind-inbox-btn');
    if (!b) return;
    const n = st.proposals.length;
    const badge = $('.mind-badge', b);
    if (badge) { badge.hidden = !n; badge.textContent = n > 99 ? '99+' : String(n); }
    b.setAttribute('aria-label', n ? `Proposals inbox, ${n} open` : 'Proposals inbox');
    b.title = n ? `Proposals inbox (${n} open)` : 'Proposals inbox';
    const it = $('.mind-node[data-mind-key="inbox"] .nav-badge');
    if (it) { it.textContent = String(n); it.hidden = !n; }
    // native shell: Dock badge = open proposals; a notification when new ones arrive while Strom is in the background
    const nat = window.stromNative;
    if (nat && typeof nat.badge === 'function' && n !== lastBadge) { try { nat.badge(n); } catch (_) { /* ignore */ } }
    if (nat && typeof nat.notify === 'function' && lastBadge >= 0 && n > lastBadge && !document.hasFocus()) {
      const d = n - lastBadge;
      try { nat.notify('proposals', 'Strom Mind', `${d} new ${plural(d, 'proposal')} in the inbox`); } catch (_) { /* ignore */ }
    }
    lastBadge = n;
  }
  let lastBadge = -1;
  function renderChrome() { renderBadge(); }

  // ------------------------------------------------------------------ onboarding (§19.8)
  function modelsInfo() {
    const m = st.models || {};
    // §19.14: ollama = "running" | "missing" | "off"; providers[] has {provider:'ollama', running, error}
    const provs = arr(m.providers);
    const op = provs.find((p) => p && p.provider === 'ollama') || {};
    const ollama = typeof m.ollama === 'string' ? { state: m.ollama } : (m.ollama || op || {});
    const stateRaw = pick(ollama, 'state', 'status');
    const running = ollama.running === true || stateRaw === 'running' || op.running === true;
    const installed = running || ollama.installed === true || stateRaw === 'installed';
    const installedModels = arr(pick(m, 'installed', 'local')).map((x) => (typeof x === 'string' ? { name: x } : x)).filter((x) => x && x.name);
    const instSet = new Set(installedModels.map((x) => x.name));
    const instHas = (name) => instSet.has(name) || instSet.has(name + ':latest') || [...instSet].some((n) => n.split(':')[0] === name && !name.includes(':'));
    let rec = pick(m, 'recommended');
    let list = [];
    if (Array.isArray(rec)) list = rec.map((r) => (typeof r === 'string' ? { name: r } : Object.assign({ name: r.model }, r)));
    else if (rec && typeof rec === 'object') {
      for (const role of ['fast', 'smart', 'embed']) {
        const r = rec[role];
        if (!r) continue;
        const o = typeof r === 'string' ? { name: r } : Object.assign({ name: r.model }, r);
        o.role = o.role || role;
        list.push(o);
      }
    }
    // merge duplicates (8 GB tier: fast = smart)
    const byName = new Map();
    for (const r of list) {
      if (!r || !r.name) continue;
      const cur = byName.get(r.name);
      if (cur) { cur.roles.push(...[].concat(r.roles || r.role || [])); continue; }
      byName.set(r.name, { name: r.name, size: +pick(r, 'approxBytes', 'size', 'bytes', 'sizeBytes') || 0, roles: [].concat(r.roles || r.role || []), installed: r.installed === true || instHas(r.name) });
    }
    const ti = (m.tier && typeof m.tier === 'object') ? m.tier : (st.status && st.status.ai && typeof st.status.ai.tier === 'object' ? st.status.ai.tier : null);
    const hw = (ti && ti.hardware) || m.hardware || {};
    const tier = ti ? (ti.id || ti.detected || '') : (typeof m.tier === 'string' ? m.tier : '');
    const starting = ollama.starting === true || stateRaw === 'starting';
    const useModels = m.useModels !== false;
    return { running, installed, stateRaw, models: [...byName.values()], installedModels, hw, tier, baseURL: pick(ollama, 'baseURL', 'url') || '',
      starting, stopping: ollama.stopping === true, local: ollama.local !== false, autoStart: ollama.autoStart !== false, stopOnQuit: ollama.stopOnQuit === true,
      lastError: ollama.lastError || '', owned: ollama.ownedByStrom === true, stoppedByUser: ollama.stoppedByUser === true, useModels };
  }

  // ------------------------------------------------------------------ Ollama start / stop (1.0.1)
  // state for the UI: running | starting | stopping | installed | missing | unreachable | off | unknown
  // where a provider's server is: "this-mac" | "network" | "cloud" (from the models overview)
  const NETWORK_NOTE = 'This server is on another computer. Only folders set to Cloud are sent to it.';
  function provLocality(id) {
    const m = st.models || {};
    const p = arr(m.providers).find((x) => x && x.provider === id);
    return (p && p.locality) || '';
  }
  // Ollama's cloud models run through the local Ollama but are answered by its
  // online service; the models overview marks their routing steps "cloud".
  function cloudModelNote(row) {
    const names = [];
    for (const steps of Object.values((st.models && st.models.routing) || {})) {
      for (const s of arr(steps)) {
        if (s && s.locality === 'cloud' && (s.provider === 'ollama' || s.provider === 'openai-compatible') && s.model && !names.includes(s.model)) names.push(s.model);
      }
    }
    if (!names.length) return null;
    const many = names.length > 1;
    return row('', h('div', { class: 'set-note mind-network-note', id: 'mind-cloud-models',
      text: (many ? names.join(', ') + ' are cloud models' : names[0] + ' is a cloud model') + ': Ollama sends what it gets to its online service. Only folders set to Cloud are sent to ' + (many ? 'them.' : 'it.') }));
  }
  function ollamaUIState(mi) {
    if (!st.models) return 'unknown';
    if (!mi.useModels || mi.stateRaw === 'off') return 'off';
    if (mi.stopping) return 'stopping';
    if (mi.running) return 'running';
    if (mi.starting) return 'starting';
    if (!mi.local) return 'unreachable';
    return mi.installed ? 'installed' : 'missing';
  }
  function ollamaChanged() { document.dispatchEvent(new CustomEvent('strom:mind-ollama')); if (needsOnboarding()) renderSection(); }
  let ollamaWatch = 0;
  // while Ollama starts or stops, poll the models overview (SSE also reports the outcome)
  function watchOllama() {
    clearTimeout(ollamaWatch);
    const mi = modelsInfo();
    if (!(mi.starting || mi.stopping)) return;
    ollamaWatch = setTimeout(async () => { await loadModels(); ollamaChanged(); watchOllama(); }, 1000);
  }
  const apiErr = (err) => (err && err.data && err.data.error) || errText(err);
  async function ollamaStart() {
    try { const r = await API.ollamaStart(); if (r) st.models = r; }
    catch (err) {
      if (err && err.data && err.data.ollama && st.models) st.models.ollama = err.data.ollama;
      toast('Couldn’t start Ollama: ' + apiErr(err), 'error');
    }
    ollamaChanged(); watchOllama();
  }
  async function ollamaStop() {
    let r = null;
    try { r = await API.ollamaStop(false); }
    catch (err) {
      if (err && err.data && err.data.needsConfirm) {
        const ok = has('confirm') ? await S().confirm({ title: 'Stop Ollama?', text: 'Strom didn’t start this Ollama. Ollama may be used by other apps — they lose access to their models until Ollama runs again.', okLabel: 'Stop Ollama' }) : false;
        if (!ok) return;
        try { r = await API.ollamaStop(true); } catch (err2) { toast('Couldn’t stop Ollama: ' + apiErr(err2), 'error'); }
      } else toast('Couldn’t stop Ollama: ' + apiErr(err), 'error');
    }
    if (r) { st.models = r; toast('Ollama stopped — Strom won’t start it again until you do'); }
    else await loadModels();
    ollamaChanged(); watchOllama();
  }
  async function saveOllamaFlag(key, value) {
    try {
      const cur = await aiSettings();
      if (!cur) throw new Error('AI settings aren’t available');
      const next = clone(cur); next[key] = value;
      await saveAI(next);
      await loadModels();
      return true;
    } catch (err) { toast('Couldn’t save: ' + errText(err), 'error'); return false; }
  }
  // state line + buttons; prefix '' (onboarding card) or 'set-' (Settings › Intelligence › Models)
  function ollamaControls(mi, prefix) {
    const ui = ollamaUIState(mi);
    const id = (x) => 'mind-' + prefix + x;
    const line = h('div', { class: 'mind-card-state mind-ollama-line', id: id('ollama-state'), role: 'status', 'aria-live': 'polite' });
    line.dataset.state = ui;
    const dot = (k) => h('span', { class: 'mind-dot ' + k, 'aria-hidden': 'true' });
    const TEXT = {
      unknown: st.modelsErr || 'Looking for Ollama…',
      off: 'AI models are off — Strom uses its built-in engine',
      running: prefix ? 'Running' : 'Ollama is running',
      starting: 'Starting Ollama…',
      stopping: 'Stopping Ollama…',
      installed: prefix ? 'Installed — not running' : 'Ollama is installed but not running.',
      missing: prefix ? 'Not installed' : 'Ollama isn’t installed.',
      unreachable: 'Not reachable at ' + (mi.baseURL || 'its address')
    };
    if (ui === 'starting' || ui === 'stopping') line.append(h('span', { class: 'mind-spin', 'aria-hidden': 'true' }), h('span', { text: TEXT[ui] }));
    else line.append(dot({ running: 'ok', installed: 'warn', off: 'unknown', unknown: 'unknown' }[ui] || 'bad'), h('span', { text: TEXT[ui] }));
    const out = [line];
    const btns = h('div', { class: 'mind-inline mind-ollama-btns' });
    if (ui === 'installed') {
      const b = h('button', { type: 'button', class: prefix ? 'set-push' : 'mind-btn primary', id: id('start-ollama') }, 'Start Ollama');
      b.addEventListener('click', () => { b.disabled = true; ollamaStart(); });
      btns.appendChild(b);
    }
    if (ui === 'running' && mi.local) {
      const b = h('button', { type: 'button', class: prefix ? 'set-push' : 'mind-btn', id: id('stop-ollama'), title: mi.owned ? 'Stop the Ollama that Strom started' : 'Ollama may be used by other apps' }, 'Stop Ollama');
      b.addEventListener('click', () => { b.disabled = true; ollamaStop(); });
      btns.appendChild(b);
    }
    if (ui === 'missing') {
      const b = h('button', { type: 'button', class: 'mind-link', id: prefix ? id('get-ollama') : 'mind-get-ollama' }, 'Install Ollama from ollama.com');
      b.addEventListener('click', () => { if (has('openURL')) S().openURL('https://ollama.com/download'); });
      btns.appendChild(b);
    }
    if (btns.childNodes.length) out.push(btns);
    if (mi.lastError && (ui === 'installed' || ui === 'missing')) out.push(h('div', { class: 'mind-model-err', id: id('ollama-error'), text: 'Couldn’t start Ollama: ' + mi.lastError }));
    if (mi.stoppedByUser && ui === 'installed') out.push(h('div', { class: 'mind-ollama-note', text: 'Stopped — Strom won’t start it again until you click Start Ollama or relaunch Strom.' }));
    if (st.models && mi.useModels && mi.local && ui !== 'missing') {
      const cid = id('ollama-auto');
      const cb = h('input', { type: 'checkbox', id: cid, checked: mi.autoStart });
      cb.addEventListener('change', async () => { if (await saveOllamaFlag('autoStartOllama', cb.checked)) ollamaChanged(); else cb.checked = !cb.checked; });
      out.push(h('label', { class: 'set-check mind-check', for: cid }, cb, h('span', { text: 'Start Ollama automatically when Strom needs it' })));
    }
    return out;
  }
  function needsOnboarding() {
    if (st.onboarded || st.noModels) return false;
    const s = st.status || {};
    if (s.onboarded === true || (s.ai && s.ai.onboarded === true)) return false;
    if (s.ai && s.ai.useModels === false) return false;   // "Use AI models" is off: nothing to set up
    return true;
  }
  const ROLE_LABEL = { fast: 'Fast', smart: 'Smart', embed: 'Embeddings' };
  function tierLabel(tier, hw) {
    const gb = hw && hw.memBytes ? Math.round(hw.memBytes / 1073741824) : 0;
    const chip = hw && hw.os === 'darwin' ? (hw.appleSilicon ? 'Apple Silicon' : 'Intel') : '';
    const t = { '8gb': '8 GB', '16gb': '16 GB', '32gb': '32 GB or more', intel: 'Intel' }[tier] || '';
    return [gb ? gb + ' GB memory' : '', chip, t && !gb ? t + ' tier' : ''].filter(Boolean).join(', ');
  }
  async function startPull(model, after) {
    if (st.pulls.has(model) && !st.pulls.get(model).done) return;
    const p = { pct: 0, text: 'Starting…', done: false, error: '' };
    st.pulls.set(model, p);
    const upd = () => { document.dispatchEvent(new CustomEvent('strom:mind-pull', { detail: { model } })); };
    upd();
    let id = null;
    try {
      const r = await API.pull(model);
      id = r && (r.id || (r.pull && r.pull.id));
      if (r && r.pull) applyPull(p, r.pull);
    } catch (err) { p.done = true; p.error = notAvail(err) ? 'Downloading isn\u2019t available.' : errText(err); upd(); return; }
    p.id = id;
    while (id && !p.done) {
      await new Promise((r) => setTimeout(r, 350));
      if (p.done) break;      // SSE may have finished it
      let v;
      try { v = await API.pullView(id); } catch (err) { p.done = true; p.error = errText(err); break; }
      applyPull(p, v && v.pull ? v.pull : v);
      upd();
    }
    if (!id && !p.done) { p.done = true; p.pct = 100; p.text = 'Downloaded'; }
    upd();
    await loadModels();
    upd();
    if (after) after(p);
  }

  // PullView (§19.14) → progress state
  function applyPull(p, v) {
    if (!v) return;
    if (v.percent >= 0) p.pct = Math.max(0, Math.min(100, Math.round(v.percent)));
    else if (v.total) p.pct = Math.round(100 * (v.completed || 0) / v.total);
    p.text = v.total ? `${fmtSize(v.completed || 0)} of ${fmtSize(v.total)}` : (v.status || 'Downloading\u2026');
    if (v.state === 'done') { p.done = true; p.pct = 100; p.text = 'Downloaded'; }
    else if (v.state === 'failed' || v.state === 'cancelled') { p.done = true; p.error = v.error || (v.state === 'cancelled' ? 'Cancelled' : 'Download failed'); }
  }
  function onboardingCard() {
    const mi = modelsInfo();
    const card = h('div', { class: 'mind-card', role: 'group', 'aria-label': 'Set up Strom Mind' });
    card.appendChild(h('div', { class: 'mind-card-title' }, sv('i-sparkle'), h('span', { text: 'Set up Strom Mind' })));
    card.appendChild(h('p', { class: 'mind-card-text', text: 'Strom learns what your files are about — on this Mac. Local models make it smarter; nothing leaves your Mac unless you allow it per folder.' }));
    card.append(...ollamaControls(mi, ''));
    if (mi.starting || mi.stopping) watchOllama();
    if (st.models && mi.models.length) {
      const hw = tierLabel(mi.tier, mi.hw);
      card.appendChild(h('div', { class: 'mind-card-sub', text: 'Recommended for this Mac' + (hw ? ' (' + hw + ')' : '') }));
      const list = h('ul', { class: 'mind-models', 'aria-label': 'Recommended models' });
      for (const m of mi.models) {
        const pull = st.pulls.get(m.name);
        const li = h('li', { class: 'mind-model', 'data-model': m.name });
        const top = h('div', { class: 'mind-model-top' },
          h('span', { class: 'mind-model-name', text: m.name, title: m.name }),
          h('span', { class: 'mind-model-size', text: m.size ? fmtSize(m.size) : '' }));
        li.appendChild(top);
        li.appendChild(h('div', { class: 'mind-model-role', text: m.roles.map((r) => ROLE_LABEL[r] || r).join(' · ') }));
        if (m.installed || (pull && pull.done && !pull.error)) {
          li.appendChild(h('div', { class: 'mind-model-ok' }, sv('i-success'), h('span', { text: 'Installed' })));
        } else if (pull && !pull.done) {
          const bar = h('div', { class: 'mind-progress', role: 'progressbar', 'aria-label': 'Downloading ' + m.name, 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(pull.pct) }, h('span', { style: 'width:' + pull.pct + '%' }));
          li.append(bar, h('div', { class: 'mind-model-role mind-pull-text', text: pull.text }));
        } else {
          if (pull && pull.error) li.appendChild(h('div', { class: 'mind-model-err', text: pull.error }));
          const b = h('button', { type: 'button', class: 'mind-btn mind-pull', 'data-model': m.name, disabled: !mi.running, 'aria-label': 'Download ' + m.name + (m.size ? ' (' + fmtSize(m.size) + ')' : '') }, sv('i-cloud-down'), h('span', { text: 'Download' }));
          b.addEventListener('click', () => startPull(m.name));
          li.appendChild(b);
        }
        list.appendChild(li);
      }
      card.appendChild(list);
      const all = mi.models.filter((m) => !m.installed && !(st.pulls.get(m.name) && !st.pulls.get(m.name).error));
      if (all.length > 1 && mi.running) {
        const b = h('button', { type: 'button', class: 'mind-btn primary', id: 'mind-pull-all' }, 'Download All');
        b.addEventListener('click', () => { for (const m of all) startPull(m.name); });
        card.appendChild(b);
      }
    }
    const done = st.models && mi.models.length && mi.models.every((m) => m.installed);
    const actions = h('div', { class: 'mind-card-actions' });
    if (done) {
      const b = h('button', { type: 'button', class: 'mind-btn primary', id: 'mind-onboard-done' }, 'Start Using Models');
      b.addEventListener('click', () => finishOnboarding(false));
      actions.appendChild(b);
    }
    const lex = h('button', { type: 'button', class: 'mind-link', id: 'mind-use-lexical' }, 'Use without models');
    lex.addEventListener('click', () => finishOnboarding(true));
    actions.appendChild(lex);
    card.appendChild(actions);
    return card;
  }
  async function finishOnboarding(lexicalOnly) {
    st.onboarded = true;
    lsSet('onboarded', true);
    if (lexicalOnly) {
      // "Use without models" = the master switch "Use AI models" off (1.0.1): built-in engine only, no model requests
      try {
        const cur = await aiSettings();
        if (cur) { const next = clone(cur); next.useModels = false; await saveAI(next); }
      } catch (err) { console.warn('[mind] use models off', err); }
      toast('Strom Mind uses the built-in engine — you can add models later in Settings › Intelligence');
    } else toast('Strom Mind uses your local models', 'success');
    try { await API.reindex(); } catch (_) { /* ignore */ }
    renderSection();
  }
  document.addEventListener('strom:mind-pull', () => {
    if (needsOnboarding()) renderSection();
  });

  // ------------------------------------------------------------------ sidebar section "Meaning" (§19.5)
  let nodeSeq = 0;
  const nodeById = new Map();
  function navNode(key, label, icon, level, opts = {}) {
    const n = h('div', { class: 'nav-item mind-node' + (opts.cls ? ' ' + opts.cls : ''), role: 'treeitem', 'aria-level': String(level), id: 'mn' + (++nodeSeq), dataset: { mindKey: key } });
    n.style.setProperty('--mind-depth', String(level - 1));
    const tog = h('span', { class: 'mind-toggle', 'aria-hidden': 'true' });
    if (opts.expandable) { tog.appendChild(sv('i-chev-right')); n.setAttribute('aria-expanded', opts.expanded ? 'true' : 'false'); if (opts.expanded) n.classList.add('expanded'); }
    const ico = h('span', { class: 'tree-icon' }, sv(icon, icon.startsWith('ft-') ? 'fi' : 'i'));
    const lab = h('span', { class: 'nav-label', text: label });
    n.append(tog, ico, lab);
    if (opts.badge !== undefined) n.appendChild(h('span', { class: 'nav-badge', text: String(opts.badge), hidden: !opts.badge }));
    if (opts.pinned) n.appendChild(h('span', { class: 'nav-pin', title: 'Pinned' }, sv('i-pin')));
    if (opts.title) n.title = opts.title;
    return n;
  }
  function typeIcon(n) {
    if (n.kind === 'file') return 'ft-file';
    if (n.kind === 'cluster') return 'i-cluster';
    if (n.kind === 'group' || n.kind === 'folder') return 'ft-folder';
    return 'i-entity';
  }
  // where a group is (mindloc.js): a cloud or network group gets the storage mark as its icon and its cloud's name after
  // the label; an entity with files in a cloud gets the small mark ("3 of 12 files are in …"). Nothing on this Mac.
  let locLabels = [];
  const fromHtml = (html) => { const t = document.createElement('template'); t.innerHTML = html; return t.content.firstChild; };
  function decorateLoc(el, n) {
    const L = window.StromMindLoc;
    if (!L) return;
    const label = $('.nav-label', el);
    const sum = L.summary(n.places, n.count);
    const tips = [], says = [];
    if (n.kind === 'cluster' && !L.isLocal(n.location)) {
      const g = L.glyphKind(n.location);
      el.classList.add('mk-away', 'st-' + g);
      el.dataset.mindLoc = L.key(n.location);
      const ico = $('.tree-icon', el);
      if (ico) ico.innerHTML = L.iconHtml(n.location);
      if (label) label.after(fromHtml(L.labelHtml(n.location, locLabels)));
      tips.push(L.explain(n.location)); says.push(L.aria(n.location));
      if (sum && !sum.all) { tips.push(sum.text + '.'); says.push(sum.text); }   // files the user linked from elsewhere
    } else if (sum && n.kind !== 'file' && n.kind !== 'group') {
      if (label) label.after(fromHtml(L.markHtml(sum)));
      el.classList.add('has-away');
      tips.push(sum.text + '.'); says.push(sum.text);
    }
    if (!tips.length) return;
    el.title = (el.title ? el.title + '\n' : '') + tips.join(' ');
    el.setAttribute('aria-description', says.join(', '));
  }
  function renderNodes(nodes, level, out) {
    for (const n of nodes) {
      if (n.hidden && !st.showHidden) continue;
      nodeById.set(n.id, n);
      const kids = n.children.filter((c) => !c.hidden || st.showHidden);
      const expandable = kids.length > 0 || (n.hasChildren && !n.loaded);
      const expanded = expandable && st.expanded.has(n.id);
      if (expanded && !n.loaded) loadChildren(n);
      const title = [n.name, n.kind === 'cluster' ? 'cluster' : n.kind === 'file' ? tildify(n.path) : (TYPE_LABEL[n.type] || n.type || 'entity'),
        n.count != null ? num(n.count) + ' ' + plural(n.count, 'file') : '', n.virtual ? 'also appears elsewhere' : '', n.pinned ? 'pinned' : '', n.hidden ? 'hidden' : ''].filter(Boolean).join(' — ');
      const el = navNode('node:' + n.id, n.name, typeIcon(n), level, {
        expandable, expanded, pinned: n.pinned, title,
        badge: n.count != null && n.kind !== 'file' ? n.count : undefined,
        cls: (n.virtual ? 'virtual' : '') + (n.hidden ? ' is-hidden' : '') + ' mk-' + n.kind
      });
      el.dataset.mindId = n.id;
      el.dataset.mindKind = n.kind;
      decorateLoc(el, n);
      if (n.path) el.dataset.mindPath = n.path;
      out.push(el);
      if (expandable) {
        const g = h('div', { class: 'mind-group', role: 'group', hidden: !expanded });
        const sub = [];
        renderNodes(kids, level + 1, sub);
        g.append(...sub);
        if (!n.loaded) g.appendChild(h('div', { class: 'mind-empty', text: 'Loading\u2026' }));
        out.push(g);
      }
    }
  }
  function sectionStatusNode() {
    const ix = indexing();
    const s = st.status || {};
    const line = h('div', { class: 'mind-status', id: 'mind-status', 'aria-live': 'off' });
    if (!ix) return line;
    let text = '';
    if (ix.paused) text = 'Paused';
    else if (ix.busy) text = ix.files ? `Understanding ${num(Math.min(ix.done, ix.files))} of ${num(ix.files)} files…` : 'Reading your folders…';
    else if (s.files) text = `${num(s.files)} ${plural(s.files, 'file')} · ${num(s.entities || 0)} ${plural(s.entities || 0, 'entity', 'entities')}`;
    line.textContent = text;
    if (ix.busy && ix.files) {
      const pct = Math.round(100 * Math.min(ix.done, ix.files) / ix.files);
      line.appendChild(h('span', { class: 'mind-progress thin', 'aria-hidden': 'true' }, h('span', { style: 'width:' + pct + '%' })));
    }
    return line;
  }
  function renderSectionStatus() {
    const cur = $('#mind-status');
    if (cur) cur.replaceWith(sectionStatusNode());
  }
  // called by app.js (renderUserSections) → [header, body]
  function navSection() {
    if (st.avail !== true) return [];
    nodeById.clear();
    const head = h('button', { class: 'nav-section', type: 'button', tabindex: '-1', dataset: { section: 'mind' } }, h('span', { text: 'Meaning' }), sv('i-chev-right'));
    const body = h('div', { class: 'nav-section-body mind-section', dataset: { section: 'mind' } });
    if (needsOnboarding()) body.appendChild(onboardingCard());
    const inbox = navNode('inbox', 'Inbox', 'i-inbox', 1, { badge: st.proposals.length, title: 'Proposals from Strom Mind' });
    body.appendChild(inbox);
    const C = window.StromChat;
    if (C && C.available && C.available()) body.appendChild(navNode('chat', 'Chat', 'i-chat', 1, { title: 'Chat with your files (⌥⌘J)' }));   // §20.5
    // multi-parent nodes (the same entity under a cluster and under its type group, …) are drawn in italics
    const seen = new Map();
    const count = (ns) => { for (const n of ns) { if (n.kind !== 'group') seen.set(n.id, (seen.get(n.id) || 0) + 1); count(n.children); } };
    count(st.tree);
    const mark = (ns) => { for (const n of ns) { if (seen.get(n.id) > 1) n.virtual = true; mark(n.children); } };
    mark(st.tree);
    locLabels = window.StromMindLoc ? StromMindLoc.labelsOf(st.tree) : [];
    const nodes = [];
    renderNodes(st.tree, 1, nodes);
    body.append(...nodes);
    if (!st.tree.length) body.appendChild(h('div', { class: 'mind-empty', text: st.treeErr ? 'Couldn’t load the meaning tree: ' + st.treeErr : (indexing() && indexing().busy ? 'Building the meaning tree…' : 'No topics yet — Strom learns as you work.') }));
    body.appendChild(sectionStatusNode());
    return [head, body];
  }
  function renderSection() { if (has('renderMindSection')) S().renderMindSection(); renderBadge(); }

  const loadingKids = new Set();
  async function loadChildren(n) {
    if (loadingKids.has(n.id)) return;
    loadingKids.add(n.id);
    try {
      const kids = treeOf(await API.tree(n.id));
      n.children = kids;
    } catch (_) { n.children = []; }
    n.loaded = true;
    loadingKids.delete(n.id);
    renderSection();
  }
  function nodeOf(el) { return el && el.dataset.mindId ? nodeById.get(el.dataset.mindId) : null; }
  function setExpanded(el, on) {
    const n = nodeOf(el);
    if (!n || el.getAttribute('aria-expanded') === null) return;
    el.setAttribute('aria-expanded', on ? 'true' : 'false');
    el.classList.toggle('expanded', on);
    const g = el.nextElementSibling;
    if (g && g.classList.contains('mind-group')) g.hidden = !on;
    if (on) st.expanded.add(n.id); else st.expanded.delete(n.id);
    saveExpanded();
    if (on && !n.loaded) loadChildren(n);
  }
  function navActivate(el, e) {
    const key = el.dataset.mindKey;
    if (key === 'inbox') { openInbox(); return; }
    if (key === 'chat') { if (window.StromChat) window.StromChat.command('open', { focus: true }); return; }
    const n = nodeOf(el);
    if (!n) return;
    if ((n.kind === 'group' || (e && e.target && e.target.closest('.mind-toggle'))) && el.getAttribute('aria-expanded') !== null) { setExpanded(el, el.getAttribute('aria-expanded') !== 'true'); return; }
    if (n.kind === 'group') return;
    openNode(n);
  }
  function openNode(n, opts) {
    if (n.kind === 'file') { revealFile(n.path, true); return; }
    if (n.kind === 'cluster') openCluster(n.id, n.name, opts);
    else openEntity(n, opts);
  }
  // returns true when handled (app.js tree keyboard)
  function navKey(el, e) {
    const exp = el.getAttribute('aria-expanded');
    if (e.key === 'ArrowRight' && exp !== null) {
      if (exp !== 'true') setExpanded(el, true);
      else { const g = el.nextElementSibling; const f = g && g.querySelector('.mind-node'); if (f) focusNav(f); }
      return true;
    }
    if (e.key === 'ArrowLeft') {
      if (exp === 'true') { setExpanded(el, false); return true; }
      const g = el.parentElement;
      if (g && g.classList.contains('mind-group')) { focusNav(g.previousElementSibling); return true; }
      return true;
    }
    if (e.key === 'Enter') { const n = nodeOf(el); if (n && n.kind === 'group') { setExpanded(el, el.getAttribute('aria-expanded') !== 'true'); return true; } navActivate(el, null); return true; }
    if (e.key === 'F2') { const n = nodeOf(el); if (n && n.kind !== 'file') renameNode(n); return true; }
    return false;
  }
  function focusNav(el) {
    if (!el) return;
    const nav = $('#nav');
    $$('.focused', nav).forEach((x) => { x.classList.remove('focused'); x.removeAttribute('aria-selected'); });
    el.classList.add('focused');
    el.setAttribute('aria-selected', 'true');
    nav.setAttribute('aria-activedescendant', el.id);
    el.scrollIntoView({ block: 'nearest' });
  }
  function navMenu(el, x, y) {
    if (!has('menu')) return;
    if (el.dataset.mindKey === 'inbox') {
      S().menu([{ action: 'inbox', label: 'Open Inbox', icon: 'i-inbox' }].concat(!modelsOn() ? [] : [{ action: 'garden', label: 'Run Gardener Now', icon: 'i-mind' }]), x, y, (it) => (it.action === 'inbox' ? openInbox() : runGardener()));
      return;
    }
    if (el.dataset.mindKey === 'chat') {
      S().menu([{ action: 'open', label: 'Open Chat', icon: 'i-chat', key: '⌥⌘J' }, { action: 'new', label: 'New Chat', icon: 'i-plus' }, { action: 'history', label: 'Chat History', icon: 'i-history' }], x, y, (it) => { if (window.StromChat) window.StromChat.command(it.action === 'open' ? 'open' : it.action, { focus: true }); });
      return;
    }
    const n = nodeOf(el);
    if (!n) return;
    const items = [];
    if (n.kind === 'group') {
      S().menu([{ action: 'show-hidden', label: st.showHidden ? 'Don\u2019t Show Hidden Topics' : 'Show Hidden Topics', icon: 'i-eye' }], x, y, async () => { st.showHidden = !st.showHidden; await loadTree(); renderSection(); });
      return;
    }
    if (n.kind === 'file') {
      items.push({ action: 'reveal', label: 'Show on Disk', icon: 'i-folder-line' }, { action: 'related', label: 'Show Related', icon: 'i-mind' },
        window.StromMeaning ? { action: 'similar', label: 'Find Similar', icon: 'i-search' } : null);
    } else {
      items.push({ action: 'open', label: 'Open', icon: n.kind === 'cluster' ? 'i-cluster' : 'i-entity' },
        { action: 'open-tab', label: 'Open in new tab', icon: 'i-tab' },
        !modelsOn() ? null : { action: 'pack', label: 'Make Context Pack…', icon: 'i-pack' },
        ...(window.StromOrganize ? [{ sep: true }, ...StromOrganize.topicItems(n)] : []),   // §22 Collect, Finder tag, Smart Folder
        { sep: true },
        { action: 'pin', label: n.pinned ? 'Unpin' : 'Pin (keep as it is)', icon: n.pinned ? 'i-unpin' : 'i-pin' });
      if (n.kind === 'cluster' || n.kind === 'entity') items.push({ action: 'rename', label: 'Rename…', icon: 'i-rename', key: 'F2' });
      items.push({ action: 'hide', label: n.hidden ? 'Show' : 'Hide', icon: 'i-eye' });
    }
    items.push({ sep: true }, { action: 'show-hidden', label: st.showHidden ? 'Don’t Show Hidden Topics' : 'Show Hidden Topics', icon: 'i-eye' });
    S().menu(items.filter(Boolean), x, y, async (it) => {
      try {
        if (it.action === 'reveal') revealFile(n.path, true);
        else if (it.action === 'related') { await revealFile(n.path, false); toggleRelated(true); }
        else if (it.action === 'similar') window.StromMeaning.findSimilar([{ path: n.path, name: n.name, isDir: false }]);
        else if (it.action === 'open') openNode(n);
        else if (it.action === 'open-tab') { if (has('newTab')) S().newTab(null, true); setTimeout(() => openNode(n), 200); }
        else if (it.action === 'pack') openPack({ source: n.kind === 'cluster' ? { cluster: n.id, name: n.name } : { entity: entityRef(n), name: n.name } });
        else if (/^org-/.test(it.action) && window.StromOrganize) StromOrganize.topicCommand(it.action, n, n.kind === 'entity' ? entityRef(n) : '');
        else if (it.action === 'pin') { await API.pin(Object.assign(n.kind === 'cluster' ? { cluster: n.id } : { entity: n.id }, { pinned: !n.pinned })); toast(n.pinned ? `Unpinned ${quote(n.name)}` : `Pinned ${quote(n.name)} — Strom won’t reorganize it`); await loadTree(); renderSection(); }
        else if (it.action === 'rename') renameNode(n);
        else if (it.action === 'hide') { await API.hide(n.id, !n.hidden); await loadTree(); renderSection(); toast(n.hidden ? `${quote(n.name)} is shown again` : `Hid ${quote(n.name)}`); }
        else if (it.action === 'show-hidden') { st.showHidden = !st.showHidden; await loadTree(); renderSection(); }
      } catch (err) { toast(notAvail(err) ? 'This isn’t available yet' : errText(err), 'error'); }
    });
  }
  function renameNode(n) {
    const kit = K();
    if (!kit) return;
    const ctx = kit.openModal({ name: 'mind-rename', title: n.kind === 'cluster' ? 'Rename Cluster' : 'Rename Entity', icon: 'rename', size: 'sm' });
    if (!ctx) return;
    const input = h('input', { type: 'text', id: 'mind-rename-input', class: 'tl-input', value: n.name, spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    ctx.body.appendChild(kit.field('Name', input));
    ctx.body.appendChild(h('p', { class: 'tl-hint', text: 'Your name sticks: Strom won’t relabel it when it reclusters.' }));
    const go = async () => {
      const v = input.value.trim();
      if (!v || v === n.name) { ctx.close(); return; }
      try { await API.rename(n.id, v); ctx.close(); await loadTree(); renderSection(); toast(`Renamed to ${quote(v)}`, 'success'); }
      catch (err) { toast(errText(err), 'error'); }
    };
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); go(); } });
    ctx.foot.append(kit.btn('Cancel', { onClick: () => ctx.close() }), kit.btn('Rename', { primary: true, id: 'mind-rename-ok', onClick: go }));
    kit.focusFirst(ctx.el);
  }

  // ------------------------------------------------------------------ virtual folders: entity pages, clusters, Ask (§19.5)
  const entityRef = (n) => (n && (n.type ? n.name : n.name)) || '';
  function entitySpec(ref) {
    const name = typeof ref === 'string' ? ref : ref.name;
    const id = typeof ref === 'object' && ref.id && !String(ref.id).startsWith('entity:' + name) ? ref.id : '';
    return {
      key: 'entity:' + name, kind: 'entity', name, icon: 'ft-tag', empty: 'No files are about this yet.',
      crumb: name, entityName: name, info: null,
      doctype: '',
      load: async function () {
        const d = await API.entity(Object.assign(id ? { id } : { name }, this.doctype ? { doctype: this.doctype } : {}));
        this.info = d && (d.entity || d.node) ? (d.entity || d.node) : (d || null);
        const L = (d && d.listing) || d || {};
        this.groups = arr(L.groups);
        if (!this.doctype || !this.doctypes) this.doctypes = arr(L.doctypes);
        this.related = arr(d && d.related);
        this.conn = (d && d.conn) || null;   // §19.20 person, thread or meeting (connections.js)
        this.places = arr(L.places);          // the listed files per location (mindloc.js)
        const t = this.info && (this.info.type || this.info.entityType);
        this.crumb = name + (t ? ' · ' + (TYPE_LABEL[t] || t) : '') + (this.doctype ? ' · ' + this.doctype : '');
        return { entries: entriesOf(d), truncated: !!(d && d.truncated) };
      }
    };
  }
  function clusterSpec(id, label) {
    return {
      key: 'cluster:' + id, kind: 'cluster', name: label || 'Cluster', icon: 'ft-smart', empty: 'This cluster is empty.', crumb: (label || 'Cluster') + ' · cluster', clusterId: id,
      doctype: '',
      load: async function () {
        const d = await API.list(Object.assign({ id }, this.doctype ? { doctype: this.doctype } : {}));
        this.location = (d && d.location) || null;   // where the group's files are (mindloc.js)
        this.places = arr(d && d.places);
        const away = window.StromMindLoc && !StromMindLoc.isLocal(this.location) ? ' · ' + StromMindLoc.shortLabel(this.location) : '';
        if (d && d.title) { this.name = d.title; this.crumb = this.name + ' · cluster' + away + (this.doctype ? ' · ' + this.doctype : ''); }
        this.groups = arr(d && d.groups);
        if (!this.doctype || !this.doctypes) this.doctypes = arr(d && d.doctypes);
        return { entries: entriesOf(d), truncated: !!(d && d.truncated) };
      }
    };
  }
  function askSpec(q) {
    return {
      key: 'ask:' + q, kind: 'ask', name: 'Ask: ' + q, icon: 'ft-search', q, empty: 'Nothing matches this question.', crumb: 'Answers for ' + quote(q), query: null, engine: '',
      load: async function () {
        const d = await API.ask(q);
        this.query = (d && (d.query || d.filter)) || null;
        this.engine = d && d.converter === 'model' ? 'the model' : d && d.converter === 'keyword' ? 'keywords' : ((d && (d.engine || d.provider)) || '');
        this.answer = (d && (d.answer || d.summary)) || '';
        return { entries: entriesOf(d), truncated: !!(d && d.truncated) };
      }
    };
  }
  function openEntity(ref, opts) { if (has('showVirtual')) return S().showVirtual(entitySpec(ref), opts || {}); return null; }
  function openCluster(id, label, opts) { if (has('showVirtual')) return S().showVirtual(clusterSpec(id, label), opts || {}); return null; }
  async function ask(q) {
    q = String(q || '').trim();
    if (!q) return false;
    if (!available()) { toast('Ask needs Strom Mind', 'error'); return false; }
    return has('showVirtual') ? S().showVirtual(askSpec(q), { keepInput: true }) : false;
  }
  // tab history / restored tabs: 'mind:<kind>:<arg>'
  function restore(q) {
    if (/^mind:sources:/.test(q || '') && window.StromChat && window.StromChat.restore) { window.StromChat.restore(q); return; }   // §20.5
    if (/^mind:(meaning|similar):/.test(q || '') && window.StromMeaning) { window.StromMeaning.restore(q); return; }   // E1, E2 (meaning.js)
    const m = /^mind:(entity|cluster|ask):([\s\S]+)$/.exec(q || '');
    if (!m) return;
    const run = () => (m[1] === 'entity' ? openEntity(m[2]) : m[1] === 'cluster' ? openCluster(m[2]) : (has('virtual') && S().virtual() && S().virtual().key === 'ask:' + m[2] ? null : S().showVirtual(askSpec(m[2]), {})));
    if (st.avail === null) { loadStatus().then(() => { if (st.avail) run(); }); return; }
    if (st.avail) run();
  }
  async function revealFile(path, newTab) {
    if (!path) return false;
    if (newTab && has('newTab')) { S().newTab(dirname(path), true); await new Promise((r) => setTimeout(r, 250)); }
    if (has('reveal')) return S().reveal(path);
    return false;
  }

  // the bar above the list for entity pages (timeline by month + doctype chips) and Ask results (interpreted query)
  let barFilter = { month: '', doctype: '', place: '' };
  let monthPaths = new Map();
  let barPlaces = [];
  let barKey = '';
  function removeBar() { $$('.mind-bar').forEach((b) => b.remove()); }
  function renderBar(spec) {
    removeBar();
    if (!spec || !['entity', 'ask', 'cluster', 'meaning', 'similar'].includes(spec.kind)) { barKey = ''; return; }
    if (barKey !== spec.key) { barKey = spec.key; barFilter = { month: '', doctype: '', place: '' }; }
    const ML = window.StromMindLoc;
    barPlaces = arr(spec.places);
    if (barFilter.place && !(ML && ML.filterFor(barPlaces, barFilter.place))) barFilter.place = '';   // that location is no longer listed
    const pane = $('.pane.active') || $('.pane');
    const list = pane && $('.file-list', pane);
    if (!list) return;
    const entries = has('virtualEntries') ? S().virtualEntries() : null;
    const all = entries || (spec._entries || []);
    const bar = h('div', { class: 'mind-bar', role: 'toolbar', 'aria-label': spec.kind === 'entity' ? 'Entity page' : spec.kind === 'ask' ? 'Ask' : spec.kind === 'meaning' ? 'Search by meaning' : spec.kind === 'similar' ? 'Similar files' : 'Cluster' });
    const lead = h('div', { class: 'mind-bar-lead' });
    if (spec.kind === 'entity') {
      const t = spec.info && (spec.info.type || spec.info.entityType);
      lead.append(sv('i-entity'), h('strong', { text: spec.name }), t ? h('span', { class: 'mind-chip static', text: TYPE_LABEL[t] || t }) : null);
      const al = spec.info && arr(spec.info.aliases);
      if (al.length && !spec.conn) lead.appendChild(h('span', { class: 'mind-bar-dim', text: 'also ' + al.slice(0, 3).join(', ') }));
      // an entity is a concept, not a place: one page, and a mark when some of its files are in a cloud
      const sum = ML && ML.summary(spec.places && spec.places.length ? spec.places : (spec.info && spec.info.places), null);
      if (sum) { const c = fromHtml(ML.chipHtml(sum.kind, sum.text, sum.text + '. Use “Where” to show only one location.')); c.id = 'mind-bar-away'; c.setAttribute('role', 'note'); lead.appendChild(c); }
    } else if (spec.kind === 'similar') {   // E2 (meaning.js)
      lead.append(sv('i-mind'), h('span', { class: 'mind-bar-dim', text: 'Similar to' }), h('strong', { text: basename(spec.path) }),
        h('span', { class: 'mind-bar-dim', text: '· similar words, shared people, projects and topics, the same cluster' }));
    } else if (spec.kind === 'ask' || spec.kind === 'meaning') {
      lead.append(sv('i-sparkle'), h('span', { class: 'mind-bar-dim', text: spec.engine ? 'Understood by ' + spec.engine + ':' : 'Understood as:' }));
      const qy = spec.query || {};
      const chips = [];
      for (const e of arr(qy.entities)) chips.push(typeof e === 'string' ? e : (e.name || ''));
      for (const d of arr(qy.doctypes)) chips.push(d);
      if (qy.dateFrom || qy.from || qy.dateTo || qy.to || (qy.date && (qy.date.from || qy.date.to))) {
        const f = qy.dateFrom || qy.from || (qy.date && qy.date.from) || '', to = qy.dateTo || qy.to || (qy.date && qy.date.to) || '';
        chips.push((f || '…') + ' – ' + (to || '…'));
      }
      if (qy.text) chips.push(quote(qy.text));
      if (!chips.length) chips.push(quote(spec.q));
      for (const c of chips.filter(Boolean)) lead.appendChild(h('span', { class: 'mind-chip static', text: c }));
    } else {
      const away = ML && !ML.isLocal(spec.location);
      lead.append(away ? fromHtml(ML.iconHtml(spec.location)) : sv('i-cluster'), h('strong', { text: spec.name }), h('span', { class: 'mind-chip static', text: 'Cluster' }));
      if (away) {   // a cloud group: named, with the storage mark; its files are all there
        lead.firstChild.classList.add('st-' + ML.glyphKind(spec.location));
        const l = ML.norm(spec.location);
        const c = fromHtml(ML.chipHtml(ML.glyphKind(l), l.label || ML.shortLabel(l), ML.explain(l)));
        c.id = 'mind-bar-loc'; c.setAttribute('role', 'note'); c.setAttribute('aria-label', ML.aria(l));
        lead.appendChild(c);
      }
    }
    bar.appendChild(lead);
    if (spec.note && (spec.kind === 'meaning' || spec.kind === 'similar')) bar.appendChild(h('span', { class: 'mind-bar-note', role: 'status', text: spec.note }));   // word index being rebuilt (M3)
    if (spec.kind === 'entity' && spec.conn && window.StromConnections) window.StromConnections.barExtra(spec, bar);   // §19.20
    if (spec.kind === 'entity' || spec.kind === 'cluster') {
      // timeline grouping by month (newest first) — click a month to show only it
      const months = new Map();
      const docs = new Map();
      monthPaths = new Map();
      const have = new Set(all.map((e) => e.path));
      if (arr(spec.groups).length) {
        for (const g of spec.groups) {
          const ps = arr(g.paths).filter((p) => have.has(p));
          if (!ps.length || !/^\d{4}-\d{2}$/.test(g.key || '')) continue;
          months.set(g.key, ps.length); monthPaths.set(g.key, new Set(ps));
        }
      } else {
        for (const e of all) if (e.mtime) { const k = monthKey(e.mtime); months.set(k, (months.get(k) || 0) + 1); }
      }
      for (const d of arr(spec.doctypes)) if (d && d.name) docs.set(d.name, d.count || 0);
      if (!docs.size) for (const e of all) if (e.doctype) docs.set(e.doctype, (docs.get(e.doctype) || 0) + 1);
      const tl = h('div', { class: 'mind-timeline', role: 'group', 'aria-label': 'Timeline by month' });
      const mk = [...months.keys()].sort().reverse().slice(0, 18);
      const max = Math.max(1, ...months.values());
      for (const k of mk) {
        const c = months.get(k);
        const b = h('button', { type: 'button', class: 'mind-month' + (barFilter.month === k ? ' on' : ''), 'aria-pressed': barFilter.month === k ? 'true' : 'false', title: `${monthLabel(k)}: ${c} ${plural(c, 'file')}`, 'data-month': k },
          h('span', { class: 'mind-month-bar', style: 'height:' + Math.max(3, Math.round(18 * c / max)) + 'px', 'aria-hidden': 'true' }), h('span', { class: 'mind-month-lbl', text: monthLabel(k) }));
        b.addEventListener('click', () => { barFilter.month = barFilter.month === k ? '' : k; applyBarFilter(); renderBar(spec); });
        tl.appendChild(b);
      }
      if (mk.length > 1) bar.appendChild(tl);
      if (docs.size) {
        const dg = h('div', { class: 'mind-doctypes', role: 'group', 'aria-label': 'Filter by document type' });
        for (const [d, c] of [...docs.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8)) {
          const on = (spec.doctype || '') === d;
          const b = h('button', { type: 'button', class: 'mind-chip' + (on ? ' on' : ''), 'aria-pressed': on ? 'true' : 'false', 'data-doctype': d, text: `${d} (${c})` });
          b.addEventListener('click', () => {   // doctype filter is applied by the server (?doctype=)
            spec.doctype = on ? '' : d;
            barFilter.month = ''; applyBarFilter();
            if (has('showVirtual')) S().showVirtual(spec, { history: false });
          });
          dg.appendChild(b);
        }
        bar.appendChild(dg);
      }
      // "Where": show only the files on this Mac, or only those of one cloud (mindloc.js)
      const choices = ML ? ML.filterChoices(barPlaces) : [];
      if (choices.length) {
        const wg = h('div', { class: 'mind-where', role: 'group', 'aria-label': 'Filter by where the files are' });
        wg.appendChild(h('span', { class: 'mind-bar-dim', text: 'Where:' }));
        for (const c of choices) {
          const on = barFilter.place === c.id;
          const b = h('button', { type: 'button', class: 'mind-chip mind-where-chip' + (on ? ' on' : '') + (c.kind ? ' st-' + c.kind : ''), 'aria-pressed': on ? 'true' : 'false', 'data-where': c.id, title: c.title });
          if (c.kind) b.appendChild(fromHtml(`<svg class="st-glyph" aria-hidden="true" focusable="false"><use href="#st-${c.kind}"/></svg>`));
          b.appendChild(h('span', { text: c.id ? `${c.text} (${c.count})` : c.text }));
          b.addEventListener('click', () => { barFilter.place = c.id; applyBarFilter(); renderBar(spec); });
          wg.appendChild(b);
        }
        bar.appendChild(wg);
      }
    }
    const packBtn = h('button', { type: 'button', class: 'mind-btn', id: 'mind-bar-pack', title: 'Make a context pack for an LLM from these files' }, sv('i-pack'), h('span', { text: 'Context Pack' }));
    packBtn.addEventListener('click', () => openPack({ source: spec.kind === 'entity' ? { entity: spec.entityName, name: spec.name } : spec.kind === 'cluster' ? { cluster: spec.clusterId, name: spec.name } : { ask: spec.q, name: spec.q, paths: all.map((e) => e.path) } }));
    const end = h('div', { class: 'mind-bar-end' });
    if (window.StromOrganize) {   // §22: Collect what is shown, the topic as a Finder tag, the view as a Smart Folder
      const ob = (id, icon, label, title, cmd) => { const b = h('button', { type: 'button', class: 'mind-btn', id, title }, sv(icon), h('span', { text: label })); b.addEventListener('click', () => StromOrganize.command(cmd)); return b; };
      end.appendChild(ob('mind-bar-collect', 'i-folder-line', 'Collect', 'Collect these files into a folder (copies, moved or aliases)', 'organize-collect'));
      if (spec.kind === 'entity' || spec.kind === 'cluster') end.appendChild(ob('mind-bar-tag', 'i-tag', 'Tag', 'Write this topic as a Finder tag onto its files', 'organize-tag'));
      if (StromOrganize.meaningSmart && StromOrganize.meaningSmart(spec)) end.appendChild(ob('mind-bar-smart', 'i-smart', 'Save', 'Save as a Smart Folder that always shows the current files', 'organize-save-smart'));   // only views that have a saved form (not Find Similar)
    }
    if (modelsOn() && spec.kind !== 'meaning' && spec.kind !== 'similar') end.appendChild(packBtn);
    if (end.childNodes.length) bar.appendChild(end);
    pane.insertBefore(bar, $('.qf-bar', pane) || list);
  }
  function applyBarFilter() {
    if (!has('setVirtualFilter')) return;
    const { month, place } = barFilter;
    const set = month && monthPaths.get(month);
    const byMonth = month ? (e) => (set ? set.has(e.path) : (e.mtime && monthKey(e.mtime) === month)) : null;
    const byPlace = place && window.StromMindLoc ? StromMindLoc.filterFor(barPlaces, place) : null;
    S().setVirtualFilter(byMonth && byPlace ? (e) => byMonth(e) && byPlace(e) : (byMonth || byPlace));
  }
  document.addEventListener('strom:view', (e) => {
    const v = e.detail && e.detail.virtual;
    if (!v) { if (barKey) { barKey = ''; } removeBar(); return; }
    const pane = $('.pane.active');
    const existing = pane && $('.mind-bar', pane);
    if (existing && existing.dataset.key === v.key && existing.dataset.n === String((has('entries') ? S().entries() : []).length)) return;
    renderBar(v);
    const b = $('.mind-bar');
    if (b) { b.dataset.key = v.key; b.dataset.n = String((has('entries') ? S().entries() : []).length); }
  });

  // ------------------------------------------------------------------ Related panel (⌥⌘R, §19.5)
  const REL_GROUPS = [
    ['contexts', 'Contexts'], ['versions', 'Versions'], ['derived', 'Derived'], ['co_used', 'Used together'], ['similar', 'Similar']
  ];
  let relSeq = 0, relTimer = 0, relPath = '', relSig = '';
  function relPanel() { return $('#related'); }
  function toggleRelated(on) {
    const p = relPanel();
    if (!p) return;
    const show = on === undefined ? p.hidden : !!on;
    st.related = show;
    lsSet('related', show);
    if (show && window.StromChat && window.StromChat.isOpen()) window.StromChat.toggle(false, { quiet: true });   // one right-hand panel at a time
    p.hidden = !show;
    $('#main') && $('#main').classList.toggle('with-related', show);
    if (show) { relPath = ''; updateRelated(true); }
    if (has('announce')) announce(show ? 'Related panel shown' : 'Related panel hidden');
    window.dispatchEvent(new Event('resize'));
  }
  function relHeader(title, sub) {
    const close = h('button', { type: 'button', class: 'mind-icon-btn', id: 'related-close', 'aria-label': 'Close Related panel', title: 'Close (⌥⌘R)' }, sv('i-close'));
    close.addEventListener('click', () => toggleRelated(false));
    return h('div', { class: 'rel-head' }, h('div', { class: 'rel-title' }, sv('i-mind'), h('h2', { id: 'related-title', text: title })), close, sub ? h('div', { class: 'rel-sub', text: sub }) : null);
  }
  function normRelated(d) {
    const groups = {};
    const src = (d && (d.groups || d.related)) || d || {};
    const alias = { contexts: ['contexts', 'context', 'entities', 'clusters', 'about'], versions: ['versions', 'version_of'], derived: ['derived', 'derived_from'], co_used: ['co_used', 'coUsed', 'cooccurring'], similar: ['similar'] };
    if (Array.isArray(src)) {
      for (const g of src) { const k = Object.keys(alias).find((a) => alias[a].includes(g.kind || g.id)) || g.kind || g.id; groups[k] = arr(g.items); }
    } else {
      for (const k of Object.keys(alias)) { for (const a of alias[k]) if (Array.isArray(src[a])) groups[k] = (groups[k] || []).concat(src[a]); }
    }
    return groups;
  }
  function relItem(x, group) {
    const isCtx = group === 'contexts';
    const kind = x.kind || (x.path ? 'file' : 'entity');
    const name = x.label || x.name || basename(x.path || '') || x.id;
    const why = whyText(x);
    const wid = 'rw' + (++relSeq);
    const li = h('li', { class: 'rel-item', 'data-kind': kind });
    const main = h('button', { type: 'button', class: 'rel-open', title: x.path ? tildify(x.path) : name, 'data-path': x.path || '' },
      h('span', { class: 'rel-ico' }, sv(kind === 'cluster' ? 'i-cluster' : isCtx || kind === 'entity' ? 'i-entity' : 'ft-file', kind === 'file' || (!isCtx && kind !== 'entity' && kind !== 'cluster') ? 'fi' : 'i')),
      h('span', { class: 'rel-name', text: name }),
      x.path ? h('span', { class: 'rel-path', text: tildify(dirname(x.path)) }) : (x.type ? h('span', { class: 'rel-path', text: TYPE_LABEL[x.type] || x.type }) : null));
    main.addEventListener('click', () => {
      if (kind === 'cluster') openCluster(x.id, name);
      else if (isCtx || kind === 'entity') openEntity({ id: x.id, name, type: x.type });
      else if (x.path && has('reveal')) S().reveal(x.path);
    });
    li.appendChild(main);
    if (why) {
      const wb = h('button', { type: 'button', class: 'rel-why-btn', 'aria-expanded': 'false', 'aria-controls': wid, title: 'Why?', 'aria-label': 'Why is ' + name + ' related?' }, 'Why?');
      const wt = h('div', { class: 'rel-why', id: wid, hidden: true, text: why });
      wb.addEventListener('click', () => { const on = wt.hidden; wt.hidden = !on; wb.setAttribute('aria-expanded', on ? 'true' : 'false'); });
      li.append(wb, wt);
    }
    return li;
  }
  async function updateRelated(force) {
    const p = relPanel();
    if (!p || p.hidden) return;
    const sel = has('selection') ? S().selection() : [];
    const one = sel.length === 1 ? sel[0] : null;
    const path = one ? one.path : '';
    if (!force && path === relPath) return;
    const samePath = path === relPath;
    relPath = path;
    const seq = ++relSeq;
    if (!available()) { p.textContent = ''; p.append(relHeader('Related'), h('div', { class: 'rel-empty', text: st.avail === false ? 'Strom Mind isn’t available.' : 'Strom Mind is starting…' })); return; }
    if (!one) {
      p.textContent = '';
      p.append(relHeader('Related'), h('div', { class: 'rel-empty', text: sel.length > 1 ? 'Select one item to see what it relates to.' : 'Select a file to see its contexts, versions and similar files.' }));
      return;
    }
    if (!(force === 'graph' && samePath) && !p.querySelector('.rel-loading')) { p.textContent = ''; p.append(relHeader(one.name), h('div', { class: 'rel-loading tl-loading', role: 'status' }, h('span', { class: 'tl-spin', 'aria-hidden': 'true' }), h('span', { text: 'Loading…' }))); }
    let d, node = null;
    try { [d, node] = await Promise.all([API.related(path), API.node({ path }).catch(() => null)]); }
    catch (err) {
      if (seq !== relSeq) return;
      p.textContent = '';
      p.append(relHeader(one.name), h('div', { class: 'rel-empty', text: err && err.status === 404 && !notAvail(err) ? 'Strom Mind doesn’t know this item yet.' : notAvail(err) ? 'Related items aren’t available.' : errText(err) }));
      return;
    }
    if (seq !== relSeq) return;
    const sig = path + '|' + JSON.stringify(d) + '|' + JSON.stringify(node && node.why);
    if (!force && sig === relSig && p.querySelector('.rel-head')) return;
    if (force === 'graph' && sig === relSig && p.querySelector('.rel-head')) return;
    relSig = sig;
    const groups = normRelated(d);
    const info = (node && (node.node || node)) || {};
    p.textContent = '';
    p.appendChild(relHeader(one.name, info.summary || (d && d.summary) || ''));
    const why = whyText(node && (node.why || node.explanation)) || whyText(d && d.why);
    if (why) p.appendChild(h('div', { class: 'rel-here' }, h('div', { class: 'rel-here-h', text: 'Why is this here?' }), h('p', { id: 'related-why', text: why })));
    let total = 0;
    for (const [k, label] of REL_GROUPS) {
      const items = arr(groups[k]).slice(0, 12);
      if (!items.length) continue;
      total += items.length;
      const gid = 'relg-' + k;
      p.appendChild(h('section', { class: 'rel-group', 'data-group': k, 'aria-labelledby': gid },
        h('h3', { id: gid, text: label }),
        h('ul', { class: 'rel-list' }, items.map((x) => relItem(x, k)))));
    }
    if (!total) p.appendChild(h('div', { class: 'rel-empty', text: 'Nothing related yet.' }));
  }
  document.addEventListener('strom:selection', () => {
    const p = relPanel();
    if (!p || p.hidden) return;
    clearTimeout(relTimer);
    relTimer = setTimeout(() => updateRelated(false), 140);
  });

  // ------------------------------------------------------------------ Why dialog (mind-why)
  async function openWhy(entries) {
    const kit = K();
    const e = (entries && entries[0]) || (has('selection') ? S().selection()[0] : null);
    if (!kit || !e) { toast('Select an item first'); return; }
    const ctx = kit.openModal({ name: 'mind-why', title: 'Why Is ' + quote(e.name) + ' Here?', icon: 'why', size: 'md' });
    if (!ctx) return;
    ctx.body.appendChild(kit.spinner('Asking Strom Mind\u2026'));
    ctx.foot.appendChild(kit.btn('Done', { primary: true, onClick: () => ctx.close() }));
    kit.focusFirst(ctx.el);
    let d;
    try {
      d = await API.node({ path: e.path });
      try { const ex = await API.why({ path: e.path }); if (ex) { d.why = ex.why || d.why; d.contexts = ex.contexts; } } catch (_) { /* node's why is enough */ }
    }
    catch (err) {
      if (!kit.isActive(ctx)) return;
      ctx.body.textContent = '';
      ctx.body.appendChild(h('p', { class: 'tl-empty', text: err && err.status === 404 && !notAvail(err) ? 'Strom Mind doesn’t know this item yet. It will after the next indexing pass.' : notAvail(err) ? 'Explanations aren’t available.' : errText(err) }));
      return;
    }
    if (!kit.isActive(ctx)) return;
    ctx.body.textContent = '';
    const node = (d && d.node) || d || {};
    const why = whyText(d && (d.why || d.explanation)) || 'No explanation yet.';
    ctx.body.appendChild(h('p', { class: 'mind-why-text', id: 'mind-why-text', text: why }));
    if (node.summary) ctx.body.appendChild(h('p', { class: 'tl-hint', text: node.summary }));
    const cx = arr(d && d.contexts);
    if (cx.length) {
      ctx.body.appendChild(h('h3', { class: 'mind-h3', text: 'Contexts' }));
      ctx.body.appendChild(h('ul', { class: 'mind-edges' }, cx.slice(0, 12).map((c) => h('li', { class: 'mind-edge' },
        h('span', { class: 'mind-chip static', text: c.kind === 'cluster' ? 'Cluster' : (TYPE_LABEL[c.type] || 'Entity') }),
        h('span', { class: 'mind-edge-to', text: c.name || c.id, title: c.why || '' }),
        c.why ? h('span', { class: 'mind-edge-src', text: c.why }) : null))));
    }
    const edges = arr(d && d.edges).slice(0, 30);
    if (edges.length) {
      const rows = edges.map((x) => {
        const o = x.other || {};
        const other = o.path || o.name || x.label || x.name || x.to || '';
        return h('li', { class: 'mind-edge' }, h('span', { class: 'mind-chip static', text: (x.kind || '').replace('_', ' ') }), h('span', { class: 'mind-edge-to', text: basename(other) || other, title: other }),
          x.weight != null ? h('span', { class: 'mind-edge-w', text: Math.round(100 * x.weight) + '%' }) : null, x.source ? h('span', { class: 'mind-edge-src', text: x.source }) : null);
      });
      ctx.body.appendChild(h('h3', { class: 'mind-h3', text: 'Connections' }));
      ctx.body.appendChild(h('ul', { class: 'mind-edges' }, rows));
    }
  }

  // ------------------------------------------------------------------ Proposals inbox (§19.4)
  function confText(c) { return c == null ? '' : Math.round(c * 100) + '%'; }
  function openInbox() {
    const kit = K();
    if (!kit) return;
    if (!available()) { toast('Strom Mind isn’t available', 'error'); return; }
    const garden = modelsOn() ? kit.btn('Run Gardener Now', { id: 'mind-garden-run', icon: 'refresh' }) : null;
    st.staleNote = null;
    const ctx = kit.openModal({ name: 'mind-inbox', title: 'Proposals', icon: 'inbox', size: 'lg', headExtra: garden });
    if (!ctx) return;
    ctx.body.classList.add('mind-inbox-body');
    const status = h('div', { class: 'mind-inbox-status', role: 'status', 'aria-live': 'polite' });
    const list = h('div', { class: 'mind-props', role: 'list', 'aria-label': 'Open proposals' });
    ctx.body.append(status, list);
    ctx.foot.append(h('span', { class: 'tl-hint mind-foot-hint', text: 'Accepting changes the meaning graph, or moves/renames files. Both can be undone. Nothing changes until you accept.' }), kit.btn('Done', { primary: true, onClick: () => ctx.close() }));
    if (garden) garden.addEventListener('click', async () => { garden.disabled = true; await runGardener(status); garden.disabled = false; });
    const draw = () => {
      if (!kit.isActive(ctx)) return;
      list.textContent = '';
      const ps = st.proposals;
      if (!st.staleNote) status.textContent = ps.length ? `${ps.length} open ${plural(ps.length, 'proposal')}` : '';
      if (st.staleNote) {
        const note = h('div', { class: 'mind-stale', id: 'mind-stale', role: 'alert' }, h('strong', { text: st.staleNote.head }));
        const fl = arr(st.staleNote.files).filter((f) => f && (f.ok === false || st.staleNote.head.startsWith('This')));
        if (fl.length) note.appendChild(h('ul', { class: 'mind-stale-files' }, fl.slice(0, 200).map((f) => h('li', { title: f.path || '', text: tildify(String(f.path || '')) + ' — ' + (f.reason || (f.ok ? 'ok' : 'changed')) + (f.newPath ? ' (now ' + tildify(f.newPath) + ')' : '') }))));
        list.appendChild(note);
      }
      for (const u of arr(st.undoable)) {
        const ub = h('button', { type: 'button', class: 'tl-btn mind-undo' + (u.kind === 'merge' ? ' mind-undo-merge' : ''), 'aria-label': 'Undo: ' + u.title }, 'Undo');
        ub.addEventListener('click', async () => {
          ub.disabled = true;
          if (await undoAccept(u)) draw(); else ub.disabled = false;
        });
        list.appendChild(h('div', { class: 'mind-undo-row', role: 'listitem', 'data-id': u.id, 'data-kind': u.kind }, h('span', { class: 'mind-chip static kind-' + u.kind, text: UNDO_CHIP[u.kind] || 'Accepted' }), h('span', { class: 'mind-prop-title', text: u.title }), ub));
      }
      if (!ps.length) { list.appendChild(h('div', { class: 'tl-empty mind-props-empty', text: 'No open proposals. Strom suggests links, names and places as it learns; the gardener reviews everything weekly.' })); return; }
      for (const p of ps) list.appendChild(proposalCard(p, status));
    };
    const onUpd = () => draw();
    document.addEventListener('strom:mind-proposals', onUpd);
    const prevClose = ctx.onClose;
    ctx.onClose = () => { document.removeEventListener('strom:mind-proposals', onUpd); if (prevClose) prevClose(); };
    draw();
    kit.focusFirst(ctx.el);
    loadProposals();
  }
  // who proposed it: You / Strom / Gardener / Agent: name (the API's createdBy is "user", "rules", "learning",
  // "model:<name>", "gardener" or "agent:<client name>")
  function proposer(p) {
    const src = String(p.source || '').trim();
    if (src) {
      if (src === 'gardener') return { kind: 'gardener', label: 'Gardener' };
      if (/^agent/i.test(src)) { const n = src.replace(/^agent:?\s*/i, '').trim().slice(0, 40); return { kind: 'agent', label: n ? 'Agent: ' + n : 'Agent' }; }
      if (/^(you|user)$/i.test(src)) return { kind: 'you', label: 'You' };
      if (/^model/i.test(src)) return { kind: 'strom', label: 'Strom (' + (src.replace(/^model:?\s*/i, '').trim().slice(0, 40) || 'model') + ')' };
      return { kind: 'strom', label: 'Strom' };
    }
    const c = String(p.createdBy || '');
    if (c === 'gardener') return { kind: 'gardener', label: 'Gardener' };
    if (/^agent/.test(c)) { const n = c.replace(/^agent:?\s*/, '').trim().slice(0, 40); return { kind: 'agent', label: n ? 'Agent: ' + n : 'Agent' }; }
    if (c === 'user') return { kind: 'you', label: 'You' };
    return { kind: 'strom', label: 'Strom' };
  }
  function proposalCard(p, status) {
    const card = h('div', { class: 'mind-prop', role: 'listitem', 'data-id': p.id, 'data-kind': p.kind });
    const who = proposer(p);
    const by = who.label;
    const fromOutside = who.kind === 'agent' || who.kind === 'gardener';   // text and targets written by an agent or a model
    const watch = p.kind === 'watch-folder';   // §19.18 learned working folders
    card.appendChild(h('div', { class: 'mind-prop-head' },
      h('span', { class: 'mind-chip static kind-' + p.kind, text: KIND_LABEL[p.kind] || p.kind }),
      h('span', { class: 'mind-prop-title', text: p.title }),
      p.confidence != null && who.kind !== 'agent' ? h('span', { class: 'mind-conf', title: 'Confidence ' + confText(p.confidence) }, h('span', { class: 'mind-conf-bar', 'aria-hidden': 'true' }, h('span', { style: 'width:' + Math.round(p.confidence * 100) + '%' })), h('span', { text: confText(p.confidence) })) : null,
      h('span', { class: 'mind-by' + (p.createdBy === 'gardener' ? ' gardener' : '') + (who.kind === 'agent' ? ' agent' : ''), title: 'Proposed by: ' + by, text: by })));
    if (p.detail) card.appendChild(h('div', { class: 'mind-prop-detail', text: p.detail }));
    // files as paths (§19.13 proposals carry `paths`; targets are node ids), plus the destination of a move
    const raw = p.raw || {};
    const tg = (arr(raw.paths).length ? arr(raw.paths) : p.targets.map((t) => (typeof t === 'string' ? t : (t && (t.path || t.name || t.id)) || '')).filter((t) => t && t.startsWith('/')));   // every target, never cut
    const destructive = p.kind === 'version' || p.kind === 'merge';
    const nTargets = Math.max(tg.length, p.targets.length);
    // what accepting does, written from kind and counts (not from the proposer's text)
    const act = p.kind === 'version' ? `Accepting moves ${Math.max(0, nTargets - 1)} of these ${nTargets} files to the Trash.` : p.kind === 'merge' ? `Accepting merges these ${nTargets} entries into one.` : p.kind === 'place' ? `Accepting moves ${nTargets} ${plural(nTargets, 'file')}.` : p.kind === 'name' ? `Accepting renames ${nTargets} ${plural(nTargets, 'file')}.` : '';
    if (act) card.appendChild(h('div', { class: 'mind-prop-action', text: act }));
    const lines = tg.map((t) => h('li', watch ? { class: 'mind-prop-folder', text: tildify(t), title: t } : { text: tildify(t), title: t }));
    if (watch) {
      // the privacy level the folder will have (inherited), and the external-drive flag
      card.dataset.folder = raw.folder || tg[0] || '';
      if (raw.privacyLabel) card.appendChild(h('div', { class: 'mind-prop-privacy', 'data-level': raw.privacy || 'local', text: 'It will be ' + raw.privacyLabel }));
      if (raw.external) { card.dataset.external = '1'; card.appendChild(h('div', { class: 'mind-prop-external', role: 'note', text: 'External drive — you’ll be asked to confirm' })); }
    }
    if (raw.dest) lines.push(h('li', { class: 'mind-prop-dest', text: '\u2192 ' + tildify(raw.dest), title: raw.dest }));
    if (raw.newName) lines.push(h('li', { class: 'mind-prop-dest', text: '\u2192 ' + raw.newName }));
    if (tg.length && !watch) card.appendChild(h('div', { class: 'mind-prop-count', text: `${tg.length} ${plural(tg.length, 'file')}` }));
    if (lines.length) card.appendChild(h('ul', { class: 'mind-prop-targets scroll', tabindex: lines.length > 6 ? '0' : null, 'aria-label': tg.length ? `Files in this proposal (${tg.length})` : null }, lines));
    if (p.evidence.length) {
      const id = 'pe-' + p.id.replace(/[^a-z0-9_-]/gi, '');
      const b = h('button', { type: 'button', class: 'mind-link mind-ev-btn', 'aria-expanded': 'false', 'aria-controls': id }, 'Why?');
      const ev = h('ul', { class: 'mind-evidence', id, hidden: true }, p.evidence.map((e) => h('li', { text: e })));
      b.addEventListener('click', () => { ev.hidden = !ev.hidden; b.setAttribute('aria-expanded', ev.hidden ? 'false' : 'true'); });
      card.append(b, ev);
    }
    const acts = h('div', { class: 'mind-prop-acts' });
    const acc = h('button', { type: 'button', class: 'tl-btn primary mind-accept', 'aria-label': 'Accept: ' + p.title }, 'Accept');
    const rej = h('button', { type: 'button', class: 'tl-btn mind-reject', 'aria-label': 'Reject: ' + p.title }, 'Reject');
    const folder = watch ? (raw.folder || tg[0] || '') : (() => { const t = tg.find((x) => x.startsWith('/')); return t ? dirname(t) : ''; })();
    const never = folder ? h('button', { type: 'button', class: 'tl-btn subtle mind-never', title: watch ? 'Never suggest ' + tildify(folder) + ' again' : 'Reject and stop similar proposals for ' + tildify(folder), 'aria-label': 'Never for this folder: ' + p.title }, 'Never for This Folder') : null;
    const busy = (b) => { acc.disabled = rej.disabled = b; if (never) never.disabled = b; card.classList.toggle('busy', b); };
    acc.addEventListener('click', async () => {
      let body;
      if (watch && raw.external) {
        const kit = K();
        const ok = kit ? await kit.confirmDlg({ title: 'Include ' + quote(basename(folder)) + '?', text: tildify(folder) + ' is on an external drive or a network mount. Strom Mind will read and index it while it is connected.', okLabel: 'Include' }) : false;
        if (!ok) return;
        body = { confirm: true };
      }
      if (destructive && fromOutside) {
        // second, explicit confirmation for a Trash / merge proposal that someone other than you wrote
        const kit = K();
        const names = (tg.length ? tg : p.targets.map((t) => (typeof t === 'string' ? t : (t && (t.path || t.name || t.id)) || '')).filter(Boolean)).map((t) => tildify(t));
        const shown = names.slice(0, 40).join('\n') + (names.length > 40 ? `\n… and ${names.length - 40} more (all are listed on the card)` : '');
        const what = p.kind === 'version' ? `This proposal was written by ${who.kind === 'agent' ? 'an agent (' + by + ')' : 'the gardener'}. If you accept, ${Math.max(0, nTargets - 1)} of these ${nTargets} files are moved to the Trash:` : `This proposal was written by ${who.kind === 'agent' ? 'an agent (' + by + ')' : 'the gardener'}. If you accept, these ${nTargets} entries are merged into one:`;
        const ok = kit ? await kit.confirmDlg({ title: p.kind === 'version' ? 'Move files to the Trash?' : 'Merge these entries?', text: what + '\n\n' + shown, okLabel: p.kind === 'version' ? 'Move to Trash' : 'Merge' }) : false;
        if (!ok) return;
      }
      busy(true);
      try {
        st.staleNote = null;
        const r = await API.accept(p.id, body);
        st.proposals = st.proposals.filter((x) => x.id !== p.id);
        const bad = arr(r && r.files).filter((f) => f && f.ok === false);
        if (bad.length) st.staleNote = { head: 'Some files were not changed:', files: bad };
        const np = r && r.proposal ? normProposal(r.proposal) : null;
        const undoable = np && canUndo(np);
        if (undoable) st.undoable = [np].concat(arr(st.undoable).filter((x) => x.id !== np.id)).slice(0, 10);
        renderBadge();
        const msg = (r && r.result ? r.result + (['place', 'name', 'version'].includes(p.kind) ? ' — ⌘Z to undo' : '') : '') || (p.kind === 'place' ? 'Moved — ⌘Z to undo' : p.kind === 'name' ? 'Renamed — ⌘Z to undo' : p.kind === 'version' ? 'Older versions moved to the Trash — ⌘Z to undo' : 'Accepted');
        // graph-only accepts: the toast offers Undo (also listed at the top of the inbox)
        toast(msg, 'success', 0, undoable ? { label: 'Undo', run: () => { undoAccept(np); } } : null);
        if (status) status.textContent = 'Accepted: ' + p.title;
        card.remove();
        document.dispatchEvent(new CustomEvent('strom:mind-proposals'));
        if (['place', 'name', 'version'].includes(p.kind) && has('refresh')) S().refresh('all');
        if (watch) { API.roots().then((rd) => { if (rd && rd.settings) st.mindSettings = rd.settings; }).catch(() => {}); loadStatus().then(schedulePoll); }
        loadTree().then(renderSection);
      } catch (err) {
        busy(false);
        if (err && err.status === 409 && err.data && err.data.stale) {
          // the files changed since the suggestion was made: nothing was touched
          st.staleNote = { head: 'This suggestion is out of date. Nothing was changed.', files: arr(err.data.files) };
          if (status) status.textContent = st.staleNote.head;
          loadProposals();
          return;
        }
        toast(notAvail(err) ? 'Accepting isn’t available' : errText(err), 'error');
      }
    });
    const doReject = async (scope) => {
      busy(true);
      try {
        await API.reject(p.id, scope ? { never: 'folder' } : {});
        st.proposals = st.proposals.filter((x) => x.id !== p.id);
        renderBadge();
        if (status) status.textContent = watch && scope ? 'Won’t suggest ' + tildify(folder) + ' again' : (scope ? 'Won’t suggest this for ' + tildify(folder) + ': ' : 'Rejected: ') + p.title;
        card.remove();
        document.dispatchEvent(new CustomEvent('strom:mind-proposals'));
      } catch (err) { busy(false); toast(notAvail(err) ? 'Rejecting isn’t available' : errText(err), 'error'); }
    };
    rej.addEventListener('click', () => doReject(false));
    if (never) never.addEventListener('click', () => doReject(true));
    acts.append(acc, rej);
    if (never) acts.appendChild(never);
    card.appendChild(acts);
    return card;
  }
  async function runGardener(statusEl) {
    if (!modelsOn()) return;
    if (!available()) { toast('Strom Mind isn’t available', 'error'); return; }
    const before = st.proposals.length;
    if (statusEl) statusEl.textContent = 'The gardener is reviewing the graph…';
    toast('The gardener is reviewing your files…');
    try {
      let r;
      try { r = await API.garden(); }
      catch (err) { if (err && err.status === 409) r = null; else throw err; }   // a run is already active: wait for it
      const id = r && (r.id || (r.run && r.run.id));
      let run = r && r.run;
      for (let i = 0; i < 600 && (!run || run.state === 'running'); i++) {
        await new Promise((res) => setTimeout(res, 400));
        let g;
        try { g = await API.gardenSummary(); } catch (_) { break; }
        const runs = arr(g && g.runs);
        run = (id ? runs.find((x) => x.id === id) : runs[0]) || run;
        if (!run && !(g && g.running)) break;
      }
      if (run && run.state === 'failed') throw new Error(run.error || 'The gardener failed');
      await loadProposals();
      const n = run && typeof run.proposals === 'number' ? run.proposals : Math.max(0, st.proposals.length - before);
      const msg = n ? `The gardener suggested ${n} ${plural(n, 'change')}` : 'The gardener has no new suggestions';
      toast(msg, n ? 'success' : 'info');
      if (statusEl) statusEl.textContent = msg;
    } catch (err) {
      const msg = notAvail(err) ? 'The gardener isn’t available' : errText(err);
      toast(msg, 'error');
      if (statusEl) statusEl.textContent = msg;
    }
  }

  // ------------------------------------------------------------------ Context pack (§19.6)
  // Context packs and the gardener exist only in a build with models (STROM_EXPERIMENTAL=1). Until /api/system has
  // answered, they count as missing, so a normal build never shows them, not even for a moment.
  function modelsOn() { return st.noModels === false; }
  function openPack(opts) {
    opts = opts || {};
    if (!modelsOn()) { toast('Context packs are for agents, which this version of Strom doesn’t have', 'info'); return; }
    const kit = K();
    if (!kit) return;
    const v = has('virtual') ? S().virtual() : null;
    const sel = (opts.entries && opts.entries.length ? opts.entries : (has('selection') ? S().selection() : [])).filter((e) => !(has('isArchivePath') && S().isArchivePath(e.path)));
    let src = opts.source || null;
    if (!src && sel.length) src = { paths: sel.map((e) => e.path), name: sel.length === 1 ? sel[0].name.replace(/\.[^.]+$/, '') : `${sel.length} items` };
    if (!src && v) src = v.kind === 'entity' ? { entity: v.entityName, name: v.name } : v.kind === 'cluster' ? { cluster: v.clusterId, name: v.name } : v.kind === 'ask' ? { ask: v.q, name: v.q, paths: (has('entries') ? S().entries() : []).map((e) => e.path) } : null;
    if (!src) { toast('Select files, or open an entity, a cluster or an Ask result first'); return; }
    const ctx = kit.openModal({ name: 'mind-pack', title: 'Make Context Pack', icon: 'pack', size: 'md' });
    if (!ctx) return;
    const what = src.entity ? `Everything about ${quote(src.name)}` : src.cluster ? `The cluster ${quote(src.name)}` : src.ask ? `Answers for ${quote(src.ask)}` : `${src.paths.length} selected ${plural(src.paths.length, 'item')}`;
    const date = new Date().toISOString().slice(0, 10);
    const name = h('input', { type: 'text', id: 'mind-pack-name', class: 'tl-input', value: (src.name || 'Context').slice(0, 80), spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const mode = h('select', { id: 'mind-pack-mode', class: 'tl-select' },
      h('option', { value: 'none', text: 'Only CONTEXT.md and context.json' }),
      h('option', { value: 'symlinks', text: 'With links to the files' }),
      h('option', { value: 'copies', text: 'With copies of the files (≤ 50 MB)' }));
    const s0 = st.mindSettings && st.mindSettings.packMode;
    const packDirRaw = (st.mindSettings && st.mindSettings.packDir) || '~/Documents/Strom Context Packs';
    const packDir = tildify(packDirRaw).replace(/\/$/, '');
    mode.value = ['none', 'symlinks', 'copies'].includes(s0) ? s0 : 'none';
    const purpose = h('textarea', { id: 'mind-pack-purpose', class: 'tl-input mind-textarea', rows: '2', placeholder: 'What the LLM should help with (optional)', 'aria-label': 'Purpose' });
    ctx.body.append(
      h('p', { class: 'mind-pack-what' }, sv('i-pack'), h('span', { text: what })),
      kit.field('Name', name), kit.field('Files', mode), kit.field('Purpose', purpose),
      h('p', { class: 'tl-hint', id: 'mind-pack-where', text: `Saved to ${packDir}/${(src.name || 'Context').slice(0, 60)} ${date}/ — Strom never sends packs anywhere by itself.` }));
    name.addEventListener('input', () => { $('#mind-pack-where').textContent = `Saved to ${packDir}/${name.value.trim() || 'Context'} ${date}/ — Strom never sends packs anywhere by itself.`; });
    // leave guard (leaveguard.js, DESIGN §23): say so when the pack folder itself is synced or on a share
    if (window.StromLeave && has('api')) {
      S().api('POST', '/api/leave/check', { dest: packDirRaw, what: 'pack' }).then((r) => {
        const where = $('#mind-pack-where');
        const n = r && r.leave && where ? window.StromLeave.previewNote(r.leave, r.allowed) : null;
        if (n) { n.id = 'mind-pack-leave'; where.after(n); }
      }).catch(() => { /* the engine asks in any case */ });
    }
    const result = h('div', { class: 'mind-pack-result', role: 'status', 'aria-live': 'polite' });
    ctx.body.appendChild(result);
    const body = () => {
      const b = { name: name.value.trim() || 'Context', mode: mode.value, purpose: purpose.value.trim() || undefined };
      if (src.entity) b.entity = src.entity;
      if (src.cluster) b.cluster = src.cluster;
      if (src.ask) b.q = src.ask;   // the server takes exactly one source (§19.13)
      else if (!src.entity && !src.cluster && src.paths && src.paths.length) b.paths = src.paths.slice(0, 2000);
      return b;
    };
    let made = null;
    const copyBtn = kit.btn('Copy as Context', { id: 'mind-pack-copy', icon: 'copy', title: 'Copy CONTEXT.md to the clipboard' });
    const create = kit.btn('Create Pack', { primary: true, id: 'mind-pack-create' });
    copyBtn.addEventListener('click', async () => {
      let md = made && (made.markdown || made.contextMd || made.context);
      try {
        if (!md) { const r = await API.pack(Object.assign(body(), { dryRun: true })); md = r && (r.markdown || r.contextMd || r.context); }
        if (!md && made && made.path) md = await readText(made.path.replace(/\/$/, '') + '/CONTEXT.md');
        if (!md) throw new Error('No context text returned');
        const ok = await copyText(md);
        toast(ok ? 'CONTEXT.md copied to the clipboard' : 'Couldn’t copy to the clipboard', ok ? 'success' : 'error');
      } catch (err) { toast(notAvail(err) ? 'Context packs aren’t available' : errText(err), 'error'); }
    });
    create.addEventListener('click', async () => {
      ctx.setBusy(true); create.disabled = true;
      result.textContent = 'Writing the pack…';
      try {
        made = await API.pack(body());
        const dir = made && (made.path || made.folder || made.dir);
        result.textContent = '';
        result.append(h('div', { class: 'mind-pack-ok' }, sv('i-success'), h('span', { text: 'Created ' }), h('code', { id: 'mind-pack-path', text: tildify(dir || '') })));
        const n = made && (made.files || made.count);
        if (n != null) result.appendChild(h('div', { class: 'tl-hint', text: `${typeof n === 'number' ? n : arr(n).length} ${plural(typeof n === 'number' ? n : arr(n).length, 'file')} described` }));
        if (dir) {
          const rv = kit.btn('Show Pack', { id: 'mind-pack-reveal', onClick: () => { ctx.close(); if (has('navigate')) S().navigate(dir); } });
          result.appendChild(rv);
        }
        create.querySelector('span').textContent = 'Create Again';
      } catch (err) { result.textContent = notAvail(err) ? 'Context packs aren’t available.' : 'Couldn’t create the pack: ' + errText(err); }
      ctx.setBusy(false); create.disabled = false;
    });
    name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); create.click(); } });
    ctx.foot.append(copyBtn, h('span', { class: 'tl-spacer' }), kit.btn('Close', { onClick: () => ctx.close() }), create);
    kit.focusFirst(ctx.el);
  }
  async function readText(path) {
    const tok = has('token') ? S().token() : '';
    const r = await fetch('/api/raw?' + new URLSearchParams({ path, t: tok }).toString(), { cache: 'no-store' });
    if (!r.ok) throw new Error('Couldn’t read ' + basename(path));
    return r.text();
  }

  // ------------------------------------------------------------------ Intelligence settings (§19.8) — built into tools.js' Settings window
  const TASKS = ['embed', 'extract', 'label', 'ask', 'garden'];
  const TASK_LABEL = { embed: 'Embeddings', extract: 'Entities & summaries', label: 'Cluster names', ask: 'Ask', garden: 'Gardener', chat: 'Chat answers' };
  const PROVIDERS = [
    { id: 'ollama', label: 'Ollama', local: true, url: true },
    { id: 'apple', label: 'Apple on-device', local: true },
    { id: 'openai-compatible', label: 'OpenAI-compatible (LM Studio, llama.cpp)', local: true, url: true, key: true },
    { id: 'anthropic', label: 'Anthropic (Claude)', cloud: true, key: true },
    { id: 'openai', label: 'OpenAI', cloud: true, key: true },
    { id: 'lexical', label: 'Built-in lexical engine', local: true, always: true }
  ];
  const PROV_LABEL = Object.fromEntries(PROVIDERS.map((p) => [p.id, p.label]));
  const clone = (o) => JSON.parse(JSON.stringify(o || null));
  let aiShape = 'nested';      // 'nested' = {settings, ai} | 'ai' = GET returns ai settings at top level
  async function loadSettings() {
    const d = await API.settings();
    st.settings = d || {};
    return st.settings;
  }
  // AI part of /api/mind/settings: {ai:{…}} | {settings:{ai}} | top-level providers/routing
  function aiOf(d) {
    if (!d) return null;
    if (d.settings && (d.settings.providers || d.settings.routing)) { aiShape = 'settings'; return d.settings; }   // §19.14
    if (d.ai && typeof d.ai === 'object') { aiShape = 'ai-key'; return d.ai; }
    if (d.settings && d.settings.ai) { aiShape = 'settings-ai'; return d.settings.ai; }
    if (d.providers || d.routing) { aiShape = 'top'; return d; }
    return null;
  }
  function mindOf(d) {
    if (!d) return {};
    if (d.mind && typeof d.mind === 'object') return d.mind;
    if (d.settings && typeof d.settings === 'object' && (d.settings.roots || d.settings.packMode)) return d.settings;
    return d;
  }
  async function aiSettings() { try { return aiOf(await loadSettings()); } catch (_) { return null; } }
  async function saveAI(ai) {
    const body = aiShape === 'settings' ? { settings: ai } : aiShape === 'top' ? ai : aiShape === 'settings-ai' ? { settings: { ai } } : { ai };
    const r = await API.saveSettings(body);
    if (r) st.settings = Object.assign({}, st.settings || {}, r);
    return r;
  }
  async function saveMind(patch) {   // §19.13 /api/mind/roots (watched roots, ignores, pack mode)
    const r = await API.saveRoots(patch);
    if (r && r.settings) st.mindSettings = r.settings;
    return r;
  }
  let setSub = lsGet('setSub', 'models');
  let ollamaListener = null, pullListener = null;   // one listener each, however often the Models pane is rebuilt
  function settingsPane(f) {
    const { row, note, sep, labelFor, copyable, pushBtn, flashSaved, isActive, rebuild } = f;
    // a build without language models has no models, tasks, agents or model log to set up
    const SUBS = st.noModels ? [['privacy', 'Privacy & Load'], ['index', 'Index'], ['connections', 'Connections']]
      : [['models', 'Models'], ['routing', 'Tasks'], ['privacy', 'Privacy & Load'], ['index', 'Index'], ['connections', 'Connections'], ['agents', 'Agents'], ['log', 'Log']];
    if (!SUBS.some((s) => s[0] === setSub)) setSub = SUBS[0][0];
    const out = [];
    const tabs = h('div', { class: 'mind-subtabs', role: 'tablist', 'aria-label': 'Intelligence sections' });
    const holder = h('div', { class: 'mind-subpane', role: 'tabpanel', id: 'mind-subpane' });
    for (const [id, label] of SUBS) {
      const t = h('button', { type: 'button', class: 'mind-subtab' + (id === setSub ? ' on' : ''), role: 'tab', id: 'mind-sub-' + id, 'aria-selected': id === setSub ? 'true' : 'false', tabindex: id === setSub ? '0' : '-1', 'aria-controls': 'mind-subpane', 'data-sub': id, text: label });
      t.addEventListener('click', () => { setSub = id; lsSet('setSub', id); rebuild(); setTimeout(() => { const n = document.getElementById('mind-sub-' + id); if (n) n.focus(); }, 0); });
      tabs.appendChild(t);
    }
    tabs.addEventListener('keydown', (e) => {
      const i = SUBS.findIndex((s) => s[0] === setSub);
      let j = null;
      if (e.key === 'ArrowRight') j = (i + 1) % SUBS.length; else if (e.key === 'ArrowLeft') j = (i + SUBS.length - 1) % SUBS.length; else if (e.key === 'Home') j = 0; else if (e.key === 'End') j = SUBS.length - 1;
      if (j === null) return;
      e.preventDefault(); e.stopPropagation();
      setSub = SUBS[j][0]; lsSet('setSub', setSub); rebuild();
      setTimeout(() => { const n = document.getElementById('mind-sub-' + setSub); if (n) n.focus(); }, 0);
    });
    holder.setAttribute('aria-labelledby', 'mind-sub-' + setSub);
    if (st.noModels) {
      out.push(row('', note('This version of Strom has no language models and no agents. Strom Mind works with its built-in engine only: nothing is sent to a model, Ollama is never started.')));
    } else {
    // master switch (1.0.1): off → built-in engine and rules only, no model request of any kind, Ollama never started
    const um = h('input', { type: 'checkbox', id: 'mind-use-models', checked: !(st.models && st.models.useModels === false) });
    um.addEventListener('change', async () => {
      const on = um.checked;
      const ok = await saveAIWith({ flashSaved }, (a) => { a.useModels = on; });
      if (!ok) { um.checked = !on; return; }
      if (!on) { st.onboarded = true; lsSet('onboarded', true); }
      await Promise.all([loadStatus(), loadModels()]);
      renderSection();
      toast(on ? 'Strom Mind uses AI models again' : 'Strom Mind uses only its built-in engine — no model requests');
      rebuild();
    });
    aiSettings().then((a) => { if (a && isActive()) um.checked = a.useModels !== false; });
    out.push(row('', h('label', { class: 'set-check mind-master', for: 'mind-use-models' }, um, h('span', { text: 'Use AI models' }))),
      row('', note('Off: Strom Mind works with its built-in engine and rules only — meaning tree, related files, proposals, keyword Ask and context packs keep working; no model is asked and Ollama is never started.')));
    }
    out.push(h('div', { class: 'mind-subtabs-wrap' }, tabs), holder);
    holder.appendChild(h('div', { class: 'tl-loading', role: 'status' }, h('span', { class: 'tl-spin', 'aria-hidden': 'true' }), h('span', { text: 'Loading…' })));
    const fill = (els) => { if (!isActive()) return; holder.textContent = ''; for (const e of els.flat()) if (e) holder.appendChild(e); };
    const kit = { row, note, sep, labelFor, copyable, pushBtn, flashSaved, isActive, rebuild, fill };
    const builders = { models: subModels, routing: subRouting, privacy: subPrivacy, agents: subAgents, log: subLog,
      connections: (k) => (window.StromConnections ? window.StromConnections.pane(k) : [k.row('', k.note('Connections aren’t available.'))]),   // §19.20 (connections.js)
      index: async (k) => {   // §20.5 (chat.js), then the data controls (WP O), which are in every build
        let base;
        try { base = window.StromChat && window.StromChat.indexPane ? await window.StromChat.indexPane(k, { saveAIWith, aiSettings, statusBadge }) : [k.row('', k.note('The passage index isn’t available.'))]; }
        catch (err) { base = [k.row('', k.note('Couldn’t load the index status: ' + errText(err)))]; }
        const extra = window.StromMeaning && window.StromMeaning.settingsRows ? await window.StromMeaning.settingsRows(k).catch(() => []) : [];   // ignore list, files per folder
        return arr(base).concat(await dataRows(k), extra);
      } };
    Promise.resolve().then(() => builders[setSub](kit)).then(fill).catch((err) => fill([row('', note(notAvail(err) ? 'This part of Strom Mind isn’t available yet.' : 'Couldn’t load: ' + errText(err)))]));
    return out;
  }
  function statusBadge(ok, text) {
    return h('span', { class: 'mind-state ' + (ok === true ? 'ok' : ok === false ? 'bad' : 'unknown') }, h('span', { class: 'mind-dot ' + (ok === true ? 'ok' : ok === false ? 'bad' : 'unknown'), 'aria-hidden': 'true' }), h('span', { text }));
  }
  async function saveAIWith(k, mutate) {
    const d = await loadSettings();
    const cur = aiOf(d);
    if (!cur) throw new Error('AI settings aren’t available');
    const next = clone(cur);
    mutate(next);
    try { await saveAI(next); k.flashSaved(true); return true; }
    catch (err) { k.flashSaved(false); toast('Couldn’t save: ' + errText(err), 'error'); return false; }
  }
  async function subModels(k) {
    const { row, note, sep, labelFor, pushBtn } = k;
    const [d] = await Promise.all([loadSettings().catch(() => null), loadModels()]);
    const ai = aiOf(d) || {};
    const mi = modelsInfo();
    const out = [];
    const ol = (ai.providers && ai.providers.ollama) || {};
    const oc = ollamaControls(mi, 'set-');
    out.push(row('Ollama:', h('div', { class: 'mind-inline' }, oc[0], pushBtn('Check Again', { id: 'mind-ollama-check', onClick: () => k.rebuild() }))));
    for (const e of oc.slice(1)) out.push(row('', e));
    if (ollamaUIState(mi) === 'missing') out.push(row('', note('Install Ollama from ollama.com — Strom never downloads it for you.')));
    if (mi.useModels && mi.local) {
      const qid = 'mind-set-ollama-quit';
      const q = h('input', { type: 'checkbox', id: qid, checked: mi.stopOnQuit });
      q.addEventListener('change', async () => { if (await saveOllamaFlag('stopOllamaOnQuit', q.checked)) k.flashSaved(true); else q.checked = !q.checked; });
      out.push(row('', h('label', { class: 'set-check', for: qid }, q, h('span', { text: 'Stop Ollama when Strom quits' }))));
      out.push(row('', note('Only an Ollama that Strom started. Otherwise Ollama keeps running after Strom quits — other apps may use it.')));
    }
    const onOllama = () => { if (k.isActive() && setSub === 'models') k.rebuild(); };
    if (ollamaListener) document.removeEventListener('strom:mind-ollama', ollamaListener);
    ollamaListener = onOllama;
    document.addEventListener('strom:mind-ollama', onOllama, { once: true });
    if (mi.starting || mi.stopping) watchOllama();
    const url = h('input', { type: 'text', id: 'mind-ollama-url', class: 'set-input', value: ol.baseURL || mi.baseURL || 'http://127.0.0.1:11434', spellcheck: 'false', autocomplete: 'off' });
    url.addEventListener('change', () => saveAIWith(k, (a) => { a.providers = a.providers || {}; a.providers.ollama = Object.assign({}, a.providers.ollama || {}, { baseURL: url.value.trim() }); }).then((ok) => { if (ok) k.rebuild(); }));
    out.push(row(labelFor('Address:', 'mind-ollama-url'), url));
    if (provLocality('ollama') === 'network') out.push(row('', h('div', { class: 'set-note mind-network-note', id: 'mind-network-ollama', text: NETWORK_NOTE })));
    out.push(sep());
    // hardware tier + recommended models
    const tierSel = h('select', { id: 'mind-tier', class: 'set-select' }, [['auto', 'Automatic' + (mi.tier ? ' (' + ({ '8gb': '8 GB', '16gb': '16 GB', '32gb': '32 GB+', intel: 'Intel' }[mi.tier] || mi.tier) + ')' : '')], ['8gb', '8 GB'], ['16gb', '16 GB'], ['32gb', '32 GB or more'], ['intel', 'Intel Mac']].map(([v, t]) => h('option', { value: v, text: t })));
    tierSel.value = ai.tier || 'auto';
    tierSel.addEventListener('change', () => saveAIWith(k, (a) => { a.tier = tierSel.value; }).then((ok) => { if (ok) k.rebuild(); }));
    out.push(row(labelFor('Hardware tier:', 'mind-tier'), tierSel));
    const hw = tierLabel(mi.tier, mi.hw);
    if (hw) out.push(row('', note('This Mac: ' + hw + '.')));
    const tbl = h('table', { class: 'mind-table', id: 'mind-models-table', 'aria-label': 'Recommended models' },
      h('thead', null, h('tr', null, h('th', { text: 'Role' }), h('th', { text: 'Model' }), h('th', { text: 'Size' }), h('th', { text: '' }))));
    const tb = h('tbody');
    for (const m of mi.models) {
      const pull = st.pulls.get(m.name);
      let cell;
      if (m.installed || (pull && pull.done && !pull.error)) cell = statusBadge(true, 'Installed');
      else if (pull && !pull.done) cell = h('span', { class: 'mind-progress', role: 'progressbar', 'aria-label': 'Downloading ' + m.name, 'aria-valuenow': String(pull.pct), 'aria-valuemin': '0', 'aria-valuemax': '100' }, h('span', { style: 'width:' + pull.pct + '%' }));
      else cell = pushBtn('Download', { cls: 'mind-pull', onClick: () => startPull(m.name, () => { if (k.isActive()) k.rebuild(); }) });
      if (cell.tagName === 'BUTTON') { cell.dataset.model = m.name; cell.setAttribute('aria-label', 'Download ' + m.name); cell.disabled = !mi.running; }
      tb.appendChild(h('tr', { 'data-model': m.name }, h('td', { text: m.roles.map((r) => ROLE_LABEL[r] || r).join(', ') }), h('td', null, h('code', { text: m.name })), h('td', { text: m.size ? fmtSize(m.size) : '—' }), h('td', null, cell)));
    }
    if (!mi.models.length) tb.appendChild(h('tr', null, h('td', { colspan: '4', class: 'mind-dim', text: st.modelsErr || 'No recommendations available.' })));
    tbl.appendChild(tb);
    out.push(row('Recommended:', tbl));
    const onPull = () => { if (k.isActive() && setSub === 'models') k.rebuild(); };
    if (pullListener) document.removeEventListener('strom:mind-pull', pullListener);
    pullListener = onPull;
    document.addEventListener('strom:mind-pull', onPull, { once: true });
    // model overrides
    const mo = ai.models || {};
    for (const [key, label] of [['fast', 'Fast model:'], ['smart', 'Smart model:'], ['embed', 'Embedding model:']]) {
      const id = 'mind-model-' + key;
      const inp = h('input', { type: 'text', id, class: 'set-input mind-model-input', value: mo[key] || '', placeholder: (mi.models.find((m) => m.roles.includes(key)) || {}).name || 'Tier default', spellcheck: 'false', autocomplete: 'off' });
      inp.addEventListener('change', () => saveAIWith(k, (a) => { a.models = Object.assign({}, a.models || {}, { [key]: inp.value.trim() }); }));
      out.push(row(labelFor(label, id), inp));
    }
    out.push(row('', note('Leave empty to use the tier’s default. Model names are Ollama tags, e.g. qwen3.5:4b.')));
    const cloudNote = cloudModelNote(row);
    if (cloudNote) out.push(cloudNote);
    out.push(sep());
    // providers
    for (const p of PROVIDERS) {
      const pc = (ai.providers && ai.providers[p.id]) || {};
      const id = 'mind-prov-' + p.id;
      const cb = h('input', { type: 'checkbox', id, checked: p.always ? true : !!pc.enabled, disabled: !!p.always });
      cb.addEventListener('change', () => saveAIWith(k, (a) => { a.providers = a.providers || {}; a.providers[p.id] = Object.assign({}, a.providers[p.id] || {}, { enabled: cb.checked }); }));
      const ctl = [h('label', { class: 'set-check', for: id }, cb, h('span', { text: p.label + (p.cloud ? ' — cloud' : p.always ? ' — always available' : '') }))];
      if (p.url && p.id !== 'ollama') {
        const uid = 'mind-url-' + p.id;
        const u = h('input', { type: 'text', id: uid, class: 'set-input', value: pc.baseURL || '', placeholder: 'http://127.0.0.1:1234/v1', spellcheck: 'false', autocomplete: 'off', 'aria-label': p.label + ' address' });
        u.addEventListener('change', () => saveAIWith(k, (a) => { a.providers = a.providers || {}; a.providers[p.id] = Object.assign({}, a.providers[p.id] || {}, { baseURL: u.value.trim() }); }));
        ctl.push(u);
      }
      if (p.key) ctl.push(keyField(k, p, !!pc.hasKey));
      out.push(row(p === PROVIDERS[0] ? 'Providers:' : '', ...ctl));
      // saved model names the provider retired or deprecated (1.2.0): a warning, not silent use
      for (const w of ((d && Array.isArray(d.modelWarnings)) ? d.modelWarnings : []).filter((x) => x && x.provider === p.id)) {
        out.push(row('', h('div', { class: 'set-note mind-network-note mind-model-warning', role: 'note', 'data-field': w.field || '', text: w.message || ('Outdated model: ' + w.model) })));
      }
      if (p.url && p.id !== 'ollama' && provLocality(p.id) === 'network') out.push(row('', h('div', { class: 'set-note mind-network-note', id: 'mind-network-' + p.id, text: NETWORK_NOTE })));
    }
    out.push(row('', note('Cloud providers are used only for tasks you route to them and only for folders whose privacy is set to Cloud.')));
    return out;
  }
  // write-only API key field: the key is never shown or read back (§19.8)
  function keyField(k, p, hasKey) {
    const id = 'mind-key-' + p.id;
    const inp = h('input', { type: 'password', id, class: 'set-input mind-key', placeholder: hasKey ? '•••••••• (saved)' : 'API key', autocomplete: 'new-password', spellcheck: 'false', 'aria-label': p.label + ' API key' });
    const save = h('button', { type: 'button', class: 'set-push', id: id + '-save', disabled: true }, hasKey ? 'Replace Key' : 'Save Key');
    const rm = hasKey ? h('button', { type: 'button', class: 'set-push danger', id: id + '-remove' }, 'Remove') : null;
    inp.addEventListener('input', () => { save.disabled = !inp.value.trim(); });
    const doSave = async (value) => {
      try {
        try { await API.key(p.id, value); }
        catch (err) {
          if (!notAvail(err)) throw err;
          // fallback: keys inside the settings body (the server stores them in the Keychain / a 0600 file)
          await saveAIWith(k, (a) => { a.keys = Object.assign({}, a.keys || {}, { [p.id]: value }); });
        }
        inp.value = '';
        k.flashSaved(true);
        toast(value ? 'Key saved' : 'Key removed', 'success');
        k.rebuild();
      } catch (err) { k.flashSaved(false); toast('Couldn’t save the key: ' + errText(err), 'error'); }
    };
    save.addEventListener('click', () => doSave(inp.value.trim()));
    inp.addEventListener('keydown', (e) => { if (e.key === 'Enter' && inp.value.trim()) { e.preventDefault(); doSave(inp.value.trim()); } });
    if (rm) rm.addEventListener('click', () => doSave(''));
    return h('div', { class: 'mind-inline' }, inp, save, rm, hasKey ? h('span', { class: 'mind-key-ok', id: id + '-state' }, sv('i-lock'), h('span', { text: 'Saved in the Keychain' })) : null);
  }
  async function subRouting(k) {
    const { row, note, sep, labelFor } = k;
    const ai = aiOf(await loadSettings()) || {};
    const out = [];
    const routing = ai.routing || {};
    const tasks = TASKS.concat(routing.chat || (window.StromChat && window.StromChat.available && window.StromChat.available()) ? ['chat'] : []);   // §20.3 task "chat"
    for (const t of tasks) {
      const r = routing[t] || {};
      const id = 'mind-route-' + t;
      const sel = h('select', { id, class: 'set-select mind-route' }, PROVIDERS.map((p) => h('option', { value: p.id, text: p.label })));
      sel.value = r.provider || 'ollama';
      const mid = 'mind-route-model-' + t;
      const model = h('input', { type: 'text', id: mid, class: 'set-input mind-route-model', value: r.model || '', placeholder: 'Default model', spellcheck: 'false', autocomplete: 'off', 'aria-label': TASK_LABEL[t] + ' model' });
      sel.addEventListener('change', () => saveAIWith(k, (a) => { a.routing = a.routing || {}; a.routing[t] = Object.assign({}, a.routing[t] || {}, { provider: sel.value }); }).then((ok) => { if (ok) k.rebuild(); }));
      model.addEventListener('change', () => saveAIWith(k, (a) => { a.routing = a.routing || {}; a.routing[t] = Object.assign({}, a.routing[t] || {}, { model: model.value.trim() }); }));
      const fb = arr(r.fallback);
      out.push(row(labelFor(TASK_LABEL[t] + ':', id), h('div', { class: 'mind-inline' }, sel, model)));
      out.push(row('', note('Then: ' + (fb.length ? fb.map((x) => PROV_LABEL[x] || x).join(' → ') : 'nothing (off)'))));
    }
    const cloudNote = cloudModelNote(row);
    if (cloudNote) out.push(cloudNote);
    out.push(sep());
    const gs = (ai.gardener && ai.gardener.schedule) || 'weekly';
    const g = h('select', { id: 'mind-garden-schedule', class: 'set-select' }, [['weekly', 'Weekly'], ['daily', 'Daily'], ['manual', 'Only when I run it']].map(([v, t]) => h('option', { value: v, text: t })));
    g.value = gs;
    g.addEventListener('change', () => saveAIWith(k, (a) => { a.gardener = Object.assign({}, a.gardener || {}, { schedule: g.value }); }));
    const run = h('button', { type: 'button', class: 'set-push', id: 'mind-garden-now' }, 'Run Now');
    run.addEventListener('click', async () => { run.disabled = true; await runGardener(); run.disabled = false; });
    out.push(row(labelFor('Gardener:', 'mind-garden-schedule'), h('div', { class: 'mind-inline' }, g, run)));
    out.push(row('', note('The gardener reviews the whole graph and suggests up to 20 changes. Results appear in the Proposals inbox.')));
    return out;
  }
  const LEVELS = [['off', 'Off — no AI, rules only'], ['local', 'Local — models on this Mac only'], ['cloud', 'Cloud — cloud providers allowed']];
  async function subPrivacy(k) {
    const { row, note, sep, labelFor, pushBtn } = k;
    const d = await loadSettings();
    const ai = aiOf(d) || {};
    const rd = await API.roots().catch(() => null);
    const ms = (rd && rd.settings) || mindOf(d);
    st.mindSettings = ms;
    const out = [];
    // watched roots, with where each came from (§19.18: default / added by you / learned)
    const roots = arr(ms.roots);
    const sources = (rd && rd.sources) || {};
    const SRC = { default: 'Default', user: 'Added by you', learned: 'Learned' };
    const rl = h('div', { class: 'mind-list', id: 'mind-roots', role: 'list', 'aria-label': 'Watched folders' });
    for (const r of roots) {
      const src = sources[r] || (arr(ms.learned).includes(r) ? 'learned' : '');
      const rm = h('button', { type: 'button', class: 'mind-icon-btn', 'aria-label': 'Stop watching ' + tildify(r), title: 'Stop watching' }, sv('i-close'));
      rm.addEventListener('click', async () => { try { await saveMind({ roots: roots.filter((x) => x !== r) }); k.flashSaved(true); k.rebuild(); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } });
      rl.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': r, 'data-source': src || null },
        sv('ft-folder', 'fi'), h('span', { class: 'mind-list-path', text: tildify(r), title: r }),
        src ? h('span', { class: 'mind-src mind-src-' + src, text: SRC[src] || src, title: src === 'learned' ? 'Added when you accepted a suggestion' : null }) : null, rm));
    }
    if (!roots.length) rl.appendChild(h('div', { class: 'mind-dim', text: 'No folders: Strom reads nothing.' }));
    const add = h('input', { type: 'text', id: 'mind-root-add', class: 'set-input', placeholder: '~/Projects', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Add a watched folder' });
    const addBtn = pushBtn('Add', { id: 'mind-root-add-btn', onClick: async () => { const v = add.value; if (!v.trim()) return; try { await saveMind({ roots: roots.concat([v]) }); k.flashSaved(true); k.rebuild(); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } } });
    const chooseBtn = window.stromPick ? pushBtn('Choose…', { id: 'mind-root-choose-btn', onClick: async () => { const saved = await window.stromPick.open(); if (saved) k.rebuild(); } }) : null;
    out.push(row('Folders Strom reads:', rl, h('div', { class: 'mind-inline' }, add, addBtn, chooseBtn)));
    out.push(row('', note('Strom reads only these folders (file names and the text of documents, on this Mac). It reads none until you choose. Hidden files, packages, node_modules, .git and build folders are skipped.')));
    // learned working folders (§19.18): suggestions + never-suggest list
    if (typeof ms.suggestFolders === 'boolean') {
      const sug = h('input', { type: 'checkbox', id: 'mind-suggest-folders', checked: ms.suggestFolders });
      sug.addEventListener('change', async () => { try { await saveMind({ suggestFolders: sug.checked }); k.flashSaved(true); } catch (err) { sug.checked = !sug.checked; k.flashSaved(false); toast(errText(err), 'error'); } });
      out.push(row('Suggestions:', h('label', { class: 'set-check', for: 'mind-suggest-folders' }, sug, h('span', { text: 'Suggest folders I work in' }))));
      out.push(row('', note('Strom notices folders you often open or change and asks in the Inbox before watching them. It never adds a folder by itself, and skips ~/Library, hidden, app and Off folders. Turning this off forgets what it noticed.')));
      const never = arr(ms.never);
      const nl = h('div', { class: 'mind-list', id: 'mind-never', role: 'list', 'aria-label': 'Never suggest' });
      for (const x of never) {
        const rm = h('button', { type: 'button', class: 'mind-icon-btn', 'aria-label': 'Allow suggestions for ' + tildify(x), title: 'Allow suggestions again' }, sv('i-close'));
        rm.addEventListener('click', async () => { try { await saveMind({ never: never.filter((y) => y !== x) }); k.flashSaved(true); k.rebuild(); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } });
        nl.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': x }, sv('ft-folder', 'fi'), h('span', { class: 'mind-list-path', text: tildify(x), title: x }), rm));
      }
      if (!never.length) nl.appendChild(h('div', { class: 'mind-dim', text: 'None. “Never for This Folder” in the Inbox adds a folder here.' }));
      out.push(row('Never suggest:', nl));
    }
    out.push(sep());
    // privacy per folder
    let plist = [];
    let pdefault = 'local';
    try { const pd = await API.privacyList(); if (pd && pd.default) pdefault = pd.default; plist = arr(pick(pd, 'folders', 'items', 'privacy')).map((x) => (Array.isArray(x) ? { path: x[0], level: x[1] } : x)); }
    catch (_) {
      const pf = (d && (d.privacy || (d.settings && d.settings.privacy))) || {};
      const fo = pf.folders || pf;
      plist = Object.keys(fo || {}).filter((p) => p.startsWith('/') || p.startsWith('~')).map((p) => ({ path: p, level: fo[p] }));
    }
    const pl = h('div', { class: 'mind-list', id: 'mind-privacy', role: 'list', 'aria-label': 'Privacy per folder' });
    for (const x of plist) {
      const sid = 'mind-priv-' + Math.abs(hash(x.path));
      const s = h('select', { id: sid, class: 'set-select mind-priv-level', 'aria-label': 'Privacy for ' + tildify(x.path) }, LEVELS.map(([v, t]) => h('option', { value: v, text: t })));
      s.value = x.level || 'local';
      s.addEventListener('change', async () => { try { await API.privacy(x.path, s.value); k.flashSaved(true); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } });
      const rm = h('button', { type: 'button', class: 'mind-icon-btn', 'aria-label': 'Use the inherited level for ' + tildify(x.path), title: 'Inherit from the parent folder' }, sv('i-close'));
      rm.addEventListener('click', async () => { try { await API.privacy(x.path, 'inherit'); k.flashSaved(true); k.rebuild(); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } });
      pl.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': x.path, 'data-level': s.value }, sv('ft-folder', 'fi'), h('span', { class: 'mind-list-path', text: tildify(x.path), title: x.path }), s, rm));
    }
    if (!plist.length) pl.appendChild(h('div', { class: 'mind-dim', text: 'All folders use the default: ' + ({ off: 'Off', local: 'Local', cloud: 'Cloud' }[pdefault] || pdefault) + '.' }));
    const pin = h('input', { type: 'text', id: 'mind-priv-path', class: 'set-input', placeholder: '~/Documents/Private', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Folder' });
    const plev = h('select', { id: 'mind-priv-new-level', class: 'set-select', 'aria-label': 'Level' }, LEVELS.map(([v, t]) => h('option', { value: v, text: t })));
    plev.value = 'off';
    const pbtn = pushBtn('Set', { id: 'mind-priv-set', onClick: async () => { const v = pin.value.trim(); if (!v) return; try { await API.privacy(v, plev.value); k.flashSaved(true); k.rebuild(); } catch (err) { k.flashSaved(false); toast(errText(err), 'error'); } } });
    out.push(row('Privacy per folder:', pl, h('div', { class: 'mind-inline mind-wrap' }, pin, plev, pbtn)));
    out.push(row('', note('Inherited by subfolders. Off: never sent to any model and invisible to agents. Local: only models on this Mac. Cloud: cloud providers you enabled.')));
    const mcp = h('input', { type: 'checkbox', id: 'mind-mcp-local', checked: !!(ai.mcp && ai.mcp.allowLocalOnlyForMCP) });
    mcp.addEventListener('change', () => saveAIWith(k, (a) => { a.mcp = Object.assign({}, a.mcp || {}, { allowLocalOnlyForMCP: mcp.checked }); }));
    out.push(row('Agents:', h('label', { class: 'set-check', for: 'mind-mcp-local' }, mcp, h('span', { text: 'Allow MCP clients for local-only folders' }))));
    out.push(row('', note('Off by default: an MCP client may send what it reads to a cloud model.')));
    out.push(sep());
    // load policy
    const lp = ai.loadPolicy || {};
    const mode = h('select', { id: 'mind-load', class: 'set-select' }, [['power-idle', 'On power and when idle'], ['always', 'Always'], ['paused', 'Paused']].map(([v, t]) => h('option', { value: v, text: t })));
    mode.value = lp.mode || 'power-idle';
    mode.addEventListener('change', () => saveAIWith(k, (a) => { a.loadPolicy = Object.assign({}, a.loadPolicy || {}, { mode: mode.value }); }));
    out.push(row(labelFor('Understand files:', 'mind-load'), mode));
    const bat = h('input', { type: 'number', id: 'mind-battery', class: 'set-input mind-num', min: '0', max: '100', step: '5', value: String(lp.batteryThreshold != null ? lp.batteryThreshold : 20) });
    bat.addEventListener('change', () => saveAIWith(k, (a) => { a.loadPolicy = Object.assign({}, a.loadPolicy || {}, { batteryThreshold: Math.max(0, Math.min(100, +bat.value || 0)) }); }));
    out.push(row(labelFor('Stop below battery:', 'mind-battery'), h('div', { class: 'mind-inline' }, bat, h('span', { text: '%' }))));
    const bud = h('input', { type: 'number', id: 'mind-budget', class: 'set-input mind-num', min: '0', step: '100000', value: String(ai.cloudTokenBudget != null ? ai.cloudTokenBudget : 1000000) });
    bud.addEventListener('change', () => saveAIWith(k, (a) => { a.cloudTokenBudget = Math.max(0, Math.round(+bud.value || 0)); }));
    out.push(row(labelFor('Cloud tokens per month:', 'mind-budget'), h('div', { class: 'mind-inline' }, bud, h('span', { class: 'mind-dim', text: '0 = unlimited' }))));
    out.push(sep());
    const rx = pushBtn('Reindex Everything…', { id: 'mind-reindex', onClick: () => reindex() });
    out.push(row('Index:', h('div', { class: 'mind-inline' }, rx, sectionStatusNodeText())));
    return out;
  }
  function sectionStatusNodeText() {
    const s = st.status || {};
    const ix = indexing();
    return h('span', { class: 'mind-dim', id: 'mind-index-state', text: !ix ? '' : ix.busy ? 'Indexing…' : `${num(s.files || 0)} files, ${num(s.entities || 0)} entities, ${num(s.clusters || 0)} clusters` });
  }
  function hash(s) { let x = 0; for (let i = 0; i < s.length; i++) x = (x * 31 + s.charCodeAt(i)) | 0; return x; }
  async function reindex(path) {
    const kit = K();
    const ok = kit ? await kit.confirmDlg({ title: path ? 'Reindex ' + quote(basename(path)) + '?' : 'Reindex everything?', text: 'Strom Mind reads the watched folders again. Your confirmed entities, links and pins are kept.', okLabel: 'Reindex' }) : true;
    if (!ok) return;
    try { await API.reindex(path); toast('Reindexing started'); loadStatus().then(schedulePoll); }
    catch (err) { toast(notAvail(err) ? 'Reindexing isn’t available' : errText(err), 'error'); }
  }
  // ------------------------------------------------------------------ data controls (WP O): Forget this folder, Delete Strom Mind data
  // Neither touches the user's files: they only remove what Strom Mind keeps in its own folder.
  const watchedRoots = () => arr(st.mindSettings && st.mindSettings.roots);
  // a folder Strom Mind reads: a watched folder, a folder inside one, or one that holds one
  function watches(path) {
    if (!path || !available()) return false;
    return watchedRoots().some((r) => path === r || path.startsWith(r + '/') || r.startsWith(path + '/'));
  }
  async function afterDataChange() {
    await loadStatus();
    await Promise.all([loadTree(), loadProposals()]).catch(() => null);
    renderSection();
    updateRelated(true);
  }
  async function forgetFolder(path) {
    const kit = K();
    if (!path || !kit) return false;
    const roots = watchedRoots();
    const inside = !roots.includes(path) && roots.some((r) => path.startsWith(r + '/'));
    const ok = await kit.confirmDlg({
      title: 'Forget ' + quote(basename(path) || path) + '?', path, danger: true, okLabel: 'Forget',
      text: 'Strom Mind forgets everything it knows about the files in this folder: their names, text and passages, links, entities found only there, proposals about them and what the tree learned from them. ' +
        (inside ? 'Strom stops reading this folder; it is listed under Forgotten folders in Settings › Intelligence › Index, where you can read it again.' : 'Strom stops reading this folder.') +
        ' The files themselves are not touched.'
    });
    if (!ok) return false;
    try {
      const r = await API.forget(path);
      if (r && r.settings) st.mindSettings = r.settings;
      const n = (r && +r.files) || 0;
      toast(`Strom Mind forgot ${quote(basename(path) || path)}` + (n ? ` (${num(n)} ${plural(n, 'file')})` : ''), 'success');
      afterDataChange();
      return true;
    } catch (err) { toast(notAvail(err) ? 'Forgetting a folder isn’t available' : 'Couldn’t forget the folder: ' + errText(err), 'error'); return false; }
  }
  async function deleteAllData() {
    const kit = K();
    if (!kit) return false;
    let pick = true;
    try { const rd = await API.roots(); pick = !!(rd && rd.pick); } catch (_) { /* the app's wording */ }
    const ok = await kit.confirmDlg({
      title: 'Delete all Strom Mind data?', danger: true, okLabel: 'Delete Data',
      text: 'Strom Mind deletes everything it has stored on this Mac: the index of your files, their text and passages, entities, links, proposals, ' +
        (modelsOn() ? 'chat history, the model request log ' : '') + 'and what the tree learned. ' +
        (pick ? 'The folder choice is reset too: Strom reads no folder until you choose again. ' : 'The folder choice goes back to the default folders. ') +
        'Your files are not touched; privacy levels and model settings are kept. This can’t be undone.'
    });
    if (!ok) return false;
    if (window.stromTree && stromTree.isOpen && stromTree.isOpen()) stromTree.close();   // it would keep what it learned
    try {
      const r = await API.deleteAll();
      st.mindSettings = (r && r.settings) || null;
      toast(pick ? 'Strom Mind data deleted. Choose the folders Strom reads when you want it to read again.' : 'Strom Mind data deleted', 'success');
      afterDataChange();
      return true;
    } catch (err) { toast(notAvail(err) ? 'Deleting Strom Mind data isn’t available' : 'Couldn’t delete Strom Mind data: ' + errText(err), 'error'); return false; }
  }
  // Settings › Intelligence › Index: the folders with Forget…, forgotten folders with Read Again, Delete Strom Mind Data…
  async function dataRows(k) {
    const { row, note, sep, pushBtn } = k;
    let rd = null;
    try { rd = await API.roots(); } catch (err) { if (notAvail(err)) return []; }
    const ms = (rd && rd.settings) || st.mindSettings || {};
    st.mindSettings = ms;
    const out = [sep()];
    const roots = arr(ms.roots);
    const list = h('div', { class: 'mind-list', id: 'mind-forget-roots', role: 'list', 'aria-label': 'Folders Strom reads' });
    for (const r of roots) {
      const b = h('button', { type: 'button', class: 'set-mini mind-forget-btn', 'data-path': r, 'aria-label': 'Forget ' + tildify(r), title: 'Forget what Strom Mind knows about this folder and stop reading it' }, 'Forget…');
      b.addEventListener('click', async () => { if (await forgetFolder(r)) k.rebuild(); });
      list.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': r }, sv('ft-folder', 'fi'), h('span', { class: 'mind-list-path', text: tildify(r), title: r }), b));
    }
    if (!roots.length) list.appendChild(h('div', { class: 'mind-dim', text: 'No folders: Strom reads nothing.' }));
    const choose = window.stromPick ? pushBtn('Choose…', { id: 'mind-index-choose-btn', onClick: async () => { if (await window.stromPick.open()) { afterDataChange(); k.rebuild(); } } }) : null;
    out.push(row('Folders Strom reads:', list, choose));
    // folders forgotten inside a watched folder are on the ignore list as "<folder>/**"
    const ignores = arr(ms.ignores);
    const forgotten = ignores.filter((x) => x.startsWith('/') && x.endsWith('/**')).map((x) => x.slice(0, -3));
    if (forgotten.length) {
      const fl = h('div', { class: 'mind-list', id: 'mind-forgotten', role: 'list', 'aria-label': 'Forgotten folders' });
      for (const x of forgotten) {
        const b = h('button', { type: 'button', class: 'set-mini mind-read-again-btn', 'data-path': x, 'aria-label': 'Read ' + tildify(x) + ' again' }, 'Read Again');
        b.addEventListener('click', async () => {
          try { await saveMind({ ignores: ignores.filter((y) => y !== x + '/**') }); k.flashSaved(true); toast('Strom reads ' + quote(basename(x)) + ' again'); afterDataChange(); k.rebuild(); }
          catch (err) { k.flashSaved(false); toast(errText(err), 'error'); }
        });
        fl.appendChild(h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': x }, sv('ft-folder', 'fi'), h('span', { class: 'mind-list-path', text: tildify(x), title: x }), b));
      }
      out.push(row('Forgotten folders:', fl));
    }
    out.push(row('', note('Forget: Strom Mind forgets what it learned from the files in a folder (names, text, links, proposals) and stops reading it. The files are not touched. Folders in the sidebar and in the file list offer it in their context menu too.')));
    out.push(sep());
    const del = pushBtn('Delete Strom Mind Data…', { id: 'mind-delete-all', cls: 'danger', onClick: async () => { if (await deleteAllData()) k.rebuild(); } });
    out.push(row('Strom Mind data:', del));
    out.push(row('', note('Deletes everything Strom Mind keeps on this Mac and starts it again, empty. Your files, privacy levels and model settings are kept. Strom Mind’s index is not part of Time Machine backups.')));
    return out;
  }
  // Agents: MCP config snippet, Copy, "Add to Claude Desktop" (§19.7, contract §19.15)
  async function subAgents(k) {
    const { row, note, sep, copyable, pushBtn } = k;
    // the real server path comes from the dry run of "Add to Claude Desktop" (nothing is written)
    let cfg = null;
    try { cfg = await API.claudeDesktop({ dryRun: true }); } catch (_) { cfg = null; }
    let scope = null;
    try { scope = await API.scope(); } catch (_) { scope = null; }
    const bin = (cfg && (cfg.command || cfg.binary)) || '/Applications/Strom.app/Contents/MacOS/strom-server';
    const args = (cfg && Array.isArray(cfg.args) && cfg.args) || ['--mcp'];
    const desktop = (cfg && (cfg.claudeDesktop || cfg.desktopSnippet)) || JSON.stringify({ mcpServers: { strom: { command: bin, args } } }, null, 2);
    const code = (cfg && (cfg.claudeCode || cfg.claudeCodeCommand)) || `claude mcp add strom -- ${bin.includes(' ') ? JSON.stringify(bin) : bin} ${args.join(' ')}`;
    const out = [];
    out.push(row('', h('p', { class: 'mind-agents-intro', text: 'Claude and other agents can search, explain and pack your files through Strom’s MCP server. Agents can only read and propose — you accept changes here.' })));
    out.push(row('Claude Code:', copyableCode(code, 'mind-mcp-code', copyable)));
    out.push(row('Claude Desktop:', copyableCode(typeof desktop === 'string' ? desktop : JSON.stringify(desktop, null, 2), 'mind-mcp-desktop', copyable, true)));
    const add = pushBtn('Add to Claude Desktop…', { id: 'mind-mcp-add', onClick: () => addToClaudeDesktop(k) });
    out.push(row('', add));
    out.push(row('', note('Edits ~/Library/Application Support/Claude/claude_desktop_config.json after showing you the change; a backup is written first.')));
    if (window.StromChat && window.StromChat.agentsRows) { try { out.push(...(await window.StromChat.agentsRows(k, { saveAIWith, aiSettings }))); } catch (_) { /* optional */ } }   // §20.4 strom_chat
    out.push(sep());
    // §19.15 scope: allRoots = every watched root with {level, visible}
    const all = scope ? (arr(scope.allRoots).length ? arr(scope.allRoots) : arr(scope.roots).map((r) => Object.assign({ visible: true }, r))) : [];
    const LV = { off: 'Off', local: 'Local', cloud: 'Cloud' };
    out.push(row('Visible to agents:', scope ? (all.length ? h('div', { class: 'mind-list', id: 'mind-mcp-scope', role: 'list', 'aria-label': 'Watched folders and whether agents see them' },
      all.map((r) => h('div', { class: 'mind-list-row', role: 'listitem', 'data-path': r.path, 'data-visible': r.visible ? 'true' : 'false' }, sv('ft-folder', 'fi'),
        h('span', { class: 'mind-list-path', text: tildify(r.path), title: r.path }), h('span', { class: 'mind-dim', text: LV[r.level] || r.level || '' }),
        statusBadge(!!r.visible, r.visible ? 'Visible' : 'Hidden')))) : note('No watched folders.')) : note('Unknown.')));
    if (scope && all.length && !all.some((r) => r.visible)) out.push(row('', note('Agents see nothing until you set a watched folder to Cloud or allow local-only folders in Privacy & Load.')));
    out.push(row('', note('Only watched folders. Folders with privacy Off are always invisible; Local folders only if allowed in Privacy & Load.')));
    return out;
  }
  function copyableCode(text, id, copyable, multi) {
    if (!multi && copyable) return copyable(text, id);
    const pre = h('pre', { class: 'mind-code', id, text });
    const b = h('button', { type: 'button', class: 'set-mini', id: id + '-copy', title: 'Copy', 'aria-label': 'Copy Claude Desktop configuration' }, h('span', { text: 'Copy' }));
    b.addEventListener('click', async () => { const ok = await copyText(text); toast(ok ? 'Copied' : 'Couldn’t copy to the clipboard', ok ? 'success' : 'error'); });
    return h('div', { class: 'set-codebox mind-codebox' }, pre, b);
  }
  async function addToClaudeDesktop(k) {
    const kit = K();
    let plan;
    try { plan = await API.claudeDesktop({ dryRun: true }); }
    catch (err) { toast(notAvail(err) ? 'Adding to Claude Desktop isn’t available on this system — copy the configuration instead.' : errText(err), 'error'); return; }
    // §19.15: {path, exists, before, after, diff ("  "/"- "/"+ " lines), unchanged, command, args}
    const diff = (plan && (plan.diff || plan.after)) || '';
    const path = (plan && plan.path) || '~/Library/Application Support/Claude/claude_desktop_config.json';
    if (plan && plan.unchanged) { toast('Claude Desktop already uses Strom — nothing to change', 'success'); return; }
    const ok = await kit.confirmDlg({
      title: 'Add Strom to Claude Desktop?',
      text: (plan && plan.exists ? `Strom will change ${tildify(path)}. A backup is written first; nothing else in the file changes.` : `Strom will create ${tildify(path)}.`) + ' Restart Claude Desktop afterwards.',
      code: String(diff).slice(0, 8000), codeLabel: 'Change to the Claude Desktop configuration', okLabel: 'Add'
    });
    if (!ok) return;
    try {
      const r = await API.claudeDesktop({ apply: true });
      toast(r && r.unchanged ? 'Claude Desktop already uses Strom' : 'Added to Claude Desktop' + (r && r.backup ? ' (backup: ' + basename(r.backup) + ')' : '') + ' — restart Claude Desktop to use it', 'success');
      k.flashSaved(true);
    } catch (err) { toast('Couldn\u2019t change the Claude Desktop configuration: ' + errText(err), 'error'); }
  }
  // transparency log viewer (§19.8)
  async function subLog(k) {
    const { row, note } = k;
    let d;
    try { d = await API.log({ limit: 200 }); }
    catch (err) { return [row('', note(notAvail(err) ? 'The transparency log isn’t available.' : 'Couldn’t load the log: ' + errText(err)))]; }
    const items = arr(Array.isArray(d) ? d : pick(d, 'items', 'entries', 'log')).slice(0, 200);
    const filter = h('input', { type: 'search', id: 'mind-log-filter', class: 'set-input', placeholder: 'Filter by file, model or task', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Filter the log' });
    const refresh = h('button', { type: 'button', class: 'set-push', id: 'mind-log-refresh' }, 'Refresh');
    refresh.addEventListener('click', () => k.rebuild());
    const tbl = h('table', { class: 'mind-table mind-log', id: 'mind-log-table', 'aria-label': 'Model requests' },
      h('thead', null, h('tr', null, ['Time', 'Provider', 'Model', 'Task', 'Files', 'Sent'].map((t) => h('th', { text: t })))));
    const tb = h('tbody');
    const rows = items.map((x) => {
      const paths = arr(x.paths);
      const left = x.cloud === true || (!!x.locality && x.locality !== 'this-mac');
      const tr = h('tr', { class: 'mind-log-row' + (x.ok === false ? ' bad' : '') + (x.cloud ? ' cloud' : '') + (left ? ' left' : ''), 'data-task': x.task || '' },
        h('td', { text: x.time ? fmtDate(toMs(x.time)) : '' }),
        h('td', { title: left ? 'This request left this Mac' : '' }, (PROV_LABEL[x.provider] || x.provider || '') + (x.cloud ? ' ☁' : ''), left ? h('span', { class: 'mind-left', text: ' · left this Mac' }) : null),
        h('td', null, h('code', { text: x.model || '' })),
        h('td', { text: TASK_LABEL[x.task] || x.task || '' }),
        h('td', { class: 'mind-log-paths', title: paths.join('\n') || '', text: paths.length ? basename(paths[0]) + (paths.length > 1 ? ` +${paths.length - 1}` : '') : '—' }),
        h('td', { text: x.bytes != null ? fmtSize(x.bytes) : '' }));
      tr._text = [x.provider, x.model, x.task, ...paths].join(' ').toLowerCase();
      return tr;
    });
    tb.append(...rows);
    if (!rows.length) tb.appendChild(h('tr', null, h('td', { colspan: '6', class: 'mind-dim', text: 'No model requests yet.' })));
    tbl.appendChild(tb);
    filter.addEventListener('input', () => { const q = filter.value.trim().toLowerCase(); for (const r of rows) r.hidden = !!q && !r._text.includes(q); });
    return [
      row('', note('Every request Strom sends to a model: when, where, which files and how much text. Folders with privacy Off never appear here.')),
      row('', h('div', { class: 'mind-inline' }, filter, refresh, h('span', { class: 'mind-dim', text: `${items.length} ${plural(items.length, 'request')}` }))),
      h('div', { class: 'mind-log-wrap' }, tbl)
    ];
  }

  // ------------------------------------------------------------------ commands (app.js run('mind-*'))
  function command(id, ctx) {
    ctx = ctx || {};
    switch (id) {
      case 'related': toggleRelated(); break;
      case 'inbox': openInbox(); break;
      case 'ask': {
        if (!available()) { toast('Ask needs Strom Mind', 'error'); break; }
        const ab = $('#search-scope .scope-opt[data-scope="ask"]');
        if (has('focusSearch')) S().focusSearch(ab && ab.hidden ? 'meaning' : 'ask');   // no models: Ask is Meaning
        break;
      }
      case 'pack': if (!modelsOn()) { toast('Context packs are for agents, which this version of Strom doesn’t have', 'info'); break; } openPack({ entries: ctx.entries }); break;
      case 'garden': if (!modelsOn()) { toast('The gardener needs a language model, which this version of Strom doesn’t have', 'info'); break; } runGardener(); break;
      case 'settings': if (has('openTool')) S().openTool('settings', { pane: 'intelligence' }); break;
      case 'why': openWhy(ctx.entries); break;
      case 'reindex': reindex(); break;
      case 'forget': { const e = (ctx.entries || [])[0]; const p = ctx.path || (e && e.isDir ? e.path : ''); if (p) forgetFolder(p); break; }
      case 'delete-data': deleteAllData(); break;
      case 'meetings': if (window.StromConnections) window.StromConnections.openMeetings(); break;   // §19.20
      default: break;
    }
  }

  // ------------------------------------------------------------------ SSE (§19.10 {type:"mind", what})
  let graphTimer = 0, graphFirst = 0;
  document.addEventListener('strom:mind', (e) => {
    const m = e.detail || {};
    const what = m.what || '';
    if (what === 'progress' || what === 'status') { if (m.status) st.status = m.status; loadStatus().then(() => { renderSectionStatus(); schedulePoll(); }); }
    else if (what === 'proposals') loadProposals();
    else if (what === 'graph') {
      clearTimeout(graphTimer);
      if (!graphFirst) graphFirst = Date.now();
      // debounce 400 ms, but never starve: refresh at the latest 2 s after the first of a burst of events
      graphTimer = setTimeout(async () => { graphFirst = 0; await loadTree(); renderSection(); updateRelated('graph'); }, Math.max(0, Math.min(400, graphFirst + 2000 - Date.now())));
    } else if (what === 'pull' && m.pull && m.pull.model) {
      const p = st.pulls.get(m.pull.model);
      if (p && !p.done) { applyPull(p, m.pull); document.dispatchEvent(new CustomEvent('strom:mind-pull', { detail: { model: m.pull.model } })); }
      if (m.pull.state !== 'running') loadModels().then(() => { if (needsOnboarding()) renderSection(); });
    } else if (what === 'models') { loadModels().then(() => { if (needsOnboarding()) renderSection(); }); }
    else if (what === 'ollama') {   // 1.0.1: start/stop progress and outcome
      if (st.models && m.ollama) st.models.ollama = m.ollama;
      loadModels().then(() => { ollamaChanged(); watchOllama(); });
    }
  });

  // toolbar badge
  document.addEventListener('click', (e) => { if (e.target.closest && e.target.closest('#mind-inbox-btn')) openInbox(); });

  // dialogs for the palette / native menus
  function registerDialogs() {
    const t = T();
    if (!t || typeof t.register !== 'function') return;
    t.register('mind-inbox', () => openInbox());
    t.register('mind-pack', (o) => openPack(o || {}));
    t.register('mind-why', (o) => openWhy(o && o.entries));
    t.register('mind-rename', (o) => { const n = o && nodeById.get(o.id); if (n) renameNode(n); });
  }

  // ------------------------------------------------------------------ init
  async function init() {
    registerDialogs();
    try { if (S().whenReady) await S().whenReady; } catch (_) { /* ignore */ }
    try { const sys = await call('GET', '/api/system'); st.noModels = !!(sys && sys.models === false); } catch (_) { st.noModels = true; }
    if (st.related) { const p = relPanel(); if (p) { p.hidden = false; $('#main').classList.add('with-related'); } }
    await loadStatus();
    if (st.avail) { API.roots().then((r) => { st.mindSettings = r && r.settings; }).catch(() => null); schedulePoll(); updateRelated(true); }
    else if (st.related) updateRelated(true);
  }

  window.StromMind = {
    available, navSection, navActivate, navKey, navMenu, command, ask, restore, settingsPane,
    openEntity, openCluster, openInbox, openPack, openWhy, toggleRelated, runGardener, toEntry, renderSection,
    models: () => st.models, loadModels, hasModels: modelsOn,
    watches, forgetFolder, deleteAllData,   // WP O data controls
    // for the chat model chip: 'running' | 'installed' | 'missing' | 'unreachable' | 'off' | …, and whether a model is downloaded
    ollamaState: () => { try { return ollamaUIState(modelsInfo()); } catch (_) { return 'unknown'; } },
    modelInstalled: (name) => { try { const mi = modelsInfo(); return mi.installedModels.some((x) => x.name === name || x.name === name + ':latest'); } catch (_) { return true; } },
    settingsSub: (id) => { setSub = id; lsSet('setSub', id); },   // §20.5: open Settings › Intelligence at a sub-pane
    // for tests / debugging
    _state: st, _reload: async () => { await loadStatus(); await Promise.all([loadTree(), loadProposals(), loadModels()]); renderSection(); }
  };
  init();
})();
