// map_share.spec.mjs — the map page's "Share with players" button.
//
// Covers: 1 (the owner sees the button among the map's own controls, inside
// the map, and opens the party list; a character with a player is listed with
// the player's name), 2 (ticking the character gives the map: the list says
// "has it", the character holds "Map: <name>", the player can open the map,
// and opening the handout unfolds the live map over its page, which keeps
// the map's preview for opening it again), 3 (unticking
// takes it back and the player is shut out again), 4 (the player gets no
// button). Needs a person: the list's look in the dark theme.
//
// RUN: tools/live-checks.sh test/live/map_share.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, addMember, done, picture, api } from './_live.mjs';

after(done);

async function person(opts) {
  for (let i = 0; ; i++) {
    try { return await signedIn(opts); } catch (e) { if (i >= 2 || !/could not (register|sign in)/.test(e.message)) throw e; }
  }
}

async function pasteText(page, text) {
  await page.evaluate((text) => {
    const dt = new DataTransfer();
    dt.setData('text/plain', text);
    document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
  }, text);
}

// A character page players can see and claim, as the Director would set one up.
async function newHero(owner, cid, name) {
  await owner.go(`/campaigns/${cid}/entities/new`);
  const etid = await owner.page.locator('select#entity_type_id').evaluate((el) => (([...el.options].find((o) => o.value && /character/i.test(o.textContent)) || {}).value));
  const id = await owner.page.evaluate(async ({ cid, etid, name }) => {
    const form = new FormData();
    form.append('name', name); form.append('entity_type_id', etid); form.append('is_private', 'false');
    const res = await Chronicle.apiFetch(`/campaigns/${cid}/entities`, { method: 'POST', body: form });
    return (res.url.match(/entities\/([0-9a-f-]{36})/) || [])[1] || '';
  }, { cid, etid, name });
  assert.ok(id, 'the hero page was not made');
  await owner.api(`/campaigns/${cid}/entities/${id}/permissions`, { method: 'PUT', body: JSON.stringify({ visibility: 'default', is_private: false, permissions: [] }), headers: { 'Content-Type': 'application/json' } });
  await owner.api(`/campaigns/${cid}/characters/playable`, { method: 'POST', form: { entity_id: id, playable: '1' } });
  return id;
}

const SKETCH = '---\nkind: map\nname: Grimvale\ngrid: 30 x 20\n---\n' +
  'water "The lake" 0,0 to 30,4\npin "Oakhold" 5,13: The old keep.\n';

