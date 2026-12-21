// token_state_looks.spec.mjs — a player's look for a state: the Director puts
// a transformation on the player's hero, the player makes a look for it on the
// Hero stage, and the hover card's token follows it while the state is on and
// goes back when it comes off. A look never changes the everyday token.
//
// RUN: tools/live-checks.sh test/live/token_state_looks.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, done, picture } from './_live.mjs';

after(done);
const JSON_HEADERS = { 'Content-Type': 'application/json', Accept: 'application/json' };
const j = (who, url, method, body) => who.api(url, { method, body: body === undefined ? undefined : JSON.stringify(body), headers: JSON_HEADERS });

async function givePicture(owner, cid, eid) {
  return owner.page.evaluate(async ({ cid, eid }) => {
    const c = document.createElement('canvas'); c.width = c.height = 400;
    const x = c.getContext('2d');
    x.fillStyle = '#2b3a55'; x.fillRect(0, 0, 400, 400);
    x.fillStyle = '#d8a657'; x.beginPath(); x.arc(200, 170, 110, 0, 7); x.fill();
    const blob = await new Promise((r) => c.toBlob(r, 'image/png'));
    const fd = new FormData(); fd.append('file', blob, 'tyne.png'); fd.append('usage_type', 'entity_image'); fd.append('campaign_id', cid); fd.append('entity_id', eid);
    const media = await (await Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd })).json();
    const set = await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/image`, { method: 'PUT', body: { image_path: media.id } });
    const field = await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/field-overrides`, { method: 'PUT', body: { added: [{ key: 'token_image', label: 'Token picture', type: 'string', section: 'Appearance' }] } });
    return [set.status, field.status];
  }, { cid, eid });
}

test('a look for a state follows the state on the hover card, and the everyday token stays', async () => {
  const owner = await person({ tag: 'dir', name: 'Mara Vell' });
  const player = await person({ tag: 'ply', name: 'Tyne Player' });
  const cid = await newCampaign(owner, 'State Looks');
  await addMember(owner, cid, player, 'player');
  await enableAddons(owner, cid, '*');
  const eid = await newPage(owner, cid, 'Character', 'Tyne');
  assert.ok((await j(owner, `/campaigns/${cid}/entities/bulk-visibility`, 'POST', { entity_ids: [eid], private: false })).ok);
  assert.ok((await owner.api(`/campaigns/${cid}/characters/playable`, { method: 'POST', form: { entity_id: eid, playable: '1' } })).ok);
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  assert.deepEqual(await givePicture(owner, cid, eid), [200, 200]);
  const claim = await player.api(`/campaigns/${cid}/entities/${eid}/claim`, { method: 'POST' });
  assert.ok(claim.ok, 'the player could not claim Tyne: ' + JSON.stringify(claim.body));

  // The Director puts a transformation on Tyne.
  const layer = await j(owner, `/campaigns/${cid}/pages/${eid}/layers`, 'POST', { name: 'Lycanthrope', changes: [{ field: 'notes', op: 'set', value: 'Bitten.' }] });
  assert.ok(layer.ok, 'the layer was not put on: ' + JSON.stringify(layer.body));

  // The player makes the everyday token, then a look for the state.
  const page = player.page;
  await player.go(`/campaigns/${cid}/entities/${eid}`);
  await page.locator('.fx-pic').hover();
  await page.getByRole('button', { name: /^Open the editor for/ }).click();
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  await page.locator('[data-hs-done]').click();
  await page.locator('[data-hs-reveal]:not([hidden])').waitFor({ timeout: 60000 });
  await page.locator('[data-hs-again]').click();
  await page.locator('[data-hs-states]').click();
  await page.locator('[data-hs-lookfor="0"]').waitFor();
  await picture(page, 'hero-stage-looks-for-states', { check: '#3126', about: 'Looks for states on the Hero stage, one state on the page', mask: [] });
  await page.locator('[data-hs-lookfor="0"]').click();
  await page.locator('.hs.is-lookmode').waitFor();
  await page.locator('[data-hs-lookname]').fill('Wolf form');
  await page.locator('[data-hs-tiles] .hs-tile:not([aria-selected="true"])').nth(1).click();
  await picture(page, 'hero-stage-making-a-look', { check: '#3126', about: 'Making the look for while Lycanthrope is on', mask: [] });
  await page.locator('[data-hs-done]').click();
  await page.getByText('While Lycanthrope is on, the token shows Wolf form.').waitFor({ timeout: 60000 });
  await page.locator('[data-hs-close]').first().click();

  const fields = (await j(player, `/campaigns/${cid}/entities/${eid}/fields`, 'GET')).body.fields_data;
  const everyday = fields.token_image, wolf = fields.token_looks[0].token_image;
  assert.ok(everyday && wolf && everyday !== wolf, 'the look and the everyday token are not two pictures');
  assert.equal(fields.token_looks[0].state, 'name:lycanthrope');

  let n = 0;
  const tokenPath = async (who) => ((await j(who, `/campaigns/${cid}/entities/${eid}/preview?n=${n++}`, 'GET')).body.token_path || '').split('?')[0];
  assert.equal(await tokenPath(player), '/media/' + wolf, 'the hover card does not show the look while the state is on');
  assert.equal(await tokenPath(owner), '/media/' + wolf);

  // Off again: back to the everyday token.
  const lid = layer.body.id;
  assert.ok((await j(owner, `/campaigns/${cid}/layers/${lid}`, 'DELETE')).ok);
  assert.equal(await tokenPath(player), '/media/' + everyday, 'the token did not go back when the state came off');
  owner.assertClean();
  player.assertClean();
});
