// dm_sizes_browser.test.mjs: the new DM Screen's three sizes
// (static/js/widgets/dm_sizes.js, switched on by dm_screen.js). First its
// plain rules, then the real scripts and styles in a browser against a small
// fake server. It pins: off, none of it is fetched; on, the cards move into
// the side, the bar and the full screen; going back leaves every card home
// and nothing of it on the page; a fault brings the old screen back with one
// line; the bar fills itself, from a template or by hand; the panel drags
// loose and back; Escape closes the nearest thing; a phone keeps its lines.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const Z = createRequire(import.meta.url)(join(root, 'static/js/widgets/dm_sizes.js'));

test('a kept choice is read in one shape, whatever was stored', () => {
  const fresh = Z.cleanChoice(null);
  assert.deepEqual([fresh.size, fresh.full, fresh.fill, fresh.pos], ['side', 'dial', 'auto', null]);
  const odd = Z.cleanChoice({ size: 'huge', last: 'full', full: 'x', bar: ['party', 'party', '<b>', 4], pos: { x: 'a' } });
  assert.deepEqual([odd.size, odd.last, odd.full, odd.bar, odd.pos], ['side', 'side', 'dial', ['party'], null]);
});

test('the order keeps new cards at the end and moves one place at a time', () => {
  assert.deepEqual(Z.ordered(['a', 'b', 'c'], ['c', 'gone']), ['c', 'a', 'b']);
  assert.deepEqual(Z.moved(['a', 'b', 'c'], 'c', -1), ['a', 'c', 'b']);
  assert.deepEqual(Z.moved(['a', 'b'], 'a', -1), ['a', 'b']);
});

test('the bar fills itself, from a template or by hand, with only what there is', () => {
  const all = () => true;
  assert.deepEqual(Z.barPieces(Z.cleanChoice({}), 'dm', all), Z.AUTO.dm.slice(0, Z.barPieces(Z.cleanChoice({}), 'dm', all).length));
  assert.deepEqual(Z.barPieces(Z.cleanChoice({ fill: 'tpl', tpl: 1 }), 'dm', all), Z.TEMPLATES.dm[1][1]);
  assert.deepEqual(Z.barPieces(Z.cleanChoice({ fill: 'hand', bar: ['notes', 'rules'] }), 'dm', (id) => id !== 'rules'), ['notes']);
  // Filling itself, what was added always shows and what was taken off never does.
  const own = Z.barPieces(Z.cleanChoice({ keep: ['notes'], never: [Z.AUTO.dm[0]] }), 'dm', all);
  assert.ok(own.includes('notes') && !own.includes(Z.AUTO.dm[0]) && own.length === 6, own.join());
});

test('the Horizon has a column for every card, known or not', () => {
  const at = Z.columns('dm', ['rules', 'decks', 'brand-new']);
  assert.deepEqual([at.rules, at.decks, at['brand-new']], [{ set: 'now', col: 3 }, { set: 'play', col: 1 }, { set: 'world', col: 4 }]);
});

test('whoever has the least left, and what a line has left', () => {
  assert.equal(Z.worst([{ id: 1, pct: 100 }, { id: 2, pct: null }]), null);
  assert.equal(Z.worst([{ id: 1, pct: 80 }, { id: 2, pct: 43 }]).id, 2);
  assert.equal(Z.lineLeft({ max: null, hp: [3] }), null);
  assert.equal(Z.lineLeft({ max: 10, hp: [10, 0], pool: null }), 50);
  assert.equal(Z.lineLeft({ max: 10, hp: [null, null], pool: 5 }), 25);
});

test('faces stand evenly round the dial, four at its corners', () => {
  const four = Z.places(4);
  four.forEach((p) => assert.ok(Math.abs(Math.abs(p.x) - 0.707) < 0.002 && Math.abs(Math.abs(p.y) - 0.707) < 0.002));
  assert.equal(new Set(Z.places(9).map((p) => p.x + ',' + p.y)).size, 9);
});