test('sharing a map from its page: tick to give, untick to take back', async () => {
  const owner = await person({ tag: 'share', name: 'Share Owner' });
  const player = await person({ tag: 'shareplayer', name: 'Dana Player' });
  const cid = await newCampaign(owner, 'Share Campaign');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, player, 'player');
  const hero = await newHero(owner, cid, 'Aria');
  await player.go(`/campaigns/${cid}`);
  const claim = await player.api(`/campaigns/${cid}/entities/${hero}/claim`, { method: 'POST' });
  assert.ok(claim.ok, 'the player could not claim Aria: ' + JSON.stringify(claim.body));

  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, SKETCH);
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: /Grimvale/ }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  const mapURL = new URL(page.url()).pathname;

  // The player can't open it yet.
  const before = await api(player.page, mapURL);
  assert.notEqual(before.status, 200, 'the player could open a map nobody gave them');

  // 1. The button, and the list.
  const btn = page.getByText('Share with players');
  await btn.waitFor();
  assert.equal(await page.locator('#map-wrap .mp-topright [data-map-share]').count(), 1, 'the Share button is not inside the map');
  assert.ok(await page.locator('#map-wrap .mp-topright #mp-settings-btn:has(.fa-gear)').isVisible(), 'the map settings gear went missing beside Share');
  await btn.click();
  const row = page.locator('.ms-row', { hasText: 'Aria' });
  await row.waitFor();
  assert.match(await row.innerText(), /Dana Player/);
  await picture(page, 'map-share-open', { check: 'map share', about: 'The Share with players list open on the map page' });

  // 2. Tick: given.
  let posted = page.waitForResponse((r) => r.url().endsWith('/share') && r.request().method() === 'POST');
  await row.locator('input[type=checkbox]').check();
  assert.equal((await posted).status(), 200);
  await page.locator('.ms-row', { hasText: 'has it' }).waitFor();
  assert.match(await page.locator('.ms-said').innerText(), /Map: Grimvale/);
  await picture(page, 'map-share-given', { check: 'map share', about: 'Aria ticked: has it, and the line saying where the map went' });
  const opened = await api(player.page, mapURL);
  assert.equal(opened.status, 200, 'the player still cannot open the given map');
  await player.go(`/campaigns/${cid}/entities/${hero}`);
  await player.page.locator('.hp-tile', { hasText: 'Map: Grimvale' }).first().waitFor();
  await player.page.locator('.hp-tile', { hasText: 'Map: Grimvale' }).first().scrollIntoViewIfNeeded();
  await picture(player.page, 'map-share-hero-items', { locator: player.page.locator('.hp-tile', { hasText: 'Map: Grimvale' }).first().locator('xpath=ancestor::section[1]'), check: 'map share', about: 'The given map in the hero’s Items and money panel, as the player sees it' });
  // Opening the handout unfolds its map over the page; closing it leaves the
  // map's preview at the top of the page, which unfolds it again.
  const tile = player.page.locator('.hp-tile', { hasText: 'Map: Grimvale' }).first();
  const handoutId = await tile.getAttribute('data-item-id');
  await tile.click();
  // On the sheet the map opens over the sheet itself, without leaving it.
  const sheetURL = player.page.url();
  await player.page.locator('.hp-detail:not([hidden])').getByRole('button', { name: 'Open map' }).click();
  await player.page.locator('.mf-focus #map-wrap').waitFor();
  assert.equal(player.page.url(), sheetURL, 'opening the map left the character sheet');
  await picture(player.page, 'map-share-sheet-unfolded', { check: 'map share', about: 'Open map on the character sheet unfolds the map over the sheet' });
  await player.page.getByRole('button', { name: 'Close map', exact: true }).click();
  await player.page.locator('.mf-focus').waitFor({ state: 'detached' });
  await player.go(`/campaigns/${cid}/entities/${handoutId}`);
  await player.page.locator('.mf-focus #map-wrap').waitFor();
  await picture(player.page, 'map-share-handout-unfolded', { check: 'map share', about: 'Opening Map: Grimvale unfolds the map over its page' });
  await player.page.getByRole('button', { name: 'Close map', exact: true }).click();
  await player.page.locator('.mf-focus').waitFor({ state: 'detached' });
  const preview = player.page.locator('.mp-preview[aria-label="Open map: Grimvale"]');
  await preview.waitFor();
  assert.ok(await preview.isVisible(), 'the map preview is not on the handout page');
  await picture(player.page, 'map-share-handout-page', { check: 'map share', about: 'The handout page after closing the map: the preview above its text' });
  await preview.click();
  await player.page.locator('.mf-focus #map-wrap').waitFor();
  await player.page.keyboard.press('Escape');

  // 3. Untick: taken back.
  posted = page.waitForResponse((r) => r.url().endsWith('/share') && r.request().method() === 'POST');
  await page.locator('.ms-row', { hasText: 'Aria' }).locator('input[type=checkbox]').uncheck();
  assert.equal((await posted).status(), 200);
  await page.locator('.ms-said', { hasText: 'Took the map back' }).waitFor();
  const after = await api(player.page, mapURL);
  assert.notEqual(after.status, 200, 'the player can still open a map taken back');
  owner.assertClean();

  // 4. No button for the player.
  const btnFrag = await api(player.page, `/campaigns/${cid}/armory/maps/${mapURL.split('/').pop()}/share-button`);
  assert.equal(String(btnFrag.body || '').includes('Share with players'), false, 'a player was offered the Share button');
});
