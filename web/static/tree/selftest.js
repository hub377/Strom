/*
 * selftest.js: the tree tests itself on the files it shows. It is loaded only when the engine runs in test mode
 * (--test: a private home, nothing really opens), never in the app you use; see testflag.js and live.js.
 *
 *   StromSelfTest.run()  ->  { passed, failed, checks: [{ name, ok, detail }], text }     also kept in StromSelfTest.result
 *
 * It walks through Tree and Net, the search, the branch choices, the map that must not move, Related, Sessions, the
 * corrections and what must stay switched off, and puts back what it learned on the way.
 */
(function () {
  'use strict';
  var errors = [];
  window.addEventListener('error', function (e) { errors.push((e.message || 'error') + ' @ ' + (e.filename || '').split('/').pop() + ':' + e.lineno); });
  window.addEventListener('unhandledrejection', function (e) { errors.push('promise: ' + (e.reason && e.reason.message || e.reason)); });
  function sleep(ms) { return new Promise(function (r) { setTimeout(r, ms); }); }
  function $(id) { return document.getElementById(id); }

  async function run() {
    var checks = [], t0 = Date.now(), T = window.StromTree, TT = window.__tree, SD = window.StromData;
    function ck(name, ok, detail) { checks.push({ name: name, ok: !!ok, detail: detail == null ? '' : String(detail).slice(0, 200) }); return !!ok; }
    async function step(name, fn) { try { await fn(); } catch (e) { ck(name + ': stopped', false, e && e.message); } }
    if (!ck('the tree started with its test hooks (engine in test mode)', !!(T && TT && SD))) return finish();
    function settle() { T.rebuild(); TT.settle(); }
    function places() { var o = {}; TT.leaves.forEach(function (l) { o[l.f.full] = Math.round(l.P[0] * 10) + ',' + Math.round(l.P[1] * 10) + ',' + Math.round(l.P[2] * 10); }); return o; }
    function moved(a, b) { return Object.keys(a).filter(function (k) { return b[k] != null && b[k] !== a[k]; }).length; }
    settle();
    var p0 = places(), n0 = Object.keys(p0).length;

    await step('start', async function () {
      ck('the tree shows real files on branches', TT.leaves.length >= 3 && TT.topics.length >= 1, TT.leaves.length + ' files, ' + TT.topics.length + ' branches');
      ck('every file has its full path and a folder branch', TT.leaves.every(function (l) { return typeof l.f.full === 'string' && l.f.full.charAt(0) === '/' && l.f.branch === l.tp.name; }));
      var cats = Array.prototype.map.call(document.querySelectorAll('#by button'), function (b) { return b.dataset.cat; }).join(',');
      ck('branches are folders, tags and kinds (no topics, no people)', cats === 'folder,label,kind' && SD.EXPERIMENTAL === false, cats);
      var c = $('tree'); ck('the tree is drawn at window size', c && c.width > 200 && c.height > 200, c ? c.width + '×' + c.height : '');
      var a = performance.now(); TT.drawNow(); var ms = performance.now() - a; ck('one frame takes under 100 ms', ms < 100, Math.round(ms) + ' ms');
      ck('no Ask and no sample Folders in the tree page', !window.StromClassic && (!$('ask-btn') || getComputedStyle($('ask-btn')).display === 'none'));
    });

    await step('map', async function () {
      TT.branchBy('kind'); settle(); TT.branchBy('label'); settle(); TT.branchBy('folder'); settle();
      ck('Kinds, Tags and back to Folders: every file where it was', moved(p0, places()) === 0, moved(p0, places()) + ' of ' + n0 + ' moved');
      var el = $('narrow'), word = TT.leaves[0].f.name.split(/[ .]/)[0].toLowerCase();
      el.value = word; el.dispatchEvent(new Event('input', { bubbles: true })); await sleep(500); TT.settle();
      var left = TT.leaves.filter(function (l) { return !l.outT; }).length;
      ck('typing narrows the tree', left > 0 && left <= n0, '“' + word + '”: ' + left + ' of ' + n0);
      ck('and the files that stay do not move', moved(p0, places()) === 0);
      el.value = ''; el.dispatchEvent(new Event('input', { bubbles: true })); await sleep(400); settle();
      ck('clearing the search brings every file back', TT.leaves.every(function (l) { return !l.outT; }) && moved(p0, places()) === 0);
    });

    await step('views', async function () {
      T.setView('net'); await sleep(250); TT.settle(); ck('Net opens', TT.S.face === 'net');
      T.setView('tree'); await sleep(250); settle(); ck('Tree opens again, unchanged', TT.S.face === 'tree' && moved(p0, places()) === 0);
      TT.st.az = 1.2; TT.drawNow(); T.front(0); TT.settle(); ck('Front view turns the tree to the front', Math.abs(TT.st.az) < 0.01);
      $('legend-btn').click(); ck('Legend opens and speaks of folders', !$('legend').hidden && /folder/.test($('legend').textContent)); $('legend-btn').click();
      var s = $('since'); s.value = '30'; s.dispatchEvent(new Event('change', { bubbles: true })); ck('“Changed since” switches on', TT.S.since > 0);
      s.value = ''; s.dispatchEvent(new Event('change', { bubbles: true })); ck('and off', TT.S.since === 0);
    });

    await step('learning', async function () {
      var a = TT.leaves[0].f, b = TT.leaves[1].f;
      T.hold(a.id); await sleep(100);
      var dts = Array.prototype.filter.call($('pane-kv').querySelectorAll('dt'), function (d) { return d.textContent === 'Where'; }), where = dts.length ? dts[0].nextElementSibling.textContent : '';
      ck('the card explains the file and says where it is', $('pane-why').querySelectorAll('p').length === 2 && where.length > 0 && a.path.split('/').pop() === where.split(' › ').pop(), where + ' / ' + a.path);
      // opened together twice: the two are linked (in test mode nothing really opens)
      T.openNote(a); T.openNote(b); T.openNote(a); T.openNote(b); await sleep(700);
      ck('two files opened together twice are linked', TT.wires.some(function (w) { return (w.a === a.id && w.b === b.id) || (w.a === b.id && w.b === a.id); }), TT.wires.length + ' links');
      ck('the opens have their real times', TT.learned.times[a.id] && TT.learned.times[a.id].length === 2 && Math.abs(TT.learned.times[a.id][0] - Date.now()) < 60000);
      T.related(a.id, false); await sleep(300); TT.settle();
      var set = TT.S.related ? Object.keys(TT.S.related.set).length : 0;
      ck('Related shows the file and the one opened with it', set === 2 && TT.leaves.filter(function (l) { return !l.outT; }).length === 2 && !$('related').hidden, set + ' related');
      TT.leaveRelated(true); T.setView('tree'); await sleep(200); settle();
      ck('leaving Related: the tree is back, unchanged', !TT.S.related && moved(p0, places()) === 0);
      ck('a session of the two files is listed', document.querySelectorAll('#sessions .sess').length >= 1);
      T.setFav(a, true); ck('Favorite is kept', TT.learned.fav[a.id] === true);
      TT.unlink(a.id, b.id); ck('“Not related” removes the link', !TT.wires.some(function (w) { return (w.a === a.id && w.b === b.id) || (w.a === b.id && w.b === a.id); }));
      await sleep(700);      // the engine has kept it by now (saved 0.4 s after the last change)
      var kept = await window.parent.strom.api('GET', '/api/tree/data');
      var L = kept.learned || {};
      ck('the engine keeps it by path: opens, times, favorite, the wrong link', L.uses && L.uses[a.full] === 2 && L.times && L.times[a.full].length === 2 && L.fav[a.full] === true && L.unlink && L.unlink[[a.full, b.full].sort().join('\n')] === true, JSON.stringify(Object.keys(L)));
      ck('the engine keeps the map of the branches', L.slots && L.slots.folder && Object.keys(L.slots.folder).length === TT.topics.length, L.slots ? Object.keys(L.slots).join(',') : 'no slots');
      TT.forget(); settle(); await sleep(700);
      var after = await window.parent.strom.api('GET', '/api/tree/data'), L2 = after.learned || {};
      ck('“Forget what I did here” forgets all of it, in the engine too; the map stays', !Object.keys(L2.uses || {}).length && !Object.keys(L2.fav || {}).length && !Object.keys(L2.unlink || {}).length && !Object.keys(L2.times || {}).length && !!(L2.slots && L2.slots.folder), JSON.stringify(Object.keys(L2)));
      T.hold(null);
    });

    await step('safe', async function () {
      ck('the tree cannot change files: no lasso, no dragging onto a branch', !window.StromLive.fileOnto);
      ck('nothing from the internet: every script and style comes from Strom itself', Array.prototype.every.call(document.querySelectorAll('script[src], link[href]'), function (e) { return (e.src || e.href).indexOf(location.origin + '/') === 0; }));
      ck('no camera or microphone element in the tree', !document.querySelector('video, audio'));
      var x = TT.leaves.filter(function (l) { return /[<>"'&]/.test(l.f.name); });
      if (x.length) {      // a file whose name looks like markup is shown as text, never run or built into the page
        T.hold(x[0].f.id); await sleep(100);
        ck('a file name with markup in it is shown as plain text', $('pane-name').textContent.indexOf(x[0].f.name) >= 0 && !$('pane').querySelector('img[onerror], script, iframe, svg[onload]') && !window.__pwned, x[0].f.name.slice(0, 40));
        T.hold(null);
      }
    });
    return finish();

    function finish() {
      ck('no script errors', errors.length === 0 && !window.__pwned, errors.slice(0, 3).join(' | '));
      var failed = checks.filter(function (c) { return !c.ok; }).length, passed = checks.length - failed;
      var text = checks.map(function (c) { return (c.ok ? 'PASS  ' : 'FAIL  ') + 'tree: ' + c.name + (c.detail && !c.ok ? '   [' + c.detail + ']' : ''); }).join('\n') +
        '\n' + passed + ' of ' + checks.length + ' tree checks passed in ' + ((Date.now() - t0) / 1000).toFixed(1) + ' s' + (failed ? ', ' + failed + ' FAILED' : '');
      var result = { passed: passed, failed: failed, checks: checks, text: text };
      window.StromSelfTest.result = result; return result;
    }
  }
  window.StromSelfTest = { run: run, result: null, errors: errors };
})();
