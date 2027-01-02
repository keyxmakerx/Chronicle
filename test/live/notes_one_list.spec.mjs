// notes_one_list.spec.mjs — the Jot notes panel and the Journal list a page's
// jots and its Player Notes together, and nobody reads a note there that its
// own store would not give them. One note of every kind and audience is
// written by two players; the owner, a co-DM, a Scribe, a player and a
// stranger then each look, and what the panel draws is compared with who the
// note is for.
//
// RUN: tools/live-checks.sh test/live/notes_one_list.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { person, newCampaign, newPage, addMember, enableAddons, once, done, BASE } from './_live.mjs';

after(done);

const ok = async (p) => { const r = await p; assert.ok(r.ok, `answered ${r.status}: ${JSON.stringify(r.body).slice(0, 200)}`); return r.body; };

const table = once(async () => {
  const [owner, codm, scribe, ana, bo, stranger] = await Promise.all(
    [['own', 'Devin'], ['codm', 'Cora'], ['scr', 'Sol'], ['ana', 'Priya'], ['bo', 'Mara'], ['str', 'Nobody']]
      .map(([tag, name]) => person({ tag, name })));
  const cid = await newCampaign(owner, 'One list of notes');
  await enableAddons(owner, cid, ['notes', 'jot-notes', 'player-notes']);
  for (const [who, role] of [[codm, 'player'], [scribe, 'scribe'], [ana, 'player'], [bo, 'player']]) await addMember(owner, cid, who, role);
  const members = await ok(owner.api(`/campaigns/${cid}/notes/members`));
  const id = (who) => members.find((m) => m.username === who.name).user_id;
  const gate = await newPage(owner, cid, 'Location', 'Lions Gate');
  const vault = await newPage(owner, cid, 'Location', 'The Vault');
  const show = (page, yes) => ok(owner.api(`/campaigns/${cid}/entities/${page}/permissions`, { method: 'PUT', body: { visibility: 'default', is_private: !yes } }));
  await show(gate, true);
  await show(vault, true);
  const people = { owner, codm, scribe, ana, bo };
  for (const p of Object.values(people)) await p.go(`/campaigns/${cid}`);
  await ok(owner.api(`/campaigns/${cid}/dm-grants`, { method: 'PUT', body: { user_ids: [id(codm)] } }));

  // Every audience, from each store, by Priya; and one private note by Mara.
  const jot = (who, page, title, body = {}) => ok(who.api(`/campaigns/${cid}/notes`, { method: 'POST', body: { title, entityId: page, content: [{ type: 'text', value: title + ' words' }], ...body } }));
  const player = (who, page, title, body = {}) => ok(who.api(`/campaigns/${cid}/entities/${page}/notes`, { method: 'POST', body: { title, bodyHtml: `<p>${title} words</p>`, audience: 'private', ...body } }));
  await jot(ana, gate, 'jot private');
  await jot(ana, gate, 'jot party', { visibility: 'party' });
  await jot(ana, gate, 'jot gm', { visibility: 'gm' });
  await jot(ana, gate, 'jot mara', { visibility: 'custom', sharedWith: [id(bo)] });
  await player(ana, gate, 'player private');
  await player(ana, gate, 'player party', { audience: 'everyone' });
  await player(ana, gate, 'player gm', { audience: 'dm_only' });
  await player(ana, gate, 'player mara', { audience: 'custom', sharedWith: [id(bo)] });
  await player(scribe, gate, 'player scribes', { audience: 'dm_scribe' });
  await player(bo, gate, 'mara private');
  const hidden = await player(ana, vault, 'on a hidden page', { audience: 'everyone' });
  await show(vault, false);
  return { ...people, stranger, cid, gate, vault, hidden, id };
});

// The titles the panel draws on a tab.
async function panel(who, cid, page, tab) {
  await who.go(`/campaigns/${cid}/entities/${page}`);
  await who.page.locator('.jot-tab').click();
  if (tab) await who.page.locator(`.notes-tab[data-tab="${tab}"]`).click();
  await who.page.waitForFunction(() => !document.querySelector('.notes-list .fa-spinner'));
  return (await who.page.locator('.notes-list .note-title').allTextContents()).sort();
}

const PARTY = ['jot party', 'player party'];
const GM = [...PARTY, 'jot gm', 'player gm', 'player scribes'].sort();
const SEES = {
  owner: GM,
  codm: GM,
  scribe: [...PARTY, 'player scribes'].sort(),
  ana: ['jot gm', 'jot mara', 'jot party', 'jot private', 'player gm', 'player mara', 'player party', 'player private'],
  bo: [...PARTY, 'jot mara', 'mara private', 'player mara'].sort(),
};

