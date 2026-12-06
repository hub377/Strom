// node --test web/jstest/lint.test.js   JS lint of the page scripts (PLAN WP H): no build step and no npm, so the
// rules are the ones that matter for this code base and are checked with node alone:
//   * every script in web/static and web/static/tree parses;
//   * every script runs in strict mode;
//   * nothing the page's Content-Security-Policy forbids (script-src 'self', no 'unsafe-eval', no inline scripts):
//     no eval, new Function, timers with a code string, document.write, inline event handlers or inline <script>;
//   * no debugger statements and no console.log left behind (console.warn and console.error are fine);
//   * every script a page loads exists, and every script is loaded by a page or by another script.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const STATIC = path.join(__dirname, '..', 'static');
const DIRS = [STATIC, path.join(STATIC, 'tree')];
const scripts = DIRS.flatMap((d) => fs.readdirSync(d).filter((f) => f.endsWith('.js')).map((f) => path.join(d, f)));
const pages = DIRS.flatMap((d) => fs.readdirSync(d).filter((f) => f.endsWith('.html')).map((f) => path.join(d, f)));
const rel = (p) => path.relative(STATIC, p);
const read = (p) => fs.readFileSync(p, 'utf8');

// The code without comments, string and template contents (kept: quotes and line breaks, so line numbers stay),
// so that a rule on code does not fire on a word in a comment or in a message.
function codeOnly(src) {
  let out = '';
  let i = 0;
  const n = src.length;
  let prev = '';   // last significant code character, to tell a regex literal from a division
  while (i < n) {
    const c = src[i];
    const d = src[i + 1];
    if (c === '/' && d === '/') { while (i < n && src[i] !== '\n') i++; continue; }
    if (c === '/' && d === '*') {
      const end = src.indexOf('*/', i + 2);
      const stop = end < 0 ? n : end + 2;
      out += src.slice(i, stop).replace(/[^\n]/g, ' ');
      i = stop;
      continue;
    }
    if (c === '"' || c === "'" || c === '`') {
      out += c;
      i++;
      while (i < n && src[i] !== c) {
        if (src[i] === '\\') { out += '  '; i += 2; continue; }
        if (c === '`' && src[i] === '$' && src[i + 1] === '{') {   // keep the code inside ${...}
          let depth = 1;
          out += '${';
          i += 2;
          let j = i;
          while (j < n && depth > 0) { if (src[j] === '{') depth++; else if (src[j] === '}') depth--; j++; }
          out += codeOnly(src.slice(i, j - 1)) + '}';
          i = j;
          continue;
        }
        out += src[i] === '\n' ? '\n' : ' ';
        i++;
      }
      out += c;
      i++;
      prev = c;
      continue;
    }
    if (c === '/' && (prev === '' || '(,=:[!&|?{};+-*%<>~^'.includes(prev))) {   // a regex literal
      out += '/';
      i++;
      let cls = false;
      while (i < n && (src[i] !== '/' || cls) && src[i] !== '\n') {
        if (src[i] === '\\') { out += '  '; i += 2; continue; }
        if (src[i] === '[') cls = true; else if (src[i] === ']') cls = false;
        out += ' ';
        i++;
      }
      out += '/';
      i++;
      prev = '/';
      continue;
    }
    out += c;
    if (!/\s/.test(c)) prev = c;
    i++;
  }
  return out;
}

function lineOf(text, index) { return text.slice(0, index).split('\n').length; }

function findAll(text, re) {
  const hits = [];
  for (const m of text.matchAll(re)) hits.push(lineOf(text, m.index));
  return hits;
}

test('every page script parses', () => {
  for (const f of scripts) {
    assert.doesNotThrow(() => new vm.Script(read(f), { filename: rel(f) }), `${rel(f)} does not parse`);
  }
});

