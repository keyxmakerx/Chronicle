// token_maker_browser.test.mjs — the token maker (Chronicle.tokenMaker) in a
// real Chromium, loaded the way the layout does it: boot.js's stub fetches
// token_maker.js on the first open, and it fetches the frames, its styles and
// the previews sprite from the URLs the layout lists. The picker shows still
// previews from the sprite and plays only a moving frame the pointer rests on;
// Save uploads a PNG and writes the page's token field; closing with unsaved
// work asks first; Calm and Off open it without growing and hold frames still;
// the page's Attributes form keeps the new token; nothing breaks while the
// frames are still loading; the sprite is still one tile per design, in the
// engine's order; and a painted checkerboard behind the picture is offered
// for removal once, and can be cleared and touched up by hand.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join, extname } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (f) => readFileSync(join(root, f), 'utf8');
const MEDIA_ID = '0b7d5c1e-3f0a-4c55-9a4e-2f1f7c9d8e21';

// The slip's rules and the motion tokens the maker and the slip use.
const CSS = ':root{--dur-slide:360ms;--ease-slide:ease;--dur-standard:200ms;--dur-micro:120ms;--ease-out:ease}' +
  read('static/css/input.css').split('\n').filter((l) => l.includes('ask-slip')).join('\n');

// The smart cutout's files, when a test installs a stand-in for it.
const SMART = ' data-smart-worker="/static/test/worker.js" data-smart-ort="/static/test/ort.js" data-smart-mjs="/static/test/ort.mjs"' +
  ' data-smart-wasm="/static/test/ort.wasm" data-smart-model="/static/test/model.onnx"';
const HTML = (motion, smart) => `<!doctype html><html${motion ? ` data-motion="${motion}" data-view-motion="calm"` : ''}><head><meta charset="utf-8">
<style>${CSS}html,body{margin:0}.pic{position:relative;width:320px;height:224px;margin:40px}</style></head><body>
<div class="pic"><img src="/media/pic.svg" alt="" style="width:100%;height:100%;object-fit:cover">
<button type="button" id="chip" data-token-maker data-campaign-id="c1" data-entity-id="e1" data-name="Brother Ansel" data-art="/media/pic.svg">Make token</button></div>
<template id="chronicle-token-maker-src" data-src="/static/js/token_maker.js?v=t" data-engine="/static/js/token_frames.js?v=t" data-css="/static/css/token_maker.css?v=t" data-previews="/static/img/token_frames.webp?v=t" data-cutout="/static/js/token_cutout.js?v=t"${smart ? SMART : ''}></template>
<script src="/static/js/theme.js"></script><script src="/static/js/motion_rest.js"></script>
<script src="/static/vendor/htmx.min.js" defer></script><script src="/static/js/boot.js" defer></script>
</body></html>`;

// A painted figure the maker can frame: same origin, so the canvas stays
// readable. Its backdrop is a gradient, as a painted scene's is, so nothing
// offers to remove it.
const PIC = '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800"><defs><linearGradient id="g" x2="1" y2="1">' +
  '<stop offset="0" stop-color="#2d4b6e"/><stop offset=".5" stop-color="#6d8fb3"/><stop offset="1" stop-color="#b9763f"/></linearGradient></defs>' +
  '<rect width="600" height="800" fill="url(#g)"/>' +
  '<circle cx="300" cy="260" r="120" fill="#e8c39e"/><rect x="150" y="380" width="300" height="420" rx="60" fill="#8a2f2f"/></svg>';
// The same figure on the checkerboard an art tool paints for "no background".
const CHECKER = '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800"><defs><pattern id="c" width="32" height="32" patternUnits="userSpaceOnUse">' +
  '<rect width="32" height="32" fill="#fff"/><rect width="16" height="16" fill="#d0d0d0"/><rect x="16" y="16" width="16" height="16" fill="#d0d0d0"/></pattern></defs>' +
  '<rect width="600" height="800" fill="url(#c)"/>' +
  '<circle cx="300" cy="260" r="120" fill="#e8c39e"/><rect x="150" y="380" width="300" height="420" rx="60" fill="#8a2f2f"/></svg>';

const TYPES = { '.js': 'application/javascript', '.css': 'text/css', '.webp': 'image/webp' };

async function page(t, motion, viewport = { width: 1280, height: 860 }, smart = null) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  p.fetched = []; p.uploads = []; p.puts = []; p.gate = null; p.saved = {};
  await p.route('**/*', async (route) => {
    const req = route.request(), u = new URL(req.url());
    if (u.pathname === '/static/js/token_frames.js' && p.gate) await p.gate;
    if (u.pathname === '/') return route.fulfill({ contentType: 'text/html', body: HTML(motion, !!smart) });
    if (smart && u.pathname.startsWith('/static/test/')) return smart(route, u.pathname);
    if (u.pathname === '/media/pic.svg') return route.fulfill({ contentType: 'image/svg+xml', body: PIC });
    if (u.pathname === '/media/checker.svg') return route.fulfill({ contentType: 'image/svg+xml', body: CHECKER });
    if (u.pathname === '/media/upload' && req.method() === 'POST') {
      p.uploads.push({ type: req.headers()['content-type'] || '', body: req.postDataBuffer() });
      return route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify({ id: MEDIA_ID, url: '/media/' + MEDIA_ID }) });
    }
    if (u.pathname === '/campaigns/c1/entities/e1/fields' && req.method() === 'PUT') {
      p.puts.push(JSON.parse(req.postData()));
      return route.fulfill({ contentType: 'application/json', body: '{}' });
    }
    if (u.pathname === '/campaigns/c1/entities/e1/fields') {
      const fields = [{ key: 'size', label: 'Size', type: 'text' }, { key: 'token_image', label: 'Token picture', type: 'text' }];
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ fields, type_fields: fields, fields_data: { size: '1M', token_image: '', ...p.saved } }) });
    }
    const file = join(root, u.pathname);
    if (!u.pathname.startsWith('/static/') || !existsSync(file)) return route.fulfill({ status: 404, body: '' });
    p.fetched.push(u.pathname);
    return route.fulfill({ contentType: TYPES[extname(file)] || 'application/octet-stream', body: readFileSync(file) });
  });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => window.Chronicle && window.Chronicle.tokenMaker);
  return p;
}
async function openMaker(p) {
  await p.click('#chip');
  await p.waitForSelector('.tkm.is-open [data-tkm-save]:not([disabled])', { timeout: 60000 });
}

