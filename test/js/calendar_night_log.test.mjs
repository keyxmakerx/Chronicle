// calendar_night_log.test.mjs — pins a night's log on the calendar's night
// page: the Recap / Party / Mine tabs and their counts, which tab opens
// first and which is remembered, what each tab shows (stored text escaped,
// the viewer's own lines with who may read them, the add row, the offers),
// and the presses that change a line or a note.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'calendar_view.js'), 'utf8');

// The CI JS suite has no DOM library, so this stands in for the browser's
// DOMParser for the one shape a stored line has: text and mention anchors.
// It decodes entities the way a parser does (named and numeric); the real
// parser is what runs in the browser.
class FakeDOMParser {
  parseFromString(src) {
    const decode = (t) => t
      .replace(/&#x([0-9a-f]+);/gi, (_, n) => String.fromCodePoint(parseInt(n, 16)))
      .replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(+n))
      .replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
    const textNode = (t) => ({ textContent: t });
    const nodes = [];
    const body = String(src).replace(/^<body>|<\/body>$/g, '');
    const re = /<a\b([^>]*)>([\s\S]*?)<\/a>|([^<]+)/g;
    let m;
    while ((m = re.exec(body))) {
      if (m[3] !== undefined) nodes.push(textNode(decode(m[3])));
      else nodes.push(Object.assign(textNode(decode(m[2])), { mention: /data-mention-id/.test(m[1]) }));
    }
    return {
      querySelectorAll: () => nodes.filter((n) => n.mention),
      body: { get textContent() { return nodes.map((n) => n.textContent).join(''); } },
    };
  }
}

