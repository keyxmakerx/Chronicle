// table_limits.spec.mjs: table limits and the pause, walked as the people at a
// table do. A player sets limits and sees only their own; the Director opens
// one list without names, a Scribe and the other player never get it; "view as
// player" opens nobody's limits. A player presses the hand on the Table, the
// Director's open page says someone asked, never who, and Got it clears it for
// the whole DM team, on a desktop and on a phone. A player who leaves takes
// their limits with them.
//
// Set LIVE_SHOTS to a folder to also save pictures there.
//
// RUN: tools/live-checks.sh test/live/table_limits.spec.mjs

import { test, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, done, once, resetErrors, screenCard } from './_live.mjs';

after(done);

const SHOTS = process.env.LIVE_SHOTS || '';
const WORDS = 'Teeth coming loose';
const shot = async (who, name) => { if (SHOTS) await who.page.screenshot({ path: `${SHOTS}/${name}.png` }); };
const json = (who, url, method, body) => who.api(url, { method, body: body && JSON.stringify(body), headers: { 'Content-Type': 'application/json' } });

// Every text body, address and socket message the person's browser is sent.
function record(who) {
  const seen = [];
  who.page.on('response', async (r) => {
    seen.push(r.url());
    try { if (/text\/html|json/.test(r.headers()['content-type'] || '')) seen.push(await r.text()); } catch { /* a redirect has no body */ }
  });
  who.page.on('websocket', (ws) => ws.on('framereceived', (f) => seen.push('ws ' + String(f.payload))));
  return seen;
}

const table = once(async () => {
  const dsf = SHOTS ? 2 : 1;
  const context = { deviceScaleFactor: dsf };
  const owner = await person({ tag: 'tl-owner', name: 'Olive Owner', context });
  const co = await person({ tag: 'tl-co', name: 'Cody Codm', context: { viewport: { width: 390, height: 844 }, deviceScaleFactor: dsf, hasTouch: true, isMobile: true } });
  const player = await person({ tag: 'tl-player', name: 'Pat Player', context });
  const other = await person({ tag: 'tl-other', name: 'Quinn Player', context: { viewport: { width: 390, height: 844 }, deviceScaleFactor: dsf, hasTouch: true, isMobile: true, colorScheme: 'dark' } });
  const scribe = await person({ tag: 'tl-scribe', name: 'Sam Scribe', context });
  const cid = await newCampaign(owner, 'Table limits walk');
  await addMember(owner, cid, co);
  await addMember(owner, cid, player);
  await addMember(owner, cid, other);
  await addMember(owner, cid, scribe, 'scribe');
  await co.go(`/campaigns/${cid}`);
  const id = await co.page.locator('.tt-host').getAttribute('data-user-id');
  assert.equal((await owner.api(`/campaigns/${cid}/dm-grants`, { method: 'PUT', body: { user_ids: [id] } })).status, 200);
  const t = { owner, co, player, other, scribe, cid, url: `/campaigns/${cid}/table-limits`, pause: `/campaigns/${cid}/table-pause` };
  t.playerID = await player.go(`/campaigns/${cid}`).then(() => player.page.locator('.tt-host').getAttribute('data-user-id'));
  return t;
});
beforeEach(async () => { const t = await table(); resetErrors(t.owner, t.co, t.player, t.other, t.scribe); });

test('a player sets limits and sees what the Director gets from them', async () => {
  const { player, url } = await table();
  const { page } = player;
  await player.go(url);
  const row = (key) => page.locator(`[data-tl-row][data-key="${key}"]`);
  const first = await page.locator('[data-tl-row]').evaluateAll((rows) => rows.slice(0, 2).map((r) => r.dataset.key));
  for (const [key, level] of [[first[0], 'fade'], [first[1], 'no']]) {
    await Promise.all([page.waitForResponse((r) => r.request().method() === 'PUT' && r.ok()), row(key).locator(`[data-tl-level="${level}"]`).click()]);
  }
  await page.click('[data-tl-open]');
  await page.fill('#tl-new', WORDS);
  await Promise.all([page.waitForResponse((r) => r.request().method() === 'PUT' && r.ok()), page.click('[data-tl-form] button[type="submit"]')]);
  await page.locator('[data-tl-row][data-own]').waitFor();
  assert.match(await page.locator('[data-tl-sees="no"] dd').textContent(), new RegExp(WORDS));
  await player.go(url);
  assert.equal(await row(first[0]).locator('[data-tl-level="fade"]').getAttribute('aria-pressed'), 'true', 'the pick was not kept');
  await shot(player, 'built-player');
  player.assertClean();
});

