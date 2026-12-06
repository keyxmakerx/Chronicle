// map_roads.spec.mjs — a road through places on a map with no hexes.
//
// Covers: 1 (the owner picks Road in the Draw tools, clicks three pins in
// order and the last one again; the road is saved and selected, and its bar
// reads the places, the miles from the map's scale and the days on foot),
// 2 (naming it, turning it into a trail and hiding it from players are each
// saved, read back from the server), 3 (a Scribe is not sent the hidden road;
// shown again, they see it named on the map, and they can draw a road of
// their own), 4 (the AI's `road` block draws a sea lane through pins named
// in its body, and changes the road's kind). Players see a map only once it is given to their character,
// and the server's hiding of a hidden drawing is the same rule for them.
// Needs a person: dragging a stop on a real map picture, and the road's look
// in the dark theme.
//
// RUN: tools/live-checks.sh test/live/map_roads.spec.mjs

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

const SKETCH = '---\nkind: map\nname: Road Coast\ngrid: 40 x 26\n---\n' +
  'water "The sea" 0,0 to 40,4\n' +
  'pin "Oakhold" 5,13: The old keep.\npin "Millbrook" 20,16: A mill town.\npin "Harbor" 34,8: Ships to the isles.\n';

// Where a place is on screen, from the viewer's own conversion.
async function screenOf(page, name) {
  return page.evaluate((name) => {
    const ctx = window.chronicleMap;
    const pl = ctx.places().find((p) => p.name === name);
    const ll = L.latLng(ctx.imageH - (pl.y / 100) * ctx.imageH, (pl.x / 100) * ctx.imageW);
    const pt = ctx.map.latLngToContainerPoint(ll);
    const box = ctx.map.getContainer().getBoundingClientRect();
    return { x: box.left + pt.x, y: box.top + pt.y };
  }, name);
}