// o.respond(url, opts) answers each request: { ok, body }.
function load(o = {}) {
  const defs = {};
  const calls = [];
  const RealDTF = Intl.DateTimeFormat;
  const sandbox = {
    module: { exports: {} },
    console,
    Promise,
    URLSearchParams,
    DOMParser: FakeDOMParser,
    Intl: { DateTimeFormat: function (loc, opts) { return new RealDTF(loc, { timeZone: 'UTC', ...(opts || {}) }); } },
    window: { location: { search: '' } },
    Chronicle: {
      escapeHtml,
      gmTerm: () => 'GM',
      register(name, def) { defs[name] = def; },
      apiFetch(url, opts) {
        calls.push({ url, opts });
        const r = o.respond ? o.respond(url, opts) : { ok: true, body: {} };
        return Promise.resolve({ ok: r.ok !== false, json: () => Promise.resolve(r.body) });
      },
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return { def: defs.calendar_view, calls };
}

const KEY = 's1|2026-10-08';
const line = (id, at, html, audience, mine, who) => ({ kind: 'line', id, authorId: mine ? 'me' : 'p9', authorName: who || '', at, html, audience, mine });
const note = (id, at, title, excerpt, audience, mine, extra) => Object.assign({ kind: 'note', id, authorId: mine ? 'me' : 'p9', authorName: 'Bryn', at, title, excerpt, audience, mine, noteUrl: '/campaigns/c1/journal/' + id }, extra || {});

function page(over) {
  return Object.assign({ recap: '', recapHtml: '', links: [], items: [], offers: [], checkIn: null, canWrite: true, canStart: true, entryId: '' }, over || {});
}

function view(def, p) {
  const v = Object.create(def);
  const redraws = [];
  Object.assign(v, {
    campaignId: 'c1', userId: 'me', role: 1, _gnPages: { [KEY]: p }, _gnChk: {}, _gnTab: {}, _gnLog: {},
    evpEl: { classList: { contains: () => false } },
    _todayIso: () => '2026-10-20',
    _announce() {}, say(m) { v.said = m; },
    _gnRedrawExtra(sid, focus) { redraws.push(focus); },
  });
  v.redraws = redraws;
  return v;
}

// A box standing in for the open night page: no real controls inside.
function box(extra) {
  return Object.assign({ dataset: { gnExtra: 's1', gnDate: '2026-10-08' }, querySelector: () => null, querySelectorAll: () => [] }, extra || {});
}
function btn(dataset, extra) {
  return Object.assign({ dataset, hasAttribute: (a) => ('data-' + a.slice(5)) in {}, disabled: false }, extra || {});
}
const flush = () => new Promise((r) => setTimeout(r, 0));

const MIXED = () => page({
  recapHtml: '<p>They docked.</p>',
  items: [
    line('l1', '2026-10-08T21:12:00Z', 'Sorrel has a <a class="entity-link" data-mention-id="e1" href="/campaigns/c1/entities/e1">page</a> torn', 'party', true),
    line('l2', '2026-10-08T21:31:00Z', 'Ask Vey first', 'me', true),
    note('n1', '2026-10-08T21:40:00Z', '<i>Docks</i> & the ledger', 'Docked after dark…', 'party', true, { added: true }),
    line('l3', '2026-10-08T22:02:00Z', 'Vey limps', 'party', false, '<b>Bryn</b>'),
    note('n2', '2026-10-08T22:10:00Z', 'GM only note', 'x', 'gm', false),
  ],
});

test('three tabs with counts: Recap, Party (all shared) and Mine (all yours)', () => {
  const { def } = load();
  const v = view(def, MIXED());
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<div class="gnl-tabs" role="tablist"/);
  assert.match(html, /role="tab"[^>]*data-gn-tab="recap"[^>]*aria-selected="true"[^>]*tabindex="0">Recap<\/button>/);
  assert.match(html, /data-gn-tab="party"[^>]*aria-selected="false"[^>]*tabindex="-1">Party<small>3<\/small>/, 'two lines and a note are shared');
  assert.match(html, /data-gn-tab="mine"[^>]*aria-selected="false"[^>]*tabindex="-1">Mine<small>3<\/small>/, 'two lines and a note are yours');
  assert.match(html, /role="tabpanel"/);
  assert.match(html, /They docked\./, 'the recap tab is the recap section as it was');
  assert.doesNotMatch(html, /data-gn-item=/, 'nothing else of the log shows on the Recap tab');
});

test('the first tab: Recap when there is one, else Party when it has items, else Mine', () => {
  const { def } = load();
  const open = (over) => view(def, page(over))._gnExtraHTML('s1', '2026-10-08').match(/data-gn-tab="(\w+)"[^>]*aria-selected="true"/)[1];
  const shared = [line('l1', '2026-10-08T21:12:00Z', 'x', 'party', false, 'Bryn')];
  assert.equal(open({ recapHtml: '<p>r</p>', items: shared }), 'recap');
  assert.equal(open({ items: shared }), 'party');
  assert.equal(open({ items: [] }), 'mine');
  assert.equal(open({ items: [line('l2', '2026-10-08T21:12:00Z', 'x', 'me', true)] }), 'mine', 'only a Just me line: nothing shared to read');
  // A night to come has no recap, so there is no Recap tab to open on.
  const future = view(def, page({ items: shared }))._gnExtraHTML('s1', '2026-10-30');
  assert.doesNotMatch(future, /data-gn-tab="recap"/);
});

test('the tab a viewer picks is kept for that night, and only that night', () => {
  const { def } = load();
  const p = MIXED();
  const v = view(def, p);
  v._gnPages['s1|2026-10-15'] = page({ recapHtml: '<p>other</p>' });
  assert.equal(v._gnLogClick(btn({ gnTab: 'mine' }), box(), 's1', '2026-10-08'), true);
  assert.deepEqual(v.redraws, ['[data-gn-tab][aria-selected="true"]'], 'focus stays on the tab');
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /data-gn-tab="mine"[^>]*aria-selected="true"/);
  assert.match(v._gnExtraHTML('s1', '2026-10-15'), /data-gn-tab="recap"[^>]*aria-selected="true"/, 'another night opens as usual');
});

test('arrow keys, Home and End move between the tabs', () => {
  const { def } = load();
  const v = view(def, MIXED());
  const tabs = ['recap', 'party', 'mine'].map((n) => ({ dataset: { gnTab: n } }));
  const press = (from, key) => {
    let prevented = false;
    const t = Object.assign({ dataset: tabs[from].dataset, matches: (s) => s === '[data-gn-tab]' }, { closest: () => b });
    const b = box({ querySelectorAll: () => tabs });
    tabs[from].matches = t.matches;
    t.dataset = tabs[from].dataset;
    // indexOf needs the very element in the list.
    tabs[from] = Object.assign(tabs[from], { closest: () => b, matches: t.matches });
    v._gnLogKey({ key, target: tabs[from], preventDefault() { prevented = true; } });
    return prevented;
  };
  assert.equal(press(0, 'ArrowRight'), true);
  assert.equal(v._gnTab[KEY], 'party');
  press(2, 'ArrowRight');
  assert.equal(v._gnTab[KEY], 'recap', 'wraps round');
  press(0, 'ArrowLeft');
  assert.equal(v._gnTab[KEY], 'mine');
  press(2, 'Home');
  assert.equal(v._gnTab[KEY], 'recap');
  press(0, 'End');
  assert.equal(v._gnTab[KEY], 'mine');
  assert.equal(press(1, 'x'), false, 'other keys are left alone');
});

