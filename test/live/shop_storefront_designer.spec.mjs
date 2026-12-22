// shop_storefront_designer.spec.mjs — the storefront designer on the Shops
// street: a saved classic front and a drawn building still draw as before, a
// front built from a starting point saves and draws on the street, and the
// shop with a drawn building can switch to a copy it can change.
//
// RUN: tools/live-checks.sh test/live/shop_storefront_designer.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, newPage, done, picture } from './_live.mjs';

after(done);

const CLASSIC = { style: 'stone', colour: '#8d9098', trim: '#7a1f2b', awning: 'stripe', awningColour: '#2f5d50', sign: 'board',
  wares: ['sword', 'shield'], lamp: true, closed: 'shutters' };

test('the storefront designer builds a front from parts and keeps old fronts', async () => {
  const gm = await person({ tag: 'storefront-gm' });
  const cid = await newCampaign(gm, 'Storefronts');
  await enableAddons(gm, cid, ['armory']);
  const ids = {};
  for (const name of ['Iron & Oak', 'Quiet Foundry Wares', 'The Gilded Kettle']) ids[name] = await newPage(gm, cid, 'Shop', name);

  // Fronts saved before the designer: a classic one and a drawn building.
  const put = (id, body) => gm.api(`/campaigns/${cid}/armory/shops/${id}/front`, { method: 'PUT', body });
  assert.ok((await put(ids['Iron & Oak'], CLASSIC)).ok);
  assert.ok((await put(ids['Quiet Foundry Wares'], { ...CLASSIC, facade: 'quiet-foundry' })).ok);
  const before = (await gm.api(`/campaigns/${cid}/armory/shops/street`)).body;

  // The street is the Shops category's home.
  const types = (await gm.api(`/campaigns/${cid}/entities/types`)).body;
  const list = Array.isArray(types) ? types : (types.data || types.types || []);
  const shopType = list.find((t) => /shop/i.test(t.name || t.Name || ''));
  assert.ok(shopType, 'no Shops category: ' + JSON.stringify(types).slice(0, 300));
  const slug = shopType.slug || shopType.Slug;
  await gm.go(`/campaigns/${cid}/${slug}`);
  const street = gm.page.locator('[data-widget="shop_street"]');
  await street.locator('.ss-lot').first().waitFor();
  await picture(gm.page, 'storefront-street-before', { locator: street });

  // Open the designer on the third shop and start from the Bridgekeeper's Kitchen.
  await gm.page.locator(`[data-dress="${ids['The Gilded Kettle']}"]`).click();
  const card = gm.page.locator('.ss-card');
  await card.locator('.ss-start').first().waitFor();
  assert.equal(await card.locator('.ss-start').count(), 19, 'the six painted buildings and thirteen starting points');
  await card.locator('[data-start="bridgekeeper-s-kitchen"].ss-start').click();
  await card.locator('[data-a="feature"][data-v="bell"]').click();
  await card.locator('[data-k="sign"][data-v="trade"]').click();
  await card.locator('select[data-t="icon"]').selectOption('bottle');
  await gm.page.waitForTimeout(300);
  await picture(gm.page, 'storefront-designer-open', { locator: card });
  const saving = gm.page.waitForResponse((r) => r.request().method() === 'PUT' && r.url().includes('/front'));
  await card.locator('[data-act="save"]').click();
  const res = await saving;
  assert.ok(res.ok(), 'the save answered ' + res.status());
  const savedFront = (await res.json()).front;
  assert.equal(savedFront.architecture.layout, 'market');
  assert.equal(savedFront.architecture.feature, 'bell');
  assert.equal(savedFront.sign, 'trade');

  // The old fronts are untouched and still draw the same way.
  const after = (await gm.api(`/campaigns/${cid}/armory/shops/street`)).body;
  for (const name of ['Iron & Oak', 'Quiet Foundry Wares']) {
    const was = before.shops.find((s) => s.id === ids[name]).front;
    const now = after.shops.find((s) => s.id === ids[name]).front;
    assert.deepEqual(now, was, name);
  }
  await gm.page.waitForTimeout(400);
  assert.equal(await street.locator(`[data-front="${ids['Quiet Foundry Wares']}"] .facade`).count(), 1, 'the drawn building still draws');
  assert.equal(await street.locator(`[data-front="${ids['The Gilded Kettle']}"] [id^="sfa-"]`).count() > 0, true, 'the new front is built from parts');
  await picture(gm.page, 'storefront-street-after', { locator: street });

  // The drawn building offers a copy that can be changed.
  await gm.page.locator(`[data-dress="${ids['Quiet Foundry Wares']}"]`).click();
  await card.getByText('which can’t be changed').waitFor();
  await picture(gm.page, 'storefront-designer-drawn', { locator: card });
  await card.locator('.ss-quiet').click();
  await card.locator('[data-a="layout"][data-v="market"][aria-pressed="true"]').waitFor();
  await card.locator('[data-act="close"]').first().click();

  // Dark mode and a phone.
  await gm.page.emulateMedia({ colorScheme: 'dark' });
  await gm.page.evaluate(() => document.documentElement.classList.add('dark'));
  await picture(gm.page, 'storefront-street-dark', { locator: street });
  await gm.page.setViewportSize({ width: 390, height: 844 });
  await gm.page.locator(`[data-dress="${ids['The Gilded Kettle']}"]`).click();
  await card.locator('.ss-start').first().waitFor();
  await gm.page.waitForTimeout(400);
  await picture(gm.page, 'storefront-designer-phone-dark');
  gm.assertClean();
});
