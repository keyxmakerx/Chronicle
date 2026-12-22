// quest_handout_browser.test.mjs — "Hand out rewards" in a real Chromium: each
// step is claimed on the server before it is paid, a step already claimed is
// not paid again, and a refused payment gives its claim back.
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
const BOARD = read('internal/plugins/quests/static/js/quest_board.js');

// Ann was already paid from another page; the Armory refuses Bo the first time.
const STUB = `
window.WebSocket = undefined; window.CALLS = []; window.TOASTS = [];
var PAID = [{ rewardId: 'gold', characterId: 'ann', amount: 5000 }], refuse = true;
window.Chronicle = {
  escapeHtml: function (s) { return String(s); },
  go: function () {}, modal: function () {}, _w: {}, register: function (n, d) { this._w[n] = d; },
  apiFetch: function (url, o) {
    o = o || {};
    var m = o.method || 'GET', status = 200, d = {};
    function who(b) { return b instanceof FormData ? b.get('character_id') : b.characterId; }
    if (m !== 'GET') CALLS.push(m + ' ' + url.split('/').pop() + ' ' + (o.body && (who(o.body) || '')));
    if (url.indexOf('/picker') >= 0) d = [{ id: 'ann', name: 'Ann' }, { id: 'bo', name: 'Bo' }];
    else if (url.indexOf('/handout') >= 0) {
      var had = PAID.some(function (p) { return p.characterId === o.body.characterId; });
      if (m === 'POST') { if (!had) PAID.push(o.body); d = { claimed: !had }; }
      else PAID = PAID.filter(function (p) { return p.characterId !== o.body.characterId; });
    } else if (url.indexOf('/armory/pay') >= 0) {
      if (refuse) { refuse = false; status = 400; d = { message: 'Refused.' }; }
    } else if (m === 'GET') d = { canEdit: true, version: 1, status: 'active', notice: { title: 'Goat' },
      rewards: [{ id: 'gold', kind: 'money', text: '100 gold', amount: 100 }], paid: PAID.slice() };
    return Promise.resolve({ ok: status < 400, status: status,
      text: function () { return Promise.resolve(JSON.stringify(d)); }, json: function () { return Promise.resolve(d); } });
  }
};`;

test('a paid step is skipped and a refused one is released', { skip }, async (t) => {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1200, height: 800 } });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await p.setContent('<!doctype html><html><body></body></html>');
  await p.addScriptTag({ content: STUB });
  await p.addScriptTag({ content: KIT });
  await p.addScriptTag({ content: BOARD });
  await p.evaluate(() => {
    const el = document.createElement('div'); document.body.appendChild(el);
    Chronicle._w.quest_board.init(el, { endpoint: '/campaigns/c1/quests/q1', campaignId: 'c1', entityId: 'q1' });
  });
  const press = (sel) => p.evaluate((s) => document.querySelector(s).click(), sel);
  await p.waitForSelector('[data-give]', { state: 'attached' });
  await press('[data-give]');
  await p.waitForSelector('[data-give-ok]', { state: 'attached' });
  assert.match(await p.textContent('.give'), /Already paid: Ann/);

  await press('[data-give-ok]');
  await p.waitForFunction(() => CALLS.some((c) => c.startsWith('DELETE')) && !document.querySelector('[data-give-ok]').disabled);
  assert.deepEqual(await p.evaluate(() => CALLS), [
    'POST handout ann', 'POST handout bo', 'POST pay bo', 'DELETE handout bo',
  ]);

  await p.evaluate(() => { CALLS.length = 0; });
  await press('[data-give-ok]');
  await p.waitForFunction(() => CALLS.some((c) => c.startsWith('PUT')));
  assert.deepEqual((await p.evaluate(() => CALLS)).slice(0, 3), [
    'POST handout ann', 'POST handout bo', 'POST pay bo',
  ]);
});
