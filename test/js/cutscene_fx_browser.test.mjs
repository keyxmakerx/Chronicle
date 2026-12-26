// cutscene_fx_browser.test.mjs — a cut scene drawn through the effects engine
// in Chromium: with motion on, the engine's canvas draws every layer
// under the scene engine's own, which holds only words; under reduced motion,
// or with no effects engine, nothing changes from before; a scene change
// ends fully black; closing gives the WebGL context back. No console errors.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const FILES = {
  '/engine.js': readFileSync(join(root, 'static/js/cutscene_engine.js')),
  '/core.js': readFileSync(join(root, 'static/js/fx/core.js')),
  '/cutscene_fx.js': readFileSync(join(root, 'static/js/fx/cutscene_fx.js'))
};

const TEX = join(root, 'static/js/fx/cut_tex');
const PICTURES = readdirSync(TEX);

const page = (fx) => `<!doctype html><html><head><meta charset="utf-8"></head><body style="margin:0;background:#fff">
<main><p>The page underneath.</p></main>
<script src="/engine.js"></script>${fx ? '<script src="/core.js"></script><script src="/cutscene_fx.js"></script>' : ''}</body></html>`;

const LAYERS = {
  background: { kind: 'black' },
  overlays: [{ kind: 'firelight', at: 0, seconds: 0.5 }, { kind: 'embers', at: 0, seconds: 0.5 }, { kind: 'fog', at: 0, seconds: 0.5 }, { kind: 'rain', at: 0, seconds: 0.5 }, { kind: 'letterbox', at: 0, seconds: 0.5 }],
  text: [{ say: 'Below.', at: 0, seconds: 0, style: 'title' }]
};
const CHANGE = (look) => ({ background: { kind: 'fade-to-black', seconds: 0.6, params: { look } }, overlays: [], text: [] });

async function open(t, { fx = true, reduced = false, pictures = true } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox', '--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  t.after(() => browser.close());
  const ctx = await browser.newContext({ viewport: { width: 640, height: 360 }, reducedMotion: reduced ? 'reduce' : 'no-preference' });
  const pg = await ctx.newPage();
  const errors = [], asked = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  pg.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (FILES[p]) return route.fulfill({ contentType: 'text/javascript', body: FILES[p] });
    if (p.startsWith('/cut_tex/')) {
      const f = p.slice(9);
      asked.push(f);
      if (!PICTURES.includes(f)) errors.push('no picture ' + f);
      return pictures ? route.fulfill({ contentType: f.endsWith('.png') ? 'image/png' : 'image/webp', body: readFileSync(join(TEX, f)) }) : route.fulfill({ status: 200, contentType: 'image/webp', body: '' });
    }
    return route.fulfill({ contentType: 'text/html', body: page(fx) });
  });
  await pg.goto('http://t.test/');
  return { pg, errors, asked };
}


// A WebGL canvas keeps no picture once shown, so pixels are read from a
// screenshot of the page.
async function pixel(pg, fx, fy) {
  const png = (await pg.screenshot()).toString('base64');
  return pg.evaluate(([png, fx, fy]) => new Promise((ok) => {
    const im = new Image();
    im.onload = () => {
      const o = document.createElement('canvas'); o.width = im.width; o.height = im.height;
      const g = o.getContext('2d'); g.drawImage(im, 0, 0);
      ok(Array.from(g.getImageData(Math.round(fx * im.width), Math.round(fy * im.height), 1, 1).data));
    };
    im.src = 'data:image/png;base64,' + png;
  }), [png, fx, fy]);
}

test('with motion on, the effects engine draws under the words', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  const can = await pg.evaluate(() => window.FX.can());
  if (!can) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, LAYERS);
  // A slow machine draws fewer frames, so the layers' build-up is waited for.
  await pg.waitForFunction(() => window.run && document.querySelector('.cs-cut-on'), null, { timeout: 15000 }).catch(() => {});
  await pg.waitForTimeout(900);
  const cs = await pg.evaluate(() => Array.from(document.querySelectorAll('.cs-cut canvas')).map((c) => getComputedStyle(c).visibility));
  assert.deepEqual(cs, ['visible', 'visible']);
  assert.ok(await pg.evaluate(() => document.querySelector('.cs-cut canvas').classList.contains('cs-cut-gl')), 'the engine\'s canvas is the lower one');
  // Something was drawn: the film bars are black and the middle is not.
  const px = { bar: await pixel(pg, 0.5, 0.02), low: await pixel(pg, 0.5, 0.8) };
  // The page's grain lies over the bars as grey; glow bleeding onto them would be warm.
  assert.ok(Math.max(...px.bar.slice(0, 3)) <= 24 && px.bar[0] === px.bar[2], `the bars stay black under the grain: ${px.bar}`);
  assert.ok(px.low[0] + px.low[1] + px.low[2] > 30, `the lower screen is lit: ${px.low}`);
  await pg.evaluate(() => window.run.stop());
  await pg.waitForTimeout(500);
  assert.equal(await pg.evaluate(() => document.querySelectorAll('.cs-cut').length), 0);
  assert.deepEqual(errors, []);
});

