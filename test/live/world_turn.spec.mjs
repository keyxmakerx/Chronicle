// world_turn.spec.mjs — a world turn from an empty card to the players' news.
//
// The owner adds two factions, gives one a clock players can see and two
// moves, and lets the other roll. Next day brings the turn. The owner changes
// a step, skips one, keeps the rest and undoes it: the clock, the move and the
// news go back. Kept again, the news is on the players' home, and neither a
// player nor a Scribe is sent anything else of it.
//
// RUN: tools/live-checks.sh test/live/world_turn.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, answerAsk, done, picture } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1280, height: 1100 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };
const SECRET = 'Bribe the harbour watch';
const NEWS = 'The harbour watch has stopped searching ships.';

async function theme(page, dark) {
  await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
  await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
  await page.waitForTimeout(150);
}

async function pictures(page, state, locator) {
  for (const dark of [false, true]) {
    await theme(page, dark);
    await picture(page, `world-turn-${state}-${dark ? 'dark' : 'light'}`, { about: state, locator });
  }
  await theme(page, false);
}

async function openCard(owner, cid) {
  const { page } = owner;
  await owner.go(`/campaigns/${cid}`);
  await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
  if (!(await page.locator('.dms-dock').isVisible())) await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
  await page.locator('.dms-dock').waitFor({ state: 'visible' });
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="worldturn"]'); if (b.getAttribute('aria-pressed') !== 'true') b.click(); });
  const card = page.locator('[data-dms-sec="worldturn"]');
  await card.locator('.wt').waitFor({ state: 'visible' });
  return card;
}

