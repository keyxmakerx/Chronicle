// hero_styles_browser.test.mjs — the hero styles in a real Chromium: the
// Hero stage's Effects tab (condition_looks/stage_effects.js with
// stage_styles.js), where a player picks one style every ability follows and
// changes one ability from a fold under its row, and Customize's Tokens and
// effects tab (effect_looks.js), where the Director sets the campaign style
// and which styles and shapes heroes may pick. It pins what is saved, that
// only offered styles and shapes are shown, that a kept pick no longer
// offered is said and kept, the keyboard, and the fold's close paths.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing. HSTY_SHOTS=<dir> also writes
// review screenshots (with static/css/app.css when it has been built).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join, extname } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const SHOTS = process.env.HSTY_SHOTS;
if (SHOTS) mkdirSync(SHOTS, { recursive: true });
const TYPES = { '.js': 'text/javascript', '.css': 'text/css', '.webp': 'image/webp', '.png': 'image/png' };

const ABILITIES = JSON.stringify([{ name: 'Healing Grace' }, { name: 'Blessed Light' }, { name: 'Lightfall' }, { name: 'Ordinary Talk' }]);

const head = (dark) => `<!doctype html><html class="${dark ? 'dark' : ''}"><head><meta charset="utf-8">
<link rel="stylesheet" href="/static/css/app.css">
<style>:root{--dur-standard:200ms;--dur-micro:120ms;--ease-out:ease}body{margin:0;font-family:Inter,system-ui,sans-serif;background:var(--color-bg-primary,#fff);color:var(--color-text-primary,#111)}</style>`;
const chronicle = `<script>
window.puts = []; window.sets = []; window.DRAFT = null; window.widgets = {}; window.said = [];
window.Chronicle = { register: function (n, d) { widgets[n] = d; },
  escapeHtml: function (v) { return String(v == null ? '' : v).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); },
  apiFetch: function (u, o) { return fetch(u, o); },
  customizeDraft: function () { return DRAFT; },
  customizeSet: function (k, v) { sets.push([k, v && JSON.parse(JSON.stringify(v))]); DRAFT = v ? { effectlooks: v } : null; },
  customizeToast: function () {} };
</script>`;

// The stage as hero_stage.js builds it, open and still, with the Effects tab's host.
function stagePage(o) {
  return head(o.dark) + `<link rel="stylesheet" href="/static/css/hero_stage.css"></head><body>${chronicle}
<div class="hs is-open is-still"><div class="hs-p">
<header class="hs-top"><h2 class="hs-title">Sister Vell</h2><p class="hs-msg" role="status"></p><button type="button" class="btn-primary hs-done" disabled>Done</button></header>
<div class="hs-scene" data-hs-scene><span class="hs-tag">How it looks in play</span><div class="hs-floor"></div>
<div class="hs-foe"><canvas width="96" height="96"></canvas></div>${o.token ? '<button type="button" class="hs-token"><canvas width="120" height="120"></canvas></button>' : ''}<div class="hs-card"><div class="hs-who"><b>Sister Vell</b><span>Conduit · Level 1</span></div></div></div>
<div class="hs-tray"><div class="hs-tray-top"><div class="hs-tabs" role="tablist"><button class="hs-tab" role="tab" aria-selected="true">Effects</button></div></div>
<div class="hs-fx" id="fx"></div></div></div></div>
<script type="module">
import { mount } from '/static/js/condition_looks/stage_effects.js';
window.stage = mount(document.getElementById('fx'), { campaignId: 'c1', hero: ${o.hero !== false}, name: 'Sister Vell',
  fields: ${JSON.stringify(o.fields || { abilities_json: ABILITIES })},
  scene: document.querySelector('[data-hs-scene]'), foe: document.querySelector('.hs-foe'),
  save: function (patch) { puts.push(JSON.parse(JSON.stringify(patch))); return Promise.resolve(); },
  say: function (t) { said.push(t); document.querySelector('.hs-msg').textContent = t; } });
</script></body></html>`;
}

function customizePage(o) {
  return head(o.dark) + `<link rel="stylesheet" href="/css/effect_looks.css"></head><body>${chronicle}
<div style="max-width:720px;padding:16px"><div class="efl" data-widget="effect-looks" data-campaign-id="c1" data-current='${JSON.stringify(o.current || {})}'
 data-heroes='${JSON.stringify(o.heroes || [])}' data-preview-src="/static/js/condition_looks/preview.js" data-styles-src="/static/js/condition_looks/hero_styles.js"></div></div>
<script src="/js/effect_looks.js"></script><script>widgets['effect-looks'].init(document.querySelector('.efl'));</script></body></html>`;
}

