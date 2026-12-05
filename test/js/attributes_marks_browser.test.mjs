// attributes_marks_browser.test.mjs — the mark on a hero's number: the Director
// and the hero's owner (the page's own answer says so, sheet_marks) read the hero's
// recent changes and the number that changed wears a quiet mark naming the card;
// a tap shows what happened and Undo; anyone else makes no request at all; a
// refusal or a failed read is no mark and no noise; the number never moves.
//
// Runs boot.js, sheet_marks.js and attributes.js in a real Chromium against a
// stubbed server. Needs playwright-core and a Chromium (see _browser_env.mjs);
// skips locally, and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const EP = '/campaigns/c1/entities/e1/fields';
const LIST = '/campaigns/c1/homebrew/sheet-changes';
const ago = (min) => new Date(Date.now() - min * 60000).toISOString();

const FIELDS = [
  { key: 'stamina', label: 'Stamina', type: 'number' },
  { key: 'recoveries', label: 'Recoveries', type: 'number' },
  { key: 'race', label: 'Race', type: 'text' },
];
const CHANGE = (id, card, by, min, over = {}) => ({
  id, source: 'card: ' + card, by: 'Kai', lines: ['Tam’s Stamina 20 → ' + (20 + by)], at: ago(min), canUndo: true,
  marks: [{ field: 'stamina', label: 'Stamina', by }], ...over,
});

// o.marks: whether the fields answer offers marks; o.list: the list route's answer or a status number.
async function open(t, o = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport: o.viewport || { width: 1280, height: 800 }, deviceScaleFactor: 1 })).newPage();
  const seen = { list: 0, undo: [], fields: 0 };
  let list = o.list === undefined ? { changes: [CHANGE('r1', 'Second wind', 5, 3)], truncated: false } : o.list;
  let stamina = 25;
  await pg.route('http://t.test/**', async (route) => {
    const req = route.request();
    const p = new URL(req.url()).pathname;
    const file = { '/htmx.js': 'static/vendor/htmx.min.js', '/boot.js': 'static/js/boot.js', '/notifications.js': 'static/js/notifications.js', '/sheet_marks.js': 'static/js/widgets/sheet_marks.js', '/attributes.js': 'static/js/widgets/attributes.js' }[p];
    if (file) return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, file)) });
    if (p === EP) {
      seen.fields++;
      if (o.hold) await o.hold;
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify({
        fields: FIELDS, type_fields: FIELDS, fields_data: { stamina, recoveries: 8, race: 'Elf' }, field_overrides: {}, shown: {},
        ...(o.marks === false ? {} : { sheet_marks: true }),
      }) });
    }
    if (p === LIST) {
      seen.list++;
      if (typeof list === 'number') return route.fulfill({ status: list, contentType: 'application/json', body: '{"message":"not found"}' });
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify(list) });
    }
    if (/\/runs\/[^/]+\/undo$/.test(p)) {
      seen.undo.push(p);
      stamina = 20;
      list = { changes: [], truncated: false };
      return route.fulfill({ contentType: 'application/json', body: '{"lines":["Undone"]}' });
    }
    if (p.includes('/choices') || p.includes('/systems/')) return route.fulfill({ status: 404, body: '' });
    return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html data-gm-term="GM"><head><meta charset="utf-8">