test('a day passes, the factions move, and players hear only what the Director tells them', async () => {
  const owner = await person({ tag: 'wt', name: 'Mara Vell', context: DESK });
  const tam = await person({ tag: 'wt-tam', name: 'Tam Reyes', context: DESK });
  const ilse = await person({ tag: 'wt-ilse', name: 'Ilse Varn', context: DESK });
  const { page } = owner;
  const cid = await newCampaign(owner, 'The Drowned Coast');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, tam, 'player');
  await addMember(owner, cid, ilse, 'scribe');
  const C = `/campaigns/${cid}`;
  const send = async (who, path, method, body) => who.api(C + path, { method, body: JSON.stringify(body || {}), headers: JSON_HEADERS });
  await owner.go(`${C}/calendars`);
  const made = await page.evaluate(async (base) => {
    const b = new FormData();
    for (const [k, v] of Object.entries({ source: 'reallife', real_time_zone: 'UTC', tracks_real_time: 'false', name: 'Coast reckoning', current_year: '1890', current_month: '5', current_day: '13' })) b.append(k, v);
    return (await Chronicle.apiFetch(base + '/calendars/wizard/create', { method: 'POST', body: b, headers: { 'HX-Request': 'true' } })).status;
  }, C);
  assert.ok(made < 400, 'no calendar: ' + made);
  const guild = await newPage(owner, cid, 'Organization', 'The Salt Guild');
  await newPage(owner, cid, 'Organization', 'Ash Court');
  let r = await send(owner, '/tracker-kinds', 'POST', { name: 'Hold on the harbour', shape: 'clock', max: 6, visibility: 'everyone', bands: [{ at: 4, text: 'Ships pay them' }] });
  assert.ok(r.ok, 'kind: ' + JSON.stringify(r.body));
  r = await send(owner, `/trackers/page/${guild}`, 'POST', { kindId: r.body.id, visibility: 'everyone' });
  assert.ok(r.ok, 'tracker: ' + JSON.stringify(r.body));
  const clock = r.body.id;
  r = await send(owner, `/trackers/page/${guild}/log`, 'POST', { trackerId: clock, op: 'set', amount: 3 });
  assert.ok(r.ok, 'log: ' + JSON.stringify(r.body));
  const value = async () => {
    const got = await owner.api(`${C}/trackers/page/${guild}`);
    return got.body.trackers.find((t) => t.id === clock).value;
  };

  let card = await openCard(owner, cid);
  await pictures(page, 'empty', card);

  // Add both factions from the picker, which offers organizations first.
  for (const name of ['The Salt Guild', 'Ash Court']) {
    await card.locator('[data-wt-add]').click();
    await card.locator('[data-wt-take]', { hasText: name }).click();
    await card.locator(`.wt-plan[data-name="${name}"]`).waitFor({ state: 'visible' });
  }
  const plan = (name) => card.locator(`.wt-plan[data-name="${name}"]`);
  const openPlan = async (name) => {
    if (!(await plan(name).isVisible())) await card.locator('[data-wt-plan]', { hasText: name }).click();
  };
  const saved = (path) => page.waitForResponse((x) => x.url().includes('/world-turn/' + path) && x.request().method() !== 'GET' && x.ok());
  await plan('Ash Court').locator('[data-wt-save="pace"]').waitFor();
  await openPlan('The Salt Guild');
  let wait = saved('factions/');
  await plan('The Salt Guild').locator('[data-wt-save="wants"]').fill('Own every cargo that lands');
  await plan('The Salt Guild').locator('[data-wt-save="wants"]').press('Enter');
  await wait;
  // Runs act and waits for the card it redraws to be up and wired.
  const redrawn = async (act) => {
    await page.evaluate(() => { document.querySelector('.wt').dataset.old = '1'; });
    await act();
    await page.waitForFunction(() => { const c = document.querySelector('.wt'); return c && !c.dataset.old && c._wtOff; });
  };
  await redrawn(() => plan('The Salt Guild').locator('[data-wt-save="clock"]').selectOption({ label: 'Hold on the harbour' }));
  await plan('The Salt Guild').locator('[data-wt-open]').click();
  for (const [body, news] of [[SECRET, NEWS], ['Seize the lighthouse', '']]) {
    const form = plan('The Salt Guild').locator('[data-wt-form]');
    await form.locator('[data-wt-body]').fill(body);
    await form.locator('[data-wt-tell]').fill(news);
    await redrawn(() => form.locator('[data-wt-post]').click());
  }
  await page.waitForTimeout(400);
  // The screen redraws for many reasons; words being typed stay.
  const adding = plan('The Salt Guild').locator('[data-wt-form]');
  await adding.locator('[data-wt-body]').fill('Half a thought');
  await redrawn(() => page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh')));
  assert.equal(await adding.locator('[data-wt-body]').inputValue(), 'Half a thought');
  await adding.locator('[data-wt-body]').fill('');
  await plan('The Salt Guild').locator('[data-wt-open]').click();
  await pictures(page, 'plan', card);

  // Next day brings the turn, and the world card points at it.
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="world"]'); if (b.getAttribute('aria-pressed') !== 'true') b.click(); });
  await page.locator('.dms-stepchip[data-step="1d"]').click();
  await page.locator('[data-dms-show="worldturn"]').click();
  await card.locator('[data-wt-turn]').waitFor({ state: 'visible' });
  const step = card.locator('[data-wt-step]', { hasText: 'The Salt Guild' });
  assert.match(await step.innerText(), /3\/6/);
  assert.match(await step.innerText(), /This brings: Ships pay them/);
  assert.match(await step.innerText(), /Players can see this clock\./);
  const keep = card.locator('[data-wt-keep]');
  assert.equal(await keep.innerText(), 'Keep 1, tell players 1 thing');
  const ash = card.locator('[data-wt-step]', { hasText: 'Ash Court' });
  await ash.locator('[data-wt-body]').fill('Send a spy to the inn');
  // Writing a move for a faction with none planned keeps it.
  assert.equal(await keep.innerText(), 'Keep 2, tell players 1 thing');
  await pictures(page, 'turn', card);
  await ash.locator('[data-wt-pick="skip"]').click();
  assert.equal(await keep.innerText(), 'Keep 1, tell players 1 thing');
  await pictures(page, 'skipped', card);

  // Nothing of it reaches the table before it is kept.
  const home = JSON.stringify({ rows: [{ id: 'r1', columns: [{ id: 'c1', width: 12, blocks: [{ id: 'b1', type: 'while_away', config: {} }] }] }] });
  for (const role of ['player', 'scribe']) {
    r = await owner.api(`${C}/dashboard-layout?role=${role}`, { method: 'PUT', body: home, headers: JSON_HEADERS });
    assert.ok(r.ok, 'home: ' + JSON.stringify(r.body));
  }
  const read = async (who) => who.page.evaluate(async (u) => (await fetch(u)).text(), `${C}/while-away`);
  for (const who of [tam, ilse]) {
    await who.go(C);
    assert.equal(await read(who), '');
    for (const [path, method] of [['/world-turn/pages', 'GET'], ['/world-turn/news', 'POST'], ['/world-turn/steps', 'PUT']]) {
      const got = await who.api(C + path, method === 'GET' ? {} : { method, body: '{"body":"x","id":1}', headers: JSON_HEADERS });
      assert.equal(got.status, 403, `${path} answered ${got.status}`);
    }
    assert.ok(!(await who.page.content()).includes(SECRET));
  }

  // Keep, then Undo from the toast puts everything back.
  await keep.click();
  await card.locator('[data-wt-undo]').waitFor();
  assert.equal(await value(), 4);
  assert.match(await read(tam), /stopped searching ships/);
  await pictures(page, 'kept', card);
  await page.getByRole('button', { name: 'Undo', exact: true }).first().click();
  await card.locator('[data-wt-turn]').waitFor();
  assert.equal(await value(), 3);
  assert.equal(await read(tam), '');
  await keep.click();
  await card.locator('[data-wt-undo]').waitFor();
  assert.equal(await value(), 4);

  // The players' home has the line, and nothing of the plan behind it.
  for (const who of [tam, ilse]) {
    await who.go(C);
    const block = who.page.locator('[data-block="while-away"]');
    await block.waitFor({ state: 'visible' });
    assert.match(await block.innerText(), /stopped searching ships/);
    const all = await who.page.content();
    assert.ok(!all.includes(SECRET) && !all.includes('lighthouse') && !all.includes('spy'));
  }
  await tam.page.locator('[data-block="while-away"]').scrollIntoViewIfNeeded();
  await pictures(tam.page, 'home');

  // A clock deleted from its page is said on the card, and news can go again.
  r = await owner.api(`${C}/trackers/${clock}`, { method: 'DELETE' });
  assert.ok(r.ok, 'delete tracker: ' + JSON.stringify(r.body));
  card = await openCard(owner, cid);
  assert.match(await card.innerText(), /Its clock is gone from its page/);
  await pictures(page, 'clock-gone', card);
  await card.locator('[data-wt-del="news"]').click();
  await answerAsk(page);
  await page.waitForFunction(() => !document.querySelector('[data-wt-news]'));
  assert.equal(await read(tam), '');

  // The same card on a phone.
  await page.setViewportSize({ width: 390, height: 844 });
  await owner.go(C);
  await page.waitForTimeout(500);
  if (!(await page.locator('.dms-dock').isVisible())) await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
  await page.locator('.dms-stepchip[data-step="1d"]').first().waitFor({ state: 'attached' });
  if (!(await page.locator('.dms-stepchip[data-step="1d"]').isVisible())) await page.locator('[data-dms-sec="world"] [data-dms-fold]').click();
  await page.locator('.dms-stepchip[data-step="1d"]').click();
  await page.locator('[data-dms-show="worldturn"]').click();
  await page.locator('[data-wt-turn]').waitFor({ state: 'visible' });
  const wide = await page.evaluate(() => { const c = document.querySelector('.wt'); return c.scrollWidth - c.clientWidth; });
  assert.ok(wide <= 0, `the card is ${wide}px too wide on a phone`);
  await pictures(page, 'phone');
  assert.deepEqual(owner.errors || [], []);
});
