// npc_profile_notes.spec.mjs — a page started from the NPC profile keeps what
// is written under "DM Notes" for the game master: a player gets the page
// without it, and neither text nor heading hints that something is there.
//
// RUN: tools/live-checks.sh test/live/npc_profile_notes.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, api, picture, done } from './_live.mjs';

after(done);

test('what is written under DM Notes never reaches a player', async () => {
  const owner = await person({ tag: 'npn', name: 'Mara Vell' });
  const player = await person({ tag: 'npn-p', name: 'Tobin Ash' });
  const cid = await newCampaign(owner, 'NPC Notes Check');
  await addMember(owner, cid, player);
  const { page } = owner;

  await owner.go(`/campaigns/${cid}/entities/new`);
  const type = page.locator('select#entity_type_id');
  await type.selectOption(await type.evaluate((el) => [...el.options].find((o) => o.value && /location/i.test(o.textContent)).value));
  const template = page.locator('#template_id');
  await template.locator('option').filter({ hasText: 'NPC Profile' }).waitFor({ state: 'attached' });
  await template.selectOption({ label: await template.locator('option').filter({ hasText: 'NPC Profile' }).textContent() });
  const name = page.locator('#entity-form input[name=name], form input#name').first();
  await name.fill('Harl the Cook');
  await name.press('Enter');
  await page.waitForURL(/\/entities\/[0-9a-f-]{36}/);
  const eid = page.url().match(/\/entities\/([0-9a-f-]{36})/)[1];

  const block = page.locator('.ProseMirror .chronicle-secret-block');
  await block.waitFor();
  assert.match(await block.innerText(), /DM Notes/);
  await page.locator('.ProseMirror [data-prompt]').first().click();
  await page.keyboard.type('A broad man with flour on his sleeves.');
  await block.locator('[data-prompt]').click();
  await page.keyboard.type('He works for the Pale Court.');
  await page.keyboard.press('Enter');
  await page.keyboard.type('- Poisoned the duke');
  await page.keyboard.press('Enter');
  await page.keyboard.type('Keeps a key in the oven');
  await picture(page, 'npc-notes-writing', { locator: page.locator('.ProseMirror') });

  const entry = `/campaigns/${cid}/entities/${eid}/entry`;
  await page.locator('[data-cmd="save"], .chronicle-editor__save, .chronicle-editor__edit-btn').first().click();
  await assert.doesNotReject(async () => {
    for (let i = 0; i < 40; i++) {
      if (/Keeps a key/.test(JSON.stringify((await api(page, entry)).body))) return;
      await page.waitForTimeout(250);
    }
    throw new Error('the page was not saved');
  });
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  await block.waitFor();
  await picture(page, 'npc-notes-reading', { locator: page.locator('.ProseMirror') });

  const shared = await api(page, `/campaigns/${cid}/entities/${eid}/permissions`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ visibility: 'default', is_private: false, permissions: [] }),
  });
  assert.ok(shared.ok, `showing the page to players answered ${shared.status}`);

  await player.go(`/campaigns/${cid}/entities/${eid}`);
  await player.page.locator('.ProseMirror').getByText('flour on his sleeves').waitFor();
  const served = (await player.page.content()) + JSON.stringify((await api(player.page, entry)).body);
  for (const hidden of ['DM Notes', 'Pale Court', 'Poisoned', 'Keeps a key', 'Secret information', 'secret-block']) {
    assert.ok(!served.includes(hidden), `a player is served "${hidden}"`);
  }
  await picture(player.page, 'npc-notes-player', { locator: player.page.locator('.ProseMirror') });
  owner.assertClean();
  player.assertClean();
});
