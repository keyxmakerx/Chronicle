// coming_up_answer_browser.test.mjs — answering a game night on Home's
// "Coming up" card: the press shows at once, a failed save puts the last
// saved answer back, the later dates fold open, and the bell and banner are
// asked to look again. The markup carries the attributes coming_up.templ
// writes.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const widget = readFileSync(join(here, '..', '..', 'static', 'js', 'widgets', 'coming_up.js'), 'utf8');

const answers = (date) => `
  <div class="cu-ans" role="group" data-cu-url="/campaigns/c1/sessions/s1/rsvp" data-cu-date="${date}">
    <button type="button" data-cu-status="accepted" aria-pressed="false">Going</button>
    <button type="button" data-cu-status="tentative" aria-pressed="false">Maybe</button>
    <button type="button" data-cu-status="declined" aria-pressed="false">Can’t</button>
  </div>`;

const markup = `
  <div data-widget="notification-bell"><span data-notif-badge></span></div>
  <div data-widget="callout"></div>
  <div id="card">
    <p data-cu-live></p>
    ${answers('2027-01-04')}
    <button type="button" data-cu-later aria-expanded="false" aria-controls="later">1 later date</button>
    <ul id="later" hidden><li>${answers('2027-01-11')}</li></ul>
  </div>`;

async function open(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent(markup);
  await page.evaluate(() => {
    window.sent = [];
    window.notices = [];
    window.reloads = [];
    window.htmx = { ajax: (method, url) => window.reloads.push(url) };
    window.Chronicle = {
      register: (name, def) => def.init(document.getElementById('card')),
      apiFetch: (url, opts) => new Promise((resolve) => {
        window.sent.push({ url, body: opts.body, settle: (ok) => resolve({ ok }) });
      }),
      notify: (msg) => window.notices.push(msg),
    };
  });
  await page.addScriptTag({ content: widget });
  return page;
}

const first = '#card > .cu-ans';
const pressed = (page, group = first) => page.$$eval(`${group} [aria-pressed="true"]`, (b) => b.map((x) => x.textContent.trim()));
const settle = (page, i, ok) => page.evaluate(([n, good]) => window.sent[n].settle(good), [i, ok]);

test('a press shows at once, names the date and refreshes the asks once saved', { skip }, async (t) => {
  const page = await open(t);
  await page.click(`${first} [data-cu-status="accepted"]`);
  assert.deepEqual(await pressed(page), ['Going']);
  assert.deepEqual(await page.evaluate(() => window.sent.map((s) => [s.url, s.body])),
    [['/campaigns/c1/sessions/s1/rsvp', { status: 'accepted', occurrenceDate: '2027-01-04' }]]);
  await settle(page, 0, true);
  assert.equal(await page.textContent('[data-cu-live]'), 'Going. Answer saved.');
  assert.deepEqual(await page.evaluate(() => window.reloads), ['/notifications/badge', '/notifications/call-to-action']);
  assert.deepEqual(await pressed(page), ['Going']);
});

test('a failed save puts the last saved answer back and says so', { skip }, async (t) => {
  const page = await open(t);
  await page.click(`${first} [data-cu-status="accepted"]`);
  await settle(page, 0, true);
  await page.click(`${first} [data-cu-status="declined"]`);
  await settle(page, 1, false);
  await page.waitForFunction(() => window.notices.length === 1);
  assert.deepEqual(await pressed(page), ['Going']);
});

test('a second press while saving is sent after the first', { skip }, async (t) => {
  const page = await open(t);
  await page.click(`${first} [data-cu-status="accepted"]`);
  await page.click(`${first} [data-cu-status="tentative"]`);
  assert.equal(await page.evaluate(() => window.sent.length), 1);
  await settle(page, 0, true);
  await page.waitForFunction(() => window.sent.length === 2);
  assert.equal(await page.evaluate(() => window.sent[1].body.status), 'tentative');
  assert.deepEqual(await pressed(page), ['Maybe']);
});

test('the later dates fold open and are answered on their own date', { skip }, async (t) => {
  const page = await open(t);
  await page.click('[data-cu-later]');
  assert.equal(await page.getAttribute('[data-cu-later]', 'aria-expanded'), 'true');
  await page.click('#later [data-cu-status="tentative"]');
  assert.equal(await page.evaluate(() => window.sent[0].body.occurrenceDate), '2027-01-11');
  assert.deepEqual(await pressed(page), []);
  await page.click('[data-cu-later]');
  assert.equal(await page.isHidden('#later'), true);
});
