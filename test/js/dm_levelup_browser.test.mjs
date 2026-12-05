// dm_levelup_browser.test.mjs: the party card's level-up fold on the DM Screen
// (static/js/widgets/dm_levelup.js with dm_screen.js), in a real browser. The
// panel is the real Go-rendered one, dumped by TestDumpLevelUpPanelForBrowser;
// the dock's own rules are cut from input.css; a small fake server answers the
// panel fetch and the start post, and a stand-in htmx redraws the panel the way
// the dms-refresh trigger does. It pins: the button, its line and the pills;
// the fold opening and shutting; one hero's own "Level up" ticking only that
// hero; the draft (open fold, ticks, typed extras) surviving a redraw; the
// start post's body (a target per hero); a hero ahead of the party levelled
// alone; the per-hero "To level" field; the self-serve draft rules and the
// draft's per-campaign key; the game-night entry with no fold; and a refused
// start saying why without posting; and an open night's pills and line, with
// "Take it back" posting that hero's own withdraw url; and a waiting level-up's
// row (Allow a button posting its own url, Change a quiet word that reveals a
// note field whose keys stay inside it, Send posting the note).

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, mkdtempSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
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

function panelHTML(mode) {
  const out = join(mkdtempSync(join(tmpdir(), 'dms-lu-')), 'panel.html');
  const [run, envName] = mode === 'groups'
    ? ['^TestDumpLevelUpGroupsPanelForBrowser$', 'DMS_LEVELUP_GROUPS_OUT']
    : mode === 'waiting'
    ? ['^TestDumpLevelUpWaitingPanelForBrowser$', 'DMS_LEVELUP_WAITING_OUT']
    : mode
      ? ['^TestDumpLevelUpOfferedPanelForBrowser$', 'DMS_LEVELUP_OFFERED_OUT']
      : ['^TestDumpLevelUpPanelForBrowser$', 'DMS_LEVELUP_OUT'];
  execFileSync('go', ['test', './internal/plugins/dmscreen', '-run', run, '-count=1'],
    { cwd: root, env: { ...process.env, [envName]: out }, stdio: 'pipe' });
  return readFileSync(out, 'utf8');
}

const TOKENS = `:root { --color-text-primary: #1b1b1f; --color-text-secondary: #444; --color-card-bg: #fff; --color-accent: #2563eb;
  --surface-overlay: rgb(6 7 11 / .55); --surface-text: #1b1b1f; --surface-text-muted: #555; --surface-raised: #f1f1f4; --surface-border: #d4d4da;
  --color-ok-rgb: 22 163 74; --color-warn-rgb: 217 119 6;
  --dur-instant: 80ms; --dur-micro: 120ms; --dur-everyday: 120ms; --dur-standard: 200ms; --dur-large: 280ms; --dur-slide: 360ms; --ease-out: cubic-bezier(0.16, 1, 0.3, 1); --ease-in: cubic-bezier(0.4, 0, 1, 1); }
  *, *::before, *::after { box-sizing: border-box; } body { margin: 0; font: 16px/1.4 system-ui, sans-serif; background: #fafafa; } [hidden] { display: none !important; }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }`;

let browser;
after(async () => { if (browser) await browser.close(); });

