// hero_stage_browser.test.mjs — the Hero stage (Chronicle.heroStage) in a real
// Chromium, loaded the way the layout does it: boot.js's stub loads the token
// maker's shared kit, then hero_stage.js from the template's data-stage URL.
// A page's "Make token" opens the stage over the page; a look picked from the
// strip changes the token; Done uploads the token and writes the page's
// fields in one patch, then shows where the look appears; closing with
// unsaved work asks first; Start over puts back the opening look and can be
// undone; the picture view moves the token's cut; one-key shortcuts never
// fire while typing; Calm and Off open it without growing.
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

const CSS = ':root{--dur-slide:360ms;--ease-slide:ease;--dur-standard:200ms;--dur-micro:120ms;--ease-out:ease}' +
  read('static/css/input.css').split('\n').filter((l) => l.includes('ask-slip')).join('\n');

const HTML = (motion) => `<!doctype html><html${motion ? ` data-motion="${motion}" data-view-motion="calm"` : ''}><head><meta charset="utf-8">
<style>${CSS}html,body{margin:0}.pic{position:relative;width:320px;height:224px;margin:40px}</style></head><body>
<div class="pic"><img src="/media/pic.svg" alt="" style="width:100%;height:100%;object-fit:cover">
<button type="button" id="chip" data-hero-stage data-campaign-id="c1" data-entity-id="e1" data-name="Brother Ansel" data-subtitle="Hero" data-art="/media/pic.svg">Make token</button>
<input id="typing" aria-label="Notes"></div>
<template id="chronicle-token-maker-src" data-src="/static/js/token_maker.js?v=t" data-engine="/static/js/token_frames.js?v=t" data-css="/static/css/token_maker.css?v=t" data-previews="/static/img/token_frames.webp?v=t" data-cutout="/static/js/token_cutout.js?v=t" data-stage="/static/js/hero_stage.js?v=t" data-stage-css="/static/css/hero_stage.css?v=t"></template>
<script src="/static/js/theme.js"></script><script src="/static/js/motion_rest.js"></script>
<script src="/static/vendor/htmx.min.js" defer></script><script src="/static/js/boot.js" defer></script>
</body></html>`;

const PIC = '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800"><defs><linearGradient id="g" x2="1" y2="1">' +
  '<stop offset="0" stop-color="#2d4b6e"/><stop offset=".5" stop-color="#6d8fb3"/><stop offset="1" stop-color="#b9763f"/></linearGradient></defs>' +
  '<rect width="600" height="800" fill="url(#g)"/>' +
  '<circle cx="300" cy="260" r="120" fill="#e8c39e"/><rect x="150" y="380" width="300" height="420" rx="60" fill="#8a2f2f"/></svg>';

// The same figure on the checkerboard an art tool paints for "no background".
const CHECKER = '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800"><defs><pattern id="c" width="32" height="32" patternUnits="userSpaceOnUse">' +
  '<rect width="32" height="32" fill="#fff"/><rect width="16" height="16" fill="#d0d0d0"/><rect x="16" y="16" width="16" height="16" fill="#d0d0d0"/></pattern></defs>' +
  '<rect width="600" height="800" fill="url(#c)"/>' +
  '<circle cx="300" cy="260" r="120" fill="#e8c39e"/><rect x="150" y="380" width="300" height="420" rx="60" fill="#8a2f2f"/></svg>';

// A second picture: the token's own, a wolf-grey square.
const OWN = '<svg xmlns="http://www.w3.org/2000/svg" width="500" height="500"><rect width="500" height="500" fill="#3b4250"/>' +
  '<circle cx="250" cy="220" r="130" fill="#9aa3ad"/></svg>';

const TYPES = { '.js': 'application/javascript', '.css': 'text/css', '.webp': 'image/webp' };