for (const look of ['burn', 'spill', 'sweep', 'dust']) {
  test(`the ${look} scene change ends fully black`, { skip }, async (t) => {
    const { pg, errors } = await open(t);
    if (!(await pg.evaluate(() => window.FX.can()))) { t.skip('this Chromium has no WebGL2'); return; }
    await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, CHANGE(look));
    // A slow machine draws fewer frames, so the end is waited for, not timed.
    let mid = [];
    for (let i = 0; i < 12; i++) {
      await pg.waitForTimeout(500);
      mid = await pixel(pg, 0.5, 0.5);
      if (mid[0] < 24 && mid[1] < 24 && mid[2] < 24) break;
    }
    assert.ok(mid[3] === 255 && mid[0] < 24 && mid[1] < 24 && mid[2] < 24, `black at the end: ${mid}`);
    assert.deepEqual(errors, []);
  });
}

const ONE = (kind, params, bg) => ({ background: bg || { kind: 'black' }, overlays: [{ kind, at: 0, seconds: 0.5, params: params || {} }], text: [] });
const can = (pg) => pg.evaluate(() => window.FX.can());
const lit = async (pg, spots) => {
  for (let i = 0; i < 16; i++) {
    await pg.waitForTimeout(400);
    for (const [x, y] of spots) { const c = await pixel(pg, x, y); if (c[0] + c[1] + c[2] > 60) return true; }
  }
  return false;
};

// Every layer on its own: its shader builds, and only its own pictures load.
const WANT = {
  embers: ['paint_coals_s.webp'], fog: ['paint_fog_s.webp'], rain: [], snow: ['paint_fog_s.webp'], sigil: ['paint_stone_s.webp'], letterbox: [],
  dust: ['paint_dust_s.webp'], stars: ['milky.webp'], lightning: ['storm.webp'],
  firelight: ['fire_bed.webp', 'fire_m.png', 'fire_s.webp', 'paint_ground_s.webp']
};
for (const kind of Object.keys(WANT)) {
  test(`${kind} plays alone and loads only its own pictures`, { skip }, async (t) => {
    const { pg, errors, asked } = await open(t);
    if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
    await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, ONE(kind));
    await pg.waitForTimeout(700);
    assert.ok(await pg.evaluate(() => !!document.querySelector('.cs-cut-gl')), 'the effects engine draws it');
    assert.deepEqual(asked.sort(), WANT[kind]);
    assert.deepEqual(errors, []);
  });
}

// Every eye, opening and pupil is drawn at least once, and an eye asks only
// for the pictures it is made of: one of an iris, or its pupil's film.
const IRIS = [[0.43, 0.5], [0.57, 0.5], [0.45, 0.46], [0.55, 0.46], [0.44, 0.42], [0.56, 0.42], [0.46, 0.52], [0.54, 0.52]];
const film = (p) => [`eye_${p}_m.png`, `eye_${p}_open.webp`, `eye_${p}_s.webp`];
const EYES = [
  [{ look: 'rift', pupil: 'round' }, ['iris.webp']], [{ look: 'almond', pupil: 'slit' }, ['iris.webp']], [{ look: 'gather', pupil: 'slit' }, ['iris.webp']],
  [{ eye: 'sky', look: 'rift', pupil: 'slit', size: 'large', power: 'overwhelming', sparks: 'many' }, ['iris.webp']],
  [{ eye: 'god', look: 'rift', pupil: 'slit' }, film('slit')], [{ eye: 'god', look: 'gather', pupil: 'round', lids: 'narrowed' }, film('round')],
  [{ eye: 'remnant', look: 'almond', pupil: 'slit', life: 'restless' }, film('slit')],
  [{ eye: 'plain', look: 'rift', pupil: 'round', power: 'overwhelming', life: 'calm' }, film('round')]
];
for (const [params, want] of EYES) {
  test(`an eye opens and loads only its own pictures: ${Object.values(params).join(', ')}`, { skip }, async (t) => {
    const { pg, errors, asked } = await open(t);
    if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
    await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, ONE('eye', params));
    assert.ok(await lit(pg, IRIS), 'the iris is lit');
    assert.ok(await pg.evaluate(() => !!document.querySelector('.cs-cut-gl')), 'the effects engine draws it');
    assert.deepEqual(asked.sort(), want);
    assert.deepEqual(errors, []);
  });
}

test('a fire out of sight still lights the screen and loads no picture of a fire', { skip }, async (t) => {
  const { pg, errors, asked } = await open(t);
  if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, ONE('firelight', { look: 'glow' }));
  assert.ok(await lit(pg, [[0.5, 0.97]]), 'the lower edge is lit');
  assert.deepEqual(asked, ['paint_ground_s.webp']);
  assert.deepEqual(errors, []);
});