test('nothing of the maker loads with the page; the first open fetches it all', { skip }, async (t) => {
  const p = await page(t, 'off');
  const maker = (f) => /token_(maker|frames|cutout)/.test(f);
  assert.deepEqual(p.fetched.filter(maker), []);
  await openMaker(p);
  await p.waitForFunction(() => performance.getEntriesByType('resource').some((r) => r.name.includes('token_frames.webp')) && window.ChronicleTokenCutout);
  assert.deepEqual(p.fetched.filter(maker).sort(), ['/static/css/token_maker.css', '/static/img/token_frames.webp', '/static/js/token_cutout.js', '/static/js/token_frames.js', '/static/js/token_maker.js']);
  const head = await p.evaluate(() => ({ title: document.getElementById('tkm-title').textContent, dialog: document.querySelector('.tkm').getAttribute('role'), modal: document.querySelector('.tkm').getAttribute('aria-modal') }));
  assert.deepEqual(head, { title: 'Token for Brother Ansel', dialog: 'dialog', modal: 'true' });
});

test('the picker shows still previews from the sprite, one group at a time', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  const out = await p.evaluate(() => {
    const F = window.ChronicleTokenFrames, tiles = [...document.querySelectorAll('[data-tkm-frames] .tkm-fr')];
    const g = F.groups.filter((x) => x.id === document.querySelector('[data-tkm-groups] [aria-pressed="true"]').getAttribute('data-g'))[0];
    return {
      groups: document.querySelectorAll('[data-tkm-groups] button').length, groupCount: F.groups.length,
      tiles: tiles.map((b) => b.getAttribute('data-v')), want: g.ids.concat(['none']),
      canvases: document.querySelectorAll('[data-tkm-frames] canvas').length,
      sprite: tiles.every((b) => b.querySelector('.tkm-pv').style.backgroundImage.includes('/static/img/token_frames.webp')),
    };
  });
  assert.equal(out.groups, out.groupCount);
  assert.deepEqual(out.tiles, out.want);
  assert.equal(out.canvases, 0, 'no frame in the picker is drawn live');
  assert.ok(out.sprite, 'every tile shows its part of the sprite');
});

test('a moving frame plays in its tile only while the pointer rests on it', { skip }, async (t) => {
  const p = await page(t, null);
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.hover('.tkm-fr[data-v="fire"]');
  await p.waitForSelector('.tkm-fr[data-v="fire"] canvas.tkm-hot', { timeout: 5000 });
  assert.equal(await p.evaluate(() => document.querySelectorAll('[data-tkm-frames] canvas').length), 1);
  await p.mouse.move(5, 5);
  await p.waitForFunction(() => !document.querySelector('[data-tkm-frames] canvas'));
  // A still frame keeps its preview: nothing is drawn for it.
  await p.click('[data-tkm-groups] [data-g="stone"]');
  await p.hover('.tkm-fr[data-v="granite"]');
  await p.waitForTimeout(500);
  assert.equal(await p.evaluate(() => document.querySelectorAll('[data-tkm-frames] canvas').length), 0);
});

test('save uploads a 512 pixel PNG and puts it in the page\'s token field', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="magic"]');
  await p.click('.tkm-fr[data-v="arcane"]');
  await p.click('[data-tkm-colour="#2f5fc8"]');
  await p.evaluate(() => document.addEventListener('chronicle:token-saved', (e) => { window.__saved = e.detail; }));
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.equal(p.uploads.length, 1);
  const up = p.uploads[0], text = up.body.toString('latin1');
  assert.match(up.type, /^multipart\/form-data/);
  assert.match(text, /name="usage_type"\r\n\r\nentity_image/);
  assert.match(text, /name="campaign_id"\r\n\r\nc1/);
  assert.match(text, /filename="token.png"\r\nContent-Type: image\/png/);
  const png = up.body.subarray(up.body.indexOf(Buffer.from([0x89, 0x50, 0x4e, 0x47])));
  assert.deepEqual([png.readUInt32BE(16), png.readUInt32BE(20)], [512, 512]);
  assert.equal(png[25], 6, 'the PNG keeps its transparency (RGBA)');
  assert.equal(p.puts.length, 1);
  const patch = p.puts[0].fields_patch;
  assert.deepEqual([patch.token_image, patch.token_motion, patch.token_loop], [MEDIA_ID, 'still', undefined], 'Still on a moving frame says still and leaves any loop alone');
  assert.equal(patch.framed_image, undefined, 'the Token tab never touches the framed picture');
  assert.equal(patch.token_framing.v, 1);
  assert.deepEqual([patch.token_framing.frame, patch.token_framing.colour, patch.token_framing.shape, patch.token_framing.flip], ['arcane', '#2f5fc8', 'round', false]);
  assert.equal(patch.token_framing.picture, undefined);
  const after = await p.evaluate(() => ({ saved: window.__saved, focus: document.activeElement && document.activeElement.id, dirty: Chronicle.isDirty(), kept: localStorage.getItem('chronicle.tokenMaker') }));
  assert.deepEqual(after.saved, { entityId: 'e1', mediaId: MEDIA_ID, url: '/media/' + MEDIA_ID, field: 'token_image', loopId: '', motion: 'still', framedId: '', patch });
  assert.equal(after.focus, 'chip', 'focus goes back to what opened it');
  assert.equal(after.dirty, false);
  assert.deepEqual(JSON.parse(after.kept), { frame: 'arcane', colour: '#2f5fc8', shape: 'round' });
});

