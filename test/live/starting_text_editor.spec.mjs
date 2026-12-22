// starting_text_editor.spec.mjs — a starting text is written in the page
// editor, its hints reach the person writing a new page, and nothing typed is
// lost to a Save, an Undo or a way out of the form.
//
// RUN: tools/live-checks.sh test/live/starting_text_editor.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, api, saved, done } from './_live.mjs';

after(done);

const ED = '.czs-st .ProseMirror';
const list = async (page, cid) => (await page.evaluate((c) => fetch(`/campaigns/${c}/content-templates`).then((r) => r.json()), cid)).filter((t) => !t.is_global);

async function openTab(owner, cid) {
  await owner.go(`/campaigns/${cid}/customize/categories`);
  const href = await owner.page.locator('main a[href*="/customize/categories/"]').filter({ hasText: 'Locations' }).last().getAttribute('href');
  await owner.go(href.replace('/layout', '/text'));
  await owner.page.locator('[data-new]').waitFor();
}
async function save(page) {
  await saved(page, '/publish', () => page.locator('[data-czs-save]').click());
}

test('write a starting text with hints, and a new page shows them to its writer', async () => {
  const owner = await person({ tag: 'ste', name: 'Mara Vell' });
  const scribe = await person({ tag: 'ste-s', name: 'Tobin Ash' });
  const cid = await newCampaign(owner, 'Starting Text Check');
  await addMember(owner, cid, scribe, 'scribe');
  const { page } = owner;
  await openTab(owner, cid);
  const before = (await list(page, cid)).length;

  await page.locator('[data-new]').click();
  await page.locator('[data-f="name"]').fill('Tavern');
  await page.locator(ED).click();
  await page.keyboard.type('What do they smell?');
  await page.locator('[data-cmd="hint"]').click();
  assert.equal(await page.locator(`${ED} [data-prompt]`).getAttribute('data-prompt'), 'What do they smell?');
  assert.equal(await page.locator('[data-cmd="hint"]').getAttribute('aria-pressed'), 'true');

  // Writing over a hint later on (undo joins what is typed within half a second), then undoing it, brings the hint back.
  await page.waitForTimeout(700);
  await page.keyboard.type('Smoke');
  assert.equal(await page.locator(`${ED} [data-prompt]`).count(), 0);
  await page.keyboard.press('Control+z');
  await page.locator(`${ED} [data-prompt]`).waitFor();

  // A line with a secret never becomes a hint.
  await page.keyboard.press('Enter');
  await page.keyboard.type('The cook is a spy.');
  await page.keyboard.press('Shift+Home');
  await page.locator('[data-cmd="secret"]').click();
  await page.locator('[data-cmd="hint"]').click();
  await page.getByText('That line has a secret in it').waitFor();
  assert.match(await page.locator(ED).innerText(), /The cook is a spy/);

  await page.locator('.czs-st [data-done]').last().click();
  await page.getByText('Tavern', { exact: true }).waitFor();
  await save(page);
  const made = (await list(page, cid)).find((t) => t.name === 'Tavern');
  assert.ok(made, 'the starting text was not saved');
  assert.equal((await list(page, cid)).length, before + 1);

  // A Scribe starts a page from it: the hint is there, the secret is not.
  await scribe.go(`/campaigns/${cid}`);
  const theirs = JSON.stringify((await list(scribe.page, cid)).find((t) => t.id === made.id));
  assert.match(theirs, /What do they smell/);
  assert.doesNotMatch(theirs, /cook is a spy/);
  await scribe.go(`/campaigns/${cid}/entities/new`);
  const type = scribe.page.locator('select#entity_type_id');
  await type.selectOption(await type.evaluate((el) => [...el.options].find((o) => o.value && /location/i.test(o.textContent)).value));
  await scribe.page.locator('#template_id option').filter({ hasText: 'Tavern' }).waitFor({ state: 'attached' });
  await scribe.page.locator('#template_id').selectOption(String(made.id));
  await scribe.page.locator('#entity-form input[name=name], form input#name').first().fill('The Drowned Lantern');
  await scribe.page.locator('#entity-form input[name=name], form input#name').first().press('Enter');
  await scribe.page.waitForURL(/\/entities\/[0-9a-f-]{36}/);
  const hint = scribe.page.locator('.ProseMirror [data-prompt]').first();
  await hint.waitFor();
  assert.equal(await hint.evaluate((n) => getComputedStyle(n, '::before').content), '"What do they smell?"');
  await hint.click();
  await scribe.page.keyboard.type('Wet wool.');
  assert.equal(await scribe.page.locator('.ProseMirror [data-prompt]').count(), 0);
  owner.assertClean();
});

