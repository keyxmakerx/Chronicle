// levelup_arrival_browser.test.mjs: a level-up arriving on its player's screen
// (static/js/widgets/levelup_arrival.js and static/css/levelup_arrival.css) in
// a real browser, against a fake socket and a fake server. It pins: a ring, a
// number and then a pill on the player's own picture when a message arrives or
// the page opens late; the pill held back until two seconds without a keystroke
// while no key is lost, cancelled or moved and focus stays put; a tap going to
// the story (with the grow under full motion, none under Calm or Off or a
// device asking for less); Later putting it away for the session; one pill and
// a count for several; a reconnect asking again; and nothing at all for anyone
// with no level-up waiting, another campaign's message, or the story page.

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

const TOKENS = `:root { --dur-standard: 200ms; --dur-large: 280ms; --dur-slide: 360ms; --ease-slide: cubic-bezier(0.22, 0.8, 0.24, 1);
  --color-accent: #6366f1; --color-bg-primary: #fff; }
  *, *::before, *::after { box-sizing: border-box; } body { margin: 0; font: 16px/1.4 system-ui, sans-serif; }
  #bar { position: fixed; top: 0; left: 0; right: 0; height: 56px; display: flex; align-items: center; justify-content: flex-end; padding: 0 16px; background: #eee; }
  #pk-top-av { width: 28px; height: 28px; border-radius: 50%; background: #6366f1; color: #fff; display: grid; place-items: center; font-size: 10px; }
  main { padding: 80px 16px; }`;

function page(path) {
  return `<!doctype html><html${path.motion ? ` data-motion="${path.motion}"` : ''}><head><meta charset="utf-8"><style>${TOKENS}</style></head><body>
<div id="bar"><div id="pk-top-av">WA</div></div>
<main><textarea id="note" rows="3" cols="40" aria-label="note"></textarea> <input id="other" aria-label="other"></main>
<div id="host" hidden data-widget="levelup-arrival" data-css-src="/static/css/levelup_arrival.css?v=t1"></div>
<script>
var widgets = {};
window.Chronicle = {
  register: function (n, d) { widgets[n] = d; },
  apiFetch: function (u, o) { return fetch(u, o); },
  motionMs: function (n, d) { var v = getComputedStyle(document.documentElement).getPropertyValue(n).trim(); var m = /^([\\d.]+)ms$/.exec(v); return m ? parseFloat(m[1]) : d; }
};
${path.dirty ? 'Chronicle.isDirty = function () { return true; };' : ''}
window.__keys = [];
document.addEventListener('keydown', function (e) { window.__keys.push({ key: e.key, prevented: e.defaultPrevented }); });
// Counted in sessionStorage so the count survives the page leaving.
new MutationObserver(function (ms) { ms.forEach(function (m) { m.addedNodes.forEach(function (n) { if (n.classList && n.classList.contains('lua-grow')) sessionStorage.setItem('grows', String(Number(sessionStorage.getItem('grows') || 0) + 1)); }); }); }).observe(document.body, { childList: true });
</script>
<script src="/js/levelup_arrival.js"></script>
<script>widgets['levelup-arrival'].init(document.getElementById('host'), { campaignId: 'c1', userId: 'u1' });</script>
</body></html>`;
}

// A socket the test drives: open fires on its own, serverSend delivers a
// message, serverClose drops it.
const FAKE_SOCKET = `(function () {
  var all = window.__socks = [];
  function FakeSocket(url) {
    var ls = {}; this.url = url; this.readyState = 0; this._ls = ls; all.push(this);
    var self = this;
    this.addEventListener = function (t, f) { (ls[t] = ls[t] || []).push(f); };
    this.close = function () { self.readyState = 3; };
    this._fire = function (t, ev) { (ls[t] || []).forEach(function (f) { f(ev || {}); }); };
    setTimeout(function () { self.readyState = 1; self._fire('open'); }, 0);
  }
  FakeSocket.prototype.serverSend = function (m) { this._fire('message', { data: JSON.stringify(m) }); };
  FakeSocket.prototype.serverClose = function () { this.readyState = 3; this._fire('close'); };
  window.WebSocket = FakeSocket;
})();`;

