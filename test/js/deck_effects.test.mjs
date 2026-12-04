// deck_effects.test.mjs: the hook a played card tells the page through
// (internal/plugins/decks/static/js/deck_effects.js). A card's effect is a
// Homebrew rule, so the list and Undo are the Workshop's: the hook reads the
// hero's sheet changes, says a play's new change with Undo for ten seconds
// once the rule has had a moment to run, undoes through the run's own route,
// and tells the page so whatever shows a hero's marks reads them again.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'internal', 'plugins', 'decks', 'static', 'js', 'deck_effects.js'), 'utf8');

function world(answers = {}) {
  const toasts = [], calls = [], events = [], timers = [];
  const sandbox = { console, Promise, Date };
  sandbox.window = sandbox;
  sandbox.setTimeout = (fn, ms) => { timers.push({ fn, ms }); return timers.length; };
  sandbox.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init && init.detail; } };
  sandbox.document = { dispatchEvent(e) { events.push({ type: e.type, detail: JSON.parse(JSON.stringify(e.detail)) }); } };
  sandbox.Chronicle = {
    notify(message, type, opts) { toasts.push({ message, type, opts }); },
    apiAction(url, opts) {
      calls.push({ url, method: opts && opts.method });
      const a = answers[opts.method];
      return a instanceof Error ? Promise.reject(a) : Promise.resolve(typeof a === 'function' ? a() : a);
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { DE: sandbox.Chronicle.deckEffects, toasts, calls, events, timers };
}
const plain = (x) => JSON.parse(JSON.stringify(x));
const settle = () => new Promise((r) => setTimeout(r, 0));

const now = () => new Date().toISOString();
const change = (over = {}) => ({ id: 'r1', source: 'card: Second wind', lines: ['Tam\u2019s Stamina 20 \u2192 25'], at: now(), canUndo: true, ...over });

test('a line is the sentence the server wrote, and the notice leads with the card', () => {
  const { DE } = world();
  assert.equal(DE.lineText('Tam\u2019s Stamina 20 \u2192 25'), 'Tam\u2019s Stamina 20 \u2192 25');
  assert.equal(DE.markText('Tam is now dazed.'), 'Tam is now dazed.');
  assert.equal(DE.lineText(null), '');
  assert.equal(DE.noticeText('Second wind', ['Stamina 20 \u2192 25', 'Focus 2 \u2192 3']), 'Second wind: Stamina 20 \u2192 25, Focus 2 \u2192 3');
  assert.equal(DE.noticeText('', ['Stamina 20 \u2192 25']), 'Stamina 20 \u2192 25');
  assert.equal(DE.noticeText('X', []), '');
  assert.equal(DE.cardOf('card: Tonic'), 'Tonic');
  assert.equal(DE.cardOf('a rule'), 'a rule');
});

test('after a play the list is read again a second on, and the new change is said with Undo', async () => {
  const { DE, toasts, timers, calls, events } = world({ GET: { changes: [change()], truncated: false } });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'Second wind' });
  assert.equal(toasts.length, 0, 'nothing is said before the rule has run');
  assert.equal(timers[0].ms, 1000);
  timers[0].fn();
  await settle();
  assert.equal(calls[0].url, '/campaigns/c1/homebrew/sheet-changes?hero=h1');
  assert.equal(toasts.length, 1);
  assert.equal(toasts[0].message, 'Second wind: Tam\u2019s Stamina 20 \u2192 25');
  assert.equal(toasts[0].type, 'success');
  assert.equal(toasts[0].opts.duration, 10000);
  assert.equal(typeof toasts[0].opts.undo, 'function');
  assert.deepEqual(events, [{ type: 'chronicle:deck-effects-changed', detail: { heroId: 'h1' } }]);
});

test('a change already read before the play is not said again', async () => {
  const { DE, toasts, timers } = world({ GET: { changes: [change()] } });
  await DE.marks('c1', 'h1');
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X' });
  timers[0].fn();
  await settle();
  assert.equal(toasts.length, 0);
});

test('with no earlier read an old change is not taken for the play\u2019s', async () => {
  const old = change({ at: new Date(Date.now() - 3600 * 1000).toISOString() });
  const { DE, toasts, timers } = world({ GET: { changes: [old] } });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X' });
  timers[0].fn();
  await settle();
  assert.equal(toasts.length, 0);
});

test('a change the viewer may not undo is said without Undo', async () => {
  const { DE, toasts, timers } = world({ GET: { changes: [change({ canUndo: false })] } });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X' });
  timers[0].fn();
  await settle();
  assert.equal(toasts.length, 1);
  assert.deepEqual(plain(toasts[0].opts), { duration: 10000 });
});

test('a list that cannot be read says nothing and does not throw', async () => {
  const { DE, toasts, timers } = world({ GET: new Error('nope') });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X' });
  timers[0].fn();
  await settle();
  assert.equal(toasts.length, 0);
});

test('a play with no hero says nothing', () => {
  const { DE, timers } = world();
  DE.announce({ campaignId: 'c1', heroId: '', cardName: 'X' });
  DE.announce(undefined);
  assert.equal(timers.length, 0);
});

test('Undo calls the run\u2019s own undo route and says it is undone', async () => {
  const { DE, toasts, calls, events, timers } = world({ GET: { changes: [change({ id: 'p/1' })] }, POST: { lines: [] } });
  DE.announce({ campaignId: 'c 1', heroId: 'h1', cardName: 'Second wind' });
  timers[0].fn();
  await settle();
  toasts[0].opts.undo();
  await settle();
  assert.deepEqual(calls.at(-1), { url: '/campaigns/c%201/homebrew/runs/p%2F1/undo', method: 'POST' });
  assert.equal(toasts[1].message, 'Undone. The card stays where it is.');
  assert.equal(events.at(-1).type, 'chronicle:deck-effects-changed');
});

test('a refused Undo says the server\u2019s sentence as an error', async () => {
  const { DE, toasts, timers } = world({ GET: { changes: [change()] }, POST: new Error('this change was already undone') });
  DE.announce({ campaignId: 'c1', heroId: 'h1', cardName: 'X' });
  timers[0].fn();
  await settle();
  toasts[0].opts.undo();
  await settle();
  assert.equal(toasts[1].type, 'error');
  assert.equal(toasts[1].message, 'This change was already undone.');
});

test('the sheet\u2019s hook: marks asks for the hero and undo for the run', async () => {
  const { DE, calls, events } = world({ GET: { changes: [change({ id: 'p1' })], truncated: true }, POST: { lines: ['x'] } });
  const m = await DE.marks('c1', 'h 1');
  assert.deepEqual(plain(m), { plays: [{ id: 'p1', lines: ['Tam\u2019s Stamina 20 \u2192 25'], cardName: 'Second wind', canUndo: true, at: m.plays[0].at }], truncated: true });
  assert.equal(calls[0].url, '/campaigns/c1/homebrew/sheet-changes?hero=h%201');
  const u = await DE.undo('c1', 'p1');
  assert.deepEqual(plain(u), { lines: ['x'] });
  assert.equal(events.at(-1).type, 'chronicle:deck-effects-changed');
});

test('a read with nothing in it is an empty list, not a crash', async () => {
  const { DE } = world({ GET: {} });
  assert.deepEqual(plain(await DE.marks('c1', 'h1')), { plays: [], truncated: false });
});
