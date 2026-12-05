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
const RECIPES = ['live', 'fluid', 'plates', 'heal', 'shelf', 'weight', 'cues', 'change'];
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
