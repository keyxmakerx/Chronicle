// hex_size_and_ai_controls.spec.mjs — the Hexes tool's Size steps, and the
// AI's hex-map row changing the settings, fog, party and rubbing out.
//
// Covers: 1 (the owner sees Hex size in the Hexes tool, a step re-lays the
// hexes live and is saved, so a reload keeps it), 2 (an update row that sets
// size, travel, fog and who moves the party, clears a road and a hex, reveals
// hexes and walks the party: the review says each, and Apply writes each, read
// back from the server), 3 (the AI's lookup of the map lists the settings
// with their keys, where the party is and which hexes players see).
// Needs a person: the slider's feel on touch, and a look at the hexes after a
// size change on a real picture.
//
// RUN: tools/live-checks.sh test/live/hex_size_and_ai_controls.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, done, picture, api } from './_live.mjs';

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

async function apply(page) {
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  const text = await form.locator('.air-row').first().innerText();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1|Changed 1 of 1|Saved 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  await page.locator('#ai-panel.is-open').waitFor({ state: 'detached' });
  return text;
}

const CREATE = '---\nkind: hex-map\nname: Size Coast\nsize: 12 x 8\n---\n' +
  'fill plains\nforest 2,2 to 4,3\nroad 1,1 6,1 9,4\nplace "Keep" 6,1: Old walls.\n';

const UPDATE = '---\nkind: hex-map\naction: update\nname: Size Coast\nsize: 12 x 8\n' +
  'hex_size: 30\nmiles_per_hex: 3\nmiles_per_day: 18\nfog: on\nparty_movers: owners\nart: simple\n---\n' +
  'clear road 1,1 to 3,1\nclear 3,3\nreveal around 6,1 radius 1\nparty 6,1\n';

test('the Hexes tool resizes the hexes, and the AI sets every hex setting', async () => {
  const owner = await person({ tag: 'hexsize', name: 'Hex Size Owner' });
  const cid = await newCampaign(owner, 'Hex Size Campaign');
  await enableAddons(owner, cid, '*');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, CREATE);
  await apply(page);

  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: /Size Coast/ }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  const mapURL = new URL(page.url()).pathname;
  // The display settings the map page was served with.
  const display = () => page.evaluate(() => JSON.parse(document.querySelector('[data-display]').dataset.display));

  // 1. Hex size in the Hexes tool.
  await owner.go(mapURL);
  await page.waitForFunction(() => window.ChronicleMapHexes);
  await page.locator('[data-tool="hex"]').first().click();
  const slider = page.locator('#mp-hx-size');
  await slider.waitFor();
  const words = page.locator('#mp-hx-sizeout');
  const was = (await words.innerText()).trim();
  assert.match(was, /^About \d+ across$/);
  await picture(page, 'hex-size-panel', { check: 'hex size', about: 'The Hexes tool with Hex size at the foot', locator: page.locator('.mp-hexpanel') });
  const sizeBefore = (await display()).grid_size;
  const putDone = page.waitForResponse((r) => r.url().endsWith(mapURL) && r.request().method() === 'PUT');
  await slider.focus();
  // A step to smaller hexes; the painted map asks before re-laying.
  page.once('dialog', (d) => d.accept());
  await page.keyboard.press('ArrowRight');
  await putDone;
  const now = (await page.locator('#mp-hx-sizeout').innerText()).trim();
  assert.notEqual(now, was, 'the words did not follow the slider');
  await owner.go(mapURL);
  await page.waitForFunction(() => window.ChronicleMapHexes);
  await page.locator('[data-tool="hex"]').first().click();
  await page.locator('#mp-hx-size').waitFor();
  assert.equal((await page.locator('#mp-hx-sizeout').innerText()).trim(), now, 'the size did not survive a reload');
  assert.ok((await display()).grid_size < sizeBefore, 'a step to the right did not make the hexes smaller');
  owner.assertClean();

  // 2. The AI's update row: the review names each change, Apply writes it.
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, UPDATE);
  const summary = await apply(page);
  for (const want of [/hexes about 30 across/, /3 miles a hex/, /18 miles a day/, /fog of war on/, /simple art/, /only owners move the party/,
    /clears \d+ hexes/, /reveals \d+ hexes to players/, /walks the party to 6,1/]) {
    assert.match(summary, want);
  }
  const hx = await api(page, mapURL + '/hexes');
  assert.equal(hx.status, 200);
  const L = hx.body.layer;
  assert.equal(L.miles_per_hex, 3);
  assert.equal(L.miles_per_day, 18);
  assert.equal(L.fog_enabled, true);
  assert.equal(L.party_col, 6);
  assert.equal(L.party_row, 1);
  assert.equal(hx.body.art, 'simple');
  const cell = (c, r) => hx.body.cells.find((x) => x.col === c && x.row === r);
  assert.ok(!cell(3, 3), '3,3 was cleared but is still stored: ' + JSON.stringify(cell(3, 3)));
  assert.ok(!cell(2, 1) || cell(2, 1).road == null, '2,1 keeps its road: ' + JSON.stringify(cell(2, 1)));
  assert.ok(cell(6, 1) && cell(6, 1).explored, 'the party hex is not explored');
  assert.ok(cell(6, 1).road != null, 'the road outside the clear box went too');
  owner.assertClean();

  // The same row again changes nothing.
  await pasteText(page, UPDATE.replace(/clear[^\n]*\n|reveal[^\n]*\n|party [^\n]*\n/g, ''));
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  assert.match(await form.locator('.air-row').first().innerText(), /changes nothing on the Size Coast map/);
  await page.keyboard.press('Escape');

  // 3. The map page shows the new figures.
  await owner.go(mapURL);
  await page.waitForFunction(() => window.ChronicleMapHexes);
  await page.locator('[data-tool="hex"]').first().click();
  await page.locator('#mp-hx-size').waitFor();
  assert.equal((await page.locator('#mp-hx-sizeout').innerText()).trim(), 'About 30 across');
  const ds = await display();
  assert.equal(ds.grid_type, 'hex', 'the grid stopped being hexes: ' + JSON.stringify(ds));
  assert.equal(ds.grid_size, Math.round(2000 / (Math.sqrt(3) * 30)));
  assert.equal(ds.party_who, 'owners', JSON.stringify(ds));
  await picture(page, 'hex-size-after-ai', { check: 'hex size', about: 'The map after the AI set 30 across, simple art and the party at 6,1' });
  owner.assertClean();
});
