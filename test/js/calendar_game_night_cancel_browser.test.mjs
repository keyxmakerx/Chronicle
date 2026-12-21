// calendar_game_night_cancel_browser.test.mjs — cancelling a game night from
// the calendar on a phone: the shade behind the calendar's sheets goes away
// once the last sheet has gone, and a night still to come never asks for a
// recap on the page the cancel starts from.
//
// Runs calendar_view.js and calendar_game_night.js in a real Chromium
// against a stubbed server. Needs playwright-core and a Chromium (see
// _browser_env.mjs); skips locally, and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const DAYS = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
const CAL = {
  id: 'k1', campaign_id: 'c1', mode: 'reallife', name: 'Game nights', tracks_real_time: true,
  current_year: 2026, current_month: 10, current_day: 25, hours_per_day: 24, minutes_per_hour: 60, seconds_per_minute: 60,
  months: ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
    .map((name, i) => ({ name, days: DAYS[i], leap_year_days: i === 1 ? 1 : 0 })),
  weekdays: ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'].map((name) => ({ name })),
  moons: [], seasons: [], eras: [],
};
const NIGHT = {
  sessionId: 's1', name: 'The Ashen Road', summary: '', date: '2026-10-29', time: '19:00', tz: 'America/Chicago', recurring: false,
  organizerId: 'u1', organizerName: 'Ana', past: false, tally: { going: 0, maybe: 0, cant: 0, noAnswer: 1 }, roster: [],
  mine: { userId: 'u1', name: 'Ana', answer: '' }, canExclude: true,
};

const attr = (v) => JSON.stringify(v).replace(/&/g, '&amp;').replace(/'/g, '&#39;');
const html = `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/calendar-view.css"></head><body>
<div class="cal5-page" style="margin:0 auto;padding:24px 16px">
<div class="cal-v5" data-widget="calendar_view" data-campaign-id="c1" data-calendar-id="k1" data-can-edit="true" data-can-author-dm-only="true"
  data-role="3" data-user-id="u1" data-game-nights="true" data-api-base="/campaigns/c1/calendars/k1">
<div id="calendar-config" class="hidden" data-calendar='${attr(CAL)}' data-events="[]" data-zone="America/Chicago"></div>
</div></div>
<script>window.htmx = { on: function () {}, process: function () {}, onLoad: function () {}, config: {} };</script>
<script src="/static/js/motion_rest.js"></script>
<script src="/static/js/boot.js"></script>
<script src="/static/js/widgets/calendar_era_blend.js"></script>
<script src="/static/js/widgets/calendar_game_night.js"></script>
<script src="/static/js/widgets/calendar_view.js"></script>
</body></html>`;

async function page(t, width, nights = [NIGHT], nightPage = null) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width, height: 800 } });
  await p.clock.install({ time: new Date('2026-10-25T12:00:00-05:00') });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  const state = { nights, deleted: [] };
  await p.route('**/*', async (route) => {
    const u = new URL(route.request().url()), m = route.request().method();
    if (u.pathname === '/') return route.fulfill({ contentType: 'text/html', body: html });
    if (u.pathname.startsWith('/static/')) {
      const file = join(root, u.pathname);
      if (!existsSync(file)) return route.fulfill({ status: 404, body: '' });
      return route.fulfill({ contentType: u.pathname.endsWith('.css') ? 'text/css' : 'application/javascript', body: readFileSync(file) });
    }
    if (u.pathname === '/campaigns/c1/sessions/s1' && m === 'DELETE') {
      state.deleted.push('s1');
      state.nights = [];
      return route.fulfill({ status: 204, body: '' });
    }
    let body = [];
    if (u.pathname === '/campaigns/c1/sessions/s1/page') body = { recap: '', recapHtml: '', links: [], ...(nightPage || {}) };
    else if (u.pathname === '/campaigns/c1/sessions/nights') {
      const from = u.searchParams.get('from'), to = u.searchParams.get('to');
      body = state.nights.filter((n) => n.date >= from && n.date <= to);
    } else if (u.pathname.endsWith('/events')) body = { data: [], total: 0 };
    return route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
  });
  await p.clock.setFixedTime(new Date('2026-10-25T15:00:00Z'));
  await p.goto('http://chronicle.test/');
  await p.waitForSelector('.day[data-key="' + nights[0].date.replace(/-/g, '_') + '"] .gndie', { state: 'attached' });
  return { p, state };
}

