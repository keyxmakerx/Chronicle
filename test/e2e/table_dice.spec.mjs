// table_dice.spec.mjs — the Table's "My dice" leaf and how it throws rune dice.
//
// The real table.js, roll_dice.js and table.css run against a stub of the
// Chronicle global whose dice.roll records its arguments and whose apiFetch
// stands in for the server, including its check of a pick against the sets
// on offer. It pins: Rune 3D's "Throw a test set" throws real rune dice (not
// the flat 2D tray), your picks are saved with your account (PUT my-dice),
// every roll wears the dice the server settled for its roller on every
// screen, a roll that carries none wears the campaign's, only the offered
// sets are listed, a pick an older Table kept in the browser moves to the
// account once, and a Director who has fixed everyone's dice leaves a line
// instead of pickers.
//
// RUN: NODE_PATH="$(npm root -g)" node --test test/e2e/table_dice.spec.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(repoRoot, p), 'utf8');
const tableCSS = read('internal/plugins/rolls/static/css/table.css');
const tableJS = read('internal/plugins/rolls/static/js/table.js');
const rollDiceJS = read('internal/plugins/rolls/static/js/roll_dice.js');

const CATALOGUE = {
  sets: ['jewelled', 'oak', 'bone'].map((k) => ({ key: k, name: k.toUpperCase(), colours: [{ key: k + '-a', name: 'A' }, { key: k + '-b', name: 'B' }] })),
  crits: { succ: [{ key: 'godlight', name: 'Storm' }, { key: 'dragoneye', name: 'Dawn' }], fail: [{ key: 'pit', name: 'Grasp' }, { key: 'rift', name: 'Frost' }] },
};
const CAMPAIGN = { look: 'rune', diceSet: 'oak', diceColour: 'oak-b', critSucc: 'godlight', critFail: 'pit', quality: 'hd', playersPick: true, diceOffered: [] };
const NO_PICK = { set: '', colour: '', critSucc: '', critFail: '' };

const page = (settings, pick) => `<!doctype html><html><head><meta charset="utf-8"><style>:root{--dur-slide:360ms}[hidden]{display:none!important}${tableCSS}</style></head><body>
<header><div class="tt-host" data-widget="table" data-campaign-id="c1" data-user-id="u1" data-director="false" data-gm-term="Director">
<button type="button" class="tt-tab" data-tt-tab aria-expanded="false" aria-controls="tt-drawer"><span data-tt-count hidden></span></button></div></header>
<main id="main-content"></main>
<script>
window.__sockets = []; window.__rolls = []; window.__quick = 0; window.__puts = [];
window.__settings = ${JSON.stringify(settings)}; window.__pick = ${JSON.stringify(pick)};
window.WebSocket = function () { var s = { l: {}, addEventListener: function (t, f) { this.l[t] = f; }, close: function () {} }; window.__sockets.push(s); return s; };
function reply(ok, body) { return Promise.resolve({ ok: ok, status: ok ? 200 : 400, json: function () { return Promise.resolve(body); } }); }
window.Chronicle = {
  register: function (n, o) { window.__reg = o; },
  apiFetch: function (u, o) {
    var S = window.__settings;
    if (/my-dice/.test(u)) {
      if (o && o.method === 'PUT') {
        window.__puts.push(o.body);
        if (o.body.set && S.diceOffered.length && S.diceOffered.indexOf(o.body.set) < 0) return reply(false, { message: 'Pick one of the dice sets on offer.' });
        window.__pick = o.body;
      }
      return reply(true, { pick: window.__pick, effective: {}, mayPick: S.playersPick });
    }
    return reply(true, /settings/.test(u) ? S : { rolls: [], more: false });
  },
  escapeHtml: function (s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); },
  tableDice: { motion: function () { return 'full'; }, svg: function () { return '<svg viewBox="0 0 8 8"></svg>'; }, throwInto: function () { window.__quick++; return Promise.resolve(); } },
  dice: { roll: function (g, o) { window.__rolls.push({ groups: g, opts: o }); return Promise.resolve([]); }, catalogue: function () { return Promise.resolve(${JSON.stringify(CATALOGUE)}); } }
};
</script>
<script>${rollDiceJS}</script>
<script>${tableJS}</script>
<script>window.__reg.init(document.querySelector('.tt-host'));</script>
</body></html>`;