test('the Party tab: everyone\'s shared items, oldest first, escaped, with who wrote them', () => {
  const { def } = load();
  const v = view(def, MIXED());
  v._gnTab[KEY] = 'party';
  const html = v._gnExtraHTML('s1', '2026-10-08');
  const ids = [...html.matchAll(/data-gn-item="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(ids, ['l1', 'n1', 'l3'], 'no Just me line, no note kept for the GM');
  assert.match(html, /<time datetime="2026-10-08T21:12:00Z">9:12pm<\/time>/);
  assert.match(html, /<span class="gnl-who">You<\/span>/);
  assert.match(html, /<span class="gnl-who">&lt;b&gt;Bryn&lt;\/b&gt;<\/span>/, 'a name is text');
  assert.match(html, /<b><i class="fa-regular fa-file-lines" aria-hidden="true"><\/i>&lt;i&gt;Docks&lt;\/i&gt; &amp; the ledger<\/b>/, 'a note title is text');
  assert.match(html, /<a href="\/campaigns\/c1\/journal\/n1">/);
  assert.match(html, /<span>Docked after dark…<\/span>/);
  assert.match(html, /<a class="entity-link" data-mention-id="e1"/, 'a line\'s own HTML comes sanitised from the server');
  assert.doesNotMatch(html, /data-gn-aud|data-gn-line-in/, 'no controls on the party\'s page');
});

test('an empty Party tab says so', () => {
  const { def } = load();
  const v = view(def, page({ items: [line('l2', '2026-10-08T21:31:00Z', 'x', 'me', true)] }));
  v._gnTab[KEY] = 'party';
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /Nothing has been shared with the party for this night yet\./);
});

test('the Mine tab: own items with who may read each, the add row, the longer note, offers and the rule', () => {
  const { def } = load();
  const p = MIXED();
  p.offers = [{ id: 'o1', title: 'Vey\'s <lighthouse> theory' }, { id: 'o2', title: 'Another' }];
  const v = view(def, p);
  v._gnTab[KEY] = 'mine';
  const html = v._gnExtraHTML('s1', '2026-10-08');
  const ids = [...html.matchAll(/data-gn-item="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(ids, ['l1', 'l2', 'n1'], 'only the viewer\'s');
  assert.match(html, /data-gn-aud="l1" data-gn-to="me"[^>]*><i class="fa-solid fa-users" aria-hidden="true"><\/i> Party<\/button>/, 'the chip is the switch');
  assert.match(html, /data-gn-aud="l2" data-gn-to="party"[^>]*><i class="fa-solid fa-eye-slash" aria-hidden="true"><\/i> Just me<\/button>/);
  assert.match(html, /<span class="gnl-vis"><i class="fa-solid fa-users" aria-hidden="true"><\/i> Party<\/span>/, 'a note\'s sharing is changed in the Journal, so it is not a button');
  assert.match(html, /<button type="button" class="gnl-ib" data-gn-line-edit="l1" aria-label="Edit line" title="Edit line"><i class="fa-solid fa-pen" aria-hidden="true"><\/i><\/button>/);
  assert.match(html, /<button type="button" class="gnl-ib" data-gn-line-del="l1" aria-label="Remove line" title="Remove line"><i class="fa-solid fa-xmark" aria-hidden="true"><\/i><\/button>/);
  assert.match(html, /<button type="button" class="gnl-ib" data-gn-note-remove="n1" aria-label="Remove from night" title="Remove from night">/);
  assert.doesNotMatch(html, />\s*(Edit|Remove)\s*<\/button>|<\/i> (Edit|Remove)</, 'no always-visible words under a line');
  assert.doesNotMatch(html, /data-gn-note-remove="l1"|data-gn-line-edit="n1"/, 'a note has no line controls and a line no note ones');
  assert.match(html, /<input type="text" class="gnl-in" data-gn-line-in maxlength="500"[^>]*placeholder="Add a line…" aria-label="Add a line" value="">/);
  assert.match(html, /<option value="party" selected>Party<\/option><option value="me">Just me<\/option>/, 'the picker starts on Party');
  assert.match(html, /data-gn-entry><i class="fa-regular fa-file-lines"><\/i> Write a longer note<\/button>/);
  assert.equal((html.match(/data-gn-offer=/g) || []).length, 2, 'one line per offer');
  assert.match(html, /You also wrote <b>Vey&#39;s &lt;lighthouse&gt; theory<\/b> that evening\. <button type="button" class="lnk" data-gn-offer="o1"><i class="fa-solid fa-plus" aria-hidden="true"><\/i> Add it to this night<\/button>/);
  assert.match(html, /Lines from the Tonight card land here too\. The recap and the check-in read only what is shared with the party\./);
});

test('with an entry of their own, the longer-note button opens it instead', () => {
  const { def } = load();
  const v = view(def, page({ entryId: 'e/1', canStart: false }));
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<a class="gnl-qw" href="\/campaigns\/c1\/journal\/e%2F1"><i class="fa-regular fa-file-lines"><\/i> Open my longer note<\/a>/);
  assert.doesNotMatch(html, /data-gn-entry/);
});

test('someone who cannot write sees no add row, offers or longer-note button, and a night with nothing of theirs has no Mine tab', () => {
  const { def } = load();
  const v = view(def, page({ canWrite: false, canStart: false, offers: [{ id: 'o', title: 'x' }], items: [line('l1', '2026-10-08T21:12:00Z', 'x', 'party', false, 'Bryn')] }));
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.doesNotMatch(html, /data-gn-tab="mine"|data-gn-line-in|data-gn-offer|data-gn-entry/);
  v._gnTab[KEY] = 'mine';
  assert.doesNotMatch(v._gnExtraHTML('s1', '2026-10-08'), /data-gn-line-in/, 'a stale pick falls back');
});

test('the line being typed survives a redraw, and so does its audience', () => {
  const { def } = load();
  const v = view(def, page());
  v._gnTab[KEY] = 'mine';
  const st = v._gnLogState(KEY);
  st.draft = 'half a "thought"'; st.aud = 'me';
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /value="half a &quot;thought&quot;"/);
  assert.match(html, /<option value="me" selected>Just me<\/option>/);
  assert.match(html, /<i class="fa-solid fa-eye-slash" aria-hidden="true"><\/i><select/);
});

test('adding a line posts it with the picked audience and shows it', async () => {
  const sent = line('new', '2026-10-08T23:00:00Z', 'a line', 'me', true);
  const { def, calls } = load({ respond: () => ({ body: sent }) });
  const p = page({ items: [line('l1', '2026-10-08T21:12:00Z', 'first', 'party', true)] });
  const v = view(def, p);
  v._gnTab[KEY] = 'mine';
  v._gnLogState(KEY).aud = 'me';
  const input = { value: '  a line  ' };
  v._gnAddLine(box({ querySelector: (s) => (s === '[data-gn-line-in]' ? input : null) }), 's1', '2026-10-08');
  await flush();
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/lines');
  assert.equal(calls[0].opts.method, 'POST');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].opts.body)), { date: '2026-10-08', text: 'a line', audience: 'me' });
  assert.deepEqual(p.items.map((x) => x.id), ['l1', 'new'], 'oldest first');
  assert.equal(v._gnLogState(KEY).draft, '');
  assert.deepEqual(v.redraws, ['[data-gn-line-in]'], 'focus returns to the input');
});

