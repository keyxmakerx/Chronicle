// attributes_stance_browser.test.mjs — the stance pair: a page with both
// "stance" and "stance_truth" shows one row. The GM sees what players believe
// and, when the truth differs, "truly X" with a Reveal word; a player, or a GM
// with nothing to reveal, sees the plain value. Reveal sends a patch of the
// one key. The form puts the two selects in one row, and a Scribe, who is never
// sent the truth, gets only the plain select.
//
// Runs boot.js and attributes.js in a real Chromium against a stubbed server.
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const EP = '/campaigns/c1/entities/e1/fields';
const OPTS = ['Friendly', 'Neutral', 'Hostile', 'Hidden'];
// The stance row's own rules, cut from input.css so the layout assertions run
// on the real CSS rather than a copy.
const css = readFileSync(join(root, 'static/css/input.css'), 'utf8');
const STANCE_CSS = css.slice(css.indexOf('/* Stance row (attributes widget)'), css.indexOf('.ag-note {'));
const FIELDS = [
  { key: 'title', label: 'Title', type: 'text', section: 'Basics' },
  { key: 'stance', label: 'Stance', type: 'select', section: 'Basics', options: OPTS },
  { key: 'stance_truth', label: 'True stance', type: 'select', section: 'Basics', options: OPTS, gm_only: true },
];

// o.data is fields_data; o.sees is the answer's sees_gm; o.fields overrides the definitions.
async function open(t, o) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport: o.viewport || { width: 900, height: 700 } })).newPage();
  const puts = [];
  await pg.route('http://t.test/**', (route) => {
    const req = route.request();
    const p = new URL(req.url()).pathname;
    const file = { '/htmx.js': 'static/vendor/htmx.min.js', '/boot.js': 'static/js/boot.js', '/attributes.js': 'static/js/widgets/attributes.js' }[p];
    if (file) return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, file)) });
    if (p === EP && req.method() === 'PUT') {
      puts.push(JSON.parse(req.postData()));
      return route.fulfill({ status: o.putStatus || 200, contentType: 'application/json', body: '{}' });
    }
    if (p === EP) {
      const fields = o.fields || FIELDS;
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify({
        fields, type_fields: fields, fields_data: o.data, field_overrides: {}, shown: {}, sees_gm: o.sees,
      }) });
    }
    if (p.includes('/choices') || p.includes('/systems/')) return route.fulfill({ status: 404, body: '' });
    return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html data-gm-term="GM"><head><meta charset="utf-8">