for (const [name, want] of Object.entries(SEES)) {
  test(`${name} sees on the page exactly the notes meant for them`, async () => {
    const t = await table();
    assert.deepEqual(await panel(t[name], t.cid, t.gate), want);
    t[name].assertClean();
  });
}

test('All my notes and the Journal hold only the viewer\'s own, never a page they lost', async () => {
  const t = await table();
  assert.deepEqual(await panel(t.ana, t.cid, t.gate, 'mine'), SEES.ana);
  assert.deepEqual(await panel(t.owner, t.cid, t.gate, 'mine'), []);
  const titles = async (who) => (await ok(who.api(`/campaigns/${t.cid}/notes/on-pages`))).map((n) => n.title).sort();
  assert.deepEqual(await titles(t.ana), SEES.ana);
  assert.deepEqual(await titles(t.bo), ['mara private']);
  assert.deepEqual(await titles(t.scribe), ['player scribes']);
  assert.deepEqual(await titles(t.owner), []);
  assert.deepEqual(await titles(t.codm), []);
  assert.deepEqual((await ok(t.ana.api(`/campaigns/${t.cid}/notes/on-pages?q=mara words`))).map((n) => n.title).sort(), ['jot mara', 'player mara']);
  const own = await ok(t.ana.api(`/campaigns/${t.cid}/player-notes/own`));
  assert.ok(!own.some((n) => n.title === 'on a hidden page'));
  for (const path of ['notes/on-pages', 'player-notes/own', `entities/${t.gate}/notes`]) {
    const r = await t.stranger.page.request.get(`${BASE}/campaigns/${t.cid}/${path}`);
    const body = await r.text();
    assert.ok(!/jot|player p|player g|mara/.test(body.toLowerCase().replace(/player-notes/g, '')) || r.status() >= 400, `a stranger got ${r.status()} from ${path}`);
  }
});

test('Share, edit and delete go to the note\'s own store', async () => {
  const t = await table();
  const { ana, cid, gate } = t;
  const card = (title) => ana.page.locator('.note-card', { has: ana.page.locator('.note-title', { hasText: title }) });
  const stores = async (title) => {
    const jots = await ok(ana.api(`/campaigns/${cid}/notes?scope=entity&entity_id=${gate}`));
    const players = await ok(ana.api(`/campaigns/${cid}/entities/${gate}/notes`));
    return { jot: jots.find((n) => n.title === title), player: players.find((n) => n.title === title) };
  };
  await panel(ana, cid, gate);

  for (const [title, kind, field, shared] of [['player private', 'player', 'audience', 'everyone'], ['jot private', 'jot', 'visibility', 'party']]) {
    const other = kind === 'jot' ? 'player' : 'jot';
    await card(title).locator('.note-share-btn').click();
    await card(title).locator('input[value="party"]').check();
    await card(title).getByText('You and the party').first().waitFor();
    let now = await stores(title);
    assert.equal(now[kind][field], shared);
    assert.equal(now[other], undefined, 'nothing was copied to the other store');
    await card(title).locator('.note-share-btn').click();
    await card(title).locator('input[value="private"]').check();
    await card(title).getByText('Only you').first().waitFor();
    now = await stores(title);
    assert.equal(now[kind][field], 'private');

    await card(title).hover();
    await card(title).locator('.note-edit-btn').click();
    const body = card(title).locator('.ProseMirror');
    // The card's title is a field while it is edited, so it is found by id.
    const open = ana.page.locator('.note-card.is-editing');
    await (await open.locator('.ProseMirror').count() ? open.locator('.ProseMirror') : body).pressSequentially('!');
    await open.locator('.note-done-btn').click();
    await card(title).waitFor();
    await ana.page.waitForTimeout(400);
    now = await stores(title);
    assert.match(kind === 'jot' ? now.jot.entryHtml : now.player.bodyHtml, /!/);
    assert.equal(now[kind][field], 'private', 'an edit leaves who can read it alone');

    await card(title).hover();
    await Promise.all([
      ana.page.waitForResponse((r) => r.request().method() === 'DELETE' && r.ok(), { timeout: 20000 }),
      card(title).locator('.note-delete-btn').click(),
    ]);
    assert.equal((await stores(title))[kind], undefined);
    SEES.ana = SEES.ana.filter((x) => x !== title);
  }
  ana.assertClean();
});