async function open(srv = {}) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1200, height: 800 }, reducedMotion: srv.device ? 'reduce' : 'no-preference' });
  const pg = await ctx.newPage();
  pg.setDefaultTimeout(8000);
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  await pg.addInitScript(FAKE_SOCKET);
  srv.mineCalls = 0;
  srv.stories = [];
  await pg.route('http://chronicle.test/**', async (r) => {
    const u = new URL(r.request().url());
    if (u.pathname === '/campaigns/c1/dashboard') return r.fulfill({ contentType: 'text/html', body: page(srv) });
    if (u.pathname === '/js/levelup_arrival.js') return r.fulfill({ contentType: 'text/javascript', body: read('static/js/widgets/levelup_arrival.js') });
    if (u.pathname === '/static/css/levelup_arrival.css') return r.fulfill({ contentType: 'text/css', body: read('static/css/levelup_arrival.css') });
    if (u.pathname === '/campaigns/c1/level-ups/mine') {
      srv.mineCalls++;
      return r.fulfill({ contentType: 'application/json', body: JSON.stringify({ data: srv.mine || srv.sent || [] }) });
    }
    if (/^\/campaigns\/c1\/level-ups\/[\w-]+$/.test(u.pathname)) {
      srv.stories.push(u.pathname);
      // A leave that does not happen, as when the player refuses to lose unsaved work.
      if (srv.storyAbort) return r.fulfill({ status: 204, body: '' });
      if (srv.storyDelay) await new Promise((res) => setTimeout(res, srv.storyDelay));
      return r.fulfill({ contentType: 'text/html', body: '<!doctype html><title>story</title><p id="story">story</p>' });
    }
    return r.fulfill({ status: 404, body: '' });
  });
  await pg.goto('http://chronicle.test/campaigns/c1/dashboard');
  pg.done = async () => { await ctx.close(); assert.deepEqual(errors, [], 'the page threw'); };
  pg.send = (payload, over) => {
    // What the server would list once it has sent the offer.
    if (!srv.mine && payload && payload.levelUpId) srv.sent = (srv.sent || []).filter((r) => r.id !== payload.levelUpId).concat([{ id: payload.levelUpId, to: payload.to }]);
    return pg.evaluate(([p, o]) => {
    window.__socks[0].serverSend(Object.assign({ type: 'levelup.ready', campaignId: 'c1', resourceId: p.levelUpId, payload: p }, o || {}));
    }, [payload, over]);
  };
  return pg;
}

const READY = { levelUpId: 'lu1', heroId: 'h1', to: 4, url: '/campaigns/c1/level-ups/lu1' };
const shown = (pg, sel) => pg.evaluate((s) => { const e = document.querySelector(s); return !!e && e.getClientRects().length > 0 && getComputedStyle(e).opacity !== '0'; }, sel);
// The pill is out: opaque and its slide finished.
const pillUp = (pg) => pg.waitForFunction(() => {
  const p = document.querySelector('.lua-pill');
  return p && getComputedStyle(p).opacity === '1' && p.getAnimations().every((a) => a.playState === 'finished');
});

test('a message draws the ring and the number on the picture, then the pill beside it', { skip }, async () => {
  const pg = await open();
  assert.equal(await pg.locator('.lua').count(), 0, 'nothing before anything arrives');
  await pg.send(READY);
  await pg.waitForSelector('.lua-ring');
  const av = await pg.locator('#pk-top-av').boundingBox();
  const ring = await pg.locator('.lua-ring').boundingBox();
  assert.ok(Math.abs((ring.x + ring.width / 2) - (av.x + av.width / 2)) < 1 && Math.abs((ring.y + ring.height / 2) - (av.y + av.height / 2)) < 1, 'the ring is round the picture');
  assert.equal(await pg.textContent('.lua-badge'), '4');
  await pillUp(pg);
  assert.equal((await pg.textContent('.lua-open')).replace(/\s+/g, ' ').trim(), 'Level 4 · Tap to open');
  const pill = await pg.locator('.lua-pill').boundingBox();
  assert.ok(pill.x + pill.width <= av.x, 'the pill sits left of the picture, not over it');
  assert.equal(await pg.locator('.lua-later').textContent(), 'Later');
  assert.match(await pg.textContent('.lua-live'), /Level 4 is ready/);
  assert.equal(await pg.evaluate(() => document.activeElement === document.body), true, 'nothing took focus');
  await pg.done();
});

