// dm_screen_sizes.spec.mjs — the new DM Screen, and the players' screen, in
// three sizes (static/js/widgets/dm_sizes.js), on a real server.
//
// It is the only screen on a computer, fetched when the screen is first out.
// The owner walks side, bar and full screen, opens a card from each, runs a
// fight from the bar, and changes the bar and the full screen.
//
// RUN: tools/live-checks.sh test/live/dm_screen_sizes.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { repoRoot, person, newCampaign, newPage, addMember, enableAddons, installDrawSteel, done, picture } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1400, height: 804 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };

async function setFields(who, cid, eid, patch) {
  const r = await who.api(`/campaigns/${cid}/entities/${eid}/fields`, { method: 'PUT', body: JSON.stringify({ fields_patch: patch }), headers: JSON_HEADERS });
  assert.ok(r.ok, 'the fields were not saved: ' + JSON.stringify(r.body).slice(0, 200));
}

const size = (page) => page.evaluate(() => document.documentElement.getAttribute('data-dmz'));
const fetched = (page) => page.evaluate(() => performance.getEntriesByType('resource').some((r) => r.name.includes('dm_sizes')));
const tool = (page, name) => page.locator('.dmz-tools:visible').getByRole('button', { name, exact: true });

test('the DM Screen and the players’ screen in three sizes', async (t) => {
  const unreachable = await installDrawSteel();
  if (unreachable) { t.skip('this server could not fetch the Draw Steel package: ' + unreachable); return; }
  const owner = await person({ tag: 'siz', name: 'Mara Vell', context: DESK });
  const people = [];
  const cid = await newCampaign(owner, 'The Salt Road');
  await enableAddons(owner, cid, '*');
  await enableAddons(owner, cid, ['drawsteel']);
  const almanac = readFileSync(join(repoRoot, 'internal/plugins/calendar/presets/imperial.json'), 'utf8');
  const kept = await owner.page.evaluate(async ({ cid, text }) => {
    const form = new FormData();
    form.append('file', new File([text], 'calendar.json', { type: 'application/json' }));
    return (await Chronicle.apiFetch(`/campaigns/${cid}/calendars/import`, { method: 'POST', body: form })).status;
  }, { cid, text: almanac });
  assert.equal(kept, 201, 'the calendar was not made');
  const heroes = [];
  for (const [name, now, max] of [['Brannoc', 61, 78], ['Ilse', 22, 51], ['Quill', 48, 54], ['Sorrel', 72, 72]]) {
    const id = await newPage(owner, cid, 'Character', name);
    await setFields(owner, cid, id, { stamina_current: now, stamina_max: max, recoveries: 6, recoveries_max: 10 });
    const who = await person({ tag: 'siz-' + name.toLowerCase(), name: 'Player of ' + name, context: DESK });
    await addMember(owner, cid, who, 'player');
    await owner.api(`/campaigns/${cid}/entities/${id}/permissions`, { method: 'PUT', body: JSON.stringify({ visibility: 'default', is_private: false, permissions: [] }), headers: JSON_HEADERS });
    await owner.api(`/campaigns/${cid}/characters/playable`, { method: 'POST', form: { entity_id: id, playable: '1' } });
    await who.go(`/campaigns/${cid}`);
    const claim = await who.api(`/campaigns/${cid}/entities/${id}/claim`, { method: 'POST' });
    assert.ok(claim.ok, 'could not claim a hero: ' + JSON.stringify(claim.body));
    heroes.push(id);
    people.push(who);
  }
  const place = await newPage(owner, cid, 'Adventure', 'The Ferry');
  const ogre = await newPage(owner, cid, 'Creature', 'River ogre');
  const made = await owner.api(`/campaigns/${cid}/pages/${place}/encounters`, {
    method: 'POST', headers: JSON_HEADERS,
    body: JSON.stringify({ kind: 'fight', name: 'Ambush at the toll', ready: true, heroes, stages: [],
      creatures: [{ id: 'r1', entityId: ogre, name: 'River ogre', count: 2, group: 'A', start: 'seen' }] })
  });
  assert.equal(made.status, 201, 'the fight was not made: ' + JSON.stringify(made.body).slice(0, 200));

  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  const old = page.locator('.dms-col');
  assert.equal(await fetched(page), false, 'the new screen was fetched before the screen was out');
  await page.locator('[data-dms-toggle]').click();

  // Side.
  await page.locator('.dmz-rows').waitFor({ state: 'visible' });
  assert.equal(await size(page), 'side');
  assert.equal(await old.isVisible(), false);
  await page.locator('[data-z="row:rules"]').click();
  await page.locator('.dmz-pop [data-dms-sec="rules"]').waitFor({ state: 'visible' });
  await page.waitForTimeout(700);
  await picture(page, 'sizes-side', {});

  // Bar.
  await tool(page, 'As a bar').click();
  const ilse = page.locator('.dmz-pc', { hasText: 'Ilse' });
  await ilse.waitFor({ state: 'visible' });
  assert.match(await ilse.innerText(), /22\/51/, 'the bar shows whoever is hurt most');
  await ilse.click();
  await page.locator('.dmz-pop [data-dms-sec="party"]').waitFor({ state: 'visible' });
  await page.waitForTimeout(700);
  await picture(page, 'sizes-bar', {});

  // A fight turns the bar into the turn order.
  await page.locator('.dmz-pc', { hasText: 'Fight' }).click();
  await page.locator('.dmz-pop [data-dms-sec="fight"]').getByRole('button', { name: /^Start/ }).first().click();
  await page.locator('.dmz-order .dmz-who').nth(4).waitFor({ state: 'visible' });
  await page.waitForTimeout(700);
  await picture(page, 'sizes-bar-fight', {});
  // On a narrow window nobody drops off the bar.
  const desk = page.viewportSize();
  await page.setViewportSize({ width: 1100, height: 800 });
  await page.waitForTimeout(500);
  const cut = await page.locator('.dmz-order').evaluate((o) => o.scrollWidth - o.clientWidth);
  assert.ok(cut <= 1, `the turn order is cut off by ${cut}px`);
  await picture(page, 'sizes-bar-fight-narrow', {});
  await page.setViewportSize(desk);
  await page.getByRole('button', { name: 'Show the bar', exact: true }).click();
  await ilse.waitFor({ state: 'visible' });
  await page.getByRole('button', { name: 'Show the turn order', exact: true }).click();
  await page.locator('.dmz-order').waitFor({ state: 'visible' });

  // Full screen, in its three looks.
  await tool(page, 'Full screen').click();
  await page.locator('.dmz-ring .dmz-p').first().waitFor({ state: 'visible' });
  await page.waitForTimeout(900);
  await picture(page, 'sizes-full-dial-fight', {});
  for (const look of ['Horizon', 'Folding screen', 'Dial']) {
    await tool(page, 'Change this screen').click();
    await tool(page, 'Change the look').click();
    await page.getByRole('radio', { name: look }).click();
    if (look === 'Horizon') await picture(page, 'sizes-look', {});
    await tool(page, 'Done changing this screen').click();
    await page.waitForTimeout(500);
    await picture(page, 'sizes-full-' + look.split(' ')[0].toLowerCase(), {});
  }
  await page.keyboard.press('Escape');
  await page.locator('.dmz-strip').waitFor({ state: 'visible' });
  assert.equal(await size(page), 'bar', 'Escape goes back to the size before');

  // It is still there after a page change and a reload.
  await owner.go(`/campaigns/${cid}`);
  await page.locator('.dmz-strip').waitFor({ state: 'visible' });

  await tool(page, 'Change this screen').click();
  await picture(page, 'sizes-edit', {});
  assert.equal(await page.getByText(/old screen|try the new/i).count(), 0, 'there is no way back to offer');
});
