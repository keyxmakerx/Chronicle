// table_limits_browser.test.mjs: the pause on the Table (internal/plugins/
// rolls/static/js/table.js) in a real browser, with the network replaced. It
// pins: a player's hand sends one bare POST and says what came of it; a
// player's Table never asks whether a pause waits; the DM team's notice shows
// on load and on the live message, takes no focus, survives a click elsewhere
// and a redraw, and goes only when the server took Got it; and none of it is
// there when the feature is off or in the Foundry frame.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const css = readFileSync(join(root, 'internal/plugins/rolls/static/css/table.css'), 'utf8');
const js = readFileSync(join(root, 'internal/plugins/rolls/static/js/table.js'), 'utf8');
let browser;
after(async () => { if (browser) await browser.close(); });

const PAGE = (attrs) => `<!doctype html><html><head><meta charset="utf-8"><style>[hidden]{display:none!important}${css}</style></head><body>
<header><div class="tt-host" data-widget="table" data-campaign-id="c1" data-user-id="u1" data-gm-term="Director" ${attrs}>
<button type="button" class="tt-tab" data-tt-tab aria-expanded="false" aria-controls="tt-drawer"><span data-tt-count hidden></span></button></div></header>
<main id="main-content"><button id="elsewhere">Elsewhere</button></main>
<script>
window.__sockets = []; window.__pause = []; window.__waiting = window.__waiting || false; window.__fail = null;
window.WebSocket = function () { var s = { l: {}, addEventListener: function (t, f) { this.l[t] = f; }, close: function () {} }; window.__sockets.push(s); return s; };
function respond(status, body) { return Promise.resolve({ ok: status < 300, status: status, json: function () { return Promise.resolve(body); }, text: function () { return Promise.resolve(''); } }); }
window.Chronicle = {
  register: function (n, o) { window.__reg = o; },
  apiFetch: function (u, o) {
    if (/table-pause/.test(u)) {
      var m = (o && o.method) || 'GET';
      window.__pause.push({ m: m, u: u, body: (o && o.body) || null });
      if (window.__fail) return respond(window.__fail.status, { message: window.__fail.message });
      if (m === 'DELETE') window.__waiting = false;
      return respond(200, { waiting: window.__waiting });
    }
    return respond(200, /settings/.test(u) ? {} : { rolls: [], more: false });
  },
  escapeHtml: function (s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return '&#' + c.charCodeAt(0) + ';'; }); },
  tableDice: { motion: function () { return 'off'; }, svg: function () { return ''; }, throwInto: function () { return Promise.resolve(); } },
  dice: { roll: function () { return Promise.resolve([]); }, catalogue: function () { return Promise.resolve({ sets: [], crits: { succ: [], fail: [] } }); } }
};
</script>
<script>${js}</script>
<script>window.__reg.init(document.querySelector('.tt-host'));</script>
</body></html>`;

async function open(attrs, { waiting = false, viewport = { width: 1100, height: 800 } } = {}) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport, reducedMotion: 'reduce' });
  const p = await ctx.newPage();
  await p.route('http://chronicle.test/', (r) => r.fulfill({ contentType: 'text/html', body: PAGE(attrs) }));
  await p.addInitScript((w) => { window.__waiting = w; }, waiting);
  await p.goto('http://chronicle.test/');
  return { p, close: () => ctx.close() };
}
const PLAYER = 'data-director="false" data-limits="true" data-dm-team="false"';
const TEAM = 'data-director="true" data-limits="true" data-dm-team="true"';
const calls = (p) => p.evaluate(() => window.__pause);
const live = (p) => p.evaluate(() => { window.__waiting = true; window.__sockets[0].l.message({ data: JSON.stringify({ type: 'table.pause' }) }); });

test('the hand sends one bare ask and says what came of it', { skip }, async () => {
  const { p, close } = await open(PLAYER);
  await live(p);
  assert.deepEqual(await calls(p), [], "a player's Table asked whether a pause waits");
  await p.click('[data-tt-tab]');
  await p.click('[data-tt-ask]');
  await p.waitForFunction(() => /^Asked\. The Director’s Chronicle/.test(document.querySelector('.tt-asked').textContent));
  assert.deepEqual(await calls(p), [{ m: 'POST', u: '/campaigns/c1/table-pause', body: null }]);
  assert.equal(await p.locator('#tt-pause').count(), 0);
  await p.evaluate(() => { window.__fail = { status: 429, message: 'You asked a few times just now.' }; });
  await p.click('[data-tt-ask]');
  await p.waitForFunction(() => document.querySelector('.tt-asked').textContent === 'You asked a few times just now.');
  // Anything else gets our words, not the server's.
  await p.evaluate(() => { window.__fail = { status: 500, message: 'boom' }; });
  await p.click('[data-tt-ask]');
  await p.waitForFunction(() => /Say “pause” out loud/.test(document.querySelector('.tt-asked').textContent));
  await close();
});

test('the notice waits for Got it, takes no focus and survives a click elsewhere', { skip }, async () => {
  const { p, close } = await open(TEAM);
  await p.focus('#elsewhere');
  await live(p);
  await p.waitForSelector('body > #tt-pause');
  assert.equal(await p.evaluate(() => document.activeElement.id), 'elsewhere');
  await p.click('#elsewhere');
  assert.equal(await p.locator('#tt-pause').count(), 1);
  await p.click('[data-tt-tab]');
  await p.waitForSelector('#tt-drawer #tt-pause');
  assert.equal(await p.locator('[data-tt-ask]').count(), 0, 'a Director has no hand');
  await p.click('#elsewhere');
  await p.waitForSelector('body > #tt-pause');
  assert.equal(await p.locator('#tt-pause').count(), 1);
  await p.evaluate(() => { window.__fail = { status: 500 }; });
  await p.click('[data-tt-gotit]');
  await p.waitForFunction(() => !document.querySelector('#tt-pause .tt-err').hidden);
  await p.evaluate(() => { window.__fail = null; });
  await p.click('[data-tt-gotit]');
  await p.waitForSelector('#tt-pause', { state: 'detached' });
  assert.equal(await p.evaluate(() => document.activeElement.hasAttribute('data-tt-tab')), true, 'focus was lost with the notice');
  await close();
});

test('a pause already waiting shows on load, and lifts the sheet on a phone', { skip }, async () => {
  const { p, close } = await open(TEAM, { waiting: true, viewport: { width: 390, height: 844 } });
  await p.waitForSelector('#tt-drawer[data-h="lift"] #tt-pause');
  // Someone else on the team pressed Got it.
  await p.evaluate(() => { window.__waiting = false; window.__sockets[0].l.message({ data: JSON.stringify({ type: 'table.pause' }) }); });
  await p.waitForSelector('#tt-pause', { state: 'detached' });
  await close();
});

test('a Director looking as a player keeps the notice', { skip }, async () => {
  const { p, close } = await open('data-director="false" data-limits="true" data-dm-team="true"', { waiting: true });
  await p.waitForSelector('#tt-pause');
  await close();
});

test('off, or in the Foundry frame, there is no hand and no ask', { skip }, async () => {
  for (const attrs of ['data-director="true" data-limits="false" data-dm-team="true"', TEAM + ' data-tt-embed']) {
    const { p, close } = await open(attrs, { waiting: true });
    await p.waitForTimeout(100);
    assert.deepEqual(await calls(p), []);
    assert.equal(await p.locator('#tt-pause, [data-tt-ask], [data-tt-limits]').count(), 0);
    await close();
  }
});
