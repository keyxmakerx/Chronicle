// sky_land.test.mjs — the realistic sky's land follows the state's `land` (the
// calendar's sky_land): an unknown or missing value is mountains; a new land is
// taken up only once its picture is in; every picture a sky can ask for is
// there, no other is kept, and the version in their addresses is theirs, so a
// browser may keep them for good.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const dir = join(here, '..', '..', 'static', 'js', 'widgets');
const LANDS = ['mountains', 'forest', 'coast', 'desert', 'swamp', 'city'];

function load() {
  const sandbox = {
    console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error, Date, isFinite, Promise, atob,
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

const W = 800, H = 200;
const CAL = {
  name: 'Harptos', current_year: 1491, current_month: 6, current_day: 12, current_hour: 12, current_minute: 0,
  months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + i, days: 30 })), weekdays: [{ name: 'One' }],
  hours_per_day: 24, minutes_per_hour: 60, moons: [], weather: { preset_id: 'clear' },
};
const state = (env, land, extra) => env.SkyPane.Scene.state(Object.assign({
  calendar: Object.assign({}, CAL, land === undefined ? {} : { sky_land: land }), todayEvents: [], dayWeather: null,
  skym: env.SkyWorld.makeSkym(CAL), landSeed: 1, width: W, height: H, reduced: false,
}, extra), 5, -1);
const drawn = (env, st) => [...new Set(env.SkyReal.layers(st).ops.map((o) => o.t).filter((t) => /^land_/.test(t || '')))];

test('the state carries the calendar\'s sky_land, and an unknown or missing one is mountains', () => {
  const env = load();
  assert.equal(state(env, 'coast').land, 'coast');
  assert.equal(state(env).land, undefined);
  for (const [raw, want] of [['coast', 'coast'], ['swamp', 'swamp'], ['atlantis', 'mountains'], [undefined, 'mountains'], ['', 'mountains'], ['toString', 'mountains'], [null, 'mountains']]) {
    assert.equal(env.SkyReal.landOf({ land: raw }), want, String(raw));
  }
});

test('the old land stays drawn until a new one\'s picture is in', () => {
  const env = load(), asked = [];
  let there = false;
  env.SkyReal.onReady((name) => { asked.push(name); return there; });
  assert.deepEqual(drawn(env, state(env, 'bogus')), ['land_mountains'], 'an unknown land is drawn as mountains');
  assert.deepEqual(asked, [], 'the first land waits for nothing');
  assert.deepEqual(drawn(env, state(env, 'coast')), ['land_mountains'], 'the coast is not drawn while its picture is on the way');
  assert.ok(asked.length && asked.every((n) => n === 'land_coast'), 'only the coast is asked for');
  there = true;
  assert.deepEqual(drawn(env, state(env, 'coast')), ['land_coast'], 'with its picture in, the coast is drawn');
});

test('every land has its autumn and its winter, on the same skyline', () => {
  const env = load(), sky_seasons = [{ season: 'autumn', start_month: 9, start_day: 1, end_month: 11, end_day: 30 }, { season: 'winter', start_month: 12, start_day: 1, end_month: 2, end_day: 30 }];
  const on = (land, month, day = 12) => state(env, land, { calendar: Object.assign({}, CAL, { sky_land: land, sky_seasons, current_month: month, current_day: day }) });
  for (const land of LANDS) {
    assert.deepEqual(drawn(env, on(land, 6)), ['land_' + land]);
    const line = env.SkyReal.ridgeAt(0, 200, W, H);
    for (const [m, d, s] of [[9, 1, 'autumn'], [11, 30, 'autumn'], [12, 1, 'winter'], [1, 15, 'winter'], [2, 30, 'winter']]) assert.deepEqual(drawn(env, on(land, m, d)), ['land_' + land + '_' + s], m + '/' + d);
    assert.equal(env.SkyReal.ridgeAt(0, 200, W, H), line, 'the hills stay where they are');
    assert.deepEqual(drawn(env, on(land, 3, 1)), ['land_' + land], 'spring has the everyday land');
  }
});

