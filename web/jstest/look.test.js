// node --test web/jstest/look.test.js   Look: Mac (the native macOS look, default) or Classic (the Windows-style
// look of 1.1.x). web/static/look.js switches the page, web/static/glass.js turns its native behaviour on and off.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const L = require('../static/look.js');
const G = require('../static/glass.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');
const PNG = 'data:image/png;base64,iVBORw0KGgo=';

// ---- a small stand-in for the page: just what look.js and glass.js touch ------------------------------------
class El {
  constructor(tag, id, box) {
    this.tagName = tag.toUpperCase(); this.id = id || ''; this.attrs = {}; this.dataset = {}; this.kids = [];
    this.hidden = false; this.innerHTML = ''; this.box = box || { left: 0, top: 0, width: 0, height: 0 };
    const cls = new Set();
    this.classList = { add: (c) => cls.add(c), remove: (c) => cls.delete(c), contains: (c) => cls.has(c), get size() { return cls.size; } };
    const props = {};
    this.style = { setProperty: (k, v) => { props[k] = v; }, removeProperty: (k) => { delete props[k]; }, getPropertyValue: (k) => props[k] || '', props };
  }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  hasAttribute(k) { return k in this.attrs; }
  getBoundingClientRect() { return this.box; }
  querySelectorAll() { return this.kids; }
  querySelector() { return this.kids[0] || null; }
  closest(sel) { return sel === '#strom-tree' ? this.inTree || null : null; }
  replaceChildren(...nodes) { this.innerHTML = nodes.map((n) => n.markup).join(''); }
}

function page() {
  const html = new El('html');
  const byId = {};
  const add = (tag, id, box) => (byId[id] = new El(tag, id, box));
  add('header', 'toolbar', { left: 248, top: 0, width: 900, height: 52 });
  add('div', 'commandbar', { left: 248, top: 52, width: 900, height: 44 });
  add('nav', 'nav', { left: 0, top: 0, width: 248, height: 800 });
  add('div', 'app', { left: 0, top: 0, width: 1148, height: 800 });
  const back = add('symbol', 'i-back'); back.innerHTML = '<path d="DRAWN-BACK"/>';
  const folder = add('symbol', 'ft-folder'); folder.innerHTML = '<path d="DRAWN-FOLDER"/>';
  byId.toolbar.kids = [new El('button', 'btn-back', { left: 260, top: 10, width: 60, height: 32 })];
  const link = new El('link'); link.setAttribute('rel', 'stylesheet'); link.setAttribute('href', 'glass.css');
  const frameDoc = { documentElement: new El('html') };
  const iframe = new El('iframe'); iframe.contentDocument = frameDoc; iframe.inTree = byId.app;
  const posted = [], frames = [];
  const doc = {
    documentElement: html, readyState: 'complete', body: new El('body'),
    getElementById: (id) => byId[id] || null,
    querySelector: (sel) => (sel === 'link[href="glass.css"]' ? link : null),
    querySelectorAll: (sel) => (/iframe/.test(sel) ? [iframe] : []),
    addEventListener() {}, importNode: (n) => n
  };
  const root = {
    document: doc, innerWidth: 1148, innerHeight: 800,
    webkit: { messageHandlers: { strom: { postMessage: (m) => posted.push(JSON.parse(JSON.stringify(m))) } } },
    requestAnimationFrame: (f) => { frames.push(f); return frames.length; },
    getComputedStyle: () => ({ getPropertyValue: () => '' }),
    addEventListener() {},
    ResizeObserver: class { observe() {} }, MutationObserver: class { observe() {} },
    DOMParser: class { parseFromString(s) { return { documentElement: { childNodes: [{ markup: s.replace(/^<svg[^>]*>|<\/svg>$/g, '') }], querySelector: () => null } }; } }
  };
  const flush = () => { while (frames.length) frames.shift()(); };
  return { root, doc, html, byId, link, frameDoc, iframe, posted, flush };
}

// the page state that belongs to the Mac look only
function macTraces(p) {
  const h = p.html;
  return {
    glass: h.dataset.glass, full: h.dataset.fullscreen, symbols: h.classList.contains('sf-symbols'),
    back: p.byId['i-back'].innerHTML, folder: p.byId['ft-folder'].innerHTML, titlebar: p.frameDoc.documentElement.classList.contains('native-titlebar')
  };
}
const INFO = { glass: 'liquid', reduceTransparency: true, increaseContrast: true, fullScreen: true, accent: '#123456', selection: '#654321', macos: 26 };

