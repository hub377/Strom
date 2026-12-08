// node --test web/jstest/organize.test.js   The UI logic of Collect, Tidy Folder and Smart Folders from meaning
// (web/static/organize.js, DESIGN §22): folder names, the moves an edited Tidy plan makes, and what a narrowed tree
// or a Strom Mind view saves as a Smart Folder.
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const O = require('../static/organize.js');

test('folder names: one segment, not hidden, not too long', () => {
  assert.strictEqual(O.folderName('Project Alpha'), 'Project Alpha');
  assert.strictEqual(O.folderName('A/B: C'), 'A-B- C');
  assert.strictEqual(O.folderName('..secret'), 'secret');
  assert.strictEqual(O.folderName('  .  '), '');
  assert.strictEqual(Array.from(O.folderName('x'.repeat(200))).length, 80);
  assert.strictEqual(O.folderProblem(''), 'Enter a folder name');
  assert.match(O.folderProblem('.hidden'), /dot/);
  assert.match(O.folderProblem('a/b'), /\//);
  assert.strictEqual(O.folderProblem('Invoices'), '');
});

const plan = {
  path: '/Users/alice/Downloads',
  groups: [
    { folder: 'Project Alpha', reason: 'topic', items: [{ path: '/d/a.pdf' }, { path: '/d/b.docx' }, { path: '/d/c.txt' }] },
    { folder: 'Images', reason: 'kind', items: [{ path: '/d/x.jpg' }, { path: '/d/y.png' }] },
    { folder: 'PDFs', reason: 'kind', items: [{ path: '/d/z.pdf' }] }
  ],
  stays: [{ path: '/d/odd.xyz' }]
};

test('an untouched Tidy plan moves every proposed file', () => {
  const m = O.tidyMoves(plan, { offGroups: new Set(), offItems: new Set(), names: {} });
  assert.strictEqual(m.length, 6);
  assert.deepStrictEqual(m[0], { source: '/d/a.pdf', folder: 'Project Alpha' });
  assert.deepStrictEqual(O.tidyFolders(m), ['Project Alpha', 'Images', 'PDFs']);
});

test('switched-off groups and files stay; a renamed group moves into its new name', () => {
  const m = O.tidyMoves(plan, { offGroups: new Set([2]), offItems: new Set(['/d/b.docx']), names: { 1: ' Photos ' } });
  assert.deepStrictEqual(m.map((x) => x.source), ['/d/a.pdf', '/d/c.txt', '/d/x.jpg', '/d/y.png']);
  assert.strictEqual(m[2].folder, 'Photos');
});

test('two groups renamed alike share one folder (any case)', () => {
  const m = O.tidyMoves(plan, { offGroups: new Set(), offItems: new Set(), names: { 2: 'images' } });
  assert.deepStrictEqual(O.tidyFolders(m), ['Project Alpha', 'Images']);
});

test('a group that moves something needs a valid name; one that moves nothing does not', () => {
  assert.deepStrictEqual(O.tidyProblems(plan, { offGroups: new Set(), offItems: new Set(), names: { 0: '' } }).map((p) => p.index), [0]);
  assert.deepStrictEqual(O.tidyProblems(plan, { offGroups: new Set([0]), offItems: new Set(), names: { 0: '' } }), []);
  assert.deepStrictEqual(O.tidyProblems(plan, { offGroups: new Set(), offItems: new Set(['/d/z.pdf']), names: { 2: '../x' } }), []);
  assert.strictEqual(O.tidyProblems(plan, { offGroups: new Set(), offItems: new Set(), names: { 1: '.cache' } }).length, 1);
});

test('a narrowed tree becomes a tree Smart Folder; a tree that is not narrowed does not', () => {
  assert.strictEqual(O.treeSmart({ by: 'folder', branch: '', words: '  ' }), null);
  assert.deepStrictEqual(O.treeSmart({ by: 'folder', branch: 'Payroll', words: 'plan' }), { name: 'Payroll · plan', tree: { by: 'folder', branch: 'Payroll', words: 'plan' } });
  // the tree names kinds; the engine wants their ids
  assert.deepStrictEqual(O.treeSmart({ by: 'kind', branch: 'Sheets', words: '' }).tree, { by: 'kind', branch: 'sheet', words: '' });
  assert.deepStrictEqual(O.treeSmart({ by: 'label', branch: 'No tag', words: '' }).tree, { by: 'label', branch: 'No tag', words: '' });
});

test('Strom Mind views become meaning Smart Folders', () => {
  assert.deepStrictEqual(O.meaningSmart({ kind: 'ask', q: 'invoices from Example Ltd' }), { name: 'invoices from Example Ltd', meaning: { q: 'invoices from Example Ltd' } });
  assert.deepStrictEqual(O.meaningSmart({ kind: 'entity', name: 'Project Alpha', entityName: 'Project Alpha', info: { id: 'e:project:alpha' } }).meaning, { entity: 'e:project:alpha' });
  assert.deepStrictEqual(O.meaningSmart({ kind: 'entity', name: 'Project Alpha', entityName: 'Project Alpha' }).meaning, { entity: 'Project Alpha' });
  assert.deepStrictEqual(O.meaningSmart({ kind: 'cluster', name: 'budget plan', clusterId: 'c:12' }).meaning, { cluster: 'c:12' });
  assert.strictEqual(O.meaningSmart(null), null);
});

test('a search by meaning becomes a Smart Folder that searches by meaning again; Find Similar does not', () => {
  assert.deepStrictEqual(O.meaningSmart({ kind: 'meaning', q: 'harbour budget' }), { name: 'harbour budget', meaning: { q: 'harbour budget', by: 'search' } });
  assert.strictEqual(O.meaningSmart({ kind: 'meaning', q: '' }), null);
  assert.strictEqual(O.meaningSmart({ kind: 'similar', path: '/Users/alice/Documents/Plan.txt' }), null);
});

test('a smart folder name that is taken gets a number', () => {
  assert.strictEqual(O.freeName('Invoices', [{ name: 'invoices' }, { name: 'Invoices 2' }]), 'Invoices 3');
  assert.strictEqual(O.freeName('New', []), 'New');
});

test('the Collect summary says what happens, what is left out, renamed and downloaded', () => {
  const s = O.collectSummary({ mode: 'copy', folder: 'Project Alpha', count: 3, skipped: 1,
    items: [{ renamed: true }, { cloud: true }, {}, { skip: 'no longer there' }] });
  assert.match(s, /^3 items will be copied into “Project Alpha”\. 1 left out\. 1 name taken: it gets a number\. 1 in iCloud only/);
  assert.match(O.collectSummary({ mode: 'link', target: '/x/Links', count: 1, items: [{}] }), /1 item will be linked into “Links”/);
  assert.match(O.collectSummary({ mode: 'move', count: 0, items: [] }), /Nothing can be collected/);
});