test('an empty line is not sent, and a failed one says so and frees the controls', async () => {
  const { def, calls } = load({ respond: () => ({ ok: false, body: {} }) });
  const p = page();
  const v = view(def, p);
  const err = { textContent: '', hidden: true };
  const ctl = [{ disabled: false }, { disabled: false }];
  const b = box({ querySelector: (s) => (s === '[data-gn-line-in]' ? { value: ' ' } : s === '.gperr' ? err : null), querySelectorAll: () => ctl });
  v._gnAddLine(b, 's1', '2026-10-08');
  assert.equal(calls.length, 0);
  b.querySelector = (s) => (s === '[data-gn-line-in]' ? { value: 'real' } : s === '.gperr' ? err : null);
  v._gnAddLine(b, 's1', '2026-10-08');
  assert.deepEqual(ctl.map((c) => c.disabled), [true, true], 'disabled while the request runs');
  await flush();
  assert.deepEqual(ctl.map((c) => c.disabled), [false, false]);
  assert.equal(err.hidden, false);
  assert.match(err.textContent, /didn’t save/);
  assert.equal(p.items.length, 0);
});

test('pressing the chip switches Party and Just me, sending only the audience', async () => {
  const { def, calls } = load({ respond: () => ({ body: line('l1', '2026-10-08T21:12:00Z', 'first', 'me', true) }) });
  const p = page({ items: [line('l1', '2026-10-08T21:12:00Z', 'first', 'party', true)] });
  const v = view(def, p);
  v._gnLogClick(btn({ gnAud: 'l1', gnTo: 'me' }), box(), 's1', '2026-10-08');
  await flush();
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/lines/l1');
  assert.equal(calls[0].opts.method, 'PUT');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].opts.body)), { audience: 'me' });
  assert.equal(p.items[0].audience, 'me');
});

