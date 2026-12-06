// calendar_moon_reveals_browser.test.mjs — the Director's reveal controls on
// a hidden moon, in a real Chromium: the list in the moon's panel, adding an
// event or days, the line under a revealed day, painting days (drag, keys,
// Done, Escape) and what each one asks the server to do.
//
// Set RV_SHOTS=<dir> to also save light and dark screenshots there.
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const SHOTS = process.env.RV_SHOTS || '';

const w = (y, m, d) => ({ year: y, month: m, day: d });
const mkCal = () => ({
  id: 'k1', campaign_id: 'c1', mode: 'fantasy', name: 'Annals', current_year: 100, current_month: 1, current_day: 8,
  hours_per_day: 24, minutes_per_hour: 60, seconds_per_minute: 60, leap_year_every: 0,
  months: ['Firstfrost', 'Deepwinter', 'Thaw'].map((name, i) => ({ name, days: 24, sort_order: i })),
  weekdays: ['Hea', 'For', 'Vel', 'Way', 'Hal', 'Hus'].map((name, i) => ({ name, sort_order: i })),
  moons: [
    { id: 1, name: 'Umbra', cycle_days: 29, phase_offset: 3, color: '#7c5cd6', hidden_from_players: true,
      reveals: [{ id: 11, kind: 'event', event_id: 'blood' }, { id: 12, kind: 'days', start: w(100, 1, 20), end: w(100, 1, 22) }] },
    { id: 2, name: 'Sanguine', cycle_days: 17, phase_offset: 5, color: '#b3261e' },
    { id: 3, name: 'Pale', cycle_days: 41, phase_offset: 9, color: '#8a8a8a' },
  ],
  seasons: [], eras: [],
});
const ev = (id, name, d, extra) => Object.assign({ id, calendar_id: 'k1', name, year: 100, month: 1, day: d, is_recurring: false, visibility: 'everyone', all_day: true, status: 'planned' }, extra);
const EVENTS = [ev('bloodnight', 'Bloodnight', 1), ev('chapter', 'Chapter 1, the road', 8), ev('blood', 'Umbra turns to blood', 14), ev('journey', 'Journey through the pass', 9, { end_year: 100, end_month: 1, end_day: 10 })];

const attr = (v) => JSON.stringify(v).replace(/&/g, '&amp;').replace(/'/g, '&#39;');
const html = (cal) => `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/calendar-view.css">
<style>html,body{margin:0}</style></head><body>
<main id="main-content" style="padding:16px 20px"><div style="max-width:64rem;margin:0 auto">
<div class="cal-v5" data-widget="calendar_view" data-campaign-id="c1" data-calendar-id="k1" data-can-edit="true" data-can-author-dm-only="true"
  data-role="3" data-user-id="u0" data-api-base="/campaigns/c1/calendars/k1" data-moon-reveals-src="/static/js/widgets/calendar_moon_reveals.js">
<div id="calendar-config" class="hidden" data-calendar='${attr(cal)}' data-events='${attr(EVENTS.filter((e) => e.month === 1))}' data-zone="UTC"></div>
</div></div></main>
<script>window.htmx = { on: function () {}, process: function () {}, onLoad: function () {}, config: {} };</script>
<script src="/static/js/boot.js"></script>
<script src="/static/js/widgets/calendar_era_blend.js"></script>
<script src="/static/js/widgets/calendar_view.js"></script>
<script src="/static/js/widgets/calendar_editor.js"></script>
</body></html>`;

async function open(t, viewport, theme = 'light') {
  const cal = mkCal(), calls = [];
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport, deviceScaleFactor: SHOTS ? 2 : 1 });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message + ' ' + (process.env.RV_STACK ? e.stack : '')));
  t.after(() => assert.deepEqual(errors, []));
  let nextId = 100;
  await p.route('**/*', (route) => {
    const u = new URL(route.request().url()), m = route.request().method();
    if (u.pathname === '/') return route.fulfill({ contentType: 'text/html', body: html(cal) });
    if (u.pathname.startsWith('/static/')) {
      const file = join(root, u.pathname);
      if (!existsSync(file)) return route.fulfill({ status: 404, body: '' });
      return route.fulfill({ contentType: u.pathname.endsWith('.css') ? 'text/css' : 'application/javascript', body: readFileSync(file) });
    }
    const json = (body, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    const rv = u.pathname.match(/\/moons\/1\/reveals(?:\/(\d+))?$/);
    if (rv) {
      const moon = cal.moons[0];
      if (m === 'POST') {
        const body = route.request().postDataJSON();
        calls.push(['POST', body]);
        moon.reveals.push(Object.assign({ id: nextId++ }, body));
      } else if (m === 'DELETE') {
        calls.push(['DELETE', +rv[1]]);
        moon.reveals = moon.reveals.filter((r) => r.id !== +rv[1]);
      }
      return json(moon);
    }
    if (u.pathname.endsWith('/events/index')) return json({ data: EVENTS.map((e) => ({ id: e.id, name: e.name, year: e.year, month: e.month, day: e.day, anchorable: true })) });
    if (u.pathname.endsWith('/events')) return json(EVENTS.filter((e) => e.month === +u.searchParams.get('month')));
    return json([]);
  });
  await p.emulateMedia({ colorScheme: theme });
  await p.goto('http://chronicle.test/');
  await p.evaluate((th) => document.documentElement.setAttribute('data-theme', th), theme);
  await p.waitForSelector('.day[data-key="100_1_14"]');
  await p.click('#cal5-edittab');
  await p.waitForFunction(() => window.Chronicle && Chronicle.calendarMoonReveals);
  return { p, calls, cal };
}
const settle = (p) => p.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'));
async function openMoon(p) {
  await p.click('#cal5-moonbtn');
  await p.waitForSelector('#cal5-mv.open .mvrv .rvrow');
  await settle(p);
}
const shot = async (p, name) => { if (!SHOTS) return; mkdirSync(SHOTS, { recursive: true }); await p.screenshot({ path: join(SHOTS, name + '.png') }); };
const lines = (p) => p.$$eval('.day[data-key] .rvline', (ns) => ns.map((n) => n.closest('.day').dataset.key));

