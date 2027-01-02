// sky_weathers.test.mjs — the weathers drawn with a strong sky shape of their
// own (hanging pouches, lens clouds, St Elmo's fire, ball lightning, an
// eruption, sky leviathans, and the six wonders): each resolves from its built-in preset into what
// the painter draws, finite everywhere; the lenses and the volcano stand on
// the far range, the fire on the near wood's crowns, the balls low over the
// land; a change of weather grows them in without a jump; particle sets of
// different weathers never share a seed; and reduced motion holds them still.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const dir = join(here, '..', '..', 'static', 'js', 'widgets');

function load() {
  const sandbox = {
    console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error, Date, isFinite, atob,
    Chronicle: { register() {} },
    document: { documentElement: { classList: { contains: () => false }, hasAttribute: () => false, getAttribute: () => null } },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    sessionStorage: { getItem: () => null, setItem() {} },
    addEventListener() {}, removeEventListener() {}, setTimeout, clearTimeout, performance: { now: () => 0 },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const f of ['sky_world.js', 'sky_looks.js', 'sky_moon.js', 'sky_events.js', 'sky_2d.js', 'gl_shared.js', 'sky_real.js', 'sky_gl.js', 'sky_pane.js']) {
    vm.runInContext(readFileSync(join(dir, f), 'utf8'), sandbox, { filename: f });
  }
  return sandbox;
}

const W = 1000, H = 250;
const CAL = {
  name: 'Harptos', current_year: 1491, current_month: 6, current_day: 12, current_hour: 21, current_minute: 0,
  months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + i, days: 30 })), weekdays: [{ name: 'One' }],
  hours_per_day: 24, minutes_per_hour: 60,
  moons: [{ id: 1, name: 'Selûne', cycle_days: 30, phase_offset: 0, color: '#d9e1ec', size: 1 }],
};
const cal = (preset, hour) => Object.assign({}, CAL, { weather: { preset_id: preset }, current_hour: Math.floor(hour), current_minute: Math.round((hour % 1) * 60) });
function model(env, c, extra = {}) {
  return Object.assign({ calendar: c, todayEvents: [], dayWeather: null, skym: env.SkyWorld.makeSkym(c), landSeed: 1, width: W, height: H, reduced: false }, extra);
}
const state = (env, preset, hour, t = 5, extra) => env.SkyPane.Scene.state(model(env, cal(preset, hour), extra), t, -1);

// Every number anywhere in a value is finite.
function finite(v, what, seen = new Set()) {
  if (typeof v === 'number') { assert.ok(Number.isFinite(v), what + ' is ' + v); return; }
  if (!v || typeof v !== 'object' || seen.has(v)) return;
  seen.add(v);
  for (const [k, x] of Object.entries(v)) finite(x, what + '.' + k, seen);
}

const NEW = {
  'mammatus-sky': { effect: 'mammatus', hour: 19.4 },
  lenticular: { effect: 'lenticular', hour: 18.9 },
  'st-elmos-fire': { effect: 'st-elmo', hour: 21.6 },
  'ball-lightning': { effect: 'ball-lightning', hour: 21.2 },
  eruption: { effect: 'volcano', hour: 21 },
  leviathans: { effect: 'leviathans', hour: 15 },
  'storm-giant': { effect: 'storm-giant', hour: 17.5 },
  'held-rain': { effect: 'held-rain', hour: 17.2 },
  'blade-rain': { effect: 'blade-rain', hour: 17 },
  cloudfall: { effect: 'cloudfall', hour: 18.3 },
  'drowned-sky': { effect: 'drowned-sky', hour: 13 },
  'page-storm': { effect: 'page-storm', hour: 17.6 },
};
// The six wonders: the shape each hands the painter, and the program and picture that draw it.
const WONDER = {
  'storm-giant': ['giant', 'figure', 'fx_giant'], 'held-rain': ['heldrain', 'figure', null], 'blade-rain': ['blades', 'sprite', 'fx_blades'],
  cloudfall: ['cloudfall', 'figure', 'fx_smoke'], 'drowned-sky': ['drowned', 'water', null], 'page-storm': ['pages', 'figure', 'fx_pages'],
};
// What each weather hands the painter, from its frame state.
function drawn(st, preset) {
  const lk = st.look;
  if (WONDER[preset]) return st.fxItems.filter((f) => f.shape === WONDER[preset][0]);
  if (preset === 'mammatus-sky') return lk.air.filter((a) => a.t === 'pouch');
  if (preset === 'lenticular') return st.fxItems.filter((f) => f.shape === 'lens');
  if (preset === 'st-elmos-fire') return lk.parts.filter((p) => p.mode === 'ridge');
  if (preset === 'ball-lightning') return lk.parts.filter((p) => p.p === 'ball');
  if (preset === 'eruption') return st.fxItems.filter((f) => f.shape === 'eruption');
  return st.fxItems.filter((f) => f.shape === 'leviathan');
}
const strength = (list) => list.reduce((s, x) => s + (x.k != null ? x.k : x.a), 0);