// ---- In a browser -----------------------------------------------------

function dockCSS() {
  const css = read('static/css/input.css');
  const from = css.indexOf('/* DM Screen (internal/plugins/dmscreen'), to = css.indexOf('/* ---- Pictures inside editor text');
  if (from < 0 || to < from) throw new Error('the DM Screen rules moved in input.css');
  return css.slice(from, to);
}
const FILES = {
  '/js/dm_screen.js': read('static/js/widgets/dm_screen.js'), '/js/dm_sizes.js': read('static/js/widgets/dm_sizes.js'),
  '/css/dock.css': dockCSS(), '/css/dm_sizes.css': read('static/css/dm_sizes.css'),
};
const TOKENS = `:root { --color-text-primary: #1b1b1f; --color-card-bg: #fff; --color-accent: #2563eb; --surface-text: #1b1b1f; --surface-text-muted: #555; --surface-raised: #fff; --surface-alt: #eee; --surface-border: #d4d4da;
  --color-ok-rgb: 22 163 74; --color-warn-rgb: 217 119 6; --dur-micro: 120ms; --dur-standard: 200ms; --elev-dragged: 0 12px 28px rgb(0 0 0 / .3); }
  *, *::before, *::after { box-sizing: border-box; } body { margin: 0; font: 16px/1.4 system-ui, sans-serif; } [hidden] { display: none !important; } button { border: 0; background: none; padding: 0; }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }`;
const CARDS = [['world', 'World'], ['party', 'Party'], ['rules', 'Rules'], ['notes', 'Notes'], ['decks', 'Card decks'], ['reveal', 'Reveal']];
const hero = (id, name, now, max) => `<div class="dms-hero" data-dms-hero="${id}" data-portrait=""><button type="button" class="dms-hrow" aria-expanded="false" data-dms-hrow><span class="dms-hero-name">${name}</span><span class="dms-mini"><span class="dms-bar"><span class="${now * 2 < max ? 'dms-low' : ''}" style="width:${Math.round(now * 100 / max)}%"></span></span><span class="dms-num"><span class="sr-only">Stamina </span>${now}/${max}</span></span><span class="dms-chips"></span><span class="dms-chev">v</span></button><div class="dms-hmore"><div class="dms-hin">more</div></div></div>`;

function panel() {
  const body = {
    world: '<div data-step-row><button type="button" data-step="h1">+1 hour</button></div>',
    party: '<div class="dms-partywrap"><div class="dms-party" data-dms-party>' + hero('h1', 'Brannoc', 61, 78) + hero('h2', 'Ilse', 22, 51) + '</div><span class="dms-more" data-dms-more hidden></span></div>',
    notes: '<textarea class="dms-notes"></textarea>',
  };
  const cards = CARDS.map(([id, t]) => `<section class="dms-sec" data-dms-sec="${id}" aria-labelledby="dms-h-${id}" hidden><header class="dms-sec-h"><span class="dms-sec-grip" data-dms-grip></span>
<button type="button" class="dms-sec-t" data-dms-fold aria-expanded="true"><span id="dms-h-${id}">${t}</span><span class="dms-sec-sum">about ${t}</span></button><button type="button" class="dms-ic dms-sec-x" data-dms-shut>x</button></header><div class="dms-sec-b">${body[id] || '<p>' + t + ' words</p>'}</div></section>`).join('');
  return `<div class="dms" data-dms-root data-campaign="c1" data-calendar="k1" data-date="9 Frostfall" data-time="18:10" data-weather="Storm"><nav class="dms-rail"><button type="button" class="dms-ic" data-dms-tuck>&gt;</button>${CARDS.map(([id, t]) => `<button type="button" class="dms-ic" data-dms-open="${id}" aria-pressed="false">${t}</button>`).join('')}</nav>
<div class="dms-col" data-dms-col><div class="dms-colhead"><span class="dms-count" data-dms-count></span><button type="button" class="dms-quiet" data-dms-closeall>Close all</button></div>
<p class="dms-empty" data-dms-empty hidden>Pick a section.</p><div class="dms-cards" data-dms-cards>${cards}</div></div></div>`;
}

