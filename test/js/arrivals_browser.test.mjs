// arrivals_browser.test.mjs — where notices show (static/js/notifications.js,
// static/js/arrivals.js) and how a ringing bell becomes one
// (static/js/widgets/notification_bell.js), in a real Chromium against a
// stubbed server.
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
const js = (f) => readFileSync(join(root, 'static/js', f), 'utf8');
const FILES = ['../vendor/htmx.min.js', 'boot.js', 'notifications.js', 'arrivals.js', 'widgets/notification_bell.js'];
const PAGE = `<!doctype html><html data-motion="off"><head>${FILES.map((f) => `<script src="/js/${encodeURIComponent(f)}" defer></script>`).join('')}<style>
body{margin:0} #app-topbar{height:56px;display:flex;align-items:center;position:relative}
.tb-left{width:160px;height:30px} #topbar-content{flex:1} button{width:32px;height:32px}
.jot-tab{position:fixed;right:16px;bottom:16px;width:100px;height:40px}</style></head><body>
<header id="app-topbar"><div class="tb-left">Name</div><div id="topbar-content"></div>
<button id="topbar-search-trigger">s</button>
<div data-widget="notification-bell" data-campaign-id="c1"><button data-notif-toggle><span data-notif-badge></span></button>
<div data-notif-panel hidden style="position:absolute;top:56px;right:0;width:200px;height:100px"><div data-notif-list></div></div></div></header>
<main id="main-content"><input id="field"></main><div class="jot-tab"></div></body></html>`;

async function open(t, { width = 1280, items = [] } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width, height: 800 } });
  p.setDefaultTimeout(5000);
  const reads = [];
  await p.route('http://t.test/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.startsWith('/js/')) return route.fulfill({ contentType: 'text/javascript', body: js(decodeURIComponent(path.slice(4))) });
    if (path === '/notifications') return route.fulfill({ json: items });
    if (path === '/notifications/badge') return route.fulfill({ contentType: 'text/html', body: '' });
    if (path.endsWith('/read')) { reads.push(path); return route.fulfill({ json: {} }); }
    return route.fulfill({ contentType: 'text/html', body: PAGE });
  });
  await p.addInitScript(() => {
    window.WebSocket = class { constructor(u) { window.sock = this; this.on = {}; this.url = u; } addEventListener(k, f) { this.on[k] = f; } close() {} };
  });
  await p.goto('http://t.test/');
  await p.waitForFunction(() => window.sock);
  return { p, reads };
}
const TOP = '#chronicle-arrivals .chronicle-toast';
const rect = (p, sel) => p.locator(sel).evaluate((e) => { const r = e.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; });

test('what someone else did shows in the bar, left of Search; a phone gets it under the bar', { skip }, async (t) => {
  const wide = await open(t);
  await wide.p.evaluate(() => Chronicle.arrive({ text: 'Your GM gave you a rope', href: '/r', action: 'See it' }));
  let r = await rect(wide.p, TOP), s = await rect(wide.p, '#topbar-search-trigger');
  assert.ok(r.right <= s.left && r.left >= 160 && r.top >= 0 && r.bottom <= 56, JSON.stringify(r));

  const phone = await open(t, { width: 390 });
  await phone.p.evaluate(() => Chronicle.arrive({ text: 'Your GM gave you a rope' }));
  r = await rect(phone.p, TOP);
  assert.ok(r.top >= 56 && r.left >= 0 && r.right <= 390, JSON.stringify(r));
});

test('it waits for an open menu and then for its turn; a crowd becomes one', { skip }, async (t) => {
  const { p } = await open(t);
  await p.evaluate(() => { document.querySelector('[data-notif-panel]').hidden = false; Chronicle.arrive({ text: 'one' }); });
  await p.waitForTimeout(700);
  assert.equal(await p.locator(TOP).count(), 0, 'nothing over an open menu');
  await p.evaluate(() => { document.querySelector('[data-notif-panel]').hidden = true; });
  await p.locator(TOP).waitFor();
  await p.evaluate(() => ['two', 'three', 'four', 'five'].forEach((x) => Chronicle.arrive({ text: x })));
  assert.deepEqual(await p.locator(TOP).allTextContents(), ['one']);
  await p.locator(TOP).click();
  await p.locator(TOP, { hasText: '4 new in your notifications' }).waitFor();
});

test('the bell reads the row it was rung for, and only that one, as text', { skip }, async (t) => {
  const items = [
    { id: 'n1', message: '<b>Bren</b> gave you a sword', link: '/#there', read: false, type: 'item_given' },
    { id: 'n2', message: 'An older one', link: '', read: false, type: 'x' },
    { id: 'n3', message: 'Read on the phone', link: '', read: true, type: 'x' },
  ];
  const { p, reads } = await open(t, { items });
  await p.evaluate(() => ['n1', 'n3'].forEach((id) => sock.on.message({ data: JSON.stringify({ type: 'bell.rang', resourceId: id }) })));
  await p.locator(TOP).waitFor();
  assert.equal(await p.locator(TOP + ' .nt-words').textContent(), '<b>Bren</b> gave you a sword');
  await p.locator(TOP).click();
  await p.waitForTimeout(400);
  assert.deepEqual(reads, ['/notifications/n1/read']);
  assert.equal(await p.locator(TOP).count(), 0, 'nothing for a row that is read or was not rung');
});

test('F8 reaches Undo and errors; Escape closes and gives the keyboard back', { skip }, async (t) => {
  const { p } = await open(t);
  await p.focus('#field');
  await p.evaluate(() => { Chronicle.notify('Could not save', 'error'); Chronicle.notify('Gone', 'info', { undo: () => { window.undone = 1; } }); });
  await p.keyboard.press('F8');
  assert.equal(await p.evaluate(() => document.activeElement.textContent), 'Undo');
  await p.keyboard.press('Enter');
  assert.equal(await p.evaluate(() => window.undone), 1);
  await p.keyboard.press('F8');
  assert.equal(await p.evaluate(() => document.activeElement.getAttribute('aria-label')), 'Dismiss');
  await p.keyboard.press('Escape');
  await p.waitForTimeout(300);
  assert.equal(await p.locator('#chronicle-toasts .chronicle-toast').count(), 0);
});

test('what the reader did rises above the notes button and keeps left of it on a phone', { skip }, async (t) => {
  for (const width of [390, 700]) {
    const { p } = await open(t, { width });
    await p.evaluate(() => Chronicle.notify('Could not save this page because the server did not answer in time. Try again.', 'error'));
    const r = await rect(p, '#chronicle-toasts .chronicle-toast'), j = await rect(p, '.jot-tab');
    assert.ok(r.right <= j.left || r.bottom <= j.top, `${width}: ${JSON.stringify(r)}`);
    assert.ok(r.left >= 0);
  }
});
