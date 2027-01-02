// A place's notice boards show on its page even when the category layout
// leaves the Notice boards block out, and a link to page?board=<id>#notice-boards
// (the Foundry module's "Edit in Chronicle") opens that board. The Sub-pages
// cards line up under their heading whether or not they carry the amber
// "hidden from players" edge, and the Posts heading lines up with Sub-pages.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, go, picture, done } from './_live.mjs';

after(done);

test('a place shows its boards and lines up its sub-pages', async () => {
  const owner = await person({ tag: 'boards' });
  const cid = await newCampaign(owner, 'Boards and sub-pages');
  const place = await newPage(owner, cid, 'Location', 'Saltreach');

  await go(owner.page, `/campaigns/${cid}/entities/new`);
  const location = { id: await owner.page.locator('select#entity_type_id').evaluate((el) =>
    ([...el.options].find((o) => o.value && /location/i.test(o.textContent)) || {}).value || '') };
  assert.ok(location.id, 'the campaign has a Location category');

  // Two hidden sub-pages and one shown, as in the reported page.
  for (const [name, hidden] of [['Saltreach Politics', true], ['The Guildhouse', true], ['The Ord Apothecary', false]]) {
    const res = await owner.api(`/campaigns/${cid}/entities`, {
      method: 'POST',
      form: { name, entity_type_id: String(location.id), parent_id: place, is_private: String(hidden) },
    });
    assert.ok(res.status < 400, `making ${name} answered ${res.status}`);
  }

  // The default Location layout has no Notice boards block.
  await go(owner.page, `/campaigns/${cid}/entities/${place}`);
  assert.equal(await owner.page.locator('#notice-boards').count(), 0, 'no boards, no block');

  const first = await owner.api(`/campaigns/${cid}/notice-boards/${place}/boards`, {
    method: 'POST', body: JSON.stringify({ name: 'Market board', who: 'dm' }), headers: { 'Content-Type': 'application/json' },
  });
  assert.ok(first.ok, 'first board: ' + JSON.stringify(first.body));
  const second = await owner.api(`/campaigns/${cid}/notice-boards/${place}/boards`, {
    method: 'POST', body: JSON.stringify({ name: 'Guild contract board', who: 'dm' }), headers: { 'Content-Type': 'application/json' },
  });
  assert.ok(second.ok, 'second board: ' + JSON.stringify(second.body));
  const bid = second.body.id || (second.body.board && second.body.board.id);
  assert.ok(bid, 'the new board has an id: ' + JSON.stringify(second.body));

  // The page now draws its boards on its own, at the first board.
  await go(owner.page, `/campaigns/${cid}/entities/${place}`);
  const block = owner.page.locator('#notice-boards');
  await block.locator('.bnm').waitFor();
  assert.equal((await block.locator('.bnm').textContent()).trim(), 'Market board');

  // The Foundry link opens the named board and scrolls to it.
  await go(owner.page, `/campaigns/${cid}/entities/${place}?board=${encodeURIComponent(bid)}#notice-boards`);
  await block.locator('.bnm').waitFor();
  assert.equal((await block.locator('.bnm').textContent()).trim(), 'Guild contract board');
  await owner.page.waitForTimeout(300);
  const top = await block.evaluate((el) => el.getBoundingClientRect().top);
  assert.ok(top >= 0 && top < 200, `the block is scrolled into view (top ${top})`);
  await picture(owner.page, 'place-boards-linked');

  // With no posts yet, Posts waits in the page's quiet line until asked for.
  await owner.page.locator('[data-part-name="a post"]').click();

  // Sub-pages: every card starts with its name, at the same x under the heading.
  await owner.page.evaluate(() => window.scrollTo(0, 0));
  const lines = await owner.page.evaluate(() => {
    const heading = [...document.querySelectorAll('h2.cb-head')].find((h) => h.textContent.trim().startsWith('Sub-pages'));
    const posts = [...document.querySelectorAll('h2.cb-head')].find((h) => h.textContent.trim().startsWith('Posts'));
    const cards = [...document.querySelectorAll('.cb-subpage')];
    const name = (a) => a.querySelector('.min-w-0').getBoundingClientRect();
    const grid = document.querySelector('.cb-subpages').getBoundingClientRect();
    return {
      look: document.documentElement.getAttribute('data-cz-page'),
      heading: heading.getBoundingClientRect().left,
      posts: posts ? posts.getBoundingClientRect().left : null,
      postsSize: posts ? getComputedStyle(posts).fontSize : null,
      headingSize: getComputedStyle(heading).fontSize,
      offsets: cards.map((a) => Math.round(name(a).left - a.getBoundingClientRect().left)),
      firstName: name(cards[0]).left,
      hidden: cards.map((a) => a.hasAttribute('data-dm-only')),
      gridLeft: grid.left,
    };
  });
  assert.equal(lines.look, 'annals', 'a new campaign uses the Annals page look');
  assert.deepEqual(lines.hidden, [true, true, false], 'two sub-pages carry the amber edge');
  assert.equal(new Set(lines.offsets).size, 1, `every card's name starts at the same offset: ${lines.offsets}`);
  assert.ok(Math.abs(lines.firstName - lines.heading) <= 1, `cards line up under the heading (${lines.firstName} vs ${lines.heading})`);
  assert.ok(lines.posts !== null && Math.abs(lines.posts - lines.heading) <= 1, `Posts lines up with Sub-pages (${lines.posts} vs ${lines.heading})`);
  assert.equal(lines.postsSize, lines.headingSize, 'Posts and Sub-pages headings are the same size');
  await owner.page.locator('.cb-subpages').evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await picture(owner.page, 'place-subpages-lined-up');

  owner.assertClean();
  await owner.ctx.close();
});
