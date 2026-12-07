// calendar_moon_reveals.test.mjs — the rules behind a hidden moon's reveals
// on the calendar: which days of a month get the Director's line, how a
// painting becomes the fewest writes, and how a reveal reads in the list.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const widgets = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', '..', 'static', 'js', 'widgets');

function load() {
  const sandbox = {
    module: { exports: {} }, console, Math, Intl,
    Chronicle: { escapeHtml, register() {} },
    document: { activeElement: null, querySelector: () => null, addEventListener() {} },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(path.join(widgets, 'calendar_view.js'), 'utf8'), sandbox);
  sandbox.module = { exports: {} };
  vm.runInContext(readFileSync(path.join(widgets, 'calendar_moon_reveals.js'), 'utf8'), sandbox);
  return sandbox.module.exports;
}
// Objects built inside the vm have another realm's prototypes; compare them as JSON.
const plain = (x) => JSON.parse(JSON.stringify(x));
const R = load();

const cal = {
  current_year: 100, current_month: 1, current_day: 1, leap_year_every: 0,
  months: ['Firstfrost', 'Deepwinter', 'Thaw'].map((name, i) => ({ name, days: 30, sort_order: i })),
  weekdays: ['One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven'].map((name, i) => ({ name, sort_order: i })),
};
const w = (y, m, d) => ({ year: y, month: m, day: d });
const days = (id, a, b) => ({ id, kind: 'days', start: a, end: b });
const moonOf = (reveals) => ({ id: 1, name: 'Umbra', hidden_from_players: true, reveals });
const key = (y, m, d) => ({ y, m, d });
const none = () => [];

function paintOf(reveals, ...changes) {
  const p = R.newPaint(cal, moonOf(reveals));
  for (const [m, d, on] of changes) R.setPainted(p, key(100, m, d), on);
  return p;
}
const show = (plan) => plain({
  remove: plan.remove,
  add: plan.add.map((a) => `${a.start.month}/${a.start.day}-${a.end.month}/${a.end.day}`),
});

test('a days reveal marks exactly its days, ends included', () => {
  const got = R.revealedDays(cal, moonOf([days(1, w(100, 1, 20), w(100, 1, 22))]), 100, 1, none);
  assert.deepEqual(plain(Object.keys(got).map(Number)), [20, 21, 22]);
});

test('a reveal that begins in another month marks the days it covers here', () => {
  const m = moonOf([days(1, w(100, 1, 29), w(100, 2, 2))]);
  assert.deepEqual(plain(Object.keys(R.revealedDays(cal, m, 100, 2, none)).map(Number)), [1, 2]);
  assert.deepEqual(plain(Object.keys(R.revealedDays(cal, m, 100, 1, none)).map(Number)), [29, 30]);
  assert.deepEqual(plain(R.revealedDays(cal, m, 100, 3, none)), {});
});

test('an event reveal marks the days the grid draws that event, and no other', () => {
  const m = moonOf([{ id: 2, kind: 'event', event_id: 'blood' }]);
  const on = { 14: [{ id: 'blood' }], 15: [{ id: 'blood' }, { id: 'other' }], 3: [{ id: 'other' }] };
  const got = R.revealedDays(cal, m, 100, 1, (d) => on[d] || []);
  assert.deepEqual(plain(Object.keys(got).map(Number)), [14, 15]);
});

test('a moon with no reveals marks nothing', () => {
  assert.deepEqual(plain(R.revealedDays(cal, moonOf([]), 100, 1, none)), {});
  assert.deepEqual(plain(R.revealedDays(cal, { id: 1 }, 100, 1, none)), {});
});

test('painted days read from what is stored until a stroke changes them', () => {
  const p = paintOf([days(1, w(100, 1, 20), w(100, 1, 22))]);
  assert.equal(R.isPainted(p, key(100, 1, 21)), true);
  assert.equal(R.isPainted(p, key(100, 1, 23)), false);
  R.setPainted(p, key(100, 1, 21), false);
  R.setPainted(p, key(100, 1, 23), true);
  assert.equal(R.isPainted(p, key(100, 1, 21)), false);
  assert.equal(R.isPainted(p, key(100, 1, 23)), true);
});

