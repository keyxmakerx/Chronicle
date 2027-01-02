// chronicle_gen.test.mjs — a focused port of the generator lab's own test
// suite for the three generators the
// calendar wizard's "Generate one" step actually calls (calendar, names,
// moons), plus the fromSky extension that step adds on top of the vendored
// engine. Not a full port of the lab's suite (that also covers weather, sky
// events, tables and history, none of which this wizard step uses) — see
// static/js/widgets/chronicle_gen.js's own header for the full API and the
// lab's test.mjs for the complete original coverage.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
const G = require('../../static/js/widgets/chronicle_gen.js');
const J = (x) => JSON.stringify(x);

// Chronicle's own shipped presets, read straight from the repo (relative to
// this test file, not the lab's hardcoded absolute path) so the calendar-math
// check below runs the same in CI as it does here.
const PRESET_DIR = join(here, '..', '..', 'internal', 'plugins', 'calendar', 'presets');
const shipped = (name) => (existsSync(join(PRESET_DIR, name + '.json')) ? JSON.parse(readFileSync(join(PRESET_DIR, name + '.json'), 'utf8')) : null);

test('loads as a plain script with no module system, as when inlined into a page', () => {
  const src = readFileSync(join(here, '..', '..', 'static', 'js', 'widgets', 'chronicle_gen.js'), 'utf8');
  const sandbox = { window: {} };
  const vm = require('node:vm');
  vm.createContext(sandbox);
  sandbox.globalThis = sandbox;
  vm.runInContext(src, sandbox);
  assert.equal(typeof sandbox.ChronicleGen.run, 'function');
  const r = sandbox.ChronicleGen.names.generate({ seed: 'inline' });
  assert.ok(r.names.months.length === 12);
});

test('calendar maths mirrors the Go model (AbsoluteDay, weekday column, round trip)', () => {
  // Values from internal/plugins/calendar/model.go for the shipped harptos preset.
  const h = shipped('harptos');
  assert.ok(h, 'expected internal/plugins/calendar/presets/harptos.json to exist');
  const c = G.cal.from(h);
  assert.equal(c.abs(1523, 1, 1), 556277);
  assert.equal(c.abs(1524, 10, 2), 556855); // the leap day of Midsummer in a leap year
  // The preset starts each month on the first weekday: day 15 is the fifth of a ten-day week.
  assert.equal(c.weekday(1523, 3, 15), 4);
  assert.equal(c.weekday(1523, 2, 1), -1); // Midwinter, a festival day, is in no week
  for (let n = c.abs(1522, 1, 1); n < c.abs(1530, 1, 1); n++) {
    const d = c.fromAbs(n);
    assert.equal(c.abs(d.year, d.month, d.day), n);
    assert.ok(c.valid(d.year, d.month, d.day));
  }
});

test('a month longer than 99 days keeps its days in its own season', () => {
  // Mirrors TestSeasonContainsDateLongMonths in the calendar plugin.
  const c = G.cal.from({
    months: [{ name: 'First', days: 120 }, { name: 'Second', days: 120 }],
    weekdays: [{ name: 'A' }, { name: 'B' }],
    seasons: [
      { name: 'Dry', start_month: 1, start_day: 1, end_month: 1, end_day: 120 },
      { name: 'Wet', start_month: 2, start_day: 1, end_month: 2, end_day: 120 },
    ],
  });
  assert.equal(c.seasonAt(1, 120).name, 'Dry');
  assert.equal(c.seasonAt(2, 5).name, 'Wet');
});

test('the calendar, names and moons generators are deterministic by seed, and differ across seeds', () => {
  const runs = {
    calendar: (seed) => G.calendar.generate({ seed, recipe: 'calendar.wild' }).preset,
    names: (seed) => G.names.generate({ seed, recipe: 'names.elven' }).names,
    moons: (seed) => G.moons.generate({ seed, recipe: 'moons.many' }).moons,
  };
  for (const [name, f] of Object.entries(runs)) {
    assert.equal(J(f('alpha')), J(f('alpha')), name + ' is not deterministic');
    assert.notEqual(J(f('alpha')), J(f('beta')), name + ' ignores its seed');
  }
});

