// map_hex_thumb.test.mjs -- what a picture-less hex map's small picture is
// drawn from (internal/plugins/maps/static/js/map_hex_thumb.js): the painted
// area only, from the viewer's own read, with odd rows still offset.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const { hexPictureData } = createRequire(import.meta.url)('../../internal/plugins/maps/static/js/map_hex_thumb.js');

test('the picture is cut to the painted hexes and keeps the odd rows offset', () => {
  const d = hexPictureData({ art: 'realistic', cells: [
    { col: 4, row: 3, terrain: 'forest' },
    { col: 6, row: 5, terrain: 'water', river: 3, name: 'Ford' },
    { col: 9, row: 9 }, // explored, nothing painted
  ] });
  assert.equal(d.cols, 3);
  assert.equal(d.rows, 4, 'row 3 moves to row 1, not 0, so it stays an odd row');
  assert.equal(d.art, 'realistic');
  assert.deepEqual(Object.keys(d.after).sort(), ['0,1', '2,3']);
  assert.equal(d.after['0,1'].terrain, 'forest');
  assert.equal(d.after['2,3'].river, 3);
  assert.equal(d.after['2,3'].name, 'Ford');
});

test('nothing painted, a hidden layer or a bad answer keeps the stand-in', () => {
  for (const view of [null, {}, { cells: [] }, { cells: [{ col: 1, row: 1 }] }, { hidden: true, cells: [{ col: 0, row: 0, terrain: 'plains' }] }]) {
    assert.equal(hexPictureData(view), null);
  }
});
