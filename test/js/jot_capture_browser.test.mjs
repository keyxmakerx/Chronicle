// jot_capture_browser.test.mjs — the writing line at the foot of the Jot
// notes panel in an app's frame (static/js/widgets/jot_capture.js): it names
// the page the app says is in front of the player, using Chronicle's own name
// for it; a page the player can't open is never offered; Enter saves onto
// that page; a picked page holds until the app's answer changes; with no page,
// Enter opens the search and keeps the words.
//
// Runs the real boot.js and jot_capture.js in Chromium against a stand-in
// API. Also pins, by source, how notes.js and notes_embed.js wire it in.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const strip = (src) => src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/[^\n]*/g, '');

const PAGES = { e1: 'Saatraaol', e2: 'The ferryman', e3: 'Gull Rock' };
const HTML = '<!doctype html><html><head><meta charset="utf-8"></head><body><div id="foot"></div>' +
  '<script src="/static/vendor/htmx.min.js"></script><script src="/static/js/boot.js"></script><script src="/static/js/widgets/jot_capture.js"></script>' +
  '<script>window.saved = []; window.cap = Chronicle.JotCapture.mount(document.getElementById("foot"),' +
  ' { campaignId: "c1", onSaved: function (n, p) { saved.push({ n: n, p: p }); } });</script></body></html>';

async function setup(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  p.posts = [];
  p.failNext = false;
  p.previewFails = 0;
  p.searchDelay = 0;
  await p.route('http://chronicle.test/**', async (r) => {
    const u = new URL(r.request().url());
    if (u.pathname.startsWith('/static/')) {
      const f = join(root, u.pathname);
      return existsSync(f) ? r.fulfill({ path: f }) : r.fulfill({ status: 404, body: '' });
    }
    const prev = u.pathname.match(/^\/campaigns\/c1\/entities\/([^/]+)\/preview$/);
    if (prev) {
      if (p.previewFails > 0) { p.previewFails--; return r.fulfill({ status: 503, body: '' }); }
      return PAGES[prev[1]]
        ? r.fulfill({ contentType: 'application/json', body: JSON.stringify({ name: PAGES[prev[1]] }) })
        : r.fulfill({ status: 404, contentType: 'application/json', body: '{"message":"entity not found"}' });
    }
    if (u.pathname === '/campaigns/c1/entities/search') {
      assert.equal(u.searchParams.get('pages'), '1', 'the search asks for pages only');
      const q = (u.searchParams.get('q') || '').toLowerCase();
      if (p.searchDelay) await new Promise((ok) => setTimeout(ok, p.searchDelay));
      const results = Object.entries(PAGES).filter(([, n]) => n.toLowerCase().includes(q)).map(([id, name]) => ({ id, name, type_name: 'Place' }));
      return r.fulfill({ contentType: 'application/json', body: JSON.stringify({ results, total: results.length }) });
    }
    if (u.pathname === '/campaigns/c1/notes' && r.request().method() === 'POST') {
      const body = JSON.parse(r.request().postData());
      p.posts.push(body);
      if (p.failNext) { p.failNext = false; return r.fulfill({ status: 500, body: '' }); }
      return r.fulfill({ contentType: 'application/json', body: JSON.stringify({ id: 'n' + p.posts.length, entityId: body.entityId, userId: 'u1', content: body.content }) });
    }
    if (u.pathname === '/') return r.fulfill({ contentType: 'text/html', body: HTML });
    return r.fulfill({ status: 404, body: '' });
  });
  await p.goto('http://chronicle.test/');
  await p.waitForSelector('.jot-capture-input');
  return p;
}

const label = (p) => p.evaluate(() => ({
  target: document.querySelector('.jot-capture-target').textContent,
  why: document.querySelector('.jot-capture-why').textContent,
}));

test('names the page the app sent with Chronicle\'s name, and Enter saves onto it', { skip }, async (t) => {
  const p = await setup(t);
  assert.deepEqual(await label(p), { target: 'choose a page', why: '' }, 'no page until the app says');
  await p.evaluate(() => cap.setTarget({ entityId: 'e1', source: 'token' }));
  await p.waitForFunction(() => document.querySelector('.jot-capture-target').textContent === 'Saatraaol');
  assert.deepEqual(await label(p), { target: 'Saatraaol', why: '· your selected token' });
  await p.fill('.jot-capture-input', '  Owes us fifty gold  ');
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForFunction(() => saved.length === 1);
  assert.deepEqual(p.posts, [{ title: '', entityId: 'e1', content: [{ type: 'text', value: 'Owes us fifty gold' }] }]);
  assert.equal(await p.inputValue('.jot-capture-input'), '', 'the line empties after a save');
  assert.deepEqual(await p.evaluate(() => saved[0].p), { id: 'e1', name: 'Saatraaol' });
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForTimeout(150);
  assert.equal(p.posts.length, 1, 'an empty line saves nothing');
});