test('editing a line starts from its words, saves only the text, and Escape puts it away', async () => {
  const { def, calls } = load({ respond: () => ({ body: line('l1', '2026-10-08T21:12:00Z', 'new words', 'party', true) }) });
  const p = page({ items: [line('l1', '2026-10-08T21:12:00Z', 'Met <a class="entity-link" data-mention-id="e1" href="/x">Captain Sorrel</a> &amp; &lt;co&gt;', 'party', true)] });
  const v = view(def, p);
  v._gnTab[KEY] = 'mine';
  v._gnLogClick(btn({ gnLineEdit: 'l1' }), box(), 's1', '2026-10-08');
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /data-gn-line-edit-in[^>]*value="Met @Captain Sorrel &amp; &lt;co&gt;"/, 'a mention reads as @Name again');
  assert.match(html, /data-gn-line-save="l1"/);
  assert.doesNotMatch(html, /data-gn-aud="l1"/, 'the row is the editor while it is open');
  v._gnLogClick(btn({ gnLineSave: 'l1' }), box({ querySelector: (s) => (s === '[data-gn-line-edit-in]' ? { value: ' new words ' } : null) }), 's1', '2026-10-08');
  await flush();
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].opts.body)), { text: 'new words' });
  assert.equal(v._gnLogState(KEY).edit, '');
  assert.equal(p.items[0].html, 'new words');
  v._gnLogClick(btn({ gnLineEdit: 'l1' }), box(), 's1', '2026-10-08');
  v._gnLogClick(btn({}, { hasAttribute: (a) => a === 'data-gn-line-cancel' }), box(), 's1', '2026-10-08');
  assert.equal(v._gnLogState(KEY).edit, '');
  assert.equal(calls.length, 1, 'cancelling sends nothing');
});

test('removing a line asks first, and only the second press deletes', async () => {
  const { def, calls } = load();
  const p = page({ items: [line('l1', '2026-10-08T21:12:00Z', 'first', 'party', true), line('l2', '2026-10-08T21:13:00Z', 'second', 'party', true)] });
  const v = view(def, p);
  v._gnTab[KEY] = 'mine';
  v._gnLogClick(btn({ gnLineDel: 'l1' }), box(), 's1', '2026-10-08');
  assert.equal(calls.length, 0);
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /Remove this line\?<\/span><button type="button" class="gnl-qw danger" data-gn-line-del-yes="l1">Remove<\/button><button type="button" class="gnl-qw" data-gn-line-del-no>Keep<\/button>/);
  v._gnLogClick(btn({}, { hasAttribute: (a) => a === 'data-gn-line-del-no' }), box(), 's1', '2026-10-08');
  assert.equal(v._gnLogState(KEY).sure, '');
  assert.equal(p.items.length, 2, 'Keep deletes nothing');
  v._gnLogClick(btn({ gnLineDel: 'l1' }), box(), 's1', '2026-10-08');
  v._gnLogClick(btn({ gnLineDelYes: 'l1' }), box(), 's1', '2026-10-08');
  await flush();
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/lines/l1');
  assert.equal(calls[0].opts.method, 'DELETE');
  assert.deepEqual(p.items.map((x) => x.id), ['l2']);
});

