// calendar_sky_saved_weather.spec.mjs: the sky over the calendar follows the
// weather the owner just saved. The owner paints a wall of dust on today in
// the weather sheet and saves; without a reload the sky names the new weather
// and draws it dark and dusty, and it keeps it while the owner looks at a
// later hour of the same day.
//
// RUN: tools/live-checks.sh test/live/calendar_sky_saved_weather.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, done, picture } from './_live.mjs';

after(done);

const skyLabel = (page) => page.locator('#cal5-skywrap .sky').getAttribute('aria-label');

// How blue the top of the sky is: its average blue less its average red, read
// off the canvas. A clear noon is well above zero; dust turns it brown.
const skyBlue = (page) => page.evaluate(() => {
  const c = document.querySelector('#cal5-skywrap canvas'), g = c.getContext('2d');
  const d = g.getImageData(0, 0, c.width, Math.floor(c.height * 0.4)).data;
  let s = 0; for (let i = 0; i < d.length; i += 4) s += d[i + 2] - d[i];
  return s / (d.length / 4);
});

test('saved weather shows in the sky at once, and at a later hour of the day', { timeout: 180000 }, async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Sky Weather');
  await enableAddons(owner, cid, '*');
  const made = await owner.api(`/campaigns/${cid}/calendars/presets/harptos`, { method: 'POST', body: {} });
  assert.equal(made.status, 201);
  const cal = made.body.calendar, base = `/campaigns/${cid}/calendars/${cal.id}`;
  // Noon, so the clear sky is bright and the dust has light to darken.
  const now = (await owner.api(base)).body;
  const noon = await owner.api(`${base}/today`, { method: 'PUT', body: { year: now.current_year, month: now.current_month, day: now.current_day, hour: 12, minute: 0 } });
  assert.equal(noon.status < 300, true, `set today: ${noon.status}`);
  const { page } = owner;
  await owner.go(`${base}/view`);
  await page.waitForFunction(() => /Clear skies/.test(document.querySelector('#cal5-skywrap .sky').getAttribute('aria-label') || ''));
  await page.waitForTimeout(500);
  const before = await skyBlue(page);
  assert.ok(before > 40, `a clear noon sky is blue (${before.toFixed(0)})`);
  await picture(page, 'calendar-sky-before-weather');

  await page.locator('#cal5-edittab').click();
  await page.locator('#edGen').click();
  const day = `${now.current_year}_${now.current_month}_${now.current_day}`;
  await page.locator(`.wxc-d[data-key="${day}"]`).click();
  await page.locator('[data-wx-more]').click();
  await page.locator('#cal5-wxq').fill('Dust Wall');
  await page.locator('[data-wx-pick="dust-wall"]').click();
  const chip = page.locator('#cal5-wxpal [data-wx="dust-wall"]');
  if ((await chip.getAttribute('aria-pressed')) !== 'true') await chip.click();
  await page.locator('[data-wx-save]').click();
  await page.locator('[data-wx-save]').waitFor({ state: 'hidden' });

  await page.waitForFunction(() => /Dust Wall/.test(document.querySelector('#cal5-skywrap .sky').getAttribute('aria-label') || ''), null, { timeout: 10000 });
  await page.locator('#cal5-looktab').click();
  await page.locator('#cal5-skywrap').evaluate((el) => el.scrollIntoView({ block: 'start' }));
  await page.waitForTimeout(800);
  const after = await skyBlue(page);
  await picture(page, 'calendar-sky-after-weather');
  assert.ok(after < 0, `the dusty sky is brown, not blue (${after.toFixed(0)})`);

  // A later hour of the same day keeps the saved weather.
  await page.locator('#cal5-timetab').click();
  await page.getByRole('button', { name: '+1 hour' }).click();
  await page.getByRole('button', { name: '+1 hour' }).click();
  await page.locator('#cal5-skywrap').evaluate((el) => el.scrollIntoView({ block: 'start' }));
  await page.waitForTimeout(800);
  assert.match(await skyLabel(page), /Dust Wall · .*2:00 PM/);
  assert.ok((await skyBlue(page)) < 0, 'two hours on, the sky is still dusty');
  await picture(page, 'calendar-sky-weather-later-hour');
  owner.assertClean();
});
