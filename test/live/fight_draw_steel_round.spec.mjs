// fight_draw_steel_round.spec.mjs — the Fight tab runs a Draw Steel round:
// two sides that take turns, each line marked when it has acted, Malice and
// hero tokens on their own side, a minion squad sharing one Stamina box and a
// leader's villain actions.
//
// The owner installs the Draw Steel package, makes two heroes (3 and 4
// Victories), a leader on 80 Stamina and four minions on 5, and starts a
// Ready fight. Malice opens at 3 (the average Victories) plus round 1's
// growth (2 heroes + 1) = 6; hero tokens at 2. The heroes go first; marking
// a hero passes the pick to the enemies; Next round grows Malice by 2 + 2.
// A practice of the same fight comes first and leaves nothing behind.
// The walk is skipped while the installed package has no fight rules.
//
// RUN: tools/live-checks.sh test/live/fight_draw_steel_round.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, enableAddons, installDrawSteel, done, picture, screenCard } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1280, height: 860 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };

async function theme(page, dark) {
  await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
  await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
  await page.waitForTimeout(100);
}

async function pictures(page, state, locator) {
  for (const dark of [false, true]) {
    await theme(page, dark);
    await picture(page, `fight-sides-${state}-${dark ? 'dark' : 'light'}-desk`, { about: state, locator });
  }
  await theme(page, false);
}

async function setFields(who, cid, eid, patch) {
  const r = await who.api(`/campaigns/${cid}/entities/${eid}/fields`, { method: 'PUT', body: JSON.stringify({ fields_patch: patch }), headers: JSON_HEADERS });
  assert.ok(r.ok, 'the fields were not saved: ' + JSON.stringify(r.body).slice(0, 200));
}

