// node --test web/jstest/leaveguard.test.js   Leave guard (leaveguard.js, DESIGN §23): the confirmation shown before
// local data is written into a synced folder or onto a network share, what the owner's answer does, the sentence in
// previews, and that every drop goes through the one guarded path (and a drop that writes nothing never asks).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const L = require('../static/leaveguard.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

const DEST = '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha';
const refusal = (over) => ({ error: 'x', code: 'leaves_mac', leave: Object.assign({ items: 3, kind: 'synced', label: 'OneDrive – ExampleOrg', dest: DEST, what: 'files' }, over) });

test('files into a synced folder: provider, item count, folder, Cancel is the default, "don’t ask again" offered', () => {
  const o = L.dialog(refusal());
  assert.strictEqual(o.title, 'Send to OneDrive – ExampleOrg?');
  assert.match(o.text, /^3 items will leave this Mac: “Project Alpha” is synced with OneDrive – ExampleOrg\./);
  assert.strictEqual(o.path, DEST);
  assert.strictEqual(o.focusCancel, true);
  assert.strictEqual(o.check, 'Don’t ask again for this folder');
  assert.strictEqual(o.altLabel, undefined);
  assert.match(L.dialog(refusal({ items: 1 })).text, /^1 item will leave this Mac: .* It is uploaded and reaches/);
});

test('a network share is named as a share, not as a cloud', () => {
  const o = L.dialog(refusal({ kind: 'network', label: 'Example Share', dest: '/Volumes/Example Share/In' }));
  assert.strictEqual(o.title, 'Put on the network share “Example Share”?');
  assert.match(o.text, /is on the network share “Example Share”/);
  assert.strictEqual(o.icon, 'i-share');
});

test('tags, exports, packs and rules each say what leaves; exports and packs offer to stay on this Mac', () => {
  const tags = L.dialog(refusal({ what: 'tags', items: 2 }));
  assert.strictEqual(tags.title, 'Tags will leave this Mac');
  assert.match(tags.text, /2 files are in a folder that is synced with OneDrive – ExampleOrg\. Tags travel with the files/);
  const exp = L.dialog(Object.assign(refusal({ what: 'export', dest: '/Users/demo/Downloads' }), { localDir: '/Users/demo/Library/Application Support/Strom/exports' }));
  assert.strictEqual(exp.altLabel, 'Save on This Mac');
  assert.match(exp.text, /“Downloads” is synced with OneDrive – ExampleOrg/);
  const pack = L.dialog(Object.assign(refusal({ what: 'pack' }), { localDir: '/x/packs' }));
  assert.strictEqual(pack.altLabel, 'Keep Packs on This Mac');
  assert.match(pack.text, /also for files from folders set to Local/);
  const rule = L.dialog(refusal({ what: 'rule' }));
  assert.strictEqual(rule.okLabel, 'Allow');
  assert.strictEqual(rule.check, undefined, 'allowing a rule destination is the answer itself');
  assert.match(rule.note, /runs by itself/);
  const rules = L.dialog(Object.assign(refusal({ what: 'rule' }), { leaveAll: [refusal().leave, refusal({ dest: '/Volumes/Example Share/Scans', kind: 'network', label: 'Example Share' }).leave] }));
  assert.match(rules.text, /“Project Alpha” \(OneDrive – ExampleOrg\), “Scans” \(the network share “Example Share”\)/);
});

test('the answer: cancel sends nothing; continue sends the confirmation; the box remembers; the third button keeps it local', () => {
  assert.deepStrictEqual(L.outcome(false), { headers: null, remember: false });
  assert.deepStrictEqual(L.outcome({ ok: false, alt: false, checked: false }), { headers: null, remember: false });
  assert.deepStrictEqual(L.outcome({ ok: true, checked: false }), { headers: { 'X-Strom-Leave-OK': '1' }, remember: false });
  assert.deepStrictEqual(L.outcome({ ok: true, checked: true }), { headers: { 'X-Strom-Leave-OK': '1' }, remember: true });
  assert.deepStrictEqual(L.outcome({ ok: false, alt: true, checked: true }), { headers: { 'X-Strom-Leave-Local': '1' }, remember: false });
  assert.strictEqual(L.cancelText(refusal().leave), 'Cancelled — nothing was sent to OneDrive – ExampleOrg.');
});