test('a Save with the form open makes one text, not two, and keeps the words', async () => {
  const owner = await person({ tag: 'ste2', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Starting Text Save');
  const { page } = owner;
  await openTab(owner, cid);
  const before = (await list(page, cid)).length;
  await page.locator('[data-new]').click();
  await page.locator('[data-f="name"]').fill('Shrine');
  await page.locator(ED).click();
  await page.keyboard.type('One.');
  await save(page);
  await page.locator(ED).click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type(' Two.');
  assert.match(await page.locator(ED).innerText(), /One\. Two\./);
  await page.waitForTimeout(400);
  await save(page);
  const now = await list(page, cid);
  assert.equal(now.length, before + 1, now.map((t) => t.name).join(', '));
  assert.match(now.find((t) => t.name === 'Shrine').content_json, /One\. Two\./);

  // The bar's Undo changes the open text too.
  await page.locator('[data-f="name"]').fill('Old shrine');
  await page.locator('[data-f="name"]').blur();
  await page.locator('[data-czs-undo]').click();
  await page.waitForFunction(() => document.querySelector('[data-f="name"]').value === 'Shrine');
  owner.assertClean();
});

test('writing on while a Save is on its way makes no second copies', async () => {
  const owner = await person({ tag: 'ste4', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Starting Text Late');
  const { page } = owner;
  await openTab(owner, cid);
  const old = (await list(page, cid)).map((t) => t.name).sort();
  await page.getByRole('button', { name: `Delete ${old[0]}` }).click();
  for (const name of ['Forge', 'Mill']) {
    await page.locator('[data-new]').click();
    await page.locator('[data-f="name"]').fill(name);
    if (name === 'Forge') await page.locator('.czs-st [data-done]').first().click();
  }
  await page.route('**/publish', async (r) => { const res = await r.fetch(); await new Promise((ok) => setTimeout(ok, 1500)); await r.fulfill({ response: res }); });
  await saved(page, '/publish', async () => {
    await page.locator('[data-czs-save]').click();
    await page.locator(ED).click();
    await page.keyboard.type('Flour dust.');
  });
  await page.waitForTimeout(1200);
  await page.unroute('**/publish');
  await saved(page, '/publish', () => page.locator('[data-czs-save]').click());
  const now = await list(page, cid);
  assert.deepEqual(now.map((t) => t.name).sort(), [...old.slice(1), 'Forge', 'Mill'].sort());
  assert.match(now.find((t) => t.name === 'Mill').content_json, /Flour dust/);
  await page.waitForFunction(() => !/waiting/.test(document.querySelector('[data-czs-what]')?.textContent || ''));
  owner.assertClean();
});

test('start from a page: its words come in, and can be put back', async () => {
  const owner = await person({ tag: 'ste3', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Starting Text Copy');
  const { page } = owner;
  const id = await newPage(owner, cid, 'Location', 'Highmoor');
  await api(page, `/campaigns/${cid}/entities/${id}/entry`, { method: 'PUT', body: { entry: '{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Wind and old stones."}]}]}', entry_html: '<p>Wind and old stones.</p>' } });
  await openTab(owner, cid);
  const before = (await list(page, cid)).length;
  await page.locator('[data-new]').click();
  await page.locator('[data-done]').first().click(); // nothing written, nothing kept
  await page.locator('[data-new]').click();
  await page.locator(ED).click();
  await page.keyboard.type('Mine.');
  await page.locator('[data-findpage]').click();
  await page.locator('[data-page]').filter({ hasText: 'Highmoor' }).click();
  await page.locator(ED).getByText('Wind and old stones.').waitFor();
  await page.getByRole('button', { name: 'Undo' }).last().click();
  await page.locator(ED).getByText('Mine.').waitFor();
  await page.locator('[data-done]').first().click();
  await page.getByText('Untitled starting text', { exact: true }).waitFor();
  await save(page);
  assert.equal((await list(page, cid)).length, before + 1);
  owner.assertClean();
});
