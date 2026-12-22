// map_hexes.test.mjs — pins the hex module's pure parts: the hex maths against
// vectors produced by the approved mockup's own functions (the same vectors the
// Go tests use), path building (one path however many hexes), the request
// batching the server's cap needs, and the partial-update merge that keeps a
// paint stroke from touching a name; and the terrain art's pure parts in
// map_hex_art.js (pieces, folders, zoom steps, the tile cache).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const jsDir = path.join(here, '..', '..', 'internal', 'plugins', 'maps', 'static', 'js');

function load(file = 'map_hexes.js') {
  const src = readFileSync(path.join(jsDir, file), 'utf8');
  const saved = { window: globalThis.window, document: globalThis.document, module: globalThis.module };
  delete globalThis.window;
  delete globalThis.document;
  globalThis.module = { exports: {} };
  vm.runInThisContext(src);
  const api = globalThis.module.exports;
  globalThis.module = saved.module;
  if (saved.window !== undefined) globalThis.window = saved.window;
  if (saved.document !== undefined) globalThis.document = saved.document;
  return api;
}
// map_hexes.js reads the shared look from the global map_hex_look.js sets.
const Look = load('map_hex_look.js');
const H = load();
const A = load('map_hex_art.js');
const near = (a, b, eps = 1e-9) => assert.ok(Math.abs(a - b) < eps, `${a} !~ ${b}`);

test('geometry matches the mockup: gridSize 60 over 1000 x 700', () => {
  const g = H.geometry(60, 1000, 700);
  near(g.r, 30);
  near(g.w, 51.96152422706631);
  assert.equal(g.cols, 21);
  assert.equal(g.rows, 17);
});

test('the field never exceeds the server\'s 400 hexes per axis', () => {
  assert.equal(H.MAX_HEX_AXIS, 400);
  const tall = H.geometry(10, 1000, 100000);
  assert.ok(tall.rows <= 400, `rows ${tall.rows}`);
  assert.equal(tall.rows, 400);
  const wide = H.geometry(10, 100000, 1000);
  assert.ok(wide.cols <= 400, `cols ${wide.cols}`);
  assert.equal(H.hexAt(tall, 0, 1.5 * tall.r * 450), null);
});

test('grid size is relative to the map width', () => {
  const small = H.geometry(60, 1000, 700);
  const big = H.geometry(60, 4000, 2800);
  near(big.r, small.r * 4);
  assert.equal(big.cols, small.cols);
});

test('hex centres, odd rows shifted right', () => {
  const g = H.geometry(60, 1000, 700);
  const vectors = [
    [0, 0, 0, 0], [1, 0, 51.96152422706631, 0], [0, 1, 25.980762113533157, 45],
    [3, 2, 155.88457268119893, 90], [6, 7, 337.749907475931, 315],
  ];
  for (const [c, r, x, y] of vectors) {
    const got = H.center(g, c, r);
    near(got[0], x); near(got[1], y);
  }
});

test('offset to cube', () => {
  const vectors = [
    [0, 0, [0, 0, 0]], [1, 0, [1, -1, 0]], [0, 1, [0, -1, 1]], [1, 1, [1, -2, 1]],
    [5, 4, [3, -7, 4]], [7, 9, [3, -12, 9]], [3, 2, [2, -4, 2]], [0, 5, [-2, -3, 5]], [10, 10, [5, -15, 10]],
  ];
  for (const [c, r, want] of vectors) assert.deepEqual(H.cubeOf(c, r), want, `${c},${r}`);
});

test('distance', () => {
  const v = [
    [[0, 0], [3, 0], 3], [[0, 0], [0, 3], 3], [[2, 2], [5, 6], 5], [[1, 1], [4, 1], 3],
    [[4, 3], [4, 3], 0], [[0, 0], [1, 1], 2], [[0, 1], [0, 0], 1],
  ];
  for (const [a, b, want] of v) {
    assert.equal(H.distance({ col: a[0], row: a[1] }, { col: b[0], row: b[1] }), want);
    assert.equal(H.distance({ col: b[0], row: b[1] }, { col: a[0], row: a[1] }), want);
  }
});

test('point to hex, including outside the field', () => {
  const g = H.geometry(60, 1000, 700);
  const v = [
    [0, 0, 0, 0], [10, 5, 0, 0], [26, 0, 1, 0], [27, 10, 1, 0], [40, 20, 1, 0], [100, 80, 2, 2],
    [250.5, 300.25, 4, 7], [500, 400, 9, 9], [999, 699, 19, 16], [-5, -5, 0, 0], [1020, 10, 20, 0],
    [15, 45, 0, 1], [60, 60, 1, 1], [33.3, 77.7, 1, 2],
  ];
  for (const [x, y, c, r] of v) assert.deepEqual(H.hexAt(g, x, y), { col: c, row: r }, `${x},${y}`);
  for (const [x, y] of [[-200, 10], [10, -200], [5000, 10], [10, 5000]]) assert.equal(H.hexAt(g, x, y), null);
  assert.equal(H.hexAt(H.geometry(0, 1000, 700), 10, 10), null);
});

test('every hex centre resolves to its own hex', () => {
  const g = H.geometry(60, 1000, 700);
  for (let r = 0; r < g.rows; r++) {
    for (let c = 0; c < g.cols; c++) {
      const p = H.center(g, c, r);
      assert.deepEqual(H.hexAt(g, p[0], p[1]), { col: c, row: r });
    }
  }
});

test('hexLine matches the mockup and has no gaps', () => {
  const line = H.hexLine({ col: 0, row: 0 }, { col: 4, row: 3 }).map((h) => `${h.col},${h.row}`);
  assert.deepEqual(line, ['0,0', '1,0', '1,1', '2,1', '3,2', '4,2', '4,3']);
  for (let i = 1; i < line.length; i++) {
    const a = line[i - 1].split(',').map(Number), b = line[i].split(',').map(Number);
    assert.equal(H.distance({ col: a[0], row: a[1] }, { col: b[0], row: b[1] }), 1);
  }
  assert.deepEqual(H.hexLine({ col: 2, row: 2 }, { col: 2, row: 2 }), [{ col: 2, row: 2 }]);
});

test('a terrain kind is one path however many hexes it has', () => {
  const g = H.geometry(60, 1000, 700);
  const cells = [];
  for (let i = 0; i < 50; i++) cells.push({ col: i % 10, row: Math.floor(i / 10) });
  const d = H.cellsPath(g, cells);
  assert.equal((d.match(/M/g) || []).length, 50);
  assert.equal((d.match(/Z/g) || []).length, 50);
  assert.equal(H.cellsPath(g, []), '');
});

test('the line grid has one outline per hex of the field', () => {
  const g = H.geometry(60, 1000, 700);
  assert.equal((H.linesPath(g).match(/M/g) || []).length, g.cols * g.rows);
});

test('roads link neighbouring road hexes once, and a lone road hex is a dot', () => {
  const g = H.geometry(60, 1000, 700);
  // A straight run along row 2, then a branch down to row 3.
  const run = [{ col: 1, row: 2 }, { col: 2, row: 2 }, { col: 3, row: 2 }, { col: 3, row: 3 }];
  const d = H.roadPath(g, run);
  const links = (d.match(/L/g) || []).length;
  // (1,2)-(2,2), (2,2)-(3,2), and (3,2) to (3,3) which is its lower-left? either way each pair once.
  assert.equal(links, 3);
  assert.match(H.roadPath(g, [{ col: 5, row: 5 }]), /h0\.01/);
  assert.equal(H.roadPath(g, []), '');
});

test('requests are split at the server cap', () => {
  const entries = Array.from({ length: 1201 }, (_, i) => ({ col: i, row: 0, terrain: 'forest' }));
  const out = H.batches(entries);
  assert.deepEqual(out.map((b) => b.cells.length), [500, 500, 201]);
  assert.equal(H.batches([]).length, 0);
});

test('a later change to a hex merges into the queued one and keeps unrelated fields', () => {
  const stroke = { col: 1, row: 1, terrain: 'forest' };
  const rename = H.mergeEntry(stroke, { name: 'Port' });
  assert.deepEqual(rename, { col: 1, row: 1, terrain: 'forest', name: 'Port' });
  // The later value wins, including an explicit clear.
  assert.deepEqual(H.mergeEntry(rename, { terrain: null }), { col: 1, row: 1, terrain: null, name: 'Port' });
  // A paint stroke alone never carries name or notes.
  const only = H.mergeEntry({ col: 2, row: 2 }, { terrain: 'hills' });
  assert.equal('name' in only, false);
  assert.equal('notes' in only, false);
});

test('the palette matches the server allowlist', () => {
  assert.deepEqual(
    H.TERRAINS.map((t) => t[0]),
    ['plains', 'forest', 'hills', 'mountain', 'water', 'swamp', 'desert', 'snow',
      'jungle', 'farmland', 'scrub', 'badlands', 'waste', 'volcanic', 'coast', 'deep', 'ice', 'cavern', 'town', 'road'],
  );
  // Every filled terrain has an icon; road is a line.
  for (const [id] of H.TERRAINS) assert.equal(id === 'road' ? !H.SIMPLE[id] : !!H.SIMPLE[id], true, id);
});

// ---- Hexes pinned to a picture ----

test('anchored geometry matches the Go golden vectors (box 400 x 300 at 100,50 on a 1000 x 700 map)', () => {
  // The same field Go builds in map pixels, here built 1000 wide and scaled.
  const box = H.boxFromPoints([{ x: 10, y: 50 / 7 }, { x: 50, y: 50 / 7 + 300 / 7 }], 1000, 700);
  near(box.x, 100); near(box.y, 50); near(box.w, 400); near(box.h, 300);
  const L = H.layoutFor(80, box, 1000, 700);
  assert.equal(L.geo.cols, 13);
  assert.equal(L.geo.rows, 12);
  near(L.geo.r * L.xf.s, 16);
  const vectors = [
    [120, 60, 0, 0], [250, 200, 5, 6], [300, 100, 6, 1],
    [100, 50, null], [499, 349, null], [90, 50, null]
  ];
  for (const [x, y, col, row] of vectors) {
    const h = H.hexAtMap(L, x, y);
    if (col === null) assert.equal(h, null, `${x},${y}`);
    else assert.deepEqual(h, { col, row }, `${x},${y}`);
  }
});