test('ask shows one dialog at a time and hands back the outcome', async () => {
  let open = 0, max = 0;
  const confirm = async (o) => { open++; max = Math.max(max, open); await new Promise((r) => setTimeout(r, 5)); open--; return { ok: o.title.startsWith('Send'), checked: true }; };
  const [a, b] = await Promise.all([L.ask(refusal(), confirm), L.ask(refusal({ what: 'tags' }), confirm)]);
  assert.strictEqual(max, 1);
  assert.deepStrictEqual(a, { headers: { 'X-Strom-Leave-OK': '1' }, remember: true });
  assert.deepStrictEqual(b, { headers: null, remember: false });
});

test('previews: files, tags and the pack folder; an allowed folder says so instead of "asks"', () => {
  assert.strictEqual(L.previewText(null), '');
  assert.strictEqual(L.previewText(refusal({ what: 'tags', items: 4 }).leave, false), '4 of these files are synced with OneDrive – ExampleOrg: the tags go with them. Strom asks before it starts.');
  assert.match(L.previewText(refusal().leave, true), /^3 items will leave this Mac: the destination is synced with OneDrive – ExampleOrg\. You allowed this folder/);
  assert.match(L.previewText(refusal({ what: 'pack' }).leave, false), /can keep packs on this Mac instead/);
});

// --- wiring: one guard for every feature, and no warning where nothing is written
test('api() asks for every leaves_mac answer and sends the request again with the owner’s answer', () => {
  const app = read('app.js');
  assert.match(app, /json\.code === 'leaves_mac' && json\.leave && !leaveHeaders && window\.StromLeave/);
  assert.match(app, /if \(ans\.remember\) await api\('POST', '\/api\/leave', \{ allow: json\.leave\.dest \}\)/);
  assert.match(app, /if \(ans\.headers\) return api\(method, url0, data, signal, ans\.headers\)/);
  const html = read('index.html');
  assert.ok(html.indexOf('src="leaveguard.js"') > 0 && html.indexOf('src="leaveguard.js"') < html.indexOf('src="app.js"'));
  assert.ok(html.includes('href="leaveguard.css"'));
});

test('every drop that writes goes through transfer() → the jobs API (guarded by the engine); pins, chat and topics write nothing', () => {
  const app = read('app.js');
  const onDrop = app.slice(app.indexOf('async function onDrop(e)'), app.indexOf('// ---- native drag & drop'));
  // list rows, tree nodes, sidebar places, the other pane's background: one call
  assert.match(onDrop, /await transfer\(op, sources, t\.path/);
  // a drop on Quick access pins the folder (a setting) and returns before any transfer
  assert.ok(onDrop.indexOf('addPins(dirs)') > 0 && onDrop.indexOf('addPins(dirs)') < onDrop.indexOf('await transfer('));
  const native = app.slice(app.indexOf('const nativeDrag = {'), app.indexOf('document.addEventListener(\'mousedown\', () => { nativeClickBlock'));
  assert.match(native, /transfer\(op, sources, t\.path/);
  assert.match(native, /StromChat\.dropPaths\(real\)/, 'a drop on Chat attaches, never copies');
  const transfer = app.slice(app.indexOf('async function transfer(op, sources, dest'), app.indexOf('async function finishTransfer('));
  assert.match(transfer, /startJob\(\{ kind: op, sources, dest \}/);
  assert.match(transfer, /apiPost\('\/api\/' \+ op, \{ sources, dest \}\)/);
  // tags and topics in the sidebar are no drop targets: nothing is written, so nothing can ask
  assert.match(app, /\.nav-item:not\(\.disabled\):not\(\.nav-tag\)/);
  assert.match(app, /if \(t && \(t\.dataset\.path \|\| t\.dataset\.place\)\) return/, 'only items that are a folder on disk take a drop');
  for (const f of ['mind.js', 'meaning.js', 'connections.js', 'treeview.js']) {
    assert.ok(!/addEventListener\('drop'/.test(read(f)), f + ' takes file drops: route them through strom.api so the leave guard applies');
  }
  // no module asks by itself: the dialog exists once
  for (const f of ['tools.js', 'organize.js', 'mind.js', 'health.js', 'diag.js']) assert.ok(!read(f).includes('StromLeave.ask('), f);
});

test('the confirmation’s extras and the settings list are styled for light and dark through theme variables', () => {
  const css = read('leaveguard.css');
  for (const sel of ['.confirm-check', '.confirm-note', '.leave-note', '.leave-item', '.leave-revoke']) assert.ok(css.includes(sel), sel);
  assert.ok(!/#[0-9a-f]{3,6}\b/i.test(css.replace(/\/\*[\s\S]*?\*\//g, '')), 'no fixed colours: the theme and the storage marks carry light and dark');
  assert.match(read('tools.js'), /window\.StromLeave\.settingsRows\(/);
});
