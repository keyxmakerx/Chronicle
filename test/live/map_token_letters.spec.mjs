// map_token_letters.spec.mjs — tokens on the home's full map, for a player who
// may not open a token's picture.
//
// Covers: 1 (a token whose page's layout keeps the picture for the Director,
// and a token whose page is hidden, each show the token's letter to a player,
// and the picture to the owner), 2 (a picture the player may open still draws),
// 3 (once the Director shows the picture again, the player's next visit has it;
// this waits out the minute the server remembers an answer).
// Needs a person: nothing.
//
// RUN: tools/live-checks.sh test/live/map_token_letters.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, addMember, newPage, done, picture } from './_live.mjs';

after(done);

const ok = (r, what) => { assert.ok(r.ok, `${what} answered ${r.status}: ${JSON.stringify(r.body).slice(0, 200)}`); return r.body; };

// Each picture is a different colour: the same bytes twice would be one file.
async function upload(owner, cid, colour) {
  return owner.page.evaluate(async ({ cid, colour }) => {
    const c = document.createElement('canvas');
    c.width = c.height = 64;
    const g = c.getContext('2d');
    g.fillStyle = colour;
    g.fillRect(0, 0, 64, 64);
    const form = new FormData();
    form.append('campaign_id', cid); form.append('usage_type', 'entity_image');
    form.append('file', await new Promise((r) => c.toBlob(r, 'image/png')), 'token.png');
    return (await (await Chronicle.apiFetch('/media/upload', { method: 'POST', body: form })).json()).id;
  }, { cid, colour });
}

// What each token on the home map shows, by where it stands from the left.
async function tokens(who, cid) {
  await who.go(`/campaigns/${cid}`);
  await who.page.waitForFunction(() => {
    const all = [...document.querySelectorAll('.chronicle-token')];
    return all.length === 3 && all.every((t) => t.tagName !== 'IMG' || (t.complete && t.naturalWidth && getComputedStyle(t).visibility === 'visible'));
  });
  return who.page.evaluate(() => [...document.querySelectorAll('.chronicle-token')]
    .sort((a, b) => a.getBoundingClientRect().x - b.getBoundingClientRect().x)
    .map((t) => (t.tagName === 'IMG' ? 'picture' : t.textContent)));
}

test('a player sees a token\'s letter where its picture is not for them', { timeout: 300000 }, async () => {
  const owner = await person({ tag: 'tokletter', name: 'Token Owner' });
  const player = await person({ tag: 'tokletterp', name: 'Token Player' });
  const cid = await newCampaign(owner, 'Token letters');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, player, 'player');
  const C = `/campaigns/${cid}`;

  const page = async (category, name, colour, hidden) => {
    const id = await newPage(owner, cid, category, name);
    const pic = await upload(owner, cid, colour);
    ok(await owner.api(`${C}/entities/${id}/image`, { method: 'PUT', body: { image_path: pic } }), 'the page picture');
    ok(await owner.api(`${C}/entities/${id}/permissions`, { method: 'PUT', body: { visibility: 'default', is_private: hidden, permissions: [] } }), 'who sees the page');
    return { id, name, pic };
  };
  const shown = await page('character', 'Ada', '#2255aa', false);
  const kept = await page('location', 'Brindle', '#aa3322', false);
  const secret = await page('character', 'Corvin', '#228844', true);

  await owner.go(`${C}/entities/new`);
  const place = await owner.page.locator('select#entity_type_id').evaluate((el) => [...el.options].find((o) => /location/i.test(o.textContent)).value);
  const layout = (visibility) => owner.api(`${C}/entity-types/${place}/layout`, { method: 'PUT', body: { layout: { rows: [{ id: 'r1', columns: [{ id: 'c1', width: 12, blocks: [
    { id: 'b1', type: 'title' }, { id: 'b2', type: 'image', config: { visibility } },
  ] }] }] } } });
  ok(await layout('dm_only'), 'keeping the picture');

  const map = ok(await owner.api(`${C}/maps`, { method: 'POST', body: { name: 'Vault', image_width: 1000, image_height: 600 } }), 'the map');
  let x = 25;
  for (const p of [shown, kept, secret]) {
    ok(await owner.api(`${C}/maps/${map.id}/tokens`, { method: 'POST', body: { name: p.name, entity_id: p.id, image_path: `/media/${p.pic}`, x, y: 50, width: 1, height: 1, scale: 1 } }), 'a token');
    x += 25;
  }
  const home = { rows: [{ id: 'h1', columns: [{ id: 'h2', width: 12, blocks: [{ id: 'h3', type: 'map_full', config: { map_id: map.id } }] }] }] };
  for (const role of ['default', 'player']) ok(await owner.api(`${C}/dashboard-layout?role=${role}`, { method: 'PUT', body: home }), 'the home');

  // Players see a map once a character of theirs holds it.
  ok(await owner.api(`${C}/characters/playable`, { method: 'POST', form: { entity_id: shown.id, playable: '1' } }), 'a playable character');
  await player.go(C);
  ok(await player.api(`${C}/entities/${shown.id}/claim`, { method: 'POST' }), 'the claim');
  await owner.go(`${C}/maps/${map.id}`);
  await owner.page.getByText('Share with players').click();
  const given = owner.page.waitForResponse((r) => r.url().endsWith('/share') && r.request().method() === 'POST');
  await owner.page.locator('.ms-row', { hasText: 'Ada' }).locator('input[type=checkbox]').check();
  assert.equal((await given).status(), 200);

  assert.deepEqual(await tokens(owner, cid), ['picture', 'picture', 'picture']);
  assert.deepEqual(await tokens(player, cid), ['picture', 'B', 'C']);
  await picture(player.page, 'map-token-letters');

  ok(await layout('everyone'), 'showing the picture');
  await new Promise((r) => setTimeout(r, 61000));
  assert.deepEqual(await tokens(player, cid), ['picture', 'picture', 'C']);
});