async function open(srv) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext(srv.touch
    ? { viewport: { width: 1400, height: 1000 }, hasTouch: true }
    : { viewport: { width: 1400, height: 1000 } });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  const files = {
    '/js/dm_levelup.js': read('static/js/widgets/dm_levelup.js'),
    '/js/dm_layout.js': read('static/js/widgets/dm_layout.js'),
    '/js/dm_arrange.js': read('static/js/widgets/dm_arrange.js'),
    '/js/dm_screen.js': read('static/js/widgets/dm_screen.js'),
    '/css/dock.css': dockCSS(),
  };
  const body = `<!doctype html><html data-motion="off"><head><meta charset="utf-8"><style>${TOKENS}</style>
<link rel="stylesheet" href="/css/dock.css"></head><body>
<header id="app-topbar" style="height:56px"><div data-widget="dm-screen" data-tb-tool="dms" data-url="/campaigns/c1/dm-screen"><button type="button" data-dms-toggle aria-expanded="false">Screen</button></div></header>
<main id="main-content"></main>
<script>
var widgets = {};
window.__notes = []; window.__swaps = 0;
window.Chronicle = {
  register: function (n, d) { widgets[n] = d; },
  mountWidgets: function () {}, destroyWidget: function () {},
  escapeHtml: function (s) { return String(s); },
  apiFetch: function (u, o) { o = o || {}; return fetch(u, { method: o.method, headers: { 'Content-Type': 'application/json' }, body: o.body && typeof o.body === 'object' ? JSON.stringify(o.body) : o.body }); },
  notify: function (m, k) { window.__notes.push(k + ': ' + m); }, motionMs: function (n, d) { return d; }, reducedMotion: function () { return true; }, gmTerm: function () { return 'DM'; }
};
// The real panel redraws itself on dms-refresh; this does the same swap.
window.htmx = {
  process: function () {},
  trigger: function (el, name) {
    if (name !== 'dms-refresh') return;
    fetch('/campaigns/c1/dm-screen').then(function (r) { return r.text(); }).then(function (html) {
      var old = document.querySelector('[data-dms-root]'), t = document.createElement('div');
      t.innerHTML = html;
      var n = t.firstElementChild;
      old.replaceWith(n);
      window.__swaps++;
      n.dispatchEvent(new CustomEvent('htmx:afterSettle', { bubbles: true }));
    });
  }
};
</script><script src="/js/dm_levelup.js"></script><script src="/js/dm_layout.js"></script><script src="/js/dm_arrange.js"></script><script src="/js/dm_screen.js"></script>
<script>widgets['dm-screen'].init(document.querySelector('[data-widget="dm-screen"]'));</script></body></html>`;
  await page.route('http://chronicle.test/**', async (r) => {
    const req = r.request();
    const path = new URL(req.url()).pathname;
    srv.calls.push(req.method() + ' ' + path);
    if (path === '/') return r.fulfill({ contentType: 'text/html', body });
    if (files[path]) return r.fulfill({ contentType: path.endsWith('.css') ? 'text/css' : 'text/javascript', body: files[path] });
    if (path === '/campaigns/c1/dm-screen') return r.fulfill({ contentType: 'text/html', body: srv.panel });
    if (path === '/campaigns/c1/dm-screen/level-ups' && req.method() === 'POST') {
      srv.posts.push(JSON.parse(req.postData()));
      return r.fulfill({ status: 204, body: '' });
    }
    if (path.startsWith('/campaigns/c1/dm-screen/level-ups/') && path.endsWith('/withdraw') && req.method() === 'POST') {
      srv.withdraws = srv.withdraws || [];
      srv.withdraws.push(path);
      if (srv.afterWithdraw) srv.panel = srv.afterWithdraw;
      return r.fulfill({ status: 204, body: '' });
    }
    // The Director's Allow and Change on a waiting level-up.
    if (path.startsWith('/campaigns/c1/dm-screen/level-ups/') && (path.endsWith('/allow') || path.endsWith('/change')) && req.method() === 'POST') {
      srv.reviews = srv.reviews || [];
      srv.reviews.push({ path, body: req.postData() });
      if (srv.reviewAbort) return r.abort();
      if (srv.reviewFail) return r.fulfill({ status: srv.reviewFail, contentType: 'application/json', body: JSON.stringify({ message: 'The server stumbled.' }) });
      if (srv.reviewRefuse) return r.fulfill({ status: 409, contentType: 'application/json', body: JSON.stringify({ message: srv.reviewRefuse }) });
      if (srv.afterReview) srv.panel = srv.afterReview;
      return r.fulfill({ status: 204, body: '' });
    }
    // The campaign's player groups (campaigns plugin).
    if (path === '/campaigns/c1/player-groups' || path.startsWith('/campaigns/c1/player-groups/')) {
      srv.groupCalls = srv.groupCalls || [];
      const body = req.postData() ? JSON.parse(req.postData()) : null;
      srv.groupCalls.push({ method: req.method(), path, body });
      const id = path.split('/')[4];
      const list = srv.groups = srv.groups || [];
      const json = (status, o) => r.fulfill({ status, contentType: 'application/json', body: JSON.stringify(o) });
      if (srv.groupFail) return json(srv.groupFail, { message: srv.groupFailMsg || 'No.' });
      // Like the server, a read names only the people still in the campaign.
      if (req.method() === 'GET') {
        const here = srv.members;
        return json(200, { groups: here ? list.map((x) => ({ ...x, userIds: x.userIds.filter((u) => here.includes(u)) })) : list });
      }
      if (req.method() === 'POST') {
        const g = { id: 'g' + (list.length + 2), name: body.name, userIds: body.userIds || [] };
        list.push(g);
        return json(201, g);
      }
      const g = list.find((x) => x.id === id);
      if (!g) return json(404, { message: 'gone' });
      if (req.method() === 'PUT') {
        if ('name' in body) g.name = body.name;
        if ('userIds' in body) g.userIds = body.userIds || [];
        return json(200, g);
      }
      srv.groups = list.filter((x) => x.id !== id);
      return r.fulfill({ status: 204, body: '' });
    }
    if (path.startsWith('/campaigns/c1/screen-prefs')) return r.fulfill({ status: 404, body: '' });
    return r.fulfill({ status: 404, body: '' });
  });
  await page.goto('http://chronicle.test/');
  await page.click('[data-dms-toggle]');
  await page.waitForSelector('[data-dms-sec="party"]:not([hidden])');
  page.done = async () => { await ctx.close(); assert.deepEqual(errors, [], 'the page threw'); };
  return page;
}

const visible = (page, sel) => page.evaluate((s) => { const e = document.querySelector(s); return !!e && e.getClientRects().length > 0; }, sel);
// Picks an option of the first extra's audience picker with the pointer.
async function choose(page, label) {
  await page.click('[data-lu-aud]');
  await page.click('[data-lu-list] [role="option"]:has-text("' + label + '")');
}

const FOLD = '[data-dms-sec="party"] [data-dms-lu]';

test('level-up: the button, its line and the pills', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  assert.equal(await page.textContent('[data-dms-sec="party"] .dms-lu-go'), 'Level up the party');
  assert.match(await page.textContent('[data-dms-sec="party"] .dms-lu-line'), /2 of 4 heroes are ready for level 4\./);
  assert.equal(await page.locator('[data-dms-sec="party"] .dms-lu-pill').count(), 2);
  assert.ok(!(await visible(page, FOLD)), 'the fold starts shut');
  await page.done();
});

test('level-up: the fold opens inside the card, with a leading accent edge, and shuts again', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  assert.ok(await visible(page, FOLD));
  assert.equal(await page.getAttribute('[data-dms-sec="party"] [data-dms-lu-open]', 'aria-expanded'), 'true');
  const edge = await page.evaluate((s) => { const cs = getComputedStyle(document.querySelector(s)); return { w: cs.borderInlineStartWidth, other: cs.borderInlineEndWidth, top: cs.borderTopWidth }; }, FOLD);
  assert.equal(edge.w, '2px');
  assert.equal(edge.other, '0px');
  assert.equal(edge.top, '0px');
  // It lives inside the Party card, not in a sheet laid over the page.
  assert.ok(await page.evaluate((s) => !!document.querySelector(s).closest('[data-dms-sec="party"] .dms-sec-b'), FOLD));
  const ticks = await page.evaluate(() => Array.from(document.querySelectorAll('[data-lu-hero]')).map((b) => b.getAttribute('data-lu-hero') + ':' + b.checked).join());
  assert.equal(ticks, 'h1:true,h2:false,h3:true,h4:true');
  assert.equal(await page.isChecked('[data-lu-check]'), true, 'check picks defaults on');
  assert.equal(await page.isChecked('[data-lu-self]'), false, 'self-serve defaults off');
  assert.ok(!(await page.textContent(FOLD)).includes('XP'));
  // The same button folds it shut; so does Close.
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  assert.ok(!(await visible(page, FOLD)));
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click(FOLD + ' .dms-lu-head .dms-quiet');
  assert.ok(!(await visible(page, FOLD)));
  await page.done();
});

