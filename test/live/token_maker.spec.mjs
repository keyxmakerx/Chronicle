// token_maker.spec.mjs — a creature token made on the Hero stage from a
// page's picture: the Editor tab that slides up from it, the stage opening on
// the Token tab, the strip's frames and colours, the Fine-tune drawer (zoom,
// Square), Done saving the token to the page's token field, the discard
// question, Calm motion, the Picture tab, and the token's own picture. Stands
// in for the operator check in #1637.
//
// The page is a Location with the token field added to it, since a Draw Steel
// creature page needs the package. The hover card's corner token is checked
// from the card's own preview data.
//
// Left for a person: a moving frame's motion (only "the frame can be picked"
// is checked here); the phone layout and swiping; the Draw Steel package's
// creature editor (keyxmakerx/Chronicle-Draw-Steel #149); a connected
// Foundry world.
//
// RUN: tools/live-checks.sh test/live/token_maker.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, done, picture } from './_live.mjs';

after(done);

let w;
// The Editor tab opens the Hero stage; the token tray holds the frames and
// colours, and its Fine-tune opens the drawer inside the stage.
async function openStage(page) {
  await page.locator('.fx-pic').hover();
  await page.getByRole('button', { name: /^Open the editor for/ }).click();
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
}
async function openTray(page) {
  await openStage(page);
  await page.locator('[data-hs-tab="token"]').click();
  await page.locator('[data-hs-tiles] .hs-tile').first().waitFor();
}
const tokenSig = (page) => page.evaluate(() => document.querySelector('.hs-token canvas').toDataURL());

// A generated picture, so the check needs no file: a gold head on a blue field.
async function givePicture(owner, cid, eid) {
  return owner.page.evaluate(async ({ cid, eid }) => {
    const c = document.createElement('canvas'); c.width = c.height = 400;
    const x = c.getContext('2d');
    x.fillStyle = '#2b3a55'; x.fillRect(0, 0, 400, 400);
    x.fillStyle = '#d8a657'; x.beginPath(); x.arc(200, 170, 110, 0, 7); x.fill();
    x.fillStyle = '#8a2c2c'; x.fillRect(110, 260, 180, 140);
    const blob = await new Promise((r) => c.toBlob(r, 'image/png'));
    const fd = new FormData(); fd.append('file', blob, 'grimgar.png'); fd.append('usage_type', 'entity_image'); fd.append('campaign_id', cid); fd.append('entity_id', eid);
    const up = await Chronicle.apiFetch('/media/upload', { method: 'POST', body: fd });
    const media = await up.json();
    const set = await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/image`, { method: 'PUT', body: { image_path: media.id } });
    // The page's type declares the token field in Draw Steel; here the page does.
    const field = await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/field-overrides`, { method: 'PUT', body: { added: [{ key: 'token_image', label: 'Token picture', type: 'string', section: 'Appearance' }] } });
    return [up.status, set.status, field.status];
  }, { cid, eid });
}

