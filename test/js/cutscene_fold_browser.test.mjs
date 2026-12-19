// cutscene_fold_browser.test.mjs — a tap scene nobody taps ends by itself and
// folds into the Table tab, and the stage then says where to watch it again.
// Real Chromium, the real engine and the real stage widget with a stand-in
// socket and API.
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
const ENGINE = readFileSync(join(root, 'static/js/cutscene_engine.js'));
const STAGE = readFileSync(join(root, 'static/js/widgets/cutscene_stage.js'));

const PAGE = (motion) => `<!doctype html><html${motion ? ` data-motion="${motion}"` : ''}><head><meta charset="utf-8"></head><body>
<header><button id="tab" data-tt-tab style="position:fixed;left:1000px;top:8px;width:40px;height:40px">T</button></header>
<main><button id="opener">page</button></main>
<script>
window.sockets = [];
window.WebSocket = function (url) { this.listeners = {}; window.sockets.push(this); };
window.WebSocket.prototype.addEventListener = function (n, f) { (this.listeners[n] = this.listeners[n] || []).push(f); };
window.WebSocket.prototype.close = function () {};
window.Chronicle = {
  register: function (name, def) { window.stageDef = def; },
  apiFetch: function (url) {
    var body = /\\/showings\\/s9$/.test(url) ? { showingId: 's9', scene: window.REPLAY } : [];
    return Promise.resolve({ ok: true, status: 200, json: function () { return Promise.resolve(body); } });
  }
};
</script>
<script src="/stage.js"></script></body></html>`;

// Black at once, so the scene's last layer is at 0 and the wait runs from there.
const scene = (wait, extra) => ({ id: 's1', name: 'The Drowned Bell', background: { kind: 'black' }, overlays: [], text: [], ending: { kind: 'tap', wait }, ...extra });

async function open(t, { motion = '', tab = true } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 720 } });
  const pg = await ctx.newPage();
  const errors = [];
  pg.on('pageerror', (e) => errors.push(String(e)));
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (p === '/static/js/cutscene_engine.js') return route.fulfill({ contentType: 'text/javascript', body: ENGINE });
    if (p === '/stage.js') return route.fulfill({ contentType: 'text/javascript', body: STAGE });
    if (p.startsWith('/static/js/fx/')) return route.fulfill({ status: 404, body: '' });
    return route.fulfill({ contentType: 'text/html', body: PAGE(motion) });
  });
  await pg.goto('http://t.test/');
  if (!tab) await pg.evaluate(() => document.getElementById('tab').remove());
  await pg.evaluate(() => {
    const el = document.createElement('div');
    document.body.appendChild(el);
    window.stageDef.init(el, { campaignId: 'c1', userId: 'u1' });
  });
  return { pg, errors };
}

// show is the socket telling this player a scene began.
const show = (pg, sc, id = 's1') => pg.evaluate(([sc, id]) => {
  const msg = { type: 'cutscene.show', campaignId: 'c1', payload: { showingId: id, scene: sc } };
  window.sockets[0].listeners.message.forEach((f) => f({ data: JSON.stringify(msg) }));
}, [sc, id]);

test('a scene nobody taps folds into the Table tab, then the note says where to watch it again', { skip }, async (t) => {
  const { pg, errors } = await open(t);
  await show(pg, scene(2.2));
  await pg.waitForSelector('.cs-cut');
  assert.equal(await pg.$('.cs-hint'), null, 'no note while the scene is up');
  // The wait runs out: the scene shrinks toward the middle of the tab.
  await pg.waitForSelector('.cs-cut.cs-cut-fold', { timeout: 6000 });
  const fold = await pg.evaluate(() => {
    const el = document.querySelector('.cs-cut');
    return { origin: el.style.transformOrigin, animating: el.getAnimations().length };
  });
  assert.deepEqual(fold, { origin: '1020px 28px', animating: 1 });
  await pg.waitForFunction(() => !document.querySelector('.cs-cut'), null, { timeout: 3000 });
  await pg.waitForSelector('.cs-hint');
  const note = await pg.evaluate(() => {
    const n = document.querySelector('.cs-hint');
    const tab = document.getElementById('tab').getBoundingClientRect();
    const r = n.getBoundingClientRect();
    return {
      role: n.getAttribute('role'),
      text: n.textContent,
      bold: [...n.querySelectorAll('b')].map((b) => b.textContent),
      under: r.top >= tab.bottom,
      inside: r.left >= 0 && r.right <= innerWidth,
      focused: !!document.activeElement.closest('.cs-hint')
    };
  });
  assert.deepEqual(note, { role: 'status', text: 'Watch it again any time: Table \u203a Tonight', bold: ['Table', 'Tonight'], under: true, inside: true, focused: false });
  // It ended by waiting, so the Table icon pulses once.
  await pg.waitForSelector('.cs-hint-ring');
  await pg.waitForFunction(() => !document.querySelector('.cs-hint-ring'), null, { timeout: 2000 });
  // Any click puts the note away.
  await pg.mouse.click(300, 400);
  await pg.waitForFunction(() => !document.querySelector('.cs-hint'));
  assert.deepEqual(errors, []);
});

