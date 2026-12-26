// table_fate_browser.test.mjs — the fate line under a power roll, against the
// real table.js in a real Chromium. After the viewer's own power roll for their
// hero, one quiet line names the fate cards in their hand that could change it;
// a card is played through the bend route and the row shows only what the
// server answers; a bent roll arriving live replaces the row.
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
const scripts = {
  '/power_roll.js': readFileSync(join(root, 'internal/plugins/rolls/static/js/power_roll.js')),
  '/table.js': readFileSync(join(root, 'internal/plugins/rolls/static/js/table.js')),
  '/table.css': readFileSync(join(root, 'internal/plugins/rolls/static/css/table.css')),
  '/table_dice.js': readFileSync(join(root, 'internal/plugins/rolls/static/js/table_dice.js')),
};

const LINE = {
  declared: true, dice: '2d10', edge: 2, bane: -2, tiers: [11, 16], hero: 'Saatraaol', heroId: 'hero-1',
  characteristics: [{ key: 'might', label: 'Might', value: 1 }, { key: 'reason', label: 'Reason', value: null }],
};
const CARDS = [
  { deckId: 'd1', copyId: 'c1', heroId: 'hero-1', name: 'Steady hand', how: 'edge' },
  { deckId: 'd1', copyId: 'c2', heroId: 'hero-1', name: 'Grit', how: 'reroll' },
  { deckId: 'd1', copyId: 'c3', heroId: 'hero-2', name: 'Not mine', how: 'reroll' },
];

// script is what the page's fake server does; tests change it through window.script.
const page = (script) => `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/table.css"></head><body>
<header><div class="tt-host" data-widget="table" data-campaign-id="c1" data-user-id="u1" data-decks="true"><button type="button" class="tt-tab" data-tt-tab aria-expanded="false">Table</button><span data-tt-count hidden></span></div></header>
<main id="main">page</main>
<script>window.calls = []; window.THROWS = []; window.ANIMS = []; (function () { var a = Element.prototype.animate; Element.prototype.animate = function (kf, o) { window.ANIMS.push({ cls: this.className, keys: Object.keys(kf[0]).sort().join(',') }); return a.call(this, kf, o); }; })(); window.script = ${JSON.stringify(script)}; window.Chronicle = {
  tableDice: new Proxy({}, { get: (_, k) => (k === 'motion' ? () => window.MOTION || 'off' : k === 'throwInto' ? (tray, dice) => { window.THROWS.push(JSON.parse(JSON.stringify(dice))); return Promise.resolve(); } : () => '') }), escapeHtml: (v) => String(v), motionMs: (n, f) => f,
  apiFetch: (url, opts) => {
    window.calls.push({ url, method: opts && opts.method, body: opts && opts.body });
    const reply = (body, status = 200) => Promise.resolve({ ok: status < 400, status, json: () => Promise.resolve(body) });
    const s = window.script;
    if (/\\/rolls\\/power/.test(url)) return reply(s.power);
    if (/\\/decks\\/hand\\/bends/.test(url)) return reply(s.cards);
    if (/\\/copies\\/[^/]+\\/bend$/.test(url)) return s.bend(url, opts.body, reply);
    if (/\\/rolls$/.test(url) && opts && opts.method === 'POST') {
      const b = opts.body;
      return reply(Object.assign({ id: 'r1', origin: 'chronicle', rollerName: 'Kai', rollerId: 'u1', label: b.label, formula: b.formula, mode: 'public',
        dice: [{ sides: 10, value: 4 }, { sides: 10, value: 5 }], modifier: s.modifier, total: 9 + s.modifier, createdAt: new Date(Date.now() - (s.age || 1000)).toISOString() }, s.roll || {}));
    }
    if (/\\/rolls\\/settings/.test(url)) return reply({});
    if (/\\/rolls/.test(url)) return reply({ rolls: [], more: false });
    return reply(null, 404);
  },
  register: (n, d) => document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)),
};</script><script src="/power_roll.js"></script><script src="/table.js"></script></body></html>`;

