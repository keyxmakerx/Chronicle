// map_token_letters.spec.mjs — what the small map draws while a token's
// picture loads, and when it can't.
//
// Drives the real boot.js, Leaflet and map_widget.js in a stand-in page. Only
// the network is stubbed: a refused picture answers 404, as the server does for
// one the reader may not open. test/live/map_token_letters.spec.mjs asks the
// real server.
//
// RUN: NODE_PATH="$(npm root -g)" node --test test/e2e/map_token_letters.spec.mjs

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');
const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p));

const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
const HTML = `<!doctype html><meta charset="utf-8"><link rel="icon" href="data:,">
<link rel="stylesheet" href="/static/vendor/leaflet.css">
<div data-widget="map-widget" data-campaign-id="c1" data-map-id="m1" data-show-tokens="true"><div class="card"></div></div>
<script src="/static/vendor/htmx.min.js"></script><script src="/static/js/boot.js"></script><script src="/static/js/widgets/map_widget.js"></script>`;
const TOKENS = [
  { id: 't1', name: 'Ada', image_path: '/media/shown', x: 20, y: 50 },
  { id: 't2', name: 'brindle', image_path: '/media/refused', x: 40, y: 50 },
  { id: 't3', name: 'Corvin', x: 60, y: 50 },
  { id: 't4', name: '<b>', image_path: '/media/refused', x: 80, y: 50 },
];

let browser;
after(async () => { if (browser) await browser.close(); });

test('a token picture that will not load leaves the token\'s letter', async () => {
  browser = await chromium.launch();
  const page = await browser.newPage();
  const logged = [];
  page.on('console', (m) => logged.push({ text: m.text(), from: m.location().url }));
  let answer;
  const held = new Promise((r) => { answer = r; });
  let refuse = true;
  await page.route('http://chronicle.test/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/') return route.fulfill({ contentType: 'text/html', body: HTML });
    if (path === '/static/js/widgets/map_widget.js') return route.fulfill({ contentType: 'text/javascript', body: read('internal/plugins/maps/static/js/map_widget.js') });
    if (path.startsWith('/static/')) return route.fulfill({ contentType: path.endsWith('.css') ? 'text/css' : 'text/javascript', body: read(path.slice(1)) });
    if (path.endsWith('/meta')) return route.fulfill({ json: { id: 'm1', image_width: 800, image_height: 400, markers: [] } });
    if (path.endsWith('/tokens')) return route.fulfill({ json: TOKENS });
    if (path.startsWith('/media/')) {
      await held;
      return path === '/media/refused' && refuse ? route.fulfill({ status: 404, body: '' }) : route.fulfill({ contentType: 'image/png', body: PNG });
    }
    return route.fulfill({ status: 404, body: '' });
  });
  const draw = () => page.evaluate(() => [...document.querySelectorAll('.chronicle-token')]
    .map((t) => (t.tagName === 'IMG' ? 'picture ' + getComputedStyle(t).visibility : t.textContent)));
  const settled = () => page.waitForFunction(() => {
    const all = [...document.querySelectorAll('.chronicle-token')];
    return all.length === 4 && !all.some((t) => getComputedStyle(t).visibility === 'hidden');
  });

  await page.goto('http://chronicle.test/');
  await page.locator('.chronicle-token').nth(3).waitFor({ state: 'attached' });
  // While a picture is on its way nothing stands in for it, broken or not.
  assert.deepEqual(await draw(), ['picture hidden', 'picture hidden', 'C', 'picture hidden']);

  answer();
  await settled();
  assert.deepEqual((await draw()).sort(), ['<', 'B', 'C', 'picture visible']);
  const looks = await page.evaluate(() => [...document.querySelectorAll('div.chronicle-token')]
    .map((t) => `${t.style.width} ${t.style.height} ${t.style.marginLeft} ${t.firstElementChild.getAttribute('style')}`));
  assert.equal(new Set(looks).size, 1, 'a letter in place of a picture looks like any other letter');
  // Nothing on the page names the picture or why it is missing; the one line
  // in the console is the browser's own, and no script adds another.
  assert.ok(!(await page.content()).includes('refused'));
  for (const l of logged) assert.match(l.text, /^Failed to load resource/);

  // The token still opens its name.
  await page.locator('div.chronicle-token', { hasText: 'B' }).click();
  await page.locator('.leaflet-popup', { hasText: 'brindle' }).waitFor();

  // Once it may be opened, the next visit draws it.
  refuse = false;
  await page.reload();
  await settled();
  assert.deepEqual((await draw()).filter((d) => d !== 'picture visible'), ['C']);
});