test('while she is typing it stops at the ring and the number until two seconds without a key', { skip }, async () => {
  const pg = await open();
  await pg.click('#note');
  const text = 'The ferryman swore the storm breaks by dawn';
  const typing = (async () => { for (const ch of text) { await pg.keyboard.type(ch); await new Promise((r) => setTimeout(r, 70)); } })();
  await new Promise((r) => setTimeout(r, 300));
  await pg.send(READY);
  await pg.waitForSelector('.lua-badge');
  await typing;
  const lastKey = Date.now();
  assert.equal(await pg.inputValue('#note'), text, 'every key landed');
  assert.equal(await pg.evaluate(() => document.activeElement.id), 'note', 'the cursor never moved');
  assert.equal(await shown(pg, '.lua-ring'), true);
  assert.equal(await shown(pg, '.lua-badge'), true);
  assert.equal(await shown(pg, '.lua-pill'), false, 'no pill while typing');
  await new Promise((r) => setTimeout(r, 1300));
  assert.equal(await shown(pg, '.lua-pill'), false, 'still waiting 1.3s after the last key');
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity !== '0'; });
  assert.ok(Date.now() - lastKey >= 1900, 'the pill came after the pause');
  assert.equal(await pg.evaluate(() => document.activeElement.id), 'note', 'focus is still in the note');
  await pg.keyboard.type(' and the bridge');
  assert.equal(await pg.inputValue('#note'), text + ' and the bridge', 'she can go on typing with the pill out');
  const keys = await pg.evaluate(() => window.__keys);
  assert.ok(keys.length >= text.length && keys.every((k) => !k.prevented), 'no key was cancelled');
  await pg.done();
});

test('each new keystroke restarts the two seconds', { skip }, async () => {
  const pg = await open();
  await pg.send(READY);
  await pg.waitForSelector('.lua-badge');
  await pg.click('#other');
  await pg.keyboard.type('a');
  const t0 = Date.now();
  await new Promise((r) => setTimeout(r, 1500));
  await pg.keyboard.type('b');
  const t1 = Date.now();
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity !== '0'; });
  assert.ok(Date.now() - t1 >= 1900, 'two seconds from the second key (' + (Date.now() - t1) + 'ms), not the first (' + (Date.now() - t0) + 'ms)');
  await pg.done();
});

test('a key pressed outside any field does not hold the pill back', { skip }, async () => {
  const pg = await open();
  await pg.keyboard.press('j');
  await pg.send(READY);
  await pg.waitForSelector('.lua-pill');
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity !== '0'; }, null, { timeout: 4000 });
  await pg.done();
});

test('tapping the pill grows it into the story and goes there', { skip }, async () => {
  const srv = { storyDelay: 500 };
  const pg = await open(srv);
  await pg.send(READY);
  await pillUp(pg);
  await pg.click('.lua-open');
  await pg.waitForSelector('.lua-grow');
  const first = await pg.evaluate(() => {
    const g = document.querySelector('.lua-grow');
    return g.getAnimations().map((a) => ({ keys: Object.keys(a.effect.getKeyframes()[0]), ms: a.effect.getTiming().duration }));
  });
  assert.ok(first.some((a) => a.keys.includes('clipPath') && a.ms === 360), 'the story grows out of the pill over 360ms: ' + JSON.stringify(first));
  assert.equal(await pg.locator('.lua-portrait').count(), 1, 'her picture travels with it');
  assert.notEqual(await pg.evaluate(() => getComputedStyle(document.querySelector('.lua-grow')).backgroundColor), 'rgba(0, 0, 0, 0)', 'the surface that grows has the story\'s dark, not nothing');
  await pg.waitForURL('**/campaigns/c1/level-ups/lu1');
  assert.deepEqual(srv.stories, ['/campaigns/c1/level-ups/lu1']);
  assert.equal(await pg.evaluate(() => sessionStorage.getItem('chronicle.levelup.bloom')), 'lu1');
  assert.equal(await pg.evaluate(() => sessionStorage.getItem('grows')), '1', 'the surface grew once');
  await pg.done();
});