test('every page script runs in strict mode', () => {
  // 'use strict' as the first statement of the file or of its outer function wrapper
  const strict = /^\s*(?:'use strict'|"use strict"|[(!]?\s*(?:async\s+)?function\b[^{]*\{\s*(?:'use strict'|"use strict")|\(\s*\([^)]*\)\s*=>\s*\{\s*(?:'use strict'|"use strict"))/;
  for (const f of scripts) {
    // the file without its leading comments
    const head = read(f).replace(/^(?:\s+|\/\*[\s\S]*?\*\/|\/\/[^\n]*)*/, '');
    if (!head) continue;   // testflag.js is only a comment in the app; the engine fills it in --test mode
    assert.match(head, strict, `${rel(f)} does not start with 'use strict' (in the file or its wrapper function)`);
  }
});

test('nothing the Content-Security-Policy forbids', () => {
  const rules = [
    [/\beval\s*\(/g, 'eval()'],
    [/\bnew\s+Function\s*\(/g, 'new Function()'],
    [/\b(?:setTimeout|setInterval)\s*\(\s*['"`]/g, 'a timer with a code string'],
    [/\bdocument\s*\.\s*write(?:ln)?\s*\(/g, 'document.write()'],
    [/\.\s*setAttribute\s*\(\s*['"]on[a-z]+['"]/g, 'an inline event handler set as an attribute'],
  ];
  const problems = [];
  for (const f of scripts) {
    const code = codeOnly(read(f));
    for (const [re, what] of rules) for (const line of findAll(code, re)) problems.push(`${rel(f)}:${line}: ${what}`);
    // HTML built in strings: an on…= attribute or a <script> with code would be blocked by the CSP
    const src = read(f);
    for (const line of findAll(src, /<[a-z][a-z0-9-]*\b[^<>]*\son[a-z]+\s*=\s*['"\\]/gi)) problems.push(`${rel(f)}:${line}: inline event handler in HTML text`);
  }
  for (const p of pages) {
    const html = read(p);
    for (const line of findAll(html, /<[a-z][a-z0-9-]*\b[^<>]*\son[a-z]+\s*=/gi)) problems.push(`${rel(p)}:${line}: inline event handler`);
    for (const m of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/gi)) {
      if (!/\bsrc\s*=/.test(m[1]) || m[2].trim()) problems.push(`${rel(p)}:${lineOf(html, m.index)}: inline <script>`);
    }
  }
  assert.deepStrictEqual(problems, []);
});

test('no debugger statements or console.log left behind', () => {
  const problems = [];
  for (const f of scripts) {
    const code = codeOnly(read(f));
    for (const line of findAll(code, /\bdebugger\b/g)) problems.push(`${rel(f)}:${line}: debugger`);
    for (const line of findAll(code, /\bconsole\s*\.\s*log\s*\(/g)) problems.push(`${rel(f)}:${line}: console.log`);
  }
  assert.deepStrictEqual(problems, []);
});

test('every loaded script exists and every script is loaded', () => {
  const loaded = new Set();
  const problems = [];
  for (const p of pages) {
    for (const m of read(p).matchAll(/<script\b[^>]*\bsrc\s*=\s*["']([^"']+)["']/gi)) {
      const target = path.join(path.dirname(p), m[1]);
      loaded.add(target);
      if (!fs.existsSync(target)) problems.push(`${rel(p)} loads ${m[1]}, which does not exist`);
    }
  }
  // scripts that load other scripts (s.src = 'x.js')
  for (const f of scripts) {
    for (const m of read(f).matchAll(/\.src\s*=\s*['"]([\w./-]+\.js)['"]/g)) {
      const target = path.join(path.dirname(f), m[1]);
      loaded.add(target);
      if (!fs.existsSync(target)) problems.push(`${rel(f)} loads ${m[1]}, which does not exist`);
    }
  }
  for (const f of scripts) if (!loaded.has(f)) problems.push(`${rel(f)} is loaded by no page and no script`);
  assert.deepStrictEqual(problems, []);
});

test('codeOnly keeps code and drops comments and strings', () => {
  const src = "a = 1; // eval(x)\n/* debugger */ b = 'console.log(1)'; c = `${eval(y)} new Function(`; d = /eval\\(/;\n";
  const code = codeOnly(src);
  assert.strictEqual(code.split('\n').length, src.split('\n').length);
  assert.deepStrictEqual(findAll(code, /\beval\s*\(/g), [2]);   // only the one inside ${...}
  assert.deepStrictEqual(findAll(code, /\bdebugger\b|console\.log|new\s+Function/g), []);
});
