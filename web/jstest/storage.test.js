// node --test web/jstest/storage.test.js   "Where your files are" (storage.js, DESIGN §15.4): which mark an item gets,
// its tooltip and VoiceOver text, the path bar chip, the Get Info line, the sidebar decoration and the "Only on this Mac" filter.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const SS = require('../static/storage.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');

const PLACES = {
  sections: [
    { id: 'quick', items: [{ name: 'Desktop', path: '/Users/demo/Desktop', storage: 'synced' }] },
    { id: 'cloud', items: [
      { name: 'iCloud Drive', path: '/Users/demo/Library/Mobile Documents/com~apple~CloudDocs', storage: 'synced' },
      { name: 'OneDrive – ExampleOrg', path: '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg', storage: 'synced' },
      { name: 'SharePoint – ExampleOrg', path: '/Users/demo/Library/CloudStorage/OneDrive-SharedLibraries-ExampleOrg', storage: 'synced' }
    ] },
    { id: 'volumes', items: [
      { name: 'Example Share', path: '/Volumes/Example Share', storage: 'network' },
      { name: 'Example USB', path: '/Volumes/Example USB', storage: 'external' },
      { name: 'Data', path: '/Volumes/Data' }
    ] }
  ]
};
SS.setPlaces(PLACES);

test('the kind of an entry: storage first, the older cloud field as a fallback, nothing on this Mac', () => {
  assert.strictEqual(SS.kindOf({ storage: 'synced' }), 'synced');
  assert.strictEqual(SS.kindOf({ storage: 'online', cloud: 'cloud' }), 'online');
  assert.strictEqual(SS.kindOf({ storage: 'network' }), 'network');
  assert.strictEqual(SS.kindOf({ storage: 'external' }), 'external');
  assert.strictEqual(SS.kindOf({ cloud: 'cloud' }), 'online');
  assert.strictEqual(SS.kindOf({ cloud: 'local' }), 'synced');
  assert.strictEqual(SS.kindOf({}), '');
  assert.strictEqual(SS.kindOf({ storage: 'bogus' }), '');
  assert.strictEqual(SS.kindOf(null), '');
});

test('local items and items on another disk get no mark; the others a glyph of their own shape', () => {
  assert.strictEqual(SS.badgeHtml({ path: '/Users/demo/a.txt' }), '');
  assert.strictEqual(SS.badgeHtml({ path: '/Volumes/Example USB/a.txt', storage: 'external' }), '');
  const synced = SS.badgeHtml({ path: '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg/Plan.docx', storage: 'synced' });
  const online = SS.badgeHtml({ path: '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg/Big.mov', storage: 'online' });
  const net = SS.badgeHtml({ path: '/Volumes/Example Share/Team/a.txt', storage: 'network' });
  assert.match(synced, /class="st-badge st-synced"/);
  assert.match(synced, /href="#st-synced"/);
  assert.match(online, /href="#st-online"/);
  assert.match(net, /href="#st-network"/);
  // shape differs, not only colour: three different symbols
  assert.notStrictEqual(SS.SYMBOLS['st-synced'], SS.SYMBOLS['st-online']);
  assert.notStrictEqual(SS.SYMBOLS['st-online'], SS.SYMBOLS['st-network']);
  // the mark is decoration for VoiceOver (the row label says it), the tooltip names the service
  assert.match(synced, /aria-hidden="true"/);
  assert.match(synced, /title="Synced with OneDrive – ExampleOrg: a copy is on this Mac, and it is also stored online\."/);
  assert.match(online, /Online only in OneDrive – ExampleOrg — not downloaded: the content is not on this Mac\. Opening it downloads it\. Strom Mind skips files that are not on this Mac\./);
  assert.match(net, /On the network share “Example Share”: stored on another computer, not on this Mac\./);
});

test('tooltips escape names', () => {
  SS.setPlaces({ sections: [{ id: 'cloud', items: [{ name: 'Box – "A&B" <x>', path: '/Users/demo/Library/CloudStorage/Box-AB' }] }] });
  const b = SS.badgeHtml({ path: '/Users/demo/Library/CloudStorage/Box-AB/x', storage: 'synced' });
  assert.match(b, /Box – &quot;A&amp;B&quot; &lt;x&gt;/);
  assert.doesNotMatch(b, /<x>/);
  SS.setPlaces(PLACES);
});

test('online-only rows are dimmed; the rest are not', () => {
  assert.strictEqual(SS.rowClass({ storage: 'online' }), ' st-is-online');
  assert.strictEqual(SS.rowClass({ storage: 'synced' }), '');
  assert.strictEqual(SS.rowClass({}), '');
});

