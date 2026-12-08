/* Local connections — Settings › Intelligence › Connections, the person / thread / meeting part of entity pages,
 * and Meetings by Date (DESIGN §19.21). Mail (.eml, .msg), calendars (.ics), contacts (.vcf) and meeting
 * transcripts (.vtt) in the folders Strom Mind reads become people, threads and meetings. No account, no network.
 *
 *   StromConnections.pane(kit)              → rows for the settings sub-pane (kit: row, note, sep, pushBtn, flashSaved, isActive, rebuild)
 *   StromConnections.barExtra(spec, bar)    → adds the connection part to the entity page bar (spec.conn from /api/mind/entity)
 *   StromConnections.openMeetings()         → the Meetings by Date window
 *   StromConnections.monthGroups(meetings)  → pure: meetings grouped by month, newest first (tested in node)
 */
(function (root) {
  'use strict';

  const KINDS = [
    ['eml', 'Mail', '.eml'], ['msg', 'Outlook mail', '.msg'], ['ics', 'Calendars', '.ics'],
    ['vcf', 'Contacts', '.vcf'], ['vtt', 'Meeting transcripts', '.vtt']
  ];

  // ------------------------------------------------------------------ pure helpers (node-testable)
  const pad2 = (n) => String(n).padStart(2, '0');
  function monthKeyOf(ms) { const d = new Date(ms); return d.getFullYear() + '-' + pad2(d.getMonth() + 1); }
  // meetings (with .when in ms) → [{ key: '2026-03', items: [...] }], newest month first, newest meeting first;
  // meetings without a date come last under key ''.
  function monthGroups(meetings) {
    const by = new Map();
    for (const m of meetings || []) {
      const k = m && m.when ? monthKeyOf(m.when) : '';
      if (!by.has(k)) by.set(k, []);
      by.get(k).push(m);
    }
    const keys = [...by.keys()].sort((a, b) => (a === '' ? 1 : b === '' ? -1 : a < b ? 1 : a > b ? -1 : 0));
    return keys.map((key) => ({ key, items: by.get(key).slice().sort((a, b) => (b.when || 0) - (a.when || 0)) }));
  }
  // "12 mails · 3 meetings · 2 files sent"
  function personSummary(c) {
    const parts = [];
    const n = (v, one, many) => v + ' ' + (v === 1 ? one : many);
    if (c.mails) parts.push(n(c.mails, 'mail', 'mails'));
    const mt = (c.meetings || []).length;
    if (mt) parts.push(n(mt, 'meeting', 'meetings'));
    if (c.sent) parts.push(n(c.sent, 'file sent', 'files sent'));
    if (c.contacts) parts.push(n(c.contacts, 'contact card', 'contact cards'));
    return parts.join(' · ');
  }
  // "Wed 4 Mar 2026, 10:00–11:00" (all-day: no time)
  function whenText(from, until, locale) {
    if (!from) return '';
    const d = new Date(from);
    let fmtD, fmtT;
    try {
      fmtD = new Intl.DateTimeFormat(locale || 'en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
      fmtT = new Intl.DateTimeFormat(locale || 'en-GB', { hour: '2-digit', minute: '2-digit' });
    } catch (_) { return d.toISOString().slice(0, 16).replace('T', ' '); }
    const midnight = d.getHours() === 0 && d.getMinutes() === 0;
    let s = fmtD.format(d);
    if (!midnight || (until && until - from < 86400000)) {
      s += ', ' + fmtT.format(d);
      if (until && until > from && until - from < 86400000) s += '–' + fmtT.format(new Date(until));
    }
    return s;
  }

  const api = { monthGroups, personSummary, whenText, KINDS };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }

  // ------------------------------------------------------------------ page helpers
  const S = () => window.strom || {};
  const has = (n) => typeof S()[n] === 'function';
  const K = () => (window.StromTools && window.StromTools.kit) || null;
  const M = () => window.StromMind || null;
  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const k in attrs) {
        const v = attrs[k];
        if (v === undefined || v === null || v === false) continue;
        if (k === 'class') el.className = v;
        else if (k === 'text') el.textContent = v;
        else if (k === 'hidden') el.hidden = !!v;
        else if (k === 'checked' || k === 'disabled' || k === 'value') el[k] = v;
        else el.setAttribute(k, v === true ? '' : v);
      }
    }
    for (const kid of kids.flat()) if (kid !== null && kid !== undefined && kid !== false) el.appendChild(typeof kid === 'string' ? document.createTextNode(kid) : kid);
    return el;
  }
  const toast = (m, k) => { if (has('toast')) S().toast(m, k || 'info'); };
  const tildify = (p) => { const home = has('home') ? S().home() : ''; return home && p && (p === home || p.startsWith(home + '/')) ? '~' + p.slice(home.length) : (p || ''); };
  const untildify = (p) => { const home = has('home') ? S().home() : ''; return home && /^~(\/|$)/.test(p) ? home + p.slice(1) : p; };
  const basename = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i >= 0 ? s.slice(i + 1) : s; };
  const dirname = (p) => { const s = String(p || '').replace(/\/+$/, ''); const i = s.lastIndexOf('/'); return i > 0 ? s.slice(0, i) : '/'; };
  const num = (n) => { try { return new Intl.NumberFormat(navigator.language || 'en-US').format(n); } catch (_) { return String(n); } };
  const locale = () => (has('locale') ? S().locale() : undefined) || undefined;
  const errText = (e) => (e && e.message) || String(e);
  async function call(method, path, body) {
    if (!has('api')) throw new Error('Strom isn’t ready');
    return S().api(method, path, body);
  }
  const openEntity = (ref) => { const m = M(); if (m && m.openEntity) m.openEntity(ref); };
  const kindLabel = (k) => { const x = KINDS.find((y) => y[0] === k); return x ? x[1] : k; };
  function countsText(counts) {
    return KINDS.filter(([k]) => counts && counts[k]).map(([k, , ext]) => num(counts[k]) + ' ' + ext).join(' · ');
  }

  // ------------------------------------------------------------------ Settings › Intelligence › Connections
  async function pane(k) {
    const { row, note, sep, pushBtn, flashSaved, isActive } = k;
    let d;
    try { d = await call('GET', '/api/mind/connections'); }
    catch (err) { return [row('', note(err && err.status === 404 ? 'Connections aren’t available in this version of Strom.' : 'Couldn’t load connections: ' + errText(err)))]; }
    const out = [];
    out.push(row('', note('Strom Mind turns mail, calendars, contacts and meeting transcripts in the folders it reads into people, threads and meetings. Everything stays on this Mac: no account, no network. Privacy levels apply as for every file; Off folders are never read.')));
    // kinds
    const kinds = h('div', { class: 'conn-kinds', role: 'group', 'aria-label': 'Kinds of connections' });
    for (const [key, label, ext] of KINDS) {
      const id = 'conn-kind-' + key;
      const cb = h('input', { type: 'checkbox', id, checked: d.kinds ? d.kinds[key] !== false : true });
      const n = (d.counts && d.counts[key]) || 0;
      cb.addEventListener('change', async () => {
        cb.disabled = true;
        try {
          d = await call('POST', '/api/mind/connections', { kinds: { [key]: cb.checked } });
          flashSaved(true);
          toast(cb.checked ? kindLabel(key) + ': Strom Mind reads these files for people, threads and meetings' : kindLabel(key) + ': people, threads and meetings from these files are gone');
          renderSummary();
        } catch (err) { cb.checked = !cb.checked; flashSaved(false); toast('Couldn’t change it: ' + errText(err), 'error'); }
        cb.disabled = false;
      });
      kinds.appendChild(h('label', { class: 'set-check conn-kind', for: id }, cb,
        h('span', { class: 'conn-kind-name', text: label }), h('span', { class: 'conn-kind-ext', text: ext }),
        h('span', { class: 'conn-kind-count', text: n ? num(n) + (n === 1 ? ' file' : ' files') : 'none found' })));
    }
    out.push(row('Read for connections:', kinds));
    out.push(row('', note('Off: the files stay ordinary files (their text is still searchable), but no people, threads or meetings are made from them.')));
    // summary
    const summary = h('div', { class: 'conn-summary', role: 'status', 'aria-live': 'polite' });
    const meetingsBtn = pushBtn('Meetings by Date…', { id: 'conn-meetings', onClick: () => openMeetings() });
    function renderSummary() {
      summary.textContent = '';
      const items = [['People', d.people || 0], ['Threads', d.threads || 0], ['Meetings', d.meetings || 0]];
      for (const [label, v] of items) summary.appendChild(h('span', { class: 'conn-stat' }, h('strong', { text: num(v) }), ' ' + label));
    }
    renderSummary();
    out.push(row('Found:', h('div', { class: 'conn-inline' }, summary, meetingsBtn)));
    out.push(row('', note('People are known by their e-mail address: two people with the same name stay two. Open them in the sidebar under People, Threads and Meetings.')));
    // where they are
    const places = h('ul', { class: 'conn-places', 'aria-label': 'Folders with connection files' });
    function renderPlaces(list, empty) {
      places.textContent = '';
      if (!list || !list.length) { places.appendChild(h('li', { class: 'conn-empty', text: empty })); return; }
      for (const p of list.slice(0, 8)) {
        const b = h('button', { type: 'button', class: 'conn-place', title: 'Show ' + tildify(p.path) },
          h('span', { class: 'conn-place-path', text: tildify(p.path) }), h('span', { class: 'conn-place-count', text: countsText(p.counts) }));
        b.addEventListener('click', () => { if (has('navigateSelect')) S().navigateSelect(p.path, []); const kit = K(); if (kit && kit.current && kit.current()) { const c = kit.current(); if (c.close) c.close(); } });
        places.appendChild(h('li', null, b));
      }
    }
    renderPlaces(d.places, 'No mail, calendar, contact or transcript files in the folders Strom Mind reads yet.');
    out.push(sep(), row('Where they are:', places));
    // detect in another folder
    const input = h('input', { type: 'text', id: 'conn-detect-path', class: 'set-input conn-path', placeholder: 'A folder, for example ~/Documents/Mail Export', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Folder to look in' });
    const cur = has('current') ? S().current() : '';
    if (cur && cur.startsWith('/')) input.value = tildify(cur);
    const result = h('div', { class: 'conn-result', role: 'status', 'aria-live': 'polite' });
    const go = pushBtn('Detect', { id: 'conn-detect' });
    async function detect() {
      const folder = untildify(input.value.trim());
      result.textContent = '';
      if (!folder) { result.appendChild(note('Type a folder first.')); return; }
      go.disabled = true;
      result.appendChild(h('span', { class: 'conn-dim', text: 'Looking…' }));
      try {
        const r = await call('POST', '/api/mind/connections/detect', { folder });
        if (!isActive()) return;
        result.textContent = '';
        const total = Object.values(r.counts || {}).reduce((a, b) => a + b, 0);
        result.appendChild(h('div', { class: 'conn-result-line', text: total ? countsText(r.counts) + (r.truncated ? ' (and maybe more: the folder is large)' : '') : 'No mail, calendar, contact or transcript files in this folder.' }));
        if (r.places && r.places.length) renderPlaces(r.places, '');
        if (total && !r.watched) {
          const add = pushBtn('Let Strom Mind Read This Folder', { id: 'conn-add-root' });
          add.addEventListener('click', async () => {
            add.disabled = true;
            try {
              const cur2 = await call('GET', '/api/mind/roots');
              const roots = ((cur2 && cur2.settings && cur2.settings.roots) || []).slice();
              if (!roots.includes(r.folder)) roots.push(r.folder);
              await call('POST', '/api/mind/roots', { roots });
              toast('Strom Mind reads ' + basename(r.folder) + ' now', 'success');
              add.replaceWith(h('span', { class: 'conn-dim', text: 'Strom Mind reads this folder now. People, threads and meetings appear as it goes.' }));
            } catch (err) { add.disabled = false; toast('Couldn’t add the folder: ' + errText(err), 'error'); }
          });
          result.appendChild(add);
        } else if (total) result.appendChild(h('div', { class: 'conn-dim', text: 'Strom Mind already reads this folder.' }));
      } catch (err) {
        result.textContent = '';
        result.appendChild(h('div', { class: 'conn-error', text: errText(err) }));
      } finally { go.disabled = false; }
    }
    go.addEventListener('click', detect);
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); detect(); } });
    out.push(row(h('label', { for: 'conn-detect-path', text: 'Detect in a folder:' }), h('div', { class: 'conn-inline' }, input, go)));
    out.push(row('', note('For mail you exported or a calendar you saved: Strom lists the folder by name only (nothing is opened) and skips Off and hidden folders. It reads the files only after you let it.')), row('', result));
    return out;
  }

  // ------------------------------------------------------------------ entity page bar
  function chip(text, onClick, title) {
    if (!onClick) return h('span', { class: 'mind-chip static', text, title: title || null });
    const b = h('button', { type: 'button', class: 'mind-chip conn-chip', text, title: title || null });
    b.addEventListener('click', onClick);
    return b;
  }
  function barExtra(spec, bar) {
    const c = spec && spec.conn;
    if (!c || !bar) return;
    const box = h('div', { class: 'conn-bar', role: 'group', 'aria-label': c.kind === 'person' ? 'Person' : c.kind === 'thread' ? 'Thread' : 'Meeting' });
    if (c.kind === 'person') {
      for (const e of (c.emails || []).slice(0, 3)) box.appendChild(chip(e, null, 'E-mail address'));
      const s = personSummary(c);
      if (s) box.appendChild(h('span', { class: 'mind-bar-dim', text: s }));
      const ms = (c.meetings || []).slice(0, 4), ts = (c.threads || []).slice(0, 4);
      if (ms.length) box.appendChild(h('span', { class: 'conn-label', text: 'Meetings:' }));
      for (const m of ms) box.appendChild(chip(m.name, () => openEntity({ id: m.id, name: m.name, type: 'meeting' }), 'Meeting · ' + whenText(m.when, 0, locale())));
      if (ts.length) box.appendChild(h('span', { class: 'conn-label', text: 'Threads:' }));
      for (const t of ts) box.appendChild(chip(t.name, () => openEntity({ id: t.id, name: t.name, type: 'thread' }), 'Thread · ' + (t.count || 0) + ((t.count || 0) === 1 ? ' message' : ' messages')));
    } else if (c.kind === 'thread') {
      const msgs = c.messages || [];
      box.appendChild(h('span', { class: 'mind-bar-dim', text: msgs.length + (msgs.length === 1 ? ' message' : ' messages') }));
      for (const p of (c.people || []).slice(0, 6)) box.appendChild(chip(p.name || p.email, () => openEntity({ id: p.id, name: p.name, type: 'person' }), p.email));
      if (msgs.length) {
        const ol = h('ol', { class: 'conn-messages', 'aria-label': 'Messages, oldest first' });
        for (const m of msgs.slice(-8)) {
          const b = h('button', { type: 'button', class: 'conn-message', title: m.path ? tildify(m.path) : '' },
            h('span', { class: 'conn-msg-date', text: m.date ? whenText(m.date, 0, locale()) : '' }),
            h('span', { class: 'conn-msg-from', text: m.fromName || m.from || '' }));
          b.addEventListener('click', () => { if (has('showVirtual')) S().showVirtual(spec, { history: false, select: [m.path] }); });
          ol.appendChild(h('li', null, b));
        }
        box.appendChild(ol);
      }
    } else if (c.kind === 'meeting') {
      if (c.when) box.appendChild(h('span', { class: 'conn-when', text: whenText(c.when, c.until, locale()) }));
      if (c.place) box.appendChild(h('span', { class: 'mind-bar-dim', text: c.place }));
      for (const p of (c.people || []).slice(0, 8)) box.appendChild(chip(p.name || p.email, p.id ? () => openEntity({ id: p.id, name: p.name, type: 'person' }) : null, p.email));
    }
    if (box.childNodes.length) bar.appendChild(box);
  }

  // ------------------------------------------------------------------ Meetings by Date
  async function openMeetings() {
    const kit = K();
    if (!kit) return;
    const ctx = kit.openModal({ name: 'conn-meetings', title: 'Meetings by Date', icon: 'i-mind', size: 'md' });
    if (!ctx) return;
    const filter = h('input', { type: 'search', id: 'conn-meet-filter', class: 'tl-input', placeholder: 'Filter meetings', 'aria-label': 'Filter meetings', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'true' });
    const list = h('div', { class: 'conn-meet-list', role: 'list', 'aria-label': 'Meetings, newest first' });
    ctx.body.append(filter, list);
    ctx.foot.append(kit.btn('Close', { onClick: () => ctx.close() }));
    list.appendChild(kit.spinner('Loading meetings…'));
    let all = [];
    try { all = ((await call('GET', '/api/mind/connections/meetings?limit=2000')) || {}).meetings || []; }
    catch (err) { list.textContent = ''; list.appendChild(h('p', { class: 'tl-empty', text: 'Couldn’t load meetings: ' + errText(err) })); return; }
    let monthFmt;
    try { monthFmt = new Intl.DateTimeFormat(locale() || 'en-GB', { month: 'long', year: 'numeric' }); } catch (_) { monthFmt = null; }
    function render() {
      const q = filter.value.trim().toLowerCase();
      const ms = q ? all.filter((m) => (m.name + ' ' + (m.place || '')).toLowerCase().includes(q)) : all;
      list.textContent = '';
      if (!ms.length) { list.appendChild(h('p', { class: 'tl-empty', text: all.length ? 'No meeting matches.' : 'No meetings yet. Calendars (.ics) and meeting transcripts (.vtt) in the folders Strom Mind reads appear here.' })); return; }
      for (const g of monthGroups(ms)) {
        const [y, mo] = g.key.split('-');
        const label = g.key ? (monthFmt ? monthFmt.format(new Date(+y, +mo - 1, 1)) : g.key) : 'No date';
        list.appendChild(h('h3', { class: 'conn-month', text: label }));
        for (const m of g.items) {
          const b = h('button', { type: 'button', class: 'conn-meet', role: 'listitem' },
            h('span', { class: 'conn-meet-when', text: whenText(m.when, m.until, locale()) }),
            h('span', { class: 'conn-meet-name', text: m.name }),
            h('span', { class: 'conn-meet-meta', text: [m.place, m.people ? m.people + (m.people === 1 ? ' person' : ' people') : '', m.paths.length + (m.paths.length === 1 ? ' file' : ' files')].filter(Boolean).join(' · ') }));
          b.addEventListener('click', () => { ctx.close(); openEntity({ id: m.id, name: m.name, type: 'meeting' }); });
          list.appendChild(b);
        }
      }
    }
    filter.addEventListener('input', render);
    render();
    if (kit.focusFirst) kit.focusFirst(ctx.el);
  }

  root.StromConnections = Object.assign(api, { pane, barExtra, openMeetings });
})(typeof window !== 'undefined' ? window : this);
