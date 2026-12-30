// night_in_logbook_browser.test.mjs — what a chapter of the logbook does in a
// real browser, with the real editor: opening a night in place, writing with
// lines taken from the margin, finishing (or failing to), adding a line and
// answering. The markup is the real templates' (dumped by a Go test); only the
// server's answers are made up. Skips locally, and fails under CI, when
// playwright-core or a Chromium is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const source = (f) => readFileSync(join(root, f), 'utf8');
const BOOK = 'http://chronicle.test/campaigns/camp-1/logbook';

let dumped;
function dump() {
  if (dumped) return dumped;
  const dir = mkdtempSync(join(tmpdir(), 'logbook-'));
  execFileSync('go', ['test', './internal/plugins/sessions', '-run', '^TestDumpLogbookForBrowser$', '-count=1'],
    { cwd: root, env: { ...process.env, LOGBOOK_OUT: dir }, stdio: 'pipe' });
  const read = (name) => readFileSync(join(dir, name), 'utf8');
  dumped = { read };
  return dumped;
}

// open serves the page's own content (the frame around it is not needed) and
// stands in for boot.js. `save` is what a recap save answers: 200, 500 or 409.
async function open(t, { query = '', coming = false } = {}) {
  const { read } = dump();
  const whole = read('page.html');
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await p.route('**/*', (route) => {
    const u = new URL(route.request().url());
    if (u.pathname.endsWith('/logbook')) return route.fulfill({ contentType: 'text/html', body: '<!doctype html><html><body><div id="main-content" style="height:700px;overflow:auto"></div></body></html>' });
    return route.fulfill({ status: 404, body: '' });
  });
  await p.goto(BOOK + query);
  await p.evaluate(({ html, extra, asked }) => {
    const page = new DOMParser().parseFromString(html, 'text/html');
    const lb = page.querySelector('.lb');
    if (extra) {
      lb.querySelector('.lb-nights').insertAdjacentHTML('beforeend', extra);
    }
    if (!asked) lb.querySelectorAll('[data-lb-asked]').forEach((s) => s.removeAttribute('data-lb-asked'));
    document.getElementById('main-content').appendChild(lb);
  }, { html: whole, extra: coming ? read('s2-read.html') : '', asked: query.includes('night=') });

  const fragments = {};
  for (const id of ['s0', 's1', 's2']) for (const kind of ['read', 'write']) fragments[`${id}-${kind}`] = read(`${id}-${kind}.html`);
  await p.evaluate((fragments) => {
    const widgets = {};
    const mounted = new WeakSet();
    window.sent = [];
    window.notices = [];
    window.save = 200;
    const answer = (status, body) => Promise.resolve({ ok: status < 300, status, json: () => Promise.resolve(body || {}), text: () => Promise.resolve(body) });
    function mount(el) {
      const def = widgets[el.getAttribute('data-widget')];
      if (!def || mounted.has(el)) return;
      const config = {};
      for (const a of el.attributes) {
        if (!a.name.startsWith('data-') || a.name === 'data-widget') continue;
        const v = a.value;
        config[a.name.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = v === 'true' ? true : v === 'false' ? false : v !== '' && !isNaN(Number(v)) ? Number(v) : v;
      }
      mounted.add(el);
      def.init(el, config);
    }
    window.Chronicle = {
      register: (name, def) => { widgets[name] = def; },
      drawn() {}, markDirty() {}, markClean() {}, gmTerm: () => 'GM', firstPaint: () => null,
      notify: (msg) => window.notices.push(msg),
      mountWidgets: (el) => el.querySelectorAll('[data-widget]').forEach(mount),
      destroyWidget: (el) => {
        const def = widgets[el.getAttribute('data-widget')];
        if (mounted.has(el) && def && def.destroy) def.destroy(el);
        mounted.delete(el);
      },
      apiFetch: (url, opts = {}) => {
        const method = opts.method || 'GET';
        window.sent.push({ method, url, body: opts.body });
        const u = new URL(url, location.href);
        if (u.pathname.endsWith('/logbook/night')) return answer(200, fragments[`${u.searchParams.get('session')}-${u.searchParams.get('write') ? 'write' : 'read'}`]);
        if (u.pathname.endsWith('/recap')) {
          if (method === 'GET') return answer(200, { entry_html: '<p>The well was dry.</p>', rev: 1 });
          if (window.save === 409) return answer(409, { error: 'edit_conflict', rev: 2, by_name: 'Priya', entry_html: '<p>Other words.</p>' });
          return answer(window.save, { rev: 2 });
        }
        return answer(200, {});
      },
    };
    window.start = () => {
      const lb = document.querySelector('.lb');
      window.Chronicle.mountWidgets(lb);
      mount(lb);
    };
  }, fragments);
  for (const f of ['static/vendor/tiptap-bundle.min.js', 'static/js/widgets/editor.js', 'static/js/widgets/coming_up.js', 'internal/plugins/sessions/static/js/logbook.js']) {
    await p.addScriptTag({ content: source(f) });
  }
  await p.evaluate(() => window.start());
  return p;
}

const bell = 'section[data-session="s1"]';
const recap = `${bell} .ProseMirror`;
const uses = (p) => p.$$eval(`${bell} [data-lb-use]`, (b) => b.map((x) => x.textContent));
const saves = (p) => p.evaluate(() => window.sent.filter((s) => s.method === 'PUT' && s.url.includes('/recap')));

async function write(p) {
  await p.click(`${bell} [data-lb-write]`);
  await p.waitForSelector(`${recap}[contenteditable="true"]`);
  await p.waitForFunction((s) => document.querySelector(s).textContent.includes('The well was dry.'), recap);
}

test('a closed night opens in place and the address names it, without a new history entry', { skip }, async (t) => {
  const p = await open(t);
  const before = await p.evaluate(() => history.length);
  assert.equal(await p.$('section[data-session="s0"].is-open'), null);
  await p.click('section[data-session="s0"] [data-lb-open]');
  await p.waitForSelector('section[data-session="s0"].is-open [data-lb-add]');
  assert.equal(new URL(p.url()).search, '?night=s0&date=2020-12-05');
  assert.equal(await p.evaluate(() => history.length), before);
  assert.equal(await p.$$eval('section.is-open', (s) => s.length), 2, 'the other night stays open');
});

test('an asked-for night is scrolled to and its heading has the focus', { skip }, async (t) => {
  const p = await open(t, { query: '?night=s1' });
  assert.equal(await p.evaluate(() => document.activeElement.closest('section').getAttribute('data-session')), 's1');
});

test('writing: a margin line goes into the recap, is marked while it is there, and Done saves', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  assert.deepEqual(await uses(p), ['Use', 'Use']);
  await p.click(`${bell} [data-lb-use]`);
  await p.waitForFunction((s) => document.querySelector(s + ' [data-lb-use]').textContent === 'In the recap', bell);
  assert.deepEqual(await uses(p), ['In the recap', 'Use']);
  await p.keyboard.press('Control+z');
  await p.waitForFunction((s) => document.querySelector(s + ' [data-lb-use]').textContent === 'Use', bell);
  await p.click(`${bell} [data-lb-use]`);
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} [data-lb-write]`);
  const last = (await saves(p)).at(-1);
  assert.match(last.body.entry_html, /The rope was cut from below\./);
  assert.equal(await p.$(`${bell} .ProseMirror`), null);
});

test('a failed save keeps the words and the night stays in writing', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 500; });
  await p.click(recap);
  await p.keyboard.type(' Kept words.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForFunction(() => window.notices.some((n) => n.includes('still here')));
  assert.match(await p.innerText(recap), /Kept words\./);
  assert.ok(await p.$(`${bell}[data-lb-writing]`));
  await p.evaluate(() => { window.save = 200; });
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} [data-lb-write]`);
});

