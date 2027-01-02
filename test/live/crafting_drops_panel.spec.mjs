// crafting_drops_panel.spec.mjs — the Drops panel on a creature's page.
//
// The Director gives a creature drops from its own page (a take line, a
// harvest line with a study), copies another creature's list and also drops
// what that creature drops; the panel saves as it is edited and the Spoils tab
// agrees. A player never sees the panel or its route.
//
// RUN: tools/live-checks.sh test/live/crafting_drops_panel.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, newPage, done, picture } from './_live.mjs';

after(done);

let world;
function setup() {
  world = world || (async () => {
    const owner = await person({ tag: 'drops', name: 'Drops Owner' });
    const player = await person({ tag: 'dropsp', name: 'Drops Player' });
    const cid = await newCampaign(owner, 'Drops panel check');
    await addMember(owner, cid, player, 'player');
    await enableAddons(owner, cid, '*');
    // A category called Creature is a creature type with no game system.
    const made = await owner.api(`/campaigns/${cid}/entity-types`, { method: 'POST', headers: { 'HX-Request': 'true' }, form: { name: 'Creature', name_plural: 'Creatures', icon: 'fa-paw', color: '#aa3333' } });
    assert.ok(made.ok, 'making the Creature category answered ' + made.status);
    const items = {};
    for (const n of ['Stalker hide', 'Venom gland', 'Stalker eye']) items[n] = await newPage(owner, cid, 'Item', n);
    const stalker = await newPage(owner, cid, 'Creature', 'Dry-country Stalker');
    const wolf = await newPage(owner, cid, 'Creature', 'Dust wolf');
    const open = await owner.api(`/campaigns/${cid}/entities/bulk-visibility`, { method: 'POST', body: { entity_ids: [stalker, wolf], private: false } });
    assert.ok(open.ok, 'making the creatures public answered ' + open.status);
    return { owner, player, cid, items, stalker, wolf };
  })();
  return world;
}

const panel = (page) => page.locator('[data-widget="crafting-drops"]');
// A list with nothing in it waits in the page's quiet line until it is asked for.
const openEmpty = (page) => page.locator('[data-part-name="drops"]').click();

test('1. a creature with no drops shows an empty Drops panel to the Director', async () => {
  const { owner, cid, stalker } = await setup();
  await owner.go(`/campaigns/${cid}/entities/${stalker}`);
  const p = panel(owner.page);
  await openEmpty(owner.page);
  await p.getByText('Dry-country Stalker drops nothing yet.').waitFor();
  await p.getByText(/Only the .* sees this/).waitFor();
  owner.assertClean();
});

test('2. adding drops on the page saves them, and the Spoils tab agrees', async () => {
  const { owner, cid, stalker, items } = await setup();
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${stalker}`);
  const p = panel(page);
  await openEmpty(page);
  await p.getByRole('button', { name: '+ Add a drop' }).click();
  await p.locator('select[data-f="item"]').selectOption(items['Stalker hide']);
  await p.getByText('Saved').waitFor();
  await p.getByRole('button', { name: '+ Add a drop' }).click();
  const fold = p.locator('.cdp-fold');
  await fold.locator('select[data-f="item"]').selectOption(items['Venom gland']);
  await fold.locator('select[data-f="mode"]').selectOption('harvest');
  await fold.locator('input[data-f="y2"]').fill('3');
  await fold.locator('input[data-f="y2"]').press('Tab');
  await fold.locator('input[data-f="study"]').check();
  await fold.locator('input[data-f="once"]').check();
  await p.getByText('Saved').waitFor();
  const got = await owner.api(`/campaigns/${cid}/crafting/drops/${stalker}`);
  assert.ok(got.ok, 'reading the panel answered ' + got.status);
  const lines = got.body.drop.lines;
  assert.equal(lines.length, 2);
  assert.deepEqual([lines[0].itemId, lines[0].mode, lines[0].qty], [items['Stalker hide'], 'take', 1]);
  assert.deepEqual([lines[1].itemId, lines[1].mode, lines[1].yields[2], lines[1].study, lines[1].once], [items['Venom gland'], 'harvest', 3, true, true]);
  // After a reload the rows read as saved, with the study chips.
  await owner.go(`/campaigns/${cid}/entities/${stalker}`);
  await p.getByText('one chance').waitFor();
  await p.locator('.cdp-many', { hasText: 'by tier' }).waitFor();
  const spoils = await owner.api(`/campaigns/${cid}/crafting/spoils`);
  assert.ok(spoils.body.drops.some((d) => d.pageId === stalker && d.lines.length === 2), 'the Spoils tab does not list the Stalker’s drops');
  await picture(page, 'drops-panel-desktop-light', { locator: p });
  owner.assertClean();
});

test('3. copying another creature, and dropping what it drops too', async () => {
  const { owner, cid, stalker, wolf, items } = await setup();
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${wolf}`);
  const p = panel(page);
  await openEmpty(page);
  await p.getByRole('button', { name: 'Copy from another creature' }).click();
  await p.getByRole('button', { name: 'Dry-country Stalker' }).click();
  await p.getByText('Copied 2 lines from Dry-country Stalker.').waitFor();
  await p.getByText('Saved').waitFor();
  // Remove the copied hide, with its confirm.
  await p.locator('[data-act="open"][data-i="0"]').click();
  await p.getByRole('button', { name: 'Remove this drop' }).click();
  await p.getByRole('button', { name: 'Remove it' }).click();
  await p.getByText('Saved').waitFor();
  await p.getByRole('button', { name: 'Drops what another creature drops' }).click();
  await p.getByRole('button', { name: 'Dry-country Stalker' }).click();
  await p.getByText('Everything Dry-country Stalker drops').waitFor();
  await p.getByText('Saved').waitFor();
  const got = (await owner.api(`/campaigns/${cid}/crafting/drops/${wolf}`)).body.drop;
  assert.equal(got.also, stalker);
  assert.deepEqual(got.lines.map((l) => l.itemId), [items['Venom gland']]);
  owner.assertClean();
});

test('4. a player never sees the panel or reads its route', async () => {
  const { player, cid, stalker } = await setup();
  await player.go(`/campaigns/${cid}/entities/${stalker}`);
  assert.equal(await panel(player.page).count(), 0, 'the panel mounted for a player');
  const r = await player.api(`/campaigns/${cid}/crafting/drops/${stalker}`);
  assert.equal(r.status, 403);
});

test('5. the panel on a phone, in dark', async () => {
  const { owner, cid, stalker } = await setup();
  const { page } = owner;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.evaluate(() => document.documentElement.classList.add('dark'));
  await owner.go(`/campaigns/${cid}/entities/${stalker}`);
  await page.evaluate(() => document.documentElement.classList.add('dark'));
  const p = panel(page);
  await p.getByText('one chance').waitFor();
  await picture(page, 'drops-panel-phone-dark', { locator: p });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.emulateMedia({ colorScheme: 'light' });
});
