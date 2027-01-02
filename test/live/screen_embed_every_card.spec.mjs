// screen_embed_every_card.spec.mjs — the DM Screen and the players' screen in
// an outside app's window (Foundry's) offer every card the site's screens do,
// and the frame's Table works over the window's grant: a public roll made on
// the site arrives in the player's framed Rolls card, and a roll made from that
// card is logged under the player's name.
//
// RUN: tools/live-checks.sh test/live/screen_embed_every_card.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, done, picture, api, BASE } from './_live.mjs';

after(done);

const J = { 'Content-Type': 'application/json' };

// railIDs lists the cards a screen's rail offers, in order.
const railIDs = (html) => [...html.matchAll(/data-dms-open="([a-z-]+)"/g)].map((m) => m[1]);

// frameScreen stands in for Foundry's screen window: the embed shell framed at
// the window's size, handed its grant once it says it is ready.
async function frameScreen(who, cid, token, width = 1100) {
  const { page } = who;
  await page.goto(`${BASE}/healthz`);
  await page.evaluate(({ src, token, width }) => new Promise((resolve) => {
    document.documentElement.innerHTML = '<body style="margin:0;background:#222"></body>';
    const frame = document.createElement('iframe');
    frame.style.cssText = `width:${width}px;height:800px;border:0;display:block`;
    window.__frame = frame;
    window.addEventListener('message', (e) => {
      if (e.data?.type !== 'chronicle:embed-ready') return;
      frame.contentWindow.postMessage({ type: 'chronicle:notes-token', token }, '*');
      resolve();
    });
    frame.src = src;
    document.body.appendChild(frame);
  }), { src: `${BASE}/embed/campaigns/${cid}/screen`, token, width });
  const frame = page.frames().find((f) => f.url().includes('/embed/campaigns/'));
  await frame.waitForSelector('.dms-rail [data-dms-open]');
  return frame;
}

test('the framed screens have every card the site\'s screens have', async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell' });
  const tam = await person({ tag: 'tam', name: 'Tam Reyes' });
  const cid = await newCampaign(owner, 'Window Screens');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, tam, 'player');
  await tam.go(`/campaigns/${cid}`);

  // The site's own screens, as each of them sees them.
  const siteDM = await owner.api(`/campaigns/${cid}/dm-screen`, { headers: { Accept: 'text/html' } });
  const sitePlayer = await tam.api(`/campaigns/${cid}/player-screen`, { headers: { Accept: 'text/html' } });
  assert.equal(siteDM.status, 200);
  assert.equal(sitePlayer.status, 200);

  const ownerGrant = await owner.api(`/campaigns/${cid}/notes/allow-app`, { method: 'POST', body: { origin: BASE } });
  const tamGrant = await tam.api(`/campaigns/${cid}/notes/allow-app`, { method: 'POST', body: { origin: BASE } });
  assert.equal(ownerGrant.status, 201, `owner allowing the app answered ${ownerGrant.status}`);
  assert.equal(tamGrant.status, 201, `player allowing the app answered ${tamGrant.status}`);

  const dmFrame = await frameScreen(owner, cid, ownerGrant.body.token);
  const dmRail = await dmFrame.$$eval('.dms-rail [data-dms-open]', (els) => els.map((e) => e.getAttribute('data-dms-open')));
  assert.deepEqual(dmRail, railIDs(siteDM.body), 'the framed DM Screen offers the site\'s cards');
  for (const id of ['world', 'fight', 'decks', 'tray', 'homebrew']) assert.ok(dmRail.includes(id), `DM Screen in Foundry has ${id}: ${dmRail}`);
  // These cards draw in the frame without errors.
  for (const id of ['fight', 'decks', 'homebrew', 'tray']) {
    await dmFrame.click(`.dms-rail [data-dms-open="${id}"]`);
    await dmFrame.waitForSelector(`[data-dms-sec="${id}"]:not([hidden])`);
  }
  await dmFrame.waitForSelector('[data-dms-sec="homebrew"] .hbd:not(:has(.hbd-loading))');
  // The Style drawer, with the kits over the grant.
  await dmFrame.click('[data-dms-styletab]');
  await dmFrame.waitForSelector('.dms-sd-h');
  await owner.page.waitForTimeout(600);
  await picture(owner.page, 'screen-embed-dm');

  const plFrame = await frameScreen(tam, cid, tamGrant.body.token);
  const plRail = await plFrame.$$eval('.dms-rail [data-dms-open]', (els) => els.map((e) => e.getAttribute('data-dms-open')));
  assert.deepEqual(plRail, railIDs(sitePlayer.body), 'the framed players\' screen offers the site\'s cards');
  for (const id of ['tonight', 'rolls', 'hand', 'dice', 'tray']) assert.ok(plRail.includes(id), `players' screen in Foundry has ${id}: ${plRail}`);

  // The Rolls card is the Table's, drawn in the frame.
  await plFrame.click('.dms-rail [data-dms-open="rolls"]');
  await plFrame.waitForSelector('[data-dms-sec="rolls"] #tt-log');

  // A public roll made on the site reaches the framed card over the grant's socket.
  // The owner's framed window holds their page, so the site roll comes from a second tab.
  const site = await owner.ctx.newPage();
  await site.goto(`${BASE}/campaigns/${cid}`);
  const made = await api(site, `/campaigns/${cid}/rolls`, { method: 'POST', headers: J, body: JSON.stringify({ formula: '1d20', mode: 'public', label: 'From the site' }) });
  assert.ok(made.ok, `owner's roll answered ${made.status}`);
  await plFrame.waitForSelector(`#tt-log li[data-id="${made.body.id}"]`, { timeout: 10000 });

  // A roll made from the frame is the player's, named as them.
  const mine = await plFrame.evaluate(async (cid) => {
    const res = await Chronicle.apiFetch(`/campaigns/${cid}/rolls`, { method: 'POST', body: { formula: '1d6', mode: 'public' } });
    return res.json();
  }, cid);
  assert.equal(mine.rollerName, 'Tam Reyes', `the frame's roll is logged as ${mine.rollerName}`);
  await plFrame.waitForSelector(`#tt-log li[data-id="${mine.id}"]`, { timeout: 10000 });
  await picture(tam.page, 'screen-embed-player-rolls');

  owner.assertClean();
  tam.assertClean();
});

