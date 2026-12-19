// attributes_ref_markup_browser.test.mjs — a game system's {@category term}
// and {@category term|shown} markers read as plain words in the Attributes box,
// while a value that has none, and a non-text field, are shown as stored, and
// the edit form still holds the raw marker so a save never loses it.
//
// Runs boot.js and attributes.js in a real Chromium against a stubbed server.
// Skips locally, and fails under CI, when playwright or Chromium is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const EP = '/campaigns/c1/entities/e1/fields';

const FIELDS = [
  { key: 'plain', label: 'Plain', type: 'text' },
  { key: 'bare', label: 'Bare', type: 'textarea' },
  { key: 'piped', label: 'Piped', type: 'textarea' },
  { key: 'none', label: 'None', type: 'text' },
  { key: 'link', label: 'Link', type: 'url' },
  { key: 'count', label: 'Count', type: 'number' },
];
const DATA = {
  plain: 'the creature can {@movement shift} 2',
  bare: '{@condition taunted} and {@condition slowed}',
  piped: 'it {@condition taunted|taunts} you',
  none: 'Nothing to flatten',
  link: 'ftp://x/{@movement shift}',
  count: 7,
};

async function open(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext()).newPage();
  await pg.route('http://t.test/**', async (route) => {
    const p = new URL(route.request().url()).pathname;
    const file = { '/htmx.js': 'static/vendor/htmx.min.js', '/boot.js': 'static/js/boot.js', '/notifications.js': 'static/js/notifications.js', '/attributes.js': 'static/js/widgets/attributes.js' }[p];
    if (file) return route.fulfill({ contentType: 'text/javascript', body: readFileSync(join(root, file)) });
    if (p === EP) {
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify({
        fields: FIELDS, type_fields: FIELDS, fields_data: DATA, field_overrides: {}, shown: {},
      }) });
    }
    if (p.includes('/choices') || p.includes('/systems/')) return route.fulfill({ status: 404, body: '' });
    return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html><head><meta charset="utf-8">
<script src="/htmx.js"></script><script src="/boot.js"></script><script src="/notifications.js"></script><script src="/attributes.js"></script></head><body>
<div data-widget="attributes" data-editable="true" data-endpoint="${EP}" data-campaign-id="c1" style="width:420px"></div></body></html>` });
  });
  await pg.goto('http://t.test/');
  await pg.waitForSelector('[data-widget="attributes"] .cb-fact');
  return pg;
}

test('markers read as plain words, other values are untouched', { skip }, async (t) => {
  const pg = await open(t);
  const shown = (label) => pg.evaluate((l) => {
    const f = [...document.querySelectorAll('.cb-fact')].find((r) => r.querySelector('dt').textContent === l);
    return f.querySelector('dd').textContent;
  }, label);
  const cases = [
    ['Plain', 'the creature can shift 2'],
    ['Bare', 'taunted and slowed'],
    ['Piped', 'it taunts you'],
    ['None', 'Nothing to flatten'],
    ['Link', 'ftp://x/{@movement shift}'],
    ['Count', '7'],
  ];
  for (const [label, want] of cases) assert.equal(await shown(label), want, label);
});

test('the edit form keeps the raw marker', { skip }, async (t) => {
  const pg = await open(t);
  await pg.getByRole('button', { name: /edit/i }).first().click();
  await pg.waitForSelector('[data-widget="attributes"] input[type="text"], [data-widget="attributes"] textarea');
  const vals = await pg.evaluate(() => [...document.querySelectorAll('[data-widget="attributes"] input, [data-widget="attributes"] textarea')].map((i) => i.value));
  assert.ok(vals.includes('the creature can {@movement shift} 2'), JSON.stringify(vals));
});
