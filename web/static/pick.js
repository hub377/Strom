/*
 * pick.js: "Choose the folders Strom reads".
 *
 * Strom reads no folder on its own. Strom Mind (search by content, Related, proposals), Tree and Net work only inside
 * the folders the owner ticks here; everything else Strom merely shows when it is opened, as Finder does. The reading
 * happens on this Mac, without a model and without the network. The choice can be changed at any time; a folder that
 * is unticked is no longer read and what was read from it is forgotten.
 *
 *   stromPick.open()   -> Promise<true|false>   the sheet; true when the choice was saved
 *   stromPick.state()  -> Promise<{ pick, chosen, roots, home }>
 *
 * The sheet opens by itself once, on the first start, when nothing has been chosen yet (not in the test mode of the
 * smoke scripts, where three folders count as chosen). Later: Settings › Intelligence › Index › Choose…, or the
 * button the tree shows while no folder is chosen.
 */
(function () {
  'use strict';
  var box = null, pending = null;
  function h(tag, css, text) { var e = document.createElement(tag); if (css) e.style.cssText = css; if (text != null) e.textContent = text; return e; }
  function api(m, p, b) { return window.strom.api(m, p, b); }
  function tilde(p, home) { return home && (p === home || p.indexOf(home + '/') === 0) ? '~' + p.slice(home.length) : p; }
  function state() {
    return api('GET', '/api/mind/roots').then(function (r) {
      var s = (r && r.settings) || {};
      return { pick: !!(r && r.pick), chosen: !!s.chosen, roots: (s.roots || []).slice(), home: (r && r.home) || '' };
    });
  }
  function btn(label, primary) {
    var b = h('button', 'font:500 13px system-ui;padding:5px 14px;border:0;border-radius:6px;cursor:default;' +
      (primary ? 'color:var(--accent-fill-text,#fff);background:var(--accent-fill,#0071ED)' : 'color:inherit;background:var(--field,#fff);box-shadow:inset 0 0 0 1px var(--field-border,#DCDDE1)'), label);
    b.type = 'button'; return b;
  }

  function open() {
    if (pending) return pending;
    pending = state().then(function (st) {
      return api('GET', '/api/list?path=' + encodeURIComponent(st.home)).then(function (l) { return build(st, (l && l.entries) || []); }, function () { return build(st, []); });
    }).then(function (v) { pending = null; return v; }, function (e) { pending = null; window.strom.toast('Could not open the folder choice: ' + (e && e.message || e), 'error'); return false; });
    return pending;
  }

  function build(st, entries) {
    return new Promise(function (resolve) {
      var prevFocus = document.activeElement, rows = [], seen = {};
      box = h('div', 'position:fixed;inset:0;z-index:9500;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,.28)');
      box.id = 'strom-pick';
      var dlg = h('div', 'width:min(560px,calc(100vw - 32px));max-height:calc(100vh - 48px);display:flex;flex-direction:column;border-radius:12px;background:var(--content,#fff);color:var(--text,#1c1c1c);box-shadow:0 20px 60px rgba(0,0,0,.3),0 0 0 1px var(--sep,#E4E5E8);font:13px/1.45 system-ui');
      dlg.setAttribute('role', 'dialog'); dlg.setAttribute('aria-modal', 'true'); dlg.setAttribute('aria-labelledby', 'strom-pick-title');
      var head = h('div', 'padding:18px 20px 10px');
      var title = h('h2', 'margin:0 0 6px;font:600 15px system-ui', 'Choose the folders Strom reads'); title.id = 'strom-pick-title';
      head.appendChild(title);
      head.appendChild(h('p', 'margin:0;color:var(--text-2,#5E5F64)', 'Strom reads only the folders you tick: the names of the files and the text of documents. It does this on this Mac, with no language model and no network. Search by content, Related, Tree and Net work inside these folders. Everything else Strom only shows when you open it, as Finder does.'));
      var list = h('div', 'margin:6px 12px;padding:4px 0;overflow:auto;flex:1;min-height:120px;border-radius:8px;box-shadow:inset 0 0 0 1px var(--sep,#E4E5E8)');
      list.setAttribute('role', 'group'); list.setAttribute('aria-label', 'Folders');
      var count = h('span', 'color:var(--text-2,#5E5F64);margin-right:auto');

      function addRow(path, checked, note) {
        if (seen[path]) { if (checked) { seen[path].cb.checked = true; update(); } return seen[path]; }
        var id = 'strom-pick-' + rows.length;
        var row = h('label', 'display:flex;align-items:center;gap:10px;padding:6px 12px;cursor:default');
        row.htmlFor = id;
        var cb = h('input'); cb.type = 'checkbox'; cb.id = id; cb.checked = !!checked; cb.dataset.path = path;
        cb.addEventListener('change', update);
        var name = h('span', 'flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap', tilde(path, st.home)); name.title = path;
        row.appendChild(cb); row.appendChild(name);
        if (note) row.appendChild(h('span', 'flex:none;font-size:11px;color:var(--text-2,#5E5F64)', note));
        list.appendChild(row);
        var r = { path: path, cb: cb, row: row }; rows.push(r); seen[path] = r; return r;
      }
      function chosen() { return rows.filter(function (r) { return r.cb.checked; }).map(function (r) { return r.path; }); }
      function update() {
        var n = chosen().length;
        count.textContent = n === 0 ? 'No folder: Strom reads nothing' : n === 1 ? '1 folder' : n + ' folders';
        ok.textContent = n === 0 ? 'Read No Folders' : 'Read These Folders';
      }

      var addLine = h('div', 'display:flex;gap:8px;align-items:center;padding:6px 20px 0');
      var input = h('input', 'flex:1;min-width:0;font:13px system-ui;padding:5px 8px;border:0;border-radius:6px;color:inherit;background:var(--field,#fff);box-shadow:inset 0 0 0 1px var(--field-border,#DCDDE1)');
      input.type = 'text'; input.id = 'strom-pick-add'; input.placeholder = 'Another folder, for example ~/Projects/Client'; input.spellcheck = false; input.autocomplete = 'off';
      input.setAttribute('aria-label', 'Another folder');
      var addBtn = btn('Add'); addBtn.id = 'strom-pick-add-btn';
      function addTyped() {
        var v = input.value.trim(); if (!v) return;
        if (v === '~') v = st.home; else if (v.indexOf('~/') === 0) v = st.home + v.slice(1);
        v = v.length > 1 ? v.replace(/\/+$/, '') : v;
        if (v.charAt(0) !== '/') { window.strom.toast('Type the whole path of the folder, starting with / or ~', 'error'); return; }
        // only a folder that is there can be chosen
        addBtn.disabled = true;
        api('GET', '/api/list?path=' + encodeURIComponent(v)).then(function () {
          addBtn.disabled = false;
          var r = addRow(v, true); r.cb.checked = true; input.value = ''; update(); r.row.scrollIntoView({ block: 'nearest' });
        }, function () { addBtn.disabled = false; window.strom.toast('There is no folder ' + tilde(v, st.home), 'error'); input.focus(); input.select(); });
      }
      addBtn.addEventListener('click', addTyped);
      addLine.appendChild(input); addLine.appendChild(addBtn);

      var foot = h('div', 'display:flex;gap:8px;align-items:center;padding:14px 20px 16px');
      var cancel = btn('Cancel'); cancel.id = 'strom-pick-cancel';
      var ok = btn('Read These Folders', true); ok.id = 'strom-pick-ok';
      foot.appendChild(count); foot.appendChild(cancel); foot.appendChild(ok);
      var hint = h('p', 'margin:0;padding:8px 20px 0;font-size:12px;color:var(--text-2,#5E5F64)', 'Hidden files, apps and build folders are skipped. You can change this choice at any time in Settings › Intelligence › Index. A folder you untick is no longer read, and what Strom read from it is forgotten.');

      // the folders of the home folder; then what is chosen already but lies elsewhere; then where the window is now
      entries.filter(function (e) { return e.isDir && !e.hidden && !e.isPackage; })
        .sort(function (a, b) { return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }); })
        .forEach(function (e) { addRow(e.path, st.roots.indexOf(e.path) >= 0); });
      st.roots.forEach(function (p) { addRow(p, true); });
      var cur = ''; try { cur = window.strom.current() || ''; } catch (e) { cur = ''; }
      if (cur && cur !== st.home && cur.charAt(0) === '/' && cur.indexOf('!/') < 0 && !seen[cur]) addRow(cur, false, 'the folder you are in');
      if (!rows.length) list.appendChild(h('div', 'padding:14px;color:var(--text-2,#5E5F64)', 'No folders found in your home folder. Type a folder below.'));

      dlg.appendChild(head); dlg.appendChild(list); dlg.appendChild(addLine); dlg.appendChild(hint); dlg.appendChild(foot);
      box.appendChild(dlg); document.body.appendChild(box); update();

      function close(v) {
        document.removeEventListener('keydown', onKey, true);
        if (box) { box.remove(); box = null; }
        if (prevFocus && prevFocus.isConnected && prevFocus.focus) prevFocus.focus({ preventScroll: true });
        resolve(v);
      }
      function onKey(e) {
        if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(false); return; }
        if (e.key === 'Enter' && document.activeElement === input) { e.preventDefault(); e.stopPropagation(); addTyped(); return; }
        if (e.key === 'Enter' && document.activeElement !== input && document.activeElement !== cancel && document.activeElement !== addBtn) { e.preventDefault(); e.stopPropagation(); save(); return; }
        if (e.key === 'Tab') {      // the keyboard stays in the sheet
          var f = dlg.querySelectorAll('input, button'), first = f[0], last = f[f.length - 1];
          if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
          else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
        }
        e.stopPropagation();      // the window's own shortcuts wait while the sheet is open
      }
      function save() {
        var roots = chosen(); ok.disabled = true;
        api('POST', '/api/mind/roots', { roots: roots }).then(function () {
          try { localStorage.setItem('strom-pick-asked', '1'); } catch (e) { /* private window */ }
          window.strom.toast(roots.length === 0 ? 'Strom reads no folders now. What it had read is forgotten.'
            : 'Strom reads ' + (roots.length === 1 ? '1 folder' : roots.length + ' folders') + ' now. The first read can take a while.', 'info');
          var reopen = window.stromTree && window.stromTree.isOpen();
          close(true);
          if (reopen) { window.stromTree.close(); window.stromTree.open(); }      // the tree grows again from the new choice
          document.dispatchEvent(new CustomEvent('strom-folders-chosen', { detail: { roots: roots } }));
        }, function (e) { ok.disabled = false; window.strom.toast((e && e.message) || String(e), 'error'); });
      }
      document.addEventListener('keydown', onKey, true);
      box.addEventListener('mousedown', function (e) { if (e.target === box) close(false); });
      cancel.addEventListener('click', function () { try { localStorage.setItem('strom-pick-asked', '1'); } catch (e) { /* private window */ } close(false); });
      ok.addEventListener('click', save);
      (rows.length ? rows[0].cb : input).focus();
    });
  }

  window.stromPick = { open: open, state: state, isOpen: function () { return !!box; } };

  // the first start: nothing chosen yet, so ask once
  function first() {
    var asked = false; try { asked = localStorage.getItem('strom-pick-asked') === '1'; } catch (e) { asked = false; }
    if (asked) return;
    state().then(function (st) { if (st.pick && !st.chosen && !(window.strom.modalOpen && window.strom.modalOpen())) open(); }, function () { /* Strom Mind is not available: nothing to choose */ });
  }
  if (window.strom && window.strom.whenReady) window.strom.whenReady.then(function () { setTimeout(first, 400); });
})();
