// The driver of the window smoke test. scripts/uismoke.swift evaluates this in Strom's window twice a second until it
// returns a result (a JSON string); until then it returns ''. It only uses what a person has too: the folder list,
// View > Tree, and the tree's own self-test (which exists only while the engine runs with --test).
(function () {
  var u = window.__ui || (window.__ui = { step: 0 });
  function done(o) { u.done = JSON.stringify(o); return u.done; }
  function pick(label) {          // the toolbar's Sort menu, as a person uses it
    var b = document.querySelector('#cmd-sort'); if (!b) return;
    b.click();
    var it = Array.prototype.filter.call(document.querySelectorAll('#sort-menu .menu-item'), function (m) { return m.textContent.trim() === label; })[0];
    if (it) it.click(); else document.body.click();
  }
  function order() { return Array.prototype.map.call(document.querySelectorAll('#file-list .row'), function (r) { return r.getAttribute('data-dir') === '1' ? 'd' : 'f'; }).join(''); }
  try {
    if (u.done) return u.done;
    if (!(window.strom && window.stromTree)) { u.boot = (u.boot || 0) + 1; return u.boot > 80 ? done({ passed: 0, failed: 1, text: 'FAIL  window: Strom\'s page did not start' }) : ''; }
    if (u.step === 0) {
      u.rows = document.querySelectorAll('.row').length;
      if (!u.rows && (u.wait = (u.wait || 0) + 1) < 40) return '';
      u.step = 'sort1'; pick('Date modified'); pick('Oldest First'); return '';
    }
    // Sort menu: Date modified, oldest first, with and without folders on top (the list has older files and new folders)
    if (u.step === 'sort1') { u.sortTop = order(); pick('Keep Folders on Top'); u.step = 'sort2'; return ''; }
    if (u.step === 'sort2') { u.sortMixed = order(); pick('Keep Folders on Top'); pick('Name'); pick('Ascending'); u.step = 'sort3'; return ''; }
    if (u.step === 'sort3') {
      u.sortBack = order(); u.ffBack = window.strom.settings().foldersFirst;
      u.step = 1; window.stromTree.open(); return '';
    }
    var f = window.stromTree.frame(), w = f && f.contentWindow;
    if (u.step === 1) {
      if (!(w && w.StromSelfTest && w.__tree)) { u.w2 = (u.w2 || 0) + 1; return u.w2 > 80 ? done({ passed: 0, failed: 1, text: 'FAIL  window: the tree did not start in the window' }) : ''; }
      u.step = 2;
      w.StromSelfTest.run().then(function (r) { u.res = r; }, function (e) { u.res = { passed: 0, failed: 1, text: 'FAIL  tree: the self-test stopped: ' + e }; });
      return '';
    }
    if (u.step === 2) {
      if (!u.res) return '';
      var bg = w.getComputedStyle(w.document.body).backgroundColor, bar = document.querySelector('#strom-tree > div');
      var pilot = bar && getComputedStyle(bar).display !== 'none';
      window.stromTree.close();
      var extra = [
        [u.rows > 0, 'the folder list shows rows (' + u.rows + ')'],
        [/^d+f+$/.test(u.sortTop || ''), 'Sort › Date modified › Oldest First keeps folders on top (' + u.sortTop + ')'],
        [/^f/.test(u.sortMixed || '') && /d/.test(u.sortMixed || ''), 'without Keep Folders on Top the oldest file comes before the newer folders (' + u.sortMixed + ')'],
        [/^d+f+$/.test(u.sortBack || '') && u.ffBack === true, 'Name and Keep Folders on Top are back (' + u.sortBack + ')'],
        [/^rgba?\(255, 255, 255/.test(bg), 'the tree is white (' + bg + ')'],
        [!pilot || !!u.experimental, 'no Pilot (camera) bar over the tree in a normal build'],
        [!window.stromTree.isOpen(), 'the tree closes and Folders is back']
      ], lines = extra.map(function (x) { return (x[0] ? 'PASS  ' : 'FAIL  ') + 'window: ' + x[1]; }), bad = extra.filter(function (x) { return !x[0]; }).length;
      u.final = { passed: u.res.passed + extra.length - bad, failed: u.res.failed + bad, text: lines.join('\n') + '\n' + u.res.text };
      // Settings › General › Appearance applies at once: Dark, then back to System (this test window is a light Mac)
      window.strom.setSettings({ appearance: 'dark' }); u.step = 3; return '';
    }
    if (u.step === 3) {
      u.dark = getComputedStyle(document.body).backgroundColor; u.theme = document.documentElement.getAttribute('data-theme');
      window.strom.setSettings({ appearance: undefined }); u.step = 4; return '';
    }
    if (u.step === 4) {
      var back = getComputedStyle(document.body).backgroundColor, f = u.final;
      var luma = function (c) { var m = /(\d+),\s*(\d+),\s*(\d+)/.exec(c) || [0, 0, 0, 0]; return 0.2126 * m[1] + 0.7152 * m[2] + 0.0722 * m[3]; };
      [[u.theme === 'dark' && luma(u.dark) < 60, 'Appearance › Dark turns the window dark at once (' + u.dark + ')'],
       [/^rgba?\(255, 255, 255/.test(back) && !document.documentElement.hasAttribute('data-theme'), 'Appearance › System on a light Mac is white again (' + back + ')']
      ].forEach(function (x) { if (x[0]) f.passed++; else f.failed++; f.text = (x[0] ? 'PASS  ' : 'FAIL  ') + 'window: ' + x[1] + '\n' + f.text; });
      return done(f);
    }
  } catch (e) { return done({ passed: 0, failed: 1, text: 'FAIL  window: ' + (e && e.message || e) }); }
  return '';
})()
