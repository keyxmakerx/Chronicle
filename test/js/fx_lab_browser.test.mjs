// fx_lab_browser.test.mjs — the effects engine drawing in a real Chromium.
// Every recipe in the forge's lab (tools/forge/lab) compiles its shaders,
// draws a picture that is not empty and not burnt out, and throws nothing;
// the cue stage turns a rule into a number on the stage; and the film finish
// rolls bright light to white instead of clipping it.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createReadStream, existsSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join, normalize, extname, sep } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const TYPES = { '.html': 'text/html', '.js': 'application/javascript', '.json': 'application/json', '.webp': 'image/webp' };
const RECIPES = ['live', 'fluid', 'plates', 'heal', 'shelf', 'weight', 'cues', 'change', 'spells'];
let server, browser, base;

before(async () => {
  if (skip) return;
  server = createServer((q, r) => {
    let file; try { file = join(root, normalize(decodeURIComponent(q.url.split('?')[0]))); } catch (e) { r.writeHead(400); r.end(); return; }
    if (!file.startsWith(root + sep) || !existsSync(file) || statSync(file).isDirectory()) { r.writeHead(404); r.end(); return; }
    r.writeHead(200, { 'Content-Type': TYPES[extname(file)] || 'application/octet-stream' }); createReadStream(file).pipe(r);
  });
  await new Promise((ok) => server.listen(0, '127.0.0.1', ok));
  base = 'http://127.0.0.1:' + server.address().port + '/tools/forge/lab/index.html';
  browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
});
after(async () => { if (browser) await browser.close(); if (server) server.close(); });

// Opens one recipe, steps it frame by frame, and returns what the picture
// holds: its average light, the share burnt out to white, and any errors.
async function play(name, frames) {
  const page = await browser.newPage({ viewport: { width: 960, height: 540 } }), errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  await page.goto(base + '?demo=' + name);
  await page.waitForFunction('window.FORGE');
  const seen = await page.evaluate(async (n) => {
    await window.FORGE.ready;
    for (let i = 0; i < n; i++) window.FORGE.frame(i, 30);
    const src = document.getElementById('c'), c = document.createElement('canvas'); c.width = 240; c.height = 135;
    const g = c.getContext('2d'); g.drawImage(src, 0, 0, 240, 135);
    const d = g.getImageData(0, 0, 240, 135).data; let sum = 0, white = 0, lit = 0;
    for (let i = 0; i < d.length; i += 4) { const l = (d[i] + d[i + 1] + d[i + 2]) / 3; sum += l; if (l > 250) white++; if (l > 12) lit++; }
    const px = d.length / 4;
    return { light: sum / px / 255, white: white / px, lit: lit / px, numbers: document.querySelectorAll('.fx-num').length };
  }, frames);
  return { page, errors, seen };
}

for (const name of RECIPES) {
  test('the ' + name + ' recipe draws a picture and throws nothing', { skip }, async () => {
    const { page, errors, seen } = await play(name, name === 'weight' ? 90 : 45);
    await page.close();
    assert.deepEqual(errors, [], 'no shader or script errors');
    assert.ok(seen.lit > 0.01, 'something is lit, share ' + seen.lit);
    assert.ok(seen.light > 0.004 && seen.light < 0.6, 'the picture is neither empty nor washed out, average light ' + seen.light);
    assert.ok(seen.white < 0.05, 'little of it is burnt out to white, share ' + seen.white);
  });
}

// The spell stage draws every look with one program; each must still light
// the floor without burning it out, sigil and mixed reels included.
for (const look of ['light', 'sigil', 'mix']) {
  test('the spells recipe draws its ' + look + ' look', { skip }, async () => {
    const { page, errors, seen } = await play('spells&look=' + look, 45);
    await page.close();
    assert.deepEqual(errors, [], 'no shader or script errors');
    assert.ok(seen.lit > 0.01 && seen.white < 0.05, 'lit and not burnt out: lit ' + seen.lit + ', white ' + seen.white);
  });
}

test('the cue stage turns a rule into its score and puts the number on the stage', { skip }, async () => {
  const { page, errors } = await play('cues', 1);
  const out = await page.evaluate(() => {
    const stage = new CueStage(fx, 960, 540, { stage: document.getElementById('stage') });
    stage.quiet = 0; stage.autoAt = 1e9;
    const rule = stage.happen({ type: 'damage', crit: true, amount: 19 }, true);
    let held = 0;
    for (let i = 0; i < 40; i++) { stage.frame(i / 30, 1 / 30); if (stage.player.held > 0) held++; }
    const n = document.querySelector('.fx-num');
    return { play: rule.play, text: n && n.textContent, big: n && n.classList.contains('big'), held, kicked: stage.B[0] !== 0.36 };
  });
  await page.close();
  assert.deepEqual(errors, []);
  assert.equal(out.play, 'smite', 'a critical hit picks the particular rule');
  assert.equal(out.text, '−19'); assert.equal(out.big, true);
  assert.ok(out.held > 0, 'the frame was held as the blow landed');
  assert.ok(out.kicked, 'the target was knocked back');
});