test('each new preset resolves to its effect and hands the painter only finite numbers, its layers included', () => {
  const env = load(), L = env.SkyLooks;
  assert.equal(L.AIR.pouch, 8);
  for (const [id, want] of Object.entries(NEW)) {
    assert.equal(L.PRESET_EFFECT[id], want.effect, id);
    assert.ok(L.VOCAB.includes(want.effect), want.effect + ' is in the look editor vocabulary');
    for (const hour of [want.hour, 12, 2]) {
      const st = state(env, id, hour);
      assert.ok(st.look.effects.includes(want.effect), id);
      assert.ok(drawn(st, id).length > 0, id + ' at ' + hour + ' draws its own shape');
      finite(st.fxItems, id + ' fxItems'); finite(st.look.air, id + ' air'); finite(st.look.parts, id + ' parts');
      const F = env.SkyGL._frame(st);
      finite(F.U, id + ' light'); finite(F.ops, id + ' layers');
      if (id === 'mammatus-sky') assert.ok(F.ops.some((o) => o.t === 'sky_mammatus'), 'the pouches are a layer of their own');
    }
  }
});

test('every built-in weather is made of finite layers over every land, by day, at dusk and by night', () => {
  const env = load();
  for (const id of Object.keys(env.SkyLooks.PRESET_EFFECT)) ['mountains', 'forest', 'coast', 'desert', 'swamp', 'city'].forEach((land, i) => {
    const st = state(env, id, [12, 19.2, 1][i % 3], 5 + i, { calendar: Object.assign(cal(id, [12, 19.2, 1][i % 3]), { sky_land: land }) });
    const F = env.SkyGL._frame(st);
    finite(F.U, id + ' light over ' + land); finite(F.ops, id + ' layers over ' + land);
    assert.ok(F.ops.some((o) => o.t === 'land_' + land), id + ' stands behind the ' + land);
  });
});

test('night-shining clouds come after dark and not by day', () => {
  const env = load(), has = (hour) => env.SkyGL._frame(state(env, 'night-clouds', hour)).ops.some((o) => o.t === 'sky_nlc');
  assert.equal(has(1), true);
  assert.equal(has(12), false);
});

test('lens clouds stand over true peaks of the far range, kept whole in a narrow pane, and the volcano on the far ridge', () => {
  const env = load(), FX = env.SkyFX;
  const st = state(env, 'lenticular', 18.9);
  const lenses = st.fxItems.filter((f) => f.shape === 'lens');
  assert.equal(lenses.length, 2);
  // A true peak: the top of the ridge for a twentieth of the width either side.
  const peakAt = (x) => { const y = FX.ridgeAt(0, x, W, H); for (let d = -W * .05; d <= W * .05; d += 1) if (FX.ridgeAt(0, x + d, W, H) < y - .5) return false; return true; };
  // One over a peak near the edge moves in just far enough to stay whole.
  const half = (l) => H * .62 * l.sz * 1.08 * .71 + 4, moved = (l) => Math.abs(l.x - half(l)) < 1e-6 || Math.abs(l.x - (W - half(l))) < 1e-6;
  for (const l of lenses) assert.ok(peakAt(l.x) || moved(l), 'a lens is over a true peak at ' + l.x);
  assert.ok(FX.ridgeAt(0, lenses[0].x, W, H) <= FX.ridgeAt(0, lenses[1].x, W, H), 'the larger lens is over the higher peak');
  assert.ok(Math.abs(lenses[0].x - lenses[1].x) > W * .2, 'the peaks are apart');
  for (const l of lenses) {
    const peak = FX.ridgeAt(0, l.x, W, H);
    assert.ok(l.y < peak - H * .07 && l.y > peak - H * .15, 'a lens floats just over its peak');
    assert.equal(l.k, 1, 'at rest a lens is solid; cloud and fog haze it instead');
  }
  const narrow = env.SkyPane.Scene.state(model(env, cal('lenticular', 18.9), { width: 360, height: 160 }), 5, -1);
  for (const l of narrow.fxItems.filter((f) => f.shape === 'lens')) {
    const half = 160 * .62 * l.sz * 1.08 * .71;
    assert.ok(l.x - half >= 0 && l.x + half <= 360, 'a lens stays whole in a phone-width pane');
  }
  const er = state(env, 'eruption', 21).fxItems.find((f) => f.shape === 'eruption');
  assert.ok(Math.abs(er.y - (FX.ridgeAt(0, er.x, W, H) + H * .02)) < 1e-6, 'the cone stands on the far ridge');
});