test('the Fight tab runs a Draw Steel round with sides, Malice, hero tokens, a squad and villain actions', async (t) => {
  const unreachable = await installDrawSteel();
  if (unreachable) { t.skip('this server could not fetch the Draw Steel package: ' + unreachable); return; }
  const owner = await person({ tag: 'dsr', name: 'Mara Vell', context: DESK });
  const { page } = owner;
  const cid = await newCampaign(owner, 'Lastwell fights');
  await enableAddons(owner, cid, '*');
  await enableAddons(owner, cid, ['drawsteel']);
  const tyne = await newPage(owner, cid, 'Character', 'Tyne');
  const ors = await newPage(owner, cid, 'Character', 'Orsolya');
  const chief = await newPage(owner, cid, 'Creature', 'Bugbear chief');
  const gobs = await newPage(owner, cid, 'Creature', 'Goblin skirmisher');
  const place = await newPage(owner, cid, 'Adventure', 'The Lastwell');
  await setFields(owner, cid, tyne, { victories: 3 });
  await setFields(owner, cid, ors, { victories: 4 });
  await setFields(owner, cid, chief, { stamina: 80, organization: 'Leader' });
  await setFields(owner, cid, gobs, { stamina: 5, organization: 'Minion' });
  const made = await owner.api(`/campaigns/${cid}/pages/${place}/encounters`, {
    method: 'POST', headers: JSON_HEADERS,
    body: JSON.stringify({
      kind: 'fight', name: 'Ambush at the Lastwell', ready: true, heroes: [tyne, ors], stages: [],
      creatures: [
        { id: 'r1', entityId: gobs, name: 'Goblin skirmishers', count: 4, group: 'A', start: 'seen' },
        { id: 'r2', entityId: chief, name: 'Bugbear chief', count: 1, group: 'B', start: 'seen' }
      ]
    })
  });
  assert.equal(made.status, 201, 'the fight was not made: ' + JSON.stringify(made.body).slice(0, 200));

  await owner.go(`/campaigns/${cid}`);
  await page.locator('[data-dms-toggle]').click();
  await page.locator('.dms-dock').waitFor({ state: 'visible' });
  await screenCard(page, 'fight');
  const card = page.locator('[data-dms-sec="fight"]');
  // A practice first: it opens in the same card, takes a hit, and ends with
  // everyone as they were and the fight still waiting to start.
  await card.getByRole('button', { name: /^Practise / }).first().click();
  await card.getByText('nothing is kept', { exact: false }).first().waitFor();
  await card.locator('.erun-bar').waitFor();
  await pictures(page, 'practice', card);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(700);
  await pictures(page, 'practice-phone');
  assert.ok(await card.locator('.erun-bar').isVisible(), 'the practice left the card on a phone');
  await page.setViewportSize(DESK.viewport);
  await page.waitForTimeout(700);
  await card.getByRole('button', { name: 'End practice' }).first().click();
  await card.getByRole('button', { name: 'End it' }).click();
  await card.getByText('Everyone is back as they were').first().waitFor();
  const held = await owner.api(`/campaigns/${cid}/encounter-run`);
  assert.ok(!(held.body && held.body.run), 'the practice started the real fight');

  await card.getByRole('button', { name: /^Start/ }).first().click();
  await card.locator('.erun-bar').waitFor();
  if (!(await card.locator('.erun-sides').count())) {
    t.skip('the installed Draw Steel package has no fight rules yet');
    return;
  }

  // Before round 1: who goes first, both pools at their start.
  await card.locator('.erun-first').waitFor();
  assert.match(await card.locator('.erun-round').innerText(), /Round 1 · who goes first\?/);
  const malice = card.locator('.erun-side[data-side="enemies"] .erun-pool-n');
  const tokens = card.locator('.erun-side[data-side="heroes"] .erun-pool-n');
  assert.equal(await malice.innerText(), '6', 'Malice opens at the average Victories plus round 1');
  assert.equal(await tokens.innerText(), '2', 'hero tokens open at the number of heroes');
  const squad = card.locator('.erun-line', { hasText: 'Goblin skirmishers' });
  assert.match(await squad.innerText(), /squad of 4/);
  assert.equal(await squad.locator('.erun-box').count(), 1, 'the squad has more than one box');
  assert.equal(await squad.locator('.erun-box').inputValue(), '20');
  const leader = card.locator('.erun-line', { hasText: 'Bugbear chief' });
  assert.equal(await leader.locator('.erun-va-dot').count(), 3);
  await pictures(page, 'who-first', page.locator('.dms-dock'));

  // The heroes go first; marking Tyne passes the pick to the enemies.
  await card.getByRole('button', { name: 'Heroes go first' }).click();
  await card.locator('.erun-side.erun-up[data-side="heroes"]').waitFor();
  await card.getByRole('button', { name: 'Tyne has acted' }).click();
  await card.locator('.erun-side.erun-up[data-side="enemies"]').waitFor();
  assert.match(await card.locator('.erun-round').innerText(), /enemies pick/);

  // The squad takes 6 damage: one minion down. The leader uses a villain action
  // and the Director spends 2 Malice.
  await squad.locator('.erun-box').fill('14');
  await squad.locator('.erun-box').press('Enter');
  await card.locator('.erun-line', { hasText: '3 of 4 left' }).waitFor();
  await leader.getByRole('button', { name: 'Villain action 1' }).click();
  await card.locator('.erun-side[data-side="enemies"]').getByRole('button', { name: /One less/ }).click();
  await card.locator('.erun-side[data-side="enemies"]').getByRole('button', { name: /One less/ }).click();
  assert.equal(await malice.innerText(), '4');
  await card.getByRole('button', { name: 'Goblin skirmishers has acted' }).click();
  await pictures(page, 'mid-round', page.locator('.dms-dock'));

  // Everyone acts; Next round clears the marks and grows Malice by 2 + 2.
  await card.getByRole('button', { name: 'Orsolya has acted' }).click();
  await card.getByRole('button', { name: 'Bugbear chief has acted' }).click();
  assert.match(await card.locator('.erun-round').innerText(), /everyone has acted/);
  await card.getByRole('button', { name: 'Next round' }).click();
  assert.match(await card.locator('.erun-round').innerText(), /Round 2 · heroes pick/);
  assert.equal(await malice.innerText(), '8');
  assert.equal(await card.locator('.erun-acted-btn[aria-pressed="true"]').count(), 0);

  // It all survives a reload.
  await page.waitForTimeout(900);
  await owner.go(`/campaigns/${cid}`);
  // The screen remembers it was open, so open it only if it isn't.
  await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
  if (!(await page.locator('.dms-dock').isVisible())) await page.locator('[data-dms-toggle]').click();
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="fight"]'); if (b && b.getAttribute('aria-pressed') !== 'true') b.click(); });
  await card.locator('.erun-sides').waitFor();
  assert.equal(await malice.innerText(), '8');
  assert.match(await card.locator('.erun-line', { hasText: 'Goblin skirmishers' }).innerText(), /3 of 4 left/);
  assert.equal(await card.locator('.erun-va-dot.erun-used').count(), 1);
  owner.assertClean();
});