test('a caller that saves the token itself gets the media id, and the page field is left alone', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.evaluate(() => {
    window.__got = []; window.__closed = 0;
    Chronicle.tokenMaker.open({ campaignId: 'c1', entityId: '', name: 'New creature', art: '/media/pic.svg', from: document.getElementById('chip'),
      save: (id) => { window.__got.push(id); }, onClose: () => { window.__closed++; } });
  });
  await p.waitForSelector('.tkm.is-open [data-tkm-save]:not([disabled])', { timeout: 60000 });
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.deepEqual(await p.evaluate(() => [window.__got, window.__closed]), [[MEDIA_ID], 1]);
  assert.equal(p.uploads.length, 1);
  assert.deepEqual(p.puts, []);
});

test('closing with unsaved work asks first; a second Escape goes back to it', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  // Untouched, Escape just closes.
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.tkm'));
  await openMaker(p);
  await p.click('[data-tkm-shape] [data-v="square"]');
  await p.keyboard.press('Escape');
  await p.waitForSelector('.tkm .ask-slip.is-on');
  assert.equal(await p.textContent('.tkm .ask-slip [data-ask]'), 'Discard this token?');
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.tkm .ask-slip.is-on'));
  assert.ok(await p.$('.tkm.is-open'), 'the maker is still open');
  await p.click('.tkm [data-tkm-close].tkm-x');
  await p.waitForSelector('.tkm .ask-slip.is-on');
  await p.click('.tkm .ask-slip [data-drop]');
  await p.waitForFunction(() => !document.querySelector('.tkm'));
  assert.equal(await p.evaluate(() => document.activeElement.id), 'chip');
  assert.equal(p.uploads.length, 0);
});

test('after the slip is answered with Escape, Tab still goes round inside the maker', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-shape] [data-v="square"]');
  await p.keyboard.press('Escape');
  await p.waitForSelector('.tkm .ask-slip.is-on');
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.tkm .ask-slip.is-on'));
  await p.focus('[data-tkm-save]');
  await p.keyboard.press('Tab');
  assert.equal(await p.evaluate(() => document.activeElement.matches('.tkm-tab[aria-selected="true"]')), true, 'Tab from Save wraps to the first tab');
  await p.keyboard.press('Shift+Tab');
  assert.equal(await p.evaluate(() => document.activeElement.matches('[data-tkm-save]')), true, 'Shift+Tab from it wraps back to Save');
});

test('the page\'s Attributes form takes in the new token, so saving it later keeps it', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.evaluate(() => document.body.insertAdjacentHTML('beforeend',
    '<div id="attrs" data-widget="attributes" data-endpoint="/campaigns/c1/entities/e1/fields" data-editable="true"></div>'));
  await p.addScriptTag({ url: '/static/js/widgets/attributes.js' });
  await p.waitForSelector('#attrs .chronicle-editor__edit-btn');
  await openMaker(p);
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  await p.click('#attrs .chronicle-editor__edit-btn:not([title])');
  await p.waitForSelector('#attrs [data-field-key="size"]');
  assert.equal(await p.inputValue('#attrs [data-field-key="token_image"]'), MEDIA_ID);
  await p.fill('#attrs [data-field-key="size"]', '2');
  await p.click('#attrs .chronicle-editor__edit-btn--done');
  await p.waitForFunction(() => !document.querySelector('#attrs [data-field-key]'));
  // The form sends only what changed. Had it missed the token, it would send the old value back and undo it.
  assert.equal(p.puts.length, 2);
  assert.equal(p.puts[0].fields_patch.token_image, MEDIA_ID);
  assert.deepEqual(p.puts[1], { fields_patch: { size: '2' } });
});

test('while the frames are still loading, only closing works and nothing breaks', { skip }, async (t) => {
  const p = await page(t, 'off');
  let release;
  p.gate = new Promise((r) => { release = r; });
  await p.click('#chip');
  await p.waitForSelector('.tkm.is-open [data-tkm-wait]:not([hidden])');
  await p.click('[data-tkm-shape] [data-v="square"]');
  const off = await p.evaluate(() => ['[data-tkm-file]', '[data-tkm-fill]', '[data-tkm-flip]', '[data-tkm-zoom]', '[data-tkm-save]'].map((s) => document.querySelector(s).disabled));
  assert.deepEqual(off, [true, true, true, true, true]);
  release();
  await p.waitForSelector('.tkm.is-open [data-tkm-save]:not([disabled])', { timeout: 60000 });
  const on = await p.evaluate(() => ['[data-tkm-file]', '[data-tkm-fill]', '[data-tkm-flip]', '[data-tkm-zoom]'].map((s) => document.querySelector(s).disabled));
  assert.deepEqual(on, [false, false, false, false]);
});

test('Calm and Off open it in place and hold moving frames still', { skip }, async (t) => {
  for (const motion of ['calm', 'off']) {
    const p = await page(t, motion);
    await openMaker(p);
    const cls = await p.evaluate(() => document.querySelector('.tkm').className);
    assert.match(cls, motion === 'off' ? /is-still/ : /is-calm/);
    await p.click('[data-tkm-groups] [data-g="elements"]');
    await p.click('.tkm-fr[data-v="fire"]');
    await p.hover('.tkm-fr[data-v="lava"]');
    await p.waitForTimeout(500);
    const out = await p.evaluate(() => ({ hot: !!document.querySelector('.tkm-hot'), motion: document.querySelector('[data-tkm-motion]').hidden, note: document.querySelector('[data-tkm-note]').textContent }));
    assert.deepEqual([out.hot, out.motion], [false, true], motion);
    assert.match(out.note, /holds still while motion is set to Calm or Off/);
  }
});

