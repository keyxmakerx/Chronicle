// memory_left_pages.spec.mjs: pages left by a click in the sidebar are let go.
//
// An owner goes back and forth between the campaign home and a page fifteen
// times, the way a quick reader does: away again the moment the page is in.
// After a forced garbage collection, Chrome's count of live page elements
// must not keep rising with each visit. A character page (parts that load
// late, an editor, the armory panel) and Customize > Look (sample character
// sheets) are walked, the two pages where a visit used to stay in memory
// whole: about 1,100 and 10,600 elements a visit. So is a calendar opened by
// its owner, whose editing tools used to keep each visit (about 1,900).
//
// The count is read three times, after 5, 10 and 15 visits, and what fails
// is growth from the first reading to the last, so caches that fill once and
// then stop do not count.
//
// RUN: tools/live-checks.sh test/live/memory_left_pages.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, newPage, done, once, BASE } from './_live.mjs';

after(done);

// Elements a visit may leave behind (strings and small caches allowed for).
const PER_VISIT = 60;

const setup = once(async () => {
  const owner = await person({ tag: 'mem' });
  const cid = await newCampaign(owner, 'Memory walk');
  await enableAddons(owner, cid, '*');
  const hero = await newPage(owner, cid, 'Character', 'Quick Visit');
  const cal = await owner.api(`/campaigns/${cid}/calendars/presets/harptos`, { method: 'POST', body: {} });
  assert.equal(cal.status, 201, 'calendar preset: ' + cal.status);
  const cdp = await owner.ctx.newCDPSession(owner.page);
  await cdp.send('Performance.enable');
  return { owner, cid, hero, calendar: cal.body.calendar.id, cdp };
});

async function liveNodes(cdp) {
  await cdp.send('HeapProfiler.collectGarbage');
  await cdp.send('HeapProfiler.collectGarbage');
  const { metrics } = await cdp.send('Performance.getMetrics');
  return metrics.find((m) => m.name === 'Nodes').value;
}

// Follow a link the way the sidebar does (a boosted swap of #main-content)
// and come back as soon as the page has settled.
function visit(page, path) {
  return page.evaluate((path) => new Promise((resolve, reject) => {
    const t = setTimeout(() => reject(new Error('no settle for ' + path)), 15000);
    document.addEventListener('htmx:afterSettle', function h(e) {
      if (!e.detail.target || e.detail.target.id !== 'main-content') return;
      document.removeEventListener('htmx:afterSettle', h);
      clearTimeout(t);
      resolve();
    });
    const link = [...document.querySelectorAll('a[href="' + path + '"]')].find((a) => a.closest('[hx-boost="true"]') && !a.closest('[hx-boost="false"]'));
    if (link) link.click();
    else window.htmx.ajax('GET', path, { target: '#main-content', select: '#main-content > *', swap: 'innerHTML' });
  }), path);
}

// dwell: how long to stay on the page, for one whose tools arrive after it settles.
async function growth(path, dwell = 0) {
  const { owner, cid, cdp } = await setup();
  const home = `/campaigns/${cid}`;
  await owner.page.goto(BASE + home, { waitUntil: 'networkidle' });
  const readings = [];
  for (let round = 0; round < 3; round++) {
    for (let i = 0; i < 5; i++) {
      await visit(owner.page, home + path);
      if (dwell) await owner.page.waitForTimeout(dwell);
      await visit(owner.page, home);
      await owner.page.waitForTimeout(300);
    }
    // Let answers still on their way land before counting.
    await owner.page.waitForTimeout(2000);
    readings.push(await liveNodes(cdp));
  }
  owner.assertClean();
  return readings;
}

test('a character page left quickly does not stay in memory', async () => {
  const { hero } = await setup();
  const [first, , last] = await growth(`/entities/${hero}`);
  assert.ok(last - first <= PER_VISIT * 10, `live elements rose by ${last - first} over 10 visits (allowed ${PER_VISIT * 10})`);
});

test('Customize > Look, with its sample sheets, does not stay in memory', async () => {
  const [first, , last] = await growth('/customize/look');
  assert.ok(last - first <= PER_VISIT * 10, `live elements rose by ${last - first} over 10 visits (allowed ${PER_VISIT * 10})`);
});

test('a calendar left by its owner does not stay in memory', async () => {
  const { calendar } = await setup();
  const [first, , last] = await growth(`/calendars/${calendar}/view`, 1200);
  assert.ok(last - first <= PER_VISIT * 10, `live elements rose by ${last - first} over 10 visits (allowed ${PER_VISIT * 10})`);
});

// The calendar is one object reused for every visit, so its Weather panel must
// be built again in the new page, not reopened inside the one already left.
test('the Weather panel opens where you can see it on a second visit', async () => {
  const { owner, cid, calendar } = await setup();
  const home = `/campaigns/${cid}`;
  for (let i = 0; i < 2; i++) {
    await visit(owner.page, `${home}/calendars/${calendar}/view`);
    await owner.page.locator('#cal5-edittab').click();
    await owner.page.locator('#edGen').click();
    await owner.page.locator('[aria-labelledby="cal5-wxtitle"]').waitFor({ state: 'visible', timeout: 5000 });
    await visit(owner.page, home);
  }
  owner.assertClean();
});
