// The header picture's fit of a saved crop: the whole crop shows, centred,
// and a crop that no longer matches the picture falls back to a plain crop.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const reg = {};
vm.runInNewContext(fs.readFileSync(new URL('../../static/js/widgets/picture_crop.js', import.meta.url), 'utf8'), {
  Chronicle: { register: (n, impl) => { reg[n] = impl; } },
});
const w = reg['picture-crop'];

// A 1000x2000 portrait shown at scale 0.5, centred on the work surface; the
// crop is its top half's middle (the head), 600x700 picture pixels.
const place = { img: { x: 550, y: 550, s: 0.5 }, fr: { x: 550, y: 225, w: 300, h: 350 } };

test('the saved crop is read in picture pixels', () => {
  const c = w._cropOf(place, 1000, 2000);
  assert.deepEqual({ ...c }, { x: 500, y: 350, w: 600, h: 700 });
});

test('a crop mostly off the picture is not used', () => {
  assert.equal(w._cropOf(place, 300, 300), null);
  assert.equal(w._cropOf({ img: { x: 1, y: 1 } }, 1000, 2000), null);
  assert.equal(w._cropOf(place, 0, 0), null);
});

test('the whole crop fits the wide box, centred, with no gap the picture can cover', () => {
  const c = w._cropOf(place, 1000, 2000);
  const p = w._layout(c, 1000, 2000, 800, 224);
  const d = 224 / 700;
  assert.ok(Math.abs(p.h - 2000 * d) < 1e-9);
  // The crop's top and bottom land on the box's edges.
  assert.ok(Math.abs(p.y + (350 - 350) * d) < 1e-9 && Math.abs(p.y) < 1e-9);
  // The picture is narrower than the box, so it sits centred on the crop.
  assert.ok(Math.abs(p.x - (400 - 500 * d)) < 1e-9);
});

test('a wide picture is slid so no gap opens on a side it covers', () => {
  // 4000x1000, crop at its far left edge.
  const c = { x: 300, y: 500, w: 600, h: 600 };
  const p = w._layout(c, 4000, 1000, 800, 224);
  assert.equal(p.x, 0);
});

test('a Hero stage save on this page brings its new crop; a token-only or other page save does not', () => {
  const framing = { v: 1, frame: 'none', picture: { aspect: 'portrait', place } };
  assert.deepEqual(w._savedPlace({ entityId: 'e1', patch: { token_framing: framing } }, 'e1'), place);
  assert.deepEqual(JSON.parse(JSON.stringify(w._savedPlace({ entityId: 'e1', patch: { token_framing: JSON.stringify(framing) } }, 'e1'))), place);
  assert.equal(w._savedPlace({ entityId: 'e2', patch: { token_framing: framing } }, 'e1'), null);
  assert.equal(w._savedPlace({ entityId: 'e1', patch: { token_framing: { v: 1, frame: 'fire' } } }, 'e1'), null);
  assert.equal(w._savedPlace({ entityId: 'e1', patch: { token_looks: [] } }, 'e1'), null);
  assert.equal(w._savedPlace({ entityId: 'e1', patch: { token_framing: framing } }, ''), null);
});
