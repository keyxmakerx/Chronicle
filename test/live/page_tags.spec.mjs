// page_tags.spec.mjs — a page's tags can be seen and changed on the page
// whatever its category's layout places: a layout with no Tags box (every
// category a new campaign starts with) draws them under the title. The owner
// tags a page there, and the tag is on the page after a reload, for the
// owner and for a player.
//
// RUN: tools/live-checks.sh test/live/page_tags.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, newPage, picture, done } from './_live.mjs';

after(done);

test('the owner tags a page from the page, and a player sees the tag', async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell' });
  const player = await person({ tag: 'ply', name: 'Tobin Hale' });
  const cid = await newCampaign(owner, 'Page tags');
  await addMember(owner, cid, player, 'player');
  const id = await newPage(owner, cid, 'Location', 'Gull Rock');
  const shown = await owner.api(`/campaigns/${cid}/entities/${id}/permissions`, { method: 'PUT', body: { visibility: 'default', is_private: false } });
  assert.ok(shown.ok, `showing the page answered ${shown.status}`);

  const path = `/campaigns/${cid}/entities/${id}`;
  await owner.go(path);
  const picker = owner.page.locator('[data-widget="tag-picker"]');
  assert.equal(await picker.count(), 1, 'the page draws one tag picker');

  // An untagged page in the Annals look offers the tag only while editing.
  const add = picker.locator('.tp-add-btn');
  if (!(await add.isVisible())) await owner.page.locator('[data-pe-edit]').first().click();
  await add.waitFor({ state: 'visible' });
  await add.click();
  const search = picker.locator('.tp-search');
  await search.fill('harbour');
  await Promise.all([
    owner.page.waitForResponse((r) => r.request().method() === 'PUT' && /\/entities\/[^/]+\/tags$/.test(new URL(r.url()).pathname) && r.ok()),
    search.press('Enter'),
  ]);

  await owner.go(path);
  await owner.page.locator('[data-widget="tag-picker"] .tp-chip', { hasText: 'harbour' }).waitFor();
  await picture(owner.page, 'page-tags-owner', { about: 'A page whose layout has no Tags box, tagged from the page', locator: owner.page.locator('[data-page-row]').first() });

  await player.go(path);
  const chip = player.page.locator('[data-widget="tag-picker"] .tp-chip', { hasText: 'harbour' });
  await chip.waitFor();
  assert.equal(await player.page.locator('[data-widget="tag-picker"] .tp-add-btn').count(), 0, 'a player cannot add tags');
  owner.assertClean();
  player.assertClean();
});
