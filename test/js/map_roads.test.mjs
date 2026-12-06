// map_roads.test.mjs — pins the road's pure parts: the curve passes through
// every stop, the length and days come from the map's scale exactly as the
// Measure tool reads it, stops take the names of the pins they sit on, a stop
// dragged onto its neighbour is refused, and the kinds match the server's.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const js = (f) => path.join(here, '..', '..', 'internal', 'plugins', 'maps', 'static', 'js', f);

function load(file) {
  const saved = { window: globalThis.window, document: globalThis.document, module: globalThis.module };
  delete globalThis.window;
  delete globalThis.document;
  globalThis.module = { exports: {} };
  vm.runInThisContext(readFileSync(js(file), 'utf8'));
  const api = globalThis.module.exports;
  globalThis.module = saved.module;
  if (saved.window !== undefined) globalThis.window = saved.window;
  if (saved.document !== undefined) globalThis.document = saved.document;
  return api;
}

const R = load('map_roads.js');
const M = load('map_measure.js');
const S = load('map_shapes.js');

test('the curve passes through every stop', () => {
  const stops = [{ x: 10, y: 20 }, { x: 40, y: 30 }, { x: 80, y: 15 }, { x: 90, y: 60 }];
  const c = R.curve(stops, 8);
  stops.forEach((s, i) => {
    const p = c[i * 8];
    assert.ok(Math.abs(p.x - s.x) < 1e-9 && Math.abs(p.y - s.y) < 1e-9, `stop ${i} is on the curve`);
  });
  assert.deepEqual(R.curve(stops.slice(0, 2)), stops.slice(0, 2), 'two stops are a straight line');
});

test('the scale is read as the Measure tool reads it', () => {
  const scales = [
    { a: { x: 0, y: 0 }, b: { x: 50, y: 0 }, length: 100, unit: 'miles' },
    { a: { x: 10, y: 10 }, b: { x: 10, y: 60 }, length: 30, unit: 'km' },
    { a: { x: 0, y: 0 }, b: { x: 0, y: 0 }, length: 5, unit: 'miles' },
    { a: { x: 0, y: 0 }, b: { x: 10, y: 0 }, length: 5, unit: 'parsecs' },
    null
  ];
  scales.forEach((sc) => assert.equal(R.unitsPerPixel(sc, 2000, 1000), M.unitsPerPixel(sc, 2000, 1000)));
  assert.deepEqual(Object.keys(M.UNITS).sort(), ['feet', 'km', 'leagues', 'miles']);
});

test('length and days on foot from the scale', () => {
  // Half the map's width is 100 miles, so a straight road across all of it is 200.
  const scale = { a: { x: 0, y: 0 }, b: { x: 50, y: 0 }, length: 100, unit: 'miles' };
  const road = { drawing_type: 'road', points: [{ x: 0, y: 50 }, { x: 36, y: 50 }], text_content: "King's Road" };
  const r = R.readout(road, { mapW: 2000, mapH: 1000, scale, places: [] });
  assert.equal(r.distance, '72 miles');
  assert.equal(r.days, 'about 3 days on foot');
  const sea = R.readout(Object.assign({}, road, { drawing_type: 'sea_lane' }), { mapW: 2000, mapH: 1000, scale, places: [] });
  assert.equal(sea.distance, '72 miles');
  assert.equal(sea.days, '', 'a water route says only how far');
  const none = R.readout(road, { mapW: 2000, mapH: 1000, scale: null, places: [] });
  assert.equal(none.distance, '');
  assert.equal(none.days, '');
});

test('days are said in halves', () => {
  assert.equal(R.daysText(10), 'under a day on foot');
  assert.equal(R.daysText(24), 'about 1 day on foot');
  assert.equal(R.daysText(36), 'about 1½ days on foot');
  assert.equal(R.daysText(74), 'about 3 days on foot');
  assert.equal(R.daysText(0), '');
});

test('stops take the names of the pins they sit on', () => {
  const places = [
    { x: 10, y: 20, name: 'Oakhold' },
    { x: 40.5, y: 30, name: 'Millbrook' },
    { x: 80, y: 15, name: 'Harbor' },
    { x: 60, y: 60, name: 'Old Shrine' }
  ];
  const stops = [{ x: 10, y: 20 }, { x: 25, y: 28 }, { x: 40, y: 30 }, { x: 80, y: 15 }];
  assert.deepEqual(R.via(stops, places, 1000, 1000), ['Oakhold', 'Millbrook', 'Harbor']);
  const r = R.readout({ drawing_type: 'road', points: stops, text_content: "King's Road" }, { mapW: 1000, mapH: 1000, scale: null, places });
  assert.equal(R.summary(r), "King's Road · Oakhold → Millbrook → Harbor");
  assert.equal(R.summary(R.readout({ drawing_type: 'trail', points: stops }, { mapW: 1000, mapH: 1000, places: [] })), 'Trail');
});

test('a stop cannot be dragged onto its neighbour', () => {
  const pts = [{ x: 10, y: 10 }, { x: 20, y: 20 }, { x: 30, y: 10 }];
  assert.equal(R.moveStop(pts, 1, { x: 10.01, y: 10 }), null);
  assert.deepEqual(R.moveStop(pts, 1, { x: 25, y: 120 })[1], { x: 25, y: 100 }, 'kept on the map');
  assert.equal(R.moveStop(pts, 5, { x: 1, y: 1 }), null);
});

test('the kinds match the server and the shapes module', () => {
  const go = readFileSync(path.join(here, '..', '..', 'internal', 'plugins', 'maps', 'drawing_road.go'), 'utf8');
  const kinds = [...go.matchAll(/DrawingType\w+ = "(\w+)"/g)].map((m) => m[1]);
  assert.deepEqual(R.TYPES, kinds);
  assert.deepEqual(S.ROAD_TYPES, kinds);
  assert.match(go, new RegExp('MaxRoadStops = ' + R.MAX_STOPS + '\\b'));
  assert.match(go, new RegExp('MaxRoadNameRunes = ' + R.MAX_NAME + '\\b'));
  kinds.forEach((t) => assert.equal(S.fieldLabel(t), 'Name'));
});

test('a name sits halfway along and reads left to right', () => {
  const m = R.middleOf([{ x: 100, y: 0 }, { x: 0, y: 0 }]);
  assert.equal(m.x, 50);
  assert.ok(Math.abs(m.angle) < 1e-9, 'a road drawn right to left still reads left to right');
});

test('the name goes on the longest leg, never on a stop', () => {
  const stops = [{ x: 0, y: 0 }, { x: 10, y: 0 }, { x: 100, y: 0 }];
  const c = R.curve(stops);
  const m = R.middleOf(R.longestLeg(c, stops.length));
  assert.ok(m.x > 40 && m.x < 70, 'the middle of the long leg, not the stop at 10: ' + m.x);
  assert.deepEqual(R.longestLeg(stops.slice(0, 2), 2), stops.slice(0, 2));
});