const BENT = {
  rollId: 'r1', how: 'edge', note: 'Steady hand: bane turned into an edge', formula: '2d10+3', label: 'Might, edge', total: 12,
  dice: [{ sides: 10, value: 4 }, { sides: 10, value: 5 }], oldLabel: 'Might, bane', oldTotal: 8,
};

async function open(t, over = {}, viewport = { width: 1280, height: 800 }) {
  const script = Object.assign({
    power: LINE, cards: CARDS, modifier: -1,
    bend: (url, body, reply) => reply({ bend: window.BENT }),
  }, over);
  const bendSrc = script.bend.toString();
  script.bend = null;
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport })).newPage();
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (scripts[p]) return route.fulfill({ contentType: p.endsWith('.css') ? 'text/css' : 'text/javascript', body: scripts[p] });
    return route.fulfill({ contentType: 'text/html', body: page(script) });
  });
  await pg.goto('http://t.test/');
  await pg.evaluate(([src, bent]) => { window.BENT = bent; window.script.bend = new Function('return ' + src)(); }, [bendSrc, BENT]);
  await pg.waitForFunction(() => document.querySelector('.tt-host')._table);
  await pg.click('[data-tt-tab]');
  await pg.waitForFunction(() => document.querySelector('[data-tt-pstat="might"]'));
  return pg;
}

// banePower rolls Might with a bane, the roll the offers are built around.
async function banePower(pg) {
  await pg.click('[data-tt-pstep="-1"]');
  await pg.click('[data-tt-pstat="might"]');
  await pg.waitForSelector('#tt-log li[data-id="r1"]');
}

const fate = (pg) => pg.locator('[data-tt-fate-slot="r1"]');
const text = async (loc) => (await loc.innerText()).replace(/\s+/g, ' ').trim();

