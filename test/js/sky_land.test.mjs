// sky_land.test.mjs — the realistic sky's land follows the state's `land` (the
// calendar's sky_land): an unknown or missing value is mountains; a new land's
// pictures load first and the old land stays drawn until they have arrived;
// nothing loads when the painted sky isn't asked for uniforms.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const dir = join(here, '..', '..', 'static', 'js', 'widgets');

function load() {
  const images = [], fetched = [];
  class Image { set src(v) { this._src = v; images.push(this); } get src() { return this._src; } }
  const sandbox = {
    console, Math, JSON, Object, Array, Number, String, Float32Array, Uint8Array, Uint8ClampedArray, Error, Date, isFinite, Promise, Image,
    Chronicle: { register() {} },
    document: { documentElement: { classList: { contains: () => false }, hasAttribute: () => false, getAttribute: () => null } },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    sessionStorage: { getItem: () => null, setItem() {} },
    addEventListener() {}, removeEventListener() {}, setTimeout, clearTimeout, performance: { now: () => 0 },
    fetch: (u) => {
      fetched.push(u);
      const f = join(dir, 'sky_tex', u.slice(u.lastIndexOf('/') + 1));
      return Promise.resolve({ ok: true, json: () => Promise.resolve(JSON.parse(readFileSync(f, 'utf8'))) });
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const f of ['sky_world.js', 'sky_looks.js', 'sky_moon.js', 'sky_events.js', 'sky_2d.js', 'gl_shared.js', 'sky_real.js', 'sky_gl.js', 'sky_pane.js']) {
    vm.runInContext(readFileSync(join(dir, f), 'utf8'), sandbox, { filename: f });
  }
  sandbox.images = images; sandbox.fetched = fetched;
  return sandbox;
}

// A graphics context that accepts every call: the test reads what was asked for, not what was drawn.
const GL = new Proxy({}, { get: (t, k) => (k === 'isContextLost' ? () => false : k === 'getExtension' ? () => null : () => ({})) });

const W = 800, H = 200;
const CAL = {
  name: 'Harptos', current_year: 1491, current_month: 6, current_day: 12, current_hour: 12, current_minute: 0,
  months: Array.from({ length: 12 }, (_, i) => ({ name: 'M' + i, days: 30 })), weekdays: [{ name: 'One' }],
  hours_per_day: 24, minutes_per_hour: 60, moons: [], weather: { preset_id: 'clear' },
};
const state = (env, land) => env.SkyPane.Scene.state({
  calendar: Object.assign({}, CAL, land === undefined ? {} : { sky_land: land }), todayEvents: [], dayWeather: null,
  skym: env.SkyWorld.makeSkym(CAL), landSeed: 1, width: W, height: H, reduced: false,
}, 5, -1);
const uni = (env, st) => env.SkyGL._uniforms(st, { moonSlot: () => [0, 0, 1, 1], gl: GL }, 1);
const tick = () => new Promise((r) => setTimeout(r, 0));

test('the state carries the calendar\'s sky_land, and an unknown or missing one is mountains', () => {
  const env = load();
  assert.equal(state(env, 'coast').land, 'coast');
  assert.equal(state(env).land, undefined);
  for (const [raw, want] of [['coast', 'coast'], ['swamp', 'swamp'], ['atlantis', 'mountains'], [undefined, 'mountains'], ['', 'mountains'], ['toString', 'mountains'], [null, 'mountains']]) {
    assert.equal(env.SkyReal.landOf({ land: raw }), want, String(raw));
  }
});

test('a new land loads its pictures first, and the old land stays drawn until they are in', async () => {
  const env = load();
  let U = uni(env, state(env, 'bogus'));
  assert.equal(U.uLand2[0], 0, 'an unknown land is drawn as mountains');
  assert.ok(env.images.every((i) => /land(m)?_mountains\.webp$|cloud|moon|milky|fx_atlas|clouddeck/.test(i.src)), 'only the mountains\' own pictures were asked for');
  assert.ok(env.fetched.some((u) => /land_mountains\.json$/.test(u)));

  U = uni(env, state(env, 'coast'));
  assert.equal(U.uLand2[0], 0, 'the coast is not drawn while its pictures are on the way');
  const asked = env.images.map((i) => i.src).filter((s) => /coast/.test(s));
  assert.deepEqual(asked.map((s) => s.slice(s.lastIndexOf('/') + 1)).sort(), ['land_coast.webp', 'landm_coast.webp']);
  assert.ok(env.fetched.some((u) => /land_coast\.json$/.test(u)));
  assert.ok(!env.fetched.concat(env.images.map((i) => i.src)).some((s) => /desert/.test(s)), 'no other land is fetched');

  await tick();
  // The pictures arrive through the handler the browser calls when an image has loaded.
  env.images.filter((i) => /coast/.test(i.src)).forEach((i) => i.onload && i.onload());
  U = uni(env, state(env, 'coast'));
  assert.equal(U.uLand2[0], 1, 'with its pictures in, the coast is drawn');
});
