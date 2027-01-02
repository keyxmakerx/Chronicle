// hero-threads.spec.mjs — a hero's story thread from the player's page to the
// Director's nudge and back.
//
// A player writes what their hero is after and never learns more than those
// words: not that a thread went quiet, was planned or follows another page.
// Another player, a Scribe and a guest are sent nothing at all, in a page, the
// API, search or a live message. The Director is nudged after three nights,
// plans it for a named night, and gets the nudge back when that night goes.
//
// RUN: tools/live-checks.sh test/live/hero-threads.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, answerAsk, done, picture, BASE } from './_live.mjs';

after(done);

const DESK = { viewport: { width: 1280, height: 1000 } };
const JSON_HEADERS = { 'Content-Type': 'application/json' };
const DEBT = 'I owe the Salt Guild 40 gold';
const SISTER = 'My sister went missing at the drowned chapel';
const day = (n) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);

async function pictures(page, state, locator) {
  for (const dark of [false, true]) {
    await page.emulateMedia({ colorScheme: dark ? 'dark' : 'light' });
    await page.evaluate((d) => document.documentElement.classList.toggle('dark', d), dark);
    await page.waitForTimeout(150);
    await picture(page, `hero-threads-${state}-${dark ? 'dark' : 'light'}`, { about: state, locator });
  }
  await page.evaluate(() => document.documentElement.classList.remove('dark'));
}