test('adding an offered note, and taking an added one off, post and delete, then re-read the night', async () => {
  const { def, calls } = load({ respond: (url) => ({ body: url.endsWith('/page?date=2026-10-08') ? { night: { items: [], offers: [] } } : {} }) });
  const v = view(def, page({ offers: [{ id: 'o1', title: 'T' }] }));
  v._gnLogClick(btn({ gnOffer: 'o1' }), box(), 's1', '2026-10-08');
  await flush(); await flush();
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/night-notes');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].opts.body)), { date: '2026-10-08', noteId: 'o1' });
  assert.match(calls[1].url, /\/sessions\/s1\/page\?date=2026-10-08$/, 'the counts and offers are re-read');
  v._gnLogClick(btn({ gnNoteRemove: 'n/1' }), box(), 's1', '2026-10-08');
  await flush(); await flush();
  assert.equal(calls[2].url, '/campaigns/c1/sessions/s1/night-notes/n%2F1?date=2026-10-08');
  assert.equal(calls[2].opts.method, 'DELETE');
  assert.match(v.said, /still in your Journal/);
});

test('the check-in names a page from a shared line, and no longer talks of entries only', () => {
  const { def } = load();
  const v = view(def, page({
    canAuthorDmOnly: true,
    checkIn: [{ entityId: 'e1', name: 'Captain Sorrel', fromLine: true, line: 'Sorrel <nods>' }, { entityId: 'e2', name: 'Old Vey', noteId: 'n1', noteTitle: 'At the mill' }],
  }));
  v.canAuthorDmOnly = true;
  let html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /came up in what the party shared for this night\./);
  assert.match(html, /In a line the party shared\. <button type="button" class="lnk" data-gn-chk="line" data-gn-ent="e1"/);
  v._gnChk = { [KEY]: { open: { e1: true } } };
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /<q class="line">Sorrel &lt;nods&gt;<\/q>/);
  v._gnPages[KEY] = page({ checkIn: [] });
  html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /Nobody was named in what the party shared, so there is no one to ask about\./);
});

test('the page read keeps the log, the offers and the viewer\'s entry', async () => {
  const body = { recap: '', recapHtml: '', links: [], night: { items: [line('l1', '2026-10-08T21:12:00Z', 'x', 'party', true)], offers: [{ id: 'o', title: 'T' }], entryId: 'e1', canWrite: true, canStart: false } };
  const { def } = load({ respond: () => ({ body }) });
  const v = view(def, null);
  v._gnPages = {};
  await v._gnLoadPage('s1', '2026-10-08');
  const p = v._gnPages[KEY];
  assert.equal(p.items.length, 1);
  assert.equal(p.offers[0].id, 'o');
  assert.equal(p.entryId, 'e1');
  assert.equal(p.canWrite, true);
  assert.equal(p.canStart, false);
});

