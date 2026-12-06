// ai_import_gm_tick_browser.test.mjs — the "Replace the text anyway" box on a
// page whose GM-only parts the AI's text would drop
// (fixtures/ai_import_gm_tick_review.html, kept current by a Go test). The
// box is easy to miss, so Apply asks twice while such a page answered Yes is
// unticked: the first press sends nothing, says how many pages will be
// skipped and goes to the box; the second sends. Ticking every box, or
// answering such a page No, lets the first press send.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const fragment = readFileSync(join(root, 'test', 'js', 'fixtures', 'ai_import_gm_tick_review.html'), 'utf8');
const SCRIPTS = { '/htmx.js': 'static/vendor/htmx.min.js', '/boot.js': 'static/js/boot.js', '/alpine.js': 'static/vendor/alpine.min.js', '/review.js': 'static/js/widgets/ai_import_review.js' };
const TYPES = { '.css': 'text/css', '.js': 'application/javascript', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };

async function open(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1000, height: 900 } });
  const errors = [];
  const sent = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.route('**/*', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    if (u.pathname === '/') {
      return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/app.css"><link rel="stylesheet" href="/static/css/ai_review.css"><script src="/htmx.js" defer></script><script src="/boot.js" defer></script><script src="/review.js" defer></script><script src="/alpine.js" defer></script></head><body style="margin:0;padding:12px"><div id="ai-import-review-host">${fragment}</div></body></html>` });
    }
    if (u.pathname.endsWith('/ai-workspace/import/commit')) {
      sent.push(req.postData() || '');
      return route.fulfill({ contentType: 'text/html', body: '<p id="done">Applied</p>' });
    }
    if (SCRIPTS[u.pathname]) return route.fulfill({ contentType: 'application/javascript', body: readFileSync(join(root, SCRIPTS[u.pathname])) });
    const file = join(root, u.pathname);
    if (existsSync(file)) return route.fulfill({ contentType: TYPES[u.pathname.slice(u.pathname.lastIndexOf('.'))] || 'application/octet-stream', body: readFileSync(file) });
    return route.fulfill({ status: 404, body: '' });
  });
  page.setDefaultTimeout(30000);
  await page.goto('http://review.test/', { waitUntil: 'load' });
  await page.waitForFunction(() => document.querySelector('#ai-import-review')?._x_dataStack);
  return { page, errors, sent };
}

const held = (page) => page.$eval('#ai-import-review', (f) => f._x_dataStack[0].gmHeld);
const notice = (page) => page.$eval('.air-gm-held', (e) => getComputedStyle(e).display === 'none' ? '' : e.innerText.replace(/\s+/g, ' ').trim());

test('Apply asks twice while a page would be skipped for its GM-only parts', { skip, timeout: 120000 }, async (t) => {
  const { page, errors, sent } = await open(t);
  assert.equal(await held(page), 2);
  assert.equal(await notice(page), '', 'nothing is said before Apply');
  await page.click('#ai-import-submit');
  await page.waitForTimeout(300);
  assert.equal(sent.length, 0, 'the first press sends nothing');
  assert.match(await notice(page), /^2 pages will be skipped: their GM-only parts would be lost\. .*press Apply again to skip them\.$/);
  assert.equal(await page.$$eval('.air-gm.is-asked', (e) => e.length), 2, 'both boxes are marked');
  assert.equal(await page.evaluate(() => document.activeElement?.name), 'page_0_replace_gm_confirmed', 'focus goes to the first box');
  await page.click('#ai-import-submit');
  await page.waitForSelector('#done');
  assert.equal(sent.length, 1, 'the second press sends');
  assert.ok(!sent[0].includes('replace_gm_confirmed'), 'nothing was ticked for the owner');
  assert.deepEqual(errors, []);
});

test('ticking every box, or answering No, lets the first press send', { skip, timeout: 120000 }, async (t) => {
  const { page, errors, sent } = await open(t);
  await page.check('input[name="page_0_replace_gm_confirmed"]');
  assert.equal(await held(page), 1);
  await page.check('input[name="page_1_include"][value="off"]');
  assert.equal(await held(page), 0);
  await page.click('#ai-import-submit');
  await page.waitForSelector('#done');
  assert.equal(sent.length, 1);
  assert.ok(sent[0].includes('page_0_replace_gm_confirmed=on'));
  assert.deepEqual(errors, []);
});

test('a ticked box goes quiet and a warned press is asked again once the set changes', { skip, timeout: 120000 }, async (t) => {
  const { page, sent } = await open(t);
  await page.click('#ai-import-submit');
  await page.check('input[name="page_0_replace_gm_confirmed"]');
  const quiet = await page.$eval('input[name="page_0_replace_gm_confirmed"]', (e) => getComputedStyle(e.closest('.air-gm')).outlineStyle);
  assert.equal(quiet, 'none', 'a ticked box loses its mark');
  await page.click('#ai-import-submit');
  await page.waitForTimeout(300);
  assert.equal(sent.length, 0, 'the set of skipped pages changed, so Apply asks again');
  assert.match(await notice(page), /^1 page will be skipped/);
});
