// kept_words_sign_out.spec.mjs — words Chronicle holds for one person after
// they log out, or someone else signs in, in the same browser.
//
// An open tab isn't reloaded when another tab logs out, so an unsent player
// note and the journal's offer to keep refused words are checked there.
//
// RUN: tools/live-checks.sh test/live/kept_words_sign_out.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, api, go, signIn, done } from './_live.mjs';

after(done);

test('kept words leave with the person who wrote them', async () => {
  const owner = await person({ tag: 'keepown' });
  const ana = await person({ tag: 'keepana' });
  const bo = await person({ tag: 'keepbo' });
  const cid = await newCampaign(owner, 'Kept words');
  await addMember(owner, cid, ana, 'player');
  await addMember(owner, cid, bo, 'player');
  await enableAddons(owner, cid, ['notes']);
  const send = (who, path, method, body) => api(who.page, `/campaigns/${cid}/notes${path}`, {
    method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body),
  });
  await go(owner.page, `/campaigns/${cid}`);
  const note = (await send(owner, '', 'POST', { title: 'Harbour watch', content: [], visibility: 'party' })).body;

  // The journal's offer is on screen in one tab.
  const tab = ana.page;
  await go(tab, `/campaigns/${cid}/journal/${note.id}`);
  const text = tab.locator('.ed-body .ProseMirror');
  await text.waitFor();
  await tab.route(/\/lock$/, async (r) => { await new Promise((ok) => setTimeout(ok, 800)); await r.continue(); });
  assert.ok((await send(owner, `/${note.id}/lock`, 'POST')).ok);
  await text.click();
  await tab.keyboard.type('The tide turned early');
  const offer = tab.getByRole('button', { name: 'Keep it in a new note' });
  await offer.waitFor();

  // Another tab logs out, then someone else signs in there.
  const second = await ana.ctx.newPage();
  await go(second, `/campaigns/${cid}`);
  await second.evaluate(() => document.querySelector('form[action="/logout"]').submit());
  await second.waitForURL(/\/login/);
  await offer.waitFor({ state: 'detached' });

  await signIn({ ...ana, page: second, email: bo.email, password: bo.password }, { register: false });
  assert.equal(await tab.evaluate(() => Chronicle.sameReader()), false);
  assert.equal(await offer.count(), 0);
  await go(second, `/campaigns/${cid}`);
  const list = (await api(second, `/campaigns/${cid}/notes`, {})).body;
  assert.ok(!(list.data || list).some((n) => /what I typed/.test(n.title)));
});