for (const theme of ['light', 'dark']) {
  test(`the moon's panel lists its reveals, ${theme}`, { skip }, async (t) => {
    const { p } = await open(t, { width: 1100, height: 760 }, theme);
    await openMoon(p);
    const rows = await p.$$eval('.mvrv .rvrow .rvt', (ns) => ns.map((n) => n.textContent));
    assert.deepEqual(rows, ['During “Umbra turns to blood”Its days, each time it happens', 'Firstfrost 20 to 22, 100Set days']);
    assert.match(await p.textContent('.mvrv'), /Players see Umbra on these days\. They don’t see the event itself\./);
    assert.match(await p.textContent('.mvshow small'), /Hidden, except on the days below\./);
    for (const word of ['+ Days', '+ During an event', 'Paint days']) {
      const b = p.locator('.mvrv .rvadd .qword', { hasText: word });
      assert.equal(await b.count(), 1, word);
      assert.equal(await b.evaluate((n) => getComputedStyle(n).borderTopWidth), '0px', word + ' has no border');
    }
    await shot(p, `panel-${theme}-desktop`);
  });
}

test('a line stands under each revealed day while editing, in the moon\'s colour', { skip }, async (t) => {
  const { p } = await open(t, { width: 1100, height: 760 });
  assert.deepEqual((await lines(p)).sort(), ['100_1_14', '100_1_20', '100_1_21', '100_1_22']);
  assert.equal(await p.$eval('.rvline', (n) => n.style.getPropertyValue('--rvl')), '#7c5cd6');
  await p.click('#cal5-looktab');
  assert.deepEqual(await lines(p), [], 'no lines when looking');
});

test('picking an event adds an event reveal', { skip }, async (t) => {
  const { p, calls } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-open="event"]');
  await p.waitForSelector('.rvev');
  assert.equal(await p.locator('.rvev', { hasText: 'Umbra turns to blood' }).count(), 0, 'an event already revealed is not offered again');
  await p.fill('[data-rv-q]', 'bloodn');
  assert.deepEqual(await p.$$eval('.rvev span', (ns) => ns.map((n) => n.textContent)), ['Bloodnight']);
  await shot(p, 'event-picker-light');
  await p.click('.rvev');
  await p.waitForFunction(() => document.querySelectorAll('.mvrv .rvrow').length === 3);
  assert.deepEqual(calls, [['POST', { kind: 'event', event_id: 'bloodnight' }]]);
  assert.ok((await lines(p)).includes('100_1_1'), 'the event\'s day gets its line');
});