test('a page with a picture offers the Editor tab that slides up, and the stage opens with its Fine-tune drawer', async () => {
  // Full motion needs a device that has not asked for less.
  const owner = await person({ tag: 'own', name: 'Mara Vell', context: { reducedMotion: 'no-preference' } });
  const cid = await newCampaign(owner, 'Token Check');
  const eid = await newPage(owner, cid, 'Location', 'Grimgar Ironhide');
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  // Without a picture there is no token button.
  assert.equal(await owner.page.locator('[data-hero-stage]').count(), 0, 'the Editor tab shows with no picture');
  assert.deepEqual(await givePicture(owner, cid, eid), [201, 200, 200]);
  w = { owner, cid, eid };

  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  const chips = owner.page.locator('.fx-pic');
  await chips.waitFor();
  // textContent, not innerText: the tab shows its word in small capitals.
  assert.equal((await chips.locator('.fx-edtab').textContent()).trim(), 'Editor');
  // The page shows only the picture and the tab: the picture changes in the Editor.
  assert.equal(await chips.locator('[data-pick]').count(), 0, 'a Change chip is still on the picture');
  // Pointing at the picture slides the tab up onto it.
  await chips.hover();
  await owner.page.waitForFunction(() => { const t = document.querySelector('.fx-edtab'), p = document.querySelector('.fx-pic'); return t && p && t.getBoundingClientRect().bottom <= p.getBoundingClientRect().bottom + 1; });
  await picture(owner.page, 'token-page-picture-buttons', { check: '#1637', about: 'Page picture with the Editor tab up', locator: chips, mask: [] });

  await chips.hover();
  await chips.getByRole('button', { name: /^Open the editor for/ }).click();
  await owner.page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  assert.equal(await owner.page.getByText(/could not be loaded/i).count(), 0, 'the stage showed a load error');
  // The stage opens on the token, so the name card is off the scene: read its text, not what shows.
  assert.equal(await owner.page.locator('.hs-who b').textContent(), 'Grimgar Ironhide');
  await picture(owner.page, 'hero-stage-open', { check: '#3080', about: 'The Hero stage open on a page picture', mask: [] });

  // The token tray offers frames and colours; Fine-tune opens a drawer in the stage, not another window.
  await owner.page.locator('[data-hs-tab="token"]').click();
  assert.ok(await owner.page.locator('[data-hs-tiles] .hs-tile').count() >= 6, 'no frames in the token tray');
  assert.ok(await owner.page.locator('[data-hs-colour]').count() >= 3, 'no colours in the token tray');
  const tune = owner.page.locator('[data-hs-tune]');
  const fine = owner.page.locator('[data-hs-finetune]');
  assert.equal(await fine.getAttribute('aria-expanded'), 'false');
  await fine.click();
  await tune.waitFor({ state: 'visible' });
  assert.equal(await fine.getAttribute('aria-expanded'), 'true');
  assert.equal(await owner.page.locator('.tkm-p').count(), 0, 'Fine-tune opened the old token maker');
  assert.ok(await tune.locator('[data-hs-zoom]').isVisible(), 'the drawer has no size slider');
  await picture(owner.page, 'hero-stage-fine-tune', { check: '#1637', about: 'The Fine-tune drawer open on the token', mask: [] });
  // Escape closes the drawer first and leaves the stage open.
  await owner.page.keyboard.press('Escape');
  await owner.page.locator('[data-hs-tune][aria-hidden="true"]').waitFor({ state: 'attached' });
  assert.equal(await fine.getAttribute('aria-expanded'), 'false', 'Escape left the drawer open');
  assert.ok(await owner.page.locator('.hs.is-open').isVisible(), 'Escape closed the whole stage');
  owner.assertClean();
});

