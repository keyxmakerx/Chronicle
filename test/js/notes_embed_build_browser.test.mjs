// notes_embed_build_browser.test.mjs — the builders' mode of the app frame
// (static/js/notes_embed.js): the game system's scripts arrive behind the
// grant and run in order, the builder's page calls go to the grant's build
// routes, anything else is refused without being sent, and what the builder
// says reaches the parent.
//
// Runs the real boot.js, htmx and notes_embed.js in Chromium, framed by a stand-in
// parent at another origin, against a stand-in API and a small widget.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const shell = (mode) => '<!doctype html><html><head><meta charset="utf-8"></head><body>' +
  `<main id="notes-embed" data-campaign-id="c1" data-mode="${mode}">` +
  '<p data-embed-status></p><div data-embed-body></div></main>' +
  '<script src="/static/vendor/htmx.min.js"></script>' +
  '<script src="/static/js/boot.js"></script><script src="/static/js/notes_embed.js"></script></body></html>';

const parent = (mode, extra) => '<!doctype html><html><body><script>' +
  'window.got = [];' +
  'window.addEventListener("message", function (e) {' +
  '  if (e.origin !== "http://chronicle.test") return;' +
  '  got.push(e.data);' +
  `  if (e.data.type === "chronicle:embed-ready") e.source.postMessage(Object.assign({ type: "chronicle:notes-token", token: "cnt_t" }, ${JSON.stringify(extra)}), "http://chronicle.test");` +
  '});' +
  `</script><iframe id="f" src="http://chronicle.test/embed?${mode}"></iframe></body></html>`;

const HELPER = '/campaigns/c1/systems/s/widgets/helper.js?v=1';
const MAKER = '/campaigns/c1/systems/s/widgets/maker.js?v=1';
const REPLIES = {
  '/build/scripts': { every: [], onSight: { maker: [HELPER, MAKER] }, with: {} },
  '/build/types': { data: [] },
  '/characters/new/plan': { build: { picture: { field: 'class', none: null, of: { Fury: { url: '/campaigns/c1/systems/s/hero-pictures/fury.webp', small: '/campaigns/c1/systems/s/hero-pictures/fury-small.svg' } } } } },
};

async function setup(t, mode, extra = {}, refuse = null) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  p.calls = [];
  await p.route('http://parent.test/**', (r) => r.fulfill({ contentType: 'text/html', body: parent(mode, extra) }));
  await p.route('http://chronicle.test/**', async (r) => {
    const u = new URL(r.request().url());
    if (u.pathname.startsWith('/static/')) {
      const f = join(root, u.pathname);
      return existsSync(f) ? r.fulfill({ path: f }) : r.fulfill({ status: 404, body: '' });
    }
    if (u.pathname === '/embed') return r.fulfill({ contentType: 'text/html', body: shell(mode) });
    p.calls.push({ at: r.request().method() + ' ' + u.pathname + u.search, auth: r.request().headers().authorization || '' });
    if (refuse) return r.fulfill(refuse);
    const path = u.pathname.replace('/api/notes-app/campaigns/c1', '');
    if (path.endsWith('/helper.js')) {
      // The first script is the slower one, so running in order is no accident.
      await new Promise((ok) => setTimeout(ok, 150));
      return r.fulfill({ contentType: 'application/javascript', body: 'window.helper = 1;' });
    }
    if (path.endsWith('/maker.js')) return r.fulfill({ contentType: 'application/javascript', body: 'Chronicle.register("maker", { init: function (el) { el.textContent = "helper " + window.helper; el.id = "made"; } });' });
    if (/^\/build\/(monster|hero)\/embed$/.test(path)) return r.fulfill({ contentType: 'text/html', body: '<div data-widget="maker"></div>' });
    if (path.endsWith('.svg')) return r.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="40" height="60"><rect width="40" height="60" fill="red"/></svg>' });
    if (path.endsWith('.webp')) return r.fulfill({ contentType: 'image/webp', body: 'x' });
    return r.fulfill({ contentType: 'application/json', body: JSON.stringify(REPLIES[path] || {}) });
  });
  await p.goto('http://parent.test/');
  const frame = await (await p.waitForSelector('#f')).contentFrame();
  if (!refuse) await frame.waitForSelector('#made');
  p.told = (type) => p.evaluate((x) => got.filter((m) => m.type === x), 'chronicle:' + type);
  p.say = (m) => p.evaluate((x) => document.getElementById('f').contentWindow.postMessage(x, '*'), m);
  return { p, frame };
}

test('the scripts run in order behind the grant, and the page is the one asked for', { skip }, async (t) => {
  const { p, frame } = await setup(t, 'monster', { entityId: 'e1', view: 'pieces' });
  assert.equal(await frame.textContent('#made'), 'helper 1');
  assert.ok(p.calls.some((c) => c.at === 'GET /api/notes-app/campaigns/c1/build/monster/embed?entity=e1&view=pieces'));
  for (const c of p.calls) assert.equal(c.auth, 'Bearer cnt_t', c.at);
});

