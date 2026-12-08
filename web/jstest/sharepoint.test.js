// node --test web/jstest/sharepoint.test.js   SharePoint through OneDrive (AD-10): the context menu items, the links
// they copy, the dialog's answers and the sidebar labels, from a state like GET /api/sharepoint answers.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const SP = require('../static/sharepoint.js');

const CS = '/Users/alice/Library/CloudStorage';
const SHARE = CS + '/OneDrive-SharedLibraries-ExampleOrg';
const MAIN = CS + '/OneDrive-ExampleOrg';
const state = {
  settings: 'read', scanned: true,
  roots: [
    { path: MAIN, name: 'OneDrive – ExampleOrg', kind: 'onedrive', tenant: 'ExampleOrg' },
    { path: SHARE, name: 'SharePoint – ExampleOrg', kind: 'shared', tenant: 'ExampleOrg' },
    { path: CS + '/OneDrive-Personal', name: 'OneDrive – Personal', kind: 'personal' }
  ],
  libraries: [
    { path: MAIN, url: 'https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents', site: 'OneDrive', kind: 'onedrive', source: 'settings', certain: true },
    { path: SHARE + '/Project Alpha - Documents', url: 'https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents', site: 'Project Alpha', library: 'Documents', kind: 'library', source: 'settings', certain: true },
    { path: MAIN + '/General', url: 'https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/General', site: 'Project Alpha', library: 'General', kind: 'shortcut', source: 'settings', certain: true },
    { path: SHARE + '/Project Gamma - Contracts', site: 'Project Gamma', library: 'Contracts', kind: 'library', source: 'name', certain: false, note: 'Found by its folder name only: OneDrive’s settings don’t confirm which SharePoint library this is.' }
  ]
};

test('a path in a synced library gets its address, segment by segment escaped', () => {
  const i = SP.linkInfo(SHARE + '/Project Alpha - Documents/Plans/Q3 Report & Co #1.docx', state);
  assert.strictEqual(i.url, 'https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Plans/Q3%20Report%20%26%20Co%20%231.docx');
  assert.strictEqual(i.word, 'SharePoint');
  // the shortcut inside OneDrive wins over the OneDrive it lies in (longest folder)
  assert.strictEqual(SP.linkInfo(MAIN + '/General/Minutes', state).url, 'https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/General/Minutes');
  assert.strictEqual(SP.linkInfo(MAIN + '/Notes/a.txt', state).word, 'OneDrive');
  assert.strictEqual(SP.linkInfo(SHARE + '/Project Alpha - Documents', state).url, state.libraries[1].url);
  assert.strictEqual(SP.linkFor(SHARE + "/Project Alpha - Documents/it's (1)!.txt", state.libraries[1]),
    'https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/it%27s%20%281%29%21.txt');
});

test('outside OneDrive there are no SharePoint items; a name-only match is disabled with its reason', () => {
  assert.deepStrictEqual(SP.menuItems([{ path: '/Users/alice/Documents/a.txt' }], state), []);
  assert.deepStrictEqual(SP.menuItems([{ path: CS + '/OneDrive-Personal/a.txt' }], state), [], 'a personal OneDrive is not SharePoint');
  const items = SP.menuItems([{ path: SHARE + '/Project Gamma - Contracts/Signed/x.pdf' }], state);
  const copy = items.find((x) => x.action === 'sp-copy'), web = items.find((x) => x.action === 'sp-web');
  assert.ok(copy.disabled && web.disabled);
  assert.match(copy.tip, /folder name only/);
  // an unknown folder in the SharedLibraries root
  const u = SP.menuItems([{ path: SHARE + '/Project Omega - Wiki/a' }], state).find((x) => x.action === 'sp-copy');
  assert.ok(u.disabled);
  assert.match(u.tip, /settings don’t list this folder/);
  const u2 = SP.menuItems([{ path: SHARE + '/Project Omega - Wiki/a' }], Object.assign({}, state, { settings: 'none' })).find((x) => x.action === 'sp-copy');
  assert.match(u2.tip, /settings weren’t found/);
});

test('known items copy their links and open in the browser (files with ?web=1)', () => {
  const copied = [], opened = [];
  const act = { copy: (u) => copied.push(u), open: (u) => opened.push(u) };
  let items = SP.menuItems([{ path: SHARE + '/Project Alpha - Documents/Q3.docx', isDir: false }], state, act);
  assert.deepStrictEqual(items.map((x) => x.label).filter(Boolean), ['Copy SharePoint Link', 'Open in SharePoint']);
  items.find((x) => x.action === 'sp-copy').run();
  items.find((x) => x.action === 'sp-web').run();
  assert.deepStrictEqual(copied, [['https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Q3.docx']]);
  assert.deepStrictEqual(opened, ['https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents/Q3.docx?web=1']);
  // a folder opens without ?web=1; in OneDrive the words say OneDrive
  items = SP.menuItems([{ path: MAIN + '/Notes', isDir: true }], state, act);
  assert.deepStrictEqual(items.map((x) => x.label).filter(Boolean), ['Copy OneDrive Link', 'Open in OneDrive']);
  items.find((x) => x.action === 'sp-web').run();
  assert.strictEqual(opened[1], 'https://exampleorg-my.sharepoint.com/personal/alice_example_com/Documents/Notes');
  // several items: copy all, open only one
  items = SP.menuItems([{ path: SHARE + '/Project Alpha - Documents/a' }, { path: MAIN + '/General/b' }], state, act);
  assert.strictEqual(items.find((x) => x.action === 'sp-copy').label, 'Copy SharePoint Links');
  assert.ok(items.find((x) => x.action === 'sp-web').disabled);
  items.find((x) => x.action === 'sp-copy').run();
  assert.strictEqual(copied[1].length, 2);
  // one unknown item disables both
  items = SP.menuItems([{ path: SHARE + '/Project Alpha - Documents/a' }, { path: SHARE + '/Project Gamma - Contracts/b' }], state, act);
  assert.ok(items.find((x) => x.action === 'sp-copy').disabled);
  assert.match(items.find((x) => x.action === 'sp-copy').tip, /Not every selected item/);
});

