// sky_show.test.mjs — "Show it now" in the sky (sky_pane.js): a calendar read
// with sky_now draws that sky in place of the day's own, turns to it and back
// over a few seconds, and never outlives its time. And the Director's bar
// (calendar_sky_show.js): which moons and which hour it asks for.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'static', 'js', 'widgets');
function load() {
  const sandbox = {
    console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error, Date, isFinite, Promise, atob,
    Chronicle: { register() {}, escapeHtml: (s) => s },
    document: { documentElement: { classList: { contains: () => false }, hasAttribute: () => false, getAttribute: () => null } },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    sessionStorage: { getItem: () => null, setItem() {} },
    addEventListener() {}, removeEventListener() {}, setTimeout, clearTimeout, performance: { now: () => 0 },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const f of ['sky_world.js', 'sky_looks.js', 'sky_moon.js', 'sky_events.js', 'sky_2d.js', 'gl_shared.js', 'sky_real.js', 'sky_gl.js', 'sky_pane.js', 'calendar_sky_show.js']) {
    vm.runInContext(readFileSync(join(dir, f), 'utf8'), sandbox, { filename: f });
  }
  return sandbox;
}
const SOON = () => new Date(Date.now() + 6e5).toISOString();
const moon = (id, extra) => ({ id, name: 'M' + id, cycle_days: 29, phase_offset: id * 3, size: 1, ...extra });
const CAL = {
  name: 'T', current_year: 5, current_month: 6, current_day: 12, current_hour: 12, current_minute: 0,
  months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + i, days: 30 })), weekdays: [{ name: 'One' }],
  hours_per_day: 24, minutes_per_hour: 60, moons: [moon(1), moon(2)], weather: { preset_id: 'rain', preset_label: 'Rain' },
};
function sky(env, cal) {
  const model = { calendar: { ...CAL, ...cal }, todayEvents: [], dayWeather: null, skym: env.SkyWorld.makeSkym(CAL), landSeed: 1, width: 800, height: 150, reduced: false };
  let t = 0;
  return {
    model,
    at(dt) { t += dt; return env.SkyPane.Scene.state(model, t, dt); },
    run(s) { let st; for (let i = 0; i < s * 10; i++) st = this.at(.1); return st; },
  };
}
const BLOOD = { label: 'Blood moon', event: 'blood', moons: [2], hour: 22, ends_at: SOON() };

test('a shown weather stands in for the day’s own, and the day’s own comes back', () => {
  const env = load(), s = sky(env);
  assert.equal(s.run(1).weatherLabel, 'Rain');
  s.model.calendar.sky_now = { label: 'Blizzard', weather: { preset_id: 'blizzard', preset_label: 'Blizzard' }, ends_at: SOON() };
  assert.ok(s.at(.1).wx.snow < .3, 'it rolls in, it does not jump');
  const shown = s.run(40);
  assert.equal(shown.weatherLabel, 'Blizzard');
  assert.ok(shown.wx.snow > .7 && shown.wx.rain < .1);
  delete s.model.calendar.sky_now;
  const back = s.run(40);
  assert.equal(back.weatherLabel, 'Rain');
  assert.ok(back.wx.snow < .1 && back.wx.rain > .3);
  assert.equal(s.model.calendar.weather.preset_id, 'rain', 'the saved weather is never touched');
});

test('a blood moon at noon: the sun goes down, the moon climbs, and both go back', () => {
  const env = load(), s = sky(env), noon = s.run(1);
  s.model.calendar.sky_now = BLOOD;
  const first = s.at(.1);
  assert.ok(Math.abs(first.altSun - noon.altSun) < 2, 'the sun starts from where it is');
  assert.equal(first.pace, 2, 'drawn at the full rate while it turns');
  s.run(2);
  const mid = s.at(.1);
  assert.ok(mid.altSun < noon.altSun - 5 && mid.altSun > -40, 'on its way down: ' + mid.altSun);
  const night = s.run(8), M = night.moons.find((m) => m.mo.id === 2);
  assert.ok(night.altSun < -15, 'night');
  assert.ok(M.up && M.blood && M.x > 200 && M.x < 600 && M.y < night.L.hor * .8, 'the moon stands high in view');
  assert.ok(!night.moons.find((m) => m.mo.id === 1).blood, 'the other moon is left alone');
  delete s.model.calendar.sky_now;
  const day = s.run(10);
  assert.ok(Math.abs(day.altSun - noon.altSun) < .01, 'noon again');
  assert.ok(!day.moons.some((m) => m.blood));
  assert.equal(s.model.glide.show, null);
});