test('a hero thread nudges the Director, and its player reads only their own words', async () => {
  const owner = await person({ tag: 'ht', name: 'Mara Vell', context: DESK });
  const tam = await person({ tag: 'ht-tam', name: 'Tam Reyes', context: DESK });
  const jo = await person({ tag: 'ht-jo', name: 'Jo Lind', context: DESK });
  const ilse = await person({ tag: 'ht-ilse', name: 'Ilse Varn', context: DESK });
  const { page } = owner;
  const cid = await newCampaign(owner, 'The Drowned Coast');
  await enableAddons(owner, cid, '*');
  await addMember(owner, cid, tam, 'player');
  await addMember(owner, cid, jo, 'player');
  await addMember(owner, cid, ilse, 'scribe');
  const C = `/campaigns/${cid}`;
  const bex = await newPage(owner, cid, 'Character', 'Bex Marrow');
  const cole = await newPage(owner, cid, 'Character', 'Cole Vance');
  const guild = await newPage(owner, cid, 'Organization', 'The Salt Guild');
  const ilva = await newPage(owner, cid, 'Character', 'Sister Ilva');
  const send = async (who, method, path, body) => {
    const x = await who.api(C + path, { method, body: body === undefined ? undefined : JSON.stringify(body), headers: JSON_HEADERS });
    return x;
  };
  const must = async (...a) => { const x = await send(...a); assert.ok(x.status < 400, `${a[1]} ${a[2]}: ${x.status} ${JSON.stringify(x.body).slice(0, 200)}`); return x; };
  const share = (ids, hidden) => must(owner, 'POST', '/entities/bulk-visibility', { entity_ids: ids, private: hidden });
  await share([bex, cole, guild], false);
  for (const [id, who] of [[bex, tam], [cole, jo]]) {
    let r = await owner.api(`${C}/characters/playable`, { method: 'POST', form: { entity_id: id, playable: '1' } });
    assert.ok(r.status < 400, 'playable: ' + r.status);
    await who.go(C);
    r = await who.api(`${C}/entities/${id}/claim`, { method: 'POST', form: {} });
    assert.ok(r.status < 400, 'claim: ' + r.status);
  }

  // The block goes under the title on the Character category.
  await owner.go(`${C}/entities/new`);
  const etid = await page.locator('select#entity_type_id').evaluate((el) => [...el.options].find((o) => o.value && /^\s*character/i.test(o.textContent)).value);
  const block = (type) => ({ id: 'r-' + type, columns: [{ id: 'c-' + type, width: 12, blocks: [{ id: 'b-' + type, type, config: {} }] }] });
  await must(owner, 'PUT', `/entity-types/${etid}/layout`, { layout: { rows: [block('title'), block('story_threads'), block('entry')] } });

  // What reaches the others over the live socket while everything is written.
  const live = [];
  for (const who of [tam, jo, ilse]) {
    who.page.on('websocket', (ws) => ws.on('framereceived', (f) => live.push([who.name, String(f.payload)])));
    await who.go(`${C}/entities/${bex}`);
  }
  assert.equal(await jo.page.locator('.sth').count(), 0);
  assert.equal(await ilse.page.locator('.sth').count(), 0);

  // The player writes two, one with a page.
  const mine = tam.page.locator('.sth-page');
  assert.match(await mine.innerText(), /Only you and the \S+ see this/);
  assert.match(await mine.innerText(), /What does your hero still want, owe or fear/);
  await pictures(tam.page, 'empty', mine);
  const redrawn = async (p, act, sel) => {
    await p.evaluate((s) => { document.querySelector(s).dataset.old = '1'; }, sel);
    await act();
    await p.waitForFunction((s) => { const c = document.querySelector(s); return c && !c.dataset.old && c._sthOff; }, sel);
  };
  const add = mine.locator('[data-sth-form="add"]');
  await add.locator('[data-sth-words]').fill(SISTER);
  await redrawn(tam.page, () => add.locator('[data-sth-words]').press('Enter'), '.sth-page');
  await mine.locator('[data-sth-toggle="add"]').click();
  await add.locator('[data-sth-words]').fill(DEBT);
  await add.locator('[data-sth-q]').fill('Sister');
  await add.locator('[data-sth-hits]', { hasText: 'No page by that name' }).waitFor();
  await add.locator('[data-sth-q]').fill('Salt');
  await add.locator('[data-sth-take]').click();
  // A redraw for another reason keeps the words and the page.
  await redrawn(tam.page, () => tam.page.evaluate((c) => document.dispatchEvent(new CustomEvent('chronicle:hero-threads', { detail: { campaign: c } })), cid), '.sth-page');
  assert.equal(await add.locator('[data-sth-words]').inputValue(), DEBT);
  assert.equal((await add.locator('[data-sth-name]').innerText()).trim(), 'The Salt Guild');
  await redrawn(tam.page, () => add.locator('[data-sth-add]').click(), '.sth-page');
  assert.match(await mine.innerText(), /About The Salt Guild/);
  await pictures(tam.page, 'player', mine);
  const words = () => mine.innerHTML();
  const before = await words();

  // The Director follows a hidden page and adds a thread of their own.
  await owner.go(`${C}/entities/${bex}`);
  const on = page.locator('.sth-page');
  const row = (text) => on.locator('.sth-row', { hasText: text });
  assert.match(await on.innerText(), /Only Tam Reyes and the \S+ see this/);
  assert.match(await on.innerText(), /If you hand this hero to someone else/);
  assert.match(await row(DEBT).innerText(), /not come up yet/);
  assert.equal(await row(DEBT).locator('.sth-off button').isDisabled(), true);
  assert.match(await row(DEBT).innerText(), /No game night is planned/);
  await row(DEBT).locator('[data-sth-toggle^="follow"]').click();
  await row(DEBT).locator('[data-sth-form^="follow"] [data-sth-q]').fill('Ilva');
  await redrawn(page, () => row(DEBT).locator('[data-sth-take]', { hasText: 'Sister Ilva' }).click(), '.sth-page');
  assert.match(await row(DEBT).innerText(), /Also follows\s+Sister Ilva/);
  await on.locator('[data-sth-toggle="add"]').click();
  assert.match(await on.locator('[data-sth-form="add"]').innerText(), /Tam Reyes will see it/);
  await on.locator('[data-sth-toggle="add"]').click();

  // Reopening and removing. The player keeps the page they can't name.
  await redrawn(page, () => row(SISTER).locator('[data-sth-settle="true"]').click(), '.sth-page');
  assert.match(await on.locator('.sth-done').innerText(), /My sister/);
  await redrawn(page, () => on.locator('.sth-done [data-sth-settle="false"]').click(), '.sth-page');

  // A player who picks a page and thinks better of it leaves alone the hidden
  // one the Director set, which they are never shown.
  const first = await row(SISTER).getAttribute('data-sth-id');
  await must(owner, 'PUT', `/hero-threads/${first}`, { about: ilva });
  await tam.go(`${C}/entities/${bex}`);
  assert.ok(!(await tam.page.content()).includes('Ilva'));
  const edit = mine.locator(`[data-sth-form="edit${first}"]`);
  await mine.locator(`[data-sth-toggle="edit${first}"]`).click();
  await edit.locator('[data-sth-q]').fill('Salt');
  await edit.locator('[data-sth-take]').click();
  await edit.locator('[data-sth-unpick]').click();
  await redrawn(tam.page, () => edit.locator('[data-sth-save]').click(), '.sth-page');
  await tam.page.waitForFunction(() => document.activeElement.closest('.sth-page'), null, { timeout: 3000 });
  await owner.go(`${C}/entities/${bex}`);
  assert.match(await row(SISTER).innerText(), /About Sister Ilva/);
  await must(owner, 'PUT', `/hero-threads/${first}`, { about: '' });

  // A copy brings them along. A thread counts from the day it was written, so
  // the copy's are written a month back, with four nights played since.
  const file = JSON.parse(await (await page.request.get(BASE + `${C}/export`)).text());
  assert.equal(file.hero_threads.threads.length, 2);
  assert.ok(!JSON.stringify(file.hero_threads).includes('plan'));
  for (const t of file.hero_threads.threads) t.written_on = day(-30);
  await owner.go('/campaigns/import');
  await page.setInputFiles('#import-file', { name: 'copy.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(file)) });
  await page.locator('form:has(#import-file) button[type=submit]').first().click();
  await page.waitForURL(/\/campaigns\/[0-9a-f-]{36}/).catch(async () => { throw new Error('the copy lost something: ' + await page.locator('main').innerText()); });
  await page.waitForLoadState('networkidle');
  const copy = page.url().match(/campaigns\/([0-9a-f-]{36})/)[1];
  const K = `/campaigns/${copy}`;
  const found = async (name) => (await owner.api(`${K}/entities/search?q=${encodeURIComponent(name)}`, { headers: { Accept: 'application/json' } })).body.results.find((x) => x.name === name).id;
  const hero = await found('Bex Marrow');
  for (const [who, role] of [[tam, 'player'], [jo, 'player'], [ilse, 'scribe']]) await addMember(owner, copy, who, role);
  await owner.go(`${K}/entities/${hero}`);
  assert.match(await on.innerText(), /Only the \S+ sees this until someone claims the hero/);
  await tam.go(`${K}/entities/${hero}`);
  assert.equal(await mine.count(), 0, 'a hero nobody claimed shows its threads to a player');
  let r = await tam.api(`${K}/entities/${hero}/claim`, { method: 'POST', form: {} });
  assert.ok(r.status < 400, 'claim in the copy: ' + r.status);
  const at = async (method, path, body) => {
    const x = await owner.api(K + path, { method, body: body && JSON.stringify(body), headers: JSON_HEADERS });
    assert.ok(x.status < 400, `${method} ${path}: ${x.status} ${JSON.stringify(x.body).slice(0, 200)}`);
    return x.body;
  };
  const night = async (date) => page.evaluate(async ([base, d]) => {
    const body = new FormData();
    body.append('name', 'Night of ' + d);
    body.append('scheduled_date', d);
    const x = await Chronicle.apiFetch(base + '/sessions', { method: 'POST', body, headers: { 'HX-Request': 'true' } });
    return ((x.headers.get('HX-Redirect') || '').match(/night=([0-9a-f-]{36})/) || [])[1];
  }, [K, date]);
  const played = [];
  for (const n of [-22, -15, -8, -1]) {
    const id = await night(day(n));
    await at('PUT', `/sessions/${id}`, { status: 'completed' });
    played.push(id);
  }
  // The party met Ilva on the last night but one, which only the Director follows.
  const quietFor = async () => {
    await owner.go(K);
    await page.waitForFunction(() => !!document.querySelector('[data-dms-toggle]'));
    if (!(await page.locator('.dms-dock').isVisible())) await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
    await page.locator('.dms-dock').waitFor({ state: 'visible' });
    await page.evaluate(() => { const b = document.querySelector('[data-dms-open="party"]'); if (b.getAttribute('aria-pressed') !== 'true') b.click(); });
    const lead = page.locator('[data-dms-sec="party"] .sth-lead').first();
    await lead.waitFor({ state: 'visible' });
    return lead;
  };
  let lead = await quietFor();
  assert.match(await lead.innerText(), new RegExp(SISTER + ' · quiet for 4 nights'));
  assert.match(await lead.innerText(), /Plan it\s+No game night is planned/);

  // A night ahead gives the button its name; pressing it stops the nudge.
  const friday = await night(day(3));
  lead = await quietFor();
  const card = page.locator('[data-dms-sec="party"]');
  await pictures(page, 'party', card);
  const LEAD = '[data-dms-sec="party"] .sth-lead';
  assert.match(await lead.innerText(), /Plan it for \w{3} \d+ \w{3}/);
  await card.locator('[data-dms-hrow]').first().click();
  const list = card.locator('.sth-list');
  await list.waitFor({ state: 'visible' });
  assert.equal(await lead.isVisible(), false, 'the folded line stays when the hero is open');
  const item = (text) => list.locator('li', { hasText: text });
  assert.match(await item(DEBT).innerText(), /Follows The Salt Guild, Sister Ilva/);
  await redrawn(page, () => item(SISTER).locator('[data-sth-plan]').click(), '.sth-list');
  assert.equal(await list.isVisible(), true, 'a redraw folded the hero that was open');
  assert.match(await item(SISTER).innerText(), /Planned for/);
  await page.waitForFunction(() => document.activeElement.closest('.sth-list li'), null, { timeout: 3000 });
  await redrawn(page, () => item(DEBT).locator('[data-sth-came]').click(), '.sth-list');
  assert.match(await item(DEBT).innerText(), /Came up last game/);
  await redrawn(page, () => page.getByRole('button', { name: 'Undo', exact: true }).first().click(), '.sth-list');
  assert.match(await item(DEBT).innerText(), /Quiet for 4 nights/);
  await pictures(page, 'party-open', card);

  // The player's block is what it was before any of that, to the letter.
  const plain = (html) => html.replaceAll(' style=""', '').replaceAll(cid, 'C').replaceAll(copy, 'C').replace(/[0-9a-f]{8}-[0-9a-f-]{27}/g, 'P').replace(/(sth-id=|edit)"?\d+/g, '$1');
  await tam.go(`${K}/entities/${hero}`);
  assert.equal(plain(await words()), plain(before));

  // Cancelling the night brings the nudge back.
  await at('PUT', `/sessions/${friday}`, { status: 'cancelled' });
  lead = await quietFor();
  assert.match(await lead.innerText(), /My sister.*quiet for 4 nights/s);

  // Nobody else is sent anything, whatever they ask.
  const secrets = ['Salt Guild 40', 'My sister', 'sth-page'];
  const tid = await page.locator('.sth-list li').first().getAttribute('data-sth-id');
  for (const who of [jo, ilse]) {
    await who.go(`${K}/entities/${hero}`);
    let all = await who.page.content();
    for (const path of [`/entities/search?q=sister`, `/search?q=salt`, `/hero-threads/on/${hero}`, `/entities/${hero}`]) {
      all += JSON.stringify((await who.api(K + path)).body || '');
    }
    for (const s of secrets) assert.ok(!all.includes(s), `${s} reached ${who.name}`);
    const X = K + '/hero-threads';
    const tries = [['GET', `/on/${hero}/pages?q=salt`], ['POST', `/on/${hero}`, { body: 'x' }], ['PUT', `/${tid}`, { body: 'x' }], ['DELETE', `/${tid}`], ['PUT', `/${tid}/settled`, { settled: true }],
      ['POST', `/${tid}/came-up`], ['PUT', `/${tid}/plan`, {}], ['POST', `/${tid}/follows`, { page: hero }]];
    for (const [method, path, body] of tries) {
      const x = await who.api(X + path, { method, body: body && JSON.stringify(body), headers: JSON_HEADERS });
      assert.ok([403, 404].includes(x.status), `${who.name} ${method} ${path}: ${x.status}`);
    }
  }
  for (const [method, path, body] of [['POST', `/${tid}/came-up`], ['PUT', `/${tid}/plan`, {}], ['POST', `/${tid}/follows`, { page: hero }]]) {
    const x = await tam.api(`${K}/hero-threads${path}`, { method, body: body && JSON.stringify(body), headers: JSON_HEADERS });
    assert.equal(x.status, 403, `the hero's own player ${method} ${path}`);
  }
  const stranger = await person({ tag: 'ht-guest', name: 'Nobody Known', context: DESK });
  const s = await stranger.api(`${K}/hero-threads/on/${hero}`);
  assert.ok(s.status >= 400, 'a stranger got ' + s.status);
  for (const [who, text] of live) assert.ok(!secrets.some((x) => text.includes(x)) && !text.includes('hero-thread'), `a live message told ${who}: ${text.slice(0, 200)}`);

  // Handed to someone else, the threads go with the hero.
  const members = await owner.api(`${K}/members`, { headers: { Accept: 'application/json' } });
  const joId = await jo.page.evaluate(() => document.querySelector('[data-user-id]')?.getAttribute('data-user-id') || '');
  assert.ok(joId, 'no id for the new player');
  if (joId) {
    await at('PUT', `/entities/${hero}/owner`, { owner_user_id: joId });
    await tam.go(`${K}/entities/${hero}`);
    assert.equal(await mine.count(), 0, 'the old player still sees the threads');
    await jo.go(`${K}/entities/${hero}`);
    assert.match(await jo.page.locator('.sth-page').innerText(), /My sister/);
  }

  // Removing asks first; the Director's block on the page and a phone.
  await page.evaluate(() => document.querySelector('[data-dms-toggle]').click());
  await owner.go(`${K}/entities/${hero}`);
  await pictures(page, 'director', on);
  await row(DEBT).locator('[data-sth-toggle^="edit"]').click();
  await pictures(page, 'edit', on);
  await row(DEBT).locator('[data-sth-del]').click();
  await answerAsk(page, { keep: true });
  assert.equal(await row(DEBT).count(), 1);
  await row(DEBT).locator('[data-sth-del]').click();
  await redrawn(page, () => answerAsk(page), '.sth-page');
  assert.equal(await row(DEBT).count(), 0);
  for (const who of [owner, jo]) {
    await who.page.setViewportSize({ width: 390, height: 844 });
    await who.go(`${K}/entities/${hero}`);
    const b = who.page.locator('.sth-page');
    await b.scrollIntoViewIfNeeded();
    const wide = await b.evaluate((c) => c.scrollWidth - c.clientWidth);
    assert.ok(wide <= 0, `the block is ${wide}px too wide on a phone`);
    await pictures(who.page, 'phone-' + (who === owner ? 'director' : 'player'), b);
    assert.deepEqual(who.errors || [], []);
  }
});
