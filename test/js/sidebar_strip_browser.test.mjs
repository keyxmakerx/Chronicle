// sidebar_strip_browser.test.mjs: with a category open, the rows above it are
// a strip of icons (input.css, "The strip") and the panel's search and order
// are icons beside its name (sidebar_drill.js). It pins: the rows keep their
// names for a screen reader and show one on pointing and on keyboard focus;
// Pinned leads whatever the saved order; a folded section is not lost; search
// opens on its icon, and Escape empties and closes it without closing the
// panel; the order picker lands beside the name; the list opens at the page
// being read, once.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const input = read('static/css/input.css');
const css = input.slice(input.indexOf('  /* --- The two parts under'), input.indexOf('  .nav-drill-tags-list'));
let browser;
after(async () => { if (browser) await browser.close(); });

const row = (key, name) => `<a href="#" class="nav-row" data-nav-key="${key}"><span class="nav-ic">*</span><span class="nav-lb">${name}</span><span class="nav-tr">3</span></a>`;
const PAGE = `<!doctype html><html><head><meta charset="utf-8"><style>:root{--dur-large:1ms;--dur-micro:1ms;--dur-standard:1ms}*{box-sizing:border-box}body{margin:0}[hidden]{display:none}#sidebar{position:relative;width:256px;height:500px}.nav-row{position:relative;display:flex}.tree-row{display:block;height:30px}${css}</style></head><body>
<aside id="sidebar" class="nav-sb"><div class="nav-brand">World</div>
<nav class="nav-top"><div class="nav-list">${row('dashboard', 'Home')}
<div class="nav-sec" data-nav-section="apps"><div class="nav-gh-wrap">Apps</div><div class="nav-gb" id="nav-b-apps" hidden>${row('app:maps', 'Maps')}</div></div>
<div class="nav-sec" data-nav-section="pinned"><div class="nav-gb">${row('app:cal', 'Calendar')}</div></div></div></nav>
<div class="nav-cat-zone"><div id="sidebar-drill" class="nav-drill is-open"><div id="sidebar-cat-content">
<div class="nav-drill-top"><button type="button" data-drill-back>Categories</button><div class="nav-drill-head"><a class="nav-drill-home" href="#">Lore</a>
<button type="button" class="nav-drill-tool" data-drill-search aria-expanded="false" aria-controls="nav-drill-search">Search</button><span class="nav-drill-order" data-drill-order></span></div>
<div class="nav-drill-search" id="nav-drill-search" hidden><input type="search" name="q"></div></div>
<div id="sidebar-cat-results"><div class="tree-order"><label class="tree-order-lb" for="o"><i></i><span>Order</span></label><select id="o" class="tree-order-sel" data-tree-order><option>A to Z</option></select></div>
${Array.from({ length: 40 }, (_, i) => `<a class="tree-row" ${i === 30 ? 'aria-current="page"' : ''}>Page ${i}</a>`).join('')}</div></div></div></div>
<div class="nav-tail"><div class="nav-manage">${row('manage', 'Campaign settings')}</div><div class="nav-foot">Foot</div></div></aside>
<script>window.searches = 0; document.querySelector('[name=q]').addEventListener('search', function () { window.searches++; });</script>
<script>${read('static/js/sidebar_drill.js')}</script></body></html>`;

async function open() {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1000, height: 500 } });
  const p = await ctx.newPage();
  p.setDefaultTimeout(4000);
  await p.route('http://t.test/', (r) => r.fulfill({ contentType: 'text/html', body: PAGE }));
  await p.goto('http://t.test/');
  return { p, close: () => ctx.close() };
}
const at = (p, key) => p.locator(`[data-nav-key="${key}"]`).boundingBox();

test('the rows become a strip, pinned first, with folded apps still there', { skip }, async () => {
  const { p, close } = await open();
  const [home, cal, maps, list] = [await at(p, 'dashboard'), await at(p, 'app:cal'), await at(p, 'app:maps'), await p.locator('.nav-cat-zone').boundingBox()];
  assert.ok(home && cal && maps, 'every row shows');
  assert.ok(home.y < cal.y && cal.y < maps.y, 'Home, Pinned, Apps');
  assert.ok(maps.x + maps.width <= list.x, 'beside the pages, not above them');
  assert.equal(await p.getByRole('link', { name: 'Maps' }).count(), 1, 'the name is still read out');
  await close();
});

test('an icon says its name to a pointer and to the keyboard', { skip }, async () => {
  const { p, close } = await open();
  await p.hover('[data-nav-key="app:maps"]');
  await p.waitForFunction(() => { const n = document.querySelector('.nav-strip-name'); return n && !n.hidden && n.textContent === 'Maps'; });
  await p.mouse.move(600, 300);
  await p.waitForFunction(() => document.querySelector('.nav-strip-name').hidden);
  await p.keyboard.press('Tab');
  await p.waitForFunction(() => { const n = document.querySelector('.nav-strip-name'); return !n.hidden && n.textContent === 'Home'; });
  await close();
});

test('search waits behind its icon, and Escape puts away only the search', { skip }, async () => {
  const { p, close } = await open();
  assert.equal(await p.isVisible('#nav-drill-search'), false);
  await p.click('[data-drill-search]');
  await p.keyboard.type('ash');
  await p.keyboard.press('Escape');
  assert.equal(await p.isVisible('#nav-drill-search'), false);
  assert.deepEqual(await p.evaluate(() => [document.querySelector('[name=q]').value, window.searches >= 1, document.querySelectorAll('.nav-drill.is-open').length, document.activeElement.hasAttribute('data-drill-search')]), ['', true, 1, true]);
  await close();
});

test('the order picker moves beside the name, and the list opens at the current page once', { skip }, async () => {
  const { p, close } = await open();
  await p.evaluate(() => {
    const t = document.getElementById('sidebar-cat-results');
    t.dispatchEvent(new CustomEvent('htmx:afterSwap', { bubbles: true, detail: { target: t } }));
    document.dispatchEvent(new CustomEvent('chronicle:sidebar-tree'));
  });
  assert.equal(await p.locator('.nav-drill-order [data-tree-order]').count(), 1);
  assert.equal(await p.locator('#sidebar-cat-results .tree-order').count(), 0);
  const cur = await p.locator('.tree-row[aria-current]').boundingBox();
  assert.ok(cur.y > 0 && cur.y < 460, `the current page is in view (${cur.y})`);
  await p.evaluate(() => { document.getElementById('sidebar-cat-content').scrollTop = 0; document.dispatchEvent(new CustomEvent('chronicle:sidebar-tree')); });
  assert.equal(await p.evaluate(() => document.getElementById('sidebar-cat-content').scrollTop), 0, 'a redraw keeps the place');
  await close();
});
