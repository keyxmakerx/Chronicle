// availability_month_off.spec.mjs: one week a month off. A player's usual
// hours can repeat every week except one week of each month. Saved that way,
// the group's Who's free leaves them out on exactly those dates; the calendar's
// planner opens on the choice and saves a change to it.
//
// RUN: tools/live-checks.sh test/live/availability_month_off.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, done, picture } from './_live.mjs';

after(done);

const UTC = { context: { timezoneId: 'UTC' } };

test('a week a month off leaves the player out on those dates only, and the planner changes it', async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell', ...UTC });
  const player = await person({ tag: 'ply', name: 'Wren Ode', ...UTC });
  const cid = await newCampaign(owner, 'Month Off Check');
  await addMember(owner, cid, player, 'player');
  await enableAddons(owner, cid, '*');

  // A calendar that follows the real date, which is where Who's free lives.
  await owner.go(`/campaigns/${cid}/calendars`);
  await owner.page.evaluate(async (cid) => {
    const body = new FormData();
    body.append('source', 'reallife'); body.append('name', 'Real days');
    body.append('real_time_zone', 'UTC'); body.append('tracks_real_time', 'true');
    await Chronicle.apiFetch(`/campaigns/${cid}/calendars/wizard/create`, { method: 'POST', body, headers: { 'HX-Request': 'true' } });
  }, cid);
  const cals = (await owner.api(`/campaigns/${cid}/calendars/list`)).body;
  const cal = (Array.isArray(cals) ? cals : cals.data || [])[0];
  assert.ok(cal && cal.id, 'no real-world calendar was made');

  // Friday 6pm to 10pm, every week but the 2nd week of the month.
  const save = await player.api(`/campaigns/${cid}/availability/mine`, { method: 'PUT', body: { tz: 'UTC', blocks: [
    { dayOfWeek: 5, startMinute: 1080, endMinute: 1320, state: 'available', weekCadence: 12 },
  ] } });
  assert.ok(save.ok, 'the monthly cadence was refused');
  const mine = (await player.api(`/campaigns/${cid}/availability/mine`)).body;
  assert.equal(mine.blocks[0].weekCadence, 12);
  const label = mine.skipWeeks.find((w) => w.cadence === 12);
  assert.ok(label && /-(0[89]|1[0-4])$/.test(label.to), 'the 2nd-week label is not inside the 8th to the 14th');

  // 2027-01-08 is a 2nd-week Friday; 2027-01-15 is an ordinary one.
  const fridayAt7 = async (monday) => {
    const o = (await owner.api(`/campaigns/${cid}/availability/overlay?week=${monday}&tz=UTC`)).body;
    return o.days.find((d) => d.weekday === 5).hours[19].free;
  };
  assert.equal(await fridayAt7('2027-01-04'), 0, 'free on a Friday in the week off');
  assert.equal(await fridayAt7('2027-01-11'), 1, 'not free on an ordinary Friday');
  assert.equal(await fridayAt7('2027-02-08'), 0, 'free on the 2nd-week Friday of February (12 Feb)');

  // The planner opens on the choice, says when the next week off is, and
  // saves a change of week.
  await player.go(`/campaigns/${cid}/calendars/${cal.id}/view`);
  await player.page.locator('#cal5-freebtn').click();
  await player.page.locator('[data-fv-planner="mine"]').first().click();
  const mode = player.page.locator('[data-pl-mode="month"]');
  await mode.waitFor();
  assert.equal(await mode.getAttribute('aria-pressed'), 'true', 'the planner did not open on one week a month off');
  assert.equal(await player.page.locator('[data-pl-skip="12"]').getAttribute('aria-pressed'), 'true');
  await player.page.locator('.plnext').waitFor();
  await picture(player.page, 'availability-month-off-planner', { about: 'Who’s free, My hours: one week a month off, 2nd week', locator: player.page.locator('aside.fvd') });
  await player.page.locator('[data-pl-skip="15"]').click();
  await player.page.locator('[data-pl-save]').click();
  await player.page.getByText('Your hours are saved.').first().waitFor({ state: 'attached' }).catch(() => {});
  await player.page.waitForFunction(() => /Saved/.test((document.querySelector('.plstat') || {}).textContent || ''));
  const after2 = (await player.api(`/campaigns/${cid}/availability/mine`)).body;
  assert.deepEqual(after2.blocks.map((b) => b.weekCadence), [15], 'the change of week was not saved');
  await picture(player.page, 'availability-month-off-last-week', { about: 'After choosing the last week and saving', locator: player.page.locator('aside.fvd') });

  // The Availability page keeps the monthly week when it saves.
  await player.go(`/campaigns/${cid}/availability`);
  await player.page.locator('[data-avail-note]').filter({ hasText: 'last week of each month' }).waitFor();
  await player.page.locator('.avail-toolbar .btn-primary').click();
  await player.page.waitForTimeout(800);
  const after3 = (await player.api(`/campaigns/${cid}/availability/mine`)).body;
  assert.deepEqual(after3.blocks.map((b) => b.weekCadence), [15], 'saving on the Availability page lost the week off');

  owner.assertClean();
  player.assertClean();
});
