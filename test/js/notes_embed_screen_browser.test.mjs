// notes_embed_screen_browser.test.mjs — the screen mode of the app frame
// (static/js/notes_embed.js): the screen's own htmx requests go to the grant's
// routes with the token, a path outside the campaign gets no token, and a
// grant that stops working is reported to the parent, once per refused call.
//
// Runs the real boot.js, htmx and notes_embed.js in Chromium, framed by a
// stand-in parent at another origin, against a stand-in API.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const SHELL = '<!doctype html><html><head><meta charset="utf-8"></head><body>' +
  '<main id="notes-embed" data-campaign-id="c1" data-mode="screen">' +
  '<p data-embed-status></p><div data-embed-body></div></main>' +
  '<script src="/static/vendor/htmx.min.js"></script><script src="/static/js/boot.js"></script>' +
  '<script src="/static/js/notes_embed.js"></script></body></html>';

const PANEL = '<button id="step" hx-post="/campaigns/c1/dm-screen/time" hx-swap="none">Step</button>' +
  '<button id="away" hx-post="/elsewhere/x" hx-swap="none">Away</button>';

const PARENT = '<!doctype html><html><body><script>' +
  'window.got = [];' +
  'window.addEventListener("message", function (e) {' +
  '  if (e.origin !== "http://chronicle.test") return;' +
  '  got.push(e.data.type);' +
  '  if (e.data.type === "chronicle:embed-ready") e.source.postMessage({ type: "chronicle:notes-token", token: "cnt_t" }, "http://chronicle.test");' +
  '});' +
  '</script><iframe id="f" src="http://chronicle.test/embed" style="width:800px;height:600px"></iframe></body></html>';

async function setup(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  p.calls = [];
  p.revoked = false;
  await p.route('http://parent.test/**', (r) => r.fulfill({ contentType: 'text/html', body: PARENT }));
  await p.route('http://chronicle.test/**', async (r) => {
    const u = new URL(r.request().url());
    if (u.pathname.startsWith('/static/')) {
      const f = join(root, u.pathname);
      return existsSync(f) ? r.fulfill({ path: f }) : r.fulfill({ status: 404, body: '' });
    }
    if (u.pathname === '/embed') return r.fulfill({ contentType: 'text/html', body: SHELL });
    p.calls.push({ path: u.pathname, auth: r.request().headers()['authorization'] || '' });
    if (p.revoked) return r.fulfill({ status: 401, contentType: 'application/json', body: '{"message":"grant"}' });
    if (u.pathname === '/api/notes-app/campaigns/c1/screen/embed') return r.fulfill({ contentType: 'text/html', body: PANEL });
    return r.fulfill({ status: 204, body: '' });
  });
  await p.goto('http://parent.test/');
  const frame = await (await p.waitForSelector('#f')).contentFrame();
  await frame.waitForSelector('#step');
  // The dock processes its own panel for htmx when it mounts it.
  await frame.evaluate(() => htmx.process(document.body));
  return { p, frame };
}

test('the screen\'s htmx requests go to the grant routes with the token; other paths get none', { skip }, async (t) => {
  const { p, frame } = await setup(t);
  assert.deepEqual(p.calls[0], { path: '/api/notes-app/campaigns/c1/screen/embed', auth: 'Bearer cnt_t' });
  await frame.click('#step');
  await frame.click('#away');
  await new Promise((ok) => setTimeout(ok, 300));
  const step = p.calls.find((c) => c.path.endsWith('/dm-screen/time'));
  assert.deepEqual(step, { path: '/api/notes-app/campaigns/c1/dm-screen/time', auth: 'Bearer cnt_t' });
  const away = p.calls.find((c) => c.path.startsWith('/elsewhere'));
  assert.deepEqual(away, { path: '/elsewhere/x', auth: '' }, 'a path outside the campaign carries no token');
});

test('each call refused for a dead grant is told to the parent once', { skip }, async (t) => {
  const { p, frame } = await setup(t);
  p.revoked = true;
  await frame.click('#step');
  await frame.evaluate(() => Chronicle.apiFetch('/campaigns/c1/dm-screen/notes'));
  await new Promise((ok) => setTimeout(ok, 300));
  const told = await p.evaluate(() => got.filter((x) => x === 'chronicle:grant-rejected').length);
  assert.equal(told, 2, 'one notice per refused call, from htmx and from apiFetch');
});
