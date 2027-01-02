// show_page_browser.test.mjs: "Tell the players now" on a page's lock
// (static/js/widgets/permissions.js) and the slip a player gets
// (internal/plugins/rolls/static/js/table.js), in a real browser with the
// network replaced by a table of answers. It pins: the tick starts off and
// nothing is sent without it; the send waits for the save, and only a page
// open to everyone is sent; the slip opens into the page's picture, name and
// line, waits for nothing, and points at Tonight when it goes; a page closed
// since still shows its name and nothing more; the Director gets no slip.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
let browser;
after(async () => { if (browser) await browser.close(); });

const PIC = 'data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw==';

const PAGE = (body, script, init) => `<!doctype html><html><head><meta charset="utf-8"><style>:root{--dur-slide:1ms}header{position:relative;height:56px;display:flex;justify-content:flex-end}[hidden]{display:none!important}${read('internal/plugins/rolls/static/css/table.css')}</style></head><body>${body}
<script>
window.__sockets = []; window.__calls = []; window.__closed = false;
window.WebSocket = function () { var s = { l: {}, addEventListener: function (t, f) { this.l[t] = f; }, close: function () {} }; window.__sockets.push(s); return s; };
function respond(b, bad) { return Promise.resolve({ ok: !bad, status: bad ? 404 : 200, json: function () { return Promise.resolve(b); }, text: function () { return Promise.resolve(''); } }); }
window.Chronicle = {
  register: function (n, o) { window.__reg = o; },
  gmTerm: function () { return 'GM'; }, notify: function () {},
  barGap: function () { return { left: 100, right: 600 }; },
  apiFetch: function (u, o) {
    u = String(u); var m = (o && o.method) || 'GET';
    window.__calls.push(m + ' ' + u);
    if (/table\\/show$/.test(u)) return respond({ here: 2 });
    if (/permissions$/.test(u)) return respond({ visibility: 'default', is_private: true, members: [], groups: [], permissions: [] });
    if (/glimpse$/.test(u)) return window.__closed ? respond({}, true) : respond({ name: 'The Pale Admiral', image: '${PIC}', line: 'Commands the <b>empty</b> ships.' });
    return respond(/settings/.test(u) ? {} : { rolls: [], items: [], more: false });
  },
  escapeHtml: function (s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); },
  tableDice: { motion: function () { return 'off'; }, svg: function () { return ''; }, throwInto: function () { return Promise.resolve(); } },
  dice: { roll: function () { return Promise.resolve([]); }, catalogue: function () { return Promise.resolve({ sets: [], crits: { succ: [], fail: [] } }); } }
};
</script><script>${script}</script><script>${init}</script></body></html>`;

async function open(html) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: 'reduce' });
  const p = await ctx.newPage();
  p.setDefaultTimeout(5000);
  await p.route('http://chronicle.test/', (r) => r.fulfill({ contentType: 'text/html', body: html }));
  await p.goto('http://chronicle.test/');
  return { p, close: () => ctx.close() };
}

const lock = (endpoint = '/campaigns/c1/entities/e1/permissions', at = '') => open(PAGE(
  `<div id="mount" ${at}><button type="button" data-perm-corner-trigger>Who can see this page</button></div>`, read('static/js/widgets/permissions.js'),
  `window.__reg.init(document.getElementById('mount'), { editable: true, layout: 'corner', endpoint: '${endpoint}' });`));
const sent = (p) => p.evaluate(() => window.__calls.filter((c) => /^(PUT|POST)/.test(c)));

test('the tick starts off, and opening a page without it tells nobody', { skip }, async () => {
  const { p, close } = await lock();
  await p.click('#mount button');
  await p.waitForSelector('.perm-tell input');
  assert.equal(await p.isChecked('.perm-tell input'), false);
  assert.match(await p.textContent('.perm-tell'), /2 at the table/);
  await p.locator('.perm-mode-option').first().click();
  await p.waitForTimeout(100);
  assert.deepEqual(await sent(p), ['PUT /campaigns/c1/entities/e1/permissions']);
  await close();
});

test('ticked, the players are told once, after the save', { skip }, async () => {
  const { p, close } = await lock();
  await p.click('#mount button');
  await p.check('.perm-tell input');
  await p.waitForTimeout(50);
  assert.deepEqual(await sent(p), [], 'a hidden page is not sent');
  await p.locator('.perm-mode-option').first().click();
  await p.waitForFunction(() => /were told/.test(document.querySelector('.perm-tell').textContent));
  assert.deepEqual(await sent(p), ['PUT /campaigns/c1/entities/e1/permissions', 'POST /campaigns/c1/table/show']);
  assert.equal(await p.isDisabled('.perm-tell input'), true);
  await close();
});

test('a category for the GM team offers no tick', { skip }, async () => {
  const { p, close } = await lock(undefined, 'data-category-dm-only="true"');
  await p.click('#mount button');
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.perm-tell').count(), 0);
  await close();
});

const table = (director) => open(PAGE(
  `<header><div class="tt-host" data-campaign-id="c1" data-user-id="u1" data-director="${director}" data-gm-term="GM"><button type="button" class="tt-tab" data-tt-tab aria-expanded="false" aria-controls="tt-drawer">Table<span data-tt-count hidden></span></button></div></header>`,
  read('internal/plugins/rolls/static/js/table.js'), "window.__reg.init(document.querySelector('.tt-host'));"));
const show = (p) => p.evaluate(() => {
  const it = { id: 's1', kind: 'page', label: 'The Pale Admiral', entityId: 'e1', shownAt: new Date().toISOString() };
  document.querySelector('.tt-host')._table.receiveShown(it, true);
});

test('a player’s slip opens into the page’s picture, name and line, then says where it is kept', { skip }, async () => {
  const { p, close } = await table('false');
  await show(p);
  await p.click('.tt-island');
  await p.waitForSelector('.tt-glimpse .tt-gl-pic');
  assert.equal(await p.textContent('.tt-gl-name'), 'The Pale Admiral');
  assert.equal(await p.textContent('.tt-gl-line'), 'Commands the <b>empty</b> ships.', 'words, never markup');
  assert.match(await p.getAttribute('.tt-glimpse a', 'href'), /\/campaigns\/c1\/entities\/e1$/);
  await p.keyboard.press('Escape');
  await p.waitForSelector('.tt-kept');
  assert.equal(await p.locator('.tt-glimpse').count(), 0);
  await close();
});

test('a page closed again since shows no picture and no line', { skip }, async () => {
  const { p, close } = await table('false');
  await p.evaluate(() => { window.__closed = true; });
  await show(p);
  await p.click('.tt-island');
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.tt-gl-pic, .tt-gl-line').count(), 0);
  await close();
});

test('the Director’s own screen gets no slip', { skip }, async () => {
  const { p, close } = await table('true');
  await show(p);
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.tt-island').count(), 0);
  await close();
});