test('a player can read a shared Player Note but gets no way to change it', async () => {
  const t = await table();
  await panel(t.bo, t.cid, t.gate);
  const card = t.bo.page.locator('.note-card', { has: t.bo.page.locator('.note-title', { hasText: 'player party' }) });
  assert.equal(await card.locator('.note-edit-btn, .note-delete-btn, .note-share-btn, .note-pin-btn').count(), 0);
  // The name is filled in once the member list has loaded.
  await card.locator('.note-who', { hasText: 'Priya, for the party' }).waitFor();
});

test('the writing line saves for who it says, then is private again', async () => {
  const t = await table();
  const { bo, cid, gate } = t;
  await panel(bo, cid, gate);
  const line = bo.page.locator('.jot-compose');
  await line.locator('.jot-compose-input').fill('Smells of lamp oil');
  await line.locator('.note-share-btn').click();
  assert.equal(await line.locator('.note-share-members').isVisible(), false, 'no people to pick until Specific people is chosen');
  await line.locator('input[value="gm"]').check();
  await line.locator('.jot-compose-input').press('Enter');
  await bo.page.locator('.note-card', { hasText: 'Smells of lamp oil' }).waitFor();
  const made = (await ok(bo.api(`/campaigns/${cid}/notes?scope=entity&entity_id=${gate}`))).find((n) => JSON.stringify(n.content).includes('lamp oil'));
  assert.equal(made.visibility, 'gm');
  assert.equal(await line.locator('.note-share-word').textContent(), 'Only you');
  bo.assertClean();
});

test('the writing line never mixes two notes, two people or two audiences', async () => {
  const t = await table();
  const { bo, cid, gate } = t;
  await panel(bo, cid, gate);
  const line = bo.page.locator('.jot-compose');
  const input = line.locator('.jot-compose-input');
  // "Specific people" with nobody picked yet is private, never the party.
  await input.fill('Rope frays');
  await line.locator('.note-share-btn').click();
  await line.locator('input[value="everyone"], input[value="party"]').first().check();
  await line.locator('input[value="specific"]').check();
  await bo.page.waitForFunction(() => Object.keys(sessionStorage).some((k) => k.startsWith('chronicle-draft:jot:') && sessionStorage.getItem(k).includes('"private"')));
  const me = await bo.page.evaluate(() => document.querySelector('[data-widget="notes"]').dataset.userId);
  const keys = await bo.page.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith('chronicle-draft:jot:')));
  assert.ok(me && keys.length === 1 && keys[0].endsWith(':' + me), 'the kept words name their writer: ' + keys);
  // Words typed while a note is being saved stay for the next one.
  await bo.page.route('**/notes', async (r) => {
    if (r.request().method() === 'POST') await new Promise((d) => setTimeout(d, 700));
    await r.continue();
  });
  await input.press('Enter');
  await input.pressSequentially(' and then a bell');
  await bo.page.locator('.note-card', { hasText: 'Rope frays' }).waitFor();
  assert.equal(await input.inputValue(), 'and then a bell');
  await input.fill('');
  const made = (await ok(bo.api(`/campaigns/${cid}/notes?scope=entity&entity_id=${gate}`))).find((n) => JSON.stringify(n.content).includes('Rope frays'));
  assert.equal(made.visibility, 'private');
  // A note of this page under All my notes opens on This page, with no reload.
  await bo.page.locator('.notes-tab', { hasText: 'All my notes' }).click();
  await bo.page.locator('.note-card', { hasText: 'Rope frays' }).locator('.jot-page').click();
  await bo.page.locator('.note-card.note-highlight', { hasText: 'Rope frays' }).waitFor();
  assert.match(await bo.page.locator('.notes-tab-active').textContent(), /This page/);
  bo.assertClean();
});

test('the Journal\'s rows open the page with the panel at the note', async () => {
  const t = await table();
  const { ana, cid, gate } = t;
  await ana.go(`/campaigns/${cid}/journal`);
  const row = ana.page.locator('[data-page-note]', { hasText: 'player gm' });
  await row.waitFor();
  assert.match(await ana.page.locator('.nl-foot').textContent(), /6 on pages/);
  await row.click();
  await ana.page.waitForURL(`**/entities/${gate}**`);
  await ana.page.locator('.note-card.note-highlight .note-title', { hasText: 'player gm' }).waitFor();
  assert.equal(new URL(ana.page.url()).hash, '', 'the address is the page\'s own again');
  ana.assertClean();
});
