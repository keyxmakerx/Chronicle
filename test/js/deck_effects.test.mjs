// deck_effects.test.mjs: the hook a played card tells the page through
// (internal/plugins/decks/static/js/deck_effects.js). The notice after a play
// says what changed with Undo for ten seconds, a failed effect is a plain error
// with no Undo, an undo says what came back, and every play or undo tells the
// page so whatever shows a hero's marks can read them again.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'internal', 'plugins', 'decks', 'static', 'js', 'deck_effects.js'), 'utf8');

function world(answers = {}) {
  const toasts = [], calls = [], events = [];
  const sandbox = { console, Promise };
  sandbox.window = sandbox;
  sandbox.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init && init.detail; } };
  sandbox.document = { dispatchEvent(e) { events.push({ type: e.type, detail: JSON.parse(JSON.stringify(e.detail)) }); } };
  sandbox.Chronicle = {
    notify(message, type, opts) { toasts.push({ message, type, opts }); },
    apiAction(url, opts) {
      calls.push({ url, method: opts && opts.method });
      const a = answers[opts.method];
      return a instanceof Error ? Promise.reject(a) : Promise.resolve(a);
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { DE: sandbox.Chronicle.deckEffects, toasts, calls, events };
}
const plain = (x) => JSON.parse(JSON.stringify(x));
const settle = () => new Promise((r) => setTimeout(r, 0));

const number = { field: 'stamina', label: 'Stamina', from: 20, to: 25 };
const focus = { field: 'focus', label: 'Focus', from: 2, to: 3 };

test('a number line says where it went, a condition line what it put on', () => {
  const { DE } = world();
  assert.equal(DE.lineText(number), 'Stamina 20 → 25');
  assert.equal(DE.lineText({ field: 'c', label: 'Conditions', condition: 'dazed' }), 'Dazed');
  assert.equal(DE.lineText({ field: 'c', label: 'Conditions', condition: 'dazed', already: true }), 'Dazed (already on)');
  assert.equal(DE.lineText({ field: 'stamina', label: 'Stamina', from: 20.5, to: 25.25 }), 'Stamina 20.5 → 25.25');
});

test('a mark says by how much, with a minus for a loss', () => {
  const { DE } = world();
  assert.equal(DE.markText(number), '+5 Stamina');
  assert.equal(DE.markText({ field: 'stamina', label: 'Stamina', from: 9, to: 6 }), '−3 Stamina');
  assert.equal(DE.markText({ field: 'stamina', label: 'Stamina', from: 18, to: 18 }), 'Stamina unchanged');
  assert.equal(DE.markText({ field: 'c', label: 'Conditions', condition: 'prone' }), 'Prone');
});

test('the notice is the card, then each line', () => {
  const { DE } = world();
  assert.equal(DE.noticeText('Second wind', [number, focus]), 'Second wind: Stamina 20 → 25, Focus 2 → 3');
  assert.equal(DE.noticeText('', [number]), 'Stamina 20 → 25');
});

test('after a play the notice stays ten seconds and carries Undo', () => {
  const { DE, toasts, events } = world();
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'Second wind', effect: { id: 'p1', lines: [number] }, own: true });
  assert.equal(toasts.length, 1);
  assert.equal(toasts[0].message, 'Second wind: Stamina 20 → 25');
  assert.equal(toasts[0].type, 'success');
  assert.equal(toasts[0].opts.duration, 10000);
  assert.equal(typeof toasts[0].opts.undo, 'function');
  assert.deepEqual(events, [{ type: 'chronicle:deck-effects-changed', detail: { heroId: 'h1' } }]);
});

test('Undo calls the undo route and says the card is back', async () => {
  const { DE, toasts, calls, events } = world({ POST: { lines: [number], cardBack: true } });
  DE.announce({ campaignId: 'c 1', heroId: 'h1', cardName: 'Second wind', effect: { id: 'p/1', lines: [number] }, own: true });
  toasts[0].opts.undo();
  await settle();
  assert.deepEqual(calls, [{ url: '/campaigns/c%201/decks/effects/p%2F1/undo', method: 'POST' }]);
  assert.equal(toasts[1].message, 'Undone. The card is back in your hand.');
  assert.equal(events.length, 2);
});

test('Undo says so when the card had moved on, and a Director is not told "your"', async () => {
  const { DE, toasts } = world({ POST: { lines: [], cardBack: false } });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X', effect: { id: 'p1', lines: [number] }, own: true });
  toasts[0].opts.undo();
  await settle();
  assert.equal(toasts[1].message, 'Undone. The card had moved on, so it stays where it is.');
  assert.equal(world().DE.undoneText({ cardBack: true }, false), 'Undone. The card is back in the hero’s hand.');
});

test('a refused Undo says the server’s sentence as an error', async () => {
  const { DE, toasts } = world({ POST: new Error('that play was already undone') });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X', effect: { id: 'p1', lines: [number] }, own: true });
  toasts[0].opts.undo();
  await settle();
  assert.equal(toasts[1].type, 'error');
  assert.equal(toasts[1].message, 'That play was already undone.');
});

test('a failed effect is its sentence as an error and has no Undo', () => {
  const { DE, toasts } = world();
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X', effect: { lines: [], failed: 'The hero’s page is in the Trash.' }, own: true });
  assert.equal(toasts.length, 1);
  assert.equal(toasts[0].type, 'error');
  assert.equal(toasts[0].message, 'The hero’s page is in the Trash.');
  assert.equal(toasts[0].opts, undefined);
});

test('a play with no effect says nothing and tells nobody', () => {
  const { DE, toasts, events } = world();
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X', effect: undefined });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X', effect: { id: 'p1', lines: [] } });
  assert.equal(toasts.length, 0);
  assert.equal(events.length, 1);
});

test('the sheet’s hook: marks asks for the hero and undo for the play', async () => {
  const { DE, calls, events } = world({ GET: { plays: [{ id: 'p1' }], truncated: true }, POST: { lines: [number], cardBack: true } });
  const m = await DE.marks('c1', 'h 1');
  assert.deepEqual(plain(m), { plays: [{ id: 'p1' }], truncated: true });
  assert.equal(calls[0].url, '/campaigns/c1/decks/effects?hero=h%201');
  const u = await DE.undo('c1', 'p1');
  assert.deepEqual(plain(u), { lines: [number], cardBack: true });
  assert.equal(events.at(-1).type, 'chronicle:deck-effects-changed');
});

test('a read with nothing in it is an empty list, not a crash', async () => {
  const { DE } = world({ GET: {} });
  assert.deepEqual(plain(await DE.marks('c1', 'h1')), { plays: [], truncated: false });
});
