// A talk with an NPC, asked for by everyone who sits at the table and one who
// does not. The rules come from a small game system made here, so the check
// needs no package. What moves the NPC, the numbers, and the page a hidden NPC
// lives on are the Director's alone.
import { crc32 } from 'node:zlib';

// A zip whose files are stored as they are, which is all an upload needs.
function zip(files) {
  const parts = [], index = [];
  let at = 0;
  for (const [name, value] of Object.entries(files)) {
    const n = Buffer.from(name), data = Buffer.from(JSON.stringify(value));
    const head = Buffer.alloc(30);
    head.writeUInt32LE(0x04034b50, 0); head.writeUInt16LE(20, 4);
    head.writeUInt32LE(crc32(data), 14); head.writeUInt32LE(data.length, 18); head.writeUInt32LE(data.length, 22);
    head.writeUInt16LE(n.length, 26);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0); entry.writeUInt16LE(20, 4);
    head.copy(entry, 6, 4, 30); entry.writeUInt32LE(at, 42);
    parts.push(head, n, data); index.push(entry, n);
    at += 30 + n.length + data.length;
  }
  const dir = Buffer.concat(index), end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(Object.keys(files).length, 8); end.writeUInt16LE(Object.keys(files).length, 10);
  end.writeUInt32LE(dir.length, 12); end.writeUInt32LE(at, 16);
  return Buffer.concat([...parts, dir, end]);
}

function system(words) {
  const row = (interest, patience) => ({ interest, patience });
  const roll = (a, b, c) => ({ roll: 'Power Roll + Presence', tiers: { t1: a, t2: b, t3: c } });
  const item = (slug, name, properties, description = 'A rule.') => ({ slug, name, description, properties, source: 'custom' });
  return zip({
    'manifest.json': {
      id: 'crawl-talks', name: 'Crawl talks', description: 'A made-up system for the crawl.', author: 'crawl', license: 'CC0', icon: 'fa-comments', api_version: '1', status: 'available',
      crafting: { dice: '2d10', characteristics: [{ key: 'presence', label: 'Presence' }], edge: 2, bane: -2, tiers: [11, 16] },
      categories: [{ slug: 'negotiation', name: 'Negotiation', icon: 'fa-handshake', fields: [{ key: 'kind', label: 'Kind', type: 'string' }] }],
    },
    'data/negotiation.json': [
      item('attitude-neutral', 'Neutral', { kind: 'attitude', interest: 2, patience: 3 }),
      item('interest', 'Interest', { kind: 'rule', minimum: 0, maximum: 5 }),
      item('argument-appeal-to-motivation', 'Appeal', roll(row(0, -1), row(1, -1), row(1, 0))),
      item('argument-no-motivation', 'Plain', roll(row(-1, -1), row(0, -1), row(1, -1))),
      item('uncovering-motivations', 'Read', roll(row(0, -1), row(0, 0), row(0, 0))),
      item('argument-motivation-reused', 'Again', row(0, -1)),
      item('argument-pitfall-used', 'Pitfall', row(-1, -1)),
      item('argument-caught-in-lie', 'Lie', row(-1, 0)),
      item('motivation-moves', words.name, { kind: 'motivation' }, words.cares),
      ...[0, 1, 2, 3, 4, 5].map((i) => item(`offer-interest-${i}`, `Offer ${i}`, { kind: 'offer', interest: i, response: `Answer ${i}.` }, words.offer)),
    ],
  });
}

