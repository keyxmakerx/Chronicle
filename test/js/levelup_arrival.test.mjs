// levelup_arrival.test.mjs: the pure parts of the level-up arrival widget
// (static/js/widgets/levelup_arrival.js): which messages count, what the badge
// and pill say, what counts as typing, and which Motion level applies.

import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const { rowsOf, arrival, fromMessage, storyURL, label, isEditable, motionLevel, IDLE_MS, STORY_PATH } =
  createRequire(import.meta.url)('../../static/js/widgets/levelup_arrival.js');

test('arrival keeps only a usable id and level', () => {
  const cases = [
    { name: 'a catch-up row', in: { id: 'lu-1', to: 4 }, want: { id: 'lu-1', to: 4 } },
    { name: 'a socket payload', in: { levelUpId: 'lu-1', heroId: 'h', to: 4, url: '/x' }, want: { id: 'lu-1', to: 4 } },
    { name: 'a level that is a string number', in: { id: 'a', to: '5' }, want: { id: 'a', to: 5 } },
    { name: 'no id', in: { to: 4 }, want: null },
    { name: 'an id with a slash', in: { id: '../x', to: 4 }, want: null },
    { name: 'an id that is a number', in: { id: 12, to: 4 }, want: null },
    { name: 'level zero', in: { id: 'a', to: 0 }, want: null },
    { name: 'a level that is not a number', in: { id: 'a', to: 'four' }, want: null },
    { name: 'nothing', in: null, want: null }
  ];
  for (const c of cases) assert.deepEqual(arrival(c.in), c.want, c.name);
});

test('fromMessage hears only levelup.ready for this campaign', () => {
  const ok = { type: 'levelup.ready', campaignId: 'c1', payload: { levelUpId: 'lu-1', heroId: 'h1', to: 4, url: '/campaigns/c1/level-ups/lu-1' } };
  assert.deepEqual(fromMessage(ok, 'c1'), { id: 'lu-1', to: 4 });
  assert.equal(fromMessage({ ...ok, campaignId: 'c2' }, 'c1'), null, 'another campaign');
  assert.equal(fromMessage({ ...ok, type: 'cutscene.show' }, 'c1'), null, 'another type');
  assert.equal(fromMessage({ ...ok, payload: undefined }, 'c1'), null, 'no payload');
  assert.equal(fromMessage(null, 'c1'), null);
});

test('the story address is built from the id, never taken from the wire', () => {
  assert.equal(storyURL('c1', 'lu-1'), '/campaigns/c1/level-ups/lu-1');
  assert.equal(storyURL('a b', 'x'), '/campaigns/a%20b/level-ups/x');
  assert.ok(STORY_PATH.test('/campaigns/c1/level-ups/lu-1'));
  assert.ok(!STORY_PATH.test('/campaigns/c1/level-ups/mine/extra'));
  assert.ok(!STORY_PATH.test('/campaigns/c1/entities/e1'));
});

test('label says the level for one and a count for several', () => {
  assert.deepEqual(label([{ id: 'a', to: 4 }]), { badge: '4', text: 'Level 4', hint: 'Tap to open' });
  assert.deepEqual(label([{ id: 'a', to: 4 }, { id: 'b', to: 7 }]), { badge: '2', text: '2 level-ups', hint: 'Tap to open' });
});

test('rowsOf reads a bare array or {data}', () => {
  assert.deepEqual(rowsOf([1]), [1]);
  assert.deepEqual(rowsOf({ data: [2] }), [2]);
  assert.deepEqual(rowsOf(null), []);
});

test('isEditable is true where keys are being written', () => {
  const el = (tagName, extra = {}) => ({ nodeType: 1, tagName, getAttribute: (n) => (n === 'type' ? extra.type || null : null), isContentEditable: !!extra.ce });
  assert.equal(isEditable(el('TEXTAREA')), true);
  assert.equal(isEditable(el('INPUT')), true);
  assert.equal(isEditable(el('INPUT', { type: 'search' })), true);
  assert.equal(isEditable(el('INPUT', { type: 'checkbox' })), false);
  assert.equal(isEditable(el('BUTTON')), false);
  assert.equal(isEditable(el('DIV', { ce: true })), true);
  assert.equal(isEditable(el('DIV')), false);
  assert.equal(isEditable(null), false);
});

test('motionLevel: Off, Calm or full, and a device asking for less is Off', () => {
  const html = (attrs = {}) => ({ getAttribute: (n) => attrs[n] || null, hasAttribute: (n) => n in attrs });
  assert.equal(motionLevel(html(), false), 'full');
  assert.equal(motionLevel(html({ 'data-motion': 'calm' }), false), 'calm');
  assert.equal(motionLevel(html({ 'data-motion': 'off' }), false), 'off');
  assert.equal(motionLevel(html({ 'data-view-motion': 'calm' }), false), 'calm');
  assert.equal(motionLevel(html({ 'data-cz-reduce': '' }), false), 'calm');
  assert.equal(motionLevel(html(), true), 'off', 'reduced motion on the device');
  assert.equal(motionLevel(html({ 'data-motion': 'calm' }), true), 'off');
});

test('the pause before the pill is two seconds', () => {
  assert.equal(IDLE_MS, 2000);
});
