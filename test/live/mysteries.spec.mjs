// mysteries.spec.mjs — a mystery from an empty card to what the players read.
//
// The owner writes a question with two answers, lists the pages that give one
// away and is warned until there are three. Marking it found from a page shows
// players the owner's words for them; Undo takes them back. The page it was
// found on is named to each reader only while they may open it, and a player,
// a Scribe and a guest are sent nothing else, in a page, the API or search.
//
// RUN: tools/live-checks.sh test/live/mysteries.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, answerAsk, done, picture } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1280, height: 1100 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };
const QUESTION = 'Who drowned the saint?';
const SECRETS = [QUESTION, 'Her own priests', 'crosses himself', 'silver belongs', 'maker’s mark'];

async function theme(page, dark) {
  await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
  await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
  await page.waitForTimeout(150);
}

async function pictures(page, state, locator) {
  for (const dark of [false, true]) {
    await theme(page, dark);
    await picture(page, `mysteries-${state}-${dark ? 'dark' : 'light'}`, { about: state, locator });
  }
  await theme(page, false);
}

async function openCard(owner) {
  const { page } = owner;
  await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
  if (!(await page.locator('.dms-dock').isVisible())) await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
  await page.locator('.dms-dock').waitFor({ state: 'visible' });
  await page.evaluate(() => { const b = document.querySelector('[data-dms-open="mysteries"]'); if (b.getAttribute('aria-pressed') !== 'true') b.click(); });
  const card = page.locator('[data-dms-sec="mysteries"]');
  await card.locator('.my').waitFor({ state: 'visible' });
  return card;
}