async function page(t, motion, viewport = { width: 1280, height: 860 }, deviceScaleFactor = 1) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport, deviceScaleFactor });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  p.fetched = []; p.uploads = []; p.puts = []; p.saved = {};
  await p.route('**/*', async (route) => {
    const req = route.request(), u = new URL(req.url());
    if (u.pathname === '/') return route.fulfill({ contentType: 'text/html', body: HTML(motion) });
    if (u.pathname === '/media/pic.svg') return route.fulfill({ contentType: 'image/svg+xml', body: p.checker ? CHECKER : PIC });
    if (u.pathname === '/media/upload' && req.method() === 'POST') {
      p.uploads.push({ type: req.headers()['content-type'] || '' });
      return route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify({ id: MEDIA_ID, url: '/media/' + MEDIA_ID }) });
    }
    if (u.pathname === '/campaigns/c1/entities/e1/fields' && req.method() === 'PUT') {
      p.puts.push(JSON.parse(req.postData()));
      return route.fulfill({ contentType: 'application/json', body: '{}' });
    }
    if (u.pathname === '/campaigns/c1/entities/e1/fields' && p.unreadable) return route.fulfill({ status: 500, body: '' });
    if (u.pathname === '/media/own.svg') return route.fulfill({ contentType: 'image/svg+xml', body: OWN });
    if (u.pathname === '/campaigns/c1/pages/e1/layers') return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ layers: p.layers || [], canEdit: false }) });
    if (u.pathname === '/campaigns/c1/entities/e1/fields') {
      const body = { fields_data: { token_image: '', ...p.saved } };
      if (p.saved.token_source) body.token_source_url = '/media/own.svg';
      if (p.saved.token_looks) body.token_look_urls = { [MEDIA_ID]: '/media/own.svg' };
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
    }
    const file = join(root, u.pathname);
    if (!u.pathname.startsWith('/static/') || !existsSync(file)) return route.fulfill({ status: 404, body: '' });
    p.fetched.push(u.pathname);
    return route.fulfill({ contentType: TYPES[extname(file)] || 'application/octet-stream', body: readFileSync(file) });
  });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => window.Chronicle && window.Chronicle.heroStage);
  return p;
}
async function openStage(p) {
  await p.click('#chip');
  await p.waitForSelector('.hs.is-open [data-hs-done]:not([disabled])', { timeout: 60000 });
}

test('nothing of the stage loads with the page; Make token opens it over the page', { skip }, async (t) => {
  const p = await page(t, 'off');
  assert.deepEqual(p.fetched.filter((f) => /hero_stage|token_maker/.test(f)), []);
  await openStage(p);
  const s = await p.evaluate(() => {
    const el = document.querySelector('.hs');
    return {
      dialog: el.getAttribute('role'), modal: el.getAttribute('aria-modal'), title: document.getElementById('hs-title').textContent,
      who: el.querySelector('.hs-who').textContent, looks: el.querySelectorAll('[data-hs-tiles] .hs-tile').length,
      inert: document.querySelector('.pic').inert, lock: document.documentElement.classList.contains('hs-lock'),
      pressable: [...el.querySelectorAll('[data-hs-press]')].map((b) => b.getAttribute('data-hs-press'))
    };
  });
  assert.deepEqual(s, { dialog: 'dialog', modal: 'true', title: 'Brother Ansel', who: 'Brother AnselHero', looks: 6, inert: true, lock: true, pressable: ['token', 'portrait'] });
  assert.ok(p.fetched.includes('/static/js/hero_stage.js') && p.fetched.includes('/static/css/hero_stage.css'));
});

