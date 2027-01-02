// raised_hand_browser.test.mjs: a player's raised hand (static/js/widgets/
// raised_hand.js and static/css/raised_hand.css) in a real browser with a fake
// server. It pins: the Director's pill naming the hero, its two answers and what
// each sends, a failed answer staying up, one page only asking once per hand;
// the player's button, its take-back when the server refuses, "Go ahead" told
// to that player alone; focus never taken; and everything gone on destroy.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const { who, moreText } = createRequire(import.meta.url)('../../static/js/widgets/raised_hand.js');

let browser;
after(async () => { if (browser) await browser.close(); });

test('a hand is named by its hero, with the player behind it', () => {
  assert.equal(who({ hero: 'Quill', name: 'Ana' }), 'Quill (Ana)');
  assert.equal(who({ name: 'Ana' }), 'Ana');
  assert.equal(who({ hero: 'Ana', name: 'Ana' }), 'Ana');
  assert.equal(who({}), 'Someone');
  assert.equal(moreText(1), 'One more hand is up');
  assert.equal(moreText(3), '3 more hands are up');
});

const page = (director) => `<!doctype html><html><head><meta charset="utf-8"></head><body>
<textarea id="note"></textarea>
<button type="button" id="mine" data-hand-raise><span data-hand-words></span></button>
<div class="tt-sheet"><button type="button" class="tt-grab">Table</button></div>
<div id="host" hidden data-campaign-id="c1" data-user-id="ana" data-director="${director}" data-css-src="/rh.css"></div>
<script>
var w = {};
window.Chronicle = { register: function (n, d) { w[n] = d; }, gmTerm: function () { return 'Director'; }, motionMs: function () { return 10; },
  apiFetch: function (u, o) { o = o || {}; return fetch(u, { method: o.method, body: o.body ? JSON.stringify(o.body) : undefined }); } };
</script><script src="/rh.js"></script>
<script>document.getElementById('note').focus(); w['raised-hand'].init(document.getElementById('host'));</script></body></html>`;

async function open(director, srv) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1000, height: 700 } });
  const pg = await ctx.newPage();
  pg.setDefaultTimeout(5000);
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  srv.puts = [];
  srv.lists = 0;
  await pg.route('http://chronicle.test/**', (r) => {
    const u = new URL(r.request().url()), put = r.request().method() === 'PUT';
    if (u.pathname === '/') return r.fulfill({ contentType: 'text/html', body: page(director) });
    if (u.pathname === '/rh.js') return r.fulfill({ contentType: 'text/javascript', body: read('static/js/widgets/raised_hand.js') });
    if (u.pathname === '/rh.css') return r.fulfill({ contentType: 'text/css', body: read('static/css/raised_hand.css') });
    if (put) {
      srv.puts.push([u.pathname, r.request().postDataJSON()]);
      if (srv.refuse) return r.fulfill({ status: 500, body: '{}' });
      return u.pathname.includes('player-screen') ? r.fulfill({ json: { up: true } }) : r.fulfill({ status: 204, body: '' });
    }
    if (u.pathname.endsWith('/dm-screen/hands')) { srv.lists++; return r.fulfill({ json: { hands: srv.hands || [] } }); }
    if (u.pathname.endsWith('/player-screen/hand')) return r.fulfill({ json: { up: !!srv.up } });
    return r.fulfill({ status: 404, body: '' });
  });
  await pg.goto('http://chronicle.test/');
  pg.news = (d) => pg.evaluate((x) => window.dispatchEvent(new CustomEvent('chronicle:hand-changed', { detail: x })), d);
  pg.done = async () => { await ctx.close(); assert.deepEqual(errors, []); };
  return pg;
}

const QUILL = { userId: 'ana', name: 'Ana', hero: 'Quill' };

test('the Director sees a pill, and each answer sends its own word', { skip }, async () => {
  const srv = { hands: [] };
  const pg = await open(true, srv);
  assert.equal(await pg.locator('.rh-pill').count(), 0);
  srv.hands = [QUILL, { userId: 'tam', name: 'Tam' }];
  await pg.news({ userId: 'ana', up: true });
  const quill = pg.getByRole('group', { name: 'Quill (Ana) has a hand up' });
  await quill.waitFor();
  assert.equal(await pg.evaluate(() => document.activeElement.id), 'note', 'focus stays where the Director was');
  assert.match(await pg.locator('p[role="status"]').textContent(), /Quill \(Ana\) has a hand up\. Tam has a hand up\./);
  await quill.getByRole('button', { name: 'Go ahead' }).click();
  await quill.waitFor({ state: 'detached' });
  await pg.getByRole('group', { name: 'Tam has a hand up' }).getByRole('button', { name: 'Lower' }).click();
  await pg.locator('.rh-pill').waitFor({ state: 'detached' });
  assert.deepEqual(srv.puts, [['/campaigns/c1/dm-screen/hands/ana', { go: true }], ['/campaigns/c1/dm-screen/hands/tam', { go: false }]]);
  assert.equal(await pg.locator('.tt-raise').count(), 0, 'a Director has no hand to raise');
  await pg.done();
});

test('an answer that fails stays up, and a fourth hand is words', { skip }, async () => {
  const srv = { hands: [QUILL, { userId: 'b', name: 'Bea' }, { userId: 'c', name: 'Cy' }, { userId: 'd', name: 'Dot' }], refuse: true };
  const pg = await open(true, srv);
  const go = pg.locator('.rh-pill').first().getByRole('button', { name: 'Go ahead' });
  await go.click();
  await pg.getByText('That didn’t go through. Quill (Ana) still has a hand up.').waitFor();
  assert.equal(await go.isEnabled(), true);
  assert.equal(await pg.locator('.rh-pill').count(), 3);
  assert.equal(await pg.locator('.rh-more').textContent(), 'One more hand is up');
  await pg.done();
});

test('a player raises, is told to go ahead, and hears nobody else’s', { skip }, async () => {
  const srv = {};
  const pg = await open(false, srv);
  const mine = pg.locator('#mine');
  assert.equal(await pg.locator('.tt-grab + .tt-raise').count(), 1, 'the phone’s Table line gets one too');
  await mine.click();
  await pg.waitForFunction(() => document.querySelector('p[role="status"]')?.textContent === 'Your hand is up.');
  assert.deepEqual(srv.puts, [['/campaigns/c1/player-screen/hand', { up: true }]]);
  assert.equal(await mine.getAttribute('aria-pressed'), 'true');
  assert.equal(await pg.locator('.tt-raise').getAttribute('aria-pressed'), 'true');
  await pg.news({ userId: 'tam', up: false, go: true });
  assert.equal(await pg.locator('.rh-pill').count(), 0);
  await pg.news({ userId: 'ana', up: false, go: true });
  await pg.getByRole('group', { name: 'Go ahead, the Director is listening' }).waitFor();
  assert.equal(await mine.getAttribute('aria-pressed'), 'false');
  assert.equal(srv.lists, 0, 'a player never asks for everyone’s hands');
  await pg.evaluate(() => w['raised-hand'].destroy(document.getElementById('host')));
  assert.equal(await pg.locator('.rh-box').count(), 0);
  await pg.done();
});

test('a hand the server refused goes back down and says so', { skip }, async () => {
  const pg = await open(false, { refuse: true });
  await pg.locator('#mine').click();
  await pg.getByText('Your hand didn’t go up. Try again.').first().waitFor();
  assert.equal(await pg.locator('#mine').getAttribute('aria-pressed'), 'false');
  await pg.done();
});
