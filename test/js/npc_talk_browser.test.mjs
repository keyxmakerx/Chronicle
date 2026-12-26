// npc_talk_browser.test.mjs — a talk with an NPC as each side uses it: the
// Director's hero lands on a subject the same way by dragging, tapping and
// keyboard; a player's roll is sent once however often it is pressed; names are
// never markup; stepping away leaves a way back, and being asked to roll
// brings the talk back by itself.
//
// Runs npc_talk.js, npc_talk_view.js and hovercard.js in a real Chromium.
// Needs playwright-core and a Chromium (see _browser_env.mjs).

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const file = (p) => readFileSync(join(root, p), 'utf8');

const rows = [{ interest: 0, patience: -1 }, { interest: 1, patience: -1 }, { interest: 1, patience: 0 }];
const directorView = {
  on: true, director: true, entityId: 'n1', name: 'Hadrun', short: 'Hadrun', link: '/x', live: true, rev: 4, interest: 2, patience: 3, min: 0, max: 5, near: 2, candle: 3,
  manner: 'Hadrun is wary of you.', over: false, attitude: { slug: 'neutral', name: 'Neutral', text: '', interest: 2, patience: 3 },
  offer: { answer: 'No, but...', text: 'Less.' },
  options: [{ pick: 'legacy', name: 'Legacy', kind: 'appeal', text: 'Fame.', rows }, { pick: 'none', name: '', kind: 'none', text: '', rows }],
  turns: [], lieFits: false, canUndo: false, repeat: false, speakers: 0, heroes: [{ id: 'h1', name: 'Vessa', asks: true }],
  rules: { attitudes: [], motivations: [], language: [], ranges: ['11 or lower', '12 to 16', '17 or higher'], natural: [19, 20], words: {}, effects: {} },
};
const words = ['It goes badly', 'It could go either way', 'It goes well'];
const ask = (id) => ({
  id, hero: 'Vessa', stats: [{ key: 'reason', label: 'Reason', value: 1 }, { key: 'presence', label: 'Presence', value: 2 }], skills: [], skillValue: 2,
  rows: words.map((w, i) => ({ range: directorView.rules.ranges[i], words: w })),
});
const playerView = (more) => ({ on: true, name: '<img src=x onerror=window.__xss=1>', short: 'Hadrun', near: 2, candle: 3, manner: 'Hadrun is wary of you.', heroes: [{ id: 'h1', name: 'Vessa', hand: false }], ...more });

const page = (view) => `<!doctype html><html data-motion="off"><head><style>
:root{--z-scrim:30;--z-tab:49;--z-popup:50;--dur-micro:1ms;--dur-large:1ms;--ease-out:ease;--ease-slide:ease}body{margin:0;font:16px sans-serif}${file('static/css/paper.css')}${file('static/css/npc_talk.css')}</style></head><body>
<div id="app-topbar" style="height:50px"></div><main id="beside-row"><a id="other" href="#x">Another page</a></main>
<script>
window.__view = ${JSON.stringify(view).replace(/</g, '\\u003c')}; window.__sent = []; window.__defs = {};
window.WebSocket = function () { window.__ws = this; this.h = {}; this.addEventListener = (n, f) => { this.h[n] = f; }; this.close = () => {}; };
window.__tell = function (v) { window.__view = v; window.__ws.h.message({ data: JSON.stringify({ type: 'talk.changed', campaignId: 'c1' }) }); };
window.Chronicle = {
  register: (n, d) => { window.__defs[n] = d; }, notify: () => {}, reducedMotion: () => true, widgetReady: () => Promise.resolve(),
  escapeHtml: (s) => String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;'),
  escapeAttr: (s) => String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;'),
  apiFetch: () => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(window.__view) }),
  apiAction: (url, o) => { window.__sent.push([url, o.body]); return new Promise((r) => setTimeout(() => r(window.__answer), 60)); },
};
</script>
<script>${file('static/js/hovercard.js')}</script><script>${file('static/js/widgets/npc_talk_view.js')}</script><script>${file('static/js/widgets/npc_talk.js')}</script>
<div id="mount" data-widget="npc-talk" data-campaign-id="c1"></div>
<script>Chronicle.talkStyles = () => Promise.resolve(); __defs['npc-talk'].init(document.getElementById('mount'));</script></body></html>`;

let browser = null;
after(async () => { if (browser) await browser.close(); });
async function open(view, size = { width: 1280, height: 800 }) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const p = await browser.newPage({ viewport: size });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  await p.route('http://t.test/**', (r) => r.fulfill({ contentType: 'text/html', body: page(view) }));
  await p.goto('http://t.test/');
  await p.waitForSelector('.tks-stage .tks-ui > *');
  return { p, errors };
}
const sent = (p) => p.evaluate(() => window.__sent);

