// node --test web/jstest/tokendrag.test.js   The engine's file addresses (/api/raw, /api/thumb) carry the window's
// token (SECURITY.md, "the window's token"). WebKit starts its own drag for an <img> or a media element, and that drag
// puts the element's address on the drag pasteboard as a URL and as text, and into a dropped file's "Where from".
// So every element whose address carries the token must not be draggable, in the script and in the style sheet.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const STATIC = path.join(__dirname, '..', 'static');
const read = (n) => fs.readFileSync(path.join(STATIC, n), 'utf8');
const app = read('app.js');
const css = read('app.css');

// The statements that build one element, from the line that names it to the line that sets its src.
function block(startNeedle, endNeedle) {
  const i = app.indexOf(startNeedle);
  assert.ok(i >= 0, 'not found: ' + startNeedle);
  const j = app.indexOf(endNeedle, i);
  assert.ok(j > i, 'not found after it: ' + endNeedle);
  return app.slice(i, j);
}

test('the preview image is not draggable', () => {
  assert.match(block("img.id = 'preview-img'", 'img.src = rawUrl('), /img\.draggable = false/);
});

test('the preview video and audio are not draggable', () => {
  assert.match(block("m.id = 'preview-media'", 'm.src = rawUrl('), /m\.draggable = false/);
});

test('every <img> markup with a token-bearing address says draggable="false"', () => {
  const lines = app.split('\n').filter((l) => /<img\b/.test(l) && /t: TOKEN|rawUrl\(/.test(l));
  assert.ok(lines.length > 0, 'expected at least the conflict thumbnail');
  for (const l of lines) assert.match(l, /draggable="false"/, l.trim());
});

test('every element given a token-bearing address in script is made non-draggable', () => {
  // Each `X.src = rawUrl(...)` for an img, video or audio element has `X.draggable = false` earlier in its block.
  const re = /\n(\s*)(\w+)\.src = rawUrl\(/g;
  let m, n = 0;
  while ((m = re.exec(app))) {
    const v = m[2];
    const start = app.lastIndexOf(`const ${v} = `, m.index);
    const made = app.slice(start, m.index);
    if (/createElement\('iframe'\)/.test(made)) continue; // a frame is not a drag source
    n++;
    assert.match(made, new RegExp(`\\b${v}\\.draggable = false`), `${v}.src = rawUrl(...) without ${v}.draggable = false`);
  }
  assert.ok(n >= 2, 'expected the preview image and media');
});

test('the style sheet also turns WebKit dragging off for them', () => {
  const rule = css.split('}').find((r) => /-webkit-user-drag:\s*none/.test(r));
  assert.ok(rule, 'no -webkit-user-drag: none rule in app.css');
  for (const sel of ['#preview-img', '#preview-media', '.cf-thumb', 'img.thumb']) assert.ok(rule.includes(sel), sel);
});