test('on a phone the maker fills the screen and the page does not scroll sideways', { skip }, async (t) => {
  const p = await page(t, 'off', { width: 390, height: 800 });
  await openMaker(p);
  const out = await p.evaluate(() => {
    const r = document.querySelector('.tkm-p').getBoundingClientRect(), f = document.querySelector('[data-tkm-frames]');
    return { w: Math.round(r.width), h: Math.round(r.height), wide: document.documentElement.scrollWidth > innerWidth, strip: getComputedStyle(f).overflowX };
  });
  assert.deepEqual(out, { w: 390, h: 800, wide: false, strip: 'auto' });
});

// The sprite is drawn by tools/token_frames_previews.mjs; a design added,
// removed or reordered without re-running it shows the wrong previews.
test('the previews sprite has one tile per design, in the engine\'s order', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.addScriptTag({ url: '/static/js/token_frames.js' });
  const out = await p.evaluate(async () => {
    const F = window.ChronicleTokenFrames, img = new Image();
    img.src = '/static/img/token_frames.webp';
    await img.decode();
    const n = F.designs.length, cols = 8, tile = img.naturalWidth / cols, art = F.sample(), place = F.place(art), S = 24;
    const small = (src, sx, sy) => {
      const c = document.createElement('canvas'); c.width = c.height = S;
      const g = c.getContext('2d'); g.drawImage(src, sx, sy, tile, tile, 0, 0, S, S);
      return g.getImageData(0, 0, S, S).data;
    };
    const fresh = F.designs.map((d) => {
      const c = document.createElement('canvas'); c.width = c.height = tile;
      F.render(c.getContext('2d'), tile, tile, { img: art, place, frame: d.id, colour: '', shape: 'round', t: 0, still: true });
      return small(c, 0, 0);
    });
    const dist = (a, b) => { let s = 0; for (let k = 0; k < a.length; k++) s += Math.abs(a[k] - b[k]); return s; };
    const nearest = [];
    for (let i = 0; i < n; i++) {
      const got = small(img, (i % cols) * tile, Math.floor(i / cols) * tile);
      let best = -1, bd = Infinity;
      fresh.forEach((f, j) => { const d = dist(got, f); if (d < bd) { bd = d; best = j; } });
      nearest.push(F.designs[best].id);
    }
    return { size: [img.naturalWidth, img.naturalHeight], want: [cols * tile, Math.ceil(n / cols) * tile], tile, ids: F.designs.map((d) => d.id), nearest };
  });
  assert.equal(out.tile, 128);
  assert.deepEqual(out.size, out.want, 'run node tools/token_frames_previews.mjs');
  assert.deepEqual(out.nearest, out.ids, 'run node tools/token_frames_previews.mjs');
});

/* ---------- The background remover ---------- */

async function openOn(p, art) {
  await p.evaluate((a) => { document.getElementById('chip').dataset.art = a; }, art);
  await openMaker(p);
  await p.waitForSelector('.tkm [data-tkm-wand]:not([hidden])', { timeout: 30000 });
}
async function saveToken(p) {
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  const body = p.uploads[p.uploads.length - 1].body, start = body.indexOf(Buffer.from([0x89, 0x50, 0x4e, 0x47]));
  return body.subarray(start, body.indexOf(Buffer.from('IEND')) + 8);
}
// The saved token's alpha at each point.
function alphas(p, png, pts) {
  return p.evaluate(async ([b64, pts]) => {
    const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode();
    const c = document.createElement('canvas'); c.width = img.width; c.height = img.height;
    const g = c.getContext('2d'); g.drawImage(img, 0, 0);
    return pts.map(([x, y]) => g.getImageData(x, y, 1, 1).data[3]);
  }, [png.toString('base64'), pts]);
}
// Left of the figure, inside the plain circle, and on the figure.
const BACKDROP = [60, 256], BODY = [256, 440];

test('a painted checkerboard is offered for removal, and the saved token is see-through there', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openOn(p, '/media/checker.svg');
  await p.waitForSelector('.tkm [data-tkm-offer].is-on [data-tkm-yes]');
  assert.match(await p.textContent('[data-tkm-offer-t]'), /painted checkerboard behind it/);
  assert.equal(await p.evaluate(() => Chronicle.isDirty()), false, 'the offer alone is not an edit');
  await p.click('[data-tkm-yes]');
  await p.waitForSelector('[data-tkm-did]:not([hidden]) [data-tkm-undo]');
  assert.equal(await p.textContent('[data-tkm-offer-t]'), 'Background removed.');
  assert.ok(await p.$('[data-tkm-wand].is-on'));
  await p.click('.tkm-fr[data-v="none"]');
  const png = await saveToken(p);
  assert.deepEqual(await alphas(p, png, [BACKDROP, BODY]), [0, 255]);
  // The answer is kept: opening the same picture clears it again and says so.
  await openOn(p, '/media/checker.svg');
  await p.waitForSelector('[data-tkm-offer].is-on [data-tkm-undo]');
  assert.equal(await p.textContent('[data-tkm-offer-t]'), 'Background removed, as you chose last time.');
  await p.click('[data-tkm-undo]');
  await p.waitForFunction(() => !document.querySelector('[data-tkm-wand].is-on') && document.querySelector('[data-tkm-offer]').hidden);
  await p.click('.tkm-fr[data-v="none"]');
  assert.deepEqual(await alphas(p, await saveToken(p), [BACKDROP, BODY]), [255, 255], 'Undo puts the backdrop back');
});