let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

// A real origin, so localStorage works as it does on the site.
async function load(ctx, settings, pick = NO_PICK) {
  const p = await ctx.newPage();
  await p.route('http://chronicle.test/', (r) => r.fulfill({ contentType: 'text/html', body: page(settings, pick) }));
  return p;
}

// Opens the Table with Rune 3D picked and waits for the settings to land.
async function open(settings = CAMPAIGN, pick = NO_PICK) {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 800 } });
  const p = await load(ctx, settings, pick);
  await p.goto('http://chronicle.test/');
  await p.click('[data-tt-tab]');
  await p.waitForSelector('[data-tt-look="rune"]');
  await p.click('[data-tt-look="rune"]');
  await p.waitForFunction(() => window.Chronicle.diceTable);
  return { p, close: () => ctx.close() };
}
const plain = (v) => JSON.parse(JSON.stringify(v));
const socketRoll = (p, payload) => p.evaluate((pl) => window.__sockets[0].l.message({ data: JSON.stringify({ type: 'roll.made', payload: pl }) }), payload);
const fromMara = (extra) => Object.assign({ id: 'r' + Math.random(), rollerId: 'u2', rollerName: 'Mara', formula: '1d20', total: 12, dice: [{ sides: 20, value: 12 }], createdAt: '2026-11-11T20:00:00Z' }, extra);

test('Throw a test set with Rune 3D throws real rune dice in the campaign dice, not the flat tray', async () => {
  const { p, close } = await open();
  await p.click('[data-tt-try]');
  await p.waitForFunction(() => window.__rolls.length === 1);
  const got = await p.evaluate(() => ({ quick: window.__quick, call: window.__rolls[0], table: window.Chronicle.diceTable }));
  await close();
  assert.equal(got.quick, 0, 'the 2D tray was not used');
  assert.deepEqual(got.call.groups[0].dice.map((d) => d.sides), [4, 6, 8, 10, 12, 20]);
  assert.deepEqual(plain(got.call.opts.table), { set: 'oak', colour: 'oak-b', succ: 'godlight', fail: 'pit', quality: 'hd' });
  assert.deepEqual(plain(got.table), plain(got.call.opts.table));
});

test('Quick 2D still throws into the tray', async () => {
  const { p, close } = await open();
  await p.click('[data-tt-look="quick"]');
  await p.click('[data-tt-try]');
  const got = await p.evaluate(() => ({ quick: window.__quick, rolls: window.__rolls.length }));
  await close();
  assert.deepEqual(got, { quick: 1, rolls: 0 });
});

test('your picks are saved with your account, not in this browser', async () => {
  const { p, close } = await open();
  await p.click('[data-tt-die="bone"]');
  await p.click('[data-tt-colour="bone-b"]');
  await p.click('[data-tt-mix]');
  // A mix starts from what plays now (the campaign's), so one tick in and one out leaves one.
  await p.click('[data-tt-crit="succ"][data-tt-key="dragoneye"]');
  await p.click('[data-tt-crit="succ"][data-tt-key="godlight"]');
  await p.click('[data-tt-crit="fail"][data-tt-key="rift"]');
  await p.waitForFunction(() => window.__puts.length === 5);
  await p.click('[data-tt-try]');
  const got = await p.evaluate(() => ({ mine: window.__rolls[0].opts.table, puts: window.__puts, kept: localStorage.getItem('chronicle.table.dice.c1.u1') }));
  await close();
  assert.deepEqual(plain(got.mine).set, 'bone');
  assert.deepEqual(plain(got.mine).succ, 'dragoneye');
  assert.ok(['pit', 'rift'].includes(plain(got.mine).fail), 'a roll plays one of the fail mix');
  assert.deepEqual(plain(got.puts).map((b) => [b.set, b.colour, b.critSucc, b.critFail]), [
    ['bone', '', '', ''], ['bone', 'bone-b', '', ''], ['bone', 'bone-b', 'godlight,dragoneye', ''],
    ['bone', 'bone-b', 'dragoneye', ''], ['bone', 'bone-b', 'dragoneye', 'pit,rift'],
  ]);
  assert.equal(got.kept, null, 'nothing is kept in the browser');
});