test('the finish rolls light far brighter than white to white, and leaves black black', { skip }, async () => {
  const { page, errors } = await play('heal', 1);
  const px = await page.evaluate(() => {
    const flat = fx.prog('uniform vec3 c;void main(){o=vec4(c,1.);}'), t = fx.target(64, 64), out = [];
    for (const c of [[0, 0, 0], [0.18, 0.18, 0.18], [40, 40, 40]]) {
      fx.draw(flat, t, { c }); fx.finish(t, { bloom: 0, grain: 0, fringe: 0, vig: 0 });
      const p = new Uint8Array(4); fx.gl.readPixels(480, 270, 1, 1, fx.gl.RGBA, fx.gl.UNSIGNED_BYTE, p); out.push(p[0]);
    }
    return { out, float: fx.float };
  });
  await page.close();
  assert.deepEqual(errors, []);
  assert.ok(px.out[0] <= 2, 'black stays black, got ' + px.out[0]);
  assert.ok(px.out[1] > 60 && px.out[1] < 160, 'middle grey stays in the middle, got ' + px.out[1]);
  assert.ok(px.out[2] >= 250, 'forty times white is white, not a wrapped or clipped colour, got ' + px.out[2]);
});

// Two effects drawn through the stage, each copied into its own 2D canvas.
const TWO = `(() => {
  const out = [];
  for (const c of [[0.9, 0.05, 0.05], [0.05, 0.05, 0.9]]) {
    const dest = document.createElement('canvas'); dest.width = 64; dest.height = 32;
    const ok = FXStage.render(64, 32, (fx) => {
      const flat = fx.prog('uniform vec3 c;void main(){o=vec4(c,1.);}'), t = fx.target(64, 32);
      fx.draw(flat, t, { c }); fx.finish(t, { bloom: 0, grain: 0, fringe: 0, vig: 0 });
    }, dest);
    const p = dest.getContext('2d').getImageData(32, 16, 1, 1).data; out.push({ ok, r: p[0], b: p[2] });
  }
  return out;
})()`;

test('the stage lends one context to two effects and copies each picture out whole', { skip }, async () => {
  const { page, errors } = await play('heal', 1);
  const out = await page.evaluate(TWO);
  const same = await page.evaluate(() => FXStage.fx() === FXStage.fx() && FXStage.fx().gl !== fx.gl);
  await page.close();
  assert.deepEqual(errors, []);
  assert.ok(out[0].ok && out[1].ok);
  assert.ok(out[0].r > 150 && out[0].b < 100, 'the first effect came out red, got ' + JSON.stringify(out[0]));
  assert.ok(out[1].b > 150 && out[1].r < 100, 'the second came out blue, not the first one left over, got ' + JSON.stringify(out[1]));
  assert.ok(same, 'one stage context, apart from the lab canvas');
});

test('on a page with SharedGL the stage draws on its canvas, so the sky and the effects share one context', { skip }, async () => {
  const { page, errors } = await play('heal', 1);
  const out = await page.evaluate(async () => {
    window.SkyGLAllowSoftware = true;
    await new Promise((ok, no) => { const s = document.createElement('script'); s.src = '/static/js/widgets/gl_shared.js'; s.onload = ok; s.onerror = no; document.head.appendChild(s); });
    const f = FXStage.fx();
    return { shared: !!f && f.canvas === SharedGL.context().canvas, gen: FXStage.gen() === SharedGL.context().gen };
  });
  const both = await page.evaluate(TWO);
  await page.close();
  assert.deepEqual(errors, []);
  assert.ok(out.shared && out.gen, 'the stage uses the shared canvas');
  assert.ok(both[0].r > 150 && both[1].b > 150, 'and still draws both pictures');
});

test('the ladder runs a real effect through the stage, then steps a slow device down to the still', { skip }, async () => {
  const { page, errors } = await play('heal', 1);
  const out = await page.evaluate(async () => {
    const cv = document.createElement('canvas'); cv.width = 64; cv.height = 32;
    const el = document.createElement('div');
    const effect = {
      make(f, tier, w, h) {
        const flat = f.prog('uniform float t;void main(){o=vec4(.8,.4+.2*sin(t),.1,1.);}'), hdr = f.target(w, h);
        return { frame(t) { f.draw(flat, hdr, { t }); f.finish(hdr, Object.assign({ t }, tier.finish)); } };
      },
      still(g, w, h) { g.fillStyle = '#336699'; g.fillRect(0, 0, w, h); }
    };
    const tiers = [], run = FXLadder.run(el, cv, effect, { can: true, meter: { skip: 0, size: 6, limit: 0.001 }, env: { noHidden: true } });
    for (let i = 0; i < 400 && run.tier() !== 'still'; i++) { if (tiers[tiers.length - 1] !== run.tier()) tiers.push(run.tier()); await new Promise(requestAnimationFrame); }
    tiers.push(run.tier());
    const p = cv.getContext('2d').getImageData(32, 16, 1, 1).data;
    return { tiers, px: [p[0], p[1], p[2]] };
  });
  await page.close();
  assert.deepEqual(errors, []);
  assert.deepEqual(out.tiers, ['full', 'plain', 'still']);
  assert.deepEqual(out.px, [0x33, 0x66, 0x99], 'ends on the stand-in picture');
});
