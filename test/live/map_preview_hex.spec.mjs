// map_preview_hex.spec.mjs — the framed map preview on a page, for a map with
// no picture.
//
// Covers: 1 (a hex map with no picture, given to a player's hero, previews on
// its "Map: <name>" page as its painted hexes, for the owner and the player),
// 2 (a map with no picture and no hexes previews as "Drawn on a blank sheet").
// Needs a person: the drawn hexes in each frame style and the dark theme.
//
// RUN: tools/live-checks.sh test/live/map_preview_hex.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, addMember, done, picture } from './_live.mjs';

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

async function importSketch(owner, cid, text) {
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, text);
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
}

async function giveFromMapPage(owner, cid, name, hero) {
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: new RegExp(name) }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  await page.getByText('Share with players').click();
  const posted = page.waitForResponse((r) => r.url().endsWith('/share') && r.request().method() === 'POST');
  await page.locator('.ms-row', { hasText: hero }).locator('input[type=checkbox]').check();
  assert.equal((await posted).status(), 200);
  await page.locator('.ms-row', { hasText: 'has it' }).waitFor();
}

// The handout's page, with the map that unfolds on arrival closed again.
async function handoutPage(p, cid, name) {
  const found = await p.api(`/campaigns/${cid}/entities/search?q=${encodeURIComponent(name)}`, { headers: { Accept: 'application/json' } });
  const list = Array.isArray(found.body) ? found.body : (found.body && (found.body.results || found.body.data)) || [];
  const hit = list.find((e) => (e.name || e.title) === 'Map: ' + name);
  assert.ok(hit, 'no handout page for ' + name + ': ' + JSON.stringify(found.body).slice(0, 300));
  await p.go(hit.url || `/campaigns/${cid}/entities/${hit.id}`);
  await p.page.locator('.mf-focus').waitFor();
  await p.page.getByRole('button', { name: 'Close map' }).click();
  await p.page.locator('.mf-focus').waitFor({ state: 'detached' });
}

const HEX = '---\nkind: hex-map\nname: Ashen Coast\nsize: 16 x 10\nreason: test\n---\n' +
  'fill water\nplains 2,1 to 12,7\nforest around 6,4 radius 2\nriver "Slow Run" 6,4 4,7 3,9\nroad 2,3 6,4 11,5\nplace "Harbor" 2,3: The only deep-water port.\n';
const BLANK = '---\nkind: map\nname: Bare Sheet\ngrid: 30 x 20\n---\npin "Oakhold" 5,13: The old keep.\n';

test('a picture-less map previews as its hexes, or as a drawn sheet', async () => {
  const owner = await person({ tag: 'hexprev', name: 'Hex Owner' });
  const player = await person({ tag: 'hexprevplayer', name: 'Rin Player' });
  const cid = await newCampaign(owner, 'Hex Preview Campaign');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, player, 'player');
  const hero = await newHero(owner, cid, 'Aria');
  await player.go(`/campaigns/${cid}`);
  const claim = await player.api(`/campaigns/${cid}/entities/${hero}/claim`, { method: 'POST' });
  assert.ok(claim.ok, 'the player could not claim Aria');

  await importSketch(owner, cid, HEX);
  await importSketch(owner, cid, BLANK);
  await giveFromMapPage(owner, cid, 'Ashen Coast', 'Aria');
  await giveFromMapPage(owner, cid, 'Bare Sheet', 'Aria');

  // 1. Hexes, for the owner and the player.
  for (const [who, p] of [['owner', owner], ['player', player]]) {
    await handoutPage(p, cid, 'Ashen Coast');
    const cv = p.page.locator('.mp-preview canvas.mp-art-hex');
    await cv.waitFor({ state: 'visible' });
    const painted = await cv.evaluate((c) => {
      const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
      const seen = new Set();
      for (let i = 0; i < d.length; i += 4 * 97) seen.add(d[i] >> 4 << 8 | d[i + 1] >> 4 << 4 | d[i + 2] >> 4);
      return { w: c.width, colours: seen.size };
    });
    assert.ok(painted.w > 0 && painted.colours > 4, `the ${who}'s preview drew no hexes: ${JSON.stringify(painted)}`);
    assert.equal(await p.page.locator('.mp-preview [data-mp-blank]').isVisible(), false, 'the blank line still shows over the hexes');
    await picture(p.page, `map-preview-hex-${who}`, { locator: p.page.locator('.mp-preview'), check: 'map preview', about: `A hex map with no picture, previewed on its page (${who})` });
  }

  // 2. No picture, no hexes.
  await handoutPage(owner, cid, 'Bare Sheet');
  await owner.page.locator('.mp-preview [data-mp-blank]', { hasText: 'Drawn on a blank sheet' }).waitFor();
  assert.equal(await owner.page.locator('.mp-preview canvas').count(), 0, 'a square-grid map got a hex canvas');
  await picture(owner.page, 'map-preview-blank', { locator: owner.page.locator('.mp-preview'), check: 'map preview', about: 'A map with no picture and no hexes' });
  owner.assertClean();
  player.assertClean();
});
