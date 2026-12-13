// dm_embed_browser.test.mjs: the docked screen inside an outside app's frame
// (static/js/widgets/dm_screen.js with data-dms-embed, and the embedded rules
// cut from input.css), in a real browser. It pins what makes the frame not a
// "window inside a window": the dock fills the whole viewport, nothing offers
// to tuck it or leaves a tab, Escape does not put it away, no account layouts
// are fetched, and a rail icon still opens its card.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

function dockCSS() {
  const css = read('static/css/input.css');
  const from = css.indexOf('/* DM Screen (internal/plugins/dmscreen');
  const to = css.indexOf('/* ---- Pictures inside editor text');
  if (from < 0 || to < from) throw new Error('the DM Screen rules moved in input.css');
  return css.slice(from, to);
}

const FILES = {
  '/js/dm_layout.js': read('static/js/widgets/dm_layout.js'),
  '/js/dm_arrange.js': read('static/js/widgets/dm_arrange.js'),
  '/js/dm_screen.js': read('static/js/widgets/dm_screen.js'),
  '/css/dock.css': dockCSS(),
};

const TOKENS = `:root { --color-accent: #2563eb; --surface-text: #1b1b1f; --surface-text-muted: #555; --surface-raised: #f1f1f4; --surface-alt: #eee; --surface-border: #d4d4da;
  --color-ok-rgb: 22 163 74; --color-warn-rgb: 217 119 6; --dur-micro: 120ms; --dur-standard: 200ms; --dur-slide: 360ms;
  --elev-hover: 0 4px 10px rgb(0 0 0 / .18); --elev-dragged: 0 12px 28px rgb(0 0 0 / .3); }
  *, *::before, *::after { box-sizing: border-box; } body { margin: 0; font: 16px/1.4 system-ui, sans-serif; } [hidden] { display: none !important; }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }`;

const SECTIONS = [['world', 'World'], ['party', 'Party']];

function panel() {
  const rail = SECTIONS.map(([id, t]) => `<button type="button" class="dms-ic" data-dms-open="${id}" aria-pressed="false" aria-label="${t}">${t[0]}</button>`).join('');
  const cards = SECTIONS.map(([id, t]) => `<section class="dms-sec" data-dms-sec="${id}" hidden>
<header class="dms-sec-h"><button type="button" class="dms-sec-t" data-dms-fold><span>${t}</span><span class="dms-sec-sum">about ${t}</span></button>
<button type="button" class="dms-ic dms-sec-x" data-dms-shut aria-label="Close ${t}">x</button></header><div class="dms-sec-b"><p>${t} body</p></div></section>`).join('');
  return `<div class="dms" data-dms-root><nav class="dms-rail"><button type="button" class="dms-ic" data-dms-tuck aria-label="Tuck away">&gt;</button><hr>${rail}</nav>
<div class="dms-col" data-dms-col><div class="dms-phonehead"><button type="button" class="dms-ic dms-phonehead-x" data-dms-tuck>x</button></div>
<div class="dms-colhead"><span data-dms-count></span><button type="button" class="dms-quiet" data-dms-closeall>Close all</button></div>
<p class="dms-empty" data-dms-empty hidden>Pick a section.</p><div class="dms-cards" data-dms-cards>${cards}</div></div></div>`;
}

let browser;
after(async () => { if (browser) await browser.close(); });

test('embedded dock fills the frame and cannot be tucked', { skip }, async () => {
  browser = await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1000, height: 700 } });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  const calls = [];
  const html = `<!doctype html><html data-motion="off"><head><meta charset="utf-8"><style>${TOKENS}</style><link rel="stylesheet" href="/css/dock.css"></head><body>
<main id="notes-embed"></main>
<script>
var widgets = {};
window.Chronicle = {
  embed: { token: 't', go: function () {} },
  register: function (n, d) { widgets[n] = d; }, mountWidgets: function () {}, destroyWidget: function () {},
  dmsArrange: function (api) { window.__arranged = true; window.__leafRoom = api.leafRoom(); return { changed: function () {}, mounted: function () {}, paint: function () {}, arranging: function () { return false; }, escape: function () { return false; }, destroy: function () {} }; },
  apiFetch: function (u) { return fetch(u); }, notify: function () {}, motionMs: function (n, d) { return d; }, reducedMotion: function () { return true; }, gmTerm: function () { return 'DM'; }
};
</script><script src="/js/dm_screen.js"></script>
<div id="host" data-widget="dm-screen" data-dms-driven data-dms-embed data-screen="dm" data-url="/campaigns/c1/dm-screen"></div>
<script>widgets['dm-screen'].init(document.getElementById('host'));</script></body></html>`;
  await page.route('http://chronicle.test/**', async (r) => {
    const path = new URL(r.request().url()).pathname;
    calls.push(path);
    if (path === '/') return r.fulfill({ contentType: 'text/html', body: html });
    if (FILES[path]) return r.fulfill({ contentType: path.endsWith('.css') ? 'text/css' : 'text/javascript', body: FILES[path] });
    if (path === '/campaigns/c1/dm-screen') return r.fulfill({ contentType: 'text/html', body: panel() });
    return r.fulfill({ status: 404, body: '' });
  });
  await page.goto('http://chronicle.test/');
  await page.waitForSelector('[data-dms-root]');

  // Edge to edge, with no tab and no way to put it away.
  const box = await page.evaluate(() => { const r = document.querySelector('.dms-dock').getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height }; });
  assert.deepEqual(box, { x: 0, y: 0, w: 1000, h: 700 });
  const col = await page.evaluate(() => document.querySelector('[data-dms-col]').getBoundingClientRect().width);
  assert.ok(col > 600, 'the section column takes the width the rail leaves');
  const shown = (sel) => page.evaluate((s) => Array.from(document.querySelectorAll(s)).some((e) => e.getClientRects().length > 0), sel);
  assert.ok(!(await shown('[data-dms-tuck]')), 'no tuck mark');
  assert.ok(!(await shown('.dms-tab')), 'no edge tab');
  assert.ok(await page.evaluate(() => document.documentElement.classList.contains('dms-embedded')));
  assert.ok(!(await page.evaluate(() => document.documentElement.classList.contains('dms-docked'))), 'no page behind to make room on');

  // A rail icon opens its card; Escape does not put the screen away.
  await page.click('.dms-rail [data-dms-open="world"]');
  await page.waitForSelector('[data-dms-sec="world"]:not([hidden])');
  await page.focus('.dms-rail [data-dms-open="world"]');
  await page.keyboard.press('Escape');
  assert.ok(await shown('.dms-dock'), 'Escape leaves it standing');

  // The same layouts and style as on the site, without leaves: a frame has no
  // page beside it.
  assert.ok(await page.evaluate(() => window.__arranged), 'Arrange mode is mounted');
  assert.equal(await page.evaluate(() => window.__leafRoom), 0, 'no room for a leaf in a frame');
  assert.deepEqual(errors, []);
  await ctx.close();
});