test('a road clicked through its places, named, made a trail and hidden from players', async () => {
  const owner = await person({ tag: 'roads', name: 'Road Owner' });
  const scribe = await person({ tag: 'roadscribe', name: 'Road Scribe' });
  const cid = await newCampaign(owner, 'Road Campaign');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, scribe, 'scribe');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, SKETCH);
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');

  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: /Road Coast/ }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  const mapURL = new URL(page.url()).pathname;
  // Half the map's width is 100 miles.
  const sc = await api(page, mapURL + '/measure', { method: 'PUT', body: { scale: { a: { x: 0, y: 50 }, b: { x: 50, y: 50 }, length: 100, unit: 'miles' } } });
  assert.equal(sc.status, 200, JSON.stringify(sc.body));

  // 1. Draw → Road, then the three pins and the last again.
  await owner.go(mapURL);
  await page.waitForFunction(() => window.chronicleMap && window.chronicleMap.draw && window.ChronicleMapRoads);
  await page.locator('[data-tool="draw"]').click();
  await page.locator('[data-shape="road"]').click();
  assert.match(await page.locator('#mp-hint').innerText(), /Click each place in order/);
  for (const name of ['Oakhold', 'Millbrook', 'Harbor']) {
    const p = await screenOf(page, name);
    await page.mouse.click(p.x + 3, p.y + 3);
  }
  const created = page.waitForResponse((r) => r.url().endsWith(mapURL + '/drawings') && r.request().method() === 'POST');
  const last = await screenOf(page, 'Harbor');
  await page.mouse.click(last.x + 3, last.y + 3);
  const res = await created;
  assert.equal(res.status(), 201, await res.text());
  const road = await res.json();
  assert.equal(road.drawing_type, 'road');
  assert.equal(road.points.length, 3);

  const bar = page.locator('.mp-shpbar');
  await bar.waitFor();
  const info = await bar.locator('.mp-shp-info').innerText();
  assert.match(info, /^Oakhold → Millbrook → Harbor · \d+ miles · about \d+½? days? on foot$/);
  await picture(page, 'road-selected', { check: 'roads', about: 'A road just clicked through three places, selected, with its bar' });

  // 2. Name, kind, hide: each saved.
  const put = () => page.waitForResponse((r) => r.url().includes('/drawings/' + road.id) && r.request().method() === 'PUT');
  let saving = put();
  const name = bar.getByLabel('Name');
  await name.fill("King's Road");
  await name.press('Enter');
  await saving;
  saving = put();
  await bar.locator('select').selectOption('trail');
  await saving;
  saving = put();
  await bar.getByLabel('Hide from players').check();
  await saving;
  const list = await api(page, mapURL + '/drawings');
  const back = list.body.find((d) => d.id === road.id);
  assert.equal(back.drawing_type, 'trail');
  assert.equal(back.text_content, "King's Road");
  assert.equal(back.visibility, 'dm_only');
  owner.assertClean();

  // 3. The Scribe is not sent it; shown again, they see it named and can
  // draw their own.
  await scribe.go(mapURL);
  const theirs = await api(scribe.page, mapURL + '/drawings');
  assert.equal(theirs.status, 200);
  assert.ok(!theirs.body.some((d) => d.id === road.id), 'a hidden road reached a Scribe');
  saving = put();
  await bar.getByLabel('Hide from players').uncheck();
  await saving;
  const sp = scribe.page;
  await scribe.go(mapURL);
  await sp.locator('.mp-road-lbl', { hasText: "King's Road" }).waitFor();
  assert.ok(await sp.locator('path.mp-road-trail').count(), 'the Scribe does not see the trail');
  await sp.waitForFunction(() => window.chronicleMap && window.chronicleMap.draw);
  await sp.locator('[data-tool="draw"]').click();
  await sp.locator('[data-shape="road"]').click();
  const a = await screenOf(sp, 'Millbrook');
  await sp.mouse.click(a.x + 3, a.y + 3);
  const b = await screenOf(sp, 'Oakhold');
  await sp.mouse.click(b.x + 3, b.y + 3);
  const made = sp.waitForResponse((r) => r.url().endsWith(mapURL + '/drawings') && r.request().method() === 'POST');
  await sp.keyboard.press('Enter');
  assert.equal((await made).status(), 201);
  await sp.locator('.mp-shpbar .mp-shp-info', { hasText: 'Millbrook → Oakhold' }).waitFor();
  await picture(sp, 'road-scribe-view', { check: 'roads', about: "The Scribe's view: King's Road as a trail, and their own road selected" });
  scribe.assertClean();

  // 4. The AI draws a road through pins by name, then changes one.
  await owner.go(`/campaigns/${cid}`);
  await pasteText(page, '---\nkind: road\nmap: Road Coast\nname: Isles Lane\nkind_of_road: sea lane\n---\nHarbor\n95,10\n');
  await form.waitFor();
  assert.match(await form.locator('.air-row').first().innerText(), /a sea lane on the Road Coast map through Harbor → 95,10/);
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  await page.locator('#ai-panel.is-open').waitFor({ state: 'detached' });
  await pasteText(page, "---\nkind: road\naction: update\nmap: Road Coast\nname: King's Road\nkind_of_road: road\n---\n");
  await form.waitFor();
  assert.match(await form.locator('.air-row').first().innerText(), /makes it a road/);
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Changed 1 of 1|Saved 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  const after = (await api(page, mapURL + '/drawings')).body;
  const lane = after.find((d) => d.text_content === 'Isles Lane');
  assert.ok(lane, 'the AI road was not made');
  assert.equal(lane.drawing_type, 'sea_lane');
  assert.equal(lane.points.length, 2);
  assert.equal(after.find((d) => d.id === road.id).drawing_type, 'road', 'the AI did not change the kind');
  await owner.go(mapURL);
  await page.locator('path.mp-road-sea_lane').waitFor();
  await picture(page, 'road-ai-lane', { check: 'roads', about: "King's Road back to a road, and the AI's Isles Lane out from Harbor" });
  owner.assertClean();
});