const shaded = (p) => p.$eval('#cal5-scrim', (s) => s.classList.contains('on') && getComputedStyle(s).pointerEvents !== 'none');

// The night's own page, grown out of its day's card.
async function openNight(p, date = '2026-10-29') {
  await p.click('.day[data-key="' + date.replace(/-/g, '_') + '"]');
  await p.waitForSelector('#cal5-wing .evd[data-ev^="gn:s1"]');
  await p.click('#cal5-wing .evd[data-ev^="gn:s1"] .qt0');
  await p.waitForSelector('#cal5-evp.open [data-gn-edit]');
  assert.equal(await shaded(p), true, 'the shade is up behind the night');
}

test('on a phone, cancelling a game night from its editor takes the shade away', { skip }, async (t) => {
  const { p, state } = await page(t, 390);
  await openNight(p);
  await p.click('#cal5-evp [data-gn-edit]');
  await p.waitForSelector('.drawer.gnd.open [data-gn-del]');
  await p.click('.drawer.gnd.open [data-gn-del]');
  await p.waitForFunction(() => !document.querySelector('.drawer.gnd.open'));
  assert.deepEqual(state.deleted, ['s1']);
  await p.waitForFunction(() => !document.querySelector('#cal5-scrim.on'), null, { timeout: 2000 }).catch(() => {});
  assert.equal(await shaded(p), false, 'nothing shades the calendar once the night is cancelled');
  // The calendar takes a press again: the day opens its card.
  await p.click('.day[data-key="2026_10_28"]');
  await p.waitForSelector('#cal5-wing');
});

test('on a phone, closing the editor without a change takes the shade away', { skip }, async (t) => {
  const { p } = await page(t, 390);
  await openNight(p);
  await p.click('#cal5-evp [data-gn-edit]');
  await p.waitForSelector('.drawer.gnd.open [data-close]');
  await p.click('.drawer.gnd.open [data-close]');
  await p.waitForFunction(() => !document.querySelector('#cal5-scrim.on'), null, { timeout: 2000 }).catch(() => {});
  assert.equal(await shaded(p), false);
});

test('on a phone, closing every sheet takes the shade away', { skip }, async (t) => {
  const { p } = await page(t, 390);
  await openNight(p);
  // A press on the shade folds everything away, the night's page included.
  await p.click('#cal5-scrim', { position: { x: 20, y: 20 } });
  await p.waitForFunction(() => !document.querySelector('#cal5-evp.open') && !document.querySelector('#cal5-wing.open'));
  await p.waitForFunction(() => !document.querySelector('#cal5-scrim.on'), null, { timeout: 2000 }).catch(() => {});
  assert.equal(await shaded(p), false);
});

test('a night still to come asks for no recap; the day it is played does', { skip }, async (t) => {
  const { p } = await page(t, 390);
  await openNight(p);
  await p.waitForSelector('#cal5-evp .gnlinks');
  assert.equal(await p.$$eval('#cal5-evp .gnrecap', (s) => s.length), 0, 'no Recap section on an upcoming night');
  assert.doesNotMatch(await p.textContent('#cal5-evp'), /Write the recap/);

  const tonight = { ...NIGHT, date: '2026-10-25' };
  const { p: q } = await page(t, 390, [tonight]);
  await openNight(q, '2026-10-25');
  await q.waitForSelector('#cal5-evp .gnrecap [data-gn-recap="edit"]');
  assert.match(await q.textContent('#cal5-evp .gnrecap'), /Write the recap/);
});

test('a recap already written still shows on an upcoming night', { skip }, async (t) => {
  const { p } = await page(t, 390, [NIGHT], { recapHtml: '<p>We met the ferryman.</p>' });
  await openNight(p);
  await p.waitForSelector('#cal5-evp .gnrecap .gnrtext');
  assert.match(await p.textContent('#cal5-evp .gnrecap'), /ferryman/);
});
