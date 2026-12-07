// fx_score.test.mjs — the effects engine's timing and rules (static/js/fx/score.js)
// and its reading of the motion settings (FX.mode in core.js). A score's notes
// fire once and in order, a hold stops the score's clock but not the caller's,
// a long note reports how far through it is, and the first rule that fits wins.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
require('../../static/js/fx/score.js');
require('../../static/js/fx/core.js');
const { FXScore, FXPlayer, FXCues, FX } = globalThis;

function run(player, seconds, dt = 1 / 60) {
  const seen = [];
  for (let t = 0; t < seconds - 1e-9; t += dt) seen.push(player.step(dt));
  return seen;
}

test('a score sorts its notes and knows how long it is', () => {
  const s = new FXScore([{ at: 0.5, for: 1, do: 'burst' }, { at: 0, do: 'sound' }, { at: 0.2, for: 0.1, do: 'gather' }]);
  assert.deepEqual(s.notes.map((n) => n.do), ['sound', 'gather', 'burst']);
  assert.equal(s.length, 1.5);
});

test('a single-moment note fires once, in order, with what the score is about', () => {
  const p = new FXPlayer(), fired = [];
  p.fire = (n, r) => fired.push(n.do + ':' + r.about.amount);
  p.play(new FXScore([{ at: 0.1, do: 'b' }, { at: 0, do: 'a' }, { at: 0.1, do: 'c' }]), { amount: 7 });
  run(p, 0.5);
  assert.deepEqual(fired, ['a:7', 'b:7', 'c:7']);
  assert.equal(p.busy(), false, 'a finished score is dropped');
});

test('a long note reports how far through it is, then ends', () => {
  const p = new FXPlayer();
  p.play(new FXScore([{ at: 0, for: 1, do: 'seal' }]));
  const seen = run(p, 1.5, 0.25);
  assert.deepEqual(seen.map((now) => (now[0] ? now[0].k : null)), [0.25, 0.5, 0.75, 1, null, null]);
  assert.equal(seen[1][0].age, 0.5);
});

test('a long note a slow frame steps clean over is still reported once, finished', () => {
  const p = new FXPlayer();
  p.play(new FXScore([{ at: 0.1, for: 0.05, do: 'flash' }, { at: 0.2, for: 2, do: 'seal' }]));
  const first = p.step(0.5);
  assert.deepEqual(first.map((x) => [x.note.do, x.k]).sort(), [['flash', 1], ['seal', 0.15]].sort());
  const last = p.step(5);
  assert.deepEqual(last.map((x) => [x.note.do, x.k, x.age]), [['seal', 1, 2]], 'the score ends on its last note finished');
  assert.deepEqual(p.step(0.1), []); assert.equal(p.busy(), false);
});

test('a hold stops the score for its length and the notes after it land late', () => {
  const p = new FXPlayer(), at = [];
  let wall = 0;
  p.fire = (n) => at.push([n.do, Math.round(wall * 1000)]);
  p.play(new FXScore([{ at: 0.1, do: 'hold', for: 0.1 }, { at: 0.1, do: 'flash' }, { at: 0.2, do: 'after' }]));
  for (let i = 0; i < 40; i++) { wall += 0.01; p.step(0.01); }
  const flash = at.find((x) => x[0] === 'flash')[1], after = at.find((x) => x[0] === 'after')[1];
  assert.ok(Math.abs(flash - 100) <= 10, 'the note at the blow fires with it, got ' + flash);
  assert.ok(Math.abs(after - 300) <= 20, 'a note 0.1 s later waits out the 0.1 s hold, got ' + after);
});

test('two scores play at once without sharing a clock start', () => {
  const p = new FXPlayer(), fired = [];
  p.fire = (n) => fired.push(n.do);
  p.play(new FXScore([{ at: 0.2, do: 'first' }]));
  p.step(0.1);
  p.play(new FXScore([{ at: 0.2, do: 'second' }]));
  p.step(0.15); assert.deepEqual(fired, ['first']);
  p.step(0.1); assert.deepEqual(fired, ['first', 'second']);
});

test('the first rule that fits wins, so the particular goes above the general', () => {
  const c = new FXCues([
    { when: 'damage', if: { crit: true }, play: 'smite' },
    { when: 'damage', if: { amount: { min: 10 } }, play: 'heavy' },
    { when: 'damage', play: 'strike' },
    { when: 'cast', if: { ability: 'fireball' }, play: 'blast' },
  ]);
  assert.equal(c.match({ type: 'damage', crit: true, amount: 3 }).play, 'smite');
  assert.equal(c.match({ type: 'damage', amount: 12 }).play, 'heavy');
  assert.equal(c.match({ type: 'damage', amount: 4 }).play, 'strike');
  assert.equal(c.match({ type: 'cast', ability: 'fireball' }).play, 'blast');
  assert.equal(c.match({ type: 'cast', ability: 'mend' }), null);
  assert.equal(c.match({ type: 'heal' }), null);
});

test('FX.mode reads the motion settings the way the bench and the sky do', () => {
  const el = (attrs) => ({ getAttribute: (k) => (k in attrs ? attrs[k] : null), hasAttribute: (k) => k in attrs });
  assert.equal(FX.mode(el({}), false), 'full');
  assert.equal(FX.mode(el({}), true), 'calm', 'the device asks for less motion');
  assert.equal(FX.mode(el({ 'data-view-motion': 'calm' }), false), 'calm');
  assert.equal(FX.mode(el({ 'data-cz-reduce': '' }), false), 'calm');
  assert.equal(FX.mode(el({ 'data-motion': 'calm' }), false), 'calm');
  assert.equal(FX.mode(el({ 'data-motion': 'off', 'data-view-motion': 'calm' }), false), 'off', 'off wins');
});
