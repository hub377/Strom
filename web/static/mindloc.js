/* Strom — where Strom Mind's groups are (DESIGN §19.21). Generated groups (clusters) never mix locations:
   a group is on this Mac, in one cloud (iCloud Drive, a OneDrive / SharePoint / Google Drive / Dropbox / Box
   folder) or on one network share. The engine sends
     cluster:  location {kind: 'local' | 'cloud' | 'network', label}        (/api/mind/tree, /clusters, /list)
     entity:   places [{kind, label, count}]  — its files per location, absent when all are on this Mac
     listing:  places [{kind, label, count, paths}]                         — for the "Where" filter of the bar
   This file is the logic and the small marks: icon, compact label, tooltip, VoiceOver text, order, filter.
   The glyphs and colours are the storage marks' (storage.js / storage.css): cloud outline, network drive.
   window.StromMindLoc in the page, module.exports for node --test (web/jstest/mindloc.test.js). */
(function (root) {
  'use strict';

  const arr = (x) => (Array.isArray(x) ? x : []);
  const num = (n) => Number(n || 0).toLocaleString('en-US');
  const files = (n) => (n === 1 ? 'file' : 'files');

  // a location as the engine sends it → {kind, label}; anything unknown is this Mac
  function norm(loc) {
    const kind = loc && (loc.kind === 'cloud' || loc.kind === 'network') ? loc.kind : 'local';
    return { kind, label: kind === 'local' ? '' : String((loc && loc.label) || '') };
  }
  const isLocal = (loc) => norm(loc).kind === 'local';
  // identity of a location (filter value, grouping)
  function key(loc) { const l = norm(loc); return l.kind === 'local' ? 'local' : l.kind + ':' + l.label; }
  // the storage mark that stands for it: cloud outline, network drive, none on this Mac
  function glyphKind(loc) { const k = norm(loc).kind; return k === 'cloud' ? 'synced' : k === 'network' ? 'network' : ''; }

  // "OneDrive – ExampleOrg" → "OneDrive" when no other known label starts the same way; else the whole label
  function compact(label, known) {
    const s = String(label || '');
    const i = s.indexOf(' – ');
    if (i <= 0) return s;
    const head = s.slice(0, i);
    const clash = arr(known).some((o) => o && o !== s && (o === head || String(o).startsWith(head + ' – ')));
    return clash ? s : head;
  }
  // what a row shows after the group's name: "OneDrive", "Example Share", "Cloud" when the label is withheld
  function shortLabel(loc, known) {
    const l = norm(loc);
    if (l.kind === 'local') return '';
    return compact(l.label, known) || (l.kind === 'cloud' ? 'Cloud' : 'Network');
  }
  // "in OneDrive – ExampleOrg", "on the network share “Example Share”", "on this Mac"
  function where(loc) {
    const l = norm(loc);
    if (l.kind === 'cloud') return l.label ? `in ${l.label}` : 'in a cloud';
    if (l.kind === 'network') return l.label ? `on the network share “${l.label}”` : 'on a network share';
    return 'on this Mac';
  }
  // tooltip of a group's mark
  function explain(loc) {
    const l = norm(loc);
    if (l.kind === 'cloud') return `Cloud group: every file of this group is ${where(l)} — stored online, not only on this Mac. Groups never mix files on this Mac with files in a cloud.`;
    if (l.kind === 'network') return `Network group: every file of this group is ${where(l)} — stored on another computer, not on this Mac.`;
    return 'Every file of this group is on this Mac.';
  }
  // VoiceOver: the part added to a group's name ('' on this Mac)
  function aria(loc) {
    const l = norm(loc);
    if (l.kind === 'cloud') return l.label ? `cloud group in ${l.label}` : 'cloud group';
    if (l.kind === 'network') return l.label ? `group on the network share ${l.label}` : 'group on a network share';
    return '';
  }

  // an entity's (or a listing's) files per location → what to say about it; null when all are on this Mac.
  // {kind: 'synced'|'network' (the mark), text: "3 of 12 files are in OneDrive – ExampleOrg", all: every file is elsewhere}
  function summary(places, total) {
    const ps = arr(places).map((p) => Object.assign(norm(p), { count: Number(p && p.count) || 0 })).filter((p) => p.count > 0);
    const away = ps.filter((p) => p.kind !== 'local');
    if (!away.length) return null;
    const sum = ps.reduce((n, p) => n + p.count, 0);
    const all = typeof total === 'number' && total > 0 ? Math.max(total, sum) : sum;
    const n = away.reduce((x, p) => x + p.count, 0);
    const kind = away.some((p) => p.kind === 'cloud') ? 'synced' : 'network';
    let text;
    if (away.length === 1) {
      text = n >= all ? (all === 1 ? `The file is ${where(away[0])}` : `All ${num(all)} files are ${where(away[0])}`) : `${num(n)} of ${num(all)} ${files(all)} ${n === 1 ? 'is' : 'are'} ${where(away[0])}`;
    } else {
      text = (n >= all ? `All ${num(all)} files are not on this Mac: ` : `${num(n)} of ${num(all)} files are not on this Mac: `) + away.map((p) => `${num(p.count)} ${where(p)}`).join(', ');
    }
    return { kind, text, all: n >= all, away: n, total: all };
  }

  // sidebar order: groups on this Mac first, then per cloud (by name), then network shares; otherwise as given
  function rank(loc) { const k = norm(loc).kind; return k === 'cloud' ? 1 : k === 'network' ? 2 : 0; }
  function sortGroups(nodes) {
    return arr(nodes).map((n, i) => [n, i]).sort((a, b) => {
      const la = norm(a[0].location), lb = norm(b[0].location);
      return rank(la) - rank(lb) || la.label.toLowerCase().localeCompare(lb.label.toLowerCase()) || a[1] - b[1];
    }).map((x) => x[0]);
  }
  // every cloud / share label among nodes (for compact labels that stay unambiguous)
  function labelsOf(nodes) {
    const out = new Set();
    const walk = (ns) => { for (const n of arr(ns)) { if (n && n.location && n.location.label) out.add(n.location.label); if (n) walk(n.children); } };
    walk(nodes);
    return [...out];
  }

  // the "Where" filter of a page: [{id: '', text: 'Everywhere'}, {id: 'local', text: 'On this Mac', count}, {id: 'cloud:…', …}];
  // empty when every listed file is on this Mac (nothing to choose)
  function filterChoices(places) {
    const ps = arr(places).map((p) => Object.assign(norm(p), { count: Number(p && p.count) || arr(p && p.paths).length, paths: arr(p && p.paths) })).filter((p) => p.count > 0);
    if (!ps.some((p) => p.kind !== 'local') || ps.length < 2) return [];
    const known = ps.map((p) => p.label).filter(Boolean);
    const out = [{ id: '', text: 'Everywhere', kind: '', count: ps.reduce((n, p) => n + p.count, 0), title: 'Show the files of every location' }];
    for (const p of ps) {
      out.push({
        id: key(p), kind: glyphKind(p), count: p.count, paths: p.paths,
        text: p.kind === 'local' ? 'On this Mac' : shortLabel(p, known),
        title: `Show only the ${num(p.count)} ${files(p.count)} ${where(p)}`
      });
    }
    return out;
  }
  // the predicate for a chosen filter id (null = no filter)
  function filterFor(places, id) {
    if (!id) return null;
    const p = arr(places).find((x) => key(x) === id);
    if (!p) return null;
    const set = new Set(arr(p.paths));
    return (e) => !!e && set.has(e.path);
  }

  // ---- DOM (the page only) ----
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const glyphHtml = (kind, cls) => `<svg class="st-glyph${cls ? ' ' + cls : ''}" aria-hidden="true" focusable="false"><use href="#st-${kind}"/></svg>`;
  // the icon of a cloud / network group (in place of the cluster icon); '' on this Mac
  function iconHtml(loc) { const g = glyphKind(loc); return g ? glyphHtml(g, 'i mind-loc-icon') : ''; }
  // the compact label after a group's name: <span class="mind-loc-label st-synced">OneDrive</span>
  function labelHtml(loc, known) {
    const g = glyphKind(loc);
    return g ? `<span class="mind-loc-label st-${g}" aria-hidden="true">${esc(shortLabel(loc, known))}</span>` : '';
  }
  // the small mark of an entity with files elsewhere
  function markHtml(sum) {
    return sum ? `<span class="st-nav mind-loc-mark st-${sum.kind}${sum.all ? ' all' : ''}" title="${esc(sum.text)}" aria-hidden="true">${glyphHtml(sum.kind)}</span>` : '';
  }
  // a chip for bars: glyph + text
  function chipHtml(kind, text, title) {
    return `<span class="crumb-st mind-loc-chip st-${kind}" title="${esc(title || text)}">${glyphHtml(kind)}<span>${esc(text)}</span></span>`;
  }
  // one line for the legend "Where your files are"
  const LEGEND_NOTE = 'Groups in Meaning follow the same marks: a group with a cloud is made only of files in that cloud, a group with a network drive only of files on that share, and a group without a mark only of files on this Mac. Strom never puts them in one group.';

  const api = { norm, isLocal, key, glyphKind, compact, shortLabel, where, explain, aria, summary, sortGroups, labelsOf, filterChoices, filterFor, iconHtml, labelHtml, markHtml, chipHtml, LEGEND_NOTE };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root) root.StromMindLoc = api;
})(typeof window !== 'undefined' ? window : null);