test('the hero lands on a subject by dragging, by tapping and by keyboard', { skip }, async () => {
  const legacy = '[data-tka="pick:legacy"]', hero = '.tks-hr', check = '[data-tka="ask"]';
  const ways = {
    drag: async (p) => {
      const a = await p.locator(hero).boundingBox(), b = await p.locator(legacy).boundingBox();
      await p.mouse.move(a.x + 20, a.y + 10);
      await p.mouse.down();
      await p.mouse.move(b.x + 20, b.y + 10, { steps: 8 });
      await p.mouse.up();
    },
    tap: async (p) => { await p.click(hero); await p.click(legacy); },
    keys: async (p) => { await p.focus(hero); await p.keyboard.press('Enter'); await p.focus(legacy); await p.keyboard.press('Enter'); },
  };
  for (const [way, go] of Object.entries(ways)) {
    const { p, errors } = await open(directorView);
    await go(p);
    await p.waitForSelector(check, { timeout: 3000 }).catch(() => assert.fail(`${way}: the check never opened`));
    assert.deepEqual(await sent(p), [], `${way}: nothing is sent before the Director asks`);
    if (way === 'keys') assert.equal(await p.evaluate(() => !!document.activeElement.closest('.tks-st')), true, 'the keyboard goes on from the check');
    await p.click(check);
    const s = await sent(p);
    assert.equal(s.length, 1);
    assert.deepEqual([s[0][1].do, s[0][1].hero, s[0][1].pick, s[0][1].rev], ['ask', 'h1', 'legacy', 4]);
    assert.deepEqual(errors, []);
    await p.close();
  }
});

test("a subject's card opens beside it, not over it", { skip }, async () => {
  const { p } = await open(directorView);
  await p.hover('[data-tka="pick:legacy"]');
  await p.waitForSelector('#chc.chc--show');
  const [card, tile] = [await p.locator('#chc').boundingBox(), await p.locator('[data-tka="pick:legacy"]').boundingBox()];
  assert.ok(card.x >= tile.x + tile.width || card.x + card.width <= tile.x, JSON.stringify({ card, tile }));
  await p.close();
});

test('a player rolls once, and names are never markup', { skip }, async () => {
  const { p, errors } = await open(playerView({ ask: ask('a1') }));
  assert.equal(await p.evaluate(() => window.__xss), undefined);
  assert.match(await p.locator('.tks-name').innerText(), /<img/);
  assert.equal(await p.locator('[data-tka="stat:presence"]').getAttribute('aria-pressed'), 'true', 'the best one is picked to start with');
  await p.evaluate((v) => { window.__answer = v; }, { roll: { dice: [6, 5], stat: 'Presence', statValue: 2, skill: '', skillValue: 0, total: 13 }, row: 2, words: 'Hadrun is listening.', talk: playerView() });
  await p.evaluate(() => { for (let i = 0; i < 3; i++) { const b = document.querySelector('[data-tka="roll"]'); if (b) b.click(); } });
  await p.waitForSelector('text=Hadrun is listening.');
  assert.deepEqual(await sent(p), [['/campaigns/c1/talk/roll', { ask: 'a1', stat: 'presence', skill: '' }]]);
  assert.match(await p.locator('.tks-hit').innerText(), /12 to 16/);
  // The roll stays on show after the talk ends, until its player closes it.
  await p.evaluate(() => window.__tell({ on: false }));
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.tks-tray').count(), 1);
  await p.click('[data-tka="close"]');
  await p.waitForSelector('.tks-stage', { state: 'detached' });
  assert.equal(await p.evaluate(() => document.getElementById('beside-row').inert), false, 'the page behind is usable again');
  assert.deepEqual(errors, []);
  await p.close();
});

// held presses the roll and leaves the server's answer waiting.
async function held() {
  const { p, errors } = await open(playerView({ ask: ask('a1') }));
  await p.evaluate(() => { window.Chronicle.reducedMotion = () => false; window.Chronicle.apiAction = () => new Promise((yes, no) => { window.__yes = yes; window.__no = no; }); });
  await p.click('[data-tka="roll"]');
  return { p, errors, res: { roll: { dice: [6, 5], stat: 'Presence', statValue: 2, skill: '', skillValue: 0, total: 13 }, row: 2, words: 'Hadrun is listening.', talk: playerView() } };
}
const closes = async (p) => {
  await p.waitForSelector('text=Hadrun is listening.');
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.tks-tray').count(), 1, 'the result is still there to read');
  await p.click('[data-tka="close"]');
  await p.waitForSelector('.tks-stage', { state: 'detached', timeout: 3000 });
  assert.equal(await p.evaluate(() => document.getElementById('beside-row').inert), false);
};

test('a talk that ends while the dice are rolling still shows the roll, and closing it closes the talk', { skip }, async () => {
  for (const when of ['before the answer', 'while they tumble']) {
    const { p, errors, res } = await held();
    if (when === 'before the answer') await p.evaluate(() => window.__tell({ on: false }));
    else { await p.evaluate((v) => window.__yes(v), res); await p.waitForSelector('.tks-spin'); await p.evaluate(() => window.__tell({ on: false })); }
    await p.waitForTimeout(100);
    if (when === 'before the answer') await p.evaluate((v) => window.__yes(v), res);
    await closes(p);
    assert.deepEqual(errors, [], when);
    await p.close();
  }
  // Too late to count: there is no result, so nothing holds the page.
  const { p } = await held();
  await p.evaluate(() => window.__tell({ on: false }));
  await p.waitForTimeout(100);
  await p.evaluate(() => window.__no(new Error('The talk is over.')));
  await p.waitForSelector('.tks-stage', { state: 'detached', timeout: 3000 });
  await p.close();
});