test('after a power roll for the hero, one line names the cards that could help', { skip }, async (t) => {
  const pg = await open(t);
  await banePower(pg);
  await pg.waitForFunction(() => /Fate could help/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
  assert.equal(await text(fate(pg)), 'Fate could help: Steady hand turns the bane into an edge (tier 2) · Grit rerolls a die');
  assert.ok(!/Not mine/.test(await text(fate(pg))), 'another hero\'s card is never offered');
  const asked = await pg.evaluate(() => window.calls.filter((c) => /hand\/bends/.test(c.url)).map((c) => c.url));
  assert.deepEqual(asked, ['/campaigns/c1/decks/hand/bends']);
  // The card names are quiet words, not bordered buttons.
  const border = await pg.locator('[data-tt-fate-pick="0"]').evaluate((b) => getComputedStyle(b).borderTopWidth);
  assert.equal(border, '0px');
});

test('with no bane the edge card is not offered, only the reroll', { skip }, async (t) => {
  const pg = await open(t, { modifier: 1 });
  await pg.click('[data-tt-pstat="might"]');
  await pg.waitForSelector('#tt-log li[data-id="r1"]');
  await pg.waitForFunction(() => /Fate could help/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
  assert.equal(await text(fate(pg)), 'Fate could help: Grit rerolls a die');
});

test('no line for a roll without the hero, with no cards, or older than ten minutes', { skip }, async (t) => {
  let pg = await open(t);
  await pg.click('[data-tt-pstat="reason"]'); // no sheet number, so no hero named
  await pg.waitForSelector('#tt-log li[data-id="r1"]');
  assert.equal(await pg.evaluate(() => window.calls.filter((c) => /hand\/bends/.test(c.url)).length), 0, 'the hand is not even read');
  assert.equal(await fate(pg).count(), 1);
  assert.equal(await text(fate(pg)), '');

  pg = await open(t, { cards: [] });
  await banePower(pg);
  await pg.waitForFunction(() => window.calls.some((c) => /hand\/bends/.test(c.url)));
  assert.equal(await text(fate(pg)), '');

  pg = await open(t, { age: 11 * 60 * 1000 });
  await banePower(pg);
  await pg.waitForFunction(() => window.calls.some((c) => /hand\/bends/.test(c.url)));
  assert.equal(await text(fate(pg)), '', 'a roll older than the window is not offered a card');
});

test('an edge card plays at once and the row shows the server\'s answer', { skip }, async (t) => {
  const pg = await open(t);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="0"]');
  await pg.waitForFunction(() => document.querySelector('#tt-log li[data-id="r1"] .tt-bent'));
  const sent = await pg.evaluate(() => window.calls.filter((c) => /\/bend$/.test(c.url)));
  assert.equal(sent.length, 1);
  assert.equal(sent[0].url, '/campaigns/c1/decks/d1/copies/c1/bend');
  assert.deepEqual(sent[0].body, { rollId: 'r1' }, 'the browser names a roll and nothing it worked out');
  assert.equal(await text(pg.locator('#tt-log li[data-id="r1"] .tt-bent')), 'Steady hand: bane turned into an edge');
  assert.match(await text(pg.locator('#tt-log li[data-id="r1"] .tt-tot')), /Tier 2 · 12/, 'the figure is the server\'s total');
  assert.match(await text(pg.locator('#tt-log li[data-id="r1"] .tt-l1')), /Might, edge/);
  assert.equal(await text(fate(pg)), '', 'the line goes after a bend');
});

test('a reroll asks which die, starting on the lower one, and sends that die', { skip }, async (t) => {
  const reroll = { ...BENT, how: 'reroll', note: 'Grit: rerolled a 5, got 8', label: 'Might, bane', formula: '2d10-1', total: 11, dice: [{ sides: 10, value: 4 }, { sides: 10, value: 8 }] };
  const pg = await open(t, { bend: (url, body, reply) => reply({ bend: Object.assign({}, window.REROLL) }) });
  await pg.evaluate((r) => { window.REROLL = r; }, reroll);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="1"]');
  const dieBtns = pg.locator('[data-tt-fate-die]');
  assert.equal(await dieBtns.count(), 2);
  assert.equal(await dieBtns.nth(0).getAttribute('aria-checked'), 'true', 'the 4 is the lower die, so it starts chosen');
  assert.equal(await dieBtns.nth(1).getAttribute('aria-checked'), 'false');
  assert.match(await text(fate(pg)), /Roll which die again with Grit\?/);
  // The keyboard reaches the dice: Tab moves to the next control, Enter chooses.
  await dieBtns.nth(1).focus();
  await pg.keyboard.press('Enter');
  assert.equal(await pg.locator('[data-tt-fate-die]').nth(1).getAttribute('aria-checked'), 'true');
  assert.equal(await pg.evaluate(() => document.activeElement.getAttribute('data-tt-fate-die')), '1', 'focus stays on the die chosen');
  await pg.click('[data-tt-fate-go]');
  await pg.waitForFunction(() => document.querySelector('#tt-log li[data-id="r1"] .tt-bent'));
  const sent = await pg.evaluate(() => window.calls.filter((c) => /\/bend$/.test(c.url)));
  assert.equal(sent[0].url, '/campaigns/c1/decks/d1/copies/c2/bend');
  assert.deepEqual(sent[0].body, { rollId: 'r1', die: 1 });
  assert.equal(await text(pg.locator('#tt-log li[data-id="r1"] .tt-bent')), 'Grit: rerolled a 5, got 8');
});

test('Never mind goes back to the line without playing anything', { skip }, async (t) => {
  const pg = await open(t);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="1"]');
  await pg.click('[data-tt-fate-cancel]');
  assert.match(await text(fate(pg)), /^Fate could help: Steady hand/);
  assert.equal(await pg.evaluate(() => window.calls.filter((c) => /\/bend$/.test(c.url)).length), 0);
});