test('level-up: a hero\'s own Level up ticks only that hero', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-hero]:nth-child(3) [data-dms-hrow]');
  await page.click('[data-dms-sec="party"] [data-lu-open-hero="h3"]');
  assert.ok(await visible(page, FOLD));
  const ticks = await page.evaluate(() => Array.from(document.querySelectorAll('[data-lu-hero]')).filter((b) => b.checked).map((b) => b.getAttribute('data-lu-hero')).join());
  assert.equal(ticks, 'h3');
  await page.done();
});

test('level-up: an open fold and what was typed survive a redraw', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-hero="h4"]'); // untick one
  await page.click('[data-lu-add]');
  await page.fill('[data-lu-name]', 'Stormglass Charm');
  await page.fill('[data-lu-desc]', 'Once per respite, reroll a power roll');
  await choose(page, 'Mira Quill');
  await page.click('[data-lu-check]'); // off
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.ok(await visible(page, FOLD), 'the fold is still open after the panel was swapped');
  assert.equal(await page.inputValue('[data-lu-name]'), 'Stormglass Charm');
  assert.equal(await page.inputValue('[data-lu-desc]'), 'Once per respite, reroll a power roll');
  assert.equal(await page.getAttribute('[data-lu-aud]', 'data-value'), 'u:p1');
  assert.match(await page.textContent('[data-lu-aud]'), /Offer it to\s+Mira Quill/);
  assert.equal(await page.isChecked('[data-lu-hero="h4"]'), false);
  assert.equal(await page.isChecked('[data-lu-check]'), false);
  // Closing it is the way out: the next redraw leaves it shut.
  await page.click(FOLD + ' .dms-lu-head .dms-quiet');
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 2);
  assert.ok(!(await visible(page, FOLD)));
  await page.done();
});

test('level-up: Start posts the picks and extras, then the fold is shut by the redraw', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-add]');
  await page.fill('[data-lu-name]', '  Charm ');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(srv.posts.length, 1);
  assert.deepEqual(srv.posts[0], {
    heroes: [{ id: 'h1', target: 4 }, { id: 'h3', target: 4 }, { id: 'h4', target: 2 }],
    extras: [{ name: 'Charm', description: '', audience: { kind: 'everyone' } }],
    checkPicks: true,
  });
  assert.ok(!('selfServe' in srv.posts[0]), 'an untouched switch is not sent');
  assert.ok(!(await visible(page, FOLD)));
  await page.done();
});

test('level-up: a changed self-serve switch is sent, and a refused start says why', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-self]');
  for (const id of ['h1', 'h3', 'h4']) await page.click(`[data-lu-hero="${id}"]`);
  await page.click('[data-lu-start]');
  assert.equal(srv.posts.length, 0, 'nothing is posted with nobody ticked');
  assert.match(await page.textContent('[data-lu-err]'), /Tick at least one hero/);
  await page.click('[data-lu-hero="h1"]');
  await page.click('[data-lu-add]');
  await page.fill('[data-lu-desc]', 'a description but no name');
  await page.click('[data-lu-start]');
  assert.equal(srv.posts.length, 0);
  assert.match(await page.textContent('[data-lu-err]'), /Give each extra a name/);
  await page.fill('[data-lu-name]', 'Boon');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(srv.posts[0].selfServe, true);
  assert.deepEqual(srv.posts[0].heroes, [{ id: 'h1', target: 4 }]);
  await page.done();
});

test('level-up: a hero ahead of the party can be levelled alone, to its own level plus one', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  // Tarn is level 4, at the party's target of 4.
  await page.click('[data-dms-sec="party"] [data-dms-hero]:nth-child(2) [data-dms-hrow]');
  await page.click('[data-dms-sec="party"] [data-lu-open-hero="h2"]');
  assert.equal(await page.inputValue('[data-lu-hero="h2"] >> xpath=ancestor::li >> [data-lu-target]'), '5');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(srv.posts.length, 1);
  assert.deepEqual(srv.posts[0].heroes, [{ id: 'h2', target: 5 }]);
  await page.done();
});

test('level-up: Set up reveals a To level field in the row, and a level below its minimum is refused', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  const li = '[data-lu-hero="h1"] >> xpath=ancestor::li';
  assert.ok(!(await visible(page, '[data-lu-row]:nth-child(1) [data-lu-to]')), 'the field starts folded');
  await page.click(li + ' >> [data-lu-setup]');
  assert.ok(await visible(page, '[data-lu-row]:nth-child(1) [data-lu-to]'));
  assert.equal(await page.getAttribute(li + ' >> [data-lu-target]', 'min'), '4');
  assert.equal(await page.getAttribute(li + ' >> [data-lu-setup]', 'aria-expanded'), 'true');
  assert.ok(!(await visible(page, '[data-lu-row]:nth-child(2) [data-lu-setup]')), 'an unticked row has no Set up');
  await page.fill(li + ' >> [data-lu-target]', '3');
  await page.click('[data-lu-start]');
  assert.equal(srv.posts.length, 0);
  assert.match(await page.textContent('[data-lu-err]'), /from 4 to 99/);
  await page.fill(li + ' >> [data-lu-target]', '6');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(srv.posts[0].heroes.find((h) => h.id === 'h1'), { id: 'h1', target: 6 });
  await page.done();
});