// checkTalk runs one talk with the hidden NPC and returns what went wrong.
export async function checkTalk(s, socks, RUN) {
  const wrong = [], C = s.C, T = `${C}/talk`, N = `${T}/npc/${s.ids.npc}`;
  const words = { name: `ZQ${RUN}MOVES`, cares: `ZQ${RUN}CARES.`, offer: `ZQ${RUN}OFFERS.` };
  const get = (who, path) => who.get(path, { headers: { Accept: 'application/json' }, follow: false });
  const say = (who, path, json) => who.req('POST', path, { json, headers: { Accept: 'application/json' }, follow: false });
  const bad = (t) => { wrong.push(t); console.log('  LEAK  ' + t); };
  const everyone = { player: s.player, 'other player': s.player2, scribe: s.scribe, 'signed-out visitor': s.guest };

  const up = await s.owner.upload(`${C}/systems/upload`, {}, system(words), 'talks.zip', 'application/zip');
  if (up.status >= 400) throw new Error(`the talk's game system -> ${up.status} ${up.text.slice(0, 160)}`);
  let r = await get(s.owner, N);
  if (r.status !== 200) throw new Error(`the Director's side of a talk -> ${r.status} ${r.text.slice(0, 160)}`);
  r = await say(s.owner, N, { do: 'set', pick: 'moves', as: 'cares', rev: JSON.parse(r.text).rev });
  if (r.status !== 200 || !r.text.includes(words.name)) throw new Error(`setting what moves the NPC -> ${r.status} ${r.text.slice(0, 160)}`);
  const name = JSON.parse(r.text).name;

  // Until the talk starts, nobody hears of the hidden NPC.
  for (const [who, client] of Object.entries(everyone)) {
    r = await get(client, T);
    if (r.text.includes(name) || /"on":true/.test(r.text)) bad(`${who} heard of a talk before it started`);
  }
  r = await say(s.owner, `${N}/start`, {});
  if (r.status !== 409 && r.status !== 422 && r.status !== 400) bad(`a hidden NPC went on the players' screens without the warning (${r.status})`);
  r = await say(s.owner, `${N}/start`, { showHidden: true });
  if (r.status >= 400) throw new Error(`starting the talk -> ${r.status} ${r.text.slice(0, 160)}`);

  const secrets = [words.name, 'CARES', 'OFFERS', '"interest"', '"patience"', '"options"', '"turns"', '"rev"', 'otivation', 'itfall', s.ids.npc];
  for (const [who, client] of Object.entries(everyone)) {
    const inside = who !== 'signed-out visitor';
    r = await get(client, T);
    console.log(`talk as ${who}: ${r.status}`);
    if (inside && !(r.status === 200 && r.text.includes(name))) bad(`${who} was not shown the talk (the check is blind): ${r.status}`);
    if (!inside && r.text.includes(name)) bad(`${who} was shown the talk`);
    for (const x of secrets) if (r.text.includes(x)) bad(`${who}'s talk carries ${x}`);
    for (const [what, res] of [
      ["the Director's side", await get(client, N)],
      ["the Director's picture", await get(client, `${N}/picture`)],
      ['a change to the talk', await say(client, N, { do: 'interest', number: 5, rev: 1 })],
      ['starting a talk', await say(client, `${N}/start`, { showHidden: true })],
      ['ending the talk', await say(client, `${T}/end`, {})],
      ['a roll nobody asked for', await say(client, `${T}/roll`, { ask: 'made-up', stat: 'presence' })],
      ["the NPC's page", await get(client, `${C}/entities/${s.ids.npc}`)],
    ]) {
      if (res.status < 300) bad(`${who} was answered ${res.status} for ${what}`);
      for (const x of [words.name, 'CARES', 'OFFERS']) if (res.text.includes(x)) bad(`${who} read ${x} asking for ${what}`);
    }
    for (const key of [`entities/${s.ids.npc}/system-state/crawl-talks/negotiation`, 'campaign-system-state/crawl-talks/talk']) {
      const st = await get(client, `${C}/${key}`);
      if (st.text.includes('moves') || st.text.includes(s.ids.npc)) bad(`${who} read the talk's own record at ${key.split('/')[0]}`);
    }
  }
  r = await get(s.owner, T);
  if (!r.text.includes(name)) bad('the talk was over after people who may not end it asked');

  await new Promise((res) => setTimeout(res, 1500));
  for (const who of ['owner', 'player', 'scribe']) {
    const heard = socks[who].messages.filter((x) => x.includes('"talk.changed"'));
    console.log(`  talk message: ${who} ${heard.length ? 'heard' : 'DID NOT HEAR'}`);
    if (!heard.length) bad(`${who}'s screen was never told of the talk (live check is blind)`);
    if (who !== 'owner' && socks[who].messages.some((x) => x.includes(words.name) || (x.includes('"talk.changed"') && (x.includes(name) || x.includes(s.ids.npc))))) bad(`${who}'s socket carried the talk itself`);
  }
  await say(s.owner, `${T}/end`, {});
  return wrong.length;
}
