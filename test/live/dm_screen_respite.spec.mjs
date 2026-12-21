// dm_screen_respite.spec.mjs — one respite for the whole party from the DM
// Screen, and a victory awarded when a fight ends.
//
// The owner installs Draw Steel; two players claim a hero each. Tyne is on
// 12 of 34 Stamina, 2 of 8 Recoveries, 3 Victories and 14 XP; Brin is full
// on Stamina with 6 of 10 Recoveries and no Victories. The party card's
// "Take a respite" writes that out per hero before anything changes; the
// press refills both and banks Tyne's Victories into XP, and Undo puts the
// numbers back. A fight with both heroes then ends with "Award a victory",
// which adds one to each. The walk is skipped while the installed package
// declares no respite.
//
// RUN: tools/live-checks.sh test/live/dm_screen_respite.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, installDrawSteel, done, picture } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1280, height: 860 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };

async function theme(page, dark) {
  await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
  await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
  await page.waitForTimeout(100);
}

async function pictures(page, state, locator) {
  for (const dark of [false, true]) {
    await theme(page, dark);
    await picture(page, `respite-${state}-${dark ? 'dark' : 'light'}-desk`, { about: state, locator });
  }
  await theme(page, false);
}

async function setFields(who, cid, eid, patch) {
  const r = await who.api(`/campaigns/${cid}/entities/${eid}/fields`, { method: 'PUT', body: JSON.stringify({ fields_patch: patch }), headers: JSON_HEADERS });
  assert.ok(r.ok, 'the fields were not saved: ' + JSON.stringify(r.body).slice(0, 200));
}

async function fieldsOf(who, cid, eid) {
  const r = await who.api(`/campaigns/${cid}/entities/${eid}/fields`);
  assert.ok(r.ok, 'could not read the page: ' + JSON.stringify(r.body).slice(0, 200));
  return (r.body && r.body.fields_data) || {};
}

async function openParty(owner, cid) {
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
  if (!(await page.locator('.dms-dock').isVisible())) await page.locator('[data-dms-toggle]').click();
  await page.locator('.dms-dock').waitFor({ state: 'visible' });
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="party"]'); if (b && b.getAttribute('aria-pressed') !== 'true') b.click(); });
  return page.locator('[data-dms-sec="party"]');
}