test('a clue gives an answer away, and players read only the words written for them', async () => {
  const owner = await person({ tag: 'my', name: 'Mara Vell', context: DESK });
  const tam = await person({ tag: 'my-tam', name: 'Tam Reyes', context: DESK });
  const ilse = await person({ tag: 'my-ilse', name: 'Ilse Varn', context: DESK });
  const { page } = owner;
  const cid = await newCampaign(owner, 'The Drowned Coast');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, tam, 'player');
  await addMember(owner, cid, ilse, 'scribe');
  const C = `/campaigns/${cid}`;
  const abbot = await newPage(owner, cid, 'Character', 'Old abbot');
  const ferry = await newPage(owner, cid, 'Character', 'Ferryman Osk');
  await newPage(owner, cid, 'Location', 'The flooded chapel');
  const put = (path, body) => owner.api(C + path, { method: 'PUT', body: JSON.stringify(body), headers: JSON_HEADERS });
  const block = (type) => ({ id: 'r-' + type, columns: [{ id: 'c-' + type, width: 12, blocks: [{ id: 'b-' + type, type, config: {} }] }] });

  // New pages start hidden from players; this one is open to them for now.
  const share = async (id, hidden) => {
    const x = await owner.api(`${C}/entities/bulk-visibility`, { method: 'POST', body: JSON.stringify({ entity_ids: [id], private: hidden }), headers: JSON_HEADERS });
    assert.ok(x.ok, 'visibility: ' + JSON.stringify(x.body));
  };
  await share(ferry, false);

  // The page block goes on the Character category, the players' on their homes.
  await owner.go(`${C}/entities/new`);
  const etid = await page.locator('select#entity_type_id').evaluate((el) => [...el.options].find((o) => o.value && /^\s*character/i.test(o.textContent)).value);
  let r = await owner.api(`${C}/entity-types/${etid}/layout`);
  const rows = (r.body.layout && r.body.layout.rows) || [];
  r = await put(`/entity-types/${etid}/layout`, { layout: { rows: [...(rows.length ? rows : [block('title'), block('entry')]), block('gives_away')] } });
  assert.ok(r.ok, 'page layout: ' + JSON.stringify(r.body));
  for (const role of ['player', 'scribe']) {
    r = await put(`/dashboard-layout?role=${role}`, { rows: [block('worked_out')] });
    assert.ok(r.ok, 'home: ' + JSON.stringify(r.body));
  }

  await owner.go(C);
  let card = await openCard(owner);
  await pictures(page, 'empty', card);

  // Runs act and waits for the card it redraws to be up and wired.
  const redrawn = async (act, sel = '[data-dms-sec="mysteries"] .my') => {
    await page.evaluate((s) => { document.querySelector(s).dataset.old = '1'; }, sel);
    await act();
    await page.waitForFunction((s) => { const c = document.querySelector(s); return c && !c.dataset.old && c._myOff; }, sel);
  };
  await card.locator('[data-my-form="mystery"] [data-my-text]').fill(QUESTION);
  await redrawn(() => card.locator('[data-my-post="mystery"]').click());
  const newAnswer = card.locator('[data-my-form^="answer"]');
  for (const body of ['Her own priests drowned her', 'The Ferryman’s silver belongs to the chapel']) {
    if (!(await newAnswer.isVisible())) await card.locator('[data-my-toggle^="answer"]').click();
    await newAnswer.locator('[data-my-text]').fill(body);
    await redrawn(() => newAnswer.locator('[data-my-text]').press('Enter'));
  }
  const answer = (body) => card.locator('[data-my-answer]', { hasText: body });
  const priests = answer('Her own priests');
  const silver = answer('silver belongs');
  assert.match(await priests.innerText(), /No way in yet\. Add 3/);

  // Ways in, from the search under the answer.
  await priests.locator('[data-my-open]').click();
  const addWay = async (row, name) => {
    await row.locator('[data-my-find]').click();
    await row.locator('[data-my-q]').fill(name.slice(0, 5));
    await redrawn(() => row.locator('[data-my-take]', { hasText: name }).click());
  };
  await addWay(priests, 'Old abbot');
  assert.match(await priests.innerText(), /Only 1 way in\. Add 2 more/);
  const saved = (path) => page.waitForResponse((x) => x.url().includes('/mysteries/' + path) && x.request().method() !== 'GET' && x.ok());
  let wait = saved('ways/');
  await priests.locator('[data-my-save="hint"]').fill('He crosses himself when anyone says her name');
  await priests.locator('[data-my-save="hint"]').press('Enter');
  await wait;
  await addWay(priests, 'Ferryman Osk');
  await pictures(page, 'board', card);
  await addWay(priests, 'The flooded chapel');
  assert.match(await priests.innerText(), /3 ways in/);

  // Words being typed survive a redraw the screen does for its own reasons.
  await card.locator('[data-my-toggle^="answer"]').click();
  await newAnswer.locator('[data-my-text]').fill('Half a thought');
  await redrawn(() => page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh')));
  assert.equal(await newAnswer.locator('[data-my-text]').inputValue(), 'Half a thought');
  await newAnswer.locator('[data-my-text]').fill('');
  await card.locator('[data-my-toggle^="answer"]').click();

  // On the Ferryman's page: add what it gives away, then mark it found there.
  await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
  await owner.go(`${C}/entities/${ferry}`);
  const on = page.locator('.my-on');
  await on.scrollIntoViewIfNeeded();
  assert.match(await on.innerText(), /Her own priests drowned her/);
  await on.locator('[data-my-toggle="here"]').click();
  await on.locator('[data-my-which]').selectOption({ label: 'The Ferryman’s silver belongs to the chapel' });
  await on.locator('[data-my-form="here"] [data-my-text]').fill('The maker’s mark on his ring');
  await redrawn(() => on.locator('[data-my-post="here"]').click(), '.my-on');
  await page.locator('.my-on').scrollIntoViewIfNeeded();
  await pictures(page, 'page', on);
  const here = on.locator('[data-my-answer]', { hasText: 'silver belongs' });
  await here.locator('[data-my-tick]').click();
  const form = here.locator('[data-my-form^="mark"]');
  assert.equal(await form.locator('[data-my-how][aria-pressed="true"]').innerText(), 'Ferryman Osk');
  await form.locator('[data-my-told]').fill('Osk pays in silver from the drowned chapel.');
  await form.locator('[data-my-heading]').fill('The drowned saint');
  await pictures(page, 'mark', on);

  const read = (who) => who.page.evaluate(async (u) => { const x = await fetch(u); return x.status === 200 ? x.text() : ''; }, `${C}/worked-out`);
  for (const who of [tam, ilse]) { await who.go(C); assert.ok(!(await read(who)).includes('silver')); }
  await redrawn(() => form.locator('[data-my-mark="show"]').click(), '.my-on');
  assert.match(await read(tam), /pays in silver from the drowned chapel/);
  await redrawn(() => page.getByRole('button', { name: 'Undo', exact: true }).first().click(), '.my-on');
  assert.ok(!(await read(tam)).includes('silver'));

  // Found for the Director alone, then shown later from the same row.
  await here.locator('[data-my-tick]').click();
  // The way picked is kept through a redraw too.
  await form.locator('[data-my-how=""]').click();
  await redrawn(() => page.evaluate((c) => document.dispatchEvent(new CustomEvent('chronicle:mysteries', { detail: { campaign: c } })), cid), '.my-on');
  assert.equal(await form.locator('[data-my-how=""]').getAttribute('aria-pressed'), 'true');
  await form.locator('[data-my-how]').first().click();
  await redrawn(() => form.locator('[data-my-mark=""]').click(), '.my-on');
  assert.ok(!(await read(tam)).includes('silver'));
  await on.locator('.my-all').click();
  card = page.locator('[data-dms-sec="mysteries"]');
  await card.locator('.my').waitFor({ state: 'visible' });
  if (!(await silver.isVisible())) await card.locator('[data-my-open^="m"]').click();
  assert.match(await silver.innerText(), /Found in Ferryman Osk.*only you know/s);
  await silver.locator('[data-my-open]').click();
  await silver.locator('[data-my-told]').fill('Osk pays in silver from the drowned chapel.');
  await silver.locator('[data-my-heading]').fill('The drowned saint');
  // Players' words survive the redraw a change just below them causes.
  await redrawn(async () => { await silver.locator('[data-my-save="body"]').fill('The Ferryman’s silver belongs to the old chapel'); await silver.locator('[data-my-save="body"]').press('Enter'); });
  assert.equal(await silver.locator('[data-my-told]').inputValue(), 'Osk pays in silver from the drowned chapel.');
  assert.equal(await silver.locator('[data-my-heading]').inputValue(), 'The drowned saint');
  await pictures(page, 'show-later', card);
  await redrawn(() => silver.locator('[data-my-show]').click());

  // Renaming changes nothing players read.
  await card.locator('[data-my-toggle^="more"]').click();
  await card.locator('[data-my-save="title"]').fill(QUESTION + ' And why?');
  await redrawn(() => card.locator('[data-my-save="title"]').press('Enter'));
  for (const who of [tam, ilse]) {
    await who.go(C);
    const known = who.page.locator('[data-block="worked-out"]');
    await known.waitFor({ state: 'visible' });
    const said = await known.innerText();
    assert.match(said, /The drowned saint/);
    assert.match(said, /From Ferryman Osk/);
    await who.go(`${C}/entities/${ferry}`);
    const all = (await read(who)) + (await who.page.content())
      + JSON.stringify((await who.api(`${C}/entities/search?q=saint`)).body || '') + JSON.stringify((await who.api(`${C}/search?q=priests`)).body || '');
    for (const s of SECRETS) assert.ok(!all.includes(s), `${s} reached ${who.name}`);
    assert.ok(!all.includes('data-widget="mysteries"'));
    for (const path of [`/mysteries/on/${ferry}`, '/mysteries/answers/1/pages']) {
      assert.equal((await who.api(C + path)).status, 403, path);
    }
    assert.equal((await who.api(`${C}/mysteries`, { method: 'POST', body: '{"body":"x"}', headers: JSON_HEADERS })).status, 403);
  }
  await tam.go(C);
  await pictures(tam.page, 'players');

  // Hiding the page later takes its name away from the line too.
  await share(ferry, true);
  const known = await read(tam);
  assert.match(known, /drowned chapel/);
  assert.ok(!known.includes('Ferryman') && !known.includes(ferry));

  // Unticking asks, says players lose it, and takes the line away.
  await silver.locator('[data-my-tick]').click();
  await answerAsk(page, { keep: true });
  assert.match(await read(tam), /drowned chapel/);
  await silver.locator('[data-my-tick]').click();
  await redrawn(() => answerAsk(page));
  assert.ok(!(await read(tam)).includes('silver'));

  // A page in the trash stops counting, and the card says so.
  r = await owner.api(`${C}/entities/${abbot}`, { method: 'DELETE' });
  assert.ok(r.status < 400, 'delete page: ' + r.status);
  await owner.go(C);
  card = await openCard(owner);
  if (!(await priests.isVisible())) await card.locator('[data-my-open^="m"]').click();
  if (!(await priests.locator('.my-more').isVisible())) await priests.locator('[data-my-open]').click();
  assert.match(await priests.innerText(), /Only 2 ways in\. Add 1 more/);
  assert.match(await priests.innerText(), /A page in the trash/);
  await pictures(page, 'trash', card);

  // On a phone, from the page's own word to the card.
  await page.setViewportSize({ width: 390, height: 844 });
  await owner.go(`${C}/entities/${ferry}`);
  await page.locator('.my-on').scrollIntoViewIfNeeded();
  await page.waitForTimeout(500);
  await pictures(page, 'phone-page', page.locator('.my-on'));
  await page.locator('.my-all').click();
  await card.locator('.my').waitFor({ state: 'visible' });
  if (!(await priests.isVisible())) await card.locator('[data-my-open^="m"]').click();
  if (!(await priests.locator('.my-more').isVisible())) await priests.locator('[data-my-open]').click();
  const wide = await page.evaluate(() => { const c = document.querySelector('[data-dms-sec="mysteries"] .my'); return c.scrollWidth - c.clientWidth; });
  assert.ok(wide <= 0, `the card is ${wide}px too wide on a phone`);
  await pictures(page, 'phone');
  assert.deepEqual(owner.errors || [], []);
});
