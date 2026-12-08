/*
 * health.js: Settings › Health (PLAN E5) and the configuration export/import (PLAN E6).
 *
 *   StromHealth.settingsPane(f)   the Health pane: engine status, Copy / Save Diagnostics (a redacted report)
 *   StromHealth.configRows(f)     rows for Settings › Advanced: Export… (privacy levels only when ticked), Import…
 *   StromTools.open('config-import')   the import window: choose a file, preview what changes, import (undoable)
 *
 * Engine: GET /api/health, GET /api/health/report, POST /api/health/report/save, /api/config/* (health.go,
 * config_io.go). Nothing here is sent anywhere: the report is copied or saved on this Mac.
 */
(function () {
  'use strict';
  const T = () => window.StromTools;
  const K = () => T().kit;
  const S = () => window.strom || {};
  // a toast with a button (the core's toast; the kit's has none)
  function toastAct(msg, kind, ms, action) {
    const s = S();
    if (s.toast) s.toast(msg, kind, ms, action); else K().toast(msg, kind);
  }

  // ------------------------------------------------------------------ formatting (pure, tested in web/jstest/health.test.js)
  function fmtUptime(sec) {
    sec = Math.max(0, Math.floor(sec || 0));
    const d = Math.floor(sec / 86400), h = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60);
    if (d) return d + ' d ' + h + ' h';
    if (h) return h + ' h ' + m + ' min';
    if (m) return m + ' min';
    return sec + ' s';
  }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : (many || one + 's')); }
  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' bytes';
    const u = ['KB', 'MB', 'GB', 'TB']; let i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
    return (n >= 10 ? Math.round(n) : Math.round(n * 10) / 10) + ' ' + u[i];
  }
  function when(ms) {
    if (!ms) return 'never';
    try { return new Date(ms).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }); } catch (_) { return new Date(ms).toISOString(); }
  }
  // the lines of the Health pane: [label, text, state] with state 'ok' | 'bad' | 'unknown' | ''
  function healthLines(hh) {
    const out = [];
    out.push(['Strom:', (hh.version || '?') + ' (build ' + (hh.build || '?') + ')' + (hh.experimental ? ', experimental build' : '') + (hh.testMode ? ', test mode' : '') + ' · running for ' + fmtUptime(hh.uptimeSec), '']);
    const d = hh.data || {};
    out.push(['Data folder:', fmtBytes(d.bytes) + ' in ' + plural(d.files || 0, 'file') + (d.truncated ? ' (or more)' : ''), '']);
    const m = hh.mind || {};
    if (m.state === 'not started' || m.state === 'unavailable') {
      out.push(['Strom Mind:', m.state === 'unavailable' ? 'Not available (its store can\'t be created)' : 'Not started yet', m.state === 'unavailable' ? 'bad' : 'unknown']);
    } else {
      const st = { running: 'Running', paused: 'Paused', scanning: 'Reading folders…', stopped: 'Stopped' }[m.state] || m.state;
      out.push(['Strom Mind:', st + ' · ' + plural(m.roots || 0, 'folder') + (m.offlineRoots ? ' (' + m.offlineRoots + ' not connected)' : ''), m.state === 'stopped' ? 'bad' : 'ok']);
      out.push(['', plural(m.files || 0, 'file') + ' known, ' + plural(m.indexed || 0, 'file') + ' read into ' + plural(m.passages || 0, 'passage') + (m.pending ? ', ' + m.pending + ' waiting' : ''), '']);
      const un = m.unreadable || {};
      const keys = Object.keys(un).sort();
      if (keys.length) out.push(['', 'Not read: ' + keys.map((k) => un[k] + ' ' + k).join(', '), '']);
      if (m.failed) out.push(['', plural(m.failed, 'file') + ' could not be read', 'bad']);
      out.push(['', 'Last scan: ' + when(m.lastScan), '']);
      const c = m.connections;
      if (c) {
        const on = ['eml', 'msg', 'ics', 'vcf', 'vtt'].filter((k) => (c.kinds || {})[k]);
        out.push(['Connections:', (on.length ? on.join(', ') + ' on' : 'All kinds off') + ' · ' + plural(c.people || 0, 'person', 'people') + ', ' + plural(c.threads || 0, 'thread') + ', ' + plural(c.meetings || 0, 'meeting'), '']);
      }
      out.push(...upgradeLines(hh));
    }
    const stores = hh.stores || [];
    if (!stores.length) out.push(['Stores:', 'No problems', 'ok']);
    for (const s of stores) out.push([stores.indexOf(s) ? '' : 'Stores:', (s.name || s.file) + ': ' + (s.message || s.kind), 'bad']);
    const deg = hh.degraded || [];
    if (!deg.length) out.push(['Engine parts:', 'All running', 'ok']);
    for (const p of deg) out.push([deg.indexOf(p) ? '' : 'Engine parts:', p.part + (p.panic ? ' stopped' : ' failed') + (p.count > 1 ? ' ' + p.count + ' times' : '') + ': ' + p.error, 'bad']);
    const w = hh.watcher || {};
    out.push(['File watcher:', w.backend ? w.backend + ' · ' + plural(w.folders || 0, 'folder') + ' for windows, ' + (w.internal || 0) + ' for rules and Strom Mind' : 'Not started yet (starts with the first window)', w.backend ? 'ok' : 'unknown']);
    const vol = hh.stalled || [];
    out.push(['Volumes:', vol.length ? 'Not answering: ' + vol.join(', ') : 'All answering', vol.length ? 'bad' : 'ok']);
    out.push(...storageLines(hh));
    const r = hh.rules || {};
    out.push(['Folder rules:', plural(r.total || 0, 'rule') + ', ' + (r.enabled || 0) + ' on' + (r.enabled ? ' · ' + (r.watching ? 'watching ' + plural(r.folders || 0, 'folder') : 'not watching') : ''), r.enabled && !r.watching ? 'bad' : '']);
    if (r.logErrors) out.push(['', plural(r.logErrors, 'error') + ' in the rules log', 'bad']);
    const jc = (hh.jobs && hh.jobs.counts) || {};
    const jobs = Object.keys(jc).filter((k) => jc[k]).sort().map((k) => jc[k] + ' ' + k);
    out.push(['Jobs:', jobs.length ? jobs.join(', ') : 'None', '']);
    return out;
  }

  // the conversion after an upgrade (1.3.0): the word index built again, vectors converted, files read again
  function upgradeLines(hh) {
    const out = [];
    const u = hh.upgrade || {};
    const w = u.wordIndex || {};
    if (w.building) {
      const pct = w.total ? Math.floor(100 * (w.done || 0) / w.total) : 0;
      out.push(['', 'Rebuilding the word index after the update: ' + pct + ' % (' + (w.done || 0) + ' of ' + plural(w.total || 0, 'file') + '). Searching the text of documents finds less until it is done.', 'unknown']);
    }
    const c = u.conversion || {};
    if (c.running || (c.started && !c.finished)) {
      const parts = [];
      if (c.recompute) parts.push((c.recomputed || 0) + ' of ' + c.recompute + ' converted without reading the files');
      if (c.toRead) parts.push((c.read || 0) + ' of ' + plural(c.toRead, 'file') + ' read again' + (c.connections ? ' (' + plural(c.connections, 'mail, calendar or contact file', 'mail, calendar and contact files') + ' among them)' : '') + (c.running ? ', when the Mac is idle' : ''));
      out.push(['', 'Updating the index after the update: ' + (parts.join('; ') || 'starting') + (c.running ? '' : ' — continues at the next start'), 'unknown']);
    }
    return out;
  }
  // storage probes ("where your files are") that ran into their time limit
  function storageLines(hh) {
    const s = hh.storage || {};
    if (!s.stalls) return [];
    return [['', 'Storage checks timed out ' + (s.stalls === 1 ? 'once' : s.stalls + ' times') + ' (last ' + when(s.lastStall) + '): a cloud provider or network volume was slow', 'bad']];
  }

  // ------------------------------------------------------------------ Health pane
  function badge(state, text) {
    const { h } = K();
    if (!state) return h('span', { class: 'hl-text', text });
    return h('span', { class: 'set-status hl-status ' + state }, h('span', { class: 'set-dot', 'aria-hidden': 'true' }),
      h('span', { class: 'tl-sr', text: state === 'ok' ? 'OK: ' : (state === 'bad' ? 'Problem: ' : 'Unknown: ') }), h('span', { class: 'hl-text', text }));
  }

  async function copyReport() {
    const { api, copyText, toast } = K();
    try {
      const r = await api('GET', '/api/health/report');
      const ok = await copyText(r.text || '');
      toast(ok ? 'Diagnostics copied. They hold no file names, paths or keys.' : 'Couldn\'t copy to the clipboard', ok ? 'success' : 'error');
    } catch (e) { toast('Couldn\'t make the report: ' + e.message, 'error'); }
  }
  async function saveReport() {
    const { api, toast } = K();
    try {
      const r = await api('POST', '/api/health/report/save', {});
      toastAct('Diagnostics saved: ' + String(r.path).split('/').pop() + '. It stays on this Mac until you send it.', 'success', 6000,
        S().reveal ? { label: 'Show', run: () => S().reveal(r.path) } : undefined);
    } catch (e) { toast('Couldn\'t save the report: ' + e.message, 'error'); }
  }

  function settingsPane(f) {
    const { h, api } = K();
    const { row, note, sep, pushBtn, isActive } = f;
    const holder = h('div', { class: 'hl-holder', id: 'hl-status', 'aria-live': 'polite' }, K().spinner('Checking…'));
    let timer = 0;
    async function load() {
      clearTimeout(timer);
      if (!isActive()) return;
      let hh;
      try { hh = await api('GET', '/api/health'); } catch (e) { if (isActive()) { holder.textContent = ''; holder.appendChild(row('', note('Couldn\'t read the engine\'s state: ' + e.message))); } return; }
      if (!isActive()) return;
      holder.textContent = '';
      for (const [label, text, state] of healthLines(hh)) holder.appendChild(row(label, badge(state, text)));
      timer = setTimeout(load, 5000);
    }
    load();
    const contains = h('details', { class: 'hl-contains' }, h('summary', { text: 'What the report holds' }),
      h('ul', null, ...(['Strom version, build, uptime', 'macOS version, processor type, memory used', 'counts and states: data folder size, Strom Mind index and connections (kinds on, number of people, threads and meetings), stores, engine parts, file watcher, volumes, rules, jobs, configuration']).map((t) => h('li', { text: t }))));
    api('GET', '/api/health/report').then((r) => {
      if (!r || !Array.isArray(r.contains)) return;
      const ul = contains.querySelector('ul'); ul.textContent = '';
      for (const t of r.contains) ul.appendChild(h('li', { text: t }));
    }).catch(() => {});
    return [
      holder,
      sep(),
      row('Diagnostics:', h('div', { class: 'set-inline' },
        pushBtn('Copy Diagnostics', { id: 'hl-copy', onClick: copyReport }),
        pushBtn('Save Diagnostics…', { id: 'hl-save', onClick: saveReport }),
        pushBtn('Refresh', { id: 'hl-refresh', onClick: () => { holder.setAttribute('aria-busy', 'true'); load().finally(() => holder.removeAttribute('aria-busy')); } }))),
      row('', note('A report for support: no file or folder names, no paths, no keys and no settings values. It stays on this Mac until you paste or send it.')),
      row('', contains)
    ];
  }

  // ------------------------------------------------------------------ configuration rows (Settings › Advanced)
  function configRows(f) {
    const { h, api, toast } = K();
    const { row, note, pushBtn } = f;
    const cb = h('input', { type: 'checkbox', id: 'cfg-privacy' });
    const warn = note('The file will hold the paths of the folders with a privacy level, including the ones set to Off.');
    warn.hidden = true;
    cb.addEventListener('change', () => { warn.hidden = !cb.checked; });
    async function exportNow() {
      try {
        const r = await api('POST', '/api/config/export', { privacy: cb.checked });
        const c = r.counts || {};
        toastAct('Configuration saved: ' + String(r.path).split('/').pop() + ' (' + [plural(c.rules || 0, 'rule'), plural(c.pins || 0, 'pin'), plural(c.workspaces || 0, 'workspace'), plural(c.smartFolders || 0, 'smart folder')].join(', ') + (cb.checked ? ', privacy levels' : '') + ')', 'success', 7000,
          S().reveal ? { label: 'Show', run: () => S().reveal(r.path) } : undefined);
      } catch (e) { toast('Couldn\'t export the configuration: ' + e.message, 'error'); }
    }
    return [
      row('Configuration:', h('div', { class: 'set-inline' },
        pushBtn('Export…', { id: 'cfg-export', onClick: exportNow }),
        pushBtn('Import…', { id: 'cfg-import', onClick: () => T().open('config-import') }))),
      row('', h('label', { class: 'set-check', for: 'cfg-privacy' }, cb, h('span', { text: 'Include privacy levels in the export' }))),
      row('', warn),
      row('', note('Rules, pins, workspaces, smart folders and settings, in one file in Downloads. API keys are never in it.'))
    ];
  }

  // ------------------------------------------------------------------ import window
  const SECTION_LABEL = { settings: 'Settings', pins: 'Pins', rules: 'Rules', workspaces: 'Workspaces', smartFolders: 'Smart folders' };
  const LEVEL = { off: 'Off', local: 'Local', cloud: 'Cloud' };

  function sectionSummary(s) {
    const parts = [];
    if (s.add) parts.push(s.add + ' new');
    if (s.change) parts.push(s.change + ' changed');
    if (s.remove) parts.push(s.remove + ' removed');
    if (s.same) parts.push(s.same + ' unchanged');
    if (s.missing) parts.push(s.missing + ' not on this Mac');
    return parts.length ? parts.join(', ') : 'empty';
  }

  function openImport(opts) {
    const { h, btn, openModal, api, toast, spinner, tildify } = K();
    const ctx = openModal({ name: 'config-import', title: 'Import Configuration', icon: 'download', size: 'md' });
    if (!ctx) return;
    ctx.el.classList.add('cfg-window');
    let source = null; // {path} | {config}

    function chooser() {
      ctx.setTitle('Import Configuration');
      ctx.body.textContent = '';
      ctx.foot.textContent = '';
      ctx.body.appendChild(spinner('Looking for exported configurations…'));
      const path = h('input', { type: 'text', class: 'tl-input', id: 'cfg-path', placeholder: '~/Downloads/Strom-config-….json', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Path of the file' });
      const go = btn('Preview', { primary: true, id: 'cfg-preview', onClick: () => { const v = path.value.trim(); if (v) preview({ path: v }); } });
      path.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); go.click(); } });
      ctx.foot.append(btn('Cancel', { onClick: () => ctx.close() }), go);
      api('GET', '/api/config/files').then((r) => {
        if (T().current() !== 'config-import') return;
        ctx.body.textContent = '';
        const ex = (r && r.exports) || [];
        const bk = (r && r.backups) || [];
        ctx.body.appendChild(h('p', { class: 'cfg-intro', text: 'Choose a configuration exported from Strom. You see what would change before anything changes, and the configuration you have now is saved first.' }));
        if (ex.length) {
          const list = h('div', { class: 'cfg-files', role: 'list', 'aria-label': 'Exported configurations' });
          for (const f of ex.slice(0, 8)) {
            const b = h('button', { type: 'button', class: 'cfg-file', role: 'listitem' }, h('span', { class: 'cfg-file-name', text: f.name }), h('span', { class: 'cfg-file-date', text: when(f.modified) }));
            b.addEventListener('click', () => preview({ path: f.path }));
            list.appendChild(b);
          }
          ctx.body.append(h('h3', { class: 'cfg-h', text: 'Found in Downloads' }), list);
        }
        ctx.body.append(h('label', { class: 'tl-field', for: 'cfg-path' }, h('span', { class: 'tl-label', text: 'Or type the path of the file:' }), path));
        if (!document.documentElement.classList.contains('native-shell')) {
          const fi = h('input', { type: 'file', accept: '.json,application/json', id: 'cfg-file', class: 'cfg-file-input', 'aria-label': 'Choose a file' });
          fi.addEventListener('change', () => {
            const file = fi.files && fi.files[0]; if (!file) return;
            file.text().then((txt) => { let c; try { c = JSON.parse(txt); } catch (_) { toast('This is not a Strom configuration file', 'error'); return; } preview({ config: c }); });
          });
          ctx.body.append(h('label', { class: 'tl-field', for: 'cfg-file' }, h('span', { class: 'tl-label', text: 'Or choose a file:' }), fi));
        }
        if (bk.length) {
          const list = h('div', { class: 'cfg-files', role: 'list', 'aria-label': 'Saved before an import' });
          for (const f of bk.slice(0, 5)) {
            const b = h('button', { type: 'button', class: 'cfg-file', role: 'listitem', title: 'Put this configuration back' }, h('span', { class: 'cfg-file-name', text: 'Before the import of ' + when(f.modified) }), h('span', { class: 'cfg-file-date', text: 'Restore…' }));
            b.addEventListener('click', () => undo(f.name, true));
            list.appendChild(b);
          }
          ctx.body.append(h('h3', { class: 'cfg-h', text: 'Saved before earlier imports' }), list);
        }
        setTimeout(() => (ctx.body.querySelector('.cfg-file') || path).focus(), 0);
      }).catch((e) => { ctx.body.textContent = ''; ctx.body.append(h('p', { text: 'Couldn\'t look for files: ' + e.message }), path); });
    }

    async function preview(src) {
      source = src;
      ctx.body.textContent = '';
      ctx.body.appendChild(spinner('Reading the file…'));
      let pv;
      try { pv = await api('POST', '/api/config/preview', src); } catch (e) { toast(e.message, 'error'); chooser(); return; }
      if (T().current() !== 'config-import') return;
      render(pv);
    }

    function itemList(items) {
      const ul = h('ul', { class: 'cfg-items' });
      for (const it of items) {
        if (it.change === 'same') continue;
        const tag = { add: 'new', change: 'changed', remove: 'removed' }[it.change] || it.change;
        const li = h('li', { class: 'cfg-item ' + it.change },
          h('span', { class: 'cfg-tag', text: tag }),
          h('span', { class: 'cfg-name', text: it.name }),
          it.from || it.to ? h('span', { class: 'cfg-detail', text: (it.from || '–') + ' → ' + (it.to || '–') }) : null,
          it.path && it.change !== 'remove' ? h('span', { class: 'cfg-detail', text: tildify ? tildify(it.path) : it.path }) : null,
          it.missing ? h('span', { class: 'cfg-missing', text: 'not on this Mac' }) : null);
        ul.appendChild(li);
      }
      return ul;
    }

    function render(pv) {
      ctx.setTitle('Import Configuration — Preview');
      ctx.body.textContent = '';
      ctx.foot.textContent = '';
      const from = h('p', { class: 'cfg-intro', text: 'Exported ' + when(pv.exported) + (pv.app ? ' from Strom ' + pv.app : '') + '. Tick what to import; a section replaces the one you have now.' });
      ctx.body.appendChild(from);
      const boxes = {};
      for (const key of ['settings', 'pins', 'rules', 'workspaces', 'smartFolders']) {
        const s = pv.sections[key];
        if (!s || !s.present) continue;
        const changed = s.add + s.change + s.remove > 0;
        const cb = h('input', { type: 'checkbox', id: 'cfg-sec-' + key, checked: changed });
        boxes[key] = cb;
        const lab = h('label', { class: 'set-check', for: 'cfg-sec-' + key }, cb, h('span', { class: 'cfg-sec-name', text: SECTION_LABEL[key] }));
        lab.addEventListener('click', (e) => e.stopPropagation()); // ticking does not open the list
        const det = h('details', { class: 'cfg-sec' }, h('summary', null, lab, h('span', { class: 'cfg-sum', text: sectionSummary(s) })));
        if (changed) det.appendChild(itemList(s.items));
        ctx.body.appendChild(det);
      }
      const skip = K().check('cfg-skip', 'Leave out items whose folder isn\'t on this Mac', true);
      const anyMissing = Object.values(pv.sections).some((s) => s && s.missing);
      if (anyMissing) ctx.body.appendChild(skip.el);
      // privacy: only with the box; less private only with a second box and a warning
      let priv = null, less = null;
      if (pv.privacy && pv.privacy.present) {
        const P = pv.privacy;
        priv = K().check('cfg-priv', 'Import privacy levels', false);
        const box = h('div', { class: 'cfg-privacy' }, priv.el,
          h('p', { class: 'cfg-note', text: P.stricter.length ? plural(P.stricter.length, 'folder') + ' would become more private.' + (P.same ? ' ' + P.same + ' already match.' : '') : 'No folder would become more private.' + (P.same ? ' ' + P.same + ' already match.' : '') }));
        if (P.stricter.length) box.appendChild(itemList(P.stricter.map((x) => Object.assign({}, x, { from: LEVEL[x.from] || x.from, to: LEVEL[x.to] || x.to }))));
        if (P.less.length) {
          less = K().check('cfg-less', 'Also make these ' + plural(P.less.length, 'folder') + ' less private', false);
          less.input.disabled = true;
          box.append(h('div', { class: 'cfg-warn', role: 'note' }, K().icon('warn'),
            h('span', { text: 'The file would make ' + plural(P.less.length, 'folder') + ' less private (for example Off → Local). Strom Mind would then read them, and Cloud folders may be sent to a cloud model in the experimental build. They are left as they are unless you tick the box below.' })),
          itemList(P.less.map((x) => Object.assign({}, x, { from: LEVEL[x.from] || x.from, to: LEVEL[x.to] || x.to }))), less.el);
          priv.input.addEventListener('change', () => { less.input.disabled = !priv.input.checked; if (!priv.input.checked) less.input.checked = false; });
        }
        box.appendChild(h('p', { class: 'cfg-note', text: 'An import never removes a privacy level you have set.' }));
        ctx.body.appendChild(box);
      }
      for (const n of pv.notes || []) ctx.body.appendChild(h('p', { class: 'cfg-note', text: n }));
      const go = btn('Import', { primary: true, id: 'cfg-do-import' });
      const sync = () => { go.disabled = !Object.values(boxes).some((b) => b.checked) && !(priv && priv.input.checked); };
      Object.values(boxes).forEach((b) => b.addEventListener('change', sync));
      if (priv) priv.input.addEventListener('change', sync);
      sync();
      go.addEventListener('click', async () => {
        if (less && less.input.checked) {
          const ok = await K().confirmDlg({ title: 'Make folders less private?', text: plural(pv.privacy.less.length, 'folder') + ' will get a less private level. Strom Mind may then read them.', okLabel: 'Make Less Private' });
          if (!ok) return;
        }
        const body = Object.assign({}, source, {
          sections: Object.keys(boxes).filter((k) => boxes[k].checked).concat(priv && priv.input.checked ? ['privacy'] : []),
          privacy: !!(priv && priv.input.checked), allowLess: !!(less && less.input.checked), skipMissing: anyMissing ? skip.input.checked : true
        });
        if (!body.sections.length) return;
        ctx.setBusy(true);
        try {
          const r = await api('POST', '/api/config/import', body);
          ctx.setBusy(false);
          ctx.close();
          await applyLive();
          toastAct('Configuration imported. The one you had is saved.', 'success', 10000, { label: 'Undo', run: () => undo(r.backup, false) });
        } catch (e) { ctx.setBusy(false); toast('Couldn\'t import: ' + e.message, 'error'); }
      });
      ctx.foot.append(btn('Back', { onClick: chooser }), btn('Cancel', { onClick: () => ctx.close() }), go);
      setTimeout(() => go.focus(), 0);
    }

    if (opts && opts.path) preview({ path: opts.path }); else chooser();
  }

  async function undo(name, ask) {
    const { api, toast, confirmDlg } = K();
    if (ask) {
      const ok = await confirmDlg({ title: 'Put this configuration back?', text: 'Rules, pins, workspaces, smart folders, settings and privacy levels return to what they were then. The configuration you have now is saved first.', okLabel: 'Restore' });
      if (!ok) return;
    }
    try {
      await api('POST', '/api/config/undo', { backup: name });
      if (T().current() === 'config-import') T().close();
      await applyLive();
      toast('The configuration from before the import is back.', 'success');
    } catch (e) { toast('Couldn\'t put the configuration back: ' + e.message, 'error'); }
  }

  // the window shows the imported configuration at once
  async function applyLive() {
    const s = S();
    try {
      const r = await K().api('GET', '/api/settings');
      if (r && r.settings && s.setSettings) {
        const keep = ['newWindow', 'newWindowPath', 'view', 'foldersFirst', 'singleClick', 'confirmTrash', 'appearance', 'look', 'showFinderFavorites', 'showVolumes', 'showTags', 'extensionWarning', 'dateStyle', 'iconSize', 'shortcutsInActions', 'exampleActions', 'globalHotkey'];
        const patch = {}; for (const k of keep) if (k in r.settings) patch[k] = r.settings[k];
        await s.setSettings(patch);
      }
    } catch (_) { /* the settings stay as they are until the next start */ }
    try { if (s.reloadUserSections) await s.reloadUserSections(); } catch (_) { /* ignore */ }
    try { if (s.reloadPlaces) await s.reloadPlaces(); } catch (_) { /* ignore */ }
    try { if (T().loadActions) T().loadActions(); } catch (_) { /* ignore */ }
  }

  window.StromHealth = { settingsPane, configRows, openImport, _t: { fmtUptime, fmtBytes, healthLines, upgradeLines, storageLines, sectionSummary, plural } };
  function boot() { if (T() && T().register) T().register('config-import', openImport); else setTimeout(boot, 50); }
  if (typeof document !== 'undefined') boot();
})();