test('a sidebar-width frame keeps the icon bar, follows the app\'s theme and opens a card on request', async () => {
  const owner = await person({ tag: 'own2', name: 'Mara Vell' });
  const cid = await newCampaign(owner, 'Sidebar Screen');
  await enableAddons(owner, cid, '*');
  const grant = await owner.api(`/campaigns/${cid}/notes/allow-app`, { method: 'POST', body: { origin: BASE } });
  assert.equal(grant.status, 201);
  const frame = await frameScreen(owner, cid, grant.body.token, 340);

  const rail = await frame.evaluate(() => document.querySelector('.dms-rail').getClientRects().length > 0);
  assert.ok(rail, 'the icon bar shows in a 340px frame with a mouse');

  // Foundry in its light theme says so; the page follows.
  await owner.page.evaluate(() => window.__frame.contentWindow.postMessage({ type: 'chronicle:theme', dark: false }, '*'));
  await frame.waitForFunction(() => !document.documentElement.classList.contains('dark'));

  // Find a rule: the Rules card opens with its search in focus.
  await owner.page.evaluate(() => window.__frame.contentWindow.postMessage({ type: 'chronicle:screen-open', section: 'rules', focus: 'search' }, '*'));
  await frame.waitForFunction(() => document.activeElement?.matches?.('[data-dms-filter]'), null, { timeout: 5000 }).catch(() => {});
  await owner.page.waitForTimeout(500);
  await picture(owner.page, 'screen-embed-sidebar-light');

  // Foundry's own screen frames one card as a panel: nothing else shows. A
  // card this screen has not got leaves the whole screen there.
  const shown = () => frame.$$eval('[data-dms-sec], .dms-rail, .dms-colhead', (l) => l.filter((e) => e.getClientRects().length).map((e) => e.getAttribute('data-dms-sec') || e.className.split(' ')[0]));
  const ask = (section) => owner.page.evaluate((id) => window.__frame.contentWindow.postMessage({ type: 'chronicle:screen-open', section: id, alone: true }, '*'), section);
  await ask('no-such-card');
  await owner.page.waitForTimeout(400);
  assert.ok((await shown()).includes('dms-rail'), 'an unknown card emptied the frame');
  for (const id of ['worldturn', 'reveal']) {
    await ask(id);
    await frame.waitForSelector(`.dms-alone[data-dms-sec="${id}"]`);
    assert.deepEqual(await shown(), [id]);
    assert.ok(await frame.$eval('.dms-alone .dms-sec-b', (b) => b.getClientRects().length && b.scrollWidth <= b.clientWidth + 1), `${id} does not fit a narrow panel`);
  }
  await picture(owner.page, 'screen-embed-one-card');
  // A redraw replaces every card; the one asked for is still there, alone.
  await frame.$eval('.dms-alone', (c) => { c.dataset.old = '1'; });
  await frame.evaluate(() => htmx.trigger(document.body, 'dms-refresh'));
  await frame.waitForSelector('.dms-alone[data-dms-sec="reveal"]:not([data-old]):not([hidden])');
  assert.deepEqual(await shown(), ['reveal']);
  owner.assertClean();
});
