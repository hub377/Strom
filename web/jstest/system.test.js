// node --test web/jstest/system.test.js   The page follows System Settings › Appearance and Accessibility › Display
// (DESIGN §11.3): web/static/system.js maps what the engine read from the global defaults (/api/finder
// prefs.appearance) and what the window knows from AppKit to colour tokens (--sys-*) and attributes on <html>, and
// the style sheets use only those tokens for the accent colour.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const S = require('../static/system.js');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');
const SHEETS = fs.readdirSync(STATIC).filter((n) => n.endsWith('.css')).concat(['tree/mac.css', 'tree/live.css']);
const WHITE = '#FFFFFF';

test('colour arithmetic: mix, WCAG contrast, toContrast', () => {
  assert.strictEqual(S.mix('#000000', '#FFFFFF', 0), '#000000');
  assert.strictEqual(S.mix('#000000', '#FFFFFF', 1), '#FFFFFF');
  assert.strictEqual(S.mix('#007AFF', '#FFFFFF', 0.7), '#B3D7FF', 'macOS\'s default highlight is 30 % of the blue on white');
  assert.strictEqual(Math.round(S.contrast('#000000', WHITE)), 21);
  assert.strictEqual(S.contrast('#777777', '#777777'), 1);
  assert.ok(Math.abs(S.contrast('#767676', WHITE) - 4.54) < 0.01);
  assert.strictEqual(S.toContrast('#000000', WHITE, 4.5, '#000000'), '#000000', 'already enough: unchanged');
  const c = S.toContrast('#FFC726', WHITE, 4.5, '#000000');
  assert.ok(S.contrast(c, WHITE) >= 4.5 && S.contrast(S.mix('#FFC726', '#000000', 0.2), WHITE) < 4.5, 'darkened only as far as needed');
});

test('normalize: the engine\'s appearance object; anything not valid is macOS as installed', () => {
  assert.deepStrictEqual(S.normalize(undefined), S.DEFAULTS);
  assert.deepStrictEqual(S.normalize('x'), S.DEFAULTS);
  assert.deepStrictEqual(S.normalize({ accent: 'teal', highlight: 'red', scrollBars: 'never', scrollClick: 1, dark: 'yes', increaseContrast: 1 }), S.DEFAULTS);
  const a = S.normalize({ accent: 'purple', highlight: '#f7d4ff', highlightName: 'Purple', scrollBars: 'always', scrollClick: 'spot', dark: true, auto: true,
    wallpaperTinting: false, reduceTransparency: true, increaseContrast: true, reduceMotion: true, differentiateWithoutColor: true });
  assert.deepStrictEqual(a, { dark: true, auto: true, accent: 'purple', highlight: '#F7D4FF', highlightName: 'Purple', scrollBars: 'always', scrollClick: 'spot',
    wallpaperTinting: false, reduceTransparency: true, increaseContrast: true, reduceMotion: true, differentiateWithoutColor: true });
  assert.deepStrictEqual(S.ACCENT_NAMES, ['multicolor', 'blue', 'purple', 'pink', 'red', 'orange', 'yellow', 'green', 'graphite']);
});

