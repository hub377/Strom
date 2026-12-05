/*
 * treedata.js: sample data for the tree (the same generator as spacedata.js, but topics begin at different times).
 * No DOM. Browser: window.StromData. Node: module.exports. Today is fixed at 2026-11-27.
 *
 * Every file also has a history, because the tree learns from use like a brain:
 *   uses    the moments it was opened, the latest first
 *   fav     kept as a favorite
 *   labels  what it was marked as (in the app: Finder tags)
 *   people  who it came from (in the app: authors, senders)
 * mostUsed() and favorites() rank files for today, this week or all time; matches() says whether a file contains the
 * typed parts in its name or in the name of anything it belongs to.
 */
(function (root) {
  'use strict';

  var TODAY = Date.UTC(2026, 10, 27, 12, 0, 0), DAY = 86400000;
  var PITCH = 264, BIN_Z0 = 96, STEP = 84, GATE = 44, FLOOR_H = 600;

  var KINDS = [
    { id: 'doc', label: 'Documents', exts: ['docx', 'docx', 'md', 'txt'] },
    { id: 'sheet', label: 'Sheets', exts: ['xlsx', 'xlsx', 'csv'] },
    { id: 'pdf', label: 'PDFs', exts: ['pdf'] },
    { id: 'deck', label: 'Slides', exts: ['pptx'] },
    { id: 'other', label: 'Other', exts: ['zip', 'json', 'xml', 'log', 'png'] }
  ];
  var KIND = {}; KINDS.forEach(function (k) { KIND[k.id] = k; });
  var SORTS = [
    { id: 'newest', label: 'time' }, { id: 'relevance', label: 'best match' },
    { id: 'largest', label: 'largest' }, { id: 'name', label: 'name' }
  ];
  // Floors, bottom to top: places on this Mac first, cloud places above them.
  var PLACES = [
    { id: 'projects', name: 'Projects', cloud: false, root: '~/Projects/Migration' },
    { id: 'documents', name: 'Documents', cloud: false, root: '~/Documents/Payroll' },
    { id: 'onedrive', name: 'OneDrive', cloud: true, root: 'OneDrive/Migration' },
    { id: 'sharepoint', name: 'SharePoint', cloud: true, root: 'SharePoint/Payroll project' }
  ];
  // How strongly each topic leans toward each place, so the floors differ.
  // Months before today at which each topic began: workshops first, training last.
  var SINCE = [15, 6, 17, 13, 18, 8, 11, 4, 16];
  var LEAN = [[6, 1, 2, 1], [2, 1, 2, 5], [1, 6, 1, 2], [7, 1, 1, 1], [1, 1, 6, 2], [5, 1, 3, 1], [6, 2, 1, 1], [1, 2, 2, 5], [1, 1, 2, 6]];

  var LABELS = ['To review', 'Final', 'Draft', 'For audit', 'Urgent', 'Template', 'Customer'];
  var PEOPLE = ['Person A', 'Person B', 'Person C', 'Person D', 'Person E', 'Person F'];
  // The two people each topic mostly comes from.
  var FROM = [[0, 1], [2, 3], [4, 0], [1, 5], [2, 4], [3, 5], [1, 0], [4, 2], [5, 3]];
  var RANGES = [{ id: 'today', label: 'Today' }, { id: 'week', label: 'This week' }, { id: 'all', label: 'All time' }];
  // What a branch can stand for.
  // Experimental parts (groupings that are worked out from the files, not read from the disk: topics, people) are OFF.
  // Without them Strom works with what the Finder has too: folders, tags, kinds. A page (or a test) switches them on by
  // setting window.STROM_EXPERIMENTAL = true before the scripts load; there is no switch in the window.
  var EXPERIMENTAL = !!(root && root.STROM_EXPERIMENTAL === true);
  var CATS = [{ id: 'folder', label: 'Folders', one: 'folder', many: 'folders' }, { id: 'label', label: 'Tags', one: 'tag', many: 'tags' }, { id: 'kind', label: 'Kinds', one: 'kind', many: 'kinds' }];
  if (EXPERIMENTAL) CATS = [{ id: 'topic', label: 'Topics', one: 'topic', many: 'topics' }, CATS[1], { id: 'people', label: 'People', one: 'person', many: 'people' }, CATS[2], CATS[0]];
  var QUALIFIERS = ['draft', 'final', 'v2', 'review', 'summary', 'overview', 'notes', 'archive', 'copy', 'open points'];
  var TOPICS = [
    { name: 'Wage type mapping', n: 14, base: 0.82, folder: '03 Mapping', w: [2, 6, 1, 0, 1],
      stems: ['Mapping table', 'Mapping decisions', 'Open wage types', 'Wage type groups', 'Valuation rules', 'Rounding cases', 'Bonus codes', 'Overtime codes', 'Deduction list', 'Allowance list'] },
    { name: 'Cutover planning', n: 12, base: 0.7, folder: '07 Cutover', w: [4, 3, 1, 3, 0],
      stems: ['Cutover plan', 'Freeze calendar', 'Go-live checklist', 'Rollback steps', 'Weekend schedule', 'Contact list', 'Readiness review', 'Dependency list', 'Runbook'] },
    { name: 'Legal changes', n: 9, base: 0.6, folder: '05 Legal', w: [3, 0, 7, 0, 0],
      stems: ['Rule change 2026', 'Tax table update', 'Reporting duties', 'Contribution rates', 'Deadline overview', 'Retention rules', 'Form changes', 'Authority letter'] },
    { name: 'Interfaces', n: 13, base: 0.55, folder: '04 Interfaces', w: [2, 4, 1, 0, 5],
      stems: ['Interface list', 'Field mapping', 'Bank file format', 'Posting layout', 'Export layout', 'Error codes', 'Schedule of jobs', 'Test file', 'Sample payload'] },
    { name: 'Workshop notes', n: 11, base: 0.45, folder: '02 Workshops', w: [7, 0, 1, 3, 0],
      stems: ['Workshop 1 minutes', 'Workshop 2 minutes', 'Workshop 3 minutes', 'Decision log', 'Action list', 'Open questions', 'Agenda', 'Attendance'] },
    { name: 'Test cases', n: 17, base: 0.5, folder: '06 Testing', w: [2, 8, 1, 0, 2],
      stems: ['Test plan', 'Test results', 'Defect list', 'Payroll comparison', 'Net pay check', 'Retro cases', 'Edge cases', 'Sign-off sheet', 'Regression set', 'Test data'] },
    { name: 'Data migration', n: 20, base: 0.62, folder: '01 Data', w: [2, 8, 0, 0, 8],
      stems: ['Load sheet', 'Cleansing rules', 'Employee extract', 'Position extract', 'Cost centre list', 'Load log', 'Reconciliation', 'Field checklist', 'Mapping of codes', 'Duplicate report', 'Template'] },
    { name: 'Training material', n: 8, base: 0.38, folder: '08 Training', w: [3, 0, 2, 5, 0],
      stems: ['Course outline', 'User guide', 'Quick reference', 'Slides for managers', 'Practice case', 'Exercise book', 'Handout'] },
    { name: 'Status reports', n: 6, base: 0.34, folder: '09 Status', w: [2, 0, 3, 4, 0],
      stems: ['Status report', 'Risk list', 'Budget view', 'Progress summary', 'Steering update'] }
  ];

  function rng(seed) {
    var a = seed >>> 0;
    return function () {
      a = (a + 0x6D2B79F5) >>> 0;
      var t = a;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function generate(seed) {
    var r = rng(seed == null ? 7 : seed), rp = rng((seed == null ? 7 : seed) + 1000), ru = rng((seed == null ? 7 : seed) + 2000), files = [], id = 0;
    TOPICS.forEach(function (T, ti) {
      var used = {}, total = T.w.reduce(function (a, b) { return a + b; }, 0);
      for (var i = 0; i < T.n; i++) {
        var u = r() * total, ki = 0;
        while (u >= T.w[ki]) { u -= T.w[ki]; ki++; }
        var kind = KINDS[ki], ext = kind.exts[Math.floor(r() * kind.exts.length)];
        var name, tries = 0;
        do {
          name = T.stems[Math.floor(r() * T.stems.length)];
          if (tries > 2 || r() < 0.55) name += ' ' + QUALIFIERS[Math.floor(r() * QUALIFIERS.length)];
          tries++;
        } while (used[name + '.' + ext] && tries < 40);
        if (used[name + '.' + ext]) name += ' ' + (i + 2);
        used[name + '.' + ext] = 1;
        var lo, hi;
        if (kind.id === 'doc') { lo = 12e3; hi = 9e5; }
        else if (kind.id === 'sheet') { lo = 3e4; hi = 14e6; }
        else if (kind.id === 'pdf') { lo = 15e4; hi = 12e6; }
        else if (kind.id === 'deck') { lo = 9e5; hi = 26e6; }
        else { lo = 2e3; hi = 3e7; }
        var size = Math.round(lo * Math.pow(hi / lo, Math.pow(r(), 1.2)));
        var days = Math.floor(SINCE[ti] * 30.4 * Math.pow(r(), 1.5));
        var changed = TODAY - days * DAY - Math.floor(r() * 8 * 3600000) - Math.floor(r() * 3600000);
        var rel = Math.min(0.99, Math.max(0.04, T.base + (r() - 0.5) * 0.55));
        var folder = r() < 0.12 ? '10 Archive' : T.folder;
        var lean = LEAN[ti], up = rp() * (lean[0] + lean[1] + lean[2] + lean[3]), pi = 0;
        while (up >= lean[pi]) { up -= lean[pi]; pi++; }
        // its history: a few files are used again and again, some now and then, most never
        var labels = [], low = name.toLowerCase();
        if (low.indexOf('final') >= 0) labels.push('Final');
        if (low.indexOf('draft') >= 0) labels.push('Draft');
        if (low.indexOf('review') >= 0 || low.indexOf('open points') >= 0) labels.push('To review');
        if (low.indexOf('template') === 0) labels.push('Template');
        if (ru() < 0.3) { var extra = LABELS[3 + Math.floor(ru() * 4)]; if (labels.indexOf(extra) < 0) labels.push(extra); }
        var people = [ru() < 0.85 ? PEOPLE[FROM[ti][ru() < 0.7 ? 0 : 1]] : PEOPLE[Math.floor(ru() * PEOPLE.length)]];
        if (ru() < 0.3) { var other = PEOPLE[Math.floor(ru() * PEOPLE.length)]; if (people.indexOf(other) < 0) people.push(other); }
        var heat = ru(), nu = heat > 0.88 ? 14 + Math.floor(ru() * 34) : (heat > 0.62 ? 1 + Math.floor(ru() * 6) : 0), uses = [];
        for (var ui = 0; ui < nu; ui++) uses.push(TODAY - Math.floor(Math.pow(ru(), nu > 10 ? 2.4 : 1.4) * Math.min(days + 1, 200)) * DAY - Math.floor(ru() * 6 * 3600000));
        uses.sort(function (a, b) { return b - a; });
        var fav = heat > 0.94 || ru() < 0.02;
        files.push({
          id: id++, name: name, ext: ext, kind: kind.id, size: size, changed: changed,
          rel: Math.round(rel * 100) / 100, topic: ti, place: pi,
          path: PLACES[pi].root + '/' + folder, labels: labels, people: people, uses: uses, fav: fav
        });
      }
    });
    // sittings: a few sets of files are opened together again and again
    var rs = rng((seed == null ? 7 : seed) + 3000);
    for (var si = 0; si < 14; si++) {
      var a0 = files[Math.floor(rs() * files.length)], set = [a0], want = 1 + Math.floor(rs() * 3);
      for (var m = 0; m < want; m++) {
        var same = rs() < 0.7, pool = files.filter(function (f) { return set.indexOf(f) < 0 && (!same || f.topic === a0.topic); });
        if (pool.length) set.push(pool[Math.floor(rs() * pool.length)]);
      }
      var times = 2 + Math.floor(rs() * 7);
      for (var k = 0; k < times; k++) {
        var t = TODAY - Math.floor(Math.pow(rs(), 2) * 120) * DAY - Math.floor(rs() * 5 * 3600000);
        set.forEach(function (f) { f.uses.push(t - Math.floor(rs() * 10 * 60000)); });
      }
    }
    files.forEach(function (f) { f.uses.sort(function (a, b) { return b - a; }); });
    return { today: TODAY, topics: TOPICS.map(function (t, i) { return { id: i, name: t.name }; }), files: files };
  }

  function fmtSize(b) {
    if (b < 1e3) return b + ' B';
    if (b < 1e6) return Math.round(b / 1e3) + ' KB';
    if (b < 1e9) return (Math.round(b / 1e5) / 10).toFixed(1) + ' MB';
    return (Math.round(b / 1e8) / 10).toFixed(1) + ' GB';
  }
  function p2(n) { return n < 10 ? '0' + n : '' + n; }
  function fmtDate(ms) {
    var d = new Date(ms);
    return d.getUTCFullYear() + '-' + p2(d.getUTCMonth() + 1) + '-' + p2(d.getUTCDate()) + ' ' + p2(d.getUTCHours()) + ':' + p2(d.getUTCMinutes());
  }
  function fullName(f) { return f.name + '.' + f.ext; }

  var MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

  function sortFiles(files, sortId) {
    var a = files.slice();
    var cmp = {
      relevance: function (x, y) { return y.rel - x.rel || x.id - y.id; },
      newest: function (x, y) { return y.changed - x.changed || x.id - y.id; },
      largest: function (x, y) { return y.size - x.size || x.id - y.id; },
      name: function (x, y) { return fullName(x).toLowerCase() < fullName(y).toLowerCase() ? -1 : (fullName(x).toLowerCase() > fullName(y).toLowerCase() ? 1 : x.id - y.id); }
    }[sortId];
    return a.sort(cmp);
  }

  function sectionLabel(f, sortId, today) {
    today = today || TODAY;
    if (sortId === 'relevance') return f.rel >= 0.75 ? 'Strong match' : (f.rel >= 0.5 ? 'Good match' : 'Weak match');
    if (sortId === 'largest') return f.size > 10e6 ? 'Over 10 MB' : (f.size >= 1e6 ? '1 to 10 MB' : 'Under 1 MB');
    if (sortId === 'name') {
      var c = fullName(f).charAt(0).toUpperCase();
      return c <= 'F' ? 'A to F' : (c <= 'L' ? 'G to L' : (c <= 'R' ? 'M to R' : 'S to Z'));
    }
    var age = (today - f.changed) / DAY, d = new Date(f.changed), t = new Date(today);
    if (age <= 7) return 'This week';
    if (d.getUTCFullYear() === t.getUTCFullYear() && d.getUTCMonth() === t.getUTCMonth()) return 'Earlier this month';
    var months = (t.getUTCFullYear() - d.getUTCFullYear()) * 12 + t.getUTCMonth() - d.getUTCMonth();
    if (months <= 12) return MONTHS[d.getUTCMonth()] + ' ' + d.getUTCFullYear();
    return '' + d.getUTCFullYear();
  }

  // Files whose name or group lacks any typed word leave.
  function narrow(files, query, groupOf) {
    var words = String(query || '').toLowerCase().split(/\s+/).filter(Boolean);
    if (!words.length) return files;
    return files.filter(function (f) {
      var hay = (fullName(f) + ' ' + groupOf(f)).toLowerCase();
      return words.every(function (w) { return hay.indexOf(w) >= 0; });
    });
  }

  // ---- use ---------------------------------------------------------------------------------------------------------
  function since(range, today) { return range === 'today' ? today - (today % DAY) : (range === 'week' ? today - 7 * DAY : -Infinity); }
  function usesIn(f, range, today) {
    var s0 = since(range, today), n = 0;
    while (n < f.uses.length && f.uses[n] >= s0) n++;
    return n;
  }
  // Fading: a use counts half after HALF days. How alive a file's way is, within a range.
  var HALF = 28, SITTING = 30 * 60000;
  function strength(f, range, today) {
    var s0 = since(range, today), s = 0;
    for (var i = 0; i < f.uses.length && f.uses[i] >= s0; i++) s += Math.pow(0.5, (today - f.uses[i]) / DAY / HALF);
    return s;
  }
  // Wired together: files opened in the same sitting (no gap over 30 minutes) at least twice.
  // Returns [{ a, b, n, w, last }] with a < b, the strongest first; w fades like use does.
  function links(files, today) {
    var ev = [], map = {}, out = [];
    files.forEach(function (f) { f.uses.forEach(function (t) { ev.push([t, f.id]); }); });
    ev.sort(function (x, y) { return x[0] - y[0]; });
    for (var i = 0; i < ev.length;) {
      var j = i + 1, ids = [ev[i][1]];
      while (j < ev.length && ev[j][0] - ev[j - 1][0] <= SITTING) { if (ids.indexOf(ev[j][1]) < 0) ids.push(ev[j][1]); j++; }
      if (ids.length > 1 && ids.length <= 6) {
        var w = Math.pow(0.5, (today - ev[j - 1][0]) / DAY / HALF);
        for (var x = 0; x < ids.length; x++) for (var y = x + 1; y < ids.length; y++) {
          var a = Math.min(ids[x], ids[y]), b = Math.max(ids[x], ids[y]), key = a + '-' + b, L = map[key] || (map[key] = { a: a, b: b, n: 0, w: 0, last: 0 });
          L.n++; L.w += w; L.last = ev[j - 1][0];
        }
      }
      i = j;
    }
    Object.keys(map).forEach(function (k) { if (map[k].n >= 2) out.push(map[k]); });
    return out.sort(function (p, q) { return q.w - p.w || p.a - q.a || p.b - q.b; });
  }
  function byUse(a, b) { return b.n - a.n || (b.f.uses[0] || 0) - (a.f.uses[0] || 0) || a.f.id - b.f.id; }
  // The files you worked with most in a range, the most used first; a tie goes to the one used last.
  function mostUsed(files, range, today, limit) {
    var out = [];
    files.forEach(function (f) { var n = usesIn(f, range, today); if (n > 0) out.push({ f: f, n: n }); });
    out.sort(byUse);
    return limit ? out.slice(0, limit) : out;
  }
  // The favorites you used in a range, the most used first. All time: every favorite, used or not.
  function favorites(files, range, today) {
    var out = [];
    files.forEach(function (f) { if (!f.fav) return; var n = usesIn(f, range, today); if (n > 0 || range === 'all') out.push({ f: f, n: n }); });
    return out.sort(byUse);
  }
  // ---- meaning -----------------------------------------------------------------------------------------------------
  // The name of the branch a file hangs on when the tree branches by a category.
  // the first folder below the place the file lives in (Documents › 03 Mapping › 2025 → "03 Mapping"); a file lying
  // directly in the place belongs to the place's own branch
  function topFolder(f) {
    var rp = PLACES[f.place].root, p = f.path || '', i = p.indexOf(rp) === 0 ? rp.length : 0;
    while (p.charAt(i) === '/') i++;
    var j = p.indexOf('/', i), seg = j < 0 ? p.slice(i) : p.slice(i, j);
    return seg || PLACES[f.place].name;
  }
  function keyOf(f, cat, data) {
    if (cat === 'label') return f.labels.length ? f.labels[0] : 'No tag';
    if (cat === 'people') return f.people[0];
    if (cat === 'kind') return KIND[f.kind].label;
    if (cat === 'folder') return f.branch || topFolder(f);      // in the app the engine names the branch (the busiest top folders, then "Other folders")
    return data.topics[f.topic].name;
  }
  function fold(text) { return String(text || '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, ''); }
  function words(query) { return fold(query).split(/\s+/).filter(Boolean); }
  // A file matches when every typed part is in its name or in the name of something it belongs to.
  function hay(f, data) {
    return f._hay || (f._hay = fold(fullName(f) + ' ' + (EXPERIMENTAL ? data.topics[f.topic].name + ' ' + f.people.join(' ') : (f.path || '').split('/').slice(1).join(' ')) + ' ' + f.labels.join(' ') + ' ' + PLACES[f.place].name + ' ' + KIND[f.kind].label));
  }
  function matches(f, ws, data) {
    var h = hay(f, data);
    for (var i = 0; i < ws.length; i++) if (h.indexOf(ws[i]) < 0) return false;
    return true;
  }

  function laneSlotX(i) { return i === 0 ? 0 : (i % 2 ? Math.ceil(i / 2) * PITCH : -(i / 2) * PITCH); }

  function monthYear(ms) { var d = new Date(ms); return MONTHS[d.getUTCMonth()] + ' ' + d.getUTCFullYear(); }

  /*
   * view = { scope: [], aside: [laneKey], hidden: [kindId], query: '', sort: 'newest' }
   * scope [] splits by topic; [topic] by kind; [topic, kind] is one lane. Lanes are the same on every floor.
   * Depth is cut into bins shared by every lane on every floor: a bin is as deep as its fullest cell (one lane on
   * one floor), so the same moment is at the same depth everywhere.
   * Returns { lanes: [{ key, name, x, count, counts: [per floor], items: [{ type: 'card', key, file, z, floor }], zEnd, rel }],
   *   bins: [{ label, z, z1, rows }], floors: [{ id, name, cloud, count, strong }], tray, minX, maxX, zDeep, total, range }.
   */
  function buildLayout(data, view) {
    var sc = view.scope || [], hidden = view.hidden || [], aside = view.aside || [], sortId = view.sort || 'newest';
    var pool = data.files.filter(function (f) {
      return (sc.length < 1 || f.topic === sc[0]) && (sc.length < 2 || f.kind === sc[1]) && hidden.indexOf(f.kind) < 0;
    });
    var groups = {}, order = [];
    pool.forEach(function (f) {
      var key = sc.length === 0 ? 't' + f.topic : 'k' + f.topic + ':' + f.kind;
      var name = sc.length === 0 ? data.topics[f.topic].name : KIND[f.kind].label;
      if (!groups[key]) { groups[key] = { key: key, name: name, files: [], sum: 0, topic: f.topic, kind: f.kind }; order.push(key); }
      groups[key].files.push(f); groups[key].sum += f.rel;
    });
    var list = order.map(function (k) { return groups[k]; });
    list.forEach(function (g) { g.rel = g.sum / g.files.length; });
    list.sort(function (a, b) { return b.rel - a.rel || (a.name < b.name ? -1 : 1); });
    var tray = [], shown = [], all = [];
    list.forEach(function (g) {
      if (aside.indexOf(g.key) >= 0) { tray.push({ key: g.key, name: g.name }); return; }
      var fs = narrow(g.files, view.query, function (f) { return data.topics[f.topic].name + ' ' + KIND[f.kind].label; });
      if (fs.length) { g.shownFiles = sortFiles(fs, sortId); shown.push(g); all = all.concat(fs); }
    });
    // bins in the order of depth
    var P = PLACES.length, binOf = {}, bins = [];
    sortFiles(all, sortId).forEach(function (f) {
      var lab = sectionLabel(f, sortId, data.today);
      if (!(lab in binOf)) { binOf[lab] = bins.length; bins.push({ label: lab, rows: 0, z: 0, z1: 0 }); }
    });
    var cells = shown.map(function (g) {
      var c = {};
      g.shownFiles.forEach(function (f) {
        var k = binOf[sectionLabel(f, sortId, data.today)] * P + f.place;
        (c[k] || (c[k] = [])).push(f);
        if (c[k].length > bins[(k - f.place) / P].rows) bins[(k - f.place) / P].rows = c[k].length;
      });
      return c;
    });
    var z = BIN_Z0;
    bins.forEach(function (b) { b.z = z; z += GATE + b.rows * STEP; b.z1 = z; });
    var Z = bins.length ? z : BIN_Z0;
    var floors = PLACES.map(function (p) { return { id: p.id, name: p.name, cloud: p.cloud, count: 0, strong: 0 }; });
    var lanes = [], minX = 0, maxX = 0, total = 0;
    shown.forEach(function (g, i) {
      var x = laneSlotX(i), items = [], counts = PLACES.map(function () { return 0; }), c = cells[i];
      Object.keys(c).forEach(function (k) {
        var bi = Math.floor(k / P), pl = k % P;
        c[k].forEach(function (f, j) {
          items.push({ type: 'card', key: 'f' + f.id, file: f, z: bins[bi].z + GATE + j * STEP, floor: pl });
          counts[pl]++; floors[pl].count++; if (f.rel >= 0.75) floors[pl].strong++;
        });
      });
      items.sort(function (a, b) { return a.floor - b.floor || a.z - b.z; });
      minX = Math.min(minX, x); maxX = Math.max(maxX, x);
      total += g.shownFiles.length;
      lanes.push({ key: g.key, name: g.name, x: x, count: g.shownFiles.length, counts: counts, items: items, zEnd: Z + 60, rel: g.rel });
    });
    var range = '';
    if (all.length) {
      if (sortId === 'newest') {
        var lo = Infinity, hi = -Infinity;
        all.forEach(function (f) { if (f.changed < lo) lo = f.changed; if (f.changed > hi) hi = f.changed; });
        range = monthYear(lo) === monthYear(hi) ? monthYear(hi) : monthYear(lo) + ' to ' + monthYear(hi);
      } else range = sortId === 'relevance' ? 'Best match first' : (sortId === 'largest' ? 'Largest first' : 'Name, A to Z');
    }
    return { lanes: lanes, bins: bins, floors: floors, tray: tray, minX: minX, maxX: maxX, zDeep: Z, total: total, range: range };
  }

  var api = {
    TODAY: TODAY, KINDS: KINDS, KIND: KIND, SORTS: SORTS, PLACES: PLACES, PITCH: PITCH, BIN_Z0: BIN_Z0, STEP: STEP, GATE: GATE, FLOOR_H: FLOOR_H,
    generate: generate, fmtSize: fmtSize, fmtDate: fmtDate, fullName: fullName, sortFiles: sortFiles,
    sectionLabel: sectionLabel, narrow: narrow, buildLayout: buildLayout, laneSlotX: laneSlotX, rng: rng,
    DAY: DAY, LABELS: LABELS, PEOPLE: PEOPLE, RANGES: RANGES, CATS: CATS, usesIn: usesIn, strength: strength, links: links, HALF: HALF, mostUsed: mostUsed, favorites: favorites,
    keyOf: keyOf, topFolder: topFolder, EXPERIMENTAL: EXPERIMENTAL, fold: fold, words: words, matches: matches
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root && root.document) root.StromData = api;
})(typeof window !== 'undefined' ? window : globalThis);