test('on a phone the heroes stay in view with a subject to drag them to, below the face', { skip }, async () => {
  const many = { ...directorView, options: ['legacy', 'a', 'b', 'c', 'd', 'e', 'f', 'g'].map((pick) => ({ ...directorView.options[0], pick })).concat(directorView.options[1]) };
  many.rules = { ...many.rules, motivations: many.options.slice(0, 8).map((x) => ({ slug: x.pick, name: 'Subject ' + x.pick, cares: '', offends: '' })) };
  many.heroes = ['Vessa', 'Nib', 'Corvane of the Long Road', 'Orrin Vale'].map((name, i) => ({ id: 'h' + (i + 1), name, asks: true, hand: i === 2 }));
  for (const size of [{ width: 390, height: 800 }, { width: 360, height: 600 }]) {
    const { p } = await open(many, size);
    const box = (sel) => p.locator(sel).first().boundingBox();
    const [hand, tile, mid] = [await box('.tks-hd'), await box('.tks-tl'), await box('.tks-mid')];
    const at = JSON.stringify({ size, hand, tile, mid });
    assert.ok(hand.x >= 0 && hand.x + hand.width <= size.width && hand.y + hand.height <= size.height, 'the raised hand is in view ' + at);
    assert.ok(tile.y + tile.height <= mid.y + mid.height, 'a whole subject is in view ' + at);
    assert.ok(mid.y - 50 >= 150, 'the face has the top ' + at);
    // Held at the edge, the list moves until its last subject is in reach.
    await p.mouse.move(hand.x + 20, hand.y + 20);
    await p.mouse.down();
    await p.mouse.move(80, mid.y + mid.height - 12, { steps: 5 });
    await p.waitForFunction(() => { const m = document.querySelector('.tks-mid'); return m.scrollTop > 0 && m.scrollTop + m.clientHeight >= m.scrollHeight - 1; });
    const last = await box('[data-tka="pick:none"]');
    await p.mouse.move(last.x + 30, last.y + 20, { steps: 3 });
    await p.mouse.up();
    await p.waitForSelector('text=Something else');
    await p.click('[data-tka="ask"]');
    assert.deepEqual((await sent(p)).map((s) => [s[1].hero, s[1].pick]), [['h3', 'none']]);
    await p.close();
  }
});

test('stepping away leaves a way back, and being asked to roll brings the talk back', { skip }, async () => {
  const { p } = await open(playerView());
  await p.click('[data-tka="away"]');
  await p.waitForSelector('.tks-pill');
  assert.equal(await p.locator('.tks-stage').count(), 0);
  await p.evaluate((v) => window.__tell(v), playerView({ manner: 'Hadrun leans in.' }));
  await p.waitForTimeout(100);
  assert.equal(await p.locator('.tks-stage').count(), 0, 'a change alone does not take the page away again');
  await p.evaluate((v) => window.__tell(v), playerView({ ask: ask('a2') }));
  await p.waitForSelector('.tks-stage .tks-tray');
  assert.equal(await p.locator('.tks-pill').count(), 0);
  await p.close();
});

test("the person's own Screen and what opens from the top bar stay over the talk", { skip }, async () => {
  const { p } = await open(playerView({ ask: ask() }));
  await p.evaluate(() => {
    // Where these sit without a talk on the page: static/css/input.css and the bar's z-20.
    document.getElementById('app-topbar').style.cssText += ';position:relative;isolation:isolate';
    document.head.insertAdjacentHTML('beforeend', '<style>#app-topbar{z-index:20}.dms-dock{position:fixed;z-index:15;top:50px;right:0;bottom:0;width:320px}</style>');
    document.getElementById('app-topbar').insertAdjacentHTML('beforeend', '<div id="opened" style="position:absolute;top:100%;left:300px;width:200px;height:200px"></div>');
    document.body.insertAdjacentHTML('beforeend', '<aside class="dms-dock"></aside>');
    document.documentElement.classList.add('dms-docked');
  });
  const over = (x, y) => p.evaluate(([x, y]) => { const e = document.elementFromPoint(x, y); return e.id || e.className; }, [x, y]);
  assert.equal(await over(400, 150), 'opened');
  assert.equal(await over(1200, 400), 'dms-dock');
  const stage = await p.locator('.tks-stage').boundingBox(), tray = await p.locator('.tks-tray').boundingBox();
  assert.equal(stage.x + stage.width, 960, 'the talk ends where the Screen begins');
  assert.ok(tray.x + tray.width <= 960, 'the roll is not under the Screen');
  await p.close();
});
