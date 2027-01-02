// hero_log_browser.test.mjs — the hero's log box (static/js/widgets/hero_log.js)
// under real HTMX, which draws the whole panel afresh after every line: who may
// read a line, and words not sent yet, must outlive that. The markup has the
// shape of character_panel.templ's heroLog.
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
const source = (f) => readFileSync(join(root, f), 'utf8');

const panel = (night) => '<section id="armory-panel-h1" hx-get="/panel" hx-trigger="armory-moved from:body" hx-swap="outerHTML">' +
  '<div data-hero-log data-widget="hero-log" data-hero-id="h1"><form hx-post="/log" hx-swap="none">' +
  '<textarea name="body" required></textarea>' +
  (night ? '<select name="audience"><option value="party">The party</option><option value="gm">You and the GM</option><option value="me">Only you</option></select>'
    : '<input type="checkbox" name="director_only" value="1">') +
  '<select name="item_id"><option value="">About an item</option><option value="i1">Lamp</option></select>' +
  '</form><p role="status" data-hl-said></p></div></section>';

async function open(t, { night = true } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const lines = [], state = { status: 204, night, hold: null };
  await p.route('**/*', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/log') {
      lines.push(Object.fromEntries(new URLSearchParams(route.request().postData())));
      if (state.hold) await state.hold;
      return route.fulfill({ status: state.status, headers: state.status < 300 ? { 'HX-Trigger': 'armory-moved' } : {}, body: '' });
    }
    if (path === '/panel') return route.fulfill({ contentType: 'text/html', body: panel(state.night) });
    return route.fulfill({ contentType: 'text/html', body: '<!doctype html><html><body>' + panel(night) + '</body></html>' });
  });
  await p.goto('http://chronicle.test/');
  await p.addScriptTag({ content: source('static/vendor/htmx.min.js') });
  await p.evaluate(() => {
    const defs = {};
    window.mount = (el) => defs['hero-log'] && el.querySelectorAll('[data-widget="hero-log"]').forEach((w) => { if (!w.mounted) { w.mounted = true; defs['hero-log'].init(w); } });
    window.Chronicle = { register: (n, d) => { defs[n] = d; } };
    document.addEventListener('htmx:afterSettle', () => window.mount(document));
  });
  await p.addScriptTag({ content: source('static/js/widgets/hero_log.js') });
  await p.evaluate(() => { window.mount(document); document.querySelector('section').first = true; });
  const redrawn = (n) => p.waitForFunction((n) => !document.querySelector('section').first && window.__n === n, n);
  await p.evaluate(() => { window.__n = 0; document.addEventListener('htmx:afterSettle', () => { window.__n++; }); });
  return { p, lines, state, redrawn };
}
const BODY = 'textarea[name="body"]', WHO = 'select[name="audience"]';

test('two private lines in a row are both private', { skip }, async (t) => {
  const { p, lines, redrawn } = await open(t);
  await p.selectOption(WHO, 'me');
  await p.click(BODY);
  await p.keyboard.type('The first');
  await p.keyboard.press('Enter');
  await redrawn(1);
  await p.keyboard.type('The second');
  await p.keyboard.press('Enter');
  await redrawn(2);
  await p.waitForFunction(() => document.querySelector('[data-hl-said]').textContent === 'Line added.');
  assert.deepEqual(lines.map((l) => [l.body, l.audience]), [['The first', 'me'], ['The second', 'me']]);
  assert.equal(await p.inputValue(BODY), '');
  assert.equal(await p.inputValue(WHO), 'me');
});

test('with no night on, the GM only tick stays too', { skip }, async (t) => {
  const { p, lines, redrawn } = await open(t, { night: false });
  await p.check('[name="director_only"]');
  await p.fill(BODY, 'One');
  await p.press(BODY, 'Enter');
  await redrawn(1);
  await p.keyboard.type('Two');
  await p.keyboard.press('Enter');
  await redrawn(2);
  assert.deepEqual(lines.map((l) => l.director_only), ['1', '1']);
});

test('a night starting or ending keeps who may read, in the other control', { skip }, async (t) => {
  const { p, lines, state, redrawn } = await open(t);
  const TICK = '[name="director_only"]';
  let n = 0;
  const change = async (night) => {
    state.night = night;
    await p.evaluate(() => window.htmx.trigger(document.body, 'armory-moved'));
    await redrawn(++n);
  };
  for (const who of ['gm', 'me']) {
    await p.selectOption(WHO, who);
    await change(false);
    assert.equal(await p.isChecked(TICK), true, who + ' is ticked');
    await p.fill(BODY, who);
    await p.press(BODY, 'Enter');
    await redrawn(++n);
    assert.equal(lines.at(-1).director_only, '1');
    await change(true);
    assert.equal(await p.inputValue(WHO), who, 'and comes back');
  }
  await p.selectOption(WHO, 'party');
  await change(false);
  assert.equal(await p.isChecked(TICK), false);
  await p.check(TICK);
  await change(true);
  assert.equal(await p.inputValue(WHO), 'gm', 'ticked is GM only');
  await change(false);
  await p.uncheck(TICK);
  await change(true);
  assert.equal(await p.inputValue(WHO), 'party');
});

// The choice must be back before the new box can take a key: no moment in
// between may show the widest choice.
test('the new box never stands there with another choice', { skip }, async (t) => {
  const { p, redrawn } = await open(t);
  await p.evaluate(() => {
    window.seen = [];
    const s = document.querySelector('select[name="audience"]');
    s.value = 'me';
    document.addEventListener('htmx:afterSwap', () => window.seen.push(document.querySelector('select[name="audience"]').value));
    window.htmx.trigger(document.body, 'armory-moved');
  });
  await redrawn(1);
  assert.deepEqual([...new Set(await p.evaluate(() => window.seen))], ['me']);
});

test('half-typed words, the cursor and the item outlive something else moving', { skip }, async (t) => {
  const { p, lines, redrawn } = await open(t);
  await p.selectOption(WHO, 'gm');
  await p.selectOption('[name="item_id"]', 'i1');
  await p.click(BODY);
  await p.keyboard.type('Half a ght');
  for (let i = 0; i < 3; i++) await p.keyboard.press('ArrowLeft');
  await p.evaluate(() => window.htmx.trigger(document.body, 'armory-moved'));
  await redrawn(1);
  await p.keyboard.type('thou');
  assert.equal(await p.inputValue(BODY), 'Half a thought');
  await p.keyboard.press('Enter');
  await redrawn(2);
  assert.deepEqual(lines, [{ body: 'Half a thought', audience: 'gm', item_id: 'i1' }]);
  assert.equal(await p.inputValue('[name="item_id"]'), '', 'the next line is about nothing yet');
});

test('a refused line comes back to the box, ahead of what was typed meanwhile', { skip }, async (t) => {
  const { p, lines, state, redrawn } = await open(t);
  state.status = 500;
  let release;
  state.hold = new Promise((r) => { release = r; });
  await p.selectOption(WHO, 'me');
  await p.fill(BODY, 'The first');
  await p.press(BODY, 'Enter');
  await p.keyboard.type('and more');
  await p.keyboard.press('Enter');
  await p.evaluate(() => window.htmx.trigger(document.body, 'armory-moved'));
  await redrawn(1);
  release();
  await p.waitForFunction((s) => document.querySelector(s).value.startsWith('The first'), BODY);
  assert.equal(await p.inputValue(BODY), 'The first and more');
  assert.equal(await p.inputValue(WHO), 'me');
  assert.equal(lines.length, 1);
});