test('days are added as a from-to range, and refused when backwards', { skip }, async (t) => {
  const { p, calls } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-open="days"]');
  await p.selectOption('[data-rv-date="from"] [data-rv-m]', '2');
  assert.equal(await p.inputValue('[data-rv-date="to"] [data-rv-m]'), '2', 'the last day follows the first when it would fall behind');
  await p.selectOption('[data-rv-date="from"] [data-rv-d]', '3');
  await p.selectOption('[data-rv-date="to"] [data-rv-d]', '5');
  await shot(p, 'days-form-light');
  await p.click('.rvform button[type="submit"]');
  await p.waitForFunction(() => document.querySelectorAll('.mvrv .rvrow').length === 3);
  assert.deepEqual(calls, [['POST', { kind: 'days', start: w(100, 2, 3), end: w(100, 2, 5) }]]);
  await p.click('[data-rv-open="days"]');
  await p.selectOption('[data-rv-date="from"] [data-rv-m]', '3');
  await p.selectOption('[data-rv-date="to"] [data-rv-m]', '1');
  await p.click('.rvform button[type="submit"]');
  assert.match(await p.textContent('.rvform .sterr'), /last day comes before/);
  assert.equal(calls.length, 1, 'nothing was sent');
});

test('removing a reveal sends a delete and Undo puts it back', { skip }, async (t) => {
  const { p, calls } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-del="12"]');
  await p.waitForFunction(() => document.querySelectorAll('.mvrv .rvrow').length === 1);
  await p.click('.toast button:not(.tx)');
  await p.waitForFunction(() => document.querySelectorAll('.mvrv .rvrow').length === 2);
  assert.deepEqual(calls, [['DELETE', 12], ['POST', { kind: 'days', start: w(100, 1, 20), end: w(100, 1, 22) }]]);
});

test('a moon that is not hidden shows one hint and no controls', { skip }, async (t) => {
  const { p } = await open(t, { width: 1100, height: 760 });
  await p.click('#cal5-moonbtn');
  await p.waitForSelector('#cal5-mv.open .mvrv');
  await p.click('.msi[data-moon="2"]');
  assert.equal(await p.locator('.mvrv .rvadd').count(), 0);
  assert.match(await p.textContent('.mvrv'), /Reveals only matter while Sanguine is hidden from players\./);
});

test('painting: drag paints, drag from a painted day clears, Done saves the fewest writes', { skip }, async (t) => {
  const { p, calls } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-paint]');
  await p.waitForSelector('.rvbar');
  await p.waitForFunction(() => !document.querySelector('#cal5-mv.open'));
  assert.match(await p.textContent('.rvbar'), /Showing Umbra\s*Click or drag across days to paint where players see it\./);
  const box = async (k) => (await p.locator(`.day[data-key="${k}"]`).boundingBox());
  const drag = async (a, b) => {
    const A = await box(a), B = await box(b);
    await p.mouse.move(A.x + A.width / 2, A.y + A.height / 2);
    await p.mouse.down();
    await p.mouse.move(B.x + B.width / 2, B.y + B.height / 2, { steps: 6 });
    await p.mouse.up();
  };
  await drag('100_1_14', '100_1_16');
  const painted = () => p.$$eval('.day.rvp', (ns) => ns.map((n) => n.dataset.key));
  assert.deepEqual(await painted(), ['100_1_14', '100_1_15', '100_1_16', '100_1_20', '100_1_21', '100_1_22']);
  await drag('100_1_21', '100_1_21');
  assert.ok(!(await painted()).includes('100_1_21'), 'a press on a painted day clears it');
  assert.equal(await p.$eval('.day[data-key="100_1_14"]', (n) => n.getAttribute('aria-pressed')), 'true');
  assert.equal(await p.locator('#cal5-cal .day.pick').count(), 0, 'painting does not choose days');
  await shot(p, 'paint-light-desktop');
  await p.click('[data-rv-done]');
  await p.waitForFunction(() => !document.querySelector('.rvbar'));
  await p.waitForFunction(() => document.querySelector('.toast.on span')?.textContent.startsWith('Saved'));
  // Range 20 to 22 loses its middle day, so it is replaced by 20 and 22; 14 to 16 is new.
  assert.deepEqual(calls, [
    ['DELETE', 12],
    ['POST', { kind: 'days', start: w(100, 1, 14), end: w(100, 1, 16) }],
    ['POST', { kind: 'days', start: w(100, 1, 20), end: w(100, 1, 20) }],
    ['POST', { kind: 'days', start: w(100, 1, 22), end: w(100, 1, 22) }],
  ]);
});