// A painted wall or ground belongs to a scene that has no place of its own.
for (const [kinds, want] of [[['sigil', 'stars'], ['milky.webp']], [['embers', 'eye'], ['iris.webp']], [['sigil', 'embers'], ['paint_coals_s.webp']]]) {
  test(`${kinds.join(' with ')} asks for one place at most`, { skip }, async (t) => {
    const { pg, errors, asked } = await open(t);
    if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
    await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, { background: { kind: 'black' }, text: [], overlays: kinds.map((kind) => ({ kind, at: 0, seconds: 0.5, params: {} })) });
    await pg.waitForTimeout(700);
    assert.ok(await pg.evaluate(() => !!document.querySelector('.cs-cut-gl')), 'the effects engine draws it');
    assert.deepEqual(asked.sort(), want);
    assert.deepEqual(errors, []);
  });
}

test('every painting a scene can ask for is there, small and large', () => {
  const names = /var PAINTS = \[([^\]]+)\]/.exec(readFileSync(new URL('../../static/js/fx/cutscene_fx.js', import.meta.url), 'utf8'))[1].match(/\w+/g);
  for (const n of names) for (const s of ['', '_s']) assert.ok(existsSync(new URL(`../../static/js/fx/cut_tex/paint_${n}${s}.webp`, import.meta.url)), n + s);
});

test('a scene whose pictures never load plays on without them', { skip }, async (t) => {
  const { pg, errors } = await open(t, { pictures: false });
  if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, LAYERS);
  await pg.waitForTimeout(900);
  assert.ok(await pg.evaluate(() => !!document.querySelector('.cs-cut-gl')));
  assert.deepEqual(errors, []);
});

test('a lost WebGL context hands the scene back to the scene engine', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, LAYERS);
  await pg.waitForTimeout(500);
  await pg.evaluate(() => document.querySelector('.cs-cut-gl').getContext('webgl2').getExtension('WEBGL_lose_context').loseContext());
  await pg.waitForFunction(() => !document.querySelector('.cs-cut-gl'), null, { timeout: 5000 });
  await pg.waitForTimeout(500);
  const mid = await pixel(pg, 0.5, 0.15);
  assert.ok(mid[0] < 90 && mid[2] < 90, `the page stays covered: ${mid}`);
  assert.deepEqual(errors, []);
});

test('falling asleep is drawn below the layers and ends dark', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  if (!(await can(pg))) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, { background: { kind: 'fall-asleep', seconds: 0.6, params: { look: 'ink' } }, overlays: [], text: [] });
  assert.equal(await pg.evaluate(() => document.querySelectorAll('.cs-cut canvas')[1].classList.contains('cs-cut-gl')), true, 'the dark lies under the engine\'s canvas');
  let mid = [255, 255, 255];
  for (let i = 0; i < 12 && mid[0] > 24; i++) { await pg.waitForTimeout(500); mid = await pixel(pg, 0.5, 0.5); }
  assert.ok(mid[0] <= 24 && mid[1] <= 24 && mid[2] <= 24, `dark at the end: ${mid}`);
  assert.deepEqual(errors, []);
});

test('sharpness starts within a budget, steps down when slow, and takes back a step that did not help', { skip }, async (t) => {
  const { pg } = await open(t);
  const r = await pg.evaluate(() => {
    const P = window.ChronicleCutsceneFX.Pace, run = (p, ms, n, from) => { let now = from || 0; for (let i = 0; i < n; i++) p.tick(now += ms); return now; };
    const phone = new P(412, 915), first = phone.size(1082, 2402);
    const quick = new P(412, 915); run(quick, 16, 200);
    // Frame time falls with the pixels: slow at full size, fine once smaller.
    const helped = new P(412, 915); let now = 0; for (let i = 0; i < 200; i++) { const s = helped.size(824, 1830); helped.tick(now += s[0] * s[1] / 12500); }
    // Frame time that never moves: the drawing was not what was slow.
    const stuck = new P(412, 915); run(stuck, 90, 200);
    return { px: first[0] * first[1], quick: quick.i, helped: helped.i, stuck: stuck.i };
  });
  assert.ok(r.px <= 0.76e6, `a phone starts at ${r.px} pixels`);
  assert.equal(r.quick, 0);
  assert.ok(r.helped >= 1 && r.helped <= 3, `stepped down to ${r.helped}`);
  assert.equal(r.stuck, 0);
});

test('under reduced motion the scene engine draws everything, as before', { skip }, async (t) => {
  const { pg, errors } = await open(t, { reduced: true });
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, LAYERS);
  await pg.waitForTimeout(400);
  const cs = await pg.evaluate(() => Array.from(document.querySelectorAll('.cs-cut canvas')).map((c) => getComputedStyle(c).visibility));
  assert.deepEqual(cs, ['visible']);
  assert.deepEqual(errors, []);
});

test('without the effects engine a scene change plays as the fade', { skip }, async (t) => {
  const { pg, errors } = await open(t, { fx: false });
  const n = await pg.evaluate((s) => ChronicleCutscene._pure.normalise(s).background, CHANGE('burn'));
  assert.deepEqual(n.params, { look: 'burn' });
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, CHANGE('burn'));
  await pg.waitForTimeout(400);
  assert.equal(await pg.evaluate(() => document.querySelectorAll('.cs-cut canvas').length), 1);
  assert.deepEqual(errors, []);
});