test('a look from the strip changes the token, and Done saves it in one patch, then shows where it appears', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  const before = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  const pick = await p.evaluate(() => [...document.querySelectorAll('[data-hs-tiles] .hs-tile')].findIndex((b) => b.getAttribute('aria-selected') !== 'true'));
  await p.click(`[data-hs-tiles] .hs-tile >> nth=${pick}`);
  assert.equal(await p.getAttribute(`[data-hs-tiles] .hs-tile >> nth=${pick}`, 'aria-selected'), 'true');
  assert.notEqual(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), before, 'the token did not change');
  assert.equal(await p.isEnabled('[data-hs-undo]'), true);
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  // The still always; a loop too when the look's frame moves.
  assert.ok(p.uploads.length === 1 || p.uploads.length === 2, `uploads: ${p.uploads.length}`);
  assert.equal(p.puts.length, 1);
  const patch = p.puts[0].fields_patch;
  assert.equal(patch.token_image, MEDIA_ID);
  assert.equal(patch.token_motion, p.uploads.length === 2 ? 'moving' : 'still');
  assert.equal(patch.token_framing.v, 1);
  assert.equal(typeof patch.token_framing.frame, 'string');
  assert.ok(!('framed_image' in patch), 'an unchanged portrait is not re-uploaded');
  const rv = await p.evaluate(() => ({
    text: document.querySelector('.hs-rv-title').textContent,
    captions: [...document.querySelectorAll('.hs-rv figcaption')].map((f) => f.textContent),
    done: document.querySelector('[data-hs-done]').textContent, tray: document.querySelector('[data-hs-tray]').hidden
  }));
  assert.deepEqual(rv, { text: 'Brother Ansel’s look is saved. It shows here:', captions: ['The hover card', 'The Foundry map'], done: 'Back to the page', tray: true });
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs'));
  assert.equal(await p.evaluate(() => document.activeElement && document.activeElement.id), 'chip', 'focus goes back to Make token');
  assert.equal(await p.evaluate(() => document.querySelector('.pic').inert), false);
});

test('closing with unsaved changes asks first; Start over puts the opening look back and can be undone', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  const start = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  assert.equal(await p.isDisabled('[data-hs-reset]'), true, 'nothing to start over from yet');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  assert.equal(await p.isEnabled('[data-hs-reset]'), true);
  await p.click('[data-hs-reset]');
  assert.equal(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), start, 'Start over did not put the look back');
  await p.click('[data-hs-undo]');
  assert.notEqual(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), start, 'undo did not return to the change');
  await p.click('[data-hs-close]');
  await p.waitForSelector('.ask-slip.is-on');
  assert.ok(await p.evaluate(() => !!document.querySelector('.hs')), 'it closed without asking');
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.ask-slip.is-on'));
  assert.ok(await p.evaluate(() => !!document.querySelector('.hs')), 'a second Escape closed the stage');
  await p.click('[data-hs-close]');
  await p.click('.ask-slip.is-on >> text=Discard the changes');
  await p.waitForFunction(() => !document.querySelector('.hs'));
  assert.equal(p.puts.length, 0);
});

test('the token opens big, the picture opens with its cuts, and an arrow key moves the token cut', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  await p.click('.hs-token');
  assert.equal(await p.evaluate(() => document.querySelector('.hs').classList.contains('is-token')), true);
  assert.equal(await p.getAttribute('[data-hs-tab="token"]', 'aria-selected'), 'true');
  assert.ok(await p.evaluate(() => document.querySelector('.hs-token').getBoundingClientRect().width) >= 140);
  await p.click('[data-hs-tab="portrait"]');
  assert.equal(await p.getAttribute('[data-hs-tab="portrait"]', 'aria-selected'), 'true');
  assert.equal(await p.isVisible('[data-hs-pic]'), true);
  const box = () => p.evaluate(() => { const s = document.querySelector('[data-hs-cut="token"]').style; return { left: parseFloat(s.left), width: parseFloat(s.width) }; });
  const was = await box();
  await p.focus('[data-hs-cut="token"]');
  for (let i = 0; i < 4; i++) await p.keyboard.press('+');
  const small = await box();
  assert.ok(small.width < was.width, 'plus did not make the cut smaller');
  await p.keyboard.press('Shift+ArrowRight');
  assert.ok((await box()).left > small.left, 'the cut did not move right');
  await p.keyboard.press('Escape');
  assert.equal(await p.evaluate(() => document.querySelector('.hs').classList.contains('is-portrait')), false, 'Escape leaves the picture view first');
  assert.ok(await p.evaluate(() => !!document.querySelector('.hs')), 'Escape closed the whole stage');
});

test('one-key shortcuts do nothing while focus is in a field', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  const changed = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  await p.evaluate(() => {
    const i = document.createElement('input'); i.id = 'inner'; document.querySelector('.hs-msg').after(i); i.focus();
  });
  await p.keyboard.press('z');
  assert.equal(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), changed, 'z undid while typing');
  await p.evaluate(() => document.querySelector('.hs-p').focus());
  await p.keyboard.press('z');
  assert.notEqual(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), changed, 'z did not undo');
});

