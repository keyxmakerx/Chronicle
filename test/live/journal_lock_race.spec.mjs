// journal_lock_race.spec.mjs — words typed into a shared note just before the
// page hears that someone else is editing it.
//
// The note goes read-only and shows the other person's text, so the words
// typed in that gap leave the screen; they must be offered back, and kept in
// a note only their writer can see.
//
// RUN: tools/live-checks.sh test/live/journal_lock_race.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, api, go, done } from './_live.mjs';

after(done);

test('words typed before the edit lock is refused can be kept', async () => {
  const owner = await person({ tag: 'lockown' });
  const player = await person({ tag: 'lockpl' });
  const cid = await newCampaign(owner, 'Lock race');
  await addMember(owner, cid, player, 'player');
  await enableAddons(owner, cid, ['notes']);
  const send = (who, path, method, body) => api(who.page, `/campaigns/${cid}/notes${path}`, {
    method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body),
  });
  await go(owner.page, `/campaigns/${cid}`);
  const made = await send(owner, '', 'POST', { title: 'Harbour watch ' + 'é'.repeat(90), content: [], visibility: 'party' });
  assert.ok(made.ok, JSON.stringify(made.body).slice(0, 200));

  const { page } = player;
  await go(page, `/campaigns/${cid}/journal/${made.body.id}`);
  const text = page.locator('.ed-body .ProseMirror');
  await text.waitFor();
  // The answer takes longer than the autosave waits.
  await page.route(/\/lock$/, async (r) => { await new Promise((ok) => setTimeout(ok, 2500)); await r.continue(); });
  assert.ok((await send(owner, `/${made.body.id}/lock`, 'POST')).ok);
  await text.click();
  await page.keyboard.type('The tide turned early');

  await page.getByRole('button', { name: 'Keep it in a new note' }).click();
  await page.getByText('which only you can see').waitFor();
  assert.doesNotMatch(await text.innerText(), /tide/, 'the shared note keeps to its own text');
  const list = (await send(player, '', 'GET')).body;
  const kept = (list.data || list).find((n) => /what I typed/.test(n.title));
  assert.equal(kept.visibility, 'private');
  assert.match((await send(player, `/${kept.id}`, 'GET')).body.entryHtml, /The tide turned early/);
});