test('point to hex inside a picture box, and nothing outside it', () => {
  const box = { x: 200, y: 100, w: 500, h: 400 };
  const L = H.layoutFor(100, box, 2000, 1500);
  // The first whole hex sits at the box's top-left corner, inset by half a hex.
  const c0 = H.center(L.geo, 0, 0);
  const mx = c0[0] * L.xf.s + L.xf.x, my = c0[1] * L.xf.s + L.xf.y;
  assert.deepEqual(H.hexAtMap(L, mx, my), { col: 0, row: 0 });
  assert.equal(H.hexAtMap(L, 150, 90), null, 'left of and above the picture');
  assert.equal(H.hexAtMap(L, 1500, 1200), null, 'far outside the picture');
  // Every hex stays inside the box.
  for (let row = 0; row < L.geo.rows; row++) {
    for (let col = 0; col < L.geo.cols; col++) {
      const c = H.center(L.geo, col, row);
      const x = c[0] * L.xf.s + L.xf.x, y = c[1] * L.xf.s + L.xf.y;
      const hw = L.geo.w * L.xf.s / 2, r = L.geo.r * L.xf.s;
      assert.ok(x - hw >= box.x - 1e-6 && x + hw <= box.x + box.w + 1e-6, `hex ${col},${row} spills sideways`);
      assert.ok(y - r >= box.y - 1e-6 && y + r <= box.y + box.h + 1e-6, `hex ${col},${row} spills vertically`);
    }
  }
});

test('resizing or moving the picture keeps every hex key', () => {
  const small = H.layoutFor(80, { x: 100, y: 50, w: 400, h: 300 }, 2000, 1500);
  const big = H.layoutFor(80, { x: 700, y: 400, w: 1200, h: 900 }, 2000, 1500);
  // The geometry is identical; only the transform differs.
  assert.deepEqual(small.geo, big.geo);
  near(big.xf.s, small.xf.s * 3);
  let seen = 0;
  for (let fx = 0.0123; fx <= 1; fx += 0.037) {
    for (let fy = 0.0117; fy <= 1; fy += 0.041) {
      const a = H.hexAtMap(small, 100 + fx * 400, 50 + fy * 300);
      const b = H.hexAtMap(big, 700 + fx * 1200, 400 + fy * 900);
      assert.deepEqual(a, b, `point ${fx.toFixed(3)},${fy.toFixed(3)}`);
      if (a) seen++;
    }
  }
  assert.ok(seen > 100, `only ${seen} points were inside the field`);
});

test('a whole-map layout is the plain geometry with no transform', () => {
  const L = H.layoutFor(60, null, 1000, 700);
  assert.deepEqual(L.xf, { x: 0, y: 0, s: 1 });
  assert.deepEqual(L.geo, H.geometry(60, 1000, 700));
  assert.deepEqual(H.hexAtMap(L, 250.5, 300.25), { col: 4, row: 7 });
});

test('a picture box is read from two corners in any order, and bad input is refused', () => {
  const ok = H.boxFromPoints([{ x: 60, y: 80 }, { x: 20, y: 30 }], 1000, 500);
  near(ok.x, 200); near(ok.y, 150); near(ok.w, 400); near(ok.h, 250);
  for (const bad of [null, [], [{ x: 1, y: 1 }], [{ x: 1, y: 1 }, { x: 1, y: 9 }], [{ x: 'a', y: 1 }, { x: 2, y: 2 }]]) {
    assert.equal(H.boxFromPoints(bad, 1000, 500), null);
  }
});

test('an anchored field is capped at 400 hexes an axis and never empty', () => {
  const g = H.anchoredGeometry(10, 1000, 100000);
  assert.equal(g.rows, 400);
  const tiny = H.anchoredGeometry(300, 100, 100);
  assert.ok(tiny.cols >= 1 && tiny.rows >= 1);
  assert.equal(H.anchoredGeometry(0, 1000, 700).cols, 0);
});

test('the transform string carries position and scale', () => {
  assert.equal(H.xfAttr({ x: 10, y: 20, s: 0.5 }), 'translate(10 20) scale(0.5)');
});

// ---- Fog of war and the party ----

const keyOf = (c) => `${c.col},${c.row}`;

test('neighbors: six hexes, odd rows shifted right, and the relation is symmetric', () => {
  const sets = (col, row) => H.neighbors(col, row).map(keyOf).sort();
  assert.deepEqual(sets(2, 2), ['1,1', '1,2', '1,3', '2,1', '2,3', '3,2']);
  assert.deepEqual(sets(2, 3), ['1,3', '2,2', '2,4', '3,2', '3,3', '3,4']);
  for (const [col, row] of [[5, 5], [4, 4], [0, 0], [3, 1]]) {
    for (const n of H.neighbors(col, row)) {
      assert.ok(H.neighbors(n.col, n.row).map(keyOf).includes(`${col},${row}`), `${col},${row} not a neighbour of ${keyOf(n)}`);
      assert.equal(H.distance({ col, row }, n), 1);
    }
  }
});

test('unexploredKeys: everything in the field the explored set lacks', () => {
  const g = { cols: 3, rows: 2 };
  assert.equal(H.unexploredKeys(g, {}).length, 6);
  const left = H.unexploredKeys(g, { '0,0': true, '2,1': true }).map(keyOf);
  assert.deepEqual(left, ['1,0', '2,0', '0,1', '1,1']);
  assert.deepEqual(H.unexploredKeys(g, { '0,0': true, '1,0': true, '2,0': true, '0,1': true, '1,1': true, '2,1': true }), []);
  assert.deepEqual(H.unexploredKeys({ cols: 0, rows: 0 }, {}), []);
});

test('fogPolygons: six corners per hex, through the transform and canvas scale', () => {
  const g = { r: 10, w: Math.sqrt(3) * 10, ox: 0, oy: 0, cols: 2, rows: 1 };
  const polys = H.fogPolygons(g, { x: 100, y: 50, s: 2 }, [{ col: 1, row: 0 }], 0.5, 0.25);
  assert.equal(polys.length, 1);
  assert.equal(polys[0].length, 12);
  // Hex (1,0) is centred at x = w; its top corner is r above that.
  near(polys[0][0], (100 + g.w * 2) * 0.5);
  near(polys[0][1], (50 + (0 - 10) * 2) * 0.25);
  assert.deepEqual(H.fogPolygons(g, { x: 0, y: 0, s: 1 }, [], 1, 1), []);
});

test('walkPoint: eased hex by hex, a hop between, arrives exactly', () => {
  const pts = [[0, 0], [100, 0], [100, 100]];
  const start = H.walkPoint(pts, 0, 170, 12);
  assert.deepEqual([start.x, start.y, start.done], [0, 0, false]);
  const mid = H.walkPoint(pts, 85, 170, 12);
  near(mid.x, 50); near(mid.y, -12); assert.equal(mid.done, false);
  const second = H.walkPoint(pts, 170 + 85, 170, 12);
  near(second.x, 100); near(second.y, 50 - 12);
  // Eased: a quarter of the way through a step is less than a quarter across.
  assert.ok(H.walkPoint(pts, 170 / 4, 170, 0).x < 25);
  for (const t of [340, 341, 10000]) {
    const end = H.walkPoint(pts, t, 170, 12);
    assert.deepEqual([end.x, end.y, end.done], [100, 100, true]);
  }
  // Before the start and a single point do not fail.
  assert.equal(H.walkPoint(pts, -50, 170, 12).x, 0);
  assert.deepEqual(H.walkPoint([[7, 9]], 500, 170, 12), { x: 7, y: 9, done: true });
});

test('revealSchedule: the hexes around each path hex, once, when the token gets there', () => {
  const g = { cols: 20, rows: 20 };
  const path = H.hexLine({ col: 5, row: 5 }, { col: 8, row: 5 });
  assert.equal(path.length, 4);
  const sched = H.revealSchedule(path, 170, g);
  const keys = sched.map(keyOf);
  assert.equal(new Set(keys).size, keys.length, 'a hex is scheduled once');
  // Each path hex and every neighbour of one is in the zone, nothing else.
  const want = new Set();
  for (const p of path) { want.add(keyOf(p)); H.neighbors(p.col, p.row).forEach((n) => want.add(keyOf(n))); }
  assert.deepEqual([...keys].sort(), [...want].sort());
  const at = Object.fromEntries(sched.map((s) => [keyOf(s), s.at]));
  assert.equal(at['5,5'], 85);
  // The last hex is already inside the zone of the one before it; only the land beyond waits for the final step.
  assert.equal(at['8,5'], 2 * 170 + 85);
  assert.equal(at['9,5'], 3 * 170 + 85);
  // A hex near the start comes out with the start, not later.
  assert.equal(at[keyOf(H.neighbors(5, 5)[0])], 85);
  // Clipped to the field at its corner.
  const corner = H.revealSchedule([{ col: 0, row: 0 }], 170, { cols: 3, rows: 3 });
  assert.ok(corner.every((c) => c.col >= 0 && c.row >= 0 && c.col < 3 && c.row < 3));
  assert.equal(corner.length, 3);
  // First placement: one hex, revealed at once.
  assert.equal(H.revealSchedule([{ col: 4, row: 4 }], 170, g)[0].at, 85);
});

test('fogBatches: the server\'s cap of 500, one direction per request', () => {
  assert.equal(H.BATCH_MAX, 500);
  const cells = Array.from({ length: 1201 }, (_, i) => ({ col: i, row: 0, terrain: 'x' }));
  for (const explored of [true, false]) {
    const out = H.fogBatches(cells, explored);
    assert.deepEqual(out.map((b) => b.cells.length), [500, 500, 201]);
    assert.ok(out.every((b) => b.explored === explored));
    // Only the position travels: a reveal never carries terrain or names.
    assert.deepEqual(Object.keys(out[0].cells[0]).sort(), ['col', 'row']);
  }
  assert.deepEqual(H.fogBatches([], true), []);
  assert.equal(H.fogBatches(cells.slice(0, 500), true).length, 1);
  assert.equal(H.fogBatches(cells.slice(0, 501), true).length, 2);
});