test('Calm fades the stage in place and Off shows it at once; neither grows from the button', { skip }, async (t) => {
  for (const [motion, cls] of [['off', 'is-still'], [null, null]]) {
    const p = await page(t, motion);
    if (!motion) await p.emulateMedia({ reducedMotion: 'reduce' });
    await openStage(p);
    const c = await p.evaluate(() => document.querySelector('.hs').className);
    assert.ok(c.includes('is-still'), `${motion || 'reduced motion'}: ${c}`);
    if (cls) assert.ok(c.includes(cls));
  }
  const p = await page(t, 'calm-only');
  await p.evaluate(() => { document.documentElement.removeAttribute('data-motion'); window.Chronicle.reducedMotion = () => true; });
  await openStage(p);
  assert.ok(await p.evaluate(() => document.querySelector('.hs').classList.contains('is-calm')));
});

test('a painted backdrop is offered for clearing; the choice can be undone, and is remembered on Done', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.checker = true;
  await openStage(p);
  await p.waitForSelector('[data-hs-backdrop]', { timeout: 20000 });
  assert.equal(await p.textContent('[data-hs-backdrop]'), 'Clear the backdrop', 'cleared before anyone asked');
  const before = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  await p.click('[data-hs-backdrop]');
  assert.equal(await p.textContent('[data-hs-backdrop]'), 'Put the backdrop back');
  assert.notEqual(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), before);
  await p.click('[data-hs-undo]');
  assert.equal(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), before, 'undo did not bring the backdrop back');
  await p.click('[data-hs-backdrop]');
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  const answers = await p.evaluate(() => JSON.parse(localStorage.getItem('chronicle.tokenMaker.bg') || '[]'));
  assert.equal(answers[0] && answers[0].a, 'remove');
});

test('a first visit saves a token on Done even when the opening look is kept, and the saved view hides the picture', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  await p.click('.hs-portrait');
  assert.equal(await p.isVisible('[data-hs-pic]'), true);
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  assert.equal(p.puts.length, 1);
  assert.equal(p.puts[0].fields_patch.token_image, MEDIA_ID, 'no token was saved on a first visit');
  assert.equal(await p.isVisible('[data-hs-pic]'), false, 'the picture view shows through the saved view');
  await p.click('[data-hs-again]');
  assert.equal(await p.isVisible('[data-hs-tray]'), true);
  assert.equal(await p.textContent('[data-hs-done]'), 'Done');
});

test('the strip is one tab stop; arrow keys move along the tabs and the tiles', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  assert.equal(await p.evaluate(() => [...document.querySelectorAll('.hs-tile')].filter((b) => b.tabIndex === 0).length), 1);
  await p.focus('[data-hs-tab="looks"]');
  await p.keyboard.press('ArrowRight');
  assert.equal(await p.getAttribute('[data-hs-tab="token"]', 'aria-selected'), 'true');
  assert.equal(await p.evaluate(() => document.activeElement.getAttribute('data-hs-tab')), 'token');
  await p.focus('.hs-tile[tabindex="0"]');
  const a = await p.evaluate(() => document.activeElement.getAttribute('data-hs-tile'));
  await p.keyboard.press('ArrowRight');
  assert.notEqual(await p.evaluate(() => document.activeElement.getAttribute('data-hs-tile')), a);
  // A colour dot keeps focus after the strip redraws.
  await p.focus('[data-hs-colour="#b02a24"]').catch(() => p.focus('[data-hs-colour]:not([data-hs-colour=""])'));
  const dot = await p.evaluate(() => document.activeElement.getAttribute('data-hs-colour'));
  await p.keyboard.press('Enter');
  assert.equal(await p.evaluate(() => document.activeElement.getAttribute('data-hs-colour')), dot);
  assert.equal(await p.getAttribute(`[data-hs-colour="${dot}"]`, 'aria-pressed'), 'true');
});

test('a picture from another site says so', { skip }, async (t) => {
  const p = await page(t, 'off');
  await p.evaluate(() => document.getElementById('chip').setAttribute('data-art', 'https://elsewhere.example/pic.png'));
  await p.click('#chip');
  await p.waitForSelector('[data-hs-wait]:not([hidden])');
  await p.waitForFunction(() => /another site/.test(document.querySelector('[data-hs-wait]').textContent));
  assert.equal(await p.isVisible('[data-hs-tray]'), false);
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs'));
});