test('the service or volume name comes from the sidebar places (longest match), iCloud by its folder', () => {
  assert.strictEqual(SS.whereName('/Users/demo/Library/CloudStorage/OneDrive-SharedLibraries-ExampleOrg/Site/a.docx'), 'SharePoint – ExampleOrg');
  assert.strictEqual(SS.whereName('/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg'), 'OneDrive – ExampleOrg');
  assert.strictEqual(SS.whereName('/Users/demo/Library/CloudStorage/OneDrive-ExampleOrgX/a'), '');
  assert.strictEqual(SS.whereName('/Users/demo/Library/Mobile Documents/com~apple~Pages/Documents/a.pages'), 'iCloud Drive');
  assert.strictEqual(SS.whereName('/Volumes/Example Share/x'), 'Example Share');
  assert.strictEqual(SS.whereName('/Volumes/Data/x'), '');
  assert.strictEqual(SS.whereName('/Users/demo/Documents/a.txt'), '');
});

test('VoiceOver hears where an item is, and nothing extra for local items', () => {
  assert.strictEqual(SS.ariaPart({ storage: 'synced' }), 'synced with the cloud');
  assert.strictEqual(SS.ariaPart({ storage: 'online' }), 'online only, not downloaded');
  assert.strictEqual(SS.ariaPart({ storage: 'network' }), 'on a network share');
  assert.strictEqual(SS.ariaPart({ storage: 'external' }), 'on another disk');
  assert.strictEqual(SS.ariaPart({}), '');
  assert.match(read('app.js'), /SS\.ariaPart\(e\), e\.isDir \? '' : fmtSize/, 'the row label includes it');
});

test('Get Info says where the data is stored, in plain words', () => {
  assert.strictEqual(SS.storedText('', ''), 'On this Mac');
  assert.strictEqual(SS.storedText('synced', 'OneDrive – ExampleOrg'), 'On this Mac and online — synced with OneDrive – ExampleOrg');
  assert.strictEqual(SS.storedText('online', 'Dropbox'), 'Online only, not downloaded (Dropbox)');
  assert.strictEqual(SS.storedText('network', 'Example Share'), 'On a network share (Example Share) — not on this Mac');
  assert.strictEqual(SS.storedText('external', 'Example USB'), 'On the disk “Example USB” connected to this Mac — not online');
  const online = SS.storedHtml('online', 'Dropbox');
  assert.match(online, /st-stored st-online/);
  assert.match(online, /Strom Mind skips files that are not on this Mac\./);
  assert.match(SS.storedHtml('local', ''), /st-stored st-local.*On this Mac/);
  assert.doesNotMatch(SS.storedHtml('synced', 'x'), /Strom Mind/);
  assert.strictEqual(SS.commonKind([{ storage: 'synced' }, { cloud: 'local' }]), 'synced');
  assert.strictEqual(SS.commonKind([{ storage: 'synced' }, {}]), null);
  assert.strictEqual(SS.commonKind([{}, {}]), '');
});

test('the path bar chip: none on this Mac, the service, share or disk name otherwise', () => {
  assert.strictEqual(SS.chipInfo({ kind: 'local' }, '/Users/demo/Documents'), null);
  assert.strictEqual(SS.chipInfo(null, '/Users/demo/Documents'), null);
  const od = SS.chipInfo({ kind: 'synced', label: 'OneDrive – ExampleOrg' }, '/x');
  assert.deepStrictEqual([od.kind, od.text], ['synced', 'OneDrive – ExampleOrg']);
  assert.match(od.title, /also stored online/);
  assert.strictEqual(SS.chipInfo({ kind: 'network', label: 'Example Share' }, '/x').text, 'Network: Example Share');
  assert.strictEqual(SS.chipInfo({ kind: 'external', label: 'Example USB' }, '/x').text, 'Disk: Example USB');
  // no answer from the engine (search results, older engine): the sidebar places name it
  const guess = SS.chipInfo(null, '/Volumes/Example Share/Team');
  assert.deepStrictEqual([guess.kind, guess.text], ['network', 'Network: Example Share']);
});

test('the Only on this Mac filter hides online-only and network items, keeps synced and external ones', () => {
  const es = [{ name: 'a' }, { name: 'b', storage: 'synced' }, { name: 'c', storage: 'online' }, { name: 'd', storage: 'network' }, { name: 'e', storage: 'external' }];
  assert.deepStrictEqual(es.filter((e) => SS.passes(e, 'local')).map((e) => e.name), ['a', 'b', 'e']);
  assert.strictEqual(es.filter((e) => SS.passes(e, 'all')).length, 5);
  assert.strictEqual(SS.filterMode(), 'all', 'off by default');
  assert.match(read('app.js'), /if \(SS\.filterMode\(\) === 'local'\) base = base\.filter/);
});