test('a page opened while a sky is shown opens on it, and a show that should be over is not drawn', () => {
  const env = load();
  assert.ok(sky(env, { sky_now: BLOOD }).at(.1).altSun < -15, 'no turning on the first frame');
  const late = sky(env, { sky_now: { ...BLOOD, ends_at: new Date(Date.now() - 2e5).toISOString() } });
  assert.ok(late.run(1).altSun > 20);
});

test('two moons shown meeting stand side by side', () => {
  const env = load(), st = sky(env, { sky_now: { ...BLOOD, event: 'conjunction', moons: [1, 2] } }).at(.1);
  const [a, b] = st.moons;
  assert.ok(a.up && b.up && Math.abs(a.x - b.x) < 60 && Math.abs(a.y - b.y) < 2, `${a.x},${a.y} ${b.x},${b.y}`);
});

test('a place that is always dark turns to night as the party arrives, keeps its weather, and lets go again', () => {
  const env = load(), s = sky(env, { current_hour: 12 });
  const noon = s.run(1);
  s.model.calendar.sky_place = { id: 'endless-night', label: 'Endless night', when: 'night' };
  const first = s.at(.1);
  assert.ok(Math.abs(first.altSun - noon.altSun) < 2, 'it turns, it does not jump');
  const night = s.run(8);
  assert.ok(night.altSun < -15 && night.wx.rain > .3, 'night, and still raining');
  assert.equal(night.weatherLabel, 'Endless night · Rain');
  s.model.calendar.sky_now = { ...BLOOD, hour: 12 };
  const shown = s.run(8);
  assert.ok(shown.altSun > 20 && shown.weatherLabel === 'Blood moon', 'what the Director shows wins');
  delete s.model.calendar.sky_now;
  assert.ok(s.run(8).altSun < -15, 'and the place has its night back');
  delete s.model.calendar.sky_place;
  assert.ok(Math.abs(s.run(8).altSun - noon.altSun) < .01);
  assert.equal(s.model.glide.show, null);
});

test('a place with lights of its own has them beside the day’s events, and one with a weather of its own looks like it', () => {
  const env = load();
  const lights = sky(env, { current_hour: 23, weather: null, sky_place: { id: 'northern-lights', label: 'Northern lights', event: 'aurora' } });
  lights.model.todayEvents = [{ id: 'e', year: 5, month: 6, day: 12, all_day: true, payload: JSON.stringify({ type: 'comet', moons: [] }) }];
  const none = sky(env, { current_hour: 23, weather: null }).run(1), st = lights.run(1);
  assert.ok(st.comets.length === 1 && st.aur && !none.aur?.length, JSON.stringify([st.comets.length, st.aur, none.aur]));
  assert.equal(st.weatherLabel, 'Northern lights · ' + none.weatherLabel);
  const storm = sky(env, { sky_place: { id: 'endless-storm', label: 'Endless storm', weather: 'thunderstorm' }, weather: null }).run(1);
  assert.equal(storm.weatherLabel, 'Endless storm');
  assert.ok(storm.wx.storm > .3);
});

test('the bar offers only moons the players can see, and reads the time of day from the sun', () => {
  const env = load(), { moonsOn, hourOf } = env.Chronicle.calendarSkyShow;
  const cal = { ...CAL, moons: [moon(1, { hidden_from_players: true }), moon(2), moon(3, { revealed_only: true, revealed_days: [] })] };
  assert.deepEqual([...moonsOn(cal)].map((m) => m.id), [2]);
  assert.equal(hourOf(CAL, ''), null);
  const h = (w, c = CAL) => hourOf(c, w).hour;
  assert.equal(h('noon'), 12);
  assert.ok(h('dawn') >= 4 && h('dawn') <= 8 && h('dusk') >= 16 && h('dusk') <= 21, h('dawn') + ' ' + h('dusk'));
  assert.equal(h('night', { ...CAL, hours_per_day: 20 }), 18, 'on a 20-hour day');
});