let browser;
after(async () => { if (browser) await browser.close(); });

async function open(opts = {}) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: opts.width || 1400, height: 800 } });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  page.calls = [];
  page.threw = [];
  page.logged = [];
  page.on('console', (m) => { if (m.type() === 'error') page.logged.push(m.text()); });
  page.on('pageerror', (e) => page.threw.push(String(e)));
  const body = `<!doctype html><html data-motion="off"><head><meta charset="utf-8"><style>${TOKENS}</style><link rel="stylesheet" href="/css/dock.css"></head><body>
<header id="app-topbar" style="height:56px"><div data-widget="dm-screen" data-url="/campaigns/c1/dm-screen" data-sizes-src="/js/dm_sizes.js" data-sizes-css="/css/dm_sizes.css"><button type="button" data-dms-toggle aria-expanded="false">Screen</button></div></header><main id="main-content">The page</main>
<script>
var widgets = {}; window.__notes = []; window.__on = 0;
['addEventListener', 'removeEventListener'].forEach(function (m, i) { [window, document].forEach(function (t) { var was = t[m]; t[m] = function () { window.__on += i ? -1 : 1; return was.apply(this, arguments); }; }); });
window.Chronicle = {
  register: function (n, d) { widgets[n] = d; }, mountWidgets: function () {}, destroyWidget: function () {},
  escapeHtml: function (s) { return String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;'); },
  apiFetch: function (u, o) { return fetch(u, o); }, notify: function (m, k) { window.__notes.push(k + ': ' + m); },
  motionMs: function (n, d) { return d; }, reducedMotion: function () { return true; }, gmTerm: function () { return 'DM'; }
};
</script><script src="/js/dm_screen.js"></script><script>widgets['dm-screen'].init(document.querySelector('[data-widget="dm-screen"]'));</script></body></html>`;
  await page.route('http://chronicle.test/**', (r) => {
    const path = new URL(r.request().url()).pathname;
    page.calls.push(path);
    if (path === '/') return r.fulfill({ contentType: 'text/html', body });
    if (FILES[path]) return r.fulfill({ contentType: path.endsWith('.css') ? 'text/css' : 'text/javascript', body: opts.files && opts.files[path] || FILES[path] });
    if (path === '/campaigns/c1/dm-screen') return r.fulfill({ contentType: 'text/html', body: panel() });
    return r.fulfill({ status: 404, body: '' });
  });
  await page.goto('http://chronicle.test/');
  await page.click('[data-dms-toggle]');
  await page.waitForSelector('[data-dms-sec]', { state: 'attached' });
  page.done = async () => { await ctx.close(); assert.deepEqual(page.threw, [], 'the page threw'); };
  return page;
}
const turnOn = (page) => page.waitForSelector('.dmz-rows .dmz-row');
const FAILS = { '/js/dm_sizes.js': 'throw new Error("no")' };
const size = (page) => page.getAttribute('html', 'data-dmz');
const tool = (page, id) => page.click(`.dmz-tools:visible [data-z="${id}"]`);
const pieces = (page) => page.$$eval('.dmz-faces .dmz-pc', (l) => l.filter((b) => !b.hidden).map((b) => b.getAttribute('data-z').slice(3)));
// left is everything the new screen could leave behind.
const left = (page) => page.evaluate(() => ({
  frame: document.querySelectorAll('.dmz, .dmz-face, .header-sky').length,
  html: [...document.documentElement.attributes].map((a) => a.name).filter((n) => n.startsWith('data-dmz')).length + (document.documentElement.getAttribute('style') || '').includes('dmz'),
  dock: [...document.querySelector('.dms-dock').attributes].map((a) => a.name).filter((n) => n.startsWith('data-dmz')).length,
  home: [...document.querySelectorAll('[data-dms-cards] > [data-dms-sec]')].map((s) => s.getAttribute('data-dms-sec')),
}));