test('level-up: a typed target and its open field survive a redraw', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  const li = '[data-lu-hero="h1"] >> xpath=ancestor::li';
  await page.click(li + ' >> [data-lu-setup]');
  await page.fill(li + ' >> [data-lu-target]', '7');
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(await page.inputValue(li + ' >> [data-lu-target]'), '7');
  assert.ok(await visible(page, '[data-lu-row]:nth-child(1) [data-lu-to]'));
  await page.done();
});

test('level-up: the self-serve switch is restored only when the owner changed it, and only against the same setting', { skip }, async () => {
  const on = (html) => html.replace(' data-lu-self', ' checked data-lu-self');
  // An untouched switch must not carry its old value over a setting that
  // changed elsewhere in the meantime.
  let srv = { panel: panelHTML(), posts: [], calls: [] };
  let page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-add]'); // any draft, switch untouched
  srv.panel = on(srv.panel);
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.ok(await visible(page, FOLD));
  assert.equal(await page.isChecked('[data-lu-self]'), true, 'the setting as the server now has it');
  await page.fill('[data-lu-name]', 'Boon');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 2);
  assert.ok(!('selfServe' in srv.posts[0]), 'the campaign setting was never touched');
  await page.done();

  // A switch the owner flipped is kept across a redraw of the same setting.
  srv = { panel: panelHTML(), posts: [], calls: [] };
  page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-self]');
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(await page.isChecked('[data-lu-self]'), true);

  // But if the setting changed under it, the server's value stands.
  srv.panel = on(srv.panel);
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 2);
  assert.equal(await page.isChecked('[data-lu-self]'), true);
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 3);
  assert.ok(!('selfServe' in srv.posts[0]), 'a stale flip is not sent over a changed setting');
  await page.done();
});

test('level-up: one campaign\'s draft is never painted into another\'s fold', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-add]');
  await page.fill('[data-lu-name]', 'Stormglass Charm');
  srv.panel = srv.panel.replace('/campaigns/c1/dm-screen/level-ups', '/campaigns/c2/dm-screen/level-ups');
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.ok(!(await visible(page, FOLD)), 'the other campaign\'s fold stays shut');
  assert.equal(await page.locator('[data-lu-extra]').count(), 0);
  await page.done();
});

test('level-up: the game-night entry says so when the party card has no fold', { skip }, async () => {
  const srv = { panel: '', posts: [], calls: [] };
  srv.panel = panelHTML().split('data-dms-lu').join('data-x');
  const page = await open(srv);
  assert.equal(await page.evaluate(() => window.Chronicle.dmsLevelUp.fromNight()), true);
  await page.waitForFunction(() => window.__notes.length > 0);
  assert.deepEqual(await page.evaluate(() => window.__notes), ['info: No heroes in the party yet.']);
  await page.done();
});

test('level-up: an open night shows its pills and line, and Take it back posts that hero\'s own url', { skip }, async () => {
  const srv = { panel: panelHTML(true), afterWithdraw: panelHTML(false), posts: [], calls: [] };
  const page = await open(srv);
  assert.match(await page.textContent('[data-dms-sec="party"] .dms-lu-line'), /Level-up night is open for 2 heroes\.\s*$/);
  const pills = await page.locator('[data-dms-sec="party"] .dms-lu-pill').allTextContents();
  assert.deepEqual(pills.map((t) => t.trim()).sort(), ['Level 4 offered', 'Level 4 offered']);
  assert.equal(await page.locator('[data-lu-withdraw-url]').count(), 2);
  // Open Mira's row and take hers back.
  await page.click('[data-dms-sec="party"] [data-dms-hero]:has-text("Mira Quill") [data-dms-hrow]');
  await page.click('[data-lu-withdraw-url$="/lu-1/withdraw"]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(srv.withdraws, ['/campaigns/c1/dm-screen/level-ups/lu-1/withdraw']);
  assert.equal(srv.posts.length, 0, 'taking back never starts a night');
  assert.ok((await page.evaluate(() => window.__notes)).some((n) => /taken back/.test(n)));
  assert.equal(await page.locator('[data-lu-withdraw-url]').count(), 0, 'the redraw shows the true state');
  await page.done();
});

const WAIT = '[data-dms-waiting] [data-dms-lu-wait]';
const NOTE = WAIT + ' [data-dms-lu-note]';

test('waiting level-up: the row says what was chosen, with Allow as a button and Change as a quiet word', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), posts: [], calls: [] };
  const page = await open(srv);
  await page.waitForSelector(WAIT);
  assert.match(await page.textContent(WAIT + ' .dms-lu-wait-text'), /Wren Ashby chose Thunderhead and \+1 Reason for level 4, and took the extra Stormglass Charm/);
  const look = await page.evaluate((sel) => {
    const b = (t) => Array.from(document.querySelectorAll(sel + ' .dms-req-btns button')).find((e) => e.textContent.trim() === t);
    const w = (e) => getComputedStyle(e).borderTopWidth;
    return { allow: w(b('Allow')), change: w(b('Change')) };
  }, WAIT);
  assert.notEqual(look.allow, '0px', 'Allow is a real button');
  assert.equal(look.change, '0px', 'Change is a quiet word, not a bordered button');
  assert.ok(!(await visible(page, NOTE)), 'the note field starts folded away');
  await page.done();
});

test('waiting level-up: Allow posts that row\'s own url and the panel redraws without it', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), afterReview: panelHTML(true), posts: [], calls: [] };
  const page = await open(srv);
  await page.click(WAIT + ' .dms-req-yes');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(srv.reviews, [{ path: '/campaigns/c1/dm-screen/level-ups/lu-1/allow', body: null }]);
  assert.ok((await page.evaluate(() => window.__notes)).some((n) => /allowed/.test(n)));
  assert.equal(await page.locator(WAIT).count(), 0);
  await page.done();
});