test('partyMoverAllowed mirrors the server: DM always, scribe unless owners-only, player never', () => {
  const cases = [
    [{ isDM: true, isScribe: true, partyWho: 'owners' }, true],
    [{ isDM: true, isScribe: false, partyWho: 'owners' }, true],
    [{ isDM: false, isScribe: true, partyWho: 'scribes' }, true],
    [{ isDM: false, isScribe: true, partyWho: undefined }, true],
    [{ isDM: false, isScribe: true, partyWho: 'owners' }, false],
    [{ isDM: false, isScribe: false, partyWho: 'scribes' }, false],
    [{ isDM: false, isScribe: false, partyWho: 'owners' }, false],
  ];
  for (const [o, want] of cases) assert.equal(H.partyMoverAllowed(o), want, JSON.stringify(o));
});

test('isStale: old versions and this client\'s own echoes are ignored, anything newer is read', () => {
  assert.equal(H.isStale(10, 10, {}), true);
  assert.equal(H.isStale(10, 9, {}), true);
  assert.equal(H.isStale(10, 11, {}), false);
  assert.equal(H.isStale(10, 12, { 12: true }), true);
  assert.equal(H.isStale(10, 13, { 12: true }), false);
  // No usable version: read to be safe.
  for (const v of [undefined, null, 0, 'x']) assert.equal(H.isStale(10, v, {}), false);
});

test('anyNews: an echo that waited for its own save is not news, another writer\'s change is', () => {
  // The echo of write 12 arrived before the save answered; by now it is known as this client's own.
  assert.equal(H.anyNews(10, [12], { 12: true }), false);
  assert.equal(H.anyNews(10, [12, 12], { 12: true }), false);
  // Someone else wrote 11 in between.
  assert.equal(H.anyNews(10, [11, 12], { 12: true }), true);
  // An event with no usable version cannot be ruled out, so it is read.
  assert.equal(H.anyNews(10, [undefined], {}), true);
  assert.equal(H.anyNews(10, [], {}), false);
});

test('the map picture: the server copy for viewers below DM level while fog is on', () => {
  assert.equal(H.playerImageURL('c1', 'm1', 7), '/campaigns/c1/maps/m1/player-image?v=7');
  const cases = [
    [{ dmViewer: true, fogOn: true, anchored: false, startedWithCopy: true }, false],
    [{ dmViewer: false, fogOn: true, anchored: false, startedWithCopy: false }, true],
    [{ dmViewer: false, fogOn: true, anchored: true, startedWithCopy: false }, false],
    [{ dmViewer: false, fogOn: false, anchored: false, startedWithCopy: false }, false],
    // A page served the copy keeps it when fog goes off: the original's address is unknown.
    [{ dmViewer: false, fogOn: false, anchored: false, startedWithCopy: true }, true],
  ];
  for (const [o, want] of cases) assert.equal(H.wantsPlayerCopy(o), want, JSON.stringify(o));
});

// ---- Trips ----

const hx = (col, row) => ({ col, row });

test('tripPath: the line runs party to destination, and is empty with nothing to plan', () => {
  const p = H.tripPath(hx(0, 0), hx(4, 0));
  assert.deepEqual(p.map((h) => [h.col, h.row]), [[0, 0], [1, 0], [2, 0], [3, 0], [4, 0]]);
  // Every step moves to a neighbour, whatever the direction.
  const long = H.tripPath(hx(2, 1), hx(9, 8));
  assert.deepEqual(long[0], hx(2, 1));
  assert.deepEqual(long[long.length - 1], hx(9, 8));
  for (let i = 1; i < long.length; i++) assert.equal(H.distance(long[i - 1], long[i]), 1);
  assert.equal(long.length, H.distance(hx(2, 1), hx(9, 8)) + 1);
  const cases = [[null, hx(1, 1)], [hx(1, 1), null], [hx(3, 3), hx(3, 3)], [undefined, undefined]];
  for (const [a, b] of cases) assert.deepEqual(H.tripPath(a, b), []);
});

test('travelDays: rounded to halves, never zero for a trip that goes somewhere', () => {
  const cases = [
    [0, 24, 0], [-5, 24, 0],
    [6, 24, 0.5],       // a quarter day rounds to half
    [1, 24, 0.5],       // a short hop is still half a day
    [24, 24, 1], [36, 24, 1.5], [29, 24, 1], [30, 24, 1.5],
    [100, 24, 4], [120, 24, 5], [180, 24, 7.5],
    [60, 0, 60],        // a missing speed counts as one mile a day, never divides by zero
  ];
  for (const [miles, perDay, want] of cases) assert.equal(H.travelDays(miles, perDay), want, `${miles}/${perDay}`);
});

test('clampTravel: whole numbers from 1 to 1000, a fallback for junk', () => {
  const cases = [[6, 6], ['12', 12], [0, 1], [-4, 1], [1000, 1000], [1001, 1000], [7.9, 7], [1e9, 1000]];
  for (const [v, want] of cases) assert.equal(H.clampTravel(v, 99), want, String(v));
  for (const v of ['', 'abc', NaN, Infinity, undefined]) assert.equal(H.clampTravel(v, 99), 99, String(v));
});

test('tripTerrain: the top three kinds along the path, the start hex left out', () => {
  const path = [hx(0, 0), hx(1, 0), hx(2, 0), hx(3, 0), hx(4, 0), hx(5, 0), hx(6, 0), hx(7, 0)];
  const cells = {
    '0,0': { terrain: 'town' },       // the start: must not count
    '1,0': { terrain: 'forest' }, '2,0': { terrain: 'forest' }, '3,0': { terrain: 'forest' },
    '4,0': { terrain: 'mountain' }, '5,0': { terrain: 'mountain' },
    '6,0': { terrain: 'water' },
    // 7,0 has no cell at all
  };
  assert.deepEqual(H.tripTerrain(path, cells, null), ['forest', 'mountains', 'water']);
  // Ties keep the order the path meets them in.
  assert.deepEqual(H.tripTerrain([hx(0, 0), hx(1, 0), hx(2, 0), hx(3, 0)], { '1,0': { terrain: 'swamp' }, '2,0': { terrain: 'hills' } }, null), ['swamp', 'hills', 'open country']);
  // Town reads as "places", as the palette names it; a hex with no terrain is open country.
  assert.deepEqual(H.tripTerrain([hx(0, 0), hx(1, 0), hx(2, 0)], { '1,0': { terrain: 'town' }, '2,0': { name: 'x' } }, null), ['places', 'open country']);
  assert.deepEqual(H.tripTerrain([hx(0, 0)], cells, null), []);
});

test('tripTerrain: land the viewer was not shown reads as unexplored and its cell is never read', () => {
  const path = [hx(0, 0), hx(1, 0), hx(2, 0), hx(3, 0)];
  const read = new Set();
  const spy = (k, terrain) => ({ get terrain() { read.add(k); return terrain; } });
  const cells = { '1,0': spy('1,0', 'forest'), '2,0': spy('2,0', 'mountain'), '3,0': spy('3,0', 'water') };
  const explored = { '0,0': true, '1,0': true };
  assert.deepEqual(H.tripTerrain(path, cells, explored), ['unexplored land', 'forest']);
  assert.deepEqual([...read], ['1,0'], 'only the explored hex\'s cell may be looked at');
  // Nothing explored along the way: the whole route is one unknown.
  assert.deepEqual(H.tripTerrain(path, cells, {}), ['unexplored land']);
  // A viewer who sees everything (explored null) reads the terrain.
  assert.deepEqual(H.tripTerrain(path, cells, null), ['forest', 'mountains', 'water']);
});

test('tripSummary: the readout text', () => {
  const path = H.tripPath(hx(0, 0), hx(4, 0));
  const cells = { '1,0': { terrain: 'plains' }, '2,0': { terrain: 'plains' }, '3,0': { terrain: 'hills' }, '4,0': { terrain: 'forest' } };
  const s = H.tripSummary(path, { milesPerHex: 6, milesPerDay: 24, cells, explored: null });
  assert.equal(s.head, '4 hexes · 24 miles');
  assert.equal(s.about, 'About 1 day on foot');
  assert.deepEqual(s.through, ['plains', 'hills', 'forest']);
  const far = H.tripSummary(H.tripPath(hx(0, 0), hx(10, 0)), { milesPerHex: 6, milesPerDay: 24, cells: {}, explored: null });
  assert.equal(far.head, '10 hexes · 60 miles');
  assert.equal(far.about, 'About 2.5 days on foot');
  const one = H.tripSummary(H.tripPath(hx(0, 0), hx(1, 0)), { milesPerHex: 6, milesPerDay: 24, cells: {}, explored: null });
  assert.equal(one.head, '1 hex · 6 miles');
  assert.equal(one.about, 'About 0.5 days on foot');
  // The owner's figures drive it.
  const quick = H.tripSummary(path, { milesPerHex: 12, milesPerDay: 48, cells, explored: null });
  assert.equal(quick.head, '4 hexes · 48 miles');
  assert.equal(quick.about, 'About 1 day on foot');
  assert.equal(H.tripSummary([], { milesPerHex: 6, milesPerDay: 24 }), null);
  assert.equal(H.tripSummary([hx(0, 0)], { milesPerHex: 6, milesPerDay: 24 }), null);
  // A fogged viewer's route is described without the hidden terrain.
  const fogged = H.tripSummary(path, { milesPerHex: 6, milesPerDay: 24, cells, explored: { '0,0': true, '1,0': true } });
  assert.deepEqual(fogged.through, ['unexplored land', 'plains']);
});

