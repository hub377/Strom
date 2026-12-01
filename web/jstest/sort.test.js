// node --test web/jstest/sort.test.js   How the folder list orders its rows (web/static/sort.js).
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const Sort = require('../static/sort.js');

const DAY = 86400000;
const rows = () => [
  { name: 'b.txt', isDir: false, mtime: 5 * DAY, size: 10 },
  { name: 'Archive', isDir: true, mtime: 1 * DAY, size: 0 },
  { name: 'a.txt', isDir: false, mtime: 9 * DAY, size: 30 },
  { name: 'Zeta', isDir: true, mtime: 7 * DAY, size: 0 },
  { name: 'c.txt', isDir: false, mtime: 3 * DAY, size: 20 }
];
const names = (arr) => arr.map((e) => e.name);

test('by name, folders on top (the old order stays the default)', () => {
  assert.deepStrictEqual(names(Sort.sortEntries(rows(), { col: 'name', dir: 1, foldersFirst: true })),
    ['Archive', 'Zeta', 'a.txt', 'b.txt', 'c.txt']);
});

test('date modified, newest first, folders on top', () => {
  assert.deepStrictEqual(names(Sort.sortEntries(rows(), { col: 'mtime', dir: -1, foldersFirst: true })),
    ['Zeta', 'Archive', 'a.txt', 'b.txt', 'c.txt']);
});

test('date modified, newest first, folders mixed in with files', () => {
  assert.deepStrictEqual(names(Sort.sortEntries(rows(), { col: 'mtime', dir: -1, foldersFirst: false })),
    ['a.txt', 'Zeta', 'b.txt', 'c.txt', 'Archive']);
});

test('date modified, oldest first, folders mixed in with files', () => {
  assert.deepStrictEqual(names(Sort.sortEntries(rows(), { col: 'mtime', dir: 1, foldersFirst: false })),
    ['Archive', 'c.txt', 'b.txt', 'Zeta', 'a.txt']);
});

test('by name without folders on top interleaves folders and files', () => {
  assert.deepStrictEqual(names(Sort.sortEntries(rows(), { col: 'name', dir: 1, foldersFirst: false })),
    ['a.txt', 'Archive', 'b.txt', 'c.txt', 'Zeta']);
});

test('equal dates fall back to the name, in both directions the same way', () => {
  const same = [{ name: 'y', mtime: 1 }, { name: 'x', mtime: 1 }, { name: 'z', mtime: 2 }];
  assert.deepStrictEqual(names(Sort.sortEntries(same, { col: 'mtime', dir: -1, foldersFirst: false })), ['z', 'x', 'y']);
  assert.deepStrictEqual(names(Sort.sortEntries(same, { col: 'mtime', dir: 1, foldersFirst: false })), ['x', 'y', 'z']);
});

test('a missing date sorts as the oldest, not as NaN chaos', () => {
  const arr = [{ name: 'a', mtime: 5 }, { name: 'b' }, { name: 'c', mtime: 9 }];
  assert.deepStrictEqual(names(Sort.sortEntries(arr, { col: 'mtime', dir: -1, foldersFirst: false })), ['c', 'a', 'b']);
});

test('sorting returns a new array and leaves the input alone', () => {
  const r = rows(), before = names(r);
  const out = Sort.sortEntries(r, { col: 'mtime', dir: -1, foldersFirst: false });
  assert.notStrictEqual(out, r);
  assert.deepStrictEqual(names(r), before);
});

test('a date column starts newest first, every other column A to Z', () => {
  assert.strictEqual(Sort.firstDir('mtime'), -1);
  assert.strictEqual(Sort.firstDir('name'), 1);
  assert.strictEqual(Sort.firstDir('size'), 1);
});

test('direction labels speak dates for the date column', () => {
  assert.deepStrictEqual(Sort.dirLabels('mtime'), { asc: 'Oldest First', desc: 'Newest First' });
  assert.deepStrictEqual(Sort.dirLabels('name'), { asc: 'Ascending', desc: 'Descending' });
});

test('injected name comparer and size are used', () => {
  const arr = [{ name: 'x2', size: 1 }, { name: 'x10', size: 1 }, { name: 'x1', size: 5 }];
  const natural = new Intl.Collator('en', { numeric: true, sensitivity: 'base' });
  assert.deepStrictEqual(names(Sort.sortEntries(arr, { col: 'name', dir: 1, compareNames: (a, b) => natural.compare(a.name, b.name) })), ['x1', 'x2', 'x10']);
  assert.deepStrictEqual(names(Sort.sortEntries(arr, { col: 'size', dir: -1, sizeOf: (e) => e.size, compareNames: (a, b) => natural.compare(a.name, b.name) })), ['x1', 'x2', 'x10']);
});
