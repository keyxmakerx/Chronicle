// table_sum_browser.test.mjs — the sum beside landed power roll dice, against the
// real table.js, table_dice.js and power_roll.js in a real Chromium. The
// bonuses come in one at a time, the total counts up, the tier bar lights the
// tier hit, and the island follows. It is decoration (aria-hidden, no pointer
// events) that leaves by itself; each person can turn it off in My dice; Off
// motion, hidden rolls and the Dice tray card's own rolls show none.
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
const js = (f) => readFileSync(join(root, 'internal/plugins/rolls/static/js', f));
const files = {
  '/power_roll.js': ['text/javascript', js('power_roll.js')],
  '/table_dice.js': ['text/javascript', js('table_dice.js')],
  '/table.js': ['text/javascript', js('table.js')],
  '/table.css': ['text/css', readFileSync(join(root, 'internal/plugins/rolls/static/css/table.css'))],
};

const POWER = {
  declared: true, dice: '2d10', edge: 2, bane: -2, tiers: [11, 16], hero: 'Tyne', heroId: 'hero-1',
  characteristics: [{ key: 'might', label: 'Might', value: 2 }, { key: 'agility', label: 'Agility', value: 1 }],
};

const page = `<!doctype html><html><head><meta charset="utf-8"></head><body>
<header style="position:relative;height:56px;display:flex;justify-content:flex-end;align-items:center"><div class="tt-host" data-widget="table" data-campaign-id="c1" data-user-id="u1" data-css="/table.css"><button type="button" class="tt-tab" data-tt-tab aria-expanded="false">Table<span data-tt-count hidden></span></button></div></header>
<main id="main">page</main>
<script>window.Chronicle = {
  escapeHtml: (v) => String(v).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';'), motionMs: (n, f) => f,
  apiFetch: (url) => {
    const reply = (body, ok = true) => Promise.resolve({ ok, status: ok ? 200 : 404, json: () => Promise.resolve(body) });
    if (/\\/rolls\\/power/.test(url)) return reply(${JSON.stringify(POWER)});
    if (/\\/rolls\\/settings/.test(url)) return reply({ look: 'quick' });
    if (/\\/rolls\\/my-dice/.test(url)) return reply(null, false);
    if (/\\/rolls/.test(url)) return reply({ rolls: [], more: false });
    return reply(null, false);
  },
  register: (n, d) => document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)),
};</script><script src="/power_roll.js"></script><script src="/table_dice.js"></script><script src="/table.js"></script></body></html>`;

async function open(t, motion) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
  await pg.route('http://t.test/**', (route) => {
    const f = files[new URL(route.request().url()).pathname];
    if (f) return route.fulfill({ contentType: f[0], body: f[1] });
    return route.fulfill({ contentType: 'text/html', body: page });
  });
  const errors = [];
  pg.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, [], 'no script errors'));
  await pg.goto('http://t.test/');
  if (motion) await pg.evaluate((m) => document.documentElement.setAttribute('data-motion', m), motion);
  await pg.waitForFunction(() => { const t = document.querySelector('.tt-host')._table; return t && t.power; });
  return pg;
}

// Tyne rolls Might with an edge: 8 and 4, a bonus of +4, 16, one short of tier 3.
const ROLL = {
  id: 'r1', origin: 'chronicle', rollerId: 'u2', rollerName: 'Tyne', label: 'Might, edge', formula: '2d10+4',
  dice: [{ sides: 10, value: 8 }, { sides: 10, value: 4 }], modifier: 4, total: 16, mode: 'public', createdAt: new Date().toISOString(),
};
const land = (pg, r) => pg.evaluate((x) => document.querySelector('.tt-host')._table.receive(x, true), r);

test('the bonuses come in one at a time, the total counts up and the tier lights', { skip }, async (t) => {
  const pg = await open(t);
  // Every chip, in the order the reveal shows them.
  await pg.evaluate(() => {
    window.CHIPS = [];
    new MutationObserver(() => document.querySelectorAll('.tt-rv-chip').forEach((c) => { if (window.CHIPS.indexOf(c.textContent) < 0) window.CHIPS.push(c.textContent); }))
      .observe(document.body, { childList: true, subtree: true });
  });
  await land(pg, ROLL);
  await pg.waitForSelector('.tt-rv');
  const rv = await pg.$eval('.tt-rv', (el) => ({ hidden: el.getAttribute('aria-hidden'), pe: getComputedStyle(el).pointerEvents, tot: el.querySelector('.tt-rv-tot').textContent }));
  assert.equal(rv.hidden, 'true', 'decoration: the live region says the result');
  assert.equal(rv.pe, 'none', 'never in the way of a click');
  assert.equal(rv.tot, '12', 'the dice alone first');
  assert.equal(await pg.evaluate(() => document.activeElement === document.body), true, 'takes no focus');
  assert.match(await pg.textContent('#tt-live'), /Tyne, Might, edge: Tier 2 · 16/, 'the result is said at once');
  assert.equal(await pg.$('.tt-island'), null, 'the island waits for the sum');
  await pg.waitForSelector('.tt-rv.tt-notes');
  assert.deepEqual(await pg.evaluate(() => window.CHIPS), ['+2 Might', '+2 edge']);
  const end = await pg.$eval('.tt-rv', (el) => ({
    tot: el.querySelector('.tt-rv-tot').textContent,
    sum: el.querySelector('.tt-rv-sum').textContent,
    bands: [...el.querySelectorAll('.tt-rv-band')].map((b) => b.textContent),
    lit: [...el.querySelectorAll('.tt-rv-band.tt-on')].map((b) => b.dataset.tier),
    notes: [...el.querySelectorAll('.tt-rv-note')].map((n) => n.textContent),
  }));
  assert.equal(end.tot, '16');
  assert.equal(end.sum, '8 + 4 + 2 Might + 2 edge');
  assert.deepEqual(end.bands, ['Tier 1 · 11 or less', 'Tier 2 · 12–16', 'Tier 3 · 17+']);
  assert.deepEqual(end.lit, ['2']);
  assert.deepEqual(end.notes, ['1 short of tier 3']);
  // The island follows the sum, then the sum leaves by itself.
  await pg.waitForSelector('.tt-island', { state: 'attached' });
  await pg.waitForFunction(() => !document.querySelector('.tt-rv'), null, { timeout: 6000 });
  // The details name the characteristic and the edge apart.
  await pg.click('.tt-island');
  await pg.waitForSelector('#tt-isl-detail .tt-math');
  const math = await pg.$$eval('#tt-isl-detail .tt-math > span', (s) => s.map((x) => x.textContent).join(' '));
  assert.equal(math, '8 + 4 + 2 Might + 2 edge = 16');
});