test('the DM Screen rests the whole party in one press, with Undo, and awards a won fight', async (t) => {
  const unreachable = await installDrawSteel();
  if (unreachable) { t.skip('this server could not fetch the Draw Steel package: ' + unreachable); return; }
  const owner = await person({ tag: 'rst', name: 'Mara Vell', context: DESK });
  const tam = await person({ tag: 'rst-tam', name: 'Tam Reyes', context: DESK });
  const ilse = await person({ tag: 'rst-ilse', name: 'Ilse Varn', context: DESK });
  const { page } = owner;
  const cid = await newCampaign(owner, 'Lastwell rests');
  await enableAddons(owner, cid, '*');
  await enableAddons(owner, cid, ['drawsteel']);
  await addMember(owner, cid, tam, 'player');
  await addMember(owner, cid, ilse, 'player');
  const tyne = await newPage(owner, cid, 'Character', 'Tyne');
  const brin = await newPage(owner, cid, 'Character', 'Brin');
  await setFields(owner, cid, tyne, { stamina_current: 12, stamina_max: 34, recoveries: 2, recoveries_max: 8, victories: 3, xp: 14 });
  await setFields(owner, cid, brin, { stamina_current: 30, stamina_max: 30, recoveries: 6, recoveries_max: 10, victories: 0, xp: 9 });
  for (const [who, hero] of [[tam, tyne], [ilse, brin]]) {
    // Players can claim only a page they can see that is marked playable.
    await owner.api(`/campaigns/${cid}/entities/${hero}/permissions`, { method: 'PUT', body: JSON.stringify({ visibility: 'default', is_private: false, permissions: [] }), headers: JSON_HEADERS });
    await owner.api(`/campaigns/${cid}/characters/playable`, { method: 'POST', form: { entity_id: hero, playable: '1' } });
    await who.go(`/campaigns/${cid}`);
    const claim = await who.api(`/campaigns/${cid}/entities/${hero}/claim`, { method: 'POST' });
    assert.ok(claim.ok, 'could not claim a hero: ' + JSON.stringify(claim.body));
  }

  const card = await openParty(owner, cid);
  const open = card.getByRole('button', { name: 'Take a respite' });
  if (!(await open.count())) { t.skip('the installed Draw Steel package declares no respite yet'); return; }

  // The preview writes out each hero's change before anything is saved.
  await open.click();
  const fold = card.locator('[data-dms-rest]');
  await fold.waitFor({ state: 'visible' });
  assert.equal(await open.getAttribute('aria-expanded'), 'true');
  const tyneRow = fold.locator('li', { hasText: 'Tyne' });
  const brinRow = fold.locator('li', { hasText: 'Brin' });
  assert.equal(await tyneRow.locator('.dms-rest-what').innerText(), 'Stamina 12→34 · Recoveries 2→8 · 3 Victories → XP 17');
  assert.equal(await brinRow.locator('.dms-rest-what').innerText(), 'Stamina full · Recoveries 6→10');
  assert.equal((await fieldsOf(owner, cid, tyne)).xp, 14, 'opening the preview changed a sheet');
  await pictures(page, 'preview', page.locator('.dms-dock'));

  // The press refills both and banks Tyne's Victories.
  await fold.getByRole('button', { name: 'Take the respite' }).click();
  const toast = page.locator('.chronicle-toast', { hasText: 'The party took a respite.' }).first();
  await toast.waitFor();
  let f = await fieldsOf(owner, cid, tyne);
  assert.deepEqual([Number(f.stamina_current), Number(f.recoveries), Number(f.victories), Number(f.xp)], [34, 8, 0, 17]);
  f = await fieldsOf(owner, cid, brin);
  assert.deepEqual([Number(f.stamina_current), Number(f.recoveries), Number(f.xp)], [30, 10, 9]);
  await pictures(page, 'taken', page.locator('.dms-dock'));

  // Undo puts the numbers back.
  await page.locator('.chronicle-toast', { hasText: 'The party took a respite.' }).getByRole('button', { name: 'Undo' }).click();
  await page.locator('.chronicle-toast', { hasText: 'Put the heroes’ numbers back.' }).first().waitFor();
  f = await fieldsOf(owner, cid, tyne);
  assert.deepEqual([Number(f.stamina_current), Number(f.recoveries), Number(f.victories), Number(f.xp)], [12, 2, 3, 14]);
  f = await fieldsOf(owner, cid, brin);
  assert.equal(Number(f.recoveries), 6);

  // A fight with both heroes ends with "Award a victory".
  const place = await newPage(owner, cid, 'Adventure', 'The Lastwell');
  const gob = await newPage(owner, cid, 'Creature', 'Goblin');
  const made = await owner.api(`/campaigns/${cid}/pages/${place}/encounters`, {
    method: 'POST', headers: JSON_HEADERS,
    body: JSON.stringify({ kind: 'fight', name: 'Ambush', ready: true, heroes: [tyne, brin], stages: [],
      creatures: [{ id: 'r1', entityId: gob, name: 'Goblin', count: 1, group: 'A', start: 'seen' }] })
  });
  assert.equal(made.status, 201, 'the fight was not made: ' + JSON.stringify(made.body).slice(0, 200));
  await owner.go(`/campaigns/${cid}`);
  await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
  if (!(await page.locator('.dms-dock').isVisible())) await page.locator('[data-dms-toggle]').click();
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="fight"]'); if (b && b.getAttribute('aria-pressed') !== 'true') b.click(); });
  const fight = page.locator('[data-dms-sec="fight"]');
  await fight.getByRole('button', { name: /^Start/ }).first().click();
  await fight.locator('.erun-bar').waitFor();
  await fight.getByRole('button', { name: 'End the fight' }).click();
  await fight.getByRole('button', { name: 'End it' }).click();
  const award = fight.getByRole('button', { name: 'Award a victory' });
  await award.waitFor();
  assert.match(await fight.locator('.erun-award').innerText(), /each of the 2 heroes who fought/);
  await pictures(page, 'award', page.locator('.dms-dock'));
  await award.click();
  await fight.locator('.erun-award', { hasText: 'each won a victory' }).waitFor();
  assert.equal(Number((await fieldsOf(owner, cid, tyne)).victories), 4);
  assert.equal(Number((await fieldsOf(owner, cid, brin)).victories), 1);
  owner.assertClean();
});
