// journal_tonight.test.mjs — pins the Journal's "Tonight" line: it appears
// only when the server names a night the viewer has no entry for, reads as
// the night's name and time, and its one word asks the notes route (the one
// the notebook frame also reaches) to make the entry, then opens it.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';
import { escapeHtml } from './_escape.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'journal.js'), 'utf8');

// The widget's start() stops at once when the list script is missing, which
// leaves a Journal with no DOM: enough to drive the Tonight methods.
function mount(reply) {
  const defs = {};
  const calls = [];
  const sandbox = {
    console: { error() {}, log() {}, warn() {} },
    Promise, URLSearchParams, setTimeout, clearTimeout,
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    window: { addEventListener() {}, removeEventListener() {}, dispatchEvent() {}, location: { search: '', pathname: '/' }, localStorage: { getItem: () => null, setItem() {} } },
    document: { addEventListener() {}, removeEventListener() {} },
    CustomEvent: function () {},
    Chronicle: {
      escapeHtml, escapeAttr: escapeHtml,
      register(name, def) { defs[name] = def; },
      apiFetch(url, opts) {
        calls.push({ url, opts });
        return Promise.resolve({ ok: true, json: () => Promise.resolve(reply(url)) });
      },
    },
  };
  sandbox.window.Chronicle = sandbox.Chronicle;
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const el = { querySelector: () => null, querySelectorAll: () => [] };
  defs.journal.init(el, { campaignId: 'c1', userId: 'u1' });
  const j = el._journal;
  j.dom = { tonight: { hidden: true, innerHTML: '' } };
  return { j, calls };
}

test('a night with no entry reads as a line with one word', () => {
  const { j } = mount(() => ({}));
  j.tonight = { sessionId: 's1', date: '2026-10-10', name: 'Shattered Heroes', time: '19:00' };
  j.renderTonight();
  const box = j.dom.tonight;
  assert.equal(box.hidden, false);
  assert.match(box.innerHTML, /<span class="nl-tonight-k">Tonight<\/span>/);
  assert.match(box.innerHTML, />Shattered Heroes, 7pm<\/span>/);
  assert.match(box.innerHTML, /<button type="button" class="nl-tonight-go" data-tonight-go>Write my entry<\/button>/);
});

test('the time reads as the table says it, and a night with none shows only its name', () => {
  const { j } = mount(() => ({}));
  for (const [time, want] of [['19:30', 'Game night, 7:30pm'], ['00:00', 'Game night, 12am'], ['12:15', 'Game night, 12:15pm'], ['', 'Game night']]) {
    j.tonight = { sessionId: 's1', date: '2026-10-10', name: 'Game night', time };
    j.renderTonight();
    assert.ok(j.dom.tonight.innerHTML.includes('>' + want + '</span>'), time + ' reads ' + want + ': ' + j.dom.tonight.innerHTML);
  }
});

test('a name from the table is escaped', () => {
  const { j } = mount(() => ({}));
  j.tonight = { sessionId: 's1', date: '2026-10-10', name: '<img src=x onerror=alert(1)>', time: '' };
  j.renderTonight();
  assert.doesNotMatch(j.dom.tonight.innerHTML, /<img/);
});

test('with no night to offer the line is hidden and empty', () => {
  const { j } = mount(() => ({}));
  j.tonight = { sessionId: 's1', date: '2026-10-10', name: 'Game night', time: '19:00' };
  j.renderTonight();
  j.tonight = null;
  j.renderTonight();
  assert.equal(j.dom.tonight.hidden, true);
  assert.equal(j.dom.tonight.innerHTML, '');
});

test('the index names a night only when the server does', async () => {
  const night = { sessionId: 's1', date: '2026-10-10', name: 'Game night' };
  const { j } = mount(() => ({ notes: [], tonight: night }));
  j.setIndex = () => {};
  await j.loadIndex();
  assert.deepEqual(JSON.parse(JSON.stringify(j.tonight)), night);
  const { j: j2 } = mount(() => ({ notes: [] }));
  j2.setIndex = () => {};
  j2.tonight = night;
  await j2.loadIndex();
  assert.equal(j2.tonight, null, 'once an entry exists the server stops naming the night');
});

test('the word asks the notes route for the entry, then opens it', async () => {
  const { j, calls } = mount((url) => (url.endsWith('/night-entry') ? { noteId: 'note-1' } : { notes: [] }));
  j.setIndex = () => {};
  j.renderList = () => {};
  const opened = [];
  j.open = (id) => { opened.push(id); return Promise.resolve(true); };
  j.tonight = { sessionId: 's1', date: '2026-10-10', name: 'Game night', time: '19:00' };
  const btn = { disabled: false };
  j.startTonightEntry(btn);
  assert.equal(btn.disabled, true, 'a second press while it works does nothing');
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(calls[0].url, '/campaigns/c1/notes/night-entry', 'the notes route, which the notebook frame also reaches');
  assert.equal(calls[0].opts.method, 'POST');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].opts.body)), { sessionId: 's1', date: '2026-10-10' });
  assert.deepEqual(opened, ['note-1']);
  assert.equal(j.tonight, null, 'the line is gone once the entry exists');
});

test('a failed start says so and can be pressed again', async () => {
  const { j } = mount(() => ({}));
  const said = [];
  j.toast = (m) => said.push(m);
  j.tonight = { sessionId: 's1', date: '2026-10-10', name: 'Game night' };
  const btn = { disabled: false };
  j.startTonightEntry(btn);
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(btn.disabled, false);
  assert.match(said[0], /couldn’t be started/);
});