test('when the page cannot be read, Done with no changes saves nothing over the token it may have', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.unreadable = true;
  await openStage(p);
  assert.match(await p.textContent('[data-hs-msg]'), /could not be read/);
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs'));
  assert.equal(p.puts.length, 0);
  assert.equal(p.uploads.length, 0);
});

test('the token can use another picture: the portrait keeps the page picture, and Done saves the token\'s picture with it', { skip }, async (t) => {
  const p = await page(t, 'off');
  await openStage(p);
  const png = await p.screenshot({ clip: { x: 0, y: 0, width: 120, height: 120 } });
  const before = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  const portrait = await p.evaluate(() => document.querySelector('.hs-portrait canvas').toDataURL());
  await p.click('[data-hs-tab="token"]');
  assert.equal(await p.locator('[data-hs-tpage]').count(), 0, 'no way back before another picture is chosen');
  await p.setInputFiles('[data-hs-tfile]', { name: 'wolf.png', mimeType: 'image/png', buffer: png });
  await p.waitForSelector('[data-hs-tpage]');
  assert.notEqual(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), before, 'the token did not change');
  assert.equal(await p.evaluate(() => document.querySelector('.hs-portrait canvas').toDataURL()), portrait, 'the portrait changed');
  // The picture view shows both pictures, each with its own cut.
  await p.click('[data-hs-tab="portrait"]');
  const view = await p.evaluate(() => ({
    two: document.querySelector('[data-hs-pic]').classList.contains('is-two'),
    tframe: !document.querySelector('[data-hs-tframe]').hidden,
    tokenCutHome: document.querySelector('[data-hs-cut="token"]').parentElement.hasAttribute('data-hs-tframe'),
    pictureCutHome: document.querySelector('[data-hs-cut="picture"]').parentElement.hasAttribute('data-hs-mframe')
  }));
  assert.deepEqual(view, { two: true, tframe: true, tokenCutHome: true, pictureCutHome: true });
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  assert.equal(p.puts.length, 1);
  const patch = p.puts[0].fields_patch;
  assert.equal(patch.token_source, MEDIA_ID, 'the token\'s picture is saved');
  assert.equal(patch.token_image, MEDIA_ID);
  assert.ok(!('framed_image' in patch), 'the portrait is not re-made');
  // Picture, still, and a loop when the frame moves.
  assert.ok(p.uploads.length === 2 || p.uploads.length === 3, `uploads: ${p.uploads.length}`);
});

test('a token with its own picture reopens on it, and Back to the page picture clears it on Done', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.saved = { token_image: MEDIA_ID, token_source: MEDIA_ID, token_motion: 'still', token_framing: { v: 1, frame: 'fire', colour: '', shape: 'round', flip: false } };
  await openStage(p);
  await p.click('[data-hs-tab="token"]');
  await p.waitForSelector('[data-hs-tpage]');
  assert.match(await p.evaluate(() => document.querySelector('[data-hs-tframe] img').src), /\/media\/own\.svg$/);
  await p.click('[data-hs-tpage]');
  assert.equal(await p.locator('[data-hs-tpage]').count(), 0);
  // One undo step brings the picture back.
  await p.click('[data-hs-undo]');
  await p.waitForSelector('[data-hs-tpage]');
  await p.click('[data-hs-tpage]');
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  const patch = p.puts[0].fields_patch;
  assert.ok('token_source' in patch && patch.token_source === null, 'going back clears the token\'s picture');
});

