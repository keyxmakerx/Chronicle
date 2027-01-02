// Seeds one campaign with marked content and returns the marker table.
// Every marker is a unique string that only the owner may ever see; the crawl
// fails if one shows up for anyone else. Each seed step is independent: a step
// that cannot be done on this build is reported and skipped, so a changed form
// shows as "not seeded" instead of a silently weaker test.

import { randomBytes } from 'node:crypto';
import { Client } from './client.mjs';

export const RUN = randomBytes(4).toString('hex').toUpperCase();
export const mk = (key) => `ZQ${RUN}${key}`;

// Edits hidden things while viewers hold a socket open. Each edit carries a
// fresh marker; the live channel must not carry it to a viewer.
export async function liveEdits(s, log = console.log) {
  const { owner, player, ids, C } = s;
  const out = {};
  const mkm = (key, what) => { const k = mk(key); out[k] = what; return k; };
  const tryit = async (name, fn) => { try { await fn(); } catch (e) { log('live edit not done', name, '-', e.message); out.__skipped = [...(out.__skipped || []), name]; } };
  const J = (res, w) => { if (res.status >= 400) throw new Error(`${w} -> ${res.status}`); return res; };
  const doc = (x) => JSON.stringify({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: x }] }] });
  await tryit('hidden hand deck acts', async () => {
    if (!ids.handDeck || !ids.handCard) throw new Error('no hand deck');
    const t = mkm('LIVEDECKWORDS', 'live: new words typed on a card of a hero deck');
    J(await owner.put(`${C}/decks/${ids.handDeck}/cards/${ids.handCard}`, { json: { words: t } }), 'edit card');
    J(await owner.post(`${C}/decks/${ids.handDeck}/draw`, { json: { count: 1 } }), 'draw');
  });
  await tryit('a moment comes', async () => {
    // A card the Director says so for: a moment opens, and only Directors are told.
    const name = mkm('LIVEMOMENTCARD', 'live: name of a card whose moment came');
    let r = J(await owner.post(`${C}/decks`, { json: { name: 'Live moment deck ' + RUN, kind: 'event' } }), 'deck');
    const deck = JSON.parse(r.text).id;
    r = J(await owner.post(`${C}/decks/${deck}/cards`, { json: { name, copies: 1, when: [{ test: 'say' }] } }), 'card');
    const card = JSON.parse(r.text).cards.find((c) => c.name === name).id;
    J(await owner.post(`${C}/decks/${deck}/cards/${card}/say`, { json: { said: true } }), 'say');
    J(await owner.get(`${C}/decks/moments`, { headers: { Accept: 'application/json' } }), 'moments');
  });
  await tryit('a pause asked for', async () => {
    J(await player.post(`${C}/table-pause`, { json: {} }), 'ask');
  });
  await tryit('public control', async () => {
    const t = mkm('LIVEPUBLIC', 'live control: a visible map marker');
    delete out[t]; out.__control = t;
    J(await owner.post(`${C}/maps/${ids.map}/markers`, { json: { name: t, x: 9, y: 9, icon: 'fa-flag', color: '#00ff00', visibility: 'everyone' } }), 'marker');
  });
  await tryit('pin on a map given to no one', async () => {
    if (!ids.hiddenMap) throw new Error('no hidden map');
    const t = mkm('LIVEHIDDENMAP', 'live: pin open to everyone on a map given to no player');
    out.__scribeMay = [...(out.__scribeMay || []), t]; // Scribes see every map
    J(await owner.post(`${C}/maps/${ids.hiddenMap}/markers`, { json: { name: t, x: 7, y: 7, icon: 'fa-flag', color: '#00ff00', visibility: 'everyone' } }), 'marker');
  });
  await tryit('hidden page text', async () => {
    const t = mkm('LIVEPAGE', 'live: edit of a hidden page');
    J(await owner.put(`${C}/entities/${ids.hidden}/entry`, { json: { entry: doc(t), entry_html: `<p>${t}</p>` } }), 'entry');
  });
  await tryit('hidden page rename', async () => {
    const t = mkm('LIVERENAME', 'live: rename of a hidden page');
    J(await owner.put(`${C}/entities/${ids.hidden}`, { json: { name: t } }), 'rename');
  });
  await tryit('hidden page secret', async () => {
    const t = mkm('LIVESECRET', 'live: inline secret saved on a visible page');
    J(await owner.put(`${C}/entities/${ids.open}/entry`, { json: { entry: doc('x'), entry_html: `<p>open <span data-secret="true">${t}</span></p>` } }), 'entry');
  });
  await tryit('dm-only calendar event', async () => {
    const t = mkm('LIVECAL', 'live: Director-only calendar event');
    J(await owner.post(`${C}/calendars/${ids.cal}/events`, { json: { name: t, year: 1000, month: 3, day: 3, visibility: 'dm_only' } }), 'event');
  });
  await tryit('dm-only timeline event', async () => {
    const t = mkm('LIVETL', 'live: Director-only timeline event');
    J(await owner.post(`${C}/timelines/${ids.tl}/standalone-events`, { json: { name: t, year: 1000, month: 3, day: 4, visibility: 'dm_only' } }), 'event');
  });
  await tryit('dm-only marker', async () => {
    const t = mkm('LIVEMARKER', 'live: Director-only map marker');
    J(await owner.post(`${C}/maps/${ids.map}/markers`, { json: { name: t, x: 5, y: 5, icon: 'fa-skull', color: '#f00', visibility: 'dm_only' } }), 'marker');
  });
  await tryit('gm layer drawing', async () => {
    const t = mkm('LIVEDRAW', 'live: drawing on the gm layer');
    const r = await owner.get(`${C}/maps/${ids.map}/layers`, { headers: { Accept: 'application/json' } });
    const lid = JSON.parse(r.text).find((l) => l.layer_type === 'gm')?.id;
    J(await owner.post(`${C}/maps/${ids.map}/drawings`, { json: { layer_id: lid, drawing_type: 'text', points: [{ x: 1, y: 1 }], stroke_color: '#000', stroke_width: 2, text_content: t, visibility: 'dm_only' } }), 'drawing');
  });
  await tryit('dm-only post', async () => {
    const t = mkm('LIVEPOST', 'live: Director-only post');
    J(await owner.post(`${C}/entities/${ids.open}/posts`, { json: { name: t, entry: JSON.parse(doc(t)), entryHtml: `<p>${t}</p>`, isPrivate: true } }), 'post');
  });
  await tryit('dm-only tag', async () => {
    const t = mkm('LIVETAG', 'live: Director-only tag');
    J(await owner.post(`${C}/tags`, { json: { name: t, color: '#0000ff', dmOnly: true } }), 'tag');
  });
  await tryit('dm-only note', async () => {
    const t = mkm('LIVENOTE', 'live: Director-only entity note');
    J(await owner.post(`${C}/entities/${ids.open}/notes`, { json: { audience: 'dm_only', title: t, body: JSON.parse(doc(t)), bodyHtml: `<p>${t}</p>` } }), 'note');
  });
  return out;
}

