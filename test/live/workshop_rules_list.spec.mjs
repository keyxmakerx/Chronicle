// workshop_rules_list.spec.mjs — a recipe in the Homebrew Workshop reads and
// edits as sentences. On a computer the map opens first and the list is a
// press away; on a phone the list opens first, and a pressed line brings its
// form up as a sheet.
//
// RUN: tools/live-checks.sh test/live/workshop_rules_list.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, done, picture } from './_live.mjs';

after(done);

const ROWS = (page) => page.locator('.hbw-line').evaluateAll((a) => a.map((e) => e.innerText.replace(/\s+/g, ' ').trim()));

test('a recipe is read, added to and saved as a list of sentences', async () => {
  const owner = await person({ tag: 'wrl', name: 'Workshop Owner' });
  const cid = await newCampaign(owner, 'Rules list check');
  const { page } = owner;
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  const made = await owner.api(`/campaigns/${cid}/homebrew/recipes`, { method: 'POST', body: { name: 'Marsh fever', doc: {
    parts: [{ key: 'fever', kind: 'tracker', label: 'Fever', see: 'party', data: { shape: 'count', min: 0, max: 6 } }],
    rules: [{ when: { event: 'respite.logged', args: {} }, timing: 'now', then: [{ action: 'step', part: 'fever', args: { by: 1 } }] }] } } });
  assert.equal(made.status, 201, 'recipe: ' + made.status + ' ' + JSON.stringify(made.body));

  await owner.go(`/campaigns/${cid}/homebrew`);
  const tab = (name) => page.locator('.hbw-tabs').getByRole('button', { name });
  await page.locator('.hbw-card[data-card="r0"]').waitFor();
  await tab('Rules').click();
  assert.match((await ROWS(page)).join('\n'), /^Fever .*\nWhen a respite is logged\nthen step a tracker · Fever/);

  // A new step: type a word, Enter takes the first that fits.
  const more = page.getByRole('button', { name: 'Add a step' });
  await more.click();
  await page.getByRole('searchbox', { name: 'Add a step: find by name' }).fill('set a track');
  await page.keyboard.press('Enter');
  assert.match((await ROWS(page))[3], /^then set a tracker/);
  assert.equal(await page.locator('.hbw-line[aria-pressed="true"]').getAttribute('data-row'), 'r0.1');
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('data-row')), 'r0.1', 'the focus is lost after adding');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByLabel('Recipe name').waitFor();

  // Escape closes the picker and hands the focus back.
  await more.click();
  await page.keyboard.press('Escape');
  assert.equal(await page.locator('.hbw-picker').count(), 0);
  assert.equal(await page.evaluate(() => document.activeElement.textContent), 'Add a step');
  await picture(page, 'workshop-rules-list', { check: '#2813', about: 'A recipe read as sentences, a new step picked and its form beside it' });

  const put = page.waitForResponse((r) => r.url().includes('/homebrew/recipes/') && r.request().method() === 'PUT');
  await page.getByRole('button', { name: 'Save recipe' }).click();
  assert.equal((await put).status(), 200);
  const stored = await owner.api(`/campaigns/${cid}/homebrew/recipes/${made.body.id}`);
  assert.deepEqual(stored.body.doc.rules[0].then.map((d) => d.action), ['step', 'set']);

  // Switched off, its rules stop; saving it again is what switches it on.
  const list = async () => (await owner.api(`/campaigns/${cid}/homebrew/recipes`)).body.data.map((r) => [r.name, !!r.off]);
  await page.getByRole('button', { name: 'Switch off' }).click();
  await page.getByText('Switched off: its rules').waitFor();
  assert.deepEqual(await list(), [['Marsh fever', true]]);
  await page.getByRole('button', { name: 'Save and switch on' }).click();
  await page.getByText('Saved', { exact: true }).waitFor();
  assert.deepEqual(await list(), [['Marsh fever', false]]);

  // A copy keeps the rules and counts on a tracker of its own.
  await page.getByRole('button', { name: 'Make a copy' }).click();
  await page.getByRole('button', { name: 'Save recipe' }).click();
  await page.getByText('Saved', { exact: true }).waitFor();
  assert.deepEqual((await list()).map((r) => r[0]).sort(), ['Marsh fever', 'Marsh fever copy']);
  assert.match((await ROWS(page)).join('\n'), /^Fever 2 .*[\s\S]*then step a tracker · Fever 2/);

  // The choice is kept; the map still draws its wires after being hidden.
  await page.reload();
  await page.locator('.hbw-line').first().waitFor();
  await tab('Map').click();
  const wires = await page.locator('.hbw-edge').evaluateAll((a) => a.map((e) => e.getBoundingClientRect().width));
  assert.ok(wires.length >= 4 && wires.every((w) => w > 5), 'wires: ' + wires);

  // A phone that has chosen nothing opens on the list.
  await page.evaluate(() => localStorage.removeItem('hbw-view'));
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await page.locator('.hbw-line[data-row="r0.0"]').click();
  const sheet = page.locator('.hbw-inspane');
  assert.equal(await sheet.evaluate((e) => getComputedStyle(e).position), 'fixed');
  await sheet.getByLabel('Does').waitFor();
  await picture(page, 'workshop-rules-list-phone', { check: '#2813', about: 'The same recipe on a phone, a line pressed and its form up as a sheet' });
  await page.getByRole('button', { name: 'Done' }).click();
  assert.notEqual(await sheet.evaluate((e) => getComputedStyle(e).position), 'fixed');
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('data-row')), 'r0.0');
  assert.deepEqual(errors, []);
});