test('it is the only screen: no way back to press, and an old choice is not read', { skip }, async () => {
  const page = await open();
  await turnOn(page);
  assert.equal(await size(page), 'side');
  assert.equal(await page.isVisible('.dms-col'), false);
  assert.ok(await page.isVisible('[data-part="main"] [data-dms-hero="h2"]'), 'the party has its own place');
  // A card asked for by the page lands in it, tucked or out.
  await page.click('[data-dms-tuck]:visible');
  await page.waitForFunction(() => !document.documentElement.classList.contains('dms-docked'));
  await page.evaluate(() => document.dispatchEvent(new CustomEvent('chronicle:dms-show', { detail: { section: 'rules' } })));
  await page.waitForSelector('.dmz-pop [data-dms-sec="rules"]', { state: 'visible' });
  await tool(page, 'edit');
  for (const to of ['size:full', 'size:side']) {
    await tool(page, to);
    assert.equal(await page.getByText(/old screen|new screen/i).count(), 0);
  }
  // Someone who went back to the old screen while that was offered.
  await page.evaluate(() => localStorage.setItem('chronicle.dms.new.c1', 'false'));
  await page.reload();
  await turnOn(page);
  await page.done();
});

test('tucked away, the new screen is not fetched until it is brought out', { skip }, async () => {
  const page = await open();
  await page.waitForSelector('.dmz-rows .dmz-row');
  await page.click('[data-dms-tuck]:visible');
  await page.waitForFunction(() => !document.documentElement.classList.contains('dms-docked'));
  page.calls.length = 0;
  await page.reload();
  await page.waitForSelector('[data-dms-sec]', { state: 'attached' });
  assert.equal(page.calls.some((p) => p.includes('dm_sizes')), false);
  await page.evaluate(() => { window.__old = 0; new MutationObserver(() => { const c = document.querySelector('.dms-col'); if (c && c.offsetParent) window.__old += 1; }).observe(document.body, { childList: true, subtree: true, attributes: true }); });
  await page.click('[data-dms-toggle]');
  await page.waitForSelector('.dmz-rows .dmz-row');
  assert.equal(await page.evaluate(() => window.__old), 0, 'the old screen showed first');
  await page.done();
});

test('a fault puts the old screen in its place, whole and without a word, for this page only', { skip }, async () => {
  // What the old screen looks like when the new one never arrived.
  const plain = await open({ files: FAILS });
  await plain.waitForSelector('.dms-col', { state: 'visible' });
  assert.deepEqual(await plain.evaluate(() => window.__notes), []);
  const before = await left(plain), heard = await plain.evaluate(() => window.__on);
  // It stays usable, and doesn't keep asking for the file.
  const asked = plain.calls.length;
  await plain.click('[data-dms-tuck]:visible');
  await plain.waitForFunction(() => !document.documentElement.classList.contains('dms-docked'));
  await plain.click('[data-dms-toggle]');
  await plain.waitForSelector('.dms-col', { state: 'visible' });
  assert.equal(plain.calls.slice(asked).some((p) => p.includes('dm_sizes')), false);
  plain.threw.length = 0;
  await plain.done();

  const page = await open();
  await turnOn(page);
  for (const to of ['size:bar', 'size:full', 'size:side']) await tool(page, to);
  await page.evaluate(() => {
    const r = document.querySelector('[data-dms-root]');
    r.querySelectorAll = () => { delete r.querySelectorAll; throw new Error('broken'); };
  });
  await tool(page, 'size:bar');
  await page.waitForSelector('.dms-col', { state: 'visible' });
  assert.deepEqual(await page.evaluate(() => window.__notes), []);
  assert.ok(page.logged.some((l) => l.includes('the new screen stopped')), 'it is logged');
  assert.deepEqual(await left(page), before);
  assert.equal(await page.evaluate(() => window.__on), heard, 'a listener stayed on');
  page.threw.length = 0;
  await page.reload();
  await page.waitForSelector('.dmz-strip');
  await page.done();
});

