// dm_screen_fights_and_phone.spec.mjs — the DM Screen's Fight card lists
// every fight, and on a phone the screen is a stack of named lines.
//
// The owner makes two Adventures pages, one with a Ready fight and one with a
// fight still being planned. The Fight card shows the Ready one first with
// Start and the other under "Still being planned"; "Plan a fight" asks which
// adventure; on a phone the screen is one list over the page and a tap opens
// a card over the list.
//
// RUN: tools/live-checks.sh test/live/dm_screen_fights_and_phone.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, enableAddons, done, picture, screenCard } from './_live.mjs';

after(done);

const PHONE = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true };
const DESK = { viewport: { width: 1280, height: 800 } };
const LINES = ['The world', 'World turn', 'Mysteries', 'Fight', 'Cards', 'Dice', 'Reveal', 'Notes', 'Adventures', 'Homebrew'];

async function theme(page, dark) {
  await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
  await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
  await page.waitForTimeout(100);
}

// Both looks of the current state, named <feature>-<state>-<light|dark>-<phone|desk>.
async function pictures(page, state, size, opts = {}) {
  for (const dark of [false, true]) {
    await theme(page, dark);
    await picture(page, `dm-screen-${state}-${dark ? 'dark' : 'light'}-${size}`, { about: opts.about || state, ...opts });
  }
  await theme(page, false);
}

async function setup(who, name) {
  const cid = await newCampaign(who, name);
  await enableAddons(who, cid, '*');
  const cellar = await newPage(who, cid, 'Adventure', 'Clear the cellar');
  const road = await newPage(who, cid, 'Adventure', 'The Shatter Road');
  const rats = (n) => Array.from({ length: n }, (_, i) => ({ id: 'r' + i, entityId: '', name: 'Rat ' + i, count: 1, group: 'A', start: 'seen' }));
  const make = (eid, body) => who.api(`/campaigns/${cid}/pages/${eid}/encounters`, { method: 'POST', body: { kind: 'fight', heroes: [], stages: [], ...body } });
  const a = await make(cellar, { name: 'Cellar ambush', ready: true, creatures: rats(6) });
  const b = await make(road, { name: 'Toll bridge', ready: false, creatures: [] });
  assert.equal(a.status, 201, 'the Ready fight was not made');
  assert.equal(b.status, 201, 'the planned fight was not made');
  return { cid, cellar, road };
}

test('the Fight card lists every fight, Ready first with Start, and Plan a fight asks which adventure', async () => {
  const owner = await person({ tag: 'dmf', name: 'Mara Vell', context: DESK });
  const { cid } = await setup(owner, 'Saltreach fights');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await page.locator('[data-dms-toggle]').click();
  await page.locator('.dms-dock').waitFor({ state: 'visible' });
  await screenCard(page, 'fight');
  const card = page.locator('[data-dms-sec="fight"]');
  await card.locator('.erun-none .erun-pick').first().waitFor();

  // Ready on top with its adventure and foe count and a Start button.
  const labels = await card.locator('.erun-lbl').allInnerTexts();
  assert.deepEqual(labels.map((t) => t.toLowerCase()), ['ready to run', 'still being planned']);
  const ready = card.locator('.erun-pick').nth(0);
  assert.match(await ready.innerText(), /Cellar ambush\s+Clear the cellar · 6 foes/);
  assert.equal(await ready.getByRole('button', { name: /^Start/ }).count(), 1);
  const planned = card.locator('.erun-pick').nth(1);
  assert.match(await planned.innerText(), /Toll bridge\s+The Shatter Road · no foes yet/);
  assert.equal(await planned.getByRole('button', { name: /^Start/ }).count(), 0, 'a fight still being planned has no Start');
  await pictures(page, 'fight-card', 'desk', { about: 'The Fight card with both groups', locator: page.locator('.dms-dock') });

  // Plan a fight asks which adventure; the adventures, then a new one.
  await card.getByRole('button', { name: 'Plan a fight' }).click();
  await card.getByText('For which adventure?').waitFor();
  await card.locator('.erun-choice').first().waitFor();
  const choices = await card.locator('.erun-choice').allInnerTexts();
  assert.ok(choices.includes('Clear the cellar') && choices.includes('The Shatter Road'), 'the adventures are not offered');
  assert.equal(choices[choices.length - 1], 'A new adventure…');
  const newHref = await card.getByRole('link', { name: 'A new adventure…' }).getAttribute('href');
  assert.match(newHref, new RegExp(`/campaigns/${cid}/entities/new\\?type=\\d+`));
  await pictures(page, 'plan-chooser', 'desk', { about: 'The "For which adventure?" chooser', locator: page.locator('.dms-dock') });

  // Choosing an adventure opens its page with the builder on a new fight.
  await card.locator('.erun-choice', { hasText: 'Clear the cellar' }).click();
  await page.locator('.dms-sheet').waitFor();
  await page.locator('.enc-drawer[role=dialog]').waitFor();
  assert.equal(await page.locator('.enc-drawer .enc-name').inputValue(), 'New encounter');
  await page.keyboard.press('Escape');

  // Tapping a fight opens it on its page.
  await owner.go(`/campaigns/${cid}`);
  await page.locator('[data-dms-sec="fight"] .erun-open').first().waitFor({ state: 'attached' });
  await screenCard(page, 'fight');
  await page.locator('[data-dms-sec="fight"] .erun-open').first().click();
  await page.locator('.dms-sheet').waitFor();
  await page.locator('.dms-sheet').getByText('Clear the cellar').first().waitFor();
  owner.assertClean();
});