test('a refusal is the server\'s own sentence and the cards are read again', { skip }, async (t) => {
  const pg = await open(t, { bend: (url, body, reply) => reply({ message: 'That roll was already bent.' }, 409) });
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="0"]');
  await pg.waitForFunction(() => /already bent/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
  assert.match(await text(fate(pg)), /That roll was already bent\./);
  assert.equal(await pg.evaluate(() => window.calls.filter((c) => /hand\/bends/.test(c.url)).length), 2, 'the hand was read again');
  assert.equal(await pg.locator('#tt-log li[data-id="r1"] .tt-bent').count(), 0, 'nothing on the row changed');
});

test('a bent roll arriving live replaces the row and shows its note', { skip }, async (t) => {
  const pg = await open(t, { cards: [] });
  await banePower(pg);
  assert.match(await text(pg.locator('#tt-log li[data-id="r1"] .tt-tot')), /Tier 1 · 8/);
  await pg.evaluate(() => {
    window.Chronicle.tableDice = window.Chronicle.tableDice;
    document.querySelector('.tt-host')._table.receive({
      id: 'r1', origin: 'chronicle', rollerName: 'Kai', rollerId: 'u1', label: 'Might, bane', formula: '2d10-1', mode: 'public',
      dice: [{ sides: 10, value: 4 }, { sides: 10, value: 9 }], modifier: -1, total: 12, createdAt: new Date().toISOString(),
      bent: 'Grit: rerolled a 5, got 9',
    }, true);
  });
  assert.match(await text(pg.locator('#tt-log li[data-id="r1"] .tt-tot')), /Tier 2 · 12/);
  assert.equal(await text(pg.locator('#tt-log li[data-id="r1"] .tt-bent')), 'Grit: rerolled a 5, got 9');
  // The same roll again changes nothing and adds no second row.
  await pg.evaluate(() => document.querySelector('.tt-host')._table.receive({ id: 'r1', rollerId: 'u1', label: 'Might, bane', formula: '2d10-1', mode: 'public', dice: [{ sides: 10, value: 4 }, { sides: 10, value: 9 }], modifier: -1, total: 12, createdAt: new Date().toISOString(), bent: 'Grit: rerolled a 5, got 9' }, true));
  assert.equal(await pg.locator('#tt-log li[data-id="r1"]').count(), 1);
});