test('Keep it is asked once, and a painted scene is not offered at all', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openOn(p, '/media/pic.svg');
  await p.waitForTimeout(200);
  assert.equal(await p.$eval('[data-tkm-offer]', (n) => n.hidden), true, 'a gradient backdrop is a scene');
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.tkm'));
  await openOn(p, '/media/checker.svg');
  await p.click('[data-tkm-offer].is-on [data-tkm-no]');
  assert.equal(await p.$eval('[data-tkm-offer]', (n) => n.hidden), true);
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 5000 });
  await openOn(p, '/media/checker.svg');
  await p.waitForTimeout(200);
  assert.equal(await p.$eval('[data-tkm-offer]', (n) => n.hidden), true, 'not asked again');
  // The wand still clears it by hand, at any strength, and puts it back.
  await p.click('[data-tkm-wand]');
  await p.waitForSelector('[data-tkm-bgd]:not([hidden])');
  assert.equal(await p.getAttribute('[data-tkm-wand]', 'aria-expanded'), 'true');
  assert.equal(await p.$eval('[data-tkm-str] [data-v="strong"]', (b) => b.disabled), true, 'no strength until it is cleared');
  await p.click('[data-tkm-bgrm]');
  await p.click('[data-tkm-str] [data-v="strong"]');
  assert.equal(await p.getAttribute('[data-tkm-str] [data-v="strong"]', 'aria-pressed'), 'true');
  assert.match(await p.textContent('[data-tkm-bgs]'), /^Cleared the painted checkerboard/);
  await p.click('[data-tkm-bgback]');
  assert.equal(await p.$eval('[data-tkm-wand]', (b) => b.classList.contains('is-on')), false);
});

test('dragging the picture blurs nothing and redraws at most once a frame', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openOn(p, '/media/pic.svg');
  for (const id of ['stone', 'none']) {
    await p.click('.tkm-fr[data-v="' + id + '"]');
    const r = await p.$eval('.tkm-surface', (c) => { const b = c.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height }; });
    // A shadow is blurred once per token size; a drag that keeps the size reuses it.
    await p.evaluate(() => {
      const d = Object.getOwnPropertyDescriptor(CanvasRenderingContext2D.prototype, 'filter');
      window.__blurs = 0; window.__frames = 0; window.__draws = 0;
      Object.defineProperty(CanvasRenderingContext2D.prototype, 'filter', { configurable: true, get: d.get, set(v) { if (v !== 'none') window.__blurs++; d.set.call(this, v); } });
      (function count() { window.__frames++; requestAnimationFrame(count); })();
      const surface = document.querySelector('.tkm-surface'), clear = CanvasRenderingContext2D.prototype.clearRect;
      CanvasRenderingContext2D.prototype.clearRect = function () { if (this.canvas === surface) window.__draws++; return clear.apply(this, arguments); };
    });
    await p.mouse.move(r.x + 10, r.y + 10);
    await p.mouse.down();
    // Moves sent straight after each other, faster than the display, as a fast mouse sends them.
    for (let i = 1; i <= 40; i++) await p.mouse.move(r.x + 10 + i * 3, r.y + 10 + i * 2);
    await p.mouse.up();
    await p.waitForTimeout(100);
    const n = await p.evaluate(() => ({ blurs: window.__blurs, frames: window.__frames, draws: window.__draws }));
    assert.equal(n.blurs, 0, id + ': no blur filter runs during the drag');
    assert.ok(n.draws > 0 && n.draws <= n.frames + 1, `${id}: ${n.draws} redraws in ${n.frames} frames`);
  }
});

test('Erase paints the picture away, and Escape closes only the drawer', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openOn(p, '/media/pic.svg');
  await p.click('.tkm-fr[data-v="none"]');
  await p.click('[data-tkm-wand]');
  await p.click('[data-tkm-brush] [data-v="erase"]');
  assert.match(await p.textContent('[data-tkm-hint]'), /^Paint over what should go/);
  const r = await p.$eval('.tkm-surface', (c) => { const b = c.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height }; });
  await p.mouse.move(r.x + r.w * 0.2, r.y + r.h / 2);
  await p.mouse.down();
  await p.mouse.move(r.x + r.w * 0.8, r.y + r.h / 2, { steps: 12 });
  await p.mouse.up();
  assert.ok(await p.$('[data-tkm-wand].is-on'), 'the brush counts as a change to the picture');
  await p.keyboard.press('Escape');
  await p.waitForSelector('[data-tkm-bgd][hidden]', { state: 'attached' });
  assert.ok(await p.$('.tkm.is-open'), 'the maker is still open');
  assert.equal(await p.evaluate(() => document.activeElement.matches('[data-tkm-wand]')), true, 'focus goes back to the wand');
  assert.doesNotMatch(await p.textContent('[data-tkm-hint]'), /Paint over/, 'closing the drawer goes back to moving');
  const cleared = await p.evaluate(async (b64) => {
    const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode();
    const c = document.createElement('canvas'); c.width = c.height = 512;
    const g = c.getContext('2d'); g.drawImage(img, 0, 0);
    const d = g.getImageData(0, 0, 512, 512).data;
    let n = 0, all = 0;
    for (let y = 0; y < 512; y++) for (let x = 0; x < 512; x++) if ((x - 256) ** 2 + (y - 256) ** 2 < 230 * 230) { all++; if (d[(y * 512 + x) * 4 + 3] === 0) n++; }
    return n / all;
  }, (await saveToken(p)).toString('base64'));
  assert.ok(cleared > 0.03 && cleared < 0.5, `a band of the token is see-through (${cleared.toFixed(3)})`);
});

