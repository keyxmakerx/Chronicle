// hex_land.spec.mjs — the land layout of the Realistic hexes.
//
// Covers: 1 (the Paint panel offers Gathered, the default, and Scattered only
// with the Realistic art; a switch redraws the map, is saved, survives a
// reload, and switching back draws the very same map again), 2 (naming a hex
// stores the name alone and changes no pixel of the land), 3 (painting a hex redraws its block exactly as
// a whole redraw would, soft edges included).
// Needs a person: how the land reads on a real map, and on a phone.
//
// RUN: tools/live-checks.sh test/live/hex_land.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person as signedIn, newCampaign, enableAddons, done, picture, api } from './_live.mjs';

after(done);

async function person(opts) {
  for (let i = 0; ; i++) {
    try { return await signedIn(opts); } catch (e) { if (i >= 2 || !/could not (register|sign in)/.test(e.message)) throw e; }
  }
}

const CREATE = '---\nkind: hex-map\nname: Land Coast\nsize: 12 x 8\nart: realistic\n---\n' +
  'fill plains\nforest 1,1 to 4,4\ndesert 7,1 to 10,3\nswamp 6,5 to 9,6\nroad 0,2 6,2 9,2\n';

// The art canvas once it has stopped changing: its pixels, so two views can
// be compared. A tile still being painted would change them.
async function artPixels(page) {
  let last = null;
  for (let i = 0, same = 0; i < 80; i++) {
    await page.waitForTimeout(300);
    const h = await page.evaluate(() => {
      const c = document.querySelector('canvas.mp-hexart');
      if (!c || !c.width) return null;
      const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
      window.__was = window.__art; window.__art = d;
      let n = 0;
      if (!window.__was || window.__was.length !== d.length) return -1;
      for (let k = 0; k < d.length; k++) if (d[k] !== window.__was[k]) n++;
      return n;
    });
    same = h === 0 ? same + 1 : 0;
    last = h;
    if (same >= 5) return;
  }
  assert.fail('the hexes never settled, last change ' + last);
}
const keep = (page, name) => page.evaluate((name) => { window[name] = window.__art; }, name);
// How many pixels differ by more than rounding from the kept picture.
const differ = (page, name) => page.evaluate((name) => {
  const a = window[name], b = window.__art; let n = 0;
  for (let i = 0; i < a.length; i += 4) if (Math.max(Math.abs(a[i] - b[i]), Math.abs(a[i + 1] - b[i + 1]), Math.abs(a[i + 2] - b[i + 2])) > 6) n++;
  return n;
}, name);

