/*
 * organize.js: Collect, Tidy Folder, topics written as Finder tags, and Smart Folders made from a meaning search or a
 * narrowed tree (DESIGN §22; PLAN E3 and the extras of 2026-11-28).
 *
 * Every change is shown first: Collect and Tidy show what will happen (names, numbered names, what is left out and
 * why) and then run as one background job with ONE undo entry; a topic tag shows which files get it. Nothing here
 * reads a file: the engine plans from names, dates, kinds and what Strom Mind already knows.
 * The pure helpers at the end are exported for node --test (web/jstest/organize.test.js).
 */
(function (root) {
  'use strict';

  // ------------------------------------------------------------------ pure helpers (also for tests)
  const FOLDER_MAX = 80;
  // the name a folder gets from a topic or a typed name, or '' (one segment, not hidden)
  function folderName(s) {
    let v = String(s == null ? '' : s).replace(/[/:\\]/g, '-').replace(/[\u0000-\u001f\u007f]/g, '').trim().replace(/^[.\s]+/, '');
    if (Array.from(v).length > FOLDER_MAX) v = Array.from(v).slice(0, FOLDER_MAX).join('').trim();
    return v === '.' || v === '..' ? '' : v;
  }
  // a reason the typed folder name can't be used, or ''
  function folderProblem(s) {
    const v = String(s == null ? '' : s).trim();
    if (!v) return 'Enter a folder name';
    if (folderName(v) !== v) return v.startsWith('.') ? 'A folder name can’t start with a dot' : 'A folder name can’t contain / or :';
    return '';
  }
  // the moves of an edited Tidy plan: groups switched off and files switched off stay; a renamed group moves into its
  // new name. edit = { offGroups: Set(index), offItems: Set(path), names: { index: name } }
  function tidyMoves(plan, edit) {
    const out = [];
    const e = edit || {};
    (plan && plan.groups || []).forEach((g, i) => {
      if (e.offGroups && e.offGroups.has(i)) return;
      const folder = String((e.names && e.names[i] != null ? e.names[i] : g.folder) || '').trim();
      for (const it of g.items || []) if (!(e.offItems && e.offItems.has(it.path))) out.push({ source: it.path, folder });
    });
    return out;
  }
  // problems of an edited Tidy plan (empty or invalid folder names of groups that move something)
  function tidyProblems(plan, edit) {
    const out = [];
    const e = edit || {};
    (plan && plan.groups || []).forEach((g, i) => {
      if (e.offGroups && e.offGroups.has(i)) return;
      if (!(g.items || []).some((it) => !(e.offItems && e.offItems.has(it.path)))) return;
      const p = folderProblem(e.names && e.names[i] != null ? e.names[i] : g.folder);
      if (p) out.push({ index: i, problem: p });
    });
    return out;
  }
  // folders an edited plan moves files into (by name, any case): two groups renamed alike share one folder
  function tidyFolders(moves) {
    const seen = new Map();
    for (const m of moves) { const k = m.folder.toLowerCase(); if (!seen.has(k)) seen.set(k, m.folder); }
    return [...seen.values()];
  }
  // ---- Tidy with Finder tags (DESIGN §22.5). edit adds: offTags: Set(index), tagNames: { index: name },
  // colors: { index: colour }; offItems (shared with the folder half) switches a file off for both halves.
  const TAG_MAX = 255;
  // a reason the typed tag name can't be used, or ''
  function tagProblem(s) {
    const v = String(s == null ? '' : s).trim();
    if (!v) return 'Enter a tag name';
    if (/[\u0000\n\r]/.test(v)) return 'A tag name can’t contain a line break';
    if (v.length > TAG_MAX) return 'A tag name can have at most 255 characters';
    return '';
  }
  // the tags of an edited tag plan after renames, drops and merges: two tags renamed alike (any case) become one,
  // with the first colour that is not 'none'. → { list: [{ name, color, indexes }], of: Map(original name → final
  // tag or null) }
  function tagFinal(tagging, edit) {
    const e = edit || {};
    const list = [], byKey = new Map(), of = new Map();
    ((tagging && tagging.tags) || []).forEach((t, i) => {
      if (e.offTags && e.offTags.has(i)) { of.set(t.name, null); return; }
      const name = String((e.tagNames && e.tagNames[i] != null ? e.tagNames[i] : t.name) || '').trim();
      const color = (e.colors && e.colors[i]) || t.color || 'none';
      if (tagProblem(name)) { of.set(t.name, null); return; }
      const k = name.toLowerCase();
      let f = byKey.get(k);
      if (!f) { f = { name, color, indexes: [] }; byKey.set(k, f); list.push(f); }
      else if (f.color === 'none' && color !== 'none') f.color = color;
      f.indexes.push(i);
      of.set(t.name, f);
    });
    return { list, of };
  }
  // the final tags one file carries (proposed ones it gets or has), and which of them it gets now (not had before)
  function fileTags(file, fin) {
    const own = new Set((file.own || []).map((x) => String(x).toLowerCase()));
    const seen = new Set(), all = [], add = [];
    for (const n of (file.tags || []).concat(file.has || [])) {
      const f = fin.of.get(n);
      if (!f || seen.has(f.name.toLowerCase())) continue;
      seen.add(f.name.toLowerCase());
      all.push(f);
      if (!own.has(f.name.toLowerCase())) add.push(f);
    }
    return { all, add };
  }
  // the tag writes of an edited plan for /api/organize/tidy/apply: files switched off get nothing, and a file never
  // gets a tag it has already (any case): it keeps that one exactly as it is
  function tagWrites(tagging, edit) {
    const e = edit || {};
    const fin = tagFinal(tagging, e);
    const out = [];
    for (const f of (tagging && tagging.files) || []) {
      if (e.offItems && e.offItems.has(f.path)) continue;
      const { add } = fileTags(f, fin);
      if (add.length) out.push({ source: f.path, tags: add.map((t) => ({ name: t.name, color: t.color })) });
    }
    return out;
  }
  // per proposed tag (by index): the files that carry it afterwards and the files that get it now
  function tagCounts(tagging, edit) {
    const e = edit || {};
    const fin = tagFinal(tagging, e);
    const out = ((tagging && tagging.tags) || []).map(() => ({ count: 0, add: 0 }));
    for (const f of (tagging && tagging.files) || []) {
      if (e.offItems && e.offItems.has(f.path)) continue;
      const own = new Set((f.own || []).map((x) => String(x).toLowerCase()));
      const done = new Set();
      for (const n of (f.tags || []).concat(f.has || [])) {
        const i = ((tagging && tagging.tags) || []).findIndex((t) => t.name === n);
        const t = fin.of.get(n);
        if (i < 0 || !t || done.has(i)) continue;
        done.add(i);
        out[i].count++;
        if (!own.has(t.name.toLowerCase())) out[i].add++;
      }
    }
    return out;
  }
  // problems of an edited tag plan (tags switched on with an unusable name)
  function tagProblems(tagging, edit) {
    const e = edit || {};
    const out = [];
    ((tagging && tagging.tags) || []).forEach((t, i) => {
      if (e.offTags && e.offTags.has(i)) return;
      const p = tagProblem(e.tagNames && e.tagNames[i] != null ? e.tagNames[i] : t.name);
      if (p) out.push({ index: i, problem: p });
    });
    return out;
  }
  // the sentence for the tag half: "Adds 3 tags to 7 files"
  function tagSummary(writes) {
    const names = new Set();
    let adds = 0;
    for (const w of writes || []) for (const t of w.tags) { names.add(t.name.toLowerCase()); adds++; }
    if (!adds) return 'No tags will be added.';
    return `Adds ${plural(names.size, 'tag')} to ${plural((writes || []).length, 'file')}`;
  }
  // the tag the toast offers to show: the first of order (the plan's order: entities, then broad tags) that was
  // written, else the one most files got
  function topTag(writes, order) {
    const written = new Set();
    for (const w of writes || []) for (const t of w.tags) written.add(t.name);
    for (const name of order || []) if (written.has(name)) return name;
    const n = new Map();
    for (const w of writes || []) for (const t of w.tags) n.set(t.name, (n.get(t.name) || 0) + 1);
    let best = '', c = 0;
    for (const [k, v] of n) if (v > c) { best = k; c = v; }
    return best;
  }
  // the tree's branch names of its kinds → the engine's kind ids (treedata.js KINDS)
  const TREE_KINDS = { Documents: 'doc', Sheets: 'sheet', PDFs: 'pdf', Slides: 'deck', Other: 'other' };
  // a Smart Folder from a narrowed tree: { by, branch, words } (branch: the name the tree shows), or null when the
  // tree is not narrowed
  function treeSmart(state) {
    if (!state) return null;
    const by = String(state.by || 'folder');
    let branch = String(state.branch || '').trim();
    const words = String(state.words || '').trim();
    if (by === 'kind' && branch) branch = TREE_KINDS[branch] || '';
    if (!branch && !words) return null;
    const label = [state.branch ? String(state.branch).trim() : '', words].filter(Boolean).join(' · ');
    return { name: label.slice(0, 80) || 'Tree', tree: { by, branch, words } };
  }
  // a Smart Folder from a Strom Mind view (virtual spec), or null
  function meaningSmart(v) {
    if (!v) return null;
    if (v.kind === 'ask' && v.q) return { name: String(v.q).slice(0, 80), meaning: { q: v.q } };
    // a search by meaning (the Meaning scope) is run again as one, not as Ask (Find Similar has no saved form)
    if (v.kind === 'meaning' && v.q) return { name: String(v.q).slice(0, 80), meaning: { q: v.q, by: 'search' } };
    if (v.kind === 'entity') { const id = v.info && v.info.id; return { name: String(v.name || v.entityName).slice(0, 80), meaning: { entity: id || v.entityName } }; }
    if (v.kind === 'cluster' && v.clusterId) return { name: String(v.name || 'Cluster').slice(0, 80), meaning: { cluster: v.clusterId } };
    return null;
  }
  // a name not taken by another smart folder ("Invoices 2")
  function freeName(name, list) {
    const taken = new Set((list || []).map((x) => String(x.name || '').trim().toLowerCase()));
    let n = String(name || '').trim() || 'Smart Folder';
    if (!taken.has(n.toLowerCase())) return n;
    let i = 2;
    while (taken.has((n + ' ' + i).toLowerCase())) i++;
    return n + ' ' + i;
  }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : (many || one + 's')); }
  // the sentence under a Collect preview
  function collectSummary(p) {
    if (!p) return '';
    const n = p.count || 0;
    const verb = { copy: 'copied', move: 'moved', link: 'linked' }[p.mode] || 'copied';
    let s = n ? `${plural(n, 'item')} will be ${verb} into “${p.folder || base(p.target)}”.` : 'Nothing can be collected here.';
    if (p.skipped) s += ` ${p.skipped} left out.`;
    const renamed = (p.items || []).filter((x) => x.renamed && !x.skip).length;
    if (renamed) s += ` ${plural(renamed, 'name')} taken: ${renamed === 1 ? 'it gets' : 'they get'} a number.`;
    const cloud = (p.items || []).filter((x) => x.cloud && !x.skip).length;
    if (cloud) s += ` ${cloud} in iCloud only: copying downloads ${cloud === 1 ? 'it' : 'them'}.`;
    return s;
  }
  function base(p) { const s = String(p || '').replace(/\/+$/, ''); return s.slice(s.lastIndexOf('/') + 1) || s; }

  const pure = { folderName, folderProblem, tidyMoves, tidyProblems, tidyFolders, tagProblem, tagFinal, fileTags, tagWrites, tagCounts, tagProblems, tagSummary, topTag, treeSmart, meaningSmart, freeName, collectSummary };
  if (typeof module === 'object' && module.exports) { module.exports = pure; return; }

  // ------------------------------------------------------------------ the page
  const S = () => root.strom;
  const T = () => root.StromTools;
  const K = () => T() && T().kit;
  const has = (k) => !!(S() && typeof S()[k] === 'function');
  const quote = (s) => '“' + s + '”';
  const toast = (m, k, ms, act) => { if (has('toast')) S().toast(m, k, ms, act); };
  const errText = (e) => (e && e.message) || String(e);
  const tildify = (p) => (K() ? K().tildify(p) : p);
  function api(method, path, body) { return S().api(method, path, body); }
  // leave guard (leaveguard.js, DESIGN §23): a preview says when files or tags would leave this Mac
  function leaveNote(after, p) {
    const box = after.parentNode;
    const old = box && box.querySelector('.leave-note');
    if (old) old.remove();
    const n = p && p.leave && window.StromLeave ? window.StromLeave.previewNote(p.leave, p.leaveAllowed) : null;
    if (n) after.after(n);
  }
  function h() { return K().h.apply(null, arguments); }
  function fileIcon(it) {
    const s = h('span', { class: 'org-ficon', 'aria-hidden': 'true' });
    const name = it.name || base(it.path || it.source);
    const dot = name.lastIndexOf('.');
    if (has('icon')) s.innerHTML = S().icon({ name, isDir: !!it.dir, ext: dot > 0 ? name.slice(dot + 1).toLowerCase() : '' });   // the app's own icon markup
    return s;
  }
  function cloudMark() { return h('span', { class: 'org-badge cloud', title: 'In iCloud only: not downloaded', text: 'iCloud' }); }
  function segs(name, options, value, onChange) {
    const g = h('div', { class: 'tl-segs org-segs', role: 'radiogroup', 'aria-label': name });
    const btns = options.map(([v, label, title]) => {
      const b = h('button', { type: 'button', class: 'tl-seg' + (v === value ? ' on' : ''), role: 'radio', 'aria-checked': v === value ? 'true' : 'false', 'data-value': v, title: title || label, text: label, tabindex: v === value ? '0' : '-1' });
      b.addEventListener('click', () => pick(v, true));
      return b;
    });
    function pick(v, focus) {
      value = v;
      for (const b of btns) { const on = b.dataset.value === v; b.classList.toggle('on', on); b.setAttribute('aria-checked', on ? 'true' : 'false'); b.tabIndex = on ? 0 : -1; if (on && focus) b.focus(); }
      onChange(v);
    }
    g.addEventListener('keydown', (e) => {
      if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(e.key)) return;
      e.preventDefault();
      const i = options.findIndex(([v]) => v === value);
      const n = options[(i + (e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 1) + options.length) % options.length][0];
      pick(n, true);
    });
    g.append(...btns);
    return g;
  }
  // follows a job until it ends, then reports and offers the folder
  function follow(id, done) {
    let tries = 0;
    const tick = async () => {
      let j = null;
      try { j = await api('GET', '/api/jobs/' + encodeURIComponent(id)); } catch (_) { j = null; }
      if (j && (j.state === 'done' || j.state === 'failed' || j.state === 'cancelled')) { done(j); return; }
      if (++tries < 2400) setTimeout(tick, 500);
    };
    setTimeout(tick, 300);
  }
  function jobOutcome(j) {
    const res = j.results || [];
    return { ok: res.filter((r) => !r.error && !r.skipped && r.target).length, bad: res.filter((r) => r.error).length };
  }

  // ------------------------------------------------------------------ Collect
  // src: { paths, name } | { entity, name } | { cluster, name } | { q, name }
  function openCollect(src) {
    const kit = K();
    if (!kit || !src) return;
    const ctx = kit.openModal({ name: 'org-collect', title: 'Collect into Folder', icon: 'folder', size: 'lg' });
    if (!ctx) return;
    const what = src.entity ? `Everything about ${quote(src.name)}` : src.cluster ? `The topic ${quote(src.name)}` : src.q ? `Answers for ${quote(src.q)}` : plural((src.paths || []).length, 'item');
    const cur = has('current') ? S().current() : '';
    const startDir = cur && !(has('isArchivePath') && S().isArchivePath(cur)) && !src.paths ? cur : (S().home ? S().home() + '/Documents' : '~/Documents');
    const dest = h('input', { type: 'text', id: 'org-dest', class: 'tl-input mono', value: tildify(src.dest || startDir), spellcheck: 'false', autocomplete: 'off', 'aria-describedby': 'org-collect-sum' });
    const useCur = kit.btn('Current Folder', { cls: 'sm subtle', id: 'org-dest-cur', title: 'Collect into the folder this tab shows', onClick: () => { const c = has('current') ? S().current() : ''; if (c) { dest.value = tildify(c); later(); } } });
    const folder = h('input', { type: 'text', id: 'org-folder', class: 'tl-input', value: folderName(src.name || ''), placeholder: 'Leave empty to put them right in the folder', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    let mode = 'copy';
    const modeHint = h('p', { class: 'tl-hint org-hint', id: 'org-mode-hint' });
    const HINT = {
      copy: 'Copies: the originals stay where they are.',
      move: 'Move: the files leave their folders. Undo puts every one of them back.',
      link: 'Aliases: links to the originals (symbolic links). Nothing is copied or moved; deleting a link never touches its file.'
    };
    const modes = segs('How', [['copy', 'Copies'], ['move', 'Move'], ['link', 'Aliases', 'Links to the originals']], mode, (v) => { mode = v; later(); });
    const list = h('div', { class: 'org-list', id: 'org-collect-list', role: 'list', 'aria-label': 'What will happen' });
    const sum = h('p', { class: 'org-sum', id: 'org-collect-sum', role: 'status', 'aria-live': 'polite' });
    ctx.body.classList.add('org-body');
    ctx.body.append(
      h('p', { class: 'org-what' }, kit.icon('folder'), h('span', { text: what })),
      h('div', { class: 'org-row' }, kit.field('Into', dest), useCur),
      kit.field('New folder', folder),
      h('div', { class: 'org-row org-mode' }, h('span', { class: 'tl-label', text: 'As' }), modes), modeHint,
      list, sum);
    const go = kit.btn('Collect', { primary: true, id: 'org-collect-go' });
    ctx.foot.append(h('span', { class: 'tl-grow' }), kit.btn('Cancel', { onClick: () => ctx.close() }), go);
    let timer = 0, seq = 0, last = null;
    function body(dry) {
      const b = { dest: dest.value.trim(), folder: folder.value.trim(), mode, dryRun: dry };
      if (src.entity) b.entity = src.entity; else if (src.cluster) b.cluster = src.cluster; else if (src.q) b.q = src.q; else b.paths = (src.paths || []).slice(0, 5000);
      return b;
    }
    function later() { modeHint.textContent = HINT[mode]; clearTimeout(timer); timer = setTimeout(preview, 180); go.disabled = true; }
    async function preview() {
      const my = ++seq;
      const fp = folder.value.trim() ? folderProblem(folder.value) : '';
      folder.classList.toggle('invalid', !!fp);
      if (fp) { sum.textContent = fp; sum.classList.add('error'); list.textContent = ''; return; }
      let p;
      try { p = await api('POST', '/api/organize/collect', body(true)); }
      catch (e) { if (my !== seq) return; last = null; list.textContent = ''; sum.textContent = errText(e); sum.classList.add('error'); go.disabled = true; return; }
      if (my !== seq) return;
      last = p; sum.classList.remove('error');
      render(p);
    }
    function render(p) {
      list.textContent = '';
      const items = p.items || [];
      for (const it of items.slice(0, 400)) {
        const row = h('div', { class: 'org-item' + (it.skip ? ' skip' : ''), role: 'listitem' }, fileIcon({ name: base(it.source), dir: it.dir }),
          h('span', { class: 'org-name', title: it.source, text: base(it.source) }));
        if (it.skip) row.append(h('span', { class: 'org-why', text: it.skip }));
        else {
          if (it.renamed) row.append(h('span', { class: 'org-arrow', 'aria-hidden': 'true', text: '→' }), h('span', { class: 'org-name new', text: it.name }), h('span', { class: 'org-badge', text: 'renamed' }));
          if (it.cloud) row.append(cloudMark());
          row.append(h('span', { class: 'org-from', title: it.source, text: tildify(it.source.slice(0, it.source.lastIndexOf('/')) || '/') }));
        }
        row.setAttribute('aria-label', base(it.source) + (it.skip ? ', left out: ' + it.skip : it.renamed ? ', becomes ' + it.name : ''));
        list.append(row);
      }
      if (items.length > 400) list.append(h('div', { class: 'org-more', text: `and ${items.length - 400} more` }));
      sum.textContent = collectSummary(p) + (p.count ? ` Undo (⌘Z) takes it all back in one step.` : '');
      leaveNote(sum, p);
      go.disabled = !p.count;
      go.querySelector('span').textContent = p.count ? { copy: 'Copy', move: 'Move', link: 'Make Aliases' }[mode] + ' ' + plural(p.count, 'Item') : 'Collect';
    }
    for (const el of [dest, folder]) {
      el.addEventListener('input', later);
      el.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); if (!go.disabled) go.click(); } });
    }
    go.addEventListener('click', async () => {
      if (go.disabled || !last) return;
      ctx.setBusy(true); go.disabled = true;
      try {
        const r = await api('POST', '/api/organize/collect', body(false));
        const target = (r.preview && r.preview.target) || last.target;
        ctx.setBusy(false); ctx.close();
        toast(`Collecting ${plural(last.count, 'item')} in ${quote(base(target))}…`);
        follow(r.id, (j) => {
          const o = jobOutcome(j);
          if (j.state === 'done' && !o.bad) toast(`Collected ${plural(o.ok, 'item')} in ${quote(base(target))}. ⌘Z undoes it.`, 'success', 9000, { label: 'Show', run: () => S().navigate(target) });
          else if (j.state === 'done') toast(`Collected ${o.ok}, ${o.bad} couldn’t be: ${(j.results.find((x) => x.error) || {}).error || ''}`, 'warning', 9000, { label: 'Show', run: () => S().navigate(target) });
          else if (j.state === 'failed') toast(j.error || 'Collect failed', 'error');
        });
      } catch (e) { ctx.setBusy(false); sum.textContent = errText(e); sum.classList.add('error'); go.disabled = false; }
    });
    later();
    kit.focusFirst(ctx.el);
  }

  // ------------------------------------------------------------------ Tidy Folder
  const TIDY_RESULT = [['folders', 'Folders', 'Move the files into new folders'], ['tags', 'Tags', 'Nothing moves: each file gets Finder tags'], ['both', 'Folders and Tags', 'Move the files into folders and tag them']];
  const TIDY_HINT = {
    folders: 'Only files lying directly in this folder move, and only into folders in it. Folders, links and hidden items stay. Rename a folder, or switch off what should stay.',
    tags: 'Nothing moves: the files lying directly in this folder get Finder tags, so Finder, Spotlight and the sidebar’s Tags find them. Rename or drop a tag, pick a colour, or switch off a file. Tags a file has already stay as they are.',
    both: 'Files lying directly in this folder move into folders in it and get Finder tags. Folders, links and hidden items stay; tags a file has already stay as they are.'
  };
  // a tag as a small chip: its colour dot and its name; had = the file has it already (kept as it is)
  function tagChip(t, had) {
    return h('span', { class: 'org-chip' + (had ? ' had' : ''), title: had ? `Has ${quote(t.name)} already: kept as it is` : `Gets the tag ${quote(t.name)}` },
      h('i', { class: 'tag-dot tc-' + (t.color || 'none'), 'aria-hidden': 'true' }), h('span', { text: t.name }));
  }
  function openTidy(path, opts) {
    const kit = K();
    if (!kit || !path) return;
    const ctx = kit.openModal({ name: 'org-tidy', title: 'Tidy ' + quote(base(path)), icon: 'tree', size: 'lg' });
    if (!ctx) return;
    let by = 'auto', mode = (opts && TIDY_RESULT.some(([v]) => v === opts.mode)) ? opts.mode : 'folders', plan = null, edit = null, seq = 0;
    const tree = h('div', { class: 'org-tree', id: 'org-tidy-tree', role: 'tree', 'aria-label': 'Proposed folders' });
    const tagsBox = h('div', { class: 'org-tags', id: 'org-tidy-tags', role: 'group', 'aria-label': 'Proposed tags', hidden: true });
    const sum = h('p', { class: 'org-sum', id: 'org-tidy-sum', role: 'status', 'aria-live': 'polite' });
    const hint = h('p', { class: 'tl-hint org-hint', id: 'org-tidy-hint', text: TIDY_HINT[mode] });
    const BY = [['auto', 'Suggested', 'Topics Strom Mind knows, then kinds (and years for tags)'], ['topic', 'Topics'], ['kind', 'Kinds'], ['year', 'Years']];
    ctx.body.classList.add('org-body');
    ctx.body.append(
      h('div', { class: 'org-row org-mode' }, h('span', { class: 'tl-label', text: 'Organise with' }), segs('Organise with', TIDY_RESULT, mode, (v) => { mode = v; hint.textContent = TIDY_HINT[v]; load(); })),
      h('div', { class: 'org-row org-mode' }, h('span', { class: 'tl-label', text: 'Group by' }), segs('Group by', BY, by, (v) => { by = v; load(); })),
      hint, tagsBox, tree, sum);
    const go = kit.btn('Tidy', { primary: true, id: 'org-tidy-go', disabled: true });
    ctx.foot.append(h('span', { class: 'tl-grow' }), kit.btn('Cancel', { onClick: () => ctx.close() }), go);
    async function load() {
      const my = ++seq;
      tree.textContent = ''; tree.append(h('div', { class: 'tl-loading' }, h('span', { class: 'tl-spin' }), h('span', { text: 'Looking at the folder…' })));
      tagsBox.hidden = true;
      go.disabled = true;
      try { plan = await api('POST', '/api/organize/tidy/plan', { path, by, mode }); }
      catch (e) { if (my !== seq) return; plan = null; tree.textContent = ''; sum.textContent = errText(e); sum.classList.add('error'); return; }
      if (my !== seq) return;
      edit = { offGroups: new Set(), offItems: new Set(), names: {}, offTags: new Set(), tagNames: {}, colors: {} };
      sum.classList.remove('error');
      render();
    }
    const tagging = () => (plan && plan.tagging) || { tags: [], files: [] };
    const fileOf = new Map();
    function render() {
      tree.textContent = '';
      fileOf.clear();
      for (const f of tagging().files) fileOf.set(f.path, f);
      leaveNote(sum, plan);
      renderTags();
      if (mode === 'tags') { renderTagFiles(); update(); return; }
      tree.setAttribute('role', 'tree'); tree.setAttribute('aria-label', 'Proposed folders');
      const rootRow = h('div', { class: 'org-node root', role: 'treeitem', 'aria-level': '1', 'aria-expanded': 'true' }, kit.icon('folder'), h('strong', { text: base(path) }), h('span', { class: 'org-from', text: tildify(path) }));
      tree.append(rootRow);
      if (!plan.groups.length) tree.append(h('div', { class: 'tl-empty', text: by === 'topic' && !plan.topics ? 'Strom Mind knows nothing about this folder yet (or its privacy is Off).' : 'Nothing to tidy: no loose files group well here.' }));
      plan.groups.forEach((g, i) => tree.append(groupNode(g, i)));
      if (plan.stays.length) {
        const st = h('div', { class: 'org-group stays', role: 'group', 'aria-label': 'Stays where it is' }, h('div', { class: 'org-node grp', role: 'treeitem', 'aria-level': '2' }, h('span', { class: 'org-stays-l', text: `Stays where it is (${plan.stays.length})` })));
        for (const it of plan.stays.slice(0, 200)) {
          const row = h('div', { class: 'org-node file off', role: 'treeitem', 'aria-level': '3' }, fileIcon(it), h('span', { class: 'org-name', text: it.name }), it.cloud ? cloudMark() : null);
          if (mode === 'both') row.append(h('span', { class: 'org-chips', 'data-path': it.path }));
          st.append(row);
        }
        tree.append(st);
      }
      update();
    }
    // the proposed tags: switch, colour, name, why, how many files
    function renderTags() {
      tagsBox.textContent = '';
      tagsBox.hidden = mode === 'folders';
      if (mode === 'folders') return;
      const tp = tagging();
      tagsBox.append(h('div', { class: 'org-tags-h' }, h('span', { class: 'tl-label', text: 'Tags' }),
        h('span', { class: 'org-count', text: tp.dropped ? `${plural(tp.tags.length, 'tag')}; ${tp.dropped} more left out to keep it readable` : plural(tp.tags.length, 'tag') })));
      if (!tp.tags.length) {
        tagsBox.append(h('div', { class: 'tl-empty', text: by === 'topic' && !plan.topics ? 'Strom Mind knows nothing about this folder yet (or its privacy is Off).' : 'No tags to propose: the files here share no topic, kind or year that tells them apart.' }));
        return;
      }
      const list = h('div', { class: 'org-tag-list', role: 'list' });
      tp.tags.forEach((t, i) => {
        const cb = h('input', { type: 'checkbox', checked: true, 'aria-label': 'Add the tag ' + t.name });
        const dot = h('i', { class: 'tag-dot big tc-' + (t.color || 'none'), 'aria-hidden': 'true' });
        const name = h('input', { type: 'text', class: 'tl-input org-tname', value: t.name, maxlength: '255', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Tag name', 'data-tag': String(i) });
        const color = h('select', { class: 'tl-select org-tcolor', 'aria-label': 'Colour of the tag ' + t.name }, COLORS.map(([v, label]) => h('option', { value: v, text: label, selected: v === (t.color || 'none') })));
        const reason = t.reason === 'topic' ? 'topic' : t.reason === 'kind' ? 'kind' : 'year';
        const cnt = h('span', { class: 'org-count', 'data-count': String(i) });
        const row = h('div', { class: 'org-tag', role: 'listitem' }, cb, dot, name, color, h('span', { class: 'org-badge ' + reason, text: reason }),
          t.exists ? h('span', { class: 'org-badge', title: 'You have this tag already: it is used as it is, not made again', text: 'yours' }) : null, cnt);
        cb.addEventListener('change', () => { if (cb.checked) edit.offTags.delete(i); else edit.offTags.add(i); row.classList.toggle('off', !cb.checked); name.disabled = color.disabled = !cb.checked; update(); });
        name.addEventListener('input', () => { edit.tagNames[i] = name.value; update(); });
        name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); if (!go.disabled) go.click(); } });
        color.addEventListener('change', () => { edit.colors[i] = color.value; dot.className = 'tag-dot big tc-' + color.value; update(); });
        list.append(row);
      });
      tagsBox.append(list);
    }
    // mode tags: every loose file with the tags it gets
    function renderTagFiles() {
      tree.setAttribute('role', 'list'); tree.setAttribute('aria-label', 'Files and their tags');
      const files = tagging().files;
      if (!files.length) { tree.append(h('div', { class: 'tl-empty', text: 'No loose files here to tag.' })); return; }
      for (const f of files.slice(0, 600)) {
        const fcb = h('input', { type: 'checkbox', checked: true, 'aria-label': 'Tag ' + f.name });
        const row = h('div', { class: 'org-item', role: 'listitem' }, fcb, fileIcon(f), h('span', { class: 'org-name', title: f.path, text: f.name }), f.cloud ? cloudMark() : null, h('span', { class: 'org-chips', 'data-path': f.path }));
        fcb.addEventListener('change', () => { if (fcb.checked) edit.offItems.delete(f.path); else edit.offItems.add(f.path); row.classList.toggle('skip', !fcb.checked); update(); });
        tree.append(row);
      }
      if (files.length > 600) tree.append(h('div', { class: 'org-more', text: `and ${files.length - 600} more` }));
    }
    function groupNode(g, i) {
      const wrap = h('div', { class: 'org-group', role: 'group' });
      const cb = h('input', { type: 'checkbox', checked: true, id: 'org-g' + i, 'aria-label': 'Make the folder ' + g.folder });
      const name = h('input', { type: 'text', class: 'tl-input org-gname', value: g.folder, spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Folder name', 'data-group': String(i) });
      const tog = h('button', { type: 'button', class: 'org-disc', 'aria-expanded': 'true', 'aria-label': 'Show or hide its files', title: 'Show or hide its files', text: '▾' });
      const reason = g.reason === 'topic' ? 'topic' : g.reason === 'kind' ? 'kind' : 'year';
      const head = h('div', { class: 'org-node grp', role: 'treeitem', 'aria-level': '2', 'aria-expanded': 'true' }, tog, cb, kit.icon('folder'), name,
        h('span', { class: 'org-badge ' + reason, text: reason }), g.exists ? h('span', { class: 'org-badge', title: 'A folder of this name is there already: the files go into it', text: 'exists' }) : null,
        h('span', { class: 'org-count', text: plural(g.items.length, 'file') }));
      const files = h('div', { class: 'org-files' });
      for (const it of g.items) {
        const fcb = h('input', { type: 'checkbox', checked: true, 'aria-label': (mode === 'both' ? 'Move and tag ' : 'Move ') + it.name });
        const row = h('div', { class: 'org-node file', role: 'treeitem', 'aria-level': '3' }, fcb, fileIcon(it), h('span', { class: 'org-name', title: it.path, text: it.name }), it.cloud ? cloudMark() : null);
        if (mode === 'both') row.append(h('span', { class: 'org-chips', 'data-path': it.path }));
        fcb.addEventListener('change', () => { if (fcb.checked) edit.offItems.delete(it.path); else edit.offItems.add(it.path); row.classList.toggle('off', !fcb.checked); update(); });
        files.append(row);
      }
      cb.addEventListener('change', () => { if (cb.checked) edit.offGroups.delete(i); else edit.offGroups.add(i); wrap.classList.toggle('off', !cb.checked); name.disabled = !cb.checked; for (const x of files.querySelectorAll('input')) x.disabled = !cb.checked; update(); });
      name.addEventListener('input', () => { edit.names[i] = name.value; update(); });
      name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); if (!go.disabled) go.click(); } });
      tog.addEventListener('click', () => { const open = tog.getAttribute('aria-expanded') !== 'true'; tog.setAttribute('aria-expanded', open ? 'true' : 'false'); head.setAttribute('aria-expanded', open ? 'true' : 'false'); files.hidden = !open; tog.textContent = open ? '▾' : '▸'; });
      wrap.append(head, files);
      return wrap;
    }
    function current() {
      const moves = mode === 'tags' ? [] : tidyMoves(plan, edit);
      const writes = mode === 'folders' ? [] : tagWrites(tagging(), edit);
      return { moves, writes };
    }
    function update() {
      if (!plan) return;
      const { moves, writes } = current();
      const probs = (mode === 'tags' ? [] : tidyProblems(plan, edit));
      const tprobs = mode === 'folders' ? [] : tagProblems(tagging(), edit);
      for (const inp of tree.querySelectorAll('.org-gname')) inp.classList.toggle('invalid', probs.some((p) => String(p.index) === inp.dataset.group));
      for (const inp of tagsBox.querySelectorAll('.org-tname')) inp.classList.toggle('invalid', tprobs.some((p) => String(p.index) === inp.dataset.tag));
      if (mode !== 'folders') {
        const counts = tagCounts(tagging(), edit);
        for (const c of tagsBox.querySelectorAll('[data-count]')) { const n = counts[+c.dataset.count] || { count: 0, add: 0 }; c.textContent = plural(n.count, 'file') + (n.count > n.add ? ` (${n.count - n.add} have it)` : ''); }
        const fin = tagFinal(tagging(), edit);
        for (const box of tree.querySelectorAll('.org-chips')) {
          const f = fileOf.get(box.dataset.path);
          box.textContent = '';
          if (!f || edit.offItems.has(f.path)) continue;
          const { all, add } = fileTags(f, fin);
          for (const t of all) box.append(tagChip(t, !add.includes(t)));
          box.parentElement.setAttribute('aria-description', all.length ? 'Tags: ' + all.map((t) => t.name).join(', ') : 'No tags');
        }
      }
      const folders = tidyFolders(moves);
      const files = new Set(moves.map((m) => m.source).concat(writes.map((w) => w.source)));
      const p = probs[0] || tprobs[0];
      if (p) { sum.textContent = p.problem; sum.classList.add('error'); }
      else {
        sum.classList.remove('error');
        const mv = moves.length ? `Moves ${plural(moves.length, 'file')} into ${plural(folders.length, 'folder')}` : '';
        const tg = writes.length ? tagSummary(writes) : '';
        if (mode === 'folders') sum.textContent = moves.length ? `${mv}${plan.stays.length ? `; ${plan.stays.length} stay` : ''}. Undo (⌘Z) puts everything back in one step.` : 'Nothing will move.';
        else if (mode === 'tags') sum.textContent = writes.length ? `${tg}. Nothing moves. Undo (⌘Z) removes exactly these tags in one step.` : 'No tags will be added.';
        else sum.textContent = files.size ? `${[mv, tg.replace(/^Adds/, mv ? 'adds' : 'Adds')].filter(Boolean).join(' and ')}. Undo (⌘Z) takes it all back in one step.` : 'Nothing will change.';
      }
      go.disabled = !files.size || !!p;
      const verb = mode === 'folders' ? 'Tidy' : mode === 'tags' ? 'Tag' : 'Tidy and Tag';
      go.querySelector('span').textContent = files.size ? verb + ' ' + plural(files.size, 'File') : verb;
    }
    go.addEventListener('click', async () => {
      if (!plan) return;
      const { moves, writes } = current();
      if ((!moves.length && !writes.length) || (mode !== 'tags' && tidyProblems(plan, edit).length) || (mode !== 'folders' && tagProblems(tagging(), edit).length)) return;
      ctx.setBusy(true); go.disabled = true;
      const top = topTag(writes, tagFinal(tagging(), edit).list.map((t) => t.name));
      try {
        const body = { path };
        if (moves.length) body.moves = moves;
        if (writes.length) body.tags = writes;
        const r = await api('POST', '/api/organize/tidy/apply', body);
        ctx.setBusy(false); ctx.close();
        toast(writes.length && !moves.length ? `Tagging the files in ${quote(base(path))}…` : `Tidying ${quote(base(path))}…`);
        follow(r.id, (j) => {
          const o = tidyOutcome(j);
          const show = top && has('tagSearch') ? { label: 'Show ' + quote(top), run: () => S().tagSearch(top) } : moves.length ? { label: 'Show', run: () => S().navigate(path) } : undefined;
          if (j.state === 'failed') { toast(j.error || 'Tidy failed', 'error'); return; }
          if (j.state !== 'done') return;
          const parts = [];
          if (o.moved) parts.push(`${plural(o.moved, 'file')} moved`);
          if (o.tagged) parts.push(`${plural(o.tagged, 'file')} tagged`);
          if (!o.bad) toast(`Tidied ${quote(base(path))}: ${parts.join(', ') || 'nothing changed'}. ⌘Z takes it back.`, 'success', 9000, show);
          else toast(`${parts.join(', ') || 'Nothing changed'}; ${o.bad} couldn’t be done: ${(j.results.find((x) => x.error) || {}).error || ''}`, 'warning', 9000, show);
        });
      } catch (e) { ctx.setBusy(false); sum.textContent = errText(e); sum.classList.add('error'); go.disabled = false; }
    });
    load();
  }
  // a Tidy job's results: tag results name the file twice (source = target), moves name where it went
  function tidyOutcome(j) {
    const res = j.results || [];
    return {
      moved: res.filter((r) => !r.error && !r.skipped && r.target && r.target !== r.source).length,
      tagged: res.filter((r) => !r.error && r.tags && r.tags.length).length,
      bad: res.filter((r) => r.error).length
    };
  }

  // ------------------------------------------------------------------ topics as Finder tags
  const COLORS = [['none', 'No colour'], ['gray', 'Gray'], ['green', 'Green'], ['purple', 'Purple'], ['blue', 'Blue'], ['yellow', 'Yellow'], ['red', 'Red'], ['orange', 'Orange']];
  // src: { entity, name } | { cluster, name }
  function openTopicTag(src) {
    const kit = K();
    if (!kit || !src) return;
    const ctx = kit.openModal({ name: 'org-tag', title: 'Write Topic as Finder Tag', icon: 'entity', size: 'md' });
    if (!ctx) return;
    const tag = h('input', { type: 'text', id: 'org-tag-name', class: 'tl-input', value: src.name || '', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select', maxlength: '255' });
    const color = h('select', { id: 'org-tag-color', class: 'tl-select' }, COLORS.map(([v, t]) => h('option', { value: v, text: t })));
    const list = h('div', { class: 'org-list', id: 'org-tag-list', role: 'list', 'aria-label': 'Files' });
    const sum = h('p', { class: 'org-sum', id: 'org-tag-sum', role: 'status', 'aria-live': 'polite' });
    ctx.body.classList.add('org-body');
    ctx.body.append(
      h('p', { class: 'tl-hint org-hint', text: `Adds the tag to every file about ${quote(src.name)}, so Finder, Spotlight and other apps see the topic too. Files that already have the tag keep it as it is.` }),
      h('div', { class: 'org-grid' }, kit.field('Tag', tag), kit.field('Colour', color)), list, sum);
    const go = kit.btn('Add Tag', { primary: true, id: 'org-tag-go', disabled: true });
    ctx.foot.append(h('span', { class: 'tl-grow' }), kit.btn('Cancel', { onClick: () => ctx.close() }), go);
    let timer = 0, seq = 0, last = null;
    const body = (dry) => Object.assign(src.entity ? { entity: src.entity } : { cluster: src.cluster }, { tag: tag.value.trim(), color: color.value, dryRun: dry });
    function later() { clearTimeout(timer); go.disabled = true; timer = setTimeout(preview, 200); }
    async function preview() {
      const my = ++seq;
      if (!tag.value.trim()) { sum.textContent = 'Enter a tag'; sum.classList.add('error'); return; }
      try { last = await api('POST', '/api/organize/tag', body(true)); }
      catch (e) { if (my === seq) { last = null; sum.textContent = errText(e); sum.classList.add('error'); } return; }
      if (my !== seq) return;
      sum.classList.remove('error');
      list.textContent = '';
      for (const f of last.files.slice(0, 400)) {
        list.append(h('div', { class: 'org-item' + (f.has ? ' skip' : ''), role: 'listitem', 'aria-label': f.name + (f.has ? ', already tagged' : '') }, fileIcon(f), h('span', { class: 'org-name', title: f.path, text: f.name }),
          f.has ? h('span', { class: 'org-why', text: 'already tagged' }) : null, h('span', { class: 'org-from', text: tildify(f.path.slice(0, f.path.lastIndexOf('/'))) })));
      }
      const had = last.files.length - last.add;
      sum.textContent = last.add ? `Adds ${quote(last.tag)} to ${plural(last.add, 'file')}${had ? `; ${had} already ${had === 1 ? 'has' : 'have'} it` : ''}. Undo (⌘Z) removes it again.` : last.files.length ? 'Every file already has this tag.' : 'No files.';
      go.disabled = !last.add;
      leaveNote(sum, last);
    }
    tag.addEventListener('input', later);
    color.addEventListener('change', later);
    tag.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); if (!go.disabled) go.click(); } });
    go.addEventListener('click', async () => {
      ctx.setBusy(true); go.disabled = true;
      try {
        const r = await api('POST', '/api/organize/tag', body(false));
        ctx.setBusy(false); ctx.close();
        const bad = r.errors ? Object.keys(r.errors).length : 0;
        toast(bad ? `Tagged ${plural(r.add, 'file')}; ${bad} couldn’t be tagged` : `Tagged ${plural(r.add, 'file')} ${quote(r.tag)}. ⌘Z removes the tag again.`, bad ? 'warning' : 'success', 7000);
        if (has('refresh')) S().refresh();
      } catch (e) { ctx.setBusy(false); sum.textContent = errText(e); sum.classList.add('error'); go.disabled = false; }
    });
    later();
    kit.focusFirst(ctx.el);
  }

  // ------------------------------------------------------------------ Smart Folders from meaning
  // sf: { name, meaning } | { name, tree }; asks for the name, saves, opens it
  function openSaveSmart(sf, what) {
    const kit = K();
    if (!kit || !sf) return;
    if (!has('smartFolders') || !has('saveSmartFolders')) { toast('Smart Folders aren’t available', 'error'); return; }
    const ctx = kit.openModal({ name: 'org-smart', title: 'Save as Smart Folder', icon: 'smart', size: 'sm' });
    if (!ctx) return;
    const name = h('input', { type: 'text', id: 'org-smart-name', class: 'tl-input', value: freeName(sf.name, S().smartFolders()), maxlength: '80', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const status = h('p', { class: 'org-sum', role: 'status', 'aria-live': 'polite' });
    ctx.body.classList.add('org-body');
    ctx.body.append(h('p', { class: 'org-what' }, kit.icon('smart'), h('span', { text: what || '' })), kit.field('Name', name),
      h('p', { class: 'tl-hint org-hint', text: sf.tree ? 'It shows the files of this branch that contain your words, as the tree finds them, every time you open it.' : 'It asks Strom Mind again every time you open it, so it always shows the current files.' }), status);
    const go = kit.btn('Save and Show', { primary: true, id: 'org-smart-go' });
    ctx.foot.append(h('span', { class: 'tl-grow' }), kit.btn('Cancel', { onClick: () => ctx.close() }), go);
    name.addEventListener('input', () => { go.disabled = !name.value.trim(); });
    name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); go.click(); } });
    go.addEventListener('click', async () => {
      if (!name.value.trim()) return;
      const list = S().smartFolders();
      const item = Object.assign({}, sf, { name: freeName(name.value.trim(), list) });
      const before = new Set(list.map((x) => x.id));
      ctx.setBusy(true); go.disabled = true;
      try {
        const saved = await S().saveSmartFolders(list.concat([item])) || [];
        const it = saved.find((x) => !before.has(x.id));
        ctx.setBusy(false); ctx.close();
        toast(`Saved Smart Folder ${quote(item.name)}`, 'success');
        if (it && has('openSmart')) S().openSmart(it.id);
      } catch (e) { ctx.setBusy(false); go.disabled = false; status.textContent = errText(e); status.classList.add('error'); }
    });
    kit.focusFirst(ctx.el);
  }
  // Edit for a Smart Folder made from meaning or the tree: rename or delete (its question can't be edited here)
  function openEditSmart(o) {
    const kit = K();
    const list = has('smartFolders') ? S().smartFolders() : [];
    const sf = list.find((x) => x.id === (o && o.id));
    if (!kit || !sf) { toast('This Smart Folder no longer exists', 'error'); return; }
    const ctx = kit.openModal({ name: 'org-smart-edit', title: 'Edit Smart Folder', icon: 'smart', size: 'sm' });
    if (!ctx) return;
    const name = h('input', { type: 'text', id: 'org-smart-name', class: 'tl-input', value: sf.name, maxlength: '80', spellcheck: 'false', autocomplete: 'off', 'data-autofocus': 'select' });
    const m = sf.meaning || {}, t = sf.tree || {};
    const desc = sf.tree ? `From the tree: ${t.branch ? 'branch ' + quote(t.branch) : 'every branch'}${t.words ? ', with ' + quote(t.words) : ''}` : m.q ? `${m.by === 'search' ? 'Search by meaning' : 'Question'}: ${quote(m.q)}` : m.entity ? `Everything about ${quote(m.entity)}` : `A topic of Strom Mind`;
    const status = h('p', { class: 'org-sum', role: 'status', 'aria-live': 'polite' });
    ctx.body.classList.add('org-body');
    ctx.body.append(h('p', { class: 'org-what' }, kit.icon('smart'), h('span', { text: desc })), kit.field('Name', name), status);
    const del = kit.btn('Delete', { id: 'org-smart-delete', cls: 'subtle', icon: 'trash' });
    const save = kit.btn('Save', { primary: true, id: 'org-smart-save' });
    ctx.foot.append(del, h('span', { class: 'tl-grow' }), kit.btn('Cancel', { onClick: () => ctx.close() }), save);
    async function persist(next, msg) {
      ctx.setBusy(true);
      try { await S().saveSmartFolders(next); ctx.setBusy(false); ctx.close(); toast(msg, 'success'); }
      catch (e) { ctx.setBusy(false); status.textContent = errText(e); status.classList.add('error'); }
    }
    save.addEventListener('click', () => { const v = name.value.trim(); if (!v) return; persist(list.map((x) => (x.id === sf.id ? Object.assign({}, x, { name: freeName(v, list.filter((y) => y.id !== sf.id)) }) : x)), 'Saved Smart Folder ' + quote(v)); });
    name.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); save.click(); } });
    del.addEventListener('click', async () => {
      if (!(await kit.confirmDlg({ title: 'Delete Smart Folder ' + quote(sf.name) + '?', text: 'Only the saved search is deleted; the files it finds are not touched.', okLabel: 'Delete' }))) return;
      persist(list.filter((x) => x.id !== sf.id), 'Deleted Smart Folder ' + quote(sf.name));
    });
    kit.focusFirst(ctx.el);
  }
  // from the tree's frame: the tree closes, the dialog opens over Folders
  function saveTree(state) {
    const sf = treeSmart(state);
    if (!sf) { toast('Choose a branch or type a word in the tree first'); return false; }
    if (root.stromTree && root.stromTree.isOpen()) root.stromTree.close();
    const t = sf.tree;
    openSaveSmart(sf, `Tree: ${state.branch ? 'branch ' + quote(state.branch) : 'every branch'}${t.words ? ', files with ' + quote(t.words) : ''}`);
    return true;
  }

  // ------------------------------------------------------------------ what the current view offers
  function view() {
    const v = has('virtual') ? S().virtual() : null;
    const sr = has('search') ? S().search() : null;
    return { v, sr };
  }
  function mindOn() { return !!(root.StromMind && root.StromMind.available && root.StromMind.available()); }
  // the source for Collect: the selection, else what the view lists
  function collectSource(entries) {
    const sel = (entries && entries.length ? entries : (has('selection') ? S().selection() : [])).filter((e) => !(has('isArchivePath') && S().isArchivePath(e.path)));
    if (sel.length) return { paths: sel.map((e) => e.path), name: sel.length === 1 ? sel[0].name.replace(/\.[^.]+$/, '') : '' };
    const { v, sr } = view();
    if (v || sr) {
      const shown = has('entries') ? S().entries() : [];
      const name = v ? (v.kind === 'ask' ? v.q : v.name) : sr && sr.q && !/^smart:/.test(sr.q) ? sr.q : (sr && sr.smartName) || '';
      if (shown.length) return { paths: shown.map((e) => e.path), name: name || '' };
    }
    return null;
  }
  function collect(entries) {
    const src = collectSource(entries);
    if (!src) { toast('Select items, or open search results, an entity or a topic first'); return; }
    openCollect(src);
  }
  // the folder a Tidy command means: the one selected folder, else the folder this tab shows
  function tidyPick(entries) {
    const sel = entries && entries.length ? entries : (has('selection') ? S().selection() : []);
    if (sel.length === 1 && sel[0].isDir && !sel[0].isPackage) return { path: sel[0].path, entry: sel[0] };
    return { path: !view().sr && has('current') ? S().current() : '', entry: null };
  }
  // why Tidy is not offered there ('' = it is): off for cloud folders and network shares unless Settings › Privacy &
  // Security allows it (DESIGN §22.6; the engine refuses the same way). entry: a folder in the list; none = tidyPick()
  function tidyWhy(entry) {
    const L = root.StromLeave;
    if (!L || !has('settings')) return '';
    if (entry === undefined) entry = tidyPick().entry;
    const stored = entry ? (root.StromStorage ? root.StromStorage.kindOf(entry) : entry.storage) : (has('stored') ? S().stored() : null);
    return L.tidyOff(stored, S().settings());
  }
  const tidyItem = (item, entry) => { const why = tidyWhy(entry); return why ? root.StromLeave.tidyItem(item, why) : item; };
  function tidy(entries, mode) {
    const pick = tidyPick(entries), p = pick.path;
    if (!p || (has('isArchivePath') && S().isArchivePath(p))) { toast('Open or select a folder to tidy'); return; }
    const why = tidyWhy(pick.entry);
    if (why) { toast(why, 'warning', 8000); return; }
    openTidy(p, mode ? { mode } : undefined);
  }
  function saveView() {
    const sf = meaningSmart(view().v);
    if (!sf) { toast('Open a search by meaning, an entity or a topic first'); return; }
    openSaveSmart(sf, view().v.kind === 'ask' ? `Question ${quote(view().v.q)}` : view().v.kind === 'meaning' ? `Search by meaning ${quote(view().v.q)}` : view().v.kind === 'entity' ? `Everything about ${quote(view().v.name)}` : `The topic ${quote(view().v.name)}`);
  }
  function tagView() {
    const v = view().v;
    if (!v || (v.kind !== 'entity' && v.kind !== 'cluster')) { toast('Open an entity or a topic first'); return; }
    openTopicTag(v.kind === 'entity' ? { entity: (v.info && v.info.id) || v.entityName, name: v.name } : { cluster: v.clusterId, name: v.name });
  }
  function command(id, ctx) {
    ctx = ctx || {};
    switch (id) {
      case 'organize-collect': collect(ctx.entries); break;
      case 'organize-tidy': tidy(ctx.entries); break;
      case 'organize-tidy-tags': tidy(ctx.entries, 'tags'); break;
      case 'organize-save-smart': saveView(); break;
      case 'organize-tag': tagView(); break;
      default: break;
    }
  }
  // commands for the palette and the native menus (app.js commandList)
  function commands() {
    const c = (id, label, icon, enabled) => ({ id, label, shortcut: '', icon, iconHtml: '', run: () => command(id), enabled });
    const ro = () => has('current') && has('isArchivePath') && S().isArchivePath(S().current() || '');
    return [
      c('organize-collect', 'Collect into Folder…', 'i-folder-line', () => !!collectSource()),
      Object.assign(c('organize-tidy', 'Tidy Folder…', 'i-sparkle', () => !view().sr && !ro() && !!(has('current') && S().current()) && !tidyWhy()), { why: tidyWhy }),
      Object.assign(c('organize-tidy-tags', 'Tidy Folder with Tags…', 'i-tag', () => !view().sr && !ro() && !!(has('current') && S().current()) && !tidyWhy()), { why: tidyWhy }),
      c('organize-save-smart', 'Save as Smart Folder…', 'i-smart', () => !!meaningSmart(view().v)),
      c('organize-tag', 'Write Topic as Finder Tag…', 'i-tag', () => { const v = view().v; return !!v && (v.kind === 'entity' || v.kind === 'cluster'); })
    ];
  }
  // items for a row's context menu (app.js openRowMenu)
  function rowItems(sel, single, ro) {
    const onDisk = sel.length && !sel.some((e) => has('isArchivePath') && S().isArchivePath(e.path));
    if (!onDisk) return [];
    const out = [{ action: 'organize-collect', label: sel.length > 1 ? `Collect ${sel.length} Items into Folder…` : 'Collect into Folder…', icon: 'i-folder-line' }];
    if (single && single.isDir && !single.isPackage && !ro) out.push(tidyItem({ action: 'organize-tidy', label: 'Tidy Folder…', icon: 'i-sparkle' }, single));
    return out;
  }
  // items for the background menu (app.js openBackgroundMenu)
  function backgroundItems(ro) {
    const { v, sr } = view();
    const out = [];
    if ((v || sr) && has('entries') && S().entries().length) out.push({ action: 'organize-collect', label: 'Collect These into Folder…', icon: 'i-folder-line' });
    if (meaningSmart(v)) out.push({ action: 'organize-save-smart', label: 'Save as Smart Folder…', icon: 'i-smart' });
    if (!sr && !ro) out.push(tidyItem({ action: 'organize-tidy', label: 'Tidy Folder…', icon: 'i-sparkle' }, null));
    return out;
  }
  // items for an entity or a topic in the sidebar (mind.js)
  function topicItems(n) {
    if (!n || (n.kind !== 'entity' && n.kind !== 'cluster')) return [];
    return [{ action: 'org-collect', label: 'Collect into Folder…', icon: 'i-folder-line' },
      { action: 'org-tag', label: 'Write as Finder Tag…', icon: 'i-tag' },
      { action: 'org-smart', label: 'Save as Smart Folder…', icon: 'i-smart' }];
  }
  function topicCommand(action, n, entityRef) {
    const src = n.kind === 'cluster' ? { cluster: n.id, name: n.name } : { entity: entityRef || n.id, name: n.name };
    if (action === 'org-collect') openCollect(src);
    else if (action === 'org-tag') openTopicTag(src);
    else if (action === 'org-smart') openSaveSmart({ name: n.name, meaning: n.kind === 'cluster' ? { cluster: n.id } : { entity: entityRef || n.id } }, n.kind === 'cluster' ? `The topic ${quote(n.name)}` : `Everything about ${quote(n.name)}`);
    else return false;
    return true;
  }
  function register() {
    const t = T();
    if (!t || typeof t.register !== 'function') return false;
    t.register('org-collect', (o) => openCollect(o));
    t.register('org-tidy', (o) => openTidy(o && o.path, o));
    t.register('org-tag', (o) => openTopicTag(o));
    t.register('org-smart', (o) => openSaveSmart(o && o.smart, o && o.what));
    t.register('smart-meaning', (o) => openEditSmart(o));
    return true;
  }
  if (!register()) document.addEventListener('DOMContentLoaded', register);

  root.StromOrganize = Object.assign({ openCollect, openTidy, openTopicTag, openSaveSmart, openEditSmart, saveTree, command, commands, rowItems, backgroundItems, topicItems, topicCommand, mindOn }, pure);
})(typeof window !== 'undefined' ? window : globalThis);
