// table_nightlog.test.mjs — pins the table log on the Tonight card
// (internal/plugins/rolls/static/js/table_nightlog.js): what it draws (the
// time in the viewer's zone, the sanitised line html, who wrote it, who may
// read it), that everything but the server's line html is escaped, which rows
// carry edit and remove (the member's own only), that a card with no night,
// or a night the member cannot write on, draws nothing, and the presses and
// keys that add, change and remove a line.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'internal', 'plugins', 'rolls', 'static', 'js', 'table_nightlog.js'), 'utf8');

// The CI JS suite has no DOM library: this stands in for DOMParser for the one
// shape a stored line has, text and mention anchors.
class FakeDOMParser {
  parseFromString(s) {
    const decode = (t) => t.replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(+n))
      .replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
    const nodes = [];
    const re = /<a\b([^>]*)>([\s\S]*?)<\/a>|([^<]+)/g;
    let m;
    const body = String(s).replace(/^<body>|<\/body>$/g, '');
    while ((m = re.exec(body))) {
      if (m[3] !== undefined) nodes.push({ textContent: decode(m[3]) });
      else nodes.push({ textContent: decode(m[2]), mention: /data-mention-id/.test(m[1]) });
    }
    return {
      querySelectorAll: () => nodes.filter((n) => n.mention),
      body: { get textContent() { return nodes.map((n) => n.textContent).join(''); } },
    };
  }
}