test('the plan is stored per person and map, and a bad stored value is dropped', () => {
  assert.equal(H.tripStorageKey('u1', 'm1'), 'chronicle.maptrip.u1.m1');
  assert.equal(H.tripStorageKey('', 'm1'), 'chronicle.maptrip.anon.m1');
  assert.notEqual(H.tripStorageKey('u1', 'm1'), H.tripStorageKey('u2', 'm1'));
  assert.notEqual(H.tripStorageKey('u1', 'm1'), H.tripStorageKey('u1', 'm2'));
  assert.deepEqual(H.parseTrip('{"col":3,"row":9}'), { col: 3, row: 9 });
  const bad = [null, '', 'x', '[]', '{}', '{"col":-1,"row":0}', '{"col":1.5,"row":0}', '{"col":400,"row":0}', '{"col":"1","row":0}', '{"col":1}'];
  for (const raw of bad) assert.equal(H.parseTrip(raw), null, String(raw));
});

test('the default travel figures match the server\'s columns', () => {
  assert.equal(H.DEFAULT_MILES_PER_HEX, 6);
  assert.equal(H.DEFAULT_MILES_PER_DAY, 24);
  assert.equal(H.MAX_TRAVEL_MILES, 1000);
});

// ---- Terrain art and pieces ----

test('artOf keeps the three styles and reads anything else as Detailed', () => {
  const cases = [['real', 'real'], ['detailed', 'detailed'], ['simple', 'simple'], ['illustrated', 'detailed'], ['', 'detailed'], [undefined, 'detailed'], [null, 'detailed'], ['REAL', 'detailed']];
  for (const [in_, want] of cases) assert.equal(H.artOf(in_), want, String(in_));
  assert.equal(H.DEFAULT_ART, 'detailed');
});

test('paintEntry carries a piece only for a terrain that has pieces', () => {
  const cases = [
    { t: 'forest', p: 3, has: true, want: { terrain: 'forest', piece: 3 } },
    { t: 'forest', p: 0, has: true, want: { terrain: 'forest', piece: 0 } },
    { t: 'forest', p: null, has: true, want: { terrain: 'forest', piece: null } },
    { t: 'road', p: 3, has: false, want: { terrain: 'road', piece: null } },
    { t: '', p: 3, has: true, want: { terrain: null, piece: null } },
    { t: null, p: null, has: false, want: { terrain: null, piece: null } },
  ];
  for (const c of cases) assert.deepEqual(H.paintEntry(c.t, c.p, c.has), c.want, JSON.stringify(c));
});

test('mergeEntry keeps a piece beside a later name, and a later stroke replaces it', () => {
  const stroke = H.mergeEntry({ col: 1, row: 1 }, { terrain: 'forest', piece: 4 });
  assert.deepEqual(H.mergeEntry(stroke, { name: 'Wood' }), { col: 1, row: 1, terrain: 'forest', piece: 4, name: 'Wood' });
  assert.deepEqual(H.mergeEntry(stroke, { terrain: 'road', piece: null }), { col: 1, row: 1, terrain: 'road', piece: null });
  assert.deepEqual(H.mergeEntry({ col: 0, row: 0 }, { name: 'x' }), { col: 0, row: 0, name: 'x' });
});

test('lowerRaised sees only raised land below, and treats unsent hexes as flat', () => {
  const k = (c, r) => c + ',' + r;
  const cells = { [k(0, 1)]: { terrain: 'forest' }, [k(1, 1)]: { terrain: 'water' }, [k(2, 3)]: { terrain: 'road' }, [k(3, 3)]: { terrain: 'hills' } };
  const cases = [
    { col: 1, row: 0, want: { bl: true, br: false } },  // even row: (0,1) and (1,1)
    { col: 2, row: 2, want: { bl: false, br: false } }, // even row: (1,3) unsent, (2,3) road
    { col: 2, row: 1, want: { bl: false, br: false } }, // odd row: (2,2), (3,2) unsent
    { col: 2, row: 3, want: { bl: false, br: false } },
    { col: 3, row: 2, want: { bl: false, br: true } },  // even row: (2,3) road, (3,3) hills
  ];
  for (const c of cases) assert.deepEqual(H.lowerRaised(cells, c.col, c.row), c.want, JSON.stringify(c));
});

test('linesOf and linesKey: a hex without lines keeps its old tile key, and any line change makes a new one', () => {
  assert.equal(H.linesOf({ terrain: 'plains' }), null);
  assert.equal(H.linesOf(undefined), null);
  assert.equal(H.linesKey(null), '');
  assert.deepEqual(H.linesOf({ terrain: 'plains', road: 9 }), { road: 9, trail: null, river: null });
  // 0 is a line with no exit, not "no line".
  assert.deepEqual(H.linesOf({ river: 0 }), { road: null, trail: null, river: 0 });
  const keys = [{ road: 9 }, { road: 9, trail: 0 }, { trail: 9 }, { river: 9 }, { road: 0 }, { road: 18 }].map((c) => H.linesKey(H.linesOf(c)));
  assert.equal(new Set(keys).size, keys.length, keys.join(' '));
});

test('artRange covers only hexes whose art can reach the view, clamped to the field', () => {
  const g = H.geometry(60, 1000, 700);
  const all = H.artRange(g, -1e6, -1e6, 1e6, 1e6, H.ART_REACH.real);
  assert.deepEqual([all.c0, all.r0, all.c1, all.r1], [0, 0, g.cols - 1, g.rows - 1]);
  const small = H.artRange(g, 400, 300, 450, 350, H.ART_REACH.detailed);
  assert.ok(small.c0 > 0 && small.c1 < g.cols - 1 && small.r0 > 0 && small.r1 < g.rows - 1);
  // A tall Realistic peak below the view can still reach into it.
  const real = H.artRange(g, 400, 300, 450, 350, H.ART_REACH.real);
  assert.ok(real.r1 > small.r1);
  assert.equal(H.artRange({ r: 0, cols: 1, rows: 1 }, 0, 0, 1, 1, H.ART_REACH.real), null);
});

test('pieceOf keeps a chosen piece and gives Mix a stable piece in range', () => {
  assert.equal(A.pieceOf('forest', 'any', 7), 7);
  assert.equal(A.pieceOf('forest', 'any', 0), 0);
  const seen = new Set();
  for (let i = 0; i < 400; i++) {
    const seed = 'h' + i + ',' + (i * 7 % 13);
    const v = A.pieceOf('forest', seed, null);
    assert.ok(Number.isInteger(v) && v >= 0 && v < 12, String(v));
    assert.equal(A.pieceOf('forest', seed, undefined), v, 'same seed, same piece');
    seen.add(v);
  }
  assert.ok(seen.size >= 10, 'Mix spreads over the pieces');
});

test('pieceOf gives the pieces the server pins on hexes named earlier', () => {
  for (const [c, r, v] of [[0, 0, 8], [4, 7, 11], [12, 3, 7], [39, 25, 0], [103, 88, 5], [7, 120, 8]]) assert.equal(A.pieceOf('forest', c + ',' + r, null), v);
});

test('landPiece keeps landmarks rare and like next to like, always a real piece', () => {
  for (const t of Object.keys(A.PIECES)) {
    const at = (c, r) => A.landPiece(t, c, r), M = A.MIX[t];
    let same = 0, rare = 0, n = 0;
    for (let r = 0; r < 60; r++) for (let c = 0; c < 60; c++) {
      const v = at(c, r), p = v % A.TAKE;
      assert.ok(p < 12 && Math.floor(v / A.TAKE) < A.TAKES && A.PIECES[t][p], t + ' ' + v);
      assert.equal(at(c, r), v, 'the same hex keeps its piece');
      if (M && !M[0].includes(p) && !M[1].includes(p)) rare++;
      if (p === at(c + 1, r) % A.TAKE) same++;
      n++;
    }
    if (!M) continue;
    assert.ok(rare / n > 0.02 && rare / n < 0.07, t + ' landmarks ' + rare / n);
    assert.ok(same / n > 0.35, t + ' neighbours alike ' + same / n);
  }
});

test('pieceFor: a picked piece wins in either layout, and a name changes nothing', () => {
  const c = { col: 4, row: 7, terrain: 'forest', piece: null, name: '' }, old = A.pieceOf('forest', '4,7', null);
  assert.equal(H.pieceFor(A, c, 'scattered'), old);
  assert.equal(H.pieceFor(A, c, 'gathered'), A.landPiece('forest', 4, 7));
  assert.equal(H.pieceFor(A, { ...c, name: 'Elm Hollow' }, 'gathered'), A.landPiece('forest', 4, 7));
  assert.equal(H.pieceFor(A, { ...c, piece: 9 }, 'gathered'), 9);
  assert.equal(H.landOf(undefined), 'gathered');
  assert.equal(H.landOf('scattered'), 'scattered');
});

test('landOver: one side of a border creeps, never both, and water, beaches and towns keep theirs straight', () => {
  const T = Object.keys(A.PIECES);
  for (const a of T) for (const b of T) assert.equal(A.landOver(a, b) + A.landOver(b, a), 0, a + '/' + b);
  assert.equal(A.landOver('forest', 'plains'), 1);
  for (const t of ['water', 'deep', 'coast', 'town']) assert.equal(A.landOver(t, 'plains'), 0, t);
});