test('on a phone the wand, its drawer and the offer stay inside the stage', { skip }, async (t) => {
  const p = await page(t, 'off', { width: 390, height: 800 });
  await openOn(p, '/media/checker.svg');
  await p.waitForSelector('[data-tkm-offer].is-on');
  await p.click('[data-tkm-wand]');
  const out = await p.evaluate(() => {
    const s = document.querySelector('.tkm-stage').getBoundingClientRect();
    const inside = (sel) => { const r = document.querySelector(sel).getBoundingClientRect(); return r.left >= s.left && r.right <= s.right + 0.5 && r.top >= s.top && r.width > 0; };
    return { wand: inside('[data-tkm-wand]'), drawer: inside('[data-tkm-bgd]'), wide: document.documentElement.scrollWidth > innerWidth };
  });
  assert.deepEqual(out, { wand: true, drawer: true, wide: false });
});

/* ---------- The smart cutout ---------- */

// A stand-in for the model's worker: the real model is fetched by the Docker
// build, not kept in git. It keeps all but the picture's left 30%, which is
// enough to see the mask reach the saved token.
const FAKE_WORKER = `self.onmessage = (e) => {
  const m = e.data;
  if (m.type === 'init') { self.postMessage(m.model.byteLength > 0 && m.wasm.byteLength > 0 ? { type: 'ready' } : { type: 'error', message: 'empty' }); return; }
  const mask = new Uint8Array(1024 * 1024);
  for (let i = 0; i < mask.length; i++) mask[i] = i % 1024 < 307 ? 0 : 255;
  self.postMessage({ type: 'mask', mask }, [mask.buffer]);
};`;
function smartFiles(opts = {}) {
  return (route, path) => {
    if (path === '/static/test/worker.js') return route.fulfill({ contentType: 'application/javascript', body: FAKE_WORKER });
    if (path === '/static/test/model.onnx') return opts.modelMissing ? route.fulfill({ status: 404, body: '' }) : route.fulfill({ contentType: 'application/octet-stream', body: Buffer.alloc(3 << 20, 1) });
    if (path === '/static/test/ort.wasm') return route.fulfill({ contentType: 'application/wasm', body: Buffer.alloc(1 << 20, 1) });
    return route.fulfill({ status: 404, body: '' });
  };
}

test('the smart cutout downloads once, cuts the figure out, and the saved token is see-through round it', { skip }, async (t) => {
  const p = await page(t, 'off', undefined, smartFiles());
  await openOn(p, '/media/pic.svg');
  await p.click('[data-tkm-wand]');
  assert.match(await p.textContent('[data-tkm-smart-n]'), /about 60 MB/, 'it says what it downloads');
  assert.match(await p.textContent('[data-tkm-bgs]'), /^No plain backdrop was found\. Cut out the figure/);
  await p.click('[data-tkm-smart-go]');
  await p.waitForSelector('[data-tkm-smart][hidden]', { state: 'attached', timeout: 30000 });
  assert.equal(await p.textContent('[data-tkm-bgs]'), 'Cut out by the smart cutout. Erase or Restore to touch up the edge.');
  assert.ok(await p.$('[data-tkm-wand].is-on'));
  assert.deepEqual(await p.$$eval('[data-tkm-str] button', (bs) => bs.map((b) => b.getAttribute('aria-pressed'))), ['false', 'false', 'false']);
  assert.equal(p.fetched.filter((f) => f.startsWith('/static/test/')).length, 0, 'the stand-in files are not from disk');
  await p.click('.tkm-fr[data-v="none"]');
  assert.deepEqual(await alphas(p, await saveToken(p), [BACKDROP, [300, 256]]), [0, 255]);
});

test('a failed download says so and the cutout can be tried again', { skip }, async (t) => {
  const p = await page(t, 'off', undefined, smartFiles({ modelMissing: true }));
  await openOn(p, '/media/pic.svg');
  await p.click('[data-tkm-wand]');
  await p.click('[data-tkm-smart-go]');
  await p.waitForSelector('[data-tkm-bgs].is-error');
  assert.match(await p.textContent('[data-tkm-bgs]'), /could not be downloaded/);
  assert.equal(await p.$eval('[data-tkm-smart-go]', (b) => b.disabled), false);
  assert.equal(await p.textContent('[data-tkm-smart-l]'), 'Cut out the figure');
  assert.equal(await p.$eval('[data-tkm-wand]', (b) => b.classList.contains('is-on')), false, 'the picture is untouched');
});

test('with no smart cutout installed, the drawer does not offer one', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openOn(p, '/media/pic.svg');
  await p.click('[data-tkm-wand]');
  assert.equal(await p.$eval('[data-tkm-smart]', (n) => n.hidden), true);
  assert.match(await p.textContent('[data-tkm-bgs]'), /^No plain backdrop was found\. Clearing takes/);
});

// What the loop upload and the fields patch look like for a recorded loop.
const isWebm = (b) => b.subarray(b.indexOf(Buffer.from('\r\n\r\n')) + 4).subarray(0, 4).equals(Buffer.from([0x1a, 0x45, 0xdf, 0xa3]));

