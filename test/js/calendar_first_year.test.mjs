// The calendar wizard's first year: what it makes must be what the import
// takes, and every moon must be named by its place in the list.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
global.window = global.window || global;
global.Chronicle = global.window.Chronicle = global.window.Chronicle || {};
const G = require('../../static/js/widgets/chronicle_gen.js');
global.window.ChronicleGen = G;
require('../../static/js/widgets/calendar_year_track.js');
const YT = global.Chronicle.calendarYearTrack.parts;
const FY = require('../../static/js/widgets/calendar_first_year.js');

const cal = () => {
  const r = G.calendar.generate({ seed: 'first-year', recipe: 'calendar.wild' });
  const moons = [['Selka', 29.5], ['Brine', 41], ['Umbra', 88]];
  return { ...r.preset.calendar, moons: moons.map(([name, cycle_days], i) => ({ name, cycle_days, phase_offset: i * 3, color: '#aabbcc' })) };
};
const all = { seed: 'y1', weather: 'temperate', events: 'events.frontier', sky: 'sky.classic', history: 'history.kingdom', busy: '0.5' };

test('nothing chosen adds nothing', () => {
  const c = cal();
  const out = FY.make(G, YT, c, { seed: 'y1', moons: c.moons });
  assert.deepEqual([out.events.length, out.weather, out.eras], [0, null, null]);
  assert.match(FY.sentence(out.counts), /Nothing yet/);
});

test('every choice has something to offer and makes something', () => {
  const o = FY.options(G, YT), c = cal();
  for (const k of ['weather', 'events', 'sky', 'history']) {
    assert.equal(o[k][0][0], 'none');
    assert.ok(o[k].length > 1, k);
    for (const [id] of o[k].slice(1)) {
      const out = FY.make(G, YT, c, { seed: 'y1', moons: c.moons, [k]: id });
      assert.ok(k === 'weather' ? out.weather.days.length : out.events.length, `${k} ${id}`);
    }
  }
});

test('a full year has dates on the calendar, weather for each day and ages that meet', () => {
  const c = cal();
  const out = FY.make(G, YT, c, { ...all, moons: c.moons });
  for (const e of out.events) {
    assert.ok(e.month >= 1 && e.month <= c.months.length, e.name);
    assert.ok(e.day >= 1 && e.day <= c.months[e.month - 1].days + (c.months[e.month - 1].leap_year_days || 0), e.name);
    assert.ok(!e.payload || typeof e.payload === 'string', 'the import takes a payload as text');
  }
  assert.ok(out.weather.days.length >= c.months.reduce((n, m) => n + m.days, 0));
  assert.ok(out.weather.days.every((d) => d.year === c.current_year));
  assert.ok(out.eras.length > 1);
  assert.equal(out.eras.at(-1).name, c.eras[0].name, 'the age they live in stays');
  assert.equal(out.eras.at(-1).end_year, undefined);
  assert.ok(out.eras.every((e) => /^#[0-9a-f]{6}$/i.test(e.color)));
  assert.ok(out.eras.every((e) => !('description' in e)), 'players read era descriptions, and history is the Director’s');
  assert.deepEqual(out, FY.make(G, YT, c, { ...all, moons: c.moons }), 'the same seed makes the same year');
});

test('the third moon gets its own full nights, and only it', () => {
  const c = cal(), m = c.moons[2];
  const out = FY.make(G, YT, c, { seed: 'y1', moons: c.moons, nights: { 2: { type: 'blood', often: '3' } } });
  assert.equal(out.events.length, 1);
  const e = out.events[0];
  assert.deepEqual(e.recurrence_rule, { match: [{ kind: 'moon_phase', moon_id: 3, phase: 'full' }], every: 3 });
  assert.deepEqual(JSON.parse(e.payload), { type: 'blood', moons: [3] });
  assert.ok(e.name.includes(m.name));
});

test('a hidden moon is never named in what players will see', () => {
  const c = cal(), hidden = { name: 'Vashtara', cycle_days: 40, phase_offset: 0, color: '#553366', hidden_from_players: true };
  const out = FY.make(G, YT, c, { ...all, moons: [...c.moons, hidden], nights: { 3: { type: 'eclipse', often: '1' } } });
  assert.ok(!JSON.stringify(out).includes('Vashtara'));
  assert.ok(out.events.every((e) => !e.payload || !(JSON.parse(e.payload).moons || []).includes(4)));
  assert.equal(FY.hiddenPayload({ type: 'eclipse' }, 4), '{"type":"eclipse","moons":[4]}');
  assert.equal(FY.hiddenPayload(undefined, 4), null);
});

test('a festival is not made a second time', () => {
  const c = cal();
  const names = new Set((c.festivals || []).map((f) => f.name));
  assert.ok(names.size);
  const out = FY.make(G, YT, c, { ...all, events: 'events.festive', moons: c.moons });
  assert.deepEqual(out.events.filter((e) => names.has(e.name) && e.year === c.current_year).map((e) => e.name), []);
});

test('no generated month is empty, since a saved month has at least one day', () => {
  for (const recipe of ['gregorian-like', 'harptos-like', 'dwarven', 'lunar', 'wild']) {
    for (let i = 0; i < 12; i++) {
      const c = G.calendar.generate({ seed: `m${i}`, recipe: `calendar.${recipe}` }).preset.calendar;
      assert.ok(c.months.every((m) => m.days >= 1), `${recipe} ${i}`);
    }
  }
});