test('after Change again, Start over keeps the token\'s own picture and never clears it on Done', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.saved = { token_image: MEDIA_ID, token_source: MEDIA_ID, token_motion: 'still', token_framing: { v: 1, frame: 'fire', colour: '', shape: 'round', flip: false } };
  await openStage(p);
  await p.click('[data-hs-tab="token"]');
  await p.waitForSelector('[data-hs-tpage]');
  await p.click('[data-hs-tab="looks"]');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  assert.ok(!('token_source' in p.puts[0].fields_patch), 'a look change touched the token\'s picture');
  await p.click('[data-hs-again]');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  await p.click('[data-hs-reset]');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  await p.click('[data-hs-tab="token"]');
  assert.equal(await p.locator('[data-hs-tpage]').count(), 1, 'Start over dropped the token\'s picture');
  await p.click('[data-hs-done]');
  await p.waitForSelector('[data-hs-reveal]:not([hidden])');
  const last = p.puts[p.puts.length - 1].fields_patch;
  assert.ok(!('token_source' in last), 'the token\'s picture was cleared: ' + JSON.stringify(last));
});

test('a look for a state: made from the Looks tab, saved on its own, and the everyday token is untouched', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.layers = [{ name: 'Lycanthrope', source: '' }, { name: 'Risen', source: 'drawsteel:revenant' }];
  p.saved = { token_image: MEDIA_ID, token_motion: 'still', token_framing: { v: 1, frame: 'fire', colour: '', shape: 'round', flip: false } };
  await openStage(p);
  const everyday = await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());
  await p.click('[data-hs-states]');
  await p.waitForSelector('[data-hs-lookfor="0"]');
  assert.match(await p.textContent('[data-hs-statelist]'), /Lycanthrope\s*on now, no look yet/);
  await p.click('[data-hs-lookfor="0"]');
  await p.waitForSelector('.hs.is-lookmode');
  assert.equal(await p.isVisible('[data-hs-tab="portrait"]'), false, 'the portrait is offered while making a look');
  await p.fill('[data-hs-lookname]', 'Wolf form');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs.is-lookmode'));
  assert.equal(p.puts.length, 1);
  const patch = p.puts[0].fields_patch;
  assert.deepEqual(Object.keys(patch), ['token_looks'], 'a look save touched other keys: ' + JSON.stringify(patch));
  assert.equal(patch.token_looks.length, 1);
  const l = patch.token_looks[0];
  assert.equal(l.state, 'name:lycanthrope');
  assert.equal(l.name, 'Wolf form');
  assert.equal(l.token_image, MEDIA_ID);
  assert.equal(l.token_framing.v, 1);
  assert.match(await p.textContent('[data-hs-msg]'), /While Lycanthrope is on, the token shows Wolf form/);
  assert.equal(await p.evaluate(() => document.querySelector('.hs-token canvas').toDataURL()), everyday, 'the everyday token changed');
  assert.equal(await p.textContent('.hs-title'), 'Brother Ansel');
  // The list now offers to change it; a preset layer is keyed by its preset.
  await p.click('[data-hs-states]');
  await p.waitForSelector('[data-hs-lookfor="0"]');
  assert.equal(await p.textContent('[data-hs-lookfor="0"]'), 'Change');
  await p.click('[data-hs-lookfor="1"]');
  await p.waitForSelector('.hs.is-lookmode');
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs.is-lookmode'));
  assert.deepEqual(p.puts[1].fields_patch.token_looks.map((x) => x.state), ['name:lycanthrope', 'drawsteel:revenant']);
});

test('a look reopens on its saved framing and picture, and Remove this look takes it out', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.layers = [{ name: 'Lycanthrope', source: '' }];
  const look = { state: 'name:lycanthrope', name: 'Wolf form', token_image: MEDIA_ID, token_source: MEDIA_ID, token_framing: { v: 1, frame: 'fire', colour: '', shape: 'square', flip: false } };
  p.saved = { token_image: MEDIA_ID, token_looks: [look, { state: 'name:other', name: 'Bat', token_image: MEDIA_ID }] };
  await openStage(p);
  await p.click('[data-hs-states]');
  await p.click('[data-hs-lookfor="0"]');
  await p.waitForSelector('.hs.is-lookmode');
  assert.equal(await p.inputValue('[data-hs-lookname]'), 'Wolf form');
  await p.click('[data-hs-tab="token"]');
  await p.waitForSelector('[data-hs-tpage]');
  await p.click('[data-hs-unlook]');
  await p.waitForFunction(() => !document.querySelector('.hs.is-lookmode'));
  assert.deepEqual(p.puts[0].fields_patch, { token_looks: [{ state: 'name:other', name: 'Bat', token_image: MEDIA_ID }] });
});