test('someone else\'s roll bent live updates too, and an open offer for it goes', { skip }, async (t) => {
  const pg = await open(t);
  await banePower(pg);
  await pg.waitForFunction(() => /Fate could help/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
  await pg.evaluate(() => document.querySelector('.tt-host')._table.receive({
    id: 'r1', origin: 'chronicle', rollerName: 'Kai', rollerId: 'u1', label: 'Might, edge', formula: '2d10+3', mode: 'public',
    dice: [{ sides: 10, value: 4 }, { sides: 10, value: 5 }], modifier: 3, total: 12, createdAt: new Date().toISOString(), bent: 'Steady hand: bane turned into an edge',
  }, true));
  assert.equal(await text(fate(pg)), '', 'a roll bent elsewhere is no longer offered a card');
});

// The fate line drapes down from its result, honouring the motion level, and a
// reroll throws only the die that was rolled again, landing on the server's value.
test('the fate line drapes at full motion, fades under Calm and is plain at Off', { skip }, async (t) => {
  const seen = {};
  for (const level of ['full', 'calm', 'off']) {
    const pg = await open(t);
    await pg.evaluate((l) => { window.MOTION = l; }, level);
    await banePower(pg);
    await pg.waitForFunction(() => /Fate could help/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
    seen[level] = await pg.evaluate(() => window.ANIMS.filter((a) => /tt-fate/.test(a.cls)).map((a) => a.keys));
  }
  assert.deepEqual(seen.full, ['clipPath,transform'], 'Drape: clipped open, easing down');
  assert.deepEqual(seen.calm, ['opacity'], 'Calm fades in place');
  assert.deepEqual(seen.off, [], 'Off draws nothing');
});

test('the fate line drapes once, not again when it is redrawn in place', { skip }, async (t) => {
  const pg = await open(t);
  await pg.evaluate(() => { window.MOTION = 'full'; });
  await banePower(pg);
  await pg.waitForFunction(() => /Fate could help/.test(document.querySelector('[data-tt-fate-slot="r1"]').innerText));
  await pg.click('[data-tt-fate-pick="1"]');
  await pg.click('[data-tt-fate-cancel]');
  assert.equal(await pg.evaluate(() => window.ANIMS.filter((a) => /tt-fate/.test(a.cls)).length), 1);
});

test('a reroll throws the one die the server kept, and the row waits for it to land', { skip }, async (t) => {
  const reroll = { ...BENT, how: 'reroll', note: 'Grit: rerolled a 5, got 8', label: 'Might, bane', formula: '2d10-1', total: 11, dice: [{ sides: 10, value: 4 }, { sides: 10, value: 8, crit: '' }] };
  const pg = await open(t, { bend: (url, body, reply) => reply({ bend: Object.assign({}, window.REROLL) }) });
  await pg.evaluate((r) => {
    window.REROLL = r;
    window.MOTION = 'full';
    // The roll's own throw lands at once; the reroll's is held until the test lets it land.
    window.Chronicle.tableDice = { motion: () => 'full', svg: () => '', throwInto: (tray, dice) => {
      window.THROWS.push(JSON.parse(JSON.stringify(dice)));
      return window.THROWS.length < 2 ? Promise.resolve() : new Promise((res) => { window.land = res; });
    } };
  }, reroll);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="1"]');
  await pg.locator('[data-tt-fate-die]').nth(1).click();
  await pg.click('[data-tt-fate-go]');
  await pg.waitForFunction(() => window.THROWS.length === 2);
  assert.deepEqual(await pg.evaluate(() => window.THROWS[1]), [{ sides: 10, value: 8, crit: '' }], 'one die, at the value the server answered');
  assert.equal(await pg.locator('#tt-log li[data-id="r1"] .tt-bent').count(), 0, 'the row still shows the old roll while the die is in the air');
  await pg.evaluate(() => window.land());
  await pg.waitForFunction(() => document.querySelector('#tt-log li[data-id="r1"] .tt-bent'));
  assert.match(await text(pg.locator('#tt-log li[data-id="r1"] .tt-tot')), /11/);
});

test('an edge card throws nothing, and at motion Off a reroll lands at once', { skip }, async (t) => {
  let pg = await open(t);
  await banePower(pg);
  const before = await pg.evaluate(() => window.THROWS.length);
  await pg.click('[data-tt-fate-pick="0"]');
  await pg.waitForFunction(() => document.querySelector('#tt-log li[data-id="r1"] .tt-bent'));
  assert.equal(await pg.evaluate(() => window.THROWS.length), before, 'an edge changes the tier, not a die: nothing more is thrown');

  const reroll = { ...BENT, how: 'reroll', note: 'Grit: rerolled', formula: '2d10-1', total: 11, dice: [{ sides: 10, value: 4 }, { sides: 10, value: 8 }] };
  pg = await open(t, { bend: (url, body, reply) => reply({ bend: Object.assign({}, window.REROLL) }) });
  await pg.evaluate((r) => { window.REROLL = r; window.MOTION = 'off'; }, reroll);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="1"]');
  await pg.click('[data-tt-fate-go]');
  await pg.waitForFunction(() => document.querySelector('#tt-log li[data-id="r1"] .tt-bent'));
  assert.equal(await pg.evaluate(() => window.ANIMS.length), 0, 'nothing is animated at Off');
});