async function open(t, html, o = {}) {
  const gl = o.gl ? ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] : [];
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox', ...gl] });
  t.after(() => browser.close());
  const pg = await browser.newPage({ viewport: { width: o.width || 680, height: o.height || 900 }, deviceScaleFactor: SHOTS ? 2 : 1, reducedMotion: o.reduced ? 'reduce' : 'no-preference' });
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  t.after(() => assert.deepEqual(errors, []));
  pg.asked = [];
  await pg.route('http://t.test/**', (route) => {
    const u = new URL(route.request().url()), p = u.pathname;
    if (p === '/') return route.fulfill({ contentType: 'text/html', body: html });
    if (p === '/campaigns/c1/effect-looks') { pg.asked.push(u.searchParams.getAll('ability')); return route.fulfill({ contentType: 'application/json', body: JSON.stringify(o.campaign || {}) }); }
    if (p === '/js/effect_looks.js' || p === '/css/effect_looks.css') return route.fulfill({ contentType: TYPES[extname(p)], body: readFileSync(join(root, 'internal/plugins/entities/static', p.slice(1))) });
    const file = join(root, p);
    if (!p.startsWith('/static/') || !existsSync(file)) return route.fulfill({ status: 404, body: '' });
    return route.fulfill({ contentType: TYPES[extname(file)] || 'application/octet-stream', body: readFileSync(file) });
  });
  await pg.goto('http://t.test/');
  return pg;
}
const lastPut = (pg) => pg.evaluate(() => puts.length ? puts[puts.length - 1] : null);
const rows = (pg) => pg.$$eval('.hs-sty-row', (r) => r.map((x) => x.querySelector('.hs-sty-name').textContent + ' | ' + x.querySelector('.hs-sty-look').textContent));