test('a save clash shows the editor’s own bar, and Done does not throw the words away', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 409; });
  await p.click(recap);
  await p.keyboard.type(' Mine.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} .chronicle-editor__conflict`);
  assert.match(await p.innerText(recap), /Mine\./);
  assert.ok(await p.$(`${bell}[data-lb-writing]`));
});

test('a line is sent on Enter and only the margin is redrawn, so the editor keeps its words', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.click(recap);
  await p.keyboard.type(' Unsaved.');
  await p.fill(`${bell} .lb-add-in`, 'Bring a lamp');
  await p.press(`${bell} .lb-add-in`, 'Enter');
  await p.waitForFunction(() => window.sent.some((s) => s.url.endsWith('/logbook/night?session=s1&date=2020-12-26&write=1') && window.sent.some((x) => x.url.endsWith('/lines'))));
  const line = await p.evaluate(() => window.sent.find((s) => s.url.endsWith('/lines')));
  assert.deepEqual([line.method, line.body], ['POST', { date: '2020-12-26', text: 'Bring a lamp', audience: 'party' }]);
  await p.waitForFunction((s) => document.querySelector(s).value === '', `${bell} .lb-add-in`);
  assert.match(await p.innerText(recap), /Unsaved\./);
});

test('answering the coming night saves and redraws its sentence', { skip }, async (t) => {
  const p = await open(t, { coming: true });
  const night = 'section[data-session="s2"]';
  await p.click(`${night} [data-cu-status="accepted"]`);
  await p.waitForFunction(() => window.sent.some((s) => s.url.includes('session=s2')));
  const sent = await p.evaluate(() => window.sent.find((s) => s.url.endsWith('/rsvp')));
  assert.deepEqual(sent.body, { status: 'accepted' });
  assert.equal(await p.getAttribute(`${night} [data-cu-status="accepted"]`, 'aria-pressed'), 'true');
});