test('Calm shows the ring whole and fades the pill and the story', { skip }, async () => {
  const srv = { motion: 'calm', storyDelay: 500 };
  const pg = await open(srv);
  await pg.send(READY);
  await pg.waitForSelector('.lua-ring');
  assert.equal(await pg.evaluate(() => getComputedStyle(document.querySelector('.lua-ring')).getPropertyValue('--lua-p').trim()), '1', 'the ring is whole at once');
  const props = await pg.evaluate(() => document.querySelector('.lua-ring').getAnimations().flatMap((a) => Object.keys(a.effect.getKeyframes()[0])));
  assert.ok(!props.includes('--lua-p'), 'the ring does not draw under Calm');
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity !== '0'; });
  const pillMoves = await pg.evaluate(() => document.querySelector('.lua-pill').getAnimations().flatMap((a) => Object.keys(a.effect.getKeyframes()[0])));
  assert.ok(!pillMoves.includes('clipPath'), 'the pill fades rather than slides');
  await pillUp(pg);
  await pg.click('.lua-open');
  await pg.waitForSelector('.lua-grow');
  const grow = await pg.evaluate(() => document.querySelector('.lua-grow').getAnimations().flatMap((a) => Object.keys(a.effect.getKeyframes()[0])));
  assert.ok(grow.includes('opacity') && !grow.includes('clipPath'), 'the story fades in: ' + grow);
  await pg.waitForURL('**/campaigns/c1/level-ups/lu1');
  await pg.done();
});

for (const [name, srv] of [['Off', { motion: 'off' }], ['a device asking for reduced motion', { device: true }]]) {
  test(`${name}: nothing moves, the end states show, and a tap goes straight there`, { skip }, async () => {
    const pg = await open({ ...srv, storyDelay: 600 });
    await pg.send(READY);
    await pg.waitForSelector('.lua-pill');
    await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity === '1'; });
    const moving = await pg.evaluate(() => Array.from(document.querySelectorAll('.lua *')).some((n) => n.getAnimations().some((a) => a.effect.getTiming().duration > 0)));
    assert.equal(moving, false, 'no element animates');
    await pg.click('.lua-open');
    await pg.waitForURL('**/campaigns/c1/level-ups/lu1');
    assert.equal(await pg.evaluate(() => sessionStorage.getItem('grows')), null, 'no surface grew');
    await pg.done();
  });
}

test('unsaved work skips the grow and lets the ordinary page load ask', { skip }, async () => {
  const pg = await open({ dirty: true, storyDelay: 600 });
  await pg.send(READY);
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity === '1'; });
  await pg.click('.lua-open');
  await pg.waitForURL('**/campaigns/c1/level-ups/lu1');
  assert.equal(await pg.evaluate(() => sessionStorage.getItem('grows')), null, 'no surface grew');
  await pg.done();
});

test('a page that opens after it arrived shows the ring and the pill from the catch-up list', { skip }, async () => {
  const srv = { mine: [{ id: 'lu1', to: 4 }] };
  const pg = await open(srv);
  await pg.waitForSelector('.lua-ring');
  assert.equal(await pg.textContent('.lua-badge'), '4');
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity !== '0'; });
  assert.equal(srv.mineCalls, 1);
  await pg.done();
});

test('someone with nothing waiting gets nothing, and another campaign\'s message is ignored', { skip }, async () => {
  const pg = await open({ mine: [] });
  await pg.send(READY, { campaignId: 'c2' });
  await pg.send({ cutsceneId: 'x' }, { type: 'cutscene.show' });
  await pg.send({ levelUpId: '../evil', to: 4 });
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(await pg.locator('.lua').count(), 0);
  assert.equal(await pg.evaluate(() => document.querySelectorAll('link[href*="levelup_arrival"]').length), 0, 'its stylesheet is not even fetched');
  await pg.done();
});

test('the story page itself starts no arrival', { skip }, async () => {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const pg = await open({ mine: [{ id: 'lu1', to: 4 }] });
  // Load the same page body at a story address.
  await pg.route('http://chronicle.test/campaigns/c1/level-ups/lu1', (r) => r.fulfill({ contentType: 'text/html', body: page({ mine: [] }) }));
  await pg.goto('http://chronicle.test/campaigns/c1/level-ups/lu1');
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(await pg.locator('.lua').count(), 0);
  await pg.done();
});

test('Later puts it away for the session and leaves the rest alone', { skip }, async () => {
  const srv = { mine: [{ id: 'lu1', to: 4 }] };
  const pg = await open(srv);
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity === '1'; });
  await pg.click('.lua-later');
  await pg.waitForFunction(() => !document.querySelector('.lua'));
  assert.deepEqual(srv.stories, [], 'the story was not opened');
  await pg.goto('http://chronicle.test/campaigns/c1/dashboard');
  await new Promise((r) => setTimeout(r, 500));
  assert.equal(await pg.locator('.lua').count(), 0, 'not shown again this session');
  await pg.done();
});