test('the stage: one style for every ability, then change one from its fold', { skip }, async (t) => {
  const pg = await open(t, stagePage({}), { campaign: {} });
  await pg.waitForSelector('.hs-sty-tile');
  assert.deepEqual(await pg.$$eval('.hs-sty-tile', (b) => b.map((x) => x.textContent + (x.getAttribute('aria-checked') === 'true' ? '*' : ''))), ['Ember*', 'Hallowed', 'Grave', 'Wild', 'Void']);
  assert.deepEqual(await rows(pg), ['Healing Grace | Thread · your style', 'Blessed Light | your style', 'Lightfall | your style']);
  assert.deepEqual(pg.asked[0].sort(), ['Blessed Light', 'Healing Grace', 'Lightfall'], 'the campaign is asked about this page’s abilities only');
  assert.equal(await pg.textContent('.hs-fx-cap'), 'Healing Grace: an ally spends a Recovery, in Ember');
  assert.match(await pg.textContent('.hs-sty-note'), /Foundry plays the effect/);

  await pg.click('.hs-sty-tile[data-sty="hallowed"]');
  assert.equal(await pg.textContent('.hs-fx-cap'), 'Healing Grace: an ally spends a Recovery, in Hallowed');
  await pg.waitForFunction(() => puts.length > 0);
  assert.deepEqual(await lastPut(pg), { token_effects: { '*': { style: 'hallowed' } } });
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'stage-style.png') });

  // Change folds open with the shapes and the ability's own style, focus on the chosen shape.
  await pg.click('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-chg');
  await pg.waitForSelector('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-fold:not([hidden])');
  assert.equal(await pg.getAttribute('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-chg', 'aria-expanded'), 'true');
  assert.deepEqual(await pg.$$eval('[data-sty-shape]', (b) => b.map((x) => x.textContent)), ['Thread', 'Hands', 'Pillar']);
  assert.deepEqual(await pg.$$eval('[data-sty-own]', (b) => b.map((x) => x.textContent)), ['Your style', 'Ember', 'Grave', 'Wild', 'Void'], 'the hero’s own style is “Your style”');
  assert.equal(await pg.evaluate(() => document.activeElement.dataset.styShape), 'thread');
  await pg.keyboard.press('ArrowRight');
  assert.equal(await pg.getAttribute('[data-sty-shape="hands"]', 'aria-checked'), 'true');
  await pg.click('[data-sty-own="void"]');
  assert.deepEqual(await rows(pg), ['Healing Grace | Hands · Void, its own', 'Blessed Light | your style', 'Lightfall | your style']);
  assert.equal(await pg.textContent('.hs-fx-cap'), 'Healing Grace: an ally spends a Recovery, in Void');
  await pg.waitForFunction(() => JSON.stringify(puts[puts.length - 1]).includes('void'));
  assert.deepEqual(await lastPut(pg), { token_effects: { '*': { style: 'hallowed' }, 'healing grace': { shape: 'hands', style: 'void' } } });
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'stage-fold.png') });

  // Escape closes it and gives focus back to Change.
  await pg.keyboard.press('Escape');
  await pg.waitForSelector('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-fold', { state: 'hidden' });
  assert.equal(await pg.evaluate(() => document.activeElement.classList.contains('hs-sty-chg')), true);

  // A look with one shape says so; a press outside closes the fold.
  await pg.click('.hs-sty-row[data-sty-ab="blessed light"] .hs-sty-chg');
  assert.equal(await pg.textContent('.hs-sty-row[data-sty-ab="blessed light"] .hs-sty-one'), 'This look has one shape.');
  await pg.click('[data-sty-own="wild"]');
  assert.equal(await pg.textContent('.hs-fx-cap'), 'Blessed Light: an ally gains an edge, in Wild');
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'stage-one-shape.png') });
  await pg.mouse.click(10, 10);
  await pg.waitForSelector('.hs-sty-row[data-sty-ab="blessed light"] .hs-sty-fold', { state: 'hidden' });

  // Your style again gives the ability back to the hero's style.
  await pg.click('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-chg');
  await pg.click('[data-sty-own=""]');
  await pg.click('.hs-sty-row[data-sty-ab="lightfall"] .hs-sty-name');
  assert.equal(await pg.textContent('.hs-fx-cap'), 'Lightfall: Sister Vell steps through light, in Hallowed');
  await pg.waitForFunction(() => !JSON.stringify(puts[puts.length - 1]).includes('void'));
  assert.deepEqual(await lastPut(pg), { token_effects: { '*': { style: 'hallowed' }, 'healing grace': { shape: 'hands' }, 'blessed light': { style: 'wild' } } });
  assert.equal(await pg.evaluate(() => said[said.length - 1]), 'Saved. Foundry shows it after the page syncs.');
});

// A picture of the foe's square and round it, and how far apart two such
// pictures are (the mean change per channel, 0 to 255).
async function foeShot(pg) {
  const box = await pg.locator('.hs-foe').boundingBox();
  return (await pg.screenshot({ clip: { x: box.x - box.width / 2, y: box.y - box.height / 2, width: box.width * 2, height: box.height * 2 } })).toString('base64');
}
function apart(pg, a, b) {
  return pg.evaluate(async ([a, b]) => {
    const px = async (s) => { const img = new Image(); img.src = 'data:image/png;base64,' + s; await img.decode(); const c = document.createElement('canvas'); c.width = img.width; c.height = img.height; const g = c.getContext('2d'); g.drawImage(img, 0, 0); return g.getImageData(0, 0, c.width, c.height).data; };
    const x = await px(a), y = await px(b); let d = 0;
    for (let i = 0; i < x.length; i += 4) d += Math.abs(x[i] - y[i]) + Math.abs(x[i + 1] - y[i + 1]) + Math.abs(x[i + 2] - y[i + 2]);
    return d / (x.length / 4 * 3);
  }, [a, b]);
}

