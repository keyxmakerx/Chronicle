// effect_looks_browser.test.mjs — the try-it bench on Customize's Tokens and
// effects tab (effect_looks.js), in a real Chromium against a stubbed monster
// book. It pins the four kinds and their counts (sorted from keywords as the
// Foundry module sorts them), that flipping looks only tries them, the exact
// draft that Keep, Back and Set one apart write, the keyboard, and that a
// campaign with no monster book still works, without counts.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing. EFL_SHOTS=<dir> also writes the
// review screenshots.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const SHOTS = process.env.EFL_SHOTS;
if (SHOTS) mkdirSync(SHOTS, { recursive: true });

const ab = (name, keywords, text) => ({ name, keywords, effect: text });
// Two creatures; Snare Net appears twice and counts once.
const BOOK = [
  { name: 'Hunter', properties: { abilities_json: JSON.stringify([
    ab('Snare Net', ['Ranged', 'Strike', 'Weapon'], 'The target is restrained (save ends).'),
    ab('Iron Grip', ['Melee', 'Strike', 'Weapon'], 'Restrained and slowed.'),
    ab('Binding Hex', ['Magic', 'Ranged', 'Weapon'], 'The target is restrained.'),
    ab('Mind Lock', ['Psionic', 'Magic'], 'The target is restrained.'),
  ]) } },
  { name: 'Trapper', properties: { abilities_json: JSON.stringify([ab('Snare Net', ['Weapon'], 'restrained')]),
    villain_actions_json: JSON.stringify([ab('Pit Trap', ['Area'], 'Each enemy is restrained.')]) } },
];

function page() {
  return `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/css/effect_looks.css">
<style>body{font-family:sans-serif;margin:16px;--color-accent:#5b5bd6}.btn-primary{background:#5b5bd6;color:#fff;border:0;border-radius:8px;padding:6px 12px}</style></head><body>
<div class="efl" data-widget="effect-looks" data-campaign-id="c1" data-current='{}' data-preview-src="/static/js/condition_looks/preview.js"></div>
<script>
window.sets = []; window.toasts = []; window.DRAFT = null; window.widgets = {};
window.Chronicle = { register: function (n, d) { widgets[n] = d; },
  escapeHtml: function (v) { return String(v == null ? '' : v).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); },
  customizeDraft: function () { return DRAFT; },
  customizeSet: function (k, v) { sets.push([k, v && JSON.parse(JSON.stringify(v))]); DRAFT = v ? { effectlooks: v } : null; },
  customizeToast: function (t) { toasts.push(t); } };
</script><script src="/js/effect_looks.js"></script>
<script>widgets['effect-looks'].init(document.querySelector('.efl'));</script></body></html>`;
}

async function open(t, o = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const ctx = await browser.newContext({ viewport: { width: o.width || 1100, height: 900 }, deviceScaleFactor: SHOTS ? 2 : 1 });
  const pg = await ctx.newPage();
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (p === '/') return route.fulfill({ contentType: 'text/html', body: page() });
    if (p.startsWith('/static/')) return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, p.slice(1))) });
    if (p === '/js/effect_looks.js' || p === '/css/effect_looks.css') return route.fulfill({ contentType: p.endsWith('.js') ? 'text/javascript' : 'text/css', body: readFileSync(join(root, 'internal/plugins/entities/static', p.slice(1))) });
    if (p === '/campaigns/c1/systems/drawsteel/data/monsters.json') return o.noBook ? route.fulfill({ status: 404, body: 'no' }) : route.fulfill({ contentType: 'application/json', body: JSON.stringify(BOOK) });
    return route.fulfill({ status: 404, body: 'no' });
  });
  await pg.goto('http://t.test/');
  await pg.waitForSelector('.efl-bench');
  return { pg, errors };
}

const kinds = (pg) => pg.$$eval('.efl-bench-kind', (els) => els.map((e) => e.textContent.trim()));
const last = (pg) => pg.evaluate(() => sets.length ? sets[sets.length - 1] : null);

