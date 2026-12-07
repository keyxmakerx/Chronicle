// fx_bodies.test.mjs — things with weight (static/js/fx/bodies.js). Bodies
// dropped into the world stay inside it, come to rest, and report the knocks
// that sparks and sounds hang on; the same drop always ends the same way.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
require('../../static/js/fx/bodies.js');
const { FXBodies } = globalThis;

function pour(world, n) {
  let seed = 11;
  const r = () => { seed = (seed * 16807) % 2147483647; return (seed - 1) / 2147483646; };
  for (let i = 0; i < n; i++) world.add({ x: (r() - 0.5) * 1.2, y: 0.3 + r() * 0.6, vx: (r() - 0.5), vy: -r(), spin: (r() - 0.5) * 10, r: 0.03 + r() * 0.02, kind: i % 3 });
}
function settle(world, seconds) {
  let knocks = 0;
  for (let i = 0; i < seconds * 60; i++) knocks += world.step(1 / 60).length;
  return knocks;
}

test('a dropped body bounces lower each time and comes to rest on the floor', () => {
  const w = new FXBodies(), b = w.add({ x: 0, y: 0.4, r: 0.04 });
  const tops = []; let rising = false, top = -9;
  for (let i = 0; i < 600; i++) {
    w.step(1 / 60);
    if (b.vy > 0) { rising = true; top = Math.max(top, b.y); } else if (rising) { tops.push(top); rising = false; top = -9; }
  }
  assert.ok(tops.length >= 2, 'it bounced');
  for (let i = 1; i < tops.length; i++) assert.ok(tops[i] < tops[i - 1], 'each bounce is lower');
  assert.ok(Math.abs(b.y - (w.floor + b.r)) < 1e-6 && b.vy === 0, 'it rests on the floor');
});

test('a pile stays inside the world and loses its movement', () => {
  const w = new FXBodies();
  pour(w, 30);
  const knocks = settle(w, 12);
  assert.ok(knocks > 10, 'knocks were reported');
  for (const b of w.list) {
    assert.ok(b.y - b.r >= w.floor - 1e-6, 'nothing is under the floor');
    assert.ok(b.x - b.r >= w.left - 1e-6 && b.x + b.r <= w.right + 1e-6, 'nothing is through a wall');
    assert.ok(Number.isFinite(b.x) && Number.isFinite(b.y) && Number.isFinite(b.turn));
  }
  assert.ok(w.energy() < 0.05, 'the pile is close to still, energy ' + w.energy());
});

test('a knock carries where it was and how hard, and soft touches are not reported', () => {
  const w = new FXBodies();
  w.add({ x: 0.1, y: 0.5, r: 0.04, kind: 2 });
  let first = null;
  for (let i = 0; i < 120 && !first; i++) first = w.step(1 / 60)[0] || null;
  assert.ok(first, 'the first landing is a knock');
  assert.ok(Math.abs(first.x - 0.1) < 1e-6 && first.y === w.floor && first.speed > 1 && first.kind === 2);
  const soft = new FXBodies(); soft.add({ x: 0, y: soft.floor + 0.045, r: 0.04 });
  assert.equal(settle(soft, 2), 0, 'a body set down gently makes no knock');
});

test('the world keeps no more bodies than its cap, dropping the oldest', () => {
  const w = new FXBodies({ cap: 5 });
  for (let i = 0; i < 8; i++) w.add({ x: i * 0.01, y: 0.5, kind: i });
  assert.deepEqual(w.list.map((b) => b.kind), [3, 4, 5, 6, 7]);
});

test('one slow frame cannot push a body through the floor, and the same drop repeats exactly', () => {
  const a = new FXBodies(), b = new FXBodies();
  pour(a, 12); pour(b, 12);
  for (let i = 0; i < 60; i++) { a.step(0.05); b.step(0.05); }
  for (const x of a.list) assert.ok(x.y - x.r >= a.floor - 1e-6);
  assert.deepEqual(a.list.map((x) => [x.x, x.y]), b.list.map((x) => [x.x, x.y]));
});