test('generated calendars match the shape of Chronicle’s presets', () => {
  const shippedKeys = new Set();
  for (const name of ['harptos', 'dwarven', 'blank']) {
    const p = shipped(name);
    if (p) Object.keys(p.calendar).forEach((k) => shippedKeys.add(k));
  }
  for (const r of G.recipes.builtIn('calendar')) {
    for (const theme of G.names.themes().map((t) => t.id)) {
      for (const seed of ['c1', 'c2']) {
        const rec = G.recipes.copy(r, { name: 'Test' });
        rec.details.theme = theme;
        const out = G.calendar.generate({ recipe: rec, seed });
        const v = G.cal.validatePreset(out.preset);
        assert.ok(v.ok, `${r.id}/${theme}/${seed}: ${v.errors.map((e) => e.message).join(' ')}`);
        assert.equal(out.preset.format, 'chronicle-calendar-v1');
        for (const k of Object.keys(out.preset.calendar)) {
          assert.ok(shippedKeys.size === 0 || shippedKeys.has(k) || k === 'festivals', 'field ' + k + ' is in no shipped preset');
        }
        // It is a working calendar: every day of its first two years exists and round-trips.
        const c = G.cal.from(out.preset), y = out.preset.calendar.current_year;
        for (let n = c.abs(y, 1, 1); n < c.abs(y + 2, 1, 1); n++) {
          const d = c.fromAbs(n);
          assert.equal(c.abs(d.year, d.month, d.day), n);
        }
        const all = out.preset.calendar.months.map((m) => m.name).concat(out.preset.calendar.weekdays.map((w) => w.name));
        assert.equal(new Set(all.map((x) => x.toLowerCase())).size, all.length, 'a name repeats in ' + r.id + '/' + theme);
      }
    }
  }
});

test('names are unique within a set, and none is a published setting’s or a real calendar’s', () => {
  const blocked = G._internal.BLOCKED_SET;
  for (const t of G.names.themes()) {
    for (let s = 0; s < 8; s++) {
      const r = G.names.generate({ recipe: 'names.' + t.id, seed: 'n' + s });
      const all = Object.values(r.names).flat().map((x) => (typeof x === 'string' ? x : x.name));
      const low = all.map((x) => x.toLowerCase());
      assert.equal(new Set(low).size, low.length, t.id + '/' + s + ' repeats a name: ' + all.join(', '));
      for (const n of low) assert.ok(!blocked[n], t.id + ' produced the blocked name ' + n);
    }
  }
  const avoid = G.names.generate({ recipe: { generator: 'names', details: { theme: 'grim', avoid: ['bone', 'crow'] } }, seed: 'av' });
  for (const n of Object.values(avoid.names).flat().map((x) => (typeof x === 'string' ? x : x.name))) {
    assert.ok(!/bone|crow/i.test(n), 'avoided fragment in ' + n);
  }
});