test('Escape on the pill puts it away, and the key is not cancelled', { skip }, async () => {
  const pg = await open({ mine: [{ id: 'lu1', to: 4 }] });
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity === '1'; });
  await pg.focus('.lua-later');
  await pg.keyboard.press('Escape');
  await pg.waitForFunction(() => !document.querySelector('.lua'));
  assert.equal((await pg.evaluate(() => window.__keys)).filter((k) => k.key === 'Escape').every((k) => !k.prevented), true);
  await pg.done();
});

test('several heroes are one pill with a count, and a tap opens the oldest', { skip }, async () => {
  const srv = {};
  const pg = await open(srv);
  await pg.send(READY);
  await pg.send({ levelUpId: 'lu2', heroId: 'h2', to: 6, url: '/campaigns/c1/level-ups/lu2' });
  await pg.waitForFunction(() => document.querySelector('.lua-badge') && document.querySelector('.lua-badge').textContent === '2');
  await pg.waitForFunction(() => { const p = document.querySelector('.lua-pill'); return p && getComputedStyle(p).opacity === '1'; });
  assert.equal(await pg.locator('.lua-pill').count(), 1);
  assert.match(await pg.textContent('.lua-open'), /2 level-ups/);
  await pg.click('.lua-open');
  await pg.waitForURL('**/campaigns/c1/level-ups/lu1');
  await pg.done();
});

test('a dropped socket reconnects and asks again for what it missed', { skip }, async () => {
  const srv = { mine: [] };
  const pg = await open(srv);
  await pg.waitForFunction(() => window.__socks.length === 1 && window.__socks[0].readyState === 1);
  assert.equal(srv.mineCalls, 1);
  srv.mine = [{ id: 'lu1', to: 4 }];
  await pg.evaluate(() => window.__socks[0].serverClose());
  await pg.waitForFunction(() => window.__socks.length === 2, null, { timeout: 5000 });
  await pg.waitForSelector('.lua-ring');
  assert.equal(srv.mineCalls, 2);
  await pg.done();
});

test('a level-up taken back since the pill came up is not opened: the pill goes', { skip }, async () => {
  const srv = { mine: [{ id: 'lu1', to: 4 }] };
  const pg = await open(srv);
  await pillUp(pg);
  srv.mine = [];
  await pg.click('.lua-open');
  await pg.waitForFunction(() => !document.querySelector('.lua'));
  assert.deepEqual(srv.stories, [], 'the story was not opened');
  assert.equal(await pg.locator('.lua-grow').count(), 0);
  await pg.done();
});

test('sent again after Later, the pill comes back', { skip }, async () => {
  const pg = await open({});
  await pg.send(READY);
  await pillUp(pg);
  await pg.click('.lua-later');
  await pg.waitForFunction(() => !document.querySelector('.lua'));
  await pg.send(READY);
  await pillUp(pg);
  await pg.done();
});

test('a leave that did not happen leaves no cover on the page, and the pill works again', { skip }, async () => {
  const srv = { storyAbort: true };
  const pg = await open(srv);
  await pg.send(READY);
  await pillUp(pg);
  await pg.click('.lua-open');
  await pg.waitForSelector('.lua-grow');
  const t0 = Date.now();
  while (!srv.stories.length && Date.now() - t0 < 5000) await new Promise((r) => setTimeout(r, 50));
  assert.equal(srv.stories.length, 1, 'the leave was tried');
  // The page is still here: after a few seconds it is given back.
  await pg.waitForFunction(() => !document.querySelector('.lua-grow') && !document.querySelector('.lua-portrait'), null, { timeout: 7000 });
  await pillUp(pg);
  assert.equal(await pg.evaluate(() => sessionStorage.getItem('chronicle.levelup.bloom')), null);
  // And the same when the browser brings a kept page back.
  await pg.click('.lua-open');
  await pg.waitForSelector('.lua-grow');
  while (srv.stories.length < 2 && Date.now() - t0 < 12000) await new Promise((r) => setTimeout(r, 50));
  await pg.evaluate(() => { window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })); });
  await pg.waitForFunction(() => !document.querySelector('.lua-grow'), null, { timeout: 2000 });
  await pg.done();
});