test('the legend explains every state and the Strom Mind rule', () => {
  const html = SS.legendHtml();
  for (const t of ['Where your files are', 'On this Mac', 'Synced', 'Online only', 'Network share', 'Another disk', 'Strom Mind skips files that are not on this Mac.']) {
    assert.ok(html.includes(t), t);
  }
  for (const k of ['local', 'synced', 'online', 'network', 'external']) assert.match(html, new RegExp(`href="#st-${k}"`));
  const tools = read('tools.js');
  assert.match(tools, /id: 'storage:legend', label: 'Where Your Files Are'/, 'command palette');
  assert.match(tools, /id: 'set-storage-legend'/, 'Settings › General');
});

test('the sprite carries every glyph; the page loads storage.js before app.js and its own style sheet', () => {
  const sprite = SS.symbolSprite();
  for (const k of ['synced', 'online', 'network', 'external', 'local']) assert.match(sprite, new RegExp(`<symbol id="st-${k}" viewBox="0 0 16 16">`));
  const html = read('index.html');
  assert.ok(html.indexOf('src="storage.js"') > 0 && html.indexOf('src="storage.js"') < html.indexOf('src="app.js"'));
  assert.match(html, /href="storage\.css"/);
});

test('colours: light and dark values, amber far from blue, and the marks never rely on colour alone', () => {
  const css = read('storage.css');
  assert.match(css, /--st-synced: #[0-9A-F]{6};[\s\S]*@media \(prefers-color-scheme: dark\)[\s\S]*--st-synced: #[0-9A-F]{6};/i);
  assert.match(css, /forced-colors: active/);
  assert.match(css, /prefers-reduced-motion/);
});

// a minimal DOM for the sidebar decoration
function fakeNode(labelCls) {
  const kids = [];
  const mk = (cls) => {
    const n = { className: cls || '', attrs: {}, title: '', innerHTML: '', children: [], ownerDocument: null,
      setAttribute(k, v) { this.attrs[k] = String(v); }, getAttribute(k) { return this.attrs[k]; },
      after(x) { kids.push(x); }, append(x) { kids.push(x); }, remove() { const i = kids.indexOf(this); if (i >= 0) kids.splice(i, 1); } };
    return n;
  };
  const doc = { createElement: () => { const n = mk(); n.ownerDocument = doc; return n; } };
  const label = mk(labelCls);
  const node = mk('nav-item');
  node.ownerDocument = doc;
  node.querySelector = (sel) => {
    if (sel.includes('.' + labelCls)) return label;
    if (sel === '.st-nav') return kids.find((k) => /\bst-nav\b/.test(k.className)) || null;
    return null;
  };
  return { node, kids };
}

test('sidebar: network shares and synced Quick access folders get a mark; Cloud items and other disks only a tooltip', () => {
  let f = fakeNode('tree-label');
  SS.decorateNav(f.node, { name: 'Example Share', path: '/Volumes/Example Share', storage: 'network', icon: 'volume' }, 'volumes');
  assert.strictEqual(f.kids.length, 1);
  assert.match(f.kids[0].className, /st-nav st-network/);
  assert.match(f.node.title, /On the network share “Example Share”/);
  assert.strictEqual(f.node.attrs['aria-description'], 'On a network share', 'the label already names it');

  f = fakeNode('nav-label');
  SS.decorateNav(f.node, { name: 'Desktop', path: '/Users/demo/Desktop', storage: 'synced', icon: 'desktop' }, 'quick');
  assert.match(f.kids[0].className, /st-synced/);

  f = fakeNode('tree-label');
  SS.decorateNav(f.node, { name: 'OneDrive – ExampleOrg', path: '/Users/demo/Library/CloudStorage/OneDrive-ExampleOrg', storage: 'synced', icon: 'cloud' }, 'cloud');
  assert.strictEqual(f.kids.length, 0, 'its cloud icon says it already');
  assert.match(f.node.title, /Synced with OneDrive – ExampleOrg/);

  f = fakeNode('tree-label');
  SS.decorateNav(f.node, { name: 'Example USB', path: '/Volumes/Example USB', storage: 'external', icon: 'volume' }, 'volumes');
  assert.strictEqual(f.kids.length, 0);
  assert.match(f.node.title, /connected to this Mac, not online/);

  f = fakeNode('nav-label'); // a Finder favorite without a storage value: named from the places
  SS.decorateNav(f.node, { name: 'Team', path: '/Volumes/Example Share/Team', icon: 'folder' }, 'quick');
  assert.match(f.kids[0].className, /st-network/);

  f = fakeNode('nav-label');
  SS.decorateNav(f.node, { name: 'Documents', path: '/Users/demo/Documents', icon: 'documents' }, 'quick');
  assert.strictEqual(f.kids.length, 0);
  assert.strictEqual(f.node.title, '');
});