// answers: an array of { ok, status, body } handed out in order, or a function.
function load(answers) {
  const calls = [];
  const changes = [];
  const RealDTF = Intl.DateTimeFormat;
  const sandbox = {
    console, Promise, JSON, Date, Array, String, isNaN,
    Intl: { DateTimeFormat: function (loc, opts) { return new RealDTF(loc, { timeZone: 'UTC', ...(opts || {}) }); } },
    document: { querySelectorAll: () => [], querySelector: () => null },
    DOMParser: FakeDOMParser,
    Chronicle: {
      escapeHtml,
      gmTerm: () => 'GM',
      apiFetch(url, opts) {
        calls.push({ url, opts });
        const a = typeof answers === 'function' ? answers(url, opts) : answers.shift();
        if (a instanceof Error) return Promise.reject(a);
        if (a && typeof a.then === 'function') return a.then((x) => ({ ok: true, status: 200, json: () => Promise.resolve(x.body) }));
        return Promise.resolve({ ok: a.ok !== false, status: a.status || (a.ok === false ? 500 : 200), json: () => Promise.resolve(a.body) });
      },
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const lib = sandbox.Chronicle.tableNightLog;
  const log = new lib.Log({ campaignId: 'c 1', onChange: () => changes.push(1) });
  return { lib, log, calls, changes };
}

const settle = () => new Promise((r) => setImmediate(r));
const NIGHT = { sessionId: 's1', date: '2026-10-10', name: 'Shattered Heroes', time: '19:00', canWrite: true };
const line = (id, at, html, audience, mine, who) => ({ kind: 'line', id, authorId: mine ? 'me' : 'p9', authorName: who || '', at, html, audience, mine });
const tonight = (items, over) => ({ ok: true, body: { ...NIGHT, items, ...(over || {}) } });

test('draws each line: time, words, writer and who may read it, oldest first', async () => {
  const { log, calls } = load([tonight([
    line('l2', '2026-10-10T21:20:00Z', 'He limps', 'party', false, 'Tobin Hale'),
    line('l1', '2026-10-10T21:12:00Z', '<a href="/campaigns/c1/entities/e1" data-mention-id="e1">Captain Sorrel</a> has a page', 'party', true),
    line('l3', '2026-10-10T21:31:00Z', 'Ask Vey', 'me', true),
  ])]);
  await log.load();
  assert.equal(calls[0].url, '/campaigns/c%201/sessions/tonight/lines');
  const h = log.html();
  assert.ok(log.active());
  assert.ok(h.indexOf('9:12pm') < h.indexOf('9:20pm') && h.indexOf('9:20pm') < h.indexOf('9:31pm'), 'oldest first');
  assert.match(h, /Table log/);
  assert.match(h, /<a href="\/campaigns\/c1\/entities\/e1" data-mention-id="e1">Captain Sorrel<\/a>/, 'the sanitised html is kept');
  assert.match(h, /Tobin Hale/);
  assert.match(h, /fa-users[^<]*<\/i> Party/);
  assert.match(h, /fa-eye-slash[^<]*<\/i> Just me/);
  assert.match(h, /Lines go to tonight’s game night\. Party lines feed the recap; Just me lines stay yours\./);
  assert.match(h, /placeholder="Add a line…"/);
  assert.match(h, /<option value="party" selected>Party<\/option>/);
});

test('only the member’s own lines carry edit and remove, and they are named You', async () => {
  const { log } = load([tonight([line('a', '2026-10-10T21:00:00Z', 'mine', 'party', true), line('b', '2026-10-10T21:01:00Z', 'theirs', 'party', false, 'Bryn')])]);
  await log.load();
  const rows = log.html().split('<li ').slice(1);
  assert.match(rows[0], /You/);
  assert.match(rows[0], /data-nl-act="edit"/);
  assert.match(rows[0], /data-nl-act="del"/);
  assert.doesNotMatch(rows[1], /data-nl-act/);
  assert.match(rows[1], /Bryn/);
});

test('a writer with no name reads as A member, and names are escaped', async () => {
  const { log } = load([tonight([line('a', '2026-10-10T21:00:00Z', 'x', 'party', false, '<img src=x onerror=alert(1)>'), line('b', '2026-10-10T21:01:00Z', 'y', 'party', false, '')])]);
  await log.load();
  const h = log.html();
  assert.doesNotMatch(h, /<img/);
  assert.match(h, /&lt;img src=x onerror=alert\(1\)&gt;/);
  assert.match(h, /A member/);
});

test('what the member typed is escaped in the field, even after a redraw', async () => {
  const { log } = load([tonight([])]);
  await log.load();
  log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: '"><script>alert(1)</script>' });
  const h = log.html();
  assert.doesNotMatch(h, /<script\b/i);
  assert.match(h, /value="&quot;&gt;&lt;script&gt;/);
});

test('no night tonight draws nothing and is not an error', async () => {
  const { log, changes } = load([{ ok: true, body: { sessionId: '', date: '', name: '', canWrite: false, items: [] } }]);
  await log.load();
  assert.equal(log.active(), false);
  assert.equal(log.html(), '');
  assert.equal(log.err, '');
  assert.equal(changes.length, 1);
});

test('a night the member cannot write on draws nothing', async () => {
  const { log } = load([tonight([line('a', '2026-10-10T21:00:00Z', 'x', 'party', false, 'B')], { canWrite: false })]);
  await log.load();
  assert.equal(log.html(), '');
});

test('a failed first read leaves the card as it was; a failed refresh keeps the log and says so', async () => {
  const first = load([{ ok: false, status: 404, body: {} }]);
  await first.log.load();
  assert.equal(first.log.html(), '');
  assert.equal(first.changes.length, 0, 'nothing to redraw');

  const next = load([tonight([line('a', '2026-10-10T21:00:00Z', 'kept', 'party', true)]), new Error('offline')]);
  await next.log.load();
  await next.log.load();
  const h = next.log.html();
  assert.match(h, /kept/);
  assert.match(h, /could not be refreshed/);
  assert.doesNotMatch(h, /class="tt-nl-err" role="alert" hidden/);
});

test('an empty log says so and still offers the add row', async () => {
  const { log } = load([tonight([])]);
  await log.load();
  const h = log.html();
  assert.match(h, /No lines yet tonight/);
  assert.match(h, /data-nl-in/);
});

test('a read that finds nothing new does not redraw the card', async () => {
  const body = tonight([line('a', '2026-10-10T21:00:00Z', 'x', 'party', true)]);
  const { log, changes } = load([body, body]);
  await log.load();
  await log.load();
  assert.equal(changes.length, 1);
});

test('adding a line posts the night, text and audience, clears the draft and reads again', async () => {
  const added = line('n1', '2026-10-10T21:40:00Z', 'new', 'me', true);
  const { log, calls } = load([tonight([]), { ok: true, status: 201, body: added }, tonight([added])]);
  await log.load();
  log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: '  new  ' });
  log.input({ matches: (s) => s === '[data-nl-aud]', closest: () => ({}), value: 'me', parentNode: null });
  log.add();
  assert.equal(log.busy, true, 'controls are held while the request runs');
  await settle();
  assert.equal(calls[1].url, '/campaigns/c%201/sessions/s1/lines');
  assert.equal(calls[1].opts.method, 'POST');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[1].opts.body)), { date: '2026-10-10', text: 'new', audience: 'me' });
  assert.equal(log.draft, '');
  assert.equal(log.busy, false);
  assert.equal(log.aud, 'me', 'the picker keeps its choice');
  assert.equal(calls[2].url, '/campaigns/c%201/sessions/tonight/lines', 'the log is read again after the write');
  assert.equal(log.items.length, 1);
});

test('a line that will not save keeps the draft and says why inline', async () => {
  const { log } = load([tonight([]), { ok: false, status: 400, body: { message: 'a cancelled game night has no log' } }]);
  await log.load();
  log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: 'hello' });
  log.add();
  await settle();
  assert.equal(log.draft, 'hello');
  assert.equal(log.busy, false);
  assert.match(log.html(), /a cancelled game night has no log/);

  const down = load([tonight([]), new Error('Failed to fetch')]);
  await down.log.load();
  down.log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: 'hello' });
  down.log.add();
  await settle();
  assert.match(down.log.err, /Check your connection/);
});

test('a blank line is not sent', async () => {
  const { log, calls } = load([tonight([])]);
  await log.load();
  log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: '   ' });
  log.add();
  assert.equal(calls.length, 1);
});

