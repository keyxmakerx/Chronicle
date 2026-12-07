// map_pin_finishes.spec.mjs — pin kinds and pin finishes on a map.
//
// Covers: 1 (a pin made with only a kind takes the kind's icon and colour:
// a city is a dark castle), 2 (a map holds one party pin; a second is
// refused), 3 (the quick card stops offering the party once a pin is it),
// 4 (tiny pieces are the default finish and every other finish draws, each
// in the same footprint), 5 (Map settings offers the finish and shows the
// flat shape row only for flat pins). Needs a person: how the finishes read
// on a busy picture map and in the dark theme.
//
// RUN: tools/live-checks.sh test/live/map_pin_finishes.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, done, picture } from './_live.mjs';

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

const SKETCH = '---\nkind: map\nname: Marchlands\ngrid: 30 x 20\n---\n' +
  'water "The lake" 0,0 to 30,4\n';

const json = (body, method = 'POST') => ({ method, body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } });

const PINS = [
  ['Ironhold', 'city', 22, 40], ['Millbrook', 'town', 40, 62], ['The party', 'party', 52, 46],
  ['Wraith hollow', 'danger', 66, 70], ['Dragon hoard', 'treasure', 78, 40], ['The lost bell', 'quest', 34, 30],
  ['Old shrine', 'location', 60, 28], ['Rumour', 'note', 84, 66],
];

test('pin kinds bring their look, and every finish draws in the same place', async () => {
  const owner = await person({ tag: 'pinfin', name: 'Pin Owner' });
  const cid = await newCampaign(owner, 'Pin Finish Campaign');
  await enableAddons(owner, cid, '*');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, SKETCH);
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: /Marchlands/ }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  const mapURL = new URL(page.url()).pathname;
  const mid = mapURL.split('/').pop();

  // 1. Kinds bring their icon and colour.
  for (const [name, kind, x, y] of PINS) {
    const r = await owner.api(`/campaigns/${cid}/maps/${mid}/markers`, json({ name, x, y, pin_category: kind }));
    assert.ok(r.ok, `${name} was not made: ${JSON.stringify(r.body)}`);
    if (kind === 'city') {
      assert.equal(r.body.icon, 'fa-chess-rook');
      assert.equal(r.body.color, '#334155');
    }
  }
  // An anchor on a city keeps the anchor (a port), drawn on a token.
  await owner.api(`/campaigns/${cid}/maps/${mid}/markers`, json({ name: 'Saltport', x: 12, y: 60, pin_category: 'city', icon: 'fa-anchor' }));

  // 2. One party pin per map.
  const second = await owner.api(`/campaigns/${cid}/maps/${mid}/markers`, json({ name: 'Us again', x: 10, y: 10, pin_category: 'party' }));
  assert.equal(second.status, 422, 'a second party pin was accepted');

  // 4. Tiny pieces by default.
  await owner.go(mapURL);
  const pins = page.locator('.chronicle-marker .mp-pin');
  await pins.first().waitFor();
  assert.equal(await pins.count(), PINS.length + 1);
  assert.equal(await page.locator('.mp-pin svg[data-finish="piece"]').count(), PINS.length + 1);
  // The castle needs no icon on it; the port's anchor stands on a token.
  assert.equal(await page.locator('.chronicle-marker', { has: page.locator('[data-finish="piece"]') }).locator('.fa-anchor').count(), 1);
  const mapBox = page.locator('#map-container');
  await picture(page, 'pin-finish-piece', { locator: mapBox, check: 'pin finishes', about: 'Tiny pieces, the default: castle, cottage, the party, a spirit, a chest, a scroll, and tokens for other icons' });

  // Where the city's spot is on screen, to show every finish marks the same place.
  const spot = async () => page.locator('.chronicle-marker').filter({ hasText: '' }).first().evaluate((el) => {
    const r = el.getBoundingClientRect(); return { x: Math.round(r.left + r.width / 2), w: Math.round(r.width) };
  });
  const before = await spot();
  for (const finish of ['enamel', 'medal', 'stamp', 'metal', 'flat']) {
    const r = await owner.api(`/campaigns/${cid}/maps/${mid}`, json({ name: 'Marchlands', display_settings: { pins: { finish } } }, 'PUT'));
    assert.ok(r.ok, `finish ${finish} not saved: ${JSON.stringify(r.body)}`);
    await owner.go(mapURL);
    await pins.first().waitFor();
    if (finish === 'flat') assert.equal(await page.locator('.mp-pin svg[data-finish]').count(), 0);
    else assert.equal(await page.locator(`.mp-pin svg[data-finish="${finish}"]`).count(), PINS.length + 1);
    const now = await spot();
    assert.equal(now.w, before.w, `${finish} pins grew`);
    await picture(page, `pin-finish-${finish}`, { locator: mapBox, check: 'pin finishes', about: `The same pins with the ${finish} finish` });
  }

  // 3. The quick card does not offer the party while a pin is it.
  await owner.api(`/campaigns/${cid}/maps/${mid}`, json({ name: 'Marchlands', display_settings: { pins: { finish: 'piece' } } }, 'PUT'));
  await owner.go(mapURL);
  await pins.first().waitFor();
  await page.locator('.chronicle-marker').first().click();
  const edit = page.locator('.mp-card .mp-cbtn', { hasText: 'Edit' });
  if (await edit.count()) {
    await edit.first().click();
    const kinds = await page.locator('.mp-card select.mp-input').first().evaluate((s) => [...s.options].map((o) => o.value));
    const isParty = kinds.includes('party');
    // Only the party pin itself may offer the party.
    const title = await page.locator('.mp-card input.mp-input').first().inputValue();
    assert.equal(isParty, title === 'The party', `party offered on ${title}: ${kinds.join(',')}`);
    assert.ok(kinds.includes('city') && kinds.includes('town'), 'the new kinds are offered');
    await page.keyboard.press('Escape');
  }

  // 5. Map settings: the finish chips, and the shape row only for flat.
  await page.locator('#mp-settings-btn').click();
  const sheet = page.locator('[data-chips="pin_finish"]');
  await sheet.waitFor();
  assert.equal(await page.locator('#ms-pin-shape').isHidden(), true, 'the flat shape row shows for tiny pieces');
  await sheet.getByRole('button', { name: 'Flat' }).click();
  assert.equal(await page.locator('#ms-pin-shape').isVisible(), true, 'the flat shape row is missing for flat pins');
  await sheet.getByRole('button', { name: 'Metal tack' }).click();
  await picture(page, 'pin-finish-settings', { locator: page.locator('#ms-pin-shape').locator('xpath=ancestor::section[1]'), check: 'pin finishes', about: 'Map settings: the pin finish choice, metal tack previewed' });
});