<script src="/htmx.js"></script><script src="/boot.js"></script><script src="/notifications.js"></script><script src="/sheet_marks.js"></script><script src="/attributes.js"></script></head><body style="font-family:sans-serif">
<div data-widget="attributes" data-endpoint="${EP}" data-campaign-id="c1" style="width:420px"></div></body></html>` });
  });
  await pg.goto('http://t.test/');
  if (!o.hold) await pg.waitForSelector('[data-widget="attributes"] .card');
  return { pg, seen, setList: (l) => { list = l; } };
}

const rowOf = (pg, key) => pg.locator('[data-mark-field="' + key + '"]');

test('the number that changed wears a quiet mark naming the card, and only that number', { skip }, async (t) => {
  const { pg } = await open(t);
  await pg.waitForSelector('[data-sm-mark="stamina"]');
  assert.equal((await pg.locator('[data-sm-mark="stamina"] .sm-t').innerText()).trim(), '+5 Second wind');
  assert.equal(await pg.locator('[data-sm-mark]').count(), 1, 'Recoveries did not change and wears nothing');
  // A button-weight word: no box, no fill.
  const css = await pg.locator('[data-sm-mark="stamina"]').evaluate((b) => { const s = getComputedStyle(b); return [s.borderTopWidth, s.backgroundColor, s.fontSize]; });
  assert.deepEqual(css, ['0px', 'rgba(0, 0, 0, 0)', '12.5px']);
  assert.match(await pg.locator('[data-sm-mark="stamina"]').getAttribute('aria-label'), /\+5 Second wind/);
});

test('the number never moves when the mark arrives', { skip }, async (t) => {
  const { pg, setList } = await open(t, { list: { changes: [], truncated: false } });
  await pg.waitForFunction(() => document.querySelectorAll('.cb-fact').length >= 2);
  const box = () => pg.evaluate(() => {
    const dd = [...document.querySelectorAll('.cb-fact')].find((f) => /Stamina/.test(f.textContent)).querySelector('dd');
    const r = document.createRange(); r.selectNodeContents(dd.firstChild);
    const n = r.getBoundingClientRect(), d = dd.getBoundingClientRect();
    return { x: n.x, y: n.y, w: n.width, h: d.height, top: d.top, rows: [...document.querySelectorAll('.cb-fact')].map((f) => f.getBoundingClientRect().top) };
  });
  const before = await box();
  setList({ changes: [CHANGE('r1', 'A card with a very long name that would wrap if it were allowed to', 5, 3)], truncated: false });
  await pg.evaluate(() => document.dispatchEvent(new CustomEvent('chronicle:deck-effects-changed', { detail: { heroId: 'e1' } })));
  await pg.waitForSelector('[data-sm-mark="stamina"]');
  const after = await box();
  assert.equal(after.x, before.x); assert.equal(after.y, before.y); assert.equal(after.w, before.w);
  assert.equal(after.h, before.h, 'the row keeps its height: the long name is clipped, never wrapped');
  assert.deepEqual(after.rows, before.rows, 'nothing below moves');
});

test('a tap shows the card, who played it, and Undo; Escape closes it and returns to the mark', { skip }, async (t) => {
  const { pg } = await open(t);
  const mark = pg.locator('[data-sm-mark="stamina"]');
  await mark.click();
  const panel = pg.locator('.sm-detail');
  await panel.waitFor();
  assert.equal(await mark.getAttribute('aria-expanded'), 'true');
  const said = (await panel.innerText()).replace(/\s+/g, ' ');
  assert.match(said, /Tam’s Stamina 20 → 25/);
  assert.match(said, /Second wind · played by Kai · 3 min ago/);
  assert.equal(await panel.locator('[data-sm-undo]').count(), 1);
  await pg.keyboard.press('Escape');
  await pg.waitForFunction(() => !document.querySelector('.sm-detail'));
  assert.equal(await mark.getAttribute('aria-expanded'), 'false');
  assert.equal(await pg.evaluate(() => document.activeElement.getAttribute('data-sm-mark')), 'stamina', 'focus returns to the mark');
  // Keyboard alone opens it.
  await mark.focus();
  await pg.keyboard.press('Enter');
  await pg.locator('.sm-detail').waitFor();
});

test('no Undo when the viewer may not, and several changes are one mark with "+N more"', { skip }, async (t) => {
  const { pg } = await open(t, { list: { truncated: false, changes: [
    CHANGE('r3', 'Second wind', 5, 1, { canUndo: false }), CHANGE('r2', 'Tonic', 2, 5), CHANGE('r1', 'Pact', -1, 9),
  ] } });
  await pg.waitForSelector('[data-sm-mark="stamina"]');
  assert.equal(await pg.locator('[data-sm-mark]').count(), 1, 'one mark for the field');
  assert.equal((await pg.locator('[data-sm-mark] .sm-t').innerText()).trim(), '+6 Second wind');
  await pg.locator('[data-sm-mark="stamina"]').click();
  assert.equal(await pg.locator('.sm-detail > .sm-row:first-child [data-sm-undo]').count(), 0, 'the newest may not be undone by this viewer');
  const more = pg.getByRole('button', { name: '+2 more' });
  await more.click();
  assert.equal(await pg.locator('[data-sm-undo]').count(), 2, 'the older two each have their own Undo');
  assert.match(await pg.locator('.sm-list').innerText(), /Tonic[\s\S]*Pact/);
});

test('Undo takes the change back, says so, and the mark and the number follow', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await pg.locator('[data-sm-mark="stamina"]').click();
  await pg.locator('[data-sm-undo]').click();
  await pg.waitForFunction(() => !document.querySelector('[data-sm-mark]'));
  assert.deepEqual(seen.undo, ['/campaigns/c1/homebrew/runs/r1/undo']);
  assert.match(await pg.locator('.cb-fact', { hasText: 'Stamina' }).innerText(), /20/);
  assert.match(await pg.locator('#chronicle-toasts').innerText(), /Undone\. The card stays where it is\./);
});

test('anyone the page did not offer marks to makes no request for them', { skip }, async (t) => {
  const { pg, seen } = await open(t, { marks: false });
  await pg.waitForTimeout(300);
  assert.equal(seen.list, 0);
  assert.equal(await pg.locator('[data-sm-mark]').count(), 0);
});

test('a refused or failed read is no mark and no noise', { skip }, async (t) => {
  for (const list of [404, 500]) {
    const { pg, seen } = await open(t, { list });
    const errors = [];
    pg.on('pageerror', (e) => errors.push(e.message));
    await pg.waitForTimeout(300);
    assert.ok(seen.list >= 1, 'it did ask');
    assert.equal(await pg.locator('[data-sm-mark]').count(), 0);
    assert.equal(await pg.locator('.text-red-500').count(), 0, 'no error is drawn in the box');
    assert.equal(await pg.locator('#chronicle-toasts .chronicle-toast').count(), 0, 'no toast');
    assert.deepEqual(errors, []);
    assert.match(await pg.locator('.cb-fact', { hasText: 'Stamina' }).innerText(), /25/, 'the number is still true');
  }
});

test('a play elsewhere on the page makes the marks read again', { skip }, async (t) => {
  const { pg, setList } = await open(t, { list: { changes: [], truncated: false } });
  assert.equal(await pg.locator('[data-sm-mark]').count(), 0);
  setList({ changes: [CHANGE('r9', 'Tonic', 3, 0)], truncated: false });
  await pg.evaluate(() => document.dispatchEvent(new CustomEvent('chronicle:deck-effects-changed', { detail: { heroId: 'e1' } })));
  await pg.waitForSelector('[data-sm-mark="stamina"]');
  setList({ changes: [], truncated: false });
  await pg.evaluate(() => window.dispatchEvent(new CustomEvent('chronicle:decks-changed')));
  await pg.waitForFunction(() => !document.querySelector('[data-sm-mark]'), null, { timeout: 4000 });
  // Another hero's change is not this hero's business.
  setList({ changes: [CHANGE('r10', 'Tonic', 3, 0)], truncated: false });
  await pg.evaluate(() => document.dispatchEvent(new CustomEvent('chronicle:deck-effects-changed', { detail: { heroId: 'someone-else' } })));
  await pg.waitForTimeout(300);
  assert.equal(await pg.locator('[data-sm-mark]').count(), 0);
});

test('a box taken down before its fields arrive starts no marks and keeps no listeners', { skip }, async (t) => {
  let release;
  const hold = new Promise((r) => { release = r; });
  const { pg, seen } = await open(t, { hold });
  await pg.waitForFunction(() => window.Chronicle && Chronicle.isMounted && Chronicle.isMounted(document.querySelector('[data-widget="attributes"]')));
  await pg.evaluate(() => Chronicle.destroyWidget(document.querySelector('[data-widget="attributes"]')));
  release();
  await pg.waitForTimeout(300);
  await pg.evaluate(() => document.dispatchEvent(new CustomEvent('chronicle:deck-effects-changed', { detail: { heroId: 'e1' } })));
  await pg.waitForTimeout(300);
  assert.equal(seen.list, 0, 'a late answer after destroy asked for marks');
  assert.equal(await pg.locator('[data-widget="attributes"] .card').count(), 0, 'a late answer after destroy drew the box');
});