test('someone else\'s roll wears the dice it carries; one that carries none wears the campaign\'s', async () => {
  const { p, close } = await open();
  await socketRoll(p, fromMara({ rollerDice: { set: 'jewelled', colour: 'jewelled-b', critSucc: 'dragoneye', critFail: 'rift', own: true } }));
  await p.waitForFunction(() => window.__rolls.length === 1);
  await socketRoll(p, fromMara({}));
  await p.waitForFunction(() => window.__rolls.length === 2);
  const got = await p.evaluate(() => window.__rolls.map((r) => r.opts.table));
  await close();
  assert.deepEqual(plain(got[0]), { set: 'jewelled', colour: 'jewelled-b', succ: 'dragoneye', fail: 'rift', quality: 'hd' }, 'Mara\'s own dice');
  assert.deepEqual(plain(got[1]), { set: 'oak', colour: 'oak-b', succ: 'godlight', fail: 'pit', quality: 'hd' }, 'an older roll in the campaign\'s');
});

test('a roll\'s details name whose dice it was thrown in', async () => {
  const { p, close } = await open();
  await p.click('[data-tt-look="quick"]');
  await socketRoll(p, fromMara({ id: 'rd', rollerDice: { set: 'bone', colour: 'bone-b', critSucc: '', critFail: '', own: true } }));
  await p.waitForSelector('#tt-log [data-tt-row="rd"]');
  await p.click('#tt-log [data-tt-row="rd"]');
  await p.waitForFunction(() => /DiceMara’s BONE · B/.test(document.querySelector('#tt-det-rd').textContent));
  await close();
});

test('the campaign\'s own die follows the campaign again, and Back to the campaign\'s own clears the mix', async () => {
  const { p, close } = await open(CAMPAIGN, { set: 'bone', colour: 'bone-a', critSucc: 'dragoneye', critFail: '' });
  await p.waitForSelector('[data-tt-mixreset]:not([disabled])');
  await p.click('[data-tt-die="oak"]');
  await p.waitForFunction(() => window.__puts.length === 1);
  await p.click('[data-tt-mixreset]');
  await p.waitForFunction(() => window.__puts.length === 2 && document.querySelector('[data-tt-mixreset][disabled]'));
  const got = await p.evaluate(() => ({ table: window.Chronicle.diceTable, puts: window.__puts }));
  await close();
  assert.equal(got.table.set, 'oak');
  assert.equal(got.table.succ, 'godlight');
  assert.deepEqual(plain(got.puts), [{ set: '', colour: '', critSucc: 'dragoneye', critFail: '' }, NO_PICK]);
});

test('only the sets on offer are listed', async () => {
  const { p, close } = await open({ ...CAMPAIGN, diceOffered: ['oak', 'jewelled'] });
  const tiles = await p.$$eval('[data-tt-die]', (os) => os.map((o) => o.dataset.ttDie));
  await close();
  assert.deepEqual(tiles, ['jewelled', 'oak']);
});