test('the die tiles take the kit corner and the shared type sizes', { skip }, async (t) => {
  const pg = await open(t);
  await banePower(pg);
  await pg.click('[data-tt-fate-pick="1"]');
  const tile = pg.locator('[data-tt-fate-die]').first();
  const read = () => tile.evaluate((b) => ({ r: getComputedStyle(b).borderTopLeftRadius, v: getComputedStyle(b.querySelector('b')).fontSize, l: getComputedStyle(b.querySelector('span')).fontSize }));
  assert.deepEqual(await read(), { r: '8px', v: '14px', l: '11px' });
  await pg.evaluate(() => document.documentElement.setAttribute('data-cz-kit', 'sharp'));
  assert.equal((await read()).r, '2px', 'Sharp squares the tile');
  await pg.evaluate(() => document.documentElement.setAttribute('data-cz-kit', 'ornate'));
  assert.equal((await read()).r, '10px', 'Ornate rounds it');
});

test('"Play this on a roll" opens the Table on its Rolls leaf, and never closes it', { skip }, async (t) => {
  const pg = await open(t);
  await pg.evaluate(() => document.querySelector('.tt-host')._table.closeTable());
  await pg.evaluate(() => window.dispatchEvent(new CustomEvent('chronicle:open-table', { detail: { leaf: 'rolls' } })));
  await pg.waitForSelector('#tt-drawer');
  assert.equal(await pg.getAttribute('[data-tt-tab]', 'aria-expanded'), 'true');
  await pg.evaluate(() => window.dispatchEvent(new CustomEvent('chronicle:open-table', { detail: { leaf: 'rolls' } })));
  assert.equal(await pg.getAttribute('[data-tt-tab]', 'aria-expanded'), 'true', 'asking again does not close it');
});

test('the Table\'s own throw draws a die at full motion and nothing at Off', { skip }, async (t) => {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport: { width: 800, height: 600 } })).newPage();
  await pg.route('http://t.test/**', (route) => {
    const p = new URL(route.request().url()).pathname;
    if (scripts[p]) return route.fulfill({ contentType: 'text/javascript', body: scripts[p] });
    return route.fulfill({ contentType: 'text/html', body: '<!doctype html><html><body><div id="tray" style="position:relative;width:400px;height:200px"></div><script src="/table_dice.js"></script></body></html>' });
  });
  await pg.goto('http://t.test/');
  const drawn = (level) => pg.evaluate(async (l) => {
    if (l) document.documentElement.setAttribute('data-motion', l); else document.documentElement.removeAttribute('data-motion');
    const tray = document.getElementById('tray');
    tray.textContent = '';
    const p = window.Chronicle.tableDice.throwInto(tray, [{ sides: 10, value: 8 }], { fromLeft: true });
    const during = tray.querySelectorAll('.td-die').length;
    await p;
    return during;
  }, level);
  assert.equal(await drawn(''), 1, 'full motion throws the die');
  assert.equal(await drawn('calm'), 1, 'Calm sets it down with a fade');
  assert.equal(await drawn('off'), 0, 'Off draws nothing and still resolves');
});

test('the edge row fits a narrow card with every step whole', { skip }, async (t) => {
  const pg = await open(t);
  for (const width of [200, 232, 290, 360]) {
    const cut = await pg.evaluate((w) => {
      const box = document.querySelector('.tt-power');
      box.style.boxSizing = 'border-box';
      box.style.width = w + 'px';
      const row = box.querySelector('.tt-pedge').getBoundingClientRect();
      const inner = box.getBoundingClientRect().right - 10;
      return Array.from(box.querySelectorAll('.tt-pedge button'))
        .filter((b) => b.getBoundingClientRect().right > Math.min(row.right, inner) + 1 || b.scrollWidth > b.clientWidth + 1)
        .map((b) => b.getAttribute('aria-label'));
    }, width);
    assert.deepEqual(cut, [], `steps cut off at ${width}px`);
  }
});