test('Moving on a moving frame records a loop, uploads it as token_loop and writes it with the still', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.click('.tkm-fr[data-v="fire"]');
  assert.equal(await p.getAttribute('[data-tkm-motionpick] [data-v="still"]', 'aria-pressed'), 'true', 'a new token starts as Still');
  await p.click('[data-tkm-motionpick] [data-v="moving"]');
  assert.match(await p.textContent('[data-tkm-note]'), /3-second loop/);
  assert.match(await p.textContent('[data-tkm-note]'), /Foundry, which has its own motion setting/, 'Off holds the preview still and says saving still moves');
  await p.evaluate(() => document.addEventListener('chronicle:token-saved', (e) => { window.__saved = e.detail; }));
  const t0 = Date.now();
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 60000 });
  assert.ok(Date.now() - t0 < 15000);
  assert.equal(p.uploads.length, 2, 'the still and the loop');
  const [png, loop] = p.uploads, text = loop.body.toString('latin1');
  assert.match(png.body.toString('latin1'), /name="usage_type"\r\n\r\nentity_image/);
  assert.match(text, /name="usage_type"\r\n\r\ntoken_loop/);
  assert.match(text, /name="entity_id"\r\n\r\ne1/);
  assert.match(text, /name="campaign_id"\r\n\r\nc1/);
  assert.match(text, /filename="token.webm"\r\nContent-Type: video\/webm\r\n/);
  assert.ok(isWebm(loop.body), 'EBML header');
  assert.ok(loop.body.length < 2 * 1024 * 1024);
  const patch = p.puts[0].fields_patch;
  assert.deepEqual([patch.token_image, patch.token_loop, patch.token_motion], [MEDIA_ID, MEDIA_ID, 'moving']);
  const ev = await p.evaluate(() => window.__saved);
  assert.deepEqual([ev.loopId, ev.motion], [MEDIA_ID, 'moving']);
});

test('Still on a moving frame records nothing, and the saved choice comes back on reopening', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.click('.tkm-fr[data-v="fire"]');
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.equal(p.uploads.length, 1);
  assert.deepEqual([p.puts[0].fields_patch.token_motion, 'token_loop' in p.puts[0].fields_patch], ['still', false]);
  p.saved = { token_motion: 'moving', token_loop: MEDIA_ID };
  await openMaker(p);
  assert.equal(await p.getAttribute('[data-tkm-motionpick] [data-v="moving"]', 'aria-pressed'), 'true', 'the page said Moving');
});

test('a browser that cannot keep transparency in a WebM saves the still and says so', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.addInitScript(() => { Object.defineProperty(navigator, 'userAgent', { get: () => 'Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0' }); });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => window.Chronicle && window.Chronicle.tokenMaker);
  // The page already has a moving token: the new still must not go out beside it.
  p.saved = { token_motion: 'moving', token_loop: MEDIA_ID };
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.click('.tkm-fr[data-v="fire"]');
  assert.equal(await p.isHidden('[data-tkm-motionpick]'), true);
  assert.match(await p.textContent('[data-tkm-note]'), /cannot record a see-through loop/);
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.equal(p.uploads.length, 1);
  assert.deepEqual(Object.keys(p.puts[0].fields_patch).sort(), ['token_framing', 'token_image', 'token_motion']);
  assert.equal(p.puts[0].fields_patch.token_motion, 'still', 'a new still beside an old loop says Still, so Foundry never plays a loop that does not match it');
  assert.equal('token_loop' in p.puts[0].fields_patch, false, 'the old loop id is kept');
});

test('the page remembers the framing; a bad or mismatched one opens fresh', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.click('.tkm-fr[data-v="fire"]');
  await p.click('[data-tkm-colour="#2f5fc8"]');
  await p.click('[data-tkm-flip]');
  await p.keyboard.press('Escape'); // the slip: leave the work
  await p.waitForSelector('.tkm .ask-slip.is-on');
  await p.keyboard.press('Escape');
  await p.focus('.tkm-surface');
  for (let i = 0; i < 4; i++) await p.keyboard.press('ArrowRight');
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  const framing = p.puts[0].fields_patch.token_framing;
  assert.equal(framing.frame, 'fire'); assert.equal(framing.colour, '#2f5fc8'); assert.equal(framing.flip, true);
  p.saved = { token_framing: framing };
  p.puts.length = 0;
  await openMaker(p);
  assert.equal(await p.getAttribute('[data-tkm-flip]', 'aria-pressed'), 'true');
  assert.equal(await p.getAttribute('.tkm-fr[data-v="fire"]', 'aria-pressed'), 'true');
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.deepEqual(p.puts[0].fields_patch.token_framing, framing, 'saving again without moving anything keeps the placement exactly');
  for (const bad of [{ v: 1, frame: 'fire', colour: '', shape: 'round', flip: false, place: { img: { x: 5000, y: 5000, s: 1 }, fr: { x: 550, y: 550, w: 500, h: 500 } } }, 'nonsense', { v: 2 }, { v: 1, frame: 'fire', place: { img: { x: 'a' } } }]) {
    p.saved = { token_framing: bad };
    await openMaker(p);
    assert.equal(await p.isDisabled('[data-tkm-save]'), false);
    await p.click('[data-tkm-close]');
    await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 10000 });
  }
});

test('the tab-switch fade is off under reduced motion and Off', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-tab="picture"]');
  assert.equal(await p.evaluate(() => getComputedStyle(document.getElementById('tkm-panel')).animationName), 'none', 'data-motion=off');
  await p.evaluate(() => document.documentElement.removeAttribute('data-motion'));
  await p.click('[data-tkm-tab="token"]');
  assert.equal(await p.evaluate(() => getComputedStyle(document.getElementById('tkm-panel')).animationName), 'tkm-tabfade', 'it fades when motion is on');
  await p.emulateMedia({ reducedMotion: 'reduce' });
  await p.click('[data-tkm-tab="picture"]');
  assert.equal(await p.evaluate(() => getComputedStyle(document.getElementById('tkm-panel')).animationName), 'none', 'reduced motion');
});