test('land gathers by default, a map can go back, and names and strokes keep the picture', async () => {
  const owner = await person({ tag: 'hexland', name: 'Hex Land Owner' });
  const cid = await newCampaign(owner, 'Hex Land Campaign');
  await enableAddons(owner, cid, '*');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await page.evaluate((text) => {
    const dt = new DataTransfer();
    dt.setData('text/plain', text);
    document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
  }, CREATE);
  const form = page.locator('#ai-panel form.air');
  await form.waitFor();
  await form.getByRole('button', { name: 'Apply' }).click();
  await page.getByText(/Import complete|Made 1 of 1/).first().waitFor();
  await page.keyboard.press('Escape');
  await owner.go(`/campaigns/${cid}/maps`);
  await page.getByRole('link', { name: /Land Coast/ }).first().click();
  await page.waitForURL(/\/maps\/[^/?#]+$/);
  const mapURL = new URL(page.url()).pathname;
  const hexes = async () => (await api(page, mapURL + '/hexes')).body;
  const paint = async () => {
    await page.waitForFunction(() => window.ChronicleMapHexes);
    await page.locator('[data-tool="hex"]').first().click();
    await page.locator('[data-hm="paint"]').click();
  };

  // 1. The switch.
  await owner.go(mapURL);
  await paint();
  const chip = (l) => page.locator(`[data-land="${l}"]`);
  await chip('gathered').waitFor();
  assert.equal(await chip('gathered').getAttribute('aria-pressed'), 'true');
  assert.equal((await hexes()).land, 'gathered');
  await artPixels(page);
  await keep(page, '__gathered');
  await picture(page, 'hex-land-gathered', { check: 'hex land', about: 'Gathered land with soft edges, and the Land switch in Paint' });
  const saved = () => page.waitForResponse((r) => r.url().endsWith('/hexes/layer') && r.request().method() === 'PUT');
  let put = saved();
  await chip('scattered').click();
  assert.equal((await put).status(), 200);
  await artPixels(page);
  assert.ok(await differ(page, '__gathered') > 5000, 'Scattered drew the same map');
  assert.equal((await hexes()).land, 'scattered');
  await owner.go(mapURL);
  await paint();
  assert.equal(await chip('scattered').getAttribute('aria-pressed'), 'true', 'the layout did not survive a reload');
  put = saved();
  await chip('gathered').click();
  await put;
  await artPixels(page);
  await keep(page, '__gathered');
  await page.locator('[data-art="detailed"]').click();
  await chip('gathered').waitFor({ state: 'detached' });
  await page.locator('[data-art="real"]').click();
  await artPixels(page);
  assert.ok(await differ(page, '__gathered') < 50, 'switching back drew another map');

  // Where hex (col, row) is on screen.
  const at = (col, row) => page.evaluate(([col, row]) => {
    const ctx = window.chronicleMap, L2 = ctx.hexes.measureInfo().layout, c = window.ChronicleMapHexes.math.center(L2.geo, col, row);
    const x = L2.xf.x + c[0] * L2.xf.s, y = L2.xf.y + c[1] * L2.xf.s;
    const pt = ctx.map.latLngToContainerPoint(L.latLng(ctx.imageH - y, x)), box = ctx.map.getContainer().getBoundingClientRect();
    return { x: box.left + pt.x, y: box.top + pt.y };
  }, [col, row]);
  const cellOf = async (c, r) => (await hexes()).cells.find((x) => x.col === c && x.row === r);

  // 2. Naming a hex stores the name alone and leaves the land as it is. The hex
  // shows a second take, which a stored piece number could not bring back.
  const [hc, hr] = await page.evaluate(() => {
    const A = window.ChronicleHexArt;
    for (let r = 2; r < 5; r++) for (let c = 5; c < 7; c++) if (A.landPiece('plains', c, r) >= A.TAKE) return [c, r];
    return [5, 3];
  });
  await page.locator('[data-hm="look"]').click();
  let p = await at(hc, hr);
  await page.mouse.click(p.x, p.y);
  const patched = page.waitForResponse((r) => r.url().endsWith('/hexes/cells') && r.request().method() === 'PATCH');
  await page.locator('#mp-hx-name').fill('Elm Hollow');
  await page.locator('#mp-hx-name').blur();
  await patched;
  const named = await cellOf(hc, hr);
  assert.equal(named.name, 'Elm Hollow');
  assert.equal(named.piece, null, 'naming the hex stored a piece');
  await artPixels(page);
  assert.ok(await differ(page, '__gathered') < 50, 'the name changed the land');

  // 3. One painted hex redraws only its block; a reload draws the lot.
  await page.locator('[data-hm="paint"]').click();
  await page.locator('[data-ter="desert"]').first().click();
  p = await at(6, 4);
  const stroke = page.waitForResponse((r) => r.url().endsWith('/hexes/cells') && r.request().method() === 'PATCH');
  await page.mouse.click(p.x, p.y);
  await stroke;
  assert.equal((await cellOf(6, 4)).terrain, 'desert');
  await page.mouse.move(p.x + 1, p.y);
  await artPixels(page);
  await keep(page, '__block');
  assert.ok(await differ(page, '__gathered') > 200, 'the stroke drew nothing');
  await page.evaluate(() => window.chronicleMap.map.fire('moveend'));   // a whole redraw of the same view
  await artPixels(page);
  const off = await differ(page, '__block');
  assert.ok(off < 50, 'a whole redraw differs from the painted block in ' + off + ' pixels');
  owner.assertClean();
});