test('on a phone the DM Screen is one list, and a tap opens a card over it', async () => {
  const owner = await person({ tag: 'dmp', name: 'Mara Vell', context: PHONE });
  const { cid } = await setup(owner, 'Saltreach phone');
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);

  // It opens from the Tools shelf, as before.
  await page.waitForFunction(() => { const h = document.querySelector('[data-widget="topbar-tools"]'); return !!h && !!h._tbDestroy; });
  await page.locator('#tb-tools-tab').tap();
  await page.locator('#tb-shelf').waitFor({ state: 'visible' });
  await page.waitForTimeout(300);
  await page.locator('#tb-shelf .tb-tool', { hasText: 'Screen' }).tap();
  const dock = page.locator('.dms-dock');
  await dock.waitFor({ state: 'visible' });
  await dock.locator('.dmz-row').first().waitFor({ state: 'visible' });

  // One list over the page: the party, then a line for every other card with
  // its name and what it holds, tall enough for a finger.
  assert.equal(await dock.evaluate((d) => d.getBoundingClientRect().width), PHONE.viewport.width, 'the screen does not cover the page');
  const names = await dock.locator('.dmz-row b').allInnerTexts();
  assert.deepEqual(names.map((n) => n.toLowerCase()).sort(), LINES.map((n) => n.toLowerCase()).sort());
  assert.equal(await page.locator('[data-dms-sec="party"]').isVisible(), true);
  for (const h of await dock.locator('.dmz-row, .dmz-tools button').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) {
    assert.ok(h >= 44, `a line is ${h} tall`);
  }
  const sum = async (id) => (await dock.locator(`.dmz-row[data-z="row:${id}"] span`).innerText()).trim();
  assert.equal(await sum('fight'), '1 ready to run');
  assert.equal(await sum('reveal'), 'Nothing hidden');
  assert.equal(await sum('homebrew'), 'House rules');
  await page.waitForTimeout(300);
  await pictures(page, 'phone-list', 'phone', { about: 'The phone DM Screen: the party and the list' });

  // A tap opens a card over the list; its close mark brings the list back.
  await screenCard(page, 'reveal');
  await page.waitForTimeout(300);
  await pictures(page, 'phone-card', 'phone', { about: 'The phone DM Screen with Reveal open' });
  await dock.locator('.dmz-pop [data-z="close"]').tap();
  await page.locator('[data-dms-sec="reveal"]').waitFor({ state: 'hidden' });

  // The fight is the same card, with Start.
  await screenCard(page, 'fight');
  await page.locator('[data-dms-sec="fight"] .erun-pick').first().waitFor();
  await dock.locator('.dmz-pop [data-z="close"]').tap();

  // The screen's own mark puts the whole screen away.
  await page.getByRole('button', { name: 'Fold the screen away' }).tap();
  await dock.waitFor({ state: 'hidden' });
  owner.assertClean();
});
