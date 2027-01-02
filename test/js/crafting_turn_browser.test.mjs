// crafting_turn_browser.test.mjs — "Your crafting turn", the slip on a hero's
// page (internal/plugins/crafting/static/js/crafting_turn.js) and the sheet the
// bench opens on (CraftingBlock.openSheet in crafting_block.js).
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'internal/plugins/crafting/static/js');
const JS = ['crafting_lib.js', 'crafting_tray.js', 'crafting_turns.js', 'crafting_block.js', 'crafting_turn.js'].map((f) => readFileSync(join(dir, f), 'utf8'));

const SLIP = '<section class="crt" data-widget="crafting-turn"><div class="crt-acts"><button data-crt="work">Take my turn</button><button data-crt="roll">Just roll</button></div><div data-crt-out hidden></div></section>';

const project = { id: 'p', recipeId: 'r', name: 'Sword', kind: 'Smithing', roll: '2d10', goal: 30, points: 0, rollsReady: 1, status: 'active', version: 1 };
const character = { character: { id: 'h', name: 'Nell' }, pack: { items: [] }, projects: [project, Object.assign({}, project, { id: 'q', name: 'Shield' })], benches: [], spoils: [], party: [],
  recipes: [{ id: 'r', name: 'Sword', kind: 'Smithing', bench: 'forge', goal: 30, roll: '2d10', needs: [], steps: [{ t: 'grind', turns: 3 }] }], settings: { skip: true, bane: true }, edge: 2, bane: -2 };
const rolled = { project: Object.assign({}, project, { points: 12, rollsReady: 0, version: 2 }), dice: [5, 7], sides: 10, terms: [{ text: '2d10', n: 12 }], total: 12, from: 0, to: 12, notes: ['A plain roll.'] };

async function page(t, rollStatus = 200) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await (await browser.newContext({ reducedMotion: 'reduce' })).newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await p.setContent('<!doctype html><html><body><main><div data-craft-turn>' + SLIP + '</div></main></body></html>');
  await p.evaluate(({ character, rolled, rollStatus }) => {
    window.sent = []; window.refreshed = 0;
    const impls = {};
    window.htmx = { trigger: (el, n) => { if (n === 'craft-turn') window.refreshed++; } };
    const json = (b, status = 200) => Promise.resolve({ ok: status < 400, status, json: () => Promise.resolve(b) });
    window.Chronicle = {
      register: (n, impl) => { impls[n] = impl; },
      escapeHtml: (x) => String(x).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';'),
      apiFetch: (url, o) => {
        window.sent.push((o && o.method || 'GET') + ' ' + url.replace('/campaigns/c/crafting', '') + (o && o.body ? ' ' + JSON.stringify(o.body) : ''));
        if (/\/roll$/.test(url)) return rollStatus === 200 ? json(rolled) : json({ message: 'No roll is ready.' }, rollStatus);
        if (/\/working$/.test(url)) return Promise.resolve({ ok: true, status: 204 });
        return json(JSON.parse(JSON.stringify(character)));
      },
      mountWidget: (el) => { const i = impls[el.dataset.widget]; if (i) i.init(el, Object.assign({}, el.dataset)); },
      destroyWidget: (el) => { const i = impls[el.dataset.widget]; if (i && i.destroy) i.destroy(el); }
    };
    window.start = () => impls['crafting-turn'].init(document.querySelector('.crt'), { campaignId: 'c', entityId: 'h', projectId: 'p', projectName: 'Sword' });
  }, { character, rolled, rollStatus });
  for (const content of JS) await p.addScriptTag({ content });
  await p.evaluate(() => window.start());
  return p;
}
const sent = (p, re) => p.evaluate((s) => window.sent.filter((x) => new RegExp(s).test(x)), re.source);

test('Just roll makes one plain roll and shows only that project', { skip }, async (t) => {
  const p = await page(t);
  await p.click('[data-crt=roll]');
  await p.waitForSelector('[data-crt-out] .crp-result');
  assert.deepEqual(await sent(p, /roll /), ['POST /projects/p/roll {"work":"skipped","bench":"","version":1}']);
  const text = await p.textContent('[data-crt-out]');
  assert.match(text, /12 of 30|0 → 12/);
  assert.doesNotMatch(text, /Shield|Recipes Nell knows/);
  assert.equal(await p.getAttribute('.crt', 'data-crt-busy'), '', 'a live update would take the result away');
  assert.equal(await p.evaluate(() => window.refreshed), 0);
  await p.click('[data-crt-out] [data-act=close]');
  assert.equal(await p.evaluate(() => window.refreshed), 1);
  assert.equal(await p.getAttribute('.crt', 'data-crt-busy'), null);
});

test('a roll that is gone says so and lets the slip go', { skip }, async (t) => {
  const p = await page(t, 409);
  await p.click('[data-crt=roll]');
  await p.waitForSelector('[data-crt-out] [data-act=close]');
  assert.match(await p.textContent('[data-crt-out]'), /No roll is ready\./);
  await p.click('[data-crt-out] [data-act=close]');
  assert.equal(await p.evaluate(() => window.refreshed), 1);
});

test('Take my turn raises the bench over an inert page, and every way out puts it back', { skip }, async (t) => {
  const p = await page(t);
  for (const out of ['[data-act=close]', '.crw-x', 'Escape']) {
    await p.evaluate(() => { window.sent = []; });
    await p.click('[data-crt=work]');
    await p.waitForSelector('.crw [data-bench]');
    assert.equal(await p.evaluate(() => document.querySelector('main').inert), true);
    assert.deepEqual(await sent(p, /working/), ['PUT /projects/p/working {"on":true}']);
    if (out === 'Escape') await p.keyboard.press('Escape'); else await p.click('.crw ' + out);
    await p.waitForSelector('.crw', { state: 'detached' });
    assert.equal(await p.evaluate(() => document.querySelector('main').inert), false, out);
    assert.equal(await p.evaluate(() => document.activeElement.dataset.crt), 'work', out);
    assert.deepEqual((await sent(p, /working/)).slice(1), ['PUT /projects/p/working {"on":false}'], out);
    assert.deepEqual(await sent(p, /roll /), [], 'putting the bench away never rolls');
  }
  assert.equal(await p.evaluate(() => window.refreshed), 3);
});