test("St Elmo's fire burns only on tree crowns of the near wood that stand clear of the foreground", () => {
  const env = load(), FX = env.SkyFX;
  const st = state(env, 'st-elmos-fire', 21.6), p = st.look.parts.find((q) => q.mode === 'ridge');
  const crowns = FX.crowns(W, H);
  assert.ok(crowns.length > 10, 'the wood has crowns to burn on');
  let lit = 0;
  for (let t = 0; t < 30; t += 1.7) for (let i = 0; i < p.n; i++) {
    const o = FX.particle(p, i, t, W, H, 1.6, .5, 3.1);
    if (o.a <= 0) continue;
    lit++;
    assert.ok(crowns.some((c) => c[0] === o.x && c[1] === o.y), 'on a crown');
    assert.equal(o.y, FX.ridgeAt(2, o.x, W, H));
    assert.ok(FX.ridgeAt(2, o.x, W, H, true) - o.y > 1, 'a tree stands there, not bare ground');
    assert.ok(FX.ridgeAt(3, o.x, W, H) > o.y, 'the foreground does not cover it');
    assert.deepEqual(FX.particle(p, i, t, W, H, 1.6, .5, 3.1), o, 'the same moment draws the same fire');
  }
  assert.ok(lit > 50);
});

test('ball lightning wanders low, in front of the middle range, and never floats far', () => {
  const env = load(), FX = env.SkyFX;
  const p = state(env, 'ball-lightning', 21.2).look.parts.find((q) => q.p === 'ball');
  for (const [w, h] of [[W, H], [360, 160]]) {
    let lo = Infinity, hi = -Infinity;
    for (let t = 0; t < 60; t += .5) for (let i = 0; i < p.n; i++) {
      const o = FX.particle(p, i, t, w, h, Math.max(.65, Math.min(1.6, h / 150)), .4, 9);
      if (o.x < 0 || o.x > w) continue;
      assert.ok(o.y >= FX.ridgeAt(1, o.x, w, h), 'below the middle range\'s line at ' + o.x);
      lo = Math.min(lo, o.y / h); hi = Math.max(hi, o.y / h);
    }
    assert.ok(lo > .6, 'never high in the sky (' + lo + ')');
  }
});

test("St Elmo's fire keeps its prototype size in a full pane and takes its floor only in a short one", () => {
  const env = load();
  const p = state(env, 'st-elmos-fire', 21.6).look.parts.find((q) => q.mode === 'ridge');
  assert.deepEqual(Array.from(p.s), [3.4, 5.6]);
  assert.ok(p.rmin > 0);
});

test('particle sets of different weathers never share a seed, even when their names are the same length', () => {
  const env = load(), L = env.SkyLooks, FX = env.SkyFX;
  for (const [a, b] of [['leaves', 'petals'], ['embers', 'sparks'], ['wisps', 'motes'], ['volcano', 'st-elmo']]) {
    if (!L.EFFECTS[a] || !L.EFFECTS[b]) continue;
    const R = L.resolve({ id: 'x', like: 'clear', look: { effect: a, accents: [b] } });
    const seeds = R.parts.map((p, i) => FX.seedOf(p, i));
    assert.equal(new Set(seeds).size, seeds.length, a + ' and ' + b + ' draw different particles');
  }
});

test('a change from clear to each new weather grows it in smoothly, with nothing jumping', () => {
  const env = load();
  for (const [id, want] of Object.entries(NEW)) {
    const m = model(env, cal('clear', want.hour));
    let st = env.SkyPane.Scene.state(m, 0, -1), t = 0;
    assert.equal(drawn(st, id).length, 0, id + ' is not there under a clear sky');
    m.calendar = cal(id, want.hour);
    let prev = 0, place = null, steps = 0;
    while (t < 8) {
      t += .1;
      st = env.SkyPane.Scene.state(m, t, .1);
      const k = strength(drawn(st, id));
      // The cover it fades with eases on its own, so a lens may settle by a hair as the clouds finish moving.
      assert.ok(k >= prev - .005, id + ' never fades back while it comes in');
      assert.ok(k - prev < .06 * Math.max(1, drawn(st, id).length), id + ' grows a little each frame, not at once (' + (k - prev) + ')');
      const where = drawn(st, id).filter((x) => x.x != null).map((x) => [x.x, x.y]);
      if (where.length && place) assert.deepEqual(where, place, id + ' keeps its place through the change');
      if (where.length) place = where;
      if (k > prev) steps++;
      prev = k;
    }
    assert.ok(steps > 20, id + ' comes in over many frames');
    const end = strength(drawn(state(env, id, want.hour, t), id));
    assert.ok(Math.abs(prev - end) < .01, id + ' ends at its own full strength');
  }
});