// A themed set, as the settings answer lists it, and a catalogue that has it.
const THEMES = [{ set: 'vampire', note: 'Bats carry the dice in', succ: ['bloodcrown', 'bleeding'], fail: ['coffin'], only: true }];
const THEMED_CAT = {
  sets: [...CATALOGUE.sets, { key: 'vampire', name: 'Vampire', colours: [{ key: 'blood', name: 'Blood' }, { key: 'night', name: 'Night' }] }],
  crits: { succ: [...CATALOGUE.crits.succ, { key: 'bloodcrown', name: 'Blood crown' }, { key: 'bleeding', name: 'Bleeding' }], fail: [...CATALOGUE.crits.fail, { key: 'coffin', name: 'Coffin' }] },
};
const THEMED = { ...CAMPAIGN, themes: THEMES };
async function openThemed(pick = NO_PICK) {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 } });
  const p = await ctx.newPage();
  const html = page(THEMED, pick).replace(JSON.stringify(CATALOGUE), JSON.stringify(THEMED_CAT));
  await p.route('http://chronicle.test/', (r) => r.fulfill({ contentType: 'text/html', body: html }));
  await p.goto('http://chronicle.test/');
  await p.click('[data-tt-tab]');
  await p.click('[data-tt-look="rune"]');
  await p.waitForSelector('.tt-themes');
  return { p, close: () => ctx.close() };
}
const ticks = (p, kind) => p.$$eval(`[data-tt-crit="${kind}"]`, (bs) => bs.map((b) => (b.getAttribute('aria-pressed') === 'true' ? '+' : '') + b.dataset.ttKey));

test('themes are a radio group of cards that say what each brings; no theme shows the dice without one', async () => {
  const { p, close } = await openThemed();
  const got = await p.evaluate(() => ({
    cards: [...document.querySelectorAll('.tt-themes [role="radio"]')].map((b) => [b.textContent, b.getAttribute('aria-checked')]),
    group: document.querySelector('.tt-themes').getAttribute('role'),
    dice: [...document.querySelectorAll('[data-tt-die]')].map((b) => b.dataset.ttDie),
    line: document.querySelector('.tt-picks').textContent.includes('Plays the campaign’s 20s and 1s.'),
  }));
  await p.click('[data-tt-mix]');
  const succ = await ticks(p, 'succ');
  await close();
  assert.equal(got.group, 'radiogroup');
  assert.deepEqual(got.cards, [['No themeAny die, with the campaign’s 20s and 1s', 'true'], ['VampireBats carry the dice in · two 20s, one 1', 'false']]);
  assert.deepEqual(got.dice, ['jewelled', 'oak', 'bone'], 'a themed set is a theme, not a die');
  assert.equal(got.line, true);
  assert.deepEqual(succ, ['+godlight', 'dragoneye'], 'a crit kept to the Vampire dice is not offered on others');
});

test('picking a theme saves it whole, and its own 20s and 1s play at random', async () => {
  const { p, close } = await openThemed();
  await p.focus('[data-tt-theme=""]');
  await p.keyboard.press('ArrowDown');
  await p.waitForFunction(() => window.__puts.length === 1 && !document.querySelector('[data-tt-die]'));
  const focused = await p.evaluate(() => document.activeElement && document.activeElement.dataset.ttTheme);
  const line = await p.evaluate(() => document.querySelector('.tt-picks').textContent.includes('A different 20 or 1 from the theme plays on each roll.'));
  await p.click('[data-tt-mix]');
  const got = { succ: await ticks(p, 'succ'), fail: await ticks(p, 'fail'), tag: await p.textContent('[data-tt-key="bloodcrown"] small') };
  const seen = await p.evaluate(() => { const s = new Set(); for (let i = 0; i < 200; i++) s.add(window.Chronicle.diceTable.succ); return [...s].sort(); });
  await p.click('[data-tt-trycrit="succ"]');
  const tried = await p.evaluate(() => { const r = window.__rolls[window.__rolls.length - 1]; return { dice: r.groups[0].dice, succ: r.opts.table.succ, tray: r.opts.host && r.opts.host.id }; });
  const put = await p.evaluate(() => window.__puts[0]);
  await close();
  assert.deepEqual(plain(put), { set: 'vampire', colour: '', critSucc: '', critFail: '' });
  assert.equal(focused, 'vampire', 'the arrow key moves to the next card and keeps it focused');
  assert.equal(line, true);
  assert.deepEqual(got.succ, ['+bloodcrown', '+bleeding', 'godlight', 'dragoneye'], 'the theme\'s own come first, ticked');
  assert.deepEqual(got.fail, ['+coffin', 'pit', 'rift']);
  assert.equal(got.tag, 'Vampire');
  assert.deepEqual(seen, ['bleeding', 'bloodcrown'], 'rolls from elsewhere play one of the theme\'s 20s');
  assert.deepEqual(tried.dice, [{ sides: 20, value: 20, crit: 'succ' }]);
  assert.ok(['bloodcrown', 'bleeding'].includes(tried.succ));
  assert.equal(tried.tray, 'tt-ptray', 'Try a 20 throws in the card\'s tray');
});

