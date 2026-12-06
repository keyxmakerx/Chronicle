// notice_boards_browser.test.mjs — the Notice boards block in a real Chromium.
//
// Runs quest_board_kit.js and notice_boards.js against a stand-in API: every
// kind of item keeps its id (the fold-out, drag and reveal all find the item
// by it), the DM is told what players can't see and can reveal a hidden page,
// and a category page shows its own boards then each place's.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (f) => readFileSync(join(root, f), 'utf8');
const KIT = read('internal/plugins/quests/static/js/quest_board_kit.js');
const BOARDS = read('internal/plugins/quests/static/js/notice_boards.js');
const CSS = read('static/css/quest_board.css');

// A stand-in Chronicle: register mounts on demand, apiFetch answers from
// window.ROUTES and records every write in window.CALLS.
const STUB = `
window.WebSocket = undefined; window.CALLS = [];
window.Chronicle = {
  escapeHtml: function (s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]; }); },
  go: function () {}, modal: function () {}, _w: {}, register: function (n, d) { this._w[n] = d; },
  apiFetch: function (url, o) {
    o = o || {};
    if (o.method && o.method !== 'GET') CALLS.push(o.method + ' ' + url + ' ' + JSON.stringify(o.body || null));
    var d = window.ROUTES(url, o);
    return Promise.resolve({ ok: true, status: 200, text: function () { return Promise.resolve(JSON.stringify(d)); } });
  }
};
window.mount = function (endpoint) {
  var el = document.createElement('div'); document.body.appendChild(el);
  Chronicle._w.notice_boards.init(el, { endpoint: endpoint, campaignId: 'c1' });
};`;

const DM = { looks: { board: 'midnight', ledger: 'midnight' }, canManage: true, me: { isDm: true, role: 3 } };
const ITEMS = [
  { id: 'it-notice', kind: 'notice', questId: 'q1', title: 'The Lastwell Contract', status: 'not_started', x: 5, y: 10, w: 20, r: 0, hidden: false, unseen: 'page' },
  { id: 'it-page', kind: 'page', entityId: 'p1', name: 'Barkeep', x: 30, y: 10, w: 13, r: 0, hidden: false, unseen: 'page' },
  { id: 'it-map', kind: 'map', mapId: 'm1', name: 'Vale', x: 50, y: 10, w: 20, r: 0, hidden: false },
  { id: 'it-note', kind: 'note', text: 'Ask the barkeep', x: 75, y: 10, w: 14, r: 0, hidden: false },
];

async function page(t, routes) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1200, height: 800 } });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await p.setContent('<!doctype html><html><head><style>' + CSS + '</style></head><body></body></html>');
  await p.addScriptTag({ content: STUB });
  await p.evaluate(routes);
  await p.addScriptTag({ content: KIT });
  await p.addScriptTag({ content: BOARDS });
  return p;
}

test('every kind of item keeps its id, and a hidden page pin can be revealed', { skip }, async (t) => {
  const p = await page(t, `window.REVEALED = false; window.ROUTES = function (url, o) {
    if (o.method === 'POST') { REVEALED = true; return { status: 'ok' }; }
    var items = ${JSON.stringify(ITEMS)};
    if (REVEALED) items.forEach(function (it) { delete it.unseen; });
    return Object.assign(${JSON.stringify(DM)}, { boards: [{ id: 'b1', name: 'Board', who: 'dm', canChange: true, fill: [], items: items }] });
  };`);
  await p.evaluate(() => mount('/campaigns/c1/notice-boards/tavern'));
  await p.waitForSelector('.face [data-id]');
  const ids = await p.$$eval('.face [data-id]', (a) => a.map((x) => x.dataset.id));
  assert.deepEqual(ids.sort(), ['it-map', 'it-note', 'it-notice', 'it-page']);

  const marks = await p.$$eval('.face [data-id]', (a) => a.map((x) => x.dataset.id + ':' + (x.className.match(/unseen-\w+/) || [''])[0]));
  assert.ok(marks.includes('it-page:unseen-page') && marks.includes('it-notice:unseen-page'), marks.join(' '));

  const acts = await p.$$eval('[data-id="it-page"] .dmtab button', (a) => a.map((x) => x.dataset.act));
  assert.ok(acts.includes('reveal') && acts.includes('vis'), 'page pin fold-out: ' + acts.join(','));
  // The fold-out shows on hover; a direct click is what a keyboard press does.
  await p.evaluate(() => document.querySelector('[data-id="it-page"] [data-act="reveal"]').click());
  await p.waitForFunction(() => !document.querySelector('[data-id="it-page"]').className.includes('unseen'));
  assert.deepEqual(await p.evaluate(() => CALLS), ['POST /campaigns/c1/entities/bulk-visibility {"entity_ids":["p1"],"private":false}']);
});

test('a category page opens on the first place when it has no boards of its own', { skip }, async (t) => {
  const p = await page(t, `window.ROUTES = function (url) {
    var base = ${JSON.stringify(DM)};
    if (url.indexOf('/category-boards/') >= 0) return Object.assign(base, { boards: [], places: [{ kind: 'page', id: 'salt', name: 'Saltreach' }] });
    return Object.assign(base, { boards: [{ id: 'b1', name: 'Guild contract board', who: 'dm', canChange: true, fill: [], items: [${JSON.stringify(ITEMS[0])}] }] });
  };`);
  await p.evaluate(() => mount('/campaigns/c1/category-boards/7'));
  await p.waitForSelector('.face [data-id]');
  const tabs = await p.$$eval('[data-home]', (a) => a.map((x) => x.textContent + (x.getAttribute('aria-selected') === 'true' ? '*' : '')));
  assert.deepEqual(tabs, ['All quests', 'Saltreach*']);
  assert.equal(await p.textContent('.bnm'), 'Saltreach · Guild contract board');
});

test('the fold-out of buttons sits centred beside its card', { skip }, async (t) => {
  const p = await page(t, `window.ROUTES = function () {
    return Object.assign(${JSON.stringify(DM)}, { boards: [{ id: 'b1', name: 'Board', who: 'dm', canChange: true, fill: [], items: ${JSON.stringify(ITEMS.slice(0, 1))} }] });
  };`);
  await p.evaluate(() => mount('/campaigns/c1/notice-boards/tavern'));
  const card = await p.waitForSelector('.face [data-id="it-notice"]');
  await card.hover();
  await p.waitForTimeout(600);
  if (process.env.QB_SHOT) { const b = await card.boundingBox(); await p.screenshot({ path: process.env.QB_SHOT, clip: { x: b.x - 20, y: b.y - 60, width: b.width + 80, height: b.height + 120 } }); }
  const [c, r] = await p.evaluate(() => {
    const el = document.querySelector('.face [data-id="it-notice"]');
    return [el.getBoundingClientRect(), el.querySelector(':scope > .dmtab').getBoundingClientRect()].map((b) => b.top + b.height / 2);
  });
  assert.ok(Math.abs(c - r) <= 1.5, 'card centre ' + c + ', fold-out centre ' + r);
});
