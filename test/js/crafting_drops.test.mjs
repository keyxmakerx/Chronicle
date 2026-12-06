// crafting_drops.test.mjs — the Drops panel on a creature's or NPC's page:
// internal/plugins/crafting/static/js/crafting_drops.js.
//
// Pins what a drop line says in its row (how it is got, how many, its
// chips), what copying another creature's list does (no item twice, never
// past the cap), and that a save sends only what the server reads for the
// line's way. Runs the script in a vm.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const js = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'internal', 'plugins', 'crafting', 'static', 'js');
const window = {};
const ctx = vm.createContext({ window, Chronicle: { register() {}, escapeHtml: (s) => s } });
vm.runInContext(readFileSync(join(js, 'crafting_drops.js'), 'utf8'), ctx);
const D = window.CraftingDrops;
const plain = (v) => JSON.parse(JSON.stringify(v));
const stats = [{ key: 'agility', label: 'Agility' }, { key: 'reason', label: 'Reason' }];

test('a row says how a line is got and how many', () => {
  assert.equal(D.howWords({ mode: 'take', qty: 1 }, stats), 'Take');
  assert.equal(D.manyWords({ mode: 'take', qty: 3 }), '3');
  assert.equal(D.howWords({ mode: 'harvest', stat: 'agility', yields: [1, 1, 2] }, stats), 'Harvest · Agility');
  assert.equal(D.howWords({ mode: 'harvest', stat: '', yields: [1, 1, 2] }, stats), 'Harvest');
  assert.equal(D.manyWords({ mode: 'harvest', yields: [1, 2, 4] }), '1 · 2 · 4 by tier');
});

test('a find that needs study says so, and whether it has one chance', () => {
  assert.deepEqual(plain(D.chips({ mode: 'take' })), []);
  assert.deepEqual(plain(D.chips({ mode: 'take', study: true })), ['study first']);
  assert.deepEqual(plain(D.chips({ mode: 'take', study: true, once: true })), ['study first', 'one chance']);
  // One chance means nothing without a study, as on the server.
  assert.deepEqual(plain(D.chips({ mode: 'take', once: true })), []);
});

test('copying another creature adds its lines once, up to twenty', () => {
  const mine = [{ itemId: 'hide', mode: 'take', qty: 1 }];
  const theirs = [{ itemId: 'hide', mode: 'take', qty: 2 }, { itemId: 'gland', mode: 'harvest', stat: 'agility', yields: [1, 1, 2] }];
  const got = D.copyLines(mine, theirs);
  assert.deepEqual(plain(got.map((l) => l.itemId)), ['hide', 'gland']);
  assert.equal(got[0].qty, 1, 'the line it already had is kept as it was');
  // The copy is its own: editing it leaves the other creature's list alone.
  got[1].yields[0] = 9;
  assert.equal(theirs[1].yields[0], 1);
  const full = Array.from({ length: 19 }, (_, i) => ({ itemId: 'i' + i, mode: 'take', qty: 1 }));
  assert.equal(D.copyLines(full, theirs).length, 20);
});

test('a save sends only what the server reads for the line', () => {
  assert.deepEqual(plain(D.saveLine({ itemId: 'hide', mode: 'take', qty: 2, yields: [1, 2, 3], stat: 'reason' })), { itemId: 'hide', mode: 'take', qty: 2 });
  assert.deepEqual(plain(D.saveLine({ itemId: 'eye', mode: 'harvest', qty: 4, stat: 'reason', yields: [1, 1, 2], study: true, studyStat: 'reason', once: true })),
    { itemId: 'eye', mode: 'harvest', stat: 'reason', yields: [1, 1, 2], study: true, studyStat: 'reason', once: true });
});
