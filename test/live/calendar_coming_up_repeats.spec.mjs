// calendar_coming_up_repeats.spec.mjs: on a new real-world calendar that does
// not follow the clock, the home's "Coming up" lists a repeating event once at
// its next date. The owner sees every one; a player sees neither the hidden
// one nor one that is only known on the day. Then the calendar editor: with
// leap years off, a line says what turning them on does.
//
// RUN: tools/live-checks.sh test/live/calendar_coming_up_repeats.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, addMember, enableAddons, done, picture, BASE } from './_live.mjs';

after(done);

test('repeating events come up once, and the leap line shows only without leap years', async () => {
  const owner = await person({ tag: 'own', name: 'Mara Vell' });
  const player = await person({ tag: 'ply', name: 'Tobin Hale' });
  const cid = await newCampaign(owner, 'Harrow Street');
  await addMember(owner, cid, player, 'player');
  await enableAddons(owner, cid, '*');

  await owner.go(`/campaigns/${cid}`);
  const made = await owner.page.evaluate(async (cid) => {
    const page = new DOMParser().parseFromString(await (await fetch(`/campaigns/${cid}/calendars/wizard/reallife`)).text(), 'text/html');
    const f = new FormData();
    f.append('csrf_token', page.querySelector('input[name=csrf_token]').value);
    for (const [k, v] of Object.entries({ source: 'reallife', tracks_real_time: 'false', real_time_zone: 'UTC', name: 'London', current_year: 1890, current_month: 5, current_day: 1 })) f.append(k, v);
    const res = await fetch(`/campaigns/${cid}/calendars/wizard/create`, { method: 'POST', body: f });
    return { status: res.status, url: res.url, text: res.ok ? '' : (await res.text()).slice(0, 400) };
  }, cid);
  assert.ok(made.status < 400, JSON.stringify(made));
  const list = await owner.api(`/campaigns/${cid}/calendars/list`);
  const cal = (Array.isArray(list.body) ? list.body : list.body.data || list.body.calendars)[0];
  const base = `/campaigns/${cid}/calendars/${cal.id}`;

  const add = async (name, day, more) => {
    const r = await owner.api(`${base}/events`, { method: 'POST', body: { name, year: 1890, month: 4, day, is_recurring: true, recurrence_type: 'weekly', visibility: 'everyone', announced: 'ahead', all_day: true, ...more } });
    assert.ok(r.ok, JSON.stringify(r));
  };
  await add('Market day', 5, {}); // Saturdays: next 3 May
  await add('Secret meeting', 4, { visibility: 'dm_only' }); // next 2 May
  await add('Strange lights', 6, { announced: 'on_day' }); // next 4 May

  // The DM team's own home starts without the card, so the owner adds it.
  const put = await owner.api(`/campaigns/${cid}/dashboard-layout?role=director`, { method: 'PUT', body: { rows: [{ id: 'r1', columns: [{ id: 'c1', width: 12, blocks: [{ id: 'b1', type: 'coming_up' }] }] }] } });
  assert.ok(put.ok, JSON.stringify(put));

  // The rows of the card's calendar part, as "name, when".
  const card = async (who, picName, about) => {
    await who.go(`/campaigns/${cid}`);
    const block = who.page.locator('[data-block="coming-up"]');
    await block.waitFor();
    await picture(who.page, picName, { locator: block, about });
    await who.page.setViewportSize({ width: 390, height: 844 });
    await picture(who.page, picName + '-phone', { locator: block, about: about + ', on a phone' });
    await who.page.setViewportSize({ width: 1280, height: 800 });
    return block.innerText();
  };
  const times = (text, name) => text.split(name).length - 1;
  const seen = await card(owner, 'coming-up-repeats-owner', 'Owner: each repeating event once');
  for (const [name, when] of [['Secret meeting', 'tomorrow'], ['Market day', 'in 2 days'], ['Strange lights', 'in 3 days']]) {
    assert.equal(times(seen, name), 1, `the owner should read ${name} once:\n${seen}`);
    assert.match(seen, new RegExp(name + '\\s+' + when, 'i'));
  }
  const read = await card(player, 'coming-up-repeats-player', 'Player: only the event they may know of');
  assert.equal(times(read, 'Market day'), 1, read);
  assert.equal(times(read, 'Secret meeting'), 0, 'a player reads a hidden event');
  assert.equal(times(read, 'Strange lights'), 0, 'a player reads an event before its day');

  await owner.go(`${base}/structure`);
  const line = owner.page.getByText('This real-world calendar has no leap years.');
  assert.equal(await line.count(), 0, 'a new real-world calendar has leap years already');
  const { page } = owner;
  await page.locator('label', { hasText: /^\s*Leap years\s*$/ }).locator('input').uncheck();
  await page.locator('#calv5-build-submit').click();
  await Promise.all([page.waitForURL((u) => !u.pathname.endsWith('/structure')), page.locator('#calv5-structure-save').click()]);
  await page.goto(`${BASE}${base}/structure`);
  assert.equal(await line.count(), 1, 'the line is missing with leap years off');
  await line.scrollIntoViewIfNeeded();
  await picture(page, 'calendar-leap-line', { locator: page.locator('.calv5-bsec', { has: line }), about: 'Calendar editor: what turning leap years on does' });
  await page.setViewportSize({ width: 390, height: 844 });
  await line.scrollIntoViewIfNeeded();
  await picture(page, 'calendar-leap-line-phone', { about: 'Calendar editor on a phone: the leap line' });
});