test('the accent colours: AppleAccentColor names → controlAccentColor in Light and Dark; multicolour is blue', () => {
  assert.strictEqual(S.accentBase('multicolor', 'light'), '#007AFF');
  assert.strictEqual(S.accentBase('blue', 'dark'), '#0A84FF');
  assert.strictEqual(S.accentBase('purple', 'light'), '#953D96');
  assert.strictEqual(S.accentBase('graphite', 'dark'), '#8C8C8C');
  assert.strictEqual(S.accentBase('nonsense', 'light'), '#007AFF');
  for (const n of Object.keys(S.ACCENTS)) for (const k of ['light', 'dark']) assert.match(S.ACCENTS[n][k], /^#[0-9A-F]{6}$/, n);
});

test('tokens: every accent colour gives readable text in Light and Dark (WCAG AA), 7:1 with Increase Contrast', () => {
  for (const name of Object.keys(S.ACCENTS)) {
    for (const scheme of ['light', 'dark']) {
      for (const more of [false, true]) {
        const t = S.tokens(S.accentBase(name, scheme), scheme, { more });
        const want = more ? 7 : 4.5, id = `${name} ${scheme}${more ? ' contrast' : ''}`;
        assert.strictEqual(t.vivid, S.accentBase(name, scheme), id + ': vivid is the system colour itself');
        assert.ok(S.contrast(t.fill, WHITE) >= want, `${id}: white on the fill ${t.fill} is ${S.contrast(t.fill, WHITE).toFixed(2)}`);
        assert.ok(S.contrast(t.fillHover, WHITE) >= (scheme === 'dark' ? 3 : want), id + ': white on the hovered fill');
        assert.ok(S.contrast(t.accent, S.SURFACE[scheme]) >= want, `${id}: the accent ${t.accent} as text on the window`);
        if (scheme === 'dark') assert.ok(S.contrast(t.accent, '#1E1E1E') >= want, id + ': and on the darker content area');
        assert.ok(S.contrast(t.onAccent, t.accent) >= 4.5, `${id}: text on the accent`);
        assert.ok(S.contrast(t.onVivid, t.vivid) >= 3, `${id}: a mark on the vivid accent`);
        const ink = scheme === 'dark' ? '#FFFFFF' : '#000000';
        assert.ok(S.contrast(ink, t.highlight) >= 4.5, `${id}: selected text on the highlight ${t.highlight}`);
      }
    }
  }
  // macOS's own blue
  const l = S.tokens('#007AFF', 'light'), d = S.tokens('#0A84FF', 'dark');
  assert.strictEqual(l.highlight, '#B3D7FF');
  assert.strictEqual(l.accent, l.fill, 'Light: one colour serves as text and as fill');
  assert.notStrictEqual(d.accent, d.fill, 'Dark: text is lighter than the fill');
  assert.strictEqual(l.onAccent, '#FFFFFF');
});

test('tokens: the Highlight colour of the setting wins over the accent; AppKit\'s selection colour is the fill', () => {
  assert.strictEqual(S.tokens('#007AFF', 'light', { highlight: '#F7D4FF' }).highlight, '#F7D4FF');
  assert.strictEqual(S.tokens('#0A84FF', 'dark', { highlight: '#F7D4FF' }).highlight, S.mix('#F7D4FF', '#000000', 0.5));
  assert.strictEqual(S.tokens('#007AFF', 'light', { selection: '#0064E1' }).fill, '#0064E1', 'selectedContentBackgroundColor as AppKit gave it (5.4:1)');
  const y = S.tokens('#FFC726', 'light', { selection: '#DE9E15' });
  assert.ok(S.contrast(y.fill, WHITE) >= 4.5 && y.fill !== '#DE9E15', 'a selection colour too light for white text is darkened');
});

test('vars: one set of variables for Light (-l) and one for Dark (-d), hex and triplets', () => {
  const v = S.vars({ accent: 'purple' });
  assert.strictEqual(v['--sys-vivid-l'], '#953D96');
  assert.strictEqual(v['--sys-vivid-d'], '#A550A7');
  assert.strictEqual(v['--sys-vivid-rgb-l'], '149, 61, 150');
  for (const k of ['accent', 'on-accent', 'fill', 'fill-hover', 'vivid', 'on-vivid', 'hl']) for (const s of ['l', 'd']) assert.match(v[`--sys-${k}-${s}`], /^#[0-9A-F]{6}$/, k + s);
  for (const k of ['accent-rgb', 'on-accent-rgb', 'fill-rgb', 'vivid-rgb']) for (const s of ['l', 'd']) assert.match(v[`--sys-${k}-${s}`], /^\d+, \d+, \d+$/, k + s);
  assert.deepStrictEqual(S.vars(null), S.vars({ accent: 'blue' }), 'nothing known = multicolour = blue');
  assert.notDeepStrictEqual(S.vars({ accent: 'blue' }), S.vars({ accent: 'blue', increaseContrast: true }));
  assert.strictEqual(S.vars({ accent: 'blue', highlight: '#FFAA00' })['--sys-hl-l'], '#FFAA00');
});

test('vars: what the window says (AppKit) wins for the scheme it was resolved for, the table serves the other', () => {
  const n = { accent: '#AA00AA', selection: '#880088', scheme: 'dark', glass: 'liquid' };
  const v = S.vars({ accent: 'green' }, n);
  assert.strictEqual(v['--sys-vivid-d'], '#AA00AA');
  assert.strictEqual(v['--sys-fill-d'], '#880088');
  assert.strictEqual(v['--sys-vivid-l'], '#62BA46', 'Light keeps the engine\'s accent');
  assert.deepStrictEqual(S.normalizeNative({ glass: 'off', macos: 26 }), null);
  assert.deepStrictEqual(S.normalizeNative({ accent: 'red', selection: '', increaseContrast: true }), { increaseContrast: true });
  assert.deepStrictEqual(S.vars({ accent: 'green' }, { accent: '#AA00AA' }), S.vars({ accent: 'green' }), 'without a scheme the colour is not trusted');
  assert.deepStrictEqual(S.vars({ accent: 'blue' }, { increaseContrast: true }), S.vars({ accent: 'blue', increaseContrast: true }));
});

test('attrs: accent name, scroll bars and the accessibility switches (engine or window, whichever says yes)', () => {
  assert.deepStrictEqual(S.attrs(null), { 'data-accent': 'multicolor', 'data-scrollbars': 'automatic', 'data-reduce-transparency': null, 'data-contrast': null, 'data-diff': null });
  assert.deepStrictEqual(S.attrs({ accent: 'pink', scrollBars: 'always', reduceTransparency: true, increaseContrast: true, differentiateWithoutColor: true }),
    { 'data-accent': 'pink', 'data-scrollbars': 'always', 'data-reduce-transparency': '1', 'data-contrast': 'more', 'data-diff': '1' });
  const n = S.attrs({}, { reduceTransparency: true, increaseContrast: true, differentiateWithoutColor: true });
  assert.strictEqual(n['data-reduce-transparency'], '1'); assert.strictEqual(n['data-contrast'], 'more'); assert.strictEqual(n['data-diff'], '1');
  assert.strictEqual(S.attrs({ reduceTransparency: true }, { reduceTransparency: false })['data-reduce-transparency'], '1', 'the engine\'s yes stands (a --test fixture, a launch argument)');
});

test('fromFinder: prefs.appearance of GET /api/finder; an old engine or an unavailable Finder says nothing', () => {
  assert.strictEqual(S.fromFinder(null), null);
  assert.strictEqual(S.fromFinder({ available: false, prefs: { appearance: { accent: 'red' } } }), null);
  assert.strictEqual(S.fromFinder({ prefs: { sidebarSize: 'medium' } }), null);
  assert.strictEqual(S.fromFinder({ prefs: { appearance: { accent: 'teal' } } }), null);
  assert.strictEqual(S.fromFinder({ prefs: { appearance: { accent: 'red', scrollBars: 'scrolling' } } }).scrollBars, 'scrolling');
});

test('apply: variables and attributes on <html>, nothing rewritten when nothing changed', () => {
  const props = {}, at = {};
  let writes = 0;
  const de = { style: { setProperty: (k, v) => { props[k] = v; writes++; } }, setAttribute: (k, v) => { at[k] = v; writes++; }, removeAttribute: (k) => { delete at[k]; } };
  const doc = { documentElement: de };
  S.apply(doc, { accent: 'purple', reduceTransparency: true, scrollBars: 'always' });
  assert.strictEqual(props['--sys-vivid-l'], '#953D96');
  assert.deepStrictEqual(at, { 'data-accent': 'purple', 'data-scrollbars': 'always', 'data-reduce-transparency': '1' });
  const n = writes;
  S.apply(doc, { accent: 'purple', reduceTransparency: true, scrollBars: 'always' });
  assert.strictEqual(writes, n, 'no restyle for the same values');
  S.apply(doc, { accent: 'graphite' });
  assert.strictEqual(props['--sys-vivid-l'], '#989898');
  assert.deepStrictEqual(at, { 'data-accent': 'graphite', 'data-scrollbars': 'automatic' }, 'switches that went off are removed');
  assert.strictEqual(S.apply(null, {}), '');
});

// ---- the style sheets -------------------------------------------------------------------------------------------

test('the fallbacks in the style sheets are exactly the tokens of macOS\'s blue', () => {
  const v = S.vars(null);
  let n = 0;
  for (const sheet of SHEETS) {
    for (const m of read(sheet).matchAll(/var\((--sys-[a-z-]+),\s*([^()]+?)\)/g)) {
      assert.ok(m[1] in v, `${sheet}: ${m[1]} is not a variable system.js sets`);
      assert.strictEqual(m[2].trim().toUpperCase(), v[m[1]].toUpperCase(), `${sheet}: fallback of ${m[1]}`);
      n++;
    }
  }
  assert.ok(n >= 16, 'app.css and tree/mac.css use the variables (' + n + ')');
});

test('every accent token a style sheet or script uses is defined in app.css, for Light and for Dark (so Classic has them too)', () => {
  const app = read('app.css');
  const light = app.slice(app.indexOf(':root {'), app.indexOf('@media (prefers-color-scheme: dark)'));
  const darkAt = app.indexOf('@media (prefers-color-scheme: dark)');
  const dark = app.slice(darkAt, app.indexOf('* { box-sizing'));
  const used = new Set();
  const files = SHEETS.filter((n) => !n.startsWith('tree/')).concat(fs.readdirSync(STATIC).filter((n) => n.endsWith('.js')));
  for (const f of files) for (const m of read(f).matchAll(/var\((--(?:accent|highlight|focus-ring|danger-fill)[a-z-]*)/g)) used.add(m[1]);
  for (const t of ['--accent', '--accent-hover', '--accent-text', '--accent-fill', '--accent-fill-hover', '--accent-fill-text', '--accent-vivid', '--highlight', '--focus-ring', '--danger-fill']) assert.ok(used.has(t), t + ' is used');
  for (const t of used) assert.match(light, new RegExp('\\n  ' + t + ':'), t + ' is defined in app.css :root');
  for (const t of ['--accent', '--accent-hover', '--accent-text', '--accent-fill', '--accent-fill-hover', '--accent-vivid', '--highlight', '--danger-fill']) {
    assert.match(dark, new RegExp('\\n    ' + t + ':'), t + ' has a Dark value in app.css');
  }
  // the Mac look's sheet adds no accent of its own: Classic (glass.css off) and Mac share one definition
  const glass = read('glass.css');
  assert.doesNotMatch(glass, /^\s*--accent(-[a-z]+)*\s*:/m, 'glass.css defines no --accent* at :root');
  assert.doesNotMatch(glass, /--native-(accent|selection)|AccentColor/);
  assert.match(glass, /--sel-solid: var\(--accent-fill\)/);
  assert.match(glass, /\.menu \{[^}]*--accent: var\(--accent-fill\)/, 'menus highlight with the fill (white text)');
});

// hue 195–250°, saturated and not dark: the family of the system blue
function bluish(r, g, b) {
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
  if (!d) return false;
  let h = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  h = (h * 60 + 360) % 360;
  return h >= 195 && h <= 250 && d / mx > 0.45 && mx / 255 > 0.4;
}
function blues(line) {
  const out = [];
  for (const m of line.matchAll(/#([0-9a-fA-F]{6})\b|#([0-9a-fA-F]{3})\b|rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)|(?<![\d.])\b(\d{1,3}),\s*(\d{1,3}),\s*(\d{1,3})\b(?!\s*[,.\d])/g)) {
    let c;
    if (m[1]) c = [0, 2, 4].map((i) => parseInt(m[1].slice(i, i + 2), 16));
    else if (m[2]) c = m[2].split('').map((x) => parseInt(x + x, 16));
    else c = (m[3] !== undefined ? [m[3], m[4], m[5]] : [m[6], m[7], m[8]]).map(Number);
    if (c.every((x) => x <= 255) && bluish(c[0], c[1], c[2])) out.push(m[0]);
  }
  return out;
}

test('no hard-coded accent blue in the style sheets outside the token definitions', () => {
  assert.deepStrictEqual(blues('a { color: #0A84FF; b: rgba(10, 100, 216, .2); c: 0, 122, 255; d: #333; e: #FF0000 }'), ['#0A84FF', 'rgba(10, 100, 216', '0, 122, 255']);
  // A blue may be written only as (1) the fallback of a --sys-* variable in a token definition, or (2) one of the
  // fixed colours that are not the accent: each listed here with what it is.
  const FIXED = [
    [/^app\.css$/, /\.tc-blue \{ --tc:/, 'the Finder tag colour Blue'],
    [/^storage\.css$/, /--st-(synced|online|chip-bg):/, 'storage marks: synced / online only'],
    [/^chat\.css$/, /\.chat-model\.cloud \.chat-model-dot/, 'the dot of a cloud model'],
    [/^tools\.css$/, /\.k-folder \{/, 'disk usage: the colour of the Folders kind'],
    [/^tree\/mac\.css$/, /--rgb-blue:/, 'the tree\'s palette: tag Blue and the Documents kind']
  ];
  const TOKEN = /^\s*--(accent|accent-[a-z-]+|highlight|rgb-accent|rgb-on-accent):\s*var\(--sys-[a-z-]+,/;
  const bad = [];
  for (const sheet of SHEETS) {
    read(sheet).split('\n').forEach((line, i) => {
      let rest = line;
      if (TOKEN.test(line)) rest = line.replace(/var\(--sys-[a-z-]+,\s*[^()]+\)/g, '');       // (1)
      const fixed = FIXED.find(([f, l]) => f.test(sheet) && l.test(line));
      if (fixed) {       // (2): only the named declaration of that line is excused
        rest = rest.replace(/--(tc|st-[a-z-]+|rgb-blue):\s*[^;]+;/g, '');
        if (/chat-model-dot|k-folder/.test(line)) rest = '';
      }
      for (const b of blues(rest)) bad.push(`${sheet}:${i + 1}: ${b}`);
    });
  }
  assert.deepStrictEqual(bad, [], 'use var(--accent), var(--accent-fill) or var(--accent-vivid)');
});

test('no hard-coded accent blue in the page scripts either (only as the fallback of a token)', () => {
  const bad = [];
  for (const f of fs.readdirSync(STATIC).filter((n) => n.endsWith('.js'))) {
    if (f === 'system.js' || f === 'icons.js') continue;       // the accent table itself; drawn file-type icons (fixed colours)
    read(f).split('\n').forEach((line, i) => {
      if (/ABOUT_ICON = /.test(line)) return;                   // Strom's own app icon
      const rest = line.replace(/var\(--accent[a-z-]*,\s*#[0-9A-Fa-f]{3,6}\)/g, '');
      for (const b of blues(rest)) bad.push(`${f}:${i + 1}: ${b}`);
    });
  }
  assert.deepStrictEqual(bad, []);
});

test('the style sheets follow the attributes: Reduce Transparency, Increase Contrast (Light and Dark), scroll bars, inactive window', () => {
  const app = read('app.css'), glass = read('glass.css');
  assert.match(glass, /html\[data-reduce-transparency\] \{[^}]*--glass-bg: var\(--glass-solid\)[^}]*--glass-blur: none/);
  // Increase Contrast has Dark values under both ways it can arrive (the attribute and the media query)
  assert.match(glass, /@media \(prefers-color-scheme: dark\) \{\s*html\[data-contrast="more"\] \{[^}]*--muted: #C0C0C5/);
  assert.match(glass, /@media \(prefers-contrast: more\) and \(prefers-color-scheme: dark\) \{\s*:root \{[^}]*--muted: #C0C0C5/);
  // scroll bars: drawn by the page only outside the Mac app
  for (const sheet of ['app.css', 'glass.css', 'tools.css']) {
    for (const line of read(sheet).split('\n')) {
      if (!/::-webkit-scrollbar/.test(line) || /^\s*(\/\*|\*)/.test(line)) continue;
      for (const sel of line.split('{')[0].split(',')) {
        if (/::-webkit-scrollbar/.test(sel)) assert.match(sel, /html:not\(\.native-shell\)/, `${sheet}: ${sel.trim()}`);
      }
    }
  }
  assert.match(app, /html:not\(\.native-shell\):not\(\[data-scrollbars="always"\]\) #nav:not\(:hover\)::-webkit-scrollbar-thumb/);
  assert.match(app, /html:not\(\.native-shell\) ::selection \{ background: var\(--highlight\)/);
  assert.match(app, /html\[data-window="inactive"\] \{ --sel: var\(--sel-inactive\)/);
  assert.match(glass, /html\[data-window="inactive"\] \.file-list:focus-within \.row\.selected[^{]*\{ background: var\(--sel-unfocused\)/);
  assert.match(glass, /html\[data-diff\] #modal-root \.set-check/);
});

test('both pages load system.js in <head>; theme.js keeps the appearance for the first paint', () => {
  const html = read('index.html'), tree = read('tree/index.html');
  const head = html.slice(0, html.indexOf('</head>'));
  assert.ok(head.includes('<script src="system.js"></script>'));
  assert.ok(head.indexOf('system.js') < head.indexOf('glass.css'), 'before the Mac look\'s sheet: native-shell is known when it applies');
  assert.ok(tree.slice(0, tree.indexOf('</head>')).includes('<script src="../system.js"></script>'));
  const theme = read('theme.js'), sys = read('system.js');
  assert.match(theme, /localStorage\.getItem\(CACHE\)/);
  assert.match(sys, /THEME_CACHE = 'strom\.appearance'/);
  assert.strictEqual(require('../static/theme.js').CACHE, 'strom.appearance');
});