test('every terrain with pieces has twelve Mix pieces plus its hand-picked ones, and its folders hold each exactly once', () => {
  const terrains = Object.keys(A.PIECES);
  assert.deepEqual(terrains.sort(), [
    'badlands', 'cavern', 'coast', 'deep', 'desert', 'farmland', 'forest', 'hills', 'ice', 'jungle',
    'mountain', 'plains', 'scrub', 'snow', 'swamp', 'town', 'volcanic', 'waste', 'water',
  ]);
  // The server's hexExtraPieces.
  const extra = {
    desert: 19, plains: 5, forest: 5, mountain: 4, hills: 5, swamp: 4, snow: 4, water: 4, town: 4, jungle: 4,
    farmland: 3, scrub: 3, badlands: 3, waste: 4, volcanic: 4, coast: 4, deep: 3, ice: 3, cavern: 5,
  };
  for (const t of terrains) {
    const n = 12 + extra[t]; // the server's HexPiecesPerTerrain plus extras
    assert.equal(A.PIECES[t].length, n, t);
    assert.ok(n <= 31, t); // the server's HexMaxPieces
    const all = A.PFOLD[t].flatMap((f) => f[1]).sort((a, b) => a - b);
    assert.deepEqual(all, [...Array(n).keys()], t);
    for (let v = 0; v < n; v++) assert.ok(A.PFOLD[t][A.folderOf(t, v)][1].includes(v), t + v);
  }
  for (const t of terrains) for (let i = 0; i < 200; i++) assert.ok(A.pieceOf(t, 'seed' + i, null) < 12, t + ': Mix stays in the first twelve');
  assert.equal(A.terrainHasPieces('road'), false);
  assert.equal(A.folderOf('forest', null), -1);
  assert.equal(A.folderOf('road', 1), -1);
});

test('the water rests after eight quiet seconds, off the map, on a hidden tab, or where it holds still', () => {
  const o = { still: false, hidden: false, left: false, now: 1000, lastInput: 1000 };
  assert.equal(H.waterIdle(o), false);
  assert.equal(H.waterIdle({ ...o, now: 1000 + H.WATER_IDLE_MS }), false);
  assert.equal(H.waterIdle({ ...o, now: 1001 + H.WATER_IDLE_MS }), true, 'quiet for too long');
  assert.equal(H.waterIdle({ ...o, left: true }), true, 'the pointer left the map');
  assert.equal(H.waterIdle({ ...o, hidden: true }), true, 'a hidden tab');
  assert.equal(H.waterIdle({ ...o, still: true }), true, 'reduced motion or a touch screen');
  assert.equal(H.WATER_IDLE_MS, 8000);
  assert.ok(H.WATER_EASE_MS * 3 <= 2200, 'it is still in about two seconds');
  assert.ok(1000 / H.WATER_FRAME_MS <= 31, 'no more than about thirty frames a second');
});

test('each tile gets the water that fits it: deep sea and big lakes, rough where flagged, clear where shallow', () => {
  const look = (t, v) => A.waterLookOf(t, v);
  const DEEP = 0, ROUGH = 1, CLEAR = 2;
  assert.equal(look('water', 0), DEEP, 'open water');
  assert.equal(look('water', 1), DEEP, 'a calm lake');
  assert.equal(look('water', 2), ROUGH, 'a rough sea');
  assert.equal(look('water', 3), CLEAR, 'shallows show their bed');
  assert.equal(look('water', 4), CLEAR, 'a reef');
  assert.equal(look('water', 8), ROUGH, 'a whirlpool');
  assert.equal(look('deep', 0), DEEP);
  assert.equal(look('deep', 1), ROUGH, 'swells');
  assert.equal(look('deep', 9), ROUGH, 'a stormy sea');
  assert.equal(look('deep', 10), ROUGH);
  assert.equal(look('plains', 14), DEEP, 'the lakeside village pond is a big lake');
  assert.equal(look('cavern', 3), DEEP, 'the underground lake');
  assert.equal(look('plains', 7), CLEAR, 'a small pond');
  assert.equal(look('plains', 12), CLEAR, 'a river');
  assert.equal(look('coast', 0), CLEAR, 'a beach');
  assert.equal(look('coast', 7), CLEAR, 'a lagoon');
  assert.equal(look('jungle', 4), CLEAR, 'a jungle river');
  assert.equal(look('swamp', 0), -1, 'swamp water stays murky and still');
  for (const t of Object.keys(A.PIECES)) for (let v = 0; v < A.PIECES[t].length; v++) {
    const l = look(t, v);
    assert.ok(l === -1 || l === DEEP || l === ROUGH || l === CLEAR, t + v + ': ' + l);
  }
});

test('the overlay takes the picture once per redraw and draws only frames after', () => {
  const src = readFileSync(path.join(jsDir, 'map_hexes.js'), 'utf8');
  assert.equal(src.split('waterOv.setInfo(').length - 1, 1, 'one place uploads the info');
  assert.match(src, /function waterUpload\(\)/);
  const swap = src.match(/function waterSwap\([^)]*\) \{([\s\S]*?)\n    \}/);
  assert.ok(swap && /waterUpload\(\)/.test(swap[1]), 'a redraw that became the art uploads its info');
  const frame = src.match(/function waterFrame\(now\) \{([\s\S]*?)\n    \}/);
  assert.ok(frame && !/setInfo|waterUpload/.test(frame[1]), 'a frame never uploads');
  assert.match(src, /document\.addEventListener\('visibilitychange', waterVisibility\)/);
  assert.match(src, /document\.removeEventListener\('visibilitychange', waterVisibility\)/, 'torn down with the map');
  assert.match(src, /waterDrop\(\);\s*infoCv = infoBack = null;/);
});

test('zoomBucket steps by half powers of two inside its bounds', () => {
  const cases = [[0, 12], [-3, 12], [NaN, 12], [5, 12], [16, 16], [17, 22.63], [23, 32], [33, 45.25], [64, 64], [500, 64]];
  for (const [px, want] of cases) assert.equal(A.zoomBucket(px, 12, 64), want, String(px));
  assert.equal(A.zoomBucket(150, 12, 192), 181.02);
});

test('TileCache drops the least recently used past either cap', () => {
  const c = new A.TileCache(3, 1000);
  c.set('a', 1, 100); c.set('b', 2, 100); c.set('c', 3, 100);
  c.get('a');
  c.set('d', 4, 100);
  assert.equal(c.size, 3);
  assert.equal(c.has('b'), false, 'b was least recently used');
  assert.equal(c.get('a'), 1);
  c.set('e', 5, 900);
  assert.ok(c.px <= 1000, 'pixel cap holds');
  assert.equal(c.has('e'), true);
  // One tile bigger than the cap is kept on its own rather than thrashing.
  c.set('huge', 6, 5000);
  assert.equal(c.size, 1);
  c.set('huge', 7, 10);
  assert.equal(c.px, 10, 'replacing a key replaces its pixels');
  c.clear();
  assert.equal(c.size, 0);
  assert.equal(c.px, 0);
});

test('detailed variants are stable and in range', () => {
  for (let i = 0; i < 200; i++) {
    const v = A.detailedVariant('3,' + i);
    assert.ok(Number.isInteger(v) && v >= 0 && v < A.DETAILED_VARIANTS);
    assert.equal(A.detailedVariant('3,' + i), v);
  }
  assert.equal(A.detailedSeed('forest', 4), 'dforest4');
});