test('waiting level-up: a refused Allow says why in words and still redraws', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), reviewRefuse: 'This hero is being levelled in Foundry right now.', posts: [], calls: [] };
  const page = await open(srv);
  await page.click(WAIT + ' .dms-req-yes');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(await page.evaluate(() => window.__notes), ['error: This hero is being levelled in Foundry right now.']);
  assert.equal(await page.locator(WAIT).count(), 1, 'the row stays: nothing was written');
  await page.done();
});

test('waiting level-up: Change reveals a note field, and Send posts the note', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), afterReview: panelHTML(true), posts: [], calls: [] };
  const page = await open(srv);
  await page.click(WAIT + ' .dms-quiet[aria-expanded]');
  assert.ok(await visible(page, NOTE));
  assert.equal(await page.getAttribute(WAIT + ' .dms-quiet[aria-expanded]', 'aria-expanded'), 'true');
  assert.equal(await page.evaluate(() => document.activeElement.className), 'dms-lu-note-in', 'the field takes focus');
  // An empty note posts nothing.
  await page.click(NOTE + ' [data-url]');
  assert.equal((srv.reviews || []).length, 0);
  await page.fill(NOTE + ' input', '  Pick another skill, please.  ');
  await page.click(NOTE + ' [data-url]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(srv.reviews.length, 1);
  assert.equal(srv.reviews[0].path, '/campaigns/c1/dm-screen/level-ups/lu-1/change');
  assert.deepEqual(JSON.parse(srv.reviews[0].body), { note: 'Pick another skill, please.' });
  await page.done();
});

test('waiting level-up: typing in the note never reaches a shortcut, Enter sends, Escape folds only the field', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), afterReview: panelHTML(true), posts: [], calls: [] };
  const page = await open(srv);
  await page.evaluate(() => { window.__keys = []; document.addEventListener('keydown', (e) => window.__keys.push(e.key)); });
  await page.click(WAIT + ' .dms-quiet[aria-expanded]');
  await page.keyboard.type('a?/');
  assert.equal(await page.inputValue(NOTE + ' input'), 'a?/');
  assert.deepEqual(await page.evaluate(() => window.__keys), [], 'no key typed in the field reaches the page');
  await page.keyboard.press('Escape');
  assert.ok(!(await visible(page, NOTE)), 'Escape folds the field');
  assert.equal(await page.getAttribute('[data-dms-toggle]', 'aria-expanded'), 'true', 'and does not tuck the screen away');
  assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), 'Change', 'focus returns to Change');
  await page.click(WAIT + ' .dms-quiet[aria-expanded]');
  await page.keyboard.type('Another skill');
  await page.keyboard.press('Enter');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(JSON.parse(srv.reviews[0].body), { note: 'a?/Another skill' });
  await page.done();
});

test('waiting level-up: a failed Send back keeps the typed note and says why, without redrawing', { skip }, async () => {
  for (const fail of [{ reviewFail: 500 }, { reviewAbort: true }]) {
    const srv = { panel: panelHTML('waiting'), ...fail, posts: [], calls: [] };
    const page = await open(srv);
    await page.click(WAIT + ' .dms-quiet[aria-expanded]');
    await page.fill(NOTE + ' input', 'Pick another skill, please.');
    await page.click(NOTE + ' [data-url]');
    await page.waitForFunction(() => window.__notes.length >= 1);
    const notes = await page.evaluate(() => window.__notes);
    assert.ok(/^error: /.test(notes[0]), JSON.stringify(fail) + ' says so: ' + notes);
    if (fail.reviewFail) assert.ok(/stumbled/.test(notes[0]), 'the server message is shown');
    assert.equal(await page.evaluate(() => window.__swaps || 0), 0, 'the panel is not redrawn');
    assert.equal(await page.inputValue(NOTE + ' input'), 'Pick another skill, please.', 'the note is kept');
    assert.ok(await visible(page, NOTE), 'the field stays open');
    assert.equal(await page.isDisabled(NOTE + ' [data-url]'), false, 'Send back can be pressed again');
    await page.done();
  }
});

test('waiting level-up: a Send back the row has moved past redraws, as the row is gone', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), reviewRefuse: 'that level-up already changed', posts: [], calls: [] };
  const page = await open(srv);
  await page.click(WAIT + ' .dms-quiet[aria-expanded]');
  await page.fill(NOTE + ' input', 'Another one.');
  await page.click(NOTE + ' [data-url]');
  await page.waitForFunction(() => window.__swaps >= 1);
  await page.done();
});

test('waiting level-up: Send back is a real button and Cancel stays a quiet word', { skip }, async () => {
  const srv = { panel: panelHTML('waiting'), posts: [], calls: [] };
  const page = await open(srv);
  assert.equal(await page.getAttribute(NOTE + ' [data-url]', 'class'), 'dms-lu-send');
  assert.equal(await page.getAttribute(NOTE + ' button:last-child', 'class'), 'dms-quiet');
  await page.done();
});

// ---- Player groups in the audience picker --------------------------------

const GROUPS = () => [{ id: 'g1', name: 'The Salt Crew', userIds: ['p1', 'p2'] }];
const PICK = '[data-lu-aud]';
const LIST = '[data-lu-list]';

async function groupsRig(extra) {
  const srv = { panel: panelHTML('groups'), posts: [], calls: [], groups: GROUPS(), ...extra };
  const page = await open(srv);
  // A stand-in for the page's own single-key shortcuts: it must hear nothing
  // typed in the fold's inputs or its list.
  await page.evaluate(() => { window.__keys = []; document.addEventListener('keydown', (e) => window.__keys.push(e.key)); });
  // On a touch screen a section is a folded line that unfolds when pressed.
  if (srv.touch) await page.click('[data-dms-sec="party"] .dms-sec-t');
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-add]');
  return { srv, page };
}