test('the bar: who is hurt, a fold-out under its piece, a template, and by hand', { skip }, async () => {
  const page = await open();
  await turnOn(page);
  await tool(page, 'size:bar');
  const auto = await pieces(page);
  assert.ok(auto.includes('hurt') && auto.includes('world'), auto.join());
  assert.match(await page.innerText('.dmz-pc[data-z="pc:hurt"]'), /Ilse\s*22\/51/);
  await page.click('.dmz-pc[data-z="pc:hurt"]');
  assert.ok(await page.isVisible('.dmz-pop [data-dms-sec="party"]'));
  const room = await page.evaluate(() => { const p = document.querySelector('.dmz-pop').getBoundingClientRect(); return p.left >= 0 && p.right <= innerWidth && p.bottom <= innerHeight; });
  assert.ok(room, 'the fold-out stays in the window');
  // A press on the page puts it away.
  await page.mouse.click(300, 700);
  assert.equal(await page.isVisible('.dmz-pop'), false);
  // Edit: a cross takes a piece off for good, and the bar still fills itself.
  await tool(page, 'edit');
  await page.click('.dmz-strip [data-z="rm:hurt"]');
  assert.equal((await page.$$eval('.dmz-strip [data-z^="rm:"]', (l) => l.map((b) => b.getAttribute('data-z')))).includes('rm:hurt'), false);
  await page.click('.dmz-pop [data-z="add:party"]');
  await tool(page, 'edit');
  assert.ok((await pieces(page)).includes('party'));
  await page.reload();
  await page.waitForSelector('.dmz-strip');
  const kept = await pieces(page);
  assert.ok(kept.includes('party') && !kept.includes('hurt'), 'kept after a reload: ' + kept.join());
  await page.done();
});

test('hiding and ordering panels, and what Escape closes', { skip }, async () => {
  const page = await open();
  await turnOn(page);
  const rows = () => page.$$eval('.dmz-row', (l) => l.map((b) => b.getAttribute('data-z').slice(4)));
  await tool(page, 'edit');
  await page.click('.dmz-rows [data-z="hide:decks"]');
  await page.focus('[data-z="grip:notes"]');
  for (let i = 0; i < 2; i++) await page.keyboard.press('ArrowUp');
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('data-z')), 'grip:notes');
  // The same grip drags: the rules go to the top.
  const grip = await page.locator('[data-z="grip:rules"]').boundingBox(), first = await page.locator('.dmz-row.is-ed').first().boundingBox();
  await page.mouse.move(grip.x + 8, grip.y + 8);
  await page.mouse.down();
  await page.mouse.move(first.x + 20, first.y + 4, { steps: 6 });
  await page.mouse.up();
  assert.equal(await page.locator('.dmz-row.is-ed').first().getAttribute('data-ed'), 'rules');
  await tool(page, 'edit');
  const now = await rows();
  assert.ok(now.indexOf('rules') < now.indexOf('notes') && !now.includes('decks'), now.join());
  // Words typed in a fold-out are never lost to a press on the page.
  await page.click('.dmz-row[data-z="row:notes"]');
  await page.fill('.dmz-pop .dms-notes', 'the bell');
  await page.mouse.click(200, 500);
  assert.ok(await page.isVisible('.dmz-pop .dms-notes'));
  await page.focus('.dmz-pop .dms-notes');
  await page.keyboard.press('Escape');
  assert.equal(await page.isVisible('.dmz-pop'), false);
  await tool(page, 'size:full');
  assert.equal(await size(page), 'full');
  assert.equal(await page.locator('.dmz-ring .dmz-p').count(), 2);
  // Four tabs of its own, and the rest under More, which adds one as a tab.
  const tabs = () => page.$$eval('.dmz-tabs [role="tab"]', (l) => l.map((b) => b.getAttribute('data-z').slice(4)));
  const four = await tabs();
  assert.ok(four.length <= 4 && four.includes('rules') && four.includes('notes'), four.join());
  await page.click('.dmz-tabs [data-z="tabs"]');
  const more = page.locator('.dmz-pop .dmz-row').first(), id = (await more.getAttribute('data-z')).slice(3);
  await more.click();
  assert.ok((await tabs()).includes(id));
  assert.ok(await page.isVisible(`.dmz-right [data-dms-sec="${id}"]`));
  await page.keyboard.press('Escape');
  assert.equal(await size(page), 'side');
  await page.done();
});