test('ridges a lens cloud or a tree fire stands on are the drawn land\'s, whatever the size of the pane', () => {
  const env = load();
  for (const land of LANDS) for (const [w, h] of [[W, H], [360, 100], [1665, 190]]) {
    env.SkyReal.use({ land, landSeed: 7 });
    for (let x = 0; x <= w; x += w / 40) for (const i of [0, 1, 2]) {
      const y = env.SkyReal.ridgeAt(i, x, w, h);
      assert.ok(y > h * .2 && y < h * 1.05, land + ' ridge ' + i + ' at ' + x + ' is ' + y);
    }
    assert.ok(env.SkyReal.crowns(w, h).length > 0, land + ' has somewhere for a flame to stand');
  }
});

test('no land has a cut in its skyline, in a pane as wide as they come', () => {
  const env = load();
  for (const land of LANDS) {
    env.SkyReal.use({ land, landSeed: 3 });
    const far = Array.from({ length: 400 }, (_, i) => env.SkyReal.ridgeAt(0, i / 399 * 1665, 1665, 166));
    let jump = 0;
    for (let i = 1; i < far.length; i++) jump = Math.max(jump, Math.abs(far[i] - far[i - 1]));
    assert.ok(jump < 166 * .2, land + ' has no cut in its skyline (' + jump + ')');
  }
});

test('every picture a sky asks for is kept, no other is, and V is theirs', () => {
  const env = load(), files = readdirSync(join(dir, 'sky_tex')).sort();
  const src = readFileSync(join(dir, 'sky_real.js'), 'utf8');
  for (const f of files) {
    const name = f.replace(/\.webp$/, '');
    assert.ok(LANDS.includes(name.replace(/^land_/, '').replace(/_(autumn|winter)$/, '')) || src.includes("'" + name + "'"), f + ' is used');
  }
  for (const [, name] of src.matchAll(/'((?:sky|fx|land)_[a-z_]+|milky)'/g)) assert.ok(files.includes(name + '.webp'), name + ' is there');
  for (const land of LANDS) assert.ok(files.includes('land_' + land + '.webp'), land);
  const h = createHash('sha256');
  for (const f of files) { h.update(f); h.update(readFileSync(join(dir, 'sky_tex', f))); }
  assert.equal(env.SkyReal.V, h.digest('hex').slice(0, 10), 'V in sky_real.js names these pictures: change it when one of them changes');
  assert.match(env.SkyReal.urlOf('milky'), /\/sky_tex\/milky\.webp\?v=[0-9a-f]{10}$/);
});

test('a device that cannot build the sky\'s programs gets the basic one, with nothing thrown', () => {
  const env = load(), asked = [];
  // A graphics context that takes every call but builds no program.
  const gl = new Proxy({}, {
    get: (t, k) => (k === 'isContextLost' ? () => false : k === 'getExtension' ? (n) => (/parallel/.test(n) ? null : {}) : k === 'checkFramebufferStatus' ? () => 1 : k === 'FRAMEBUFFER_COMPLETE' ? 1
      : /^get(Program|Shader)Parameter$/.test(k) ? () => false : /InfoLog$/.test(k) ? () => 'no' : /^[A-Z_0-9]+$/.test(k) ? 7 : () => ({})),
  });
  const canvas = { width: 16, height: 16 };
  Object.assign(env, { WebGL2RenderingContext: function () {}, SkyShaders: new Proxy({}, { get: () => '' }), fetch: (u) => { asked.push(u); return Promise.resolve({ ok: true, blob: () => Promise.resolve({}) }); }, createImageBitmap: () => Promise.resolve({ close() {} }) });
  env.console = { ...console, warn() {} };
  env.SharedGL.open = () => ({ gl, canvas, gen: 0, onLost() {}, onRestore() {} });
  const st = state(env, 'coast'), hold = { W, H };
  assert.equal(env.SkyGL.paint({}, hold, st, 1, 0, false), false, 'the basic sky shows while pictures are on their way');
  assert.ok(asked.length > 0);
  return new Promise((r) => setTimeout(r, 50)).then(() => {
    assert.equal(env.SkyGL.paint({}, hold, st, 1, 0, false), false);
    assert.ok(env.SkyGL._painter.err, 'and for good once a program has failed');
    assert.equal(env.SkyGL.available(), false);
  });
});