test('a page the player cannot open is never offered', { skip }, async (t) => {
  const p = await setup(t);
  await p.evaluate(() => cap.setTarget({ entityId: 'hidden', source: 'scene' }));
  await p.waitForTimeout(200);
  assert.deepEqual(await label(p), { target: 'choose a page', why: '' });
  await p.fill('.jot-capture-input', 'A thought');
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForSelector('.jot-capture-pick:not([hidden])');
  assert.equal(p.posts.length, 0, 'with no page, Enter opens the search instead of saving');
  assert.equal(await p.inputValue('.jot-capture-input'), 'A thought', 'and keeps the words');
});

test('a picked page holds until the app sends a different page', { skip }, async (t) => {
  const p = await setup(t);
  await p.evaluate(() => cap.setTarget({ entityId: 'e1', source: 'sheet' }));
  await p.waitForFunction(() => document.querySelector('.jot-capture-target').textContent === 'Saatraaol');
  await p.click('.jot-capture-target');
  await p.fill('.jot-capture-find', 'gull');
  await p.waitForSelector('.jot-capture-opt');
  await p.press('.jot-capture-find', 'Enter');
  assert.deepEqual(await label(p), { target: 'Gull Rock', why: '' });
  assert.equal(await p.evaluate(() => document.activeElement.className), 'jot-capture-input', 'focus goes back to the line');
  await p.evaluate(() => cap.setTarget({ entityId: 'e1', source: 'sheet' }));
  await p.waitForTimeout(150);
  assert.equal((await label(p)).target, 'Gull Rock', 'the same answer again does not undo the pick');
  await p.evaluate(() => cap.setTarget({ entityId: 'e2', source: 'token' }));
  await p.waitForFunction(() => document.querySelector('.jot-capture-target').textContent === 'The ferryman');
  await p.fill('.jot-capture-input', 'Recent check');
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForFunction(() => saved.length === 1);
  await p.click('.jot-capture-target');
  await p.waitForSelector('.jot-capture-opt');
  assert.deepEqual(await p.$$eval('.jot-capture-opt', (els) => els.map((e) => e.textContent)), ['The ferryman'], 'the page just used is listed under Recent');
  await p.press('.jot-capture-find', 'Escape');
  assert.equal(await p.isHidden('.jot-capture-pick'), true, 'Escape closes the search');
});

test('Enter in the search never picks a row from older words', { skip }, async (t) => {
  const p = await setup(t);
  await p.fill('.jot-capture-input', 'Seen at the docks');
  await p.evaluate(() => cap.setTarget({ entityId: 'e1', source: 'sheet' }));
  await p.waitForFunction(() => document.querySelector('.jot-capture-target').textContent === 'Saatraaol');
  await p.fill('.jot-capture-input', '');
  await p.click('.jot-capture-target');
  await p.fill('.jot-capture-find', 'ferry');
  await p.waitForSelector('.jot-capture-opt');
  p.searchDelay = 300;
  await p.fill('.jot-capture-find', 'gull');
  await p.press('.jot-capture-find', 'Enter');
  await p.waitForFunction(() => document.querySelector('.jot-capture-pick').hidden);
  assert.equal((await label(p)).target, 'Gull Rock', 'the answer for "gull", not the ferryman still on screen');
});

test('a passing error naming the page keeps it, and Enter tries again', { skip }, async (t) => {
  const p = await setup(t);
  p.previewFails = 1;
  await p.evaluate(() => cap.setTarget({ entityId: 'e2', source: 'token' }));
  await p.waitForTimeout(200);
  assert.equal((await label(p)).target, 'choose a page');
  await p.fill('.jot-capture-input', 'Still filed');
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForFunction(() => saved.length === 1);
  assert.equal(p.posts[0].entityId, 'e2', 'saved on the page the app sent, once Chronicle named it');
  assert.equal((await label(p)).target, 'The ferryman');
});