test('the panel drags loose by its date and goes back at the edge', { skip }, async () => {
  const page = await open();
  await turnOn(page);
  const drag = async (toX, toY) => {
    const b = await page.locator('.dmz-head').boundingBox();
    await page.mouse.move(b.x + 40, b.y + 80);
    await page.mouse.down();
    await page.mouse.move(b.x + 60, b.y + 90);
    await page.mouse.move(toX, toY, { steps: 4 });
    await page.mouse.up();
  };
  await drag(500, 300);
  assert.equal(await size(page), 'win');
  const at = await page.locator('.dms-dock').boundingBox();
  assert.ok(at.x > 380 && at.x < 520, 'it stays where it was let go: ' + at.x);
  // A smaller window never leaves it outside.
  await page.setViewportSize({ width: 760, height: 500 });
  await page.waitForFunction(() => document.querySelector('.dms-dock').getBoundingClientRect().right <= innerWidth);
  await page.setViewportSize({ width: 1400, height: 800 });
  await drag(1396, 300);
  assert.equal(await size(page), 'side');
  await page.done();
});

test('on a phone it is one list over the page, and a card covers the list', { skip }, async () => {
  const page = await open({ width: 390 });
  await turnOn(page);
  assert.equal(await size(page), 'phone');
  assert.equal(await page.isVisible('.dms-col'), false);
  const box = (sel) => page.locator(sel).boundingBox();
  assert.equal((await box('.dms-dock')).width, 390);
  assert.equal(await page.locator('.dmz-tools [data-z^="size:"]').count(), 0, 'no other size to pick');
  for (const b of await page.$$eval('.dmz-rows .dmz-row, .dmz-tools button', (l) => l.map((x) => x.getBoundingClientRect().height))) assert.ok(b >= 44, 'a target is ' + b + 'px high');
  await page.click('.dmz-row[data-z="row:notes"]');
  await page.fill('.dmz-pop .dms-notes', 'the bell');
  assert.deepEqual(await box('.dmz-pop'), await box('.dms-dock'));
  await page.click('.dmz-pop [data-z="close"]');
  assert.equal(await page.isVisible('.dmz-pop'), false);
  await tool(page, 'edit');
  await page.click('.dmz-rows [data-z="hide:decks"]');
  await tool(page, 'edit');
  assert.equal(await page.locator('.dmz-row[data-z="row:decks"]').count(), 0);
  // The same window made wide gets the computer's size back, and a narrow one
  // that fails gets the named lines.
  await page.setViewportSize({ width: 1400, height: 800 });
  await page.waitForFunction(() => document.documentElement.getAttribute('data-dmz') === 'side');
  await page.done();
  const plain = await open({ width: 390, files: FAILS });
  await plain.waitForSelector('.dms-sec-t', { state: 'visible' });
  assert.equal(await plain.isVisible('.dms-rail'), false, 'a phone has lines, not the icon bar');
  plain.threw.length = 0;
  await plain.done();
});