test('page calls go to the build routes, and everything else is refused unsent', { skip }, async (t) => {
  const { p, frame } = await setup(t, 'monster');
  const call = (url, method) => frame.evaluate(([u, m]) => Chronicle.apiFetch(u, m ? { method: m, body: {} } : {}).then((r) => r.status), [url, method]);
  p.calls.length = 0;
  await call('/api/v1/campaigns/c1/entity-types');
  await call('/api/v1/campaigns/c1/entities?type_id=3&page=2');
  await call('/api/v1/campaigns/c1/entities/e1', 'PUT');
  assert.deepEqual(p.calls.map((c) => c.at), [
    'GET /api/notes-app/campaigns/c1/build/types',
    'GET /api/notes-app/campaigns/c1/build/pages?type_id=3&page=2',
    'PUT /api/notes-app/campaigns/c1/build/pages/e1',
  ]);
  p.calls.length = 0;
  for (const u of ['/api/v1/campaigns/c2/entities/e1', '/api/v1/campaigns/c1/entities/e1/reveal', '/bestiary', '/media/upload', 'https://elsewhere.test/x', '/admin'])
    assert.equal(await call(u, 'POST'), 403, u);
  assert.deepEqual(p.calls, [], 'a refused call never leaves the frame');
});

test('asks reach the builder, and its answers and news reach the parent', { skip }, async (t) => {
  const { p, frame } = await setup(t, 'monster');
  await frame.evaluate(() => {
    document.addEventListener('chronicle:build-ask', (e) => {
      document.dispatchEvent(new CustomEvent('chronicle:build-answer', { detail: { key: e.detail.key, ok: true, text: e.detail.act } }));
    });
    document.dispatchEvent(new CustomEvent('chronicle:built', { detail: { kind: 'monster', entityId: 'e9', name: 'Hag', fields_data: { secret: 1 } } }));
    document.dispatchEvent(new CustomEvent('chronicle:build-close'));
  });
  await p.say({ type: 'chronicle:build-ask', key: 'k', act: 'save' });
  await p.waitForFunction(() => got.some((m) => m.type === 'chronicle:build-answer'));
  assert.deepEqual(await p.told('build-answer'), [{ type: 'chronicle:build-answer', key: 'k', ok: true, text: 'save' }]);
  assert.deepEqual(await p.told('built'), [{ type: 'chronicle:built', kind: 'monster', entityId: 'e9', name: 'Hag' }]);
  assert.equal((await p.told('build-close')).length, 1);
});

test('a fresh token leaves an open builder as it is', { skip }, async (t) => {
  const { p, frame } = await setup(t, 'monster');
  await frame.evaluate(() => { document.getElementById('made').textContent = 'half made'; });
  await p.say({ type: 'chronicle:notes-token', token: 'cnt_new', entityId: 'e2' });
  await frame.waitForFunction(() => Chronicle.embed.token === 'cnt_new');
  await new Promise((ok) => setTimeout(ok, 200));
  assert.equal(await frame.textContent('#made'), 'half made');
});

test('a token that may not build says so, and is not called dead', { skip }, async (t) => {
  const { p } = await setup(t, 'monster', {}, { status: 403, contentType: 'application/json', body: '{"error":"build_not_allowed","message":"no"}' });
  await p.waitForFunction(() => got.some((m) => m.type === 'chronicle:build-needed'));
  assert.deepEqual(await p.told('grant-rejected'), []);
});

test('class pictures in the hero plan come as local addresses', { skip }, async (t) => {
  const { frame } = await setup(t, 'hero');
  const pic = await frame.evaluate(() => Chronicle.apiFetch('/campaigns/c1/characters/new/plan').then((r) => r.json()).then((d) => d.build.picture.of.Fury));
  assert.match(pic.url, /^blob:/);
  assert.match(pic.small, /^blob:/);
});

test('a hero being made tells the parent its face, but not a class the others may not see', { skip }, async (t) => {
  const { p, frame } = await setup(t, 'hero');
  await frame.evaluate(() => Chronicle.apiFetch('/campaigns/c1/characters/new/plan').then((r) => r.json()));
  const draft = async (hidden, n) => {
    await frame.evaluate((h) => document.dispatchEvent(new CustomEvent('chronicle:hero-draft', { detail: { name: 'Corro', left: 2, picks: [{ key: 'class', label: 'Class', name: 'Fury', hidden: h }] } })), hidden);
    await p.waitForFunction((c) => got.filter((m) => m.type === 'chronicle:hero-draft').length === c, n);
    return (await p.told('hero-draft'))[n - 1];
  };
  const seen = await draft(false, 1);
  assert.match(seen.picture, /^data:image\/webp;base64,/);
  assert.equal(seen.left, 2);
  assert.equal((await draft(true, 2)).picture, '');
});
