// memory_calendar_player.spec.mjs: a player who stays on the calendar does not
// make it grow.
//
// memory_left_pages walks an owner leaving the calendar and coming back. This
// walks the other way a calendar is used at the table: a player keeps it open
// and pages through it. The calendar is shaped like a long-running campaign's:
// fifteen months, two moons, three eras with the era colours on, so the moon
// corners, the era field and its painter are all drawn.
//
// The player steps a month at a time, opens a day, the sky and the moons, and
// moves the pointer (which wakes the era painter), sixty rounds in all; then
// the page sits still for thirty seconds. After a forced garbage collection,
// Chrome's live elements, event listeners and JS heap are read after rounds
// 20, 40 and 60 and after the wait. What fails is growth from the first
// reading to the last, so caches that fill once and then stop do not count.
//
// RUN: tools/live-checks.sh test/live/memory_calendar_player.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, addMember, done, BASE } from './_live.mjs';

after(done);

// Allowed growth from the first reading to the last (about forty rounds and
// the wait): a few stray elements and listeners, and string or cache churn.
const NODES = 200;
const LISTENERS = 20;
const HEAP_MB = 1.5;

const MONTHS = ['Greenfirst', 'Bloomtide', 'Saltwind', 'Sunclimb', 'Highsun', 'Marrowfall', 'Reaping', 'Mourntide',
  'Lastleaf', 'Firstfrost', 'Wolfsmonth', 'Ironcold', 'Pallor', 'Strangetide', 'Quickening'];

function calendarFile() {
  const seasons = [['Sprouting', 1, 3], ['Crown', 4, 6], ['Goldfall', 7, 9], ['Stillfrost', 10, 12], ['Greylight', 13, 15]];
  return JSON.stringify({
    format: 'chronicle-calendar-v1', version: 2,
    calendar: {
      name: 'Long campaign', mode: 'fantasy', epoch_name: 'AS',
      current_year: 100, current_month: 10, current_day: 8, current_hour: 0, current_minute: 0,
      hours_per_day: 24, minutes_per_hour: 60, seconds_per_minute: 60, leap_year_every: 0, leap_year_offset: 0,
      tracks_real_time: false, forecasts_enabled: false, month_starts_new_week: false,
      era_look: { colors_on: true, feel: 'subtle', intensity: 1, speed: 1 },
      months: MONTHS.map((name, i) => ({ name, days: 24, sort_order: i, is_intercalary: false, leap_year_days: 24 })),
      weekdays: ['Hearthday', 'Forgeday', 'Velthrun', 'Wayday', 'Hallowday', 'Hushday'].map((name, i) => ({ name, sort_order: i, is_rest_day: false })),
      moons: [
        { name: 'Pale', cycle_days: 24, phase_offset: 0, color: '#e5e7eb' },
        { name: 'Red', cycle_days: 24, phase_offset: 12, color: '#b91c1c', strength: 0.8 },
      ],
      seasons: seasons.map(([name, a, b]) => ({ name, start_month: a, start_day: 1, end_month: b, end_day: 24, color: '#88aa66' })),
      eras: [
        { name: 'The Harvest', start_year: -3400, start_month: 1, start_day: 1, end_year: -451, end_month: 15, end_day: 24, color: '#ca8a04' },
        { name: 'The Reign', start_year: -450, start_month: 1, start_day: 1, end_year: 0, end_month: 12, end_day: 24, color: '#7c3aed' },
        { name: 'The Hollow', start_year: 0, start_month: 13, start_day: 1, color: '#0f766e' },
      ],
    },
  });
}

async function reading(cdp) {
  await cdp.send('HeapProfiler.collectGarbage');
  await cdp.send('HeapProfiler.collectGarbage');
  const { metrics } = await cdp.send('Performance.getMetrics');
  const m = (name) => metrics.find((x) => x.name === name).value;
  return { nodes: m('Nodes'), listeners: m('JSEventListeners'), heapMB: m('JSHeapUsedSize') / 1048576 };
}

// One round: a month on, then whatever a player reaches for on the way.
async function round(page, i) {
  await page.locator('#cal5-next').click();
  for (const id of ['#cal5-skybtn', '#cal5-moonbtn', '#cal5-todaybtn']) {
    const b = page.locator(id);
    if (!(await b.isVisible().catch(() => false))) continue;
    await b.click({ timeout: 2000 }).catch(() => {});
    await page.waitForTimeout(120);
    await page.keyboard.press('Escape');
  }
  if (i % 3 === 0) await page.locator('#cal5-next').click();
  const days = page.locator('#cal5-cal button.day[data-key]').filter({ visible: true });
  const n = await days.count();
  assert.ok(n > 0, 'no day buttons on the month grid');
  {
    await days.nth((i * 7) % n).click({ timeout: 2000 }).catch(() => {});
    await page.waitForTimeout(150);
    await page.keyboard.press('Escape');
  }
  await page.mouse.move(100 + (i * 37) % 900, 200 + (i * 53) % 500);
  await page.waitForTimeout(150);
}

test('a player paging through the calendar does not make it grow', async () => {
  const owner = await person({ tag: 'calmem' });
  const cid = await newCampaign(owner, 'Calendar memory');
  await enableAddons(owner, cid, '*');
  const made = await owner.page.evaluate(async ({ url, file }) => {
    const fd = new FormData();
    fd.append('file', new Blob([file], { type: 'application/json' }), 'calendar.json');
    const res = await Chronicle.apiFetch(url, { method: 'POST', body: fd });
    return { status: res.status, body: await res.text() };
  }, { url: `/campaigns/${cid}/calendars/import`, file: calendarFile() });
  assert.equal(made.status, 201, 'calendar import: ' + made.status + ' ' + made.body.slice(0, 200));
  const calendar = JSON.parse(made.body).calendar.id;

  const player = await person({ tag: 'calmem-pl' });
  await addMember(owner, cid, player);
  const { page } = player;
  await page.goto(`${BASE}/campaigns/${cid}/calendars/${calendar}/view`, { waitUntil: 'networkidle' });
  await page.locator('#cal5-next').waitFor({ state: 'visible' });
  const cdp = await player.ctx.newCDPSession(page);
  await cdp.send('Performance.enable');

  const readings = [];
  for (let i = 1; i <= 60; i++) {
    await round(page, i);
    if (i % 20 === 0) { await page.waitForTimeout(1500); readings.push(await reading(cdp)); }
  }
  await page.waitForTimeout(30000);
  readings.push(await reading(cdp));

  const first = readings[0], last = readings[readings.length - 1];
  const seen = readings.map((r) => `${r.nodes}/${r.listeners}/${r.heapMB.toFixed(1)}MB`).join(' → ');
  assert.ok(last.nodes - first.nodes <= NODES, `live elements rose by ${last.nodes - first.nodes} (allowed ${NODES}): ${seen}`);
  assert.ok(last.listeners - first.listeners <= LISTENERS, `event listeners rose by ${last.listeners - first.listeners} (allowed ${LISTENERS}): ${seen}`);
  assert.ok(last.heapMB - first.heapMB <= HEAP_MB, `JS heap rose by ${(last.heapMB - first.heapMB).toFixed(1)} MB (allowed ${HEAP_MB}): ${seen}`);
  player.assertClean();
  owner.assertClean();
});