<style>${STANCE_CSS}</style><script src="/htmx.js"></script><script src="/boot.js"></script><script src="/attributes.js"></script></head><body>
<div data-widget="attributes" data-endpoint="${EP}" data-campaign-id="c1" data-editable="true" style="width:420px"></div></body></html>` });
  });
  await pg.goto('http://t.test/');
  await pg.waitForSelector('[data-widget="attributes"] .card');
  return { pg, puts };
}

const rows = (pg) => pg.locator('.cb-fact');
const stanceText = async (pg) => (await pg.locator('.ag-stance').innerText()).replace(/\s+/g, ' ').trim();

test('GM sees one row with the truth and a Reveal word when they differ', { skip }, async (t) => {
  const { pg } = await open(t, { sees: true, data: { title: 'Mayor', stance: 'Friendly', stance_truth: 'Hostile' } });
  assert.equal(await rows(pg).count(), 2, 'Title and one Stance row, no second row for the truth');
  assert.equal(await stanceText(pg), 'Friendly \u00b7 truly Hostile Reveal');
  assert.equal(await pg.locator('.ag-truth[data-dm-only]').count(), 1, 'the GM-only wrapper carries data-dm-only');
});

test('Reveal sends a patch of the stance alone and the row then reads one value', { skip }, async (t) => {
  const { pg, puts } = await open(t, { sees: true, data: { title: 'Mayor', stance: 'Friendly', stance_truth: 'Hostile' } });
  await pg.getByRole('button', { name: 'Reveal' }).click();
  await pg.waitForFunction(() => !document.querySelector('.ag-reveal'));
  assert.deepEqual(puts, [{ fields_patch: { stance: 'Hostile' } }]);
  assert.equal(await stanceText(pg), 'Hostile');
});

test('a failed Reveal says so and keeps the control', { skip }, async (t) => {
  const { pg, puts } = await open(t, { sees: true, putStatus: 500, data: { stance: 'Friendly', stance_truth: 'Hostile' } });
  await pg.getByRole('button', { name: 'Reveal' }).click();
  await pg.waitForSelector('text=Could not reveal the stance');
  assert.equal(puts.length, 1);
  assert.equal(await pg.locator('.ag-reveal').count(), 1);
});

const plain = [
  ['truth equal to stance', { stance: 'Friendly', stance_truth: 'Friendly' }, true],
  ['truth empty', { stance: 'Friendly' }, true],
  ['player: the truth never arrives', { stance: 'Friendly' }, false],
];
for (const [name, data, sees] of plain) {
  test('plain value, no truth and no Reveal: ' + name, { skip }, async (t) => {
    const { pg } = await open(t, { sees, data });
    assert.equal(await stanceText(pg), 'Friendly');
    assert.equal(await pg.locator('.ag-truth, .ag-reveal').count(), 0);
  });
}

test('with only a stance field it is an ordinary select field', { skip }, async (t) => {
  const { pg } = await open(t, { sees: true, fields: FIELDS.slice(0, 2), data: { stance: 'Neutral' } });
  assert.equal(await stanceText(pg).catch(() => ''), '', 'no stance row of the pair');
  assert.equal(await pg.locator('.cb-fact-v').first().innerText(), 'Neutral');
  await pg.getByRole('button', { name: 'Edit' }).click();
  assert.equal(await pg.locator('.ag-pair').count(), 0);
  assert.equal(await pg.locator('select[data-field-key="stance"]').count(), 1);
});

test('the form puts both selects in one row and a save patches only what changed', { skip }, async (t) => {
  const { pg, puts } = await open(t, { sees: true, data: { stance: 'Friendly', stance_truth: 'Hostile' } });
  await pg.getByRole('button', { name: 'Edit' }).click();
  await pg.waitForSelector('.ag-pair');
  const boxes = await pg.locator('.ag-pair select').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().top));
  assert.equal(boxes.length, 2);
  assert.equal(boxes[0], boxes[1], 'side by side on a wide screen');
  assert.equal(await pg.locator('.ag-pair label').nth(0).innerText(), 'Players see');
  assert.equal(await pg.locator('.ag-pair label').nth(1).innerText(), 'Truly (only you)');
  await pg.locator('select[data-field-key="stance_truth"]').selectOption('Neutral');
  await pg.getByRole('button', { name: 'Done' }).click().catch(() => pg.getByRole('button', { name: /save|done/i }).first().click());
  await pg.waitForFunction(() => !document.querySelector('.ag-pair'));
  assert.deepEqual(puts, [{ fields_patch: { stance_truth: 'Neutral' } }]);
});

test('on a phone the two selects wrap to two lines', { skip }, async (t) => {
  const { pg } = await open(t, { sees: true, viewport: { width: 390, height: 800 }, data: { stance: 'Friendly', stance_truth: 'Hostile' } });
  await pg.evaluate(() => { document.querySelector('[data-widget="attributes"]').style.width = '300px'; });
  await pg.getByRole('button', { name: 'Edit' }).click();
  await pg.waitForSelector('.ag-pair');
  const tops = await pg.locator('.ag-pair select').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().top));
  assert.ok(tops[1] > tops[0], 'second select is below the first');
});

test('a Scribe, never sent the truth, gets only the plain Stance select', { skip }, async (t) => {
  const { pg } = await open(t, { sees: false, data: { stance: 'Friendly' } });
  await pg.getByRole('button', { name: 'Edit' }).click();
  await pg.waitForSelector('[data-field-key]');
  assert.equal(await pg.locator('select[data-field-key="stance"]').count(), 1);
  assert.equal(await pg.locator('[data-field-key="stance_truth"]').count(), 0);
});