test('the Director gets one list without names, and nobody else gets it', async () => {
  const { owner, co, other, scribe, url } = await table();
  await json(co, url, 'PUT', { own: 'Paper cuts', level: 'fade' });
  for (const who of [owner, co]) {
    await who.go(url);
    const main = await who.page.locator('#main-content').innerHTML();
    assert.ok(main.includes(WORDS), `${who.name} does not get the list`);
    assert.ok(!main.includes('Pat Player'), 'the list names a player');
  }
  await shot(owner, 'built-director');
  await shot(co, 'built-codm-phone');
  for (const who of [other, scribe]) {
    const seen = record(who);
    await who.go(url);
    assert.equal(await who.page.locator('[data-tl-row]').count() > 0, true, `${who.name} has a page of their own`);
    assert.ok(!seen.join('\n').includes(WORDS), `${who.name} was sent another member's words`);
  }
  await shot(other, 'built-player-phone-dark');
});

test('view as player opens nobody’s limits', async () => {
  const { co, cid, url } = await table();
  await co.api(`/campaigns/${cid}/toggle-view-mode`, { method: 'POST' });
  await co.go(url);
  const main = await co.page.locator('#main-content').innerHTML();
  assert.ok(!main.includes(WORDS) && !main.includes('Paper cuts'), 'the preview shows real limits');
  assert.equal(await co.page.locator('[data-tl-level][aria-pressed="true"]:not([data-tl-level="fine"])').count(), 0);
  assert.equal(await co.page.locator('[data-tl-level]:not([disabled])').count(), 0, 'the preview can be changed');
  await co.api(`/campaigns/${cid}/toggle-view-mode`, { method: 'POST' });
});

test('the hand asks for a pause; the DM team is told, never who; Got it clears it for all', async () => {
  const { owner, co, player, other, scribe, cid, playerID, pause } = await table();
  const told = [record(owner), record(co)], quiet = [record(other), record(scribe)];
  await owner.go(`/campaigns/${cid}`);
  await co.go(`/campaigns/${cid}`);
  await other.go(`/campaigns/${cid}`);
  await scribe.go(`/campaigns/${cid}`);
  await player.go(`/campaigns/${cid}`);
  await player.page.locator('[data-tt-tab]').click();
  // On a computer a player's Table is a card on their screen, not the drawer.
  await screenCard(player.page, 'rolls');
  const hand = player.page.locator('[data-tt-mount] [data-tt-ask]');
  assert.match(await hand.textContent(), /Pause or skip/);
  await hand.click();
  await player.page.locator('[data-tt-mount] .tt-asked:not([hidden])').waitFor();
  assert.match(await player.page.locator('[data-tt-mount] .tt-asked').textContent(), /^Asked\. .*without your name/);
  await shot(player, 'built-hand');

  await owner.page.locator('body > #tt-pause').waitFor();
  assert.equal(await owner.page.evaluate(() => document.activeElement === document.body || !document.activeElement.closest('#tt-pause')), true, 'the notice took focus');
  await shot(owner, 'built-notice');
  await co.page.locator('#tt-drawer #tt-pause').waitFor();
  await co.page.waitForTimeout(500);
  await shot(co, 'built-notice-phone');
  const live = told.map((s) => s.filter((x) => x.startsWith('ws ') && x.includes('table.pause')));
  for (const frames of live) {
    assert.ok(frames.length > 0, 'a Director was not told');
    assert.ok(!frames.join().includes(playerID), 'the message says who asked');
  }
  for (const s of quiet) assert.ok(!s.join('\n').includes('table.pause"'), 'someone outside the DM team was told');
  for (const who of [player, other, scribe]) {
    assert.equal((await who.api(pause)).status, 404);
    assert.equal((await who.api(pause, { method: 'DELETE' })).status, 404);
  }

  // Opening the drawer keeps the notice, now inside it.
  await owner.page.locator('[data-tt-tab]').click();
  await owner.page.locator('#tt-drawer #tt-pause').waitFor();
  await shot(owner, 'built-notice-drawer');
  await owner.page.locator('#tt-pause [data-tt-gotit]').click();
  await owner.page.locator('#tt-pause').waitFor({ state: 'detached' });
  await co.page.locator('#tt-pause').waitFor({ state: 'detached' });
  assert.deepEqual((await owner.api(pause)).body, { waiting: false });
  for (const who of [owner, co, player]) who.assertClean();
});

test('a Director looking as a player is still told', async () => {
  const { owner, player, cid, pause } = await table();
  await owner.api(`/campaigns/${cid}/toggle-view-mode`, { method: 'POST' });
  await owner.go(`/campaigns/${cid}`);
  assert.equal((await player.api(pause, { method: 'POST' })).status, 200);
  await owner.page.locator('#tt-pause').waitFor();
  await owner.page.locator('#tt-pause [data-tt-gotit]').click();
  await owner.page.locator('#tt-pause').waitFor({ state: 'detached' });
  await owner.api(`/campaigns/${cid}/toggle-view-mode`, { method: 'POST' });
});

test('a player who leaves takes their limits with them', async () => {
  const { owner, player, cid, url } = await table();
  await player.api(`/campaigns/${cid}/leave`, { method: 'POST' });
  await owner.go(url);
  assert.ok(!(await owner.page.locator('#main-content').innerHTML()).includes(WORDS));
});
