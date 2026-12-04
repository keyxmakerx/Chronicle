// boot_left_page_browser.test.mjs — a page left by a boosted navigation is
// let go: a part of it that was still loading, or still being wired up by
// htmx's settle step, must not hang a listener on <body> that keeps the whole
// removed page in memory.
//
// Runs boot.js with the vendored htmx in a real Chromium against a stubbed
// server. Needs playwright-core and a Chromium (see _browser_env.mjs); skips
// locally, and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

// The lazy part answers with a panel that reloads on an event "from:body",
// the shape of the armory panel on a character page.
const PANEL = '<section id="panel" hx-get="/panel" hx-trigger="moved from:body" hx-swap="outerHTML">panel</section>';

function pageWith(lazySwap) {
  return `<!doctype html><html><head>
<script src="/htmx.js"></script><script src="/boot.js"></script></head><body>
<nav hx-boost="true" hx-target="#main-content" hx-select="#main-content > *" hx-swap="innerHTML"><a id="go" href="/next">next</a></nav>
<main id="main-content"><div class="page"><div id="lazy" hx-get="/panel" hx-trigger="load" hx-swap="${lazySwap}">loading</div></div></main>
</body></html>`;
}

async function open({ lazySwap = 'outerHTML', panelDelay = 0 } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  const page = await browser.newPage();
  const seen = { panelAborted: false };
  page.on('requestfailed', (r) => { if (r.url().endsWith('/panel')) seen.panelAborted = true; });
  await page.route('http://t.test/**', async (route) => {
    const p = new URL(route.request().url()).pathname;
    if (p === '/htmx.js') return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, 'static/vendor/htmx.min.js')) });
    if (p === '/boot.js') return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, 'static/js/boot.js')) });
    if (p === '/panel') {
      if (panelDelay) await new Promise((r) => setTimeout(r, panelDelay));
      return route.fulfill({ contentType: 'text/html', body: PANEL }).catch(() => {});
    }
    if (p === '/next') return route.fulfill({ contentType: 'text/html', body: '<html><body><main id="main-content"><p id="next">next page</p></main></body></html>' });
    return route.fulfill({ contentType: 'text/html', body: pageWith(lazySwap) });
  });
  const cdp = await page.context().newCDPSession(page);
  // Listeners htmx put on <body> for "moved from:body" triggers.
  const movedListeners = async () => {
    const { result } = await cdp.send('Runtime.evaluate', { expression: 'document.body' });
    const { listeners } = await cdp.send('DOMDebugger.getEventListeners', { objectId: result.objectId });
    return listeners.filter((l) => l.type === 'moved').length;
  };
  return { browser, page, seen, movedListeners };
}

test('a part still loading when the page is left is aborted and wires up nothing', { skip }, async () => {
  const { browser, page, seen, movedListeners } = await open({ panelDelay: 400 });
  try {
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.querySelector('#lazy.htmx-request'));
    await page.click('#go');
    await page.waitForSelector('#next');
    await page.waitForTimeout(700);
    assert.equal(seen.panelAborted, true, 'the lazy request was not aborted');
    assert.equal(await movedListeners(), 0, 'a listener on <body> still holds the page that was left');
  } finally { await browser.close(); }
});

test('a part that arrived but settles after the page was left wires up nothing', { skip }, async () => {
  // A long settle stands in for htmx's 20ms one, so the navigation reliably
  // lands between the part's swap and its settle.
  const { browser, page, movedListeners } = await open({ lazySwap: 'outerHTML settle:400ms' });
  try {
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.getElementById('panel'));
    assert.equal(await movedListeners(), 0, 'the panel was wired up before its settle');
    await page.click('#go');
    await page.waitForSelector('#next');
    await page.waitForTimeout(700);
    assert.equal(await movedListeners(), 0, 'a listener on <body> still holds the page that was left');
  } finally { await browser.close(); }
});

test('a part that settles while its page is still shown is wired up as usual', { skip }, async () => {
  const { browser, page, movedListeners } = await open();
  try {
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.getElementById('panel'));
    await page.waitForTimeout(200);
    assert.equal(await movedListeners(), 1);
    assert.equal(await page.evaluate(() => document.querySelector('[hx-disable]')), null, 'nothing on the shown page is disabled');
  } finally { await browser.close(); }
});

test('a swap into the page that a later listener cancels leaves the page live', { skip }, async () => {
  // page_live.js drops a refresh that lands after the reader moved on, from a
  // document listener that runs after boot.js's own.
  const { browser, page, movedListeners } = await open();
  try {
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.getElementById('panel'));
    await page.waitForTimeout(200);
    await page.evaluate(() => new Promise((resolve) => {
      document.addEventListener('htmx:beforeSwap', (e) => { e.detail.shouldSwap = false; resolve(); });
      window.htmx.ajax('GET', '/next', { target: '#main-content', select: '#main-content > *', swap: 'innerHTML' });
    }));
    await page.waitForTimeout(200);
    assert.equal(await page.evaluate(() => document.querySelector('[hx-disable]')), null, 'the page still shown was disabled');
    assert.equal(await movedListeners(), 1, 'the shown panel lost its trigger');
  } finally { await browser.close(); }
});

test('a swap that adds to the page leaves what it holds live', { skip }, async () => {
  const { browser, page, movedListeners } = await open();
  try {
    await page.goto('http://t.test/');
    await page.waitForFunction(() => document.getElementById('panel'));
    await page.waitForTimeout(200);
    await page.evaluate(() => window.htmx.ajax('GET', '/next', { target: '#main-content', select: '#main-content > *', swap: 'beforeend' }));
    await page.waitForSelector('#next');
    await page.waitForTimeout(200);
    assert.equal(await page.evaluate(() => document.querySelector('[hx-disable]')), null, 'content kept on the page was disabled');
    assert.equal(await movedListeners(), 1);
  } finally { await browser.close(); }
});