test('audience picker: a listbox of Everyone, players by hero name, then groups, one ticked', { skip }, async () => {
  const { page } = await groupsRig();
  assert.equal(await page.getAttribute(PICK, 'aria-haspopup'), 'listbox');
  assert.equal(await page.getAttribute(PICK, 'aria-expanded'), 'false');
  assert.ok(!(await visible(page, LIST)), 'the list starts shut');
  await page.click(PICK);
  assert.equal(await page.getAttribute(PICK, 'aria-expanded'), 'true');
  assert.equal(await page.getAttribute(LIST, 'role'), 'listbox');
  const opts = await page.$$eval(LIST + ' [role="option"]', (els) => els.map((e) => [e.textContent.trim(), e.getAttribute('aria-selected')]));
  assert.deepEqual(opts, [['Everyone', 'true'], ['Mira Quill', 'false'], ['Wren Ashby', 'false'], ['The Salt Crew', 'false']]);
  assert.equal(await page.locator(LIST + ' .dms-lu-sep').count(), 2, 'a rule before the players and before the groups');
  assert.equal(await page.locator('[data-lu-newgroup]').count(), 1);
  assert.equal(await page.locator('[data-lu-editgroups]').count(), 1);
  await page.done();
});

test('audience picker: arrow keys, Enter and Escape, with focus handed back', { skip }, async () => {
  const { page } = await groupsRig();
  await page.focus(PICK);
  await page.keyboard.press('ArrowDown'); // opens from the keyboard
  assert.equal(await page.getAttribute(PICK, 'aria-expanded'), 'true');
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-list]')), true, 'focus moves into the list');
  const active = () => page.evaluate(() => {
    const l = document.querySelector('[data-lu-list]');
    const o = document.getElementById(l.getAttribute('aria-activedescendant'));
    return o && o.textContent.trim();
  });
  assert.equal(await active(), 'Everyone');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  assert.equal(await active(), 'Wren Ashby');
  await page.keyboard.press('End');
  assert.equal(await active(), 'The Salt Crew');
  await page.keyboard.press('ArrowDown');
  assert.equal(await active(), 'The Salt Crew', 'the list stops at its end');
  await page.keyboard.press('Home');
  assert.equal(await active(), 'Everyone');
  // Escape closes without choosing and returns focus to the trigger.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Escape');
  assert.ok(!(await visible(page, LIST)));
  assert.equal(await page.getAttribute(PICK, 'data-value'), 'everyone');
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-aud]')), true);
  assert.ok(await visible(page, FOLD), 'Escape inside the picker does not tuck the whole screen');
  // Enter chooses the active option.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  assert.equal(await page.getAttribute(PICK, 'data-value'), 'u:p1');
  assert.match(await page.textContent(PICK), /Offer it to\s+Mira Quill/);
  assert.ok(!(await visible(page, LIST)));
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-aud]')), true);
  // Reopened, the chosen one carries the tick.
  await page.keyboard.press('ArrowDown');
  assert.equal(await page.getAttribute(LIST + ' [aria-selected="true"]', 'id') !== null, true);
  assert.equal((await page.textContent(LIST + ' [aria-selected="true"]')).trim(), 'Mira Quill');
  await page.keyboard.press('Escape');
  await page.done();
});

test('audience picker: no single-key shortcut hears the picker or the group name box', { skip }, async () => {
  const { page } = await groupsRig();
  await page.focus(PICK);
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('t'); // type-ahead jumps to The Salt Crew
  assert.equal(await page.evaluate(() => document.getElementById(document.querySelector('[data-lu-list]').getAttribute('aria-activedescendant')).textContent.trim()), 'The Salt Crew');
  await page.keyboard.press('Escape');
  await page.click(PICK);
  await page.click('[data-lu-newgroup]');
  await page.fill('[data-lu-gname]', '');
  await page.focus('[data-lu-gname]');
  await page.keyboard.type('gm? e/');
  assert.equal(await page.inputValue('[data-lu-gname]'), 'gm? e/');
  assert.deepEqual(await page.evaluate(() => window.__keys.filter((k) => k.length === 1)), [], 'a letter typed in the fold reached a page shortcut');
  await page.done();
});

test('audience picker: choosing a group posts {kind: group, groupId}', { skip }, async () => {
  const { srv, page } = await groupsRig();
  await page.fill('[data-lu-name]', 'Stormglass Charm');
  await choose(page, 'The Salt Crew');
  assert.equal(await page.getAttribute(PICK, 'data-value'), 'g:g1');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(srv.posts[0].extras, [{ name: 'Stormglass Charm', description: '', audience: { kind: 'group', groupId: 'g1' } }]);
  await page.done();
});

test('audience picker: New group creates it and it appears selected', { skip }, async () => {
  const { srv, page } = await groupsRig();
  await page.fill('[data-lu-name]', 'Boon');
  await page.click(PICK);
  await page.click('[data-lu-newgroup]');
  assert.ok(!(await visible(page, LIST)), 'the list gives way to the form');
  assert.ok(await visible(page, '[data-lu-gform]'));
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-gname]')), true, 'focus lands in the name box');
  // Players are ticked by their hero's name.
  const labels = await page.$$eval('[data-lu-gmem-list] label', (els) => els.map((e) => e.textContent.trim()));
  assert.deepEqual(labels, ['Mira Quill', 'Wren Ashby']);
  // An empty name is refused here, without a post.
  await page.click('[data-lu-gsave]');
  assert.match(await page.textContent('[data-lu-gerr]'), /name/i);
  assert.equal((srv.groupCalls || []).filter((c) => c.method === 'POST').length, 0);
  await page.fill('[data-lu-gname]', 'Deckhands');
  await page.check('[data-lu-gmem-list] input[value="p2"]');
  await page.click('[data-lu-gsave]');
  await page.waitForFunction(() => document.querySelector('[data-lu-aud]').getAttribute('data-value') === 'g:g3');
  assert.deepEqual(srv.groupCalls.find((c) => c.method === 'POST').body, { name: 'Deckhands', userIds: ['p2'] });
  assert.match(await page.textContent(PICK), /Offer it to\s+Deckhands/);
  assert.ok(!(await visible(page, '[data-lu-gform]')), 'the form closes');
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-aud]')), true);
  // It is in the list for the next extra too, ticked where chosen.
  await page.click(PICK);
  const opts = await page.$$eval(LIST + ' [role="option"]', (els) => els.map((e) => [e.textContent.trim(), e.getAttribute('aria-selected')]));
  assert.deepEqual(opts.slice(-2), [['The Salt Crew', 'false'], ['Deckhands', 'true']]);
  await page.keyboard.press('Escape');
  await page.click('[data-lu-start]');
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.deepEqual(srv.posts[0].extras[0].audience, { kind: 'group', groupId: 'g3' });
  await page.done();
});