test('the last tick stays ticked, and a mix equal to the theme\'s own is saved as none', async () => {
  const { p, close } = await openThemed({ set: 'vampire', colour: 'night', critSucc: 'bleeding', critFail: '' });
  const open = await p.getAttribute('[data-tt-mix]', 'aria-expanded');
  const last = await p.getAttribute('[data-tt-key="bleeding"]', 'aria-disabled');
  await p.click('[data-tt-key="bleeding"]', { force: true });
  await p.click('[data-tt-key="bloodcrown"]');
  await p.waitForFunction(() => window.__puts.length === 1);
  const got = await p.evaluate(() => window.__puts);
  await close();
  assert.equal(open, 'true', 'a mix of their own opens the shelves');
  assert.equal(last, 'true');
  assert.deepEqual(plain(got), [{ set: 'vampire', colour: 'night', critSucc: '', critFail: '' }]);
});

test('a pick this browser kept moves to the account once', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 800 } });
  const p = await load(ctx, CAMPAIGN);
  await p.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { sessionStorage.setItem('seeded', '1'); localStorage.setItem('chronicle.table.dice.c1.u1', JSON.stringify({ set: 'bone', colour: 'bone-a', succ: 'dragoneye', fail: '' })); } });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => window.__puts.length === 1 && window.Chronicle.diceTable && window.Chronicle.diceTable.set === 'bone');
  const got = await p.evaluate(() => ({ put: window.__puts[0], kept: localStorage.getItem('chronicle.table.dice.c1.u1') }));
  await ctx.close();
  assert.deepEqual(plain(got.put), { set: 'bone', colour: 'bone-a', critSucc: 'dragoneye', critFail: '' });
  assert.equal(got.kept, '');
});

test('a kept pick the server refuses is dropped and the campaign\'s dice stand', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 800 } });
  const p = await load(ctx, { ...CAMPAIGN, diceOffered: ['oak', 'jewelled'] });
  await p.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { sessionStorage.setItem('seeded', '1'); localStorage.setItem('chronicle.table.dice.c1.u1', JSON.stringify({ set: 'bone', colour: 'bone-a', succ: 'dragoneye', fail: '' })); } });
  await p.goto('http://chronicle.test/');
  await p.waitForFunction(() => window.__puts.length === 1 && localStorage.getItem('chronicle.table.dice.c1.u1') === '');
  const table = await p.evaluate(() => window.Chronicle.diceTable);
  await ctx.close();
  assert.deepEqual(plain(table), { set: 'oak', colour: 'oak-b', succ: 'godlight', fail: 'pit', quality: 'hd' });
});

test('when the Director has set everyone\'s dice there are no pickers, and your own rolls wear the campaign\'s', async () => {
  const { p, close } = await open({ ...CAMPAIGN, playersPick: false });
  const got = await p.evaluate(() => ({ pickers: document.querySelectorAll('.tt-themes, [data-tt-die], [data-tt-crit]').length, text: document.querySelector('#tt-drawer').textContent, table: window.Chronicle.diceTable }));
  await close();
  assert.equal(got.pickers, 0);
  assert.match(got.text, /Your Director has set everyone’s dice\./);
  assert.equal(got.table.set, 'oak');
});