test('the stage plays the ability’s look from the hero to the foe, as Foundry draws it, and plays it again', { skip }, async (t) => {
  const pg = await open(t, stagePage({ token: true, fields: { abilities_json: JSON.stringify([{ name: 'Defend' }, { name: 'Melee Free Strike', keywords: 'Melee, Strike, Weapon' }]) } }), { campaign: {}, gl: true });
  await pg.waitForSelector('.hs-sty-tile');
  await pg.click('.hs-sty-row[data-sty-ab="defend"] .hs-sty-name');
  await pg.waitForSelector('.hs-play');
  assert.equal(await pg.textContent('.hs-sty-note'), 'As Foundry plays it at the table.');
  assert.equal(await pg.$eval('.hs-sty-fx', (e) => e.hidden), true, 'the still swatch is put away');
  assert.equal(await pg.$eval('.hs-foe', (e) => e.classList.contains('is-fx')), false, 'the foe stays in sight under the look');
  // The ward rings the foe about a second in; then it ends and the stage is clear again.
  await pg.waitForTimeout(1100);
  const during = await foeShot(pg);
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'stage-plays.png') });
  await pg.waitForTimeout(2600);
  const after = await foeShot(pg);
  const drawn = await apart(pg, during, after);
  assert.ok(drawn > 4, `the look draws round the foe, then ends (${drawn.toFixed(1)})`);
  await pg.click('.hs-sty-again');
  await pg.waitForTimeout(1100);
  assert.ok(await apart(pg, await foeShot(pg), after) > 4, 'Play it again plays it again');
  // A blade plays too, and the Effects tab left takes the stage's drawing away.
  await pg.click('.hs-sty-row[data-sty-ab="melee free strike"] .hs-sty-name');
  assert.equal(await pg.$$eval('.hs-play', (c) => c.length), 1, 'one drawing at a time');
  await pg.evaluate(() => stage.leave());
  assert.equal(await pg.$$eval('.hs-play', (c) => c.length), 0);
});

test('with motion turned down the stage keeps the still swatch and says Foundry plays it', { skip }, async (t) => {
  const pg = await open(t, stagePage({ token: true, fields: { abilities_json: JSON.stringify([{ name: 'Defend' }]) } }), { campaign: {}, gl: true, reduced: true });
  await pg.waitForSelector('.hs-sty-tile');
  await pg.click('.hs-sty-row[data-sty-ab="defend"] .hs-sty-name');
  await pg.waitForSelector('.hs-sty-fx:not([hidden]) .hsw');
  assert.match(await pg.textContent('.hs-sty-note'), /Foundry plays the effect at the table/);
  assert.equal(await pg.$$eval('.hs-play', (c) => c.length), 0);
  assert.equal(await pg.$eval('.hs-sty-again', (e) => e.hidden), true);
});

test('the stage shows only what is offered, and says a kept pick is set aside', { skip }, async (t) => {
  const campaign = { defaults: { style: 'grave' }, offered: { style: ['ember', 'hallowed'], shape: ['hands', 'pillar'] } };
  const fields = { abilities_json: ABILITIES, token_effects: { '*': { style: 'void' }, 'healing grace': { shape: 'thread' } } };
  const pg = await open(t, stagePage({ fields }), { campaign, width: 390, height: 844 });
  await pg.waitForSelector('.hs-sty-tile');
  assert.deepEqual(await pg.$$eval('.hs-sty-tile', (b) => b.map((x) => x.textContent + (x.getAttribute('aria-checked') === 'true' ? '*' : ''))), ['Ember', 'Hallowed', 'Grave*']);
  assert.match(await pg.textContent('.hs-sty-kept'), /You picked Void, which your Director does not offer now, so your effects play in Grave\./);
  assert.deepEqual(await rows(pg), ['Healing Grace | Hands · your style', 'Blessed Light | your style', 'Lightfall | your style']);
  await pg.click('.hs-sty-row[data-sty-ab="healing grace"] .hs-sty-chg');
  assert.deepEqual(await pg.$$eval('[data-sty-shape]', (b) => b.map((x) => x.textContent)), ['Hands', 'Pillar']);
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'stage-phone.png'), fullPage: true });
  // Picking an offered style replaces the kept one; the kept shape stays.
  await pg.click('.hs-sty-tile[data-sty="hallowed"]');
  assert.equal(await pg.$eval('.hs-fx', (h) => !!h.querySelector('.hs-sty-kept')), false);
  await pg.waitForFunction(() => puts.length > 0);
  assert.deepEqual(await lastPut(pg), { token_effects: { '*': { style: 'hallowed' }, 'healing grace': { shape: 'thread' } } });
  // Picking the campaign style, which is not on offer, needs no pick at all.
  await pg.click('.hs-sty-tile[data-sty="grave"]');
  await pg.waitForFunction(() => !JSON.stringify(puts[puts.length - 1]).includes('hallowed'));
  assert.deepEqual(await lastPut(pg), { token_effects: { 'healing grace': { shape: 'thread' } } });
});