test('the look is Mac or Classic; anything else is Mac', () => {
  assert.deepStrictEqual(L.LOOKS, ['mac', 'classic']);
  assert.strictEqual(L.normalize('classic'), 'classic');
  assert.strictEqual(L.normalize('mac'), 'mac');
  for (const bad of [undefined, null, '', 'Classic', 'windows', 1, true]) assert.strictEqual(L.normalize(bad), 'mac', String(bad));
});

test('apply marks <html data-look> and turns glass.css on (Mac) or off (Classic)', () => {
  const p = page();
  assert.strictEqual(L.apply(p.doc, 'classic'), 'classic');
  assert.strictEqual(p.html.getAttribute('data-look'), 'classic');
  assert.strictEqual(p.link.getAttribute('media'), 'not all', 'Classic: the native look style sheet does not apply');
  assert.strictEqual(L.apply(p.doc, 'mac'), 'mac');
  assert.strictEqual(p.html.getAttribute('data-look'), 'mac');
  assert.strictEqual(p.link.getAttribute('media'), null, 'Mac: the style sheet applies as written');
  L.apply(p.doc, 'bogus');
  assert.strictEqual(p.html.getAttribute('data-look'), 'mac');
  assert.doesNotThrow(() => L.apply(null, 'classic'));
});

test('Classic removes every bit of the native look from the page', () => {
  const p = page();
  p.html.setAttribute('data-look', 'mac'); p.html.dataset.look = 'mac';
  const g = G.createPage(p.root);
  g.update(INFO);
  assert.strictEqual(g.applySymbols({ 'i-back': { sym: PNG }, 'ft-folder': { sym: PNG, small: PNG } }), 2);
  g.markFrame(p.iframe);
  p.flush();
  const mac = macTraces(p);
  assert.strictEqual(mac.glass, 'liquid'); assert.strictEqual(mac.full, '1');
  assert.ok(mac.symbols && /mask/.test(mac.back) && /--ico-sym/.test(mac.folder) && mac.titlebar);
  const sent = p.posted[p.posted.length - 1];
  assert.ok(sent.cmd === 'chrome' && sent.drag.length > 0, 'Mac: the window gets drag regions');

  g.setLook('classic');
  p.flush();
  assert.strictEqual(g.active(), false);
  assert.deepStrictEqual(macTraces(p), {
    glass: undefined, full: undefined,
    symbols: false, back: '<path d="DRAWN-BACK"/>', folder: '<path d="DRAWN-FOLDER"/>', titlebar: false
  });
  const off = p.posted[p.posted.length - 1];
  assert.deepStrictEqual([off.cmd, off.look, off.drag, off.noDrag, off.sidebar], ['chrome', 'classic', [], [], [0, 0, 0, 0]], 'Classic: no drag regions, no sidebar glass');
  const n = p.posted.length;
  g.schedule(); g.update(INFO); g.applySymbols({ 'i-back': { sym: PNG } }); p.flush();
  assert.strictEqual(p.posted.length, n, 'nothing more is reported in Classic');
  assert.strictEqual(p.html.dataset.glass, undefined, 'accessibility/glass state from the window waits for the Mac look');
  assert.strictEqual(p.byId['i-back'].innerHTML, '<path d="DRAWN-BACK"/>', 'symbols that arrive in Classic wait too');
});

test('the accent colour and the accessibility switches of the window go to system.js in both looks', () => {
  const p = page();
  p.html.dataset.look = 'mac';
  const got = [];
  p.root.StromSystem = { native: (i) => got.push(i) };
  const g = G.createPage(p.root);
  g.update(INFO);
  assert.deepStrictEqual(got, [INFO], 'Mac: handed over');
  assert.strictEqual(p.html.dataset.reduceTransparency, undefined, 'glass.js no longer sets the accessibility attributes itself');
  assert.strictEqual(p.html.dataset.contrast, undefined);
  assert.strictEqual(p.html.style.props['--native-accent'], undefined, 'nor the colours');
  g.setLook('classic'); p.flush();
  const later = Object.assign({}, INFO, { accent: '#ABCDEF' });
  g.update(later);
  assert.deepStrictEqual(got, [INFO, later], 'Classic: handed over too (the Classic look follows the Mac\'s colours as well)');
  assert.strictEqual(p.html.dataset.glass, undefined, 'while the glass state still waits for the Mac look');
  p.root.StromSystem = { native: () => { throw new Error('broken'); } };
  assert.doesNotThrow(() => g.update(INFO));
});