test('items run oldest first across kinds, whatever order or stamp format the server sent', async () => {
  const body = { night: { items: [
    line('l2', '2026-10-08T21:12:00Z', 'b', 'party', true),
    line('l1', '2026-10-08T21:12:00Z', 'a', 'party', true),
    note('n1', '2026-10-08T18:05:00Z', 'Early note', 'x', 'party', true),
    line('l3', '2026-10-08T23:12:00+02:00', 'c', 'party', true),
  ] } };
  const { def } = load({ respond: () => ({ body }) });
  const v = view(def, null);
  v._gnPages = {};
  await v._gnLoadPage('s1', '2026-10-08');
  assert.deepEqual(v._gnPages[KEY].items.map((x) => x.id), ['n1', 'l1', 'l2', 'l3'], 'the note at 6:05pm leads; equal stamps fall back to the id');
  v._gnTab[KEY] = 'mine';
  const ids = (h) => [...h.matchAll(/data-gn-item="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(ids(v._gnExtraHTML('s1', '2026-10-08')), ['n1', 'l1', 'l2', 'l3']);
  v._gnTab[KEY] = 'party';
  assert.deepEqual(ids(v._gnExtraHTML('s1', '2026-10-08')), ['n1', 'l1', 'l2', 'l3']);
});

test('a line just added lands among the older notes by time', async () => {
  const { def } = load({ respond: () => ({ body: line('l9', '2026-10-08T20:00:00Z', 'new', 'party', true) }) });
  const p = page({ items: [note('n1', '2026-10-08T18:05:00Z', 'N', 'x', 'party', true), line('l1', '2026-10-08T21:12:00Z', 'x', 'party', true)] });
  const v = view(def, p);
  const input = { value: 'new' };
  await v._gnAddLine(box({ querySelector: (q) => (q === '[data-gn-line-in]' ? input : null), querySelectorAll: () => [] }), 's1', '2026-10-08');
  await flush(); await flush();
  assert.deepEqual(p.items.map((x) => x.id), ['n1', 'l9', 'l1']);
});

test('the check-in source line is plain text under the name, not the Sources chip', () => {
  const { def } = load();
  const v = view(def, page({ canAuthorDmOnly: true, checkIn: [{ entityId: 'e1', name: 'The Drowned Bell', noteId: 'n1', noteTitle: 'Shattered Heroes, Sat 12 Dec', line: 'x' }] }));
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /<span class="gnsrc">In <a href="[^"]+">Shattered Heroes, Sat 12 Dec<\/a>\./);
  assert.doesNotMatch(html, /class="src"/, 'the .src class is the Sources chip: nowrap, boxed, clipped');
});

test('a line with quotes, an ampersand and angle brackets edits as it was typed', () => {
  const { def } = load();
  const v = view(def, page({ items: [line('l1', '2026-10-08T21:12:00Z',
    'He said &#34;hi&#34; &amp; &lt;b&gt; to <a class="entity-link" data-mention-id="e1" href="/x">Old Vey</a>&#39;s', 'party', true)] }));
  v._gnTab[KEY] = 'mine';
  v._gnLogClick(btn({ gnLineEdit: 'l1' }), box(), 's1', '2026-10-08');
  const html = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(html, /value="He said &quot;hi&quot; &amp; &lt;b&gt; to @Old Vey&#39;s"/);
  assert.doesNotMatch(html, /&amp;#34;|&amp;quot;/, 'no entity shows in the box');
});

test('a repeating night saves the recap of the date shown, and edits only that date', async () => {
  const { def, calls } = load();
  const v = Object.assign(Object.create(def), { campaignId: 'c1', role: 2, say() {}, _gnLoadPage: () => Promise.resolve(), _gnRedrawExtra() {}, _gnPages: {} });
  const p = page({ recap: 'Two', recapHtml: '<p>Two</p>' });
  v._gnRecapFor = 's1|2026-10-08';
  assert.match(v._gnRecapHTML('s1', '2026-10-08', p, true, 'c1'), /data-gn-recap-input/);
  assert.doesNotMatch(v._gnRecapHTML('s1', '2026-10-15', p, true, 'c1'), /data-gn-recap-input/);

  const box = {
    dataset: { gnExtra: 's1', gnDate: '2026-10-08' },
    querySelector: () => ({ value: 'What happened' }),
    querySelectorAll: () => [],
  };
  const button = { dataset: { gnRecap: 'save' }, hasAttribute: () => false };
  v._gnLogClick = () => false;
  v._gnExtraClick({ target: { closest: (sel) => (sel === '[data-gn-extra]' ? box : button) } });
  await Promise.resolve();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, '/campaigns/c1/sessions/s1/recap?date=2026-10-08');
});

test('a line for the GM is said in words, never switched, and never counted as shared', () => {
  const { def } = load();
  const p = page({
    items: [
      Object.assign(line('g1', '2026-10-08T21:00:00Z', 'my worry', 'gm', true), { characterName: 'Orrin Vale' }),
      Object.assign(line('g2', '2026-10-08T21:05:00Z', 'their worry', 'gm', false, 'Devin'), { characterName: '<b>Vey</b>' }),
    ],
  });
  const v = view(def, p);
  const party = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(party, /data-gn-tab="party"[^>]*aria-selected="true"[^>]*>Party<small>0<\/small>/, 'opened, and not counted');
  assert.match(party, /their worry/);
  assert.match(party, /Devin<small> · &lt;b&gt;Vey&lt;\/b&gt;<\/small><small> · GM only<\/small>/);
  assert.doesNotMatch(party, /my worry/);

  v._gnTab[KEY] = 'mine';
  const mine = v._gnExtraHTML('s1', '2026-10-08');
  assert.match(mine, /You and GM/);
  assert.doesNotMatch(mine, /data-gn-aud=/, 'one press must not widen it');
  v.canAuthorDmOnly = true;
  assert.match(v._gnExtraHTML('s1', '2026-10-08'), /GM only/);
});