test('a creature’s stage has no hero style', { skip }, async (t) => {
  const pg = await open(t, stagePage({ hero: false }), { campaign: {} });
  await pg.waitForSelector('.hs-fx-empty');
  assert.equal(await pg.$eval('.hs-fx', (h) => !!h.querySelector('.hs-sty')), false);
});

test('Customize: the campaign style, the styles and shapes heroes may pick, and who uses what', { skip }, async (t) => {
  const heroes = [{ name: 'Brother Ansel', class: 'Censor', style: 'void' }, { name: 'Kesh', class: 'Fury' }, { name: 'Sister Vell', class: 'Conduit', style: 'hallowed' }];
  const pg = await open(t, customizePage({ heroes }), { width: 680 });
  await pg.waitForSelector('[data-efl-camp]');
  assert.equal(await pg.getAttribute('[data-efl-camp="ember"]', 'aria-checked'), 'true');
  assert.deepEqual(await pg.$$eval('[data-efl-styoffer]', (b) => b.map((x) => x.getAttribute('aria-pressed'))), ['true', 'true', 'true', 'true', 'true']);
  assert.deepEqual(await pg.$$eval('.efl-shape-row', (r) => r.map((x) => x.textContent)), ['MendingThreadHandsPillar', 'WardIron ringRune shellBone cage', 'JudgmentSigilBrandChain', 'BladeClean arcDouble cutHeavy cleave']);
  assert.equal(await pg.$eval('.efl', (h) => !!h.querySelector('.efl-warn')), false);

  await pg.click('[data-efl-camp="grave"]');
  let [, v] = await pg.evaluate(() => sets[sets.length - 1]);
  assert.deepEqual(v.defaults, { style: 'grave' });
  assert.equal(await pg.evaluate(() => document.activeElement.getAttribute('data-efl-camp')), 'grave');
  await pg.keyboard.press('ArrowLeft');
  [, v] = await pg.evaluate(() => sets[sets.length - 1]);
  assert.deepEqual(v.defaults, { style: 'hallowed' });

  await pg.click('[data-efl-styoffer="void"]');
  [, v] = await pg.evaluate(() => sets[sets.length - 1]);
  assert.deepEqual(v.offered, { style: ['ember', 'hallowed', 'grave', 'wild'] });
  assert.equal(await pg.textContent('.efl-warn'), 'Brother Ansel uses Void. Their effects play in Hallowed until you offer it again; their pick is kept.');

  await pg.click('[data-efl-shapeoffer="pillar"]');
  [, v] = await pg.evaluate(() => sets[sets.length - 1]);
  assert.equal(v.offered.shape.length, 11);
  assert.ok(!v.offered.shape.includes('pillar'));

  await pg.click('[data-efl-who]');
  await pg.waitForSelector('#efl-who:not([hidden])');
  assert.deepEqual(await pg.$$eval('.efl-who-list li', (l) => l.map((x) => x.textContent)),
    ['Brother AnselCensorVoid is not offered, so Hallowed', 'KeshFuryThe campaign style, Hallowed', 'Sister VellConductHallowed'.replace('Conduct', 'Conduit')]);
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'customize.png'), fullPage: true });
  await pg.focus('[data-efl-whox]');
  await pg.keyboard.press('Escape');
  await pg.waitForSelector('#efl-who', { state: 'hidden' });
  assert.equal(await pg.evaluate(() => document.activeElement.hasAttribute('data-efl-who')), true);

  // Offering every one again is the same as no list.
  await pg.click('[data-efl-styoffer="void"]');
  await pg.click('[data-efl-shapeoffer="pillar"]');
  [, v] = await pg.evaluate(() => sets[sets.length - 1]);
  assert.equal(v.offered, undefined);
});

test('Customize on a phone, in dark', { skip }, async (t) => {
  const pg = await open(t, customizePage({ dark: true, current: { offered: { style: ['ember', 'hallowed'] } }, heroes: [{ name: 'Brother Ansel', class: 'Censor', style: 'void' }] }), { width: 390, height: 844 });
  await pg.waitForSelector('[data-efl-camp]');
  assert.match(await pg.textContent('.efl-warn'), /Brother Ansel uses Void/);
  const over = await pg.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  assert.equal(over, false, 'nothing runs off the side');
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'customize-phone-dark.png'), fullPage: true });
});
