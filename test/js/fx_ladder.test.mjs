// fx_ladder.test.mjs — the effects engine's stand-ins (static/js/fx/ladder.js).
// Which step an effect starts on (full, plain or still), that Off never plays
// and Calm plays only when asked, and that a device whose frames run slow is
// stepped down, remembered as slow, and ends on the still picture.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
require('../../static/js/fx/core.js');
require('../../static/js/fx/ladder.js');
const { FXLadder, FXMeter } = globalThis;

const el = (attrs = {}) => ({ getAttribute: (k) => attrs[k] ?? null, hasAttribute: (k) => k in attrs });
const canvas = () => ({ width: 100, height: 50, stills: 0, getContext() { return { clearRect() {} }; } });

test('pick: no engine or Off gives the still, Calm waits to be asked, slow gives plain', () => {
  const p = FXLadder.pick;
  assert.equal(p({ can: false, mode: 'full' }), 'still');
  assert.equal(p({ can: true, mode: 'off', asked: true }), 'still');
  assert.equal(p({ can: true, mode: 'calm', asked: false }), 'still');
  assert.equal(p({ can: true, mode: 'calm', asked: true }), 'full');
  assert.equal(p({ can: true, mode: 'full', slow: true }), 'plain');
  assert.equal(p({ can: true, mode: 'full' }), 'full');
});

test('down steps full to plain to still and stops there', () => {
  assert.deepEqual(['full', 'plain', 'still'].map(FXLadder.down), ['plain', 'still', 'still']);
});

test('the meter skips warm-up frames and fires once when most of a window runs slow', () => {
  const m = new FXMeter({ skip: 2, size: 10, limit: 28, share: 0.5 });
  const fired = [];
  for (let i = 0; i < 22; i++) fired.push(m.push(i < 2 ? 500 : 40));
  assert.equal(fired.filter(Boolean).length, 2, 'two full slow windows, the two warm-up frames ignored');
  const ok = new FXMeter({ skip: 0, size: 10 });
  for (let i = 0; i < 40; i++) assert.equal(ok.push(16), false);
});

// A stage that records what was drawn, and a clock the test turns by hand.
function rig(frameMs, extra = {}) {
  const queue = [], drawn = [], made = [];
  const stage = { gen: () => 0, fx: () => ({}), render: (w, h, draw) => { draw(); drawn.push([w, h]); return true; } };
  const effect = { make: (fx, tier, w, h) => { made.push(tier === FXLadder.TIERS.full ? 'full' : 'plain'); return { frame() {}, destroy() { made.push('gone'); } }; },
    still: () => { drawn.push('still'); } };
  const cv = canvas();
  const h = FXLadder.run(extra.el || el(), cv, effect, { can: true, stage, env: { raf: (f) => queue.push(f), noHidden: true }, meter: { skip: 0, size: 10 }, ...extra.opts });
  let ts = 0;
  const pump = (n) => { for (let i = 0; i < n && queue.length; i++) { ts += frameMs; queue.shift()(ts); } };
  return { h, pump, drawn, made, queue };
}

test('Off draws the still once and never starts, even when asked', () => {
  const r = rig(16, { el: el({ 'data-motion': 'off' }) });
  r.h.ask(); r.pump(5);
  assert.equal(r.h.tier(), 'still'); assert.deepEqual(r.drawn, ['still']); assert.deepEqual(r.made, []);
});

test('Calm shows the still, plays one pass when asked, then returns to the still', () => {
  const r = rig(100, { el: el({ 'data-motion': 'calm' }) });
  assert.equal(r.h.tier(), 'still'); assert.equal(r.queue.length, 0);
  r.h.ask(); assert.equal(r.h.tier(), 'full');
  r.pump(5); assert.equal(r.h.tier(), 'full', 'still inside its 2 seconds');
  r.pump(30); assert.equal(r.h.tier(), 'still');
  assert.ok(r.made.includes('gone'), 'the finished pass let go of what it built');
});

test('a fast device stays on full and draws at full size', () => {
  const r = rig(16); r.pump(60);
  assert.equal(r.h.tier(), 'full'); assert.deepEqual(r.drawn[0], [100, 50]);
});

test('a slow device steps down to plain, draws half size, then falls to the still', () => {
  const r = rig(80); r.pump(12);
  assert.equal(r.h.tier(), "plain"); r.pump(14);
  assert.equal(r.h.tier(), 'still');
  assert.ok(r.drawn.some((d) => Array.isArray(d) && d[0] === 50 && d[1] === 25), 'plain drew at half size');
  assert.equal(r.drawn.at(-1), 'still');
  assert.equal(r.queue.length, 0, 'nothing keeps running');
});

test('a failed draw falls to the still instead of throwing', () => {
  const effect = { make: () => ({ frame() { throw new Error('boom'); } }), still() {} };
  const stage = { gen: () => 0, fx: () => ({}), render: (w, h, draw) => { draw(); return true; } };
  const q = []; const log = console.error; console.error = () => {};
  try {
    const h = FXLadder.run(el(), canvas(), effect, { can: true, stage, env: { raf: (f) => q.push(f), noHidden: true } });
    q.shift()(16);
    assert.equal(h.tier(), 'still');
  } finally { console.error = log; }
});

test('plain draws at its thirty a second, not at the display rate', () => {
  const r = rig(8, { opts: { meter: { skip: 0, size: 1e9 } } });
  r.h.ask(); r.pump(60);
  const full = r.drawn.length;
  const p = rig(8, { opts: { meter: { skip: 0, size: 1e9 } } });
  assert.ok(full >= 20 && full <= 40, 'full at 60 a second drew about every other 8 ms frame, got ' + full);
  assert.equal(p.h.tier(), 'full');
});

test('a lost context waits for the restore instead of falling to the still', () => {
  let lost = true;
  const q = []; let drawn = 0;
  const stage = { gen: () => 0, fx: () => (lost ? null : {}), lost: () => lost, render: (w, h, d) => { d(); drawn++; return true; } };
  const effect = { make: () => ({ frame() {} }), still() {} };
  const h = FXLadder.run(el(), canvas(), effect, { can: true, stage, env: { raf: (f) => q.push(f), noHidden: true } });
  let ts = 0; for (let i = 0; i < 5; i++) q.shift()(ts += 20);
  assert.equal(h.tier(), 'full'); assert.equal(drawn, 0);
  lost = false; for (let i = 0; i < 3; i++) q.shift()(ts += 20);
  assert.ok(drawn > 0 && h.tier() === 'full', 'drew again once restored');
});