test('the Picture tab frames the whole page picture and saves it as framed_image only', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openMaker(p);
  await p.click('[data-tkm-tab="picture"]');
  assert.equal(await p.getAttribute('[data-tkm-tab="picture"]', 'aria-selected'), 'true');
  const shown = await p.evaluate(() => {
    const F = window.ChronicleTokenFrames;
    const tiles = [...document.querySelectorAll('[data-tkm-frames] .tkm-fr')].map((b) => b.getAttribute('data-v'));
    return { tiles, allFit: tiles.every((id) => F.fits(id, 'picture')), shape: getComputedStyle(document.querySelector('[data-tkm-shape]').closest('section')).display,
      aspect: getComputedStyle(document.querySelector('[data-tkm-aspect]').closest('section')).display, map: getComputedStyle(document.querySelector('[data-tkm-map]').closest('section')).display,
      title: document.getElementById('tkm-title').textContent, save: document.querySelector('[data-tkm-save]').textContent };
  });
  assert.equal(shown.allFit, true); assert.ok(shown.tiles.length > 1);
  assert.deepEqual([shown.shape, shown.map], ['none', 'none']);
  assert.notEqual(shown.aspect, 'none');
  assert.deepEqual([shown.title, shown.save], ['Picture for Brother Ansel', 'Save the framed picture']);
  await p.click('[data-tkm-aspect] [data-v="wide"]');
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  assert.equal(p.uploads.length, 1);
  const up = p.uploads[0], text = up.body.toString('latin1');
  assert.match(text, /name="usage_type"\r\n\r\nentity_image/);
  assert.match(text, /filename="framed.png"/);
  const png = up.body.subarray(up.body.indexOf(Buffer.from([0x89, 0x50, 0x4e, 0x47])));
  assert.deepEqual([png.readUInt32BE(16), png.readUInt32BE(20)], [1024, 768]);
  const patch = p.puts[0].fields_patch;
  assert.deepEqual(Object.keys(patch).sort(), ['framed_image', 'token_framing']);
  assert.equal(patch.framed_image, MEDIA_ID);
  assert.equal(patch.token_framing.picture.aspect, 'wide');
  assert.equal(patch.token_framing.v, 1);
  assert.equal(patch.token_framing.frame && typeof patch.token_framing.frame, 'string');
});

test('switching tabs keeps each tab\'s own frame; a function saver gets the extras', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.evaluate(() => {
    window.__got = [];
    Chronicle.tokenMaker.open({ campaignId: 'c1', entityId: 'e1', name: 'New', art: '/media/pic.svg', from: document.getElementById('chip'), save: (id, info) => { window.__got.push([id, info]); } });
  });
  await p.waitForSelector('.tkm.is-open [data-tkm-save]:not([disabled])', { timeout: 60000 });
  await p.click('[data-tkm-groups] [data-g="elements"]');
  await p.click('.tkm-fr[data-v="fire"]');
  await p.click('[data-tkm-tab="picture"]');
  const wired = await p.evaluate(() => {
    const panel = document.getElementById('tkm-panel');
    return [panel.getAttribute('role'), panel.getAttribute('aria-labelledby'), panel.classList.contains('is-tabfade'),
      [...document.querySelectorAll('[role="tab"]')].map((b) => b.getAttribute('aria-controls')).join()];
  });
  assert.deepEqual(wired, ['tabpanel', 'tkm-tab-picture', true, 'tkm-panel,tkm-panel'], 'tabs control one panel that is labelled by the selected tab, and the switch fades');
  const pic = await p.evaluate(() => document.querySelector('[data-tkm-frames] .tkm-fr[aria-pressed="true"]').getAttribute('data-v'));
  assert.notEqual(pic, 'fire');
  await p.click('[data-tkm-tab="token"]');
  assert.equal(await p.getAttribute('#tkm-panel', 'aria-labelledby'), 'tkm-tab-token');
  assert.equal(await p.getAttribute('.tkm-fr[data-v="fire"]', 'aria-pressed'), 'true');
  await p.click('[data-tkm-save]');
  await p.waitForFunction(() => !document.querySelector('.tkm'), null, { timeout: 30000 });
  const got = await p.evaluate(() => window.__got);
  assert.equal(got.length, 1);
  assert.equal(got[0][0], MEDIA_ID);
  assert.deepEqual([got[0][1].loopId, got[0][1].motion, got[0][1].framedId, got[0][1].framing.frame], ['', 'still', '', 'fire']);
  assert.equal(got[0][1].id, MEDIA_ID, 'the upload reply is still in there');
});

test('a quick preview of a frame looks like the frame drawn in full', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.addScriptTag({ url: '/static/js/token_frames.js' });
  const worst = await p.evaluate(() => {
    const F = window.ChronicleTokenFrames, art = F.sample(), place = F.place(art), S = 176;
    const draw = (id, quick, size) => {
      const c = document.createElement('canvas'); c.width = c.height = size;
      F.render(c.getContext('2d'), size, size, { img: art, place, frame: id, colour: '', shape: 'round', t: 0, still: true, quick });
      return c;
    };
    const data = (c) => { const o = document.createElement('canvas'); o.width = o.height = 44; const g = o.getContext('2d'); g.drawImage(c, 0, 0, 44, 44); return g.getImageData(0, 0, 44, 44).data; };
    let worst = { id: '', d: 0 };
    for (const d of F.designs) {
      // The quick one first: once a frame is made in full, quick previews are cut from that.
      const q = data(draw(d.id, true, S)), full = data(draw(d.id, false, S));
      let sum = 0; for (let k = 0; k < q.length; k++) sum += Math.abs(q[k] - full[k]);
      const mean = sum / q.length;
      if (mean > worst.d) worst = { id: d.id, d: mean };
    }
    return worst;
  });
  // Out of 255 a channel: the two differ by resampling grain only.
  assert.ok(worst.d < 6, `${worst.id} differs by ${worst.d.toFixed(1)}`);
});
