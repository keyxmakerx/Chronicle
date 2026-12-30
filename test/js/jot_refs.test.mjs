// jot_refs.test.mjs: the jot panel says how many Journal notes link to a page
// only when some do. notes.js is a browser IIFE, so its drawing function is
// taken out of the source and run against a stand-in box.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const src = readFileSync(join(root, 'static/js/widgets/notes.js'), 'utf8');
const start = src.indexOf('function renderRefs(');
const fn = src.slice(start, src.indexOf('\n    }\n', start) + 6);

function draw(refs) {
  const parts = {};
  const box = { hidden: true, querySelector: (s) => (parts[s] ||= {}) };
  const Chronicle = { escapeAttr: String, escapeHtml: String };
  new Function('refsBox', 'state', 'Chronicle', 'journalUrl', 'entityId', 'REF_CAP', fn + 'renderRefs();')(
    box, { refs }, Chronicle, () => '/j', 'e1', 12);
  return { box, parts };
}

test('the line is hidden at zero and shown otherwise', () => {
  assert.equal(draw([]).box.hidden, true);
  const one = draw([{ id: 'n1', title: 'Gate' }]);
  assert.equal(one.box.hidden, false);
  assert.equal(one.parts['.jot-refs-noun'].textContent, 'Journal note references this page');
});

test('the line starts hidden, so zero never flashes before the answer', () => {
  assert.match(src, /<details class="jot-refs" hidden>/);
});
