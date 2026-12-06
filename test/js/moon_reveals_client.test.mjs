// moon_reveals_client.test.mjs — a player's copy of a hidden moon is marked
// revealed_only and carries day ranges; the calendar and the sky treat it as
// not there outside them, and leave an owner's moon (no revealed_only) alone.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const widgets = path.join(here, '..', '..', 'static', 'js', 'widgets');
const read = (f) => readFileSync(path.join(widgets, f), 'utf8');

function calendar(moons) {
  return {
    current_year: 5, current_month: 1, current_day: 6, leap_year_every: 0,
    months: [{ name: 'A', days: 30, sort_order: 0 }], weekdays: [{ name: 'One', sort_order: 0 }], moons,
  };
}
const day = (d) => ({ year: 5, month: 1, day: d });
const umbra = (over) => Object.assign({
  id: 7, name: 'Umbra', cycle_days: 29, phase_offset: 3, hidden_from_players: true, revealed_only: true,
  reveals: [{ kind: 'days', start: day(3), end: day(4) }],
}, over);

function calView(moons, dm) {
  const defs = {};
  const sandbox = {
    module: { exports: {} }, console, Math, Intl,
    Chronicle: { escapeHtml, register(name, d) { defs[name] = d; } },
    document: { activeElement: null, querySelector: () => null, addEventListener() {} },
    window: {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(read('calendar_view.js'), sandbox);
  const { MoonMath, CalDate } = sandbox.module.exports;
  const cal = calendar(moons);
  MoonMath.index(cal);
  const v = Object.create(defs.calendar_view);
  Object.assign(v, { cal, canAuthorDmOnly: dm });
  return { v, MoonMath, abs: (d) => CalDate.dayIndex(cal, 5, 1, d) };
}

test('the calendar names a revealed-only moon on its days and nowhere else', () => {
  const { v, MoonMath, abs } = calView([umbra()], false);
  for (const [d, on] of [[2, false], [3, true], [4, true], [5, false]]) {
    assert.equal(MoonMath.revealed(v.cal.moons[0], abs(d)), on, 'day ' + d);
    assert.equal(v._gridMoons(abs(d)).length, on ? 1 : 0, 'grid day ' + d);
    assert.equal(MoonMath.unseen(v.cal.moons[0], abs(d)), !on);
  }
  assert.equal(MoonMath.label(v.cal.moons[0], abs(5)), 'Not shown');
});

test('a single-day reveal (no end) and an empty one', () => {
  const one = calView([umbra({ reveals: [{ kind: 'days', start: day(3) }] })], false);
  assert.equal(one.v._gridMoons(one.abs(3)).length, 1);
  assert.equal(one.v._gridMoons(one.abs(4)).length, 0);
  const none = calView([umbra({ reveals: [] })], false);
  assert.equal(none.v._gridMoons(none.abs(3)).length, 0);
});

test('an owner copy has no revealed_only and is drawn every day', () => {
  const { v, abs } = calView([umbra({ revealed_only: undefined, reveals: [{ kind: 'event', event_id: 'e1' }] })], true);
  assert.equal(v._gridMoons(abs(9)).length, 1);
});

test('other moons are unaffected by a revealed-only neighbour', () => {
  const { v, abs } = calView([{ id: 1, name: 'Pale', cycle_days: 29 }, umbra()], false);
  assert.deepEqual(v._gridMoons(abs(9)).map((m) => m.name), ['Pale']);
});

test('the sky leaves out a revealed-only moon outside its ranges', () => {
  const win = {};
  const ctx = vm.createContext({ window: win, document: { documentElement: { getAttribute: () => null } } });
  vm.runInContext(read('sky_world.js'), ctx);
  const SW = win.SkyWorld, cal = calendar([umbra()]), m = cal.moons[0];
  const at = (d) => SW.dayIndex(cal, 5, 1, d);
  assert.equal(SW.revealedOn(cal, m, at(2)), false);
  assert.equal(SW.revealedOn(cal, m, at(3)), true);
  assert.equal(SW.revealedOn(cal, m, at(4)), true);
  assert.equal(SW.revealedOn(cal, m, at(5)), false);
  assert.equal(SW.revealedOn(cal, { id: 1, name: 'Pale' }, at(9)), true);
  assert.equal(SW.revealedOn(cal, umbra({ _skyReveals: undefined, reveals: [] }), at(3)), false);
  assert.equal(SW.revealedOn(cal, umbra({ revealed_only: undefined }), at(9)), true);
});
