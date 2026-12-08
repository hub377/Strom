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

// ---- Tidy with Finder tags (DESIGN §22.5)
const tagging = {
  tags: [
    { name: 'Project Alpha', color: 'none', reason: 'topic', count: 3, add: 3 },
    { name: 'PDFs', color: 'none', reason: 'kind', count: 2, add: 2 },
    { name: '2021', color: 'none', reason: 'year', count: 2, add: 1 },
    { name: 'Image', color: 'red', reason: 'kind', count: 1, add: 0, exists: true }
  ],
  files: [
    { path: '/d/a.pdf', name: 'a.pdf', tags: ['Project Alpha', 'PDFs', '2021'], own: ['Keep'] },
    { path: '/d/b.pdf', name: 'b.pdf', tags: ['Project Alpha', 'PDFs'], has: ['2021'], own: ['2021'] },
    { path: '/d/c.txt', name: 'c.txt', tags: ['Project Alpha'] },
    { path: '/d/x.jpg', name: 'x.jpg', tags: [], has: ['Image'], own: ['Image'] }
  ]
};
const noEdit = () => ({ offItems: new Set(), offTags: new Set(), tagNames: {}, colors: {} });

test('an untouched tag plan writes every proposed tag a file has not got', () => {
  const w = O.tagWrites(tagging, noEdit());
  assert.deepStrictEqual(w.map((x) => [x.source, x.tags.map((t) => t.name)]), [
    ['/d/a.pdf', ['Project Alpha', 'PDFs', '2021']],
    ['/d/b.pdf', ['Project Alpha', 'PDFs']],
    ['/d/c.txt', ['Project Alpha']]
  ]);
  assert.strictEqual(w[0].tags[0].color, 'none');
  assert.strictEqual(O.tagSummary(w), 'Adds 3 tags to 3 files');
  assert.strictEqual(O.topTag(w), 'Project Alpha');
  assert.strictEqual(O.topTag(w, ['2021', 'Project Alpha']), '2021');
});

test('a tag a file has already is never written again (any case), so it keeps its colour', () => {
  const e = noEdit(); e.tagNames[0] = 'keep';
  const w = O.tagWrites(tagging, e);
  assert.deepStrictEqual(w.find((x) => x.source === '/d/a.pdf').tags.map((t) => t.name), ['PDFs', '2021']);
  assert.deepStrictEqual(w.find((x) => x.source === '/d/c.txt').tags.map((t) => t.name), ['keep']);
});

test('dropping a tag, switching off a file and picking a colour', () => {
  const e = noEdit(); e.offTags.add(1); e.offItems.add('/d/c.txt'); e.colors[0] = 'green';
  const w = O.tagWrites(tagging, e);
  assert.deepStrictEqual(w.map((x) => x.source), ['/d/a.pdf', '/d/b.pdf']);
  assert.deepStrictEqual(w[0].tags, [{ name: 'Project Alpha', color: 'green' }, { name: '2021', color: 'none' }]);
  const c = O.tagCounts(tagging, e);
  assert.deepStrictEqual(c[0], { count: 2, add: 2 });
  assert.deepStrictEqual(c[1], { count: 0, add: 0 });
  assert.deepStrictEqual(c[2], { count: 2, add: 1 });
});

test('two tags renamed alike become one tag with the first real colour', () => {
  const e = noEdit(); e.tagNames[1] = 'project alpha'; e.colors[1] = 'blue';
  const fin = O.tagFinal(tagging, e);
  assert.strictEqual(fin.list.length, 3);
  assert.deepStrictEqual(fin.list[0], { name: 'Project Alpha', color: 'blue', indexes: [0, 1] });
  const w = O.tagWrites(tagging, e);
  assert.deepStrictEqual(w[0].tags.map((t) => t.name), ['Project Alpha', '2021']);
});

test('a renamed tag goes on the files that had the old one too; they keep theirs', () => {
  const e = noEdit(); e.tagNames[3] = 'Photos';
  const w = O.tagWrites(tagging, e);
  assert.deepStrictEqual(w.find((x) => x.source === '/d/x.jpg').tags, [{ name: 'Photos', color: 'red' }]);
  const { all, add } = O.fileTags(tagging.files[3], O.tagFinal(tagging, noEdit()));
  assert.deepStrictEqual([all.length, add.length], [1, 0]);
});

test('tag names: not empty, one line, not too long', () => {
  assert.strictEqual(O.tagProblem('Project Alpha'), '');
  assert.strictEqual(O.tagProblem('  '), 'Enter a tag name');
  assert.match(O.tagProblem('a\nb'), /line break/);
  assert.match(O.tagProblem('x'.repeat(256)), /255/);
  const e = noEdit(); e.tagNames[2] = ''; e.tagNames[1] = ''; e.offTags.add(1);
  assert.deepStrictEqual(O.tagProblems(tagging, e).map((p) => p.index), [2]);
  assert.strictEqual(O.tagWrites(tagging, e).some((w) => w.tags.some((t) => t.name === '')), false);
  assert.strictEqual(O.tagSummary([]), 'No tags will be added.');
});