test('switching Mac → Classic → Mac (and twice the same) ends where it started', () => {
  const p = page();
  p.html.dataset.look = 'mac';
  const g = G.createPage(p.root);
  g.update(INFO);
  g.applySymbols({ 'i-back': { sym: PNG }, 'ft-folder': { sym: PNG, small: PNG } });
  g.markFrame(p.iframe);
  p.flush();
  const mac = macTraces(p), macMsg = p.posted[p.posted.length - 1];
  g.setLook('classic'); p.flush();
  const classic = macTraces(p);
  g.setLook('classic'); p.flush();
  assert.deepStrictEqual(macTraces(p), classic, 'Classic twice = Classic');
  g.setLook('mac'); p.flush();
  assert.deepStrictEqual(macTraces(p), mac, 'back to Mac: glass state, symbols and the tree frame return');
  assert.deepStrictEqual(p.posted[p.posted.length - 1], macMsg, 'and the window gets the same regions again');
  g.setLook('mac'); p.flush();
  assert.deepStrictEqual(macTraces(p), mac, 'Mac twice = Mac');
  for (let i = 0; i < 3; i++) { g.setLook('classic'); g.setLook('mac'); }
  p.flush();
  assert.deepStrictEqual(macTraces(p), mac, 'many switches leave nothing behind');
});

test('a page that starts in Classic stays plain until the look becomes Mac', () => {
  const p = page();
  p.html.dataset.look = 'classic';
  const g = G.createPage(p.root);
  g.update(INFO);
  p.flush();
  assert.strictEqual(g.active(), false);
  assert.strictEqual(p.html.dataset.glass, undefined);
  assert.ok(p.posted.every((m) => m.drag.length === 0), 'no drag regions in Classic');
  g.setLook('mac'); p.flush();
  assert.strictEqual(p.html.dataset.glass, 'liquid', 'the state the window sent while Classic applies now');
  assert.ok(p.posted[p.posted.length - 1].drag.length > 0);
});

test('Settings › General has Look (Mac / Classic) next to Appearance; both defaults are Mac', () => {
  const tools = read('tools.js'), app = read('app.js');
  assert.match(tools, /select\('set-look', 'look', \[\['mac', 'Mac'\], \['classic', 'Classic \(Windows-style\)'\]\]/);
  assert.match(tools, /set-appearance[^\n]*\n[^\n]*set-look/, 'Look is right after Appearance');
  assert.match(tools, /SET_DEFAULTS = \{[^}]*look: 'mac'/);
  assert.match(app, /SET_DEFAULTS = \{[^}]*look: 'mac'/);
  const native = read('native.js');
  assert.match(native, /cmd: 'look'/, 'the window is told when the look changes');
});

test('the page knows its look before the first paint', () => {
  const html = read('index.html');
  assert.match(html, /<link rel="stylesheet" href="glass.css">\s*<script src="look.js"><\/script>\s*<script src="theme.js"><\/script>\s*<\/head>/,
    'look.js runs in <head>, right after glass.css; theme.js after it, when every style sheet is there');
  const look = read('look.js');
  assert.match(look, /__stromLook/, 'the window\'s start script can set the look');
});

test('Classic is the 1.1.x look: shared files carry nothing of the Mac look', () => {
  // the Mac look's fonts live in glass.css only; the classic sheets keep their own font stacks
  assert.match(read('app.css'), /body \{\n  font: 13px\/1\.35 -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, "Helvetica Neue", Arial, sans-serif;/);
  assert.match(read('tools.css'), /--tl-mono: ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, monospace;/);
  // the command bar's capsule groups are invisible to the classic layout
  assert.match(read('app.css'), /\.cmd-group \{ display: contents; \}/);
  // the tree frame's title-bar padding only with the class glass.js sets in the Mac look
  assert.match(read('tree/mac.css'), /\.native-titlebar \.bar \{ padding-left: 84px; \}/);
});