test('a failed save keeps the words for another try', { skip }, async (t) => {
  const p = await setup(t);
  await p.evaluate(() => cap.setTarget({ entityId: 'e3', source: 'hero' }));
  await p.waitForFunction(() => document.querySelector('.jot-capture-target').textContent === 'Gull Rock');
  p.failNext = true;
  await p.fill('.jot-capture-input', 'Do not lose me');
  await p.press('.jot-capture-input', 'Enter');
  await p.waitForFunction(() => !document.querySelector('.jot-capture-input').disabled);
  assert.equal(await p.inputValue('.jot-capture-input'), 'Do not lose me');
  assert.equal(await p.evaluate(() => saved.length), 0);
});

test('the line is an on-sight widget that notes.js mounts in the frame and notes_embed.js feeds', () => {
  const notes = strip(readFileSync(join(root, 'static/js/widgets/notes.js'), 'utf8'));
  assert.match(notes, /var footHtml = embedded\s*\?\s*'<div class="jot-capture-foot" data-widget="jot-capture"/, 'only the frame gets the line');
  assert.match(notes, /captureEl\.addEventListener\('chronicle:jot-captured'[\s\S]{0,120}Chronicle\.mountWidget\(captureEl\)/);
  assert.match(notes, /Chronicle\.destroyWidget\(el\._notesCapture\)/, 'destroy takes it down');
  const cap = strip(readFileSync(join(root, 'static/js/widgets/jot_capture.js'), 'utf8'));
  assert.match(cap, /Chronicle\.register\('jot-capture'/);
  assert.match(cap, /cap\.setTarget\(Chronicle\.jotTarget \|\| \{ entityId: inView, source: inView \? 'page' : '' \}\)/, 'an app that never says leaves it on the page in view');
  assert.match(cap, /window\.addEventListener\('chronicle:jot-target', onTarget\)/);
  assert.match(cap, /window\.removeEventListener\('chronicle:jot-target', el\._jotCaptureOnTarget\)/, 'destroy removes it');
  const embed = strip(readFileSync(join(root, 'static/js/notes_embed.js'), 'utf8'));
  assert.match(embed, /d\.type === 'chronicle:jot-target' && mode === 'jots'/);
  assert.match(embed, /Chronicle\.jotTarget = t;\s*window\.dispatchEvent\(new CustomEvent\('chronicle:jot-target'/);
  const routes = readFileSync(join(root, 'internal/app/routes.go'), 'utf8');
  assert.match(routes, /\{Name: "jot-capture", Scripts: \[\]string\{"\/static\/js\/widgets\/jot_capture\.js"\}\}/, 'loaded on sight, not on every page');
  assert.doesNotMatch(readFileSync(join(root, 'internal/templates/layouts/base.templ'), 'utf8'), /jot_capture\.js/);
});

test('the widget follows the app and announces a saved jot', { skip }, async (t) => {
  const p = await setup(t);
  await p.evaluate(() => {
    const el = document.createElement('div');
    el.id = 'w';
    el.setAttribute('data-widget', 'jot-capture');
    el.setAttribute('data-campaign-id', 'c1');
    el.setAttribute('data-entity-id', 'e3');
    document.body.appendChild(el);
    window.heard = [];
    el.addEventListener('chronicle:jot-captured', (e) => heard.push(e.detail.page));
    Chronicle.mountWidget(el);
  });
  await p.waitForFunction(() => document.querySelector('#w .jot-capture-target').textContent === 'Gull Rock');
  await p.evaluate(() => window.dispatchEvent(new CustomEvent('chronicle:jot-target', { detail: { entityId: 'e2', source: 'token' } })));
  await p.waitForFunction(() => document.querySelector('#w .jot-capture-target').textContent === 'The ferryman');
  await p.fill('#w .jot-capture-input', 'Via the widget');
  await p.press('#w .jot-capture-input', 'Enter');
  await p.waitForFunction(() => heard.length === 1);
  assert.deepEqual(await p.evaluate(() => heard[0]), { id: 'e2', name: 'The ferryman' });
  await p.evaluate(() => Chronicle.destroyWidget(document.getElementById('w')));
  assert.equal(await p.evaluate(() => document.getElementById('w').innerHTML), '', 'destroy empties it');
});