test('painting by keyboard: arrows move, Space paints, Escape saves and leaves', { skip }, async (t) => {
  const { p, calls } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-paint]');
  await p.waitForSelector('.rvbar');
  await p.focus('.day[data-key="100_1_5"]');
  await p.keyboard.press('Space');
  await p.keyboard.press('ArrowRight');
  assert.equal(await p.evaluate(() => document.activeElement.dataset.key), '100_1_6');
  await p.keyboard.press('Space');
  assert.deepEqual(await p.$$eval('.day.rvp', (ns) => ns.map((n) => n.dataset.key)).then((k) => k.filter((x) => x < '100_1_9' && x.length === 7)), ['100_1_5', '100_1_6']);
  assert.equal(await p.locator('.day.pick').count(), 0);
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.querySelector('.rvbar'));
  await p.waitForFunction(() => document.querySelector('.toast.on span')?.textContent.startsWith('Saved'));
  assert.deepEqual(calls, [['POST', { kind: 'days', start: w(100, 1, 5), end: w(100, 1, 6) }]]);
});

test('typing in the event search never triggers painting or other shortcuts', { skip }, async (t) => {
  const { p } = await open(t, { width: 1100, height: 760 });
  await openMoon(p);
  await p.click('[data-rv-open="event"]');
  await p.waitForSelector('[data-rv-q]');
  await p.focus('[data-rv-q]');
  await p.keyboard.type('e p ');
  assert.equal(await p.inputValue('[data-rv-q]'), 'e p ');
  assert.equal(await p.locator('.rvbar').count(), 0);
});

for (const theme of ['light', 'dark']) {
  test(`phone: the panel and painting fit, ${theme}`, { skip }, async (t) => {
    const { p } = await open(t, { width: 390, height: 844 }, theme);
    await openMoon(p);
    await p.evaluate(() => { const s = document.querySelector('.mvrv'); s.scrollIntoView({ block: 'start' }); });
    const over = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    assert.ok(over <= 0, `sideways overflow of ${over}px`);
    await shot(p, `panel-${theme}-phone`);
    await p.click('[data-rv-paint]');
    await p.waitForSelector('.rvbar');
    await p.waitForFunction(() => !document.querySelector('#cal5-mv.open') && !document.querySelector('#cal5-scrim.on'));
    await settle(p);
    await p.locator('.day[data-key="100_1_14"]').scrollIntoViewIfNeeded();
    await p.waitForTimeout(400);
    const A = await p.locator('.day[data-key="100_1_14"]').boundingBox();
    await p.mouse.move(A.x + 10, A.y + 10);
    await p.mouse.down();
    const B = await p.locator('.day[data-key="100_1_16"]').boundingBox();
    await p.mouse.move(B.x + 10, B.y + 10, { steps: 4 });
    await p.mouse.up();
    assert.deepEqual(await p.$$eval('.day.rvp', (ns) => ns.map((n) => n.dataset.key)), ['100_1_14', '100_1_15', '100_1_16', '100_1_20', '100_1_21', '100_1_22'], 'the drag painted on a phone too');
    await shot(p, `paint-${theme}-phone`);
  });
}

test('paint mode shots, dark desktop', { skip: skip || !SHOTS }, async (t) => {
  const { p } = await open(t, { width: 1100, height: 760 }, 'dark');
  await openMoon(p);
  await shot(p, 'panel-dark-desktop');
  await p.click('[data-rv-paint]');
  await p.waitForSelector('.rvbar');
  const A = await p.locator('.day[data-key="100_1_14"]').boundingBox(), B = await p.locator('.day[data-key="100_1_16"]').boundingBox();
  await p.mouse.move(A.x + 10, A.y + 10);
  await p.mouse.down();
  await p.mouse.move(B.x + 10, B.y + 10, { steps: 4 });
  await p.mouse.up();
  await p.keyboard.press('ArrowRight');
  await shot(p, 'paint-dark-desktop');
});
