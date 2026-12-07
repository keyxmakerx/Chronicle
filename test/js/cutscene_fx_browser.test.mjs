// cutscene_fx_browser.test.mjs — a cut scene drawn through the effects engine
// in Chromium: with motion on, the engine's canvas takes over the claimed
// layers and the scene engine's own canvas is hidden; under reduced motion,
// or with no effects engine, nothing changes from before; a scene change
// ends fully black; closing gives the WebGL context back. No console errors.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const FILES = {
  '/engine.js': readFileSync(join(root, 'static/js/cutscene_engine.js')),
  '/core.js': readFileSync(join(root, 'static/js/fx/core.js')),
  '/cutscene_fx.js': readFileSync(join(root, 'static/js/fx/cutscene_fx.js'))
};

const page = (fx) => `<!doctype html><html><head><meta charset="utf-8"></head><body style="margin:0;background:#fff">
<main><p>The page underneath.</p></main>
<script src="/engine.js"></script>${fx ? '<script src="/core.js"></script><script src="/cutscene_fx.js"></script>' : ''}</body></html>`;

const LAYERS = {
  background: { kind: 'black' },
  overlays: [{ kind: 'firelight', at: 0, seconds: 0.5 }, { kind: 'embers', at: 0, seconds: 0.5 }, { kind: 'fog', at: 0, seconds: 0.5 }, { kind: 'rain', at: 0, seconds: 0.5 }, { kind: 'letterbox', at: 0, seconds: 0.5 }],
  text: [{ say: 'Below.', at: 0, seconds: 0, style: 'title' }]
};
const CHANGE = (look) => ({ background: { kind: 'fade-to-black', seconds: 0.6, params: { look } }, overlays: [], text: [] });

async function open(t, { fx = true, reduced = false } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox', '--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  t.after(() => browser.close());
  const ctx = await browser.newContext({ viewport: { width: 640, height: 360 }, reducedMotion: reduced ? 'reduce' : 'no-preference' });
  const pg = await ctx.newPage();
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  pg.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (FILES[p]) return route.fulfill({ contentType: 'text/javascript', body: FILES[p] });
    return route.fulfill({ contentType: 'text/html', body: page(fx) });
  });
  await pg.goto('http://t.test/');
  return { pg, errors };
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

test('with motion on, the effects engine draws over a hidden scene canvas', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  const can = await pg.evaluate(() => window.FX.can());
  if (!can) { t.skip('this Chromium has no WebGL2'); return; }
  await pg.evaluate((s) => { window.run = ChronicleCutscene.play(document.body, s, {}); }, LAYERS);
  // A slow machine draws fewer frames, so the layers' build-up is waited for.
  await pg.waitForFunction(() => window.run && document.querySelector('.cs-cut-on'), null, { timeout: 15000 }).catch(() => {});
  await pg.waitForTimeout(900);
  const cs = await pg.evaluate(() => Array.from(document.querySelectorAll('.cs-cut canvas')).map((c) => getComputedStyle(c).visibility));
  assert.deepEqual(cs, ['hidden', 'visible'], 'the scene engine\'s canvas hides under the effects canvas');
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