test('player groups: a refused save says why and keeps the form', { skip }, async () => {
  const { srv, page } = await groupsRig();
  srv.groupFail = 409; srv.groupFailMsg = 'a group with that name already exists';
  await page.click(PICK);
  await page.click('[data-lu-newgroup]');
  await page.fill('[data-lu-gname]', 'The Salt Crew');
  await page.press('[data-lu-gname]', 'Enter'); // Enter saves
  await page.waitForFunction(() => !document.querySelector('[data-lu-gerr]').hidden);
  assert.match(await page.textContent('[data-lu-gerr]'), /already exists/);
  assert.equal(await page.inputValue('[data-lu-gname]'), 'The Salt Crew');
  assert.ok(await visible(page, '[data-lu-gform]'));
  await page.press('[data-lu-gname]', 'Escape'); // Escape cancels the form only
  assert.ok(!(await visible(page, '[data-lu-gform]')));
  assert.ok(await visible(page, FOLD));
  await page.done();
});

test('player groups: Edit groups renames and re-members with only what changed, and deletes', { skip }, async () => {
  const { srv, page } = await groupsRig();
  await page.click(PICK);
  await page.click('[data-lu-editgroups]');
  assert.ok(await visible(page, '[data-lu-gm]'));
  assert.match(await page.textContent('[data-lu-gm-list]'), /The Salt Crew/);
  await page.click('[data-lu-gm-list] [data-lu-gedit]');
  assert.equal(await page.inputValue('[data-lu-gname]'), 'The Salt Crew');
  assert.equal(await page.isChecked('[data-lu-gmem-list] input[value="p1"]'), true);
  assert.equal(await page.isChecked('[data-lu-gmem-list] input[value="p2"]'), true);
  await page.uncheck('[data-lu-gmem-list] input[value="p1"]');
  await page.click('[data-lu-gsave]');
  await page.waitForFunction(() => !!document.querySelector('[data-lu-gm-list] [data-lu-gedit]') && document.querySelector('[data-lu-gform]').hidden);
  const put = srv.groupCalls.find((c) => c.method === 'PUT');
  assert.deepEqual(put.body, { userIds: ['p2'] }, 'the name was not echoed back');
  // Rename alone.
  await page.click('[data-lu-gm-list] [data-lu-gedit]');
  await page.fill('[data-lu-gname]', 'Salt Crew');
  await page.click('[data-lu-gsave]');
  await page.waitForFunction(() => document.querySelector('[data-lu-gform]').hidden);
  assert.deepEqual(srv.groupCalls.filter((c) => c.method === 'PUT')[1].body, { name: 'Salt Crew' });
  // Delete asks once more, then goes.
  await page.click('[data-lu-gm-list] [data-lu-gdelete]');
  assert.equal(srv.groups.length, 1, 'the first press only asks');
  await page.click('[data-lu-gm-list] [data-lu-gdelete]');
  await page.waitForFunction(() => !document.querySelector('[data-lu-gm-list] [data-lu-gedit]'));
  assert.equal(srv.groups.length, 0);
  assert.equal(srv.groupCalls.at(-1).method, 'DELETE');
  await page.click('[data-lu-gm-done]');
  assert.ok(!(await visible(page, '[data-lu-gm]')));
  await page.done();
});

test('player groups: an extra aimed at a deleted group says so and will not start', { skip }, async () => {
  const { srv, page } = await groupsRig();
  await page.fill('[data-lu-name]', 'Boon');
  await choose(page, 'The Salt Crew');
  await page.click(PICK);
  await page.click('[data-lu-editgroups]');
  await page.click('[data-lu-gdelete]');
  await page.click('[data-lu-gdelete]');
  await page.waitForFunction(() => !document.querySelector('[data-lu-gm-list] [data-lu-gedit]'));
  assert.match(await page.textContent(PICK), /a group that was deleted/);
  await page.click('[data-lu-start]');
  assert.equal(srv.posts.length, 0, 'nothing is posted');
  assert.match(await page.textContent('[data-lu-err]'), /group.*deleted/i);
  await page.done();
});

test('player groups: the picked group and an open form survive a redraw', { skip }, async () => {
  const { srv, page } = await groupsRig();
  await choose(page, 'The Salt Crew');
  await page.click(PICK);
  await page.click('[data-lu-newgroup]');
  await page.fill('[data-lu-gname]', 'Half typed');
  await page.check('[data-lu-gmem-list] input[value="p1"]');
  await page.evaluate(() => window.htmx.trigger(document.body, 'dms-refresh'));
  await page.waitForFunction(() => window.__swaps >= 1);
  assert.equal(await page.getAttribute(PICK, 'data-value'), 'g:g1');
  assert.ok(await visible(page, '[data-lu-gform]'));
  assert.equal(await page.inputValue('[data-lu-gname]'), 'Half typed');
  assert.equal(await page.isChecked('[data-lu-gmem-list] input[value="p1"]'), true);
  assert.equal(await page.isChecked('[data-lu-gmem-list] input[value="p2"]'), false);
  assert.equal((srv.groupCalls || []).filter((c) => c.method === 'POST').length, 0, 'a redraw saves nothing');
  await page.done();
});