test('Detailed art is plain SVG that names its own shading', () => {
  const svg = A.detailedArt('forest', 0, 0, 26, 'dforest1', 'u');
  assert.match(svg, /url\(#ugforest\)/);
  assert.ok(!/undefined|NaN/.test(svg));
  assert.match(A.detailedDefs('u'), /id="ugforest"/);
});

// ---- Paint: sides, stamps, palette, lines ----

// The server's Neighbors order, from its own cube steps (hex.go cubeDirs):
// east first, turning clockwise. Sides are named from it, so the test derives
// the offsets from the cube steps rather than from the code under test.
const GO_DIRS = [[1, -1, 0], [0, -1, 1], [-1, 0, 1], [-1, 1, 0], [0, 1, -1], [1, 0, -1]];
const goNeighbor = (col, row, i) => {
  const [x, , z] = H.cubeOf(col, row);
  const nx = x + GO_DIRS[i][0], nz = z + GO_DIRS[i][2];
  return { col: nx + (nz - (nz & 1)) / 2, row: nz };
};

test('the six sides, east first and clockwise, for even and odd rows', () => {
  const want = {
    even: [[5, 2], [4, 3], [3, 3], [3, 2], [3, 1], [4, 1]],   // around (4,2)
    odd: [[5, 3], [5, 4], [4, 4], [3, 3], [4, 2], [5, 2]],    // around (4,3)
  };
  for (let i = 0; i < 6; i++) {
    assert.deepEqual(H.sideNeighbor(4, 2, i), { col: want.even[i][0], row: want.even[i][1] }, `even side ${i}`);
    assert.deepEqual(H.sideNeighbor(4, 3, i), { col: want.odd[i][0], row: want.odd[i][1] }, `odd side ${i}`);
  }
});

test('sideNeighbor agrees with the server\'s cube steps everywhere', () => {
  for (let row = 0; row < 8; row++) {
    for (let col = 0; col < 8; col++) {
      for (let i = 0; i < 6; i++) assert.deepEqual(H.sideNeighbor(col, row, i), goNeighbor(col, row, i), `${col},${row} side ${i}`);
    }
  }
});

test('walking out through a side and back through its opposite returns home', () => {
  assert.deepEqual([0, 1, 2, 3, 4, 5].map(H.oppositeSide), [3, 4, 5, 0, 1, 2]);
  for (let row = 0; row < 6; row++) {
    for (let col = 0; col < 6; col++) {
      for (let i = 0; i < 6; i++) {
        const n = H.sideNeighbor(col, row, i);
        assert.deepEqual(H.sideNeighbor(n.col, n.row, H.oppositeSide(i)), { col, row });
        assert.equal(H.sideToward({ col, row }, n), i);
        assert.equal(H.sideToward(n, { col, row }), H.oppositeSide(i));
      }
    }
  }
  assert.equal(H.sideToward({ col: 2, row: 2 }, { col: 2, row: 2 }), -1);
  assert.equal(H.sideToward({ col: 2, row: 2 }, { col: 9, row: 9 }), -1);
});

test('around reaches 1, 7 and 19 hexes, all within range and none twice', () => {
  for (const [n, count] of [[0, 1], [1, 7], [2, 19]]) {
    for (const [col, row] of [[5, 5], [5, 6], [0, 0]]) {
      const list = H.around(col, row, n);
      assert.equal(list.length, count, `n=${n} at ${col},${row}`);
      assert.equal(new Set(list.map(keyOf)).size, count);
      for (const c of list) assert.ok(H.distance({ col, row }, c) <= n);
    }
  }
});

test('every stamp is 7 or 19 letters of known kinds', () => {
  assert.equal(H.STAMPS.length, 12);
  const known = new Set(H.TERRAINS.map((t) => t[0]));
  for (const [name, letters] of H.STAMPS) {
    assert.ok(name && (letters.length === 7 || letters.length === 19), `${name}: ${letters.length}`);
    for (const ch of letters) {
      if (ch === '.') continue;
      assert.ok(known.has(H.STAMP_KEY[ch]), `${name}: unknown letter ${ch}`);
    }
  }
  assert.ok(H.SPIRAL.length >= 19);
});

test('a stamp turned six sixths lands where it started, and one sixth moves each ring hex on', () => {
  for (const st of H.STAMPS) {
    for (const [col, row] of [[6, 6], [7, 7]]) {
      const base = H.stampCells(st, col, row, 0);
      assert.deepEqual(H.stampCells(st, col, row, 6), base, st[0]);
      assert.deepEqual(H.stampCells(st, col, row, 12), base);
      assert.deepEqual(H.stampCells(st, col, row, -6), base);
      for (let k = 1; k < 6; k++) {
        const turned = H.stampCells(st, col, row, k);
        assert.equal(turned.length, base.length);
        // A turn keeps every hex's distance from the middle and its kind.
        base.forEach((c, i) => {
          assert.equal(turned[i].terrain, c.terrain);
          assert.equal(H.distance({ col, row }, turned[i]), H.distance({ col, row }, c));
        });
      }
    }
  }
  // Six different hexes in the first ring: a sixth moves each to where the next was.
  const ring = ['x', 'pfhmwsd'];
  const at = (rot) => H.stampCells(ring, 6, 6, rot).slice(1).map(keyOf);
  const zero = at(0), one = at(1);
  for (let i = 0; i < 6; i++) assert.equal(one[i], zero[(i + 1) % 6], `ring hex ${i}`);
});

test('the palette holds every kind of land except road, once', () => {
  const listed = H.FAMILIES.flatMap((f) => f[1]);
  const want = H.TERRAINS.map((t) => t[0]).filter((t) => t !== 'road');
  assert.equal(listed.length, new Set(listed).size, 'no kind twice');
  assert.deepEqual([...listed].sort(), [...want].sort());
  assert.equal(want.length, 19);
  for (const f of H.FAMILIES) assert.ok(f[1].length <= 5, `${f[0]} fits a row of five`);
  assert.deepEqual(H.LINES.map((l) => l[0]), ['road', 'trail', 'river']);
});

test('mergeEntry carries the three lines, including an explicit null', () => {
  const drawn = H.mergeEntry({ col: 1, row: 1 }, { river: 5 });
  assert.deepEqual(drawn, { col: 1, row: 1, river: 5 });
  assert.deepEqual(H.mergeEntry(drawn, { road: 0, trail: 12 }), { col: 1, row: 1, river: 5, road: 0, trail: 12 });
  // A later change wins, and null stays in the entry because it is what clears.
  assert.deepEqual(H.mergeEntry(drawn, { river: null }), { col: 1, row: 1, river: null });
  assert.ok(Object.prototype.hasOwnProperty.call(H.mergeEntry({ col: 1, row: 1 }, { road: null }), 'road'));
  // Absent leaves the queued line alone and does not invent one.
  assert.deepEqual(H.mergeEntry(drawn, { terrain: 'forest' }), { col: 1, row: 1, river: 5, terrain: 'forest' });
  assert.ok(!('road' in H.mergeEntry({ col: 0, row: 0 }, { terrain: 'hills' })));
});

test('lineValue accepts 0 to 63 and nothing else', () => {
  for (const v of [0, 1, 33, 63]) assert.equal(H.lineValue(v), v);
  for (const v of [-1, 64, 1.5, '3', null, undefined, NaN, true]) assert.equal(H.lineValue(v), null, String(v));
});

// The path of a line on a hex: every number is rounded as the module does.
const g60 = H.geometry(60, 1000, 700);
const f1 = (n) => n.toFixed(1);
const mid = (a, b) => [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2];
const cellsOf = (list) => Object.fromEntries(list.map((c) => [`${c.col},${c.row}`, { col: c.col, row: c.row, road: null, river: null, trail: null, ...c }]));

test('a line on a hex with no exit is a dot, with one exit a run to the edge', () => {
  const p = H.center(g60, 2, 2);
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, road: 0 }]), 'road', 0), `M${f1(p[0])} ${f1(p[1])}h0.01`);
  const east = mid(p, H.center(g60, 3, 2));
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, road: 1 }]), 'road', 0), `M${f1(p[0])} ${f1(p[1])}L${f1(east[0])} ${f1(east[1])}`);
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, road: null }]), 'road', 0), '');
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, river: 1 }]), 'road', 0), '', 'another kind is not drawn');
});

test('two exits are one curve through the point, three or more curves from the first', () => {
  const p = H.center(g60, 2, 2);
  const e = mid(p, H.center(g60, 3, 2)), w = mid(p, H.center(g60, 1, 2)), se = mid(p, H.center(g60, 2, 3));
  const P = `${f1(p[0])} ${f1(p[1])}`, E = `${f1(e[0])} ${f1(e[1])}`, W = `${f1(w[0])} ${f1(w[1])}`, SE = `${f1(se[0])} ${f1(se[1])}`;
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, road: 1 | 8 }]), 'road', 0), `M${E}Q${P} ${W}`);
  assert.equal(H.linePath(g60, cellsOf([{ col: 2, row: 2, road: 1 | 2 | 8 }]), 'road', 0), `M${E}Q${P} ${SE}M${E}Q${P} ${W}`);
});

test('a road on a hex with no exit is a dot, with one exit a single straight run', () => {
  const p = H.center(g60, 2, 2);
  assert.equal(H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: 0 }])), `M${f1(p[0])} ${f1(p[1])}h0.01`);
  const east = mid(p, H.center(g60, 3, 2));
  const d = H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: 1 }]));
  assert.equal(d, `M${f1(p[0])} ${f1(p[1])}L${f1(east[0])} ${f1(east[1])}`);
  assert.ok(!d.includes('Q'));
});

test('a road with no value, or only other lines, draws nothing', () => {
  assert.equal(H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: null }])), '');
  assert.equal(H.roadLine(g60, cellsOf([{ col: 2, row: 2, river: 9, trail: 3 }])), '');
});

test('a road through two opposite exits lies on one straight line', () => {
  const p = H.center(g60, 2, 2);
  const d = H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: 1 | 8 }]));
  const pts = d.match(/-?\d+\.\d/g).map(Number);
  const xy = [];
  for (let i = 0; i < pts.length; i += 2) xy.push([pts[i], pts[i + 1]]);
  const [a, b] = [xy[0], xy[xy.length - 1]];
  for (const q of xy) {
    const cross = (b[0] - a[0]) * (q[1] - a[1]) - (b[1] - a[1]) * (q[0] - a[0]);
    assert.ok(Math.abs(cross) < 2, `${q} is off the line`);
  }
  assert.ok(Math.abs(xy[2][0] - p[0]) < 0.06 && Math.abs(xy[2][1] - p[1]) < 0.06, 'the control point is the middle');
});

test('a road through two exits that are not opposite turns in one corner at the middle', () => {
  const p = H.center(g60, 2, 2);
  const e = mid(p, H.center(g60, 3, 2)), se = mid(p, H.center(g60, 2, 3));
  const P = `${f1(p[0])} ${f1(p[1])}`, E = `${f1(e[0])} ${f1(e[1])}`, SE = `${f1(se[0])} ${f1(se[1])}`;
  const d = H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: 1 | 2 }]));
  assert.equal(d.split('Q').length - 1, 1);
  assert.ok(d.startsWith(`M${E}L`), 'starts at the first edge middle');
  assert.ok(d.includes(`Q${P} `), 'the control point is the hex middle');
  assert.ok(d.endsWith(`L${SE}`), 'ends at the second edge middle');
});

test('a road through three exits is straight spokes with no curve', () => {
  const p = H.center(g60, 2, 2);
  const P = `${f1(p[0])} ${f1(p[1])}`;
  const d = H.roadLine(g60, cellsOf([{ col: 2, row: 2, road: 1 | 2 | 8 }]));
  assert.ok(!d.includes('Q'));
  const spokes = d.split('M').filter(Boolean);
  assert.equal(spokes.length, 3);
  for (const s of spokes) assert.ok(/^-?\d+\.\d -?\d+\.\dL/.test(s) && s.endsWith(`L${P}`), s);
});

test('neighbours carrying the same line meet halfway between their points, others at the edge', () => {
  const both = cellsOf([{ col: 2, row: 2, river: 1 }, { col: 3, row: 2, river: 8 }]);
  const num = (d) => d.match(/-?\d+\.\d/g).map(Number);
  const a = num(H.linePath(g60, cellsOf([both['2,2']]), 'river', 0.55));
  const joined = num(H.linePath(g60, both, 'river', 0.55));
  // Hex (2,2) alone ends at the middle of the shared edge; with its neighbour's
  // river beside it, the join moves to halfway between the two wandering points.
  assert.deepEqual(a.slice(2), mid(H.center(g60, 2, 2), H.center(g60, 3, 2)).map((n) => Number(f1(n))));
  assert.notDeepEqual(joined.slice(2, 4), a.slice(2));
  const ends = joined.slice(2, 4), other = joined.slice(6, 8);
  assert.deepEqual(ends, other, 'both hexes end the line on the same join');
  // A neighbour with only a road does not count as carrying the river.
  const road = cellsOf([{ col: 2, row: 2, river: 1 }, { col: 3, row: 2, road: 8 }]);
  assert.deepEqual(num(H.linePath(g60, road, 'river', 0.55)).slice(2), a.slice(2));
  // The wander is steady: the same cells draw the same path.
  assert.equal(H.linePath(g60, both, 'river', 0.55), H.linePath(g60, both, 'river', 0.55));
});