test('putting a day back leaves nothing to save', () => {
  const p = paintOf([days(1, w(100, 1, 20), w(100, 1, 22))], [1, 21, false], [1, 21, true], [1, 5, true], [1, 5, false]);
  assert.deepEqual(plain(p.delta), {});
  assert.deepEqual(plain(R.planPaint(p)), { remove: [], add: [] });
});

test('painted days that touch become one range', () => {
  const plan = paintOf([], [1, 14, true], [1, 15, true], [1, 16, true], [1, 20, true], [1, 21, true]);
  assert.deepEqual(show(R.planPaint(plan)), { remove: [], add: ['1/14-1/16', '1/20-1/21'] });
});

test('a range runs across a month and a year end', () => {
  const p = R.newPaint(cal, moonOf([]));
  R.setPainted(p, key(100, 3, 30), true);
  R.setPainted(p, key(101, 1, 1), true);
  const plan = R.planPaint(p);
  assert.equal(plan.add.length, 1);
  assert.deepEqual(plain(plan.add[0]), { kind: 'days', start: w(100, 3, 30), end: w(101, 1, 1) });
});

test('painting a day beside a stored range grows that range, replacing it', () => {
  const plan = R.planPaint(paintOf([days(7, w(100, 1, 20), w(100, 1, 22))], [1, 23, true], [1, 24, true]));
  assert.deepEqual(show(plan), { remove: [7], add: ['1/20-1/24'] });
});

test('painting the gap between two stored ranges joins them', () => {
  const plan = R.planPaint(paintOf([days(1, w(100, 1, 10), w(100, 1, 12)), days(2, w(100, 1, 14), w(100, 1, 16))], [1, 13, true]));
  assert.deepEqual(show(plan), { remove: [1, 2], add: ['1/10-1/16'] });
});

test('clearing a day in the middle splits a range in two', () => {
  const plan = R.planPaint(paintOf([days(3, w(100, 1, 20), w(100, 1, 24))], [1, 22, false]));
  assert.deepEqual(show(plan), { remove: [3], add: ['1/20-1/21', '1/23-1/24'] });
});

test('clearing the end of a range shortens it; clearing all of it removes it', () => {
  assert.deepEqual(show(R.planPaint(paintOf([days(3, w(100, 1, 20), w(100, 1, 22))], [1, 22, false]))), { remove: [3], add: ['1/20-1/21'] });
  assert.deepEqual(show(R.planPaint(paintOf([days(3, w(100, 1, 20), w(100, 1, 21))], [1, 20, false], [1, 21, false]))), { remove: [3], add: [] });
});

test('a reveal the painting never touches is left alone', () => {
  const plan = R.planPaint(paintOf([days(1, w(100, 1, 2), w(100, 1, 3)), days(2, w(100, 3, 10), w(100, 3, 12))], [2, 8, true]));
  assert.deepEqual(show(plan), { remove: [], add: ['2/8-2/8'] });
});

test('a range the change did not alter is not rewritten', () => {
  // The painted day 12 touches range 1 (10 to 11) and so merges with it; range 2 sits apart and stays.
  const plan = R.planPaint(paintOf([days(1, w(100, 1, 10), w(100, 1, 11)), days(2, w(100, 1, 20), w(100, 1, 21))], [1, 12, true]));
  assert.deepEqual(show(plan), { remove: [1], add: ['1/10-1/12'] });
});

test('event reveals are not days reveals, so painting never reads or removes them', () => {
  const m = moonOf([{ id: 9, kind: 'event', event_id: 'blood' }, days(1, w(100, 1, 5), w(100, 1, 5))]);
  const p = R.newPaint(cal, m);
  assert.equal(p.iv.length, 1);
  R.setPainted(p, key(100, 1, 5), false);
  assert.deepEqual(show(R.planPaint(p)), { remove: [1], add: [] });
});

test('a reveal reads as its days, in the calendar\'s own month names', () => {
  assert.equal(R.rangeText(cal, days(1, w(100, 1, 20), w(100, 1, 22))), 'Firstfrost 20 to 22, 100');
  assert.equal(R.rangeText(cal, { start: w(100, 2, 4) }), 'Deepwinter 4, 100');
  assert.equal(R.rangeText(cal, days(1, w(100, 1, 29), w(100, 2, 2))), 'Firstfrost 29 to Deepwinter 2, 100');
  assert.equal(R.rangeText(cal, days(1, w(100, 3, 29), w(101, 1, 2))), 'Thaw 29, 100 to Firstfrost 2, 101');
});
