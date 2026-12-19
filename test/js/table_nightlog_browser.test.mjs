// table_nightlog_browser.test.mjs — the table log inside the players' screen's
// Tonight card, against the real table.js and table_nightlog.js in Chromium:
// the card draws tonight's lines under "Table log" and names the night, a
// half-typed line survives the card being redrawn for another reason, Enter
// adds a line and it appears, and with no night tonight the card is exactly
// what it was.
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
const js = (f) => readFileSync(join(root, 'internal/plugins/rolls/static/js', f));
const files = {
  '/table.js': ['text/javascript', js('table.js')],
  '/table_nightlog.js': ['text/javascript', js('table_nightlog.js')],
  '/table.css': ['text/css', readFileSync(join(root, 'internal/plugins/rolls/static/css/table.css'))],
};

const page = (night) => `<!doctype html><html><head><meta charset="utf-8"></head><body>
<header style="position:relative;height:56px"><div class="tt-host" data-widget="table" data-campaign-id="c1" data-user-id="u1" data-css="/table.css"><button type="button" class="tt-tab" data-tt-tab aria-expanded="false">Table</button></div></header>
<section data-dms-sec="tonight" style="width:340px"><span class="dms-sec-sum">What you were shown tonight</span><div id="card"></div></section>
<script>
window.posts = [];
let lines = ${JSON.stringify(night ? [
  { kind: 'line', id: 'l2', authorId: 'p9', authorName: 'Tobin Hale', at: '2026-10-10T21:20:00Z', html: 'limps on his left leg', audience: 'party', mine: false },
  { kind: 'line', id: 'l1', authorId: 'u1', at: '2026-10-10T21:12:00Z', html: '<a href="/campaigns/c1/entities/e1" data-mention-id="e1">Captain Sorrel</a> has a page', audience: 'party', mine: true },
] : [])};
window.Chronicle = {
  tableDice: new Proxy({}, { get: (_, k) => (k === 'motion' ? () => 'off' : () => '') }),
  escapeHtml: (v) => String(v).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';'), motionMs: (n, f) => f,
  apiFetch: (url, opts) => {
    const reply = (body, ok = true, status = 200) => Promise.resolve({ ok, status, json: () => Promise.resolve(body) });
    if (/\\/sessions\\/tonight\\/lines/.test(url)) return reply(${night ? "({ sessionId: 's1', date: '2026-10-10', name: 'Shattered Heroes', time: '19:00', canWrite: true, items: lines })" : "({ sessionId: '', canWrite: false, items: [] })"});
    if (/\\/sessions\\/s1\\/lines$/.test(url) && opts && opts.method === 'POST') {
      window.posts.push(opts.body);
      const it = { kind: 'line', id: 'new' + lines.length, authorId: 'u1', at: '2026-10-10T21:40:00Z', html: opts.body.text, audience: opts.body.audience, mine: true };
      lines = lines.concat([it]);
      return reply(it, true, 201);
    }
    if (/\\/table\\/shown/.test(url)) return reply({ items: [] });
    if (/\\/rolls/.test(url)) return reply({ rolls: [], more: false });
    return reply(null, false, 404);
  },
  register: (n, d) => document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)),
};</script><script src="/table_nightlog.js"></script><script src="/table.js"></script>
<script>const c = document.getElementById('card'); c.setAttribute('data-tt-mount', 'tonight'); Chronicle.tableLeaf.mount(c);</script></body></html>`;

async function open(t, night) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await (await browser.newContext({ viewport: { width: 1280, height: 800 }, timezoneId: 'UTC' })).newPage();
  await pg.route('http://t.test/**', (route) => {
    const f = files[new URL(route.request().url()).pathname];
    if (f) return route.fulfill({ contentType: f[0], body: f[1] });
    return route.fulfill({ contentType: 'text/html', body: page(night) });
  });
  const errors = [];
  pg.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, [], 'no script errors'));
  await pg.goto('http://t.test/');
  await pg.waitForFunction(() => document.querySelector('.tt-host')._table);
  return pg;
}

test('the Tonight card draws the table log and names the night', { skip }, async (t) => {
  const pg = await open(t, true);
  await pg.waitForSelector('[data-tt-nl]');
  const text = await pg.evaluate(() => document.getElementById('card').innerText);
  assert.match(text, /TABLE LOG/i);
  assert.ok(text.indexOf('9:12pm') < text.indexOf('9:20pm'), 'oldest first, in the viewer’s zone');
  assert.match(text, /Captain Sorrel has a page/);
  assert.match(text, /Tobin Hale/);
  assert.match(text, /Lines go to tonight’s game night/);
  assert.doesNotMatch(text, /Nothing shown yet/, 'the empty line does not repeat itself under a log');
  assert.equal(await pg.evaluate(() => document.querySelector('.dms-sec-sum').textContent), 'Shattered Heroes');
  assert.equal(await pg.locator('a[data-mention-id]').getAttribute('href'), '/campaigns/c1/entities/e1');
  assert.equal(await pg.locator('[data-nl-item="l1"] [data-nl-act]').count(), 2, 'edit and remove on the member’s own line');
  assert.equal(await pg.locator('[data-nl-item="l2"] [data-nl-act]').count(), 0, 'none on someone else’s');
});

test('a half-typed line survives the card being drawn again, and Enter adds it', { skip }, async (t) => {
  const pg = await open(t, true);
  await pg.waitForSelector('[data-tt-nl]');
  await pg.fill('#tt-nl-in', 'Ask Vey about the keeper');
  await pg.selectOption('#tt-nl-aud', 'me');
  // Something shown redraws the whole Tonight card.
  await pg.evaluate(() => document.querySelector('.tt-host')._table.receiveShown({ id: 'n9', kind: 'note', text: 'The door is warm.', shownAt: new Date().toISOString() }, true));
  await pg.waitForFunction(() => /The door is warm/.test(document.getElementById('card').textContent));
  assert.equal(await pg.inputValue('#tt-nl-in'), 'Ask Vey about the keeper');
  assert.equal(await pg.inputValue('#tt-nl-aud'), 'me');

  await pg.focus('#tt-nl-in');
  await pg.keyboard.press('Enter');
  await pg.waitForFunction(() => document.querySelectorAll('[data-nl-item]').length === 3);
  assert.deepEqual(await pg.evaluate(() => window.posts), [{ date: '2026-10-10', text: 'Ask Vey about the keeper', audience: 'me' }]);
  assert.equal(await pg.inputValue('#tt-nl-in'), '', 'the field is cleared');
  assert.match(await pg.locator('[data-nl-item]').last().innerText(), /Just me/);
  assert.equal(await pg.evaluate(() => document.activeElement && document.activeElement.id), 'tt-nl-in', 'ready for the next line');
});

test('with no night tonight the card is unchanged', { skip }, async (t) => {
  const pg = await open(t, false);
  await pg.waitForFunction(() => /Nothing shown yet/.test(document.getElementById('card').textContent));
  assert.equal(await pg.locator('[data-tt-nl]').count(), 0);
  assert.equal(await pg.evaluate(() => document.querySelector('.dms-sec-sum').textContent), 'What you were shown tonight');
});