test('with nothing on the page, Looks for states says so; unsaved work is saved before making a look', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.layers = [];
  p.saved = { token_image: MEDIA_ID, token_motion: 'still', token_framing: { v: 1, frame: 'fire', colour: '', shape: 'round', flip: false } };
  await openStage(p);
  await p.click('[data-hs-states]');
  await p.waitForFunction(() => /Nothing is changing/.test(document.querySelector('[data-hs-statelist]').textContent));
  p.layers = [{ name: 'Lycanthrope', source: '' }];
  await p.click('[data-hs-states]');
  await p.click('[data-hs-tiles] .hs-tile:not([aria-selected="true"]) >> nth=0');
  await p.click('[data-hs-states]');
  await p.click('[data-hs-lookfor="0"]');
  assert.equal(await p.locator('.hs.is-lookmode').count(), 0);
  assert.match(await p.textContent('[data-hs-msg]'), /Press Done/);
});

test('a look just made reopens on its picture; with the saved looks unread, no look can be made', { skip }, async (t) => {
  const p = await page(t, 'off');
  p.layers = [{ name: 'Lycanthrope', source: '' }];
  p.saved = { token_image: MEDIA_ID, token_source: MEDIA_ID, token_motion: 'still', token_framing: { v: 1, frame: 'fire', colour: '', shape: 'round', flip: false } };
  await openStage(p);
  await p.click('[data-hs-tab="token"]');
  await p.waitForSelector('[data-hs-tpage]');
  await p.click('[data-hs-tab="looks"]');
  await p.click('[data-hs-states]');
  await p.click('[data-hs-lookfor="0"]');
  await p.waitForSelector('.hs.is-lookmode');
  await p.click('[data-hs-done]');
  await p.waitForFunction(() => !document.querySelector('.hs.is-lookmode'));
  assert.equal(p.puts[0].fields_patch.token_looks[0].token_source, MEDIA_ID, 'the look did not keep the picture it was cut from');
  await p.click('[data-hs-states]');
  await p.click('[data-hs-lookfor="0"]');
  await p.waitForSelector('.hs.is-lookmode');
  assert.doesNotMatch(await p.textContent('[data-hs-msg]'), /could not be opened/);
  await p.click('[data-hs-tab="token"]');
  await p.waitForSelector('[data-hs-tpage]');
  // Escape with nothing unsaved goes back to the everyday token, not out.
  await p.keyboard.press('Escape');
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.hs.is-lookmode'));
  assert.equal(await p.locator('.hs.is-open').count(), 1);

  const q = await page(t, 'off');
  q.unreadable = true;
  q.layers = [{ name: 'Lycanthrope', source: '' }];
  await openStage(q);
  await q.click('[data-hs-states]');
  await q.click('[data-hs-lookfor="0"]');
  assert.equal(await q.locator('.hs.is-lookmode').count(), 0);
  assert.match(await q.textContent('[data-hs-msg]'), /saved looks could not be read/);
});

test('the foe\'s sample art is painted once, however often the scene is redrawn', { skip }, async (t) => {
  const p = await page(t);
  await openStage(p);
  const same = await p.evaluate(() => { const F = window.ChronicleTokenFrames; return F.sample() === F.sample(); });
  assert.equal(same, true, 'the sample art was painted again');
});

test('on a dense screen each frame stays inside its tile, on the Token and Picture tabs', { skip }, async (t) => {
  const p = await page(t, 'off', { width: 1280, height: 860 }, 2);
  await openStage(p);
  for (const tab of ['token', 'portrait']) {
    await p.click(`[data-hs-tab="${tab}"]`);
    await p.waitForSelector('[data-hs-tiles] .hs-tile canvas');
    const fit = await p.evaluate(() => [...document.querySelectorAll('[data-hs-tiles] .hs-tile')].every((b) => {
      const c = b.querySelector('canvas').getBoundingClientRect(), r = b.getBoundingClientRect();
      return c.left >= r.left && c.right <= r.right && c.width < c.height * 1.01;
    }));
    assert.equal(fit, true, `a frame spills over its tile on the ${tab} tab`);
  }
});