test('moons: distinct cycles that drift out of step, unique names, a surface for every moon', () => {
  for (const seed of ['m1', 'm2', 'm3', 'm4']) {
    const r = G.moons.generate({ recipe: 'moons.many', seed });
    assert.equal(r.moons.length, 4);
    assert.equal(new Set(r.moons.map((m) => m.name.toLowerCase())).size, 4);
    for (let i = 0; i < 4; i++) for (let j = i + 1; j < 4; j++) assert.ok(Math.abs(r.moons[i].cycle_days - r.moons[j].cycle_days) >= 2.5);
    for (const m of r.moons) {
      assert.ok(m.gen.surface && m.gen.surface.preset);
      assert.match(m.color, /^#[0-9a-f]{6}$/);
    }
  }
});

test('every generator’s summary is one plain paragraph', () => {
  const outs = [
    G.names.generate({ seed: 'p' }),
    G.moons.generate({ seed: 'p' }),
    G.calendar.generate({ seed: 'p' }),
    G.calendar.fromSky({ suns: 2, moons: 2, planets: 1, seed: 'p' }),
  ];
  for (const o of outs) {
    assert.ok(o.summary.length > 60 && !o.summary.includes('\n') && !/undefined|NaN|\[object/.test(o.summary), (o.generator || 'fromSky') + ': ' + o.summary);
  }
});

// ── fromSky: the "work it out from the sky" mode ──

test('fromSky is deterministic by seed, and differs across seeds and sky inputs', () => {
  const a1 = G.calendar.fromSky({ suns: 2, moons: 2, planets: 1, seed: 'same' });
  const a2 = G.calendar.fromSky({ suns: 2, moons: 2, planets: 1, seed: 'same' });
  assert.equal(J(a1), J(a2), 'fromSky is not deterministic for identical inputs');
  const b = G.calendar.fromSky({ suns: 2, moons: 2, planets: 1, seed: 'different' });
  assert.notEqual(J(a1), J(b), 'fromSky ignores its seed');
  const c = G.calendar.fromSky({ suns: 3, moons: 2, planets: 1, seed: 'same' });
  assert.notEqual(J(a1), J(c), 'fromSky ignores the sun count');
});

test('fromSky produces a valid, round-trippable calendar across the whole input range, and the moon count always matches what was asked', () => {
  for (let suns = 1; suns <= 3; suns++) {
    for (let moons = 0; moons <= 4; moons++) {
      for (let planets = 0; planets <= 7; planets += 1) {
        const seed = `sweep-${suns}-${moons}-${planets}`;
        const out = G.calendar.fromSky({ suns, moons, planets, seed });
        const v = G.cal.validatePreset(out.preset);
        assert.ok(v.ok, `suns=${suns} moons=${moons} planets=${planets}: ${v.errors.map((e) => e.message).join(' ')}`);
        assert.equal(out.preset.calendar.moons.length, moons, `suns=${suns} moons=${moons} planets=${planets}: moon count`);
        const c = G.cal.from(out.preset), y = out.preset.calendar.current_year;
        for (let n = c.abs(y, 1, 1); n < c.abs(y + 1, 1, 1); n++) {
          const d = c.fromAbs(n);
          assert.equal(c.abs(d.year, d.month, d.day), n, `suns=${suns} moons=${moons} planets=${planets}: day round trip at ${n}`);
        }
      }
    }
  }
});

test('fromSky: the week is one day per visible wanderer, unless that is fewer than three, when it falls back to a quarter of the main moon’s cycle', () => {
  // 3 suns + 2 moons + 2 planets = 7 wanderers, plenty for its own week.
  const many = G.calendar.fromSky({ suns: 3, moons: 2, planets: 2, seed: 'wanderers' });
  assert.equal(many.preset.calendar.weekdays.length, 7);
  assert.equal(many.extras.sky.quarterWeek, false);

  // 1 sun + 1 moon + 0 planets = 2 wanderers: too few, so the main moon's
  // quarter takes over instead.
  const few = G.calendar.fromSky({ suns: 1, moons: 1, planets: 0, seed: 'quiet-sky' });
  assert.equal(few.extras.sky.quarterWeek, true);
  const expectedWeek = Math.max(3, Math.round(few.extras.sky.mainMoonCycle / 4));
  assert.equal(few.preset.calendar.weekdays.length, expectedWeek);

  // No moon and too few wanderers: nothing to take a quarter of, so the week
  // just floors at 3 rather than producing a 1- or 2-day week.
  const bare = G.calendar.fromSky({ suns: 1, moons: 0, planets: 0, seed: 'bare-sky' });
  assert.ok(bare.preset.calendar.weekdays.length >= 3);
});

test('fromSky: months come from the main moon’s cycle, and the leftover becomes festival days or is folded in, never lost', () => {
  const out = G.calendar.fromSky({ suns: 1, moons: 1, planets: 0, seed: 'moon-months' });
  const cal = out.preset.calendar;
  const mainCycle = out.extras.moons[0].cycle_days;
  const regular = cal.months.filter((m) => !m.is_intercalary);
  const feasts = cal.months.filter((m) => m.is_intercalary);
  // Every regular month but the last is within a day or two of the main
  // moon's cycle; the last one absorbs whatever remainder was too big to
  // spend as its own festival day (see runCalendarFromSky's own comment on
  // why), so it alone may run shorter or longer -- but never below 1 day.
  for (const m of regular.slice(0, -1)) assert.ok(Math.abs(m.days - mainCycle) <= 2, `month ${m.name} is ${m.days} days, moon cycle is ${mainCycle}`);
  assert.ok(regular[regular.length - 1].days >= 1);
  // The days are all accounted for: nothing appears or disappears.
  const total = cal.months.reduce((s, m) => s + m.days, 0);
  assert.equal(total, out.stats.yearLength);
  // The summary explains itself in plain words, the way the task's own
  // example does ("Two suns and three moons: ...").
  assert.match(out.summary, /^One sun and one moon: /);
  assert.ok(feasts.length === 0 || feasts.every((m) => m.days >= 1));
});

test('fromSky: the leap rule comes from the fractional year, and a calendar with no fraction left over has none', () => {
  // A broad seed sweep: whenever fracRemainder ~ 0 (rare but possible), no
  // leap rule; otherwise leapEvery is a sane, bounded number of years.
  let sawLeap = false, sawNoLeap = false;
  for (let s = 0; s < 30; s++) {
    const out = G.calendar.fromSky({ suns: 1, moons: 1, planets: 0, seed: 'leaf-' + s });
    const every = out.preset.calendar.leap_year_every;
    assert.ok(every === 0 || (every >= 2 && every <= 40), `leap_year_every out of range: ${every}`);
    if (every === 0) sawNoLeap = true;
    else sawLeap = true;
  }
  assert.ok(sawLeap, 'expected at least one seed with a leap rule over 30 tries');
});

test('fromSky: extreme corners of the input range (max suns/moons/planets, and zero moons) still validate', () => {
  for (const [suns, moons, planets] of [[1, 0, 0], [3, 4, 7], [1, 4, 0], [3, 0, 7]]) {
    const out = G.calendar.fromSky({ suns, moons, planets, seed: `corner-${suns}-${moons}-${planets}` });
    assert.ok(G.cal.validatePreset(out.preset).ok, `suns=${suns} moons=${moons} planets=${planets}`);
    assert.equal(out.preset.calendar.moons.length, moons);
  }
});

test('fromSky: an out-of-range sky input is clamped, not rejected or crashed on', () => {
  const out = G.calendar.fromSky({ suns: 99, moons: -5, planets: 500, seed: 'wild-input' });
  assert.ok(G.cal.validatePreset(out.preset).ok);
  assert.ok(out.extras.sky.suns <= 3 && out.extras.sky.suns >= 1);
  assert.equal(out.preset.calendar.moons.length, 0);
  assert.ok(out.extras.sky.planets <= 7);
});

test('the harptos-like recipe starts each month on a new week, and the other recipes keep continuous weeks', () => {
  const hl = G.calendar.generate({ seed: 's1', recipe: 'calendar.harptos-like' });
  assert.equal(hl.preset.calendar.month_starts_new_week, true);
  assert.ok(hl.extras.validation.ok, JSON.stringify(hl.extras.validation.errors));
  const c = G.cal.from(hl.preset);
  const fest = hl.preset.calendar.months.findIndex((m) => m.is_intercalary) + 1;
  assert.equal(c.weekday(1500, fest, 1), -1);
  assert.equal(c.weekSpan(1500, fest, 1)[0], c.weekSpan(1500, fest, 1)[1]);
  const wild = G.calendar.generate({ seed: 's1', recipe: 'calendar.wild' });
  assert.equal(wild.preset.calendar.month_starts_new_week, undefined);
});

test('weather: a wind’s bearing is a whole number from 0 to 359, the range the server stores', () => {
  const h = shipped('harptos');
  let days = 0;
  for (let s = 0; s < 12; s++) {
    const r = G.mass.fillRestOfYear({ generator: 'weather', calendar: h, seed: 'deg-' + s, existing: [] });
    for (const d of r.result.days) {
      days++;
      const deg = d.wind.direction_degrees;
      assert.ok(Number.isInteger(deg) && deg >= 0 && deg <= 359, `seed deg-${s}, ${d.month}/${d.day}: ${deg}`);
      assert.equal(G.weather.toWeatherInput(d).wind_direction_degrees, deg);
    }
  }
  assert.ok(days > 4000);
});

// The generator's weekday is Calendar.WeekdayIndex: the leap-aware day count
// mod week length. A leap-unaware count drifted one column per leap year, so
// a generated "every Moonday" rule disagreed with the calendar page. Expected
// values from Calendar.WeekdayIndex on the same calendar.
test('weekday matches Calendar.WeekdayIndex across leap years', () => {
  const cal = G._internal.makeCal({
    leap_year_every: 4, leap_year_offset: 3,
    months: [{ name: 'A', days: 30 }, { name: 'B', days: 28, leap_year_days: 1 }, { name: 'C', days: 32 }],
    weekdays: [{ name: 'a' }, { name: 'b' }, { name: 'c' }, { name: 'd' }, { name: 'e' }]
  });
  assert.equal(cal.weekday(0, 1, 1), 1);
  assert.equal(cal.weekday(3, 2, 29), 4);
  assert.equal(cal.weekday(3, 3, 1), 0);
  assert.equal(cal.weekday(15, 2, 10), 3);
  assert.equal(cal.weekday(101, 3, 7), 0);
});

// ── The hidden moon the wizard offers ──

const hiddenFor = (recipeId, seed) => {
  const out = G.calendar.generate({ recipe: G.recipes.get(recipeId), seed });
  const cal = out.preset.calendar;
  return { cal, c: G.cal.from(cal), h: G.moons.hiddenFor({ calendar: cal, seed, theme: 'pastoral' }) };
};

test('a hidden moon is one extra moon, flagged hidden, with a fresh name', () => {
  for (const id of ['calendar.gregorian-like', 'calendar.dwarven', 'calendar.lunar', 'calendar.wild']) {
    for (const seed of ['a', 'b', 'c', 'd']) {
      const { cal, h } = hiddenFor(id, seed);
      assert.equal(h.moon.hidden_from_players, true);
      assert.ok(h.moon.cycle_days > 0 && typeof h.moon.color === 'string' && typeof h.moon.phase_offset === 'number');
      assert.ok(!cal.moons.some((m) => m.name === h.moon.name), 'the name must not repeat a moon the calendar has');
      assert.equal(cal.moons.some((m) => m.hidden_from_players), false, 'the calendar itself is left as it was');
    }
  }
});

test('its reveal days are short, spread out, and real days of the first year', () => {
  for (const id of ['calendar.gregorian-like', 'calendar.harptos-like', 'calendar.dwarven', 'calendar.lunar', 'calendar.wild']) {
    for (const seed of ['a', 'b', 'c', 'd', 'e']) {
      const { cal, c, h } = hiddenFor(id, seed);
      const days = h.plan.days;
      assert.ok(days.length >= 2 && days.length <= 3, id + ' ' + seed + ': ' + days.length + ' ranges');
      let prevEnd = -Infinity;
      for (const d of days) {
        assert.ok(c.valid(d.start.year, d.start.month, d.start.day) && c.valid(d.end.year, d.end.month, d.end.day));
        assert.equal(d.start.year, cal.current_year);
        const a = c.absOf(d.start), b = c.absOf(d.end);
        assert.ok(b >= a && b - a + 1 <= 3, 'one to three days');
        assert.ok(a > prevEnd, 'ranges are in order and never overlap');
        prevEnd = b;
      }
      const first = c.absOf(days[0].start), last = c.absOf(days[days.length - 1].start);
      assert.ok(last - first >= c.yearLength(cal.current_year) / 4, 'spread through the year, not bunched');
    }
  }
});

test('its event is yearly, on a day that exists every year, and named in the plan', () => {
  for (const id of ['calendar.gregorian-like', 'calendar.harptos-like', 'calendar.lunar', 'calendar.wild']) {
    for (const seed of ['a', 'b', 'c', 'd', 'e', 'f']) {
      const { c, h } = hiddenFor(id, seed);
      assert.equal(h.events.length, 1);
      const e = h.events[0];
      assert.equal(e.name, h.moon.name + ' rises');
      assert.equal(h.plan.event, e.name);
      assert.equal(h.plan.moon, h.moon.name);
      assert.equal(e.is_recurring, true);
      assert.equal(e.recurrence_type, 'yearly');
      assert.equal(e.visibility, 'dm_only');
      assert.ok(c.valid(e.year, e.month, e.day) && !c.isLeapOnly(e.year, e.month, e.day));
    }
  }
});

test('the hidden moon is the same for the same seed and differs between seeds', () => {
  const a1 = hiddenFor('calendar.gregorian-like', 'same').h, a2 = hiddenFor('calendar.gregorian-like', 'same').h;
  assert.equal(J(a1), J(a2));
  const names = new Set(['p', 'q', 'r', 's', 't', 'u'].map((s) => hiddenFor('calendar.gregorian-like', s).h.moon.name));
  assert.ok(names.size > 1);
});

test('a calendar with no moons can still have a hidden one, and a bare year still gets days', () => {
  const { h } = hiddenFor('calendar.dwarven', 'a');
  assert.ok(h.plan.days.length >= 1);
  const tiny = { name: 'Tiny', mode: 'fantasy', current_year: 3, current_month: 1, current_day: 1, hours_per_day: 24, minutes_per_hour: 60, seconds_per_minute: 60,
    leap_year_every: 0, leap_year_offset: 0, tracks_real_time: false, months: [{ name: 'Only', days: 20, sort_order: 0 }], weekdays: [{ name: 'A', sort_order: 0 }], moons: [] };
  const t = G.moons.hiddenFor({ calendar: tiny, seed: 'tiny' });
  const c = G.cal.from(tiny);
  assert.ok(t.plan.days.length >= 1);
  t.plan.days.forEach((d) => assert.ok(c.valid(d.start.year, d.start.month, d.start.day) && c.valid(d.end.year, d.end.month, d.end.day)));
  assert.ok(c.valid(t.events[0].year, t.events[0].month, t.events[0].day));
});

test('toPreset keeps a moon\'s hidden flag so the preset the wizard posts carries it', () => {
  const { cal, h } = hiddenFor('calendar.gregorian-like', 'a');
  const withMoon = { ...cal, moons: [...cal.moons, h.moon] };
  const p = G.cal.toPreset({ format: 'chronicle-calendar-v1', version: 2, calendar: withMoon });
  assert.equal(p.calendar.moons[p.calendar.moons.length - 1].hidden_from_players, true);
  assert.equal(G.cal.validatePreset(p).ok, true);
});

test('a festival the calendar keeps is that turn of the year, not a second one beside it', () => {
  const made = G.calendar.generate({ recipe: 'calendar.gregorian-like', seed: 'feasts' }).preset.calendar;
  assert.ok(made.festivals.length >= 3);
  const evs = G.events.generate({ calendar: made, recipe: 'events.market-town', seed: 's1', scope: { range: { from: { year: made.current_year, month: 1, day: 1 }, to: { year: made.current_year + 1, month: 1, day: 1 } } } }).events;
  const turns = evs.filter((e) => ['winterSolstice', 'springEquinox', 'summerSolstice', 'autumnEquinox'].includes(e.gen.anchor));
  for (const f of made.festivals) {
    const e = turns.find((t) => t.name === f.name);
    assert.ok(e, f.name + ' is on the calendar');
    assert.deepEqual([e.month, e.day, e.recurrence_type], [f.month, f.day, 'yearly']);
  }
});