test('the note leaves by itself after a few seconds', { skip }, async (t) => {
  const { pg } = await open(t);
  await show(pg, scene(2.2));
  await pg.waitForSelector('.cs-hint', { timeout: 9000 });
  await pg.waitForFunction(() => !document.querySelector('.cs-hint'), null, { timeout: 7000 });
});

test('a tap, Esc or the Director stopping it gives the note without the ring or the fold', { skip }, async (t) => {
  const { pg } = await open(t);
  await show(pg, scene(0));
  await pg.waitForSelector('.cs-cut');
  await pg.waitForTimeout(2200);
  await pg.mouse.click(300, 400);
  await pg.waitForSelector('.cs-hint');
  assert.equal(await pg.$('.cs-hint-ring'), null);
  assert.equal(await pg.evaluate(() => !!document.querySelector('.cs-cut-fold')), false);
  await pg.mouse.click(300, 400);
  await pg.waitForFunction(() => !document.querySelector('.cs-hint'));

  await show(pg, scene(0), 's2');
  await pg.waitForSelector('.cs-cut');
  await pg.evaluate(() => {
    const msg = { type: 'cutscene.stop', campaignId: 'c1', payload: { showingId: 's2' } };
    window.sockets[0].listeners.message.forEach((f) => f({ data: JSON.stringify(msg) }));
  });
  await pg.waitForSelector('.cs-hint');
  assert.equal(await pg.$('.cs-hint-ring'), null);
});

test('with no Table tab on the page the scene fades and there is no note', { skip }, async (t) => {
  const { pg } = await open(t, { tab: false });
  await show(pg, scene(2.2));
  await pg.waitForSelector('.cs-cut.cs-cut-leave', { timeout: 6000 });
  assert.equal(await pg.evaluate(() => !!document.querySelector('.cs-cut-fold')), false);
  await pg.waitForFunction(() => !document.querySelector('.cs-cut'));
  await pg.waitForTimeout(1200);
  assert.equal(await pg.$('.cs-hint'), null);
});

test('under Off motion the scene fades, the note shows and the ring stays away', { skip }, async (t) => {
  const { pg } = await open(t, { motion: 'off' });
  await show(pg, scene(2.2));
  await pg.waitForSelector('.cs-cut.cs-cut-leave', { timeout: 6000 });
  assert.equal(await pg.evaluate(() => !!document.querySelector('.cs-cut-fold')), false);
  await pg.waitForSelector('.cs-hint');
  assert.equal(await pg.evaluate(() => getComputedStyle(document.querySelector('.cs-hint')).transform), 'none');
  await pg.waitForTimeout(500);
  assert.equal(await pg.$('.cs-hint-ring'), null);
});

test('watching it again from the Tonight list says nothing about where to watch it', { skip }, async (t) => {
  const { pg } = await open(t);
  await pg.evaluate((sc) => { window.REPLAY = sc; }, scene(0));
  await pg.evaluate(() => window.Chronicle.cutscenes.watch('s9'));
  await pg.waitForSelector('.cs-cut');
  await pg.waitForTimeout(2200);
  await pg.mouse.click(300, 400);
  await pg.waitForFunction(() => !document.querySelector('.cs-cut'));
  await pg.waitForTimeout(1200);
  assert.equal(await pg.$('.cs-hint'), null);
});