test('the bench sorts the book by kind and keeps a look for a whole kind', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await pg.waitForSelector('.efl-bn');
  // Snare Net twice is one; Binding Hex is magic though it is a weapon too.
  assert.deepEqual(await kinds(pg), ['Weapons2', 'Spells1', 'Mind powers1', 'Everything else1']);
  const say = await pg.textContent('.efl-bench-say p');
  assert.match(say, /Weapons in the monster book restrain 2 ways, from Snare Net to Iron Grip\./);
  assert.match(say, /show the condition’s look, Iron manacles/);

  // Flipping only tries the look.
  await pg.click('[data-efl-benchlook="net"]');
  assert.equal(await pg.getAttribute('[data-efl-benchlook="net"]', 'aria-checked'), 'true');
  assert.equal(await last(pg), null);
  await pg.keyboard.press('ArrowRight');
  assert.equal(await pg.getAttribute('[data-efl-benchlook="lines"]', 'aria-checked'), 'true');
  assert.equal(await pg.evaluate(() => document.activeElement.getAttribute('data-efl-benchlook')), 'lines');

  await pg.click('[data-efl-keep]');
  let [key, v] = await last(pg);
  assert.equal(key, 'effectlooks');
  assert.deepEqual(v.kinds, { weapon: { restrained: 'lines' } });
  assert.match(await pg.textContent('.efl-bench-say p'), /All of them: Plain lines\./);
  assert.match(await pg.textContent('#efl-bk-weapon'), /Plain lines/);
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'bench-kept.png'), fullPage: false });

  // Another kind by keyboard; its look starts from the condition's.
  await pg.focus('.efl-bench-kinds');
  await pg.keyboard.press('ArrowDown');
  assert.equal(await pg.getAttribute('#efl-bk-magic', 'aria-selected'), 'true');
  assert.match(await pg.textContent('.efl-bench-say p'), /Spells in the monster book restrain 1 way: Binding Hex\./);

  // Set one apart: the ability gets the look being tried.
  await pg.click('[data-efl-benchlook="stone"]');
  await pg.click('[data-efl-apart]');
  assert.equal(await pg.evaluate(() => document.activeElement.hasAttribute('data-efl-apartname')), true);
  assert.equal(await pg.$$eval('#efl-apart-names option', (o) => o.map((x) => x.value).join()), 'Binding Hex');
  await pg.keyboard.type('Binding  Hex');
  await pg.keyboard.press('Enter');
  [, v] = await last(pg);
  assert.deepEqual(v.abilities, { 'binding hex': { restrained: 'stone' } });
  assert.deepEqual(v.kinds, { weapon: { restrained: 'lines' } });
  assert.match(await pg.evaluate(() => toasts.join('|')), /binding hex keeps Stone shackles/);

  // The same ability's move on the board: its own words until one is chosen.
  assert.equal(await pg.inputValue('[data-efl-move="binding hex"]'), '');
  await pg.selectOption('[data-efl-move="binding hex"]', 'roar');
  [, v] = await last(pg);
  assert.deepEqual(v.abilities, { 'binding hex': { restrained: 'stone', move: 'roar' } });
  assert.equal(await pg.inputValue('[data-efl-move="binding hex"]'), 'roar');
  if (SHOTS) await pg.locator('.efl-abs').screenshot({ path: join(SHOTS, 'move.png') });
  await pg.selectOption('[data-efl-move="binding hex"]', '');
  [, v] = await last(pg);
  assert.deepEqual(v.abilities, { 'binding hex': { restrained: 'stone' } });

  // Back to the condition's look on weapons clears the kinds.
  await pg.click('#efl-bk-weapon');
  await pg.click('[data-efl-unkeep]');
  [, v] = await last(pg);
  assert.equal(v.kinds, undefined);

  // Another condition: only those with a choice are offered.
  assert.deepEqual(await pg.$$eval('[data-efl-benchk]', (b) => b.map((x) => x.textContent)), ['Dazed', 'Restrained', 'Slowed']);
  await pg.click('[data-efl-benchk="slowed"]');
  assert.match(await pg.textContent('.efl-bench-say p'), /Weapons in the monster book slow 1 way: Iron Grip\./);
  assert.deepEqual(errors, []);
});

test('with no monster book the bench works without counts', { skip }, async (t) => {
  const { pg, errors } = await open(t, { noBook: true, width: 420 });
  await pg.waitForTimeout(300);
  assert.deepEqual(await kinds(pg), ['Weapons', 'Spells', 'Mind powers', 'Everything else']);
  assert.equal(await pg.textContent('.efl-bench-say p'), 'Weapons. They show the condition’s look, Iron manacles.');
  await pg.click('[data-efl-keep]');
  const [, v] = await last(pg);
  assert.deepEqual(v.kinds, { weapon: { restrained: 'manacles' } });
  if (SHOTS) await pg.screenshot({ path: join(SHOTS, 'bench-phone.png'), fullPage: true });
  assert.deepEqual(errors, []);
});
