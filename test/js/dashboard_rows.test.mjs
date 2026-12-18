// dashboard_rows.test.mjs - a dashboard row marks a column with nothing in it and
// gives a lone remaining column the whole row.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'static/js/page_sides.js'), 'utf8');

function el(kids = []) {
  const cls = new Set();
  return { children: kids, classList: { toggle: (c, on) => (on ? cls.add(c) : cls.delete(c)), has: (c) => cls.has(c) } };
}

function run(rows) {
  const listeners = {};
  const doc = {
    readyState: 'complete',
    getElementById: () => null,
    querySelectorAll: (sel) => (sel === '.block-row' ? rows : []),
    addEventListener: (n, f) => { listeners[n] = f; },
  };
  const win = { addEventListener() {}, requestAnimationFrame: (f) => f(), Chronicle: {} };
  const ctx = {
    document: doc,
    window: win,
    requestAnimationFrame: (f) => f(),
    MutationObserver: class { observe() {} },
    WeakSet,
  };
  vm.runInNewContext(src, ctx);
}

test('a row with one drawn column and one empty one marks both', () => {
  const empty = el(), full = el([{}]);
  const row = el([empty, full]);
  row.children = [empty, full];
  run([row]);
  assert.equal(empty.classList.has('col-void'), true);
  assert.equal(full.classList.has('col-void'), false);
  assert.equal(row.classList.has('row-solo'), true);
});

test('a row whose columns all drew keeps its widths', () => {
  const a = el([{}]), b = el([{}]);
  const row = el([a, b]);
  row.children = [a, b];
  run([row]);
  assert.equal(row.classList.has('row-solo'), false);
  assert.equal(a.classList.has('col-void'), false);
});

test('a single-column row is not marked solo', () => {
  const a = el([{}]);
  const row = el([a]);
  row.children = [a];
  run([row]);
  assert.equal(row.classList.has('row-solo'), false);
});
