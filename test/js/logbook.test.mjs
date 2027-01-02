// logbook.test.mjs: the logbook's pure parts: which night is being read, where
// the marker sits on the rail, and when the rail scrolls to keep a row in view.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'internal', 'plugins', 'sessions', 'static', 'js', 'logbook.js'), 'utf8');
const sandbox = { module: { exports: {} } };
vm.runInNewContext(src, sandbox);
const L = sandbox.module.exports;
const J = (x) => JSON.parse(JSON.stringify(x));

test('reading: the last night at or above the line, and how far through it', () => {
  const cases = [
    { name: 'at the top', tops: [40, 440, 840], end: 1000, atEnd: false, want: { index: 0, part: 0 } },
    { name: 'landed on the second', tops: [-390, 10, 410], end: 600, atEnd: false, want: { index: 1, part: 0 } },
    { name: 'halfway through the second', tops: [-590, -190, 210], end: 400, atEnd: false, want: { index: 1, part: 0.5 } },
    { name: 'inside the last', tops: [-900, -500, -90], end: 110, atEnd: false, want: { index: 2, part: 0.5 } },
    { name: 'the end of the page is the last night', tops: [-200, 200, 600], end: 700, atEnd: true, want: { index: 2, part: 0 } },
    { name: 'no nights', tops: [], end: 0, atEnd: false, want: { index: -1, part: 0 } },
  ];
  for (const c of cases) assert.deepEqual(J(L.reading(c.tops, c.end, c.atEnd, 10)), c.want, c.name);
});

test('readingLine: near the end every short night gets its turn', () => {
  // 1000 tall, three short nights stopping at 700, 800 and 900 when fully scrolled.
  const at = (left) => {
    const tops = [-600, 700, 800, 900].map((y) => y + left);
    return L.reading(tops, 1000 + left, left === 0, L.readingLine(10, 900, left, 1000)).index;
  };
  assert.deepEqual([1000, 200, 90, 40, 0].map(at), [0, 0, 1, 2, 3]);
  assert.equal(L.readingLine(10, 900, 1000, 1000), 10, 'far from the end the line stays put');
  assert.equal(L.readingLine(10, -300, 0, 1000), 10, 'a long last night needs no help');
  assert.equal(L.readingLine(10, 900, 0, 0), 10, 'a page that does not scroll');
});

test('markTop: slides between dots under full motion, steps under calm and off', () => {
  const stops = [0, 104, 208];
  assert.equal(L.markTop(stops, { index: 1, part: 0.5 }, 'full'), 156);
  assert.equal(L.markTop(stops, { index: 1, part: 0.5 }, 'calm'), 104);
  assert.equal(L.markTop(stops, { index: 1, part: 0.5 }, 'off'), 104);
  assert.equal(L.markTop(stops, { index: 2, part: 0.9 }, 'full'), 208, 'the last night has nowhere to slide to');
  assert.equal(L.markTop([], { index: -1, part: 0 }, 'full'), 0);
});

test('keepInView: moves only when the row is outside', () => {
  assert.equal(L.keepInView(0, 300, 100, 150, 24), 0);
  assert.equal(L.keepInView(0, 300, 290, 340, 24), 64);
  assert.equal(L.keepInView(200, 300, 100, 150, 24), 76);
  assert.equal(L.keepInView(50, 300, 10, 60, 24), 0);
});

test('motionOf: reduced motion is always off', () => {
  assert.equal(L.motionOf(null, false), 'full');
  assert.equal(L.motionOf('calm', false), 'calm');
  assert.equal(L.motionOf(null, true), 'off');
});