// applyAll runs the line changes the way the browser does, on a cell map.
function applyAll(cells, changes) {
  for (const ch of changes) {
    const k = `${ch.col},${ch.row}`;
    cells[k] = cells[k] || { col: ch.col, row: ch.row, terrain: null, road: null, river: null, trail: null };
    cells[k][ch.kind] = ch.value;
  }
}
const getter = (cells) => (col, row) => cells[`${col},${row}`];

test('drawing through A, B and C opens only the sides that were drawn through', () => {
  // These three hexes all touch each other, the case a bare "same line next to
  // same line" rule would turn into a loop.
  const A = { col: 2, row: 2 }, B = { col: 3, row: 2 }, C = { col: 2, row: 3 };
  assert.equal(H.sideToward(A, C), 1);
  assert.equal(H.sideToward(B, C), 2);
  const cells = {};
  applyAll(cells, H.lineDraw(getter(cells), 'river', A, null));
  assert.equal(cells['2,2'].river, 0, 'the first hex is a dot');
  applyAll(cells, H.lineDraw(getter(cells), 'river', A, B));
  applyAll(cells, H.lineDraw(getter(cells), 'river', B, C));
  assert.equal(cells['2,2'].river, 1 << 0, 'A leaves east only');
  assert.equal(cells['3,2'].river, (1 << 3) | (1 << 2), 'B leaves west and south-west');
  assert.equal(cells['2,3'].river, 1 << 5, 'C leaves north-east only');
  assert.equal(cells['2,2'].river & (1 << 1), 0, 'A is not joined to C');
  assert.equal(cells['2,3'].river & (1 << 4), 0, 'C is not joined to A');
  // Drawing again over the same way changes nothing; other kinds stay off.
  assert.deepEqual(H.lineDraw(getter(cells), 'river', A, B), []);
  assert.deepEqual(H.lineDraw(getter(cells), 'river', A, null), []);
  assert.ok(Object.values(cells).every((c) => c.road === null && c.trail === null));
  // A road drawn A to C beside it is its own line.
  applyAll(cells, H.lineDraw(getter(cells), 'road', A, C));
  assert.equal(cells['2,2'].road, 1 << 1);
  assert.equal(cells['2,3'].road, 1 << 4);
  assert.equal(cells['2,2'].river, 1, 'the river is unchanged');
});

test('a drag that skips hexes joins the ones hexLine fills in', () => {
  const cells = {};
  const path = H.hexLine({ col: 1, row: 4 }, { col: 5, row: 4 });
  applyAll(cells, H.lineDraw(getter(cells), 'road', path[0], null));
  for (let i = 1; i < path.length; i++) applyAll(cells, H.lineDraw(getter(cells), 'road', path[i - 1], path[i]));
  assert.equal(path.length, 5);
  assert.equal(cells['1,4'].road, 1 << 0);
  for (const k of ['2,4', '3,4', '4,4']) assert.equal(cells[k].road, (1 << 0) | (1 << 3), k);
  assert.equal(cells['5,4'].road, 1 << 3);
});

test('rubbing out takes every line off the hex and the exits that pointed at it', () => {
  const A = { col: 2, row: 2 }, B = { col: 3, row: 2 }, C = { col: 2, row: 3 };
  const cells = {};
  applyAll(cells, H.lineDraw(getter(cells), 'river', A, B));
  applyAll(cells, H.lineDraw(getter(cells), 'river', B, C));
  applyAll(cells, H.lineDraw(getter(cells), 'road', C, B));
  cells['3,2'].terrain = 'forest';
  const changes = H.lineRubOut(getter(cells), 3, 2);
  assert.ok(changes.every((c) => ['road', 'river', 'trail'].includes(c.kind)), 'only lines are touched');
  applyAll(cells, changes);
  assert.equal(cells['3,2'].river, null);
  assert.equal(cells['3,2'].road, null);
  assert.equal(cells['3,2'].terrain, 'forest', 'land stays');
  assert.equal(cells['2,2'].river, null, 'A only reached B, so its river goes too');
  assert.equal(cells['2,3'].river, null, 'C only reached B, so its river goes too');
  assert.equal(cells['2,3'].road, null);
  // Nothing left pointing at B, and nothing to do the second time.
  assert.deepEqual(H.lineRubOut(getter(cells), 3, 2), []);
  // A hex with no line of its own still has the exits at it cleared.
  const lone = {};
  applyAll(lone, [{ col: 4, row: 4, kind: 'trail', value: 1 << 3 }]);
  const toward = H.sideNeighbor(4, 4, 3);
  assert.deepEqual(H.lineRubOut(getter(lone), toward.col, toward.row), [{ col: 4, row: 4, kind: 'trail', value: null }]);
  // A neighbour with another exit keeps it; one that was already a dot is untouched.
  const keep = {};
  applyAll(keep, [
    { col: 4, row: 4, kind: 'trail', value: (1 << 3) | (1 << 0) },
    { col: 3, row: 5, kind: 'trail', value: 0 },
  ]);
  const around44 = H.lineRubOut(getter(keep), toward.col, toward.row);
  assert.deepEqual(around44, [{ col: 4, row: 4, kind: 'trail', value: 1 }]);
});

test('rubbing out leaves alone the hexes that may not be changed', () => {
  const A = { col: 2, row: 2 }, B = { col: 3, row: 2 };
  const cells = {};
  applyAll(cells, H.lineDraw(getter(cells), 'river', A, B));
  const only = (set) => (col, row) => set.includes(`${col},${row}`);
  // The hex itself may not change: nothing happens, neighbours included.
  assert.deepEqual(H.lineRubOut(getter(cells), 3, 2, only(['2,2'])), []);
  // A neighbour that may not change keeps its exit; the hex itself is cleared.
  assert.deepEqual(H.lineRubOut(getter(cells), 3, 2, only(['3,2'])), [{ col: 3, row: 2, kind: 'river', value: null }]);
  assert.deepEqual(H.lineRubOut(getter(cells), 3, 2, only(['3,2', '2,2'])).map((c) => `${c.col},${c.row}`), ['3,2', '2,2']);
});

test('a writer who is not sent every hex may change only explored ones', () => {
  const seen = { explored: true }, hidden = { explored: false };
  assert.equal(H.hexChangeable(false, false, undefined), true, 'fog off: anywhere');
  assert.equal(H.hexChangeable(true, true, undefined), true, 'sees everything');
  assert.equal(H.hexChangeable(true, false, seen), true);
  assert.equal(H.hexChangeable(true, false, hidden), false);
  assert.equal(H.hexChangeable(true, false, undefined), false, 'no stored row');
});

test('fill neither includes nor passes through hexes that may not be changed', () => {
  const none = () => null;
  const inside = (n) => n.col >= 0 && n.row >= 0 && n.col < 6 && n.row < 6;
  // A wall down column 3: the flood from the left stays on the left.
  const notWall = (n) => n.col !== 3;
  const left = H.floodSame({ col: 0, row: 0 }, none, inside, 1000, notWall);
  assert.equal(left.list.length, 18);
  assert.ok(left.list.every((c) => c.col < 3));
  // Starting on a hex that may not be changed floods nothing.
  assert.deepEqual(H.floodSame({ col: 3, row: 1 }, none, inside, 1000, notWall), { list: [], capped: false });
  // Without the callback nothing changes.
  assert.equal(H.floodSame({ col: 0, row: 0 }, none, inside, 1000).list.length, 36);
});

test('fill stops at its cap and says so, and stays inside the field', () => {
  const none = (col, row) => null;
  const inside = (n) => n.col >= 0 && n.row >= 0 && n.col < 6 && n.row < 6;
  const all = H.floodSame({ col: 2, row: 2 }, none, inside, 1000);
  assert.equal(all.list.length, 36);
  assert.equal(all.capped, false);
  const some = H.floodSame({ col: 2, row: 2 }, none, inside, 10);
  assert.equal(some.list.length, 10);
  assert.equal(some.capped, true);
  assert.equal(new Set(some.list.map(keyOf)).size, 10, 'no hex twice');
  // Only the same kind touching the click is taken.
  const land = (col, row) => (col < 3 ? 'forest' : 'plains');
  const wood = H.floodSame({ col: 0, row: 0 }, land, inside, 1000);
  assert.ok(wood.list.every((c) => c.col < 3));
  assert.equal(wood.list.length, 18);
  assert.equal(H.FILL_MAX, 4000);
});

test('undo keeps the last 60 steps', () => {
  const log = [];
  for (let i = 0; i < 75; i++) H.pushStep(log, { n: i });
  assert.equal(H.UNDO_MAX, 60);
  assert.equal(log.length, 60);
  assert.equal(log[0].n, 15);
  assert.equal(log[59].n, 74);
});

// The art redraw is closure-private, so its teardown rules are pinned in the
// source: a redraw that finishes after the art canvas was removed must not
// dereference the missing canvas.
test('removing the art canvas cancels a redraw and the swap tolerates a missing canvas', () => {
  const src = readFileSync(path.join(jsDir, 'map_hexes.js'), 'utf8');
  const drop = src.match(/function dropArtCanvas\(\) \{([\s\S]*?)\n    \}/);
  assert.ok(drop, 'dropArtCanvas not found');
  assert.match(drop[1], /cancelPass\(\)/);
  assert.match(src, /ps\.done = function \(\) \{\s*if \(direct\) \{[^}]*\}\s*if \(!artCv \|\| !artBack\) return;/);
  assert.match(drop[1], /waterHide\(\)/, 'the water overlay goes with the art canvas');
});

test('the Size steps run from big hexes to small, each a valid grid size that reads back as its count', () => {
  let last = Infinity;
  H.SIZE_STEPS.forEach((n, i) => {
    const size = H.gridSizeFor(n);
    assert.ok(size >= 10 && size <= 300, `step ${n} gives ${size}, outside the settings sheet's range`);
    assert.ok(size < last, 'each step gives smaller hexes than the one before');
    last = size;
    assert.equal(H.acrossFor(size), n);
    assert.equal(H.sizeStepFor(size), i);
    // A picture this many hexes across fits within one hex of the count.
    const g = H.anchoredGeometry(size, 1000, 700);
    assert.ok(Math.abs(g.cols - n) <= 1, `step ${n} lays ${g.cols} across`);
  });
});