test('the dialog: a certain match opens at once, anything else is shown as what it is', () => {
  const lib = state.libraries[1];
  let v = SP.resultView({ status: 'found', certain: true, library: lib, open: lib.path + '/Plans', select: lib.path + '/Plans/Q3.docx', webUrl: 'https://x' });
  assert.ok(v.close);
  assert.strictEqual(v.toast, 'Opened “Q3.docx” in Project Alpha › Documents');
  v = SP.resultView({ status: 'found', certain: false, library: state.libraries[3], open: state.libraries[3].path + '/Signed', webUrl: 'https://x' });
  assert.ok(!v.close);
  assert.strictEqual(v.tone, 'warn');
  assert.match(v.text, /Matched by folder name only: “Project Gamma - Contracts”/);
  assert.deepStrictEqual(v.actions.map((a) => a.id), ['open', 'browser']);
  v = SP.resultView({ status: 'partial', certain: true, library: lib, open: lib.path + '/Plans', missing: ['2027', 'Budget.xlsx'], webUrl: 'https://x' });
  assert.match(v.text, /“2027\/Budget\.xlsx” isn’t in “Plans”/);
  assert.strictEqual(v.actions[0].label, 'Open “Plans”');
  v = SP.resultView({ status: 'not-synced', webUrl: 'https://exampleorg.sharepoint.com/sites/ProjectDelta' });
  assert.match(v.text, /Sync, or Add shortcut to My files/);
  assert.deepStrictEqual(v.actions.map((a) => [a.id, !!a.primary]), [['browser', true], ['copy', false]]);
  assert.strictEqual(v.actions[0].url, 'https://exampleorg.sharepoint.com/sites/ProjectDelta');
  v = SP.resultView({ status: 'no-location', link: { file: 'Budget.xlsx' }, candidates: [lib], webUrl: 'https://x' });
  assert.match(v.text, /names “Budget\.xlsx” but not its folder/);
  assert.deepStrictEqual(v.actions.map((a) => a.label), ['Open in Browser', 'Open Project Alpha › Documents']);
  v = SP.resultView({ status: 'ambiguous', candidates: [{ path: SHARE + '/Project Kappa - Documents', tenant: 'ExampleOrg' }, { path: '/x/Project Kappa - Documents', tenant: 'OtherOrg' }], webUrl: 'https://x' });
  assert.deepStrictEqual(v.actions.map((a) => a.label), ['Project Kappa - Documents (ExampleOrg)', 'Project Kappa - Documents (OtherOrg)', 'Open in Browser']);
  v = SP.resultView({ status: 'no-onedrive', webUrl: 'https://x' });
  assert.match(v.title, /OneDrive isn’t set up/);
});

test('sidebar labels: libraries get their site and address, shortcuts a site badge, the SharePoint root a summary', () => {
  const a = SP.sidebarLabel(SHARE + '/Project Alpha - Documents', state);
  assert.strictEqual(a.title, 'SharePoint: Project Alpha › Documents\nhttps://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared%20Documents');
  assert.strictEqual(a.badge, '', 'the folder name already names the site');
  assert.strictEqual(SP.sidebarLabel(MAIN + '/General', state).badge, 'Project Alpha');
  assert.match(SP.sidebarLabel(SHARE, state).title, /1 synced library from the site Project Alpha/);
  assert.strictEqual(SP.sidebarLabel(SHARE + '/Project Gamma - Contracts', state), null, 'no label for an uncertain match');
  assert.strictEqual(SP.sidebarLabel('/Users/alice', state), null);
});

test('the core hooks: context menus, commands, reasons on disabled items; the menu bar item', () => {
  const read = (n) => fs.readFileSync(path.join(__dirname, '..', 'static', n), 'utf8');
  const app = read('app.js');
  assert.match(app, /StromSharePoint\.menuItems\(sel\)/);
  assert.match(app, /StromSharePoint\.menuItems\(\[\{ path: S\.cur, isDir: true \}\]\)/);
  assert.match(app, /StromSharePoint\.commands\(c\)/);
  assert.match(app, /if \(typeof it\.run === 'function'\) \{ it\.run\(\); return; \}/);
  assert.match(app, /if \(it\.tip\) \{ m\.title = it\.tip; m\.setAttribute\('aria-description', it\.tip\); \}/);
  assert.match(read('index.html'), /<script src="sharepoint\.js"><\/script>/);
  const sp = read('sharepoint.js');
  assert.match(sp, /'sharepoint-open', 'Open SharePoint Link…'/);
  assert.match(sp, /T\.register\('sharepoint', openDialog\)/);
  const menu = fs.readFileSync(path.join(__dirname, '..', '..', 'macos', 'Sources', 'MainMenu.swift'), 'utf8');
  assert.match(menu, /cmd\("Open SharePoint Link…", "sharepoint-open", ""\)/);
  // nothing in it talks to the network itself: only the engine's two routes and the browser
  assert.doesNotMatch(sp, /fetch\(|XMLHttpRequest|sendBeacon/);
});
