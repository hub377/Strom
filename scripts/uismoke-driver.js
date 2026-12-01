// The driver of the window smoke test. scripts/uismoke.swift evaluates this in Strom's window twice a second until it
// returns a result (a JSON string); until then it returns ''. It only uses what a person has too: the folder list,
// View > Tree, and the tree's own self-test (which exists only while the engine runs with --test).
(function () {
  var u = window.__ui || (window.__ui = { step: 0 });
  function done(o) { u.done = JSON.stringify(o); return u.done; }
  try {
    if (u.done) return u.done;
    if (!(window.strom && window.stromTree)) { u.boot = (u.boot || 0) + 1; return u.boot > 80 ? done({ passed: 0, failed: 1, text: 'FAIL  window: Strom\'s page did not start' }) : ''; }
    if (u.step === 0) {
      u.rows = document.querySelectorAll('.row').length;
      if (!u.rows && (u.wait = (u.wait || 0) + 1) < 40) return '';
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
        [/^rgba?\(255, 255, 255/.test(bg), 'the tree is white (' + bg + ')'],
        [!pilot || !!u.experimental, 'no Pilot (camera) bar over the tree in a normal build'],
        [!window.stromTree.isOpen(), 'the tree closes and Folders is back']
      ], lines = extra.map(function (x) { return (x[0] ? 'PASS  ' : 'FAIL  ') + 'window: ' + x[1]; }), bad = extra.filter(function (x) { return !x[0]; }).length;
      return done({ passed: u.res.passed + extra.length - bad, failed: u.res.failed + bad, text: lines.join('\n') + '\n' + u.res.text });
    }
  } catch (e) { return done({ passed: 0, failed: 1, text: 'FAIL  window: ' + (e && e.message || e) }); }
  return '';
})()