const btn = (act, id) => ({ getAttribute: (n) => (n === 'data-nl-act' ? act : n === 'data-nl-id' ? id : null), closest: () => ({}) });

test('edit starts from the typed words, saves only the text, and Escape puts it away', async () => {
  const mine = line('l1', '2026-10-10T21:12:00Z', '<a href="/x" data-mention-id="e1">Sorrel</a> waves', 'party', true);
  const saved = { ...mine, html: 'changed' };
  const { log, calls } = load([tonight([mine]), { ok: true, body: saved }, tonight([saved])]);
  await log.load();
  assert.equal(log.click(btn('edit', 'l1')), true);
  assert.equal(log.editText, '@Sorrel waves');
  assert.match(log.html(), /data-nl-edit-in/);

  const esc = { key: 'Escape', target: { matches: (s) => s === '[data-nl-edit-in]', closest: () => ({}) }, preventDefault() {}, stopPropagation() {} };
  assert.equal(log.key(esc), true);
  assert.equal(log.edit, '');

  log.click(btn('edit', 'l1'));
  log.input({ matches: (s) => s === '[data-nl-edit-in]', closest: () => ({}), value: 'changed' });
  log.click(btn('save', 'l1'));
  await settle();
  assert.equal(calls[1].opts.method, 'PUT');
  assert.equal(calls[1].url, '/campaigns/c%201/sessions/s1/lines/l1');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[1].opts.body)), { text: 'changed' }, 'a partial update: the text alone');
  assert.equal(log.edit, '');
  assert.match(log.html(), /changed/);
});

test('removing asks first, Keep backs out, and Remove deletes the line', async () => {
  const mine = line('l1', '2026-10-10T21:12:00Z', 'gone soon', 'party', true);
  const { log, calls } = load([tonight([mine]), { ok: true, status: 204 }, tonight([])]);
  await log.load();
  log.click(btn('del', 'l1'));
  assert.match(log.html(), /Remove this line\?/);
  log.click(btn('delno', ''));
  assert.doesNotMatch(log.html(), /Remove this line\?/);
  log.click(btn('del', 'l1'));
  log.click(btn('delyes', 'l1'));
  await settle();
  assert.equal(calls[1].opts.method, 'DELETE');
  assert.equal(calls[1].url, '/campaigns/c%201/sessions/s1/lines/l1');
  assert.equal(log.items.length, 0);
  assert.match(log.html(), /No lines yet tonight/);
});

test('a failed removal keeps the line and says so', async () => {
  const mine = line('l1', '2026-10-10T21:12:00Z', 'stays', 'party', true);
  const { log } = load([tonight([mine]), { ok: false, status: 500, body: {} }]);
  await log.load();
  log.click(btn('del', 'l1'));
  log.click(btn('delyes', 'l1'));
  await settle();
  assert.equal(log.items.length, 1);
  assert.match(log.html(), /couldn’t be removed/);
});

test('Enter adds, but not while an input method is composing', async () => {
  const { log, calls } = load([tonight([]), { ok: true, status: 201, body: line('n', '2026-10-10T21:40:00Z', 'x', 'party', true) }, tonight([])]);
  await log.load();
  log.input({ matches: (s) => s === '[data-nl-in]', closest: () => ({}), value: 'x' });
  const field = { matches: (s) => s === '[data-nl-in]', closest: () => ({}) };
  assert.equal(log.key({ key: 'Enter', isComposing: true, target: field, preventDefault() {} }), false);
  assert.equal(calls.length, 1);
  assert.equal(log.key({ key: 'Enter', target: field, preventDefault() {} }), true);
  assert.equal(calls[1].opts.method, 'POST');
  await settle();
});

test('a key or press outside the log is not the log’s', async () => {
  const { log } = load([tonight([])]);
  await log.load();
  assert.equal(log.key({ key: 'Enter', target: { matches: () => true, closest: () => null } }), false);
  assert.equal(log.click({ getAttribute: () => null, closest: () => null }), false);
});

test('a slow answer to an older read never undoes a newer one', async () => {
  let release;
  const slow = new Promise((r) => { release = r; });
  let n = 0;
  const { log } = load(() => (++n === 1
    ? slow.then(() => tonight([line('old', '2026-10-10T21:00:00Z', 'old', 'party', true)]))
    : tonight([line('new', '2026-10-10T21:05:00Z', 'new', 'party', true)])));
  const first = log.load();
  await log.load();
  release();
  await first;
  assert.deepEqual(log.items.map((x) => x.id), ['new']);
});

test('a line for the GM never reads as Party', async () => {
  const { log } = load([tonight([line('g', '2026-10-10T21:00:00Z', 'worry', 'gm', false, 'Devin')])]);

  await log.load();
  const h = log.html();
  assert.match(h, /fa-user-shield[^<]*<\/i> For GM/);
  assert.doesNotMatch(h, /<\/i> Party<\/span>/);
});