export async function seed(base, log = console.log) {
  const owner = new Client(base, 'owner');
  const pw = 'crawl-pass-12345';
  const ownerEmail = `owner-${RUN}@crawl.test`.toLowerCase();
  const playerEmail = `player-${RUN}@crawl.test`.toLowerCase();
  const scribeEmail = `scribe-${RUN}@crawl.test`.toLowerCase();
  await owner.register(ownerEmail, 'Owner Olive', pw);

  let r = await owner.post('/campaigns', { body: { name: 'Crawl ' + RUN, csrf_token: owner.csrf() } });
  const cid = r.url.match(/campaigns\/([0-9a-f-]{36})/)?.[1];
  if (!cid) throw new Error('campaign not created: ' + r.url);
  const C = `/campaigns/${cid}`;

  const player = new Client(base, 'player');
  await player.register(playerEmail, 'Pat Player', pw);
  const player2 = new Client(base, 'player2');
  const player2Email = `player2-${RUN}@crawl.test`.toLowerCase();
  await player2.register(player2Email, 'Quinn Player', pw);
  const scribe = new Client(base, 'scribe');
  await scribe.register(scribeEmail, 'Sam Scribe', pw);
  const guest = new Client(base, 'guest');
  for (const [em, role] of [[playerEmail, 'player'], [player2Email, 'player'], [scribeEmail, 'scribe']]) {
    r = await owner.post(`${C}/members`, { body: { email: em, role, csrf_token: owner.csrf() } });
    if (r.status >= 400) throw new Error(`add ${role}: ${r.status}`);
    // Nobody joins without accepting, so each one opens their invite link.
    const link = (r.text.match(/\/invites\/accept\?token=[A-Za-z0-9_-]+/) || [])[0];
    if (!link) throw new Error(`add ${role}: no invite link came back`);
    const who = { [playerEmail]: player, [player2Email]: player2, [scribeEmail]: scribe }[em];
    const a = await who.get(link);
    if (a.status >= 400 || !a.text.includes('Welcome!')) throw new Error(`accept ${role}: ${a.status}`);
  }

  const ids = { cid, C };
  const markers = {}; // marker string -> description
  const playerOnly = {}; // marker -> description: private to the first player; nobody else may see it
  const skipped = [];
  const controlsExtra = []; // visible text some viewers must see, beyond the page controls
  const scribeMay = new Set(); // markers a Scribe is allowed to see (GM-tier by design)
  const m = (key, what, opts = {}) => { const s = mk(key); markers[s] = what; if (opts.scribe) scribeMay.add(s); return s; };
  const step = async (name, fn) => {
    try { await fn(); log('seeded  ', name); }
    catch (e) { skipped.push(`${name}: ${e.message}`); log('NOT SEEDED', name, '-', e.message); }
  };
  const must = (res, what) => {
    if (res.status >= 400) throw new Error(`${what} -> ${res.status} ${res.text.slice(0, 160).replace(/\s+/g, ' ')}`);
    return res;
  };

  // Categories: the first two the campaign starts with.
  r = await owner.get(`${C}/entities/new`);
  const typeOpts = [...r.text.matchAll(/<option value="(\d+)"[^>]*>([^<]+)</g)].map((x) => ({ id: +x[1], name: x[2] }));
  const typeId = (n) => typeOpts.find((t) => t.name === n)?.id;
  ids.types = typeOpts;

  // New campaigns start with most add-ons off; their pages answer 404 until on.
  r = await owner.get(`${C}/addons`, { headers: { Accept: 'application/json' } });
  try {
    for (const a of JSON.parse(r.text) || []) {
      if (a.enabled || a.addon_category === 'system') continue;
      await owner.put(`${C}/addons/${a.addon_id}/toggle`, { body: { action: 'enable', csrf_token: owner.csrf() } });
    }
  } catch { skipped.push('addons: could not list/enable'); }

  // Everyone lets an outside app build for them, so the walk reads the app
  // routes (notes, calendar, screen and builders) as that app would.
  for (const c of [owner, player, player2, scribe]) {
    r = await c.post(`${C}/notes/allow-app`, { json: { origin: new URL(base).origin, build: true }, headers: { Accept: 'application/json' } });
    try { c.grant = JSON.parse(r.text).token; } catch { /* said below */ }
    if (!c.grant) skipped.push(`allow an outside app as ${c.label}: ${r.status}`);
  }

  const create = async (name, type, isPrivate) => {
    const res = await owner.post(`${C}/entities`, {
      body: { name, entity_type_id: typeId(type), is_private: isPrivate ? 'true' : 'false', csrf_token: owner.csrf() },
    });
    const id = res.url.match(/entities\/([0-9a-f-]{36})/)?.[1];
    if (!id) throw new Error('create ' + name + ' -> ' + res.status + ' ' + res.url);
    // A new page takes the campaign's default (private); say what we mean.
    const p = await owner.put(`${C}/entities/${id}/permissions`, { json: { visibility: 'default', is_private: !!isPrivate, permissions: [] } });
    if (p.status >= 400) throw new Error('set visibility of ' + name + ' -> ' + p.status);
    return id;
  };
  const putJSON = (path, json) => owner.put(path, { json });
  const postJSON = (path, json) => owner.post(path, { json });
  const doc = (...paras) => JSON.stringify({ type: 'doc', content: paras.map((p) => ({ type: 'paragraph', content: p })) });
  const t = (text, secret) => (secret ? { type: 'text', text, marks: [{ type: 'secret' }] } : { type: 'text', text });

  // A visible page everything else hangs off.
  const open = await create('Open page ' + RUN, 'Location', false);
  ids.open = open;

  // 1. Hidden page: name and text.
  await step('hidden page', async () => {
    const name = m('HIDNAME', 'hidden page name');
    const body = m('HIDBODY', 'hidden page text');
    const hid = await create(name, 'Location', true);
    ids.hidden = hid;
    must(await putJSON(`${C}/entities/${hid}/entry`, { entry: doc([t(body)]), entry_html: `<p>${body}</p>` }), 'entry');
  });

  // 2. Visible page with an inline secret and a hidden-from-players passage.
  await step('inline secret', async () => {
    const vis = m('PUBTEXT', '(control) visible text must appear');
    const sec = m('INLINESECRET', 'inline secret inside a visible page');
    must(await putJSON(`${C}/entities/${open}/entry`, {
      entry: doc([t(vis + ' ', false), t(sec, true)]),
      entry_html: `<p>${vis} <span data-secret="true">${sec}</span></p>`,
    }), 'entry');
  });
  delete markers[mk('PUBTEXT')]; // the control is checked separately

  // 3. Mention of the hidden page, on the same visible page as the secret.
  await step('mention of hidden page', async () => {
    if (!ids.hidden) throw new Error('needs hidden page');
    const mention = m('MENTIONFAKE', 'stored name inside a mention of the hidden page');
    const vis = mk('PUBTEXT'), sec = mk('INLINESECRET');
    const link = { type: 'text', text: mention, marks: [{ type: 'link', attrs: { href: `${C}/entities/${ids.hidden}`, 'data-mention-id': ids.hidden } }] };
    must(await putJSON(`${C}/entities/${open}/entry`, {
      entry: JSON.stringify({ type: 'doc', content: [
        { type: 'paragraph', content: [t(vis + ' '), t(sec, true)] },
        { type: 'paragraph', content: [t('see '), link] },
      ] }),
      entry_html: `<p>${vis} <span data-secret="true">${sec}</span></p><p>see <a data-mention-id="${ids.hidden}" href="${C}/entities/${ids.hidden}">${mention}</a></p>`,
    }), 'entry');
  });

  // 4. Relation to the hidden page.
  await step('relation to hidden page', async () => {
    if (!ids.hidden) throw new Error('needs hidden page');
    must(await postJSON(`${C}/entities/${open}/relations`, { targetEntityId: ids.hidden, relationType: m('RELTYPE', 'relation label to hidden page'), reverseRelationType: 'rev' }), 'relation');
  });

  // 5. Director-only tag on the visible page.
  await step('Director-only tag', async () => {
    const tag = m('DMTAG', 'Director-only tag name');
    r = must(await postJSON(`${C}/tags`, { name: tag, color: '#ff0000', dmOnly: true }), 'create tag');
    const tid = JSON.parse(r.text)?.id;
    if (!tid) throw new Error('no tag id: ' + r.text.slice(0, 120));
    must(await putJSON(`${C}/entities/${open}/tags`, { tagIds: [tid] }), 'set tags');
  });

  // 6. Post, note.
  await step('Director-only post', async () => {
    const name = m('DMPOSTNAME', 'Director-only post name');
    const body = m('DMPOSTBODY', 'Director-only post text');
    must(await postJSON(`${C}/entities/${open}/posts`, { name, entry: JSON.parse(doc([t(body)])), entryHtml: `<p>${body}</p>`, isPrivate: true }), 'post');
  });
  await step('Director-only entity note', async () => {
    const title = m('DMNOTETITLE', 'Director-only entity note title');
    const body = m('DMNOTEBODY', 'Director-only entity note text');
    must(await postJSON(`${C}/entities/${open}/notes`, { audience: 'dm_only', title, body: JSON.parse(doc([t(body)])), bodyHtml: `<p>${body}</p>` }), 'note');
  });


  const idOf = (res) => { try { return JSON.parse(res.text)?.id; } catch { return undefined; } };
  const hidden = (...a) => a.filter(Boolean);
  ids.extra = [];

  // 7. Hidden NPC (a Director-only Character page).
  await step('hidden NPC', async () => {
    const name = m('NPCNAME', 'hidden NPC name');
    const body = m('NPCBODY', 'hidden NPC text');
    const id = await create(name, 'Character', true);
    ids.npc = id;
    must(await putJSON(`${C}/entities/${id}/entry`, { entry: doc([t(body)]), entry_html: `<p>${body}</p>` }), 'entry');
  });

  // 8. Calendar: a Director-only event and an unannounced future one.
  await step('calendar events', async () => {
    r = must(await postJSON(`${C}/calendars`, { mode: 'fantasy', name: 'Cal ' + RUN, current_year: 1000, hours_per_day: 24, minutes_per_hour: 60, seconds_per_minute: 60 }), 'calendar');
    const cal = idOf(r) || JSON.parse(r.text)?.calendar?.id;
    if (!cal) throw new Error('no calendar id ' + r.text.slice(0, 100));
    ids.cal = cal;
    r = must(await postJSON(`${C}/calendars/${cal}/events`, { name: m('CALDMEVENT', 'Director-only calendar event name'), description: m('CALDMEVENTDESC', 'Director-only calendar event text'), year: 1000, month: 1, day: 3, visibility: 'dm_only' }), 'dm event');
    ids.extra.push(idOf(r));
    r = must(await postJSON(`${C}/calendars/${cal}/events`, { name: m('CALFUTURE', 'unannounced future calendar event name'), description: m('CALFUTUREDESC', 'unannounced future calendar event text'), year: 1000, month: 2, day: 20, visibility: 'everyone', announced: 'on_day' }), 'future event');
    ids.extra.push(idOf(r));
  });

  // 9. Timeline: a Director-only event connected to a visible one.
  await step('timeline events', async () => {
    const f = { name: 'Line ' + RUN, description: '' };
    if (ids.cal) f.calendar_id = ids.cal;
    r = await owner.post(`${C}/timelines`, { body: { ...f, csrf_token: owner.csrf() } });
    const tid = r.url.match(/timelines\/([0-9a-f-]{36})/)?.[1];
    if (!tid) throw new Error('no timeline: ' + r.status + ' ' + r.url);
    ids.tl = tid;
    r = must(await postJSON(`${C}/timelines/${tid}/standalone-events`, { name: 'Open event ' + RUN, year: 1000, month: 1, day: 1, visibility: 'everyone' }), 'open event');
    const a = idOf(r);
    r = must(await postJSON(`${C}/timelines/${tid}/standalone-events`, { name: m('TLDMEVENT', 'Director-only timeline event name'), description: m('TLDMEVENTDESC', 'Director-only timeline event text'), year: 1000, month: 1, day: 2, visibility: 'dm_only' }), 'dm event');
    const b = idOf(r);
    ids.extra.push(a, b);
    must(await postJSON(`${C}/timelines/${tid}/connections`, { source_id: a, target_id: b, source_type: 'standalone', target_type: 'standalone', label: m('TLCONNLABEL', 'label on a connection to a Director-only timeline event'), style: 'solid' }), 'connection');
  });

  // 10. Maps: a Director-only layer with a drawing and marker.
  await step('map layer, drawing, marker', async () => {
    r = must(await postJSON(`${C}/maps`, { name: 'Map ' + RUN, image_width: 800, image_height: 600 }), 'map');
    const mid = idOf(r) || JSON.parse(r.text)?.map?.id;
    if (!mid) throw new Error('no map id ' + r.text.slice(0, 100));
    ids.map = mid;
    r = must(await postJSON(`${C}/maps/${mid}/layers`, { name: m('GMLAYER', 'gm layer name'), layer_type: 'gm', sort_order: 5, is_visible: true, opacity: 1 }), 'layer');
    const lid = idOf(r);
    ids.extra.push(lid);
    must(await postJSON(`${C}/maps/${mid}/drawings`, { layer_id: lid, drawing_type: 'text', points: [{ x: 10, y: 10 }], stroke_color: '#000', stroke_width: 2, text_content: m('GMDRAWTEXT', 'text of a drawing on the gm layer'), visibility: 'dm_only' }), 'drawing');
    must(await postJSON(`${C}/maps/${mid}/markers`, { name: m('DMMARKER', 'Director-only map marker name'), description: m('DMMARKERDESC', 'Director-only map marker text'), x: 40, y: 40, icon: 'fa-skull', color: '#f00', visibility: 'dm_only' }), 'marker');
    // An open pin linked to the hidden page: its name (HIDNAME) must not ride along.
    must(await postJSON(`${C}/maps/${mid}/markers`, { name: 'Linked pin ' + RUN, x: 50, y: 50, icon: 'fa-flag', color: '#0f0', visibility: 'everyone', entity_id: ids.hidden }), 'linked pin');
  });

  // 10b. A ledger row from the hidden page with a Director note.
  await step('armory ledger note', async () => {
    must(await postJSON(`${C}/armory/transactions`, { shop_entity_id: ids.hidden, transaction_type: 'gift', quantity: 1, notes: m('LEDGERNOTE', 'Director note on a ledger row from a hidden shop') }), 'transaction');
  });

  // 11. Session recap with a Director-only passage.
  await step('session recap', async () => {
    r = await owner.post(`${C}/sessions`, { body: { name: 'Night ' + RUN, summary: m('SESSIONSUMMARY', 'session summary (owner wrote it for everyone? checked below)'), scheduled_date: '2026-12-01', csrf_token: owner.csrf() } });
    const sid = r.url.match(/sessions\/([0-9a-f-]{36})/)?.[1] || (r.text.match(/sessions\/([0-9a-f-]{36})/) || [])[1];
    if (!sid) throw new Error('no session: ' + r.status + ' ' + r.url);
    ids.session = sid;
    const rec = mk('RECAPSECRET'); // recaps drop secret passages on save, so this is not a marker
    const pubrec = mk('RECAPPUB');
    must(await putJSON(`${C}/sessions/${sid}/recap`, { recap_html: `<p>${pubrec} <span data-secret="true">${rec}</span></p>`, entry_html: `<p>${pubrec} <span data-secret="true">${rec}</span></p>`, entry: doc([t(pubrec + ' '), t(rec, true)]) }), 'recap');
    delete markers[mk('SESSIONSUMMARY')];
  });
  // The session summary is shown to players by design; it is only a control.
  delete markers[mk('SESSIONSUMMARY')];

  // 12. Director-only field value: a gm_only field on the Location category.
  await step('Director-only field value', async () => {
    const etid = typeId('Location');
    r = must(await putJSON(`${C}/entity-types/${etid}`, { fields: [{ key: 'gmsecret', label: 'Secret', type: 'text', section: 'Basics', gm_only: true }, { key: 'pubfield', label: 'Public', type: 'text', section: 'Basics' }] }), 'entity type');
    const val = m('GMFIELD', 'Director-only field value');
    must(await putJSON(`${C}/entities/${open}/fields`, { fields_data: { gmsecret: val, pubfield: mk('PUBFIELD') } }), 'fields');
  });

  // 13. A drawing left on the gm layer with the default visibility.
  await step('drawing on gm layer, default visibility', async () => {
    if (!ids.map) throw new Error('needs map');
    r = await owner.get(`${C}/maps/${ids.map}/layers`, { headers: { Accept: 'application/json' } });
    const lid = JSON.parse(r.text).find((l) => l.layer_type === 'gm')?.id;
    must(await postJSON(`${C}/maps/${ids.map}/drawings`, { layer_id: lid, drawing_type: 'text', points: [{ x: 20, y: 20 }], stroke_color: '#000', stroke_width: 2, text_content: m('GMDRAWDEFAULT', 'drawing on the gm layer with default visibility') }), 'drawing');
  });

  // 14. Armory: an item page held in the owner's stash, a stash, an inventory.
  await step('armory stash and item', async () => {
    const item = m('ARMORYITEM', 'name of an item page only the owner holds');
    const itemId = await create(item, 'Item', true);
    ids.item = itemId;
    r = must(await owner.post(`${C}/armory/stashes`, { body: { name: m('STASHNAME', 'owner stash name', { scribe: true }), location: m('STASHLOC', 'owner stash location', { scribe: true }), csrf_token: owner.csrf() } }), 'stash');
    r = await owner.get(`${C}/armory/stashes`);
    const sid = (r.text.match(/armory\/stashes\/(\d+)/) || [])[1];
    if (sid) must(await owner.post(`${C}/armory/stashes/${sid}/items`, { body: { item_id: itemId, quantity: '1', csrf_token: owner.csrf() } }), 'stash item');
    else throw new Error('stash id not found on page (stash created, item not added)');
  });
  await step('armory inventory', async () => {
    must(await postJSON(`${C}/armory/instances`, { name: mk('INVNAME'), description: mk('INVDESC') }), 'instance');
  });

  // 14b. Shop goods: pages made for a shop's stock. Kept out of every list,
  // search and Auto-link for everyone (the Director included); a good listed
  // openly shows in its shop to anyone who can see the shop, and a hidden
  // listing shows nowhere to a player.
  const mayShow = {}; // marker -> ids of the pages that may show it
  await step('shop goods', async () => {
    const shop = await create('Crawl shop ' + RUN, 'Shop', false);
    ids.shop = shop;
    const vis = m('SHOPGOODVIS', 'a shop good listed openly (must stay out of lists, search and Auto-link)');
    const hid = m('SHOPGOODHID', 'a shop good in a Director-only listing (must show to no player at all)');
    must(await postJSON(`${C}/armory/shops/${shop}/stock`, { goods: [{ name: vis, price: 5, quantity: 2 }] }), 'keep visible good');
    must(await postJSON(`${C}/armory/shops/${shop}/stock`, { goods: [{ name: hid, price: 9, quantity: 1 }], hiddenFromPlayers: true }), 'keep hidden good');
    r = must(await owner.get(`${C}/entities/${shop}/relations`, { headers: { Accept: 'application/json' } }), 'shop relations');
    const rels = JSON.parse(r.text);
    const visId = rels.find((x) => x.targetEntityName === vis)?.targetEntityId;
    const hidId = rels.find((x) => x.targetEntityName === hid)?.targetEntityId;
    if (!visId || !hidId) throw new Error('the kept goods are not in the shop relations');
    ids.goodVis = visId; ids.goodHid = hidId;
    mayShow[vis] = [shop, visId];
    controlsExtra.push(vis);
  });

  // A page used only by Director-only listings must be hidden, even when a
  // public listing once sold it: listed openly in one shop and hidden in
  // another, then the open listing removed. No player may see it anywhere.
  await step('shop good whose last public listing was removed', async () => {
    const shopA = ids.shop;
    const shopB = await create('Crawl second shop ' + RUN, 'Shop', false);
    ids.shopB = shopB;
    const flip = m('SHOPGOODFLIP', 'a shop good whose only public listing was removed (hidden listing left)');
    must(await postJSON(`${C}/armory/shops/${shopA}/stock`, { goods: [{ name: flip, price: 3, quantity: 1 }] }), 'keep open listing');
    must(await postJSON(`${C}/armory/shops/${shopB}/stock`, { goods: [{ name: flip, price: 3, quantity: 1 }], hiddenFromPlayers: true }), 'keep hidden listing');
    r = must(await owner.get(`${C}/entities/${shopA}/relations`, { headers: { Accept: 'application/json' } }), 'shop relations');
    const rel = JSON.parse(r.text).find((x) => x.targetEntityName === flip);
    if (!rel) throw new Error('the open listing was not made');
    ids.goodFlip = rel.targetEntityId;
    must(await owner.del(`${C}/entities/${shopA}/relations/${rel.id}`), 'remove open listing');
  });

  // 14c. A Director's card deck: every string a Director types into it gets a
  // marker of its own (the deck's name, the back's words, a kind's name, a
  // card's name, words, corner and note), one card wears a picture, and one
  // card is drawn into the shown spot where only a Director sees its face.
  // Every workshop page and fragment is named in the walk, not left to route
  // expansion, and so are the picture's file and thumbnail.
  // The front page offers a public world's newest pages to anyone.
  const extraUrls = ['/', `${C}/armory?goods=1`, `${C}/armory?goods=1&q=ZQ${RUN}`];
  const pictureUrls = [];
  await step('a Director deck', async () => {
    const name = m('DECKNAME', 'name of a deck only the Director may open');
    r = must(await postJSON(`${C}/decks`, { name, kind: 'event' }), 'deck');
    const deck = JSON.parse(r.text).id;
    if (!deck) throw new Error('no deck id in the answer');
    ids.deck = deck;
    // Back words and a kind's name hold 24 characters, a corner value 12; the markers fit.
    const backWords = m('DECKBACK', 'the words on a deck back');
    const kindName = m('DECKKIND', 'name of a card kind in a Director deck');
    must(await owner.put(`${C}/decks/${deck}`, { json: { version: 1, look: { back: { words: backWords }, kinds: [{ key: 'bane', name: kindName, colour: 'rose', sign: 'star' }] } } }), 'look');
    const face = m('DECKFACE', 'name of a card still face down in the pile');
    const words = m('DECKWORDS', 'words on a card still face down in the pile');
    const note = m('DECKNOTE', 'a Director note on a card');
    const corner = m('DC', 'corner value of a card');
    r = must(await postJSON(`${C}/decks/${deck}/cards`, { name: face, words, directorNote: note, corner, kindKey: 'bane', copies: 1 }), 'card');
    const cards = JSON.parse(r.text).cards || [];
    const card = (cards.find((c) => c.name === face) || {}).id;
    // A picture, on the card, that no one but a Director may fetch while it is face down.
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    r = await owner.upload('/media/upload', { campaign_id: cid, usage_type: 'attachment' }, png);
    if (r.status >= 400) throw new Error('picture upload -> ' + r.status + ' ' + r.text.slice(0, 120));
    const pic = JSON.parse(r.text).id;
    if (!pic) throw new Error('no picture id in the answer');
    if (card) must(await owner.put(`${C}/decks/${deck}/cards/${card}`, { json: { picture: pic } }), 'card picture');
    pictureUrls.push(`/media/${pic}`, `/media/${pic}/thumb/300`, `/media/${pic}/thumb/800`);
    ids.picture = pic;
    const base = `${C}/decks/workshop`;
    extraUrls.push(base, `${base}/new`);
    for (const tail of ['', '/table', '/cards', '/look', '/rules', '/players', '?tab=look', '?tab=rules', '?tab=players']) extraUrls.push(`${base}/${deck}${tail}`);
    if (card) extraUrls.push(`${base}/${deck}/cards?card=${card}`, `${base}/${deck}?tab=cards&card=${card}`, `${base}/${deck}/look?kind=bane`);
    must(await postJSON(`${C}/decks/${deck}/draw`, { count: 1 }), 'draw');
  });

  // 14d. A hero deck with a hand: two players each claim a hero and are chosen
  // for the deck, one card (its name, words, kind, corner, note and picture all
  // marked) is dealt face down into the first player's hand and one is left in
  // the pile. A player's own hand, another player's, a Scribe's and a stranger's
  // may not hold any of it before the card is turned; the turn request is sent
  // only by people who may not turn it. A Director's draw and edits run live.
  const postProbes = [];
  await step("a hero deck's hands", async () => {
    const heroA = await create('Hand hero A ' + RUN, 'Character', false);
    const heroB = await create('Hand hero B ' + RUN, 'Character', false);
    for (const h of [heroA, heroB]) must(await owner.post(`${C}/characters/playable`, { body: { entity_id: h, playable: '1', csrf_token: owner.csrf() } }), 'make playable');
    must(await player.post(`${C}/entities/${heroA}/claim`, { body: { csrf_token: player.csrf() } }), 'claim A');
    must(await player2.post(`${C}/entities/${heroB}/claim`, { body: { csrf_token: player2.csrf() } }), 'claim B');
    ids.heroA = heroA;
    ids.heroB = heroB;
    r = must(await postJSON(`${C}/decks`, { name: 'Hands deck ' + RUN, kind: 'hero', settings: { knows: 'count', othersSee: 'back', arrives: 'down', draws: 'players' } }), 'hand deck');
    const deck = JSON.parse(r.text).id;
    ids.handDeck = deck;
    const kind = m('HANDKIND', 'name of a card kind in a hero deck');
    must(await owner.put(`${C}/decks/${deck}`, { json: { version: 1, look: { kinds: [{ key: 'bane', name: kind, colour: 'rose', sign: 'star' }] } } }), 'hand look');
    const face = m('HANDFACE', 'name of a card face down in a player hand');
    const words = m('HANDWORDS', 'words of a card face down in a player hand');
    const note = m('HANDNOTE', 'a Director note on a card in a hand');
    const corner = m('HC', 'corner value of a card in a hand');
    r = must(await postJSON(`${C}/decks/${deck}/cards`, { name: face, words, directorNote: note, corner, kindKey: 'bane', copies: 1 }), 'hand card');
    const card = (JSON.parse(r.text).cards.find((c) => c.name === face) || {}).id;
    if (!card) throw new Error('no card id');
    ids.handCard = card;
    must(await postJSON(`${C}/decks/${deck}/cards`, { name: 'Plain filler ' + RUN, words: 'filler words', kindKey: 'bane', copies: 3 }), 'filler card');
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    r = await owner.upload('/media/upload', { campaign_id: cid, usage_type: 'attachment' }, png);
    if (r.status >= 400) throw new Error('hand picture upload -> ' + r.status);
    const pic = JSON.parse(r.text).id;
    must(await owner.put(`${C}/decks/${deck}/cards/${card}`, { json: { picture: pic } }), 'hand card picture');
    pictureUrls.push(`/media/${pic}`, `/media/${pic}/thumb/300`, `/media/${pic}/thumb/800`);
    // The players are chosen by the ids the Players tab names them with.
    r = must(await owner.get(`${C}/decks/workshop/${deck}/players`), 'players tab');
    const rows = [...r.text.matchAll(/data-user="([0-9a-f-]{36})"[\s\S]*?<span>([^<]+)<\/span>/g)].map((x) => ({ id: x[1], name: x[2] }));
    const a = rows.find((x) => x.name === 'Pat Player'), b = rows.find((x) => x.name === 'Quinn Player');
    if (!a || !b) throw new Error('the players are not on the Players tab');
    r = must(await owner.get(`${C}/decks/${deck}`, { headers: { Accept: 'application/json' } }), 'deck');
    must(await owner.put(`${C}/decks/${deck}/players`, { json: { version: JSON.parse(r.text).version, players: [{ userId: a.id, drawsLeft: 2 }, { userId: b.id }] } }), 'choose players');
    r = must(await postJSON(`${C}/decks/${deck}/deal-card`, { cardId: card, to: 'hand', heroId: heroA }), 'deal');
    const copy = JSON.parse(r.text).copyId;
    if (!copy) throw new Error('no copy id');
    ids.handCopy = copy;
    const hand = `${C}/decks/hand`;
    extraUrls.push(hand, `${hand}/hero/${heroA}`, `${hand}/hero/${heroB}`, `${hand}/${deck}/copies/${copy}`, `${C}/entities/${heroA}`, `${C}/entities/${heroB}`);
    const base = `${C}/decks/workshop`;
    for (const tail of ['', '/table', '/cards', '/players']) extraUrls.push(`${base}/${deck}${tail}`);
    extraUrls.push(`${base}/${deck}/cards?card=${card}`, `${base}/${deck}?tab=cards&card=${card}`, `${base}/${deck}/look?kind=bane`);
    // Only people who may not turn this copy ask: turning it for its holder would show them the card.
    postProbes.push({ path: `${hand}/${deck}/copies/${copy}/turn`, who: ['other player', 'scribe', 'signedout'] });
  });

  // 14d2. Maps are hidden from players until given. The first map is given to
  // both heroes as its handout item, so its visible pin stays the live
  // control; a second map, with a pin open to everyone, is given to no one,
  // so no player, other player or stranger may learn its name or its pin.
  await step('the map given to both heroes', async () => {
    if (!ids.map || !ids.heroA || !ids.heroB) throw new Error('needs the map and both heroes');
    for (const h of [ids.heroA, ids.heroB]) {
      must(await owner.post(`${C}/armory/give`, { body: { character_id: h, map_id: ids.map, csrf_token: owner.csrf() } }), 'give map');
    }
  });
  await step('a map given to no one', async () => {
    r = must(await postJSON(`${C}/maps`, { name: m('HIDDENMAP', 'name of a map given to no player', { scribe: true }), image_width: 800, image_height: 600 }), 'hidden map');
    const mid = idOf(r) || JSON.parse(r.text)?.map?.id;
    if (!mid) throw new Error('no map id ' + r.text.slice(0, 100));
    ids.hiddenMap = mid;
    must(await postJSON(`${C}/maps/${mid}/markers`, { name: m('HIDDENMAPPIN', 'pin open to everyone on a map given to no player', { scribe: true }), x: 30, y: 30, icon: 'fa-flag', color: '#0f0', visibility: 'everyone' }), 'pin');
  });

  // 14e. A card that waits for its moment. Its tests are the Director's own and
  // name things no player may read: a Director-only tag on a player's hero, a
  // layer on a page no player can open, and a tracker kind shown to Directors
  // only. The facts hold, so a moment is open and its reading, its card and
  // every name in its sentences are the Director's alone. The Director's
  // routes for answering are asked as every other viewer and must refuse; the
  // moment must still be open, and the card unsaid, afterwards.
  await step('a card that waits for its moment', async () => {
    if (!ids.heroA || !ids.hidden) throw new Error('no hero or hidden page to name');
    const tagName = m('WHENTAG', 'name of a Director-only tag a hidden test names');
    const layerName = m('WHENLAYER', 'name of a layer on a hidden page a hidden test names');
    const kindName = m('WHENKIND', 'name of a Director-only tracker kind a hidden test names');
    const cardName = m('WHENCARD', 'name of a card that waits for its moment');
    r = must(await postJSON(`${C}/tags`, { name: tagName, color: '#aa00aa', dmOnly: true }), 'tag');
    const tid = JSON.parse(r.text).id;
    if (!tid) throw new Error('no tag id');
    must(await putJSON(`${C}/entities/${ids.heroA}/tags`, { tagIds: [tid] }), 'tag the hero');
    must(await postJSON(`${C}/pages/${ids.hidden}/layers`, { name: layerName, changes: [{ field: 'hp', op: 'add', value: 1 }] }), 'layer');
    r = must(await postJSON(`${C}/tracker-kinds`, { name: kindName, shape: 'count', visibility: 'directors' }), 'tracker kind');
    const kid = JSON.parse(r.text).id;
    if (!kid) throw new Error('no tracker kind id');
    r = must(await postJSON(`${C}/trackers/page/${ids.heroA}`, { kindId: kid, visibility: 'directors' }), 'place tracker');
    const trk = JSON.parse(r.text).id;
    must(await postJSON(`${C}/trackers/page/${ids.heroA}/log`, { trackerId: trk, op: 'add', amount: 3 }), 'log tracker');
    r = must(await postJSON(`${C}/decks`, { name: 'Moment deck ' + RUN, kind: 'event' }), 'moment deck');
    const deck = JSON.parse(r.text).id;
    ids.whenDeck = deck;
    const tests = [
      { test: 'tag', who: ids.heroA, tag: tid, has: true },
      { test: 'layer', who: ids.hidden, name: layerName, on: true },
      { test: 'tracker', who: ids.heroA, kind: kid, op: 'gte', value: 2 },
    ];
    r = must(await postJSON(`${C}/decks/${deck}/cards`, { name: cardName, words: 'when words ' + RUN, copies: 1, when: tests }), 'moment card');
    const card = (JSON.parse(r.text).cards.find((c) => c.name === cardName) || {}).id;
    if (!card) throw new Error('no card id');
    ids.whenCard = card;
    // The first read looks again by itself; poll until the moment is there.
    let moment;
    for (let i = 0; i < 20 && !moment; i++) {
      r = must(await owner.get(`${C}/decks/moments`, { headers: { Accept: 'application/json' } }), 'moments');
      moment = (JSON.parse(r.text).moments || []).find((x) => x.deckId === deck);
      if (!moment) await new Promise((res) => setTimeout(res, 500));
    }
    if (!moment) throw new Error('no moment came although every test holds');
    ids.moment = moment.id;
    if (!moment.reading || !moment.reading.includes(kindName)) throw new Error('the moment carries no reading of the tracker');
    const base = `${C}/decks/workshop`;
    for (const tail of ['', '/cards', '/rules']) extraUrls.push(`${base}/${deck}${tail}`);
    extraUrls.push(`${base}/${deck}/cards?card=${card}`, `${C}/decks/moments`, `${C}/decks/when-options`,
      `${C}/decks/moments/panel`, `${C}/decks/moments/panel?at=${moment.id}`);
    ids.momentPanel = `${C}/decks/moments/panel?at=${moment.id}`;
    // Answering and saying so: only a Director may; nobody else may even learn the route is there.
    const who = ['player', 'other player', 'scribe', 'signedout'];
    for (const tail of ['deal', 'another', 'invite', 'dismiss']) postProbes.push({ path: `${C}/decks/moments/${moment.id}/${tail}`, who });
    postProbes.push({ path: `${C}/decks/${deck}/cards/${card}/say`, who });
    // Starting a deck from another deck or a table is the Director's alone, and a stranger learns nothing.
    postProbes.push({ path: `${C}/decks/from`, who });
  });

  // 14e2. A fight the Director is running, so the players' Turn order has one to
  // filter. Its name, a foe whose page no player may open and a hidden foe
  // are the Director's.
  await step('a running fight with a hidden foe', async () => {
    if (!ids.hidden) throw new Error('no hidden page to hold the fight');
    r = must(await postJSON(`${C}/pages/${ids.hidden}/encounters`, {
      kind: 'fight', name: m('FIGHTNAME', 'name of the running fight'), ready: true, heroes: [ids.heroA].filter(Boolean), stages: [],
      creatures: [
        { id: 'r1', entityId: '', name: m('FIGHTFOE', 'name of a foe with no page a player may open'), count: 2, group: 'A', start: 'seen' },
        { id: 'r2', entityId: '', name: m('FIGHTHIDDENFOE', 'name of a hidden foe in the running fight'), count: 1, group: 'B', start: 'hidden' },
      ],
    }), 'encounter');
    const enc = JSON.parse(r.text); const eid = (enc.data || enc).id;
    must(await postJSON(`${C}/encounter-run`, { encounterId: eid }), 'start the fight');
    r = must(await player.get(`${C}/player-screen/card/fight`), 'the player turn order');
    if (!r.text.includes('data-pls-fight')) throw new Error('the player was sent no turn order to check');
    extraUrls.push(`${C}/encounter-run`, `${C}/player-screen/card/fight`, `${C}/player-screen/card/trackers`);
  });

  // 14f. A cut scene that holds on a moment, shown to the first player. The
  // moment's note is the Director's alone; the scene's name and the player's
  // answer are the first player's and the Director's; the line the Director
  // changes the answer into goes on the hidden page and reaches no player
  // before Continue. The panel, a decision and Continue are asked as every
  // other viewer and must refuse, and nobody else may answer.
  await step('a cut scene that holds on a moment', async () => {
    if (!ids.hidden) throw new Error('needs the hidden page');
    const name = mk('CSNAME'), said = mk('CSANSWER');
    playerOnly[name] = 'name of a cut scene shown to the first player only';
    playerOnly[said] = "the first player's answer at a cut scene's moment";
    const note = m('CSNOTE', "the Director's note on a cut scene's moment");
    const draft = m('CSDRAFT', "the line the Director changed an answer into, before Continue");
    r = must(await owner.post(`${C}/cutscenes`, { body: { name, csrf_token: owner.csrf() } }), 'create scene');
    const sid = (r.url.match(/cutscenes\/([0-9a-f-]{36})/) || [])[1];
    if (!sid) throw new Error('no scene id in ' + r.url);
    must(await owner.post(`${C}/cutscenes/${sid}`, { body: { name, bg_kind: 'black', mo_at: '1', mo_ask: 'What do they whisper? ' + RUN, mo_ways: 'write director', mo_to: '', mo_note: note, end_kind: 'tap', csrf_token: owner.csrf() } }), 'save scene');
    r = must(await owner.get(`${C}/cutscenes/${sid}/show`), 'show sheet');
    const pat = (r.text.match(/value="([0-9a-f-]{36})"[^>]*>\s*<span class="csw-person-name">\s*Pat Player/) || [])[1];
    if (!pat) throw new Error('the first player is not on the Show sheet');
    must(await owner.post(`${C}/cutscenes/${sid}/show`, { body: { to: pat, csrf_token: owner.csrf() } }), 'show');
    r = must(await player.get(`${C}/cutscenes/mine`, { headers: { Accept: 'application/json' } }), 'mine');
    const row = (JSON.parse(r.text).data || []).find((x) => x.name === name);
    if (!row || !row.holding) throw new Error('the showing is not holding for the player');
    const shid = row.showingId;
    must(await player.post(`${C}/cutscenes/showings/${shid}/moments/0/answer`, { body: { way: 'write', text: said, csrf_token: player.csrf() } }), 'answer');
    r = must(await owner.get(`${C}/cutscenes/${sid}/live`, { headers: { 'HX-Request': 'true' } }), 'panel');
    const aid = (r.text.match(/\/answers\/([0-9a-f-]{36})/) || [])[1];
    if (!aid) throw new Error('the panel shows no answer');
    must(await owner.post(`${C}/cutscenes/showings/${shid}/answers/${aid}`, { body: { action: 'change', line: draft, page: ids.hidden, csrf_token: owner.csrf() }, headers: { 'HX-Request': 'true' } }), 'change the answer');
    ids.extra.push(sid, shid);
    extraUrls.push(`${C}/cutscenes/${sid}`, `${C}/cutscenes/${sid}/live`, `${C}/cutscenes/showings/${shid}`, `${C}/cutscenes/mine`);
    const who = ['player', 'other player', 'scribe', 'signedout'];
    postProbes.push({ path: `${C}/cutscenes/showings/${shid}/answers/${aid}`, who });
    postProbes.push({ path: `${C}/cutscenes/showings/${shid}/moments/0/go`, who });
    postProbes.push({ path: `${C}/cutscenes/showings/${shid}/moments/0/answer`, who: ['other player', 'scribe', 'signedout'] });
  });

  // 14b. Director-only things a Scribe, who edits pages, must not read either.
  // 14g. A world turn that waits on the Director: a faction's goal, its planned
  // move, the news drafted with it and what the Director changed on the step.
  // One posted line is the control every viewer may read.
  await step('a waiting world turn', async () => {
    const wants = m('TURNWANTS', 'what a faction wants in the world turn');
    const move = m('TURNMOVE', "a faction's planned move");
    const news = m('TURNNEWS', 'news drafted with a planned move');
    const later = m('TURNLATER', "a faction's move after next");
    const T = `${C}/world-turn`;
    must(await owner.post(`${T}/factions`, { json: { page: ids.open } }), 'faction');
    must(await owner.put(`${T}/factions/${ids.open}`, { json: { wants } }), 'wants');
    must(await owner.post(`${T}/factions/${ids.open}/moves`, { json: { body: move, news } }), 'move');
    must(await owner.post(`${T}/factions/${ids.open}/moves`, { json: { body: later } }), 'second move');
    // A game night marked played brings the turn; the seeded calendar has no
    // months, so Next day can't move it.
    r = await owner.post(`${C}/sessions`, { body: { name: 'Played ' + RUN, scheduled_date: '2026-11-01', csrf_token: owner.csrf() } });
    const night = r.url.match(/sessions\/([0-9a-f-]{36})/)?.[1] || (r.text.match(/sessions\/([0-9a-f-]{36})/) || [])[1];
    must(await putJSON(`${C}/sessions/${night}`, { status: 'completed' }), 'night played');
    r = must(await owner.get(`${C}/dm-screen`, { headers: { 'HX-Request': 'true' } }), 'screen');
    const turn = (r.text.match(/data-wt-turn="(\d+)"/) || [])[1];
    const one = (r.text.match(/data-wt-step="(\d+)"/) || [])[1];
    const mid = (r.text.match(/data-wt-move="(\d+)"/) || [])[1];
    if (!turn || !one || !mid) throw new Error('no turn waits after the played night');
    must(await owner.put(`${T}/steps`, { json: { id: Number(one), keep: true, body: move + ' ' + m('TURNSTEP', 'a step as the Director changed it') } }), 'step');
    const told = mk('TURNTOLD');
    must(await owner.post(`${T}/news`, { json: { body: told } }), 'posted news');
    // A visitor sees the news only where the owner placed it for guests.
    r = must(await owner.get(`${C}/dashboard-layout?role=guest`, { headers: { Accept: 'application/json' } }), 'guest home');
    const home = JSON.parse(r.text) || {};
    const rows = [...(home.rows || []), { id: 'wtrow', columns: [{ id: 'wtcol', width: 12, blocks: [{ id: 'wtnews', type: 'while_away', config: {} }] }] }];
    must(await putJSON(`${C}/dashboard-layout?role=guest`, { rows }), 'place the news for guests');
    controlsExtra.push(told);
    extraUrls.push(`${C}/while-away`, `${T}/pages`, `${T}/pages?q=ZQ${RUN}`);
    const who = ['player', 'other player', 'scribe', 'signedout'];
    for (const tail of ['keep', 'undo', 'drop']) postProbes.push({ path: `${T}/turns/${turn}/${tail}`, who });
    postProbes.push({ path: `${T}/factions`, who }, { path: `${T}/factions/${ids.open}/moves`, who }, { path: `${T}/news`, who });
  });

  // 14h. A hidden mystery with an answer nobody found, one found that only the
  // Director knows, and one players were shown, found on the hidden page. Only
  // the shown line and its heading may be read.
  await step('a hidden mystery', async () => {
    const title = m('MYSTITLE', 'the question of a mystery');
    const answer = m('MYSANSWER', 'an answer the party has not found');
    const hint = m('MYSHINT', 'what gives an answer away on a page');
    const mine = m('MYSPRIVATE', 'an answer found, that only the Director knows');
    const renamed = m('MYSRENAMED', "the Director's own words for an answer players were shown");
    const M = `${C}/mysteries`;
    const made = async (path, json) => JSON.parse(must(await owner.post(M + path, { json }), 'mystery ' + path).text).id;
    const q = await made('', { body: title });
    const a = await made(`/${q}/answers`, { body: answer });
    const b = await made(`/${q}/answers`, { body: mine });
    const c = await made(`/${q}/answers`, { body: renamed });
    const w = await made(`/answers/${a}/ways`, { page: ids.open, hint });
    await made(`/answers/${c}/ways`, { page: ids.hidden });
    must(await owner.post(`${M}/answers/${b}/found`, { json: {} }), 'found privately');
    const told = mk('MYSTOLD');
    must(await owner.post(`${M}/answers/${c}/found`, { json: { page: ids.hidden, show: true, line: told, heading: 'A question of theirs' } }), 'found and shown');
    // The block on the open page's category, and the players' one on guests' home.
    r = must(await owner.get(`${C}/entity-types/${typeId('Location')}/layout`, { headers: { Accept: 'application/json' } }), 'location layout');
    const page = JSON.parse(r.text).layout || {};
    const block = (type) => ({ id: 'my-' + type, columns: [{ id: 'myc-' + type, width: 12, blocks: [{ id: 'myb-' + type, type, config: {} }] }] });
    must(await putJSON(`${C}/entity-types/${typeId('Location')}/layout`, { layout: { ...page, rows: [...(page.rows || []), block('gives_away')] } }), 'place the page block');
    r = must(await owner.get(`${C}/dashboard-layout?role=guest`, { headers: { Accept: 'application/json' } }), 'guest home');
    const home = JSON.parse(r.text) || {};
    must(await putJSON(`${C}/dashboard-layout?role=guest`, { rows: [...(home.rows || []), block('worked_out')] }), 'place the answers for guests');
    controlsExtra.push(told);
    extraUrls.push(`${C}/worked-out`, `${M}/on/${ids.open}`, `${M}/on/${ids.hidden}`, `${M}/answers/${a}/pages`, `${M}/answers/${a}/pages?q=ZQ${RUN}`);
    const who = ['player', 'other player', 'scribe', 'signedout'];
    for (const tail of ['', `/${q}/answers`, `/answers/${a}/ways`, `/answers/${a}/found`, `/answers/${c}/found/undo`]) postProbes.push({ path: M + tail, who });
    r = must(await owner.get(`${M}/on/${ids.open}`), 'page block');
    if (!r.text.includes(hint)) throw new Error('the owner does not see the block either, way ' + w);
  });

  // 14i. The first player's thread on their hero, about an open page and
  // followed on a hidden one; the Director's thread about the hidden page on
  // the same hero, whose page name only the Director may read; and one on a
  // page nobody has claimed, which only the Director may read at all.
  await step("a hero's private story threads", async () => {
    if (!ids.heroA || !ids.hidden || !ids.npc) throw new Error('needs a claimed hero, the hidden page and a character');
    const T = `${C}/hero-threads`;
    const mine = mk('HTMINE'), theirs = mk('HTTHEIRS');
    playerOnly[mine] = "the first player's own story thread";
    playerOnly[theirs] = "a story thread the Director wrote on the first player's hero";
    const nobody = m('HTNOBODY', 'a story thread on a hero nobody has claimed');
    r = must(await owner.get(`${C}/entity-types/${typeId('Character')}/layout`, { headers: { Accept: 'application/json' } }), 'character layout');
    const page = JSON.parse(r.text).layout || {};
    must(await putJSON(`${C}/entity-types/${typeId('Character')}/layout`, { layout: { ...page, rows: [...(page.rows || []), { id: 'ht-r', columns: [{ id: 'ht-c', width: 12, blocks: [{ id: 'ht-b', type: 'story_threads', config: {} }] }] }] } }), 'place the block');
    must(await player.post(`${T}/on/${ids.heroA}`, { json: { body: mine, about: ids.open } }), 'the player writes one');
    must(await owner.post(`${T}/on/${ids.heroA}`, { json: { body: theirs, about: ids.hidden } }), 'the Director writes one');
    must(await owner.post(`${T}/on/${ids.npc}`, { json: { body: nobody } }), 'one on an unclaimed hero');
    r = must(await owner.get(`${T}/on/${ids.heroA}`), 'the Director reads them');
    const tid = (r.text.match(/data-sth-id="(\d+)"/) || [])[1];
    if (!tid || !r.text.includes(mine) || !r.text.includes(theirs)) throw new Error('the Director does not see both threads');
    must(await owner.post(`${T}/${tid}/follows`, { json: { page: ids.hidden } }), 'follow the hidden page');
    extraUrls.push(`${T}/on/${ids.heroA}`, `${T}/on/${ids.npc}`, `${T}/on/${ids.heroA}/pages?q=ZQ${RUN}`);
    const who = ['other player', 'scribe', 'signedout'];
    for (const tail of [`/on/${ids.heroA}`, `/${tid}/came-up`, `/${tid}/follows`]) postProbes.push({ path: T + tail, who });
    for (const tail of [`/${tid}/came-up`, `/${tid}/came-up/undo`, `/${tid}/follows`]) postProbes.push({ path: T + tail, who: ['player'] });
  });

  await step('notice boards of the Director-only category', async () => {
    const adv = typeId('Adventures') || typeId('Adventure');
    if (!adv) throw new Error('no Adventures category on this campaign');
    const name = m('ADVBOARD', 'name of a notice board in the Director-only Adventures category');
    must(await postJSON(`${C}/category-boards/${adv}/boards`, { name, who: 'dm' }), 'board');
    ids.advType = adv;
    extraUrls.push(`${C}/category-boards/${adv}`);
  });

  await step('a rolling table for the Director only', async () => {
    const name = m('DMTABLE', 'name of a rolling table marked Director only');
    const entry = m('DMTABLEENTRY', 'a line on a rolling table marked Director only');
    must(await putJSON(`${C}/roll-tables`, { tables: [{ id: 'dm-table', name, visibility: 'dm_only', entries: [{ name: entry, brief: '', weight: 1 }] }] }), 'roll tables');
  });

  await step('a picture used only on a hidden page', async () => {
    if (!ids.hidden) throw new Error('needs the hidden page');
    const file = m('DMPICTURE', 'file name of a picture used only on a hidden page');
    // Bytes after the image end make this file unique, so the upload isn't
    // merged with the card pictures' identical file and keeps this name.
    const png = Buffer.concat([Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64'), Buffer.from(file)]);
    r = await owner.upload('/media/upload', { campaign_id: cid, usage_type: 'attachment' }, png, file + '.png');
    if (r.status >= 400) throw new Error('picture upload -> ' + r.status + ' ' + r.text.slice(0, 120));
    const pic = JSON.parse(r.text).id;
    if (!pic) throw new Error('no picture id in the answer');
    must(await putJSON(`${C}/entities/${ids.hidden}/image`, { image_path: pic }), 'page picture');
    pictureUrls.push(`/media/${pic}`, `/media/${pic}/thumb/300`);
  });

  // The create form and the own-entries page name a page only to someone who may see it.
  await step('page names asked for by id', async () => {
    if (!ids.hidden) throw new Error('needs the hidden page');
    extraUrls.push(`${C}/entities/new?parent_id=${ids.hidden}`, `${C}/entities/new?sheet=1&parent_id=${ids.hidden}`, `${C}/characters/entries?for=${ids.hidden}`);
  });

  // 15. Make the campaign public so the signed-out walk sees what a stranger can.
  await step('public campaign', async () => {
    must(await owner.put(C, { json: { name: 'Crawl ' + RUN, description: '', is_public: true } }), 'update campaign');
    r = await guest.get(C, { follow: false });
    if (r.status !== 200) throw new Error('a stranger still cannot open it: ' + r.status);
  });

  // 16. One player's private notes must not reach another player.
  await step("a player's private notes", async () => {
    const title = mk('PNOTETITLE'), body = mk('PNOTEBODY');
    playerOnly[title] = "a player's private note title";
    playerOnly[body] = "a player's private note text";
    r = await player.post(`${C}/notes`, { json: { title, content: [{ type: 'text', value: body }] } });
    if (r.status >= 400) throw new Error('player note -> ' + r.status + ' ' + r.text.slice(0, 120));
    const et = mk('PENOTETITLE'), eb = mk('PENOTEBODY');
    playerOnly[et] = "a player's private note on a page (title)";
    playerOnly[eb] = "a player's private note on a page (text)";
    r = await player.post(`${C}/entities/${open}/notes`, { json: { audience: 'private', title: et, body: JSON.parse(doc([t(eb)])), bodyHtml: `<p>${eb}</p>` } });
    if (r.status >= 400) throw new Error('player page note -> ' + r.status + ' ' + r.text.slice(0, 120));
  });

  // A member's table limits reach the Director as one list without names, and
  // no other member: not another player, a Scribe or a guest preview.
  await step("a player's table limits", async () => {
    const own = mk('TLOWN');
    playerOnly[own] = "a player's own table limit";
    must(await player.put(`${C}/table-limits`, { json: { own, level: 'no' } }), 'set limit');
    extraUrls.push(`${C}/table-limits`, `${C}/table-pause`);
    ids.limit = own;
  });

  ids.all = hidden(cid, ids.open, ids.item, ids.hidden, ids.npc, ids.cal, ids.tl, ids.map, ids.hiddenMap, ids.session, ids.shop, ids.shopB, ids.goodVis, ids.goodHid, ids.goodFlip, ids.deck, ids.handDeck, ids.heroA, ids.heroB, ids.handCard, ids.handCopy, ids.whenDeck, ids.whenCard, ids.moment, ...ids.extra);

  return { owner, player, player2, scribe, guest, playerOnly, ids, postProbes, markers, scribeMay, controls: [mk('PUBTEXT'), mk('PUBFIELD'), ...controlsExtra], mayShow, extraUrls, pictureUrls, skipped, C, emails: { ownerEmail, playerEmail, scribeEmail } };
}