test('a particle set keeps its seed while another weather lays its sets before it', () => {
  const env = load(), L = env.SkyLooks;
  const ash = L.resolve(L.spec({ preset_id: 'eruption' })), elmo = L.resolve(L.spec({ preset_id: 'st-elmos-fire' }));
  const mid = L.blend(ash, elmo, .5);
  assert.equal(mid.parts[1].pi, elmo.parts[0].pi, 'the fire set is seeded by its place in its own effect');
});

test('the sun takes a smoky tint by degrees through a change of weather', () => {
  const env = load(), L = env.SkyLooks;
  const clear = L.resolve(L.spec({ preset_id: 'clear' })), er = L.resolve(L.spec({ preset_id: 'eruption' }));
  assert.equal(L.blend(clear, er, .3).sun.tk, .3);
  assert.equal(L.blend(clear, er, .3).sun.tint, er.sun.tint);
});

test('each wonder is drawn by its own program over every land and pane, and no other sky asks for one', () => {
  const env = load();
  for (const [id, [, p, t]] of Object.entries(WONDER)) {
    for (const [i, [w, h]] of [[1665, 100], [360, 160], [700, 500], [280, 60]].entries()) for (const hour of [NEW[id].hour, 2]) for (const time of [0, 13.7, 26, 31.5, 4000]) {
      const land = ['mountains', 'coast', 'desert', 'city'][i];
      const st = state(env, id, hour, time, { width: w, height: h, calendar: Object.assign(cal(id, hour), { sky_land: land }) });
      const F = env.SkyGL._frame(st), what = id + ' in ' + w + ' by ' + h + ' at ' + time;
      finite(F.U, what + ' light'); finite(F.ops, what + ' layers');
      assert.ok(F.ops.some((o) => o.p === p && (o.t || null) === t), what + ' is drawn');
    }
  }
  for (const id of ['clear', 'thunderstorm', 'leviathans']) assert.ok(!env.SkyGL._frame(state(env, id, 12)).ops.some((o) => o.p === 'figure' || o.p === 'water'), id);
});

test('held rain hangs, falls and hangs again, and its lightning only fades', () => {
  const env = load(), drops = (t) => env.SkyGL._frame(state(env, 'held-rain', 17.2, t));
  const long = (t) => { const s = drops(t).ops.find((o) => o.p === 'figure').s; return s[3] / s[2]; };
  assert.equal(long(10), 1, 'a held drop is round');
  assert.ok(long(26) > 8, 'a falling one is a streak');
  assert.equal(long(40), 1, 'and it stops again');
  let prev = null, turns = 0, way = 0;
  for (let t = 32; t < 64; t += 1 / 30) {
    const k = drops(t).U.uFlash[2];
    if (prev != null) { assert.ok(Math.abs(k - prev) < .03, 'no jump in its light at ' + t); const d = Math.abs(k - prev) > .004 ? Math.sign(k - prev) : 0; if (d && d !== way) { turns++; way = d; } }
    prev = k;
  }
  assert.ok(turns <= 2, 'one fade out and one fade in, not ' + turns);
});

test('the giant is in view for most of his walk, on a wide pane and on a phone', () => {
  const env = load();
  for (const [w, h] of [[1200, 160], [360, 160]]) {
    let seen = 0, n = 0;
    for (let t = 0; t < 300; t += 2) {
      const s = env.SkyGL._frame(state(env, 'storm-giant', 17.5, t, { width: w, height: h })).ops.find((o) => o.t === 'fx_giant'); n++;
      if (s && s.s[0] > -h * .2 && s.s[0] < w + h * .4) seen++;
    }
    assert.ok(seen / n > .6, 'seen ' + Math.round(seen / n * 100) + '% of the time at ' + w);
  }
});

test('reduced motion holds every new weather still; otherwise the moving ones move and the lenses stand', () => {
  const env = load();
  for (const [id, want] of Object.entries(NEW)) {
    assert.equal(state(env, id, want.hour, 5, { reduced: true }).pace, 0, id);
    assert.equal(state(env, id, want.hour).pace, id === 'lenticular' ? 1 : 2, id);
  }
});