test('player groups: without groups wired the picker offers only everyone and players', { skip }, async () => {
  const srv = { panel: panelHTML(), posts: [], calls: [] };
  const page = await open(srv);
  await page.click('[data-dms-sec="party"] [data-dms-lu-open]');
  await page.click('[data-lu-add]');
  await page.click(PICK);
  const opts = await page.$$eval(LIST + ' [role="option"]', (els) => els.map((e) => e.textContent.trim()));
  assert.deepEqual(opts, ['Everyone', 'Mira Quill', 'Wren Ashby']);
  assert.equal(await page.locator('[data-lu-newgroup]').count(), 0);
  await page.done();
});

// ---- Review fixes: departed members, footer focus, hit areas, the Delete ask ----

test('player groups: a member who left is not counted or ticked, and saving what the form shows is accepted', { skip }, async () => {
  // p3 is stored in the group but has left the campaign: the server's read no
  // longer lists them, so the count and the ticks agree and a save is whole.
  const { srv, page } = await groupsRig({ groups: [{ id: 'g1', name: 'The Salt Crew', userIds: ['p1', 'p2', 'p3'] }], members: ['p1', 'p2'] });
  await page.click(PICK);
  await page.click('[data-lu-editgroups]');
  await page.waitForFunction(() => /2 players/.test(document.querySelector('[data-lu-gm-list]').textContent));
  assert.doesNotMatch(await page.textContent('[data-lu-gm-list]'), /3 players/);
  await page.click('[data-lu-gm-list] [data-lu-gedit]');
  await page.uncheck('[data-lu-gmem-list] input[value="p1"]');
  await page.click('[data-lu-gsave]');
  await page.waitForFunction(() => document.querySelector('[data-lu-gform]').hidden);
  const put = srv.groupCalls.find((c) => c.method === 'PUT');
  assert.deepEqual(put.body, { userIds: ['p2'] }, 'no departed id is sent back');
  assert.match(await page.textContent('[data-lu-gm-list]'), /1 player(?!s)/);
  await page.done();
});

test('audience picker: pressing a footer button leaves the list focused and the click still lands', { skip }, async () => {
  for (const [sel, then] of [['[data-lu-newgroup]', '[data-lu-gform]'], ['[data-lu-editgroups]', '[data-lu-gm]']]) {
    const { page } = await groupsRig();
    await page.click(PICK);
    const box = await page.locator(sel).boundingBox();
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    // Safari and Firefox never focus a pressed button; Chromium does unless
    // the press is cancelled, so the list holding focus here is the proof.
    assert.equal(await page.evaluate(() => document.activeElement.matches('[data-lu-list]')), true, sel + ': the list keeps focus while the button is pressed');
    assert.equal(await page.evaluate((s) => { const ev = new MouseEvent('mousedown', { bubbles: true, cancelable: true }); document.querySelector(s).dispatchEvent(ev); return ev.defaultPrevented; }, sel), true, sel + ': mousedown is cancelled');
    await page.mouse.up();
    await page.waitForFunction((s) => { const e = document.querySelector(s); return !!e && e.getClientRects().length > 0; }, then);
    await page.done();
  }
});

test('audience picker: the footer and group editor controls are at least 32px tall, 44px on a touch screen', { skip }, async () => {
  // Measured in the page, after the editor's own refresh has redrawn its list.
  const height = (page, sel) => page.evaluate((s) => new Promise((res) => requestAnimationFrame(() => requestAnimationFrame(() => {
    const e = document.querySelector(s);
    res(e ? e.getBoundingClientRect().height : 0);
  }))), sel);
  const heights = async (page) => {
    await page.click(PICK);
    const out = {};
    for (const sel of ['[data-lu-newgroup]', '[data-lu-editgroups]']) out[sel] = await height(page, sel);
    await page.click('[data-lu-editgroups]');
    await page.waitForSelector('[data-lu-gm-list] [data-lu-gedit]');
    for (const sel of ['[data-lu-gm-list] [data-lu-gedit]', '[data-lu-gm-list] [data-lu-gdelete]', '[data-lu-gm-done]']) out[sel] = await height(page, sel);
    return out;
  };
  {
    const { page } = await groupsRig();
    for (const [sel, h] of Object.entries(await heights(page))) assert.ok(h >= 32, sel + ' is ' + h + 'px');
    await page.done();
  }
  {
    const { page } = await groupsRig({ touch: true });
    assert.equal(await page.evaluate(() => matchMedia('(pointer: coarse)').matches), true, 'the touch context is coarse');
    for (const [sel, h] of Object.entries(await heights(page))) assert.ok(h >= 44, sel + ' is ' + h + 'px on a touch screen');
    await page.done();
  }
});

test('player groups: the Delete ask is announced and reverts', { skip }, async () => {
  const { page } = await groupsRig();
  await page.click(PICK);
  await page.click('[data-lu-editgroups]');
  const del = page.locator('[data-lu-gm-list] [data-lu-gdelete]');
  assert.equal(await page.getAttribute('[data-lu-gm-status]', 'role'), 'status', 'a polite live region says the ask aloud');
  assert.equal(await del.getAttribute('aria-label'), 'Delete The Salt Crew');
  await del.click();
  assert.match(await page.textContent('[data-lu-gm-status]'), /Press Delete again to delete The Salt Crew/);
  assert.equal(await del.getAttribute('aria-label'), 'Delete The Salt Crew? Press again to confirm');
  assert.equal(await del.textContent(), 'Delete it?');
  await page.waitForFunction(() => document.querySelector('[data-lu-gm-list] [data-lu-gdelete]').textContent === 'Delete', null, { timeout: 6000 });
  assert.equal(await del.getAttribute('aria-label'), 'Delete The Salt Crew');
  assert.equal((await page.textContent('[data-lu-gm-status]')).trim(), '', 'the announcement clears when the ask lapses');
  await page.done();
});