test('a double edge steps the tier and a natural 19 says it is tier 3', { skip }, async (t) => {
  const pg = await open(t, 'calm');
  await land(pg, { ...ROLL, id: 'r2', label: 'Might, double edge', formula: '2d10+2', modifier: 2, dice: [{ sides: 10, value: 4 }, { sides: 10, value: 5 }], total: 11 });
  await pg.waitForSelector('.tt-rv');
  const calm = await pg.$eval('.tt-rv', (el) => ({
    tot: el.querySelector('.tt-rv-tot').textContent, chips: el.querySelectorAll('.tt-rv-chip').length,
    lit: el.querySelector('.tt-rv-band.tt-on').dataset.tier, notes: [...el.querySelectorAll('.tt-rv-note')].map((n) => n.textContent),
  }));
  assert.equal(calm.tot, '11', 'Calm shows the end at once');
  assert.equal(calm.chips, 0, 'nothing slides under Calm');
  assert.equal(calm.lit, '2', '11 is tier 1, up a tier');
  assert.deepEqual(calm.notes, ['Double edge: up a tier', '1 short of tier 3']);
  await land(pg, { ...ROLL, id: 'r3', label: 'Agility', formula: '2d10+1', modifier: 1, dice: [{ sides: 10, value: 9, crit: 'succ' }, { sides: 10, value: 10, crit: 'succ' }], total: 20 });
  await pg.waitForFunction(() => document.querySelector('.tt-rv .tt-rv-tot').textContent === '20');
  assert.deepEqual(await pg.$$eval('.tt-rv-note', (n) => n.map((x) => x.textContent)), ['Natural 19: always tier 3']);
  assert.equal(await pg.$$eval('.tt-rv', (n) => n.length), 1, 'one sum at a time');
});

test('turned off in My dice, nothing new appears; the island still does', { skip }, async (t) => {
  const pg = await open(t);
  await pg.click('[data-tt-tab]');
  await pg.click('[data-tt-sums="off"]');
  assert.equal(await pg.evaluate(() => localStorage.getItem('chronicle.table.sum.c1.u1')), 'off');
  assert.equal(await pg.getAttribute('[data-tt-sums="off"]', 'aria-pressed'), 'true');
  await pg.click('[data-tt-tab]');
  await land(pg, ROLL);
  await pg.waitForSelector('.tt-island', { state: 'attached' });
  assert.equal(await pg.$('.tt-rv'), null);
  // Remembered for the next page.
  await pg.reload();
  await pg.waitForFunction(() => { const t = document.querySelector('.tt-host')._table; return t && t.power; });
  await land(pg, ROLL);
  await pg.waitForSelector('.tt-island', { state: 'attached' });
  assert.equal(await pg.$('.tt-rv'), null);
});

test('no sum at Off motion, for a hidden roll, a plain die or the Dice tray card\'s own roll', { skip }, async (t) => {
  const pg = await open(t);
  await land(pg, { ...ROLL, id: 'h1', hidden: true, dice: [], total: null, modifier: null });
  await land(pg, { ...ROLL, id: 'd1', label: '', formula: '1d6', dice: [{ sides: 6, value: 3 }], modifier: 0, total: 3 });
  await pg.evaluate(() => { window.Chronicle.diceTray = { owns: (r) => r.id === 'own' }; });
  await land(pg, { ...ROLL, id: 'own' });
  await pg.waitForTimeout(700);
  assert.equal(await pg.$('.tt-rv'), null);
  await pg.evaluate(() => document.documentElement.setAttribute('data-motion', 'off'));
  await land(pg, { ...ROLL, id: 'off' });
  await pg.waitForSelector('.tt-island', { state: 'attached' });
  assert.equal(await pg.$('.tt-rv'), null);
});

test('a plain power roll shows its bonus as one chip', { skip }, async (t) => {
  const pg = await open(t, 'calm');
  await land(pg, { ...ROLL, id: 'p1', label: 'Power roll', formula: '2d10+3', modifier: 3, total: 15 });
  await pg.waitForSelector('.tt-rv');
  assert.equal(await pg.textContent('.tt-rv-sum'), '8 + 4 + 3');
});
