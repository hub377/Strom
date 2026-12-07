/* Strom 1.1 — Chat with your files (DESIGN §20.5, contracts §20.8).
   Plain JS, CSP-safe (DOM APIs only, no innerHTML with data, no inline handlers). Streams answers from
   POST /api/mind/chat (text/event-stream, read with fetch + ReadableStream because EventSource can't POST),
   renders clickable citations [n] that open the file in a tab at the cited passage, a sources list,
   scope chip, model indicator, history, and the Settings › Intelligence › Index sub-pane.
   Everything degrades to a "not available" state when the backend doesn't answer (404/405/501). */
(function () {
  'use strict';

  // ------------------------------------------------------------------ helpers
  const S = () => window.strom || {};
  const has = (n) => typeof S()[n] === 'function';
  const M = () => window.StromMind || null;
  const K = () => (window.StromTools && window.StromTools.kit) || null;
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
  const toast = (m, k) => { if (has('toast')) S().toast(m, k || 'info'); };
  const announce = (m) => { if (has('announce')) S().announce(m); };
  const basename = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i >= 0 ? s.slice(i + 1) : s; };
  const dirname = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i > 0 ? s.slice(0, i) : '/'; };
  const tildify = (p) => { const home = has('home') ? S().home() : ''; return home && p && (p === home || p.startsWith(home + '/')) ? '~' + p.slice(home.length) : (p || ''); };
  const plural = (n, one, many) => (n === 1 ? one : (many || one + 's'));
  const quote = (s) => '“' + s + '”';
  const arr = (v) => (Array.isArray(v) ? v : []);
  const NF = (() => { try { return new Intl.NumberFormat(navigator.language || 'en-US'); } catch (_) { return null; } })();
  const num = (n) => (NF ? NF.format(n) : String(n));
  const lsGet = (k, d) => { try { const v = localStorage.getItem('strom.chat.' + k); return v === null ? d : JSON.parse(v); } catch (_) { return d; } };
  const lsSet = (k, v) => { try { localStorage.setItem('strom.chat.' + k, JSON.stringify(v)); } catch (_) { /* ignore */ } };
  const fmtWhen = (ms) => (!ms ? '' : has('formatDateRelative') ? S().formatDateRelative(ms) : has('formatDate') ? S().formatDate(ms) : new Date(ms).toLocaleString());
  async function copyText(text) {
    const kit = K();
    if (kit && kit.copyText) return kit.copyText(text);
    try { await navigator.clipboard.writeText(text); return true; } catch (_) { return false; }
  }

  // ------------------------------------------------------------------ API (§20.8)
  const UNAVAILABLE = new Set([404, 405, 501]);
  const notAvail = (err) => !!(err && UNAVAILABLE.has(err.status) && !(err.data && err.data.error && !/unknown endpoint|not found|method/i.test(err.data.error)));
  const errText = (err) => (err && err.message) || String(err);
  async function call(method, path, body) {
    if (!has('api')) throw Object.assign(new Error('Strom isn’t ready'), { status: 0 });
    return S().api(method, path, body);
  }
  const qs = (o) => { const p = new URLSearchParams(); for (const k in o) if (o[k] !== undefined && o[k] !== null && o[k] !== '') p.set(k, o[k]); const s = p.toString(); return s ? '?' + s : ''; };
  const API = {
    chats: () => call('GET', '/api/mind/chats'),
    chat: (id) => call('GET', '/api/mind/chats/' + encodeURIComponent(id)),
    del: (id) => call('DELETE', '/api/mind/chats/' + encodeURIComponent(id)),
    clear: () => call('POST', '/api/mind/chats/clear', {}),
    status: () => call('GET', '/api/mind/index/status'),
    rebuild: (path) => call('POST', '/api/mind/index/rebuild', path ? { path } : {}),
    passage: (o) => call('GET', '/api/mind/passage' + qs(o)),
    info: (path) => call('GET', '/api/info' + qs({ path })),
    // 1.1.1
    suggestions: (folder, paths) => { const p = new URLSearchParams(); if (folder) p.set('folder', folder); for (const x of paths || []) p.append('paths', x); const q = p.toString(); return call('GET', '/api/mind/chat/suggestions' + (q ? '?' + q : '')); },
    attachment: (path) => call('GET', '/api/mind/chat/attachment' + qs({ path })),
    indexFolder: (path) => call('POST', '/api/mind/index/folder', { path })
  };

  // POST /api/mind/chat {stream:true} → text/event-stream frames `event: <name>\ndata: <json>\n\n` (§20.8)
  async function streamChat(body, onEvent, signal) {
    const tok = has('token') ? S().token() : '';
    const res = await fetch('/api/mind/chat', {
      method: 'POST', cache: 'no-store', signal,
      headers: { 'X-Strom-Token': tok, 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify(body)
    });
    if (!res.ok) {
      let j = null;
      try { j = await res.json(); } catch (_) { /* not JSON */ }
      throw Object.assign(new Error((j && j.error) || `Server error (${res.status})`), { status: res.status, data: j });
    }
    const ct = res.headers.get('Content-Type') || '';
    if (!/text\/event-stream/i.test(ct) || !res.body || !res.body.getReader) { onEvent('done', await res.json()); return; }
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    const dispatch = (block) => {
      let ev = 'message';
      const data = [];
      for (const line of block.split(/\r\n|\r|\n/)) {
        if (!line || line.charCodeAt(0) === 58) continue;    // ':' comment (ping)
        const c = line.indexOf(':');
        const f = c < 0 ? line : line.slice(0, c);
        let v = c < 0 ? '' : line.slice(c + 1);
        if (v.charCodeAt(0) === 32) v = v.slice(1);
        if (f === 'event') ev = v; else if (f === 'data') data.push(v);
      }
      if (!data.length) return;
      const raw = data.join('\n');
      let obj;
      try { obj = JSON.parse(raw); } catch (_) { obj = raw; }
      onEvent(ev, obj);
    };
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let m;
      while ((m = /\r\n\r\n|\n\n|\r\r/.exec(buf))) { const block = buf.slice(0, m.index); buf = buf.slice(m.index + m[0].length); dispatch(block); }
    }
    buf += dec.decode();
    if (buf.trim()) dispatch(buf);
  }

  // ------------------------------------------------------------------ locations ("page:4" → "p. 4" / "page 4")
  function locParts(loc) {
    const s = String(loc || '');
    const i = s.indexOf(':');
    return i < 0 ? { kind: '', value: s } : { kind: s.slice(0, i), value: s.slice(i + 1) };
  }
  function locLabel(src) {
    if (src && src.locLabel) return src.locLabel;
    const { kind, value } = locParts(src && src.loc);
    if (!value) return '';
    return kind === 'page' ? 'p. ' + value : kind === 'sheet' ? 'Sheet ' + value : kind === 'slide' ? 'Slide ' + value : kind === 'heading' ? '§ ' + value : value;
  }
  function locSpoken(src) {
    const { kind, value } = locParts(src && src.loc);
    if (!value) return '';
    return kind === 'page' ? 'page ' + value : kind === 'sheet' ? 'sheet ' + value : kind === 'slide' ? 'slide ' + value : kind === 'heading' ? 'section ' + value : value;
  }
  const srcName = (src) => (src && (src.name || basename(src.path))) || 'Source';
  const citeLabel = (src, n) => `Source ${n}: ${srcName(src)}${locSpoken(src) ? ', ' + locSpoken(src) : ''}`;
  const PROV = { ollama: 'Ollama', apple: 'Apple on-device', 'openai-compatible': 'OpenAI-compatible', anthropic: 'Claude', openai: 'OpenAI', lexical: 'Built-in', extractive: 'No model' };
  const CLOUD = new Set(['anthropic', 'openai']);

  // ------------------------------------------------------------------ state
  const st = {
    avail: null,              // null = unknown, true/false after probing /api/mind/chats
    open: lsGet('open', false),
    convId: null,
    title: '',
    turns: [],                // {q, scope, answer, sources[], citations[], model, provider, extractive, skipped, note, fallback, terms, streaming, done, error, stopped}
    scope: null,              // {kind, value?, paths?, label}
    scopeChosen: false,       // the user picked a scope in this conversation
    streaming: null,          // {ctl, turn}
    historyOpen: false,
    keepHistory: true,
    built: false,
    attachments: [],          // 1.1.1: [{path, name, isDir, info?}] — while any, the scope is these paths (folders recursive)
    suggSeq: 0
  };
  const available = () => st.avail === true;
  const panel = () => $('#chat');
  const isOpen = () => { const p = panel(); return !!(p && !p.hidden); };

  // ------------------------------------------------------------------ scope (§20.5: All / This folder / Selection / entity / cluster)
  // default scope (1.1.1): the entity / cluster / Ask view; else the folder in view ("This folder", recursive);
  // All files only when nothing specific is shown (Home, a volume root, other virtual views)
  function contextScope() {
    const v = has('virtual') ? S().virtual() : null;
    if (v && v.kind === 'entity') return { kind: 'entity', value: v.entityName || v.name, label: v.entityName || v.name };
    if (v && v.kind === 'cluster') return { kind: 'cluster', value: v.clusterId, label: v.name };
    if (v && v.kind === 'ask' && v.q) return { kind: 'ask', value: v.q, label: 'Ask: ' + v.q };
    if (v) return { kind: 'all', label: 'All files' };
    const f = folderScope();
    if (f && !homeLike(f.value)) return f;
    return { kind: 'all', label: 'All files' };
  }
  function homeLike(p) {
    const home = has('home') ? S().home() : '';
    return !p || p === '/' || p === home || p === '/Users' || p === '/Volumes' || /^\/Volumes\/[^/]+$/.test(p);
  }
  // the folder in view (sent as a hint: the server finds files the question names there)
  function viewFolder() {
    const v = has('virtual') ? S().virtual() : null;
    if (v) return '';
    const f = folderScope();
    return f ? f.value : '';
  }
  function folderScope() {
    const cur = has('current') ? S().current() : '';
    if (!cur || cur.charAt(0) !== '/' || (has('isArchivePath') && S().isArchivePath(cur))) return null;
    return { kind: 'folder', value: cur, label: 'This folder: ' + (basename(cur) || cur) };
  }
  function selectionScope(entries) {
    const sel = (entries || (has('selection') ? S().selection() : [])).filter((e) => e && e.path && !(has('isArchivePath') && S().isArchivePath(e.path)));
    if (!sel.length) return null;
    return { kind: 'selection', paths: sel.map((e) => e.path).slice(0, 500), label: sel.length === 1 ? 'Selection: ' + sel[0].name : `Selection: ${sel.length} items` };
  }
  function attachScope() {
    const a = st.attachments;
    if (!a.length) return null;
    return { kind: 'selection', paths: a.map((x) => x.path), label: a.length === 1 ? 'Attached: ' + a[0].name : `Attached: ${a.length} items`, attached: true };
  }
  const effScope = () => attachScope() || st.scope || { kind: 'all', label: 'All files' };
  function scopeBody(sc) {
    sc = sc || effScope();
    if (sc.kind === 'all') return { kind: 'all' };
    if (sc.kind === 'selection') return { kind: 'selection', paths: sc.paths || [] };
    return { kind: sc.kind, value: sc.value };
  }
  const SCOPE_ICON = { all: 'i-mind', folder: 'i-folder-line', selection: 'i-check', entity: 'i-entity', cluster: 'i-cluster', ask: 'i-sparkle' };
  function setScope(sc, chosen) {
    st.scope = sc || { kind: 'all', label: 'All files' };
    if (chosen) st.scopeChosen = true;
    renderScope();
  }
  function renderScope() {
    const b = $('#chat-scope');
    if (!b) return;
    const sc = effScope();
    b.dataset.kind = sc.attached ? 'attached' : sc.kind;
    b.textContent = '';
    b.append(sv(SCOPE_ICON[sc.kind] || 'i-mind'), h('span', { class: 'chat-chip-label', text: sc.label || 'All files' }), sv('i-chev-down', 'i chat-chip-caret'));
    b.setAttribute('aria-label', 'Search in: ' + (sc.label || 'All files') + '. Change scope');
    b.title = sc.attached ? 'Answers come only from the attached files (folders with their subfolders). Remove the attachments to choose another scope.' :
      sc.kind === 'folder' ? 'Only files in ' + tildify(sc.value) + ' (and its subfolders)' : sc.kind === 'selection' ? (sc.paths || []).map(tildify).slice(0, 8).join('\n') : 'Which files Strom answers from';
  }
  function scopeMenu(btn) {
    if (!has('menu')) return;
    const opts = [{ kind: 'all', label: 'All files' }];
    const f = folderScope(); if (f) opts.push(f);
    const s = selectionScope(); if (s) opts.push(s);
    const c = contextScope(); if (c.kind !== 'all' && !opts.some((o) => sameScope(o, c))) opts.push(c);
    const att = attachScope();
    const cur = att || st.scope || opts[0];
    if (!att && !opts.some((o) => sameScope(o, cur))) opts.push(cur);
    const r = btn.getBoundingClientRect();
    const items = [{ title: 'Answer from' }];
    if (att) items.push({ action: 'scope-attached', label: att.label, checked: true, data: { kind: 'attached' } });
    items.push(...opts.map((o) => ({ action: 'scope-' + o.kind, label: o.label, checked: !att && sameScope(o, cur), data: { kind: o.kind } })));
    S().menu(items, r.left, r.bottom + 4, (it) => {
      if (it.action === 'scope-attached') { setTimeout(() => btn.focus(), 0); return; }
      const o = opts.find((x) => 'scope-' + x.kind === it.action && x.label === it.label) || opts.find((x) => 'scope-' + x.kind === it.action);
      if (o) { if (st.attachments.length) clearAttachments(true); setScope(o, true); announce('Scope: ' + o.label); }
      setTimeout(() => btn.focus(), 0);
    });
  }
  const sameScope = (a, b) => !!(a && b && a.kind === b.kind && (a.value || '') === (b.value || '') && (a.paths || []).join('\n') === (b.paths || []).join('\n'));

  // ------------------------------------------------------------------ model indicator
  function modelText(turn) {
    if (turn && turn.done) {
      if (turn.extractive) return { text: 'No model — passages only', title: turn.fallback ? 'Passages only: ' + turn.fallback : 'Answered with the most relevant passages, without a model', none: true };
      if (turn.model || turn.provider) return { text: (PROV[turn.provider] || turn.provider || '') + (turn.model ? ' · ' + turn.model : ''), title: 'Answered by ' + (PROV[turn.provider] || turn.provider) + (CLOUD.has(turn.provider) ? ' (cloud)' : ' (on this Mac)'), cloud: CLOUD.has(turn.provider) };
    }
    const m = M() && M().models ? M().models() : null;
    if (m && m.useModels === false) return { text: 'No model — passages only', title: '“Use AI models” is off in Settings › Intelligence', none: true };
    const chain = m && m.routing ? arr(m.routing.chat).length ? arr(m.routing.chat) : arr(m.routing.ask) : [];
    const first = chain.find((x) => x && x.provider) || null;
    if (!m) return { text: '', title: '' };
    if (!first || first.provider === 'lexical') return { text: 'No model — passages only', title: 'No chat model is set up: answers show the most relevant passages', none: true };
    if (first.provider === 'ollama' && M() && M().ollamaState) {
      // the chip says what will really answer: not installed / not running / model not downloaded
      const os = M().ollamaState();
      if (os === 'missing') return { text: 'No model — Ollama isn’t installed', title: 'Answers show the most relevant passages until Ollama is installed', none: true };
      if (os === 'installed' || os === 'unreachable' || os === 'stopping') return { text: 'No model — Ollama isn’t running', title: 'Answers show the most relevant passages until Ollama is running', none: true };
      if (os === 'running' && first.model && M().modelInstalled && !M().modelInstalled(first.model)) return { text: 'No model — ' + first.model + ' isn’t downloaded', title: 'Download the model in Settings › Intelligence › Models', none: true };
    }
    return { text: (PROV[first.provider] || first.provider) + (first.model ? ' · ' + first.model : ''), title: 'Chat answers come from ' + (PROV[first.provider] || first.provider) + (first.cloud ? ' (cloud)' : ' (on this Mac)'), cloud: !!first.cloud };
  }
  function renderModel() {
    const el = $('#chat-model');
    if (!el) return;
    const last = st.turns.length ? st.turns[st.turns.length - 1] : null;
    const m = modelText(last && last.done ? last : null);
    el.textContent = '';
    el.classList.toggle('none', !!m.none);
    el.classList.toggle('cloud', !!m.cloud);
    if (m.text) el.append(h('span', { class: 'chat-model-dot', 'aria-hidden': 'true' }), h('span', { text: (m.cloud ? '☁ ' : '') + m.text }));
    el.title = m.title || '';
    el.setAttribute('aria-label', m.text ? 'Model: ' + m.text : 'Model unknown');
  }

  // ------------------------------------------------------------------ the panel
  function build() {
    const p = panel();
    if (!p || st.built) return;
    st.built = true;
    p.textContent = '';
    const histBtn = h('button', { type: 'button', class: 'mind-icon-btn chat-head-btn', id: 'chat-history-btn', 'aria-label': 'Chat history', title: 'History', 'aria-expanded': 'false', 'aria-controls': 'chat-history' }, sv('i-history'));
    const newBtn = h('button', { type: 'button', class: 'mind-icon-btn chat-head-btn', id: 'chat-new', 'aria-label': 'New chat', title: 'New chat' }, sv('i-plus'));
    const closeBtn = h('button', { type: 'button', class: 'mind-icon-btn chat-head-btn', id: 'chat-close', 'aria-label': 'Close Chat', title: 'Close (⌥⌘J)' }, sv('i-close'));
    histBtn.addEventListener('click', () => toggleHistory());
    newBtn.addEventListener('click', () => newChat(true));
    closeBtn.addEventListener('click', () => toggle(false));
    const head = h('div', { class: 'chat-head' }, h('div', { class: 'rel-title chat-title' }, sv('i-chat'), h('h2', { id: 'chat-title', text: 'Chat' })), histBtn, newBtn, closeBtn);
    const scope = h('button', { type: 'button', class: 'chat-chip', id: 'chat-scope', 'aria-haspopup': 'menu' });
    scope.addEventListener('click', () => scopeMenu(scope));
    scope.addEventListener('keydown', (e) => { if (e.key === 'ArrowDown') { e.preventDefault(); scopeMenu(scope); } });
    const bar = h('div', { class: 'chat-bar' }, scope, h('span', { class: 'chat-model', id: 'chat-model', role: 'note' }));
    const hist = h('section', { class: 'chat-history', id: 'chat-history', 'aria-label': 'Chat history', role: 'region', hidden: true });
    const log = h('div', { class: 'chat-log', id: 'chat-log', role: 'log', 'aria-live': 'polite', 'aria-relevant': 'additions', 'aria-label': 'Conversation', tabindex: '0' });
    const input = h('textarea', { id: 'chat-input', class: 'chat-input', rows: '1', placeholder: 'Ask about your files…', 'aria-label': 'Ask about your files', spellcheck: 'true', autocomplete: 'off' });
    const send = h('button', { type: 'submit', class: 'chat-send', id: 'chat-send', 'aria-label': 'Send question', title: 'Ask (Return)' }, sv('i-send'));
    const stop = h('button', { type: 'button', class: 'chat-send chat-stop', id: 'chat-stop', 'aria-label': 'Stop answering', title: 'Stop (Esc)', hidden: true }, sv('i-stop'));
    stop.addEventListener('click', () => stopStreaming());
    const clip = h('button', { type: 'button', class: 'chat-clip', id: 'chat-attach-btn', 'aria-label': 'Attach the selected files', title: 'Add selection — attach the selected files and folders (or drag them here)' }, sv('i-clip'));
    clip.addEventListener('click', () => attachSelection());
    const form = h('form', { class: 'chat-form', id: 'chat-form', 'aria-label': 'Ask a question' }, clip, input, send, stop);
    const atts = h('div', { class: 'chat-atts', id: 'chat-atts', role: 'list', 'aria-label': 'Attached files', hidden: true });
    const dropHint = h('div', { class: 'chat-drop-hint', id: 'chat-drop-hint', 'aria-hidden': 'true' }, sv('i-clip'), h('span', { text: 'Drop to ask about these files' }));
    form.addEventListener('submit', (e) => { e.preventDefault(); ask(input.value); });
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey && !e.altKey && !e.isComposing) { e.preventDefault(); ask(input.value); return; }
      if (e.key === 'Escape') {
        e.preventDefault(); e.stopPropagation();
        if (st.streaming) stopStreaming();
        else if (input.value) input.value = '';
        else focusList();
        autosize();
      }
    });
    input.addEventListener('input', autosize);
    const foot = h('div', { class: 'chat-foot', id: 'chat-foot', text: 'Answers come only from your files and cite them. Return asks, ⇧Return adds a line.' });
    p.append(head, bar, hist, log, atts, form, foot, dropHint);
    p.addEventListener('keydown', panelKeys);
    // drag & drop (1.1.1): Strom's own rows dragged from this page's list (browser mode); the native shell
    // delivers Finder / other-app drops through stromNative.drop → app.js → StromChat.dropPaths
    p.addEventListener('dragenter', onDragOverPanel);
    p.addEventListener('dragover', onDragOverPanel);
    p.addEventListener('dragleave', (e) => { if (!p.contains(e.relatedTarget)) dropHighlight(false); });
    p.addEventListener('drop', onDropPanel);
    renderAttachments();
    renderScope();
    renderModel();
    renderLog();
  }
  function panelKeys(e) {
    if (e.key === 'Escape' && !e.target.closest('#chat-input')) {
      if (st.historyOpen) { e.preventDefault(); toggleHistory(false); $('#chat-history-btn').focus(); return; }
      if (st.streaming) { e.preventDefault(); stopStreaming(); return; }
    }
    // arrow keys between the citation / source buttons of one answer
    if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && e.target.classList && e.target.classList.contains('chat-src-open')) {
      const list = $$('.chat-src-open', e.target.closest('.chat-src-list'));
      const i = list.indexOf(e.target) + (e.key === 'ArrowDown' ? 1 : -1);
      if (list[i]) { e.preventDefault(); list[i].focus(); }
    }
  }
  function autosize() {
    const t = $('#chat-input');
    if (!t) return;
    t.style.height = 'auto';
    t.style.height = Math.min(t.scrollHeight, 130) + 'px';
  }
  function focusList() { const l = $('#file-list'); if (l) l.focus({ preventScroll: true }); }
  function focusInput(select) { const t = $('#chat-input'); if (t) { t.focus({ preventScroll: true }); if (select) t.select(); } }

  function toggle(on, o) {
    o = o || {};
    const p = panel();
    if (!p) return;
    const show = on === undefined ? p.hidden : !!on;
    if (show && !available()) {
      build();
      p.hidden = false;
      $('#main').classList.add('with-chat');
      renderUnavailable();
      return;
    }
    if (show) {
      const rel = $('#related');
      if (rel && !rel.hidden && M() && M().toggleRelated) M().toggleRelated(false);   // one right-hand panel at a time
      build();
    } else if (p.contains(document.activeElement)) focusList();
    st.open = show;
    lsSet('open', show);
    p.hidden = !show;
    $('#main').classList.toggle('with-chat', show);
    if (show) {
      if (!st.scopeChosen && !st.turns.length) setScope(contextScope());
      if (M() && M().loadModels) M().loadModels().then(renderModel);
      renderModel();
      if (o.focus !== false) setTimeout(() => focusInput(), 0);
    }
    if (!o.quiet) announce(show ? 'Chat shown' : 'Chat hidden');
    window.dispatchEvent(new Event('resize'));
    if (M() && M().renderSection) M().renderSection();
  }
  function renderUnavailable() {
    const log = $('#chat-log');
    if (!log) return;
    log.textContent = '';
    log.appendChild(h('div', { class: 'chat-empty' }, h('p', { class: 'chat-empty-title', text: st.avail === null ? 'Chat is starting…' : 'Chat isn’t available.' }),
      h('p', { class: 'chat-empty-text', text: st.avail === null ? 'Strom Mind is getting ready.' : 'This version of Strom (or its Strom Mind) doesn’t offer answers from your files.' })));
    const f = $('#chat-form'); if (f) $$('textarea, button', f).forEach((x) => { x.disabled = st.avail !== true; });
  }

  // ------------------------------------------------------------------ conversation rendering
  function renderLog() {
    const log = $('#chat-log');
    if (!log) return;
    if (!available()) { renderUnavailable(); return; }
    const f = $('#chat-form'); if (f) $$('textarea, button', f).forEach((x) => { x.disabled = false; });
    log.textContent = '';
    if (!st.turns.length) { log.appendChild(emptyState()); return; }
    st.turns.forEach((t, i) => log.appendChild(turnEl(t, i)));
    log.scrollTop = log.scrollHeight;
  }
  // empty state (1.1.1): generic suggestions first, then ones learned from the user's own files
  // (GET /api/mind/chat/suggestions — selection, folder in view, recently used files, top entities; never Off folders)
  function genericSuggestions() {
    const sel = has('selection') ? S().selection().filter((e) => e && e.path) : [];
    const f = viewFolder();
    const out = [];
    if (sel.length === 1 && !sel[0].isDir) out.push({ text: 'Summarize this file', scope: { kind: 'selection', paths: [sel[0].path] }, kind: 'generic' });
    else if (f) out.push({ text: 'What is this folder about?', scope: { kind: 'folder', value: f }, kind: 'generic' });
    out.push({ text: 'Find where … is mentioned', scope: null, kind: 'generic', fill: true });
    return out;
  }
  function emptyState() {
    const box = h('div', { class: 'chat-empty', id: 'chat-empty' },
      h('p', { class: 'chat-empty-title', text: 'Ask about the contents of your files' }),
      h('p', { class: 'chat-empty-text', text: 'Strom finds the passages that answer your question and cites them — click a number to open the file at that spot. Drag files or folders here to ask about just those.' }));
    const ul = h('ul', { class: 'chat-tips', id: 'chat-tips', 'aria-label': 'Suggested questions' });
    box.appendChild(ul);
    fillSuggestions(ul, genericSuggestions());
    loadSuggestions(ul);
    return box;
  }
  function fillSuggestions(ul, list) {
    ul.textContent = '';
    for (const sg of list.slice(0, 4)) {
      const b = h('button', { type: 'button', class: 'chat-tip' + (sg.kind === 'learned' ? ' learned' : ''), 'data-kind': sg.kind || 'generic', text: sg.text });
      b.addEventListener('click', () => useSuggestion(sg));
      ul.appendChild(h('li', null, b));
    }
  }
  async function loadSuggestions(ul) {
    const seq = ++st.suggSeq;
    const att = st.attachments.map((a) => a.path);
    const sel = att.length ? att.slice(0, 50) : has('selection') ? S().selection().filter((e) => e && e.path && !(has('isArchivePath') && S().isArchivePath(e.path))).map((e) => e.path).slice(0, 50) : [];
    let d;
    try { d = await API.suggestions(att.length ? '' : viewFolder(), sel); } catch (_) { return; }   // older server: the generic ones stay
    if (seq !== st.suggSeq || !ul.isConnected) return;
    const list = arr(d && d.suggestions);
    if (list.length) fillSuggestions(ul, list);
  }
  function refreshSuggestions() {
    clearTimeout(suggTimer);
    suggTimer = setTimeout(() => { const ul = $('#chat-tips'); if (ul && !st.turns.length) loadSuggestions(ul); }, 250);
  }
  let suggTimer = 0;
  function useSuggestion(sg) {
    const input = $('#chat-input');
    if (sg.fill) {   // a template: "Find where … is mentioned" → put it in the field with the gap selected
      if (!input) return;
      input.value = sg.text;
      autosize();
      input.focus();
      const i = sg.text.indexOf('…');
      if (i >= 0) input.setSelectionRange(i, i + 1);
      return;
    }
    const sc = sg.scope || null;
    if (sc && sc.kind === 'selection' && arr(sc.paths).length) {
      if (!st.attachments.length) attachPaths(arr(sc.paths), { quiet: true });
    } else if (sc && sc.kind && !st.attachments.length) setScope(scopeFromBody(sc), true);
    ask(sg.text);
  }

  // ------------------------------------------------------------------ attachments (1.1.1)
  function attachLabelOf(a) {
    if (!a.isDir) return '';
    const inf = a.info;
    if (!inf) return 'folder';
    if (inf.off) return 'folder · Off';
    return `folder · ${num(inf.files)}${inf.more ? '+' : ''} ${plural(inf.files, 'file')}`;
  }
  function renderAttachments() {
    const box = $('#chat-atts');
    if (!box) return;
    box.textContent = '';
    box.hidden = !st.attachments.length;
    st.attachments.forEach((a, i) => {
      const ent = a.entry || { name: a.name, path: a.path, isDir: a.isDir, ext: a.isDir ? '' : ((a.name.match(/\.([^.]+)$/) || [])[1] || '') };
      const ico = has('icon') ? S().icon(ent) : '';
      const icon = h('span', { class: 'chat-att-ico', 'aria-hidden': 'true' });
      if (ico) { const tpl = document.createElement('template'); tpl.innerHTML = ico; icon.appendChild(tpl.content); }   // app's own trusted sprite markup
      else icon.appendChild(sv(a.isDir ? 'i-folder-line' : 'i-file-line'));
      const meta = attachLabelOf(a);
      const off = !!(a.info && a.info.off);
      const rm = h('button', { type: 'button', class: 'chat-att-rm', 'aria-label': 'Remove ' + a.name, title: 'Remove' }, sv('i-close'));
      rm.addEventListener('click', () => removeAttachment(i));
      const chip = h('div', { class: 'chat-att' + (off ? ' off' : ''), role: 'listitem', 'data-path': a.path, 'data-dir': a.isDir ? '1' : null, title: tildify(a.path) + (off ? ' — privacy Off: Strom doesn’t read it' : '') },
        icon, h('span', { class: 'chat-att-name', text: a.name }), meta ? h('span', { class: 'chat-att-meta', text: meta }) : null, rm);
      chip.addEventListener('keydown', (e) => { if (e.key === 'Backspace' || e.key === 'Delete') { e.preventDefault(); removeAttachment(i); } });
      box.appendChild(chip);
    });
    renderScope();
    if (isOpen() && !st.turns.length) refreshSuggestions();   // suggestions about the attached files
  }
  function attachPaths(paths, o) {
    o = o || {};
    const clean = (paths || []).filter((p) => typeof p === 'string' && p.charAt(0) === '/' && !p.includes('\0') && !(has('isArchivePath') && S().isArchivePath(p)));
    if (!clean.length) return 0;
    if (!isOpen()) toggle(true, { focus: false, quiet: true });
    let added = 0;
    for (const p of clean.slice(0, 200)) {
      if (st.attachments.some((a) => a.path === p)) continue;
      const known = (o.entries || []).find((e) => e && e.path === p) || null;
      const a = { path: p, name: basename(p) || p, isDir: known ? !!known.isDir : false, entry: known || null, info: null };
      st.attachments.push(a);
      added++;
      API.attachment(p).then((inf) => { if (inf) { a.info = inf; a.isDir = !!inf.isDir; renderAttachments(); } }).catch(() => { /* older server / gone */ });
    }
    renderAttachments();
    if (added && !o.quiet) announce(`${added} ${plural(added, 'item')} attached — answers come only from the attached files`);
    if (o.focus !== false) setTimeout(() => focusInput(), 0);
    return added;
  }
  function attachSelection() {
    const sel = has('selection') ? S().selection().filter((e) => e && e.path) : [];
    if (!sel.length) { toast('Select files or folders first, then attach them (or drag them here)'); return 0; }
    return attachPaths(sel.map((e) => e.path), { entries: sel });
  }
  function removeAttachment(i) {
    const a = st.attachments[i];
    if (!a) return;
    st.attachments.splice(i, 1);
    renderAttachments();
    announce('Removed ' + a.name);
    const chips = $$('#chat-atts .chat-att-rm');
    if (chips.length) chips[Math.min(i, chips.length - 1)].focus(); else focusInput();
  }
  function clearAttachments(quiet) {
    st.attachments = [];
    renderAttachments();
    if (!quiet) announce('Attachments removed');
  }
  function dropHighlight(on) { const p = panel(); if (p) p.classList.toggle('drop-active', !!on); }
  function dragTypes(e) { return Array.from((e.dataTransfer && e.dataTransfer.types) || []); }
  // Rows dragged from Strom's own list in this page (app.js), else null. The paths never come from the drag
  // data: another page or app can put application/x-strom-paths with any paths into a drag, and attached
  // files go to the model with the next question.
  const ownDrag = () => (has('draggedPaths') ? S().draggedPaths() : null);
  function onDragOverPanel(e) {
    const types = dragTypes(e);
    if (!available()) return;
    if (ownDrag()) {
      e.preventDefault();
      try { e.dataTransfer.dropEffect = 'copy'; } catch (_) { /* ignore */ }
      dropHighlight(true);
    } else if (types.includes('Files')) {
      e.preventDefault();   // browser mode: files from Finder carry no paths — explain on drop
      try { e.dataTransfer.dropEffect = 'copy'; } catch (_) { /* ignore */ }
      dropHighlight(true);
    }
  }
  function onDropPanel(e) {
    const types = dragTypes(e);
    dropHighlight(false);
    if (!available()) return;
    const own = ownDrag();
    if (own) {
      e.preventDefault();
      e.stopPropagation();
      if (own.length) attachPaths(own);
      return;
    }
    if (types.includes('Files')) {
      e.preventDefault();
      toast('In the browser, drag files from Strom’s own list into Chat — files from Finder need the Strom app');
    }
  }
  // native shell (app.js nativeDrag): is (x, y) over the open chat panel?
  function dropTargetAt(x, y) {
    const p = panel();
    if (!p || p.hidden || !available()) return false;
    const at = document.elementFromPoint(x, y);
    return !!(at && p.contains(at));
  }
  function dropPaths(paths) { dropHighlight(false); return attachPaths(paths) !== 0; }
  function turnEl(t, i) {
    const wrap = h('div', { class: 'chat-turn', dataset: { turn: String(i) } });
    wrap.appendChild(h('div', { class: 'chat-q' }, h('span', { class: 'sr-only', text: 'You asked: ' }), h('span', { class: 'chat-q-text', text: t.q })));
    const a = h('div', { class: 'chat-a', 'aria-busy': t.streaming ? 'true' : 'false' });
    wrap.appendChild(a);
    t.el = a;
    fillAnswer(t, i);
    return wrap;
  }
  function citesIn(text) {
    const out = [];
    String(text || '').replace(/\[(\d{1,2}(?:\s*,\s*\d{1,2})*)\]/g, (_, g) => { for (const n of g.split(/\s*,\s*/)) { const k = +n; if (!out.includes(k)) out.push(k); } return _; });
    return out;
  }
  function srcByN(t, n) { return arr(t.sources).find((s) => +s.n === +n) || null; }
  function citeBtn(t, n) {
    const src = srcByN(t, n);
    const b = h('button', { type: 'button', class: 'chat-cite', 'data-n': String(n), 'aria-label': citeLabel(src, n), title: src ? srcName(src) + (locLabel(src) ? ' · ' + locLabel(src) : '') : 'Source ' + n }, String(n));
    b.addEventListener('click', () => { if (src) openSource(t, src); });
    return b;
  }
  // inline markdown-lite: **bold**, [n] citations; in extractive answers bold = highlighted query term
  function inline(t, text, node, extractive) {
    const re = /\*\*([^*]+)\*\*|\[(\d{1,2}(?:\s*,\s*\d{1,2})*)\]/g;
    let last = 0, m;
    while ((m = re.exec(text))) {
      if (m.index > last) node.append(text.slice(last, m.index));
      if (m[1] !== undefined) node.append(h(extractive ? 'mark' : 'strong', { class: extractive ? 'chat-term' : null, text: m[1] }));
      else {
        const ns = m[2].split(/\s*,\s*/).map(Number);
        if (ns.every((n) => srcByN(t, n) || t.streaming)) { const sp = h('span', { class: 'chat-cites' }); ns.forEach((n) => sp.appendChild(citeBtn(t, n))); node.append(sp); }
        else node.append(m[0]);
      }
      last = re.lastIndex;
    }
    if (last < text.length) node.append(text.slice(last));
  }
  function renderText(t, box) {
    box.textContent = '';
    let text = String(t.answer || '');
    const ex = !!t.extractive;
    if (ex) text = text.replace(/^\s*Most relevant passages \(no model\)[:.]?\s*/i, '');
    const blocks = text.split(/\n{2,}/);
    for (const b of blocks) {
      if (!b.trim()) continue;
      const lines = b.split('\n');
      if (lines.every((l) => /^\s*([-*•]|\d+\.)\s+/.test(l))) {
        const ul = h(/^\s*\d+\./.test(lines[0]) ? 'ol' : 'ul', { class: 'chat-list' });
        for (const l of lines) { const li = h('li'); inline(t, l.replace(/^\s*([-*•]|\d+\.)\s+/, ''), li, ex); ul.appendChild(li); }
        box.appendChild(ul);
        continue;
      }
      // extractive (§20.8): "**File.pdf**" heading, "p. 4:" loc lines, "> snippet [n]" quotes
      if (ex && (/^\*\*[^*]+\*\*/.test(lines[0]) || lines.some((l) => /^>\s?/.test(l)))) {
        const g = h('div', { class: 'chat-ex-group' });
        for (const l of lines) {
          let mm;
          if ((mm = /^\*\*([^*]+)\*\*(.*)$/.exec(l))) g.appendChild(h('div', { class: 'chat-ex-file' }, h('strong', { text: mm[1] }), mm[2]));
          else if (/^>\s?/.test(l)) { const q = h('p', { class: 'chat-ex-quote' }); inline(t, l.replace(/^>\s?/, ''), q, true); g.appendChild(q); }
          else if (/^[^\s].{0,60}:$/.test(l)) g.appendChild(h('div', { class: 'chat-ex-loc', text: l.replace(/:$/, '') }));
          else { const q = h('p'); inline(t, l, q, true); g.appendChild(q); }
        }
        box.appendChild(g);
        continue;
      }
      const p = h('p', { class: ex && /^\*\*[^*]+\*\*/.test(lines[0]) ? 'chat-ex-file' : null });
      lines.forEach((l, k) => {
        if (k) p.appendChild(h('br'));
        if (ex && k === 0 && /^\*\*[^*]+\*\*/.test(l)) { const mm = /^\*\*([^*]+)\*\*(.*)$/.exec(l); p.append(h('strong', { text: mm[1] }), mm[2]); }
        else inline(t, l, p, ex);
      });
      box.appendChild(p);
    }
    if (t.streaming && !t.extractive) box.appendChild(h('span', { class: 'chat-caret', 'aria-hidden': 'true' }));
  }
  function fillAnswer(t, i) {
    const a = t.el;
    if (!a) return;
    a.textContent = '';
    a.setAttribute('aria-busy', t.streaming ? 'true' : 'false');
    const head = h('div', { class: 'chat-a-head' });
    if (t.extractive && (t.done || t.sources.length)) head.append(sv('i-search'), h('span', { class: 'chat-a-label', text: 'Most relevant passages (no model)' }));
    else head.append(sv('i-sparkle'), h('span', { class: 'chat-a-label', text: 'Strom' }));
    if (t.done && !t.extractive && (t.model || t.provider)) head.appendChild(h('span', { class: 'chat-a-model', text: (PROV[t.provider] || t.provider) + (t.model ? ' · ' + t.model : '') }));
    a.appendChild(head);
    const box = h('div', { class: 'chat-a-text' });
    a.appendChild(box);
    if (t.answer) renderText(t, box);
    const ix = t.indexing;
    const waiting = t.streaming && !t.answer && t.sources.length && !t.extractive && t.sourcesAt && Date.now() - t.sourcesAt > 6000;
    const status = t.error ? t.error : t.stopped ? 'Stopped.' : t.streaming ? (t.answer ? '' :
      ix ? `Reading ${num(ix.total)} ${plural(ix.total, 'file')}… ${num(Math.min(ix.done + (ix.current ? 1 : 0), ix.total))} of ${num(ix.total)}${ix.current ? ' — ' + ix.current : ''}` :
      t.sources.length ? (t.extractive ? 'Collecting the passages…' : waiting ? 'Waiting for the model… the first answer after a pause can take a minute.' : 'Writing the answer…') : 'Searching your files…') : '';
    if (status) a.appendChild(h('div', { class: 'chat-a-status' + (t.error ? ' error' : '') + (ix ? ' indexing' : ''), role: t.error ? 'alert' : null, 'data-indexing': ix ? `${ix.done}/${ix.total}` : null }, t.streaming && !t.error ? h('span', { class: 'mind-spin', 'aria-hidden': 'true' }) : null, h('span', { text: status })));
    if (t.done && arr(t.actions).length) {   // e.g. "Index this folder" with an explanation instead of an empty answer
      const bar = h('div', { class: 'chat-explain-acts' });
      for (const ac of arr(t.actions)) {
        if (ac.action !== 'index-folder' || !ac.path) continue;
        const b = h('button', { type: 'button', class: 'chat-act chat-index-folder', 'data-path': ac.path, title: 'Read the documents in ' + tildify(ac.path) + ' (in the background)' }, sv('i-refresh'), h('span', { text: ac.label || 'Index this folder' }));
        b.addEventListener('click', async () => {
          b.disabled = true;
          try {
            const r = await API.indexFolder(ac.path);
            toast(r && +r.queued ? `Reading ${num(r.queued)} ${plural(+r.queued, 'file')} in ${basename(ac.path)} — ask again in a moment` : `Strom has already read every document in ${basename(ac.path)} — try other words`, 'success');
          }
          catch (err) { b.disabled = false; toast(errText(err), 'error'); }
        });
        bar.appendChild(b);
      }
      if (bar.childNodes.length) a.appendChild(bar);
    }
    const notes = [];
    if (t.note) notes.push(t.note);
    else {
      const sk = t.skipped || {};
      if (+sk.local > 0) notes.push(`${sk.local} ${plural(+sk.local, 'source')} skipped — local-only folders`);
      if (+sk.off > 0) notes.push(`${sk.off} ${plural(+sk.off, 'file')} skipped — privacy Off`);
    }
    if (t.done && t.extractive && t.fallback && !t.note) notes.push(/^[A-Z]/.test(t.fallback) && !/error|failed|refused|timeout/i.test(t.fallback) ? t.fallback : 'The model couldn’t answer (' + t.fallback + ') — showing the most relevant passages');
    if (notes.length) a.appendChild(h('p', { class: 'chat-note', id: 'chat-note-' + i }, sv('i-info'), h('span', { text: notes.join(' · ') })));
    const srcs = arr(t.sources);
    if (srcs.length && (t.done || !t.streaming || t.extractive || t.answer)) a.appendChild(sourcesEl(t, i));
    if (t.done && (t.answer || srcs.length)) a.appendChild(actionsEl(t, i));
  }
  function sourcesEl(t, i) {
    const srcs = arr(t.sources).slice().sort((x, y) => (+x.n || 0) - (+y.n || 0));
    const cited = new Set(arr(t.citations).length ? arr(t.citations).map(Number) : citesIn(t.answer));
    const hid = 'chat-src-h-' + i;
    const sec = h('section', { class: 'chat-sources', 'aria-labelledby': hid });
    sec.appendChild(h('h3', { id: hid, text: `Sources (${srcs.length})` }));
    const ol = h('ol', { class: 'chat-src-list' });
    for (const s of srcs) {
      const n = +s.n;
      const isCited = cited.has(n) || !!s.cited;
      const ico = has('icon') ? S().icon(s.entry || { name: srcName(s), path: s.path, isDir: false, ext: (srcName(s).match(/\.([^.]+)$/) || [])[1] || '' }) : '';
      const icon = h('span', { class: 'chat-src-ico', 'aria-hidden': 'true' });
      if (ico) { const tpl = document.createElement('template'); tpl.innerHTML = ico; icon.appendChild(tpl.content); }   // app's own trusted sprite markup
      else icon.appendChild(sv('ft-file', 'fi'));
      const btn = h('button', { type: 'button', class: 'chat-src-open', 'aria-label': citeLabel(s, n), title: tildify(s.path), 'data-path': s.path, 'data-n': String(n) },
        h('span', { class: 'chat-src-n', text: String(n) }), icon,
        h('span', { class: 'chat-src-name', text: srcName(s) }),
        locLabel(s) ? h('span', { class: 'chat-src-loc', text: locLabel(s) }) : null,
        s.snippet ? h('span', { class: 'chat-src-snip' }) : null);
      const snip = $('.chat-src-snip', btn);
      if (snip) markTerms(snip, String(s.snippet).replace(/\s+/g, ' ').trim(), t.terms);
      btn.addEventListener('click', () => openSource(t, s));
      ol.appendChild(h('li', { class: 'chat-src' + (isCited ? ' cited' : ''), 'data-n': String(n) }, btn));
    }
    sec.appendChild(ol);
    return sec;
  }
  function termsRe(terms) {
    const tt = arr(terms).map((x) => String(x).trim()).filter((x) => x.length >= 2).slice(0, 12).sort((a, b) => b.length - a.length).map((x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
    // terms match at the start of a word only (no lookbehind: WebKit on macOS 12 lacks it)
    return tt.length ? new RegExp('(^|[^\\p{L}\\p{N}])(' + tt.join('|') + ')', 'giu') : null;
  }
  function markTerms(node, text, terms) {
    const re = termsRe(terms);
    if (!re) { node.textContent = text; return; }
    let last = 0, m;
    while ((m = re.exec(text))) {
      const at = m.index + m[1].length;
      if (at > last) node.append(text.slice(last, at));
      node.append(h('mark', { text: m[2] }));
      last = at + m[2].length;
      if (!m[0].length) re.lastIndex++;
    }
    if (last < text.length) node.append(text.slice(last));
  }
  function actionsEl(t, i) {
    const bar = h('div', { class: 'chat-acts', role: 'toolbar', 'aria-label': 'Answer actions' });
    const mk = (id, icon, label, fn, dis) => { const b = h('button', { type: 'button', class: 'chat-act', id: id + '-' + i, 'data-act': id, title: label, disabled: dis }, sv(icon), h('span', { text: label })); b.addEventListener('click', fn); return b; };
    const srcs = arr(t.sources);
    bar.append(
      mk('chat-copy', 'i-copy', 'Copy', () => copyAnswer(t)),
      mk('chat-pack', 'i-pack', 'Context Pack', () => packSources(t), !srcs.length),
      mk('chat-reveal', 'i-folder-line', 'Show Sources', () => revealSources(t, i), !srcs.length));
    bar.addEventListener('keydown', (e) => {
      if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
      const bs = $$('button:not([disabled])', bar);
      const k = bs.indexOf(document.activeElement) + (e.key === 'ArrowRight' ? 1 : -1);
      if (bs[k]) { e.preventDefault(); bs[k].focus(); }
    });
    return bar;
  }
  let rafPending = new Set();
  function updateTurn(t, now) {
    const i = st.turns.indexOf(t);
    if (i < 0 || !t.el) return;
    const run = () => {
      rafPending.delete(t);
      const log = $('#chat-log');
      const stick = log && log.scrollHeight - log.scrollTop - log.clientHeight < 60;
      fillAnswer(t, i);
      if (log && stick) log.scrollTop = log.scrollHeight;
    };
    if (now) { run(); return; }
    if (rafPending.has(t)) return;
    rafPending.add(t);
    requestAnimationFrame(run);
  }

  // ------------------------------------------------------------------ asking (streaming)
  async function ask(question) {
    const q = String(question || '').trim();
    if (!q) { focusInput(); return false; }
    if (!available()) { toast('Chat isn’t available', 'error'); return false; }
    if (st.streaming) { toast('Wait for the answer, or stop it first'); return false; }
    if (!isOpen()) toggle(true, { focus: false, quiet: true });
    if (st.historyOpen) toggleHistory(false);
    if (q.length > 2000) { toast('The question is too long (2000 characters at most)', 'error'); return false; }
    const input = $('#chat-input');
    if (input) { input.value = ''; autosize(); }
    if (!st.turns.length) { const log = $('#chat-log'); if (log) log.textContent = ''; }
    const t = { q, scope: Object.assign({}, effScope()), answer: '', sources: [], citations: [], model: '', provider: '', extractive: false, skipped: null, note: '', fallback: '', terms: [], streaming: true, done: false, error: '', stopped: false, indexing: null, actions: [], explain: '', sourcesAt: 0, lastTokenAt: 0 };
    st.turns.push(t);
    const log = $('#chat-log');
    if (log) { log.appendChild(turnEl(t, st.turns.length - 1)); log.scrollTop = log.scrollHeight; }
    const ctl = new AbortController();
    st.streaming = { ctl, turn: t };
    setStreaming(true);
    const body = { question: q, scope: scopeBody(t.scope), stream: true };
    if (st.convId) body.conversationId = st.convId;
    const vf = viewFolder();
    if (vf) body.folder = vf;
    const waitTimer = setInterval(() => { if (t.streaming && !t.answer && t.sourcesAt && !t.extractive && Date.now() - t.sourcesAt > 6000) updateTurn(t); }, 2000);
    try {
      await streamChat(body, (ev, d) => onEvent(t, ev, d), ctl.signal);
      if (!t.done && !t.error) t.error = 'The answer ended unexpectedly.';
    } catch (err) {
      if (err && err.name === 'AbortError') t.stopped = true;
      else t.error = notAvail(err) ? 'Chat isn’t available.' : err && err.status === 404 ? errText(err) : 'Couldn’t answer: ' + errText(err);
    }
    clearInterval(waitTimer);
    st.streaming = null;
    t.streaming = false;
    t.indexing = null;
    setStreaming(false);
    updateTurn(t, true);
    renderModel();
    if (t.done) announce(t.extractive ? `Found ${t.sources.length} ${plural(t.sources.length, 'passage')}` : `Answer ready, ${t.sources.length} ${plural(t.sources.length, 'source')}`);
    else if (t.error) announce(t.error);
    if (st.historyOpen) loadHistory();
    if (document.activeElement === document.body || !document.activeElement) focusInput();
    return t.done;
  }
  function onEvent(t, ev, d) {
    if (ev === 'indexing') {   // 1.1.1: on-demand indexing before the answer
      t.indexing = d && +d.total ? { done: +d.done || 0, total: +d.total, current: (d && d.current) || '', background: +(d && d.background) || 0 } : null;
      if (t.indexing) (t.indexLog = t.indexLog || []).push(Object.assign({}, t.indexing));
      updateTurn(t, true);   // at once: indexing is often over within one frame
    } else if (ev === 'sources') {
      t.indexing = null;
      t.sourcesAt = Date.now();
      if (d && d.conversationId) st.convId = d.conversationId;
      t.sources = arr(d && d.sources);
      t.skipped = (d && d.skipped) || null;
      t.provider = (d && d.provider) || '';
      t.model = (d && d.model) || '';
      t.extractive = !!(d && d.extractive);
      t.terms = arr(d && d.terms);
      t.answer = '';   // a second sources frame (fallback provider) restarts the answer
      updateTurn(t);
    } else if (ev === 'token') {
      t.answer += typeof d === 'string' ? d : (d && (d.text || d.delta || d.token)) || '';
      updateTurn(t);
    } else if (ev === 'done') {
      const x = d || {};
      if (x.conversationId) st.convId = x.conversationId;
      if (x.title) st.title = x.title;
      Object.assign(t, {
        answer: x.answer != null ? String(x.answer) : t.answer, sources: x.sources ? arr(x.sources) : t.sources, citations: arr(x.citations),
        model: x.model || '', provider: x.provider || t.provider, extractive: !!x.extractive, skipped: x.skipped || t.skipped,
        note: x.note || '', fallback: x.fallback || '', terms: x.terms ? arr(x.terms) : t.terms, done: true,
        explain: x.explain || '', actions: arr(x.actions), indexing: null, indexed: x.indexed || null
      });
      updateTurn(t);
    } else if (ev === 'error') {
      t.error = 'Couldn’t answer: ' + ((d && d.error) || (typeof d === 'string' ? d : 'unknown error'));
      updateTurn(t);
    }
  }
  function setStreaming(on) {
    const send = $('#chat-send'), stop = $('#chat-stop');
    if (send) send.hidden = on;
    if (stop) stop.hidden = !on;
    const p = panel();
    if (p) p.classList.toggle('streaming', on);
    if (on && stop && document.activeElement === send) stop.focus();
  }
  function stopStreaming() {
    if (!st.streaming) return;
    st.streaming.ctl.abort();
    announce('Stopped');
    setTimeout(() => focusInput(), 0);
  }

  // ------------------------------------------------------------------ citations → file at the passage
  async function openSource(t, src) {
    if (!src || !src.path) return;
    let pas = { text: src.text || src.snippet || '', loc: src.loc || '', label: locLabel(src), terms: arr(t.terms), offset: src.offset };
    try {
      const o = { path: src.path, q: t.q };
      if (src.index != null) o.index = src.index; else if (src.loc) o.loc = src.loc;
      const d = await API.passage(o);
      if (d && d.text) pas = { text: d.text, loc: d.loc || pas.loc, label: d.locLabel || locLabel(d) || pas.label, terms: arr(d.terms).length ? arr(d.terms) : pas.terms, offset: d.offset != null ? d.offset : pas.offset };
    } catch (_) { /* the snippet is enough */ }
    const lp = locParts(pas.loc);
    if (lp.kind === 'page') pas.page = +lp.value || 1;
    if (has('openPassage')) await S().openPassage(src.path, pas, {});
    else if (has('reveal')) S().reveal(src.path);
  }

  // ------------------------------------------------------------------ answer actions
  function answerPlain(t) {
    let s = String(t.answer || '').replace(/\*\*([^*]+)\*\*/g, '$1').trim();
    const srcs = arr(t.sources);
    if (srcs.length) s += '\n\nSources:\n' + srcs.map((x) => `[${x.n}] ${srcName(x)}${locLabel(x) ? ', ' + locLabel(x) : ''} — ${x.path}`).join('\n');
    return s;
  }
  async function copyAnswer(t) {
    const ok = await copyText(answerPlain(t));
    toast(ok ? 'Answer copied' : 'Couldn’t copy to the clipboard', ok ? 'success' : 'error');
  }
  function sourcePaths(t) {
    const cited = new Set(arr(t.citations).length ? arr(t.citations).map(Number) : citesIn(t.answer));
    const srcs = arr(t.sources).slice().sort((a, b) => (cited.has(+b.n) ? 1 : 0) - (cited.has(+a.n) ? 1 : 0) || (+a.n - +b.n));
    const out = [];
    for (const s of srcs) if (s.path && !out.includes(s.path)) out.push(s.path);
    return out;
  }
  function packSources(t) {
    const paths = sourcePaths(t);
    if (!paths.length) return;
    if (M() && M().openPack) M().openPack({ source: { paths, name: (st.title || t.q).slice(0, 60) } });
  }
  function sourcesSpec(t, key, name) {
    const toEntry = M() && M().toEntry;
    return {
      key, kind: 'sources', name: 'Sources: ' + name, icon: 'ft-search', crumb: 'Sources for ' + quote(name), empty: 'These files aren’t there any more.',
      load: async function () {
        const paths = sourcePaths(t);
        const byPath = new Map(arr(t.sources).filter((s) => s.entry).map((s) => [s.path, s.entry]));
        const entries = await Promise.all(paths.map(async (p) => {
          const e = byPath.get(p);
          if (e && toEntry) return toEntry(e);
          try { const d = await API.info(p); return toEntry ? toEntry(d && d.entry ? d.entry : d) : d; } catch (_) { return null; }
        }));
        return { entries: entries.filter(Boolean), truncated: false };
      }
    };
  }
  function revealSources(t, i) {
    if (!has('showVirtual')) return;
    const key = 'sources:' + (st.convId || 'local') + ':' + i;
    S().showVirtual(sourcesSpec(t, key, t.q.length > 60 ? t.q.slice(0, 57) + '…' : t.q), {});
  }
  // tab history: 'mind:sources:<conversationId>:<turn>'
  async function restore(q) {
    const m = /^mind:sources:([^:]+):(\d+)$/.exec(q || '');
    if (!m) return;
    const i = +m[2];
    if (m[1] === st.convId && st.turns[i]) { revealSources(st.turns[i], i); return; }
    try {
      const turns = pairTurns(await API.chat(m[1]));
      if (turns[i] && has('showVirtual')) S().showVirtual(sourcesSpec(turns[i], 'sources:' + m[1] + ':' + i, turns[i].q), {});
    } catch (_) { /* gone */ }
  }

  // ------------------------------------------------------------------ history
  function pairTurns(d) {
    const out = [];
    let cur = null;
    for (const x of arr(d && d.turns)) {
      if (x.role === 'user') { cur = { q: x.text || '', scope: x.scope || null, answer: '', sources: [], citations: [], terms: [], done: true }; out.push(cur); }
      else if (x.role === 'assistant') {
        if (!cur) { cur = { q: '', answer: '', sources: [], citations: [], terms: [], done: true }; out.push(cur); }
        Object.assign(cur, { answer: x.text || '', sources: arr(x.sources), citations: arr(x.citations), model: x.model || '', provider: x.provider || '', extractive: !!x.extractive, skipped: x.skipped || null, note: x.note || '', terms: arr(x.terms) });
        cur = null;
      }
    }
    return out;
  }
  function toggleHistory(on) {
    const box = $('#chat-history'), btn = $('#chat-history-btn');
    if (!box) return;
    st.historyOpen = on === undefined ? box.hidden : !!on;
    box.hidden = !st.historyOpen;
    if (btn) { btn.setAttribute('aria-expanded', st.historyOpen ? 'true' : 'false'); btn.classList.toggle('on', st.historyOpen); }
    panel().classList.toggle('history-open', st.historyOpen);
    if (st.historyOpen) loadHistory(true);
  }
  async function loadHistory(focus) {
    const box = $('#chat-history');
    if (!box) return;
    let d;
    try { d = await API.chats(); }
    catch (err) {
      box.textContent = '';
      box.append(h('h3', { class: 'chat-hist-h', text: 'History' }), h('p', { class: 'chat-hist-empty', text: notAvail(err) ? 'Chat history isn’t available.' : 'Couldn’t load the history: ' + errText(err) }));
      return;
    }
    st.keepHistory = !(d && d.keepHistory === false);
    const chats = arr(d && d.chats);
    box.textContent = '';
    const head = h('div', { class: 'chat-hist-top' }, h('h3', { class: 'chat-hist-h', id: 'chat-hist-h', text: 'History' }));
    const clear = h('button', { type: 'button', class: 'mind-link chat-hist-clear', id: 'chat-history-clear', disabled: !chats.length }, 'Clear History…');
    clear.addEventListener('click', clearHistory);
    head.appendChild(clear);
    box.appendChild(head);
    if (!st.keepHistory) {
      const link = h('button', { type: 'button', class: 'mind-link', text: 'Settings' });
      link.addEventListener('click', () => { if (M() && M().settingsSub) M().settingsSub('index'); if (has('openTool')) S().openTool('settings', { pane: 'intelligence' }); });
      box.appendChild(h('p', { class: 'chat-hist-note' }, 'Chat history is off — conversations are forgotten when Strom quits. ', link));
    }
    if (!chats.length) { box.appendChild(h('p', { class: 'chat-hist-empty', text: 'No conversations yet.' })); return; }
    const ul = h('ul', { class: 'chat-hist-list', 'aria-labelledby': 'chat-hist-h' });
    for (const c of chats) {
      const title = c.title || 'Untitled';
      const open = h('button', { type: 'button', class: 'chat-hist-open' + (c.id === st.convId ? ' current' : ''), 'data-id': c.id, 'aria-current': c.id === st.convId ? 'true' : null },
        h('span', { class: 'chat-hist-title', text: title }),
        h('span', { class: 'chat-hist-meta', text: [fmtWhen(c.updated), c.turns ? `${Math.ceil(c.turns / 2)} ${plural(Math.ceil(c.turns / 2), 'question')}` : ''].filter(Boolean).join(' · ') }));
      open.addEventListener('click', () => openConversation(c.id));
      const del = h('button', { type: 'button', class: 'mind-icon-btn chat-hist-del', 'aria-label': 'Delete conversation ' + quote(title), title: 'Delete' }, sv('i-trash'));
      del.addEventListener('click', () => deleteConversation(c.id, title));
      ul.appendChild(h('li', { class: 'chat-hist-item', 'data-id': c.id }, open, del));
    }
    box.appendChild(ul);
    if (focus) { const f = $('.chat-hist-open', box); if (f) f.focus(); }
  }
  async function openConversation(id) {
    if (st.streaming) stopStreaming();
    let d;
    try { d = await API.chat(id); }
    catch (err) { toast(err && err.status === 404 ? 'This conversation is gone' : errText(err), 'error'); loadHistory(); return; }
    st.convId = d.id || id;
    st.title = d.title || '';
    st.turns = pairTurns(d);
    const lastScope = st.turns.slice().reverse().find((t) => t.scope);
    if (lastScope) setScope(scopeFromBody(lastScope.scope), true);
    toggleHistory(false);
    renderLog();
    renderModel();
    focusInput();
    announce('Opened ' + quote(st.title || 'conversation'));
  }
  function scopeFromBody(b) {
    if (!b || !b.kind || b.kind === 'all') return { kind: 'all', label: 'All files' };
    if (b.kind === 'folder') return { kind: 'folder', value: b.value, label: 'This folder: ' + basename(b.value) };
    if (b.kind === 'selection') { const ps = arr(b.paths).length ? arr(b.paths) : b.value ? [b.value] : []; return { kind: 'selection', paths: ps, label: ps.length === 1 ? 'Selection: ' + basename(ps[0]) : `Selection: ${ps.length} items` }; }
    if (b.kind === 'ask') return { kind: 'ask', value: b.value, label: 'Ask: ' + b.value };
    return { kind: b.kind, value: b.value, label: b.value };
  }
  async function deleteConversation(id, title) {
    try { await API.del(id); }
    catch (err) { if (!(err && err.status === 404)) { toast(errText(err), 'error'); return; } }
    if (id === st.convId) newChat(false, true);
    toast('Deleted ' + quote(title));
    await loadHistory();
    const f = $('#chat-history .chat-hist-open') || $('#chat-history-btn');
    if (f) f.focus();
  }
  async function clearHistory() {
    const kit = K();
    const ok = kit ? await kit.confirmDlg({ title: 'Clear chat history?', text: 'All saved conversations are deleted. Your files aren’t touched.', okLabel: 'Clear History', danger: true }) : true;
    if (!ok) return;
    try { const r = await API.clear(); toast(`Chat history cleared${r && r.removed != null ? ' (' + r.removed + ')' : ''}`, 'success'); }
    catch (err) { toast(notAvail(err) ? 'Chat history isn’t available' : errText(err), 'error'); return; }
    const wasOpen = st.historyOpen;
    newChat(false, true);
    if (wasOpen) loadHistory(true);
  }
  function newChat(focus, keepHistoryOpen) {
    if (st.streaming) stopStreaming();
    st.convId = null;
    st.title = '';
    st.turns = [];
    st.scopeChosen = false;
    st.attachments = [];
    renderAttachments();
    setScope(contextScope());
    if (st.historyOpen && !keepHistoryOpen) toggleHistory(false);
    renderLog();
    renderModel();
    if (focus) { focusInput(); announce('New chat'); }
  }

  // ------------------------------------------------------------------ Settings › Intelligence › Index (+ chat settings)
  async function indexPane(k, helpers) {
    const { row, note, sep, labelFor, pushBtn } = k;
    const { saveAIWith, aiSettings, statusBadge } = helpers || {};
    let d;
    try { d = await API.status(); }
    catch (err) { return [row('', note(notAvail(err) ? 'The passage index isn’t available in this version.' : 'Couldn’t load the index status: ' + errText(err)))]; }
    const out = [];
    const ix = d || {};
    const busy = !!ix.running || +ix.pending > 0;
    const state = h('div', { class: 'mind-inline', id: 'chat-index-state', 'data-running': busy ? 'true' : 'false' },
      statusBadge ? statusBadge(busy ? null : true, busy ? `Reading files… ${num(+ix.pending || 0)} to go` : 'Up to date') : h('span', { text: busy ? 'Reading files…' : 'Up to date' }));
    out.push(row('Index:', state));
    out.push(row('Contents:', h('span', { id: 'chat-index-counts', text: `${num(+ix.files || 0)} ${plural(+ix.files || 0, 'file')} · ${num(+ix.passages || 0)} ${plural(+ix.passages || 0, 'passage')}` + (+ix.embedded ? ` · ${num(+ix.embedded)} with model vectors` : '') })));
    const meth = ix.methods || {};
    const mtxt = [['go', 'built-in readers'], ['native', 'macOS PDFKit'], ['textutil', 'textutil'], ['mdls', 'Spotlight']].filter(([key]) => +meth[key] > 0).map(([key, l]) => `${l} ${num(+meth[key])}`).join(', ');
    if (mtxt) out.push(row('Read with:', h('span', { class: 'mind-dim', text: mtxt })));
    if (ix.lastRun) out.push(row('Last change:', h('span', { class: 'mind-dim', text: fmtWhen(ix.lastRun) })));
    const failed = arr(ix.failed);
    const fc = +ix.failedCount || failed.length;
    const list = h('div', { class: 'mind-list chat-failed', id: 'chat-index-failed', role: 'list', 'aria-label': 'Files that couldn’t be read' },
      failed.length ? failed.slice(0, 200).map((f) => {
        const show = h('button', { type: 'button', class: 'set-mini', 'aria-label': 'Show ' + (f.name || basename(f.path)), title: 'Show in Strom' }, 'Show');
        show.addEventListener('click', () => { if (has('openTool')) { const kit = K(); if (kit && kit.closeModal) kit.closeModal(); } if (has('reveal')) S().reveal(f.path); });
        return h('div', { class: 'mind-list-row chat-failed-row', role: 'listitem', 'data-path': f.path },
          sv('ft-file', 'fi'),
          h('span', { class: 'mind-list-path', title: f.path }, h('span', { class: 'chat-failed-name', text: f.name || basename(f.path) }), h('span', { class: 'chat-failed-reason', text: f.reason || 'Couldn’t read this file' })),
          show);
      }) : h('div', { class: 'mind-dim', text: 'None — every file could be read.' }));
    out.push(row(`Couldn’t read (${num(fc)}):`, list));
    if (fc > failed.length) out.push(row('', note(`Showing the newest ${failed.length}.`)));
    const rebuild = pushBtn('Rebuild Index…', { id: 'chat-index-rebuild', onClick: async () => {
      const kit = K();
      const ok = kit ? await kit.confirmDlg({ title: 'Rebuild the passage index?', text: 'Strom reads the text of every watched file again. Answers may be incomplete until it’s done.', okLabel: 'Rebuild' }) : true;
      if (!ok) return;
      try { const r = await API.rebuild(); toast(`Rebuilding the index${r && r.queued != null ? ` — ${num(r.queued)} ${plural(+r.queued, 'file')}` : ''}`, 'success'); k.rebuild(); }
      catch (err) { toast(notAvail(err) ? 'Rebuilding isn’t available' : errText(err), 'error'); }
    } });
    out.push(row('', rebuild));
    out.push(row('', note('Text is extracted on this Mac (also when “Use AI models” is off) for folders whose privacy isn’t Off. Limits: ' +
      `${Math.round(((ix.limits && ix.limits.maxTextBytes) || 2097152) / 1048576)} MB of text and ${Math.round(((ix.limits && ix.limits.maxFileBytes) || 52428800) / 1048576)} MB per file.`)));
    out.push(sep());
    // chat settings (§20.8: chat.keepHistory, chat.k)
    const ai = aiSettings ? await aiSettings() : null;
    const chatSet = (ai && ai.chat) || {};
    const keep = h('input', { type: 'checkbox', id: 'chat-keep-history', checked: chatSet.keepHistory !== false });
    keep.addEventListener('change', async () => {
      const on = keep.checked;
      const ok = saveAIWith ? await saveAIWith(k, (a) => { a.chat = Object.assign({}, a.chat || {}, { keepHistory: on }); }) : false;
      if (!ok) { keep.checked = !on; return; }
      st.keepHistory = on;
      if (st.historyOpen) loadHistory();
    });
    out.push(row('Chat:', h('label', { class: 'set-check', for: 'chat-keep-history' }, keep, h('span', { text: 'Keep chat history' }))));
    out.push(row('', note('Conversations are saved on this Mac only. Turning this off keeps what’s already saved — use Clear History to delete it.')));
    const kSel = h('select', { id: 'chat-k', class: 'set-select' }, [4, 8, 12, 20].map((n) => h('option', { value: String(n), text: `${n} passages` })));
    kSel.value = String([4, 8, 12, 20].includes(+chatSet.k) ? +chatSet.k : 8);
    kSel.addEventListener('change', () => saveAIWith && saveAIWith(k, (a) => { a.chat = Object.assign({}, a.chat || {}, { k: +kSel.value }); }));
    out.push(row(labelFor('Answer from:', 'chat-k'), kSel));
    const clr = pushBtn('Clear History…', { id: 'chat-settings-clear', onClick: () => clearHistory() });
    out.push(row('', clr));
    return out;
  }
  // Settings › Intelligence › Agents: "Agents may use Strom's model" (§20.8 mcp.agentsMayUseModel)
  async function agentsRows(k, helpers) {
    if (!available()) return [];
    const { row, note } = k;
    const { saveAIWith, aiSettings } = helpers || {};
    const ai = aiSettings ? await aiSettings() : null;
    const cb = h('input', { type: 'checkbox', id: 'mind-agents-model', checked: !!(ai && ai.mcp && ai.mcp.agentsMayUseModel) });
    cb.addEventListener('change', async () => {
      const on = cb.checked;
      const ok = saveAIWith ? await saveAIWith(k, (a) => { a.mcp = Object.assign({}, a.mcp || {}, { agentsMayUseModel: on }); }) : false;
      if (!ok) cb.checked = !on;
    });
    return [
      row('Strom’s model:', h('label', { class: 'set-check', for: 'mind-agents-model' }, cb, h('span', { text: 'Agents may use Strom’s model' }))),
      row('', note('Lets agents ask Strom for a finished answer (strom_chat), computed by your chat model. Off: agents still get the matching passages (strom_passages) from folders visible to them and answer with their own model.'))
    ];
  }

  // ------------------------------------------------------------------ commands (app.js run('mind-chat' | 'mind-ask' | 'mind-chat-selection'))
  function command(id, ctx) {
    ctx = ctx || {};
    switch (id) {
      case 'toggle': if (isOpen() && panel().contains(document.activeElement)) toggle(false); else if (isOpen()) focusInput(); else toggle(true); break;
      case 'open': toggle(true, { focus: ctx.focus !== false }); break;
      case 'close': toggle(false); break;
      case 'new': toggle(true, { focus: false, quiet: true }); newChat(true); break;
      case 'history': toggle(true, { focus: false, quiet: true }); if (!st.historyOpen) toggleHistory(true); break;
      case 'ask': {   // ⇧⌘Space from the Ask field / "Answer" mode: open Chat with the question
        toggle(true, { focus: false, quiet: true });
        const q = String(ctx.question || '').trim();
        if (q && available()) {
          if (has('exitSearch')) { const si = $('#search-input'); if (si) si.value = ''; }
          ask(q);
        }
        focusInput();
        break;
      }
      case 'selection': {   // row menu "Ask About This File…" (1.1.1): attach the items as chips
        const sc = selectionScope(ctx.entries);
        toggle(true, { focus: false, quiet: true });
        if (sc) {
          if (st.turns.length) newChat(false);
          attachPaths(sc.paths, { entries: ctx.entries || [], focus: false });
        }
        focusInput();
        break;
      }
      case 'attach': attachSelection(); break;
      default: break;
    }
  }

  // ------------------------------------------------------------------ availability + events
  async function probe() {
    try { await API.chats(); st.avail = true; }
    catch (err) { st.avail = notAvail(err) || (err && err.status === 503) ? false : (err && err.status === 403 ? true : st.avail === null ? false : st.avail); }
    if (st.avail) onAvailable();
    else if (isOpen()) renderUnavailable();
    return st.avail;
  }
  function onAvailable() {
    if (has('renderAskMode')) S().renderAskMode();
    if (M() && M().renderSection) M().renderSection();
    if (st.built) { renderLog(); renderModel(); }
  }
  document.addEventListener('strom:mind', (e) => {
    const m = e.detail || {};
    if (m.what === 'models' || m.what === 'ollama') { if (M() && M().loadModels) M().loadModels().then(renderModel); }
    if (m.what === 'index') {
      clearTimeout(idxTimer);
      idxTimer = setTimeout(() => { const s = $('#chat-index-state'); if (s && window.StromTools && StromTools.isOpen()) { const t = $('#mind-sub-index'); if (t && t.getAttribute('aria-selected') === 'true') t.click(); } }, 1200);
    }
  });
  let idxTimer = 0;
  // the scope follows the context (entity / cluster page) until the user picks one or the conversation started
  document.addEventListener('strom:view', () => { if (isOpen() && !st.scopeChosen && !st.turns.length) setScope(contextScope()); if (isOpen()) refreshSuggestions(); });
  document.addEventListener('strom:selection', () => { if (isOpen() && !st.turns.length) refreshSuggestions(); });

  async function init() {
    try { if (S().whenReady) await S().whenReady; } catch (_) { /* ignore */ }
    if (st.open) { const p = panel(); if (p) { build(); p.hidden = false; $('#main').classList.add('with-chat'); renderUnavailable(); } }
    // wait for Strom Mind (its status call) before probing the chat routes
    for (let i = 0; i < 60; i++) {
      const mm = M();
      if (mm && mm._state && mm._state.avail !== null) break;
      await new Promise((r) => setTimeout(r, 250));
    }
    const mm = M();
    if (mm && mm._state && mm._state.avail === false) { st.avail = false; if (isOpen()) renderUnavailable(); return; }
    await probe();
    if (st.open && st.avail) { if (!st.scopeChosen) setScope(contextScope()); renderLog(); if (mm && mm.loadModels) mm.loadModels().then(renderModel); }
  }

  window.StromChat = {
    available, isOpen, toggle, command, ask, newChat, restore, indexPane, agentsRows,
    attach: attachPaths, attachSelection, clearAttachments, dropTargetAt, dropPaths, dropHighlight,
    // for tests / debugging
    _state: st, _probe: probe, _locLabel: locLabel
  };
  init();
})();
