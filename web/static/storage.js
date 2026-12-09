/* Strom — "Where your files are": marks that tell at a glance where an item's data lives
   (DESIGN §15.7). window.StromStorage in the page, module.exports for node --test
   (web/jstest/storage.test.js). The engine sends entry.storage:
     (none)     on this Mac's own disk          no mark: the normal case stays clean
     synced     on this Mac and online          cloud outline (iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox, Box)
     online     online only, not downloaded     cloud with a down arrow, icon dimmed (as Finder)
     network    on a network share              network-drive glyph (SMB/AFP/NFS/WebDAV)
     external   another disk connected to this Mac   no mark in lists; named in the path bar and Get Info
   Shape, tooltip and VoiceOver text carry the meaning; colour only repeats it. */
(function (root) {
  'use strict';

  const MIND_NOTE = 'Strom Mind skips files that are not on this Mac.';
  const KINDS = ['synced', 'online', 'network', 'external'];

  // glyphs (16×16, stroke = currentColor), injected once as a sprite of their own
  const SYMBOLS = {
    'st-synced': '<path d="M4.6 12.6a3 3 0 0 1-.5-5.95 4 4 0 0 1 7.75-.9 2.95 2.95 0 0 1 .35 5.88c-.15.02-.3.03-.45.03z"/>',
    'st-online': '<path d="M4.4 11.8a2.8 2.8 0 0 1-.45-5.56 3.8 3.8 0 0 1 7.35-.84 2.8 2.8 0 0 1 .8 5.4M8 7.4v6.4M5.9 11.8 8 13.9l2.1-2.1"/>',
    'st-network': '<rect x="2.2" y="2.4" width="11.6" height="6.2" rx="1.4"/><path d="M4.6 5.5h.01M8 8.6v2.6M2.2 13.6h11.6M6.4 13.6a1.6 1.6 0 0 1 3.2 0"/>',
    'st-external': '<rect x="1.8" y="4.4" width="12.4" height="7.2" rx="1.8"/><path d="M4.2 8.8h4.4M11.4 8.8h.01"/>',
    'st-local': '<rect x="1.8" y="2.4" width="12.4" height="8.4" rx="1.4"/><path d="M8 10.8v2.6M5.4 13.6h5.2"/>'
  };
  const symbolSprite = () => '<svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" style="position:absolute;width:0;height:0;overflow:hidden">' +
    Object.entries(SYMBOLS).map(([id, body]) => `<symbol id="${id}" viewBox="0 0 16 16"><g fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">${body}</g></symbol>`).join('') + '</svg>';
  const glyph = (kind) => `<svg class="st-glyph" aria-hidden="true" focusable="false"><use href="#st-${kind}"/></svg>`;

  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  // where an entry lives; older engines only sent entry.cloud ("cloud" = not downloaded, "local" = in iCloud Drive)
  function kindOf(e) {
    if (!e) return '';
    if (KINDS.includes(e.storage)) return e.storage;
    if (e.cloud === 'cloud') return 'online';
    if (e.cloud === 'local') return 'synced';
    return '';
  }

  // the places the sidebar knows (GET /api/places): names the cloud service or volume holding a path
  let places = [];
  function setPlaces(data) {
    const out = [];
    for (const sec of (data && data.sections) || []) {
      for (const it of sec.items || []) {
        if (!it || !it.path) continue;
        if (sec.id === 'cloud') out.push({ path: it.path, name: it.name, kind: 'synced' });
        else if (sec.id === 'volumes' && (it.storage === 'network' || it.storage === 'external')) out.push({ path: it.path, name: it.name, kind: it.storage });
      }
    }
    out.sort((a, b) => b.path.length - a.path.length);
    places = out;
  }
  // the service or volume name for path ("OneDrive – ExampleOrg", "Example Share"), '' when unknown
  function whereName(path) {
    const p = String(path || '');
    for (const x of places) if (p === x.path || p.startsWith(x.path + '/')) return x.name;
    if (/\/Library\/Mobile Documents(\/|$)/.test(p)) return 'iCloud Drive';
    return '';
  }

  // short phrase for a mark's tooltip / VoiceOver ("Synced with OneDrive – ExampleOrg")
  function phrase(kind, name) {
    switch (kind) {
      case 'synced': return name ? `Synced with ${name}` : 'Synced with a cloud service';
      case 'online': return name ? `Online only in ${name} — not downloaded` : 'Online only — not downloaded';
      case 'network': return name ? `On the network share “${name}”` : 'On a network share';
      case 'external': return name ? `On the disk “${name}”` : 'On another disk';
      default: return 'On this Mac';
    }
  }
  // the full explanation (tooltip, Get Info)
  function explain(kind, name) {
    switch (kind) {
      case 'synced': return `${phrase(kind, name)}: a copy is on this Mac, and it is also stored online.`;
      case 'online': return `${phrase(kind, name)}: the content is not on this Mac. Opening it downloads it. ${MIND_NOTE}`;
      case 'network': return `${phrase(kind, name)}: stored on another computer, not on this Mac.`;
      case 'external': return `${phrase(kind, name)}: connected to this Mac, not online.`;
      default: return 'On this Mac only: stored on this Mac’s own disk, not synced anywhere.';
    }
  }
  // Get Info / preview value: "On this Mac and online — synced with OneDrive – ExampleOrg"
  function storedText(kind, name) {
    switch (kind) {
      case 'synced': return `On this Mac and online — synced with ${name || 'a cloud service'}`;
      case 'online': return `Online only, not downloaded${name ? ` (${name})` : ''}`;
      case 'network': return `On a network share${name ? ` (${name})` : ''} — not on this Mac`;
      case 'external': return `On ${name ? `the disk “${name}”` : 'another disk'} connected to this Mac — not online`;
      default: return 'On this Mac';
    }
  }
  // Get Info / preview value as HTML: glyph + text (+ the Strom Mind note for online-only items)
  function storedHtml(kind, name) {
    const k = KINDS.includes(kind) ? kind : 'local';
    return `<span class="st-stored st-${k}" title="${esc(explain(k === 'local' ? '' : k, name))}">${glyph(k)}<span>${esc(storedText(k === 'local' ? '' : k, name))}` +
      (k === 'online' ? `<span class="st-stored-note">${esc(MIND_NOTE)}</span>` : '') + '</span></span>';
  }
  // several items: their common place, or '' when they differ
  function commonKind(entries) {
    const ks = new Set((entries || []).map(kindOf));
    return ks.size === 1 ? [...ks][0] : null;
  }
  // VoiceOver part of a row label ('' on this Mac's disk)
  function ariaPart(e) {
    const k = kindOf(e);
    if (k === 'synced') return 'synced with the cloud';
    if (k === 'online') return 'online only, not downloaded';
    if (k === 'network') return 'on a network share';
    if (k === 'external') return 'on another disk';
    return '';
  }

  // the mark after a name in lists, icons and search results ('' for this Mac and external disks)
  function badgeHtml(e) {
    const k = kindOf(e);
    if (!k || k === 'external') return '';
    const tip = explain(k, whereName(e.path));
    return `<span class="st-badge st-${k}" title="${esc(tip)}" aria-hidden="true">${glyph(k)}</span>`;
  }
  // extra row class: online-only items get a dimmed icon (Finder does the same)
  const rowClass = (e) => (kindOf(e) === 'online' ? ' st-is-online' : '');

  // path bar chip for the folder on screen. stored = {kind, label} from /api/list ('local' → none).
  function chipInfo(stored, path) {
    let kind = stored && stored.kind, name = stored && stored.label;
    if (!kind) { const n = whereName(path); if (n) { kind = (places.find((x) => x.name === n) || {}).kind || 'synced'; name = n; } }
    if (!KINDS.includes(kind)) return null;
    const short = { synced: name || 'Synced', online: 'Online only', network: name ? `Network: ${name}` : 'Network share', external: name ? `Disk: ${name}` : 'Other disk' }[kind];
    return { kind, name: name || '', text: short, title: explain(kind, name) + ' Click for “Where your files are”.' };
  }
  let lastChip = null;
  function renderChip(container, after, stored, path) {
    if (!container) return;
    lastChip = [container, after, stored, path];
    renderFilterPill(container, after);
    const old = container.querySelector('.crumb-st');
    const info = chipInfo(stored, path);
    if (!info) { if (old) old.remove(); return; }
    const b = old || container.ownerDocument.createElement('button');
    b.type = 'button';
    b.tabIndex = -1;
    b.className = `crumb-st st-${info.kind}`;
    b.title = info.title;
    b.setAttribute('aria-label', `${phrase(info.kind, info.name)}. Where your files are`);
    b.innerHTML = glyph(info.kind) + `<span>${esc(info.text)}</span>`;
    if (!old) { b.addEventListener('click', (ev) => { ev.stopPropagation(); openLegend(b); }); if (after && after.after) after.after(b); else container.append(b); }
  }

  function renderFilterPill(container, after) {
    const old = container.querySelector('.crumb-st-filter');
    if (filter !== 'local') { if (old) old.remove(); return; }
    if (old) return;
    const b = container.ownerDocument.createElement('button');
    b.type = 'button';
    b.tabIndex = -1;
    b.className = 'crumb-st crumb-st-filter st-local';
    b.title = 'Showing only items on this Mac: online-only items and network shares are hidden. Click to show everything.';
    b.setAttribute('aria-label', 'Showing only items on this Mac. Show everything');
    b.innerHTML = glyph('local') + '<span>Only on this Mac</span><span class="st-x" aria-hidden="true">×</span>';
    b.addEventListener('click', (ev) => { ev.stopPropagation(); setFilter('all'); });
    if (after && after.after) after.after(b); else container.append(b);
  }

  // sidebar: a mark for network shares and synced Quick access folders; the Cloud section's own icons say it already
  function decorateNav(node, it, sectionId) {
    if (!node || !it) return;
    let k = KINDS.includes(it.storage) ? it.storage : '';
    if (!k && it.path) { const n = whereName(it.path); if (n) k = (places.find((x) => x.name === n) || {}).kind || 'synced'; }   // Finder favorites
    const old = node.querySelector('.st-nav');
    if (old) old.remove();
    if (!k) return;
    const name = it.name || '';
    const tip = explain(k, sectionId === 'cloud' || k !== 'synced' ? name : whereName(it.path));
    node.title = node.title ? `${node.title}\n${tip}` : tip;
    node.setAttribute('aria-description', phrase(k, sectionId === 'cloud' ? name : ''));
    if (sectionId === 'cloud' || k === 'external' || /cloud/.test(it.icon || '')) return;   // its icon says it already
    const s = node.ownerDocument.createElement('span');
    s.className = `st-nav st-${k}`;
    s.setAttribute('aria-hidden', 'true');
    s.innerHTML = glyph(k);
    const label = node.querySelector('.nav-label, .tree-label');
    if (label) label.after(s); else node.append(s);
  }

  // optional filter (command palette): 'all' | 'local' (only what is on this Mac: hides online-only and network items).
  // Kept for this window only (sessionStorage), and shown as a pill in the path bar while on, so nothing hides silently.
  function passes(e, mode) {
    if (mode !== 'local') return true;
    const k = kindOf(e);
    return k !== 'online' && k !== 'network';
  }
  let filter = 'all';
  try { if (root && root.sessionStorage && root.sessionStorage.getItem('strom.storageFilter') === 'local') filter = 'local'; } catch (e) { /* no storage */ }
  const filterMode = () => filter;
  function setFilter(mode) {
    filter = mode === 'local' ? 'local' : 'all';
    try { root.sessionStorage.setItem('strom.storageFilter', filter); } catch (e) { /* no storage */ }
    if (lastChip) renderChip.apply(null, lastChip);
    const s = root && root.strom;
    if (s && typeof s.refresh === 'function') s.refresh('all');
    return filter;
  }

  // "Where your files are" — the legend, as a small popover (anchor) or centred (no anchor)
  const LEGEND = [
    ['local', 'On this Mac', 'No mark. Stored only on this Mac’s own disk, not synced anywhere.'],
    ['synced', 'Synced', 'Cloud outline. A copy is on this Mac and the same item is also stored online (iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox, Box).'],
    ['online', 'Online only', 'Cloud with an arrow, dimmed icon. The content is not on this Mac; opening it downloads it. ' + MIND_NOTE],
    ['network', 'Network share', 'Network drive. Stored on another computer (a server or NAS), not on this Mac.'],
    ['external', 'Another disk', 'No mark in lists; the path bar names the disk. On a USB or Thunderbolt disk, SD card or disk image connected to this Mac — not online.']
  ];
  function legendHtml() {
    return '<h2 class="st-legend-title" id="st-legend-title">Where your files are</h2><dl class="st-legend-list">' +
      LEGEND.map(([k, t, d]) => `<div class="st-legend-row st-${k}"><dt>${glyph(k)}<span>${esc(t)}</span></dt><dd>${esc(d)}</dd></div>`).join('') +
      '</dl><p class="st-legend-foot">Strom never downloads an online-only file by itself: only opening or copying it, or Download Now, does. Its preview and thumbnail wait until it is downloaded.</p>' +
      (root && root.StromMindLoc ? `<p class="st-legend-foot st-legend-groups">${esc(root.StromMindLoc.LEGEND_NOTE)}</p>` : '');   // groups by location (mindloc.js)
  }
  let legendEl = null, legendPrev = null;
  function closeLegend() {
    if (!legendEl) return;
    legendEl.remove(); legendEl = null;
    document.removeEventListener('mousedown', outside, true);
    document.removeEventListener('keydown', onKey, true);
    if (legendPrev && legendPrev.isConnected) legendPrev.focus({ preventScroll: true });
  }
  function outside(ev) { if (legendEl && !legendEl.contains(ev.target)) closeLegend(); }
  function onKey(ev) { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); closeLegend(); } }
  function openLegend(anchor) {
    if (legendEl) { closeLegend(); return; }
    legendPrev = document.activeElement;
    const d = document.createElement('div');
    d.className = 'st-legend' + (anchor ? '' : ' centered');
    d.setAttribute('role', 'dialog');
    d.setAttribute('aria-labelledby', 'st-legend-title');
    d.tabIndex = -1;
    d.innerHTML = legendHtml() + '<button type="button" class="btn st-legend-ok">Done</button>';
    document.body.append(d);
    if (anchor && anchor.getBoundingClientRect) {
      const r = anchor.getBoundingClientRect(), w = d.offsetWidth;
      d.style.left = Math.max(8, Math.min(window.innerWidth - w - 8, r.right - w)) + 'px';
      d.style.top = (r.bottom + 6) + 'px';
    }
    d.querySelector('.st-legend-ok').addEventListener('click', closeLegend);
    legendEl = d;
    setTimeout(() => { document.addEventListener('mousedown', outside, true); document.addEventListener('keydown', onKey, true); }, 0);
    d.querySelector('.st-legend-ok').focus();
  }

  const api = { KINDS, MIND_NOTE, SYMBOLS, kindOf, setPlaces, whereName, phrase, explain, storedText, storedHtml, commonKind, ariaPart, badgeHtml, rowClass, chipInfo, renderChip, decorateNav, passes, filterMode, setFilter, legendHtml, openLegend, closeLegend, symbolSprite };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root && root.document) {
    root.StromStorage = api;
    const inject = () => { const h = root.document.createElement('div'); h.innerHTML = symbolSprite(); root.document.body.prepend(h.firstChild); };
    if (root.document.body) inject(); else root.document.addEventListener('DOMContentLoaded', inject);
  }
})(typeof window !== 'undefined' ? window : null);
