// map_codm_pins.spec.mjs — a co-DM who joined as a player sees hidden pins.
//
// Covers: the map viewer draws a pin hidden from players for a co-DM, and not
// for a Scribe, who is never sent it.
//
// RUN: tools/live-checks.sh test/live/map_codm_pins.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, addMember, done } from './_live.mjs';

after(done);

test('a hidden pin is on the map for a co-DM and not for a Scribe', async () => {
  const owner = await person({ tag: 'pinown', name: 'Pin Owner' });
  const codm = await person({ tag: 'pincodm', name: 'Pin Co-DM' });
  const scribe = await person({ tag: 'pinscribe', name: 'Pin Scribe' });
  const cid = await newCampaign(owner, 'Co-DM pins');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, codm, 'player');
  await addMember(owner, cid, scribe, 'scribe');
  const C = `/campaigns/${cid}`;
  await codm.go(C);
  const codmId = await codm.page.evaluate(() => document.querySelector('[data-user-id]').getAttribute('data-user-id'));
  await owner.go(C);
  const json = (method, body) => ({ method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  assert.ok((await owner.api(`${C}/dm-grants`, json('PUT', { user_ids: [codmId] }))).ok);
  const map = await owner.api(`${C}/maps`, json('POST', { name: 'Vault', image_width: 1000, image_height: 800 }));
  assert.ok(map.ok, 'making the map answered ' + map.status);
  const path = `${C}/maps/${map.body.id}`;
  assert.ok((await owner.api(`${path}/markers`, json('POST', { name: 'Secret door', x: 50, y: 50, visibility: 'dm_only' }))).ok);

  await codm.go(path);
  await codm.page.locator('.leaflet-marker-icon').first().waitFor();
  await scribe.go(path);
  await scribe.page.locator('.leaflet-container').waitFor();
  await scribe.page.waitForTimeout(1500);
  assert.equal(await scribe.page.locator('.leaflet-marker-icon').count(), 0, 'a Scribe was shown a hidden pin');
  codm.assertClean();
  scribe.assertClean();
});
