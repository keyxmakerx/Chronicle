// cutscene_stage.test.mjs — which showing plays by itself when a page opens.

import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const { pickRecent, rowsOf, whoText, RECENT_MS, centreOf, hintLayout } = createRequire(import.meta.url)('../../static/js/widgets/cutscene_stage.js');

const NOW = Date.parse('2026-11-23T20:00:00Z');
const ago = (ms) => new Date(NOW - ms).toISOString();
const row = (id, shownMsAgo, extra) => ({ showingId: id, name: id, shownAt: ago(shownMsAgo), rewatchUntil: ago(-3600e3), watched: false, ...extra });

test('pickRecent plays the newest unwatched showing from the last two minutes', () => {
  const cases = [
    { name: 'nothing to play', rows: [], want: null },
    { name: 'not a list', rows: null, want: null },
    { name: 'just shown', rows: [row('a', 5000)], want: 'a' },
    { name: 'at the edge of two minutes', rows: [row('a', RECENT_MS)], want: 'a' },
    { name: 'too old to take over the screen', rows: [row('a', RECENT_MS + 1)], want: null },
    { name: 'already watched', rows: [row('a', 5000, { watched: true })], want: null },
    { name: 'stopped by the Director', rows: [row('a', 5000, { stopped: true })], want: null },
    { name: 'skips stopped to the next', rows: [row('a', 1000, { stopped: true }), row('b', 30000)], want: 'b' },
    { name: 'skips watched to the next', rows: [row('a', 1000, { watched: true }), row('b', 30000)], want: 'b' },
    { name: 'its time to watch again ran out', rows: [row('a', 5000, { rewatchUntil: ago(1) })], want: null },
    { name: 'an unreadable time never plays', rows: [row('a', 0, { shownAt: 'soon' })], want: null },
    { name: 'holding on a moment, long ago and watched', rows: [row('a', RECENT_MS * 10, { holding: true, watched: true })], want: 'a' },
    { name: 'holding beats a newer one already watched', rows: [row('b', 1000, { watched: true }), row('a', RECENT_MS * 5, { holding: true })], want: 'a' },
    { name: 'holding but stopped', rows: [row('a', 1000, { holding: true, stopped: true })], want: null },
    { name: 'holding past its window', rows: [row('a', 1000, { holding: true, rewatchUntil: ago(1) })], want: null }
  ];
  for (const c of cases) {
    const got = pickRecent(c.rows, NOW);
    assert.equal(got ? got.showingId : null, c.want, c.name);
  }
});

test('rowsOf reads a bare array or a {data, total} page', () => {
  assert.deepEqual(rowsOf([1]), [1]);
  assert.deepEqual(rowsOf({ data: [2], total: 1 }), [2]);
  assert.deepEqual(rowsOf(null), []);
  assert.deepEqual(rowsOf({}), []);
});

test('whoText says who else is answering', () => {
  assert.equal(whoText([], false), '');
  assert.equal(whoText(['Ana'], false), 'Ana is adding to the story\u2026');
  assert.equal(whoText(['Ana', 'Bo'], false), 'Ana and Bo are adding to the story\u2026');
  assert.equal(whoText(['Ana', 'Bo', 'Cy'], false), 'Ana, Bo and Cy are adding to the story\u2026');
  assert.equal(whoText(['Ana'], true), 'Ana is answering this one.');
});

test('whoText says they are rolling at a moment that asks for a roll', () => {
  assert.equal(whoText(['Tyne'], false, true), 'Tyne is rolling\u2026');
  assert.equal(whoText(['Tyne', 'Orrin'], false, true), 'Tyne and Orrin are rolling\u2026');
  assert.equal(whoText([], false, true), '');
});

test('centreOf is the middle of a box, and nothing for a hidden one', () => {
  assert.deepEqual(centreOf({ left: 100, top: 10, width: 40, height: 40 }), { x: 120, y: 30 });
  assert.equal(centreOf({ left: 0, top: 0, width: 0, height: 0 }), null);
  assert.equal(centreOf(null), null);
});

test('hintLayout keeps the note on screen with its arrow under the icon', () => {
  const cases = [
    { name: 'room on both sides', centre: { x: 800, y: 20 }, width: 260, vw: 1280, want: { left: 567, arrow: 229 } },
    { name: 'an icon near the right edge pulls the note back', centre: { x: 1270, y: 20 }, width: 260, vw: 1280, want: { left: 1012, arrow: 241 } },
    { name: 'a narrow window keeps the note inside it', centre: { x: 200, y: 20 }, width: 260, vw: 300, want: { left: 8, arrow: 188 } },
    { name: 'the arrow never leaves the note', centre: { x: 5, y: 20 }, width: 260, vw: 300, want: { left: 8, arrow: 10 } }
  ];
  for (const c of cases) assert.deepEqual(hintLayout(c.centre, c.width, c.vw), c.want, c.name);
});
