// node --test web/jstest/connect.test.js   Connect to Server (web/static/tools.js): a password typed into the address
// goes to the engine for the connection only; it is never kept in the recent servers (settings) or shown again.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// tools.js is a page script: run it in a sandbox whose DOM swallows everything; window.strom is a stub.
function sink() {
  const f = function () {};
  return new Proxy(f, {
    get: (t, k) => (k === Symbol.toPrimitive ? () => '' : k === 'then' ? undefined : sink()),
    apply: () => sink(), construct: () => sink(), set: () => true
  });
}
let stored = [];
const saved = [];
const page = {
  document: sink(), localStorage: sink(), location: sink(), navigator: { language: 'en-US' },
  addEventListener() {}, matchMedia: () => ({ matches: false, addEventListener() {} }),
  setTimeout, clearTimeout, console, TextEncoder,
  strom: {
    settings: () => ({ recentServers: stored }),
    setSettings: (patch) => { saved.push(patch); if (patch.recentServers) stored = patch.recentServers; return Promise.resolve({}); }
  }
};
page.window = page;
vm.createContext(page);
vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'static', 'tools.js'), 'utf8'), page, { filename: 'tools.js' });
const C = page.StromTools._connect;

test('the password is removed from an address, the user name and the rest stay', () => {
  const cases = [
    ['smb://user-a:S3cret@nas.local/share', 'smb://user-a@nas.local/share'],
    ['smb://user-a:@nas.local/share', 'smb://user-a@nas.local/share'],
    ['afp://user-a:pa%40ss@server.example:548/Vol?x=1#f', 'afp://user-a@server.example:548/Vol?x=1#f'],
    ['smb://WORKGROUP;user-a:pw@nas', 'smb://WORKGROUP;user-a@nas'],
    ['smb://user-a@nas.local/share', 'smb://user-a@nas.local/share'],
    ['smb://nas.local/share@2', 'smb://nas.local/share@2'],
    ['nfs://server.example/export', 'nfs://server.example/export']
  ];
  for (const [inp, want] of cases) assert.strictEqual(C.withoutPassword(inp), want, inp);
});

test('connecting keeps the address without the password in the recent servers', () => {
  stored = ['smb://other.example/x'];
  saved.length = 0;
  const n = C.normalizeServerURL('smb://user-a:S3cret@nas.local/share');
  assert.strictEqual(n.url, 'smb://user-a:S3cret@nas.local/share', 'the engine still gets the whole address');
  const shown = C.rememberServer(n.url);
  assert.strictEqual(shown, 'smb://user-a@nas.local/share');
  assert.ok(saved.length > 0, 'saved');
  for (const p of saved) assert.ok(!JSON.stringify(p).includes('S3cret'), 'password saved: ' + JSON.stringify(p));
  assert.deepStrictEqual(Array.from(stored), ['smb://user-a@nas.local/share', 'smb://other.example/x']);
  // connecting again with the password does not add a second entry
  C.rememberServer('smb://user-a:Other@nas.local/share');
  assert.deepStrictEqual(Array.from(stored), ['smb://user-a@nas.local/share', 'smb://other.example/x']);
});

test('recent servers stored by an earlier version are shown without the password', () => {
  stored = ['smb://user-a:S3cret@nas.local/share', 'smb://nas.local/share'];
  const list = Array.from(C.recentServers());
  assert.deepStrictEqual(list, ['smb://user-a@nas.local/share', 'smb://nas.local/share']);
});