test('frames, colour, shape and zoom change the token; Done saves it to the page', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  await openTray(page);
  let last = await tokenSig(page);
  const changed = async (what) => {
    await page.waitForFunction((prev) => document.querySelector('.hs-token canvas').toDataURL() !== prev, last, { timeout: 5000 }).catch(() => {});
    const now = await tokenSig(page);
    assert.notEqual(now, last, `the token did not change after ${what}`);
    last = now;
  };

  // Scrolling over the token zooms the picture while the drawer is open.
  await page.locator('[data-hs-finetune]').click();
  const zoom = page.locator('[data-hs-zoom]');
  await zoom.waitFor({ state: 'visible' });
  const before = await zoom.inputValue();
  const box = await page.locator('.hs-token').boundingBox();
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.wheel(0, -400);
  await page.waitForFunction((v) => document.querySelector('[data-hs-zoom]').value !== v, before);
  await changed('scrolling to zoom');

  // The wall lists every frame. Many are round-only, which turns Square off,
  // so walk the frames until one allows it. A pick closes the drawer (a click
  // off it), so it is opened again for each.
  await page.locator('[data-hs-wall]').click();
  const square = page.locator('[data-hs-shape="square"]');
  const fine = page.locator('[data-hs-finetune]');
  const frames = page.locator('[data-hs-tiles] .hs-tgroup:not(:first-child) .hs-tile');
  let roomy = false;
  for (let i = 0; i < await frames.count() && !roomy; i++) {
    await frames.nth(i).scrollIntoViewIfNeeded();
    await frames.nth(i).click();
    if (await fine.getAttribute('aria-expanded') !== 'true') await fine.click();
    await square.waitFor({ state: 'visible' });
    roomy = await square.isEnabled();
  }
  assert.ok(roomy, 'no frame allows a square token');
  await square.click();
  assert.equal(await square.getAttribute('aria-pressed'), 'true');
  await changed('picking Square');
  const fire = page.locator('[data-hs-tiles] .hs-tgroup:not(:first-child) .hs-tile[title="Ring of fire"]');
  await fire.scrollIntoViewIfNeeded();
  await fire.click();
  assert.equal(await fire.getAttribute('aria-selected'), 'true');
  await changed('picking Ring of fire');
  await picture(page, 'token-maker-ring-of-fire', { check: '#1637', about: 'The token on Ring of fire', mask: [] });
  const red = page.locator('[data-hs-colour="#b02a24"]');
  await red.click();
  assert.equal(await red.getAttribute('aria-pressed'), 'true');
  await changed('picking red');
  await picture(page, 'token-maker-fire-red', { check: '#1637', about: 'Ring of fire, red', mask: [] });

  // Done saves the token to the page's token field and shows where it appears.
  await page.locator('[data-hs-done]').click();
  await page.locator('[data-hs-reveal]:not([hidden])').waitFor({ timeout: 60000 });
  assert.deepEqual(await page.locator('.hs-rv figcaption').allTextContents(), ['The hover card', 'The Foundry map']);
  assert.equal(await page.locator('[data-hs-msg].is-error').count(), 0, 'the stage reported a save error');
  const fields = await page.evaluate(async ({ cid, eid }) => (await (await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/fields`)).json()), { cid, eid });
  assert.ok(fields.fields_data.token_image, 'the page has no token');
  assert.equal(fields.fields_data.token_framing.frame, 'fire');
  assert.equal(fields.fields_data.token_framing.colour, '#b02a24');
  await page.locator('[data-hs-done]').click();
  await page.locator('.hs').waitFor({ state: 'detached' });

  // The token is on the page's preview, and the page picture is unchanged.
  const text = JSON.stringify((await owner.api(`/campaigns/${cid}/entities/${eid}/preview`)).body);
  assert.match(text, /token|badge/i, 'the preview carries no token');
  const picOk = await page.locator('.fx-pic .pc-box img').getAttribute('src');
  assert.ok(picOk, 'the page picture is gone');

  // A link to the page shows the framed token on the corner of the hover card.
  const other = await newPage(owner, cid, 'Location', 'Ravenhold');
  const url = `/campaigns/${cid}/entities/${eid}`;
  const doc = { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Hunted by ' }, { type: 'text', text: 'Grimgar Ironhide', marks: [{ type: 'link', attrs: { href: url, 'data-mention-id': eid, 'data-entity-preview': url + '/preview' } }] }] }] };
  await owner.api(`/campaigns/${cid}/entities/${other}/entry`, { method: 'PUT', body: { entry: JSON.stringify(doc), entry_html: '' } });
  await owner.go(`/campaigns/${cid}/entities/${other}`);
  await page.locator('a[data-mention-id]').first().hover();
  await page.locator('#chc .chc__badge').waitFor();
  await picture(page, 'token-hover-card-badge', { check: '#1637', about: 'Hover card with the new framed token on the corner of the picture', locator: page.locator('#chc') });
  owner.assertClean();
});

test('leaving with changes asks before discarding; a second Escape returns to the stage', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  await openStage(page);
  // A look from the strip is an unsaved change.
  const tile = page.locator('[data-hs-tiles] .hs-tile').nth(await page.evaluate(() => [...document.querySelectorAll('[data-hs-tiles] .hs-tile')].findIndex((b) => b.getAttribute('aria-selected') !== 'true')));
  await tile.click();
  const ask = page.getByText('Discard these changes?');
  await page.keyboard.press('Escape');
  await ask.waitFor();
  await picture(page, 'token-maker-discard-question', { check: '#1637', about: 'The discard question after Escape with unsaved changes', mask: [] });
  await page.keyboard.press('Escape');
  await ask.waitFor({ state: 'hidden' });
  assert.ok(await page.locator('.hs').isVisible(), 'the second Escape closed the stage');
  assert.equal(await tile.getAttribute('aria-selected'), 'true', 'the work was lost');
  await page.locator('[data-hs-close]').click();
  await ask.waitFor();
  await page.getByRole('button', { name: 'Discard the changes' }).click();
  await page.locator('.hs').waitFor({ state: 'detached' });
  owner.assertClean();
});

test('Calm motion fades the stage in place', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  const set = (v) => owner.api('/account/view-prefs', { method: 'PUT', body: { motion: v } });
  assert.ok((await set('calm')).ok, 'could not set Motion to Calm');
  try {
    await owner.go(`/campaigns/${cid}/entities/${eid}`);
    assert.equal(await page.locator('html').getAttribute('data-motion'), 'calm');
    await openStage(page);
    assert.ok(await page.locator('.hs').evaluate((el) => el.classList.contains('is-calm') && !el.classList.contains('is-still')), 'the stage did not open in Calm');
    await page.locator('[data-hs-close]').click();
    await page.locator('.hs').waitFor({ state: 'detached' });
  } finally {
    await set('owner');
  }
  owner.assertClean();
});

test('the Picture tab shows the page picture with the card\'s cut, and Done keeps a moved cut without changing the page picture', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  // Media links are signed per page load, so the picture is compared by its path.
  const src = async () => (await page.locator('.fx-pic .pc-box img').getAttribute('src')).split('?')[0];
  const before = await src();
  await openStage(page);
  await page.locator('[data-hs-tab="portrait"]').click();
  await page.locator('[data-hs-pic]').waitFor({ state: 'visible' });
  assert.equal(await page.locator('[data-hs-cut="token"]').count(), 0, 'the token\'s circle shows on the Picture tab');
  const cut = page.locator('[data-hs-cut="picture"]');
  const left = () => cut.evaluate((el) => parseFloat(el.style.left));
  await cut.focus();
  // Shrink it first so there is room to move.
  for (let i = 0; i < 4; i++) await page.keyboard.press('+');
  const small = await left();
  await page.keyboard.press('Shift+ArrowRight');
  assert.ok(await left() > small, 'the card\'s cut did not move');
  await picture(page, 'token-maker-picture-tab', { check: '#1634', about: 'The Picture tab with the card\'s cut moved', mask: [] });
  // The saved view was seen on the first Done, so Done now closes and says so.
  await page.locator('[data-hs-done]').click();
  await page.locator('.hs').waitFor({ state: 'detached', timeout: 60000 });
  await page.getByText('Grimgar Ironhide’s picture is saved.').waitFor();
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  assert.equal(await src(), before, 'the page picture changed');
  owner.assertClean();
});

test('the token can use another picture: Done saves it with the token, the page picture stays, and the stage reopens on it', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  const src = async () => (await page.locator('.fx-pic .pc-box img').getAttribute('src')).split('?')[0];
  const before = await src();
  const fields = () => page.evaluate(async ({ cid, eid }) => (await (await Chronicle.apiFetch(`/campaigns/${cid}/entities/${eid}/fields`)).json()), { cid, eid });
  const pageImage = (await fields()).fields_data.token_source;
  assert.ok(!pageImage, 'the token already had its own picture');
  // Another picture: a part of the screen, saved as a PNG.
  const png = await page.screenshot({ clip: { x: 0, y: 0, width: 160, height: 160 } });
  await page.locator('.fx-pic').hover();
  await page.getByRole('button', { name: /^Open the editor for/ }).click();
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  // The token's own picture is chosen on the Picture tab, beside Change picture.
  await page.locator('[data-hs-tab="portrait"]').click();
  await page.setInputFiles('[data-hs-tfile]', { name: 'wolf.png', mimeType: 'image/png', buffer: png });
  await page.locator('[data-hs-tpage]').waitFor();
  await page.locator('[data-hs-tab="token"]').click();
  await picture(page, 'hero-stage-token-own-picture', { check: 'token picture', about: 'The token cut from its own picture', mask: [] });
  await page.locator('[data-hs-done]').click();
  await page.locator('.hs').waitFor({ state: 'detached', timeout: 60000 });
  const after = await fields();
  assert.ok(after.fields_data.token_source, 'the token\'s picture was not saved');
  assert.ok(after.fields_data.token_image, 'no token was saved');
  assert.ok(after.token_source_url, 'the fields answer gives no link to the token\'s picture');
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  assert.equal(await src(), before, 'the page picture changed');
  // Reopening shows the token's own picture and the way back to the page picture.
  await page.locator('.fx-pic').hover();
  await page.getByRole('button', { name: /^Open the editor for/ }).click();
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  await page.locator('[data-hs-tab="portrait"]').click();
  await page.locator('[data-hs-tpage]').waitFor();
  assert.equal(await page.getByText(/could not be loaded|cut from the page picture/i).count(), 0, 'the token\'s picture did not load');
  await page.locator('[data-hs-close]').first().click();
  owner.assertClean();
});

test('Change picture swaps the page picture, and the Editor opens again on its Picture tab', async () => {
  const { owner, cid, eid } = w;
  const { page } = owner;
  await owner.go(`/campaigns/${cid}/entities/${eid}`);
  const src = async () => (await page.locator('.fx-pic .pc-box img').getAttribute('src')).split('?')[0];
  const before = await src();
  const png = await page.screenshot({ clip: { x: 0, y: 0, width: 200, height: 260 } });
  await page.locator('.fx-pic').hover();
  await page.getByRole('button', { name: /^Open the editor for/ }).click();
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  await page.locator('[data-hs-tab="portrait"]').click();
  await Promise.all([
    page.waitForEvent('load', { timeout: 60000 }),
    page.setInputFiles('[data-hs-pfile]', { name: 'hall.png', mimeType: 'image/png', buffer: png })
  ]);
  // The page was drawn again with the new picture, and the Editor is back where the person was.
  await page.locator('.hs.is-open [data-hs-done]:not([disabled])').waitFor({ timeout: 60000 });
  assert.equal(await page.locator('[data-hs-tab="portrait"]').getAttribute('aria-selected'), 'true', 'the Editor did not reopen on the Picture tab');
  assert.notEqual(await src(), before, 'the page picture did not change');
  await page.locator('[data-hs-close]').first().click();
  owner.assertClean();
});
