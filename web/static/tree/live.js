/*
 * live.js: the tree inside the app. Runs in the tree's own frame, before tree.js.
 * It asks the engine for the real files (GET /api/tree/data), hands them to the tree in the shape the tree expects,
 * and keeps what the tree learns in the app's data folder (POST /api/tree/learned, keyed by path): opens and their
 * times, favorites, files opened together, links marked as wrong, forgotten histories, and the map that keeps every
 * branch where it is. Nothing here talks to anything but Strom's own engine. The tree does not change files: it
 * opens them and shows them in Folders, nothing else.
 */
(function () {
  'use strict';
  var host = null; try { host = window.parent && window.parent !== window && window.parent.strom ? window.parent : null; } catch (e) { host = null; }
  var SD = window.StromData;
  function $(id) { return document.getElementById(id); }
  function message(text) {
    var m = document.createElement('div'); m.setAttribute('role', 'status'); m.className = 'live-note';
    m.textContent = text; ($('stage') || document.body).appendChild(m); return m;
  }
  if (!host) { message('The tree shows your files when it is opened from Strom: View > Tree.'); return; }
  var api = host.strom.api, files = [], saveTimer = 0, last = null, slots = {};
  var KEYS = ['uses', 'fav', 'times', 'wiped'], PAIRS = ['links', 'unlink'];
  var rest = {};      // what was learned about files the tree does not show right now: kept as it is
  KEYS.concat(PAIRS).forEach(function (k) { rest[k] = {}; });
  var wait = message('Looking at your files…');
  // While there is no tree (nothing chosen, too few files, an error) the page still has to let you leave: the Folders
  // button of the view switch and Esc go back, and the tree's own controls, which would do nothing, are hidden.
  function bare() {
    document.body.classList.add('no-tree');
    var sw = $('viewswitch');
    if (sw) sw.addEventListener('click', function (e) { var b = e.target.closest('button'); if (b && b.dataset.view === 'folders') host.stromTree.close(); });
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && !e.defaultPrevented) host.stromTree.close(); });
  }

  function toIds(learned) {       // what the engine kept (by path) in the tree's own terms (by number)
    var idOf = {}, out = {};
    files.forEach(function (f) { idOf[f.full] = f.id; });
    learned = learned || {};
    KEYS.forEach(function (k) {
      out[k] = {};
      Object.keys(learned[k] || {}).forEach(function (p) { if (p in idOf) out[k][idOf[p]] = learned[k][p]; else rest[k][p] = learned[k][p]; });
    });
    PAIRS.forEach(function (k) {
      out[k] = {};
      Object.keys(learned[k] || {}).forEach(function (key) {
        var ab = key.split('\n'), a = idOf[ab[0]], b = idOf[ab[1]];
        if (a != null && b != null) out[k][Math.min(a, b) + '-' + Math.max(a, b)] = learned[k][key]; else rest[k][key] = learned[k][key];
      });
    });
    return out;
  }
  function toPaths(learned) {
    var out = {};
    KEYS.forEach(function (k) {
      out[k] = {}; var p;
      for (p in rest[k]) out[k][p] = rest[k][p];
      Object.keys(learned[k] || {}).forEach(function (id) { if (files[+id]) out[k][files[+id].full] = learned[k][id]; });
    });
    PAIRS.forEach(function (k) {
      out[k] = {}; var p;
      for (p in rest[k]) out[k][p] = rest[k][p];
      Object.keys(learned[k] || {}).forEach(function (key) {
        var ab = key.split('-'), a = files[+ab[0]], b = files[+ab[1]];
        if (a && b) out[k][[a.full, b.full].sort().join('\n')] = learned[k][key];
      });
    });
    return out;
  }
  function note(text) { if (window.StromTree && window.StromTree.toast) window.StromTree.toast(text); else host.strom.toast(text, 'error'); }
  function send() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(function () {
      var body = last ? toPaths(last) : toPaths({}); body.slots = slots;
      api('POST', '/api/tree/learned', body).catch(function () { note('The tree could not keep what it learned.'); });
    }, 400);
  }
  var loaded = '{}', loadedSlots = '{}';
  window.StromLive = {
    load: function () { return loaded; },
    save: function (learned) {
      // "Forget what I did here" forgets everything the tree learned, also about files it does not show right now
      // (the map of where the branches are is not something you did: it stays)
      var none = KEYS.concat(PAIRS).every(function (k) { return !Object.keys(learned[k] || {}).length; });
      if (none) KEYS.concat(PAIRS).forEach(function (k) { rest[k] = {}; });
      last = learned; send();
    },
    loadSlots: function () { return loadedSlots; },
    saveSlots: function (s) { slots = s || {}; send(); },
    open: function (f) { api('POST', '/api/open', { path: f.full }).catch(function (e) { note('Could not open ' + SD.fullName(f) + ': ' + (e && e.message || e)); }); },
    showInFolder: function (f) { host.stromTree.close(); host.strom.reveal(f.full); },
    toFolders: function () { host.stromTree.close(); },
    pilot: pilot
  };

  api('GET', '/api/tree/data').then(function (d) {
    wait.remove();
    if (d && d.choose) {      // no folder has been chosen yet: nothing was read. Offer the choice right here.
      bare();
      var m = message('Strom reads no folder until you choose. Choose the folders for Tree and Net.');
      var b = document.createElement('button'); b.type = 'button'; b.id = 'live-choose'; b.className = 'jn-btn primary live-choose'; b.textContent = 'Choose Folders…';
      b.addEventListener('click', function () { host.stromPick.open(); });      // after a choice the window opens the tree again
      m.appendChild(document.createElement('br')); m.appendChild(b); b.focus();
      return;
    }
    if (!d || !d.files || d.files.length < 3 || !d.topics || !d.topics.length) { bare(); message('There are too few files in the folders you chose to grow a tree. Choose more folders in Settings › Intelligence › Index.'); return; }
    files = d.files;
    files.forEach(function (f) { f.branch = d.topics[f.topic] ? d.topics[f.topic].name : ''; });      // a branch is a folder: the engine names it
    // a branch never mixes locations (DESIGN §19.21): the engine marks the branches whose files are in a cloud or on a share
    SD.BRANCH_LOC = {}; d.topics.forEach(function (t) { if (t && t.location && (t.location.kind === 'cloud' || t.location.kind === 'network')) SD.BRANCH_LOC[t.name] = t.location; });
    SD.PLACES.length = 0; d.places.forEach(function (p) { SD.PLACES.push(p); });
    var learned = d.learned || {};
    slots = learned.slots && typeof learned.slots === 'object' ? learned.slots : {};
    loadedSlots = JSON.stringify(slots);
    last = toIds(learned); loaded = JSON.stringify(last);
    SD.generate = function () { return { today: d.today, topics: d.topics, files: files }; };
    var s = document.createElement('script'); s.src = 'tree.js';
    s.onload = function () {
      if (d.partial || d.total > files.length) note('The tree shows the ' + files.length.toLocaleString('en-US') + ' most recently changed of ' + d.total.toLocaleString('en-US') + (d.partial ? ' or more' : '') + ' files.');
      if (window.__STROM_TEST === true) { var t = document.createElement('script'); t.src = 'selftest.js'; document.body.appendChild(t); }
    };
    s.onerror = function () { message('The tree could not start.'); };
    document.body.appendChild(s);
  }).catch(function (e) { wait.remove(); bare(); message('The tree could not read your files: ' + (e && e.message || e)); });

  // Save as Smart Folder (DESIGN §22.4): what the tree is narrowed to (the branch in front, the typed words) becomes a
  // Smart Folder in Folders. The button shows only while the tree is narrowed; the window asks for the name.
  function narrowState() {
    var T = window.StromTree; if (!T || !T.S) return null;
    return { by: T.S.by, branch: T.S.focus ? T.S.focus.name : '', words: T.S.query || '' };
  }
  function updateSave() {
    var b = $('save-smart'); if (!b) return;
    var st = narrowState();
    b.hidden = !(host.StromOrganize && st && (st.branch || st.words.trim()));
  }
  var saveTimer2 = 0;
  function laterSave() { clearTimeout(saveTimer2); saveTimer2 = setTimeout(updateSave, 60); }
  ['input', 'click', 'keyup', 'pointerup'].forEach(function (t) { document.addEventListener(t, laterSave, true); });
  document.addEventListener('click', function (e) {
    if (!e.target.closest || !e.target.closest('#save-smart')) return;
    var st = narrowState(); if (st && host.StromOrganize) host.StromOrganize.saveTree(st);
  });

  // ⌥⌘T closes the tree from inside its frame too (the menu item does the same in the app)
  document.addEventListener('keydown', function (e) {
    if (e.metaKey && e.altKey && !e.shiftKey && !e.ctrlKey && e.code === 'KeyT') { e.preventDefault(); host.stromTree.close(); }
  });

  // ---- Pilot (only in a build made with STROM_EXPERIMENTAL=1): hands steer the tree ------------------------------------
  var cur = null;
  function wheel(dx, dy, zoom) {
    var c = $('tree'); if (!c) return; var r = c.getBoundingClientRect();
    c.dispatchEvent(new WheelEvent('wheel', { clientX: cur ? cur[0] : r.left + r.width / 2, clientY: cur ? cur[1] : r.top + r.height / 2, deltaX: dx, deltaY: dy, ctrlKey: !!zoom, cancelable: true, bubbles: true }));
  }
  function clickAt(x, y) {
    var T = window.StromTree, c = $('tree'), el = document.elementFromPoint(x, y); if (!el) return;
    if (T && el === c) { var r = c.getBoundingClientRect(), id = T.leafAt(x - r.left, y - r.top); if (id != null) { T.hold(id); return; } }
    ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'].forEach(function (t) {
      el.dispatchEvent(new (t.indexOf('pointer') === 0 && window.PointerEvent ? PointerEvent : MouseEvent)(t, { bubbles: true, cancelable: true, view: window, clientX: x, clientY: y, pointerId: 1, isPrimary: true }));
    });
  }
  // e: an event of the recognizer, with x and y already in this frame's pixels
  function pilot(e) {
    var T = window.StromTree; if (!T) return;
    if (e.x != null) { cur = [e.x, e.y]; var c = $('tree'); if (c && e.type === 'point' && window.PointerEvent) c.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: e.x, clientY: e.y, view: window, pointerType: 'mouse', pointerId: 1, isPrimary: true })); }
    if (e.type === 'gone') cur = null;
    else if (e.type === 'tap') clickAt(e.x, e.y);
    else if (e.type === 'move') wheel(-e.dx * innerWidth * 1.4, -e.dy * innerHeight * 1.4, false);
    else if (e.type === 'zoom') wheel(0, -Math.log(e.f) * 160, true);
    else if (e.type === 'pull') { if (cur) clickAt(cur[0], cur[1]); if (T.held() != null) $('pane-open').click(); }
    else if (e.type === 'push') { if (T.held() != null) T.hold(null); else T.front(); }
  }
})();
