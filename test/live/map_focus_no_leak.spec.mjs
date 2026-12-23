// map_focus_no_leak.spec.mjs — opening a held map over the character sheet and
// closing it again leaves nothing behind.
//
// Covers: a player opens a given hex-grid map over their character sheet and
// closes it six times; after the first round the page's element, listener and
// memory counts stay level. A message channel left open in the hex layer or a
// media-query listener left in the measure tool keeps every closed map alive,
// about 1,300 elements and 2.5 MB each time.
//
// RUN: tools/live-checks.sh test/live/map_focus_no_leak.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, addMember, done } from './_live.mjs';

after(done);

async function person(opts) {
  for (let i = 0; ; i++) {
    try { return await signedIn(opts); } catch (e) { if (i >= 2 || !/could not (register|sign in)/.test(e.message)) throw e; }
  }
}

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

test('a map opened and closed over the sheet is let go', async () => {
  const owner = await person({ tag: 'mfleak', name: 'Leak Owner' });
  const player = await person({ tag: 'mfleakp', name: 'Leak Player' });
  const cid = await newCampaign(owner, 'Leak Campaign');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, player, 'player');
  const hero = await newHero(owner, cid, 'Saa');
  await player.go(`/campaigns/${cid}`);
  assert.ok((await player.api(`/campaigns/${cid}/entities/${hero}/claim`, { method: 'POST' })).ok, 'the player could not claim the hero');

  const made = await owner.api(`/campaigns/${cid}/maps`, { method: 'POST', body: JSON.stringify({ name: 'Imix' }), headers: { 'Content-Type': 'application/json' } });
  assert.ok(made.ok, 'the map was not made: ' + JSON.stringify(made.body));
  const mid = made.body.id;
  const grid = await owner.api(`/campaigns/${cid}/maps/${mid}`, { method: 'PUT', body: JSON.stringify({ name: 'Imix', display_settings: { grid: { type: 'hex', size: 15 } } }), headers: { 'Content-Type': 'application/json' } });
  assert.ok(grid.ok, 'the hex grid was not set: ' + JSON.stringify(grid.body));
  await owner.go(`/campaigns/${cid}/maps/${mid}`);
  await owner.page.getByText('Share with players').click();
  const row = owner.page.locator('.ms-row', { hasText: 'Saa' });
  await row.locator('input[type=checkbox]').check();
  await owner.page.locator('.ms-row', { hasText: 'has it' }).waitFor();

  const { page } = player;
  await player.go(`/campaigns/${cid}/entities/${hero}`);
  await page.locator('[data-widget="entity-map"][data-viewer-url]').first().waitFor({ state: 'attached' });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  async function counts() {
    await cdp.send('HeapProfiler.collectGarbage');
    await page.waitForTimeout(200);
    await cdp.send('HeapProfiler.collectGarbage');
    const m = (await cdp.send('Performance.getMetrics')).metrics;
    const get = (n) => m.find((x) => x.name === n).value;
    return { nodes: get('Nodes'), listeners: get('JSEventListeners'), heap: get('JSHeapUsedSize') };
  }
  async function round() {
    // The sheet's Open map button calls the focus view this way.
    await page.evaluate(() => window.ChronicleMapFocus.open(document.querySelector('[data-widget="entity-map"][data-viewer-url]')));
    await page.locator('.mf-focus #map-wrap .leaflet-container').waitFor();
    await page.waitForTimeout(600);
    await page.getByRole('button', { name: 'Close map' }).click();
    await page.locator('.mf-focus').waitFor({ state: 'detached' });
  }
  // The first round loads the viewer's scripts, which stay; it sets the baseline.
  await round();
  const first = await counts();
  for (let i = 0; i < 5; i++) await round();
  const last = await counts();
  const grew = last.nodes - first.nodes;
  assert.ok(grew < 300, `closed maps are kept: ${grew} more elements after five more rounds (${first.nodes} → ${last.nodes})`);
  assert.ok(last.listeners - first.listeners < 40, `listeners piled up: ${first.listeners} → ${last.listeners}`);
  assert.ok(last.heap - first.heap < 5e6, `memory grew by ${((last.heap - first.heap) / 1e6).toFixed(1)} MB over five rounds`);
  player.assertClean();
});
