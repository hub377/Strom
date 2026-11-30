/* Strom — how the folder list orders its rows. Pure: no DOM, no app state.
   window.StromSort in the page, module.exports for node --test (web/jstest/sort.test.js).

   sortEntries(entries, {col, dir, foldersFirst, compareNames, compareText, sizeOf, dirname})
     col           name | mtime | size | kind | loc
     dir           1 = ascending (A to Z, oldest first), -1 = descending (newest first)
     foldersFirst  true: folders above files (the default); false: folders and files interleave
   Ties on the chosen column are broken by name, always A to Z, so a list sorted by date
   reads the same in both directions for files changed at the same moment. */
(function (root) {
  'use strict';

  const plainNames = (a, b) => {
    const x = String(a.name || '').toLowerCase(), y = String(b.name || '').toLowerCase();
    return x < y ? -1 : x > y ? 1 : 0;
  };
  const num = (v) => (typeof v === 'number' && isFinite(v) ? v : -Infinity);
  const cmpNum = (x, y) => (x === y ? 0 : x < y ? -1 : 1);

  function sortEntries(entries, opts) {
    const o = opts || {};
    const dir = o.dir < 0 ? -1 : 1;
    const byName = o.compareNames || plainNames;
    const sizeOf = o.sizeOf || ((e) => e.size);
    const dirname = o.dirname || ((p) => String(p || '').replace(/\/[^/]*$/, ''));
    const text = o.compareText
      ? (x, y) => o.compareText(String(x || ''), String(y || ''))
      : (x, y) => String(x || '').localeCompare(String(y || ''), undefined, { sensitivity: 'base' });
    const keys = {
      mtime: (a, b) => cmpNum(num(a.mtime), num(b.mtime)),
      size: (a, b) => cmpNum(num(sizeOf(a)), num(sizeOf(b))),
      kind: (a, b) => text(a.kind, b.kind),
      loc: (a, b) => text(dirname(a.path), dirname(b.path))
    };
    const key = keys[o.col];
    const cmp = key
      ? (a, b) => (dir * key(a, b)) || byName(a, b)
      : (a, b) => dir * byName(a, b);
    const folders = o.foldersFirst !== false;
    return entries.slice().sort(folders ? (a, b) => ((b.isDir ? 1 : 0) - (a.isDir ? 1 : 0)) || cmp(a, b) : cmp);
  }

  // The direction a column starts in when it is chosen: dates newest first (as Finder does).
  const firstDir = (col) => (col === 'mtime' ? -1 : 1);

  const dirLabels = (col) => (col === 'mtime'
    ? { asc: 'Oldest First', desc: 'Newest First' }
    : { asc: 'Ascending', desc: 'Descending' });

  const api = { sortEntries, firstDir, dirLabels };
  if (typeof module !== 'undefined' && module.exports) { module.exports = api; return; }
  root.StromSort = api;
})(typeof window !== 'undefined' ? window : this);
