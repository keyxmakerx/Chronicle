// live_two_screens.spec.mjs — two people looking at the same thing.
//
// Covers: 1 (two DMs change one fight at once: both changes are kept, and a
// value both changed is named, not dropped), 2 (an idle DM screen follows the
// other, and a player and a Scribe are sent no word of the fight), 3 (a
// tracker change reaches a player's open page, and a hidden tracker's change
// sends them nothing), 4 (a co-DM who joined as a player adds, moves and
// removes pins and drawings; a plain player is refused each).
//
// RUN: tools/live-checks.sh test/live/live_two_screens.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, enableAddons, addMember, newPage, done, once } from './_live.mjs';

after(done);

const json = (method, body) => ({ method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const eventually = async (fn, what) => {
  for (let i = 0; i < 40; i++) { if (await fn()) return; await sleep(250); }
  assert.fail(what);
};
const ok = (r, what) => { assert.ok(r.ok, `${what} answered ${r.status}: ${JSON.stringify(r.body).slice(0, 200)}`); return r.body; };

// Every socket frame a person's pages are sent, by type.
function heard(who) {
  const types = [];
  who.page.on('websocket', (ws) => ws.on('framereceived', (f) => {
    try { types.push(JSON.parse(f.payload).type); } catch { /* not ours */ }
  }));
  return types;
}

const table = once(async () => {
  const owner = await person({ tag: 'two-own', name: 'Two Owner' });
  const codm = await person({ tag: 'two-codm', name: 'Two Co-DM' });
  const scribe = await person({ tag: 'two-scr', name: 'Two Scribe' });
  const player = await person({ tag: 'two-ply', name: 'Two Player' });
  const sent = { codm: heard(codm), scribe: heard(scribe), player: heard(player) };
  const cid = await newCampaign(owner, 'Two screens');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, codm, 'player');
  await addMember(owner, cid, scribe, 'scribe');
  await addMember(owner, cid, player, 'player');
  const C = `/campaigns/${cid}`;
  await codm.go(C);
  const codmId = await codm.page.evaluate(() => document.querySelector('[data-user-id]').getAttribute('data-user-id'));
  await owner.go(C);
  ok(await owner.api(`${C}/dm-grants`, json('PUT', { user_ids: [codmId] })), 'granting the co-DM');
  const page = await newPage(owner, cid, 'Character', 'Ambush Ground');
  ok(await owner.api(`${C}/entities/${page}/permissions`, json('PUT', { visibility: 'default', is_private: false })), 'sharing the page');
  return { owner, codm, scribe, player, sent, cid, C, page };
});

// Open the DM Screen on its Fight card.
async function openRunner(who, t) {
  await who.go(t.C);
  await who.page.locator('[data-dms-toggle]').click();
  await who.page.evaluate(() => { const b = document.querySelector('[data-dms-open="fight"]'); if (b.getAttribute('aria-pressed') !== 'true') b.click(); });
  await who.page.locator('[data-dms-sec="fight"] .erun-order li').first().waitFor();
}
const fightNow = async (t) => ok(await t.owner.api(`${t.C}/encounter-run`), 'reading the fight').run;
const initBox = (who, n) => who.page.locator('[data-dms-sec="fight"] .erun-order li').nth(n).locator('input').first();
const setBox = async (who, n, v) => { await initBox(who, n).fill(String(v)); await initBox(who, n).press('Tab'); };

test('two DMs change one fight and nothing is lost', async () => {
  const t = await table();
  const { owner, codm, C } = t;
  const enc = ok(await owner.api(`${C}/pages/${t.page}/encounters`, json('POST', { name: 'Gate', creatures: [{ id: 'gob', name: 'Goblin', count: 1 }, { id: 'ogre', name: 'Ogre', count: 1 }], ready: true })), 'making the encounter');
  ok(await owner.api(`${C}/encounter-run`, json('POST', { encounterId: enc.id })), 'starting the fight');
  await openRunner(owner, t);
  await openRunner(codm, t);
  await t.scribe.go(C);
  await t.player.go(C);
  await sleep(1500);
  t.sent.player.length = 0; t.sent.scribe.length = 0; t.sent.codm.length = 0;

  // An idle screen follows.
  await setBox(owner, 0, 11);
  await eventually(async () => (await initBox(codm, 0).inputValue()) === '11', 'the co-DM screen did not follow');
  assert.ok(t.sent.codm.includes('fight.changed'), 'the co-DM was not told');

  // Both at once, different lines: hold each save back so they cross.
  const slow = async (who) => who.page.route('**/encounter-run', async (route) => {
    if (route.request().method() === 'PUT') await sleep(1200);
    await route.continue();
  });
  await slow(owner); await slow(codm);
  await Promise.all([setBox(owner, 0, 14), setBox(codm, 1, 7)]);
  await eventually(async () => { const r = await fightNow(t); return r.lines[0].init === 14 && r.lines[1].init === 7; }, 'one of two changes made at once was lost');
  for (const who of [owner, codm]) {
    await eventually(async () => (await initBox(who, 0).inputValue()) === '14' && (await initBox(who, 1).inputValue()) === '7', 'a screen did not end on both changes');
  }

  // Both at once, the same value: one wins and the other is told what was not saved.
  await Promise.all([setBox(owner, 0, 3), setBox(codm, 0, 5)]);
  await eventually(async () => (await owner.page.locator('[data-dms-sec="fight"] .erun-lost').count()) + (await codm.page.locator('[data-dms-sec="fight"] .erun-lost').count()) === 1, 'neither DM was told their number was not saved');
  const loser = (await owner.page.locator('[data-dms-sec="fight"] .erun-lost').count()) ? { who: owner, v: 3 } : { who: codm, v: 5 };
  const said = await loser.who.page.locator('[data-dms-sec="fight"] .erun-lost').innerText();
  assert.match(said, new RegExp(`initiative ${loser.v} \\(it is ${loser.v === 3 ? 5 : 3} now\\)`));
  await loser.who.page.getByRole('button', { name: 'Got it' }).click();
  assert.equal(await loser.who.page.locator('[data-dms-sec="fight"] .erun-lost').count(), 0);

  assert.ok(!t.sent.player.includes('fight.changed'), 'a player was told of the fight');
  assert.ok(!t.sent.scribe.includes('fight.changed'), 'a Scribe was told of the fight');
  owner.page.unroute('**/encounter-run'); codm.page.unroute('**/encounter-run');
});

test('a tracker change reaches an open page, and a hidden one says nothing', async () => {
  const t = await table();
  const { owner, player, C } = t;
  await owner.go(`${C}/entities/${t.page}`);
  const typeId = await owner.page.locator('#sidebar-entity-tree').getAttribute('data-entity-type-id');
  ok(await owner.api(`${C}/entity-types/${typeId}/layout`, json('PUT', { layout: { rows: [{ id: 'r1', columns: [{ id: 'c1', width: 12, blocks: [{ id: 'b0', type: 'title' }, { id: 'b1', type: 'trackers' }] }] }] } })), 'adding the block');
  const place = async (name, visibility) => {
    const k = ok(await owner.api(`${C}/tracker-kinds`, json('POST', { name, shape: 'count', min: 0, max: 99, visibility })), 'making a kind');
    return ok(await owner.api(`${C}/trackers/page/${t.page}`, json('POST', { kindId: k.id, visibility })), 'placing it');
  };
  const doom = await place('Doom', 'everyone');
  const secret = await place('Secret clock', 'directors');
  const add = async (tr, n) => ok(await owner.api(`${C}/trackers/page/${t.page}/log`, json('POST', { trackerId: tr.id, kindId: tr.kindId, op: 'add', amount: n })), 'logging');

  await player.go(`${C}/entities/${t.page}`);
  const block = player.page.locator('[data-widget="trackers"]');
  await block.getByText('Doom').waitFor();
  await sleep(1500);
  t.sent.player.length = 0;
  await add(secret, 3);
  await sleep(2000);
  assert.deepEqual(t.sent.player.filter((x) => String(x).startsWith('trackers.')), [], 'a hidden tracker moved and the player was told');
  await add(doom, 7);
  await eventually(async () => /\b7\b/.test(await block.innerText()), 'the tracker did not update on the open page');
  assert.ok(!(await block.innerText()).includes('Secret clock'), 'the hidden tracker reached the player');
  assert.ok(!t.sent.player.includes('trackers.changed'), 'the Director-only notice reached a player');
});

test('a co-DM who is a player writes pins and drawings; a plain player cannot', async () => {
  const t = await table();
  const { owner, codm, player, C } = t;
  const map = ok(await owner.api(`${C}/maps`, json('POST', { name: 'Vault', image_width: 1000, image_height: 800 })), 'making a map');
  const M = `${C}/maps/${map.id}`;
  const pinOf = (who) => who.api(`${M}/markers`, json('POST', { name: 'Door', x: 40, y: 40 }));
  const lineOf = (who) => who.api(`${M}/drawings`, json('POST', { drawing_type: 'rectangle', points: [{ x: 10, y: 10 }, { x: 20, y: 20 }], stroke_color: '#ff0000', stroke_width: 2 }));
  const theirs = ok(await pinOf(owner), 'the owner pinning');
  const drawn = ok(await lineOf(owner), 'the owner drawing');

  await codm.go(M);
  assert.ok(await codm.page.locator('[data-tool="pin"]').count(), 'the co-DM has no pin tool');
  const mine = ok(await pinOf(codm), 'the co-DM pinning');
  ok(await codm.api(`${M}/markers/${mine.id}`, json('PUT', { x: 55 })), 'the co-DM moving their pin');
  ok(await codm.api(`${M}/markers/${theirs.id}`, json('PUT', { x: 56 })), 'the co-DM moving the owner\'s pin');
  ok(await codm.api(`${M}/markers/${mine.id}`, { method: 'DELETE' }), 'the co-DM removing their pin');
  const line = ok(await lineOf(codm), 'the co-DM drawing');
  ok(await codm.api(`${M}/drawings/${line.id}`, json('PUT', { stroke_width: 4 })), 'the co-DM changing a drawing');
  ok(await codm.api(`${M}/drawings/${line.id}`, { method: 'DELETE' }), 'the co-DM removing a drawing');
  assert.equal((await codm.api(`${C}/maps`, json('POST', { name: 'No', image_width: 10, image_height: 10 }))).status, 403, 'a co-DM made a map');

  // Given the map, a plain player still writes nothing on it.
  ok(await owner.api(`${C}/dm-grants`, json('PUT', { user_ids: [] })), 'taking the grant back');
  for (const who of [player, codm]) {
    await who.go(C);
    for (const [what, req] of [
      ['pin', () => pinOf(who)],
      ['move pin', () => who.api(`${M}/markers/${theirs.id}`, json('PUT', { x: 1 }))],
      ['remove pin', () => who.api(`${M}/markers/${theirs.id}`, { method: 'DELETE' })],
      ['draw', () => lineOf(who)],
      ['change drawing', () => who.api(`${M}/drawings/${drawn.id}`, json('PUT', { stroke_width: 9 }))],
      ['remove drawing', () => who.api(`${M}/drawings/${drawn.id}`, { method: 'DELETE' })],
    ]) {
      const res = await req();
      assert.ok(res.status === 403 || res.status === 404, `${who.name}: ${what} answered ${res.status}`);
    }
  }
});