test('a size set in the settings sheet lands the slider on the nearest step', () => {
  assert.equal(H.sizeStepFor(300), 0);
  assert.equal(H.sizeStepFor(10), H.SIZE_STEPS.length - 1);
  assert.equal(H.SIZE_STEPS[H.sizeStepFor(50)], 25);
  assert.equal(H.SIZE_STEPS[H.sizeStepFor(41)], 30);
});

// ---- The sandstorm ----

test('a storm is read defensively: anything unexpected is calm, the ring is clamped', () => {
  assert.deepEqual(H.stormOf(null), { on: false, source: '', ring: null, label: '', live: false });
  assert.deepEqual(H.stormOf({ on: false, live: true }), { on: false, source: '', ring: null, label: '', live: true });
  assert.equal(H.stormOf({ on: true, source: 'tornado' }).on, false, 'an unknown source is calm');
  const m = H.stormOf({ on: true, source: 'montage', clear_hexes: 1.38, live: true });
  assert.deepEqual(m, { on: true, source: 'montage', ring: 1.38, label: '', live: true });
  assert.equal(H.stormOf({ on: true, source: 'montage' }).ring, null, 'no ring: sand over every hex');
  assert.equal(H.stormOf({ on: true, source: 'montage', clear_hexes: 99 }).ring, 4.5);
  assert.equal(H.stormOf({ on: true, source: 'montage', clear_hexes: -3 }).ring, 0.6);
  assert.equal(H.stormOf({ on: true, source: 'montage', clear_hexes: '2' }).ring, null, 'only a number is a ring');
  const w = H.stormOf({ on: true, source: 'weather', label: 'Sandstorm, from the calendar', clear_hexes: 2 });
  assert.equal(w.ring, null, 'a weather storm has no ring');
  assert.equal(w.label, 'Sandstorm, from the calendar');
});

test('the storm is read again only while it is live, the tab visible and the layer up', () => {
  const base = { live: true, layerOn: true, visible: true, hidden: false };
  assert.equal(H.stormPollWanted(base), true);
  assert.equal(H.stormPollWanted({ ...base, live: false }), false);
  assert.equal(H.stormPollWanted({ ...base, layerOn: false }), false);
  assert.equal(H.stormPollWanted({ ...base, visible: false }), false);
  assert.equal(H.stormPollWanted({ ...base, hidden: true }), false);
  assert.ok(H.STORM_POLL_MS >= 15000, 'never more often than every 15 seconds');
});

test('the sand settles after 30 s without input, on a hidden tab and with reduced motion', () => {
  const o = { reduced: false, hidden: false, now: 100000, lastInput: 100000 - 29000 };
  assert.equal(H.stormIdle(o), false);
  assert.equal(H.stormIdle({ ...o, lastInput: 100000 - 30001 }), true);
  assert.equal(H.stormIdle({ ...o, hidden: true }), true);
  assert.equal(H.stormIdle({ ...o, reduced: true }), true);
  assert.equal(H.STORM_IDLE_MS, 30000);
});

test('easing moves toward the target by the frame time, and never past it', () => {
  near(H.easeToward(0, 1, 250, 500), 0.5);
  assert.equal(H.easeToward(0.6, 2, 5000, 500), 2);
  assert.equal(H.easeToward(1, 0, -10, 500), 1, 'a negative frame time does not move');
  // A fifth of the time moves a fifth of the way.
  near(H.easeToward(1, 3, 100, 500), 1.4);
});

test('streaks are seeded once in brightness blocks and drift in place without allocating', () => {
  let i = 0;
  const seq = [0.1, 0.5, 0.25, 0.75, 0.9];
  const rand = () => seq[i++ % seq.length];
  const n = 40;
  const a = H.seedStreaks(n, rand);
  assert.ok(a instanceof Float32Array);
  assert.equal(a.length, n * H.STORM_FIELDS);
  for (let k = 0; k < n; k++) {
    const b = a[k * H.STORM_FIELDS + 4];
    assert.equal(b, Math.floor(k * H.STORM_BUCKETS / n), 'buckets run in blocks');
  }
  const before = Array.from(a);
  H.stepStreaks(a, 16, 0, 800, 600, rand);
  assert.deepEqual(Array.from(a), before, 'energy 0 is still');
  H.stepStreaks(a, 16, 1, 800, 600, rand);
  assert.ok(a[0] > before[0], 'the wind blows right');
  assert.ok(a[1] >= before[1] || a[1] < 0.05, 'and a little down');
  // A streak past the right edge comes back on the left.
  a[0] = 1.2;
  H.stepStreaks(a, 16, 1, 800, 600, rand);
  assert.ok(a[0] < 0, 'wrapped to the left');
  assert.ok(H.STORM_STREAKS <= 300, 'a few hundred streaks at most');
});

test('the ring never clears land the fog hides', () => {
  assert.equal(H.ringReach(0.6), 2);
  assert.equal(H.ringReach(4.5), 4);
  const party = { col: 5, row: 5 };
  assert.deepEqual(H.ringFogHexes(party, 2, 20, 20, null), [], 'nothing fogged for a viewer shown everything');
  const explored = {};
  H.around(5, 5, 1).forEach((h) => { explored[h.col + ',' + h.row] = true; });
  const fog = H.ringFogHexes(party, 2, 20, 20, explored);
  assert.ok(fog.length > 0);
  fog.forEach((h) => {
    assert.ok(!explored[h.col + ',' + h.row], 'only unexplored hexes');
    assert.ok(H.distance(party, h) <= H.ringReach(2));
  });
  const edge = H.ringFogHexes({ col: 0, row: 0 }, 2, 20, 20, {});
  edge.forEach((h) => assert.ok(h.col >= 0 && h.row >= 0, 'only hexes inside the field'));
});

test('the DM is told in plain words what the table sees', () => {
  assert.match(H.stormNow(H.stormOf(null)), /No storm/);
  assert.match(H.stormNow(H.stormOf({ on: true, source: 'montage', clear_hexes: 1 })), /clear ring/);
  assert.match(H.stormNow(H.stormOf({ on: true, source: 'weather' })), /calendar/);
  assert.match(H.stormNow(H.stormOf({ on: true, source: 'montage' })), /no clear ring/);
});

test('the pool takes the tiles of one model together, the middle of the view first', () => {
  const q = new A.PoolQueue();
  assert.equal(q.add({ key: 'a1', mk: 'a' }, 50), true);
  q.add({ key: 'b1', mk: 'b' }, 20);
  q.add({ key: 'a2', mk: 'a' }, 90);
  assert.equal(q.add({ key: 'a1', mk: 'a' }, 70), false, 'a waiting tile is not queued twice');
  q.near('a2', 5);
  assert.deepEqual(q.take().map((j) => j.key), ['a1', 'a2']);
  assert.deepEqual(q.take().map((j) => j.key), ['b1']);
  assert.equal(q.take(), null);
});

// The art file loaded as a page loads it, with stand-in workers.
function poolPage(cores) {
  const made = [];
  class Worker {
    constructor(url) { this.url = url; this.sent = []; made.push(this); }
    postMessage(m) { this.sent.push(m); }
    terminate() { this.gone = true; }
  }
  const ctx = vm.createContext({
    window: {}, document: { currentScript: { src: '/art.js?v=1' } }, navigator: { hardwareConcurrency: cores },
    Worker, OffscreenCanvas: class {}, ImageBitmap: class {}, createImageBitmap() {}, performance, Math,
  });
  vm.runInContext(readFileSync(path.join(jsDir, 'map_hex_art.js'), 'utf8'), ctx);
  return { HA: ctx.window.ChronicleHexArt, made };
}

test('the pool hands out models, passes tiles on, and says when it is done', () => {
  const { HA, made } = poolPage(3);
  const got = []; let idle = 0;
  const pool = HA.TilePool((k, t) => got.push([k, t]), () => idle++, () => assert.fail('no worker failed'));
  assert.equal(made.length, 2, 'one core is left for the page');
  assert.equal(made[0].url, '/art.js?v=1');
  for (const m of ['a', 'b', 'c', 'd', 'e']) pool.add({ key: m, mk: m, t: 'forest', v: 0, bucket: 50, nb: {} }, 1);
  pool.feed();
  assert.deepEqual(made.map((w) => w.sent.length), [3, 3], 'the hello and two models each');
  assert.equal(made[0].sent[1].q, 2);
  pool.add({ key: 'a', mk: 'a', t: 'forest', v: 0, bucket: 50, nb: {} }, 1);
  made[0].onmessage({ data: { key: 'a', tile: 'A' } });
  assert.deepEqual(got, [['a', 'A']]);
  const ids = () => made.flatMap((w) => w.sent.slice(1).map((m) => [w, m.id]));
  for (const [w, id] of ids()) w.onmessage({ data: { done: id } });
  assert.equal(idle, 0, 'e is still being painted');
  const [w, id] = ids().find(([, i]) => i === 5);
  w.onmessage({ data: { done: id } });
  assert.equal(idle, 1);
  assert.equal(ids().length, 5, 'a tile being painted was asked for again');
  assert.equal(pool.idle(), true);
});

test('a worker that fails gives back every tile it owed, once', () => {
  const { HA, made } = poolPage(2);
  const owed = [];
  const pool = HA.TilePool(() => {}, () => {}, (list) => owed.push(...list.map((j) => j.key)));
  for (const m of ['a', 'b', 'c']) pool.add({ key: m, mk: m, t: 'forest', v: 0, bucket: 50, nb: {} }, 1);
  pool.feed();
  made[0].onerror();
  made[0].onmessage({ data: { fail: true } });
  assert.deepEqual(owed.sort(), ['a', 'b', 'c']);
  assert.ok(made[0].gone);
});
